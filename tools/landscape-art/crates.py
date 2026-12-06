"""Paints salem's crates and notice board (LLM-968): Crate / Crate (Dark),
Crate (Light), each shut and with its lid loose, and the Notice Board's five
variants. Every pixel is drawn here, no pack art.

    python tools/landscape-art/crates.py
    python tools/landscape-art/crates.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/crates.py --check     # margins, sizes, a fresh paint

Writes client/assets/trees/crate-dark.png and crate-light.png (160x80: shut,
lid loose; 80x80 frames) and notice-board.png (480x128: variant-1 .. 5, 96x128
frames), drawn at twice the pack art's size and shown at render_scale 1 (the
same size in the world, twice the detail).

The crates stand corner-on, in the angled view of the buildings (LLM-699): a
box whose lid's corners are far, left, near and right, the left face lit and
the right face in shade. The box is where the LLM-699 crate was in its 40x40
frame: its near bottom corner at (18, 35.2), on the anchor's row (0.88) and
2 px left of the anchor's column (x 20), as that crate stood, so every
placed crate keeps its spot. The loose lid is slid back off the open
box (the minor-works "lid loose", damage_minor), the box's top open: its rim
and the straw inside.

The notice board (Jeff, 2026-12-04: the first was "a bit sterile"): leaning hewn
posts and a sagging shingled hood over a board of uneven planks marked by years
of notices, and paper notices nailed to it, each of its own kind and age. The
board is the same in every variant; only the notices differ. Each variant shows exactly as many notices as
its content-capacity-N tag says it holds (engine/sim/noticeboard.go: the
crier's posting picks the variant by how many notices she authored, so the
notices drawn are the ones read): variant-1 five, variant-2 three, variant-3
two, variant-4 none, variant-5 four. Anchor 0.5/0.85 as the pack art.

From photographs of colonial packing crates (nailed boards on a frame) and
village notice boards.
"""

import argparse
import math
import os
import random
import sys

from PIL import Image, ImageDraw

import build as B
import plants as P
import fences as F
import wells as WL

OUT_DIR = B.OUT_DIR
DENSITY = 2

WOOD = F.WOOD
CUT = F.CUT
IRON = F.IRON
SHINGLE = WL.SHINGLE
# The dark crate: old oak boards, grey-brown. The light crate: fresh pine.
OAK = ["1e1612", "302218", "46321f", "5e4428", "785833", "906c40"]
PINE = ["3a2410", "6a4418", "98621e", "c2862c", "dca848", "ecc66c"]
STRAW = ["5a4818", "8a7026", "b4963a", "d4b858"]
PAPER = ["8a7e66", "b4a888", "d6ccb0", "ece4cc", "f8f2e0"]
INK = ["2a241e", "4a4034"]
DARK = WL.DARK


def palette(wood):
    return wood + WOOD + CUT + IRON + SHINGLE + STRAW + PAPER + INK + DARK


def scaled(pts):
    S = P.S
    return [(x * S, y * S) for x, y in pts]


def lerp(a, b, t):
    return (a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t)


# ---------------------------------------------------------------- crates

# In the 40x40 pack frame (LLM-699): the lid's corners when shut, and how
# tall the box stands. The near bottom corner, (18, 35.2), is on the
# anchor's row and 2 px left of its column, as the LLM-699 crate's was.
FAR, LEFT, NEAR, RIGHT = (21.0, 7.5), (7.5, 14.5), (18.0, 23.5), (31.0, 17.5)
TALL = 11.7
LID_SLIDE = (4.0, -4.0)


def down(p, h=TALL):
    return (p[0], p[1] + h)


