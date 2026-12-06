"""Paints salem's wells (LLM-968): Well (Bucket), Well (Roofed) and the pail
that comes up their shafts. Every pixel is drawn here, no pack art.

    python tools/landscape-art/wells.py
    python tools/landscape-art/wells.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/wells.py --check     # margins, sizes, a fresh paint

Writes client/assets/trees/well-bucket.png and well-roofed.png (192x160: the
default look, then the storm-damaged look, 96x160 frames) and well-pail.png
(32x32), drawn at twice the pack art's size and shown at render_scale 1 (the
same size in the world, twice the detail). Anchor 0.5/0.85 as the pack art.

Both wells share one fieldstone well: a round wall with a coping of dressed
stones round the shaft, standing on an apron of flat stones. The wall is waist high, so someone
beside it can reach into the pail that comes up in the opening (client/scripts/
well_bucket.gd, MOUTH and PLACES, in these sheets' pixels).

- Well (Bucket): a windlass frame, two posts and a crossbeam, a rope roller
  at chest height, the rope down the shaft.
- The third frame of both is the whole well with its crank off, shown while a
  villager turns it (client/scripts/well_bucket.gd).
- Well (Roofed): the same windlass under a shingled roof on taller posts.
- Damaged (the storm's "the windlass is down", damage_minor): the frame is
  broken: a post snapped, the beam and roller down across the rim, the rope
  slack (the roof slumped to one side on the roofed well).

From photographs of New England dug wells: a fieldstone wall, a hewn
windlass, cedar shingles.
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
DENSITY = 2

WOOD = F.WOOD
CUT = F.CUT
STONE = F.STONE
MORTAR = F.MORTAR
IRON = F.IRON
ROPE = ["4a3a22", "6e5a38", "94804e", "b8a46c"]
SHINGLE = ["241c16", "3a2e24", "54443a", "6c5a4a", "86735e", "a08c74"]
WATER = ["0e1418", "18242c", "28404c", "4a6c78"]
FRESH = ["2a5c92", "3c7cba", "5c9fd8", "a4d2f0"]       # the pail's water, drawn up into the light
DARK = ["0a0a0a", "141412", "1e1c1a"]


def palette():
    return WOOD + CUT + STONE + MORTAR + IRON + ROPE + SHINGLE + WATER + DARK + FRESH


# ---------------------------------------------------------------- the well

CX = 24.0                    # the shaft's middle, pack px
TOP_Y, TOP_RX, TOP_RY = 52.0, 17.0, 8.5     # the coping's outer ellipse: the wall is waist high on a villager
HOLE_Y, HOLE_RX, HOLE_RY = 52.5, 12.5, 6.6  # the shaft's opening
BASE_Y = 63.0                # the wall's foot: the same ellipse, lower
APRON_RX, APRON_RY = 21.5, 11.0


def ell(cx, cy, rx, ry, a):
    return cx + rx * math.cos(a), cy + ry * math.sin(a)


def ring_poly(cx, cy, rx0, ry0, rx1, ry1, a0, a1, n=6):
    """A segment of the ring between two ellipses, angles a0..a1."""
    out = [ell(cx, cy, rx1, ry1, a0 + (a1 - a0) * i / n) for i in range(n + 1)]
    inn = [ell(cx, cy, rx0, ry0, a1 - (a1 - a0) * i / n) for i in range(n + 1)]
    return out + inn


def scaled(pts):
    S = P.S
    return [(x * S, y * S) for x, y in pts]


def apron(d, rnd):
    """Flat stones laid round the wall's foot (the back ones are hidden by the
    wall, drawn over them)."""
    n = 18
    for i in range(n):
        a0 = 2 * math.pi * i / n + rnd.uniform(-0.04, 0.04)
        a1 = 2 * math.pi * (i + 1) / n - 0.05
        tone = 0.45 + rnd.uniform(-0.12, 0.12)
        poly = ring_poly(CX, BASE_Y + 0.5, TOP_RX - 1.0, TOP_RY - 0.5, APRON_RX - rnd.uniform(0, 1.4),
                         APRON_RY - rnd.uniform(0, 0.8), a0, a1)
        d.polygon(scaled(poly), fill=B.ramp(STONE, tone))
        # Its lit back edge (the edge toward the wall, facing up).
        inner = [ell(CX, BASE_Y + 0.5, TOP_RX - 0.6, TOP_RY - 0.2, a0 + (a1 - a0) * k / 4) for k in range(5)]
        if math.sin((a0 + a1) / 2) > 0:
            d.line(scaled(inner), fill=B.ramp(STONE, tone + 0.18), width=max(1, int(0.4 * P.S)))


def wall(lay, rnd):
    """The round wall's front face: courses of fieldstone between the
    coping's front edge and the foot, lit toward the left, the stones' rows
    following the curve."""
    S = P.S
    mask = Image.new("L", (P.W, P.H), 0)
    md = ImageDraw.Draw(mask)
    face = [ell(CX, TOP_Y, TOP_RX, TOP_RY, math.pi * i / 24) for i in range(25)]
    face += [ell(CX, BASE_Y, TOP_RX, TOP_RY, math.pi - math.pi * i / 24) for i in range(25)]
    md.polygon(scaled(face), fill=255)
    layer = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    d.polygon(scaled(face), fill=B.ramp(MORTAR, 0.2))
    rows = 4
    depth = BASE_Y - TOP_Y
    for r in range(rows):
        x = CX - TOP_RX - rnd.uniform(0, 2.0)
        while x < CX + TOP_RX:
            w = rnd.uniform(2.6, 4.4)
            x0, x1 = x + 0.15, min(CX + TOP_RX, x + w - 0.15)
            if x1 - x0 < 0.4:
                x += w
                continue
            xm = (x0 + x1) / 2
            u = max(-1.0, min(1.0, (xm - CX) / TOP_RX))
            arc = TOP_RY * math.sqrt(max(0.0, 1 - u * u))
            top = TOP_Y + arc + r * depth / rows + 0.15
            bot = top + depth / rows - 0.3
            light = 0.62 - 0.32 * (u + 1) / 2 + rnd.uniform(-0.1, 0.1)
            rad = min(0.8, (x1 - x0) / 2) * S
            d.rounded_rectangle((x0 * S, top * S, x1 * S, bot * S), radius=rad, fill=B.ramp(STONE, light))
            d.rounded_rectangle((x0 * S, top * S, x1 * S, (top + 0.6) * S), radius=rad * 0.6,
                                fill=B.ramp(STONE, light + 0.15))
            x += w
    lay.paste(layer, (0, 0), mask)


def coping(d, rnd):
    """Dressed stones round the shaft, the top of the wall: lit on their
    upper faces, a darker front lip."""
    S = P.S
    n = 14
    # The lip: the coping's front edge, a band under its outer front arc.
    lip = [ell(CX, TOP_Y, TOP_RX, TOP_RY, math.pi * i / 24) for i in range(25)]
    lip += [ell(CX, TOP_Y + 1.4, TOP_RX, TOP_RY, math.pi - math.pi * i / 24) for i in range(25)]
    d.polygon(scaled(lip), fill=B.ramp(STONE, 0.3))
    # Mortar under the stones, or the ground shows through their joints.
    d.ellipse(((CX - TOP_RX) * S, (TOP_Y - TOP_RY) * S, (CX + TOP_RX) * S, (TOP_Y + TOP_RY) * S), fill=B.ramp(MORTAR, 0.25))
    for i in range(n):
        a0 = 2 * math.pi * i / n - 0.3
        a1 = 2 * math.pi * (i + 1) / n - 0.3 - 0.06
        am = (a0 + a1) / 2
        # The light falls from the upper left; the far side's stones face us
        # and catch more of it.
        tone = 0.62 - 0.12 * math.cos(am + 0.8) - 0.08 * math.sin(am) + rnd.uniform(-0.06, 0.06)
        poly = ring_poly(CX, TOP_Y, HOLE_RX + 0.3, HOLE_RY + 0.3, TOP_RX, TOP_RY, a0, a1)
        d.polygon(scaled(poly), fill=B.ramp(STONE, tone))
        outer = [ell(CX, TOP_Y, TOP_RX - 0.4, TOP_RY - 0.3, a0 + (a1 - a0) * k / 4) for k in range(5)]
        d.line(scaled(outer), fill=B.ramp(STONE, tone + 0.15), width=max(1, int(0.35 * S)))


def shaft(d):
    """The opening: the far inner wall's top courses going down into the
    dark, a glint of water at the bottom."""
    S = P.S
    d.ellipse(((CX - HOLE_RX) * S, (HOLE_Y - HOLE_RY) * S, (CX + HOLE_RX) * S, (HOLE_Y + HOLE_RY) * S),
              fill=B.ramp(DARK, 0.2))
    # The far wall: two courses of stone seen inside the near rim, darker as
    # they go down.
    for k, tone in enumerate((0.32, 0.2)):
        y0 = HOLE_Y - HOLE_RY + 0.6 + k * 2.0
        for j in range(5):
            x0 = CX - 7.5 + j * 3.0 + (k % 2) * 1.5
            x1 = x0 + 2.6
            u = (x0 + x1) / 2 - CX
            if abs(u) > HOLE_RX - 2.0 - k * 1.5:
                continue
            d.rounded_rectangle((x0 * S, y0 * S, x1 * S, (y0 + 1.7) * S), radius=0.5 * S, fill=B.ramp(STONE, tone))
    d.ellipse(((CX - 2.6) * S, (HOLE_Y + 2.4) * S, (CX + 2.6) * S, (HOLE_Y + 3.6) * S), fill=B.ramp(WATER, 0.45))
    d.line([((CX - 1.4) * S, (HOLE_Y + 2.8) * S), ((CX + 0.4) * S, (HOLE_Y + 2.8) * S)], fill=B.ramp(WATER, 0.95),
           width=max(1, int(0.35 * S)))


def foot_shadow(sd):
    S = P.S
    # Down and to the right of the apron, kept a pixel inside the frame.
    sd.ellipse(((CX - APRON_RX + 2.5) * S, (BASE_Y + 0.5 - APRON_RY + 4.0) * S,
                (CX + APRON_RX + 1.0) * S, (BASE_Y + 0.5 + APRON_RY + 1.2) * S), fill=255)


def stone_well(lay, d, sd, seed):
    rnd = random.Random(seed)
    foot_shadow(sd)
    apron(d, rnd)
    wall(lay, rnd)
    d = ImageDraw.Draw(lay)
    coping(d, rnd)
    shaft(d)
    return d


# ---------------------------------------------------------------- windlass

def roller(d, x0, x1, y, seed, drop=0.0):
    """The windlass roller: a round log between the posts, rope wound round
    its middle, lit along its top. drop: how far its left end has fallen."""
    S = P.S

    def at(x):
        return y + drop * (x1 - x) / (x1 - x0)

    uneven = waver(seed + 5, 0.3, 24)
    xs = [x0 + (x1 - x0) * i / 40 for i in range(41)]

    def band(a, b, tone):
        d.polygon([(x * S, (at(x) + a + uneven(x)) * S) for x in xs] + [(x * S, (at(x) + b + uneven(x + 30)) * S) for x in reversed(xs)],
                  fill=B.ramp(WOOD, tone))
    band(-1.3, 1.3, 0.45)
    band(-1.3, -0.6, 0.68)
    band(0.7, 1.3, 0.28)
    for k in range(7):
        rx = CX - 4.2 + k * 1.2
        d.line([(rx * S, (at(rx) - 1.5) * S), ((rx + 0.7) * S, (at(rx) + 1.5) * S)], fill=B.ramp(ROPE, 0.7 - 0.25 * (k % 2)),
               width=max(1, int(0.55 * S)))


def crank(d, x, y):
    """A wooden crank on the roller's right end, its handle down."""
    S = P.S
    d.rectangle(((x - 0.5) * S, (y - 1.0) * S, (x + 1.5) * S, (y + 5.5) * S), fill=B.ramp(WOOD, 0.1))
    d.rectangle(((x - 0.5) * S, (y - 1.0) * S, (x + 0.5) * S, (y + 5.0) * S), fill=B.ramp(WOOD, 0.9))
    d.rectangle(((x + 0.5) * S, (y - 0.5) * S, (x + 1.0) * S, (y + 5.0) * S), fill=B.ramp(WOOD, 0.6))
    d.rectangle(((x + 1.0) * S, (y + 3.5) * S, (x + 3.0) * S, (y + 5.5) * S), fill=B.ramp(WOOD, 0.1))
    d.rectangle(((x + 1.0) * S, (y + 3.5) * S, (x + 3.0) * S, (y + 4.5) * S), fill=B.ramp(WOOD, 0.9))


