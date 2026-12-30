"""Paints the inside of the Meeting House, Constable Gideon Marsh's post
(LLM-1304). Every pixel is drawn here, no pack art.

    python tools/interior-art/meeting_house.py
    python tools/interior-art/meeting_house.py --out DIR   # elsewhere (prototypes)
    python tools/interior-art/meeting_house.py --check     # a fresh paint, sizes, rects

Writes to client/assets/interiors/:
  meeting_house_common.png, meeting_house_pieces.png, meeting_house_daylight.png
                                          the meetinghouse (its own structure
                                          id in interior_rooms.gd)
  meeting_house_fire.png                  the fire's layers (common.fire_strip)
  court_door.png, court_papers.png,
  court_stair_rail.png                    the Magistrate's (LLM-1326): his
                                          door shut, half open and open; the
                                          pulpit's front with the court's
                                          papers in the Bible's place
all at density 2. See common.py for the view, the sheets and the kit.

The one great room of a Puritan meetinghouse of the 1680s, after the Old
Ship meetinghouse at Hingham (1681), as the building outside is
(tools/structure-art/meeting_house.py). Seen from the door in the middle of
the long front wall, as the building has it: across the room on the back
wall the pulpit, its sounding board hung over it under the frame, its
stair climbing up from the left, a great Bible on its cushion and the
hourglass by it; under it the deacons' settle facing the room, the communion
table before it; under the left gallery the low door the Magistrate comes
in by (LLM-1326). Overhead the frame of the roof, a heavy tie beam on curved
braces like a ship's hull turned over. Galleries on posts down both sides,
their benches above. On the floor plain benches in rows, the men's side on
the left and the women's on the right, the aisle up the middle from the
door to the pulpit. Under the right gallery a brick fireplace (LLM-1580), its
flue gathered over to a stack beside the gallery's window. By the door on the right the constable's table: the
town chest, the watch staff, a lantern, his papers. Limewashed plaster
between oak timbers; bare and plain. Most meetinghouses had no fire; the town
has put one in here, for those who sit in court in winter.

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

from PIL import Image, ImageDraw

import common as C
from common import ramp
import homes_kit as K    # the brick hearth
import inn as INN       # its check, its sheet builder: the same shapes, this room's ROOMS

C.set_density(2)

MEETING_HOUSE_KEY = "019d9dd0-27db-728f-843a-5c9276b340d1"

W, H = 176, 160          # 11 x 10 squares: the building's footprint
WALL = 72                # the back wall's foot: each of its two storeys taller than a person (32)
GALLERY_W = 54           # how far each gallery runs along the back wall from its side
GH = 42                  # the galleries' decks over the floor: people walk under them
BENCH_H = 14             # a bench's rect height

# ---------------------------------------------------------------- palettes
# Old oak gone dark with years of hands and smoke from the foot-stoves: the
# pulpit, the pews, the benches.
PEW = ["1c130c", "2c1e12", "3e2a1a", "523822", "68482c", "7e5a38", "966e46"]
# The great Bible's calf and the cushion's faded crimson.
CALF = ["1a120c", "2c1e14", "40301e"]
CUSHION = ["3a1414", "56201c", "722e24", "8c4030"]
# A wax seal.
SEAL = ["5a120e", "8a2018", "b83a2a"]
# The hourglass's sand.
SAND = ["8a7448", "b09860", "d0ba80"]

# The grey-brown wool of a cloak left on a gallery rail.
WOOL = ["2a2622", "3c3630", "4e463e", "625a4e", "766c5e", "8c8070", "a29482"]

ROOM_PALETTE = C.ROOM_PALETTE + PEW + CALF + CUSHION + SAND + WOOL + C.PEWTER + C.IRON
# The pieces are oak, iron, pewter, linen and brass only: the kit's piece
# palette has greens a dark bench would snap to.
PIECE_PALETTE = PEW + CALF + CUSHION + SAND + C.OAK + C.LINEN + C.IRON + C.PEWTER + C.SOOT + SEAL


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


def gallery(room, x0, x1, posts, rnd, things=("hat", "cloak"), under=None):
    """A gallery where it meets the back wall, seen head-on: its deck GH over
    the floor on a girt carried by posts down to the floor, the turned
    balustrade along its front, its rails sagging a little, no two balusters
    quite alike; what people left on its rail (things: "hat", "cloak",
    "book"); its shadow on the wall under it. under() paints what stands against
    the wall under it, behind its posts."""
    deck = WALL - GH
    sag = rnd.uniform(0.7, 1.2)

    def dip(x):
        return sag * math.sin(math.pi * (x - x0) / (x1 - x0))
    # The shadow under the deck on the wall.
    room.rect(x0, deck + 2, x1, deck + 6, ramp(C.PLASTER, 0.3))
    room.rect(x0, deck + 6, x1, deck + 9, ramp(C.PLASTER, 0.45))
    if under is not None:
        under()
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
        bx += bw + rnd.choice((1.3, 1.7, 2.0, 2.6)) + rnd.uniform(-0.15, 0.15)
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
    """The pulpit in the middle of the back wall, what is behind whoever
    stands in it: the panelled backboard up the wall to the sounding board
    hung over it under the beam, the box's dark inside, and the
    stair climbing to it from the left. The box's front (pulpit_front) and the
    stair's rail (stair_rail) are drawn over him."""
    cx = W / 2
    # The backboard: wide enough to frame him, in two tiers: a dark panel
    # behind his pale hair, and under the rail at his shoulders paler ones,
    # rubbed by the gowns of those who stood there, behind his black wool.
    C.timber(room, cx - 12, 12, cx + 12, 58, 0.42, rnd)
    for x0, x1, y0, y1, t in ((cx - 10.4, cx + 10.2, 15, 24.2, 0.3), (cx - 10.4, cx - 0.5, 26.4, 56, 0.86), (cx + 0.5, cx + 10.2, 26.2, 56, 0.8)):
        room.rect(x0, y0, x1, y1, ramp(PEW, t))
        for _ in range(8):
            gx = rnd.uniform(x0 + 0.8, x1 - 0.8)
            gy = rnd.uniform(y0 + 0.5, (y0 + y1) / 2)
            room.rect(gx, gy, gx + 0.25, min(y1, gy + rnd.uniform(3, 9)), ramp(PEW, t + rnd.choice((-0.12, 0.1))))
        room.rect(x0, y0, x1, y0 + 0.6, ramp(PEW, t - 0.3))
        room.rect(x0, y0, x0 + 0.5, y1, ramp(PEW, t - 0.26))
        room.rect(x1 - 0.5, y0, x1, y1, ramp(PEW, t + 0.2))
    # The sounding board: a six-sided canopy seen a little from below, its
    # cornice moulded; its shadow on the backboard.
    room.rect(cx - 12, 12.4, cx + 12, 15.0, ramp(PEW, 0.2))
    room.poly([(cx - 20, 8.8), (cx + 20, 8.8), (cx + 16.6, 12.2), (cx - 16.6, 12.2)], ramp(PEW, 0.44))
    room.poly([(cx - 20.8, 7.9), (cx + 20.8, 7.7), (cx + 20.6, 9.3), (cx - 20.7, 9.5)], ramp(PEW, 0.7))
    room.line([(cx - 20.8, 8.0), (cx + 20.8, 7.8)], ramp(PEW, 0.9), 0.5)
    room.rect(cx - 16.6, 12.2, cx + 16.6, 13.0, ramp(PEW, 0.14))
    for k in range(10):
        dx = -15.4 + k * 3.4 + rnd.uniform(-0.25, 0.25)
        room.rect(cx + dx - 0.5, 9.7, cx + dx + 0.5, 11.9, ramp(PEW, 0.26))
    # The box's inside, and the stem under it: a turned oak post as thick as a
    # man, swelling to the box, on a moulded foot.
    room.rect(cx - 13, 44, cx + 13, 58, ramp(PEW, 0.1))
    room.poly([(cx - 10, 58), (cx + 10, 58), (cx + 6, 62.5), (cx - 6, 62.5)], ramp(PEW, 0.3))
    room.rect(cx - 5.4, 62, cx + 5.4, WALL, ramp(PEW, 0.36))
    room.rect(cx - 5.4, 62, cx - 3.6, WALL, ramp(PEW, 0.6))
    room.rect(cx + 3.6, 62, cx + 5.4, WALL, ramp(PEW, 0.14))
    room.rect(cx - 7.6, WALL - 3.4, cx + 7.6, WALL, ramp(PEW, 0.3))
    room.rect(cx - 7.6, WALL - 3.4, cx + 7.6, WALL - 2.7, ramp(PEW, 0.66))
    # The stair, climbing from the floor at the left to the box's side, its
    # treads worn at the middle.
    (s0x, s0y), (s1x, s1y) = stair_line()
    steps = STAIR_STEPS
    rise = (s0y - s1y) / steps
    for k in range(steps):
        t0, t1 = k / steps, (k + 1) / steps
        xa, xb = s0x + (s1x - s0x) * t0, s0x + (s1x - s0x) * t1
        ya = s0y - rise * k
        room.rect(xa, ya - rise, s1x, ya, ramp(PEW, 0.4 + rnd.uniform(-0.04, 0.04)))
        room.rect(xa, ya - rise, xb + 1.2, ya - rise + 0.8, ramp(PEW, 0.74))
        room.rect(xa + 1.0, ya - rise, xb, ya - rise + 0.5, ramp(PEW, 0.94))
        room.rect(xa, ya - rise + 0.8, xa + 0.5, ya, ramp(PEW, 0.18))
    # The rail's balusters were painted here with this rnd (stair_rail now): the
    # same draws are taken, so what is painted after them stays as it was.
    for _ in range(steps):
        rnd.uniform(0, 1)


