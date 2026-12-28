"""LLM-1622: the deer of the night watch, drawn at final size like the cow (cow.py),
whose helpers it uses, and as much of a caricature: a head nearly as big as the
body is high, one big eye, stubby legs. A doe with her tail up, a buck who is sure
that the corn is his, and a spotted doe with a corn leaf in her mouth.
Facing east -> {(x, y): colour}, hooves on row 63. Not yet packed.

    python tools/char-art/target/deer.py OUT.png

draws the three side by side, six times as large.
"""
import sys

from PIL import Image

from cow import EYE, PINK, WHITE, ball, egg, eye_side, head_shadow, leg, mix
from work import _edge

# outline, dark, middle, light, highlight; cream dark, middle, light
COATS = {
    "doe": ("4a2412", "9a5a2e", "bd7a42", "d4965a", "e6b27a", "d9c3a0", "efe0c4", "fcf5e6"),
    "buck": ("35190e", "7a4526", "985c34", "b27545", "c8905c", "cdb592", "e6d5b8", "f8eedb"),
}
NOSE = ("120e0e", "2c2626", "5c5250")
MOSS = ("4a3a22", "8a7248", "ab9364", "c9b586")


def _ear(f, c, pts, back=False):
    """A big leaf-shaped ear along pts [(x, y, r)], pink inside on the near one."""
    mask = set()
    for (ax, ay, ar), (bx, by, br) in zip(pts, pts[1:]):
        for i in range(9):
            t = i / 8
            mask |= egg(ax + (bx - ax) * t, ay + (by - ay) * t, ar + (br - ar) * t, ar + (br - ar) * t)
    xs, ys = [p[0] for p in mask], [p[1] for p in mask]
    tones = (c[1],) * 3 + (c[2],) if back else c[1:5]
    ball(f, mask, tones, sum(xs) / len(xs), sum(ys) / len(ys), 6, 8, c[0])
    if not back:
        inner = {q for q in mask if not _edge(mask, q)}
        inner = {q for q in inner if not _edge(inner, q)}
        for q in inner:
            f[q] = PINK[2] if q[1] % 7 else PINK[1]


