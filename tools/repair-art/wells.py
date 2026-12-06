"""Paints the repair panel's well art (LLM-1173): the close-ups of Well (Bucket)
and Well (Roofed), mending a piece at a time, and the pieces of the well's games.

    python tools/repair-art/wells.py
    python tools/repair-art/wells.py --out DIR   # elsewhere (prototypes)
    python tools/repair-art/wells.py --check     # the saved PNGs are a fresh paint

Writes client/assets/repair/. The close-ups use the village wells' own painters
and colours (tools/landscape-art/wells.py), drawn larger and seen from lower down, with
shorter posts, so a tall well fits the wide panel. The rest of the folder is
tools/repair-art/build.ps1's.

A close-up is a set of pieces that are there or not (START), and a list of beats
(BEATS) that take some away and put others in. For each, the strips
repair_stage.gd plays: `-states`, the picture after 0..N beats; `-between`, the
pieces taken away and none put in yet; `-in`, what the beat puts in; `-out`, what
it takes away. STAGED in repair_stage.gd has one entry per beat.

After a change, run `godot --headless --import` in client/ so Godot writes the
.import sidecars, and commit them with the PNGs.
"""

import argparse
import functools
import math
import os
import random
import sys

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
import build as B          # noqa: E402
import plants as P         # noqa: E402
import wells as W          # noqa: E402

OUT_DIR = os.path.normpath(os.path.join(HERE, "..", "..", "client", "assets", "repair"))
FW, FH = 176, 96
ZOOM = 2.5                  # picture px per unit of wells.py's drawing
BACK = (30, 42, 34, 255)    # the dark behind every close-up
GRASS = ["34552a", "42692c", "527d33", "648e3c", "7ea54b", "97b95c"]


def canvas(w, h, zoom):
    """Point plants.py's frame globals at a w x h picture, `zoom` px to a unit of
    wells.py's drawing. Painted at 8 canvas px to a picture px, then shrunk."""
    P.DENSITY, P.S = 1, B.S * 2 * zoom
    P.FW, P.FH = w, h
    P.W, P.H = w * B.S * 2, h * B.S * 2


def frame():
    """The close-up's own measurements in place of the village well's: the same
    shapes, a flatter ellipse (seen from lower down) and shorter posts."""
    canvas(FW, FH, ZOOM)
    W.CX = FW / 2 / ZOOM
    W.TOP_Y, W.TOP_RX, W.TOP_RY = 23.0, 18.0, 6.2
    W.HOLE_Y, W.HOLE_RX, W.HOLE_RY = 23.4, 13.6, 4.5
    W.BASE_Y = 30.6
    W.APRON_RX, W.APRON_RY = 21.8, 7.2
    W.POST_L, W.POST_R = W.CX - 18.6, W.CX + 18.6
    W.ROLL_Y = 14.0


@functools.lru_cache(maxsize=None)
def ground_art():
    """The panel's dark, and grass in the village ground's greens."""
    img = Image.new("RGBA", (P.W, P.H), BACK)
    d = ImageDraw.Draw(img)
    s = P.W / FW
    rnd = random.Random(77)
    top = 62
    d.rectangle((0, top * s, P.W, P.H), fill=B.ramp(GRASS, 0.24))
    tufts = [(rnd.uniform(top, FH + 5), rnd.uniform(-3, FW + 3)) for _ in range(900)]
    for y, x in sorted(tufts):
        # A tuft: a few blades fanned from one root, dark at the back of the field.
        near = (y - top) / (FH - top)
        for _ in range(rnd.randint(2, 4)):
            lean = rnd.uniform(-2.6, 2.6)
            h = rnd.uniform(2.6, 4.6) * (0.75 + 0.4 * near)
            d.polygon([((x - 0.75) * s, y * s), ((x + 0.75) * s, y * s), ((x + lean) * s, (y - h) * s)],
                      fill=B.ramp(GRASS, rnd.choice((0.08, 0.24, 0.24, 0.4, 0.4, 0.58)) + 0.08 * near))
    small = img.resize((FW, FH), Image.BOX)
    pal = [BACK[:3]] + [B.rgb(c)[:3] for c in GRASS]
    px = small.load()
    for yy in range(FH):
        for xx in range(FW):
            px[xx, yy] = B.nearest(px[xx, yy][:3], pal) + (255,)
    return small


def ground():
    return ground_art().copy()


def shaft(d, seed):
    """The opening seen this close: the far wall's courses curve with the rim
    and go down into the dark; the water is a glint low in it."""
    S = P.S
    rnd = random.Random(seed)
    d.ellipse(((W.CX - W.HOLE_RX) * S, (W.HOLE_Y - W.HOLE_RY) * S, (W.CX + W.HOLE_RX) * S, (W.HOLE_Y + W.HOLE_RY) * S),
              fill=B.ramp(W.DARK, 0.2))
    for k, tone in enumerate((0.3, 0.2, 0.1)):
        a = math.pi * 1.08 + rnd.uniform(0, 0.1)
        while a < math.pi * 1.9:
            step = rnd.uniform(0.17, 0.32)
            a1 = min(math.pi * 1.92, a + step)
            t = [a + (a1 - 0.035 - a) * i / 4 for i in range(5)]
            rx = W.HOLE_RX - 0.5
            lo, hi = 0.35 + 1.45 * k, 0.35 + 1.45 * (k + 1) - 0.25
            up = [(W.CX + rx * math.cos(q), W.HOLE_Y + W.HOLE_RY * math.sin(q) + lo) for q in t]
            dn = [(W.CX + rx * math.cos(q), W.HOLE_Y + W.HOLE_RY * math.sin(q) + hi) for q in reversed(t)]
            shade = tone + rnd.uniform(-0.05, 0.05) - 0.06 * math.cos(a)
            d.polygon(W.scaled(up + dn), fill=B.ramp(W.STONE, shade))
            a = a1
    d.ellipse(((W.CX - 4.6) * S, (W.HOLE_Y + 1.9) * S, (W.CX + 4.2) * S, (W.HOLE_Y + 3.5) * S), fill=B.ramp(W.WATER, 0.5))
    d.line(W.scaled([(W.CX - 2.8, W.HOLE_Y + 2.4), (W.CX - 0.4, W.HOLE_Y + 2.4)]), fill=B.ramp(W.WATER, 0.95), width=int(0.4 * S))


