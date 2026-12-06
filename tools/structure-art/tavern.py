"""Paints salem's Tavern building (LLM-1224). Every pixel is drawn here, no
pack art.

    python tools/structure-art/tavern.py
    python tools/structure-art/tavern.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/tavern.py --check     # a fresh paint, margins, the anchor, the migration's rects

Writes client/assets/structures/tavern.png: two 352x400 frames (176x200 pack px
drawn at density 2, shown at render_scale 1), the day look and the lit look
(firelit windows, the lantern by the door and the warm light they throw on
the sills and the step).

A two-storey house of the 1680s, after Salem's John Ward House (1684): a steep
roof of cedar shingles, the upper storey jettied out over the lower on the
front, a cross gable at the west end, diamond-paned casements, and a big brick
chimney on the ridge. Jeff (2026-12-05) asked for a darker timber frame so it
looks "taverny and inviting": dark oak framing over lime-washed infill, which
sets it apart from the grey clapboard of the houses and stalls. The door is on
the lit front toward its east (right) end, where the common room has it
(tools/interior-art/tavern.py; LLM-1225, Jeff). The sign hangs from the arm of
a post off the near corner, by the door, turned to face the square, as tavern
signs stood by the road: hung square to the wall it is seen edge-on from here
and the tankard on it does not read.

A village house kept by a tavern keeper, not a merchant's (designer,
2026-12-05: the first draft read as "a large, prosperous half-timbered
house"): a plain frame with few studs, every timber hewn and out of true, the
daub cracked, stained under the sills and patched, damp creeping up the foot
in a ragged line; shingle courses of uneven height with a ragged eave; a
chimney of odd bricks, leaning a little, its cap uneven.

Seen corner-on like every building, with its own turn (not the stalls'): the
long front faces down and left, in the light; the gable end faces down and
right, in shade.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "landscape-art"))

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P
import fences as F

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2
FW, FH = 176, 200

# The house on the ground (pack px): near corner N, and the two directions its
# faces run in. A runs along the front from the near corner to the left one, BV
# along the gable end from the front to the back.
N = (122.0, 181.0)
A = (-1.0, -0.30)
BV = (0.60, -0.50)
UW, VD = 92.0, 50.0
G = 46.0            # the girt the upper storey stands on: the door clears a hat
J = 9.0             # how far the upper storey juts out over the front (Jeff picked it over flush, 2026-12-05)
E = 82.0            # the eaves
OV = 3.0            # eave and verge overhang
RV = (VD - J) / 2   # the ridge, from the front


def set_jetty(j):
    """How far the upper storey juts out (0: flush), and the ridge with it."""
    global J, RV
    J, RV = j, (VD - j) / 2
PEAK = 40.0         # the ridge over the eaves: a steep roof

# The door, u along the front; the cross gable over it; the chimney's place on
# the ridge; the sign post's foot.
DOOR = (69.5, 79.5, 38.0)          # u, u, its head: toward the east end, where the common room has it (LLM-1225)
XG = (2.0, 34.0, 30.0)             # the cross gable's u, u, and its rise
CHIMNEY = (55.0, 68.0)             # u, u
SIGN_POST = (114.0, -8.0)          # u, v: off the near (east) corner, in the square, clear of the doorway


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


def blob(d, f, s, h, r, q, col, rnd, n=7):
    """An irregular patch on a face around (s, h), r across and q high."""
    pts = []
    for k in range(n):
        w = 2 * math.pi * k / n
        m = rnd.uniform(0.6, 1.15)
        pts.append(f(s + r * m * math.cos(w), h + q * m * math.sin(w)))
    d.polygon(sc(pts), fill=col)


# ---------------------------------------------------------------- colours

OAK = ["120d0a", "1b140f", "251b14", "30241b", "3e3024", "4e3e30", "625040"]  # the frame: dark, oiled, weathering grey
DAUB = ["665a46", "82745a", "9e8f70", "b8a784", "cebe98", "dccca6"]           # lime-washed infill, warm
GRIME = ["443c30", "564c3c", "6c604c"]
WATTLE = ["3a2a1c", "523c28"]                                                 # where the daub has fallen away
SHINGLE = ["221d19", "322a24", "443a30", "584a3e", "6e5e4e", "887460"]        # cedar, weathered
NEWER = ["4e3c2c", "665040", "7e6650"]                                        # a few shingles replaced
STONE = ["35332f", "4c4a45", "66635c", "827e75", "9e998e"]
BRICK = ["281c18", "3a2a22", "4e382c", "624438", "765446", "8a6656"]
GLASS = ["10141a", "1c2430", "2c3a4a", "48586a", "6a7c8c"]                    # leaded glass by day
LIT = ["4a2008", "7a3a10", "b2621a", "dc9232", "f6c25e", "ffe8a8"]            # firelight
WARM = ["5a3a22", "86603a", "b48a52", "dcb070", "eed096"]                     # what the firelight falls on
IRON = ["141210", "24201c", "34302a", "4a4640"]
SIGN = ["3a1a12", "5a2a1c", "7a3a28", "984c34"]                               # red ochre
CREAM = ["8a7c60", "b4a684", "d8cca8", "eee4c4"]
MOSS = ["26331a", "3a4c22", "53682e", "6f853e"]
DAMP = ["22241a", "32352a", "454838"]
BARREL = ["2a1e14", "3e2c1c", "584026", "725432", "8c6a40"]
PALETTE = OAK + DAUB + GRIME + WATTLE + SHINGLE + NEWER + STONE + BRICK + GLASS + IRON + SIGN + CREAM + MOSS + DAMP + BARREL
LIT_PALETTE = LIT + WARM + PALETTE


# ---------------------------------------------------------------- pieces

def quad(d, f, s0, s1, h0, h1, col):
    d.polygon(sc([f(s0, h0), f(s1, h0), f(s1, h1), f(s0, h1)]), fill=col)


# The frame is heavy oak: every timber drawn this much thicker than its nominal
# size, so the dark frame carries the look at game zoom.
TIMBER = 1.4


def member(d, f, a, b, w, tone, rnd, pal=OAK, bow=0.6):
    """A hewn timber on a face from (s, h) a to b, about w thick: no two the
    same width, its edges waver, it bows a little off true, its lit edge
    (toward the upper left) catches the light, and checks run along it."""
    w *= TIMBER * rnd.uniform(0.85, 1.15)
    ds, dh = b[0] - a[0], b[1] - a[1]
    n = math.hypot(ds, dh) or 1.0
    ns, nh = -dh / n, ds / n
    if ns * -1 + nh * 1 < 0:        # the normal toward the light
        ns, nh = -ns, -nh
    k = max(2, int(n / 5))
    bend = rnd.uniform(-bow, bow) * min(1.0, n / 20)
    lo, hi = [], []
    for i in range(k + 1):
        t = i / k
        o = bend * math.sin(math.pi * t)
        s, h = a[0] + ds * t + ns * o, a[1] + dh * t + nh * o
        lo.append(f(s - ns * (w / 2 - rnd.uniform(0, 0.45)), h - nh * (w / 2 - rnd.uniform(0, 0.45))))
        hi.append(f(s + ns * (w / 2 - rnd.uniform(0, 0.45)), h + nh * (w / 2 - rnd.uniform(0, 0.45))))
    d.polygon(sc(lo + hi[::-1]), fill=B.ramp(pal, tone))
    # The lit edge, broken where the timber is checked or worn.
    run = []
    for p in hi:
        if rnd.random() < 0.82:
            run.append(p)
        elif len(run) > 1:
            d.line(sc(run), fill=B.ramp(pal, tone + 0.2), width=width(0.45))
            run = []
    if len(run) > 1:
        d.line(sc(run), fill=B.ramp(pal, tone + 0.2), width=width(0.45))
    for _ in range(max(1, int(n / 10))):
        t0 = rnd.uniform(0.05, 0.75)
        t1 = min(0.98, t0 + rnd.uniform(0.08, 0.3))
        o = rnd.uniform(-0.25, 0.25) * w
        p0 = f(a[0] + ds * t0 + ns * o, a[1] + dh * t0 + nh * o)
        p1 = f(a[0] + ds * t1 + ns * o, a[1] + dh * t1 + nh * o)
        d.line(sc([p0, p1]), fill=B.ramp(pal, tone - 0.22), width=width(0.3))


def daub(d, f, s0, s1, h0, h1, tone, rnd):
    """Lime-washed infill on a face: blotched and uneven, hairline cracks, a
    spot here and there where the daub has fallen off the wattle."""
    quad(d, f, s0, s1, h0, h1, B.ramp(DAUB, tone))
    for _ in range(int((s1 - s0) * (h1 - h0) / 75)):
        blob(d, f, rnd.uniform(s0, s1), rnd.uniform(h0, h1), rnd.uniform(1.0, 3.2), rnd.uniform(0.6, 1.8),
             B.ramp(DAUB, tone + rnd.uniform(-0.14, 0.05)), rnd)
    for _ in range(int((s1 - s0) * (h1 - h0) / 260)):
        s, h = rnd.uniform(s0 + 2, s1 - 2), rnd.uniform(h0 + 3, h1 - 3)
        pts = [f(s, h)]
        for _k in range(3):
            s += rnd.uniform(-1.4, 1.4)
            h -= rnd.uniform(0.8, 2.0)
            pts.append(f(s, h))
        d.line(sc(pts), fill=B.ramp(DAUB, tone - 0.3), width=width(0.3))
    for _ in range(int((s1 - s0) / 30) + 1):
        s, h = rnd.uniform(s0 + 3, s1 - 3), rnd.uniform(h0 + 4, h1 - 4)
        blob(d, f, s, h, rnd.uniform(0.9, 1.6), rnd.uniform(0.6, 1.1), B.ramp(DAUB, tone - 0.32), rnd, 6)
        for k in range(2):
            d.line(sc([f(s - 0.8, h - 0.4 + 0.7 * k), f(s + 0.8, h - 0.3 + 0.7 * k)]), fill=B.ramp(WATTLE, 0.4 + 0.4 * k), width=width(0.35))


def damp_foot(d, f, s0, s1, h, rnd, skip=()):
    """Rain-splash and damp up the foot of a wall in a ragged line, higher in
    places, never as a band."""
    s = s0
    while s < s1:
        w = rnd.uniform(1.5, 5.0)
        if not any(a - 0.5 < s < b + 0.5 for a, b in skip):
            up = abs(rnd.gauss(0, 2.2)) + 0.6
            pts = [f(s, h), f(min(s1, s + w), h)]
            for k in range(4, -1, -1):
                pts.append(f(s + w * k / 4, h + up * rnd.uniform(0.3, 1.0)))
            d.polygon(sc(pts), fill=B.ramp(GRIME, rnd.uniform(0.0, 0.8)))
            if rnd.random() < 0.35:
                blob(d, f, s + w / 2, h + up + rnd.uniform(0.5, 2.0), rnd.uniform(0.5, 1.2), rnd.uniform(0.4, 0.9),
                     B.ramp(DAMP, rnd.uniform(0.3, 1.0)), rnd, 6)
        s += w


def drips(d, f, s0, s1, h, tone, rnd):
    """Stain run down the daub from a sill's ends and middle."""
    for s in (s0 + rnd.uniform(0, 1.5), (s0 + s1) / 2 + rnd.uniform(-1, 1), s1 - rnd.uniform(0, 1.5)):
        if rnd.random() < 0.75:
            ln = rnd.uniform(3.0, 9.0)
            d.line(sc([f(s, h), f(s + rnd.uniform(-0.4, 0.4), h - ln * 0.5), f(s + rnd.uniform(-0.5, 0.5), h - ln)]),
                   fill=B.ramp(DAUB, tone - rnd.uniform(0.16, 0.28)), width=width(rnd.uniform(0.35, 0.7)))


