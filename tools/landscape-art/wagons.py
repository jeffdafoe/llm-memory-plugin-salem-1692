"""Paints salem's wagons (LLM-968): the Wagon, the Covered Wagon and the
Cart. Every pixel is drawn here, no pack art.

    python tools/landscape-art/wagons.py
    python tools/landscape-art/wagons.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/wagons.py --check     # margins, sizes, a fresh paint

Writes client/assets/trees/wagons.png (wagon, covered wagon; 192x192
frames) and cart.png (128x96), drawn at twice the pack art's size and shown
at render_scale 1 (the same size in the world, twice the detail).

Seen corner-on like the buildings: the wagon's long side runs back up-left
along the lit face, its front end faces down-right in shade, and the tongue
runs out of the front and rests on the ground. The anchor is the middle of
the box's ground, so the footprint sits round it.

THE WAGON: a plain oak box wagon, its sides two boards high between
standards, on four iron-tyred spoked wheels, the rear pair taller than the
front; the bed's floor boards show inside.

THE COVERED WAGON: the same wagon, loaded and travelled (Jeff, 2026-12-04),
and turned counterclockwise from the stalls' angle. A linen cover hangs between
uneven hoops and is roped to the sides; its front is drawn open on the load; a
water barrel, a bucket and a coil of rope hang on it; the tongue is a thick,
bent timber with a crossbar for the harness.

THE CART: a two-wheeled handcart, a small box on one axle, two handles out
of the front resting on the ground and a leg under its front.

From period farm wagons and carts of England and New England (box wagons,
tilts of linen or canvas over bows, handcarts on two wheels).
"""

import argparse
import math
import os
import random
import re
import sys

from PIL import Image, ImageDraw

import build as B
import plants as P
import fences as F
import camp as C

OUT_DIR = B.OUT_DIR
DENSITY = 2

WOOD = F.WOOD
CUT = F.CUT
IRON = F.IRON
# Weathered oak, grey-brown.
OAK = ["1e1612", "302218", "46321f", "5e4428", "785833", "906c40", "a8845a"]
LINEN = ["4e4636", "6a604c", "877c64", "a49880", "bfb49a", "d6ccb2", "e8e0c8"]
ROPE = ["4a3a22", "6e5a38", "94804e", "b8a46c"]
# The wheels: ash, paler and yellower than the oak box, so they stand off it.
WHEELWOOD = ["3a2e1e", "5a4830", "7e6844", "a08a5e", "bea87a", "d6c296"]
DARK = ["0e0c0a", "1a1612", "262018"]
PALETTE = OAK + WOOD + CUT + IRON + LINEN + ROPE + DARK + WHEELWOOD

# The angled view's ground axes, as the stalls and the camp: A runs from the
# near corner to the left one, BV from the near corner to the right one
# (pack px each).
A = (-1.0, -0.86)
BV = (1.0, -0.46)