def bucket(d, x, y):
    """The pail of the village well, at close-up size, full of water."""
    S = P.S
    t, b = y, y + 4.6
    d.polygon(W.scaled([(x - 2.7, t), (x + 2.7, t), (x + 2.1, b), (x - 2.1, b)]), fill=B.ramp(W.WOOD, 0.5))
    d.polygon(W.scaled([(x - 2.7, t), (x - 1.6, t), (x - 1.2, b), (x - 2.1, b)]), fill=B.ramp(W.WOOD, 0.72))
    d.polygon(W.scaled([(x + 1.7, t), (x + 2.7, t), (x + 2.1, b), (x + 1.3, b)]), fill=B.ramp(W.WOOD, 0.34))
    for k in (-0.6, 0.6):
        d.line(W.scaled([(x + k, t), (x + k * 0.8, b)]), fill=B.ramp(W.WOOD, 0.25), width=int(0.3 * S))
    for yy, w in ((t + 1.5, 2.55), (b - 0.9, 2.25)):
        d.rectangle(((x - w) * S, yy * S, (x + w) * S, (yy + 0.5) * S), fill=B.ramp(W.IRON, 0.55))
    d.ellipse(((x - 2.8) * S, (t - 0.9) * S, (x + 2.8) * S, (t + 0.9) * S), fill=B.ramp(W.WOOD, 0.75))
    d.ellipse(((x - 2.2) * S, (t - 0.55) * S, (x + 2.2) * S, (t + 0.6) * S), fill=B.ramp(W.FRESH, 0.45))
    d.line(W.scaled([(x - 1.3, t - 0.1), (x + 0.1, t - 0.1)]), fill=B.ramp(W.FRESH, 1.0), width=int(0.35 * S))
    pts = [(x + 2.6 * math.cos(a), t - 2.6 * math.sin(a)) for a in [math.pi * i / 12 for i in range(13)]]
    d.line(W.scaled(pts), fill=B.ramp(W.IRON, 0.8), width=int(0.4 * S))


def bucket_down(lay, x, y, ang):
    """The same pail thrown on its side in the grass, empty, its mouth to the
    left. Drawn upright on a layer of its own and turned."""
    S = P.S
    n = int(14 * S)
    tile = Image.new("RGBA", (n, n), (0, 0, 0, 0))
    d = ImageDraw.Draw(tile)
    c = 7.0
    bucket(d, c, c - 2.3)
    d.ellipse(((c - 2.2) * S, (c - 2.85) * S, (c + 2.2) * S, (c - 1.7) * S), fill=B.ramp(W.WOOD, 0.08))
    tile = tile.rotate(ang, Image.BICUBIC)
    lay.alpha_composite(tile, (int((x - c) * S), int((y - c) * S)))


def stub(d, x, top, seed):
    """The snapped post: torn upward along the grain, one long sliver left."""
    W.pole(d, x, top, W.BASE_Y - 1.0, seed, broken=True)
    d.polygon(W.scaled([(x - 2.0, top - 3.6), (x + 2.2, top - 3.6), (x + 2.2, top - 0.4), (x - 2.0, top - 0.4)]), fill=(0, 0, 0, 0))
    torn = [(-1.8, 0.9), (-1.8, -0.4), (-1.2, -1.2), (-0.8, -0.3), (-0.2, -1.0), (0.2, -0.4), (0.7, -3.4), (1.2, -2.2),
            (1.35, -0.7), (1.8, -0.1), (1.8, 0.9)]
    d.polygon(W.scaled([(x + a, top + b) for a, b in torn]), fill=B.ramp(W.CUT, 0.35))
    d.polygon(W.scaled([(x + 0.3, top + 0.6), (x + 0.7, top - 3.2), (x + 0.95, top - 2.0), (x + 0.8, top + 0.6)]), fill=B.ramp(W.CUT, 0.85))
    d.polygon(W.scaled([(x - 1.8, top + 0.6), (x - 1.2, top - 0.9), (x - 0.9, top + 0.6)]), fill=B.ramp(W.CUT, 0.75))


AXLE = 4.6                  # how far past the post the roller's end carries the crank
CRANK_R = 5.6               # the crank's arm


def axle(d):
    """The roller's end, through the right post and out to the crank, clear of the
    roof."""
    S = P.S
    x0, x1, y = W.POST_R + 1.2, W.POST_R + AXLE + 0.4, W.ROLL_Y
    d.rectangle((x0 * S, (y - 0.95) * S, x1 * S, (y + 0.95) * S), fill=B.ramp(W.WOOD, 0.4))
    d.rectangle((x0 * S, (y - 0.95) * S, x1 * S, (y - 0.4) * S), fill=B.ramp(W.WOOD, 0.7))
    d.rectangle((x0 * S, (y + 0.5) * S, x1 * S, (y + 0.95) * S), fill=B.ramp(W.WOOD, 0.2))


