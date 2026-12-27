# MCP bridge

`aos mcp-bridge --server <name> [--inventory <mcporter.json>]` serves one inventory MCP server over stdio. The code is `aos-cli/mcpbridge/` with the verb in `aos-cli/mcp_bridge.go`.

Goose's URL flag carries no header, so a server that needs one mounts as a stdio extension running this verb. It reads the server's `url` or `baseUrl` and `headers` from `~/.mcporter/mcporter.json` (under `AOS_NATIVE_CANONICAL_HOME` when set), and expands `${VAR}`, `${VAR:-default}` and `${HOME}` in memory, so no secret reaches argv. A header whose variables are all unset is left out and named on stderr, and the server then starts unauthenticated. The server's `allowedTools`, when set, narrows what the seat is offered. It trims a small model's context and is not a permission. Stdout carries protocol alone.

A spec-mode goose launch (`AOS_LAUNCH_SPEC=1`) renders `aos mcp-bridge --server <name> --inventory <file>` for each server with headers or `allowedTools`, naming aos by a path that survives a Homebrew upgrade (`AOS_BIN` first, then the invoked path, then the `opt` and `bin` links, since `brew cleanup` removes the Cellar path under a live seat). A goose launch with no resolvable aos path leaves a headered server out and names it. `agent-compose launch` renders its own copy of this bridge for the non-spec path, so `agent-compose mcp-bridge` stays until launch leaves agent-compose (COI-4978).

## claude.ai connectors

A spec-mode Claude launch (`AOS_LAUNCH_SPEC=1`) runs behind an `allowedMcpServers` allowlist in place of `--strict-mcp-config`, because strict mode hides the claude.ai connectors. The allowlist lists each inventory server, then each connector in `aos-cli/claude_ai_connectors.yaml`. The file is embedded in the binary and read by one loader, `loadClaudeAIConnectors` in `aos-cli/native_mcp_connectors.go`, which refuses an unknown key, a non-https url, and a repeated url.

* **Every native seat gets every row.** Role scoping of MCP is dropped (Kai, 2026-12-14, COI-5016), so no role selects among rows, and writes are included.
* **Claude Docs has no row.** Pages go through Treehouse and Notion (COI-5467).
* **The Google rows stay.** They are the personal account, and the fleet's own Google server is a different one.
* **Some rows need sign-in on the account.** The row stays so each works once Kai authenticates (exe.dev, Readwise, Sonos, Axiom, Teable).
* **`deny` lists tool names kept out of the session.** They merge into the settings file's `permissions.deny`. Every row is empty today.

A caller's own `--settings` cannot merge the allowlist, so that launch stays strict and has no connectors, with a line on stderr saying so. Only Claude takes the allowlist. Other harnesses ignore the table.

`agent-compose launch` still carries its own copy of this table for the non-spec path until launch leaves agent-compose (COI-4978), so a row changes in both until then.
