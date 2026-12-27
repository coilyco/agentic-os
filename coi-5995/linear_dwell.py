"""Amendment 3 C2 and C3: pull Linear history through mcporter, then compute In Review dwell.

Usage: python3 -I linear_dwell.py pull IDS_TXT RAW_DIR
       python3 -I linear_dwell.py dwell IDS_TXT RAW_DIR OUT_JSON
"""

import datetime as dt
import json
import os
import re
import subprocess
import sys
import time

W0, W1 = "2026-12-20T00:00:00Z", "2026-12-27T00:00:00Z"
GAP = 120
STATUS = re.compile(r'Changed status from "([^"]*)" to "([^"]*)"')


def call(ids, skip):
    args = {"issues": [{"id": i} for i in ids], "include": ["history"], "limit": 100,
            "skip": skip, "dateRange": {"from": W0, "to": W1}}
    p = subprocess.run(["mcporter", "call", "linear.QueryIssueActivity", "--args",
                        json.dumps(args), "--output", "json"],
                       capture_output=True, text=True, timeout=300)
    return p.returncode, p.stdout, p.stderr


def pull(ids_path, raw):
    os.makedirs(raw, exist_ok=True)
    ids = open(ids_path).read().split()
    batches = [ids[i:i + 10] for i in range(0, len(ids), 10)]
    last = 0.0
    for b, batch in enumerate(batches):
        skip = 0
        while True:
            out = os.path.join(raw, f"b{b:03d}-s{skip:04d}.json")
            if os.path.exists(out):
                break
            time.sleep(max(0.0, last + GAP - time.time()))
            last = time.time()
            rc, so, se = call(batch, skip)
            json.dump({"ids": batch, "skip": skip, "rc": rc, "stdout": so, "stderr": se[-2000:],
                       "at": dt.datetime.now(dt.timezone.utc).isoformat()}, open(out, "w"))
            print(out, "rc", rc, flush=True)
            if "429" in se or "rate" in se.lower():
                time.sleep(600)
            more = rc == 0 and '"hasMore":true' in so.replace(" ", "")
            if not more:
                break
            skip += 100


def ts(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00"))


def timelines(raw):
    """Map identifier to its status changes, from every saved page."""
    got, errored = {}, set()
    for f in sorted(x for x in os.listdir(raw) if x.endswith(".json")):
        page = json.load(open(os.path.join(raw, f)))
        if page["rc"] != 0:
            errored.update(page["ids"])
            continue
        body = json.loads(page["stdout"])
        items = body if isinstance(body, list) else [body]
        for it in items:
            if isinstance(it, dict) and "content" in it:
                for c in it["content"]:
                    if c.get("type") == "text":
                        items.append(json.loads(c["text"]))
                continue
            for issue in (it.get("results") or it.get("issues") or [it]) if isinstance(it, dict) else []:
                ident = (issue.get("issue") or {}).get("identifier")
                if not ident:
                    continue
                for e in issue.get("timeline") or []:
                    m = STATUS.search(e.get("description") or "")
                    if e.get("type") == "status_change" and m:
                        got.setdefault(ident, []).append((e["at"], m.group(1), m.group(2)))
                got.setdefault(ident, [])
    return got, errored


def dwell(ids_path, raw, out):
    ids = open(ids_path).read().split()
    got, errored = timelines(raw)
    w0, w1 = ts(W0), ts(W1)
    per = {}
    for i in ids:
        if i not in got:
            continue
        ch = sorted(got[i])
        total, start = 0.0, None
        if ch and ch[0][1] == "In Review":
            start = w0
        def span(a, b):
            return max(0.0, (min(b, w1) - max(a, w0)).total_seconds() / 60)

        for at, frm, to in ch:
            t = ts(at)
            if frm == "In Review" and start is not None:
                total += span(start, t)
                start = None
            if to == "In Review":
                start = t
        if start is not None:
            total += span(start, w1)
        per[i] = round(total, 2)
    pos = sorted(v for v in per.values() if v > 0)

    def p(q):
        return pos[max(0, -(-len(pos) * q // 100) - 1)] if pos else None

    res = {"records": len(ids), "pulled": len(per), "errored": sorted(set(ids) & errored),
           "missing": sorted(set(ids) - set(per) - errored), "zero": sum(v == 0 for v in per.values()),
           "positive": len(pos), "median_min": p(50), "p90_min": p(90), "per_record": per}
    json.dump(res, open(out, "w"), indent=1)
    print({k: v for k, v in res.items() if k != "per_record"})


if __name__ == "__main__":
    if sys.argv[1] == "pull":
        pull(sys.argv[2], sys.argv[3])
    else:
        dwell(sys.argv[2], sys.argv[3], sys.argv[4])