def boarded_face(d, a, b, tone, wood, seed):
    """One side of the box, from top edge a..b down TALL: a frame of boards
    round its edge, vertical slats inside with dark gaps between, nail
    heads at the frame's corners. Light falls from the upper left: tone
    sets how lit this face is."""
    rnd = random.Random(seed)
    face = [a, b, down(b), down(a)]
    d.polygon(scaled(face), fill=B.ramp(wood, tone - 0.28))
    # Slats: four boards between the frame's top and bottom rails.
    n = 4
    for k in range(n):
        t0, t1 = (k + 0.08) / n, (k + 0.92) / n
        top0, top1 = lerp(a, b, t0), lerp(a, b, t1)
        st = tone + rnd.uniform(-0.07, 0.07)
        d.polygon(scaled([down(top0, 1.6), down(top1, 1.6), down(top1, TALL - 1.6), down(top0, TALL - 1.6)]),
                  fill=B.ramp(wood, st))
        # Grain: a short dark line along the slat.
        gx = lerp(top0, top1, rnd.uniform(0.3, 0.7))
        y0 = rnd.uniform(3.0, 6.0)
        d.line(scaled([down(gx, y0), down(gx, y0 + rnd.uniform(1.5, 3.0))]), fill=B.ramp(wood, st - 0.18),
               width=max(1, int(0.25 * P.S)))
    # The frame: top and bottom rails, and the two corner posts.
    for h0, h1 in ((0.0, 1.7), (TALL - 1.7, TALL)):
        d.polygon(scaled([down(a, h0), down(b, h0), down(b, h1), down(a, h1)]), fill=B.ramp(wood, tone + 0.08))
        d.line(scaled([down(a, h0 + 0.15), down(b, h0 + 0.15)]), fill=B.ramp(wood, tone + 0.25),
               width=max(1, int(0.3 * P.S)))
    for p, q in ((a, lerp(a, b, 0.12)), (lerp(a, b, 0.88), b)):
        d.polygon(scaled([p, q, down(q), down(p)]), fill=B.ramp(wood, tone + 0.05))
    for p in (lerp(a, b, 0.06), lerp(a, b, 0.94)):
        for h in (0.85, TALL - 0.85):
            x, y = down(p, h)
            d.rectangle(((x - 0.3) * P.S, (y - 0.3) * P.S, (x + 0.3) * P.S, (y + 0.3) * P.S), fill=B.ramp(IRON, 0.3))


def lid(d, far, left, near, right, wood, seed, tone=0.68):
    """The lid: boards running from the left edge to the right, two cleats
    across them, the near edges showing the boards' thickness."""
    rnd = random.Random(seed)
    # Thickness along its two near edges.
    d.polygon(scaled([left, near, down(near, 1.1), down(left, 1.1)]), fill=B.ramp(wood, tone - 0.15))
    d.polygon(scaled([near, right, down(right, 1.1), down(near, 1.1)]), fill=B.ramp(wood, tone - 0.35))
    d.polygon(scaled([far, left, near, right]), fill=B.ramp(wood, tone - 0.3))
    n = 4
    for k in range(n):
        t0, t1 = (k + 0.12) / n, (k + 0.88) / n
        # A board from the far-left edge to the near-right edge.
        p0, p1 = lerp(far, left, t0), lerp(far, left, t1)
        q0, q1 = lerp(right, near, t0), lerp(right, near, t1)
        bt = tone + rnd.uniform(-0.08, 0.06)
        d.polygon(scaled([p0, q0, q1, p1]), fill=B.ramp(wood, bt))
        d.line(scaled([p0, q0]), fill=B.ramp(wood, bt + 0.14), width=max(1, int(0.25 * P.S)))
    for t in (0.2, 0.8):
        a, b = lerp(far, right, t), lerp(left, near, t)
        d.line(scaled([a, b]), fill=B.ramp(wood, tone - 0.05), width=int(1.1 * P.S))
        d.line(scaled([lerp(a, b, 0.0), lerp(a, b, 1.0)]), fill=B.ramp(wood, tone + 0.15), width=max(1, int(0.3 * P.S)))


