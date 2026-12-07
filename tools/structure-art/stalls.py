"""Paints salem's market stalls (LLM-968, LLM-1118, LLM-1162): Market Stall
(Grey), (Brown) and (Red), painted as the wood, tiled and fancy kinds. Every pixel is drawn here, no pack art.

    python tools/structure-art/stalls.py
    python tools/structure-art/stalls.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/stalls.py --check     # keeper and door windows, margins, sizes, a fresh paint

Writes client/assets/structures/stall-wood.png, stall-tiled.png and
stall-fancy.png: rows of four 160x240 frames (80x120 pack px drawn at density
2, shown at render_scale 1), in LAYERS order, one row for each condition the
booth's wear puts it in (SOUND, WORN, BAD). The database points at the first
row; the client picks the row (Catalog.worn_look) from the condition the engine
sends (sim.BusinessCondition). Also stall-door-wood.png, stall-door-tiled.png and
stall-door-fancy.png: the side door swinging open, in the same rows (DOOR_BOX).

Each also has a smithy's exterior, in the same frames: stall-wood-smithy.png and
so on (TRADES, LLM-1198). The client draws it for a placed stall with that tag.
The smithy's forge fire moves: stall-fire-wood-smithy.png and so on, the
forge's mouth in FIRE_FRAMES pictures (FIRE_BOX, LLM-1247).

Nothing in a booth is ruled straight or quite like the next one (Jeff,
2026-12-04: they were "a bit too perfect"): hewn posts, uneven boards and
shingles, a sagging ridge, moss, and each kind its own goods and clutter. Worn,
they lose shingles and boards; badly worn, more, and the fancy one's paint.

A market booth seen corner-on like the buildings, as deep as it is long (a
shallow one reads as a slice of a building: Wendy, 2026-12-03). The long
front-left side is a counter; the front-right side is a counter on its front
half (SIDE) and clapboards on its back half, with the keeper's door in them.
Thick posts, a broad low gable roof with its ridge along the long counter.

THE TWO LAYERS. The client draws a see-through structure's keeper
(visible_when_inside) on the stand tile, and villagers and objects share one
y-sorted layer (z_index 10). Each state is two pictures with people between
them (world.gd sync_back_layer). The front (state open, closed) is drawn at
the stall's anchor, over the keeper: counters, shutters, goods, the near
posts, the roof. The back (state open-back, closed-back, tagged back_layer)
sorts half a tile in front of the stand tile, under them: the boarded half of
the side with its door, and when open the floor, the far walls and the stock.

The door tile (2, -1) is on the stand tile's row, so a keeper who walks up to
the door is drawn over the boards and the door, in plain view, and is inside
on reaching it. So the front must be clear over the keeper at the counter
(KEEPER_WINDOW) and over a person at the door (DOOR_WINDOW), both checked.

The art fits the tiles set by migration LLM-1162: the object snapped to its
anchor tile's centre (anchor 32/80, 100/120), a tile below the keeper's feet;
the stand tile (0, -1), the keeper's feet at pack (32, 84); the footprint 4
wide and 3 deep (left 1, right 2, top 2); the door tile (2, -1), its centre on
the door's foot, opening east: the only way in, so nobody cuts through it
(standing on it counts as inside); the customers front-left of the long
counter (loiter (-2, 0)), clear of the art. The eaves clear every head and
hat brim; only the crown of the tallest hat (the felt hat, 35 pack px above
the feet) tucks a few pixels under the eave at its right side.

Period New England (1692): Wood is weathered grey-brown oak under a roof of
riven boards, Tiled brown oak under cedar shingles (a Salem roof's "tiles"),
Fancy dressed pine under newer shingles with its counter fronts and its door
in Spanish brown (red ochre). The booth serves any trade (the five stalls are
a smithy, an apothecary, a store and two farms), so its stock is a market's:
crocks, jugs, baskets, sacks, a cheese, loaves, apples, herbs and onions hung
to dry, a barrel outside.
"""

import argparse
import functools
import math
import os
import random
import sys

from PIL import Image, ImageDraw

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "landscape-art"))

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P
import fences as F

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")

FW, FH = 80, 120
# The object's position: the anchor tile's centre, a tile (16 pack px) below
# the keeper's feet at (32, 84), which stand on the stand tile (0, -1).
ANCHOR = (32.0 / 80.0, 100.0 / 120.0)
KEEPER_FEET = (32, 84)

# The booth on the ground: near, left, right and far corners (pack px).
A = (-1.0, -0.86)   # along the front-left face, from near to left
BV = (1.0, -0.46)   # along the front-right face, from near to right
N = (39.0, 95.0)
UW, VD = 27.0, 32.0
SIDE = 17.0         # the side's open counter, from the near corner back; boards behind it
H = 45.0            # eave height: the front eave clears every head and hat brim
PEAK = 10.0         # roof rise above the eaves: a low-pitched roof
OVER = 2.6          # eave overhang
COUNTER = 11.0
# The keeper's door in the side's boarded half: v along the side, its height.
DOOR = (19.8, 29.4)
DOOR_H = 36.0
# How far open it stands in each step of its swing, degrees, as in the stall's
# close-up (tools/interior-art/stalls.py): inward, on hinges at its back jamb.
# The leaf fills the doorway until it is nearly square to the wall, so the steps
# are late ones: each is narrower than the last, or it reads as sliding.
DOOR_ANGLES = (48, 88, 106)


def gp(u, v, h=0.0):
    """Ground point at u along the front-left face from the LEFT corner (0)
    to the near one (UW), v along the front-right face from the front (0)
    back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


# THE SMITHY (LLM-1264): the Blacksmith's own catalog object, the wood booth
# dressed as a smithy and turned SMITHY_TURN degrees (counterclockwise seen from
# above), so it does not stand at the market stalls' angle. The view squashes the
# ground: the plan's two axes are square once their height is scaled back up by
# 1 / k, so the turn is made there and squashed again. Turned, the booth is wider,
# so its frame has SMITHY_MARGIN more pack px each side. Its tiles are the
# stall's: the door's foot stays on the door tile's centre (DOOR_FOOT), where a
# person at the door is drawn, and the side's open counter is shorter
# (SMITHY_SIDE), or its post would stand in front of them.
SMITHY_TURN = -20.0
SMITHY_MARGIN = 6
SMITHY_SIDE = 13.0
DOOR_FOOT = (64.0, 84.0)
# Where its door and its forge fire change its pictures, pack px of its frame,
# with a margin as the stall's boxes have (DOOR_BOXES, FIRE_BOXES).
SMITHY_DOOR_BOX = (64, 42, 80, 90)
SMITHY_FIRE_BOX = (18, 59, 32, 76)


def turned(a, bv, deg):
    """The axes a and bv turned `deg` degrees on the ground."""
    k = math.sqrt(-(a[1] * bv[1]) / (a[0] * bv[0]))
    t = math.radians(deg)

    def turn(p):
        x, y = p[0], p[1] / k
        return (x * math.cos(t) - y * math.sin(t), (x * math.sin(t) + y * math.cos(t)) * k)
    return turn(a), turn(bv)


def smithy_shape(stall):
    """The Smithy's shape, from the stall's."""
    a, bv = turned(stall["A"], stall["BV"], SMITHY_TURN)
    v = (DOOR[0] + DOOR[1]) / 2
    # gp(UW, v) = N + v * BV: N puts the door's foot on DOOR_FOOT, moved by the margin.
    n = (DOOR_FOOT[0] + SMITHY_MARGIN - v * bv[0], DOOR_FOOT[1] - v * bv[1])
    return {"A": a, "BV": bv, "N": n, "FW": stall["FW"] + 2 * SMITHY_MARGIN, "SIDE": SMITHY_SIDE, "MARGIN": SMITHY_MARGIN}


SHAPES = {"stall": {"A": A, "BV": BV, "N": N, "FW": FW, "SIDE": SIDE, "MARGIN": 0}}
SHAPES["smithy"] = smithy_shape(SHAPES["stall"])
SHAPE = "stall"


def use_shape(shape):
    """Paint the booth in `shape` from now on: gp() and the painters read
    these module values. Returns the shape it was in."""
    global A, BV, N, FW, SIDE, SHAPE
    was, SHAPE = SHAPE, shape
    s = SHAPES[shape]
    A, BV, N, FW, SIDE = s["A"], s["BV"], s["N"], s["FW"], s["SIDE"]
    return was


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
SPANISH = ["381c14", "54291d", "6e382a", "854a38", "9a5e48"]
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
# The smithy's own: fieldstone, iron worn bright, soot and fire.
STONE = ["35332f", "4c4a45", "66635c", "827e75", "9e998e"]
BRIGHT_IRON = ["45433f", "66645f", "909090", "c0c4c4"]
FIRE = ["3a120a", "7c2410", "c4481a", "ee8a2a", "ffd060"]


def palette(kind, layer="front", trade=""):
    """The colours a frame snaps to. Only the inside has the earth floor:
    left in the others' palette, a board in shade snaps to it."""
    pal = WOODS[kind] + ROOFS[kind] + SPANISH + LIME + CREAM + GOODS + HERB + ONION + BREAD + LINEN + STONEWARE + IRON + F.WOOD
    if trade == "smithy" and layer != "closed-side":
        pal = pal + STONE + BRIGHT_IRON + (FIRE if layer == "inside" else [])
    return pal + EARTH if layer == "inside" else pal


