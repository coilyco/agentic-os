# /// script
# requires-python = ">=3.12"
# ///
"""Vendor the composer's emoji shortcodes from one pinned gemoji commit.

Writes src/lib/vendor/gemoji.json (emoji and aliases only, in gemoji's Unicode order)
and its MIT licence beside it. The client never fetches emoji data at runtime.
Reference: tooling-aterm-client, references/features.md, "Emoji in the composer".
"""
import hashlib
import json
import urllib.request
from pathlib import Path

COMMIT = "5476a66d2794e0d1551b1f96e449afc72e9f7bec"  # tag v4.1.0
BASE = f"https://raw.githubusercontent.com/github/gemoji/{COMMIT}"
PINS = {
    "db/emoji.json": "b174ae2aeb321b52f64adb9ff412f966a7f338839d780784dd15dcad702c2dd6",
    "LICENSE": "7ea1d1fd0602e6623b9a65e791499a0ea5a2f5f60f91bfad78cbaeee19da26e6",
}
OUT = Path(__file__).resolve().parent.parent / "src" / "lib" / "vendor"


def fetch(path: str) -> bytes:
    with urllib.request.urlopen(f"{BASE}/{path}", timeout=30) as response:
        body = response.read()
    digest = hashlib.sha256(body).hexdigest()
    if digest != PINS[path]:
        raise SystemExit(f"{path}: sha256 {digest} does not match the pin {PINS[path]}")
    return body


def main() -> None:
    rows = [[entry["emoji"], *entry["aliases"]] for entry in json.loads(fetch("db/emoji.json"))]
    OUT.mkdir(parents=True, exist_ok=True)
    text = "[\n" + ",\n".join(json.dumps(row, ensure_ascii=False) for row in rows) + "\n]\n"
    (OUT / "gemoji.json").write_text(text, encoding="utf-8")
    (OUT / "gemoji.LICENSE").write_bytes(fetch("LICENSE"))
    print(f"wrote {len(rows)} emoji from gemoji {COMMIT[:12]}")


if __name__ == "__main__":
    main()