def footing(d, f, s0, s1, tone, rnd, h=4.0):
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
    while c < s1 - h0 + step:       # s - h = c
        a, b = max(h0, s0 - c), min(h1, s1 - c)
        if b > a:
            d.line(sc([f(c + a, a), f(c + b, b)]), fill=col, width=width(0.38))
        c += step
    c = s0 + h0 - step
    while c < s1 + h1 + step:       # s + h = c
        a, b = max(h0, c - s1), min(h1, c - s0)
        if b > a:
            d.line(sc([f(c - a, a), f(c - b, b)]), fill=col, width=width(0.38))
        c += step


def lit_glass(d, f, a, b, h0, h1, rnd, inside="", dim=0.0):
    """A casement's glass lit from within: each pane its own brightness (old
    glass, the fire moving), brightest low in the middle, and what stands in
    the room: a shoulder and head against the light, or a cloth half drawn."""
    quad(d, f, a, b, h0, h1, B.ramp(LIT, 0.55 * (1 - dim)))
    step = 2.1
    for i in range(int((b - a) / step * 2) + 3):
        for j in range(int((h1 - h0) / step * 2) + 3):
            s, h = a + (i - 0.5) * step / 2, h0 + (j - 0.5) * step / 2
            if (i + j) % 2:
                continue
            lift = 1 - (h - h0) / (h1 - h0)
            t = (0.42 + 0.42 * lift + rnd.uniform(-0.2, 0.14)) * (1 - dim)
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
    """A pair of diamond-paned casements in a dark oak frame, with a sill, a
    little out of square. By day the glass is dark and takes the sky in its
    upper panes; lit, it glows from the fire inside (dim: a room with only a
    candle), the sill and the frame round it take a warm edge, and a little
    light spills on the wall under it. shut: plank shutters closed over it,
    day and night, light showing only between the boards."""
    k = rnd.uniform(-0.5, 0.5)
    d.polygon(sc([f(s0 - 1.0, h0 - 1.0), f(s1 + 1.0, h0 - 1.0 + k * 0.4), f(s1 + 1.0, h1 + 1.0 + k * 0.6), f(s0 - 1.0, h1 + 1.0)]), fill=B.ramp(OAK, tone - 0.15))
    m = (s0 + s1) / 2
    glass_rnd = random.Random(rnd.random())
    for j, (a, b) in enumerate(((s0, m - 0.35), (m + 0.35, s1))):
        if shut:
            continue
        if lit:
            lit_glass(d, f, a, b, h0, h1, glass_rnd, inside[j], dim)
        else:
            quad(d, f, a, b, h0, h1, B.ramp(GLASS, 0.25 + 0.1 * tone))
            quad(d, f, a, b, h1 - (h1 - h0) * 0.35, h1, B.ramp(GLASS, 0.55 + 0.15 * tone))
            for _ in range(2):       # an odd pane catching the light
                s, h = glass_rnd.uniform(a + 0.6, b - 0.6), glass_rnd.uniform(h0 + 1, h1 - 1)
                d.polygon(sc([f(s - 0.8, h), f(s, h + 0.8), f(s + 0.8, h), f(s, h - 0.8)]), fill=B.ramp(GLASS, 0.9))
            lattice(d, f, a, b, h0, h1, B.ramp(IRON, 0.2))
    if shut:
        shutters(d, f, s0, s1, h0, h1, tone, glass_rnd, lit)
    else:
        member(d, f, (m, h0 - 0.4), (m, h1 + 0.4), 0.9, tone, rnd, bow=0.2)
    if lit and not shut and sill and dim < 0.5:
        # A little light thrown on the daub under the sill, ragged, fading.
        pts = [f(s0 - 0.6, h0 - 1.6), f(s1 + 0.6, h0 - 1.6)]
        for k in range(6, -1, -1):
            pts.append(f(s0 + (s1 - s0) * k / 6, h0 - 1.6 - (1.3 - 0.8 * abs(k - 3) / 3) * glass_rnd.uniform(0.6, 1.0)))
        d.polygon(sc(pts), fill=B.ramp(WARM, 0.42))
    if sill:
        member(d, f, (s0 - 1.6, h0 - 0.8), (s1 + 1.6, h0 - 0.8 + k * 0.3), 1.4, tone + 0.1, rnd, bow=0.2)
        if lit and not shut:
            # The glow on the sill's top and the jambs.
            d.line(sc([f(s0 - 0.4, h0 - 0.1), f(s1 + 0.4, h0 - 0.1 + k * 0.3)]), fill=B.ramp(WARM, 0.85), width=width(0.5))
    if lit and not shut:
        for s in (s0 - 0.8, s1 + 0.8):
            d.line(sc([f(s, h0 + 1.0), f(s, h0 + (h1 - h0) * 0.6)]), fill=B.ramp(WARM, 0.45), width=width(0.4))


