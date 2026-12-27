# Role list

Only the name registry moved off the catalogue. `aterm/roles.json` holds slug, display name and color. Each role's seats (harness, name, pronouns, tier), identity name, purpose and `pinned_by_default` still come from `agent-compose catalog roles --json`, because they feed the picker, `--list`, seat naming and the daemon, and the launch profiles disagree with the catalogue for `sysadmin-access` and `prod-manager`. The catalogue's `personalities` and `archived` are no longer carried, and `aos-cli/native_mcp_scope.go` still reads the full catalogue because the host MCP inventory names archived roles in `seat_profile`. These go when launch leaves agent-compose.

See [aterm](aterm.md).