# ---------------------------------------------------------------- the booth

# A booth's condition, by its wear: sound, worn, badly worn. The sheet has a row
# of frames for each.
SOUND, WORN, BAD = 0, 1, 2


def post(d, u, v, wood, tone, h=None, lean=0.0, cond=SOUND):
    """A hewn post: its sides waver inward from square, it leans `lean` px at
    the top, and its foot is dark with damp. It never gets wider than square,
    which keeps the keeper's and the door's windows clear."""
    rnd = random.Random(int(u * 31 + v * 17) + 5)
    x0, y0 = gp(u, v)
    _, y1 = gp(u, v, H if h is None else h)
    w, n = 2.1, 7
    left, right = [], []
    for k in range(n + 1):
        t = k / n
        y = y0 + (y1 - y0) * t
        left.append((x0 - w + rnd.uniform(0, 0.55) + lean * t, y))
        right.append((x0 + w - rnd.uniform(0, 0.55) + lean * t, y))

    def strip(a, b, col):
        d.polygon(sc([(l[0] + (r[0] - l[0]) * a, l[1]) for l, r in zip(left, right)]
                     + [(l[0] + (r[0] - l[0]) * b, l[1]) for l, r in reversed(list(zip(left, right)))]), fill=col)
    strip(0.0, 1.0, B.ramp(wood, tone - 0.1))
    strip(0.0, 0.62, B.ramp(wood, tone))
    strip(0.0, 0.3, B.ramp(wood, tone + 0.18))
    for _ in range(3 + cond * 2):       # adze marks and checks in the timber
        a, t = rnd.uniform(0.15, 0.8), rnd.uniform(0.08, 0.8)
        x, y = x0 - w + 2 * w * a + lean * t, y0 + (y1 - y0) * t
        d.line(sc([(x, y), (x + rnd.uniform(-0.2, 0.2), y - rnd.uniform(2.0, 5.0))]), fill=B.ramp(wood, tone - 0.3), width=width(0.35))
    # Damp drawn up from the ground.
    up = (1.8 + cond * 1.4) / ((y0 - y1) / n)
    lf, rt = lerp(left[0], left[1], min(1.0, up)), lerp(right[0], right[1], min(1.0, up * 0.6))
    d.polygon(sc([left[0], right[0], rt, lf]), fill=B.ramp(wood, tone - 0.3))


def uneven(n, rnd):
    """n boards' edges from 0 to 1, no two boards the same width."""
    w = [rnd.uniform(0.65, 1.35) for _ in range(n)]
    total, at, cuts = sum(w), 0.0, [0.0]
    for x in w:
        at += x / total
        cuts.append(at)
    return cuts


def boards(d, a, b, h0, h1, wood, tone, n, rnd, horizontal=False, cond=SOUND, gaps=0.0):
    """Boards on a face from ground points a to b, heights h0..h1: of uneven
    widths, a little askew, one a newer replacement. As the booth wears, boards
    split and lose pieces, and the dark behind shows."""
    def at(t, h):
        return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t - h)
    d.polygon(sc([at(0, h0), at(1, h0), at(1, h1), at(0, h1)]), fill=B.ramp(wood, tone - 0.25))
    cuts = uneven(n, rnd)
    newer = rnd.randrange(n) if cond < BAD else -1
    gone = set(rnd.sample(range(n), min(n - 1, cond)))
    for k in range(n):
        t = tone + rnd.uniform(-0.09, 0.07) - 0.04 * cond + (0.17 if k == newer else 0.0)
        e = [rnd.uniform(-0.28, 0.28) for _ in range(4)]
        if horizontal:
            ha, hb = h0 + (h1 - h0) * cuts[k] + 0.2, h0 + (h1 - h0) * cuts[k + 1] - 0.2
            q = [at(0, ha + max(0, e[0])), at(1, ha + max(0, e[1])), at(1, hb + min(0, e[2])), at(0, hb + min(0, e[3]))]
            d.polygon(sc(q), fill=B.ramp(wood, t))
            d.line(sc([q[3], q[2]]), fill=B.ramp(wood, t + 0.15), width=width(0.3))
            if gaps and k:
                d.line(sc([q[0], q[1]]), fill=B.ramp(wood, tone - 0.45), width=width(gaps))
            if k in gone:
                c0 = rnd.uniform(0.1, 0.6)
                c1 = c0 + rnd.uniform(0.14, 0.26)
                d.polygon(sc([at(c0, ha - 0.1), at(c1, ha - 0.1), at(c1 - 0.03, hb), at(c0 + 0.04, hb)]), fill=B.ramp(wood, 0.0))
        else:
            ta, tb = cuts[k] + 0.08 / n, cuts[k + 1] - 0.08 / n
            q = [at(ta, h0 + abs(e[0])), at(tb, h0 + abs(e[1])), at(tb, h1), at(ta, h1)]
            d.polygon(sc(q), fill=B.ramp(wood, t))
            if k in gone:
                top = h0 + (h1 - h0) * rnd.uniform(0.35, 0.6)
                m = (ta + tb) / 2
                d.polygon(sc([at(ta, h0), at(tb, h0), at(tb, top), at(m, top - 1.4), at(m - (tb - ta) * 0.2, top + 0.6), at(ta, top - 0.8)]), fill=B.ramp(wood, 0.0))
        g = rnd.uniform(0.1, 0.6)
        if horizontal:
            hm = (ha + hb) / 2 + rnd.uniform(-0.4, 0.4)
            d.line(sc([at(g, hm), at(g + 0.25, hm)]), fill=B.ramp(wood, t - 0.15), width=width(0.3))
        else:
            tm = ta + (tb - ta) * rnd.uniform(0.25, 0.75)
            d.line(sc([at(tm, h0 + (h1 - h0) * g), at(tm, h0 + (h1 - h0) * min(0.95, g + 0.3))]), fill=B.ramp(wood, t - 0.18), width=width(0.3))


def counter_top(d, face, wood, cond=SOUND):
    """The counter's top board along one front face, a little proud of it. Its
    edge is worn round and pale where customers lean, and chipped as it wears."""
    if face == "left":
        a, b = gp(0, 0, COUNTER), gp(UW, 0, COUNTER)
        out, inn, seed = (BV[0] * -1.6, BV[1] * -1.6), (BV[0] * 2.6, BV[1] * 2.6), 3
    else:
        a, b = gp(UW, 0, COUNTER), gp(UW, SIDE, COUNTER)
        out, inn, seed = (-A[0] * 1.6, -A[1] * 1.6), (A[0] * 2.6, A[1] * 2.6), 4
    rnd = random.Random(seed)
    n = 16
    edge = []
    for k in range(n + 1):
        p, dip = lerp(a, b, k / n), 0.55 * math.sin(math.pi * k / n) + rnd.uniform(-0.1, 0.18) + (0.8 if cond and rnd.random() < 0.08 * cond else 0.0)
        edge.append((p[0] + out[0] * (1 - 0.35 * dip), p[1] + out[1] * (1 - 0.35 * dip) + 0.12 * dip))
    back = [(b[0] + inn[0], b[1] + inn[1]), (a[0] + inn[0], a[1] + inn[1])]
    d.polygon(sc(edge + back), fill=B.ramp(wood, 0.72 - 0.06 * cond))
    mid = [lerp(p, lerp(back[1], back[0], k / n), 0.3) for k, p in enumerate(edge)]
    d.polygon(sc(edge[4:13] + mid[4:13][::-1]), fill=B.ramp(wood, 0.95))       # leaned on
    d.line(sc(edge), fill=B.ramp(wood, 0.35), width=width(0.7))
    for _ in range(2 + cond):
        t = rnd.uniform(0.1, 0.9)
        p = lerp(a, b, t)
        d.line(sc([(p[0] + inn[0] * 0.1, p[1] + inn[1] * 0.1), (p[0] + inn[0] * 0.8, p[1] + inn[1] * 0.8)]), fill=B.ramp(wood, 0.35), width=width(0.4))


def wear(d, rnd, face_wood, cond=SOUND):
    """Grime splashed up the foot of both counter fronts in an uneven line,
    higher as the booth wears, with rain stains running down the boards."""
    for a, b in ((gp(0, 0), gp(UW, 0)), (gp(UW, 0), gp(UW, SIDE))):
        n = 12
        up = [(1.4 + 1.3 * cond) * rnd.uniform(0.6, 1.5) for _ in range(n + 1)]
        d.polygon(sc([a, b] + [(lerp(a, b, k / n)[0], lerp(a, b, k / n)[1] - up[k]) for k in range(n, -1, -1)]), fill=B.ramp(face_wood, 0.2))
        for _k in range(5 + 5 * cond):
            p = lerp(a, b, rnd.uniform(0.05, 0.95))
            h = rnd.uniform(5.5, 10.0)
            d.line(sc([(p[0], p[1] - h), (p[0], p[1] - h + rnd.uniform(1.5, 4.0))]), fill=B.ramp(face_wood, 0.24), width=width(0.4))


