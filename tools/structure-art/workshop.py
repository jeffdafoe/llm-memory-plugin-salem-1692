"""Paints salem's Workshop building, Lewis Walker's wright's shop (LLM-1246).
Every pixel is drawn here, no pack art.

    python tools/structure-art/workshop.py
    python tools/structure-art/workshop.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/workshop.py --check     # a fresh paint, margins, the anchor, the migration, the client's constants

Writes client/assets/structures/workshop.png: two frames (FW x FH pack px
drawn at density 2, shown at render_scale 1), the day look and the lit look
(the front window lit from the bench inside, the lantern by the door, the
warm light they throw), and workshop-door.png, the door's open steps: the
three steps of both leaves' swing across, the day look then the lit one
down, each the door box (the doorway, the leaves' sweep and a pixel round it).
The client (building_doors.gd) draws the step over the building while
someone comes or goes, and the last step while Lewis is in; --check holds
its constants, and the catalog rows (migration LLM-1246-workshop-building),
to the art.

A country wright's shop of the 1690s, plainer than the Inn or the Tavern so
it reads as a place of work: one storey and a loft under a steep gable roof
of cedar shingles, the walls of wide vertical boards gone silver-grey with a
batten over every seam, a fieldstone sill wall. A pair of wide plank doors
in the middle of the front, big enough to roll a cart wheel through; one
casement beside them, over the bench inside (tools/interior-art/workshop.py).
An open-sided lean-to built against the east gable end keeps the planks and
the long timber dry. In the yard the trade shows: a grindstone in its frame
over its trough, a cart wheel in for mending leaning on the front, a sawhorse
with a log on it and sawdust under it, a keg of nails by the door. No chimney:
the shop has no hearth.

Seen corner-on like every building, with the Inn's and the Tavern's turn: the
long front faces down and left, in the light; the gable end faces down and
right, in shade. The generic pieces (casements, shingles, the stone sill wall,
the shrink) are the Inn's (inn.py); the painting kit lives in tools/landscape-art.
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

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 152, 128

# The shop on the ground (pack px): near corner N and the Inn's two directions.
N = (86.0, 108.0)
A = (-1.0, -0.30)
BV = (0.60, -0.50)
UW, VD = 54.0, 40.0         # the front and the gable end
E = 32.0                    # the eaves: one storey and a loft
RV = VD / 2                 # the ridge over the middle: a plain gable
PEAK = 26.0                 # the ridge over the eaves: steep
OV = 2.5                    # eave and verge overhang
SILL = 2.6                  # the fieldstone sill wall's height

# The lean-to against the east gable end: out LW from the wall, its roof
# from HIGH on the wall down to LOW at the posts.
LW = 15.0
HIGH, LOW = 25.0, 17.0

DOOR = (19.0, 36.0, 25.0)            # u, u, its head: a pair of leaves, each 8.5 wide
WINDOW = (3.2, 9.6, 13.0, 23.5)     # u, u, h, h: the casement over the bench
LOFT = (16.5, 23.5, E + 5.0, E + 12.5)   # v, v, h, h: the loft's little window in the gable


def gp(u, v, h=0.0):
    """Ground point at u along the front from the LEFT corner (0) to the near
    one (UW, the lean-to beyond it), v along the gable end from the front (0)
    back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


sc, lerp, width, quad, board, blob = I.sc, I.lerp, I.width, I.quad, I.board, I.blob


# ---------------------------------------------------------------- colours

PLANK = ["211e1b", "302c27", "433e37", "58524a", "6e675d", "868074", "9e978a"]   # vertical boards, gone silver-grey
NEWP = ["3e3226", "56473a", "70604e"]                                          # a board put in later, still brown
OCHRE = ["2a140e", "421f16", "5c2c1e", "763a28", "8e4c34", "a4603f"]            # the doors' red ochre, worn
GRIT = ["5a5044", "776a58", "948670", "ae9f86", "c6b89c"]                      # the grindstone's sandstone
EARTH = ["2c261e", "3c342a", "4e4436", "625644"]                               # bare ground under the shed, by the door
SAWDUST = ["8a7656", "a89270", "c4ae88", "dccaa2"]
PALETTE = (I.PALETTE + PLANK + NEWP + OCHRE + GRIT + EARTH + SAWDUST)
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- pieces

def boards(d, f, s0, s1, h0, h1, tone, rnd, poly=None, newer=0.05, batten=True):
    """Wide boards stood on end over a face, each of its own width and its own
    weathering, the grain running up it in darker streaks, a knot or a split
    here and there, the foot of each board ragged where it has rotted; a
    narrow batten over every seam. poly: clip to that outline (a gable)."""
    if poly is not None:
        d, lay = I.clipped(d, poly)
    quad(d, f, s0, s1, h0, h1, B.ramp(PLANK, tone - 0.32))
    s = s0
    seams = []
    while s < s1:
        w = rnd.uniform(2.6, 4.6)
        a, b = s + 0.1, min(s1, s + w)
        pal = NEWP if rnd.random() < newer else PLANK
        t = tone + rnd.uniform(-0.12, 0.08)
        foot = h0 + rnd.uniform(0.0, 0.8)
        d.polygon(sc([f(a, foot), f(b, foot + rnd.uniform(-0.3, 0.3)), f(b, h1), f(a, h1)]), fill=B.ramp(pal, t))
        for _ in range(rnd.randint(1, 3)):
            g = rnd.uniform(a + 0.4, max(a + 0.5, b - 0.4))
            g0 = rnd.uniform(foot, h1 - 4)
            d.line(sc([f(g, g0), f(g + rnd.uniform(-0.2, 0.2), min(h1, g0 + rnd.uniform(4, 14)))]),
                   fill=B.ramp(pal, t - 0.13), width=width(0.3))
        if rnd.random() < 0.18:       # a knot
            x, y = f(rnd.uniform(a + 0.8, max(a + 0.9, b - 0.8)), rnd.uniform(foot + 3, max(foot + 4, h1 - 3)))
            d.ellipse(((x - 0.5) * P.S, (y - 0.7) * P.S, (x + 0.5) * P.S, (y + 0.7) * P.S), fill=B.ramp(PLANK, t - 0.3))
        if rnd.random() < 0.1:        # a split up from the foot
            g = rnd.uniform(a + 0.5, max(a + 0.6, b - 0.5))
            d.line(sc([f(g, foot), f(g + rnd.uniform(-0.4, 0.4), foot + rnd.uniform(4, 9))]), fill=B.ramp(PLANK, 0.02), width=width(0.3))
        seams.append(b)
        s += w
    if batten:
        for b in seams[:-1]:
            board(d, f, (b, h0 + rnd.uniform(0.2, 0.8)), (b + rnd.uniform(-0.15, 0.15), h1), 1.0, tone + 0.06, rnd, pal=PLANK)
    if poly is not None:
        lay()


