"""The cider mill (LLM-1561): the barn, and in its yard the press, the grinder, the
apple heap and the basket.

    python tools/structure-art/cider_mill.py            # writes client/assets/structures/cider-*.png
    python tools/structure-art/cider_mill.py --out DIR
    python tools/structure-art/cider_mill.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The barn, the empty stone trough, the press without its bar and the yard's things
were painted large by an image model (paintings/cider-*.webp, prompts in
paintings/cider.json). This script does the rest: it shrinks them, snaps them to
our colours, gives them their outline and their shadow on the ground, and draws
what moves: the stone wheel on its pole, the bar, the screw and the stack.

The sheets, all shown at render_scale 1:

  cider-mill.png     the barn: day, lit
  cider-mill-glow.png  the light out of its open bay at night (window_light.gd)
  cider-grinder.png  the wheel's round in GRINDER_FRAMES frames, GRINDER_ROW a row
  cider-press.png    one pressing in PRESS_FRAMES frames, PRESS_ROW a row: PRESS_PULLS
                     pulls on the bar, the screw down, the stack flatter
  cider-heap.png     the apple heap: full, half, low, and the bare straw
  cider-basket.png   the basket: empty, half, full

client/scripts/cider_work.gd plays the grinder and the press and stands the people
at them. It reads BAR, which --write-table puts there.
"""

import argparse
import json
import math
import os
import re
import sys
from concurrent.futures import ThreadPoolExecutor

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
import build as B  # noqa: E402
import workshop as W  # noqa: E402

CLIENT = os.path.join(HERE, "..", "..", "client")
OUT = os.path.join(CLIENT, "assets", "structures")
TABLE = os.path.join(CLIENT, "scripts", "cider_work.gd")
LIGHTS = os.path.join(CLIENT, "scripts", "window_light.gd")
MIGRATION = os.path.join(HERE, "..", "..", "migrations", "LLM-1561-cider-mill_up.sql")

# The Workshop's wood, shingle and stone, and what a cider yard adds: apples, straw,
# fresh oak, wet stone, iron.
EXTRA = ("9b2f22", "b8402c", "d05a3a", "6e2119", "c98d2f", "8f9a3f", "a7ad55", "d8b45f", "b99243", "8d6a2e", "e6cf86",
         "6b4a2a", "8a5f36", "a87847", "4a3220", "c39560", "7d7f7c", "95978f", "aeb0a6", "5f625f", "474a49", "6b6257",
         "3a3f42", "7e6b52")
LAMP = ("ffd98a", "f0b45a", "c98a3e", "9a6a34")
COLOURS = list(dict.fromkeys([c for c in W.PALETTE if isinstance(c, str)] + list(EXTRA)))


def ramp(colours):
    return np.array([B.rgb(c)[:3] for c in colours], float)


PALETTE, LIT = ramp(COLOURS), ramp(COLOURS + list(LAMP))
OUTLINE = np.array(B.OUTLINE[:3], float)


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "cider-%s.webp" % name)).convert("RGBA")


