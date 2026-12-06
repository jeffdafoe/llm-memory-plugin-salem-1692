"""Paints salem's Mill, Joseph Scott's grist mill on its race (LLM-1258).
Every pixel is drawn here, no pack art.

    python tools/structure-art/mill.py
    python tools/structure-art/mill.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/mill.py --check     # a fresh paint, margins, the anchor, the migration, the client's constants

Writes client/assets/structures/mill.png: two frames (FW x FH pack px drawn
at density 2, shown at render_scale 1), the day look and the lit look (the
lower casements lit from the stones inside, a candle in the lucam, the
lantern by the doors, light under them); mill-wheel.png, the water wheel's
turning: WHEEL_STEPS steps of one turn between two arms across, and down the
rows the sluice gate up (the wheel driven, white water) then shut (a leak
through it), the day look then the lit one, each the wheel box; and
mill-door.png, the doors' open steps, as the Inn's. The building's own frames
have no wheel and no gate shutter in them: the client (building_doors.gd)
always draws the wheel over the building, turning at its pace while Joseph is
in and very slowly while he is out, the gate shut but leaking. --check holds
its constants, and the catalog rows (migration LLM-1258-mill-building), to
the art.

A New England grist mill of the later 1600s, after the Dexter mill at
Sandwich and the upper mill at Philipsburg: two storeys and a loft under a
steep shingle roof, the west end built of fieldstone up to the upper floor
where it stands over the mill race, the rest framed and clapboarded. The race
runs along the west end, lined with oak where the wheel stands in it, the
sluice gate across it upstream; the great undershot wheel stands in the race
against the stone end, its floats in the water. On the front, a pair of
plank doors under a lucam, the hoist's housing jutting from the wall under the
eave with its beam and rope; casements on both floors, one shuttered. In the
yard, an ox cart with sacks of grain come for grinding, sacks of meal by the
doors waiting.

Seen corner-on like every building, but turned the other way from the Inn's:
the near corner is the west one, so the west end with its wheel faces down
and left, in the light, and the long front faces down and right, in shade.
The generic pieces (casements, clapboard, shingles, the stone sill wall, the
shrink) are the Inn's (inn.py), the cart wheel the Workshop's; the painting
kit lives in tools/landscape-art.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P      # noqa: E402
import fences as F      # noqa: E402
import inn as I         # noqa: E402  (the Inn's generic pieces: they take a face, not the Inn's plan)
import workshop as W    # noqa: E402  (its cart wheel and plank boards)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 156, 156

# The mill on the ground (pack px): the near corner N, the front running off
# up and right from it, the gable end up and left. The Inn's turn mirrored.
N = (60.0, 140.0)
A = (1.0, -0.30)
BV = (-0.60, -0.50)
UW, VD = 64.0, 44.0         # the front and the west end
G = 32.0                    # the upper floor
E = 60.0                    # the eaves: two storeys
RV = VD / 2                 # the ridge over the middle
PEAK = 34.0
OV = 3.0                    # eave and verge overhang
SILL = 4.0                  # the fieldstone sill wall along the front
STONE_U = 15.0              # the stone west bay runs this far along the front

DOOR = (37.0, 47.0, 30.0)                 # u, u, its head: a pair of doors under the lucam
LUCAM = (35.0, 49.0, 9.0, E - 16.0)       # u, u, how far out, the foot of its walls
LOWER = ((22.0, 29.5, 13.0, 25.0, "figure"), (55.0, 61.5, 13.0, 25.0, ""))
UPPER = ((5.0, 11.5, G + 9.0, G + 20.0, "shut"), (21.0, 28.0, G + 9.0, G + 20.0, ""),
         (55.0, 61.5, G + 9.0, G + 20.0, "dim"))
LOFT = (17.0, 23.0, E + 6.0, E + 14.0)    # s, s, h, h: the loft window in the west end
END_WINDOW = (5.0, 11.0, G + 11.0, G + 21.0)   # s, s, h, h: behind the wheel's back, upstairs

# The wheel against the west end: its plane at u from WIN (by the wall) out
# to WOUT, its axle at (WV, WH), the floats' tips at WR. The race it stands
# in runs along the end from RV0 to RV1, its oak lining's outer wall at ROUT;
# the sluice gate across it at GV, upstream (north, back) of the wheel.
WIN, WOUT = -3.0, -14.0
WV, WH, WR = VD / 2, 17.0, 21.0
ARMS = 8                    # the arms of each rim: one turn's steps cover the angle between two
FLOATS = 24
ROUT = WOUT - 2.0
RV0, RV1 = -12.0, VD + 12.0
GV = VD + 6.0
GATE_TOP = 15.0


def gp(u, v, h=0.0):
    """Ground point at u along the front from the near (west) corner (0) east
    to UW, v along the west end from the front (0) back (VD), lifted h."""
    return (N[0] + u * A[0] + v * BV[0], N[1] + u * A[1] + v * BV[1] - h)


def front(v):
    """The face in the plane v: points (s, h) with s along u, left to right."""
    return lambda s, h: gp(s, v, h)


def gable(u):
    """The face in the plane u: points (s, h) with s = VD - v, so that s runs
    left to right on the screen as the Inn's pieces expect."""
    return lambda s, h: gp(u, VD - s, h)


sc, lerp, width, quad, board, blob = I.sc, I.lerp, I.width, I.quad, I.board, I.blob


# ---------------------------------------------------------------- colours

FLOUR = ["b8ae9a", "d2c8b2", "e6dcc6", "f4ecda"]                                # meal dust, worn white
SACK = ["3e2e1e", "5a4430", "766046", "927c5c", "ac9672", "c6b08a"]              # tow sacking
EARTH = ["2c261e", "3c342a", "4e4436", "625644"]                               # bare ground by the doors
WATER = ["2c5e70", "3c7584", "4b8a98", "62a2ac", "a6d6db", "e8f6f6"]           # the race, the river's own colours
SLIME = ["1e2a1c", "2c3c26", "3e5230"]                                         # weed on the wet stone and timber
PALETTE = (I.PALETTE + W.PLANK + FLOUR + SACK + EARTH + WATER + SLIME)
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- walls

LIGHT, SHADE = 0.7, 0.36


def shadow(sd):
    """The mill's shadow down and right off the front, and the lucam's."""
    a, b = gp(0, 0), gp(UW, 0)
    for grow, v in ((1.6, 110), (1.1, 170), (0.65, 255)):
        sd.polygon(sc([a, b, (b[0] + 8 * grow, b[1] + 7 * grow), (a[0] + 5 * grow, a[1] + 9 * grow)]), fill=v)


