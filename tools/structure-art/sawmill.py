"""The sawmill (LLM-1528): the mill by the stream, what moves in it, and its yard's
stacks.

    python tools/structure-art/sawmill.py            # writes client/assets/structures/sawmill*.png
    python tools/structure-art/sawmill.py --out DIR
    python tools/structure-art/sawmill.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The mill without its wheel, its saw and its log, the log on its carriage, whole and
sawn, and the stacks were painted large by an image model (paintings/sawmill-*.webp,
prompts in paintings/sawmill.json). This script does the rest: it shrinks them, snaps
them to our colours, gives them their outline and their shadow on the ground, and draws
the water wheel and the saw.

The sheets, all shown at render_scale 1:

  sawmill.png        the mill, empty: day, lit
  sawmill-front.png  what stands before the moving things: the roof, the front posts, the
                     east end, the lining of the channel. The same frame: day, lit
  sawmill-wheel.png  one turn of the wheel from arm to arm in WHEEL_STEPS steps: driven, and
                     below it with the gate shut
  sawmill-log.png    the log on its carriage: whole, and below it sawn in two
  sawmill-sash.png   the saw in its sash
  sawmill-glow.png   the light of its lantern at night (window_light.gd)
  sawmill-logs.png, sawmill-boards.png, sawmill-firewood.png   the yard's stacks: full,
                     nearly sold out, nothing left, half sold (sawmill_half.py)

client/scripts/saw_work.gd puts them together: the log moves along the rails, and past
the blade it is drawn sawn. An art pixel is a world pixel. The view: u runs along the
front from the left corner (0) to the near one (UW), v back along the east end.
"""

import argparse
import json
import math
import os
import random
import sys

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import plants as P      # noqa: E402
import house_kit as I   # noqa: E402
import mill as M        # noqa: E402  (the wheel)
import wood as Wd       # noqa: E402
import workshop as Wk   # noqa: E402
import sawmill_half as Half  # noqa: E402
import cider_mill as C  # noqa: E402  (trimmed, snap, grounded, calm_roof: how a painting becomes a sprite)

CLIENT = os.path.join(HERE, "..", "..", "client")
OUT = os.path.join(CLIENT, "assets", "structures")
TABLE = os.path.join(CLIENT, "scripts", "saw_work.gd")
LIGHTS = os.path.join(CLIENT, "scripts", "window_light.gd")
MIGRATION = os.path.join(HERE, "..", "..", "migrations", "LLM-1528-sawmill_up.sql")

EXTRA = ["8a6636", "b08a4e", "ccaa6a", "e2c88c", "f2e0b0", "f0d9a0", "94703e", "cda66a",      # fresh wood and its dust
         "241a12", "3a2a1c", "524030", "6c5642", "84705a", "9c8a74",                           # bark
         "3a3e42", "6a7076", "9aa2a8", "c8d0d4",                                               # the blade
         "dff0ee", "8fb8bd", "5d8f98", "a9c4c2"]                                               # white water
COLOURS = list(dict.fromkeys(C.COLOURS + [c for c in I.PALETTE + Wk.PLANK + M.WATER + M.SLIME + Wd.SPLIT if isinstance(c, str)] + EXTRA))
PALETTE, LIT = C.ramp(COLOURS), C.ramp(COLOURS + list(C.LAMP))

WIDE = 372                          # the mill, px wide
FRAME = (400, 300)
AT = (6, 4)                         # the art's place on its frame
UW, VD = 100.0, 36.0                # the front and the east end, in units of UNIT px
UNIT = 2.45
NEAR = (260.0, 258.0)               # the near corner on the art, px


def spot(u, v, h=0.0):
    """A point of the mill on its frame, px."""
    return (AT[0] + NEAR[0] + ((u - UW) + 0.6 * v) * UNIT, AT[1] + NEAR[1] + (0.283 * (u - UW) - 0.5 * v - h) * UNIT)


ANCHOR = tuple(round(k) for k in spot(50, 22))      # people before the mill sort before it, and one on its floor too
LANTERN = (214, 128)                # on its hook under the plate, art px
BAY = [(18, 92), (253, 142), (253, 236), (18, 168)]     # the open front, art px


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "sawmill-%s.webp" % name)).convert("RGBA")


