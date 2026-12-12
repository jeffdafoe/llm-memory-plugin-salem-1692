"""Paints the inside of the Meeting House, Constable Gideon Marsh's post
(LLM-1304). Every pixel is drawn here, no pack art.

    python tools/interior-art/meeting_house.py
    python tools/interior-art/meeting_house.py --out DIR   # elsewhere (prototypes)
    python tools/interior-art/meeting_house.py --check     # a fresh paint, sizes, rects

Writes to client/assets/interiors/:
  meeting_house_common.png, meeting_house_pieces.png, meeting_house_daylight.png
                                          the meetinghouse (its own structure
                                          id in interior_rooms.gd)
all at density 2. See common.py for the view, the sheets and the kit.

The one great room of a Puritan meetinghouse of the 1680s, after the Old
Ship meetinghouse at Hingham (1681), as the building outside is
(tools/structure-art/meeting_house.py). Seen from the door in the middle of
the long front wall, as the building has it: across the room on the back
wall the high pulpit, its sounding board hung over it from the frame, its
stair climbing up from the left, a great Bible on its cushion and the
hourglass by it; under it the deacons' pew facing the room, the communion
table before it. Overhead the frame of the roof, a heavy tie beam on curved
braces like a ship's hull turned over. Galleries on posts down both sides,
their benches above. On the floor plain benches in rows, the men's side on
the left and the women's on the right, the aisle up the middle from the
door to the pulpit. By the door on the right the constable's table: the
town chest, the watch staff, a lantern, his papers. Limewashed plaster
between oak timbers; bare, cold, plain. No hearth: meetinghouses were not
heated.

The pieces stand exactly where interior_rooms.gd's entry says (rects, sort
lines), and --check holds the two together; the engine's floor plan
(engine/sim/roomlayout/layouts.json) puts its squares, stations and the
keeper's place against the same rects.
"""

import argparse
import json
import math
import os
import random
import re
import sys

import common as C
from common import ramp
import inn as INN       # its check, its sheet builder: the same shapes, this room's ROOMS

C.set_density(2)

MEETING_HOUSE_KEY = "019d9dd0-27db-728f-843a-5c9276b340d1"

W, H = 176, 160          # 11 x 10 squares: the building's footprint
WALL = 56                # the back wall's foot
GALLERY_W = 54           # how far each gallery runs along the back wall from its side
GH = 30                  # the galleries' decks over the floor
BENCH_H = 14             # a bench's rect height

# ---------------------------------------------------------------- palettes
# Old oak gone dark with years of hands and smoke from the foot-stoves: the
# pulpit, the pews, the benches.
PEW = ["1c130c", "2c1e12", "3e2a1a", "523822", "68482c", "7e5a38", "966e46"]
# The great Bible's calf and the cushion's faded crimson.
CALF = ["1a120c", "2c1e14", "40301e"]
CUSHION = ["3a1414", "56201c", "722e24", "8c4030"]
# The hourglass's sand.
SAND = ["8a7448", "b09860", "d0ba80"]

# The grey-brown wool of a cloak left on a gallery rail.
WOOL = ["2a2622", "3c3630", "4e463e", "625a4e", "766c5e", "8c8070", "a29482"]

ROOM_PALETTE = C.ROOM_PALETTE + PEW + CALF + CUSHION + SAND + WOOL + C.PEWTER + C.IRON
# The pieces are oak, iron, pewter, linen and brass only: the kit's piece
# palette has greens a dark bench would snap to.
PIECE_PALETTE = PEW + CALF + CUSHION + SAND + C.OAK + C.LINEN + C.IRON + C.PEWTER + C.SOOT


# ---------------------------------------------------------------- the room sheet

def roof_frame(room, rnd):
    """The frame overhead: the plate along the top, a heavy tie beam across
    the room on curved braces down to the posts, the dark of the roof boards
    above it: a ship's hull turned over."""
    room.rect(0, 0, W, 3, ramp(C.SOOT, 0.6))
    for x in range(0, W, 9):
        room.rect(x, 0, x + 0.5, 3, ramp(C.TIMBER, 0.12))
    C.timber(room, 0, 2.6, W, 8.4, 0.34, rnd)
    # The knees: solid oak brackets from the beam's underside down to a
    # post, their faces hollowed in a quarter round, each its own size; the
    # hollow face catches the light, the edges are dark.
    for px, side in ((4, 1), (W - 4, -1), (W / 2 - 7, -1), (W / 2 + 7, 1)):
        r = rnd.uniform(15.0, 18.0)
        arc = [(px + side * r - side * r * math.sin(math.pi / 2 * k / 16), 8.2 + r - r * math.cos(math.pi / 2 * k / 16))
               for k in range(17)]
        room.poly([(px, 8.2)] + arc, ramp(C.TIMBER, 0.3))
        face = [(x + side * 0.9 * math.sin(math.pi / 2 * k / 16), y - 0.9 * math.cos(math.pi / 2 * k / 16))
                for k, (x, y) in enumerate(arc)]
        room.line(face, ramp(C.TIMBER, 0.62), 0.9)
        room.line(arc, ramp(C.TIMBER, 0.08), 0.5)
        room.line([(px + side * 0.4, 8.6), (px + side * 0.4, 8.2 + r)], ramp(C.TIMBER, 0.14), 0.4)
        # A peg head where it is tenoned into the post.
        room.ellipse(px + side * 2.2 - 0.5, 8.2 + r * 0.55, px + side * 2.2 + 0.5, 8.2 + r * 0.55 + 1.0, ramp(C.TIMBER, 0.08))


