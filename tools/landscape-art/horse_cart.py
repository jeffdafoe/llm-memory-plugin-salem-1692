"""The small horse cart, its load and the hitching post (LLM-1582), from paintings made
with an image model (paintings/horse-cart-*.webp, their prompts in horse-cart.json).

    python tools/landscape-art/horse_cart.py                # into the client
    python tools/landscape-art/horse_cart.py --check        # is the client up to date?
    python tools/landscape-art/horse_cart.py --show DIR     # pictures to look at

Anybody's cart: it is painted empty and without its wheels, and nothing here knows who
drives it. This script does the rest:

- WHEELS: one wheel, painted from the front, is laid into every view as the ellipse that
  it is there, and turned; TURNS frames bring the next spoke to the place of the last.
  Coming or going, the wheels stand on edge and have one frame.
- LAYERS, back to front: the shadow, FAR (the far shaft, behind the horse), BACK (the far
  wheel and the bed), the load, FRONT (the near side of the bed and the near wheel), NEAR
  (the near shaft, before the horse). Coming or going, the shafts stay on the cart.
- LOAD: every good is a sprite of its own in one of a few SHAPES, on four places in the
  bed. A new good names a shape; the cart is not painted again.

Five views are painted, the other three are their mirror (HorseCartTable.MIRROR). All
lengths in VIEWS are px of the painting.

The horse is drawn by tools/char-art/target/horse.py and packed here on a sheet of its
own, in every coat, with its halter alone or in harness over it: it can stand at a post, or be ridden,
without any cart. client/scripts/horse_cart_table.gd says where each picture is.
"""
import argparse
import json
import math
import os
import sys

import numpy as np
from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "structure-art"))
import build as B                                                  # noqa: E402
import cider_mill as M                                             # noqa: E402

TURNS = 4
SPOKES = 12
RIM = 20.2                     # a wheel's half height, game px: every view is shrunk to it
TREAD = 20                     # how broad the tyre is
SHAPES = {"basket": 25, "keg": 27, "sack": 22, "bundle": 27, "crate": 23}      # px wide


def corners(origin, scale, pts):
    return [((x - origin[0]) / scale[0] + scale[1], (y - origin[1]) / scale[0] + scale[2]) for x, y in pts]


# art: the painting. wheel: the near one's middle, half width, half height, lean in
# degrees; far: from the near wheel to the far one. ground: the ground under the middle
# of the axle. rim: the near edges of the bed, all below is before the load. floor: the
# bed's four corners at the height the goods stand on: far front, far back, near back, near front.
# shaft, behind: a polygon round the near shaft and round the far one; clear: round all of
# the far one, where its tip is left off so that it does not show before the horse's chest.
_W, _C, _G, _F, _N = (.7028, 209, 165), (.7676, 84, 143), (.7536, 75, 200), (.5769, 108, 212), (.5607, 87, 149)
VIEWS = {
    "west": dict(art="side", wheel=(1060, 465, 127, 151, 0), far=(-204, -100), ground=(958, 566),
                 rim=corners((0, 0), _W, [(332, 36), (437, 97), (720, 70), (745, 64)]),
                 floor=[(x * 1.4933, (y + 43) * 1.4933) for x, y in [(455, 143), (718, 115), (825, 172), (555, 200)]],
                 shaft=[(x * 1.4933, y * 1.4933) for x, y in [(190, 294), (556, 266), (556, 300), (190, 326)]],
                 behind=[(x * 1.4933, y * 1.4933) for x, y in [(196, 252), (446, 228), (446, 262), (196, 278)]],
                 clear=[(x * 1.4933, y * 1.4933) for x, y in [(130, 258), (446, 228), (446, 262), (130, 282)]]),
    "southwest": dict(art="coming", wheel=(879, 530, 113, 167, 17), far=(-294, -128), ground=(693, 630),
                      rim=corners((750, 0), _C, [(1001, 143), (1182, 233), (1478, 90), (1492, 82)]),
                      floor=corners((750, -48), _C, [(1003, 143), (1290, 10), (1475, 92), (1182, 235)]),
                      shaft=corners((750, 0), _C, [(890, 430), (1180, 302), (1215, 322), (930, 470)]),
                      behind=corners((750, 0), _C, [(745, 355), (996, 236), (1012, 262), (755, 392)])),
    "northwest": dict(art="going", wheel=(603, 565, 140, 165, -8), far=(230, -129), ground=(745, 664),
                      rim=corners((0, 500), _G, [(238, 583), (352, 610), (478, 639), (604, 664), (604, 780)]),
                      floor=corners((0, 452), _G, [(385, 513), (730, 580), (600, 665), (250, 588)]),
                      shaft=corners((0, 500), _G, [(-5, 600), (245, 665), (245, 700), (-5, 632)]),
                      behind=corners((0, 500), _G, [(100, 530), (262, 572), (244, 596), (100, 570)])),
    "south": dict(art="front", scale=.095, ground=(432, 775), rim=corners((750, 500), _F, [(812, 672), (1062, 672)]),
                  floor=corners((750, 428), _F, [(842, 505), (1040, 505), (1052, 672), (820, 672)]), across=True),
    "north": dict(art="back", scale=.088, ground=(432, 1003), rim=corners((0, 1000), _N, [(52, 1328), (333, 1328)]),
                  floor=corners((0, 945), _N, [(95, 1108), (305, 1108), (322, 1328), (74, 1328)]), across=True),
}
# From the ground under the axle to the ground under the horse between the shafts.
HITCH = {"west": (-65, 0), "southwest": (-56, 28), "northwest": (-56, -28), "south": (0, 47), "north": (0, -56)}
MIRROR = {"east": "west", "southeast": "southwest", "northeast": "northwest"}
FACINGS = ("south", "southwest", "west", "northwest", "north", "northeast", "east", "southeast")
SPOTS = ((0.25, 0.2), (0.75, 0.2), (0.25, 0.8), (0.75, 0.8))


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "horse-cart-%s.webp" % name)).convert("RGBA")


