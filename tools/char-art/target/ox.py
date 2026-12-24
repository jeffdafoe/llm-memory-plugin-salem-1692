"""LLM-1578: the ox, drawn at final size beside the cow (cow.py), whose helpers
it uses. A working ox of the red Devon kind New England farms kept: bigger than
the cow, deep in the chest, no udder, a heavy neck carried low, long horns with
dark tips. Facing east -> {(x, y): colour}, hooves on row 63; west is mirrored.

The yoke is a part of the pair, not of an ox: the near ox wears its near end
(yoke_near) and both wear a bow.
"""
from cow import EYE, HOOF, PINK, STEP, ball, egg, eye_side, head_shadow, leg, mix
from work import _edge

# outline, dark, middle, light, highlight; then the blaze and brush: dark, middle, light
OXEN = {
    "red": ("2a100a", "642616", "843620", "a24a2c", "bc6640", "cbb596", "e2d0b2", "f2e6d0"),
    "dark": ("180c08", "34180f", "4a2417", "613221", "7a4630", "42200f", "523018", "684428"),
}
HORN = ("5a4a34", "b8a684", "dacaa8", "f0e6cc")
TIP = ("241c16", "3e3026", "5a483a")
MUZZLE = ("5e3a30", "a87868", "c89a88", "dcb4a2")
WOOD = ("2a1c10", "7a5c36", "a68452", "cfae78", "ecd6a4")

WITHERS = (50, 21)             # where the yoke lies on his neck


def _tail(f, c, x, y, flick=0):
    pts = [(x, y), (x - 2, y + 3), (x - 3, y + 8), (x - 3 - flick, y + 14), (x - 3 - 2 * flick, y + 19)]
    for (ax, ay), (bx, by) in zip(pts, pts[1:]):
        for i in range(7):
            px, py = round(ax + (bx - ax) * i / 6), round(ay + (by - ay) * i / 6)
            for d in (-1, 0, 1):
                f[(px + d, py)] = c[0] if d else c[2]
    ex, ey = pts[-1]
    ball(f, egg(ex, ey + 3, 2, 4) | egg(ex, ey + 5, 1, 4), c[1:5], ex, ey + 3, 3, 5, c[0])


# A horn, root at the lower left: out of the poll, forward and up, the tip dark.
_HORN = (".........##.",
         "........#tT#",
         "........#tT#",
         ".......#tT#.",
         ".......#wT#.",
         "......#whh#.",
         "....##whh#..",
         "..##whhd#...",
         ".#whhhd#....",
         ".#hhhd#.....",
         "..####......")


def _horn(f, x, y, far):
    """(x, y) is the root's lower left."""
    tones = {"#": TIP[0], "t": TIP[2], "T": TIP[1], "w": HORN[3], "h": HORN[2], "d": HORN[1]}
    if far:
        tones.update({"w": HORN[1], "h": HORN[1], "d": HORN[0], "t": TIP[1]})
    for j, row in enumerate(_HORN):
        for i, ch in enumerate(row):
            if ch != ".":
                f[(x + i, y - len(_HORN) + 1 + j)] = tones[ch]


