"""The art of the chymist's tray (LLM-1702).

    python tools/tray-art/pack.py            # writes client/assets/tray/*.webp
    python tools/tray-art/pack.py --check    # the sizes that tray_board.gd counts on

The paintings are by an image model (paintings/, prompts in prompts.json). This puts each
sign on each tile, cuts the plate of the tray by night and by day to the same nine by eight
squares, and lays the crucibles in a row. Needs Pillow and numpy.
"""
import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "..", "client", "assets", "tray")
TILE = 128
ACROSS = 8                      # tiles in a row of the sheet
COLOURS = 6                     # madder, indigo, ochre, verdigris, bone, logwood
DARK_INK = (2, 3, 4)            # the pale glazes have a dark sign, the others a pale one
PLATE = (1080, 960)             # nine by eight squares of 120
POT = (280, 256)
SIZES = {"tiles": (ACROSS * TILE, 5 * TILE), "plate-dark": PLATE, "plate-bright": PLATE, "pots": (5 * POT[0], POT[1]),
         "frame": (1120, 895), "table": (1344, 756)}


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", name + ".webp"))


def cell(im, x, y, across, down):
    w, h = im.width / across, im.height / down
    return im.crop((round(x * w), round(y * h), round((x + 1) * w), round((y + 1) * h)))


def trimmed(im):
    return im.crop(im.getchannel("A").point(lambda v: 255 * (v > 100)).getbbox())


def fitted(im, w, h):
    k = min(w / im.width, h / im.height)
    small = im.resize((round(im.width * k), round(im.height * k)), Image.LANCZOS)
    out = Image.new("RGBA", (w, h))
    out.paste(small, ((w - small.width) // 2, (h - small.height) // 2))
    return out


def richer(im, saturation, light, tint=(1, 1, 1)):
    a = np.array(im).astype(float)
    grey = a[..., :3].mean(-1, keepdims=True)
    a[..., :3] = np.clip((grey + (a[..., :3] - grey) * saturation) * light * np.array(tint), 0, 255)
    return Image.fromarray(a.astype("uint8"), "RGBA")


def tiles():
    sheet = painting("tiles").convert("RGBA")
    blank = [fitted(trimmed(cell(sheet, i % 3, i // 3, 3, 3)), TILE - 4, TILE - 4) for i in range(8)]
    # The glazes that are close to the lead or to the madder by candlelight.
    blank[3] = richer(blank[3], 1.7, 0.92)
    blank[5] = richer(blank[5], 1.5, 1.0, (0.92, 0.84, 1.42))
    signs = painting("signs").convert("L")
    out = Image.new("RGBA", SIZES["tiles"])
    for sign in range(6):
        ink = cell(signs, sign % 3, sign // 3, 3, 2).point(lambda v: 255 - v)
        ink = ink.crop(ink.point(lambda v: 255 * (v > 90)).getbbox())
        k = TILE * 0.60 / max(ink.size)
        ink = ink.resize((round(ink.width * k), round(ink.height * k)), Image.LANCZOS)
        mask = Image.new("L", (TILE - 4, TILE - 4))
        mask.paste(ink, ((mask.width - ink.width) // 2, (mask.height - ink.height) // 2))
        mask = mask.filter(ImageFilter.MaxFilter(3))
        groove = mask.filter(ImageFilter.GaussianBlur(2)).point(lambda v: round(v * 0.55))
        for colour in range(COLOURS):
            one = blank[colour].copy()
            dark = colour in DARK_INK
            alpha = one.getchannel("A")
            one.paste((14, 9, 6) if not dark else (255, 246, 226), (1, 2), groove.point(lambda v: round(v * (0.35 if dark else 1))))
            one.paste((34, 22, 15) if dark else (243, 232, 206), (0, 0), mask)
            one.putalpha(alpha)
            at = sign * COLOURS + colour
            out.paste(one, (at % ACROSS * TILE + 2, at // ACROSS * TILE + 2))
    for i, at in ((6, 36), (7, 37)):
        out.paste(blank[i], (at % ACROSS * TILE + 2, at // ACROSS * TILE + 2))
    return out


def plate(name, light=1.0, warm=(1, 1, 1)):
    """The metal inside the frame, clear of the shadow that the frame throws."""
    im = painting(name).convert("RGB")
    im = im.crop((130, 110, 130 + 810, 110 + 720)).resize(PLATE, Image.LANCZOS)
    a = np.array(im).astype(float)
    # Even light: no corner of the board may look like another state.
    soft = np.array(im.convert("L").filter(ImageFilter.GaussianBlur(120))).astype(float)
    a *= (soft.mean() / soft)[..., None] ** 0.8
    return Image.fromarray(np.clip(a * light * np.array(warm), 0, 255).astype("uint8"))


def pots():
    im = painting("pots").convert("RGBA")
    cells = [cell(im, i % 3, i // 3, 3, 2) for i in range(5)]
    # All by one scale, with their feet on one line.
    boxes = [c.getchannel("A").point(lambda v: 255 * (v > 60)).getbbox() for c in cells]
    k = min(min(POT[0] / (b[2] - b[0]), POT[1] / (b[3] - b[1])) for b in boxes)
    out = Image.new("RGBA", SIZES["pots"])
    for i, (c, b) in enumerate(zip(cells, boxes)):
        c = c.crop(b)
        c = c.resize((round(c.width * k), round(c.height * k)), Image.LANCZOS)
        out.paste(c, (i * POT[0] + (POT[0] - c.width) // 2, POT[1] - c.height))
    return out


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    if parser.parse_args().check:
        bad = [n for n, size in SIZES.items() if Image.open(os.path.join(OUT, n + ".webp")).size != size]
        print("wrong size:" if bad else "ok", *bad)
        sys.exit(1 if bad else 0)
    os.makedirs(OUT, exist_ok=True)
    made = {"tiles": tiles(), "plate-dark": plate("tray-dark", 0.95), "plate-bright": plate("tray-bright", 1.75, (1.08, 0.98, 0.72)),
            "pots": pots(), "frame": painting("tray-dark").convert("RGB"), "table": painting("table").convert("RGB")}
    for name, im in made.items():
        assert im.size == SIZES[name], (name, im.size)
        im.save(os.path.join(OUT, name + ".webp"), quality=88, method=6)
        print(name, im.size, os.path.getsize(os.path.join(OUT, name + ".webp")))


if __name__ == "__main__":
    main()
