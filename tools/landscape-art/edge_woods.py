"""Makes the sheets of the thick woods round the village (LLM-1564) from the
forest trees' own sheets.

    python tools/landscape-art/edge_woods.py            # client/assets/trees/edge-woods-<look>.png
    python tools/landscape-art/edge_woods.py --out DIR
    python tools/landscape-art/edge_woods.py --check

Hundreds of trees stand in those woods, so they are still pictures from one sheet
a look, and all looks have the same frames: a season changes the sheet and no
tree moves. Every full tree is there in three sizes: its own, and "@m" and "@s",
shrunk, for the rows south of the village (client/scripts/village_edge.gd). The
frames go to client/scripts/village_edge_sheet.gd, which this script writes.

Summer and autumn are the trees' own pictures. Winter and snow are painted anew
from them, because a whole wood of the single trees' looks is too loud: the
evergreens duller and with soft clumps of snow, the bare crowns with a soft mass
behind the branches in place of a thousand specks. Saplings that have lost their
leaves are left out.

Run it again after a change of the forest trees' sheets. Needs Pillow and numpy,
the versions named in evergreens.py.
"""

import argparse
import io
import os
import sys

import numpy as np
from PIL import Image, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
CLIENT = os.path.join(HERE, "..", "..", "client")
TREES = os.path.join(CLIENT, "assets", "trees")
FRAMES_GD = os.path.join(CLIENT, "scripts", "village_edge_sheet.gd")

WIDTH = 1024
EVERGREENS = {"white-pine": (144, 256), "hemlock": (144, 208)}
LEAFY = {"red-oak": (144, 152), "white-ash": (112, 144), "sugar-maple": (112, 128),
         "american-chestnut": (136, 144), "paper-birch": (96, 144)}
LOOKS = ["summer", "autumn", "winter", "snowy"]
# The smaller sizes. A pine is so tall that it takes this much off as well.
SIZES = {"m": 0.82, "s": 0.68}
PINE = 0.76

# Colours from dark to light, each with the lightness it stands for.
PINE_NEEDLES = [(0, (24, 36, 34)), (.45, (48, 70, 60)), (.75, (76, 100, 82)), (1, (108, 130, 106))]
NEEDLES = [(0, (26, 36, 32)), (.45, (52, 70, 54)), (.75, (80, 98, 72)), (1, (110, 126, 94))]
TRUNK = [(0, (38, 33, 34)), (1, (104, 92, 86))]
TWIGS = [(0, (44, 39, 36)), (.6, (86, 77, 69)), (1, (126, 115, 102))]
BIRCH_TWIGS = [(0, (62, 58, 64)), (.6, (150, 146, 146)), (1, (214, 212, 208))]
SNOW = [(0, (126, 146, 170)), (.5, (188, 203, 221)), (1, (238, 243, 249))]
SNOW_SHADOW = (40, 52, 70)


def pictures():
    """name -> (sheet, frame width, frame height) of every tree at its own size."""
    out = {}
    for kinds in (EVERGREENS, LEAFY):
        for kind, (w, h) in kinds.items():
            for n in (1, 2, 3):
                out["%s-%d" % (kind, n)] = (w, h)
            out["young-%s-1" % kind] = (88, 120 if kinds is EVERGREENS else 104)
            out["sapling-%s-1" % kind] = (56, 60)
    return out


def is_evergreen(name):
    return any(kind in name for kind in EVERGREENS)


def is_full(name):
    return not name.startswith(("young", "sapling"))


def cut(name, column, row, w, h):
    sheet = Image.open(os.path.join(TREES, name + ".png")).convert("RGBA")
    return sheet.crop((column * w, row * h, (column + 1) * w, (row + 1) * h))


def blur(a, radius):
    im = Image.fromarray((np.clip(a, 0, 1) * 255).astype(np.uint8))
    return np.asarray(im.filter(ImageFilter.GaussianBlur(radius))).astype(float) / 255


def ramp(v, stops):
    at = [s[0] for s in stops]
    return np.stack([np.interp(v, at, [s[1][i] / 255 for s in stops]) for i in range(3)], -1)


def colour(rgb):
    return np.array(rgb) / 255