def wheel(d, f, cs, ch, r, rnd, spokes=12, tone=0.6, lean=None, broken=None):
    """A cart wheel on a face: an iron tyre round a felloe of six curved
    pieces, spokes from a stout hub. lean(s, h) -> face, for a wheel leaned
    back against a wall. broken: a spoke index left out."""
    def at(ang, rr):
        return f(cs + rr * math.cos(ang), ch + rr * math.sin(ang))
    # Painted on a layer of its own, so the open middle of the rim shows the
    # wall behind and not a hole.
    img = d._image
    layer = Image.new("RGBA", img.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    ring = [at(2 * math.pi * k / 36, r) for k in range(37)]
    inner = [at(2 * math.pi * k / 36, r - 0.9) for k in range(37)]
    felloe = [at(2 * math.pi * k / 36, r - 2.2) for k in range(37)]
    d.polygon(sc(ring), fill=B.ramp(I.IRON, 0.3))
    d.polygon(sc(inner), fill=B.ramp(I.WOOD, tone - 0.1))
    # The felloe's six joints.
    for k in range(6):
        a = 2 * math.pi * k / 6 + 0.2
        d.line(sc([at(a, r - 0.9), at(a, r - 2.2)]), fill=B.ramp(I.OAK, 0.1), width=width(0.35))
    d.polygon(sc(felloe), fill=(0, 0, 0, 0))
    d.line(sc(ring), fill=B.ramp(I.IRON, 0.05), width=width(0.4))
    d.line(sc(ring[3:12]), fill=B.ramp(I.IRON, 0.75), width=width(0.4))
    d.line(sc(felloe), fill=B.ramp(I.OAK, 0.15), width=width(0.35))
    for k in range(spokes):
        if broken is not None and k == broken:
            continue
        a = 2 * math.pi * k / spokes + 0.13
        d.line(sc([at(a, 1.4), at(a, r - 2.0)]), fill=B.ramp(I.WOOD, tone + rnd.uniform(-0.1, 0.06)), width=width(0.75))
    hub = [at(2 * math.pi * k / 12, 1.7) for k in range(13)]
    d.polygon(sc(hub), fill=B.ramp(I.WOOD, tone - 0.05))
    d.line(sc(hub), fill=B.ramp(I.IRON, 0.2), width=width(0.35))
    x, y = f(cs, ch)
    d.ellipse(((x - 0.6) * P.S, (y - 0.6) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.IRON, 0.1))
    img.alpha_composite(layer)


# ---------------------------------------------------------------- the shop

LIGHT, SHADE = 0.7, 0.36


def shadow(sd):
    """The shop's shadow down and right off the gable end and the lean-to."""
    a, b = gp(UW + LW, 0), gp(UW + LW, VD)
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([gp(UW, 0), a, (a[0] + 9 * grow, a[1] + 4 * grow), (b[0] + 9 * grow, b[1] + 2 * grow), b, gp(UW, VD)]), fill=v)


def gable_outline():
    return [(0, 0), (VD, 0), (VD, E), (RV, E + PEAK), (0, E)]


def gable_end(d, rnd, lit=False):
    """The east gable end, in shade: boards to the rafters, the loft's little
    window up under the ridge; below the lean-to's roof the same boards in the
    shed's own shadow."""
    f = side(UW)
    I.footing(d, f, 0, VD, SHADE, rnd, h=SILL)
    poly = [f(v, h) for v, h in gable_outline()]
    boards(d, f, 0, VD, SILL, E + PEAK, SHADE, rnd, poly)
    under = [f(-0.5, 0), f(VD + 0.5, 0), f(VD + 0.5, HIGH + 0.5), f(-0.5, HIGH + 0.5)]
    boards(d, f, 0, VD, SILL, HIGH + 1, 0.16, random.Random(rnd.random()), under, newer=0.0)
    v0, v1, h0, h1 = LOFT
    I.window(d, f, v0, v1, h0, h1, SHADE - 0.04, rnd, lit, inside=("", ""), dim=0.6)
    I.drips(d, f, v0 - 1.0, v1 + 1.0, h0 - 1.2, SHADE, rnd)
    board(d, f, (VD - 0.8, SILL), (VD - 0.8, E - 0.4), 1.6, SHADE - 0.02, rnd)


