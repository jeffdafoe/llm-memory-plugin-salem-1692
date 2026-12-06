"""Paints the inside of Joseph Scott's Mill, the grist mill on the river
(LLM-1258). Every pixel is drawn here, no pack art.

    python tools/interior-art/mill.py
    python tools/interior-art/mill.py --out DIR   # elsewhere (prototypes)
    python tools/interior-art/mill.py --check     # a fresh paint, sizes, rects

Writes to client/assets/interiors/:
  mill_common.png, mill_pieces.png, mill_daylight.png
                                          the stone floor (the Mill's own
                                          structure id in interior_rooms.gd)
  mill_gear.png                           the gearing and the shoe, GEAR_STEPS
                                          frames: the room's anim, turned with
                                          the wheel outside (building_doors.gd)
all at density 2. See common.py for the view, the sheets and the kit.

A country grist mill of the 1690s, one pair of stones. The wheel outside
the west wall turns its shaft in under the floor at the left, where the pit
wheel's cogs come up through a slot to drive the lantern pinion on the
upright spindle; the spindle carries the runner stone, up on the hurst (the
timber stage) in its round wooden tun. Over the tun the hopper on its horse,
heaped with grain, and the shoe that the damsel shakes to feed the grain into
the stone's eye; out of the tun's front the meal spout runs down into the
meal ark. The walls are boards on a hewn frame, every ledge white with meal.
At the right the sack hoist's windlass, its rope up to the loft with a sack
on the hook; against the back wall sacks of meal ground and waiting; on the
floor a spare runner stone laid on blocks for dressing, the mill bill on it.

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

GEAR_STEPS = 16
TURN = 2 * math.pi / 8      # one cycle of the strip, as the wheel's: one arm to the next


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


def mill_room(seed=1258):
    """The stone floor, 128 x 112: the back wall (rows 0-2) with the window
    over the sacks, the peg rail; the floor below, deep in meal round the
    hurst and the ark; the door in the near wall at the bottom."""
    w, h, wall = 128, 112, 48
    rnd = random.Random(seed)
    room = C.Room(w, h)
    C.floorboards(room, 0, wall, w, h, rnd, board=7.0)
    C.way_wear(room, C.NEAR_DOORS[MILL_KEY], h - 4, -1, seed + 1)
    C.wear(room, 72, 76, 10, 8, 60)           # where he stands at the spout
    C.wear(room, 88, 76, 6, 6, 40)            # at the windlass
    meal_dust(room, 0, 72, 70, 104, 260, rnd)  # round the hurst and the ark
    meal_dust(room, 64, 50, 100, 66, 60, rnd)  # under the sacks
    meal_dust(room, 76, 96, 124, 110, 40, rnd)
    board_wall(room, 0, w, 0, wall - 2, rnd)
    # The frame: the plate under the loft floor, a girt, posts; meal on
    # every ledge.
    C.timber(room, 0, 0, w, 4, 0.42, rnd)
    C.timber(room, 0, 30, w, 33, 0.4, rnd)
    dusty(room, 0, w, 30, rnd)
    dusty(room, 0, w, 3.2, rnd, 0.5)
    for px in (0, 64, w - 4):
        C.timber(room, px, 0, px + 4, wall - 2, 0.4, rnd)
    for x in range(4, w - 4, 7):
        room.rect(x, 31.2, x + 0.6, 31.8, ramp(C.IRON, 0.25))
    C.casement(room, 72, 10, 88, 24)
    dusty(room, 70, 90, 25.6, rnd, 0.6)
    tools_on_wall(room, 92, 6, rnd)
    cobweb(room, 4, 4, False, rnd)
    cobweb(room, w - 4, 4, True, rnd)
    C.light_pool(room, 70, wall + 1, 90, wall + 18, 60)
    C.wall_foot(room, 0, w, wall)
    # Shadows cast down and right: the hurst, the ark, the sacks, the
    # windlass, the stone.
    for x0, y0, x1, y1 in ((6, 72, 66, 82), (30, 92, 64, 100), (68, 46, 96, 52), (100, 66, 128, 74), (84, 94, 116, 104)):
        room.shadow(x0, y0, x1, y1, 225)
    C.near_wall(room, MILL_KEY, w, h, rnd, 0.42)
    return C.shrink(room, ROOM_PALETTE)


# ---------------------------------------------------------------- the pieces

def hurst(room, x, y, w, h, rnd, step=0):
    """The hurst and its stones, seen from the front above: the timber
    stage on four posts; under it, between the posts in the dark, the pit
    wheel's rim coming up through the floor at the left with its cogs, and
    the lantern pinion they drive on the upright spindle; on the stage the
    round tun over the stones, the hopper on its horse over that, heaped
    with grain, the shoe from the hopper to the eye with the damsel beside
    it; the meal spout out of the tun's front, down past the stage's edge.
    step: how far round the gearing is (GEAR_STEPS to a cycle); the shoe
    shakes with it."""
    turn = TURN * step / GEAR_STEPS
    top, fr = y + 26, y + 32                   # the stage's top and its front beam's foot
    foot = y + h - 1
    x0, x1 = x + 2, x + w - 2
    # The hurst is boarded in under the stage but for its west bay, open
    # to the gearing: the dark in there, and the floor's slot for the pit
    # wheel.
    gap = x0 + 26
    room.rect(x0 + 3, fr, gap, foot, ramp(C.SOOT, 0.55))
    room.rect(x0 + 4, foot - 3, x0 + 14, foot, ramp(C.SOOT, 0.1))
    bx = gap
    while bx < x1 - 3:
        bw = rnd.uniform(4.0, 6.5)
        b1 = min(x1 - 3, bx + bw)
        t = 0.44 + rnd.uniform(-0.08, 0.06)
        room.rect(bx, fr, b1, foot, ramp(BOARD, t))
        room.rect(bx, fr, bx + 0.5, foot, ramp(BOARD, t + 0.18))
        room.rect(b1 - 0.4, fr, b1, foot, ramp(BOARD, 0.08))
        bx = b1
    room.rect(gap, fr, gap + 1.6, foot, ramp(C.OAK, 0.55))
    meal_dust(room, gap, foot - 6, x1 - 3, foot, 40, rnd)
    # The pit wheel's rim, edge-on, rising out of its slot: a curved oak
    # band with its cogs standing out on its east face. The cogs run up the
    # rim as it turns (the wheel's top runs east to west under the floor's
    # view... seen edge on, the cogs climb and drop away over its crown).
    rim_x = x0 + 7
    room.poly([(rim_x - 2.2, foot), (rim_x - 2.0, fr + 6), (rim_x - 0.6, fr + 2.6), (rim_x + 1.4, fr + 2.2),
               (rim_x + 2.4, fr + 5), (rim_x + 2.4, foot)], ramp(C.OAK, 0.52))
    room.line([(rim_x - 2.0, foot), (rim_x - 1.8, fr + 6), (rim_x - 0.6, fr + 2.8), (rim_x + 1.2, fr + 2.4)], ramp(C.OAK, 0.82), 0.5)
    room.line([(rim_x + 2.4, fr + 5), (rim_x + 2.4, foot)], ramp(C.OAK, 0.28), 0.4)
    pitch = 3.0
    off = (turn / TURN) * pitch * 2
    for k in range(-1, 12):
        cy = fr + 3.4 + ((k * pitch + off) % (pitch * 12))
        if cy > foot - 0.6:
            continue
        # Over the crown a cog shows shorter, turning away from us.
        short = 0.5 if cy < fr + 5 else 1.0
        room.rect(rim_x + 2.4, cy - 0.6, rim_x + 2.4 + 2.2 * short, cy + 0.6, ramp(C.OAK, 0.62))
        room.rect(rim_x + 2.4, cy - 0.6, rim_x + 2.4 + 2.2 * short, cy - 0.2, ramp(C.OAK, 0.9))
    # The lantern pinion: two oak discs on the spindle and the staves
    # between them, sliding round as it turns.
    px, pr = x0 + 19, 4.6
    p0, p1 = fr + 6, fr + 18
    room.rect(px - 0.9, fr, px + 0.9, foot - 4, ramp(C.IRON, 0.45))
    room.ellipse(px - pr - 0.6, p1 - 1.4, px + pr + 0.6, p1 + 1.4, ramp(C.OAK, 0.35))
    staves = 8
    for k in range(staves):
        a = 2 * math.pi * k / staves + turn * 2
        if math.sin(a) < 0:
            continue
        sx = px + pr * math.cos(a)
        t = 0.5 + 0.4 * math.sin(a) * (0.6 + 0.4 * -math.cos(a))
        room.rect(sx - 0.5, p0, sx + 0.5, p1, ramp(C.OAK, t))
        room.rect(sx - 0.5, p0, sx - 0.1, p1, ramp(C.OAK, min(1.0, t + 0.2)))
    room.ellipse(px - pr - 0.6, p0 - 1.4, px + pr + 0.6, p0 + 1.4, ramp(C.OAK, 0.66))
    room.line([(px - pr - 0.4, p0 - 0.2), (px - pr * 0.3, p0 - 1.3)], ramp(C.OAK, 0.88), 0.35)
    room.ellipse(px - 1.0, p0 - 0.6, px + 1.0, p0 + 0.6, ramp(C.IRON, 0.3))
    # The posts and the stage: its front beam, its top seen from above.
    for lx in (x0, x1 - 4):
        room.rect(lx, fr, lx + 4, foot, ramp(C.OAK, 0.42))
        room.rect(lx, fr, lx + 1.0, foot, ramp(C.OAK, 0.62))
        dusty(room, lx, lx + 4, foot - 1.0, rnd, 0.6)
    room.rect(x0, top, x1, fr, ramp(C.OAK, 0.4))
    room.rect(x0, top, x1, top + 0.6, ramp(C.OAK, 0.7))
    room.rect(x0, top - 6, x1, top, ramp(C.OAK, 0.6))
    dusty(room, x0, x1, top - 6, rnd, 1.6)
    dusty(room, x0 + 1, x1 - 1, top - 0.6, rnd, 0.5)
    # The tun: a round wooden case over the stones, its staves and hoops,
    # its lid.
    cx, cy, rx, ry = x0 + 26, top - 7, 15.0, 6.0
    room.rect(cx - rx, cy, cx + rx, cy + 5, ramp(C.OAK, 0.5))
    room.ellipse(cx - rx, cy + 5 - ry, cx + rx, cy + 5 + ry, ramp(C.OAK, 0.5))
    for k in range(9):
        sx = cx - rx + 2 + k * (2 * rx - 4) / 8
        room.rect(sx, cy + 1, sx + 0.35, cy + 9, ramp(C.OAK, 0.32))
    room.rect(cx - rx, cy + 4, cx + rx, cy + 4.8, ramp(C.IRON, 0.35))
    room.ellipse(cx - rx, cy - ry, cx + rx, cy + ry, ramp(C.OAK, 0.66))
    room.ellipse(cx - rx + 1.4, cy - ry + 0.8, cx + rx - 1.4, cy + ry - 0.8, ramp(C.OAK, 0.56))
    for k in range(4):
        a = math.pi * k / 4
        room.line([(cx - (rx - 1.6) * math.cos(a), cy - (ry - 1) * math.sin(a)), (cx + (rx - 1.6) * math.cos(a), cy + (ry - 1) * math.sin(a))],
                  ramp(C.OAK, 0.46), 0.25)
    room.ellipse(cx - 4, cy - 1.8, cx + 4, cy + 1.8, ramp(MEAL, 0.5))
    room.ellipse(cx - 1.6, cy - 0.8, cx + 1.6, cy + 0.8, ramp(C.SOOT, 0.3))
    # The meal spout: out of the tun's front, a square wooden chute down
    # over the stage's front edge, its mouth over the ark below; the meal
    # falling from it while the stones run.
    sx0, sy0 = cx - 2, cy + 8
    sx1, sy1 = SPOUT_X, y + h - 5
    # Its shaded east side, then its lit front face over it, angled out and
    # down across the stage's front.
    room.poly([(sx0 + 1.6, sy0), (sx0 + 3.0, sy0 + 0.6), (sx1 + 2.4, sy1 + 0.6), (sx1 + 1.0, sy1)], ramp(C.OAK, 0.26))
    room.poly([(sx0 - 1.6, sy0), (sx0 + 1.6, sy0), (sx1 + 1.0, sy1), (sx1 - 2.2, sy1)], ramp(C.OAK, 0.56))
    room.line([(sx0 - 1.6, sy0), (sx1 - 2.2, sy1)], ramp(C.OAK, 0.8), 0.4)
    for k in range(1, 4):
        t = k / 4
        room.line([(sx0 - 1.6 + (sx1 - sx0 - 0.6) * t, sy0 + (sy1 - sy0) * t), (sx0 + 1.6 + (sx1 - sx0 - 0.6) * t, sy0 + (sy1 - sy0) * t)],
                  ramp(C.OAK, 0.36), 0.25)
    # Its mouth, white with meal, and the meal falling from it.
    room.rect(sx1 - 2.2, sy1 - 0.4, sx1 + 2.4, sy1 + 0.8, ramp(C.OAK, 0.3))
    room.rect(sx1 - 1.2, sy1 + 0.2, sx1 + 1.2, sy1 + 0.8, ramp(MEAL, 0.5))
    for k in range(int(y + h - sy1 - 1)):
        wob = 0.25 * math.sin(k * 1.3 + step * 0.8)
        room.rect(sx1 - 0.6 + wob, sy1 + 1 + k, sx1 + 0.6 + wob, sy1 + 2 + k, ramp(MEAL, 0.45 + 0.2 * ((k + step) % 3 == 0)))
    # The horse: four legs from the lid up to the hopper's frame.
    hx, hy = cx, y + 3
    for lx, ly in ((cx - 10, cy + 2), (cx + 10, cy + 2), (cx - 7, cy - 3), (cx + 7, cy - 3)):
        room.line([(lx, ly), (hx + (lx - cx) * 0.75, hy + 6)], ramp(C.OAK, 0.5 if ly > cy else 0.36), 0.9)
    # The hopper: a square funnel of boards, its far side seen inside over
    # the grain heaped in it, its near side toward us.
    hw, hb = 10.0, 2.2
    room.poly([(hx - hw, hy + 3), (hx + hw, hy + 3), (hx + hb, hy + 15), (hx - hb, hy + 15)], ramp(C.OAK, 0.46))
    room.poly([(hx - hw, hy + 3), (hx + hw, hy + 3), (hx + hw - 1.6, hy), (hx - hw + 1.6, hy)], ramp(C.OAK, 0.3))
    room.poly([(hx - hw + 1.0, hy + 2.6), (hx + hw - 1.0, hy + 2.6), (hx + 3, hy - 0.6), (hx - 4, hy - 0.4)], ramp(GRAIN, 0.6))
    for _ in range(26):
        gx, gy = hx + rnd.uniform(-7, 7), hy + rnd.uniform(0.0, 2.4)
        room.rect(gx, gy, gx + 0.4, gy + 0.3, ramp(GRAIN, rnd.choice((0.35, 0.85))))
    room.line([(hx - hw, hy + 3), (hx + hw, hy + 3)], ramp(C.OAK, 0.72), 0.4)
    for k in (-1, 1):
        room.line([(hx + k * hw * 0.5, hy + 3.4), (hx + k * hb * 0.5, hy + 14.6)], ramp(C.OAK, 0.36), 0.3)
    # The shoe: a little trough slung under the hopper's mouth, sloping to
    # the eye, shaken side to side by the damsel; grain trickling off its lip.
    shake = 0.7 * math.sin(turn * 8 + 0.4)
    s0 = (hx - 1.5 + shake, hy + 15.2)
    s1 = (cx + 3.2 + shake, cy - 0.6)
    room.poly([(s0[0] - 1.6, s0[1]), (s0[0] + 1.6, s0[1]), (s1[0] + 1.4, s1[1]), (s1[0] - 1.4, s1[1])], ramp(C.OAK, 0.58))
    room.line([(s0[0] - 1.6, s0[1]), (s1[0] - 1.4, s1[1])], ramp(GRAIN, 0.7), 0.4)
    for k in range(3):
        gx = s1[0] - 0.6 + k * 0.6
        room.rect(gx, s1[1] + 0.2 + (step + k) % 3 * 0.4, gx + 0.35, s1[1] + 0.6 + (step + k) % 3 * 0.4, ramp(GRAIN, 0.8))
    # The damsel: an iron rod up out of the eye beside the shoe, its
    # knocking arm against it.
    dx = cx - 0.4
    room.rect(dx - 0.4, cy - 7.0, dx + 0.4, cy, ramp(C.IRON, 0.5))
    room.line([(dx, cy - 5.6), (s0[0] + 1.0 + (s1[0] - s0[0]) * 0.5, cy - 5.4 + shake * 0.3)], ramp(C.IRON, 0.65), 0.35)


def ark(room, x, y, w, h, rnd):
    """The meal ark: a long wooden bin under the spout, its lid propped up
    against the stage behind, heaped with meal; the stream from the spout
    falling into it, a scoop in it, meal spilled down its front."""
    top, front1 = y + 6, y + 10
    room.rect(x + 1, y, x + w - 1, top + 0.5, ramp(C.OAK, 0.36))       # the lid, up behind
    room.rect(x + 1, y, x + w - 1, y + 0.6, ramp(C.OAK, 0.6))
    room.rect(x, top, x + w, front1, ramp(C.OAK, 0.6))                   # the rim, from above
    room.rect(x + 1.2, top + 0.8, x + w - 1.2, front1 - 0.6, ramp(MEAL, 0.55))
    room.ellipse(x + w * 0.4, top - 0.6, x + w - 3, front1 - 0.2, ramp(MEAL, 0.85))
    room.rect(x, front1, x + w, y + h - 1, ramp(C.OAK, 0.46))           # the front
    room.rect(x, front1, x + w, front1 + 0.6, ramp(C.OAK, 0.72))
    for k in range(1, 4):
        room.rect(x, front1 + k * 2.4, x + w, front1 + k * 2.4 + 0.25, ramp(C.OAK, 0.32))
    room.rect(x, front1, x + 1.0, y + h - 1, ramp(C.OAK, 0.7))
    # The stream from the spout, into the heap.
    sx = SPOUT_X
    room.rect(sx - 0.6, y, sx + 0.6, top + 1, ramp(MEAL, 0.55))
    # A scoop in the meal.
    room.ellipse(x + 4, top + 1, x + 9, front1 - 1, ramp(C.OAK, 0.6))
    room.rect(x + 8.5, top + 2.0, x + 12, top + 2.8, ramp(C.OAK, 0.5))
    # Meal spilled down the front and on the floor.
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


def sacks(room, x, y, w, h, rnd):
    """Sacks of meal against the back wall, ground and waiting: three stood
    up, one laid on its side in front, an empty one folded on top."""
    foot = y + h - 1
    sack(room, x + 6, foot - 1.4, 9, 17, 0.5, rnd)
    sack(room, x + 14, foot - 2.0, 9, 18, 0.6, rnd)
    sack(room, x + 22, foot - 1.2, 8.5, 15, 0.45, rnd)
    # One on its side in front of them.
    room.ellipse(x + 3, foot - 5.4, x + 17, foot, ramp(SACK, 0.55))
    room.ellipse(x + 4, foot - 5.0, x + 15, foot - 2.6, ramp(SACK, 0.68))
    room.rect(x + 16, foot - 3.8, x + 18.4, foot - 1.6, ramp(SACK, 0.45))
    room.line([(x + 15.6, foot - 4.0), (x + 15.6, foot - 1.4)], ramp(C.LINEN, 0.7), 0.4)


def windlass(room, x, y, w, h, rnd):
    """The sack hoist: a wooden drum between two posts with the rope wound
    on it, the rope up from it to the loft through the floor above, a sack
    hooked on it halfway; the crank on the drum's west end where it is
    turned."""
    foot = y + h - 1
    dy = y + 30
    for lx in (x + 6, x + w - 5):
        room.rect(lx, y + 26, lx + 3, foot, ramp(C.OAK, 0.42))
        room.rect(lx, y + 26, lx + 0.9, foot, ramp(C.OAK, 0.64))
        dusty(room, lx, lx + 3, y + 26, rnd, 0.5)
    room.rect(x + 9, foot - 3, x + w - 5, foot - 1.6, ramp(C.OAK, 0.35))
    # The drum and the rope round it.
    room.rect(x + 8, dy - 3.2, x + w - 4, dy + 3.2, ramp(C.OAK, 0.5))
    room.rect(x + 8, dy - 3.2, x + w - 4, dy - 2.2, ramp(C.OAK, 0.72))
    for k in range(9):
        rx = x + 10 + k * 1.4
        room.line([(rx, dy - 3.2), (rx + 1.0, dy + 3.2)], ramp(C.LINEN, 0.45 + 0.1 * (k % 2)), 0.5)
    # The crank on the west end.
    room.rect(x + 3, dy - 0.6, x + 8, dy + 0.6, ramp(C.IRON, 0.45))
    room.rect(x + 3, dy - 0.6, x + 4.2, dy + 6.0, ramp(C.IRON, 0.4))
    room.rect(x + 1, dy + 5.0, x + 4.4, dy + 6.4, ramp(C.OAK, 0.6))
    # The rope up off the drum to the top of the wall, and the sack on its
    # hook.
    rx = x + 18
    room.line([(rx, dy - 3.2), (rx + 0.4, y)], ramp(C.LINEN, 0.6), 0.5)
    sack(room, rx + 0.2, y + 20, 7.5, 13, 0.55, rnd, tied=True)
    room.line([(rx - 0.5, y + 6.0), (rx + 0.8, y + 7.6), (rx, y + 8.4)], ramp(C.IRON, 0.5), 0.35)


def spare_stone(room, x, y, w, h, rnd):
    """A runner stone laid flat on two blocks for dressing: the grinding
    face up, its furrows cut in harps (straight grooves in sets), the eye in
    the middle; the mill bill on it and the grit chipped off round it."""
    cx, cy = x + w / 2, y + 8
    rx, ry = w / 2 - 1.5, 6.5
    for bx in (cx - 10, cx + 8):
        room.rect(bx, cy + 3, bx + 4, y + h - 1, ramp(C.OAK, 0.42))
        room.rect(bx, cy + 3, bx + 1, y + h - 1, ramp(C.OAK, 0.62))
    # The stone's edge, its thickness, then its face.
    room.rect(cx - rx, cy, cx + rx, cy + 3.6, ramp(BUHR, 0.38))
    room.ellipse(cx - rx, cy + 3.6 - ry, cx + rx, cy + 3.6 + ry, ramp(BUHR, 0.36))
    room.ellipse(cx - rx, cy - ry, cx + rx, cy + ry, ramp(BUHR, 0.62))
    room.ellipse(cx - rx + 1.2, cy - ry + 0.6, cx + rx - 1.2, cy + ry - 0.6, ramp(BUHR, 0.56))
    # The harps: in each of eight sectors, grooves parallel to the sector's
    # master furrow.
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
    # The mill bill laid across it: the thrift (handle) and the iron pick.
    room.line([(cx + 3, cy + 2.4), (cx + 12, cy - 0.6)], ramp(C.OAK, 0.6), 1.0)
    room.rect(cx + 1.6, cy + 0.8, cx + 4.6, cy + 4.0, ramp(C.IRON, 0.6))
    room.rect(cx + 1.6, cy + 0.8, cx + 4.6, cy + 1.4, ramp(C.IRON, 0.85))
    # Grit chipped off on the floor.
    for _ in range(16):
        gx, gy = rnd.uniform(x + 1, x + w - 1), rnd.uniform(cy + ry, y + h - 1)
        room.rect(gx, gy, gx + 0.4, gy + 0.3, ramp(BUHR, rnd.uniform(0.5, 0.9)))


# Where the spout's mouth is, room px: the meal falls from it into the ark.
SPOUT_X = 46
# The hurst's rect and where its gearing anim lies in the room.
HURST = (2, 14, 60, 64, 77)
GEAR = (2, 14, 60, 64)
GEAR_SORT = 78


def hurst_sheet(step):
    """The pieces sheet with only the hurst on it, its gearing at step."""
    w, h = ROOMS[MILL_KEY]["size"]
    rnd = random.Random(1259)
    x, y, pw, ph, _s = HURST
    return C.paint_pieces(w, h, [((x, y, pw, ph), lambda room, px, py, qw, qh: hurst(room, px, py, qw, qh, rnd, step))],
                          PIECE_PALETTE, outline=0.45, ring=0.26)


def gear_strip():
    """The anim: the hurst at each step of its cycle, cut to GEAR, side by
    side. Each frame is the whole hurst, so the frame covers the piece
    exactly where it lies."""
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
        if painter is hurst:
            r = random.Random(1259)
            pieces.append(((x, y, w, h), (lambda room, px, py, pw, ph, r=r: hurst(room, px, py, pw, ph, r, 0))))
        else:
            pieces.append(((x, y, w, h), (lambda room, px, py, pw, ph, p=painter: p(room, px, py, pw, ph, rnd))))
    return C.paint_pieces(*spec["size"], pieces, PIECE_PALETTE, outline=0.45, ring=0.26)


SHEETS = {
    "mill_common": lambda: C.split_daylight(mill_room)[0],
    "mill_daylight": lambda: C.split_daylight(mill_room)[1],
    "mill_pieces": pieces_sheet,
    "mill_gear": gear_strip,
}

# The room's geometry, declared once (as inn.py's ROOMS): pieces are
# ((x, y, w, h, sort_y), painter), disjoint, the rects the floor plan was
# laid out against; anims (sheet, frames, fps, x, y, sort_y).
ROOMS = {
    MILL_KEY: {
        "sheets": ("mill_common", "mill_pieces"),
        "daylight": "mill_daylight",
        "size": (128, 112),
        "pieces": [
            (HURST, hurst),
            ((28, 78, 32, 20, 96), ark),
            ((66, 28, 28, 22, 49), sacks),
            ((98, 26, 28, 46, 70), windlass),
            ((82, 82, 30, 20, 98), spare_stone),
        ],
        "covers": {},
        "anims": [("res://assets/interiors/mill_gear.png", GEAR_STEPS, 0.0, GEAR[0], GEAR[1], GEAR_SORT)],
    },
}
SIZES = {"mill_common": (256, 224), "mill_pieces": (256, 224), "mill_daylight": (256, 224),
         "mill_gear": (GEAR[2] * 2 * GEAR_STEPS, GEAR[3] * 2)}
FRAMES = {"mill_gear": (GEAR[2], GEAR[3])}


def check(out_dir):
    """inn.py's check over this room: a fresh paint, the sizes, the entry in
    interior_rooms.gd, no stroke outside a rect; and the gearing's first
    frame is the hurst piece as the pieces sheet has it."""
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
        print("mill_gear: its first frame is not the hurst as the pieces sheet has it")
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
