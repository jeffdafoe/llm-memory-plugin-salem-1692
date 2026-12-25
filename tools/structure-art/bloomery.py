"""Paints salem's Bloomery, the ironmaster's furnace shed by the bog
(LLM-1261). Every pixel is drawn here, no pack art.

    python tools/structure-art/bloomery.py
    python tools/structure-art/bloomery.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/bloomery.py --check     # a fresh paint, margins, the anchor, the catalog manifest

Writes client/assets/structures/bloomery.png: two frames (FW x FH pack px
drawn at density 2, shown at render_scale 1), the day look and the lit look
(the fire bright inside the furnace's arch, a little of its light on the
floor before it and on the nearest posts, a glow and sparks over the
stack), and bloomery.json beside this script, the catalog manifest: what
the art dictates for its rows in migration LLM-1261-bloomery-art. --check
holds the sheet and the manifest to a fresh paint; the engine's
integration test holds the migrated rows to the manifest.

It also writes the Bloomery Woodpile (LLM-1383): the shed's split firewood,
painted alone in the shed's own frame, so it keeps the shed's angle and
colours, then cut out to client/assets/trees/bloomery_woodpile.png, three
frames (full, low, empty: it shows what the ironmaster has, LLM-1529), with bloomery_woodpile.json beside this script (migration
LLM-1383-bloomery-woodpile). The pile is its own object, set a
little west of the shed, so it is no longer painted into the shed.

A country bloomery of the 1690s, the kind a Saugus-trained hand would build
by a bog: a squat furnace of fieldstone laid in clay, wider at the foot, its
arched mouth to the front, and a short stack carried up from it through the
roof. Over it an open-sided shed: oak posts on the ground, a plate and a tie
beam, a steep roof of cedar shingles; a plank wall only on the back, against
the weather off the water. A leather bellows lies beside
the furnace on its trestle, its nozzle in the furnace's side and a rocking
beam over it to work it. In the yard the trade shows: a heap of rust-red bog
ore by the mouth, a stump with an anvil on it to beat the bloom, a few
finished bars by it, and the dark slag heap dumped beyond the east side.

Seen corner-on like every building: the front faces down and left, in the
light; the east end faces down and right, in shade. It is turned a few
degrees clockwise from the common angle (TURN), so more of the east end
shows. The generic pieces (shingles, rough lines, the shrink) are
the Inn's (inn.py), the weathered boards the Workshop's (workshop.py); the
painting kit lives in tools/landscape-art. stones() is the fieldstone the
ironmaster's cottage shares (ironmaster_cottage.py).
"""

import argparse
import json
import math
import os
import random
import sys

from PIL import Image, ImageChops, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P      # noqa: E402
import fences as F      # noqa: E402
import inn as I         # noqa: E402  (the Inn's generic pieces: they take a face, not the Inn's plan)
import workshop as Wk   # noqa: E402  (the Workshop's weathered boards)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
NAME = "bloomery"
DENSITY = 2
FW, FH = 104, 98

# The shed on the ground (pack px): near corner N and the Inn's two directions.
N = (61.5, 88.5)
# The village's corner-on view gives every building the same two ground
# directions, A = (-1, -0.30) along the front and BV = (0.60, -0.50) back
# along the gable end: one ground basis, foreshortened by half going away.
# TURN rotates that basis about the vertical, degrees, counterclockwise seen
# from above positive (the front faces the viewer more, the end wall shows
# less). The Bloomery is turned a little clockwise, so it does not sit on
# the same angle as the Inn, the Workshop and the Tavern (Jeff, 2026-12-06).
TURN = -9.0
_L = math.hypot(1.0, 0.30 / 0.50)
_BASE = math.atan2(-0.30 / 0.50, -1.0)
_ANG = _BASE - math.radians(TURN)
A = (_L * math.cos(_ANG), 0.5 * _L * math.sin(_ANG))
BV = (-_L * math.sin(_ANG), 0.5 * _L * math.cos(_ANG))
UW, VD = 50.0, 32.0         # the open front and the open east end
E = 36.0                    # the eaves: high enough to show the furnace under them
RV = VD / 2                 # the ridge over the middle
PEAK = 15.0                 # the ridge over the eaves
OV = 2.5                    # eave and verge overhang

# The furnace: its foot (u, u, v, v), its height, how much it narrows by the
# top, and the stack over it (u, u, v, v) to its top.
FURNACE = (9.0, 28.0, 5.0, 23.0)
FURNACE_H = 29.0
TAPER = 0.26
STACK = (15.6, 21.4, 12.6, 18.4)
STACK_TOP = E + PEAK + 9.0
MOUTH = (15.0, 22.0, 10.5)           # u, u, its crown: an arch at the foot of the front
BACK_WALL = 31.0                     # the back wall runs from the west corner to here


def gp(u, v, h=0.0):
    """Ground point at u along the front from the LEFT corner (0) to the near
    one (UW), v along the east end from the front (0) back (VD), lifted h."""
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


sc, lerp, width, quad, board, blob = I.sc, I.lerp, I.width, I.quad, I.board, I.blob


# ---------------------------------------------------------------- colours

FIELD = ["201d1a", "302c27", "433e36", "575146", "6c6556", "837a68"]        # fieldstone
CLAY = ["262320", "322e29", "3e3933"]                                       # its clay pointing
SOOT = ["0e0d0c", "1a1816", "2a2724", "3c3833"]                             # soot and charcoal dust
ORE = ["2e140a", "4a200e", "6a3014", "8a421c", "a85a26", "c27838"]           # bog ore: rust, red-brown to ochre
SLAG = ["121014", "1e1a22", "2c2632", "3e3646", "54495c", "6e6078"]           # slag: near-black glass, a violet cast
LEATHER = ["1e120a", "301c10", "462a18", "5e3c24", "765030"]
EARTH = ["241e18", "2c261e", "3c342a", "4e4436", "625644"]                  # trodden ground under the roof
PALETTE = I.PALETTE + Wk.PLANK + FIELD + CLAY + SOOT + ORE + SLAG + LEATHER + EARTH
LIT_PALETTE = I.LIT + I.WARM + PALETTE


# ---------------------------------------------------------------- pieces

