"""Paints the lumberyard's ox cart (LLM-1578): two wheels, an open bed between
stakes, a pole for the yoke. Every pixel is drawn here, no pack art.

    python tools/landscape-art/ox_cart.py                 # into the client
    python tools/landscape-art/ox_cart.py --out DIR       # elsewhere

It is painted like the wagons (wagons.py): large, shrunk, snapped to its colours.
Side on it is seen with a little of its top, because it goes along a road and its
team is drawn side on: the bed's far edge lies DEPTH above its near one. Coming and
going it is seen along its length, its far end RISE above its near one.

The cart is in layers, so that the team can stand between them and the load can
change: its shadow, the pole, what is behind the load (BACK), the load, and what is
before it (FRONT). BACK and FRONT have a frame for each TURNS step of the wheels.

With the oxen (tools/char-art/target/ox.py) it goes into client/assets/ox-cart/
ox-cart.png, every picture once and cut to its edges, and
client/scripts/ox_cart_table.gd says where each one is.

Period: the two-wheeled ox cart of New England farms, one axle, wheels as high as
a man's chest, a stake at each corner, the load laid between them.
"""
import argparse
import json
import math
import os
import random
import sys

from PIL import Image, ImageDraw

import build as B
import fences as F
import plants as P
import wagons as W
import wood as O

DENSITY = 2
FRAME = (80, 56)               # in half px: 160 x 112 on the screen
GROUND = 47.0                  # the near wheel's tread
DEPTH = 0.5                    # how far up a step across the cart goes
RISE = 0.4                     # the same along the cart, when it comes or goes
AXES = ((1.0, 0.0), (0.0, -DEPTH))
LENGTH, WIDTH = 35.0, 15.0
FRONT = 26.0                   # the bed's front end; the pole runs to the left of it
BED = 11.5
WHEEL = 10.5
AXLE = 18.5                    # from the front end
SPOKES = 10
TURNS = 4                      # frames for the wheel to go one spoke round
PALETTE = W.PALETTE + O.SPLIT + O.CUT + ["4a3a26", "8c7a5e", "c4b088", "e4d4aa", "f6ecca"]
BOARD = ["4a3a26", "8c7a5e", "c4b088", "e4d4aa", "f6ecca"]     # fresh sawn pine
BARK = ["1c1410", "32241a", "4c3828", "685038", "846a4c"]


class Bed:
    ahat = (1.0, 0.0)
    axes = AXES

    @staticmethod
    def p(u, v, h=0.0):
        return (FRONT + u, GROUND - v * DEPTH - h)


def sc(pts):
    return W.scaled(pts)


def wheel(d, v, turn, tone):
    """An iron tyre on heavy felloes, SPOKES spokes, a fat hub; open between."""
    S = P.S
    cx, cy = Bed.p(AXLE, v, WHEEL)

    def disc(r, col):
        d.ellipse(((cx - r) * S, (cy - r) * S, (cx + r) * S, (cy + r) * S), outline=col[0], width=max(1, int(col[1] * S)))
    disc(WHEEL, (B.ramp(W.DARK, 0.4), 0.5))
    disc(WHEEL - 0.4, (B.ramp(W.IRON, 0.3 * tone + 0.12), 0.9))
    for k in range(SPOKES):
        t = 2 * math.pi * (k - turn / TURNS) / SPOKES                  # to the left: counterclockwise
        a, b = (cx + 1.5 * math.cos(t), cy + 1.5 * math.sin(t)), (cx + (WHEEL - 2.6) * math.cos(t), cy + (WHEEL - 2.6) * math.sin(t))
        d.line(sc([a, b]), fill=B.ramp(W.WHEELWOOD, 0.1), width=int(1.7 * S))
        d.line(sc([a, b]), fill=B.ramp(W.WHEELWOOD, 0.62 * tone + (0.12 if math.sin(t) < 0.3 else 0.0)), width=int(1.0 * S))
    disc(WHEEL - 1.2, (B.ramp(W.WHEELWOOD, 0.08), 2.3))
    disc(WHEEL - 1.5, (B.ramp(W.WHEELWOOD, 0.46 * tone + 0.08), 1.6))
    r = WHEEL - 1.9
    d.arc(((cx - r) * S, (cy - r) * S, (cx + r) * S, (cy + r) * S), 160, 300, fill=B.ramp(W.WHEELWOOD, 0.8 * tone), width=int(0.6 * S))
    for r, cols, t in ((2.7, W.WHEELWOOD, 0.05), (2.2, W.WHEELWOOD, 0.45 * tone + 0.1), (1.3, W.IRON, 0.35), (0.7, W.IRON, 0.75)):
        d.ellipse(((cx - r) * S, (cy - r) * S, (cx + r) * S, (cy + r) * S), fill=B.ramp(cols, t))
    if tone > 0.9:                                                    # mud, thrown on the lower rim
        d.arc(((cx - WHEEL) * S, (cy - WHEEL) * S, (cx + WHEEL) * S, (cy + WHEEL) * S), 50, 130, fill=B.ramp(W.C.MUD, 0.45), width=int(1.3 * S))


def stake(d, u, v, h0, h1, tone, lean=0.0):
    a, b = Bed.p(u, v, h0), Bed.p(u + lean, v, h1)
    W.timber(d, [W.lerp(a, b, k / 5) for k in range(6)], 1.9, 1.5, tone)
    d.ellipse(((b[0] - 0.75) * P.S, (b[1] - 0.5) * P.S, (b[0] + 0.75) * P.S, (b[1] + 0.4) * P.S), fill=B.ramp(W.CUT, 0.7))