def roof(d, kind, rnd, cond=SOUND):
    """A gable roof, its ridge along the front-left face, sagging in the middle:
    the boarded gable on the front-right face, the back slope, then the front
    slope: riven boards running down it (wood), or rows of cedar shingles
    (tiled, fancy), none quite in line, a few newer than the rest, moss low on
    the far end. As the booth wears the ridge sags further and shingles slip
    and go missing. The eave's line only wavers upward, clear of the hats."""
    pal, wood = ROOFS[kind], WOODS[kind]
    sag = (1.9, 2.5, 3.4)[cond]
    eF0, eF1 = gp(-OVER, -OVER, H), gp(UW + OVER, -OVER, H)          # front eave, far .. near
    r0, r1 = gp(-OVER, VD / 2, H + PEAK), gp(UW + OVER, VD / 2, H + PEAK)
    eB0, eB1 = gp(-OVER, VD + OVER, H), gp(UW + OVER, VD + OVER, H)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + sag * math.sin(math.pi * min(1.0, s_ * 1.05)) ** 1.0 + 0.25 * math.sin(s_ * 23)

    def at(s_, t):
        """A point on the front slope: s_ 0..1 from the far end to the near
        end, t 0..1 from the eave up to the ridge."""
        x, y = lerp(eF0, eF1, s_)
        return lerp((x, y - 0.45 * (1 + math.sin(s_ * 15 + 0.6))), ridge(s_), t)

    g = [gp(UW, 0, H), gp(UW, VD / 2, H + PEAK), gp(UW, VD, H)]
    d.polygon(sc(g), fill=B.ramp(wood, 0.42))
    cuts = uneven(8, rnd)
    for t in cuts[1:-1]:
        a = lerp(g[0], g[2], t)
        d.line(sc([a, (a[0], a[1] - PEAK * (1 - abs(2 * t - 1)))]), fill=B.ramp(wood, 0.16), width=width(0.35))
    # The back slope, a step darker than the front: uneven boards or courses.
    top = [ridge(k / 16) for k in range(17)]
    d.polygon(sc(top + [eB1, eB0]), fill=B.ramp(pal, 0.4))
    n = 9 if kind == "wood" else 5
    for t in uneven(n, rnd)[1:-1]:
        seam = [ridge(t), lerp(eB0, eB1, t)] if kind == "wood" else [lerp(ridge(k / 10), lerp(eB0, eB1, k / 10), t + 0.012 * math.sin(k * 2.1)) for k in range(11)]
        d.line(sc(seam), fill=B.ramp(pal, 0.2), width=width(0.6))

    d.polygon(sc([at(k / 16, 0.08) for k in range(17)] + [at(k / 16, 1) for k in range(16, -1, -1)]), fill=B.ramp(pal, 0.12))
    if kind == "wood":
        n = 10
        cuts = uneven(n, rnd)
        # The plate the boards rest on, seen where they end short.
        d.line(sc([at(0.02 + 0.96 * k / 16, 0.075) for k in range(17)]), fill=B.ramp(wood, 0.22), width=width(1.6))
        newer, gone = {3, 7} if cond == SOUND else {6}, set(rnd.sample(range(1, n - 1), cond))
        for k in range(n):
            s0, s1 = cuts[k] + 0.007, cuts[k + 1] - 0.007
            tone = 0.6 + rnd.uniform(-0.12, 0.1) + (0.2 if k in newer else 0.0)
            e0, e1, skew = rnd.uniform(0, 0.07), rnd.uniform(0, 0.03), rnd.uniform(-0.012, 0.012)
            spans = [(e0, 1.0 - e1)]
            if k in gone:
                m = rnd.uniform(0.3, 0.6)
                spans = [(e0, m - 0.09), (m + 0.1, 1.0 - e1)]
            for t0, t1 in spans:
                d.polygon(sc([at(s0, t0), at(s1, t0), at(min(1, s1 + skew), t1), at(max(0, s0 + skew), t1)]), fill=B.ramp(pal, tone))
                d.line(sc([at(s0, t0), at(max(0, s0 + skew), t1)]), fill=B.ramp(pal, tone + 0.14), width=width(0.3))
                for _ in range(2):
                    u0, v0 = rnd.uniform(s0 + 0.01, s1 - 0.01), rnd.uniform(t0, max(t0, t1 - 0.2))
                    d.line(sc([at(u0, v0), at(u0, min(t1, v0 + 0.16))]), fill=B.ramp(pal, tone - 0.16), width=width(0.3))
        for t in (0.3, 0.75):
            d.line(sc([at(k / 10, t + 0.012 * math.sin(k * 1.7 + t * 9)) for k in range(11)]), fill=B.ramp(pal, 0.34), width=width(0.8))
        # A board nailed over a leak.
        d.polygon(sc([at(0.44, 0.40), at(0.585, 0.39), at(0.59, 0.56), at(0.45, 0.57)]), fill=B.ramp(wood, 0.72))
        d.line(sc([at(0.44, 0.40), at(0.585, 0.39)]), fill=B.ramp(pal, 0.1), width=width(0.5))
        for s_, t in ((0.455, 0.44), (0.575, 0.43), (0.46, 0.53), (0.58, 0.52)):
            x, y = at(s_, t)
            d.ellipse(((x - 0.35) * P.S, (y - 0.35) * P.S, (x + 0.35) * P.S, (y + 0.35) * P.S), fill=B.ramp(IRON, 0.4))
    else:
        rows, n = 8, 11
        gone = (0.0, 0.06, 0.17)[cond]
        for r in range(rows - 1, -1, -1):      # from the ridge down, each course over the one above
            cuts = uneven(n, rnd)
            off = 0.5 / n * (r % 2)
            for k in range(n + 1):
                s0 = max(0.0, (cuts[k] if k < n else 1.0) - off)
                s1 = min(1.0, (cuts[k + 1] if k < n else 1.0 + off) - off - 0.01)
                if s1 - s0 < 0.015:
                    continue
                slip, tilt = rnd.uniform(-0.02, 0.014), rnd.uniform(-0.012, 0.012)
                t0, t1 = max(0.0, r / rows + slip), (r + 1) / rows + 0.05
                tone = 0.6 + rnd.uniform(-0.13, 0.11) - 0.04 * cond + (0.22 if rnd.random() < 0.05 else 0.0)
                if rnd.random() < gone and 0 < r < rows - 1:
                    d.polygon(sc([at(s0, t0), at(s1, t0), at(s1, t1 - 0.04), at(s0, t1 - 0.04)]), fill=B.ramp(pal, 0.26))
                    m0, m1 = s0 + (s1 - s0) * 0.25, s1 - (s1 - s0) * 0.2
                    d.polygon(sc([at(m0, t0 + 0.035), at(m1, t0 + 0.03), at(m1, t1 - 0.075), at(m0, t1 - 0.065)]), fill=B.ramp(pal, 0.0))
                    continue
                d.polygon(sc([at(s0, max(0.0, t0 + tilt)), at(s1, max(0.0, t0 - tilt)), at(s1, min(1.0, t1)), at(s0, min(1.0, t1))]), fill=B.ramp(pal, tone))
                d.line(sc([at(s0, max(0.0, t0 + tilt)), at(s1, max(0.0, t0 - tilt))]), fill=B.ramp(pal, 0.12), width=width(0.45))
    # Moss, low on the slope's far end, where it stays damp.
    for _ in range(1 + 3 * cond):
        s_, t = min(0.9, abs(rnd.gauss(0.04, 0.22))), min(0.7, 0.06 + abs(rnd.gauss(0.0, 0.16)))
        for _ in range(5):
            x, y = at(min(0.97, max(0.0, s_ + rnd.gauss(0, 0.025))), max(0.03, t + rnd.gauss(0, 0.05)))
            r = rnd.uniform(0.7, 1.3)
            d.ellipse(((x - r) * P.S, (y - r * 0.6) * P.S, (x + r) * P.S, (y + r * 0.6) * P.S), fill=B.ramp(HERB, rnd.uniform(0.05, 0.4)))
    # The ridge board, the eave's shadow line, the bargeboard up the gable.
    d.line(sc(top), fill=B.ramp(wood, 0.6), width=width(1.1))
    if kind != "wood":      # the riven boards end unevenly, over the plate below
        d.line(sc([at(k / 24, 0.0) for k in range(25)]), fill=B.ramp(pal, 0.1), width=width(0.6))
    d.line(sc([eF1, r1, eB1]), fill=B.ramp(wood, 0.45), width=width(0.9))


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

def ground_shadow(sd):
    g = [gp(0, 0), gp(UW, 0), gp(UW, VD), gp(0, VD)]
    sd.polygon(sc([(x + 4.0, y + 1.6) for x, y in g]), fill=255)


