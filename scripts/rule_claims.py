"""The rule-claim matcher shared by the Stop guard and the transcript audit (COI-5144).

A seat that says "from now on" has promised something the next session never loads
unless it was written down. This module decides, with regexes and no model, whether
a message makes that promise and whether it names where the rule was written.
Doctrine and limits: tooling-aosguard references/rule-claim-guard.md.
"""
from __future__ import annotations

import re

CLAIM = re.compile(
    r"\b(?:from now on|going forward|the rule now|as the rule|standing rule"
    r"|I(?:['’]ll| will) make (?:it|that|this) the (?:standing )?rule)\b",
    re.I,
)

# A written home is a commit, a pull request or a repo path. A tracker ref is not one:
# a Linear comment is the very place a rule has been dying.
SHA = re.compile(r"\b(?=[0-9a-f]*\d)(?=[0-9a-f]*[a-f])[0-9a-f]{7,40}\b")
PULL_REQUEST = re.compile(r"(?<!&)#\d+\b|/pull/\d+|\bPRs?\s+\d+")
PATH = re.compile(
    r"(?:[\w.~-]+/)+[\w.-]+\.(?:md|py|go|ts|json|ya?ml|toml|sh|kdl)\b"
    r"|\b(?:AGENTS|SKILL|COMPOSED|CLAUDE|README)\.md\b"
    r"|\.agents/(?:skills|composed)/[\w-]+"
)

FENCE = re.compile(r"```.*?```", re.S)
INLINE_CODE = re.compile(r"`[^`\n]*`")
SENTENCE_END = re.compile(r"(?<=[.!?])\s+|\n+")


def is_cited(text: str) -> bool:
    return any(pattern.search(text) for pattern in (SHA, PULL_REQUEST, PATH))


def prose(text: str) -> str:
    """What the seat said in its own voice: no code, and no line it quoted from someone else."""
    text = INLINE_CODE.sub(" ", FENCE.sub(" ", text))
    return "\n".join(line for line in text.splitlines() if not line.lstrip().startswith(">"))


def claim_sentences(text: str) -> list[str]:
    """Each sentence of the seat's own prose that makes a rule claim."""
    sentences = (part.strip() for part in SENTENCE_END.split(prose(text)))
    return [sentence for sentence in sentences if CLAIM.search(sentence)]


def uncited_claims(text: str) -> list[str]:
    """The claim sentences of a message that names no written home anywhere in it."""
    claims = claim_sentences(text)
    return [] if not claims or is_cited(text) else claims
