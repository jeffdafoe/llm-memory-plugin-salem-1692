"""Paints salem's hall houses: House West (Small) (LLM-1259), whose door is in
the west gable end, House South (Small) (LLM-1275), whose door is in the long
south wall, House West (Medium) (LLM-1278), the bigger household, its door in
the west gable end too, and House North (Small) (LLM-1292), its door at the
back, out of sight: one plan, three ways in, two sizes. Every pixel is drawn
here, no pack art.

    python tools/structure-art/house.py                            # every house
    python tools/structure-art/house.py --house house_south_small  # one of them
    python tools/structure-art/house.py --out DIR                  # elsewhere (prototypes)
    python tools/structure-art/house.py --house NAME --seed N --out DIR   # a variant of one house
    python tools/structure-art/house.py --check                    # a fresh paint, margins, the anchor, the migration, the client's constants

Writes, for each house in HOUSES, client/assets/structures/<name>.png: two
frames (FW x FH pack px drawn at density 2, shown at render_scale 1), the day
look and the lit look (firelight in the casements, a candle in the loft window,
light under the door), and <name>-door.png, the door's open steps: three steps
of its swing across, the day look then the lit one down, each the door box (the
doorway and a pixel round it); a house whose door is out of sight has none. The client (building_doors.gd) draws the step
over the house while someone comes or goes; --check holds its constants, and
the catalog rows (each house's MIGRATION), to the art.

A one-room hall house of the 1690s, the commonest home in the village: one
storey and a loft under a steep gable roof of cedar shingles, clapboard gone
grey on the oak frame, a fieldstone sill wall. Its long south wall faces the
village; the loft's little window is in the west gable end. The chimney is
laid up in fieldstone and clay and comes up through the roof by the ridge.
Split wood is stacked against the south wall at its east end, under the eave,
the end grain out, and the chopping block stands in the yard with the axe in
it. The plank door has a flat step stone before it and a path worn from it out
to the yard.

  House West (Small): the door in the west gable end under the loft window, a
  casement at each end of the south wall, the chimney at the east end away
  from the door, the path out to the south-west. The room inside is the
  home_red_tiny plan.
  House South (Small): the door in the south wall a little east of the middle
  between two casements, the chimney at the west end, the path out to the
  south. Laid out on the home_red_small room inside: its hearth at the west end
  of the back wall, its door a little east of the middle of the near wall.
  House West (Medium): House West (Small)'s door and chimney on a south wall a
  third longer, three casements along it, turned 14 degrees further so it does
  not read as the small house drawn bigger. On its east end a lean-to woodshed
  put up later by a rougher hand: lower, a roof of long grey boards, out of
  line with the house's walls, open to the south with the firewood stacked
  inside. The room inside is the home_red_medium plan, its hearth at the east
  end (LLM-1278).
  House North (Small): the small plan turned the other way, the east gable
  toward the viewer (FACING "east"); the door in the north wall out of sight,
  so none is painted and there is no door sheet; a brick stack at the west end
  over the home_blue_tiny room's brick hearth; the clapboard painted Spanish
  brown, faded, and less weather than its neighbours: the better-kept house.

Seen nearly straight on, turned a little: the south wall faces down, its
east end a little farther off; the west gable end shows to the left, in the
light. The houses keep the way their door points (Jeff, 2026-12-06), and the
name says it: House West goes in from the west, House South from the south.
(Small): one room and a loft, for a couple or a small household; (Medium):
the same room longer, for a bigger one.
The generic pieces (clapboard, shingles, the sill wall, the shrink) are the
Inn's (inn.py); the painting kit lives in tools/landscape-art.

Each house's SEED drives every random draw. The same house painted with
another seed is the same plan with its own boards, shingles, stones, wear and
woodpile: a variant for another home, if one is wanted.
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

# The house on the ground (pack px): its south-east corner N, the way along
# the south wall to the west (A) and the way back to the north (BV), each a
# house's own (BASE, HOUSES). The small houses are turned about 25 degrees, the
# other way from the Inn's: the west end comes toward the viewer, so the south
# wall's west corner is the nearest and the west gable end shows.
VD = 44.0                   # the gable ends: with the small houses' 48 of south wall, about 18 by
                            # 16 feet, a hall for a family (LLM-1273; at 30 deep it read as a shed
                            # beside a villager). UW, the south wall, is in BASE and HOUSES.
E = 34.0                    # the eaves: one storey and a loft under the roof
RV = VD / 2                 # the ridge over the middle: a plain gable
PEAK = 32.0                 # the ridge over the eaves: steep (32 over 22, a little shallower than 24 over 15 at 30 deep)
OV = 2.4                    # eave and verge overhang
SILL = 2.8                  # the fieldstone sill wall's height

LOFT = (19.5, 24.5, E + 4.5, E + 11.0)   # v, v, h, h: the loft's little window in the west gable end
WOOD_DEPTH = 4.2                    # how far the woodpile stands out from the wall


# What differs between the houses. use() lays one house's values over this
# module's names, so every painter below reads the house being painted.
#   DOOR_WALL  "west": the door in the west gable end, along v; "south": in the
#              south wall, along u; "north": in the north wall, out of sight
#              behind the house, so nothing of it is painted (on_wall)
#   DOOR       s, s, its head: the door's two jambs along its wall, and its top
#   WINDOWS    the south wall's casements: u, u, h, h, a cloth half drawn
#   CHIMNEY    u, u: where the stack comes up by the ridge
#   WOOD_U     u, u: the woodpile against the south wall
#   BLOCK_U    u: the chopping block in the yard
#   PATH       how far the path bends along the wall and runs out from it
# The plan's size and its frame, as the small houses have them; a house
# that is bigger says so in its own HOUSES entry.
#   A, BV      the way along the south wall to the west and the way back to the north
#   N          the south-east corner of the house on the frame
#   UW         the south wall's length
#   ROOF_N     the shingles across the front slope (22 across 48 keeps their size)
#   FW, FH     the frame (pack px)
#   ANCHOR_PX  the catalog's anchor: gp(UW / 2, VD / 2) at density 2, to the whole pixel
#   SHED       u, h, h, v, v: a lean-to woodshed on the east end, SHED[0] long,
#              its roof from SHED[1] against the gable end down to SHED[2] at
#              its east eave, its open side at v SHED[3] and its back wall at
#              SHED[4]; None: no shed
#   WEAR       how much weather shows: loose and patched boards, gone and worn
#              shingles, grime at the west corner (1.0 the small houses')
#   CHIMNEY_KIND  "fieldstone" (laid in clay, tapering) or "brick"
#   PAINT      None: the clapboard weathered grey; a ramp: the walls painted
#              that colour (its colours join the palette)
#   FACING     the gable end that shows: "west" (the small houses), or "east",
#              the house turned the other way, the east end toward the viewer.
#              Facing east the plan is mirrored: u runs from the east end (0)
#              to the west end (UW), and A and BV point to the right, so every
#              painter's "west end" (gable_end, side(0), the step's corner) is
#              the east end, CHIMNEY and WINDOWS are measured from the east
#              end, and the shadow falls from it
#   FRONT_T, END_T  how the south wall and the gable end that shows take the
#              light, from the upper left (facing west the gable is lit;
#              facing east it is in shade and the south wall takes more)
BASE = dict(A=(-1.0, 0.22), BV=(-0.46, -0.48), N=(106.0, 96.0), UW=48.0, ROOF_N=22, FW=128, FH=128, ANCHOR_PX=(144, 181), SHED=None,
            WEAR=1.0, CHIMNEY_KIND="fieldstone", PAINT=None, FACING="west", FRONT_T=0.6, END_T=0.72)

HOUSES = {
    "house_west_small": dict(
        TITLE="House West (Small)", SEED=1259,
        DOOR_WALL="west", DOOR=(17.0, 27.0, 31.0),        # the middle of the west end
        WINDOWS=((7.0, 16.0, 14.5, 26.0, True), (25.0, 32.0, 15.5, 25.0, False)),   # one at each end of the room
        CHIMNEY=(37.0, 45.5),                              # the east end, away from the door
        WOOD_U=(35.0, 46.6), BLOCK_U=27.0, PATH=(16.0, 13.0),   # the path out to the south-west
        MIGRATION="LLM-1273-house-west-wider_up.sql",
        ASSET_ID="247ac978-d75a-44c9-8287-4aa6c0840d8d", CONST="HOUSE_WEST_SMALL"),
    "house_south_small": dict(
        TITLE="House South (Small)", SEED=1275,
        # The home_red_small room's door is a little east of the middle of its
        # near wall (square 3 of 0-5), its hearth at the west end of the back
        # wall: the door and the chimney go where the room has them.
        DOOR_WALL="south", DOOR=(23.5, 33.0, 31.0),
        WINDOWS=((7.0, 15.0, 14.5, 26.0, True), (37.0, 44.0, 15.5, 25.0, False)),   # either side of the door
        CHIMNEY=(1.5, 10.0),                               # the west end, over the room's hearth
        WOOD_U=(38.5, 45.5), BLOCK_U=3.0, PATH=(9.0, 21.0),     # the woodpile clear of the east corner, the block in the west yard, the path out south
        MIGRATION="LLM-1275-house-south-small_up.sql",
        ASSET_ID="f77dcbcb-e869-4ede-80c6-62abb5726fdf", CONST="HOUSE_SOUTH_SMALL"),
    "house_west_medium": dict(
        # House West (Small)'s plan, a third longer, with the woodshed on the
        # east end. The door in the west gable end as the small one's; the
        # hearth inside is at the east end (home_red_medium), so the chimney
        # is there too.
        TITLE="House West (Medium)", SEED=1278,
        # Turned 14 degrees further than the small houses, so the two don't
        # read as one house drawn twice: the west end and its door face the
        # viewer more, the south wall runs off more steeply (Jeff, 2026-12-11).
        A=(-0.8592, 0.3294), BV=(-0.6874, -0.4117),
        N=(96.0, 93.0), UW=64.0, ROOF_N=29, FW=128, FH=128, ANCHOR_PX=(107, 189),
        SHED=(20.0, 18.5, 14.0, -3.5, 34.0),
        DOOR_WALL="west", DOOR=(17.0, 27.0, 31.0),
        WINDOWS=((6.5, 15.5, 14.5, 26.0, True), (26.0, 34.0, 15.5, 25.0, False), (43.5, 50.0, 16.0, 24.5, False)),
        CHIMNEY=(53.0, 61.5),
        WOOD_U=None, BLOCK_U=52.0, PATH=(16.0, 13.0),
        MIGRATION="LLM-1278-house-west-medium_up.sql",
        ASSET_ID="79a9bd4f-71fe-4ab8-8898-542de79f870c", CONST="HOUSE_WEST_MEDIUM"),
    "house_north_small": dict(
        # The Ward Residence's house: the small plan, its door in the north
        # wall out of sight (the old house's back door, so the door tile does
        # not move), a brick stack at the west end over the home_blue_tiny
        # room's brick hearth, kept up better than its neighbours, turned
        # less than the small houses so it stands at an angle of its own
        # (Jeff, 2026-12-11).
        TITLE="House North (Small)", SEED=1292,
        # Turned the other way from the other houses, the east end toward
        # the viewer (Jeff, 2026-12-11), so u runs from the east end: the
        # chimney at u 38-46.5 is at the west end, the woodpile against the
        # south wall by the east corner.
        FACING="east", FRONT_T=0.68, END_T=0.46,
        A=(1.0645, 0.1335), BV=(0.2785, -0.5101), N=(14.0, 94.0), FW=96, FH=112, ANCHOR_PX=(91, 172),
        WEAR=0.55, CHIMNEY_KIND="brick",
        # Spanish brown: a red iron-oxide paint, faded and chalked by weather.
        PAINT=["2e1e18", "422b21", "573a2b", "6d4837", "825743", "956851", "a97963"],
        DOOR_WALL="north", DOOR=(17.0, 25.0, 31.0),
        WINDOWS=((15.0, 22.0, 15.5, 25.0, False), (32.0, 40.0, 14.5, 26.0, True)),
        CHIMNEY=(38.0, 46.5),
        WOOD_U=(2.0, 10.5), BLOCK_U=26.0, PATH=(14.0, 16.0),
        MIGRATION="LLM-1292-house-north-small_up.sql",
        ASSET_ID="177028b2-e591-4725-9d6d-e321c9f8d589", CONST="HOUSE_NORTH_SMALL"),
}


def use(name):
    """Paint `name` from here on: its HOUSES values become this module's."""
    globals().update(BASE)
    globals().update(HOUSES[name])
    globals()["NAME"] = name


