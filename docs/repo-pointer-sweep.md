# Repo pointer sweep and banner note

Back to [docs/FEATURES.md](FEATURES.md).

## The sweep (COI-30)

The `repo-pointer-skills` hook is offline. It re-renders each `repo-<name>` pointer from the pointer's own description, so a stale description is byte-perfect and passes forever. `just sweep-repo-pointers` is the online half. For each workspace repo it takes the pointers that name that checkout, fetches the live description and topics with `gh repo view`, and compares them with what `build_description` makes of them.

* exit 0 - every pointer matches GitHub.
* exit 1 - a description differs. The report prints both strings.
* exit 2 - a fetch failed (no `gh`, a timeout, a non-zero exit, no JSON). A failed fetch is never read as a match.
* `--write` regenerates each differing pointer. It writes nothing when any fetch failed, so a partial sweep cannot commit stale content.

A copy of another repo's pointer is skipped, since that repo's own checkout is where its description gets compared.

## The banner note (COI-107)

A repo whose GitHub description opens with the tagline on its banner art needs that said where an agent reads it. `generate_repo_pointer_skill` appends a `## Banner` note when `detect_banner` finds `assets/banner/<image>` or `assets/banner*.<image>` in the checkout. It links the first `docs/*banner*.md` when one exists. The note states no ceiling, because the limit follows each product's heading and tagline, so the numbers stay in the product repo's own doc.

The hook compares a pointer that names its own checkout against that tree, so a missing or stale note fails. It takes a projected copy of another repo's pointer as committed. `--no-banner` skips the scan when the pointer is written into a different checkout.
