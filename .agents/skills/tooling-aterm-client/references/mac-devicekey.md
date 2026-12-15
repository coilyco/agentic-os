# The Mac's device key

Treehouse for the Mac types into a remote host's seats with a P-256 key the plugin holds, unlocked per use by Touch ID or the login password (COI-4187). The plugin is [`tauri-plugin-devicekey`](../../../../aterm-android/plugins/tauri-plugin-devicekey/), the same crate and the same `plugin:devicekey|<command>` calls as [Android](android-devicekey.md), with `core.rs` for the logic and `mac.rs` for the two Apple pieces. The daemon half is [device-key-daemon.md](device-key-daemon.md).

**With the switch off it is a software key, and the page says so to the daemon.** A Secure Enclave key in the keychain needs an App ID and a provisioning profile, and the self-signed identity has neither (`errSecMissingEntitlement`, -34018). A key kept as a keychain `SecKey` item makes macOS ask "wants to sign using key" on every use. So the plugin generates the key in process and keeps its 32 bytes in a login keychain password item, service `dev.coilyco.treehouse.devicekey`, one account per label (`default` for none). Only the build that made the item reads it without a dialog, and a process running as Kai can still clear it. Jev picked this over a Secure Enclave key and a signing loopback daemon (p=0.98).

## In the Secure Enclave

By default, with [the Mac switch](kept-session.md#the-mac-switch-coi-5009) on, the key is made in the chip through CryptoKit (`swift/enclave.swift`), which needs no entitlement. What rests in `enclave-keys/` is a blob only this Mac's chip can open, so there is no keychain item and no password prompt. The chip asks Touch ID or the login password at every signature, so a process that copies the blob can only put that prompt on screen.

* **Enroll once per host** - a new key means a new code from `treehouse passkey enroll`, and proving possession takes one prompt.
* **The software key stays** in the keychain and enrolled, so switching off needs no setup. `forget` drops both.
* **The daemon still admits it as `macos-software`**, since nothing attests the chip to it.
* **Not checked** - a signature with Touch ID on the built app. Its Rust logic runs on Linux CI against a stand-in chip.

## The software key

* **After an app update** (COI-4784) - with no Apple team id, macOS pins the item to one build's hash, so the next build is asked for the login password, and the app updates itself. The plugin reads each key once per run, rewrites the item so the new build owns it, and takes that password as the unlock's proof in place of Touch ID (Jev, p=0.97). An approval still asks Touch ID, whose prompt names what is approved. A stable team id would end the dialog.
* **`status({label, read})`** - no prompt without `read`, and a locked key then reads as enrolled with no `key_id`. `read` says a signature follows, so the dialog may show - `biometric` is `ready` when the Mac can ask (Touch ID or the login password), `none_enrolled` with no login password, otherwise `unsupported`.
* **`enroll({challenge, label})`** - no prompt - replaces the label's key and returns `{key_id, public_key, attestation: [], attestation_kind: "macos-software", signature}`. `signature` is over **"aterm-device-enroll-v1" || 0x00 || challenge**. The terminal's code gates enrollment, the prompt gates every use after it.
* **`sign`** and **`sign_approval`** - one prompt each, and see the update case - the same messages as Android, **"aterm-device-assert-v1"** and **"treehouse-approve-v1"**, each then `0x00` and the challenge. A label with no key rejects `invalidated`, since the cure is to enroll again. A dismissed prompt is `cancelled`, a locked Touch ID is `lockout`.
* **`forget({label})`** - deletes that label's item.

**Checked** - the Rust tests sign each message and verify it, and the keychain tests run in keychains of their own under the temp directory, one reproducing another build's pin. OpenSSL verified an enrollment signature the plugin made. The daemon verifies a signature Security.framework made (`TestAMacMadeSignatureVerifiesUnderItsOwnPrefixOnly`). **Not checked** - the dialogs as they look on screen, which need Kai at the built app.
