# The CI emulator lane

A second way for a Frontend seat to prove something in the real Treehouse app, with no rig lock (COI-3591). The rig in [android-emulator.md](android-emulator.md) is one shared emulator on kserv and four seats queued for it. The lane is a GitHub job any seat dispatches, so it costs no host memory and runs beside other lanes. It is not interactive. A seat hands it a ref, a step file and an image, and reads screenshots back.

**When each fits.** The rig answers a tap while you watch and holds state between commands. The lane runs one script start to finish on a fresh emulator, in 15 to 30 minutes, and returns files. Use the lane for a proof with a before and after, and the rig to explore.

## Dispatch

`gh workflow run aterm-android-lane.yml --repo coilyco/agentic-os -f ref=<branch> -f steps=<path in that ref>`, then `gh run watch` and `gh run download <id> -n aterm-android-lane-<id>`.

* `ref` - the git ref to prove. Its debug x86_64 APK is built there, and the step file is read from it, so a PR branch carries its own proof. Default `main`.
* `steps` - the step file, a path inside `ref`, or the lane's own copy when `ref` is too old to have one. Default `scripts/ci/lane-steps/smoke.json`.
* `audio` - true sets up a virtual microphone and the debug Vosk recognizer's model, for steps with a `recognizer` op. The `aterm-android-listen` workflow sets it for [listen](android-listen.md).
* `apk_run` - a run id holding an `aterm-android-debug-x86_64-<id>` artifact, to skip the 7 minute build. Empty builds from `ref`.
* `image` - a system image: Android 14, 15 or 16, `google_apis`, or `google_apis_playstore` for 14 and 15. **Default is Android 15**, because Android 14 predates edge-to-edge and cannot show a keyboard that covers the page (COI-3575).

The workflow file and the runner come from the ref you dispatch on, which is `main` unless you pass `--ref`. The proof runs against `ref`. Anyone who can dispatch can run any step file, so there are no secrets in the job.

## What the job has

The chosen image (Android 15 `google_apis` by default), the debug APK installed with every permission granted, a real `treehouse daemon` on the runner behind the rig's relay, and one stub seat, `emulator-seat` (role `frontend-eng`), that asks no question. The app starts on a fresh install. A debug build is required, because DevTools is the way to read the page.

## The step file

