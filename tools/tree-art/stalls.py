"""Paints salem's market stalls (LLM-968, LLM-1118): Market Stall (Wood),
(Tiled) and (Fancy). Every pixel is drawn here, no pack art.

    python tools/tree-art/stalls.py
    python tools/tree-art/stalls.py --out DIR   # elsewhere (prototypes)
    python tools/tree-art/stalls.py --check     # keeper window, margins, sizes, a fresh paint

Writes client/assets/trees/stall-wood.png, stall-tiled.png and
stall-fancy.png: three 128x240 frames (64x120 pack px drawn at density 2,
shown at render_scale 1): the open booth's front, the closed booth, the open
booth's inside.

A market booth seen corner-on like the buildings: a counter on its two front
sides, four posts, a gable roof with its ridge along the long front-left
counter; inside, a floor of trodden earth, an end wall on the left and a
back wall with a door behind the keeper, both shelved and stocked.

THE TWO LAYERS. The client draws a see-through structure's keeper
(visible_when_inside) on the stand tile, and villagers and objects share one
y-sorted layer (z_index 10). The open booth is two pictures with the keeper
between them (world.gd sync_back_layer): the front (state open: counters,
their goods, the front posts, the roof, bundles hung under the front eave)
at the stall's anchor, drawn over the keeper; the inside (state open-back,
tagged back_layer) sorting half a tile in front of the stand tile, drawn
under the keeper. So the front must leave the keeper's head and body clear
(KEEPER_WINDOW, checked) and the inside may fill everything behind them.
Closed (no keeper: the stall shows closed when nobody is in it) is one
picture: shutters from the counters to the eaves on both fronts, nothing
inside to see.

The art fits the tiles set by migration LLM-968h, kept by LLM-1118: the
object snapped to its anchor tile's centre, the counter row (anchor 0.5 /
200/240, a tile below the keeper's feet); the stand tile (0, -1), the
keeper's feet at pack (32, 84); the footprint 3 wide and 3 deep (left 1,
right 1, top 2); the door at the back centre (0, -2): the back wall's door
stands in the keeper's column, the door row's centre on the wall's foot, so
a keeper coming in walks through it; the customers front-left of the long
counter (loiter (-2, 0)), clear of the art. The eaves clear every head and
hat brim; only the crown of the tallest hat (the felt hat, 35 pack px above
the feet) tucks a few pixels under the eave at its right side. Eave and
pitch are kept low so the booth is no taller than it needs to be (Jeff and
Wendy, 2026-12-02: the stalls looked too tall).

Period New England (1692): Wood is weathered grey-brown oak under a roof of
riven boards, Tiled brown oak under cedar shingles (a Salem roof's
"tiles"), Fancy dressed pine under newer shingles with its counter fronts in
Spanish brown (red ochre) and its gable lime-washed. The booth serves any
trade (the five stalls are a smithy, an apothecary, a store and two farms),
so its stock is a market's: crocks, jugs, baskets, sacks, a cheese, loaves,
apples, herbs and onions hung to dry, a barrel outside.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageDraw

import build as B
import plants as P
import fences as F

OUT_DIR = B.OUT_DIR

FW, FH = 64, 120
# The object's position: the anchor tile's centre, a tile (16 pack px) below
# the keeper's feet at (32, 84), which stand on the stand tile (0, -1).
ANCHOR = (0.5, 100.0 / 120.0)
KEEPER_FEET = (32, 84)

# The booth on the ground: near, left, right and far corners (pack px).
A = (-1.0, -0.86)   # along the front-left face, from near to left
BV = (1.0, -0.46)   # along the front-right face, from near to right
N = (39.0, 95.0)
UW, VD = 27.0, 16.0
H = 44.0            # eave height: the front eave clears every head and hat brim
PEAK = 7.0          # roof rise above the eaves: a low-pitched roof
OVER = 2.6          # eave overhang
COUNTER = 11.0
# The back wall's door, u along the wall: the keeper's column (pack x 32).
DOOR = (0.6, 7.4)
DOOR_H = 34.0


def gp(u, v, h=0.0):
    """Ground point at u along the front-left face from the LEFT corner (0)
    to the near one (UW), v along the front-right face from the front (0)
    back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def sc(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


def width(w):
    return max(1, int(w * P.S))


# Period New England (1692): unpainted oak and pine, riven boards or cedar
# shingles on the roofs; the finer stall's counter front in "Spanish brown"
# (red ochre) and its gable lime-washed.
WOODS = {
    "wood": ["2a2620", "3e3830", "565046", "706858", "8a8270", "a49a86"],     # weathered grey-brown oak
    "tiled": ["2a1e14", "3e2c1c", "584026", "725432", "8c6a40", "a68452"],    # brown oak
    "fancy": ["2e2216", "48341f", "644a2c", "82623a", "9e7c4c", "b89662"],    # dressed pine
}
ROOFS = {
    "wood": ["262420", "3a3630", "504b44", "68625a", "827b72", "9c958a"],     # riven boards, silvered
    "tiled": ["2e2014", "46301c", "604428", "7c5a36", "967246", "ae8c5c"],    # cedar shingles
    "fancy": ["2c1e14", "44301e", "5e4428", "7a5a34", "947044", "ac8856"],    # cedar shingles, newer
}
SPANISH = ["3a1610", "5a2216", "7a3020", "94402a", "aa5236"]
LIME = ["8e887c", "b0aa9c", "ccc6b8", "e6e0d2"]
CREAM = ["8a7c60", "b4a684", "d8cca8", "eee4c4"]
GOODS = ["3a2a18", "6a4a22", "9a7030", "c49a48", "7a2a1a", "a84a2a", "4a6a28", "6a8a34"]
HERB = ["1e3214", "2e4a1c", "4a6a28", "6a8a34", "8aa848"]
ONION = ["5a3a14", "8a6020", "b48a34", "d8b45a"]
BREAD = ["4a2c18", "7a4e28", "a8743c", "c89a5c"]
LINEN = ["9c9278", "c8b880", "e6d8a4"]
# Westerwald stoneware, grey with cobalt blue: the jugs. Bluer than any of
# the woods, so a board in shade never snaps to it.
STONEWARE = ["2e3850", "4a587a", "6c7c9c", "9ca8c0"]
# The booth's floor of trodden earth, warmer than the grey oak.
EARTH = ["3c2a1a", "5a3e26", "76563a", "92704e"]
# Hoops, hinges, a latch: near black.
IRON = ["141210", "24201c", "34302a"]


def palette(kind, layer="front"):
    """The colours a frame snaps to. Only the inside has the earth floor:
    left in the others' palette, a board in shade snaps to it."""
    pal = WOODS[kind] + ROOFS[kind] + SPANISH + LIME + CREAM + GOODS + HERB + ONION + BREAD + LINEN + STONEWARE + IRON + F.WOOD
    return pal + EARTH if layer == "inside" else pal


# ---------------------------------------------------------------- the booth

def post(d, u, v, wood, tone, h=None):
    x0, y0 = gp(u, v)
    x1, y1 = gp(u, v, H if h is None else h)
    w = 1.4
    d.rectangle(((x0 - w) * P.S, y1 * P.S, (x0 + w) * P.S, y0 * P.S), fill=B.ramp(wood, tone))
    d.rectangle(((x0 - w) * P.S, y1 * P.S, (x0 - w * 0.3) * P.S, y0 * P.S), fill=B.ramp(wood, tone + 0.18))


def boards(d, a, b, h0, h1, wood, tone, n, rnd, horizontal=False):
    """Boards on a face from ground points a to b, heights h0..h1."""
    def at(t, h):
        return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t - h)
    d.polygon(sc([at(0, h0), at(1, h0), at(1, h1), at(0, h1)]), fill=B.ramp(wood, tone - 0.25))
    if horizontal:
        for k in range(n):
            ha, hb = h0 + (h1 - h0) * k / n + 0.15, h0 + (h1 - h0) * (k + 1) / n - 0.15
            t = tone + rnd.uniform(-0.06, 0.06)
            d.polygon(sc([at(0, ha), at(1, ha), at(1, hb), at(0, hb)]), fill=B.ramp(wood, t))
            d.line(sc([at(0, hb), at(1, hb)]), fill=B.ramp(wood, t + 0.15), width=width(0.3))
    else:
        for k in range(n):
            ta, tb = (k + 0.08) / n, (k + 0.92) / n
            t = tone + rnd.uniform(-0.06, 0.06)
            d.polygon(sc([at(ta, h0), at(tb, h0), at(tb, h1), at(ta, h1)]), fill=B.ramp(wood, t))