def stone_wall(d, f, s0, s1, h0, h1, tone, rnd, wet=0.0):
    """Fieldstone laid in rough courses: rounded stones of their own size and
    grey, chinked dark between, the courses wandering; darker and slimed up
    to `wet` above the foot where the race wets it, moss in the joints."""
    quad(d, f, s0, s1, h0, h1, B.ramp(I.STONE, tone - 0.32))
    y = h0
    while y < h1 - 0.4:
        ch = rnd.uniform(1.7, 3.2)
        s = s0 - rnd.uniform(0, 2.0)
        while s < s1:
            w = rnd.uniform(2.2, 5.2) if rnd.random() < 0.85 else rnd.uniform(5.0, 7.5)
            a, b = max(s0, s + rnd.uniform(0.1, 0.4)), min(s1, s + w - rnd.uniform(0.1, 0.4))
            top = min(h1, y + ch * rnd.uniform(0.9, 1.15)) - 0.2
            if b - a > 0.6 and top - y > 0.5:
                low = y < h0 + wet
                t = tone + rnd.uniform(-0.18, 0.14) - (0.2 if low else 0.0)
                m = (a + b) / 2 + rnd.uniform(-0.4, 0.4)
                d.polygon(sc([f(a + 0.2, y + 0.4), f(m, y + rnd.uniform(0.0, 0.3)), f(b - 0.2, y + 0.3),
                              f(b, (y + top) / 2), f(b - 0.3, top - 0.3), f(m, top - rnd.uniform(0, 0.25)),
                              f(a + 0.3, top - 0.35), f(a, (y + top) / 2)]), fill=B.ramp(I.STONE, t))
                d.line(sc([f(a + 0.3, top - 0.35), f(m, top - 0.15)]), fill=B.ramp(I.STONE, t + 0.2), width=width(0.35))
                if rnd.random() < (0.35 if low else 0.06):
                    blob(d, f, m, y + 0.4, (b - a) * 0.3, 0.4, B.ramp(SLIME if low else I.MOSS, rnd.uniform(0.1, 0.8)), rnd, 6)
            s += w
        y += ch
    if wet:
        s = s0
        while s < s1:
            w = rnd.uniform(1.0, 3.0)
            up = rnd.uniform(0.8, 2.0)
            d.polygon(sc([f(s, h0), f(min(s1, s + w), h0), f(min(s1, s + w), h0 + up * 0.6), f(s + w / 2, h0 + up), f(s, h0 + up * 0.7)]),
                      fill=B.ramp(SLIME, rnd.uniform(0.0, 0.9)))
            s += w


def sill_beam(d, f, s0, s1, h, tone, rnd):
    """The hewn sill timber the frame stands on, along the top of the
    stone: its face out of true, its top lit."""
    pts = [f(s0, h - 1.4 + rnd.uniform(-0.2, 0.2))]
    k = int((s1 - s0) / 6) + 1
    for i in range(k + 1):
        pts.append(f(s0 + (s1 - s0) * i / k, h + rnd.uniform(-0.25, 0.25)))
    pts.append(f(s1, h - 1.4 + rnd.uniform(-0.2, 0.2)))
    d.polygon(sc(pts), fill=B.ramp(I.OAK, tone))
    d.line(sc(pts[1:-1]), fill=B.ramp(I.OAK, tone + 0.25), width=width(0.4))


def end_outline():
    """The west end's framed wall over the stone, (s, h) on its face."""
    return [(0, G), (VD, G), (VD, E), (VD - RV, E + PEAK), (0, E)]


def west_end(d, rnd, lit=False):
    """The west end, in the light: fieldstone up to the upper floor, over the
    race, slimed at its foot; the bearing block where the wheel's shaft goes
    in; the framed wall above, clapboard to the rafters, a casement behind
    the wheel's back and the loft window under the ridge."""
    f = gable(0)
    stone_wall(d, f, 0, VD, 0, G, LIGHT, rnd, wet=4.0)
    poly = [f(s, h) for s, h in end_outline()]
    I.clapboards(d, f, 0, VD, G, E + PEAK, LIGHT, rnd, poly, newer=0.05)
    sill_beam(d, f, -0.3, VD + 0.3, G + 0.8, 0.55, rnd)
    for s0, s1, h0, h1, dim in ((LOFT[0], LOFT[1], LOFT[2], LOFT[3], 0.6), (END_WINDOW[0], END_WINDOW[1], END_WINDOW[2], END_WINDOW[3], 0.3)):
        I.window(d, f, s0, s1, h0, h1, LIGHT - 0.04, rnd, lit, inside=("", ""), dim=dim)
        I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, LIGHT, rnd)
    board(d, f, (0.8, G + 1.0), (1.1, E - 0.3), 1.8, LIGHT - 0.1, rnd)
    board(d, f, (VD - 0.8, G + 1.0), (VD - 1.0, E - 0.3), 2.0, LIGHT - 0.04, rnd)
    # The bearing: an oak block set in the stone, dark with grease and wet,
    # a streak of rust and slime down from it.
    s, h = VD - WV, WH
    quad(d, f, s - 3.2, s + 3.2, h - 2.8, h + 2.8, B.ramp(I.OAK, 0.38))
    d.line(sc([f(s - 3.2, h + 2.8), f(s + 3.2, h + 2.8)]), fill=B.ramp(I.OAK, 0.66), width=width(0.4))
    for k in range(3):
        g = s - 1.5 + k * 1.5
        d.line(sc([f(g, h - 2.8), f(g + rnd.uniform(-0.3, 0.3), h - 2.8 - rnd.uniform(3, 7))]), fill=B.ramp(SLIME, 0.3), width=width(0.4))


def front_wall(d, rnd, lit=False, angle=0):
    """The front, in shade: the stone west bay up to the upper floor, the
    rest a sill wall and clapboard on a hewn sill; the casements on both
    floors, the doors under the lucam, corner boards, the fascia."""
    f = front(0)
    stone_wall(d, f, 0, STONE_U, 0, G, SHADE + 0.04, random.Random(rnd.random()), wet=2.0)
    I.footing(d, f, STONE_U, UW, SHADE, rnd, h=SILL)
    I.clapboards(d, f, 0, UW, SILL, E, SHADE, rnd,
                 [f(STONE_U, SILL), f(UW, SILL), f(UW, E), f(0, E), f(0, G), f(STONE_U, G)], newer=0.05)
    sill_beam(d, f, STONE_U - 0.4, UW + 0.3, SILL + 0.9, 0.3, rnd)
    sill_beam(d, f, -0.3, STONE_U + 0.4, G + 0.8, 0.35, rnd)
    # The upper floor's girt, showing as a board across the front.
    board(d, f, (STONE_U, G + 0.4), (UW + 0.2, G + 0.9), 1.3, SHADE - 0.02, rnd, vertical=False)
    I.damp_foot(d, f, STONE_U, UW, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    for s0, s1, h0, h1, what in LOWER:
        I.window(d, f, s0, s1, h0, h1, SHADE, rnd, lit, inside=("", what))
        I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, SHADE, rnd)
    for s0, s1, h0, h1, what in UPPER:
        I.window(d, f, s0, s1, h0, h1, SHADE, rnd, lit, inside=("", ""), dim=0.5 if what == "dim" else 0.2, shut=what == "shut")
        I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, SHADE, rnd)
    door(d, rnd, lit, angle)
    board(d, f, (UW - 0.9, SILL), (UW - 1.1, E - 0.3), 2.0, SHADE - 0.08, rnd)
    board(d, f, (STONE_U + 0.6, G + 1.2), (STONE_U + 0.8, E - 0.3), 1.6, SHADE - 0.04, rnd)
    # Meal dust up the boards either side of the doors, where sacks are set
    # down and slapped.
    for s in (DOOR[0] - 2.6, DOOR[1] + 2.4):
        for _ in range(4):
            blob(d, f, s + rnd.uniform(-1.4, 1.4), SILL + abs(rnd.gauss(0, 2.4)), rnd.uniform(0.5, 1.4), rnd.uniform(0.4, 1.0),
                 B.ramp(FLOUR, rnd.uniform(0.0, 0.35)), rnd, 6)
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.8, SHADE - 0.06, rnd, vertical=False)


# ---------------------------------------------------------------- the race and the wheel

