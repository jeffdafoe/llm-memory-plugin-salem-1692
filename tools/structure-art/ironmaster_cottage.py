"""Paints salem's Ironmaster's Cottage, the home of the bloomery's ironmaster
(LLM-1261). Every pixel is drawn here, no pack art.

    python tools/structure-art/ironmaster_cottage.py
    python tools/structure-art/ironmaster_cottage.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/ironmaster_cottage.py --check     # a fresh paint, margins, the anchor, the catalog manifest, the flue

Writes client/assets/structures/ironmaster_cottage.png: two frames (FW x FH
pack px drawn at density 2, shown at render_scale 1), the day look and the
lit look (firelight in the casement, light under the door), and
ironmaster_cottage.json beside this script, the catalog manifest: what the
art dictates for its rows in migration LLM-1261-bloomery-art. --check holds
the sheet and the manifest to a fresh paint; the engine's integration test
holds the migrated rows to the manifest.

A plain one-room cottage of the 1690s, a single man's home: one storey under
a steep roof of cedar shingles, clapboard gone grey on the oak frame, a
fieldstone sill wall. The plank door and one casement are in the front; the
east gable end is mostly the chimney, laid up outside the wall in fieldstone
and clay the way they build them at home in Scotland, broad over the hearth
and drawn in to a stack above the eaves. Before the west end a little kale
yard behind a wattle fence: a Scot's garden.

Seen corner-on like every building, with the Inn's and the Workshop's turn:
the front faces down and left, in the light; the gable end faces down and
right, in shade. The generic pieces (clapboard, casements, shingles, the
sill wall, the shrink) are the Inn's (inn.py), the fieldstone the
Bloomery's (bloomery.py); the painting kit lives in tools/landscape-art.
"""

import argparse
import json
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
import bloomery as Bl   # noqa: E402  (the fieldstone)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
NAME = "ironmaster_cottage"
DENSITY = 2
FW, FH = 94, 82

# The cottage on the ground (pack px): near corner N and the Inn's two
# directions, turned. TURN rotates the village's ground basis about the
# vertical, degrees, counterclockwise seen from above positive (the front
# faces the viewer more, the gable end shows less); TURN 0 is the common
# angle, A = (-1, -0.30) along the front and BV = (0.60, -0.50) back along the
# gable, the same derivation as the Bloomery's (bloomery.py). The cottage is
# turned well counterclockwise so it does not stand in a row with the Workshop
# and the Bloomery at nearly one angle (Jeff, 2026-12-07).
TURN = 22.0
N = (74.65, 71.97)          # so the plan's middle stays on ANCHOR_PX in the same frame
_L = math.hypot(1.0, 0.30 / 0.50)
_BASE = math.atan2(-0.30 / 0.50, -1.0)
_ANG = _BASE - math.radians(TURN)
A = (_L * math.cos(_ANG), 0.5 * _L * math.sin(_ANG))
BV = (-_L * math.sin(_ANG), 0.5 * _L * math.cos(_ANG))
UW, VD = 42.0, 28.0         # the front and the gable end
E = 33.0                    # the eaves: one storey
RV = VD / 2                 # the ridge over the middle
PEAK = 19.0                 # the ridge over the eaves: steep
OV = 2.4                    # eave and verge overhang
SILL = 2.6                  # the fieldstone sill wall's height

DOOR = (13.0, 22.0, 28.0)            # u, u, its head
WINDOW = (27.5, 36.0, 14.0, 25.0)    # u, u, h, h: the one casement
# The chimney outside the east gable: v, v across the end, how far out from
# the wall, the shoulder where it draws in, its top.
CHIMNEY = (RV - 3.8, RV + 3.8, 3.4)
SHOULDER = E - 3.0
CHIMNEY_TOP = E + PEAK + 5.0