def lean_to(d, sd, rnd):
    """The open lean-to against the gable end: its back boarded, its floor
    bare earth, planks stacked flat on bearers with their ends toward the
    open side, long timbers stood up against the back, three posts carrying
    a plate under a shed roof of shingles."""
    u0, u1 = UW, UW + LW

    def roof_at(u):
        return HIGH - (HIGH - LOW) * (u - u0) / LW
    # The back, seen from inside through the open front, in shadow.
    back = front(VD - 0.6)
    boards(d, back, u0, u1, 0.0, HIGH, 0.12, random.Random(rnd.random()),
           [back(u0, 0), back(u1, 0), back(u1, roof_at(u1)), back(u0, roof_at(u0))], newer=0.0, batten=False)
    # The earth floor.
    d.polygon(sc([gp(u0, 0), gp(u1, 0), gp(u1, VD - 0.6), gp(u0, VD - 0.6)]), fill=B.ramp(EARTH, 0.35))
    for _ in range(14):
        x, y = gp(rnd.uniform(u0 + 1, u1 - 1), rnd.uniform(1, VD - 2))
        d.ellipse(((x - 0.8) * P.S, (y - 0.4) * P.S, (x + 0.8) * P.S, (y + 0.4) * P.S), fill=B.ramp(SAWDUST, rnd.uniform(0.0, 0.5)))
    # Long timbers stood up against the back, leaning, of their own lengths.
    for k in range(6):
        u = u0 + 2.0 + k * 2.1 + rnd.uniform(-0.4, 0.4)
        top = roof_at(u) - rnd.uniform(0.5, 3.0)
        a, b = gp(u, VD - 5.0), gp(u + rnd.uniform(-0.6, 0.6), VD - 1.4, top)
        d.line(sc([a, b]), fill=B.ramp(I.OAK, 0.15), width=width(1.6))
        d.line(sc([a, b]), fill=B.ramp(I.WOOD, 0.42 + rnd.uniform(-0.1, 0.1)), width=width(1.0))
    # The plank stack: bearers on the ground, planks laid flat on them in
    # courses running back into the shed, their sawn ends toward the open
    # front, each course a little ragged.
    v0, v1 = 4.0, 30.0
    a0, a1 = u0 + 1.8, u1 - 1.8
    for u in (a0 + 0.5, a1 - 0.5):
        quad(d, side(u), v0 + 1, v1, 0, 1.2, B.ramp(I.OAK, 0.2))
    h = 1.2
    for course in range(7):
        th = rnd.uniform(0.9, 1.25)
        tone = 0.55 + rnd.uniform(-0.08, 0.08) - course * 0.025
        u = a0 + rnd.uniform(-0.3, 0.6)
        while u < a1 - 0.8:
            w = rnd.uniform(2.0, 3.6)
            b_ = min(a1, u + w)
            out = rnd.uniform(-0.8, 0.8)       # a plank cut long or short
            t = tone + rnd.uniform(-0.12, 0.12)
            quad(d, front(v0 + out), u + 0.15, b_ - 0.15, h + 0.1, h + th - 0.05, B.ramp(I.WOOD, t + 0.12))
            d.line(sc([gp(u + 0.2, v0 + out, h + th - 0.1), gp(b_ - 0.2, v0 + out, h + th - 0.1)]), fill=B.ramp(I.WOOD, t + 0.28), width=width(0.3))
            u = b_
        # The stack's side toward the open end: the long edges of the planks.
        quad(d, side(a1), v0, v1, h, h + th, B.ramp(I.WOOD, tone - 0.18))
        d.line(sc([gp(a1, v0, h + th), gp(a1, v1, h + th)]), fill=B.ramp(I.WOOD, tone), width=width(0.3))
        if course == 6:
            d.polygon(sc([gp(a0, v0, h + th), gp(a1, v0, h + th), gp(a1, v1, h + th), gp(a0, v1, h + th)]), fill=B.ramp(I.WOOD, tone + 0.05))
        h += th
    # The posts and the plate, the front beam up to the gable wall.
    for v in (0.4, VD / 2, VD - 1.0):
        x0, y0 = gp(u1, v)
        sd.ellipse(((x0 - 1.0) * P.S, (y0 - 0.5) * P.S, (x0 + 3.0) * P.S, (y0 + 1.2) * P.S), fill=230)
        board(d, front(v), (u1 - 0.4, 0.0), (u1 - 0.5, LOW + 0.2), 1.4, 0.34 if v > 1 else 0.5, rnd, pal=I.OAK)
    quad(d, side(u1), -0.5, VD, LOW - 1.2, LOW + 0.1, B.ramp(I.OAK, 0.3))
    d.polygon(sc([gp(u0, 0, roof_at(u0) - 1.4), gp(u1, 0, LOW - 1.4), gp(u1, 0, LOW + 0.1), gp(u0, 0, roof_at(u0) + 0.1)]),
              fill=B.ramp(I.OAK, 0.42))
    # The shed roof.
    def at(s_, t):
        v = -OV + (VD + 2 * OV) * s_
        u = u1 + OV - (LW + OV) * t
        return gp(u, v, roof_at(u) + 0.4 + 0.4 * math.sin(s_ * 9))
    I.slope_shingles(d, at, 7, 18, rnd, gone=0.0, moss=3)
    I.rough_line(d, [at(0, 0), at(1, 0)], B.ramp(I.SHINGLE, 0.0), 0.8, rnd)
    I.rough_line(d, [gp(u1 + OV, -OV, LOW - 0.6), gp(u0, -OV, HIGH - 0.6)], B.ramp(I.TRIM, 0.35), 1.2, rnd)


