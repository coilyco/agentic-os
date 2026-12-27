"""Search through a self-hosted SearXNG's JSON API."""

from __future__ import annotations

import logging
from typing import Literal

from curl_cffi.requests import AsyncSession
from curl_cffi.requests.exceptions import RequestException

log = logging.getLogger(__name__)

TimeRange = Literal["day", "week", "month", "year"]
MAX_RESULTS = 30


class SearchError(Exception):
    """SearXNG did not answer with results."""


def shape(payload: dict, max_results: int) -> dict[str, object]:
    """Keep what a reader acts on, and always say which engines failed."""
    results = [
        {
            "title": item.get("title"),
            "url": item.get("url"),
            "snippet": item.get("content"),
            "published": item.get("publishedDate"),
            "engines": item.get("engines") or [item.get("engine")],
        }
        for item in payload.get("results", [])[: min(max_results, MAX_RESULTS)]
    ]
    answers = [
        answer.get("answer") if isinstance(answer, dict) else answer
        for answer in payload.get("answers", [])
    ]
    shaped: dict[str, object] = {
        "results": results,
        "answers": [answer for answer in answers if answer],
        "suggestions": payload.get("suggestions", [])[:8],
        "unresponsive_engines": [
            {"engine": pair[0], "reason": pair[1]}
            for pair in payload.get("unresponsive_engines", [])
        ],
    }
    if not results and shaped["unresponsive_engines"]:
        shaped["note"] = "No results, and some engines refused. Retry later."
    return shaped


class Searcher:
    def __init__(self, base_url: str) -> None:
        self.base_url = base_url.rstrip("/")

    async def search(
        self,
        query: str,
        max_results: int = 10,
        page: int = 1,
        categories: str | None = None,
        language: str | None = None,
        time_range: TimeRange | None = None,
        engines: str | None = None,
    ) -> dict[str, object]:
        params = {"q": query, "format": "json", "pageno": str(max(page, 1))}
        optional = {
            "categories": categories,
            "language": language,
            "time_range": time_range,
            "engines": engines,
        }
        params |= {key: value for key, value in optional.items() if value}
        async with AsyncSession(trust_env=False, timeout=30) as session:
            try:
                # SearXNG logs an error per request that names no client address.
                response = await session.get(
                    f"{self.base_url}/search",
                    params=params,
                    headers={"X-Real-IP": "127.0.0.1"},
                )
                response.raise_for_status()
                payload = response.json()
            except (RequestException, ValueError) as error:
                raise SearchError(f"search backend failed: {error}") from error
        shaped = shape(payload, max_results)
        if shaped["unresponsive_engines"]:
            log.warning("unresponsive engines: %s", shaped["unresponsive_engines"])
        return shaped
