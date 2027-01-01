"""Pack what was painted for the night watch without a drawing (LLM-1622: the raccoon and the
groundhog, the smoke pot that the raccoon pushed over, the scarecrow and Moses with his
musket) into a sheet of its own:

    python tools/char-art/paintedpack.py

writes client/assets/night-watch/more-animals.webp and
client/scripts/night_watch_more_cells.gd. Then import in Godot, and commit all of it with the
.import file (it asks for mipmaps, and for the smaller, lossy form in the game).
night_watch_art.gd reads the table, which has the form of nightpack.py's.

The paintings are sheets of equal squares in paintings/night-watch/sheets. SHEETS says how
many squares each has and how large it is shown; CAST says which squares a movement is made
of. Feet stand on the lowest px of their row of squares, and the middle of a square is the
animal's place. South, north and east are packed; west is east mirrored.

From the front and from behind only half a walk is painted. The other half is its mirror
image: a number with "m" is that square mirrored.
"""
import json
import os

import numpy as np
from PIL import Image, ImageOps

from nightpack import CLIENT, DENSITY, LARGEST, PAINTINGS, WIDTH, place, twice

SHEET = "assets/night-watch/more-animals.webp"
TABLE = "scripts/night_watch_more_cells.gd"

# sheet: columns, rows, and how many px of a drawing (32 a cell of the field) one square is wide
SHEETS = {
    "raccoon-walk-side": (3, 2, 66.2), "raccoon-walk": (3, 2, 56.6), "raccoon-flee-side": (3, 2, 64.7), "raccoon-flee": (3, 2, 56.6),
    "raccoon-eat": (3, 3, 58.2), "raccoon-loot-side": (3, 2, 66.6), "raccoon-tricks": (3, 3, 59.1),
    "groundhog-walk-side": (3, 2, 56.2), "groundhog-walk": (3, 2, 56.2), "groundhog-flee-side": (3, 2, 63.6), "groundhog-flee": (3, 2, 56.6),
    "groundhog-eat": (3, 3, 57.6), "groundhog-digs": (3, 3, 59.1), "pot-tipped": (1, 1, 46.0),
    "scarecrow": (3, 2, 75.7), "scarecrow-snow": (3, 2, 75.7),
    # Where he fires he is painted smaller than where he waits and loads, for the smoke above him.
    "moses": (3, 3, 66.6), "moses@fires": (3, 3, 83.0), "moses-cold": (3, 3, 66.6), "moses-cold@fires": (3, 3, 83.0),
}
# The foot of its pole is its place, and not the middle of the square: the gust throws it about.
ON_ITS_FOOT = ("scarecrow", "scarecrow-snow")


def steps(sheet, squares, ms):
    """The squares one after another, all for the same time or each for its own."""
    times = ms if isinstance(ms, list) else [ms] * len(squares)
    assert len(times) == len(squares)
    return [(sheet, s, t) for s, t in zip(squares, times)]


def every_way(frames):
    """What is painted from the side only is seen from there, whichever way he was going."""
    return {"south": frames, "north": frames, "east": frames}


def animal(name, walk, flee):
    """walk and flee are the milliseconds of one picture. They fit the speed of the rules."""
    def both(move, squares, ms, side, side_ms):
        return {"south": steps(name + move, squares, ms), "north": steps(name + move, [s + 3 if isinstance(s, int) else "%dm" % (int(s[:-1]) + 3) for s in squares], ms),
                "east": steps(name + move + "-side", side, side_ms)}

    def eats(row):
        # EAT_TIME of the rules in all
        return steps(name + "-eat", [row, row + 1, row + 2, row + 1, row + 2], [100, 120, 110, 120, 250])
    half, run, side = [0, 1, 2, "0m", "1m", "2m"], [0, 1, 2, 0, 1, 2], list(range(6))
    return {"walk": both("-walk", half, walk, side, walk), "flee": both("-flee", run, flee, side, flee),
            "home": both("-flee", run, 55, side, 55), "eat": {"south": eats(3), "north": eats(6), "east": eats(0)}}


