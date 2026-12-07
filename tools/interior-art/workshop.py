"""Paints the inside of Lewis Walker's Workshop, the wright's shop (LLM-1246).
Every pixel is drawn here, no pack art.

    python tools/interior-art/workshop.py
    python tools/interior-art/workshop.py --out DIR   # elsewhere (prototypes)
    python tools/interior-art/workshop.py --check     # a fresh paint, sizes, rects

Writes to client/assets/interiors/:
  workshop_common.png, workshop_pieces.png, workshop_daylight.png
                                          the shop (the Workshop's own
                                          structure id in interior_rooms.gd)
all at density 2. See common.py for the view, the sheets and the kit.

A country wright's shop of the 1690s, a place of work and nothing else: no
hearth, no bed (Lewis lives elsewhere). The walls are the outside boards seen
from within, nailed to a hewn frame, never plastered; the floor is rough
plank deep in shavings and sawdust, worn pale where he stands. Against the
back wall under the window the long bench with its wooden screw vise and a
board in it; over it his tools on pegs: the frame saw, a handsaw, the auger,
the drawknife, a mallet and a square, a rack of chisels; whetstones on the
sill. Long timber rides on brackets high on the wall at the right, and new
spokes lean below it. In the room: the grindstone in its frame, cranked from
its west side; a cart wheel half spoked on its stool, its hub up; a shaving
horse to sit astride and shape a spoke; a keg of nails.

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

WORKSHOP_KEY = "019e0e3c-56fb-71a2-96b3-0f0740b6077b"

# ---------------------------------------------------------------- palettes
# The boards inside, never weathered: still the brown of sawn pine and oak.
BOARD = ["2a1e14", "3a2a1c", "4c3826", "5e4830", "70583a", "846a46", "987c54"]
# New-sawn wood: shavings, sawdust, the spokes, the plank in the vise.
FRESH = ["7a5c38", "967446", "b08e58", "c8a66e", "dcbe88", "ecd4a4"]
# The grindstone's sandstone.
GRIT = ["4a4236", "645a4a", "80745e", "9c8e74", "b6a88a", "ccc0a2"]

ROOM_PALETTE = C.ROOM_PALETTE + BOARD + FRESH + GRIT
PIECE_PALETTE = C.PIECE_PALETTE + BOARD + FRESH + GRIT


# ---------------------------------------------------------------- the room sheet

def board_wall(room, x0, x1, top, bottom, rnd):
    """The outside boards seen from within: wide boards stood on end, each
    its own width and brown, the grain up them, a knot now and then, a crack
    nailed at the girt."""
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
        # The seam between two boards.
        room.rect(b - 0.4, top, b, bottom, ramp(BOARD, 0.06))
        room.rect(x, top, min(b, x + 0.5), bottom, ramp(BOARD, t + 0.16))
        x = b


def hung_tools(room, x0, y, rnd):
    """A peg rail and the tools on it, left to right: the frame saw, a
    handsaw, the auger, the drawknife, a mallet, a try square; then a rack
    of chisels in their slots."""
    room.rect(x0, y, x0 + 40, y + 1.6, ramp(C.TIMBER, 0.55))
    room.rect(x0, y, x0 + 40, y + 0.5, ramp(C.TIMBER, 0.85))
    for px in (x0 + 4, x0 + 13, x0 + 20, x0 + 27, x0 + 33, x0 + 38):
        room.rect(px - 0.5, y + 0.4, px + 0.5, y + 1.9, ramp(C.OAK, 0.75))
    # The frame saw: two cheeks, the stretcher, the blade, the twisted cord.
    fx = x0 + 4
    room.rect(fx - 3.4, y + 1.8, fx - 2.6, y + 15, ramp(C.OAK, 0.55))
    room.rect(fx + 2.6, y + 1.8, fx + 3.4, y + 15, ramp(C.OAK, 0.45))
    room.rect(fx - 2.6, y + 7.6, fx + 2.6, y + 8.4, ramp(C.OAK, 0.5))
    room.rect(fx - 2.6, y + 13.6, fx + 2.6, y + 14.0, ramp(C.IRON, 0.8))
    room.line([(fx - 2.6, y + 2.4), (fx + 2.6, y + 2.4)], ramp(C.STRAW, 0.5), 0.3)
    # A handsaw, its blade down, the handle on the peg.
    hx = x0 + 13
    room.poly([(hx - 1.2, y + 4.6), (hx + 1.6, y + 4.6), (hx + 1.0, y + 15), (hx - 1.6, y + 15)], ramp(C.IRON, 0.7))
    room.line([(hx - 1.6, y + 15), (hx - 1.2, y + 4.6)], ramp(C.IRON, 0.95), 0.25)
    room.rect(hx - 1.4, y + 1.8, hx + 1.8, y + 4.8, ramp(C.OAK, 0.6))
    room.rect(hx - 0.4, y + 2.6, hx + 0.8, y + 3.8, ramp(C.OAK, 0.2))
    # The auger: a T of handle and shaft, the bit at the bottom.
    ax = x0 + 20
    room.rect(ax - 3.2, y + 2.0, ax + 3.2, y + 3.2, ramp(C.OAK, 0.6))
    room.rect(ax - 0.4, y + 3.2, ax + 0.4, y + 15, ramp(C.IRON, 0.55))
    room.poly([(ax - 0.8, y + 15), (ax + 0.8, y + 15), (ax, y + 17)], ramp(C.IRON, 0.8))
    # The drawknife: a long blade between two handles turned down.
    dx = x0 + 27
    room.rect(dx - 4.0, y + 2.4, dx + 4.0, y + 3.4, ramp(C.IRON, 0.75))
    room.rect(dx - 4.0, y + 3.4, dx + 4.0, y + 3.8, ramp(C.IRON, 0.35))
    for ex in (dx - 4.6, dx + 3.8):
        room.rect(ex, y + 2.2, ex + 0.9, y + 6.6, ramp(C.OAK, 0.6))
    # A mallet, head down.
    mx = x0 + 33
    room.rect(mx - 0.4, y + 1.8, mx + 0.4, y + 8.4, ramp(C.OAK, 0.6))
    room.rect(mx - 2.0, y + 8.4, mx + 2.0, y + 12.2, ramp(C.OAK, 0.45))
    room.rect(mx - 2.0, y + 8.4, mx - 1.2, y + 12.2, ramp(C.OAK, 0.7))
    # A try square.
    sx = x0 + 38
    room.rect(sx - 0.6, y + 1.8, sx + 0.6, y + 8.0, ramp(C.OAK, 0.55))
    room.rect(sx - 0.6, y + 7.2, sx + 5.0, y + 8.0, ramp(C.IRON, 0.75))
    # The chisel rack under the rail: a board with the handles up in slots.
    cy = y + 15
    room.rect(x0 + 22, cy, x0 + 40, cy + 1.4, ramp(C.TIMBER, 0.5))
    for k in range(6):
        cx = x0 + 23.5 + k * 2.8
        room.rect(cx - 0.6, cy - 3.6 - (k % 2) * 0.6, cx + 0.6, cy + 0.2, ramp(C.OAK, 0.55 + rnd.uniform(-0.1, 0.1)))
        room.rect(cx - 0.3, cy + 1.4, cx + 0.3, cy + 3.4, ramp(C.IRON, 0.7))


def timber_rack(room, x0, x1, y, rnd):
    """Two iron brackets high on the wall and the long timber laid across
    them: a beam, poles and a plank, of their own lengths."""
    for bx in (x0 + 6, x1 - 8):
        room.rect(bx, y, bx + 1.2, y + 5.5, ramp(C.IRON, 0.35))
        room.poly([(bx + 1.2, y + 5.5), (bx + 1.2, y + 4.6), (bx - 3.0, y + 1.0), (bx - 3.0, y + 1.8)], ramp(C.IRON, 0.25))
    stack = [(x0 + 1, x1 - 2, 2.2, C.TIMBER, 0.5), (x0 + 3, x1, 1.6, FRESH, 0.35), (x0, x1 - 6, 1.8, BOARD, 0.6),
             (x0 + 8, x1 - 1, 1.2, FRESH, 0.55)]
    yy = y
    for a, b, th, pal, t in stack:
        yy -= th
        room.rect(a, yy, b, yy + th, ramp(pal, t))
        room.rect(a, yy, b, yy + 0.4, ramp(pal, t + 0.22))
        room.rect(a, yy, a + 0.6, yy + th, ramp(pal, t + 0.3))
        room.rect(b - 0.5, yy, b, yy + th, ramp(pal, t - 0.25))
        yy -= 0.2


def leaning_spokes(room, x0, foot, rnd, n=7):
    """New spokes leaned against the wall, each its own tilt: a tenon at the
    foot, the shoulder, the tapered body."""
    for k in range(n):
        x = x0 + k * 2.3 + rnd.uniform(-0.4, 0.4)
        lean = rnd.uniform(1.0, 2.6)
        top = foot - rnd.uniform(15, 19)
        t = 0.45 + rnd.uniform(-0.12, 0.12)
        room.poly([(x - 0.7, foot), (x + 0.7, foot), (x + lean + 0.5, top), (x + lean - 0.5, top)], ramp(FRESH, t))
        room.line([(x - 0.5, foot - 0.5), (x + lean - 0.3, top + 0.5)], ramp(FRESH, t + 0.25), 0.3)
        room.rect(x - 0.9, foot - 4.2, x + 0.9, foot - 3.4, ramp(FRESH, t - 0.25))


def whetstones(room, x0, y):
    """Three whetstones laid along the sill, grey and worn hollow."""
    for k, (w, t) in enumerate(((3.4, 0.45), (2.8, 0.6), (3.6, 0.35))):
        x = x0 + k * 4.4
        room.rect(x, y - 1.2, x + w, y, ramp(C.STONE, t))
        room.rect(x, y - 1.2, x + w, y - 0.8, ramp(C.STONE, t + 0.25))
        room.rect(x + 0.8, y - 1.2, x + w - 0.8, y - 1.0, ramp(C.STONE, t - 0.2))


def lantern(room, cx, y):
    """An iron lantern hung from a nail, its horn panes pale."""
    room.line([(cx, y - 3.0), (cx, y)], ramp(C.IRON, 0.3), 0.3)
    room.poly([(cx - 1.8, y + 1.4), (cx + 1.8, y + 1.4), (cx + 0.6, y), (cx - 0.6, y)], ramp(C.IRON, 0.3))
    room.rect(cx - 1.8, y + 1.4, cx + 1.8, y + 6.4, ramp(C.IRON, 0.15))
    room.rect(cx - 1.2, y + 2.0, cx + 1.2, y + 5.8, ramp(C.LINEN, 0.55))
    room.rect(cx - 0.2, y + 2.0, cx + 0.2, y + 5.8, ramp(C.IRON, 0.3))
    room.rect(cx - 2.0, y + 6.4, cx + 2.0, y + 7.2, ramp(C.IRON, 0.3))


def shavings(room, x0, y0, x1, y1, n, rnd):
    """Shavings and sawdust lying on the boards: curls and flecks of new
    wood, thicker toward the middle of the patch."""
    cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
    for _ in range(n):
        x = cx + rnd.gauss(0, (x1 - x0) / 4)
        y = cy + rnd.gauss(0, (y1 - y0) / 4)
        if not (x0 <= x <= x1 and y0 <= y <= y1):
            continue
        t = rnd.uniform(0.45, 0.8)
        if rnd.random() < 0.25:     # a curl
            room.ellipse(x - 1.2, y - 0.6, x + 1.2, y + 0.6, ramp(FRESH, t))
            room.ellipse(x - 0.5, y - 0.3, x + 0.5, y + 0.2, ramp(FRESH, t - 0.3))
        else:
            room.rect(x, y, x + rnd.uniform(0.4, 1.0), y + 0.4, ramp(FRESH, t))


# The ways Lewis goes (wear.paths): door to the bench, door to the wheel
# and the grindstone, the bench to the grindstone.
PATHS = [[(56, 108), (46, 90), (40, 70)], [(56, 108), (66, 92), (78, 84)], [(40, 70), (64, 72), (84, 80)]]


def wear_marks(room, boards):
    """The shop's damage as it wears (LLM-1265), on the boards before the
    frame and what hangs on it. Worn: a seam sprung open behind the
    grindstone, the daylight through it. Badly worn, besides: a second seam
    open by the post, a board broken out low behind the grindstone, a quarrel of the
    casement stuffed with rag, a short broken-out floorboard."""
    if C.WEAR >= 1:
        wear.board_gap(room, 104, 34, 45.5, BOARD, 1311)
    if C.WEAR >= 2:
        wear.board_gap(room, 67.5, 34, 45.5, BOARD, 1312, 0.45)
        wear.broken_wall_board(room, 89, 93.5, 39, 45, BOARD, 1313)
        wear.broken_board(room, boards, 84, 90, 104, 1315, snug=True)


def shop_room(seed=1246):
    """The shop, 112 x 112: the back wall (rows 0-2) with the window over the
    bench, the tools, the timber and the spokes; the floor below; the door in
    the near wall at the bottom."""
    w, h, wall = 112, 112, 48
    rnd = random.Random(seed)
    room = C.Room(w, h)
    boards = C.floorboards(room, 0, wall, w, h, rnd, board=7.0)
    wear.paths(room, PATHS, seed + 1265, scale=0.55)
    C.way_wear(room, C.NEAR_DOORS[WORKSHOP_KEY], h - 4, -1, seed + 1)
    C.wear(room, 40, 70, 14, 6, 60)          # where he stands at the bench
    C.wear(room, 68, 86, 8, 8, 40)           # at the wheel and the grindstone
    shavings(room, 4, 62, 62, 80, 110, rnd)  # under the bench
    shavings(room, 2, 86, 44, 104, 70, rnd)  # round the shaving horse
    shavings(room, 60, 96, 100, 108, 25, rnd)
    board_wall(room, 0, w, 0, wall - 2, rnd)
    wear_marks(room, boards)
    # The frame: the plate under the roof, a girt across, the corner posts
    # and a stud, the wall's boards nailed to them.
    C.timber(room, 0, 0, w, 4, 0.42, rnd)
    C.timber(room, 0, 30, w, 33, 0.4, rnd)
    for px in (0, 62, w - 4):
        C.timber(room, px, 0, px + 4, wall - 2, 0.4, rnd)
    for x in range(4, w - 4, 7):
        room.rect(x, 31.2, x + 0.6, 31.8, ramp(C.IRON, 0.25))
    C.casement(room, 20, 11, 38, 25)
    if C.WEAR >= 2:
        wear.stuffed_pane(room, 23, 14.5, 1314)
    whetstones(room, 17, 26.4)
    hung_tools(room, 40, 6, rnd)
    timber_rack(room, 68, w - 6, 12, rnd)
    leaning_spokes(room, 70, wall - 1, rnd)
    lantern(room, 9, 8)
    C.light_pool(room, 20, wall + 1, 38, wall + 18, 64)
    C.wall_foot(room, 0, w, wall)
    # Shadows cast down and right: the bench, the grindstone, the wheel on
    # its stool, the shaving horse, the keg.
    for x0, y0, x1, y1 in ((6, 60, 66, 66), (84, 72, 112, 80), (66, 92, 98, 100), (8, 94, 40, 101), (100, 94, 112, 99)):
        room.shadow(x0, y0, x1, y1, 225)
    C.near_wall(room, WORKSHOP_KEY, w, h, rnd, 0.42)
    return C.shrink(room, ROOM_PALETTE)


# ---------------------------------------------------------------- the pieces

def bench(room, x, y, w, h, rnd):
    """The long bench against the back wall: a thick top seen from above, its
    front a plank skirt, square legs; the wooden screw vise at the left end
    with a board held in it; on the top a jack plane, a mallet, a spoke half
    shaved and the curls off it."""
    top0, top1, front1 = y + 2, y + 12, y + 19
    # Legs.
    for lx in (x + 3, x + w - 6):
        room.rect(lx, front1, lx + 3, y + h - 0.5, ramp(C.OAK, 0.32))
        room.rect(lx, front1, lx + 0.8, y + h - 0.5, ramp(C.OAK, 0.55))
    room.rect(x + 4, y + h - 5, x + w - 4, y + h - 4, ramp(C.OAK, 0.25))
    # The top and its front.
    room.rect(x, top0, x + w, top1, ramp(C.OAK, 0.6))
    for k in range(3):
        yy = top0 + 0.4 + k * 3.2
        room.rect(x, yy, x + w, yy + 0.25, ramp(C.OAK, 0.45))
    room.rect(x, top0, x + w, top0 + 0.6, ramp(C.OAK, 0.85))
    wear.top_wear(room, (x, top0, x + w, top1))
    for _ in range(14):
        gx, gy = rnd.uniform(x + 1, x + w - 6), rnd.uniform(top0 + 1, top1 - 1)
        room.rect(gx, gy, gx + rnd.uniform(2, 6), gy + 0.25, ramp(C.OAK, 0.48))
    room.rect(x, top1, x + w, front1, ramp(C.OAK, 0.4))
    room.rect(x, top1, x + w, top1 + 0.5, ramp(C.OAK, 0.7))
    room.rect(x, front1 - 0.6, x + w, front1, ramp(C.OAK, 0.18))
    # The vise: a jaw down the leg, the screw through it with its handle,
    # and the board it holds standing up past the top.
    vx = x + 5
    room.rect(vx + 3.4, y + 0.2, vx + 6.6, top0 + 1, ramp(FRESH, 0.55))
    room.rect(vx + 3.4, y + 0.2, vx + 4.0, top0 + 1, ramp(FRESH, 0.8))
    room.rect(vx, top1 - 1, vx + 3.2, y + h - 2, ramp(C.OAK, 0.5))
    room.rect(vx, top1 - 1, vx + 0.7, y + h - 2, ramp(C.OAK, 0.72))
    room.rect(vx - 0.6, top1 + 3, vx + 0.6, top1 + 4.4, ramp(C.OAK, 0.3))
    room.rect(vx - 4.0, top1 + 3.3, vx + 1.0, top1 + 4.1, ramp(C.OAK, 0.66))
    # A jack plane on its side, a mallet, a spoke and its shavings.
    px = x + 22
    room.rect(px, top0 + 3, px + 9, top0 + 6.4, ramp(C.OAK, 0.72))
    room.rect(px, top0 + 3, px + 9, top0 + 3.6, ramp(C.OAK, 0.9))
    room.rect(px + 3.2, top0 + 1.6, px + 4.8, top0 + 3.2, ramp(C.IRON, 0.6))
    room.rect(px + 6.4, top0 + 1.2, px + 8.4, top0 + 3.2, ramp(C.OAK, 0.55))
    mx = x + 38
    room.rect(mx, top0 + 5, mx + 7, top0 + 5.8, ramp(C.OAK, 0.6))
    room.rect(mx + 7, top0 + 3.4, mx + 10, top0 + 7.6, ramp(C.OAK, 0.45))
    sx = x + 12
    room.poly([(sx, top0 + 7.6), (sx + 9, top0 + 7.0), (sx + 9, top0 + 8.2), (sx, top0 + 8.8)], ramp(FRESH, 0.6))
    for k in range(9):
        cx, cy = x + 14 + rnd.uniform(0, 34), top0 + rnd.uniform(1, 9)
        room.ellipse(cx - 1.0, cy - 0.5, cx + 1.0, cy + 0.5, ramp(FRESH, rnd.uniform(0.55, 0.95)))
    # A pot of glue and a bit of chalk at the right end.
    gx = x + w - 8
    room.ellipse(gx, top0 + 2, gx + 4.6, top0 + 4, ramp(C.REDWARE, 0.7))
    room.rect(gx, top0 + 3, gx + 4.6, top0 + 7.2, ramp(C.REDWARE, 0.45))
    room.ellipse(gx + 0.6, top0 + 2.2, gx + 4.0, top0 + 3.6, ramp(C.SOOT, 0.4))
    room.rect(gx + 2.2, top0 - 1.4, gx + 2.8, top0 + 3, ramp(C.OAK, 0.6))


def grindstone(room, x, y, w, h, rnd):
    """The grindstone: a sandstone wheel stood upright in a frame of two
    posts on a sill, its foot in a trough of water, the crank on the west
    end of its axle where whoever turns it stands; the face of the stone
    worn hollow, a blade laid by it."""
    cx, cy, r = x + w - 12, y + 16, 9.0
    # The frame's sill and the trough.
    room.rect(x + 4, y + h - 6, x + w - 1, y + h - 2, ramp(C.OAK, 0.36))
    room.rect(x + 4, y + h - 6, x + w - 1, y + h - 5.4, ramp(C.OAK, 0.6))
    room.rect(cx - 7, cy + 4, cx + 7, cy + 12, ramp(C.OAK, 0.42))
    room.rect(cx - 6, cy + 4.6, cx + 6, cy + 6.4, ramp(C.GLASS, 0.2))
    # The far post.
    room.rect(cx + 8, y + 4, cx + 10.5, y + h - 5, ramp(C.OAK, 0.3))
    # The stone, its edge toward us a little, the face lit on the left.
    room.ellipse(cx - r + 1.2, cy - r, cx + r + 1.2, cy + r, ramp(GRIT, 0.22))
    room.ellipse(cx - r, cy - r, cx + r, cy + r, ramp(GRIT, 0.55))
    room.ellipse(cx - r + 1.5, cy - r + 1.5, cx + r - 1.5, cy + r - 1.5, ramp(GRIT, 0.62))
    room.ellipse(cx - r + 0.6, cy - r + 0.6, cx - 1, cy - 1, ramp(GRIT, 0.75))
    for _ in range(18):
        a, rr = rnd.uniform(0, 2 * math.pi), rnd.uniform(1.5, r - 1)
        px, py = cx + rr * math.cos(a), cy + rr * math.sin(a)
        room.rect(px, py, px + 0.4, py + 0.4, ramp(GRIT, rnd.choice((0.4, 0.8))))
    room.ellipse(cx - 1.4, cy - 1.4, cx + 1.4, cy + 1.4, ramp(C.IRON, 0.3))
    # The trough's front over the stone's foot, water dark in it.
    room.rect(cx - 7, cy + 7, cx + 7, cy + 12, ramp(C.OAK, 0.5))
    room.rect(cx - 7, cy + 7, cx + 7, cy + 7.6, ramp(C.OAK, 0.75))
    # The near post, the axle out to the crank on the west, its handle.
    room.rect(cx - 10.5, y + 4, cx - 8, y + h - 5, ramp(C.OAK, 0.5))
    room.rect(cx - 10.5, y + 4, cx - 9.8, y + h - 5, ramp(C.OAK, 0.72))
    room.rect(cx - 15, cy - 0.6, cx - 1.4, cy + 0.6, ramp(C.IRON, 0.4))
    room.rect(cx - 15.6, cy - 0.6, cx - 14.4, cy + 6.0, ramp(C.IRON, 0.35))
    room.rect(cx - 17.4, cy + 5.0, cx - 14.4, cy + 6.4, ramp(C.OAK, 0.62))
    # A blade laid on the sill for grinding.
    room.rect(x + 6, y + h - 7.2, x + 14, y + h - 6.4, ramp(C.IRON, 0.75))
    room.rect(x + 3.6, y + h - 7.4, x + 6.2, y + h - 6.2, ramp(C.OAK, 0.55))


def wheel_stool(room, x, y, w, h, rnd):
    """A cart wheel half made, lying on its stool with the hub up: the stout
    elm hub, the spokes driven so far round one side, their tenons out; the
    rest of the spokes on the floor by it."""
    cx, cy = x + w / 2 + 2, y + 8
    # The stool: a low trestle under the hub.
    room.rect(cx - 7, cy + 2, cx + 7, cy + 5, ramp(C.OAK, 0.45))
    for lx in (cx - 6, cx + 5):
        room.rect(lx, cy + 5, lx + 1.4, y + h - 2, ramp(C.OAK, 0.32))
    # The spokes driven, fanned round the hub (seen flat, from above at a
    # slant: half as deep as wide).
    driven = [math.pi * (0.55 + 0.17 * k) for k in range(7)]
    for a in driven:
        ex, ey = cx + 15 * math.cos(a), cy + 7.0 * math.sin(a)
        room.line([(cx, cy), (ex, ey)], ramp(FRESH, 0.5), 1.3)
        room.line([(cx, cy - 0.3), (ex, ey - 0.3)], ramp(FRESH, 0.78), 0.3)
        room.rect(ex - 0.5, ey - 0.5, ex + 0.5, ey + 0.5, ramp(FRESH, 0.3))
    # The hub: a stout barrel, its top seen, a dark eye for the axle.
    room.rect(cx - 3.4, cy - 4.6, cx + 3.4, cy + 1.0, ramp(C.OAK, 0.5))
    room.rect(cx - 3.4, cy - 4.6, cx - 2.4, cy + 1.0, ramp(C.OAK, 0.72))
    room.ellipse(cx - 3.4, cy - 6.2, cx + 3.4, cy - 3.0, ramp(C.OAK, 0.66))
    room.ellipse(cx - 1.2, cy - 5.2, cx + 1.2, cy - 4.0, ramp(C.SOOT, 0.3))
    room.rect(cx - 3.4, cy - 1.6, cx + 3.4, cy - 0.9, ramp(C.IRON, 0.35))
    # Spokes not yet driven, on the floor by the stool.
    for k in range(3):
        sx, sy = x + 2 + k * 1.2, y + h - 4 + k * 1.1
        room.poly([(sx, sy), (sx + 11, sy - 1.6), (sx + 11, sy - 0.6), (sx, sy + 0.9)], ramp(FRESH, 0.55 - 0.08 * k))


def shaving_horse(room, x, y, w, h, rnd):
    """The shaving horse, sat astride facing east to shape a spoke: a bench
    on splayed legs, the bridge board sloping up in front of the seat, the
    swinging jaw over it with the spoke held under its head, the foot bar
    below; the drawknife left on the bridge."""
    sy = y + 11.5
    for lx, ly in ((x + 2, y + h - 1), (x + 6, y + h - 2.5), (x + w - 6, y + h - 1), (x + w - 9, y + h - 2.5)):
        room.line([(lx, ly), (lx + (2 if lx < x + w / 2 else -2), sy + 1)], ramp(C.OAK, 0.35), 0.9)
    # The bench, seen from above at a slant.
    room.rect(x, sy - 2.6, x + w, sy + 1.2, ramp(C.OAK, 0.6))
    room.rect(x, sy - 2.6, x + w, sy - 2.0, ramp(C.OAK, 0.85))
    room.rect(x, sy + 1.2, x + w, sy + 2.2, ramp(C.OAK, 0.3))
    # The bridge, sloping up toward the east end, and the spoke on it.
    bx0, bx1 = x + w - 16, x + w - 2
    room.poly([(bx0, sy - 2.4), (bx1, sy - 6.4), (bx1, sy - 4.4), (bx0, sy - 0.8)], ramp(C.OAK, 0.52))
    room.line([(bx0, sy - 2.4), (bx1, sy - 6.4)], ramp(C.OAK, 0.78), 0.4)
    room.poly([(bx0 + 3, sy - 3.8), (bx1 - 1, sy - 7.4), (bx1 - 1, sy - 6.6), (bx0 + 3, sy - 3.0)], ramp(FRESH, 0.75))
    # The jaw: an upright through the bench, its head over the bridge, the
    # foot bar at its foot.
    jx = bx1 - 3
    room.rect(jx, sy - 10, jx + 1.4, sy + 5, ramp(C.OAK, 0.45))
    room.rect(jx - 2.2, sy - 10.6, jx + 3.6, sy - 8.6, ramp(C.OAK, 0.58))
    room.rect(jx - 4.0, sy + 4.4, jx + 1.4, sy + 5.4, ramp(C.OAK, 0.4))
    # The drawknife on the bridge's low end.
    room.rect(bx0 - 1, sy - 2.8, bx0 + 5, sy - 2.0, ramp(C.IRON, 0.75))
    room.rect(bx0 - 2.2, sy - 3.2, bx0 - 0.8, sy - 1.4, ramp(C.OAK, 0.6))
    room.rect(bx0 + 5, sy - 3.2, bx0 + 6.4, sy - 1.4, ramp(C.OAK, 0.6))


def nail_keg(room, x, y, w, h, rnd):
    """A keg of nails, its head out, the nails heaped dark in it."""
    room.rect(x + 1, y + 4, x + w - 1, y + h - 1, ramp(C.OAK, 0.45))
    room.rect(x + 1, y + 4, x + 2.4, y + h - 1, ramp(C.OAK, 0.68))
    room.rect(x + w - 2.4, y + 4, x + w - 1, y + h - 1, ramp(C.OAK, 0.25))
    for yy in (y + 6.5, y + h - 4):
        room.rect(x + 0.6, yy, x + w - 0.6, yy + 1.0, ramp(C.IRON, 0.35))
    room.ellipse(x + 0.6, y + 1.6, x + w - 0.6, y + 6.4, ramp(C.OAK, 0.6))
    room.ellipse(x + 1.6, y + 2.4, x + w - 1.6, y + 5.6, ramp(C.IRON, 0.12))
    for _ in range(26):
        nx, ny = rnd.uniform(x + 2.4, x + w - 2.4), rnd.uniform(y + 2.8, y + 5.2)
        room.rect(nx, ny, nx + rnd.uniform(0.3, 1.2), ny + 0.3, ramp(C.IRON, rnd.uniform(0.35, 0.9)))


def pieces_sheet():
    rnd = random.Random(1247)
    spec = ROOMS[WORKSHOP_KEY]
    return C.paint_pieces(*spec["size"], [((x, y, w, h), (lambda room, px, py, pw, ph, p=painter: p(room, px, py, pw, ph, rnd)))
                                         for (x, y, w, h, _sort), painter in spec["pieces"]],
                          PIECE_PALETTE, outline=0.45, ring=0.26)


# Kept as names, so split_daylight's cache sees one builder each.
SHOP_WORN = C.wearing(1, shop_room)
SHOP_BADLY_WORN = C.wearing(2, shop_room)

SHEETS = {
    "workshop_common": lambda: C.split_daylight(shop_room)[0],
    "workshop_daylight": lambda: C.split_daylight(shop_room)[1],
    "workshop_pieces": pieces_sheet,
    # Worn and badly worn (LLM-1265): the bench top wears too.
    "workshop_common_worn": lambda: C.split_daylight(SHOP_WORN)[0],
    "workshop_daylight_worn": lambda: C.split_daylight(SHOP_WORN)[1],
    "workshop_pieces_worn": C.wearing(1, pieces_sheet),
    "workshop_common_badly_worn": lambda: C.split_daylight(SHOP_BADLY_WORN)[0],
    "workshop_daylight_badly_worn": lambda: C.split_daylight(SHOP_BADLY_WORN)[1],
    "workshop_pieces_badly_worn": C.wearing(2, pieces_sheet),
}

# The room's geometry, declared once (as inn.py's ROOMS): pieces are
# ((x, y, w, h, sort_y), painter), disjoint, the rects the floor plan was
# laid out against.
ROOMS = {
    WORKSHOP_KEY: {
        "sheets": ("workshop_common", "workshop_pieces"),
        "daylight": "workshop_daylight",
        "wears": C.WEARS,
        "size": (112, 112),
        "pieces": [
            ((2, 38, 62, 26, 63), bench),
            ((80, 46, 30, 32, 77), grindstone),
            ((64, 78, 34, 20, 95), wheel_stool),
            ((4, 82, 30, 18, 93), shaving_horse),
            ((98, 82, 12, 16, 97), nail_keg),
        ],
        "covers": {},
        "anims": [],
    },
}
SIZES = {name: (224, 224) for name in SHEETS}


def check(out_dir):
    """inn.py's check over this room: a fresh paint, the sizes, the entry in
    interior_rooms.gd, no stroke outside a rect."""
    saved = INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES
    INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = SHEETS, ROOMS, SIZES, {}
    try:
        return INN.check(out_dir)
    finally:
        INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = saved


def main():
    parser = argparse.ArgumentParser(description="Paint the inside of salem's Workshop.")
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
