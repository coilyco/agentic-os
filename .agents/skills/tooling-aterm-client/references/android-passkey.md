# The app asserting the coilyco.dev passkey

A remote terminal opens only within 5 minutes of a user-verified `coilyco.dev` passkey assertion ([resume.md](resume.md), COI-6224). The app's page is `https://tauri.localhost`, which cannot assert one, so the app asks Android's Credential Manager itself (COI-6530). The device key and the accounts token do not count as this proof.

## The shape

* **Client** - `getCredential` in `aterm-client/src/lib/passkey.ts` calls `plugin:passkey|get {requestJson}` when the build is the app and the bridge is there. `requestJson` is the daemon's `publicKey` options as JSON, and `{responseJson}` is the credential JSON, handed to `passkey_assert_finish` unchanged. A rejection code is `cancelled`, `no_credential`, `unsupported` or `other`, and the page words each. The Mac and Windows apps answer `unsupported`, and the app cannot create a passkey, so one is made at coilyco.dev first.
* **Plugin** - `aterm-android/plugins/tauri-plugin-passkey` runs `CredentialManager.getCredentialAsync` with a `GetPublicKeyCredentialOption`. Android 13 and older serve it through Google Play services, which the plugin bundles.
* **Origin** - Credential Manager names the app by its signing key in the client data, as `android:apk-key-hash:<base64url sha256 of the signing certificate>`. The daemon takes it only when `--passkey-app-origins` (`ATERM_DAEMON_PASSKEY_APP_ORIGINS`) lists it. Anything else in that list is logged and ignored. It is separate from `--allow-origins`, which judges a websocket's Origin header. The rest of the assertion rules stay, user verification included.

## What the deployment owns

* **The hash** - from the release signing key the APK is signed with. It is configuration, so it lives in SSM and reaches the daemon through its environment, never this repo.
* **`https://coilyco.dev/.well-known/assetlinks.json`** - without it Credential Manager refuses the call for this app. The served file holds `[{"relation":["delegate_permission/common.get_login_creds"],"target":{"namespace":"android_app","package_name":"dev.coilyco.treehouse","sha256_cert_fingerprints":["<the signing certificate's SHA-256, colon-separated hex>"]}}]`.
* **A passkey on the phone** - one made for `coilyco.dev` in Chrome under the phone's Google account shows up to the app through Google Password Manager.

## Not observed

The prompt on a real phone, and a terminal opened from it. The done condition is `Unlock with passkey` succeeding in the app and `remote terminal opened:` in the daemon journal.
