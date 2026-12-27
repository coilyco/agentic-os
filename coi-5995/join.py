"""Join per-host handoff_wait outputs into one table, same percentile rule as handoff_wait."""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from handoff_wait import p  # noqa: E402

rows, cov = [], {}
for path in sys.argv[2:]:
    o = json.load(open(path))
    rows += o["rows"]
    cov[path.rsplit("/", 1)[-1]] = o["coverage"]
by = {}
for r in rows:
    by.setdefault(r["cls"], []).append(r["wait_min"])
table = {}
for cls, ws in sorted(by.items()):
    w = [x for x in ws if x is not None]
    table[cls] = {"n": len(ws), "n_wait": len(w), "median_min": p(w, 50), "p90_min": p(w, 90)}
refs = sorted({c for r in rows for c in r["coi"]}, key=int)
out = {"inputs": sys.argv[2:], "table": table, "coverage": cov, "coi_refs": refs}
json.dump(out, open(sys.argv[1], "w"), indent=1)
for cls, v in table.items():
    med = None if v["median_min"] is None else round(v["median_min"], 1)
    p90 = None if v["p90_min"] is None else round(v["p90_min"], 1)
    print(cls, "n", v["n"], "n_wait", v["n_wait"], "median", med, "p90", p90)
print("coi_refs", len(refs))
