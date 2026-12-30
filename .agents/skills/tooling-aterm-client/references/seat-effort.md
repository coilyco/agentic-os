# Seat effort level

A seat's effort level is set for one session, never saved. Claude is the one harness with a level, so codex, goose and opencode refuse with a named error, as their launch profiles do.

* **Launch** - `treehouse send --launch|--new --effort <low|medium|high|xhigh|max> <role> "<brief>"`, or `treehouse --effort <level> <role>`, opens the seat with claude's own `--effort`. The role's roster level stays as it is. A `--launch` that finds a live seat refuses, since it has no seat to open. A host without the `effort` feature refuses first.
* **Live seat** - `treehouse effort <self|seat> <level>` and the `set_effort` MCP tool. The daemon types `/effort` as input (never as a stamped message), walks claude's slider with the arrow keys, presses its `s` (this session only) key, and reads `Set effort level to X (this session only)` back. It errors when claude did not say so.
* **Why the slider** - claude saves a level typed after `/effort`, and Enter on the slider, to the user settings every seat on the host reads. Only the slider's `s` key and `--effort` stay inside one session, and `max` is always session only. Checked against claude 2.1.358 by driving the slider in tmux and diffing the settings file.
* **Who** - a seat sets its own with `self`. The `prod-director` role and the operator's client set any seat's. It refuses a seat on a prompt, one holding Kai's draft or recent typing, and a name not listed first, as `clear` does ([the daemon](../../../../docs/aterm-daemon.md)).
* **Reading it back** - `list_agents` shows the level as `harness.effort`, from the screen mark and the transcript's own answer.