def stones(d, f, s0, s1, h0, h1, tone, rnd, soot_from=None, pal=None, size=1.0, spread=1.0):
    """Fieldstone laid up in clay: few, large, rough stones, each its own
    shape and size, laid in broken rows with their seams wandering, the clay
    between them kept dark and close to the stone; a lit edge on each; soot
    on the stones above soot_from. size scales the stones, spread how far
    their shades stray from tone."""
    pal = pal or FIELD
    quad(d, f, s0, s1, h0, h1, B.ramp(CLAY, tone - 0.15))
    h = h0
    row = 0
    while h < h1 - 0.4:
        ch = rnd.uniform(2.2, 3.6) * size
        s = s0 - rnd.uniform(0.4, 2.4) * (row % 2 + 0.4) * size
        while s < s1:
            w = rnd.uniform(2.6, 5.2) * size
            a, b = max(s0, s + rnd.uniform(0.15, 0.3)), min(s1, s + w - rnd.uniform(0.1, 0.25))
            lo = h + rnd.uniform(-0.5, 0.3)
            top = min(h1, lo + ch * rnd.uniform(0.8, 1.15))
            if b - a > 0.6 and top - max(h0, lo) > 0.6:
                lo = max(h0, lo)
                soot = 0.0 if soot_from is None else max(0.0, (lo - soot_from) / 6.0) * 0.32
                t = tone + rnd.uniform(-0.18, 0.14) * spread - soot
                # A rough outline: corners knocked off, the faces bulging.
                pts = []
                for k in range(8):
                    ang = math.pi * 2 * k / 8 + rnd.uniform(-0.25, 0.25)
                    cs, chh = (a + b) / 2, (lo + top) / 2
                    rs, rh = (b - a) / 2, (top - lo) / 2
                    r = rnd.uniform(0.82, 1.0)
                    x_ = cs + rs * r * max(-1.0, min(1.0, 1.25 * math.cos(ang)))
                    y_ = chh + rh * r * max(-1.0, min(1.0, 1.25 * math.sin(ang)))
                    pts.append(f(max(s0, min(s1, x_)), max(h0, min(h1, y_))))
                d.polygon(sc(pts), fill=B.ramp(pal, t))
                d.line(sc([pts[1], pts[2], pts[3]]), fill=B.ramp(pal, t + 0.18), width=width(0.35))
            s += w
        h += ch
        row += 1


def lumps(d, at, n, size, pal, rnd, tone=(0.25, 0.85), glints=None):
    """A heap of rough lumps: n of them, each placed by at(k) -> (x, y, lift)
    on the frame, size their span in pack px, each a little many-sided
    stone of its own tone with a lit top edge and a dark foot. glints: a
    ramp for a few bright points (slag's glassy faces)."""
    for k in range(n):
        x, y, lift = at(k)
        r = size * rnd.uniform(0.6, 1.15)
        t = rnd.uniform(*tone) + 0.25 * lift
        pts = []
        sides = rnd.randint(5, 7)
        for j in range(sides):
            a = 2 * math.pi * j / sides + rnd.uniform(-0.3, 0.3)
            m = rnd.uniform(0.7, 1.05)
            pts.append((x + r * m * math.cos(a), y + r * 0.72 * m * math.sin(a)))
        d.polygon(sc(pts), fill=B.ramp(pal, t))
        top = sorted(pts, key=lambda p: p[1])[:3]
        top.sort()
        d.line(sc(top), fill=B.ramp(pal, t + 0.22), width=width(0.35))
        if glints and rnd.random() < 0.3:
            gx, gy = x + rnd.uniform(-r * 0.4, r * 0.3), y - r * 0.3
            d.ellipse(((gx - 0.3) * P.S, (gy - 0.25) * P.S, (gx + 0.3) * P.S, (gy + 0.25) * P.S), fill=B.ramp(glints, rnd.uniform(0.7, 1.0)))


def heap(cx, cy, rx, ry, hgt, n, rnd):
    """n places for lumps on a mound centred (cx, cy) on the frame, rx by ry
    across its foot and hgt high: from the far foot forward and up, so the
    near and the top lumps are painted last. Returns at(k) for lumps()."""
    spots = []
    for _ in range(n):
        a, r = rnd.uniform(0, 2 * math.pi), math.sqrt(rnd.random())
        dx, dy = r * math.cos(a), r * math.sin(a)
        lift = (1 - r * r) ** 0.8
        spots.append((cx + dx * rx, cy + dy * ry - hgt * lift, lift, dy))
    spots.sort(key=lambda s: (s[1] + s[2] * hgt * 0.5))
    return lambda k: spots[k % len(spots)][:3]


# ---------------------------------------------------------------- the shed

LIGHT, SHADE = 0.7, 0.36
DARK = 0.16                  # under the roof


def shadow(sd):
    """The roof's shadow down and right off the open east end."""
    a, b = gp(UW + OV, -OV), gp(UW + OV, VD + OV)
    for grow, v in ((1.0, 110), (0.72, 170), (0.45, 255)):
        sd.polygon(sc([gp(UW - 4, -1), a, (a[0] + 10 * grow, a[1] + 4 * grow), (b[0] + 10 * grow, b[1] + 2 * grow), b, gp(UW - 4, VD)]), fill=v)


def floor(d, rnd, lit=False):
    """The shed's floor: earth trodden hard and dark under the roof, black with
    charcoal dust round the furnace, a few lumps of ore dropped on it. Lit,
    the fire's light lies on it before the mouth."""
    d.polygon(sc([gp(-0.4, 0), gp(UW + 0.4, 0), gp(UW + 0.4, VD), gp(-0.4, VD)]), fill=B.ramp(EARTH, 0.5))
    for _ in range(30):
        u, v = rnd.uniform(4, 36), rnd.uniform(1, VD - 2)
        x, y = gp(u, v)
        r = rnd.uniform(0.8, 2.4)
        d.ellipse(((x - r) * P.S, (y - r * 0.45) * P.S, (x + r) * P.S, (y + r * 0.45) * P.S), fill=B.ramp(SOOT, rnd.uniform(0.2, 0.9)))
    for _ in range(7):
        x, y = gp(rnd.uniform(5, 16), rnd.uniform(1, 7))
        d.ellipse(((x - 0.5) * P.S, (y - 0.35) * P.S, (x + 0.5) * P.S, (y + 0.35) * P.S), fill=B.ramp(ORE, rnd.uniform(0.3, 0.7)))
    if lit:
        m = (MOUTH[0] + MOUTH[1]) / 2
        for k, t in ((1.0, 0.22), (0.6, 0.38), (0.3, 0.55)):
            pts = [gp(m + 5.0 * k * math.cos(a), FURNACE[2] - 4.5 * k * abs(math.sin(a)) * 1.0, 0.05) for a in
                   [math.pi * j / 12 for j in range(13)]]
            d.polygon(sc(pts), fill=B.ramp(I.LIT, t))


def walls(d, rnd):
    """The one wall the shed has: boards on the back behind the furnace,
    against the weather off the water, seen from inside in the roof's shadow;
    the back posts. Behind the bellows the shed stands open."""
    back = front(VD)
    Wk.boards(d, back, 0, BACK_WALL, 0.0, E, DARK + 0.06, random.Random(rnd.random()),
              [back(0, 0), back(BACK_WALL, 0), back(BACK_WALL, E), back(0, E)], newer=0.0)
    for u in (0.7, BACK_WALL, UW - 0.7):
        board(d, front(VD - 0.8), (u, 0.0), (u, E - 0.6), 1.5, DARK + 0.1, rnd, pal=I.OAK)


def furnace_maps():
    """The furnace's two seen faces, each narrowing toward the top: the front
    (s along u) and the east side (s along v)."""
    u0, u1, v0, v1 = FURNACE
    cu, cv = (u0 + u1) / 2, (v0 + v1) / 2

    def k(h):
        return TAPER * max(0.0, min(1.0, h / FURNACE_H))

    def fr(s, h):
        return gp(cu + (s - cu) * (1 - k(h)), cv + (v0 - cv) * (1 - k(h)), h)

    def ea(s, h):
        return gp(cu + (u1 - cu) * (1 - k(h)), cv + (s - cv) * (1 - k(h)), h)
    return fr, ea


