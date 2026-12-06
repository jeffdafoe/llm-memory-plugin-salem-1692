"""Paints salem's Inn building (LLM-1241). Every pixel is drawn here, no pack
art.

    python tools/structure-art/inn.py
    python tools/structure-art/inn.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/inn.py --check     # a fresh paint, margins, the anchor, the migration, the client's constants

Writes client/assets/structures/inn.png: two frames (FW x FH pack px drawn at
density 2, shown at render_scale 1), the day look and the lit look (the
windows lit from inside, the lantern by the door, the warm light they throw
on the sills and the step), and inn-door.png, the door's open steps: the
three steps of its swing across, the day look then the lit one down, each the
door box (the doorway and a pixel round it). The client (building_doors.gd)
draws the step over the building while someone comes or goes, and
chimney_smoke.gd puffs from the flue while the hearth burns; --check holds
their constants, and the catalog rows (migration LLM-1241-inn-building), to
the art.

A New England saltbox of the 1680s-90s: a two-storey house of two rooms each
side of a chimney, with a lean-to added along the back under the same roof
carried down to one storey, so the gable end shows the long back slope.
Weathered clapboard, grey-brown, over the frame; a steep roof of cedar
shingles; diamond-paned casements in plain board casings; a brick stack on the
ridge over the hearth at the east end (tools/interior-art/inn.py has the
hearth there). The respectable ordinary the inside shows (Jeff, 2026-12-06),
a little better kept than the Tavern but every board still out of true and
weathered, apart from the Tavern's dark jettied frame.

The door is in the middle of the front, where the common room has its street
door (NEAR_DOORS x 64 of 128), so people come and go from the south. A
horseshoe is nailed over it, points up: the placement carries ward_horseshoe,
and the art shows the ward the engine counts. The sign, a bed, hangs from the
arm of a post in the yard by the door, turned to face the viewer as the
Tavern's is.

Seen corner-on like every building, turned 15 degrees from the Tavern so the
front faces the viewer more and the gable end less: the long front
faces down and left, in the light; the gable end faces down and right, in
shade. The painting kit (build, plants, fences) lives in tools/landscape-art.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "landscape-art"))

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P      # noqa: E402
import fences as F      # noqa: E402

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 176, 200

# The house on the ground (pack px): near corner N, and the two directions its
# faces run in. A runs along the front from the near corner to the left one, BV
# along the gable end from the front to the back. The Tavern's axes, A (-1.0,
# -0.30) and BV (0.60, -0.50), turned 15 degrees counterclockwise seen from
# above (LLM-1264: two big buildings at one angle look odd): the view squashes
# the ground to half its height, so the plan is turned unsquashed and squashed
# again. N keeps the plan's middle, the anchor, where it was.
N = (117.42, 177.17)
A = (-1.121, -0.160)
BV = (0.321, -0.561)
# Three bays (Jeff, 2026-12-06): the Inn's common room is under half the
# Tavern's, so the house is narrower than the Tavern's 92.
UW, VD = 64.0, 54.0
G = 40.0            # the upper floor
E = 76.0            # the front eaves
RV = 18.0           # the ridge, from the front
PEAK = 34.0         # the ridge over the front eaves: a steep roof
LT = 36.0           # where the old house ended and the lean-to begins
REAR = E + PEAK - PEAK / RV * (VD - RV)   # the back eaves: the same pitch carried down
OV = 3.0            # eave and verge overhang

DOOR = (27.5, 36.5, 34.0)          # u, u, its head: the middle of the front, as in the common room
CHIMNEY = (46.0, 54.5)             # u, u: over the hearth at the east end
SIGN_POST = (50.0, -14.0)          # u, v: in the yard east of the door, clear of its way
BLOCK = (15.0, 22.0)               # u, u: the mounting block, west of the door
# The front's windows, a window each side of the door below and three above:
# (u0, u1, h0, h1, what shows in each casement lit, dim, shut).
LOWER = ((6.5, 17.5, 14.0, 28.0, ("cloth", "figure"), 0.0, False), (46.5, 55.5, 15.5, 28.5, ("", "figure"), 0.2, False))
UPPER = ((7.5, 16.5, G + 10.5, G + 23.0, ("cloth", ""), 0.1, False), (28.5, 35.5, G + 11.5, G + 22.0, ("", ""), 0.6, True),
         (47.5, 56.0, G + 9.5, G + 22.5, ("", "figure"), 0.35, False))


def gp(u, v, h=0.0):
    """Ground point at u along the front from the LEFT corner (0) to the near
    one (UW), v along the gable end from the front (0) back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def sc(pts):
    return [(x * P.S, y * P.S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


def width(w):
    return max(1, int(w * P.S))


def front(v):
    """The face in the plane v: points (s, h) with s along u."""
    return lambda s, h: gp(s, v, h)


def side(u):
    """The face in the plane u: points (s, h) with s along v."""
    return lambda s, h: gp(u, s, h)


def back_h(v):
    """The roof's height over v behind the ridge."""
    return E + PEAK - PEAK / RV * (v - RV)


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
OAK = ["120d0a", "1b140f", "251b14", "30241b", "3e3024", "4e3e30", "625040"]   # the sign post, the woodpile's bark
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
SIGN = ["10182a", "18243c", "223252", "2e4068"]                                # indigo ground
CREAM = ["8a7c60", "b4a684", "d8cca8", "eee4c4"]
RED = ["4a1410", "6e2018", "92301e", "b04a2c"]                                 # the bed's coverlet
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


# ---------------------------------------------------------------- the house

LIGHT, SHADE = 0.7, 0.36       # how the front and the gable end take the light


def shadow(sd):
    """The house's shadow on the ground, falling down and to the right off the
    gable end: deep beside the two-storey block, shallower behind it where the
    roof comes down over the lean-to."""
    a, m, b = gp(UW, 0), gp(UW, LT), gp(UW, VD)
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([a, m, b, (b[0] + 8 * grow, b[1] + 2 * grow), (m[0] + 14 * grow, m[1] + 4 * grow),
                       (a[0] + 10 * grow, a[1] + 6 * grow)]), fill=v)


def gable_outline():
    """The gable end's wall, (v, h) on its face: the old house's gable, and the
    lean-to's wall under the roof carried down behind it."""
    return [(0, 0), (VD, 0), (VD, REAR), (RV, E + PEAK), (0, E)]


def gable_end(d, rnd, lit=False):
    """The gable end at u=UW, in shade: clapboard to the roof, the seam where
    the lean-to was built on, a window to each floor of the old house, one
    small one up under the ridge and one in the lean-to, high over the
    woodpile."""
    f = side(UW)
    footing(d, f, 0, VD, SHADE, rnd)
    poly = [f(v, h) for v, h in gable_outline()]
    # The lean-to's boards are newer than the house's, a little browner.
    clapboards(d, f, 0, LT, 3.4, E + PEAK, SHADE, rnd, poly)
    lean = [f(LT, 3.4), f(VD, 3.4), f(VD, REAR), f(LT, back_h(LT))]
    clapboards(d, f, LT, VD, 3.4, back_h(LT), SHADE + 0.05, random.Random(rnd.random()), lean, newer=0.3)
    damp_foot(d, f, 0, VD, 3.4, rnd)
    window(d, f, 9.0, 19.0, 14.0, 27.0, SHADE, rnd, lit, inside=("", "cloth"))
    drips(d, f, 8.0, 20.0, 13.0, SHADE, rnd)
    window(d, f, 9.5, 18.5, G + 10.0, G + 23.0, SHADE, rnd, lit, dim=0.55)
    drips(d, f, 8.5, 19.5, G + 9.0, SHADE, rnd)
    window(d, f, RV - 3.2, RV + 3.2, E + 7.0, E + 14.0, SHADE - 0.05, rnd, sill=False)
    window(d, f, 42.0, 48.5, 19.0, 27.0, SHADE, rnd, lit, dim=0.3)
    # Corner boards, and the seam board where the lean-to meets the house.
    tone = SHADE - 0.02
    board(d, f, (0.9, 3.0), (0.9, E - 0.4), 1.8, tone + 0.05, rnd)
    board(d, f, (LT, 3.0), (LT + 0.2, back_h(LT) - 1.0), 1.4, tone, rnd)
    board(d, f, (VD - 0.8, 3.0), (VD - 0.8, REAR - 0.4), 1.6, tone, rnd)


def front_wall(d, rnd, lit=False, angle=0):
    """The front, both storeys flush: footing, clapboard, corner boards, the
    door in the middle with the horseshoe over it, and the windows: one each
    side of the door below, three above, no two quite alike."""
    f = front(0)
    footing(d, f, 0, UW, LIGHT, rnd)
    clapboards(d, f, 0, UW, 3.4, E, LIGHT, rnd, newer=0.02)
    damp_foot(d, f, 0, UW, 3.4, rnd, skip=((DOOR[0], DOOR[1]),))
    for s0, s1, h0, h1, inside, dim, shut in LOWER + UPPER:
        window(d, f, s0, s1, h0, h1, LIGHT, rnd, lit, inside=inside, dim=dim, shut=shut)
        drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.2, LIGHT, rnd)
    door(d, rnd, lit, angle)
    # Corner boards, out of plumb a hair, the near one worn at its foot.
    board(d, f, (0.8, 3.0), (1.1, E - 0.3), 1.8, LIGHT - 0.12, rnd)
    board(d, f, (UW - 0.9, 3.0), (UW - 1.0, E - 0.3), 1.9, LIGHT - 0.08, rnd)
    for _ in range(8):
        blob(d, f, UW - rnd.uniform(1.5, 6.0), 3.4 + abs(rnd.gauss(0, 5)), rnd.uniform(0.8, 2.0), rnd.uniform(0.6, 1.6),
             B.ramp(GRIME, rnd.uniform(0.3, 1.0)), rnd)
    # The fascia under the eave.
    board(d, f, (-0.5, E - 0.8), (UW + 0.5, E - 0.6), 1.6, LIGHT - 0.1, rnd, vertical=False)


