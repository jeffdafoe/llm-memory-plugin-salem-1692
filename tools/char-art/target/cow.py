"""LLM-1071: the cow, drawn at final size beside the LLM-1067 villagers: a big
head with big low eyes, a round body, short legs. Each view is a function ->
{(x, y): colour}, hooves on row 63. Colours are hex, taken from a coat.
"""
import math

from wear import ellipse
from work import _edge

# outline, dark, middle, light, highlight; patch dark, middle, light
COATS = {
    "white": ("5a4636", "bfae98", "ddd0ba", "efe6d4", "fbf6ea", "7e4e32", "9c6642", "b88258"),
    "grey": ("2c2c34", "6c6c78", "8a8a96", "a6a6b0", "c2c2ca", "c8c2b8", "dedad0", "f0ece2"),
    "russet": ("34160e", "7a3a20", "9a5230", "b86c42", "d08a5c", "d8c4a8", "eadcc4", "f6eedc"),
    "golden": ("4a2e12", "a87434", "c8924a", "dcae66", "eecb8c", "e0d2b4", "efe6ce", "faf4e2"),
}
PINK = ("8a5048", "d89c90", "ecb8a8", "f8d2c2")
HORN = ("6a5a40", "c8b890", "e8dcba")
HOOF = ("1c1612", "3a2e26", "5a4a3c")
EYE, WHITE = "1e1614", "ffffff"


def ball(f, mask, tones, cx, cy, rx, ry, out=None, soft=None):
    """A rounded form, lit from above and a little from the left; tones dark to
    light. With soft, its outline is that tone where it lies on her own body."""
    under = set(f) if soft else set()
    for x, y in mask:
        if out and _edge(mask, (x, y)):
            inner = all(q in under or q in mask for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))
            f[(x, y)] = soft if soft and inner else out
        else:
            v = -((x - cx) / rx * 0.34 + (y - cy) / ry * 0.94)
            k = 0 if v < -0.62 else 1 if v < 0.12 else 2 if v < 0.62 else 3
            f[(x, y)] = tones[min(k, len(tones) - 1)]


def egg(cx, cy, rx, ry):
    m = ellipse(cx, cy, rx + 0.45, ry + 0.45)
    return {(x, y) for x, y in m                             # no single pixels sticking out
            if sum(q in m for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1))) > 1}


def leg(f, c, x, top, foot, dark=False, w=7, reach=0, bend=0):
    """A short leg with a hoof 3 px high. The hip stays at x; the hoof is reach
    px ahead of it and the knee bends bend px forward (a hind leg's hock, back)."""
    tones = (c[1], c[1], c[2], c[2]) if dark else (c[1], c[2], c[3], c[3])
    n = max(1, foot - top)
    for y in range(top, foot + 1):
        t = min(1.0, (y - top) / (n - 3))                    # the hoof stays flat
        at = x + round(reach * t + bend * 1.3 * max(0.0, 1 - abs(t - 0.55) / 0.45))
        for i in range(w):
            edge = i in (0, w - 1) or y == foot
            if y > foot - 4:
                f[(at + i, y)] = HOOF[0] if edge else HOOF[2] if i < 3 and not dark else HOOF[1]
            elif not (edge and y < top + 5):                 # it grows out of her body
                f[(at + i, y)] = c[0] if edge else tones[3 if i < 2 else 2 if i < 4 else 0]


def patches(f, mask, spots, c):
    for cx, cy, rx, ry in spots:
        for x, y in egg(cx, cy, rx, ry):
            if (x, y) in mask and not _edge(mask, (x, y)):
                v = -((x - cx) / rx * 0.5 + (y - cy) / ry * 0.8)
                f[(x, y)] = c[5] if v < -0.45 else c[6] if v < 0.35 else c[7]


def mix(a, b, t=0.5):
    """The colour t of the way from a to b."""
    return "".join("%02x" % round(int(a[i:i + 2], 16) * (1 - t) + int(b[i:i + 2], 16) * t) for i in (0, 2, 4))


