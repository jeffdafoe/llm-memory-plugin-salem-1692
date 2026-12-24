"""The inside of the cider mill (LLM-1561).

    python tools/interior-art/cider_mill.py            # writes client/assets/interiors/cider_*.png
    python tools/interior-art/cider_mill.py --out DIR
    python tools/interior-art/cider_mill.py --check    # a fresh paint, sizes, and the room's entry

The room without furniture and each thing in it were painted large by an image model
(paintings/cider-*.webp, prompts in paintings/cider.json), after a picture of the
furnished room that Jeff approved. This script shrinks them to density 2, snaps them
to the rooms' colours, puts each at its place, and paints what the model cannot:
the window by night, the kegs one by one on their rack, the press at work.

  cider_common.png    the room at night
  cider_daylight.png  the light of the window alone
  cider_pieces.png    the tapping bench, the cask the neighbors sit at, the baskets
  cider_rack.png      the rack with 0 to KEGS kegs on it, a frame each
  cider_press.png     the press through one pressing, PRESS_ROW frames a row

The places are PIECES and ANIMS, in room px; interior_rooms.gd's entry has the same,
and the engine's plan (roomlayout/layouts.json) puts its squares by them.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import common as C  # noqa: E402

sys.path.insert(0, os.path.join(HERE, "..", "structure-art"))
import importlib.util  # noqa: E402

# The barn's own painter has this file's name: its press is the same press.
_spec = importlib.util.spec_from_file_location("cider_mill_outside", os.path.join(HERE, "..", "structure-art", "cider_mill.py"))
OUTSIDE = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(OUTSIDE)

KEY = "019d98b1-5e4d-73fa-9fd3-21b119c37965"
OUT = os.path.join(HERE, "..", "..", "client", "assets", "interiors")
D = 2
SIZE = (160, 128)                  # room px: 10 x 8 squares

# (x, y, w, h), sort line: room px.
PIECES = {
    "bench": ((113, 47, 46, 42), 88),
    "cask": ((18, 78, 21, 32), 109),
    "baskets": ((114, 97, 43, 25), 121),
}
RACK = ((13, 23, 100, 36), 58)
KEGS = 14
PRESS_AT, PRESS_SORT, PRESS_TALL = (78, 98), 98, 112     # the foot of the press
PRESS_ROW, PRESS_EVERY = 12, 2                           # every second frame of the outside's pressing
PANE = (35, 21, 67, 49)                                  # the window's glass on the room sheet, art px
POOL = [(38, 100), (76, 100), (98, 150), (54, 150)]      # its light on the floor

EXTRA = ["9b2f22", "b8402c", "cd5a3a", "6e2119", "8f9a3f", "b99243", "d8b45f", "e6cf86", "8d6a2e", "787c80", "969c9c", "5c6266", "3a3f42",
         "c9bfa8", "b0a48a", "e2dac6", "8a7f68", "ffd98a", "f0b45a"]
COLOURS = list(dict.fromkeys(C.ROOM_PALETTE + C.PIECE_PALETTE + EXTRA))
PALETTE = np.array([[int(c[i:i + 2], 16) for i in (0, 2, 4)] for c in COLOURS], float)
OUTLINE = np.array([24, 16, 12], float)


def painting(name):
    return Image.open(os.path.join(HERE, "paintings", "cider-%s.webp" % name))


def nearest(rgb):
    flat = rgb.reshape(-1, 3)
    out = np.empty_like(flat)
    for i in range(0, len(flat), 4096):
        out[i:i + 4096] = PALETTE[((flat[i:i + 4096, None] - PALETTE) ** 2).sum(-1).argmin(-1)]
    return out.reshape(rgb.shape)


def thing(name, w, h, cut=120):
    """A painted thing, trimmed, fitted into w x h art px with its foot at the bottom."""
    im = painting(name).convert("RGBA")
    im = im.crop(im.getchannel("A").point(lambda v: 255 * (v > 110)).getbbox())
    k = min(w / im.width, h / im.height)
    tw, th = max(1, round(im.width * k)), max(1, round(im.height * k))
    s = np.array(im.resize((tw, th), Image.BOX)).astype(float)
    solid = s[..., 3] >= cut
    colour = nearest(s[..., :3])
    pad = np.pad(solid, 1)
    foot = solid & ~pad[2:, 1:-1]
    edge = solid & ~foot & ~(pad[:-2, 1:-1] & pad[1:-1, 2:] & pad[1:-1, :-2])
    colour[foot] = colour[foot] * 0.55 + OUTLINE * 0.45
    colour[edge] = colour[edge] * 0.72 + OUTLINE * 0.28
    out = Image.new("RGBA", (w, h))
    out.paste(Image.fromarray(np.dstack([colour * solid[..., None], solid * 255]).round().astype("uint8"), "RGBA"), ((w - tw) // 2, h - th))
    return out


def shaded(room, box, up=10, down=5):
    """A thing's shadow on the floor, down and to the right of its foot."""
    x, y, w, h = (v * D for v in box)
    lay = Image.new("L", room.size, 0)
    ImageDraw.Draw(lay).ellipse((x + 2, y + h - up, x + w + 5, y + h + down), fill=96)
    dark = Image.new("RGB", room.size, (18, 12, 9))
    return Image.composite(dark, room, lay)


