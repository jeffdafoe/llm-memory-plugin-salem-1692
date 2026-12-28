"""LLM-1622: the duck of the night watch, who takes no orders. The ducks of the pond
(animals.py) in two moods they do not have there: the charge, neck out, bill open and
wings up, after somebody ten times his size; and sitting down in the middle of the way.
Facing east -> {(x, y): colour}, feet on row 63. Not yet packed.
"""
from animals import BILL, DUCKS
from cow import EYE, PINK, WHITE, ball, egg, mix
from field import _fill, _inside, _stroke

MOUTH = ("6e1a22", "a8303a", "e07a80")


def _wing(f, tones, out, x, y, up, near):
    """Spread, with three fingers of feathers. up: 1 high above him, 0 held out behind."""
    tip = (x - 9 - 4 * (1 - up), y - 4 - 17 * up)
    mid = (x - 6, y - 3 - 8 * up)
    mask = _stroke([(x, y, 3.6), (*mid, 4.6), (*tip, 2.4)])
    for dx, dy in ((-5, -1), (-5, 3), (-3, 6)):
        mask |= _stroke([(*tip, 2), (tip[0] + dx, tip[1] + dy, 1)])
    _fill(f, mask, tones, out)
    if near:
        for q in _inside(mask):
            if (q[0] + 2 * q[1]) % 7 == 0:                                           # the edges of the feathers
                f[q] = tones[0]


def _leg(f, x, reach, up, far, top=54):
    """A thin leg and a foot much too big for it."""
    tones = BILL[:3] if far else BILL[1:]
    foot = (x + reach, 62 - up)
    for a, b in _stroke([(x, top, 0.6), ((x + foot[0]) / 2 - 1, 58 - up / 2, 0.6), (*foot, 0.6)]):
        f[(a, b)] = tones[1]
    web = {(round(foot[0]) + i, 63 - up - j) for i in range(-1, 6) for j in range(3) if not (j == 2 and i > 1) and not (j == 1 and i > 4)}
    for q in web:
        f[q] = tones[2]
    for i in range(-1, 6):
        f[(round(foot[0]) + i, 63 - up)] = BILL[0]