def gallery(room, x0, x1, posts, rnd, things=("hat", "cloak")):
    """A gallery where it meets the back wall, seen head-on: its deck GH over
    the floor on a girt carried by posts down to the floor, the turned
    balustrade along its front, its rails sagging a little, no two balusters
    quite alike; what people left on its rail (things: "hat", "cloak",
    "book"); its shadow on the wall under it."""
    deck = WALL - GH
    sag = rnd.uniform(0.4, 0.8)

    def dip(x):
        return sag * math.sin(math.pi * (x - x0) / (x1 - x0))
    # The shadow under the deck on the wall.
    room.rect(x0, deck + 2, x1, deck + 6, ramp(C.PLASTER, 0.3))
    room.rect(x0, deck + 6, x1, deck + 9, ramp(C.PLASTER, 0.45))
    # The girt across the posts, the deck's edge on it, sagging between
    # them.
    C.timber(room, x0, deck - 1, x1, deck + 2.6, 0.38, rnd)
    room.poly([(x0 + (x1 - x0) * k / 10, deck + 2.6 + dip(x0 + (x1 - x0) * k / 10)) for k in range(11)]
              + [(x1, deck + 2.6), (x0, deck + 2.6)], ramp(C.TIMBER, 0.24))
    # The bottom rail on the deck.
    room.poly([(x0 + (x1 - x0) * k / 10, deck - 2.4 + dip(x0 + (x1 - x0) * k / 10) * 0.6) for k in range(11)]
              + [(x1, deck - 1), (x0, deck - 1)], ramp(PEW, 0.4))
    # The balusters, each its own width, lean, swell and shade.
    bx = x0 + 1.4
    while bx < x1 - 1.4:
        bw = rnd.uniform(1.0, 1.5)
        top = deck - 8.6 + dip(bx) * 0.8
        foot = deck - 2.4 + dip(bx) * 0.6
        lean = rnd.uniform(-0.25, 0.25)
        t = 0.42 + rnd.uniform(-0.06, 0.06) + (0.16 if rnd.random() < 0.08 else 0.0)
        room.poly([(bx, foot), (bx + bw, foot), (bx + bw + lean, top), (bx + lean, top)], ramp(PEW, t))
        sw = rnd.uniform(4.2, 5.6)
        room.ellipse(bx - 0.35 + lean * 0.5, top + sw - 1.0, bx + bw + 0.35 + lean * 0.5, top + sw + 1.0, ramp(PEW, t + 0.08))
        room.line([(bx + 0.2, foot), (bx + 0.2 + lean, top)], ramp(PEW, t + 0.24), 0.3)
        bx += bw + rnd.uniform(1.5, 2.1)
    # The cap rail, sagging, lit on top.
    cap = [(x0 + (x1 - x0) * k / 10, deck - 10.4 + dip(x0 + (x1 - x0) * k / 10) + rnd.uniform(-0.12, 0.12)) for k in range(11)]
    room.poly(cap + [(x, y + 1.8) for x, y in cap[::-1]], ramp(PEW, 0.54))
    room.line(cap, ramp(PEW, 0.8), 0.5)
    if "hat" in things:
        # A black felt hat set on the cap: its brim, its crown, a band.
        hx = x0 + (x1 - x0) * (rnd.uniform(0.2, 0.3) if "cloak" in things else rnd.uniform(0.66, 0.74))
        hy = deck - 10.4 + dip(hx)
        room.ellipse(hx - 3.6, hy - 1.6, hx + 3.6, hy + 0.6, ramp(C.SOOT, 0.7))
        room.ellipse(hx - 3.2, hy - 1.4, hx + 3.2, hy - 0.2, ramp(C.SOOT, 0.35))
        room.poly([(hx - 2.2, hy - 0.8), (hx + 2.2, hy - 0.8), (hx + 1.8, hy - 4.6), (hx - 1.8, hy - 4.6)], ramp(C.SOOT, 0.45))
        room.ellipse(hx - 1.8, hy - 5.4, hx + 1.8, hy - 3.8, ramp(C.SOOT, 0.6))
        room.rect(hx - 2.1, hy - 1.8, hx + 2.1, hy - 1.2, ramp(WOOL, 0.55))
        room.line([(hx - 1.6, hy - 4.4), (hx - 1.2, hy - 1.0)], ramp(C.SOOT, 0.85), 0.3)
    if "cloak" in things:
        # A cloak hung over the rail: a roll over the cap, the wool falling wide
        # in front of the balusters in three folds to an uneven hem, each fold
        # lit on its left, the edges caught by the light.
        cx = x0 + (x1 - x0) * rnd.uniform(0.62, 0.7)
        cy = deck - 10.4 + dip(cx)
        room.ellipse(cx - 5.4, cy - 2.0, cx + 5.4, cy + 1.8, ramp(WOOL, 0.66))
        hem = [(cx - 5.6, cy + 8.4), (cx - 3.6, cy + 9.4), (cx - 1.4, cy + 8.6), (cx + 0.8, cy + 9.8), (cx + 3.0, cy + 8.8), (cx + 5.6, cy + 9.6)]
        room.poly([(cx - 5.4, cy + 0.4), (cx + 5.4, cy + 0.4)] + hem[::-1], ramp(WOOL, 0.5))
        for f0, f1 in ((cx - 5.4, cx - 2.0), (cx - 1.6, cx + 1.8), (cx + 2.2, cx + 5.4)):
            room.poly([(f0, cy + 1.0), (f0 + 1.2, cy + 1.0), (f0 + 1.0, cy + 8.6), (f0 - 0.2, cy + 8.8)], ramp(WOOL, 0.8))
            room.line([(f1 - 0.4, cy + 1.2), (f1 - 0.6, cy + 8.6)], ramp(WOOL, 0.18), 0.5)
        room.line([(cx - 5.4, cy - 0.8), (cx + 5.2, cy - 1.4)], ramp(WOOL, 0.95), 0.5)
        room.line(hem, ramp(WOOL, 0.25), 0.4)
    if "book" in things:
        # A psalm book left shut on the cap, its calf worn at the corners.
        kx = x0 + (x1 - x0) * rnd.uniform(0.25, 0.32)
        ky = deck - 10.4 + dip(kx)
        room.rect(kx - 2.6, ky - 1.8, kx + 2.6, ky + 0.2, ramp(CALF, 0.5))
        room.rect(kx - 2.6, ky - 1.8, kx + 2.6, ky - 1.3, ramp(CALF, 0.9))
        room.rect(kx - 2.2, ky - 0.4, kx + 2.4, ky + 0.2, ramp(C.LINEN, 0.7))
    # The posts down to the floor, a brace up to the girt from each.
    for px in posts:
        C.timber(room, px - 1.8, deck + 2, px + 1.8, WALL, 0.36, rnd)
        for side in (-1, 1):
            room.line([(px + side * 1.8, deck + 8), (px + side * 6.4, deck + 2.4)], ramp(C.TIMBER, 0.3), 0.9)
        room.shadow(px - 1, WALL - 1, px + 6, WALL + 2.4, 170)


