"""Cuts the stamp of the buttons on parchment (LLM-1663) to size.

    python tools/landscape-art/stamp_button.py
    python tools/landscape-art/stamp_button.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/stamp_button.py --check     # a fresh paint

An image model painted it as black ink on white (paintings/stamp-button.webp, its
prompts in paintings/stamp-button.json). Writes client/assets/ui/stamp-button.png:
white, with the ink as its alpha, so that stamp_box.gd can print it in any color. It
is four times as large as a button of 46 px, and drawn smoothed. stamp_box.gd knows
where its parts are (CUTS_X, CUTS_Y): mind that when the size changes.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image

from pointer import HERE, OUT_DIR

PAINTING = os.path.join(HERE, "paintings", "stamp-button.webp")
NAME = "stamp-button.png"
SIZE = (420, 184)


def paint():
    ink = 255 - np.asarray(Image.open(PAINTING).convert("L")).astype(int)
    # The white of the painting is not quite white, nor its black quite black.
    ink = np.clip((ink - 24) * 255 // (255 - 48), 0, 255).astype(np.uint8)
    alpha = Image.fromarray(ink).resize(SIZE, Image.BOX)
    out = Image.new("RGBA", SIZE, (255, 255, 255, 0))
    out.putalpha(alpha)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    image = paint()
    path = os.path.join(args.out, NAME)
    if args.check:
        fresh = os.path.exists(path) and np.array_equal(np.asarray(Image.open(path)), np.asarray(image))
        print("ok" if fresh else "FAIL %s is not a fresh paint" % NAME)
        sys.exit(0 if fresh else 1)
    os.makedirs(args.out, exist_ok=True)
    image.save(path, optimize=True)
    print(path, image.size)


if __name__ == "__main__":
    main()