def rope_down(d, x, y0, y1):
    S = P.S
    d.line([(x * S, y0 * S), (x * S, y1 * S)], fill=B.ramp(ROPE, 0.55), width=max(1, int(0.55 * S)))
    d.line([((x - 0.2) * S, y0 * S), ((x - 0.2) * S, y1 * S)], fill=B.ramp(ROPE, 0.85), width=max(1, int(0.2 * S)))


POST_L, POST_R = 6.4, 41.6
ROLL_Y = 44.0                # the roller, chest high on someone turning it


def waver(seed, size, period):
    """A smooth uneven line: how far off true something hewn is at distance t
    along it, at most about size either way."""
    rnd = random.Random(seed)
    waves = [(rnd.uniform(0.5, 1.0), period / k * rnd.uniform(0.8, 1.2), rnd.uniform(0, 6.3)) for k in (1, 2.3, 4.7)]
    total = sum(a / (i + 1) for i, (a, _, _) in enumerate(waves))
    return lambda t: size * sum(a / (i + 1) * math.sin(t / lam * 6.283 + ph) for i, (a, lam, ph) in enumerate(waves)) / total


def pole(d, x, top, bottom, seed, w=3.2, broken=False):
    """A standing pole: a young trunk with the bark off, a little bent, thicker
    at the foot, with knots and long cracks, its top hacked off at a slant (or
    splintered when broken). True to x where the roller goes through it."""
    S = P.S
    rnd = random.Random(seed)
    bend, left, right = waver(seed + 1, 0.75, 70), waver(seed + 2, 0.24, 22), waver(seed + 3, 0.24, 18)
    rows = [top + i * 0.5 for i in range(int((bottom - top) * 2) + 1)]

    def edge(y, f):
        """x at the share f of the pole's width, from its left edge."""
        c = x + bend(y) - bend(ROLL_Y)
        half = w / 2 * (0.84 + 0.3 * (y - top) / max(1.0, bottom - top)) if not broken else w / 2 * 1.1
        a, b = c - half + left(y), c + half + right(y)
        return a + (b - a) * f

    def strip(f0, f1, tone, skip=0):
        ys = rows[skip:]
        d.polygon([(edge(y, f0) * S, y * S) for y in ys] + [(edge(y, f1) * S, y * S) for y in reversed(ys)], fill=B.ramp(WOOD, tone))
    strip(0, 1, 0.5)
    strip(0, 0.3, 0.7)
    strip(0.64, 1, 0.3)
    strip(0.87, 1, 0.14)
    for _ in range(max(2, int((bottom - top) / 6))):           # cracks along the grain
        y, f, n = rnd.uniform(top + 1, bottom - 4), rnd.uniform(0.2, 0.75), rnd.uniform(2, 5.5)
        d.line([(edge(y + k * n / 4, f + 0.02 * k) * S, (y + k * n / 4) * S) for k in range(5)], fill=B.ramp(WOOD, 0.2), width=max(1, int(0.3 * S)))
    for _ in range(max(1, int((bottom - top) / 14))):          # knots, where branches came off
        y, f = rnd.uniform(top + 3, bottom - 3), rnd.choice((0.3, 0.45, 0.7))
        kx = edge(y, f)
        d.ellipse(((kx - 0.7) * S, (y - 0.9) * S, (kx + 0.7) * S, (y + 0.9) * S), fill=B.ramp(WOOD, 0.62 if f < 0.5 else 0.34))
        d.ellipse(((kx - 0.45) * S, (y - 0.4) * S, (kx + 0.5) * S, (y + 0.55) * S), fill=B.ramp(WOOD, 0.1))
    a, b = edge(top, 0), edge(top, 1)
    if broken:
        for k in range(5):
            f0, f1 = a + (b - a) * k / 5, a + (b - a) * (k + 1) / 5
            d.polygon(scaled([(f0, top + 0.4), (f1, top + 0.4), ((f0 + f1) / 2 + rnd.uniform(-0.2, 0.2), top - rnd.uniform(0.6, 3.2))]),
                      fill=B.ramp(CUT, rnd.choice((0.3, 0.55, 0.8))))
    else:
        slant = rnd.choice((-0.9, 0.9))
        d.polygon(scaled([(a, top - 0.3 - slant * 0.5), (b, top - 0.3 + slant * 0.5), (b, top + 0.9), (a, top + 0.9)]), fill=B.ramp(CUT, 0.4))
        d.polygon(scaled([(a, top - 0.3 - slant * 0.5), (a + (b - a) * 0.5, top - 0.3), (a + (b - a) * 0.45, top + 0.3), (a, top + 0.5)]), fill=B.ramp(CUT, 0.85))