def front_wall(d, rnd, lit=False, angle=0):
    """The front: the sill wall, the boards, the casement over the bench, the
    pair of doors in the middle, corner boards, the fascia under the eave."""
    f = front(0)
    I.footing(d, f, 0, UW, LIGHT, rnd, h=SILL)
    boards(d, f, 0, UW, SILL, E, LIGHT, rnd, newer=0.06)
    I.damp_foot(d, f, 0, UW, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    s0, s1, h0, h1 = WINDOW
    I.window(d, f, s0, s1, h0, h1, LIGHT, rnd, lit, inside=("", "figure"))
    I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, LIGHT, rnd)
    door(d, rnd, lit, angle)
    board(d, f, (0.8, SILL), (1.0, E - 0.3), 1.8, LIGHT - 0.12, rnd)
    board(d, f, (UW - 0.9, SILL), (UW - 1.0, E - 0.3), 1.9, LIGHT - 0.08, rnd)
    for _ in range(8):
        blob(d, f, UW - rnd.uniform(1.5, 6.0), SILL + abs(rnd.gauss(0, 5)), rnd.uniform(0.8, 2.0), rnd.uniform(0.6, 1.6),
             B.ramp(I.GRIME, rnd.uniform(0.3, 1.0)), rnd)
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.6, LIGHT - 0.1, rnd, vertical=False)


def leaf(d, at, top, tone, rnd):
    """One door leaf: three boards on a face mapped by at(t, h) (t from the
    hinge 0 to the meeting edge 1), two ledges across and a brace between
    them rising from the hinge side, long strap hinges."""
    cuts = [0.0, 0.34, 0.67, 1.0]
    for k in range(3):
        a, b = cuts[k] + 0.02, cuts[k + 1] - 0.02
        t = tone + (0.04, -0.05, 0.06)[k]
        foot = SILL + 0.3 + rnd.uniform(0, 0.4)
        d.polygon(sc([at(a, foot), at(b, foot), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(OCHRE, t))
        d.line(sc([at(a, foot + 0.4), at(a, top - 0.5)]), fill=B.ramp(OCHRE, t + 0.16), width=width(0.35))
    for h in (SILL + 4.0, top - 4.0):
        d.polygon(sc([at(0.04, h - 0.9), at(0.96, h - 0.9), at(0.96, h + 0.9), at(0.04, h + 0.9)]), fill=B.ramp(OCHRE, tone + 0.1))
        d.line(sc([at(0.04, h + 0.9), at(0.96, h + 0.9)]), fill=B.ramp(OCHRE, tone + 0.28), width=width(0.3))
    d.line(sc([at(0.1, SILL + 4.9), at(0.9, top - 4.9)]), fill=B.ramp(OCHRE, tone + 0.12), width=width(1.3))
    for h in (SILL + 4.0, top - 4.0):
        d.line(sc([at(-0.02, h), at(0.62, h + 0.2)]), fill=B.ramp(I.IRON, 0.2), width=width(0.8))


def doorway():
    """The doorway on the front, both leaves, pack px: what the open doors show."""
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, SILL), f(u1 + 0.1, SILL), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def swung(angle):
    """The two leaves swung `angle` degrees out on their jambs' hinges: each
    a face mapping at(t, h), t from the hinge (0) to the free edge (1). The
    west leaf turns out and round to the west, the east one to the east, so
    held wide they stand out from the front either side of the doorway."""
    u0, u1, _top = DOOR
    wide = (u1 - u0) / 2
    turn = math.radians(angle)

    def west(t, h):
        return gp(u0 + t * wide * math.cos(turn), -t * wide * math.sin(turn), h)

    def east(t, h):
        return gp(u1 - t * wide * math.cos(turn), -t * wide * math.sin(turn), h)
    return west, east


def open_door(d, lit, angle):
    """Both leaves standing `angle` degrees open, swung OUT (barn doors, so
    they are still seen; held wide, nearly back against the front, the
    classic barn doors flung open): the shop beyond the doorway, dim with daylight on
    the boards and the shavings, the bench's end and a wheel against the far
    wall, or lamplit; the leaves out on the ground either side, the far
    (east) one first. Held wide they show their inside faces, ledged and
    braced."""
    u0, u1, top = DOOR
    m = (u0 + u1) / 2
    f = front(0)
    if lit:
        for k in range(6):
            a, b = SILL + (top - SILL) * k / 6, SILL + (top - SILL) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(I.LIT, 0.66 - 0.1 * k))
        quad(d, f, u0, u1, SILL, SILL + 3.0, B.ramp(I.WARM, 0.5))
        quad(d, f, u0 + 2.0, m - 1.0, SILL + 9.0, SILL + 10.4, B.ramp(I.WARM, 0.3))
    else:
        quad(d, f, u0, u1, SILL, top, B.ramp(I.TRIM, 0.06))
        # The far wall's foot and the floor coming toward us, lighter.
        d.polygon(sc([f(u0, SILL), f(u1, SILL), f(u1 - 1.0, SILL + 5.0), f(u0 + 1.4, SILL + 5.0)]), fill=B.ramp(I.WOOD, 0.8))
        # The bench's end in the gloom at the left, a wheel at the right.
        quad(d, f, u0 + 2.0, m - 1.0, SILL + 8.6, SILL + 10.0, B.ramp(I.WOOD, 0.42))
        for x in (u0 + 2.6, m - 1.8):
            quad(d, f, x, x + 0.8, SILL + 5.0, SILL + 8.6, B.ramp(I.WOOD, 0.28))
        cx, ch, r = u1 - 4.0, SILL + 9.0, 3.6
        ring = [f(cx + r * math.cos(2 * math.pi * k / 20), ch + r * math.sin(2 * math.pi * k / 20)) for k in range(21)]
        d.line(sc(ring), fill=B.ramp(I.WOOD, 0.38), width=width(0.6))
        for k in range(6):
            a = math.pi * k / 3
            d.line(sc([f(cx, ch), f(cx + r * math.cos(a), ch + r * math.sin(a))]), fill=B.ramp(I.WOOD, 0.34), width=width(0.4))
        for k in range(9):
            x, y = f(u0 + 1.2 + k * 1.7, SILL + 0.8 + (k % 2) * 1.1)
            d.ellipse(((x - 0.5) * P.S, (y - 0.3) * P.S, (x + 0.5) * P.S, (y + 0.3) * P.S), fill=B.ramp(SAWDUST, 0.9))
    turn = math.radians(angle)
    west, east = swung(angle)
    # A leaf turned out past square shows its inside face, in less light.
    shade = 0.58 - 0.14 * max(0.0, -math.cos(turn)) - 0.06 * math.sin(turn)
    for at, seed, tone in ((east, 4, shade - 0.05), (west, 3, shade)):
        leaf(d, at, top, tone, random.Random(seed))
        d.line(sc([at(1.0, SILL + 0.3), at(1.0, top - 0.4)]), fill=B.ramp(OCHRE, 0.0), width=width(0.6))
        d.line(sc([at(0.0, SILL + 0.3), at(0.0, top - 0.4)]), fill=B.ramp(OCHRE, 0.05), width=width(0.4))


