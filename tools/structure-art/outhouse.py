"""Paints salem's outhouse (LLM-968): Outhouse 1. Every pixel is drawn here,
no pack art.

    python tools/structure-art/outhouse.py
    python tools/structure-art/outhouse.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/outhouse.py --check     # margins, sizes, a fresh paint

Writes client/assets/structures/outhouse.png, one 64x128 frame (32x64 pack px
drawn at density 2, shown at render_scale 1), and outhouse-door.png, the door
swinging open (DOOR_STEPS), which client/scripts/outhouse_door.gd draws over it
while a player goes in or comes out.

A "necessary house" of the 1690s that nobody looks after (Jeff, 2026-12-04:
"it looks too nice"): it leans, and a pole on its low side keeps it up. Uneven
boards with the dark between them, rotted off at the foot; a door that has
dropped on its leather hinges, with a board split away; a sagging roof with a
board gone, one slipped and one weighed down with a stone; moss, damp, weeds.
Nothing is ruled straight. No crescent moon (a much later custom).
"""

import argparse
import math
import os
import random
import re
import sys

from PIL import Image, ImageDraw

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "landscape-art"))

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P
import fences as F

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
DENSITY = 2

# Grey, long-weathered boards, colder than the fences'.
WOOD = ["1e1b17", "332e28", "4a443b", "625a4e", "7c7365", "948b7b", "aca392"]
NEWER = ["4a3a26", "6a5436", "8a7048", "a68a5c"]      # the one board that was ever replaced
ROOF = ["1f1d1a", "35312b", "4b463e", "625c52", "7a7367", "938b7d"]
MOSS = ["26331a", "3a4c22", "53682e", "6f853e"]
DAMP = ["22241a", "32352a", "454838"]
LEATHER = ["2e1e14", "4a3222", "684a32"]
STONE = ["3c3c3a", "5e5e5a", "84847c", "a6a69c"]
PALETTE = WOOD + NEWER + ROOF + MOSS + DAMP + LEATHER + STONE

FRAME = (32, 64)

# The front face and the side, frame px, before the lean.
FX0, FX1 = 2.2, 22.4          # the front wall's left and right
DEPTH = (4.0, -4.2)           # the side wall, from front to back
BASE = 60.5                   # the front's foot, room under it for the cast shadow
TOP_L, TOP_R = 19.0, 14.6     # the front wall's top, left and right (the shed roof's slope)
LEAN = 2.3                    # how far the top has gone over to the right
DOOR = (5.5, 19.2, 28.0)      # the doorway's left, right and top

# The door's sheet: its frame reaches further left and lower than the house's,
# for the open door.
DOOR_FRAME = (40, 68)
DOOR_SHIFT = 8                # pack px from the door frame's left to the house frame's
DOOR_TOP = 21                 # the rows above this are left to the house's own picture
DOOR_STEPS = (34, 60, 100)    # degrees open, outward, hung on the left


_shift = 0.0


def w(x, y):
    """A point on the house, leaning."""
    return (x + _shift + LEAN * (BASE - y) / (BASE - TOP_R), y)


def sc(pts, lean=True):
    return [((w(*p) if lean else (p[0] + _shift, p[1]))[0] * P.S, p[1] * P.S) for p in pts]


def width(v):
    return max(1, int(v * P.S))


def top_at(x):
    """The front wall's top at x: the roof line rising to the right."""
    return TOP_L + (TOP_R - TOP_L) * (x - FX0) / (FX1 - FX0)


def ragged(x0, x1, y, rnd, deep=1.6, n=4):
    """A rotted-off board end from x1 back to x0, around y."""
    return [(x1 + (x0 - x1) * k / n, y - rnd.uniform(0, deep)) for k in range(n + 1)]


def board(d, rnd, x0, x1, y0, y1, tone, pal=WOOD, rot=1.6, grain=2):
    """One upright board, a little askew, its foot rotted."""
    a, b = rnd.uniform(-0.25, 0.25), rnd.uniform(-0.25, 0.25)
    d.polygon(sc([(x0 + a, y0), (x1 + b, y0 + rnd.uniform(-0.3, 0.5))] + ragged(x0, x1, y1, rnd, rot)), fill=B.ramp(pal, tone))
    d.line(sc([(x0 + a + 0.25, y0 + 0.4), (x0 + 0.25, y1 - rot)]), fill=B.ramp(pal, tone + 0.17), width=width(0.4))
    for _ in range(grain):
        gx, gy = rnd.uniform(x0 + 0.6, x1 - 0.3), rnd.uniform(y0 + 1, max(y0 + 2, y1 - 10))
        d.line(sc([(gx, gy), (gx + rnd.uniform(-0.2, 0.2), min(y1 - 2, gy + rnd.uniform(3, 9)))]),
               fill=B.ramp(pal, tone - 0.2), width=width(0.28))