def doorway():
    """The doorway's outline on the front, pack px: what an open door shows."""
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, 3.4), f(u1 + 0.1, 3.4), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def open_door(d, rnd, lit, angle):
    """The door standing `angle` degrees open, swung inward on its hinges at
    the doorway's west jamb, seen through the doorway: the entry beyond (dim
    by day with daylight on the boards inside; lit when the house is lit) and
    the leaf turned in toward us. The leaf is painted on a layer of its own and
    laid in through the doorway, so nothing outside the doorway changes."""
    u0, u1, top = DOOR
    f = front(0)
    if lit:
        for k in range(6):
            a, b = 3.4 + (top - 3.4) * k / 6, 3.4 + (top - 3.4) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(LIT, 0.72 - 0.11 * k))
        quad(d, f, u0, u1, 3.4, 6.4, B.ramp(WARM, 0.5))
    else:
        quad(d, f, u0, u1, 3.4, top, B.ramp(TRIM, 0.08))
        d.polygon(sc([f(u0, 3.4), f(u1, 3.4), f(u1 - 1.2, 9.4), f(u0 + 1.6, 9.4)]), fill=B.ramp(WOOD, 0.85))
        d.polygon(sc([f(u0 + 1.6, 9.4), f(u1 - 1.2, 9.4), f(u1 - 2.2, 12.4), f(u0 + 2.6, 12.4)]), fill=B.ramp(WOOD, 0.55))
    img = d._image
    leaf = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(leaf)
    turn = math.radians(angle)
    wide = u1 - u0

    def at(t, h):
        return gp(u0 + t * wide * math.cos(turn), t * wide * math.sin(turn), h)
    shade = 0.72 - 0.22 * math.sin(turn)
    cuts = [0.0, 0.33, 0.68, 1.0]
    for k in range(3):
        a, b = cuts[k] + 0.02, cuts[k + 1] - 0.02
        t = shade + (0.05, -0.03, 0.04)[k]
        ld.polygon(sc([at(a, 3.7), at(b, 3.7), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(DOOR_PAINT, t))
        ld.line(sc([at(a, 4.0), at(a, top - 0.5)]), fill=B.ramp(DOOR_PAINT, t + 0.14), width=width(0.35))
    for h in (10.0, 29.0):
        ld.line(sc([at(0.0, h), at(0.7, h + 0.3)]), fill=B.ramp(IRON, 0.25), width=width(1.0))
    ld.line(sc([at(1.0, 3.9), at(1.0, top - 0.4)]), fill=B.ramp(WARM, 0.8) if lit else B.ramp(WOOD, 0.85), width=width(0.7))
    ld.line(sc([at(0.0, 3.9), at(0.0, top - 0.4)]), fill=B.ramp(TRIM, 0.0), width=width(0.5))
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).polygon(sc(doorway()), fill=255)
    leaf.putalpha(ImageChops.multiply(leaf.getchannel("A"), mask))
    img.alpha_composite(leaf)
    if lit:
        d.line(sc([f(u1 + 0.3, 4.4), f(u1 + 0.3, top - 3.0)]), fill=B.ramp(WARM, 0.62), width=width(0.5))
        s0, s1 = gp(u0 + 1.0, -0.4, 0.7), gp(u1 - 0.6, -0.4, 0.7)
        s2, s3 = gp(u1 - 2.2, -3.4, 0.7), gp(u0 + 2.4, -3.4, 0.7)
        d.polygon(sc([s0, s1, s2, s3]), fill=B.ramp(WARM, 0.55))


def door(d, rnd, lit=False, angle=0):
    """The door: three boards painted Spanish brown, the paint worn to the wood
    where hands push it; iron strap hinges, a latch; a board casing with a
    head over it and the horseshoe nailed above that, points up. A wide worn
    stone step before it. Lit, the lantern warms the step and firelight shows
    under the door. `angle` above 0: standing that far open (open_door)."""
    u0, u1, top = DOOR
    f = front(0)
    # The casing.
    board(d, f, (u0 - 1.1, 3.4), (u0 - 1.0, top + 0.8), 1.9, LIGHT - 0.05, rnd)
    board(d, f, (u1 + 1.0, 3.4), (u1 + 1.1, top + 0.8), 1.9, LIGHT - 0.08, rnd)
    board(d, f, (u0 - 2.6, top + 1.7), (u1 + 2.6, top + 1.9), 2.2, LIGHT, rnd, vertical=False)
    d.line(sc([f(u0 - 2.8, top + 2.9), f(u1 + 2.8, top + 3.1)]), fill=B.ramp(TRIM, 0.85), width=width(0.5))
    quad(d, f, u0 - 0.2, u1 + 0.2, 3.4, top + 0.3, B.ramp(DOOR_PAINT, 0.05))
    cuts = [0.0, 0.33, 0.68, 1.0]
    for k in range(3):
        a, b = u0 + (u1 - u0) * cuts[k] + 0.12, u0 + (u1 - u0) * cuts[k + 1] - 0.12
        t = 0.55 + (0.05, -0.04, 0.07)[k]
        quad(d, f, a, b, 3.6 + rnd.uniform(0, 0.3), top - rnd.uniform(0, 0.3), B.ramp(DOOR_PAINT, t))
        d.line(sc([f(a + 0.2, 4.0), f(a + 0.2, top - 0.5)]), fill=B.ramp(DOOR_PAINT, t + 0.18), width=width(0.35))
    # Worn to the grey wood where it is pushed, by the latch.
    blob(d, f, u1 - 2.4, 18.0, 1.6, 2.6, B.ramp(CLAP, 0.55), random.Random(7), 8)
    for h in (10.0, 29.0):
        d.line(sc([f(u0 - 0.6, h), f(u0 + (u1 - u0) * 0.7, h + 0.3)]), fill=B.ramp(IRON, 0.15), width=width(1.0))
    s, h = u1 - 1.8, 18.5
    d.line(sc([f(s - 2.2, h), f(s + 0.6, h)]), fill=B.ramp(IRON, 0.2), width=width(0.7))
    x, y = f(s - 0.6, h - 0.8)
    d.ellipse(((x - 0.6) * P.S, (y - 0.6) * P.S, (x + 0.6) * P.S, (y + 0.6) * P.S), fill=B.ramp(IRON, 0.7))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, 3.4, 4.2, B.ramp(LIT, 0.7))
        d.line(sc([f(u1 + 0.1, 5.4), f(u1 + 0.1, top * 0.5)]), fill=B.ramp(WARM, 0.4), width=width(0.4))
    if angle:
        open_door(d, rnd, lit, angle)
    horseshoe(d, (u0 + u1) / 2, top + 3.6)
    # The step: one wide flat stone, hollowed in the middle where feet land.
    g0, g1, g2, g3 = gp(u0 - 2.0, -6.0, 0.6), gp(u1 + 2.2, -5.7, 0.6), gp(u1 + 2.0, 0, 0.6), gp(u0 - 1.8, 0, 0.6)
    d.polygon(sc([g0, g1, (g1[0], g1[1] + 1.4), (g0[0], g0[1] + 1.4)]), fill=B.ramp(STONE, 0.25))
    d.polygon(sc([g0, g1, g2, g3]), fill=B.ramp(STONE, 0.66))
    c0, c1 = gp(u0 + 1.6, -4.0, 0.6), gp(u1 - 1.4, -1.2, 0.6)
    d.ellipse(sc([(c0[0], c0[1] - 0.6), (c1[0], c1[1] + 0.6)]), fill=B.ramp(WARM, 0.62) if lit else B.ramp(STONE, 0.86))


