"""LLM-1071: the ducks, the hen and rooster, and the sheep, drawn at final size
like the cow (cow.py): big heads, big low eyes, round bodies. Feet on row 63.
Tones run dark to light; every view is a function -> {(x, y): colour}.
"""
import math

from cow import EYE, PINK, WHITE, ball, egg, mix
from wear import ellipse
from work import _edge

BILL = ("6a3410", "c8741e", "e89a34", "f6bc5c")
RED = ("5a1414", "a82c24", "cc4434", "e46a54")


def eye(f, x, y, blink=False, w=3, h=4):
    """A big dark eye with two glints; (x, y) its top left."""
    if blink:
        for i in range(w):
            f[(x + i, y + h - 2)] = EYE
        return
    for j in range(h):
        for i in range(w):
            f[(x + i, y + j)] = EYE
    f[(x, y)] = f[(x, y + 1)] = WHITE
    f[(x + w - 1, y + h - 1)] = "8a827c"


def foot(f, x, top, y, tones, toes=3, ahead=1):
    for yy in range(top, y):
        f[(x, yy)] = tones[1]
        f[(x + 1, yy)] = tones[2]
    for i in range(-1, toes):
        f[(x + i + ahead - 1, y)] = tones[0] if i in (-1, toes - 1) else tones[2]


# ---- ducks ---------------------------------------------------------------------

# outline; head, body, wing tones dark to light; a white ring on the neck
DUCKS = {
    "mallard": ("1c2420", ("1c4a34", "286848", "3a8a5c", "5cae78"), ("8a7a68", "a89884", "c4b6a0", "dcd0bc"), ("5c4c40", "7a6858", "94826e"), True),
    "silver": ("3a3c44", ("8c90a0", "a8acb8", "c2c6d0", "dcdfe6"), ("9a9eac", "b6bac4", "d0d3da", "e8eaee"), ("6c7080", "868a98", "a2a6b2"), False),
    "yellow": ("6a4a10", ("d8a428", "ecc044", "f8d868", "feeca0"), ("d49e24", "e8ba3e", "f6d260", "fce894"), ("b88418", "d09c28", "e4b43c"), False),
    "brown": ("2e1c10", ("5c3c24", "78523a", "94694c", "b08464"), ("b09878", "ccb898", "e4d6bc", "f4ecda"), ("5c3c24", "78523a", "94694c"), False),
}


def duck_east(coat="mallard", feet=(0, 0), nod=0, bob=0, swim=False, blink=False):
    o, head, body, wing, ring = DUCKS[coat]
    f, b = {}, -bob
    if not swim:
        foot(f, 16 + feet[1], 58, 62 - (2 if feet[1] > 1 else 0), BILL[:3])
        foot(f, 11 + feet[0], 58, 63 - (2 if feet[0] > 1 else 0), BILL[1:])
    m = egg(14, 51 + b, 11, 7) | egg(5, 47 + b, 3, 3) | egg(3, 45 + b, 1, 2) | egg(20, 48 + b, 5, 6)
    ball(f, m, body, 14, 51 + b, 12, 8, o)
    w = egg(12, 50 + b, 7, 4) | egg(6, 51 + b, 3, 2)
    ball(f, w, wing, 12, 50 + b, 8, 4, mix(o, wing[0], 0.4))
    for x in range(7, 12):
        f[(x, 52 + b)] = "3c5ea8" if coat == "mallard" else wing[2]
    hx, hy = 22 + nod, 39 + b
    ball(f, egg(hx - 1, hy + 6, 4, 4), head if not ring else (body[2],) * 4, hx, hy + 5, 5, 5, o, head[0])
    ball(f, egg(hx, hy, 7, 7), head, hx, hy, 7, 7, o)
    if ring:
        for x in range(hx - 5, hx + 4):
            f[(x, hy + 8)] = "f4f0e4"
            f[(x, hy + 7)] = "dcd6c6" if x in (hx - 5, hx + 3) else "ffffff"
    bill = {(hx + 6 + i, hy + 1 + j) for i in range(6) for j in range(4) if not (i > 4 and j in (0, 3))}
    ball(f, bill, BILL[1:], hx + 8, hy + 2, 4, 2, BILL[0])
    for i in range(2, 5):
        f[(hx + 6 + i, hy + 3)] = BILL[1]
    eye(f, hx + 2, hy - 2, blink)
    return _float(f) if swim else f


def _float(f):
    """On water: nothing shows below the waterline."""
    return {(x, y + 4): c for (x, y), c in f.items() if y <= 55}


