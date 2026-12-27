# MCP bridge

`aos mcp-bridge --server <name> [--inventory <mcporter.json>]` serves one inventory MCP server over stdio. The code is `aos-cli/mcpbridge/` with the verb in `aos-cli/mcp_bridge.go`.

Goose's URL flag carries no header, so a server that needs one mounts as a stdio extension running this verb. It reads the server's `url` or `baseUrl` and `headers` from `~/.mcporter/mcporter.json` (under `AOS_NATIVE_CANONICAL_HOME` when set), and expands `${VAR}`, `${VAR:-default}` and `${HOME}` in memory, so no secret reaches argv. A header whose variables are all unset is left out and named on stderr, and the server then starts unauthenticated. The server's `allowedTools`, when set, narrows what the seat is offered. It trims a small model's context and is not a permission. Stdout carries protocol alone.

The goose argv that names this verb is still rendered by `agent-compose`, which runs its own copy of the bridge until `agent-compose mcp-bridge` is removed (COI-4978). The verb and the copy take the same flags, so a caller changes the binary and nothing else.
