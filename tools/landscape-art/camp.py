"""Paints salem's camp (LLM-968): the player's pitched camp (Tent, Camp Fire,
Camp Stool, Camp Woodpile) and the scenery set. Every pixel is drawn here,
no pack art.

    python tools/landscape-art/camp.py
    python tools/landscape-art/camp.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/camp.py --check     # margins, sizes, a fresh paint

Drawn at twice the pack art's size and shown at render_scale 1 (the same
size in the world, twice the detail).

THE TENT (tent.png: closed, open, packed; 128x128 frames, anchor 0.5/0.85
as the pack art). A linen wedge tent seen corner-on like the buildings: the
ridge runs back up-right, the entrance gable faces down-left, onto the
anchor tile, which is the tent's door (the engine walks the owner to it and
the camp layout puts the player's stand tile in front of it, camp.go). The
canvas hangs from two leaning poles and is held down by its stakes, so
nothing in it is straight (Jeff, 2026-12-04: the first one was "a bit
geometric and has no detail"): folds fan out from each point it is pulled
from, strips of cloth are sewn together, two patches, a damp hem. A pack and a
kettle stand left of the door, on tiles the tent's footprint blocks. Closed,
the flaps are laced; open (someone inside and awake), one is tied back on the
dark inside and the end of a bedroll. Packed (the bundle on the ground while
the camp goes up or comes down) is the canvas rolled and roped, the poles
beside it, on the anchor.

THE LANTERN (tent-lantern.png: one 16x20 frame) hangs on the hook at the
tent's front pole while its owner's own lantern burns there. The client
draws it and its light (client/scripts/lantern_lights.gd); the tent's art has
only the empty hook.

THE FIRE (camp-fire.png: unlit, burning x4, dying x4, ashes; 64x64 frames,
anchor 0.5/0.85): split logs laid in a ring of fieldstones. Burning: flames
over the logs with sparks rising; dying (the clock runs burning -> dying ->
ashes, camp.go UpdateCampFires): no flame, embers glowing, smoke curling up;
ashes: grey ash and charred ends in the ring.

THE SMALL THINGS (camp-small.png: stool, woodpile, sack; 32x32 frames) and
THE GEAR (camp-gear.png: bedroll rolled, bedroll laid out, spit with a fowl,
bare spit, tripod with kettle; 64x64 frames), anchor 0.5/0.85 as the pack
art: a three-legged stool, split firewood stacked three and two, a hemp
sack tied at the neck, a wool blanket rolled and strapped or laid out with
its roll for a pillow, two forked sticks with a spit and its crank, three
poles lashed over an iron kettle on a chain.

The scenery pieces share these sheets: Tent (Open) and Tent (Closed) the
tent's frames, Campfire the fire's (burning, unlit), Camp Firewood the
woodpile.

From period accounts of soldiers' and travellers' camps: linen or duck
wedge tents on wooden poles and stakes, fires in a ring of stones.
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
import lamps as LP

OUT_DIR = B.OUT_DIR
DENSITY = 2

WOOD = F.WOOD
CUT = F.CUT
STONE = F.STONE
LINEN = ["4e4636", "6a604c", "877c64", "a49880", "bfb49a", "d6ccb2", "e8e0c8"]
ROPE = ["4a3a22", "6e5a38", "94804e", "b8a46c"]
DARK = ["0e0c0a", "1a1612", "262018"]
MUD = ["4a3a28", "5e4a32", "74603f"]
INDIGO = ["2c3846", "40505e", "586a78", "72848e"]
MADDER = ["4a1c16", "6e2c20", "8e4030", "ac5c44"]
HORN = ["7a6238", "a88444", "dca850", "ffdc80"]
FIRE = LP.FIRE
EMBER = ["3a1206", "6a1e08", "a8320a", "e0601a"]
ASH = ["2a2724", "403c38", "5a5550", "77716a", "948e86", "b2aca2"]
SMOKE = ["5e5a56", "7a7670", "96928c", "b2aea8"]


def scaled(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


def new_layers():
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


# ---------------------------------------------------------------- the tent

# The angled view's ground axes, as the stalls: A runs from the near corner
# to the left one, BV from the near corner to the right one (pack px each).
A = (-1.0, -0.86)
BV = (1.0, -0.46)
NEAR = (37.0, 60.0)      # the tent's near ground corner, in the 64x64 frame
TW, TD = 22.0, 19.0      # across the gable (along A), along the ridge (BV)
RIDGE = 26.0             # ridge height


def tp(u, v, h=0.0):
    """A point of the tent: u across the entrance gable from the left corner
    (0) to the near one (TW), v back along the ridge from the front (0) to
    the back (TD), lifted h."""
    du = TW - u
    return (NEAR[0] + du * A[0] + v * BV[0], NEAR[1] + du * A[1] + v * BV[1] - h)


def stake(d, p, lean=0.6):
    """A wooden stake driven at ground point p, leaning back a little."""
    S = P.S
    x, y = p
    d.polygon(scaled([(x - 0.5, y), (x + 0.5, y), (x + 0.5 + lean, y - 2.6), (x - 0.3 + lean, y - 2.8)]),
              fill=B.ramp(WOOD, 0.55))
    d.line(scaled([(x - 0.5, y), (x - 0.3 + lean, y - 2.8)]), fill=B.ramp(WOOD, 0.75), width=max(1, int(0.3 * S)))


def tent_shadow(sd):
    g = [tp(0, 0), tp(TW, 0), tp(TW, TD), tp(0, TD)]
    sd.polygon(scaled([(x + 6.0, y + 1.6) for x, y in g]), fill=255)


# The canvas hangs from the two pole tops and is held down by its stakes, so
# nothing in it is straight: the ridge dips, the slopes' edges draw in, and
# the hem lifts between the stakes.
RIDGE_DIP = 1.9
HEM_LIFT = 1.5
DRAW_IN = 1.3


# The lantern's top, hanging on its hook, and the top left of the lantern's own
# frame (both in the tent's frame).
HOOK = (21.0, 26.5)
LANTERN_AT = (17.0, 24.0)


def slope(t, h):
    """A point of the canvas slope facing us: t along the ridge from the front
    (0) to the back (1), h down from the ridge (0) to the hem (1)."""
    front, back = tp(TW / 2, 0, RIDGE), tp(TW / 2, TD, RIDGE)
    top, hem = lerp(front, back, t), lerp(tp(TW, 0), tp(TW, TD), t)
    top = (top[0], top[1] + RIDGE_DIP * math.sin(math.pi * t))
    hem = (hem[0], hem[1] - HEM_LIFT * abs(math.sin(2 * math.pi * t)))     # a stake at each end and one midway
    x, y = lerp(top, hem, h)
    pull = DRAW_IN * math.sin(math.pi * h) * (1 - 2 * t)
    return x + pull * 0.9, y - pull * 0.4


def gable(u, h):
    """A point of the entrance gable: u across from the left corner (0) to the
    near one (1), h down from the peak (0) to the hem (1)."""
    front, left = tp(TW / 2, 0, RIDGE), tp(0, 0)
    x, y = lerp(front, left, h)
    a = (x + DRAW_IN * 0.8 * math.sin(math.pi * h), y + 0.3 * math.sin(math.pi * h))
    p = lerp(a, slope(0, h), u)
    return p[0], p[1] - 0.9 * h ** 4 * abs(math.sin(2 * math.pi * u))


def folds(x, y, pulls):
    """Light and dark folds at (x, y), fanning out from each point the canvas
    is pulled from: (px, py, number of folds, depth, reach)."""
    v = 0.0
    for px, py, n, depth, reach in pulls:
        r = math.hypot(x - px, y - py)
        v += depth * math.cos(n * math.atan2(y - py, x - px) + px) * math.exp(-r / reach) * min(1.0, r / 2.5)
    return v


def drape(d, point, tone, cols=LINEN, span=(0.0, 1.0, 0.0, 1.0), n=44):
    """Fills a piece of canvas in small patches, each its own tone(a, b)."""
    a0, a1, b0, b1 = span
    for i in range(n):
        for j in range(n):
            qa, qb = [a0 + (a1 - a0) * k / n for k in (i, i + 1.15)], [b0 + (b1 - b0) * k / n for k in (j, j + 1.15)]
            qa, qb = [min(q, a1) for q in qa], [min(q, b1) for q in qb]
            quad = [point(qa[0], qb[0]), point(qa[1], qb[0]), point(qa[1], qb[1]), point(qa[0], qb[1])]
            d.polygon(scaled(quad), fill=B.ramp(cols, tone((qa[0] + qa[1]) / 2, (qb[0] + qb[1]) / 2)))


def slope_tone(t, h):
    x, y = t * 21, h * 36
    v = folds(x, y, ((0, 0, 9, 0.20, 13), (21, 0, 9, 0.18, 13), (0, 36, 10, 0.24, 11), (10.5, 36, 11, 0.24, 10), (21, 36, 10, 0.2, 11)))
    return 0.56 + 0.17 * (1 - h) ** 3 - 0.07 * t - 0.05 * h + v


def gable_tone(u, h):
    x, y = (u - 0.5) * 26 * h, h * 26
    v = folds(x, y, ((0, 0, 12, 0.16, 12), (-13, 26, 9, 0.2, 10), (13, 26, 9, 0.2, 10)))
    return 0.76 - 0.08 * u + v


def seam(d, point, a, b, tone):
    """A sewn seam from a to b on the canvas: a dark line with a lit edge."""
    pts = [point(*lerp(a, b, k / 12)) for k in range(13)]
    d.line(scaled(pts), fill=B.ramp(LINEN, tone - 0.24), width=max(1, int(0.5 * P.S)))
    d.line(scaled([(x - 0.45, y) for x, y in pts]), fill=B.ramp(LINEN, tone + 0.16), width=max(1, int(0.4 * P.S)))


def patch(d, point, corners, cols, tone):
    """A patch of other cloth sewn on, its stitches showing round the edge."""
    d.polygon(scaled([point(*c) for c in corners]), fill=B.ramp(cols, tone))
    for a, b in zip(corners, corners[1:] + corners[:1]):
        for k in range(4):
            p, q = point(*lerp(a, b, (k + 0.2) / 4)), point(*lerp(a, b, (k + 0.65) / 4))
            d.line(scaled([p, q]), fill=B.ramp(LINEN, 0.97), width=max(1, int(0.5 * P.S)))


def grime(d, rnd, point, span):
    """Damp and mud drawn up into the canvas from the ground: an uneven
    tidemark along the hem, with a few splashes above it."""
    a0, a1 = span
    n = max(3, int((a1 - a0) * 24))
    rise = [rnd.uniform(0.025, 0.075) for _ in range(n + 1)]
    for k, up in enumerate(rise[:-1]):
        q0, q1 = a0 + (a1 - a0) * k / n, a0 + (a1 - a0) * (k + 1) / n
        for grow, tone in ((1.0, 0.95), (0.45, 0.45)):
            d.polygon(scaled([point(q0, 1 - up * grow), point(q1, 1 - rise[k + 1] * grow), point(q1, 1.0), point(q0, 1.0)]),
                      fill=B.ramp(MUD, tone))
    for _ in range(int((a1 - a0) * 9)):
        x, y = point(rnd.uniform(a0, a1), 1 - rnd.uniform(0.08, 0.17))
        d.ellipse(((x - 0.35) * P.S, (y - 0.3) * P.S, (x + 0.35) * P.S, (y + 0.3) * P.S), fill=B.ramp(MUD, 0.95))


def lantern(d, x, y):
    """A small tin lantern with horn panes in a dark iron frame, hanging at
    (x, y)."""
    S = P.S
    d.line(scaled([(x, y - 1.6), (x, y)]), fill=B.ramp(IRON, 0.3), width=max(1, int(0.5 * S)))
    d.polygon(scaled([(x - 1.9, y + 1.5), (x + 1.9, y + 1.5), (x + 0.5, y - 0.2), (x - 0.5, y - 0.2)]), fill=B.ramp(IRON, 0.35))
    d.rectangle(((x - 2.0) * S, (y + 1.3) * S, (x + 2.0) * S, (y + 5.4) * S), fill=B.ramp(IRON, 0.1))
    d.rectangle(((x - 1.1) * S, (y + 1.9) * S, (x + 1.1) * S, (y + 4.6) * S), fill=B.ramp(HORN, 0.97))


def paint_lantern():
    """The player's lantern as it hangs on the tent's hook (tent-lantern.png).
    The client puts it there, with its light, while the player's own lantern
    burns (client/scripts/lantern_lights.gd HUNG_ART_AT: this frame's top left
    from the tent's anchor)."""
    P.use_frame(8, 10, density=DENSITY)
    lay, d, shade, _ = new_layers()
    lantern(d, HOOK[0] - LANTERN_AT[0], HOOK[1] - LANTERN_AT[1])
    return F.shrink_shaded(lay, shade, HORN + IRON)


def knapsack(d, sd, x, base):
    """A canvas pack sitting on the ground: full at the bottom, a leather flap
    buckled over its front, a grey blanket rolled on top."""
    S = P.S
    sd.ellipse(((x - 2.0) * S, (base - 0.9) * S, (x + 5.0) * S, (base + 0.9) * S), fill=255)
    d.polygon(scaled([(x - 2.3, base - 5.6), (x + 2.3, base - 5.6), (x + 3.0, base - 2.0), (x + 2.7, base - 0.2), (x + 1.8, base + 0.2),
                      (x - 1.9, base + 0.2), (x - 2.9, base - 0.3), (x - 3.1, base - 2.0)]), fill=B.ramp(HEMP, 0.42))
    d.line(scaled([(x - 2.3, base - 2.4), (x - 2.2, base - 0.7)]), fill=B.ramp(HEMP, 0.8), width=max(1, int(0.8 * S)))
    d.polygon(scaled([(x - 2.4, base - 5.6), (x + 2.4, base - 5.6), (x + 2.6, base - 3.2), (x + 1.4, base - 2.3), (x - 1.4, base - 2.3), (x - 2.7, base - 3.2)]),
              fill=B.ramp(LEATHER, 0.72))
    d.line(scaled([(x, base - 3.2), (x, base - 1.3)]), fill=B.ramp(LEATHER, 0.0), width=max(1, int(0.6 * S)))
    d.rounded_rectangle(((x - 2.8) * S, (base - 7.4) * S, (x + 2.8) * S, (base - 5.2) * S), radius=int(1.0 * S), fill=B.ramp(WOOL, 0.6))
    d.line(scaled([(x - 2.2, base - 6.9), (x + 2.0, base - 6.9)]), fill=B.ramp(WOOL, 0.95), width=max(1, int(0.5 * S)))


def kettle(d, sd, x, base):
    """An iron kettle: a pale rim round its dark mouth, its bail standing up."""
    S = P.S
    sd.ellipse(((x - 1.4) * S, (base - 0.8) * S, (x + 3.8) * S, (base + 0.8) * S), fill=255)
    d.arc(((x - 2.2) * S, (base - 6.4) * S, (x + 2.2) * S, (base - 1.6) * S), 180, 360, fill=B.ramp(IRON, 0.97), width=max(1, int(0.7 * S)))
    d.ellipse(((x - 2.6) * S, (base - 3.9) * S, (x + 2.6) * S, base * S), fill=B.ramp(IRON, 0.35))
    d.ellipse(((x - 2.4) * S, (base - 4.2) * S, (x + 2.4) * S, (base - 2.4) * S), fill=B.ramp(IRON, 0.97))
    d.ellipse(((x - 1.6) * S, (base - 3.7) * S, (x + 1.6) * S, (base - 2.8) * S), fill=B.ramp(IRON, 0.0))
    d.line(scaled([(x - 1.7, base - 1.9), (x - 1.2, base - 1.0)]), fill=B.ramp(IRON, 0.8), width=max(1, int(0.6 * S)))


def guy(d, a, b):
    """A guy rope from a to the stake at b: thick enough to see, lit along
    its top, with its knot at the stake."""
    m = lerp(a, b, 0.5)
    pts = [a, (m[0], m[1] + 0.7), b]
    d.line(scaled([(x + 0.25, y + 0.35) for x, y in pts]), fill=B.ramp(ROPE, 0.1), width=max(1, int(0.5 * P.S)))
    d.line(scaled(pts), fill=B.ramp(ROPE, 0.85), width=max(1, int(0.6 * P.S)))


def paint_tent(state, seed):
    """state: closed, open or packed."""
    P.use_frame(64, 64, density=DENSITY)
    S = P.S
    lay, d, shade, sd = new_layers()
    rnd = random.Random(seed)
    if state == "packed":
        return paint_packed(lay, d, shade, sd)
    tent_shadow(sd)
    front, back = gable(0, 0), slope(1, 0)
    # Behind the tent: the back guy rope and the poles, whose tops stand
    # clear of the ridge and lean.
    bstake = tp(TW / 2 + 1.5, TD + 7)
    stake(d, bstake)
    guy(d, (back[0], back[1] - 1.0), (bstake[0], bstake[1] - 2.0))
    for (x, y), lean in ((front, -0.7), (back, 0.8)):
        d.line(scaled([(x, y + 1.0), (x + lean, y - 2.8)]), fill=B.ramp(WOOD, 0.4), width=max(1, int(1.1 * S)))
        d.line(scaled([(x - 0.3, y + 1.0), (x + lean - 0.3, y - 2.8)]), fill=B.ramp(WOOD, 0.8), width=max(1, int(0.4 * S)))
    # The slope facing us: strips of canvas sewn together, patched, muddy.
    drape(d, slope, slope_tone)
    seam(d, slope, (0.34, 0.03), (0.32, 0.98), 0.54)
    seam(d, slope, (0.68, 0.03), (0.7, 0.98), 0.5)
    patch(d, slope, [(0.42, 0.50), (0.62, 0.47), (0.64, 0.65), (0.44, 0.68)], INDIGO, 0.6)
    patch(d, slope, [(0.10, 0.72), (0.25, 0.74), (0.24, 0.85), (0.11, 0.84)], HEMP, 0.35)
    grime(d, rnd, slope, (0.0, 1.0))
    # The ridge, worn pale where the canvas lies over the pole's line.
    d.line(scaled([slope(k / 16, 0.0) for k in range(17)]), fill=B.ramp(LINEN, 0.95), width=max(1, int(0.6 * S)))
    # The entrance.
    drape(d, gable, gable_tone)
    if state == "open":
        opening = [gable(0.52, 0.16), gable(0.34, 0.55), gable(0.24, 0.995), gable(0.86, 0.995), gable(0.72, 0.55)]
        d.polygon(scaled(opening), fill=B.ramp(DARK, 0.45))
        # Inside: the end of a bedroll on the ground, catching the light.
        bx, by = gable(0.6, 0.88)
        d.ellipse(((bx - 2.6) * S, (by - 2.4) * S, (bx + 2.6) * S, (by + 1.8) * S), fill=B.ramp(MADDER, 0.35))
        d.arc(((bx - 2.2) * S, (by - 2.0) * S, (bx + 2.2) * S, (by + 1.4) * S), 150, 350, fill=B.ramp(MADDER, 0.98), width=max(1, int(0.8 * S)))
        d.arc(((bx - 1.0) * S, (by - 1.0) * S, (bx + 1.0) * S, (by + 0.5) * S), 0, 220, fill=B.ramp(MADDER, 0.98), width=max(1, int(0.6 * S)))
        # The left flap, gathered and tied back, spilling below its tie.
        tie = gable(0.16, 0.6)
        d.polygon(scaled([gable(0.5, 0.16), gable(0.3, 0.5), (tie[0] + 1.2, tie[1]), gable(0.33, 0.97), gable(0.02, 0.98), (tie[0] - 1.3, tie[1])]),
                  fill=B.ramp(LINEN, 0.82))
        for q in (0.1, 0.19, 0.27):
            d.line(scaled([tie, gable(q, 0.96)]), fill=B.ramp(LINEN, 0.45), width=max(1, int(0.45 * S)))
        d.line(scaled([gable(0.49, 0.2), tie]), fill=B.ramp(LINEN, 0.5), width=max(1, int(0.45 * S)))
        d.line(scaled([(tie[0] - 1.4, tie[1] - 0.3), (tie[0] + 1.4, tie[1] + 0.3)]), fill=B.ramp(ROPE, 0.25), width=max(1, int(0.9 * S)))
    else:
        # The flaps overlap and are laced; the corner of the upper one has
        # worked loose at the foot.
        d.polygon(scaled([gable(0.5, 0.80), gable(0.42, 0.995), gable(0.58, 0.995)]), fill=B.ramp(DARK, 0.7))
        edge = [gable(0.5 + 0.03 * math.sin(k), 0.04 + 0.76 * k / 10) for k in range(11)]
        d.line(scaled(edge), fill=B.ramp(LINEN, 0.2), width=max(1, int(0.7 * S)))
        for k in range(2, 10, 2):
            x, y = edge[k]
            d.line(scaled([(x - 1.2, y - 0.8), (x + 1.2, y + 0.6)]), fill=B.ramp(ROPE, 0.2), width=max(1, int(0.6 * S)))
    for span in ((0.0, 0.3), (0.87, 1.0)) if state == "open" else ((0.0, 0.42), (0.58, 1.0)):
        grime(d, rnd, gable, span)
    d.line(scaled([gable(0, k / 12) for k in range(13)]), fill=B.ramp(LINEN, 0.97), width=max(1, int(0.5 * S)))
    d.line(scaled([slope(0, k / 12) for k in range(13)]), fill=B.ramp(LINEN, 0.3), width=max(1, int(0.5 * S)))
    # The front guy rope, and a stake at each point the hem is held.
    fstake = tp(TW / 2 - 1.0, -7.0)
    guy(d, (front[0] - 0.4, front[1] - 1.5), (fstake[0], fstake[1] - 2.0))
    stake(d, fstake)
    for g, out in ((gable(0, 1), (-1.8, 0.8)), (slope(0, 1), (0.8, 1.6)), (slope(0.5, 1), (1.2, 1.4)), (slope(1, 1), (1.9, 0.4))):
        s = (g[0] + out[0], g[1] + out[1])
        guy(d, g, (s[0], s[1] - 1.6))
        stake(d, s)
    # What the camper has put down beside the door, left of the way in.
    # The hook the lantern hangs on, empty in the art: a wooden arm with a
    # short iron hook under its end.
    d.line(scaled([(front[0] - 0.6, front[1] - 0.8), (HOOK[0] - 0.6, HOOK[1] - 1.9)]), fill=B.ramp(WOOD, 0.25), width=max(1, int(1.0 * S)))
    d.line(scaled([(HOOK[0], HOOK[1] - 1.8), (HOOK[0], HOOK[1] + 0.2), (HOOK[0] - 0.9, HOOK[1] + 0.5), (HOOK[0] - 1.2, HOOK[1] - 0.3)]),
           fill=B.ramp(IRON, 0.1), width=max(1, int(0.6 * S)))
    knapsack(d, sd, 11.5, 50.0)
    kettle(d, sd, 13.5, 56.5)
    return F.shrink_shaded(lay, shade, LINEN + ROPE + WOOD + CUT + DARK + MUD + INDIGO + MADDER + HORN + IRON + LEATHER + HEMP + WOOL)


def paint_packed(lay, d, shade, sd):
    """The struck tent on the anchor: the canvas rolled and tied with rope,
    the two poles and the stakes lying beside it."""
    S = P.S
    cx, base = 32.0, 0.85 * 64
    sd.ellipse(((cx - 7) * S, (base - 1.2) * S, (cx + 10) * S, (base + 1.4) * S), fill=255)
    # The poles first, under the roll.
    for dy, x0, x1 in ((-0.8, cx - 9.0, cx + 8.0), (0.4, cx - 7.0, cx + 9.5)):
        d.line([(x0 * S, (base + dy) * S), (x1 * S, (base + dy - 1.2) * S)], fill=B.ramp(WOOD, 0.55),
               width=max(1, int(0.8 * S)))
    # The roll: a lying cylinder, its round end toward the viewer at the left.
    x0, x1, top = cx - 6.0, cx + 6.0, base - 5.0
    d.rectangle((x0 * S, top * S, x1 * S, (base - 0.5) * S), fill=B.ramp(LINEN, 0.55))
    d.rectangle((x0 * S, top * S, x1 * S, (top + 1.4) * S), fill=B.ramp(LINEN, 0.8))
    d.ellipse(((x0 - 1.6) * S, top * S, (x0 + 1.6) * S, (base - 0.5) * S), fill=B.ramp(LINEN, 0.7))
    d.ellipse(((x0 - 0.8) * S, (top + 1.4) * S, (x0 + 0.8) * S, (base - 2.0) * S), fill=B.ramp(LINEN, 0.45))
    for rx in (x0 + 3.0, x1 - 3.0):
        d.line([(rx * S, top * S), (rx * S, (base - 0.5) * S)], fill=B.ramp(ROPE, 0.45), width=max(1, int(0.6 * S)))
    return F.shrink_shaded(lay, shade, LINEN + ROPE + WOOD + CUT + DARK)


# ---------------------------------------------------------------- the fire

FIRE_FRAMES = 4


def ring(d, rnd, cx, cy, front):
    """The ring of fieldstones: the back half (front=False) or the front
    half, each stone a lumpy lit oval."""
    S = P.S
    n = 11
    for k in range(n):
        a = 2 * math.pi * (k + 0.5) / n
        if (math.sin(a) > 0) != front:
            continue
        x, y = cx + 9.0 * math.cos(a), cy + 4.2 * math.sin(a)
        w, h = rnd.uniform(2.6, 3.4), rnd.uniform(1.8, 2.4)
        tone = 0.45 + 0.15 * (-math.cos(a + 0.8)) + rnd.uniform(-0.08, 0.08)
        d.ellipse(((x - w / 2) * S, (y - h) * S, (x + w / 2) * S, (y + 0.4) * S), fill=B.ramp(STONE, tone))
        d.ellipse(((x - w / 2 + 0.4) * S, (y - h) * S, (x + w / 4) * S, (y - h + 0.9) * S), fill=B.ramp(STONE, tone + 0.25))


def logs(d, cx, cy, charred):
    """Split logs laid across each other in the ring; charred when burnt."""
    S = P.S
    for (x0, y0, x1, y1), tone in (((cx - 6, cy + 0.6, cx + 4, cy - 2.4), 0.55), ((cx - 4, cy - 2.2, cx + 6, cy + 0.8), 0.45),
                                   ((cx - 1, cy + 1.6, cx + 1.4, cy - 4.0), 0.62)):
        cols = ASH if charred else WOOD
        d.line([(x0 * S, y0 * S), (x1 * S, y1 * S)], fill=B.ramp(cols, tone + (0.1 if not charred else -0.2)), width=int(2.0 * S))
        d.line([(x0 * S, (y0 - 0.5) * S), (x1 * S, (y1 - 0.5) * S)], fill=B.ramp(cols, tone + 0.18), width=max(1, int(0.4 * S)))
        if not charred:
            # The split face at each log's near end.
            d.ellipse(((x0 - 0.8) * S, (y0 - 0.8) * S, (x0 + 0.8) * S, (y0 + 0.8) * S), fill=B.ramp(CUT, 0.6))


def paint_fire(state, k, seed):
    """state: unlit, burning, dying or ashes; k the frame for burning and
    dying."""
    P.use_frame(32, 32, density=DENSITY)
    S = P.S
    lay, d, shade, sd = new_layers()
    rnd = random.Random(seed)
    cx, cy = 16.0, 0.85 * 32 - 2.6
    sd.ellipse(((cx - 8) * S, (cy + 1.0) * S, (cx + 12) * S, (cy + 4.4) * S), fill=255)
    ring(d, random.Random(seed), cx, cy, front=False)
    if state == "ashes":
        d.ellipse(((cx - 6.5) * S, (cy - 2.6) * S, (cx + 6.5) * S, (cy + 2.6) * S), fill=B.ramp(ASH, 0.55))
        for _ in range(14):
            x, y = cx + rnd.uniform(-5.5, 5.5), cy + rnd.uniform(-1.8, 1.8)
            d.rectangle(((x - 0.4) * S, (y - 0.3) * S, (x + 0.4) * S, (y + 0.3) * S), fill=B.ramp(ASH, rnd.uniform(0.2, 0.9)))
        for x0, y0, x1, y1 in ((cx - 5, cy + 0.5, cx - 2, cy - 0.8), (cx + 2.5, cy - 1.2, cx + 5.5, cy + 0.4)):
            d.line([(x0 * S, y0 * S), (x1 * S, y1 * S)], fill=B.ramp(ASH, 0.12), width=int(1.3 * S))
    else:
        if state != "unlit":
            d.ellipse(((cx - 6) * S, (cy - 2.4) * S, (cx + 6) * S, (cy + 2.4) * S), fill=B.ramp(ASH, 0.35))
        logs(d, cx, cy, charred=state == "dying")
    ring(d, random.Random(seed), cx, cy, front=True)
    glow = None
    if state in ("burning", "dying"):
        glow = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
        g = ImageDraw.Draw(glow)
        er = random.Random(seed * 7 + k)
        for _ in range(9 if state == "burning" else 6):
            ex, ey = cx + er.uniform(-4.5, 4.5), cy + er.uniform(-1.6, 1.2)
            col = B.ramp(EMBER, er.uniform(0.5, 1.0) if state == "burning" else er.uniform(0.2, 0.7))
            g.rectangle(((ex - 0.45) * S, (ey - 0.45) * S, (ex + 0.45) * S, (ey + 0.45) * S), fill=col)
        if state == "burning":
            # Two tongues of fire, the torch's flame grown, out of step.
            LP.flame(g, cx - 1.6, cy, k)
            LP.flame(g, cx + 1.8, cy + 0.4, (k + 2) % FIRE_FRAMES)
        else:
            # Smoke: a curl rising and drifting right, a little higher each
            # frame.
            ph = 2 * math.pi * k / FIRE_FRAMES
            for j in range(12):
                t = j / 11
                # A broken wisp: every third puff left out, thinner and
                # paler as it rises.
                if (j + k) % 3 == 2:
                    continue
                x = cx + 0.5 + 1.8 * math.sin(ph + t * 4.5) + t * 2.5
                y = cy - 3.0 - t * 16.0
                r = 0.45 + t * 0.5
                g.ellipse(((x - r) * S, (y - r) * S, (x + r) * S, (y + r) * S), fill=B.ramp(SMOKE, 0.95 - 0.35 * t))
    out = F.shrink_shaded(lay, shade, STONE + WOOD + CUT + ASH)
    if glow is not None:
        small = glow.resize((P.FW, P.FH), Image.BOX)
        sp, op = small.load(), out.load()
        pal = [B.rgb(h)[:3] for h in FIRE + EMBER + SMOKE]
        for y in range(P.FH):
            for x in range(P.FW):
                if sp[x, y][3] >= 110:
                    op[x, y] = B.nearest(sp[x, y][:3], pal) + (255,)
    return out


# ---------------------------------------------------------------- small things

WOOL = ["2e2a26", "443e36", "5e564a", "786e5e", "928876", "aca290"]
LEATHER = ["2a1a10", "442a18", "5e3c22", "7a5030"]
HEMP = ["4a3e2a", "66583c", "847452", "a2926c", "bcae88", "d2c6a2"]
IRON = F.IRON
FOWL = ["4a2410", "6e3816", "92521e", "b0702c", "c8903e", "dcae5c"]


def small_frame(fw, fh):
    P.use_frame(fw, fh, density=DENSITY)
    return new_layers()


def foot_oval(sd, cx, base, rx, ry=1.2, dx=1.2):
    S = P.S
    sd.ellipse(((cx - rx + dx) * S, (base - ry) * S, (cx + rx + dx) * S, (base + ry) * S), fill=255)


def paint_stool():
    """A three-legged stool: a round seat of one board, its edge lit, and
    three splayed legs, the back one half hidden."""
    lay, d, shade, sd = small_frame(16, 16)
    S = P.S
    cx, base = 8.0, 0.85 * 16
    foot_oval(sd, cx, base, 4.2)
    seat_y = base - 6.0
    for fx, tone in ((cx + 0.6, 0.3), (cx - 3.4, 0.55), (cx + 3.6, 0.45)):
        d.line([((cx + (fx - cx) * 0.4) * S, (seat_y + 0.6) * S), (fx * S, (base - (0.8 if fx == cx + 0.6 else 0)) * S)],
               fill=B.ramp(WOOD, tone), width=int(0.9 * S))
    d.ellipse(((cx - 4.2) * S, (seat_y - 1.6) * S, (cx + 4.2) * S, (seat_y + 1.8) * S), fill=B.ramp(WOOD, 0.4))
    d.ellipse(((cx - 4.2) * S, (seat_y - 2.0) * S, (cx + 4.2) * S, (seat_y + 1.0) * S), fill=B.ramp(WOOD, 0.65))
    d.arc(((cx - 3.0) * S, (seat_y - 1.4) * S, (cx + 2.0) * S, (seat_y + 0.4) * S), 200, 320, fill=B.ramp(WOOD, 0.82),
          width=max(1, int(0.4 * S)))
    return F.shrink_shaded(lay, shade, WOOD + CUT)


def split_log(d, x0, y0, x1, y1, w, tone, face=True):
    """A split log lying from (x0, y0) to (x1, y1): bark on top, the pale
    split face at its near end (x0, y0)."""
    S = P.S
    d.line([(x0 * S, y0 * S), (x1 * S, y1 * S)], fill=B.ramp(WOOD, tone), width=int(w * S))
    d.line([(x0 * S, (y0 - w * 0.35) * S), (x1 * S, (y1 - w * 0.35) * S)], fill=B.ramp(WOOD, tone + 0.18),
           width=max(1, int(w * 0.3 * S)))
    if face:
        d.polygon([((x0 - w * 0.55) * S, (y0 + w * 0.45) * S), ((x0 + w * 0.55) * S, (y0 + w * 0.45) * S),
                   (x0 * S, (y0 - w * 0.55) * S)], fill=B.ramp(CUT, 0.7))
        d.line([((x0 - w * 0.2) * S, (y0 + w * 0.2) * S), ((x0 + w * 0.2) * S, (y0 + w * 0.2) * S)],
               fill=B.ramp(CUT, 0.35), width=max(1, int(0.25 * S)))


def paint_woodpile():
    """Split firewood stacked three and two, the split faces toward us."""
    lay, d, shade, sd = small_frame(16, 16)
    cx, base = 8.0, 0.85 * 16
    foot_oval(sd, cx, base, 5.6)
    for i, (x, y) in enumerate(((cx - 3.6, base - 1.2), (cx + 0.2, base - 1.0), (cx + 4.0, base - 1.3))):
        split_log(d, x, y, x + 2.6, y - 2.4, 2.4, 0.45 + 0.06 * (i % 2))
    for i, (x, y) in enumerate(((cx - 1.8, base - 3.4), (cx + 2.2, base - 3.5))):
        split_log(d, x, y, x + 2.6, y - 2.4, 2.4, 0.52 + 0.06 * i)
    return F.shrink_shaded(lay, shade, WOOD + CUT)


def paint_sack():
    """A hemp sack, full and slumped, its neck tied with cord."""
    lay, d, shade, sd = small_frame(16, 16)
    S = P.S
    cx, base = 8.0, 0.85 * 16
    foot_oval(sd, cx, base, 4.6)
    body = [(cx - 4.4, base), (cx + 4.6, base), (cx + 4.0, base - 4.0), (cx + 2.0, base - 6.6), (cx + 1.0, base - 7.4),
            (cx - 1.4, base - 7.2), (cx - 3.2, base - 5.6), (cx - 4.6, base - 2.6)]
    d.polygon(scaled(body), fill=B.ramp(HEMP, 0.5))
    d.polygon(scaled([(cx - 4.6, base - 2.6), (cx - 3.2, base - 5.6), (cx - 1.4, base - 7.2), (cx - 0.6, base - 4.0),
                      (cx - 2.4, base - 0.6)]), fill=B.ramp(HEMP, 0.72))
    # The weave: a few faint cross lines.
    for k in range(3):
        y = base - 1.6 - k * 1.8
        d.line(scaled([(cx - 3.6 + k * 0.4, y), (cx + 3.6 - k * 0.6, y)]), fill=B.ramp(HEMP, 0.4),
               width=max(1, int(0.25 * S)))
    # The tied neck and its ear of cloth.
    d.line(scaled([(cx - 1.6, base - 6.8), (cx + 1.4, base - 7.0)]), fill=B.ramp(ROPE, 0.35), width=max(1, int(0.6 * S)))
    d.polygon(scaled([(cx - 1.0, base - 7.2), (cx + 0.8, base - 7.4), (cx + 1.6, base - 9.0), (cx - 0.4, base - 9.4)]),
              fill=B.ramp(HEMP, 0.62))
    return F.shrink_shaded(lay, shade, HEMP + ROPE)


def paint_bedroll(open_):
    """A wool blanket: rolled tight and strapped (closed), or laid out on
    the ground with the roll at its head for a pillow (open)."""
    lay, d, shade, sd = small_frame(32, 32)
    S = P.S
    cx, base = 16.0, 0.85 * 32
    if open_:
        # The blanket laid flat on the ground, corner-on: a parallelogram,
        # a turned-back corner, a stripe woven near each end.
        q = [(cx - 11.0, base - 7.5), (cx + 1.0, base - 13.5), (cx + 11.0, base - 5.0), (cx - 1.0, base + 1.0)]
        sd.polygon(scaled([(x + 1.0, y + 1.0) for x, y in q]), fill=255)
        d.polygon(scaled(q), fill=B.ramp(WOOL, 0.6))
        for t in (0.12, 0.86):
            a, b = lerp(q[0], q[3], t), lerp(q[1], q[2], t)
            d.line(scaled([a, b]), fill=B.ramp(WOOL, 0.3), width=max(1, int(0.7 * S)))
        d.polygon(scaled([q[3], lerp(q[3], q[2], 0.35), lerp(q[3], q[0], 0.3)]), fill=B.ramp(WOOL, 0.82))
        # The pillow roll across the head end.
        h0, h1 = lerp(q[0], q[1], 0.15), lerp(q[0], q[1], 0.85)
        d.line(scaled([(h0[0] + 1.6, h0[1] + 0.6), (h1[0] + 1.6, h1[1] + 0.6)]), fill=B.ramp(WOOL, 0.42), width=int(2.6 * S))
        d.line(scaled([(h0[0] + 1.6, h0[1] - 0.3), (h1[0] + 1.6, h1[1] - 0.3)]), fill=B.ramp(WOOL, 0.72),
               width=max(1, int(0.8 * S)))
    else:
        foot_oval(sd, cx, base, 8.0, 1.6, 1.6)
        x0, x1, top = cx - 7.0, cx + 7.0, base - 6.0
        d.rectangle((x0 * S, top * S, x1 * S, (base - 0.4) * S), fill=B.ramp(WOOL, 0.5))
        d.rectangle((x0 * S, top * S, x1 * S, (top + 1.8) * S), fill=B.ramp(WOOL, 0.74))
        d.ellipse(((x0 - 2.0) * S, top * S, (x0 + 2.0) * S, (base - 0.4) * S), fill=B.ramp(WOOL, 0.62))
        d.arc(((x0 - 1.2) * S, (top + 1.0) * S, (x0 + 1.2) * S, (base - 1.4) * S), 0, 300, fill=B.ramp(WOOL, 0.32),
              width=max(1, int(0.4 * S)))
        for sx in (x0 + 3.5, x1 - 3.0):
            d.line([(sx * S, (top - 0.2) * S), (sx * S, (base - 0.2) * S)], fill=B.ramp(LEATHER, 0.45), width=int(0.9 * S))
            d.rectangle(((sx - 0.5) * S, (top + 1.2) * S, (sx + 0.5) * S, (top + 2.0) * S), fill=B.ramp(IRON, 0.6))
    return F.shrink_shaded(lay, shade, WOOL + LEATHER + IRON)


def forked_stick(d, x, base, top):
    """A green forked stick pushed into the ground, its fork at the top."""
    S = P.S
    d.line([(x * S, base * S), (x * S, (top + 1.4) * S)], fill=B.ramp(WOOD, 0.5), width=int(0.9 * S))
    d.line([(x * S, (top + 1.6) * S), ((x - 1.2) * S, top * S)], fill=B.ramp(WOOD, 0.55), width=max(1, int(0.7 * S)))
    d.line([(x * S, (top + 1.6) * S), ((x + 1.2) * S, top * S)], fill=B.ramp(WOOD, 0.45), width=max(1, int(0.7 * S)))


def paint_spit(roast):
    """Two forked sticks with a spit across them, a fowl roasting on it
    (roast) or the bare spit."""
    lay, d, shade, sd = small_frame(32, 32)
    S = P.S
    cx, base = 16.0, 0.85 * 32
    foot_oval(sd, cx, base, 9.0, 1.0, 1.0)
    lx, rx, fork = cx - 8.0, cx + 8.0, base - 12.0
    forked_stick(d, lx, base, fork)
    if roast:
        # The fowl, trussed on the spit: a browned body, the near drumstick.
        fx, fy = cx, fork + 2.4
        d.ellipse(((fx - 4.6) * S, (fy - 2.6) * S, (fx + 4.6) * S, (fy + 3.0) * S), fill=B.ramp(FOWL, 0.55))
        d.ellipse(((fx - 3.6) * S, (fy - 2.4) * S, (fx + 2.6) * S, (fy + 0.6) * S), fill=B.ramp(FOWL, 0.82))
        d.ellipse(((fx + 2.4) * S, (fy + 0.6) * S, (fx + 5.2) * S, (fy + 3.4) * S), fill=B.ramp(FOWL, 0.6))
        d.line([((fx + 4.6) * S, (fy + 2.8) * S), ((fx + 6.0) * S, (fy + 4.0) * S)], fill=B.ramp(CUT, 0.85),
               width=max(1, int(0.6 * S)))
    d.line([((lx - 1.0) * S, (fork + 0.6) * S), ((rx + 2.4) * S, (fork + 0.4) * S)], fill=B.ramp(WOOD, 0.4),
           width=max(1, int(0.7 * S)))
    # The spit's crank, bent at the right end.
    d.line([((rx + 2.4) * S, (fork + 0.4) * S), ((rx + 2.4) * S, (fork + 2.6) * S)], fill=B.ramp(WOOD, 0.4),
           width=max(1, int(0.6 * S)))
    forked_stick(d, rx, base, fork)
    return F.shrink_shaded(lay, shade, WOOD + CUT + FOWL)


def paint_tripod():
    """Three poles lashed at the top, an iron kettle hanging from a chain
    under the lashing."""
    lay, d, shade, sd = small_frame(32, 32)
    S = P.S
    cx, base = 16.0, 0.85 * 32
    top = (cx, base - 22.0)
    feet = [(cx + 1.0, base - 3.0), (cx - 8.0, base), (cx + 8.5, base - 0.4)]
    foot_oval(sd, cx, base - 1.0, 8.0, 1.4, 2.0)
    # The back leg first, then the kettle, then the two front legs.
    d.line(scaled([feet[0], (top[0] + 0.4, top[1] + 1.0)]), fill=B.ramp(WOOD, 0.35), width=int(0.9 * S))
    kx, ky = cx, base - 7.0
    d.line(scaled([(top[0], top[1] + 1.6), (kx, ky - 4.4)]), fill=B.ramp(IRON, 0.55), width=max(1, int(0.4 * S)))
    d.arc(((kx - 3.0) * S, (ky - 6.4) * S, (kx + 3.0) * S, (ky - 1.6) * S), 180, 360, fill=B.ramp(IRON, 0.6),
          width=max(1, int(0.4 * S)))
    d.ellipse(((kx - 3.8) * S, (ky - 3.8) * S, (kx + 3.8) * S, (ky + 2.4) * S), fill=B.ramp(IRON, 0.32))
    d.ellipse(((kx - 3.2) * S, (ky - 3.4) * S, (kx + 1.0) * S, (ky - 0.6) * S), fill=B.ramp(IRON, 0.55))
    d.ellipse(((kx - 3.6) * S, (ky - 4.4) * S, (kx + 3.6) * S, (ky - 2.6) * S), fill=B.ramp(IRON, 0.15))
    for f, tone in ((feet[1], 0.6), (feet[2], 0.45)):
        d.line(scaled([f, top]), fill=B.ramp(WOOD, tone), width=int(0.9 * S))
    # The lashing.
    d.ellipse(((top[0] - 1.2) * S, (top[1] + 0.2) * S, (top[0] + 1.2) * S, (top[1] + 2.4) * S), fill=B.ramp(ROPE, 0.5))
    return F.shrink_shaded(lay, shade, WOOD + IRON + ROPE)


# ---------------------------------------------------------------- sheets

def row(frames):
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


SHEETS = {
    "tent": lambda: row([paint_tent(s, 801) for s in ("closed", "open", "packed")]),
    "tent-lantern": lambda: paint_lantern(),
    "camp-fire": lambda: row([paint_fire("unlit", 0, 811)]
                             + [paint_fire("burning", k, 811) for k in range(FIRE_FRAMES)]
                             + [paint_fire("dying", k, 811) for k in range(FIRE_FRAMES)]
                             + [paint_fire("ashes", 0, 811)]),
    "camp-small": lambda: row([paint_stool(), paint_woodpile(), paint_sack()]),
    "camp-gear": lambda: row([paint_bedroll(False), paint_bedroll(True), paint_spit(True), paint_spit(False),
                              paint_tripod()]),
}
# Frame size and the exact number of frames each sheet holds (the migration's
# rects index into these).
FRAMES = {"tent": (128, 128, 3), "tent-lantern": (16, 20, 1), "camp-fire": (64, 64, 10), "camp-small": (32, 32, 3), "camp-gear": (64, 64, 5)}


def check(out_dir):
    """Each sheet is exactly what this script paints now, exactly its row of
    frames (size and count), and no frame has art on its outer rows or
    columns."""
    ok = True
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun camp.py)" % name)
            ok = False
            continue
        fw, fh, n = FRAMES[name]
        if sheet.size != (fw * n, fh):
            print("%s: sheet %dx%d is not a row of %d frames of %dx%d" % (name, sheet.width, sheet.height, n, fw, fh))
            ok = False
            continue
        for i in range(sheet.width // fw):
            if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
                print("%s frame %d: art on the frame edge" % (name, i))
                ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's camp.")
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
