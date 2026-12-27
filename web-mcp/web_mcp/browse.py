"""Render a page in headless Chromium, in a context that dies with the call.

Callers share one server, so no tab, cookie, or login outlives a request. A flow
that needs clicks or typing states its steps in the one call.
"""

from __future__ import annotations

import asyncio
import logging
from typing import Literal

from playwright.async_api import Browser, Page, Playwright, Response, async_playwright
from playwright.async_api import Error as PlaywrightError
from pydantic import BaseModel, Field, model_validator

from web_mcp.egress import EgressProxy, Refused
from web_mcp.elements import ENUMERATE_JS, MAX_CHARS, reading, selector_for
from web_mcp.extract import from_html, page_of

log = logging.getLogger(__name__)

# Under mcp-beaver's 60s bound on one request, so the error that returns is ours.
DEADLINE_SECONDS = 45.0
_GOTO_MS = 25_000
_STEP_MS = 10_000
_SETTLE_MS = 5_000
MAX_STEPS = 20


# `elements` is a numbered table of controls plus the page text, small enough for a
# caller whose tool results are cut at 8 KiB.
BrowseFormat = Literal["markdown", "text", "html", "elements"]


class BrowseError(Exception):
    """The page could not be rendered or a step could not run."""


class Step(BaseModel):
    """One interaction, run in order after the page loads."""

    action: Literal["click", "fill", "press", "wait_for", "wait_ms"]
    selector: str | None = Field(
        default=None,
        description=(
            "Playwright selector, for example `#email` or `text=Sign in`, or `@12`"
            " for control 12 of the `elements` table."
        ),
    )
    value: str | None = Field(
        default=None,
        description="Text for fill, key name for press, milliseconds for wait_ms.",
    )

    @model_validator(mode="after")
    def _complete(self) -> Step:
        if self.action in {"click", "fill", "wait_for"} and not self.selector:
            raise ValueError(f"{self.action} needs a selector")
        if self.action in {"fill", "press"} and self.value is None:
            raise ValueError(f"{self.action} needs a value")
        if self.action == "wait_ms" and not (self.value or "").isdigit():
            raise ValueError("wait_ms needs a number of milliseconds as its value")
        return self


async def _run(page: Page, step: Step) -> None:
    selector = selector_for(step.selector) if step.selector else None
    if selector != step.selector:
        # The page may have changed since the table, so number its controls again.
        await page.evaluate(ENUMERATE_JS)
    if step.action == "click":
        await page.click(selector)
    elif step.action == "fill":
        await page.fill(selector, step.value)
    elif step.action == "press":
        if selector:
            await page.press(selector, step.value)
        else:
            await page.keyboard.press(step.value)
    elif step.action == "wait_for":
        await page.wait_for_selector(selector)
    else:
        await page.wait_for_timeout(min(int(step.value or 0), _STEP_MS))


async def _settle(page: Page) -> None:
    try:
        await page.wait_for_load_state("networkidle", timeout=_SETTLE_MS)
    except PlaywrightError:
        # A page that never goes quiet is read as it stands.
        pass


def _first_line(error: Exception) -> str:
    return str(error).strip().splitlines()[0]


async def _require_sandbox(browser: Browser) -> None:
    """Ask Chromium itself, so a launch that silently fell back does not serve."""
    page = await browser.new_page()
    try:
        await page.goto("chrome://sandbox")
        await page.wait_for_selector("text=adequately sandboxed")
        status = await page.inner_text("body")
    finally:
        await page.close()
    if "You are adequately sandboxed" not in status:
        raise BrowseError(f"Chromium is not adequately sandboxed: {status}")
    log.info("Chromium reports: You are adequately sandboxed")