def gp(u, v, h=0.0):
    """Ground point at u along the front from the LEFT corner (0) to the near
    one (UW), v along the gable end from the front (0) back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


sc, lerp, width, quad, board, blob = I.sc, I.lerp, I.width, I.quad, I.board, I.blob


# ---------------------------------------------------------------- colours

KALE = ["16281e", "1e3a2a", "2a5038", "386848", "4a8058", "64986c"]           # blue-green kale
EARTH = ["24180e", "382616", "4e3620", "64482c", "7a5c3a"]                   # dug garden soil
PATH = ["3c342a", "4e4436", "625644", "786a54"]                              # the path worn to the door
PALETTE = I.PALETTE + Bl.FIELD + Bl.CLAY + Bl.SOOT + KALE + EARTH + PATH + F.WATTLE if hasattr(F, "WATTLE") else \
    I.PALETTE + Bl.FIELD + Bl.CLAY + Bl.SOOT + KALE + EARTH + PATH
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- the cottage

LIGHT, SHADE = 0.62, 0.34


def shadow(sd):
    """The cottage's shadow down and right off the gable end and the chimney."""
    cu = UW + CHIMNEY[2]
    a, b = gp(UW, 0), gp(UW, VD)
    c0, c1 = gp(cu, CHIMNEY[0]), gp(cu, CHIMNEY[1])
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([gp(UW - 2, 0), a, c0, (c0[0] + 9 * grow, c0[1] + 4 * grow), (c1[0] + 9 * grow, c1[1] + 3 * grow), c1, b,
                       (b[0] + 8 * grow, b[1] + 2 * grow), gp(UW - 2, VD)]), fill=v)


def gable_outline():
    return [(0, 0), (VD, 0), (VD, E), (RV, E + PEAK), (0, E)]


def gable_end(d, rnd, lit=False):
    """The east gable end, in shade: clapboard to the rafters behind the
    chimney."""
    f = side(UW)
    I.footing(d, f, 0, VD, SHADE, rnd, h=SILL)
    poly = [f(v, h) for v, h in gable_outline()]
    I.clapboards(d, f, 0, VD, SILL, E + PEAK, SHADE, rnd, poly)
    I.damp_foot(d, f, 0, VD, SILL, rnd)
    board(d, f, (0.9, SILL), (0.9, E - 0.4), 1.6, SHADE + 0.03, rnd)
    board(d, f, (VD - 0.8, SILL), (VD - 0.8, E - 0.4), 1.6, SHADE - 0.02, rnd)


def front_wall(d, rnd, lit=False):
    """The front: the sill wall, clapboard, the door and the casement, corner
    boards, the fascia under the eave."""
    f = front(0)
    I.footing(d, f, 0, UW, LIGHT, rnd, h=SILL)
    I.clapboards(d, f, 0, UW, SILL, E, LIGHT, rnd, newer=0.03)
    I.damp_foot(d, f, 0, UW, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    s0, s1, h0, h1 = WINDOW
    I.window(d, f, s0, s1, h0, h1, LIGHT, rnd, lit, inside=("", "figure"))
    I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, LIGHT, rnd)
    door(d, rnd, lit)
    board(d, f, (0.8, SILL), (1.0, E - 0.3), 1.8, LIGHT - 0.12, rnd)
    board(d, f, (UW - 0.9, SILL), (UW - 1.0, E - 0.3), 1.9, LIGHT - 0.08, rnd)
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.6, LIGHT - 0.1, rnd, vertical=False)