def furnace(d, rnd, lit=False):
    """The furnace: fieldstone laid in clay, broad at the foot and drawn in
    toward the top, soot climbing its face from the mouth; a heavy lintel
    stone over the arched mouth, the clay round it burnt red, a dark sooted
    rim round the arch; the fire in it. By day the fire is banked to a bed
    of dull red coals; lit, it blazes, kept inside the arch."""
    u0, u1, v0, v1 = FURNACE
    fr, ea = furnace_maps()
    stones(d, ea, v0, v1, 0, FURNACE_H, SHADE - 0.02, random.Random(rnd.random()), soot_from=FURNACE_H - 5)
    stones(d, fr, u0, u1, 0, FURNACE_H, LIGHT - 0.1, random.Random(rnd.random()), soot_from=FURNACE_H - 5)
    # The corner between the faces, a little lit.
    d.line(sc([fr(u1, 0.2), fr(u1, FURNACE_H)]), fill=B.ramp(FIELD, 0.5), width=width(0.4))
    m0, m1, crown = MOUTH
    m = (m0 + m1) / 2
    # Soot up the face over the mouth.
    for _ in range(10):
        blob(d, fr, m + rnd.gauss(0, 1.4), crown + 1.5 + abs(rnd.gauss(0, 3.0)), rnd.uniform(0.8, 1.6), rnd.uniform(0.6, 1.2),
             B.ramp(SOOT, rnd.uniform(0.3, 0.9)), rnd, 6)
    # The clay round the mouth, burnt red-brown.
    arch = [fr(m0 - 1.3, 0)] + [fr(m + (m1 - m0 + 2.6) / 2 * math.cos(math.pi * j / 10), crown - 1.6 + 2.9 * math.sin(math.pi * j / 10)) for j in range(10, -1, -1)] + [fr(m1 + 1.3, 0)]
    d.polygon(sc(arch), fill=B.ramp(ORE, 0.25))
    # The mouth: a dark rim of sooted stone round it, and the opening inside
    # the rim, so the arch reads whether the fire is low or blazing.
    def arch_pts(inset, top_drop):
        w = (m1 - m0) / 2 - inset
        return ([fr(m0 + inset, 0.2)] + [fr(m + w * math.cos(math.pi * j / 12), crown - 1.8 - top_drop + 1.8 * math.sin(math.pi * j / 12))
                                          for j in range(12, -1, -1)] + [fr(m1 - inset, 0.2)])
    d.polygon(sc(arch_pts(-0.5, -0.5)), fill=B.rgb(SOOT[0]))
    hole = arch_pts(0.5, 0.5)
    if lit:
        # The fire kept inside the arch: hottest low, over the coals.
        d.polygon(sc(hole), fill=B.ramp(I.LIT, 0.36))
        d.polygon(sc(arch_pts(1.1, 1.4)), fill=B.ramp(I.LIT, 0.58))
        fire = [fr(m0 + 1.4, 0.3)] + [fr(m + (m1 - m0 - 2.8) / 2 * math.cos(math.pi * j / 8), crown * 0.42 + 1.2 * math.sin(math.pi * j / 8)) for j in range(8, -1, -1)] + [fr(m1 - 1.4, 0.3)]
        d.polygon(sc(fire), fill=B.ramp(I.LIT, 0.82))
        quad(d, fr, m0 + 1.2, m1 - 1.2, 0.3, 1.3, B.ramp(I.LIT, 0.97))
        # The underside of the lintel and the jambs' inner edges warmed.
        d.line(sc([fr(m0 - 0.3, 0.6), fr(m0 - 0.3, crown * 0.6)]), fill=B.ramp(I.WARM, 0.3), width=width(0.35))
        d.line(sc([fr(m1 + 0.3, 0.6), fr(m1 + 0.3, crown * 0.6)]), fill=B.ramp(I.WARM, 0.3), width=width(0.35))
    else:
        # Banked by day, never let out: dark in the throat, a bed of dull red
        # coals across the floor of the mouth, a red glow over them.
        d.polygon(sc(hole), fill=B.ramp(SOOT, 0.1))
        glow = [fr(m0 + 0.9, 0.3)] + [fr(m + (m1 - m0 - 1.8) / 2 * math.cos(math.pi * j / 8), crown * 0.58 + 1.0 * math.sin(math.pi * j / 8)) for j in range(8, -1, -1)] + [fr(m1 - 0.9, 0.3)]
        d.polygon(sc(glow), fill=B.ramp(ORE, 0.8))
        quad(d, fr, m0 + 1.0, m1 - 1.0, 0.3, 2.4, B.ramp(I.LIT, 0.4))
        for k in range(5):
            x, y = fr(m0 + 1.6 + k * (m1 - m0 - 3.2) / 4, 1.2 + 0.5 * (k % 2))
            d.ellipse(((x - 0.55) * P.S, (y - 0.45) * P.S, (x + 0.55) * P.S, (y + 0.45) * P.S), fill=B.ramp(I.LIT, 0.74))
    # The lintel: one long stone over the arch.
    quad(d, fr, m0 - 2.0, m1 + 2.0, crown + 1.4, crown + 3.0, B.ramp(FIELD, 0.52))
    d.line(sc([fr(m0 - 2.0, crown + 3.0), fr(m1 + 2.0, crown + 3.0)]), fill=B.ramp(FIELD, 0.78), width=width(0.4))
    d.line(sc([fr(m0 - 2.0, crown + 1.4), fr(m1 + 2.0, crown + 1.4)]), fill=B.ramp(SOOT, 0.2), width=width(0.4))
    # The tuyere's hole in the east side, where the bellows blows in.
    x, y = ea(v0 + (v1 - v0) * 0.45, 5.0)
    d.ellipse(((x - 0.7) * P.S, (y - 0.6) * P.S, (x + 0.7) * P.S, (y + 0.6) * P.S), fill=B.ramp(I.LIT, 0.55) if lit else B.ramp(SOOT, 0.1))


