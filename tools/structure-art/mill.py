"""Paints salem's Mill, Joseph Scott's grist mill on the river (LLM-1258).
Every pixel is drawn here, no pack art.

    python tools/structure-art/mill.py
    python tools/structure-art/mill.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/mill.py --check     # a fresh paint, margins, the anchor, the migration, the client's constants

Writes client/assets/structures/mill.png: two frames (FW x FH pack px drawn
at density 2, shown at render_scale 1), the day look and the lit look (the
front casement lit from the stones inside, the lantern by the door, the light
under the door); mill-wheel.png, the water wheel's turning: WHEEL_STEPS steps
of one turn between two arms across, and down the rows the sluice gate up
(the wheel driven, white water) then shut (a leak through it), the day look
then the lit one, each the wheel box; and mill-door.png, the door's open
steps, as the Inn's. The building's own frames have no wheel in them: the
client (building_doors.gd) always draws the wheel over the building, turning
at its pace while Joseph is in and very slowly while he is out, the gate shut
but leaking. --check holds its constants, and the catalog rows (migration
LLM-1258-mill-building), to the art.

A country grist mill of the 1690s on the river bank: one storey and a loft
under a steep gable of cedar shingles, the frame clapboarded and gone grey,
on a fieldstone sill wall that rises into a stone base at the water's edge.
An undershot wheel stands against the west gable end in a timber race, its
floats dipping into the river that drives it; up the race the sluice gate in
its frame, the rack to lift it. The door in the middle of the front, flour
worn white into its sill and the ground before it; a beam out over the door
with the sack rope on its sheave; one casement west of the door, over the
stones inside (tools/interior-art/mill.py). In the yard, sacks of grain
stacked by the door come for grinding.

Seen corner-on like every building, but turned the other way from the Inn's:
the near corner is the west one, so the west gable end with its wheel faces
down and left, in the light, and the long front faces down and right, in
shade. The generic pieces (casements, clapboard, shingles, the stone sill
wall, the shrink) are the Inn's (inn.py); the painting kit lives in
tools/tree-art.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "tree-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P      # noqa: E402
import fences as F      # noqa: E402
import inn as I         # noqa: E402  (the Inn's generic pieces: they take a face, not the Inn's plan)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 120, 112

# The mill on the ground (pack px): the near corner N, the front running off
# up and right from it, the gable end up and left. The Inn's turn mirrored.
N = (52.0, 94.0)
A = (1.0, -0.30)
BV = (-0.60, -0.50)
UW, VD = 46.0, 34.0         # the front and the gable end
E = 36.0                    # the eaves: one storey and a loft
RV = VD / 2                 # the ridge over the middle: a plain gable
PEAK = 24.0
OV = 2.5                    # eave and verge overhang
SILL = 2.6                  # the fieldstone sill wall along the front
BASE = 6.5                  # the stone base under the gable end at the water

DOOR = (24.5, 33.0, 31.0)            # u, u, its head: one wide door in the middle of the front
WINDOW = (6.0, 13.5, 15.0, 26.0)     # u, u, h, h: the casement over the stones
LOFT = (14.0, 20.0, E + 4.5, E + 11.0)   # v, v, h, h: the loft's little window in the gable end
HOIST = 28.8                         # u: the sack beam out over the door

# The wheel against the gable end: its plane at u from WIN (by the wall) out
# to WOUT, its axle at (WV, WH), the floats' tips at WR. The race it stands in
# runs along the gable from RV0 to RV1, its outer wall at ROUT; the sluice
# gate across it at GV, upstream (north, back) of the wheel.
WIN, WOUT = -2.2, -8.6
WV, WH, WR = 17.0, 13.6, 15.6
ARMS = 8                    # the arms of each rim: one turn's steps cover the angle between two
FLOATS = 16
ROUT = WOUT - 1.4
RV0, RV1 = -6.0, VD + 7.0
GV = WV + WR + 2.4


def gp(u, v, h=0.0):
    """Ground point at u along the front from the near (west) corner (0) east
    to UW, v along the gable end from the front (0) back (VD), lifted h."""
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
EARTH = ["2c261e", "3c342a", "4e4436", "625644"]                               # bare ground by the door
WATER = ["2c5e70", "3c7584", "4b8a98", "62a2ac", "a6d6db", "e8f6f6"]           # the race, the river's own colours
SLIME = ["1e2a1c", "2c3c26", "3e5230"]                                         # weed on the wet timber
PALETTE = (I.PALETTE + FLOUR + SACK + EARTH + WATER + SLIME)
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- the mill

LIGHT, SHADE = 0.7, 0.36


def shadow(sd):
    """The mill's shadow down and right off the front."""
    a, b = gp(0, 0), gp(UW, 0)
    for grow, v in ((1.3, 110), (0.9, 170), (0.55, 255)):
        sd.polygon(sc([a, b, (b[0] + 6 * grow, b[1] + 6 * grow), (a[0] + 4 * grow, a[1] + 7 * grow)]), fill=v)


def gable_outline():
    """The gable end's wall, (s, h) on its face (s = VD - v)."""
    return [(0, 0), (VD, 0), (VD, E), (VD - RV, E + PEAK), (0, E)]


