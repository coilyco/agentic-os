"""COI-4764 raw counts from events-final.jsonl: per ev type, per role, per UTC hour."""

import collections
import json
import sys

rows = [json.loads(ln) for ln in open(sys.argv[1])]
by_ev = collections.Counter(r["ev"] for r in rows)
by_role = collections.Counter(
    (r["ev"], r.get("role") or "-") for r in rows if r["ev"] in ("ask", "notify", "enter", "exit")
)
by_hour = collections.Counter(
    (r["t"][11:13], r["ev"]) for r in rows if r["ev"] in ("ask", "notify", "enter", "exit", "other")
)
ticks = [r for r in rows if r["ev"] == "mesh_tick"]
print("ev:", dict(sorted(by_ev.items())))
print("role:", {f"{e}/{ro}": n for (e, ro), n in sorted(by_role.items())})
for h in sorted({h for h, _ in by_hour}):
    print(f"hour {h}Z:", {e: n for (hh, e), n in sorted(by_hour.items()) if hh == h})
print("mesh_tick max remote_held:", max(t["remote_held"] for t in ticks), "n:", len(ticks))
print("errors:", [(r["t"], r.get("where")) for r in rows if r["ev"] == "error"])
for r in rows:
    if r["ev"] in ("enter", "exit", "notify"):
        print(r["t"], r["ev"], r.get("role"), r.get("state") or r.get("title") or r.get("gone"))