def bellows(d, rnd):
    """The great bellows on its trestle east of the furnace, seen side-on: two
    boards hinged at the nozzle end, the leather between them pleated, the
    iron nozzle into the furnace's side; a rocking beam on a post over it, a
    rope down to the top board and a stone hung on the far end to lift it."""
    vb = (FURNACE[2] + FURNACE[3]) / 2 - 0.5
    f = front(vb)
    nose, neck, tail = FURNACE[1] - 0.6, FURNACE[1] + 3.0, FURNACE[1] + 15.0
    # The trestle: two legs and a rail.
    for u in (neck + 1.0, tail - 1.4):
        board(d, f, (u, 0.0), (u + 0.2, 3.4), 0.9, 0.24, rnd, pal=I.OAK)
    quad(d, f, neck, tail, 2.8, 3.6, B.ramp(I.OAK, 0.3))
    # The leather, pleated, between the boards.
    lo = lambda u: 3.6 + 0.12 * (u - neck)             # noqa: E731
    hi = lambda u: 5.6 + 0.55 * (u - neck)             # noqa: E731
    d.polygon(sc([f(neck, lo(neck)), f(tail, lo(tail)), f(tail, hi(tail)), f(neck, hi(neck))]), fill=B.ramp(LEATHER, 0.45))
    for k in range(1, 6):
        u = neck + (tail - neck) * k / 6
        d.line(sc([f(u - 0.3, lo(u) + 0.3), f(u + 0.2, (lo(u) + hi(u)) / 2), f(u - 0.3, hi(u) - 0.3)]), fill=B.ramp(LEATHER, 0.1), width=width(0.4))
        d.line(sc([f(u + 0.4, lo(u) + 0.4), f(u + 0.8, (lo(u) + hi(u)) / 2)]), fill=B.ramp(LEATHER, 0.75), width=width(0.3))
    # The boards: the bottom one along the rail, the top one tipped up.
    board(d, f, (neck - 0.6, lo(neck) - 0.3), (tail + 0.4, lo(tail) - 0.3), 0.8, 0.5, rnd, pal=I.WOOD, vertical=False)
    board(d, f, (neck - 0.6, hi(neck) + 0.3), (tail + 0.4, hi(tail) + 0.3), 0.9, 0.62, rnd, pal=I.WOOD, vertical=False)
    # The nozzle block and the iron pipe into the furnace.
    quad(d, f, neck - 1.6, neck + 0.2, 3.6, 5.8, B.ramp(I.OAK, 0.4))
    d.line(sc([f(neck - 1.6, 4.8), f(nose, 5.0)]), fill=B.ramp(I.IRON, 0.35), width=width(0.9))
    # The rocking beam: a post beyond the tail, the beam across its top, a
    # rope down to the top board, a stone hung from the far end.
    pu, ph = tail + 2.6, 19.0
    board(d, f, (pu, 0.0), (pu + 0.1, ph), 1.2, 0.3, rnd, pal=I.OAK)
    b0, b1 = (neck + 3.0, ph - 2.6), (pu + 4.0, ph + 1.8)
    d.line(sc([f(*b0), f(*b1)]), fill=B.ramp(I.OAK, 0.2), width=width(1.1))
    d.line(sc([f(b0[0], b0[1] + 0.4), f(b1[0], b1[1] + 0.4)]), fill=B.ramp(I.OAK, 0.5), width=width(0.4))
    ru = neck + 4.0
    d.line(sc([f(ru, b0[1] + (b1[1] - b0[1]) * (ru - b0[0]) / (b1[0] - b0[0])), f(ru, hi(ru) + 0.6)]), fill=B.ramp(I.CREAM, 0.15), width=width(0.35))
    sx, sh = b1[0] - 0.4, b1[1] - 3.0
    d.line(sc([f(sx, b1[1]), f(sx, sh + 1.0)]), fill=B.ramp(I.CREAM, 0.15), width=width(0.35))
    blob(d, f, sx, sh, 1.4, 1.1, B.ramp(FIELD, 0.45), random.Random(9), 7)


def frame_posts(d, sd, rnd, lit=False):
    """The posts, the front plate and the east tie beam, and the east gable's
    boards over the beam. Lit, the posts nearest the mouth take the fire on
    their inner edges."""
    for u in (0.7, UW / 2, UW - 0.7):
        x0, y0 = gp(u, 0)
        sd.ellipse(((x0 - 1.0) * P.S, (y0 - 0.5) * P.S, (x0 + 3.0) * P.S, (y0 + 1.2) * P.S), fill=230)
        board(d, front(0), (u, 0.0), (u + rnd.uniform(-0.15, 0.15), E - 0.6), 1.5, LIGHT - 0.22, rnd, pal=I.OAK)
        if lit and u < UW - 1:
            side_ = 0.6 if u < 5 else -0.6
            d.line(sc([gp(u + side_, -0.1, 1.0), gp(u + side_, -0.1, 9.0)]), fill=B.ramp(I.WARM, 0.45 if u < 5 else 0.6), width=width(0.4))
    for v in (RV, VD - 0.7):
        board(d, side(UW), (v, 0.0), (v + rnd.uniform(-0.15, 0.15), E - 0.6), 1.5, SHADE - 0.1, rnd, pal=I.OAK)
    # The plate along the front and the tie beam across the east end.
    board(d, front(0), (-0.6, E - 1.0), (UW + 0.6, E - 0.8), 1.6, LIGHT - 0.2, rnd, pal=I.OAK, vertical=False)
    board(d, side(UW), (-0.6, E - 1.0), (VD + 0.6, E - 0.8), 1.6, SHADE - 0.12, rnd, pal=I.OAK, vertical=False)
    # A brace from each front post up to the plate.
    for u0, u1 in ((0.7, 5.0), (UW / 2, UW / 2 - 4.0), (UW / 2, UW / 2 + 4.0), (UW - 0.7, UW - 5.0)):
        d.line(sc([gp(u0, -0.2, E - 5.0), gp(u1, -0.2, E - 1.4)]), fill=B.ramp(I.OAK, 0.42), width=width(0.8))
    # The east gable over the tie beam, boarded.
    f = side(UW)
    Wk.boards(d, f, 0, VD, E - 0.2, E + PEAK, SHADE, random.Random(rnd.random()),
              [f(0, E - 0.2), f(VD, E - 0.2), f(RV, E + PEAK)], newer=0.04)


def roof_h(v):
    """The front slope's height over v."""
    return E - 1.2 + (PEAK + 1.2) * (v + OV) / (RV + OV)


def roof(d, rnd):
    """The front slope of the roof, its ridge sagging a little and its eave
    wavering, the shingles blackened round the stack; the verge over the east
    gable with the back slope's end seen past it."""
    e0, e1 = gp(-OV, -OV, E - 1.2), gp(UW + OV, -OV, E - 1.2)
    r0, r1 = gp(-OV, RV, E + PEAK), gp(UW + OV, RV, E + PEAK)

    def ridge(s_):
        x, y = lerp(r0, r1, s_)
        return x, y + 1.0 * math.sin(math.pi * s_) + 0.3 * math.sin(s_ * 13)

    def at(s_, t):
        x, y = lerp(e0, e1, s_)
        return lerp((x, y + 0.6 * math.sin(s_ * 9 + 0.4) + 0.3 * math.sin(s_ * 23)), ridge(s_), t)

    g, f = side(UW), side(UW + OV)
    apex = f(RV, E + PEAK + 1.8)
    back_end = f(VD + OV, E - 1.6)
    d.polygon(sc([g(RV, E + PEAK), g(VD, E - 0.4), back_end, apex]), fill=B.ramp(I.SHINGLE, 0.2))
    I.slope_shingles(d, at, 9, 20, rnd, gone=0.004, moss=3, newer=0.03)
    rough_shingles(d, at, random.Random(rnd.random()))
    # Soot on the shingles round the stack and drifted east of it.
    su = (STACK[0] + STACK[1]) / 2
    s_mid = (su + OV) / (UW + 2 * OV)
    for _ in range(26):
        s_ = s_mid + abs(rnd.gauss(0, 0.07)) * (1 if rnd.random() < 0.7 else -1)
        t = 0.55 + rnd.gauss(0, 0.14)
        x, y = at(min(0.99, max(0.01, s_)), min(0.98, max(0.1, t)))
        r = rnd.uniform(0.8, 1.8)
        d.ellipse(((x - r) * P.S, (y - r * 0.5) * P.S, (x + r) * P.S, (y + r * 0.5) * P.S), fill=B.ramp(SOOT, rnd.uniform(0.3, 1.0)))
    I.rough_line(d, [ridge(k / 12) for k in range(13)], B.ramp(I.SHINGLE, 0.75), 1.2, rnd, 3, 0.12)
    for end in (f(-OV, E - 1.6), back_end):
        I.rough_line(d, [apex, end], B.ramp(I.TRIM, 0.3), 2.0, rnd)
        I.rough_line(d, [(apex[0], apex[1] - 0.5), (end[0], end[1] - 0.5)], B.ramp(I.TRIM, 0.6), 0.5, rnd)


