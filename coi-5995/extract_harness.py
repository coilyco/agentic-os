"""Amendment 3a fallback: copy raw QueryIssueActivity results from a transcript to pages.

Usage: python3 -I extract_harness.py TRANSCRIPT_JSONL RAW_DIR [SINCE_ISO]
Each harness call's raw tool_result text becomes one page in linear_dwell.py's format,
matched to its call by tool_use id. Only calls at or after SINCE_ISO are taken.
"""

import json
import os
import sys

NAME = "mcp__linear__QueryIssueActivity"


def main():
    src, raw = sys.argv[1], sys.argv[2]
    since = sys.argv[3] if len(sys.argv) > 3 else ""
    os.makedirs(raw, exist_ok=True)
    calls, n = {}, 0
    for line in open(src, errors="replace"):
        d = json.loads(line)
        content = d.get("message", {}).get("content")
        if not isinstance(content, list):
            continue
        for c in content:
            if c.get("type") == "tool_use" and c.get("name") == NAME:
                if d.get("timestamp", "") >= since:
                    calls[c["id"]] = (c["input"], d.get("timestamp"))
            elif c.get("type") == "tool_result" and c.get("tool_use_id") in calls:
                args, at = calls.pop(c["tool_use_id"])
                body = c.get("content")
                text = body if isinstance(body, str) else "".join(
                    x.get("text", "") for x in body or [] if isinstance(x, dict))
                ids = [i["id"] for i in args.get("issues", [])]
                page = {"ids": ids, "skip": args.get("skip", 0), "rc": 1 if c.get("is_error") else 0,
                        "stdout": text, "stderr": "", "at": at, "source": "harness"}
                out = os.path.join(raw, f"h{n:03d}-{c['tool_use_id'][-8:]}.json")
                json.dump(page, open(out, "w"))
                n += 1
    print("pages", n)


if __name__ == "__main__":
    main()