def planks(d, rnd, h, n):
    """Sawn boards lying lengthwise, longer than the bed: they stick out behind."""
    for k in range(n):
        u1 = LENGTH + (13.0, 10.5)[k % 2]
        lo = h + k * 1.25
        W.quad(d, [Bed.p(1.0, 0.5, lo), Bed.p(u1, 0.5, lo), Bed.p(u1, 0.5, lo + 1.2), Bed.p(1.0, 0.5, lo + 1.2)], B.ramp(BOARD, 0.55 + rnd.uniform(-0.1, 0.12)))
        d.line(sc([Bed.p(1.0, 0.5, lo), Bed.p(u1, 0.5, lo)]), fill=B.ramp(BOARD, 0.05), width=int(0.4 * P.S))
    top = h + n * 1.25
    for k in range(5):                                                # the top course, seen from above
        v0, v1 = 0.5 + k * (WIDTH - 1) / 5, 0.5 + (k + 1) * (WIDTH - 1) / 5
        u1 = LENGTH + (12.0, 14.5, 10.5, 13.5, 11.5)[k]
        W.quad(d, [Bed.p(1.0, v0, top), Bed.p(u1, v0, top), Bed.p(u1, v1, top), Bed.p(1.0, v1, top)], B.ramp(BOARD, 0.72 + rnd.uniform(-0.08, 0.1)))
        d.line(sc([Bed.p(1.0, v0, top), Bed.p(u1, v0, top)]), fill=B.ramp(BOARD, 0.08), width=int(0.6 * P.S))
        d.line(sc([Bed.p(u1, v0, top), Bed.p(u1, v1, top)]), fill=B.ramp(BOARD, 0.12), width=int(0.5 * P.S))
    return top


def billet(d, rnd, u, h, r):
    """A stick of cordwood across the cart: its bark seen from above, then its near
    end."""
    far, near = Bed.p(u, WIDTH - rnd.uniform(0.0, 1.4), h), Bed.p(u, rnd.uniform(-0.3, 0.6), h)
    S = P.S
    W.quad(d, [(far[0] - r, far[1]), (near[0] - r, near[1]), (near[0] + r, near[1]), (far[0] + r, far[1])], B.ramp(BARK, 0.22))
    split = rnd.random() < 0.45
    cols, t = (O.SPLIT, 0.5) if split else (BARK, 0.62)
    W.quad(d, [(far[0] - r * 0.7, far[1] - r * 0.5), (near[0] - r * 0.7, near[1]), (near[0] + r * 0.5, near[1]), (far[0] + r * 0.5, far[1] - r * 0.5)], B.ramp(cols, t + rnd.uniform(-0.08, 0.08)))
    d.line(sc([(far[0] - r * 0.3, far[1] - r * 0.6), (near[0] - r * 0.3, near[1] - r * 0.6)]), fill=B.ramp(cols, t + 0.25), width=max(1, int(0.5 * S)))
    O.split_end(d, rnd, near[0], near[1], r, tone=0.62 + rnd.uniform(-0.1, 0.1))


def lengthwise(d, rnd, u, v, h, long, r, slope=0.0, tilt=0.0):
    """A stick thrown on along the cart: a round of bark or a split face, lit along
    its top, its cut end at the front. slope lifts its far end, tilt slants it
    across the load."""
    a, b = Bed.p(u, v, h), Bed.p(u + long, v + tilt, h + slope)
    split = rnd.random() < 0.4
    cols, t = (O.SPLIT, 0.45) if split else (BARK, 0.5)

    def band(k0, k1, col):
        W.quad(d, [(a[0], a[1] - r * k0), (b[0], b[1] - r * k0), (b[0], b[1] - r * k1), (a[0], a[1] - r * k1)], col)
    band(-1.0, 1.0, B.ramp(BARK, 0.08))
    band(-0.72, 0.75, B.ramp(cols, t - 0.12))
    band(-0.1, 0.75, B.ramp(cols, t + 0.12))
    band(0.42, 0.72, B.ramp(cols, t + 0.36))
    d.ellipse(sc([(b[0] - r * 0.35, b[1] - r), (b[0] + r * 0.35, b[1] + r)]), fill=B.ramp(BARK, 0.12))
    O.split_end(d, rnd, a[0], a[1], r, tone=0.7)


def cordwood(d, rnd, base, courses, top=9):
    """The load: courses laid across the cart, their ends to us, and the last
    sticks thrown on top along it, as a man tops up a load."""
    r, pitch, rise = 2.25, 4.75, 3.9
    mid = LENGTH / 2 + 0.2
    for i, n in enumerate(courses):
        for k in range(n):
            billet(d, rnd, mid + (k - (n - 1) / 2) * pitch + rnd.uniform(-0.25, 0.25), base + r + i * rise, r * rnd.uniform(0.92, 1.05))
    h = base + len(courses) * rise + 1.2
    for u, v, up, long, slope, tilt in ((-9.0, 11.5, 0.6, 15.0, 0.5, 0.6), (1.5, 12.0, 0.2, 10.5, -1.0, -0.8), (-12.0, 7.0, -0.2, 13.0, 1.0, 1.0),
                                        (-1.0, 6.5, 0.8, 13.0, -0.8, 0.0), (-6.5, 8.0, 2.9, 12.5, -0.9, -0.6), (3.0, 7.0, 2.7, 9.0, -1.4, 0.8), (-9.5, 2.6, -0.4, 12.0, 0.7, 0.4),
                                        (0.8, 2.2, 0.0, 11.5, -1.1, 0.8))[:top]:
        lengthwise(d, rnd, mid + u, v, h + up, long, r * rnd.uniform(0.86, 1.0), slope, tilt)