use("house_west_small")


def gp(u, v, h=0.0):
    """Ground point at u along the south wall from the west corner (0) to the
    east one (UW), v from the south wall (0) back to the north (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


def on_wall(s, inward, h=0.0):
    """A point s along the door's wall (v on the west end, u on the south
    wall), `inward` into the house from its face (negative: out in the yard),
    lifted h."""
    if DOOR_WALL == "west":
        return gp(inward, s, h)
    if DOOR_WALL == "north":
        return gp(s, VD - inward, h)
    return gp(s, inward, h)


def door_wall():
    """The door's wall as a face: f(s, h)."""
    return lambda s, h: on_wall(s, 0.0, h)


def door_tone():
    """How the door's wall takes the light."""
    return END_T if DOOR_WALL == "west" else FRONT_T


sc, lerp, width, quad, board, blob = I.sc, I.lerp, I.width, I.quad, I.board, I.blob


# ---------------------------------------------------------------- colours

FIELD = ["201d1a", "302c27", "433e36", "575146", "6c6556", "837a68"]   # the chimney's fieldstone
CLAY = ["262320", "322e29", "3e3933"]                                  # its clay pointing, near the stone's own dark
EARTH = ["3c342a", "4e4436", "625644", "786a54", "8c7d63"]                       # the path worn to the door
PALETTE = I.PALETTE + FIELD + CLAY + EARTH
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- the house

def shadow(sd):
    """The house's shadow down and right off the south wall's east end (the
    shed's, when it has one)."""
    east = 0.0 if FACING == "east" else UW + (SHED[0] if SHED else 0.0)
    a, b = gp(east, 0), gp(east, VD)
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([a, (a[0] + 9 * grow, a[1] + 4 * grow), (b[0] + 9 * grow, b[1] + 3 * grow), b]), fill=v)


def path(d, rnd):
    """The path worn bare from the door out across the yard (south-west from
    House West's, south from House South's): barest in the middle where feet
    go, wandering, widening a little as it leaves the step, its edges breaking
    up into patches before the grass."""
    m = (DOOR[0] + DOOR[1]) / 2
    bend, run = PATH

    def centre(t):
        return m - bend * t * t + 1.2 * math.sin(t * 4.0), -4.6 - run * t
    # The track itself, joined from the step outward, its two edges wavering
    # and drawing in as it goes.
    left, right = [], []
    for k in range(21):
        t = k / 20
        s, out = centre(t)
        half = (3.0 - 0.9 * t) * rnd.uniform(0.85, 1.1)
        left.append(on_wall(s - half, out, 0.1))
        right.append(on_wall(s + half, out, 0.1))
    d.polygon(sc(left + right[::-1]), fill=B.ramp(EARTH, 0.58))
    for k in range(40):
        t = k / 39
        out = -5.0 - run * t
        s = m - bend * t * t + 1.2 * math.sin(t * 4.0)
        half = 3.6 + 0.8 * t
        for _ in range(3):
            ds = rnd.uniform(-half, half)
            edge = abs(ds) / half
            if rnd.random() < edge * 0.8 + t * 0.3:
                continue
            x, y = on_wall(s + ds, out + rnd.uniform(-0.6, 0.6), 0.1)
            r = rnd.uniform(1.0, 2.2) * (1.0 - 0.4 * edge)
            d.ellipse(((x - r) * P.S, (y - r * 0.55) * P.S, (x + r) * P.S, (y + r * 0.55) * P.S),
                      fill=B.ramp(EARTH, 0.72 + 0.28 * (1 - edge) + rnd.uniform(-0.12, 0.06)))


def age_boards(d, f, s0, s1, h0, h1, tone, rnd, n=6):
    n = round(n * WEAR)
    """Years on a clapboard face, over the courses: a board end sprung loose
    and curling off the wall (its lit edge and the dark gap under it), a short
    board put in later, browner, set a little off true, a split running from
    a nail."""
    for _ in range(n):
        s, h = rnd.uniform(s0 + 2.0, s1 - 4.0), rnd.uniform(h0 + 2.0, h1 - 3.0)
        kind = rnd.random()
        if kind < 0.45:
            ln = rnd.uniform(2.5, 5.0)
            lift = rnd.uniform(0.5, 0.9)
            d.polygon(sc([f(s, h), f(s + ln, h - lift), f(s + ln, h + 1.0 - lift), f(s, h + 1.0)]), fill=B.ramp(I.CLAP, 0.05))
            d.line(sc([f(s, h + 1.0), f(s + ln, h + 1.1 - lift)]), fill=B.ramp(I.CLAP, tone + 0.25), width=width(0.4))
        elif kind < 0.75:
            ln = rnd.uniform(4.0, 8.0)
            k = rnd.uniform(-0.35, 0.35)
            quad_ = [f(s, h + k), f(s + ln, h - k), f(s + ln, h + 2.2 - k), f(s, h + 2.2 + k)]
            d.polygon(sc(quad_), fill=B.ramp(I.NEWB, rnd.uniform(0.35, 0.7)))
            d.line(sc([quad_[0], quad_[1]]), fill=B.ramp(I.CLAP, 0.08), width=width(0.4))
        else:
            d.line(sc([f(s, h), f(s + rnd.uniform(1.5, 3.5), h + rnd.uniform(0.6, 1.4))]), fill=B.ramp(I.CLAP, 0.05), width=width(0.3))


