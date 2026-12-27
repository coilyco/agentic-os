"""The controls table: numbered, bounded, and addressable from a step."""

from __future__ import annotations

from web_mcp.browse import Step
from web_mcp.elements import MAX_CHARS, TABLE_CHARS, reading, selector_for, table

LINK = {"kind": "link", "name": "Docs", "href": "/docs", "value": ""}
FIELD = {"kind": "text", "name": "Search", "href": "", "value": "pypi"}


def test_each_control_is_one_numbered_line():
    assert table([LINK, FIELD]).splitlines() == [
        '[1] link "Docs" /docs',
        '[2] text "Search" = "pypi"',
    ]


def test_a_long_page_is_cut_with_its_remainder_counted():
    many = [{"kind": "link", "name": "x" * 60, "href": "/a", "value": ""}] * 200
    listed = table(many)
    assert len(listed) <= TABLE_CHARS + 120
    assert listed.splitlines()[-1].startswith("(+")
    assert "more controls" in listed.splitlines()[-1]


def test_the_table_leads_so_a_window_cut_keeps_it():
    text = reading([LINK], "body words")
    assert text.startswith("CONTROLS\n[1] link") and text.endswith("body words")
    assert MAX_CHARS + 300 < 8 * 1024


def test_at_n_names_a_control_and_anything_else_is_left_alone():
    assert selector_for("@12") == '[data-wm-i="12"]'
    assert selector_for("#email") == "#email"
    assert selector_for("text=@12") == "text=@12"


def test_a_step_may_name_a_control_by_number():
    assert Step(action="click", selector="@3").selector == "@3"
