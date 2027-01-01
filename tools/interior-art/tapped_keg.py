"""The tapped keg that stands wherever cider is sold (LLM-1713).

    python tools/interior-art/tapped_keg.py            # writes client/assets/interiors/tapped_keg.png
    python tools/interior-art/tapped_keg.py --check

It is the very keg of the cider mill's rack (cider_mill.py), on a low cradle, with a tap in
its head and a bung on top: the small parts are placed by hand, because the shrink loses
them. Two frames side by side, WIDE x HIGH room px at density 2: with the keg, and the
cradle alone, for when the cider has run out.
"""
import argparse
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import common as C  # noqa: E402
import cider_mill as M  # noqa: E402

OUT = os.path.join(HERE, "..", "..", "client", "assets", "interiors", "tapped_keg.png")
WIDE, HIGH = 18, 20                # room px
KEG_AT = (6, 6)                    # art px
INK = {"k": (38, 22, 12), "L": (206, 160, 96), "l": (168, 118, 64), "M": (146, 98, 52)}
TAP = ("..k..", ".LLL.", "klMlk", ".kMk.", ".kLk.", "..M..", "..k..")
BUNG = ("kLLk", "klMk")


def cradle(room, x, y, w, h):
    """Two notched boards: the far one shows at the sides, the near one across."""
    cx, foot = x + w / 2, y + h - 0.4

    def oak(tone):
        return C.ramp(C.OAK, tone)

    for s in (-1, 1):
        room.poly([(cx + s * 6.4, foot - 5.4), (cx + s * 7.6, foot), (cx + s * 3.2, foot), (cx + s * 2.6, foot - 3.4)], oak(0.3))
    room.poly([(cx - 7.4, foot - 3.5), (cx - 4.4, foot - 3.3), (cx - 2.6, foot - 2.2), (cx + 2.4, foot - 2.1), (cx + 4.6, foot - 3.4),
               (cx + 7.4, foot - 3.6), (cx + 7.8, foot - 0.1), (cx - 7.8, foot)], oak(0.46))
    room.line([(cx - 7.2, foot - 3.3), (cx - 4.5, foot - 3.1)], oak(0.75), 0.5)
    room.line([(cx + 4.7, foot - 3.2), (cx + 7.2, foot - 3.4)], oak(0.75), 0.5)


def _stamp(im, rows, x, y):
    for j, row in enumerate(rows):
        for i, ch in enumerate(row):
            if ch in INK:
                im.putpixel((x + i, y + j), INK[ch] + (255,))


def sheet():
    C.set_density(M.D)
    empty = C.paint_pieces(WIDE, HIGH, [((0, 0, WIDE, HIGH), cradle)], C.PIECE_PALETTE)
    full, (x, y) = empty.copy(), KEG_AT
    full.alpha_composite(M.thing("keg", 23, 26), (x, y))
    near = empty.copy()                                  # the near board passes before the keg
    near.paste((0, 0, 0, 0), (0, 0, near.width, near.height - 5))
    full.alpha_composite(near)
    _stamp(full, TAP, x + 9, y + 15)
    _stamp(full, BUNG, x + 9, y - 1)
    out = Image.new("RGBA", (full.width * 2, full.height))
    out.paste(full, (0, 0))
    out.paste(empty, (full.width, 0))
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    if ap.parse_args().check:
        same = Image.open(OUT).convert("RGBA").tobytes() == sheet().tobytes()
        print("ok" if same else "tapped_keg.png is not what the script paints")
        sys.exit(0 if same else 1)
    sheet().save(OUT, optimize=True)


if __name__ == "__main__":
    main()
