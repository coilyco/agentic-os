# Commit attribution at launch

A native launch sets up commit attribution in the environment, so every harness inherits it without a hook of its own.

## Contract

The host installs a `git` shim at `~/.local/libexec/agent-git-attribution/` and writes a `launch-env` file beside it. When that file exists, the launch:

* puts the shim directory on `PATH`
* sets `AGENT_GIT_ATTRIBUTION_HARNESS` to the harness name
* unsets `AGENT_GIT_ATTRIBUTION_COAUTHOR`, so a parent session's harness is not credited

With no `launch-env` file, the launch changes nothing. The role comes separately, from agent-compose's `AGENT_GIT_ATTRIBUTION_ROLE`.

The shim owns what a commit gets (author and trailers), and the host's rollout installs it. A harness started outside `aos` does not get this environment.

## Beside the git guard

Both the shim and umbra's guard are named `git`. The guard passes on only the `PATH` that follows its own directory, and the shim drops its own directory when it attributes, so neither order loops or attributes twice.

## See also

* [Native session shadow](native-shadow.md)