def pulpit(room, rnd):
    """The high pulpit in the middle of the back wall: a panelled oak box on
    a boxed stem, its backboard up the wall to the sounding board hung over
    it from the beam by an iron rod; on its book board a crimson cushion, the
    great Bible open on it and the hourglass by it; the stair climbing to it
    from the left, its rail and turned balusters."""
    cx = W / 2
    # The backboard.
    C.timber(room, cx - 7, 12, cx + 7, 40, 0.4, rnd)
    room.rect(cx - 5, 15, cx + 5, 37, ramp(PEW, 0.3))
    room.rect(cx - 5, 15, cx + 5, 15.6, ramp(PEW, 0.12))
    room.rect(cx - 5, 15, cx - 4.4, 37, ramp(PEW, 0.12))
    # The sounding board: a six-sided canopy seen a little from below, its
    # cornice moulded, a pendant drop at its middle; the rod up to the beam.
    room.rect(cx - 0.4, 8.4, cx + 0.4, 11, ramp(C.IRON, 0.35))
    room.poly([(cx - 18, 10.4), (cx + 18, 10.4), (cx + 15, 15.0), (cx - 15, 15.0)], ramp(PEW, 0.44))
    room.rect(cx - 18.8, 9.4, cx + 18.8, 11.0, ramp(PEW, 0.7))
    room.rect(cx - 18.8, 9.4, cx + 18.8, 9.9, ramp(PEW, 0.88))
    room.rect(cx - 15, 15.0, cx + 15, 16.0, ramp(PEW, 0.16))
    for k in range(9):
        dx = -14 + k * 3.5
        room.rect(cx + dx - 0.5, 11.4, cx + dx + 0.5, 14.6, ramp(PEW, 0.26))
    room.poly([(cx - 1.6, 15.8), (cx + 1.6, 15.8), (cx, 19.6)], ramp(PEW, 0.5))
    # The stem under the box, and its base on the floor.
    room.rect(cx - 5, 41, cx + 5, WALL - 1, ramp(PEW, 0.36))
    room.rect(cx - 5, 41, cx - 4, WALL - 1, ramp(PEW, 0.56))
    room.rect(cx + 4, 41, cx + 5, WALL - 1, ramp(PEW, 0.16))
    room.rect(cx - 7, WALL - 3, cx + 7, WALL, ramp(PEW, 0.3))
    room.rect(cx - 7, WALL - 3, cx + 7, WALL - 2.4, ramp(PEW, 0.56))
    # The stair, climbing from the floor at the left to the box's side.
    s0x, s0y, s1x, s1y = cx - 34, WALL, cx - 13, 33
    steps = 8
    for k in range(steps):
        t0, t1 = k / steps, (k + 1) / steps
        xa, xb = s0x + (s1x - s0x) * t0, s0x + (s1x - s0x) * t1
        ya = s0y + (s1y - s0y) * t0
        room.rect(xa, ya - (s0y - s1y) / steps, xb + 2.0, ya, ramp(PEW, 0.4))
        room.rect(xa, ya - (s0y - s1y) / steps, xb + 2.0, ya - (s0y - s1y) / steps + 0.6, ramp(PEW, 0.66))
    # Its rail: a handrail from a newel at the foot to the box, balusters
    # under it.
    rail = [(s0x + 1.2, s0y - 12), (s1x + 1.5, s1y - 10)]
    for k in range(steps):
        t = (k + 0.5) / steps
        bx = s0x + 1.2 + (s1x - s0x) * t
        by = s0y + (s1y - s0y) * t
        ry = rail[0][1] + (rail[1][1] - rail[0][1]) * t
        room.rect(bx - 0.6, ry, bx + 0.6, by - 1.2, ramp(PEW, 0.6))
        room.rect(bx - 0.6, ry, bx - 0.2, by - 1.2, ramp(PEW, 0.84))
        room.rect(bx + 0.6, ry + 0.4, bx + 0.9, by - 1.2, ramp(PEW, 0.14))
        room.ellipse(bx - 0.9, (ry + by) / 2 - 0.8, bx + 0.9, (ry + by) / 2 + 0.8, ramp(PEW, 0.66))
    room.rect(s0x - 0.4, s0y - 13.5, s0x + 2.8, s0y - 1, ramp(PEW, 0.5))
    room.rect(s0x - 0.4, s0y - 13.5, s0x + 0.4, s0y - 1, ramp(PEW, 0.78))
    room.rect(s0x - 0.9, s0y - 15.4, s0x + 3.3, s0y - 13.2, ramp(PEW, 0.7))
    room.ellipse(s0x - 0.2, s0y - 17.2, s0x + 2.6, s0y - 15.0, ramp(PEW, 0.62))
    room.line(rail, ramp(PEW, 0.62), 1.1)
    room.line([(rail[0][0], rail[0][1] - 0.4), (rail[1][0], rail[1][1] - 0.4)], ramp(PEW, 0.82), 0.3)
    # The box: three fielded panels on its front, a moulded rail round its
    # top, the book board.
    room.rect(cx - 13, 24, cx + 13, 42, ramp(PEW, 0.46))
    room.rect(cx - 13, 24, cx - 12, 42, ramp(PEW, 0.7))
    room.rect(cx + 12, 24, cx + 13, 42, ramp(PEW, 0.2))
    for k in range(3):
        px0 = cx - 11 + k * 7.6
        room.rect(px0, 27.5, px0 + 6.0, 39.5, ramp(PEW, 0.36))
        room.rect(px0 + 1.0, 28.5, px0 + 5.0, 38.5, ramp(PEW, 0.52))
        room.rect(px0 + 1.0, 28.5, px0 + 5.0, 29.0, ramp(PEW, 0.7))
    room.rect(cx - 14, 22.6, cx + 14, 25.0, ramp(PEW, 0.56))
    room.rect(cx - 14, 22.6, cx + 14, 23.2, ramp(PEW, 0.8))
    room.rect(cx - 13, 41.2, cx + 13, 42.4, ramp(PEW, 0.22))
    # The cushion hanging over the board's front, the Bible open on it.
    room.rect(cx - 7, 21.0, cx + 7, 25.8, ramp(CUSHION, 0.5))
    room.rect(cx - 7, 21.0, cx + 7, 21.8, ramp(CUSHION, 0.85))
    for tx in (cx - 7, cx + 6):
        room.rect(tx, 25.8, tx + 1, 27.2, ramp(CUSHION, 0.3))
    # The great Bible open on the cushion: calf boards under two page
    # blocks rising to the gutter, lines of print.
    room.poly([(cx - 9, 21.6), (cx + 9, 21.6), (cx + 8.4, 20.4), (cx - 8.4, 20.4)], ramp(CALF, 0.6))
    for sgn in (-1, 1):
        edge = cx + sgn * 8.2
        room.poly([(cx, 21.0), (edge, 20.6), (edge, 16.6), (cx + sgn * 4, 16.2), (cx, 17.2)], ramp(C.LINEN, 0.86 if sgn < 0 else 0.74))
        for k in range(4):
            y = 17.6 + k * 0.85
            room.line([(cx + sgn * 1.2, y + 0.3), (cx + sgn * 7.0, y)], ramp(C.LINEN, 0.38), 0.25)
    room.line([(cx, 17.2), (cx, 21.0)], ramp(C.LINEN, 0.22), 0.4)
    room.line([(cx + 2.6, 17.0), (cx + 3.4, 23.4)], ramp(CUSHION, 0.8), 0.3)
    # The hourglass at the board's right end, in a turned frame, its sand
    # mostly run through.
    hx, h0, h1 = cx + 12, 15.6, 22.4
    hm = (h0 + h1) / 2
    room.rect(hx - 2.4, h0, hx + 2.4, h0 + 1.0, ramp(PEW, 0.62))
    room.rect(hx - 2.4, h1 - 1.0, hx + 2.4, h1, ramp(PEW, 0.5))
    room.poly([(hx - 1.7, h0 + 1.0), (hx + 1.7, h0 + 1.0), (hx + 0.3, hm), (hx - 0.3, hm)], ramp(C.GLASS, 0.8))
    room.poly([(hx - 0.3, hm), (hx + 0.3, hm), (hx + 1.7, h1 - 1.0), (hx - 1.7, h1 - 1.0)], ramp(C.GLASS, 0.8))
    room.poly([(hx - 0.7, h0 + 2.2), (hx + 0.7, h0 + 2.2), (hx + 0.3, hm), (hx - 0.3, hm)], ramp(SAND, 0.8))
    room.poly([(hx - 1.2, hm + 1.4), (hx + 1.2, hm + 1.4), (hx + 1.7, h1 - 1.0), (hx - 1.7, h1 - 1.0)], ramp(SAND, 0.55))
    room.line([(hx, hm), (hx, hm + 1.4)], ramp(SAND, 0.9), 0.2)
    for px in (hx - 2.2, hx + 1.6):
        room.rect(px, h0 + 1.0, px + 0.6, h1 - 1.0, ramp(PEW, 0.46))


