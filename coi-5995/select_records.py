"""Amendment 3 C1 record set: COI refs from SEAT inputs in files that also hold a KAI input.

Usage: python3 -I select_records.py OUT_TXT HOST=OUT_JSON [HOST=OUT_JSON ...]
"""

import json
import sys

SEATS = {"SEAT", "SEAT-role-unknown"}
KAIS = {"KAI", "KAI-unstamped", "KAI-unprompted", "KAI-unstamped-unprompted"}
refs, files, kai_files = set(), set(), set()
for arg in sys.argv[2:]:
    host, path = arg.split("=", 1)
    rows = json.load(open(path))["rows"]
    for r in rows:
        if r["cls"] in KAIS:
            kai_files.add((host, r["file"]))
    for r in rows:
        key = (host, r["file"])
        if r["cls"] in SEATS and key in kai_files:
            files.add(key)
            refs.update(r["coi"])
ids = sorted(refs, key=int)
open(sys.argv[1], "w").write("".join(f"COI-{i}\n" for i in ids))
print("files_with_kai", len(kai_files), "files_selected", len(files), "records", len(ids))