def eye_side(f, ex, ey, blink):
    if blink:
        for i in range(5):
            f[(ex + i, ey + 3 + (1 if i in (1, 2, 3) else 0))] = EYE
    else:
        for y in range(6):
            for x in range(5):
                if (x in (0, 4)) and y in (0, 5):
                    continue
                f[(ex + x, ey + y)] = EYE
        for q in ((ex + 1, ey + 1), (ex + 2, ey + 1), (ex + 1, ey + 2), (ex + 2, ey + 2), (ex + 3, ey + 4)):
            f[q] = WHITE


def head_shadow(f, c, skull):
    """Her head's shadow on her neck and shoulder."""
    for x, y in {(x + dx, y + dy) for x, y in skull for dx, dy in ((-1, 0), (0, -1), (-2, 0), (-1, -1), (-1, 1), (-2, 1), (0, 1))} - skull:
        if f.get((x, y), c[0]) != c[0] and (x, y) in f:
            f[(x, y)] = mix(f[(x, y)], c[0], 0.28)


def head_side(f, c, hx, hy, blink=False, chew=0):
    """Facing east; (hx, hy) is the head's middle."""
    skull = egg(hx, hy, 12.5, 11) | egg(hx + 6, hy + 3, 9, 8)
    line = mix(c[0], c[1], 0.45)
    head_shadow(f, c, skull)
    ball(f, skull, c[1:5], hx, hy, 13, 11, c[0], line)
    for x, y in egg(hx + 8, hy - 4, 3.6, 7):                 # the blaze down her face
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7]
    muzzle = egg(hx + 11, hy + 6 + chew * 0.5, 7.4, 5.8)
    ball(f, muzzle, PINK[1:], hx + 11, hy + 6, 7.4, 6, PINK[0])
    for q in ((hx + 15, hy + 4), (hx + 15, hy + 5), (hx + 14, hy + 4)):
        f[q] = PINK[0]
    for i, dy in enumerate((0, 1, 1, 1, 0)):                 # the smile
        f[(hx + 8 + i, hy + 8 + dy + chew)] = PINK[0]
    ex, ey = hx + 2, hy - 1
    eye_side(f, ex, ey, blink)
    for q in ((ex - 1, ey + 7), (ex, ey + 7), (ex + 1, ey + 7), (ex, ey + 8)):
        f[q] = PINK[1]                                       # a blush
    for dx, back in ((5, True), (0, False)):                 # the far horn, then the near one
        horn = {(hx + dx + i + (j > 2), hy - 10 - j) for j in range(6) for i in range(4 - (j > 3) - (j > 4))}
        ball(f, horn, (HORN[1],) * 4 if back else HORN[1:], hx + dx, hy - 12, 3, 3, HORN[0])
    ear = egg(hx - 8, hy - 6, 6.2, 3.6)
    ball(f, ear, c[1:5], hx - 8, hy - 6, 6, 4, c[0])
    for x, y in egg(hx - 8, hy - 5, 3.2, 1.4):
        f[(x, y)] = PINK[2]
    for i, n in enumerate((2, 4, 3, 5, 4, 2)):               # the forelock
        for k in range(n):
            f[(hx + 2 + i, hy - 10 + k + i // 2)] = c[2] if k < n - 1 else c[1]


def head_down(f, c, hx, hy, blink=False, chew=0):
    """Grazing, facing east: the head tipped nose-down about its middle (hx, hy)."""
    skull = egg(hx, hy, 11.5, 11.5) | egg(hx + 2, hy + 6, 8.6, 8)
    head_shadow(f, c, skull)
    for dx in (3, 0):                                        # the far horn, then the near one
        bx, by = hx + 7 + dx, hy - 8 + dx // 2
        horn = egg(bx, by, 2, 2) | egg(bx + 2, by - 1, 2, 2) | {(bx + 3 + i, by - 5 + j) for i in range(3) for j in range(4)}
        ball(f, horn, (HORN[1],) * 4 if dx else HORN[1:], bx + 2, by - 2, 3, 3, HORN[0])
    ball(f, skull, c[1:5], hx, hy, 12, 13, c[0], mix(c[0], c[1], 0.45))
    for x, y in egg(hx + 8, hy + 2, 4, 7):                   # the blaze down her face
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7]
    ball(f, egg(hx + 3, hy + 12 + chew * 0.5, 7.2, 6.2), PINK[1:], hx + 3, hy + 12, 7.2, 6.4, PINK[0])
    for q in ((7, 13), (7, 14), (6, 14)):                    # the nostril
        f[(hx + q[0], hy + q[1])] = PINK[0]
    for dx, dy in ((-1, 11), (-1, 12), (0, 13), (1, 14), (2, 14)):   # the smile
        f[(hx + dx - chew, hy + dy)] = PINK[0]
    eye_side(f, hx, hy, blink)
    for q in ((-4, 5), (-3, 5), (-4, 6), (-3, 6)):
        f[(hx + q[0], hy + q[1])] = PINK[1]                  # a blush
    for i, n in enumerate((3, 5, 6, 5, 3)):                  # the forelock
        for k in range(n):
            f[(hx + 3 + i, hy - 10 + k + i // 2)] = c[2] if k < n - 1 else c[1]
    ball(f, egg(hx - 6, hy - 7, 6.2, 3.6), c[1:5], hx - 6, hy - 7, 6, 4, c[0])
    for q in egg(hx - 6, hy - 6, 3.2, 1.4):
        f[q] = PINK[2]


def tail(f, c, x, y, flick=0):
    pts = [(x, y), (x - 2, y + 2), (x - 3, y + 5), (x - 4 - flick, y + 9), (x - 4 - 2 * flick, y + 13)]
    for (ax, ay), (bx, by) in zip(pts, pts[1:]):
        for i in range(5):
            px, py = round(ax + (bx - ax) * i / 4), round(ay + (by - ay) * i / 4)
            for d in (-1, 0, 1):
                f[(px + d, py)] = c[0] if d else c[2]
    ex, ey = pts[-1]
    ball(f, egg(ex, ey + 3, 2, 3) | egg(ex, ey + 4, 1, 4) | egg(ex, ey + 4, 3, 1), c[5:8], ex, ey + 3, 3, 4, c[0])


GRAZE = (65, 42)               # the middle of a grazing head
SPOTS = [(22, 32, 9, 7), (43, 45, 8, 6), (38, 26, 6, 4), (12, 45, 4, 5)]


def east(coat="white", legs=((0, 0, 0),) * 4, bob=0, graze=0, chew=0, blink=False, flick=0, nod=0):
    """legs: (hoof ahead, lifted, knee bent) for near fore, near hind, far fore,
    far hind."""
    c, f = COATS[coat], {}
    by = -bob
    nf, nh, ff, fh = legs
    leg(f, c, 46, 46, 62 - ff[1], True, reach=ff[0], bend=ff[2])
    leg(f, c, 19, 46, 62 - fh[1], True, reach=fh[0], bend=-fh[2] - 1)
    tail(f, c, 8, 28 + by, flick)
    body = egg(33, 38 + by, 26, 15) | egg(18, 37 + by, 12.5, 13.5) | egg(48, 37 + by, 11.5, 13)
    ball(f, body, c[1:5], 33, 38 + by, 27, 16, c[0])
    patches(f, body, [(x, y + by, a, b) for x, y, a, b in SPOTS], c)
    for x in (23, 28):                                       # the teats, then the udder over them
        for y in range(55 + by, 60 + by):
            f[(x - 1, y)] = f[(x + 1, y)] = PINK[0]
            f[(x, y)] = PINK[0] if y == 59 + by else PINK[1]
    ball(f, egg(26, 52 + by, 6, 3) | egg(26, 53 + by, 4, 3), PINK[1:], 26, 52 + by, 6, 4, PINK[0])
    for y in range(52 + by, 56 + by):
        f[(26, y)] = PINK[1]
    leg(f, c, 40, 45, 63 - nf[1], reach=nf[0], bend=nf[2])
    leg(f, c, 12, 44, 63 - nh[1], reach=nh[0], bend=-nh[2] - 1)
    if graze:
        neck = egg(54, 35, 9, 10) | egg(58, 37, 8, 8)
        ball(f, neck, c[1:5], 54, 35, 13, 15, c[0], c[2])
        head_down(f, c, *GRAZE, blink, chew)
    else:
        head_side(f, c, 60, 27 + by + nod, blink, chew)
    return f


def _ears_horns(f, c, cx, cy, back=False):
    for s in (-1, 1):
        ear = egg(cx + s * 16, cy - 3, 6, 3) | egg(cx + s * 15, cy - 3, 3, 4)
        ball(f, ear, c[1:5], cx + s * 16, cy - 3, 6, 4, c[0])
        if not back:
            for x, y in egg(cx + s * 16, cy - 2.4, 3, 1.4):
                f[(x, y)] = PINK[2]
        horn = {(cx + s * (7 + i + (j > 2) + (j > 4)), cy - 9 - j) for j in range(6) for i in range(4 - (j > 3) - (j > 4))}
        ball(f, horn, HORN[1:], cx + s * 9, cy - 13, 3, 4, HORN[0])


def south(coat="white", lift=(0, 0), bob=0, chew=0, blink=False, graze=0, flick=0):
    c, f = COATS[coat], {}
    cx, by = 24, -bob
    leg(f, c, cx - 13, 46, 60, True)
    leg(f, c, cx + 7, 46, 60, True)
    body = egg(cx, 37 + by, 17, 16.5)
    ball(f, body, c[1:5], cx, 37 + by, 17, 17, c[0])
    patches(f, body, [(cx - 12, 30 + by, 6, 6), (cx + 13, 42 + by, 5, 6)], c)
    leg(f, c, cx - 11, 48, 63 - lift[0])
    leg(f, c, cx + 5, 48, 63 - lift[1])
    hy = 34 + by + graze
    _ears_horns(f, c, cx, hy)
    skull = egg(cx, hy, 13.5, 11.5)
    ball(f, skull, c[1:5], cx, hy, 14, 12, c[0])
    for x, y in egg(cx, hy - 2, 3.4, 9):
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7]
    muzzle = egg(cx, hy + 9 + chew * 0.5, 10.4, 6.2)
    ball(f, muzzle, PINK[1:], cx, hy + 9, 10.5, 6.5, PINK[0])
    for s in (-1, 1):
        f[(cx + s * 4, hy + 7)] = f[(cx + s * 4, hy + 8)] = f[(cx + s * 5, hy + 7)] = PINK[0]
    for x, dy in ((-3, 0), (-2, 1), (-1, 1), (0, 0), (1, 1), (2, 1), (3, 0)):
        f[(cx + x, hy + 11 + dy + chew)] = PINK[0]
    for x0 in (cx - 10, cx + 6):
        if blink:
            for i in range(5):
                f[(x0 + i, hy + 1 + (1 if i in (1, 2, 3) else 0))] = EYE
            continue
        for y in range(6):
            for x in range(5):
                if x in (0, 4) and y in (0, 5):
                    continue
                f[(x0 + x, hy - 3 + y)] = EYE
        for q in ((1, 1), (2, 1), (1, 2), (2, 2), (3, 4)):
            f[(x0 + q[0], hy - 3 + q[1])] = WHITE
    for i, n in enumerate((2, 4, 5, 6, 5, 4, 2)):
        for k in range(n):
            f[(cx - 3 + i, hy - 12 + k)] = c[2] if k < n - 1 else c[1]
    return f


def udder_back(f, cx, cy, sway=0):
    """From behind: two round halves with a crease between, a teat under each."""
    for s in (-1, 1):                                        # the teats, darker at the tip
        x = cx + s * 3 + sway
        for y in range(cy + 3, cy + 7):
            f[(x - 1, y)] = f[(x + 1, y)] = PINK[0]
            f[(x, y)] = PINK[0] if y == cy + 6 else PINK[1]
    mask = egg(cx - 3, cy, 3, 4) | egg(cx + 3, cy, 3, 4) | egg(cx, cy - 1, 5, 3)
    ball(f, mask, PINK[1:], cx, cy, 7, 4.5, PINK[0])
    for y in range(cy, cy + 4):
        f[(cx, y)] = PINK[0] if y > cy + 1 else PINK[1]
    f[(cx - 3, cy - 1)] = f[(cx + 2, cy - 1)] = PINK[3]


def north(coat="white", lift=(0, 0), bob=0, flick=0, **_):
    c, f = COATS[coat], {}
    cx, by = 24, -bob
    _ears_horns(f, c, cx, 24 + by, True)
    ball(f, egg(cx, 23 + by, 12, 10), c[1:5], cx, 23 + by, 12, 10, c[0])
    leg(f, c, cx - 13, 46, 60, True)
    leg(f, c, cx + 7, 46, 60, True)
    body = egg(cx, 38 + by, 17.5, 17)
    ball(f, body, c[1:5], cx, 38 + by, 18, 17, c[0])
    patches(f, body, [(cx - 10, 32 + by, 7, 6), (cx + 12, 42 + by, 5, 7)], c)
    udder_back(f, cx, 51 + by, flick if lift != (0, 0) else 0)
    leg(f, c, cx - 12, 47, 63 - lift[0])
    leg(f, c, cx + 6, 47, 63 - lift[1])
    tail(f, c, cx + 3, 26 + by, flick)
    return f


# ---- moving --------------------------------------------------------------------

# A leg's eight places: on the ground from ahead to behind, then lifted, bent
# and swung forward.
STEP = [(5, 0, 0), (3, 0, 0), (0, 0, 0), (-3, 0, 0), (-5, 0, 0), (-5, 2, 1), (-1, 3, 2), (4, 2, 2)]
BEAT = 125


def walk_east(coat="white"):
    """One leg after another, as a cow walks: hind, then the fore on its side,
    then the other two."""
    out = []
    for i in range(8):
        nh, nf, fh, ff = (STEP[(i + k) % 8] for k in (0, 6, 4, 2))
        out.append((east(coat, (nf, nh, ff, fh), 1 if i % 4 in (1, 2) else 0, flick=(0, 0, 1, 1, 1, 0, 0, 0)[i],
                         nod=(0, 1, 1, 0, 0, 1, 1, 0)[i]), BEAT))
    return out


def _walk(view, coat):
    lifts = [(0, 0), (2, 0), (4, 0), (2, 0), (0, 0), (0, 2), (0, 4), (0, 2)]
    return [(view(coat, lift=lifts[i], bob=1 if i % 4 in (1, 2) else 0, flick=(0, 1, 1, 1, 0, -1, -1, -1)[i]), BEAT) for i in range(8)]


def walk_south(coat="white"):
    return _walk(south, coat)


def walk_north(coat="white"):
    return _walk(north, coat)


def idle_east(coat="white"):
    """Grazing: head down, chewing, a blink and a flick of the tail."""
    return [(east(coat, graze=1, chew=c, blink=b, flick=t), 330) for c, b, t in ((0, False, 0), (1, False, 0), (0, False, 1), (1, False, 1), (0, True, 0))]


def idle_south(coat="white"):
    return [(south(coat, chew=c, blink=b), 330) for c, b in ((0, False), (1, False), (0, False), (1, False), (0, True))]


def idle_north(coat="white"):
    return [(north(coat, flick=t), 330) for t in (0, 1, 1, -1, 0)]