def beam(d, x0, y0, x1, y1, seed, w=2.6):
    """A pole laid across (x0 the left end), bent and knotty like the posts."""
    S = P.S
    rnd = random.Random(seed)
    bend, top, bot = waver(seed + 1, 0.7, abs(x1 - x0) * 1.3), waver(seed + 2, 0.3, 13), waver(seed + 3, 0.35, 10)
    n = int(abs(x1 - x0) * 2)
    xs = [x0 + (x1 - x0) * i / n for i in range(n + 1)]

    def at(x, f):
        t = (x - x0) / (x1 - x0)
        c, half = y0 + (y1 - y0) * t + bend(x), w / 2 * (1.12 - 0.26 * t)
        a, b = c - half + top(x), c + half + bot(x)
        return a + (b - a) * f
    for f0, f1, tone in ((0, 1, 0.45), (0, 0.32, 0.7), (0.7, 1, 0.22)):
        d.polygon([(x * S, at(x, f0) * S) for x in xs] + [(x * S, at(x, f1) * S) for x in reversed(xs)], fill=B.ramp(WOOD, tone))
    for _ in range(4):
        x, f, m = rnd.uniform(x0 + 2, x1 - 8), rnd.uniform(0.3, 0.7), rnd.uniform(2.5, 6)
        d.line([((x + k * m / 4) * S, at(x + k * m / 4, f) * S) for k in range(5)], fill=B.ramp(WOOD, 0.16), width=max(1, int(0.3 * S)))
    for x, a in ((x0, 0.9), (x1, -0.9)):                     # the sawn ends
        d.polygon(scaled([(x, at(x, 0.05)), (x + a, at(x, 0.1)), (x + a * 0.7, at(x, 0.95)), (x, at(x, 0.9))]), fill=B.ramp(CUT, 0.5))


