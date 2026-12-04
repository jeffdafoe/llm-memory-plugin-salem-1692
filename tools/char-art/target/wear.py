"""LLM-1067: what is worn on the head and shoulders, drawn at final size round
the approved heads: the hair styles, hats, spectacles, neckerchief, cape and
cloak. Each is a function facing -> {(x, y): character} in the standing grid's
coordinates, laid over a bald head (heads.PIECES["skull"]) and the clothes.

Hair is the approved hair's treatment: an outline, light on the crown's upper
left, strands running down, darker toward the ends and the right.
"""
import math

import work as K

CROWN_S = [(12, 19), (9, 22), (8, 23), (7, 24), (6, 25), (5, 26), (5, 26), (5, 26)]
CROWN_E = [(11, 18), (8, 20), (7, 21), (6, 22), (5, 22), (5, 23), (5, 23), (4, 23)]
DARK = {"*": "L", "L": "H", "H": "h", "h": "o"}


def spans(rows, y0=0):
    """{(x, y)} of rows of (first, last) columns, or several pairs per row."""
    out = set()
    for i, r in enumerate(rows):
        for a, b in (r if isinstance(r, list) else [r]):
            out |= {(x, y0 + i) for x in range(a, b + 1)}
    return out


def hair(mask, face=(), strand=None, length=20):
    """Colour a hair mask. face: the skin it frames, so that edge is soft."""
    f = {}
    face = set(face) - set(mask)
    for x, y in mask:
        around = [(x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)]
        if any(q not in mask and q not in face for q in around):
            f[(x, y)] = "o"
        elif any(q in face for q in around):
            f[(x, y)] = "h"
        else:
            t = 0.8 * y / length + 0.016 * (x - 15) + 0.05 * ((x * 5) % 4 - 1.5)   # ragged along the strands
            ch = "L" if t < 0.48 else "H" if t < 0.78 else "h"
            if 2 <= y <= 6 and abs((x - 8) + (y - 6) * 0.9 - 1.5) < 1.2 and x < 15:
                ch = "*"
            if strand and strand(x, y):
                ch = DARK[ch]
            f[(x, y)] = ch
    return f


def falling(x, y):
    """Strands running down from the crown, a little wider apart low down."""
    return y > 5 and (x + (1 if y < 9 else 0)) % 4 == 1 and (y > 8 or x % 8 == 1)


FACE_S = spans([(14, 17), (12, 19), (10, 21), (9, 22)] + [(8, 23)] * 9 + [(9, 22), (10, 21)], 7)


ENDS = [0, 1, 1, 0, -1, 0, 1, 1, 0, 0, 1, 0, -1, 0, 0, 1, 1]      # how far each column's hair falls past the cut


def uneven(mask, cut):
    """Hair cut near row cut, its ends a pixel or so longer and shorter."""
    low = {}
    for x, y in mask:
        low[x] = max(low.get(x, y), y)
    out = set()
    for x, y in mask:
        if y <= cut + ENDS[x % 17]:
            out.add((x, y))
    for x, y in low.items():
        if y == cut:
            out |= {(x, cut + k) for k in range(1, ENDS[x % 17] + 1)}
    return out


def bob(facing, fringe=False):
    """Straight, cut level at the chin; with a fringe, cut across the brow."""
    if facing == "south":
        face = spans([(8, 23)] * 9 + [(9, 22), (10, 21)], 11) if fringe else FACE_S
        outer = spans(CROWN_S + [(4, 27)] * 14)
        f = hair(uneven(outer, 21) - face, face, falling, 24)
        if fringe:                                           # the fringe's ends
            for x in range(8, 24):
                if x % 4 in (0, 1):
                    f[(x, 11)] = "h"
        return f
    if facing == "north":
        return hair(uneven(spans(CROWN_S + [(4, 27)] * 14), 21), (), falling, 24)
    front = [22] * 3 + [21, 19, 18, 18, 18, 18, 18, 19, 19, 19, 18] if fringe else [20, 19, 18, 17, 17, 17, 17, 17, 18, 18, 19, 19, 19, 18]
    return hair(uneven(spans(CROWN_E + [(4, b) for b in front]), 21), spans([(b + 1, 24) for b in front], 8), falling, 24)


def bob_fringe(facing):
    return bob(facing, True)


