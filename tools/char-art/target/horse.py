"""LLM-1582: the farm horse, drawn at final size with the cow's helpers (cow.py), a
caricature like her and the oxen: their eye, their outline, their flat tones. Small and
sturdy, a big head, upright ears, a mane of loose locks, a tail to its hocks. Each view
is a function -> {(x, y): colour}, hooves on row 63; east is mirrored for west.

It stands alone and knows nothing of a cart: with halter it wears a rope halter, with
harness, over it, the collar, the girth and the strap round its haunches. The shafts lie along
row SHAFT, and the girth is at column GIRTH.

    python tools/char-art/target/horse.py OUT.png     # every view, coat and step
"""
import sys

from cow import HOOF, STEP, ball, egg, eye_side, head_shadow, leg, mix
from work import _edge

# outline, dark, middle, light, highlight, star
COATS = {
    "bay": ("2c120a", "73321a", "934624", "ae5e33", "c67c4c", "f4e9d6"),
    "dun": ("3a2614", "96703e", "b48c54", "cca86e", "e0c48e", "f6ecd8"),
    "grey": ("2c2c34", "74747e", "94949e", "b2b2ba", "cecdd2", "f4f2ee"),
}
MANE = ("120c0a", "241a18", "3a2d29", "574640")      # and the lower legs
NOSE = ("2c1c18", "5c4238", "7a5a4c", "967262")
ROPE = ("4a3418", "a07c40", "d0ac68", "ecd296")
LEATHER = ("1e120a", "4a2e1a", "6a4426", "8c6038")
SHAFT, GIRTH = 37, 29


def _leg(f, c, x, top, foot, far=False, w=9, reach=0, bend=0):
    """A leg black from the knee down, the edge of the black uneven."""
    t = {}
    leg(t, c, x, top, foot, far, w, reach, bend)
    black = {c[0]: MANE[0], c[1]: MANE[1], c[2]: MANE[1 if far else 2], c[3]: MANE[2 if far else 3]}
    for (px, py), tone in t.items():
        f[(px, py)] = black.get(tone, tone) if foot - 12 + (px * 7) % 3 <= py <= foot - 4 else tone


def _locks(f, tops, lean=0.0):
    """Locks of hair side by side: (x, y, length) of each one's root."""
    mask = set()
    for x, y, n in tops:
        for k in range(n + 3):
            half = 3 if k < n * 0.55 else 2 if k < n * 0.85 else 1
            mask |= {(round(x - k * lean) + d, round(y + k)) for d in range(1 - half, half + 1)}
    xs, ys = [p[0] for p in mask], [p[1] for p in mask]
    ball(f, mask, MANE[1:], sum(xs) / len(xs), sum(ys) / len(ys) - 2, 15, 15, MANE[0])
    for i, (x, y, n) in enumerate(tops):
        for k in range(2, n - 1):
            q = (round(x - k * lean), round(y + k))
            if q in mask and not _edge(mask, q) and (i % 2 or k < n * 0.45):
                f[q] = MANE[1] if i % 2 else MANE[3]