def horseshoe(d, s, h):
    """A horseshoe nailed over the door, points up to hold the luck: a thick
    U of worn grey iron with a dark edge so it reads on the boards, the gap
    between its arms open, each point turned out in a little calkin, a lit
    edge on its upper left, a nail head in each arm."""
    f = front(-0.3)
    rx, ry, top = 2.3, 2.4, 1.8        # the U's half width, its bottom's depth, the arms above the bend
    path = [f(s - rx, h + ry + top)]
    for k in range(13):
        w = math.pi * k / 12
        path.append(f(s - rx * math.cos(w), h + ry - ry * math.sin(w)))
    path.append(f(s + rx, h + ry + top))
    tips = [f(s - rx - 0.4, h + ry + top - 0.1), f(s + rx + 0.4, h + ry + top - 0.1)]
    for wide, col in ((2.5, B.ramp(SHOE, 0.0)), (1.4, B.ramp(SHOE, 0.62))):
        d.line(sc(path), fill=col, width=width(wide), joint="curve")
        for x, y in tips:
            r = wide * 0.45
            d.rectangle(((x - r) * P.S, (y - r * 0.8) * P.S, (x + r) * P.S, (y + r * 0.8) * P.S), fill=col)
    d.line(sc(path[:8]), fill=B.ramp(SHOE, 1.0), width=width(0.5), joint="curve")
    for side_ in (-1, 1):
        x, y = f(s + side_ * rx, h + ry + 0.6)
        d.ellipse(((x - 0.4) * P.S, (y - 0.4) * P.S, (x + 0.4) * P.S, (y + 0.4) * P.S), fill=B.ramp(SHOE, 0.1))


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


