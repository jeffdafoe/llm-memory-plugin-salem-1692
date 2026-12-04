"""LLM-1067: animated review GIFs of rig animations, every facing side by
side, at a review scale.

    python tools/char-art/anim.py OUT.gif [look] [scale]
look: man, crop or woman (pilot.LOOKS order).
"""
import sys

from PIL import Image, ImageOps

import pilot as PL
import poses as P
import preview as V

WALK_MS = 135   # the rig's walk frame time


def walk_gif(out, look="man", scale=4):
    name, outfit, figure = {"man": PL.LOOKS[0], "crop": PL.LOOKS[1], "woman": PL.LOOKS[2]}[look]
    w, h = PL.BOX[2] - PL.BOX[0], PL.BOX[3] - PL.BOX[1]
    cols = {f: [V.character(P.walk(f, i), outfit, figure).crop(PL.BOX) for i in range(6)]
            for f in ("south", "east", "north")}
    cols["west"] = [ImageOps.mirror(c) for c in cols["east"]]
    frames = []
    for i in range(6):
        sheet = Image.new("RGBA", (w * 4, h), PL.BG)
        for k, f in enumerate(("south", "east", "north", "west")):
            sheet.alpha_composite(cols[f][i], (k * w, 0))
        frames.append(sheet.resize((sheet.width * scale, sheet.height * scale), Image.NEAREST).convert("RGB"))
    frames[0].save(out, save_all=True, append_images=frames[1:], duration=WALK_MS, loop=0, disposal=2)


if __name__ == "__main__":
    walk_gif(sys.argv[1], sys.argv[2] if len(sys.argv) > 2 else "man",
             int(sys.argv[3]) if len(sys.argv) > 3 else 4)