# ---------------------------------------------------------------- the mill

def bare():
    """The mill as painted, without the stub of axle the model left too high in the end
    wall: the boards beside it are laid over it."""
    raw = C.trimmed(painting("empty"))
    k = raw.width / WIDE
    box = tuple(round(c * k) for c in (264, 177, 285, 208))
    dx, dy = round(19 * k), round(-16 * k)
    patch = raw.crop(box)
    soft = Image.new("L", patch.size, 0)
    m = round(2 * k)
    ImageDraw.Draw(soft).rectangle((m, m, patch.width - m, patch.height - m), fill=255)
    raw.paste(patch, (box[0] + dx, box[1] + dy), soft.filter(ImageFilter.GaussianBlur(m / 2)))
    return raw


def warmed(raw):
    """The lantern's light on what is inside."""
    k = raw.width / WIDE
    glow = Image.new("L", raw.size, 0)
    ImageDraw.Draw(glow).polygon([(x * k, y * k) for x, y in BAY], fill=255)
    inside = np.array(glow.filter(ImageFilter.GaussianBlur(5))).astype(float) / 255
    yy, xx = np.mgrid[0:raw.height, 0:raw.width]
    near = np.exp(-(((xx - LANTERN[0] * k) / (74 * k)) ** 2 + ((yy - (LANTERN[1] + 30) * k) / (58 * k)) ** 2))
    g = (inside * near)[..., None]
    rgb = np.array(raw.convert("RGB")).astype(float)
    out = Image.fromarray(np.clip(rgb * (1 + 1.5 * g * np.array([1.0, 0.72, 0.36])) + g * np.array([46, 26, 8]), 0, 255).astype("uint8"), "RGB").convert("RGBA")
    out.putalpha(raw.getchannel("A"))
    return out


def lantern(art, lit, at=(0, 0)):
    d, x, y = ImageDraw.Draw(art), LANTERN[0] + at[0], LANTERN[1] + at[1]
    d.line((x, y - 8, x, y - 4), fill=(38, 30, 26, 255))
    d.rectangle((x - 2, y - 3, x + 2, y + 3), fill=(46, 38, 34, 255))
    d.rectangle((x - 1, y - 2, x + 1, y + 2), fill=(255, 217, 138, 255) if lit else (92, 88, 78, 255))


CHANNEL = [(238, 262), (262, 250), (312, 210), (326, 202), (362, 212), (300, 256), (284, 276), (256, 276)]     # its water, art px
RIVER = C.ramp(["2c5e70", "3c7584", "4b8a98", "62a2ac", "35687a"])


def shrunk(lit):
    raw = bare()
    art = C.snap(warmed(raw) if lit else raw, (WIDE, round(raw.height * WIDE / raw.width)), 130, LIT if lit else PALETTE)
    # The water in the channel takes the river's own colours, by its lightness.
    a = np.array(art).astype(float)
    mask = Image.new("L", art.size, 0)
    ImageDraw.Draw(mask).polygon(CHANNEL, fill=255)
    wet = (np.array(mask) > 0) & (a[..., 3] > 0) & (a[..., 2] >= a[..., 0] - 2)
    light = np.clip((a[..., :3].mean(-1) - 60) / 90, 0, 1)
    a[..., :3][wet] = RIVER[[4, 0, 1, 2, 3]][np.round(light * 4).astype(int)][wet]
    return Image.fromarray(a.astype("uint8"), "RGBA")


def mended(art):
    """The model left chinks in the back wall: nothing there, so that the ground behind
    shows through, white on snow. They get the dark of the boards beside them."""
    was = np.array(art)
    a = was.copy()
    bay = Image.new("L", art.size, 0)
    ImageDraw.Draw(bay).polygon(BAY, fill=255)
    for y, x in zip(*np.nonzero((was[..., 3] == 0) & (np.array(bay) > 0))):
        left, right = ([was[y, x + s * d] for d in (1, 2) if was[y, x + s * d, 3]] for s in (-1, 1))
        if left and right:                                                   # a chink, not the edge of an opening
            a[y, x] = min(left + right, key=lambda c: int(c[:3].astype(int).sum()))
    return Image.fromarray(a, "RGBA")


