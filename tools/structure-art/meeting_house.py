"""Paints salem's Meeting House (LLM-1303). Every pixel is drawn here, no pack
art.

    python tools/structure-art/meeting_house.py
    python tools/structure-art/meeting_house.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/meeting_house.py --check     # a fresh paint, margins, the anchor, the migration, the client's constants

Writes client/assets/structures/meeting_house.png: two frames (FW x FH pack px
drawn at density 2, shown at render_scale 1), the day look and the lit look
(the lantern by the door, a few lower windows candle-lit); and
meeting_house-door.png, the doors' open steps: the three steps of their swing
across, the day look then the lit one down, each the door box (the doorway
and a pixel round it). The client (building_doors.gd) draws the step over the
building while someone comes or goes; --check holds its constants, and the
catalog rows (migration LLM-1303-meeting-house-building), to the art.

A Puritan meetinghouse of the 1680s after the Old Ship meetinghouse at Hingham
(1681), the one of its kind still standing, and made a little bigger than
life so it is the grandest building in the village (Jeff, 2026-12-11): near
square in plan and tall, two rows of windows because galleries run round
three sides inside, a hip roof rising on all four sides to a flat deck with a
balustrade, and on the deck a belfry with its bell showing. Weathered
clapboard on a fieldstone sill, a double door in the middle of the long
front under a hood on brackets, the pulpit inside on the wall facing it.

In the yard the town's justice, which the constable keeps: the stocks and the
whipping post west of the door, a mounting block east of it. No horse post:
horses will tie up at many places, so the hitching post is a prop of its own.

Seen corner-on like every building, the front facing the viewer more than
any other building's, so it stands square and solid: the long front faces
down, in the light; the east end faces down and right, in shade. The
painting kit (build, plants, fences) lives in tools/landscape-art; the
generic face painters (window, clapboards, footing, shingles) come from
house_kit.py.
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
import house_kit as I   # noqa: E402
import house as H       # noqa: E402  (its brick courses)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 208, 256

# The view. PHI is the way along the front from the near (east) corner to the
# west one, turned in the ground plan; the view squashes the ground to half
# its height. The Inn is turned 196 degrees, the Tavern 211: the meetinghouse
# is turned least, so its front is nearly square to the viewer.
PHI = 191.0
K = 1.166            # ground plan to frame px, the Inn's


def view(phi):
    r = math.radians(phi)
    return (K * math.cos(r), 0.5 * K * math.sin(r)), (-K * math.sin(r), 0.5 * K * math.cos(r))


A, BV = view(PHI)
N = (161.0, 238.0)

UW, VD = 128.0, 96.0    # the front (east-west) and the end (north-south)
E = 100.0               # the eaves
RH = 32.0               # the hip roof's rise to the deck
IN = 33.0               # how far in from the walls the deck begins
OV = 3.5                # eave overhang
GIRT = 50.0             # the girt between the floors


def bays(n, u0, u1, w):
    """n windows w wide, evenly spaced between u0 and u1."""
    step = (u1 - u0) / n
    return tuple((u0 + step * (k + 0.5) - w / 2, u0 + step * (k + 0.5) + w / 2) for k in range(n))


DOOR = (54.0, 74.0, 44.0)                          # u, u, its head: a double door in the middle of the front
LOWER = bays(2, 0.0, 50.0, 13.0) + bays(2, 78.0, UW, 13.0)
UPPER = bays(5, 0.0, UW, 13.0)
END_LOWER = bays(3, 0.0, VD, 13.0)
END_UPPER = bays(3, 0.0, VD, 13.0)
LOW_H, UP_H = (15.0, 39.0), (GIRT + 12.0, GIRT + 37.0)
BELFRY = 12.0          # half the belfry's side
STOCKS = (20.0, -12.0)  # u, v: the stocks' middle, west of the door
POST = (8.0, -11.0)     # u, v: the whipping post, at the stocks' west end
BLOCK = (84.0, 92.0)    # u, u: the mounting block, east of the door

BRONZE = ["1e1810", "3a2c18", "5a4422", "7a5e30", "9a7a40", "b89858"]
VERDIGRIS = ["2c4038", "41604e", "5c8068"]
LEAD = ["2a2a2c", "3c3c3e", "525254", "6a6a6a"]
PALETTE = I.PALETTE + BRONZE + VERDIGRIS + LEAD
LIT_PALETTE = I.LIT + I.WARM + PALETTE

LIGHT, SHADE = 0.68, 0.34


def gp(u, v, h=0.0):
    """Ground point at u along the front from the WEST corner (0) to the near,
    east one (UW), v along the end from the front (0) back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def sc(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def width(w):
    return max(1, int(w * P.S))


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


def quad(d, f, s0, s1, h0, h1, col):
    d.polygon(sc([f(s0, h0), f(s1, h0), f(s1, h1), f(s0, h1)]), fill=col)


def shade_layer(layer, k):
    """Darken a painted layer's colours by k, alpha kept: a slope turned from
    the light."""
    r, g, b, a = layer.split()
    r, g, b = (c.point(lambda p: int(p * k)) for c in (r, g, b))
    return Image.merge("RGBA", (r, g, b, a))


# ---------------------------------------------------------------- the walls

def shadow(sd):
    """The building's shadow, down and right off the east end: long, as the
    walls are tall, and longer behind the belfry."""
    a, b = gp(UW, 0), gp(UW, VD)
    sd.polygon(sc([a, b, (b[0] + 17, b[1] + 2.5), (a[0] + 15, a[1] + 7)]), fill=110)
    sd.polygon(sc([a, b, (b[0] + 13, b[1] + 1.5), (a[0] + 12, a[1] + 5.5)]), fill=255)


def east_end(d, rnd, lit=False):
    """The east end at u=UW, in shade: clapboard to the eave, two rows of
    windows, corner boards."""
    f = side(UW)
    I.footing(d, f, 0, VD, SHADE, rnd, h=4.2)
    I.clapboards(d, f, 0, VD, 4.2, E, SHADE, rnd, newer=0.03)
    I.damp_foot(d, f, 0, VD, 4.2, rnd)
    for k, (s0, s1) in enumerate(END_LOWER):
        I.window(d, f, s0, s1, LOW_H[0], LOW_H[1], SHADE, rnd, lit and k == 0, dim=0.55)
        I.drips(d, f, s0 - 1.0, s1 + 1.0, LOW_H[0] - 1.2, SHADE, rnd)
    for s0, s1 in END_UPPER:
        I.window(d, f, s0, s1, UP_H[0], UP_H[1], SHADE, rnd)
        I.drips(d, f, s0 - 1.0, s1 + 1.0, UP_H[0] - 1.2, SHADE, rnd)
    I.board(d, f, (0.9, 4.0), (1.0, E - 0.4), 2.0, SHADE + 0.04, rnd)
    I.board(d, f, (VD - 0.9, 4.0), (VD - 0.8, E - 0.4), 1.9, SHADE, rnd)
    I.board(d, f, (-0.5, E - 0.8), (VD + 0.5, E - 0.6), 1.8, SHADE - 0.04, rnd, vertical=False)


def front_wall(d, rnd, lit=False, angle=0):
    """The front: footing, clapboard, the corner boards, a girt board between
    the floors, the door in the middle, four windows below and five above."""
    f = front(0)
    I.footing(d, f, 0, UW, LIGHT, rnd, h=4.2)
    I.clapboards(d, f, 0, UW, 4.2, E, LIGHT, rnd, newer=0.05)
    # Each window its own size and height, a little: no two alike.
    jit = [(rnd.uniform(-0.6, 0.4), rnd.uniform(-0.4, 0.6), rnd.uniform(-0.8, 0.6), rnd.uniform(-0.6, 0.9)) for _ in range(9)]
    I.damp_foot(d, f, 0, UW, 4.2, rnd, skip=((DOOR[0] - 3, DOOR[1] + 3),))
    for k, (s0, s1) in enumerate(LOWER):
        j = jit[k + 4]
        I.window(d, f, s0 + j[0], s1 + j[1], LOW_H[0] + j[2], LOW_H[1] + j[3], LIGHT, rnd, lit and k in (1, 2), dim=0.5,
                 inside=("", "figure") if k == 2 else ("", ""))
        I.drips(d, f, s0 - 1.0, s1 + 1.0, LOW_H[0] - 1.2, LIGHT, rnd)
    for k, (s0, s1) in enumerate(UPPER):
        I.window(d, f, s0 + jit[k][0], s1 + jit[k][1], UP_H[0] + jit[k][2], UP_H[1] + jit[k][3], LIGHT, rnd)
        I.drips(d, f, s0 - 1.0, s1 + 1.0, UP_H[0] - 1.2, LIGHT, rnd)
    # The girt between the floors: a broad board, a little wavy, that the
    # upper windows' sills sit just above.
    I.board(d, f, (-0.3, GIRT), (UW + 0.3, GIRT + 0.4), 2.4, LIGHT - 0.06, rnd, vertical=False)
    wear(d, f, rnd)
    door(d, rnd, lit, angle)
    I.board(d, f, (0.8, 4.0), (1.0, E - 0.3), 2.0, LIGHT - 0.12, rnd)
    I.board(d, f, (UW - 0.9, 4.0), (UW - 1.0, E - 0.3), 2.1, LIGHT - 0.06, rnd)
    for _ in range(10):
        I.blob(d, f, UW - rnd.uniform(1.5, 7.0), 4.2 + abs(rnd.gauss(0, 6)), rnd.uniform(0.8, 2.0), rnd.uniform(0.6, 1.6),
               B.ramp(I.GRIME, rnd.uniform(0.3, 1.0)), rnd)
    I.board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.8, LIGHT - 0.1, rnd, vertical=False)


