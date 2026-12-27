# Phase 2 - Hydration

For each candidate from phase 1, search the two public catalogs over the web
first. Neither search needs an MCP server.

- **Skills:** search SkillsMP through its documented API, with the user's own
  SkillsMP API key in `SKILLSMP_API_KEY`. Pass the key on stdin so it stays out
  of the process list, and never print it:

  ```sh
  printf 'header = "Authorization: Bearer %s"\n' "$SKILLSMP_API_KEY" |
    curl -sS -K - 'https://skillsmp.com/api/v1/skills/search?q=<query>&limit=20'
  ```

  **Never call `/api/` search without that key.** The site's `robots.txt` closes
  `/api/` to automated fetches, and the user's key on the documented API is what
  makes the call legitimate. With no key, use only SkillsMP's public pages,
  found with a web search limited to skillsmp.com.

  Try the bare name and one or two intent-oriented query variants. Take the top
  result when it is a strong match and record several when the name is
  ambiguous. The key's plan sets a daily or monthly allowance, so give every
  candidate one query before spending variants.
  <https://skillsmp.com/api/llms.txt> holds the current contract.
- **MCP servers:** web fetch `https://glama.ai/mcp/servers?query=<query>`. Each
  result links to `https://glama.ai/mcp/servers/<namespace>/<slug>`, so fetch
  that listing for an exact match. Narrow a broad result set with a more
  specific query rather than paging through it.

URL-encode each query. SkillsMP and Glama are the primary data sources for this
phase, so do not skip a catalog because a category looks familiar.

After the catalog pass, cross-check:

- The obvious first-party repository (`<vendor>/mcp-server-<vendor>`,
  `<vendor>labs/mcp`, and similar) for provenance and current support.
- Two or three well-known curated lists
  (travisvn/awesome-claude-skills, ComposioHQ/awesome-claude-skills,
  claudefa.st's MCP list) as a gap-filling backstop.

These backstops verify registry results and fill holes. They never replace
the primary SkillsMP or Glama search.

For well-trodden infra and vendor categories such as Prometheus, Grafana,
Cloudflare, AWS, and Chrome DevTools, always perform the first-party
cross-check after searching Glama. Glama free-text results can be
recency- or spam-polluted and can miss an established first-party server.
For niche and long-tail servers, Glama is often the strongest discovery
surface, while the backstops may have no entry at all.

If a catalog refuses the request, is over quota, or returns a page you cannot
read, record `source_status: unavailable` for it and stop querying it. Do not
work around a refusal. A backstop or a general web search does not become the
primary source by substitution.

Hydrate each into: `Org / Name / Url / Description (1 sentence)`. Keep
the original bare name in a `bare_name` field for traceability.

**Do not filter Codex/Claude/OpenCode-only entries.** the human uses all three.

If hydration fails (no match anywhere), keep the entry with
`hydration: not_found`. Speculative entries from phase 1 stay
unhydrated by definition - record them as `hydration: speculative` with
the nudge intact.

**Dedup against existing installs.** Before emitting the hydrated file,
read `<personal-os-repo>/config/mcporter.json` (existing MCP entries) and both
`<personal-os-repo>/.agents/skills/` and
`<personal-os-repo>/.agents/composed/` (existing skill sources). For each
candidate, fuzzy-match against installed names and aliases. If a probable
duplicate is found, mark the entry `dedup: existing` and include the
matched name in a `matches:` field. Dedup'd entries skip phase 4 audit
and phase 5 presentation but stay in the file for visibility (eg.
"sentry-mcp surfaced but you already have it").

Output: `YYYY-MM-DD-capability-scout-2-hydrated.yaml`.
