"""Paints the log that a felled forest tree is cut into (LLM-1722), one for each
kind of tree. The client piles them beside the stump while the tree is cut up
(client/scripts/felled_tree.gd).

    python tools/landscape-art/cut_logs.py            # client/assets/trees/cut-logs.png
    python tools/landscape-art/cut_logs.py --out DIR
    python tools/landscape-art/cut_logs.py --check

The sheet has one 28x12 frame for each kind, below each other in the order of
KINDS (felled_tree.gd has the same order). A log is fresh, so it has one look for
all seasons: bark in its tree's own colours, and a pale sawn end toward the right.
"""

import argparse
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

import build as B
import cut_stumps as C
import fallen as F
import stumps as ST

NAME = "cut-logs.png"
FRAME = (28, 12)
KINDS = ["white-pine", "hemlock", "red-oak", "american-chestnut", "sugar-maple", "white-ash", "paper-birch"]


def log(kind, seed):
    ST.use_frame(*FRAME)
    bark = C.tree_kind("stump-" + kind).species.bark
    canvas = Image.new("RGBA", (FRAME[0] * B.S, FRAME[1] * B.S), (0, 0, 0, 0))
    birch = kind == "paper-birch"
    ST.draw_log(ImageDraw.Draw(canvas), random.Random(seed), (3, 5.2), (22.5, 6.0), 3.3, "sawn", "solid", 0, bark, "summer", birch=birch)
    return ST.shrink(canvas, bark + F.PALE + (["1e1c1a"] if birch else []))


def build_sheet():
    sheet = Image.new("RGBA", (FRAME[0], FRAME[1] * len(KINDS)))
    for i, kind in enumerate(KINDS):
        sheet.paste(log(kind, 40 + i), (0, i * FRAME[1]))
    return sheet


def main():
    parser = argparse.ArgumentParser(description="Paint the logs that a felled tree is cut into.")
    parser.add_argument("--out", default=B.OUT_DIR, help="where the sheet goes (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    path = os.path.join(args.out, NAME)
    if args.check:
        have, want = Image.open(path).convert("RGBA"), build_sheet()
        same = have.size == want.size and ImageChops.difference(have, want).getbbox(alpha_only=False) is None
        print("%s: %s" % (NAME, "ok" if same else "BAD, is not what this script paints"))
        sys.exit(0 if same else 1)
    build_sheet().save(path, optimize=True)
    print("painted", NAME)


if __name__ == "__main__":
    main()