def duck_south(coat="mallard", feet=(0, 0), sway=0, bob=0, swim=False, blink=False):
    o, head, body, wing, ring = DUCKS[coat]
    f, b = {}, -bob
    if not swim:
        foot(f, 8, 58, 63 - feet[0], BILL[1:], 3, 0)
        foot(f, 15, 58, 63 - feet[1], BILL[1:], 3, 1)
    cx = 12 + sway
    for s in (-1, 1):
        ball(f, egg(cx + s * 8, 51 + b, 3, 5), wing, cx + s * 8, 51 + b, 3, 5, o)
    ball(f, egg(cx, 52 + b, 9, 8), body, cx, 52 + b, 9, 8, o)
    if ring:
        ball(f, egg(cx, 48 + b, 5, 2), ("e4dccc", "f4f0e4", "f4f0e4", "ffffff"), cx, 48 + b, 5, 2)
    hy = 40 + b
    ball(f, egg(cx, hy, 8, 7), head, cx, hy, 8, 7, o)
    for y, half in ((2, 2), (3, 3), (4, 4), (5, 4), (6, 3)):   # the bill, broad and flat
        for x in range(-half, half + 1):
            f[(cx + x, hy + y)] = BILL[0] if y == 6 or (abs(x) == half and y > 3) else BILL[3] if y < 4 and x < 1 else BILL[2]
    eye(f, cx - 6, hy - 2, blink)
    eye(f, cx + 4, hy - 2, blink)
    return _float(f) if swim else f


def duck_north(coat="mallard", feet=(0, 0), sway=0, bob=0, swim=False, blink=False):
    o, head, body, wing, ring = DUCKS[coat]
    f, b = {}, -bob
    if not swim:
        foot(f, 8, 58, 62 - feet[0], BILL[:3], 3, 0)
        foot(f, 15, 58, 62 - feet[1], BILL[:3], 3, 1)
    cx = 12 + sway
    ball(f, egg(cx, 40 + b, 8, 7), head, cx, 40 + b, 8, 7, o)
    if ring:
        for x in range(cx - 5, cx + 6):
            f[(x, 46 + b)] = "f4f0e4"
    ball(f, egg(cx, 52 + b, 9, 8), body, cx, 52 + b, 9, 8, o)
    for s in (-1, 1):
        ball(f, egg(cx + s * 5, 51 + b, 4, 6), wing, cx + s * 5, 51 + b, 4, 6, mix(o, wing[0], 0.3))
    ball(f, egg(cx, 55 + b, 3, 3) | egg(cx, 58 + b, 1, 1), body, cx, 55 + b, 3, 4, o)
    return _float(f) if swim else f


def duck_walk(facing, coat="mallard"):
    out = []
    for i in range(6):
        up = ((2, 0), (1, 0), (0, 0), (0, 2), (0, 1), (0, 0))[i]
        if facing == "east":
            step = ((3, -2), (1, -1), (-1, 1), (-2, 3), (-1, 1), (1, -1))[i]
            f = duck_east(coat, step, nod=(0, 1, 1, 0, 1, 1)[i], bob=(0, 1, 0, 0, 1, 0)[i])
        else:
            f = (duck_south if facing == "south" else duck_north)(coat, up, sway=(1, 1, 0, -1, -1, 0)[i])
        out.append((f, 140))
    return out


def duck_swim(facing, coat="mallard"):
    fn = {"east": duck_east, "south": duck_south, "north": duck_north}[facing]
    return [(fn(coat, swim=True, bob=b, blink=k), 420) for b, k in ((0, False), (1, False), (0, False), (1, True))]


# ---- chickens ------------------------------------------------------------------

HENS = {
    "hen": ("5a4026", ("d0b48c", "e6d0ac", "f4e6ca", "fcf6e8"), ("b8956a", "d2b288", "e4caa4"), ("b8956a", "d2b288", "e4caa4"), 1.0),
    "rooster": ("241c20", ("8c8890", "aeaab2", "ccc8ce", "e6e4e8"), ("4a4650", "625e68", "7c7884"), ("1c3c34", "2c5a4c", "447c68"), 1.0),
}
HACKLE = ("8a4a18", "b86c28", "dc9440", "f0b868")


def comb(f, x, y, big):
    """Red points along the crown."""
    n = 4 if big else 3
    m = set()
    for i in range(n):
        m |= ellipse(x + i * 3, y - (1 if 0 < i < n - 1 else 0) - (1 if big else 0), 1.3, 3.4 if big else 2.2)
    m |= {(x + i, y + 1 + j) for i in range(0, n * 3 - 2) for j in range(2)}
    ball(f, m, RED[1:], x + 4, y, 6, 4, RED[0])