def bushy(facing):
    """Thick curly hair standing out round the head in round tufts."""
    cx, cy = (12.5 if facing == "east" else 15.5), 10.0
    mask = ellipse(cx, cy, 10.6, 10.2)
    for k in range(11):                                      # uneven tufts round the edge
        t = (k + 0.5) * 2 * math.pi / 11 - math.pi / 2
        r = 3.6 + 0.5 * (k % 3 - 1)
        mask |= ellipse(cx + 10.4 * math.cos(t), cy + 9.8 * math.sin(t), r, r - 0.2)
    mask = {(x, y) for x, y in mask if y <= 21 + ENDS[x % 17] + (1 if facing == "north" and 9 < x < 22 else 0)}
    face = set()
    if facing == "east":
        face = spans([(19, 26), (18, 26), (18, 26), (17, 26)] + [(17, 26)] * 12, 7)
    elif facing == "south":
        face = spans([(12, 19), (10, 21), (9, 22)] + [(8, 23)] * 10 + [(8, 23)] * 4, 8)
    mask -= face

    f = hair(mask, face, None, 26)
    for i, (x, y) in enumerate([(5, 4), (12, 1), (20, 2), (26, 6), (2, 10), (9, 8), (17, 6), (23, 11), (28, 13), (5, 15), (12, 13),
                                (19, 15), (25, 18), (8, 19), (15, 19), (1, 17), (30, 9)]):
        for dx, dy in ((0, 1), (0, 2), (1, 3), (2, 3), (3, 2)) if i % 2 else ((0, 2), (1, 1), (2, 1), (3, 2), (3, 3)):   # a curl
            q = (x + dx, y + dy)
            if f.get(q) in ("*", "L", "H"):
                f[q] = DARK[f[q]] if f[q] != "*" else "H"
    return f


def bound(facing):
    """Drawn back smooth from a centre parting into a knot at the nape."""
    if facing == "south":
        face = spans([(14, 17), (11, 20), (9, 22)] + [(8, 23)] * 10, 6)
        f = hair(spans(CROWN_S[:7] + [(5, 26)] * 8) - face, face, lambda x, y: (abs(x - 15.5) + y) % 5 < 1, 22)
        for y in range(1, 6):                                # the parting
            f[(15, y)] = "h"
        return f
    if facing == "north":
        f = hair(spans(CROWN_S[:7] + [(5, 26)] * 6 + [(6, 25), (6, 25), (7, 24), (8, 23), (10, 21)]), (),
                 lambda x, y: (abs(x - 15.5) * 0.8 + y * 0.5) % 4 < 0.8, 26)
        knot = spans([(13, 18), (11, 20), (10, 21), (10, 21), (10, 21), (10, 21), (11, 20), (13, 18)], 12)
    else:
        front = [21, 20, 19, 18, 13, 13, 13, 13, 13, 12]
        f = hair(spans(CROWN_E[:7] + [(5, b) for b in front]), spans([(b + 1, 24) for b in front], 7),
                 lambda x, y: (y * 2 + x) % 7 == 0 and x > 7, 24)
        knot = spans([(4, 8), (2, 10), (1, 10), (1, 10), (1, 10), (2, 10), (4, 8)], 13)
    k = hair(knot, (), lambda x, y: (x + y) % 4 == 0, 34)
    f.update(k)
    return f


def long(facing):
    """Long and loose: over the shoulders beside the face, down the back."""
    ends = [0, 1, 3, 2, 0, 0, 2, 3, 1, 1]
    if facing == "south":
        rows = [(4, 27)] * 12 + [[(4, 10), (21, 27)]] * 4 + [[(3, 9), (22, 28)]] * 8
        mask = spans(CROWN_S + rows)
        mask |= {(x, 32 + k) for x in list(range(3, 9)) + list(range(23, 29)) for k in range(ends[x % 10])}
        return hair(mask - FACE_S, FACE_S, falling, 36)
    if facing == "north":
        mask = spans(CROWN_S + [(4, 27)] * 14 + [(5, 26)] * 10 + [(6, 25)] * 4)
        mask |= {(x, 36 + k) for x in range(6, 26) for k in range(ends[(x * 3) % 10])}
        return hair(mask, (), falling, 40)
    front = [20, 19, 18, 17, 17, 17, 17, 17, 17, 17, 16, 15]
    mask = spans(CROWN_E + [(4, b) for b in front] + [(4, 14)] * 4 + [(4, 13)] * 8 + [(5, 13)] * 3)
    mask |= {(x, 35 + k) for x in range(5, 13) for k in range(ends[x % 10])}
    return hair(mask, spans([(b + 1, 24) for b in front], 8), falling, 40)


