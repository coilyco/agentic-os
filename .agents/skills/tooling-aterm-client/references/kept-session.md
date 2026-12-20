# The kept sign-in

The Mac, Windows and Android apps stay signed in across launches and page links (COI-4667). A hosted browser page does it [with a cookie](web-session.md).

## What happens

* **Sign-in** - the hop asks accounts for `keep: true`. The refresh token and `uv_key` go to the OS secure store together, as one entry. An older accounts refuses the field before spending the code, so the app asks again without it and keeps nothing.
* **Launch** - `restoreSession` refreshes from the stored token with its `uv_key`, so the session stays user-verified and types with no new sign-in (COI-5387). An entry an earlier build wrote has no key, so it restores `basic`: seats and pages show, typing is refused. A key accounts refuses at unlock is dropped, and the session is `basic` from then on. A launch with no network keeps the token and tries again when the app is next looked at.
* **Typing** - on a `basic` session the refused unlock offers **Sign in to type**, the same hop. The reading session stays until the new one lands, then the channel unlocks. The app runs no passkey ceremony itself, since its origin is outside the RP ID.
* **End** - sign-out clears the store and ends the session at accounts. So does any refusal of the token. A rate limit or a lost network keeps it.
* **End everywhere** - Settings, Account, **Sign out everywhere** asks once, then calls `POST /v1/auth/logout-all`. If accounts does not answer, this device stays signed in and says so. A connection another device already has can outlast it by up to 10 minutes.
* **Passkeys** (COI-5249) - Settings, Account shows one card per passkey: provider icon and name, created and last used when accounts knows them, and a This device badge. **Rename** and **Remove** (a confirm first, hidden for the last one) work in the page. **Create a passkey** leaves for accounts' own page with `intent=add` and comes back to Settings, because the relying party is `coilyco.ai` and a page on another domain can run no passkey ceremony. The page ignores the `added` flag and reloads the list. **Add a passkey on another browser** shows a code from `POST /v1/auth/credentials/grant` as plain text with its countdown, never a link or copy button. A sign-in over 2 minutes old gets a 403, so the client hops to accounts' page to sign in again and shows the code on the return.
* **One refresher** - a refresh token works once, so only `AccountsClient.refresh` spends it, one call at a time, and stores the successor before anyone uses the session. An app killed between the two signs in again.

## Where it rests

[`tauri-plugin-devicekey`](../../../../aterm-android/plugins/tauri-plugin-devicekey/) has `session_read`, `session_write` and `session_clear`. None prompts.

* **Mac** - a login keychain password item, service `dev.coilyco.treehouse.session`. Only the build that made it reads it without the password, so each update asks again (COI-4784), unless the switch below is on.
* **Android** - AES-GCM under an AndroidKeyStore key, ciphertext in the app's preferences. A restored backup has no key and reads as signed out.
* **Windows** - a Credential Manager generic credential, `dev.coilyco.treehouse.session`, read without a prompt by this user. Any process running as them can read it too. Jev picked it over the `keyring` crate and a DPAPI file (p=0.57, a mild lean).
* **Other desktops** - nothing is stored, so they sign in on each launch.

## The direct-connection unlock proof (COI-5411)

On a direct connection (device key or passkey, no broker) the daemon hands back a one-use resume proof, and the client rests it in the plugin's own slot so a discarded page or WebView still presents it. A browser page has no store and keeps none.

* **Slot** - `resume_read`, `resume_write` and `resume_clear`, commands of their own beside `session_*`. Same stores (Mac item `resume-proof` or the switch's file, Android AES-GCM under the same key, Windows `dev.coilyco.treehouse.resume`), same no-prompt rule. A slot argument on `session_*` was rejected: a shell whose plugin ignored it would read or erase the sign-in.
* **Shape** - one JSON map from saved host address to proof, changed one call at a time (`resume-store.ts`), so two hosts keep their own.
* **Read** - `DaemonHost` reads its proof beside the first dial, never ahead of it, so a cold Keystore or a keychain prompt cannot hold the connection. A proof that lands after the welcome is presented then.
* **Removed** - on `locked`, on `resume_ended`, on a welcome without `resume`, and on an unlock reply with no proof. The daemon's idle limit revokes it too, so a stored proof cannot outlive an ended unlock.
* **Not covered** - a reply lost after the daemon spent the proof still costs an unlock. Removing a saved host leaves its proof until the daemon expires it.

## The Mac switch (COI-5009)

**Off by default.** `just treehouse-mac-enclave-sign-in on|off|status`, run with the real `HOME`, and it applies at the next launch. On, the token rests in `session-token`, mode `0600`, in the app's Application Support folder, and the device key moves to [the Secure Enclave](mac-devicekey.md#in-the-secure-enclave).

* **It reverses the COI-4667 ruling** against plain files, so turning it on is Kai's call.
* **Exposed** - any process running as her reads the token silently, and with it seats, pages and typing through the account, since the key rests beside it. Kai ruled one gate for reading and typing (COI-5387). Spending the token may sign the app out, which is not a warning to count on.
* **The switch is not locked** - it is a file the same processes can create. Merging code into the app already gave them more.
* **On** - the first launch reads the keychain item (one last password prompt), writes the file, then deletes the item. A dismissed prompt or a failed write keeps the item.
* **Off** - the next launch moves the token back and deletes the file. An item that is already there wins over the file.

## Not yet

* **Push** - registering for push needs a verified session, so a rotated FCM token waits for the next sign-in.
* **Checked** - vitest covers the client and the launch, `cargo test` the Mac items in a throwaway keychain and the switch's migration rule on Linux. **Not checked** - either store on a built app, the switch on a real Mac, and a relaunch against the real accounts.