def hen_east(kind="hen", feet=(0, 0), nod=0, bob=0, peck=0, blink=False):
    o, body, wing, tail, _ = HENS[kind]
    cock = kind == "rooster"
    f, b = {}, -bob
    foot(f, 17 + feet[1], 57, 62 - (2 if feet[1] > 1 else 0), BILL[:3])
    foot(f, 12 + feet[0], 57, 63 - (2 if feet[0] > 1 else 0), BILL[1:])
    if cock:                                                 # the sickle feathers
        for rx, ry, fall, wide in ((11, 13, 1.0, 2.3), (9, 10, 0.9, 2.2), (7, 6, 0.8, 2.2)):
            plume = set()
            for t in range(0, 25):                           # up from the rump, over, and down to a point
                a = math.pi * fall * t / 24
                plume |= ellipse(7 - rx / 2 + rx / 2 * math.cos(a) - t / 24 * 2, 45 + b - ry * math.sin(a) + t / 24 * 3, wide - t / 24 * 1.1, wide - t / 24 * 0.9)
            ball(f, plume, tail, 3, 38 + b, 9, 10, o)
    else:
        ball(f, egg(3, 43 + b, 3, 5) | egg(6, 45 + b, 4, 5), tail, 4, 43 + b, 5, 6, o)
    m = egg(14, 50 + b, 11, 8) | egg(19, 46 + b, 6, 7)
    ball(f, m, body, 14, 50 + b, 12, 9, o)
    ball(f, egg(12, 50 + b, 6, 4) | egg(8, 52 + b, 3, 2), wing, 12, 50 + b, 7, 4, mix(o, wing[0], 0.4))
    if cock:
        for x, y in m:
            if (x * 5 + y * 3) % 11 == 0 and f.get((x, y)) in body:
                f[(x, y)] = "5a5660"
    hx, hy = (22 + nod, 36 + b) if not peck else (25 + peck, 50)
    if peck:
        ball(f, egg(22, 47, 5, 5), HACKLE if cock else body, 22, 47, 5, 5, o, body[0])
    else:
        ball(f, egg(hx - 1, hy + 7, 5, 5), HACKLE if cock else body, hx - 1, hy + 6, 5, 6, o, (HACKLE if cock else body)[0])
    comb(f, hx - 4, hy - 7, cock)
    ball(f, egg(hx, hy, 6, 6), HACKLE if cock else body, hx, hy, 6, 6, o)
    ball(f, ellipse(hx + 4, hy + 6, 1.9, 2.9 if cock else 2.1), RED[1:], hx + 4, hy + 5, 2, 3, RED[0])
    beak = {(hx + 6 + i, hy + 1 + j) for i in range(4) for j in range(3) if not (i > 1 and j != 1) or i < 2}
    ball(f, beak, BILL[1:], hx + 7, hy + 1, 3, 2, BILL[0])
    f[(hx - 1, hy + 2)] = PINK[2]
    eye(f, hx + 1, hy - 2, blink)
    return f


