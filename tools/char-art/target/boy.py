"""LLM-1622: the boy who throws the apples in the night watch. The first child in the
village: a head as big as a grown man's on half the body, red hair that lies down for
nobody, freckles, a gap in his teeth and no shoes. Feet on row 63.

A piece throws when an animal comes near. So "throw" begins with the apple on its way and
ends with the next one in the sling; "ready" is the sling going round; and "idle" is what
he does with the apples when nobody comes.
"""
import math

from cow import EYE, WHITE, ball, egg, eye_side, mix
from deer import apple, bliss, crumbs
from field import _fill, _inside, _stroke
from work import _edge

# outline, dark, middle, light
SKIN = ("5a2e28", "c47a62", "e3a283", "f3c4a2")
HAIR = ("4a2212", "8e4420", "b9602a", "d9823c", "f0aa5e")
SHIRT = ("4a463e", "a9a18c", "d2cab2", "eee8d6", "f8f4e8")
VEST = ("22283a", "3c4c6a", "526a8c", "6e88a8")
BREECH = ("24160f", "4a3424", "644a32", "7c6042")
PATCH = ("8a6a3c", "b8955a")
CORD = ("3a2414", "8a6238")
# In winter: a coat that he will grow into, a cap and a muffler that his mother knitted,
# and his father's old shoes.
COAT = ("2a1a14", "5c3a2a", "7a5038", "986848", "b08058")
CAP = ("1c2a22", "34584a", "4a7a64", "66987e", "8ab8a0")
MUFFLER = ("4a1210", "a83028", "cc4a38", "e87058")
SHOE = ("140e0a", "3a281c", "54402e", "705840")
BLUSH = "dd8a7a"
FRECKLE = "b8694c"
MID = 16


def _limb(f, a, b, bend, tones, end, ra=2.6, rb=2.2, cuff=0.62, length=13.0):
    """An arm from the shoulder a to the hand b. Its sleeve ends at cuff of the lower half."""
    dx, dy = b[0] - a[0], b[1] - a[1]
    far = max(0.1, math.hypot(dx, dy))
    out = math.sqrt(max(0.0, (length / 2) ** 2 - (far / 2) ** 2)) * bend
    el = ((a[0] + b[0]) / 2 - dy / far * out, (a[1] + b[1]) / 2 + dx / far * out)
    wrist = (el[0] + (b[0] - el[0]) * cuff, el[1] + (b[1] - el[1]) * cuff)
    _fill(f, _stroke([(*wrist, 1.5), (*b, 1.6)]) | egg(b[0], b[1], 2.2, 2.2), end[1:], end[0])
    _fill(f, _stroke([(*a, ra), (*el, rb), (*wrist, rb)]), tones[1:], tones[0])


def _leg(f, x, reach=0, lift=0, far=False, facing="east", drop=0, cold=False):
    """Breeches to the knee, a bare shin and a bare foot."""
    skin = (SKIN[0], SKIN[1], SKIN[1], SKIN[2]) if far else SKIN
    if cold:                                                 # woolen stockings
        skin = ("3a342c", "7c7264", "94897a", "aca090")
    cloth = (BREECH[0], BREECH[1], BREECH[1], BREECH[2]) if far else BREECH
    foot = 63 - lift
    ankle = (x + reach, foot - 2.6)
    knee = (x + reach * 0.45 + (0.8 if facing == "east" else 0), 55 + drop / 2)
    _fill(f, _stroke([(*knee, 1.9), (*ankle, 1.6)]), skin[1:], skin[0])
    if facing == "east":
        toes = {(round(x + reach) + i, foot - k) for i in range(-2, 5) for k in range(3) if not (k == 2 and i in (-2, 3, 4)) and not (k == 1 and i == 4)}
    elif facing == "south":
        toes = {(round(x + reach) + i, foot - k) for i in range(-3, 4) for k in range(3) if not (k == 2 and abs(i) == 3)}
    else:
        toes = {(round(x + reach) + i, foot - k) for i in range(-2, 3) for k in range(3)}
    if cold:
        toes |= {(x_ + d, y_) for x_, y_ in toes for d in ((0, 1) if facing == "east" else (-1, 1))}
        toes |= {(x_, y_ - 1) for x_, y_ in toes if abs(x_ - x - reach) < 3}
        skin = (SHOE[0], SHOE[1], SHOE[1], SHOE[2]) if far else SHOE
    _fill(f, toes, skin[1:], skin[0])
    _fill(f, _stroke([(x, 49 + drop, 3.6), (*knee, 3.2)]), cloth[1:], cloth[0])


