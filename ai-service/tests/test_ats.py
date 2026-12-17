from datetime import date
from pathlib import Path

import httpx
import pytest

from src.ingestion.ats import (
    Board,
    fetch_all,
    is_open_to_indonesia,
    load_boards,
    parse_ashby,
    parse_greenhouse,
    parse_lever,
)

LONG = "Build retrieval-augmented generation pipelines in Python and evaluate LLM quality. " * 5
GH = Board("greenhouse", "acme", "Acme")
LV = Board("lever", "acme", "Acme")
AS = Board("ashby", "acme", "Acme")


def test_boards_file_is_valid():
    boards = load_boards(Path(__file__).resolve().parents[2] / "data" / "ats" / "boards.yaml")
    assert len(boards) > 30
    assert len({(b.ats, b.board) for b in boards}) == len(boards)


@pytest.mark.parametrize(
    "location,work_type,ok",
    [
        ("Jakarta, Indonesia", None, True),
        ("Remote - APAC", None, True),
        ("Remote, Global", None, True),
        ("Asia", "remote", True),
        ("Singapore", None, False),
        ("Remote - US", None, False),
        ("Hong Kong; Singapore", None, False),
    ],
)
def test_location_filter(location, work_type, ok):
    assert is_open_to_indonesia(location, work_type) is ok


def test_parse_greenhouse_and_relevance():
    data = {"jobs": [
        {"title": "AI Engineer", "location": {"name": "Jakarta, Indonesia"}, "absolute_url": "https://x/1",
         "content": "&lt;p&gt;" + LONG + "&lt;/p&gt;", "first_published": "2026-12-01T10:00:00-05:00"},
        {"title": "Account Executive, AI", "location": {"name": "Jakarta"}, "absolute_url": "https://x/2", "content": LONG},
        {"title": "ML Engineer", "location": {"name": "Berlin"}, "absolute_url": "https://x/3", "content": LONG},
        {"title": "LLM Engineer", "location": {"name": "Remote - APAC"}, "absolute_url": "https://x/4", "content": "pendek"},
    ]}
    posts = parse_greenhouse(GH, data)
    assert [p.relevance() for p in posts] == [None, "bukan_ai", "lokasi", "teks_pendek"]
    p = posts[0]
    assert p.text.startswith("Build retrieval") and p.posted_date == date(2026, 12, 1)
    payload = p.payload(date(2026, 12, 17))
    assert payload["source_name"] == "Greenhouse" and payload["company"] == "Acme" and payload["source_url"] == "https://x/1"
    assert payload["posted_date"] == "2026-12-01"
    # Tanggal posting setelah tanggal pengumpulan tidak dikirim (backend menolaknya).
    assert p.payload(date(2026, 11, 1))["posted_date"] is None


def test_parse_lever_joins_sections():
    data = [{
        "text": "Machine Learning Engineer", "hostedUrl": "https://jobs.lever.co/acme/1", "workplaceType": "remote",
        "categories": {"location": "Remote", "allLocations": ["Remote", "Asia"]}, "createdAt": 1765000000000,
        "descriptionPlain": LONG, "lists": [{"text": "Requirements", "content": "<li>Python</li><li>RAG</li>"}],
        "additionalPlain": "Benefits",
    }]
    p = parse_lever(LV, data)[0]
    assert p.location == "Remote / Asia" and p.work_type == "remote" and p.relevance() is None
    assert "Requirements\n- Python\n- RAG" in p.text and p.text.endswith("Benefits")


def test_parse_ashby_skips_unlisted():
    data = {"jobs": [
        {"title": "AI Platform Engineer", "location": "Remote, Global", "jobUrl": "https://jobs.ashbyhq.com/acme/1",
         "isRemote": True, "descriptionPlain": LONG, "publishedAt": "2026-12-10T00:00:00Z"},
        {"title": "AI Engineer", "location": "Jakarta", "jobUrl": "https://x", "isListed": False, "descriptionPlain": LONG},
    ]}
    posts = parse_ashby(AS, data)
    assert len(posts) == 1 and posts[0].work_type == "remote" and posts[0].relevance() is None


@pytest.mark.anyio
async def test_fetch_all_reports_board_errors():
    def handler(req: httpx.Request) -> httpx.Response:
        if "greenhouse" in req.url.host:
            return httpx.Response(200, json={"jobs": []})
        return httpx.Response(404)

    async with httpx.AsyncClient(transport=httpx.MockTransport(handler)) as client:
        results = await fetch_all([GH, AS], client=client)
    assert results[0].error is None and results[1].error and "404" in results[1].error