def door(d, rnd, lit=False):
    """The door: three oak boards gone dark, ledged, iron strap hinges and a
    latch, a board casing; a flat stone before it and a path worn away from
    it. Lit, the fire shows under it."""
    u0, u1, top = DOOR
    f = front(0)
    # The path, worn from the step out into the yard.
    pts = [gp(u0 - 0.5, -2.5, 0.05), gp(u1 + 0.5, -2.5, 0.05)]
    for k in range(9):
        t = k / 8
        pts.append(gp(u1 - 2.4 * t + 1.2 * math.sin(t * 3), -2.5 - 9.0 * t, 0.05))
    for k in range(8, -1, -1):
        t = k / 8
        pts.append(gp(u0 + 1.6 * t + 1.2 * math.sin(t * 3), -2.5 - 9.0 * t, 0.05))
    d.polygon(sc(pts), fill=B.ramp(PATH, 0.62))
    for _ in range(8):
        x, y = gp(rnd.uniform(u0, u1 + 1), -rnd.uniform(3, 12), 0.05)
        d.ellipse(((x - 0.6) * P.S, (y - 0.3) * P.S, (x + 0.6) * P.S, (y + 0.3) * P.S), fill=B.ramp(PATH, rnd.uniform(0.1, 0.9)))
    board(d, f, (u0 - 1.0, SILL), (u0 - 0.9, top + 0.8), 1.8, LIGHT - 0.06, rnd)
    board(d, f, (u1 + 0.9, SILL), (u1 + 1.0, top + 0.8), 1.8, LIGHT - 0.09, rnd)
    board(d, f, (u0 - 2.4, top + 1.6), (u1 + 2.4, top + 1.8), 2.0, LIGHT - 0.02, rnd, vertical=False)
    quad(d, f, u0 - 0.2, u1 + 0.2, SILL, top + 0.3, B.ramp(I.OAK, 0.1))
    cuts = [0.0, 0.34, 0.68, 1.0]
    for k in range(3):
        a, b = u0 + (u1 - u0) * cuts[k] + 0.12, u0 + (u1 - u0) * cuts[k + 1] - 0.12
        t = 0.62 + (0.05, -0.05, 0.06)[k]
        quad(d, f, a, b, SILL + 0.2 + rnd.uniform(0, 0.3), top - rnd.uniform(0, 0.3), B.ramp(I.OAK, t))
        d.line(sc([f(a + 0.2, SILL + 0.6), f(a + 0.2, top - 0.5)]), fill=B.ramp(I.OAK, t + 0.16), width=width(0.35))
    for h in (SILL + 3.5, top - 3.5):
        d.line(sc([f(u0 - 0.5, h), f(u0 + (u1 - u0) * 0.7, h + 0.3)]), fill=B.ramp(I.IRON, 0.2), width=width(0.9))
    s, h = u1 - 1.6, 15.5
    d.line(sc([f(s - 2.0, h), f(s + 0.6, h)]), fill=B.ramp(I.IRON, 0.25), width=width(0.7))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, SILL, SILL + 0.7, B.ramp(I.LIT, 0.7))
        d.line(sc([f(u1 + 0.1, SILL + 1.2), f(u1 + 0.1, top * 0.55)]), fill=B.ramp(I.WARM, 0.4), width=width(0.4))
    # The step: one flat stone, worn pale in the middle.
    g0, g1, g2, g3 = gp(u0 - 1.6, -3.4, 0.5), gp(u1 + 1.6, -3.2, 0.5), gp(u1 + 1.4, 0, 0.5), gp(u0 - 1.4, 0, 0.5)
    d.polygon(sc([g0, g1, (g1[0], g1[1] + 1.1), (g0[0], g0[1] + 1.1)]), fill=B.ramp(I.STONE, 0.25))
    d.polygon(sc([g0, g1, g2, g3]), fill=B.ramp(I.STONE, 0.62))
    c0, c1 = gp(u0 + 1.4, -2.4, 0.5), gp(u1 - 1.2, -0.8, 0.5)
    d.ellipse(sc([(c0[0], c0[1] - 0.4), (c1[0], c1[1] + 0.4)]), fill=B.ramp(I.WARM, 0.55) if lit else B.ramp(I.STONE, 0.82))


def roof_h(v):
    """The front slope's height over v."""
    return E - 1.2 + (PEAK + 1.2) * (v + OV) / (RV + OV)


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

    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.0), gp(0, 0, E - 2.4)]), fill=B.ramp(I.CLAP, 0.12))
    g, f = side(UW), side(UW + OV)
    apex = f(RV, E + PEAK + 1.8)
    back_end = f(VD + OV, E - 1.6)
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.2))
    I.slope_shingles(d, at, 10, 18, rnd, gone=0.004, moss=4, newer=0.02)
    Bl.rough_shingles(d, at, random.Random(rnd.random()))
    I.rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(I.SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    for end in (f(-OV, E - 1.6), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.3), 2.0, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.6), 0.5, rnd)


FLUE = None


