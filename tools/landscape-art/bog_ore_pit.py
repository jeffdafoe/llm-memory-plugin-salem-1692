"""Paints salem's bog ore pit (LLM-1261): the place in the bog where the
ironmaster digs the ore for the Bloomery. Every pixel is drawn here, no pack
art.

    python tools/landscape-art/bog_ore_pit.py
    python tools/landscape-art/bog_ore_pit.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/bog_ore_pit.py --check     # a fresh paint, margins, the catalog manifest

Writes client/assets/trees/bog_ore_pit.png: one row of two FW x FH frames
(pack px drawn at density 2, shown at render_scale 1), left to right the
stocked look and the dug look. The engine (berry_state.go) shows the stocked
look whenever the pit has ore to gather and the dug look while it is spent:
the states are tagged 'berries' and 'bare', the stock-tag pair the berry
bushes use (migration LLM-1261-bloomery-art). Rerunning writes the same file.
After a change, run Godot's import (tools/godot-wsl.sh) so it writes the
.import sidecar, and commit it.

Bog iron forms where iron-rich water seeps up through peat and meets the air:
it lies a spade's depth down in a rusty layer under the turf, in lumps from a
pea to a fist, and the standing water over it carries an oily orange film.
Diggers cut a pit through the turf, lift the ore out and leave the hole to
fill; in a generation the ore grows back.

The piece is a patch of wet, reedy ground: dark peat with moss on it, a few
puddles with the orange film on them, tussocks of sedge and a stand of reeds
round its back and sides. In its middle the pit, cut through the turf: its
far wall shows the layers, dark peat over grey clay over the rust-red ore,
brown water standing in the bottom.
- Stocked: the ore layer thick with lumps in the far wall, lumps in the
  shallow water at its foot, and a heap of dug lumps on the pit's lip with
  the spade left standing in it.
- Dug: the ore taken out of the wall to a rusty scar, the water higher and
  stained orange, the spoil on the lip only wet turf and clay, the spade
  gone.

It paints, shrinks and snaps the way plants.py does (and through its
helpers): at build.S times size, area-averaged down, every pixel snapped to
the piece's own colours, the lower edge darkened a little toward the
outline.
"""

import argparse
import json
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

import build as B
import fences as F
import plants as P

HERE_DIR = os.path.dirname(os.path.abspath(__file__))
OUT_DIR = B.OUT_DIR
NAME = "bog_ore_pit"
FRAME = (60, 40)          # pack px; drawn at density 2 (120x80)
DENSITY = 2
LOOKS = ("stocked", "dug")

# ---------------------------------------------------------------- colours

PEAT = ["1a140e", "241c14", "30261a", "3c3020", "4a3c28"]                   # wet peat
MOSS = ["26301a", "343f20", "445028", "566230", "6a743a"]                   # sphagnum and sedge turf
CLAY = ["2e3032", "40434a", "555a60", "6c7178"]                             # the blue-grey clay under the peat
ORE = ["2e140a", "4a200e", "6a3014", "8a421c", "a85a26", "c27838"]           # bog ore (bloomery.py's ORE)
WATER = ["120e0a", "1e1812", "2c241a", "3a3226", "4e4636"]                  # brown bog water
SHEEN = ["5a2e10", "8a4a18", "b06a26", "d09040"]                           # the iron film on the water
SKY = ["6a7a84", "98a8b0"]                                                  # the sky caught in the water
REED = ["2a3818", "3c5020", "52682a", "6c8236", "8c9c4a"]                   # reeds and sedge
STRAW = ["5a4a26", "7e6a38", "a08a4c", "bea866"]                            # dead blades
CATTAIL = ["2a160c", "4a2812", "6a3c1c"]
TOOL = ["24180e", "3e2c1c", "5e4630", "7e6446", "3a3632", "6a665e", "9a958a"]   # the spade: its handle, its iron
PALETTE = PEAT + MOSS + CLAY + ORE + WATER + SHEEN + SKY + REED + STRAW + CATTAIL + TOOL

# ---------------------------------------------------------------- shapes

# Frame pack px. The ground is seen from above at the village's slant: a
# circle on it is an ellipse half as tall as wide.
PATCH = (30.0, 25.0, 27.0, 11.5)      # the bog patch: centre x, y, half width, half height
PIT = (31.0, 24.5, 10.5, 4.6)         # the pit's rim
DEPTH = 6.4                           # the rim down to the water, in the far wall