def stone_base(d, f, s0, s1, h, tone, rnd):
    """A fieldstone wall stepping up out of the water: rough courses of
    rounded stones, darker and slimed low down where the river wets it."""
    quad(d, f, s0, s1, 0, h, B.ramp(I.STONE, tone - 0.3))
    y = 0.0
    while y < h:
        ch = rnd.uniform(1.6, 2.6)
        s = s0 - rnd.uniform(0, 1.5)
        while s < s1:
            w = rnd.uniform(2.0, 4.4)
            a, b = max(s0, s + rnd.uniform(0.1, 0.5)), min(s1, s + w - rnd.uniform(0.1, 0.5))
            top = min(h, y + ch) - 0.2
            if b - a > 0.6 and top - y > 0.5:
                t = tone + rnd.uniform(-0.16, 0.14) - (0.18 if y < 1.8 else 0.0)
                m = (a + b) / 2
                d.polygon(sc([f(a, y + 0.3), f(m, y + rnd.uniform(0.0, 0.3)), f(b, y + 0.3), f(b, top - 0.3),
                              f(m, top - rnd.uniform(0, 0.3)), f(a, top - 0.3)]), fill=B.ramp(I.STONE, t))
                d.line(sc([f(a, top - 0.3), f(m, top - 0.1)]), fill=B.ramp(I.STONE, t + 0.2), width=width(0.35))
            s += w
        y += ch
    # The wet line and the weed at the foot.
    s = s0
    while s < s1:
        w = rnd.uniform(1.0, 3.0)
        up = rnd.uniform(0.6, 1.6)
        d.polygon(sc([f(s, 0), f(min(s1, s + w), 0), f(min(s1, s + w), up * 0.6), f(s + w / 2, up), f(s, up * 0.7)]),
                  fill=B.ramp(SLIME, rnd.uniform(0.0, 0.9)))
        s += w


def gable_end(d, rnd, lit=False):
    """The west gable end, in the light: the stone base tall at the water,
    clapboard to the rafters, the loft's little window under the ridge, the
    wheel's axle bearing through the base."""
    f = gable(0)
    stone_base(d, f, 0, VD, BASE, LIGHT, rnd)
    poly = [f(s, h) for s, h in gable_outline()]
    poly = [f(0, BASE), f(VD, BASE)] + [f(s, h) for s, h in gable_outline()[2:]]
    I.clapboards(d, f, 0, VD, BASE, E + PEAK, LIGHT, rnd, poly)
    I.damp_foot(d, f, 0, VD, BASE, rnd)
    s0, s1, h0, h1 = LOFT
    I.window(d, f, s0, s1, h0, h1, LIGHT - 0.04, rnd, lit, inside=("", ""), dim=0.6)
    I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, LIGHT, rnd)
    # Corner boards.
    board(d, f, (0.8, BASE), (1.0, E - 0.3), 1.6, LIGHT - 0.1, rnd)
    board(d, f, (VD - 0.8, BASE), (VD - 1.0, E - 0.3), 1.8, LIGHT - 0.04, rnd)
    # Where the wheel's axle comes through the wall: an oak bearing block
    # set in the stone, stained dark with grease and wet.
    s, h = VD - WV, WH
    quad(d, f, s - 2.6, s + 2.6, h - 2.2, h + 2.2, B.ramp(I.OAK, 0.4))
    d.line(sc([f(s - 2.6, h + 2.2), f(s + 2.6, h + 2.2)]), fill=B.ramp(I.OAK, 0.65), width=width(0.4))
    blob(d, f, s, h - 3.6, 2.0, 1.4, B.ramp(SLIME, 0.4), rnd)


def race(d, rnd):
    """The race along the gable end: its floor the river (left to the
    terrain), the stone base its inner wall; the outer wall of oak planks on
    posts, wet dark low down. Painted before the wheel: only its far end,
    behind the wheel, sits in the frame's wheel box."""
    # The water in the race, between the base and the outer wall, its own
    # surface a shade darker than the open river.
    pts = [gp(-0.2, RV0, 0), gp(-0.2, RV1, 0), gp(ROUT, RV1, 0), gp(ROUT, RV0, 0)]
    d.polygon(sc(pts), fill=B.ramp(WATER, 0.12))
    # The outer wall's shadow on the water along it.
    d.polygon(sc([gp(ROUT + 1.6, RV0, 0), gp(ROUT + 1.6, RV1, 0), gp(ROUT, RV1, 0), gp(ROUT, RV0, 0)]), fill=B.ramp(WATER, 0.0))
    # The flow: streaks running down the race toward the front.
    for _ in range(30):
        v, u = rnd.uniform(RV0, RV1), rnd.uniform(ROUT + 1.8, -0.8)
        d.line(sc([gp(u, v, 0), gp(u + rnd.uniform(-0.2, 0.2), v - rnd.uniform(1.5, 3.5), 0)]),
               fill=B.ramp(WATER, rnd.uniform(0.3, 0.5)), width=width(0.3))
    # Where the race runs out into the river: its water spreading in a fan
    # of ripples past the walls' ends.
    for k in range(5):
        r_ = 1.6 + k * 1.5
        arc = [gp((WIN + ROUT) / 2 + r_ * 0.9 * math.cos(a), RV0 - r_ * math.sin(a), 0)
               for a in [math.pi * j / 10 for j in range(1, 10)]]
        d.line(sc(arc), fill=B.ramp(WATER, 0.5 - 0.06 * k), width=width(0.3))


