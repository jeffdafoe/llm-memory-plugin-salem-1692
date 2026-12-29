"""Finishes what lies on a closed road to another village (LLM-1629) from large
paintings.

    python tools/landscape-art/road_blockage.py            # client/assets/roads/road-<kind>.png
    python tools/landscape-art/road_blockage.py --check
    python tools/landscape-art/road_blockage.py --sql      # the rows of the migration

An image model painted each one INTO a picture of our own village (paintings/
road-scene), so that it has our scale, our light and our drawing, and then once
more alone on grey. The prompts are in paintings/road-blockage.json. This script
only cuts it out, makes it small and lets its two ends run out raggedly under the
trees. It must not force it onto a palette or blur it: that was tried first, and
a good painting came out as a brown slab.

What runs has a second sheet, road-<kind>-flow.png, with the same layout: which way
the water goes at each pixel, and where there is water at all. The client's
road_flow.gdshader lets it run.

A kind has one painting for a road from north to south and one for a road from
west to east, each also in snow. The three widths are cut from the same one. The
engine knows the assets by their ids (engine/sim/road_blockage.go) and blocks as
many tiles as the road is wide, over DEEP tiles of its length.

Needs Pillow and numpy, the versions named in evergreens.py.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
PAINTINGS = os.path.join(HERE, "paintings")
MIGRATION = os.path.join(HERE, "..", "..", "migrations", "LLM-1629-road-blockage_up.sql")
OUT_DIR = os.path.join(HERE, "..", "..", "client", "assets", "roads")
# Game pixels to one of a painting. What lies over a road from north to south has the scale of
# road-scene, or nearly; from west to east it is smaller, or it would lie along eight tiles
# of the road.
SCALE = {
    ("washout", "ns"): 0.41, ("washout", "we"): 0.27, ("snowdrift", "ns"): 0.35, ("snowdrift", "we"): 0.30,
    ("mire", "ns"): 0.41, ("mire", "we"): 0.27, ("growth", "ns"): 0.41, ("growth", "we"): 0.31,
}
T, DEEP = 32, 3
KINDS = ["washout", "snowdrift", "mire", "growth"]      # as in the engine: the place is part of the id
# The looks of a kind: the state in the catalog, and the painting. The engine takes the one of
# the season by the state's tag (engine/sim/season_art.go).
LOOKS = {
    "washout": [("default", ""), ("winter-snowy", "-snow")],
    "snowdrift": [("default", ""), ("winter-snowy", "")],
    "mire": [("default", ""), ("winter-snowy", "-snow")],
    "growth": [("default", ""), ("autumn", ""), ("winter", "-winter"), ("winter-snowy", "-snow")],
}
# How far it reaches into the wood on each side of the road.
REACH = {"ns": 102, "we": 62}
FRAY = 40
STUMPS = 0.36
STUMP_ID = "16290000-0000-4000-8000-000000000001"
# The middle of the closed place in the painting, by kind and way.
MIDDLE = {
    ("washout", "ns"): (510, 562), ("washout", "we"): (504, 575), ("snowdrift", "ns"): (512, 575), ("snowdrift", "we"): (508, 512),
    ("mire", "ns"): (510, 565), ("mire", "we"): (505, 563), ("growth", "ns"): (512, 600), ("growth", "we"): (515, 512),
}
# Where water runs in a painting, and which way.
WATER = {
    ("washout", "ns"): ((1.0, 0.0), [(0, 535), (120, 525), (230, 490), (330, 480), (430, 450), (560, 435), (640, 470), (720, 500), (830, 520),
        (1024, 530), (1024, 635), (880, 635), (780, 660), (650, 690), (560, 712), (480, 712), (370, 690), (270, 650), (150, 630), (0, 640)]),
    ("washout", "we"): ((0.0, 1.0), [(433, 0), (606, 0), (606, 95), (567, 189), (591, 315), (583, 394), (662, 457), (788, 504), (819, 543), (780, 606),
        (693, 662), (614, 709), (591, 788), (622, 882), (606, 1024), (417, 1024), (425, 882), (425, 756), (386, 709), (299, 670), (236, 606),
        (181, 543), (315, 504), (425, 457), (457, 378), (425, 315), (441, 173), (417, 95)]),
}


def pieces(mask):
    """Every connected piece of a mask: its number for each pixel, and the sizes."""
    number, sizes = np.zeros(mask.shape, int), [0]
    high, wide = mask.shape
    for y, x in zip(*np.nonzero(mask)):
        if number[y, x]:
            continue
        stack, count = [(y, x)], 0
        number[y, x] = len(sizes)
        while stack:
            a, b = stack.pop()
            count += 1
            for c, d in ((a + 1, b), (a - 1, b), (a, b + 1), (a, b - 1)):
                if 0 <= c < high and 0 <= d < wide and mask[c, d] and not number[c, d]:
                    number[c, d] = len(sizes)
                    stack.append((c, d))
        sizes.append(count)
    return number, np.array(sizes)


def cut_out(name):
    """The painting without what is round it: colours, and a mask."""
    page = np.asarray(Image.open(os.path.join(PAINTINGS, name + ".webp")).convert("RGBA")).astype(np.float32)
    rgb, mask = page[..., :3], page[..., 3] > 110
    if mask.all():
        # The model has not always left the ground clear. Then it is one flat grey, and what
        # hangs together with the rim goes.
        rim = np.concatenate([rgb[:8].reshape(-1, 3), rgb[-8:].reshape(-1, 3)])
        flat = np.abs(rgb - np.median(rim, 0)).max(-1) < 17
        number, _ = pieces(flat)
        outside = np.unique(np.concatenate([number[0], number[-1], number[:, 0], number[:, -1]]))
        mask = ~(flat & np.isin(number, outside[outside > 0]))
        mask = np.asarray(Image.fromarray((mask * 255).astype(np.uint8)).filter(ImageFilter.MinFilter(3))) > 0
    return rgb, mask


def in_autumn(rgb):
    """The green of the summer turned to ochre and rust."""
    r, g, b = rgb[..., 0], rgb[..., 1], rgb[..., 2]
    green = np.clip((g - np.maximum(r * 0.92, b)) / 22, 0, 1)[..., None]
    turned = np.stack([g * 0.92 + 12, g * 0.62 + 8, b * 0.62], -1)
    return (rgb * (1 - green) + turned * green).clip(0, 255)


def running(rgb, kind, way):
    """Where in the painting water runs: not on a stone, and not on ice."""
    page = Image.new("L", (rgb.shape[1], rgb.shape[0]))
    if (kind, way) in WATER:
        ImageDraw.Draw(page).polygon(WATER[kind, way][1], fill=255)
    colour, light = rgb.max(-1) - rgb.min(-1), rgb.mean(-1)
    still = ((colour < 44) & (light < 165)) | ((light > 195) & (rgb[..., 2] >= rgb[..., 0] - 8))
    still = Image.fromarray((still * 255).astype(np.uint8)).filter(ImageFilter.MinFilter(3)).filter(ImageFilter.MaxFilter(11))
    return (np.asarray(page) > 0) & ~(np.asarray(still) > 0)


def smaller(a, size):
    return np.asarray(Image.fromarray(a.astype(np.float32)).resize(size, Image.BOX))


def frame(rgb, mask, water, kind, way, width):
    """One piece at game size, where in it the middle of the closed place is, and its flow."""
    long = width * T + 2 * REACH[way]
    size = (round(mask.shape[1] * SCALE[kind, way]), round(mask.shape[0] * SCALE[kind, way]))
    cover = smaller(mask, size)
    out = np.stack([smaller(rgb[..., i] * mask, size) / np.maximum(cover, 1e-3) for i in range(3)], -1).clip(0, 255)
    wet = smaller(water, size) > 0.5
    mx, my = (round(v * SCALE[kind, way]) for v in MIDDLE[kind, way])
    # Bare twigs are thinner than a pixel, and half a pixel of one still has to show.
    solid = cover > (0.3 if kind == "growth" else 0.5)
    if way == "we":     # the same work on its side
        out, solid, wet, mx, my = out.transpose(1, 0, 2), solid.T, wet.T, my, mx
    left = mx - long // 2
    out, solid, wet = (a[:, left:left + long] for a in (out, solid, wet))
    rows = np.nonzero(solid.any(1))[0]
    top, bottom = rows.min(), rows.max() + 1
    out, solid, wet, my = out[top:bottom], solid[top:bottom], wet[top:bottom], my - top
    high, wide = solid.shape
    dice = np.random.RandomState(3).rand(high // 9 + 2, wide // 9 + 2).astype(np.float32)
    dice = np.asarray(Image.fromarray(dice).resize((wide, high), Image.BICUBIC))
    end = np.minimum(np.arange(wide), np.arange(wide)[::-1]) / FRAY
    aside = np.abs(np.arange(high) - my)[:, None] / (high / 2)
    solid = solid & (end + (dice - 0.5) * 0.7 - 0.8 * aside * np.clip(1 - end, 0, 1) > 0.32)
    number, sizes = pieces(solid)
    solid = np.isin(number, np.nonzero(sizes > 12)[0]) & solid      # no crumbs in the leaves
    art = np.dstack([out, solid * 255.0]).round().astype(np.uint8)
    art[~solid] = 0
    at = (long // 2, my)
    if way == "we":
        art, wet, at = art.transpose(1, 0, 2), wet.T, at[::-1]
    flow = np.zeros(art.shape[:2] + (3,), np.uint8)
    flow[..., :2] = 128
    if (kind, way) in WATER:
        flow[wet & (art[..., 3] > 0)] = [round(127.5 + 127.5 * v) for v in WATER[kind, way][0]] + [255]
    return Image.fromarray(art, "RGBA"), at, Image.fromarray(flow, "RGB")


def same_size(cuts):
    """The looks of one asset in frames of one size, with their middle at one place: the
    catalog has one anchor for all of them. A cut is (picture, middle, flow)."""
    left, top = max(at[0] for _, at, _ in cuts), max(at[1] for _, at, _ in cuts)
    wide = left + max(art.width - at[0] for art, at, _ in cuts)
    high = top + max(art.height - at[1] for art, at, _ in cuts)
    out = []
    for art, at, flow in cuts:
        page, stream = Image.new("RGBA", (wide, high)), Image.new("RGB", (wide, high), (128, 128, 0))
        page.paste(art, (left - at[0], top - at[1]))
        stream.paste(flow, (left - at[0], top - at[1]))
        out.append((page, (left, top), stream))
    return out


def build(kind):
    """The sheet of a kind, the sheet of its flow or None, and for each frame
    (way, width, look, x, y, w, h, middle x, middle y)."""
    placed, y = [], 0
    for way in ("ns", "we"):
        cuts = {}
        for look, suffix in LOOKS[kind]:
            rgb, mask = cut_out("road-%s-%s%s" % (kind, way, suffix))
            water = running(rgb, kind, way)
            if kind == "growth" and look in ("default", "autumn"):
                rgb = (rgb * [1.12, 1.24, 1.05]).clip(0, 255)   # as light as our own trees
            if look == "autumn":
                rgb = in_autumn(rgb)
            for width in (3, 2, 1):
                cuts.setdefault(width, []).append(frame(rgb, mask, water, kind, way, width))
        cuts = {width: same_size(c) for width, c in cuts.items()}
        for n, (look, _) in enumerate(LOOKS[kind]):
            x = 0
            for width in (3, 2, 1):
                art, at, flow = cuts[width][n]
                placed.append((way, width, look, x, y, art, at, flow))
                x += art.width + 2
            y += max(c[n][0].height for c in cuts.values()) + 2
    sheet = Image.new("RGBA", (max(p[3] + p[5].width for p in placed), y - 2))
    stream = Image.new("RGB", sheet.size, (128, 128, 0)) if (kind, "ns") in WATER else None
    for _, _, _, px, py, art, _, flow in placed:
        sheet.paste(art, (px, py))
        if stream:
            stream.paste(flow, (px, py))
    return sheet, stream, [(p[0], p[1], p[2], p[3], p[4], p[5].width, p[5].height) + p[6] for p in placed]


def stumps():
    """What stays of the growth: two of the six groups of the painting, side by side, and for
    each (x, y, w, h, middle x, foot y)."""
    rgb, mask = cut_out("road-stumps")
    arts = []
    for left, top in ((0, 0), (683, 512)):
        part = mask[top:top + 512, left:left + 341]
        ys, xs = np.nonzero(part)
        box = (slice(top + ys.min(), top + ys.max() + 1), slice(left + xs.min(), left + xs.max() + 1))
        size = (round((xs.max() - xs.min() + 1) * STUMPS), round((ys.max() - ys.min() + 1) * STUMPS))
        cover = smaller(mask[box], size)
        out = np.stack([smaller(rgb[box][..., i] * mask[box], size) / np.maximum(cover, 1e-3) for i in range(3)], -1).clip(0, 255)
        art = np.dstack([out, (cover > 0.45) * 255.0]).round().astype(np.uint8)
        art[cover <= 0.45] = 0
        arts.append(Image.fromarray(art, "RGBA"))
    nothing = Image.new("RGB", (1, 1))
    arts = same_size([(a, (a.width // 2, round(a.height * 0.8)), nothing) for a in arts])
    wide, high = arts[0][0].size
    sheet = Image.new("RGBA", (2 * wide + 2, high))
    for n, (art, _, _) in enumerate(arts):
        sheet.paste(art, (n * (wide + 2), 0))
    return sheet, [(n * (wide + 2), 0, wide, high) + arts[n][1] for n in range(2)]


def asset_id(kind, way, width):
    return "16290000-0000-4000-8000-000000000%d%d%d" % (KINDS.index(kind) + 1, 1 if way == "ns" else 2, width)


def main():
    parser = argparse.ArgumentParser(description="Finish what lies on a closed road.")
    parser.add_argument("--out", default=OUT_DIR)
    parser.add_argument("--check", action="store_true", help="compare the sheets with a fresh paint")
    parser.add_argument("--sql", action="store_true", help="print the rows of the migration")
    args = parser.parse_args()
    wrong = []
    for kind in KINDS + ["stumps"]:
        if kind == "stumps":
            sheet, frames = stumps()
            stream = None
        else:
            sheet, stream, frames = build(kind)
        path = os.path.join(args.out, "road-%s.png" % kind)
        files = [(path, sheet)] + ([(path[:-4] + "-flow.png", stream)] if stream else [])
        rows = []
        for f in frames:
            who = (STUMP_ID, "default" if f[0] == 0 else "second") if kind == "stumps" else (asset_id(kind, f[0], f[1]), f[2])
            rows.append("('%s', '%s', '%s', %d, %d, %d, %d, %d, %d)" % (who + (kind,) + f[-6:]))
        if args.sql:
            print(",\n".join(rows) + ",")
        elif args.check:
            wrong += [p + " is not a fresh paint" for p, fresh in files if not np.array_equal(np.asarray(Image.open(p).convert(fresh.mode)), np.asarray(fresh))]
            with open(MIGRATION, encoding="utf-8") as f:
                written = f.read()
            wrong += ["the migration has not the row " + row for row in rows if row not in written]
        else:
            os.makedirs(args.out, exist_ok=True)
            for p, fresh in files:
                fresh.save(p, optimize=True)
                print(p, fresh.size)
    if wrong:
        sys.exit("\n".join(wrong))


if __name__ == "__main__":
    main()