def gable_outline():
    return [(0, 0), (VD, 0), (VD, E), (RV, E + PEAK), (0, E)]


def gable_end(d, rnd, lit=False, angle=0):
    """The west gable end, in the light: clapboard to the rafters, House
    West's door in its middle, the loft's little window over the middle,
    corner boards."""
    f = side(0)
    west = DOOR_WALL == "west"
    I.footing(d, f, 0, VD, END_T, rnd, h=SILL)
    poly = [f(v, h) for v, h in gable_outline()]
    I.clapboards(d, f, 0, VD, SILL, E + PEAK, END_T, rnd, poly, newer=0.05)
    if west:
        age_boards(d, f, 1.5, DOOR[0] - 1.5, SILL + 2.0, E - 2.0, END_T, random.Random(rnd.random()), n=2)
        I.damp_foot(d, f, 0, VD, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    else:
        age_boards(d, f, 1.5, VD - 1.5, SILL + 2.0, E - 2.0, END_T, random.Random(rnd.random()), n=3)
        I.damp_foot(d, f, 0, VD, SILL, rnd)
    v0, v1, h0, h1 = LOFT
    casement(d, f, v0, v1, h0, h1, END_T - 0.04, random.Random(rnd.random()), lit, dim=0.55)
    I.drips(d, f, v0 - 1.0, v1 + 1.0, h0 - 1.2, END_T, rnd)
    if west:
        door(d, rnd, lit, angle)
    board(d, f, (0.9, SILL), (0.9, E - 0.4), 1.7, END_T - 0.1, rnd)
    board(d, f, (VD - 0.8, SILL), (VD - 0.8, E - 0.4), 1.6, END_T - 0.06, rnd)


def front_wall(d, rnd, lit=False, angle=0):
    """The south wall: the sill wall, clapboard, the casements (and House
    South's door between them), corner boards, the fascia under the eave."""
    f = front(0)
    south = DOOR_WALL == "south"
    I.footing(d, f, 0, UW, FRONT_T, rnd, h=SILL)
    I.clapboards(d, f, 0, UW, SILL, E, FRONT_T, rnd, newer=0.03)
    if south:
        age_boards(d, f, 1.0, DOOR[0] - 1.5, SILL, E - 2.0, FRONT_T, random.Random(rnd.random()), n=3)
        age_boards(d, f, DOOR[1] + 1.5, UW - 1.0, SILL, E - 2.0, FRONT_T, random.Random(rnd.random()), n=4)
        I.damp_foot(d, f, 0, UW, SILL, rnd, skip=((DOOR[0], DOOR[1]),))
    else:
        age_boards(d, f, 1.0, UW - 1.0, SILL, E - 2.0, FRONT_T, random.Random(rnd.random()), n=7)
        I.damp_foot(d, f, 0, UW, SILL, rnd)
    for s0, s1, h0, h1, cloth in WINDOWS:
        casement(d, f, s0, s1, h0, h1, FRONT_T, random.Random(rnd.random()), lit, cloth=cloth)
        I.drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, FRONT_T, rnd)
    board(d, f, (0.8, SILL), (1.0, E - 0.3), 1.8, FRONT_T - 0.04, rnd)
    board(d, f, (UW - 0.9, SILL), (UW - 1.0, E - 0.3), 1.9, FRONT_T - 0.12, rnd)
    # Weathered at the west corner, where the rain drives.
    for _ in range(round(6 * WEAR)):
        blob(d, f, rnd.uniform(1.5, 5.0), SILL + abs(rnd.gauss(0, 4)) + 4.0, rnd.uniform(0.8, 1.8), rnd.uniform(0.6, 1.4),
             B.ramp(I.GRIME, rnd.uniform(0.3, 1.0)), rnd)
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.6, FRONT_T - 0.1, rnd, vertical=False)
    if south:
        door(d, rnd, lit, angle)


def doorway():
    """The doorway's outline on the door's wall, pack px: what an open door shows."""
    v0, v1, top = DOOR
    f = door_wall()
    return [f(v0 - 0.1, SILL), f(v1 + 0.1, SILL), f(v1 + 0.1, top + 0.1), f(v0 - 0.1, top + 0.1)]


