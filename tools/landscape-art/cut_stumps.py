"""Finishes the stumps that felling leaves, one for each kind of forest tree,
from large paintings.

    python tools/landscape-art/cut_stumps.py            # client/assets/trees/stump-<kind>.png
    python tools/landscape-art/cut_stumps.py --out DIR
    python tools/landscape-art/cut_stumps.py --check
    python tools/landscape-art/cut_stumps.py --import RAW.png --name stump-red-oak

An image model painted each one (paint_young.py), cut with an axe, the full-grown
tree as its example; paintings/stump-<kind>.webp is that painting on this
script's canvas. stumps.py has the village's old, sawn and storm-broken stumps.

A sheet is four 48x40 frames in a row, LOOKS, anchor 0.5/0.93 (the trees' own,
so that a stump and its tree can be looks of one catalog asset), render_scale 2.

Needs Pillow and numpy, the versions named in evergreens.py.
"""

import argparse
import os
import random
import sys

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

import broadleaves as L
import build as B
import evergreens as E

S = B.S
FW, FH, ANCHOR = 48, 40, 0.93
FOOT = round(FH * ANCHOR)
LOOKS = ["summer", "autumn", "winter", "winter-snowy"]
WOOD = ["5c4028", "86623e", "ae8656", "cda874", "e4c896", "f3e2bc"]

# name -> (kind of tree, how wide its painting is with its roots, frame px, seed, and how
# much of the painting's width and height is drawn). The paintings are as thick as an old
# oak; a stump must be as thick as its own tree's trunk, for the tree is seen to fall off
# it (LLM-1722, client/scripts/felled_tree.gd).
STUMPS = {
    "stump-red-oak": ("red-oak", 38, 31, 0.92, 0.66),
    "stump-white-ash": ("white-ash", 32, 12, 0.50, 0.50),
    "stump-sugar-maple": ("sugar-maple", 33, 9, 0.56, 0.52),
    "stump-american-chestnut": ("american-chestnut", 40, 3, 0.64, 0.50),
    "stump-paper-birch": ("paper-birch", 26, 5, 0.68, 0.56),
    "stump-white-pine": ("white-pine", 36, 7, 0.55, 0.50),
    "stump-hemlock": ("hemlock", 34, 8, 0.50, 0.54),
}


def tree_kind(name):
    grown = STUMPS[name][0]
    return L.KINDS.get(grown) or E.KINDS[grown]


def species(name):
    kind = tree_kind(name)
    bark = kind.species.bark
    return B.Species(frame=(FW, FH, ANCHOR), looks=LOOKS, leafy=(), crown=(FW * S / 2, FH * S / 2, 1, 1), bark=bark, twig=bark,
                     crown_bark=bark, extra_bark=[h for h in kind.species.extra_bark if h not in kind.species.twig], ramps={}, underside={}, foot={"autumn": 7}, foot_spread=11,
                     fallen=getattr(kind, "fallen", B.LEAVES))    # a few from the neighbours, by an evergreen


def painting(name):
    return os.path.join(E.PAINTINGS, name + ".webp")