def race(d, rnd):
    """The race along the west end, as far as the art reaches (the terrain
    carries it on to the lake and the river): dark water between the stone
    and the oak lining, the flow streaked toward the front; where it runs out
    past the lining a fan of ripples."""
    pts = [gp(-0.2, RV0, 0), gp(-0.2, RV1, 0), gp(ROUT, RV1, 0), gp(ROUT, RV0, 0)]
    d.polygon(sc(pts), fill=B.ramp(WATER, 0.12))
    d.polygon(sc([gp(ROUT + 2.0, RV0, 0), gp(ROUT + 2.0, RV1, 0), gp(ROUT, RV1, 0), gp(ROUT, RV0, 0)]), fill=B.ramp(WATER, 0.0))
    for _ in range(46):
        v, u = rnd.uniform(RV0, RV1), rnd.uniform(ROUT + 2.2, -0.8)
        d.line(sc([gp(u, v, 0), gp(u + rnd.uniform(-0.2, 0.2), v - rnd.uniform(1.5, 4.0), 0)]),
               fill=B.ramp(WATER, rnd.uniform(0.3, 0.5)), width=width(0.3))
    for k in range(5):
        r_ = 2.0 + k * 1.8
        arc = [gp((WIN + ROUT) / 2 + r_ * 0.9 * math.cos(a), RV0 - r_ * math.sin(a), 0)
               for a in [math.pi * j / 10 for j in range(1, 10)]]
        d.line(sc(arc), fill=B.ramp(WATER, 0.5 - 0.06 * k), width=width(0.3))
    # The stone curb carrying the inner side on past the mill's ends.
    for v0, v1 in ((RV0, 0.0), (VD, RV1)):
        stone_wall(d, gable(0.6), VD - v1, VD - v0, 0, 2.6, LIGHT - 0.06, random.Random(int(v0 * 7 + 3)), wet=1.2)


def race_wall(d, rnd):
    """The race's outer lining, in front of the wheel's foot: oak planks on
    their edge between posts, three courses and a cap, wet and weedy at the
    waterline; posts driven at the wheel's ends and the gate."""
    f = gable(ROUT)
    s0, s1 = VD - RV1, VD - RV0
    hh = 4.2
    quad(d, f, s0, s1, 0, hh, B.ramp(I.OAK, 0.45))
    for h0, h1 in ((0.0, 1.4), (1.4, 2.8), (2.8, hh)):
        s = s0
        while s < s1:
            w = rnd.uniform(6, 13)
            b = min(s1, s + w)
            t = 0.48 + rnd.uniform(-0.1, 0.1) - (0.16 if h0 == 0 else 0.0)
            d.polygon(sc([f(s + 0.1, h0 + 0.1), f(b - 0.1, h0 + 0.1 + rnd.uniform(-0.1, 0.1)), f(b - 0.1, h1 - 0.05), f(s + 0.1, h1 - 0.05)]),
                      fill=B.ramp(I.OAK, t))
            d.line(sc([f(s + 0.1, h1 - 0.1), f(b - 0.1, h1 - 0.1)]), fill=B.ramp(I.OAK, t + 0.2), width=width(0.3))
            s = b
    d.polygon(sc([gp(ROUT, RV0, hh), gp(ROUT, RV1, hh), gp(ROUT - 1.6, RV1, hh), gp(ROUT - 1.6, RV0, hh)]), fill=B.ramp(I.WOOD, 0.62))
    d.line(sc([gp(ROUT - 1.6, RV0, hh), gp(ROUT - 1.6, RV1, hh)]), fill=B.ramp(I.OAK, 0.1), width=width(0.4))
    for v in (RV0 + 1.0, WV - WR - 1.5, WV - WR * 0.4, WV + WR * 0.4, WV + WR + 1.5, GV, RV1 - 1.0):
        board(d, f, (VD - v, -0.3), (VD - v + rnd.uniform(-0.2, 0.2), hh + 1.4), 1.6, 0.5, rnd, pal=I.OAK)
    for _ in range(22):
        s = rnd.uniform(s0, s1)
        blob(d, f, s, 0.4, rnd.uniform(0.8, 2.0), rnd.uniform(0.3, 0.8), B.ramp(SLIME, rnd.uniform(0.2, 1.0)), rnd, 6)


def gate(d, rnd, up):
    """The sluice gate across the race upstream of the wheel: two oak posts
    and a head beam, the gate a plank shutter sliding between them, its iron
    rack up through the head to a pinion and a handle. up: lifted (the wheel
    driven), else shut, the river leaking white under and through it; None:
    the frame alone (the building's own frames: the wheel sheet draws the
    gate)."""
    u0, u1 = WIN + 0.6, ROUT + 0.4
    f = front(GV)
    top = GATE_TOP
    lift = 7.0 if up else 0.0
    for u in (u0, u1):
        board(d, f, (u, -0.5), (u + rnd.uniform(-0.15, 0.15), top), 1.6, 0.38 if u == u0 else 0.5, rnd, pal=I.OAK)
    board(d, f, (u1 - 1.2, top - 0.7), (u0 + 1.2, top - 0.4), 1.8, 0.55, rnd, pal=I.OAK, vertical=False)
    if up is None:
        return
    g0, g1 = lift + 0.0, lift + 8.5
    for k in range(3):
        a = u1 + (u0 - u1) * k / 3 + 0.1
        b = u1 + (u0 - u1) * (k + 1) / 3 - 0.1
        quad(d, f, min(a, b), max(a, b), g0, g1, B.ramp(I.OAK, 0.4 + 0.05 * k))
    quad(d, f, u1, u0, g0, g0 + 2.6, B.ramp(SLIME, 0.4))
    d.line(sc([f(u1, g1), f(u0, g1)]), fill=B.ramp(I.OAK, 0.62), width=width(0.35))
    m = (u0 + u1) / 2
    d.line(sc([f(m, g1), f(m, top + 3.5 + lift * 0.4)]), fill=B.ramp(I.IRON, 0.35), width=width(0.8))
    for k in range(4):
        hh = g1 + 1.0 + k * 1.4
        if hh < top + 3.0 + lift * 0.4:
            d.line(sc([f(m - 0.5, hh), f(m + 0.5, hh)]), fill=B.ramp(I.IRON, 0.6), width=width(0.3))
    d.line(sc([f(m - 2.0, top + 1.6), f(m + 2.2, top + 1.8)]), fill=B.ramp(I.IRON, 0.25), width=width(0.7))


def water_at_gate(d, up, step):
    """What comes past the gate: lifted, a smooth fall of water down the race
    to the wheel; shut, a leak spurting under it and a thread through a gap
    between two planks."""
    u0, u1 = WIN + 0.6, ROUT + 0.4
    if up:
        for k in range(12):
            u = u1 + (u0 - u1) * (k + 0.5) / 12
            t = 0.42 + 0.3 * ((k * 7 + step % WHEEL_STEPS * 3) % 5) / 5
            d.line(sc([gp(u, GV, 0.3), gp(u, GV - 3.0, 0.1)]), fill=B.ramp(WATER, t), width=width(0.6))
    else:
        r = random.Random(step % WHEEL_STEPS * 31 + 7)
        for k in range(4):
            u = u1 + (u0 - u1) * r.uniform(0.15, 0.85)
            d.line(sc([gp(u, GV, 0.3), gp(u + r.uniform(-0.3, 0.3), GV - r.uniform(1.0, 2.6), 0.1)]),
                   fill=B.ramp(WATER, r.uniform(0.55, 0.8)), width=width(0.35))
        u = u1 + (u0 - u1) * 0.62
        d.line(sc([gp(u, GV, 3.6), gp(u, GV - 0.8, 1.8), gp(u, GV - 1.4, 0.2)]), fill=B.ramp(WATER, 0.7), width=width(0.3))


