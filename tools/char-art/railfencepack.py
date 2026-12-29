"""Pack the zigzag rail fence (LLM-1634, drawn by target/railfence.py) into the village's
sheet, client/assets/trees/rail-fence.png:

    python tools/char-art/railfencepack.py
    python tools/char-art/railfencepack.py --out DIR   # elsewhere
    python tools/char-art/railfencepack.py --check     # the sheet is a fresh pack, nothing cut off

Then import in Godot, and commit both with the .import file. Needs Pillow.

One column for each of the sixteen joins (1 for a neighbor in the north, 2 east, 4 south,
8 west), the second row with snow. The order is that of the migration (LLM-1634).

The rails reach over their tile, so a cell is larger than the tile of 32: 8 px to each side,
21 above, 3 below. The engine and the client lay the picture's anchor on the same fraction
of the tile (fenceSegmentPos in engine/sim/fence.go), so the tile is where it should be only
with the anchor 0.5 / 0.875: 21 / (56 - 32).
"""
import argparse
import os
import sys

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import railfence as L  # noqa: E402

SHEET = os.path.join("client", "assets", "trees", "rail-fence.png")
TILE, CELL_W, CELL_H = 32, 48, 56
LEFT, ABOVE = 8, 21
TILE_TOP = 38                  # the tile's first row in railfence.py
SHADOW = (18, 22, 14, 110)     # as landscape-art's build.py has it
CAST = (7, 4)                  # how far the top rail's shadow falls
ANCHOR = (LEFT / (CELL_W - TILE), ABOVE / (CELL_H - TILE))


def shadow(ways):
    """The shadow on the ground, to the lower right as of all that stands in the village. Only
    on the fence's own tile: where two tiles meet, neither lies on the other's shadow, which
    would be darker there."""
    im = Image.new("1", (CELL_W * 2, CELL_H * 2))
    d = ImageDraw.Draw(im)
    w = ways >> 3 & 1
    for (ax, ay), (bx, by) in L.legs_of(ways):
        if w and ax < 0:                                     # the neighbor's shadow comes over the edge
            ax, ay = ax - 8, ay - 2
        far = [(ax, ay), (bx, by), (bx + CAST[0], by + CAST[1]), (ax + CAST[0], ay + CAST[1])]
        d.polygon([(x + LEFT, y - TILE_TOP + ABOVE) for x, y in far], fill=1)
    return {(x, y) for y in range(ABOVE, ABOVE + TILE) for x in range(LEFT, LEFT + TILE) if im.getpixel((x, y))}


def cell(ways, snow):
    im = Image.new("RGBA", (CELL_W, CELL_H))
    for at in shadow(ways):
        im.putpixel(at, SHADOW)
    for (x, y), c in L.rail_fence(ways, snow).items():
        at = (int(round(x)) + LEFT, int(round(y)) - TILE_TOP + ABOVE)
        if not (0 <= at[0] < CELL_W and 0 <= at[1] < CELL_H):
            raise SystemExit(f"join {ways} is cut off at {at}")
        im.putpixel(at, tuple(int((c + "ff")[i:i + 2], 16) for i in (0, 2, 4, 6)))
    return im


def sheet():
    im = Image.new("RGBA", (16 * CELL_W, 2 * CELL_H))
    for row, snow in enumerate((False, True)):
        for ways in range(16):
            im.paste(cell(ways, snow), (ways * CELL_W, row * CELL_H))
    return im


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    path = os.path.normpath(os.path.join(HERE, "..", "..", SHEET))
    if args.out:
        path = os.path.join(args.out, os.path.basename(SHEET))
    im = sheet()
    if args.check:
        with Image.open(path) as had:
            if had.size != im.size or had.convert("RGBA").tobytes() != im.tobytes():
                raise SystemExit(f"{path} is not a fresh pack")
        print("ok")
        return
    im.save(path)
    print(path, im.size, "anchor", ANCHOR)


if __name__ == "__main__":
    main()
