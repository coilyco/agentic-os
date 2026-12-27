"""Turn a response body into text a model can read, one page at a time."""

from __future__ import annotations

import io
from dataclasses import dataclass
from typing import Literal

import trafilatura
from lxml import html as lxml_html
from pypdf import PdfReader

Format = Literal["markdown", "text", "html"]

DEFAULT_MAX_CHARS = 20_000
MAX_MAX_CHARS = 100_000
_MAX_PDF_PAGES = 100
_TEXTUAL = ("text/", "application/json", "application/xml", "application/javascript")


@dataclass(frozen=True)
class Document:
    text: str
    title: str | None = None


def page_of(text: str, offset: int, max_chars: int) -> dict[str, object]:
    """One window of text, with where the next one starts."""
    offset = max(offset, 0)
    max_chars = min(max(max_chars, 1), MAX_MAX_CHARS)
    end = offset + max_chars
    more = end < len(text)
    return {
        "content": text[offset:end],
        "total_chars": len(text),
        "truncated": more,
        "next_offset": end if more else None,
    }


def _plain(markup: str) -> str:
    try:
        tree = lxml_html.fromstring(markup)
    except (ValueError, lxml_html.etree.ParserError):
        return markup
    for node in tree.xpath("//script|//style|//noscript|//template"):
        node.drop_tree()
    lines = (line.strip() for line in tree.text_content().splitlines())
    return "\n".join(line for line in lines if line)


def from_html(markup: str, url: str, output: Format) -> Document:
    metadata = trafilatura.extract_metadata(markup, default_url=url)
    title = metadata.title if metadata else None
    if output == "html":
        return Document(markup, title)
    if output == "text":
        return Document(_plain(markup), title)
    markdown = trafilatura.extract(
        markup,
        url=url,
        output_format="markdown",
        include_links=True,
        include_tables=True,
        favor_recall=True,
    )
    return Document(markdown or _plain(markup), title)


def _from_pdf(body: bytes) -> Document:
    reader = PdfReader(io.BytesIO(body))
    pages = [page.extract_text() or "" for page in reader.pages[:_MAX_PDF_PAGES]]
    title = reader.metadata.title if reader.metadata else None
    return Document("\n\n".join(pages), title)


def from_body(
    body: bytes, content_type: str, charset: str | None, url: str, output: Format
) -> Document | None:
    """None when the body is binary and has no text to give."""
    kind = content_type.split(";")[0].strip().lower()
    if kind == "application/pdf" or body.startswith(b"%PDF-"):
        return _from_pdf(body)
    head = body[:512].lstrip().lower()
    is_html = "html" in kind or head.startswith((b"<!doctype html", b"<html"))
    textual = is_html or kind.startswith(_TEXTUAL) or kind.endswith(("+json", "+xml"))
    if not textual and (kind or b"\0" in body[:1024]):
        return None
    try:
        decoded = body.decode(charset or "utf-8", errors="replace")
    except LookupError:
        decoded = body.decode("utf-8", errors="replace")
    return from_html(decoded, url, output) if is_html else Document(decoded)