def shutters(d, f, s0, s1, h0, h1, tone, rnd, lit=False):
    """Two plank shutters closed over a window: uneven boards, a batten across
    each, one hanging a little off true. Lit, the fire shows only in the
    cracks between the boards."""
    m = (s0 + s1) / 2
    for a, b, drop in ((s0 - 0.6, m, 0.0), (m, s1 + 0.6, rnd.uniform(0.3, 0.8))):
        quad(d, f, a, b, h0 - 0.4 - drop, h1 + 0.4 - drop, B.ramp(LIT, 0.3) if lit else B.ramp(OAK, 0.05))
        cuts = uneven(3, rnd)
        for k in range(3):
            c0, c1 = a + (b - a) * cuts[k] + 0.15, a + (b - a) * cuts[k + 1] - 0.15
            quad(d, f, c0, c1, h0 - 0.3 - drop + rnd.uniform(0, 0.3), h1 + 0.3 - drop - rnd.uniform(0, 0.3), B.ramp(OAK, tone + rnd.uniform(-0.04, 0.08)))
        member(d, f, (a + 0.2, (h0 + h1) / 2 - drop), (b - 0.2, (h0 + h1) / 2 - drop + 0.3), 1.0, tone + 0.12, rnd, bow=0.1)


def corner_wear(d, f, s, h0, h1, tone, rnd):
    """Wear gathered at a corner of the house: grime and damp where the rain
    comes off the post, daub broken away from the wattle near the foot."""
    for _ in range(9):
        ds = rnd.uniform(0.0, 5.0) * (1 if s < UW / 2 else -1)
        h = h0 + abs(rnd.gauss(0, (h1 - h0) * 0.3))
        blob(d, f, s + ds, h, rnd.uniform(0.8, 2.2), rnd.uniform(0.8, 2.0), B.ramp(GRIME, rnd.uniform(0.2, 1.0)), rnd)
    ds = 3.0 * (1 if s < UW / 2 else -1)
    sp = s + ds
    blob(d, f, sp, h0 + 3.0, 1.8, 1.4, B.ramp(DAUB, tone - 0.34), rnd, 7)
    for k in range(3):
        d.line(sc([f(sp - 1.2, h0 + 2.2 + 0.7 * k), f(sp + 1.2, h0 + 2.3 + 0.7 * k)]), fill=B.ramp(WATTLE, 0.3 + 0.3 * (k % 2)), width=width(0.35))


# ---------------------------------------------------------------- the house

LIGHT, SHADE = 0.72, 0.38      # how the front and the gable end take the light
FRAME_TONE = 0.36              # the frame on the lit front


def shadow(sd):
    """The house's shadow on the ground, falling down and to the right off the
    gable end, close against it: strongest at the wall, its outer edge broken
    by the dither in finish()."""
    a, b = gp(UW, -J), gp(UW, VD)
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([a, b, (b[0] + 14 * grow, b[1] + 3 * grow), (a[0] + 9 * grow, a[1] + 6 * grow)]), fill=v)


def gable_end(d, rnd, lit=False):
    """The gable end at u=UW, in shade: the ground storey, the upper storey
    (flush with the jetty's front), the gable over it with a small window."""
    f = side(UW)
    footing(d, f, 0, VD, SHADE, rnd)
    daub(d, f, 0, VD, 4, G, SHADE + 0.06, rnd)
    daub(d, f, -J, VD, G, E, SHADE + 0.06, rnd)
    apex = (RV, E + PEAK)
    d.polygon(sc([f(-J, E), f(VD, E), f(*apex)]), fill=B.ramp(DAUB, SHADE + 0.02))
    damp_foot(d, f, 0, VD, 4, rnd)
    window(d, f, 26.0, 37.0, 17.0, 30.0, SHADE, rnd, lit, inside=("", "cloth"))
    drips(d, f, 25.0, 38.0, 16.0, SHADE + 0.06, rnd)
    window(d, f, 9.0, 18.0, G + 11.0, E - 9.0, SHADE, rnd, lit)
    window(d, f, RV - 3.5, RV + 3.5, E + 10.0, E + 18.0, SHADE - 0.05, rnd, sill=False)
    # The frame: corner posts, sill, girt, plate, a stud or two and a brace.
    tone = SHADE - 0.08
    member(d, f, (0.2, 4), (0.2, G), 2.4, tone + 0.06, rnd)
    member(d, f, (VD - 0.8, 4), (VD - 0.8, G), 2.2, tone, rnd)
    member(d, f, (0, 4.4), (VD, 4.2), 1.8, tone, rnd)
    member(d, f, (14.0, 4.4), (14.3, G), 1.5, tone, rnd)
    member(d, f, (0.5, 9.0), (12.0, G - 1.0), 1.4, tone, rnd, bow=1.4)
    member(d, f, (-J, G + 0.6), (VD, G + 0.9), 2.6, tone + 0.05, rnd)
    # The end joist of the jetty, seen from the side where it runs out over
    # the lower wall: the step in the corner that shows the overhang.
    if J:
        member(d, f, (-J, G - 1.5), (0.6, G - 1.5), 2.2, tone, rnd, bow=0.1)
    member(d, f, (-J + 0.9, G), (-J + 0.9, E), 2.2, tone + 0.06, rnd)
    member(d, f, (VD - 0.8, G), (VD - 0.8, E), 2.0, tone, rnd)
    member(d, f, (22.0, G + 1.5), (22.4, E - 1.0), 1.4, tone, rnd)
    member(d, f, (40.5, G + 1.5), (40.2, E - 1.0), 1.3, tone, rnd)
    member(d, f, (-J, E - 0.5), (VD, E - 0.2), 2.2, tone + 0.04, rnd)
    member(d, f, (3.0, E + 4.5), (VD - 3.0, E + 4.0), 1.4, tone, rnd)       # the collar


def front_lower(d, rnd, lit=False, angle=0):
    """The ground storey's front: footing, daub, the frame, the door and the
    windows, and the shade the jetty throws on it."""
    f = front(0)
    footing(d, f, 0, UW, LIGHT, rnd)
    daub(d, f, 0, UW, 4, G, LIGHT, rnd)
    # Newer daub over an old repair, not square and not quite the old colour.
    blob(d, f, 55.5, 12.0, 3.6, 3.0, B.ramp(DAUB, LIGHT + 0.12), random.Random(5), 9)
    blob(d, f, 56.7, 13.0, 2.0, 1.6, B.ramp(DAUB, LIGHT + 0.2), random.Random(6), 7)
    damp_foot(d, f, 0, UW, 4, rnd, skip=((DOOR[0], DOOR[1]),))
    # No two windows alike: a narrow one at the west end with only a candle
    # behind it, the taproom's wide one, and one more west of the door.
    windows = ((3.5, 11.0, 20.0, 29.0, ("", ""), 0.45), (17.0, 30.0, 17.0, 31.0, ("cloth", ""), 0.0),
               (36.5, 48.0, 18.5, 30.0, ("", "figure"), 0.0))
    for s0, s1, h0, h1, inside, dim in windows:
        window(d, f, s0, s1, h0, h1, LIGHT, rnd, lit, inside=inside, dim=dim)
        drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.0, LIGHT, rnd)
    for s in (0.0, UW):
        corner_wear(d, f, s, 4.0, G, LIGHT, rnd)
    door(d, rnd, lit, angle)
    # The frame: posts at the corners, the door and the bays, a brace at each
    # end, one stud. Plain, nothing for show.
    tone = FRAME_TONE
    member(d, f, (0, 4.4), (UW, 4.6), 2.0, tone, rnd)
    for s, w in ((0.9, 2.4), (14.0, 1.8), (33.2, 1.6), (51.5, 1.8), (DOOR[0] - 1.4, 2.0), (DOOR[1] + 1.3, 2.0), (UW - 0.6, 2.6)):
        member(d, f, (s, 4.4), (s + rnd.uniform(-0.6, 0.6), G), w, tone + rnd.uniform(-0.04, 0.04), rnd)
    member(d, f, (DOOR[0] - 1.4, DOOR[2] + 0.8), (DOOR[1] + 1.3, DOOR[2] + 1.2), 1.8, tone + 0.05, rnd)       # the lintel
    member(d, f, (60.5, 5.4), (61.3, G - 1), 1.2, tone, rnd)
    member(d, f, (1.6, G - 13.0), (9.0, G - 1.5), 1.2, tone, rnd, bow=0.4)              # a short brace up under the girt
    member(d, f, (UW - 1.6, 6.0), (UW - 8.5, G - 2.0), 1.4, tone, rnd, bow=1.8)         # a long one from the corner's foot
    # The shadow the jetty casts on the wall under it: the light comes from
    # the upper left, so it reaches down about as far as the jetty stands out,
    # a little further to the right, its edge ragged.
    if J:
        edge = [f(UW * j / 12, G - J * (0.7 + 0.25 * j / 12) - rnd.uniform(0, 0.6)) for j in range(12, -1, -1)]
        d.polygon(sc([f(0, G), f(UW, G)] + edge), fill=B.ramp(DAUB, LIGHT - 0.34))