def bucket(d, x, y):
    """The oxen's water bucket, hung by its rope from the rear stake; x, y is its
    rim's middle."""
    d.line(sc([(x, y - 3.2), (x - 1.9, y)]), fill=B.ramp(W.ROPE, 0.5), width=int(0.5 * P.S))
    d.line(sc([(x, y - 3.2), (x + 1.9, y)]), fill=B.ramp(W.ROPE, 0.5), width=int(0.5 * P.S))
    d.polygon(sc([(x - 2.4, y), (x + 2.4, y), (x + 1.8, y + 4.6), (x - 1.8, y + 4.6)]), fill=B.ramp(W.WHEELWOOD, 0.3))
    d.polygon(sc([(x - 2.4, y), (x + 0.4, y), (x + 0.2, y + 4.6), (x - 1.8, y + 4.6)]), fill=B.ramp(W.WHEELWOOD, 0.62))
    for k in (1.0, 3.5):
        d.line(sc([(x - 2.3 + k * 0.12, y + k), (x + 2.3 - k * 0.12, y + k)]), fill=B.ramp(W.IRON, 0.25), width=int(0.6 * P.S))
    d.ellipse(sc([(x - 2.4, y - 0.8), (x + 2.4, y + 0.7)]), fill=B.ramp(W.WHEELWOOD, 0.1))



# What can lie on the cart: how much cordwood (0 none, 3 a full load) on how many
# boards (0 none, 1 some, 2 many).
WOOD_LEVELS, BOARD_LEVELS = 4, 3
COURSES = {1: ((7,), 7), 2: ((7, 6), 8), 3: ((7, 6, 6), 9)}      # laid across the cart, then thrown on top along it
THROWN = {1: (0, 0), 2: (2, 4), 3: (5, 7)}                       # and on top in the end views and the slanted ones
BOARDS = {1: 3, 2: 6}


def new_layer():
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    return lay, ImageDraw.Draw(lay)


def finish(lay, mirror=False):
    if mirror:
        lay = lay.transpose(Image.FLIP_LEFT_RIGHT)
    return P.shrink(lay, PALETTE, 0.45)


def shadow_of(draw):
    lay, _ = new_layer()
    shade = Image.new("L", (P.W, P.H), 0)
    draw(ImageDraw.Draw(shade))
    return F.shrink_shaded(lay, shade, PALETTE)


# ---- side on, going west; east is its mirror image -----------------------------

def side_pole(d):
    """To the near ox's rump, who hides the rest: a whole one would lie across the far
    ox's back while the cart swings round."""
    mid = WIDTH / 2 + 1.0
    W.timber(d, [Bed.p(8.0 - 21.0 * k / 10, mid, BED - 1.6 + 2.0 * k / 10 + 0.5 * math.sin(k * 0.6)) for k in range(11)], 2.7, 2.1, 0.55)


def side_stand(d):
    """The whole pole, with nobody in front of it, on the prop that holds the bed level
    while the oxen are away."""
    mid = WIDTH / 2 + 1.0
    W.timber(d, [Bed.p(-16.5 + 0.35 * k, mid - 0.6, (BED + 0.6) * k / 4) for k in range(5)], 2.2, 1.8, 0.4)
    W.timber(d, [Bed.p(8.0 - 31.0 * k / 12, mid, BED - 1.6 + 2.0 * k / 12 + 0.5 * math.sin(k * 0.6)) for k in range(13)], 2.7, 1.8, 0.55)


def side_back(d, turn):
    p, bed = Bed.p, BED
    wheel(d, WIDTH + 1.2, turn, 0.55)
    W.timber(d, [p(AXLE, v, WHEEL) for v in (WIDTH, WIDTH / 2, 0)], 2.4, 2.4, 0.3)
    for u in (1.2, LENGTH / 2, LENGTH - 1.2):
        stake(d, u, WIDTH, bed, bed + 15.0, 0.42, -0.4)
    W.boards(d, p(0, 0, bed + 1.4), p(LENGTH, 0, bed + 1.4), p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), 5, 0.45, [], 5)
    W.boards(d, p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), p(0, WIDTH, bed + 5.4), p(LENGTH, WIDTH, bed + 5.4), 2, 0.45, [], 1)


def side_load(d, wood, boards_):
    rnd = random.Random(1692)
    base = BED + 1.4
    if boards_:
        base = planks(d, rnd, base, BOARDS[boards_])
    if wood:
        cordwood(d, rnd, base, *COURSES[wood])


def side_front(d, turn):
    p, bed = Bed.p, BED
    W.boards(d, p(0, 0, bed + 1.6), p(LENGTH, 0, bed + 1.6), p(0, 0, bed + 5.6), p(LENGTH, 0, bed + 5.6), 2, 0.62, [], 4)
    W.timber(d, [p(-1.0 + (LENGTH + 2.0) * k / 8, 0, bed + 0.4 + 0.25 * math.sin(k * 1.7)) for k in range(9)], 2.9, 2.7, 0.56)
    for u, lean in ((1.4, -0.5), (LENGTH / 2 + 0.8, 0.3), (LENGTH - 1.2, 0.6)):
        stake(d, u, -0.4, bed - 1.2, bed + 16.5, 0.6, lean)
        d.rectangle(((p(u, 0)[0] - 1.1) * P.S, (p(u, 0, bed + 1.4)[1]) * P.S, (p(u, 0)[0] + 1.1) * P.S, (p(u, 0, bed + 0.5)[1]) * P.S), fill=B.ramp(W.IRON, 0.35))
    bucket(d, *p(LENGTH + 1.4, -0.6, bed - 3.0))
    wheel(d, -1.3, turn, 1.0)


def side_shadow(mirror):
    """On the road, to the lower right whichever way it goes."""
    x0, x1 = (FRONT + 2.5, FRONT + LENGTH + 13.0) if not mirror else (FRAME[0] - FRONT - LENGTH - 9.0, FRAME[0] - FRONT + 2.0)
    axle = FRONT + AXLE if not mirror else FRAME[0] - FRONT - AXLE

    def draw(sd):
        sd.rounded_rectangle(sc([(x0, GROUND - (WIDTH + 2) * DEPTH), (x1, GROUND - 0.5)]), radius=4 * P.S, fill=255)
        sd.ellipse(sc([(axle - 7, GROUND - 1.3), (axle + 13, GROUND + 1.1)]), fill=255)
    return shadow_of(draw)


# ---- along its length: coming (south) and going (north) ---------------------------