def inside(kind, rnd, d, cond=SOUND, trade="", flicker=None):
    """The open booth's inside, drawn under the keeper: the earth floor, the
    back wall (v VD) with two shelves of stock, the end wall (u 0) with a
    shelf and herbs and onions hung over it, the far post, and a barrel and
    sacks on the floor, seen past the keeper through the side."""
    wood = WOODS[kind]
    g = [gp(0, 0), gp(UW, 0), gp(UW, VD), gp(0, VD)]
    d.polygon(sc(g), fill=B.rgb(EARTH[2]))
    for k in range(1, 7):
        t = k / 7
        d.line(sc([lerp(g[0], g[3], t), lerp(g[1], g[2], t)]), fill=B.rgb(EARTH[1]), width=width(0.3))
    boards(d, gp(0, VD), gp(UW, VD), 0, H, wood, 0.26, 11, rnd)
    if trade == "smithy":
        boards(d, gp(0, 0), gp(0, VD), 0, H, wood, 0.32, 8, rnd, horizontal=True)
        post(d, 0, VD, wood, 0.35)
        smithy_inside(d, rnd, wood, flicker)
        return
    for h in (17.0, 28.0):
        shelf(d, gp(1.0, VD), gp(UW - 0.6, VD), h, wood, (-BV[0] / 1.1, -BV[1] / 1.1), rnd)
    a, b = gp(0, 0), gp(0, VD)
    boards(d, a, b, 0, H, wood, 0.32, 8, rnd, horizontal=True)
    shelf(d, gp(0, 1.0), gp(0, VD - 1.0), 22.0, wood, (-A[0] / 1.32, -A[1] / 1.32), rnd)
    for k, v in enumerate((2.5, 6.0, 9.5, 13.0)):
        x, y = gp(0.8, v, H - 2.0)
        hang(d, x, y, "herb" if k % 2 == 0 else "onion", rnd, length=6.0)
    post(d, 0, VD, wood, 0.35)
    x, y = gp(13.0, 23.0)
    barrel(d, x, y, wood)
    for u, v in ((12.6, 17.6), (16.2, 19.6)):
        x, y = gp(u, v)
        sack(d, x, y, 0.55)


def side_wall(kind, rnd, d, cond=SOUND, angle=0, inside_shows=False):
    """The boarded back half of the side facing us, drawn under a keeper at
    the door: clapboards between the middle post and the far one, and the
    door: a frame standing proud of the boards, upright planks, two strap
    hinges, a latch and a stone step. The boards run up behind the gable.
    `angle` degrees open, the doorway is left empty where the booth's inside
    shows through it, or is the dark of a shut booth."""
    wood = WOODS[kind]
    boards(d, gp(UW, SIDE), gp(UW, VD), 0, H + 1.5, wood, 0.36, 10, rnd, horizontal=True, cond=cond)
    v0, v1 = DOOR

    def q(va, vb, ha, hb):
        return sc([gp(UW, va, ha), gp(UW, vb, ha), gp(UW, vb, hb), gp(UW, va, hb)])

    d.polygon(q(v0 - 1.7, v1 + 1.7, 0, DOOR_H + 1.9), fill=B.ramp(wood, 0.82))
    d.polygon(q(v0 - 0.3, v1 + 0.3, 0, DOOR_H + 0.4), fill=B.ramp(wood, 0.0))
    tones = [0.56 + rnd.uniform(-0.05, 0.05) for _ in range(4)]
    if angle:
        way = q(v0 - 0.3, v1 + 0.3, 0, DOOR_H + 0.4)
        if inside_shows:
            d.polygon(way, fill=(0, 0, 0, 0))
        # The leaf shows only through the doorway.
        leaf_lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
        door_leaf(kind, ImageDraw.Draw(leaf_lay), tones, angle)
        hole = Image.new("L", (P.W, P.H), 0)
        ImageDraw.Draw(hole).polygon(way, fill=255)
        hole.paste(0, mask=leaf_lay.split()[3].point(lambda a: 255 - a))
        d._image.paste(leaf_lay, (0, 0), hole)
        d.line([way[0], way[3]], fill=B.ramp(wood, 0.1), width=width(0.7))      # the front jamb's inner edge
    else:
        door_leaf(kind, d, tones)
    post(d, UW, VD, wood, 0.42, cond=cond)
    a, b = gp(UW, v0 - 1.0), gp(UW, v1 + 1.0)
    d.polygon(sc([a, b, (b[0] + 2.6, b[1] + 2.2), (a[0] + 2.6, a[1] + 2.2)]), fill=B.ramp(CREAM, 0.1))


def door_leaf(kind, d, tones, angle=0):
    """The door's leaf, `angle` degrees open into the booth on its hinges at
    the back jamb: we see its outer face all the way round."""
    leaf = SPANISH if kind == "fancy" else WOODS[kind]
    v0, v1 = DOOR
    turn = math.radians(angle)
    away, along = math.sin(turn) * UW / VD, math.cos(turn)
    shade = 0.12 * math.sin(turn)       # out of the light, inside

    def q(fa, fb, ha, hb):
        """fa..fb from the hinge out, in the v it covers when shut."""
        return sc([gp(UW - f * away, v1 - f * along, h) for f, h in ((fa, ha), (fb, ha), (fb, hb), (fa, hb))])

    w, n = v1 - v0, 4
    if angle:
        d.polygon(q(0, w, 0.3, DOOR_H), fill=B.ramp(leaf, 0.0))
    for k, t in enumerate(tones):
        d.polygon(q(w * k / n + 0.3, w * (k + 1) / n - 0.12, 0.6, DOOR_H), fill=B.ramp(leaf, t - shade))
    if angle:
        d.polygon(q(w - 1.5, w, 0.6, DOOR_H), fill=B.ramp(WOODS[kind], 1.0))      # the free edge, in the light
    # Iron worn bright along its upper edge, so it reads as metal at night too.
    for h in (6.5, 27.5):
        d.polygon(q(0.6, w - 2.8, h, h + 1.2), fill=B.ramp(IRON, 0.2))
        d.polygon(q(0.6, w - 2.8, h + 1.2, h + 1.8), fill=B.ramp(LIME, 0.0))
    d.polygon(q(w - 2.6, w - 0.6, 16.0, 19.4), fill=B.ramp(IRON, 0.2))
    d.polygon(q(w - 2.2, w - 1.0, 17.2, 18.8), fill=B.ramp(LIME, 0.0))


# ---------------------------------------------------------------- the smithy

def stones(d, a, b, h0, h1, tone, rnd):
    """Fieldstone on a face from ground points a to b, heights h0..h1 (each a
    height, or a pair: at a and at b): rubble laid in rough courses, no two
    stones alike, a big one here and there."""
    h0, h1 = [h if isinstance(h, tuple) else (h, h) for h in (h0, h1)]

    def at(t, f):
        t, f = min(1.0, max(0.0, t)), min(1.0, max(0.0, f))
        x, y = lerp(a, b, t)
        lo, hi = h0[0] + (h0[1] - h0[0]) * t, h1[0] + (h1[1] - h1[0]) * t
        return x, y - lo - (hi - lo) * f
    d.polygon(sc([at(0, 0), at(1, 0), at(1, 1), at(0, 1)]), fill=B.ramp(STONE, tone - 0.26))
    wide = abs(b[0] - a[0])
    rows = uneven(max(1, round((max(h1) - min(h0)) / 3.4)), rnd)
    for k in range(len(rows) - 1):
        f0, f1 = rows[k], rows[k + 1]
        cuts = uneven(max(1, round(wide / 3.6) + rnd.choice((0, 0, 1))), rnd)
        for j in range(len(cuts) - 1):
            t0, t1 = cuts[j], cuts[j + 1]
            ct, cf = (t0 + t1) / 2, (f0 + f1) / 2 + (f1 - f0) * rnd.uniform(-0.14, 0.14)
            rt, rf = (t1 - t0) * rnd.uniform(0.46, 0.6), (f1 - f0) * rnd.uniform(0.42, 0.62)
            t = tone + rnd.uniform(-0.14, 0.16)
            ring = []
            for n in range(9):      # a lump, squarer than round
                w = 2 * math.pi * n / 9 + 0.3
                c, v = math.cos(w), math.sin(w)
                q = rnd.uniform(0.86, 1.06) / max(abs(c), abs(v)) ** 0.6
                ring.append(at(ct + rt * c * q, cf + rf * v * q))
            d.polygon(sc(ring), fill=B.ramp(STONE, t))
            d.line(sc([ring[4], ring[3], ring[2], ring[1]]), fill=B.ramp(STONE, t + 0.16), width=width(0.35))


# The forge: against the far end, its mouth to the customers, left of the keeper.
FORGE = (0.6, 12.2, 1.2, 9.0)       # u, u, v, v
BED = 15.0                          # the hearth's height, over the counter's
MOUTH = (2.8, 10.6, 28.0)           # u, u, the hood's lower edge