def rough_shingles(d, at, rnd, n=55):
    """Over a slope the Inn's slope_shingles laid, mapped by at(s, t): break
    its courses up. Odd shingles laid over the rows, of their own widths and
    lengths and shades, some newer, some slipped; the eave course ragged,
    butts hanging low or gone short; the ridge course uneven."""
    def shingle(s0, s1, t0, t1, pal, tone):
        d.polygon(sc([at(s0, t0), at(s1, t0 + rnd.uniform(-0.01, 0.01)), at(s1, t1), at(s0, t1)]), fill=B.ramp(pal, tone))
        d.line(sc([at(s0, t0), at(s1, t0)]), fill=B.ramp(I.SHINGLE, 0.0), width=width(rnd.uniform(0.5, 0.9)))
        d.line(sc([at(s1, t0), at(s1, t1)]), fill=B.ramp(I.SHINGLE, tone - 0.15), width=width(0.3))
    # The eave: a ragged run of butts.
    s_ = rnd.uniform(0.0, 0.03)
    while s_ < 0.98:
        w = rnd.uniform(0.015, 0.05)
        if rnd.random() < 0.8:
            drop = rnd.uniform(-0.07, 0.04)
            shingle(s_, min(1.0, s_ + w), drop, drop + rnd.uniform(0.07, 0.13), I.NEWER if rnd.random() < 0.08 else I.SHINGLE,
                    0.58 + rnd.uniform(-0.14, 0.1))
        s_ += w + rnd.uniform(0.0, 0.025)
    # A few course edges stepped out of line: a run of shingles laid a
    # little high or low across part of a course.
    for _ in range(7):
        t = rnd.uniform(0.12, 0.85)
        s_ = rnd.uniform(0.0, 0.8)
        end = s_ + rnd.uniform(0.06, 0.18)
        step = rnd.uniform(-0.03, 0.03)
        while s_ < min(0.99, end):
            w = rnd.uniform(0.015, 0.04)
            shingle(s_, min(1.0, s_ + w), t + step, t + step + rnd.uniform(0.07, 0.1), I.SHINGLE, 0.6 + rnd.uniform(-0.12, 0.1))
            s_ += w + rnd.uniform(0.0, 0.012)
    # Odd shingles over the field, fewer toward the middle.
    for _ in range(n):
        t = min(0.92, max(0.08, rnd.choice((rnd.uniform(0.08, 0.3), rnd.uniform(0.3, 0.75), rnd.uniform(0.75, 0.92)))))
        s0 = rnd.uniform(0.0, 0.96)
        w, h = rnd.uniform(0.012, 0.045), rnd.uniform(0.05, 0.11)
        shingle(s0, min(1.0, s0 + w), t, min(1.0, t + h), I.NEWER if rnd.random() < 0.15 else I.SHINGLE, 0.6 + rnd.uniform(-0.18, 0.12))
    # The ridge course: short shingles of uneven length.
    s_ = 0.0
    while s_ < 0.98:
        w = rnd.uniform(0.02, 0.06)
        t0 = rnd.uniform(0.82, 0.93)
        shingle(s_, min(1.0, s_ + w), t0, 1.0, I.SHINGLE, 0.62 + rnd.uniform(-0.12, 0.1))
        s_ += w + (rnd.uniform(0.005, 0.02) if rnd.random() < 0.3 else 0.0)


FLUE = None


def stack(d, rnd, lit=False):
    """The stack where it comes up through the roof: fieldstone and clay, a
    little out of plumb, black with soot toward the top, open at the top over
    the fire with no cap. Lit, the fire's glow shows in the flue and on its
    lip."""
    global FLUE
    u0, u1, v0, v1 = STACK
    base0 = roof_h(v0) - 1.0
    lean = 0.4

    def leaned(f):
        return lambda s, h: (f(s, h)[0] + lean * (h - base0) / (STACK_TOP - base0), f(s, h)[1])
    stones(d, leaned(side(u1)), v0, v1, base0, STACK_TOP, 0.32, random.Random(rnd.random()), soot_from=STACK_TOP - 8)
    stones(d, leaned(front(v0)), u0, u1, base0, STACK_TOP, 0.58, random.Random(rnd.random()), soot_from=STACK_TOP - 8)
    rim = [gp(u0 + lean, v0, STACK_TOP), gp(u1 + lean, v0, STACK_TOP), gp(u1 + lean, v1, STACK_TOP), gp(u0 + lean, v1, STACK_TOP)]
    d.polygon(sc(rim), fill=B.ramp(SOOT, 0.55))
    mid = (sum(p[0] for p in rim) / 4, sum(p[1] for p in rim) / 4)
    d.polygon(sc([lerp(mid, p, 0.62) for p in rim]), fill=B.ramp(I.LIT, 0.55) if lit else B.rgb(SOOT[0]))
    FLUE = mid
    I.rough_line(d, [gp(u0 - 0.5, v0 - 0.5, base0 + 0.4), gp(u1 + 0.5, v0 - 0.5, base0 + 0.4)], B.ramp(CLAY, 0.5), 1.0, rnd)
    if lit:
        # Sparks going up from the flue.
        for _ in range(7):
            x, y = mid[0] + rnd.gauss(0, 1.2), mid[1] - rnd.uniform(1.5, 7.0)
            d.ellipse(((x - 0.3) * P.S, (y - 0.3) * P.S, (x + 0.3) * P.S, (y + 0.3) * P.S), fill=B.ramp(I.LIT, rnd.uniform(0.7, 1.0)))


# ---------------------------------------------------------------- the yard

def ore_heap(d, sd, rnd):
    """The heap of bog ore by the mouth, dug and carried up from the bog:
    rough rust-red lumps, some darker and some nearly ochre, a few rolled off
    the heap's foot."""
    cx, cy = gp(8.5, -7.5)
    sd.ellipse(((cx - 4.0) * P.S, (cy - 1.0) * P.S, (cx + 8.0) * P.S, (cy + 2.6) * P.S), fill=200)
    d.ellipse(((cx - 5.6) * P.S, (cy - 1.9) * P.S, (cx + 5.6) * P.S, (cy + 1.9) * P.S), fill=B.ramp(ORE, 0.2))
    lumps(d, heap(cx, cy, 6.6, 2.4, 6.4, 140, rnd), 140, 1.5, ORE, rnd, tone=(0.35, 0.8))
    for _ in range(5):
        x, y = cx + rnd.uniform(-8, 8), cy + rnd.uniform(1.2, 3.2)
        lumps(d, lambda k: (x, y, 0.0), 1, 0.8, ORE, rnd)