def leaf_points(angle):
    """Every corner of both leaves swung `angle` degrees out, pack px."""
    top = DOOR[2]
    pts = []
    for at in swung(angle):
        for t in (0.0, 1.0):
            for h in (SILL, top):
                pts.append(at(t, h))
    return pts


def door(d, rnd, lit=False, angle=0):
    """The pair of doors: red-ochre boards worn to the grey wood low down and
    where hands push, ledged and braced, iron straps; a heavy board casing and
    a lintel; an oak threshold worn hollow, and the ground before it beaten
    bare with sawdust in it. `angle` above 0: both leaves that far open, out."""
    u0, u1, top = DOOR
    m = (u0 + u1) / 2
    f = front(0)
    # The ground before the doors, beaten bare by feet and wheels.
    pts = [gp(u0 - 2.5, 0, 0.1), gp(u1 + 2.5, 0, 0.1)]
    for k in range(8, -1, -1):
        pts.append(gp(u0 - 1.5 + (u1 - u0 + 3.0) * k / 8, -5.5 - rnd.uniform(0, 2.5) * math.sin(math.pi * k / 8), 0.1))
    d.polygon(sc(pts), fill=B.ramp(EARTH, 0.7))
    for _ in range(10):
        x, y = gp(rnd.uniform(u0, u1), -rnd.uniform(1.0, 5.0), 0.1)
        d.ellipse(((x - 0.6) * P.S, (y - 0.3) * P.S, (x + 0.6) * P.S, (y + 0.3) * P.S), fill=B.ramp(SAWDUST, rnd.uniform(0.2, 0.8)))
    board(d, f, (u0 - 1.1, SILL), (u0 - 1.0, top + 0.8), 2.0, LIGHT - 0.06, rnd)
    board(d, f, (u1 + 1.0, SILL), (u1 + 1.1, top + 0.8), 2.0, LIGHT - 0.09, rnd)
    board(d, f, (u0 - 2.8, top + 1.6), (u1 + 2.8, top + 1.9), 2.4, LIGHT - 0.02, rnd, vertical=False)
    d.line(sc([f(u0 - 3.0, top + 2.9), f(u1 + 3.0, top + 3.1)]), fill=B.ramp(I.TRIM, 0.85), width=width(0.5))
    quad(d, f, u0 - 0.2, u1 + 0.2, SILL, top + 0.3, B.ramp(OCHRE, 0.04))
    leaf(d, lambda t, h: f(u0 + (m - u0) * t, h), top, 0.58, random.Random(1))
    leaf(d, lambda t, h: f(u1 - (u1 - m) * t, h), top, 0.54, random.Random(2))
    d.line(sc([f(m, SILL + 0.3), f(m, top)]), fill=B.ramp(OCHRE, 0.0), width=width(0.45))
    # Worn grey where hands push, by the meeting edges, and the foot scuffed.
    blob(d, f, m - 1.4, 14.0, 1.2, 2.4, B.ramp(PLANK, 0.5), random.Random(7), 8)
    blob(d, f, m + 1.5, 13.0, 1.1, 2.0, B.ramp(PLANK, 0.45), random.Random(8), 8)
    for s in (u0 + 2.0, m + 2.5, u1 - 2.0):
        blob(d, f, s, SILL + 1.2, 1.6, 0.9, B.ramp(PLANK, 0.32), random.Random(int(s * 10)), 7)
    # The latch and its bar.
    d.line(sc([f(m - 2.2, 15.0), f(m + 2.4, 15.0)]), fill=B.ramp(I.IRON, 0.25), width=width(0.7))
    x, y = f(m + 0.6, 14.1)
    d.ellipse(((x - 0.6) * P.S, (y - 0.6) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.IRON, 0.7))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, SILL, SILL + 0.8, B.ramp(I.LIT, 0.7))
        d.line(sc([f(m, SILL + 1.0), f(m, top * 0.55)]), fill=B.ramp(I.WARM, 0.5), width=width(0.4))
    # The threshold: an oak sill, hollowed where feet and wheels cross.
    t0, t1 = gp(u0 - 1.6, -1.6, 0.9), gp(u1 + 1.6, -1.6, 0.9)
    t2, t3 = gp(u1 + 1.6, 0, 0.9), gp(u0 - 1.6, 0, 0.9)
    d.polygon(sc([t0, t1, (t1[0], t1[1] + 0.9), (t0[0], t0[1] + 0.9)]), fill=B.ramp(I.OAK, 0.3))
    d.polygon(sc([t0, t1, t2, t3]), fill=B.ramp(I.WOOD, 0.45))
    c0, c1 = gp(u0 + 2.0, -1.2, 0.9), gp(u1 - 2.0, -0.4, 0.9)
    d.line(sc([c0, c1]), fill=B.ramp(I.WARM, 0.6) if lit else B.ramp(I.WOOD, 0.72), width=width(0.6))
    if angle:
        open_door(d, lit, angle)