def notices(room, x, y):
    """A paper nailed by the stair foot, the rules for seating; another
    older, curled: what is read out on the Sabbath is posted too."""
    room.poly([(x, y), (x + 5.4, y + 0.3), (x + 5.2, y + 7.4), (x - 0.2, y + 7.0)], ramp(C.LINEN, 0.72))
    for k in range(5):
        room.rect(x + 0.9, y + 1.4 + k * 1.2, x + 4.2 - (k % 2), y + 1.7 + k * 1.2, ramp(C.LINEN, 0.3))
    room.rect(x + 2.4, y + 0.2, x + 2.9, y + 0.7, ramp(C.IRON, 0.4))


# The ways people go (wear): up the aisle from the door to the deacons'
# pew, along the cross aisle, and to the constable's table.
PATHS = [[(88, 152), (88, 120), (88, 86)], [(28, 84), (88, 84), (148, 84)], [(88, 150), (112, 140), (132, 128)]]


def meeting_room(seed=1304):
    """The meetinghouse, 176 x 160: the back wall (to WALL) with the pulpit
    and the frame; the galleries down both sides; the floor; the door in the
    near wall at the bottom."""
    rnd = random.Random(seed)
    room = C.Room(W, H)
    # The floor laid in bands of boards of their own widths, as a floor this
    # size was laid from what the sawpit gave, so the courses do not run as
    # one grid.
    for y0, y1, board in ((WALL, 78, 9.6), (78, 101, 7.0), (101, 126, 8.8), (126, H, 6.6)):
        C.floorboards(room, 0, y0, W, y1, rnd, board=board)
    for path in PATHS:
        for (ax, ay), (bx, by) in zip(path, path[1:]):
            n = int(math.hypot(bx - ax, by - ay) / 14)
            for k in range(n + 1):
                t = k / max(1, n)
                C.wear(room, ax + (bx - ax) * t, ay + (by - ay) * t, 10, 6, 18)
    C.way_wear(room, C.NEAR_DOORS[MEETING_HOUSE_KEY], H - 4, -1, seed + 1)
    # The back wall: limewash between oak, a post at each corner.
    C.plaster_wall(room, 0, W, 0, WALL - 2, rnd)
    for px in (0, W - 4):
        C.timber(room, px, 0, px + 4, WALL - 2, 0.4, rnd)
    roof_frame(room, rnd)
    # Two tiers of windows each side of the pulpit: the gallery's over its
    # rail, the floor's under its deck.
    for x0 in (18, W - 34):
        C.casement(room, x0, 11, x0 + 16, 22)
        C.casement(room, x0, WALL - GH + 7, x0 + 16, WALL - 6)
        C.light_pool(room, x0, WALL + 1, x0 + 16, WALL + 22, 56)
    gallery(room, 4, GALLERY_W, (12, GALLERY_W - 8), rnd)
    gallery(room, W - GALLERY_W, W - 4, (W - GALLERY_W + 8, W - 12), rnd, ("book", "hat"))
    notices(room, 60, 34)
    pulpit(room, rnd)
    C.wall_foot(room, 0, W, WALL)
    # Cast shadows on the floor: the deacons' pew and the table, the
    # benches, the constable's table.
    room.shadow(64, 66, 118, 74, 200)
    room.shadow(80, 82, 102, 88, 180)
    for (x, y, w, h, _sort), _p in ROOMS[MEETING_HOUSE_KEY]["pieces"]:
        if h == BENCH_H:
            room.shadow(x + 2, y + h - 4, x + w + 4, y + h + 1.5, 170)
    room.shadow(122, 134, 160, 142, 200)
    C.near_wall(room, MEETING_HOUSE_KEY, W, H, rnd, 0.42)
    return C.shrink(room, ROOM_PALETTE)