def firewood(d, sd, rnd, tall=10.5):
    """Split firewood stacked as at the shed's west end (the Bloomery
    Woodpile, painted alone by paint_woodpile), in the light: the pieces laid
    front to back so their ends face the viewer, each its own wedge and shade,
    the pile not quite level, a few pieces fallen in front. tall is its height;
    0 leaves the two poles it lay on, and what fell."""
    u0, u1, v0, v1 = -15.0, -2.0, 4.0, 13.0
    if tall <= 0:
        for _ in range(26):
            u, v = rnd.uniform(u0, u1), rnd.uniform(v0, v1)
            d.line(sc([gp(u, v, 0.1), gp(u + rnd.uniform(0.6, 1.6), v + rnd.uniform(-0.8, 0.8), 0.1)]), fill=B.ramp(I.OAK, rnd.uniform(0.15, 0.45)), width=width(0.7))
        for v in (v0 + 1.5, v1 - 1.5):
            sd.line(sc([gp(u0, v - 0.6), gp(u1 + 1.0, v - 0.6)]), fill=200, width=width(1.2))
            d.line(sc([gp(u0, v, 0.6), gp(u1, v, 0.6)]), fill=B.ramp(I.OAK, 0.12), width=width(1.7))
            d.line(sc([gp(u0, v, 1.0), gp(u1, v, 1.0)]), fill=B.ramp(I.WOOD, 0.45), width=width(0.7))
        fallen_splits(d, rnd, u0, u1, v0)
        return
    f = front(v0)
    sd.polygon(sc([gp(u0, v0), gp(u1, v0), gp(u1 + 4.0, v1 + 1.0), gp(u0 + 4.0, v1 + 1.0)]), fill=200)
    tops = []
    for k in range(9):
        u = u0 + (u1 - u0) * k / 8
        tops.append((u, tall + rnd.uniform(-1.6, 1.0) - 1.8 * abs(k - 4) / 4))
    # The top course: the pieces' lengths running back, each its own shade
    # of bark, a dark seam between them.
    d.polygon(sc([gp(u0, v1, tops[0][1]), gp(u0, v0, tops[0][1])] + [gp(u, v0, h) for u, h in tops] + [gp(u1, v1, tops[-1][1])]), fill=B.ramp(I.OAK, 0.2))
    u = u0
    while u < u1 - 0.4:
        w = rnd.uniform(1.3, 2.2)
        h = min((t for uu, t in tops if abs(uu - (u + w / 2)) < 1.6), default=tall - 3.5)
        a, b = u + 0.15, min(u1, u + w) - 0.15
        back = v1 - rnd.uniform(0, 1.2)
        d.polygon(sc([gp(a, v0, h), gp(b, v0, h), gp(b, back, h), gp(a, back, h)]), fill=B.ramp(I.WOOD, 0.36 + rnd.uniform(-0.12, 0.12)))
        d.line(sc([gp(a + 0.2, v0, h + 0.1), gp(a + 0.2, back, h + 0.1)]), fill=B.ramp(I.WOOD, 0.58), width=width(0.3))
        u += w
    d.polygon(sc([f(u0, 0)] + [f(u, h) for u, h in tops] + [f(u1, 0)]), fill=B.ramp(I.WOOD, 0.08))
    quad(d, side(u1), v0, v1, 0, tops[-1][1], B.ramp(I.OAK, 0.3))
    h = 0.3
    while h < tall + 0.5:
        rh = rnd.uniform(1.6, 2.4)
        u = u0 + rnd.uniform(0, 1.0)
        while u < u1 - 0.8:
            w = rnd.uniform(1.4, 2.8)
            g = front(v0 - (rnd.uniform(0.3, 1.2) if rnd.random() < 0.25 else rnd.uniform(-0.2, 0.2)))
            lim = min((t for uu, t in tops if abs(uu - (u + w / 2)) < 2.0), default=tall)
            if h + rh * 0.8 < lim:
                c = (u + w / 2, h + rh / 2)
                pts = []
                for k in range(7):
                    a = 2 * math.pi * k / 7 + rnd.uniform(-0.2, 0.2)
                    pts.append((c[0] + w / 2 * math.cos(a) * rnd.uniform(0.85, 1.05), c[1] + rh / 2 * math.sin(a) * rnd.uniform(0.85, 1.05)))
                if rnd.random() < 0.6:       # a split wedge: one side flat
                    pts = [p for p in pts if p[1] <= c[1] + 0.2] + [(c[0] + w / 2, c[1] + 0.3), (c[0] - w / 2, c[1] + 0.3)]
                d.polygon(sc([g(*p) for p in pts]), fill=B.ramp(I.OAK, 0.18))
                d.polygon(sc([g(*lerp(c, p, 0.72)) for p in pts]), fill=B.ramp(I.WOOD, 0.74 + rnd.uniform(-0.2, 0.2)))
            u += w + rnd.uniform(0.1, 0.3)
        h += rh
    fallen_splits(d, rnd, u0, u1, v0)


def fallen_splits(d, rnd, u0, u1, v0):
    """Three pieces that fell before the pile."""
    for _ in range(3):
        u, v = rnd.uniform(u0 + 1, u1 - 1), v0 - rnd.uniform(1.5, 3.5)
        a = rnd.uniform(-0.6, 0.6)
        p, q = gp(u - 1.8 * math.cos(a), v - 1.8 * math.sin(a), 0.4), gp(u + 1.8 * math.cos(a), v + 1.8 * math.sin(a), 0.4)
        d.line(sc([p, q]), fill=B.ramp(I.OAK, 0.25), width=width(1.3))
        d.line(sc([p, q]), fill=B.ramp(I.WOOD, 0.55), width=width(0.7))


def slag_heap(d, sd, rnd):
    """The slag heap dumped beyond the east end: lumps of black, glassy slag,
    a violet sheen on some and a glint off their broken faces, rust where the
    weather has got at the iron left in them."""
    cx, cy = gp(UW + 10.0, 19.0)
    sd.ellipse(((cx - 3.0) * P.S, (cy - 1.0) * P.S, (cx + 10.0) * P.S, (cy + 3.0) * P.S), fill=200)
    d.ellipse(((cx - 6.0) * P.S, (cy - 2.0) * P.S, (cx + 6.0) * P.S, (cy + 2.0) * P.S), fill=B.ramp(SLAG, 0.08))
    lumps(d, heap(cx, cy, 7.6, 2.6, 7.5, 160, rnd), 160, 1.35, SLAG, rnd, tone=(0.12, 0.6), glints=["8a7c96", "b0a6bc"])
    for _ in range(6):
        x, y = cx + rnd.uniform(-6, 6), cy + rnd.uniform(-1.5, 2.0) - rnd.uniform(0, 3.0)
        d.ellipse(((x - 0.6) * P.S, (y - 0.35) * P.S, (x + 0.6) * P.S, (y + 0.35) * P.S), fill=B.ramp(ORE, rnd.uniform(0.3, 0.6)))


