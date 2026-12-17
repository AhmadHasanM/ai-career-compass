"""Menarik lowongan dari API job board ATS publik (Greenhouse, Lever, Ashby).

Ketiganya menyediakan endpoint publik yang memang dibuat untuk menampilkan lowongan perusahaan di situs lain,
jadi tidak ada scraping halaman. Hanya lowongan yang relevan yang diambil: judul AI/ML/data, dan lokasi di
Indonesia atau remote yang terbuka untuk Asia/APAC/seluruh dunia. Setiap lowongan membawa link ke halaman
aslinya di job board perusahaan.
"""

from __future__ import annotations

import asyncio
import re
from dataclasses import dataclass
from datetime import UTC, date, datetime
from html import unescape
from pathlib import Path
from typing import Any

import httpx
import yaml

from src.fetch.page import html_to_text

USER_AGENT = "AICareerCompassBot/1.0 (+pengumpul lowongan AI Indonesia)"
MIN_TEXT_CHARS = 300
MAX_TEXT_CHARS = 100_000

ATS_SOURCE_NAME = {"greenhouse": "Greenhouse", "lever": "Lever", "ashby": "Ashby"}

INDONESIA = re.compile(
    r"\b(indonesia|jakarta|bandung|surabaya|yogyakarta|jogja|bali|denpasar|tangerang|bekasi|depok|medan|semarang|malang)\b",
    re.I,
)
REMOTE = re.compile(r"\b(remote|anywhere|distributed|work from home|wfh)\b", re.I)
REGION_OPEN = re.compile(r"\b(apac|asia|southeast asia|sea|asean|worldwide|anywhere|global)\b", re.I)
AI_TITLE = re.compile(
    r"\b(ai|a\.i\.|ml|machine learning|llm|genai|generative|deep learning|nlp|computer vision|"
    r"data scien\w*|applied scien\w*|mlops|research engineer|ai engineer)\b",
    re.I,
)
# Judul yang menyebut AI tetapi bukan peran teknis (misal "Account Executive, AI").
NON_TECH_TITLE = re.compile(
    r"\b(sales|account (executive|manager)|marketing|recruit\w*|talent|counsel|legal|finance|partnerships?|"
    r"customer success|support|business development|policy|communications?|designer|writer|creative|ads|"
    r"content|operations)\b",
    re.I,
)


@dataclass(frozen=True)
class Board:
    ats: str
    board: str
    company: str


@dataclass
class Posting:
    board: Board
    title: str
    location: str
    url: str
    text: str
    work_type: str | None
    posted_date: date | None

    def relevance(self) -> str | None:
        """Alasan lowongan ditolak, atau None jika relevan."""
        if not AI_TITLE.search(self.title) or NON_TECH_TITLE.search(self.title):
            return "bukan_ai"
        if not is_open_to_indonesia(self.location, self.work_type):
            return "lokasi"
        if len(self.text) < MIN_TEXT_CHARS:
            return "teks_pendek"
        return None

    def payload(self, collected: date) -> dict:
        posted = self.posted_date if self.posted_date and self.posted_date <= collected else None
        return {
            "title": self.title.strip(),
            "company": self.board.company,
            "location": self.location.strip()[:200] or None,
            "work_type": self.work_type,
            "source_name": ATS_SOURCE_NAME[self.board.ats],
            "source_url": self.url,
            "posted_date": posted.isoformat() if posted else None,
            "collected_at": collected.isoformat(),
            "raw_text": self.text[:MAX_TEXT_CHARS],
        }


def is_open_to_indonesia(location: str, work_type: str | None) -> bool:
    if INDONESIA.search(location):
        return True
    remote = work_type == "remote" or bool(REMOTE.search(location))
    return remote and bool(REGION_OPEN.search(location))


def load_boards(path: Path) -> list[Board]:
    data = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
    boards = []
    for b in data.get("boards", []):
        if b.get("ats") not in ATS_SOURCE_NAME:
            raise ValueError(f"ats tidak dikenal: {b}")
        boards.append(Board(ats=b["ats"], board=str(b["board"]), company=str(b["company"])))
    return boards


def _work_type(raw: str | None, location: str) -> str | None:
    raw = (raw or "").lower().replace("-", "").replace("_", "")
    if raw in ("remote", "hybrid"):
        return raw
    if raw in ("onsite", "inoffice", "office"):
        return "onsite"
    if re.search(r"\bhybrid\b", location, re.I):
        return "hybrid"
    if REMOTE.search(location):
        return "remote"
    return None