# ---------------------------------------------------------------- the pieces

def deacons_pew(room, x, y, w, h, rnd):
    """The deacons' pew under the pulpit, facing the room: a panelled back to
    the pulpit's stem, the seat along it, its two ends; the elders sit in it
    facing the congregation."""
    back1, seat0, seat1 = y + 10, y + 12, y + 17
    room.rect(x, y + 2, x + w, back1, ramp(PEW, 0.42))
    room.rect(x, y + 2, x + w, y + 2.8, ramp(PEW, 0.72))
    for k in range(6):
        px0 = x + 2 + k * (w - 4) / 6
        room.rect(px0 + 0.6, y + 3.8, px0 + (w - 4) / 6 - 0.6, back1 - 1, ramp(PEW, 0.52))
        room.rect(px0 + 0.6, y + 3.8, px0 + (w - 4) / 6 - 0.6, y + 4.3, ramp(PEW, 0.7))
    room.rect(x + 1, back1, x + w - 1, seat0, ramp(PEW, 0.22))
    room.rect(x + 1, seat0, x + w - 1, seat1, ramp(PEW, 0.6))
    room.rect(x + 1, seat0, x + w - 1, seat0 + 0.6, ramp(PEW, 0.82))
    room.rect(x + 1, seat1, x + w - 1, seat1 + 1.6, ramp(PEW, 0.3))
    for ex in (x, x + w - 3):
        room.rect(ex, y, ex + 3, y + h - 0.5, ramp(PEW, 0.46 if ex == x else 0.3))
        room.rect(ex, y, ex + 3, y + 0.8, ramp(PEW, 0.74))


def communion_table(room, x, y, w, h, rnd):
    """The communion table before the pew: a plain joined table under a
    white linen cloth hanging in folds over its front, a pewter flagon and
    two cups on it."""
    top0, top1 = y + 4, y + 9
    for lx in (x + 2, x + w - 4.4):
        room.rect(lx, top1 + 2, lx + 2.2, y + h - 0.5, ramp(PEW, 0.36))
        room.rect(lx, top1 + 2, lx + 0.7, y + h - 0.5, ramp(PEW, 0.56))
    room.rect(x + 0.5, top0, x + w - 0.6, top1, ramp(C.LINEN, 0.82))
    room.rect(x + 0.5, top0, x + w - 0.6, top0 + 0.6, ramp(C.LINEN, 0.96))
    hem = [(x + 0.5 + (w - 1.1) * k / 6, top1 + 3.0 + (0.6 if k % 2 else -0.2)) for k in range(7)]
    room.poly([(x + 0.5, top1), (x + w - 0.6, top1)] + hem[::-1], ramp(C.LINEN, 0.6))
    for k in (1, 3, 5):
        fx = x + 0.5 + (w - 1.1) * k / 6
        room.line([(fx, top1 + 0.2), (fx, top1 + 2.8)], ramp(C.LINEN, 0.42), 0.4)
    fx = x + w / 2 - 2.0
    room.rect(fx, y + 0.3, fx + 4.0, top0 + 2.6, ramp(C.PEWTER, 0.62))
    room.rect(fx, y + 0.3, fx + 1.0, top0 + 2.6, ramp(C.PEWTER, 0.9))
    room.rect(fx - 0.4, y + 0.3, fx + 4.4, y + 1.0, ramp(C.PEWTER, 0.78))
    room.rect(fx + 4.0, y + 1.6, fx + 5.2, top0 + 1.2, ramp(C.PEWTER, 0.4))
    for cx in (x + 3.0, x + w - 6.0):
        room.rect(cx, top0 - 0.4, cx + 2.6, top0 + 2.2, ramp(C.PEWTER, 0.7))
        room.rect(cx, top0 - 0.4, cx + 0.8, top0 + 2.2, ramp(C.PEWTER, 0.92))
        room.rect(cx + 0.8, top0 + 2.2, cx + 1.8, top0 + 3.0, ramp(C.PEWTER, 0.42))

