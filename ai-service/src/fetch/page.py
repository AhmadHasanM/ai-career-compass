"""Mengambil satu halaman lowongan dan mengubahnya menjadi teks.

Aturan (PRD 6.6): hanya https di port standar, maksimal 3 redirect, 10 detik total, 2 MB, menghormati
robots.txt, dan berhenti jika isinya terlalu pendek untuk disebut teks lowongan. Domain yang melarang
scraping (LinkedIn, JobStreet, Glints, ...) sudah ditolak backend sebelum sampai ke sini.
"""

import json
import re
import time
from dataclasses import dataclass
from html import unescape
from html.parser import HTMLParser
from typing import Any
from urllib.parse import urljoin, urlsplit
from urllib.robotparser import RobotFileParser

import httpx

from src.fetch.guard import BlockedAddressError, guarded_client

USER_AGENT = "AICareerCompassBot/1.0 (+analisis lowongan atas permintaan pengguna)"
TOTAL_TIMEOUT = 10.0
MAX_BYTES = 2 * 1024 * 1024
MAX_REDIRECTS = 3
MIN_TEXT_CHARS = 300
MAX_TEXT_CHARS = 100_000


class FetchError(Exception):
    """Halaman tidak bisa dipakai. `message` aman ditampilkan ke pengguna."""

    def __init__(self, code: str, message: str) -> None:
        super().__init__(f"{code}: {message}")
        self.code = code
        self.message = message


@dataclass
class FetchedPage:
    final_url: str
    title: str | None
    company: str | None
    location: str | None
    text: str


def check_url(url: str) -> None:
    parts = urlsplit(url)
    if parts.scheme != "https" or not parts.hostname:
        raise FetchError("invalid_url", "Hanya link https yang bisa diambil.")
    if parts.username or parts.password:
        raise FetchError("invalid_url", "Link tidak boleh berisi nama pengguna atau kata sandi.")
    if parts.port not in (None, 443):
        raise FetchError("invalid_url", "Link dengan port khusus tidak didukung.")


# --- HTML -> teks ---

_SKIP = {"title", "script", "style", "noscript", "template", "svg", "nav", "header", "footer", "form", "iframe"}
_BLOCK = {"p", "div", "br", "li", "ul", "ol", "tr", "section", "article", "h1", "h2", "h3", "h4", "h5", "h6",
          "table", "dd", "dt", "main"}


class _TextParser(HTMLParser):
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.parts: list[str] = []
        self.skip = 0
        self.title = ""
        self.in_title = False
        self.meta: dict[str, str] = {}
        self.ld_json: list[str] = []
        self._ld: list[str] | None = None

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        a = {k: v or "" for k, v in attrs}
        if tag == "script" and a.get("type", "").lower() == "application/ld+json":
            self._ld = []
        if tag == "meta":
            key = (a.get("property") or a.get("name") or "").lower()
            if key and "content" in a:
                self.meta.setdefault(key, a["content"])
        if tag == "title":
            self.in_title = True
        if tag in _SKIP:
            self.skip += 1
        elif tag in _BLOCK:
            self.parts.append("\n")
        if tag == "li" and not self.skip:
            self.parts.append("- ")

    def handle_endtag(self, tag: str) -> None:
        if tag == "script" and self._ld is not None:
            self.ld_json.append("".join(self._ld))
            self._ld = None
        if tag == "title":
            self.in_title = False
        if tag in _SKIP:
            self.skip = max(0, self.skip - 1)
        elif tag in _BLOCK:
            self.parts.append("\n")

    def handle_data(self, data: str) -> None:
        if self._ld is not None:
            self._ld.append(data)
            return
        if self.in_title:
            self.title += data
        if not self.skip:
            self.parts.append(data)


def html_to_text(html: str) -> str:
    p = _TextParser()
    p.feed(html)
    return _tidy("".join(p.parts))


def _tidy(text: str) -> str:
    lines = [re.sub(r"[ \t ]+", " ", ln).strip() for ln in text.splitlines()]
    out = "\n".join(ln for ln in lines if ln)
    return re.sub(r"\n{3,}", "\n\n", out)


def _job_postings(node: Any) -> list[dict]:
    """Semua objek JobPosting di JSON-LD (bisa di list, @graph, atau bertingkat)."""
    found: list[dict] = []
    if isinstance(node, list):
        for n in node:
            found += _job_postings(n)
    elif isinstance(node, dict):
        kind = node.get("@type")
        kinds = kind if isinstance(kind, list) else [kind]
        if "JobPosting" in kinds:
            found.append(node)
        if "@graph" in node:
            found += _job_postings(node["@graph"])
    return found


def _name(v: Any) -> str | None:
    if isinstance(v, list):
        v = v[0] if v else None
    if isinstance(v, dict):
        v = v.get("name")
    return v.strip() if isinstance(v, str) and v.strip() else None


def _location(v: Any) -> str | None:
    if isinstance(v, list):
        v = v[0] if v else None
    if not isinstance(v, dict):
        return _name(v)
    addr = v.get("address", v)
    if isinstance(addr, str):
        return addr.strip() or None
    if isinstance(addr, dict):
        parts = [addr.get(k) for k in ("addressLocality", "addressRegion", "addressCountry")]
        parts = [p if isinstance(p, str) else _name(p) for p in parts]
        joined = ", ".join(dict.fromkeys(p.strip() for p in parts if p and p.strip()))
        return joined or None
    return None


