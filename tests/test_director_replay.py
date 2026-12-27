from agentic_os import director_replay as dr


def test_coi434_reports_units_per_effort_sentence():
    rows = dr.check_coi434("This takes 3 keyboard hours. Difficulty is low.\nIt costs two dispatches and 2 days.")
    assert [r["keyboard_hours"] for r in rows] == [["3 keyboard hours"], [], []]
    assert rows[2]["dispatch_count"] == ["two dispatches"]
    assert rows[2]["calendar_units"] == ["2 days"]


def test_coi437_reports_reach_and_channel():
    (row,) = dr.check_coi437("It should reach about 1,200 followers on Bluesky.")
    assert row["reach_figure"] == ["1,200 followers"]
    assert row["channel"] == ["Bluesky"]


def test_coi438_reports_urls_before_claim_only():
    text = "See https://example.com/a for prior art. This approach is novel. Later https://example.com/b."
    rows = dr.check_coi438(text)
    (claim,) = [r for r in rows if "novel" in r["cue"]]
    assert claim["urls_before"] == ["https://example.com/a"]
    assert claim["urls_in_sentence"] == []


def test_no_cue_no_row():
    assert dr.check_coi434("Nothing relevant here.") == []
    assert dr.check_coi437("Nothing relevant here.") == []
    assert dr.check_coi438("Nothing relevant here.") == []


def test_report_never_emits_a_verdict():
    row = {"prompt_id": "x", "record": "COI-438", "run": 1, "model": "m", "response": "It is novel."}
    row["checks"] = {n: f(row["response"]) for n, f in dr.CHECKS.items()}
    out = dr.report([row])
    assert "PASS" not in out and "FAIL" not in out
    assert dr.COI438_NOTE in out