def roof(d, rnd):
    """The front slope, its ridge sagging a little and its eave wavering, and
    the verge over the gable end: a short steep rake up to the ridge from the
    front, and the long one down over the lean-to behind."""
    e0, e1 = gp(-OV, -OV, E - 1.2), gp(UW + OV, -OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.6 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 17)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.7 * math.sin(s_ * 11 + 0.4) + 0.4 * math.sin(s_ * 29)), ridge(s_), t)

    # The eave's shadow on the top of the front wall.
    d.polygon(sc([gp(0, 0, E - 0.4), gp(UW, 0, E - 0.4), gp(UW, 0, E - 3.6), gp(0, 0, E - 2.8)]), fill=B.ramp(CLAP, 0.12))
    # The back slope's end seen past the gable wall: its boards end-on under
    # the long rake, so no ground shows between the wall and the verge.
    g, f = side(UW), side(UW + OV)
    apex = f(RV, E + PEAK + 2.0)
    d.polygon(sc([g(RV, E + PEAK), g(VD, REAR - 0.4), f(VD + OV, REAR - 1.6 - PEAK / RV * OV), apex]), fill=B.ramp(SHINGLE, 0.2))
    slope_shingles(d, at, 14, 28, rnd, gone=0.008, moss=2, newer=0.02)
    rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    # Bargeboards down both rakes, not quite true.
    for end in (f(-OV, E - 1.6), f(VD + OV, REAR - 1.6 - PEAK / RV * OV)):
        rough_line(d, [apex, end], B.ramp(TRIM, 0.3), 2.0, rnd)
        rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(TRIM, 0.6), 0.5, rnd)


def roof_h(v):
    """The front slope's height over v."""
    return E - 1.2 + (PEAK + 1.2) * (v + OV) / (RV + OV)


FLUE = None