# The rail of the pulpit's stair (LLM-1534): rect and sort line, below his feet
# on the stair and above them on the floor.
STAIR_RAIL = (49, 32, 27, 41, 74)
STAIR_STEPS = 8


def stair_line():
    """The foot and the head of the pulpit's stair: (x, y), (x, y)."""
    return (W / 2 - 36, WALL), (W / 2 - 13, 49)


def stair_rail(room, x, y, w, h, rnd):
    """The rail on the near side of the pulpit's stair, its turned balusters and
    its newel post, over whoever climbs behind it."""
    # The stair's line, from the room's to the rect's place on this canvas.
    dx, dy = x - STAIR_RAIL[0], y - STAIR_RAIL[1]
    (s0x, s0y), (s1x, s1y) = ((sx + dx, sy + dy) for sx, sy in stair_line())
    steps = STAIR_STEPS
    rise = (s0y - s1y) / steps
    rail = [(s0x + 1.2, s0y - 14), (s1x + 0.5, s1y - 12.5)]
    for k in range(steps):
        t = (k + 0.5) / steps
        bx = s0x + 1.2 + (s1x - s0x) * t + rnd.uniform(-0.45, 0.45)
        by = s0y - rise * (k + 1)
        ry = rail[0][1] + (rail[1][1] - rail[0][1]) * t
        room.rect(bx - 0.6, ry, bx + 0.6, by + 0.2, ramp(PEW, 0.6))
        room.rect(bx - 0.6, ry, bx - 0.2, by + 0.2, ramp(PEW, 0.84))
        room.rect(bx + 0.6, ry + 0.4, bx + 0.9, by, ramp(PEW, 0.14))
        room.ellipse(bx - 0.9, (ry + by) / 2 - 0.9, bx + 0.9, (ry + by) / 2 + 0.9, ramp(PEW, 0.66))
    room.rect(s0x - 0.4, s0y - 15.5, s0x + 2.8, s0y - 1, ramp(PEW, 0.5))
    room.rect(s0x - 0.4, s0y - 15.5, s0x + 0.4, s0y - 1, ramp(PEW, 0.78))
    room.rect(s0x - 0.9, s0y - 17.2, s0x + 3.3, s0y - 15.0, ramp(PEW, 0.7))
    room.ellipse(s0x - 0.2, s0y - 19.2, s0x + 2.6, s0y - 16.8, ramp(PEW, 0.62))
    room.line(rail, ramp(PEW, 0.62), 1.1)
    room.line([(x, y - 0.4) for x, y in rail], ramp(PEW, 0.82), 0.3)


def bible(room, cx, top, rnd):
    """The great Bible open on the pulpit's cushion."""
    # The Bible lying open on it, seen low across its edge: its boards, the
    # pages swelling to each side of the gutter, a ribbon.
    room.rect(cx - 6.2, top - 1.5, cx + 6.2, top - 0.6, ramp(CALF, 0.6))
    for sgn in (-1, 1):
        room.poly([(cx, top - 1.4), (cx + sgn * 5.8, top - 1.4), (cx + sgn * 5.4, top - 2.8), (cx + sgn * 2.8, top - 3.5), (cx, top - 2.5)],
                  ramp(C.LINEN, 0.98 if sgn < 0 else 0.84))
        room.line([(cx + sgn * 0.8, top - 1.9), (cx + sgn * 5.2, top - 1.9)], ramp(C.LINEN, 0.45), 0.3)
    room.line([(cx, top - 2.6), (cx, top - 1.2)], ramp(C.LINEN, 0.2), 0.5)
    room.line([(cx + 2.2, top - 1.0), (cx + 2.8, top + 2.4)], ramp(CUSHION, 1.0), 0.5)


