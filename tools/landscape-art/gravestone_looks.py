"""Makes the large pictures of the burying ground's graves (LLM-1563): what a
player sees who looks closely at one.

    python tools/landscape-art/gravestone_looks.py
    python tools/landscape-art/gravestone_looks.py --out DIR   # elsewhere
    python tools/landscape-art/gravestone_looks.py --check     # the pictures match a fresh build, and the migration's names

Writes client/assets/looks/grave-1.webp to grave-14.webp, and in looks.json where
the words go on each: `area`, shares of the picture's width and height, and
`tilt`, how many degrees they lean. The stones carry NO WORDS: the client draws
them, from texts that only the server has.

Each stone was painted large by an image model from its small painting, with an
empty face (paintings/look-*.webp, prompts in paintings/looks.json). Here it is
leaned a little, the way its small stone on the map leans, and buried in a strip of
painted ground: the strip is drawn twice at one place, whole behind the stone and
again over it below an uneven soil line, so the earth runs on unbroken.
"""

import argparse
import json
import math
import os
import random
import re
import sys
from concurrent.futures import ProcessPoolExecutor

from PIL import Image, ImageChops, ImageDraw, ImageFilter

import build as B
import burying_ground as G

HERE = os.path.dirname(os.path.abspath(__file__))
OUT_DIR = os.path.join(B.ROOT, "client", "assets", "looks")
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1563-look-closely_up.sql")
QUALITY = 88

SIDE, TOP, FRONT = 88, 30, 112       # room round the stone, and ground before it
GROUND_SCALE = 0.70
SOIL_ROW = 448                       # the row of the strip where a stone comes out of it
TALLEST = 986                        # px of the tallest stone; the others keep their share of the window
NARROWEST = 560                      # a window is no narrower than this, before SIDE


class Grave:
    """sink: px of the stone's foot under the soil. area: where the words go on the
    upright, trimmed stone, as shares of it: left, top, width, height. slope: how
    many degrees its own face runs down to the right, for the words."""

    def __init__(self, number, small, painting, area, sink=46, height=TALLEST, slope=0.0):
        self.name, self.small, self.painting = "grave-%d" % number, small, painting
        self.area, self.sink, self.height, self.slope = area, sink, height, slope


# Paintings whose dark cracks are softened where the words go, and by how much.
MENDED = {"plum": 0.72}


GRAVES = [
    Grave(1, "Headstone 1", "tall-blue", (0.095, 0.325, 0.72, 0.54)),
    Grave(2, "Headstone 2", "plum", (0.10, 0.40, 0.69, 0.49), height=940),
    Grave(3, "Headstone 3", "tall-blue", (0.095, 0.325, 0.72, 0.54)),
    Grave(4, "Headstone 4", "plum", (0.10, 0.40, 0.69, 0.49), height=940),
    Grave(5, "Headstone 5", "wide", (0.20, 0.355, 0.55, 0.49), height=760),
    Grave(6, "Headstone 6", "small-blue", (0.08, 0.27, 0.78, 0.50), height=880),
    Grave(7, "Headstone 7", "broken", (0.09, 0.33, 0.77, 0.52), height=960),
    Grave(8, "Headstone 8", "split", (0.09, 0.36, 0.61, 0.48), height=920),
    Grave(9, "Headstone 9", "sunk", (0.12, 0.30, 0.68, 0.38), sink=210, height=860),
    Grave(10, "Headstone 10", "child", (0.09, 0.27, 0.74, 0.46), height=800),
    Grave(11, "Headstone 10", "child", (0.09, 0.27, 0.74, 0.46), height=800),
    Grave(12, "Grave Fieldstone 1", "field-1", (0.20, 0.28, 0.44, 0.36), sink=70, height=880),
    Grave(13, "Grave Fieldstone 2", "field-2", (0.17, 0.27, 0.54, 0.42), sink=70, height=720),
    Grave(14, "Grave Rail", "rail", (0.17, 0.30, 0.65, 0.37), sink=36, height=500, slope=2.2),
]


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "look-%s.webp" % name)).convert("RGBA")


def mended(im, grave):
    """A crack that runs through the words' place, fainter there: a dark line thinner
    than the brush of a dilate and erode is what those two take away."""
    share = MENDED.get(grave.painting)
    if not share:
        return im
    rgb = im.convert("RGB")
    whole = rgb.filter(ImageFilter.MaxFilter(15)).filter(ImageFilter.MinFilter(15)).filter(ImageFilter.GaussianBlur(2))
    dark = ImageChops.subtract(whole, rgb).convert("L").point(lambda v: min(255, max(0, v - 10) * 9)).filter(ImageFilter.GaussianBlur(1.5))
    x, y, w, h = grave.area
    place = Image.new("L", im.size, 0)
    ImageDraw.Draw(place).rectangle((x * im.width, y * im.height, (x + w) * im.width, (y + h) * im.height), fill=int(255 * share))
    place = place.filter(ImageFilter.GaussianBlur(14))
    out = Image.composite(whole, rgb, ImageChops.multiply(dark, place)).convert("RGBA")
    out.putalpha(im.getchannel("A"))
    return out


