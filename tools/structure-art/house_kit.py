"""Pieces of a house that the painters in this folder share: boards, clapboards, shingles,
a stone footing, windows by day and lit, wear, and the colours of each. They were the old
Inn's (LLM-1241), which was drawn here piece by piece; its house is a painting now (inn.py).

A piece is painted on a face, a function of (s, h) that gives a point of the frame in pack
px: s along the wall, h up it. It knows nothing of the house's plan.
"""

import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "landscape-art"))

import build as B       # noqa: E402  (landscape-art is on the path above)
import plants as P      # noqa: E402


def sc(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


def width(w):
    return max(1, int(w * P.S))


def blob(d, f, s, h, r, q, col, rnd, n=7):
    """An irregular patch on a face around (s, h), r across and q high."""
    pts = []
    for k in range(n):
        w = 2 * math.pi * k / n
        m = rnd.uniform(0.6, 1.15)
        pts.append(f(s + r * m * math.cos(w), h + q * m * math.sin(w)))
    d.polygon(sc(pts), fill=col)


def uneven(n, rnd, lo=0.6, hi=1.4):
    """n cut points from 0 to 1, no two spans alike."""
    w = [rnd.uniform(lo, hi) for _ in range(n)]
    cuts, at = [0.0], 0.0
    for x in w:
        at += x / sum(w)
        cuts.append(at)
    return cuts


# ---------------------------------------------------------------- colours

CLAP = ["262320", "36312c", "4a443d", "605850", "786e64", "90867a", "a89e90"]   # clapboard, weathered grey-brown
NEWB = ["453b31", "5e5244", "786a5a"]                                          # a few boards replaced, still browner
TRIM = ["221a14", "33281f", "4a3c30", "625042", "7c6856", "988470"]            # casings and corner boards
DOOR_PAINT = ["2e1810", "4a2618", "663624", "804632", "985a42"]               # Spanish brown, worn
OAK = ["120d0a", "1b140f", "251b14", "30241b", "3e3024", "4e3e30", "625040"]   # old oak, bark
GRIME = ["3a3630", "4c463e", "5e574c"]
SHINGLE = ["221d19", "322a24", "443a30", "584a3e", "6e5e4e", "887460"]
NEWER = ["4e3c2c", "665040", "7e6650"]
STONE = ["35332f", "4c4a45", "66635c", "827e75", "9e998e"]
BRICK = ["281c18", "3a2a22", "4e382c", "624438", "765446", "8a6656"]
GLASS = ["10141a", "1c2430", "2c3a4a", "48586a", "6a7c8c"]
LIT = ["4a2008", "7a3a10", "b2621a", "dc9232", "f6c25e", "ffe8a8"]
WARM = ["5a3a22", "86603a", "b48a52", "dcb070", "eed096"]
IRON = ["141210", "24201c", "34302a", "4a4640", "625d55"]
SHOE = ["17140f", "4e4a44", "6e6962", "8e887e", "aaa498"]                       # the horseshoe: iron worn grey
SIGN = ["10182a", "18243c", "223252", "2e4068"]                                # indigo paint
CREAM = ["8a7c60", "b4a684", "d8cca8", "eee4c4"]
RED = ["4a1410", "6e2018", "92301e", "b04a2c"]                                 # red paint
MOSS = ["26331a", "3a4c22", "53682e", "6f853e"]
DAMP = ["22241a", "32352a", "454838"]
WOOD = ["2a1e14", "3e2c1c", "584026", "725432", "8c6a40", "a88656"]            # split logs' ends
PALETTE = (CLAP + NEWB + TRIM + DOOR_PAINT + OAK + GRIME + SHINGLE + NEWER + STONE + BRICK + GLASS + IRON + SHOE + SIGN
           + CREAM + RED + MOSS + DAMP + WOOD)
LIT_PALETTE = LIT + WARM + PALETTE


# ---------------------------------------------------------------- pieces

def quad(d, f, s0, s1, h0, h1, col):
    d.polygon(sc([f(s0, h0), f(s1, h0), f(s1, h1), f(s0, h1)]), fill=col)


def clipped(d, poly):
    """A fresh layer to paint on, and a function that lays it on d's image
    clipped to poly (frame pack px)."""
    img = d._image
    layer = Image.new("RGBA", img.size, (0, 0, 0, 0))

    def lay():
        mask = Image.new("L", img.size, 0)
        ImageDraw.Draw(mask).polygon(sc(poly), fill=255)
        layer.putalpha(ImageChops.multiply(layer.getchannel("A"), mask))
        img.alpha_composite(layer)
    return ImageDraw.Draw(layer), lay


def board(d, f, a, b, w, tone, rnd, pal=TRIM, vertical=True):
    """A flat board on a face from (s, h) a to b, about w wide, its edges a
    little off true, its lit edge (left or top) lighter."""
    ds, dh = b[0] - a[0], b[1] - a[1]
    n = math.hypot(ds, dh) or 1.0
    ns, nh = -dh / n, ds / n
    if ns * -1 + nh * 1 < 0:
        ns, nh = -ns, -nh
    k = max(2, int(n / 6))
    lo, hi = [], []
    for i in range(k + 1):
        t = i / k
        s, h = a[0] + ds * t, a[1] + dh * t
        lo.append(f(s - ns * (w / 2 - rnd.uniform(0, 0.25)), h - nh * (w / 2 - rnd.uniform(0, 0.25))))
        hi.append(f(s + ns * (w / 2 - rnd.uniform(0, 0.25)), h + nh * (w / 2 - rnd.uniform(0, 0.25))))
    d.polygon(sc(lo + hi[::-1]), fill=B.ramp(pal, tone))
    d.line(sc(hi), fill=B.ramp(pal, tone + 0.18), width=width(0.4))
    d.line(sc(lo), fill=B.ramp(pal, tone - 0.22), width=width(0.4))


def clapboards(d, f, s0, s1, h0, h1, tone, rnd, poly=None, newer=0.035):
    """Clapboard over a face: courses of uneven height from the foot up, each
    a run of boards of their own lengths and their own weathering, the shadow
    of each butt on the course below, the butt joints staggered, a split or a
    missing nail here and there. poly: clip to that outline (a gable)."""
    if poly is not None:
        d, lay = clipped(d, poly)
    quad(d, f, s0, s1, h0, h1, B.ramp(CLAP, tone - 0.3))
    h = h0
    while h < h1:
        bh = rnd.uniform(1.9, 3.5)
        s = s0 - rnd.uniform(0, 18)
        while s < s1:
            ln = rnd.uniform(5, 34) if rnd.random() < 0.8 else rnd.uniform(2.5, 6)
            a, b = max(s0, s + 0.12), min(s1, s + ln)
            if b > a:
                pal = NEWB if rnd.random() < newer else CLAP
                t = tone + rnd.uniform(-0.11, 0.09)
                sag = rnd.uniform(-0.18, 0.18)
                d.polygon(sc([f(a, h + sag), f(b, h - sag), f(b, h + bh), f(a, h + bh)]), fill=B.ramp(pal, t))
                # Weather: the grain runs along it in a darker streak or two.
                for _ in range(rnd.randint(0, 2)):
                    g0 = rnd.uniform(a, b)
                    g1 = min(b, g0 + rnd.uniform(3, 9))
                    gh = h + rnd.uniform(0.6, bh - 0.4)
                    d.line(sc([f(g0, gh), f(g1, gh + rnd.uniform(-0.1, 0.1))]), fill=B.ramp(pal, t - 0.12), width=width(0.3))
                if rnd.random() < 0.06:       # a split
                    g = rnd.uniform(a + 1, max(a + 1.1, b - 1))
                    d.line(sc([f(g, h + 0.3), f(g + rnd.uniform(2, 5), h + bh * 0.6)]), fill=B.ramp(CLAP, 0.05), width=width(0.3))
                # The butt joint to the next board.
                d.line(sc([f(b, h), f(b, h + bh)]), fill=B.ramp(CLAP, t - 0.3), width=width(0.3))
                # The shadow the course above throws on this board's top:
                # its own depth, broken short of the board's ends.
                if b - a > 1.5:
                    k0, k1 = a + rnd.uniform(0.2, 0.9), b - rnd.uniform(0.0, 0.7)
                    dh = bh - rnd.uniform(0.2, 0.35)
                    d.line(sc([f(k0, h + dh), f(k1, h + dh + rnd.uniform(-0.12, 0.12))]),
                           fill=B.ramp(CLAP, t - rnd.uniform(0.26, 0.4)), width=width(rnd.uniform(0.4, 0.65)))
            s += ln
        h += bh
    if poly is not None:
        lay()


def damp_foot(d, f, s0, s1, h, rnd, skip=()):
    """Rain-splash and damp up the foot of a wall in a ragged line, higher in
    places, never as a band."""
    s = s0
    while s < s1:
        w = rnd.uniform(1.5, 5.0)
        if not any(a - 0.5 < s < b + 0.5 for a, b in skip):
            up = abs(rnd.gauss(0, 1.8)) + 0.5
            pts = [f(s, h), f(min(s1, s + w), h)]
            for k in range(4, -1, -1):
                pts.append(f(s + w * k / 4, h + up * rnd.uniform(0.3, 1.0)))
            d.polygon(sc(pts), fill=B.ramp(GRIME, rnd.uniform(0.0, 0.8)))
            if rnd.random() < 0.3:
                blob(d, f, s + w / 2, h + up + rnd.uniform(0.5, 1.6), rnd.uniform(0.5, 1.2), rnd.uniform(0.4, 0.9),
                     B.ramp(DAMP, rnd.uniform(0.3, 1.0)), rnd, 6)
        s += w


def drips(d, f, s0, s1, h, tone, rnd):
    """Stain run down the boards from a sill's ends and middle."""
    for s in (s0 + rnd.uniform(0, 1.5), (s0 + s1) / 2 + rnd.uniform(-1, 1), s1 - rnd.uniform(0, 1.5)):
        if rnd.random() < 0.7:
            ln = rnd.uniform(3.0, 8.0)
            d.line(sc([f(s, h), f(s + rnd.uniform(-0.3, 0.3), h - ln * 0.5), f(s + rnd.uniform(-0.4, 0.4), h - ln)]),
                   fill=B.ramp(CLAP, tone - rnd.uniform(0.16, 0.26)), width=width(rnd.uniform(0.35, 0.6)))


def footing(d, f, s0, s1, tone, rnd, h=3.4):
    """The fieldstone sill wall under the frame, in rough lumps."""
    quad(d, f, s0, s1, 0, h, B.ramp(STONE, tone - 0.25))
    s = s0
    while s < s1:
        w = rnd.uniform(2.2, 4.6)
        for h0, h1 in ((0.0, h * rnd.uniform(0.45, 0.6)), (h * rnd.uniform(0.5, 0.6), h)):
            a, b = s + rnd.uniform(0, 0.8), min(s1, s + w - rnd.uniform(0, 0.6))
            if b - a < 0.6:
                continue
            t = tone + rnd.uniform(-0.15, 0.15)
            d.polygon(sc([f(a, h0 + 0.3), f((a + b) / 2, h0 + rnd.uniform(0, 0.4)), f(b, h0 + 0.3), f(b, h1 - 0.3),
                          f((a + b) / 2, h1 - rnd.uniform(0, 0.3)), f(a, h1 - 0.3)]), fill=B.ramp(STONE, t))
            d.line(sc([f(a, h1 - 0.3), f((a + b) / 2, h1 - 0.2)]), fill=B.ramp(STONE, t + 0.18), width=width(0.35))
        s += w


def lattice(d, f, s0, s1, h0, h1, col, step=2.1):
    """Diamond leading over a casement's glass: lines both ways, clipped to it."""
    c = s0 - h1 - step
    while c < s1 - h0 + step:
        a, b = max(h0, s0 - c), min(h1, s1 - c)
        if b > a:
            d.line(sc([f(c + a, a), f(c + b, b)]), fill=col, width=width(0.38))
        c += step
    c = s0 + h0 - step
    while c < s1 + h1 + step:
        a, b = max(h0, c - s1), min(h1, c - s0)
        if b > a:
            d.line(sc([f(c - a, a), f(c - b, b)]), fill=col, width=width(0.38))
        c += step


def lit_glass(d, f, a, b, h0, h1, rnd, inside="", dim=0.0, glow=0.85):
    """A casement's glass lit from within: each pane its own brightness,
    brightest low in the middle, and what stands in the room: a shoulder and
    head against the light, or a cloth half drawn."""
    quad(d, f, a, b, h0, h1, B.ramp(LIT, 0.5 * (1 - dim) * glow))
    step = 2.1
    for i in range(int((b - a) / step * 2) + 3):
        for j in range(int((h1 - h0) / step * 2) + 3):
            s, h = a + (i - 0.5) * step / 2, h0 + (j - 0.5) * step / 2
            if (i + j) % 2:
                continue
            lift = 1 - (h - h0) / (h1 - h0)
            t = (0.4 + 0.36 * lift + rnd.uniform(-0.22, 0.12)) * (1 - dim) * glow
            r = step / 2
            pts = [(max(a, min(b, s + x)), max(h0, min(h1, h + y))) for x, y in ((-r, 0), (0, r), (r, 0), (0, -r))]
            d.polygon(sc([f(*p) for p in pts]), fill=B.ramp(LIT, t))
    if inside == "figure":
        m = (a + b) / 2 + rnd.uniform(-0.8, 0.8)
        d.polygon(sc([f(m - 2.6, h0), f(m + 2.6, h0), f(m + 2.2, h0 + 3.4), f(m + 1.2, h0 + 4.4), f(m - 1.2, h0 + 4.4), f(m - 2.2, h0 + 3.4)]), fill=B.ramp(LIT, 0.08))
        x, y = f(m, h0 + 6.2)
        d.ellipse(((x - 1.3) * P.S, (y - 1.5) * P.S, (x + 1.3) * P.S, (y + 1.5) * P.S), fill=B.ramp(LIT, 0.08))
    elif inside == "cloth":
        d.polygon(sc([f(a, h1), f(a + (b - a) * 0.55, h1), f(a + (b - a) * 0.4, h0 + (h1 - h0) * 0.5), f(a + (b - a) * 0.2, h0), f(a, h0)]), fill=B.ramp(LIT, 0.22))
    lattice(d, f, a, b, h0, h1, B.ramp(LIT, 0.1))


def window(d, f, s0, s1, h0, h1, tone, rnd, lit=False, sill=True, inside=("", ""), dim=0.0, shut=False):
    """A pair of diamond-paned casements in a plain board casing, a little out
    of square, with a sill. By day the glass is dark and takes the sky in its
    upper panes; lit, it glows (dim: only a candle), the sill and casing take a
    warm edge, and a little light spills on the boards under it. shut: plank
    shutters closed over it, light showing only between the boards."""
    k = rnd.uniform(-0.4, 0.4)
    m = (s0 + s1) / 2
    glass_rnd = random.Random(rnd.random())
    glow = glass_rnd.uniform(0.72, 0.95)        # each window's own fire or candle
    # The casing: a board each side and over the head, wider at the head.
    d.polygon(sc([f(s0 - 1.3, h0 - 0.6), f(s1 + 1.3, h0 - 0.6 + k * 0.3), f(s1 + 1.3, h1 + 1.6 + k * 0.4), f(s0 - 1.3, h1 + 1.6)]),
              fill=B.ramp(TRIM, tone - 0.05))
    d.line(sc([f(s0 - 1.3, h1 + 1.6), f(s1 + 1.3, h1 + 1.6 + k * 0.4)]), fill=B.ramp(TRIM, tone + 0.22), width=width(0.45))
    d.line(sc([f(s0 - 1.2, h0 - 0.4), f(s0 - 1.2, h1 + 1.4)]), fill=B.ramp(TRIM, tone + 0.15), width=width(0.4))
    for j, (a, b) in enumerate(((s0, m - 0.35), (m + 0.35, s1))):
        if shut:
            continue
        if lit:
            lit_glass(d, f, a, b, h0, h1, glass_rnd, inside[j], dim, glow)
        else:
            quad(d, f, a, b, h0, h1, B.ramp(GLASS, 0.25 + 0.1 * tone))
            quad(d, f, a, b, h1 - (h1 - h0) * 0.35, h1, B.ramp(GLASS, 0.55 + 0.15 * tone))
            for _ in range(2):
                s, h = glass_rnd.uniform(a + 0.6, b - 0.6), glass_rnd.uniform(h0 + 1, h1 - 1)
                d.polygon(sc([f(s - 0.8, h), f(s, h + 0.8), f(s + 0.8, h), f(s, h - 0.8)]), fill=B.ramp(GLASS, 0.9))
            lattice(d, f, a, b, h0, h1, B.ramp(IRON, 0.2))
    if shut:
        shutters(d, f, s0, s1, h0, h1, tone, glass_rnd, lit)
    else:
        board(d, f, (m, h0 - 0.2), (m, h1 + 0.2), 0.8, tone - 0.05, rnd)
    if lit and not shut and sill and dim < 0.5:
        # Light thrown out on the boards under the sill, ragged, fading, and
        # a faint warmth on the boards either side of the casing.
        for drop, t in ((3.4, 0.22), (2.0, 0.4)):
            pts = [f(s0 - 0.8, h0 - 1.8), f(s1 + 0.8, h0 - 1.8)]
            for j in range(6, -1, -1):
                pts.append(f(s0 + (s1 - s0) * j / 6, h0 - 1.8 - (drop - 1.2 * abs(j - 3) / 3) * glass_rnd.uniform(0.6, 1.0)))
            d.polygon(sc(pts), fill=B.ramp(WARM, t * glow))
        for x0_, x1_ in ((s0 - 2.6, s0 - 1.3), (s1 + 1.3, s1 + 2.6)):
            quad(d, f, x0_, x1_, h0, h0 + (h1 - h0) * 0.55, B.ramp(WARM, 0.18 * glow))
    if sill:
        board(d, f, (s0 - 2.0, h0 - 1.0), (s1 + 2.0, h0 - 1.0 + k * 0.3), 1.3, tone + 0.08, rnd, vertical=False)
        if lit and not shut:
            d.line(sc([f(s0 - 0.4, h0 - 0.4), f(s1 + 0.4, h0 - 0.4 + k * 0.3)]), fill=B.ramp(WARM, 0.85), width=width(0.5))
    if lit and not shut:
        for s in (s0 - 0.8, s1 + 0.8):
            d.line(sc([f(s, h0 + 1.0), f(s, h0 + (h1 - h0) * 0.6)]), fill=B.ramp(WARM, 0.45), width=width(0.4))


def shutters(d, f, s0, s1, h0, h1, tone, rnd, lit=False):
    """Two plank shutters closed over a window: uneven boards, a batten across
    each, one hanging a little off true. Lit, the light shows only in the
    cracks between the boards."""
    m = (s0 + s1) / 2
    for a, b, drop in ((s0 - 0.6, m, 0.0), (m, s1 + 0.6, rnd.uniform(0.3, 0.7))):
        quad(d, f, a, b, h0 - 0.4 - drop, h1 + 0.4 - drop, B.ramp(LIT, 0.3) if lit else B.ramp(TRIM, 0.05))
        cuts = uneven(3, rnd)
        for j in range(3):
            c0, c1 = a + (b - a) * cuts[j] + 0.15, a + (b - a) * cuts[j + 1] - 0.15
            quad(d, f, c0, c1, h0 - 0.3 - drop + rnd.uniform(0, 0.3), h1 + 0.3 - drop - rnd.uniform(0, 0.3), B.ramp(TRIM, tone + rnd.uniform(-0.04, 0.08)))
        board(d, f, (a + 0.2, (h0 + h1) / 2 - drop), (b - 0.2, (h0 + h1) / 2 - drop + 0.3), 1.0, tone + 0.1, rnd, vertical=False)


# ---------------------------------------------------------------- roofs, rough edges


def slope_shingles(d, at, rows, n, rnd, gone=0.0, moss=6, newer=0.015):
    """Courses of cedar shingles over a slope mapped by at(s, t), s across and
    t from the eave (0) up (1). Courses of uneven height, painted from the
    eave up so each course's butts lie over the one below; the eave course
    ragged, a few shingles slipped, split or newer, moss low down."""
    d.polygon(sc([at(k / 16, 0) for k in range(17)] + [at(k / 16, 1) for k in range(16, -1, -1)]), fill=B.ramp(SHINGLE, 0.1))
    bands = uneven(rows, rnd, 0.7, 1.3)
    for r in range(rows):
        cuts = uneven(n, rnd, 0.4, 1.7)
        off = rnd.uniform(0.25, 0.75) / n * (r % 2 + 0.3)
        tb0, tb1 = bands[r], bands[r + 1]
        hgt = tb1 - tb0
        for k in range(n + 1):
            s0 = max(0.0, (cuts[k] if k < n else 1.0) - off)
            s1 = min(1.0, (cuts[k + 1] if k < n else 1.0 + off) - off - 0.006)
            if s1 - s0 < 0.01:
                continue
            slip = rnd.uniform(-0.35, 0.15) * hgt * (2.0 if r == 0 else 1.0)
            tilt = rnd.uniform(-0.1, 0.1) * hgt * (3.0 if rnd.random() < 0.04 else 1.0)
            t0, t1 = max(-0.02, tb0 + slip), min(1.0, tb1 + 0.4 * hgt)
            if gone and rnd.random() < gone and 0 < r < rows - 1:
                d.polygon(sc([at(s0, t0), at(s1, t0), at(s1, t1 - 0.4 * hgt), at(s0, t1 - 0.4 * hgt)]), fill=B.ramp(SHINGLE, 0.0))
                continue
            pal = NEWER if rnd.random() < newer else SHINGLE
            tone = 0.6 + rnd.uniform(-0.09, 0.08)
            d.polygon(sc([at(s0, t0 + tilt), at(s1, t0 - tilt), at(s1, t1), at(s0, t1)]), fill=B.ramp(pal, tone))
            d.line(sc([at(s0, t0 + tilt), at(s1, t0 - tilt)]), fill=B.ramp(SHINGLE, 0.0), width=width(rnd.uniform(0.6, 0.95)))
            d.line(sc([at(s1, t0 - tilt), at(s1, t0 + hgt * rnd.uniform(0.6, 1.0))]), fill=B.ramp(SHINGLE, tone - 0.13), width=width(0.35))
            if rnd.random() < 0.08:
                g = rnd.uniform(s0, s1)
                d.line(sc([at(g, t0 + 0.1 * hgt), at(g, t0 + 0.7 * hgt)]), fill=B.ramp(SHINGLE, tone - 0.2), width=width(0.3))
    for _ in range(moss):
        s_, t = min(0.95, abs(rnd.gauss(0.02, 0.3))), min(0.45, abs(rnd.gauss(0.0, 0.12)))
        for _ in range(6):
            x, y = at(min(0.98, max(0.0, s_ + rnd.gauss(0, 0.02))), max(0.02, t + rnd.gauss(0, 0.04)))
            r = rnd.uniform(0.7, 1.4)
            d.ellipse(((x - r) * P.S, (y - r * 0.6) * P.S, (x + r) * P.S, (y + r * 0.6) * P.S), fill=B.ramp(MOSS, rnd.uniform(0.05, 0.6)))


def rough_line(d, pts, col, w, rnd, n=8, wob=0.3):
    """A line through pts, wavering off true between them."""
    out = []
    for p, q in zip(pts, pts[1:]):
        for k in range(n):
            x, y = lerp(p, q, k / n)
            out.append((x + rnd.uniform(-wob, wob) * (0 < k), y + rnd.uniform(-wob, wob) * (0 < k)))
    out.append(pts[-1])
    d.line(sc(out), fill=col, width=width(w), joint="curve")


def snap(lay, palette):
    """Area average and snap to the palette, with no outline or ground shadow:
    for a layer laid over a finished frame."""
    small = lay.resize((P.FW, P.FH), Image.BOX)
    sp = small.load()
    pal = [B.rgb(h)[:3] for h in palette]
    out = Image.new("RGBA", (P.FW, P.FH), (0, 0, 0, 0))
    op = out.load()
    for y in range(P.FH):
        for x in range(P.FW):
            if sp[x, y][3] >= 128:
                op[x, y] = B.nearest(sp[x, y][:3], pal) + (255,)
    return out