def forge(d, rnd, flicker=None):
    """A fieldstone hearth with a hood over it and the fire in its mouth.
    `flicker` (a Random) draws one of the fire's moving frames: the flames of
    other heights and leaning, the coals and the warmed back wall a little
    brighter or dimmer. Without it, the fire as the inside picture has it."""
    u0, u1, v0, v1 = FORGE
    m0, m1, top = MOUTH
    stones(d, gp(u1, v0), gp(u1, v1), 0, H, 0.36, rnd)
    stones(d, gp(u0, v0), gp(u1, v0), 0, H, 0.62, rnd)
    # The mouth: soot above, the back wall warmed by the fire.
    glow = flicker.uniform(-0.07, 0.07) if flicker else 0.0
    for k in range(7):
        a, b = BED + (top - BED) * k / 7, BED + (top - BED) * (k + 1) / 7
        d.polygon(sc([gp(m0, v0, a), gp(m1, v0, a), gp(m1, v0, b), gp(m0, v0, b)]), fill=B.ramp(FIRE, 0.36 - 0.06 * k + glow * (1 - k / 7)) if k < 5 else B.rgb(IRON[0]))
    # Coals, and flames over them. rnd places the coals in every frame alike.
    for k in range(12):
        x, y = gp(m0 + 0.5 + (m1 - m0 - 1.0) * k / 11, v0, BED + 0.7 + rnd.uniform(0, 1.0))
        if flicker:
            tone = flicker.choice((0.4, 0.55, 0.62, 0.7)) if flicker.random() < 0.7 else flicker.choice((0.12, 0.2))
        else:
            tone = 0.55 if k % 3 else 0.15
        d.ellipse(((x - 0.9) * P.S, (y - 0.7) * P.S, (x + 0.9) * P.S, (y + 0.7) * P.S), fill=B.ramp(FIRE, tone))
    tongues = [(0.22, 5.0), (0.42, 8.4), (0.62, 7.0), (0.8, 4.4)]
    if flicker and flicker.random() < 0.5:
        tongues.append((flicker.choice((0.32, 0.52, 0.7)), 3.4))
    for t, h in tongues:
        lean = 0.0
        if flicker:
            t += flicker.uniform(-0.035, 0.035)
            h *= flicker.uniform(0.62, 1.22)
            lean = flicker.uniform(-0.7, 0.7)
        x, y = gp(m0 + (m1 - m0) * t, v0, BED + 1.0)
        for w, f, tone in ((1.5, 1.0, 0.6), (1.0, 0.72, 0.78), (0.5, 0.42, 1.0)):
            d.polygon(sc([(x - w, y), (x + w, y), (x + w * 0.5 + lean * f * 0.5, y - h * f * 0.55), (x + 0.2 + lean * f, y - h * f), (x - w * 0.7 + lean * f * 0.5, y - h * f * 0.5)]), fill=B.ramp(FIRE, tone))
    # The hearth's lip, lit, and the hood's lintel.
    d.polygon(sc([gp(u0, v0 - 0.8, BED + 0.4), gp(u1 + 0.4, v0 - 0.8, BED + 0.4), gp(u1 + 0.4, v0 - 0.8, BED - 1.2), gp(u0, v0 - 0.8, BED - 1.2)]), fill=B.ramp(STONE, 0.85))
    d.line(sc([gp(m0 - 0.8, v0, top + 0.6), gp(m1 + 0.8, v0, top + 0.6)]), fill=B.ramp(BRIGHT_IRON, 0.25), width=width(1.4))


def slope(v):
    """The front slope's height over v."""
    return H + PEAK * (v + OVER) / (VD / 2 + OVER)


# The forge's chimney on the plan: u0, u1, v0, v1 and its top's height.
CHIMNEY = (3.8, 9.8, 2.8, 7.8, 62.0)


def chimney_rim():
    """The four corners of the chimney's top, each a little out of level."""
    u0, u1, v0, v1, top = CHIMNEY
    return [gp(u, v, top + h) for u, v, h in ((u0, v0, 0.5), (u1, v0, -0.4), (u1, v1, 0.5), (u0, v1, 0.9))]


def chimney(d, kind, rnd):
    """The forge's chimney, out through the front slope: a fieldstone stack,
    a little out of true, with rough capstones and soot round the flue."""
    u0, u1, v0, v1, top = CHIMNEY
    # Its shadow on the roof, and the dark where the roof meets it.
    foot = [gp(u0 - 0.5, v0 - 0.5, slope(v0) - 2.6), gp(u1 + 0.6, v0 - 0.5, slope(v0) - 2.6)]
    d.polygon(sc([foot[1], gp(u1 + 2.6, v0 + 0.6, slope(v0 + 0.6) - 2.2), gp(u1 + 2.2, v1 + 0.6, slope(v1 + 0.6) - 2.0), gp(u1, v1, slope(v1) - 2.0)]), fill=B.ramp(ROOFS[kind], 0.3))
    d.line(sc(foot), fill=B.rgb(IRON[1]), width=width(1.0))
    stones(d, gp(u1, v0), gp(u1, v1), (slope(v0) - 2.4, slope(v1) - 2.4), (top - 0.5, top + 0.4), 0.2, rnd)
    stones(d, gp(u0, v0), gp(u1, v0), slope(v0) - 2.4, (top + 0.5, top - 0.5), 0.78, rnd)
    # The top: capstones of their own sizes round the dark of the flue.
    rim = chimney_rim()
    d.polygon(sc(rim), fill=B.ramp(STONE, 0.3))
    mid = (sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4)
    d.polygon(sc([lerp(mid, p, 0.66) for p in rim]), fill=B.rgb(IRON[0]))
    for k in range(4):
        for t in (0.14, 0.5, 0.86):
            x, y = lerp(rim[k], rim[(k + 1) % 4], t + rnd.uniform(-0.06, 0.06))
            w, h = rnd.uniform(1.0, 1.6), rnd.uniform(0.7, 1.3)
            d.ellipse(((x - w) * P.S, (y - h) * P.S, (x + w) * P.S, (y + h * 0.7) * P.S), fill=B.ramp(STONE, rnd.uniform(0.35, 0.8)))


def horseshoe(d, x, y, r=1.5, tone=0.75):
    """A horseshoe hung by its toe from (x, y)."""
    box = ((x - r) * P.S, y * P.S, (x + r) * P.S, (y + r * 2.5) * P.S)
    d.arc(box, 130, 50, fill=B.ramp(BRIGHT_IRON, tone), width=width(0.9))


def anvil(d, x, y):
    """An anvil on its stump, the stump's foot at (x, y)."""
    d.rectangle(((x - 2.8) * P.S, (y - 5.6) * P.S, (x + 2.8) * P.S, y * P.S), fill=B.ramp(F.WOOD, 0.35))
    d.rectangle(((x - 2.8) * P.S, (y - 5.6) * P.S, (x - 1.4) * P.S, y * P.S), fill=B.ramp(F.WOOD, 0.6))
    d.ellipse(((x - 2.8) * P.S, (y - 6.8) * P.S, (x + 2.8) * P.S, (y - 4.6) * P.S), fill=B.ramp(F.WOOD, 0.8))
    d.polygon(sc([(x - 2.2, y - 5.6), (x + 2.2, y - 5.6), (x + 1.0, y - 7.4), (x + 1.6, y - 8.8), (x - 1.6, y - 8.8), (x - 1.0, y - 7.4)]), fill=B.ramp(BRIGHT_IRON, 0.05))
    d.polygon(sc([(x - 3.4, y - 10.6), (x + 2.8, y - 10.6), (x + 5.2, y - 10.0), (x + 2.6, y - 8.4), (x - 3.0, y - 8.4)]), fill=B.ramp(BRIGHT_IRON, 0.3))
    d.line(sc([(x - 3.4, y - 10.4), (x + 2.8, y - 10.4), (x + 4.8, y - 10.0)]), fill=B.ramp(BRIGHT_IRON, 1.0), width=width(0.8))


def smithy_inside(d, rnd, wood, flicker=None):
    """The smith's workplace: the quench tub and the anvil, seen past the keeper
    through the side, and the forge (its fire `flicker`'s frame, see forge)."""
    x, y = gp(8.6, 24.0)
    barrel(d, x, y, wood)
    d.ellipse(((x - 2.4) * P.S, (y - 7.8) * P.S, (x + 2.4) * P.S, (y - 6.2) * P.S), fill=B.ramp(STONEWARE, 0.75))
    x, y = gp(17.5, 19.0)
    anvil(d, x, y)
    forge(d, rnd, flicker)


def smithy_goods(d):
    """The smith's wares on the side counter: a keg of nails, a skillet stood on
    edge, horseshoes, a hammer. The long counter's far end is kept low, under
    the forge's fire: a hammer and a shoe."""
    x, y = gp(UW - 0.6, 3.0, COUNTER)
    d.rectangle(((x - 1.9) * P.S, (y - 3.8) * P.S, (x + 1.9) * P.S, y * P.S), fill=B.ramp(F.WOOD, 0.5))
    d.ellipse(((x - 1.9) * P.S, (y - 4.8) * P.S, (x + 1.9) * P.S, (y - 2.9) * P.S), fill=B.ramp(BRIGHT_IRON, 0.6))
    for dx in (-0.9, 0.2, 1.1):
        d.line(sc([(x + dx, y - 3.6), (x + dx + 0.5, y - 4.9)]), fill=B.ramp(BRIGHT_IRON, 1.0), width=width(0.4))
    x, y = gp(UW - 0.6, 7.0, COUNTER)
    d.ellipse(((x - 2.1) * P.S, (y - 4.2) * P.S, (x + 2.1) * P.S, y * P.S), fill=B.ramp(BRIGHT_IRON, 0.1))
    d.ellipse(((x - 1.5) * P.S, (y - 3.6) * P.S, (x + 1.5) * P.S, (y - 0.6) * P.S), fill=B.ramp(BRIGHT_IRON, 0.4))
    d.line(sc([(x + 1.2, y - 3.4), (x + 3.0, y - 6.6)]), fill=B.ramp(BRIGHT_IRON, 0.2), width=width(0.8))
    x, y = gp(UW - 0.6, 11.6, COUNTER)
    for k in range(2):
        horseshoe(d, x - 0.8 + 1.8 * k, y - 3.6 + 0.4 * k, 1.4, 0.95 - 0.2 * k)
    for u, v in ((2.6, 0.2), (6.4, 0.2)):
        x, y = gp(u, v, COUNTER)
        if u < 5:
            d.line(sc([(x - 1.6, y - 0.4), (x + 2.2, y + 1.4)]), fill=B.ramp(F.WOOD, 0.85), width=width(0.7))
            d.rectangle(((x - 2.4) * P.S, (y - 1.4) * P.S, (x - 0.8) * P.S, (y + 0.6) * P.S), fill=B.ramp(BRIGHT_IRON, 0.5))
        else:
            horseshoe(d, x, y - 1.2, 1.2, 0.9)


