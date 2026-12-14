# The on-device describe spike

A throwaway Android app that answers one question for COI-4492 before anything goes into Treehouse: does a description made on the phone arrive fast enough, and read well enough, to send with an image. The design is on that record.

**It runs three engines on the same pictures** and times each: ML Kit Image Description, the ML Kit Prompt API, and ML Kit text recognition. Pictures come from its picker or the Share menu, five at most. **Run again** repeats them, so airplane mode can be compared, and **Copy results** puts every run on the clipboard. A person judges the words. No model grades them.

**It is its own app** (`dev.coilyco.treehouse.spike.describe`), in `aterm-android-spike/` and outside `aterm-android/`, so it never starts a Treehouse release. It needs Android 13 or later, and the two Gemini Nano engines need a locked bootloader.

**Build** - the `describe-spike` workflow, on a PR that touches it or on dispatch, through `scripts/ci/describe-spike-apk.sh`. Neither name starts `aterm-android`, since those paths run the Treehouse release build. The APK is the `treehouse-describe-spike` artifact. It is debug signed with a key made on the runner, so a newer build installs only after uninstalling the old one.

**Delete the folder, the script, the workflow and this page** when the record is decided.