def scarecrow(sheet):
    return {"still": {"south": steps(sheet, [0, 1], [2600, 900])}, "gust": {"south": steps(sheet, [2, 3, 4, 3, 4, 5], [120, 260, 260, 200, 200, 300])}}


def moses(sheet):
    return {"waits": {"south": steps(sheet, [0, 1, 0, 2], [3200, 1500, 2400, 1600])},
            "fires": {"south": steps(sheet + "@fires", [3, 4, 5], [140, 700, 900])},
            "loads": {"south": steps(sheet, [6, 7, 8, 7, 8], [1400, 700, 700, 700, 700])}}


CAST = {
    "scarecrow": scarecrow("scarecrow"), "scarecrow_snow": scarecrow("scarecrow-snow"),
    "moses": moses("moses"), "moses_cold": moses("moses-cold"),
    "raccoon": {
        **animal("raccoon", 106, 75),
        # He takes an apple out of the basket, and walks off with it. From behind it does not show.
        "steal": every_way(steps("raccoon-tricks", [0, 1, 2], [550, 550, 600])),
        "loot": {"south": steps("raccoon-tricks", [6, 8, "6m", "8m"], 159), "north": steps("raccoon-walk", [3, 4, 5, "3m", "4m", "5m"], 106),
                 "east": steps("raccoon-loot-side", list(range(6)), 106)},
        "push": every_way(steps("raccoon-tricks", [3, 4, 3, 4], [350, 350, 250, 550])),
        "innocent": every_way(steps("raccoon-tricks", [5], 1000)),
    },
    "groundhog": {
        **animal("groundhog", 96, 80),
        "dig": every_way(steps("groundhog-digs", [0, 1, 0, 1, 1, 2, 3], [350, 200, 150, 200, 200, 350, 450])),
        "up": every_way(steps("groundhog-digs", [4, 5, 6, 7, 8], [200, 200, 800, 200, 500])),
    },
    "heap": {"lies": {"south": steps("groundhog-digs", ["4 heap"], 1000)}},
    # What is left of the smoke pot
    "pot_tipped": {"lies": {way: steps("pot-tipped", [0], 1000) for way in ("south", "east")}},
    "apples_gone": {"empty": {"south": steps("basket", [0], 1000)}},
}

HEADER = '''class_name NightWatchMoreCells
## Where the raccoon and the groundhog of the night watch are on their sheet, and the smoke
## pot that lies on its side.
## GENERATED by tools/char-art/paintedpack.py: change that, pack again, and do not edit it.
## Read it through night_watch_art.gd. The form is that of night_watch_cells.gd.

'''