def smithy_hangings(d):
    """Horseshoes hung under the eave over the side counter."""
    for v, drop in ((4.6, 1.0), (8.2, 2.2), (11.8, 1.0)):
        x, y = gp(UW - 0.6, v, H - 1.0)
        d.line(sc([(x, y), (x, y + drop)]), fill=B.ramp(ONION, 0.35), width=width(0.4))
        horseshoe(d, x, y + drop, 1.6, 0.9)


# ---------------------------------------------------------------- the front

def outside(d, sd, kind, wood, trade=""):
    """What stands outside the far end, each booth its own: a barrel; a crate with
    a sack on it; a big redware crock with a broom leaning by it; at a smithy, a
    cartwheel waiting for its iron tyre."""
    x, y = gp(-4.6, -1.6)
    sd.ellipse(((x - 2) * P.S, (y - 1) * P.S, (x + 6) * P.S, (y + 2) * P.S), fill=255)
    if trade == "smithy":
        cx, cy, rx, ry = x + 0.6, y - 5.0, 4.2, 5.0
        for dx, tone in ((0.9, 0.0), (0.0, 0.55)):
            d.ellipse(((cx + dx - rx) * P.S, (cy - ry) * P.S, (cx + dx + rx) * P.S, (cy + ry) * P.S), outline=B.ramp(BREAD, tone), width=width(1.5))
        for k in range(6):
            w = math.pi * k / 3 + 0.25
            d.line(sc([(cx, cy), (cx + (rx - 0.8) * math.cos(w), cy + (ry - 0.8) * math.sin(w))]), fill=B.ramp(BREAD, 0.4), width=width(0.9))
        d.ellipse(((cx - 1.3) * P.S, (cy - 1.4) * P.S, (cx + 1.3) * P.S, (cy + 1.4) * P.S), fill=B.ramp(BREAD, 0.3))
    elif kind == "wood":
        barrel(d, x, y, wood)
    elif kind == "tiled":
        d.polygon(sc([(x - 3.0, y - 4.6), (x + 2.9, y - 4.9), (x + 3.0, y), (x - 2.9, y + 0.2)]), fill=B.ramp(wood, 0.5))
        for h in (1.5, 3.2):
            d.line(sc([(x - 2.9, y - h), (x + 2.9, y - h - 0.2)]), fill=B.ramp(wood, 0.1), width=width(0.5))
        d.line(sc([(x - 2.6, y - 4.5), (x - 2.6, y)]), fill=B.ramp(wood, 0.85), width=width(0.7))
        sack(d, x + 0.2, y - 4.4, 0.4)
    else:
        d.line(sc([(x + 2.4, y - 0.3), (x + 0.8, y - 14.0)]), fill=B.ramp(wood, 0.9), width=width(0.6))
        d.polygon(sc([(x + 1.5, y - 4.4), (x + 2.9, y - 4.2), (x + 3.2, y), (x + 1.2, y - 0.1)]), fill=B.ramp(ONION, 0.45))
        jar(d, x - 0.8, y, SPANISH, 0.45, w=2.0, h=6.0)


def brace(d, a, b, wood, tone):
    d.line(sc([a, b]), fill=B.ramp(wood, tone - 0.22), width=width(1.5))
    d.line(sc([(a[0] - 0.2, a[1] - 0.35), (b[0] - 0.2, b[1] - 0.35)]), fill=B.ramp(wood, tone + 0.1), width=width(0.7))


def front(kind, closed, rnd, d, sd, cond=SOUND, trade=""):
    """What stands in front of the keeper: the left, near and middle posts,
    the counters (boards up to COUNTER) with their wear, goods heaped at both
    ends clear of the keeper and a cloth under them, bundles hung under the
    front eave clear of the keeper's head, the roof; something outside the far
    end. Closed: shutters from the counters to the eaves, no goods. The side's
    boarded half is the back picture's: left empty here."""
    wood = WOODS[kind]
    face = SPANISH if kind == "fancy" else wood
    outside(d, sd, kind, wood, trade)
    post(d, 0, 0, wood, 0.55, lean=-0.5 if cond == BAD else 0.3, cond=cond)
    boards(d, gp(0, 0), gp(UW, 0), 0, COUNTER, face, 0.6, 9, rnd, cond=cond)
    boards(d, gp(UW, 0), gp(UW, SIDE), 0, COUNTER, face, 0.36, 6, rnd, cond=cond)
    if kind == "fancy" and cond:
        # The red paint wears off the boards in a few patches, where hands and
        # knees rub.
        rub = random.Random(KINDS[kind] + 85)
        for _ in range(2 + 2 * cond):
            c, ch = rub.uniform(0.12, 0.88), rub.uniform(4.0, 8.0)
            for _ in range(5):
                p = lerp(gp(0, 0), gp(UW, 0), c + rub.gauss(0, 0.02))
                h, r = ch + rub.gauss(0, 0.8), rub.uniform(0.6, 1.3)
                d.ellipse(((p[0] - r) * P.S, (p[1] - h - r * 0.8) * P.S, (p[0] + r) * P.S, (p[1] - h + r * 0.8) * P.S), fill=B.ramp(wood, rub.uniform(0.22, 0.4)))
    wear(d, random.Random(KINDS[kind] + 80), face, cond)
    if closed:
        # Shutters let down over both counters, up to the eaves.
        shutter(d, gp(0, 0), gp(UW, 0), wood, 0.56, random.Random(KINDS[kind] + 81), cond)
        shutter(d, gp(UW, 0), gp(UW, SIDE), wood, 0.33, random.Random(KINDS[kind] + 82), cond)
    counter_top(d, "left", wood, cond)
    counter_top(d, "right", wood, cond)
    if not closed:
        if trade == "smithy":
            smithy_goods(d)
        else:
            counter_goods(d, random.Random(KINDS[kind] + 83), kind)
    post(d, UW, SIDE, wood, 0.48, lean=0.4, cond=cond)
    post(d, UW, 0, wood, 0.58, lean=0.5, cond=cond)
    if not closed:
        # Knee braces under the eaves, clear of the keeper and the door.
        x, y = gp(0, 0, H - 9.0)
        brace(d, (x + 1.2, y), gp(5.6, 0, H - 1.2), wood, 0.5)
        x, y = gp(UW, 0, H - 9.0)
        brace(d, (x + 1.4, y), gp(UW, 6.0, H - 1.2), wood, 0.36)
        if trade == "smithy":
            smithy_hangings(d)
        else:
            front_hangings(d, random.Random(KINDS[kind] + 84), kind)
    roof(d, kind, random.Random(KINDS[kind] + 60), cond)
    if trade == "smithy":
        chimney(d, kind, random.Random(KINDS[kind] + 86))


def shutter(d, a, b, wood, tone, rnd, cond=SOUND):
    """A shutter over a counter, from ground points a to b, COUNTER to H: uneven
    boards with dark gaps between them, two battens across them near its ends,
    an iron strap hinge on each at the top. It hangs a little off level, more as
    it wears; the dark behind it always shows through, never the street."""
    d.polygon(sc([(a[0], a[1] - COUNTER), (b[0], b[1] - COUNTER), (b[0], b[1] - H), (a[0], a[1] - H)]), fill=B.ramp(wood, 0.0))
    drop = 0.5 + 0.9 * cond
    a2, b2 = (a[0], a[1] + 0.0), (b[0], b[1] + drop)
    boards(d, a2, b2, COUNTER + drop, H, wood, tone, 6, rnd, horizontal=True, cond=cond, gaps=0.6)
    for t in (0.1 + rnd.uniform(0, 0.04), 0.9 - rnd.uniform(0, 0.04)):
        p = lerp(a2, b2, t)
        k = rnd.uniform(-0.5, 0.5)
        for x0, x1, tn in ((-0.9, 0.9, 0.12), (-0.9, -0.4, 0.3)):
            d.polygon(sc([(p[0] + x0, p[1] - H + 0.8), (p[0] + x1, p[1] - H + 0.8), (p[0] + x1 + k, p[1] - COUNTER - 0.9 - drop),
                          (p[0] + x0 + k, p[1] - COUNTER - 0.9 - drop)]), fill=B.ramp(wood, tone + tn))
        d.rectangle(((p[0] - 1.1) * P.S, (p[1] - H + 2.0) * P.S, (p[0] + 1.1) * P.S, (p[1] - H + 3.0) * P.S), fill=B.ramp(IRON, 0.5))