def post_shadow(sd, x, top):
    """A tall post's shadow on the ground, short and to the right (a long
    cast would run out of the frame)."""
    S = P.S
    sd.polygon([((x - 1.2) * S, BASE_Y * S), ((x + 1.2) * S, BASE_Y * S), ((x + 4.0) * S, (BASE_Y + 1.6) * S),
                ((x + 2.0) * S, (BASE_Y + 1.8) * S)], fill=255)


def windlass(lay, d, sd, top, seed, roof=False, cranked=False):
    """Two posts beside the wall, a crossbeam on top, the roller across them over
    the opening and the rope down the shaft. The crank hangs from the roller's
    end, or is left off while someone is turning it (cranked): their sprite
    draws it."""
    for x in (POST_L, POST_R):
        post_shadow(sd, x, top)
    rope_down(d, CX, ROLL_Y, HOLE_Y + 3.0)
    for i, x in enumerate((POST_L, POST_R)):
        pole(d, x, top + (0.0 if i or roof else 1.2), BASE_Y - 1.0, seed * 7 + i)
    roller(d, POST_L + 1.5, POST_R - 1.5, ROLL_Y, seed + 3)
    # Its end through the right post, where the crank is fitted.
    d.rectangle(((POST_R + 1.2) * P.S, (ROLL_Y - 0.8) * P.S, (POST_R + 2.6) * P.S, (ROLL_Y + 0.8) * P.S), fill=B.ramp(WOOD, 0.4))
    d.rectangle(((POST_R + 1.2) * P.S, (ROLL_Y - 0.8) * P.S, (POST_R + 2.6) * P.S, (ROLL_Y - 0.4) * P.S), fill=B.ramp(WOOD, 0.66))
    if not cranked:
        crank(d, POST_R + 2.9, ROLL_Y)
    if not roof:
        # Lashed across the posts, a little below their tops.
        beam(d, POST_L - 3.4, top + 3.6, POST_R + 3.0, top + 2.6, seed * 7 + 4)
        for x, y in ((POST_L, top + 3.6), (POST_R, top + 2.7)):
            for k in range(3):
                d.line(scaled([(x - 1.7 + k * 1.1, y - 1.7), (x - 1.1 + k * 1.1, y + 1.7)]), fill=B.ramp(ROPE, 0.75 - 0.25 * (k % 2)),
                       width=max(1, int(0.6 * P.S)))


