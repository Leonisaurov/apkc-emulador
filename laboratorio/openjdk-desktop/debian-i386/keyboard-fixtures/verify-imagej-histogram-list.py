#!/usr/bin/env python3
"""Validate the pinned ImageJ 1.36b 64×64 black histogram's first six table rows."""
import csv
import io
import subprocess
import sys
from pathlib import Path

from PIL import Image, ImageOps


SCALE = 6
EXPECTED = [(str(n), "0" if n else "4096") for n in range(6)]


def text(im, psm, chars="", tsv=False):
    png = io.BytesIO()
    im.save(png, format="PNG")
    args = ["tesseract", "stdin", "stdout", "--psm", str(psm)]
    if chars:
        args += ["-c", "tessedit_char_whitelist=" + chars]
    if tsv:
        args += ["tsv"]
    return subprocess.run(
        args, input=png.getvalue(), stdout=subprocess.PIPE,
        stderr=subprocess.DEVNULL, check=True, timeout=12,
    ).stdout.decode().strip().lower()


def validate(frame):
    # The browser's screenshot exporter scales each guest coordinate by six.
    # Bound decoding/work and keep all tabular regions inside the capture.
    with Image.open(frame) as png:
        if png.format != "PNG" or not (110*SCALE <= png.width <= 640*SCALE and
                                       155*SCALE <= png.height <= 480*SCALE):
            return False
        im = png.convert("RGB")
    words = csv.DictReader(io.StringIO(text(im, 6, tsv=True)), delimiter="\t")
    anchors = [row for row in words if row.get("text", "").strip() == "value"]
    if not 1 <= len(anchors) <= 4:
        return False

    def read(x, y, w, h, chars, psm=7):
        box = (x*SCALE, y*SCALE, (x+w)*SCALE, (y+h)*SCALE)
        return text(ImageOps.expand(im.crop(box), border=12, fill="white"), psm, chars)

    matches = 0
    for row in anchors:
        # In the reference layout the left word actually begins at (20,39).
        x = (int(row["left"]) + 3)//SCALE - 20
        y = (int(row["top"]) + 3)//SCALE - 39
        if x+17 < 0 or y+34 < 0 or (x+106)*SCALE > im.width or (y+154)*SCALE > im.height:
            continue
        letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
        if read(x+17, y+34, 39, 18, letters) != "value" or read(x+69, y+34, 37, 18, letters) != "count":
            continue
        digits = "0123456789"
        # Use independent single-cell crops. The left column next to the
        # window edge is not one searchable line of OCR together with Count.
        rows = [
            (read(x+20, y+55+17*i, 8, 14, digits, 7 if i == 0 else 13),
             read(x+68, y+55+17*i, 33, 14, digits))
            for i in range(6)
        ]
        matches += rows == EXPECTED
    return matches == 1


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("usage: verify-imagej-histogram-list.py cropped-original-frame.png")
    if not validate(Path(sys.argv[1])):
        raise SystemExit("missing or incorrect ImageJ Value/Count rows")
    print("IMAGEJ_HISTOGRAM_LIST_ROWS_0_5_EXACT_OK 0=4096 1=0 2=0 3=0 4=0 5=0")