def shorn(facing):
    """Cut close to the scalp: the skull's own shape, a hairline at the brow."""
    if facing == "south":
        rows = [(12, 19), (10, 21), (9, 22), (8, 23), (8, 23), (7, 24), (7, 24), [(7, 11), (20, 24)], [(7, 8), (23, 24)], [(7, 7), (24, 24)]]
    elif facing == "east":
        rows = [(12, 18), (10, 20), (9, 21), (8, 22), (7, 23), (7, 23), (7, 22), (7, 19), (6, 18), (6, 17), (6, 13), (6, 13), (6, 13), (7, 13),
                (7, 12), (7, 12), (8, 11)]
    else:
        rows = [(12, 19), (10, 21), (9, 22), (8, 23), (8, 23), (7, 24), (7, 24), (7, 24), (7, 24), (7, 24), (7, 24), (7, 24), (7, 24), (7, 24),
                (8, 23), (9, 22), (11, 20)]
    m = spans(rows, 1)
    f = {}
    for x, y in m:
        edge = y < 12 and any(q not in m for q in ((x - 1, y), (x + 1, y), (x, y - 1))) and not (facing == "south" and y > 7 and 7 < x < 24)
        f[(x, y)] = "o" if edge else "H" if (x * 7 + y * 13 + x * y) % 9 == 0 else "h"
        if not edge and 2 < y < 6 and abs(x - 12) < 3:
            f[(x, y)] = "H"
    return f


def balding(facing):
    """What is left round the sides and back: a bare crown, hair over the ears
    to the collar."""
    if facing == "south":
        side = [(6, 7), (5, 8), (5, 8), (4, 8), (4, 7), (4, 7), (4, 6), (4, 6), (4, 7), (4, 7), (5, 7), (5, 7), (6, 8)]
        m = {(x, 7 + i) for i, (a, b) in enumerate(side) for x in range(a, b + 1)}
        m |= {(31 - x, y) for x, y in m}
        return hair(m, FACE_S, None, 20)
    if facing == "north":
        rows = [[(7, 8), (23, 24)], [(6, 10), (21, 25)], [(5, 13), (18, 26)]] + [(5, 26)] * 8 + [(5, 26), (6, 25), (7, 24)]
        return hair(uneven(spans(rows, 6), 19), (), falling, 22)
    rows = [(6, 7), (5, 10), (4, 13), (4, 15), (4, 16), (4, 15), (4, 13), (4, 13), (4, 13), (4, 13), (5, 14), (5, 14), (6, 13), (7, 12)]
    return hair(uneven(spans(rows, 6), 19), spans([(b + 1, 24) for _, b in rows], 6), falling, 22)


