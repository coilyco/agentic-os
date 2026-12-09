# Back in the Android app

Android's Back, by gesture or button, goes up exactly one level, and only the top level leaves the app (COI-3736).

## What one level is

1. The newest overlay: a menu, sheet, dialog, reader, find bar, suggestion list or inline confirm. An approval reads Back as **Not now**.
2. With none up, the view: the logo screen, Settings and Configuration close, then a seat or a start panel goes to Seats.
3. At Seats the app holds nothing, and Android leaves the app as it does for any other.

## How it works

* `use:backCloses={close}` on an overlay's root registers it while it is up (`src/lib/back.svelte.ts`). A falsy value means not up. **A new overlay needs this line**, or Back goes past it.
* `viewUp` in `app.svelte.ts` names the view step.
* The app listens to Tauri's `back-button` event only while there is something to close. The capability grants `core:app:allow-register-listener` and `allow-remove-listener` for it.
* A native listener outlives a page reload, so its channel id is kept in `sessionStorage` and removed on the next load. A dead one would swallow Back at the top.

History entries were not used: Chrome may skip one pushed without a tap, and overlays here appear on their own. Browsers keep the seat's one history entry (COI-3904).

## Proof

`src/journeys/android-back.dom.test.ts` fakes the shell. The emulator lane runs the real app with `scripts/ci/lane-steps/android-back.json`, with gesture and 3-button navigation. Neither is Kai's phone.