def doorway():
    """The doorway's outline on the frame, pack px: what an open door shows."""
    u0, u1, top = DOOR
    f = front(0)
    return [f(u0 - 0.1, 4.0), f(u1 + 0.1, 4.0), f(u1 + 0.1, top + 0.1), f(u0 - 0.1, top + 0.1)]


def open_door(d, rnd, lit, angle):
    """The door standing `angle` degrees open, swung inward on its hinges at the
    doorway's west jamb, seen through the doorway: the room beyond (dim by
    day, daylight on the floor inside; firelit when the house is lit) and the
    leaf turned in toward us, darker the further it turns from the light. The
    leaf is painted on a layer of its own and laid in through the doorway, so
    nothing outside the doorway changes."""
    u0, u1, top = DOOR
    f = front(0)
    way = doorway()
    if lit:
        for k in range(6):
            a, b = 4.0 + (top - 4.0) * k / 6, 4.0 + (top - 4.0) * (k + 1) / 6
            quad(d, f, u0, u1, a, b, B.ramp(LIT, 0.72 - 0.11 * k))
        quad(d, f, u0, u1, 4.0, 7.0, B.ramp(WARM, 0.5))
    else:
        # By day: the dim room, and the daylight the doorway lets in lying on
        # the floorboards just inside, so the door reads as open.
        quad(d, f, u0, u1, 4.0, top, B.ramp(OAK, 0.12))
        d.polygon(sc([f(u0, 4.0), f(u1, 4.0), f(u1 - 1.2, 10.0), f(u0 + 1.6, 10.0)]), fill=B.ramp(BARREL, 0.85))
        d.polygon(sc([f(u0 + 1.6, 10.0), f(u1 - 1.2, 10.0), f(u1 - 2.2, 13.0), f(u0 + 2.6, 13.0)]), fill=B.ramp(BARREL, 0.55))
    img = d._image
    leaf = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(leaf)
    turn = math.radians(angle)
    wide = u1 - u0

    def at(t, h):
        """A point t of the way across the leaf from its hinge, at height h."""
        return gp(u0 + t * wide * math.cos(turn), t * wide * math.sin(turn), h)
    # Lit by the street on its outer face as it turns: lighter than the dark
    # room behind it, so it reads as a leaf, not a slab across the doorway.
    shade = 0.66 - 0.22 * math.sin(turn)
    cuts = [0.0, 0.27, 0.52, 0.77, 1.0]
    for k in range(4):
        a, b = cuts[k] + 0.02, cuts[k + 1] - 0.02
        t = shade + (0.05, -0.03, 0.06, -0.02)[k]
        ld.polygon(sc([at(a, 4.3), at(b, 4.3), at(b, top - 0.3), at(a, top - 0.3)]), fill=B.ramp(OAK, t))
        ld.line(sc([at(a, 4.6), at(a, top - 0.5)]), fill=B.ramp(OAK, t + 0.14), width=width(0.35))
    for h in (11.0, 31.0):        # the strap hinges, along the leaf from the jamb
        ld.line(sc([at(0.0, h), at(0.7, h + 0.3)]), fill=B.ramp(IRON, 0.25), width=width(1.1))
    # Its free edge catches the light from the room (lit) or the street.
    ld.line(sc([at(1.0, 4.5), at(1.0, top - 0.4)]), fill=B.ramp(WARM, 0.8) if lit else B.ramp(BARREL, 0.85), width=width(0.7))
    # The hinge edge, dark against the jamb: the pivot holds still.
    ld.line(sc([at(0.0, 4.5), at(0.0, top - 0.4)]), fill=B.ramp(OAK, 0.0), width=width(0.5))
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).polygon(sc(way), fill=255)
    leaf.putalpha(ImageChops.multiply(leaf.getchannel("A"), mask))
    img.alpha_composite(leaf)
    if lit:
        # Firelight out through the doorway: the far jamb's edge, and a
        # spill on the step that fades from the sill.
        d.line(sc([f(u1 + 0.3, 5.0), f(u1 + 0.3, top - 3.0)]), fill=B.ramp(WARM, 0.62), width=width(0.5))
        s0, s1 = gp(u0 + 1.0, -0.4, 0.7), gp(u1 - 0.6, -0.4, 0.7)
        s2, s3 = gp(u1 - 2.2, -3.4, 0.7), gp(u0 + 2.4, -3.4, 0.7)
        d.polygon(sc([s0, s1, s2, s3]), fill=B.ramp(WARM, 0.55))


def door(d, rnd, lit=False, angle=0):
    """The door: oak boards, iron strap hinges, a ring to lift the latch, worn
    pale where hands push it; a worn stone step before it. Lit, the lantern
    warms the step and the door's edge, and firelight shows under it. `angle`
    above 0: standing that far open (open_door)."""
    u0, u1, top = DOOR
    f = front(0)
    quad(d, f, u0 - 0.4, u1 + 0.4, 4.0, top + 0.4, B.ramp(OAK, 0.05))
    cuts = [0.0, 0.27, 0.52, 0.77, 1.0]
    for k in range(4):
        a, b = u0 + (u1 - u0) * cuts[k] + 0.12, u0 + (u1 - u0) * cuts[k + 1] - 0.12
        t = 0.48 + (0.06, -0.04, 0.08, -0.02)[k]
        quad(d, f, a, b, 4.2 + rnd.uniform(0, 0.4), top - rnd.uniform(0, 0.4), B.ramp(OAK, t))
        d.line(sc([f(a + 0.2, 4.6), f(a + 0.2, top - 0.5)]), fill=B.ramp(OAK, t + 0.2), width=width(0.35))
    for h in (11.0, 31.0):
        member(d, f, (u0 - 1.0, h), (u0 + (u1 - u0) * 0.7, h + 0.3), 1.1, 0.12, rnd, IRON, bow=0.1)
    s, h = u1 - 2.0, 20.0
    d.polygon(sc([f(s - 2.6, h - 1.6), f(s + 1.0, h - 1.8), f(s + 1.4, h + 2.4), f(s - 2.4, h + 2.6)]), fill=B.ramp(OAK, 0.7))
    x, y = f(s, h)
    d.ellipse(((x - 0.9) * P.S, (y - 0.4) * P.S, (x + 0.9) * P.S, (y + 1.4) * P.S), outline=B.ramp(IRON, 0.9), width=width(0.45))
    if lit:
        quad(d, f, u0 + 0.2, u1 - 0.2, 4.0, 4.9, B.ramp(LIT, 0.7))
        d.line(sc([f(u1 + 0.1, 6.0), f(u1 + 0.1, top * 0.5)]), fill=B.ramp(WARM, 0.4), width=width(0.4))
    # Open, it is painted over the shut door: the shut one is still drawn
    # first, so every random draw after it, and the house, stay the same.
    if angle:
        open_door(d, rnd, lit, angle)
    # The step: a flat stone, hollowed where feet land.
    g0, g1, g2, g3 = gp(u0 - 1.2, -5.5, 0.6), gp(u1 + 1.6, -5.2, 0.6), gp(u1 + 1.4, 0, 0.6), gp(u0 - 1.0, 0, 0.6)
    d.polygon(sc([g0, g1, (g1[0], g1[1] + 1.4), (g0[0], g0[1] + 1.4)]), fill=B.ramp(STONE, 0.25))
    d.polygon(sc([g0, g1, g2, g3]), fill=B.ramp(STONE, 0.68))
    c0, c1 = gp(u0 + 2.0, -3.6, 0.6), gp(u1 - 1.6, -1.2, 0.6)
    d.ellipse(sc([(c0[0], c0[1] - 0.6), (c1[0], c1[1] + 0.6)]), fill=B.ramp(WARM, 0.62) if lit else B.ramp(STONE, 0.86))