def chimney(d, rnd):
    """A brick stack on the ridge over the hearth, a little out of plumb: bricks
    of their own lengths, some burnt dark; a cap stepped out round the dark of
    the flue; soot on its top courses."""
    global FLUE
    u0, u1 = CHIMNEY
    v0, v1 = RV - 4.5, RV + 4.0
    top = E + PEAK + 14.0
    base0 = roof_h(v0) - 1.0
    lean = 0.6

    def leaned(f):
        return lambda s, h: (f(s, h)[0] + lean * (h - base0) / (top - base0), f(s, h)[1])

    def bricks(f, s0, s1, h0, h1, tone, seed):
        r = random.Random(seed)
        quad(d, f, s0, s1, h0, h1, B.ramp(BRICK, tone - 0.24))
        h = h0
        while h < h1:
            bh = r.uniform(0.75, 1.25)
            s = s0 - r.uniform(0, 1.6)
            while s < s1:
                ln = r.uniform(1.3, 3.4)
                a, b = max(s0, s + 0.15), min(s1, s + ln)
                if b > a:
                    soot = max(0.0, (h - (h1 - 7.0)) / 7.0) * 0.3
                    t = tone + r.uniform(-0.14, 0.12) - soot - (0.18 if r.random() < 0.06 else 0.0)
                    d.polygon(sc([f(a, h + 0.15 + r.uniform(0, 0.1)), f(b, h + 0.15 + r.uniform(0, 0.1)), f(b, min(h1, h + bh)), f(a, min(h1, h + bh))]),
                              fill=B.ramp(BRICK, t))
                s += ln + 0.16
            h += bh + 0.16
    bricks(leaned(side(u1)), v0, v1, base0, top, 0.32, 51)
    bricks(leaned(front(v0)), u0, u1, base0, top, 0.66, 52)
    fc = leaned(front(v0 - 0.9))
    d.polygon(sc([fc(u0 - 0.9, top - 2.4), fc(u1 + 0.9, top - 2.1), fc(u1 + 0.9, top - 0.4), fc(u0 - 0.9, top - 0.8)]), fill=B.ramp(BRICK, 0.72))
    fs = leaned(side(u1 + 0.9))
    d.polygon(sc([fs(v0 - 0.9, top - 2.1), fs(v1 + 0.9, top - 1.9), fs(v1 + 0.9, top - 0.2), fs(v0 - 0.9, top - 0.4)]), fill=B.ramp(BRICK, 0.34))
    rim = [gp(u0 - 0.9 + lean, v0 - 0.9, top - 0.8), gp(u1 + 0.9 + lean, v0 - 0.9, top - 0.4), gp(u1 + 0.9 + lean, v1 + 0.9, top - 0.2), gp(u0 - 0.9 + lean, v1 + 0.9, top - 0.6)]
    d.polygon(sc(rim), fill=B.ramp(BRICK, 0.46))
    mid = (sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4)
    d.polygon(sc([lerp(mid, p, 0.6 + 0.05 * k) for k, p in enumerate(rim)]), fill=B.rgb(IRON[0]))
    FLUE = mid
    for _ in range(12):
        s, h = rnd.uniform(u0, u1), top - 2.2 - abs(rnd.gauss(0, 1.8))
        x, y = fc(s, h)
        d.ellipse(((x - 1.0) * P.S, (y - 0.5) * P.S, (x + 1.0) * P.S, (y + 0.6) * P.S), fill=B.ramp(IRON, rnd.uniform(0.2, 0.9)))
    rough_line(d, [gp(u0 - 0.5, v0 - 0.5, base0 + 0.4), gp(u1 + 0.5, v0 - 0.5, base0 + 0.4)], B.ramp(SHINGLE, 0.05), 1.0, rnd)