def wear(d, f, rnd):
    """Wear where use puts it, kept quiet: dirt splashed and rubbed on the
    boards either side of the door, where people wait and lean; a clapboard
    sprung loose low down east of the door, its shadow under it; a newer
    board patched in by the west windows."""
    u0, u1, _top = DOOR
    for s0, s1 in ((u0 - 9.0, u0 - 2.0), (u1 + 2.0, u1 + 9.0)):
        for _ in range(7):
            I.blob(d, f, rnd.uniform(s0, s1), 4.2 + abs(rnd.gauss(0, 4.0)), rnd.uniform(0.8, 1.8), rnd.uniform(0.5, 1.2),
                   B.ramp(I.GRIME, rnd.uniform(0.4, 1.0)), rnd)
        I.blob(d, f, (s0 + s1) / 2, 20.0, 2.6, 4.0, B.ramp(I.CLAP, 0.48), rnd, 8)
    a, b, h = u1 + 12.0, u1 + 21.0, 9.0
    d.polygon(sc([f(a, h - 0.4), f(b, h - 1.6), f(b, h - 0.6), f(a, h + 0.4)]), fill=B.ramp(I.CLAP, 0.1))
    d.polygon(sc([f(a, h + 0.4), f(b, h - 0.6), f(b, h + 2.2), f(a, h + 2.9)]), fill=B.ramp(I.CLAP, 0.62))
    a, b = 18.0, 27.0
    d.polygon(sc([f(a, 27.0), f(b, 27.1), f(b, 29.6), f(a, 29.5)]), fill=B.ramp(I.NEWB, 0.55))
    d.line(sc([f(a, 27.0), f(b, 27.1)]), fill=B.ramp(I.NEWB, 0.15), width=width(0.4))