def chimney(d, rnd):
    """The chimney outside the east gable: fieldstone laid in clay from the
    ground, broad over the hearth, drawn in at a sloped shoulder under the
    eaves to a stack that clears the ridge; a flat capstone, soot on the top
    stones."""
    global FLUE
    v0, v1, out = CHIMNEY
    cv = (v0 + v1) / 2
    sv0, sv1 = cv - 2.4, cv + 2.4           # the stack, narrower
    so = out - 0.8                          # and less deep
    kw = dict(size=0.72, spread=0.6)        # smaller stones than the Bloomery's, closer in shade
    lean = 0.3
    # The broad base: its east face (shade) and its front face (lit).
    Bl.stones(d, side(UW + out), v0, v1, 0, SHOULDER, SHADE - 0.02, random.Random(rnd.random()), **kw)
    Bl.stones(d, front(v0), UW, UW + out, 0, SHOULDER, LIGHT - 0.12, random.Random(rnd.random()), **kw)
    # The shoulders: the base's top sloping in to the stack, capped in flat
    # stones.
    sh = 3.0
    d.polygon(sc([gp(UW + out, v0, SHOULDER), gp(UW + out, sv0, SHOULDER + sh), gp(UW + out, sv1, SHOULDER + sh), gp(UW + out, v1, SHOULDER)]),
              fill=B.ramp(Bl.FIELD, 0.3))
    d.polygon(sc([gp(UW, v0, SHOULDER), gp(UW + out, v0, SHOULDER), gp(UW + so, sv0, SHOULDER + sh), gp(UW, sv0, SHOULDER + sh)]),
              fill=B.ramp(Bl.FIELD, 0.62))
    I.rough_line(d, [gp(UW + out, v0, SHOULDER), gp(UW + out, sv0, SHOULDER + sh)], B.ramp(Bl.FIELD, 0.8), 0.6, rnd)

    def leaned(f, base):
        return lambda s, h: (f(s, h)[0] + lean * (h - base) / (CHIMNEY_TOP - base), f(s, h)[1])
    base = SHOULDER + sh - 0.6
    Bl.stones(d, leaned(side(UW + so), base), sv0, sv1, base, CHIMNEY_TOP, SHADE - 0.04, random.Random(rnd.random()), soot_from=CHIMNEY_TOP - 6, **kw)
    Bl.stones(d, leaned(front(sv0), base), UW - 0.4, UW + so, base, CHIMNEY_TOP, LIGHT - 0.14, random.Random(rnd.random()), soot_from=CHIMNEY_TOP - 6, **kw)
    # The capstone.
    a0, a1, b0, b1 = UW - 1.2 + lean, UW + so + 0.8 + lean, sv0 - 0.8, sv1 + 0.8
    t = CHIMNEY_TOP
    d.polygon(sc([gp(a0, b0, t - 0.2), gp(a1, b0, t - 0.3), gp(a1, b0, t + 1.1), gp(a0, b0, t + 1.2)]), fill=B.ramp(Bl.FIELD, 0.55))
    d.polygon(sc([gp(a1, b0, t - 0.3), gp(a1, b1, t - 0.2), gp(a1, b1, t + 1.2), gp(a1, b0, t + 1.1)]), fill=B.ramp(Bl.FIELD, 0.32))
    d.polygon(sc([gp(a0, b0, t + 1.2), gp(a1, b0, t + 1.1), gp(a1, b1, t + 1.2), gp(a0, b1, t + 1.3)]), fill=B.ramp(Bl.FIELD, 0.76))
    d.polygon(sc([gp(UW + 0.6 + lean, sv0, t - 1.6), gp(UW + so - 0.6 + lean, sv0, t - 1.6), gp(UW + so - 0.6 + lean, sv0, t - 0.2), gp(UW + 0.6 + lean, sv0, t - 0.2)]),
              fill=B.rgb(I.IRON[0]))
    FLUE = gp((a0 + a1) / 2, (b0 + b1) / 2, t + 1.2)     # the middle of the capstone's top
    for _ in range(8):
        x, y = leaned(front(sv0), base)(rnd.uniform(UW, UW + so), t - 1.8 - abs(rnd.gauss(0, 1.5)))
        d.ellipse(((x - 0.8) * P.S, (y - 0.4) * P.S, (x + 0.8) * P.S, (y + 0.5) * P.S), fill=B.ramp(Bl.SOOT, rnd.uniform(0.3, 0.9)))
    # The clay flashing where the stack meets the roof's verge.
    I.rough_line(d, [gp(UW - 0.3, sv0 - 0.3, roof_h(sv0) - 0.6), gp(UW + 0.2, sv0 - 0.3, base + 0.2)], B.ramp(Bl.CLAY, 0.6), 0.8, rnd)


