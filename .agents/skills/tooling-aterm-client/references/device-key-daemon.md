# The Android app's device key, daemon side

The app types with a key held in the phone's hardware, not a WebAuthn passkey (COI-2623). A page at `https://tauri.localhost` cannot assert for the `coilyco.dev` relying party, and WebView passkeys need a public Digital Asset Links file past the gate. The code is `aterm/daemon_devicekey.go` and `devicekey_attest.go`. The client half is [device-key.md](device-key.md).

**Only Kai's terminal grants typing.** `treehouse passkey enroll` mints the one-time code, `treehouse passkey list` shows each credential (kind, key_id, enrolled, last used), and `treehouse passkey revoke` forgets every passkey and device key, or only the one when given its key_id. Enroll and revoke refuse inside a session. A code enrolls either credential, and a device key is stored beside the passkeys in `passkeys.json`.

**Frames**, on a web connection, with every binary field base64url and no padding:

* `device_enroll_begin {enroll_code}` answers `device_enroll_challenge {challenge}`: 32 random bytes, 60 s, single use, bound to the connection, spent by any finish.
* `device_enroll_finish {public_key, attestation}` answers `device_enrolled {key_id}`. `public_key` is SPKI DER of a P-256 key. `attestation` is an array of DER certificates, leaf first (one comma-joined string is also read). `key_id` is base64url SHA-256 of the SPKI. Enrolling does not unlock typing.
* `device_assert_begin {key_id}` answers `device_assert_challenge {challenge}`. A key not enrolled here is the error reason `device_key_unknown`.
* `device_assert_finish {key_id, signature}` answers `device_asserted`, then a `typing` push. The signature is ECDSA P-256 SHA-256 in DER over `"aterm-device-assert-v1" || 0x00 || challenge`. A new connection starts locked and asserts again unless it presents a [resume proof](resume.md).
* `welcome` lists `device-key`, and `typing.device_key` is `enrolled` or `unenrolled`.
* A web `welcome` carries `device_key_domain`, a hash of the store's id that a follower reads from its primary's published store. The phone keeps one key per domain, so enrolling against a second store leaves the first one's key alone (COI-4006). A primary mints the id on the first welcome, and a follower that has read nothing names none.

**Enrollment verifies the attestation instead of trusting it.** The chain must lead to one of the two roots Google publishes at android.googleapis.com/attestation/root, pinned in `devicekey_roots.go`. The leaf's attestation challenge must equal the issued one, its public key must equal `public_key`, both security levels must be TrustedEnvironment or StrongBox, and the hardware list must say EC, P-256, sign, a nonzero `userAuthType`, with `noAuthRequired` absent from both lists. Software-only attestation is refused. Google's attestation revocation list is checked (`devicekey_revocation.go`): a chain holding a revoked or suspended certificate, or a list that cannot be read, refuses with `attestation_revoked`.

**A Mac key has no chain, so it enrolls by a named variant (COI-4187).** `device_enroll_finish` carries `attestation_kind: "macos-software"`, an empty `attestation`, and `signature`: ECDSA P-256 SHA-256 in DER over `"aterm-device-enroll-v1" || 0x00 || challenge`, which proves the enroller holds the private half. The daemon stores level `software` and logs it. Nothing but the terminal's code vouches for the key, so it is weaker than `tee` and `strongbox`. Any other kind is refused, and a software key with no kind is refused too. Assertion is unchanged. [mac-devicekey.md](mac-devicekey.md) has the app half.

**The apps' origins are always allowed.** Android's is `https://tauri.localhost` and the Mac app's is `tauri://localhost`, matched exactly with no port or path. `ATERM_DAEMON_ALLOW_ORIGINS` replaces the default list rather than adding to it, so both are in code (COI-3645). Admission to the tailnet listener is unchanged.