def anvil(d, sd, rnd):
    """A stump in the yard before the east half with an anvil spiked into it
    to beat the bloom out, the hammer leaned against it, and four finished
    bars laid by on two bearers."""
    cu, cv = 38.0, -7.0
    x, y = gp(cu, cv)
    sd.ellipse(((x - 2.0) * P.S, (y - 0.8) * P.S, (x + 5.0) * P.S, (y + 1.8) * P.S), fill=220)
    r, hgt = 2.6, 4.0
    d.polygon(sc([(x - r, y + 0.4), (x + r, y + 0.2), (x + r, y - hgt), (x - r, y - hgt + 0.2)]), fill=B.ramp(I.OAK, 0.4))
    d.polygon(sc([(x - r, y + 0.4), (x - r + 1.0, y + 0.3), (x - r + 1.0, y - hgt + 0.2), (x - r, y - hgt + 0.2)]), fill=B.ramp(I.OAK, 0.62))
    d.ellipse(((x - r) * P.S, (y - hgt - 0.9) * P.S, (x + r) * P.S, (y - hgt + 0.9) * P.S), fill=B.ramp(I.WOOD, 0.62))
    # The anvil: a block with a beak to the west.
    ty = y - hgt
    d.polygon(sc([(x - 1.0, ty + 0.2), (x + 1.4, ty + 0.2), (x + 1.2, ty - 1.4), (x - 0.8, ty - 1.4)]), fill=B.ramp(I.IRON, 0.25))
    d.polygon(sc([(x - 2.8, ty - 2.6), (x + 2.2, ty - 2.6), (x + 2.2, ty - 1.2), (x - 1.2, ty - 1.2), (x - 2.8, ty - 2.0)]), fill=B.ramp(I.IRON, 0.4))
    d.line(sc([(x - 2.6, ty - 2.6), (x + 2.2, ty - 2.6)]), fill=B.ramp(I.SHOE, 0.8), width=width(0.4))
    # The hammer leaned on the stump.
    d.line(sc([(x + r + 0.2, y - 0.2), (x + r + 1.6, y - 5.0)]), fill=B.ramp(I.WOOD, 0.5), width=width(0.6))
    d.polygon(sc([(x + r + 0.6, y + 0.2), (x + r + 2.6, y - 0.2), (x + r + 2.6, y + 0.8), (x + r + 0.6, y + 1.0)]), fill=B.ramp(I.IRON, 0.35))
    # The bars, the week's make, laid side by side across two bearers:
    # long, square, dark iron with a lit top edge, an outline so they read.
    bu, bv, bh = 46.0, -4.5, 1.8
    v0, v1 = bv - 3.2, bv + 3.2
    # The bearers: two squared timbers across under the bars, their faces
    # lit, their shadow on the ground.
    for k in (0, 1):
        u = bu - 3.5 + 8.0 * k
        a_, b_ = gp(u, v0), gp(u, v1)
        sd.polygon(sc([a_, b_, (b_[0] + 1.2, b_[1] + 0.6), (a_[0] + 1.2, a_[1] + 0.6)]), fill=200)
        quad(d, side(u + 0.7), v0, v1, 0, bh, B.ramp(I.OAK, 0.3))
        quad(d, front(v0), u - 0.7, u + 0.7, 0, bh, B.ramp(I.OAK, 0.55))
        d.polygon(sc([gp(u - 0.7, v0, bh), gp(u + 0.7, v0, bh), gp(u + 0.7, v1, bh), gp(u - 0.7, v1, bh)]), fill=B.ramp(I.WOOD, 0.62))
    # The bars, far one first, a clear gap of ground between each.
    for k in range(3, -1, -1):
        v = bv - 2.4 + k * 1.6
        a_, b_ = gp(bu - 5.5, v, bh + 0.5), gp(bu + 6.5, v, bh + 0.5)
        d.line(sc([a_, b_]), fill=B.ramp(I.IRON, 0.0), width=width(1.4))
        d.line(sc([a_, b_]), fill=B.ramp(I.SHOE, 0.4), width=width(0.8))
        d.line(sc([(a_[0], a_[1] - 0.4), (b_[0], b_[1] - 0.4)]), fill=B.ramp(I.SHOE, 0.98), width=width(0.4))


# ---------------------------------------------------------------- frames