def race_wall(d, rnd):
    """The race's outer wall, in front of the wheel's foot: oak planks on
    their edge between posts, wet and weedy at the waterline."""
    f = gable(ROUT)
    s0, s1 = VD - RV1, VD - RV0
    hh = 3.4
    quad(d, f, s0, s1, 0, hh, B.ramp(I.OAK, 0.45))
    for h0, h1 in ((0.0, 1.2), (1.2, 2.3), (2.3, hh)):
        s = s0
        while s < s1:
            w = rnd.uniform(5, 11)
            b = min(s1, s + w)
            t = 0.48 + rnd.uniform(-0.1, 0.1) - (0.14 if h0 == 0 else 0.0)
            d.polygon(sc([f(s + 0.1, h0 + 0.1), f(b - 0.1, h0 + 0.1 + rnd.uniform(-0.1, 0.1)), f(b - 0.1, h1 - 0.05), f(s + 0.1, h1 - 0.05)]),
                      fill=B.ramp(I.OAK, t))
            d.line(sc([f(s + 0.1, h1 - 0.1), f(b - 0.1, h1 - 0.1)]), fill=B.ramp(I.OAK, t + 0.2), width=width(0.3))
            s = b
    # The cap: a squared timber along the top, lit, its outer face dark.
    d.polygon(sc([gp(ROUT, RV0, hh), gp(ROUT, RV1, hh), gp(ROUT - 1.4, RV1, hh), gp(ROUT - 1.4, RV0, hh)]), fill=B.ramp(I.WOOD, 0.62))
    d.line(sc([gp(ROUT - 1.4, RV0, hh), gp(ROUT - 1.4, RV1, hh)]), fill=B.ramp(I.OAK, 0.1), width=width(0.4))
    for s in (s0 + 1.0, VD - (WV - WR) + 1.5, VD - WV, VD - (GV + 3.0), s1 - 1.0):
        board(d, f, (s, -0.2), (s + rnd.uniform(-0.2, 0.2), hh + 1.2), 1.4, 0.5, rnd, pal=I.OAK)
    for _ in range(14):
        s = rnd.uniform(s0, s1)
        blob(d, f, s, 0.3, rnd.uniform(0.8, 1.8), rnd.uniform(0.3, 0.7), B.ramp(SLIME, rnd.uniform(0.2, 1.0)), rnd, 6)


def gate(d, rnd, up):
    """The sluice gate across the race upstream of the wheel: two oak posts
    and a head beam, the gate a plank shutter sliding between them, its iron
    rack up through the head. up: lifted (the wheel driven), else shut, the
    river leaking white under and through it; None: the frame and the rack's
    head alone (the building's own frames: the wheel sheet draws the gate)."""
    u0, u1 = WIN + 0.6, ROUT + 0.4
    f = front(GV)
    top = 12.5
    lift = 6.0 if up else 0.0
    for u in (u0, u1):
        board(d, f, (u, -0.5), (u + rnd.uniform(-0.15, 0.15), top), 1.3, 0.38 if u == u0 else 0.5, rnd, pal=I.OAK)
    board(d, f, (u1 - 1.0, top - 0.6), (u0 + 1.0, top - 0.4), 1.5, 0.55, rnd, pal=I.OAK, vertical=False)
    if up is None:
        return
    # The gate shutter: three planks, wet below where the water stood.
    g0, g1 = lift + 0.0, lift + 7.0
    for k in range(3):
        a = u1 + (u0 - u1) * k / 3 + 0.1
        b = u1 + (u0 - u1) * (k + 1) / 3 - 0.1
        quad(d, f, min(a, b), max(a, b), g0, g1, B.ramp(I.OAK, 0.4 + 0.05 * k))
    quad(d, f, u1, u0, g0, g0 + 2.2, B.ramp(SLIME, 0.4))
    d.line(sc([f(u1, g1), f(u0, g1)]), fill=B.ramp(I.OAK, 0.62), width=width(0.35))
    # The rack up from the gate through the head, and its handle.
    m = (u0 + u1) / 2
    d.line(sc([f(m, g1), f(m, top + 3.0 + lift * 0.4)]), fill=B.ramp(I.IRON, 0.35), width=width(0.7))
    d.line(sc([f(m - 1.6, top + 1.4), f(m + 1.8, top + 1.6)]), fill=B.ramp(I.IRON, 0.25), width=width(0.6))


