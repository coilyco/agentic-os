# Device key unlock

The Android app types after proving it holds a key in the phone's Keystore, behind the fingerprint prompt. A page at https://tauri.localhost cannot assert the coilyco.dev passkey, so this stands in for it (COI-2623). Only Kai's own terminal grants it: the code comes from `treehouse passkey enroll`, which refuses inside a session.

## What a person sees

* **No bridge or no daemon support** - "the app cannot unlock yet".
* **No screen lock** - one sentence, no controls, and no code sent.
* **A changed fingerprint** - the sentence, then the enrollment steps, since the old key no longer works.
* **Enrolling** - one tap on Set up key, then one fingerprint prompt. The daemon does not unlock on `device_enrolled`, so an assertion follows at once. A closed prompt keeps the key and says the Unlock button will work.
* **A key the host knows** - "Unlock with fingerprint". A phone redials on every wake. With a resume window each wake costs nothing inside it and one tap and one prompt after it, see [passkey.md](passkey.md#resuming-after-a-redial). Without one, every wake costs a tap and a prompt.
* **A key the host forgot** - the enrollment steps, with a sentence saying so.
* **The Mac app** - the same screens in the Mac's words, Touch ID and the login password, chosen by the WebKit user agent in `src/lib/device-words.ts` (COI-4111). The key, the plugin's statuses and the daemon's admission are in [mac-devicekey.md](mac-devicekey.md) (COI-4187). On a Mac the three plugin codes name different causes than on a phone, so the page words them from the Mac's table: `unsupported` is a Mac that cannot prompt at all (and is pointed at an Android device), `none_enrolled` is a Mac with no login password, and `invalidated` is a key whose keychain item is gone. None is a fingerprint. `parseEnrolled` takes the Mac's empty chain with `attestation_kind: "macos-software"` and a `signature`, and refuses an empty chain without the kind. The page forwards both on `device_enroll_finish` and omits them for Android. The prompt itself is unchecked on a built app (COI-3961).
* **A closed prompt** - one line, and the button stays.
* **A browser with no passkey support** - one sentence in place of the code field, since there is no plugin to fall back on (`passkeyOffer`'s `blocked`). It still sends the person to Treehouse on a phone, a sentence written before the Mac app could type (COI-4189).

## The plugin

Called as `window.__TAURI__.core.invoke("plugin:devicekey|status" | "enroll" | "sign")`. `status` never prompts, and runs before a code is sent. A rejection is `{code, message}` with a code of `cancelled`, `lockout`, `none_enrolled`, `unsupported`, `invalidated`, or `other`.

## The frames

`device_enroll_begin`, `_finish` and `device_assert_begin`, `_finish`, each answered by a challenge or `device_enrolled` and `device_asserted`. `typing` carries `device_key` standing beside `passkey`. The assertion names its `key_id`, and `device_key_unknown` means the host forgot it.

The daemon half, the frames and the attestation checks, is [device-key-daemon.md](device-key-daemon.md).