def counter_top(d, face, wood):
    """The counter's top board along one front face, a little proud of it."""
    if face == "left":
        a, b = gp(0, 0, COUNTER), gp(UW, 0, COUNTER)
        out = (BV[0] * -1.6, BV[1] * -1.6)
        inn = (BV[0] * 2.6, BV[1] * 2.6)
    else:
        a, b = gp(UW, 0, COUNTER), gp(UW, VD, COUNTER)
        out = (-A[0] * 1.6, -A[1] * 1.6)
        inn = (A[0] * 2.6, A[1] * 2.6)
    pts = [(a[0] + out[0], a[1] + out[1]), (b[0] + out[0], b[1] + out[1]),
           (b[0] + inn[0], b[1] + inn[1]), (a[0] + inn[0], a[1] + inn[1])]
    d.polygon(sc(pts), fill=B.ramp(wood, 0.72))
    d.line(sc([pts[0], pts[1]]), fill=B.ramp(wood, 0.45), width=width(0.6))


def wear(d, rnd, face_wood):
    """Knots, a split board and grime splashed up the foot of both counter
    fronts."""
    for a, b in ((gp(0, 0), gp(UW, 0)), (gp(UW, 0), gp(UW, VD))):
        for _k in range(7):
            p = lerp(a, b, rnd.uniform(0.05, 0.95))
            d.point(sc([(p[0], p[1] - rnd.uniform(2, 9))]), fill=B.ramp(face_wood, 0.12))
        d.polygon(sc([a, b, (b[0], b[1] - 1.8), (a[0], a[1] - 1.8)]), fill=B.ramp(face_wood, 0.22))
    p = lerp(gp(0, 0), gp(UW, 0), 0.3)
    d.line(sc([(p[0], p[1] - 2), (p[0] + 0.4, p[1] - 8)]), fill=B.ramp(face_wood, 0.08), width=width(0.3))


