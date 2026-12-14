# Files a seat shares: the media viewer

A seat's images, video and other files open in a viewer over the seat (COI-3458). The daemon half is [media-daemon.md](media-daemon.md), so this page names only what the client does and relies on.

## What a person sees

* **A chip** in a slim row above the composer while the seat has shared anything: the newest file's picture and a count, with the unseen number. A tap opens Files. Its x, or Escape, hides it until the next new file and deletes nothing (COI-4789). Several frames in a row are one chip and a sequence.
* **A viewer** over the whole screen. An image is fitted to the screen and a Rotate button turns it in quarters, since the first camera frame came out upside down. A video plays from its own controls. Previous and Next step through the sequence, with `2 of 8` in the header, and the view follows the newest frame until the person steps back.
* **Anything else** (a PDF, a G-code file, an archive) gets a card with its name and size and a Download button. The file is read only when Download is pressed, in 2 MB chunks.
* **A file the host no longer has** says so in words, with Try again. It keeps the newest 32 a seat shares.
* **In the transcript**, under the step that shared it, at every level. The client reads the step's own output, the `<kind> "<name>", <n> bytes, ...` line `treehouse show` and `show_media` print, and finds the shelf item with that kind, name and size, nearest the step in time. An image up to 4 MB is drawn there once scrolled into view, anything else is a card, and either opens the viewer on that item. A file the host no longer has, because the seat ended or the daemon restarted, says so in words, and a locked device is asked to unlock.
* **By keyboard:** arrows step, Escape closes, Tab stays inside the viewer, and focus returns to the chip. The controls are 44px targets that fit 320px.
* **Ways out (COI-4718):** every preview has its own Close button, Escape, and Android Back. A tap around the file closes the full viewer and the raised sheet, not the panel beside the seat.

## A seat brings a file up (COI-3895)

* **The Files tab** sits in the side panel once a seat has shared anything, the same shelf docked beside the seat with Pop out and Close. Pop out opens the full viewer on that file, and Close puts the panel back as it was. Kai's own tap on a file moves focus to that Close. A file a seat brings up takes no focus, so her typing stays where it was.
* **A seat's focus** is a `media` push with `focus: true`, or a `media_focus {session, media_id}` push for a file already shared ([COI-3900](media-daemon.md) is the daemon half). The seat's panel opens the Files tab on that file, beside the seat or as the raised sheet, and a file shared after it does not take the view. A focus for a file the shelf does not hold changes nothing. A focus for a seat Kai is not looking at waits until she opens it.
* **Below the split, a question keeps the sheet down**, so the focused file sits above the first question the seat asks with it up, inside the card's own overlay, and goes when that question is answered. The question keeps its height and the picture gives way, down to 112px.
* **Five tabs** are a tight fit at 320px, so the strip fades at its right edge to say it scrolls, until COI-3865 makes it a dropdown.
* **Try it** with `aterm.mock-media-ask` set beside `aterm.mock-media`: Imp-Dragonfly asks which frame goes on a sticker and focuses frame 2. The journey is `media-focus`.

## What it relies on

A welcome listing `media`. The client subscribes to the `media` channel, which replays the seat's shelf, then reads a file with `media_read {media_id, offset, length}` and `media_data {offset, size, eof, data}`. A frame is capped near 4 MiB, hence the chunks. A host without the feature shows no chip.

## Not in the first slice

Zoom and pan, a PDF or 3D viewer, thumbnails, and any way for the person to send a file back. Download works in a browser, and in the app through the `savefile` plugin ([save-file.md](save-file.md), COI-3593). An app without the plugin shows no Download and says it cannot save files yet.

## Trying it with no daemon that shares files

The bed's mock scripts the frames (`shareMedia`). The dev Mock host shares five synthetic files from Imp-Dragonfly once `localStorage.setItem("aterm.mock-media", "1")` is set and the page is reloaded. Until COI-3743 an Android build reached them through the Demo host row, and was checked there on 2026-11-10 at 412px: the chip, a 320 by 180 image rotated twice and kept inside the stage, an H.264 clip that decodes and plays with the native controls, and the file card. The journey is `media-viewer`.
