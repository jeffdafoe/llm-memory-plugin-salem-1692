"""LLM-1622: what stands on the field in the night watch besides the fence and the boy: the
dog's kennel, which was built when he was smaller, the duck's basket and the smoke pot.
Seen from the front, the ground on row 63, the middle on column 20.
"""
import math
import os

from PIL import Image

from corn import cob
from cow import ball, egg, mix
from duck import sits
from field import _fill, _inside, _stroke, dog_south
from work import _edge

MID = 20
CLIENT = os.path.normpath(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..", "client"))
# outline, dark, middle, light, highlight
PLANK = ("2e1c10", "6a4a2c", "86623c", "a27a4c", "bc9462")
SHINGLE = ("26201c", "4e4640", "6a6058", "867a6e", "a09484")
WICKER = ("3a2410", "7a5228", "a0723a", "c29450", "dcb270")
STRAW = ("8a6a20", "c89c38", "e4c05c", "f6de90")
IRON = ("0e0e12", "26272e", "3a3c46", "565a68", "7a8092")
EMBER = ("7a1c10", "d04a18", "f49030", "ffd878")
BONE = ("8a7c66", "e8dfca", "fbf6ea")
SNOW = ("8d9eae", "c9d4de", "e2e9ef", "f8fbfd")


def _rect(x0, y0, x1, y1):
    return {(x, y) for x in range(x0, x1 + 1) for y in range(y0, y1 + 1)}


def _bone(f, x, y):
    m = _rect(x, y, x + 6, y + 1) | egg(x - 1, y - 1, 1.2, 1.2) | egg(x - 1, y + 2, 1.2, 1.2) | egg(x + 7, y - 1, 1.2, 1.2) | egg(x + 7, y + 2, 1.2, 1.2)
    out = {(a + i, b + j) for a, b in m for i, j in ((1, 0), (-1, 0), (0, 1), (0, -1))} - m
    for q in out:
        f[q] = BONE[0]
    for q in m:
        f[q] = BONE[2] if q[1] <= y else BONE[1]


def _tail(f, wag):
    """It has no room inside, so it is out at the back."""
    pts = [(37, 47, 2.6), (43 + abs(wag), 43 - wag, 2.8), (45 + wag, 36 - abs(wag), 2.2), (43 + 3 * wag, 31, 1.2)]
    t = _stroke(pts)
    _fill(f, t, ("2a2622", "3c3630", "534b43", "6e645a"), "14110f")
    for x, y in _inside(t):
        if y < 36:
            f[(x, y)] = "fbf8f1" if x < 45 + wag else "e8e1d4"


def _snowed(f, xs, deep):
    """Snow on whatever is highest in each column."""
    for x in xs:
        ys = [y for a, y in f if a == x]
        if ys:
            y0 = min(ys)
            n = deep + (x * 5 % 7) // 3
            for k in range(-1, n):
                f[(x, y0 + k)] = SNOW[0] if k == -1 else SNOW[1] if k == n - 1 else SNOW[3]


def kennel(home=True, wag=0, shut=False, dip=0, snow=False):
    """home: he is in. wag: -1, 0 or 1. dip: px that his head hangs."""
    f = {}
    if home:
        _tail(f, wag)
    wall = _rect(4, 38, 36, 62) | {(x, y) for y in range(24, 40) for x in range(41) if abs(x - MID) < (y - 22) * 1.02}
    for x, y in wall:                                        # upright planks, no two alike
        n = (x - 4) // 5
        tone = PLANK[2 + (n * 7 % 3 == 0) - (n % 4 == 3)]
        if (x - 4) % 5 == 4:
            tone = PLANK[0] if (y + n) % 9 else PLANK[1]
        elif (x * 5 + y + n * 3) % 17 == 0:
            tone = PLANK[1]
        elif (x - 4) % 5 == 0:
            tone = PLANK[3]
        f[(x, y)] = PLANK[0] if _edge(wall, (x, y)) else tone
    for x in (6, 11, 31, 34):
        f[(x, 60)] = f[(x, 45)] = PLANK[0]                   # nails
    door = egg(MID, 47, 11, 10) | _rect(9, 47, 31, 62)
    for q in door:
        f[q] = "120c08" if not _edge(door, q) else PLANK[0]
    for x in range(10, 31):                                  # straw on the floor
        for y in range(59 + (x * 7 % 3), 63):
            f[(x, y)] = STRAW[1 + (x * 3 + y * 5 + x * y // 7) % 3]
    if home:
        own = {}
        for (x, y), c in dog_south(flap=0, loll=0).items():
            if 16 < y < 38 or (37 < y < 46 and abs(x - 24) < 4):
                own[(x - 24 + MID, y + 20 + dip)] = c
        if shut:                                             # asleep, but not very
            for s in (-1, 1):
                x0 = MID - 8 if s < 0 else MID + 4
                for i in range(5):
                    for j in range(6):
                        own[(x0 + i, 24 + 20 + dip + j)] = "b8743a"
                    own[(x0 + i, 48 + dip + (i in (1, 2, 3)))] = "1e1614"
        for q, c in own.items():
            if q[1] < 64:
                f[q] = c
    # the roof last, for he has knocked it a little askew
    roof = set()
    for y in range(22, 42):
        half = 3 + (y - 22) * 1.02
        for x in range(round(MID - half), round(MID + half) + 1):
            inner = 3 + (y - 30) * 1.02
            if y < 31 or abs(x - MID) > inner:
                roof.add((x, y - (1 if x > MID + 6 else 0)))
    for x, y in roof:
        row = (y + abs(x - MID)) // 4
        c = SHINGLE[3] if x < MID else SHINGLE[2]
        if (y + abs(x - MID)) % 4 == 3:
            c = SHINGLE[1]
        elif (x + row * 3) % 6 == 0:
            c = SHINGLE[1] if x > MID else SHINGLE[2]
        elif (x * 3 + row * 5) % 11 == 0:
            c = "6a7a4a"                                     # moss
        f[(x, y)] = SHINGLE[0] if _edge(roof, (x, y)) else c
    ridge = _rect(MID - 3, 20, MID + 3, 23)
    for q in ridge:
        f[q] = PLANK[0] if _edge(ridge, q) else PLANK[3]
    if snow:                                                 # the roof only, not his tail
        cap = {q: f[q] for q in roof | ridge}
        _snowed(cap, range(-2, 43), 4)
        f.update(cap)
    _bone(f, 1, 60)
    return f


def kennel_home(snow=False):
    """He lies in wait. The tail gives him away."""
    wags = ((0, 90), (1, 110), (0, 90), (-1, 110))
    awake = [(kennel(True, w, snow=snow), ms) for w, ms in wags] * 3
    return awake + [(kennel(True, 0, s, d, snow), ms) for s, d, ms in ((False, 1, 200), (True, 2, 900), (True, 1, 700), (False, 1, 160))]


def kennel_empty(snow=False):
    return [(kennel(False, snow=snow), 1000)]


def _weave(f, m, top):
    for x, y in m:
        if _edge(m, (x, y)):
            f[(x, y)] = WICKER[0]
            continue
        a, b = x // 3, (y - top) // 3
        c = 3 if (a + b) % 2 else 2
        if x % 3 == 2:
            c -= 1
        if (y - top) % 3 == 2:
            c -= 1
        if x > MID + 9:
            c -= 1
        elif x < MID - 6 and c > 1:
            c += (y - top) % 3 == 0
        f[(x, y)] = WICKER[max(1, c)]


def basket(who=None, feather=False):
    """The duck's. who: breath and shut of duck.sits, or None when he is out."""
    f = {}
    back = egg(MID, 50, 15.5, 5)
    for q in back:
        f[q] = WICKER[0] if _edge(back, q) else WICKER[1]
    for q in egg(MID, 51, 13.4, 3.8):                        # straw, more than fits
        f[q] = STRAW[1 + (q[0] * 5 + q[1] * 4 + q[0] * q[1] // 5) % 3]
    for x, dx, n in ((6, -1, 5), (10, -1, 3), (31, 1, 4), (34, 1, 5), (28, 0, 3)):
        for i in range(n):
            f[(x + dx * i // 2, 48 - i)] = STRAW[2 + (i % 2)]
    if who:
        breath, shut = who
        for (x, y), c in sits("mallard", breath, shut, 0).items():
            if y - 7 < 55:
                f[(x + MID - 14, y - 7)] = c
    elif feather:
        for i, (x, y) in enumerate(((17, 49), (18, 48), (19, 47), (20, 46), (21, 45), (22, 45))):
            f[(x, y)] = "7a6858" if i < 2 else "c4b6a0"
            f[(x + 1, y)] = "dcd0bc"
    front = {(x, y) for x, y in egg(MID, 52, 15.5, 11.4) if y >= 52 - round(abs(x - MID) / 15 * -1)}
    front = {(x, y) for x, y in front if y <= 63 and (y >= 54 or abs(x - MID) > 9)}
    _weave(f, front, 52)
    rim = {(x, y) for x, y in egg(MID, 51, 16.6, 5.6) - egg(MID, 49.6, 14.4, 4) if y > 50}
    for x, y in rim:                                         # a plaited rim
        f[(x, y)] = WICKER[0] if _edge(rim, (x, y)) else WICKER[4] if (x + y) % 4 < 2 else WICKER[2]
    return f


def basket_home():
    """He is not asleep. He is thinking of somebody."""
    return [(basket((0, 0)), 1400), (basket((0, 1)), 140), (basket((0, 0)), 900), (basket((1, 2)), 700), (basket((0, 2)), 700), (basket((0, 1)), 600)]


def basket_empty():
    return [(basket(None, True), 1000)]


def pot(beat=0):
    """An iron pot on embers, with damp leaves on top: it makes much more smoke than fire."""
    f = {}
    for x, tip in ((9, 7), (31, 33)):                        # three legs, two to be seen
        _fill(f, _stroke([(x, 56, 1.6), (tip, 62, 1.2)]), IRON[1:4], IRON[0])
    for i, x in enumerate(range(10, 31, 3)):                 # embers under it
        k = (i * 5 + beat * 3) % 4
        for a in range(3):
            f[(x + a, 62)] = EMBER[k]
            f[(x + a, 61)] = EMBER[max(0, k - 1)] if a != 1 else EMBER[min(3, k + 1)]
            f[(x + a, 63)] = EMBER[0]
    for a, b in ((8, 63), (15, 60), (26, 60), (32, 63)):     # and what they were
        for q in _stroke([(a - 2, b, 0.8), (a + 3, b - 1, 0.8)]):
            if q[1] < 64:
                f[q] = PLANK[0] if (q[0] + q[1]) % 3 else PLANK[1]
    belly = egg(MID, 51, 13, 9.4)
    _fill(f, belly, IRON[1:], IRON[0])
    for x, y in _inside(belly):                              # it glows from below
        if y > 57:
            f[(x, y)] = mix(IRON[1], EMBER[1], 0.55 if (x + beat) % 3 else 0.35)
    for s in (-1, 1):                                        # the ears for its handle
        ring = egg(MID + s * 14, 45, 2.4, 2.4) - egg(MID + s * 14, 45, 0.8, 0.8)
        for q in ring:
            f[q] = IRON[0] if _edge(ring, q) and q[1] > 45 else IRON[2]
    lip = egg(MID, 43, 13.6, 3.4)
    _fill(f, lip, IRON[2:], IRON[0])
    for q in egg(MID, 43, 11.4, 2.2):
        f[q] = "1a120e"
    green = (("26361c", "46602e", "5e7e3c", "7c9c50"), ("4a3014", "7a5424", "9c7432", "bc9446"))
    for i, (x, y, r) in enumerate(((11, 42, 3), (28, 42, 3.2), (16, 40, 3.8), (24, 40, 4), (20, 38, 3.8))):
        g = green[i % 2]
        _fill(f, egg(x, y, r, r * 0.8), g[1:], g[0])         # wet leaves
    for i in range(3):                                       # one of them has caught fire, a little
        if (beat + i) % 3:
            f[(15 + 5 * i, 37 + i % 2)] = EMBER[2]
    return f


def pot_smokes():
    return [(pot(b), 180) for b in range(4)]


# ---- the money --------------------------------------------------------------------

NUT = ("3a1e0c", "8e4e1c", "bc7428", "dc9c44", "f6d692")
CAP = ("30261a", "5c4a30", "80694a", "a48c64")


def acorn(turn=0):
    """What an animal drops when it goes home: the money of the game, and no corn, which is what
    the player looks after. turn 0 to 3: it falls, and turns over."""
    a = math.radians(-68) + turn * math.pi / 2
    ux, uy = math.cos(a), -math.sin(a)                       # from the stalk to the point
    vx, vy = -uy, ux                                         # across it, below 0 is in the light
    if vx + vy < 0:
        vx, vy = -vx, -vy
    nut, cap, stalk = {}, {}, {}
    for x in range(-14, 15):
        for y in range(-14, 15):
            u, v = x * ux + y * uy, x * vx + y * vy
            if -1 <= u <= 11 and abs(v) <= (6.4 * math.sqrt(max(0, 1 - (max(0, u - 1) / 9) ** 2.4)) if u < 9.4 else 0.9):
                nut[(x, y)] = v
            if -6.6 <= u <= 0.6 and abs(v) <= 7.9 * math.sqrt(max(0, 1 - (min(0, u + 1) / 6.2) ** 2)):
                cap[(x, y)] = (u, v)
            if -9.6 <= u < -6 and abs(v - 0.12 * (u + 6) ** 2) <= 1.6:
                stalk[(x, y)] = v
    f = {q: CAP[0] if _edge(stalk, q) else CAP[2] for q in stalk}
    for q, v in nut.items():
        f[q] = NUT[0] if _edge(nut, q) else NUT[4] if -4.4 < v < -2.6 and 2 < q[0] * ux + q[1] * uy < 6.5 else NUT[3] if v < -1 else NUT[2] if v < 2.8 else NUT[1]
    for q, (u, v) in cap.items():
        scale = (round(u + v) % 3 == 0) or (round(u - v) % 3 == 0)      # its scales, crossed
        tone = 3 if v < -2 else 2 if v < 3.5 else 1
        f[q] = CAP[0] if _edge(cap, q) else CAP[max(1, tone - 1)] if scale else CAP[tone]
    return {(MID + x, 53 + y): c for (x, y), c in f.items()}


def acorn_falls():
    return [(acorn(i), 90) for i in range(4)]


# ---- from other drawings ---------------------------------------------------------

def _pixels(im, left, top):
    """A picture as the other drawings are given, its corner at left, top."""
    px = im.convert("RGBA").load()
    return {(left + x, top + y): "%02x%02x%02x" % px[x, y][:3] for x in range(im.width) for y in range(im.height) if px[x, y][3] > 200}


def apples():
    """The basket beside the boy: the cider mill's, full."""
    im = Image.open(os.path.join(CLIENT, "assets", "structures", "cider-basket.png")).convert("RGBA").crop((60, 0, 90, 30))
    return _pixels(im, MID - 15, 64 - 24)


def bubble():
    """What they are all thinking of. Its tail points down to the left, to the head at row 63."""
    f = {}
    for x, y, rx, ry in ((MID + 1, 40, 16, 13), (MID - 11, 57, 3.2, 3), (MID - 15, 62, 1.6, 1.6)):
        m = egg(x, y, rx, ry)
        for q in m:
            f[q] = "4a423a" if _edge(m, q) else "fcfaf2"
    for (x, y), c in cob().items():
        f[(x, y - 15)] = c
    return f


STAR = ("....o....",
        "...oho...",
        "ooohgoooo",
        "ohhggggdo",
        ".ohggggo.",
        "..oggdo..",
        ".ohgogdo.",
        ".odo.odo.",
        ".oo...oo.")


def stars(n):
    """The level of a piece, on the ground before it. The first level has none."""
    f, left = {}, MID - 4 * n
    for i in range(n):
        for y, row in enumerate(STAR):
            for x, c in enumerate(row):
                if c != ".":
                    f[(left + 8 * i + x, 55 + y)] = {"o": "4a2c08", "h": "ffeaa0", "g": "f2c03c", "d": "c88a1c"}[c]
    return f


# One eye, wide open and half shut: r the rim, a amber, l its light, p the pupil.
EYE = (
    ("..rrrr..",
     ".raaaar.",
     "raalpaar",
     "raappaar",
     "raappaar",
     ".raaaar.",
     "..rrrr.."),
    ("........",
     "........",
     ".rrrrrr.",
     "raappaar",
     ".raaaar.",
     "..rrrr..",
     "........"),
    ("........",
     "........",
     "........",
     "rr....rr",
     ".rrrrrr.",
     "........",
     "........"))


def _eyes(shut):
    """A pair of eyes in the dark of the woods (LLM-1720), with their shine round them. Only
    the eyes: whoever they belong to is not to be seen yet."""
    f = {}
    for left in (MID - 10, MID + 2):
        for y, row in enumerate(EYE[shut]):
            for x, c in enumerate(row):
                if c != ".":
                    f[(left + x, 50 + y)] = {"r": "8a4a10", "a": "f2b430", "l": "fff2b0", "p": "1a0e06"}[c]
    if shut < 2:
        for left in (MID - 10, MID + 2):
            for r, shine in ((5.2, "50"), (6.6, "2c"), (8.0, "14")):
                for q in egg(left + 3.5, 53, r, r * 0.9):
                    f.setdefault(q, "f0a030" + shine)
    return f


def eyes():
    """They look, blink, look for a shorter while and blink again."""
    wide, half, shut = _eyes(0), _eyes(1), _eyes(2)
    return [(wide, 2300), (half, 60), (shut, 110), (half, 60), (wide, 900), (half, 60), (shut, 110), (half, 60)]