def open_door(d, lit, angle):
    """The door standing `angle` degrees open, swung inward on its hinges at
    the doorway's far jamb (DOOR[1]: north on the west end, east on the south
    wall), so the leaf swings across the opening, seen: the room beyond (dim by day, daylight on the
    floorboards; firelit when the house is lit) and the leaf turned in. The
    leaf is painted on a layer of its own and laid in through the doorway, so
    nothing outside the doorway changes."""
    v0, v1, top = DOOR
    f = door_wall()
    if lit:
        for k in range(6):
            a, b = SILL + (top - SILL) * k / 6, SILL + (top - SILL) * (k + 1) / 6
            quad(d, f, v0, v1, a, b, B.ramp(I.LIT, 0.7 - 0.11 * k))
        quad(d, f, v0, v1, SILL, SILL + 2.8, B.ramp(I.WARM, 0.5))
    else:
        quad(d, f, v0, v1, SILL, top, B.ramp(I.TRIM, 0.08))
        d.polygon(sc([f(v0, SILL), f(v1, SILL), f(v1 - 1.0, SILL + 5.4), f(v0 + 1.4, SILL + 5.4)]), fill=B.ramp(I.WOOD, 0.82))
        d.polygon(sc([f(v0 + 1.4, SILL + 5.4), f(v1 - 1.0, SILL + 5.4), f(v1 - 1.8, SILL + 8.0), f(v0 + 2.2, SILL + 8.0)]),
                  fill=B.ramp(I.WOOD, 0.52))
    img = d._image
    leaf = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(leaf)
    turn = math.radians(angle)
    wide = v1 - v0

    def at(t, h):
        return on_wall(v1 - t * wide * math.cos(turn), t * wide * math.sin(turn), h)
    # The leaf's inside face, in the room's shade, so the doorway still reads
    # as open; its free edge and top caught by the light, so the leaf shows.
    shade = 0.56 - 0.14 * math.sin(turn)
    cuts = [0.0, 0.36, 0.7, 1.0]
    for k in range(3):
        a, b = cuts[k] + 0.02, cuts[k + 1] - 0.02
        t = shade + (0.05, -0.03, 0.04)[k]
        ld.polygon(sc([at(a, SILL + 0.3), at(b, SILL + 0.3), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(I.OAK, t))
        ld.line(sc([at(a, SILL + 0.6), at(a, top - 0.5)]), fill=B.ramp(I.OAK, t + 0.12), width=width(0.35))
    for h in (SILL + 5.0, top - 5.0):
        ld.line(sc([at(0.0, h), at(0.7, h + 0.3)]), fill=B.ramp(I.IRON, 0.25), width=width(0.9))
    ld.line(sc([at(1.0, SILL + 0.5), at(1.0, top - 0.4)]), fill=B.ramp(I.WARM, 0.9) if lit else B.ramp(I.WOOD, 1.0), width=width(0.9))
    ld.line(sc([at(0.05, top - 0.4), at(1.0, top - 0.4)]), fill=B.ramp(I.WARM, 0.7) if lit else B.ramp(I.WOOD, 0.8), width=width(0.5))
    ld.line(sc([at(0.0, SILL + 0.5), at(0.0, top - 0.4)]), fill=B.ramp(I.TRIM, 0.0), width=width(0.5))
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).polygon(sc(doorway()), fill=255)
    leaf.putalpha(ImageChops.multiply(leaf.getchannel("A"), mask))
    img.alpha_composite(leaf)


def door(d, rnd, lit=False, angle=0):
    """The door: three unpainted oak boards, darker than the weathered wall and smoother
    where hands push it by the latch; iron strap hinges, a wooden latch with
    its string; a plain board casing; one flat stone for a step, worn hollow.
    Lit, firelight shows under the door and in the latch-string hole.
    `angle` above 0: standing that far open (open_door)."""
    v0, v1, top = DOOR
    f = door_wall()
    tone = door_tone()
    board(d, f, (v0 - 1.1, SILL), (v0 - 1.0, top + 0.8), 1.9, tone - 0.05, rnd)
    board(d, f, (v1 + 1.0, SILL), (v1 + 1.1, top + 0.8), 1.9, tone - 0.08, rnd)
    board(d, f, (v0 - 2.4, top + 1.6), (v1 + 2.4, top + 1.8), 2.1, tone, rnd, vertical=False)
    d.line(sc([f(v0 - 2.6, top + 2.7), f(v1 + 2.6, top + 2.9)]), fill=B.ramp(I.TRIM, 0.85), width=width(0.5))
    quad(d, f, v0 - 0.2, v1 + 0.2, SILL, top + 0.3, B.ramp(I.OAK, 0.05))
    cuts = [0.0, 0.36, 0.7, 1.0]
    for k in range(3):
        a, b = v0 + (v1 - v0) * cuts[k] + 0.12, v0 + (v1 - v0) * cuts[k + 1] - 0.12
        t = 0.62 + (0.05, -0.04, 0.07)[k]
        quad(d, f, a, b, SILL + 0.2 + rnd.uniform(0, 0.3), top - rnd.uniform(0, 0.3), B.ramp(I.OAK, t))
        d.line(sc([f(a + 0.2, SILL + 0.6), f(a + 0.2, top - 0.5)]), fill=B.ramp(I.OAK, t + 0.22), width=width(0.35))
    # Darker and polished where it is pushed, by the latch.
    blob(d, f, v0 + 2.2, 15.0, 1.5, 2.4, B.ramp(I.TRIM, 0.55), random.Random(7), 8)
    # Strap hinges from the hinge jamb (DOOR[1]).
    for h in (SILL + 5.0, top - 5.0):
        d.line(sc([f(v1 + 0.6, h), f(v1 - (v1 - v0) * 0.7, h + 0.3)]), fill=B.ramp(I.IRON, 0.15), width=width(0.9))
    # The wooden latch bar by the other jamb (DOOR[0]), and its string out through a hole above it.
    s, h = v0 + 1.6, 15.5
    d.line(sc([f(s - 0.4, h), f(s + 3.0, h)]), fill=B.ramp(I.WOOD, 0.55), width=width(0.8))
    hx, hy = f(s + 1.0, h + 2.4)
    d.ellipse(((hx - 0.45) * P.S, (hy - 0.45) * P.S, (hx + 0.45) * P.S, (hy + 0.45) * P.S),
              fill=B.ramp(I.LIT, 0.85) if lit else B.ramp(I.TRIM, 0.0))
    d.line(sc([(hx, hy), f(s + 0.8, h + 0.3)]), fill=B.ramp(I.CREAM, 0.4), width=width(0.3))
    if lit:
        quad(d, f, v0 + 0.2, v1 - 0.2, SILL, SILL + 0.8, B.ramp(I.LIT, 0.7))
    if angle:
        open_door(d, lit, angle)
    # The step: one flat fieldstone before the door, hollowed in the middle.
    g0, g1, g2, g3 = on_wall(v0 - 1.4, -4.6, 0.6), on_wall(v1 + 1.6, -4.3, 0.6), on_wall(v1 + 1.4, 0, 0.6), on_wall(v0 - 1.2, 0, 0.6)
    d.polygon(sc([g0, g1, (g1[0], g1[1] + 1.3), (g0[0], g0[1] + 1.3)]), fill=B.ramp(I.STONE, 0.3))
    d.polygon(sc([g0, g1, g2, g3]), fill=B.ramp(I.STONE, 0.66))
    c0, c1 = on_wall(v0 + 1.4, -3.2, 0.6), on_wall(v1 - 1.2, -1.0, 0.6)
    d.ellipse(sc([(min(c0[0], c1[0]), min(c0[1], c1[1]) - 0.4), (max(c0[0], c1[0]), max(c0[1], c1[1]) + 0.4)]),
              fill=B.ramp(I.WARM, 0.6) if lit else B.ramp(I.STONE, 0.86))


def casement(d, f, s0, s1, h0, h1, tone, rnd, lit=False, cloth=False, dim=0.0, sill=True):
    """A pair of small casements in a plain board casing with a sill, the
    leading kept open (few, pale lines) so it reads at game zoom. By day the
    glass is dark with the sky in its upper panes; lit, one warm glow,
    brightest low down where the fire is, a cloth half drawn over one leaf,
    and light thrown on the sill and the boards under it."""
    k = rnd.uniform(-0.3, 0.3)
    m = (s0 + s1) / 2
    glow = rnd.uniform(0.8, 0.95) * (1 - dim)
    d.polygon(sc([f(s0 - 1.3, h0 - 0.6), f(s1 + 1.3, h0 - 0.6 + k * 0.3), f(s1 + 1.3, h1 + 1.6 + k * 0.4), f(s0 - 1.3, h1 + 1.6)]),
              fill=B.ramp(I.TRIM, tone - 0.05))
    d.line(sc([f(s0 - 1.3, h1 + 1.6), f(s1 + 1.3, h1 + 1.6 + k * 0.4)]), fill=B.ramp(I.TRIM, tone + 0.22), width=width(0.45))
    d.line(sc([f(s0 - 1.2, h0 - 0.4), f(s0 - 1.2, h1 + 1.4)]), fill=B.ramp(I.TRIM, tone + 0.15), width=width(0.4))
    for j, (a, b) in enumerate(((s0, m - 0.35), (m + 0.35, s1))):
        if lit:
            bands = 5
            for i in range(bands):
                lo, hi = h0 + (h1 - h0) * i / bands, h0 + (h1 - h0) * (i + 1) / bands
                quad(d, f, a, b, lo, hi, B.ramp(I.LIT, (0.78 - 0.1 * i) * glow))
            if cloth and j == 0:
                d.polygon(sc([f(a, h1), f(a + (b - a) * 0.75, h1), f(a + (b - a) * 0.5, h0 + (h1 - h0) * 0.45),
                              f(a + (b - a) * 0.3, h0), f(a, h0)]), fill=B.ramp(I.LIT, 0.3 * glow + 0.05))
            lead = B.ramp(I.LIT, 0.12)
        else:
            quad(d, f, a, b, h0, h1, B.ramp(I.GLASS, 0.3 + 0.1 * tone))
            quad(d, f, a, b, h1 - (h1 - h0) * 0.4, h1, B.ramp(I.GLASS, 0.62 + 0.15 * tone))
            d.line(sc([f(a + 0.5, h1 - 0.8), f(b - 0.8, h1 - (h1 - h0) * 0.35)]), fill=B.ramp(I.GLASS, 0.95), width=width(0.4))
            lead = B.ramp(I.IRON, 0.55)
        I.lattice(d, f, a, b, h0, h1, lead, step=3.2)
    board(d, f, (m, h0 - 0.2), (m, h1 + 0.2), 0.8, tone - 0.05, rnd)
    if lit and dim < 0.5:
        for drop, t in ((3.0, 0.22), (1.8, 0.4)):
            pts = [f(s0 - 0.8, h0 - 1.8), f(s1 + 0.8, h0 - 1.8)]
            for j in range(6, -1, -1):
                pts.append(f(s0 + (s1 - s0) * j / 6, h0 - 1.8 - (drop - 1.1 * abs(j - 3) / 3) * rnd.uniform(0.6, 1.0)))
            d.polygon(sc(pts), fill=B.ramp(I.WARM, t * glow))
    if sill:
        board(d, f, (s0 - 2.0, h0 - 1.0), (s1 + 2.0, h0 - 1.0 + k * 0.3), 1.3, tone + 0.08, rnd, vertical=False)
        if lit:
            d.line(sc([f(s0 - 0.4, h0 - 0.4), f(s1 + 0.4, h0 - 0.4 + k * 0.3)]), fill=B.ramp(I.WARM, 0.85 * (1 - dim)), width=width(0.5))


def stones(d, f, s0, s1, h0, h1, tone, rnd, soot_from=None):
    """Fieldstone laid up in clay: few, large, rough stones, each its own
    shape and size, laid in broken rows with their seams wandering, the clay
    between them kept dark and close to the stone; a lit edge on each; soot on
    the stones above soot_from."""
    quad(d, f, s0, s1, h0, h1, B.ramp(CLAY, tone - 0.15))
    h = h0
    row = 0
    while h < h1 - 0.4:
        ch = rnd.uniform(2.2, 3.6)
        s = s0 - rnd.uniform(0.4, 2.4) * (row % 2 + 0.4)
        while s < s1:
            w = rnd.uniform(2.6, 5.2)
            a, b = max(s0, s + rnd.uniform(0.15, 0.3)), min(s1, s + w - rnd.uniform(0.1, 0.25))
            lo = h + rnd.uniform(-0.5, 0.3)
            top = min(h1, lo + ch * rnd.uniform(0.8, 1.15))
            if b - a > 0.6 and top - max(h0, lo) > 0.6:
                lo = max(h0, lo)
                soot = 0.0 if soot_from is None else max(0.0, (lo - soot_from) / 6.0) * 0.32
                t = tone + rnd.uniform(-0.18, 0.14) - soot
                # A rough outline: corners knocked off, the faces bulging.
                pts = []
                for k in range(8):
                    ang = math.pi * 2 * k / 8 + rnd.uniform(-0.25, 0.25)
                    cs, chh = (a + b) / 2, (lo + top) / 2
                    rs, rh = (b - a) / 2, (top - lo) / 2
                    r = rnd.uniform(0.82, 1.0)
                    x_ = cs + rs * r * max(-1.0, min(1.0, 1.25 * math.cos(ang)))
                    y_ = chh + rh * r * max(-1.0, min(1.0, 1.25 * math.sin(ang)))
                    pts.append(f(max(s0, min(s1, x_)), max(h0, min(h1, y_))))
                d.polygon(sc(pts), fill=B.ramp(FIELD, t))
                d.line(sc([pts[1], pts[2], pts[3]]), fill=B.ramp(FIELD, t + 0.18), width=width(0.35))
            s += w
        h += ch
        row += 1


def roof(d, rnd):
    """The front slope, its ridge sagging a little and its eave wavering, and
    the verge over the west gable end with the back slope's end seen past it."""
    e0, e1 = gp(-OV, -OV, E - 1.2), gp(UW + OV, -OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.1 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 13)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.6 * math.sin(s_ * 9 + 0.4) + 0.3 * math.sin(s_ * 23)), ridge(s_), t)

    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.2), gp(0, 0, E - 2.6)]), fill=B.ramp(I.CLAP, 0.12))
    g, f = side(0), side(-OV)
    apex = f(RV, E + PEAK + 1.8)
    back_end = f(VD + OV, E - 1.6)
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.2))
    # The verge's shadow on the gable end under it.
    d.polygon(sc([g(0.2, E - 0.2), g(RV, E + PEAK - 0.3), g(RV, E + PEAK - 2.2), g(0.2, E - 1.8)]), fill=B.ramp(I.CLAP, 0.22))
    d.polygon(sc([g(RV, E + PEAK - 0.3), g(VD - 0.2, E - 0.2), g(VD - 0.2, E - 1.8), g(RV, E + PEAK - 2.2)]), fill=B.ramp(I.CLAP, 0.22))
    # 18 courses up the slope keep the shingles the size they were on the
    # shorter roof (13 courses at 30 deep); ROOF_N across the south wall.
    I.slope_shingles(d, at, 18, ROOF_N, rnd, gone=0.007 * WEAR, moss=2, newer=0.06)
    # Worn where the weather sits: a few shingles split and gone grey-dark,
    # a run of a course sagging.
    wrnd = random.Random(rnd.random())
    for _ in range(round(5 * WEAR)):
        s0_, t0 = wrnd.uniform(0.08, 0.9), wrnd.uniform(0.1, 0.75)
        w_ = wrnd.uniform(0.03, 0.07)
        d.polygon(sc([at(s0_, t0), at(s0_ + w_, t0 - 0.01), at(s0_ + w_, t0 + 0.06), at(s0_, t0 + 0.065)]), fill=B.ramp(I.SHINGLE, 0.22))
        d.line(sc([at(s0_ + w_ * 0.5, t0 + 0.005), at(s0_ + w_ * 0.55, t0 + 0.055)]), fill=B.ramp(I.SHINGLE, 0.05), width=width(0.3))
    I.rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(I.SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    for end in (f(-OV, E - 1.6), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.5), 1.9, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.78), 0.5, rnd)