def crank(d, turn=0.0):
    """The crank on the axle's end, seen from the front: the arm swings up and down
    and toward us and away, so it shortens as it turns, and the grip points off to
    the right. turn: radians from hanging straight down; it comes toward us first."""
    S = P.S
    x, y = W.POST_R + AXLE, W.ROLL_Y
    down, near = math.cos(turn), math.sin(turn)
    tip = y + CRANK_R * down
    big = 1.0 + 0.16 * near                                # nearer is larger, and lighter
    tone = 0.1 * near

    def grip():
        # A turned handle: a collar, then a swell worn pale by hands, and a cap.
        h = 1.15 * big
        x0, n = x + 0.9 * big, 5.0 * big
        shape = ((0.0, 0.8), (0.1, 0.8), (0.14, 0.55), (0.3, 0.9), (0.55, 1.1), (0.8, 0.9), (0.86, 0.7), (0.9, 1.0), (1.0, 0.8))

        def band(lo, hi, grow, fill):
            up = [(x0 + n * t, tip + h * r * lo - grow) for t, r in shape]
            dn = [(x0 + n * t, tip + h * r * hi + grow) for t, r in reversed(shape)]
            d.polygon(W.scaled(up + dn), fill=fill)
        band(-1, 1, 0.35, B.ramp(W.WOOD, 0.05))
        band(-1, 1, 0.0, B.ramp(W.WOOD, 0.62 + tone))
        band(-1, 0.1, 0.0, B.ramp(W.CUT, 0.45 + tone))
        band(-0.75, -0.3, 0.0, B.ramp(W.CUT, 0.9 + tone))

    def arm():
        # A hewn bar, broad at the axle and narrower at the grip, with round ends and
        # an iron pin through it.
        wa, wt = 1.5 * big, 1.1 * big
        for grow, t, l, r in ((0.35, 0.04, -1, 1), (0.0, 0.42 + tone, -1, 1), (0.0, 0.68 + tone, -1, -0.15)):
            d.polygon(W.scaled([(x + wa * l - (grow if l < 0 else 0), y), (x + wa * r + grow, y), (x + wt * r + grow, tip), (x + wt * l - grow, tip)]), fill=B.ramp(W.WOOD, t))
            for cy, w in ((y, wa), (tip, wt)):
                if r == 1:
                    d.ellipse(((x - w - grow) * S, (cy - w - grow) * S, (x + w + grow) * S, (cy + w + grow) * S), fill=B.ramp(W.WOOD, t))
        if abs(tip - y) > 2.5:
            d.line(W.scaled([(x + 0.4, y + (tip - y) * 0.35), (x + 0.3, y + (tip - y) * 0.75)]), fill=B.ramp(W.WOOD, 0.16), width=int(0.35 * S))
        d.ellipse(((x - 0.75) * S, (y - 0.75) * S, (x + 0.75) * S, (y + 0.75) * S), fill=B.ramp(W.IRON, 0.3))
        d.ellipse(((x - 0.6) * S, (y - 0.6) * S, (x + 0.2) * S, (y + 0.2) * S), fill=B.ramp(W.IRON, 1.0))
    # Away from us the grip is behind the arm.
    for part in ((grip, arm) if near < -0.2 else (arm, grip)):
        part()


def log(d, x0, y0, x1, y1, w=3.0):
    """The post's snapped top lying in the grass, torn at its right end."""
    S = P.S
    h = w / 2
    d.polygon(W.scaled([(x0, y0 - h), (x1 - 0.6, y1 - h), (x1 + 1.9, y1 - h + 0.5), (x1 + 0.2, y1 - 0.3), (x1 + 1.3, y1 + 0.5),
                        (x1 - 0.6, y1 + h), (x0, y0 + h)]), fill=B.ramp(W.CUT, 0.5))
    for a, b, tone in ((-h, h, 0.46), (-h, -h * 0.3, 0.72), (h * 0.35, h, 0.22)):
        d.polygon(W.scaled([(x0, y0 + a), (x1 - 0.5, y1 + a), (x1 - 0.9, y1 + b), (x0, y0 + b)]), fill=B.ramp(W.WOOD, tone))
    d.line(W.scaled([(x0 + 2.0, y0 - 0.3), (x0 + 5.6, y0 - 1.1)]), fill=B.ramp(W.WOOD, 0.18), width=int(0.35 * S))
    d.ellipse(((x0 - 0.8) * S, (y0 - h) * S, (x0 + 0.8) * S, (y0 + h) * S), fill=B.ramp(W.CUT, 0.6))


def coil(d, x, y, n=11, slope=0.0):
    """The rope wound on the roller: turns side by side, no two quite alike."""
    S = P.S
    rnd = random.Random(90)
    for k in range(n):
        xx = x + (k - n / 2) * 0.82
        yy = y + slope * (xx - x)
        lean, up = rnd.uniform(0.2, 0.55), rnd.uniform(1.45, 1.85)
        d.line(W.scaled([(xx, yy - up), (xx + lean, yy + up)]), fill=B.ramp(W.ROPE, 0.35), width=int(0.85 * S))
        d.line(W.scaled([(xx - 0.1, yy - up), (xx + lean * 0.5, yy + up * 0.35)]), fill=B.ramp(W.ROPE, rnd.uniform(0.7, 0.95)), width=int(0.5 * S))


def rope(d, pts):
    """A rope along a line of points, lit on its upper side."""
    S = P.S
    d.line(W.scaled(pts), fill=B.ramp(W.ROPE, 0.4), width=int(0.85 * S), joint="curve")
    d.line(W.scaled([(x - 0.1, y - 0.2) for x, y in pts]), fill=B.ramp(W.ROPE, 0.85), width=int(0.4 * S), joint="curve")


def lashing(d, x, y):
    for k in range(4):
        d.line(W.scaled([(x - 1.8 + k * 0.9, y - 1.8), (x - 1.0 + k * 0.9, y + 1.8)]),
               fill=B.ramp(W.ROPE, 0.85 - 0.35 * (k % 2)), width=int(0.65 * P.S))


def fallen_shingles(d, rnd, spots):
    for x, y in spots:
        a, w, h = rnd.uniform(-0.5, 0.5), rnd.uniform(2.2, 3.4), rnd.uniform(1.0, 1.5)
        pts = [(-w / 2, -h / 2), (w / 2, -h / 2 + 0.2), (w / 2 - 0.2, h / 2), (-w / 2 + 0.1, h / 2 - 0.1)]
        turn = [(x + u * math.cos(a) - v * math.sin(a), y + u * math.sin(a) * 0.6 + v * math.cos(a)) for u, v in pts]
        d.polygon(W.scaled([(u, v + 0.4) for u, v in turn]), fill=B.ramp(W.SHINGLE, 0.05))
        d.polygon(W.scaled(turn), fill=B.ramp(W.SHINGLE, rnd.uniform(0.5, 0.8)))