def water_at_gate(d, rnd, up, step):
    """What comes past the gate: lifted, a smooth fall of water down the
    race to the wheel; shut, a leak spurting under it and a thread through a
    gap between two planks."""
    u0, u1 = WIN + 0.6, ROUT + 0.4
    if up:
        for k in range(10):
            u = u1 + (u0 - u1) * (k + 0.5) / 10
            t = 0.45 + 0.4 * ((k * 7 + step * 3) % 5) / 5
            d.line(sc([gp(u, GV, 0.3), gp(u, GV - 2.6, 0.1)]), fill=B.ramp(WATER, t), width=width(0.6))
    else:
        r = random.Random(step * 31 + 7)
        for k in range(4):
            u = u1 + (u0 - u1) * r.uniform(0.15, 0.85)
            d.line(sc([gp(u, GV, 0.3), gp(u + r.uniform(-0.3, 0.3), GV - r.uniform(1.0, 2.4), 0.1)]),
                   fill=B.ramp(WATER, r.uniform(0.7, 1.0)), width=width(0.35))
        u = u1 + (u0 - u1) * 0.62
        d.line(sc([gp(u, GV, 3.2), gp(u, GV - 0.8, 1.6), gp(u, GV - 1.4, 0.2)]), fill=B.ramp(WATER, 0.85), width=width(0.3))


def wheel(d, rnd, angle, up, step):
    """The undershot wheel: two oak rims (the far one by the wall, the near
    one out over the race), ARMS arms each from a square hub on the axle,
    FLOATS paddle boards across between the rims standing out past them. It
    turns with the water: its foot runs downstream (to the front), so the
    angle falls as it turns. Every part is cut at the river's surface (h 0):
    what is under it does not show. White water where the floats strike it
    when driven."""
    r_rim = WR - 2.4

    def at(u, ang, rr):
        return gp(u, WV + rr * math.cos(ang), WH + rr * math.sin(ang))

    def wet(ang, rr):
        return WH + rr * math.sin(ang) < 0.0

    def reach(ang, r0, r1):
        """r0..r1 along a radius at ang, cut short at the surface."""
        s = math.sin(ang)
        if s < 0:
            r1 = min(r1, -WH / s)
        return r0, r1

    def ring(u, rr, col, wd, k0=0, k1=96, n=96):
        run = []
        for k in range(k0, k1 + 1):
            a = 2 * math.pi * k / n
            if wet(a, rr):
                if len(run) > 1:
                    d.line(sc(run), fill=col, width=width(wd))
                run = []
            else:
                run.append(at(u, a, rr))
        if len(run) > 1:
            d.line(sc(run), fill=col, width=width(wd))

    def spoke(u, a, col, wd):
        r0, r1 = reach(a, 1.0, r_rim)
        if r1 > r0:
            d.line(sc([at(u, a, r0), at(u, a, r1)]), fill=col, width=width(wd))

    base = math.radians(angle)
    # The far rim and its arms, in the gable's shadow.
    ring(WIN, r_rim, B.ramp(I.WOOD, 0.2), 1.4)
    for k in range(ARMS):
        spoke(WIN, base + 2 * math.pi * k / ARMS, B.ramp(I.WOOD, 0.14), 0.9)
    # The axle from the wall out through both hubs.
    d.line(sc([gp(0.2, WV, WH), gp(WOUT - 1.6, WV, WH)]), fill=B.ramp(I.OAK, 0.3), width=width(2.0))
    # The floats: boards across between the rims, each from the rim out to
    # its tip, its face lit as it turns toward the light. The far side's
    # first.
    floats = [base + 2 * math.pi * k / FLOATS + math.pi / FLOATS for k in range(FLOATS)]
    for a in sorted(floats, key=lambda a: -math.cos(a)):
        r0, r1 = reach(a, r_rim - 1.6, WR)
        if r1 <= r0 + 0.2:
            continue
        face = 0.48 + 0.3 * math.sin(a + 0.6)
        pts = [at(WIN + 0.3, a, r0), at(WOUT - 0.3, a, r0), at(WOUT - 0.3, a, r1), at(WIN + 0.3, a, r1)]
        d.polygon(sc(pts), fill=B.ramp(I.WOOD, face))
        d.line(sc([at(WOUT - 0.3, a, r0), at(WOUT - 0.3, a, r1)]), fill=B.ramp(I.OAK, 0.08), width=width(0.45))
        if r1 >= WR - 0.01:
            d.line(sc([at(WIN + 0.3, a, r1), at(WOUT - 0.3, a, r1)]), fill=B.ramp(I.WOOD, face + 0.2), width=width(0.35))
    # The near rim and its arms, in the light, the hub on them.
    u = WOUT
    for k in range(ARMS):
        a = base + 2 * math.pi * k / ARMS
        spoke(u, a, B.ramp(I.WOOD, 0.4), 1.1)
        spoke(u, a, B.ramp(I.WOOD, 0.62), 0.35)
    ring(u, r_rim + 0.9, B.ramp(I.OAK, 0.05), 0.6)
    ring(u, r_rim, B.ramp(I.WOOD, 0.36), 1.6)
    ring(u, r_rim + 0.5, B.ramp(I.WOOD, 0.78), 0.45, 20, 52)
    # Eight-sided, so it looks the same after one step of the sheet's cycle.
    hub = [at(u - 0.2, base + math.pi / 8 + math.pi / 4 * k, 2.2) for k in range(9)]
    d.polygon(sc(hub), fill=B.ramp(I.WOOD, 0.4))
    d.line(sc(hub), fill=B.ramp(I.IRON, 0.25), width=width(0.35))
    x, y = gp(u - 0.4, WV, WH)
    d.ellipse(((x - 0.7) * P.S, (y - 0.7) * P.S, (x + 0.7) * P.S, (y + 0.7) * P.S), fill=B.ramp(I.IRON, 0.15))
    # The water about the foot: churned white where the floats strike it and
    # run downstream when driven; when the gate is shut only a ripple round
    # the floats standing in it.
    r = random.Random(step * 17 + (3 if up else 11))
    n = 40 if up else 8
    for _ in range(n):
        v = WV + r.gauss(-2.0 if up else 0.0, WR * (0.28 if up else 0.2))
        u = r.uniform(WOUT - 0.3, WIN + 0.1)
        x, y = gp(u, v, 0.1)
        rr = r.uniform(0.3, 0.8) if up else r.uniform(0.25, 0.5)
        d.ellipse(((x - rr) * P.S, (y - rr * 0.5) * P.S, (x + rr) * P.S, (y + rr * 0.5) * P.S),
                  fill=B.ramp(WATER, r.uniform(0.55, 0.85) if up else r.uniform(0.45, 0.65)))
    if up:
        # The tail water running off down the race, streaked.
        for _ in range(9):
            v0 = WV - WR * 0.6 - r.uniform(-1, 3)
            u = r.uniform(WOUT, WIN)
            d.line(sc([gp(u, v0, 0.05), gp(u, v0 - r.uniform(2, 4), 0.05)]), fill=B.ramp(WATER, r.uniform(0.5, 0.75)), width=width(0.35))