def slope(d, rnd):
    """The front slope of the roof, its ridge sagging a little and its eave
    wavering, and the verge over the gable end with the back slope's end
    seen past it."""
    e0, e1 = gp(-OV, -OV, E - 1.2), gp(UW + OV, -OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.2 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 13)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.6 * math.sin(s_ * 9 + 0.4) + 0.3 * math.sin(s_ * 23)), ridge(s_), t)

    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.2), gp(0, 0, E - 2.6)]), fill=B.ramp(PLANK, 0.1))
    g, f = side(UW), side(UW + OV)
    apex = f(RV, E + PEAK + 1.8)
    back_end = f(VD + OV, E - 1.6)
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.2))
    I.slope_shingles(d, at, 12, 26, rnd, gone=0.003, moss=5, newer=0.03)
    I.rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(I.SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    for end in (f(-OV, E - 1.6), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.3), 2.0, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.6), 0.5, rnd)


def lantern(d, lit=False):
    """An iron lantern on a hook east of the doors, clear of the east leaf
    swung wide; lit, its horn panes glow."""
    f = front(-1.6)
    s, h = DOOR[1] + 11.0, DOOR[2] - 5.0
    d.line(sc([gp(s, 0, h + 3.0), f(s, h + 3.0), f(s, h + 1.4)]), fill=B.ramp(I.IRON, 0.3), width=width(0.5))
    x, y = f(s, h)
    d.polygon(sc([(x - 1.4, y - 1.2), (x + 1.4, y - 1.2), (x + 0.4, y - 2.2), (x - 0.4, y - 2.2)]), fill=B.ramp(I.IRON, 0.3))
    d.rectangle(((x - 1.3) * P.S, (y - 1.2) * P.S, (x + 1.3) * P.S, (y + 2.6) * P.S), fill=B.ramp(I.IRON, 0.15))
    d.rectangle(((x - 0.8) * P.S, (y - 0.7) * P.S, (x + 0.8) * P.S, (y + 2.1) * P.S), fill=B.ramp(I.LIT, 0.95) if lit else B.ramp(I.CREAM, 0.25))
    d.rectangle(((x - 1.3) * P.S, (y + 2.6) * P.S, (x + 1.3) * P.S, (y + 3.2) * P.S), fill=B.ramp(I.IRON, 0.3))


def leaning_wheel(d, sd, rnd):
    """A cart wheel in for mending, leaned back against the lean-to's front
    post, a spoke out of it."""
    r, cs = 8.2, 61.0
    x0, y0 = gp(cs, -3.0)
    sd.ellipse(((x0 - 6.0) * P.S, (y0 - 1.0) * P.S, (x0 + 6.0) * P.S, (y0 + 1.6) * P.S), fill=200)

    def lean(s, h):
        return gp(s, -3.2 + 2.6 * h / (2 * r), h)
    wheel(d, lean, cs, r + 0.1, r, rnd, broken=4)


def keg(d, sd, rnd):
    """A keg of nails by the doors, its head off and the nails heaped in it."""
    u0, u1, v = DOOR[1] + 12.4, DOOR[1] + 16.2, -2.6
    hgt = 6.0
    x0, y0 = gp((u0 + u1) / 2, v)
    sd.ellipse(((x0 - 2.0) * P.S, (y0 - 0.6) * P.S, (x0 + 5.0) * P.S, (y0 + 1.6) * P.S), fill=220)
    f = front(v)
    m = (u0 + u1) / 2
    bulge = 0.5
    pts = [f(u0, 0), f(u1, 0)] + [f(u1 + bulge * math.sin(math.pi * k / 6), hgt * k / 6) for k in range(7)]
    pts += [f(u0 - bulge * math.sin(math.pi * k / 6), hgt * k / 6) for k in range(6, -1, -1)]
    d.polygon(sc(pts), fill=B.ramp(I.OAK, 0.45))
    for k in range(4):
        s = u0 + (u1 - u0) * (k + 0.5) / 4
        d.line(sc([f(s, 0.3), f(s, hgt - 0.3)]), fill=B.ramp(I.OAK, 0.3), width=width(0.3))
    d.line(sc([f(u0 - 0.2, 0.3), f(u0 - 0.4, hgt - 0.3)]), fill=B.ramp(I.OAK, 0.62), width=width(0.4))
    for h in (1.0, hgt - 1.0):
        d.line(sc([f(u0 - 0.3, h), f(u1 + 0.3, h)]), fill=B.ramp(I.IRON, 0.35), width=width(0.7))
    top = [gp(m + 2.4 * math.cos(2 * math.pi * k / 12), v + 2.2 * math.sin(2 * math.pi * k / 12), hgt) for k in range(13)]
    d.polygon(sc(top), fill=B.ramp(I.IRON, 0.12))
    for _ in range(16):
        x, y = gp(m + rnd.uniform(-1.8, 1.8), v + rnd.uniform(-1.6, 1.6), hgt + rnd.uniform(0.2, 1.0))
        d.point((x * P.S, y * P.S), fill=B.ramp(I.IRON, rnd.uniform(0.4, 0.95)))
        d.line(sc([(x, y), (x + rnd.uniform(-0.6, 0.6), y + 0.4)]), fill=B.ramp(I.IRON, rnd.uniform(0.3, 0.8)), width=width(0.3))