def court_papers(room, cx, top, rnd):
    """The court's papers on the cushion in the Bible's place: the complaint
    unfolded, a small red seal at its corner, a folded warrant beside it, the
    inkhorn with its quill at the left."""
    room.poly([(cx - 6.4, top + 2.0), (cx + 1.8, top + 1.6), (cx + 1.0, top - 2.3), (cx - 5.6, top - 2.0)], ramp(C.LINEN, 0.96))
    room.line([(cx - 6.4, top + 2.0), (cx + 1.8, top + 1.6)], ramp(C.LINEN, 0.2), 0.5)
    for k in range(3):
        room.line([(cx - 5.0, top - 1.2 + k * 0.95), (cx + 0.4 - (k % 2) * 1.6, top - 1.4 + k * 0.95)], ramp(C.SOOT, 0.9), 0.3)
    room.rect(cx - 0.2, top + 0.6, cx + 1.2, top + 1.9, ramp(SEAL, 0.7))
    room.poly([(cx + 3.2, top + 0.9), (cx + 6.6, top + 0.5), (cx + 6.2, top - 1.5), (cx + 3.0, top - 1.2)], ramp(C.LINEN, 0.72))
    room.line([(cx + 3.2, top + 0.9), (cx + 6.6, top + 0.5)], ramp(C.LINEN, 0.15), 0.5)
    room.line([(cx + 3.1, top - 0.1), (cx + 6.4, top - 0.5)], ramp(C.LINEN, 0.3), 0.35)
    ix = cx - 10.2
    room.rect(ix - 1.3, top - 2.6, ix + 1.3, top + 0.3, ramp(C.IRON, 0.3))
    room.rect(ix - 1.3, top - 2.6, ix - 0.7, top + 0.3, ramp(C.IRON, 0.8))
    room.poly([(ix, top - 2.4), (ix + 0.5, top - 2.4), (ix - 1.4, top - 7.4), (ix - 2.6, top - 6.6)], ramp(C.LINEN, 0.95))
    room.line([(ix + 0.2, top - 2.4), (ix - 2.0, top - 7.2)], ramp(C.LINEN, 0.35), 0.3)


def pulpit_front(room, x, y, w, h, rnd, on_cushion=bible):
    """The front of the pulpit's box, over whoever stands in it: three fielded
    panels, a moulded rail with the book board, on it the crimson cushion with the
    Bible or the court's papers (on_cushion), and the hourglass. Its foot is behind the
    deacons' pew."""
    cx, top = x + w / 2, y + 7.6
    foot = y + h - 3.2
    room.rect(cx - 13, top + 1, cx + 13, foot, ramp(PEW, 0.46))
    room.rect(cx - 13, top + 1, cx - 12, foot, ramp(PEW, 0.7))
    room.rect(cx + 12, top + 1, cx + 13, foot, ramp(PEW, 0.2))
    for k in range(3):
        px0 = cx - 11 + k * 7.6
        room.rect(px0, top + 4.6, px0 + 6.4, foot - 1.2, ramp(PEW, 0.3))
        room.rect(px0 + 0.9, top + 5.5, px0 + 5.5, foot - 2.1, ramp(PEW, 0.54 + rnd.uniform(-0.04, 0.04)))
        room.rect(px0 + 0.9, top + 5.5, px0 + 5.5, top + 6.0, ramp(PEW, 0.76))
        room.rect(px0 + 0.9, top + 5.5, px0 + 1.4, foot - 2.1, ramp(PEW, 0.68))
        room.rect(px0 + 1.8, top + 7.0 + k, px0 + 2.1, foot - 2.6, ramp(PEW, 0.42))
    room.poly([(cx - 14.2, foot - 0.2), (cx + 14.2, foot), (cx + 12.4, y + h - 0.8), (cx - 12.4, y + h - 0.9)], ramp(PEW, 0.54))
    room.line([(cx - 14.2, foot - 0.1), (cx + 14.2, foot + 0.1)], ramp(PEW, 0.84), 0.5)
    room.rect(cx - 12.2, y + h - 1.4, cx + 12.2, y + h - 0.7, ramp(PEW, 0.18))
    # The rail, rubbed pale where hands rest at its two ends.
    room.poly([(cx - 14.2, top + 0.1), (cx + 14.2, top - 0.1), (cx + 14.0, top + 3.0), (cx - 14.0, top + 3.1)], ramp(PEW, 0.58))
    room.rect(cx - 14, top, cx + 14, top + 0.8, ramp(PEW, 0.82))
    room.rect(cx - 14, top + 2.4, cx + 14, top + 3.2, ramp(PEW, 0.2))
    for hx in (cx - 10.6, cx + 8.0):
        room.rect(hx, top, hx + 3.4, top + 0.9, ramp(PEW, 1.0))
    # The cushion hanging over the rail, its fringe, a tassel at each corner.
    room.poly([(cx - 7.4, top - 0.9), (cx + 7.2, top - 1.0), (cx + 7.0, top + 4.2), (cx + 2, top + 4.7), (cx - 3, top + 4.3), (cx - 7.2, top + 4.6)], ramp(CUSHION, 0.5))
    room.rect(cx - 7.2, top - 1.0, cx + 7.0, top, ramp(CUSHION, 0.95))
    for k in range(9):
        fx = cx - 6.8 + k * 1.6
        room.rect(fx, top + 4.2, fx + 0.6, top + 5.2, ramp(SAND, 0.5 if k % 2 else 0.8))
    on_cushion(room, cx, top, rnd)
    # The hourglass at the right end, in a turned frame, its sand mostly run
    # through.
    hx, h0, h1 = cx + 11.4, top - 7.2, top + 0.2
    hm = (h0 + h1) / 2
    room.poly([(hx - 1.8, h0 + 1.0), (hx + 1.8, h0 + 1.0), (hx + 0.4, hm), (hx - 0.4, hm)], ramp(C.PEWTER, 0.95))
    room.poly([(hx - 0.4, hm), (hx + 0.4, hm), (hx + 1.8, h1 - 1.0), (hx - 1.8, h1 - 1.0)], ramp(C.PEWTER, 0.95))
    room.poly([(hx - 0.8, h0 + 2.2), (hx + 0.8, h0 + 2.2), (hx + 0.3, hm), (hx - 0.3, hm)], ramp(SAND, 0.9))
    room.poly([(hx - 1.2, hm + 1.4), (hx + 1.2, hm + 1.4), (hx + 1.7, h1 - 1.0), (hx - 1.7, h1 - 1.0)], ramp(SAND, 0.7))
    room.rect(hx - 2.4, h0, hx + 2.4, h0 + 1.0, ramp(PEW, 0.7))
    room.rect(hx - 2.4, h1 - 1.0, hx + 2.4, h1, ramp(PEW, 0.56))
    for px in (hx - 2.2, hx + 1.6):
        room.rect(px, h0 + 1.0, px + 0.6, h1 - 1.0, ramp(PEW, 0.46))


