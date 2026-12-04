"""LLM-1067 pilot review sheet: each approved look built by the rig with the
hand-pixelled head pieces, in idle and the six walk frames, south, east and
north, beside the approved target drawn straight from target/views.py.

    python tools/char-art/pilot.py OUT.png
"""
import os
import sys

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(HERE, "target"))

import poses as P      # noqa: E402
import preview as V    # noqa: E402
import palette as TP   # noqa: E402
import views as TV     # noqa: E402

MAN = dict(V.OUTFIT)
CROP = {k: v for k, v in V.OUTFIT.items() if k != "hair"}
CROP["hair_cropped"] = {"hair": 37}
WOMAN = {"body": {"skin": 1}, "stockings": {"c3": 2}, "shoes": {"c4": 37}, "shirt": {"c4": 25},
         "skirt": {"c3": 3}, "apron": {"c4": 25}, "bodice": {"c3": 33}, "hair_bound": {"hair": 36},
         "coif": {"c4": 25}}

LOOKS = [("MAN", MAN, None), ("MAN_CROP", CROP, None), ("WOMAN", WOMAN, "curved")]
BOX = (40, 20, 88, 92)      # the figure's part of a 128 px cell
BG = (110, 140, 85, 255)


def target(look, facing):
    rows = getattr(TV, f"{look}_{facing.upper()}")
    im = Image.new("RGBA", (128, 128))
    px = im.load()
    for y, r in enumerate(rows):
        for x, ch in enumerate(r):
            if ch != ".":
                px[48 + x, 26 + y] = tuple(int(TP.PAL[ch][i:i + 2], 16) for i in (0, 2, 4)) + (255,)
    return im


def row(look, outfit, figure, facing):
    cells = [target(look, facing), V.character(P.idle(facing), outfit, figure)]
    cells += [V.character(P.walk(facing, f), outfit, figure) for f in range(6)]
    return [c.crop(BOX) for c in cells]


def main(out):
    w, h = BOX[2] - BOX[0], BOX[3] - BOX[1]
    rows = [row(look, outfit, fig, f) for look, outfit, fig in LOOKS for f in ("south", "east", "north")]
    sheet = Image.new("RGBA", (w * 9, h * len(rows)), BG)
    for y, cells in enumerate(rows):
        for x, c in enumerate(cells):
            sheet.alpha_composite(c, ((x + (1 if x else 0)) * w, y * h))
    sheet = sheet.resize((sheet.width * 4, sheet.height * 4), Image.NEAREST)
    d = ImageDraw.Draw(sheet)
    for x, label in ((0, "target"), (2, "rig: idle"), (3, "walk 0-5")):
        d.text((x * w * 4 + 6, 4), label, fill=(255, 255, 255, 255))
    sheet.save(out)


if __name__ == "__main__":
    main(sys.argv[1])