def open_top(d, wood, seed):
    """The open box seen from above: the walls' top edges round a dark
    inside, straw heaped in it."""
    rnd = random.Random(seed)
    d.polygon(scaled([FAR, LEFT, NEAR, RIGHT]), fill=B.ramp(wood, 0.55))
    inset = 0.18
    c = ((FAR[0] + NEAR[0]) / 2, (FAR[1] + NEAR[1]) / 2)
    inner = [lerp(p, c, inset) for p in (FAR, LEFT, NEAR, RIGHT)]
    d.polygon(scaled(inner), fill=B.ramp(DARK, 0.5))
    # The far inside walls catch a little light.
    d.polygon(scaled([inner[0], inner[1], lerp(inner[1], c, 0.25), lerp(inner[0], c, 0.25)]), fill=B.ramp(wood, 0.25))
    d.polygon(scaled([inner[0], inner[3], lerp(inner[3], c, 0.25), lerp(inner[0], c, 0.25)]), fill=B.ramp(wood, 0.15))
    # Straw packed in it: short strokes over most of the opening, the far
    # part left dark (the walls' shadow).
    for _ in range(70):
        u, v = rnd.uniform(0.1, 0.9), rnd.uniform(0.25, 0.95)
        p = lerp(lerp(inner[1], inner[2], v), lerp(inner[0], inner[3], v), u)
        a = rnd.uniform(-0.6, 0.6)
        L = rnd.uniform(1.0, 2.2)
        d.line(scaled([p, (p[0] + L * math.cos(a), p[1] + L * math.sin(a) * 0.5)]),
               fill=B.ramp(STRAW, rnd.uniform(0.35, 0.99)), width=max(1, int(0.4 * P.S)))


def crate_shadow(sd, loose):
    """The box's shadow on the ground, down and to the right of its two near
    bottom edges; the loose lid's falls on the ground behind."""
    shape = [down(LEFT), down(NEAR), down(RIGHT), (down(RIGHT)[0] + 3.0, down(RIGHT)[1] + 1.2),
             (down(NEAR)[0] + 2.4, down(NEAR)[1] + 1.4)]
    sd.polygon(scaled(shape), fill=255)


