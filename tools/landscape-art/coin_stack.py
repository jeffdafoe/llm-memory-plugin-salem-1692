"""Cuts the coin stack beside the purse in the top bar (LLM-1571) to size.

    python tools/landscape-art/coin_stack.py
    python tools/landscape-art/coin_stack.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/coin_stack.py --check     # a fresh paint

An image model painted it (paintings/coin-stack.webp, its prompt in
paintings/coin-stack.json). Writes client/assets/ui/coin-stack.png. Like the
pointer this is not pixel art: it is several times larger than top_bar.gd
shows it, and drawn smoothed.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image

from pointer import HERE, OUT_DIR, shrink

PAINTING = os.path.join(HERE, "paintings", "coin-stack.webp")
NAME = "coin-stack.png"
SIZE = 128  # square, the stack in the middle


def paint():
    stack = Image.open(PAINTING).convert("RGBA")
    scale = SIZE / max(stack.size)
    stack = shrink(stack, (round(stack.width * scale), round(stack.height * scale)))
    out = Image.new("RGBA", (SIZE, SIZE))
    out.paste(stack, ((SIZE - stack.width) // 2, (SIZE - stack.height) // 2))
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