def parse_page(html: str, final_url: str) -> FetchedPage:
    p = _TextParser()
    p.feed(html)
    for raw in p.ld_json:
        try:
            data = json.loads(raw.strip())
        except ValueError:
            continue
        for job in _job_postings(data):
            desc = job.get("description")
            text = html_to_text(unescape(desc)) if isinstance(desc, str) else ""
            if len(text) >= MIN_TEXT_CHARS:
                return FetchedPage(
                    final_url=final_url,
                    title=_name(job.get("title")),
                    company=_name(job.get("hiringOrganization")),
                    location=_location(job.get("jobLocation")),
                    text=text[:MAX_TEXT_CHARS],
                )
    title = p.meta.get("og:title") or p.title.strip() or None
    company = p.meta.get("og:site_name") or None
    text = _tidy("".join(p.parts))
    if len(text) < MIN_TEXT_CHARS:
        raise FetchError("too_short", "Teks lowongan di halaman ini tidak terbaca; tempel teksnya secara manual.")
    return FetchedPage(final_url=final_url, title=title, company=company, location=None, text=text[:MAX_TEXT_CHARS])


class PageFetcher:
    def __init__(self, client: httpx.AsyncClient | None = None) -> None:
        self._client = client

    def _new_client(self) -> httpx.AsyncClient:
        return guarded_client(TOTAL_TIMEOUT, USER_AGENT)

    async def fetch(self, url: str) -> FetchedPage:
        check_url(url)
        deadline = time.monotonic() + TOTAL_TIMEOUT
        client = self._client or self._new_client()
        try:
            return await self._fetch(client, url, deadline)
        except FetchError:
            raise
        except BlockedAddressError as e:
            raise FetchError("blocked_address", "Link ini mengarah ke alamat yang tidak diizinkan.") from e
        except httpx.TimeoutException as e:
            raise FetchError("timeout", "Situs terlalu lama merespons.") from e
        except httpx.HTTPError as e:
            if _caused_by_block(e):
                raise FetchError("blocked_address", "Link ini mengarah ke alamat yang tidak diizinkan.") from e
            raise FetchError("fetch_failed", "Halaman tidak bisa diambil.") from e
        finally:
            if self._client is None:
                await client.aclose()

    async def _fetch(self, client: httpx.AsyncClient, url: str, deadline: float) -> FetchedPage:
        robots_checked: set[str] = set()
        for _ in range(MAX_REDIRECTS + 1):
            check_url(url)
            origin = "{0.scheme}://{0.netloc}".format(urlsplit(url))
            if origin not in robots_checked:
                if not await self._robots_allowed(client, origin, url, deadline):
                    raise FetchError("robots_disallowed", "Situs ini melarang pengambilan otomatis; tempel teksnya secara manual.")
                robots_checked.add(origin)
            status, headers, body = await self._get(client, url, deadline)
            if status in (301, 302, 303, 307, 308):
                loc = headers.get("location")
                if not loc:
                    raise FetchError("fetch_failed", "Halaman mengalihkan tanpa tujuan.")
                url = urljoin(url, loc)
                continue
            if status != 200:
                raise FetchError("fetch_failed", f"Situs membalas HTTP {status}.")
            ctype = headers.get("content-type", "")
            if "html" not in ctype.lower():
                raise FetchError("not_html", "Link ini bukan halaman web.")
            return parse_page(body.decode(_charset(ctype), errors="replace"), url)
        raise FetchError("too_many_redirects", "Terlalu banyak pengalihan.")

    async def _get(self, client: httpx.AsyncClient, url: str, deadline: float) -> tuple[int, httpx.Headers, bytes]:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise FetchError("timeout", "Situs terlalu lama merespons.")
        async with client.stream("GET", url, timeout=remaining) as r:
            chunks, size = [], 0
            if r.status_code == 200:
                async for chunk in r.aiter_bytes():
                    size += len(chunk)
                    if size > MAX_BYTES:
                        raise FetchError("too_large", "Halaman terlalu besar.")
                    chunks.append(chunk)
                    if time.monotonic() > deadline:
                        raise FetchError("timeout", "Situs terlalu lama merespons.")
            return r.status_code, r.headers, b"".join(chunks)

    async def _robots_allowed(self, client: httpx.AsyncClient, origin: str, url: str, deadline: float) -> bool:
        """robots.txt: 404 = boleh; 401/403/5xx atau gagal dibaca = tidak boleh (sesuai RFC 9309)."""
        try:
            status, _, body = await self._get(client, origin + "/robots.txt", deadline)
        except FetchError as e:
            if e.code == "too_large":
                return False
            raise
        if status in (401, 403) or status >= 500:
            return False
        if status != 200:
            return True
        rp = RobotFileParser()
        rp.parse(body.decode("utf-8", errors="replace").splitlines())
        return rp.can_fetch(USER_AGENT, url)


def _caused_by_block(e: BaseException | None) -> bool:
    # httpx membungkus error httpcore jadi httpx.ConnectError; error aslinya ada di __cause__.
    while e is not None:
        if isinstance(e, BlockedAddressError):
            return True
        e = e.__cause__ or e.__context__
    return False


def _charset(ctype: str) -> str:
    m = re.search(r"charset=([\w-]+)", ctype, re.I)
    if m:
        try:
            "".encode(m.group(1))
            return m.group(1)
        except LookupError:
            pass
    return "utf-8"