def front_wall(d, rnd, lit=False, angle=0):
    """The front, in shade: the sill wall, clapboard, the casement over the
    stones, the door in the middle, corner boards, the fascia under the eave,
    the sack beam over the door."""
    f = front(0)
    I.footing(d, f, 0, UW, SHADE, rnd, h=SILL)
    # The stone base comes round the west corner a little way.
    stone_base(d, f, 0, 4.0, BASE, SHADE + 0.04, random.Random(rnd.random()))
    I.clapboards(d, f, 0, UW, SILL, E, SHADE, rnd, [f(4.0, SILL), f(UW, SILL), f(UW, E), f(0, E), f(0, BASE), f(4.0, BASE)])
    I.damp_foot(d, f, 4.0, UW, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    s0, s1, h0, h1 = WINDOW
    I.window(d, f, s0, s1, h0, h1, SHADE, rnd, lit, inside=("", "figure"))
    I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, SHADE, rnd)
    door(d, rnd, lit, angle)
    board(d, f, (0.8, SILL), (1.0, E - 0.3), 1.8, SHADE - 0.04, rnd)
    board(d, f, (UW - 0.9, SILL), (UW - 1.0, E - 0.3), 1.9, SHADE - 0.08, rnd)
    # Meal dust up the boards either side of the door, where sacks are set
    # down against the wall and slapped.
    for s in (DOOR[0] - 3.2, DOOR[1] + 2.6):
        for _ in range(5):
            blob(d, f, s + rnd.uniform(-1.6, 1.6), SILL + abs(rnd.gauss(0, 2.4)), rnd.uniform(0.6, 1.6), rnd.uniform(0.4, 1.2),
                 B.ramp(FLOUR, rnd.uniform(0.0, 0.5)), rnd, 6)
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.6, SHADE - 0.06, rnd, vertical=False)
    hoist(d, rnd)


def hoist(d, rnd):
    """The sack beam out from under the eave over the door: an oak beam with
    a brace under it, a sheave at its end, the rope down to a hook by the
    door with a sack waiting on the ground beside it."""
    u = HOIST
    out = 7.5
    h = E - 2.0
    a, b = gp(u, 0, h), gp(u, -out, h)
    d.line(sc([gp(u, 0, h - 0.6), gp(u, -out, h - 0.4)]), fill=B.ramp(I.OAK, 0.18), width=width(1.8))
    d.line(sc([a, b]), fill=B.ramp(I.OAK, 0.45), width=width(1.4))
    d.line(sc([gp(u, 0, h - 6.0), gp(u, -out * 0.55, h - 0.8)]), fill=B.ramp(I.OAK, 0.32), width=width(1.0))
    x, y = gp(u, -out + 0.6, h - 1.2)
    d.ellipse(((x - 1.1) * P.S, (y - 1.1) * P.S, (x + 1.1) * P.S, (y + 1.1) * P.S), fill=B.ramp(I.OAK, 0.25))
    d.ellipse(((x - 0.4) * P.S, (y - 0.4) * P.S, (x + 0.4) * P.S, (y + 0.4) * P.S), fill=B.ramp(I.IRON, 0.4))
    # The rope down from the sheave, slack, to an iron hook at head height,
    # and its tail back up and tied off to a cleat by the door.
    rope = [gp(u, -out + 0.6, h - 2.2 - k * 1.6) + () for k in range(8)]
    rope = [(p[0] + 0.25 * math.sin(k * 0.9), p[1]) for k, p in enumerate(rope)]
    d.line(sc(rope), fill=B.ramp(I.CREAM, 0.15), width=width(0.45))
    hx, hy = rope[-1]
    d.line(sc([(hx, hy), (hx + 0.6, hy + 1.2), (hx - 0.2, hy + 1.8)]), fill=B.ramp(I.IRON, 0.35), width=width(0.45))
    d.line(sc([gp(u, -out + 1.4, h - 1.6), gp(DOOR[1] + 1.8, -0.3, 13.0)]), fill=B.ramp(I.CREAM, 0.1), width=width(0.35))
    x, y = gp(DOOR[1] + 1.8, 0, 13.0)
    d.rectangle(((x - 0.3) * P.S, (y - 0.5) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.OAK, 0.4))