def roof(d, kind, rnd):
    """A gable roof, its ridge along the front-left face: the back slope
    first (mostly hidden), the gable on the front-right face (boards, or
    lime-washed with its timbers showing on the fancy stall), then the front
    slope: riven boards running down it, battened (wood), or rows of cedar
    shingles (tiled, fancy); a ridge board and a bargeboard up the gable."""
    pal = ROOFS[kind]
    wood = WOODS[kind]
    eF0, eF1 = gp(-OVER, -OVER, H), gp(UW + OVER, -OVER, H)          # front eave, far .. near
    r0, r1 = gp(-OVER, VD / 2, H + PEAK), gp(UW + OVER, VD / 2, H + PEAK)
    eB0, eB1 = gp(-OVER, VD + OVER, H), gp(UW + OVER, VD + OVER, H)
    d.polygon(sc([r0, r1, eB1, eB0]), fill=B.ramp(pal, 0.22))
    # The gable.
    g = [gp(UW, 0, H), gp(UW, VD / 2, H + PEAK), gp(UW, VD, H)]
    if kind == "fancy":
        # Limewash in the eave's shade, framed by its timbers so it reads
        # as the gable's plaster, not a hole.
        d.polygon(sc(g), fill=B.ramp(LIME, 0.3))
        mid = gp(UW, VD / 2, H)
        d.line(sc([mid, g[1]]), fill=B.ramp(wood, 0.3), width=width(0.7))
        d.line(sc([g[0], g[2]]), fill=B.ramp(wood, 0.3), width=width(0.8))
        d.line(sc([g[0], g[1], g[2]]), fill=B.ramp(wood, 0.25), width=width(0.6))
    else:
        d.polygon(sc(g), fill=B.ramp(wood, 0.42))
        for k in range(1, 6):
            t = k / 6
            a = (g[0][0] + (g[2][0] - g[0][0]) * t, g[0][1] + (g[2][1] - g[0][1]) * t)
            d.line(sc([a, (a[0], a[1] - (PEAK * (1 - abs(2 * t - 1))))]), fill=B.ramp(wood, 0.18), width=width(0.3))
    # The back slope's overhang past the gable, its underside in shade: the
    # back eave runs out at eave height while the gable's edge drops to the
    # back post, and from this angle the back slope itself is almost edge-on,
    # so without this the ground shows in the wedge between the gable and the
    # bargeboard.
    d.polygon(sc([gp(UW, VD / 2, H + PEAK), gp(UW + OVER, VD / 2, H + PEAK), gp(UW + OVER, VD + OVER, H),
                  gp(UW, VD, H)]), fill=B.ramp(pal, 0.12))

    def at(s_, t):
        """A point on the front slope: s_ 0..1 from the far end to the near
        end, t 0..1 from the eave up to the ridge."""
        e = (eF0[0] + (eF1[0] - eF0[0]) * s_, eF0[1] + (eF1[1] - eF0[1]) * s_)
        r = (r0[0] + (r1[0] - r0[0]) * s_, r0[1] + (r1[1] - r0[1]) * s_)
        return (e[0] + (r[0] - e[0]) * t, e[1] + (r[1] - e[1]) * t)

    d.polygon(sc([at(0, 0), at(1, 0), at(1, 1), at(0, 1)]), fill=B.ramp(pal, 0.2))
    if kind == "wood":
        n = 9
        for k in range(n):
            s0, s1 = (k + 0.06) / n, (k + 0.94) / n
            tone = 0.6 + rnd.uniform(-0.08, 0.08)
            d.polygon(sc([at(s0, 0), at(s1, 0), at(s1, 1), at(s0, 1)]), fill=B.ramp(pal, tone))
            d.line(sc([at(s0, 0), at(s0, 1)]), fill=B.ramp(pal, tone + 0.14), width=width(0.3))
        for t in (0.3, 0.75):
            d.line(sc([at(0, t), at(1, t)]), fill=B.ramp(pal, 0.4), width=width(0.6))
    else:
        rows = 7
        for r in range(rows):
            t0, t1 = r / rows, (r + 1) / rows
            n = 11
            for k in range(n + 1):
                s0 = (k - 0.5 * (r % 2)) / n
                s1 = s0 + 1.0 / n - 0.012
                s0, s1 = max(0.0, s0), min(1.0, s1)
                if s1 - s0 < 0.01:
                    continue
                tone = 0.6 + 0.05 * (rows - r) / rows + rnd.uniform(-0.1, 0.1)
                d.polygon(sc([at(s0, t0), at(s1, t0), at(s1, t1 + 0.03), at(s0, t1 + 0.03)]), fill=B.ramp(pal, tone))
            # Each row's butt edge shades the row under it.
            d.line(sc([at(0, t0 + 0.02), at(1, t0 + 0.02)]), fill=B.ramp(pal, 0.15), width=width(0.4))
    # The ridge board, the eave's shadow line, the bargeboard up the gable.
    d.line(sc([r0, r1]), fill=B.ramp(wood, 0.55), width=width(0.9))
    d.line(sc([eF0, eF1]), fill=B.ramp(pal, 0.1), width=width(0.8))
    d.line(sc([eF1, r1, eB1]), fill=B.ramp(wood, 0.45), width=width(0.8))