def roof_hole(d, seed, x0, x1, ridge, eave, skew, t, rows):
    """A patch the storm stripped: the boards under the shingles, its edge
    stepped where each missing shingle ended. t: where along the roof."""
    rnd = random.Random(seed)
    h = (eave - ridge - 0.6) / 5
    for r in rows:
        a = x0 + (x1 - x0) * t + rnd.uniform(-1.6, 1.6)
        b = a + rnd.uniform(5.0, 8.4)
        dy = [skew * (x - x0) / (x1 - x0) + 1.7 * math.sin(math.pi * (x - x0) / (x1 - x0)) ** 0.9 for x in (a, b)]
        y = ridge + 0.5 + r * h
        d.polygon(W.scaled([(a, y + dy[0]), (b, y + dy[1]), (b, y + h + dy[1]), (a, y + h + dy[0])]), fill=B.ramp(W.SHINGLE, 0.02))
        d.polygon(W.scaled([(a + 0.5, y + 0.7 + dy[0]), (b - 0.2, y + 0.7 + dy[1]), (b - 0.2, y + h - 0.2 + dy[1]), (a + 0.5, y + h - 0.2 + dy[0])]),
                  fill=B.ramp(W.WOOD, 0.08))


# ---------------------------------------------------------------- the pieces

# The broken well, and what each beat takes away and puts in: two beats to a step
# of the work: the post; the beam or roof, and the bucket let down; the bucket wound
# up and the mess cleared.
START = {
    "well": ["beam-fallen", "stub", "post-top", "roller-fallen", "rope-slack", "bucket-grass"],
    "well-roofed": ["roof-fallen", "beam-fallen", "stub", "shingles-grass", "roller-fallen", "rope-slack", "bucket-grass"],
}
BEATS = {
    "well": [
        (["beam-fallen", "stub"], []),
        ([], ["post"]),
        (["roller-fallen", "rope-slack"], ["roller", "beam"]),
        (["bucket-grass"], ["rope"]),
        ([], ["bucket"]),
        (["post-top"], []),
    ],
    "well-roofed": [
        (["roof-fallen", "beam-fallen", "stub"], []),
        ([], ["post"]),
        (["roller-fallen", "rope-slack"], ["roller", "roof"]),
        (["bucket-grass"], ["rope"]),
        ([], ["bucket"]),
        (["shingles-grass"], []),
    ],
}
WINCH_BEAT = 4              # the beats played when the winding starts (repair_stage.gd WINCH_BEAT)
ROLL_DROP = 7.2             # how far the fallen roller's left end is down


def paint(key, f):
    """The close-up of `key` with the pieces in `f`, back to front. Each piece
    seeds its own random numbers, so it is the same in every picture it is in."""
    roofed = key == "well-roofed"
    frame()
    lay, d, shade, sd = W.new_layers()
    top, foot = 2.2, W.BASE_Y - 1.0
    seed = 513 if roofed else 502
    d = W.stone_well(lay, d, sd, seed - 1)
    shaft(d, seed + 9)
    if "stub" in f:
        stub(d, W.POST_L, foot - 7.5, seed * 7)
    if "post" in f:
        W.pole(d, W.POST_L, top, foot, seed * 7)
    # The slumped roof leans on the right post below its top: the post is drawn
    # only as tall as the roof hides it.
    W.pole(d, W.POST_R, top + (3.0 if "roof-fallen" in f else 0.0), foot, seed * 7 + 1)
    if "rope" in f:
        rope(d, [(W.CX, W.ROLL_Y), (W.CX + 0.1, W.HOLE_Y + 2.2)])
    if "roller" in f:
        W.roller(d, W.POST_L + 1.5, W.POST_R - 1.5, W.ROLL_Y, seed + 3)
        coil(d, W.CX, W.ROLL_Y)
        axle(d)
        if "crank-off" not in f:
            crank(d)
    if "roller-fallen" in f:
        x0, x1 = W.POST_L + 3.2, W.POST_R + 2.6
        W.roller(d, x0, x1, W.ROLL_Y, seed + 3, ROLL_DROP)
        coil(d, W.CX, fallen_mid(), slope=-ROLL_DROP / (x1 - x0))
    if "rope-slack" in f:
        # Run off the roller, over the rim and away to the bucket.
        mid = fallen_mid()
        rope(d, [(W.CX + 3.6, mid + 0.6), (W.CX + 4.6, mid + 3.4), (W.CX + 7.6, W.HOLE_Y + 2.0), (W.CX + 10.5, W.HOLE_Y + 4.6),
                 (W.CX + 12.6, W.BASE_Y + 1.6), (W.CX + 16.5, W.BASE_Y + 5.2), (W.CX + 21.5, W.BASE_Y + 4.4), (W.CX + 24.6, W.BASE_Y + 3.2)])
    if "roller-fallen" in f:
        axle(d)
        crank(d)
    if "bucket" in f:
        bucket(d, W.CX, W.HOLE_Y - 1.2)
    if "bucket-grass" in f:
        bucket_down(lay, W.CX + 27.8, W.BASE_Y + 2.6, 68)
        d = ImageDraw.Draw(lay)
    if "beam-fallen" in f:
        W.beam(d, W.POST_L - 7.5, W.BASE_Y + 3.2, W.POST_R + 1.5, top + 2.0, seed * 7 + 4)
    if "beam" in f:
        W.beam(d, W.POST_L - 3.4, top + 3.0, W.POST_R + 3.0, top + 2.2, seed * 7 + 4)
        lashing(d, W.POST_L, top + 3.0)
        lashing(d, W.POST_R, top + 2.3)
    if "post-top" in f:
        log(d, 1.6, W.BASE_Y - 1.2, 10.6, W.BASE_Y - 3.2)
    if "roof-fallen" in f:
        W.shingle_roof(d, random.Random(511), W.CX - 24.5, W.CX + 24.5, 14.2, 21.8, skew=-11.6, back=1.7)
        for k, t in enumerate((0.16, 0.64)):
            roof_hole(d, 30 + k, W.CX - 24.5, W.CX + 24.5, 14.2, 21.8, -11.6, t, (1, 2, 3))
    if "shingles-grass" in f:
        fallen_shingles(d, random.Random(5), [(5.5, 29.6), (4.6, 33.2), (2.8, 36.0), (13.2, 36.6), (61.5, 36.6), (66.8, 30.2)])
    if "roof" in f:
        W.shingle_roof(d, random.Random(511), W.CX - 24.5, W.CX + 24.5, 2.4, 10.0, back=1.7)
    art = W.F.shrink_shaded(lay, shade, W.palette())
    out = ground()
    out.alpha_composite(art)
    return out


