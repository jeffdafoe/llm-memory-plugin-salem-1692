"""LLM-1622: the small folk of the night watch, drawn at final size like the hen and
the cow (animals.py, cow.py) and as much of a caricature: a cheeky rabbit with one
bent ear, a smug crow with a corn grain in his beak, and Moses's dog, who is glad
about everything. Facing east -> {(x, y): colour}, feet on row 63. Not yet
packed.

    python tools/char-art/target/field.py OUT.png

draws them side by side, six times as large.
"""
import sys

from PIL import Image

from cow import EYE, PINK, WHITE, ball, egg, eye_side, head_shadow, mix
from deer import apple, bliss, crumbs, drops, wide_eye
from work import _edge


def _stroke(pts):
    """A thick line along pts [(x, y, r)], for ears and tails."""
    mask = set()
    for (ax, ay, ar), (bx, by, br) in zip(pts, pts[1:]):
        for i in range(11):
            t = i / 10
            r = ar + (br - ar) * t
            mask |= egg(ax + (bx - ax) * t, ay + (by - ay) * t, r, r)
    return mask


def _inside(mask, deep=1):
    for _ in range(deep):
        mask = {q for q in mask if not _edge(mask, q)}
    return mask


def _fill(f, mask, tones, out, soft=None):
    xs, ys = [q[0] for q in mask], [q[1] for q in mask]
    w, h = (max(xs) - min(xs)) / 2 + 1, (max(ys) - min(ys)) / 2 + 1
    ball(f, mask, tones, (max(xs) + min(xs)) / 2, (max(ys) + min(ys)) / 2, w, h, out, soft)


# ---- the rabbit ----------------------------------------------------------------

# outline, dark, middle, light, highlight; belly dark, middle, light
FUR = ("3c2c20", "7c6450", "9c8268", "b89e82", "d0b89c", "cdbfa8", "e6dac6", "f8f2e6")


def rabbit(up=0, stretch=0.0, ears=0.0, scared=None, eat=None):
    """up: px off the ground. stretch 0 sits, 1 flies at full length. ears: how far they
    lie back in the wind. eat: a row of NIBBLES."""
    c, f = FUR, {}
    k = stretch
    hx, hy = 26 + round(5 * k), 41 - up + round(3 * k)

    def at(x, y):
        return hx - 26 + x, hy - 41 + y

    if scared is None:
        far = _stroke([(*at(27, 34), 2.4), (*at(30 - 5 * ears, 25 + ears), 3), (*at(32 - 11 * ears, 21 + 2 * ears), 2.6),
                       (*at(37 - 21 * ears, 23 - ears), 2.2)])                       # bent over, or streaming
    else:                                                                            # the lazy ear stands up as well
        far = _stroke([(*at(28, 34), 2.6), (*at(29 - 5 * ears, 24 + 5 * ears), 3.6), (*at(29 - 12 * ears, 13 + 13 * ears), 1.8)])
    _fill(f, far, (c[1], c[1], c[2], c[2]), c[0])
    _fill(f, egg(3 - round(k), 53 - up - round(3 * k), 4.4, 4.4), c[5:8], c[0])      # the puff
    if k < 0.3 and eat and eat[0]:
        pass                                                                         # both paws hold the apple
    elif k < 0.3:
        _fill(f, _stroke([(27, 52 - up, 2), (30, 60 - up, 2)]) | egg(31, 62 - up, 3, 1.4), c[1:4], c[0])
    else:                                                                            # paws ahead, foot behind
        _fill(f, _stroke([(29, 51 - up, 2.2), (35 + 4 * k, 55 - up, 2)]), c[1:4], c[0])
        _fill(f, _stroke([(9, 55 - up, 2.6), (1 - 3 * k, 60 - up, 2)]), c[1:4], c[0])
    body = egg(17 + round(2 * k), 52 - up - round(2 * k), 11 + 2.5 * k, 8 - 1.2 * k) | egg(22 + round(4 * k), 49 - up, 7, 8 - 1.5 * k)
    _fill(f, body, c[1:5], c[0])
    for x, y in _inside(body):
        if x + (y + up - 50) * 0.2 > 25 + 5 * k or y > 57 - up - 2 * k:
            f[(x, y)] = c[6]
    if k < 0.3:
        haunch = egg(11, 53 - up, 8.4, 7.6)
    else:
        haunch = egg(11 - round(k), 52 - up, 8.6, 6.6)
    _fill(f, haunch, c[1:5], c[0], mix(c[0], c[1], 0.55))
    if k < 0.3:
        if not (eat and eat[0]):
            _fill(f, _stroke([(22, 50 - up, 2.6), (24, 60 - up, 2)]) | egg(25, 62 - up, 3, 1.4), c[1:5], c[0], mix(c[0], c[1], 0.6))
        foot = {(x, y) for x in range(5, 20) for y in range(59, 64)
                if not (y == 59 and x > 15) and (x, y) not in ((5, 59), (5, 63), (19, 60), (19, 63))}
        _fill(f, {(x, y - up) for x, y in foot}, (c[2], c[3], c[4], c[4]), c[0])     # the long foot
        for x in (15, 17):
            f[(x, 61 - up)] = f[(x, 62 - up)] = mix(c[0], c[1], 0.6)
    else:
        _fill(f, _stroke([(25, 51 - up, 2.8), (31 + 5 * k, 57 - up, 2.2)]), c[1:5], c[0], mix(c[0], c[1], 0.6))
        _fill(f, _stroke([(8, 56 - up, 3), (-1 - 4 * k, 62 - up, 2.2)]), c[2:5], c[0], mix(c[0], c[1], 0.6))
    skull = egg(hx, hy, 9.4, 8.2) | egg(hx + 5, hy + 3, 6, 5)
    head_shadow(f, c, skull)
    _fill(f, skull, c[1:5], c[0], mix(c[0], c[1], 0.45))
    for x, y in egg(hx + 6, hy + 4.5, 4.6, 3.8) | egg(hx + 2, hy, 4.4, 5):
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[6] if y < hy + 5 else c[5]
    if eat and eat[2]:
        bliss(f, hx + 1, hy - 2)
    elif scared is None:
        eye_side(f, hx + 1, hy - 3, False)
    else:
        wide_eye(f, hx - 1, hy - 5, c[0])
        drops(f, hx - 6, hy - 9, scared)
    for q in ((36, 42), (37, 42), (36, 43), (37, 43)):
        f[at(*q)] = PINK[0] if q == (37, 43) else PINK[1]
    if scared is None:
        for q in ((33, 47), (34, 47), (35, 46), (32, 46)):                           # the smile
            f[at(*q)] = mix(c[0], c[5], 0.2)
    else:
        for q in ((32, 48), (33, 47), (34, 47), (35, 47)):
            f[at(*q)] = "6e2a24"
    for x in (34, 35):                                                               # two teeth
        f[at(x, 48)] = f[at(x, 49)] = WHITE
        f[at(x, 50)] = c[0]
    for q in ((33, 48), (33, 49), (36, 48), (36, 49)):
        f[at(*q)] = c[0]
    for q in ((25, 45), (26, 45), (25, 46), (26, 46)):
        f[at(*q)] = PINK[1]
    if eat:
        _nibble(f, c, hx, hy, eat)
    near = _stroke([(*at(23, 34), 2.8), (*at(20 - 5 * ears, 25 + 5 * ears), 3.8), (*at(17 - 11 * ears, 15 + 14 * ears), 2)])
    _fill(f, near, c[1:5], c[0])
    for q in _inside(near, 2):
        f[q] = PINK[2]
    return f