def sc(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def width(w):
    return max(1, int(w * P.S))


def ellipse_pts(cx, cy, rx, ry, rnd=None, wob=0.0, n=28, start=0.0, end=2 * math.pi):
    pts = []
    for k in range(n + 1):
        a = start + (end - start) * k / n
        m = 1.0 + (rnd.uniform(-wob, wob) if rnd and 0 < k < n else 0.0)
        pts.append((cx + rx * m * math.cos(a), cy + ry * m * math.sin(a)))
    return pts


def blot(d, cx, cy, rx, ry, col, rnd, n=9, wob=0.25):
    d.polygon(sc(ellipse_pts(cx, cy, rx, ry, rnd, wob, n)[:-1]), fill=col)


def lump(d, x, y, r, tone, rnd, pal=ORE):
    """One rough lump of ore, a lit top edge and a dark foot."""
    pts = []
    sides = rnd.randint(5, 7)
    for j in range(sides):
        a = 2 * math.pi * j / sides + rnd.uniform(-0.3, 0.3)
        m = rnd.uniform(0.7, 1.05)
        pts.append((x + r * m * math.cos(a), y + r * 0.75 * m * math.sin(a)))
    d.polygon(sc(pts), fill=B.ramp(pal, tone))
    top = sorted(pts, key=lambda p: p[1])[:3]
    top.sort()
    d.line(sc(top), fill=B.ramp(pal, tone + 0.25), width=width(0.3))


def blade(d, x, y, ang, ln, bend, cols, tone, w=0.55):
    """A sedge or reed blade from (x, y), leaning ang from straight up,
    bending further over toward its tip, tapering."""
    pts = [(x, y)]
    for k in range(1, 6):
        t = k / 5
        a = ang + bend * t * t
        px, py = pts[-1]
        pts.append((px + math.sin(a) * ln / 5, py - math.cos(a) * ln / 5))
    for k in range(5):
        d.line(sc([pts[k], pts[k + 1]]), fill=B.ramp(cols, tone + 0.06 * k), width=width(w * (1 - 0.15 * k)))


def tussock(d, x, y, size, rnd, dead=0.25):
    """A tussock of sedge: a dark crown and blades fanning out of it, some
    gone to straw."""
    blot(d, x, y, size * 0.6, size * 0.28, B.ramp(PEAT, 0.45), rnd, 7)
    for _ in range(int(6 + size * 3)):
        ang = rnd.uniform(-1.0, 1.0)
        cols = STRAW if rnd.random() < dead else REED
        blade(d, x + rnd.uniform(-size * 0.4, size * 0.4), y + rnd.uniform(-0.3, 0.2), ang * 0.6, size * rnd.uniform(0.9, 1.6),
              ang * 0.8, cols, rnd.uniform(0.3, 0.7), 0.5)


def reeds(d, x, y, rnd, n=9, tall=9.0, heads=2):
    """A stand of reeds: tall blades nearly upright, a couple of cattail heads
    on their stalks."""
    for _ in range(n):
        ang = rnd.uniform(-0.25, 0.25)
        blade(d, x + rnd.uniform(-1.5, 1.5), y + rnd.uniform(-0.4, 0.4), ang, tall * rnd.uniform(0.6, 1.0), ang * 1.2 + rnd.uniform(-0.3, 0.3),
              STRAW if rnd.random() < 0.25 else REED, rnd.uniform(0.35, 0.75), 0.6)
    for _ in range(heads):
        sx, sy = x + rnd.uniform(-1.0, 1.0), y
        ln = tall * rnd.uniform(0.9, 1.1)
        tip = (sx + rnd.uniform(-0.6, 0.6), sy - ln)
        d.line(sc([(sx, sy), tip]), fill=B.ramp(REED, 0.3), width=width(0.4))
        d.line(sc([(tip[0], tip[1] + 0.6), (tip[0], tip[1] + 3.0)]), fill=B.ramp(CATTAIL, 0.45), width=width(1.3))
        d.line(sc([(tip[0] - 0.25, tip[1] + 0.8), (tip[0] - 0.25, tip[1] + 2.6)]), fill=B.ramp(CATTAIL, 0.9), width=width(0.4))


def puddle(d, cx, cy, rx, ry, rnd, sheen=True):
    """A shallow puddle on the peat: dark water, a lighter wet rim, the sky in
    it, and the iron's orange film in a streak across it."""
    blot(d, cx, cy, rx + 0.6, ry + 0.4, B.ramp(PEAT, 0.15), rnd, 9, 0.2)
    blot(d, cx, cy, rx, ry, B.ramp(WATER, 0.45), rnd, 9, 0.2)
    d.line(sc([(cx - rx * 0.5, cy - ry * 0.35), (cx + rx * 0.1, cy - ry * 0.5)]), fill=B.ramp(SKY, 0.4), width=width(0.4))
    if sheen:
        for _ in range(2):
            y = cy + rnd.uniform(-ry * 0.3, ry * 0.4)
            x0 = cx + rnd.uniform(-rx * 0.6, 0)
            d.line(sc([(x0, y), (x0 + rx * rnd.uniform(0.5, 0.9), y + rnd.uniform(-0.2, 0.2))]), fill=B.ramp(SHEEN, rnd.uniform(0.3, 0.8)), width=width(0.45))


# ---------------------------------------------------------------- the piece

def paint(look):
    """The bog patch and the pit, in one look. Each part draws from its own
    seed, so the two looks share the ground, the reeds and the pit, and
    differ only in the ore, the water and the spade."""
    P.use_frame(*FRAME, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    rnd = random.Random(1261)
    stocked = look == "stocked"
    cx, cy, rx, ry = PATCH
    # The patch: sedge turf, wet and dark, the bare peat showing round the
    # pit and in the hollows, the turf's own lighter mounds over it.
    d.polygon(sc(ellipse_pts(cx, cy, rx, ry, rnd, 0.12, 36)[:-1]), fill=B.ramp(MOSS, 0.3))
    d.polygon(sc(ellipse_pts(PIT[0] - 1.5, PIT[1] + 0.8, PIT[2] + 6.5, PIT[3] + 3.0, rnd, 0.18, 20)[:-1]), fill=B.ramp(PEAT, 0.5))
    for _ in range(16):
        a, r = rnd.uniform(0, 2 * math.pi), math.sqrt(rnd.random()) * 0.85
        blot(d, cx + rx * r * math.cos(a), cy + ry * r * math.sin(a), rnd.uniform(2.5, 5.0), rnd.uniform(1.2, 2.2),
             B.ramp(MOSS, rnd.uniform(0.4, 0.85)), rnd, 8)
    for _ in range(40):
        a, r = rnd.uniform(0, 2 * math.pi), math.sqrt(rnd.random()) * 0.9
        x, y = cx + rx * r * math.cos(a), cy + ry * r * math.sin(a)
        d.point((x * P.S, y * P.S), fill=B.ramp(MOSS, rnd.uniform(0.6, 1.0)))
    # Puddles away from the pit.
    for px, py, prx, pry in ((10.0, 27.5, 3.6, 1.4), (48.0, 29.0, 3.0, 1.2), (17.0, 18.5, 2.4, 0.9)):
        puddle(d, px, py, prx, pry, rnd)
    # The pit: its far wall's layers down from the rim, then the water over
    # the bottom of it, then the near lip; the wall and the water painted on
    # a layer of their own and clipped to the rim. The wall does the work:
    # stocked, a thick rust-red band full of lumps under the clay; dug, the
    # same wall scraped back to bare peat and clay, a faint stain where the
    # ore was.
    px, py, prx, pry = PIT
    rim = ellipse_pts(px, py, prx, pry, rnd, 0.06, 32)[:-1]
    pit_lay = Image.new("RGBA", lay.size, (0, 0, 0, 0))
    pd = ImageDraw.Draw(pit_lay)
    pd.polygon(sc(rim), fill=B.ramp(PEAT, 0.3))
    far = ellipse_pts(px, py, prx, pry, None, 0, 24, math.pi, 2 * math.pi)

    def wall(t0, t1, col):
        """A band of the far wall from t0 to t1 of the way down to the water."""
        top = [(x, y + DEPTH * t0) for x, y in far]
        bot = [(x, y + DEPTH * t1) for x, y in far[::-1]]
        pd.polygon(sc(top + bot), fill=col)
    wall(0.0, 0.22, B.ramp(PEAT, 0.4))
    if stocked:
        wall(0.22, 0.4, B.ramp(CLAY, 0.6))
        wall(0.4, 1.2, B.ramp(ORE, 0.55))
    else:
        wall(0.22, 0.62, B.ramp(CLAY, 0.7))
        wall(0.62, 1.2, B.ramp(PEAT, 0.55))
    # The cut marks of the spade down the wall.
    for k in range(9):
        x, y = far[3 + k * 2]
        pd.line(sc([(x, y + 0.2), (x + 0.2, y + DEPTH * 0.6)]), fill=B.ramp(PEAT, 0.2), width=width(0.3))
    if stocked:
        # The ore layer thick with lumps, standing out of the wall.
        for _ in range(34):
            k = rnd.randint(1, len(far) - 2)
            x, y = far[k]
            lump(pd, x + rnd.uniform(-0.4, 0.4), y + DEPTH * rnd.uniform(0.5, 0.95), rnd.uniform(0.7, 1.05), rnd.uniform(0.5, 0.95), rnd)
    else:
        # The ore dug out of it: a faint rust stain left in the scraped peat.
        for _ in range(8):
            k = rnd.randint(2, len(far) - 3)
            x, y = far[k]
            pd.ellipse(((x - 0.8) * P.S, (y + DEPTH * 0.72 - 0.3) * P.S, (x + 0.8) * P.S, (y + DEPTH * 0.72 + 0.4) * P.S), fill=B.ramp(ORE, 0.12))
    # The water in the bottom: low in a stocked pit, its foot strewn with
    # lumps; high in a spent one, brown with only the sky in it.
    rnd = random.Random(1265)
    top = py - pry + DEPTH * (1.0 if stocked else 0.78)
    bottom = py + pry + 0.5
    wy, wry, wrx = (top + bottom) / 2, (bottom - top) / 2, prx - 0.6
    pd.polygon(sc(ellipse_pts(px, wy, wrx, wry, None, 0, 32)[:-1]), fill=B.ramp(WATER, 0.5 if stocked else 0.42))
    pd.line(sc([(px - wrx * 0.55, top + 0.6), (px - wrx * 0.05, top + 0.45)]), fill=B.ramp(SKY, 0.5), width=width(0.45))
    if stocked:
        d_sheen = rnd.uniform(-0.3, 0.3)
        pd.line(sc([(px + 1.0, top + 1.2 + d_sheen), (px + 4.0, top + 1.3 + d_sheen)]), fill=B.ramp(SHEEN, 0.35), width=width(0.4))
        for _ in range(7):
            lump(pd, px + rnd.uniform(-wrx * 0.7, wrx * 0.7), top + rnd.uniform(0.4, 1.6), rnd.uniform(0.6, 0.9), rnd.uniform(0.35, 0.7), rnd)
    mask = Image.new("L", lay.size, 0)
    ImageDraw.Draw(mask).polygon(sc(rim), fill=255)
    pit_lay.putalpha(ImageChops.multiply(pit_lay.getchannel("A"), mask))
    lay.alpha_composite(pit_lay)
    # The near lip: the turf cut clean, a little overhang.
    near = ellipse_pts(px, py, prx, pry, None, 0, 24, 0, math.pi)
    d.line(sc(near), fill=B.ramp(MOSS, 0.55), width=width(0.7))
    d.line(sc([(x, y - 0.5) for x, y in near]), fill=B.ramp(PEAT, 0.15), width=width(0.5))
    d.line(sc(far), fill=B.ramp(MOSS, 0.7), width=width(0.5))
    # Reeds and tussocks round the back and the sides, behind the pit and
    # the heap: painted back to front.
    rnd = random.Random(1262)
    stands = [(6.0, 21.0, "reeds"), (14.0, 16.0, "tuft"), (24.0, 14.6, "tuft"), (38.0, 15.0, "reeds"), (49.0, 18.5, "tuft"),
              (54.0, 24.0, "reeds")]
    for x, y, kind in sorted(stands, key=lambda s: s[1]):
        if kind == "reeds":
            reeds(d, x, y, rnd, n=9, tall=rnd.uniform(10.0, 13.0), heads=rnd.randint(1, 2))
        else:
            tussock(d, x, y, rnd.uniform(2.0, 3.0), rnd)
    # The spoil heap on the west lip.
    rnd = random.Random(1263)
    hx, hy = px - prx - 3.0, py + 1.6
    blot(d, hx, hy, 5.0, 2.3, B.ramp(PEAT, 0.25), rnd, 9, 0.2)
    blot(d, hx + 0.4, hy - 0.9, 3.8, 1.8, B.ramp(CLAY, 0.35), rnd, 8, 0.25)
    if stocked:
        spots = sorted(((hx + rnd.uniform(-4.0, 4.0), hy + rnd.uniform(-1.6, 1.0)) for _ in range(40)), key=lambda p: p[1] - 2.6 * (1 - abs(p[0] - hx) / 4.0))
        for x, y in spots:
            lump(d, x, y - 3.2 * (1 - abs(x - hx) / 4.0), rnd.uniform(1.0, 1.5), rnd.uniform(0.5, 0.95), rnd)
        # The spade left standing in the heap.
        sx, sy = hx + 1.6, hy - 1.0
        d.line(sc([(sx, sy), (sx + 1.6, sy - 9.0)]), fill=B.ramp(TOOL[:4], 0.6), width=width(0.6))
        d.line(sc([(sx + 0.9, sy - 9.0), (sx + 2.4, sy - 9.1)]), fill=B.ramp(TOOL[:4], 0.7), width=width(0.6))
        d.polygon(sc([(sx - 0.9, sy + 0.4), (sx + 0.9, sy + 0.2), (sx + 0.8, sy - 2.2), (sx - 0.8, sy - 2.0)]), fill=B.ramp(TOOL[4:], 0.45))
        d.line(sc([(sx - 0.8, sy - 2.0), (sx + 0.8, sy - 2.2)]), fill=B.ramp(TOOL[4:], 0.9), width=width(0.3))
    else:
        # Only turf and clay thrown up: dark clods and grey ones.
        for k in range(9):
            blot(d, hx + rnd.uniform(-3.2, 3.2), hy + rnd.uniform(-1.6, 0.6) - 0.8, rnd.uniform(0.8, 1.4), rnd.uniform(0.5, 0.8),
                 B.ramp(CLAY, rnd.uniform(0.5, 0.85)) if k % 2 else B.ramp(PEAT, rnd.uniform(0.35, 0.65)), rnd, 6)
    # Tussocks along the front edge, low, clear of the pit.
    rnd = random.Random(1264)
    for x, y in ((6.0, 31.5), (21.0, 34.0), (41.0, 34.2), (55.0, 30.0)):
        tussock(d, x, y, rnd.uniform(1.4, 2.0), rnd, 0.35)
    return lay


def build_sheet():
    P.use_frame(*FRAME, density=DENSITY)
    fw, fh = P.FW, P.FH
    sheet = Image.new("RGBA", (fw * len(LOOKS), fh), (0, 0, 0, 0))
    for i, look in enumerate(LOOKS):
        lay = paint(look)
        P.use_frame(*FRAME, density=DENSITY)
        sheet.paste(P.shrink(lay, PALETTE, 0.25), (i * fw, 0))
    return sheet


# The catalog's anchor, as a share of the frame: the pit's middle, where a
# digger stands over it.
ANCHOR = (PIT[0] / FRAME[0], PIT[1] / FRAME[1])
CATALOG = os.path.join(HERE_DIR, NAME + ".json")
ASSET_ID = "e36933ce-6874-42bf-8a8e-79be9432878a"


def catalog():
    """What the art dictates for its catalog rows (migration
    LLM-1261-bloomery-art): the sheet, each state's frame on it and its tag,
    the anchor, the render scale. Written beside this script as
    NAME.json; the engine's integration test holds the migrated rows to it."""
    fw, fh = FRAME[0] * DENSITY, FRAME[1] * DENSITY
    out = {
        "asset_id": ASSET_ID,
        "name": 'Bog Ore Pit',
        "sheet_file": 'client/assets/trees/bog_ore_pit.png',
        "sheet": 'res://assets/trees/bog_ore_pit.png',
        "render_scale": 1,
        "frame": [fw, fh],
        "anchor_px": list((round(ANCHOR[0] * fw), round(ANCHOR[1] * fh))),
        "states": [{"state": s, "src_x": i * fw, "src_y": 0, "src_w": fw, "src_h": fh, "tag": t}
                   for i, (s, t) in enumerate(zip(LOOKS, ("berries", "bare")))],
    }
    return out


def catalog_text():
    return json.dumps(catalog(), indent=4) + "\n"


def check(out_dir):
    """The sheet is exactly what this script paints now, each frame clear of
    its edges; the catalog manifest (bog_ore_pit.json) is what the art
    dictates."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, NAME + ".png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("bog_ore_pit: the saved sheet differs from a fresh paint (rerun bog_ore_pit.py)")
        return False
    fw, fh = FRAME[0] * DENSITY, FRAME[1] * DENSITY
    for i, look in enumerate(LOOKS):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("bog_ore_pit %s: art on the frame edge" % look)
            ok = False
    if not os.path.exists(CATALOG) or open(CATALOG, encoding="utf-8").read() != catalog_text():
        print("bog_ore_pit: %s is not what the art dictates (rerun the painter)" % os.path.basename(CATALOG))
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's bog ore pit.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    if args.out == OUT_DIR:
        with open(CATALOG, "w", encoding="utf-8", newline="\n") as f:
            f.write(catalog_text())
    build_sheet().save(os.path.join(args.out, NAME + ".png"))
    print("painted bog_ore_pit")


if __name__ == "__main__":
    main()