def fallen_mid():
    """The fallen roller's height at the well's middle."""
    x0, x1 = W.POST_L + 3.2, W.POST_R + 2.6
    return W.ROLL_Y + ROLL_DROP * (x1 - W.CX) / (x1 - x0)


def diff(a, b):
    """The pixels of a that differ from b; the rest clear."""
    out = Image.new("RGBA", a.size, (0, 0, 0, 0))
    ap, bp, op = a.load(), b.load(), out.load()
    for y in range(a.height):
        for x in range(a.width):
            if ap[x, y] != bp[x, y]:
                op[x, y] = ap[x, y]
    return out


def staged(key):
    """A close-up's pictures by name, from its START and BEATS."""
    f = set(START[key])
    states, between, ins, outs = [paint(key, f)], [], [], []
    for remove, add in BEATS[key]:
        missing = set(remove) - f
        if missing:
            raise ValueError("%s: a beat takes away %s, which is not there" % (key, sorted(missing)))
        f -= set(remove)
        mid = paint(key, f) if remove else states[-1]
        f |= set(add)
        after = paint(key, f) if add else mid
        ins.append(diff(after, mid))
        outs.append(diff(states[-1], mid))
        between.append(mid)
        states.append(after)
    # The picture the winding is played in: the crank is drawn turning over it.
    f = set(START[key])
    for remove, add in BEATS[key][:WINCH_BEAT]:
        f = (f - set(remove)) | set(add)
    return {
        key + "-winch": paint(key, (f | {"crank-off"}) - {"rope"}),
        key + "-states": W.row(states), key + "-between": W.row(between),
        key + "-in": W.row(ins), key + "-out": W.row(outs),
        key + "-broken": states[0], key + "-mended": states[-1],
    }


# ---------------------------------------------------------------- the games' pieces

def beam_piece():
    """The pegging game's board: the well's beam close up, 176x24, hewn flat along the
    top, lying across its two posts. Its top is row 0 and it is 14 rows deep (the fence
    plank's place in the game)."""
    canvas(FW, 24, 1.0)
    S = P.S
    lay, d, _, _ = W.new_layers()
    rnd = random.Random(88)
    for x in (22, 154):                                    # the posts' heads under it
        for a, b, t in ((-8.4, 8.4, 0.1), (-7.6, 7.6, 0.44), (-7.6, -2.6, 0.64), (4.2, 7.6, 0.22)):
            d.rectangle(((x + a) * S, 12 * S, (x + b) * S, 24 * S), fill=B.ramp(W.WOOD, t))
    low = W.waver(5, 0.8, 70)
    xs = [3 + i for i in range(171)]
    for y0, y1, t in ((0, 14.0, 0.06), (0.7, 13.2, 0.46), (0.7, 2.8, 0.8), (2.8, 5.6, 0.6), (10.2, 13.2, 0.24)):
        d.polygon(W.scaled([(x, y0) for x in xs] + [(x, y1 - 0.7 + low(x)) for x in reversed(xs)]), fill=B.ramp(W.WOOD, t))
    for _ in range(26):                                    # the adze's marks and the grain
        x, y, n = rnd.uniform(6, 160), rnd.uniform(3.5, 11), rnd.uniform(6, 20)
        d.line(W.scaled([(x, y), (x + n * 0.5, y + rnd.uniform(-0.4, 0.4)), (min(x + n, 172), y + rnd.uniform(-0.5, 0.5))]),
               fill=B.ramp(W.WOOD, rnd.choice((0.2, 0.3, 0.66))), width=int(0.7 * S))
    for x, y in ((58, 7.4), (119, 8.2)):                   # knots
        d.ellipse(((x - 3.0) * S, (y - 2.0) * S, (x + 3.0) * S, (y + 2.0) * S), fill=B.ramp(W.WOOD, 0.28))
        d.ellipse(((x - 1.5) * S, (y - 1.0) * S, (x + 1.5) * S, (y + 1.0) * S), fill=B.ramp(W.WOOD, 0.08))
    for x in (3.4, 172.6):                                 # its sawn ends
        d.rectangle(((x - 1.0) * S, 1.0 * S, (x + 1.0) * S, 12.2 * S), fill=B.ramp(W.CUT, 0.5))
    return P.shrink(lay, W.palette(), 0.0)


CRANK_FRAMES = 16           # repair_stage.gd WINCH_FRAMES
CRANK_BOX = (140, 14, 174, 56)  # where the crank turns in the close-up (WINCH_CRANK, its size)


def winch_crank(k):
    """Frame k of the well's own crank, turning: the close-up with nothing else in it."""
    frame()
    lay, d, _, _ = W.new_layers()
    crank(d, 2 * math.pi * k / CRANK_FRAMES)
    return P.shrink(lay, W.palette(), 0.0).crop(CRANK_BOX)


EARTH = ["17100b", "271b12", "3a2a1c", "4e3a28", "644c36"]
SHAFT_IN, SHAFT_OUT = 34, 45    # the shaft's half width, and to the outside of its wall


CUT_Y = 56                  # the close-up's row the cut starts at (repair_stage.gd WINCH_CUT_Y)
DEEP = ["0a0a0a", "131210", "1c1a17", "26231f", "312d28"]


def soil(d, rnd, y0, y1):
    """Earth cut through: clods, darker going down, and stones."""
    S = P.S
    d.rectangle((0, y0 * S, P.W, y1 * S), fill=B.ramp(EARTH, 0.3))
    for _ in range(int(7 * (y1 - y0))):
        x, y, r = rnd.uniform(-2, FW + 2), rnd.uniform(y0 + 2, y1 + 2), rnd.uniform(0.8, 2.4)
        d.ellipse(((x - r * 1.5) * S, (y - r * 0.7) * S, (x + r * 1.5) * S, (y + r * 0.7) * S),
                  fill=B.ramp(EARTH, rnd.uniform(0.25, 0.75) - 0.005 * (y - y0)))
    for _ in range(int(0.37 * (y1 - y0))):
        x, y, r = rnd.uniform(2, FW - 2), rnd.uniform(y0 + 9, y1 - 4), rnd.uniform(1.2, 2.6)
        d.ellipse(((x - r * 1.3) * S, (y - r * 0.8) * S, (x + r * 1.3) * S, (y + r * 0.9) * S), fill=B.ramp(W.STONE, 0.08))
        d.ellipse(((x - r * 1.2) * S, (y - r * 0.8) * S, (x + r) * S, (y + r * 0.5) * S), fill=B.ramp(W.STONE, rnd.uniform(0.2, 0.36)))