def sawhorse(d, sd, rnd):
    """A sawhorse west of the shop with a fresh plank across it half sawn
    through, the frame saw standing in the cut, sawdust heaped under it."""
    v = -6.5
    a, b = -10.0, -2.0
    sd.polygon(sc([gp(a - 2, v - 2.0), gp(b + 2, v - 2.0), gp(b + 6.0, v + 1.5), gp(a + 2.0, v + 1.5)]), fill=170)
    cut = -0.6
    for k in range(18):
        x, y = gp(cut + rnd.gauss(0, 1.0), v + rnd.gauss(0, 1.0), 0.1)
        r = rnd.uniform(0.5, 1.1)
        d.ellipse(((x - r) * P.S, (y - r * 0.5) * P.S, (x + r) * P.S, (y + r * 0.5) * P.S), fill=B.ramp(SAWDUST, rnd.uniform(0.2, 0.9)))
    top = 6.0
    # The horse: a beam on two splayed pairs of legs, the far legs first.
    for dv in (2.2, -2.2):
        for u in (a + 1.2, b - 1.2):
            d.line(sc([gp(u + (0.8 if u > a + 2 else -0.8), v + dv), gp(u, v, top - 0.4)]), fill=B.ramp(I.OAK, 0.3 if dv > 0 else 0.5), width=width(0.9))
        if dv > 0:
            quad(d, front(v), a, b, top - 1.0, top, B.ramp(I.OAK, 0.55))
            d.line(sc([gp(a, v, top), gp(b, v, top)]), fill=B.ramp(I.OAK, 0.75), width=width(0.35))
    # The plank: long, pale and new, overhanging both ends, its top lit.
    la, lb, w, th = a - 4.0, b + 5.0, 3.2, 0.9
    v0, v1 = v - w / 2, v + w / 2
    d.polygon(sc([gp(la, v0, top + th), gp(lb, v0, top + th), gp(lb, v1, top + th), gp(la, v1, top + th)]), fill=B.ramp(I.WOOD, 0.85))
    quad(d, front(v0), la, lb, top, top + th, B.ramp(I.WOOD, 0.5))
    quad(d, side(lb), v0, v1, top, top + th, B.ramp(I.WOOD, 0.62))
    for _ in range(4):
        s0 = rnd.uniform(la + 1, lb - 4)
        d.line(sc([gp(s0, v0 + rnd.uniform(0.5, w - 0.5), top + th), gp(s0 + rnd.uniform(2, 4), v0 + rnd.uniform(0.5, w - 0.5), top + th)]),
               fill=B.ramp(I.WOOD, 0.68), width=width(0.3))
    # The cut, part way across, and the frame saw standing in it: the blade,
    # two cheeks and the stretcher between them.
    d.line(sc([gp(cut, v0, top + th), gp(cut, v0 + w * 0.55, top + th)]), fill=B.ramp(I.OAK, 0.05), width=width(0.4))
    d.line(sc([gp(cut, v0, top), gp(cut, v0, top + th)]), fill=B.ramp(I.OAK, 0.05), width=width(0.4))
    sv = v0 + w * 0.55
    d.line(sc([gp(cut, sv, top + th), gp(cut, sv - 0.4, top + th + 9.0)]), fill=B.ramp(I.IRON, 0.75), width=width(0.4))
    for dv, h0, h1 in ((-1.6, -0.6, 10.0), (1.6, -0.6, 10.0)):
        d.line(sc([gp(cut, sv + dv, top + th + h0 + 1.6), gp(cut, sv + dv - 0.4, top + th + h1)]), fill=B.ramp(I.WOOD, 0.45), width=width(0.7))
    d.line(sc([gp(cut, sv - 1.6, top + th + 5.0), gp(cut, sv + 1.6, top + th + 5.0)]), fill=B.ramp(I.WOOD, 0.4), width=width(0.6))


def grindstone(d, sd, rnd):
    """The grindstone in the yard: a sandstone wheel turned edge-on to the
    front, on an iron axle between two posts, its foot running in a trough of
    water, the crank on the axle's near end."""
    cu, v, ch, r = 4.0, -12.0, 8.0, 4.6
    x0, y0 = gp(cu, v)
    sd.ellipse(((x0 - 5.0) * P.S, (y0 - 1.6) * P.S, (x0 + 8.0) * P.S, (y0 + 2.4) * P.S), fill=200)
    # The trough, the water dark in it.
    ta, tb, tv0, tv1, th = cu - 2.0, cu + 2.0, v - 5.4, v + 5.4, 3.0
    d.polygon(sc([gp(ta, tv0, th), gp(tb, tv0, th), gp(tb, tv1, th), gp(ta, tv1, th)]), fill=B.ramp(I.OAK, 0.2))
    d.polygon(sc([gp(ta + 0.5, tv0 + 0.5, th - 0.6), gp(tb - 0.5, tv0 + 0.5, th - 0.6), gp(tb - 0.5, tv1 - 0.5, th - 0.6), gp(ta + 0.5, tv1 - 0.5, th - 0.6)]),
              fill=B.ramp(I.GLASS, 0.18))
    # The far post, behind the stone.
    board(d, side(cu - 3.4), (v, 0), (v, ch + 1.2), 1.3, 0.3, rnd, pal=I.OAK)
    # The stone: its far face, its tread, its near face (in shade, toward us).
    far, near = side(cu - 0.9), side(cu + 0.9)
    disc = [(v + r * math.cos(2 * math.pi * k / 28), ch + r * math.sin(2 * math.pi * k / 28)) for k in range(29)]
    d.polygon(sc([far(*p) for p in disc]), fill=B.ramp(GRIT, 0.2))
    for k in range(28):
        p, q = disc[k], disc[k + 1]
        d.polygon(sc([far(*p), far(*q), near(*q), near(*p)]), fill=B.ramp(GRIT, 0.66 if p[1] > ch else 0.48))
    d.polygon(sc([near(*p) for p in disc]), fill=B.ramp(GRIT, 0.36))
    d.line(sc([near(*p) for p in disc]), fill=B.ramp(GRIT, 0.05), width=width(0.4))
    d.line(sc([near(*p) for p in disc[8:15]]), fill=B.ramp(GRIT, 0.75), width=width(0.4))
    for _ in range(6):
        a, rr = rnd.uniform(0, 2 * math.pi), rnd.uniform(1.0, r - 0.8)
        x, y = near(v + rr * math.cos(a), ch + rr * math.sin(a))
        d.point((x * P.S, y * P.S), fill=B.ramp(GRIT, 0.18))
    # The trough's sides toward us, over the stone's foot.
    quad(d, front(tv0), ta, tb, 0, th, B.ramp(I.OAK, 0.5))
    quad(d, side(tb), tv0, tv1, 0, th, B.ramp(I.OAK, 0.3))
    d.line(sc([gp(tb, tv0, th), gp(tb, tv1, th)]), fill=B.ramp(I.OAK, 0.6), width=width(0.4))
    d.line(sc([gp(ta, tv0, th), gp(tb, tv0, th)]), fill=B.ramp(I.OAK, 0.7), width=width(0.4))
    # The axle's hub, the near post, the crank.
    x, y = near(v, ch)
    d.ellipse(((x - 0.7) * P.S, (y - 0.7) * P.S, (x + 0.7) * P.S, (y + 0.7) * P.S), fill=B.ramp(I.IRON, 0.25))
    board(d, side(cu + 3.4), (v, 0), (v, ch + 1.2), 1.3, 0.42, rnd, pal=I.OAK)
    d.line(sc([gp(cu + 0.9, v, ch), gp(cu + 4.2, v, ch)]), fill=B.ramp(I.IRON, 0.3), width=width(0.7))
    c0, c1 = gp(cu + 4.2, v, ch), gp(cu + 4.2, v - 0.6, ch - 3.2)
    d.line(sc([c0, c1]), fill=B.ramp(I.IRON, 0.35), width=width(0.7))
    d.line(sc([c1, gp(cu + 6.4, v - 0.6, ch - 3.2)]), fill=B.ramp(I.WOOD, 0.55), width=width(1.0))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1246