# The Magistrate's own door (LLM-1326), in the back wall under the left
# gallery, where he comes in and goes out: its opening, room px.
COURT_DOOR = (20, 36, 37, WALL - 1)


def court_door_open(leaf):
    """The doorway alone with the door swung in, leaf of its width still
    showing at its hinges: the dark of the lobby behind it, its floor, the
    leaf's edge to us."""
    x0, y0, x1, y1 = COURT_DOOR
    w, h = x1 - x0, WALL - y0
    rnd = random.Random(1326)
    room = C.Room(w, h)
    room.rect(0, 0, w, h, ramp(C.SOOT, 0.5))
    room.rect(w * 0.55, 2, w, h - 5, ramp(C.TIMBER, 0.02))
    room.poly([(0, h), (w, h), (w, h - 4.2), (0, h - 5.6)], ramp(C.FLOOR, 0.12))
    for k in range(3):
        room.line([(0, h - 4.2 + k * 1.5), (w, h - 3.4 + k * 1.4)], ramp(C.FLOOR, 0.02), 0.3)
    lw = w * leaf
    drop = 2.6 * (1 - leaf)                 # its far edge is farther in: smaller
    room.poly([(0, 0.6), (lw, 0.6 + drop), (lw, h - 1.2 - drop), (0, h - 0.6)], ramp(C.OAK, 0.3))
    n = 3 if leaf > 0.4 else 2
    for k in range(n):
        a, b = lw * k / n, lw * (k + 1) / n
        room.rect(a + 0.2, 1.2 + drop * b / lw, b - 0.2, h - 1.8 - drop * b / lw, ramp(C.OAK, 0.34 + rnd.uniform(-0.05, 0.05)))
    for hy in (4.2, h - 7.4):
        room.line([(0, hy + 0.8), (lw * 0.7, hy + 0.8 + (0.6 if hy < h / 2 else -0.6))], ramp(C.IRON, 0.2), 1.1)
    room.rect(lw - 0.2, 0.6 + drop, lw + 0.9, h - 1.2 - drop, ramp(C.OAK, 0.62))
    room.rect(0, 0, w, 1.2, ramp(C.SOOT, 0.2))
    room.rect(0, h - 1.4, w, h, ramp(C.STONE, 0.62))
    room.rect(0, h - 1.4, w, h - 0.9, ramp(C.STONE, 0.9))
    return C.shrink(room, ROOM_PALETTE)


def court_door_strip():
    """His door shut, as the room's sheet has it, half open and open."""
    x0, y0, x1, _y1 = COURT_DOOR
    d = C.DENSITY
    shut = SHEETS["meeting_house_common"]().crop((x0 * d, y0 * d, x1 * d, WALL * d))
    frames = [shut, court_door_open(0.62), court_door_open(0.24)]
    strip = C.Image.new("RGBA", (shut.width * len(frames), shut.height))
    for k, im in enumerate(frames):
        strip.paste(im, (k * shut.width, 0))
    return strip


def court_papers_piece():
    """The pulpit's front as on a court day (court_papers), cut to its rect:
    but for what lies on the cushion, the same as the piece."""
    x, y, w, h = PULPIT_FRONT[:4]
    d = C.DENSITY
    rnd = random.Random(1305)
    sheet = C.paint_pieces(W, H, [((x, y, w, h), lambda room, px, py, pw, ph: pulpit_front(room, px, py, pw, ph, rnd, court_papers))],
                           PIECE_PALETTE, outline=0.45, ring=0.26)
    return sheet.crop((x * d, y * d, (x + w) * d, (y + h) * d))


def stair_rail_piece():
    """The stair's rail (stair_rail), cut to its rect: a sheet of its own, for its
    rect lies over those of the pulpit's front and the deacons' pew."""
    x, y, w, h = STAIR_RAIL[:4]
    d = C.DENSITY
    rnd = random.Random(1534)
    sheet = C.paint_pieces(W, H, [((x, y, w, h), lambda room, px, py, pw, ph: stair_rail(room, px, py, pw, ph, rnd))],
                           PIECE_PALETTE, outline=0.45, ring=0.26)
    return sheet.crop((x * d, y * d, (x + w) * d, (y + h) * d))


def court_way(room, rnd):
    """The floor between his door and the pulpit stair, rubbed by feet: small
    scuffs along the boards, thick at the sill and at the stair's foot and
    straggling between them, over a few faint uneven patches."""
    dx, sx0 = (COURT_DOOR[0] + COURT_DOOR[2]) / 2, W / 2 - 34
    for cx, n, spread in ((dx, 5, 3.6), (sx0, 3, 3.0), ((dx + sx0) / 2, 2, 5.0)):
        for _ in range(n):
            C.wear(room, cx + rnd.gauss(0, spread), WALL + rnd.triangular(1, 13, 2), rnd.uniform(2.2, 5.5), rnd.uniform(1.2, 3.0), int(rnd.uniform(45, 105)))
    for cx, n, spread in ((dx, 9, 4.2), (sx0, 5, 3.4), ((dx + sx0) / 2, 2, 6.0)):
        for _ in range(n):
            dy = rnd.triangular(0.6, 14.0, 1.0)
            sx = cx + rnd.gauss(0, spread * (0.8 + dy * 0.05)) + dy * 0.25
            room.rect(sx, WALL + dy, sx + rnd.uniform(0.6, 2.6), WALL + dy + 0.35, ramp(C.FLOOR, rnd.uniform(0.6, 0.8)))


