"""Finishes the pointer that draws a player's eye (LLM-1558): the gold arrow
and the candle glow behind it, for client/scripts/pointer.gd.

    python tools/landscape-art/pointer.py
    python tools/landscape-art/pointer.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/pointer.py --check     # the client's numbers, a fresh paint

An image model painted the arrow (paintings/pointer.webp, its prompt in
paintings/pointer.json). This cuts it to size, lays a soft shadow under it and
makes the glow from its outline. Both pictures have the same canvas, so the
client lays one on the other with no offset:

    client/assets/ui/pointer.png        the arrow and its shadow
    client/assets/ui/pointer-glow.png   the glow, added to what is behind it

Unlike the rest of the UI art this is not pixel art: it is several times larger
than it is shown, and the client draws it smoothed.
"""

import argparse
import os
import re
import sys

import numpy as np
from PIL import Image, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, "..", ".."))
PAINTING = os.path.join(HERE, "paintings", "pointer.webp")
OUT_DIR = os.path.join(ROOT, "client", "assets", "ui")
SCRIPT = os.path.join(ROOT, "client", "scripts", "pointer.gd")

LONG = 192                    # the arrow's long side
PAD = 84                      # clear room round it, for the glow
SHADOW = (5, 6, 4, 0.5)       # right, down, blur, strength
GLOW = (255, 190, 90)
GLOW_NEAR = (9, 0.75)         # blur, strength: the bright rim
GLOW_FAR = (30, 1.1)          # and the wide soft light


def shrink(im, size):
    """Resized with the colours weighted by alpha, so clear pixels add none."""
    a = np.asarray(im, dtype=np.float32).copy()
    a[..., :3] *= a[..., 3:] / 255
    bands = [np.asarray(Image.fromarray(a[..., i]).resize(size, Image.LANCZOS)) for i in range(4)]
    a = np.stack(bands, -1).clip(0, 255)
    a[..., :3] = np.where(a[..., 3:] > 0, a[..., :3] * 255 / np.maximum(a[..., 3:], 1), 0)
    return Image.fromarray(a.clip(0, 255).astype(np.uint8), "RGBA")


def blurred(mask, radius):
    return np.asarray(mask.filter(ImageFilter.GaussianBlur(radius)), dtype=np.float32)


def tip(im):
    """The arrow's point: its solid pixel nearest the upper left corner."""
    ys, xs = np.nonzero(np.asarray(im)[..., 3] > 200)
    i = int((xs + ys).argmin())
    return int(xs[i]), int(ys[i])


def paint_all():
    arrow = Image.open(PAINTING).convert("RGBA")
    scale = LONG / max(arrow.size)
    arrow = shrink(arrow, (round(arrow.width * scale), round(arrow.height * scale)))
    size = (arrow.width + 2 * PAD, arrow.height + 2 * PAD)

    dx, dy, blur, strength = SHADOW
    shadow = Image.new("L", size)
    shadow.paste(arrow.getchannel("A").point(lambda v: int(v * strength)), (PAD + dx, PAD + dy))
    out = Image.new("RGBA", size)
    out.putalpha(shadow.filter(ImageFilter.GaussianBlur(blur)))
    out.alpha_composite(arrow, (PAD, PAD))

    body = Image.new("L", size)
    body.paste(arrow.getchannel("A").point(lambda v: 255 if v > 200 else 0), (PAD, PAD))
    light = blurred(body, GLOW_NEAR[0]) * GLOW_NEAR[1] + blurred(body, GLOW_FAR[0]) * GLOW_FAR[1]
    glow = Image.new("RGBA", size, GLOW + (0,))
    glow.putalpha(Image.fromarray(light.clip(0, 255).astype(np.uint8)))
    return {"pointer.png": out, "pointer-glow.png": glow}


def check(images, out):
    bad = []
    source = open(SCRIPT, encoding="utf-8").read()
    want = "const TIP := Vector2(%d, %d)" % tip(images["pointer.png"])
    if want not in source:
        bad.append("pointer.gd should say: %s" % want)
    if not re.search(r"^const ART_LONG := %d\.0$" % LONG, source, re.M):
        bad.append("pointer.gd should say: const ART_LONG := %d.0" % LONG)
    ys, xs = np.nonzero(np.asarray(images["pointer.png"])[..., 3] > 200)
    long = int(max(np.ptp(xs), np.ptp(ys))) + 1
    if abs(long - LONG) > 2:
        bad.append("the arrow is %d long, not %d: cut the painting to the arrow" % (long, LONG))
    edge = np.asarray(images["pointer-glow.png"])[..., 3]
    if max(edge[0].max(), edge[-1].max(), edge[:, 0].max(), edge[:, -1].max()) > 3:
        bad.append("the glow is cut off at the picture's edge: raise PAD")
    for name, im in images.items():
        path = os.path.join(out, name)
        if not os.path.exists(path) or np.asarray(Image.open(path)).tobytes() != np.asarray(im).tobytes():
            bad.append("%s is not a fresh paint" % name)
    for line in bad:
        print("FAIL", line)
    if not bad:
        print("ok")
    return not bad


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    images = paint_all()
    if args.check:
        sys.exit(0 if check(images, args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, im in images.items():
        im.save(os.path.join(args.out, name), optimize=True)
        print(os.path.join(args.out, name), im.size)
    print("tip", tip(images["pointer.png"]))


if __name__ == "__main__":
    main()