# ---------------------------------------------------------------- the stock

def jar(d, x, y, cols, t, w=1.3, h=3.2):
    """A crock or jug standing at (x, y): body, lit left side, a lip."""
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x + w) * P.S, y * P.S), fill=B.ramp(cols, t))
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x - w + 0.7) * P.S, y * P.S), fill=B.ramp(cols, min(1.0, t + 0.3)))
    d.rectangle(((x - w * 0.6) * P.S, (y - h - 0.8) * P.S, (x + w * 0.6) * P.S, (y - h) * P.S), fill=B.ramp(cols, t - 0.2))


def cheese(d, x, y):
    d.ellipse(((x - 2.0) * P.S, (y - 2.4) * P.S, (x + 2.0) * P.S, y * P.S), fill=B.ramp(LINEN, 0.3))
    d.ellipse(((x - 2.0) * P.S, (y - 2.8) * P.S, (x + 2.0) * P.S, (y - 1.4) * P.S), fill=B.ramp(LINEN, 0.75))


def loaf(d, x, y, t=0.55):
    d.ellipse(((x - 2.0) * P.S, (y - 1.9) * P.S, (x + 2.0) * P.S, y * P.S), fill=B.ramp(BREAD, t))
    d.line(sc([(x - 1.0, y - 1.4), (x + 1.0, y - 1.4)]), fill=B.ramp(BREAD, 0.92), width=width(0.3))


def sack(d, x, y, t=0.45):
    d.polygon(sc([(x - 2.6, y), (x + 2.6, y), (x + 2.0, y - 5.0), (x, y - 6.0), (x - 2.0, y - 5.0)]), fill=B.ramp(CREAM, t))
    d.polygon(sc([(x - 2.6, y), (x - 1.2, y), (x - 0.8, y - 5.2), (x - 2.0, y - 5.0)]), fill=B.ramp(CREAM, t + 0.25))
    d.line(sc([(x - 1.2, y - 5.0), (x + 1.2, y - 5.0)]), fill=B.ramp(GOODS[0:4], 0.3), width=width(0.4))


