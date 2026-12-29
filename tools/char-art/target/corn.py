"""LLM-1622: Moses's corn through the year (LLM-1623, "The corn's year"), and the cob that an
animal drops when it goes home: the money of the game.

- spring: shoots, and holes where the seed was pulled up
- summer: a clump higher than a deer, and stubs
- autumn: a shock, tied and dry, and what is left when it has come apart
- winter: the crib, from full to empty

In the first three each picture is one of the sheaves that the player looks after. The crib
holds all of them. The ground on row 63, the middle on column 20.
"""
import math

from cow import ball, egg, mix
from field import _fill, _stroke
from work import _edge

MID = 20
# outline, dark, middle, light, highlight: late in the summer, green going to gold
LEAF = ("1e2c10", "4a6420", "6c8a2c", "92ac3c", "bccc58")
DRY = ("3a2c10", "8a7228", "b09a3c", "d0ba58", "e8d684")
HUSK = ("5a5a1c", "98a040", "bcc45c", "dce088")
GRAIN = ("7a4a08", "d8961c", "f4c030", "fce070")
TASSEL = ("5a3c14", "a87c34", "d4aa58")


def _ear(f, base, tip, r, tone=None, husk=0.0, leaves=(), stalk=False):
    """An ear of corn from its base to its tip: slender, widest under the middle, the kernels in
    rows. husk: how much of its length is still wrapped. leaves: husk leaves that have come
    away, each (side, length, how far it bends back)."""
    tone = tone or GRAIN
    (bx, by), (tx, ty) = base, tip
    long = math.hypot(tx - bx, ty - by)
    ux, uy = (tx - bx) / long, (ty - by) / long              # along it
    vx, vy = -uy, ux                                         # across it
    if vy > 0:                                               # the side in the light has v < 0
        vx, vy = -vx, -vy
    vx, vy = -vx, -vy

    def half(u):
        t = max(0.0, min(1.0, u / long))
        return r * (0.72 + 0.28 * math.sin(math.pi * min(1, t * 1.5))) * (1 - max(0, t - 0.55) ** 2 * 2.7)
    ear = {}
    for x in range(math.floor(min(bx, tx) - r - 2), math.ceil(max(bx, tx) + r + 3)):
        for y in range(math.floor(min(by, ty) - r - 2), math.ceil(max(by, ty) + r + 3)):
            u, v = (x - bx) * ux + (y - by) * uy, (x - bx) * vx + (y - by) * vy
            if -0.5 <= u <= long + 0.3 and abs(v) <= half(u) + 0.3:
                ear[(x, y)] = (u, v / max(0.6, half(u)))
    for q, (u, v) in ear.items():
        if _edge(ear, q):
            f[q] = tone[0]
            continue
        lit = 3 if v < -0.35 else 2 if v < 0.45 else 1
        row = round(v * r / 2)                               # a dark dot between the kernels, set off row by row
        gap = round(u + row * 1.5) % 3 == 0
        f[q] = tone[max(1, lit - 1)] if gap and r > 2.2 else tone[lit]
        if u < long * husk:
            f[q] = HUSK[3] if v < -0.3 else HUSK[2] if v < 0.4 else HUSK[1]
    if stalk:
        for q in _stroke([(bx - ux, by - uy, 1.2), (bx - ux * 3, by - uy * 3, 1)]):
            f[q] = HUSK[0] if (q[0] + q[1]) % 2 else "c8b47c"
    for side, reach, back in leaves:
        pts = []
        for i in range(8):
            t = i / 7
            u = reach * t * (1 - back * t)
            w = side * (r * 0.75 + reach * 0.62 * t ** 1.4)
            pts.append((bx + ux * u + vx * w, by + uy * u + vy * w, 1.35 * math.sin(math.pi * (0.4 + 0.58 * t)) + 0.2))
        m = _stroke(pts)
        for q in m:
            f[q] = HUSK[0] if _edge(m, q) else HUSK[3] if side < 0 else HUSK[2]