def turf(d, rnd, y):
    """The grass's torn edge over the cut, roots hanging."""
    S = P.S
    x = -2.0
    while x < FW + 2:
        w, h = rnd.uniform(3, 8), rnd.uniform(2.4, 4.6)
        d.polygon(W.scaled([(x, y - 1), (x + w, y - 1), (x + w * 0.8, y + h * 0.7), (x + w * 0.45, y + h), (x + w * 0.1, y + h * 0.6)]),
                  fill=B.ramp(GRASS, rnd.uniform(0.0, 0.3)))
        if rnd.random() < 0.4:
            d.line(W.scaled([(x + w / 2, y + h - 1), (x + w / 2 + rnd.uniform(-2, 2), y + h + rnd.uniform(2, 5))]), fill=B.ramp(W.WOOD, 0.45), width=int(0.5 * S))
        x += w * 0.8


def snapped(lay, w, h):
    """Shrunk to w x h in the well's colours, clear where nothing was painted."""
    small = lay.resize((w, h), Image.BOX)
    pal = [B.rgb(c)[:3] for c in W.palette() + EARTH + GRASS + DEEP]
    px = small.load()
    for y in range(h):
        for x in range(w):
            px[x, y] = B.nearest(px[x, y][:3], pal) + (255,) if px[x, y][3] >= 128 else (0, 0, 0, 0)
    return small


def winch_cut():
    """The well cut open down its middle, from the rim to the water: 176x100, laid over
    the close-up from CUT_Y. The wall's two sides stand where the close-up's coping
    does, the far wall shows dimly between them, and the ground is cut at the post's
    foot."""
    h, ground = 100, 20
    canvas(FW, h, 1.0)
    S = P.S
    lay, d, _, _ = W.new_layers()
    rnd = random.Random(67)
    soil(d, rnd, ground, h)
    turf(d, rnd, ground)
    c = FW / 2
    d.rectangle(((c - SHAFT_OUT) * S, 1 * S, (c + SHAFT_OUT) * S, (h - 4) * S), fill=B.ramp(W.MORTAR, 0.0))
    d.rectangle(((c - SHAFT_IN) * S, 0, (c + SHAFT_IN) * S, (h - 4) * S), fill=B.ramp(DEEP, 0.12))
    y = 0.5                                                # the far wall, its stones narrower to the sides
    while y < h - 6:
        rh, a = rnd.uniform(5.2, 6.6), -math.pi / 2 - rnd.uniform(0, 0.2)
        while a < math.pi / 2:
            b = a + rnd.uniform(0.2, 0.34)
            x0, x1 = c + SHAFT_IN * math.sin(max(a, -math.pi / 2)), c + SHAFT_IN * math.sin(min(b, math.pi / 2))
            if x1 - x0 > 1.6:
                t = max(0.14, 0.78 - 0.0075 * y + rnd.uniform(-0.12, 0.12) - 0.3 * abs(math.sin((a + b) / 2)))
                d.rounded_rectangle(((x0 + 0.5) * S, (y + 0.4) * S, (x1 - 0.5) * S, (y + rh - 0.5) * S), radius=1.0 * S, fill=B.ramp(DEEP, t))
            a = b
        y += rh
    for side, light in ((-1, 0.56), (1, 0.42)):            # the wall, cut through
        y = 1.0
        while y < h - 4:
            rh = rnd.uniform(5.0, 7.4) if y > 1 else 4.2
            inner = SHAFT_IN + rnd.uniform(-0.6, 1.0)
            out = SHAFT_OUT + (1.5 if y == 1.0 else rnd.uniform(-0.8, 0.6))
            t = light + rnd.uniform(-0.1, 0.1) - 0.002 * y + (0.14 if y == 1.0 else 0)
            xa, xb = sorted((c + side * inner, c + side * out))
            d.rounded_rectangle((xa * S, (y + 0.3) * S, xb * S, (min(y + rh, h - 4) - 0.3) * S), radius=1.5 * S, fill=B.ramp(W.STONE, t))
            d.rounded_rectangle(((xa + 0.8) * S, (y + 0.4) * S, (xb - 0.8) * S, (y + 1.7) * S), radius=0.7 * S, fill=B.ramp(W.STONE, t + 0.17))
            y += rh
    d.rectangle(((c - SHAFT_IN + 0.5) * S, 86 * S, (c + SHAFT_IN - 0.5) * S, (h - 4) * S), fill=B.ramp(W.WATER, 0.5))
    for x0, x1, yy in ((-26, -10, 87.0), (8, 22, 88.4), (-12, -3, 90.4), (16, 28, 91.4)):
        d.line(W.scaled([(c + x0, yy), (c + x1, yy)]), fill=B.ramp(W.WATER, 0.95), width=int(0.8 * S))
    return snapped(lay, FW, h)


ROOT = ["16100c", "2e231a", "4a3a2c", "69563f", "8a755a", "a8947a"]
ROOT_LOOKS, ROOT_TOP_LOOKS = 6, 6   # repair_games.gd Winch.LOOKS and TOP_LOOKS
ROOT_W, ROOT_H, ROOT_Y = 84, 48, 18
ROOT_WALL = 54              # how far the shaft's edge is from the panel's