def basket(d, x, y, fruit=GOODS[4:6], n=8):
    """A basket heaped with apples (or eggs, given LINEN)."""
    d.ellipse(((x - 3.2) * P.S, (y - 2.6) * P.S, (x + 3.2) * P.S, (y + 0.5) * P.S), fill=B.ramp(ONION, 0.35))
    for k in range(n):
        ax, ay = x - 2.4 + (k % 4) * 1.6, y - 2.2 - (k // 4) * 1.3
        d.ellipse(((ax - 0.9) * P.S, (ay - 0.9) * P.S, (ax + 0.9) * P.S, (ay + 0.9) * P.S),
                  fill=B.ramp(fruit, 0.45 + 0.4 * (k % 2)))


def barrel(d, x, y, wood):
    """A standing barrel, its foot at (x, y)."""
    w, h = 3.0, 7.0
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x + w) * P.S, y * P.S), fill=B.ramp(wood, 0.5))
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x - w + 1.2) * P.S, y * P.S), fill=B.ramp(wood, 0.72))
    for hy in (y - 1.4, y - h + 1.6):
        d.line(sc([(x - w, hy), (x + w, hy)]), fill=B.ramp(IRON, 0.4), width=width(0.6))
    d.ellipse(((x - w) * P.S, (y - h - 1.2) * P.S, (x + w) * P.S, (y - h + 1.0) * P.S), fill=B.ramp(wood, 0.35))
    d.ellipse(((x - w + 0.7) * P.S, (y - h - 0.7) * P.S, (x + w - 0.7) * P.S, (y - h + 0.5) * P.S), fill=B.ramp(wood, 0.6))


def hang(d, x, y, kind, rnd, length=6.5):
    """Something hung from a beam at (x, y): a bundle of herbs drying, or a
    braid of onions."""
    if kind == "herb":
        d.line(sc([(x, y), (x, y + 1.6)]), fill=B.ramp(ONION, 0.2), width=width(0.3))
        y0 = y + 1.4
        d.polygon(sc([(x - 0.7, y0), (x + 0.7, y0), (x + 2.0, y0 + length), (x - 2.0, y0 + length)]), fill=B.ramp(HERB, 0.45))
        for k in range(5):
            sx = x - 1.6 + k * 0.8
            d.line(sc([(x, y0 + 0.5), (sx, y0 + length + rnd.uniform(-0.3, 0.6))]),
                   fill=B.ramp(HERB, 0.6 + 0.12 * (k % 2)), width=width(0.35))
        d.line(sc([(x - 0.8, y0 + 0.6), (x + 0.8, y0 + 0.6)]), fill=B.ramp(ONION, 0.4), width=width(0.5))
    else:
        d.line(sc([(x, y), (x, y + length + 1)]), fill=B.ramp(ONION, 0.35), width=width(0.4))
        for k in range(int(length / 1.4)):
            cy = y + 2 + k * 1.4
            cx = x + (0.7 if k % 2 else -0.7)
            d.ellipse(((cx - 1.1) * P.S, (cy - 1.0) * P.S, (cx + 1.1) * P.S, (cy + 1.0) * P.S),
                      fill=B.ramp(ONION, 0.55 + 0.1 * (k % 2)))
            d.point(sc([(cx - 0.4, cy - 0.4)]), fill=B.ramp(ONION, 0.95))


def shelf(d, a, b, h, wood, inward, rnd, stock=True):
    """A shelf on a wall from ground points a..b at height h, standing out
    from the wall toward `inward` (a pack vector), then the stock on it."""
    ox, oy = inward[0] * 2.2, inward[1] * 2.2
    p = [(a[0], a[1] - h), (b[0], b[1] - h), (b[0] + ox, b[1] - h + oy), (a[0] + ox, a[1] - h + oy)]
    d.polygon(sc(p), fill=B.ramp(wood, 0.8))
    d.line(sc([(a[0] + ox, a[1] - h + oy + 0.4), (b[0] + ox, b[1] - h + oy + 0.4)]), fill=B.ramp(wood, 0.15), width=width(0.6))
    if not stock:
        return
    n = max(2, int(math.hypot(b[0] - a[0], b[1] - a[1]) / 3.6))
    for k in range(n):
        x, y = lerp(a, b, (k + 0.5) / n)
        x, y = x + inward[0] * 1.1, y + inward[1] * 1.1 - h
        pick = rnd.choice(["crock", "jug", "cheese", "loaf", "crock", "bottle"])
        if pick == "crock":
            jar(d, x, y, GOODS[4:6] + GOODS[2:4], 0.62 + rnd.uniform(-0.08, 0.1))
        elif pick == "jug":
            jar(d, x, y, STONEWARE, 0.72, w=1.1, h=3.8)
        elif pick == "bottle":
            jar(d, x, y, HERB, 0.5, w=0.8, h=3.4)
        elif pick == "cheese":
            cheese(d, x, y)
        else:
            loaf(d, x, y, 0.7)