def front_upper(d, rnd, lit=False):
    """The upper storey's front, jettied out J over the ground storey: the girt
    with a plain drop under each corner post, daub, frame and windows."""
    f = front(-J)
    daub(d, f, 0, UW, G, E, LIGHT + 0.04, rnd)
    damp_foot(d, f, 0, UW, G + 2.0, random.Random(rnd.random()))
    # The rooms let upstairs: one with its shutters closed, one dim.
    windows = ((7.5, 17.0, G + 13.0, E - 11.0, ("cloth", ""), 0.0, False), (38.5, 47.0, G + 12.0, E - 10.0, ("", ""), 0.0, True),
               (56.5, 67.5, G + 11.0, E - 9.0, ("", "figure"), 0.0, False), (78.5, 85.5, G + 13.5, E - 11.5, ("", ""), 0.6, False))
    for s0, s1, h0, h1, inside, dim, shut in windows:
        window(d, f, s0, s1, h0, h1, LIGHT, rnd, lit, inside=inside, dim=dim, shut=shut)
        drips(d, f, s0 - 1.0, s1 + 1.0, h0 - 1.0, LIGHT + 0.04, rnd)
    for s in (0.0, UW):
        corner_wear(d, f, s, G + 2.0, E - 2.0, LIGHT + 0.04, rnd)
    tone = FRAME_TONE
    for s, w in ((0.9, 2.4), (XG[0], 1.8), (XG[1], 1.8), (52.5, 1.6), (71.0, 1.6), (UW - 0.6, 2.6)):
        member(d, f, (s, G + 1.5), (s + rnd.uniform(-0.5, 0.5), E - 0.5), w, tone + rnd.uniform(-0.04, 0.04), rnd)
    member(d, f, (24.0, G + 2.5), (24.5, E - 1.5), 1.1, tone, rnd)
    member(d, f, (XG[1] + 0.5, G + 3.0), (36.5, E - 4.0), 1.2, tone, rnd, bow=1.4)
    member(d, f, (71.5, E - 2.5), (76.0, G + 9.0), 1.1, tone, rnd, bow=0.5)
    member(d, f, (0, E - 0.6), (UW, E - 0.3), 2.2, tone + 0.04, rnd)          # the plate
    # Under the jetty: a curved bracket from each lower post out to the
    # girt, and the floor joists' ends in a row under it, the shadowed wall
    # showing between them.
    if J:
        for s, seed in ((0.9, 1), (14.0, 2), (51.5, 3), (DOOR[1] + 1.3, 4), (UW - 0.6, 5)):
            member(d, side(s), (0.0, G - 12.0), (-J + 0.8, G - 1.2), 1.9, tone + 0.06, random.Random(seed), bow=1.6)
    s = 2.2
    while J and s < UW - 1.0:
        w = rnd.uniform(1.6, 2.2)
        h0, h1 = G - 3.0 + rnd.uniform(0, 0.4), G - rnd.uniform(0, 0.2)
        quad(d, f, s, s + w, h0, h1, B.ramp(OAK, tone + rnd.uniform(0.0, 0.12)))
        d.line(sc([f(s, h1), f(s + w, h1)]), fill=B.ramp(OAK, tone + 0.28), width=width(0.4))
        s += w + rnd.uniform(2.6, 3.6)
    # The girt across the jetty's front, and plain drops under its corner posts.
    member(d, f, (-0.4, G + 0.6), (UW + 0.4, G + 0.9), 2.2, tone + 0.08, rnd)
    for s in (0.9, UW - 0.6):
        x, y = f(s, G - 0.6)
        d.polygon(sc([(x - 1.0, y), (x + 1.0, y), (x + 0.7, y + 2.0), (x - 0.7, y + 2.0)]), fill=B.ramp(OAK, 0.3))


def cross_gable(d, rnd, lit=False):
    """The gable over the door, in the front's plane: daub, one stud each side
    of a small attic window."""
    f = front(-J)
    u0, u1, rise = XG
    m = (u0 + u1) / 2
    d.polygon(sc([f(u0, E - 0.6), f(u1, E - 0.6), f(m, E + rise)]), fill=B.ramp(DAUB, LIGHT + 0.06))
    for _ in range(14):
        s, h = rnd.uniform(u0 + 6, u1 - 6), rnd.uniform(E, E + rise * 0.6)
        blob(d, f, s, h, rnd.uniform(1.0, 2.6), rnd.uniform(0.6, 1.4), B.ramp(DAUB, LIGHT + rnd.uniform(-0.1, 0.04)), rnd)
    window(d, f, m - 4.0, m + 4.0, E + 5.0, E + 12.0, LIGHT, rnd, lit, sill=False)
    tone = FRAME_TONE
    member(d, f, (u0 + 1, E + 1.5), (u1 - 1, E + 1.8), 1.6, tone, rnd)
    for s in (m - 7.0, m + 7.5):
        top = E + rise * (1 - abs(s - m) / ((u1 - u0) / 2)) - 0.8
        member(d, f, (s, E + 2.0), (s, top), 1.2, tone, rnd)


def uneven(n, rnd, lo=0.6, hi=1.4):
    """n cut points from 0 to 1, no two spans alike."""
    w = [rnd.uniform(lo, hi) for _ in range(n)]
    cuts, at = [0.0], 0.0
    for x in w:
        at += x / sum(w)
        cuts.append(at)
    return cuts


def slope_shingles(d, at, rows, n, rnd, gone=0.0, moss=6, newer=0.015):
    """Courses of cedar shingles over a slope mapped by at(s, t), s across and
    t from the eave (0) up (1). Courses of uneven height, painted from the
    eave up so each course's butts lie over the one below; the eave course
    ragged, a few shingles slipped, split or newer, moss low down at the
    shaded end."""
    d.polygon(sc([at(k / 16, 0) for k in range(17)] + [at(k / 16, 1) for k in range(16, -1, -1)]), fill=B.ramp(SHINGLE, 0.1))
    bands = uneven(rows, rnd, 0.7, 1.3)
    for r in range(rows):
        cuts = uneven(n, rnd)
        off = rnd.uniform(0.25, 0.75) / n * (r % 2 + 0.3)
        tb0, tb1 = bands[r], bands[r + 1]
        hgt = tb1 - tb0
        for k in range(n + 1):
            s0 = max(0.0, (cuts[k] if k < n else 1.0) - off)
            s1 = min(1.0, (cuts[k + 1] if k < n else 1.0 + off) - off - 0.006)
            if s1 - s0 < 0.01:
                continue
            slip = rnd.uniform(-0.3, 0.12) * hgt * (2.0 if r == 0 else 1.0)
            tilt = rnd.uniform(-0.08, 0.08) * hgt * (4.0 if rnd.random() < 0.04 else 1.0)
            t0, t1 = max(-0.02, tb0 + slip), min(1.0, tb1 + 0.4 * hgt)
            if gone and rnd.random() < gone and 0 < r < rows - 1:
                d.polygon(sc([at(s0, t0), at(s1, t0), at(s1, t1 - 0.4 * hgt), at(s0, t1 - 0.4 * hgt)]), fill=B.ramp(SHINGLE, 0.0))
                continue
            pal = NEWER if rnd.random() < newer else SHINGLE
            tone = 0.58 + rnd.uniform(-0.09, 0.08)
            d.polygon(sc([at(s0, t0 + tilt), at(s1, t0 - tilt), at(s1, t1), at(s0, t1)]), fill=B.ramp(pal, tone))
            # The butt's shadow on the course below, and the joint to the next.
            d.line(sc([at(s0, t0 + tilt), at(s1, t0 - tilt)]), fill=B.ramp(SHINGLE, 0.0), width=width(rnd.uniform(0.6, 0.95)))
            d.line(sc([at(s1, t0 - tilt), at(s1, t0 + hgt * rnd.uniform(0.6, 1.0))]), fill=B.ramp(SHINGLE, tone - 0.13), width=width(0.35))
            if rnd.random() < 0.1:       # a split down a shingle
                g = rnd.uniform(s0, s1)
                d.line(sc([at(g, t0 + 0.1 * hgt), at(g, t0 + 0.7 * hgt)]), fill=B.ramp(SHINGLE, tone - 0.2), width=width(0.3))
    for _ in range(moss):
        s_, t = min(0.95, abs(rnd.gauss(0.02, 0.25))), min(0.5, abs(rnd.gauss(0.0, 0.14)))
        for _ in range(6):
            x, y = at(min(0.98, max(0.0, s_ + rnd.gauss(0, 0.02))), max(0.02, t + rnd.gauss(0, 0.04)))
            r = rnd.uniform(0.7, 1.4)
            d.ellipse(((x - r) * P.S, (y - r * 0.6) * P.S, (x + r) * P.S, (y + r * 0.6) * P.S), fill=B.ramp(MOSS, rnd.uniform(0.05, 0.6)))


