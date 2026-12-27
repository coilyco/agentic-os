#!/usr/bin/env python3
"""Stop hook: a seat that states a rule must say where it wrote it down (COI-5144).

Finds a rule claim ("from now on", "going forward", "standing rule") in the final
assistant message with no commit sha, pull request or repo path anywhere in it, and
blocks the stop once so the seat writes the rule into the owning AGENTS.md or skill,
or rewords the claim. Regex only, no model. Reads Claude Code's or goose's hook JSON
on stdin and passes the stop when it fails itself. Limits: tooling-aosguard
references/rule-claim-guard.md.
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from rule_claims import CLAIM, uncited_claims  # noqa: E402

REASON = """\
Your last message states a rule ("{phrase}") and cites no place it was written. A rule \
that lives only in this conversation is gone when the session ends.

Do one of these, then finish:
* Write the rule into the AGENTS.md or skill that owns it, commit and push it, and cite \
the commit sha, pull request or file path in your closing message.
* Reword the claim so it does not promise a rule, such as "this time I will".\
"""


def refusal(message: object) -> str:
    """The block reason for a final message, empty when it passes."""
    if not isinstance(message, str):
        return ""
    claims = uncited_claims(message)
    if not claims:
        return ""
    return REASON.format(phrase=CLAIM.search(claims[0]).group(0).lower())


def blocked_marker(session_id: object) -> Path:
    """goose sends no stop_hook_active, so a block leaves this for the next stop."""
    name = re.sub(r"[^A-Za-z0-9_-]", "_", str(session_id))
    return Path.home() / ".local/state/agentic-os/rule-claim-guard" / f"blocked-{name}"


def span(rule: str, surface: str) -> None:
    """Report a block to telemetry. A failure to do so never changes the verdict."""
    try:
        sys.path.insert(0, str(Path(__file__).resolve().parent / "fs-shims"))
        from refusal_span import emit

        emit("rule-claim-guard", rule, surface, "Stop")
    except BaseException:  # noqa: BLE001 - telemetry is best effort
        pass


def main() -> int:
    try:
        payload = json.load(sys.stdin)
        # goose names the event "event", Claude Code "hook_event_name".
        marker = blocked_marker(payload.get("session_id")) if "event" in payload else None
        # Block once: a continuation this hook caused is never blocked a second time.
        if marker and (payload["event"] == "UserPromptSubmit" or marker.exists()):
            marker.unlink(missing_ok=True)
            return 0
        if payload.get("stop_hook_active"):
            return 0
        reason = refusal(payload.get("last_assistant_message"))
        if marker and reason:
            # Unwritable means unblockable: goose would refuse the same stop again.
            marker.parent.mkdir(parents=True, exist_ok=True)
            marker.touch()
    except Exception as error:  # noqa: BLE001 - a broken guard fails open
        print(f"seat_rule_claim_guard: passed the stop, it could not read it: {error}", file=sys.stderr)
        return 0
    if reason:
        span("uncited-rule-claim", "goose-hook" if marker else "claude-hook")
        print(json.dumps({"decision": "block", "reason": reason}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