def winch_root(look, right):
    """A tree root grown in from the edge of the panel, through the soil and the wall
    and out into the shaft: 84x48. It kinks, and forks as it goes, thinner after each
    fork; its side roots spread through the soil. In the shaft it runs along ROOT_Y,
    where the game has it. The last ROOT_TOP_LOOKS are for the upper roots: they run
    down into the soil and fork downward, to stay under the grass."""
    canvas(ROOT_W, ROOT_H, 1.0)
    S = P.S
    lay, d, _, _ = W.new_layers()
    rnd = random.Random(4000 + look * 17)
    top = look >= ROOT_LOOKS
    limbs = []                                             # (points, half widths), the thickest last

    def grow(x, y, ang, n, w0, w1, depth, wild=0.5):
        """A side root: n px long from (x, y), wandering, forking once or twice."""
        pts, ws, left, k = [(x, y)], [w0], n, 0
        while left > 0:
            step = min(left, rnd.uniform(2.5, 4.5))
            ang += rnd.uniform(-wild, wild)
            x, y = x + step * math.cos(ang), y + step * math.sin(ang)
            left -= step
            w = w1 + (w0 - w1) * max(0.0, left / n) ** 1.2
            pts.append((x, y))
            ws.append(w)
            k += 1
            if depth and left > n * 0.2 and k % 2 == 0 and rnd.random() < 0.8:
                turn = rnd.choice((-1, 1)) * rnd.uniform(0.45, 0.95)
                grow(x, y, ang + turn, left * rnd.uniform(0.5, 0.9), max(0.7, w * 0.7), 0.5, depth - 1)
        limbs.append((pts, ws))

    # The main root, from the panel's edge to the tip. Outside the wall it wanders;
    # in the shaft it keeps to its row.
    sag = rnd.uniform(6.5, 9.5) if top else rnd.uniform(-5, 5)
    xs = [-2.0]
    while xs[-1] < ROOT_WALL - 6:
        xs.append(xs[-1] + rnd.uniform(5, 10))
    xs = [x for x in xs if x < ROOT_WALL - 4] + [ROOT_WALL - 2, 60 + rnd.uniform(-1, 1), 67 + rnd.uniform(-1.5, 1.5), 75 + rnd.uniform(-1, 1), ROOT_W - 1]
    main, ws, w = [], [], rnd.uniform(3.6, 4.8)
    for x in xs:
        if x < ROOT_WALL - 4:
            y = ROOT_Y + sag * min(1.0, (ROOT_WALL - x) / 26) + rnd.uniform(-2.2, 2.2)
        else:
            y = ROOT_Y + rnd.uniform(-1.3, 1.3)
        main.append((x, y))
        ws.append(w if x < ROOT_W - 2 else 1.1)   # a blunt tip: where it ends has to show
        # Stout enough in the shaft to be seen coming.
        w = max(2.5, w * rnd.uniform(0.82, 0.94)) if x < ROOT_WALL - 4 else w * 0.83
    side = rnd.choice((-1, 1))
    for i in range(1, len(main)):
        (x, y), w = main[i], ws[i]
        if x < ROOT_WALL - 14:                             # side roots, in the soil
            way = 1 if top else side
            side = -side
            grow(x, y, way * rnd.uniform(0.4, 0.95), min(rnd.uniform(13, 24), 44 - x), w * rnd.uniform(0.5, 0.72), 0.55, 1)
        elif ROOT_WALL < x < 72:                           # forks in the shaft, close along the root
            way = rnd.choice((-1, 1))
            grow(x - 2, y, way * rnd.uniform(0.3, 0.5), rnd.uniform(8, 13), w * 0.6, 0.55, 0, 0.22)
            if rnd.random() < 0.6:                         # a hair hanging
                grow(x, y, rnd.uniform(1.2, 1.7), rnd.uniform(6, 11), 0.6, 0.45, 0, 0.3)
    limbs.append((main, ws))

    def smooth(pts, ws):
        """Catmull-Rom through the points: kinks, not corners."""
        out = []
        for i in range(len(pts) - 1):
            p0, p1, p2, p3 = pts[max(0, i - 1)], pts[i], pts[i + 1], pts[min(len(pts) - 1, i + 2)]
            for k in range(6):
                t = k / 6
                q = [0.5 * (2 * b + (c_ - a) * t + (2 * a - 5 * b + 4 * c_ - e) * t * t + (3 * b - a - 3 * c_ + e) * t ** 3)
                     for a, b, c_, e in zip(p0, p1, p2, p3)]
                out.append((q[0], q[1], ws[i] + (ws[i + 1] - ws[i]) * t))
        return out + [(pts[-1][0], pts[-1][1], ws[-1])]

    def strip(run, f0, f1, fill, grow_by=0.0):
        """The share f0..f1 of a limb's width, -1 its lit edge."""
        a, b = [], []
        for i, (x, y, w) in enumerate(run):
            x0, y0, _ = run[max(0, i - 1)]
            x1, y1, _ = run[min(len(run) - 1, i + 1)]
            n = math.hypot(x1 - x0, y1 - y0) or 1.0
            nx, ny = -(y1 - y0) / n, (x1 - x0) / n
            if nx * -0.55 + ny * -0.83 < 0:                # toward the light, upper left
                nx, ny = -nx, -ny
            w += grow_by
            a.append((x - nx * w * f0, y - ny * w * f0))
            b.append((x - nx * w * f1, y - ny * w * f1))
        for i in range(len(a) - 1):
            d.polygon(W.scaled([a[i], a[i + 1], b[i + 1], b[i]]), fill=fill)

    runs = []
    for pts, widths in limbs:
        run = smooth(pts, widths)
        runs.append([(ROOT_W - x, y, w) if right else (x, y, w) for x, y, w in run])
    # The gap in the wall it pushed through, then every outline before any bark, so the
    # forks join without a seam.
    gap = [q for q in runs[-1] if 42 <= (ROOT_W - q[0] if right else q[0]) <= 55]
    strip(gap, -1, 1, B.ramp(ROOT, 0.0), 1.1)
    for run in runs:
        strip(run, -1, 1, B.ramp(ROOT, 0.03), 0.55)
    for run in runs:
        strip(run, -1, 1, B.ramp(ROOT, 0.42))
    for run in runs:
        strip(run, -1, 0.0, B.ramp(ROOT, 0.62))
        strip(run, -0.85, -0.4, B.ramp(ROOT, 0.88))
        strip(run, 0.5, 1, B.ramp(ROOT, 0.2))
    # Bark: long cracks running with the root.
    n = len(runs[-1])
    for _ in range(5):
        i, f = rnd.randrange(0, int(n * 0.55)), rnd.uniform(-0.3, 0.6)
        strip(runs[-1][i:i + rnd.randint(6, 12)], f, f + 0.16, B.ramp(ROOT, 0.12))
    small = lay.resize((ROOT_W, ROOT_H), Image.BOX)
    pal = [B.rgb(h)[:3] for h in ROOT]
    px = small.load()
    for y in range(ROOT_H):
        for x in range(ROOT_W):
            px[x, y] = B.nearest(px[x, y][:3], pal) + (255,) if px[x, y][3] >= 110 else (0, 0, 0, 0)
    return small


