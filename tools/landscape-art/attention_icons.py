"""Finishes the pictures of "For your attention" (LLM-1642): the letter, the
scroll and a plain wax seal, each with the candle glow behind it, for
client/scripts/attention_art.gd.

    python tools/landscape-art/attention_icons.py
    python tools/landscape-art/attention_icons.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/attention_icons.py --check     # a fresh paint

An image model painted the letter and the scroll (paintings/letter.webp and
scroll.webp, the prompts in letter.json; attention-village.webp there is one more,
kept for what happens inside one village). The seal is the one on the letter. All
pictures have the same canvas, so one lies on the other with no offset. Like the
pointer this is not pixel art: it is several times larger than it is shown, and
the client draws it smoothed.
"""

import argparse
import os
import sys

from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
PAINTINGS = os.path.join(HERE, "paintings")
OUT_DIR = os.path.normpath(os.path.join(HERE, "..", "..", "client", "assets", "ui"))

SIDE, LONG = 288, 192            # the canvas, and the thing's long side in it
SEAL = (383, 288, 608, 513)      # the seal's box on letter.webp
SEAL_LONG = 150                  # a full disc looks larger than a letter
GLOW = (255, 178, 74)


def painting(name):
    im = Image.open(os.path.join(PAINTINGS, name + ".webp")).convert("RGBA")
    solid = im.getchannel("A").point(lambda v: 255 if v > 24 else 0)
    return im.crop(solid.getbbox())


def seal():
    im = Image.open(os.path.join(PAINTINGS, "letter.webp")).convert("RGBA").crop(SEAL)
    # A disc four times as large, shrunk, for a smooth edge.
    disc = Image.new("L", (im.width * 4, im.height * 4))
    ImageDraw.Draw(disc).ellipse((10, 10, disc.width - 11, disc.height - 11), fill=255)
    im.putalpha(ImageChops.multiply(im.getchannel("A"), disc.resize(im.size, Image.LANCZOS)))
    return im


def finish(im, long):
    k = long / max(im.size)
    # RGBa: the colours weighted by alpha, so clear pixels add none.
    im = im.convert("RGBa").resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")
    out = Image.new("RGBA", (SIDE, SIDE))
    out.paste(im, ((SIDE - im.width) // 2, (SIDE - im.height) // 2))
    light = out.getchannel("A").filter(ImageFilter.MaxFilter(9)).filter(ImageFilter.GaussianBlur(17))
    glow = Image.new("RGBA", (SIDE, SIDE), GLOW + (0,))
    glow.putalpha(light.point(lambda v: min(255, int(v * 1.15))))
    return out, glow


def paint_all():
    out = {}
    for name, im, long in (("letter", painting("letter"), LONG), ("scroll", painting("scroll"), LONG),
                           ("seal", seal(), SEAL_LONG)):
        out["attention-%s.png" % name], out["attention-%s-glow.png" % name] = finish(im, long)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    bad = 0
    for name, image in paint_all().items():
        path = os.path.join(args.out, name)
        if args.check:
            fresh = os.path.exists(path) and Image.open(path).convert("RGBA").tobytes() == image.tobytes()
            print(name, "ok" if fresh else "FAIL: not a fresh paint")
            bad += not fresh
            continue
        os.makedirs(args.out, exist_ok=True)
        image.save(path, optimize=True)
        print(path, image.size)
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
