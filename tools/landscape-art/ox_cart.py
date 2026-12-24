"""Paints the lumberyard's ox cart (LLM-1578): two wheels, an open bed between
stakes, a pole for the yoke. Every pixel is drawn here, no pack art.

    python tools/landscape-art/ox_cart.py --out DIR

It is painted like the wagons (wagons.py): large, shrunk, snapped to its colours.
Seen side on with a little of its top, because it goes along a road and its team
is drawn side on: the bed's far edge lies DEPTH above its near one.

Period: the two-wheeled ox cart of New England farms, one axle, wheels as high as
a man's chest, a stake at each corner, the load laid between them.
"""
import argparse
import math
import os
import random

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
        W.quad(d, [Bed.p(1.0, v0, top), Bed.p(u1, v0, top), Bed.p(u1, v1, top), Bed.p(1.0, v1, top)], B.ramp(BOARD, 0.8 + rnd.uniform(-0.08, 0.1)))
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


def cordwood(d, rnd, base, courses):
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
                                        (0.8, 2.2, 0.0, 11.5, -1.1, 0.8)):
        lengthwise(d, rnd, mid + u, v, h + up, long, r * rnd.uniform(0.86, 1.0), slope, tilt)


def bucket(d, u, h):
    """The oxen's water bucket, hung by its rope from the rear stake."""
    x, y = Bed.p(u, -0.6, h)
    d.line(sc([(x, y - 3.2), (x - 1.9, y)]), fill=B.ramp(W.ROPE, 0.5), width=int(0.5 * P.S))
    d.line(sc([(x, y - 3.2), (x + 1.9, y)]), fill=B.ramp(W.ROPE, 0.5), width=int(0.5 * P.S))
    d.polygon(sc([(x - 2.4, y), (x + 2.4, y), (x + 1.8, y + 4.6), (x - 1.8, y + 4.6)]), fill=B.ramp(W.WHEELWOOD, 0.3))
    d.polygon(sc([(x - 2.4, y), (x + 0.4, y), (x + 0.2, y + 4.6), (x - 1.8, y + 4.6)]), fill=B.ramp(W.WHEELWOOD, 0.62))
    for k in (1.0, 3.5):
        d.line(sc([(x - 2.3 + k * 0.12, y + k), (x + 2.3 - k * 0.12, y + k)]), fill=B.ramp(W.IRON, 0.25), width=int(0.6 * P.S))
    d.ellipse(sc([(x - 2.4, y - 0.8), (x + 2.4, y + 0.7)]), fill=B.ramp(W.WHEELWOOD, 0.1))


def paint(turn=0, bob=0.0, load=("boards", "wood")):
    """One frame: turn is the wheel's (0 to TURNS - 1), bob lifts the bed."""
    P.use_frame(*FRAME, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    d, sd = ImageDraw.Draw(lay), ImageDraw.Draw(shade)
    rnd = random.Random(1692)
    p = Bed.p
    bed = BED + bob
    # Its shadow on the road, to the lower right.
    sd.rounded_rectangle(sc([p(2.5, WIDTH + 2), p(LENGTH + 15, 1.0)]), radius=5 * P.S, fill=255)
    sd.ellipse(sc([p(AXLE - 7, 2.6), p(AXLE + 13, -2.2)]), fill=255)
    wheel(d, WIDTH + 1.2, turn, 0.55)
    # The axle and the pole: from under the bed out to the yoke.
    W.timber(d, [p(AXLE, v, WHEEL) for v in (WIDTH, WIDTH / 2, 0)], 2.4, 2.4, 0.3)
    mid = WIDTH / 2 + 1.0
    W.timber(d, [p(8.0 - 34.0 * k / 10, mid, bed - 1.6 + 3.2 * k / 10 + 0.7 * math.sin(k * 0.6)) for k in range(11)], 2.7, 2.1, 0.55)
    # The bed: the far side's rail, its floor, the front end.
    for u in (1.2, LENGTH / 2, LENGTH - 1.2):
        stake(d, u, WIDTH, bed, bed + 15.0, 0.42, -0.4)
    W.boards(d, p(0, 0, bed + 1.4), p(LENGTH, 0, bed + 1.4), p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), 5, 0.45, [], 5)
    W.boards(d, p(0, WIDTH, bed + 1.4), p(LENGTH, WIDTH, bed + 1.4), p(0, WIDTH, bed + 5.4), p(LENGTH, WIDTH, bed + 5.4), 2, 0.45, [], 1)
    base = bed + 1.4
    if "boards" in load:
        base = planks(d, rnd, base, 3)
    if "wood" in load:
        cordwood(d, rnd, base, (7, 6, 6))
    # The near side: a rail board, the sill under it, the stakes that hold the load.
    W.boards(d, p(0, 0, bed + 1.6), p(LENGTH, 0, bed + 1.6), p(0, 0, bed + 5.6), p(LENGTH, 0, bed + 5.6), 2, 0.62, [], 4)
    W.timber(d, [p(-1.0 + (LENGTH + 2.0) * k / 8, 0, bed + 0.4 + 0.25 * math.sin(k * 1.7)) for k in range(9)], 2.9, 2.7, 0.56)
    for u, lean in ((1.4, -0.5), (LENGTH / 2 + 0.8, 0.3), (LENGTH - 1.2, 0.6)):
        stake(d, u, -0.4, bed - 1.2, bed + 16.5, 0.6, lean)
        d.rectangle(((p(u, 0)[0] - 1.1) * P.S, (p(u, 0, bed + 1.4)[1]) * P.S, (p(u, 0)[0] + 1.1) * P.S, (p(u, 0, bed + 0.5)[1]) * P.S), fill=B.ramp(W.IRON, 0.35))
    bucket(d, LENGTH + 1.4, bed - 3.0)
    wheel(d, -1.3, turn, 1.0)
    return F.shrink_shaded(lay, shade, PALETTE)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=B.OUT_DIR)
    a = ap.parse_args()
    ims = [paint(t) for t in range(TURNS)]
    sheet = Image.new("RGBA", (ims[0].width * TURNS, ims[0].height))
    for i, im in enumerate(ims):
        sheet.paste(im, (i * im.width, 0))
    sheet.save(os.path.join(a.out, "ox-cart.png"), optimize=True)


if __name__ == "__main__":
    main()
