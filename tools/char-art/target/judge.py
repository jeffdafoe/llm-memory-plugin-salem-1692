"""LLM-1326: the Magistrate's own clothes, drawn at final size round the approved
figure: a black wool gown with wide bell sleeves, open over a dark brown coat;
a plain linen collar with two falling bands; his own grey hair, parted in the
middle and falling in waves to the breast.

Each is a function facing -> {(x, y): character} in the standing grid's
coordinates, as wear.py's. Only standing and walking are drawn: nobody else
wears the gown, and he does nothing else.

Gown characters: O outline, a b m n the wool light to dark (b is also the silk
facing), K k the coat, g its buttons, 4 3 2 linen, l S s q his hands.
"""
import math

import wear as X

TOP, HEM = 21, 59
CUFF = 39            # the row of his shirt cuff when the arm hangs still


def _opening(y):
    """How far from the middle the gown stands open over the coat."""
    return 2.6 if y < 24 else 3.4 + (y - 24) * 0.06


def _edge(m, p, *but):
    x, y = p
    return any(q not in m and not any(q in b for b in but) for q in ((x - 1, y), (x + 1, y), (x, y + 1)))


def _skirts(facing, sway, kick):
    """The gown's body, shoulders to hem; the hem sways and rides up over a
    lifted leg as the cloak's does (wear.cloak)."""
    m = set()
    for y in range(TOP, HEM + 1):
        h = 9.0 if y < 24 else 9.0 + (y - 24) * 0.17
        for x in range(math.ceil(15.5 - h), math.floor(15.5 + h) + 1):
            d = abs(x - 15.5)
            up = max(round(k * max(0, 1 - max(0, abs(x - at) - 3) / 5)) for k, at in zip(kick, (11, 20)))
            if y <= HEM - (1 if (x // 3) % 3 == 0 else 0) - round(1.4 * (d / 13) ** 3) - up and (y < 57 or d < 13):
                by = 0 if y < 44 else sway if abs(sway) < 2 or y > 55 else sway // abs(sway)
                m.add((x + by, y))
    return m


# A sleeve from its gathered shoulder to its bell, rows from TOP: (outer, inner)
# columns on the left side; the right side is its mirror.
SLEEVE = [(5, 8), (3, 8), (2, 8), (1, 8), (0, 8), (0, 7), (0, 7), (-1, 7), (-1, 7), (-2, 7), (-2, 7), (-3, 7), (-3, 7), (-4, 7), (-4, 7),
          (-4, 7), (-4, 7), (-3, 6), (-1, 5)]


def _sleeve(side, swing, facing):
    """One hanging sleeve with the cuff and hand below it, swing rows lower
    or higher as the arm swings."""
    n = len(SLEEVE) - 1
    m = {}
    for y in range(TOP, TOP + n + swing + 1):
        a, b = SLEEVE[round((y - TOP) * n / (n + swing))]
        for x in range(a, b + 1):
            m[(x if side == 0 else 31 - x, y)] = x
    f = {}
    dark = side == 1
    for (x, y), u in m.items():
        low = y - swing
        if any(q not in m for q in ((x - 1, y), (x + 1, y), (x, y + 1), (x, y - 1))):
            f[(x, y)] = "O"
            continue
        ch = "n" if dark else "m"
        if not dark:
            if u in (1, 2) and 23 < y < 34 or u == 0 and low > 31 or u in (-2, -1) and low > 33:
                ch = "b"
            if u == 5 and y > 27 or u == 2 and low > 33:
                ch = "n"
        elif u == 5 and 24 < y < 33 or u == 2 and y > 26 or u == -2 and low > 33:
            ch = "m"
        if y <= 23 and u in (4, 6):
            ch = "n"                                         # the gathers at the shoulder
        f[(x, y)] = ch
    cuff = CUFF + swing
    for x in range(0, 5):
        f[(x if side == 0 else 31 - x, cuff)] = "2" if x == 4 else "3" if dark else "4"
    for y, (p, r) in ((cuff + 1, (1, 4)), (cuff + 2, (1, 4)), (cuff + 3, (2, 3))):
        for x in range(p, r + 1):
            edge = x in (p, r) or y == cuff + 3
            f[(x if side == 0 else 31 - x, y)] = "q" if edge else "s" if dark else "l" if x == 2 else "S"
    if facing == "north":                                    # the backs of the hands, turned in
        for p, ch in list(f.items()):
            if ch == "l":
                f[p] = "S"
    return f


def gown_south(sway=0, kick=(0, 0), swing=(0, 0)):
    body = _skirts("south", sway, kick)
    at = {y: sway if y > 55 else (sway > 0) - (sway < 0) if y >= 44 else 0 for y in range(TOP, HEM + 1)}
    gap = {(x, y) for x, y in body if abs(x - at[y] - 15.5) < _opening(y)}
    m = body - gap
    f = {}
    for x, y in m:
        u = x - at[y]
        if _edge(m, (x, y), gap):
            f[(x, y)] = "O"
            continue
        ch = "m"
        if u in (9, 21) and y > 40 or u in (7, 24) and y > 47:
            ch = "n"
        if u == 10 and y > 43:
            ch = "b"
        if u > 21:
            ch = "n" if (u + y // 9) % 3 else "m"
        f[(x, y)] = ch
    for x, y in gap:                                         # the coat, its buttons, its skirts parting
        u = x - at[y]
        f[(x, y)] = "O" if y >= 41 and u in (15, 16) else "K" if u < 16 else "k"
        if y < 41 and u == 15 and y % 3 == 1:
            f[(x, y)] = "g"
        if y > 55:
            del f[(x, y)]
    for y in range(TOP + 1, HEM):                            # the silk facings, lit on the left
        w = _opening(y)
        left, right = math.ceil(15.5 - w) - 1 + at[y], math.floor(15.5 + w) + 1 + at[y]
        for q, ch in (((left, y), "a" if y % 11 == 5 else "b"), ((left - 1, y), "b"), ((right, y), "b"), ((right + 1, y), "m")):
            if q in m and f[q] != "O":
                f[q] = ch
        for q in ((left + 1, y), (right - 1, y)):
            if q in gap and q in f:
                f[q] = "O"
    for side in (0, 1):
        f.update(_sleeve(side, swing[side], "south"))
    return f


def gown_north(sway=0, kick=(0, 0), swing=(0, 0)):
    """From behind: a yoke across the shoulders, the wool gathered into it and
    falling in folds."""
    m = _skirts("north", sway, tuple(min(k, 2) for k in kick))     # heavy wool: a long lift, not a notch
    f = {}
    for x, y in m:
        if _edge(m, (x, y)):
            f[(x, y)] = "O"
            continue
        u = x - (sway if y > 55 else (sway > 0) - (sway < 0) if y >= 44 else 0)
        ch = "m"
        for k, (fx, lean, start) in enumerate(((8, -0.09, 33), (11, -0.05, 26), (15, 0.0, 28), (19, 0.04, 26), (23, 0.09, 34))):
            at = round(fx + lean * (y - 24))
            if y >= start:
                ch = "n" if u == at else "b" if u == at - 1 and k % 2 == 1 and y > start + 4 and u < 18 else ch
        if u > 22 and y > 26:
            ch = "n"
        if y == 26 and 8 < u < 23:
            ch = "n"                                         # the yoke's seam
        elif 26 < y < 31 and 8 < u < 23 and u % 3 == 0:
            ch = "n"                                         # the gathers under it
        f[(x, y)] = ch
    for side in (0, 1):
        f.update(_sleeve(side, swing[side], "north"))
    return f


def gown_east(sway=0, near=0, far=None):
    """Side on. near: how many columns the near hand is ahead of hanging still;
    far: the far hand's (its sleeve shows past the body), None when hidden."""
    f = {}
    if far is not None:
        f.update(_side_sleeve(far, True))
    m = set()
    for y in range(TOP, HEM + 1):
        t = (y - TOP) / (HEM - TOP)
        back = 9 - min(y - TOP, 2) - round(3.4 * t ** 1.3)
        front = min(20, 17 + (y - TOP)) + (1 if 24 < y < 40 else 0) - round(0.8 * t)
        for x in range(back, front + 1):
            if y <= HEM - round(((x - 11) / 9) ** 2) - (1 if x % 5 == 0 else 0):
                m.add((x + (sway if y > 48 else 0), y))
    for x, y in m:
        u = x - (sway if y > 48 else 0)
        front = max(q for q, r in m if r == y)
        ch = "m"
        if _edge(m, (x, y)):
            ch = "O"
        elif x >= front - 2:
            ch = "b"                                         # the silk facing down its front edge
        elif u == round(8 - 0.05 * (y - 28)) and y > 28 or u == round(13 - 0.02 * (y - 26)) and y > 40:
            ch = "n"
        elif u == round(9 - 0.05 * (y - 28)) and y > 33:
            ch = "b"
        f[(x, y)] = ch
    f.update(_side_sleeve(near, False))
    return f


def _side_sleeve(ahead, far):
    """A sleeve seen from the side, from the shoulder to its bell, swung ahead
    columns at the hand; the far one is all in shade."""
    n = 18
    m = {}
    for i in range(n + 1):
        y = TOP + 1 + i
        t = i / n
        cx = 14.5 + 1.2 * t + ahead * t ** 1.2
        half = 2.5 + 0.8 * min(1, t * 3) + 3.2 * t ** 2.2    # narrow at the shoulder, belling from the elbow
        a, b = round(cx - half * (1.25 if t > 0.5 else 1)), round(cx + half * 0.86)
        lift = round(abs(ahead) * 0.28 * t)
        for x in range(a + (1 if i in (0, n) else 0), b + 1 - (1 if i in (0, n) else 0)):
            m[(x, y - lift)] = (x - a) / max(1, b - a)
    f = {}
    for (x, y), u in m.items():
        if any(q not in m for q in ((x - 1, y), (x + 1, y), (x, y + 1), (x, y - 1))):
            f[(x, y)] = "O"
        elif far:
            f[(x, y)] = "n"
        else:
            f[(x, y)] = "n" if u < 0.22 or 0.5 < u < 0.62 and y > 30 else "b" if 0.66 < u < 0.86 and y > 24 else "m"
    low = max(y for _, y in m)
    cx = round(15.4 + ahead)
    for x in range(cx - 2, cx + 3):
        f[(x, low)] = "2" if x == cx - 2 else "3" if far else "4"
    for y, (p, r) in ((low + 1, (cx - 1, cx + 2)), (low + 2, (cx - 1, cx + 2)), (low + 3, (cx, cx + 1))):
        for x in range(p, r + 1):
            f[(x, y)] = "q" if x in (p, r) or y == low + 3 else "s" if far else "S"
    return f


# ---- the bands and the hair --------------------------------------------------------

def bands(facing):
    """A plain linen collar and two falling bands, parting as they hang.
    Characters: 4 3 2 1 linen light to dark, O the edge against the coat."""
    f = {}
    if facing == "north":
        for x in range(11, 21):
            f[(x, 21)] = "4" if x < 16 else "3"
        f[(11, 21)] = f[(20, 21)] = "1"
        return f
    if facing == "east":
        for y, (a, b) in {20: (14, 21), 21: (13, 22), 22: (15, 22)}.items():
            for x in range(a, b + 1):
                f[(x, y)] = "1" if x in (a, b) else "3" if x < 18 else "4"
        for y in range(23, 30):
            x0 = 21 + (1 if y > 24 else 0)
            f[(x0 - 1, y)], f[(x0, y)], f[(x0 + 1, y)], f[(x0 + 2, y)], f[(x0 + 3, y)] = "O", "2", "4", "4", "O"
        for x in (22, 23, 24):
            f[(x, 30)] = "O"
        return f
    for y, (a, b) in {20: (12, 19), 21: (11, 20), 22: (12, 19)}.items():
        for x in range(a, b + 1):
            f[(x, y)] = "4" if x < 16 else "3"
        f[(a, y)] = f[(b, y)] = "1"
    for y in range(23, 30):
        part = (y - 22) // 4
        for x in range(13 - part, 16 - part):
            f[(x, y)] = "4"
        for x in range(16 + part, 19 + part):
            f[(x, y)] = "3"
        f[(12 - part, y)] = f[(19 + part, y)] = "O"
        f[(15 - part, y)] = f[(16 + part, y)] = "2"
    for x in (12, 13, 14, 17, 18, 19):
        f[(x, 30)] = "O"
    for q in ((15, 21), (16, 21), (15, 22), (16, 22)):
        f[q] = "2"
    return f


# How far each row's lock swings out, left and right: no two alike.
SWING_L = (0, 0, 1, 1, 0, 0, 0, 1, 2, 1, 1, 0, 0, 1, 2, 2, 1, 0, 0, 1, 1, 2, 1, 0, 0)
SWING_R = (0, 1, 1, 0, 0, 1, 2, 2, 1, 0, 0, 0, 1, 1, 0, 1, 2, 1, 0, 0, 1, 1, 0, 0, 1)
ENDS = ((1, 1), (2, 2), (3, 2), (5, 1), (6, 3), (7, 2), (24, 1), (25, 2), (26, 1), (28, 3), (29, 2))


# Where each lock down his back ends: no two beside each other as wide.
LOCKS = (5, 8, 13, 16, 21, 24, 28, 40)


def _waves(f, m, side_of, shade):
    """Light crests and dark troughs running round each lock, its own pace on
    each side of the parting."""
    for (x, y), ch in list(f.items()):
        if ch not in "*LHh" or y <= 6 or (x, y) not in m:
            continue
        left, u = side_of(x)
        v = math.sin((y * (0.94 if left else 1.07) + u * (0.95 if left else 1.2) + 1.3 * math.sin(y * 0.31)) * 1.05 + (0 if left else 1.9))
        s = shade(x) + 0.012 * (y - 8)
        f[(x, y)] = "*" if v > 0.9 and y < 20 and x < 8 else "L" if v > -0.1 + s else "H" if v > -0.93 + 2 * shade(x) + 0.012 * (y - 8) else "h"
    return f


def hair(facing):
    if facing == "south":
        face = X.spans([(14, 17), (11, 20), (10, 21), (9, 22)] + [(8, 23)] * 9 + [(9, 22), (10, 21)], 6)
        m = X.spans([(12, 19), (9, 22), (7, 24), (6, 25), (5, 26), (4, 27), (4, 27), (3, 28), (3, 28)])
        for y in range(9, 34):
            a = (3 if y < 24 else 2 + (y - 24) // 4) - SWING_L[y - 9]
            inner = 9 if y < 19 else 8 + (1 if y % 5 < 3 else 0) - (1 if y > 27 else 0)
            b = (28 if y < 24 else 29 - (y - 24) // 4) + SWING_R[y - 9]
            right = 22 if y < 19 else 23 - (1 if (y + 2) % 5 < 3 else 0) + (1 if y > 27 else 0)
            m |= {(x, y) for x in range(max(-1, a), inner + 1)} | {(x, y) for x in range(right, min(32, b) + 1)}
        m |= {(x, 34 + k) for x, n in ENDS for k in range(n)}
        m -= face
        f = _waves(X.hair(m, face, None, 40), m, lambda x: (x < 16, x if x < 16 else 31 - x), lambda x: 0.12 if x > 16 else 0.0)
        for y in range(1, 7):                                # the parting
            f[(15, y)] = "h"
        for q in ((11, 3), (12, 3), (10, 4), (11, 4), (9, 5), (10, 5), (8, 6)):
            f[q] = "*"
        for q in ((19, 2), (20, 3), (21, 4), (22, 5), (20, 5), (18, 4), (13, 4), (12, 6), (9, 3)):
            if q in f:
                f[q] = "H"
        return f
    if facing == "north":
        m = X.spans([(12, 19), (9, 22), (7, 24), (6, 25), (5, 26), (4, 27), (4, 27), (3, 28), (3, 28)])
        for y in range(9, 36):
            k = min(24, y - 9)
            m |= {(x, y) for x in range(max(0, 3 + max(0, y - 26) // 3 - SWING_L[k]), min(31, 28 - max(0, y - 26) // 3 + SWING_R[k]) + 1)}
        m |= {(x, 36 + k) for x in range(7, 25) for k in range((0, 2, 3, 1, 0, 1, 2, 0, 1, 3, 2)[(x * 2) % 11])}
        f = X.hair(m, (), None, 42)
        for (x, y), ch in list(f.items()):                   # locks hanging side by side, each with its own wave
            if ch in "*LHh" and y > 5:
                k = next(i for i, b in enumerate(LOCKS) if x < b)
                v = math.sin((x - LOCKS[k] + (0.9 + 0.35 * (k % 3)) * math.sin(y * (0.31 + 0.07 * (k * 2 % 5)) + k * 2.3)) * (0.86 + 0.13 * (k * 3 % 4)) + k)
                s = (0.14 if x > 18 else 0.0) + 0.016 * (y - 8)
                f[(x, y)] = "L" if v > -0.15 + s else "H" if v > -0.85 + s else "h"
        for y in range(1, 8):
            f[(15, y)] = "h"
        return f
    front = [20, 19, 18, 17, 17, 16, 16, 16, 17, 17, 16, 15, 14]
    m = X.spans([(11, 18), (8, 20), (6, 21), (5, 22), (4, 22), (4, 23), (3, 22), (3, 21)] + [(3, b) for b in front])
    for y in range(8, 34):                                   # down the back, and a lock before the shoulder
        k = min(24, y - 8)
        m |= {(x, y) for x in range(3 - SWING_L[k] + max(0, y - 26) // 3, (14 if y < 24 else 13 - (y - 24) // 5) + SWING_R[k] // 2 + 1)}
    m |= {(x, 34 + k) for x, n in ((4, 1), (5, 3), (6, 2), (8, 1), (9, 3), (10, 2), (12, 1)) for k in range(n)}
    face = X.spans([(b + 1, 24) for b in front], 8)
    f = _waves(X.hair(m - face, face, None, 40), m, lambda x: (x < 9, x % 9), lambda x: 0.06 if x > 9 else 0.0)
    for q in ((12, 3), (13, 3), (11, 4), (12, 4), (10, 5), (11, 5)):
        f[q] = "*"
    return f
