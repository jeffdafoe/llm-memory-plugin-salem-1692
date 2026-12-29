"""Draw the village's zigzag rail fence (LLM-1634) and pack it into
client/assets/trees/rail-fence.png:

    python tools/char-art/railfencepack.py
    python tools/char-art/railfencepack.py --out DIR   # elsewhere
    python tools/char-art/railfencepack.py --check     # the sheet is a fresh pack, nothing cut off

Then import in Godot, and commit both with the .import file. Needs Pillow.

The rails are those of target/railfence.py, but with long sections, or the fence is a dark
heap of rail ends (Jeff, 2026-12-29): a section runs from the middle of one tile to the
middle of the next, and the joints there swing to and fro. So there are two pictures of
each piece, for every other tile, as on a chessboard: on the odd ones (x + y) the joint
swings to the lower right.

One column for each of the sixteen joins (1 for a neighbor in the north, 2 east, 4 south,
8 west); the rows are even, odd, even with snow, odd with snow. The order is that of the
migration (LLM-1634).

The rails reach over their tile, so a cell is larger than the tile of 32: 8 px to each side,
21 above, 3 below. The engine and the client lay the picture's anchor on the same fraction
of the tile (fenceSegmentPos in engine/sim/fence.go), so the tile is where it should be only
with the anchor 0.5 / 0.875: 21 / (56 - 32).
"""
import argparse
import math
import os
import sys

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import railfence as L  # noqa: E402

SHEET = os.path.join("client", "assets", "trees", "rail-fence.png")
TILE, CELL_W, CELL_H = 32, 48, 56
LEFT, ABOVE = 8, 21
TILE_TOP = 38                  # the tile's first row, with the ground on row 63 as in railfence.py
MID_X, MID_Y = 16, 57          # the middle of the tile, on the ground
WOOD = ("2a2017", "564330", "766047", "947a58", "b0966f")
COURSES, STEP = 3, 5.5         # rails on top of each other, and px from one to the next
SWING_X, SWING_Y = 12, 3       # how far a joint is from the middle: sideways only where the fence runs up or down
SHADOW = (18, 22, 14, 110)     # as landscape-art's build.py has it
CAST = (7, 4)                  # how far the top rail's shadow falls


def halves(ways, odd):
    """The halves of the sections in this tile: from, to, how high they lie in their course (the
    sections take turns, or the rails would run through each other), and if the first and the
    last point are ends of the rails. At the tile's edge they run on in the next tile."""
    n, e, s, w = (ways >> k & 1 for k in range(4))
    swing = 1 if odd else -1
    joint = (MID_X + (SWING_X * swing if n or s else 0), MID_Y + SWING_Y * swing)
    if not ways:                                             # two that lie across each other
        return [((5, 61), (27, 56), 0, 1, 1), ((5, 56), (27, 61), 1, 1, 1)]
    out = []
    if n:
        out.append(((MID_X, TILE_TOP), joint, 1 - odd, 0, 1))
    if s:
        out.append((joint, (MID_X, TILE_TOP + TILE), odd, 1, 0))
    if w:
        out.append(((0, MID_Y), joint, 1 - odd, 0, 1))
    if e:
        out.append((joint, (TILE, MID_Y), odd, 1, 0))
    return sorted(out, key=lambda h: h[0][1] + h[1][1])


def shadow(parts):
    """The shadow on the ground, to the lower right as of all that stands in the village. Only
    on the fence's own tile: where two tiles meet, neither lies on the other's shadow, which
    would be darker there."""
    im = Image.new("1", (CELL_W * 2, CELL_H * 2))
    d = ImageDraw.Draw(im)
    for (ax, ay), (bx, by), _, a_ends, _ in parts:
        if not a_ends:                                       # the neighbor's shadow comes over the edge from the west or north
            ax, ay = 2 * ax - bx, 2 * ay - by
        far = [(ax, ay), (bx, by), (bx + CAST[0], by + CAST[1]), (ax + CAST[0], ay + CAST[1])]
        d.polygon([(x + LEFT, y - TILE_TOP + ABOVE) for x, y in far], fill=1)
    return [(x, y) for y in range(ABOVE, ABOVE + TILE) for x in range(LEFT, LEFT + TILE) if im.getpixel((x, y))]


def cell(ways, odd, snow):
    parts = halves(ways, odd)
    f = {}
    for k in range(COURSES):                                 # course by course, or nothing lies on anything
        for i, (a, b, high, a_ends, b_ends) in enumerate(parts):
            up = k * STEP + high * STEP / 2
            dx, dy = b[0] - a[0], b[1] - a[1]
            ox, oy = (v / math.hypot(dx, dy) * L.OVER for v in (dx, dy))
            a_at = (a[0] - ox * a_ends, a[1] - oy * a_ends - up)
            b_at = (b[0] + ox * b_ends, b[1] + oy * b_ends - up)
            L._rail(f, a_at, b_at, i + k, snow and k == COURSES - 1, WOOD)
            for (x, y), ends in ((a_at, a_ends), (b_at, b_ends)):
                if not ends:                                 # no pale cut in the middle of a rail
                    f[(round(x), round(y))] = WOOD[2]
    im = Image.new("RGBA", (CELL_W, CELL_H))
    for at in shadow(parts):
        im.putpixel(at, SHADOW)
    for (x, y), c in f.items():
        at = (int(round(x)) + LEFT, int(round(y)) - TILE_TOP + ABOVE)
        if not (0 <= at[0] < CELL_W and 0 <= at[1] < CELL_H):
            raise SystemExit(f"join {ways} is cut off at {at}")
        im.putpixel(at, tuple(int((c + "ff")[i:i + 2], 16) for i in (0, 2, 4, 6)))
    return im


def sheet():
    im = Image.new("RGBA", (16 * CELL_W, 4 * CELL_H))
    for row in range(4):
        for ways in range(16):
            im.paste(cell(ways, row % 2, row >= 2), (ways * CELL_W, row * CELL_H))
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
    print(path, im.size)


if __name__ == "__main__":
    main()