def door(d, rnd, lit=False, angle=0):
    """The double door: two leaves of three boards each, Spanish brown worn to
    the wood where they are pushed, strap hinges from the jambs, a ring
    handle on each, a broad casing, a hood over it on two curved brackets, and
    a long stone step of two treads, hollowed in the middle. `angle` above 0:
    both leaves standing that far open (open_door)."""
    u0, u1, top = DOOR
    f = front(0)
    m = (u0 + u1) / 2
    I.board(d, f, (u0 - 1.3, 4.2), (u0 - 1.2, top + 1.0), 2.4, LIGHT - 0.05, rnd)
    I.board(d, f, (u1 + 1.2, 4.2), (u1 + 1.3, top + 1.0), 2.4, LIGHT - 0.08, rnd)
    quad(d, f, u0 - 0.2, u1 + 0.2, 4.2, top + 0.3, B.ramp(I.DOOR_PAINT, 0.05))
    for a_, b_, base in ((u0, m - 0.25, 0.56), (m + 0.25, u1, 0.5)):
        cuts = I.uneven(3, rnd, 0.8, 1.2)
        for k in range(3):
            a, b = a_ + (b_ - a_) * cuts[k] + 0.12, a_ + (b_ - a_) * cuts[k + 1] - 0.12
            t = base + rnd.uniform(-0.06, 0.07)
            quad(d, f, a, b, 4.4 + rnd.uniform(0, 0.3), top - rnd.uniform(0, 0.3), B.ramp(I.DOOR_PAINT, t))
            d.line(sc([f(a + 0.2, 4.8), f(a + 0.2, top - 0.5)]), fill=B.ramp(I.DOOR_PAINT, t + 0.18), width=width(0.35))
    I.blob(d, f, m - 1.6, 22.0, 1.6, 3.0, B.ramp(I.CLAP, 0.55), random.Random(11), 8)
    I.blob(d, f, m + 1.8, 21.0, 1.4, 2.6, B.ramp(I.CLAP, 0.5), random.Random(12), 8)
    for h in (12.0, 36.0):
        d.line(sc([f(u0 - 0.6, h), f(u0 + (m - u0) * 0.75, h + 0.3)]), fill=B.ramp(I.IRON, 0.15), width=width(1.0))
        d.line(sc([f(u1 + 0.6, h + 0.2), f(u1 - (u1 - m) * 0.75, h + 0.4)]), fill=B.ramp(I.IRON, 0.15), width=width(1.0))
    for s in (m - 1.4, m + 1.4):
        x, y = f(s, 22.0)
        d.ellipse(((x - 0.9) * P.S, (y - 0.9) * P.S, (x + 0.9) * P.S, (y + 0.9) * P.S), outline=B.ramp(I.IRON, 0.35), width=width(0.45))
    d.line(sc([f(m, 4.6), f(m, top - 0.2)]), fill=B.ramp(I.DOOR_PAINT, 0.0), width=width(0.45))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, 4.2, 5.0, B.ramp(I.LIT, 0.55))
    if angle:
        open_door(d, lit, angle)
    hood(d, rnd)
    # The step: two long treads of split stone.
    for (v0, v1, h, t) in ((-8.0, -3.4, 1.6, 0.55), (-3.4, 0.0, 3.0, 0.62)):
        g0, g1, g2, g3 = gp(u0 - 4.0, v0, h), gp(u1 + 4.0, v0 + 0.3, h), gp(u1 + 4.0, v1, h), gp(u0 - 4.0, v1, h)
        d.polygon(sc([g0, g1, (g1[0], g1[1] + h), (g0[0], g0[1] + h)]), fill=B.ramp(I.STONE, t - 0.36))
        d.polygon(sc([g0, g1, g2, g3]), fill=B.ramp(I.STONE, t))
        c0, c1 = gp(m - 5.0, v0 + 0.8, h), gp(m + 5.0, v1 - 0.6, h)
        d.ellipse(sc([(c0[0], c0[1] - 0.6), (c1[0], c1[1] + 0.6)]), fill=B.ramp(I.WARM, 0.55) if lit else B.ramp(I.STONE, t + 0.22))


def doorway():
    """The doorway's outline on the front, pack px: what an open door shows."""
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, 4.2), f(u1 + 0.1, 4.2), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def open_door(d, lit, angle):
    """Both leaves standing `angle` degrees open, each swung in on its own
    jamb's hinges, seen through the doorway: the meetinghouse beyond, dim by
    day, the ends of two benches and the light from the door across the floor
    boards; candlelit when lit. The leaves are painted on a layer of their own
    and laid in through the doorway, so nothing outside it changes."""
    u0, u1, top = DOOR
    f = front(0)
    if lit:
        for k in range(6):
            a, b = 4.2 + (top - 4.2) * k / 6, 4.2 + (top - 4.2) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(I.LIT, 0.6 - 0.1 * k))
        quad(d, f, u0, u1, 4.2, 7.2, B.ramp(I.WARM, 0.5))
    else:
        quad(d, f, u0, u1, 4.2, top, B.ramp(I.TRIM, 0.05))
        d.polygon(sc([f(u0, 4.2), f(u1, 4.2), f(u1 - 2.0, 10.2), f(u0 + 2.0, 10.2)]), fill=B.ramp(I.WOOD, 0.5))
        d.polygon(sc([f(u0 + 4.0, 4.2), f(u1 - 4.0, 4.2), f(u1 - 5.5, 10.2), f(u0 + 5.5, 10.2)]), fill=B.ramp(I.WOOD, 0.8))
        # Two bench ends in the gloom, either side of the aisle.
        for a, b in ((u0 + 0.6, u0 + 3.4), (u1 - 3.4, u1 - 0.6)):
            quad(d, f, a, b, 10.6, 17.0, B.ramp(I.OAK, 0.4))
            d.line(sc([f(a, 17.0), f(b, 17.0)]), fill=B.ramp(I.OAK, 0.65), width=width(0.5))
    img = d._image
    leaves = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(leaves)
    turn = math.radians(angle)
    wide = (u1 - u0) / 2
    shade = 0.62 - 0.2 * math.sin(turn)

    def west(t, h):
        return gp(u0 + t * wide * math.cos(turn), t * wide * math.sin(turn), h)

    def east(t, h):
        return gp(u1 - t * wide * math.cos(turn), t * wide * math.sin(turn), h)
    for at, tone in ((east, shade - 0.06), (west, shade)):
        for k, (a, b) in enumerate(((0.02, 0.32), (0.36, 0.64), (0.68, 0.98))):
            t = tone + (0.04, -0.03, 0.05)[k]
            ld.polygon(sc([at(a, 4.5), at(b, 4.5), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(I.DOOR_PAINT, t))
            ld.line(sc([at(a, 4.8), at(a, top - 0.5)]), fill=B.ramp(I.DOOR_PAINT, t + 0.14), width=width(0.35))
        for h in (12.0, 36.0):
            ld.line(sc([at(0.0, h), at(0.75, h + 0.3)]), fill=B.ramp(I.IRON, 0.25), width=width(1.0))
        ld.line(sc([at(1.0, 4.7), at(1.0, top - 0.4)]), fill=B.ramp(I.WARM, 0.8) if lit else B.ramp(I.WOOD, 0.85), width=width(0.7))
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).polygon(sc(doorway()), fill=255)
    leaves.putalpha(ImageChops.multiply(leaves.getchannel("A"), mask))
    img.alpha_composite(leaves)


def hood(d, rnd):
    """A hood over the door: a shingled shed roof out from the wall on two
    curved brackets, its fascia board a little sagged."""
    u0, u1, top = DOOR
    a, b, h, out = u0 - 4.5, u1 + 4.5, top + 3.5, 5.5
    for u in (a + 1.2, b - 1.2):
        pts = [gp(u, -0.2 - out * (1 - math.cos(math.pi / 2 * k / 6)), h - 9.0 + 9.0 * math.sin(math.pi / 2 * k / 6)) for k in range(7)]
        I.rough_line(d, pts, B.ramp(I.TRIM, 0.35), 1.4, rnd, 2, 0.05)
        I.rough_line(d, [gp(u, -0.2, h - 9.0), gp(u, -0.2, h)], B.ramp(I.TRIM, 0.3), 1.6, rnd, 2, 0.05)

    def at(s, t):
        x0, y0 = gp(a + (b - a) * s, -out, h)
        x1, y1 = gp(a + (b - a) * s, -0.2, h + 4.0)
        return (x0 + (x1 - x0) * t, y0 + (y1 - y0) * t + 0.5 * math.sin(math.pi * s) * (1 - t))
    I.slope_shingles(d, at, 3, 8, rnd, moss=1)
    I.rough_line(d, [at(0, 0), at(0.5, 0), at(1, 0)], B.ramp(I.TRIM, 0.45), 1.3, rnd, 4, 0.08)
    # The hood's shadow on the wall under it.
    d.polygon(sc([gp(a, 0, h - 0.5), gp(b, 0, h - 0.5), gp(b, 0, h - 3.0), gp(a, 0, h - 2.5)]), fill=B.ramp(I.CLAP, 0.1))



# ---------------------------------------------------------------- the roof

def front_slope(d, rnd):
    """The south slope of the hip roof, from the eave to the deck, cut at the
    hips."""
    e = E - 1.2
    poly = [gp(-OV, -OV, e), gp(UW + OV, -OV, e), gp(UW - IN, IN, E + RH), gp(IN, IN, E + RH)]
    dd, lay = I.clipped(d, poly)
    e0, e1 = gp(-OV, -OV, e), gp(UW + OV, -OV, e)
    rise = (gp(0, IN, E + RH)[0] - gp(0, -OV, e)[0], gp(0, IN, E + RH)[1] - gp(0, -OV, e)[1])

    def at(s, t):
        x, y = I.lerp(e0, e1, s)
        return (x + rise[0] * t, y + rise[1] * t + 0.8 * math.sin(math.pi * s) * (1 - t) * 0.6 + 0.3 * math.sin(s * 23) * (1 - t))
    I.slope_shingles(dd, at, 10, 34, rnd, gone=0.004, moss=7, newer=0.025)
    lay()
    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.8), gp(0, 0, E - 3.0)]), fill=B.ramp(I.CLAP, 0.12))


