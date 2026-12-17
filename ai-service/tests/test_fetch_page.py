import json

import httpcore
import httpx
import pytest

from src.fetch.guard import BlockedAddressError, GuardedBackend, guarded_client, is_public_ip
from src.fetch.page import FetchError, PageFetcher, html_to_text, parse_page

LONG = "Kami mencari AI Engineer yang menguasai Python, RAG, dan evaluasi LLM. " * 6


@pytest.mark.parametrize(
    "ip,ok",
    [
        ("93.184.216.34", True),
        ("2606:4700::1111", True),
        ("127.0.0.1", False),
        ("10.1.2.3", False),
        ("172.16.0.1", False),
        ("192.168.1.1", False),
        ("169.254.169.254", False),  # metadata cloud
        ("100.64.0.1", False),  # CGNAT
        ("0.0.0.0", False),
        ("::1", False),
        ("fe80::1", False),
        ("fc00::1", False),
        ("::ffff:127.0.0.1", False),  # IPv4-mapped
        ("::ffff:93.184.216.34", True),
        ("2002:7f00:1::", False),  # 6to4 ke 127.0.0.1
        ("224.0.0.1", False),
        ("bukan-ip", False),
    ],
)
def test_is_public_ip(ip, ok):
    assert is_public_ip(ip) is ok


@pytest.mark.anyio
async def test_guarded_backend_rejects_private_hosts():
    backend = GuardedBackend()
    with pytest.raises(BlockedAddressError):
        await backend.connect_tcp("localhost", 443)
    with pytest.raises(BlockedAddressError):
        await backend.connect_tcp("127.0.0.1", 443)


def test_guarded_client_uses_guarded_backend_without_env_proxy():
    client = guarded_client(5, "test")
    transport = client._transport
    assert isinstance(transport._pool, httpcore.AsyncConnectionPool)
    assert isinstance(transport._pool._network_backend, GuardedBackend)
    assert client._trust_env is False and client.follow_redirects is False
    assert not client._mounts  # tidak ada proxy yang melewati backend


def test_html_to_text_skips_chrome():
    html = "<html><head><style>x{}</style></head><body><nav>Menu</nav><h1>Judul</h1><ul><li>Satu</li><li>Dua</li></ul><footer>Hak cipta</footer><script>alert(1)</script></body></html>"
    assert html_to_text(html) == "Judul\n- Satu\n- Dua"


def test_parse_page_prefers_json_ld():
    ld = {
        "@context": "https://schema.org",
        "@graph": [
            {"@type": "WebPage"},
            {
                "@type": "JobPosting",
                "title": "AI Engineer",
                "hiringOrganization": {"@type": "Organization", "name": "PT Contoh"},
                "jobLocation": {"address": {"addressLocality": "Jakarta", "addressCountry": "ID"}},
                "description": "&lt;p&gt;" + LONG + "&lt;/p&gt;",
            },
        ],
    }
    html = f'<html><head><title>Karier</title><script type="application/ld+json">{json.dumps(ld)}</script></head><body>Pendek</body></html>'
    page = parse_page(html, "https://contoh.com/a")
    assert (page.title, page.company, page.location) == ("AI Engineer", "PT Contoh", "Jakarta, ID")
    assert page.text.startswith("Kami mencari AI Engineer")


def test_parse_page_falls_back_to_text_and_rejects_short():
    html = f'<html><head><meta property="og:title" content="Lowongan AI"></head><body><main><p>{LONG}</p></main></body></html>'
    page = parse_page(html, "https://contoh.com/a")
    assert page.title == "Lowongan AI" and "RAG" in page.text
    with pytest.raises(FetchError) as e:
        parse_page("<html><body>Login dulu</body></html>", "https://contoh.com/a")
    assert e.value.code == "too_short"


def _fetcher(handler) -> PageFetcher:
    return PageFetcher(client=httpx.AsyncClient(transport=httpx.MockTransport(handler), follow_redirects=False))