def import_stump(raw, name):
    """The model's picture onto the canvas, standing on the anchor."""
    B.use_frame(species(name))
    im = Image.open(raw).convert("RGBA")
    im = im.crop(L.solid_box(im))
    k = STUMPS[name][1] * S / im.width
    im = im.convert("RGBa").resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")
    y = round(B.BASE_Y + S - im.height)
    if y < S:
        raise SystemExit("%s: does not fit its frame; make it narrower in STUMPS" % name)
    canvas = Image.new("RGBA", (B.W, B.H))
    canvas.paste(im, ((B.W - im.width) // 2, y))
    canvas.save(painting(name), lossless=True, quality=100, method=6)


def cut_face(a):
    """The fresh wood: pale and warm, in the upper part, and one piece."""
    r, b, lum = a[..., 0].astype(int), a[..., 2].astype(int), a[..., :3] @ E.LUMA
    wood = (a[..., 3] > 128) & (lum > 118) & (r - b > 34)
    wood[int(np.nonzero((a[..., 3] > 128).any(1))[0].mean()):] = False
    im = Image.fromarray((wood * 255).astype("uint8")).filter(ImageFilter.MaxFilter(9)).filter(ImageFilter.MinFilter(9))
    return im.filter(ImageFilter.MedianFilter(5))


def looks(name):
    sp, (_, _, seed, across, high) = species(name), STUMPS[name]
    B.use_frame(sp)
    stump = Image.open(painting(name)).convert("RGBa")
    small = stump.resize((round(B.W * across), round(B.H * high)), Image.LANCZOS)
    stump = Image.new("RGBa", stump.size)            # smaller, on the same foot
    stump.paste(small, ((B.W - small.width) // 2, round((B.BASE_Y + S) * (1 - high))))
    stump = stump.convert("RGBA")
    face = cut_face(np.asarray(stump))
    sq = 0.4                      # the stump's shape laid on the ground, to the right
    shadow = stump.getchannel("A").transform((B.W, B.H), Image.AFFINE, (1, 0.3 / sq, -2 * S - 0.3 / sq * B.BASE_Y, 0, 1 / sq, B.BASE_Y - B.BASE_Y / sq),
                                             resample=Image.BILINEAR)
    small = np.asarray(face.resize((FW, FH), Image.BOX)) >= 128
    out = {}
    for look in LOOKS:
        sprite = np.asarray(B.shrink(sp, "summer", stump, shadow, face, (WOOD, WOOD)))
        if look == "autumn":
            # Only the leaves come from the autumn picture: its colours have the
            # leaves' too, and a reddish bark would take them.
            body = stump.copy()
            B.foot_leaves(ImageDraw.Draw(body), random.Random(seed), sp.foot[look], sp.fallen, sp)
            lies = np.asarray(ImageChops.difference(body.convert("RGB"), stump.convert("RGB")).convert("L").point(lambda v: 255 if v else 0)
                              .resize((FW, FH), Image.BOX)) >= 96
            leafy = np.asarray(B.shrink(sp, look, body, shadow, face, (WOOD, WOOD)))
            sprite = np.where(lies[..., None], leafy, sprite)
        out[look] = snow(sprite, small) if look == "winter-snowy" else sprite
    return out


def snow(sprite, face):
    """A cap on the cut face, its near rim left bare, and a line along the roots."""
    a = sprite.copy()
    lit, mid, dull = (B.rgb(B.SNOW[i]) for i in (2, 1, 0))
    solid = a[..., 3] > E.SOLID
    pale = face & solid & (sprite[..., :3] @ E.LUMA > 128)      # not the bark that the face's edge took in
    for x in np.nonzero(pale.any(0))[0]:
        top, low = np.nonzero(pale[:, x])[0][[0, -1]]
        for y in range(top, low):          # over the dark step in the face too
            if solid[y, x]:
                a[y, x] = lit if y < low - 2 else mid
    for y, x in zip(*np.nonzero(face & solid)):
        if y and not solid[y - 1, x]:
            a[y - 1, x] = B.rgb("8d9eae")
    for y in range(FOOT - 9, FOOT - 1):          # the roots
        for x in range(1, FW - 1):
            if solid[y, x] and not solid[y - 1, x]:
                a[y, x] = lit if x < FW // 2 else dull
    return a


def build_sheet(name):
    sheet = Image.new("RGBA", (len(LOOKS) * FW, FH))
    for i, look in enumerate(looks(name).values()):
        sheet.paste(Image.fromarray(look), (i * FW, 0))
    return sheet


def check(out_dir):
    bad = []
    for name in STUMPS:
        path = os.path.join(out_dir, name + ".png")
        if not os.path.exists(path):
            bad.append("%s: missing" % name)
            continue
        a = np.asarray(Image.open(path).convert("RGBA"))
        if a.shape != (FH, len(LOOKS) * FW, 4) or (a != np.asarray(build_sheet(name))).any():
            bad.append("%s: is not what this script paints" % name)
            continue
        for i, look in enumerate(LOOKS):
            f = a[:, i * FW:(i + 1) * FW]
            if not (f[FOOT - 4, FW // 2 - 2:FW // 2 + 2, 3] > E.SOLID).all():
                bad.append("%s %s: is not on the anchor" % (name, look))
            if (f[:, [0, -1], 3] > E.SOLID).any() or (f[0, :, 3] > 0).any():
                bad.append("%s %s: touches the frame's edge" % (name, look))
    for line in bad:
        print("BAD", line)
    print("%d stumps checked, %d problems" % (len(STUMPS), len(bad)))
    return not bad


def main():
    parser = argparse.ArgumentParser(description="Finish the forest's cut stumps from their paintings.")
    parser.add_argument("--out", default=B.OUT_DIR, help="where the sheets go (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of making them")
    parser.add_argument("--import", dest="raw", help="a model's picture, into paintings/")
    parser.add_argument("--name", help="with --import: the stump's name")
    args = parser.parse_args()
    if args.raw:
        if args.name not in STUMPS:
            parser.error("--import needs --name, a stump in STUMPS")
        import_stump(args.raw, args.name)
        return
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name in STUMPS:
        build_sheet(name).save(os.path.join(args.out, name + ".png"), optimize=True)
        print("painted", name)


if __name__ == "__main__":
    main()
