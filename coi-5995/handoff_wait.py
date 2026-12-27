"""COI-5995 handoff wait times from local seat transcripts, per prereg.txt.

Usage: python3 -I handoff_wait.py STORES_JSON OUT_JSON
       python3 -I handoff_wait.py --dir OUT_JSON ROOT [ROOT ...]   (amendment 2)
STORES_JSON is the output of `treehouse transcript --stores` on this host.
"""

import datetime as dt
import hashlib
import json
import os
import re
import sys

W0 = dt.datetime(2026, 12, 20, tzinfo=dt.timezone.utc)
W1 = dt.datetime(2026, 12, 27, tzinfo=dt.timezone.utc)
ROLES = {
    "eng-platform", "sysadmin-senior", "scientist", "frontend-eng", "game-dev",
    "prod-director", "dev-advocate", "analyst", "psych", "reporter",
    "sysadmin-junior", "prod-manager", "sysadmin-access", "eng-junior",
    "researcher", "game-design", "frontend-design",
}
KAI_CALLS = {
    "ask_choice", "send_user_question", "notify_kai", "send_note",
    "publish_page", "host_page", "ask_page", "typed_page",
}
SKIP = ("<", "This session is being continued", "Base directory for this skill",
        "[Request interrupted")
EMBED = "The user sent a new message while you were working:"
PEER = re.compile(r"\[from ([a-z]+(?:-[a-z]+)*) [A-Z][a-z]+ [A-Z][a-z]+[^,\]]*, sent (\d\d):(\d\d)Z")
ARMED = re.compile(r"armed (\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ)")
COI = re.compile(r"\bCOI-(\d+)\b")
ROLE_IN_FILE = re.compile(r"assigned you the `([a-z-]+)` role")