def parts(picture):
    """The picture's colours, its alpha, where it is solid (not its thrown
    shadow), and how light each pixel is within its own range."""
    a = np.asarray(picture).astype(float) / 255
    c, alpha = a[..., :3], a[..., 3]
    light = c @ np.array([.3, .55, .15])
    solid = alpha > .5
    low, high = np.percentile(light[solid], [3, 97])
    return c, alpha, solid, np.clip((light - low) / (high - low), 0, 1)


def finish(rgb, alpha):
    # A few steps a channel, as in painted pixels.
    out = np.dstack([np.round(rgb * 18) / 18, alpha])
    return Image.fromarray((np.clip(out, 0, 1) * 255).astype(np.uint8))


def winter_evergreen(name, w, h, snow):
    c, alpha, solid, v = parts(cut(name, 0, 0, w, h))
    full_pine = "pine" in name
    out = ramp(v, PINE_NEEDLES if full_pine else NEEDLES)
    if snow:
        # On what the light picks out already, in soft clumps, more of it high up.
        up = np.linspace(1, 0, h)[:, None]
        lit = blur(np.where(solid, v, 0), 1.6) / np.maximum(blur(solid.astype(float), 1.6), .05)
        top = blur((solid & ~np.roll(solid, 1, 0)).astype(float), 1.2)
        cover = (np.clip((lit - .40) * 2.6 + top * .9 + (up - .45) * .35, 0, 1) * solid)[..., None]
        needles = out * .72 + colour((96, 116, 134)) * .28
        out = needles * (1 - cover) + ramp(np.clip(v * .55 + cover[..., 0] * .5, 0, 1), SNOW) * cover
    trunk = (c[..., 0] > c[..., 1] * 1.05) & solid
    out = np.where(trunk[..., None], ramp(v, TRUNK), out)
    out = np.where(solid[..., None], out, colour(SNOW_SHADOW) if snow else c)
    return finish(out, alpha)


def winter_bare(name, w, h, snow):
    # The still looks stand side by side in row 3; 1 is winter-clean.
    c, alpha, solid, v = parts(cut(name, 1, 3, w, h))
    twigs = ramp(v, BIRCH_TWIGS if "birch" in name else TWIGS)
    if snow:
        twigs = twigs * .62 + colour((176, 190, 208)) * .38
    dense = blur(solid.astype(float), 3.2)
    crown = np.clip((dense - .16) * 2.4, 0, 1) * (np.arange(h)[:, None] / h < .72)
    mass = crown * (.62 if snow else .50)
    tone = colour((158, 172, 192) if snow else (92, 86, 79)) * (1.12 - .30 * np.clip(blur(dense, 5) * 1.2, 0, 1)[..., None])
    shadow = colour(SNOW_SHADOW) if snow else c
    out = np.where(solid[..., None], twigs, np.where((alpha > mass)[..., None], shadow, tone))
    if snow:
        thick = blur(solid.astype(float), 1.0) > .62
        cap = solid & ~np.roll(solid, 1, 0) & thick
        out = np.where(cap[..., None], colour((232, 239, 247)), out)
    return finish(out, np.where(solid, 1, np.maximum(mass, alpha)))


def picture(name, look):
    w, h = pictures()[name]
    if look in ("winter", "snowy"):
        if is_evergreen(name):
            return winter_evergreen(name, w, h, look == "snowy")
        if name.startswith("sapling"):
            return Image.new("RGBA", (w, h))
        return winter_bare(name, w, h, look == "snowy")
    # Row 2 of a leafy tree is autumn-leaves. An evergreen has no autumn.
    return cut(name, 0, 2 if look == "autumn" and not is_evergreen(name) else 0, w, h)


def small_size(w, h, name, size):
    share = SIZES[size] * (PINE if "white-pine" in name else 1)
    return round(w * share / 2) * 2, round(h * share / 2) * 2