def counter_goods(d, rnd, kind="wood"):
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
    # Each booth's own goods, so the three are not copies.
    far = {"wood": ("apples", "cheese", "loaf"), "tiled": ("cabbage", "loaf", "eggs"), "fancy": ("cloth", "cheese", "apples")}[kind]
    side = {"wood": ("crock", "eggs", "jug", "sack"), "tiled": ("sack", "crock", "cheese", "cabbage"), "fancy": ("crock", "cloth", "jug", "loaf")}[kind]
    for u, what in zip((3.2, 6.6, 9.2), far):
        x, y = gp(u, 0.9, COUNTER)
        good(d, x, y, what)
    for v, what in zip((2.6, 5.6, 8.6, SIDE - 5.2), side):
        x, y = gp(UW - 0.6, v, COUNTER)
        good(d, x, y, what)


def good(d, x, y, what):
    """One ware standing on a counter at (x, y)."""
    if what == "apples":
        basket(d, x, y)
    elif what == "eggs":
        basket(d, x, y, fruit=LINEN[1:], n=6)
    elif what == "cheese":
        cheese(d, x, y)
    elif what == "loaf":
        loaf(d, x, y, 0.6)
    elif what == "crock":
        jar(d, x, y, GOODS[0:4], 0.7, w=1.6, h=4.0)
    elif what == "jug":
        jar(d, x, y, STONEWARE, 0.65, w=1.2, h=4.4)
    elif what == "sack":
        sack(d, x, y + 0.6)
    elif what == "cabbage":
        for dx, dy in ((-1.4, 0.0), (1.4, -0.1), (0.0, -1.8)):
            d.ellipse(((x + dx - 1.6) * P.S, (y + dy - 2.6) * P.S, (x + dx + 1.6) * P.S, (y + dy + 0.2) * P.S), fill=B.ramp(HERB, 0.5))
            d.ellipse(((x + dx - 1.2) * P.S, (y + dy - 2.4) * P.S, (x + dx + 0.4) * P.S, (y + dy - 0.9) * P.S), fill=B.ramp(HERB, 0.95))
    else:       # folded cloth
        for k, cols in enumerate((SPANISH, LINEN, HERB)):
            d.rectangle(((x - 2.2) * P.S, (y - 1.4 * (k + 1)) * P.S, (x + 2.2) * P.S, (y - 1.4 * k - 0.2) * P.S), fill=B.ramp(cols, 0.65))


def front_hangings(d, rnd, kind="wood"):
    """Bundles hung under the front eave: three along the long face's far
    end and two over the side counter, all clear of the keeper's head."""
    for u, what in zip((2.5, 5.6, 8.7), {"wood": ("herb", "onion", "herb"), "tiled": ("onion", "onion", "herb"), "fancy": ("herb", "herb", "onion")}[kind]):
        x, y = gp(u, 0.6, H - 1.0)
        hang(d, x, y, what, rnd, length=rnd.uniform(4.8, 7.4))
    for v, what in zip((5.0, 9.0, 13.0), {"wood": ("onion", "herb", "herb"), "tiled": ("herb", "onion", "onion"), "fancy": ("herb", "herb", "onion")}[kind]):
        x, y = gp(UW - 0.6, v, H - 1.0)
        hang(d, x, y, what, rnd, length=rnd.uniform(4.2, 6.2))


# ---------------------------------------------------------------- frames

def canvas():
    """A frame's empty paint and shade layers, and their draws."""
    P.use_frame(FW, FH, density=2)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


def paint(kind, layer, seed, cond=SOUND, angle=0, trade="", flicker=None, shape="stall"):
    """One frame, by its LAYERS name and the booth's condition. The back pictures carry the booth's
    ground shadow: in the front one it would fall over the side wall. `angle` is
    how far open the side door stands in them, `flicker` the forge fire's frame
    in a smithy's inside (see forge), `shape` the booth's SHAPES entry."""
    use_shape(shape)
    lay, d, shade, sd = canvas()
    if layer in ("front", "closed"):
        # One seed for both, so nothing but the shutters and goods changes
        # when a stall opens or closes.
        front(kind, layer == "closed", random.Random(KINDS[kind]), d, sd, cond, trade)
        return F.shrink_shaded(lay, shade, palette(kind, layer, trade))
    # The side wall is snapped on its own, so its boards and door are the same
    # pixels open and closed (the inside's palette has the earth floor too).
    ground_shadow(sd)
    wall, wd, wall_shade, _wsd = canvas()
    side_wall(kind, random.Random(KINDS[kind] + 50), wd, cond, angle, layer == "inside")
    if layer == "closed-side":
        return F.shrink_shaded(wall, shade, palette(kind, layer))
    inside(kind, random.Random(seed), d, cond, trade, flicker)
    out = F.shrink_shaded(lay, shade, palette(kind, layer, trade))
    out.alpha_composite(F.shrink_shaded(wall, wall_shade, palette(kind, "closed-side")))
    return out


# ---------------------------------------------------------------- sheets

KINDS = {"wood": 701, "tiled": 711, "fancy": 721}
# The sheet's frames, in order: the open booth's front (state open), the
# closed booth's (closed), the open booth's inside and side wall (open-back),
# the closed booth's side wall (closed-back). Migration LLM-1162 points the
# states at these columns.
LAYERS = ("front", "closed", "inside", "closed-side")


def build_sheet(kind, trade="", shape="stall"):
    """LAYERS across, the booth's condition down (SOUND, WORN, BAD). The state
    rects in the database point at the first row."""
    rows = [[paint(kind, layer, KINDS[kind] + 3 * i, cond, trade=trade, shape=shape) for i, layer in enumerate(LAYERS)] for cond in (SOUND, WORN, BAD)]
    fw, fh = rows[0][0].size
    sheet = Image.new("RGBA", (fw * len(LAYERS), fh * len(rows)), (0, 0, 0, 0))
    for j, frames in enumerate(rows):
        for i, f in enumerate(frames):
            sheet.paste(f, (i * fw, j * fh))
    return sheet


# The side door standing open (LLM-1189): the part of a back picture it changes,
# pack px of the frame, by shape. The client (stall_doors.gd) draws it over that
# picture while the keeper comes or goes.
DOOR_BOXES = {"stall": (56, 42, 72, 90), "smithy": SMITHY_DOOR_BOX}


@functools.lru_cache(maxsize=None)
def door_frames(kind, cond, trade="", shape="stall"):
    """DOOR_ANGLES with the booth open, then with it shut: (frame, back) each,
    `back` the whole back picture the frame is cut from."""
    out = []
    for layer in ("inside", "closed-side"):
        for angle in DOOR_ANGLES:
            back = paint(kind, layer, KINDS[kind] + 3 * LAYERS.index(layer), cond, angle, trade, shape=shape)
            out.append((back.crop(tuple(v * 2 for v in DOOR_BOXES[shape])), back))
    return out


def build_door_sheet(kind, trade="", shape="stall"):
    """door_frames across, the booth's condition down, as build_sheet."""
    rows = [[f for f, _ in door_frames(kind, cond, trade, shape)] for cond in (SOUND, WORN, BAD)]
    fw, fh = rows[0][0].size
    sheet = Image.new("RGBA", (fw * len(rows[0]), fh * len(rows)), (0, 0, 0, 0))
    for j, frames in enumerate(rows):
        for i, f in enumerate(frames):
            sheet.paste(f, (i * fw, j * fh))
    return sheet


# A stall is dressed as a market's, or for a trade of its own: the client takes
# stall-<kind>-<trade>.png for a placed stall tagged with the trade
# (Catalog.placed_look), as its close-up does. The Smithy object (LLM-1264) has
# its own sheets, smithy.png and the rest: the wood booth as a smithy, turned.
TRADES = ("", "smithy")
LOOKS = {"stall-" + "-".join(filter(None, (k, t))): (k, t, "stall") for k in KINDS for t in TRADES}
LOOKS["smithy"] = ("wood", "smithy", "smithy")


def part(name, what):
    """The sheet of a look's door or fire: stall-door-wood for stall-wood,
    smithy-door for smithy."""
    return "stall-%s-%s" % (what, name[len("stall-"):]) if name.startswith("stall-") else "%s-%s" % (name, what)


SHEETS = {n: (lambda look=look: build_sheet(*look)) for n, look in LOOKS.items()}
DOOR_SHEETS = {part(n, "door"): (lambda look=look: build_door_sheet(*look)) for n, look in LOOKS.items()}


# The smithy's forge fire moving (LLM-1247): FIRE_FRAMES pictures of the forge's
# mouth, cut from the open inside at FIRE_BOX (pack px of the frame). The
# inside is the same there in every condition of wear, so one row serves them
# all. The client (forge_fire.gd) draws them over the inside in turn while the
# stall is open.
FIRE_BOXES = {"stall": (15, 48, 25, 66), "smithy": SMITHY_FIRE_BOX}
FIRE_FRAMES = 6


@functools.lru_cache(maxsize=None)
def fire_frames(kind, shape="stall"):
    """FIRE_FRAMES whole inside pictures of a smithy, each with its own fire."""
    seed = KINDS[kind] + 3 * LAYERS.index("inside")
    return tuple(paint(kind, "inside", seed, trade="smithy", flicker=random.Random(900 + i), shape=shape) for i in range(FIRE_FRAMES))