def amber(im):
    """The model paints apple juice and pulp the red of wine, or of worse: pressed
    apple is brown."""
    a = np.array(im.convert("RGBA")).astype(float)
    r, g, b = a[..., 0], a[..., 1], a[..., 2]
    red = (r - np.maximum(g, b) * 1.32 > 6) & (g < r * 0.64)
    k = np.array(Image.fromarray((red * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(3)))[..., None] / 255
    light = (a[..., :3] * [0.3, 0.59, 0.11]).sum(-1, keepdims=True)
    a[..., :3] = np.clip(a[..., :3] * (1 - k) + (light * [1.4, 0.95, 0.45] + [8, 4, 0]) * k, 0, 255)
    return Image.fromarray(a.astype("uint8"), "RGBA")


def trimmed(im):
    return im.crop(im.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox())


def snap(im, size, cut=120, palette=None):
    """Area average to size, each pixel to our nearest colour, a faint outline that is
    heavier along the foot."""
    small = np.array(im.resize(size, Image.BOX)).astype(float)
    palette = PALETTE if palette is None else palette
    solid = small[..., 3] >= cut
    colour = palette[((small[..., None, :3] - palette) ** 2).sum(-1).argmin(-1)]
    pad = np.pad(solid, 1)
    below = pad[2:, 1:-1]
    beside = pad[:-2, 1:-1] & pad[1:-1, 2:] & pad[1:-1, :-2]
    foot, edge = solid & ~below, solid & below & ~beside
    colour[foot] = colour[foot] * 0.5 + OUTLINE * 0.5
    colour[edge] = colour[edge] * 0.7 + OUTLINE * 0.3
    return Image.fromarray(np.dstack([colour * solid[..., None], solid * 255]).round().astype("uint8"), "RGBA").copy()


def grounded(art, size, at, shapes):
    """The art on a frame of its own with its shadow under it. shapes: polygons, or
    ("oval", box)."""
    frame = Image.new("RGBA", size)
    d = ImageDraw.Draw(frame)
    for s in shapes:
        if s[0] == "oval":
            d.ellipse(s[1], fill=B.SHADOW)
        else:
            d.polygon(s, fill=B.SHADOW)
    frame.alpha_composite(art, at)
    return frame


# ---------------------------------------------------------------- the barn

BARN = 285                         # px wide
BARN_FRAME = (332, 244)
BARN_ANCHOR = (149, 228)           # the middle of its tile (door_offset counts from there)
BAY = [(100, 146), (175, 125), (187, 128), (187, 194), (104, 222)]   # the open bay, frame px
LANTERN = (150, 142)


def calm_roof(im):
    """The painted shingles are louder than our other roofs: their contrast is drawn
    toward the roof round them, most in the regular dark joints (designer, LLM-1561)."""
    w, h = im.size
    roof = Image.new("L", im.size, 0)
    ImageDraw.Draw(roof).polygon([(int(x * w), int(y * h)) for x, y in ((0.17, 0.19), (0.84, 0.0), (1.0, 0.43), (0.34, 0.645))], fill=255)
    m = np.array(roof.filter(ImageFilter.GaussianBlur(4))).astype(float)[..., None] / 255
    rgb = np.array(im.convert("RGB")).astype(float)
    flat = Image.new("RGB", im.size, (92, 78, 66))
    flat.paste(im, (0, 0), im)
    soft = np.array(flat.filter(ImageFilter.GaussianBlur(22))).astype(float)
    off = rgb - soft
    dark = off.sum(-1, keepdims=True) < 0
    calm = soft + off * np.where(dark, 0.5, 0.75)
    out = Image.fromarray(np.clip(rgb * (1 - m) + calm * m, 0, 255).astype("uint8"), "RGB").convert("RGBA")
    out.putalpha(im.getchannel("A"))
    return out


def barn(lit=False):
    raw = calm_roof(trimmed(painting("barn")))
    size = (BARN, round(raw.height * BARN / raw.width))
    if lit:
        k = raw.width / BARN
        glow = Image.new("L", raw.size, 0)
        ImageDraw.Draw(glow).polygon([(x * k, y * k) for x, y in BAY], fill=255)
        inside = np.array(glow.filter(ImageFilter.GaussianBlur(5))).astype(float) / 255
        yy, xx = np.mgrid[0:raw.height, 0:raw.width]
        near = np.exp(-(((xx - LANTERN[0] * k) / (52 * k)) ** 2 + ((yy - (LANTERN[1] + 14) * k) / (46 * k)) ** 2))
        g = (inside * near)[..., None]
        rgb = np.array(raw.convert("RGB")).astype(float)
        warm = Image.fromarray(np.clip(rgb * (1 + 1.5 * g * np.array([1.0, 0.72, 0.36])) + g * np.array([46, 26, 8]), 0, 255).astype("uint8"), "RGB").convert("RGBA")
        warm.putalpha(raw.getchannel("A"))
        raw = warm
    art = snap(raw, size, palette=LIT if lit else None)
    # A lantern hangs in the bay by day too, dark; placed by hand after the shrink.
    d, (x, y) = ImageDraw.Draw(art), LANTERN
    d.line((x, y - 7, x, y - 4), fill=(38, 30, 26, 255))
    d.rectangle((x - 2, y - 3, x + 2, y + 3), fill=(46, 38, 34, 255))
    d.rectangle((x - 1, y - 2, x + 1, y + 2), fill=(255, 217, 138, 255) if lit else (92, 88, 78, 255))
    h = size[1]
    corner = round(BARN * 0.335)
    return grounded(art, BARN_FRAME, (4, 2), [
        [(corner, h - 5), (BARN - 8, h - 42), (BARN + 28, h - 32), (BARN + 24, h - 21), (corner + 40, h + 12)],
        ("oval", (2, h - 34, corner - 14, h + 7)), ("oval", (16, h - 22, corner - 6, h + 9))])


GLOW_PAD = 90                      # the light reaches past the frame, px each side
GLOW_AT = (-BARN_ANCHOR[0] - GLOW_PAD, -BARN_ANCHOR[1] - GLOW_PAD)      # window_light.gd's glow_at


def glow(day, lit):
    """The light out of the open bay at night, white with its strength in alpha: the bay
    itself, and a patch on the ground before it that widens and dies away. The roof, the
    boards and the far side stay dark (window_glow.py does the same for our houses)."""
    w, h = BARN_FRAME[0] + 2 * GLOW_PAD, BARN_FRAME[1] + 2 * GLOW_PAD
    yy, xx = np.mgrid[0:h, 0:w].astype(float)
    xx, yy = xx - GLOW_PAD, yy - GLOW_PAD
    # The sill, west post to east post, and the way out of the bay (down and to the right).
    (x0, y0), (x1, y1) = (BAY[4][0] + 4, BAY[4][1] + 2), (BAY[3][0] + 4, BAY[3][1] + 2)
    out = (0.55, 0.83)
    det = (x1 - x0) * out[1] - (y1 - y0) * out[0]
    along = ((xx - x0) * out[1] - (yy - y0) * out[0]) / det
    away = ((x1 - x0) * (yy - y0) - (y1 - y0) * (xx - x0)) / det          # px from the sill
    spread = 0.5 + np.maximum(away, 0) / 170
    side = np.clip((spread - np.abs(along - 0.5)) / (0.10 + np.maximum(away, 0) / 210), 0, 1)
    ground = 0.62 * np.exp(-(np.maximum(away, 0) / 52) ** 1.5) * side * side * (3 - 2 * side) * (away > -8)
    # Nothing of the barn takes the light but the bay: its front boards face the same way.
    solid = np.zeros((h, w))
    solid[GLOW_PAD:GLOW_PAD + BARN_FRAME[1], GLOW_PAD:GLOW_PAD + BARN_FRAME[0]] = np.array(day)[..., 3] > 200
    sill = (away < 7) & (along > 0.02) & (along < 0.98)
    light = ground * np.where(sill, 1, 1 - solid)
    edge = np.minimum.reduce([xx + GLOW_PAD, yy + GLOW_PAD, w - 1 - xx - GLOW_PAD, h - 1 - yy - GLOW_PAD])
    light = light * np.clip(edge / 24, 0, 1)
    bay = Image.new("L", (w, h), 0)
    ImageDraw.Draw(bay).polygon([(x + 4 + GLOW_PAD, y + 2 + GLOW_PAD) for x, y in BAY], fill=255)
    a, b = np.array(day).astype(float)[..., :3].sum(-1), np.array(lit).astype(float)[..., :3].sum(-1)
    changed = np.zeros((h, w))
    changed[GLOW_PAD:GLOW_PAD + BARN_FRAME[1], GLOW_PAD:GLOW_PAD + BARN_FRAME[0]] = np.clip((b - a) / 90, 0, 1)
    changed = np.array(Image.fromarray((changed * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(1.2))).astype(float) / 255
    light = np.maximum(light, changed * (np.array(bay.filter(ImageFilter.MaxFilter(5))) > 0))
    sheet = np.full((h, w, 4), 255, "uint8")
    sheet[..., 3] = (np.clip(light, 0, 1) * 255).round()
    return Image.fromarray(sheet, "RGBA")


# ---------------------------------------------------------------- the grinder

GRINDER_FRAMES, GRINDER_ROW = 96, 12
TROUGH = 92                        # px across
_MARGIN = (420, 420)
_FLAT = 0.42                       # how much a circle on the ground is squashed
_RIM, _WHEEL, _AT, _POLE = 482, 172, 345, 745     # the trough, the wheel, its place on the pole, the pole's end: painting px from the middle


class Grinder:
    def __init__(self):
        raw = painting("trough")
        self.size = (raw.width + 2 * _MARGIN[0], raw.height + _MARGIN[1] + 240)
        self.k = TROUGH / 965
        self.frame = tuple(round(v * self.k) for v in self.size)
        self.cx, self.cy = _MARGIN[0] + 576, _MARGIN[1] + 418
        self.trough = Image.new("RGBA", self.size)
        self.trough.paste(raw, _MARGIN)
        mouth, low = Image.new("L", self.size, 0), Image.new("L", self.size, 0)
        mx, my = _MARGIN[0] + 572, _MARGIN[1] + 374
        ImageDraw.Draw(mouth).ellipse((mx - 421, my - 159, mx + 421, my + 159), fill=255)
        ImageDraw.Draw(low).rectangle((0, my, *self.size), fill=255)
        self.front = self.trough.copy()      # the near wall, which hides the wheel's foot
        self.front.putalpha(ImageChops.multiply(ImageChops.multiply(self.trough.getchannel("A"), low), ImageChops.invert(mouth)))
        rng = np.random.default_rng(1561)    # the stone's mottling, so the wheel is as painted as the trough
        self.mottle = Image.fromarray(rng.integers(0, 256, (90, 120), "uint8")).resize(self.size, Image.BICUBIC).filter(ImageFilter.GaussianBlur(3))
        self.anchor = (round(self.cx * self.k), round((self.cy + 60) * self.k))

    def at(self, x, y, z):
        return self.cx + x, self.cy + y * _FLAT - z * 0.92

    def draw(self, i):
        turn = 2 * math.pi * i / GRINDER_FRAMES
        c, s, roll = math.cos(turn), math.sin(turn), 2 * turn       # the wheel rolls twice in a round
        im = self.trough.copy()
        d = ImageDraw.Draw(im)

        def disc(r, rw=_WHEEL):
            return [self.at(r * c - rw * math.cos(p) * s, r * s + rw * math.cos(p) * c, _WHEEL + rw * math.sin(p))
                    for p in np.linspace(0, 2 * math.pi, 40, endpoint=False)]

        def wheel():
            nonlocal d
            shade = Image.new("RGBA", self.size)
            x, y = self.cx + _AT * c, self.cy + _AT * s * _FLAT
            ImageDraw.Draw(shade).ellipse((x - 175, y - 62, x + 175, y + 62), fill=(34, 20, 14, 165))
            shade.putalpha(ImageChops.multiply(shade.getchannel("A"), self.trough.getchannel("A").point(lambda v: 255 * (v > 200))))
            im.alpha_composite(shade)
            layer = Image.new("RGBA", self.size)
            d = ImageDraw.Draw(layer)
            inner, outer = disc(_AT - 52), disc(_AT + 52)
            near, far = (outer, inner) if s > 0 else (inner, outer)
            for t in np.linspace(0, 1, 8):
                between = [(a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t) for a, b in zip(far, near)]
                d.polygon(hull(between + near), fill=mix((88, 90, 88), (134, 135, 129), t))
            if abs(s) < 0.3:                 # edge on: the worn rim, its chips rolling by
                for j in range(9):
                    p = (roll + j * 2 * math.pi / 9) % (2 * math.pi)
                    if math.cos(p) * (1 if c > 0 else -1) < 0:
                        x, y = self.at(_AT * c, _AT * s, _WHEEL + _WHEEL * math.sin(p))
                        d.line([(x - 46, y), (x + 46, y)], fill=(76, 77, 75), width=10)
            light = 0.5 - 0.5 * (c if s > 0 else -c)          # a face turned to the left is lit
            face = mix((110, 112, 109), (160, 161, 153), light)
            d.polygon(near, fill=face)
            d.line(near + [near[0]], fill=mix(face, (196, 197, 188), 0.4), width=11)
            r = _AT + 52 if s > 0 else _AT - 52
            for j in range(7):                               # the mason's dressing, by which one sees it roll
                p = roll + j * 2 * math.pi / 7
                ends = [self.at(r * c - q * math.cos(a) * s, r * s + q * math.cos(a) * c, _WHEEL + q * math.sin(a))
                        for q, a in ((_WHEEL * 0.44, p), (_WHEEL * 0.84, p + 0.1))]
                d.line(ends, fill=mix(face, (60, 62, 61), 0.45), width=15)
            d.polygon(disc(r, _WHEEL * 0.26), fill=(74, 50, 31))     # the hub the pole goes through
            d.polygon(disc(r, _WHEEL * 0.15), fill=(118, 84, 52))
            # Painted stone: mottled, darker and juice-stained toward its foot.
            a = np.array(layer).astype(float)
            m = np.array(self.mottle).astype(float)[..., None] / 255 - 0.5
            yy = np.mgrid[0:self.size[1], 0:self.size[0]][0][..., None]
            foot = np.clip((yy - (self.cy + _AT * s * _FLAT - 0.75 * _WHEEL)) / (0.8 * _WHEEL), 0, 1)
            a[..., :3] = np.clip(a[..., :3] * (1 + 0.34 * m) * (1 - 0.26 * foot) + foot * np.array([15, 3, -7]), 0, 255)
            im.alpha_composite(Image.fromarray(a.astype("uint8"), "RGBA"))
            d = ImageDraw.Draw(im)

        def post():
            x, y = self.at(0, 0, 0)
            d.polygon([(x - 46, y - 60), (x + 46, y - 60), (x + 40, y - 330), (x - 40, y - 336)], fill=(118, 84, 52))
            d.polygon([(x + 8, y - 60), (x + 46, y - 60), (x + 40, y - 330), (x + 10, y - 332)], fill=(86, 58, 36))
            d.polygon([(x - 40, y - 336), (x + 40, y - 330), (x + 34, y - 352), (x - 32, y - 356)], fill=(164, 122, 76))

        def pole(r0, r1):
            p, q = (self.at(r * c, r * s, _WHEEL + r * 0.12) for r in (r0, r1))
            d.line([p, q], fill=(82, 54, 32), width=46)
            d.line([(p[0], p[1] - 9), (q[0], q[1] - 9)], fill=(160, 116, 70), width=24)

        if s <= 0:
            pole(_AT, _POLE)
            wheel()
            pole(40, _AT - 30)
            post()
        else:
            post()
            pole(40, _AT - 30)
            wheel()
        im.alpha_composite(self.front)
        d = ImageDraw.Draw(im)
        if s > 0:
            pole(_AT + 22, _POLE)
        art = snap(im, self.frame)
        x, y = self.anchor
        return grounded(art, self.frame, (0, 0), [("oval", (x - 47, y - 2, x + 56, y + 25))])


def hull(points):
    points = sorted(points)
    out = []
    for run in (points, points[::-1]):
        half = []
        for p in run:
            while len(half) > 1 and (half[-1][0] - half[-2][0]) * (p[1] - half[-2][1]) - (half[-1][1] - half[-2][1]) * (p[0] - half[-2][0]) <= 0:
                half.pop()
            half.append(p)
        out += half[:-1]
    return out


def mix(a, b, t):
    return tuple(int(p + (q - p) * t) for p, q in zip(a, b))


# ---------------------------------------------------------------- the press

PRESS_FRAMES, PRESS_ROW, PRESS_PULLS = 96, 12, 5
PRESS = 96                         # px tall
_Q = 1.92                          # the outlines below were read off a view this much smaller
_PRESS_MARGIN = (560, 60)


class Press:
    """tall: px of the frame. The mill's room (tools/interior-art/cider_mill.py) shows the
    same press larger, on its own shadow."""

    def __init__(self, tall=PRESS):
        raw = self.raw = amber(painting("press"))
        self.size = (raw.width + 2 * _PRESS_MARGIN[0], raw.height + _PRESS_MARGIN[1] + 40)
        self.k = tall / 1065
        self.frame = tuple(round(v * self.k) for v in self.size)
        self.stack = self.cut([(142, 262), (165, 268), (200, 300), (230, 308), (293, 268), (293, 240), (320, 250), (358, 290), (358, 360),
                               (346, 392), (305, 408), (208, 428), (142, 404)])
        self.plate = self.cut([(158, 258), (203, 240), (203, 190), (250, 190), (250, 244), (296, 262), (296, 276), (232, 310), (158, 272)])
        self.screw = self.cut([(204, 30), (248, 30), (248, 112), (204, 122)])
        self.near_post = self.cut([(60, 80), (142, 96), (142, 430), (200, 450), (200, 470), (60, 470)])
        moving = ImageChops.lighter(
            self.mask([(141, 196), (203, 186), (250, 176), (312, 166), (312, 240), (360, 240), (360, 392), (305, 408), (208, 428), (141, 404)]),
            self.mask([(204, 30), (248, 30), (248, 110), (238, 116), (212, 120), (204, 118)]))
        self.still = raw.copy()
        self.still.putalpha(ImageChops.multiply(raw.getchannel("A"), ImageChops.invert(moving)))
        post = raw.crop((int(312 * _Q), int(130 * _Q), int(383 * _Q), int(236 * _Q)))
        self.far_post = Image.new("RGBA", raw.size)          # behind the stack, seen as it sinks
        for y in (232, 330):
            self.far_post.paste(post, (int(312 * _Q), int(y * _Q)), post)
        self.anchor = (round((_PRESS_MARGIN[0] + 226 * _Q) * self.k), round((_PRESS_MARGIN[1] + 505 * _Q) * self.k))

    def mask(self, points):
        m = Image.new("L", self.raw.size, 0)
        ImageDraw.Draw(m).polygon([(x * _Q, y * _Q) for x, y in points], fill=255)
        return m

    def cut(self, points):
        out = self.raw.copy()
        out.putalpha(ImageChops.multiply(self.raw.getchannel("A"), self.mask(points)))
        return out

    def draw(self, i):
        """The frame, and where the bar's end is, px from the anchor."""
        t = i / (PRESS_FRAMES - 1) * PRESS_PULLS
        n = min(int(t), PRESS_PULLS - 1)
        u = min(1.0, (t - n) / 0.62)                        # the pull; then the bar goes back
        pulled = u * u * (3 - 2 * u)
        down = (n + pulled) / PRESS_PULLS * 92
        swing = pulled if t - n < 0.62 else 1 - min(1.0, (t - n - 0.62) / 0.3)
        angle = math.radians(6 + 34 * swing)
        im = Image.new("RGBA", self.raw.size)
        im.alpha_composite(self.far_post)
        im.alpha_composite(self.screw, (0, int(down)))
        im.alpha_composite(self.still)
        y0, y1 = int(236 * _Q), int(428 * _Q)
        stack = self.stack.crop((0, y0, im.width, y1))
        tall = round(stack.height - down)
        im.alpha_composite(stack.resize((im.width, tall)), (0, y1 - tall))
        im.alpha_composite(self.plate, (0, int(down)))
        im.alpha_composite(self.near_post)
        wide = Image.new("RGBA", self.size)
        wide.alpha_composite(im, _PRESS_MARGIN)
        d = ImageDraw.Draw(wide)
        cx, cy = _PRESS_MARGIN[0] + 226 * _Q, _PRESS_MARGIN[1] + 214 * _Q + down
        end = (cx + 520 * math.cos(angle), cy + 520 * math.sin(angle) * _FLAT)
        tail = (cx - 130 * math.cos(angle), cy - 130 * math.sin(angle) * _FLAT)
        d.line([tail, end], fill=(84, 56, 32), width=40)
        d.line([(tail[0], tail[1] - 8), (end[0], end[1] - 8)], fill=(178, 132, 82), width=20)
        art = snap(wide, self.frame)
        if i:                                                # the juice, by hand after the shrink
            x, y = round((_PRESS_MARGIN[0] + 286 * _Q) * self.k), round((_PRESS_MARGIN[1] + 440 * _Q) * self.k)
            for m in range(round(5 * self.k * 1065 / PRESS)):
                art.putpixel((x, y + m), (196, 132, 52, 255) if (m + i) % 3 else (232, 180, 92, 255))
        ax, ay = self.anchor
        frame = grounded(art, (self.frame[0], self.frame[1] + 8), (0, 0), [("oval", tuple(round(a + b * self.k * 1065 / PRESS) for a, b in ((ax, -40), (ay, -9), (ax, 46), (ay, 11))))])
        return frame, (round(end[0] * self.k) - ax, round(end[1] * self.k) - ay)


# ---------------------------------------------------------------- the yard's things

HEAP_FRAME, HEAP_ANCHOR = (92, 58), (42, 44)
BASKET_FRAME, BASKET_ANCHOR = (30, 30), (12, 23)


def parts(im):
    """The separate things in a painting, in rows from the left."""
    small = np.array(im.getchannel("A").resize((im.width // 4, im.height // 4), Image.BOX)) > 12
    label = np.zeros(small.shape, int)
    found = []
    for y, x in zip(*np.nonzero(small)):
        if label[y, x]:
            continue
        label[y, x] = n = label.max() + 1
        todo, seen = [(y, x)], 0
        while todo:
            cy, cx = todo.pop()
            seen += 1
            for q in ((cy + a, cx + b) for a in (-1, 0, 1) for b in (-1, 0, 1)):
                if 0 <= q[0] < small.shape[0] and 0 <= q[1] < small.shape[1] and small[q] and not label[q]:
                    label[q] = n
                    todo.append(q)
        if seen > 400:
            m = Image.fromarray(((label == n) * 255).astype("uint8")).resize(im.size, Image.NEAREST)
            one = im.copy()
            one.putalpha(ImageChops.multiply(im.getchannel("A"), m))
            box = one.getbbox()
            found.append((box, one.crop(box)))
    return [p for _, p in sorted(found, key=lambda f: ((f[0][1] + f[0][3]) // im.height, f[0][0]))]


def heaps():
    """The heap as it is used up: full, half, low, the bare straw. The same painting
    with its crown cut lower, apples only where the pile still stands."""
    raw = trimmed(parts(painting("yard"))[0])
    out = []
    w, h = 73, 40
    whole = snap(raw, (w, h), cut=110)
    px = np.array(whole)
    solid = px[..., 3] > 0
    straw = np.array([B.rgb(c)[:3] for c in ("b99243", "a87847", "d8b45f", "8d6a2e")], "uint8")
    yy, xx = np.mgrid[0:h, 0:w]
    rng = np.random.default_rng(7)
    lengths = np.repeat(rng.choice(4, (h, w // 4 + 2), p=(0.5, 0.26, 0.12, 0.12)), 4, axis=1)     # lying stalks, not dots
    grain = straw[np.stack([np.roll(row, i * 7 % 4)[:w] for i, row in enumerate(lengths)])]
    for left in (1.0, 0.66, 0.36, 0.0):
        frame = px.copy()
        if left < 1:
            # The straw it lies on, then the smaller pile of the same apples upon it.
            bed = solid & (((xx - w / 2) / (w * 0.49)) ** 2 + ((yy - h * 0.72) / (h * 0.27)) ** 2 < 1)
            frame[..., 3] = 0
            frame[bed] = np.dstack([grain, np.full((h, w), 255, "uint8")])[bed]
            rim = bed & ~np.roll(bed, -1, 0)
            frame[rim, :3] = (frame[rim, :3] * 0.6).astype("uint8")
            if left:
                pw, ph = round(w * (0.42 + 0.5 * left)), round(h * (0.18 + 0.74 * left))
                crown = raw.crop((int(raw.width * 0.13), 0, int(raw.width * 0.87), int(raw.height * 0.8)))
                # Rounded where the crop cut it, so the smaller pile has a foot of its own.
                round_foot = Image.new("L", crown.size, 0)
                ImageDraw.Draw(round_foot).ellipse((0, -int(crown.height * 0.75), crown.width, crown.height), fill=255)
                dome = Image.new("L", crown.size, 0)
                ImageDraw.Draw(dome).ellipse((0, 0, crown.width, int(crown.height * 1.5)), fill=255)
                round_foot = ImageChops.multiply(round_foot, dome)
                crown.putalpha(ImageChops.multiply(crown.getchannel("A"), round_foot))
                pile = snap(crown, (pw, ph), cut=110)
                base = Image.fromarray(frame, "RGBA")
                base.alpha_composite(pile, ((w - pw) // 2, round(h * 0.84) - ph))
                frame = np.array(base)
        art = Image.fromarray(frame, "RGBA")
        out.append(grounded(art, HEAP_FRAME, (6, 6), [("oval", (12, 30, 84, 53))]))
    return out


def baskets():
    raw = painting("basket")
    ring = Image.new("L", raw.size, 0)
    ImageDraw.Draw(ring).ellipse((4, 2, 102, 116), fill=255)
    raw.putalpha(ImageChops.multiply(raw.getchannel("A"), ring))
    full = np.array(snap(raw, (19, 21)))
    r, g, b = (full[..., i].astype(int) for i in range(3))
    yy, xx = np.mgrid[0:21, 0:19]
    apples = (full[..., 3] > 0) & (r > g * 1.55) & (r > 90) & (b < 90) & (yy <= 8)
    out = []
    for keep in (99, 5, 0):
        one = full.copy()
        gone = apples & (yy < (99 if keep == 99 else keep)) if keep != 0 else np.zeros_like(apples)
        one[gone, :3] = np.where(((xx + yy) % 5 == 0)[gone][:, None], (74, 52, 32), (58, 40, 24))
        out.append(grounded(Image.fromarray(one, "RGBA"), BASKET_FRAME, (3, 2), [("oval", (4, 15, 26, 26))]))
    return out


# ---------------------------------------------------------------- the sheets

def grid(frames, across):
    w, h = frames[0].size
    sheet = Image.new("RGBA", (w * across, h * -(-len(frames) // across)))
    for i, f in enumerate(frames):
        sheet.paste(f, (i % across * w, i // across * h))
    return sheet


def paint():
    """{file: sheet}, and the numbers the client and the migration need."""
    grinder, press = Grinder(), Press()
    with ThreadPoolExecutor(6) as pool:
        lit = pool.submit(barn, True)
        round_ = list(pool.map(grinder.draw, range(GRINDER_FRAMES)))
        pressing = list(pool.map(press.draw, range(PRESS_FRAMES)))
        day = barn()
        lit = lit.result()
    # Only the bay may differ between day and night.
    a, b = np.array(day), np.array(lit)
    mask = Image.new("L", day.size, 0)
    ImageDraw.Draw(mask).polygon([(x + 4, y + 2) for x, y in BAY], fill=255)
    keep = np.array(mask.filter(ImageFilter.MaxFilter(9))) > 0
    b[~keep] = a[~keep]
    sheets = {
        "cider-mill.png": grid([day, Image.fromarray(b, "RGBA")], 2),
        "cider-mill-glow.png": glow(day, Image.fromarray(b, "RGBA")),
        "cider-grinder.png": grid(round_, GRINDER_ROW),
        "cider-press.png": grid([f for f, _ in pressing], PRESS_ROW),
        "cider-heap.png": grid(heaps(), 4),
        "cider-basket.png": grid(baskets(), 3),
    }
    numbers = {
        "cider-mill": {"frame": BARN_FRAME, "anchor": BARN_ANCHOR},
        "cider-mill-glow": {"frame": (BARN_FRAME[0] + 2 * GLOW_PAD, BARN_FRAME[1] + 2 * GLOW_PAD), "at": GLOW_AT},
        "cider-grinder": {"frame": round_[0].size, "anchor": grinder.anchor,
                          "pole": (round(_POLE * grinder.k, 1), round(_POLE * _FLAT * grinder.k, 1), round((_WHEEL + _POLE * 0.12) * 0.92 * grinder.k + 60 * grinder.k, 1))},
        "cider-press": {"frame": pressing[0][0].size, "anchor": press.anchor, "bar": [p for _, p in pressing]},
        "cider-heap": {"frame": HEAP_FRAME, "anchor": HEAP_ANCHOR},
        "cider-basket": {"frame": BASKET_FRAME, "anchor": BASKET_ANCHOR},
    }
    return sheets, numbers


BAR_LINE = re.compile(r"^const BAR := .*$", re.M)


def bar_line(numbers):
    return "const BAR := [%s]" % ", ".join("Vector2(%d, %d)" % p for p in numbers["cider-press"]["bar"])


def problems(sheets, numbers, out):
    bad = []
    for name, sheet in sheets.items():
        path = os.path.join(out, name)
        if not os.path.exists(path) or Image.open(path).convert("RGBA").tobytes() != sheet.tobytes():
            bad.append("%s is not what the script paints" % name)
        w, h = numbers[name[:-4]]["frame"]
        px = np.array(sheet)[..., 3]
        for y in range(0, sheet.height, h):
            for x in range(0, sheet.width, w):
                f = px[y:y + h, x:x + w]
                if f[0].any() or f[-1].any() or f[:, 0].any() or f[:, -1].any():
                    bad.append("%s: the frame at (%d, %d) is cut off at its edge" % (name, x, y))
    # The catalog's rows: the frame's size and the pixel that stands on the spot.
    with open(MIGRATION, encoding="utf-8") as f:
        sql = f.read()
    for asset, key in (("Cider Mill", "cider-mill"), ("Cider Press", "cider-press"), ("Cider Grinder", "cider-grinder"), ("Apple Heap", "cider-heap")):
        row = "'%s', '%s', %d, %d, %d, %d," % (asset, "structure" if key == "cider-mill" else "cider-mill", *numbers[key]["anchor"], *numbers[key]["frame"])
        if row not in sql:
            bad.append("the migration's row of the %s is not the art's: %s" % (asset, row))
    with open(LIGHTS, encoding="utf-8") as f:
        if 'cider-mill-glow.png"), "glow_at": Vector2(%d, %d)' % GLOW_AT not in f.read():
            bad.append("window_light.gd's glow_at of the cider mill is not Vector2(%d, %d)" % GLOW_AT)
    if os.path.exists(TABLE):
        with open(TABLE, encoding="utf-8") as f:
            if bar_line(numbers) not in f.read():
                bad.append("cider_work.gd's BAR is not the painted bar's (--write-table)")
    return bad


def main():
    ap = argparse.ArgumentParser(description="Paint the cider mill.")
    ap.add_argument("--out", default=OUT)
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--write-table", action="store_true")
    args = ap.parse_args()
    sheets, numbers = paint()
    if args.check:
        bad = problems(sheets, numbers, args.out)
        print("\n".join(bad) or "ok: %d sheets" % len(sheets))
        sys.exit(1 if bad else 0)
    os.makedirs(args.out, exist_ok=True)
    for name, sheet in sheets.items():
        sheet.save(os.path.join(args.out, name), optimize=True)
    if args.write_table:
        with open(TABLE, encoding="utf-8", newline="") as f:
            text = f.read()
        with open(TABLE, "w", encoding="utf-8", newline="") as f:
            f.write(BAR_LINE.sub(bar_line(numbers), text))
    print(json.dumps({k: {a: b for a, b in v.items() if a != "bar"} for k, v in numbers.items()}))


if __name__ == "__main__":
    main()
