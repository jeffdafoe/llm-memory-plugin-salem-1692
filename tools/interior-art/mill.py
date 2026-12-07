"""Paints the inside of Joseph Scott's Mill, the grist mill on the river
(LLM-1258). Every pixel is drawn here, no pack art.

    python tools/interior-art/mill.py
    python tools/interior-art/mill.py --out DIR   # elsewhere (prototypes)
    python tools/interior-art/mill.py --check     # a fresh paint, sizes, rects

Writes to client/assets/interiors/:
  mill_common.png, mill_pieces.png, mill_daylight.png
                                          the stone floor (the Mill's own
                                          structure id in interior_rooms.gd)
  mill_gear.png                           the gear train under the stage, GEAR_STEPS
                                          frames: the room's anim, turned with
                                          the wheel outside (building_doors.gd)
all at density 2. See common.py for the view, the sheets and the kit.

A grist mill of the later 1600s, two pairs of stones. The wheel outside the
west wall turns its shaft in under the floor, where the pit wheel comes up
through its slot and drives the wallower at the foot of the upright shaft;
the great spur wheel on the shaft, flat under the stage, drives a stone nut
under each pair of stones, cog against stave, all turning together with the
wheel outside. On the stage (the hurst) across the back each pair sits in
its round tun under its hopper and horse, the shoe and the damsel feeding
the grain into the eye; the stone crane stands between them. A meal spout
runs down from each tun: the west one into the meal ark, the east one into
a sack hung open on its hooks. The loft's joists overhead, the sack rope
down through its trap at the east end, steps up to the stage under it; the
walls boards on a hewn frame, every ledge white with meal; on the floor a
spare runner stone laid on blocks for dressing, the mill bill on it.

The pieces stand exactly where interior_rooms.gd's entry says (rects, sort
lines), and --check holds the two together; the engine's floor plan
(engine/sim/roomlayout/layouts.json) puts its squares, stations and chores
against the same rects.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image

import common as C
from common import ramp
import wear
import inn as INN       # its check, its sheet builder: the same shapes, this room's ROOMS

C.set_density(2)

MILL_KEY = "b6f5fdfb-ca48-492d-978e-55239b8e53a1"

# ---------------------------------------------------------------- palettes
# The boards inside, never weathered, and dusted.
BOARD = ["2a1e14", "3a2a1c", "4c3826", "5e4830", "70583a", "846a46", "987c54"]
# Meal: the flour on every ledge, in the ark, on the floor.
MEAL = ["8e8470", "aea48c", "cac0a6", "e0d8c0", "f0eada"]
# Grain in the hopper and the sacks' tow.
GRAIN = ["5e4420", "7e5e2c", "9c7a3a", "b8964e", "ceae66"]
SACK = ["3e2e1e", "5a4430", "766046", "927c5c", "ac9672", "c6b08a"]
# The millstone's grit.
BUHR = ["3a3632", "524c46", "6c655c", "877f74", "a29a8c", "bcb4a4"]

ROOM_PALETTE = C.ROOM_PALETTE + BOARD + MEAL + GRAIN + SACK + BUHR
PIECE_PALETTE = C.PIECE_PALETTE + BOARD + MEAL + GRAIN + SACK + BUHR

# The gear train's strip: one cycle is one cycle of the wheel outside (one
# arm of eight, 45 degrees), in GEAR_STEPS frames. Each gear turns by its
# true ratio and comes back to the same look at the cycle's end: the pit
# wheel, on the wheel's own shaft, 45 degrees (two of its sixteen cogs); the
# wallower, driven by it (16 cogs to 6 staves), and the spur wheel on the
# same upright shaft, 120 degrees (twelve of the spur's 36 cogs); each stone
# nut (36 cogs to 6 staves) two whole turns.
GEAR_STEPS = 48
PIT_TURN = math.pi / 4
SHAFT_TURN = 2 * math.pi / 3
NUT_TURN = 4 * math.pi


# ---------------------------------------------------------------- the room sheet

def board_wall(room, x0, x1, top, bottom, rnd):
    """Wide boards stood on end, each its own brown, the grain up them, a
    knot now and then, meal caught along the seams' foot."""
    x = x0
    while x < x1:
        w = rnd.uniform(5.0, 8.5)
        b = min(x1, x + w)
        t = 0.5 + rnd.uniform(-0.1, 0.08)
        room.rect(x, top, b, bottom, ramp(BOARD, t))
        for _ in range(int((b - x) * (bottom - top) / 40)):
            gx = rnd.uniform(x + 0.6, b - 0.6)
            gy = rnd.uniform(top, bottom - 5)
            room.rect(gx, gy, gx + 0.25, gy + rnd.uniform(4, 14), ramp(BOARD, t + rnd.choice((-0.12, 0.08))))
        if rnd.random() < 0.4:
            kx, ky = rnd.uniform(x + 2, max(x + 2.1, b - 2)), rnd.uniform(top + 4, bottom - 6)
            room.ellipse(kx - 0.7, ky - 1.0, kx + 0.7, ky + 1.0, ramp(BOARD, t - 0.25))
        room.rect(b - 0.4, top, b, bottom, ramp(BOARD, 0.06))
        room.rect(x, top, min(b, x + 0.5), bottom, ramp(BOARD, t + 0.16))
        x = b


def dusty(room, x0, x1, y, rnd, depth=0.8):
    """Meal lying along the top of a ledge or timber, thicker in places."""
    x = x0
    while x < x1:
        w = rnd.uniform(1.5, 5.0)
        room.rect(x, y, min(x1, x + w), y + rnd.uniform(0.3, depth), ramp(MEAL, rnd.uniform(0.35, 0.8)))
        x += w + rnd.uniform(0, 2.0)