def wheel(d, angle, up, step):
    """The great undershot wheel: two oak rims (the far one by the wall, the
    near one out over the race), each ring two felloes thick, ARMS arms each
    from the iron-hooped hub on the shaft, FLOATS paddle boards across between
    the rims standing out past them, a brace between each pair. It turns with
    the water: its foot runs downstream (to the front), so the angle falls as
    it turns. Every part is cut at the river's surface (h 0): what is under it
    does not show. White water where the floats strike it when driven."""
    r_rim = WR - 3.6

    def at(u, ang, rr):
        return gp(u, WV + rr * math.cos(ang), WH + rr * math.sin(ang))

    def reach(ang, r0, r1):
        s = math.sin(ang)
        if s < 0:
            r1 = min(r1, -WH / s)
        return r0, r1

    def ring(u, rr, col, wd, k0=0, k1=144, n=144):
        run = []
        for k in range(k0, k1 + 1):
            a = 2 * math.pi * k / n
            if WH + rr * math.sin(a) < 0.0:
                if len(run) > 1:
                    d.line(sc(run), fill=col, width=width(wd))
                run = []
            else:
                run.append(at(u, a, rr))
        if len(run) > 1:
            d.line(sc(run), fill=col, width=width(wd))

    def spoke(u, a, col, wd, r0=1.6):
        r0, r1 = reach(a, r0, r_rim)
        if r1 > r0:
            d.line(sc([at(u, a, r0), at(u, a, r1)]), fill=col, width=width(wd))

    base = math.radians(angle)
    # The far rim and its arms, in the end's shadow.
    ring(WIN, r_rim, B.ramp(I.WOOD, 0.2), 1.8)
    ring(WIN, r_rim - 1.6, B.ramp(I.WOOD, 0.14), 0.6)
    for k in range(ARMS):
        spoke(WIN, base + 2 * math.pi * k / ARMS, B.ramp(I.WOOD, 0.14), 1.2)
    # The shaft from the wall out through both hubs.
    d.line(sc([gp(0.2, WV, WH), gp(WOUT - 2.2, WV, WH)]), fill=B.ramp(I.OAK, 0.3), width=width(2.6))
    d.line(sc([gp(0.2, WV, WH + 0.9), gp(WOUT - 2.2, WV, WH + 0.9)]), fill=B.ramp(I.OAK, 0.5), width=width(0.5))
    # The floats, far side first, each from the rim to its tip, its face lit
    # as it turns toward the light; the start bracing it to the rims.
    floats = [base + 2 * math.pi * k / FLOATS + math.pi / FLOATS for k in range(FLOATS)]
    for a in sorted(floats, key=lambda a: -math.cos(a)):
        r0, r1 = reach(a, r_rim - 2.2, WR)
        if r1 <= r0 + 0.2:
            continue
        face = 0.48 + 0.3 * math.sin(a + 0.6)
        pts = [at(WIN + 0.3, a, r0), at(WOUT - 0.3, a, r0), at(WOUT - 0.3, a, r1), at(WIN + 0.3, a, r1)]
        d.polygon(sc(pts), fill=B.ramp(I.WOOD, face))
        d.line(sc([at(WOUT - 0.3, a, r0), at(WOUT - 0.3, a, r1)]), fill=B.ramp(I.OAK, 0.08), width=width(0.5))
        if r1 >= WR - 0.01:
            d.line(sc([at(WIN + 0.3, a, r1), at(WOUT - 0.3, a, r1)]), fill=B.ramp(I.WOOD, face + 0.2), width=width(0.4))
        if r0 <= r_rim - 2.0:
            d.line(sc([at((WIN + WOUT) / 2, a, r0), at((WIN + WOUT) / 2, a - 0.12, r_rim - 0.4)]), fill=B.ramp(I.OAK, 0.25), width=width(0.4))
    # The near rim, its arms, the hub with its iron hoops and wedges.
    u = WOUT
    for k in range(ARMS):
        a = base + 2 * math.pi * k / ARMS
        spoke(u, a, B.ramp(I.WOOD, 0.4), 1.5)
        spoke(u, a, B.ramp(I.WOOD, 0.64), 0.4)
    ring(u, r_rim + 1.0, B.ramp(I.OAK, 0.05), 0.7)
    ring(u, r_rim, B.ramp(I.WOOD, 0.36), 2.0)
    ring(u, r_rim - 1.5, B.ramp(I.WOOD, 0.24), 0.5)
    ring(u, r_rim + 0.6, B.ramp(I.WOOD, 0.78), 0.5, 30, 78)
    # The felloes' joints round the rim.
    for k in range(ARMS * 2):
        a = base + math.pi * k / ARMS + 0.1
        r0, r1 = reach(a, r_rim - 1.0, r_rim + 1.0)
        if r1 > r0 + 0.5:
            d.line(sc([at(u, a, r0), at(u, a, r1)]), fill=B.ramp(I.OAK, 0.12), width=width(0.35))
    hub = [at(u - 0.2, base + math.pi / 8 + math.pi / 4 * k, 3.0) for k in range(9)]
    d.polygon(sc(hub), fill=B.ramp(I.WOOD, 0.42))
    d.line(sc(hub), fill=B.ramp(I.IRON, 0.3), width=width(0.5))
    hub2 = [at(u - 0.3, base + math.pi / 8 + math.pi / 4 * k, 1.8) for k in range(9)]
    d.line(sc(hub2), fill=B.ramp(I.IRON, 0.2), width=width(0.4))
    x, y = gp(u - 0.5, WV, WH)
    d.ellipse(((x - 0.9) * P.S, (y - 0.9) * P.S, (x + 0.9) * P.S, (y + 0.9) * P.S), fill=B.ramp(I.IRON, 0.15))
    # The water about the foot.
    r = random.Random(step % WHEEL_STEPS * 17 + (3 if up else 11))
    n = 56 if up else 10
    for _ in range(n):
        v = WV + r.gauss(-2.5 if up else 0.0, WR * (0.26 if up else 0.18))
        uu = r.uniform(WOUT - 0.3, WIN + 0.1)
        x, y = gp(uu, v, 0.1)
        rr = r.uniform(0.3, 0.9) if up else r.uniform(0.25, 0.5)
        d.ellipse(((x - rr) * P.S, (y - rr * 0.5) * P.S, (x + rr) * P.S, (y + rr * 0.5) * P.S),
                  fill=B.ramp(WATER, r.uniform(0.55, 0.85) if up else r.uniform(0.45, 0.65)))
    if up:
        for _ in range(12):
            v0 = WV - WR * 0.6 - r.uniform(-1, 3)
            uu = r.uniform(WOUT, WIN)
            d.line(sc([gp(uu, v0, 0.05), gp(uu, v0 - r.uniform(2, 5), 0.05)]), fill=B.ramp(WATER, r.uniform(0.5, 0.75)), width=width(0.35))


# ---------------------------------------------------------------- the doors and the lucam

