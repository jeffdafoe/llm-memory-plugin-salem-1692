"""Cuts the puffs of smoke that chimney_smoke.gd draws (LLM-1590).

    python tools/landscape-art/smoke_puffs.py
    python tools/landscape-art/smoke_puffs.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/smoke_puffs.py --check     # a fresh paint, the client's numbers

An image model painted them, white on black, on one page
(paintings/smoke-puffs.webp, its prompt in paintings/smoke-puffs.json). Writes
client/assets/smoke/puffs.png: one row of square cells, a puff in the middle of
each. How bright the painting is becomes how thick the smoke is, and the
picture's own colour is only a light grey shade, as the client tints it: soot
for a forge, pale for a hearth.

Every puff has as much smoke in it as a disc of radius RADIUS, so a puff the
client draws at a radius is as big as that radius says whatever its shape; a
long one reaches further out, up to the cell's edge.
"""

import argparse
import os
import re
import sys

import numpy as np
from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, "..", ".."))
PAINTING = os.path.join(HERE, "paintings", "smoke-puffs.webp")
OUT_DIR = os.path.join(ROOT, "client", "assets", "smoke")
SCRIPT = os.path.join(ROOT, "client", "scripts", "chimney_smoke.gd")
NAME = "puffs.png"

CELL = 192
RADIUS = 64
FILL = 0.8              # a disc's thickness, for the measure above
# Each puff's box on the painting: left, top, right, bottom. The page's other
# two have flat undersides, like clouds in a sky, and are left out.
BOXES = [
    (20, 40, 326, 332), (380, 90, 612, 290), (56, 400, 316, 626), (412, 440, 600, 610),
    (668, 380, 994, 646), (416, 680, 662, 990), (728, 740, 960, 966),
]
BLACK = 24              # as dark as this is the page
WHITE = 215             # as bright as this is the thickest smoke
SHADE = (0.74, 1.0)     # the picture's own grey, thin smoke to thick


def cut(page, box):
    """A puff's thickness, 0 to 1, cut to its box."""
    part = page[box[1]:box[3], box[0]:box[2]]
    thick = ((part - BLACK) / (WHITE - BLACK)).clip(0, 1)
    rim = np.concatenate((thick[0], thick[-1], thick[:, 0], thick[:, -1]))
    if rim.max() > 0.1:
        raise SystemExit("the box %s cuts through smoke" % (box,))
    ys, xs = np.nonzero(thick > 0.02)
    return thick[ys.min():ys.max() + 1, xs.min():xs.max() + 1]


def paint():
    page = np.asarray(Image.open(PAINTING).convert("L"), dtype=np.float32)
    sheet = np.zeros((CELL, CELL * len(BOXES)), dtype=np.float32)
    for i, box in enumerate(BOXES):
        thick = cut(page, box)
        scale = (FILL * np.pi * RADIUS ** 2 / thick.sum()) ** 0.5
        scale = min(scale, (CELL - 4) / max(thick.shape))
        h, w = (max(1, round(n * scale)) for n in thick.shape)
        small = np.asarray(Image.fromarray(thick).resize((w, h), Image.LANCZOS)).clip(0, 1)
        x, y = i * CELL + (CELL - w) // 2, (CELL - h) // 2
        sheet[y:y + h, x:x + w] = small
    grey = SHADE[0] + (SHADE[1] - SHADE[0]) * sheet
    out = np.stack([grey, grey, grey, sheet], -1)
    return Image.fromarray((out * 255).round().astype(np.uint8), "RGBA")


def check(path, image):
    """What is wrong, if anything: a stale sheet, or numbers the client has not."""
    wrong = []
    if not os.path.exists(path) or not np.array_equal(np.asarray(Image.open(path)), np.asarray(image)):
        wrong.append("%s is not a fresh paint" % NAME)
    with open(SCRIPT, encoding="utf-8") as f:
        script = f.read()
    for name, value in (("PUFF_CELL", CELL), ("PUFF_RADIUS", RADIUS)):
        found = re.search(r"^const %s := (\d+)" % name, script, re.M)
        if not found or int(found.group(1)) != value:
            wrong.append("chimney_smoke.gd %s should be %d" % (name, value))
    return wrong


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    image = paint()
    path = os.path.join(args.out, NAME)
    if args.check:
        wrong = check(path, image)
        print("\n".join("FAIL " + w for w in wrong) or "ok")
        sys.exit(1 if wrong else 0)
    os.makedirs(args.out, exist_ok=True)
    image.save(path, optimize=True)
    print(path, image.size)


if __name__ == "__main__":
    main()