def _ear(f, c, x, y, far=False, s=1):
    """Upright, its root at (x, y); s is the side its opening is on."""
    mask = {(x + i, y - j) for j in range(10) for i in range(-3 + j // 3, 4 - j // 2 - (j > 6))}
    ball(f, mask, (c[1], c[1], c[2], c[2]) if far else c[1:5], x, y - 3, 4, 6, c[0])
    if not far:
        for j in range(1, 7):
            f[(x + (s > 0), y - j)] = mix(c[1], c[0], 0.35)


def _band(f, pts, over, tones):
    """A strap or a rope along the points pts, only where it lies on over."""
    line = [p for p in pts if p in over]
    for x, y in line:
        f[(x, y)] = tones[1]
    for x, y in line:
        if (x, y + 1) in over and (x, y + 1) not in line:
            f[(x, y + 1)] = tones[0]


# ---- side on -------------------------------------------------------------------

def _tail_side(f, by, flick):
    mask = set()
    for i in range(16):
        t = i / 15
        x = 6.5 - 6.5 * min(1, t * 2.2) ** 0.8 + 1.6 * t * t - flick * 3 * t
        mask |= egg(x, 23 + by + 32 * t, 2.4 + 2.6 * (1 - abs(t - 0.55) / 0.55), 2.4)
    mask |= {(round(1 - flick * 2) + x, 57 + by + y) for x, y in ((0, 0), (1, 0), (2, 0), (1, 1), (1, 2), (3, 0), (3, 1))}
    ball(f, mask, MANE[1:], 3, 38 + by, 7, 20, MANE[0])
    for x, y0, n in ((1, 29, 15), (4, 36, 13)):
        for k in range(n):
            q = (x - round(flick * k / 9), y0 + by + k)
            if q in mask and not _edge(mask, q):
                f[q] = MANE[3] if x == 1 and k < 8 else MANE[1]


def _head_side(f, c, hx, hy, blink, chew, halter):
    skull = egg(hx, hy, 11.5, 11) | egg(hx + 5, hy + 4, 10, 9) | egg(hx + 10, hy + 9, 8, 7)
    head_shadow(f, c, skull)
    _ear(f, c, hx + 4, hy - 9, True)
    ball(f, skull, c[1:5], hx + 2, hy + 2, 15, 14, c[0], mix(c[0], c[1], 0.45))
    for q in egg(hx + 9, hy - 3.5, 1.9, 3.4):
        if q in skull and not _edge(skull, q):
            f[q] = c[5]
    muzzle = egg(hx + 13, hy + 11 + chew * 0.5, 7, 5.9)
    ball(f, muzzle, NOSE[1:], hx + 13, hy + 11, 7.2, 6.3, NOSE[0])
    for x, y in ((16, 8), (16, 9), (15, 8), (15, 9)):        # the nostril, then the smile
        f[(hx + x, hy + y)] = NOSE[0]
    for i, d in enumerate((0, 1, 1, 1, 0)):
        f[(hx + 9 + i, hy + 13 + d + chew)] = NOSE[0]
    eye_side(f, hx + 1, hy - 3, blink)
    if halter:
        on = skull | muzzle
        _band(f, [(hx + 6 + k // 4, hy + 1 + k) for k in range(17)] + [(hx - 7 + k, hy + 4 + k // 3) for k in range(14)]
              + [(hx - 7 - k // 5, hy + 4 - k) for k in range(10)], on, (ROPE[0], ROPE[2]))
        for x, y in ((6, 8), (7, 8), (6, 9), (7, 9)):
            f[(hx + x, hy + y)] = ROPE[3] if y == 8 else ROPE[1]
    _ear(f, c, hx - 3, hy - 10)
    lock = egg(hx + 1, hy - 11, 5.4, 2.2)                    # the forelock, down to the brow and no farther
    for x, n in ((2, 3), (3, 5), (4, 7), (5, 7), (6, 6), (7, 4)):
        lock |= {(hx + x + k // 4, hy - 11 + k) for k in range(n)}
    ball(f, lock, MANE[1:], hx + 2, hy - 10, 6, 5, MANE[0])
    for q in ((1, -11), (2, -11), (4, -9)):
        f[(hx + q[0], hy + q[1])] = MANE[3]


def east(coat="bay", legs=((0, 0, 0),) * 4, bob=0, blink=False, flick=0, nod=0, chew=0, halter=True, harness=False):
    """legs as cow.east: (hoof ahead, lifted, knee bent) for near fore, near hind, far
    fore, far hind."""
    c, f, by = COATS[coat], {}, -bob
    nf, nh, ff, fh = legs
    _leg(f, c, 45, 37, 62 - ff[1], True, 8, ff[0], ff[2])
    _leg(f, c, 18, 37, 62 - fh[1], True, 8, fh[0], -fh[2] - 1)
    _tail_side(f, by, flick)
    hx, hy = 62, 9 + by + nod
    neck = set()
    for i in range(9):
        t = i / 8
        neck |= egg(47 + (hx - 53) * t, 28 + by + (hy + 3 - 28 - by) * t, 13 - 3.4 * t, 12 - 2 * t)
    body = egg(31, 30 + by, 23.5, 14) | egg(16, 30 + by, 13, 14) | egg(45, 30 + by, 13.5, 14.5)
    ball(f, neck, c[1:5], 52, 20 + by, 15, 17, c[0])
    ball(f, body, c[1:5], 30, 30 + by, 28, 15.5, c[0], c[2])
    for x0, y0, rx, ry in ((44, 31, 9, 10), (16, 29, 9, 9)):  # the shoulder and the haunch, lit along their tops
        for x, y in egg(x0, y0 + by, rx, ry):
            if (x, y) in body and not _edge(body, (x, y)):
                v = (y - y0 - by) / ry
                f[(x, y)] = c[4] if v < -0.72 else c[3] if v < 0.15 else c[2]
    line = mix(c[0], c[1], 0.6)
    for x, y in ((35, 26), (34, 27), (34, 28), (34, 29), (34, 30), (35, 31), (35, 32), (26, 34), (26, 35), (25, 36), (25, 37), (24, 38)):
        f[(x, y + by)] = line
    _leg(f, c, 39, 37, 63 - nf[1], False, 9, nf[0], nf[2])
    _leg(f, c, 11, 36, 63 - nh[1], False, 9, nh[0], -nh[2] - 1)
    if harness:
        on = body | neck
        _band(f, [(x, round(33 + by - 3 * (1 - ((x - 3) / 14) ** 2 if 3 <= x <= 17 else 0))) for x in range(3, GIRTH)], body, LEATHER[1:3])
        for y in range(14 + by, 46 + by):
            for k, tone in enumerate((1, 3, 1, 0)):
                if (GIRTH + k, y) in body:
                    f[(GIRTH + k, y)] = LEATHER[tone]
    n = 11
    tops = []
    for i, long_ in enumerate((9, 13, 11, 15, 12, 16, 13, 15, 11, 12, 8)):
        t = i / (n - 1)
        tops.append((hx - 7 - (hx - 49) * t + 6 * t * (1 - t), hy - 10 + (27 + by - hy - 8) * t - 13.6 * t * (1 - t), long_))
    _locks(f, tops, 0.22)
    if harness:
        collar = set()
        for i in range(24):
            t = i / 23
            collar |= egg(43 + 9 * t + 8.4 * t * (1 - t), 14 + by + 28 * t, 3, 2.8)
        ball(f, collar, LEATHER[1:], 48, 26 + by, 8, 16, LEATHER[0])
        for i in range(27):                                  # the hame, a bent stick along it
            t = i / 26
            x, y = round(42 + 9 * t + 8.4 * t * (1 - t)), round(11 + by + 29 * t)
            f[(x, y)], f[(x - 1, y)] = ROPE[1], LEATHER[0]
    _head_side(f, c, hx, hy, blink, chew, halter)
    return f


# ---- from in front and from behind ------------------------------------------------

def _collar_ring(f, cx, cy, rx, ry):
    ring = egg(cx, cy, rx, ry) - egg(cx, cy, rx - 5.4, ry - 5.4)
    ball(f, ring, LEATHER[1:], cx, cy, rx, ry, LEATHER[0])
    for x, y in egg(cx, cy, rx - 2, ry - 2) - egg(cx, cy, rx - 3, ry - 3):      # the hames, a stick up each side
        if abs(x - cx) > rx * 0.55:
            f[(x, y)] = ROPE[1]


def south(coat="bay", lift=(0, 0), bob=0, chew=0, blink=False, halter=True, harness=False, **_):
    c, f, cx, by = COATS[coat], {}, 24, -bob
    _leg(f, c, cx - 11, 40, 59, True, 8)
    _leg(f, c, cx + 4, 40, 59, True, 8)
    body = egg(cx, 31 + by, 14.5, 16)
    ball(f, body, c[1:5], cx, 31 + by, 15, 17, c[0])
    _leg(f, c, cx - 11, 40, 63 - lift[0], False, 9)
    _leg(f, c, cx + 3, 40, 63 - lift[1], False, 9)
    line = mix(c[0], c[1], 0.6)
    for y in range(38 + by, 45 + by):                        # the chest's cleft
        f[(cx, y)] = line
    neck = egg(cx, 24 + by, 10.5, 11)
    ball(f, neck, c[1:5], cx, 22 + by, 11, 12, c[0], c[2])
    _locks(f, [(cx + 9, 6 + by, 13), (cx + 10, 10 + by, 14), (cx + 8, 12 + by, 15)], -0.1)
    if harness:
        _collar_ring(f, cx, 30 + by, 13.5, 13.5)
        for s in (-1, 1):                                    # the hames' ends
            for k in range(4):
                f[(cx + s * 7, 15 + by + k)] = ROPE[1]
    hy = 9 + by
    for s in (-1, 1):
        _ear(f, c, cx + s * 7 - (s > 0), hy - 8, s=-s)
    skull = egg(cx, hy, 11.5, 10.5) | egg(cx, hy + 8, 8, 10.5)
    head_shadow(f, c, skull)
    ball(f, skull, c[1:5], cx, hy + 3, 12, 16, c[0], line)
    for q in egg(cx, hy + 1, 2.2, 5.4):
        f[q] = c[5]
    ball(f, egg(cx, hy + 17 + chew * 0.5, 7.8, 5.6), NOSE[1:], cx, hy + 17, 8, 6, NOSE[0])
    for s in (-1, 1):
        for x, y in ((4, 15), (4, 16), (5, 15)):
            f[(cx + s * x, hy + y)] = NOSE[0]
    for x, dy in ((-3, 0), (-2, 1), (-1, 1), (0, 1), (1, 1), (2, 1), (3, 0)):
        f[(cx + x, hy + 19 + dy + chew)] = NOSE[0]
    for x0 in (cx - 10, cx + 6):
        eye_side(f, x0, hy - 2, blink)
    if halter:
        _band(f, [(cx + x, hy + 10 + (abs(x) < 4)) for x in range(-8, 9)] + [(cx + s * (10 - k // 3), hy + 4 + k) for s in (-1, 1) for k in range(8)],
              skull, (ROPE[0], ROPE[2]))
    lock = egg(cx, hy - 9, 6.4, 2.4)
    for x, n in ((-4, 4), (-3, 6), (-2, 7), (-1, 8), (0, 9), (1, 7), (2, 8), (3, 5), (4, 4)):
        lock |= {(cx + x, hy - 10 + k) for k in range(n)}
    ball(f, lock, MANE[1:], cx, hy - 8, 7, 6, MANE[0])
    for x, y in ((-2, -9), (-1, -9), (-1, -8), (2, -8)):
        f[(cx + x, hy + y)] = MANE[3]
    return f


def north(coat="bay", lift=(0, 0), bob=0, flick=0, harness=False, **_):
    c, f, cx, by = COATS[coat], {}, 24, -bob
    hy = 11 + by
    for s in (-1, 1):
        _ear(f, c, cx + s * 7 - (s > 0), hy - 8, True)
    ball(f, egg(cx, hy, 11, 10.5), c[1:5], cx, hy, 11.5, 11, c[0])
    ball(f, egg(cx, 19 + by, 10, 9), c[1:5], cx, 18 + by, 10, 10, c[0], c[2])
    _locks(f, [(cx - 2, hy - 9, 15), (cx + 3, hy - 9, 13), (cx - 1, hy - 10, 20), (cx + 1, hy - 10, 18)])
    if harness:
        _collar_ring(f, cx, 25 + by, 14, 12)
    _leg(f, c, cx - 11, 40, 59, True, 8)
    _leg(f, c, cx + 4, 40, 59, True, 8)
    body = egg(cx, 32 + by, 15, 15.5)
    ball(f, body, c[1:5], cx, 32 + by, 15.5, 16, c[0])
    for s in (-1, 1):                                        # the hips
        for q in egg(cx + s * 7, 24 + by, 4, 3):
            if q in body and not _edge(body, q):
                f[q] = c[4]
    _leg(f, c, cx - 12, 40, 63 - lift[0], False, 9)
    _leg(f, c, cx + 4, 40, 63 - lift[1], False, 9)
    if harness:
        _band(f, [(x, 34 + by - (abs(x - cx) > 9)) for x in range(cx - 15, cx + 16)], body, LEATHER[1:3])
    tail = set()
    for i in range(16):
        t = i / 15
        tail |= egg(cx + flick * 3 * t, 22 + by + 32 * t, 2.2 + 3 * (1 - abs(t - 0.5) / 0.55), 2.4)
    tail |= {(cx + round(flick * 3) + x, 56 + by + y) for x, y in ((-2, 0), (-1, 0), (0, 0), (1, 0), (-1, 1), (0, 1), (0, 2), (1, 1))}
    ball(f, tail, MANE[1:], cx, 38 + by, 6, 20, MANE[0])
    for x, y0, n in ((-1, 27, 20), (2, 32, 16)):
        for k in range(n):
            q = (cx + x + round(flick * 3 * (y0 + k - 22) / 32), y0 + by + k)
            if q in tail and not _edge(tail, q):
                f[q] = MANE[3] if x < 0 and k < 9 else MANE[1]
    return f


# ---- moving --------------------------------------------------------------------

BEAT = 110
LIFTS = [(0, 0), (2, 0), (4, 0), (2, 0), (0, 0), (0, 2), (0, 4), (0, 2)]
STILL = [(False, 0, 0), (False, 0, 1), (False, 1, 0), (False, 1, 0), (True, 0, 0), (False, -1, 0)]    # blink, flick, chew


def walk(facing, i, coat="bay", **wear):
    """Frame i of the eight-frame walk."""
    i %= 8
    bob = 1 if i % 4 in (1, 2) else 0
    if facing in ("east", "west"):
        nh, nf, fh, ff = (STEP[(i + k) % 8] for k in (0, 6, 4, 2))
        return east(coat, (nf, nh, ff, fh), bob, flick=(0, 0, 1, 1, 1, 0, 0, 0)[i], nod=(0, 1, 1, 0, 0, 1, 1, 0)[i], **wear)
    return (south if facing == "south" else north)(coat, lift=LIFTS[i], bob=bob, flick=(0, 1, 1, 1, 0, -1, -1, -1)[i], **wear)


def stand(facing, i, coat="bay", **wear):
    """Frame i of the standing loop."""
    blink, flick, chew = STILL[i % len(STILL)]
    view = {"east": east, "west": east, "south": south, "north": north}[facing]
    return view(coat, blink=blink, flick=flick, chew=chew, **wear)


def picture(f, facing="east", box=None):
    from PIL import Image
    x0, y0, x1, y1 = box or ((-10, -14, 90, 66) if facing in ("east", "west") else (0, -14, 48, 66))
    im = Image.new("RGBA", (x1 - x0, y1 - y0))
    for (x, y), tone in f.items():
        x, y = round(x), round(y)
        if x0 <= x < x1 and y0 <= y < y1:
            im.putpixel((x - x0, y - y0), tuple(int(tone[i:i + 2], 16) for i in (0, 2, 4)) + (255,))
    return im.transpose(Image.FLIP_LEFT_RIGHT) if facing == "west" else im


def main():
    from PIL import Image
    sheet = Image.new("RGBA", (1000, 80 * 3 * len(COATS)), (90, 130, 60, 255))
    y = 0
    for coat in COATS:
        for facing in ("west", "south", "north"):
            x = 0
            for f in [stand(facing, 0, coat), stand(facing, 4, coat, harness=True)] + [walk(facing, i, coat) for i in range(8)]:
                im = picture(f, facing)
                sheet.alpha_composite(im, (x, y))
                x += im.width
            y += 80
    sheet.save(sys.argv[1])


if __name__ == "__main__":
    main()