def rough_line(d, pts, col, w, rnd, n=8, wob=0.35):
    """A line through pts, wavering off true between them."""
    out = []
    for p, q in zip(pts, pts[1:]):
        for k in range(n):
            x, y = lerp(p, q, k / n)
            out.append((x + rnd.uniform(-wob, wob) * (0 < k), y + rnd.uniform(-wob, wob) * (0 < k)))
    out.append(pts[-1])
    d.line(sc(out), fill=col, width=width(w), joint="curve")


def main_roof(d, rnd):
    """The main roof's front slope, its ridge sagging and its eave wavering,
    with the verge and its bargeboards over the gable end."""
    e0, e1 = gp(-OV, -J - OV, E - 1.2), gp(UW + OV, -J - OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 2.6 * math.sin(math.pi * s_) + 0.4 * math.sin(s_ * 19)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.9 * math.sin(s_ * 11 + 0.4) + 0.5 * math.sin(s_ * 29)), ridge(s_), t)

    # The eave's shadow on the plate and the upper wall.
    d.polygon(sc([gp(0, -J, E - 0.2), gp(UW, -J, E - 0.2), gp(UW, -J, E - 4.0), gp(0, -J, E - 3.0)]), fill=B.ramp(DAUB, 0.2))
    slope_shingles(d, at, 15, 30, rnd, gone=0.014, moss=7, newer=0.03)
    rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(OAK, 0.5), 1.3, rnd, 3, 0.15)
    # The verge: bargeboards down both rakes of the gable end, not quite true.
    f = side(UW + OV)
    apex = f(RV, E + PEAK + 2.0)
    # The roof's own edge between the gable wall and the back rake's
    # bargeboard: the back slope's boards seen end-on, so no ground shows
    # through between the wall and the verge.
    g = side(UW)
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), f(VD + OV, E - 1.6), apex]), fill=B.ramp(SHINGLE, 0.22))
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), (g(VD, E - 0.4)[0], g(VD, E - 0.4)[1] + 0.8), (g(RV, E + PEAK)[0], g(RV, E + PEAK)[1] + 0.8)]), fill=B.ramp(SHINGLE, 0.05))
    for end in (f(-J - OV, E - 1.6), f(VD + OV, E - 1.6)):
        rough_line(d, [apex, end], B.ramp(OAK, 0.22), 2.0, rnd)
        rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(OAK, 0.45), 0.5, rnd)
    return at