JSON: `{"name", "start", "steps": [...]}`. `start` is `seat` (install, open, add the host, open the seat, the default), `launch` (open the app and attach) or `none`. An optional `reply` (markdown) adds a second seat, `emulator-reply`, whose claude transcript holds that one reply, so a step can open it and read a rendered reply (`code-copy`, COI-3952). An optional `cards: true` adds `emulator-ask`, a seat that shows one picture and keeps a three-option question open, for a card and media together (`ask-with-media`, COI-3865). An optional `menu` (a capture name under aterm-client's `testing/fixtures/captures`) adds `emulator-menu`, a seat showing that menu in raw mode that keeps every byte typed at it (`menu-hold`, COI-3689). Every step has an `op`. A failed step stops the run after a `FAILED` screenshot. An optional `opens` (a list of addresses) adds `emulator-opens`, a seat that asks the app to open each, as a seat's `/login` does. `{fixture}` in one is a page the run serves on loopback with a Cloudflare Turnstile iframe (`signin-opens`, COI-3812).

* `tap` - `selector`. A DevTools-measured tap at the element's centre.
* `tap-text` - `text`, optionally `within`. The first element whose text or label holds it.
* `fill` - `selector`, `text`. Waits for the element, sets the value and fires `input`.
* `attach-image` - gives the composer's file input the seeded PNG, the way a pick would. It skips Android's picker.
* `seed-photo` - puts the seeded PNG in MediaStore, so Android's picker lists it.
* `pick-image` - `mode` `thumb` (the Photo Picker's own thumbnail), `browse` (its file browser) or `docs` (the file browser opened straight, for an input with no `accept`). Taps Add image and picks the seeded PNG through Android's picker, which `attach-image` does not.
* `eval` - `js`, optionally `expect` (a regex on the result) and `save` (a name in the result file).
* `wait` - `pattern`, `timeout`. Waits for the page text to match.
* `assert` - `js`, `message`. A script that must be true, with `$name` for a value an earlier `eval` saved. `eval` takes `$name` too.
* `wait-keyboard` - `state` (`shown` or `hidden`), `timeout`.
* `wait-value` - `selector`, `pattern`, `timeout`, optionally `save`. Waits for a field's value, which is how a restored draft or speech shows.
* `menu-input` - what the `menu` seat was typed, asserted with `empty`, `contains` or `lacks`.
* `shot` - `name`. A named screenshot.
* `keyboard` - `action: close`. Hides the soft keyboard, which covers the composer.
* `kill-app`, `clear-app`, `launch`, `reopen` - the app's life. `reopen` launches, attaches and re-opens the host and seat.
* `adb` - `args`, optional `expect` (a regex the output must match). Any adb call, output kept in the result file.
* `logcat` - `name`, `pattern`. Matching logcat lines into `logcat-<name>.txt`.
* `ui-dump` - `name`. The system UI's uiautomator tree as `ui-<name>.xml` and a text list `ui-<name>.txt`, for Android's own screens.
* `tap-ui` - `pattern`, `timeout`. Taps the first system UI node whose text or description matches the regex.
* `repeat` - `steps`, `times`, `save`. Runs the steps that many times and counts the passes in `saved`, never stopping the run. `$i` is the round number, and `fill` text and `wait-value` patterns take it as `eval` does. For a rate.
* `retry` - `steps`, `times`, `every`. Runs the steps again, `every` seconds apart, until they pass. For what needs a system to settle.
* `seat-typed` - `pattern`, `timeout`, optionally `save`. Waits for a regex to match what the stub seat was typed, which is where a sent message and an attached image's path land.
* `seat-reply` - `text`. Appends one finished reply to the stub seat's transcript, so its `last_reply_at` moves once per call and the client reads a new reply. A step file that names this op gets a stub seat that keeps a transcript (it passes for claude), and every other file keeps the plain seat. For a voice loop that speaks a reply and then listens again (`voice-three-turns`, COI-6511).
* `sleep` - `seconds`.

Samples in `scripts/ci/lane-steps/`: `smoke`, `draft-survives-kill` (settles 3 s first), `draft-kill-0s`, `-1s` and `-3s`, `draft-kill-rate` (5 rounds at each of 0.2, 1 and 3 s in one run), `draft-image-survives-kill`, `screen-off-timer`, `composer-above-keyboard`, which fails on a build where the keyboard covers the message box, `link-open` (a markdown link and a bare URL open Chrome, a long-pressed code span copies and pastes, COI-4095), `attach-send` (an image and words reach the seat as one line, COI-3496), `ask-with-media` (COI-3865), `voice-one-turn` and `voice-three-turns` (voice mode with the screen off: one turn, then three with `seat-reply` after each typed phrase, COI-6048, COI-6511), `use-15-minutes` (COI-4361), `image-pick-app` (Add image opens Android's file browser in the app, and the pick reads and sends, COI-3739), `notify-ask-once` (revokes the notification permission, then checks the prompt shows once, on the overview, and does not return on the next launch). Code: `scripts/ci/aterm_android_lane.py`. It subclasses the journey in `aterm_android_journey.py`, so attach, tap and evidence are shared.

## What comes back

The artifact `aterm-android-lane-<run id>` holds `screens/NN-name.png` for each `shot` (numbered in order), `screens/lane-result.json` (each step, its output, `saved` values and the failure if any), logcat extracts, `daemon.log` and `emulator.log`. A failed run adds `FAILED.png`, `ui.xml`, `window.txt`, `page.txt` and a logcat. Put the screenshots on the Linear record, by name.

## The status bar

**The status bar reads 3G.** The emulator's radio reports HSPA and the bar prints that as 3G whatever system UI demo mode sets. `datatype` values, a full mobile demo command and `adb emu network speed lte` changed nothing, and hiding the mobile group drops the signal bars. A Play listing shot paints the glyph out afterwards: `magick in.png -fill "$(magick in.png -format '%[pixel:p{900,12}]' info:)" -draw "rectangle 866,22 932,78" -alpha off -define png:color-type=2 out.png`.

## Limits

* A fresh emulator every run, so no state carries over. Use `kill-app` and `reopen` to test what survives a close.
* The seat is a fixture, not a harness. Native dialogs of a real agent are not exercised.
* x86_64 only, an emulator and not Kai's phone, and the image's WebView, not hers.
* Actions minutes are watched (COI-3249), so the lane is dispatch only.