def leaf(d, at, top, tone, rnd):
    """The door: four boards on a face mapped by at(t, h) (t from the hinge 0
    to the latch edge 1), ledged and braced, long strap hinges, dusted with
    meal low down and where it is pushed."""
    cuts = [0.0, 0.26, 0.5, 0.77, 1.0]
    for k in range(4):
        a, b = cuts[k] + 0.015, cuts[k + 1] - 0.015
        t = tone + (0.03, -0.05, 0.06, -0.02)[k]
        foot = SILL + 0.3 + rnd.uniform(0, 0.3)
        d.polygon(sc([at(a, foot), at(b, foot), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(I.TRIM, t))
        d.line(sc([at(a, foot + 0.4), at(a, top - 0.5)]), fill=B.ramp(I.TRIM, t + 0.16), width=width(0.35))
    for h in (SILL + 3.6, top - 3.6):
        d.polygon(sc([at(0.04, h - 0.8), at(0.96, h - 0.8), at(0.96, h + 0.8), at(0.04, h + 0.8)]), fill=B.ramp(I.TRIM, tone + 0.1))
        d.line(sc([at(0.04, h + 0.8), at(0.96, h + 0.8)]), fill=B.ramp(I.TRIM, tone + 0.26), width=width(0.3))
        d.line(sc([at(-0.02, h), at(0.55, h + 0.2)]), fill=B.ramp(I.IRON, 0.2), width=width(0.8))
    d.line(sc([at(0.1, SILL + 4.4), at(0.9, top - 4.4)]), fill=B.ramp(I.TRIM, tone + 0.12), width=width(1.2))
    for _ in range(3):
        blob(d, at, rnd.uniform(0.15, 0.85), SILL + abs(rnd.gauss(0, 1.6)), rnd.uniform(0.04, 0.08), rnd.uniform(0.4, 0.8),
             B.ramp(I.TRIM, tone + 0.22), rnd, 6)


def doorway():
    """The doorway on the front, pack px: what the open door shows."""
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, SILL), f(u1 + 0.1, SILL), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def swung(angle):
    """The door swung `angle` degrees in on its west hinges: a face mapping
    at(t, h), t from the hinge (0) to the latch edge (1)."""
    u0, u1, _top = DOOR
    wide = u1 - u0
    turn = math.radians(angle)
    return lambda t, h: gp(u0 + t * wide * math.cos(turn), t * wide * math.sin(turn), h)


def open_door(d, lit, angle):
    """The door standing `angle` degrees open, in: the mill beyond, dim, the
    meal ark's end and a sack in the gloom and white dust on the floor, or
    lamplit; the door's edge and its inside face against the jamb."""
    u0, u1, top = DOOR
    f = front(0)
    with_lit = lit
    if with_lit:
        for k in range(6):
            a, b = SILL + (top - SILL) * k / 6, SILL + (top - SILL) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(I.LIT, 0.62 - 0.1 * k))
        quad(d, f, u0, u1, SILL, SILL + 3.0, B.ramp(I.WARM, 0.5))
    else:
        quad(d, f, u0, u1, SILL, top, B.ramp(I.TRIM, 0.06))
        d.polygon(sc([f(u0, SILL), f(u1, SILL), f(u1 - 1.0, SILL + 4.0), f(u0 + 1.2, SILL + 4.0)]), fill=B.ramp(FLOUR, 0.0))
        quad(d, f, u1 - 3.4, u1 - 0.4, SILL + 3.0, SILL + 8.0, B.ramp(SACK, 0.25))
        quad(d, f, u0 + 0.6, u0 + 3.6, SILL + 4.0, SILL + 9.0, B.ramp(I.WOOD, 0.2))
    at = swung(angle)
    shade = 0.5 - 0.2 * math.sin(math.radians(angle))
    leaf(d, at, top, shade, random.Random(3))
    d.line(sc([at(1.0, SILL + 0.3), at(1.0, top - 0.4)]), fill=B.ramp(I.TRIM, 0.05), width=width(0.6))


def leaf_points(angle):
    top = DOOR[2]
    at = swung(angle)
    return [at(t, h) for t in (0.0, 1.0) for h in (SILL, top)]