def east_slope(d, rnd):
    """The east slope, from its eave to the deck, turned from the light."""
    e = E - 1.2
    poly = [gp(UW + OV, -OV, e), gp(UW + OV, VD + OV, e), gp(UW - IN, VD - IN, E + RH), gp(UW - IN, IN, E + RH)]
    img = d._image
    layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(layer)
    e0, e1 = gp(UW + OV, -OV, e), gp(UW + OV, VD + OV, e)
    top = gp(UW - IN, 0, E + RH)
    base = gp(UW + OV, 0, e)
    rise = (top[0] - base[0], top[1] - base[1])

    def at(s, t):
        x, y = I.lerp(e0, e1, s)
        return (x + rise[0] * t, y + rise[1] * t + 0.5 * math.sin(s * 19) * (1 - t))
    I.slope_shingles(ld, at, 10, 26, rnd, gone=0.006, moss=3)
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).polygon(sc(poly), fill=255)
    layer.putalpha(ImageChops.multiply(layer.getchannel("A"), mask))
    img.alpha_composite(shade_layer(layer, 0.7))
    g = side(UW)
    d.polygon(sc([g(0, E - 0.4), g(VD, E - 0.4), g(VD, E - 3.4), g(0, E - 2.8)]), fill=B.ramp(I.CLAP, 0.05))


def hips(d, rnd):
    """The hip boards over the three hips that show, not quite true."""
    e = E - 1.6
    for a, b in ((gp(-OV, -OV, e), gp(IN, IN, E + RH)), (gp(UW + OV, -OV, e), gp(UW - IN, IN, E + RH)),
                 (gp(UW + OV, VD + OV, e), gp(UW - IN, VD - IN, E + RH))):
        I.rough_line(d, [a, b], B.ramp(I.SHINGLE, 0.78), 1.4, rnd, 6, 0.12)
        I.rough_line(d, [(a[0] + 0.3, a[1] + 0.5), (b[0] + 0.3, b[1] + 0.5)], B.ramp(I.SHINGLE, 0.15), 0.5, rnd, 6, 0.1)


def deck(d, rnd):
    """The flat deck where the hips stop: boards sheathed in lead at the
    edges, weathered dark."""
    h = E + RH
    d.polygon(sc([gp(IN, IN, h), gp(UW - IN, IN, h), gp(UW - IN, VD - IN, h), gp(IN, VD - IN, h)]), fill=B.ramp(LEAD, 0.35))
    for k in range(9):
        u = IN + (UW - 2 * IN) * (k + rnd.uniform(0.1, 0.9)) / 9
        d.line(sc([gp(u, IN, h), gp(u + rnd.uniform(-0.3, 0.3), VD - IN, h)]), fill=B.ramp(LEAD, 0.15), width=width(0.3))
    d.line(sc([gp(IN, IN, h), gp(UW - IN, IN, h)]), fill=B.ramp(LEAD, 0.85), width=width(0.6))


def balustrade(d, rnd, near):
    """The rail round the deck: turned posts at the corners, plain balusters
    between, a cap rail sagging a little. near: the front and east runs, in
    front of the belfry; else the far ones behind it."""
    h, top = E + RH, E + RH + 5.0
    a, b, c, e = (IN + 0.6, IN + 0.6), (UW - IN - 0.6, IN + 0.6), (UW - IN - 0.6, VD - IN - 0.6), (IN + 0.6, VD - IN - 0.6)
    runs = ((a, b, 0.62), (b, c, 0.32)) if near else ((e, a, 0.5), (c, e, 0.4))
    for p, q, tone in runs:
        n = int(math.hypot(q[0] - p[0], q[1] - p[1]) / 2.6)
        for k in range(1, n):
            u, v = p[0] + (q[0] - p[0]) * k / n, p[1] + (q[1] - p[1]) * k / n
            d.line(sc([gp(u, v, h), gp(u, v, top - 0.8)]), fill=B.ramp(I.TRIM, tone + 0.12 + rnd.uniform(-0.05, 0.05)), width=width(0.7))
        I.rough_line(d, [gp(p[0], p[1], top), gp((p[0] + q[0]) / 2, (p[1] + q[1]) / 2, top - 0.3), gp(q[0], q[1], top)],
                     B.ramp(I.TRIM, tone + 0.3), 1.3, rnd, 4, 0.06)
        I.rough_line(d, [gp(p[0], p[1], h + 0.8), gp(q[0], q[1], h + 0.8)], B.ramp(I.TRIM, tone - 0.15), 0.8, rnd, 4, 0.05)
        for u, v in (p, q):
            d.line(sc([gp(u, v, h), gp(u, v, top + 1.4)]), fill=B.ramp(I.TRIM, tone), width=width(1.4))
            x, y = gp(u, v, top + 1.8)
            d.ellipse(((x - 0.8) * P.S, (y - 0.8) * P.S, (x + 0.8) * P.S, (y + 0.8) * P.S), fill=B.ramp(I.TRIM, tone + 0.15))