def _head(f, c, hx, hy, blink=False):
    """Carried low and ahead, a long face; (hx, hy) is its middle."""
    skull = egg(hx, hy, 11.5, 10.5) | egg(hx + 7, hy + 5, 9, 7.5)
    head_shadow(f, c, skull)
    _horn(f, hx + 3, hy - 8, True)
    ball(f, skull, c[1:5], hx, hy, 13, 11, c[0], mix(c[0], c[1], 0.45))
    for x, y in egg(hx + 8, hy - 2, 3, 5.5):                 # the blaze, or on the dark one a paler brow
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7] if x < hx + 9 else c[6]
    ball(f, egg(hx + 13, hy + 8, 6.4, 5.4), MUZZLE[1:], hx + 13, hy + 8, 6.4, 5.4, MUZZLE[0])
    for q in ((16, 6), (16, 7), (15, 6)):
        f[(hx + q[0], hy + q[1])] = MUZZLE[0]
    for i, dy in enumerate((0, 1, 1, 0)):
        f[(hx + 11 + i, hy + 10 + dy)] = MUZZLE[0]
    eye_side(f, hx + 2, hy - 2, blink)
    ear = egg(hx - 8, hy - 4, 6.4, 3.4)
    ball(f, ear, c[1:5], hx - 8, hy - 4, 6, 4, c[0])
    for q in egg(hx - 8, hy - 3, 3.4, 1.2):
        f[q] = PINK[1]
    _horn(f, hx - 3, hy - 7, False)
    for i, n in enumerate((2, 4, 5, 6, 4, 3)):               # the curls between the horns
        for k in range(n):
            f[(hx - 1 + i, hy - 11 + k + i // 3)] = c[2] if k < n - 1 else c[1]


def east(coat="red", legs=((0, 0, 0),) * 4, bob=0, blink=False, flick=0, nod=0):
    """legs as cow.east: (hoof ahead, lifted, knee bent) for near fore, near
    hind, far fore, far hind."""
    c, f = OXEN[coat], {}
    by = -bob
    nf, nh, ff, fh = legs
    leg(f, c, 49, 44, 62 - ff[1], True, 8, ff[0], ff[2])
    leg(f, c, 17, 44, 62 - fh[1], True, 8, fh[0], -fh[2] - 1)
    _tail(f, c, 5, 25 + by, flick)
    neck = egg(56, 30 + by, 13, 11.5) | egg(60, 34 + by, 9, 10)
    body = egg(32, 35 + by, 27, 15) | egg(16, 34 + by, 13, 14) | egg(47, 34 + by, 14, 15.5)
    ball(f, neck, c[1:5], 55, 32 + by, 16, 14, c[0])
    ball(f, body, c[1:5], 32, 35 + by, 29, 17, c[0], c[2])
    for x, y in egg(47, 37 + by, 9, 10):                     # the shoulder, lit along its top
        if (x, y) in body and not _edge(body, (x, y)):
            v = (y - 37 - by) / 10
            f[(x, y)] = c[4] if v < -0.72 else c[3] if v < 0.1 else c[2]
    for x, y in egg(16, 34 + by, 9, 9):                      # and the haunch
        if (x, y) in body and not _edge(body, (x, y)):
            v = (y - 34 - by) / 9
            f[(x, y)] = c[4] if v < -0.7 else c[3] if v < 0.15 else c[2]
    line = mix(c[0], c[1], 0.6)
    for x, y in ((37, 30), (36, 31), (36, 32), (35, 33), (35, 34), (35, 35), (35, 36), (36, 37), (36, 38), (37, 39),     # behind the shoulder
                 (26, 38), (26, 39), (25, 40), (25, 41), (24, 42), (24, 43)):                                          # and before the haunch
        f[(x, y + by)] = line
    for i, n in enumerate((3, 5, 6, 7, 7, 6, 4)):            # the dewlap's folds
        f[(57 + i, 42 + by + n // 3)] = c[1]
    leg(f, c, 42, 43, 63 - nf[1], False, 8, nf[0], nf[2])
    leg(f, c, 10, 42, 63 - nh[1], False, 8, nh[0], -nh[2] - 1)
    _head(f, c, 66, 31 + by + nod, blink)
    return f


def bow(f, bob=0):
    """The bent hickory bow round his neck: up both sides of it into the yoke."""
    by = -bob
    x0, y0 = WITHERS
    pts = [(x0 + 1, y0 + 1), (x0 + 1, y0 + 7), (x0 + 2, y0 + 13), (x0 + 4, y0 + 18), (x0 + 7, y0 + 22), (x0 + 11, y0 + 23)]
    px = {}
    for (ax, ay), (bx, by_) in zip(pts, pts[1:]):
        n = max(abs(bx - ax), abs(by_ - ay)) * 2
        for i in range(n + 1):
            x, y = round(ax + (bx - ax) * i / n), round(ay + (by_ - ay) * i / n) + by
            for d in (0, 1):
                px[(x + d, y)] = WOOD[4] if d == 0 else WOOD[2]
    for x, y in px:
        for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)):
            if q not in px:
                f[q] = WOOD[0]
    f.update(px)


def beam(dx, dy, bob=0):
    """The yoke, from his neck to his mate's (dx, dy away): a hewn beam thick over
    each neck, seen nearly end on."""
    f, by = {}, -bob
    x0, y0 = WITHERS
    px = {}
    n = max(abs(dx), abs(dy))
    for i in range(n + 1):
        t = i / n
        x, y = x0 + round(dx * t), y0 + round(dy * t) + by
        half = 5 if t < 0.3 or t > 0.7 else 4
        for k in range(-half, half + 1):
            for j in range(3):
                px[(x + k, y - j)] = k / half
    for (x, y), k in px.items():
        f[(x, y)] = WOOD[0] if _edge(px, (x, y)) else WOOD[4] if k < -0.4 else WOOD[3] if k < 0.3 else WOOD[2]
    # The near end: a sawn face the size of a hand.
    face = {(x0 + i, y0 + by + j) for i in range(-5, 6) for j in range(-4, 5)} - {(x0 + i, y0 + by + j) for i in (-5, 5) for j in (-4, 4)}
    for x, y in face:
        f[(x, y)] = WOOD[0] if _edge(face, (x, y)) else WOOD[4] if y < y0 + by - 1 else WOOD[3] if (x + y) % 5 else WOOD[2]
    return f


def step(i, coat, lag=0):
    """Frame i of the eight-frame walk, the feet lag places behind."""
    nh, nf, fh, ff = (STEP[(i + lag + k) % 8] for k in (0, 6, 4, 2))
    return east(coat, (nf, nh, ff, fh), 1 if (i + lag) % 4 in (1, 2) else 0, flick=(0, 0, 1, 1, 1, 0, 0, 0)[(i + lag) % 8],
                nod=(0, 1, 1, 0, 0, 1, 1, 0)[(i + lag) % 8])


MATE = (15, -23)                # where the far ox stands from the near one


def pair_east(i):
    """The yoked pair walking east, frame i: (behind the pole, before the pole)."""
    far, near = {}, {}
    bob = 1 if i % 4 in (1, 2) else 0
    mate = step(i, "dark", 3)
    bow(mate, bob)
    far.update({(x + MATE[0], y + MATE[1]): c for (x, y), c in mate.items()})
    near.update(beam(*MATE, bob))
    body = step(i, "red")
    end = beam(*MATE, bob)
    near.update(body)
    # The beam lies on his neck: over it, but behind his horns, ears and head.
    front = {(x, y) for (x, y) in body if x > 56}
    near.update({p: c for p, c in end.items() if p not in front})
    bow(near, bob)
    face = {p: c for p, c in end.items() if p[1] > WITHERS[1] - bob - 5 and p not in front}
    near.update(face)
    return far, near