def mill(lit=False):
    h = 281
    return C.grounded(mended(shrunk(lit)), FRAME, AT, [
        [(20 + AT[0], 190), (262 + AT[0], 264), (292 + AT[0], h + 7), (WIDE + 14, 224), (WIDE + 6, 208)],
        # The log on its two skids: a strip along it, a little down and to the right, and the skids' own.
        [(16, 203), (94, 220), (104, 225), (102, 231), (92, 232), (20, 216), (12, 210)],
        [(12, 219), (24, 206), (30, 208), (18, 221)],
        [(56, 233), (68, 219), (76, 221), (62, 235)],
        [(214, 262), (258, 274), (280, 268), (262, 258)],
        [(160, 276), (212, 288), (226, 282), (214, 270)]])


# What stands before the log, the saw and the wheel, art px.
FRONT = [
    [(-4, 74), (18, 78), (60, 84), (84, 92), (120, 100), (160, 112), (196, 122), (230, 129), (253, 138), (253, 300), (290, 300),
     (290, 160), (320, 100), (320, -4), (-4, -4)],                                     # the roof, its eave, and the corner post
    [(9, 70), (19, 74), (30, 78), (19, 92), (19, 168), (9, 170)],                      # the west post and its brace
    [(72, 88), (86, 108), (87, 192), (95, 194), (95, 110), (110, 96), (96, 90)],       # the middle post and its braces
    [(164, 117), (188, 112), (190, 121), (174, 131), (174, 196), (178, 206), (161, 206), (165, 194)],    # the saw's near post and its head beam
    [(238, 126), (253, 132), (253, 152), (249, 150)],                                  # the brace of the corner post
]
LINING = [(279, 264), (300, 250), (322, 232), (345, 214), (358, 204), (372, 196), (373, 218), (300, 279), (279, 281)]


def front(frame):
    """The parts of the mill's own frame that stand before the moving things."""
    mask = Image.new("L", FRAME, 0)
    d = ImageDraw.Draw(mask)
    for shape in FRONT + [LINING]:
        d.polygon([(x + AT[0], y + AT[1]) for x, y in shape], fill=255)
    # Not the wall behind the wheel: there only the roof is in front.
    d.polygon([(x + AT[0], y + AT[1]) for x, y in [(261, 160), (290, 130), (314, 118), (340, 118), (340, 206), (283, 258), (261, 250)]], fill=0)
    art = frame.copy()
    art.putalpha(ImageChops.multiply(mask, frame.getchannel("A").point(lambda v: 255 * (v > 200))))
    return art


# ---------------------------------------------------------------- the wheel

WHEEL_STEPS = 16
WHEEL_AT = (251, 146)               # the cell's corner on the frame
WHEEL_CELL = (104, 134)