def ts(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00"))


def texts(entry):
    """Yield (text, embedded) for each candidate input inside a user entry."""
    att = entry.get("attachment")
    if entry.get("type") == "attachment":
        if isinstance(att, dict) and att.get("type") == "queued_command" and not att.get("isMeta"):
            if isinstance(att.get("prompt"), str):
                yield att["prompt"], True
        return
    c = entry.get("message", {}).get("content")
    if isinstance(c, str):
        yield c, False
        return
    for part in c or []:
        if not isinstance(part, dict):
            continue
        if part.get("type") == "text":
            yield part.get("text", ""), False
        elif part.get("type") == "tool_result":
            body = part.get("content")
            if isinstance(body, list):
                body = " ".join(x.get("text", "") for x in body if isinstance(x, dict))
            if isinstance(body, str) and EMBED in body:
                msg = body.split(EMBED, 1)[1].split("\n\nThis is how Claude Code", 1)[0]
                yield msg.strip(), True


def unwrap(s):
    if s.startswith("<pasted_content"):
        return s.split(">", 1)[1].split("</pasted_content", 1)[0].lstrip()
    return s


def classify(text, my_role):
    t = text.lstrip()
    if t.startswith(("[from treehouse timer-", "[from treehouse watch-")):
        return "GATE", None
    if t.startswith(("[from treehouse answer-", "[from the owner")):
        return "KAI", None
    if t.startswith("[from "):
        m = PEER.match(t)
        if m and m.group(1) in ROLES:
            if my_role == "unknown":
                return "SEAT-role-unknown", m
            return ("SEAT" if m.group(1) != my_role else "SEAT-same-role"), m
        return "OTHER", None
    return "KAI-unstamped", None


def scan(path, role):
    fid = hashlib.sha256(os.path.realpath(path).encode()).hexdigest()[:12]
    rows = []
    entries = []
    for line in open(path, errors="replace"):
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if d.get("timestamp"):
            entries.append(d)
    if not entries:
        return rows, None
    stamps = [ts(e["timestamp"]) for e in entries]
    span = (min(stamps), max(stamps))
    last_kai_call = None
    for i, d in enumerate(entries):
        t = ts(d["timestamp"])
        if d.get("type") == "assistant":
            for part in d.get("message", {}).get("content") or []:
                if isinstance(part, dict) and part.get("type") == "tool_use":
                    name = part.get("name", "")
                    if name.startswith("mcp__treehouse__") and name[16:] in KAI_CALLS:
                        last_kai_call = t
            continue
        if d.get("type") not in ("user", "attachment") or d.get("isMeta"):
            continue
        if not (W0 <= t < W1):
            continue
        for text, embedded in texts(d):
            s = unwrap(text.lstrip())
            if not s or s.startswith(SKIP):
                continue
            cls, m = classify(s, role)
            ack = next((ts(e["timestamp"]) for e in entries[i + 1:]
                        if e.get("type") == "assistant"), None)
            wait = None
            if cls == "GATE":
                a = ARMED.search(s)
                wait = (t - ts(a.group(1))).total_seconds() / 60 if a else None
            elif cls in ("KAI", "KAI-unstamped"):
                if last_kai_call is not None:
                    wait = (t - last_kai_call).total_seconds() / 60
                else:
                    cls += "-unprompted"
            elif cls in ("SEAT", "SEAT-role-unknown") and ack is not None:
                sent = t.replace(hour=int(m.group(2)), minute=int(m.group(3)),
                                 second=0, microsecond=0)
                if sent > t:
                    sent -= dt.timedelta(days=1)
                wait = (ack - sent).total_seconds() / 60
            rows.append({"t": t.isoformat(), "cls": cls, "wait_min": wait,
                         "embedded": embedded, "role": role, "file": fid,
                         "coi": sorted(set(COI.findall(s))) if cls.startswith("SEAT") and cls != "SEAT-same-role" else []})
    return rows, span


def p(vals, q):
    v = sorted(vals)
    return v[max(0, -(-len(v) * q // 100) - 1)] if v else None


def from_dirs(roots):
    seen = {}
    for root in roots:
        for d, _, files in os.walk(root, followlinks=True):
            if "/subagents" in d:
                continue
            for f in files:
                if f.endswith(".jsonl"):
                    real = os.path.realpath(os.path.join(d, f))
                    if real not in seen:
                        m = ROLE_IN_FILE.search(open(real, errors="replace").read())
                        seen[real] = {"role": m.group(1) if m else "unknown"}
    return seen, {}


def main():
    if sys.argv[1] == "--dir":
        sys.argv = [sys.argv[0], None, sys.argv[2], *sys.argv[3:]]
        seen, excluded = from_dirs(sys.argv[3:])
        return report(seen, excluded)
    stores = json.load(open(sys.argv[1]))
    seen = {}
    excluded = {}
    for x in stores:
        start = x.get("started") or ""
        if not ("2026-12-20" <= start[:10] <= "2026-12-26"):
            continue
        if x.get("seat") != "claude" or not x.get("path"):
            k = f'{x.get("seat")}:{x.get("reason") or "no path"}'
            excluded[k] = excluded.get(k, 0) + 1
            continue
        seen.setdefault(x["path"], x)
    return report(seen, excluded)


def report(seen, excluded):
    rows, hours, roles = [], 0.0, {}
    for path, x in seen.items():
        r, span = scan(path, x.get("role"))
        rows += r
        if span:
            a, b = max(span[0], W0), min(span[1], W1)
            if b > a:
                hours += (b - a).total_seconds() / 3600
                roles[x.get("role")] = roles.get(x.get("role"), 0) + 1
    by = {}
    for r in rows:
        by.setdefault(r["cls"], []).append(r)
    table = {}
    for cls, rs in sorted(by.items()):
        w = [r["wait_min"] for r in rs if r["wait_min"] is not None]
        table[cls] = {"n": len(rs), "n_wait": len(w), "median_min": p(w, 50),
                      "p90_min": p(w, 90)}
    out = {"table": table,
           "coverage": {"stores": len(seen), "stores_with_window_time": sum(roles.values()),
                        "seat_hours": round(hours, 1), "stores_per_role": roles,
                        "excluded_sessions": excluded},
           "coi_refs": sorted({c for r in rows for c in r["coi"]}, key=int),
           "rows": rows}
    json.dump(out, open(sys.argv[2], "w"), indent=1)
    print(json.dumps({k: out[k] for k in ("table", "coverage")}, indent=1))
    print("coi_refs", len(out["coi_refs"]))


if __name__ == "__main__":
    main()