def bench(room, x, y, w, h, rnd):
    """A plain backless bench, a form: a thick plank, its edges not true, on
    two pairs of splayed legs, each bench its own length, shade and legs;
    worn pale and smooth where its two sitters sit and rubbed where their
    heels go, not elsewhere."""
    t = 0.5 + rnd.uniform(-0.07, 0.07)
    a, b = x + rnd.uniform(0, 2.2), x + w - 0.6 - rnd.uniform(0, 2.2)
    top0, top1 = y + 3 + rnd.uniform(-0.3, 0.3), y + 8 + rnd.uniform(-0.3, 0.4)
    sag = rnd.uniform(0.1, 0.5)
    n = 8

    def edge(yy, wob):
        return [(a + (b - a) * k / n, yy + sag * math.sin(math.pi * k / n) + rnd.uniform(-wob, wob)) for k in range(n + 1)]
    back, front = edge(top0, 0.18), edge(top1, 0.22)
    # The legs, splayed, each pair its own way in from the ends.
    for lx in (a + rnd.uniform(2.4, 4.2), b - rnd.uniform(3.4, 5.6)):
        splay = rnd.uniform(0.7, 1.3)
        room.line([(lx, top1), (lx - splay, y + h - 0.8)], ramp(PEW, t - 0.22), 1.2)
        room.line([(lx + 1.8, top1), (lx + 1.8 + splay, y + h - 0.8 - rnd.uniform(0, 0.4))], ramp(PEW, t - 0.28), 1.0)
    room.poly(back + front[::-1], ramp(PEW, t + 0.08))
    room.line(back, ramp(PEW, t + 0.3), 0.5)
    room.poly(front + [(p[0], p[1] + 2.0) for p in front[::-1]], ramp(PEW, t - 0.2))
    # A seam where the plank checked along its length, partway.
    if rnd.random() < 0.6:
        c0 = rnd.uniform(a + 4, (a + b) / 2)
        cy = (top0 + top1) / 2 + rnd.uniform(-0.8, 0.8)
        room.line([(c0, cy), (c0 + rnd.uniform(8, 18), cy + rnd.uniform(-0.3, 0.3))], ramp(PEW, t - 0.16), 0.3)
    # Worn where they sit (the seats are 14 and 42 px along) and rubbed at
    # the front edge under their knees.
    for sx in (x + 14, x + 42):
        sx += rnd.uniform(-1.0, 1.0)
        room.poly([(sx - 7, top0 + 1.4), (sx + 7, top0 + 1.2), (sx + 6, top1 - 0.8), (sx - 6, top1 - 0.6)], ramp(PEW, t + 0.13))
        room.line([(sx - 5, top1 + 0.6), (sx + 5, top1 + 0.5)], ramp(PEW, t))