def tones(im, n):
    """n colours of the painting itself."""
    a = np.array(im).reshape(-1, 4)
    a = a[a[:, 3] > 200][:, :3]
    pic = Image.fromarray(a[:len(a) // 200 * 200].reshape(-1, 200, 3))
    return np.array(pic.quantize(n, method=Image.MEDIANCUT).getpalette()[:n * 3], float).reshape(-1, 3)


def shrink(im, scale, palette):
    """Area average with the clear pixels' hidden colour left out, then our snap."""
    size = (max(1, round(im.width * scale)), max(1, round(im.height * scale)))
    a = np.array(im).astype(float)
    a[..., :3] *= a[..., 3:] / 255
    s = np.dstack([np.array(Image.fromarray(a[..., c].astype("float32")).resize(size, Image.BOX)) for c in range(4)])
    s[..., :3] = np.clip(s[..., :3] / (np.maximum(s[..., 3:], 1) / 255), 0, 255)
    return M.snap(Image.fromarray(s.round().astype("uint8"), "RGBA"), size, palette=palette)


def wheel_in(size, at, turn, dark=1.0):
    """The painted wheel laid into a view: its circle becomes the ellipse at."""
    cx, cy, a, b, lean = at
    face = painting("wheel")
    box = face.getchannel("A").getbbox()
    mx, my, r = (box[0] + box[2]) / 2, (box[1] + box[3]) / 2, (box[2] - box[0]) / 2
    t, spin = math.radians(lean), -2 * math.pi / SPOKES * turn / TURNS
    # painting px -> view px is: spin it, make it an ellipse, lean it, put it at (cx, cy)
    lay = np.array([[math.cos(t), -math.sin(t)], [math.sin(t), math.cos(t)]]) @ np.diag([a / r, b / r]) \
        @ np.array([[math.cos(spin), -math.sin(spin)], [math.sin(spin), math.cos(spin)]])
    back = np.linalg.inv(lay)
    off = np.array([mx, my]) - back @ np.array([cx, cy])
    out = face.transform(size, Image.AFFINE, (back[0, 0], back[0, 1], off[0], back[1, 0], back[1, 1], off[1]), Image.BICUBIC)
    if dark != 1.0:
        px = np.array(out).astype(float)
        px[..., :3] *= dark
        out = Image.fromarray(px.astype("uint8"), "RGBA")
    return out


def whole_wheel(size, view, turn, far=False):
    """A wheel with its tread, which is seen on the side away from us."""
    cx, cy, a, b, lean = view["wheel"]
    fx, fy = view["far"]
    if far:
        cx, cy = cx + fx, cy + fy
    n = math.hypot(fx, fy)
    out = Image.new("RGBA", size)
    for k in range(TREAD, 0, -3):
        ring = Image.new("L", size)
        d = ImageDraw.Draw(ring)
        pts = lambda s: [(cx + fx / n * k + s * (a * math.cos(q) * math.cos(math.radians(lean)) - b * math.sin(q) * math.sin(math.radians(lean))),
                          cy + fy / n * k + s * (a * math.cos(q) * math.sin(math.radians(lean)) + b * math.sin(q) * math.cos(math.radians(lean))))
                         for q in (i * math.pi / 60 for i in range(120))]
        d.polygon(pts(1.0), fill=255)
        d.polygon(pts(0.9), fill=0)
        out.paste((74, 66, 62, 255) if not far else (52, 45, 42, 255), (0, 0), ring)
    out.alpha_composite(wheel_in(size, (cx, cy, a, b, lean), turn, 0.72 if far else 1.0))
    return out


def cut(im, polygon):
    mask = Image.new("L", im.size)
    ImageDraw.Draw(mask).polygon([(round(x), round(y)) for x, y in polygon], fill=255)
    return Image.composite(im, Image.new("RGBA", im.size), mask)


def layers(facing):
    """({layer: [frames]}, the ground point, the four places): in game px."""
    if facing in MIRROR:
        got, (gx, gy), spots = layers(MIRROR[facing])
        w = got["back"][0].width
        flip = {k: [im.transpose(Image.FLIP_LEFT_RIGHT) for im in v] for k, v in got.items()}
        return flip, (w - 1 - gx, gy), [(w - 1 - x, y) for x, y in spots]
    v = VIEWS[facing]
    art = painting(v["art"])
    palette = tones(art, 36)
    scale = v.get("scale") or RIM / v["wheel"][3]
    w, h = art.size
    below = v["rim"] + [(v["rim"][-1][0], h), (v["rim"][0][0], h)]
    near = cut(art, below)
    out = {"back": [], "front": [], "near": [], "far": []}
    if "wheel" in v:
        for layer, key in (("near", "shaft"), ("far", "behind")):
            out[layer] = [shrink(cut(art, v[key]), scale, palette)]
        gone = Image.new("L", art.size, 255)
        for polygon in (v["shaft"], v.get("clear", v["behind"])):
            ImageDraw.Draw(gone).polygon([(round(x), round(y)) for x, y in polygon], fill=0)
        clear = Image.new("RGBA", art.size)
        art, near = Image.composite(art, clear, gone), Image.composite(near, clear, gone)
        for turn in range(TURNS):
            back = whole_wheel(art.size, v, turn, True)
            back.alpha_composite(art)
            front = near.copy()
            front.alpha_composite(whole_wheel(art.size, v, turn))
            out["back"].append(shrink(back, scale, palette))
            out["front"].append(shrink(front, scale, palette))
    else:
        out["back"], out["front"] = [shrink(art, scale, palette)], [shrink(near, scale, palette)]
    gx, gy = v["ground"][0] * scale, v["ground"][1] * scale
    shadow = Image.new("RGBA", out["back"][0].size)
    d = ImageDraw.Draw(shadow)
    half = 34 if not v.get("across") else 25
    d.ellipse((gx - half + 4, gy - 9, gx + half + 6, gy + 8), fill=B.SHADOW)
    out["shadow"] = [shadow]
    ff, fb, nb, nf = [np.array(p) * scale for p in v["floor"]]
    spots = [tuple((ff * (1 - s) + fb * s) * (1 - t) + (nf * (1 - s) + nb * s) * t) for s, t in SPOTS]
    return out, (gx, gy), spots


def shapes():
    """{shape: its sprite}, cut from the one painting of all five."""
    sheet = painting("loads")
    full = (np.array(sheet.getchannel("A")) > 60).any(0)
    edges = np.flatnonzero(np.diff(np.concatenate([[0], full, [0]])))
    runs = [p for p in edges.reshape(-1, 2) if p[1] - p[0] > 40]
    if len(runs) != len(SHAPES):
        sys.exit("horse-cart-loads.webp shows %d things, want %s from left to right" % (len(runs), ", ".join(SHAPES)))
    out = {}
    for name, (a, b) in zip(SHAPES, runs):
        one = sheet.crop((a, 0, b, sheet.height))
        one = one.crop(one.getbbox())
        out[name] = shrink(one, SHAPES[name] / one.width, tones(one, 20))
    return out


def post():
    art = painting("post")
    art = art.crop(art.getbbox())
    return shrink(art, 44 / art.height, tones(art, 16))


def cart(facing, load=(), turn=0, goods=None, parts=None):
    """The whole cart in one picture and its ground point; load: up to four shapes."""
    got, ground, spots = parts or layers(facing)
    im = got["shadow"][0].copy()
    for shaft in got["far"]:
        im.alpha_composite(shaft)
    im.alpha_composite(got["back"][turn % len(got["back"])])
    goods = goods or shapes()
    for (x, y), name in sorted(zip(spots, load), key=lambda p: p[0][1]):
        if name:
            g = goods[name]
            im.alpha_composite(g, (max(0, round(x - g.width / 2)), max(0, round(y - g.height + 3))))
    im.alpha_composite(got["front"][turn % len(got["front"])])
    for shaft in got["near"]:
        im.alpha_composite(shaft)
    return im, ground


# ---------------------------------------------------------------- into the client

ROOT = os.path.join(HERE, "..", "..")
OUT = os.path.join(ROOT, "client", "assets", "horse-cart")
TABLE = os.path.join(ROOT, "client", "scripts", "horse_cart_table.gd")
SHEET_W = 1024
WALK, FOOT = 8, 8              # the horse's hooves (row 63) are FOOT below the ground under its middle
MIDDLE = {"east": 31, "south": 24, "north": 24}


def horses():
    """{name: [(picture, left, top)]}, from the ground under the horse's middle."""
    sys.path.insert(0, os.path.join(ROOT, "tools", "char-art", "target"))
    import horse
    out = {}
    for coat in horse.COATS:
        for wear in ("halter", "harness"):
            for facing in ("east", "south", "north"):
                for name, count, frame in (("walk", WALK, horse.walk), ("still", len(horse.STILL), horse.stand)):
                    got = []
                    for i in range(count):
                        im = horse.picture(frame(facing, i, coat, harness=wear == "harness"), facing)
                        box = im.getbbox()
                        x0 = -10 if facing == "east" else 0
                        got.append((im.crop(box), box[0] + x0 - MIDDLE[facing], box[1] - 14 - 63 + FOOT))
                    out["%s-%s-%s-%s" % (coat, wear, facing, name)] = got
    return out


def carts():
    """The same for the cart, from the ground under the middle of its axle, the goods from
    the middle of their foot, the post from its foot; and where the four goods stand."""
    out, places = {}, {}
    for facing in VIEWS:
        got, (gx, gy), spots = layers(facing)
        for layer in ("shadow", "far", "back", "front", "near"):
            cells = []
            for im in got[layer]:
                box = im.getbbox()
                cells.append((im.crop(box), box[0] - round(gx), box[1] - round(gy)))
            if cells:
                out["%s-%s" % (facing, layer)] = cells
        places[facing] = [[round(x - gx), round(y - gy) + 3] for x, y in spots]
    for name, im in shapes().items():
        out["load-" + name] = [(im, -(im.width // 2), -im.height)]
    im = post()
    out["post"] = [(im, -(im.width // 2), -im.height)]
    return out, places


def pack(names):
    """(sheet, {name: [[x, y, w, h, left, top], ...]}), every picture once."""
    cuts = {}
    for got in names.values():
        for im, _, _ in got:
            cuts.setdefault((im.size, im.tobytes()), im)
    at, x, y, row = {}, 0, 0, 0
    for key, im in sorted(cuts.items(), key=lambda kv: (-kv[1].height, -kv[1].width, kv[0][1])):
        if x + im.width > SHEET_W:
            x, y, row = 0, y + row + 1, 0
        at[key] = (x, y)
        x, row = x + im.width + 1, max(row, im.height)
    sheet = Image.new("RGBA", (SHEET_W, y + row))
    for key, im in cuts.items():
        sheet.paste(im, at[key])
    return sheet, {name: [[*at[(im.size, im.tobytes())], *im.size, left, top] for im, left, top in got] for name, got in names.items()}


def table_text(horse_cells, cart_cells, places):
    line = lambda name, cells: "    \"%s\": %s," % (name, json.dumps(cells))
    rows = ["class_name HorseCartTable", "## Where each picture of the horse, the small cart, its loads and the hitching post is",
            "## on its sheet (LLM-1582). GENERATED by tools/landscape-art/horse_cart.py: run it again",
            "## rather than edit this.", "##",
            "## A cell is [x, y, w, h, left, top]: its place on the sheet, and its top left corner from",
            "## the ground point (under the middle of the horse; under the middle of the axle; the foot",
            "## of a good or of the post). A facing in MIRROR is the other one's picture, mirrored.", "",
            "const HORSE_SHEET := \"res://assets/horse-cart/horse.png\"", "const CART_SHEET := \"res://assets/horse-cart/horse-cart.png\"",
            "const TURNS := %d" % TURNS, "const WALK := %d" % WALK,
            "const MIRROR := %s" % json.dumps(dict(MIRROR, **{"horse-west": "horse-east"})), "",
            "## Where the four goods stand on the cart, from its ground point. A place keeps its number in",
            "## every view, so a good stays where it was put; draw them by their y, the least first.", "const SPOTS := {"]
    rows += [line(k, v) for k, v in places.items()] + ["}", "", "## From the cart's ground point to the horse's, between the shafts as they are painted.",
                                                       "const HITCH := {"]
    rows += [line(k, v) for k, v in HITCH.items()] + ["}", "", "const CART := {"]
    rows += [line(k, v) for k, v in cart_cells.items()] + ["}", "", "const HORSE := {"]
    rows += [line(k, v) for k, v in horse_cells.items()] + ["}", ""]
    return "\n".join(rows)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--show", help="write pictures to look at into this folder, nothing into the client")
    ap.add_argument("--check", action="store_true", help="write nothing; fail when the client's files are not what this makes")
    a = ap.parse_args()
    if not a.show:
        cart_names, places = carts()
        (horse_sheet, horse_cells), (cart_sheet, cart_cells) = pack(horses()), pack(cart_names)
        text = table_text(horse_cells, cart_cells, places)
        files = {os.path.join(OUT, "horse.png"): horse_sheet, os.path.join(OUT, "horse-cart.png"): cart_sheet}
        if a.check:
            ok = open(TABLE, encoding="utf-8").read() == text
            for path, sheet in files.items():
                old = Image.open(path).convert("RGBA")
                ok = ok and old.size == sheet.size and old.tobytes() == sheet.tobytes()
            print("the client's files are up to date" if ok else "OUT OF DATE: run tools/landscape-art/horse_cart.py")
            sys.exit(0 if ok else 1)
        os.makedirs(OUT, exist_ok=True)
        for path, sheet in files.items():
            sheet.save(path, optimize=True)
            print(os.path.basename(path), sheet.size, os.path.getsize(path) // 1024, "KB")
        with open(TABLE, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(text)
        return
    goods = shapes()
    sheet = Image.new("RGBA", (8 * 170, 4 * 130), (90, 130, 60, 255))
    for i, facing in enumerate(FACINGS):
        parts = layers(facing)
        for j, load in enumerate(((), (None, None, None, "keg"), ("basket",) * 4, ("sack", "crate", "keg", "basket"))):
            im, (gx, gy) = cart(facing, load, j, goods, parts)
            box = im.getbbox()
            sheet.alpha_composite(im.crop(box), (i * 170 + 8, j * 130 + 12))
    sheet.resize((sheet.width * 2, sheet.height * 2), Image.NEAREST).save(os.path.join(a.show, "cart-views.png"))


if __name__ == "__main__":
    main()
