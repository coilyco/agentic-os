# macOS screen recordings

Four traps cost real time in one editing session, and each looks like an unrelated failure.

## The file name contains U+202F

macOS writes a narrow no-break space before AM or PM. `Screen Recording 2026-09-01 at 1.15.37 AM.mov` is not the name on disk, so a typed path fails with "No such file or directory" while `find` lists the file.

The agent globs the file (`Screen Recording 2026-09-01 at 1.15.37*.mov`) or symlinks it to a clean name first, and works from the symlink.

## The recording is variable frame rate

A long static stretch yields frames whose timestamps are seconds apart. Input `-t` does not bound filtered output, so a segment asked for 9 seconds comes out minutes long.

The agent resets the timestamps, fixes a rate it chose, and puts `-t` on the output:

```text
ffmpeg -hide_banner -n -ss START -i INPUT -vf "setpts=PTS-STARTPTS,fps=30" -t DURATION OUTPUT
```

## Find the still windows before choosing a cut

A timestamp picked by eye from one frame lands mid-scroll, because the screen moved between the frame measured and the clip cut. The agent lists the change events instead:

```text
ffmpeg -hide_banner -ss T -t D -i INPUT -vf "fps=2,scale=640:-2,select='gt(scene,0.0015)',metadata=print:file=-" -f null -
```

Each gap between change events is a window where the screen is still. The agent crops to one region first when only one kind of activity matters, such as the terminal pane. To find content in a long recording, the agent samples frames and reads them with OCR. macOS ships no tesseract, so Vision.framework through a small `swiftc` binary reads terminal text well.

## The build has no drawtext

`drawtext` needs libfreetype, and Homebrew's ffmpeg often ships without it. The agent checks `ffmpeg -hide_banner -filters` before planning burned-in text. Without it, the agent renders the text to a PNG and uses `overlay`.

Pillow is often absent too, and AppKit through `swiftc` is a dependency-free fallback. `NSImage` with `lockFocus` renders at the display backing scale, so a 1920x1080 canvas comes out 3840x2160 on a Retina Mac. The agent draws into an `NSBitmapImageRep` with explicit `pixelsWide` and `pixelsHigh`, then checks the output dimensions.

## A silent audio track

`-shortest` against an infinite `anullsrc` is correct. Putting `-t` on the `anullsrc` input truncates the whole output to that length, and the encode looks successful while it is a fraction of a second long. The agent probes the duration after muxing.

## Filming a live web canvas

The agent drives the app with browser automation and pulls frames off the canvas rather than screenshotting the page, because screenshot round trips are too slow for motion and a page screenshot includes UI chrome the canvas lacks.

* One `page.evaluate` loop captures `canvas.toDataURL('image/jpeg', q)` into an array and saves it to a file.
* The same payload returns the measured elapsed time. The agent computes the true capture rate from it, since that rate is what makes real-speed playback real.
* The file decodes into a numbered frame sequence, and the agent passes that rate to `-framerate`.
