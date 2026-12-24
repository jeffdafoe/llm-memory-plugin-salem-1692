"""Makes salem's burying ground (LLM-1557): gravestones, a low dry-stone wall in
sections, a dead tree and clumps of uncut grass, in every season's look.

    python tools/landscape-art/burying_ground.py
    python tools/landscape-art/burying_ground.py --out DIR   # elsewhere
    python tools/landscape-art/burying_ground.py --check     # sheets match a fresh paint; every frame inside its frame

Writes client/assets/burying-ground/: headstones.png, stone-wall.png,
stone-wall-side.png, dead-tree.png, meadow-grass.png. PIECES says where each
piece is on its sheet; migration LLM-1557-burying-ground has the same numbers,
and --check compares them.

The tree, the stones and the grass were painted large by an image model
(paintings/burying-*.webp, their prompts in paintings/burying.json) and are
finished here: cut apart, shrunk by area average, snapped to our own colours,
outlined, a shadow laid down and to the right. A carved skull and lines of
lettering do not survive the shrink, so their pixels are placed by hand. The
lettering is strokes, never words. The wall is drawn here stone by stone.

A wall section is three tiles long (the fallen one four). Every course ends the
same way on the left as on the right, a stone standing out or in, so any section
fits beside any other.
"""

import argparse
import math
import os
import random
import re
import sys

from PIL import Image, ImageChops, ImageDraw

import build as B

HERE = os.path.dirname(os.path.abspath(__file__))
OUT_DIR = os.path.join(B.ROOT, "client", "assets", "burying-ground")
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1557-burying-ground_up.sql")
SS = 8                       # the wall and the foot grass are painted this much larger
TILE = 32
LOOKS = ["default", "autumn", "winter-clean", "winter-snowy"]

# ---------------------------------------------------------------- colours

SLATE = ["212426", "33383b", "484e52", "5f666a", "777e81", "90979a", "acb1b2", "c9cccb"]
SLATE_PLUM = ["252126", "39343a", "4f494f", "686166", "817a7e", "9b9496", "b6b0af", "cfcac6"]
FIELD = ["282a2c", "403f3e", "5a5753", "747069", "8e8981", "a8a298", "c1bcb1", "d6d2c8"]
GREY_WOOD = ["2a2622", "443d36", "61584d", "7e7466", "9a8f7f", "b5ab99", "cbc3b2"]
GROWTH = ["8fa08a", "a9b594", "a8875a", "4a5233", "6a7444"]
LICHEN = ["8f9a78", "b3b98f"]
MOSS = ["3e4430", "545c40", "6c7452"]
DEAD_BARK = ["221f1d", "3a3532", "57504a", "787067", "9a9187", "b8b0a4", "4a3d33", "6b5a4b", "8b7763", "a8947c", "8d9a80"]
# Uncut grass, dark to light, one ramp a look; a clump keeps its shape and
# only changes ramp. The last colour of WINTER is the old green at the foot.
GRASS = {"default": ["26331d", "384a27", "4c6231", "62793b", "7c9148", "99a95a", "b9c07a"],
         "autumn": ["33290f", "524218", "755f26", "987c36", "b7984a", "d0b465", "e3cd88"],
         "winter-clean": ["2e281c", "453c2a", "5f5338", "7b6c4a", "978660", "b3a178", "cbbb92"],
         "winter-snowy": ["2e281c", "453c2a", "5f5338", "7b6c4a", "978660", "b3a178", "cbbb92"]}

SKULL = ["......lllll......",
         "ww...lllllll...ww",
         "wwww.lddlddl.wwww",
         ".wwwwlddlddlwwww.",
         "..www.lldll.www..",
         "......ldldl......"]


# ---------------------------------------------------------------- the paintings

def painting(name):
    return Image.open(os.path.join(HERE, "paintings", name + ".webp")).convert("RGBA")