def beard(facing, end=25):
    """A full beard with its moustache, the mouth showing between; end is how far
    down the chest its point hangs."""
    if facing == "north":
        return {}
    if facing == "south":
        rows = [[(8, 8), (23, 23)], [(8, 9), (22, 23)], [(8, 10), (21, 23)], [(8, 22)], [(8, 13), (18, 23)], (8, 23), (9, 22), (9, 22)]
        rows += [(10 + i, 21 - i) for i in range(end - 20)]
        m = spans(rows, 13)
    else:
        rows = [(15, 16), (15, 17), (15, 18), (15, 24), (15, 22), (15, 24), (15, 24), (16, 24)] + [(17 + i // 2, 24 - i) for i in range(end - 20)]
        m = spans(rows, 13)
    top = spans([(8, 23)] * 5, 12) if facing == "south" else spans([(14, 25)] * 5, 12)
    f = hair(m, top - m, lambda x, y: y > 17 and (x + y // 3) % 3 == 0, 34)
    return f


def beard_short(facing):
    return beard(facing, 21)


# ---- hats ----------------------------------------------------------------------

K.RAMPS.update({"felt": "c8fd", "brown": "5876", "straw": "TgWU", "ribbon": "ADCB", "dark": "cfdd", "cloth": "FJIG", "wool": "XZYV"})


def ellipse(cx, cy, rx, ry):
    return {(x, y) for x in range(math.floor(cx - rx), math.ceil(cx + rx) + 1)
            for y in range(math.floor(cy - ry), math.ceil(cy + ry) + 1)
            if ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 <= 1}


def shade(mask, ramp, lit):
    """lit(x, y) -> 0..1, light to dark."""
    out, light, mid, dark = K.RAMPS[ramp]
    f = {}
    for x, y in mask:
        if K._edge(mask, (x, y)):
            f[(x, y)] = out
        else:
            v = lit(x, y)
            f[(x, y)] = light if v < 0.34 else mid if v < 0.72 else dark
    return f


HATS = {   # brim half width and half depth, its row; crown half width low and high, height, round top
    "felt": ("brown", "dark", 17.5, 4.4, 5.5, 9.5, 7.0, 13, 1.5), "soft": ("brown", "ribbon", 18.5, 5.2, 6.0, 10.5, 9.0, 8, 3.0),
    "low": ("brown", "dark", 14.5, 3.6, 5.0, 10.5, 9.5, 6, 1.5), "straw": ("straw", "ribbon", 18.5, 4.8, 5.5, 10.5, 8.5, 7, 3.0),
}


def hat(kind, facing):
    ramp, band, rx, ry, row, lo, hi, tall, dome = HATS[kind]
    cx = {"south": 15.5, "north": 15.5, "east": 14.0}[facing]
    if facing == "north":
        row += 1.5
    f = shade(ellipse(cx, row, rx, ry), ramp, lambda x, y: 0.5 + (x - cx) / rx * 0.35 + (y - row) / ry * 0.25)
    crown = set()
    top = row - tall
    for y in range(math.floor(top - dome), math.ceil(row + 2) + 1):
        t = min(1.0, max(0.0, (row - y) / tall))
        half = lo + (hi - lo) * t
        if y < top:
            half = hi * math.sqrt(max(0.0, 1 - ((top - y) / (dome + 0.6)) ** 2))
        if y > row - 1:                                      # the crown meets the brim in a curve
            half = lo * math.sqrt(max(0.0, 1 - ((y - row + 1) / 3.4) ** 2))
        crown |= {(x, y) for x in range(math.ceil(cx - half), math.floor(cx + half) + 1)}
    f.update(shade(crown, ramp, lambda x, y: 0.45 + (x - cx) / lo * 0.5 + (0.12 if y > row - 3 else 0)))
    for x, y in crown:                                       # the band, following the same curve
        drop = 2.2 * math.sqrt(max(0.0, 1 - ((x - cx) / lo) ** 2))
        if row - 2.6 + drop - 1 <= y <= row - 0.4 + drop - 1 and (x, y) in crown:
            out, light, mid, dark = K.RAMPS[band]
            f[(x, y)] = light if x < cx - 4 else mid if x < cx + 5 else dark
    if kind == "straw":                                      # the plait
        for (x, y), ch in list(f.items()):
            if ch in "gW" and (x + 2 * y) % 4 == 0:
                f[(x, y)] = "U" if ch == "W" else "W"
    return f


def hat_felt(facing):
    return hat("felt", facing)


def hat_soft(facing):
    return hat("soft", facing)


def hat_low(facing):
    return hat("low", facing)


def hat_straw(facing):
    return hat("straw", facing)


def spectacles(facing):
    """Round iron rims, thin, clear of the eyes."""
    f = {}

    def rim(x0, w):
        for i in range(1, w):
            f[(x0 + i, 10)] = f[(x0 + i, 17)] = "N"
        for i in range(1, 7):
            f[(x0, 10 + i)] = f[(x0 + w, 10 + i)] = "N"
    if facing == "south":
        rim(9, 6)
        rim(16, 6)
    elif facing == "east":
        rim(19, 5)
        f[(18, 12)] = f[(17, 12)] = f[(16, 12)] = "N"
    return f


# ---- shoulders -----------------------------------------------------------------

def _folds(x, y, cx, every=6):
    return (x - round((x - cx) * 0.0)) % every == 0


def neckerchief(facing):
    if facing == "south":
        return shade(spans([(10, 21), (9, 22), (10, 21), (11, 20), (12, 19), (13, 18), (14, 17)], 20), "ribbon",
                     lambda x, y: 0.2 + (x - 9) / 18)
    if facing == "north":
        return shade(spans([(10, 21), (9, 22), (10, 21), (12, 19), (14, 17)], 20), "ribbon", lambda x, y: 0.2 + (x - 9) / 18)
    return shade(spans([(13, 21), (12, 22), (14, 22), (17, 22), (19, 22)], 20), "ribbon", lambda x, y: 0.2 + (x - 9) / 18)


def wool(m, ramp, folds, y0):
    """Heavy cloth: lit on the left, each fold a light line beside a dark one,
    starting below the shoulders."""
    out, light, mid, dark = K.RAMPS[ramp]
    f = {}
    for x, y in m:
        if K._edge(m, (x, y)):
            f[(x, y)] = out
            continue
        ch = mid
        for k, (fx, slope, start) in enumerate(folds):
            at = round(fx + slope * (y - y0))
            if y >= start:
                if x == at:
                    ch = dark
                elif x == at - 1 and k % 2 == 0 and y > start + 3:
                    ch = light
                elif x == at + 1 and y > start + 4:
                    ch = dark
        if (x - 1, y) in m and K._edge(m, (x - 1, y)) and x < 12:
            ch = light
        if x > 26:
            ch = dark
        f[(x, y)] = ch
    return f


CLASP = ((14, 22), (15, 22), (16, 22), (17, 22), (15, 23), (16, 23))


def cape(facing, ramp="wool"):
    """A shoulder cape to the elbows, tied at the neck."""
    if facing == "east":
        m = spans([(10, 20), (8, 21), (7, 22), (7, 22), (7, 22), (6, 22), (6, 22), (6, 22), (6, 21), (6, 21), (6, 21), (7, 20), (9, 17)], 21)
        return wool(m, ramp, [(12, -0.1, 25), (18, 0.1, 25)], 21)
    m = spans([(3, 28), (1, 30), (0, 31), (0, 31), (0, 31), (0, 31), (0, 31), (0, 31), (0, 31), (1, 30), (2, 29), (4, 27), (8, 23), (12, 19)], 21)
    f = wool(m, ramp, [(6, -0.15, 25), (11, -0.08, 26), (21, 0.08, 26), (26, 0.15, 25)], 21)
    if facing == "south":
        for y in range(24, 34):
            f[(15, y)] = K.RAMPS[ramp][0]
            f[(16, y)] = K.RAMPS[ramp][1]
        for q in CLASP:
            f[q] = "g"
    return f


def cloak(facing, ramp="wool", sway=0, kick=(0, 0)):
    """A long cloak over the shoulders and arms, open down the front; its hem
    is curved, sways as the skirt's does, and is kicked up over a lifted leg
    (left, right), in px."""
    y0, y1 = 21, 59
    if facing == "east":
        m = set()
        for y in range(y0, y1 + 1):
            t = (y - y0) / (y1 - y0)
            back = 9 - min(y - y0, 3) - round(5 * t ** 1.4)
            front = min(20, 17 + (y - y0)) - round(1.5 * t)
            for x in range(back, front + 1):
                if y <= y1 - round(((x - 9) / 8) ** 2):
                    m.add((x + (sway if y > 48 else 0), y))
        return wool(m, ramp, [(9, -0.10, 28), (13, -0.04, 26), (17, 0.0, 30)], y0)
    half = [12.5, 14.5, 15.5]
    m = set()
    for y in range(y0, y1 + 1):
        i = y - y0
        h = half[i] if i < 3 else 15.5 - (1 if 8 < i < 16 else 0) + (1 if i > 28 else 0)
        for x in range(math.ceil(15.5 - h), math.floor(15.5 + h) + 1):
            up = max(round(k * max(0, 1 - max(0, abs(x - at) - 3) / 5)) for k, at in zip(kick, (11, 20)))
            if y <= y1 - round(2.6 * (abs(x - 15.5) / 16) ** 3) - (1 if (x // 4) % 2 == 0 else 0) - up:
                by = 0 if y < 44 else sway if abs(sway) < 2 or y > 55 else sway // abs(sway)
                m.add((x + by, y))
    if facing == "south":
        m = {(x, y) for x, y in m if y < 24 or abs(x - 15.5) > 3 + (y - 24) * 0.11}
        f = wool(m, ramp, [(4, -0.03, 28), (9, -0.06, 25), (22, 0.06, 25), (27, 0.03, 28)], y0)
        for q in CLASP:
            f[q] = "g"
        return f
    return wool(m, ramp, [(4, -0.04, 30), (9, -0.05, 26), (15, 0.0, 24), (21, 0.05, 26), (27, 0.04, 30)], y0)


# ---- thrown back ---------------------------------------------------------------
#
# When the arms are busy (work, food, a mug, a seat) the cloak is thrown back
# over the shoulders: cloak_back is drawn under the figure, cloak_yoke over it.
# Standing and walking it hangs closed (cloak, cape).

def _moved(f, dx, dy):
    return {(x + dx, y + dy): ch for (x, y), ch in f.items()}


def cloak_back(facing, ramp="wool", drop=0, lean=0, hem=58, sway=0):
    """The part hanging behind the body; from behind it is the part over it."""
    m = set()
    y0 = 22
    for y in range(y0, hem - drop + 1):
        t = (y - y0) / 36
        if facing == "east":
            a, b = 8 - round(min(3, y - y0) * 0.7 + 4 * t), 14
        elif facing == "south":
            a, b = 5 - round(2 * t), 26 + round(2 * t)
        else:
            a, b = 8 - round(3 * t), 23 + round(3 * t)
        for x in range(a, b + 1):
            if y <= hem - drop - (1 if (x // 4) % 2 else 0):
                m.add((x + (sway if t > 0.7 else 0) + round(lean * max(0, 1 - t * 2)), y))
    folds = {"east": [(5, -0.07, 28), (9, -0.05, 26)], "south": [(6, -0.05, 26), (25, 0.05, 26)],
             "north": [(10, -0.06, 26), (15, 0.0, 24), (20, 0.06, 26)]}[facing]
    return _moved(wool(m, ramp, folds, y0), 0, drop)


def cloak_yoke(facing, ramp="wool", drop=0, lean=0):
    """The part that stays on the shoulders, with its clasp."""
    if facing == "south":
        m = spans([[(5, 12), (19, 26)], [(3, 11), (20, 28)], [(2, 9), (22, 29)], [(2, 7), (24, 29)], [(3, 5), (26, 28)]], 21)
        f = wool(m, ramp, [], 21)
        for x in range(12, 20):
            f[(x, 22)] = "g"
        f[(15, 23)] = f[(16, 23)] = "g"
    elif facing == "east":
        f = wool(spans([(9, 19), (8, 19), (8, 17), (8, 15), (9, 13)], 21), ramp, [], 21)
        f[(19, 22)] = f[(20, 22)] = f[(20, 21)] = "g"
    else:
        f = wool(spans([(4, 27), (3, 28), (3, 28), (5, 26)], 21), ramp, [], 21)
    return _moved(f, lean, drop)


def thrown(figure, facing, ramp="wool", drop=0, lean=0, hem=58):
    """figure wearing the cloak (or, with a short hem, the cape) thrown back."""
    back = cloak_back(facing, ramp, drop, lean, hem)
    yoke = cloak_yoke(facing, ramp, drop, lean)
    if facing == "north":
        out = dict(figure)
        out.update(back)
        for p, ch in figure.items():                         # the arms and the head are nearer
            if p[1] < 21 + drop or not 7 <= p[0] <= 24:
                out[p] = ch
        out.update({p: c for p, c in yoke.items() if p[1] >= 21 + drop})
        return out
    out = dict(back)
    out.update(figure)
    out.update(yoke)
    for p, ch in figure.items():                             # hair and chin stay over the collar
        if ch in "ohHL*" or p[1] < 21 + drop:
            out[p] = ch
    return out


def walking(frames, facing, what, ramp="wool"):
    """frames (walk.py grids) with the cloak or cape hanging closed, its hem
    swaying and riding the walk's bob."""
    import walk as W
    out = []
    for i, g in enumerate(frames):
        f = {(x, y): ch for y, r in enumerate(g) for x, ch in enumerate(r) if ch != "."}
        hair_ = {p: ch for p, ch in f.items() if ch in "ohHL*" or p[1] < 21 - W.BOB[i]}
        sway = W.SWAY[i] if facing != "east" else (0, -1, -1, 0, -1, -1)[i]
        w = what(facing, ramp, sway) if what is cloak else what(facing, ramp)
        f.update(_moved(w, 0, -W.BOB[i]))
        f.update(hair_)
        out.append((f, 135))
    return out
