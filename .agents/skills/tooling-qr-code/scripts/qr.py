#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.10"
# dependencies = ["segno>=1.6", "opencv-python-headless>=4.8", "numpy"]
# ///
"""Make a QR code offline and prove it by decoding the image back.

    qr.py make TEXT OUT.png [--ecc l|m|q|h] [--scale N]
        write a PNG, decode it, fail on a mismatch
    qr.py verify IMAGE [--expect TEXT]
        decode an existing image, optionally compare
"""
import argparse
import sys

import cv2
import segno


def decode(path: str) -> str:
    image = cv2.imread(path, cv2.IMREAD_GRAYSCALE)
    if image is None:
        sys.exit(f"cannot read an image at {path}")
    # OpenCV's detector misses a code sitting flush on the edge, so pad it white.
    image = cv2.copyMakeBorder(image, 40, 40, 40, 40, cv2.BORDER_CONSTANT, value=255)
    text, points, _ = cv2.QRCodeDetector().detectAndDecode(image)
    if points is None or not text:
        sys.exit(f"no QR code decoded from {path}")
    return text


def make(text: str, out: str, ecc: str, scale: int) -> None:
    segno.make(text, error=ecc, micro=False).save(out, kind="png", scale=scale, border=4)
    back = decode(out)
    if back != text:
        sys.exit(f"round trip failed: wrote {text!r}, decoded {back!r}")
    print(f"ok {out} decodes to the {len(text)} characters it was made from")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    one = sub.add_parser("make")
    one.add_argument("text")
    one.add_argument("out")
    one.add_argument("--ecc", default="m", choices=list("lmqh"))
    one.add_argument("--scale", type=int, default=8)
    two = sub.add_parser("verify")
    two.add_argument("image")
    two.add_argument("--expect")
    args = parser.parse_args()
    if args.cmd == "make":
        make(args.text, args.out, args.ecc, args.scale)
        return
    text = decode(args.image)
    if args.expect is not None and text != args.expect:
        sys.exit(f"decoded {text!r}, expected {args.expect!r}")
    print(text)


if __name__ == "__main__":
    main()
