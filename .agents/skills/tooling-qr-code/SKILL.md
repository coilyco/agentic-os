---
name: tooling-qr-code
description: Make a QR code offline and prove it scans by decoding the image back. Use when a page, slide, card or sign needs a QR code, or when an existing QR image must be checked. Triggers - QR code, qr, scan code, link to a code.
---

# QR code

The agent never hands over a QR code it has not decoded. An encoder can write a
valid image of the wrong text, or a code too dense to scan, and only reading the
image back shows it.

## Make one

```text
uv run --script scripts/qr.py make TEXT OUT.png [--ecc l|m|q|h] [--scale N]
```

The script encodes with `segno`, writes a PNG with the four-module quiet zone,
decodes that PNG with OpenCV's QR detector, and exits non-zero unless the decoded
text equals `TEXT`. No network call runs at encode or decode time. The first run
resolves its three packages from the `uv` cache, which a host with no cache
needs a network for once.

* **Correction level** - the default `m` fits a screen. Use `q` or `h` for print or a logo laid over the code.
* **Size** - `--scale` is pixels per module, 8 by default. A shorter payload gives a sparser, easier code, so put a short link in the code and the long address behind it.
* **Colour** - leave it black on white. A decoder reads contrast, and an inverted or tinted code fails on some phones.

## Check an existing image

```text
uv run --script scripts/qr.py verify IMAGE [--expect TEXT]
```

It prints the decoded text, and fails when nothing decodes or when `--expect`
differs. Run it on the file that will ship, not on the one the generator wrote
first, because a resize or a screenshot is where a code stops scanning.

## What it proves

A decode by OpenCV proves the image holds a readable code for that text. It does
not prove a given phone camera reads it at the printed size, so a sign or card
for print still gets one scan from a real device when one is at hand.
