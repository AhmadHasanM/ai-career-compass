"""Pengambilan halaman lowongan publik dari link yang ditempel user (PRD 6.6), dengan perlindungan SSRF."""

from src.fetch.page import FetchError, FetchedPage, PageFetcher

__all__ = ["FetchError", "FetchedPage", "PageFetcher"]