def bell(d, cx, cy, h):
    """The bell hanging in the belfry's open stage, seen through its arches:
    bronze, a lit shoulder down its left side, a streak of verdigris, the lip
    flared and bright, the headstock beam it hangs from."""
    hw, z = 5.0, 1.45          # half its width at the lip, and its height over the profile's
    bx, by = gp(cx, cy, h)
    d.line(sc([gp(cx - BELFRY + 0.8, cy, h + 10.6), gp(cx + BELFRY - 0.8, cy, h + 10.6)]), fill=B.ramp(I.OAK, 0.45), width=width(1.8))
    d.line(sc([(bx, by - 10.4), (bx, by - 8.6)]), fill=B.ramp(I.IRON, 0.35), width=width(1.0))
    prof = [(0.0, 6.2), (0.45, 6.0), (0.62, 5.0), (0.66, 3.2), (0.74, 1.6), (0.95, 0.5), (1.08, 0.0)]
    left = [(bx - hw * w, by - hh * z) for w, hh in prof]
    right = [(bx + hw * w, by - hh * z) for w, hh in prof]
    d.polygon(sc(left + right[::-1]), fill=B.ramp(BRONZE, 0.52))
    d.polygon(sc([(bx - hw * 0.35, by - 5.8 * z), (bx - hw * 0.12, by - 5.9 * z), (bx - hw * 0.4, by - 1.0 * z), (bx - hw * 0.85, by - 0.8 * z),
                  (bx - hw * 0.62, by - 3.0 * z)]), fill=B.ramp(BRONZE, 0.9))
    d.polygon(sc([(bx + hw * 0.3, by - 5.6 * z), (bx + hw * 0.6, by - 4.8 * z), (bx + hw * 0.66, by - 3.2 * z), (bx + hw * 0.9, by - 0.6 * z),
                  (bx + hw * 0.4, by - 0.9 * z)]), fill=B.ramp(BRONZE, 0.3))
    d.line(sc([(bx + hw * 0.5, by - 4.6 * z), (bx + hw * 0.62, by - 1.6 * z)]), fill=B.ramp(VERDIGRIS, 0.8), width=width(0.6))
    d.line(sc([(bx - hw * 1.08, by - 0.1), (bx + hw * 1.08, by - 0.1)]), fill=B.ramp(BRONZE, 1.0), width=width(0.6))
    d.line(sc([(bx - hw * 0.98, by - 1.4 * z), (bx + hw * 0.98, by - 1.4 * z)]), fill=B.ramp(BRONZE, 0.25), width=width(0.4))


def belfry(d, rnd):
    """The belfry on the deck's middle: a boarded base, an open stage of four
    corner posts and arched heads with the bell hanging in it, a plate, and a
    bell-cast roof of shingles to an iron finial and vane."""
    cx, cy = UW / 2, VD / 2
    u0, u1, v0, v1 = cx - BELFRY, cx + BELFRY, cy - BELFRY, cy + BELFRY
    h0 = E + RH
    hb = h0 + 9.0          # the base's top
    hs = hb + 21.0         # the stage's top
    hp = hs + 2.2          # the plate's top
    # The base: boarded, its front lit, its east side in shade.
    for f, s0, s1, tone in ((side(u1), v0, v1, SHADE), (front(v0), u0, u1, LIGHT)):
        I.clapboards(d, f, s0, s1, h0, hb, tone, random.Random(rnd.random()))
        I.board(d, f, (s0, hb - 0.4), (s1, hb - 0.3), 1.0, tone + 0.05, rnd, vertical=False)
    # The open stage: the dark inside first, then the bell, then the posts and
    # the arched heads over them.
    for f, s0, s1 in ((side(u1), v0, v1), (front(v0), u0, u1)):
        quad(d, f, s0, s1, hb, hs, B.ramp(I.OAK, 0.05))
    far = side(u0)
    quad(d, far, v0, v1, hb, hs, B.ramp(I.OAK, 0.12))
    bell(d, cx, cy, hb + 4.6)
    for f, s0, s1, tone in ((side(u1), v0, v1, SHADE), (front(v0), u0, u1, LIGHT)):
        m = (s0 + s1) / 2
        # Arched head: the boards over the opening cut to a round arch.
        arch = [f(s0, hs)] + [f(m - (m - s0 - 1.3) * math.cos(math.pi * k / 10), hs - 5.2 + 4.0 * math.sin(math.pi * k / 10)) for k in range(11)] + [f(s1, hs)]
        d.polygon(sc(arch), fill=B.ramp(I.CLAP, tone - 0.02))
        I.rough_line(d, arch[1:-1], B.ramp(I.CLAP, tone - 0.25), 0.5, rnd, 2, 0.02)
        for s, w in ((s0 + 0.9, 1.8), (s1 - 0.9, 1.8)):
            I.board(d, f, (s, hb), (s, hs), w, tone, rnd)
        I.board(d, f, (s0 - 0.6, hs + 1.0), (s1 + 0.6, hs + 1.1), 2.2, tone + 0.06, rnd, vertical=False)
        # A rail across the opening at its foot.
        I.board(d, f, (s0 + 1.6, hb + 2.2), (s1 - 1.6, hb + 2.3), 0.8, tone - 0.06, rnd, vertical=False)
    # The roof: bell-cast, a hip of four slopes flaring out at the eave, to
    # a point; the two that show.
    apex = gp(cx, cy, hp + 18.0)
    o = 2.2
    ring = [(u0 - o, v0 - o), (u1 + o, v0 - o), (u1 + o, v1 + o)]
    for (p, q), tone in (((ring[1], ring[2]), 0.32), ((ring[0], ring[1]), 0.62)):
        pp, qq = gp(p[0], p[1], hp), gp(q[0], q[1], hp)

        def at(s, t, pp=pp, qq=qq):
            x, y = I.lerp(pp, qq, s)
            # Bell-cast: the slope flatter near the eave, steeper up.
            tt = t * t * 0.35 + t * 0.65
            return I.lerp((x, y), apex, tt)
        layer = Image.new("RGBA", d._image.size, (0, 0, 0, 0))
        I.slope_shingles(ImageDraw.Draw(layer), at, 5, 9, random.Random(rnd.random()), moss=0)
        mask = Image.new("L", d._image.size, 0)
        ImageDraw.Draw(mask).polygon(sc([at(k / 8, 0) for k in range(9)] + [apex]), fill=255)
        layer.putalpha(ImageChops.multiply(layer.getchannel("A"), mask))
        d._image.alpha_composite(shade_layer(layer, 1.0 if tone > 0.5 else 0.7))
        I.rough_line(d, [pp, qq], B.ramp(I.TRIM, tone - 0.1), 0.9, rnd, 3, 0.05)
    I.rough_line(d, [gp(*ring[1], hp), apex], B.ramp(I.SHINGLE, 0.8), 0.8, rnd, 4, 0.06)
    # The finial and the vane: an iron rod, a ball, a cock turned to the wind.
    ax, ay = apex
    d.line(sc([(ax, ay), (ax, ay - 10.0)]), fill=B.ramp(I.IRON, 0.35), width=width(0.6))
    d.ellipse(((ax - 1.0) * P.S, (ay - 2.4) * P.S, (ax + 1.0) * P.S, (ay - 0.4) * P.S), fill=B.ramp(BRONZE, 0.55))
    cy_ = ay - 8.2
    cock = [(ax - 3.6, cy_ + 0.6), (ax - 1.6, cy_ - 0.2), (ax + 0.4, cy_ - 0.4), (ax + 1.4, cy_ - 2.2), (ax + 2.4, cy_ - 2.0),
            (ax + 2.2, cy_ - 0.8), (ax + 3.0, cy_ - 0.2), (ax + 1.8, cy_ + 0.4), (ax + 0.8, cy_ + 1.6), (ax - 1.0, cy_ + 1.4),
            (ax - 2.6, cy_ + 2.6), (ax - 3.0, cy_ + 1.4)]
    d.polygon(sc(cock), fill=B.ramp(BRONZE, 0.25))
    d.line(sc(cock[:4]), fill=B.ramp(BRONZE, 0.7), width=width(0.4))
    d.line(sc([(ax - 4.2, ay - 5.2), (ax + 4.2, ay - 5.2)]), fill=B.ramp(I.IRON, 0.3), width=width(0.4))