END_FRAME = (48, 84)            # in half px
END_AXLE = 56.0                 # the ground under the axle
MIDDLE = 24.0
BROAD = 21.0                    # the bed's width here: a little more than side on, so that the load reads as a pile


class End:
    """The bed seen along its length. u is the distance from the end nearer to us, v
    from the left."""

    def __init__(self, coming):
        self.coming = coming
        self.near = END_AXLE + (AXLE if coming else LENGTH - AXLE) * RISE        # the ground under the near end

    def p(self, u, v, h=0.0):
        return (MIDDLE - BROAD / 2 + v, self.near - u * RISE - h)


def end_wheel(d, side, turn, tone):
    """A wheel edge on: the tyre's tread with its nail heads moving, the hub's end
    outside it."""
    S = P.S
    x = MIDDLE + side * (BROAD / 2 + 2.4)
    top, low, w = END_AXLE - 2 * WHEEL, END_AXLE, 1.5
    hub = x + side * 1.9
    d.rounded_rectangle(((min(x, hub) - 0.5) * S, (END_AXLE - WHEEL - 1.6) * S, (max(x, hub) + 0.5) * S, (END_AXLE - WHEEL + 1.6) * S), radius=0.7 * S, fill=B.ramp(W.WHEELWOOD, 0.4 * tone))
    d.rounded_rectangle(((x - w) * S, top * S, (x + w) * S, low * S), radius=1.2 * S, fill=B.ramp(W.DARK, 0.4))
    d.rounded_rectangle(((x - w + 0.35) * S, (top + 0.4) * S, (x + w - 0.35) * S, (low - 0.3) * S), radius=1.0 * S, fill=B.ramp(W.IRON, 0.42 * tone + 0.1))
    d.line(sc([(x - w + 0.7, top + 2.0), (x - w + 0.7, low - 3.0)]), fill=B.ramp(W.IRON, 0.75 * tone), width=int(0.6 * S))
    for k in range(-1, 6):                                            # spaced as a turning rim shows them
        t = (k + turn / TURNS) / 5.0
        if 0.03 < t < 0.97:
            y = END_AXLE - WHEEL - WHEEL * 0.94 * math.cos(math.pi * t)
            d.ellipse(((x - 0.6) * S, (y - 0.6) * S, (x + 0.6) * S, (y + 0.6) * S), fill=B.ramp(W.C.MUD if t > 0.7 else W.DARK, 0.5))


def end_stick(d, rnd, view, u, v0, h, long, r, slope=None):
    """A stick of cordwood across the cart, its side to us."""
    a = view.p(u, v0, h)
    split = rnd.random() < 0.45
    cols, t = (O.SPLIT, 0.45) if split else (BARK, 0.5)
    b = (a[0] + long, a[1] + (rnd.uniform(-0.4, 0.4) if slope is None else slope))

    def band(k0, k1, col):
        W.quad(d, [(a[0], a[1] - r * k0), (b[0], b[1] - r * k0), (b[0], b[1] - r * k1), (a[0], a[1] - r * k1)], col)
    band(-1.0, 1.0, B.ramp(BARK, 0.08))
    band(-0.72, 0.78, B.ramp(cols, t - 0.12))
    band(-0.05, 0.78, B.ramp(cols, t + 0.12))
    band(0.42, 0.74, B.ramp(cols, t + 0.36))
    for x, y, lit in ((a[0], a[1], 0.85), (b[0], b[1], 0.4)):       # a sliver of each cut end
        d.ellipse(sc([(x - r * 0.42, y - r), (x + r * 0.42, y + r)]), fill=B.ramp(BARK, 0.1))
        d.ellipse(sc([(x - r * 0.3, y - r * 0.8), (x + r * 0.3, y + r * 0.8)]), fill=B.ramp(O.SPLIT, lit))


def end_shadow(coming):
    view = End(coming)

    def draw(sd):
        a, b = view.p(0, -2.0), view.p(LENGTH, BROAD + 7.0)
        sd.rounded_rectangle(sc([(a[0], b[1]), (b[0], a[1])]), radius=4 * P.S, fill=255)
        for s in (-1, 1):
            x = MIDDLE + s * (BROAD / 2 + 2.4)
            sd.ellipse(sc([(x - 2.5, END_AXLE - 2.0), (x + 6.5, END_AXLE + 1.2)]), fill=255)
    return shadow_of(draw)


def end_pole(d, coming):
    """Down to the yoke, or up to it: between the oxen, at the height of their
    shoulders."""
    if coming:
        a, b = (MIDDLE, END_AXLE + AXLE * RISE - BED + 1.0), (MIDDLE + 0.4, END_AXLE + 21.0)
    else:
        a, b = (MIDDLE, END_AXLE - 8.0 - BED), (MIDDLE + 0.4, 6.0)
    W.timber(d, [W.lerp(a, b, k / 8) for k in range(9)], 2.7, 2.1, 0.55)


def end_sill(d, view):
    W.timber(d, [view.p(0, -1.0 + (BROAD + 2.0) * k / 6, BED + 0.2) for k in range(7)], 3.0, 2.8, 0.52)


def end_back(d, coming, turn):
    view, bed = End(coming), BED
    p = view.p
    for v in (0.4, BROAD - 0.4):
        W.timber(d, [p(LENGTH - 0.8, v, bed + 15.0 * k / 5) for k in range(6)], 1.9, 1.5, 0.42)
    W.boards(d, p(0, 0, bed + 1.4), p(0, BROAD, bed + 1.4), p(LENGTH, 0, bed + 1.4), p(LENGTH, BROAD, bed + 1.4), 5, 0.45, [], 5)
    if coming:                                                        # the far, rear end is open; the front end is boarded
        return
    W.boards(d, p(LENGTH, 0, bed + 1.4), p(LENGTH, BROAD, bed + 1.4), p(LENGTH, 0, bed + 5.4), p(LENGTH, BROAD, bed + 5.4), 2, 0.45, [], 1)
    end_sill(d, view)                                                 # what sticks out behind lies over it