def cross_roof(d, rnd):
    """The cross gable's two slopes, meeting the main roof in valleys."""
    u0, u1, rise = XG
    m = (u0 + u1) / 2
    v0 = -J - OV
    back = v0 + (RV - v0) * rise / PEAK
    apex_f = gp(m, v0, E + rise + 0.6)
    apex_b = gp(m, back, E + rise)
    for eave, seed in ((gp(u0 - OV, v0, E - 1.2), 1), (gp(u1 + OV, v0, E - 1.2), 2)):
        def at(s_, t, eave=eave):
            return lerp(lerp(eave, apex_f, t), lerp(eave, apex_b, t), s_)
        slope_shingles(d, at, 10, 9, random.Random(rnd.random() + seed), moss=1 if seed == 1 else 0)
    # The cross ridge, and its bargeboards.
    rough_line(d, [apex_f, apex_b], B.ramp(OAK, 0.45), 1.1, rnd, 4, 0.15)
    for end in (gp(u0 - OV, v0, E - 1.6), gp(u1 + OV, v0, E - 1.6)):
        rough_line(d, [apex_f, end], B.ramp(OAK, 0.24), 2.0, rnd)
        rough_line(d, [(apex_f[0], apex_f[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(OAK, 0.5), 0.5, rnd)


def roof_h(v):
    """The main roof's front slope's height over v."""
    return E - 1.2 + (PEAK + 1.2) * (v + J + OV) / (RV + J + OV)


# The flue's centre on the frame, pack px, for the smoke (client).
FLUE = None


def chimney(d, rnd):
    """A big brick stack on the ridge, a little out of plumb: bricks of their
    own lengths, some burnt dark, a few replaced; a cap stepped out unevenly
    round the dark of the flue; soot on its top courses."""
    global FLUE
    u0, u1 = CHIMNEY
    v0, v1 = RV - 5.0, RV + 4.0
    top = E + PEAK + 16.0
    base0 = roof_h(v0) - 1.0
    lean = 0.9      # u the top has drifted over

    def leaned(f):
        return lambda s, h: (f(s, h)[0] + lean * (h - base0) / (top - base0), f(s, h)[1])

    def bricks(f, s0, s1, h0, h1, tone, seed):
        r = random.Random(seed)
        quad(d, f, s0, s1, h0, h1, B.ramp(BRICK, tone - 0.24))
        h, row = h0, 0
        while h < h1:
            bh = r.uniform(0.7, 1.3)
            s = s0 - r.uniform(0, 1.6)
            while s < s1:
                ln = r.uniform(1.1, 3.6)
                a, b = max(s0, s + 0.15), min(s1, s + ln)
                if b > a:
                    soot = max(0.0, (h - (h1 - 8.0)) / 8.0) * 0.32
                    t = tone + r.uniform(-0.16, 0.12) - soot - (0.18 if r.random() < 0.08 else 0.0)
                    d.polygon(sc([f(a, h + 0.15 + r.uniform(0, 0.12)), f(b, h + 0.15 + r.uniform(0, 0.12)), f(b, min(h1, h + bh)), f(a, min(h1, h + bh))]),
                              fill=B.ramp(BRICK, t))
                s += ln + 0.16
            h += bh + 0.16
            row += 1
    bricks(leaned(side(u1)), v0, v1, base0, top, 0.32, 41)
    bricks(leaned(front(v0)), u0, u1, base0, top, 0.66, 42)
    # Two odd stones patched in where bricks fell out.
    f = leaned(front(v0 - 0.2))
    for s, h in ((u0 + 3.5, base0 + 6.0), (u1 - 2.6, base0 + 10.5)):
        blob(d, f, s, h, 1.2, 0.8, B.ramp(STONE, 0.55), rnd, 7)
    # The cap: a course stepped out, one corner lower, then the flue.
    fc = leaned(front(v0 - 0.9))
    d.polygon(sc([fc(u0 - 0.9, top - 2.6), fc(u1 + 0.9, top - 2.2), fc(u1 + 0.9, top - 0.4), fc(u0 - 0.9, top - 0.9)]), fill=B.ramp(BRICK, 0.72))
    fs = leaned(side(u1 + 0.9))
    d.polygon(sc([fs(v0 - 0.9, top - 2.2), fs(v1 + 0.9, top - 2.0), fs(v1 + 0.9, top - 0.2), fs(v0 - 0.9, top - 0.4)]), fill=B.ramp(BRICK, 0.34))
    rim = [gp(u0 - 0.9 + lean, v0 - 0.9, top - 0.9), gp(u1 + 0.9 + lean, v0 - 0.9, top - 0.4), gp(u1 + 0.9 + lean, v1 + 0.9, top - 0.2), gp(u0 - 0.9 + lean, v1 + 0.9, top - 0.7)]
    d.polygon(sc(rim), fill=B.ramp(BRICK, 0.46))
    mid = (sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4)
    d.polygon(sc([lerp(mid, p, 0.6 + 0.06 * k) for k, p in enumerate(rim)]), fill=B.rgb(IRON[0]))
    FLUE = mid
    for _ in range(14):       # soot over the top courses
        s, h = rnd.uniform(u0, u1), top - 2.4 - abs(rnd.gauss(0, 2.0))
        x, y = fc(s, h)
        d.ellipse(((x - 1.0) * P.S, (y - 0.5) * P.S, (x + 1.0) * P.S, (y + 0.6) * P.S), fill=B.ramp(IRON, rnd.uniform(0.2, 0.9)))
    # Flashing where the roof meets it.
    rough_line(d, [gp(u0 - 0.5, v0 - 0.5, base0 + 0.4), gp(u1 + 0.5, v0 - 0.5, base0 + 0.4)], B.ramp(SHINGLE, 0.05), 1.0, rnd)


def sign(d, sd, rnd):
    """The tavern's sign: a post in the square off the house's near corner,
    its arm reaching back toward the door, the board hung from it on two rings and
    turned to face the square. Red ochre with a cream tankard filling it,
    outlined dark so it reads from across the square; the paint flaked at one
    corner, clear of the tankard."""
    x0, y0 = gp(*SIGN_POST)
    sd.ellipse(((x0 - 1.5) * P.S, (y0 - 0.8) * P.S, (x0 + 4.0) * P.S, (y0 + 1.6) * P.S), fill=200)
    top = y0 - 52.0
    # The post, hewn, leaning a hair; the arm out to the left with a brace.
    d.polygon(sc([(x0 - 1.4, y0), (x0 + 1.3, y0), (x0 + 1.1, top), (x0 - 1.0, top)]), fill=B.ramp(OAK, 0.4))
    d.polygon(sc([(x0 - 1.4, y0), (x0 - 0.5, y0), (x0 - 0.3, top), (x0 - 1.0, top)]), fill=B.ramp(OAK, 0.6))
    d.polygon(sc([(x0 - 1.4, y0), (x0 + 1.3, y0), (x0 + 1.3, y0 - 3.0), (x0 - 1.4, y0 - 2.4)]), fill=B.ramp(OAK, 0.18))
    ax0, ax1, ay = x0 + 1.0, x0 - 25.0, top + 2.0
    d.polygon(sc([(ax0, ay - 1.2), (ax1, ay - 0.6), (ax1, ay + 0.9), (ax0, ay + 1.0)]), fill=B.ramp(OAK, 0.36))
    d.line(sc([(ax1, ay - 0.6), (ax0, ay - 1.2)]), fill=B.ramp(OAK, 0.6), width=width(0.45))
    d.line(sc([(x0 - 0.6, ay + 9.0), (x0 - 7.0, ay + 1.0)]), fill=B.ramp(OAK, 0.3), width=width(1.3))
    # The board under the arm on two iron rings.
    bx0, bx1 = ax1 + 1.0, ax1 + 22.0
    by0, by1 = ay + 3.4, ay + 20.5
    for x in (bx0 + 2.2, bx1 - 2.2):
        d.line(sc([(x, ay + 0.9), (x, by0 + 0.4)]), fill=B.ramp(IRON, 0.4), width=width(0.5))
    d.polygon(sc([(bx0, by0 + 0.2), (bx1, by0), (bx1 + 0.2, by1), (bx0 - 0.1, by1 + 0.3)]), fill=B.ramp(OAK, 0.2))
    ix0, ix1, iy0, iy1 = bx0 + 1.1, bx1 - 1.0, by0 + 1.0, by1 - 1.0
    d.polygon(sc([(ix0, iy0 + 0.2), (ix1, iy0), (ix1, iy1), (ix0, iy1 + 0.2)]), fill=B.ramp(SIGN, 0.62))
    # The tankard: a big, plain silhouette, dark-edged.
    cx = (ix0 + ix1) / 2 - 2.0
    t0, t1 = iy0 + 4.0, iy1 - 1.6        # the body's top and foot
    hw = 4.4
    d.polygon(sc([(cx - hw - 0.6, t0 - 0.6), (cx + hw + 0.6, t0 - 0.6), (cx + hw + 0.9, t1 + 0.6), (cx - hw - 0.9, t1 + 0.6)]), fill=B.ramp(OAK, 0.0))
    d.arc(((cx + hw - 1.2) * P.S, (t0 + 0.6) * P.S, (cx + hw + 5.4) * P.S, (t1 - 1.4) * P.S), 270, 90, fill=B.ramp(OAK, 0.0), width=width(3.0))
    d.arc(((cx + hw - 0.6) * P.S, (t0 + 1.2) * P.S, (cx + hw + 4.6) * P.S, (t1 - 2.0) * P.S), 270, 90, fill=B.ramp(CREAM, 0.7), width=width(1.5))
    d.polygon(sc([(cx - hw, t0), (cx + hw, t0), (cx + hw + 0.3, t1), (cx - hw - 0.3, t1)]), fill=B.ramp(CREAM, 0.72))
    d.polygon(sc([(cx - hw, t0), (cx - hw + 1.4, t0), (cx - hw + 1.3, t1), (cx - hw - 0.3, t1)]), fill=B.ramp(CREAM, 0.98))
    for h in (t0 + 1.6, t1 - 1.4):
        d.line(sc([(cx - hw - 0.1, h), (cx + hw + 0.2, h)]), fill=B.ramp(OAK, 0.15), width=width(0.6))
    # Foam over the lip, spilling down one side.
    FOAM = ((-3.2, -0.6, 1.9), (-0.6, -1.6, 2.3), (2.4, -0.8, 1.9), (4.3, 0.5, 1.1))
    for dx, dy, r in FOAM:
        d.ellipse(((cx + dx - r - 0.4) * P.S, (t0 + dy - r * 0.85 - 0.4) * P.S, (cx + dx + r + 0.4) * P.S, (t0 + dy + r * 0.85 + 0.4) * P.S), fill=B.ramp(OAK, 0.0))
    for dx, dy, r in FOAM:
        d.ellipse(((cx + dx - r) * P.S, (t0 + dy - r * 0.85) * P.S, (cx + dx + r) * P.S, (t0 + dy + r * 0.85) * P.S), fill=B.ramp(CREAM, 1.0))
    # Worn: the paint flaked off the lower right corner, clear of the tankard.
    d.polygon(sc([(ix1 - 2.8, iy1), (ix1, iy1 - 0.1), (ix1, iy1 - 2.2), (ix1 - 1.2, iy1 - 1.4)]), fill=B.ramp(OAK, 0.42))


def lantern(d, lit=False):
    """An iron lantern on a hook by the door; lit, its horn panes glow. The pool
    of light round it is the lit state's own light in the game, not paint."""
    f = front(-1.8)
    s, h = DOOR[0] - 3.4, DOOR[2] + 3.0
    d.line(sc([gp(s, 0, h + 3.0), f(s, h + 3.0), f(s, h + 1.4)]), fill=B.ramp(IRON, 0.3), width=width(0.5))
    x, y = f(s, h)
    d.polygon(sc([(x - 1.4, y - 1.2), (x + 1.4, y - 1.2), (x + 0.4, y - 2.2), (x - 0.4, y - 2.2)]), fill=B.ramp(IRON, 0.3))
    d.rectangle(((x - 1.3) * P.S, (y - 1.2) * P.S, (x + 1.3) * P.S, (y + 2.6) * P.S), fill=B.ramp(IRON, 0.15))
    d.rectangle(((x - 0.8) * P.S, (y - 0.7) * P.S, (x + 0.8) * P.S, (y + 2.1) * P.S), fill=B.ramp(LIT, 0.95) if lit else B.ramp(CREAM, 0.25))
    d.rectangle(((x - 1.3) * P.S, (y + 2.6) * P.S, (x + 1.3) * P.S, (y + 3.2) * P.S), fill=B.ramp(IRON, 0.3))


def belongings(d, sd, rnd):
    """A bench along the front for drinkers in fine weather, a rain barrel at
    the near corner, a broom by the door."""
    a, b = 35.5, 49.5
    for s in (a + 1.2, (a + b) / 2 + 0.6, b - 1.2):
        quad(d, front(-4.6), s - 0.5, s + 0.5, 0, 5.6, B.ramp(OAK, 0.3))
    sd.polygon(sc([gp(a, -5.4), gp(b, -5.4), gp(b + 2.0, -1.0), gp(a + 2.0, -1.0)]), fill=200)
    top = [gp(a, -6.2, 6.0), gp(b, -6.2, 5.6), gp(b, -3.2, 5.6), gp(a, -3.2, 6.0)]
    d.polygon(sc([top[0], top[1], (top[1][0], top[1][1] + 1.2), (top[0][0], top[0][1] + 1.2)]), fill=B.ramp(OAK, 0.4))
    d.polygon(sc(top), fill=B.ramp(OAK, 0.6))
    d.line(sc([top[0], top[1]]), fill=B.ramp(OAK, 0.8), width=width(0.4))
    # The rain barrel, under the eave at the near corner of the gable end.
    x, y = gp(UW + 4.6, 5.0)
    sd.ellipse(((x - 2) * P.S, (y - 1.5) * P.S, (x + 8) * P.S, (y + 2.5) * P.S), fill=255)
    w, h = 3.4, 8.6
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x + w) * P.S, y * P.S), fill=B.ramp(BARREL, 0.45))
    d.rectangle(((x - w) * P.S, (y - h) * P.S, (x - w + 1.3) * P.S, y * P.S), fill=B.ramp(BARREL, 0.75))
    d.rectangle(((x + w - 1.1) * P.S, (y - h) * P.S, (x + w) * P.S, y * P.S), fill=B.ramp(BARREL, 0.2))
    for hh in (1.6, h - 1.8):
        d.rectangle(((x - w) * P.S, (y - hh - 0.5) * P.S, (x + w) * P.S, (y - hh + 0.4) * P.S), fill=B.ramp(IRON, 0.35))
    d.ellipse(((x - w) * P.S, (y - h - 1.2) * P.S, (x + w) * P.S, (y - h + 1.2) * P.S), fill=B.ramp(BARREL, 0.3))
    d.ellipse(((x - w + 0.8) * P.S, (y - h - 0.6) * P.S, (x + w - 0.8) * P.S, (y - h + 0.8) * P.S), fill=B.ramp(GLASS, 0.3))
    # The broom, leant by the door.
    b0, b1 = gp(DOOR[1] + 3.2, -1.0), gp(DOOR[1] + 2.2, -0.2, 24.0)
    d.line(sc([b0, b1]), fill=B.ramp(OAK, 0.6), width=width(0.6))
    d.polygon(sc([(b0[0] - 1.6, b0[1]), (b0[0] + 1.4, b0[1]), (b0[0] + 0.7, b0[1] - 4.6), (b0[0] - 0.5, b0[1] - 4.6)]), fill=B.ramp(CREAM, 0.35))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1224


