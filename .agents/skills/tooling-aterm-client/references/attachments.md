# Attaching any file to a message

The composer and the Android share sheet take any file: a video, a PDF, a zip, text. Both send it to the seat's host and the seat gets an absolute path it can read (COI-4928). There is one upload path, `aterm-client/src/lib/attach.ts`, and both entry points call it.

**What a person sees, worst first.** A host too old for files keeps the picture button ("Add image") and names each other file it left out. A file over the host's limit is named with both sizes, and an empty file or a folder is named too. A message over the seat's whole byte budget is refused before anything goes up. A failed upload says why and keeps the files and the words. While bytes move, a line says which file and what percent, with Cancel. Cancel drops the partial file on the host and keeps everything on screen.

## Where a file can come from

* **The composer's button**, which reads "Attach file" on a host that takes files.
* **A drop anywhere on the seat**, not only on the box. A dialog on top swallows nothing and takes nothing.
* **Paste**, for pictures, as before.
* **Android's Share menu** ([android-sharetarget.md](android-sharetarget.md)).

## Two routes on the wire

* **A picture that fits** (PNG, JPEG, GIF or WebP under the image cap) goes as `image_upload`, so a harness can attach it ([image-upload.md](image-upload.md)). A still picture over the cap is shrunk first.
* **Everything else** goes as `file_upload`, in pieces of at most 1,000,000 bytes, one out at a time so typing is never stuck behind a video. The welcome lists `file-upload`, `file_max_bytes` and `file_budget_bytes`, and a client without the feature never sends the frame. Frames and refusals: [file-upload.md](file-upload.md).

A message names a picture `[Attached image: /path]` and any other file `[Attached file: /path]`. When the client types a send itself, only a picture's path is pasted alone first, since that paste is what a harness turns into an attachment. A host's `compose` leads with every path, and the transcript view drops the bare copy. A retry starts the upload over, so nothing resumes across a redial.

## What this device keeps

Pictures stay with a draft and in the recent sends. Other files do not, so a video never fills the browser's storage, and the composer says they are lost if the page closes. In the transcript a sent file shows its name. The host serves only pictures back.