def kale_yard(d, sd, rnd):
    """The kale yard before the west end: a bed of dug soil in rows, blue-green
    kale standing in them, and a wattle fence of hazel woven on stakes round
    its front and open end."""
    u0, u1, v0, v1 = -14.0, -1.5, -10.0, 7.0
    d.polygon(sc([gp(u0, v0, 0.1), gp(u1, v0, 0.1), gp(u1, v1, 0.1), gp(u0, v1, 0.1)]), fill=B.ramp(EARTH, 0.35))
    for k in range(5):
        v = v0 + 1.5 + k * (v1 - v0 - 2.5) / 4
        d.line(sc([gp(u0 + 0.8, v, 0.15), gp(u1 - 0.8, v, 0.15)]), fill=B.ramp(EARTH, 0.65), width=width(0.7))
    # The plants, far rows first.
    for k in range(4, -1, -1):
        v = v0 + 1.5 + k * (v1 - v0 - 2.5) / 4
        u = u0 + 1.4 + rnd.uniform(0, 0.6)
        while u < u1 - 1.0:
            x, y = gp(u, v, 0.2)
            hgt = rnd.uniform(2.4, 3.6)
            for j in range(7):
                a = -math.pi / 2 + (j - 3) * 0.42 + rnd.uniform(-0.15, 0.15)
                ln = hgt * rnd.uniform(0.6, 1.0)
                tip = (x + math.cos(a) * ln * 0.9, y + math.sin(a) * ln)
                d.line(sc([(x, y), tip]), fill=B.ramp(KALE, 0.25 + 0.12 * abs(j - 3) / 3), width=width(0.9))
                d.ellipse(((tip[0] - 0.7) * P.S, (tip[1] - 0.5) * P.S, (tip[0] + 0.7) * P.S, (tip[1] + 0.5) * P.S),
                          fill=B.ramp(KALE, rnd.uniform(0.5, 0.95)))
            u += rnd.uniform(1.9, 2.5)
    # The wattle: stakes, and hazel rods woven between them, round the front
    # and the west end.
    run = [(u0, v1), (u0, v0), (u1, v0)]
    for (a_u, a_v), (b_u, b_v) in zip(run, run[1:]):
        n = int(math.hypot(b_u - a_u, b_v - a_v) / 2.4) + 1
        stakes = [(a_u + (b_u - a_u) * k / n, a_v + (b_v - a_v) * k / n) for k in range(n + 1)]
        for k, (u, v) in enumerate(stakes):
            x, y = gp(u, v)
            sd.ellipse(((x - 0.4) * P.S, (y - 0.2) * P.S, (x + 1.6) * P.S, (y + 0.8) * P.S), fill=200)
        for u, v in stakes:
            d.line(sc([gp(u, v, 0), gp(u, v, 3.6)]), fill=B.ramp(I.OAK, 0.3), width=width(0.45))
        for row in range(4):
            h = 0.6 + row * 0.75
            pts = [gp(u, v, h + 0.25 * ((k + row) % 2)) for k, (u, v) in enumerate(stakes)]
            d.line(sc(pts), fill=B.ramp(I.WOOD, 0.3 + 0.1 * row), width=width(0.85))


def water_butt(d, sd, rnd):
    """A water butt at the near corner under the eave, a cask stood on end,
    its head open to the rain."""
    cu, cv = UW - 2.4, -2.6
    x, y = gp(cu, cv)
    sd.ellipse(((x - 2.0) * P.S, (y - 0.6) * P.S, (x + 4.6) * P.S, (y + 1.6) * P.S), fill=220)
    r, hgt = 2.3, 5.4
    pts = [(x - r, y), (x + r, y)] + [(x + r + 0.35 * math.sin(math.pi * k / 6), y - hgt * k / 6) for k in range(7)]
    pts += [(x - r - 0.35 * math.sin(math.pi * k / 6), y - hgt * k / 6) for k in range(6, -1, -1)]
    d.polygon(sc(pts), fill=B.ramp(I.OAK, 0.45))
    d.polygon(sc([(x - r, y), (x - r + 1.0, y), (x - r + 1.0, y - hgt), (x - r - 0.1, y - hgt)]), fill=B.ramp(I.OAK, 0.62))
    for h in (0.9, hgt - 0.9):
        d.line(sc([(x - r - 0.3, y - h), (x + r + 0.3, y - h)]), fill=B.ramp(I.IRON, 0.35), width=width(0.6))
    d.ellipse(((x - r) * P.S, (y - hgt - 0.8) * P.S, (x + r) * P.S, (y - hgt + 0.8) * P.S), fill=B.ramp(I.OAK, 0.2))
    d.ellipse(((x - r + 0.5) * P.S, (y - hgt - 0.5) * P.S, (x + r - 0.5) * P.S, (y - hgt + 0.5) * P.S), fill=B.ramp(I.GLASS, 0.3))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 12612


def paint_cottage(lit=False):
    lay, d, shade, sd = canvas()
    shadow(sd)
    gable_end(d, random.Random(SEED + 1), lit)
    front_wall(d, random.Random(SEED + 2), lit)
    roof(d, random.Random(SEED + 3))
    chimney(d, random.Random(SEED + 4))
    kale_yard(d, sd, random.Random(SEED + 5))
    water_butt(d, sd, random.Random(SEED + 6))
    return lay, shade