def shingle_roof(d, rnd, x0, x1, ridge, eave, skew=0.0, back=3.4):
    """An old gable roof, its ridge running left to right, seen from the front
    and above: the back slope's top over the ridge (in shade), the ridge board,
    and the front slope's split cedar shingles, no two alike, some slipped or
    gone. The ridge sags in the middle and the gable ends are ragged. skew moves
    the right end up (negative) or down by that many px against the left, for a
    roof that has slumped. back is how much of the back slope shows."""
    S = P.S
    sway = waver(rnd.randrange(1000), 0.35, 30)

    def drop(x):
        t = min(1.0, max(0.0, (x - x0) / (x1 - x0)))
        return skew * t + 1.7 * math.sin(math.pi * t) ** 0.9 + sway(x)

    def strip(xa, xb, ya, yb, tone, cols=SHINGLE):
        """A band between two heights, following the sag."""
        xs = [xa + (xb - xa) * i / 16 for i in range(17)]
        d.polygon([(x * S, (ya + drop(x)) * S) for x in xs] + [(x * S, (yb + drop(x)) * S) for x in reversed(xs)], fill=B.ramp(cols, tone))

    strip(x0 + 1.6, x1 - 1.4, ridge - back, ridge + 0.4, 0.26)
    x = x0 + 1.4
    while x < x1 - 2.5:                                        # the back slope's shingle tips, uneven along the top
        w = rnd.uniform(1.6, 3.6)
        y = ridge - back + rnd.uniform(-0.3, 0.4) + drop(x)
        d.rectangle((x * S, y * S, min(x1 - 1.2, x + w - 0.3) * S, (y + 1.8) * S), fill=B.ramp(SHINGLE, rnd.uniform(0.22, 0.42)))
        x += w
    # The boards under the shingles, and the rafters' ends under the eave.
    strip(x0 + 1.0, x1 - 1.0, ridge, eave + 0.5, 0.08)
    for k in range(5):
        x = x0 + 3.0 + k * (x1 - x0 - 6.0) / 4 + rnd.uniform(-0.8, 0.8)
        y = eave + drop(x)
        d.rectangle(((x - 0.8) * S, (y - 0.5) * S, (x + 0.8) * S, (y + rnd.uniform(1.0, 1.7)) * S), fill=B.ramp(WOOD, 0.3))
    rows = 5
    h = (eave - ridge - 0.6) / rows
    for r in reversed(range(rows)):                            # from the eave up: each row laps the one below
        y0 = ridge + 0.6 + r * h
        x, end = x0 + rnd.uniform(-0.4, 1.2), x1 + rnd.uniform(-1.2, 0.4)
        while x < end - 0.6:
            w = min(rnd.choice((rnd.uniform(1.5, 2.4), rnd.uniform(2.2, 3.4), rnd.uniform(3.2, 4.4))), end - x)
            if rnd.random() < 0.035 and 0 < r < rows - 1:      # one gone
                x += w
                continue
            slip = rnd.uniform(-0.35, 0.35) + (rnd.uniform(0.7, 1.2) if rnd.random() < 0.06 else 0.0)
            lean = rnd.uniform(-0.2, 0.2)
            top, butt = y0 - 0.4 + drop(x), y0 + h + slip + drop(x)
            tone = 0.56 + 0.02 * r + rnd.uniform(-0.12, 0.12)
            xa, xb = x, x + w - rnd.uniform(0.2, 0.5)
            d.polygon(scaled([(xa, top), (xb, top), (xb + lean, butt + lean + 0.7), (xa + lean, butt + 0.7)]), fill=B.ramp(SHINGLE, 0.1))
            d.polygon(scaled([(xa, top), (xb, top), (xb + lean, butt + lean), (xa + lean, butt)]), fill=B.ramp(SHINGLE, tone))
            d.polygon(scaled([(xa, top), (xa + 0.5, top), (xa + 0.5 + lean, butt), (xa + lean, butt)]), fill=B.ramp(SHINGLE, tone + 0.15))
            if w > 3.2:                                        # a split down the grain
                gx = xa + w * rnd.uniform(0.35, 0.7)
                d.line(scaled([(gx, butt - h * rnd.uniform(0.4, 0.9)), (gx + lean, butt)]), fill=B.ramp(SHINGLE, tone - 0.2), width=max(1, int(0.28 * S)))
            x += w
    # The ridge: two boards that no longer meet.
    mid = x0 + (x1 - x0) * rnd.uniform(0.4, 0.6)
    for xa, xb, up in ((x0 + 0.5, mid, 0.0), (mid + 0.3, x1 - 0.7, 0.5)):
        strip(xa, xb, ridge - 0.7 - up, ridge + 1.0 - up, 0.42, WOOD)
        strip(xa, xb, ridge - 0.7 - up, ridge - 0.1 - up, 0.72, WOOD)