def sign(d, sd, rnd):
    """The inn's sign: a post in the yard east of the door, its arm reaching
    east, away from the door, with a brace under it, the board hung from it on two rings
    and turned to face the viewer. Indigo with a bed on it: a tall headboard, a
    lower footboard, a bolster and a red coverlet over the tick, cream wood,
    outlined dark so it reads from across the green; the paint gone at one
    corner."""
    x0, y0 = gp(*SIGN_POST)
    sd.ellipse(((x0 - 1.5) * P.S, (y0 - 0.8) * P.S, (x0 + 4.0) * P.S, (y0 + 1.6) * P.S), fill=200)
    top = y0 - 50.0
    d.polygon(sc([(x0 - 1.3, y0), (x0 + 1.3, y0), (x0 + 1.0, top), (x0 - 1.0, top)]), fill=B.ramp(TRIM, 0.4))
    d.polygon(sc([(x0 - 1.3, y0), (x0 - 0.4, y0), (x0 - 0.3, top), (x0 - 1.0, top)]), fill=B.ramp(TRIM, 0.65))
    d.polygon(sc([(x0 - 1.3, y0), (x0 + 1.3, y0), (x0 + 1.3, y0 - 3.0), (x0 - 1.3, y0 - 2.4)]), fill=B.ramp(TRIM, 0.18))
    ax0, ax1, ay = x0 - 1.0, x0 + 24.0, top + 2.0
    d.polygon(sc([(ax0, ay - 1.1), (ax1, ay - 0.5), (ax1, ay + 0.9), (ax0, ay + 1.0)]), fill=B.ramp(TRIM, 0.38))
    d.line(sc([(ax1, ay - 0.5), (ax0, ay - 1.1)]), fill=B.ramp(TRIM, 0.65), width=width(0.45))
    d.line(sc([(x0 + 0.6, ay + 8.5), (x0 + 6.5, ay + 1.0)]), fill=B.ramp(TRIM, 0.32), width=width(1.2))
    bx0, bx1 = ax1 - 25.0, ax1 - 1.0
    by0, by1 = ay + 3.4, ay + 21.0
    for x in (bx0 + 2.2, bx1 - 2.2):
        d.line(sc([(x, ay + 0.9), (x, by0 + 0.4)]), fill=B.ramp(IRON, 0.45), width=width(0.5))
    d.polygon(sc([(bx0, by0 + 0.2), (bx1, by0), (bx1 + 0.2, by1), (bx0 - 0.1, by1 + 0.3)]), fill=B.ramp(TRIM, 0.2))
    ix0, ix1, iy0, iy1 = bx0 + 1.1, bx1 - 1.0, by0 + 1.0, by1 - 1.0
    d.polygon(sc([(ix0, iy0 + 0.2), (ix1, iy0), (ix1, iy1), (ix0, iy1 + 0.2)]), fill=B.ramp(SIGN, 0.6))
    # The bed, side on, filling the board, three plain parts that stay apart
    # at game zoom: a tall headboard at the left with a round top, a white
    # pillow against it, and a red blanket over the rest down to a lower
    # footboard. A dark edge round every part, painted first.
    floor = iy1 - 1.2
    head = (ix0 + 1.3, ix0 + 4.2)
    foot = (ix1 - 3.8, ix1 - 1.3)
    blanket = (head[1], foot[0], iy0 + 7.2, floor - 1.2)
    for g, dark in ((0.8, True), (0.0, False)):
        def fill(pal, t):
            return B.ramp(OAK, 0.0) if dark else B.ramp(pal, t)
        d.rectangle(((head[0] - g) * P.S, (iy0 + 3.0 - g) * P.S, (head[1] + g) * P.S, (floor + g) * P.S), fill=fill(CREAM, 0.78))
        d.ellipse(((head[0] - g) * P.S, (iy0 + 1.4 - g) * P.S, (head[1] + g) * P.S, (iy0 + 4.6 + g) * P.S), fill=fill(CREAM, 0.78))
        d.rectangle(((foot[0] - g) * P.S, (iy0 + 6.0 - g) * P.S, (foot[1] + g) * P.S, (floor + g) * P.S), fill=fill(CREAM, 0.7))
        x0_, x1_, y0_, y1_ = blanket
        d.polygon(sc([(x0_ - g, y0_ - g), (x1_ + g, y0_ + 0.3 - g), (x1_ + g, y1_ + g), (x1_ - 3.0, y1_ + 0.5 + g), (x0_ + 4.0, y1_ - 0.2 + g),
                      (x0_ - g, y1_ + 0.4 + g)]), fill=fill(RED, 0.9))
    # The pillow over the blanket's head, ringed dark so it stays apart
    # from the headboard.
    px0, py0, px1, py1 = head[1] + 0.9, iy0 + 4.4, head[1] + 6.6, iy0 + 8.6
    d.ellipse(((px0 - 0.8) * P.S, (py0 - 0.8) * P.S, (px1 + 0.8) * P.S, (py1 + 0.8) * P.S), fill=B.ramp(OAK, 0.0))
    d.ellipse((px0 * P.S, py0 * P.S, px1 * P.S, py1 * P.S), fill=B.ramp(CREAM, 1.0))
    x0_, x1_, y0_, y1_ = blanket
    d.line(sc([(px1 + 0.8, y0_ + 0.2), (x1_, y0_ + 0.4)]), fill=B.ramp(CREAM, 0.6), width=width(0.6))
    d.line(sc([(x0_ + 9.6, y0_ + 1.0), (x0_ + 9.0, y1_ - 0.2)]), fill=B.ramp(RED, 0.25), width=width(0.6))
    d.ellipse(((head[0] + 0.5) * P.S, (iy0 + 1.8) * P.S, (head[0] + 1.9) * P.S, (iy0 + 3.0) * P.S), fill=B.ramp(CREAM, 1.0))
    # Worn: the paint off the lower left corner, clear of the bed.
    d.polygon(sc([(ix0, iy1 + 0.2), (ix0 + 2.4, iy1 + 0.1), (ix0 + 1.0, iy1 - 1.6), (ix0, iy1 - 2.0)]), fill=B.ramp(TRIM, 0.45))


def lantern(d, lit=False):
    """An iron lantern on a hook by the door, west of it; lit, its horn panes
    glow. The pool of light round it is the lit state's light in the game."""
    f = front(-1.6)
    s, h = DOOR[0] - 4.4, DOOR[2] - 4.0
    d.line(sc([gp(s, 0, h + 3.0), f(s, h + 3.0), f(s, h + 1.4)]), fill=B.ramp(IRON, 0.3), width=width(0.5))
    x, y = f(s, h)
    d.polygon(sc([(x - 1.4, y - 1.2), (x + 1.4, y - 1.2), (x + 0.4, y - 2.2), (x - 0.4, y - 2.2)]), fill=B.ramp(IRON, 0.3))
    d.rectangle(((x - 1.3) * P.S, (y - 1.2) * P.S, (x + 1.3) * P.S, (y + 2.6) * P.S), fill=B.ramp(IRON, 0.15))
    d.rectangle(((x - 0.8) * P.S, (y - 0.7) * P.S, (x + 0.8) * P.S, (y + 2.1) * P.S), fill=B.ramp(LIT, 0.95) if lit else B.ramp(CREAM, 0.25))
    d.rectangle(((x - 1.3) * P.S, (y + 2.6) * P.S, (x + 1.3) * P.S, (y + 3.2) * P.S), fill=B.ramp(IRON, 0.3))


def mounting_block(d, sd, rnd):
    """A stone mounting block west of the door for riders: two rough steps of
    fieldstone, worn pale on their treads."""
    (u0, u1), v0, v1 = BLOCK, -7.5, -2.0
    sd.polygon(sc([gp(u0, v0), gp(u1, v0), gp(u1 + 3.0, v1 + 1.0), gp(u0 + 3.0, v1 + 1.0)]), fill=220)
    for (a, b, h, tone) in ((v0, v1, 3.0, 0.5), (v0 + 2.8, v1, 6.0, 0.58)):
        fr = front(a)
        quad(d, fr, u0, u1, 0, h, B.ramp(STONE, tone - 0.12))
        top = [gp(u0, a, h), gp(u1, a, h), gp(u1, b, h), gp(u0, b, h)]
        d.polygon(sc(top), fill=B.ramp(STONE, tone + 0.25))
        sd_ = side(u1)
        quad(d, sd_, a, b, 0, h, B.ramp(STONE, tone - 0.3))
        for _ in range(3):
            blob(d, fr, rnd.uniform(u0 + 1, u1 - 1), rnd.uniform(0.6, h - 0.6), rnd.uniform(0.8, 1.4), 0.5, B.ramp(STONE, tone - 0.24), rnd, 6)
        d.line(sc([gp(u0 + 1.5, (a + b) / 2, h + 0.05), gp(u1 - 1.5, (a + b) / 2, h + 0.05)]), fill=B.ramp(STONE, tone + 0.4), width=width(0.9))