# ---------------------------------------------------------------- the inside

def inside(kind, rnd, d, sd):
    """The open booth's inside, drawn under the keeper: the earth floor, the
    end wall (u 0) with a shelf of stock and herbs hung over it, the back
    wall (v VD) with its door in the keeper's column and two shelves either
    side of it, the far post, a barrel and sacks standing at the back."""
    wood = WOODS[kind]
    g = [gp(0, 0), gp(UW, 0), gp(UW, VD), gp(0, VD)]
    sd.polygon(sc([(x + 4.0, y + 1.6) for x, y in g]), fill=255)
    d.polygon(sc(g), fill=B.ramp(EARTH, 0.55))
    for k in range(1, 7):
        t = k / 7
        d.line(sc([lerp(g[0], g[3], t), lerp(g[1], g[2], t)]), fill=B.ramp(EARTH, 0.35), width=width(0.3))
    # The back wall: upright boards in the roof's shade.
    a, b = gp(0, VD), gp(UW, VD)
    boards(d, a, b, 0, H, wood, 0.26, 11, rnd)
    inward_back = (-BV[0] / 1.1, -BV[1] / 1.1)
    for h in (17.0, 28.0):
        shelf(d, gp(DOOR[1] + 1.4, VD), gp(UW - 0.6, VD), h, wood, inward_back, rnd)
    # The door: planks in its frame, two strap hinges, a latch.
    da, db = gp(DOOR[0], VD), gp(DOOR[1], VD)
    boards(d, da, db, 0, DOOR_H, wood, 0.36, 3, rnd)
    for h in (6.0, DOOR_H - 6.0):
        d.line(sc([(da[0] + 0.2, da[1] - h), lerp((da[0], da[1] - h), (db[0], db[1] - h), 0.6)]),
               fill=B.ramp(IRON, 0.35), width=width(0.6))
    lx, ly = lerp(da, db, 0.85)
    d.rectangle(((lx - 0.4) * P.S, (ly - DOOR_H * 0.5 - 0.4) * P.S, (lx + 0.4) * P.S, (ly - DOOR_H * 0.5 + 0.4) * P.S),
                fill=B.ramp(IRON, 0.7))
    for u in DOOR:
        post(d, u, VD, wood, 0.3, DOOR_H + 1.0)
    lintel_a, lintel_b = gp(DOOR[0] - 0.6, VD, DOOR_H + 1.6), gp(DOOR[1] + 0.6, VD, DOOR_H + 1.6)
    d.line(sc([lintel_a, lintel_b]), fill=B.ramp(wood, 0.4), width=width(1.2))
    # The end wall: horizontal boards, a shelf, herbs drying over it.
    a, b = gp(0, 0), gp(0, VD)
    boards(d, a, b, 0, H, wood, 0.32, 8, rnd, horizontal=True)
    inward_end = (-A[0] / 1.32, -A[1] / 1.32)
    shelf(d, gp(0, 1.0), gp(0, VD - 1.0), 22.0, wood, inward_end, rnd)
    for k, v in enumerate((2.5, 6.0, 9.5, 13.0)):
        x, y = gp(0.8, v, H - 2.0)
        hang(d, x, y, "herb" if k % 2 == 0 else "onion", rnd, length=6.0)
    post(d, 0, VD, wood, 0.35)
    # Stock standing at the back, right of the door.
    for u, what in ((12.0, "sack"), (14.8, "sack"), (22.5, "barrel")):
        x, y = gp(u, VD - 2.6)
        if what == "barrel":
            barrel(d, x, y, wood)
        else:
            sack(d, x, y, 0.38)


# ---------------------------------------------------------------- the front

