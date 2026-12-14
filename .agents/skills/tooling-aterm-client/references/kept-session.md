# The kept sign-in

The Mac, Windows and Android apps stay signed in across launches and page links (COI-4667). A browser page does not yet.

## What happens

* **Sign-in** - the hop asks accounts for `keep: true`. The refresh token goes to the OS secure store, and `uv_key` stays in memory. An older accounts refuses the field before spending the code, so the app asks again without it and keeps nothing.
* **Launch** - `restoreSession` refreshes from the stored token with no `uv_key`, so the session is `basic`: seats and pages show, typing is refused. A launch with no network keeps the token and tries again when the app is next looked at.
* **Typing** - the refused unlock offers **Sign in to type**, the same hop. The reading session stays until the new one lands, then the channel unlocks. The app runs no passkey ceremony itself, since its origin is outside the RP ID.
* **End** - sign-out clears the store and ends the session at accounts. So does any refusal of the token. A rate limit or a lost network keeps it.
* **End everywhere** - Settings, Account, **Sign out everywhere** asks once, then calls `POST /v1/auth/logout-all`. If accounts does not answer, this device stays signed in and says so. A connection another device already has can outlast it by up to 10 minutes.
* **One refresher** - a refresh token works once, so only `AccountsClient.refresh` spends it, one call at a time, and stores the successor before anyone uses the session. An app killed between the two signs in again.

## Where it rests

[`tauri-plugin-devicekey`](../../../../aterm-android/plugins/tauri-plugin-devicekey/) has `session_read`, `session_write` and `session_clear`. None prompts.

* **Mac** - a login keychain password item, service `dev.coilyco.treehouse.session`, readable without a prompt by the app that made it, as [the device key](mac-devicekey.md) is.
* **Android** - AES-GCM under an AndroidKeyStore key, ciphertext in the app's preferences. A restored backup has no key and reads as signed out.
* **Windows** - a Credential Manager generic credential, `dev.coilyco.treehouse.session`, read without a prompt by this user. Any process running as them can read it too. Jev picked it over the `keyring` crate and a DPAPI file (p=0.57, a mild lean).
* **Other desktops** - nothing is stored, so they sign in on each launch.

## Not yet

* **Push** - registering for push needs a verified session, so a rotated FCM token waits for the next sign-in.
* **Checked** - vitest covers the client and the launch, `cargo test` the Mac items in a throwaway keychain. Two builds signed by one certificate read, rewrote and deleted one item with no prompt, and another signer was refused, so an app update keeps the sign-in. **Not checked** - either store on a built app, and a relaunch against the real accounts.