def leaf(d, at, top, tone, rnd):
    """One door leaf: three boards on a face mapped by at(t, h) (t from the
    hinge 0 to the meeting edge 1), ledged and braced, strap hinges."""
    cuts = [0.0, 0.34, 0.67, 1.0]
    for k in range(3):
        a, b = cuts[k] + 0.02, cuts[k + 1] - 0.02
        t = tone + (0.03, -0.05, 0.06)[k]
        foot = SILL + 0.3 + rnd.uniform(0, 0.3)
        d.polygon(sc([at(a, foot), at(b, foot), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(I.TRIM, t))
        d.line(sc([at(a, foot + 0.4), at(a, top - 0.5)]), fill=B.ramp(I.TRIM, t + 0.16), width=width(0.35))
    for h in (SILL + 4.0, top - 4.0):
        d.polygon(sc([at(0.04, h - 0.8), at(0.96, h - 0.8), at(0.96, h + 0.8), at(0.04, h + 0.8)]), fill=B.ramp(I.TRIM, tone + 0.1))
        d.line(sc([at(0.04, h + 0.8), at(0.96, h + 0.8)]), fill=B.ramp(I.TRIM, tone + 0.26), width=width(0.3))
        d.line(sc([at(-0.02, h), at(0.6, h + 0.2)]), fill=B.ramp(I.IRON, 0.2), width=width(0.8))
    d.line(sc([at(0.1, SILL + 4.8), at(0.9, top - 4.8)]), fill=B.ramp(I.TRIM, tone + 0.12), width=width(1.2))
    for _ in range(3):
        blob(d, at, rnd.uniform(0.15, 0.85), SILL + abs(rnd.gauss(0, 1.6)), rnd.uniform(0.04, 0.08), rnd.uniform(0.4, 0.8),
             B.ramp(I.TRIM, tone + 0.22), rnd, 6)


def doorway():
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, SILL), f(u1 + 0.1, SILL), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def swung(angle):
    """The two leaves swung `angle` degrees in on their jambs' hinges."""
    u0, u1, _top = DOOR
    wide = (u1 - u0) / 2
    turn = math.radians(angle)

    def west(t, h):
        return gp(u0 + t * wide * math.cos(turn), t * wide * math.sin(turn), h)

    def east(t, h):
        return gp(u1 - t * wide * math.cos(turn), t * wide * math.sin(turn), h)
    return west, east


def open_door(d, lit, angle):
    """The doors standing `angle` degrees open, in: the mill beyond, dim, the
    meal ark's end and a sack in the gloom and white dust on the floor, or
    lamplit; the leaves' edges against the dark."""
    u0, u1, top = DOOR
    f = front(0)
    if lit:
        for k in range(6):
            a, b = SILL + (top - SILL) * k / 6, SILL + (top - SILL) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(I.LIT, 0.62 - 0.1 * k))
        quad(d, f, u0, u1, SILL, SILL + 3.0, B.ramp(I.WARM, 0.5))
    else:
        quad(d, f, u0, u1, SILL, top, B.ramp(I.TRIM, 0.06))
        d.polygon(sc([f(u0, SILL), f(u1, SILL), f(u1 - 1.0, SILL + 5.0), f(u0 + 1.2, SILL + 5.0)]), fill=B.ramp(FLOUR, 0.0))
        quad(d, f, u1 - 3.8, u1 - 0.6, SILL + 3.0, SILL + 9.0, B.ramp(SACK, 0.25))
        quad(d, f, u0 + 0.6, u0 + 4.0, SILL + 4.0, SILL + 10.0, B.ramp(I.WOOD, 0.2))
    turn = math.radians(angle)
    shade = 0.5 - 0.2 * math.sin(turn)
    west, east = swung(angle)
    for at, seed in ((east, 4), (west, 3)):
        leaf(d, at, top, shade, random.Random(seed))
        d.line(sc([at(1.0, SILL + 0.3), at(1.0, top - 0.4)]), fill=B.ramp(I.TRIM, 0.05), width=width(0.6))


def leaf_points(angle):
    top = DOOR[2]
    return [at(t, h) for at in swung(angle) for t in (0.0, 1.0) for h in (SILL, top)]


def door(d, rnd, lit=False, angle=0):
    """The doors: grey boards, ledged and braced, iron straps; a heavy casing
    and lintel; a stone step worn hollow and white with meal, the ground
    before it beaten bare and floury. `angle` above 0: that far open, in."""
    u0, u1, top = DOOR
    m = (u0 + u1) / 2
    f = front(0)
    pts = [gp(u0 - 3.0, 0, 0.1), gp(u1 + 3.0, 0, 0.1)]
    for k in range(8, -1, -1):
        pts.append(gp(u0 - 2.0 + (u1 - u0 + 4.0) * k / 8, -7.0 - rnd.uniform(0, 3.0) * math.sin(math.pi * k / 8), 0.1))
    d.polygon(sc(pts), fill=B.ramp(EARTH, 0.7))
    x, y = gp(m, -3.0, 0.1)
    d.ellipse(((x - 5.0) * P.S, (y - 1.6) * P.S, (x + 5.0) * P.S, (y + 1.6) * P.S), fill=B.ramp(EARTH, 0.95))
    for _ in range(8):
        x, y = gp(rnd.uniform(u0, u1), -rnd.uniform(0.6, 5.0), 0.1)
        rr = rnd.uniform(0.3, 0.6)
        d.ellipse(((x - rr) * P.S, (y - rr * 0.5) * P.S, (x + rr) * P.S, (y + rr * 0.5) * P.S), fill=B.ramp(FLOUR, rnd.uniform(0.0, 0.35)))
    board(d, f, (u0 - 1.2, SILL), (u0 - 1.1, top + 1.0), 2.2, SHADE + 0.04, rnd)
    board(d, f, (u1 + 1.1, SILL), (u1 + 1.2, top + 1.0), 2.2, SHADE, rnd)
    board(d, f, (u0 - 3.0, top + 1.8), (u1 + 3.0, top + 2.1), 2.6, SHADE + 0.06, rnd, vertical=False)
    quad(d, f, u0 - 0.2, u1 + 0.2, SILL, top + 0.3, B.ramp(I.TRIM, 0.08))
    leaf(d, lambda t, h: f(u0 + (m - u0) * t, h), top, 0.42, random.Random(1))
    leaf(d, lambda t, h: f(u1 - (u1 - m) * t, h), top, 0.38, random.Random(2))
    d.line(sc([f(m, SILL + 0.3), f(m, top)]), fill=B.ramp(I.TRIM, 0.0), width=width(0.45))
    d.line(sc([f(m - 2.4, 16.0), f(m + 2.6, 16.0)]), fill=B.ramp(I.IRON, 0.25), width=width(0.7))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, SILL, SILL + 0.8, B.ramp(I.LIT, 0.7))
        d.line(sc([f(m, SILL + 1.0), f(m, top * 0.5)]), fill=B.ramp(I.WARM, 0.5), width=width(0.4))
    # The step: a long fieldstone slab, hollowed and white where feet cross.
    t0, t1 = gp(u0 - 2.0, -2.4, SILL), gp(u1 + 2.0, -2.4, SILL)
    t2, t3 = gp(u1 + 2.0, 0, SILL), gp(u0 - 2.0, 0, SILL)
    d.polygon(sc([t0, t1, (t1[0], t1[1] + SILL), (t0[0], t0[1] + SILL)]), fill=B.ramp(I.STONE, 0.4))
    d.polygon(sc([t0, t1, t2, t3]), fill=B.ramp(I.STONE, 0.62))
    c0, c1 = gp(u0 + 1.6, -1.4, SILL), gp(u1 - 1.6, -0.8, SILL)
    d.line(sc([c0, c1]), fill=B.ramp(I.WARM, 0.6) if lit else B.ramp(FLOUR, 0.25), width=width(0.8))
    if angle:
        open_door(d, lit, angle)