def wide_eye(f, x, y, line, look=-1, w=8, h=9):
    """A startled eye, white all round, the pupil small. look: -1 back over the shoulder,
    0 straight ahead."""
    mask = egg(x + w / 2 - 0.5, y + h / 2 - 0.5, w / 2 - 0.4, h / 2 - 0.4)
    for q in mask:
        f[q] = line if _edge(mask, q) else WHITE
    px = x + w // 2 - 1 + 2 * look
    for i in range(2):
        for j in range(3):
            f[(px + i, y + h // 2 - 1 + j)] = EYE


def drops(f, x, y, beat):
    """Two drops of sweat that fly off. beat 0 to 3."""
    for i, (dx, dy) in enumerate(((-2, -3), (-5, 1))):
        a, b = x + dx - 2 * beat, y + dy - beat + 2 * i
        for q, tone in (((0, 0), "eaf6fb"), ((0, 1), "9fd0e6"), ((1, 1), "eaf6fb"), ((-1, 1), "6fa9c6"), ((0, 2), "6fa9c6")):
            f[(a + q[0], b + q[1])] = tone


def _belly(f, body, c, top):
    """The cream underside of the body."""
    for x, y in body:
        line = top + round(((x - 30) / 11) ** 2) * 0.9 - (1 if x % 5 == 2 else 0)
        if y >= line and not _edge(body, (x, y)):
            f[(x, y)] = c[5] if y > top + 3 else c[6]


def _antlers(f, hx, hy):
    """Two short mossy twigs."""
    for dx, back in ((7, True), (0, False)):
        twig = set()
        for ax, ay, bx, by in ((0, 0, -3, -9), (-2, -5, 3, -9), (-3, -9, -5, -12)):
            for i in range(10):
                x, y = ax + (bx - ax) * i / 9, ay + (by - ay) * i / 9
                twig |= {(round(hx + dx + x) + i2, round(hy + y)) for i2 in (0, 1)}
        halo = {(x + i, y + j) for x, y in twig for i, j in ((1, 0), (-1, 0), (0, 1), (0, -1))} - twig
        for q in halo:
            if q not in f or not back:
                f[q] = MOSS[0]
        for x, y in twig:
            f[(x, y)] = MOSS[1] if back else MOSS[3] if y < hy - 8 else MOSS[2]


# kind: coat, and what this one has
DEER = {
    "doe": ("doe", {}),
    "buck": ("buck", {"horns": True, "tail_up": False}),
    "spotted": ("doe", {"spots": True, "leaf": True}),
}


STAND = ((0, 0, 0),) * 4


def east(kind="doe", legs=STAND, bob=0, flick=0, scared=None):
    """legs: (hoof ahead, lifted, knee bent) for near fore, near hind, far fore, far
    hind. The body rides bob px up; the legs stay on the ground. scared: None, or the beat
    of the sweat, 0 to 3."""
    coat, has = DEER[kind]
    c, f = COATS[coat], {}
    nf, nh, ff, fh = legs
    leg(f, c, 21, 47, 62 - fh[1], dark=True, w=5, reach=fh[0], bend=-fh[2] - 1)
    leg(f, c, 42, 46, 62 - ff[1], dark=True, w=5, reach=ff[0], bend=ff[2])
    for (x, y), tone in _body(c, flick=flick, scared=scared, **has).items():
        f[(x, y - bob)] = tone
    leg(f, c, 13, 45, 63 - nh[1], w=6, reach=nh[0], bend=-nh[2] - 1)
    leg(f, c, 33, 46, 63 - nf[1], w=6, reach=nf[0], bend=nf[2])
    return f


# A leg's eight places in a trot: on the ground from ahead to behind, then lifted, bent
# and swung forward. On the ground it goes back 3.5 px a beat, as fast as the deer goes on.
TROT = [(7, 0, 0), (4, 0, 0), (0, 0, 0), (-3, 0, 0), (-7, 0, 0), (-6, 3, 1), (0, 5, 2), (6, 3, 1)]
BEAT = 80
FLEE = 55


def walk_east(kind="doe"):
    """Near fore with far hind, then the other two."""
    out = []
    for i in range(8):
        one, two = TROT[i], TROT[(i + 4) % 8]
        out.append((east(kind, (one, two, two, one), bob=(0, 1, 2, 1, 0, 1, 2, 1)[i], flick=(0, 0, 1, 1, 1, 1, 0, 0)[i]), BEAT))
    return out


def flee_east(kind="doe"):
    """The trot, half again as fast, with a look back at who is coming."""
    return [(east(kind, (one, two, two, one), bob=(0, 2, 3, 2, 0, 2, 3, 2)[i], flick=(0, 1, 2, 1, 0, 1, 2, 1)[i], scared=i % 4), FLEE)
            for i, (one, two) in enumerate((TROT[i], TROT[(i + 4) % 8]) for i in range(8))]


def _body(c, spots=False, horns=False, tail_up=True, leaf=False, flick=0, scared=None):
    """All but the legs."""
    f = {}
    # The tail and the far ear: behind everything.
    if tail_up:
        t = egg(10, 32, 4, 6.5) | egg(8 - flick, 28, 3, 4)
        ball(f, t, c[5:8], 9, 30, 4, 7, c[0])
        for x, y in t:
            if x > 10 and not _edge(t, (x, y)):
                f[(x, y)] = c[2]
    else:
        t = egg(9, 40, 3, 5)
        ball(f, t, c[1:5], 9, 39, 3, 6, c[0])
        for x, y in t:
            if x < 9 and y > 38 and not _edge(t, (x, y)):
                f[(x, y)] = c[6]
    hx, hy = 51, 20
    if scared is not None:                                  # both ears flat
        _ear(f, c, [(hx - 3, hy - 9, 2), (hx - 10, hy - 11, 2.8), (hx - 16, hy - 10, 1.2)], back=True)
    elif horns:                                             # his far ear lies back, clear of the antlers
        _ear(f, c, [(hx + 8, hy - 6, 2), (hx + 13, hy - 8, 2.4), (hx + 16, hy - 9, 1.2)], back=True)
    else:
        _ear(f, c, [(hx + 4, hy - 7, 2.2), (hx + 7, hy - 13, 3.2), (hx + 9, hy - 18, 1.4)], back=True)

    # A round body, and a short thick neck that goes up out of the shoulder.
    body = egg(28, 40, 18, 10.8) | egg(36, 40, 11, 11)
    ball(f, body, c[1:5], 29, 40, 19, 12, c[0])
    _belly(f, body, c, 46)
    neck = set()
    for i in range(12):
        t = i / 11
        neck |= egg(40 + 8 * t, 37 - 12 * t, 8.5 - 1.5 * t, 8 - 1 * t)
    ball(f, neck, c[1:5], 43, 31, 10, 14, c[0], mix(c[0], c[1], 0.6))
    for x, y in neck:                                       # it grows out of her body
        if (x, y) in body and x < 41 and y > 33:
            f[(x, y)] = c[3] if y < 37 else c[2]
    for x, y in neck:                                       # the cream throat and chest
        if x - 0.55 * (37 - y) > 44 and not _edge(neck, (x, y)):
            f[(x, y)] = c[6] if y > 30 else c[5]
    if spots:
        for x, y in ((15, 34), (21, 32), (27, 32), (33, 33), (18, 38), (24, 36), (30, 37), (13, 39)):
            for q in ((x, y), (x + 1, y), (x, y + 1), (x + 1, y + 1)):
                f[q] = c[7]

    # The head: nearly as big as the body is high.
    skull = egg(hx, hy, 12.5, 11) | egg(hx + 8, hy + 4, 8, 6)
    head_shadow(f, c, skull)
    ball(f, skull, c[1:5], hx, hy, 13, 11, c[0], mix(c[0], c[1], 0.45))
    muzzle = egg(hx + 11, hy + 5.5, 6.4, 4.8)
    for x, y in muzzle:
        if _edge(muzzle, (x, y)) and (x, y) not in skull:
            f[(x, y)] = c[0]
        elif not _edge(skull | muzzle, (x, y)):
            f[(x, y)] = c[7] if y < hy + 5 else c[6] if y < hy + 9 else c[5]
    for x, y in egg(hx + 4.5, hy + 0.5, 6, 6.6):              # cream round the eye
        if (x, y) in skull and (x, y) not in muzzle and not _edge(skull, (x, y)):
            f[(x, y)] = c[6]
    if scared is None:
        eye_side(f, hx + 3, hy - 2, False)
    nose = egg(hx + 16, hy + 2.5, 3, 2.4)
    for q in nose:
        f[q] = NOSE[0] if _edge(nose, q) else NOSE[1]
    f[(hx + 15, hy + 1)] = f[(hx + 16, hy + 1)] = NOSE[2]
    if scared is None:
        for i, dy in enumerate((0, 1, 1, 1, 0)):             # the smile
            f[(hx + 8 + i, hy + 7 + dy)] = mix(c[0], c[5], 0.25)
    else:                                                    # oh no
        for q in egg(hx + 11, hy + 8 + scared % 2 * 0.5, 2, 1.6):
            f[q] = "6e2a24"
    for q in ((hx + 1, hy + 6), (hx + 2, hy + 6), (hx + 3, hy + 6), (hx + 2, hy + 7)):
        f[q] = PINK[1]                                       # a blush
    if horns:
        _antlers(f, hx + 1, hy - 9)
    if scared is not None:
        wide_eye(f, hx, hy - 5, c[0])
        for i in range(5):                                   # brows as high as they go
            f[(hx + 1 + i, hy - 8 - (i > 2))] = c[0]
        drops(f, hx - 9, hy - 14, scared)
        _ear(f, c, [(hx - 6, hy - 5, 2.6), (hx - 13, hy - 4, 3.6), (hx - 20, hy - 1, 1.4)])
        return f
    if horns:
        for i, dy in enumerate((0, 0, 1, 1, 2, 2)):          # he is sure the corn is his
            f[(hx + 2 + i, hy - 4 + dy)] = c[0]
    else:
        for q in ((hx + 2, hy - 2), (hx + 1, hy - 3), (hx + 2, hy)):   # her lashes
            f[q] = EYE
    _ear(f, c, [(hx - 6, hy - 6, 2.6), (hx - 11, hy - 11, 4), (hx - 15, hy - 15, 1.6)])
    if leaf:
        for i in range(13):
            w = 1 + min(i, 12 - i) // 3
            x0 = hx + 12 + round(3.2 * (1 - ((i - 5) / 7) ** 2))
            for k in range(-1, w + 2):
                f[(x0 + k, hy + 8 + i)] = "46601c" if k in (-1, w + 1) else "a8c04c" if k == 0 else "8aa83a"
    return f

# ---- from the front and from behind ----------------------------------------------
MID = 24                       # the middle of these views


def south(kind="doe", lift=(0, 0), bob=0, flick=0, scared=None):
    """Coming toward us. lift: the fore hooves off the ground, left and right."""
    coat, has = DEER[kind]
    c, f = COATS[coat], {}
    cx, b, horns = MID, -bob, has.get("horns")
    if not horns:                                                                    # the tail looks over her back
        _white_tail(f, c, cx + 5 + flick, 27 + b, False)
    leg(f, c, cx - 9, 46, 60 - lift[1], dark=True, w=5)
    leg(f, c, cx + 5, 46, 60 - lift[0], dark=True, w=5)
    body = egg(cx, 41 + b, 11.4, 10.6)
    ball(f, body, c[1:5], cx, 41 + b, 12, 11, c[0])
    neck = egg(cx, 33 + b, 7.4, 8)
    ball(f, neck, c[1:5], cx, 33 + b, 9, 10, c[0], c[1])
    for x, y in egg(cx, 41 + b, 5.6, 9.4):                                           # the cream chest
        if (x, y) in body | neck:
            f[(x, y)] = c[6] if y < 45 + b else c[5]
    leg(f, c, cx - 9, 47, 63 - lift[0], w=6)
    leg(f, c, cx + 3, 47, 63 - lift[1], w=6)
    hx, hy = cx, 20 + b
    for s in (-1, 1):
        if horns:
            twig = _limb([(hx + s * 4, hy - 8, 0.9), (hx + s * 7, hy - 15, 0.9), (hx + s * 5, hy - 20, 0.7)]) | _limb([(hx + s * 7, hy - 14, 0.8), (hx + s * 11, hy - 18, 0.7)])
            for q in {(x + i, y + j) for x, y in twig for i, j in ((1, 0), (-1, 0), (0, 1), (0, -1))} - twig:
                f[q] = MOSS[0]
            for q in twig:
                f[q] = MOSS[3] if q[1] < hy - 15 else MOSS[2]
        if scared is None:
            _ear(f, c, [(hx + s * 8, hy - 5, 2.6), (hx + s * 14, hy - 9, 4), (hx + s * 19, hy - 12, 1.6)])
        else:                                                                        # flat, and pointing down
            _ear(f, c, [(hx + s * 9, hy - 3, 2.4), (hx + s * 15, hy + 1, 3.4), (hx + s * 18, hy + 6, 1.4)])
    skull = egg(hx, hy, 11.4, 10.4)
    ball(f, skull, c[1:5], hx, hy, 12, 11, c[0], mix(c[0], c[1], 0.45))
    for s in (-1, 1):                                                                # cream round the eyes
        for x, y in egg(hx + s * 5.5, hy + 1, 4.6, 5.4):
            if (x, y) in skull and not _edge(skull, (x, y)):
                f[(x, y)] = c[6]
    muzzle = egg(hx, hy + 7, 6.6, 5)
    ball(f, muzzle, c[5:8], hx, hy + 7, 7, 5, mix(c[0], c[5], 0.55))
    if scared is None:
        eye_side(f, hx - 8, hy - 2, False)
        eye_side(f, hx + 4, hy - 2, False)
    else:
        for x0 in (hx - 9, hx + 2):
            wide_eye(f, x0, hy - 5, c[0], 0)
            for i in range(4):
                f[(x0 + 2 + i, hy - 8 - (i in (1, 2)))] = c[0]
    nose = egg(hx, hy + 4.5, 3, 2.2)
    for q in nose:
        f[q] = NOSE[0] if _edge(nose, q) else NOSE[1]
    f[(hx - 1, hy + 3)] = NOSE[2]
    if scared is None:
        for x, dy in ((-3, 0), (-2, 1), (-1, 1), (0, 0), (1, 1), (2, 1), (3, 0)):
            f[(hx + x, hy + 9 + dy)] = mix(c[0], c[5], 0.25)
    else:
        for q in egg(hx, hy + 9.5, 1.8, 1.4 + scared % 2 * 0.4):
            f[q] = "6e2a24"
        drops(f, hx - 9, hy - 9, scared)
        return f
    for s in (-1, 1):
        for q in ((hx + s * 9, hy + 5), (hx + s * 8, hy + 5)):
            f[q] = PINK[1]
        if not horns:                                                                # her lashes
            for q in ((s * 9, -2), (s * 10, -3)):
                f[(hx + q[0], hy + q[1])] = EYE
    if horns:                                                                        # one brow up, one down
        for i in range(6):
            f[(hx - 9 + i, hy - 5 + i // 2)] = f[(hx + 4 + i, hy - 5)] = c[0]
    if has.get("leaf"):
        for i in range(9):
            for k in range(-1, 3):
                f[(hx + 2 + k + i // 2, hy + 10 + i)] = "46601c" if k in (-1, 2) else "a8c04c" if k == 0 else "8aa83a"
    return f


def _limb(pts):
    out = set()
    for (ax, ay, ar), (bx, by, br) in zip(pts, pts[1:]):
        for i in range(9):
            t = i / 8
            x, y = round(ax + (bx - ax) * t), round(ay + (by - ay) * t)
            out |= {(x, y), (x + 1, y)}
    return out


def _white_tail(f, c, x, y, whole=True):
    t = egg(x, y, 4, 6.4) | egg(x, y - 4, 2.8, 4)
    ball(f, t, c[5:8], x, y, 4, 7, c[0])


def north(kind="doe", lift=(0, 0), bob=0, flick=0, scared=None):
    """Going away from us, the white tail up."""
    coat, has = DEER[kind]
    c, f = COATS[coat], {}
    cx, b, horns = MID, -bob, has.get("horns")
    hx, hy = cx, 20 + b
    for s in (-1, 1):
        if horns:
            twig = _limb([(hx + s * 4, hy - 8, 0.9), (hx + s * 7, hy - 15, 0.9), (hx + s * 5, hy - 20, 0.7)]) | _limb([(hx + s * 7, hy - 14, 0.8), (hx + s * 11, hy - 18, 0.7)])
            for q in {(x + i, y + j) for x, y in twig for i, j in ((1, 0), (-1, 0), (0, 1), (0, -1))} - twig:
                f[q] = MOSS[0]
            for q in twig:
                f[q] = MOSS[2] if q[1] < hy - 15 else MOSS[1]
        if scared is None:
            _ear(f, c, [(hx + s * 8, hy - 5, 2.6), (hx + s * 14, hy - 9, 4), (hx + s * 19, hy - 12, 1.6)], back=True)
        else:
            _ear(f, c, [(hx + s * 9, hy - 3, 2.4), (hx + s * 15, hy + 1, 3.4), (hx + s * 18, hy + 6, 1.4)], back=True)
            if s > 0:
                drops(f, hx - 10, hy - 9, scared)
    ball(f, egg(hx, hy, 11.4, 10.4), c[1:5], hx, hy, 12, 11, c[0])
    leg(f, c, cx - 8, 46, 60 - lift[1], dark=True, w=5)
    leg(f, c, cx + 4, 46, 60 - lift[0], dark=True, w=5)
    ball(f, egg(cx, 33 + b, 7.4, 8), c[1:5], cx, 33 + b, 9, 10, c[0], c[1])
    body = egg(cx, 42 + b, 12, 10.6)
    ball(f, body, c[1:5], cx, 42 + b, 13, 11, c[0], c[1])
    if has.get("spots"):
        for x, y in ((-8, 37), (-3, 34), (4, 35), (8, 38), (-9, 42), (9, 43)):
            for q in ((x, y), (x + 1, y), (x, y + 1), (x + 1, y + 1)):
                f[(cx + q[0], q[1] + b)] = c[7]
    for x, y in egg(cx, 47 + b, 6.4, 6):                                             # and all that is cream under it
        if (x, y) in body and not _edge(body, (x, y)):
            f[(x, y)] = c[6] if y < 48 + b else c[5]
    leg(f, c, cx - 10, 47, 63 - lift[0], w=6)
    leg(f, c, cx + 4, 47, 63 - lift[1], w=6)
    if horns:
        t = egg(cx + flick, 43 + b, 3, 5)
        ball(f, t, c[1:5], cx + flick, 43 + b, 3, 6, c[0])
    else:
        _white_tail(f, c, cx + flick, 38 + b)
    return f


def _trot(view, kind, scared=False):
    lifts = [(0, 0), (3, 0), (5, 0), (3, 0), (0, 0), (0, 3), (0, 5), (0, 3)]
    if scared:
        return [(view(kind, lifts[i], (0, 2, 3, 2, 0, 2, 3, 2)[i], (0, 1, 2, 1, 0, -1, -2, -1)[i], i % 4), FLEE) for i in range(8)]
    return [(view(kind, lifts[i], (0, 1, 2, 1, 0, 1, 2, 1)[i], (0, 1, 1, 1, 0, -1, -1, -1)[i]), BEAT) for i in range(8)]


def walk_south(kind="doe"):
    return _trot(south, kind)


def walk_north(kind="doe"):
    return _trot(north, kind)


def flee_south(kind="doe"):
    return _trot(south, kind, True)


def flee_north(kind="doe"):
    return _trot(north, kind, True)


# ---- end of these views


def show(path):
    im = Image.new("RGBA", (84 * len(DEER), 76), (120, 150, 90, 255))
    for i, kind in enumerate(DEER):
        for (x, y), c in east(kind).items():
            im.putpixel((84 * i + x, y + 10), tuple(int(c[k:k + 2], 16) for k in (0, 2, 4)) + (255,))
    im.resize((im.width * 6, im.height * 6), Image.NEAREST).convert("RGB").save(path)


if __name__ == "__main__":
    show(sys.argv[1])