def tilt_of(grave):
    """One to three degrees, the way its small stone leans; a rail stands straight."""
    lean = next(s.lean for s in G.STONES if s.name == grave.small)
    # The second child's stone is the same small piece as the first: it leans the other way.
    if grave.name == "grave-11":
        lean = -lean
    return 0.0 if lean == 0 else math.copysign(1 + 2 * min(1, abs(lean) / 0.14), lean)


def flat(size, rgb, mask):
    out = Image.new("RGBA", size, rgb + (255,))
    out.putalpha(mask)
    return out


def build(grave):
    """The picture, and where its words go."""
    ground = painting("ground")
    rnd = random.Random(grave.name)
    raw = mended(painting(grave.painting), grave)
    raw = raw.resize((round(raw.width * grave.height / raw.height), grave.height), Image.LANCZOS)
    tilt = tilt_of(grave)
    turn = math.radians(tilt)

    # Leaned over its foot; the corner that lifts goes no higher than the soil.
    pad = raw.height
    big = Image.new("RGBA", (raw.width + 2 * pad, raw.height + 2 * pad), (0, 0, 0, 0))
    big.paste(raw, (pad, pad))
    pivot = (pad + raw.width / 2, pad + raw.height)
    big = big.rotate(-tilt, Image.BICUBIC, center=pivot)
    box = big.getbbox()
    stone = big.crop(box)
    sink = grave.sink + round(abs(math.sin(turn)) * raw.width)

    wide = max(stone.width, NARROWEST)
    left = SIDE + (wide - stone.width) // 2
    soil = TOP + stone.height - sink
    size = w, h = wide + 2 * SIDE, soil + FRONT

    scale = max(GROUND_SCALE, (w + 60) / ground.width)
    strip_art = ground.resize((round(ground.width * scale), round(ground.height * scale)), Image.LANCZOS)
    strip = Image.new("RGBA", size, (0, 0, 0, 0))
    strip.paste(strip_art, ((w - strip_art.width) // 2 + 6, soil - round(SOIL_ROW * scale)))
    # The strip can end above the picture's foot: its last rows go on down.
    last = soil - round(SOIL_ROW * scale) + strip_art.height
    if last < h:
        strip.paste(strip.crop((0, last - 2 * (h - last), w, last - (h - last))).transpose(Image.FLIP_TOP_BOTTOM), (0, last))

    # The soil line: heaped a little against the stone, with lumps.
    waves = [(rnd.uniform(2, 4.5), rnd.uniform(60, 190), rnd.uniform(0, 6.3)) for _ in range(3)]
    waves += [(rnd.uniform(1, 2), rnd.uniform(12, 30), rnd.uniform(0, 6.3)) for _ in range(3)]
    line = [soil - 9 * math.sin(math.pi * min(1, max(0, (x - left) / stone.width))) ** 0.5
            + sum(a * math.sin(x / l * math.tau + p) for a, l, p in waves) for x in range(w)]

    def below(shift=0):
        m = Image.new("L", size, 0)
        ImageDraw.Draw(m).polygon([(0, h), *((x, y + shift) for x, y in enumerate(line)), (w, h)], fill=255)
        return m

    # The cast shadow, down and to the right.
    right = left + stone.width
    cast = Image.new("L", size, 0)
    d = ImageDraw.Draw(cast)
    d.ellipse((left - 12, soil - 20, right + 22, soil + 16), fill=150)
    d.polygon([(left + stone.width * .5, soil - 8), (right, soil - 26), (right + 84, soil + 6), (right + 62, soil + 30),
               (left + stone.width * .6, soil + 20)], fill=120)
    cast = ImageChops.multiply(cast.filter(ImageFilter.GaussianBlur(11)), strip.getchannel("A"))

    out = strip.copy()
    out.alpha_composite(flat(size, (18, 16, 12), cast))
    body = Image.new("RGBA", size, (0, 0, 0, 0))
    body.paste(stone.crop((0, 0, stone.width, min(stone.height, h - TOP))), (left, TOP))
    # Damp earth has stained the stone just above the soil.
    damp = ImageChops.subtract(below(-34), below(4)).filter(ImageFilter.GaussianBlur(9)).point(lambda v: int(v * .62))
    body.alpha_composite(flat(size, (30, 23, 15), ImageChops.multiply(damp, body.getchannel("A"))))
    out.alpha_composite(body)
    front = strip.copy()
    front.alpha_composite(flat(size, (18, 16, 12), cast.point(lambda v: int(v * .75))))
    front.putalpha(ImageChops.multiply(strip.getchannel("A"), below().filter(ImageFilter.GaussianBlur(0.8))))
    out.alpha_composite(front)

    # Crumbs of earth thrown up on it, where it stands and nowhere beside it.
    d = ImageDraw.Draw(out)
    solid = body.getchannel("A").load()
    for _ in range(70):
        x = rnd.randint(left + 4, right - 8)
        y = line[x] - abs(rnd.gauss(0, 3.2))
        r = rnd.uniform(1, 2.8)
        c = rnd.choice([(84, 66, 46), (66, 51, 36), (92, 74, 52), (74, 70, 44)])
        if solid[x, int(y)] > 200:
            d.ellipse((x - r * 1.4, y - r, x + r * 1.4, y + r), fill=c + (255,))
    # Blades before it, toward the sides: the earth in the middle is bare.
    band = strip_art.crop((0, round(262 * scale), strip_art.width, round(415 * scale))).transpose(Image.FLIP_LEFT_RIGHT)
    off = min((band.width - w) // 2 + 22, band.width - w)
    band = band.crop((off, 0, off + w, band.height))
    fade = Image.linear_gradient("L").rotate(180).resize(band.size).point(lambda v: min(255, int(v * 2.6)))
    bare = Image.new("L", band.size, 0)
    d = ImageDraw.Draw(bare)
    for x in range(w):
        d.line((x, 0, x, band.height), fill=int(255 * min(1, max(0, (abs(x / w - .5) - .17) / .09))))
    band.putalpha(ImageChops.multiply(ImageChops.multiply(band.getchannel("A"), fade), bare))
    out.alpha_composite(band, (0, soil - round(83 * scale)))

    # The middle of the words, on the leaning stone.
    ax, ay, aw, ah = grave.area
    dx, dy = (ax + aw / 2 - 0.5) * raw.width, (ay + ah / 2 - 1) * raw.height
    cx = pivot[0] + dx * math.cos(turn) - dy * math.sin(turn) - box[0] + left
    cy = pivot[1] + dx * math.sin(turn) + dy * math.cos(turn) - box[1] + TOP
    aw, ah = aw * raw.width / w, ah * raw.height / h
    words = {"area": [round(v, 4) for v in (cx / w - aw / 2, cy / h - ah / 2, aw, ah)], "tilt": round(tilt + grave.slope, 2)}
    return out, words


def cut(source, name):
    """An image model's picture, trimmed to the stone, into paintings/. Its margin
    has faint specks, which go."""
    im = Image.open(source).convert("RGBA")
    a = im.getchannel("A").point(lambda v: 0 if v < 60 else v)
    im.putalpha(a)
    small = a.resize((im.width // 4, im.height // 4), Image.BOX).point(lambda v: 255 if v > 120 else 0)
    x0, y0, x1, y1 = small.getbbox()
    im = im.crop((max(0, x0 * 4 - 3), max(0, y0 * 4 - 3), min(im.width, x1 * 4 + 3), min(im.height, y1 * 4 + 3)))
    im.save(os.path.join(HERE, "paintings", "look-%s.webp" % name), quality=94, method=6)


def on_brown(im):
    ground = Image.new("RGBA", im.size, (30, 22, 14, 255))
    ground.alpha_composite(im)
    return ground.convert("RGB").resize((64, 80), Image.BOX)


def check(built):
    """What is on disk is what this script makes, and the migration names it."""
    bad = []
    names = re.findall(r"'(grave-\d+)', (\d+),", open(MIGRATION, encoding="utf-8").read())
    if [n for n, _ in names] != [g.name for g in GRAVES] or any(n != "grave-" + i for n, i in names):
        bad.append("the migration's pictures are not the script's")
    on_disk = json.load(open(os.path.join(OUT_DIR, "looks.json"), encoding="utf-8"))
    for name, (im, words) in built.items():
        if on_disk.get(name) != words:
            bad.append("looks.json: %s" % name)
        saved = Image.open(os.path.join(OUT_DIR, name + ".webp")).convert("RGBA")
        if saved.size != im.size:
            bad.append("%s: size %s, not %s" % (name, saved.size, im.size))
            continue
        # WebP is lossy: compare the look of it, not the bytes.
        # On the window's brown, as nothing is kept of the colour of a clear pixel.
        far = max(high for _, high in ImageChops.difference(on_brown(saved), on_brown(im)).getextrema())
        if far > 12:
            bad.append("%s: is not what the script paints now" % name)
    return bad


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--out", default=OUT_DIR)
    p.add_argument("--check", action="store_true")
    p.add_argument("--import", dest="source", help="an image model's picture to trim into paintings/")
    p.add_argument("--name", help="with --import: look-NAME.webp")
    a = p.parse_args()
    if a.source:
        cut(a.source, a.name)
        return
    with ProcessPoolExecutor(min(6, os.cpu_count() or 1)) as pool:
        built = dict(zip([g.name for g in GRAVES], pool.map(build, GRAVES)))
    if a.check:
        bad = check(built)
        print("\n".join(bad) or "ok: %d pictures" % len(built))
        sys.exit(1 if bad else 0)
    os.makedirs(a.out, exist_ok=True)
    for name, (im, _) in built.items():
        im.save(os.path.join(a.out, name + ".webp"), quality=QUALITY, method=6)
    # Other things' entries stay.
    path = os.path.join(a.out, "looks.json")
    looks = json.load(open(path, encoding="utf-8")) if os.path.exists(path) else {}
    looks.update({name: words for name, (_, words) in built.items()})
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        json.dump(looks, f, indent=1)
        f.write("\n")


if __name__ == "__main__":
    main()