def court_door(room, rnd):
    """A low plank door in an oak casing, older than the wall's limewash and
    rubbed pale about the latch; strap hinges on the left, a worn stone step
    under it."""
    x0, y0, x1, y1 = COURT_DOOR
    room.rect(x0 - 3, y0 - 1, x1 + 3.4, y1, ramp(C.PLASTER, 0.3))
    C.timber(room, x0 - 2.4, y0 - 2.0, x0, y1, 0.5, rnd)
    C.timber(room, x1, y0 - 2.0, x1 + 2.4, y1, 0.42, rnd)
    C.timber(room, x0 - 3.2, y0 - 2.6, x1 + 3.2, y0 + 0.4, 0.54, rnd)
    edges = [x0, x0 + 4.6, x0 + 8.4, x0 + 12.9, x1]
    for a, b in zip(edges, edges[1:]):
        t = 0.42 + rnd.uniform(-0.07, 0.07)
        room.rect(a, y0, b, y1, ramp(C.OAK, t))
        room.rect(a, y0, a + 0.6, y1, ramp(C.OAK, t + 0.2))
        room.rect(b - 0.5, y0, b, y1, ramp(C.OAK, 0.1))
        for _ in range(3):
            gx, gy = rnd.uniform(a + 0.9, b - 0.9), rnd.uniform(y0 + 1, y1 - 9)
            room.rect(gx, gy, gx + 0.25, gy + rnd.uniform(3, 9), ramp(C.OAK, t + rnd.choice((-0.14, 0.12))))
    room.rect(x0, y0, x1, y0 + 1.3, ramp(C.SOOT, 0.5))
    room.rect(x0, y0, x0 + 0.8, y1, ramp(C.SOOT, 0.6))
    for hy in (y0 + 4.2, y1 - 6.4):
        room.poly([(x0, hy), (x0 + 11.4, hy + 0.5), (x0 + 11.4, hy + 1.5), (x0, hy + 2.0)], ramp(C.IRON, 0.14))
        room.line([(x0, hy + 0.2), (x0 + 11, hy + 0.6)], ramp(C.IRON, 0.62), 0.4)
        room.ellipse(x0 + 10.2, hy - 0.2, x0 + 13.0, hy + 2.3, ramp(C.IRON, 0.16))
    lx, ly = x1 - 2.6, y0 + 18
    for _ in range(16):
        px, py = lx + rnd.gauss(-0.6, 1.1), ly + rnd.gauss(0.8, 2.2)
        room.rect(px, py, px + 0.5, py + rnd.uniform(0.8, 2.4), ramp(C.OAK, rnd.uniform(0.54, 0.68)))
    room.rect(lx - 0.7, ly - 2.0, lx + 0.7, ly + 2.4, ramp(C.IRON, 0.2))
    room.rect(lx - 1.8, ly - 0.3, lx + 1.3, ly + 0.5, ramp(C.IRON, 0.8))
    # Scuffed low down by boots.
    for _ in range(3):
        px = rnd.uniform(x0 + 1.5, x1 - 3)
        room.rect(px, y1 - rnd.uniform(1.6, 4.2), px + rnd.uniform(0.8, 2.2), y1 - rnd.uniform(0.6, 1.4), ramp(C.OAK, rnd.uniform(0.54, 0.64)))


# The fireplace under the right gallery, between its posts (LLM-1580): the breast,
# the mouth the fire burns in, and the stack over the gallery, beside its window.
BREAST = (134, 160)              # x, x
FIRE_BOX = (139, 56, 16, 16)
STACK = (128, 143)               # x, x


def fireplace(room, rnd):
    """The brick breast and hearth, in the shade of the gallery's deck."""
    deck = WALL - GH
    K.brick_hearth(room, *BREAST, deck + 2, WALL, FIRE_BOX, rnd)
    shade = Image.new("L", room.lay.size, 0)
    d = ImageDraw.Draw(shade)
    for y0, y1, a in ((deck + 2, deck + 6, 150), (deck + 6, deck + 9, 80)):
        d.rectangle((BREAST[0] * C.S, y0 * C.S, BREAST[1] * C.S - 1, y1 * C.S - 1), fill=a)
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(C.SOOT[1])), (0, 0), shade)


def stack(room, rnd):
    """The flue's stack up the wall over the gallery to the roof: the same
    brick, lit down its left edge, its shadow on the limewash to its right."""
    x0, x1 = STACK
    y1 = WALL - GH
    room.rect(x1, 8, x1 + 1.6, y1, ramp(C.PLASTER, 0.35))
    room.rect(x0, 8, x1, y1, ramp(K.LIME, 0.4))
    y = y1
    while y > 8.2:
        t0 = max(8.0, y - rnd.uniform(1.8, 2.3))
        x = x0 - rnd.uniform(0.5, 3.5)
        while x < x1:
            bw = rnd.uniform(3.8, 5.0)
            a, b = max(x0, x + 0.25), min(x1, x + bw - 0.25)
            if b - a > 0.5 and y - t0 > 0.6:
                t = 0.5 + rnd.uniform(-0.1, 0.1) - (0.22 if rnd.random() < 0.08 else 0.0)
                room.rect(a, t0 + 0.3, b, y - 0.2, ramp(K.BRICK, t))
                room.rect(a, t0 + 0.3, b, t0 + 0.6, ramp(K.BRICK, t + 0.1))
            x += bw
        y = t0
    room.rect(x0, 8, x0 + 0.6, y1, ramp(K.BRICK, 0.8))
    room.rect(x1 - 0.8, 8, x1, y1, ramp(K.BRICK, 0.2))


def worn_lime(room, rnd):
    """Where the limewash has gone thin on the open wall either side of the
    pulpit: a few large uneven patches a shade off it, no two alike, with no
    hard edge to read as a thing on the wall."""
    for cx, cy, rx, ry in ((66, 24, 7, 4), (63, 44, 5, 3), (113, 27, 8, 5), (121, 63, 7, 3)):
        for t, k in ((0.6, 1.0), (0.54, 0.6)):
            n = 11
            room.poly([(cx + rx * k * rnd.uniform(0.6, 1.1) * math.cos(2 * math.pi * i / n),
                        cy + ry * k * rnd.uniform(0.6, 1.1) * math.sin(2 * math.pi * i / n)) for i in range(n)], ramp(C.PLASTER, t))