def end_load(d, coming, wood, boards_):
    rnd = random.Random(1693)
    view = End(coming)
    p = view.p
    base = BED + 1.4
    if boards_:
        n = BOARDS[boards_]
        top = base + n * 1.25
        over = 12.0                                                   # how far they stick out behind
        near, far = (1.0, LENGTH + over) if coming else (-over, LENGTH - 1.0)
        for k in range(5):                                            # the top course, from above
            v0, v1 = 0.6 + k * (BROAD - 1.2) / 5, 0.6 + (k + 1) * (BROAD - 1.2) / 5
            out = (0.0, 2.5, -1.5, 1.5, -0.5)[k]
            a, b = (near, far + out) if coming else (near - out, far)
            W.quad(d, [p(a, v0, top), p(a, v1, top), p(b, v1, top), p(b, v0, top)], B.ramp(BOARD, 0.66 + rnd.uniform(-0.08, 0.1)))
            d.line(sc([p(a, v0, top), p(b, v0, top)]), fill=B.ramp(BOARD, 0.08), width=int(0.6 * P.S))
            for j in range(n):                                        # and the ends of all of them
                lo = base + j * 1.25
                W.quad(d, [p(a, v0, lo), p(a, v1, lo), p(a, v1, lo + 1.2), p(a, v0, lo + 1.2)], B.ramp(BOARD, 0.6 + rnd.uniform(-0.12, 0.12)))
                d.line(sc([p(a, v0, lo), p(a, v1, lo)]), fill=B.ramp(BOARD, 0.05), width=int(0.45 * P.S))
                d.line(sc([p(a, v0, lo), p(a, v0, lo + 1.2)]), fill=B.ramp(BOARD, 0.05), width=int(0.45 * P.S))
        base = top
    if wood:
        r, rise = 2.25, 3.9
        courses = len(COURSES[wood][0])
        for i in range(courses):                                      # of the lower courses only the nearest sticks show
            for u in (26.0, 17.0, 8.5, 1.0) if i == courses - 1 else (1.0,):
                long = BROAD - rnd.uniform(0.6, 2.6)
                end_stick(d, rnd, view, u, rnd.uniform(0.2, BROAD - long), base + r + i * rise, long, r)
        h = base + courses * rise + 1.0
        for u, v, up, long in ((27.0, 3.0, 0.0, 14.0), (20.0, 6.5, 0.6, 13.0), (13.0, 1.5, 0.2, 13.5), (15.0, 4.0, 3.2, 12.0), (4.0, 5.0, -0.2, 14.0))[:THROWN[wood][0]]:
            end_stick(d, rnd, view, u, v, h + up, long, r * rnd.uniform(0.9, 1.05), rnd.choice((-1.6, 1.4)))


def end_front(d, coming, turn):
    view, bed = End(coming), BED
    p = view.p
    for v, tone in ((0.0, 0.62), (BROAD, 0.4)):                       # the side rails, from above
        W.timber(d, [p(LENGTH * k / 6, v, bed + 5.6) for k in range(7)], 1.7, 1.9, tone)
    for v in (0.0, BROAD):
        W.timber(d, [p(LENGTH / 2, v, bed + 5.0 + 11.0 * k / 5) for k in range(6)], 1.8, 1.5, 0.55)
    if coming:
        W.boards(d, p(0, 0, bed + 1.4), p(0, BROAD, bed + 1.4), p(0, 0, bed + 5.6), p(0, BROAD, bed + 5.6), 2, 0.55, [], 3, True)
        end_sill(d, view)
    for v, lean in ((0.4, -0.5), (BROAD - 0.4, 0.5)):
        pts = [p(-0.3, v + lean * k / 5, bed - 1.0 + 17.5 * k / 5) for k in range(6)]
        W.timber(d, pts, 1.9, 1.5, 0.6)
        d.ellipse(sc([(pts[-1][0] - 0.75, pts[-1][1] - 0.5), (pts[-1][0] + 0.75, pts[-1][1] + 0.4)]), fill=B.ramp(W.CUT, 0.7))
    for s, tone in ((-1, 1.0), (1, 0.75)):
        end_wheel(d, s, turn if coming else -turn % TURNS, tone)


# ---- on the slant: coming to the lower right (southeast), going to the upper left
# (northwest); the other two are their mirror images ----------------------------------

SLANT_FRAME = (84, 72)          # in half px
SLANT_AT = (42.0, 52.0)         # the ground under the middle of the axle
ALONG, ACROSS = (-0.78, -0.42), (0.86, -0.36)


class Slant:
    """The bed cornerwise, as the wagons are seen: u from its near, lower right end
    back to the upper left one, v from the near side, on the left, across."""

    axes = (ALONG, ACROSS)
    ahat = (ALONG[0] / math.hypot(*ALONG), ALONG[1] / math.hypot(*ALONG))

    def __init__(self, coming):
        self.coming = coming
        self.axle = AXLE if coming else LENGTH - AXLE
        self.near = (SLANT_AT[0] - self.axle * ALONG[0] - WIDTH / 2 * ACROSS[0], SLANT_AT[1] - self.axle * ALONG[1] - WIDTH / 2 * ACROSS[1])

    def p(self, u, v, h=0.0):
        return (self.near[0] + u * ALONG[0] + v * ACROSS[0], self.near[1] + u * ALONG[1] + v * ACROSS[1] - h)