def roof_h(v):
    """The front slope's height over v (behind the ridge, the back slope's)."""
    v = min(v, VD - v)
    return E - 1.2 + (PEAK + 1.2) * (v + OV) / (RV + OV)


def stack_plan():
    """The stack's plan: its two u and two v at the roof, their middle, the
    height of its top and how far it leans east by the top (pack px)."""
    u0, u1 = CHIMNEY
    v0, v1 = RV - 4.4, RV + 3.6
    return u0, u1, v0, v1, (u0 + u1) / 2, (v0 + v1) / 2, E + PEAK + 8.0, 0.5


def chimney(d, rnd):
    """The stack up through the roof by the ridge at CHIMNEY: fieldstone
    laid in clay, broad where it leaves the roof and narrowing as it rises, a
    little out of plumb, a flat capstone over the dark flue, soot on its top
    stones."""
    u0, u1, v0, v1, cu, cv, top, lean = stack_plan()
    base0 = roof_h(v0) - 1.2
    taper = 0.22

    def k(h):
        return max(0.0, (h - base0) / (top - base0))

    def tu(u, h):
        return cu + (u - cu) * (1 - taper * k(h))

    def tv(v, h):
        return cv + (v - cv) * (1 - taper * k(h))

    def lift(p, h):
        return (p[0] + lean * k(h), p[1])

    def west(s, h):          # the lit face, toward the west end
        return lift(gp(tu(u0, h), tv(s, h), h), h)

    def south(s, h):         # the face toward the front
        return lift(gp(tu(s, h), tv(v0, h), h), h)
    stones(d, west, v0, v1, base0, top, 0.66, random.Random(rnd.random()), soot_from=top - 6)
    stones(d, south, u0, u1, base0, top, 0.46, random.Random(rnd.random()), soot_from=top - 6)
    # The capstone: one flat slab overhanging the stack's top a little.
    a0, a1 = tu(u0, top) - 0.9, tu(u1, top) + 0.9
    b0, b1 = tv(v0, top) - 0.9, tv(v1, top) + 0.9

    def cap(u, v, h):
        return lift(gp(u, v, h), top)
    d.polygon(sc([cap(a0, b0, top - 0.2), cap(a1, b0, top - 0.3), cap(a1, b0, top + 1.1), cap(a0, b0, top + 1.3)]), fill=B.ramp(FIELD, 0.45))
    d.polygon(sc([cap(a0, b0, top - 0.2), cap(a0, b1, top - 0.1), cap(a0, b1, top + 1.4), cap(a0, b0, top + 1.3)]), fill=B.ramp(FIELD, 0.62))
    d.polygon(sc([cap(a0, b0, top + 1.3), cap(a1, b0, top + 1.1), cap(a1, b1, top + 1.2), cap(a0, b1, top + 1.4)]), fill=B.ramp(FIELD, 0.76))
    # The flue's mouth under the cap's front edge, dark with soot.
    d.polygon(sc([south(u0 + 1.4, top - 1.8), south(u1 - 1.4, top - 1.8), south(u1 - 1.4, top - 0.1), south(u0 + 1.4, top - 0.1)]),
              fill=B.rgb(I.IRON[0]))
    # The clay where it comes through the shingles.
    I.rough_line(d, [gp(u0 - 0.5, v0 - 0.5, base0 + 0.6), gp(u1 + 0.5, v0 - 0.5, base0 + 0.6)], B.ramp(CLAY, 0.5), 1.0, rnd)