def build_fire_sheet(kind, shape="stall"):
    """fire_frames cut to the shape's FIRE_BOXES, across."""
    box = tuple(v * 2 for v in FIRE_BOXES[shape])
    frames = [f.crop(box) for f in fire_frames(kind, shape)]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


FIRE_SHEETS = {part(n, "fire"): (lambda kind=kind, shape=shape: build_fire_sheet(kind, shape)) for n, (kind, trade, shape) in LOOKS.items() if trade == "smithy"}

# The keeper's window, in pack px of the frame: what shows of the keeper
# standing on the stand tile (feet at KEEPER_FEET), from the top of the head
# (31 pack px above the feet; a tall hat's crown may tuck under the eave)
# down to the long counter's top, between the posts. It must be empty in the
# open front (the keeper shows there) and covered in the closed booth (the
# shutters are up). The inside is drawn under the keeper and may cover it.
KEEPER_WINDOW = (26, 53, 37, 69)


# A person at the door (feet at pack (64, 84), the door tile's centre), from
# the top of the head down, right of the middle post. Empty in both fronts, so
# they are drawn whole against the door; covered in both backs.
DOOR_WINDOW = (59, 53, 72, 80)

# The windows by shape, in pack px of its frame. The Smithy's are the stall's
# moved by its margin; its door window is a pixel narrower each way, as its door
# wall is turned more steeply and ends sooner behind them.
WINDOWS = {
    "stall": (KEEPER_WINDOW, DOOR_WINDOW),
    "smithy": ((KEEPER_WINDOW[0] + SMITHY_MARGIN, KEEPER_WINDOW[1], KEEPER_WINDOW[2] + SMITHY_MARGIN, KEEPER_WINDOW[3]),
               (DOOR_WINDOW[0] + SMITHY_MARGIN, DOOR_WINDOW[1], DOOR_WINDOW[2] - 2 + SMITHY_MARGIN, DOOR_WINDOW[3] - 1)),
}


# The Smithy's catalog anchor, frame px: the stall's anchor tile centre, moved by
# the margin (migration LLM-1264-smithy-object).
SMITHY_ANCHOR_PX = (64 + 2 * SMITHY_MARGIN, 200)
SMITHY_MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1264-smithy-object_up.sql")
CLIENT = os.path.join(B.ROOT, "client", "scripts")


def smithy_flue():
    """The middle of the Smithy's chimney top from its anchor, world px."""
    was = use_shape("smithy")
    rim = chimney_rim()
    use_shape(was)
    x, y = sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4
    return (round(x * 2 - SMITHY_ANCHOR_PX[0]), round(y * 2 - SMITHY_ANCHOR_PX[1]))


def smithy_client():
    """What the client must say about the Smithy's art, by script: where its
    door, fire, smoke and lantern are."""
    import stall_glow       # it imports this module: imported here, when both are loaded
    ax, ay = SMITHY_ANCHOR_PX
    door, fire = SMITHY_DOOR_BOX, SMITHY_FIRE_BOX
    _name, (left, top), (lx, ly) = stall_glow.LIGHTS["smithy"]
    # The lantern's picture is 16 x 20 world px, hung by its middle top (stall_lamp.gd).
    return {
        "stall_doors.gd": ["Vector2(%d, %d), Vector2(%d, %d)" % (door[0] * 2, door[1] * 2, (door[2] - door[0]) * 2, (door[3] - door[1]) * 2)],
        "forge_fire.gd": ["SMITHY_AT := Vector2(%d.0, %d.0)" % (fire[0] * 2 - ax, fire[1] * 2 - ay)],
        "chimney_smoke.gd": ["SMITHY_FLUE := Vector2(%d, %d)" % smithy_flue()],
        "stall_lamp.gd": ["SMITHY_LANTERN_AT := Vector2(%d.0, %d.0)" % (lx * 2 - ax - 8, ly * 2 - ay - 10),
                          "SMITHY_GLOW_AT := Vector2(%d.0, %d.0)" % (left * 2 - ax, top * 2 - ay)],
    }


def check_smithy_client():
    """The client draws the Smithy's door, fire, smoke and lantern where its art
    has them, and the migration anchors it where the art is painted round."""
    ok = True
    for script, consts in smithy_client().items():
        text = open(os.path.join(CLIENT, script), encoding="utf-8").read()
        for const in consts:
            if const not in text:
                print("%s: no %s" % (script, const))
                ok = False
    fw = SHAPES["smithy"]["FW"] * 2
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (SMITHY_ANCHOR_PX[0], fw, SMITHY_ANCHOR_PX[1], FH * 2)
    text = open(SMITHY_MIGRATION, encoding="utf-8").read()
    if "smithy_png CONSTANT text := 'res://assets/structures/smithy.png';" not in text:
        print("migration: the Smithy's sheet is not smithy.png")
        ok = False
    if text.count(anchor) != 2:
        print("migration: the Smithy's anchor is not %s in both the insert and the check" % anchor)
        ok = False
    for i, state in enumerate(("open", "closed", "open-back", "closed-back")):
        row = "('%s', smithy_png, %d, 0, %d, %d, 1, 0::double precision)" % (state, i * fw, fw, FH * 2)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    return ok


def window_alpha(frame, window=KEEPER_WINDOW):
    x0, y0, x1, y1 = (v * 2 for v in window)
    px = frame.load()
    return [px[x, y][3] for y in range(y0, y1) for x in range(x0, x1)]


def check(out_dir):
    """Each sheet is exactly what this script paints now, four frames of
    160x240; an open door changes nothing outside its own frame; no frame has art on its outer rows or columns; the keeper's
    window is empty in the open front and covered in the closed front and the
    inside; the door's window is empty in both fronts and covered in both
    backs."""
    ok = True
    for name, build in SHEETS.items():
        shape = LOOKS[name][2]
        fw = SHAPES[shape]["FW"]
        keeper_window, door_window = WINDOWS[shape]
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun stalls.py)" % name)
            ok = False
            continue
        if sheet.size != (fw * 2 * len(LAYERS), FH * 2 * 3):
            print("%s: sheet %dx%d is not three rows of %d %dx%d frames" % (name, sheet.width, sheet.height, len(LAYERS), fw * 2, FH * 2))
            ok = False
            continue
        for j, i, label in [(j, i, "%s" % l) for j in range(3) for i, l in enumerate(LAYERS)]:
            frame = sheet.crop((i * fw * 2, j * FH * 2, (i + 1) * fw * 2, (j + 1) * FH * 2))
            if any(F.edges_touched(frame)):
                print("%s %s: art on the frame edge" % (name, label))
                ok = False
            for what, window, empty, covered in (
                    ("keeper's", keeper_window, ("front",), ("closed", "inside")),
                    ("door's", door_window, ("front", "closed"), ("inside", "closed-side"))):
                alpha = window_alpha(frame, window)
                if label in empty and any(alpha):
                    print("%s %s: %d pixels of art in the %s window" % (name, label, sum(1 for a in alpha if a), what))
                    ok = False
                if label in covered and not all(a == 255 for a in alpha):
                    print("%s %s: the %s window is not fully covered (%d px)" % (name, label, what, sum(1 for a in alpha if a != 255)))
                    ok = False
    for name, build in DOOR_SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun stalls.py)" % name)
            ok = False
    for name, (kind, trade, shape) in LOOKS.items():
        box = tuple(v * 2 for v in DOOR_BOXES[shape])
        for cond in (SOUND, WORN, BAD):
            for k, (_frame, back) in enumerate(door_frames(kind, cond, trade, shape)):
                layer = ("inside", "closed-side")[k // len(DOOR_ANGLES)]
                shut = paint(kind, layer, KINDS[kind] + 3 * LAYERS.index(layer), cond, trade=trade, shape=shape)
                back = back.copy()
                for img in (back, shut):
                    img.paste((0, 0, 0, 0), box)
                if back.tobytes() != shut.tobytes():
                    print("%s: its open door changes the %s picture outside its door box" % (name, layer))
                    ok = False
    for name, build in FIRE_SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun stalls.py)" % name)
            ok = False
    for name, (kind, trade, shape) in LOOKS.items():
        if trade != "smithy":
            continue
        box = tuple(v * 2 for v in FIRE_BOXES[shape])
        seed = KINDS[kind] + 3 * LAYERS.index("inside")
        rows = [paint(kind, "inside", seed, cond, trade="smithy", shape=shape) for cond in (SOUND, WORN, BAD)]
        if any(r.crop(box).tobytes() != rows[0].crop(box).tobytes() for r in rows):
            print("%s: the inside differs in its fire box from one condition to another" % name)
            ok = False
        still = rows[0].copy()
        still.paste((0, 0, 0, 0), box)
        for frame in fire_frames(kind, shape):
            frame = frame.copy()
            frame.paste((0, 0, 0, 0), box)
            if frame.tobytes() != still.tobytes():
                print("%s: a fire frame changes the inside outside its fire box" % name)
                ok = False
    return check_smithy_client() and ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's market stalls.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, build in list(SHEETS.items()) + list(DOOR_SHEETS.items()) + list(FIRE_SHEETS.items()):
        build().save(os.path.join(args.out, name + ".png"))
        print("painted", name)


if __name__ == "__main__":
    main()