def notices(room, x, y):
    """A paper nailed by the pulpit, the rules for seating: what is read out
    on the Sabbath is posted too."""
    room.poly([(x, y), (x + 5.4, y + 0.3), (x + 5.2, y + 7.4), (x - 0.2, y + 7.0)], ramp(C.LINEN, 0.72))
    for k in range(5):
        room.rect(x + 0.9, y + 1.4 + k * 1.2, x + 4.2 - (k % 2), y + 1.7 + k * 1.2, ramp(C.LINEN, 0.3))
    room.rect(x + 2.4, y + 0.2, x + 2.9, y + 0.7, ramp(C.IRON, 0.4))


# The ways people go (wear): up the aisle from the door to the deacons'
# pew, along the cross aisle, and to the constable's table.
PATHS = [[(88, 152), (88, 130), (88, 102)], [(28, 100), (88, 100), (148, 100)], [(88, 152), (112, 148), (132, 143)]]


def meeting_room(seed=1304):
    """The meetinghouse, 176 x 160: the back wall (to WALL) with the pulpit
    and the frame; the galleries down both sides; the floor; the door in the
    near wall at the bottom."""
    rnd = random.Random(seed)
    room = C.Room(W, H)
    # The floor laid in bands of boards of their own widths, as a floor this
    # size was laid from what the sawpit gave, so the courses do not run as
    # one grid.
    for y0, y1, board in ((WALL, 93, 9.6), (93, 115, 7.0), (115, 139, 8.8), (139, H, 6.6)):
        C.floorboards(room, 0, y0, W, y1, rnd, board=board)
    for path in PATHS:
        for (ax, ay), (bx, by) in zip(path, path[1:]):
            n = int(math.hypot(bx - ax, by - ay) / 14)
            for k in range(n + 1):
                t = k / max(1, n)
                C.wear(room, ax + (bx - ax) * t, ay + (by - ay) * t, 10, 6, 18)
    C.way_wear(room, C.NEAR_DOORS[MEETING_HOUSE_KEY], H - 4, -1, seed + 1)
    court_way(room, random.Random(seed + 2))
    # The back wall: limewash between oak, a post at each corner.
    C.plaster_wall(room, 0, W, 0, WALL - 2, rnd)
    for px in (0, W - 4):
        C.timber(room, px, 0, px + 4, WALL - 2, 0.4, rnd)
    worn_lime(room, random.Random(seed + 5))
    roof_frame(room, rnd)
    # A window each side of the pulpit in the gallery, over its
    # rail. Under its deck are the Magistrate's door on the left and the
    # fireplace on the right.
    stack(room, random.Random(seed + 6))
    for x0 in (18, STACK[1] + 3):
        C.casement(room, x0, 11, x0 + 16, 26)
    gallery(room, 4, GALLERY_W, (12, GALLERY_W - 8), rnd)
    gallery(room, W - GALLERY_W, W - 4, (W - GALLERY_W + 8, W - 12), rnd, ("book", "hat"),
            under=lambda: fireplace(room, random.Random(seed + 7)))
    court_door(room, random.Random(seed + 3))
    notices(room, 110, 46)
    pulpit(room, rnd)
    C.wall_foot(room, 0, COURT_DOOR[0], WALL)
    C.wall_foot(room, COURT_DOOR[2], BREAST[0], WALL)
    C.wall_foot(room, BREAST[1], W, WALL)
    room.rect(COURT_DOOR[0], WALL - 1.4, COURT_DOOR[2], WALL + 0.6, ramp(C.STONE, 0.62))
    room.rect(COURT_DOOR[0], WALL - 1.4, COURT_DOOR[2], WALL - 0.9, ramp(C.STONE, 0.9))
    # Cast shadows on the floor: the deacons' pew and the table, the
    # benches, the constable's table.
    room.shadow(68, 82.5, 117, 87, 190)
    room.shadow(80, 98, 102, 104, 180)
    for (x, y, w, h, _sort), _p in ROOMS[MEETING_HOUSE_KEY]["pieces"]:
        if h == BENCH_H:
            room.shadow(x + 2, y + h - 4, x + w + 4, y + h + 1.5, 170)
    room.shadow(122, 149, 160, 157, 200)
    C.near_wall(room, MEETING_HOUSE_KEY, W, H, rnd, 0.42)
    # Only the brick is cut to the brick's colours: elsewhere they would take the
    # place of the oak's and the limewash's.
    out, brick = C.shrink(room, ROOM_PALETTE), C.shrink(room, ROOM_PALETTE + K.BRICK + K.LIME)
    for box in ((STACK[0], 8, STACK[1], WALL - GH), (BREAST[0] - 1, WALL - GH, BREAST[1] + 1, WALL + 7)):
        box = tuple(v * C.DENSITY for v in box)
        out.paste(brick.crop(box), box[:2])
    return out


# ---------------------------------------------------------------- the pieces