def lucam(d, sd, rnd, lit=False):
    """The lucam over the doors: the hoist's housing jutting out from under
    the eave on two brackets, clapboarded, with its own little gable roof; a
    pair of loading doors in its face (one open, the dark inside, a candle by
    night), the hoist beam out through its gable with the sheave, and the
    chain down to a sack half hoisted."""
    u0, u1, out, foot = LUCAM
    top = E + 1.0
    ridge = top + 8.0
    m = (u0 + u1) / 2
    face = front(-out)
    # Brackets under it, from the wall out to its front corners.
    for u in (u0 + 1.0, u1 - 1.0):
        d.line(sc([gp(u, 0, foot - 8.0), gp(u, -out + 0.6, foot + 0.2)]), fill=B.ramp(I.OAK, 0.3), width=width(1.4))
    # Its floor's underside, its west side (lit), its face (shade).
    d.polygon(sc([gp(u0, 0, foot), gp(u1, 0, foot), gp(u1, -out, foot), gp(u0, -out, foot)]), fill=B.ramp(I.OAK, 0.2))
    side = lambda s, h: gp(u0, -s, h)     # noqa: E731  s from the wall (0) out
    d.polygon(sc([side(0, foot), side(out, foot), side(out, top), side(out / 2, ridge), side(0, ridge)]), fill=B.ramp(I.CLAP, LIGHT - 0.2))
    I.clapboards(d, lambda s, h: gp(u0, -(out - s), h), 0, out, foot, top, LIGHT - 0.06, random.Random(rnd.random()))
    I.clapboards(d, face, u0, u1, foot, top, SHADE, random.Random(rnd.random()),
                 [face(u0, foot), face(u1, foot), face(u1, top), face(m, ridge), face(u0, top)])
    board(d, face, (u0 + 0.3, foot), (u0 + 0.4, top), 1.4, SHADE + 0.04, rnd)
    board(d, face, (u1 - 0.4, foot), (u1 - 0.3, top), 1.4, SHADE - 0.06, rnd)
    # The loading doors: the east leaf open back against the face, the west
    # one shut, the dark of the loft between.
    d0, d1, h0, h1 = m - 4.0, m + 4.0, foot + 1.6, top - 2.0
    quad(d, face, d0, d1, h0, h1, B.ramp(I.TRIM, 0.04))
    if lit:
        quad(d, face, m - 0.4, d1 - 0.6, h0 + 0.6, h1 - 1.0, B.ramp(I.LIT, 0.35))
        x, y = face(d1 - 1.6, h0 + 2.0)
        d.ellipse(((x - 0.5) * P.S, (y - 0.9) * P.S, (x + 0.5) * P.S, (y + 0.2) * P.S), fill=B.ramp(I.LIT, 0.95))
    quad(d, face, d0, m - 0.3, h0, h1, B.ramp(I.TRIM, 0.36))
    for k in range(1, 3):
        s = d0 + (m - 0.3 - d0) * k / 3
        d.line(sc([face(s, h0 + 0.2), face(s, h1 - 0.2)]), fill=B.ramp(I.TRIM, 0.2), width=width(0.3))
    quad(d, face, d1 + 0.2, d1 + 3.6, h0, h1, B.ramp(I.TRIM, 0.3))
    board(d, face, (d0 - 1.4, h1 + 0.8), (d1 + 1.4, h1 + 1.0), 1.6, SHADE + 0.04, rnd, vertical=False)
    # The roof: two short slopes of shingles over the face, the west one lit.
    rp = gp(u0 - 1.2, -out - 1.2, top - 0.4), gp(m, -out - 1.2, ridge + 1.0), gp(u1 + 1.2, -out - 1.2, top - 0.4)
    back = gp(m, 0, ridge + 1.0)
    d.polygon(sc([rp[0], rp[1], back, gp(u0 - 1.2, 0, top - 0.4)]), fill=B.ramp(I.SHINGLE, 0.62))
    d.polygon(sc([rp[1], rp[2], gp(u1 + 1.2, 0, top - 0.4), back]), fill=B.ramp(I.SHINGLE, 0.3))
    for k in range(1, 5):
        t = k / 5
        a, b = lerp(rp[0], rp[1], t), lerp(gp(u0 - 1.2, 0, top - 0.4), back, t)
        d.line(sc([a, b]), fill=B.ramp(I.SHINGLE, 0.42), width=width(0.35))
        a, b = lerp(rp[2], rp[1], t), lerp(gp(u1 + 1.2, 0, top - 0.4), back, t)
        d.line(sc([a, b]), fill=B.ramp(I.SHINGLE, 0.15), width=width(0.35))
    I.rough_line(d, [rp[0], rp[1], rp[2]], B.ramp(I.TRIM, 0.6), 1.2, rnd)
    # The hoist beam out through the gable, the sheave, the chain and a sack
    # half way up on it.
    bh = ridge - 3.0
    d.line(sc([gp(m, -out + 1.0, bh), gp(m, -out - 6.0, bh)]), fill=B.ramp(I.OAK, 0.45), width=width(1.6))
    x, y = gp(m, -out - 5.2, bh - 1.4)
    d.ellipse(((x - 1.2) * P.S, (y - 1.2) * P.S, (x + 1.2) * P.S, (y + 1.2) * P.S), fill=B.ramp(I.OAK, 0.25))
    d.ellipse(((x - 0.4) * P.S, (y - 0.4) * P.S, (x + 0.4) * P.S, (y + 0.4) * P.S), fill=B.ramp(I.IRON, 0.4))
    hy = foot - 4.0
    chain = [gp(m + 0.25 * math.sin(k), -out - 5.2, bh - 2.4 - (bh - 2.4 - hy) * k / 10) for k in range(11)]
    d.line(sc(chain), fill=B.ramp(I.IRON, 0.45), width=width(0.4))
    sack(d, sd, m, -out - 5.2, hy - 7.0, random.Random(41), tone=0.56, tall=7.0, wide=4.4)


# ---------------------------------------------------------------- the roof

def roof(d, rnd):
    """The front slope, its ridge sagging a little and its eave wavering, a
    patch of newer shingles; the verge over the west end with the back
    slope's end seen past it."""
    e0, e1 = gp(-OV, -OV, E - 1.4), gp(UW + OV, -OV, E - 1.4)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.6 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 13)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.8 * math.sin(s_ * 9 + 0.4) + 0.3 * math.sin(s_ * 23)), ridge(s_), t)

    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.6), gp(0, 0, E - 3.0)]), fill=B.ramp(I.CLAP, 0.1))
    g, f = gable(0), gable(-OV)
    apex = f(VD - RV, E + PEAK + 2.0)
    back_end = f(-OV, E - 1.8)
    d.polygon(sc([g(VD - RV, E + PEAK), g(0, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.35))
    I.slope_shingles(d, at, 18, 34, rnd, gone=0.006, moss=9, newer=0.04)
    I.rough_line(d, [ridge(k / 14) for k in range(15)], B.ramp(I.SHINGLE, 0.75), 1.4, rnd, 3, 0.12)
    for end in (f(VD + OV, E - 1.8), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.62), 2.2, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.85), 0.5, rnd)


# ---------------------------------------------------------------- the yard

def lantern(d, lit=False):
    """An iron lantern on a hook east of the doors; lit, its horn panes glow."""
    f = front(-1.6)
    s, h = DOOR[1] + 4.6, DOOR[2] - 4.0
    d.line(sc([gp(s, 0, h + 3.0), f(s, h + 3.0), f(s, h + 1.4)]), fill=B.ramp(I.IRON, 0.3), width=width(0.5))
    x, y = f(s, h)
    d.polygon(sc([(x - 1.4, y - 1.2), (x + 1.4, y - 1.2), (x + 0.4, y - 2.2), (x - 0.4, y - 2.2)]), fill=B.ramp(I.IRON, 0.3))
    d.rectangle(((x - 1.3) * P.S, (y - 1.2) * P.S, (x + 1.3) * P.S, (y + 2.6) * P.S), fill=B.ramp(I.IRON, 0.15))
    d.rectangle(((x - 0.8) * P.S, (y - 0.7) * P.S, (x + 0.8) * P.S, (y + 2.1) * P.S), fill=B.ramp(I.LIT, 0.95) if lit else B.ramp(I.CREAM, 0.25))
    d.rectangle(((x - 1.3) * P.S, (y + 2.6) * P.S, (x + 1.3) * P.S, (y + 3.2) * P.S), fill=B.ramp(I.IRON, 0.3))