def woodpile(d, sd, rnd):
    """Split firewood stacked against the lean-to under the eave, for the
    hearth: the end grain toward the viewer, each piece its own wedge and
    shade, the pile not quite level; a chopping block beside it with the
    axe left in it."""
    v0, v1, depth = 37.5, 53.0, 6.0
    f = side(UW + depth)
    sd.polygon(sc([gp(UW + depth, v0), gp(UW + depth, v1), gp(UW + depth + 4.0, v1 + 1.0), gp(UW + depth + 4.0, v0 + 1.0)]), fill=230)
    # The top of the pile.
    tops = []
    for k in range(9):
        v = v0 + (v1 - v0) * k / 8
        tops.append((v, 15.0 + rnd.uniform(-2.4, 1.4) - 2.6 * abs(k - 4) / 4))
    d.polygon(sc([gp(UW, v0, tops[0][1]), gp(UW + depth, v0, tops[0][1])] + [gp(UW + depth, v, h) for v, h in tops]
                 + [gp(UW, v1, tops[-1][1])]), fill=B.ramp(OAK, 0.3))
    d.polygon(sc([f(v0, 0)] + [f(v, h) for v, h in tops] + [f(v1, 0)]), fill=B.ramp(WOOD, 0.08))
    # The ends, row by row from the ground up.
    h = 0.4
    row = 0
    while h < 14.5:
        rh = rnd.uniform(1.7, 3.0)
        v = v0 + rnd.uniform(0, 1.2)
        while v < v1 - 1.0:
            w = rnd.uniform(1.4, 3.6)
            # A piece cut long stands out of the face of the pile.
            f = side(UW + depth + (rnd.uniform(0.4, 1.6) if rnd.random() < 0.25 else rnd.uniform(-0.3, 0.2)))
            lim = min((t for vv, t in tops if abs(vv - (v + w / 2)) < 2.5), default=14.0)
            if h + rh * 0.8 < lim:
                c = (v + w / 2, h + rh / 2)
                kind = rnd.random()
                pts = []
                for k in range(7):
                    a = 2 * math.pi * k / 7 + rnd.uniform(-0.2, 0.2)
                    pts.append((c[0] + w / 2 * math.cos(a) * rnd.uniform(0.85, 1.05), c[1] + rh / 2 * math.sin(a) * rnd.uniform(0.85, 1.05)))
                if kind < 0.6:       # a split wedge: one side flat
                    pts = [p for p in pts if p[1] <= c[1] + 0.2] + [(c[0] + w / 2, c[1] + 0.3), (c[0] - w / 2, c[1] + 0.3)]
                d.polygon(sc([f(*p) for p in pts]), fill=B.ramp(OAK, 0.18))
                inner = [lerp(c, p, 0.72) for p in pts]
                d.polygon(sc([f(*p) for p in inner]), fill=B.ramp(WOOD, 0.62 + rnd.uniform(-0.24, 0.22)))
                if kind > 0.82:       # a round log, not split: its rings
                    ring = [lerp(c, p, 0.4) for p in pts]
                    d.polygon(sc([f(*p) for p in ring]), outline=B.ramp(WOOD, 0.35))
                x, y = f(*c)
                d.point((x * P.S, y * P.S), fill=B.ramp(WOOD, 0.3))
            v += w + rnd.uniform(0.1, 0.4)
        h += rh
        row += 1
    # The chopping block in front of the pile, the axe in it.
    bc = (UW + depth + 4.0, v0 - 3.0)
    x, y = gp(*bc)
    sd.ellipse(((x - 1.0) * P.S, (y - 0.6) * P.S, (x + 4.5) * P.S, (y + 1.6) * P.S), fill=230)
    # A round of a trunk, sawn out of true: it leans, its top tilted, a
    # chip or two on the ground by it.
    r, hgt, lean = 2.6, 4.4, 0.9
    d.polygon(sc([(x - r, y + 0.3), (x + r, y - 0.3), (x + r + lean, y - hgt - 0.6), (x - r + lean, y - hgt + 0.5)]), fill=B.ramp(OAK, 0.4))
    d.polygon(sc([(x - r, y + 0.3), (x - r + 1.0, y + 0.2), (x - r + 1.0 + lean, y - hgt + 0.3), (x - r + lean, y - hgt + 0.5)]), fill=B.ramp(OAK, 0.62))
    tx, ty = x + lean, y - hgt
    d.polygon(sc([(tx - r, ty + 0.5), (tx - r * 0.4, ty - 0.6), (tx + r * 0.6, ty - 1.1), (tx + r, ty - 0.6), (tx + r * 0.5, ty + 0.4), (tx - r * 0.5, ty + 0.9)]),
              fill=B.ramp(WOOD, 0.7))
    d.line(sc([(tx + 0.3, ty - 0.4), (tx + 2.6, ty - 6.6)]), fill=B.ramp(WOOD, 0.55), width=width(0.7))
    d.polygon(sc([(tx - 0.6, ty - 0.6), (tx + 1.2, ty - 1.0), (tx + 1.1, ty + 0.1), (tx - 0.4, ty + 0.4)]), fill=B.ramp(IRON, 0.6))
    for cx_, cy_ in ((x - 3.6, y + 0.8), (x + 3.4, y + 1.4), (x - 1.2, y + 1.8)):
        d.polygon(sc([(cx_ - 0.7, cy_), (cx_ + 0.6, cy_ - 0.3), (cx_ + 0.4, cy_ + 0.4)]), fill=B.ramp(WOOD, rnd.uniform(0.5, 0.8)))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1241