def cobweb(room, x, y, flip, rnd):
    """A cobweb in a corner, grey with meal: a few threads fanned out and
    a sag of them across."""
    s = -1 if flip else 1
    for k in range(5):
        a = math.pi / 2 * k / 4
        room.line([(x, y), (x + s * 7 * math.cos(a), y + 7 * math.sin(a))], ramp(MEAL, 0.25), 0.2)
    for r in (3.0, 5.4):
        pts = [(x + s * r * math.cos(math.pi / 2 * k / 6), y + r * math.sin(math.pi / 2 * k / 6) + 0.4) for k in range(7)]
        room.line(pts, ramp(MEAL, 0.3), 0.2)


def tools_on_wall(room, x0, y, rnd):
    """A peg rail by the window and what hangs on it: the miller's toll dish,
    a sieve, the mill bills in their thrift, a wooden shovel."""
    room.rect(x0, y, x0 + 26, y + 1.6, ramp(C.TIMBER, 0.55))
    room.rect(x0, y, x0 + 26, y + 0.5, ramp(MEAL, 0.5))
    for px in (x0 + 3, x0 + 10, x0 + 17, x0 + 23):
        room.rect(px - 0.5, y + 0.4, px + 0.5, y + 1.9, ramp(C.OAK, 0.75))
    # The toll dish: a small wooden measure hung by its rim.
    tx = x0 + 3
    room.ellipse(tx - 2.6, y + 2.0, tx + 2.6, y + 7.0, ramp(C.OAK, 0.55))
    room.ellipse(tx - 1.8, y + 2.8, tx + 1.8, y + 6.0, ramp(C.OAK, 0.3))
    # A sieve: a wooden hoop, the mesh dark in it.
    sx = x0 + 10
    room.ellipse(sx - 4.0, y + 2.0, sx + 4.0, y + 10.0, ramp(C.OAK, 0.6))
    room.ellipse(sx - 3.2, y + 2.8, sx + 3.2, y + 9.2, ramp(C.IRON, 0.2))
    for k in range(5):
        room.line([(sx - 3 + k * 1.5, y + 3.0), (sx - 3 + k * 1.5, y + 9.0)], ramp(C.IRON, 0.45), 0.15)
    # Two mill bills: iron picks, double-ended, and the wooden thrift.
    bx = x0 + 17
    room.rect(bx - 0.5, y + 1.8, bx + 0.5, y + 11, ramp(C.OAK, 0.6))
    room.rect(bx - 3.0, y + 10.4, bx + 3.0, y + 11.6, ramp(C.IRON, 0.65))
    room.rect(bx - 3.0, y + 10.4, bx + 3.0, y + 10.8, ramp(C.IRON, 0.9))
    # A wooden shovel for the meal, blade down.
    vx = x0 + 23
    room.rect(vx - 0.5, y + 1.8, vx + 0.5, y + 12, ramp(C.OAK, 0.55))
    room.poly([(vx - 2.4, y + 12), (vx + 2.4, y + 12), (vx + 2.0, y + 18), (vx - 2.0, y + 18)], ramp(C.OAK, 0.6))
    room.rect(vx - 2.0, y + 16.4, vx + 2.0, y + 18, ramp(MEAL, 0.6))