def deacons_pew(room, x, y, w, h, rnd):
    """The deacons' seat under the pulpit, facing the room: a long joined
    settle for two, low in the back so the pulpit shows over it. A bowed crest
    rail on turned spindles, a deep plank seat worn pale in its two places,
    an arm at each end and one between them, turned legs and a stretcher with
    the floor's dark under the seat."""
    l, r = x + 2.4, x + w - 2.4
    crest, seat0, seat1 = y + 2.4, y + 10.4, y + 16.6
    foot = y + h - 0.6
    mid = (l + r) / 2

    def bow(px):                        # the crest rail rises over each place
        u = (px - l) / (r - l)
        rise = 1.9 if u < 0.5 else 1.35
        return -rise * abs(math.sin(math.pi * u * 2)) ** 0.8 + 0.5 * u + rnd.uniform(-0.14, 0.14)
    # Under the seat: the dark, the back legs, the stretcher.
    room.rect(l + 1, seat1, r - 1, foot - 2.2, ramp(PEW, 0.02))
    for lx in (l + 4, mid - 7, mid + 6, r - 5.4):
        room.rect(lx, seat1, lx + 1.3, foot - 1.6, ramp(PEW, 0.2))
    room.line([(l + 1.4, foot - 2.6), (mid, foot - 2.2), (r - 1.4, foot - 2.7)], ramp(PEW, 0.36), 0.9)
    # The spindles, each its own turn and lean.
    sx = l + 2.6
    while sx < r - 2.4:
        lean = rnd.uniform(-0.25, 0.25)
        t = 0.5 + rnd.uniform(-0.07, 0.07)
        top = crest + 1.4 + bow(sx)
        room.line([(sx + lean, top), (sx, seat0 + 0.4)], ramp(PEW, t), 0.95)
        room.line([(sx + lean - 0.3, top), (sx - 0.3, seat0 + 0.4)], ramp(PEW, t + 0.26), 0.3)
        turn = (top + seat0) / 2 + rnd.uniform(-1.2, 1.2)
        if rnd.random() < 0.75:             # some were replaced plain
            room.ellipse(sx - 0.9, turn - 0.9, sx + 0.9, turn + 0.9, ramp(PEW, t + 0.12))
        sx += rnd.choice((2.4, 2.9, 3.4, 4.1)) + rnd.uniform(-0.2, 0.2)
    # The crest rail, rubbed where shoulders and hands have been.
    n = 24
    rail = [(l + (r - l) * k / n, crest + bow(l + (r - l) * k / n)) for k in range(n + 1)]
    room.poly(rail + [(px, py + 2.5) for px, py in rail[::-1]], ramp(PEW, 0.56))
    room.line(rail, ramp(PEW, 0.86), 0.6)
    room.line([(px, py + 2.3) for px, py in rail], ramp(PEW, 0.24), 0.4)
    for c in (x + 10, x + 42):
        for _ in range(3):
            gx = c + rnd.gauss(0, 3.4)
            gy = crest + bow(gx) + rnd.uniform(0.7, 1.7)
            room.line([(gx, gy), (gx + rnd.uniform(0.8, 2.2), gy)], ramp(PEW, 0.8), 0.35)
    # The seat: a deep plank seen from above, darker under the back, its
    # front edge a little hollowed at each place.
    front = [(l - 0.4 + (r - l + 0.8) * k / n, seat1 - 1.4 + 0.5 * abs(math.sin(math.pi * 2 * k / n)) + rnd.uniform(-0.1, 0.1)) for k in range(n + 1)]
    room.poly([(l + 0.6, seat0), (r - 0.6, seat0)] + front[::-1], ramp(PEW, 0.66))
    room.rect(l + 0.8, seat0, r - 0.8, seat0 + 1.1, ramp(PEW, 0.32))
    for _ in range(8):
        gx, gy = rnd.uniform(l + 1, r - 9), rnd.uniform(seat0 + 1.4, seat1 - 1.8)
        room.line([(gx, gy), (gx + rnd.uniform(3, 8), gy + rnd.uniform(-0.1, 0.1))], ramp(PEW, 0.66 + rnd.choice((-0.12, -0.08, 0.08))), 0.3)
    for c in (x + 10, x + 42):
        for _ in range(9):
            gx, gy = c + rnd.gauss(0, 3.4), rnd.uniform(seat0 + 1.6, seat1 - 1.7)
            gx1 = min(gx + rnd.uniform(1.0, 3.6), r - 1.2)
            if l + 1 < gx < gx1:
                room.line([(gx, gy), (gx1, gy)], ramp(PEW, rnd.uniform(0.78, 0.88)), rnd.uniform(0.3, 0.45))
    room.poly(front + [(px, py + 2.3) for px, py in front[::-1]], ramp(PEW, 0.5))
    room.line([(px, py + 2.1) for px, py in front], ramp(PEW, 0.16), 0.5)
    room.line(front, ramp(PEW, 1.0), 0.7)
    # The arms: from the back forward over the seat, a rounded hand rest, on a
    # turned post that goes down to the floor as the front leg.
    for k, ax in enumerate((l - 0.4, mid - 1.2, r - 2.0)):
        base = seat1 + 0.4
        room.rect(ax + 0.4, crest + 5.4, ax + 2.0, foot, ramp(PEW, 0.46))
        room.rect(ax + 0.4, crest + 5.4, ax + 0.8, foot, ramp(PEW, 0.74))
        room.rect(ax + 1.6, crest + 5.4, ax + 2.0, foot, ramp(PEW, 0.2))
        for by in (base - 3.4, base + 1.6, foot - 1.4):
            room.ellipse(ax - 0.1, by - 0.9, ax + 2.5, by + 0.9, ramp(PEW, 0.58))
            room.line([(ax + 0.3, by - 0.3), (ax + 1.1, by - 0.4)], ramp(PEW, 0.88), 0.35)
        room.poly([(ax + 0.4, crest + 1.0), (ax + 2.0, crest + 1.0), (ax + 2.7, crest + 5.8), (ax - 0.3, crest + 5.8)], ramp(PEW, 0.7))
        room.ellipse(ax - 0.6, crest + 4.2, ax + 3.0, crest + 7.0, ramp(PEW, 0.76))
        room.ellipse(ax + 0.1, crest + 4.5, ax + 1.9, crest + 5.8, ramp(PEW, 1.0))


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
    room.line(back, ramp(PEW, t + 0.14), 0.5)
    room.poly(front + [(p[0], p[1] + 2.0) for p in front[::-1]], ramp(PEW, t - 0.2))
    # A seam where the plank checked along its length, partway.
    if rnd.random() < 0.6:
        c0 = rnd.uniform(a + 4, (a + b) / 2)
        cy = (top0 + top1) / 2 + rnd.uniform(-0.8, 0.8)
        room.line([(c0, cy), (c0 + rnd.uniform(8, 18), cy + rnd.uniform(-0.3, 0.3))], ramp(PEW, t - 0.16), 0.3)
    # Worn where they sit (the seats are 14 and 42 px along), only as much as
    # each bench is used: a few thin streaks along the grain on the front
    # row, fewer on the next, next to none at the back.
    used = {6: 8, 7: 5, 8: 2}[(round(y) - C.PIECE_PAD) // 16]
    for sx in (x + 14, x + 42):
        sx += rnd.uniform(-1.5, 1.5)
        for _ in range(max(0, used + rnd.choice((-2, -1, 0, 1)))):
            gx, gy = sx + rnd.gauss(0, 3.6), rnd.uniform(top0 + 1.2, top1 - 1.0)
            ln = rnd.uniform(1.4, 4.2)
            if a + 1 < gx and gx + ln < b - 1:
                room.line([(gx, gy), (gx + ln, gy + rnd.uniform(-0.1, 0.1))], ramp(PEW, t + rnd.uniform(0.2, 0.3)), rnd.uniform(0.3, 0.45))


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
    "meeting_house_fire": lambda: C.fire_strip(*FIRE_BOX[2:], seed=1580, over=None),
    "court_door": court_door_strip,
    "court_papers": court_papers_piece,
    "court_stair_rail": stair_rail_piece,
}

# The benches, a rect each: (x, row), the men's side on the left (three
# rows) and the women's on the right (two: the constable's table stands in
# the third). A bench's rect is the row's square from 1 below its top; its
# sort line is halfway down it, above its sitters' feet.
LEFT_BENCH = (22, 56)        # x, width
RIGHT_BENCH = (98, 56)
BENCH_ROWS = {"west": (6, 7, 8), "east": (6, 7)}


