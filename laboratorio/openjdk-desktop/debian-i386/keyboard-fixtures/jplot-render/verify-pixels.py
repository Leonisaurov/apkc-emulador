#!/usr/bin/env python3
"""Read only an optional local capture of the 800×600 JPlot witness."""
from pathlib import Path
import sys
from PIL import Image

with Image.open(Path(sys.argv[1])) as png:
    assert png.size == (800, 600)
    pixels = png.convert("RGB")

def blue_near(x, y):
    sample = pixels.crop((x-3, y-3, x+4, y+4))
    return sum(r < 180 and abs(r-g) <= 3 and b-r >= 30 for r,g,b in sample.getdata())

on_curve = [blue_near(x, y) for x, y in [(554,317),(630,287),(706,235),(783,162)]]
off_curve = blue_near(555,230)
assert min(on_curve) >= 3, on_curve
assert off_curve == 0, off_curve
print("APKC_JPLOT_BLUE_QUADRATIC_PIXELS", on_curve, off_curve)