class Renderer:
    def __init__(
        self, egress: EgressProxy, concurrency: int = 3, sandbox: bool = True
    ) -> None:
        self.egress = egress
        self.sandbox = sandbox
        self._slots = asyncio.Semaphore(concurrency)
        self._starting = asyncio.Lock()
        self._playwright: Playwright | None = None
        self._browser: Browser | None = None

    async def browser(self) -> Browser:
        """The shared Chromium, relaunched if it has died."""
        async with self._starting:
            if self._browser is None or not self._browser.is_connected():
                if self._playwright is None:
                    self._playwright = await async_playwright().start()
                browser = await self._playwright.chromium.launch(
                    channel="chromium",
                    chromium_sandbox=self.sandbox,
                    # <-loopback> sends loopback through the proxy, which refuses it.
                    proxy={"server": self.egress.url, "bypass": "<-loopback>"},
                    args=[
                        "--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
                        "--disable-quic",
                    ],
                )
                if self.sandbox:
                    try:
                        await _require_sandbox(browser)
                    except BaseException:
                        await browser.close()
                        raise
                self._browser = browser
            return self._browser

    async def stop(self) -> None:
        if self._browser is not None:
            await self._browser.close()
        if self._playwright is not None:
            await self._playwright.stop()

    async def browse(
        self,
        url: str,
        steps: list[Step] | None = None,
        wait_for: str | None = None,
        output: BrowseFormat = "markdown",
        screenshot: bool = False,
        offset: int = 0,
        max_chars: int = 20_000,
    ) -> tuple[dict[str, object], bytes | None]:
        steps = steps or []
        if len(steps) > MAX_STEPS:
            raise BrowseError(f"at most {MAX_STEPS} steps")
        await self.egress.policy.check_url(url)
        try:
            async with asyncio.timeout(DEADLINE_SECONDS), self._slots:
                return await self._render(
                    url, steps, wait_for, output, screenshot, offset, max_chars
                )
        except TimeoutError as error:
            raise BrowseError(f"gave up after {DEADLINE_SECONDS:.0f}s") from error
        except PlaywrightError as error:
            raise BrowseError(_first_line(error)) from error

    async def _render(
        self,
        url: str,
        steps: list[Step],
        wait_for: str | None,
        output: BrowseFormat,
        screenshot: bool,
        offset: int,
        max_chars: int,
    ) -> tuple[dict[str, object], bytes | None]:
        browser = await self.browser()
        major = browser.version.split(".")[0]
        context = await browser.new_context(
            accept_downloads=False,
            service_workers="block",
            viewport={"width": 1280, "height": 900},
            # The default names itself HeadlessChrome, which bot checks refuse.
            user_agent=(
                "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like "
                f"Gecko) Chrome/{major}.0.0.0 Safari/537.36"
            ),
        )
        try:
            context.set_default_timeout(_STEP_MS)
            page = await context.new_page()
            failed: list[str] = []
            context.on(
                "requestfailed",
                lambda request: (
                    failed.append(request.url)
                    if request.is_navigation_request()
                    else None
                ),
            )
            try:
                response = await page.goto(
                    url, wait_until="domcontentloaded", timeout=_GOTO_MS
                )
            except PlaywrightError:
                # Chromium hides why a tunnel failed, so ask the policy again.
                if failed:
                    await self.egress.policy.check_url(failed[-1])
                raise
            if response and (refusal := response.headers.get("x-web-mcp-refused")):
                raise Refused(refusal)
            await _settle(page)
            for number, step in enumerate(steps, start=1):
                page = context.pages[-1]
                try:
                    await _run(page, step)
                except PlaywrightError as error:
                    reason = _first_line(error)
                    message = f"step {number} ({step.action}) failed: {reason}"
                    raise BrowseError(message) from error
                await _settle(page)
            page = context.pages[-1]
            if wait_for:
                await page.wait_for_selector(wait_for)
            return await self._read(
                page, response, output, screenshot, offset, max_chars
            )
        finally:
            await context.close()

    async def _read(
        self,
        page: Page,
        response: Response | None,
        output: BrowseFormat,
        screenshot: bool,
        offset: int,
        max_chars: int,
    ) -> tuple[dict[str, object], bytes | None]:
        if not page.url.startswith(("http://", "https://")):
            raise BrowseError("the page left http, so it is not returned")
        if output == "elements":
            max_chars = min(max_chars, MAX_CHARS)
            items = await page.evaluate(ENUMERATE_JS)
            text = reading(items, await page.inner_text("body"))
            title = await page.title()
        else:
            markup = await page.content()
            document = await asyncio.to_thread(from_html, markup, page.url, output)
            text = document.text
            title = await page.title() or document.title
        if output == "markdown":
            # App-like pages have no article to extract, so fall back to what shows.
            visible = await page.inner_text("body")
            if len(text) < len(visible) / 4:
                text = visible
        result = {
            "url": page.url,
            "status": response.status if response else None,
            "title": title,
        } | page_of(text, offset, max_chars)
        image = await page.screenshot(type="jpeg", quality=70) if screenshot else None
        return result, image