# An apple as big as his head goes in, and all of it stays in his cheeks for a while:
# (apple's radius, cheek, eye shut, jaw down), milliseconds.
NIBBLES = (((6, 0, 0, 0), 110), ((5.4, 2, 0, 1), 70), ((4.4, 3, 0, 0), 70), ((3, 5, 0, 1), 70),
           ((0, 7, 0, 0), 170), ((0, 6, 1, 1), 70), ((0, 6, 1, 0), 70), ((0, 3, 1, 1), 70))


def _nibble(f, c, hx, hy, eat):
    r, cheek, _, jaw = eat
    if cheek:
        mid = hx + 4 + cheek * 0.1, hy + 5 + cheek * 0.35
        _fill(f, egg(*mid, 2.6 + cheek * 0.85, 2.2 + cheek * 0.7), (c[5], c[6], c[7], c[7]), mix(c[0], c[2], 0.3))
        for q in egg(mid[0] - 1.5, mid[1] + 0.5, 1 + cheek * 0.2, 1):
            f[q] = PINK[2]
        for x in (9, 10):                                                            # the teeth stay in front
            f[(hx + x, hy + 6 + jaw)] = f[(hx + x, hy + 7 + jaw)] = WHITE
            f[(hx + x, hy + 8 + jaw)] = c[0]
        for x in (8, 11):
            f[(hx + x, hy + 6 + jaw)] = f[(hx + x, hy + 7 + jaw)] = c[0]
    if r:
        x, y = hx + 12, hy + 11
        apple(f, x, y, r < 6, r)
        for dx, dy in ((-4, 4), (3, 4)):                                             # held in both paws
            _fill(f, egg(x + dx, y + dy, 2.6, 2), c[2:5], c[0])
        _fill(f, _stroke([(hx - 1, hy + 11, 2.2), (x - 5, y + 4, 1.8)]), c[1:5], c[0], mix(c[0], c[1], 0.6))
    if jaw:
        crumbs(f, hx + 14, hy + 13, jaw)


def rabbit_eats(view=None):
    return [((view or rabbit)(eat=b, ears=0.12 * (i % 2)), ms) for i, (b, ms) in enumerate(NIBBLES)]


def rabbit_hop(scared=False):
    """Sits, pushes off, flies, lands on his paws. 27 px a hop."""
    return [(rabbit(*p, i % 4 if scared else None), round(ms * 0.7) if scared else ms) for i, (p, ms) in enumerate((((0, 0, 0), 70), ((1, 0.5, 0.15), 50), ((6, 1, 0.5), 60), ((9, 0.9, 0.85), 70),
                                           ((6, 0.6, 0.9), 60), ((1, 0.35, 0.5), 50), ((0, 0, 0.2), 60)))]


# ---- the crow ------------------------------------------------------------------

INK = ("0c0d14", "1d2030", "2b3046", "3f4766", "5f6b92")
HORNY = ("16161c", "3a3a44", "585864", "7c7c8a")
GRAIN = ("8a5a10", "e8b02c", "fbdc6a")