def paint_house(lit=False, angle=0):
    lay, d, shade, sd = canvas()
    shadow(sd)
    gable_end(d, random.Random(SEED + 1), lit)
    front_lower(d, random.Random(SEED + 2), lit, angle)
    belongings(d, sd, random.Random(SEED + 3))
    front_upper(d, random.Random(SEED + 4), lit)
    main_roof(d, random.Random(SEED + 6))
    cross_gable(d, random.Random(SEED + 5), lit)
    cross_roof(d, random.Random(SEED + 7))
    chimney(d, random.Random(SEED + 8))
    lantern(d, lit)
    sign(d, sd, random.Random(SEED + 9))
    return lay, shade


def finish(lay, shade):
    """plants.shrink, then the cast shadow with a dithered outer edge: a frame
    pixel the art does not cover takes B.SHADOW where the shadow is strong, and
    every other one (a checker) where it is only partly in it."""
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
    """The day frame with what the lit paint changes laid over it (the glass,
    the lantern and the warm edges they throw), so nothing else changes
    between the two."""
    day = paint_day(angle)
    lit_lay, _ = paint_house(lit=True, angle=angle)
    dark_lay, _ = paint_house(angle=angle)
    lp, dp = lit_lay.load(), dark_lay.load()
    mask = Image.new("L", lit_lay.size, 0)
    mp = mask.load()
    for y in range(lit_lay.height):
        for x in range(lit_lay.width):
            if lp[x, y] != dp[x, y]:
                mp[x, y] = 255
    over = lit_lay.copy()
    over.putalpha(mask)
    out = day.copy()
    out.alpha_composite(snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")
# The catalog's anchor, frame px: the middle of the house's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1224).
ANCHOR_PX = (182, 310)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1224-tavern-building_up.sql")


def build_sheet():
    frames = [paint_day(), paint_lit()]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


# The door standing open (LLM-1225): degrees in each step of its swing, inward
# on its west hinges. The client (building_doors.gd) draws the step over the
# Tavern's picture while someone comes or goes.
# Late steps: the leaf fills the doorway until it is nearly square to the
# wall, so the steps are wide ones, each narrower than the last.
DOOR_ANGLES = (70, 100, 122)
DOOR_ART = os.path.join(B.ROOT, "client", "scripts", "building_doors.gd")


def door_box():
    """The part of a frame the open door changes, frame px (density 2): the
    doorway and a pixel round it."""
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
    client's TAVERN_DOOR_AT and TAVERN_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def flue_offset():
    """The flue's centre from the anchor, world px: client/scripts/
    chimney_smoke.gd's TAVERN_FLUE."""
    if FLUE is None:
        paint_day()
    return (round(FLUE[0] * DENSITY - ANCHOR_PX[0]), round(FLUE[1] * DENSITY - ANCHOR_PX[1]))


def check(out_dir):
    """The sheet is exactly what this script paints now, two frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the migration points the states at the frames and
    the asset at the anchor."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, "tavern.png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("tavern: the saved sheet differs from a fresh paint (rerun tavern.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("tavern: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("tavern %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("tavern: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    # LLM-1224 wrote the sheet's old place under trees/; LLM-1257 moves it to structures/.
    text = open(MIGRATION, encoding="utf-8").read()
    for i, name in enumerate(FRAMES):
        row = "(tavern_art, '%s', 'res://assets/trees/tavern.png', %d, 0, %d, %d, 1, 0)" % (name, i * fw, fw, fh)
        if row not in text:
            print("migration: no state row %s" % row)
            ok = False
    anchor = "(%d.0 / %d.0)::double precision, (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], fw, ANCHOR_PX[1], fh)
    if text.count(anchor) != 2:
        print("migration: the anchor is not %s in both the insert and the check" % anchor)
        ok = False
    # The door: its sheet is a fresh paint; an open door changes nothing
    # outside its box; the client draws the box where it is.
    frames = door_frames()
    door_sheet = Image.open(os.path.join(out_dir, "tavern-door.png")).convert("RGBA")
    fresh = build_door_sheet(frames)
    if door_sheet.size != fresh.size or door_sheet.tobytes() != fresh.tobytes():
        print("tavern-door: the saved sheet differs from a fresh paint (rerun tavern.py)")
        ok = False
    box = door_box()
    for look, (shut, steps) in zip(FRAMES, frames):
        base = shut.copy()
        base.paste((0, 0, 0, 0), box)
        for angle, (full, _cut) in zip(DOOR_ANGLES, steps):
            other = full.copy()
            other.paste((0, 0, 0, 0), box)
            if other.tobytes() != base.tobytes():
                print("tavern-door %s %d: the open door changes the frame outside its box" % (look, angle))
                ok = False
            if full.crop(box).tobytes() == shut.crop(box).tobytes():
                print("tavern-door %s %d: the door does not open" % (look, angle))
                ok = False
    (ax, ay), (bw, bh) = door_at()
    client = open(DOOR_ART, encoding="utf-8").read()
    for const in ("TAVERN_DOOR_AT := Vector2(%d, %d)" % (ax, ay), "TAVERN_DOOR_FRAME := Vector2(%d, %d)" % (bw, bh),
                  "TAVERN_DOOR_STEPS := %d" % len(DOOR_ANGLES)):
        if const not in client:
            print("building_doors.gd: no %s" % const)
            ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Tavern.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_sheet().save(os.path.join(args.out, "tavern.png"))
    build_door_sheet().save(os.path.join(args.out, "tavern-door.png"))
    at, size = door_at()
    print("painted tavern; the flue is", flue_offset(), "world px from the anchor; the door box is at", at, "size", size)


if __name__ == "__main__":
    main()
