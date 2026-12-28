"""LLM-1622: the small folk of the night watch, drawn at final size like the hen and
the cow (animals.py, cow.py) and as much of a caricature: a cheeky rabbit with one
bent ear, a smug crow with a corn grain in his beak, and Moses's dog, who is glad
about everything. Facing east -> {(x, y): colour}, feet on row 63. Standing only:
not yet packed.

    python tools/char-art/target/field.py OUT.png

draws them side by side, six times as large.
"""
import sys

from PIL import Image

from cow import EYE, PINK, WHITE, ball, egg, eye_side, head_shadow, mix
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


def rabbit():
    c, f = FUR, {}
    far = _stroke([(27, 34, 2.4), (30, 25, 3), (32, 21, 2.6), (37, 23, 2.2)])        # bent over
    _fill(f, far, (c[1], c[1], c[2], c[2]), c[0])
    _fill(f, egg(3, 53, 4.4, 4.4), c[5:8], c[0])                                     # the puff
    _fill(f, _stroke([(27, 52, 2), (30, 60, 2)]) | egg(31, 62, 3, 1.4), c[1:4], c[0])     # the far front paw
    body = egg(17, 52, 11, 8) | egg(22, 49, 7, 8)
    _fill(f, body, c[1:5], c[0])
    for x, y in _inside(body):
        if x + (y - 50) * 0.2 > 25 or y > 57:
            f[(x, y)] = c[6]
    haunch = egg(11, 53, 8.4, 7.6)
    _fill(f, haunch, c[1:5], c[0], mix(c[0], c[1], 0.55))
    _fill(f, _stroke([(22, 50, 2.6), (24, 60, 2)]) | egg(25, 62, 3, 1.4), c[1:5], c[0], mix(c[0], c[1], 0.6))
    foot = {(x, y) for x in range(5, 20) for y in range(59, 64) if not (y == 59 and x > 15) and (x, y) not in ((5, 59), (5, 63), (19, 60), (19, 63))}
    _fill(f, foot, (c[2], c[3], c[4], c[4]), c[0])                                   # the long foot
    for x in (15, 17):
        f[(x, 61)] = f[(x, 62)] = mix(c[0], c[1], 0.6)
    skull = egg(26, 41, 9.4, 8.2) | egg(31, 44, 6, 5)
    head_shadow(f, c, skull)
    _fill(f, skull, c[1:5], c[0], mix(c[0], c[1], 0.45))
    for x, y in egg(32, 45.5, 4.6, 3.8) | egg(28, 41, 4.4, 5):
        if (x, y) in skull and not _edge(skull, (x, y)):
            f[(x, y)] = c[6] if y < 46 else c[5]
    eye_side(f, 27, 38, False)
    for q in ((36, 42), (37, 42), (36, 43), (37, 43)):
        f[q] = PINK[0] if q == (37, 43) else PINK[1]
    for q in ((33, 47), (34, 47), (35, 46), (32, 46)):                               # the smile
        f[q] = mix(c[0], c[5], 0.2)
    for x in (34, 35):                                                               # two teeth
        f[(x, 48)] = f[(x, 49)] = WHITE
        f[(x, 50)] = c[0]
    f[(33, 48)] = f[(33, 49)] = f[(36, 48)] = f[(36, 49)] = c[0]
    for q in ((25, 45), (26, 45), (25, 46), (26, 46)):
        f[q] = PINK[1]
    near = _stroke([(23, 34, 2.8), (20, 25, 3.8), (17, 15, 2)])
    _fill(f, near, c[1:5], c[0])
    for q in _inside(near, 2):
        f[q] = PINK[2]
    return f


# ---- the crow ------------------------------------------------------------------

INK = ("0c0d14", "1d2030", "2b3046", "3f4766", "5f6b92")
HORNY = ("16161c", "3a3a44", "585864", "7c7c8a")
GRAIN = ("8a5a10", "e8b02c", "fbdc6a")


def crow():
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
    return f


# ---- the dog -------------------------------------------------------------------

COAT = ("14110f", "2a2622", "3c3630", "534b43", "6e645a", "cfc6b6", "e8e1d4", "fbf8f1")
TAN = ("8a5226", "b8743a", "d29456")
COLLAR = ("5a1a14", "a8392c", "d05a44")


def _paw(f, x, top, foot, far=False):
    c = COAT
    for y in range(top, foot + 1):
        for i in range(6):
            edge = i in (0, 5) or y == foot
            sock = y > foot - 6
            tone = (c[5] if far else c[6] if i > 2 else c[7]) if sock else (c[1] if far else c[3] if i < 3 else c[2])
            if not (edge and y < top + 5):
                f[(x + i, y)] = c[0] if edge else tone
    for y in (foot - 2, foot - 1):
        f[(x + 6, y)] = c[0]
        f[(x + 5, y)] = c[5] if far else c[7]
    f[(x + 6, foot)] = c[0]


def dog():
    c, f = COAT, {}
    tail = _stroke([(11, 43, 3), (5, 37, 3.4), (4, 29, 3), (8, 24, 1.8)])            # up, and it wags
    _fill(f, tail, c[1:5], c[0])
    for x, y in _inside(tail):
        if y < 31:
            f[(x, y)] = c[7] if x < 6 else c[6]
    _paw(f, 17, 50, 62, True)
    _paw(f, 37, 50, 62, True)
    body = egg(23, 46, 14, 8.6) | egg(33, 44, 10, 10)
    _fill(f, body, c[1:5], c[0])
    for x, y in _inside(body):
        if x - 0.5 * (44 - y) > 37 or y > 51 + (x < 14):
            f[(x, y)] = c[6] if y < 50 else c[5]
    _paw(f, 11, 48, 63)
    _paw(f, 30, 49, 63)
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
            f[(mx + x, my + y)] = "8a3440" if rim else "c4606c" if y == 0 else "f8aab0" if x == left + 1 else "d8707c" if x == left + 3 and y < 4 else "ec8e98"
    for x in range(5):                                       # dark behind it
        f[(mx + x, my - 1)] = c[0]
    ear = _stroke([(hx - 5, hy - 8, 3.4), (hx - 10, hy - 7, 4), (hx - 12, hy + 1, 3.4)])   # it flops
    _fill(f, ear, c[1:4], c[0])
    return f


FOLK = {"rabbit": rabbit, "crow": crow, "dog": dog}


def show(path):
    im = Image.new("RGBA", (72 * len(FOLK), 60), (120, 150, 90, 255))
    for i, draw in enumerate(FOLK.values()):
        for (x, y), c in draw().items():
            im.putpixel((72 * i + x + 8, y - 6), tuple(int(c[k:k + 2], 16) for k in (0, 2, 4)) + (255,))
    im.resize((im.width * 6, im.height * 6), Image.NEAREST).convert("RGB").save(path)


if __name__ == "__main__":
    show(sys.argv[1])
