# AWS, gcloud and Claude Code logins

`treehouse login aws`, `gcloud` or `claude` renews an operator login, approved
from whatever device the person holds. No link or code enters a seat's transcript (COI-4701).

This is not the [sign-in card](login.md) for a seat's own harness, which reads terminal screens.

## What happens

1. A seat or job runs the verb. The daemon starts the CLI itself, outside every seat, so it
   holds the CLI's stdin.
2. The daemon reads the sign-in link from the output and pings the person: a `notify` frame,
   and a push tagged `treehouse-login-<provider>`. It skips the coordinator gate on `notify`,
   because the words are the daemon's own.
3. The client shows a card. A locked device is told to unlock first.
4. The person approves on the provider's page. For gcloud and claude they paste the page's code into
   the card, and the daemon writes it to stdin.
5. The verb exits 0 once the CLI does.

The commands are `aws sso login --use-device-code --no-browser --sso-session <name>` and
`gcloud auth login --no-launch-browser --update-adc`. The second renews application default
credentials in the same sign-in.

Claude Code runs `claude auth login` with `CLAUDE_CONFIG_DIR` set to `~/.claude-seats`, the
config dir every native seat shares (its Keychain item is keyed by that path), so one
renewal covers every seat on the host. Its page shows `code#state`, which the card takes whole.
Run it before the sign-in ends, since `claude -p` names the date.

`--sso-session` is needed only when the AWS config names more than one.

## Frames

* `login_start` - `provider`, and `sso_session` for AWS. A seat adds its token.
* `logins` - asks for the list. Every reply to these four is `logins`, and each change is
  pushed to subscribed clients with no id.
* `login_code` - `login_id` and `login_code`.
* `login_cancel` - `login_id`.

The welcome lists `operator-login`.

## Guards

* The link and the user code reach only a connection that may type: an unlocked remote
  device, or a local process outside every seat.
* Only that connection may answer or cancel. A remote device must be unlocked to start one.
* A link must be on the provider's own sign-in hosts, or no card shows it.
* A pasted code is one token of URL-safe characters and `#`. It is written once and never logged.
* One login a provider. A second ask joins it, so many seats ping once. A new one waits a
  minute after the last ended, and one nobody finishes ends after 15 minutes.

## Trying it

Never run a real login to test this. The daemon tests put a stand-in `aws`, `gcloud` and `claude` on
`PATH` that print what the real ones do, and the dev Mock host shows both cards at
`?logins=1`.

## Not yet

An expired login does not raise the card by itself. A seat or job runs the verb (COI-4719).
