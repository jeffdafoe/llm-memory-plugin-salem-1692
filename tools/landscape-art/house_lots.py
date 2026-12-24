"""Paints the survey stakes of the house lots (LLM-1556): "a stake and stones", the
way New England deeds of the time name the corner of a lot.

    python tools/landscape-art/house_lots.py           # the sheet
    python tools/landscape-art/house_lots.py --check   # a fresh paint, the edges, the migration's rows
    python tools/landscape-art/house_lots.py --sql     # the migration's catalog rows

Writes client/assets/house-lots/survey-stakes.png, one column a piece and one row
a look, shown at render_scale 1. The Survey Post stands at a lot's corner by the
lane and is the lot itself; three Survey Stakes are its other corners. A frame is
no larger than its piece needs, since the hover label (object_tooltip.gd) answers
for the whole frame.
"""

import argparse
import math
import os
import random
import re
import sys

from PIL import Image, ImageDraw

import build as B
import fences as F
import burying_ground as G

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "house-lots")
SS = G.SS
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1556-house-lots_up.sql")
FRAME = (60, 64)                    # a column of the sheet, and the post's frame
FOOT = (24, 54)
STAKE_TOP = 15                      # a stake's frame leaves out this much air above it
LOOKS = ("default", "autumn", "winter-clean", "winter-snowy")
LINEN = ["6d6455", "a1957f", "d6ccb4", "f3ecda"]

# name -> (height, width, lean as a share of the height, seed, stones)
PIECES = {
    "Survey Post": (46, 8.0, 0.03, 11, 7),
    "Survey Stake 1": (32, 5.4, 0.15, 23, 5),
    "Survey Stake 2": (29, 5.4, -0.13, 37, 6),
    "Survey Stake 3": (34, 5.0, 0.03, 52, 4),
}


def edge(rnd, x, y0, y1, top_shift, wide):
    """One long side of a hewn stake, not ruled: it steps in and out a little."""
    n = 7
    out = []
    for i in range(n + 1):
        t = i / n
        out.append((x + top_shift * t + (rnd.uniform(-0.5, 0.5) if 0 < i < n else 0) * wide * 0.12, y0 + (y1 - y0) * t))
    return out


def paint_stake(d, h, w, lean, seed):
    rnd = random.Random(seed)
    fx, fy = FOOT
    s = lambda pts: [(x * SS, y * SS) for x, y in pts]
    top = fy - h
    dx = lean * h
    left = edge(rnd, fx - w / 2, fy, top + 1.5, dx, w)
    mid = edge(rnd, fx + w * 0.16, fy, top + 0.6, dx, w)
    right = edge(rnd, fx + w / 2, fy, top + 2.2, dx, w)
    d.polygon(s(left + mid[::-1]), fill=B.ramp(F.WOOD, 0.72))
    d.polygon(s(mid + right[::-1]), fill=B.ramp(F.WOOD, 0.36))
    for _ in range(5):                                   # the grain, and one long check
        t0, k = rnd.uniform(0.05, 0.7), rnd.uniform(-0.38, 0.1)
        t1 = min(0.95, t0 + rnd.uniform(0.12, 0.3))
        d.line(s([(fx + k * w + dx * t0, fy - h * t0), (fx + k * w + dx * t1, fy - h * t1)]), fill=B.ramp(F.WOOD, 0.45), width=int(0.7 * SS))
    # The cut top, sloped by the axe.
    tx = fx + dx
    d.polygon(s([(tx - w / 2, top + 1.5), (tx - w * 0.1, top - 1.6), (tx + w / 2, top + 0.2), (tx + w / 2, top + 2.2), (tx + w * 0.16, top + 1.8)]), fill=B.ramp(F.CUT, 0.75))
    # A strip of linen tied on, so that it can be found in long grass.
    t = (0.76, 0.7, 0.8, 0.73)[seed % 4]
    x, y = fx + dx * t, fy - h * t
    band = w * 0.66
    wrap = lambda up, down: [(x - band, y - up + 0.7), (x + band, y - up), (x + band, y + down - 0.7), (x - band, y + down)]
    d.polygon(s(wrap(3.6, 3.0)), fill=B.rgb(LINEN[0]))                  # its dark edge on the wood
    d.polygon(s(wrap(3.0, 2.4)), fill=B.rgb(LINEN[2]))
    d.polygon(s([(x + band * 0.35, y - 2.8), (x + band, y - 3.0), (x + band, y + 1.7), (x + band * 0.35, y + 2.0)]), fill=B.rgb(LINEN[1]))
    d.polygon(s([(x - band, y - 2.3), (x + band * 0.2, y - 2.7), (x + band * 0.2, y - 0.8), (x - band, y - 0.4)]), fill=B.rgb(LINEN[3]))
    # Two tails off the knot, lifted a little by the wind; no two alike.
    far, fall = rnd.uniform(7.0, 10.5), rnd.uniform(2.5, 7.0)
    kx, ky = x + band - 1, y - 0.6
    d.polygon(s([(kx, ky + 1.6), (kx + 3.6, ky + 5.0 + fall * 0.4), (kx + 4.6, ky + 11.0), (kx + 0.8, ky + 9.0), (kx - 1.6, ky + 2.6)]), fill=B.rgb(LINEN[1]))
    d.polygon(s([(kx, ky - 1.8), (kx + far * 0.6, ky + fall * 0.3), (kx + far, ky + fall), (kx + far * 0.62, ky + fall + 1.6), (kx - 0.4, ky + 2.0)]), fill=B.rgb(LINEN[2]))
    d.polygon(s([(kx, ky - 1.8), (kx + far * 0.6, ky + fall * 0.3), (kx + far, ky + fall), (kx + far * 0.5, ky + fall * 0.5 + 0.4)]), fill=B.rgb(LINEN[3]))