def squares(name):
    """Each square of a sheet at DENSITY, with its place on the ground at a whole px of the
    drawings: [picture, left, top] in px of the drawings."""
    cols, rows, wide = SHEETS[name]
    whole = Image.open(os.path.join(PAINTINGS, "sheets", name.split("@")[0] + ".webp")).convert("RGBA")
    w, h = whole.width // cols, whole.height // rows
    side = int(round(wide / 2)) * 2 + 8                      # an even number of px, with room to move in
    by = wide * DENSITY / w
    out = []
    for row in range(rows):
        line = [whole.crop((c * w, row * h, c * w + w, row * h + h)) for c in range(cols)]
        ground = max(int(np.nonzero((np.array(im)[..., 3] > 100).any(1))[0][-1]) + 1 for im in line)
        for im in line:
            # One step: scaled, and moved so that the feet stand on the line.
            size = side * DENSITY
            foot = size - 4 * DENSITY
            middle = w / 2
            if name in ON_ITS_FOOT:
                a = np.array(im)[..., 3] > 100
                last = int(np.nonzero(a.any(1))[0][-1])
                middle = float(np.nonzero(a[last - h // 40:last + 1].any(0))[0].mean())
            move = (1 / by, 0, middle - size / 2 / by, 0, 1 / by, ground - foot / by)
            near = im.convert("RGBa").reduce(2) if by < 0.4 else im.convert("RGBa")
            k = near.width / w
            small = near.transform((size, size), Image.AFFINE, tuple(v * k for v in move), Image.BICUBIC).convert("RGBA")
            a = np.array(small)
            a[a[..., 3] < 10] = 0                             # no haze round it
            out.append((Image.fromarray(a, "RGBA"), side // 2, side - 4))
    return out


def basket():
    """The basket beside the boy when somebody has taken his apples: the cider mill's, empty.
    It stands where yard.py's apples() has the full one."""
    im = Image.open(os.path.join(CLIENT, "assets", "structures", "cider-basket.png")).convert("RGBA").crop((0, 0, 30, 30))
    a = np.array(im)
    a[a[..., 3] <= 200] = 0                                  # its shadow is drawn by the game
    return twice(Image.fromarray(a, "RGBA")), 15, 24


def no_crumbs(im):
    """Only the largest thing in the picture: the heap without what flies over it."""
    a = np.array(im)
    rows = (a[..., 3] > 60).sum(1)
    top = max(y for y in range(len(rows)) if rows[y] < 0.3 * rows.max() and rows[y:].argmax() > 0) + 1
    a[:top - 3] = 0
    return Image.fromarray(a, "RGBA")


def cut(im, mid, ground):
    """Without its empty edges, in whole px of the drawings."""
    x0, y0, x1, y1 = im.getbbox()
    x0, y0, x1, y1 = x0 // DENSITY, y0 // DENSITY, -(-x1 // DENSITY), -(-y1 // DENSITY)
    return im.crop((x0 * DENSITY, y0 * DENSITY, x1 * DENSITY, y1 * DENSITY)), x0 - mid, y0 - ground


def pack():
    sheets = {name: squares(name) for name in SHEETS}
    sheets["basket"] = [basket()]
    im, mid, ground = sheets["groundhog-digs"][4]
    heap = (no_crumbs(im), mid, ground)
    pictures, cells, index, frames = {}, [], {}, {}
    for who, moves in CAST.items():
        for move, facings in moves.items():
            for facing, got in facings.items():
                row = []
                for sheet, square, ms in got:
                    mirrored = isinstance(square, str) and square.endswith("m")
                    im, mid, ground = heap if square == "4 heap" else sheets[sheet][int(square[:-1]) if mirrored else square]
                    im, left, top = cut(ImageOps.mirror(im) if mirrored else im, mid, ground)
                    key = (im.tobytes(), (im.width // DENSITY, im.height // DENSITY))
                    pictures[key] = im
                    cell = (key, left, top)
                    if cell not in index:
                        index[cell] = len(cells)
                        cells.append(cell)
                    row.append([index[cell], ms])
                frames.setdefault(who, {}).setdefault(move, {})[facing] = row
    at, high = place(pictures)
    size = (WIDTH * DENSITY, high * DENSITY)
    assert max(size) <= LARGEST, size
    out = Image.new("RGBA", size)
    for key, im in pictures.items():
        out.paste(im, (at[key][0] * DENSITY, at[key][1] * DENSITY))
    out.save(os.path.join(CLIENT, SHEET), lossless=True, quality=60, method=3)
    flat = [n for key, left, top in cells for n in (*at[key], *key[1], left, top)]
    lines = [", ".join(map(str, flat[i:i + 24])) for i in range(0, len(flat), 24)]
    with open(os.path.join(CLIENT, TABLE), "w", encoding="utf-8", newline="\n") as fh:
        fh.write(HEADER + 'const SHEET := "res://%s"\n' % SHEET)
        fh.write("const CELLS: Array = [\n    " + ",\n    ".join(lines) + ",\n]\nconst FRAMES := {\n")
        for who, moves in frames.items():
            fh.write('    "%s": {\n' % who)
            for move, facings in moves.items():
                fh.write('        "%s": %s,\n' % (move, json.dumps(facings, separators=(", ", ": "))))
            fh.write("    },\n")
        fh.write("}\n")
    print(len(cells), "cells,", len(pictures), "pictures, sheet", size)


if __name__ == "__main__":
    pack()