def benches():
    out = []
    for side, (bx, bw) in (("west", LEFT_BENCH), ("east", RIGHT_BENCH)):
        for row in BENCH_ROWS[side]:
            y = row * 16 + 1
            out.append(((bx, y, bw, BENCH_H, y + 7), bench))
    return out


# The pulpit's front: rect and sort line.
PULPIT_FRONT = (73, 30, 30, 29, 60)

# The room's geometry, declared once (as inn.py's ROOMS): pieces are
# ((x, y, w, h, sort_y), painter), disjoint, the rects the floor plan was
# laid out against.
ROOMS = {
    MEETING_HOUSE_KEY: {
        "sheets": ("meeting_house_common", "meeting_house_pieces"),
        "daylight": "meeting_house_daylight",
        "size": (W, H),
        "pieces": [
            (PULPIT_FRONT, pulpit_front),
            ((62, 64, 52, 22, 78), deacons_pew),
            ((78, 86, 20, 16, 98), communion_table),
        ] + benches() + [
            ((120, 130, 36, 24, 146), constables_table),
        ],
        "covers": {},
        "anims": [("res://assets/interiors/meeting_house_fire.png", 3, 8.0, *FIRE_BOX[:2], None, "fire")],
    },
}
SIZES = {name: (W * 2, H * 2) for name in SHEETS}
SIZES["meeting_house_fire"] = (FIRE_BOX[2] * 2 * C.FIRE_LAYERS, FIRE_BOX[3] * 2)
SIZES["court_door"] = ((COURT_DOOR[2] - COURT_DOOR[0]) * 2 * 3, (WALL - COURT_DOOR[1]) * 2)
SIZES["court_papers"] = (PULPIT_FRONT[2] * 2, PULPIT_FRONT[3] * 2)
SIZES["court_stair_rail"] = (STAIR_RAIL[2] * 2, STAIR_RAIL[3] * 2)


PERSON = 32                  # how tall a villager is drawn, room px


def check_scale():
    """The back wall is in scale with the people who stand at it (LLM-1342):
    one fits through the Magistrate's door and walks under the galleries.
    Drawn smaller, as if far away, it makes giants of them."""
    door, deck = WALL - COURT_DOOR[1], GH - 3
    if door <= PERSON or deck <= PERSON:
        print("meeting_house: a person is %d; the door is %d high, the galleries clear %d" % (PERSON, door, deck))
        return False
    return True


def check_court(path=C.ROOMS_GD):
    """The entry's court_art puts his door over the one in the room's wall, the
    papers over the pulpit's front and the rail on the pulpit's stair."""
    text = open(path, encoding="utf-8").read()
    start = text.index('"%s": {' % MEETING_HOUSE_KEY)
    body = text[start:text.index("\n    },", start)]
    at = {k: (int(x), int(y)) for k, x, y in re.findall(r'"(door_at|papers_at|rail_at)": Vector2i\((\d+), (\d+)\)', body)}
    sort = {k: int(y) for k, y in re.findall(r'"(papers_sort|rail_sort)": (\d+)', body)}
    want = {"door_at": COURT_DOOR[:2], "papers_at": PULPIT_FRONT[:2], "rail_at": STAIR_RAIL[:2]}
    want_sort = {"papers_sort": PULPIT_FRONT[4], "rail_sort": STAIR_RAIL[4]}
    if at != want or sort != want_sort:
        print("meeting_house: court_art has %s, sort %s; the art is at %s, sort %s" % (at, sort, want, want_sort))
        return False
    return True


def meeting_plan():
    """The engine's plan of the Meeting House (layouts.json)."""
    rooms = json.load(open(os.path.join(C.ROOT, "engine", "sim", "roomlayout", "layouts.json"), encoding="utf-8"))["rooms"]
    return next(r for r in rooms if r.get("structure_id") == MEETING_HOUSE_KEY and not r.get("rooms"))


def piece_seats(path=C.ROOMS_GD, plan=None):
    """The seats the entry in interior_rooms.gd draws on a piece of the room,
    with no chair (LLM-1385): the plan's seat stations, in order, that stand
    on a plan piece one of the entry's rects draws (by its "piece" id)."""
    text = open(path, encoding="utf-8").read()
    start = text.index('"%s": {' % MEETING_HOUSE_KEY)
    end = text.index("\n    },", start)
    drawn = set(re.findall(r'"sort_y": \d+(?:, "when": "\w+")?, "piece": "(\w+)"\}', text[start:end]))
    plan = meeting_plan() if plan is None else plan
    on = {tuple(sq): p["id"] for p in plan.get("pieces", []) for sq in p["squares"]}
    return [st["id"] for st in plan["stations"] if st.get("kind") == "seat" and on.get(tuple(st["square"])) in drawn]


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
    """The engine's seat stations and the seats the client draws on its
    pieces (piece_seats) are exactly the same, none twice on either side (a
    piece id that the entry and the plan spell differently would leave a
    bench seat with nothing drawn under it); and each seat's feet stand on
    its own pew or bench
    (seat_piece), below that piece's sort line, so the sitter is drawn on
    it."""
    if plan is None:
        plan = meeting_plan()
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
    INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = SHEETS, ROOMS, SIZES, {"meeting_house_fire": FIRE_BOX[2:]}
    try:
        ok = INN.check(out_dir)
    finally:
        INN.SHEETS, INN.ROOMS, INN.SIZES, INN.FRAMES = saved
    # The self-test: a renamed seat, a missing one, a seat id twice in the
    # plan, and a seat moved onto another bench must each fail the check.
    seats = piece_seats()
    plan = meeting_plan()
    twice = dict(plan, stations=plan["stations"] + [next(st for st in plan["stations"] if st["id"] == "west_1_1")])
    moved = dict(plan, stations=[dict(st, at=[36, 92]) if st["id"] == "east_1_1" else st for st in plan["stations"]])
    for name, kw in (("a renamed seat", dict(seats=[s + "x" if i == 3 else s for i, s in enumerate(seats)])),
                     ("a missing seat", dict(seats=seats[:-1])), ("a seat id twice in the plan", dict(plan=twice)),
                     ("a seat moved onto the other side's bench", dict(plan=moved))):
        if check_seats(quiet=True, **kw):
            print("meeting_house: check_seats did not catch %s" % name)
            ok = False
    return check_court() and check_scale() and check_seats() and ok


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