def nail(d, x, y):
    d.ellipse(sc([(x - 0.3, y - 0.3), (x + 0.3, y + 0.3)]), fill=B.ramp(WOOD, 0.0))


def house(d, rnd):
    """The side wall and the front around the doorway (the doorway itself is
    cut out afterwards when the door stands open)."""
    dx0, dx1, dy0 = DOOR
    # The side wall, in shade, with a gap you could put a hand through.
    x1, y1 = FX1 + DEPTH[0], DEPTH[1]
    side = [(FX1, top_at(FX1)), (x1, top_at(FX1) + y1), (x1, BASE + y1), (FX1, BASE)]
    d.polygon(sc(side), fill=B.ramp(WOOD, 0.05))
    cuts = [0.0, 0.28, 0.66, 1.0]
    for k in range(3):
        a, b = cuts[k] + 0.04, cuts[k + 1] - (0.05 if k < 2 else 0.0)
        foot = (0.4, 2.8, 0.2)[k]
        head = (0.0, 0.6, 2.4)[k]
        q = [(FX1 + DEPTH[0] * a, top_at(FX1) + y1 * a + head), (FX1 + DEPTH[0] * b, top_at(FX1) + y1 * b + head),
             (FX1 + DEPTH[0] * b, BASE + y1 * b - foot), (FX1 + DEPTH[0] * a, BASE + y1 * a - foot - 0.8)]
        d.polygon(sc(q), fill=B.ramp(WOOD, (0.36, 0.27, 0.4)[k]))
    # The front: dark behind, then boards of every width.
    d.polygon(sc([(FX0, top_at(FX0)), (FX1, top_at(FX1)), (FX1, BASE - 1), (FX0, BASE - 1)]), fill=B.ramp(WOOD, 0.03))
    for x0, xb, foot, tone in ((FX0, 5.0, BASE - 0.2, 0.62), (19.8, FX1, BASE, 0.5)):
        board(d, rnd, x0, xb, top_at(x0) - 0.2, foot, tone, rot=2.4, grain=3)
    for x0, xb, foot, tone in ((5.3, 8.4, dy0 - 0.4, 0.5), (8.8, 11.1, dy0 - 1.6, 0.6), (11.6, 15.5, dy0 - 0.2, 0.46),
                               (15.9, 19.5, dy0 - 1.0, 0.56)):
        board(d, rnd, x0, xb, top_at(x0) - 0.2, foot, tone, rot=0.8, grain=1)
    # The jambs' worn edges, pale against the doorway.
    d.line(sc([(dx0 - 0.5, dy0), (dx0 - 0.5, BASE - 4)]), fill=B.ramp(WOOD, 0.86), width=width(0.5))
    d.line(sc([(dx1 + 0.6, dy0), (dx1 + 0.6, BASE - 4)]), fill=B.ramp(WOOD, 0.76), width=width(0.5))
    # The lintel, split, one end dropped.
    d.polygon(sc([(FX0 + 0.8, dy0 - 1.9), (FX1 - 0.8, dy0 - 2.9), (FX1 - 0.4, dy0 - 0.8), (FX0 + 1.1, dy0 + 0.3)]), fill=B.ramp(WOOD, 0.66))
    d.line(sc([(FX0 + 0.8, dy0 - 1.8), (FX1 - 0.8, dy0 - 2.8)]), fill=B.ramp(WOOD, 0.92), width=width(0.45))
    d.line(sc([(FX0 + 1.1, dy0 + 0.3), (FX1 - 0.4, dy0 - 0.8)]), fill=B.ramp(WOOD, 0.08), width=width(0.5))
    nail(d, FX0 + 2.0, dy0 - 0.8)
    nail(d, FX1 - 1.6, dy0 - 1.8)
    # A board nailed over a hole, crooked: the newest thing on the place.
    d.polygon(sc([(13.3, 19.4), (21.4, 21.6), (20.9, 24.2), (12.9, 21.9)]), fill=B.ramp(NEWER, 0.55))
    d.line(sc([(13.3, 19.4), (21.4, 21.6)]), fill=B.ramp(NEWER, 0.98), width=width(0.4))
    d.line(sc([(12.9, 21.9), (20.9, 24.2)]), fill=B.ramp(WOOD, 0.05), width=width(0.5))
    nail(d, 14.1, 20.8)
    nail(d, 20.2, 22.7)