# ---------------------------------------------------------------- the yard

def beam(d, u0, u1, v0, v1, h0, h1, pal, tone, rnd=None):
    """A squared timber from (u0, v0) to (u1, v1) on the ground plan, h0 to
    h1 high: its front lit, its east face in shade, its top lightest."""
    quad(d, side(u1), v0, v1, h0, h1, B.ramp(pal, tone - 0.24))
    quad(d, front(v0), u0, u1, h0, h1, B.ramp(pal, tone))
    d.polygon(sc([gp(u0, v0, h1), gp(u1, v0, h1), gp(u1, v1, h1), gp(u0, v1, h1)]), fill=B.ramp(pal, tone + 0.16))
    if rnd is not None and h1 - h0 > 4:
        for _ in range(2):
            s = rnd.uniform(u0 + 0.3, u1 - 0.3)
            d.line(sc([gp(s, v0 - 0.05, h0 + rnd.uniform(0.5, 2)), gp(s, v0 - 0.05, h1 - rnd.uniform(0.5, 3))]),
                   fill=B.ramp(pal, tone - 0.14), width=width(0.3))


def stocks(d, sd, rnd):
    """The stocks west of the door: two stout posts with a pair of thick
    planks between them, the leg holes in their meeting edges, an iron hasp
    to lock them; a plank bench behind for the one sat in them, worn
    smooth."""
    u, v = STOCKS
    a, b = u - 9.0, u + 9.0
    sd.polygon(sc([gp(a, v - 1.0), gp(b + 1.0, v - 1.0), gp(b + 8.0, v + 7.0), gp(a + 6.0, v + 7.0)]), fill=190)
    # The bench behind, its seat at a sitter's knee.
    bv = v + 4.5
    for s in (a + 2.0, b - 2.0):
        beam(d, s - 0.6, s + 0.6, bv + 0.4, bv + 1.6, 0, 5.0, I.OAK, 0.35)
    beam(d, a + 0.8, b - 0.8, bv, bv + 2.8, 5.0, 6.2, I.OAK, 0.52)
    d.line(sc([gp(a + 3.0, bv + 1.4, 6.25), gp(b - 3.0, bv + 1.4, 6.25)]), fill=B.ramp(I.OAK, 0.82), width=width(0.6))
    # The posts, and the planks between them.
    for s in (a, b - 2.0):
        beam(d, s, s + 2.0, v, v + 2.0, 0, 13.5, I.OAK, 0.64, rnd)
        x, y = gp(s + 1.0, v + 1.0, 13.5)
        d.polygon(sc([(x - 1.6, y), (x + 1.6, y), (x + 0.6, y - 1.2), (x - 0.6, y - 1.2)]), fill=B.ramp(I.OAK, 0.66))
    beam(d, a + 2.0, b - 2.0, v + 0.4, v + 1.8, 2.2, 7.0, I.OAK, 0.7, rnd)
    beam(d, a + 2.0, b - 2.0, v + 0.4, v + 1.8, 7.2, 11.6, I.OAK, 0.82, rnd)
    d.line(sc([gp(a + 2.0, v + 0.35, 7.1), gp(b - 2.0, v + 0.35, 7.1)]), fill=B.ramp(I.OAK, 0.05), width=width(0.4))
    for k, s in enumerate((u - 4.6, u - 1.6, u + 1.6, u + 4.6)):
        x, y = gp(s, v + 0.35, 7.1)
        r = 1.15 + 0.1 * (k % 2)
        d.ellipse(((x - r) * P.S, (y - r) * P.S, (x + r) * P.S, (y + r) * P.S), fill=B.ramp(I.OAK, 0.0))
        d.arc(((x - r) * P.S, (y - r) * P.S, (x + r) * P.S, (y + r) * P.S), 200, 340, fill=B.ramp(I.OAK, 0.85), width=width(0.4))
    # The hasp at the east end, and a staple.
    d.line(sc([gp(b - 2.6, v + 0.3, 10.0), gp(b - 2.6, v + 0.3, 5.8)]), fill=B.ramp(I.IRON, 0.45), width=width(0.7))
    x, y = gp(b - 2.6, v + 0.3, 5.4)
    d.ellipse(((x - 0.6) * P.S, (y - 0.6) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.IRON, 0.7))