def paint_heap(d, w, seed, count):
    rnd = random.Random(seed + 400)
    fx, fy = FOOT
    reach = w * 0.5 + 6.0
    spots = [(-1.0, 0.4), (1.0, 0.2), (-0.35, 1.0), (0.5, 1.05), (0.02, 1.7), (-1.55, 1.2), (1.5, 1.3)][:count]
    for i, (kx, ky) in enumerate(sorted(spots, key=lambda p: p[1])):
        size = rnd.uniform(7.5, 12.0) * (0.8 if abs(kx) > 1.2 else 1)
        G.lump(d, rnd, fx + (kx + rnd.uniform(-0.18, 0.18)) * reach * 0.76, fy - 2.4 + ky * 3.0, size, size * 0.72, rnd.uniform(0.54, 0.8))


def build_markers():
    fw, fh = FRAME
    fx, fy = FOOT
    sheet = Image.new("RGBA", (fw * len(PIECES), fh * len(LOOKS)), (0, 0, 0, 0))
    wood_pal = F.WOOD + F.CUT + LINEN
    stone_pal = G.FIELD + G.MOSS + G.LICHEN
    for col, (name, (h, w, lean, seed, stones)) in enumerate(PIECES.items()):
        lay = Image.new("RGBA", (fw * SS, fh * SS), (0, 0, 0, 0))
        paint_stake(ImageDraw.Draw(lay), h, w, lean, seed)
        stake = G.snap(lay.resize(FRAME, Image.BOX), wood_pal, 0.42, 0.5)
        lay = Image.new("RGBA", (fw * SS, fh * SS), (0, 0, 0, 0))
        paint_heap(ImageDraw.Draw(lay), w, seed, stones)
        heap = G.snap(lay.resize(FRAME, Image.BOX), stone_pal, 0.3, 0.6)
        tip = (fx + lean * h + h * 0.5, fy + h * 0.12)
        cast = G.shade(stake, [G.oval(fx + 2, fy + 2.5, w * 0.5 + 9, 3.6),
                               [(fx - w / 2, fy), (fx + w / 2, fy - 1), (tip[0] + w * 0.45, tip[1] - 1), (tip[0] - w * 0.4, tip[1] + 1)]])
        for row, look in enumerate(LOOKS):
            f = cast.copy()
            snowy = look == "winter-snowy"
            f.alpha_composite(G.snow_on(stake, 2, seed) if snowy else stake)
            f.alpha_composite(G.snow_on(heap, 2, seed + 1) if snowy else heap)
            f.alpha_composite(G.foot_grass(FRAME, (fx, fy + 4), w * 0.5 + 6, look, seed))
            sheet.paste(f, (col * fw, row * fh))
    return sheet


def pieces():
    """name -> (frame y in its row, w, h, foot y in the frame): what the migration says."""
    fw, fh = FRAME
    return {n: (0, fw, fh, FOOT[1]) if n == "Survey Post" else (STAKE_TOP, fw, fh - STAKE_TOP, FOOT[1] - STAKE_TOP) for n in PIECES}


def sql_rows():
    rows = []
    for col, (name, (top, w, h, foot)) in enumerate(pieces().items()):
        for row, look in enumerate(LOOKS):
            rows.append("('%s', '%s', %d, %d, %d, %d, %d, %d)" % (name, look, col * w, row * FRAME[1] + top, w, h, FOOT[0], foot))
    return rows


def check(out):
    ok = True
    have, want = Image.open(os.path.join(out, "survey-stakes.png")).convert("RGBA"), build_markers()
    if have.size != want.size or have.tobytes() != want.tobytes():
        print("survey-stakes.png is not what this script paints now")
        ok = False
    for col, (name, (top, w, h, _)) in enumerate(pieces().items()):
        for row, look in enumerate(LOOKS):
            box = want.crop((col * w, row * FRAME[1], (col + 1) * w, (row + 1) * FRAME[1])).getbbox()
            if box is None or box[0] < 1 or box[1] < top + 1 or box[2] > w - 1 or box[3] > FRAME[1] - 1:
                print("%s %s: art on its frame's edge, or none: %s" % (name, look, box))
                ok = False
    with open(MIGRATION, encoding="utf-8") as f:
        sql = re.sub(r"\s+", " ", f.read())
    for r in sql_rows():
        if r not in sql:
            print("not in the migration:", r)
            ok = False
    print("house lots: %s" % ("ok" if ok else "FAILED"))
    return ok


def main():
    parser = argparse.ArgumentParser(description="Make the survey stakes of salem's house lots.")
    parser.add_argument("--out", default=OUT_DIR, help="where the sheet goes (default client/assets/house-lots)")
    parser.add_argument("--check", action="store_true", help="check the sheet instead of making it")
    parser.add_argument("--sql", action="store_true", help="print the migration's catalog rows")
    args = parser.parse_args()
    if args.sql:
        print(",\n".join(sql_rows()))
        return
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    build_markers().save(os.path.join(args.out, "survey-stakes.png"))


if __name__ == "__main__":
    main()
