# Sharing to a seat from the phone

Android's Share menu lists the app for any file and for text or a link (COI-3485, COI-4928). A person taps Share, picks the app, and the app opens a sheet that names what was shared and asks which seat gets it. Files go up as the composer's do ([attachments.md](attachments.md)).

**What a person sees, worst first.** No host yet says so and Send stays off. A host that cannot take a file, a locked host, a reconnecting link and a failed upload each say so in a red line, with the files still listed. Anything the phone left out is named in words (too big, no room, taken back, an eleventh item). Discard or Escape drops the share, and the original stays where it came from. While it uploads, Discard reads "Cancel upload".

## Picking a seat

Every answering machine's seats are listed, as the seat list has them (`machine-seats.ts`), the newest finished reply first. Each row has its role, harness and code, host and reply age (`share-seats.ts`). The seat on screen is preselected, and so is the only seat there is. Nothing on another host is preselected. Choosing one there switches the app to that host and Send waits until it connects. A machine still being asked, or not answering, is named.

## The plugin

It is `aterm-android/plugins/tauri-plugin-sharetarget`. Its manifest adds `SEND` and `SEND_MULTIPLE` for `*/*` to `MainActivity`. `MainActivity` is `singleTask`, so a share to a running app arrives in `onNewIntent`.

* **Copy on arrival.** The sender's grant ends with the task, so each file is streamed into the app's cache at once, at most 1 GB each and ten items. A slow copy shows a toast.
* **Read in pieces.** `take` answers names, types, sizes and ids. `read` answers one piece by id and `release` deletes the copy, so a long video is never in memory whole. Small pictures are read at once and released. Copies left by an earlier run are swept at load.
* **Only another app's content provider is read.** The sender names the address, so a `file:` path or this app's own provider is refused as unreadable. Otherwise another app could make this one send its private files to a seat.
* **No event channel.** The page calls `take` at launch and each time it becomes visible. A desktop build answers empty.
* **A failed `take` is silent**, because an app built before the plugin rejects it too. A read error on one item is reported as a skipped item.

The send itself goes as the composer's does (COI-4415): one `compose` frame where the host lists it ([compose.md](compose.md)), else the paste then Enter.

**The plugin also sends.** `share` hands an address to the system share sheet, for a page's [More menu](page-open.md).

**The plugin also picks.** `pick_images` opens the Photo Picker (up to 4) and reads each pick's bytes in Kotlin at once, because Android 16's picker address fails in the WebView with `NotReadableError` (COI-3791). It answers `{images: [{name, mime, data}], skipped: [{name, reason}]}` with `data` in base64. A cancel answers two empty lists. A pick past four, or a HEIC or video, is named in `skipped` as `too_many` or `not_image`. No bytes reach a log. Step file: `scripts/ci/lane-steps/native-photo-pick.json`. The page still uses the file input, and switching Add image to this command is its own record.

## Checked and not checked

* **Checked in the test bed** against the mock daemon with the app's bridge faked: a video in pieces byte for byte, the size cap, a seat on a second host, an image-only host, Discard.
* **Not checked on a phone:** that Treehouse appears in the Share menu for each type, a large video's copy and upload, and the toast. [android.md](android.md) lists the open checks.