def slant_wheel(d, view, v, turn, tone):
    """The side view's wheel in the plane of the bed's long side."""
    S = P.S
    c = view.p(view.axle, v, WHEEL)
    way = -1 if view.coming else 1

    def at(r, t):
        return (c[0] + r * math.cos(t) * view.ahat[0], c[1] + r * math.cos(t) * view.ahat[1] - r * math.sin(t))

    def ring(r, col, w):
        pts = [at(r, 2 * math.pi * k / 40) for k in range(41)]
        d.line(sc(pts), fill=col, width=max(1, int(w * S)), joint="curve")
    ring(WHEEL + 0.1, B.ramp(W.DARK, 0.4), 0.6)
    ring(WHEEL - 0.5, B.ramp(W.IRON, 0.3 * tone + 0.12), 1.1)
    for k in range(SPOKES):
        t = 2 * math.pi * (k + way * turn / TURNS) / SPOKES
        for col, w in ((B.ramp(W.WHEELWOOD, 0.1), 1.7), (B.ramp(W.WHEELWOOD, 0.62 * tone + 0.1), 1.0)):
            d.line(sc([at(1.5, t), at(WHEEL - 2.6, t)]), fill=col, width=int(w * S))
    ring(WHEEL - 2.0, B.ramp(W.WHEELWOOD, 0.08), 2.2)
    ring(WHEEL - 2.0, B.ramp(W.WHEELWOOD, 0.5 * tone + 0.08), 1.5)
    for r, cols, t in ((2.7, W.WHEELWOOD, 0.05), (2.2, W.WHEELWOOD, 0.45 * tone + 0.1), (1.2, W.IRON, 0.4)):
        d.polygon(sc([at(r, 2 * math.pi * k / 20) for k in range(20)]), fill=B.ramp(cols, t))


def slant_bands(d, a, b, r, cols, t):
    """A stick from a to b, lit along its top."""
    def band(k0, k1, col):
        W.quad(d, [(a[0], a[1] - r * k0), (b[0], b[1] - r * k0), (b[0], b[1] - r * k1), (a[0], a[1] - r * k1)], col)
    band(-1.05, 1.05, B.ramp(BARK, 0.08))
    band(-0.75, 0.8, B.ramp(cols, t - 0.12))
    band(-0.05, 0.8, B.ramp(cols, t + 0.12))
    band(0.42, 0.76, B.ramp(cols, t + 0.36))


def bark_or_split(rnd):
    return (O.SPLIT, 0.45) if rnd.random() < 0.45 else (BARK, 0.5)


def slant_pole(d, coming):
    view = Slant(coming)
    ends = (6.0, -17.0) if coming else (LENGTH - 6.0, LENGTH + 19.0)    # to the near ox's rump: side on he hides the rest
    W.timber(d, [view.p(ends[0] + (ends[1] - ends[0]) * k / 10, WIDTH / 2, BED - 1.6 + 3.2 * k / 10 + 0.6 * math.sin(k * 0.6)) for k in range(11)], 2.7, 2.1, 0.55)


def slant_post(d, view, u, v, h0, h1, tone, lean=0.0):
    a, b = view.p(u, v, h0), view.p(u + lean, v, h1)
    W.timber(d, [W.lerp(a, b, k / 5) for k in range(6)], 1.9, 1.5, tone)
    d.ellipse(sc([(b[0] - 0.75, b[1] - 0.5), (b[0] + 0.75, b[1] + 0.4)]), fill=B.ramp(W.CUT, 0.7))


def slant_back(d, coming, turn):
    view, bed = Slant(coming), BED
    p = view.p
    slant_wheel(d, view, WIDTH + 1.4, turn, 0.55)
    W.timber(d, [p(view.axle, v, WHEEL) for v in (WIDTH, WIDTH / 2, 0)], 2.4, 2.4, 0.3)
    for u in (1.2, LENGTH / 2, LENGTH - 1.2):
        slant_post(d, view, u, WIDTH, bed, bed + 15.0, 0.42)
    slant_post(d, view, LENGTH - 0.6, 0.6, bed, bed + 15.0, 0.42)
    W.boards(d, p(0, 0, bed + 1.4), p(LENGTH, 0, bed + 1.4), p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), 5, 0.45, [], 5)
    W.boards(d, p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), p(0, WIDTH, bed + 5.4), p(LENGTH, WIDTH, bed + 5.4), 2, 0.45, [], 1)
    if not coming:                                                    # the boarded front end is the far one
        W.boards(d, p(LENGTH, 0, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), p(LENGTH, 0, bed + 5.4), p(LENGTH, WIDTH, bed + 5.4), 2, 0.42, [], 2)
        W.timber(d, [p(0, -0.6 + (WIDTH + 1.2) * k / 6, bed + 0.3) for k in range(7)], 2.9, 2.7, 0.4)