def _html(body: str) -> httpx.Response:
    return httpx.Response(200, headers={"content-type": "text/html; charset=utf-8"}, text=body)


@pytest.mark.anyio
async def test_fetch_follows_limited_redirects_and_robots():
    calls = []

    def handler(req: httpx.Request) -> httpx.Response:
        calls.append(str(req.url))
        if req.url.path == "/robots.txt":
            if req.url.host == "tutup.com":
                return httpx.Response(200, text="User-agent: *\nDisallow: /")
            return httpx.Response(404)
        if req.url.path == "/lama":
            return httpx.Response(301, headers={"location": "/baru"})
        if req.url.path == "/loop":
            return httpx.Response(302, headers={"location": "/loop"})
        if req.url.path == "/http":
            return httpx.Response(302, headers={"location": "http://contoh.com/baru"})
        if req.url.path == "/pdf":
            return httpx.Response(200, headers={"content-type": "application/pdf"}, content=b"%PDF")
        return _html(f"<p>{LONG}</p>")

    f = _fetcher(handler)
    page = await f.fetch("https://contoh.com/lama")
    assert page.final_url == "https://contoh.com/baru"
    assert calls.count("https://contoh.com/robots.txt") == 1

    for url, code in [
        ("https://contoh.com/loop", "too_many_redirects"),
        ("https://contoh.com/http", "invalid_url"),
        ("https://contoh.com/pdf", "not_html"),
        ("https://tutup.com/a", "robots_disallowed"),
        ("http://contoh.com/a", "invalid_url"),
        ("https://contoh.com:8443/a", "invalid_url"),
        ("https://user:pw@contoh.com/a", "invalid_url"),
    ]:
        with pytest.raises(FetchError) as e:
            await f.fetch(url)
        assert e.value.code == code, url


@pytest.mark.anyio
async def test_fetch_robots_forbidden_and_size_cap(monkeypatch):
    monkeypatch.setattr("src.fetch.page.MAX_BYTES", 1000)

    def handler(req: httpx.Request) -> httpx.Response:
        if req.url.path == "/robots.txt":
            return httpx.Response(403 if req.url.host == "terlarang.com" else 404)
        return _html("x" * 5000)

    f = _fetcher(handler)
    with pytest.raises(FetchError) as e:
        await f.fetch("https://terlarang.com/a")
    assert e.value.code == "robots_disallowed"
    with pytest.raises(FetchError) as e:
        await f.fetch("https://besar.com/a")
    assert e.value.code == "too_large"


@pytest.mark.anyio
async def test_fetch_blocks_private_address_end_to_end():
    with pytest.raises(FetchError) as e:
        await PageFetcher().fetch("https://localhost/a")
    assert e.value.code == "blocked_address"


def test_fetch_page_endpoint(monkeypatch):
    from fastapi import FastAPI
    from fastapi.testclient import TestClient

    from src.api import internal
    from src.api.deps import get_page_fetcher, verify_internal_token

    class Fake:
        async def fetch(self, url):
            if "gagal" in url:
                raise FetchError("robots_disallowed", "Situs ini melarang pengambilan otomatis.")
            return parse_page(f"<title>AI</title><p>{LONG}</p>", url)

    app = FastAPI()
    app.include_router(internal.router)
    app.dependency_overrides[get_page_fetcher] = lambda: Fake()
    app.dependency_overrides[verify_internal_token] = lambda: None
    client = TestClient(app)
    r = client.post("/internal/fetch-page", json={"url": "https://contoh.com/a"})
    assert r.status_code == 200 and r.json()["title"] == "AI" and r.json()["final_url"] == "https://contoh.com/a"
    r = client.post("/internal/fetch-page", json={"url": "https://contoh.com/gagal"})
    assert r.status_code == 422 and r.json()["detail"]["code"] == "robots_disallowed"