def leaf(d, rnd, angle=0):
    """The door, `angle` degrees open toward us on its left edge. It has
    dropped at the latch side, and a plank has split away at the foot."""
    dx0, dx1, dy0 = DOOR
    turn = math.radians(angle)
    # A point u px from the hinge, v down the door (0 top, 1 foot).
    toward = (-DEPTH[0] / 14.0, -DEPTH[1] / 14.0)
    sag = 1.1

    def at(u, y):
        reach = math.sin(turn) * u
        return (dx0 + 0.6 + math.cos(turn) * u + toward[0] * reach * 0.8, y + toward[1] * reach + sag * u / 13.2)

    inner = angle > 78      # past edge-on we see the inside of it
    wide = dx1 - dx0 - 1.1
    top, foot = dy0 + 0.3, BASE - 1.5
    cuts = [0.0, 0.23, 0.55, 0.74, 1.0]
    dark = 0.2 if inner else 0.07 * math.sin(turn)
    if angle:
        d.polygon(sc([at(0, top), at(wide, top), at(wide, foot), at(0, foot)]), fill=B.ramp(WOOD, 0.05))
    for k in range(4):
        u0, u1 = wide * cuts[k] + 0.22, wide * cuts[k + 1] - 0.22
        head, end = (0.0, 0.9, -0.4, 0.3)[k], (0.3, 0.0, 7.4, 1.4)[k]
        tone = (0.6, 0.72, 0.56, 0.67)[k] - dark
        teeth = [at(u1 + (u0 - u1) * j / 4, foot - end - rnd.uniform(0, 1.8)) for j in range(5)]
        d.polygon(sc([at(u0, top + head), at(u1, top + head + 0.3)] + teeth), fill=B.ramp(WOOD, tone))
        d.line(sc([at(u0 + 0.2, top + head), at(u0 + 0.2, foot - end - 1.8)]), fill=B.ramp(WOOD, tone + 0.16), width=width(0.4))
        for _ in range(2):
            gu, gy = rnd.uniform(u0 + 0.5, u1 - 0.2), rnd.uniform(top + 8, foot - 16)
            d.line(sc([at(gu, gy), at(gu, gy + rnd.uniform(3, 8))]), fill=B.ramp(WOOD, tone - 0.2), width=width(0.28))
    # The two ledges, crooked; a rough hole for air.
    for y, tilt in ((top + 8.6, 0.9), (foot - 9.6, -0.8)):
        q = [at(0.4, y), at(wide - 0.4, y + tilt), at(wide - 0.7, y + tilt + 2.2), at(0.6, y + 2.3)]
        d.polygon(sc(q), fill=B.ramp(WOOD, 0.68 - dark))
        d.line(sc(q[:2]), fill=B.ramp(WOOD, 0.95 - dark), width=width(0.4))
        d.line(sc([q[3], q[2]]), fill=B.ramp(WOOD, 0.06), width=width(0.5))
    cu, cy = wide * 0.42, top + 4.4
    d.polygon(sc([at(cu - 1.5, cy + 0.3), at(cu + 0.2, cy - 1.9), at(cu + 1.6, cy - 0.2), at(cu + 0.1, cy + 1.8)]), fill=B.ramp(WOOD, 0.0))
    # Leather hinges, one torn; a loop of cord to pull it by.
    if not inner:
        d.polygon(sc([at(-1.3, top + 9.0), at(2.6, top + 9.3), at(2.6, top + 10.6), at(-1.3, top + 10.6)]), fill=B.ramp(LEATHER, 0.5))
        d.polygon(sc([at(-1.3, foot - 9.2), at(0.5, foot - 8.9), at(0.2, foot - 6.4), at(-1.2, foot - 7.2)]), fill=B.ramp(LEATHER, 0.35))
        u, y = wide - 2.2, (top + foot) / 2 - 1
        d.line(sc([at(u, y), at(u - 0.8, y + 3.2), at(u + 0.7, y + 3.4), at(u, y)]), fill=B.ramp(LEATHER, 0.95), width=width(0.7))