def door(d, rnd, lit=False, angle=0):
    """The door: grey boards, ledged and braced, iron straps; a board casing
    and a lintel; an oak threshold worn hollow and white with meal, the ground
    before it beaten bare and floury. `angle` above 0: that far open, in."""
    u0, u1, top = DOOR
    f = front(0)
    pts = [gp(u0 - 2.5, 0, 0.1), gp(u1 + 2.5, 0, 0.1)]
    for k in range(8, -1, -1):
        pts.append(gp(u0 - 1.5 + (u1 - u0 + 3.0) * k / 8, -5.0 - rnd.uniform(0, 2.5) * math.sin(math.pi * k / 8), 0.1))
    d.polygon(sc(pts), fill=B.ramp(EARTH, 0.7))
    # Meal trodden into the ground before the door: a pale wash, a few
    # flecks in it.
    x, y = gp((u0 + u1) / 2, -2.4, 0.1)
    d.ellipse(((x - 4.0) * P.S, (y - 1.3) * P.S, (x + 4.0) * P.S, (y + 1.3) * P.S), fill=B.ramp(EARTH, 0.95))
    for _ in range(6):
        x, y = gp(rnd.uniform(u0, u1), -rnd.uniform(0.6, 4.0), 0.1)
        rr = rnd.uniform(0.3, 0.6)
        d.ellipse(((x - rr) * P.S, (y - rr * 0.5) * P.S, (x + rr) * P.S, (y + rr * 0.5) * P.S), fill=B.ramp(FLOUR, rnd.uniform(0.0, 0.35)))
    board(d, f, (u0 - 1.1, SILL), (u0 - 1.0, top + 0.8), 2.0, SHADE + 0.04, rnd)
    board(d, f, (u1 + 1.0, SILL), (u1 + 1.1, top + 0.8), 2.0, SHADE, rnd)
    board(d, f, (u0 - 2.6, top + 1.6), (u1 + 2.6, top + 1.9), 2.4, SHADE + 0.06, rnd, vertical=False)
    quad(d, f, u0 - 0.2, u1 + 0.2, SILL, top + 0.3, B.ramp(I.TRIM, 0.08))
    leaf(d, lambda t, h: f(u0 + (u1 - u0) * t, h), top, 0.42, random.Random(1))
    x, y = f(u1 - 1.4, 17.0)
    d.ellipse(((x - 0.6) * P.S, (y - 0.6) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.IRON, 0.6))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, SILL, SILL + 0.8, B.ramp(I.LIT, 0.7))
    t0, t1 = gp(u0 - 1.4, -1.6, 0.9), gp(u1 + 1.4, -1.6, 0.9)
    t2, t3 = gp(u1 + 1.4, 0, 0.9), gp(u0 - 1.4, 0, 0.9)
    d.polygon(sc([t0, t1, (t1[0], t1[1] + 0.9), (t0[0], t0[1] + 0.9)]), fill=B.ramp(I.OAK, 0.3))
    d.polygon(sc([t0, t1, t2, t3]), fill=B.ramp(I.WOOD, 0.45))
    c0, c1 = gp(u0 + 1.6, -1.0, 0.9), gp(u1 - 1.6, -0.5, 0.9)
    d.line(sc([c0, c1]), fill=B.ramp(I.WARM, 0.6) if lit else B.ramp(FLOUR, 0.3), width=width(0.7))
    if angle:
        open_door(d, lit, angle)