def parts(name, least=1500):
    """The separate things in a painting: the upper row left to right, then the
    lower row."""
    im = painting(name)
    small = im.getchannel("A").point(lambda v: 255 if v > 40 else 0).resize((im.width // 4, im.height // 4), Image.BOX)
    w, h = small.size
    solid = [v > 20 for v in small.tobytes()]
    seen = [False] * (w * h)
    out = []
    for start in range(w * h):
        if not solid[start] or seen[start]:
            continue
        seen[start] = True
        stack, own = [start], []
        while stack:
            q = stack.pop()
            own.append(q)
            x, y = q % w, q // w
            for nx in range(max(0, x - 1), min(w, x + 2)):
                for ny in range(max(0, y - 1), min(h, y + 2)):
                    n = ny * w + nx
                    if solid[n] and not seen[n]:
                        seen[n] = True
                        stack.append(n)
        if len(own) * 16 < least:
            continue
        mask = bytearray(w * h)
        for q in own:
            mask[q] = 255
        one = im.copy()
        one.putalpha(ImageChops.multiply(im.getchannel("A"), Image.frombytes("L", (w, h), bytes(mask)).resize(im.size, Image.NEAREST)))
        box = one.getbbox()
        out.append((box, one.crop(box)))
    out.sort(key=lambda o: (o[0][1] + o[0][3] > im.height, o[0][0]))
    return [p for _, p in out]


def lift(im, gain, add=0):
    """Lighter: the shrink darkens a painting."""
    r, g, b, a = im.split()
    return Image.merge("RGBA", tuple(c.point(lambda v: min(255, int(v * gain + add))) for c in (r, g, b)) + (a,))


def snap(im, palette, edge, foot, cut=128):
    """Every covered pixel to its nearest palette colour, a darker rim, darkest
    underneath."""
    px = im.load()
    pal = [B.rgb(c)[:3] for c in palette]
    near, cov = {}, {}
    for y in range(im.height):
        for x in range(im.width):
            c = px[x, y]
            if c[3] >= cut:
                if c[:3] not in near:
                    near[c[:3]] = B.nearest(c[:3], pal)
                cov[(x, y)] = near[c[:3]]
    out = Image.new("RGBA", im.size, (0, 0, 0, 0))
    op = out.load()
    for (x, y), c in cov.items():
        if (x, y + 1) not in cov:
            c = B.mix(c, B.OUTLINE, foot)[:3]
        elif any(n not in cov for n in ((x - 1, y), (x + 1, y), (x, y - 1))):
            c = B.mix(c, B.OUTLINE, edge)[:3]
        op[x, y] = c + (255,)
    return out


def shrunk(im, frame, foot, height, lean=0.0):
    """The painting at height px in a frame, its foot's middle at foot. lean
    pushes the top sideways, as a share of the height."""
    k = im.height / height
    fw, fh = frame
    fx, fy = foot
    # out (X, Y) at k times the frame -> painting
    big = im.transform((int(fw * k), int(fh * k)), Image.AFFINE,
                       (1, lean, im.width / 2 - fx * k - lean * fy * k, 0, 1, im.height - fy * k), Image.BICUBIC)
    return big.resize((fw, fh), Image.BOX)


def rooted(art, foot):
    """Without the pieces that hang free: a stalk finer than a pixel is lost in
    the shrink and leaves its seed head in the air."""
    px = art.load()
    keep, stack = set(), [(x, y) for y in range(foot[1] - 4, art.height) for x in range(art.width) if px[x, y][3]]
    while stack:
        q = stack.pop()
        if q in keep:
            continue
        keep.add(q)
        for nx in range(max(0, q[0] - 1), min(art.width, q[0] + 2)):
            for ny in range(max(0, q[1] - 1), min(art.height, q[1] + 2)):
                if px[nx, ny][3] and (nx, ny) not in keep:
                    stack.append((nx, ny))
    for y in range(art.height):
        for x in range(art.width):
            if (x, y) not in keep:
                px[x, y] = (0, 0, 0, 0)
    return art


def shade(under, polygons):
    """Ground shadow: polygons in frame px, all at the one shadow tone."""
    big = Image.new("L", (under.width * 4, under.height * 4), 0)
    d = ImageDraw.Draw(big)
    for p in polygons:
        d.polygon([(x * 4, y * 4) for x, y in p], fill=255)
    m = big.resize(under.size, Image.BOX).point(lambda v: B.SHADOW[3] if v >= 128 else 0)
    out = Image.new("RGBA", under.size, B.SHADOW[:3] + (0,))
    out.putalpha(m)
    return out


def oval(cx, cy, rx, ry):
    return [(cx + math.cos(math.tau * k / 24) * rx, cy + math.sin(math.tau * k / 24) * ry) for k in range(24)]


# ---------------------------------------------------------------- snow

SNOW_RIM = B.rgb("9fb0c0")[:3]


def snow_on(art, depth, seed, light=None):
    """Snow where it would lie: on the top pixels of every upward edge, depth px
    deep (a little uneven), and, with light, on every face at least that bright,
    which on a wall are the tops of its stones."""
    rnd = random.Random(seed)
    src, out = art.load(), art.copy()
    op = out.load()
    snow = [B.rgb(c)[:3] for c in B.SNOW]
    for x in range(art.width):
        deep = depth
        run = 0
        for y in range(art.height):
            solid = src[x, y][3] == 255
            run = run + 1 if solid else 0
            if run == 1:
                deep = max(1, depth + rnd.choice((-1, 0, 0, 1))) if depth > 1 else depth
            if not solid:
                continue
            tone = max(src[x, y][:3])
            if run <= deep:
                # A thin blue rim: white on snowy ground would have no edge.
                op[x, y] = (SNOW_RIM if run == 1 and deep > 1 else snow[2 if run < deep else 1]) + (255,)
            elif light and tone >= light:
                op[x, y] = snow[1 if tone < light + 22 else 2] + (255,)
    return out


# ---------------------------------------------------------------- the stones

class Stone:
    def __init__(self, name, source, height, lean=0.0, ramp=SLATE, skull=False, lines=False, gain=1.2, seed=1, wide=1):
        self.name, self.source, self.height, self.lean = name, source, height, lean
        self.ramp, self.skull, self.lines, self.gain, self.seed, self.wide = ramp, skull, lines, gain, seed, wide


# source: (painting, which one in it, upper row first).
STONES = [
    Stone("Headstone 1", (1, 0), 43, -0.04, skull=True, lines=True, seed=101),
    Stone("Headstone 2", (1, 1), 39, 0.07, SLATE_PLUM, skull=True, lines=True, seed=102),
    Stone("Headstone 3", (1, 0), 39, 0.14, skull=True, lines=True, seed=103),
    Stone("Headstone 4", (1, 1), 36, -0.09, SLATE_PLUM, skull=True, lines=True, seed=104),
    Stone("Headstone 5", (2, 0), 33, 0.02, lines=True, seed=105),
    Stone("Headstone 6", (1, 2), 28, -0.05, lines=True, seed=106),
    Stone("Headstone 7", (1, 3), 35, 0.03, seed=107),
    Stone("Headstone 8", (2, 2), 33, -0.06, seed=108),
    Stone("Headstone 9", (2, 4), 18, 0.05, seed=109),
    Stone("Headstone 10", (1, 5), 21, -0.03, lines=True, seed=110),
    Stone("Grave Fieldstone 1", (1, 4), 20, -0.08, FIELD, gain=0.98, seed=111),
    Stone("Grave Fieldstone 2", (2, 3), 17, 0.03, FIELD, gain=0.98, seed=112),
    Stone("Grave Rail", (2, 5), 23, 0.0, GREY_WOOD, gain=1.12, seed=113),
    Stone("Wall End Stone 1", (1, 4), 34, -0.04, FIELD, gain=1.0, seed=114),
    Stone("Wall End Stone 2", (2, 3), 29, 0.04, FIELD, gain=1.0, seed=115),
]
STONE_FRAME = (80, 64)
STONE_FOOT = (34, 54)


def carve(art, stone, half_width):
    """The skull in its sunken panel and the lines of lettering, pixel by pixel."""
    rnd = random.Random(stone.seed)
    px = art.load()
    fx, fy = STONE_FOOT
    tone = 0.02 if stone.ramp is SLATE else 0.0

    def dot(x, y, t):
        at = (int(round(fx - 1 + x + (fy - y) * stone.lean)), int(y))
        if px[at][3] == 255:
            px[at] = B.ramp(stone.ramp, t)
    top = fy - stone.height
    y = top + round(stone.height * 0.32)
    if stone.skull:
        y = top + round(stone.height * 0.13)
        room = half_width - 2
        for r in range(-1, 7):
            for c in range(-8, 9):
                if abs(c) <= (6 if r < 0 else 8 if r < 5 else 6) and room > abs(c) * (1.25 if r < 2 else 1):
                    dot(c, y + r, 0.29)
        for r, row in enumerate(SKULL):
            for c, ch in enumerate(row):
                if ch != "." and room > abs(c - 8):
                    dot(c - 8, y + r, {"l": 0.86, "w": 0.66 if (r + c) % 3 else 0.52, "d": 0.04}[ch])
        y = top + round(stone.height * 0.44)
    while y < fy - stone.height * 0.22:
        half = half_width * 0.66 * rnd.uniform(0.7, 1.0)
        x = -half
        while x < half:
            run = rnd.randint(1, 4)
            for j in range(run):
                if x + j < half and rnd.random() < 0.9:
                    dot(x + j, y, 0.27 + tone)
            x += run + 1
        y += 3


def foot_grass(size, foot, half_width, look, seed):
    """Grass grown up over a stone's foot, so it stands in the ground."""
    rnd = random.Random(seed)
    lay = Image.new("RGBA", (size[0] * SS, size[1] * SS), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    fx, fy = foot
    for _ in range(int(half_width * 2.6)):
        x = fx + rnd.uniform(-half_width * 1.15, half_width * 1.15)
        L = rnd.uniform(2.0, 5.0) * (1.35 if abs(x - fx) > half_width * 0.7 else 0.75)
        a = rnd.uniform(-0.7, 0.7)
        y0 = fy + rnd.uniform(-0.5, 1.8)
        d.polygon([((x - 0.55) * SS, y0 * SS), ((x + 0.55) * SS, y0 * SS), ((x + math.sin(a) * L) * SS, (y0 - math.cos(a) * L) * SS)],
                  fill=B.ramp(GRASS[look][:6], rnd.random()))
    return snap(lay.resize(size, Image.BOX), GRASS[look], 0.0, 0.1)


def build_headstones():
    sources = {1: parts("burying-stones-1"), 2: parts("burying-stones-2")}
    fw, fh = STONE_FRAME
    fx, fy = STONE_FOOT
    sheet = Image.new("RGBA", (fw * len(STONES), fh * len(LOOKS)), (0, 0, 0, 0))
    for col, s in enumerate(STONES):
        src = sources[s.source[0]][s.source[1]]
        half = src.width * s.height / src.height / 2
        art = snap(shrunk(lift(src, s.gain, 4), STONE_FRAME, STONE_FOOT, s.height, s.lean), s.ramp + GROWTH, 0.25, 0.5)
        if s.lines:
            carve(art, s, half)
        # A tight dark line where it meets the ground, and the cast shadow.
        h = s.height
        cast = shade(art, [oval(fx + 1.5, fy, half + 2.5, 2.6),
                           [(fx - half + 2, fy + 0.5), (fx + half, fy - 1), (fx + half + h * (0.42 + s.lean * 0.4), fy + h * 0.13),
                            (fx + half * 0.1 + h * (0.42 + s.lean * 0.4), fy + h * 0.2)]])
        for row, look in enumerate(LOOKS):
            f = cast.copy()
            body = snow_on(art, 4 if h > 24 else 3, s.seed) if look == "winter-snowy" else art
            f.alpha_composite(body)
            f.alpha_composite(foot_grass(STONE_FRAME, STONE_FOOT, half, look, s.seed))
            if look == "winter-snowy":
                f.alpha_composite(drift(STONE_FRAME, fx, fy + 1, half, s.seed))
            sheet.paste(f, (col * fw, row * fh))
    return sheet


def drift(size, cx, y, half, seed):
    """A little snow heaped along a foot."""
    rnd = random.Random(seed + 7)
    lay = Image.new("RGBA", (size[0] * SS, size[1] * SS), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    n = max(6, int(half * 1.1))
    for i in range(n):                # all along the foot, thinning at the ends
        x = cx + (2 * (i + 0.5) / n - 1) * half * 1.1 + rnd.uniform(-1, 1)
        r = rnd.uniform(2.0, 3.4) * (1 - 0.45 * abs(x - cx) / (half * 1.1))
        d.ellipse(((x - r) * SS, (y - r * 0.5) * SS, (x + r) * SS, (y + r * 0.6) * SS), fill=B.rgb(rnd.choice(B.SNOW[1:])))
    return snap(lay.resize(size, Image.BOX), B.SNOW, 0.0, 0.08)


# ---------------------------------------------------------------- the wall

def lump(d, rnd, cx, cy, w, h, tone, moss=0.12):
    """One walling stone, middle at (cx, cy), frame px: dark all round, then the
    body up and left of it, then its lit top. Squarish, picked for flat beds."""
    n = 11
    wob = [rnd.uniform(0.84, 1.12) for _ in range(n)]
    tilt = rnd.uniform(-0.09, 0.09)

    def ring(kx, ky, ox, oy):
        pts = []
        for i in range(n):
            a = math.tau * i / n
            c, s = math.cos(a), math.sin(a)
            x = ox + math.copysign(abs(c) ** 0.7, c) * w / 2 * kx * wob[i]
            y = oy + math.copysign(abs(s) ** 0.7, s) * h / 2 * ky * wob[i] + x * tilt
            pts.append(((cx + x) * SS, (cy + y) * SS))
        return pts
    d.polygon(ring(1.08, 1.1, 0.2, 0.3), fill=B.ramp(FIELD, 0.03))
    d.polygon(ring(0.96, 0.94, 0, 0), fill=B.ramp(FIELD, tone - 0.14))
    d.polygon(ring(0.84, 0.76, -w * 0.05, -h * 0.09), fill=B.ramp(FIELD, tone))
    d.polygon(ring(0.66, 0.36, -w * 0.08, -h * 0.25), fill=B.ramp(FIELD, tone + 0.17))
    p = rnd.random()
    if p < moss:
        x, y, r = cx + rnd.uniform(-w * 0.25, w * 0.25), cy - h * 0.2, rnd.uniform(1.0, 1.9)
        d.ellipse(((x - r * 1.3) * SS, (y - r * 0.7) * SS, (x + r * 1.3) * SS, (y + r * 0.7) * SS), fill=B.rgb(rnd.choice(MOSS)))
    elif p < moss + 0.12:
        x, y, r = cx + rnd.uniform(-w * 0.25, w * 0.25), cy - h * 0.1, rnd.uniform(0.7, 1.2)
        d.ellipse(((x - r) * SS, (y - r * 0.8) * SS, (x + r) * SS, (y + r * 0.8) * SS), fill=B.rgb(rnd.choice(LICHEN)))


WALL_H = 17                  # from its foot to the middle of the caps
WALL_FRAME = (144, 56)       # four tiles and 8 px of room each side
WALL_FOOT = 36               # the foot's row
WALL_X = 8                   # where a section's first tile starts in its frame
SIDE_FRAME = (40, 144)
SIDE_X = 16                  # the wall's middle
SIDE_Y = 32                  # where its first tile's ground starts

# name -> (tiles, seed, bulge in px, lean of the top line, slumps (at tile, half width in tiles, height left))
ACROSS = {
    "Stone Wall 1": (3, 31, 2.2, 1, []),
    "Stone Wall 2": (3, 44, -1.8, 2, [(1.1, 1.0, 0.8)]),
    "Stone Wall (Low)": (3, 53, 1.4, 1, [(1.7, 1.25, 0.42)]),
    "Stone Wall (Fallen)": (4, 67, -1.6, 2, [(1.8, 1.75, 0.0), (2.6, 1.1, 0.12)]),
}
SIDES = {"Stone Wall Side 1": (8, 2.4), "Stone Wall Side 2": (15, -2.6)}


def paint_across(name):
    """A section seen from the front and above: three rough courses and a course
    of broad caps. Every course's stones start and end on the same ends (ENDS),
    where the wall is also at its full height and on its line."""
    tiles, seed, bulge, waves, slumps = ACROSS[name]
    rnd = random.Random(seed)
    lay = Image.new("RGBA", (WALL_FRAME[0] * SS, WALL_FRAME[1] * SS), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    long = tiles * TILE

    def line(x):                      # how far the wall wanders off its line
        t = min(1.0, max(0.0, x / long))
        return (math.sin(math.pi * t) * bulge + math.sin(math.tau * waves * t) * 1.3) * min(1.0, 4 * t, 4 * (1 - t))

    def level(x):
        v = 1.0
        for at, half, left in slumps:
            k = max(0.0, 1 - abs(x - at * TILE) / (half * TILE))
            v = min(v, 1 - (1 - left) * k * k * (3 - 2 * k))
        return v

    def course(out, wmin, wmax, lay_one):
        x = out
        while x < long + out - 0.1:
            w = rnd.uniform(wmin, wmax) * rnd.choice((1, 1, 1, 0.7, 1.3))
            if long + out - (x + w) < wmin * 0.8:
                w = long + out - x
            lay_one(x + w / 2, w)
            x += w

    def far(x, w):                    # the far edge of the top, over the caps
        if level(x) > 0.75:
            lump(d, rnd, WALL_X + x, WALL_FOOT + line(x) - WALL_H * level(x) - 6.5 + rnd.uniform(-1.3, 1.3), w, 7.5, 0.5)
    course(3, 9, 16, far)
    for row, out in enumerate((0, 5, -4)):
        def one(x, w, row=row):
            if level(x) > (row + 0.4) / 3.4:
                lump(d, rnd, WALL_X + x, WALL_FOOT + line(x) - 3 - row * 5.4 + rnd.uniform(-0.8, 0.8), w, rnd.uniform(5.4, 8.0),
                     0.36 + 0.05 * row + rnd.uniform(-0.13, 0.14))
        course(out, 8, 16, one)

    def cap(x, w):
        lv = level(x)
        if lv > 0.62:
            lump(d, rnd, WALL_X + x, WALL_FOOT + line(x) - WALL_H * lv - 1.5 + rnd.uniform(-1.9, 1.3), w, rnd.uniform(6.8, 9.4), 0.62 + rnd.uniform(-0.11, 0.1), moss=0.22)
    course(2, 11, 20, cap)
    if slumps and min(s[2] for s in slumps) < 0.2:
        for x, y, w in ((38, 9, 12), (56, 13, 14), (77, 7, 10), (92, 12, 9), (66, -13, 9), (48, -19, 7), (85, -16, 8)):
            lump(d, rnd, WALL_X + x, WALL_FOOT + y, w, w * 0.68, 0.5 + rnd.uniform(-0.08, 0.1), moss=0.4)
    return lay, (WALL_X - 6, WALL_X + long + 6)


def paint_side(name):
    """A section going away from us: its top, one or two stones wide, and the
    foot of its right face, in shade."""
    seed, bulge = SIDES[name]
    rnd = random.Random(seed)
    lay = Image.new("RGBA", (SIDE_FRAME[0] * SS, SIDE_FRAME[1] * SS), (0, 0, 0, 0))
    d = ImageDraw.Draw(lay)
    long, wide = 3 * TILE, 15
    steps = []
    y = 0.0
    while y < long - 0.1:
        s = rnd.uniform(5.8, 9.4)
        if long - (y + s) < 5:
            s = long - y
        steps.append((y, s))
        y += s
    for y, s in steps:
        t = (y + s / 2) / long
        x = SIDE_X + (math.sin(math.pi * t) * bulge + math.sin(math.tau * 2 * t) * 1.1) * min(1.0, 5 * t, 5 * (1 - t))
        at = SIDE_Y + y + s / 2
        for k in range(2):
            lump(d, rnd, x + wide * 0.38, at - 2.5 - k * 5.5, rnd.uniform(6, 8), rnd.uniform(6, 7.5), 0.22 + 0.05 * k)
        up = WALL_H + rnd.uniform(-1.2, 1.2)
        split = rnd.uniform(0.36, 0.64)
        if rnd.random() < 0.3:        # a through stone
            lump(d, rnd, x + rnd.uniform(-1, 1), at - up, wide * rnd.uniform(0.95, 1.12), s + 3.2, 0.6 + rnd.uniform(-0.1, 0.1), moss=0.2)
        else:
            lump(d, rnd, x - wide * (1 - split) / 2 - rnd.uniform(0, 1), at - up + rnd.uniform(-1, 1), wide * split + 1, s + 3.0, 0.62 + rnd.uniform(-0.12, 0.1), moss=0.2)
            lump(d, rnd, x + wide * split / 2 + rnd.uniform(0, 1), at - up + rnd.uniform(-1, 1), wide * (1 - split) + 1, s + 3.0, 0.5 + rnd.uniform(-0.12, 0.1), moss=0.2)
    return lay


def wall_shadow(art, dx, dy, box):
    """The wall's shadow, down and to the right, kept within the section's own
    ends (box), so it never falls on the section beside it."""
    a = art.getchannel("A")
    sh = Image.new("L", art.size, 0)
    for k in range(1, dx + 1):
        # pasted, not ImageChops.offset, which brings the far edge round again
        moved = Image.new("L", art.size, 0)
        moved.paste(a, (k, round(k * dy / dx)))
        sh = ImageChops.lighter(sh, moved)
    keep = Image.new("L", art.size, 0)
    ImageDraw.Draw(keep).rectangle(box, fill=255)
    sh = ImageChops.multiply(sh, keep)
    out = Image.new("RGBA", art.size, B.SHADOW[:3] + (0,))
    out.putalpha(sh.point(lambda v: B.SHADOW[3] if v else 0))
    out.alpha_composite(art)
    return out


WALL_LOOKS = ["default", "winter-snowy"]


def build_wall():
    fw, fh = WALL_FRAME
    sheet = Image.new("RGBA", (fw * len(ACROSS), fh * len(WALL_LOOKS)), (0, 0, 0, 0))
    for col, name in enumerate(ACROSS):
        lay, (left, right) = paint_across(name)
        art = snap(lay.resize(WALL_FRAME, Image.BOX), FIELD + MOSS + LICHEN, 0.35, 0.6)
        for row, look in enumerate(WALL_LOOKS):
            f = snow_on(art, 4, col, light=150) if look == "winter-snowy" else art
            sheet.paste(wall_shadow(f, 5, 3, (left, 0, right, fh - 1)), (col * fw, row * fh))
    return sheet


def build_side():
    fw, fh = SIDE_FRAME
    sheet = Image.new("RGBA", (fw * len(SIDES) * len(WALL_LOOKS), fh), (0, 0, 0, 0))
    for col, name in enumerate(SIDES):
        art = snap(paint_side(name).resize(SIDE_FRAME, Image.BOX), FIELD + MOSS + LICHEN, 0.35, 0.6)
        for k, look in enumerate(WALL_LOOKS):
            f = snow_on(art, 2, col, light=128) if look == "winter-snowy" else art
            sheet.paste(wall_shadow(f, 7, 2, (0, 0, fw - 1, SIDE_Y + 3 * TILE - WALL_H + 8)), ((col * len(WALL_LOOKS) + k) * fw, 0))
    return sheet


# ---------------------------------------------------------------- the tree

TREE_FRAME = (264, 300)
TREE_FOOT = (118, 276)
TREE_HEIGHT = 262


def build_tree():
    src = painting("burying-tree")
    src = src.crop(src.getchannel("A").point(lambda v: 255 if v > 120 else 0).getbbox())
    art = snap(shrunk(lift(src, 1.18, 4), TREE_FRAME, TREE_FOOT, TREE_HEIGHT), DEAD_BARK, 0.2, 0.5, cut=100)
    fx, fy = TREE_FOOT
    # A compact shadow right at the roots, and the tree's own shape laid out
    # from it, down and to the right.
    base = shade(art, [oval(fx + 10, fy - 9, 58, 11), oval(fx + 30, fy - 4, 52, 9)])
    a, b = art.getchannel("A").load(), base.load()
    for y in range(fy - 12, TREE_FRAME[1]):
        up = (y - (fy - 14)) / 0.17
        for x in range(TREE_FRAME[0]):
            sx, sy = int(x - up * 0.34), int(fy - 10 - up)
            if 0 <= sx < TREE_FRAME[0] and 0 <= sy and a[sx, sy]:
                b[x, y] = B.SHADOW
    sheet = Image.new("RGBA", (TREE_FRAME[0] * 2, TREE_FRAME[1]), (0, 0, 0, 0))
    for k, look in enumerate(WALL_LOOKS):
        f = base.copy()
        f.alpha_composite(snow_on(art, 3, 5) if look == "winter-snowy" else art)
        if look == "winter-snowy":
            f.alpha_composite(drift(TREE_FRAME, fx, fy - 3, 44, 5))
        sheet.paste(f, (k * TREE_FRAME[0], 0))
    return sheet


# ---------------------------------------------------------------- the grass

CLUMPS = [("Meadow Grass 1", 0, 34), ("Meadow Grass 2", 1, 29), ("Meadow Grass 3", 2, 30),
          ("Meadow Grass 4", 3, 24), ("Meadow Grass 5", 4, 25), ("Meadow Grass 6", 5, 35)]
GRASS_FRAME = (64, 48)
GRASS_FOOT = (32, 42)
# The village's own light wind (build.PUFF): still, then one short puff. The
# clump's upper part leans one pixel, its tips first.
GRASS_LEAN = [0, 1, 1, 2, 2, 2, 1, 1, 0]


def build_grass():
    src = parts("burying-grass")
    fw, fh = GRASS_FRAME
    n = B.FRAMES
    sheet = Image.new("RGBA", (fw * n, fh * len(CLUMPS) * len(LOOKS)), (0, 0, 0, 0))
    winter = GRASS["winter-clean"]
    for i, (_, which, height) in enumerate(CLUMPS):
        art = rooted(snap(shrunk(lift(src[which], 1.14, 3), GRASS_FRAME, GRASS_FOOT, height), winter, 0.0, 0.12, cut=84), GRASS_FOOT)
        px = art.load()
        lum = [sum(B.rgb(c)[:3]) for c in winter]
        for row, look in enumerate(LOOKS):
            still = Image.new("RGBA", GRASS_FRAME, (0, 0, 0, 0))
            sp = still.load()
            ramp = [B.rgb(c) for c in GRASS[look]]
            for y in range(fh):
                for x in range(fw):
                    if px[x, y][3]:
                        v = sum(px[x, y][:3])
                        sp[x, y] = ramp[min(range(len(lum)), key=lambda k: abs(lum[k] - v))]
            if look == "winter-snowy":
                still = snow_on(still, 1, 40 + i)
                still.alpha_composite(drift(GRASS_FRAME, GRASS_FOOT[0], GRASS_FOOT[1] - 1, height * 0.55, 40 + i))
            top = GRASS_FOOT[1] - height
            for f in range(n):
                lean = GRASS_LEAN[f - B.PUFF_AT] if f >= B.PUFF_AT else 0
                frame = still
                if lean:
                    frame = still.copy()
                    # one pixel right above two thirds, or a third, of the height
                    cut = top + int(height * (0.3 if lean == 1 else 0.55))
                    band = still.crop((0, 0, fw, cut))
                    frame.paste((0, 0, 0, 0), (0, 0, fw, cut))
                    frame.paste(band, (1, 0))
                sheet.paste(frame, (f * fw, (i * len(LOOKS) + row) * fh))
    return sheet


# ---------------------------------------------------------------- the catalog's numbers

SHEETS = {"headstones": build_headstones, "stone-wall": build_wall, "stone-wall-side": build_side,
          "dead-tree": build_tree, "meadow-grass": build_grass}


def pieces():
    """name -> (sheet, frame w, h, anchor px x, y, frames, fps, {state: (x, y)}),
    what the migration must say."""
    out = {}
    for c, s in enumerate(STONES):
        out[s.name] = ("headstones",) + STONE_FRAME + STONE_FOOT + (1, 0, {k: (c * STONE_FRAME[0], r * STONE_FRAME[1]) for r, k in enumerate(LOOKS)})
    for c, name in enumerate(ACROSS):
        # Its placement stands on the middle tile (the second of four).
        out[name] = ("stone-wall",) + WALL_FRAME + (WALL_X + 48, WALL_FOOT, 1, 0, {k: (c * WALL_FRAME[0], r * WALL_FRAME[1]) for r, k in enumerate(WALL_LOOKS)})
    for c, name in enumerate(SIDES):
        out[name] = ("stone-wall-side",) + SIDE_FRAME + (SIDE_X, SIDE_Y + 48, 1, 0, {k: ((c * 2 + r) * SIDE_FRAME[0], 0) for r, k in enumerate(WALL_LOOKS)})
    out["Dead Tree"] = ("dead-tree",) + TREE_FRAME + (TREE_FOOT[0], TREE_FOOT[1] - 8, 1, 0, {k: (r * TREE_FRAME[0], 0) for r, k in enumerate(WALL_LOOKS)})
    for i, (name, _, _) in enumerate(CLUMPS):
        out[name] = ("meadow-grass",) + GRASS_FRAME + GRASS_FOOT + (B.FRAMES, B.FPS, {k: (0, (i * len(LOOKS) + r) * GRASS_FRAME[1]) for r, k in enumerate(LOOKS)})
    return out


def sql_rows():
    """The migration's rows for the catalog, one per state."""
    rows = []
    for name, (sheet, w, h, ax, ay, n, fps, states) in pieces().items():
        for state, (x, y) in states.items():
            rows.append("('%s', '%s', '%s', %d, %d, %d, %d, %d, %d, %d, %d)" % (name, state, sheet, x, y, w, h, ax, ay, n, fps))
    return rows


def check(out_dir):
    ok = True
    for name, make in SHEETS.items():
        have, want = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA"), make()
        if have.size != want.size or have.tobytes() != want.tobytes():
            print("%s.png is not what this script paints now" % name)
            ok = False
        if want.width > 4096 or want.height > 4096:
            print("%s.png is larger than 4096 px" % name)
            ok = False
    for name, (sheet, w, h, _, _, n, _, states) in pieces().items():
        im = Image.open(os.path.join(out_dir, sheet + ".png")).convert("RGBA")
        for state, (x, y) in states.items():
            for f in range(n):
                a = im.crop((x + f * w, y, x + (f + 1) * w, y + h)).getchannel("A").point(lambda v: 255 if v == 255 else 0)
                box = a.getbbox()
                if box is None or box[0] < 1 or box[1] < 1 or box[2] > w - 1 or box[3] > h - 1:
                    print("%s %s frame %d: art on its frame's edge, or none: %s" % (name, state, f, box))
                    ok = False
                    break
    if os.path.exists(MIGRATION):
        with open(MIGRATION, encoding="utf-8") as f:
            sql = re.sub(r"\s+", " ", f.read())
        missing = [r for r in sql_rows() if r not in sql]
        for r in missing[:5]:
            print("not in the migration:", r)
        ok = ok and not missing
    print("burying ground: %s" % ("ok" if ok else "FAILED"))
    return ok


def main():
    parser = argparse.ArgumentParser(description="Make salem's burying ground pieces.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheets go (default client/assets/burying-ground)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of making them")
    parser.add_argument("--sql", action="store_true", help="print the migration's catalog rows")
    args = parser.parse_args()
    if args.sql:
        print(",\n".join(sql_rows()))
        return
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, make in SHEETS.items():
        make().save(os.path.join(args.out, name + ".png"))
        print("made", name)


if __name__ == "__main__":
    main()