def front(kind, closed, rnd, d, sd):
    """What stands in front of the keeper: the left and near posts, the
    counters (solid boards up to COUNTER) with their wear, goods heaped at
    both ends clear of the keeper and a cloth under them, bundles hung under
    the front eave clear of the keeper's head, the roof; a barrel outside the
    far end. Closed: the back posts too, shutters from the counters to the
    eaves, no goods."""
    wood = WOODS[kind]
    face = SPANISH if kind == "fancy" else wood
    if closed:
        g = [gp(0, 0), gp(UW, 0), gp(UW, VD), gp(0, VD)]
        sd.polygon(sc([(x + 4.0, y + 1.6) for x, y in g]), fill=255)
        post(d, 0, VD, wood, 0.35)
    x, y = gp(-4.6, -1.6)
    sd.ellipse(((x - 2) * P.S, (y - 1) * P.S, (x + 6) * P.S, (y + 2) * P.S), fill=255)
    barrel(d, x, y, wood)
    post(d, UW, VD, wood, 0.4)
    post(d, 0, 0, wood, 0.55)
    boards(d, gp(0, 0), gp(UW, 0), 0, COUNTER, face, 0.6, 9, rnd)
    boards(d, gp(UW, 0), gp(UW, VD), 0, COUNTER, face, 0.36, 6, rnd)
    wear(d, rnd, face)
    if closed:
        # Shutters let down over both counters, up to the eaves.
        shutter(d, gp(0, 0), gp(UW, 0), wood, 0.56, rnd)
        shutter(d, gp(UW, 0), gp(UW, VD), wood, 0.33, rnd)
    counter_top(d, "left", wood)
    counter_top(d, "right", wood)
    if not closed:
        counter_goods(d, rnd)
    post(d, UW, 0, wood, 0.58)
    if not closed:
        front_hangings(d, rnd)
    roof(d, kind, rnd)


def shutter(d, a, b, wood, tone, rnd):
    """A shutter over a counter, from ground points a to b, COUNTER to H:
    six boards with dark gaps between them, two battens across the boards
    near its ends, an iron strap hinge on each batten at the top."""
    boards(d, a, b, COUNTER, H, wood, tone, 6, rnd, horizontal=True)
    for k in range(1, 6):
        h = COUNTER + (H - COUNTER) * k / 6
        d.line(sc([(a[0], a[1] - h), (b[0], b[1] - h)]), fill=B.ramp(wood, tone - 0.45), width=width(0.5))
    for t in (0.1, 0.9):
        p = lerp(a, b, t)
        d.rectangle(((p[0] - 0.9) * P.S, (p[1] - H + 0.6) * P.S, (p[0] + 0.9) * P.S, (p[1] - COUNTER - 0.6) * P.S),
                    fill=B.ramp(wood, tone + 0.12))
        d.rectangle(((p[0] - 0.9) * P.S, (p[1] - H + 0.6) * P.S, (p[0] - 0.4) * P.S, (p[1] - COUNTER - 0.6) * P.S),
                    fill=B.ramp(wood, tone + 0.3))
        d.rectangle(((p[0] - 1.1) * P.S, (p[1] - H + 2.0) * P.S, (p[0] + 1.1) * P.S, (p[1] - H + 3.0) * P.S),
                    fill=B.ramp(IRON, 0.5))


def counter_goods(d, rnd):
    """A linen cloth along the long counter's far end with apples, a cheese
    and loaves on it; on the side counter a crock, a basket of eggs, a jug
    and a sack. All clear of the keeper's column (pack x 24-40)."""
    a, b = gp(0.8, 0, COUNTER), gp(10.0, 0, COUNTER)
    inn = (BV[0] * 2.4, BV[1] * 2.4)
    out = (BV[0] * -1.7, BV[1] * -1.7)
    d.polygon(sc([(a[0] + out[0], a[1] + out[1]), (b[0] + out[0], b[1] + out[1]),
                  (b[0] + inn[0], b[1] + inn[1]), (a[0] + inn[0], a[1] + inn[1])]), fill=B.ramp(LINEN, 0.45))
    d.polygon(sc([(a[0] + out[0], a[1] + out[1]), (b[0] + out[0], b[1] + out[1]),
                  (b[0] + out[0], b[1] + out[1] + 3.4), (a[0] + out[0], a[1] + out[1] + 3.0)]), fill=B.ramp(LINEN, 0.2))
    for t in (0.25, 0.6, 0.85):
        p = lerp(a, b, t)
        d.line(sc([(p[0] + out[0], p[1] + out[1] + 0.3), (p[0] + out[0], p[1] + out[1] + 3.0)]),
               fill=B.ramp(LINEN, 0.05), width=width(0.3))
    x, y = gp(3.2, 0.9, COUNTER)
    basket(d, x, y)
    x, y = gp(6.6, 0.9, COUNTER)
    cheese(d, x, y)
    x, y = gp(9.2, 1.0, COUNTER)
    loaf(d, x, y)
    for v, what in ((2.6, "crock"), (5.6, "eggs"), (8.6, "jug"), (VD - 2.8, "sack")):
        x, y = gp(UW - 0.6, v, COUNTER)
        if what == "crock":
            jar(d, x, y, GOODS[0:4], 0.7, w=1.6, h=4.0)
        elif what == "jug":
            jar(d, x, y, STONEWARE, 0.65, w=1.2, h=4.4)
        elif what == "eggs":
            basket(d, x, y, fruit=LINEN[1:], n=6)
        else:
            sack(d, x, y + 0.6)


