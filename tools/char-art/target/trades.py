"""LLM-1067: work clothes, worn over the everyday outfit while its wearer is at
work, and how worn a garment looks. Standing pose; {(x, y): colour}, the man's
standing grid. Colours are hex: outline, dark, middle, light.
"""
import math
import random

from wear import spans

LINEN = ("4a463e", "a9a18c", "d2cab2", "eee8d6")
BAIZE = ("16241c", "2c4a38", "3e644c", "557e62")      # a shopkeeper's green baize
LEATHER = ("24140c", "4c2e1c", "6c442a", "8c5e3c")
TAN = ("3a2414", "7a5230", "9c7046", "b88c5e")
ARM_E = {(x, y) for y in range(21, 39) for x in range(12, 20)}      # the near arm, side on


def cloth(m, tones, folds=(), clear=()):
    out, dark, mid, light = tones
    f = {}
    for x, y in m:
        if (x, y) in clear:
            continue
        edge = any(q not in m for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))
        f[(x, y)] = out if edge else light if x < 13 and (x - 1, y) in m and x in (min(a for a, b in m if b == y) + 1,) else mid
        for fx, y0 in folds:
            if not edge and y >= y0:
                if x == fx:
                    f[(x, y)] = dark
                elif x == fx - 1:
                    f[(x, y)] = light
        if not edge and x > 20:
            f[(x, y)] = dark
    return f


HEM = [0, 0, 0, 1, 0, 0, 1, 1, 2, 2]       # the hem rises to the sides, not ruler-straight


