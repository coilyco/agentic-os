"""Fetch with a real browser's TLS and HTTP/2 fingerprint, without a browser."""

from __future__ import annotations

import asyncio
from collections.abc import Mapping
from email.message import Message

from curl_cffi import CurlOpt
from curl_cffi.requests import AsyncSession, Response
from curl_cffi.requests.exceptions import RequestException

from web_mcp.egress import REFUSAL_HEADER, EgressProxy, Refused
from web_mcp.extract import Format, from_body, page_of

MAX_BODY_BYTES = 10 * 1024 * 1024
TIMEOUT_SECONDS = 30.0
# Under mcp-beaver's 60s bound on one request, so the error that returns is ours.
DEADLINE_SECONDS = 45.0
IMPERSONATE = "chrome"


class FetchError(Exception):
    """A fetch that produced no response."""


def is_challenge(status: int, headers: Mapping[str, str], body: bytes) -> bool:
    if headers.get("cf-mitigated") == "challenge":
        return True
    markers = (b"<title>just a moment", b"cf-chl-", b"px-captcha", b"g-recaptcha")
    return status in {403, 429, 503} and any(m in body[:20_000].lower() for m in markers)


def _charset(content_type: str) -> str | None:
    message = Message()
    message["content-type"] = content_type
    return message.get_content_charset()


class Fetcher:
    def __init__(self, egress: EgressProxy, concurrency: int = 16) -> None:
        self.egress = egress
        self._slots = asyncio.Semaphore(concurrency)

    def _session(self) -> AsyncSession:
        # A session per call, so no caller inherits another caller's cookies.
        return AsyncSession(
            impersonate=IMPERSONATE,
            proxy=self.egress.url,
            trust_env=False,
            timeout=TIMEOUT_SECONDS,
            max_redirects=10,
            curl_options={CurlOpt.NOPROXY: "", CurlOpt.REDIR_PROTOCOLS_STR: "http,https"},
        )

    async def _get(self, url: str) -> tuple[Response, bytes]:
        body = bytearray()
        async with self._session() as session:
            try:
                response = await session.get(url, stream=True)
                try:
                    async for chunk in response.aiter_content():
                        body.extend(chunk)
                        if len(body) > MAX_BODY_BYTES:
                            raise FetchError(f"body exceeds {MAX_BODY_BYTES} bytes")
                finally:
                    await response.aclose()
            except RequestException as error:
                if "CONNECT tunnel failed, response 403" in str(error):
                    raise Refused("a redirect led to a refused destination") from error
                if "CONNECT tunnel failed, response 502" in str(error):
                    raise FetchError("the host did not answer") from error
                raise FetchError(str(error).split(". See ")[0]) from error
        return response, bytes(body)

    async def fetch(
        self,
        url: str,
        output: Format = "markdown",
        offset: int = 0,
        max_chars: int = 20_000,
    ) -> dict[str, object]:
        await self.egress.policy.check_url(url)
        try:
            async with asyncio.timeout(DEADLINE_SECONDS), self._slots:
                response, body = await self._get(url)
        except TimeoutError as error:
            raise FetchError(f"gave up after {DEADLINE_SECONDS:.0f}s") from error
        if refusal := response.headers.get(REFUSAL_HEADER):
            raise Refused(refusal)
        content_type = response.headers.get("content-type", "")
        result: dict[str, object] = {
            "url": response.url,
            "status": response.status_code,
            "content_type": content_type,
        }
        if is_challenge(response.status_code, response.headers, body):
            result["note"] = "The site answered with a bot check. Try browse."
        document = await asyncio.to_thread(
            from_body,
            body,
            content_type,
            _charset(content_type),
            response.url,
            output,
        )
        if document is None:
            result["note"] = f"Binary content, {len(body)} bytes, not returned."
            return result
        result["title"] = document.title
        return result | page_of(document.text, offset, max_chars)