def room():
    """The room by night and the daylight layer over it."""
    size = tuple(v * D for v in SIZE)
    small = OUTSIDE.amber(painting("room")).convert("RGB").resize(size, Image.BOX)
    for box, _ in PIECES.values():
        small = shaded(small, box)
    small = shaded(small, RACK[0], 14, 2)
    small = shaded(small, (PRESS_AT[0] - 24, PRESS_AT[1] - 20, 50, 20))
    base = nearest(np.array(small).astype(float))
    day, night = base.copy(), base.copy()
    # The glass: the sky through it by night, the leads as they are.
    x0, y0, x1, y1 = PANE
    glass = base[y0:y1, x0:x1]
    light = (glass * [0.3, 0.59, 0.11]).sum(-1)
    clear = light > 118
    yy = np.mgrid[y0:y1, x0:x1][0]
    sky = np.where((yy < (y0 + y1) / 2)[..., None], [28, 36, 58], [36, 46, 72]).astype(float)
    xx = np.mgrid[y0:y1, x0:x1][1]
    lead = ((xx + yy) % 5 == 0) | ((xx - yy) % 5 == 0)     # placed by hand: the shrink lost them
    sky[lead] = [62, 58, 56]
    night[y0:y1, x0:x1][clear] = sky[clear]
    # Its light on the boards, only by day.
    pool = Image.new("L", size, 0)
    ImageDraw.Draw(pool).polygon(POOL, fill=255)
    # Strongest by the wall, dying away over worn boards, with no hard edge.
    py, px = np.mgrid[0:size[1], 0:size[0]]
    soft = np.array(pool.filter(ImageFilter.GaussianBlur(4))).astype(float) / 255
    soft *= np.interp(py, (POOL[0][1], POOL[2][1]), (1.0, 0.35))
    worn = np.random.default_rng(1561).random((size[1] // 3 + 1, size[0] // 9 + 1))
    soft *= 0.72 + 0.28 * worn[py // 3, px // 9]
    on = soft > 0.12
    k = soft[..., None]
    day[on] = nearest(np.clip(base * (1 + k * [0.30, 0.25, 0.14]) + k * [9, 8, 5], 0, 255)[on][None])[0]
    changed = (day != night).any(-1)
    layer = np.dstack([day * changed[..., None], changed * 255])
    solid = np.full((size[1], size[0], 1), 255)
    return (Image.fromarray(np.dstack([night, solid]).round().astype("uint8"), "RGBA"), Image.fromarray(layer.round().astype("uint8"), "RGBA"))


def pieces():
    sheet = Image.new("RGBA", tuple(v * D for v in SIZE))
    for name, ((x, y, w, h), _) in PIECES.items():
        sheet.alpha_composite(thing(name, w * D, h * D), (x * D, y * D))
    return sheet


def rack():
    """A frame for each number of kegs: the lower row fills first, from the left."""
    (_, _, w, h), _ = RACK
    w, h = w * D, h * D
    wood = thing("rack", w, h - 14)                     # the upper kegs stand over its top
    bearers = np.array(wood)
    keg = thing("keg", 23, 26)
    frames = []
    per_row = KEGS // 2
    for n in range(KEGS + 1):
        f = wood.copy()
        for i in range(n):
            low = i < per_row
            col = i % per_row
            x = round(21 + col * (w - 42 - 23) / (per_row - 1))
            f.alpha_composite(keg, (x, h - 15 - 26 if low else h - 47 - 26))
        # The front bearers and posts pass before the kegs that lie on them.
        front = Image.new("L", (w, h), 0)
        d = ImageDraw.Draw(front)
        for y in (h - 21, h - 53):
            d.rectangle((0, y, w, y + 9), fill=255)
        d.rectangle((0, 0, 11, h), fill=255)
        d.rectangle((w - 12, 0, w, h), fill=255)
        before = Image.fromarray(bearers).copy()
        before.putalpha(ImageChops.multiply(before.getchannel("A"), front))
        f.alpha_composite(before)
        frames.append(f)
    return frames


def press():
    """The frames, where the foot stands on them, and the bar's end from it."""
    p = OUTSIDE.Press(PRESS_TALL)
    drawn = [p.draw(i) for i in range(0, OUTSIDE.PRESS_FRAMES, PRESS_EVERY)]
    # Its own shadow is the yard's; in here the room sheet has one.
    frames = []
    for f, _ in drawn:
        a = np.array(f)
        a[a[..., 3] < 255] = 0
        frames.append(Image.fromarray(a, "RGBA"))
    return frames, p.anchor, [end for _, end in drawn]


def paint():
    night, daylight = room()
    pressing, foot, bar = press()
    racks = rack()
    strip = Image.new("RGBA", (racks[0].width * len(racks), racks[0].height))
    for i, f in enumerate(racks):
        strip.paste(f, (i * f.width, 0))
    fw, fh = pressing[0].size
    fw, fh = fw + fw % 2, fh + fh % 2                   # whole room px
    grid = Image.new("RGBA", (fw * PRESS_ROW, fh * -(-len(pressing) // PRESS_ROW)))
    for i, f in enumerate(pressing):
        grid.paste(f, (i % PRESS_ROW * fw, i // PRESS_ROW * fh))
    sheets = {"cider_common.png": night, "cider_daylight.png": daylight, "cider_pieces.png": pieces(), "cider_rack.png": strip, "cider_press.png": grid}
    hold = [(round((x - bar[0][0]) / D, 1), round((y - bar[0][1]) / D, 1)) for x, y in bar]
    return sheets, {"frames": len(pressing), "at": (round(PRESS_AT[0] - foot[0] / D), round(PRESS_AT[1] - foot[1] / D)), "bar": bar[0], "hold": hold}


def hold_line(numbers):
    return "const CIDER_PRESS_HOLD := [%s]" % ", ".join("Vector2(%s, %s)" % p for p in numbers["hold"])


def check(sheets, numbers, out):
    bad = []
    for name, sheet in sheets.items():
        path = os.path.join(out, name)
        if not os.path.exists(path) or Image.open(path).convert("RGBA").tobytes() != sheet.tobytes():
            bad.append("%s is not what the script paints" % name)
        if max(sheet.size) > 4096:
            bad.append("%s is larger than some phones can hold" % name)
    lit = np.array(sheets["cider_daylight.png"])[..., 3] > 0
    if not 0 < lit.mean() <= 0.2:
        bad.append("the daylight changes %.0f%% of the room" % (lit.mean() * 100))
    with open(C.ROOMS_GD, encoding="utf-8") as f:
        text = f.read()
    for name, ((x, y, w, h), sort) in PIECES.items():
        want = '{"x": %d, "y": %d, "w": %d, "h": %d, "sort_y": %d, "piece": "%s"}' % (x, y, w, h, sort, name)
        if want not in text:
            bad.append("interior_rooms.gd has no %s" % want)
    (x, y, _, _), sort = RACK
    for want in ('"cider_rack.png", "frames": %d, "frame": %d, "x": %d, "y": %d, "sort_y": %d' % (KEGS + 1, KEGS, x, y, sort),
                 '"cider_press.png", "frames": %d, "across": %d, "fps": %s, "x": %d, "y": %d, "sort_y": %d' % (
                     numbers["frames"], PRESS_ROW, 3.0, *numbers["at"], PRESS_SORT), hold_line(numbers)):
        if want.replace('"cider_', '"res://assets/interiors/cider_') not in text:
            bad.append("interior_rooms.gd has not: %s" % want[:150])
    return bad


def main():
    ap = argparse.ArgumentParser(description="Paint the inside of the cider mill.")
    ap.add_argument("--out", default=OUT)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    sheets, numbers = paint()
    if args.check:
        bad = check(sheets, numbers, args.out)
        print("\n".join(bad) or "ok: %d sheets" % len(sheets))
        sys.exit(1 if bad else 0)
    os.makedirs(args.out, exist_ok=True)
    for name, sheet in sheets.items():
        sheet.save(os.path.join(args.out, name), optimize=True)
        print(name, sheet.size)
    print({k: v for k, v in numbers.items() if k != "hold"})
    print(hold_line(numbers))


if __name__ == "__main__":
    main()