def paint_shop(lit=False, angle=0):
    lay, d, shade, sd = canvas()
    shadow(sd)
    gable_end(d, random.Random(SEED + 1), lit)
    lean_to(d, sd, random.Random(SEED + 2))
    front_wall(d, random.Random(SEED + 3), lit, angle)
    slope(d, random.Random(SEED + 4))
    leaning_wheel(d, sd, random.Random(SEED + 5))
    keg(d, sd, random.Random(SEED + 6))
    lantern(d, lit)
    sawhorse(d, sd, random.Random(SEED + 7))
    grindstone(d, sd, random.Random(SEED + 8))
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


def paint_day(angle=0):
    lay, shade = paint_shop(angle=angle)
    return finish(lay, shade)


def paint_lit(angle=0):
    """The day frame with what the lit paint changes laid over it."""
    day = paint_day(angle)
    lit_lay, _ = paint_shop(lit=True, angle=angle)
    dark_lay, _ = paint_shop(angle=angle)
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(I.snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")
DOOR_ANGLES = (60, 115, 168)    # out; the client holds the last while the keeper is in


def build_sheet():
    frames = [paint_day(), paint_lit()]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


def door_box():
    P.use_frame(FW, FH, density=DENSITY)
    pts = doorway() + [p for a in DOOR_ANGLES for p in leaf_points(a)]
    xs = [x for x, _ in pts]
    ys = [y for _, y in pts]
    # Two pack px round it: the swung leaves' outline reaches a pixel past
    # their corners, and the box's rim must stay the picture's own.
    return (math.floor(min(xs)) * DENSITY - 2 * DENSITY, math.floor(min(ys)) * DENSITY - 2 * DENSITY,
            math.ceil(max(xs)) * DENSITY + 2 * DENSITY, math.ceil(max(ys)) * DENSITY + 2 * DENSITY)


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


# The catalog's anchor, frame px: the middle of the shop's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1246).
ANCHOR_PX = (142, 180)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1246-workshop-building_up.sql")
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")
ASSET_ID = "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"


def door_at():
    """Where the door box lies from the anchor, world px, and its size: the
    client's WORKSHOP_DOOR_AT and WORKSHOP_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def check(out_dir):
    """The sheets are exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor; an open door changes nothing outside its box;
    the client draws the doors where the art has them."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, "workshop.png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("workshop: the saved sheet differs from a fresh paint (rerun workshop.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("workshop: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("workshop %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("workshop: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    text = open(MIGRATION, encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(shop_art, '%s', 'res://assets/structures/workshop.png', %d, 0, %d, %d, 1, 0)" % (name, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, "workshop-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("workshop-door: the saved sheet differs from a fresh paint (rerun workshop.py)")
        ok = False
    box = door_box()
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), box)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), box)
            if other.tobytes() != base.tobytes():
                print("workshop-door %s %d: the open doors change the frame outside their box" % (look, angle))
                ok = False
            if full.crop(box).tobytes() == shut.crop(box).tobytes():
                print("workshop-door %s %d: the doors do not open" % (look, angle))
                ok = False
    (dx, dy), (bw, bh) = door_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ('WORKSHOP := "%s"' % ASSET_ID, "WORKSHOP_DOOR_AT := Vector2(%d, %d)" % (dx, dy),
                  "WORKSHOP_DOOR_FRAME := Vector2(%d, %d)" % (bw, bh), "WORKSHOP_DOOR_STEPS := %d" % len(DOOR_ANGLES)):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Workshop.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_sheet().save(os.path.join(args.out, "workshop.png"))
    build_door_sheet().save(os.path.join(args.out, "workshop-door.png"))
    at, size = door_at()
    print("painted workshop; the door box is at", at, "size", size)


if __name__ == "__main__":
    main()