def _patch(f, x, y):
    for i in range(4):
        for j in range(4):
            f[(x + i, y + j)] = PATCH[1] if (i + j) % 3 else PATCH[0]
    for q in ((x - 1, y), (x - 1, y + 2), (x + 4, y + 1), (x + 4, y + 3), (x + 1, y - 1), (x + 2, y + 4)):
        f[q] = SHIRT[1]                                      # sewn by himself


def _tufts(f, x, y, way=1):
    """The lock that stands up whatever his mother does, and falls over at its end. way: the
    side that it falls to. Its neighbors only try."""
    lock = _stroke([(x - way * 2, y + 4, 3.6), (x - way, y, 3), (x + way * 2, y - 3, 2.2), (x + way * 5, y - 3, 1.4), (x + way * 7, y - 1, 0.7)])
    lock |= _stroke([(x - way * 4, y + 3, 2.4), (x - way * 7, y + 1, 0.8)])
    ys = [q[1] for q in lock]
    for q in lock:
        f[q] = HAIR[0] if _edge(lock, q) else HAIR[4] if q[1] - min(ys) < 2 else HAIR[3] if (q[0] + q[1]) % 4 else HAIR[2]


def _cap(f, hx, hy, facing, way):
    """Knitted, and pulled down over the ears. The lock has found the way out."""
    skull = egg(hx, hy, 11.4, 10.4)
    band = hy - 3
    m = {(x, y) for x, y in skull if y <= band + 3 - (facing == "east" and x > hx + 4) * 2}
    m |= egg(hx - way, hy - 9, 7, 3.4)
    _tufts(f, hx, hy - 14, way)
    for x, y in m:
        if _edge(m, (x, y)):
            f[(x, y)] = CAP[0]
        elif y >= band - (facing == "east" and x > hx + 4) * 2:
            f[(x, y)] = CAP[4] if x % 2 else CAP[3]          # the ribs of its edge
        else:
            v = (x - hx) * 0.5 + (y - hy + 8)
            f[(x, y)] = CAP[3] if v < -3 else CAP[1] if (x + y * 2) % 5 == 0 or v > 7 else CAP[2]