def _date(value: Any) -> date | None:
    try:
        if isinstance(value, int | float):
            return datetime.fromtimestamp(value / 1000, tz=UTC).date()
        if isinstance(value, str) and value:
            return datetime.fromisoformat(value.replace("Z", "+00:00")).date()
    except (ValueError, OSError, OverflowError):
        pass
    return None


def _text(html_or_plain: str, is_html: bool) -> str:
    return html_to_text(unescape(html_or_plain)) if is_html else html_or_plain.strip()


def parse_greenhouse(board: Board, data: dict) -> list[Posting]:
    out = []
    for j in data.get("jobs", []):
        location = (j.get("location") or {}).get("name") or ""
        out.append(Posting(
            board=board,
            title=j.get("title") or "",
            location=location,
            url=j.get("absolute_url") or "",
            text=_text(j.get("content") or "", True),
            work_type=_work_type(None, location),
            posted_date=_date(j.get("first_published") or j.get("updated_at")),
        ))
    return out


def parse_lever(board: Board, data: list) -> list[Posting]:
    out = []
    for j in data:
        cats = j.get("categories") or {}
        locs = [cats.get("location") or ""] + list(cats.get("allLocations") or [])
        location = " / ".join(dict.fromkeys(x for x in locs if x))
        parts = [j.get("descriptionPlain") or ""]
        for section in j.get("lists") or []:
            parts.append(section.get("text") or "")
            parts.append(_text(section.get("content") or "", True))
        parts.append(j.get("additionalPlain") or "")
        out.append(Posting(
            board=board,
            title=j.get("text") or "",
            location=location,
            url=j.get("hostedUrl") or "",
            text="\n".join(p.strip() for p in parts if p and p.strip()),
            work_type=_work_type(j.get("workplaceType"), location),
            posted_date=_date(j.get("createdAt")),
        ))
    return out


def parse_ashby(board: Board, data: dict) -> list[Posting]:
    out = []
    for j in data.get("jobs", []):
        if j.get("isListed") is False:
            continue
        locs = [j.get("location") or ""] + [x.get("location") or "" for x in j.get("secondaryLocations") or []]
        location = " / ".join(dict.fromkeys(x for x in locs if x))
        wt = j.get("workplaceType") or ("remote" if j.get("isRemote") else None)
        plain = j.get("descriptionPlain")
        out.append(Posting(
            board=board,
            title=j.get("title") or "",
            location=location,
            url=j.get("jobUrl") or "",
            text=plain.strip() if plain else _text(j.get("descriptionHtml") or "", True),
            work_type=_work_type(wt, location),
            posted_date=_date(j.get("publishedAt")),
        ))
    return out


async def fetch_board(client: httpx.AsyncClient, board: Board) -> list[Posting]:
    if board.ats == "greenhouse":
        r = await client.get(f"https://boards-api.greenhouse.io/v1/boards/{board.board}/jobs", params={"content": "true"})
        r.raise_for_status()
        return parse_greenhouse(board, r.json())
    if board.ats == "lever":
        r = await client.get(f"https://api.lever.co/v0/postings/{board.board}", params={"mode": "json"})
        r.raise_for_status()
        return parse_lever(board, r.json())
    r = await client.get(f"https://api.ashbyhq.com/posting-api/job-board/{board.board}")
    r.raise_for_status()
    return parse_ashby(board, r.json())


@dataclass
class BoardResult:
    board: Board
    postings: list[Posting]
    error: str | None = None


async def fetch_all(boards: list[Board], client: httpx.AsyncClient | None = None, concurrency: int = 6) -> list[BoardResult]:
    own = client is None
    client = client or httpx.AsyncClient(timeout=30, headers={"User-Agent": USER_AGENT})
    sem = asyncio.Semaphore(concurrency)

    async def one(b: Board) -> BoardResult:
        async with sem:
            try:
                return BoardResult(b, await fetch_board(client, b))
            except (httpx.HTTPError, ValueError) as e:
                return BoardResult(b, [], error=f"{type(e).__name__}: {e}"[:200])

    try:
        return await asyncio.gather(*(one(b) for b in boards))
    finally:
        if own:
            await client.aclose()