def brick_chimney(d, rnd):
    """The stack at CHIMNEY laid in brick, not fieldstone: straight-sided, a
    little out of plumb, bricks of their own lengths in courses with a few
    burnt dark, a corbelled course stepped out at the top round the dark flue,
    soot on its top courses. The same plan as the stone stack (stack_plan),
    so the smoke leaves from its flue."""
    u0, u1, v0, v1, cu, cv, top, lean = stack_plan()
    base0 = roof_h(v0) - 1.2

    def lift(p, h):
        return (p[0] + lean * max(0.0, (h - base0) / (top - base0)), p[1])

    def west(s, h):          # the lit face, toward the west end
        return lift(gp(u0, s, h), h)

    def south(s, h):         # the face toward the front
        return lift(gp(s, v0, h), h)

    def courses(f, s0, s1, h0, h1, tone, r):
        # Bricks large enough to read at play zoom, each its own length and
        # shade, in a mortar only a little darker than the brick.
        quad(d, f, s0, s1, h0, h1, B.ramp(I.BRICK, tone - 0.14))
        h = h0
        row = 0
        while h < h1 - 0.3:
            bh = r.uniform(1.25, 1.7)
            s_ = s0 - r.uniform(0.4, 2.0) * (row % 2 + 0.5)
            while s_ < s1:
                ln = r.uniform(2.6, 4.2)
                a, b = max(s0, s_ + 0.14), min(s1, s_ + ln)
                if b - a > 0.3:
                    soot = max(0.0, (h - (h1 - 6.0)) / 6.0) * 0.3
                    t = tone + r.uniform(-0.16, 0.14) - soot - (0.2 if r.random() < 0.07 else 0.0)
                    d.polygon(sc([f(a, h + 0.14), f(b, h + 0.14), f(b, min(h1, h + bh)), f(a, min(h1, h + bh))]), fill=B.ramp(I.BRICK, t))
                s_ += ln + 0.16
            h += bh + 0.16
            row += 1
    # Facing east, the face toward u0 looks east, into the shade.
    side_t, front_t = (0.4, 0.62) if FACING == "east" else (0.66, 0.42)
    courses(west, v0, v1, base0, top - 0.3, side_t, random.Random(rnd.random()))
    courses(south, u0, u1, base0, top - 0.3, front_t, random.Random(rnd.random()))
    # The corbelled course: one course stepped out all round, its top the
    # stack's rim, the flue dark in the middle.
    c = 0.7

    def at(u, v, h):
        return lift(gp(u, v, h), top)
    d.polygon(sc([at(u0 - c, v0 - c, top - 0.3), at(u1 + c, v0 - c, top - 0.3), at(u1 + c, v0 - c, top + 1.3), at(u0 - c, v0 - c, top + 1.3)]),
              fill=B.ramp(I.BRICK, front_t - 0.02))
    d.polygon(sc([at(u0 - c, v0 - c, top - 0.3), at(u0 - c, v1 + c, top - 0.3), at(u0 - c, v1 + c, top + 1.3), at(u0 - c, v0 - c, top + 1.3)]),
              fill=B.ramp(I.BRICK, side_t - 0.04))
    rim = [at(u0 - c, v0 - c, top + 1.3), at(u1 + c, v0 - c, top + 1.3), at(u1 + c, v1 + c, top + 1.3), at(u0 - c, v1 + c, top + 1.3)]
    d.polygon(sc(rim), fill=B.ramp(I.BRICK, 0.5))
    mid = (sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4)
    d.polygon(sc([lerp(mid, p, 0.62) for p in rim]), fill=B.rgb(I.IRON[0]))
    for _ in range(8):
        s_, h = rnd.uniform(u0 + 0.5, u1 - 0.5), top - 1.0 - abs(rnd.gauss(0, 1.4))
        x, y = south(s_, h)
        d.ellipse(((x - 0.8) * P.S, (y - 0.4) * P.S, (x + 0.8) * P.S, (y + 0.5) * P.S), fill=B.ramp(I.IRON, rnd.uniform(0.2, 0.8)))
    # Mortar flashing where it comes through the shingles.
    I.rough_line(d, [gp(u0 - 0.5, v0 - 0.5, base0 + 0.6), gp(u1 + 0.5, v0 - 0.5, base0 + 0.6)], B.ramp(CLAY, 0.5), 1.0, rnd)


def woodpile(d, sd, rnd, wood_u=None, back=0.0, top=12.0):
    """Split firewood stacked against the south wall at its east end, under
    the eave (or along `wood_u` with its back at v `back`, `top` high: in the
    woodshed), the end grain out toward the yard: each round or wedge its own
    shape and shade, some standing proud of the face, the top not quite
    level. sd None: it casts no shadow (under a roof)."""
    u0, u1 = wood_u or WOOD_U
    dv = WOOD_DEPTH
    f = front(back - dv)
    if sd is not None:
        sd.polygon(sc([gp(u0, -dv), gp(u1, -dv), gp(u1 + 3.0, -dv + 1.5), gp(u0 + 3.0, -dv + 1.5)]), fill=230)
    tops = []
    for k in range(9):
        u = u0 + (u1 - u0) * k / 8
        tops.append((u, top + rnd.uniform(-1.8, 1.2) - 2.0 * abs(k - 4) / 4))
    # The top of the pile, back to the wall, and the face behind the rounds.
    d.polygon(sc([gp(u0, back, tops[0][1])] + [gp(u, back - dv, h) for u, h in tops] + [gp(u1, back, tops[-1][1])]), fill=B.ramp(I.OAK, 0.32))
    # The west end of the pile, toward the light.
    quad(d, side(u0), back - dv, back, 0, tops[0][1], B.ramp(I.OAK, 0.4))
    d.polygon(sc([f(u0, 0)] + [f(u, h) for u, h in tops] + [f(u1, 0)]), fill=B.ramp(I.WOOD, 0.16))
    h = 0.4
    while h < top:
        rh = rnd.uniform(1.7, 2.8)
        u = u0 + rnd.uniform(0, 1.0)
        while u < u1 - 1.0:
            w = rnd.uniform(1.4, 3.2)
            g = front(back - dv - (rnd.uniform(0.6, 1.6) if rnd.random() < 0.4 else rnd.uniform(-0.2, 0.2)))
            lim = min((t for uu, t in tops if abs(uu - (u + w / 2)) < 2.0), default=top - 1.0)
            if h + rh * 0.8 < lim:
                c = (u + w / 2, h + rh / 2)
                kind = rnd.random()
                pts = []
                for k in range(7):
                    a = 2 * math.pi * k / 7 + rnd.uniform(-0.2, 0.2)
                    pts.append((c[0] + w / 2 * math.cos(a) * rnd.uniform(0.85, 1.05), c[1] + rh / 2 * math.sin(a) * rnd.uniform(0.85, 1.05)))
                if kind < 0.6:       # a split wedge: one side flat
                    pts = [p for p in pts if p[1] <= c[1] + 0.2] + [(c[0] + w / 2, c[1] + 0.3), (c[0] - w / 2, c[1] + 0.3)]
                d.polygon(sc([g(*p) for p in pts]), fill=B.ramp(I.OAK, 0.34))
                inner = [lerp(c, p, 0.7) for p in pts]
                d.polygon(sc([g(*p) for p in inner]), fill=B.ramp(I.WOOD, 0.74 + rnd.uniform(-0.2, 0.2)))
                if kind > 0.82:       # a round, not split: its rings
                    ring = [lerp(c, p, 0.4) for p in pts]
                    d.polygon(sc([g(*p) for p in ring]), outline=B.ramp(I.WOOD, 0.35))
            u += w + rnd.uniform(0.1, 0.4)
        h += rh