def winch_ground():
    """The ground under the well, cut open: 176x60, joining the close-up's bottom
    edge. Shown while the well itself is whole."""
    canvas(FW, 60, 1.0)
    S = P.S
    lay, d, _, _ = W.new_layers()
    rnd = random.Random(61)
    soil(d, rnd, 0, 60)
    turf(d, rnd, 0)
    c = FW / 2
    d.rectangle(((c - SHAFT_OUT) * S, -S, (c + SHAFT_OUT) * S, 54 * S), fill=B.ramp(W.MORTAR, 0.0))
    d.rectangle(((c - SHAFT_IN) * S, -S, (c + SHAFT_IN) * S, 54 * S), fill=B.ramp(W.DARK, 0.2))
    for side, light in ((-1, 0.5), (1, 0.38)):
        y = -1.5
        while y < 53:
            h = rnd.uniform(5.0, 7.6)
            inner = SHAFT_IN + rnd.uniform(-2.6, 1.4)      # some stand out into the shaft
            split = rnd.uniform(0.35, 0.65) * (SHAFT_OUT - SHAFT_IN) + SHAFT_IN
            for a, b in ((inner, split), (split, SHAFT_OUT)):
                t = light + rnd.uniform(-0.1, 0.1) - 0.003 * y
                xa, xb = sorted((c + side * (a + 0.4), c + side * (b - 0.4)))
                d.rounded_rectangle((xa * S, (y + 0.4) * S, xb * S, (min(y + h, 54) - 0.4) * S), radius=1.6 * S, fill=B.ramp(W.STONE, t))
                d.rounded_rectangle(((xa + 0.8) * S, (y + 0.5) * S, (xb - 0.8) * S, (y + 1.9) * S), radius=0.7 * S, fill=B.ramp(W.STONE, t + 0.17))
            y += h
    d.rectangle(((c - SHAFT_IN + 0.5) * S, 46 * S, (c + SHAFT_IN - 0.5) * S, 54 * S), fill=B.ramp(W.WATER, 0.5))
    for x0, x1, y in ((-18, -6, 47.0), (4, 15, 48.4), (-9, -2, 50.2)):
        d.line(W.scaled([(c + x0, y), (c + x1, y)]), fill=B.ramp(W.WATER, 0.95), width=int(0.8 * S))
    return snapped(lay, FW, 60)


def winch_pail():
    """The bucket on its rope in the shaft: 12x16, the middle of its body at (6, 10)."""
    canvas(12, 16, 1.75)
    lay, d, _, _ = W.new_layers()
    x, y, S = 6 / 1.75, 3.4, P.S
    bucket(d, x, y)
    # A bright rim and edge: it has to be found at a glance against the dark.
    d.arc(((x - 2.9) * S, (y - 1.0) * S, (x + 2.9) * S, (y + 1.0) * S), 0, 360, fill=B.ramp(W.CUT, 0.95), width=int(0.55 * S))
    d.line(W.scaled([(x - 2.5, y + 0.5), (x - 1.95, y + 4.3)]), fill=B.ramp(W.CUT, 0.75), width=int(0.6 * S))
    return P.shrink(lay, W.palette(), 0.45, 0.2)


# A wooden peg, drawn pixel by pixel in the fence nail's shape (its head's 3 rows,
# then the shank), so the hammer game can stand, lean and fold it the same way.
PEG = [".abbbc.", "abbbbcd", ".dddde.", "..bcd..", "..bcd..", "..abd..", "..bcd..", "..bcd..", "..bbd..", "..bcd..", "..bce.."]
PEG_COLOURS = {"a": "cab896", "b": "ae9a78", "c": "94805e", "d": "625038", "e": "33271c"}


def peg(rows):
    img = Image.new("RGBA", (7, len(rows)), (0, 0, 0, 0))
    for y, line in enumerate(rows):
        for x, c in enumerate(line):
            if c != ".":
                img.putpixel((x, y), B.rgb(PEG_COLOURS[c]))
    return img


def pictures():
    out = {}
    for key in START:
        out.update(staged(key))
    out["well-beam"] = beam_piece()
    out["winch-ground"] = winch_ground()
    out["winch-cut"] = winch_cut()
    out["winch-root"] = W.row([winch_root(k, right) for k in range(ROOT_LOOKS + ROOT_TOP_LOOKS) for right in (False, True)])
    out["winch-pail"] = winch_pail()
    out["winch-crank"] = W.row([winch_crank(k) for k in range(CRANK_FRAMES)])
    out["well-peg"] = peg(PEG)
    out["well-peg-driven"] = peg([".abbbc.", ".ddddd."])
    return out


def main():
    parser = argparse.ArgumentParser(description="Paint the repair panel's well art.")
    parser.add_argument("--out", default=OUT_DIR, help="where the PNGs go (default client/assets/repair)")
    parser.add_argument("--check", action="store_true", help="check the PNGs instead of painting them")
    args = parser.parse_args()
    ok = True
    if not args.check:
        os.makedirs(args.out, exist_ok=True)
    for name, img in pictures().items():
        path = os.path.join(args.out, name + ".png")
        if not args.check:
            img.save(path)
        elif not os.path.exists(path) or Image.open(path).convert("RGBA").tobytes() != img.tobytes():
            print("%s: the saved picture differs from a fresh paint (rerun wells.py)" % name)
            ok = False
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