def roof(d, rnd):
    """The front slope, its ridge sagging a little and its eave wavering, and
    the verge over the gable end with the back slope's end seen past it."""
    e0, e1 = gp(-OV, -OV, E - 1.2), gp(UW + OV, -OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.0 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 13)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.6 * math.sin(s_ * 9 + 0.4) + 0.3 * math.sin(s_ * 23)), ridge(s_), t)

    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.2), gp(0, 0, E - 2.6)]), fill=B.ramp(I.CLAP, 0.1))
    g, f = gable(0), gable(-OV)
    apex = f(VD - RV, E + PEAK + 1.8)
    back_end = f(-OV, E - 1.6)
    d.polygon(sc([g(VD - RV, E + PEAK), g(0, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.35))
    I.slope_shingles(d, at, 15, 30, rnd, gone=0.004, moss=6, newer=0.03)
    I.rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(I.SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    for end in (f(VD + OV, E - 1.6), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.62), 2.0, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.85), 0.5, rnd)


def lantern(d, lit=False):
    """An iron lantern on a hook east of the door; lit, its horn panes glow."""
    f = front(-1.6)
    s, h = DOOR[1] + 5.0, DOOR[2] - 4.0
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
    # Half-widths up the sack, from the foot (t 0) to the top of the ears.
    prof = [(0.0, 1.0), (0.12, 1.08), (0.35, 1.1), (0.55, 1.0), (0.7, 0.78), (0.8, 0.4), (0.86, 0.26),
            (0.9, 0.36), (0.97, 0.42), (1.0, 0.2)]
    half = wide / 2
    right = [f(u + half * w + lean * t, h + tall * t) for t, w in prof]
    left = [f(u - half * w + lean * t, h + tall * t) for t, w in prof]
    body = right + left[::-1]
    d.polygon(sc(body), fill=B.ramp(SACK, tone))
    # The west side in the light, the east in shade.
    lit_side = [f(u - half * w * 0.95 + lean * t, h + tall * t) for t, w in prof[:6]] +                [f(u - half * w * 0.35 + lean * t, h + tall * t) for t, w in prof[5::-1]]
    d.polygon(sc(lit_side), fill=B.ramp(SACK, tone + 0.16))
    shade_side = [f(u + half * w + lean * t, h + tall * t) for t, w in prof[:6]] +                  [f(u + half * w * 0.5 + lean * t, h + tall * t) for t, w in prof[5::-1]]
    d.polygon(sc(shade_side), fill=B.ramp(SACK, tone - 0.18))
    d.line(sc(right[:7]), fill=B.ramp(SACK, tone - 0.34), width=width(0.4))
    # The cord round the neck and the creases.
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


def grain_sacks(d, sd, rnd):
    """Sacks of grain brought for grinding, stacked east of the door: three
    stood up against the front, two more laid across in front of them."""
    base = DOOR[1] + 5.0
    x0, y0 = gp(base + 6.0, -3.0)
    sd.ellipse(((x0 - 8.0) * P.S, (y0 - 1.4) * P.S, (x0 + 8.0) * P.S, (y0 + 2.8) * P.S), fill=210)
    for k, (du, t, tall) in enumerate(((0.0, 0.5, 9.2), (5.0, 0.6, 8.6), (10.0, 0.46, 9.0))):
        sack(d, sd, base + du, -2.2, 0.0, random.Random(11 + k), tone=t, tall=tall, wide=5.2, lean=0.2 * (k - 1))
    for k, (du, t) in enumerate(((2.4, 0.56), (7.8, 0.64))):
        lying(d, base + du, -6.4, random.Random(31 + k), t)


def lying(d, u, v, rnd, tone):
    """A sack laid on its side along the front: a long soft bolster, its
    tied neck to the east, lit along its top."""
    f = front(v)
    ln, ht = 6.4, 3.6
    body = [f(u + ln / 2 * math.cos(math.pi * k / 12), ht / 2 + ht / 2 * math.sin(math.pi * k / 12)) for k in range(25)]
    body = [f(u - ln / 2 + 0.6, 0.0), f(u + ln / 2 - 0.8, 0.0)] + [f(u + ln / 2 - 0.8 + 0.8 * math.sin(math.pi * k / 8), ht * k / 8) for k in range(9)] +            [f(u - ln / 2 + 0.6 - 0.8 * math.sin(math.pi * k / 8), ht * k / 8) for k in range(8, -1, -1)]
    d.polygon(sc(body), fill=B.ramp(SACK, tone))
    quad(d, f, u - ln / 2 + 0.6, u + ln / 2 - 0.8, ht * 0.62, ht - 0.2, B.ramp(SACK, tone + 0.16))
    d.line(sc([f(u - ln / 2 + 0.4, 0.2), f(u + ln / 2 - 0.6, 0.2)]), fill=B.ramp(SACK, tone - 0.3), width=width(0.4))
    # The tied neck and its ears at the east end.
    nx = u + ln / 2 - 0.2
    d.polygon(sc([f(nx, ht * 0.4), f(nx + 1.4, ht * 0.2), f(nx + 1.6, ht * 0.8), f(nx, ht * 0.62)]), fill=B.ramp(SACK, tone - 0.06))
    d.line(sc([f(nx + 0.1, ht * 0.36), f(nx + 0.1, ht * 0.66)]), fill=B.ramp(I.CREAM, 0.05), width=width(0.45))
    a = rnd.uniform(-1.0, 1.0)
    d.line(sc([f(u + a - 1.0, ht * 0.25), f(u + a + 0.4, ht * 0.75)]), fill=B.ramp(SACK, tone - 0.12), width=width(0.3))


def door_sacks(d, sd, rnd):
    """Two sacks of meal against the front west of the door, ground and
    waiting, dusted white."""
    for k, (u, t) in enumerate(((DOOR[0] - 9.0, 0.62), (DOOR[0] - 3.8, 0.55))):
        x0, y0 = gp(u, -1.6)
        sd.ellipse(((x0 - 1.2) * P.S, (y0 - 0.5) * P.S, (x0 + 3.4) * P.S, (y0 + 1.4) * P.S), fill=210)
        sack(d, sd, u, -2.0, 0.0, random.Random(21 + k), tone=t, tall=9.0 - k * 0.8, wide=5.4, lean=0.3 * k, floury=True)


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
    or shut, or None for the building's own frames, which have no wheel (the
    client always draws it)."""
    lay, d, shade, sd = canvas()
    shadow(sd)
    race(d, random.Random(SEED + 9))
    gable_end(d, random.Random(SEED + 1), lit)
    gate(d, random.Random(SEED + 10), up if step is not None else None)
    if step is not None:
        water_at_gate(d, None, up, step)
        wheel(d, None, -TURN * step / WHEEL_STEPS, up, step)
    race_wall(d, random.Random(SEED + 11))
    front_wall(d, random.Random(SEED + 3), lit, angle)
    roof(d, random.Random(SEED + 4))
    lantern(d, lit)
    door_sacks(d, sd, random.Random(SEED + 5))
    grain_sacks(d, sd, random.Random(SEED + 6))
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
DOOR_ANGLES = (70, 100, 122)    # in, on its west hinges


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
    pts += [gp(u, GV, 13.0 + 3.0 + 6.0 * 0.4) for u in (WIN + 0.6, ROUT + 0.4)]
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
ANCHOR_PX = (130, 157)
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