def apron(facing, tones=LINEN, bib=False, hem=54, pocket=False):
    """Tied at the waist, to below the knee; with a bib, up to the chest."""
    f = {}
    if facing == "south":
        rows = [(8, 23)] * 4 + [(7, 24)] * (hem - 40)
        m = {(x, y) for x, y in spans(rows, 37) if y <= hem - HEM[abs(x - 15) % 10]}
        f = cloth(m, tones, [(11, 42), (19, 41)])
        for x in range(8, 24):
            f[(x, 38)] = tones[1]
        if bib:
            f.update(cloth(spans([(11, 20)] * 12, 26), tones, [(18, 30)]))
            for i in range(5):                               # the straps
                for x in (11 - (i < 2) + i // 2, 20 + (i < 2) - i // 2):
                    f[(x, 25 - i)] = tones[1]
        if pocket:
            for x in range(10, 22):
                f[(x, 43)] = tones[0]
            for y in range(43, 49):
                f[(10, y)] = f[(21, y)] = f[(15, y)] = tones[0]
            for x in range(10, 22):
                f[(x, 48)] = tones[0]
    elif facing == "east":
        m = {(x, y) for x, y in spans([(13, 22)] * 5 + [(12, 22)] * 5 + [(12, 21)] * (hem - 46), 37)
             if y <= hem - HEM[abs(x - 19) % 10]}
        f = cloth(m, tones, [(15, 43), (19, 41)], ARM_E)
        for x in range(9, 22):
            if (x, 38) not in ARM_E:
                f[(x, 37)], f[(x, 38)] = tones[2], tones[0]
        if bib:
            f.update(cloth(spans([(19, 22)] * 11, 26), tones, (), ARM_E))
            for i in range(4):
                f[(20 - i // 2, 25 - i)] = tones[1]
    else:
        for x in range(8, 24):
            f[(x, 37)], f[(x, 38)] = tones[2], tones[0]
        for dx, dy in ((-3, -1), (-2, -2), (-1, -1), (1, -1), (2, -2), (3, -1), (-2, 0), (2, 0), (-1, 1), (-2, 2), (-2, 3), (1, 1), (2, 2), (2, 3)):
            f[(15 + dx, 38 + dy)] = tones[3]                 # the bow
        if bib:
            for i in range(15):                              # crossed straps
                for x in (10 + i * 10 // 14, 21 - i * 10 // 14):
                    f[(x, 22 + i)] = tones[1]
                    f[(x + 1, 22 + i)] = tones[2]
    return f


def tavern(facing):
    return apron(facing)


def shop(facing):
    return apron(facing, BAIZE, bib=True)


def gauntlets(facing):
    """Long leather gloves to the elbow."""
    if facing == "east":
        rows = [(30, 12, 18), (31, 12, 18), (32, 12, 18), (33, 13, 18), (34, 13, 18), (35, 14, 18), (36, 14, 19), (37, 14, 19)]
        sides = [rows]
    else:
        left = [(29, 1, 6), (30, 1, 6), (31, 1, 6), (32, 2, 6), (33, 2, 6), (34, 2, 6), (35, 2, 5), (36, 2, 6), (37, 2, 5), (38, 3, 4)]
        sides = [left, [(y, 31 - b, 31 - a) for y, a, b in left]]
    f = {}
    for rows in sides:
        for y, a, b in rows:
            for x in range(a, b + 1):
                f[(x, y)] = TAN[0] if x in (a, b) or y == rows[0][0] + 2 else TAN[3] if x < a + 2 and y < rows[0][0] + 2 else TAN[2] if x < (a + b) / 2 else TAN[1]
    return f


def smith(facing):
    """A heavy leather apron with a bib, scorched at the hem, and gauntlets."""
    f = apron(facing, LEATHER, bib=True, hem=57)
    for q in ((10, 52), (11, 53), (17, 50), (18, 50), (18, 51), (14, 54), (20, 53)):
        if f.get(q) in LEATHER[1:]:
            f[q] = LEATHER[0]
    f.update(gauntlets(facing))
    return f


def wright(facing):
    """A carpenter's short leather apron with pockets, a rule and a chisel in
    them."""
    f = apron(facing, TAN, hem=50, pocket=True)
    if facing == "south":
        for y in range(39, 44):
            f[(12, y)] = "b8b8bc"
            f[(13, y)] = "6a6c71"
            f[(18, y)] = "d8b45a"
        f[(12, 38)] = f[(13, 38)] = f[(12, 39)] = f[(13, 39)] = "74512f"
    return f


# ---- wear ----------------------------------------------------------------------
#
# It has to read at game size, where a villager is 64 px tall: so big patches of
# plainly different cloth, colours gone drab, and a hem torn enough to change the
# outline. Each is (x, y, width, height) on the standing grid, worst last.

PATCH = {
    "south": {"shirt": [(1, 25, 5, 5), (26, 26, 5, 5)], "breeches": [(8, 40, 7, 6), (17, 41, 7, 5)], "waistcoat": [(17, 30, 7, 7), (8, 24, 6, 6)],
              "skirt": [(16, 43, 7, 9), (7, 50, 7, 8)], "bodice": [(17, 25, 5, 6)], "cloak": [(2, 40, 8, 9), (23, 30, 7, 8)], "cape": [(3, 24, 8, 6), (22, 26, 7, 5)],
              "stockings": [(8, 50, 7, 5)]},
    "east": {"shirt": [(13, 26, 5, 5)], "breeches": [(11, 40, 8, 6)], "waistcoat": [(9, 30, 3, 7), (19, 25, 3, 5)], "skirt": [(10, 44, 8, 8), (8, 54, 7, 5)],
             "bodice": [(9, 26, 3, 5)], "cloak": [(8, 40, 7, 9), (10, 27, 6, 6)], "cape": [(8, 24, 8, 6)], "stockings": [(12, 50, 6, 5)]},
    "north": {"shirt": [(26, 25, 5, 5), (1, 26, 5, 5)], "breeches": [(16, 40, 8, 6), (8, 41, 6, 5)], "waistcoat": [(9, 25, 8, 8), (17, 31, 6, 6)],
              "skirt": [(8, 43, 8, 9), (19, 50, 7, 8)], "bodice": [(16, 24, 6, 7)], "cloak": [(17, 36, 9, 10), (4, 26, 8, 8)], "cape": [(18, 24, 8, 6)],
              "stockings": [(17, 50, 7, 5)]},
}
TORN = {"skirt": 7, "cloak": 9, "cape": 4, "waistcoat": 2, "breeches": 2}      # how deep a threadbare hem tears


# Scraps of cloth: middle, shaded. Pale ones for dark clothes, dark for pale.
SCRAPS = ([((196, 176, 138), (166, 146, 110)), ((164, 128, 92), (134, 102, 72)), ((150, 150, 136), (122, 122, 110))],
          [((128, 96, 68), (100, 74, 52)), ((104, 96, 84), (80, 74, 64)), ((140, 112, 78), (112, 88, 60))])


def patch(px, dark, x0, y0, w, h, mean, seed):
    """A scrap sewn on: a cut-out with no straight side, lying askew, its lower
    edge in shade and a few loose stitches round it."""
    rnd = random.Random(seed)
    cx, cy = x0 + (w - 1) / 2, y0 + (h - 1) / 2
    tilt = math.radians(rnd.choice((-24, -16, 14, 22)))      # never square to the cloth
    rim = []
    for sx, sy in ((-1, -1), (1, -1), (1, 1), (-1, 1)):
        x, y = sx * (w - 1) / 2 * rnd.uniform(0.8, 1.15), sy * (h - 1) / 2 * rnd.uniform(0.8, 1.15)
        rim.append((cx + x * math.cos(tilt) - y * math.sin(tilt), cy + x * math.sin(tilt) + y * math.cos(tilt)))
    inside = set()
    for y in range(y0 - 2, y0 + h + 2):
        for x in range(x0 - 2, x0 + w + 2):
            odd = False
            for (ax, ay), (bx, by) in zip(rim, rim[1:] + rim[:1]):
                if (ay > y) != (by > y) and x < ax + (y - ay) * (bx - ax) / (by - ay):
                    odd = not odd
            if odd and px[x, y][3] and (x, y) not in dark:
                inside.add((x, y))
    inside = {(x, y) for x, y in inside                      # corners worn soft
              if sum(q in inside for q in ((x - 1, y), (x + 1, y), (x, y - 1), (x, y + 1))) > 1}
    cloth, shade = rnd.choice(SCRAPS[0 if mean < 128 else 1])
    for x, y in inside:
        low = (x, y + 1) not in inside or (x + 1, y) not in inside
        px[x, y] = (shade if low else cloth) + (255,)
    thread = tuple(round(v * 0.45) for v in shade)
    edge = sorted(((x, y) for x, y in inside if any(q not in inside for q in ((x - 1, y), (x + 1, y), (x, y - 1), (x, y + 1)))),
                  key=lambda q: math.atan2(q[1] - cy, q[0] - cx))
    for x, y in edge[rnd.randrange(3)::5]:                   # a few stitches over its edge
        px[x, y] = thread + (255,)


def weather(im, name, facing, level, ox=48, oy=26):
    """A recoloured garment layer (an image) at a level of wear: 0 new, 1 worn,
    2 threadbare."""
    if not level or name.startswith(("hat", "spect", "belt", "gloves")) and level < 2:
        return im
    out = im.copy()
    px = out.load()
    dark = {(x, y) for y in range(out.height) for x in range(out.width) if px[x, y][3] and sum(px[x, y][:3]) < 150}
    body = [px[x, y] for y in range(out.height) for x in range(out.width) if px[x, y][3] and (x, y) not in dark]
    if not body:
        return im
    mean = sum(sum(c[:3]) for c in body) / len(body) / 3
    dust = (168, 150, 122)
    fade = 0.45 if level == 1 else 0.72
    for y in range(out.height):
        for x in range(out.width):
            c = px[x, y]
            if c[3] and (x, y) not in dark:
                px[x, y] = tuple(round(v * (1 - fade) + (mean * 0.55 + d * 0.45) * fade) for v, d in zip(c[:3], dust)) + (255,)
    for k, (sx, sy, w, h) in enumerate(PATCH[facing].get(name, [])[:level]):
        patch(px, dark, ox + sx, oy + sy, w, h, mean, sx * 7 + sy * 3 + k)
    if level == 2 and name in TORN:
        deep = TORN[name]
        low = {}
        for y in range(out.height):
            for x in range(out.width):
                if px[x, y][3]:
                    low[x] = y
        hem = max(low.values())
        cut = {x: round(deep * (0, .3, .7, 1, .6, .2, 0, .4, .9, .5, .1)[(x * 1) % 11]) for x in low}
        for x, y1 in low.items():
            if y1 < hem - 4:
                continue
            for y in range(y1 - cut[x] + 1, y1 + 1):
                px[x, y] = (0, 0, 0, 0)
            if cut[x] and px[x, y1 - cut[x]][3]:
                px[x, y1 - cut[x]] = (40, 30, 24, 255)
    return out