def paint_crate(wood, loose, seed):
    P.use_frame(40, 40, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    shade = Image.new("L", (P.W, P.H), 0)
    sd = ImageDraw.Draw(shade)
    crate_shadow(sd, loose)
    if loose:
        # The open box, then the lid slid back up and to the right lying on
        # its rim over part of the opening. The near faces are drawn after:
        # they hang below the rim, so they cover only the lid's far overhang
        # behind the box, never the part resting on it.
        open_top(d, wood, seed + 5)
        dx, dy = LID_SLIDE
        mv = lambda p: (p[0] + dx, p[1] + dy)
        lid(d, mv(FAR), mv(LEFT), mv(NEAR), mv(RIGHT), wood, seed + 9, tone=0.64)
    boarded_face(d, LEFT, NEAR, 0.62, wood, seed + 1)
    boarded_face(d, NEAR, RIGHT, 0.34, wood, seed + 2)
    if not loose:
        lid(d, FAR, LEFT, NEAR, RIGHT, wood, seed + 3)
    return F.shrink_shaded(lay, shade, palette(wood))


# ---------------------------------------------------------------- notice board

# Each variant's notice count, by the content-capacity-N tag on its state.
BOARD_NOTICES = [5, 3, 2, 0, 4]
# Where notices go, in pinning order, as (x, y, w, h, tilt) in pack px, and what
# each is: how yellow the paper has gone (0..1) and what marks it out.
NOTICE_SLOTS = [(12.2, 19.6, 8.8, 11.4, -0.07), (28.6, 20.4, 6.8, 8.4, 0.13), (21.0, 30.6, 9.2, 9.0, 0.05),
                (10.4, 33.0, 7.0, 7.8, 0.2), (31.4, 30.8, 6.6, 10.4, -0.11)]
NOTICE_KINDS = [(0.15, "seal"), (0.8, "torn"), (0.0, "woodcut"), (0.5, "loose"), (0.95, "long")]
# The paper, from fresh to years old, and a red wax seal.
AGED = ["5e4c30", "8a7248", "ae9460", "c8b07a", "dcc894"]
WAX = ["5a1a14", "8e2c20", "b4483a"]
BOARD_PALETTE_EXTRA = AGED + WAX


def paper(age, tone):
    """A sheet's colour: PAPER when fresh, toward AGED as it yellows."""
    return B.mix(B.ramp(PAPER, tone), B.ramp(AGED, tone), min(1.0, age))


def notice(d, rnd, x, y, w, h, tilt, age, kind):
    """A paper notice nailed up: a sheet tilted a little, its shadow on the
    board, writing, a nail. Each kind is its own: a proclamation under a wax
    seal, a torn and yellowed one, a woodcut broadside, one hanging from a
    single nail, a long list curling at the foot."""
    S = P.S
    cx, cy = x + w / 2, y + (0.6 if kind == "loose" else h / 2)

    def rot(px, py):
        dx, dy = px - cx, py - cy
        return (cx + dx * math.cos(tilt) - dy * math.sin(tilt), cy + dx * math.sin(tilt) + dy * math.cos(tilt))

    edge = [(x, y), (x + w, y), (x + w, y + h), (x, y + h)]
    if kind == "torn":
        edge = [(x, y), (x + w, y), (x + w, y + h * 0.6), (x + w * 0.7, y + h * 0.72), (x + w * 0.62, y + h), (x, y + h * 0.94)]
    sheet = [rot(*q) for q in edge]
    d.polygon(scaled([(px + 0.7, py + 0.8) for px, py in sheet]), fill=B.ramp(WOOD, 0.1))
    d.polygon(scaled(sheet), fill=paper(age, 0.74 + rnd.uniform(-0.06, 0.06)))
    if age > 0.4:       # damp has stained its edges
        d.polygon(scaled([rot(x, y + h * 0.7), rot(x + w * 0.35, y + h * 0.8), rot(x + w * 0.25, y + h * 0.96), rot(x, y + h * 0.95)]), fill=paper(1.0, 0.42))
    if kind != "torn":  # a curled lower corner
        c = min(w, h) * (0.34 if kind == "long" else 0.22)
        d.polygon(scaled([rot(x + w, y + h), rot(x + w - c, y + h), rot(x + w, y + h - c)]), fill=paper(age, 0.3))
        d.line(scaled([rot(x + w - c, y + h), rot(x + w, y + h - c)]), fill=paper(age, 0.98), width=max(1, int(0.4 * S)))

    def text(y0, y1, gap=1.55):
        ly = y0
        while ly < y1:
            lw = (w - 2.2) * rnd.uniform(0.5, 0.95)
            d.line(scaled([rot(x + 1.1, ly), rot(x + 1.1 + lw, ly)]), fill=B.ramp(INK, 0.75), width=max(1, int(0.35 * S)))
            ly += gap

    if kind != "woodcut":
        d.line(scaled([rot(x + w * 0.22, y + 1.9), rot(x + w * 0.78, y + 1.9)]), fill=B.ramp(INK, 0.15), width=max(1, int(0.75 * S)))
    if kind == "woodcut":
        # A picture of a ship over two lines of words.
        x0, x1, keel = x + 2.0, x + w - 2.0, y + 6.6
        d.polygon(scaled([rot(x0, keel - 1.3), rot(x1, keel - 1.3), rot(x1 - 1.1, keel), rot(x0 + 1.1, keel)]), fill=B.ramp(INK, 0.1))
        mx = (x0 + x1) / 2 + 0.2
        d.polygon(scaled([rot(mx, keel - 4.4), rot(mx + 2.2, keel - 1.9), rot(mx, keel - 1.9)]), fill=B.ramp(INK, 0.1))
        d.polygon(scaled([rot(mx - 0.6, keel - 3.8), rot(mx - 0.6, keel - 1.9), rot(mx - 2.0, keel - 1.9)]), fill=B.ramp(INK, 0.3))
        text(y + 7.9, y + h - 0.6, 1.5)
    elif kind == "seal":
        text(y + 3.6, y + h - 3.0)
        q = rot(x + w * 0.3, y + h - 1.6)
        d.ellipse(((q[0] - 1.25) * S, (q[1] - 1.25) * S, (q[0] + 1.25) * S, (q[1] + 1.25) * S), fill=B.ramp(WAX, 0.5))
        d.ellipse(((q[0] - 0.8) * S, (q[1] - 0.9) * S, (q[0] + 0.1) * S, (q[1] - 0.1) * S), fill=B.ramp(WAX, 0.99))
    else:
        text(y + 3.5, y + h * (0.7 if kind == "torn" else 0.88))
    for nx in ((cx,) if kind in ("loose", "woodcut", "torn") else (x + 0.9, x + w - 0.9)):
        nail(d, *rot(nx, y + 0.7))


def nail(d, x, y):
    d.ellipse(((x - 0.45) * P.S, (y - 0.45) * P.S, (x + 0.45) * P.S, (y + 0.45) * P.S), fill=B.ramp(IRON, 0.15))
    d.rectangle(((x - 0.3) * P.S, (y - 0.4) * P.S, x * P.S, (y - 0.1) * P.S), fill=B.ramp(IRON, 0.95))


def hood(d, rnd, x0, x1, ridge, eave):
    """The board's little roof: hand-split shingles, none quite in line, on a
    ridge that has sagged, a few slipped or newer, moss at the damp end."""
    S = P.S

    def at(s_, t, up=0.0):
        sag = 1.1 * math.sin(math.pi * s_) + 0.5 * s_
        return x0 + (x1 - x0) * s_, ridge + (eave - ridge) * t + sag * (1 - 0.35 * t) - up

    def quad(s0, s1, t0, t1, fill):
        d.polygon(scaled([at(s0, t0), at(s1, t0), at(s1, t1), at(s0, t1)]), fill=fill)

    n = 24
    top = [at(k / n, 0, 3.8) for k in range(n + 1)]
    d.polygon(scaled(top + [at(k / n, 0) for k in range(n, -1, -1)]), fill=B.ramp(SHINGLE, 0.28))
    d.line(scaled([at(k / n, 0, 1.9 + 0.2 * math.sin(k)) for k in range(n + 1)]), fill=B.ramp(SHINGLE, 0.14), width=max(1, int(0.4 * S)))
    d.polygon(scaled([at(k / n, 0.05) for k in range(n + 1)] + [at(k / n, 0.97) for k in range(n, -1, -1)]), fill=B.ramp(SHINGLE, 0.08))
    rows = 3
    for r in range(rows):
        t0, t1 = 0.05 + r / rows * 0.92, 0.05 + (r + 1) / rows * 0.92
        s_ = -0.03 * (r % 2)
        while s_ < 1.0:
            w = rnd.uniform(0.055, 0.085)
            a, b = max(0.0, s_), min(1.0, s_ + w)
            if b - a > 0.015:
                slip = rnd.uniform(-0.015, 0.03) + (0.09 if rnd.random() < 0.04 else 0.0)
                tone = 0.52 + 0.06 * r / rows + rnd.uniform(-0.06, 0.06) + (0.2 if rnd.random() < 0.04 else 0.0)
                quad(a, b, t0, t1 + slip, B.ramp(SHINGLE, tone))
                d.line(scaled([at(a, t0 + 0.03), at(a, t1 + slip)]), fill=B.ramp(SHINGLE, 0.2), width=max(1, int(0.45 * S)))
            s_ += w
        # Each course's butt edge shades the one under it.
        d.line(scaled([at(k / n, t1 + 0.02) for k in range(n + 1)]), fill=B.ramp(SHINGLE, 0.06), width=max(1, int(0.7 * S)))
    for _ in range(3):      # moss
        cs, ct = abs(rnd.gauss(0.03, 0.08)), rnd.uniform(0.25, 0.7)
        for _ in range(4):
            x, y = at(min(0.3, cs + abs(rnd.gauss(0, 0.02))), ct + rnd.gauss(0, 0.08))
            r = rnd.uniform(0.6, 1.1)
            d.ellipse(((x - r) * S, (y - r * 0.6) * S, (x + r) * S, (y + r * 0.6) * S), fill=B.ramp(MOSS, rnd.uniform(0.0, 0.45)))
    d.line(scaled([at(k / n, 0, 0.2) for k in range(n + 1)]), fill=B.ramp(WOOD, 0.5), width=max(1, int(1.4 * S)))
    d.line(scaled([at(k / n, 0, 0.7) for k in range(n + 1)]), fill=B.ramp(WOOD, 0.8), width=max(1, int(0.4 * S)))


MOSS = ["2e3a1a", "46561f", "66782e"]


def hewn(d, x, top, base, w, lean, seed):
    """A hewn post, x its foot, leaning `lean` px at the top: wavering sides, a
    lit left face, checks in the wood, a damp foot."""
    S, rnd, n = P.S, random.Random(seed), 9
    sides = []
    for k in range(n + 1):
        t = k / n
        cx = x + lean * t
        sides.append((cx - w / 2 + rnd.uniform(-0.1, 0.3), cx + w / 2 - rnd.uniform(-0.1, 0.3), base + (top - base) * t))

    def strip(a, b, col, k0=0, k1=n + 1):
        part = sides[k0:k1]
        d.polygon(scaled([(l + (r - l) * a, y) for l, r, y in part] + [(l + (r - l) * b, y) for l, r, y in reversed(part)]), fill=col)
    strip(0.0, 1.0, B.ramp(WOOD, 0.3))
    strip(0.0, 0.66, B.ramp(WOOD, 0.5))
    strip(0.0, 0.28, B.ramp(WOOD, 0.75))
    for _ in range(4):
        t, a = rnd.uniform(0.1, 0.8), rnd.uniform(0.25, 0.8)
        gx, gy = x + lean * t - w / 2 + w * a, base + (top - base) * t
        d.line(scaled([(gx, gy), (gx + rnd.uniform(-0.2, 0.2), gy - rnd.uniform(2, 5))]), fill=B.ramp(WOOD, 0.15), width=max(1, int(0.35 * S)))
    strip(0.0, 1.0, B.ramp(WOOD, 0.24), 0, 2)


def weeds(d, rnd, x, base):
    """A little dull grass grown up round a post's foot (dull, so it suits any
    season)."""
    for _ in range(7):
        fx = x + rnd.uniform(-2.8, 2.8)
        tip = (fx + rnd.uniform(-1.2, 1.2), base - rnd.uniform(1.2, 3.4))
        d.line(scaled([(fx, base + 0.5), tip]), fill=B.ramp(MOSS, rnd.uniform(0.2, 0.95)), width=max(1, int(0.5 * P.S)))


def paint_board(count, seed=621):
    """The notice board with count notices nailed to it. The board itself is the
    same in every variant, so only the notices change when the crier posts."""
    P.use_frame(48, 64, density=DENSITY)
    S = P.S
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    shade = Image.new("L", (P.W, P.H), 0)
    sd = ImageDraw.Draw(shade)
    rnd = random.Random(seed)
    base = 0.85 * 64
    lx, rx = 7.0, 41.0
    for x in (lx, rx):
        sd.polygon(scaled([(x - 1.3, base), (x + 1.3, base), (x + 4.0, base + 1.6), (x + 1.8, base + 1.8)]), fill=255)
    sd.polygon(scaled([(lx, base - 0.2), (rx, base - 0.2), (rx + 3.0, base + 1.4), (lx + 3.0, base + 1.4)]), fill=255)
    # The board: planks of uneven width and length, one newer than the rest.
    bx0, bx1, by0, by1 = lx + 1.0, rx - 1.0, 16.0, 44.6
    d.rectangle((bx0 * S, by0 * S, bx1 * S, (by1 - 0.8) * S), fill=B.ramp(WOOD, 0.14))
    widths = [rnd.uniform(0.65, 1.4) for _ in range(7)]
    x = bx0
    for k, share in enumerate(widths):
        x1 = x + (bx1 - bx0) * share / sum(widths)
        t = 0.5 + rnd.uniform(-0.05, 0.09) + (0.18 if k == 4 else 0.0)
        end = by1 + rnd.uniform(-0.6, 1.1)
        skew = rnd.uniform(-0.2, 0.2)
        d.polygon(scaled([(x + 0.2, by0), (x1 - 0.15, by0), (x1 - 0.15 + skew, end + rnd.uniform(-0.3, 0.3)), (x + 0.2 + skew, end)]), fill=B.ramp(WOOD, t))
        d.line(scaled([(x + 0.4, by0), (x + 0.4 + skew, end)]), fill=B.ramp(WOOD, t + 0.15), width=max(1, int(0.4 * S)))
        for _ in range(3):
            gx, gy = rnd.uniform(x + 0.8, x1 - 0.6), rnd.uniform(by0 + 2, by1 - 5)
            d.line(scaled([(gx, gy), (gx + rnd.uniform(-0.2, 0.2), min(end - 1.0, gy + rnd.uniform(2, 5)))]), fill=B.ramp(WOOD, t - 0.2), width=max(1, int(0.35 * S)))
        x = x1
    # What years of notices left: pale patches where the paper kept the weather
    # off, old nail holes, scraps still under their nails.
    for px, py, w, h in ((13.6, 21.6, 5.4, 7.0), (29.8, 32.2, 5.0, 6.4)):
        d.rectangle((px * S, py * S, (px + w) * S, (py + h) * S), fill=B.ramp(WOOD, 0.58))
        for k in range(1, 3):
            d.line(scaled([(px + w * k / 3, py), (px + w * k / 3, py + h)]), fill=B.ramp(WOOD, 0.5), width=max(1, int(0.4 * S)))
    for _ in range(12):
        hx, hy = rnd.uniform(bx0 + 1, bx1 - 1), rnd.uniform(by0 + 2.5, by1 - 3)
        d.rectangle(((hx - 0.25) * S, (hy - 0.25) * S, (hx + 0.25) * S, (hy + 0.25) * S), fill=B.ramp(WOOD, 0.05))
    for px, py in ((24.6, 21.2), (17.2, 41.2)):
        d.polygon(scaled([(px - 0.9, py - 0.3), (px + 0.8, py - 0.4), (px + 0.3, py + 1.1), (px - 0.6, py + 0.9)]), fill=paper(0.9, 0.62))
        nail(d, px, py)
    for y, drop in ((by0 + 0.4, 0.4), (by1 - 2.4, -0.5)):
        d.polygon(scaled([(bx0 - 0.6, y), (bx1 + 0.6, y + drop), (bx1 + 0.6, y + drop + 1.7), (bx0 - 0.6, y + 1.7)]), fill=B.ramp(WOOD, 0.38))
        d.line(scaled([(bx0 - 0.6, y + 0.2), (bx1 + 0.6, y + drop + 0.2)]), fill=B.ramp(WOOD, 0.72), width=max(1, int(0.5 * S)))
    hewn(d, lx, 12.0, base, 3.2, 0.5, 31)
    hewn(d, rx, 12.0, base, 3.0, -0.2, 32)
    for k in range(count):
        notice(d, random.Random(seed + 40 + k), *NOTICE_SLOTS[k], *NOTICE_KINDS[k])
    hood(d, random.Random(seed + 9), 2.0, 46.0, 7.6, 15.4)
    weeds(d, rnd, lx, base)
    weeds(d, rnd, rx, base)
    return F.shrink_shaded(lay, shade, palette(OAK) + BOARD_PALETTE_EXTRA + MOSS)


# ---------------------------------------------------------------- sheets

def row(frames):
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for i, f in enumerate(frames):
        sheet.paste(f, (i * fw, 0))
    return sheet


SHEETS = {
    "crate-dark": lambda: row([paint_crate(OAK, False, 601), paint_crate(OAK, True, 601)]),
    "crate-light": lambda: row([paint_crate(PINE, False, 611), paint_crate(PINE, True, 611)]),
    "notice-board": lambda: row([paint_board(n) for n in BOARD_NOTICES]),
}
FRAMES = {"crate-dark": (80, 80), "crate-light": (80, 80), "notice-board": (96, 128)}


MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-968g-painted-crates_up.sql")
BOARD_ID = "df06e1c7-3912-4846-b828-6c0435af8c01"


def board_count_problems(path=MIGRATION):
    """Each notice-board frame's notice count (BOARD_NOTICES) against the
    capacity tag of the state the migration points at that frame: the
    state's src_x / 96 is its frame, its content-capacity-N tag (none: 0)
    the notices it holds. A reordered list, or a migration edit, that puts a
    frame with the wrong count under a state shows here."""
    import re
    sql = open(path, encoding="utf-8").read()
    fw = FRAMES["notice-board"][0]
    problems = []
    rows = re.findall(r"'%s', '(variant-\d)', 'res://assets/trees/notice-board.png', (\d+), 0, 96, 128" % BOARD_ID, sql)
    tags = re.findall(r"'%s'::uuid, '(variant-\d)', 'content-capacity-(\d+)'" % BOARD_ID, sql)
    # One rect per state and at most one capacity tag per state: a duplicate
    # would otherwise be silently overwritten below.
    for kind, keys in (("rect", [r[0] for r in rows]), ("capacity tag", [t[0] for t in tags])):
        dups = sorted({k for k in keys if keys.count(k) > 1})
        if dups:
            problems.append("more than one %s for %s" % (kind, ", ".join(dups)))
    frame_of = {}
    for state, src_x in rows:
        frame, off = divmod(int(src_x), fw)
        if off:
            problems.append("%s src_x %s is not on a frame boundary (frames are %d wide)" % (state, src_x, fw))
        frame_of[state] = frame
    capacity = {state: int(n) for state, n in tags}
    if len(frame_of) != len(BOARD_NOTICES) or sorted(frame_of.values()) != list(range(len(BOARD_NOTICES))):
        problems.append("the migration's notice-board states do not cover the %d frames once each: %s"
                        % (len(BOARD_NOTICES), frame_of))
    for state, frame in sorted(frame_of.items()):
        if frame < len(BOARD_NOTICES) and BOARD_NOTICES[frame] != capacity.get(state, 0):
            problems.append("%s draws frame %d with %d notices but its tag says %d"
                            % (state, frame, BOARD_NOTICES[frame], capacity.get(state, 0)))
    return problems


def check(out_dir):
    """Each sheet is exactly what this script paints now, a row of frames of
    its size, and no frame has art on its outer rows or columns; and each
    notice-board frame shows as many notices as the capacity tag of the
    state the migration points at it (board_count_problems)."""
    ok = True
    for problem in board_count_problems():
        print(problem)
        ok = False
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun crates.py)" % name)
            ok = False
            continue
        fw, fh = FRAMES[name]
        if sheet.height != fh or sheet.width % fw:
            print("%s: sheet %dx%d is not a row of %dx%d frames" % (name, sheet.width, sheet.height, fw, fh))
            ok = False
            continue
        for i in range(sheet.width // fw):
            if any(F.edges_touched(sheet.crop((i * fw, 0, (i + 1) * fw, fh)))):
                print("%s frame %d: art on the frame edge" % (name, i))
                ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's crates and notice board.")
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