def roof(d, rnd):
    """Boards laid from the front edge back, over a sagging plate."""
    f0, f1 = (FX0 - 1.4, top_at(FX0) - 0.2), (FX1 + 0.4, top_at(FX1) + 0.5)
    dv = (DEPTH[0] - 0.2, DEPTH[1] - 1.4)

    def at(s_, t):
        sag = 1.1 * math.sin(math.pi * s_)
        return (f0[0] + (f1[0] - f0[0]) * s_ + dv[0] * t, f0[1] + (f1[1] - f0[1]) * s_ + dv[1] * t + sag)

    # The shade under the eave, the dark under the boards.
    d.line(sc([(at(k / 8, 0)[0], at(k / 8, 0)[1] + 2.0) for k in range(9)]), fill=B.ramp(WOOD, 0.06), width=width(1.2))
    d.polygon(sc([at(k / 8, 0.05) for k in range(9)] + [at(k / 8, 0.97) for k in range(8, -1, -1)]), fill=B.ramp(ROOF, 0.0))
    cuts = [0.0, 0.13, 0.31, 0.43, 0.6, 0.74, 0.88, 1.0]
    for k in range(7):
        s0, s1 = cuts[k] + 0.012, cuts[k + 1] - 0.012
        t0, t1 = (0.0, -0.16, 0.03, 0.55, -0.05, -0.28, 0.02)[k], (1.0, 0.94, 1.06, 1.0, 0.9, 0.8, 1.0)[k]
        tone = (0.62, 0.78, 0.5, 0.6, 0.72, 0.56, 0.82)[k]
        lip = [at(s0, t0), at(s1, t0 + 0.04)]
        d.polygon(sc(lip + [(x, y + 1.1) for x, y in reversed(lip)]), fill=B.ramp(ROOF, 0.28))
        d.polygon(sc(lip + [at(s1, t1), at(s0, t1 - 0.04)]), fill=B.ramp(ROOF, tone))
        d.line(sc(lip), fill=B.ramp(ROOF, tone + 0.2), width=width(0.4))
    # Moss on the low end, and a stone holding a board down.
    for _ in range(16):
        s_, t = min(0.42, abs(rnd.gauss(0.02, 0.15))), rnd.uniform(0.0, 0.9)
        x, y = at(s_, t)
        r = rnd.uniform(0.5, 1.0)
        d.ellipse(sc([(x - r, y - r * 0.6), (x + r, y + r * 0.6)]), fill=B.ramp(MOSS, rnd.uniform(0.1, 0.8)))
    x, y = at(0.66, 0.5)
    d.ellipse(sc([(x - 2.0, y - 1.5), (x + 2.0, y + 1.0)]), fill=B.ramp(STONE, 0.1))
    d.ellipse(sc([(x - 1.8, y - 1.7), (x + 1.4, y + 0.3)]), fill=B.ramp(STONE, 0.65))


def prop(d):
    """The pole that keeps it from going over."""
    a, b = (30.3, BASE - 1.6), (w(FX1 + DEPTH[0] - 0.6, 41.0)[0] - _shift, 41.0)
    mid = ((a[0] + b[0]) / 2 + 0.4, (a[1] + b[1]) / 2)
    d.line(sc([a, mid, b], False), fill=B.ramp(WOOD, 0.05), width=width(2.2), joint="curve")
    d.line(sc([a, mid, b], False), fill=B.ramp(NEWER, 0.7), width=width(1.3), joint="curve")


def damp(d, rnd):
    """Green damp creeping up from the ground, and weeds nobody pulls."""
    for _ in range(26):
        x = rnd.choice((rnd.uniform(FX0, 5.1), rnd.uniform(19.6, FX1), rnd.uniform(FX0, FX1)))
        y = BASE - 1.5 - abs(rnd.gauss(0, 3.0))
        if DOOR[0] < x < DOOR[1]:
            continue
        r = rnd.uniform(0.35, 0.8)
        d.ellipse(sc([(x - r, y - r * 1.5), (x + r, y + r * 1.5)]), fill=B.ramp(DAMP, rnd.uniform(0.0, 0.9)))
    for x0, n, tall in ((FX0 + 0.6, 6, 7.5), (FX1 + 1.0, 5, 5.5)):
        for _ in range(n):
            x = x0 + rnd.gauss(0, 1.1)
            tip = (x + rnd.uniform(-1.6, 1.6), BASE - rnd.uniform(2.0, tall))
            bend = ((x * 2 + tip[0]) / 3, (BASE + tip[1]) / 2)
            d.line(sc([(x, BASE + 0.2), bend, tip], False), fill=B.ramp(MOSS, rnd.uniform(0.1, 1.0)), width=width(0.42))


