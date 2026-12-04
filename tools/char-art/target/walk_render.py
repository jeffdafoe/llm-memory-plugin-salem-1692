"""Render walk.py frames: a static strip and an animated GIF (135 ms).

    python walk_render.py OUTPREFIX [scale]
"""
import sys

from PIL import Image, ImageOps

import palette as TP
import walk as W

MS = 135
BG = (110, 140, 85)


def image(rows):
    im = Image.new("RGBA", (32, 64))
    px = im.load()
    for y, r in enumerate(rows):
        for x, ch in enumerate(r):
            if ch != ".":
                px[x, y] = tuple(int(TP.PAL[ch][i:i + 2], 16) for i in (0, 2, 4)) + (255,)
    return im


def sets():
    return {name: getattr(W, name)() for name in dir(W)
            if name.startswith(("man_", "woman_")) and callable(getattr(W, name))}


def main(prefix, scale=5):
    s = sets()
    names = sorted(s)
    # Strip: one row per set, its six frames.
    strip = Image.new("RGBA", (36 * 6 + 4, 68 * len(names)), BG + (255,))
    for r, n in enumerate(names):
        for i, f in enumerate(s[n]):
            strip.alpha_composite(image(f), (4 + 36 * i, 2 + 68 * r))
    strip.resize((strip.width * scale, strip.height * scale), Image.NEAREST).save(prefix + "_strip.png")
    # GIF: every set side by side (east also as west), all walking.
    cols = []
    for n in names:
        cols.append([image(f) for f in s[n]])
        if n.endswith("east"):
            cols.append([ImageOps.mirror(image(f)) for f in s[n]])
    frames = []
    for i in range(6):
        sheet = Image.new("RGBA", (36 * len(cols) + 4, 68), BG + (255,))
        for c, col in enumerate(cols):
            sheet.alpha_composite(col[i], (4 + 36 * c, 2))
        frames.append(sheet.resize((sheet.width * scale, sheet.height * scale), Image.NEAREST).convert("RGB"))
    frames[0].save(prefix + ".gif", save_all=True, append_images=frames[1:], duration=MS, loop=0)


if __name__ == "__main__":
    main(sys.argv[1], int(sys.argv[2]) if len(sys.argv) > 2 else 5)