def wheel(step, driven=True):
    """mill.py's undershot wheel, hung over this mill's channel. driven: white water at its
    foot; else the gate is shut and it only drips."""
    P.use_frame(FRAME[0] // 2, FRAME[1] // 2, density=2)
    M.gp = lambda u, v, h=0.0: tuple(c / 2 for c in spot(UW - u, v, h))
    M.WIN, M.WOUT, M.WV, M.WH, M.WR = -1.6, -8.8, 15.0, 17.0, 20.0
    lay = Image.new("RGBA", (P.W, P.H), (0, 0, 0, 0))
    turn = -45.0 * step / WHEEL_STEPS
    d = ImageDraw.Draw(lay)
    M.wheel(d, turn, driven, step)
    # Weed on the boards and the rim. What lies in one eighth lies in all, so the turn
    # from arm to arm closes on itself.
    rnd = random.Random(1528)
    for _ in range(11):
        ang, u, rr = rnd.uniform(0, 45), rnd.choice((M.WOUT, M.WOUT, rnd.uniform(M.WOUT, M.WIN))), rnd.uniform(M.WR - 4.6, M.WR - 0.4)
        r, tone = rnd.uniform(0.4, 0.95), rnd.uniform(0.25, 0.9)
        for k in range(8):
            q = np.radians(turn + ang + 45 * k)
            h = M.WH + rr * np.sin(q)
            if h > 0.5:
                x, y = M.gp(u, M.WV + rr * np.cos(q), h)
                d.ellipse(((x - r) * P.S, (y - r * 0.8) * P.S, (x + r) * P.S, (y + r * 0.8) * P.S), fill=B.ramp(M.SLIME + ["53682e"], tone))
    # Wet and dark, darkest where it comes out of the water.
    a = np.array(lay).astype(float)
    y = np.linspace(0, 1, a.shape[0])[:, None, None]
    water = (a[..., 2:3] > a[..., 0:1])
    a[..., :3] *= np.where(water, 1.0, np.clip(1.06 - 0.6 * y, 0.52, 0.86) * np.array([0.9, 0.96, 0.98]))
    art = C.snap(Image.fromarray(a.astype("uint8"), "RGBA"), FRAME, 110, PALETTE)
    return art


# ---------------------------------------------------------------- the log and the saw

LOG = 150                           # the carriage, px long
SLOPE = 0.283
LOG_FRAME = (156, 92)


def logs_on_carriage():
    """The whole log and the sawn one, each on LOG_FRAME, lined up with each other. The
    painting runs a little steeper than the mill's rails: it is sheared to them."""
    whole, cut = painting("log"), painting("log-cut")
    a = np.array(whole.getchannel("A")).astype(int)
    # The carriage is the same in both: slide one over the other until it meets.
    best = None
    for dx in range(-60, 61, 2):
        for dy in range(-20, 121, 2):
            b = np.array(ImageChops.offset(cut.getchannel("A"), dx, -dy))[200:760:8, 100:1060:8].astype(int)
            miss = np.abs(a[200:760:8, 100:1060:8] - b).mean()
            if best is None or miss < best[0]:
                best = (miss, dx, dy)
    cut = ImageChops.offset(cut, best[1], -best[2])
    out = []
    x0, y0, x1, y1 = whole.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox()
    for im in (whole, cut):
        im = im.crop((x0 - 4, 0, x1 + 4, im.height))
        steep = 0.3873 - SLOPE
        im = im.transform((im.width, im.height), Image.AFFINE, (1, 0, 0, steep, 1, 0), Image.BICUBIC)
        k = LOG / im.width
        im = im.resize((LOG, round(im.height * k)), Image.LANCZOS)
        out.append(im)
    top = min(i.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox()[1] for i in out)
    frames = []
    for im in out:
        im = im.crop((0, top, LOG, min(im.height, top + LOG_FRAME[1] - 4)))
        frame = Image.new("RGBA", LOG_FRAME)
        frame.alpha_composite(C.snap(im, im.size, 120, PALETTE), (3, 2))
        frames.append(frame)
    return frames


SASH_FRAME = (30, 92)
SASH_DEPTH = 18                     # how far it reaches back, px across


def sash(near):
    """The saw: a light frame of four pieces with the blade strained upright in it, seen
    from the side, so it leans back with the depth of the mill. Its near stile stands before
    the log and is a picture of its own; the rest is the other."""
    k = 4
    im = Image.new("RGBA", (SASH_FRAME[0] * k, SASH_FRAME[1] * k), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    rnd = random.Random(1528)

    def at(s, h):                   # s: 0 the near stile, 1 the far one; h px up
        return ((5 + SASH_DEPTH * s) * k, (SASH_FRAME[1] - 5 - SASH_DEPTH * 0.8 * s - h) * k)

    def piece(a, b, w, tone):
        for q, t in ((w, tone - 0.3), (w - 1.0, tone), (max(0.6, w - 2.2), tone + 0.14)):
            d.line([a, b], fill=B.ramp(I.WOOD, t), width=round(q * k))
    if near:
        piece(at(0, 0), at(0, 68), 3.6, 0.68)
        return C.snap(im, SASH_FRAME, 120, PALETTE)
    piece(at(1, 0), at(1, 68), 3.4, 0.5)
    piece(at(0, 3), at(1, 3), 4.2, 0.62)
    piece(at(0, 66), at(1, 66), 4.2, 0.66)
    x, _ = at(0.5, 0)
    lo, hi = at(0.5, 5)[1], at(0.5, 64)[1]
    steel = ["3a3e42", "6a7076", "9aa2a8", "c8d0d4"]
    d.rectangle((x - 2.4 * k, hi, x + 2.0 * k, lo), fill=B.ramp(steel, 0.72))
    d.rectangle((x + 1.0 * k, hi, x + 2.0 * k, lo), fill=B.ramp(steel, 0.25))
    y = hi + k
    while y < lo - 3 * k:
        d.polygon([(x - 2.4 * k, y), (x - 4.2 * k, y + 2.6 * k), (x - 2.4 * k, y + 3.4 * k)], fill=B.ramp(steel, 0.95))
        y += 3.6 * k
    for h in (5, 63):
        d.rectangle((x - 3 * k, at(0.5, h)[1] - 2 * k, x + 3 * k, at(0.5, h)[1] + 2 * k), fill=B.ramp(I.IRON, 0.35 + rnd.random() * 0.1))
    return C.snap(im, SASH_FRAME, 120, PALETTE)


# ---------------------------------------------------------------- the light

LEVER_FRAME = (44, 44)
LEVER_AT = (182, 178)               # the cell's corner on the mill's frame
PIVOT = (196, 216)                  # its pin in the floor, on the mill's frame
# Where the sawyer's hands are in the three poses of his pull ("west_pull", client
# SalemRig.POINTS), on the mill's frame: he stands at SAWYER in saw_work.gd.
GRIPS = [(198.5, 199.5), (202.5, 196.5), (209.5, 192.5)]


def lever(step):
    """The lever that throws the saw's gear round and brings the carriage back: an ash
    pole on an iron pin in the floor. step: 0 standing, 1 to 3 through his hands."""
    k = 4
    im = Image.new("RGBA", (LEVER_FRAME[0] * k, LEVER_FRAME[1] * k), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    px, py = PIVOT[0] - LEVER_AT[0], PIVOT[1] - LEVER_AT[1]
    gx, gy = (PIVOT[0] - 3.5, PIVOT[1] - 24.0) if step == 0 else GRIPS[step - 1]
    dx, dy = gx - PIVOT[0], gy - PIVOT[1]
    far = 32.0 / math.hypot(dx, dy)
    tip = (px + dx * far, py + dy * far)
    d.rounded_rectangle(((px - 5) * k, (py - 1.5) * k, (px + 5) * k, (py + 3) * k), 1.2 * k, fill=B.ramp(I.OAK, 0.22))
    d.rounded_rectangle(((px - 4.4) * k, (py - 1.5) * k, (px + 4.2) * k, (py + 1) * k), k, fill=B.ramp(I.OAK, 0.5))
    for q, t in ((3.6, 0.2), (2.6, 0.62), (1.0, 0.86)):
        off = -0.5 if t > 0.8 else 0.0
        d.line(((px + off) * k, py * k, (tip[0] + off) * k, tip[1] * k), fill=B.ramp(I.WOOD, t), width=round(q * k))
    d.ellipse(((tip[0] - 2.1) * k, (tip[1] - 2.1) * k, (tip[0] + 2.1) * k, (tip[1] + 2.1) * k), fill=B.ramp(I.WOOD, 0.3))
    d.ellipse(((tip[0] - 1.6) * k, (tip[1] - 1.7) * k, (tip[0] + 1.3) * k, (tip[1] + 1.2) * k), fill=B.ramp(I.WOOD, 0.78))
    d.ellipse(((px - 1.7) * k, (py - 1.9) * k, (px + 1.7) * k, (py + 1.5) * k), fill=B.ramp(I.IRON, 0.35))
    d.ellipse(((px - 0.9) * k, (py - 1.4) * k, (px + 0.4) * k, (py - 0.1) * k), fill=B.ramp(I.IRON, 0.8))
    return C.snap(im, LEVER_FRAME, 120, PALETTE)


GLOW_PAD = 90
GLOW_AT = (-ANCHOR[0] - GLOW_PAD, -ANCHOR[1] - GLOW_PAD)      # window_light.gd's glow_at


def glow(day, lit):
    """The lantern's light, white with its strength in alpha: the inside of the bay, and a
    soft patch on the ground before it."""
    w, h = FRAME[0] + 2 * GLOW_PAD, FRAME[1] + 2 * GLOW_PAD
    yy, xx = np.mgrid[0:h, 0:w].astype(float)
    xx, yy = xx - GLOW_PAD - AT[0], yy - GLOW_PAD - AT[1]
    a, b = np.array(day).astype(float), np.array(lit).astype(float)
    solid = np.zeros((h, w))
    solid[GLOW_PAD:GLOW_PAD + FRAME[1], GLOW_PAD:GLOW_PAD + FRAME[0]] = a[..., 3] > 200
    line = 258 + SLOPE * (xx - 260)                           # the foot of the front
    ground = 0.5 * np.exp(-(((xx - 168) / 82) ** 2 + (np.maximum(yy - line, 0) / 46) ** 2)) * (yy > line) * (1 - solid)
    changed = np.zeros((h, w))
    changed[GLOW_PAD:GLOW_PAD + FRAME[1], GLOW_PAD:GLOW_PAD + FRAME[0]] = np.clip((b[..., :3].sum(-1) - a[..., :3].sum(-1)) / 90, 0, 1)
    changed = np.array(Image.fromarray((changed * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(1.2))).astype(float) / 255
    sheet = np.full((h, w, 4), 255, "uint8")
    sheet[..., 3] = (np.clip(np.maximum(ground, changed), 0, 1) * 255).round()
    return Image.fromarray(sheet, "RGBA")


# ---------------------------------------------------------------- the yard's stacks

STACKS = {"logs": 160, "boards": 156, "firewood": 150}


# A frame for each: full, nearly sold out, nothing, half. Half came later (LLM-1669) and
# stands last, so that a client and a village of different versions still agree on the rest.
STOCK = ("", "-low", "-empty", "-half")


def stack(name, stock=""):
    full = painting(name)
    art = Half.HALF[name](full, painting(name + "-low")) if stock == "-half" else painting(name + stock)
    return lying(full, art, STACKS[name])


def lying(full, raw, w):
    """A pile on the ground, w px wide, with its shadow (woodpiles.py uses it too)."""
    # They were painted in one place: all are cut to the full one's box.
    box = full.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox()
    raw = raw.crop(box)
    h = round(raw.height * w / raw.width)
    art = C.snap(raw, (w, h), 130, PALETTE)
    frame = Image.new("RGBA", (w + 18, h + 12))
    # It lies low: its own foot, drawn out down and to the right.
    foot = art.getchannel("A").crop((0, h // 2, w, h))
    cast = Image.new("L", frame.size, 0)
    for k in range(11):
        lay = Image.new("L", frame.size, 0)
        lay.paste(foot, (2 + k, 2 + h // 2 + k // 3))
        cast = ImageChops.lighter(cast, lay)
    frame.paste(Image.new("RGBA", frame.size, B.SHADOW), (0, 0), cast)
    frame.alpha_composite(art, (2, 2))
    return frame


def paint():
    day, lit = mill(), mill(True)
    # Only the bay may differ between day and night.
    a, b = np.array(day), np.array(lit)
    mask = Image.new("L", FRAME, 0)
    ImageDraw.Draw(mask).polygon([(x + AT[0], y + AT[1]) for x, y in BAY], fill=255)
    keep = np.array(mask.filter(ImageFilter.MaxFilter(9))) > 0
    b[~keep] = a[~keep]
    lit = Image.fromarray(b, "RGBA")
    fronts = [front(day), front(lit)]
    for art, on in ((day, False), (lit, True), (fronts[0], False), (fronts[1], True)):
        lantern(art, on, AT)
    cell = (WHEEL_AT[0], WHEEL_AT[1], WHEEL_AT[0] + WHEEL_CELL[0], WHEEL_AT[1] + WHEEL_CELL[1])
    sheets = {
        "sawmill.png": C.grid([day, lit], 2),
        "sawmill-front.png": C.grid(fronts, 2),
        "sawmill-wheel.png": C.grid([wheel(s, driven).crop(cell) for driven in (True, False) for s in range(WHEEL_STEPS)], WHEEL_STEPS),
        "sawmill-log.png": C.grid(logs_on_carriage(), 1),
        "sawmill-sash.png": C.grid([sash(False), sash(True)], 2),
        "sawmill-lever.png": C.grid([lever(s) for s in range(4)], 4),
        "sawmill-glow.png": glow(day, lit),
    }
    sheets.update({"sawmill-%s.png" % n: C.grid([stack(n, k) for k in STOCK], len(STOCK)) for n in STACKS})
    return sheets


ANCHORS = {"logs": (82, 98), "boards": (80, 100), "firewood": (77, 84)}      # the middle of its tile
NAMES = {"logs": "Log Stack", "boards": "Board Stack", "firewood": "Firewood Rick"}


def problems(sheets, out):
    bad = []
    for name, sheet in sheets.items():
        path = os.path.join(out, name)
        if not os.path.exists(path) or Image.open(path).convert("RGBA").tobytes() != sheet.tobytes():
            bad.append("%s is not what the script paints" % name)
    for name in ["sawmill.png"] + ["sawmill-%s.png" % n for n in STACKS]:
        w = FRAME[0] if name == "sawmill.png" else sheets[name].width // len(STOCK)
        for x in range(0, sheets[name].width, w):
            f = np.array(sheets[name])[:, x:x + w, 3]
            if f[0].any() or f[-1].any() or f[:, 0].any() or f[:, -1].any():
                bad.append("%s: the frame at %d is cut off at its edge" % (name, x))
    with open(MIGRATION, encoding="utf-8") as f:
        sql = f.read()
    rows = ["'Sawmill', 'structure', 'sawmill', %d, %d, %d, %d," % (*ANCHOR, *FRAME)]
    rows += ["'%s', 'sawmill', 'sawmill-%s', %d, %d, %d, %d," % (NAMES[n], n, *ANCHORS[n], sheets["sawmill-%s.png" % n].width // len(STOCK), sheets["sawmill-%s.png" % n].height) for n in STACKS]
    bad += ["the migration has no row %s" % r for r in rows if r not in sql]
    with open(LIGHTS, encoding="utf-8") as f:
        if 'sawmill-glow.png"), "glow_at": Vector2(%d, %d)' % GLOW_AT not in f.read():
            bad.append("window_light.gd's glow_at of the sawmill is not Vector2(%d, %d)" % GLOW_AT)
    with open(TABLE, encoding="utf-8") as f:
        table = f.read()
    for name, pair in (("FRAME", FRAME), ("ANCHOR", ANCHOR), ("WHEEL_AT", WHEEL_AT), ("WHEEL_CELL", WHEEL_CELL), ("LOG_FRAME", LOG_FRAME), ("SASH_FRAME", SASH_FRAME), ("LEVER_AT", LEVER_AT), ("LEVER_FRAME", LEVER_FRAME)):
        if "const %s := Vector2(%d, %d)\n" % (name, *pair) not in table:
            bad.append("saw_work.gd's %s is not Vector2(%d, %d)" % (name, *pair))
    for name, number in (("WHEEL_STEPS", "%d" % WHEEL_STEPS), ("SLOPE", "%.3f" % SLOPE)):
        if "const %s := %s\n" % (name, number) not in table:
            bad.append("saw_work.gd's %s is not %s" % (name, number))
    return bad


def main():
    ap = argparse.ArgumentParser(description="Paint the sawmill.")
    ap.add_argument("--out", default=OUT)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    sheets = paint()
    if args.check:
        bad = problems(sheets, args.out)
        print("\n".join(bad) or "ok: %d sheets" % len(sheets))
        sys.exit(1 if bad else 0)
    os.makedirs(args.out, exist_ok=True)
    for name, sheet in sheets.items():
        sheet.save(os.path.join(args.out, name), optimize=True)
    print(json.dumps({"anchor": ANCHOR, "glow_at": GLOW_AT, "sizes": {k: v.size for k, v in sheets.items()}}))


if __name__ == "__main__":
    main()