def doorway():
    """The doorway's outline."""
    dx0, dx1, dy0 = DOOR
    return [(dx0, dy0 + 0.1), (dx1, dy0 - 0.6), (dx1, BASE - 0.6), (dx0, BASE - 0.6)]


def inside(d):
    """What an open door shows: the dark, daylight between the back boards,
    and the seat."""
    dx0, dx1, dy0 = DOOR
    d.polygon(sc(doorway()), fill=B.ramp(WOOD, 0.0))
    for x, y0, y1 in ((8.3, 31.0, 43.0), (12.7, 30.0, 38.0), (16.5, 33.0, 44.0)):
        d.line(sc([(x, y0), (x, y1)]), fill=B.ramp(WOOD, 0.4), width=width(0.55))
    d.polygon(sc([(dx0, 46.2), (dx1, 46.2), (dx1, 49.6), (dx0, 49.6)]), fill=B.ramp(WOOD, 0.36))
    d.polygon(sc([(dx0, 49.6), (dx1, 49.6), (dx1, BASE - 4.5), (dx0, BASE - 4.5)]), fill=B.ramp(WOOD, 0.16))
    d.ellipse(sc([(9.9, 46.7), (14.9, 49.1)]), fill=B.ramp(WOOD, 0.0))
    d.polygon(sc([(dx0, BASE - 4.5), (dx1, BASE - 4.5), (dx1, BASE - 0.6), (dx0, BASE - 0.6)]), fill=B.ramp(WOOD, 0.22))


def canvas(frame, shift=0.0):
    global _shift
    P.use_frame(*frame, density=DENSITY)
    _shift = shift
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    return lay, ImageDraw.Draw(lay)


SEED = 751


def paint_outhouse():
    lay, d = canvas(FRAME)
    shade = Image.new("L", (P.W, P.H), 0)
    # A compact cast shadow at the foot, falling down and right, in ovals
    # strongest at the foot, so finish() can dither the outer edge.
    sd = ImageDraw.Draw(shade)
    for k, v in ((0.0, 110), (0.8, 170), (1.6, 255)):
        sd.ellipse(sc([(FX0 + 1.6 + k, BASE - 1.6 + k * 0.4), (30.6 - k, BASE + 2.0 - k * 0.6)], False), fill=v)
    prop(d)
    house(d, random.Random(SEED))
    d.polygon(sc(doorway()), fill=B.ramp(WOOD, 0.0))
    leaf(d, random.Random(SEED + 1))
    damp(d, random.Random(SEED + 2))
    roof(d, random.Random(SEED + 3))
    return finish(lay, shade)


def paint_door():
    """The door's sheet: the inside, then for each of DOOR_STEPS the front of
    the house with the doorway cut out of it and the door that far open. A
    player in the doorway is drawn between the two."""
    frames = []
    lay, d = canvas(DOOR_FRAME, DOOR_SHIFT)
    inside(d)
    frames.append(P.shrink(lay, PALETTE, 0.0))
    for angle in DOOR_STEPS:
        lay, d = canvas(DOOR_FRAME, DOOR_SHIFT)
        house(d, random.Random(SEED))
        d.polygon(sc(doorway()), fill=(0, 0, 0, 0))
        damp(d, random.Random(SEED + 2))
        roof(d, random.Random(SEED + 3))
        leaf(d, random.Random(SEED + 1), angle)
        frames.append(P.shrink(lay, PALETTE, 0.45))
    fw, fh = frames[0].size
    sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
    for k, frame in enumerate(frames):
        # Only the house's own pixels: no cast shadow, nothing under the roof's line.
        px = frame.load()
        for y in range(fh):
            for x in range(fw):
                if px[x, y][3] < 255 or (k and y < DOOR_TOP * DENSITY):
                    px[x, y] = (0, 0, 0, 0)
        sheet.paste(frame, (k * fw, 0))
    return sheet


