# Handing a seat or a terminal any file

A video, a PDF or a zip does not fit the one frame of [`image_upload`](image-upload.md), so the daemon takes it in pieces (COI-4930). The client then names the path in a [compose](compose.md), or for a terminal types it ([terminal-split.md](terminal-split.md#a-file-dropped-on-the-shell-coi-6292)). The welcome feature is `file-upload`, and `file_max_bytes` beside it is the most one file holds. A client states the cap from that field and keeps no number of its own. `file_budget_bytes` is what one seat keeps in all.

## The frames

**Request: `file_upload {id, session, upload_id?, name, size, offset, data}`**, sent in order and one at a time per upload.

* **First piece** - `offset` 0 and no `upload_id`. `name` and `size`, the whole file's length, are read here and nowhere else.
* **Later pieces** - the `upload_id` from the reply, and `offset` equal to the bytes already taken.
* **Piece size** - at most 1,000,000 raw bytes, which leaves a frame room once base64 makes it 4/3 as long.
* **Abort** - `{id, upload_id, abort: true}` drops a partial file. It names no session.

**Reply: `file_uploaded {id, session, upload_id, offset, path?}`.** `offset` is the bytes held so far, and `path` appears only once that equals `size`. An abort answers with no path. As everywhere on this wire, a zero or empty field is left out, so an empty file's reply has no `offset`.

## Refusals

* `too_large` - `size` is over `file_max_bytes`, or the pieces pass the `size` declared, which drops the upload.
* `bad_offset` - the piece does not start where the daemon is. The upload stays usable.
* `upload_unknown` - the daemon restarted or the partial was dropped. Start again.
* `disk_full` - the filesystem has no room. The partial is dropped.
* `session_unknown` - the connection is not attached to a seat or terminal by that name. A daemon older than COI-6292 refuses every terminal this way.
* `passkey_required`, `session_descendant` - the same typing guard as `image_upload`, on every piece and on an abort.

## Where the file goes

**The session's own `images/<session>-<start>/` directory, beside the daemon socket.** A terminal has one too, removed when its shell ends, and a restart's sweep keeps a live shell's. Session cleanup, the byte budget and compose's path check are the image ones, described in [image-upload.md](image-upload.md). The name is `<random>-<name>`, 0600, with the client's name cut to its last path element, anything outside `A-Za-z0-9._-` turned to `_`, no leading dot, and at most 120 bytes with the extension kept. So the path pastes without escaping and says what the file is. The type is never sniffed or restricted.

**A partial is a dot file**, renamed into place by the last piece, and compose refuses it. It survives a dropped connection, so a client that redials carries on with the same `upload_id`. A daemon restart forgets it and removes it.

## The cap and the budget

The cap is 100,000,000 bytes unless `--file-max-bytes` or `ATERM_FILE_MAX_BYTES` (in `daemon.env`) says otherwise, and never more than the seat's `--image-budget`. A host with a small budget states the smaller number.

**An unfinished upload counts its whole declared size against the budget**, and the oldest of either makes room, a partial aged from its last write. A seat also holds at most 32 unfinished uploads. So several large files in one message can pass the budget (256 MiB by default), which removes the earliest, and compose then refuses its path. A client refuses such a message before uploading, from `file_budget_bytes`.

**Names, paths and bytes reach no log.** The daemon logs the seat and the size.

## The words

A compose names each path, `[Attached image: /path]` for one ending `.png`, `.jpg`, `.gif` or `.webp`, matched exactly as written, and `[Attached file: /path]` for any other. Several number across all of them, `[Attached file 2 of 3: ...]`. The client's `attachedPrefix` follows the same rule.
