# Sudo approved from Kai's phone

A sudo on a personal host (the Mac) asks Kai's phone for a fingerprint before it asks Touch ID or a password (COI-6535). It builds on the approval contract of [passkey-replica.md](passkey-replica.md) (COI-3960) and the same full-screen prompt.

**Why a root check exists.** The daemon socket belongs to Kai's user, so any process running as her could bind a fake daemon that answers yes. A PAM module trusting it would hand that process root. So the sudo side verifies a signature itself, against a key file only root can write, and never takes the daemon's word.

## The chain

* **PAM shim** - `aterm/pam/pam_treehouse.c`, a `pam_sm_authenticate` of about 60 lines. It runs the root-owned helper with an empty environment and returns `PAM_SUCCESS` only on exit 0. Everything else is `PAM_AUTHINFO_UNAVAIL`, so the stack line is `auth sufficient` and the next line runs. It refuses a helper that is not a regular file owned by root and closed to group and other writers, and a user name with anything beyond letters, digits, `.`, `_` and `-`. It names the invoking user from `PAM_RUSER` (else the PAM user) and looks the uid up with `getpwnam`, never `getuid()`, since sudo may have raised its real uid. Root is refused. It kills a helper still running after 75 seconds and falls through.
* **Helper** - the `treehouse sudo-approve --uid N --user NAME --keys FILE --audit FILE` verb, run from a root-owned copy of the binary. It reads the trusted keys, dials the invoking uid's daemon socket itself (never the environment's), names sudo's own argv in `what`, and sends `approval_request` with a fresh 32-byte nonce. Exit 0 approved and verified, 1 refused or unverified, 2 could not ask (no keys, no daemon). It prints one waiting line to stderr.
* **Daemon** - `approval_request` (kind `sudo` only) from a terminal of this host. A browser, a remote or brokered client, a host that is not personal, and a host with no enrolled device key are refused at once with `approval_unavailable`. It waits 60 seconds (`sudoTTL`) and returns an `approval_result` carrying a proof.
* **Phone** - the same prompt. The app signs `approve_challenge` on Approve and `challenge` on Deny, each over `treehouse-approve-v1`, a zero byte and the challenge, with the device key's biometric.

## What a proof binds

The challenge is the SHA-256 of the shown fields, the daemon's nonce, the asker's nonce and the verdict word. So a signature covers the command text, the host, the expiry, both nonces and approve versus deny. A captured signature never answers another request. A deny can never be relayed as an approve. An app that predates verdicts signs `challenge`, the deny one, and is refused when it says approve ("update the Treehouse app"), so it can only deny. A passkey answer does not count for sudo.

The helper accepts a proof only when the view is kind `sudo` with exactly the `what` it sent, the client nonce is its own, the expiry sits inside this request's 60 seconds, the key id is in the trusted file, and the signature verifies over the approve challenge.

## Files on the Mac, all root:wheel and closed to others

* **`/Library/Security/pam/pam_treehouse.so`** - the shim, built for arm64 and at least ad-hoc signed, with no quarantine attribute. `cc -arch arm64 -bundle -o pam_treehouse.so aterm/pam/pam_treehouse.c -lpam`.
* **`/Library/Security/pam/treehouse-sudo-approve`** - a root-owned copy of the `treehouse` binary. A Homebrew copy is Kai-writable and cannot be the one sudo runs, and it is only a source to copy once the release signature checks: the helper is the verifier, so a swapped binary would approve anything.
* **`/Library/Security/pam/treehouse-sudo-keys`** - one line per trusted key, `<key_id> <base64url SPKI>`, printed by `treehouse passkey list --sudo-keys` for each attested Android key. The Mac's own software key is never listed or accepted, since any process of Kai's can use it. The helper refuses the file, and its directory, unless its own effective uid owns them and no one else can write.
* **`/var/log/treehouse-sudo.log`** - one line per request, with time, user, outcome and key id. No challenge, nonce or signature.

The paths are compile-time defaults of the shim (`TREEHOUSE_HELPER`, `TREEHOUSE_KEYS`, `TREEHOUSE_AUDIT`).

## The stack, and the way out

The rollout writes `sudo_local` (the `touch-id-sudo-mac` role, COI-4478) with the shim as its first `auth sufficient` line, ahead of `pam_reattach` and `pam_tid`. The order is phone, Touch ID, password. A missing helper, missing keys, a down daemon, a deny, a timeout and any error all fall to the next line, so a dead phone costs at most the 60 second wait. `sudo -n` skips PAM and never asks the phone. Rollback is deleting `sudo_local`. Keep a `sudo -s` root shell open on the first run.

## Checked and not checked

**Checked** on Linux CI: the daemon frame (forged, wrong-verdict, wrong-key, passkey, expiry and refusal cases), the proof verifier (another command, another nonce, untrusted key, edited view, flipped signature, old request), the helper end to end against a daemon in the test, its fall-through cases, and the shim against stand-in PAM headers. **Not checked** - a real macOS PAM load under sudo (library validation), the `kern.procargs2` read on a Mac, and the prompt on Kai's phone.