def slant_load(d, coming, wood, boards_):
    rnd = random.Random(1694)
    view = Slant(coming)
    p = view.p
    base = BED + 1.4
    if boards_:
        n = BOARDS[boards_]
        top = base + n * 1.25
        for k in range(4, -1, -1):                                    # from the far side to the near one
            v0, v1 = 0.5 + k * (WIDTH - 1) / 5, 0.5 + (k + 1) * (WIDTH - 1) / 5
            out = (12.0, 14.5, 10.5, 13.5, 11.5)[k]
            a, b = (1.0, LENGTH + out) if coming else (-out, LENGTH - 1.0)
            for j in range(n):
                lo = base + j * 1.25
                if k == 0:                                            # their edges, along the near side
                    W.quad(d, [p(a, v0, lo), p(b, v0, lo), p(b, v0, lo + 1.2), p(a, v0, lo + 1.2)], B.ramp(BOARD, 0.55 + rnd.uniform(-0.1, 0.12)))
                    d.line(sc([p(a, v0, lo), p(b, v0, lo)]), fill=B.ramp(BOARD, 0.05), width=int(0.4 * P.S))
                W.quad(d, [p(a, v0, lo), p(a, v1, lo), p(a, v1, lo + 1.2), p(a, v0, lo + 1.2)], B.ramp(BOARD, 0.42 + rnd.uniform(-0.1, 0.1)))
                d.line(sc([p(a, v0, lo), p(a, v1, lo)]), fill=B.ramp(BOARD, 0.05), width=int(0.4 * P.S))
            W.quad(d, [p(a, v0, top), p(b, v0, top), p(b, v1, top), p(a, v1, top)], B.ramp(BOARD, 0.72 + rnd.uniform(-0.08, 0.1)))
            d.line(sc([p(a, v0, top), p(b, v0, top)]), fill=B.ramp(BOARD, 0.08), width=int(0.6 * P.S))
        base = top
    if wood:
        r, pitch, rise = 2.25, 4.75, 3.9
        courses, _ = COURSES[wood]
        for i, n in enumerate(courses):
            for k in range(n - 1, -1, -1):
                u, h = LENGTH / 2 + (k - (n - 1) / 2) * pitch + rnd.uniform(-0.25, 0.25), base + r + i * rise
                a, b = p(u, rnd.uniform(-0.3, 0.6), h), p(u, WIDTH - rnd.uniform(0.0, 1.4), h)
                slant_bands(d, a, b, r, *bark_or_split(rnd))
                O.split_end(d, rnd, a[0], a[1], r * rnd.uniform(0.92, 1.05), tone=0.62 + rnd.uniform(-0.1, 0.1))
        h = base + len(courses) * rise + 1.2
        for u, v, up, long in ((18.0, 11.5, 0.4, 13.0), (4.0, 11.0, 0.2, 12.0), (17.0, 7.0, 0.0, 14.0), (3.0, 6.5, 0.5, 13.0), (10.0, 9.0, 3.2, 13.0), (18.0, 2.4, 0.2, 13.0),
                               (4.0, 2.2, 0.0, 12.0))[:THROWN[wood][1]]:
            a, b = p(u, v, h + up), p(u + long, v + rnd.uniform(-1.0, 1.0), h + up + rnd.uniform(-1.0, 0.8))
            slant_bands(d, a, b, r * 0.95, *bark_or_split(rnd))
            O.split_end(d, rnd, a[0], a[1], r * 0.95, tone=0.6)


def slant_front(d, coming, turn):
    view, bed = Slant(coming), BED
    p = view.p
    if coming:
        W.boards(d, p(0, WIDTH, bed + 1.4), p(0, 0, bed + 1.4), p(0, WIDTH, bed + 5.6), p(0, 0, bed + 5.6), 2, 0.4, [], 3, True)
        W.timber(d, [p(0, -0.6 + (WIDTH + 1.2) * k / 6, bed + 0.3) for k in range(7)], 2.9, 2.7, 0.4)
    W.boards(d, p(0, 0, bed + 1.6), p(LENGTH, 0, bed + 1.6), p(0, 0, bed + 5.6), p(LENGTH, 0, bed + 5.6), 2, 0.62, [], 4)
    W.timber(d, [p(-0.8 + (LENGTH + 1.6) * k / 8, 0, bed + 0.4 + 0.25 * math.sin(k * 1.7)) for k in range(9)], 2.9, 2.7, 0.56)
    slant_post(d, view, 0.4, WIDTH, bed - 0.6, bed + 16.0, 0.45)
    for u, lean in ((1.2, -0.4), (LENGTH / 2 + 0.8, 0.3), (LENGTH - 1.2, 0.5)):
        slant_post(d, view, u, -0.4, bed - 1.2, bed + 16.5, 0.6, lean)
    bucket(d, *p(LENGTH + 1.2 if coming else -1.2, 0.4, bed - 3.0))
    slant_wheel(d, view, -1.4, turn, 1.0)


def slant_shadow(coming, mirror):
    """The bed's ground and the wheels', pushed to the lower right."""
    view = Slant(coming)

    def draw(sd):
        def g(u, v, dx, dy):
            x, y = view.p(u, v)
            return ((SLANT_FRAME[0] - x if mirror else x) + dx, y + dy)
        over = (0.0, 9.0) if coming else (9.0, 0.0)
        sd.polygon(sc([g(u, v, 4.5, -0.5) for u, v in ((1 - over[0], 1.0), (LENGTH + over[1], 1.0), (LENGTH + over[1], WIDTH), (1 - over[0], WIDTH))]), fill=255)
        for v in (-1.4, WIDTH + 1.4):
            x, y = g(view.axle, v, 0, 0)
            sd.ellipse(sc([(x - 6.0, y - 2.6), (x + 9.5, y + 1.4)]), fill=255)
    return shadow_of(draw)


# ---- all of it ------------------------------------------------------------------

LAYERS = ("shadow", "pole", "back", "load", "front")
FACINGS = ("south", "southwest", "west", "northwest", "north", "northeast", "east", "southeast")
LOADS = [(w, b) for w in range(WOOD_LEVELS) for b in range(BOARD_LEVELS)]


def ground_of(facing):
    """The ground under the middle of the axle in a cart picture, in px."""
    if facing in ("west", "east"):
        x = FRONT + AXLE
        return (round(DENSITY * (x if facing == "west" else FRAME[0] - x)), round(DENSITY * (GROUND - 4.5)))
    if facing in ("south", "north"):
        return (round(DENSITY * MIDDLE), round(DENSITY * (END_AXLE - 1.0)))
    x = SLANT_AT[0] if facing in ("southeast", "northwest") else SLANT_FRAME[0] - SLANT_AT[0]
    return (round(DENSITY * x), round(DENSITY * SLANT_AT[1]))