def meal_dust(room, x0, y0, x1, y1, n, rnd):
    """Meal lying on the boards: a pale drift, thicker toward the middle,
    flecks and scuffs through it."""
    cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
    # The drift: low soft patches, faint at the edges.
    for _ in range(n // 16):
        x = cx + rnd.gauss(0, (x1 - x0) / 5)
        y = cy + rnd.gauss(0, (y1 - y0) / 5)
        if not (x0 <= x <= x1 and y0 <= y <= y1):
            continue
        rw, rh = rnd.uniform(2.0, 4.5), rnd.uniform(0.8, 1.6)
        room.ellipse(x - rw, y - rh, x + rw, y + rh, ramp(C.FLOOR, rnd.uniform(0.74, 0.9)))
    # Fine meal through it, thickest in the middle.
    for _ in range(n):
        x = cx + rnd.gauss(0, (x1 - x0) / 4.5)
        y = cy + rnd.gauss(0, (y1 - y0) / 4.5)
        if not (x0 <= x <= x1 and y0 <= y <= y1):
            continue
        room.rect(x, y, x + rnd.uniform(0.3, 0.9), y + 0.3, ramp(MEAL, rnd.uniform(0.0, 0.3)))


class Shift:
    """A room seen `dx`, `dy` room px over: the pieces kit paints each piece
    on a padded canvas, at its rect's place plus the pad, and the painters
    below draw at the room's own positions (the gear train, the stones and
    the spouts line up across pieces)."""

    def __init__(self, room, dx, dy):
        self.room, self.dx, self.dy = room, dx, dy

    def rect(self, x0, y0, x1, y1, col):
        self.room.rect(x0 + self.dx, y0 + self.dy, x1 + self.dx, y1 + self.dy, col)

    def poly(self, pts, col):
        self.room.poly([(x + self.dx, y + self.dy) for x, y in pts], col)

    def line(self, pts, col, w=1.0):
        self.room.line([(x + self.dx, y + self.dy) for x, y in pts], col, w)

    def ellipse(self, x0, y0, x1, y1, col):
        self.room.ellipse(x0 + self.dx, y0 + self.dy, x1 + self.dx, y1 + self.dy, col)


def placed(room, x, y, rect):
    """The room shifted so a painter drawing at `rect`'s own place lands at
    (x, y), where the kit asked for it."""
    return Shift(room, x - rect[0], y - rect[1])


def joists(room, w, rnd):
    """The loft floor overhead: its joists' ends across the top of the
    room, the boards over them, meal sifted down along them; the trap the
    sack rope comes down through, at the right."""
    room.rect(0, 0, w, 5, ramp(BOARD, 0.18))
    x = 2.0
    while x < w:
        timber_w = rnd.uniform(3.2, 4.2)
        C.timber(room, x, 0, x + timber_w, 6.5 + rnd.uniform(-0.3, 0.3), 0.36, rnd)
        dusty(room, x, x + timber_w, 0.0, rnd, 0.4)
        x += rnd.uniform(11, 14)
    room.rect(140, 0, 156, 4.0, ramp(C.SOOT, 0.25))
    room.rect(140, 4.0, 156, 5.0, ramp(BOARD, 0.5))


# The ways Joseph goes (wear.paths): door to the ark, to the sack filling,
# to the stair.
PATHS = [[(104, 140), (84, 112), (62, 102)], [(104, 140), (110, 104)], [(104, 140), (124, 120), (142, 112)]]


def wear_marks(room, boards):
    """The mill's damage as it wears (LLM-1265), on the boards before the
    girt and what hangs on the wall. Worn: a seam sprung open by the window,
    the daylight through it. Badly worn, besides: a second seam open left of
    the post, a quarrel of the casement stuffed with rag, a short broken-out
    floorboard between the ark and the spout."""
    if C.WEAR >= 1:
        wear.board_gap(room, 96, 4, 34, BOARD, 1321)
    if C.WEAR >= 2:
        wear.board_gap(room, 60, 4, 34, BOARD, 1322, 0.45)
        wear.broken_board(room, boards, 84, 90, 116, 1324, snug=True)


def mill_room(seed=1258):
    """The stone floor, 160 x 144: the loft's joists overhead, the back wall
    (to y 56) with a high window, the peg rail; the floor below, deep in meal
    round the stage, the ark and the spout; the door in the near wall."""
    w, h, wall = 160, 144, 56
    rnd = random.Random(seed)
    room = C.Room(w, h)
    boards = C.floorboards(room, 0, wall, w, h, rnd, board=7.0)
    wear.paths(room, PATHS, seed + 1265, scale=0.55)
    C.way_wear(room, C.NEAR_DOORS[MILL_KEY], h - 4, -1, seed + 1)
    C.wear(room, 72, 92, 10, 8, 60)            # where he stands at the ark
    C.wear(room, 30, 120, 8, 6, 40)            # at the stone he dresses
    meal_dust(room, 0, 80, 80, 116, 300, rnd)  # round the ark and the stage
    meal_dust(room, 90, 80, 130, 110, 120, rnd)
    board_wall(room, 0, w, 0, wall - 2, rnd)
    wear_marks(room, boards)
    C.timber(room, 0, 36, w, 39, 0.4, rnd)
    dusty(room, 0, w, 36, rnd)
    for px in (0, 78, w - 4):
        C.timber(room, px, 0, px + 4, wall - 2, 0.4, rnd)
    for x in range(4, w - 4, 7):
        room.rect(x, 37.2, x + 0.6, 37.8, ramp(C.IRON, 0.25))
    C.casement(room, 104, 12, 120, 28)
    if C.WEAR >= 2:
        wear.stuffed_pane(room, 107.5, 15.5, 1323)
    dusty(room, 102, 122, 29.6, rnd, 0.6)
    tools_on_wall(room, 126, 10, rnd)
    joists(room, w, rnd)
    cobweb(room, 4, 7, False, rnd)
    cobweb(room, w - 4, 7, True, rnd)
    C.light_pool(room, 102, wall + 1, 122, wall + 18, 50)
    C.wall_foot(room, 0, w, wall)
    for x0, y0, x1, y1 in ((4, 74, 140, 86), (24, 94, 68, 104), (96, 96, 128, 106), (136, 104, 160, 114), (40, 118, 76, 128)):
        room.shadow(x0, y0, x1, y1, 225)
    C.near_wall(room, MILL_KEY, w, h, rnd, 0.42)
    return C.shrink(room, ROOM_PALETTE)


# ---------------------------------------------------------------- the gear train
# The stage (the hurst) across the back carries two pairs of stones; under
# it, the great spur wheel on the upright shaft drives a stone nut under each
# pair; at the shaft's foot the wallower is driven by the pit wheel, which
# the water wheel's shaft turns, coming in under the floor from the west. One
# step of the strip turns every gear by 1/GEAR_STEPS of its turn in a cycle, so the cogs
# and staves stay in mesh and the strip loops.

STAGE = (6.0, 135.4, 24.0, 48.0, 79.4)      # x0, x1, the top's back edge, its front edge, the floor at its foot
SPUR = (71.0, 58.0, 30.0, 36)               # centre x, y, radius, cogs
NUT_R, NUT_STAVES = 5.4, 6
WALLOWER = (71.0, 73.0, 5.4, 6)             # centre x, y, radius, staves
PIT = (61.6, 84.0, 18.0, 16)                # rim x, centre y (under the floor), radius, cogs
STONES = (SPUR[0] - SPUR[2] - NUT_R - 0.6, SPUR[0] + SPUR[2] + NUT_R + 0.6)


def lantern(room, cx, top, bot, r, staves, turn, tone):
    """A lantern pinion seen from the front: two oak discs on its spindle,
    the staves between them, those on the far side dark, sliding round as it
    turns by `turn` radians."""
    room.ellipse(cx - r - 0.7, bot - 1.4, cx + r + 0.7, bot + 1.4, ramp(C.OAK, tone - 0.12))
    # In order of where they stand, not which stave they are: after a whole
    # stave's turn the same places are drawn in the same order.
    angles = sorted((2 * math.pi * k / staves + turn) % (2 * math.pi) for k in range(staves))
    for a in angles:
        sx = cx + r * math.cos(a)
        near = math.sin(a) > 0
        t = tone + (0.25 * math.sin(a) if near else -0.2)
        room.rect(sx - 0.55, top, sx + 0.55, bot, ramp(C.OAK, t))
        if near:
            room.rect(sx - 0.55, top, sx - 0.15, bot, ramp(C.OAK, min(1.0, t + 0.2)))
    room.ellipse(cx - r - 0.7, top - 1.4, cx + r + 0.7, top + 1.4, ramp(C.OAK, tone + 0.12))
    room.line([(cx - r - 0.5, top - 0.2), (cx - r * 0.3, top - 1.3)], ramp(C.OAK, min(1.0, tone + 0.35)), 0.35)


def spur_wheel(room, step, half):
    """The great spur wheel, flat on the upright shaft, seen from above at a
    slant: its rim and four arms, its cogs standing up round the rim's edge.
    half: "far" draws the far half (behind the shaft), "near" the rest."""
    cx, cy, r, n = SPUR
    ry = r * 0.28
    turn = SHAFT_TURN * step / GEAR_STEPS
    if half == "far":
        room.ellipse(cx - r, cy - ry, cx + r, cy + ry, ramp(C.OAK, 0.46))
        room.ellipse(cx - r + 3.6, cy - ry + 1.2, cx + r - 3.6, cy + ry - 1.2, ramp(C.SOOT, 0.45))
        for k in range(6):
            a = math.pi / 6 + math.pi / 3 * k + turn
            room.line([(cx, cy), (cx + (r - 3) * math.cos(a), cy + (ry - 1) * math.sin(a))], ramp(C.OAK, 0.4), 1.4)
    for a in sorted((2 * math.pi * k / n + turn) % (2 * math.pi) for k in range(n)):
        far = math.sin(a) < 0
        if (half == "far") != far:
            continue
        x, y = cx + r * math.cos(a), cy + ry * math.sin(a)
        t = 0.3 if far else 0.62 + 0.2 * math.cos(a + 2.4)
        room.rect(x - 0.9, y - 2.8, x + 0.9, y + 0.2, ramp(C.OAK, t))
        room.rect(x - 0.9, y - 2.8, x + 0.9, y - 2.2, ramp(C.OAK, min(1.0, t + 0.25)))
    if half == "near":
        # The rim's near edge, lit, over the cogs' feet.
        pts = [(cx + r * math.cos(a), cy + ry * math.sin(a)) for a in [math.pi * j / 24 for j in range(0, 25)]]
        room.line(pts, ramp(C.OAK, 0.62), 1.6)
        room.line([(p[0], p[1] + 1.2) for p in pts], ramp(C.OAK, 0.3), 0.6)
        room.line([(p[0], p[1] - 0.6) for p in pts], ramp(C.OAK, 0.85), 0.4)


def pit_wheel(room, step):
    """The pit wheel, upright on the water wheel's shaft, coming up through
    its slot in the floor: turned a little toward us, so its face shows as a
    narrow oval, its eight arms turning on the shaft and its cogs standing out
    of its east face round the rim, those level with the wallower in among
    its staves."""
    rx, cy, r, n = PIT
    floor = STAGE[4] - 1.0
    turn = PIT_TURN * step / GEAR_STEPS
    ex = 4.6                                   # the oval's half width
    def at(a, rr, dx=0.0):
        return (rx + dx + ex * rr / r * math.sin(a), cy - rr * math.cos(a))
    rim = [at(2 * math.pi * k / 48, r) for k in range(49)]
    rim = [p for p in rim if p[1] <= floor]
    inner = [at(2 * math.pi * k / 48, r - 3.2) for k in range(49)]
    inner = [p for p in inner if p[1] <= floor]
    room.poly(rim, ramp(C.OAK, 0.5))
    if len(inner) > 2:
        room.poly(inner, ramp(C.SOOT, 0.35))
    for k in range(8):
        a = math.pi / 8 + math.pi / 4 * k + turn
        p0, p1 = at(a, 1.5), at(a, r - 3.0)
        if p0[1] <= floor and p1[1] <= floor:
            room.line([p0, p1], ramp(C.OAK, 0.45), 1.0)
    room.line([p for p in rim if p[0] <= rx], ramp(C.OAK, 0.8), 0.5)
    for a in sorted((2 * math.pi * k / n + turn) % (2 * math.pi) for k in range(n)):
        x, y = at(a, r - 1.0, 1.8)
        if y > floor - 0.8:
            continue
        near = math.cos(a) > -0.2
        t = 0.7 if near else 0.34
        room.rect(x, y - 0.7, x + 2.4, y + 0.7, ramp(C.OAK, t))
        room.rect(x, y - 0.7, x + 2.4, y - 0.2, ramp(C.OAK, min(1.0, t + 0.22)))


def stage(room, x, y, w, h, rnd, step=0):
    """The hurst: a heavy timber stage across the back on six posts, its top
    floored, carrying two pairs of stones each in its round tun with its
    hopper on its horse, the shoe and the damsel; the stone crane between
    them. Under it, open between its posts, the gear train in the dark: the
    great spur wheel and the two stone nuts it drives, the upright shaft
    down to the wallower and the pit wheel driving it. A meal spout out of
    each tun's front down over the stage's edge. step: how far round the
    gears are (GEAR_STEPS to a cycle of the wheel outside)."""
    room = placed(room, x, y, HURST)
    x0, x1, tb, tf, floor = STAGE
    # The dark under the stage, the floor of the bay, the pit's slot.
    room.rect(x0 + 4, tf + 3, x1 - 4, floor, ramp(C.SOOT, 0.5))
    room.rect(x0 + 4, floor - 4, x1 - 4, floor, ramp(BOARD, 0.18))
    room.rect(PIT[0] - 4, floor - 2.5, PIT[0] + 6, floor, ramp(C.SOOT, 0.05))
    meal_dust(room, x0 + 6, floor - 4, x1 - 6, floor, 60, rnd)
    # The far half of the spur wheel, the upright shaft, the nuts' spindles.
    spur_wheel(room, step, "far")
    cx, cy, r, n = SPUR
    room.rect(cx - 1.4, tf + 2, cx + 1.4, WALLOWER[1] + 2, ramp(C.OAK, 0.46))
    room.rect(cx - 1.4, tf + 2, cx - 0.8, WALLOWER[1] + 2, ramp(C.OAK, 0.7))
    # The nuts mesh at the spur's east and west ends: a stave there moves
    # with the cog against it, so they turn the opposite way to the spur.
    nut_turn = -NUT_TURN * step / GEAR_STEPS
    for sx in STONES:
        room.rect(sx - 0.8, tf + 2, sx + 0.8, cy + 4.5, ramp(C.IRON, 0.45))
        lantern(room, sx, cy - 3.6, cy + 3.6, NUT_R, NUT_STAVES, nut_turn, 0.5)
    spur_wheel(room, step, "near")
    # The wallower at the shaft's foot and the pit wheel driving it.
    wx, wy, wr, wn = WALLOWER
    lantern(room, wx, wy - 3.0, wy + 3.0, wr, wn, SHAFT_TURN * step / GEAR_STEPS, 0.52)
    pit_wheel(room, step)
    # The posts and the stage's front beam and floor.
    for px in (x0, 22.0, 117.0, x1 - 5):
        room.rect(px, tf, px + 5, floor, ramp(C.OAK, 0.4))
        room.rect(px, tf, px + 1.2, floor, ramp(C.OAK, 0.64))
        room.rect(px + 4.2, tf, px + 5, floor, ramp(C.OAK, 0.22))
        dusty(room, px, px + 5, floor - 1.0, rnd, 0.7)
    room.rect(x0, tf, x1, tf + 4.0, ramp(C.OAK, 0.42))
    room.rect(x0, tf, x1, tf + 0.7, ramp(C.OAK, 0.74))
    room.rect(x0, tf + 3.4, x1, tf + 4.0, ramp(C.OAK, 0.2))
    room.rect(x0, tb, x1, tf, ramp(BOARD, 0.55))
    yy = tb
    while yy < tf:
        room.rect(x0, yy, x1, yy + 0.3, ramp(BOARD, 0.35))
        yy += rnd.uniform(3.4, 4.6)
    dusty(room, x0, x1, tf - 1.0, rnd, 1.0)
    meal_dust(room, x0 + 2, tb + 2, x1 - 2, tf - 1, 40, rnd)
    # A ladder up to the stage at its west end.
    for lx in (x0 + 7.0, x0 + 13.0):
        room.line([(lx, floor - 1), (lx + 2.0, tf - 1)], ramp(C.OAK, 0.5), 0.9)
    for k in range(1, 7):
        t = k / 7
        yy = floor - 1 + (tf - 1 - (floor - 1)) * t
        room.line([(x0 + 7.0 + 2.0 * t, yy), (x0 + 13.0 + 2.0 * t, yy)], ramp(C.OAK, 0.6), 0.6)
    # The stones: each tun, hopper and horse, shoe and damsel.
    shake = 0.0     # the shoes stand still in the picture: the strip covers only the gears
    for k, sx in enumerate(STONES):
        tun(room, sx, tb + 14.0, 14.0, shake * (1 if k == 0 else -1), step, rnd)
    crane(room, cx, tb + 10.0, rnd)


def tun(room, cx, cy, rx, shake, step, rnd):
    """A pair of stones in their round tun on the stage: the tun's staves and
    hoops, its lid; the hopper on its horse over it heaped with grain, the
    shoe slung from it to the eye, shaken by the damsel; the meal spout out of
    the tun's front, down over the stage's edge, meal falling from it."""
    ry = rx * 0.36
    room.rect(cx - rx, cy, cx + rx, cy + 6, ramp(C.OAK, 0.5))
    room.ellipse(cx - rx, cy + 6 - ry, cx + rx, cy + 6 + ry, ramp(C.OAK, 0.5))
    for k in range(11):
        sx = cx - rx + 1.5 + k * (2 * rx - 3) / 10
        room.rect(sx, cy + 1, sx + 0.35, cy + 6 + ry * 0.8, ramp(C.OAK, 0.32))
    for hh in (cy + 2.0, cy + 5.0):
        room.rect(cx - rx, hh, cx + rx, hh + 0.7, ramp(C.IRON, 0.35))
    room.ellipse(cx - rx, cy - ry, cx + rx, cy + ry, ramp(C.OAK, 0.66))
    room.ellipse(cx - rx + 1.4, cy - ry + 0.7, cx + rx - 1.4, cy + ry - 0.7, ramp(C.OAK, 0.56))
    room.ellipse(cx - 4, cy - 1.6, cx + 4, cy + 1.6, ramp(MEAL, 0.5))
    room.ellipse(cx - 1.6, cy - 0.7, cx + 1.6, cy + 0.7, ramp(C.SOOT, 0.3))
    # The spout: out of the tun's front, angled down over the stage's edge.
    sx0, sy0 = cx + 4.0, cy + 6 + ry - 1.0
    sx1, sy1 = cx + 7.0, STAGE[3] + 5.0
    room.poly([(sx0 + 1.4, sy0), (sx0 + 2.8, sy0 + 0.6), (sx1 + 2.6, sy1 + 0.6), (sx1 + 1.2, sy1)], ramp(C.OAK, 0.26))
    room.poly([(sx0 - 1.6, sy0), (sx0 + 1.4, sy0), (sx1 + 1.2, sy1), (sx1 - 1.8, sy1)], ramp(C.OAK, 0.56))
    room.line([(sx0 - 1.6, sy0), (sx1 - 1.8, sy1)], ramp(C.OAK, 0.8), 0.4)
    room.rect(sx1 - 1.8, sy1 - 0.4, sx1 + 2.6, sy1 + 0.8, ramp(C.OAK, 0.3))
    # The horse and the hopper.
    hy = cy - 22.0
    for lx, ly in ((cx - 10, cy + 1), (cx + 10, cy + 1), (cx - 7, cy - 3), (cx + 7, cy - 3)):
        room.line([(lx, ly), (cx + (lx - cx) * 0.8, hy + 6)], ramp(C.OAK, 0.5 if ly > cy else 0.36), 0.9)
    hw, hb = 10.5, 2.4
    room.poly([(cx - hw, hy + 3), (cx + hw, hy + 3), (cx + hb, hy + 15), (cx - hb, hy + 15)], ramp(C.OAK, 0.46))
    room.poly([(cx - hw, hy + 3), (cx + hw, hy + 3), (cx + hw - 1.6, hy), (cx - hw + 1.6, hy)], ramp(C.OAK, 0.3))
    room.poly([(cx - hw + 1.0, hy + 2.6), (cx + hw - 1.0, hy + 2.6), (cx + 3, hy - 0.8), (cx - 4, hy - 0.6)], ramp(GRAIN, 0.6))
    for _ in range(26):
        gx, gy = cx + rnd.uniform(-7, 7), hy + rnd.uniform(0.0, 2.4)
        room.rect(gx, gy, gx + 0.4, gy + 0.3, ramp(GRAIN, rnd.choice((0.35, 0.85))))
    room.line([(cx - hw, hy + 3), (cx + hw, hy + 3)], ramp(C.OAK, 0.72), 0.4)
    for k in (-1, 1):
        room.line([(cx + k * hw * 0.5, hy + 3.4), (cx + k * hb * 0.5, hy + 14.6)], ramp(C.OAK, 0.36), 0.3)
    # The shoe and the damsel.
    s0 = (cx - 1.5 + shake, hy + 15.2)
    s1 = (cx + 3.2 + shake, cy - 0.6)
    room.poly([(s0[0] - 1.6, s0[1]), (s0[0] + 1.6, s0[1]), (s1[0] + 1.4, s1[1]), (s1[0] - 1.4, s1[1])], ramp(C.OAK, 0.58))
    room.line([(s0[0] - 1.6, s0[1]), (s1[0] - 1.4, s1[1])], ramp(GRAIN, 0.7), 0.4)
    for k in range(3):
        gx = s1[0] - 0.6 + k * 0.6
        room.rect(gx, s1[1] + 0.2 + k % 3 * 0.4, gx + 0.35, s1[1] + 0.6 + k % 3 * 0.4, ramp(GRAIN, 0.8))
    dx = cx - 0.4
    room.rect(dx - 0.4, cy - 7.0, dx + 0.4, cy, ramp(C.IRON, 0.5))
    room.line([(dx, cy - 5.6), (s0[0] + 1.0 + (s1[0] - s0[0]) * 0.5, cy - 5.4 + shake * 0.3)], ramp(C.IRON, 0.65), 0.35)


def crane(room, cx, cy, rnd):
    """The stone crane between the tuns, for lifting a runner off to dress
    it: an oak post, the jib out from its head with a brace, the iron screw
    and the bail hung from it."""
    room.rect(cx - 1.4, cy - 30, cx + 1.4, cy + 4, ramp(C.OAK, 0.44))
    room.rect(cx - 1.4, cy - 30, cx - 0.7, cy + 4, ramp(C.OAK, 0.7))
    room.line([(cx, cy - 28), (cx + 12, cy - 27)], ramp(C.OAK, 0.5), 1.4)
    room.line([(cx, cy - 18), (cx + 8, cy - 27)], ramp(C.OAK, 0.4), 0.9)
    room.rect(cx + 10.6, cy - 27, cx + 11.4, cy - 16, ramp(C.IRON, 0.55))
    room.line([(cx + 8, cy - 16), (cx + 8, cy - 12), (cx + 14, cy - 12), (cx + 14, cy - 16)], ramp(C.IRON, 0.4), 0.6)


def ark(room, x, y, w, h, rnd):
    """The meal ark under the west spout: a long wooden bin, its lid propped
    up against the stage behind, heaped with meal; the stream from the spout
    falling into it, a scoop in it, meal spilled down its front."""
    room = placed(room, x, y, ARK)
    x, y = ARK[0], ARK[1]
    top, front1 = y + 6, y + 10
    room.rect(x + 1, y, x + w - 1, top + 0.5, ramp(C.OAK, 0.36))
    room.rect(x + 1, y, x + w - 1, y + 0.6, ramp(C.OAK, 0.6))
    room.rect(x, top, x + w, front1, ramp(C.OAK, 0.6))
    room.rect(x + 1.2, top + 0.8, x + w - 1.2, front1 - 0.6, ramp(MEAL, 0.55))
    room.ellipse(x + w * 0.25, top - 0.8, x + w * 0.75, front1 - 0.2, ramp(MEAL, 0.85))
    room.rect(x, front1, x + w, y + h - 1, ramp(C.OAK, 0.46))
    room.rect(x, front1, x + w, front1 + 0.6, ramp(C.OAK, 0.72))
    for k in range(1, 4):
        room.rect(x, front1 + k * 2.4, x + w, front1 + k * 2.4 + 0.25, ramp(C.OAK, 0.32))
    room.rect(x, front1, x + 1.0, y + h - 1, ramp(C.OAK, 0.7))
    room.rect(x + w - 1.0, front1, x + w, y + h - 1, ramp(C.OAK, 0.25))
    sx = STONES[0] + 7.0
    room.rect(sx - 0.6, y, sx + 0.6, top + 1, ramp(MEAL, 0.55))
    room.ellipse(x + 4, top + 1, x + 9, front1 - 1, ramp(C.OAK, 0.6))
    room.rect(x + 8.5, top + 2.0, x + 12, top + 2.8, ramp(C.OAK, 0.5))
    for _ in range(4):
        mx = rnd.uniform(x + 2, x + w - 2)
        room.rect(mx, front1, mx + rnd.uniform(1.0, 3.0), front1 + rnd.uniform(0.6, 1.6), ramp(MEAL, rnd.uniform(0.1, 0.4)))


def sack(room, cx, foot, wd, ht, tone, rnd, tied=True):
    """A sack stood on the floor: a full belly, the shoulders falling in to a
    tied neck and its ears; lit down the left, a crease or two."""
    pts_r, pts_l = [], []
    for t, k in ((0.0, 1.0), (0.15, 1.08), (0.45, 1.06), (0.68, 0.86), (0.8, 0.5), (0.86, 0.3), (0.92, 0.42), (1.0, 0.22)):
        pts_r.append((cx + wd / 2 * k, foot - ht * t))
        pts_l.append((cx - wd / 2 * k, foot - ht * t))
    room.poly(pts_r + pts_l[::-1], ramp(SACK, tone))
    room.poly(pts_l[:5] + [(cx - wd * 0.12, foot - ht * 0.8), (cx - wd * 0.12, foot)], ramp(SACK, tone + 0.15))
    room.poly(pts_r[:5] + [(cx + wd * 0.22, foot - ht * 0.8), (cx + wd * 0.22, foot)], ramp(SACK, tone - 0.15))
    if tied:
        room.line([(cx - wd * 0.16, foot - ht * 0.86), (cx + wd * 0.16, foot - ht * 0.86)], ramp(C.LINEN, 0.7), 0.4)
    for _ in range(2):
        a = rnd.uniform(0.25, 0.55)
        room.line([(cx - wd * 0.4, foot - ht * a), (cx + wd * 0.2, foot - ht * (a + rnd.uniform(0.04, 0.1)))], ramp(SACK, tone - 0.1), 0.25)
    room.rect(cx - wd * 0.4, foot - ht * 0.3, cx + wd * 0.1, foot - ht * 0.3 + 0.5, ramp(MEAL, 0.5))


def sack_filling(room, x, y, w, h, rnd):
    """Under the east spout a sack hung open on two hooks of a little frame,
    filling, the meal falling into its mouth; two full ones tied beside it."""
    room = placed(room, x, y, FILLING)
    x, y = FILLING[0], FILLING[1]
    sx = STONES[1] + 7.0
    foot = y + h - 1
    for px in (sx - 5.5, sx + 5.5):
        room.rect(px - 0.6, y + 3, px + 0.6, foot, ramp(C.OAK, 0.45))
    room.rect(sx - 6.0, y + 3, sx + 6.0, y + 4.0, ramp(C.OAK, 0.55))
    room.rect(sx - 0.6, y, sx + 0.6, y + 7, ramp(MEAL, 0.55))
    sack(room, sx, foot - 0.5, 9.0, 13.0, 0.56, rnd, tied=False)
    room.ellipse(sx - 3.2, foot - 14.0, sx + 3.2, foot - 11.6, ramp(MEAL, 0.7))
    sack(room, x + 4.5, foot - 0.5, 8.0, 15.0, 0.5, rnd)
    sack(room, x + w - 4.6, foot - 0.2, 6.6, 13.5, 0.62, rnd)


def stair_hoist(room, x, y, w, h, rnd):
    """At the east end: steps up to the stage, a hand rope beside them; the
    sack rope down from the trap in the loft floor to a sack on its hook,
    half way up; a coil of spare rope on the bottom step."""
    room = placed(room, x, y, STAIR)
    x, y = STAIR[0], STAIR[1]
    foot = y + h - 1
    steps = 9
    for k in range(steps):
        t = k / steps
        sy = foot - (foot - (STAGE[3] + 2)) * (k + 1) / steps
        sx0 = x + 2 + t * 3
        room.rect(sx0, sy, x + w - 2, sy + 2.0, ramp(C.OAK, 0.52 + 0.04 * (k % 2)))
        room.rect(sx0, sy, x + w - 2, sy + 0.5, ramp(C.OAK, 0.76))
        room.rect(sx0, sy + 2.0, x + w - 2, sy + 2.6, ramp(C.OAK, 0.22))
    room.line([(x + 1.5, foot), (x + 4.5, STAGE[3] + 2)], ramp(C.OAK, 0.4), 1.2)
    room.line([(x + w - 1.5, foot), (x + w - 1.5, STAGE[3] - 6)], ramp(C.OAK, 0.32), 1.2)
    room.line([(x + w - 2.2, foot - 14), (x + w - 2.2, STAGE[3] - 4)], ramp(C.LINEN, 0.55), 0.4)
    # The sack rope from the trap, and its sack.
    rx = x + w - 6.5
    room.line([(rx, y), (rx + 0.3, y + 24)], ramp(C.LINEN, 0.6), 0.5)
    room.line([(rx - 0.5, y + 24), (rx + 0.8, y + 25.6), (rx, y + 26.4)], ramp(C.IRON, 0.5), 0.35)
    sack(room, rx + 0.2, y + 40, 7.5, 14, 0.55, rnd, tied=True)
    # A coil of rope on the floor at the foot.
    for k in range(3):
        room.ellipse(x + 3 - k * 0.3, foot - 3.4 + k * 0.8, x + 12 + k * 0.3, foot - 0.6 + k * 0.3, ramp(C.LINEN, 0.45 + 0.1 * k))
        room.ellipse(x + 5, foot - 2.8 + k * 0.6, x + 10, foot - 1.4 + k * 0.4, ramp(C.SOOT, 0.3))


def spare_stone(room, x, y, w, h, rnd):
    """A runner stone laid flat on two blocks for dressing: the grinding
    face up, its furrows cut in harps (straight grooves in sets), the eye in
    the middle; the mill bill on it and the grit chipped off round it."""
    cx, cy = x + w / 2, y + 8
    rx, ry = w / 2 - 1.5, 6.5
    for bx in (cx - 10, cx + 8):
        room.rect(bx, cy + 3, bx + 4, y + h - 1, ramp(C.OAK, 0.42))
        room.rect(bx, cy + 3, bx + 1, y + h - 1, ramp(C.OAK, 0.62))
    room.rect(cx - rx, cy, cx + rx, cy + 3.6, ramp(BUHR, 0.38))
    room.ellipse(cx - rx, cy + 3.6 - ry, cx + rx, cy + 3.6 + ry, ramp(BUHR, 0.36))
    room.ellipse(cx - rx, cy - ry, cx + rx, cy + ry, ramp(BUHR, 0.62))
    room.ellipse(cx - rx + 1.2, cy - ry + 0.6, cx + rx - 1.2, cy + ry - 0.6, ramp(BUHR, 0.56))
    for k in range(8):
        a = 2 * math.pi * k / 8
        for j in range(3):
            off = j * 0.28
            p0 = (cx + 2.4 * math.cos(a + off), cy + 1.0 * math.sin(a + off))
            p1 = (cx + (rx - 1.6) * math.cos(a + off * 0.4), cy + (ry - 0.8) * math.sin(a + off * 0.4))
            room.line([p0, p1], ramp(BUHR, 0.3), 0.3)
    for _ in range(30):
        a, r = rnd.uniform(0, 2 * math.pi), rnd.uniform(0.2, 0.95)
        px, py = cx + r * (rx - 1) * math.cos(a), cy + r * (ry - 0.5) * math.sin(a)
        room.rect(px, py, px + 0.4, py + 0.3, ramp(BUHR, rnd.choice((0.4, 0.8))))
    room.ellipse(cx - 2.0, cy - 0.9, cx + 2.0, cy + 0.9, ramp(C.SOOT, 0.3))
    room.line([(cx + 3, cy + 2.4), (cx + 12, cy - 0.6)], ramp(C.OAK, 0.6), 1.0)
    room.rect(cx + 1.6, cy + 0.8, cx + 4.6, cy + 4.0, ramp(C.IRON, 0.6))
    room.rect(cx + 1.6, cy + 0.8, cx + 4.6, cy + 1.4, ramp(C.IRON, 0.85))
    for _ in range(16):
        gx, gy = rnd.uniform(x + 1, x + w - 1), rnd.uniform(cy + ry, y + h - 1)
        room.rect(gx, gy, gx + 0.4, gy + 0.3, ramp(BUHR, rnd.uniform(0.5, 0.9)))


# The stage's rect and where the gear train's anim lies in the room: the
# stage's whole rect, so every frame covers the piece where it lies.
HURST = (0, 0, 136, 80, 79)
ARK = (22, 80, 42, 20, 99)
FILLING = (96, 80, 30, 22, 101)
STAIR = (136, 18, 24, 94, 111)
GEAR = (4, 46, 132, 34)
GEAR_SORT = 80


def hurst_sheet(step):
    """The pieces sheet with only the stage on it, its gears at step."""
    w, h = ROOMS[MILL_KEY]["size"]
    rnd = random.Random(1259)
    x, y, pw, ph, _s = HURST
    return C.paint_pieces(w, h, [((x, y, pw, ph), lambda room, px, py, qw, qh: stage(room, px, py, qw, qh, rnd, step))],
                          PIECE_PALETTE, outline=0.45, ring=0.26)


def gear_strip():
    """The anim: the stage at each step of its cycle, cut to GEAR, side by
    side."""
    d = C.DENSITY
    x, y, w, h = GEAR
    strip = Image.new("RGBA", (w * d * GEAR_STEPS, h * d), (0, 0, 0, 0))
    for k in range(GEAR_STEPS):
        strip.paste(hurst_sheet(k).crop((x * d, y * d, (x + w) * d, (y + h) * d)), (k * w * d, 0))
    return strip


def pieces_sheet():
    rnd = random.Random(1260)
    spec = ROOMS[MILL_KEY]
    pieces = []
    for (x, y, w, h, _sort), painter in spec["pieces"]:
        if painter is stage:
            r = random.Random(1259)
            pieces.append(((x, y, w, h), (lambda room, px, py, pw, ph, r=r: stage(room, px, py, pw, ph, r, 0))))
        else:
            pieces.append(((x, y, w, h), (lambda room, px, py, pw, ph, p=painter: p(room, px, py, pw, ph, rnd))))
    return C.paint_pieces(*spec["size"], pieces, PIECE_PALETTE, outline=0.45, ring=0.26)


# Kept as names, so split_daylight's cache sees one builder each.
MILL_WORN = C.wearing(1, mill_room)
MILL_BADLY_WORN = C.wearing(2, mill_room)

SHEETS = {
    "mill_common": lambda: C.split_daylight(mill_room)[0],
    "mill_daylight": lambda: C.split_daylight(mill_room)[1],
    "mill_pieces": pieces_sheet,
    "mill_gear": gear_strip,
    # Worn and badly worn (LLM-1265): the room and its light; the stage, the
    # ark and the rest look the same worn.
    "mill_common_worn": lambda: C.split_daylight(MILL_WORN)[0],
    "mill_daylight_worn": lambda: C.split_daylight(MILL_WORN)[1],
    "mill_common_badly_worn": lambda: C.split_daylight(MILL_BADLY_WORN)[0],
    "mill_daylight_badly_worn": lambda: C.split_daylight(MILL_BADLY_WORN)[1],
}

ROOMS = {
    MILL_KEY: {
        "sheets": ("mill_common", "mill_pieces"),
        "daylight": "mill_daylight",
        "wears": ("sheet", "daylight"),
        "size": (160, 144),
        "pieces": [
            (HURST, stage),
            (ARK, ark),
            (FILLING, sack_filling),
            (STAIR, stair_hoist),
            ((40, 104, 32, 22, 124), spare_stone),
        ],
        "covers": {},
        "anims": [("res://assets/interiors/mill_gear.png", GEAR_STEPS, 0.0, GEAR[0], GEAR[1], GEAR_SORT, None)],
    },
}
SIZES = {"mill_common": (320, 288), "mill_pieces": (320, 288), "mill_daylight": (320, 288),
         "mill_common_worn": (320, 288), "mill_daylight_worn": (320, 288),
         "mill_common_badly_worn": (320, 288), "mill_daylight_badly_worn": (320, 288),
         "mill_gear": (GEAR[2] * 2 * GEAR_STEPS, GEAR[3] * 2)}
FRAMES = {"mill_gear": (GEAR[2], GEAR[3])}


def check(out_dir):
    """inn.py's check over this room: a fresh paint, the sizes, the entry in
    interior_rooms.gd, no stroke outside a rect; and the gear train's first
    frame is the stage as the pieces sheet has it."""
    saved = INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES
    INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = SHEETS, ROOMS, SIZES, FRAMES
    try:
        ok = INN.check(out_dir)
    finally:
        INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = saved
    d = C.DENSITY
    x, y, w, h = GEAR
    pieces = Image.open(os.path.join(out_dir, "mill_pieces.png")).convert("RGBA")
    strip = Image.open(os.path.join(out_dir, "mill_gear.png")).convert("RGBA")
    if strip.crop((0, 0, w * d, h * d)).tobytes() != pieces.crop((x * d, y * d, (x + w) * d, (y + h) * d)).tobytes():
        print("mill_gear: its first frame is not the stage as the pieces sheet has it")
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint the inside of salem's Mill.")
    parser.add_argument("--out", default=C.OUT_DIR, help="where the sheets go (default client/assets/interiors)")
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
