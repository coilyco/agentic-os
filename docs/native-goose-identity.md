# Goose launch identity

What a spec launch (`AOS_LAUNCH_SPEC=1`, [harness configuration](native-harness-config.md)) gives a goose seat.

## Seat name

`--name <seat>` goes after the session verb, goose's `-n/--name`. It is left off a resume or a caller's own name.

## Denied tools

The spec's `denied_tools` land in the seat's own `<runtime home>/.config/goose/permission.yaml` as `user.never_allow`. A session home links the host's config entries, so aos merges the host file's content and replaces the link by rename. It never writes through it. A launch with no runtime home of its own, a `GOOSE_PATH_ROOT`, or a config directory that resolves outside the home writes nothing and says so.

Claude's spelling is translated. `mcp__<server>__<tool>` becomes `<server>__<tool>`, which goose 1.63 matched for a stdio extension named `<server>`. A bare name stays, and a whole server or a pattern such as `Bash(rm:*)` has no exact goose name and is left out. An HTTP extension's goose name is unverified. The fleet set today is Claude-only names, so goose has no tool matching it.

## Goose ignores the deny in auto mode

**Goose enforces `never_allow` only when `GOOSE_MODE` is `approve` or `smart_approve`.** In its default `auto` mode every tool is allowed before the list is read (`permission_inspector.rs`, goose v1.63.0), and fleet goose seats run in `auto`, so the file is inert today. Moving a seat off `auto` also turns every other tool into an approval prompt, and a headless `goose run` stops on the first one. That mode is a policy decision (COI-5596).

## Check

`GOOSE_ENFORCEMENT_BIN=<a goose binary> just aos-test` runs `TestComposedGooseSeatRefusesADeniedTool` against a stub model and a stub MCP server. In approve mode a denied tool is refused and the server is never called, an undenied one stops for approval, and in auto mode the denied one runs.
