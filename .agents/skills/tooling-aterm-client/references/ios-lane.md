# The iPhone lane

Treehouse has no iOS app, so on an iPhone it runs in Safari or as a home-screen web app (COI-3897). This page says what stands in for that today, what it proves, and what waits on Xcode and a real iPhone.

## What runs today

`just aterm-client-testbed-ios` runs every journey on two Playwright projects, `iphone` and `iphone-landscape`. Both are **Playwright's WebKit with the iPhone 15 profile**: WebKit's engine, the iPhone's viewport, device scale, touch and user agent. It is the closest stand-in for Mobile Safari, and it is not Mobile Safari. Every journey in the lane uses it. None drives the iOS Simulator yet. CI runs the same two projects in every `testbed` job, so the lane is a local, named view of what CI already gates.

The areas COI-3897 names, and the journeys that hold them:

* **Sign-in** - `hosted-pages` signs in through accounts' page and back (the hop), on the Treehouse build.
* **The seat picker** - `seat-sheet`, `switch-seats`, `card-phone`.
* **The composer with the on-screen keyboard** - `composer-keyboard`, `composer-focus`, `draft-survives`. The keyboard is emulated by shrinking the viewport, which is what iOS does to the layout viewport, not the keyboard itself.
* **Pages and the sandboxed frame** - `hosted-pages` (the account's hosted pages from a signed URL, COI-3773), `artifact-pages` and `page-store` (a seat's pages and the `window.treehouse` bridge, COI-3760).
* **Media in the transcript** - `media-viewer`.
* **Back and Escape** - `back-to-seats`.

## The Simulator, once Xcode lands

Kai installs Xcode and one iOS Simulator runtime (the record has her steps). Then `xcrun simctl` boots an iPhone, and Mobile Safari itself can be reached. Playwright cannot drive Mobile Safari. The plan is a second, smaller lane, tracked as COI-3933:

* `simctl boot` an iPhone, serve the test bed (`testbed/serve.ts`), and `simctl openurl` it in Mobile Safari.
* Screenshots from `simctl io booted screenshot`, judged by a person or diffed against their own baselines.
* Driving taps and typing needs WebKit remote automation (`safaridriver` with remote automation on) or XCUITest. Choose one when Xcode is here, and say per journey which drives it.

## What only a real iPhone proves

These cannot be proved in WebKit or the Simulator. The list is filed as COI-3932, which waits on a real device:

* home-screen web app install and Web Push from it;
* the real on-screen keyboard: how far it lifts the composer, and the accessory bar;
* the safe areas around the notch and the home indicator in Safari and in the home-screen app;
* camera capture and photo library attach;
* passkey and Face ID sign-in;
* how the browser chrome collapses and returns on scroll, and its effect on the viewport;
* rendering speed and memory with a long transcript on real hardware.
