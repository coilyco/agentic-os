# Device key unlock

The Android app types after proving it holds a key in the phone's Keystore, behind the fingerprint prompt. A page at https://tauri.localhost cannot assert the coilyco.dev passkey, so this stands in for it (COI-2623). Only Kai's own terminal grants it: the code comes from `treehouse passkey enroll`, which refuses inside a session.

## What a person sees

* **No bridge or no daemon support** - "the app cannot unlock yet".
* **No screen lock** - one sentence, no controls, and no code sent.
* **A changed fingerprint** - the sentence, then the enrollment steps, since the old key no longer works.
* **Enrolling** - one tap on Set up key, then one fingerprint prompt. The daemon does not unlock on `device_enrolled`, so an assertion follows at once. A closed prompt keeps the key and says the Unlock button will work.
* **A key the host knows** - "Unlock with fingerprint". A phone redials on every wake. With a resume window each wake costs nothing inside it and one tap and one prompt after it, see [passkey.md](passkey.md#resuming-after-a-redial). Without one, every wake costs a tap and a prompt.
* **A key the host forgot** - the enrollment steps, with a sentence saying so.
* **The Mac app** - the same screens in the Mac's words, Touch ID and the login password, chosen by the WebKit user agent in `src/lib/device-words.ts` (COI-4111). Its plugin build is still a stub (`desktop.rs` answers `unsupported`), so every Mac reads "cannot hold a Touch ID key yet", is pointed at an Android device, and watches (COI-3961). COI-4014 landed the daemon's own Touch ID gate on minting, not this key. The Mac key needs two eng-platform pieces: the plugin's macOS side, and a daemon variant of enrollment, since the daemon admits only Google's Android attestation roots. A Secure Enclave key needs an App ID the self-signed build lacks (`errSecMissingEntitlement`, -34018). Jev picked a software P-256 key in the login keychain behind `LAContext`, trusted through the terminal-minted code (COI-4187). So the Mac's `enroll` returns an empty chain, `attestation_kind: "macos-software"` and a `signature`. `parseEnrolled` takes that shape and refuses an empty chain without the kind. The page forwards both on `device_enroll_finish` and omits them for Android.
* **A closed prompt** - one line, and the button stays.
* **A browser with no passkey support** - one sentence in place of the code field, since there is no plugin to fall back on (`passkeyOffer`'s `blocked`). It sends the person to Treehouse on a phone, not the Mac app, which cannot type yet.

## The plugin

Called as `window.__TAURI__.core.invoke("plugin:devicekey|status" | "enroll" | "sign")`. `status` never prompts, and runs before a code is sent. A rejection is `{code, message}` with a code of `cancelled`, `lockout`, `none_enrolled`, `unsupported`, `invalidated`, or `other`.

## The frames

`device_enroll_begin`, `_finish` and `device_assert_begin`, `_finish`, each answered by a challenge or `device_enrolled` and `device_asserted`. `typing` carries `device_key` standing beside `passkey`. The assertion names its `key_id`, and `device_key_unknown` means the host forgot it.

The daemon half, the frames and the attestation checks, is [device-key-daemon.md](device-key-daemon.md).
