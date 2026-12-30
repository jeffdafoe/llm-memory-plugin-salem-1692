"""Cuts the icons of Your Pack, and the knapsack on the top bar's Pack button
(LLM-1645), to size.

    python tools/landscape-art/pack_icons.py
    python tools/landscape-art/pack_icons.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/pack_icons.py --check     # a fresh paint

An image model painted them, nine goods to a sheet (paintings/pack-goods-*.webp,
paintings/knapsack.webp). paintings/pack-icons.json has the prompts, and for each
sheet the kinds of its nine squares, row by row. Writes

    client/assets/ui/pack/<item kind>.png   which inventory_panel.gd finds by name
    client/assets/ui/knapsack.png

Like the coin stack this is not pixel art: it is larger than the client shows it,
and drawn smoothed. A new good: paint it, add its square, run this. A good with no
icon shows unknown.png.
"""

import argparse
import json
import os
import sys

import numpy as np
from PIL import Image

from pointer import HERE, OUT_DIR, shrink

PAINTINGS = os.path.join(HERE, "paintings")
SIZE = 256         # a good's card shows its icon this large (LLM-1651)
KNAPSACK_SIZE = 128
FIT = 122 / 128    # the long side of the subject, as a share of it
SOLID = 24         # alpha above this belongs to the subject


def icon(square, size=SIZE):
    ys, xs = np.nonzero(np.asarray(square)[..., 3] > SOLID)
    subject = square.crop((xs.min(), ys.min(), xs.max() + 1, ys.max() + 1))
    scale = size * FIT / max(subject.size)
    subject = shrink(subject, (max(1, round(subject.width * scale)), max(1, round(subject.height * scale))))
    out = Image.new("RGBA", (size, size))
    out.paste(subject, ((size - subject.width) // 2, (size - subject.height) // 2))
    return out


def touches_the_edge(square):
    solid = np.asarray(square)[..., 3] > SOLID
    return bool(solid[0].any() or solid[-1].any() or solid[:, 0].any() or solid[:, -1].any())


def paint():
    """File name under client/assets/ui -> picture."""
    with open(os.path.join(PAINTINGS, "pack-icons.json"), encoding="utf-8") as f:
        sheets = json.load(f)["sheets"]
    out = {"knapsack.png": icon(Image.open(os.path.join(PAINTINGS, "knapsack.webp")).convert("RGBA"), KNAPSACK_SIZE)}
    for name, sheet in sheets.items():
        picture = Image.open(os.path.join(PAINTINGS, name + ".webp")).convert("RGBA")
        cuts = [round(i * picture.width / 3) for i in range(4)]
        for i, kind in enumerate(sheet["kinds"]):
            if kind in sheet.get("not_used", []):
                continue
            row, column = divmod(i, 3)
            square = picture.crop((cuts[column], cuts[row], cuts[column + 1], cuts[row + 1]))
            if touches_the_edge(square):
                sys.exit("%s: %s is not inside its square" % (name, kind))
            out["pack/%s.png" % kind] = icon(square)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    pictures = paint()
    if args.check:
        stale = []
        for name, picture in pictures.items():
            path = os.path.join(args.out, name)
            if not os.path.exists(path) or not np.array_equal(np.asarray(Image.open(path)), np.asarray(picture)):
                stale.append(name)
        print("FAIL not a fresh paint: %s" % ", ".join(stale) if stale else "ok, %d pictures" % len(pictures))
        sys.exit(1 if stale else 0)
    os.makedirs(os.path.join(args.out, "pack"), exist_ok=True)
    for name, picture in pictures.items():
        picture.save(os.path.join(args.out, name), optimize=True)
    print(len(pictures), "pictures in", args.out)


if __name__ == "__main__":
    main()
