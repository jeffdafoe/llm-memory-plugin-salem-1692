"""Finishes what lies on a closed road to another village (LLM-1629) from large
paintings.

    python tools/landscape-art/road_blockage.py            # client/assets/roads/road-<kind>.png
    python tools/landscape-art/road_blockage.py --check
    python tools/landscape-art/road_blockage.py --sql      # the rows of the migration

An image model painted each one INTO a picture of our own village (paintings/
road-scene), so that it has our scale, our light and our drawing, and then once
more alone on grey. The prompts are in paintings/road-blockage.json. This script
only cuts it out, makes it small and lets its two ends run out raggedly under the
trees. It must not force it onto a palette or blur it: that was tried first, and
a good painting came out as a brown slab.

A kind has one painting for a road from north to south and one for a road from
west to east, each also in snow. The three widths are cut from the same one. The
engine knows the assets by their ids (engine/sim/road_blockage.go) and blocks as
many tiles as the road is wide, over DEEP tiles of its length.

Needs Pillow and numpy, the versions named in evergreens.py.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
PAINTINGS = os.path.join(HERE, "paintings")
OUT_DIR = os.path.join(HERE, "..", "..", "client", "assets", "roads")
# Game pixels to one of a painting. From north to south it is that of road-scene; from west
# to east it is smaller, or the flood would lie along eight tiles of the road.
SCALE = {"ns": 420 / 1024, "we": 276 / 1024}
T, DEEP = 32, 3
KINDS = ["washout", "snowdrift", "mire", "growth"]      # as in the engine: the place is part of the id
LOOKS = [("default", ""), ("winter-snowy", "-snow")]
# How far it reaches into the wood on each side of the road.
REACH = {"ns": 102, "we": 62}
FRAY = 40
# The middle of the closed place in the painting, by kind and way.
MIDDLE = {
    ("washout", "ns"): (510, 562), ("washout", "we"): (504, 575),
}


def pieces(mask):
    """Every connected piece of a mask: its number for each pixel, and the sizes."""
    number, sizes = np.zeros(mask.shape, int), [0]
    high, wide = mask.shape
    for y, x in zip(*np.nonzero(mask)):
        if number[y, x]:
            continue
        stack, count = [(y, x)], 0
        number[y, x] = len(sizes)
        while stack:
            a, b = stack.pop()
            count += 1
            for c, d in ((a + 1, b), (a - 1, b), (a, b + 1), (a, b - 1)):
                if 0 <= c < high and 0 <= d < wide and mask[c, d] and not number[c, d]:
                    number[c, d] = len(sizes)
                    stack.append((c, d))
        sizes.append(count)
    return number, np.array(sizes)


def cut_out(name):
    """The painting without the grey round it: colours, and a mask."""
    page = np.asarray(Image.open(os.path.join(PAINTINGS, name + ".webp")).convert("RGBA")).astype(np.float32)
    rgb = page[..., :3]
    colour, light = rgb.max(-1) - rgb.min(-1), rgb.mean(-1)
    mask = (page[..., 3] > 128) & ((colour > 38) | (light < 70) | (light > 185))
    closed = Image.fromarray((mask * 255).astype(np.uint8)).filter(ImageFilter.MaxFilter(9)).filter(ImageFilter.MinFilter(9))
    number, sizes = pieces(np.asarray(closed) > 0)
    mask = number == sizes.argmax()
    # A grey stone is as grey as the page. What is shut in by the picture belongs to it.
    holes, sizes = pieces(~mask)
    outside = set(np.unique(np.concatenate([holes[0], holes[-1], holes[:, 0], holes[:, -1]])))
    for i in range(1, len(sizes)):
        if i not in outside and sizes[i] < 6000:
            mask |= holes == i
    # And without the pale rim that the grey has left.
    mask = np.asarray(Image.fromarray((mask * 255).astype(np.uint8)).filter(ImageFilter.MinFilter(3))) > 0
    return rgb, mask


def smaller(a, size):
    return np.asarray(Image.fromarray(a.astype(np.float32)).resize(size, Image.BOX))


def frame(rgb, mask, kind, way, width):
    """One piece at game size, and where in it the middle of the closed place is."""
    long = width * T + 2 * REACH[way]
    size = (round(mask.shape[1] * SCALE[way]), round(mask.shape[0] * SCALE[way]))
    cover = smaller(mask, size)
    out = np.stack([smaller(rgb[..., i] * mask, size) / np.maximum(cover, 1e-3) for i in range(3)], -1).clip(0, 255)
    mx, my = (round(v * SCALE[way]) for v in MIDDLE[kind, way])
    solid = cover > 0.5
    if way == "we":     # the same work on its side
        out, solid, mx, my = out.transpose(1, 0, 2), solid.T, my, mx
    left = mx - long // 2
    out, solid = out[:, left:left + long], solid[:, left:left + long]
    rows = np.nonzero(solid.any(1))[0]
    top, bottom = rows.min(), rows.max() + 1
    out, solid, my = out[top:bottom], solid[top:bottom], my - top
    high, wide = solid.shape
    dice = np.random.RandomState(3).rand(high // 9 + 2, wide // 9 + 2).astype(np.float32)
    dice = np.asarray(Image.fromarray(dice).resize((wide, high), Image.BICUBIC))
    end = np.minimum(np.arange(wide), np.arange(wide)[::-1]) / FRAY
    aside = np.abs(np.arange(high) - my)[:, None] / (high / 2)
    solid = solid & (end + (dice - 0.5) * 0.7 - 0.8 * aside * np.clip(1 - end, 0, 1) > 0.32)
    number, sizes = pieces(solid)
    solid = number == sizes.argmax()    # no crumbs in the leaves
    art = np.dstack([out, solid * 255.0]).round().astype(np.uint8)
    art[~solid] = 0
    at = (long // 2, my)
    if way == "we":
        art, at = art.transpose(1, 0, 2), at[::-1]
    return Image.fromarray(art, "RGBA"), at


def build(kind):
    """The sheet of a kind, and for each frame (way, width, look, x, y, w, h, middle x, middle y)."""
    placed, x, y = [], 0, 0
    for way in ("ns", "we"):
        for look, suffix in LOOKS:
            rgb, mask = cut_out("road-%s-%s%s" % (kind, way, suffix))
            tall = 0
            for width in (3, 2, 1):
                art, at = frame(rgb, mask, kind, way, width)
                placed.append((way, width, look, x, y, art, at))
                x, tall = x + art.width + 2, max(tall, art.height)
            x, y = 0, y + tall + 2
    sheet = Image.new("RGBA", (max(p[3] + p[5].width for p in placed), max(p[4] + p[5].height for p in placed)))
    for _, _, _, px, py, art, _ in placed:
        sheet.paste(art, (px, py))
    return sheet, [(way, width, look, px, py, art.width, art.height) + at for way, width, look, px, py, art, at in placed]


def painted():
    return [k for k in KINDS if (k, "ns") in MIDDLE]


def asset_id(kind, way, width):
    return "16290000-0000-4000-8000-000000000%d%d%d" % (KINDS.index(kind) + 1, 1 if way == "ns" else 2, width)


def main():
    parser = argparse.ArgumentParser(description="Finish what lies on a closed road.")
    parser.add_argument("--out", default=OUT_DIR)
    parser.add_argument("--check", action="store_true", help="compare the sheets with a fresh paint")
    parser.add_argument("--sql", action="store_true", help="print the rows of the migration")
    args = parser.parse_args()
    wrong = []
    for kind in painted():
        sheet, frames = build(kind)
        path = os.path.join(args.out, "road-%s.png" % kind)
        if args.sql:
            for way, width, look, x, y, w, h, mx, my in frames:
                print("('%s', '%s', 'res://assets/roads/road-%s.png', %d, %d, %d, %d, %d, %d)," % (asset_id(kind, way, width), look, kind, x, y, w, h, mx, my))
        elif args.check:
            if not np.array_equal(np.asarray(Image.open(path).convert("RGBA")), np.asarray(sheet)):
                wrong.append(path + " is not a fresh paint")
        else:
            os.makedirs(args.out, exist_ok=True)
            sheet.save(path, optimize=True)
            print(path, sheet.size)
    if wrong:
        sys.exit("\n".join(wrong))


if __name__ == "__main__":
    main()