def scaled(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


class Box:
    """A wagon box: u runs from the front end (0) back to the rear (L)
    along A, v across from the near side (0) to the far one (Wd) along BV;
    the box's ground middle sits on the anchor. axes are the ground axes it
    stands on; ahat is the first one's direction on the screen."""

    def __init__(self, anchor, L, Wd, axes=(A, BV)):
        self.L, self.Wd, self.axes = L, Wd, axes
        a, bv = axes
        self.ahat = (a[0] / math.hypot(*a), a[1] / math.hypot(*a))
        self.near = (anchor[0] - (L / 2) * a[0] - (Wd / 2) * bv[0],
                     anchor[1] - (L / 2) * a[1] - (Wd / 2) * bv[1])

    def p(self, u, v, h=0.0):
        n, (a, bv) = self.near, self.axes
        return (n[0] + u * a[0] + v * bv[0], n[1] + u * a[1] + v * bv[1] - h)


def quad(d, pts, col):
    d.polygon(scaled(pts), fill=col)


def wheel(d, box, u, v, r, tone, spokes=8):
    """A spoked wheel standing in the plane of the long side: an iron tyre,
    the wooden felloes, spokes and a hub, open between the spokes."""
    S = P.S
    c = box.p(u, v, r)

    def ring(rad, n=36):
        return [(c[0] + rad * math.cos(t) * box.ahat[0], c[1] + rad * math.cos(t) * box.ahat[1] - rad * math.sin(t))
                for t in (2 * math.pi * k / n for k in range(n))]
    # The tyre and the felloes as rings: between the spokes the wheel is
    # open, and whatever stands behind it shows through. A dark edge round
    # the tyre keeps the wheel off the boards behind it.
    edge = ring(r + 0.15)
    d.line(scaled(edge + edge[:1]), fill=B.ramp(DARK, 0.4), width=max(1, int(0.6 * P.S)))
    tyre = ring(r - 0.45)
    d.line(scaled(tyre + tyre[:1]), fill=B.ramp(IRON, 0.3 * tone + 0.15), width=max(1, int(0.9 * P.S)))
    fel = ring(r - 1.6)
    d.line(scaled(fel + fel[:1]), fill=B.ramp(WHEELWOOD, 0.42 * tone + 0.1), width=max(1, int(1.6 * P.S)))
    inner = ring(r - 2.45)
    d.line(scaled(inner + inner[:1]), fill=B.ramp(WHEELWOOD, 0.3 * tone + 0.05), width=max(1, int(0.35 * P.S)))
    for k in range(spokes):
        t = 2 * math.pi * (k + 0.25) / spokes
        e = (c[0] + (r - 1.6) * math.cos(t) * box.ahat[0], c[1] + (r - 1.6) * math.cos(t) * box.ahat[1] - (r - 1.6) * math.sin(t))
        d.line(scaled([c, e]), fill=B.ramp(WHEELWOOD, 0.48 * tone + 0.16), width=max(1, int(0.95 * S)))
    hr = r * 0.22
    d.ellipse(((c[0] - hr) * S, (c[1] - hr) * S, (c[0] + hr) * S, (c[1] + hr) * S), fill=B.ramp(WHEELWOOD, 0.36 * tone + 0.16))
    d.ellipse(((c[0] - hr * 0.45) * S, (c[1] - hr * 0.45) * S, (c[0] + hr * 0.45) * S, (c[1] + hr * 0.45) * S),
              fill=B.ramp(IRON, 0.5))
    # The lit rim along the tyre's upper left.
    top = [p for p in ring(r - 0.3, 48)][12:30]
    d.line(scaled(top), fill=B.ramp(IRON, 0.8 * tone + 0.15), width=max(1, int(0.4 * S)))


def boards(d, a0, a1, b0, b1, n, tone, lines, seed=0, nails=False):
    """A boarded face from edge a0-a1 (bottom) to b0-b1 (top): each of the n
    boards its own shade with grain and a knot or two, a lit bevel along its
    top edge and a dark seam under it, then the standards (upright posts)
    at each t in lines, nailed through each board when nails."""
    rnd = random.Random(seed)
    for k in range(n):
        t0, t1 = k / n, (k + 1) / n
        bt = tone + rnd.uniform(-0.07, 0.07)
        quad(d, [lerp(a0, b0, t0), lerp(a1, b1, t0), lerp(a1, b1, t1), lerp(a0, b0, t1)], B.ramp(OAK, bt))
        for _ in range(9):
            t = t0 + (t1 - t0) * rnd.uniform(0.15, 0.85)
            s0 = rnd.uniform(0.0, 0.75)
            s1 = min(1.0, s0 + rnd.uniform(0.12, 0.4))
            row0, row1 = lerp(a0, b0, t), lerp(a1, b1, t)
            d.line(scaled([lerp(row0, row1, s0), lerp(row0, row1, s1)]),
                   fill=B.ramp(OAK, bt + rnd.choice((-0.16, -0.12, 0.1))), width=max(1, int(0.3 * P.S)))
        for _ in range(rnd.choice((0, 1, 1, 2))):
            t = t0 + (t1 - t0) * rnd.uniform(0.35, 0.65)
            q = lerp(lerp(a0, b0, t), lerp(a1, b1, t), rnd.uniform(0.1, 0.9))
            d.ellipse(((q[0] - 0.55) * P.S, (q[1] - 0.35) * P.S, (q[0] + 0.55) * P.S, (q[1] + 0.35) * P.S),
                      fill=B.ramp(OAK, bt - 0.26))
        if k > 0:
            d.line(scaled([lerp(a0, b0, t0), lerp(a1, b1, t0)]), fill=B.ramp(OAK, tone - 0.34),
                   width=max(1, int(0.45 * P.S)))
        d.line(scaled([lerp(a0, b0, t1 - 0.06), lerp(a1, b1, t1 - 0.06)]), fill=B.ramp(OAK, bt + 0.14),
               width=max(1, int(0.3 * P.S)))
    for t in lines:
        d.line(scaled([lerp(a0, a1, t), lerp(b0, b1, t)]), fill=B.ramp(OAK, tone - 0.28),
               width=max(1, int(1.3 * P.S)))
        d.line(scaled([lerp(a0, a1, t + 0.014), lerp(b0, b1, t + 0.014)]), fill=B.ramp(OAK, tone + 0.16),
               width=max(1, int(0.35 * P.S)))
        if nails:
            for k in range(n):
                q = lerp(lerp(a0, a1, t + 0.006), lerp(b0, b1, t + 0.006), (k + 0.5) / n)
                d.rectangle(((q[0] - 0.3) * P.S, (q[1] - 0.3) * P.S, (q[0] + 0.3) * P.S, (q[1] + 0.3) * P.S),
                            fill=B.ramp(IRON, 0.55))


def box_shadow(sd, box, h):
    """The cast shadow, the light from the upper left: the box's ground and
    its top pushed down-right."""
    g = [box.p(0, 0), box.p(box.L, 0), box.p(box.L, box.Wd), box.p(0, box.Wd)]
    off = (h * 0.42, h * 0.12)
    for poly in (g, [(x + off[0], y + off[1]) for x, y in g]):
        sd.polygon(scaled(poly), fill=255)
    for i in range(4):
        a, b = g[i], g[(i + 1) % 4]
        sd.polygon(scaled([a, b, (b[0] + off[0], b[1] + off[1]), (a[0] + off[0], a[1] + off[1])]), fill=255)


def paint_running_gear(d, box, bed, wheels, tongue):
    """The far wheels and the tongue, all behind the box."""
    for u, r in wheels:
        wheel(d, box, u, box.Wd + 1.2, r, 0.7)
    if tongue:
        # The tongue: out of the front, under the bed, its tip on the ground.
        root = box.p(3.0, box.Wd / 2, bed - 1.2)
        tip = box.p(-tongue, box.Wd / 2, 0.8)
        d.line(scaled([root, tip]), fill=B.ramp(OAK, 0.42), width=int(1.8 * P.S))
        d.line(scaled([(root[0], root[1] - 0.6), (tip[0], tip[1] - 0.5)]), fill=B.ramp(OAK, 0.62),
               width=max(1, int(0.45 * P.S)))
        # The iron ring at its end, for the yoke.
        d.ellipse(((tip[0] - 1.0) * P.S, (tip[1] - 1.4) * P.S, (tip[0] + 1.0) * P.S, (tip[1] + 0.2) * P.S),
                  outline=B.ramp(IRON, 0.6), width=max(1, int(0.4 * P.S)))


def paint_body(d, box, bed, side):
    """The open box: its floor inside, the far inner walls, then the two
    near outer faces and the rim."""
    L, Wd = box.L, box.Wd
    top = bed + side
    p = box.p
    # Inside: the floor boards, then the far side's and the tailboard's
    # inner faces (lit: they face the viewer).
    boards(d, p(0, 0, bed + 0.6), p(L, 0, bed + 0.6), p(0, Wd, bed + 0.6), p(L, Wd, bed + 0.6), 5, 0.4, [], 5)
    boards(d, p(0, Wd, bed + 0.6), p(L, Wd, bed + 0.6), p(0, Wd, top), p(L, Wd, top), 3, 0.5, [0.03, 0.36, 0.66, 0.97], 1)
    boards(d, p(L, 0, bed + 0.6), p(L, Wd, bed + 0.6), p(L, 0, top), p(L, Wd, top), 3, 0.42, [], 2)
    # The outer faces: the front end in shade, the near long side lit.
    boards(d, p(0, Wd, bed), p(0, 0, bed), p(0, Wd, top), p(0, 0, top), 3, 0.4, [0.5], 3, True)
    boards(d, p(0, 0, bed), p(L, 0, bed), p(0, 0, top), p(L, 0, top), 3, 0.66, [0.03, 0.36, 0.66, 0.97], 4, True)
    # The bed's edge under the side, dark.
    d.line(scaled([p(0, 0, bed), p(L, 0, bed)]), fill=B.ramp(OAK, 0.25), width=max(1, int(0.8 * P.S)))
    d.line(scaled([p(0, Wd, bed), p(0, 0, bed)]), fill=B.ramp(OAK, 0.15), width=max(1, int(0.8 * P.S)))
    # The corner posts, the near one catching the light on its left edge,
    # and the iron straps that bind the corners.
    for (u, v), tone in (((0, 0), 0.3), ((L, 0), 0.4), ((0, Wd), 0.22)):
        d.line(scaled([p(u, v, bed - 0.6), p(u, v, top + 0.5)]), fill=B.ramp(OAK, tone), width=max(1, int(1.1 * P.S)))
    d.line(scaled([p(0.4, 0, bed - 0.6), p(0.4, 0, top + 0.5)]), fill=B.ramp(OAK, 0.8), width=max(1, int(0.35 * P.S)))
    for h in (bed + 1.2, top - 1.0):
        d.line(scaled([p(4.0, 0, h), p(0, 0, h), p(0, 3.5, h)]), fill=B.ramp(IRON, 0.3), width=max(1, int(0.75 * P.S)))
        d.line(scaled([p(L - 4.0, 0, h), p(L, 0, h)]), fill=B.ramp(IRON, 0.35), width=max(1, int(0.75 * P.S)))
    # The rim: the side boards' top edges, lit.
    d.line(scaled([p(0, 0, top), p(L, 0, top), p(L, Wd, top), p(0, Wd, top), p(0, 0, top)]),
           fill=B.ramp(OAK, 0.85), width=max(1, int(0.45 * P.S)))


# ---------------------------------------------------------------- pieces

WAGON_FRAME = (96, 96)
WAGON_ANCHOR = (44.0, 58.0)     # the box's ground middle, in the 96x96 frame
WAGON_BOX = (40.0, 17.0)        # the box's length (along A) and width (along BV)
CART_FRAME = (64, 48)
CART_ANCHOR = (26.0, 27.0)


def paint_wagon():
    P.use_frame(*WAGON_FRAME, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    d, sd = ImageDraw.Draw(lay), ImageDraw.Draw(shade)
    box = Box(WAGON_ANCHOR, *WAGON_BOX)
    bed, side = 9.5, 8.5
    wheels = [(8.0, 8.0), (box.L - 8.5, 9.5)]
    box_shadow(sd, box, bed + side)
    paint_running_gear(d, box, bed, wheels, 14.0)
    paint_body(d, box, bed, side)
    for u, r in wheels:
        wheel(d, box, u, -1.4, r, 1.0)
    return F.shrink_shaded(lay, shade, PALETTE)


def paint_cart():
    P.use_frame(*CART_FRAME, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    d, sd = ImageDraw.Draw(lay), ImageDraw.Draw(shade)
    box = Box(CART_ANCHOR, 14.0, 11.0)
    bed, side = 6.5, 4.5
    box_shadow(sd, box, bed + side)
    p = box.p
    # The far wheel, the far handle, the front leg.
    wheel(d, box, box.L / 2, box.Wd + 1.0, 6.0, 0.45, 6)
    d.line(scaled([p(2.0, box.Wd - 1.2, bed + 0.4), p(-7.0, box.Wd - 1.2, 0.8)]), fill=B.ramp(OAK, 0.4),
           width=int(1.0 * P.S))
    d.line(scaled([p(1.2, box.Wd / 2, bed), p(1.2, box.Wd / 2, 0.0)]), fill=B.ramp(OAK, 0.35), width=int(0.9 * P.S))
    paint_body(d, box, bed, side)
    wheel(d, box, box.L / 2, -1.2, 6.0, 1.0, 6)
    # The near handle over everything, out of the front to the ground.
    a, b = p(2.0, 1.2, bed + 0.4), p(-7.0, 1.2, 0.8)
    d.line(scaled([a, b]), fill=B.ramp(OAK, 0.55), width=int(1.0 * P.S))
    d.line(scaled([(a[0], a[1] - 0.35), (b[0], b[1] - 0.35)]), fill=B.ramp(OAK, 0.8), width=max(1, int(0.35 * P.S)))
    return F.shrink_shaded(lay, shade, PALETTE)


# ---------------------------------------------------------------- the covered wagon

# The covered wagon stands turned from the other wagons (Jeff, 2026-12-04: at the
# stalls' angle it "looks weird"): its ground axes are theirs turned TURN degrees
# counterclockwise on the ground, which the view shows foreshortened by GROUND_Y.
TURN = 15.0
GROUND_Y = math.sqrt(A[1] * BV[1])      # what makes A and BV square on the ground


def turned(axis, degrees):
    x, y = axis[0], -axis[1] / GROUND_Y
    c, s = math.cos(math.radians(degrees)), math.sin(math.radians(degrees))
    return x * c - y * s, -(x * s + y * c) * GROUND_Y


COVERED_AXES = (turned(A, TURN), turned(BV, TURN))
COVERED_PALETTE = PALETTE + C.MUD + C.MADDER + C.HEMP + F.STONE

# The hoops, from the rear (0) to the front (1), each bent to its own height:
# the linen hangs between them.
HOOPS = ((0.0, 16.6), (0.30, 15.4), (0.65, 17.4), (1.0, 16.2))
SAG = 2.1
ROPES = 4                               # spans between the ropes that tie the cover down
# The points the cover's folds fan out from: each rope, at the near hem.
PULLS = [(40.0 * k / ROPES, 27.0, 9, 0.15, 8) for k in range(ROPES + 1)]


def hoop_at(a):
    """The cover's height at a, and how far it is between two hoops (0..1)."""
    for (a0, h0), (a1, h1) in zip(HOOPS, HOOPS[1:]):
        if a <= a1:
            s = (a - a0) / (a1 - a0)
            return h0 + (h1 - h0) * s, s
    return HOOPS[-1][1], 1.0


def cover_of(box, top):
    """The linen cover as a surface: a from the rear (0) to the front (1), b from
    the far hem (0) over the top to the near one (1)."""
    def cover(a, b):
        h, s = hoop_at(a)
        hang = math.sin(math.pi * s)
        arc = max(0.0, math.sin(math.pi * b))
        half = box.Wd / 2 + 0.7 - 0.9 * hang * arc
        lift = 1.5 * b ** 10 * abs(math.sin(math.pi * ROPES * a))       # the hem rides up between its ropes
        return box.p(box.L - 0.6 - (box.L - 1.8) * a, box.Wd / 2 + half * math.cos(math.pi * b),
                     top - 0.8 + (h - SAG * hang) * arc + lift)
    return cover


def cover_tone(a, b):
    _, s = hoop_at(a)
    ribs = 0.12 * math.exp(-(min(s, 1 - s) / 0.1) ** 2) - 0.09 * math.sin(math.pi * s)
    return 0.46 + 0.26 * math.sin(math.pi * b) - 0.15 * math.cos(math.pi * b) + ribs + C.folds(a * 40, b * 27, PULLS)


def rounded(d, x, y, w, h, col):
    d.ellipse(((x - w / 2) * P.S, (y - h) * P.S, (x + w / 2) * P.S, y * P.S), fill=col)


def barrel(d, x, base, w, h):
    """A small barrel of pale new staves, so it stands off the oak: bulging, two
    iron hoops, lit on the left, its lid seen a little from above."""
    S = P.S
    sides = [(x - w / 2 * (0.8 + 0.2 * math.sin(math.pi * k / 8)), base - h * k / 8) for k in range(9)]
    d.polygon(scaled(sides + [(2 * x - q[0], q[1]) for q in sides[::-1]]), fill=B.ramp(WHEELWOOD, 0.5))
    d.polygon(scaled(sides + [(q[0] + w * 0.3, q[1]) for q in sides[::-1]]), fill=B.ramp(WHEELWOOD, 0.8))
    d.polygon(scaled([(2 * x - q[0], q[1]) for q in sides] + [(2 * x - q[0] - w * 0.22, q[1]) for q in sides[::-1]]), fill=B.ramp(WHEELWOOD, 0.2))
    d.ellipse(((x - w * 0.4) * S, (base - h - 1.0) * S, (x + w * 0.4) * S, (base - h + 1.0) * S), fill=B.ramp(WHEELWOOD, 0.1))
    d.ellipse(((x - w * 0.32) * S, (base - h - 0.7) * S, (x + w * 0.32) * S, (base - h + 0.7) * S), fill=B.ramp(WHEELWOOD, 0.95))
    for t in (0.24, 0.76):
        bulge = w / 2 * (0.8 + 0.2 * math.sin(math.pi * t))
        d.line(scaled([(x - bulge, base - h * t), (x, base - h * t + 0.5), (x + bulge, base - h * t)]), fill=B.ramp(IRON, 0.2), width=max(1, int(0.7 * S)))


def paint_front(d, box, top, cover):
    """The cover drawn open at the front: the load inside (a crate, a barrel and
    two sacks against the dark), then the gathered linen round the opening."""
    S = P.S
    arch = [cover(1.0, k / 24) for k in range(25)]
    c = lerp(arch[0], arch[-1], 0.5)
    c = (c[0], c[1] - 1.0)
    inner = [lerp(c, q, 0.80) for q in arch]
    d.polygon(scaled(arch), fill=B.ramp(LINEN, 0.5))
    d.polygon(scaled(inner), fill=B.ramp(DARK, 0.5))

    def at(v, h):
        return box.p(1.2, v * box.Wd, top + h)
    x, y = at(0.66, 0.2)
    d.polygon(scaled([(x - 2.4, y), (x + 2.2, y - 2.0), (x + 2.2, y - 8.2), (x - 2.4, y - 6.4)]), fill=B.ramp(WOOD, 0.62))
    for k in (0.33, 0.66):
        d.line(scaled([(x - 2.4, y - 6.4 * k), (x + 2.2, y - 2.0 - 6.2 * k)]), fill=B.ramp(WOOD, 0.2), width=max(1, int(0.5 * S)))
    x, y = at(0.36, 0.4)
    barrel(d, x, y, 5.0, 7.0)
    for v, w, tone in ((0.2, 4.6, 0.62), (0.56, 5.0, 0.78)):
        x, y = at(v, -0.2)
        rounded(d, x, y, w, 4.4, B.ramp(C.HEMP, tone))
        rounded(d, x - 0.5, y - 1.2, w * 0.55, 2.4, B.ramp(C.HEMP, tone + 0.2))
    # The linen gathered round the opening: creases from its edge, and the two
    # sides tied back.
    for k in range(1, 24):
        d.line(scaled([inner[k], lerp(inner[k], arch[k], 0.85)]), fill=B.ramp(LINEN, 0.3 if k % 2 else 0.78), width=max(1, int(0.5 * S)))
    for k in (2, 22):
        q = lerp(inner[k], arch[k], 0.35)
        d.ellipse(((q[0] - 1.3) * S, (q[1] - 2.1) * S, (q[0] + 1.3) * S, (q[1] + 2.1) * S), fill=B.ramp(LINEN, 0.72))
        d.line(scaled([(q[0] - 1.3, q[1]), (q[0] + 1.3, q[1])]), fill=B.ramp(ROPE, 0.2), width=max(1, int(0.8 * S)))
    d.line(scaled(arch), fill=B.ramp(LINEN, 0.95), width=max(1, int(0.5 * S)))


def timber(d, pts, w0, w1, tone):
    """A hewn timber along pts, w0 thick at its start and w1 at its end, lit along
    its top."""
    n, top, bot, lit = len(pts), [], [], []
    for i, (x, y) in enumerate(pts):
        a, b = pts[max(0, i - 1)], pts[min(n - 1, i + 1)]
        size = math.hypot(b[0] - a[0], b[1] - a[1]) or 1.0
        nx, ny = (b[1] - a[1]) / size, -(b[0] - a[0]) / size
        if ny > 0:
            nx, ny = -nx, -ny
        half = (w0 + (w1 - w0) * i / (n - 1)) / 2 * (1 + 0.1 * math.sin(i * 1.9))      # adzed, not turned
        top.append((x + nx * half, y + ny * half))
        bot.append((x - nx * half, y - ny * half))
        lit.append((x + nx * half * 0.3, y + ny * half * 0.3))
    d.polygon(scaled(top + bot[::-1]), fill=B.ramp(OAK, tone - 0.22))
    d.polygon(scaled(top + lit[::-1]), fill=B.ramp(OAK, tone + 0.2))


def paint_tongue(d, box, bed):
    """The tongue the oxen pull on: a thick hewn pole that drops from the front
    axle and bends along the ground, braced to the wagon's front on both sides, with the
    harness's crossbar and an iron-bound end."""
    S = P.S
    mid = box.Wd / 2

    def along(t):
        return box.p(2.0 - 14.0 * t, mid - 1.3 * math.sin(math.pi * t), 1.6 + (bed - 3.4) * (1 - t) ** 1.9)
    for v in (mid - 6.0, mid + 6.0):        # the braces
        a, b = box.p(1.0, v, bed - 2.0), along(0.42)
        timber(d, [lerp(a, b, k / 4) for k in range(5)], 1.4, 1.2, 0.3)
    timber(d, [along(k / 12) for k in range(13)], 3.6, 2.5, 0.6)
    # The crossbar, pinned over the tongue, a hook at each end.
    x, y = along(0.5)
    across = box.axes[1]
    ends = [(x + across[0] * k, y + across[1] * k - 1.4) for k in (-5.6, 5.6)]
    # Paler than the tongue, with its shadow on it, so it reads as lying across.
    d.line(scaled([(q[0] + 0.3, q[1] + 1.3) for q in ends]), fill=B.ramp(OAK, 0.05), width=max(1, int(1.1 * S)))
    d.line(scaled(ends), fill=B.ramp(WHEELWOOD, 0.35), width=max(1, int(2.2 * S)))
    d.line(scaled([(q[0] - 0.2, q[1] - 0.5) for q in ends]), fill=B.ramp(WHEELWOOD, 0.85), width=max(1, int(0.9 * S)))
    for q in ends:
        d.ellipse(((q[0] - 0.8) * S, (q[1] - 0.2) * S, (q[0] + 0.8) * S, (q[1] + 1.7) * S), outline=B.ramp(IRON, 0.35), width=max(1, int(0.6 * S)))
    d.ellipse(((x - 0.6) * S, (y - 2.0) * S, (x + 0.6) * S, (y - 0.8) * S), fill=B.ramp(IRON, 0.8))
    # The iron band and the ring at its end.
    a, b = along(0.9), along(1.0)
    d.line(scaled([(a[0] + 0.7, a[1] - 1.4), (a[0] - 0.5, a[1] + 1.3)]), fill=B.ramp(IRON, 0.3), width=max(1, int(0.9 * S)))
    d.ellipse(((b[0] - 0.4) * S, (b[1] - 1.1) * S, (b[0] + 2.0) * S, (b[1] + 1.3) * S), outline=B.ramp(IRON, 0.45), width=max(1, int(0.7 * S)))


def muddy(d, rnd, box, u, v, r):
    """Dried mud on a wheel's tyre, thickest where it meets the ground."""
    c = box.p(u, v, r)
    for _ in range(22):
        t = math.radians(rnd.gauss(270, 40))
        q = (c[0] + (r - 0.9) * math.cos(t) * box.ahat[0], c[1] + (r - 0.9) * math.cos(t) * box.ahat[1] - (r - 0.9) * math.sin(t))
        s = rnd.uniform(0.4, 0.95)
        d.ellipse(((q[0] - s) * P.S, (q[1] - s) * P.S, (q[0] + s) * P.S, (q[1] + s) * P.S), fill=B.ramp(C.MUD, rnd.uniform(0.4, 0.99)))


def paint_covered(seed=1692):
    P.use_frame(*WAGON_FRAME, density=DENSITY)
    S = P.S
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    d, sd = ImageDraw.Draw(lay), ImageDraw.Draw(shade)
    rnd = random.Random(seed)
    box = Box(WAGON_ANCHOR, *WAGON_BOX, axes=COVERED_AXES)
    p = box.p
    bed, side = 9.5, 8.5
    top = bed + side
    wheels = [(8.0, 8.0), (box.L - 8.5, 9.5)]
    box_shadow(sd, box, top + 17.0)
    paint_running_gear(d, box, bed, wheels, 0)
    paint_tongue(d, box, bed)
    paint_body(d, box, bed, side)
    # One newer board in the side, and mud thrown up along the lower ones.
    quad(d, [p(14.4, 0, top - 2.6), p(26.4, 0, top - 2.6), p(26.4, 0, top - 0.5), p(14.4, 0, top - 0.5)], B.ramp(CUT, 0.45))
    d.line(scaled([p(15, 0, top - 1.5), p(25, 0, top - 1.7)]), fill=B.ramp(CUT, 0.1), width=max(1, int(0.4 * S)))
    C.grime(d, rnd, lambda a, b: p(box.L * a, 0, top - side * b), (0.0, 1.0))
    C.grime(d, rnd, lambda a, b: p(0, box.Wd * a, top - side * b), (0.0, 1.0))
    # The cover: folds, three seams, two patches, rain stains below the hoops.
    cover = cover_of(box, top)
    C.drape(d, cover, cover_tone, n=60)
    for a in (0.15, 0.48, 0.83):
        C.seam(d, cover, (a, 0.35), (a + 0.01, 0.99), 0.62)
    C.patch(d, cover, [(0.54, 0.62), (0.62, 0.61), (0.625, 0.77), (0.55, 0.78)], C.MADDER, 0.75)
    C.patch(d, cover, [(0.20, 0.74), (0.265, 0.75), (0.26, 0.87), (0.205, 0.86)], C.HEMP, 0.45)
    for _ in range(9):
        a, b = rnd.uniform(0.04, 0.96), rnd.uniform(0.5, 0.66)
        d.line(scaled([cover(a, b), cover(a + rnd.uniform(-0.01, 0.01), b + rnd.uniform(0.08, 0.2))]), fill=B.ramp(LINEN, 0.52), width=max(1, int(0.5 * S)))
    d.line(scaled([cover(k / 48, 1.0) for k in range(49)]), fill=B.ramp(LINEN, 0.22), width=max(1, int(0.7 * S)))
    for k in range(ROPES + 1):
        a = min(0.985, max(0.015, k / ROPES))
        q = cover(a, 1.0)
        d.line(scaled([q, (q[0], q[1] + 3.2)]), fill=B.ramp(ROPE, 0.8), width=max(1, int(0.6 * S)))
    paint_front(d, box, top, cover)
    # The near wheels, muddy, and a stone wedged under the rear one.
    for u, r in wheels:
        wheel(d, box, u, -1.4, r, 1.0)
        muddy(d, rnd, box, u, -1.4, r)
    x, y = p(wheels[1][0] - 3.6, -1.8)
    sd.ellipse(((x - 1.5) * S, (y - 0.8) * S, (x + 3.8) * S, (y + 0.9) * S), fill=255)
    rounded(d, x, y + 0.4, 4.6, 3.2, B.ramp(F.STONE, 0.4))
    rounded(d, x - 0.5, y - 0.8, 3.0, 1.8, B.ramp(F.STONE, 0.75))
    # Lashed on and hung up: a water barrel on the side, a bucket under the bed,
    # a coil of rope on the front.
    x, y = p(18.0, -2.4, bed - 0.6)
    d.line(scaled([(x - 3.6, y + 0.3), (x + 3.6, y + 0.3)]), fill=B.ramp(OAK, 0.1), width=max(1, int(1.1 * S)))
    barrel(d, x, y, 6.4, 8.0)
    d.line(scaled([(x - 3.4, y - 4.4), (x + 3.4, y - 4.0)]), fill=B.ramp(ROPE, 0.9), width=max(1, int(0.6 * S)))
    x, y = p(24.4, -0.6, 2.4)
    d.line(scaled([p(24.4, -0.6, bed), (x, y - 3.2)]), fill=B.ramp(ROPE, 0.6), width=max(1, int(0.5 * S)))
    d.polygon(scaled([(x - 1.9, y - 3.4), (x + 1.9, y - 3.4), (x + 1.4, y), (x - 1.4, y)]), fill=B.ramp(OAK, 0.7))
    d.line(scaled([(x - 1.8, y - 2.3), (x + 1.8, y - 2.3)]), fill=B.ramp(IRON, 0.3), width=max(1, int(0.5 * S)))
    # The coil hangs slack and uneven, its loose end dangling, so it doesn't read as a wheel.
    x, y = p(-0.3, box.Wd * 0.62, top - 4.0)
    for dx, dy, rx, ry, tone in ((0.3, 0.5, 1.5, 2.9, 0.35), (-0.3, 0.0, 1.8, 2.5, 0.6)):
        d.ellipse(((x + dx - rx) * S, (y + dy - ry) * S, (x + dx + rx) * S, (y + dy + ry) * S), outline=B.ramp(ROPE, tone), width=max(1, int(0.7 * S)))
    d.line(scaled([(x + 1.2, y + 1.6), (x + 1.9, y + 3.2), (x + 1.5, y + 5.0)]), fill=B.ramp(ROPE, 0.6), width=max(1, int(0.7 * S)))
    return F.shrink_shaded(lay, shade, COVERED_PALETTE)


# ---------------------------------------------------------------- sheets

def row(frames):
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


SHEETS = {
    "wagons": lambda: row([paint_wagon(), paint_covered()]),
    "cart": lambda: row([paint_cart()]),
}
# Frame size and the exact number of frames each sheet holds (the migration's
# rects index into these).
FRAMES = {"wagons": (192, 192, 2), "cart": (128, 96, 1)}

MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-968j-painted-wagons_up.sql")
# The wagons' footprint in the migration (left, right, top, bottom tiles round
# the anchor tile).
WAGON_FOOTPRINT = (2, 2, 1, 1)


# Each asset the migration writes: its id, sheet, frame on that sheet, anchor
# and frame (pack px), footprint and whether it is an obstacle.
ASSETS = (
    ("Wagon", "7e10da69-cdc2-4c48-9b9b-b4ad10dc839c", "wagons", 0, WAGON_ANCHOR, WAGON_FRAME, WAGON_FOOTPRINT, True),
    ("Covered Wagon", "3500f9ce-59be-45c1-9917-50bf0e232f4e", "wagons", 1, WAGON_ANCHOR, WAGON_FRAME, WAGON_FOOTPRINT,
     True),
    ("Cart", "11483134-ab6c-4fe3-9b41-83bb29663d80", "cart", 0, CART_ANCHOR, CART_FRAME, (0, 0, 0, 0), False),
)


def migration_rows(text):
    """The migration's llm968j_asset rows, by asset id, each with its
    comments dropped and its whitespace collapsed."""
    m = re.search(r"INSERT INTO llm968j_asset VALUES(.*?);", text, re.S)
    if not m:
        return {}
    body = re.sub(r"--[^\n]*", "", m.group(1))
    body = " ".join(body.split())
    return {r.group(1): r.group(0) for r in re.finditer(r"\('([0-9a-f-]{36})'[^)]*\)", body)}


def expected_row(asset_id, sheet, frame, anchor, frame_size, footprint, obstacle):
    fw, fh, _ = FRAMES[sheet]
    return ("('%s', 'res://assets/trees/%s.png', %d, %d, %d, %.1f::double precision / %d, %.1f::double precision / %d, "
            "%d, %d, %d, %d, %s)" % (asset_id, sheet, frame * fw, fw, fh, anchor[0], frame_size[0], anchor[1],
                                      frame_size[1], *footprint, "true" if obstacle else "false"))


def migration_problems(path=MIGRATION):
    """The migration must write, for each asset by its id, this script's sheet,
    frame rect, anchor fraction, footprint and obstacle flag; and the wagon
    box's ground (its four corners, out to the wheels) must lie inside the
    footprint with the anchor at its tile's centre, where the migration puts
    the placed covered wagon."""
    rows = migration_rows(open(path, encoding="utf-8").read())
    out = []
    if len(rows) != len(ASSETS):
        out.append("the migration writes %d asset rows, not %d" % (len(rows), len(ASSETS)))
    for name, asset_id, sheet, frame, anchor, frame_size, footprint, obstacle in ASSETS:
        want = expected_row(asset_id, sheet, frame, anchor, frame_size, footprint, obstacle)
        if rows.get(asset_id) != want:
            out.append("%s: the migration writes %s, not %s" % (name, rows.get(asset_id), want))
    ground = [box.p(u, v) for box in (Box(WAGON_ANCHOR, *WAGON_BOX), Box(WAGON_ANCHOR, *WAGON_BOX, axes=COVERED_AXES))
              for u in (0, box.L) for v in (-1.4, box.Wd + 1.2)]
    fl, fr, ft, fb = WAGON_FOOTPRINT
    for x, y in ground:
        # Pack px from the anchor, 16 to a tile; from the tile's centre the
        # footprint reaches half a tile past its outer tiles' count.
        dx, dy = (x - WAGON_ANCHOR[0]) / 16, (y - WAGON_ANCHOR[1]) / 16
        if not (-fl - 0.5 <= dx <= fr + 0.5 and -ft - 0.5 <= dy <= fb + 0.5):
            out.append("wagon: ground point (%.1f, %.1f) tiles from the anchor is outside the footprint" % (dx, dy))
    return out


def check(out_dir):
    """Each sheet is exactly what this script paints now, exactly its row of
    frames (size and count), and no frame has art on its outer rows or
    columns; and the migration's anchors and footprint fit the art."""
    ok = True
    for problem in migration_problems():
        print(problem)
        ok = False
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun wagons.py)" % name)
            ok = False
            continue
        fw, fh, n = FRAMES[name]
        if sheet.size != (fw * n, fh):
            print("%s: sheet %dx%d is not a row of %d frames of %dx%d" % (name, sheet.width, sheet.height, n, fw, fh))
            ok = False
            continue
        for i in range(n):
            if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
                print("%s frame %d: art on the frame edge" % (name, i))
                ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's wagons.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/trees)")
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
