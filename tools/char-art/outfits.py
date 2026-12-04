"""LLM-1067 pilot: every live salem_base outfit (a JSON dump of npc_sprite
rows) built by the rig with its own layers and dyes, as the client stacks
them.

    python tools/char-art/outfits.py ROWS.json OUT.png [anim] [frame]
anim: idle (default) or walk.
"""
import json
import sys

from PIL import Image, ImageDraw, ImageFont

import layers as L
import poses as P
import preview as V
import rig as R

BOX = (36, 16, 92, 94)
FN = dict(L.ORDER)


def build(row, pose):
    """The outfit in pose: behind layers first, then the list in its order."""
    names = [l["sheet"].split("/")[-1][:-4] for l in row["layers"]]
    fig = "curved" if "body_curved" in names else "straight"
    pose = R.as_figure(pose, fig)
    out = Image.new("RGBA", (R.CELL, R.CELL))
    for behind in (True, False):
        for l, n in zip(row["layers"], names):
            if bool(l.get("behind")) != behind:
                continue
            n = n[:-7] if n.endswith("_curved") else n
            out.alpha_composite(V.recolour(FN[n](pose), l.get("ramps", {})))
    R.forget(pose)
    return out


def main(rows, out, anim="idle", frame=0):
    rows = json.load(open(rows, encoding="utf-8"))
    w, h = BOX[2] - BOX[0], BOX[3] - BOX[1]
    cols = 4
    sheet = Image.new("RGBA", (cols * 3 * w, (len(rows) + cols - 1) // cols * (h + 6)), (110, 140, 85, 255))
    labels = []
    for i, row in enumerate(rows):
        x, y = (i % cols) * 3 * w, i // cols * (h + 6)
        for k, f in enumerate(("south", "east", "north")):
            pose = P.idle(f) if anim == "idle" else P.walk(f, frame)
            sheet.alpha_composite(build(row, pose).crop(BOX), (x + k * w, y + 6))
        labels.append((x, y, (row["worn_by"] or row["name"])[:26]))
    s = 3
    sheet = sheet.resize((sheet.width * s, sheet.height * s), Image.NEAREST)
    d = ImageDraw.Draw(sheet)
    font = ImageFont.truetype("arial.ttf", 18)
    for x, y, t in labels:
        d.text((x * s + 8, y * s + 2), t, fill="white", font=font, stroke_width=2, stroke_fill="black")
    sheet.save(out)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], *(sys.argv[3:4] or ["idle"]), *(int(a) for a in sys.argv[4:5]))