def hen_south(kind="hen", feet=(0, 0), sway=0, bob=0, blink=False, peck=0, north=False):
    o, body, wing, tail, _ = HENS[kind]
    cock = kind == "rooster"
    f, b = {}, -bob
    foot(f, 8, 57, 63 - feet[0], BILL[1:], 3, 0)
    foot(f, 15, 57, 63 - feet[1], BILL[1:], 3, 1)
    cx = 12 + sway
    top = egg(cx, 36 + b, 6, 8) if cock else egg(cx, 41 + b, 5, 5)
    if not north:
        ball(f, top, tail, cx, 37 + b, 6, 8, o)
    hy = 37 + b + peck * 6

    def head():
        comb(f, cx - 3 - (1 if cock else 0), hy - 7, cock)
        ball(f, egg(cx, hy, 7, 6), HACKLE if cock else body, cx, hy, 7, 6, o)
        if north:
            return
        ball(f, egg(cx, hy + 3, 2, 1) | {(cx, hy + 5)}, BILL[1:], cx, hy + 3, 2, 2, BILL[0])
        for y in range(3 if cock else 2):                    # the wattle
            f[(cx - 1, hy + 6 + y)] = RED[1]
            f[(cx, hy + 6 + y)] = f[(cx + 1, hy + 6 + y)] = RED[2]
        eye(f, cx - 5, hy - 2, blink)
        eye(f, cx + 3, hy - 2, blink)
    if north:
        head()
    for s in (-1, 1):
        ball(f, egg(cx + s * 8, 50 + b, 3, 5), wing, cx + s * 8, 50 + b, 3, 5, o)
    m = egg(cx, 50 + b, 9, 9)
    ball(f, m, body, cx, 50 + b, 9, 9, o)
    if cock:
        for x, y in m:
            if (x * 5 + y * 3) % 11 == 0 and f.get((x, y)) in body:
                f[(x, y)] = "5a5660"
        ball(f, egg(cx, 45 + b, 7, 4), HACKLE, cx, 45 + b, 7, 5, None)
    if north:
        if cock:
            for dx in (-4, 4, 0):
                ball(f, egg(cx + dx, 46 + b + abs(dx) // 2, 2, 8), tail, cx + dx, 46 + b, 3, 8, o)
        else:
            ball(f, egg(cx, 47 + b, 4, 5), tail, cx, 46 + b, 5, 8, o)
    else:
        head()
    return f


def hen_walk(facing, kind="hen"):
    out = []
    for i in range(6):
        if facing == "east":
            step = ((3, -2), (1, -1), (-1, 1), (-2, 3), (-1, 1), (1, -1))[i]
            f = hen_east(kind, step, nod=(0, 2, 1, 0, 2, 1)[i], bob=(0, 1, 0, 0, 1, 0)[i])
        else:
            up = ((2, 0), (1, 0), (0, 0), (0, 2), (0, 1), (0, 0))[i]
            f = hen_south(kind, up, sway=(1, 0, 0, -1, 0, 0)[i], north=facing == "north")
        out.append((f, 140))
    return out


def hen_idle(facing, kind="hen"):
    """Looking round, then pecking at the ground."""
    if facing == "east":
        return [(hen_east(kind), 500), (hen_east(kind, blink=True), 160), (hen_east(kind), 300), (hen_east(kind, peck=1), 180),
                (hen_east(kind, peck=3), 140), (hen_east(kind, peck=1), 180)]
    return [(hen_south(kind, north=facing == "north"), 600), (hen_south(kind, blink=True, north=facing == "north"), 160),
            (hen_south(kind, sway=1, north=facing == "north"), 400)]


# ---- sheep ---------------------------------------------------------------------

WOOL = ("8a7c68", "c8bca4", "e0d6c2", "f0e9da", "fbf8f0")
FACE = ("3a2c26", "6a5448", "84695a", "9c8070", "b29684")


def wool(f, cx, cy, rx, ry, lobes):
    """A fleece: round tufts about an oval, small curls inside."""
    m = egg(cx, cy, rx, ry)
    for k in range(lobes):
        t = (k + 0.5) * 2 * math.pi / lobes
        m |= ellipse(cx + rx * 0.94 * math.cos(t), cy + ry * 0.92 * math.sin(t), 5.2, 4.6)
    ball(f, m, WOOL[1:], cx, cy, rx + 3, ry + 3, WOOL[0])
    for k, (x, y) in enumerate((cx + dx, cy + dy) for dy in range(-ry + 2, ry, 6) for dx in range(-rx + 2 + (dy // 6 % 2) * 4, rx, 8)):
        for q in ((0, 0), (1, 1), (2, 1), (3, 0)):           # a curl
            p = (x + q[0], y + q[1])
            if f.get(p) in WOOL[2:]:
                f[p] = WOOL[WOOL.index(f[p]) - 1]
    return m


def sheep_leg(f, x, top, y, far=False, reach=0):
    n = y - top
    for yy in range(top, y + 1):
        at = x + round(reach * (yy - top) / n)
        for i in range(5):
            f[(at + i, yy)] = FACE[0] if i in (0, 4) or yy > y - 2 else FACE[1] if far or i == 3 else FACE[2]


def sheep_face(f, hx, hy, blink, chew):
    for dx in (-7,):                                         # the near ear
        ball(f, egg(hx + dx, hy - 2, 5, 2) | egg(hx + dx - 1, hy - 1, 3, 3), FACE[1:], hx + dx, hy - 2, 5, 3, FACE[0])
    m = egg(hx, hy, 7, 8) | egg(hx + 4, hy + 4, 6, 5)
    ball(f, m, FACE[1:], hx, hy, 8, 9, FACE[0])
    ball(f, egg(hx - 2, hy - 8, 5, 3) | egg(hx + 2, hy - 8, 3, 2), WOOL[1:], hx - 1, hy - 8, 6, 4, WOOL[0])
    f[(hx + 8, hy + 3)] = f[(hx + 9, hy + 4)] = FACE[0]
    for i in range(4):
        f[(hx + 5 + i, hy + 6 + chew)] = FACE[0]
    for i in range(2):
        f[(hx - 2 + i, hy + 4)] = PINK[1]
    eye(f, hx + 1, hy - 3, blink, 4, 5)


def sheep_east(legs=(0, 0, 0, 0), bob=0, graze=0, chew=0, blink=False):
    """legs: how far ahead each hoof is: near fore, near hind, far fore, far hind."""
    f, b = {}, -bob
    up = [1 if v == 99 else 0 for v in legs]
    reach = [1 if v == 99 else v for v in legs]
    sheep_leg(f, 35, 50, 62 - 2 * up[2], True, reach[2])
    sheep_leg(f, 14, 50, 62 - 2 * up[3], True, reach[3])
    sheep_leg(f, 30, 50, 63 - 2 * up[0], False, reach[0])
    sheep_leg(f, 9, 50, 63 - 2 * up[1], False, reach[1])
    ball(f, egg(2, 41 + b, 3, 3), WOOL[1:], 2, 41 + b, 3, 3, WOOL[0])
    wool(f, 22, 42 + b, 18, 11, 13)
    if graze:
        sheep_face(f, 45, 52, blink, chew)
    else:
        sheep_face(f, 44, 34 + b, blink, chew)
    return f


def sheep_south(lift=(0, 0), bob=0, chew=0, blink=False):
    f, b = {}, -bob
    sheep_leg(f, 10, 50, 63 - lift[0])
    sheep_leg(f, 24, 50, 63 - lift[1])
    cx = 19
    wool(f, cx, 41 + b, 15, 12, 12)
    hy = 41 + b
    for s in (-1, 1):
        ball(f, egg(cx + s * 11, hy - 2, 4, 2) | egg(cx + s * 12, hy - 1, 2, 2), FACE[1:], cx + s * 11, hy - 2, 5, 3, FACE[0])
    ball(f, egg(cx, hy, 9, 9) | egg(cx, hy + 5, 6, 5), FACE[1:], cx, hy, 9, 10, FACE[0])
    ball(f, egg(cx - 3, hy - 8, 4, 3) | egg(cx + 3, hy - 8, 4, 3) | egg(cx, hy - 7, 5, 3), WOOL[1:], cx, hy - 8, 8, 4, WOOL[0])
    f[(cx - 1, hy + 5)] = f[(cx, hy + 6)] = f[(cx + 1, hy + 5)] = FACE[0]
    for x in (-2, -1, 1, 2):
        f[(cx + x, hy + 7 + chew)] = FACE[0]
    eye(f, cx - 7, hy - 2, blink, 4, 5)
    eye(f, cx + 4, hy - 2, blink, 4, 5)
    return f


def sheep_north(lift=(0, 0), bob=0, flick=0, **_):
    f, b = {}, -bob
    cx = 19
    for s in (-1, 1):
        ball(f, egg(cx + s * 11, 30 + b, 4, 2), FACE[1:], cx + s * 11, 30 + b, 5, 3, FACE[0])
    ball(f, egg(cx, 29 + b, 8, 6), WOOL[1:], cx, 29 + b, 8, 6, WOOL[0])
    sheep_leg(f, 10, 50, 63 - lift[0])
    sheep_leg(f, 24, 50, 63 - lift[1])
    wool(f, cx, 42 + b, 15, 12, 12)
    ball(f, egg(cx + flick, 45 + b, 3, 5), WOOL[1:], cx, 45 + b, 3, 5, WOOL[0])
    return f


def sheep_walk(facing):
    out = []
    cyc = (3, 1, -1, -3, 99, 2)
    for i in range(6):
        if facing == "east":
            f = sheep_east([cyc[(i + k) % 6] for k in (4, 0, 1, 3)], bob=1 if i % 3 == 1 else 0)
        else:
            up = ((0, 0), (2, 0), (2, 0), (0, 0), (0, 2), (0, 2))[i]
            f = (sheep_south if facing == "south" else sheep_north)(up, bob=1 if i % 3 == 1 else 0)
        out.append((f, 140))
    return out


def sheep_idle(facing):
    if facing == "east":
        return [(sheep_east(graze=1, chew=c, blink=k), 350) for c, k in ((0, 0), (1, 0), (0, 0), (1, 0), (0, 1))]
    if facing == "south":
        return [(sheep_south(chew=c, blink=k), 350) for c, k in ((0, 0), (1, 0), (0, 0), (1, 0), (0, 1))]
    return [(sheep_north(flick=t), 350) for t in (0, 1, -1, 0, 0)]