def shed(d, sd, rnd, lit=False):
    """The lean-to woodshed on the east end (SHED), put up later and by a
    rougher hand than the house: out of line with the south wall and shorter
    than the gable end, its roof butted against the gable well under the
    eave and laid in long rough boards, sagging, a board gone; the east end
    boarded with slabs, the south side open between leaning posts so the
    winter's firewood shows stacked inside in the shade, a bucksaw hung on
    the back wall over it."""
    lw, hh, hl, v0, v1 = SHED
    u0, u1 = UW, UW + lw

    def h_at(u):
        return hh + (hl - hh) * (u - u0) / lw
    f = front(v0)
    # The inside, through the open side: the back wall's boards in deep
    # shade, darker up under the roof, and the earth floor.
    inside = [f(u0, 0), f(u1, 0), f(u1, h_at(u1)), f(u0, h_at(u0))]
    d.polygon(sc(inside), fill=B.ramp(I.OAK, 0.16))
    for k in range(5):
        a, b = 0.6 + 2.4 * k, 0.6 + 2.4 * (k + 1)
        d.polygon(sc([gp(u0, v1 - 1, a), gp(u1, v1 - 1, a), gp(u1, v1 - 1, b), gp(u0, v1 - 1, b)]), fill=B.ramp(I.OAK, 0.26 - 0.04 * k))
    # The east end's inside face, turned to the light, seen past the corner
    # post: slabs set upright, the bark left on their edges, gaps between.
    g = side(u1 - 0.6)
    quad(d, g, v0, v1 - 1, 0, hl - 0.6, B.ramp(I.OAK, 0.3))
    v = v0 + rnd.uniform(0.5, 1.5)
    while v < v1 - 2.0:
        w = rnd.uniform(2.0, 3.6)
        quad(d, g, v + 0.2, v + w - 0.2, 0, hl - 0.6 - rnd.uniform(0, 0.8), B.ramp(I.OAK, rnd.uniform(0.36, 0.5)))
        d.line(sc([g(v + w - 0.1, 0.2), g(v + w - 0.1, hl - 1.0)]), fill=B.ramp(I.OAK, 0.05), width=width(0.35))
        v += w
    d.polygon(sc([gp(u0, v0, 0.1), gp(u1, v0, 0.1), gp(u1, v0 + 3.4, 0.1), gp(u0, v0 + 3.4, 0.1)]), fill=B.ramp(EARTH, 0.22))
    # Out past the south wall (v0 below 0), the shed's west side shows by
    # the house's corner, in the light: slabs nailed up anyhow, their tops
    # cut to the roof's line.
    if v0 < 0:
        g = side(u0)
        quad(d, g, v0, 0.0, 0, hh - 0.4, B.ramp(I.OAK, 0.34))
        v = v0
        while v < -0.3:
            w = min(-v, rnd.uniform(1.2, 2.0))
            quad(d, g, v + 0.15, v + w - 0.15, 0.2, hh - 0.6 - rnd.uniform(0, 1.2), B.ramp(I.OAK, rnd.uniform(0.5, 0.64)))
            v += w
    # The bucksaw on the back wall over the pile.
    sx, sy = gp(u0 + lw * 0.55, v1 - 1.2, hh - 8.0)
    d.line(sc([(sx - 3.2, sy), (sx + 3.2, sy - 0.4)]), fill=B.ramp(I.IRON, 0.55), width=width(0.5))
    d.line(sc([(sx - 3.0, sy + 0.2), (sx - 2.2, sy - 3.4), (sx + 2.4, sy - 3.8), (sx + 3.0, sy - 0.2)]), fill=B.ramp(I.WOOD, 0.45), width=width(0.6))
    # The firewood, set back in the shed and in its shade: painted on a layer
    # of its own and darkened, so the pile reads as under cover.
    pile = Image.new("RGBA", d._image.size, (0, 0, 0, 0))
    woodpile(ImageDraw.Draw(pile), None, rnd, wood_u=(u0 + 1.2, u1 - 2.2), back=v0 + 1.6 + WOOD_DEPTH + 3.0, top=hl - 3.0)
    r_, g_, b_, a_ = pile.split()
    dim = lambda c: int(c * 0.78)   # noqa: E731
    d._image.alpha_composite(Image.merge("RGBA", (r_.point(dim), g_.point(dim), b_.point(dim), a_)))
    # The posts, rough poles out of plumb, leaning each its own way, and the
    # pole laid across them under the roof's front edge, sagging.
    board(d, f, (u1 - 1.6, 0), (u1 - 2.5, h_at(u1 - 2.5) - 0.4), 1.8, FRONT_T - 0.1, rnd, pal=I.OAK)
    board(d, f, (u0 + 1.2, 0), (u0 + 1.9, h_at(u0 + 1.9) - 0.4), 1.5, FRONT_T - 0.16, rnd, pal=I.OAK)
    plate = [f(u0 + 0.6 + (lw - 0.4) * k / 8, h_at(u0 + 0.6 + (lw - 0.4) * k / 8) - 1.6 - 0.9 * math.sin(math.pi * k / 8)) for k in range(9)]
    I.rough_line(d, plate, B.ramp(I.OAK, 0.32), 1.3, rnd, 3, 0.1)
    # The roof: long rough boards down the slope, gone grey and green, not
    # the house's shingles; the middle sagging, the ends ragged at the eave,
    # one board split and gone at its foot, battens over a few seams.
    e0, e1 = gp(u1 + 1.6, v0 - 1.6, hl - 0.8), gp(u1 + 1.6, v1 + 0.6, hl - 0.8)
    t0, t1 = gp(u0, v0 - 1.6, hh), gp(u0, v1 + 0.6, hh)

    def at(s_, t):
        lo = lerp(e0, e1, s_)
        x, y = lerp(lo, lerp(t0, t1, s_), t)
        return x, y + 1.1 * math.sin(math.pi * s_) * math.sin(math.pi * min(1.0, t * 1.3))
    rr = random.Random(rnd.random())
    d.polygon(sc([at(k / 12, 0) for k in range(13)] + [at(k / 12, 1) for k in range(12, -1, -1)]), fill=B.ramp(I.OAK, 0.06))
    cuts = I.uneven(9, rr, 0.6, 1.5)
    gone = rr.randrange(2, 7)
    for k in range(9):
        a, b = cuts[k] + 0.008, cuts[k + 1] - 0.008
        foot = rr.uniform(-0.06, 0.03)
        if k == gone:
            foot = rr.uniform(0.3, 0.45)
        tone = rr.uniform(0.3, 0.56)
        d.polygon(sc([at(a, foot), at(b, foot + rr.uniform(-0.03, 0.03)), at(b, 1.0), at(a, 1.0)]), fill=B.ramp(I.CLAP, tone))
        d.line(sc([at(a + 0.01, foot + 0.02), at(a + 0.01, 0.98)]), fill=B.ramp(I.CLAP, tone + 0.14), width=width(0.3))
        for _ in range(2):
            s_ = rr.uniform(a + 0.01, b - 0.01)
            t_ = rr.uniform(max(foot, 0.1), 0.9)
            d.line(sc([at(s_, t_), at(s_, t_ + rr.uniform(0.08, 0.2))]), fill=B.ramp(I.CLAP, tone - 0.14), width=width(0.25))
        if k % 3 == 1:
            d.line(sc([at(b, max(foot, 0.0) + 0.02), at(b, 0.99)]), fill=B.ramp(I.CLAP, 0.62), width=width(0.7))
    # Lichen and moss where the boards stay damp, low down.
    for _ in range(4):
        s_, t_ = rr.uniform(0.1, 0.9), rr.uniform(0.05, 0.4)
        for _ in range(5):
            x, y = at(min(0.98, max(0.02, s_ + rr.gauss(0, 0.03))), max(0.02, t_ + rr.gauss(0, 0.05)))
            r = rr.uniform(0.5, 1.1)
            d.ellipse(((x - r) * P.S, (y - r * 0.6) * P.S, (x + r) * P.S, (y + r * 0.6) * P.S), fill=B.ramp(I.MOSS, rr.uniform(0.1, 0.55)))
    # The boards' ends at the eave, in shade under them.
    I.rough_line(d, [at(k / 10, 0.0) for k in range(11)], B.ramp(I.OAK, 0.2), 0.7, rnd, 2, 0.15)


def chopping_block(d, sd, rnd):
    """The chopping block in the yard (BLOCK_U), a round of a trunk sawn out
    of true, the axe bitten into its top with the helve standing up and out,
    chips about it."""
    x, y = gp(BLOCK_U, -WOOD_DEPTH - 8.5)
    sd.ellipse(((x - 1.0) * P.S, (y - 0.6) * P.S, (x + 4.5) * P.S, (y + 1.6) * P.S), fill=230)
    r, hgt, lean = 2.5, 4.2, 0.6
    d.polygon(sc([(x - r, y + 0.3), (x + r, y - 0.3), (x + r + lean, y - hgt - 0.6), (x - r + lean, y - hgt + 0.5)]), fill=B.ramp(I.OAK, 0.4))
    d.polygon(sc([(x - r, y + 0.3), (x - r + 1.0, y + 0.2), (x - r + 1.0 + lean, y - hgt + 0.3), (x - r + lean, y - hgt + 0.5)]), fill=B.ramp(I.OAK, 0.62))
    tx, ty = x + lean, y - hgt
    d.polygon(sc([(tx - r, ty + 0.5), (tx - r * 0.4, ty - 0.6), (tx + r * 0.6, ty - 1.1), (tx + r, ty - 0.6), (tx + r * 0.5, ty + 0.4), (tx - r * 0.5, ty + 0.9)]),
              fill=B.ramp(I.WOOD, 0.7))
    hx0, hy0, hx1, hy1 = tx + 0.4, ty - 0.6, tx + 3.6, ty - 8.4
    d.line(sc([(hx0, hy0), (hx1, hy1)]), fill=B.ramp(I.OAK, 0.1), width=width(1.3))
    d.line(sc([(hx0, hy0), (hx1, hy1)]), fill=B.ramp(I.WOOD, 0.92), width=width(0.75))
    head = [(tx - 1.6, ty - 0.2), (tx + 1.0, ty - 1.4), (tx + 1.5, ty - 0.2), (tx + 0.8, ty + 0.6), (tx - 1.3, ty + 0.8)]
    d.polygon(sc(head), fill=B.ramp(I.IRON, 0.05))
    d.polygon(sc([lerp((tx, ty - 0.2), p, 0.7) for p in head]), fill=B.ramp(I.IRON, 0.85))
    d.line(sc([head[0], head[4]]), fill=B.ramp(I.SHOE, 1.0), width=width(0.4))
    for _ in range(5):
        cx_, cy_ = x + rnd.uniform(-4.5, 4.5), y + rnd.uniform(0.6, 2.2)
        d.polygon(sc([(cx_ - 0.7, cy_), (cx_ + 0.6, cy_ - 0.3), (cx_ + 0.4, cy_ + 0.4)]), fill=B.ramp(I.WOOD, rnd.uniform(0.5, 0.85)))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


