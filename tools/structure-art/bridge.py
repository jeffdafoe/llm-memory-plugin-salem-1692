"""Paints salem's bridge (LLM-968). Every pixel is drawn here, no pack art.

    python tools/structure-art/bridge.py
    python tools/structure-art/bridge.py --out DIR   # elsewhere (prototypes)
    python tools/structure-art/bridge.py --check     # margins, size, a fresh paint

Writes client/assets/structures/bridge.png (one 192x128 frame), drawn at twice
the pack art's size and shown at render_scale 1.

A timber bridge of the kind New England towns built by hand: a deck of
uneven planks laid across log stringers, carried over the stream on trestle
bents (log posts driven into the bed, braced), a rail of rough poles on each
edge, and piled fieldstone where it meets the banks. Nothing in it is ruled
straight or evenly spaced (Jeff, 2026-12-04: the first one looked "too
geometrically perfect"). Seen as the ground is drawn, straight on: the deck
runs east-west over the two road rows, its south face and the bents below it
toward the viewer.

The deck covers exactly DECK_COLS x DECK_ROWS tiles; the anchor is the
middle column of its south row, so the footprint (left 2, right 2, top 1,
bottom 0) is the deck. From photographs and drawings of early timber
trestle bridges.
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

WOOD = F.WOOD
CUT = F.CUT
IRON = F.IRON
STONE = F.STONE
# Weathered timber, grey-brown.
TIMBER = ["1c1814", "2e2620", "443a30", "5c5042", "766856", "90826c", "a89a82"]
PALETTE = TIMBER + WOOD + CUT + IRON + STONE

TILE = 16                  # pack px per tile
DECK_COLS, DECK_ROWS = 5, 2
FRAME = (96, 64)           # pack px
DECK_X0 = (FRAME[0] - DECK_COLS * TILE) / 2     # the deck's west edge
DECK_Y0 = 12.0                                  # its north edge
DECK_X1 = DECK_X0 + DECK_COLS * TILE
DECK_Y1 = DECK_Y0 + DECK_ROWS * TILE
# The anchor: the middle column of the deck's south row, at its centre.
ANCHOR = (DECK_X0 + (DECK_COLS // 2) * TILE + TILE / 2, DECK_Y1 - TILE / 2)
FOOTPRINT = (DECK_COLS // 2, DECK_COLS // 2, DECK_ROWS - 1, 0)

FASCIA = 4.0               # the south stringer's face, below the deck
LEG = 7.0                  # how far the bents show below the stringer
RAIL = 5.0                 # the north rail's height
NEAR_RAIL = 2.6            # the south rail's: low, so a villager in front of it stays clear
LANDING = 15.0             # how far in from each end the deck is worn by the step up
NARROWEST = 1.9            # the narrowest plank
WAY_Y = 27.5               # the middle of the way across, between the rails


def rect(d, x0, y0, x1, y1, col):
    S = P.S
    d.rectangle((x0 * S, y0 * S, x1 * S - 1, y1 * S - 1), fill=col)


def line(d, pts, col, w):
    d.line([(x * P.S, y * P.S) for x, y in pts], fill=col, width=max(1, int(w * P.S)))


def along(x0, x1, y_of, step=0.8):
    """Centre points from x0 to x1 at the heights y_of(t), t in 0..1."""
    n = max(3, int(abs(x1 - x0) / step))
    return [(x0 + (x1 - x0) * i / n, y_of(i / n)) for i in range(n + 1)]


def pole(d, rnd, pts, w, tone, taper=0.0):
    """A rough pole or log along pts: its thickness swells and narrows, it
    tapers toward its far end, and it is lit on its upper-left side. No two
    come out the same, since the swell takes its phase from rnd."""
    S = P.S
    phase, n = rnd.uniform(0, 6.28), len(pts)
    edge = {-1.0: [], -0.35: [], 0.45: [], 1.0: []}
    for i, (x, y) in enumerate(pts):
        a, b = pts[max(0, i - 1)], pts[min(n - 1, i + 1)]
        tx, ty = b[0] - a[0], b[1] - a[1]
        size = math.hypot(tx, ty) or 1.0
        nx, ny = -ty / size, tx / size
        # The normal points away from the light (down and right).
        if nx * 0.6 + ny * 0.8 < 0:
            nx, ny = -nx, -ny
        half = w / 2 * (1 - taper * i / (n - 1)) * (1 + 0.16 * math.sin(i * 0.7 + phase) + rnd.uniform(-0.06, 0.06))
        for k in edge:
            edge[k].append(((x + nx * half * k) * S, (y + ny * half * k) * S))
    d.polygon(edge[-1.0] + edge[1.0][::-1], fill=B.ramp(TIMBER, tone))
    d.polygon(edge[-1.0] + edge[-0.35][::-1], fill=B.ramp(TIMBER, tone + 0.2))
    d.polygon(edge[0.45] + edge[1.0][::-1], fill=B.ramp(TIMBER, tone - 0.2))


def stone(d, rnd, x, y, rx, ry, tone):
    """One fieldstone: a lumpy outline, lit on its upper left."""
    S = P.S
    bumps = [rnd.uniform(0.82, 1.12) for _ in range(9)]

    def blob(cx, cy, k):
        return [((cx + rx * k * r * math.cos(i * 2 * math.pi / 9)) * S,
                 (cy + ry * k * r * math.sin(i * 2 * math.pi / 9)) * S) for i, r in enumerate(bumps)]

    d.polygon(blob(x, y, 1.0), fill=B.ramp(STONE, tone - 0.28))
    d.polygon(blob(x - 0.15, y - 0.2, 0.84), fill=B.ramp(STONE, tone))
    d.polygon(blob(x - rx * 0.22, y - ry * 0.3, 0.45), fill=B.ramp(STONE, tone + 0.2))


def abutment(d, rnd, x0, x1, top, bottom, spill):
    """Piled fieldstone under one end of the deck: stones of mixed sizes,
    the big ones low, none in a level course. A few have rolled off the pile
    on its spill side (-1 west, 1 east), onto the bank."""
    rect(d, x0 + 0.8, top, x1 - 0.8, bottom - 1.2, B.ramp(STONE, 0.06))
    y = top + 1.0
    while y < bottom - 0.6:
        low = (y - top) / (bottom - top)
        x = x0 + rnd.uniform(-0.4, 1.0)
        while x < x1:
            rx = rnd.uniform(1.3, 2.1) + 0.7 * low * rnd.random()
            ry = rx * rnd.uniform(0.62, 0.85)
            stone(d, rnd, x + rx * 0.8, y + rnd.uniform(-0.5, 0.5), rx, ry, rnd.uniform(0.4, 0.68))
            x += rx * 1.75
        y += 2.2
    edge = x0 if spill < 0 else x1
    for dx, dy, r in ((0.6, -0.5, 1.8), (4.3, 0.3, 1.1)):
        stone(d, rnd, edge + spill * (dx + rnd.uniform(-0.3, 0.3)), bottom + dy - 0.6, r, r * 0.7,
              rnd.uniform(0.45, 0.65))


def bent(d, rnd, x, lean, brace):
    """A trestle bent below the south stringer: two log posts driven in by
    hand, so they splay and stand to different depths, and a pale pole
    nailed across them. brace is 1 or -1, the way that pole falls."""
    top, foot = DECK_Y1 + FASCIA - 0.6, DECK_Y1 + FASCIA + LEG
    feet = []
    for side in (-1, 1):
        px = x + side * rnd.uniform(1.9, 2.7)
        fx, fy = px + side * rnd.uniform(0.1, 0.8) + lean, foot - rnd.uniform(0.0, 1.3)
        pole(d, rnd, [(px + (fx - px) * i / 6, top + (fy - top) * i / 6) for i in range(7)],
             rnd.uniform(1.6, 2.3), 0.34 if side < 0 else 0.26)
        feet.append((fx, fy))
    (lx, ly), (rx, ry) = feet
    y0, y1 = (top + 1.4, ry - 1.6) if brace > 0 else (ly - 1.6, top + 1.4)
    pole(d, rnd, [(lx - 0.6 + (rx - lx + 1.2) * i / 6, y0 + (y1 - y0) * i / 6) for i in range(7)], 1.0, 0.7)
    for fx, fy in feet:
        line(d, [(fx - 2.0, fy + 0.2), (fx - 0.9, fy - 0.1)], B.ramp(STONE, 0.92), 0.35)
        line(d, [(fx + 0.9, fy - 0.1), (fx + 1.8, fy + 0.3)], B.ramp(STONE, 0.92), 0.35)


def rail(d, rnd, y_at, posts, height, post_width, rail_width, tone):
    """A post-and-rail side on the deck edge y_at(x). posts are (x, lean,
    extra height). Between each two posts lies its own pole, sagging in the
    middle and running a little past the post it rests on."""
    tops = []
    for x, lean, extra in posts:
        foot, top = y_at(x) + 0.5, y_at(x) - height - extra
        pole(d, rnd, [(x + lean * i / 5, foot + (top - foot) * i / 5) for i in range(6)], post_width, tone - 0.12)
        tops.append((x + lean, top + extra + 0.5))
    for k, ((ax, ay), (bx, by)) in enumerate(zip(tops, tops[1:])):
        dip = rnd.uniform(0.5, 1.1)
        past = rnd.uniform(0.6, 1.4)
        lift = 0.35 if k % 2 else -0.1
        pole(d, rnd, along(ax - past, bx + past, lambda t: ay + (by - ay) * t + lift + dip * math.sin(math.pi * t)),
             rail_width, tone + rnd.uniform(-0.06, 0.08), taper=rnd.uniform(0.1, 0.35))


def sag(x):
    """How far the deck has settled at x: most in the middle of the span."""
    t = (x - DECK_X0) / (DECK_X1 - DECK_X0)
    return 1.1 * math.sin(math.pi * max(0.0, min(1.0, t)))


def tread(d, rnd, x0, x1, cols, tone):
    """Wear from feet on one plank. It is heaviest at the landings, where
    people step up onto the deck, and there it is heaviest in the middle of
    the way and fades out toward the rails."""
    x = x0 + 0.3
    while x < x1 - 0.3:
        in_from_end = min(x - DECK_X0, DECK_X1 - x)
        for reach, depth, steps in ((14.5, LANDING, 1), (11.5, LANDING * 0.8, 2), (7.5, LANDING * 0.45, 3)):
            near = 1 - in_from_end / depth
            if near <= 0 or rnd.random() < 0.12:
                continue
            half = reach * math.sqrt(near) * rnd.uniform(0.65, 1.0)
            y = WAY_Y + rnd.uniform(-1.0, 1.0)
            line(d, [(x, y - half), (x, y + half)], B.ramp(cols, tone + steps / 6), 0.5)
        x += 0.5


def worn_edge(d, rnd, x_end, inward):
    """The landing's outer edge, rounded and splintered away by feet: cut
    back most in the middle of the way, not at all by the rails, so the road
    shows past it. inward is 1 at the west end, -1 at the east."""
    S = P.S
    ys = [WAY_Y - 13 + i * 0.5 for i in range(53)]
    cut = [max(0.0, 1.5 * (1 - ((y - WAY_Y) / 13) ** 2) + rnd.uniform(-0.3, 0.3)) for y in ys]
    cut[0] = cut[-1] = 0.0
    pts = [((x_end + inward * c) * S, y * S) for y, c in zip(ys, cut)]
    outside = (x_end - inward * 2.5) * S
    d.polygon([(outside, ys[0] * S)] + pts + [(outside, ys[-1] * S)], fill=(0, 0, 0, 0))
    # The rounded lip: pale bare wood, with a dark split here and there.
    lip = [(x + inward * 0.35 * S, y) for x, y in pts[4:-4]]
    d.line(lip, fill=B.ramp(TIMBER, 0.97), width=int(0.7 * S))
    for _ in range(5):
        x, y = rnd.choice(lip)
        d.line([(x, y), (x + inward * rnd.uniform(0.2, 0.8) * S, y + rnd.uniform(1.2, 3.0) * S)],
               fill=B.ramp(TIMBER, 0.2), width=int(0.45 * S))


def planks(d, rnd):
    """The deck: hand-sawn planks laid across the stringers. They differ in
    width, colour and length, lie a little askew, and are worn pale where
    people walk (tread). Two are newer than the rest."""
    S = P.S
    step = 1 / 6                                # one colour of a seven-colour ramp
    cuts = [DECK_X0]
    while cuts[-1] < DECK_X1 - 5.5:
        cuts.append(cuts[-1] + rnd.choice((2.6, 3.2, 3.6, 4.2, 4.8)) + rnd.uniform(-0.2, 0.2))
    cuts.append(DECK_X1)
    cuts[1] = max(cuts[1], DECK_X0 + 4.0)       # a plank wide enough to wear
    # No slivers: a cut too near the first or the last one is left out.
    if cuts[2] - cuts[1] < NARROWEST:
        del cuts[2]
    if cuts[-1] - cuts[-2] < NARROWEST:
        del cuts[-2]
    # The outer planks' free edges are more askew, so the deck's ends aren't square.
    skews = [0.7] + [rnd.uniform(-0.4, 0.4) for _ in cuts[2:]] + [0.6]
    newer = set(rnd.sample(range(2, len(cuts) - 3), 2))
    shade_of = None
    wear = random.Random(1692)                  # its own dice, so the wear never moves a plank
    for i, (x0, x1) in enumerate(zip(cuts, cuts[1:])):
        mid = (x0 + x1) / 2
        top = DECK_Y0 + sag(mid) * 0.5 + rnd.uniform(-0.9, 0.7)
        bot = DECK_Y1 + sag(mid) + rnd.uniform(-0.5, 1.5)
        s0, s1 = skews[i], skews[i + 1]
        gap = rnd.uniform(0.45, 0.8)
        # Whole steps of the ramp, so the palette doesn't pull a plank toward
        # stone grey. Never the neighbour's, so no two merge (two newer planks
        # side by side may match).
        choices = [c for c in ((TIMBER, 3), (TIMBER, 4), (TIMBER, 4), (WOOD, 4), (TIMBER, 5)) if c != shade_of]
        shade_of = (WOOD, 5) if i in newer else rnd.choice(choices)
        cols, tone = shade_of[0], shade_of[1] * step
        slant = rnd.uniform(-0.5, 0.5)          # the saw cut isn't square

        def left(y):
            return x0 + s0 * (1 - 2 * (y - DECK_Y0) / (DECK_Y1 - DECK_Y0))

        def right(y):
            return x1 - gap + s1 * (1 - 2 * (y - DECK_Y0) / (DECK_Y1 - DECK_Y0))

        quad = [(left(top), top + slant), (right(top), top - slant), (right(bot), bot - slant), (left(bot), bot + slant)]
        d.polygon([(x * S, y * S) for x, y in quad], fill=B.ramp(cols, tone))
        tread(d, wear, x0, x1 - gap, cols, tone)
        for _ in range(rnd.randint(2, 4)):      # grain
            gx, gy = rnd.uniform(x0 + 0.6, x1 - 1.0), rnd.uniform(top + 1, bot - 8)
            line(d, [(gx, gy), (gx + rnd.uniform(-0.3, 0.3), gy + rnd.uniform(3, 8))], B.ramp(cols, tone - step), 0.45)
        for _ in range(0 if i in newer else rnd.randint(1, 3)):     # footwear
            gx, gy = rnd.uniform(x0 + 0.7, x1 - 1.1), (DECK_Y0 + DECK_Y1) / 2 + rnd.uniform(-7, 1)
            line(d, [(gx, gy), (gx, gy + rnd.uniform(3, 9))], B.ramp(cols, tone + step), 0.6)
        if rnd.random() < 0.25:                 # a knot
            kx, ky = rnd.uniform(x0 + 1.1, x1 - 1.4), rnd.uniform(top + 4, bot - 4)
            d.ellipse(((kx - 0.5) * S, (ky - 0.8) * S, (kx + 0.5) * S, (ky + 0.8) * S), fill=B.ramp(cols, tone - 2 * step))
        line(d, [quad[3], quad[2]], B.ramp(cols, tone - 2 * step), 0.7)     # the sawn end, in shade
        # Nails into the outer stringers, not all of them still there.
        for sy in (DECK_Y0 + 2.8, DECK_Y1 - 4.6):
            if rnd.random() < 0.7:
                nx, ny = mid + rnd.uniform(-0.6, 0.6), sy + rnd.uniform(-0.6, 0.6)
                rect(d, nx - 0.3, ny - 0.3, nx + 0.3, ny + 0.3, B.ramp(IRON, 0.35))


def paint_bridge(seed=968):
    P.use_frame(*FRAME, density=DENSITY)
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    shade = Image.new("L", (P.W, P.H), 0)
    d, sd = ImageDraw.Draw(lay), ImageDraw.Draw(shade)
    rnd = random.Random(seed)
    # Small cast shadows where the structure meets the water and the banks,
    # falling down and right: one beside each bent's feet and each
    # abutment's foot, the water open between them.
    foot = DECK_Y1 + FASCIA + LEG
    bents = [(DECK_X0 + 23.0, -0.3, 1), (DECK_X0 + 41.5, 0.4, -1), (DECK_X0 + 56.5, 0.2, 1)]
    for bx, _, _ in bents:
        sd.ellipse(((bx - 0.6) * P.S, (foot - 0.9) * P.S, (bx + 3.8) * P.S, (foot + 0.6) * P.S), fill=255)
    west_x1, east_x0 = DECK_X0 + 13.0, DECK_X1 - 11.0
    for ax in (west_x1, DECK_X1):
        sd.ellipse(((ax - 2.0) * P.S, (foot - 1.0) * P.S, (ax + 3.0) * P.S, (foot + 1.2) * P.S), fill=255)
    abutment(d, rnd, DECK_X0 + 0.5, west_x1, DECK_Y1 + 1, foot - 0.4, -1)
    abutment(d, rnd, east_x0, DECK_X1 - 0.5, DECK_Y1 + 1, foot - 1.2, 1)
    for bx, lean, brace in bents:
        bent(d, rnd, bx, lean, brace)
    # The north rail, behind the deck: leaning posts at uneven distances.
    north = [(DECK_X0 + 1.6, -0.5, 0.5), (DECK_X0 + 25.5, 0.4, 0.2), (DECK_X0 + 54.0, -0.4, 0.8), (DECK_X1 - 1.8, 0.6, 0.3)]
    rail(d, rnd, lambda x: DECK_Y0 + 0.5 + sag(x) * 0.5, north, RAIL, 1.6, 1.2, 0.54)
    # The dark under the deck, seen through the gaps between planks.
    rect(d, DECK_X0 + 0.4, DECK_Y0 + 1.6, DECK_X1 - 0.4, DECK_Y1 + 2.2, B.ramp(TIMBER, 0.08))
    # The south stringer: two logs, the joint resting on a bent.
    joint = bents[1][0] + 0.5
    log_y = DECK_Y1 + FASCIA / 2 + 0.2
    pole(d, rnd, along(joint - 1.5, DECK_X1 + 0.6, lambda t: log_y + sag(joint + (DECK_X1 - joint) * t) * 0.8), 3.8, 0.3, taper=0.12)
    pole(d, rnd, along(DECK_X0 - 0.8, joint + 0.8, lambda t: log_y + sag(DECK_X0 + (joint - DECK_X0) * t) * 0.8), 4.2, 0.36, taper=0.1)
    planks(d, rnd)
    worn_edge(d, random.Random(17), DECK_X0, 1)
    worn_edge(d, random.Random(29), DECK_X1, -1)
    # The south rail, on the near edge: low and thin, so it reads as a rail
    # in front and not as a wall across the planks.
    south = [(DECK_X0 + 1.4, 0.3, 0.3), (DECK_X0 + 37.0, -0.4, 0.5), (DECK_X1 - 1.5, 0.4, 0.2)]
    # Its shadow on the planks lifts it off them.
    line(d, along(DECK_X0 + 2, DECK_X1 - 1, lambda t: DECK_Y1 - 1.0 + sag(DECK_X0 + t * 80) * 1.4), B.ramp(TIMBER, 0.34), 0.5)
    rail(d, rnd, lambda x: DECK_Y1 - 0.3 + sag(x), south, NEAR_RAIL, 1.5, 1.2, 0.8)
    return F.shrink_shaded(lay, shade, PALETTE)


SHEETS = {"bridge": lambda: paint_bridge()}
FRAMES = {"bridge": (FRAME[0] * DENSITY, FRAME[1] * DENSITY, 1)}


MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-968k-painted-bridge_up.sql")


def migration_problems(path=MIGRATION):
    """The migration must write this script's anchor fraction, footprint and
    frame rect: in its asset and state updates, and in the postcondition
    checks after them. Comments are dropped first, so a stale comment can't
    stand in for the SQL. The sheet is where that migration put it, under
    trees/; LLM-1257 moves it to structures/."""
    sql = re.sub(r"--[^\n]*", "", open(path, encoding="utf-8").read())
    sql = " ".join(sql.split())
    fw, fh, _ = FRAMES["bridge"]
    asset_update = re.search(r"UPDATE asset SET (.*?) WHERE id = bridge;", sql)
    state_update = re.search(r"UPDATE asset_state SET (.*?) WHERE asset_id = bridge AND state = 'default';", sql)
    if not asset_update or not state_update:
        return ["the migration's asset or state update is not where expected"]
    checks = sql[state_update.end():]
    want = [
        (asset_update.group(1), "anchor_x = %.1f::double precision / %d, anchor_y = %.1f::double precision / %d"
         % (ANCHOR[0], FRAME[0], ANCHOR[1], FRAME[1])),
        (asset_update.group(1), "footprint_left = %d, footprint_right = %d, footprint_top = %d, footprint_bottom = %d"
         % FOOTPRINT),
        (state_update.group(1), "sheet = 'res://assets/trees/bridge.png', src_x = 0, src_y = 0, src_w = %d, src_h = %d"
         % (fw, fh)),
        (checks, "%.1f::double precision / %d, %.1f::double precision / %d, %d, %d, %d, %d,"
         % ((ANCHOR[0], FRAME[0], ANCHOR[1], FRAME[1]) + FOOTPRINT)),
        (checks, "'res://assets/trees/bridge.png'::text, 0, 0, %d, %d, 1," % (fw, fh)),
    ]
    # Each value must end where its assignment or tuple element ends (at a
    # comma, or the end of the SET body), so src_h = 1280 can't pass for 128.
    return ["the migration does not write: %s" % w for scope, w in want
            if w.rstrip(",") + "," not in scope + ","]


def check(out_dir):
    """The sheet is exactly what this script paints now, exactly one frame of
    its size, and has no art on its outer rows or columns; and the migration
    writes this script's anchor, footprint and rect."""
    ok = True
    for problem in migration_problems():
        print(problem)
        ok = False
    for name, build in SHEETS.items():
        sheet = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        fresh = build()
        if sheet.size != fresh.size or sheet.tobytes() != fresh.tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun bridge.py)" % name)
            ok = False
            continue
        fw, fh, n = FRAMES[name]
        if sheet.size != (fw * n, fh):
            print("%s: sheet %dx%d is not %d frame(s) of %dx%d" % (name, sheet.width, sheet.height, n, fw, fh))
            ok = False
            continue
        if any(F.edges_touched(sheet)):
            print("%s: art on the frame edge" % name)
            ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint salem's bridge.")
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