def sack(d, sd, u, v, h, rnd, tone=0.55, tall=6.6, wide=4.2, lean=0.0, floury=False):
    """A sack of grain stood up: a full round belly slumping at the foot, the
    shoulders falling in to a neck gathered and tied with cord, the ears of
    the cloth standing up over the tie; lit down its west side, a crease or
    two across it. floury: dusted white (meal, not grain)."""
    f = front(v)
    prof = [(0.0, 1.0), (0.12, 1.08), (0.35, 1.1), (0.55, 1.0), (0.7, 0.78), (0.8, 0.4), (0.86, 0.26),
            (0.9, 0.36), (0.97, 0.42), (1.0, 0.2)]
    half = wide / 2
    right = [f(u + half * w + lean * t, h + tall * t) for t, w in prof]
    left = [f(u - half * w + lean * t, h + tall * t) for t, w in prof]
    d.polygon(sc(right + left[::-1]), fill=B.ramp(SACK, tone))
    lit_side = [f(u - half * w * 0.95 + lean * t, h + tall * t) for t, w in prof[:6]] + \
               [f(u - half * w * 0.35 + lean * t, h + tall * t) for t, w in prof[5::-1]]
    d.polygon(sc(lit_side), fill=B.ramp(SACK, tone + 0.16))
    shade_side = [f(u + half * w + lean * t, h + tall * t) for t, w in prof[:6]] + \
                 [f(u + half * w * 0.5 + lean * t, h + tall * t) for t, w in prof[5::-1]]
    d.polygon(sc(shade_side), fill=B.ramp(SACK, tone - 0.18))
    d.line(sc(right[:7]), fill=B.ramp(SACK, tone - 0.34), width=width(0.4))
    d.line(sc([f(u - half * 0.3 + lean * 0.86, h + tall * 0.85), f(u + half * 0.3 + lean * 0.86, h + tall * 0.87)]),
           fill=B.ramp(I.CREAM, 0.05), width=width(0.5))
    for _ in range(2):
        a = rnd.uniform(0.2, 0.55)
        d.line(sc([f(u - half * 0.8 + lean * a, h + tall * a), f(u + half * 0.3 + lean * a, h + tall * (a + rnd.uniform(0.05, 0.12)))]),
               fill=B.ramp(SACK, tone - 0.12), width=width(0.3))
    if floury:
        for _ in range(2):
            blob(d, f, u + rnd.uniform(-1.0, 0.6), h + rnd.uniform(0.3, tall * 0.4), rnd.uniform(0.3, 0.6), rnd.uniform(0.2, 0.4),
                 B.ramp(FLOUR, rnd.uniform(0.0, 0.3)), rnd, 6)


def door_sacks(d, sd, rnd):
    """Sacks of meal against the front west of the doors, ground and
    waiting, dusted white."""
    for k, (u, t, tall) in enumerate(((DOOR[0] - 10.5, 0.62, 9.6), (DOOR[0] - 5.4, 0.55, 8.8))):
        x0, y0 = gp(u, -2.4)
        sd.ellipse(((x0 - 1.4) * P.S, (y0 - 0.6) * P.S, (x0 + 4.0) * P.S, (y0 + 1.6) * P.S), fill=210)
        sack(d, sd, u, -2.4, 0.0, random.Random(21 + k), tone=t, tall=tall, wide=5.6, lean=0.3 * k, floury=True)


def cart(d, sd, rnd):
    """An ox cart in the yard east of the doors, come with grain: a plank
    bed on two great spoked wheels, its tongue resting on the ground to the
    east, a stake at each corner, sacks of grain stood in it."""
    u0, u1, v0, v1 = UW - 8.0, UW + 8.0, -16.0, -9.0
    bed = 8.0
    x0, y0 = gp((u0 + u1) / 2, (v0 + v1) / 2)
    sd.ellipse(((x0 - 12.0) * P.S, (y0 - 2.0) * P.S, (x0 + 13.0) * P.S, (y0 + 3.5) * P.S), fill=210)
    cu = (u0 + u1) / 2
    # The far wheel, then the bed, then the near wheel.
    W.wheel(d, front(v1 + 0.6), cu, bed - 0.8, bed - 0.8, rnd, spokes=10, tone=0.45)
    # The tongue: from under the bed out east to the ground.
    m = (v0 + v1) / 2
    d.line(sc([gp(u1 - 2.0, m, bed - 1.0), gp(u1 + 8.0, m, 0.6)]), fill=B.ramp(I.OAK, 0.35), width=width(1.3))
    d.line(sc([gp(u1 - 2.0, m, bed - 0.6), gp(u1 + 8.0, m, 1.0)]), fill=B.ramp(I.OAK, 0.6), width=width(0.4))
    # The bed: its planks from above, its near side, its end.
    d.polygon(sc([gp(u0, v0, bed), gp(u1, v0, bed), gp(u1, v1, bed), gp(u0, v1, bed)]), fill=B.ramp(I.WOOD, 0.5))
    for k in range(1, 4):
        vv = v0 + (v1 - v0) * k / 4
        d.line(sc([gp(u0, vv, bed), gp(u1, vv, bed)]), fill=B.ramp(I.WOOD, 0.35), width=width(0.3))
    sacks_on = ((u0 + 3.0, v1 - 2.0, 0.5, 8.0), (u0 + 8.0, v1 - 2.2, 0.62, 7.4), (u0 + 13.0, v1 - 1.8, 0.46, 8.2),
                (u0 + 5.4, v0 + 2.4, 0.58, 7.6), (u0 + 10.6, v0 + 2.2, 0.52, 7.8))
    for k, (su, sv, t, tall) in enumerate(sacks_on):
        sack(d, sd, su, sv, bed, random.Random(51 + k), tone=t, tall=tall, wide=4.6, lean=0.2 * (k % 3 - 1))
    quad(d, front(v0), u0, u1, bed - 2.4, bed, B.ramp(I.WOOD, 0.62))
    d.line(sc([gp(u0, v0, bed), gp(u1, v0, bed)]), fill=B.ramp(I.WOOD, 0.82), width=width(0.4))
    quad(d, lambda s, h: gp(u0, s, h), v0, v1, bed - 2.4, bed, B.ramp(I.WOOD, 0.7))
    for u, v in ((u0 + 0.6, v0 + 0.3), (u1 - 0.6, v0 + 0.3)):
        board(d, front(v), (u, bed - 2.0), (u + rnd.uniform(-0.3, 0.3), bed + 5.0), 0.9, 0.5, rnd, pal=I.OAK)
    W.wheel(d, front(v0 - 0.6), cu, bed - 0.8, bed - 0.8, rnd, spokes=10, tone=0.62)


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1258
WHEEL_STEPS = 16
TURN = 360.0 / ARMS         # one cycle of the wheel sheet: from one arm to the next


def paint_mill(lit=False, angle=0, step=None, up=True):
    """The mill; step: the wheel at that step of its sheet, with the gate up
    or shut, or None for the building's own frames, which have no wheel and
    no gate shutter (the client always draws them)."""
    lay, d, shade, sd = canvas()
    shadow(sd)
    race(d, random.Random(SEED + 9))
    west_end(d, random.Random(SEED + 1), lit)
    gate(d, random.Random(SEED + 10), up if step is not None else None)
    if step is not None:
        water_at_gate(d, up, step)
        wheel(d, -TURN * step / WHEEL_STEPS, up, step)
    race_wall(d, random.Random(SEED + 11))
    front_wall(d, random.Random(SEED + 3), lit, angle)
    roof(d, random.Random(SEED + 4))
    lucam(d, sd, random.Random(SEED + 12), lit)
    lantern(d, lit)
    door_sacks(d, sd, random.Random(SEED + 5))
    cart(d, sd, random.Random(SEED + 6))
    return lay, shade


def finish(lay, shade):
    """The Inn's finish (plants.shrink, the dithered shadow) with this palette."""
    out = P.shrink(lay, PALETTE, 0.45)
    small = shade.resize((P.FW, P.FH), Image.BOX).load()
    op = out.load()
    for y in range(P.FH):
        for x in range(P.FW):
            if op[x, y][3]:
                continue
            v = small[x, y]
            if v >= 150 or (v >= 70 and (x + y) % 2 == 0):
                op[x, y] = B.SHADOW
    return out