def shrink(im, size, soft):
    a = np.asarray(im).astype(np.float32)
    a[..., :3] *= a[..., 3:] / 255
    s = np.stack([np.asarray(Image.fromarray(a[..., i]).resize(size, Image.BOX)) for i in range(4)], -1)
    alpha = s[..., 3]
    rgb = Image.fromarray(np.clip(s[..., :3] / np.maximum(alpha[..., None] / 255, 1e-3), 0, 255).astype(np.uint8))
    rgb = rgb.filter(ImageFilter.UnsharpMask(1.0, 90, 0))
    if soft:
        # A bare crown's soft mass keeps its own alpha.
        alpha = np.where(alpha > 205, 255, alpha)
    else:
        # A clean edge, and the thrown shadow as soft as it was.
        alpha = np.where(alpha > 140, 255, np.where(alpha > 30, np.minimum(alpha, 90), 0))
    return Image.fromarray(np.dstack([np.asarray(rgb), alpha.astype(np.uint8)]))


def layout():
    """name -> (x, y, w, h) on the sheet, the tallest first. The same for all looks."""
    sizes = {}
    for name, (w, h) in pictures().items():
        sizes[name] = (w, h)
        if is_full(name):
            for size in SIZES:
                sizes["%s@%s" % (name, size)] = small_size(w, h, name, size)
    frames, x, y, row = {}, 0, 0, 0
    for name, (w, h) in sorted(sizes.items(), key=lambda s: (-s[1][1], s[0])):
        if x + w > WIDTH:
            x, y, row = 0, y + row, 0
        frames[name] = (x, y, w, h)
        x, row = x + w, max(row, h)
    return frames, (WIDTH, y + row)


def sheet(look):
    frames, size = layout()
    out = Image.new("RGBA", size)
    for name in pictures():
        im = picture(name, look)
        out.paste(im, frames[name][:2])
        if is_full(name):
            soft = look in ("winter", "snowy") and not is_evergreen(name)
            for s in SIZES:
                x, y, w, h = frames["%s@%s" % (name, s)]
                out.paste(shrink(im, (w, h), soft), (x, y))
    return out


def frames_gd():
    lines = ["extends RefCounted",
             "## The trees on the sheets edge-woods-<look>.png. Generated by",
             "## tools/landscape-art/edge_woods.py; run that script again, do not edit this file.",
             "", "const FRAMES := {"]
    lines += ['    "%s": Rect2(%d, %d, %d, %d),' % ((name,) + at) for name, at in layout()[0].items()]
    return "\n".join(lines + ["}", ""])


def check():
    bad = []
    if open(FRAMES_GD, encoding="utf-8", newline="").read() != frames_gd():
        bad.append("village_edge_sheet.gd is not what this script writes")
    for look in LOOKS:
        fresh = sheet(look)
        kept = Image.open(os.path.join(TREES, "edge-woods-%s.png" % look)).convert("RGBA")
        if kept.size != fresh.size or not np.array_equal(np.asarray(kept), np.asarray(fresh)):
            bad.append("edge-woods-%s.png is not what this script paints" % look)
        for name, (x, y, w, h) in layout()[0].items():
            empty = fresh.crop((x, y, x + w, y + h)).getbbox() is None
            left_out = look in ("winter", "snowy") and name.startswith("sapling") and not is_evergreen(name)
            if empty != left_out:
                bad.append("%s in %s is %s" % (name, look, "empty" if empty else "not left out"))
    for line in bad:
        print("FAIL", line)
    print("checked %d looks, %d frames, %d failure(s)" % (len(LOOKS), len(layout()[0]), len(bad)))
    return 1 if bad else 0


def main():
    parser = argparse.ArgumentParser(description="Paint the sheets of the woods round the village.")
    parser.add_argument("--out", help="a folder for the sheets (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="compare the kept sheets with fresh ones")
    args = parser.parse_args()
    if args.check:
        sys.exit(check())
    for look in LOOKS:
        path = os.path.join(args.out or TREES, "edge-woods-%s.png" % look)
        data = io.BytesIO()
        sheet(look).save(data, "PNG", optimize=True)
        with open(path, "wb") as f:
            f.write(data.getvalue())
        print("wrote %s, %d KB" % (path, len(data.getvalue()) // 1024))
    if not args.out:
        with open(FRAMES_GD, "w", encoding="utf-8", newline="") as f:
            f.write(frames_gd())


if __name__ == "__main__":
    main()