# ---------------------------------------------------------------- damaged frames

def broken_windlass(lay, d, sd, top, seed):
    """The storm's work: the left post snapped off above the wall, the beam
    down from the right post's top across the rim to the ground at the left,
    the roller dropped across the opening, the rope slack from it."""
    S = P.S
    rnd = random.Random(seed)
    post_shadow(sd, POST_R, top)
    pole(d, POST_L, BASE_Y - 13.0, BASE_Y - 1.0, seed * 7, broken=True)
    pole(d, POST_R, top, BASE_Y - 1.0, seed * 7 + 1)
    # The roller is still in the right post, the crank on its end; its left end
    # has dropped onto the rim. The rope hangs slack from it.
    drop = 12.0
    d.line(scaled([(CX - 1.0, ROLL_Y + drop * 0.55), (CX + 2.6, HOLE_Y - 0.6), (CX + 1.2, HOLE_Y + 1.6), (CX, HOLE_Y + 3.0)]),
           fill=B.ramp(ROPE, 0.55), width=max(1, int(0.55 * S)))
    roller(d, POST_L + 2.6, POST_R + 2.6, ROLL_Y, seed + 3, drop)
    crank(d, POST_R + 2.9, ROLL_Y)
    # The beam, broken from its left post, hangs from the right post's top
    # to the ground left of the well.
    beam(d, POST_L - 1.0, BASE_Y + 2.0, POST_R + 1.5, top + 2.0, seed * 7 + 4)
    # Splinters by the broken post.
    for _ in range(3):
        x = POST_L + rnd.uniform(-1.0, 4.0)
        y = BASE_Y + rnd.uniform(1.0, 3.0)
        d.line(scaled([(x, y), (x + rnd.uniform(1.0, 2.0), y + rnd.uniform(-0.6, 0.6))]), fill=B.ramp(CUT, 0.5),
               width=max(1, int(0.4 * S)))