def canvas():
    P.use_frame(FW, FH, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    return lay, ImageDraw.Draw(lay), shade, ImageDraw.Draw(shade)


SEED = 1261


def paint_shed(lit=False):
    lay, d, shade, sd = canvas()
    shadow(sd)
    floor(d, random.Random(SEED + 1), lit)
    walls(d, random.Random(SEED + 2))
    furnace(d, random.Random(SEED + 3), lit)
    bellows(d, random.Random(SEED + 4))
    slag_heap(d, sd, random.Random(SEED + 5))
    frame_posts(d, sd, random.Random(SEED + 6), lit)
    roof(d, random.Random(SEED + 7))
    stack(d, random.Random(SEED + 8), lit)
    ore_heap(d, sd, random.Random(SEED + 10))
    anvil(d, sd, random.Random(SEED + 11))
    return lay, shade


def finish(lay, shade):
    """The Inn's finish (plants.shrink, the dithered shadow) with this palette."""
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


def paint_day():
    lay, shade = paint_shed()
    return finish(lay, shade)


def paint_lit():
    """The day frame with what the lit paint changes laid over it."""
    day = paint_day()
    lit_lay, _ = paint_shed(lit=True)
    dark_lay, _ = paint_shed()
    diff = ImageChops.difference(lit_lay, dark_lay).convert("L").point(lambda p: 255 if p else 0)
    over = lit_lay.copy()
    over.putalpha(diff)
    out = day.copy()
    out.alpha_composite(I.snap(over, LIT_PALETTE))
    return out


FRAMES = ("default", "lit")


def build_sheet():
    frames = [paint_day(), paint_lit()]
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


# ---------------------------------------------------------------- the woodpile

WOODPILE = "bloomery_woodpile"
WOODPILE_DIR = os.path.join(B.ROOT, "client", "assets", "trees")
WOODPILE_CATALOG = os.path.join(HERE, WOODPILE + ".json")
WOODPILE_ASSET_ID = "fa2c2ff1-8527-4cee-9a0f-28406c37b3a0"
# Where the pile is cut out of the shed's frame, frame px (left, top, right,
# bottom): the pile's art with a margin of two pixels or more all round.
WOODPILE_BOX = (8, 98, 60, 138)


# How tall it is, full, low and empty.
WOODPILE_STATES = (("default", 10.5), ("low", 4.6), ("empty", 0))


def paint_woodpile_uncut(tall=10.5):
    """The firewood alone, painted where it stood in the shed's frame and
    finished the way the shed is: the whole shed-sized frame."""
    lay, d, shade, sd = canvas()
    firewood(d, sd, random.Random(SEED + 9), tall)
    return finish(lay, shade)


def paint_woodpile():
    """The woodpile's frames, WOODPILE_BOX cut out of each uncut paint."""
    fw, fh = WOODPILE_BOX[2] - WOODPILE_BOX[0], WOODPILE_BOX[3] - WOODPILE_BOX[1]
    sheet = Image.new("RGBA", (fw * len(WOODPILE_STATES), fh), (0, 0, 0, 0))
    for k, (_, tall) in enumerate(WOODPILE_STATES):
        sheet.paste(paint_woodpile_uncut(tall).crop(WOODPILE_BOX), (k * fw, 0))
    return sheet


def woodpile_anchor_px():
    """The middle of the pile's ground plan in its own frame, px: where it
    stands in the world and how it sorts against walkers."""
    P.use_frame(FW, FH, density=DENSITY)
    x, y = gp(-8.5, 8.5)
    return (round(x * DENSITY) - WOODPILE_BOX[0], round(y * DENSITY) - WOODPILE_BOX[1])


def woodpile_catalog():
    """What the pile's art dictates for its catalog rows (migration
    LLM-1383-bloomery-woodpile), as catalog() does for the shed."""
    fw, fh = WOODPILE_BOX[2] - WOODPILE_BOX[0], WOODPILE_BOX[3] - WOODPILE_BOX[1]
    return {
        "asset_id": WOODPILE_ASSET_ID,
        "name": "Bloomery Woodpile",
        "sheet_file": "client/assets/trees/%s.png" % WOODPILE,
        "sheet": "res://assets/trees/%s.png" % WOODPILE,
        "render_scale": 1,
        "frame": [fw, fh],
        "anchor_px": list(woodpile_anchor_px()),
        "states": [{"state": name, "src_x": k * fw, "src_y": 0, "src_w": fw, "src_h": fh, "tag": ""} for k, (name, _) in enumerate(WOODPILE_STATES)],
    }


def woodpile_catalog_text():
    return json.dumps(woodpile_catalog(), indent=4) + "\n"


def check_woodpile(out_dir):
    """The box cuts none of the pile's art off (a loose split or a patch of
    shadow apart from the pile included), the pile's sheet is exactly a
    fresh paint, none of its art touches the frame edge, and its manifest is
    what the art dictates."""
    for name, tall in WOODPILE_STATES:
        box = paint_woodpile_uncut(tall).getbbox()
        if box is None:
            print("bloomery: the woodpile paints nothing (%s)" % name)
            return False
        l, t, r, b = box
        if not (l > WOODPILE_BOX[0] and t > WOODPILE_BOX[1] and r < WOODPILE_BOX[2] and b < WOODPILE_BOX[3]):
            print("bloomery: the woodpile's art %s (%s) is not inside WOODPILE_BOX %s (widen the box)" % ((l, t, r, b), name, WOODPILE_BOX))
            return False
    path = os.path.join(out_dir, WOODPILE + ".png")
    if not os.path.exists(path):
        print("bloomery: %s is missing (rerun bloomery.py)" % os.path.basename(path))
        return False
    sheet = Image.open(path).convert("RGBA")
    fresh = paint_woodpile()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("bloomery: the saved woodpile differs from a fresh paint (rerun bloomery.py)")
        return False
    ok = True
    if any(F.edges_touched(sheet)):
        print("bloomery: the woodpile's art reaches its frame edge (widen WOODPILE_BOX)")
        ok = False
    if not os.path.exists(WOODPILE_CATALOG) or open(WOODPILE_CATALOG, encoding="utf-8").read() != woodpile_catalog_text():
        print("bloomery: %s is not what the art dictates (rerun the painter)" % os.path.basename(WOODPILE_CATALOG))
        ok = False
    return ok


# The catalog's anchor, frame px: the middle of the shed's ground plan,
# gp(UW / 2, VD / 2) at density 2, to the whole pixel (migration LLM-1261).
ANCHOR_PX = (102, 144)
CATALOG = os.path.join(HERE, NAME + ".json")
ASSET_ID = "235f7d16-af53-474f-a8ce-d5fd868caf2d"


def catalog():
    """What the art dictates for its catalog rows (migration
    LLM-1261-bloomery-art): the sheet, each state's frame on it and its tag,
    the anchor, the render scale and where the lit state's light sits (the furnace mouth). Written beside this script as
    NAME.json; the engine's integration test holds the migrated rows to it."""
    fw, fh = FW * DENSITY, FH * DENSITY
    out = {
        "asset_id": ASSET_ID,
        "name": 'Bloomery',
        "sheet_file": 'client/assets/structures/bloomery.png',
        "sheet": 'res://assets/structures/bloomery.png',
        "render_scale": 1,
        "frame": [fw, fh],
        "anchor_px": list(ANCHOR_PX),
        "states": [{"state": s, "src_x": i * fw, "src_y": 0, "src_w": fw, "src_h": fh, "tag": t}
                   for i, (s, t) in enumerate(zip(FRAMES, ("day-active", "night-active")))],
    }
    mx, my = mouth_offset()
    out["light"] = {"state": "lit", "offset_x": mx, "offset_y": my}
    return out


def catalog_text():
    return json.dumps(catalog(), indent=4) + "\n"


def mouth_offset():
    """The furnace mouth's middle from the anchor, world px: the lit state's
    light."""
    fr, _ = furnace_maps()
    P.use_frame(FW, FH, density=DENSITY)
    x, y = fr((MOUTH[0] + MOUTH[1]) / 2, MOUTH[2] / 2)
    return (round(x * DENSITY - ANCHOR_PX[0]), round(y * DENSITY - ANCHOR_PX[1]))


def flue_offset():
    """The flue's middle from the anchor, world px: where chimney_smoke.gd
    would puff, if the Bloomery is given smoke."""
    if FLUE is None:
        paint_day()
    return (round(FLUE[0] * DENSITY - ANCHOR_PX[0]), round(FLUE[1] * DENSITY - ANCHOR_PX[1]))


def check(out_dir):
    """The sheet is exactly what this script paints now, the frames of their
    size with no art on their outer rows or columns; the anchor is still the
    ground plan's middle; the catalog manifest is what the art dictates."""
    ok = True
    sheet = Image.open(os.path.join(out_dir, NAME + ".png")).convert("RGBA")
    fresh = build_sheet()
    if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
        print("bloomery: the saved sheet differs from a fresh paint (rerun bloomery.py)")
        return False
    fw, fh = FW * DENSITY, FH * DENSITY
    if sheet.size != (fw * len(FRAMES), fh):
        print("bloomery: sheet %dx%d is not %d %dx%d frames" % (sheet.width, sheet.height, len(FRAMES), fw, fh))
        return False
    for i, name in enumerate(FRAMES):
        if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
            print("bloomery %s: art on the frame edge" % name)
            ok = False
    ax, ay = gp(UW / 2, VD / 2)
    if abs(ax * DENSITY - ANCHOR_PX[0]) > 1 or abs(ay * DENSITY - ANCHOR_PX[1]) > 1:
        print("bloomery: ANCHOR_PX %s is not the ground plan's middle (%.1f, %.1f)" % (ANCHOR_PX, ax * DENSITY, ay * DENSITY))
        ok = False
    if not os.path.exists(CATALOG) or open(CATALOG, encoding="utf-8").read() != catalog_text():
        print("bloomery: %s is not what the art dictates (rerun the painter)" % os.path.basename(CATALOG))
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's Bloomery.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    # The woodpile is a prop, so it lives with the trees; a prototype run
    # (--out) puts both sheets in the one folder.
    pile_dir = WOODPILE_DIR if args.out == OUT_DIR else args.out
    if args.check:
        shed_ok = check(args.out)
        pile_ok = check_woodpile(pile_dir)
        sys.exit(0 if shed_ok and pile_ok else 1)
    os.makedirs(args.out, exist_ok=True)
    if args.out == OUT_DIR:
        with open(CATALOG, "w", encoding="utf-8", newline="\n") as f:
            f.write(catalog_text())
        with open(WOODPILE_CATALOG, "w", encoding="utf-8", newline="\n") as f:
            f.write(woodpile_catalog_text())
    build_sheet().save(os.path.join(args.out, NAME + ".png"))
    paint_woodpile().save(os.path.join(pile_dir, WOODPILE + ".png"))
    print("painted bloomery; the mouth is", mouth_offset(), "and the flue", flue_offset(), "world px from the anchor")
    print("painted the woodpile; its anchor is", woodpile_anchor_px(), "px in its frame")


if __name__ == "__main__":
    main()
