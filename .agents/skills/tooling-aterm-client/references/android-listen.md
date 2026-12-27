# Listening on Android

COI-3466's second slice (COI-6043). `aterm-android/plugins/tauri-plugin-listen` hears phrases continuously in a foreground service of type microphone, so listening survives the screen turning off. The page calls it with `window.__TAURI__.core.invoke('plugin:listen|<command>')` and polls, like [speak](android-speak.md). No page uses it yet. The hands-free turn loop is slice 3 (COI-6045), and the composer mic stays removed.

## The shape

* `available` - `{available, permission}`. `permission` is `granted`, `denied` or `prompt`, for the microphone.
* `start {language?}` - asks for the microphone, and on Android 13 and later for notifications, then starts the service. Rejects `unavailable` with no recognizer, `denied` for a refused microphone, `notifications_denied` for refused notifications. Each carries its words.
* `poll {after?}` - `{listening, phrases, seq, error}`. `phrases` are the finished ones with a number above `after`, oldest first, as `{seq, text}`. `seq` is the newest number, so it is the next `after`. `error` is Android's `SpeechRecognizer.ERROR_*` code once listening stopped on one. The plugin keeps the latest 100.
* `stop` - ends the service and its notification.

Desktop answers `available:false` and rejects `start` with `unavailable`.

## What the native side does

* `ListenService` is a foreground service with `foregroundServiceType="microphone"`, `RECORD_AUDIO` and `FOREGROUND_SERVICE_MICROPHONE` in the manifest, and a partial wake lock while it runs. Android refuses to start it with the app off screen, so `start` rejects in words then.
* A notification names the state, opens the app on tap, and has a Stop listening action.
* It asks the phone's recognizer for one utterance at a time and asks again after each. Silence and no match carry on, a busy engine waits 1.5 s, and any other error stops listening and is reported by `poll`.
* A final phrase is the best hypothesis, trimmed. One with no letter or digit is dropped. `ListenRules.kt` holds these rules and `ListenRulesTest.kt` pins them on the JVM.

## The debug recognizer

Debug builds carry `VoskRecognitionService` and `FakeRecognitionService`, recognizers a lane names as the phone's default, restored from the COI-3591 rig after the composer mic removal took them out. The release APK carries neither, and `aterm-android.sh verify` fails a release whose dex, native libraries or manifest name one. The Vosk model is pushed by the lane and never bundled.

## The lane

`scripts/ci/lane-steps/listen.json` plays a spoken phrase to Vosk and asserts it arrives through `poll`, the notification and its Stop action exist, and `stop` ends the service. The `aterm-android-listen` workflow runs it only when a change touches the plugin or its rig, not on every pull request. It calls `aterm-android-lane.yml` with the `audio` input.
