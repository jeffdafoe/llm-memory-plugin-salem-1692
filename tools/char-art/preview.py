"""Review renders for the character rig (LLM-966): every layer painted in its
placeholder ramps, recoloured with real ramps from farmer_palettes.gd as the
game's palette-swap shader does, stacked, and laid out at game zoom.

    python tools/char-art/preview.py OUTDIR
"""
import json
import os
import re
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import layers as L   # noqa: E402
import poses as P    # noqa: E402
import rig as R      # noqa: E402

PALETTES = os.path.join(HERE, "..", "..", "client", "scripts", "farmer_palettes.gd")


def load_ramps():
    src = open(PALETTES, encoding="utf-8").read()
    body = src[src.index("const RAMPS := {") + len("const RAMPS := "):]
    depth, end = 0, 0
    for i, ch in enumerate(body):
        depth += ch == "{"
        depth -= ch == "}"
        if depth == 0:
            end = i + 1
            break
    text = re.sub(r",\s*([\]}])", r"\1", body[:end])
    return json.loads(text)


RAMPS = load_ramps()


def recolour(im, dyes):
    """dyes: {slot: ramp index}. Swap each placeholder colour for the
    chosen ramp's colour at the same position, as farmer_palette_swap does."""
    table = {}
    for slot, idx in dyes.items():
        family = "c3" if slot == "c3b" else slot
        for a, b in zip(R.SLOTS[slot], RAMPS[family][idx]):
            table[a] = R.hexrgb(b)
    out = im.copy()
    px = out.load()
    for y in range(out.height):
        for x in range(out.width):
            c = px[x, y]
            if c[3] and c[:3] in table:
                px[x, y] = table[c[:3]] + (c[3],)
    return out


# A plain 1692 man: undyed linen shirt, brown waistcoat and breeches,
# blue-grey stockings, dark brown shoes, brown hair (ramp indexes from
# farmer_palettes.gd). The waistcoat a mid brown and the breeches a dark one,
# so the two read apart; the shoes darker than the stockings, so the foot
# does not merge with the shin into a grey boot in the side view.
OUTFIT = {"body": {"skin": 1}, "stockings": {"c3": 2}, "shoes": {"c4": 37}, "breeches": {"c3": 33},
          "shirt": {"c4": 25}, "waistcoat": {"c3": 29}, "hair": {"hair": 37}}


# A plain 1692 woman: linen shirt, slate petticoat, brown bodice (the
# waistcoat until the bodice is painted), blue-grey stockings, dark shoes.
WOMAN = {"body": {"skin": 1}, "stockings": {"c3": 2}, "shoes": {"c4": 37}, "shirt": {"c4": 25},
         "skirt": {"c3": 3}, "waistcoat": {"c3": 33}, "hair": {"hair": 31}}


def character(pose, outfit=OUTFIT, figure=None):
    import tools as T
    if figure is not None:
        pose = R.as_figure(pose, figure)
    out = Image.new("RGBA", (R.CELL, R.CELL))
    tool = T.layer(pose)
    if tool is not None:
        tool = recolour(tool, T.RAMPS[pose.extra["tool"]])
    if tool is not None and pose.extra.get("tool_behind"):
        out.alpha_composite(tool)
    for name, fn in L.ORDER:
        if name in outfit:
            out.alpha_composite(recolour(fn(pose), outfit[name]))
    if tool is not None and not pose.extra.get("tool_behind"):
        out.alpha_composite(tool)
    R.forget(pose)
    return out


def sheet(rows):
    w = max(len(r) for r in rows)
    out = Image.new("RGBA", (R.CELL * w, R.CELL * len(rows)), (70, 110, 60, 255))
    for y, row in enumerate(rows):
        for x, im in enumerate(row):
            out.alpha_composite(im, (x * R.CELL, y * R.CELL))
    return out


if __name__ == "__main__":
    out = sys.argv[1] if len(sys.argv) > 1 else "."
    rows = []
    for facing in ("south", "north", "east"):
        rows.append([character(P.idle(facing))] + [character(P.walk(facing, f)) for f in range(6)])
    s = sheet(rows)
    s.resize((s.width * 2, s.height * 2), Image.NEAREST).save(os.path.join(out, "rig_walk.png"))
    print("ok")