def _muffler(f, x, y, facing, drop):
    """Twice round, and one end hangs down."""
    m = egg(x, y, 8 if facing == "east" else 9, 3.2)
    if facing == "south":
        end = [(x + 5, y + 1, 2), (x + 6, y + 9, 2)]
    elif facing == "north":
        end = [(x - 4, y + 1, 2), (x - 5, y + 9, 2)]
    else:
        end = [(x - 6, y, 2), (x - 11, y + 4, 1.9), (x - 12, y + 9, 1.8)]
    for part in (_stroke(end), m):
        for a, b in part:
            f[(a, b)] = MUFFLER[0] if _edge(part, (a, b)) else MUFFLER[3] if (a + b) % 5 == 0 else MUFFLER[2] if (a // 2 + b) % 3 else MUFFLER[1]


def _hair(f, skull, keep):
    for q in skull:
        if keep(*q):
            if not (_edge(skull, q) and f.get(q) in HAIR[2:]):
                f[q] = HAIR[0] if _edge(skull, q) else HAIR[1]
    top = {q for q in skull if keep(*q)}
    inner = _inside(top)
    x0, x1 = min(x for x, _ in top), max(x for x, _ in top)
    y0 = min(y for _, y in top)
    for x, y in inner:
        v = (y - y0) + abs(x - (x0 + x1) / 2 + 2) * 0.45
        f[(x, y)] = HAIR[4] if v < 3.5 and x % 4 else HAIR[3] if v < 7 else HAIR[2] if (x + y // 3) % 4 else HAIR[1]


def _head_east(f, hx, hy, eye, mouth):
    skull = egg(hx, hy, 10.4, 9.6)
    face = skull | egg(hx + 5, hy + 3, 6, 6)
    _fill(f, face | egg(hx + 11, hy + 2, 1.6, 1.4), SKIN[1:], SKIN[0])
    _tufts(f, hx - 3, hy - 9, -1)
    _hair(f, skull, lambda x, y: y < hy - 3 - (x > hx + 6) + (x % 3 == 0) or x < hx - 3 - (y > hy + 3) * 2)
    for q in _stroke([(hx - 2, hy + 1, 1.8)]):               # his ear, which sticks out
        f[q] = SKIN[0] if q[0] < hx - 3 else SKIN[2]
    f[(hx - 2, hy + 1)] = SKIN[1]
    if eye == "shut":
        bliss(f, hx + 3, hy - 1)
    elif eye == "aim":                                       # the other one is shut
        eye_side(f, hx + 3, hy - 2, False)
        for i in range(6):
            for j in range(2):
                f[(hx + 3 + i, hy - 3 + i // 3 + j - 1)] = HAIR[1] if j else HAIR[2]
    else:
        eye_side(f, hx + 3, hy - 2, False)
        for i in range(4):
            f[(hx + 4 + i, hy - 4 - (i in (1, 2)))] = HAIR[1]
    for q in ((1, 5), (3, 5), (2, 6), (9, 4)):
        f[(hx + q[0], hy + q[1])] = FRECKLE
    if mouth == "grin":
        for i in range(6):
            for j in range(3):
                if not (j == 2 and i in (0, 5)):
                    f[(hx + 4 + i, hy + 6 + j)] = WHITE if j == 0 and i != 3 else "6e2a24"
    elif mouth == "tongue":                                  # out, because it is difficult
        for i in range(4):
            f[(hx + 5 + i, hy + 6)] = SKIN[0]
        for q in ((8, 7), (9, 7), (9, 6), (8, 8), (9, 8)):
            f[(hx + q[0], hy + q[1])] = "e4808c"
    elif mouth == "full":
        _fill(f, egg(hx + 5, hy + 6, 3.6, 3), (SKIN[2], SKIN[3], SKIN[3]), SKIN[1])
        f[(hx + 5, hy + 6)] = f[(hx + 6, hy + 6)] = BLUSH
        for i in range(2):
            f[(hx + 9 + i, hy + 7)] = SKIN[0]
    else:
        for q in egg(hx + 7, hy + 7, 1.6, 1.8):
            f[q] = "6e2a24"


def _head_south(f, hx, hy, eye, mouth):
    skull = egg(hx, hy, 10.8, 9.8)
    for s in (-1, 1):
        _fill(f, egg(hx + s * 11, hy + 2, 2, 2.4), SKIN[1:], SKIN[0])
    _fill(f, skull, SKIN[1:], SKIN[0])
    _tufts(f, hx + 1, hy - 9)
    _hair(f, skull, lambda x, y: y < hy - 4 + (x % 3 == 0) + (abs(x - hx - 3) > 5) or (abs(x - hx) > 8 and y < hy))
    if eye == "shut":
        bliss(f, hx - 7, hy)
        bliss(f, hx + 3, hy)
    else:
        if eye == "aim":
            for i in range(5):
                f[(hx - 7 + i, hy + 1 + (i in (1, 2, 3)))] = EYE
        else:
            eye_side(f, hx - 7, hy - 1, False)
        eye_side(f, hx + 3, hy - 1, False)
        for i in range(4):
            f[(hx - 7 + i, hy - 3 + (eye == "aim" and i > 1))] = f[(hx + 4 + i, hy - 3 - (eye == "aim"))] = HAIR[1]
    f[(hx, hy + 3)] = f[(hx - 1, hy + 3)] = SKIN[1]
    for s in (-1, 1):
        for q in ((4, 6), (6, 5), (7, 6)):
            f[(hx + s * q[0], hy + q[1])] = FRECKLE
    if mouth == "grin":
        for i in range(-3, 4):
            for j in range(3):
                if not (j == 2 and abs(i) == 3):
                    f[(hx + i, hy + 6 + j)] = WHITE if j == 0 and i != 1 else "6e2a24"
    elif mouth == "tongue":
        for i in range(-2, 3):
            f[(hx + i, hy + 6)] = SKIN[0]
        for q in ((2, 7), (3, 7), (2, 8), (3, 8), (3, 6)):
            f[(hx + q[0], hy + q[1])] = "e4808c"
    elif mouth == "full":
        for s, r in ((-1, 2.4), (1, 3.8)):
            _fill(f, egg(hx + s * 6, hy + 6, r, r * 0.85), (SKIN[2], SKIN[3], SKIN[3]), SKIN[1])
            f[(hx + s * 6, hy + 6)] = BLUSH
        for i in range(-1, 2):
            f[(hx + i, hy + 7)] = SKIN[0]
    else:
        for q in egg(hx, hy + 7, 1.8, 1.8):
            f[q] = "6e2a24"


def _head_north(f, hx, hy, eye, mouth):
    skull = egg(hx, hy, 10.8, 9.8)
    for s in (-1, 1):
        _fill(f, egg(hx + s * 11, hy + 2, 2, 2.4), SKIN[1:], SKIN[0])
        if mouth == "full":
            _fill(f, egg(hx + s * 8.5, hy + 6, 4, 3), SKIN[1:], SKIN[0])
    _fill(f, skull, SKIN[1:], SKIN[0])
    _tufts(f, hx - 1, hy - 9, -1)
    _hair(f, skull, lambda x, y: y < hy + 7 - (x % 3 == 0) * 2 + (abs(x - hx) < 4))
    for q in ((0, -5), (1, -4), (1, -3), (0, -2), (-1, -3)):  # the whorl that is to blame for it
        f[(hx + q[0], hy + q[1])] = HAIR[1]


def _body(f, facing, cx, drop, cold=False):
    y = 44 + drop
    if cold:                                                 # the coat reaches to his knees
        coat = egg(cx, y, 7.4 if facing == "east" else 8.8, 7.6)
        for b in range(y, 56 + drop // 2):
            half = (6.6 if facing == "east" else 8.2) + (b - y) * 0.22
            coat |= {(a, b) for a in range(round(cx - half), round(cx + half) + 1)}
        _fill(f, coat, COAT[1:], COAT[0])
        if facing != "north":
            x = cx if facing == "south" else cx + 5
            for b in range(y - 4, 55 + drop // 2):
                f[(x, b)] = COAT[0]
            for b in (y, y + 5, y + 10):
                f[(x + 2, b)] = "d8b45a"
        return
    body = egg(cx, y, 6.6 if facing == "east" else 8, 7.4)
    _fill(f, body, SHIRT[1:], SHIRT[0])
    for q in _inside(body):
        x, b = q
        if facing == "south" and 2 <= abs(x - cx) or facing == "north" or facing == "east" and x < cx + 3:
            v = (x - cx) + (b - y) * 0.6
            f[q] = VEST[3] if v < -5 else VEST[2] if v < 3 else VEST[1]
    if facing == "south":
        for s in (-1, 1):
            for b in range(y - 5, y + 7):
                if (cx + s * 2, b) in body:
                    f[(cx + s * 2, b)] = VEST[0]
        f[(cx + 3, y - 1)] = f[(cx + 3, y + 3)] = "d8b45a"   # two buttons, of three


SHOULDER = {"east": ((14, 41), (18, 41)), "south": ((8.5, 41), (23.5, 41)), "north": ((23.5, 41), (8.5, 41))}


def boy(facing, hand, other, eye="open", mouth="grin", lean=0, drop=0, held=None, sling=None, step=0, lift=0, tip=0, cold=False):
    """hand: where his throwing hand is; other: the other one. lean: px that chest and head
    go ahead (sideways from the front). drop: px that he bends his knees. held: an apple in the
    other hand, 2 whole or 1 bitten. sling: (x, y, loaded), the pouch at the end of the cords.
    tip: px that the head goes further than the chest. cold: dressed for winter."""
    f, cx = {}, MID
    sleeve = (COAT[0],) + COAT[1:] if cold else SHIRT
    palm = MUFFLER if cold else SKIN                         # mittens, of the same wool
    side = facing == "east"
    behind = {}
    a, b = SHOULDER[facing]
    a, b = (a[0] + lean, a[1] + drop), (b[0] + lean, b[1] + drop)
    hx, hy = cx + (1 if side else 0) + lean + (tip if side else 0), 29 + drop + (0 if side else abs(tip) // 2)
    near = {}
    # the sling goes round behind his head for half the time, and his arm with it
    def cords(g):
        if sling:
            x, y, loaded = sling
            for t in range(25):
                for k in (-0.7, 0.7):
                    px, py = hand[0] + (x - hand[0]) * t / 24, hand[1] + (y - hand[1]) * t / 24 + k * (1 - t / 24)
                    g.setdefault((round(px), round(py)), CORD[1])
            if loaded:
                apple(g, x, y, False, 3.8)
                for i in range(-3, 4):                       # the leather under it
                    g[(x + i, y + 3 + (abs(i) < 2))] = CORD[0]
            else:                                            # a small piece of leather, folded
                for i in range(-1, 2):
                    for j in range(3):
                        if not (j == 2 and i):
                            g[(round(x) + i, round(y) + j - 1)] = CORD[0] if j else CORD[1]
    back = sling and sling[1] < hand[1] - 2 and facing != "north"
    if back:
        cords(f)
    if side:
        _limb(f, b, other, -1, (sleeve[0], sleeve[1], sleeve[1], sleeve[2]), (palm[0], palm[1], palm[1], palm[2]))
        if held and other[1] > 41 + drop:
            apple(f, other[0] + 1, other[1] - 4, held == 1, 3.8)
        _leg(f, cx + 2, step, 0, True, facing, drop, cold)
        _leg(f, cx - 2, -step, lift, False, facing, drop, cold)
        _patch(f, cx - 4 - round(step * 0.3), 51 + drop)
    else:
        if facing == "north":
            _limb(f, b, other, 1, sleeve, palm)
            if held:
                apple(f, other[0], other[1] - 4, False, 3.8)
        for s in (-1, 1):
            _leg(f, cx + s * 4, s * step / 2, lift if s > 0 else 0, False, facing, drop, cold)
        _patch(f, cx + (3 if facing == "south" else -6), 51 + drop)
    _body(f, facing, cx + lean, drop, cold)
    {"east": _head_east, "south": _head_south, "north": _head_north}[facing](f, hx, hy, eye, mouth)
    if cold:
        for q in [q for q in f if q[1] < hy - 9 and abs(q[0] - hx) < 13 and f[q] in HAIR]:
            del f[q]                                         # the lock comes out of the cap instead
        if back:
            cords(f)
        _cap(f, hx, hy, facing, 1 if facing == "south" else -1)
        _muffler(f, cx + lean, 40 + drop, facing, drop)
    if side and held and other[1] <= 41 + drop:              # at his mouth, in front of his face
        apple(f, other[0] + 3, other[1] - 1, held == 1, 3.8)
        _fill(f, egg(other[0] + 2, other[1] + 3, 2, 1.8), palm[1:], palm[0])
    if facing == "south":
        _limb(f, b, other, -1, sleeve, palm)
        if held:
            apple(f, other[0], other[1] - 4, held == 1, 3.8)
    _limb(f, a, hand, {"east": 1, "south": 1, "north": -1}[facing], sleeve, palm)
    if not back:
        cords(f)
    return f


# Where his hand is at the top of the swing, and how wide the sling goes.
TOP = {"east": (13, 17), "south": (4, 19), "north": (28, 19)}
SPIN = 6


def _spin(facing, i):
    """The pouch after i sixths of a turn: a flat ring over his head."""
    a = 2 * math.pi * i / SPIN
    x, y = TOP[facing]
    return round(x + 13 * math.cos(a)), round(y - 3 + 5 * math.sin(a))


def ready(facing, cold=False):
    """The sling goes round, and he looks for somebody who would like an apple."""
    x, y = TOP[facing]
    out = []
    for i in range(SPIN):
        a = 2 * math.pi * i / SPIN
        hand = (x + round(1.4 * math.cos(a)), y + round(0.8 * math.sin(a)))
        rest = {"east": (22, 47), "south": (25, 50), "north": (7, 50)}[facing]
        out.append((boy(facing, hand, rest, "aim", "tongue", sling=(*_spin(facing, i), True), drop=1, step=2, cold=cold), 60))
    return out


# Where the pouch is when the apple leaves it.
RELEASE = {"east": (39, 24), "south": (12, 58), "north": (20, 11)}


def throw(facing, cold=False):
    """From the moment that the apple leaves the sling: 0.69 s, less than the shortest wait
    between two throws (night_watch.gd, PIECES)."""
    if facing == "east":
        rows = [(dict(hand=(29, 31), other=(9, 48), eye="aim", mouth="oh", lean=3, step=5, sling=(*RELEASE[facing], False)), 70),
                (dict(hand=(29, 44), other=(8, 46), eye="open", mouth="oh", lean=4, step=5, lift=2, sling=(34, 54, False)), 110),
                (dict(hand=(20, 48), other=(24, 48), eye="open", mouth="grin", lean=1, step=2, sling=(19, 59, False)), 90),
                (dict(hand=(18, 51), other=(27, 55), eye="open", mouth="grin", lean=4, drop=4, step=3, sling=(16, 61, False), tip=1), 90),
                (dict(hand=(20, 45), other=(24, 46), eye="open", mouth="tongue", drop=1, step=2, held=2, sling=(22, 55, False)), 90)]
    else:
        m = 1 if facing == "south" else -1                   # his right hand is on the left from the front
        def x(v):
            return MID + m * (v - MID)
        low = facing == "south"
        rows = [(dict(hand=(x(9), 47 if low else 22), other=(x(27), 47), eye="aim", mouth="oh", lean=m, step=3, sling=(*RELEASE[facing], False)), 70),
                (dict(hand=(x(15), 51 if low else 34), other=(x(28), 46), eye="open", mouth="oh", lean=2 * m, step=3, drop=1, sling=(x(20), 60 if low else 24, False)), 110),
                (dict(hand=(x(9), 50), other=(x(24), 50), eye="open", mouth="grin", step=2, sling=(x(8), 60, False)), 90),
                (dict(hand=(x(8), 53), other=(x(25), 56), eye="open", mouth="grin", lean=2 * m, drop=4, step=3, sling=(x(6), 62, False)), 90),
                (dict(hand=(x(10), 47), other=(x(20), 47), eye="open", mouth="tongue", drop=1, step=2, held=2, sling=(x(11), 56, False)), 90)]
    out = [(boy(facing, cold=cold, **how), ms) for how, ms in rows]
    return out + ready(facing, cold)[2:6]


def idle(facing, cold=False):
    """Nobody comes. He throws an apple up and catches it, and then he looks round and eats
    it, although it is not for him."""
    if facing == "east":
        hand, low, up = (11, 50), (25, 46), (25, 38)
    elif facing == "south":
        hand, low, up = (7, 51), (24, 48), (19, 39)
    else:
        hand, low, up = (25, 51), (8, 48), (11, 39)
    hang = (hand[0], hand[1] + 9, False)

    def one(eye, mouth, other, held, fly=0, crumb=False, drop=0):
        f = boy(facing, hand, other, eye, mouth, held=held, sling=hang, drop=drop, cold=cold)
        if fly:
            apple(f, other[0] + (facing == "east"), other[1] - 4 - fly, False, 3.8)
        if crumb and facing != "north":
            crumbs(f, up[0] + 3, up[1] + 4, 1)
        return f

    toss = [(one("open", "grin", low, 2, drop=1), 140), (one("open", "oh", (low[0], low[1] - 3), None, 9), 90), (one("open", "oh", low, None, 17), 130),
            (one("open", "oh", low, None, 10), 90)]
    bite = [(one("open", "grin", low, 2), 300), (one("shut", "oh", up, 2), 160), (one("open", "full", (low[0], low[1] - 3), 1, crumb=True), 260),
            (one("shut", "full", low, 1), 200), (one("open", "full", low, 1), 200), (one("shut", "full", low, 1), 200), (one("open", "grin", low, 1), 420)]
    return toss * 2 + bite
