#!/usr/bin/env python3
"""leak-guard ruleset: terms held as hex, decoded only in memory by the check.

Each rule bans a term in a scope. The term is lowercase hex, so a plain
`rg <term>` over this file finds nothing and the ruleset honours the guard it
drives. Add one without it touching shell history with `leak-guard-encode`.
Fields: id, term_hex, repos, allow_globs, only_globs, word_boundary,
case_sensitive, message. Never name the term in a message.
See docs/pre-commit-hygiene.md.
"""
from __future__ import annotations

RULES: list[dict] = [
    # Sensitive data: an employer name should never be grep-bait. Public bio
    # surfaces are allowlisted pending a decode-at-build step (docs/leak-guard).
    {
        "id": "employer-name",
        "term_hex": "6b617077696e67",
        "repos": None,
        "allow_globs": [
            "**/resume.md",
            "**/service_history.md",
            "docs/substrate.md",
            "data/repo-digests/**",
        ],
        "message": (
            "employer name is grep-bait here. Resolve it at run time from SSM / "
            "$AOS_HOST_CLASS (see infrastructure agent-compose), or for a public "
            "bio surface migrate to the decode-at-build step and allowlist it."
        ),
    },
    # Sensitive data: an opaque tailnet suffix identifies a private host and is
    # grep-bait in tracked config - dial via a run-time env var.
    {
        "id": "tailnet-suffix-tower",
        "term_hex": "7461696c303961343162",
        "repos": None,
        "allow_globs": [],
        "message": (
            "an opaque tailnet suffix is grep-bait in tracked content. Dial the "
            "host through a run-time env var (e.g. ${OLLAMA_BASE_URL}) resolved "
            "from SSM (/coilysiren/<repo>/read/<tail>), or use a <PLACEHOLDER> in "
            "docs - never the literal tailnet FQDN."
        ),
    },
    # Private -> public leak: the public front-page README must not name the
    # private bridge repo (internal tooling may enumerate siblings everywhere).
    {
        "id": "bridge-in-public-readme",
        "term_hex": "6167656e7469632d6f732d6b6169",
        "repos": ["agentic-os"],
        "only_globs": ["README.md"],
        "message": (
            "public README front-page names a private bridge repo. Describe the "
            "overlay generically (a private overlay repo); internal tooling/docs "
            "may still enumerate siblings."
        ),
    },
    # Dependency cycle: a public skill naming LUCA (private substrate consuming
    # this repo's hooks) closes the cycle.
    {
        "id": "luca-in-public-skills",
        "term_hex": "6c756361",
        "repos": ["agentic-os"],
        "only_globs": [".agents/skills/**"],
        "allow_globs": [],
        "message": (
            "public agentic-os skill names LUCA, a private observability "
            "substrate that consumes this repo's hooks - a dependency cycle. "
            "Keep OTel/observability content generic here and move LUCA-specific "
            "detail into a private overlay surface."
        ),
    },
    # Dependency cycle: ban the umbra -> ward direction (umbra is the lower
    # layer). Manifest-scoped, because prose names the consumer legitimately.
    {
        "id": "umbra-ward-cycle",
        "term_hex": "77617264",
        "repos": ["umbra", "cli-guard"],
        "allow_globs": [],
        "only_globs": ["go.mod", "go.sum"],
        "message": (
            "umbra references ward, closing a dependency cycle (ward already "
            "depends on umbra). Drop the back-reference so the edge stays "
            "one-way."
        ),
    },
]
