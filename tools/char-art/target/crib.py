"""LLM-1622: Moses's corn crib, from two paintings by the image model, one full and one empty
(paintings/corn-crib*.png, their prompts beside them). They lie exactly on each other, so the
fillings between are made here: the heap sinks behind the front boards, and the braids under
the eaves go one by one. Shrunk to the size of the game, with a dark line round it like
our own drawings, and our snow. The night watch has it in bright new wood, which suits the
game; the village has it weathered, like its other buildings (LLM-1714).

Given as the other drawings are: {(x, y): colour}, the ground on row 63, the middle on
column 20.
"""
import functools
import math
import os

from PIL import Image

HERE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "paintings")
MID = 20
WIDE = 106                     # px in the game
SNOW = ("8d9eae", "c9d4de", "e2e9ef", "f8fbfd")

# In the paintings, which are 492 px wide.
FRONT = 292                    # the upper edge of the front boards
GAP = (311, 322)               # one sees between them
INSIDE = (54, 445)
BRAIDS = (89, 157, 345, 412)   # their middles
BRAID_END = 226
GOES = (3, 0, 2, 1)            # which braid goes first, second ...: the last is the one that stays
SINKS = (None, 78, 52, 26, 0)  # how far the heap has gone down, from empty to full
BOARD = (182, 72, 306, 157)    # the sign hangs in here, a little crooked
COB = (191, 83, 299, 149)      # and this much of it is board and cob only, no roof

# Weathered: how much of its colour and of its light each part keeps.
WOOD, SIGN, CORN = (0.52, 0.84), (0.72, 0.78), (0.86, 0.90)


def _load(name):
    return Image.open(os.path.join(HERE, name + ".png")).convert("RGBA")


def _braid_at(x, y):
    """The braid that a place belongs to, or None. They taper, and the heap is behind them."""
    if y >= BRAID_END:
        return None
    for i, mid in enumerate(BRAIDS):
        if abs(x - mid) <= (26 if y < 206 else 13):
            return i
    return None


def _filled(full):
    """The painting with so much corn in it."""
    corn, out = _load("corn-crib"), _load("corn-crib-empty")
    if full == 4:
        return corn
    if full == 0:
        return out
    a, b, o = corn.load(), _load("corn-crib-empty").load(), out.load()

    def corn_at(x, y):                                       # where the two paintings differ
        return sum(abs(p - q) for p, q in zip(a[x, y][:3], b[x, y][:3])) > 48
    down = SINKS[full]
    for x in range(*INSIDE):
        # Between and beside the braids only slivers of the heap are to be seen: it begins under them.
        top = 180 if 184 < x < 318 else BRAID_END + round(4 * math.sin(x / 8) + 3 * math.sin(x / 3.1))
        for y in range(top, FRONT - down):
            if _braid_at(x, y) is None and corn_at(x, y):
                o[x, y + down] = a[x, y]
        for y in range(*GAP):
            o[x, y] = a[x, y]
        for y in range(134, BRAID_END):
            i = _braid_at(x, y)
            if i is not None and i not in GOES[:4 - full] and corn_at(x, y):
                o[x, y] = a[x, y]
    return out


def _within(box, x, y):
    return box[0] <= x <= box[2] and box[1] <= y <= box[3]


def _weathered(im):
    """The painting in grey old wood. Corn is what the empty painting does not have there. The
    shrink gives colour and contrast back afterwards, so this goes further than what one sees."""
    im, bare = im.copy(), _load("corn-crib-empty").load()
    p = im.load()
    for x in range(im.width):
        for y in range(im.height):
            *c, alpha = p[x, y]
            if sum(abs(v - b) for v, b in zip(c, bare[x, y][:3])) > 48:
                colour, light = CORN
            elif _within(COB, x, y) or (_within(BOARD, x, y) and min(c) > 150):
                colour, light = SIGN
            else:
                colour, light = WOOD
            grey = 0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2]
            p[x, y] = tuple(max(0, min(255, round((grey + (v - grey) * colour) * light))) for v in c) + (alpha,)
    return im


@functools.lru_cache(None)
def _small(full, snow, wide=WIDE, weathered=False):
    im = _weathered(_filled(full)) if weathered else _filled(full)
    high = round(im.height * wide / im.width)
    p = im.convert("RGBa").resize((wide, high), Image.BOX).convert("RGBA").load()
    f = {}
    for x in range(wide):
        for y in range(high):
            r, g, b, alpha = p[x, y]
            if alpha > 120:                                  # the shrink greys it a little: colour and contrast back
                m = (r + g + b) / 3
                f[(x, y)] = tuple(max(0, min(255, round((m + (v - m) * 1.2 - 110) * 1.12 + 112))) for v in (r, g, b))
    rim = [(x, y) for x, y in f if any(q not in f for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))]
    for q in rim:
        f[q] = tuple(v // 3 for v in f[q])
    f = {q: "%02x%02x%02x" % c for q, c in f.items()}
    if snow:
        for x in range(wide):
            top = min((y for a, y in f if a == x), default=99)
            if top > 32:
                continue
            deep = 9 + round(2.5 * math.sin(x * 0.31) + 2 * math.sin(x * 0.83 + 1)) if top < 6 else 4 + x % 3
            for y in range(top, top + deep):
                f[(x, y)] = SNOW[0] if y == top else SNOW[1] if y >= top + deep - 2 else SNOW[3] if y < top + 5 else SNOW[2]
    return {(x - wide // 2 + MID, y - high + 64): c for (x, y), c in f.items()}


def crib(full=4, snow=True, jolt=0, wide=WIDE, weathered=False):
    """full: 0 empty to 4. jolt: px that it shakes, because somebody is at it. wide: the
    village has it larger than the game. weathered: in old grey wood, for the village."""
    return {(x + jolt, y): c for (x, y), c in _small(full, snow, wide, weathered).items()}


def crib_shakes(full=4, snow=True):
    return [(crib(full, snow, j), 70) for j in (0, 1, 0, -1)]
