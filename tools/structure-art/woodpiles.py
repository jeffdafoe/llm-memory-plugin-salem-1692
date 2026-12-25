"""The woodpiles beside the houses of those who buy firewood (LLM-1529): three
kinds, each at its own angle, each full, nearly empty and empty.

    python tools/structure-art/woodpiles.py
    python tools/structure-art/woodpiles.py --out DIR   # elsewhere
    python tools/structure-art/woodpiles.py --check     # a fresh paint, the frames' edges, the migration's numbers

The paintings are by the image model (paintings/woodpiles.json has the prompts; Jeff
allowed it on 2026-12-25). This script shrinks them as the sawmill's stacks and draws
the thin saw of the third by hand, because it falls apart when it is shrunk.

Writes client/assets/structures/woodpile-{axe,basket,saw}.png, three frames each.
"""

import argparse
import os
import sys

from PIL import Image, ImageDraw

import sawmill as S

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = S.OUT
MIGRATION = os.path.join(HERE, "..", "..", "migrations", "LLM-1529-woodpiles_up.sql")

WIDE = {"axe": 92, "basket": 88, "saw": 94}
ANCHORS = {"axe": (42, 52), "basket": (50, 56), "saw": (46, 40)}        # the middle of its front tiles
STOCK = ("", "-low", "-empty")


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "woodpile-%s.webp" % name)).convert("RGBA")


# The bucksaw leaning on the right end, frame px: what the shrunk one covered, and the
# lines of the new one: its two arms, the bar between them, the cord, the blade.
SAW_BOX = (83, 10, 97, 41)
WOOD, WOOD_LIT, CORD, STEEL = (84, 56, 38, 255), (126, 88, 56, 255), (150, 132, 96, 255), (176, 180, 184, 255)


def bucksaw(frame):
    d = ImageDraw.Draw(frame)
    d.line((84, 16, 87, 37), fill=STEEL, width=1)          # the blade
    d.line((85, 14, 93, 11), fill=WOOD, width=1)           # the arms, from the blade's ends
    d.line((85, 13, 93, 10), fill=WOOD_LIT, width=1)
    d.line((87, 38, 95, 34), fill=WOOD, width=1)
    d.line((87, 37, 95, 33), fill=WOOD_LIT, width=1)
    d.line((89, 12, 91, 35), fill=WOOD, width=1)           # the bar
    d.line((90, 12, 92, 35), fill=WOOD_LIT, width=1)
    d.line((93, 11, 95, 33), fill=CORD, width=1)           # the cord


def pile(kind, stock):
    full, raw = painting(kind), painting(kind + stock)
    if kind != "saw":
        return S.lying(full, raw, WIDE[kind])
    # Without the painted saw: everything right of the last stake.
    box = full.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox()
    k = (box[2] - box[0]) / WIDE[kind]
    gone = (round(box[0] + (SAW_BOX[0] - 1.5) * k), round(box[1] + (SAW_BOX[1] - 2) * k), raw.width, round(box[1] + (SAW_BOX[3]) * k))
    raw = raw.copy()
    raw.paste((0, 0, 0, 0), gone)
    frame = S.lying(full, raw, WIDE[kind])
    bucksaw(frame)
    return frame


def paint():
    return {"woodpile-%s.png" % k: S.C.grid([pile(k, s) for s in STOCK], len(STOCK)) for k in WIDE}


def problems(sheets, out):
    bad = []
    with open(MIGRATION, encoding="utf-8") as f:
        sql = f.read()
    for name, sheet in sheets.items():
        path = os.path.join(out, name)
        if not os.path.exists(path) or Image.open(path).convert("RGBA").tobytes() != sheet.tobytes():
            bad.append("%s is not what the script paints" % name)
        w, h = sheet.width // len(STOCK), sheet.height
        for x in range(0, sheet.width, w):
            a = sheet.crop((x, 0, x + w, h)).getchannel("A")
            inner = a.crop((1, 1, w - 1, h - 1))
            edge = a.copy()
            edge.paste(0, (1, 1, w - 1, h - 1))
            if edge.getbbox() or not inner.getbbox():
                bad.append("%s: the frame at %d is cut off at its edge, or bare" % (name, x))
        row = "'%s', %d, %d, %d, %d)" % (name[:-4], *ANCHORS[name[9:-4]], w, h)
        if row not in sql:
            bad.append("the migration has no row ending %s" % row)
    return bad


def main():
    parser = argparse.ArgumentParser(description="Paint salem's household woodpiles.")
    parser.add_argument("--out", default=OUT)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    sheets = paint()
    if args.check:
        bad = problems(sheets, args.out)
        print("\n".join(bad) if bad else "ok: %d sheets" % len(sheets))
        sys.exit(1 if bad else 0)
    os.makedirs(args.out, exist_ok=True)
    for name, sheet in sheets.items():
        sheet.save(os.path.join(args.out, name))
        print(name, sheet.size)


if __name__ == "__main__":
    main()
