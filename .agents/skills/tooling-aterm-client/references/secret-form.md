# Secret form

A seat asks for a secret with the `ask_secret` MCP tool (`ssm_path`, a one-line `note`). The daemon shows the form to every client, a person types the value, and the daemon writes it to SSM. The value never enters the seat's session, a terminal or a transcript (COI-5710).

* **Frames** - `secret_ask` from the seat (token, `secret_path`, `text`), `secret_ask` to clients with a `secret_ask` object (id, session, from, path, note), `secret_answer` or `secret_cancel` back with `ask_id` (and `secret` on an answer), then `secret_stored`, `secret_cancelled` and `secret_settled`. Feature `secret-form`. A client that attaches late is replayed the pending ones.
* **Where it writes** - Only under the prefix in the daemon's `ATERM_SECRET_SSM_PREFIX`. With it unset the form is off and the seat is told so. The write uses `aws ssm put-parameter` with a SecureString and no `--overwrite`, so an existing parameter is refused. The value goes through a mode 600 file, never argv.
* **Who may answer** - A client outside every session, judged by the typing guard. A seat cannot answer its own form. A failed write keeps the form showing for another try.
* **What is kept** - Pending asks live in memory only, so a daemon restart drops them and the seat's call ends. The value is in no frame the daemon sends and no log line, which `daemon_secret_test.go` checks.
* **The seat reads it back** - By the path, from SSM, with its own credentials. The form grants no read.
* **The card** - `SecretCard.svelte` in the notification stack: a password field, Save, and Dismiss (cancel). The field clears on Save, a refused write shows its reason on the card, and `src/journeys/secret-form.dom.test.ts` runs it against the mock daemon's `secrets` option.