def finish(lay, shade):
    """plants.shrink, then the cast shadow with a dithered outer edge: a
    frame pixel the art does not cover takes B.SHADOW where the shadow is
    strong, and every other one (a checker) where it is only partly in it."""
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


# One frame, the default state of the catalog asset.
OUTHOUSE_ID = "053ec0f2-79bd-4db6-a9df-fec642792244"   # Outhouse 1
LAYOUT = {"outhouse": (OUTHOUSE_ID, "default", paint_outhouse)}
SHEETS = {name: (lambda paint=paint: paint()) for name, (_, _, paint) in LAYOUT.items()}
FRAMES = {name: (FRAME[0] * DENSITY, FRAME[1] * DENSITY) for name in LAYOUT}
# The client draws this one by itself: it is in no catalog row.
SHEETS["outhouse-door"] = paint_door
FRAMES["outhouse-door"] = (DOOR_FRAME[0] * DENSITY * (1 + len(DOOR_STEPS)), DOOR_FRAME[1] * DENSITY)
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-968p-painted-outhouse_up.sql")
STATE_ROW = re.compile(r"\('([0-9a-f-]{36})', '([^']+)', '([^']+)', (\d+), (\d+), (\d+), (\d+), (\d+), ([\d.]+)\)")


def migration_states(path=MIGRATION):
    """The migration's llm968p_state rows, as ({(asset id, state): (sheet,
    src_x, src_y, src_w, src_h, frame_count, frame_rate)}, problems). The
    VALUES block (comments aside) must be exactly a comma-separated list of
    rows that parse, and no (asset, state) may appear twice."""
    text = open(path, encoding="utf-8").read()
    m = re.search(r"INSERT INTO llm968p_state VALUES(.*?);", text, re.S)
    if not m:
        return {}, ["the migration has no llm968p_state VALUES block"]
    body = re.sub(r"--[^\n]*", "", m.group(1))
    rows, problems = {}, []
    for r in STATE_ROW.finditer(body):
        key = (r.group(1), r.group(2))
        if key in rows:
            problems.append("migration state %s %s is written twice" % key)
        rows[key] = (r.group(3), int(r.group(4)), int(r.group(5)), int(r.group(6)), int(r.group(7)),
                     int(r.group(8)), float(r.group(9)))
    # The block must be exactly a comma-separated list of state rows: no
    # other text, and no stray, doubled or trailing comma (PostgreSQL would
    # reject one, but only when the migration runs).
    row = STATE_ROW.pattern
    if not re.fullmatch(r"\s*%s(?:\s*,\s*%s)*\s*" % (row, row), body):
        problems.append("migration llm968p_state VALUES is not a comma-separated list of state rows: %s"
                        % " ".join(body.split())[:120])
    return rows, problems


def migration_problems(path=MIGRATION):
    """The migration must point the state at the sheet's one frame, still
    (frame_count 1, frame_rate 0), and write no other state. The sheet is
    where that migration put it, under trees/; LLM-1257 moves it to
    structures/."""
    rows, out = migration_states(path)
    want = {(asset_id, state): ("res://assets/trees/%s.png" % name, 0, 0) + FRAMES[name] + (1, 0.0)
            for name, (asset_id, state, _) in LAYOUT.items()}
    for key in sorted(set(want) | set(rows)):
        if rows.get(key) != want.get(key):
            out.append("migration state %s %s is %s, the layout says %s" % (key[0], key[1], rows.get(key), want.get(key)))
    return out


def check(out_dir):
    """The sheet is exactly what this script paints now, one frame of its
    size, with no art on its outer rows or columns; and the migration points
    the state at it."""
    ok = True
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun outhouse.py)" % name)
            ok = False
            continue
        if sheet.size != FRAMES[name]:
            print("%s: sheet %dx%d is not %dx%d" % ((name,) + sheet.size + FRAMES[name]))
            ok = False
            continue
        # The door's sheet is several frames across.
        fw = FRAME[0] * DENSITY if name in LAYOUT else DOOR_FRAME[0] * DENSITY
        if any(any(F.edges_touched(sheet.crop((x, 0, x + fw, sheet.height)))) for x in range(0, sheet.width, fw)):
            print("%s: art on the frame edge" % name)
            ok = False
    for problem in migration_problems():
        print(problem)
        ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's outhouse.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of painting it")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, build in SHEETS.items():
        build().save(os.path.join(args.out, name + ".png"))
        print("painted", name)


if __name__ == "__main__":
    main()
