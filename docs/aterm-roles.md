# Role list

`aos-cli/roles/roles.json` is the one list of live roles, read by `aos-cli/roles` (`roles.Load`) and by nothing else. It holds the document-level `identity_adjectives` and, per role, the slug, display name, color, purpose, identity (name, pronouns), `pinned_by_default`, `denied_tools`, `auto_memory` and every seat (key, harness, name, pronouns, tier). A seat keeps its harness whether or not `agent-compose launch` can start it, and the launcher filters to the native ones.

- **Readers** - the picker, `--list`, the named-launch seat check, seat naming, bundles, the daemon's pin flag and the `seat_profile` check in `aos-cli/native_mcp_scope.go` all load it through that package. No aos process runs `agent-compose catalog roles`.
- **Why it lives in aos-cli** - aterm imports aos-cli, so aos-cli cannot import aterm, and `go:embed` cannot reach outside its package directory.
- **Why one file** - the fields are read together per role, and a second file would need a join that can only fail.
- **Seeded once** - from `agent-compose catalog roles --json` on 2026-12-27, live roles only. Edit the file from here on. Where the catalogue and `.agents/harness-launch-profiles.yaml` disagreed (`sysadmin-access`, `prod-manager`), the catalogue's seats were kept, because seats launch on them.
- **Fallback claude seats** - `researcher`, `game-design` and `frontend-design` list their designed harness (`hermes`, `crush`, `gptme`) first and a `claude` seat after it, because the designed harness is not one `agent-compose launch` starts and a role with no native seat refuses to launch (COI-6199). Their launch profiles pin `claude` as the default agent. Making the designed harnesses launchable is the follow-up, and the `claude` seat stays until it lands.
- **Archived roles** - `analyst`, `psych` and `reporter` are not listed. A `seat_profile` naming one is refused, so the host MCP inventory has to drop it in its own source.

See [aterm](aterm.md).

`auto_memory` turns Claude's auto memory on for a launch of the role, and absent reads false (COI-6470). The spec launch writes `autoMemoryEnabled` into the role's settings fragment from it, and a claude role that leaves it false also gets `Edit(**/.claude/projects/**/memory/**)` in `--disallowedTools` (`withRoleLaunchPolicy` in `aos-cli/native_launch_spec.go`). The host's `~/.claude/settings.json` carries no memory deny, because a deny beats any allow and would bind the roles that keep memory. `RETIRED_DENIED_PERMISSIONS` clears the old host rule from converged hosts. A caller's own `--settings` replaces the fragment, so only the flag carries the deny there.

`denied_tools` are the tool names a Claude or goose launch of that role removes, in Claude's spelling. The spec launch adds them to the composer's list and passes the union as `--disallowedTools` (`withRoleLaunchPolicy` in `aos-cli/native_launch_spec.go`). The fleet and host denials are a separate layer, the `permissions.deny` the host's `~/.claude/settings.json` carries. Claude unions the two, and a tool either layer denies stays denied whatever `--allowedTools` says.
