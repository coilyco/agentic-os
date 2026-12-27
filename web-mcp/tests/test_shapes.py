"""What the tools return, and which inputs they reject."""

from __future__ import annotations

import pytest
from pydantic import ValidationError

from web_mcp.browse import Step
from web_mcp.extract import from_body, page_of
from web_mcp.fetch import is_challenge
from web_mcp.search import shape


def test_pages_join_back_into_the_text():
    first = page_of("abcdefg", 0, 5)
    rest = page_of("abcdefg", first["next_offset"], 5)
    assert first["content"] + rest["content"] == "abcdefg"
    assert first["truncated"] and rest["next_offset"] is None


def test_binary_has_no_text_and_json_does():
    assert from_body(b"\x89PNG\0\0", "image/png", None, "u", "markdown") is None
    document = from_body(b'{"a": 1}', "application/json", None, "u", "markdown")
    assert document.text == '{"a": 1}'


def test_text_format_drops_scripts():
    markup = b"<html><body><script>var x</script><p>words</p></body></html>"
    assert from_body(markup, "text/html", None, "u", "text").text == "words"


def test_a_bot_check_is_named():
    assert is_challenge(200, {"cf-mitigated": "challenge"}, b"")
    assert is_challenge(403, {}, b"<title>Just a moment...</title>")
    assert not is_challenge(200, {}, b"<title>Just a moment with tea</title>")


def test_search_reports_the_engines_that_refused():
    result = shape({"results": [], "unresponsive_engines": [["a", "CAPTCHA"]]}, 10)
    assert result["unresponsive_engines"] == [{"engine": "a", "reason": "CAPTCHA"}]
    assert "note" in result


def test_search_caps_its_results():
    payload = {"results": [{"url": str(n), "engine": "a"} for n in range(50)]}
    assert len(shape(payload, 3)["results"]) == 3
    assert len(shape(payload, 500)["results"]) == 30


@pytest.mark.parametrize(
    "step",
    [
        {"action": "click"},
        {"action": "fill", "selector": "#a"},
        {"action": "press"},
        {"action": "wait_ms", "value": "soon"},
        {"action": "evaluate", "value": "1"},
    ],
)
def test_incomplete_steps_are_rejected(step):
    with pytest.raises(ValidationError):
        Step(**step)