def paint_day(angle=0, step=None, up=True):
    lay, shade = paint_mill(angle=angle, step=step, up=up)
    return finish(lay, shade)


def paint_lit(angle=0, step=None, up=True):
    """The day frame with what the lit paint changes laid over it."""
    day = paint_day(angle, step, up)
    lit_lay, _ = paint_mill(lit=True, angle=angle, step=step, up=up)
    dark_lay, _ = paint_mill(angle=angle, step=step, up=up)
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(I.snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")
DOOR_ANGLES = (70, 100, 122)    # in, each leaf on its own jamb


def build_sheet():
    frames = [paint_day(), paint_lit()]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


def _box(pts, pad):
    xs = [x for x, _ in pts]
    ys = [y for _, y in pts]
    return (math.floor(min(xs)) * DENSITY - pad * DENSITY, math.floor(min(ys)) * DENSITY - pad * DENSITY,
            math.ceil(max(xs)) * DENSITY + pad * DENSITY, math.ceil(max(ys)) * DENSITY + pad * DENSITY)


def door_box():
    P.use_frame(FW, FH, density=DENSITY)
    return _box(doorway() + [p for a in DOOR_ANGLES for p in leaf_points(a)], 1)


def wheel_box():
    """The wheel, the gate and its rack, the water they churn: every float's
    tip at every angle, the gate lifted, and two pack px round."""
    P.use_frame(FW, FH, density=DENSITY)
    pts = []
    for k in range(64):
        a = 2 * math.pi * k / 64
        for u in (WIN, WOUT - 0.3):
            pts.append(gp(u, WV + WR * math.cos(a), WH + WR * math.sin(a)))
    pts += [gp(u, GV, GATE_TOP + 3.5 + 7.0 * 0.4 + 0.5) for u in (WIN + 0.6, ROUT + 0.4)]
    pts += [gp(u, v, 0) for u in (WIN + 0.6, ROUT) for v in (WV - WR - 6.0, GV)]
    return _box(pts, 2)


def door_frames():
    box = door_box()
    out = []
    for paint in (paint_day, paint_lit):
        shut = paint()
        out.append((shut, [(full, full.crop(box)) for full in (paint(a) for a in DOOR_ANGLES)]))
    return out


def build_door_sheet(frames=None):
    frames = frames or door_frames()
    fw, fh = frames[0][1][0][1].size
    sheet = Image.new("RGBA", (fw * len(DOOR_ANGLES), fh * 2), (0, 0, 0, 0))
    for j, (_shut, steps) in enumerate(frames):
        for i, (_full, cut) in enumerate(steps):
            sheet.paste(cut, (i * fw, j * fh))
    return sheet


# The wheel sheet's rows, top to bottom: (look, gate up).
WHEEL_ROWS = (("default", True), ("default", False), ("lit", True), ("lit", False))


def wheel_frames():
    """For each row, the building's own frame and the wheel's steps: (full
    frame, its crop to the wheel box)."""
    box = wheel_box()
    out = []
    for look, up in WHEEL_ROWS:
        paint = paint_day if look == "default" else paint_lit
        out.append((paint(), [(full, full.crop(box)) for full in (paint(step=k, up=up) for k in range(WHEEL_STEPS))]))
    return out


def build_wheel_sheet(frames=None):
    frames = frames or wheel_frames()
    fw, fh = frames[0][1][0][1].size
    sheet = Image.new("RGBA", (fw * WHEEL_STEPS, fh * len(WHEEL_ROWS)), (0, 0, 0, 0))
    for j, (_base, steps) in enumerate(frames):
        for i, (_full, cut) in enumerate(steps):
            sheet.paste(cut, (i * fw, j * fh))
    return sheet


# The catalog's anchor, frame px: the middle of the mill's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1258).
ANCHOR_PX = (158, 239)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1258-mill-building_up.sql")
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")
ASSET_ID = "1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61"


def at_anchor(box):
    x0, y0, x1, y1 = box
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def door_at():
    """Where the door box lies from the anchor, world px, and its size: the
    client's MILL_DOOR_AT and MILL_DOOR_FRAME."""
    return at_anchor(door_box())


def wheel_at():
    """Where the wheel box lies from the anchor, world px, and its size: the
    client's MILL_WHEEL_AT and MILL_WHEEL_FRAME."""
    return at_anchor(wheel_box())


def check(out_dir):
    """The sheets are exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor; an open door and a turning wheel change nothing
    outside their boxes, and the boxes do not meet; where a wheel step is
    clear, the building under it is clear too, so nothing of the building's
    own shows through; the client draws the door and the wheel where the art
    has them."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, "mill.png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("mill: the saved sheet differs from a fresh paint (rerun mill.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("mill: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("mill %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("mill: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    text = open(MIGRATION, encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(mill_art, '%s', 'res://assets/structures/mill.png', %d, 0, %d, %d, 1, 0)" % (name, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    dbox, wbox = door_box(), wheel_box()
    if not (dbox[2] <= wbox[0] or wbox[2] <= dbox[0] or dbox[3] <= wbox[1] or wbox[3] <= dbox[1]):
        print("mill: the door box %s and the wheel box %s meet" % (dbox, wbox))
        ok = False
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, "mill-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("mill-door: the saved sheet differs from a fresh paint (rerun mill.py)")
        ok = False
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), dbox)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), dbox)
            if other.tobytes() != base.tobytes():
                print("mill-door %s %d: the open door changes the frame outside its box" % (look, angle))
                ok = False
            if full.crop(dbox).tobytes() == shut.crop(dbox).tobytes():
                print("mill-door %s %d: the door does not open" % (look, angle))
                ok = False
    frames = wheel_frames()
    wheel_sheet = Image.open(os.path.join(out_dir, "mill-wheel.png")).convert("RGBA")
    fresh = build_wheel_sheet(frames)
    if wheel_sheet.size != fresh.size or wheel_sheet.tobytes() != fresh.tobytes():
        print("mill-wheel: the saved sheet differs from a fresh paint (rerun mill.py)")
        ok = False
    for (look, up), (own, steps) in zip(WHEEL_ROWS, frames):
        base = own.copy()
        base.paste((0, 0, 0, 0), wbox)
        under = own.crop(wbox).getchannel("A").load()
        for k, (full, cut) in enumerate(steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), wbox)
            if other.tobytes() != base.tobytes():
                print("mill-wheel %s %s %d: the wheel changes the frame outside its box" % (look, up, k))
                ok = False
            a = cut.getchannel("A").load()
            leaks = sum(1 for y in range(cut.height) for x in range(cut.width) if a[x, y] == 0 and under[x, y] != 0)
            if leaks:
                print("mill-wheel %s %s %d: %d px clear over the building's own art" % (look, up, k, leaks))
                ok = False
    (dx, dy), (bw, bh) = door_at()
    (wx, wy), (ww, wh) = wheel_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ('MILL := "%s"' % ASSET_ID, "MILL_DOOR_AT := Vector2(%d, %d)" % (dx, dy),
                  "MILL_DOOR_FRAME := Vector2(%d, %d)" % (bw, bh), "MILL_DOOR_STEPS := %d" % len(DOOR_ANGLES),
                  "MILL_WHEEL_AT := Vector2(%d, %d)" % (wx, wy), "MILL_WHEEL_FRAME := Vector2(%d, %d)" % (ww, wh),
                  "MILL_WHEEL_STEPS := %d" % WHEEL_STEPS):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Mill.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_sheet().save(os.path.join(args.out, "mill.png"))
    build_door_sheet().save(os.path.join(args.out, "mill-door.png"))
    build_wheel_sheet().save(os.path.join(args.out, "mill-wheel.png"))
    print("painted mill; the door box is at", *door_at(), "; the wheel box at", *wheel_at())


if __name__ == "__main__":
    main()