def paint_day():
    lay, shade = paint_cottage()
    return finish(lay, shade)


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


def paint_lit():
    """The day frame with what the lit paint changes laid over it."""
    day = paint_day()
    lit_lay, _ = paint_cottage(lit=True)
    dark_lay, _ = paint_cottage()
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(I.snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")


def build_sheet():
    frames = [paint_day(), paint_lit()]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


# The catalog's anchor, frame px: the middle of the cottage's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1261).
ANCHOR_PX = (106, 124)
CATALOG = os.path.join(HERE, NAME + ".json")
ASSET_ID = "df8c4075-715e-4750-a9af-1fba98ee7390"
SMOKE_ART = os.path.join(B.ROOT, "client", "scripts", "chimney_smoke.gd")


def catalog():
    """What the art dictates for its catalog rows (migration
    LLM-1261-bloomery-art): the sheet, each state's frame on it and its tag,
    the anchor, the render scale and where the lit state's light sits (the casement). Written beside this script as
    NAME.json; the engine's integration test holds the migrated rows to it."""
    fw, fh = FW * DENSITY, FH * DENSITY
    out = {
        "asset_id": ASSET_ID,
        "name": "Ironmaster's Cottage",
        "sheet_file": 'client/assets/structures/ironmaster_cottage.png',
        "sheet": 'res://assets/structures/ironmaster_cottage.png',
        "render_scale": 1,
        "frame": [fw, fh],
        "anchor_px": list(ANCHOR_PX),
        "states": [{"state": s, "src_x": i * fw, "src_y": 0, "src_w": fw, "src_h": fh, "tag": t}
                   for i, (s, t) in enumerate(zip(FRAMES, ("day-active", "night-active")))],
    }
    wx, wy = window_offset()
    out["light"] = {"state": "lit", "offset_x": wx, "offset_y": wy}
    return out


def catalog_text():
    return json.dumps(catalog(), indent=4) + "\n"


def window_offset():
    """The casement's middle from the anchor, world px: the lit state's light."""
    P.use_frame(FW, FH, density=DENSITY)
    s0, s1, h0, h1 = WINDOW
    x, y = gp((s0 + s1) / 2, 0, (h0 + h1) / 2)
    return (round(x * DENSITY - ANCHOR_PX[0]), round(y * DENSITY - ANCHOR_PX[1]))


def flue_offset():
    """The middle of the chimney's capstone from the anchor, world px, where
    the paint has it (the cottage turned): where chimney_smoke.gd's HOME_FLUES
    puffs leave (LLM-1367)."""
    if FLUE is None:
        paint_day()
    return (round(FLUE[0] * DENSITY - ANCHOR_PX[0]), round(FLUE[1] * DENSITY - ANCHOR_PX[1]))


def check(out_dir):
    """The sheet is exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the catalog manifest is what the art dictates; the
    client's smoke leaves the painted chimney."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, NAME + ".png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("ironmaster_cottage: the saved sheet differs from a fresh paint (rerun ironmaster_cottage.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("ironmaster_cottage: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("ironmaster_cottage %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("ironmaster_cottage: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    if not os.path.exists(CATALOG) or open(CATALOG, encoding="utf-8").read() != catalog_text():
        print("ironmaster_cottage: %s is not what the art dictates (rerun the painter)" % os.path.basename(CATALOG))
        ok = False
    return check_flue() and ok


def check_flue():
    """chimney_smoke.gd's HOME_FLUES has the cottage's flue where the art has it."""
    fx, fy = flue_offset()
    smoke = open(SMOKE_ART, encoding="utf-8").read()
    if '"%s": Vector2(%d, %d),' % (ASSET_ID, fx, fy) not in smoke:
        print("chimney_smoke.gd: HOME_FLUES has not the Ironmaster's Cottage's flue at (%d, %d)" % (fx, fy))
        return False
    return True


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Ironmaster's Cottage.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    if args.out == OUT_DIR:
        with open(CATALOG, "w", encoding="utf-8", newline="\n") as f:
            f.write(catalog_text())
    build_sheet().save(os.path.join(args.out, NAME + ".png"))
    print("painted ironmaster_cottage; the casement is", window_offset(), "and the flue", flue_offset(), "world px from the anchor")


if __name__ == "__main__":
    main()