def crow(grain=True):
    c, f = INK, {}
    for x, foot in ((12, 63), (18, 62)):                                             # two thin legs
        for y in range(56, foot):
            f[(x, y)], f[(x + 1, y)] = HORNY[1], HORNY[2]
        for i in range(-2, 5):
            f[(x + i, foot)] = HORNY[0] if i in (-2, 4) else HORNY[2]
    tail = _stroke([(6, 51, 3.4), (-2, 55, 3), (-6, 57, 1.8)])
    _fill(f, tail, c[1:4], c[0])
    body = egg(14, 50, 11, 8) | egg(20, 47, 7, 8)
    _fill(f, body, c[1:5], c[0])
    wing = egg(11, 50, 8, 5) | egg(3, 53, 5, 2.6)
    _fill(f, wing, c[1:4], c[0], c[0])
    for y0, x0s in ((54, (0, 4, 8)), (51, (3, 7, 11))):                                # feathers in two rows
        for x0 in x0s:
            for i in range(4):
                f[(x0 + i, y0 - i // 2)] = c[4] if i < 3 and y0 == 54 else c[3]
    _crow_head(f, c, 23, 38, grain)
    return f


def _crow_head(f, c, hx, hy, grain, scared=None, eat=None):
    """Drawn round (23, 38) and moved to (hx, hy). eat: stuck, toss, or what comes after."""
    own = {}
    _crow_face(own, c, grain and scared is None)
    if eat == "stuck":                                                               # he looks at it with both eyes
        skull = egg(23, 38, 9, 8.6)
        for q in list(own):
            if q in skull and not _edge(skull, q) and q[0] < 31 and q[1] < 42:
                own[q] = c[2]
        wide_eye(own, 22, 31, c[0], 1, 9, 9)
        apple(own, 43, 41, False, 5.4)
        for x in range(36, 40):                                                      # the beak goes in
            own[(x, 40)], own[(x, 41)] = HORNY[2], HORNY[0]
    elif eat == "toss":
        skull = egg(23, 38, 9, 8.6)
        for q in [q for q in own if q[0] > 31]:
            del own[q]
        for q in _stroke([(30, 35, 2.6), (34, 30, 2.8)]):
            own[q] = "6e2a30"
        _fill(own, _stroke([(31, 40, 2), (41, 34, 1.2)]), HORNY[1:], HORNY[0])
        _fill(own, _stroke([(28, 33, 2.4), (31, 22, 1.2)]), HORNY[1:], HORNY[0])
        apple(own, 41, 22, False, 5.4)
    if scared is not None:
        skull = egg(23, 38, 9, 8.6)
        for q in list(own):                                                          # off with the lid and the calm bill
            if q[0] > 31 or (q in skull and not _edge(skull, q) and q[1] < 42):
                own[q] = c[2]
        for q in [q for q in own if q[0] > 31]:
            del own[q]
        up = _stroke([(31, 36, 2.6), (40, 31, 1.4)])
        low = _stroke([(31, 42, 1.8), (38, 46, 1)])
        for q in _stroke([(31, 39, 2.4), (34, 39, 2.6)]):
            own[q] = "6e2a30"
        _fill(own, low, HORNY[1:], HORNY[0])
        _fill(own, up, HORNY[1:], HORNY[0])
        wide_eye(own, 21, 31, c[0], 0, 9, 9)
        for x, y in ((14, 27), (12, 30), (17, 25)):                                  # and every feather on end
            for k in range(3):
                own[(x + k, y + k)] = own[(x + k + 1, y + k)] = c[0]
        drops(own, 16, 28, scared)
    for (x, y), tone in own.items():
        f[(x - 23 + hx, y - 38 + hy)] = tone


def _crow_face(f, c, grain):
    for x, y in ((21, 28), (20, 27), (19, 29), (18, 28), (22, 29), (17, 30)):        # a tuft that never lies down
        for q in ((x, y), (x, y + 1), (x + 1, y + 1), (x, y + 2)):
            f[q] = c[0]
    skull = egg(23, 38, 9, 8.6)
    _fill(f, skull, c[1:5], c[0], c[0])
    top = (36, 35, 35, 35, 35, 36, 36, 37, 37, 38, 39, 40, 41, 42)                   # a beak for two crows
    low = (44, 44, 44, 44, 44, 43, 43, 43, 43, 42, 42, 43, 43, 43)
    beak = {(30 + i, y) for i in range(14) for y in range(top[i], low[i] + 1)}
    _fill(f, beak, HORNY[1:], HORNY[0])
    for i in range(1, 10):
        f[(30 + i, 41 - (i > 6))] = HORNY[0]
    if grain:
        _fill(f, egg(38, 43.5, 2.6, 2.4), GRAIN[1:], GRAIN[0])                           # the stolen grain
    ball_white = egg(26, 36.5, 3.6, 4)
    for q in ball_white:                                                             # a pale eye, for he is black
        f[q] = "e9e6da" if not _edge(ball_white, q) else c[0]
    for x in (26, 27, 28):
        for y in (36, 37, 38):
            f[(x, y)] = EYE
    f[(26, 36)] = WHITE
    for x in range(23, 31):                                                          # the lid, half down: smug
        for y in (33, 34):
            if (x, y) in skull:
                f[(x, y)] = c[3]
        f[(x, 35)] = c[0]


def crow_flies(beat=0.0, grain=False, rise=0, scared=None, eat=None):
    """beat: 1 with the wings up, -1 with them down."""
    c, f = INK, {}

    def wing(x, tones, out):
        """From the shoulder to a tip with three fingers. Halfway it is seen from its edge."""
        reach = 0.45 + 0.55 * abs(beat)
        lift = 27 * beat if beat > 0 else 17 * beat
        tip = (x - 15 * reach, 42 - lift)
        mid = (x - 4, 42 - lift * 0.55 - 2)
        mask = _stroke([(x, 43, 4.2), (*mid, 5.2 * (0.55 + 0.45 * abs(beat))), (*tip, 2.6)])
        for k, (dx, dy) in enumerate(((-5, 1), (-4, 4), (-1, 6))):
            mask |= _stroke([(*tip, 2), (tip[0] + dx, tip[1] + (dy - 3) * (1 if beat > 0 else -1), 1)])
        _fill(f, mask, tones, out)
        return mask

    wing(21, (c[1], c[1], c[2]), c[0])                                               # the far one
    tail = _stroke([(5, 44, 3.4), (-4, 45, 3.2), (-9, 45, 2.2)])
    _fill(f, tail, c[1:4], c[0])
    for x in (4, 8):                                                                 # his feet, tucked up
        for i in range(4):
            f[(x + i, 51)] = HORNY[2]
        f[(x - 1, 51)] = f[(x + 4, 51)] = HORNY[0]
    body = egg(13, 44, 12, 7) | egg(20, 42, 7, 7)
    _fill(f, body, c[1:5], c[0])
    if eat in ("throat", "crop"):                                                    # one sees where it is
        lump = egg(28, 46, 6, 5) if eat == "throat" else egg(22, 48, 7.4, 6)
        _fill(f, lump, c[1:5], c[0], c[1])
    _crow_head(f, c, 27, 37, grain, scared, eat)
    near = wing(16, c[2:5], c[0])
    for x, y in _inside(near):
        if (x * 2 + y) % 9 == 0:
            f[(x, y)] = c[4]
    return {(x, y - rise): tone for (x, y), tone in f.items()}


def crow_flight(grain=False, scared=False):
    return [(crow_flies(beat, grain, rise, i % 4 if scared else None), round(ms * 0.7) if scared else ms) for i, (beat, rise, ms) in enumerate(((1, 0, 70), (0.45, 1, 50), (-0.3, 3, 50), (-1, 4, 80), (-0.4, 3, 60), (0.4, 1, 60)))]


def crow_eats(view=None):
    """The apple is on his beak. He looks at it, throws it up, and swallows it whole."""
    beats = ((1, 0), (-0.3, 3), (-1, 4), (0.4, 1), (1, 0), (-0.3, 3), (-1, 4), (0.4, 1))
    did = ("stuck", "stuck", "stuck", "toss", "throat", "throat", "crop", "crop")
    ms = (100, 90, 110, 90, 80, 70, 90, 70)
    return [((view or crow_flies)(b, False, r, eat=e), t) for (b, r), e, t in zip(beats, did, ms)]


# ---- the dog -------------------------------------------------------------------

COAT = ("14110f", "2a2622", "3c3630", "534b43", "6e645a", "cfc6b6", "e8e1d4", "fbf8f1")
TAN = ("8a5226", "b8743a", "d29456")
COLLAR = ("5a1a14", "a8392c", "d05a44")


def _paw(f, x, top, foot, far=False, reach=0, bend=0):
    """A leg in one piece from the hip over the knee to the paw, which is reach px ahead."""
    c = COAT
    hip, paw = (x + 2.5, top + 1), (x + 2.5 + reach, foot - 2)
    knee = ((hip[0] + paw[0]) / 2 + bend * 1.2, (hip[1] + paw[1]) / 2)
    mask = _stroke([(*hip, 2.6), (*knee, 2.4), (*paw, 2)])
    mask |= {(round(paw[0]) + i, foot - k) for i in range(-3, 5) for k in range(4) if not (k == 3 and i in (-3, 4))}
    mask = {(a, b) for a, b in mask if b <= foot}
    for a, b in mask:
        if _edge(mask, (a, b)):
            if b > top + 3:                                                          # it grows out of the body
                f[(a, b)] = c[0]
        elif b > foot - 6:
            f[(a, b)] = c[5] if far else c[7] if a < paw[0] else c[6]
        else:
            f[(a, b)] = c[1] if far else c[3] if a < (hip[0] + paw[0]) / 2 else c[2]


def dog(legs=((0, 0, 0),) * 4, bob=0, wag=0, flap=0, loll=0):
    """legs: (paw ahead, lifted, knee bent) for near fore, near hind, far fore, far hind."""
    nf, nh, ff, fh = legs
    f = {}
    _paw(f, 17, 50, 62 - fh[1], True, fh[0], -fh[2])
    _paw(f, 37, 50, 62 - ff[1], True, ff[0], ff[2])
    for (x, y), tone in _dog_body(wag, flap, loll).items():
        f[(x, y - bob)] = tone
    under = {}
    _paw(under, 11, 48, 63 - nh[1], False, nh[0], -nh[2])
    _paw(under, 30, 49, 63 - nf[1], False, nf[0], nf[2])
    f.update(under)
    return f


# Gathered, pushing off, at full stretch, down on the fore paws, over them, and off again.
GALLOP = [
    (((-4, 3, 3), (6, 0, 1), (-2, 4, 3), (8, 0, 1)), 1, 0, 1, 0),
    (((3, 5, 3), (0, 0, 0), (5, 6, 3), (3, 0, 0)), 0, 1, 2, 1),
    (((9, 5, 0), (-7, 1, 0), (11, 4, 0), (-9, 2, 0)), 4, 1, 3, 2),
    (((8, 0, 0), (-9, 5, 1), (6, 1, 0), (-7, 6, 1)), 3, 0, 2, 1),
    (((1, 0, 0), (-3, 5, 3), (-2, 0, 0), (0, 6, 3)), 0, -1, 0, -1),
    (((-6, 0, 0), (4, 4, 2), (-8, 1, 1), (6, 4, 2)), 1, -1, 0, -1),
]


def dog_run():
    return [(dog(*pose), 60) for pose in GALLOP]


def _dog_body(wag=0, flap=0, loll=0):
    """All but the legs. wag and loll move the tail and the tongue; flap lifts the ear."""
    c, f = COAT, {}
    tail = _stroke([(11, 43, 3), (5, 37, 3.4), (4 - 2 * wag, 29 + abs(wag), 3), (8 - 5 * wag, 24 + 2 * abs(wag), 1.8)])            # up, and it wags
    _fill(f, tail, c[1:5], c[0])
    for x, y in _inside(tail):
        if y < 31 + abs(wag):
            f[(x, y)] = c[7] if x < 6 - 3 * wag else c[6]
    body = egg(23, 46, 14, 8.6) | egg(33, 44, 10, 10)
    _fill(f, body, c[1:5], c[0])
    for x, y in _inside(body):
        if x - 0.5 * (44 - y) > 37 or y > 51 + (x < 14):
            f[(x, y)] = c[6] if y < 50 else c[5]
    neck = egg(37, 37, 8, 8)
    _fill(f, neck, c[1:5], c[0], c[2])
    for x, y in _inside(neck):
        if x > 39:
            f[(x, y)] = c[6]
    hx, hy = 42, 27
    skull = egg(hx, hy, 12, 10.6) | egg(hx + 8, hy + 4, 8, 6)
    head_shadow(f, c, skull)
    for x in range(30, 48):                                                          # his collar, with a brass ring
        for k in range(4):
            y = 38 - (x - 38) // 7 + k
            if (x, y) in neck | body and (x + 1, y) in neck | body:
                f[(x, y)] = c[0] if k == 3 else COLLAR[2] if k == 0 else COLLAR[1]
    for q in egg(42, 41.5, 1.6, 1.6):
        f[q] = "8a6418"
    f[(42, 41)] = f[(41, 41)] = "e8c050"
    _fill(f, skull, c[1:5], c[0], c[1])
    muzzle = egg(hx + 11, hy + 5, 7.4, 5.4)
    for x, y in muzzle:
        if _edge(muzzle, (x, y)) and (x, y) not in skull:
            f[(x, y)] = c[0]
        elif not _edge(skull | muzzle, (x, y)):
            f[(x, y)] = c[7] if y < hy + 5 else c[6]
    for x, y in egg(hx + 8, hy - 6, 2.4, 6):                                         # the blaze
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7]
    for x, y in egg(hx + 1, hy + 6, 4.4, 2.6):                                       # tan cheeks
        if (x, y) in skull and (x, y) not in muzzle and not _edge(skull, (x, y)):
            f[(x, y)] = TAN[1] if y < hy + 6 else TAN[0]
    eye_side(f, hx + 2, hy - 2, False)
    halo = {(hx + 2 + i, hy - 2 + j) for i in range(-1, 6) for j in range(-1, 7)}
    for x, y in halo:                                                                # his eye is dark in a dark face
        if f.get((x, y)) not in (EYE, WHITE) and (x, y) in skull and (x, y) not in muzzle:
            f[(x, y)] = TAN[1]
    for i in range(3):                                                               # a tan brow
        f[(hx + 2 + i, hy - 5)] = f[(hx + 3 + i, hy - 6)] = TAN[2]
    nose = egg(hx + 17, hy + 2, 3, 2.4)
    for q in nose:
        f[q] = "0c0a0a" if _edge(nose, q) else "2c2626"
    f[(hx + 16, hy + 1)] = "6c625e"
    for i, dy in enumerate((0, 1, 2, 2, 2, 2, 2, 1, 0)):                             # a wide grin
        f[(hx + 6 + i, hy + 6 + dy)] = c[0]
    # The tongue comes out of the mouth and falls over the lower lip. Its upper end is
    # the line of the mouth itself, so it has no edge of its own there.
    mx, my = hx + 9, hy + 9
    for y, (left, right) in enumerate(((0, 4), (0, 4), (0, 5), (1, 6), (1, 6), (2, 6), (3, 5))):
        for x in range(left, right + 1):                     # it lolls: forward, and wider at its round end
            rim = x in (left, right) or y == 6
            f[(mx + x + round(loll * y / 5), my + y)] = "8a3440" if rim else "c4606c" if y == 0 else "f8aab0" if x == left + 1 else "d8707c" if x == left + 3 and y < 4 else "ec8e98"
    for x in range(5):                                       # dark behind it
        f[(mx + x, my - 1)] = c[0]
    ear = _stroke([(hx - 5, hy - 8, 3.4), (hx - 10 - flap, hy - 7 - flap, 4), (hx - 12 - 2 * flap, hy + 1 - 4 * flap, 3.4)])   # it flops
    _fill(f, ear, c[1:4], c[0])
    return f

# ---- from the front and from behind ----------------------------------------------
MID = 20                       # the middle of these views


def rabbit_south(up=0, air=0.0, ears=0.0, scared=None, eat=None):
    """Hopping toward us. air: 0 sits, 1 in full flight. ears: how far they lag behind."""
    c, f, cx, b = FUR, {}, MID, -up
    if scared is None:
        _fill(f, _stroke([(cx + 4, 34 + b, 2.4), (cx + 7 + 3 * ears, 26 + b + 5 * ears, 3), (cx + 13 + 2 * ears, 25 + b + 9 * ears, 2.4)]), c[1:5], c[0])
    else:
        far = _stroke([(cx + 4, 34 + b, 2.6), (cx + 6 + 4 * ears, 24 + b + 3 * ears, 3.6), (cx + 7 + 9 * ears, 15 + b + 9 * ears, 2)])
        _fill(f, far, c[1:5], c[0])
        for q in _inside(far, 2):
            f[q] = PINK[2]
    near = _stroke([(cx - 4, 34 + b, 2.6), (cx - 6 - 4 * ears, 24 + b + 3 * ears, 3.6), (cx - 7 - 9 * ears, 15 + b + 9 * ears, 2)])
    _fill(f, near, c[1:5], c[0])
    for q in _inside(near, 2):
        f[q] = PINK[2]
    if air > 0.3:                                                                    # the hind feet trail
        for s in (-1, 1):
            _fill(f, _stroke([(cx + s * 6, 56 + b, 2.6), (cx + s * 8, 62 + b, 2)]), c[1:4], c[0])
    else:
        for s in (-1, 1):
            _fill(f, egg(cx + s * 6.5, 56 + b, 4.6, 5.6), c[1:5], c[0])
    body = egg(cx, 52 + b, 8, 8.4 - air)
    _fill(f, body, c[1:5], c[0])
    for x, y in egg(cx, 53 + b, 4.6, 7):
        if (x, y) in body and not _edge(body, (x, y)):
            f[(x, y)] = c[6]
    for s in (-1, 1):
        if air > 0.3:                                                                # paws out in front of him
            _fill(f, egg(cx + s * 4, 57 + b, 2.8, 3.4), c[2:5], c[0])
        else:
            _fill(f, egg(cx + s * 6, 62 + b, 4, 1.7), (c[3], c[4], c[4]), c[0])
            _fill(f, _stroke([(cx + s * 2.4, 55 + b, 1.8), (cx + s * 2.4, 60 + b, 1.8)]), c[2:5], c[0], mix(c[0], c[1], 0.6))
    hx, hy = cx, 41 + b
    skull = egg(hx, hy - 1, 7.6, 8) | egg(hx, hy + 2.5, 9.4, 6)
    _fill(f, skull, c[1:5], c[0], mix(c[0], c[1], 0.45))
    if eat and eat[1]:
        _cheeks(f, c, hx, hy + 5, eat[1], c[5:8])
    for s in (-1, 1):
        for x, y in egg(hx + s * 3, hy + 4, 4.4, 3.8) | egg(hx + s * 5, hy, 3.6, 4.6):
            if (x, y) in skull and not _edge(skull, (x, y)):
                f[(x, y)] = c[6]
        for q in ((hx + s * 8, hy + 4), (hx + s * 7, hy + 4), (hx + s * 7, hy + 5)):
            f[q] = PINK[1]
    if eat and eat[2]:
        for x0 in (hx - 7, hx + 3):
            bliss(f, x0, hy - 2)
    elif scared is None:
        eye_side(f, hx - 7, hy - 3, False)
        eye_side(f, hx + 3, hy - 3, False)
    else:
        wide_eye(f, hx - 8, hy - 6, c[0], 0)
        wide_eye(f, hx + 1, hy - 6, c[0], 0)
        drops(f, hx - 8, hy - 8, scared)
    for q in ((-1, 2), (0, 2), (1, 2), (0, 3)):
        f[(hx + q[0], hy + q[1])] = PINK[1] if q != (0, 3) else PINK[0]
    for q in ((-3, 4), (-2, 5), (-1, 5), (0, 4), (1, 5), (2, 5), (3, 4)):
        f[(hx + q[0], hy + q[1])] = mix(c[0], c[5], 0.2)
    for x in (-1, 0, 1):
        for y in (6, 7, 8):
            f[(hx + x, hy + y)] = c[0] if x == 0 or y == 8 else WHITE
    for y in (6, 7, 8):
        f[(hx - 2, hy + y)] = f[(hx + 2, hy + y)] = c[0]
    if eat:
        for y in (6, 7, 8):                                                          # the jaw goes, the teeth stay
            f[(hx - 3, hy + y + eat[3])] = f[(hx + 3, hy + y + eat[3])] = c[5]
        if eat[0]:
            apple(f, hx, hy + 12, False, eat[0])
            if eat[0] < 6:
                for q in egg(hx, hy + 13 - eat[0], eat[0] * 0.6, 1.6):
                    f[q] = "fbf0cc"
            for s in (-1, 1):
                _fill(f, egg(hx + s * (eat[0] + 0.6), hy + 14, 2.2, 2.6), c[2:5], c[0])
        if eat[3]:
            crumbs(f, hx - 9, hy + 16, 1)
    return f


def _cheeks(f, c, hx, y, r, tones):
    """Both, out over the sides of his head."""
    for s in (-1, 1):
        mid = hx + s * (6 + r * 0.55), y
        _fill(f, egg(*mid, 2 + r * 0.75, 2 + r * 0.7), tones, mix(c[0], c[2], 0.3))
        for q in egg(mid[0] + s, y + 0.5, 1 + r * 0.12, 1):
            if tones == c[5:8]:
                f[q] = PINK[2]


def rabbit_north(up=0, air=0.0, ears=0.0, scared=None, eat=None):
    """Hopping away: mostly tail."""
    c, f, cx, b = FUR, {}, MID, -up
    if scared is None:
        _fill(f, _stroke([(cx + 4, 34 + b, 2.4), (cx + 7 + 3 * ears, 26 + b + 5 * ears, 3), (cx + 13 + 2 * ears, 25 + b + 9 * ears, 2.4)]), c[1:4], c[0])
    else:
        _fill(f, _stroke([(cx + 4, 34 + b, 2.6), (cx + 6 + 4 * ears, 24 + b + 3 * ears, 3.6), (cx + 7 + 9 * ears, 15 + b + 9 * ears, 2)]), c[1:5], c[0])
        drops(f, cx - 9, 32 + b, scared)
    _fill(f, _stroke([(cx - 4, 34 + b, 2.6), (cx - 6 - 4 * ears, 24 + b + 3 * ears, 3.6), (cx - 7 - 9 * ears, 15 + b + 9 * ears, 2)]), c[1:5], c[0])
    if eat and eat[1]:
        _cheeks(f, c, cx, 46 + b, eat[1] * 1.15, c[3:6])
    if eat and eat[3]:
        crumbs(f, cx + 13, 53 + b, 0)
    _fill(f, egg(cx, 40 + b, 7.6, 8) | egg(cx, 43.5 + b, 9.4, 6), c[1:5], c[0])
    body = egg(cx, 53 + b, 9.6, 8.4)
    _fill(f, body, c[1:5], c[0], c[1])
    for s in (-1, 1):
        if air > 0.3:                                                                # the soles of his long feet
            _fill(f, _stroke([(cx + s * 5, 58 + b, 2.6), (cx + s * 7, 63 + min(0, b + 3), 2.2)]), c[5:8], c[0])
        else:
            _fill(f, egg(cx + s * 6, 57 + b, 4.6, 5), c[1:5], c[0], mix(c[0], c[1], 0.55))
            _fill(f, egg(cx + s * 7, 62 + b, 4, 1.7), c[2:5], c[0])
    _fill(f, egg(cx, 55 + b, 4.8, 4.6), c[5:8], c[0])
    return f


def _hop(view, scared=False):
    return [(view(*p, i % 4 if scared else None), round(ms * 0.7) if scared else ms) for i, (p, ms) in enumerate((((0, 0, 0), 70), ((3, 0.5, 0.35), 50), ((7, 1, 0.55), 60), ((9, 1, 0.1), 70),
                                         ((6, 0.8, -0.25), 60), ((2, 0.4, -0.35), 50), ((0, 0, 0.15), 60)))]


def _wings(f, cx, y, beat, tones, out):
    """Both, spread to the sides. beat as in crow_flies."""
    for s in (-1, 1):
        lift = 19 * beat if beat > 0 else 12 * beat
        wide = 25 - 3 * abs(beat)
        tip, mid = (cx + s * wide, y - lift), (cx + s * wide * 0.62, y - lift * 0.35 - 1)
        mask = _stroke([(cx + s * 5, y + 1, 3.6), (*mid, 4.2), (*tip, 2.2)])
        for dx, dy in ((5, 0), (4, 4), (0, 6)):
            mask |= _stroke([(*tip, 2), (tip[0] + s * dx, tip[1] + (dy - 2 if beat > 0 else dy - 3), 1)])
        _fill(f, mask, tones, out)
        for q in _inside(mask):
            if (abs(q[0] - cx) + 2 * q[1]) % 9 == 0:
                f[q] = tones[-1]


def crow_south(beat=0.0, grain=False, rise=0, scared=None, eat=None):
    """scared and eat as from the side."""
    c, f, cx = INK, {}, MID
    _wings(f, cx, 48, beat, c[2:5], c[0])
    for s in (-1, 1):                                                                # his feet, tucked up
        for i in range(-1, 2):
            f[(cx + s * 4 + i, 54)] = HORNY[2]
    _fill(f, egg(cx, 47, 7.4, 7), c[1:5], c[0])
    if eat in ("throat", "crop"):
        y = 47 if eat == "throat" else 51
        _fill(f, egg(cx, y, 6.4, 5.6), c[1:5], c[0])
    hx, hy = cx, 36
    if scared is not None:                                                           # every feather on end
        for x, dx in ((-6, -3), (-3, -1), (3, 1), (6, 3)):
            for k in range(5):
                f[(hx + x + round(dx * k / 4), hy - 7 - k)] = f[(hx + x + 1 + round(dx * k / 4), hy - 7 - k)] = c[0]
    for x, y in ((0, -11), (-2, -10), (2, -10), (-3, -9), (1, -12)):
        for q in ((x, y), (x, y + 1), (x, y + 2)):
            f[(hx + q[0], hy + q[1])] = c[0]
    _fill(f, egg(hx, hy, 9, 8.4), c[1:5], c[0], c[0])
    if scared is not None or eat in ("stuck", "toss"):
        for s, x0 in ((-1, hx - 9), (1, hx + 1)):                                    # and both look at the apple
            wide_eye(f, x0, hy - 7, c[0], -s if eat == "stuck" else 0, 8, 9)
        if eat == "stuck":
            _fill(f, {(hx + i, hy + 2 + j) for j in range(5) for i in range(-4, 5) if abs(i) <= 4.2 - j * 0.3}, (HORNY[2], HORNY[3], "9a9aa8"), HORNY[0])
            apple(f, hx, hy + 9, False, 5.4)
        else:
            for q in egg(hx, hy + 5, 3.6, 4.4):
                f[q] = "6e2a30"
            _fill(f, {(hx + i, hy + j) for j in range(4) for i in range(-3, 4) if abs(i) <= j + 0.6}, HORNY[1:], HORNY[0])
            _fill(f, {(hx + i, hy + 8 + j) for j in range(4) for i in range(-3, 4) if abs(i) <= 3.4 - j}, HORNY[1:], HORNY[0])
        if eat == "toss":
            apple(f, hx, hy - 17, False, 5.4)
        if scared is not None:
            drops(f, hx - 9, hy - 8, scared)
        return {(x, y - rise): tone for (x, y), tone in f.items()}
    for s in (-1, 1):                                                                # both lids half down, each its own
        white = egg(hx + s * 4.5, hy - 1, 2.8, 3.2)
        for q in white:
            f[q] = "e9e6da"
        x0 = hx + s * 4 - (1 if s > 0 else 0)
        for x in range(2):
            for y in range(3):
                f[(x0 + x, hy - 1 + y)] = EYE
        f[(x0, hy - 1)] = WHITE
        for x in range(-3, 4):
            f[(hx + round(s * 4.5) + x, hy - 3)] = f[(hx + round(s * 4.5) + x, hy - 4)] = c[4]
            f[(hx + round(s * 4.5) + x, hy - 2)] = c[0]
    if grain:
        _fill(f, egg(hx, hy + 11, 2.8, 2.6), GRAIN[1:], GRAIN[0])
    beak = {(hx + i, hy + 1 + j) for j in range(11) for i in range(-4, 5) if abs(i) <= 4.2 - j * 0.38}
    _fill(f, beak, (HORNY[2], HORNY[3], "9a9aa8"), HORNY[0])                         # it comes at you first
    return {(x, y - rise): tone for (x, y), tone in f.items()}


def crow_north(beat=0.0, grain=False, rise=0, scared=None, eat=None):
    c, f, cx = INK, {}, MID
    if eat == "stuck":                                                               # it looks out past his cheek
        apple(f, cx + 8, 41, False, 5.4)
    elif eat == "toss":
        apple(f, cx, 19, False, 5.4)
    elif eat:
        y = 45 if eat == "throat" else 49
        _fill(f, egg(cx - 6, y, 5, 4.4) | egg(cx + 6, y, 5, 4.4), c[1:5], c[0])
    if scared is not None:
        for x, dx in ((-6, -3), (-3, -1), (3, 1), (6, 3)):
            for k in range(5):
                f[(cx + x + round(dx * k / 4), 30 - k)] = f[(cx + x + 1 + round(dx * k / 4), 30 - k)] = c[0]
        drops(f, cx - 9, 28, scared)
    _fill(f, egg(cx, 37, 8.6, 8), c[1:5], c[0])
    for x, y in ((0, -11), (-2, -10), (2, -10), (3, -9), (-1, -12)):
        for q in ((x, y), (x, y + 1), (x, y + 2)):
            f[(cx + q[0], 37 + q[1])] = c[0]
    _wings(f, cx, 47, beat, c[2:5], c[0])
    fan = _stroke([(cx, 50, 4), (cx - 5, 61, 2)]) | _stroke([(cx, 50, 4), (cx, 62, 2.4)]) | _stroke([(cx, 50, 4), (cx + 5, 61, 2)])
    _fill(f, fan, c[1:4], c[0])
    for x in (-2, 2):
        for y in range(55, 61):
            f[(cx + x, y)] = c[0]
    _fill(f, egg(cx, 47, 7.8, 7), c[1:5], c[0], c[1])
    return {(x, y - rise): tone for (x, y), tone in f.items()}


def _flight(view, grain, scared=False):
    return [(view(beat, grain, rise, i % 4 if scared else None), round(ms * 0.7) if scared else ms) for i, (beat, rise, ms) in
            enumerate(((1, 0, 70), (0.45, 1, 50), (-0.3, 3, 50), (-1, 4, 80), (-0.4, 3, 60), (0.4, 1, 60)))]


def _socks(f, x, top, foot, far=False):
    """A leg from the front or from behind."""
    c = COAT
    mask = {(x + i, y) for i in range(7) for y in range(top, foot + 1) if not (i in (0, 6) and y < foot - 3)} - {(x, foot), (x + 6, foot)}
    for q in mask:
        if _edge(mask, q):
            if q[1] > top + 2:
                f[q] = c[0]
        elif q[1] > foot - 6:
            f[q] = c[5] if far else c[7] if q[0] < x + 4 else c[6]
        else:
            f[q] = c[1] if far else c[3] if q[0] < x + 3 else c[2]


def dog_south(lift=(0, 0), bob=0, wag=0, flap=0, loll=0):
    """Running toward us, ears flying. lift: the fore paws, left and right."""
    c, f, cx, b = COAT, {}, 24, -bob
    tail = _stroke([(cx + 3 * wag, 34 + b, 2.6), (cx + 9 * wag, 22 + b, 2.8), (cx + 14 * wag, 14 + b, 1.8)])
    _fill(f, tail, c[1:5], c[0])                                                     # over his back, first left, then right
    for x, y in _inside(tail):
        if y < 19 + b:
            f[(x, y)] = c[7]
    _socks(f, cx - 10, 47, 60 - lift[1], True)
    _socks(f, cx + 4, 47, 60 - lift[0], True)
    body = egg(cx, 44 + b, 10.6, 10)
    _fill(f, body, c[1:5], c[0])
    for x, y in egg(cx, 47 + b, 6, 8.6):
        if (x, y) in body and not _edge(body, (x, y)):
            f[(x, y)] = c[7] if y < 47 + b else c[6]
    _socks(f, cx - 9, 48, 63 - lift[0])
    _socks(f, cx + 3, 48, 63 - lift[1])
    for x in range(cx - 8, cx + 9):                                                  # his collar
        for k in range(3):
            f[(x, 38 + b + k - (abs(x - cx) > 5))] = COLLAR[2] if k == 0 else COLLAR[1]
    _fill(f, egg(cx, 42 + b, 1.6, 1.6), ("e8c050",) * 4, "8a6418")
    hx, hy = cx, 27 + b
    skull = egg(hx, hy, 11.4, 10.4)
    _fill(f, skull, c[1:5], c[0], c[1])
    for x, y in egg(hx, hy - 4, 2.6, 7):                                             # the blaze
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[7]
    for s in (-1, 1):
        for x, y in egg(hx + s * 5.5, hy, 3.8, 4.6) | egg(hx + s * 8, hy + 5, 2.4, 2.4):
            if (x, y) in skull and not _edge(skull, (x, y)):
                f[(x, y)] = TAN[1] if y < hy + 4 else TAN[0]
    muzzle = egg(hx, hy + 6.5, 7, 5.2)
    for q in muzzle:
        f[q] = c[7] if q[1] < hy + 8 else c[6]
        if _edge(muzzle, q) and (q not in skull or _edge(skull, q)):
            f[q] = c[0]
    eye_side(f, hx - 8, hy - 3, False)
    eye_side(f, hx + 4, hy - 3, False)
    for y in range(8):                                                               # his tongue, in the middle of the grin
        left, right = (-2, 2) if y < 7 else (-1, 1)
        for x in range(left, right + 1):
            f[(hx + x + round(loll * y / 5), hy + 10 + y)] = "8a3440" if x in (left, right) or y == 7 else "d8707c" if x == 0 else "f8aab0"
    for x, dy in ((-5, 0), (-4, 1), (-3, 2), (-2, 2), (-1, 2), (0, 1), (1, 2), (2, 2), (3, 2), (4, 1), (5, 0)):
        f[(hx + x, hy + 8 + dy)] = c[0]
    nose = egg(hx, hy + 4, 3.2, 2.4)
    for q in nose:
        f[q] = "0c0a0a" if _edge(nose, q) else "2c2626"
    f[(hx - 1, hy + 3)] = "6c625e"
    for s in (-1, 1):
        _fill(f, _stroke([(hx + s * 8, hy - 7, 3.2), (hx + s * (13 + flap), hy - 4 - 3 * flap, 3.8), (hx + s * (14 + 3 * flap), hy + 3 - 5 * flap, 3)]), c[1:4], c[0])
    return f


def dog_north(lift=(0, 0), bob=0, wag=0, flap=0, loll=0):
    """Running away from us, the tail in front of everything."""
    c, f, cx, b = COAT, {}, 24, -bob
    hx, hy = cx, 27 + b
    for s in (-1, 1):
        _fill(f, _stroke([(hx + s * 8, hy - 7, 3.2), (hx + s * (13 + flap), hy - 4 - 3 * flap, 3.8), (hx + s * (14 + 3 * flap), hy + 3 - 5 * flap, 3)]), c[1:4], c[0])
    _fill(f, egg(hx, hy, 11.4, 10.4), c[1:5], c[0])
    for x in range(cx - 7, cx + 8):
        for k in range(3):
            f[(x, 36 + b + k)] = COLLAR[2] if k == 0 else COLLAR[1]
    _socks(f, cx - 9, 47, 60 - lift[1], True)
    _socks(f, cx + 3, 47, 60 - lift[0], True)
    _fill(f, egg(cx, 46 + b, 11.4, 10), c[1:5], c[0])
    _socks(f, cx - 10, 48, 63 - lift[0])
    _socks(f, cx + 4, 48, 63 - lift[1])
    tail = _stroke([(cx, 45 + b, 3), (cx + 5 * wag, 35 + b, 3.4), (cx + 11 * wag, 27 + b, 1.8)])
    _fill(f, tail, c[2:5], c[0])
    for x, y in _inside(tail):
        if y < 32 + b:
            f[(x, y)] = c[7]
    return f


def _bound(view):
    """The gallop seen along its line: both fore paws nearly together, up and down."""
    return [(view(lift, bob, wag, flap, loll), 60) for lift, bob, wag, flap, loll in (
        ((0, 1), 0, -1, 0, 0), ((3, 1), 1, -0.4, 0.5, 1), ((7, 6), 4, 0.4, 1, 1), ((6, 7), 3, 1, 1, 0), ((1, 3), 1, 0.4, 0.4, -1), ((0, 0), 0, -0.4, 0, -1))]


SOUTH = {"rabbit": lambda scared=False: _hop(rabbit_south, scared), "crow": lambda grain=False, scared=False: _flight(crow_south, grain, scared), "dog": lambda: _bound(dog_south)}
NORTH = {"rabbit": lambda scared=False: _hop(rabbit_north, scared), "crow": lambda grain=False, scared=False: _flight(crow_north, grain, scared), "dog": lambda: _bound(dog_north)}


# ---- end of these views


FOLK = {"rabbit": rabbit, "crow": crow, "dog": dog}


def show(path):
    im = Image.new("RGBA", (72 * len(FOLK), 60), (120, 150, 90, 255))
    for i, draw in enumerate(FOLK.values()):
        for (x, y), c in draw().items():
            im.putpixel((72 * i + x + 8, y - 6), tuple(int(c[k:k + 2], 16) for k in (0, 2, 4)) + (255,))
    im.resize((im.width * 6, im.height * 6), Image.NEAREST).convert("RGB").save(path)


if __name__ == "__main__":
    show(sys.argv[1])