def _leaf(f, x, y, way, long, droop, tones, sway=0.0, rise=7):
    """It goes up out of the stalk and hangs over. way: -1 left, 1 right."""
    pts = []
    for i in range(9):
        t = i / 8
        px = x + way * long * t + sway * t * t * 2
        py = y - rise * math.sin(min(1, t * 1.6) * math.pi / 2) + droop * t * t * t
        pts.append((px, py, 1.8 * math.sin(math.pi * min(1, 0.3 + t * 0.7)) + 0.3))
    m = _stroke(pts)
    for a, b in m:
        if _edge(m, (a, b)):
            f[(a, b)] = tones[0]
        else:
            f[(a, b)] = tones[4] if not _edge(m, (a, b + 1)) and (a + b) % 5 == 0 else tones[3] if way < 0 else tones[2]


def _stalk(f, x, top, sway, tones, leaves, cob=None, tassel=True):
    """One plant. leaves: (height over the ground, way, long, droop). cob: (height, way)."""
    def at(h):
        return x + sway * (h / 50) ** 2 * 2.4, 63 - h
    pts = [(*at(h), 1.5 if h < 30 else 1.1) for h in range(0, top + 1, 4)]
    if tassel:
        tx, ty = at(top)
        for dx, dy in ((-5, -5), (-3, -8), (0, -9), (3, -8), (5, -4)):
            for i in range(9):
                q = (round(tx + dx * i / 8 + sway * 0.4 * i / 8), round(ty + dy * i / 8))
                f[q] = TASSEL[2] if i % 3 else TASSEL[1]
                f.setdefault((q[0] + 1, q[1]), TASSEL[0])
    m = {q for q in _stroke(pts) if q[1] < 64}
    for a, b in m:
        f[(a, b)] = tones[0] if _edge(m, (a, b)) and b < 63 else tones[1] if b % 9 == 0 else tones[2]
    for h, way, long, droop in leaves:
        px, py = at(h)
        _leaf(f, px, py, way, long * 1.45, droop * 1.35, tones, sway * h / 50)
    if cob:
        h, way = cob
        px, py = at(h)
        px += way * 3.2
        for a in range(4):                                   # its silk
            f[(round(px + way * (3 + a * 0.5)), round(py - 13 - a // 2))] = TASSEL[1 + a % 2]
        _ear(f, (px, py + 2), (px + way * 3, py - 12), 3, husk=0.3, leaves=((-1, 9, 0.2), (1, 9, 0.2)))


PLANTS = (
    ((9, 48, ((12, -1, 9, 12), (20, 1, 8, 11), (30, -1, 9, 13), (40, 1, 7, 10)), (24, -1), 0),
     (31, 46, ((10, 1, 9, 11), (18, -1, 8, 11), (29, 1, 9, 13), (38, -1, 7, 11)), (22, 1), 1),
     (20, 52, ((14, 1, 9, 12), (22, -1, 10, 13), (34, 1, 10, 14), (43, -1, 8, 11)), (27, 1), 0)),
    ((8, 45, ((9, 1, 9, 12), (19, -1, 9, 12), (28, 1, 9, 12), (37, -1, 8, 11)), (21, -1), 1),
     (30, 50, ((13, -1, 9, 12), (22, 1, 9, 12), (33, -1, 9, 13), (42, 1, 7, 10)), (26, 1), 0),
     (19, 49, ((11, -1, 9, 12), (20, 1, 10, 13), (31, -1, 10, 14), (40, 1, 8, 11)), (24, -1), 0)),
)


def tall(kind=0, sway=0.0):
    f = {}
    for i, (x, top, leaves, cob, dry) in enumerate(PLANTS[kind]):
        tones = tuple(mix(a, b, 0.55 if dry else 0.12) for a, b in zip(LEAF, DRY))
        if i < 2:                                            # the two behind are darker
            tones = tuple(mix(t, LEAF[0], 0.16) for t in tones)
        _stalk(f, x, top, sway * (1.0 if i != 1 else 0.8), tones, leaves, cob)
    return f


def rustle(kind=0):
    """The wind goes through it."""
    return [(tall(kind, s), 260) for s in (0.0, 0.7, 1.2, 0.8, 0.0, -0.5)]


def shake(kind=0):
    """Somebody is in there."""
    return [(tall(kind, s), 70) for s in (0.0, 2.6, 0.6, -2.4, -0.4, 2.0)]


def _core(f, x, y, way=1):
    """What is left of a cob."""
    m = _stroke([(x, y, 1.6), (x + way * 7, y - 1, 1.4)])
    _fill(f, m, ("c8b080", "e4d2a4", "f2e6c4"), "6a5230")
    for i in range(1, 7, 2):
        f[(round(x + way * i), round(y - i / 7))] = "b89a64"
    f[(round(x + way * 4), y - 2)] = GRAIN[2]                # one grain, overlooked


def eaten(kind=0):
    """Stubs, a plant that was only trodden on, and what they did not want."""
    f = {}
    tones = tuple(mix(a, b, 0.6) for a, b in zip(LEAF, DRY))
    for x, top, lean in ((9, 9, -1), (31, 7, 1), (20, 12, 0)) if kind == 0 else ((8, 7, 0), (30, 11, 1), (19, 8, -1)):
        m = {q for q in _stroke([(x, 63, 1.5), (x + lean, 63 - top, 1.5)]) if q[1] < 64}
        for q in m:
            f[q] = tones[0] if _edge(m, q) and q[1] < 63 else tones[2]
        f[(x + lean, 62 - top)] = f[(x + lean + 1, 63 - top)] = tones[4]      # bitten off, not cut
        if x != 20 and x != 19:
            _leaf(f, x, 61, -1 if x < 20 else 1, 8, 4, tones, rise=3)
    if kind == 0:
        fallen = _stroke([(24, 58, 1.4), (34, 60, 1.2), (39, 61, 0.8)])
    else:
        fallen = _stroke([(14, 59, 1.4), (6, 60, 1.2), (1, 62, 0.8)])
    for q in fallen:
        f[q] = tones[0] if _edge(fallen, q) else tones[3]
    _core(f, 12 if kind == 0 else 23, 61)
    return {q: c for q, c in f.items() if q[1] < 64}


def cob(turn=0):
    """turn 0 to 3: it falls, and turns over."""
    f = {}
    a = math.radians(42) + turn * math.pi / 2
    dx, dy = math.cos(a), -math.sin(a)
    x, y = MID, 55
    _ear(f, (x - dx * 7, y - dy * 7), (x + dx * 10, y + dy * 10), 4.7, leaves=((-1, 12, 0.5), (1, 12, 0.5)), stalk=True)
    return f


def cob_falls():
    return [(cob(i), 90) for i in range(4)]


# ---- spring ----------------------------------------------------------------------

SOIL = ("4a3220", "6a4a30", "84603e", "9c764e")
YOUNG = ("24400f", "3f7420", "62a030", "8cc848", "bce878")


def _hill(f, x, y, open_=False):
    """Three seeds went into each."""
    m = egg(x, y, 5.6, 2.6)
    for q in m:
        f[q] = SOIL[0] if _edge(m, q) and q[1] > y else SOIL[3] if q[1] < y - 1 else SOIL[2] if (q[0] * 3 + q[1]) % 4 else SOIL[1]
    if open_:
        for q in egg(x, y - 0.5, 2.6, 1.2):
            f[q] = "2c1c12"
        for q in ((x - 5, y + 1), (x + 6, y), (x + 4, y + 2), (x - 4, y - 2)):
            f[q] = SOIL[1]


HILLS = ((9, 52), (31, 53), (20, 61))


def _shoot(f, x, y, high, sway):
    for way, long, droop in ((-1, 6, 3), (1, 6.5, 3.4)):
        _leaf(f, x, y - high * 0.3, way, long, droop, YOUNG, sway, rise=high * 0.55)
    for i in range(high):
        q = (round(x + sway * (i / high) ** 2), y - i)
        f[q] = YOUNG[3]
        f[(q[0] + 1, q[1])] = YOUNG[1]
    f[(round(x + sway), y - high)] = YOUNG[4]


def shoots(kind=0, sway=0.0):
    f = {}
    for i, (x, y) in enumerate(HILLS):
        _hill(f, x, y)
        _shoot(f, x, y - 1, (13, 10, 12)[(i + kind) % 3], sway)
    return f


def breeze(kind=0):
    return [(shoots(kind, s), 260) for s in (0.0, 1.0, 1.6, 1.0, 0.0, -0.6)]


def shoots_shake(kind=0):
    return [(shoots(kind, s), 70) for s in (0.0, 2.0, 0.0, -2.0)]


def pulled(kind=0):
    """A crow was here. It leaves the green part, which it does not like."""
    f = {}
    for i, (x, y) in enumerate(HILLS):
        _hill(f, x, y, True)
        if i != kind:
            for k in range(8):
                q = (x + 3 + k, y + 2 - k % 5 // 3)
                if q[1] < 64:
                    f[q] = YOUNG[2] if k < 6 else "f4ecd0"
                    f[(q[0], q[1] - 1)] = YOUNG[3]
    return f


# ---- autumn ----------------------------------------------------------------------

STRAW = ("4a3412", "8a6426", "b48a3a", "d4ac54", "ecd084")
PUMPKIN = ("5c2408", "b4501a", "dc7424", "f29a3c", "fcc070")


def _pumpkin(f, x, y, r=6.0):
    m = egg(x, y, r, r * 0.78)
    ball(f, m, PUMPKIN[1:], x, y, r, r * 0.8, PUMPKIN[0])
    for q in m:
        if not _edge(m, q) and (q[0] - round(x)) % 4 == 2:   # its ribs
            f[q] = PUMPKIN[1]
    for i in range(3):
        f[(round(x) + i // 2, round(y - r * 0.8) - i)] = "5e7030"


def shock(kind=0, sway=0.0):
    """Stalks stood up together and tied, wide at the foot like a skirt."""
    f, waist = {}, 30
    body = set()
    for y in range(18, 64):
        half = 5.2 + (waist - y) * 0.42 if y < waist else 5.2 + ((y - waist) / 34) ** 0.8 * 11
        for x in range(round(MID - half), round(MID + half) + 1):
            if y > 60 and (x * 7 + kind) % 5 == 0 and y > 61:
                continue
            body.add((x + round(sway * (63 - y) / 45), y))
    for x, y in body:
        half = 5.2 + (waist - y) * 0.42 if y < waist else 5.2 + ((y - waist) / 34) ** 0.8 * 11
        lane = round((x - MID - sway * (63 - y) / 45) / half * 7)      # each stalk runs from the top to the foot
        tone = 1 + (lane * 5 + kind) % 3
        if lane < -3 and tone < 4:
            tone += 1
        elif lane > 4 and tone > 1:
            tone -= 1
        f[(x, y)] = STRAW[0] if _edge(body, (x, y)) else STRAW[tone]
    top = MID + sway * 45 / 45
    for dx, dy, way in ((-7, 16, -1), (-3, 13, -1), (2, 12, 1), (6, 15, 1), (0, 15, 1)):
        for i in range(8):                                   # the dry tassels
            q = (round(top + dx + way * i * 0.4), 18 + dy // 6 - i)
            f[q] = TASSEL[1 + i % 2]
            f.setdefault((q[0] + 1, q[1]), TASSEL[0])
    dry = tuple(mix(a, b, 0.75) for a, b in zip(DRY, STRAW))
    for x, y, way, long, droop in ((MID - 5, 26, -1, 9, 13), (MID + 5, 25, 1, 9, 12), (MID - 8, 42, -1, 8, 12), (MID + 9, 44, 1, 7, 11), (MID + 1, 38, 1, 7, 12)):
        _leaf(f, x + sway * (63 - y) / 45, y, way, long, droop, dry, sway, rise=4)
    for x in range(MID - 6, MID + 7):                        # tied with a stalk
        for j in range(3):
            q = (x + round(sway * 0.7), waist - 1 + j + (abs(x - MID) < 4))
            f[q] = STRAW[0] if j == 2 or abs(x - MID) == 6 else STRAW[4] if (x + j) % 3 else STRAW[1]
    for x, y, way in ((MID - 6, 50, -1), (MID + 7, 53, 1)):  # cobs that nobody has husked yet
        _ear(f, (x, y + 2), (x + way * 3, y - 10), 2.8, husk=0.15, leaves=((-1, 8, 0.4), (1, 8, 0.4)))
    if kind == 1:
        _pumpkin(f, MID + 13, 58)
    return {q: c for q, c in f.items() if q[1] < 64}


def shock_shakes(kind=0):
    return [(shock(kind, s), 70) for s in (0.0, 2.0, 0.0, -2.0)]


def fallen(kind=0):
    """The string is bitten through. The pumpkin did not taste."""
    f = {}
    for i, (x0, y0, x1, y1) in enumerate(((4, 60, 24, 55), (36, 61, 14, 57), (8, 62, 34, 60), (30, 56, 38, 62), (10, 57, 2, 62))):
        m = {q for q in _stroke([(x0, y0, 1.5), (x1, y1, 1.0)]) if q[1] < 64}
        for q in m:
            f[q] = STRAW[0] if _edge(m, q) else STRAW[2 + (i + q[0] // 5) % 3]
    _core(f, 15, 60)
    _core(f, 27, 62, -1)
    if kind == 1:
        _pumpkin(f, MID + 13, 58)
        for q in egg(MID + 11, 57, 2, 1.8):                  # tried, all the same
            f[q] = PUMPKIN[4]
    return f


# ---- winter ----------------------------------------------------------------------

BOARD = ("2a1c12", "5c4430", "7a5e44", "947658", "ac8e6c")
THATCH = ("33291e", "6a5638", "8c744c", "ac9262", "c8b080")
SNOW = ("8d9eae", "c9d4de", "e2e9ef", "f8fbfd")
CRIB = 47                      # half of its width


def _big_cob(f, x, y, way, tone=GRAIN, clip=None):
    """One of the heap."""
    own = {}
    _ear(own, (x - 7 * way, y + 1.5), (x + 9 * way, y - 1.5), 3.1, tone, leaves=((1, 7, 0.3),))
    for q, c in own.items():
        if clip is None or q in clip:
            f[q] = c


RED = ("4a1410", "8a2c20", "b04030", "d8745a")


def _braid(f, x, y, n):
    """Cobs plaited together by their husks and hung up to dry."""
    for k in range(3):
        f[(x, y - 1 + k)] = HUSK[0]
    for k in range(n):
        for way in (-1, 1):
            ear = _stroke([(x + way, y + 3 + k * 5, 1.7), (x + way * 4, y + 7 + k * 5, 1.5)])
            tone = RED if (k + x // 7) % 3 == 1 and way > 0 else GRAIN
            for q in ear:
                f[q] = tone[0] if _edge(ear, q) else tone[3] if (q[0] + q[1]) % 3 == 0 else tone[2]
        f[(x, y + 3 + k * 5)] = f[(x, y + 4 + k * 5)] = HUSK[2]


def crib(full=4, snow=True, jolt=0):
    """Moses's crib, open in front, so that one sees at once what is in it. It stands on
    stones, so that no mouse gets in: that is the plan. full: 0 empty to 4, heaped up; each
    step also takes a braid from the eaves. jolt: px that it shakes."""
    f, c = {}, MID
    for x in (c - 36, c, c + 36):                            # a post, and a flat stone on it
        for a in range(-2, 3):
            for y in range(54, 64):
                f[(x + a, y)] = BOARD[0] if abs(a) == 2 or y == 63 else BOARD[2]
        cap = egg(x, 54, 6, 1.8)
        for q in cap:
            f[q] = "34343a" if _edge(cap, q) else "8c8c92" if q[1] < 54 else "6c6c74"
    up = {}
    inside = {(x, y) for y in range(8, 53) for x in range(c - 43, c + 44)}
    for x, y in inside:                                      # the back wall, in the dark
        up[(x, y)] = "1c120c" if (x - c) % 9 else "2c1e14"
    if full:                                                 # a heap, highest in the middle
        top = 50 - full * 7
        rows = [y for y in range(top, 54, 5)]
        for r, y in enumerate(rows):
            for i, x in enumerate(range(c - 46 + r % 2 * 7, c + 50, 14)):
                fall = round(abs(x - c) / 44 * (3 + full * 2)) if r < 3 else 0
                _big_cob(up, x, y + fall, 1 if (i + r) % 2 else -1, RED if (i * 3 + r * 5) % 8 == 0 else GRAIN, inside)
    else:
        for x in range(c - 40, c + 41, 11):                  # husks, and a mouse's worth of grain
            for k in range(4):
                up[(x + k, 48 + (x + k) % 2)] = HUSK[1 + k % 2]
            up[(x + 6, 49)] = GRAIN[2]
    for x in (c - 45, c + 42):                               # the corner posts
        for y in range(6, 54):
            for a in range(4):
                up[(x + a, y)] = BOARD[0] if a == 3 or a == 0 and x < c or a == 0 else BOARD[4] if a == 1 else BOARD[3]
    for y0 in (43, 49):                                      # two boards hold the heap in
        for x in range(c - 46, c + 47):
            for a in range(4):
                up[(x, y0 + a)] = BOARD[0] if a == 3 or x in (c - 46, c + 46) else BOARD[4] if a == 0 and x % 13 else BOARD[2 + (x // 23 + y0) % 2]
        for x in range(c - 43, c + 46, 43):
            up[(x, y0 + 1)] = BOARD[0]
    roof = set()
    for y in range(-19, 7):
        half = CRIB - 13 + (y + 19) * 0.72
        roof |= {(x, y) for x in range(round(c - half), round(c + half) + 1)}
    roof |= {(x, 7 + (x * 5 % 7) // 3) for x in range(c - 52, c + 53)} | {(x, 7) for x in range(c - 52, c + 53)}
    for x, y in roof:
        k = (x * 11 + (y + 19) // 5 * 7) % 9
        tone = 1 if (y + 19) % 5 == 4 and k < 6 else 3 if k < 3 else 2
        up[(x, y)] = THATCH[0] if _edge(roof, (x, y)) else THATCH[min(4, tone + (y < -15))]
    if snow:
        for x in range(c - 52, c + 53):
            y0 = min(y for a, y in roof if a == x)
            deep = 10 + round(3 * math.sin(x * 0.31) + 2 * math.sin(x * 0.83 + 1)) if abs(x - c) < 35 else 5 + x % 3
            for y in range(y0 - 2, y0 + deep):
                up[(x, y)] = SNOW[0] if y == y0 - 2 else SNOW[1] if y >= y0 + deep - 2 else SNOW[3] if y < y0 + 5 else SNOW[2]
        for x in (c - 36, c, c + 36):
            for a in range(-5, 6):
                f[(x + a, 63)] = f[(x + a, 62 + (abs(a) > 3))] = SNOW[2]
    for i, x in enumerate((c - 34, c + 34, c - 20, c + 20)):  # the braids; the outer ones go last
        if i < full:
            _braid(up, x, 9, 3)
    board = {(x, y) for x in range(c - 13, c + 14) for y in range(-4, 13)}       # Moses painted it himself
    for x, y in board:
        up[(x, y)] = BOARD[0] if _edge(board, (x, y)) else "e8dcc0" if (x * 3 + y * 7) % 19 else "cdbd98"
    for (x, y), tone in cob().items():                       # the one that the animals drop
        up[(x - 2, y - 51)] = tone
    for x in (c - 10, c + 10):
        up[(x, -2)] = BOARD[0]
    for (x, y), tone in up.items():
        f[(x + jolt, y)] = tone
    if full < 2:                                             # what fell out on the way
        _core(f, c - 20, 62)
        _core(f, c + 18, 61, -1)
    return f


def crib_shakes(full=4, snow=True):
    return [(crib(full, snow, j), 70) for j in (0, 1, 0, -1)]