def whipping_post(d, sd, rnd):
    """The whipping post at the stocks' west end, so the two read as one
    place of punishment: a tall squared oak post, weathered grey and split at
    the top, a short cross-bar at its head with a pair of iron cuffs hanging
    from it on chains, the post worn pale where hands were bound."""
    u, v = POST
    hgt = 31.0
    x, y = gp(u, v)
    sd.polygon(sc([gp(u - 1.2, v), gp(u + 1.2, v), (x + 24.0, y + 8.0), (x + 21.0, y + 9.0)]), fill=190)
    beam(d, u - 1.3, u + 1.3, v - 1.3, v + 1.3, 0, hgt, I.CLAP, 0.62, rnd)
    xt, yt = gp(u, v - 1.3, hgt)
    d.line(sc([(xt + 0.2, yt), (xt + 0.1, yt + 6.0)]), fill=B.ramp(I.CLAP, 0.2), width=width(0.4))
    quad(d, front(v - 1.35), u - 1.3, u + 1.3, 0, 3.2, B.ramp(I.GRIME, 0.3))
    I.blob(d, front(v - 1.35), u, 22.0, 0.9, 2.0, B.ramp(I.CLAP, 0.9), random.Random(5), 6)
    # The cross-bar, and the cuffs hanging from its ends.
    bar = hgt + 0.4         # flush with the top: a T, never a cross on a meetinghouse
    beam(d, u - 6.5, u + 6.5, v - 0.7, v + 0.7, bar - 2.2, bar, I.CLAP, 0.58, rnd)
    for s_ in (u - 5.2, u + 5.2):
        x0, y0 = gp(s_, v - 0.8, bar - 2.2)
        links = [(x0 + 0.25 * math.sin(k * 1.7), y0 + 1.05 * k) for k in range(5)]
        for (px, py), (qx, qy) in zip(links, links[1:]):
            d.line(sc([(px, py), (qx, qy)]), fill=B.ramp(I.IRON, 0.5 if (int(py) % 2) else 0.25), width=width(0.55))
        cx, cy = links[-1][0], links[-1][1] + 1.3
        d.ellipse(((cx - 1.4) * P.S, (cy - 1.1) * P.S, (cx + 1.4) * P.S, (cy + 1.1) * P.S), outline=B.ramp(I.IRON, 0.05), width=width(0.9))
        d.arc(((cx - 1.4) * P.S, (cy - 1.1) * P.S, (cx + 1.4) * P.S, (cy + 1.1) * P.S), 190, 300, fill=B.ramp(I.IRON, 0.75), width=width(0.4))


def mounting_block(d, sd, rnd):
    """A stone mounting block east of the door: two rough steps of fieldstone
    worn pale on their treads."""
    (u0, u1), v0, v1 = BLOCK, -9.5, -3.5
    sd.polygon(sc([gp(u0, v0), gp(u1, v0), gp(u1 + 3.0, v1 + 1.0), gp(u0 + 3.0, v1 + 1.0)]), fill=220)
    for (a, b, h, tone) in ((v0, v1, 3.0, 0.5), (v0 + 2.8, v1, 6.0, 0.58)):
        fr = front(a)
        quad(d, fr, u0, u1, 0, h, B.ramp(I.STONE, tone - 0.12))
        d.polygon(sc([gp(u0, a, h), gp(u1, a, h), gp(u1, b, h), gp(u0, b, h)]), fill=B.ramp(I.STONE, tone + 0.25))
        quad(d, side(u1), a, b, 0, h, B.ramp(I.STONE, tone - 0.3))
        for _ in range(3):
            I.blob(d, fr, rnd.uniform(u0 + 1, u1 - 1), rnd.uniform(0.6, h - 0.6), rnd.uniform(0.8, 1.4), 0.5, B.ramp(I.STONE, tone - 0.24), rnd, 6)


def lantern(d, lit=False):
    """An iron lantern on a hook east of the door, for the watch."""
    f = front(-1.6)
    s, h = DOOR[1] + 5.0, DOOR[2] - 5.0
    d.line(sc([gp(s, 0, h + 3.0), f(s, h + 3.0), f(s, h + 1.4)]), fill=B.ramp(I.IRON, 0.3), width=width(0.5))
    x, y = f(s, h)
    d.polygon(sc([(x - 1.4, y - 1.2), (x + 1.4, y - 1.2), (x + 0.4, y - 2.2), (x - 0.4, y - 2.2)]), fill=B.ramp(I.IRON, 0.3))
    d.rectangle(((x - 1.3) * P.S, (y - 1.2) * P.S, (x + 1.3) * P.S, (y + 2.6) * P.S), fill=B.ramp(I.IRON, 0.15))
    d.rectangle(((x - 0.8) * P.S, (y - 0.7) * P.S, (x + 0.8) * P.S, (y + 2.1) * P.S), fill=B.ramp(I.LIT, 0.95) if lit else B.ramp(I.CREAM, 0.25))
    d.rectangle(((x - 1.3) * P.S, (y + 2.6) * P.S, (x + 1.3) * P.S, (y + 3.2) * P.S), fill=B.ramp(I.IRON, 0.3))


# The stack of the fireplace inside (LLM-1580), up the back wall and out through the
# north slope east of the pulpit, where the room has it: its two u, its two v, its top.
STACK = (101.0, 113.0, VD - 11.0, VD - 2.0, E + RH + 15.0)


def chimney(d, rnd):
    """The brick stack behind the roof: painted before the slopes, which hide its
    foot. Its long face looks front, in the light; its east side is in shade."""
    u0, u1, v0, v1, top = STACK
    lean = 0.6

    def lift(p, h):
        return (p[0] + lean * max(0.0, (h - E) / (top - E)), p[1])
    H.brick_courses(d, lambda s, h: lift(gp(u1, s, h), h), v0, v1, E, top, 0.38, random.Random(rnd.random()))
    H.brick_courses(d, lambda s, h: lift(gp(s, v0, h), h), u0, u1, E, top, 0.64, random.Random(rnd.random()))
    # Two courses stepped out at the top, and the flue.
    for c, h0, h1 in ((0.6, top - 1.6, top), (1.2, top, top + 1.8)):
        for a, b, tone in (((u1 + c, v0 - c), (u1 + c, v1 + c), 0.36), ((u0 - c, v0 - c), (u1 + c, v0 - c), 0.62)):
            d.polygon(sc([lift(gp(*a, h0), top), lift(gp(*b, h0), top), lift(gp(*b, h1), top), lift(gp(*a, h1), top)]), fill=B.ramp(I.BRICK, tone))
    c = 1.2
    rim = [lift(gp(u, v, top + 1.8), top) for u, v in ((u0 - c, v0 - c), (u1 + c, v0 - c), (u1 + c, v1 + c), (u0 - c, v1 + c))]
    d.polygon(sc(rim), fill=B.ramp(I.BRICK, 0.8))
    mid = (sum(x for x, _ in rim) / 4, sum(y for _, y in rim) / 4)
    d.polygon(sc([I.lerp(mid, p, 0.62) for p in rim]), fill=B.rgb(I.IRON[0]))


