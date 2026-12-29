"""PLACEHOLDERS for what lies on a closed road to another village (LLM-1629).

    python tools/landscape-art/road_blockage.py            # client/assets/roads/road-blockage.png
    python tools/landscape-art/road_blockage.py --sql      # the rows of the migration

Four kinds, each for a road from north to south and for one from west to east, one to three
tiles wide, and the stumps of the cut growth. They only show where the thing lies and which
one it is. The real art keeps the ids (engine/sim/road_blockage.go) and brings a migration
of its own, which sets the sheet, the frame, the anchor and the render_scale.

A tile is 16 px here, with render_scale 2. A frame is as wide as the road and one tile more,
half a tile on each side, so that it reaches into the woods; along the road it is two tiles
long. The blockage itself is ONE tile deep, in the middle of the frame.

Needs Pillow.
"""

import os
import random
import sys

from PIL import Image, ImageDraw

T = 16
KINDS = ["washout", "snowdrift", "mire", "growth"]
OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "client", "assets", "roads", "road-blockage.png")
SHEET = "res://assets/roads/road-blockage.png"
STUMP = "16290000-0000-4000-8000-000000000001"


def frames():
    """(kind, way, width, x, y, w, h) for each. way 1 is north to south, 2 is west to east."""
    y = 0
    for kind in KINDS:
        x = 0
        for way in (1, 2):
            for width in (1, 2, 3):
                w, h = ((width + 1) * T, 2 * T) if way == 1 else (2 * T, (width + 1) * T)
                yield kind, way, width, x, y, w, h
                x += w
        y += 4 * T


def asset_id(kind, way, width):
    return "16290000-0000-4000-8000-000000000%d%d%d" % (KINDS.index(kind) + 1, way, width)


def draw(kind, w, h, across):
    """One frame. across: the thing lies from left to right, over a road that runs up and down."""
    rnd = random.Random(kind + str((w, h)))
    long, deep = (w, h) if across else (h, w)
    im = Image.new("RGBA", (long, deep), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    mid = deep / 2
    edge = [(x, rnd.uniform(-2, 2), rnd.uniform(-2, 2)) for x in range(0, long + 4, 4)]

    def band(half, colour):
        d.polygon([(x, mid - half + a) for x, a, _ in edge] + [(x, mid + half + b) for x, _, b in reversed(edge)], fill=colour)

    def dots(count, half, colours, size):
        for _ in range(count * long // T):
            x, y, r = rnd.uniform(1, long - 2), mid + rnd.uniform(-half, half), rnd.uniform(*size)
            d.ellipse([x - r, y - r * 0.7, x + r, y + r * 0.7], fill=rnd.choice(colours))

    if kind == "washout":
        band(11, "#4a3a2a"), band(8, "#6b5136"), band(6, "#7a6a4e")
        for _ in range(3 * long // T):
            x, y = rnd.uniform(0, long - 6), mid + rnd.uniform(-4, 4)
            d.line([x, y, x + 6, y], fill="#b9ab8a")
        dots(3, 10, ["#8c8a84", "#6e6c68"], (1.2, 2.4))
    elif kind == "snowdrift":
        band(12, "#b8c8d8"), band(9, "#e4edf4"), band(5, "#ffffff")
        for _ in range(2 * long // T):
            x, y = rnd.uniform(3, long - 3), mid + rnd.uniform(-5, 5)
            d.line([x, y, x, y - 5], fill="#4c5a3c")
            d.line([x - 2, y - 2, x, y - 4, x + 2, y - 2], fill="#4c5a3c")
    elif kind == "mire":
        band(11, "#3a2f25"), band(8, "#241c16")
        dots(4, 6, ["#3d3228", "#52483a"], (1, 2.5))
        x = long / 2
        d.arc([x - 6, mid - 9, x + 6, mid + 3], 180, 360, fill="#8a6a44", width=2)
        d.line([x, mid - 8, x, mid - 2], fill="#8a6a44")
        d.line([x - 5, mid - 5, x + 5, mid - 5], fill="#8a6a44")
    else:
        dots(26, 10, ["#3f5a2c", "#56743a", "#2f4522", "#6c4f34"], (1.5, 3.5))
        for _ in range(2 * long // T):
            x, y = rnd.uniform(3, long - 3), mid + rnd.uniform(0, 7)
            d.line([x, y, x, y - 11], fill="#e2dccb")
            d.ellipse([x - 3, y - 14, x + 3, y - 8], fill="#7f9a4a")
    return im if across else im.transpose(Image.Transpose.ROTATE_90)


def build():
    all_frames = list(frames())
    bottom = 4 * T * len(KINDS)
    sheet = Image.new("RGBA", (max(f[3] + f[5] for f in all_frames), bottom + T), (0, 0, 0, 0))
    for kind, way, width, x, y, w, h in all_frames:
        sheet.paste(draw(kind, w, h, way == 1), (x, y))
    d = ImageDraw.Draw(sheet)
    for x in (4, 9):
        d.rectangle([x, bottom + 9, x + 3, bottom + 13], fill="#6c4f34")
        d.ellipse([x, bottom + 7, x + 3, bottom + 10], fill="#d8c49a")
    return sheet


def sql():
    """asset id, name, footprint left right top bottom, anchor x y, frame x y w h"""
    rows = []
    for kind, way, width, x, y, w, h in frames():
        before, after = (width - 1) // 2, width // 2
        # Half a tile of the frame lies before the first tile, and the object stands on the
        # middle of its anchor tile.
        along = (0.5 + before + 0.5) / (width + 1)
        name = "Road %s, %s, %d wide" % (kind, "north to south" if way == 1 else "west to east", width)
        foot, anchor = ((before, after, 0, 0), (along, 0.5)) if way == 1 else ((0, 0, before, after), (0.5, along))
        rows.append("('%s', '%s', %d, %d, %d, %d, %.10g, %.10g, %d, %d, %d, %d)" % ((asset_id(kind, way, width), name) + foot + anchor + (x, y, w, h)))
    return ",\n        ".join(rows)


if __name__ == "__main__":
    if "--sql" in sys.argv:
        print(sql())
    else:
        os.makedirs(os.path.dirname(OUT), exist_ok=True)
        build().save(OUT)