def paint_house(lit=False, angle=0, seed=None):
    seed = SEED if seed is None else seed
    lay, d, shade, sd = canvas()
    shadow(sd)
    path(d, random.Random(seed + 7))
    if SHED:
        shed(d, sd, random.Random(seed + 8), lit)
    # Painted walls: the clapboard painters draw from I.CLAP, so it is the
    # paint's ramp while the walls are painted.
    weathered = I.CLAP
    if PAINT:
        I.CLAP = PAINT
    try:
        front_wall(d, random.Random(seed + 3), lit, angle)
        gable_end(d, random.Random(seed + 1), lit, angle)
    finally:
        I.CLAP = weathered
    if WOOD_U:
        woodpile(d, sd, random.Random(seed + 2))
    roof(d, random.Random(seed + 4))
    (brick_chimney if CHIMNEY_KIND == "brick" else chimney)(d, random.Random(seed + 5))
    chopping_block(d, sd, random.Random(seed + 6))
    return lay, shade


def finish(lay, shade):
    """The Inn's finish (plants.shrink, the dithered shadow) with this palette."""
    out = P.shrink(lay, PALETTE + (PAINT or []), 0.45)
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


def paint_day(angle=0, seed=None):
    lay, shade = paint_house(angle=angle, seed=seed)
    return finish(lay, shade)


def paint_lit(angle=0, seed=None):
    """The day frame with what the lit paint changes laid over it."""
    day = paint_day(angle, seed)
    lit_lay, _ = paint_house(lit=True, angle=angle, seed=seed)
    dark_lay, _ = paint_house(angle=angle, seed=seed)
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(I.snap(over, LIT_PALETTE + (PAINT or [])))
    return out


FRAMES = ("default", "lit")
DOOR_ANGLES = (70, 100, 122)


def build_sheet(seed=None):
    frames = [paint_day(seed=seed), paint_lit(seed=seed)]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


def door_box():
    """The part of a frame the open door changes, frame px: the doorway and a
    pixel round it."""
    P.use_frame(FW, FH, density=DENSITY)
    xs = [x for x, _ in doorway()]
    ys = [y for _, y in doorway()]
    return (math.floor(min(xs)) * DENSITY - DENSITY, math.floor(min(ys)) * DENSITY - DENSITY,
            math.ceil(max(xs)) * DENSITY + DENSITY, math.ceil(max(ys)) * DENSITY + DENSITY)


def door_frames(seed=None):
    """For the day look then the lit one: the frame shut, and at each of
    DOOR_ANGLES the whole frame and the door box cut from it."""
    box = door_box()
    out = []
    for paint in (paint_day, paint_lit):
        shut = paint(seed=seed)
        out.append((shut, [(full, full.crop(box)) for full in (paint(a, seed) for a in DOOR_ANGLES)]))
    return out


def build_door_sheet(frames=None, seed=None):
    """DOOR_ANGLES across, the day look and the lit one down."""
    frames = frames or door_frames(seed)
    fw, fh = frames[0][1][0][1].size
    sheet = Image.new("RGBA", (fw * len(DOOR_ANGLES), fh * 2), (0, 0, 0, 0))
    for j, (_shut, steps) in enumerate(frames):
        for i, (_full, cut) in enumerate(steps):
            sheet.paste(cut, (i * fw, j * fh))
    return sheet


# The catalog's anchor, frame px, is each house's ANCHOR_PX (BASE, HOUSES):
# the middle of its ground plan, gp(UW / 2, VD / 2) at density 2, to the
# whole pixel. Each house's MIGRATION sets it.
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")
SMOKE_ART = os.path.join(B.ROOT, "client", "scripts", "chimney_smoke.gd")


def flue_offset():
    """The middle of the stack's capstone from the anchor, world px: where
    chimney_smoke.gd's HOME_FLUES puffs leave (LLM-1277)."""
    _u0, _u1, _v0, _v1, cu, cv, top, lean = stack_plan()
    x, y = gp(cu, cv, top + 1.3)
    return (round((x + lean) * DENSITY - ANCHOR_PX[0]), round(y * DENSITY - ANCHOR_PX[1]))


def door_at():
    """Where the door box lies from the anchor, world px, and its size: the
    client's <CONST>_DOOR_AT and <CONST>_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def check(out_dir):
    """The sheets are exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor; an open door changes nothing outside its box;
    the client draws the door where the art has it."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, NAME + ".png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("%s: the saved sheet differs from a fresh paint (rerun house.py)" % NAME)
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("%s: sheet %dx%d is not %d %dx%d frames" % (NAME, sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("%s %s: art on the frame edge" % (NAME, name))
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("%s: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (NAME, ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    text = open(os.path.join(B.ROOT, "migrations", MIGRATION), encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(house_art, '%s', 'res://assets/structures/%s.png', %d, 0, %d, %d, 1, 0)" % (name, NAME, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    if DOOR_WALL == "north":
        # The door is out of sight: no door sheet, nothing for the client to
        # draw, and none written.
        if os.path.exists(os.path.join(out_dir, NAME + "-door.png")):
            print("%s-door.png: a hidden door has no door sheet" % NAME)
            ok = False
        if ASSET_ID in open(DOOR_ART, encoding="utf-8").read():
            print("building_doors.gd: %s's door is out of sight; the client must not draw one" % TITLE)
            ok = False
        return check_flue() and ok
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, NAME + "-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("%s-door: the saved sheet differs from a fresh paint (rerun house.py)" % NAME)
        ok = False
    box = door_box()
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), box)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), box)
            if other.tobytes() != base.tobytes():
                print("%s-door %s %d: the open door changes the frame outside its box" % (NAME, look, angle))
                ok = False
            if full.crop(box).tobytes() == shut.crop(box).tobytes():
                print("%s-door %s %d: the door does not open" % (NAME, look, angle))
                ok = False
    (dx, dy), (bw, bh) = door_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ('%s := "%s"' % (CONST, ASSET_ID), "%s_DOOR_AT := Vector2(%d, %d)" % (CONST, dx, dy),
                  "%s_DOOR_FRAME := Vector2(%d, %d)" % (CONST, bw, bh), "%s_DOOR_STEPS := %d" % (CONST, len(DOOR_ANGLES))):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    return check_flue() and ok


def check_flue():
    """chimney_smoke.gd's HOME_FLUES has this house's flue where the art has it."""
    fx, fy = flue_offset()
    smoke = open(SMOKE_ART, encoding="utf-8").read()
    if '"%s": Vector2(%d, %d),' % (ASSET_ID, fx, fy) not in smoke:
        print("chimney_smoke.gd: HOME_FLUES has not %s's flue at (%d, %d)" % (TITLE, fx, fy))
        return False
    return True


def main():
    parser = argparse.ArgumentParser(description="Paint salem's hall houses: House West (Small), House South (Small), House West (Medium) and House North (Small).")
    parser.add_argument("--house", choices=sorted(HOUSES), help="paint or check only this house (default: every house)")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--seed", type=int, help="paint a variant of --house (only with --out: the catalog's sheets are each house's SEED's)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    names = [args.house] if args.house else sorted(HOUSES)
    if args.check and args.seed is not None:
        parser.error("--check checks the catalog's sheets, each house's SEED's: it takes no --seed")
    if args.check:
        ok = True
        for name in names:
            use(name)
            ok = check(args.out) and ok
        sys.exit(0 if ok else 1)
    if args.seed is not None:
        if not args.house:
            parser.error("--seed paints a variant of one house: give --house too")
        if os.path.abspath(args.out) == os.path.abspath(OUT_DIR):
            parser.error("--seed paints a variant: give --out too, so the catalog's sheets stay each house's SEED's")
    os.makedirs(args.out, exist_ok=True)
    for name in names:
        use(name)
        build_sheet(args.seed).save(os.path.join(args.out, NAME + ".png"))
        ax, ay = gp(UW / 2, VD / 2)
        if DOOR_WALL == "north":
            print("painted %s; the ground plan's middle is (%.1f, %.1f) frame px; the door is out of sight; the flue is %s"
                  % (NAME, ax * DENSITY, ay * DENSITY, flue_offset()))
            continue
        build_door_sheet(seed=args.seed).save(os.path.join(args.out, NAME + "-door.png"))
        at, size = door_at()
        print("painted %s; the ground plan's middle is (%.1f, %.1f) frame px; the door box is at %s size %s; the flue is %s"
              % (NAME, ax * DENSITY, ay * DENSITY, at, size, flue_offset()))


if __name__ == "__main__":
    main()