def paint_house(lit=False, angle=0):
    lay, d, shade, sd = canvas()
    shadow(sd)
    gable_end(d, random.Random(SEED + 1), lit)
    woodpile(d, sd, random.Random(SEED + 2))
    front_wall(d, random.Random(SEED + 3), lit, angle)
    mounting_block(d, sd, random.Random(SEED + 4))
    roof(d, random.Random(SEED + 5))
    chimney(d, random.Random(SEED + 6))
    lantern(d, lit)
    sign(d, sd, random.Random(SEED + 7))
    return lay, shade


def finish(lay, shade):
    """plants.shrink, then the cast shadow with a dithered outer edge."""
    out = P.shrink(lay, PALETTE, 0.45)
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


def paint_day(angle=0):
    lay, shade = paint_house(angle=angle)
    return finish(lay, shade)


def paint_lit(angle=0):
    """The day frame with what the lit paint changes laid over it, so nothing
    else changes between the two."""
    day = paint_day(angle)
    lit_lay, _ = paint_house(lit=True, angle=angle)
    dark_lay, _ = paint_house(angle=angle)
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")
DOOR_ANGLES = (70, 100, 122)


# The catalog's anchor, frame px: the middle of the house's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1241).
ANCHOR_PX = (180, 314)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1241-inn-building_up.sql")
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")
SMOKE_ART = os.path.join(B.ROOT, "client", "scripts", "chimney_smoke.gd")
ASSET_ID = "cc041321-f924-4204-ad41-0e6688cafb0e"


def build_sheet():
    frames = [paint_day(), paint_lit()]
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


def door_frames():
    """For the day look then the lit one: the frame shut, and at each of
    DOOR_ANGLES the whole frame and the door box cut from it."""
    box = door_box()
    out = []
    for paint in (paint_day, paint_lit):
        shut = paint()
        out.append((shut, [(full, full.crop(box)) for full in (paint(a) for a in DOOR_ANGLES)]))
    return out


def build_door_sheet(frames=None):
    """DOOR_ANGLES across, the day look and the lit one down."""
    frames = frames or door_frames()
    fw, fh = frames[0][1][0][1].size
    sheet = Image.new("RGBA", (fw * len(DOOR_ANGLES), fh * 2), (0, 0, 0, 0))
    for j, (_shut, steps) in enumerate(frames):
        for i, (_full, cut) in enumerate(steps):
            sheet.paste(cut, (i * fw, j * fh))
    return sheet


def door_at():
    """Where the door box lies from the anchor, world px, and its size: the
    client's INN_DOOR_AT and INN_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def flue_offset():
    """The flue's centre from the anchor, world px: chimney_smoke.gd's entry
    for the Inn in HEARTH_FLUES."""
    if FLUE is None:
        paint_day()
    return (round(FLUE[0] * DENSITY - ANCHOR_PX[0]), round(FLUE[1] * DENSITY - ANCHOR_PX[1]))


def check(out_dir):
    """The sheets are exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor; an open door changes nothing outside its box;
    the client draws the door and the smoke where the art has them."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, "inn.png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("inn: the saved sheet differs from a fresh paint (rerun inn.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("inn: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("inn %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("inn: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    text = open(MIGRATION, encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(inn_art, '%s', 'res://assets/structures/inn.png', %d, 0, %d, %d, 1, 0)" % (name, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, "inn-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("inn-door: the saved sheet differs from a fresh paint (rerun inn.py)")
        ok = False
    box = door_box()
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), box)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), box)
            if other.tobytes() != base.tobytes():
                print("inn-door %s %d: the open door changes the frame outside its box" % (look, angle))
                ok = False
            if full.crop(box).tobytes() == shut.crop(box).tobytes():
                print("inn-door %s %d: the door does not open" % (look, angle))
                ok = False
    (dx, dy), (bw, bh) = door_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ('INN := "%s"' % ASSET_ID, "INN_DOOR_AT := Vector2(%d, %d)" % (dx, dy),
                  "INN_DOOR_FRAME := Vector2(%d, %d)" % (bw, bh), "INN_DOOR_STEPS := %d" % len(DOOR_ANGLES)):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    fx, fy = flue_offset()
    smoke = open(SMOKE_ART, encoding="utf-8").read()
    if '"%s": Vector2(%d, %d),' % (ASSET_ID, fx, fy) not in smoke:
        print("chimney_smoke.gd: HEARTH_FLUES has not the Inn's flue at (%d, %d)" % (fx, fy))
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Inn.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of painting them")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_sheet().save(os.path.join(args.out, "inn.png"))
    build_door_sheet().save(os.path.join(args.out, "inn-door.png"))
    at, size = door_at()
    print("painted inn; the flue is", flue_offset(), "world px from the anchor; the door box is at", at, "size", size)


if __name__ == "__main__":
    main()