# ---------------------------------------------------------------- pieces

def new_layers():
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


def paint_bucket_well(damaged, cranked=False):
    P.use_frame(48, 80, density=DENSITY)
    lay, d, shade, sd = new_layers()
    top = 17.0
    d = stone_well(lay, d, sd, 501)
    if damaged:
        broken_windlass(lay, d, sd, top, 502)
    else:
        windlass(lay, d, sd, top, 502, cranked=cranked)
    return F.shrink_shaded(lay, shade, palette())


def paint_roofed_well(damaged, cranked=False):
    P.use_frame(48, 80, density=DENSITY)
    lay, d, shade, sd = new_layers()
    rnd = random.Random(511)
    top = 20.0
    d = stone_well(lay, d, sd, 512)
    if damaged:
        broken_windlass(lay, d, sd, top, 513)
        # The roof slumped off its broken left post: its left eave down on
        # the stub, its right still on the right post, a few shingles gone.
        shingle_roof(d, rnd, 1.5, 46.5, 38.0, 51.0, skew=-29.0)
        for _ in range(4):
            x = rnd.uniform(5, 20)
            y = 40.0 - 29.0 * (x - 1.5) / 45.0 + rnd.uniform(2.0, 8.0)
            d.rectangle(((x) * P.S, (y) * P.S, (x + 2.2) * P.S, (y + 1.2) * P.S), fill=B.ramp(DARK, 0.4))
        for _ in range(3):
            x, y = rnd.uniform(28, 44), BASE_Y + rnd.uniform(3.0, 9.0)
            d.polygon(scaled([(x, y), (x + 2.6, y - 0.4), (x + 2.8, y + 0.8), (x + 0.2, y + 1.2)]),
                      fill=B.ramp(SHINGLE, 0.55))
    else:
        windlass(lay, d, sd, top, 513, roof=True, cranked=cranked)
        shingle_roof(d, rnd, 1.5, 46.5, 7.0, 21.0)
    return F.shrink_shaded(lay, shade, palette())