def flue_offset():
    """The flue's middle from the anchor, world px: chimney_smoke.gd's HEARTH_FLUES."""
    u0, u1, v0, v1, top = STACK
    x, y = gp((u0 + u1) / 2, (v0 + v1) / 2, top + 1.8)
    return (round((x + 0.6) * DENSITY - ANCHOR_PX[0]), round(y * DENSITY - ANCHOR_PX[1]))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1303


def paint_house(lit=False, angle=0):
    lay, d, shade, sd = canvas()
    shadow(sd)
    east_end(d, random.Random(SEED + 1), lit)
    front_wall(d, random.Random(SEED + 2), lit, angle)
    chimney(d, random.Random(SEED + 13))
    east_slope(d, random.Random(SEED + 3))
    front_slope(d, random.Random(SEED + 4))
    hips(d, random.Random(SEED + 5))
    deck(d, random.Random(SEED + 6))
    balustrade(d, random.Random(SEED + 9), near=False)
    belfry(d, random.Random(SEED + 7))
    balustrade(d, random.Random(SEED + 10), near=True)
    lantern(d, lit)
    whipping_post(d, sd, random.Random(SEED + 8))
    stocks(d, sd, random.Random(SEED + 11))
    mounting_block(d, sd, random.Random(SEED + 12))
    return lay, shade


def finish(lay, shade):
    """plants.shrink, then the cast shadow with a dithered outer edge."""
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


def paint_day(angle=0):
    lay, shade = paint_house(angle=angle)
    return finish(lay, shade)


def paint_lit(angle=0):
    """The day frame with what the lit paint changes laid over it, so nothing
    else changes between the two."""
    day = paint_day(angle)
    lit_lay, _ = paint_house(lit=True, angle=angle)
    dark_lay, _ = paint_house(angle=angle)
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


def door_box():
    """The part of a frame an open door changes, frame px: the doorway and a
    pixel round it (the leaves are clipped to the doorway)."""
    P.use_frame(FW, FH, density=DENSITY)
    xs = [x for x, _ in doorway()]
    ys = [y for _, y in doorway()]
    return (math.floor(min(xs)) * DENSITY - DENSITY, math.floor(min(ys)) * DENSITY - DENSITY,
            math.ceil(max(xs)) * DENSITY + DENSITY, math.ceil(max(ys)) * DENSITY + DENSITY)


def door_frames():
    """For the day look then the lit one: the frame shut, and at each of
    DOOR_ANGLES the whole frame and the door box cut from it."""
    box = door_box()
    out = []
    for paint in (paint_day, paint_lit):
        shut = paint()
        out.append((shut, [(full, full.crop(box)) for full in (paint(a) for a in DOOR_ANGLES)]))
    return out


def build_door_sheet(frames=None):
    """DOOR_ANGLES across, the day look and the lit one down."""
    frames = frames or door_frames()
    fw, fh = frames[0][1][0][1].size
    sheet = Image.new("RGBA", (fw * len(DOOR_ANGLES), fh * 2), (0, 0, 0, 0))
    for j, (_shut, steps) in enumerate(frames):
        for i, (_full, cut) in enumerate(steps):
            sheet.paste(cut, (i * fw, j * fh))
    return sheet


# The catalog's anchor, frame px: the middle of the ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1303).
ANCHOR_PX = (197, 407)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1303-meeting-house-building_up.sql")
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")
SMOKE_ART = os.path.join(B.ROOT, "client", "scripts", "chimney_smoke.gd")
ASSET_ID = "ff72e4d7-9e03-4405-81ab-1304fbd4549e"


def door_at():
    """Where the door box lies from the anchor, world px, and its size: the
    client's MEETING_HOUSE_DOOR_AT and MEETING_HOUSE_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def check(out_dir):
    """The sheets are exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor; an open door changes nothing outside its box and
    each step differs from shut; the client draws the door where the art has
    it."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, "meeting_house.png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("meeting_house: the saved sheet differs from a fresh paint (rerun meeting_house.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("meeting_house: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("meeting_house %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("meeting_house: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    text = open(MIGRATION, encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(house_art, '%s', 'res://assets/structures/meeting_house.png', %d, 0, %d, %d, 1, 0)" % (name, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, "meeting_house-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("meeting_house-door: the saved sheet differs from a fresh paint (rerun meeting_house.py)")
        ok = False
    box = door_box()
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), box)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), box)
            if other.tobytes() != base.tobytes():
                print("meeting_house-door %s %d: the open door changes the frame outside its box" % (look, angle))
                ok = False
            if full.crop(box).tobytes() == shut.crop(box).tobytes():
                print("meeting_house-door %s %d: the door does not open" % (look, angle))
                ok = False
    (dx, dy), (bw, bh) = door_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ('MEETING_HOUSE := "%s"' % ASSET_ID, "MEETING_HOUSE_DOOR_AT := Vector2(%d, %d)" % (dx, dy),
                  "MEETING_HOUSE_DOOR_FRAME := Vector2(%d, %d)" % (bw, bh), "MEETING_HOUSE_DOOR_STEPS := %d" % len(DOOR_ANGLES)):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    flue = '"%s": Vector2(%d, %d),' % ((ASSET_ID,) + flue_offset())
    smoke = open(SMOKE_ART, encoding="utf-8").read()
    smoke = smoke[smoke.index("const HEARTH_FLUES := {"):]
    if not any(line.strip().startswith(flue) for line in smoke[:smoke.index("}")].splitlines()):
        print("chimney_smoke.gd: HEARTH_FLUES has no %s" % flue)
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Meeting House.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_sheet().save(os.path.join(args.out, "meeting_house.png"))
    build_door_sheet().save(os.path.join(args.out, "meeting_house-door.png"))
    at, size = door_at()
    print("painted meeting_house; the door box is at", at, "size", size)


if __name__ == "__main__":
    main()