def constables_table(room, x, y, w, h, rnd):
    """The constable's table by the door: a stout table; on it the town chest,
    oak bound in black iron, straps round it and over its domed lid, iron
    corners, a great hasp and padlock; beside it the warrants under an
    inkhorn with a quill and a lantern at the far end; the black watch staff
    with its brass head leaned against the table's end."""
    top0, top1 = y + 12, y + 17
    for lx in (x + 2, x + w - 7):
        room.rect(lx, top1, lx + 2.4, y + h - 0.5, ramp(C.OAK, 0.32))
        room.rect(lx, top1, lx + 0.8, y + h - 0.5, ramp(C.OAK, 0.52))
    room.rect(x, top0, x + w - 4, top1, ramp(C.OAK, 0.58))
    room.rect(x, top0, x + w - 4, top0 + 0.6, ramp(C.OAK, 0.82))
    room.rect(x, top1, x + w - 4, top1 + 2.0, ramp(C.OAK, 0.3))
    # The chest: its body, the domed lid's front and top, then the iron.
    cx0, cx1 = x + 1.5, x + 17.5
    body0, body1 = top0 - 6.0, top0 + 3.4
    room.rect(cx0, body0, cx1, body1, ramp(C.OAK, 0.44))
    room.rect(cx0, body0, cx0 + 0.8, body1, ramp(C.OAK, 0.64))
    room.rect(cx1 - 0.8, body0, cx1, body1, ramp(C.OAK, 0.24))
    room.ellipse(cx0, body0 - 3.4, cx1, body0 + 1.6, ramp(C.OAK, 0.6))
    room.ellipse(cx0 + 1, body0 - 2.8, cx1 - 3, body0 - 0.6, ramp(C.OAK, 0.74))
    room.rect(cx0, body0 - 0.2, cx1, body0 + 0.6, ramp(C.IRON, 0.25))
    for bx in (cx0 + 2.4, (cx0 + cx1) / 2 - 0.6, cx1 - 3.6):
        room.rect(bx, body0 - 3.0, bx + 1.2, body1, ramp(C.IRON, 0.18))
        room.rect(bx, body0 - 3.0, bx + 0.4, body1, ramp(C.IRON, 0.5))
        for ny in (body0 + 1.4, body1 - 1.6):
            room.rect(bx + 0.3, ny, bx + 0.9, ny + 0.6, ramp(C.IRON, 0.7))
    room.rect(cx0, body1 - 2.0, cx1, body1 - 1.2, ramp(C.IRON, 0.22))
    for kx in (cx0, cx1 - 2.0):
        room.rect(kx, body1 - 2.4, kx + 2.0, body1, ramp(C.IRON, 0.3))
    lx = (cx0 + cx1) / 2
    room.rect(lx - 0.7, body0 - 0.4, lx + 0.7, body0 + 3.8, ramp(C.IRON, 0.4))
    room.ellipse(lx - 1.6, body0 + 3.0, lx + 1.6, body0 + 6.4, ramp(C.IRON, 0.12))
    room.rect(lx - 1.6, body0 + 4.6, lx + 1.6, body0 + 7.0, ramp(C.IRON, 0.42))
    room.rect(lx - 1.6, body0 + 4.6, lx - 0.9, body0 + 7.0, ramp(C.IRON, 0.62))
    room.rect(lx - 0.25, body0 + 5.4, lx + 0.25, body0 + 6.2, ramp(C.SOOT, 0.2))
    # The warrants under the inkhorn, a quill in it.
    px = cx1 + 1.5
    room.poly([(px, top0 + 0.6), (px + 7.4, top0 + 0.3), (px + 8.0, top0 + 4.4), (px + 0.4, top0 + 4.8)], ramp(C.LINEN, 0.8))
    for k in range(3):
        room.rect(px + 1.2, top0 + 1.5 + k * 1.0, px + 6.0 - k, top0 + 1.8 + k * 1.0, ramp(C.LINEN, 0.35))
    room.rect(px + 5.4, top0 + 3.2, px + 6.6, top0 + 4.0, ramp(CUSHION, 0.5))
    room.rect(px + 1.0, top0 - 1.8, px + 3.4, top0 + 1.2, ramp(C.SOOT, 0.6))
    room.line([(px + 2.4, top0 - 1.6), (px + 4.8, top0 - 6.4)], ramp(C.LINEN, 0.9), 0.5)
    # The lantern at the far end.
    ex = x + w - 9
    room.poly([(ex - 1.8, top0 - 6.0), (ex + 1.8, top0 - 6.0), (ex + 0.6, top0 - 7.4), (ex - 0.6, top0 - 7.4)], ramp(C.IRON, 0.3))
    room.rect(ex - 1.8, top0 - 6.0, ex + 1.8, top0 + 0.4, ramp(C.IRON, 0.15))
    room.rect(ex - 1.2, top0 - 5.4, ex + 1.2, top0 - 0.2, ramp(C.LINEN, 0.55))
    room.rect(ex - 0.2, top0 - 5.4, ex + 0.2, top0 - 0.2, ramp(C.IRON, 0.3))
    room.line([(ex, top0 - 7.4), (ex, top0 - 9.2)], ramp(C.IRON, 0.35), 0.4)
    # The watch staff, black, leaned on the table's end, its brass head lit.
    sx = x + w - 2.6
    room.line([(sx - 1.4, y + h - 0.8), (sx + 0.4, y + 4.2)], ramp(C.SOOT, 0.55), 1.4)
    room.line([(sx - 1.6, y + h - 0.8), (sx + 0.1, y + 4.2)], ramp(C.SOOT, 0.9), 0.3)
    room.rect(sx - 0.9, y + 0.6, sx + 1.7, y + 4.4, ramp(SAND, 0.4))
    room.rect(sx - 0.9, y + 0.6, sx - 0.1, y + 4.4, ramp(SAND, 0.95))
    room.rect(sx - 1.2, y + 3.6, sx + 2.0, y + 4.4, ramp(SAND, 0.2))

def pieces_sheet():
    rnd = random.Random(1305)
    spec = ROOMS[MEETING_HOUSE_KEY]
    return C.paint_pieces(*spec["size"], [((x, y, w, h), (lambda room, px, py, pw, ph, p=painter: p(room, px, py, pw, ph, rnd)))
                                         for (x, y, w, h, _sort), painter in spec["pieces"]],
                          PIECE_PALETTE, outline=0.45, ring=0.26)


SHEETS = {
    "meeting_house_common": lambda: C.split_daylight(meeting_room)[0],
    "meeting_house_daylight": lambda: C.split_daylight(meeting_room)[1],
    "meeting_house_pieces": pieces_sheet,
}

# The benches, a rect each: (x, row), the men's side on the left (three
# rows) and the women's on the right (two: the constable's table stands in
# the third). A bench's rect is the row's square from 1 below its top; its
# sort line is halfway down it, above its sitters' feet.
LEFT_BENCH = (22, 56)        # x, width
RIGHT_BENCH = (98, 56)
BENCH_ROWS = {"west": (5, 6, 7), "east": (5, 6)}


def benches():
    out = []
    for side, (bx, bw) in (("west", LEFT_BENCH), ("east", RIGHT_BENCH)):
        for row in BENCH_ROWS[side]:
            y = row * 16 + 1
            out.append(((bx, y, bw, BENCH_H, y + 7), bench))
    return out