def front_hangings(d, rnd):
    """Bundles hung under the front eave: three along the long face's far
    end and two over the side counter, all clear of the keeper's head."""
    for u, what in ((2.5, "herb"), (5.6, "onion"), (8.7, "herb")):
        x, y = gp(u, 0.6, H - 1.0)
        hang(d, x, y, what, rnd)
    for v, what in ((5.0, "onion"), (9.0, "herb"), (13.0, "herb")):
        x, y = gp(UW - 0.6, v, H - 1.0)
        hang(d, x, y, what, rnd, length=5.5)


# ---------------------------------------------------------------- frames

def paint(kind, layer, seed):
    """One frame: layer 'front' (the open booth over the keeper), 'closed',
    or 'inside' (the open booth under the keeper)."""
    P.use_frame(FW, FH, density=2)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    shade = Image.new("L", (P.W, P.H), 0)
    sd = ImageDraw.Draw(shade)
    rnd = random.Random(seed)
    if layer == "inside":
        inside(kind, rnd, d, sd)
    else:
        # The front's own ground shadow is the inside's (drawn under it);
        # only the barrel casts one here, and the closed booth all of it.
        front(kind, layer == "closed", rnd, d, sd)
    return F.shrink_shaded(lay, shade, palette(kind, layer))


# ---------------------------------------------------------------- sheets

KINDS = {"wood": 701, "tiled": 711, "fancy": 721}
# The sheet's frames, in order: the open booth's front (state open), the
# closed booth (closed), the open booth's inside (open-back). Migration
# LLM-1118 points the states at these columns.
LAYERS = ("front", "closed", "inside")


def build_sheet(kind):
    frames = [paint(kind, layer, KINDS[kind] + 3 * i) for i, layer in enumerate(LAYERS)]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


SHEETS = {"stall-" + k: (lambda k=k: build_sheet(k)) for k in KINDS}

# The keeper's window, in pack px of the frame: what shows of the keeper
# standing on the stand tile (feet at KEEPER_FEET), from the top of the head
# (31 pack px above the feet; a tall hat's crown may tuck under the eave)
# down to the long counter's top, between the posts. It must be empty in the
# open front (the keeper shows there) and covered in the closed booth (the
# shutters are up). The inside is drawn under the keeper and may cover it.
KEEPER_WINDOW = (26, 53, 37, 69)


def window_alpha(frame):
    x0, y0, x1, y1 = (v * 2 for v in KEEPER_WINDOW)
    px = frame.load()
    return [px[x, y][3] for y in range(y0, y1) for x in range(x0, x1)]


def check(out_dir):
    """Each sheet is exactly what this script paints now, three frames of
    128x240; no frame has art on its outer rows or columns; the keeper's
    window is empty in the open front and fully covered in the closed
    booth; the inside covers the window (the back wall and its door stand
    behind the keeper)."""
    ok = True
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun stalls.py)" % name)
            ok = False
            continue
        if sheet.size != (FW * 2 * len(LAYERS), FH * 2):
            print("%s: sheet %dx%d is not %d %dx%d frames" % (name, sheet.width, sheet.height, len(LAYERS), FW * 2, FH * 2))
            ok = False
            continue
        for i, label in enumerate(LAYERS):
            frame = sheet.crop((i * FW * 2, 0, (i + 1) * FW * 2, FH * 2))
            if any(F.edges_touched(frame)):
                print("%s %s: art on the frame edge" % (name, label))
                ok = False
            alpha = window_alpha(frame)
            if label == "front" and any(alpha):
                print("%s front: %d pixels of art in the keeper's window" % (name, sum(1 for a in alpha if a)))
                ok = False
            if label in ("closed", "inside") and not all(a == 255 for a in alpha):
                print("%s %s: the keeper's window is not fully covered" % (name, label))
                ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's market stalls.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, build in SHEETS.items():
        build().save(os.path.join(args.out, name + ".png"))
        print("painted", name)


if __name__ == "__main__":
    main()