def paint_pail():
    """The pail on its rope: a small oak bucket seen from above and in front,
    water inside, two iron hoops, an iron bail with the rope up from it.
    16x16 pack px; well_bucket.gd draws it whole (its region is the sheet)."""
    P.use_frame(16, 16, density=DENSITY)
    S = P.S
    lay, d, shade, sd = new_layers()
    cx = 8.0
    # The rope up out of the frame's top margin, to the bail.
    d.line([(cx * S, 0.6 * S), (cx * S, 3.4 * S)], fill=B.ramp(ROPE, 0.6), width=max(1, int(0.6 * S)))
    # The body: staves, wider at the top, lit at the left.
    t0, t1, b = 6.0, 14.6, 14.8
    d.polygon(scaled([(cx - 5.2, t0 + 1.0), (cx + 5.2, t0 + 1.0), (cx + 4.2, b), (cx - 4.2, b)]), fill=B.ramp(WOOD, 0.5))
    for k in range(6):
        x = cx - 4.4 + k * 1.75
        d.line(scaled([(x, t0 + 1.4), (x + (cx - x) * 0.18, b - 0.2)]), fill=B.ramp(WOOD, 0.3), width=max(1, int(0.25 * S)))
    d.polygon(scaled([(cx - 5.2, t0 + 1.0), (cx - 3.2, t0 + 1.0), (cx - 2.6, b), (cx - 4.2, b)]), fill=B.ramp(WOOD, 0.66))
    for y, w in ((t0 + 3.0, 5.0), (b - 1.6, 4.4)):
        d.rectangle(((cx - w) * S, y * S, (cx + w) * S, (y + 0.8) * S), fill=B.ramp(IRON, 0.4))
        d.rectangle(((cx - w) * S, y * S, (cx - w + 1.4) * S, (y + 0.8) * S), fill=B.ramp(IRON, 0.7))
    # The rim and the water in it.
    d.ellipse(((cx - 5.4) * S, (t0 - 0.6) * S, (cx + 5.4) * S, (t0 + 2.4) * S), fill=B.ramp(WOOD, 0.62))
    d.ellipse(((cx - 4.4) * S, (t0 - 0.1) * S, (cx + 4.4) * S, (t0 + 1.9) * S), fill=B.ramp(FRESH, 0.5))
    d.line([((cx - 2.6) * S, (t0 + 0.5) * S), ((cx - 0.4) * S, (t0 + 0.5) * S)], fill=B.ramp(FRESH, 1.0),
           width=max(1, int(0.3 * S)))
    # The bail: an iron arc from the rim's sides up to the rope.
    pts = [(cx + 5.2 * math.cos(a), t0 + 0.6 - 3.0 * math.sin(a)) for a in [math.pi * i / 12 for i in range(13)]]
    d.line(scaled(pts), fill=B.ramp(IRON, 0.55), width=max(1, int(0.5 * S)))
    return P.shrink(lay, palette(), 0.45, 0.2)


def row(frames):
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


SHEETS = {
    "well-bucket": lambda: row([paint_bucket_well(False), paint_bucket_well(True), paint_bucket_well(False, cranked=True)]),
    "well-roofed": lambda: row([paint_roofed_well(False), paint_roofed_well(True), paint_roofed_well(False, cranked=True)]),
    "well-pail": lambda: row([paint_pail()]),
}
FRAMES = {"well-bucket": (96, 160), "well-roofed": (96, 160), "well-pail": (32, 32)}


def check(out_dir):
    """Each sheet is exactly what this script paints now, a row of frames of
    its size, and no frame has art on its outer rows or columns (the pail
    only its sides and bottom: its rope runs out of the top, to the well)."""
    ok = True
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun wells.py)" % name)
            ok = False
            continue
        fw, fh = FRAMES[name]
        if sheet.height != fh or sheet.width % fw:
            print("%s: sheet %dx%d is not a row of %dx%d frames" % (name, sheet.width, sheet.height, fw, fh))
            ok = False
            continue
        for i in range(sheet.width // fw):
            n, e, s, w = F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))
            if e or s or w or (n and name != "well-pail"):
                print("%s frame %d: art on the frame edge" % (name, i))
                ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's wells.")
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