# The room's geometry, declared once (as inn.py's ROOMS): pieces are
# ((x, y, w, h, sort_y), painter), disjoint, the rects the floor plan was
# laid out against.
ROOMS = {
    MEETING_HOUSE_KEY: {
        "sheets": ("meeting_house_common", "meeting_house_pieces"),
        "daylight": "meeting_house_daylight",
        "size": (W, H),
        "pieces": [
            ((62, 46, 52, 24, 62), deacons_pew),
            ((78, 70, 20, 16, 82), communion_table),
        ] + benches() + [
            ((120, 114, 36, 24, 130), constables_table),
        ],
        "covers": {},
        "anims": [],
    },
}
SIZES = {name: (W * 2, H * 2) for name in SHEETS}


def piece_seats(path=C.ROOMS_GD):
    """The entry's piece_seats in interior_rooms.gd: the station ids, in
    order, from the one line that names them inside this room's entry."""
    text = open(path, encoding="utf-8").read()
    start = text.index('"%s": {' % MEETING_HOUSE_KEY)
    end = text.index("\n    },", start)
    found = re.findall(r'^\s*"piece_seats": \[(.*)\],\s*$', text[start:end], re.M)
    if len(found) != 1:
        raise ValueError("the Meeting House entry has %d piece_seats lines, want 1" % len(found))
    return re.findall(r'"([^"]+)"', found[0])


def seat_piece(sid):
    """The piece rect a seat belongs on, (x, y, w, h, sort_y), by its id: a
    deacon on the pew, west_<n>_<k> on the men's side's nth bench, east_<n>_<k>
    on the women's side's nth bench (n counts rows from row 5); None for an
    id that names no seat of this room."""
    if sid in ("deacon_west", "deacon_east"):
        return next(r for r, p in ROOMS[MEETING_HOUSE_KEY]["pieces"] if p is deacons_pew)
    m = re.fullmatch(r"(west|east)_(\d+)_\d+", sid)
    if not m or int(m.group(2)) - 1 >= len(BENCH_ROWS[m.group(1)]):
        return None
    bx, bw = LEFT_BENCH if m.group(1) == "west" else RIGHT_BENCH
    y = BENCH_ROWS[m.group(1)][int(m.group(2)) - 1] * 16 + 1
    return (bx, y, bw, BENCH_H, y + 7)


def check_seats(plan=None, seats=None, quiet=False):
    """The engine's seat stations and the client's piece_seats name exactly
    the same seats, none twice on either side (a typo on either side would
    leave a bench seat drawn as a chair seat, or a listed seat that is no
    station); and each seat's feet stand on its own pew or bench
    (seat_piece), below that piece's sort line, so the sitter is drawn on
    it."""
    if plan is None:
        rooms = json.load(open(os.path.join(C.ROOT, "engine", "sim", "roomlayout", "layouts.json"), encoding="utf-8"))["rooms"]
        plan = next(r for r in rooms if r.get("structure_id") == MEETING_HOUSE_KEY and not r.get("rooms"))
    seats = piece_seats() if seats is None else seats
    ok = True

    def fail(msg):
        if not quiet:
            print("meeting_house: " + msg)
    raw = [st for st in plan["stations"] if st.get("kind") == "seat"]
    stations = {st["id"]: st for st in raw}
    if len(stations) != len(raw) or len(seats) != len(set(seats)):
        fail("a seat id is named twice (plan %d for %d ids, piece_seats %d for %d)" % (len(raw), len(stations), len(seats), len(set(seats))))
        ok = False
    if sorted(stations) != sorted(set(seats)):
        fail("the plan's seats %s and the entry's piece_seats %s differ" % (sorted(stations), sorted(seats)))
        ok = False
    rects = [r for r, _p in ROOMS[MEETING_HOUSE_KEY]["pieces"]]
    for sid, st in stations.items():
        fx, fy = st["at"]
        r = seat_piece(sid)
        if r is None or r not in rects:
            fail("seat %s has no pew or bench of its own" % sid)
            ok = False
            continue
        x, y, w, h, sort = r
        if not (x <= fx < x + w and y <= fy < y + h and sort < fy):
            fail("seat %s's feet %s are not on its own piece %s below its sort line" % (sid, st["at"], r))
            ok = False
    return ok


def check(out_dir):
    """inn.py's check over this room: a fresh paint, the sizes, the entry in
    interior_rooms.gd, no stroke outside a rect; and the seats (check_seats),
    after a self-test that a renamed seat on either side is caught."""
    saved = INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES
    INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = SHEETS, ROOMS, SIZES, {}
    try:
        ok = INN.check(out_dir)
    finally:
        INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = saved
    # The self-test: a renamed seat, a missing one, a seat id twice in the
    # plan, and a seat moved onto another bench must each fail the check.
    seats = piece_seats()
    rooms = json.load(open(os.path.join(C.ROOT, "engine", "sim", "roomlayout", "layouts.json"), encoding="utf-8"))["rooms"]
    plan = next(r for r in rooms if r.get("structure_id") == MEETING_HOUSE_KEY and not r.get("rooms"))
    twice = dict(plan, stations=plan["stations"] + [next(st for st in plan["stations"] if st["id"] == "west_1_1")])
    moved = dict(plan, stations=[dict(st, at=[36, 92]) if st["id"] == "east_1_1" else st for st in plan["stations"]])
    for name, kw in (("a renamed seat", dict(seats=[s + "x" if i == 3 else s for i, s in enumerate(seats)])),
                     ("a missing seat", dict(seats=seats[:-1])), ("a seat id twice in the plan", dict(plan=twice)),
                     ("a seat moved onto the other side's bench", dict(plan=moved))):
        if check_seats(quiet=True, **kw):
            print("meeting_house: check_seats did not catch %s" % name)
            ok = False
    return check_seats() and ok


def main():
    parser = argparse.ArgumentParser(description="Paint the inside of salem's Meeting House.")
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
