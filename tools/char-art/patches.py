"""Pack what wear does to cloth (LLM-1067): the patches and torn hems of
target/trades.py, as a sheet the client lays over a garment as it draws it
(client/scripts/farmer_palette_swap.gdshader, FarmerDoll PATCH_*).

    python tools/char-art/patches.py client/assets/characters

patches.png has a column for each garment of GARMENTS and, down it, a cell for
each facing (south, north, east), for dark cloth then pale (a scrap shows against
what it is sewn to), worn then threadbare. A cell covers the part of the rig's
idle cell from ORIGIN. CUT marks where the cloth is gone, down to the ground.
"""
import json
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path[:0] = [HERE, os.path.join(HERE, "target")]
import handpack as HP  # noqa: E402
import trades as T  # noqa: E402

GARMENTS = ("shirt", "waistcoat", "bodice", "breeches", "skirt", "cloak", "cape", "stockings")
FACINGS = ("south", "north", "east")
W, H, ORIGIN = 64, 80, (32, 20)
GRID = (48 - ORIGIN[0], 26 - ORIGIN[1])         # the figure's grid in a cell of this sheet
CUT, EDGE = (255, 0, 255, 255), (40, 30, 24, 255)


def scraps(name, facing, pale, level):
    """The patches alone, on cloth that covers the whole cell."""
    blank = (1, 2, 3, 255)
    im = Image.new("RGBA", (W, H), blank)
    px = im.load()
    for k, (sx, sy, w, h) in enumerate(T.PATCH[facing].get(name, [])[:level]):
        T.patch(px, set(), GRID[0] + sx, GRID[1] + sy, w, h, 200 if pale else 60, sx * 7 + sy * 3 + k)
    return [(x, y, px[x, y]) for y in range(H) for x in range(W) if px[x, y] != blank]


def torn(layer):
    """Where a threadbare hem is gone from a garment's idle cell, and its new edge."""
    low = {}
    px = layer.load()
    for y in range(H):
        for x in range(W):
            if px[x, y][3]:
                low[x] = y
    return low


def pack(outdir):
    rig = json.load(open(os.path.join(outdir, "rig.json")))
    out = Image.new("RGBA", (W * len(GARMENTS), H * 12))
    put = out.load()
    for i, name in enumerate(GARMENTS):
        sheet = rig["layers"][name]["curved" if name in ("skirt", "bodice") else "sheet"]
        for j, facing in enumerate(FACINGS):
            n = rig["animations"][facing + "_idle"]["frames"][0]["cell"]
            x0, y0 = ORIGIN
            low = torn(HP.cell_image(outdir, rig, sheet, n).crop((x0, y0, x0 + W, y0 + H)))
            for pale in (0, 1):
                for level in (1, 2):
                    ox, oy = i * W, (j * 4 + pale * 2 + level - 1) * H
                    for x, y, c in scraps(name, facing, pale, level):
                        put[ox + x, oy + y] = c
                    if level < 2 or name not in T.TORN or not low:
                        continue
                    hem = max(low.values())
                    for x, y1 in low.items():
                        deep = round(T.TORN[name] * (0, .3, .7, 1, .6, .2, 0, .4, .9, .5, .1)[(x + ORIGIN[0]) % 11])
                        if y1 < hem - 4 or not deep:
                            continue
                        put[ox + x, oy + y1 - deep] = EDGE
                        for y in range(y1 - deep + 1, min(H, y1 + 6)):
                            put[ox + x, oy + y] = CUT
    out.save(os.path.join(outdir, "patches.png"), optimize=True)
    print("patches", out.size)


if __name__ == "__main__":
    pack(sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "..", "..", "client", "assets", "characters"))