def _head(f, coat, hx, hy, open_=0.0, cross=False, shut=0):
    """open_: how wide the bill is open. shut: 0 looks, 1 one eye half closed, 2 asleep."""
    o, head, body, wing, ring = DUCKS[coat]
    if open_ > 0.2:
        gape = round(4 * open_)
        inside = {(hx + 4 + i, hy + 2 + j) for i in range(7) for j in range(-gape + 1, gape + 2) if abs(j - 0.5) <= gape * (i + 2) / 7 and i + abs(j - 0.5) * 0.8 < 6}
        for q in inside:
            f[q] = MOUTH[0]
        for i in range(2, 6):                                                        # his tongue, which also shouts
            f[(hx + 4 + i, hy + 3)] = MOUTH[2]
            f[(hx + 4 + i, hy + 4)] = MOUTH[1]
        upper = _stroke([(hx + 5, hy, 2), (hx + 12, hy - gape, 1.2)])
        lower = _stroke([(hx + 5, hy + 4, 1.4), (hx + 10, hy + 3 + gape, 0.8)])
        _fill(f, lower, BILL[1:], BILL[0])
        _fill(f, upper, BILL[1:], BILL[0])
    else:
        bill = {(hx + 6 + i, hy + 1 + j) for i in range(6) for j in range(4) if not (i > 4 and j in (0, 3))}
        ball(f, bill, BILL[1:], hx + 8, hy + 2, 4, 2, BILL[0])
        for i in range(2, 5):
            f[(hx + 6 + i, hy + 3)] = BILL[1]
    skull = egg(hx, hy, 7, 7)
    ball(f, skull, head, hx, hy, 7, 7, o)
    if cross:
        for x in range(5):                                                           # a white eye, for this look needs one
            for y in range(5):
                if not (x in (0, 4) and y in (0, 4)):
                    f[(hx + 1 + x, hy - 2 + y)] = WHITE
        for q in ((3, 1), (4, 1), (3, 2), (4, 2), (3, 0), (4, 0)):
            f[(hx + 1 + q[0], hy - 1 + q[1])] = EYE
        for i in range(7):                                                           # and a brow like a roof
            for j in range(2):
                f[(hx - 1 + i, hy - 5 + (i + 1) // 2 + j)] = o
        f[(hx, hy + 3)] = f[(hx + 1, hy + 3)] = PINK[1]
    elif shut == 2:
        for i, d in enumerate((0, 1, 1, 0)):
            f[(hx + 1 + i, hy + d)] = EYE
    else:
        for y in range(1 if shut else 0, 4):
            for x in range(3):
                f[(hx + 2 + x, hy - 2 + y)] = EYE
        f[(hx + 2, hy - 1)] = WHITE
        if shut:
            for x in range(4):
                f[(hx + 1 + x, hy - 1)] = o


def charge(coat="mallard", legs=((0, 0), (0, 0)), wings=1.0, bob=0, open_=1.0, fluff=()):
    """legs: (foot ahead, lifted) for the near and the far one."""
    o, head, body, wing, ring = DUCKS[coat]
    f = {}
    _leg(f, 17, *legs[1], True, 50 - bob)
    up = {}
    _wing(up, wing, mix(o, wing[0], 0.2), 20, 47, max(0.0, wings - 0.15), False)     # the far wing
    m = egg(13, 49, 10, 6.6) | egg(4, 45, 3.4, 3) | egg(1, 42, 1.6, 2.4) | egg(19, 47, 6, 6)
    ball(up, m, body, 13, 49, 12, 8, o)
    _fill(up, _stroke([(20, 45, 4.4), (28, 40, 3.6)]), (body[2],) * 4 if ring else body, o, body[1])
    if ring:                                                                         # his white collar, stretched
        for q in _stroke([(25, 45, 0.8), (22, 39, 0.8)]):
            f_q = up.get(q)
            if f_q and f_q != o:
                up[q] = "ffffff"
    _head(up, coat, 30, 37, open_, cross=True)
    _wing(up, wing[1:] + (body[1],), o, 14, 47, wings, True)
    for (x, y), tone in up.items():
        f[(x, y - bob)] = tone
    _leg(f, 12, *legs[0], False, 55 - bob)
    for x, y in fluff:                                                               # he leaves some behind
        f[(x, y)] = f[(x + 1, y)] = f[(x + 1, y + 1)] = body[3]
        f[(x + 2, y + 1)] = body[1]
    return f


def duck_charge(coat="mallard"):
    """Six pictures, 60 ms each: two steps, and the wings beat once."""
    return [(charge(coat, *pose), 60) for pose in (
        (((8, 0), (-8, 2)), 1.0, 0, 1.0, ((-9, 40),)),
        (((2, 0), (-4, 6)), 0.75, 1, 1.0, ((-13, 43),)),
        (((-5, 0), (4, 7)), 0.35, 3, 0.7, ((-16, 47),)),
        (((-8, 2), (8, 0)), 0.1, 1, 0.5, ()),
        (((-4, 6), (2, 0)), 0.4, 1, 0.8, ()),
        (((4, 7), (-5, 0)), 0.8, 3, 1.0, ()))]


def sits(coat="mallard", breath=0, shut=0, wag=0):
    """In the middle of the way, round as a loaf. No feet are to be seen."""
    o, head, body, wing, ring = DUCKS[coat]
    f, b = {}, -breath
    m = egg(14, 56 + b, 12.4, 7) | egg(14, 58, 11.4, 5) | egg(2 - wag, 51 + b, 3, 3) | egg(-wag, 49 + b, 1.4, 2) | egg(20, 53 + b, 6, 6)
    m = {(x, y) for x, y in m if y <= 63}
    ball(f, m, body, 14, 55 + b, 13, 8, o)
    w = egg(11, 55 + b, 8, 4.4) | egg(3, 56 + b, 4, 2)
    ball(f, w, wing, 11, 55 + b, 9, 5, mix(o, wing[0], 0.4))
    if coat == "mallard":
        for x in range(5, 11):
            f[(x, 57 + b)] = "3c5ea8"
    hx, hy = 21, 44 + b
    ball(f, egg(hx - 1, hy + 6, 5, 4), (body[2],) * 4 if ring else head, hx, hy + 5, 6, 5, o, head[0])
    _head(f, coat, hx, hy, 0.0, False, shut)
    if ring:
        for x in range(hx - 5, hx + 4):
            f[(x, hy + 8)] = "f4f0e4"
            f[(x, hy + 7)] = "dcd6c6" if x in (hx - 5, hx + 3) else "ffffff"
    return f


def duck_sit(coat="mallard"):
    """He settles, dozes off, opens one eye to see if anybody minds, and dozes on."""
    return [(sits(coat, 0, 0, 0), 500), (sits(coat, 0, 0, 1), 120), (sits(coat, 0, 0, 0), 300), (sits(coat, 1, 2, 0), 600),
            (sits(coat, 0, 2, 0), 600), (sits(coat, 1, 2, 0), 600), (sits(coat, 0, 1, 0), 700)]

# ---- from the front and from behind ----------------------------------------------
MID = 20                       # the middle of these views


def _wings_wide(f, cx, y, up, tones, out):
    for s in (-1, 1):
        tip, mid = (cx + s * (15 + 4 * (1 - up)), y - 2 - 17 * up), (cx + s * 11, y - 1 - 8 * up)
        mask = _stroke([(cx + s * 6, y, 3.4), (*mid, 4.4), (*tip, 2.2)])
        for dx, dy in ((4, -2), (5, 2), (3, 5)):
            mask |= _stroke([(*tip, 1.8), (tip[0] + s * dx, tip[1] + dy, 1)])
        _fill(f, mask, tones, out)
        for q in _inside(mask):
            if (abs(q[0] - cx) + 2 * q[1]) % 7 == 0:
                f[q] = tones[0]


def _feet(f, cx, lift, bob, behind):
    for s, up in ((-1, lift[0]), (1, lift[1])):
        x = cx + s * 4
        for y in range(54 - bob, 62 - up):
            f[(x, y)], f[(x + 1, y)] = BILL[1], BILL[2]
        web = {(x + i, 63 - up - j) for i in range(-3, 5) for j in range(3 if not behind else 2) if not (j == 2 and i in (-3, 4))}
        for q in web:
            f[q] = BILL[2] if q[1] < 63 - up else BILL[0]


def charge_south(coat="mallard", lift=(0, 0), wings=1.0, bob=0, open_=1.0):
    """Coming for us. Run."""
    o, head, body, wing, ring = DUCKS[coat]
    f, cx, b = {}, MID, -bob
    _feet(f, cx, lift, bob, False)
    _wings_wide(f, cx, 47 + b, wings, wing[1:] + (body[1],), o)
    ball(f, egg(cx, 48 + b, 8.6, 8), body, cx, 48 + b, 10, 9, o)
    hx, hy = cx, 36 + b
    if ring:
        for x in range(hx - 5, hx + 6):
            f[(x, hy + 7)] = "dcd6c6" if abs(x - hx) == 5 else "ffffff"
            f[(x, hy + 8)] = "f4f0e4"
    ball(f, egg(hx, hy, 8, 7.4), head, hx, hy, 8, 8, o)
    for s in (-1, 1):
        for x, y in egg(hx + s * 3.6, hy - 1, 2.8, 3):
            f[(x, y)] = WHITE
        for q in ((0, 0), (1, 0), (0, 1), (1, 1), (0, -1), (1, -1)):
            f[(hx + s * 3 - (1 if s > 0 else 0) + q[0], hy + q[1])] = EYE
        for i in range(6):                                                           # two brows that meet
            for j in range(2):
                f[(hx + s * (1 + i), hy - 3 - i // 2 + j)] = o
    gape = round(1 + 4 * open_)
    mouth = egg(hx, hy + 4 + gape / 2, 4.4, 1.2 + gape / 2)
    for q in mouth:
        f[q] = MOUTH[0]
    for x in range(-2, 3):
        f[(hx + x, hy + 4 + gape)] = MOUTH[2]
        f[(hx + x, hy + 3 + gape)] = MOUTH[1]
    ball(f, egg(hx, hy + 3, 4.8, 1.9), BILL[1:], hx, hy + 3, 5, 2, BILL[0])
    ball(f, egg(hx, hy + 5 + gape, 3.8, 1.3), BILL[1:], hx, hy + 5 + gape, 4, 2, BILL[0])
    return f


def charge_north(coat="mallard", lift=(0, 0), wings=1.0, bob=0, open_=1.0):
    """After somebody else. A better view."""
    o, head, body, wing, ring = DUCKS[coat]
    f, cx, b = {}, MID, -bob
    ball(f, egg(cx, 36 + b, 7.6, 7.2), head, cx, 36 + b, 8, 8, o)
    if ring:
        for x in range(cx - 5, cx + 6):
            f[(x, 42 + b)] = f[(x, 43 + b)] = "ffffff"
    _feet(f, cx, lift, bob, True)
    _wings_wide(f, cx, 47 + b, wings, wing[1:] + (body[1],), o)
    ball(f, egg(cx, 49 + b, 8.6, 7.6), body, cx, 49 + b, 10, 9, o)
    ball(f, egg(cx, 50 + b, 4, 4.4) | egg(cx, 46 + b, 2.4, 3), body[1:], cx, 48 + b, 4, 5, mix(o, body[0], 0.4))   # the tail, up
    return f


def _rush(view, coat):
    return [(view(coat, *pose), 60) for pose in (((0, 4), 1.0, 0, 1.0), ((0, 7), 0.75, 1, 1.0), ((2, 3), 0.35, 3, 0.7),
                                                 ((4, 0), 0.1, 0, 0.5), ((7, 0), 0.4, 1, 0.8), ((3, 2), 0.8, 3, 1.0))]


def duck_charge_south(coat="mallard"):
    return _rush(charge_south, coat)


def duck_charge_north(coat="mallard"):
    return _rush(charge_north, coat)


# ---- end of these views