def cart(facing):
    """{layer: [pictures]} of the cart going facing. The loads are in the order of
    LOADS."""
    side, end = facing in ("west", "east"), facing in ("south", "north")
    P.use_frame(*(FRAME if side else END_FRAME if end else SLANT_FRAME), density=DENSITY)
    mirror, coming = facing in ("east", "southwest", "northeast"), facing.startswith("south")

    def one(fn, *args):
        lay, d = new_layer()
        fn(d, *args)
        return finish(lay, mirror)
    if side:
        parts, args, shadow = (side_pole, side_back, side_load, side_front), (), side_shadow(mirror)
    elif end:
        parts, args, shadow = (end_pole, end_back, end_load, end_front), (coming,), end_shadow(coming)
    else:
        parts, args, shadow = (slant_pole, slant_back, slant_load, slant_front), (coming,), slant_shadow(coming, mirror)
    pole, back, load, front = parts
    stand = {"stand": [one(side_stand)]} if side else {}       # in the pole's place, in the yard at night
    return {"shadow": [shadow], "pole": [one(pole, *args)], **stand, "back": [one(back, *args, t) for t in range(TURNS)],
            "load": [one(load, *args, w, b) for w, b in LOADS], "front": [one(front, *args, t) for t in range(TURNS)]}


# ---- the sheet ------------------------------------------------------------------

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..")
SHEET = os.path.join(ROOT, "client", "assets", "ox-cart", "ox-cart.png")
TABLE = os.path.join(ROOT, "client", "scripts", "ox_cart_table.gd")
SHEET_W = 1024
WALK = 8


def oxen():
    """{name: [(picture, its top left from the pair's ground point)]}: each view's
    oxen behind the pole (side on only) and before it, walking and standing."""
    sys.path.insert(0, os.path.join(ROOT, "tools", "char-art", "target"))
    import ox
    # The ground point is the middle of the pair. The nearer hooves (row 63) are this
    # far below it, and side on an ox's middle is column 35.
    foot = {"west": 11, "east": 11, "south": 6, "north": 10}
    out = {}
    for facing, view in ox.VIEWS.items():
        coats = ("red", "dark") if facing != "east" else ("dark", "red")
        for name, count in (("walk", WALK), ("still", ox.STILL)):
            frames = [view(i, *coats, still=name == "still") for i in range(count)]
            for part, layer in enumerate(("back", "front")):
                got = []
                for f in frames:
                    px = f[part]
                    if not px:
                        break
                    if facing in ("west", "east"):
                        px = {((35 - x) if facing == "west" else x - 35, y): c for (x, y), c in px.items()}
                    x0, y0 = min(x for x, _ in px), min(y for _, y in px)
                    im = Image.new("RGBA", (max(x for x, _ in px) - x0 + 1, max(y for _, y in px) - y0 + 1))
                    for (x, y), c in px.items():
                        im.putpixel((x - x0, y - y0), B.rgb(c)[:3] + (255,))
                    got.append((im, (x0, y0 - 63 + foot[facing])))
                if got:
                    out["ox-%s-%s-%s" % (facing, layer, name)] = got
    return out


def pictures():
    out = oxen()
    for facing in FACINGS:
        gx, gy = ground_of(facing)
        for layer, ims in cart(facing).items():
            out["%s-%s" % (facing, layer)] = got = []
            for im in ims:
                box = im.getbbox()
                got.append((im.crop(box), (box[0] - gx, box[1] - gy)) if box else None)
    return out


def pack():
    """(the sheet, {name: [[x, y, w, h, left, top], ...]}): every picture once; an
    empty one has no size."""
    names = pictures()
    cuts = {}
    for got in names.values():
        for one in got:
            if one:
                cuts.setdefault((one[0].size, one[0].tobytes()), one[0])
    at, x, y, row = {}, 0, 0, 0
    for key, im in sorted(cuts.items(), key=lambda kv: (-kv[1].height, -kv[1].width, kv[0][1])):
        if x + im.width > SHEET_W:
            x, y, row = 0, y + row + 1, 0
        at[key] = (x, y)
        x, row = x + im.width + 1, max(row, im.height)
    sheet = Image.new("RGBA", (SHEET_W, y + row))
    for key, im in cuts.items():
        sheet.paste(im, at[key])
    table = {name: [[*at[(o[0].size, o[0].tobytes())], *o[0].size, *o[1]] if o else [0, 0, 0, 0, 0, 0] for o in got] for name, got in names.items()}
    return sheet, table


def table_text(table):
    lines = ["class_name OxCartTable", "## Where each picture of the ox cart is on its sheet (LLM-1578).",
             "## GENERATED by tools/landscape-art/ox_cart.py: paint again rather than edit it.", "##",
             "## Each is [x, y, w, h, left, top]: its place on the sheet, and its top left corner",
             "## from the ground point (the middle of the pair of oxen; the middle of the axle).", "",
             "const SHEET := \"res://assets/ox-cart/ox-cart.png\"", "const TURNS := %d" % TURNS, "const WALK := %d" % WALK,
             "const WOOD_LEVELS := %d" % WOOD_LEVELS, "const BOARD_LEVELS := %d" % BOARD_LEVELS, "", "const CELLS := {"]
    lines += ["    \"%s\": %s," % (name, json.dumps(cells)) for name, cells in table.items()]
    return "\n".join(lines + ["}", ""])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", help="write ox-cart.png and ox_cart_table.gd here, not into the client")
    ap.add_argument("--check", action="store_true", help="write nothing; fail when the client's files are not what this paints")
    a = ap.parse_args()
    sheet, table = pack()
    text = table_text(table)
    sheet_at = os.path.join(a.out, "ox-cart.png") if a.out else SHEET
    table_at = os.path.join(a.out, "ox_cart_table.gd") if a.out else TABLE
    if a.check:
        old = Image.open(sheet_at).convert("RGBA")
        same = old.size == sheet.size and old.tobytes() == sheet.tobytes() and open(table_at, encoding="utf-8").read() == text
        print("the client's files are up to date" if same else "OUT OF DATE: run tools/landscape-art/ox_cart.py")
        sys.exit(0 if same else 1)
    os.makedirs(os.path.dirname(sheet_at), exist_ok=True)
    sheet.save(sheet_at, optimize=True)
    with open(table_at, "w", encoding="utf-8", newline="\n") as fh:
        fh.write(text)
    print("%d pictures, sheet %dx%d" % (sum(len(v) for v in table.values()), *sheet.size))


if __name__ == "__main__":
    main()
