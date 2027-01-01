"""The watch hut by the corn (LLM-1623), where a player climbs up to keep watch.

    python tools/structure-art/watch_hut.py            # writes client/assets/structures/watch-hut.png
    python tools/structure-art/watch_hut.py --out DIR
    python tools/structure-art/watch_hut.py --check    # a fresh paint, and the client's and the migration's numbers

The hut was painted large by an image model (paintings/watch-hut.webp, prompt in
paintings/watch-hut.json). This script shrinks it, hardens its edge, puts its shadow on the
ground and blows the lantern out for the day. One row of four frames, at render_scale 1:

    day, lit, and for each of the two its front alone

The front is what stands before somebody up there: the roof, the near posts, and the rail with
the blanket. client/scripts/watch_hut.gd draws it over them.
"""

import argparse
import os
import re
import sys

import numpy as np
from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
import build as B  # noqa: E402

ROOT = os.path.join(HERE, "..", "..")
SHEET = os.path.join(ROOT, "client", "assets", "structures", "watch-hut.png")
CLIENT = os.path.join(ROOT, "client", "scripts", "watch_hut.gd")
MIGRATION = os.path.join(ROOT, "migrations", "LLM-1623e-watch-hut_up.sql")

HIGH = 196                  # px: somebody up there has their hair just under the thatch
AT = (16, 6)                # where the art lies in its frame
FRAME = (184, 220)
# Places on the painting, in its own px.
GROUND = (340, 940)         # the middle of the ground under it: the anchor
STAND = (366, 592)          # the feet of somebody up there
FOOT = (446, 978)           # the foot of the ladder
GLASS = (134, 288, 184, 368)
LANTERN = (159, 332)
FRONT = [
    [(0, 0), (690, 0), (690, 265), (600, 252), (450, 297), (300, 326), (262, 312), (60, 248), (0, 268)],   # the roof
    [(128, 228), (190, 228), (190, 376), (128, 376)],                                                     # the lantern
    [(58, 240), (100, 240), (100, 560), (58, 560)], [(262, 290), (303, 290), (303, 650), (262, 650)],       # the posts
    [(596, 240), (634, 240), (634, 560), (596, 560)],
    [(418, 420), (645, 395), (645, 520), (572, 580), (418, 604)],                                         # the rail
]


def painting():
    return Image.open(os.path.join(HERE, "paintings", "watch-hut.webp")).convert("RGBA")


def px(place):
    """A place on the painting, in px of the frame."""
    k = HIGH / painting().height
    return tuple(round(v * k) + a for v, a in zip(place, AT))


def lantern(im, lit):
    """By day the candle is out: its glass is dark. At night it throws its light on the wood round it."""
    rgb = np.array(im.convert("RGB")).astype(float)
    yy, xx = np.mgrid[0:im.height, 0:im.width]
    if lit:
        near = np.exp(-(((xx - LANTERN[0]) / 120) ** 2 + ((yy - LANTERN[1]) / 130) ** 2))[..., None]
        rgb = rgb * (1 + 0.9 * near * np.array([1.0, 0.72, 0.36])) + near * np.array([40, 22, 6])
    x0, y0, x1, y1 = GLASS
    # The glass and its glow are the only light things in there.
    glass = (xx >= x0) & (xx <= x1) & (yy >= y0) & (yy <= y1) & (rgb.sum(-1) > 330)
    rgb[glass] = (255, 222, 140) if lit else rgb[glass] * 0.2 + np.array([52, 50, 46])
    out = Image.fromarray(np.clip(rgb, 0, 255).astype("uint8"), "RGB").convert("RGBA")
    out.putalpha(im.getchannel("A"))
    return out


def shrunk(im):
    size = (round(im.width * HIGH / im.height), HIGH)
    small = im.convert("RGBa").resize(size, Image.BOX).convert("RGBA")
    small.putalpha(small.getchannel("A").point(lambda v: 255 if v > 120 else 0))
    return small


def frames():
    raw = painting()
    front = Image.new("L", raw.size, 0)
    for shape in FRONT:
        ImageDraw.Draw(front).polygon(shape, fill=255)
    front = front.resize((round(raw.width * HIGH / raw.height), HIGH), Image.BOX).point(lambda v: 255 if v > 127 else 0)
    shadow = Image.new("RGBA", FRAME)
    d = ImageDraw.Draw(shadow)
    (gx, gy), back = px(GROUND), px((340, 830))[1]
    d.polygon([(gx - 52, back + 4), (gx + 62, back + 2), (gx + 88, back + 16), (gx + 40, gy + 14), (gx - 14, gy + 12)], fill=B.SHADOW)
    for foot in ((82, 885), (284, 980), (614, 878), (408, 995), (496, 964)):
        x, y = px(foot)
        d.ellipse((x - 6, y - 3, x + 9, y + 3), fill=B.SHADOW)
    whole, near = [], []
    for lit in (False, True):
        art = shrunk(lantern(raw, lit))
        frame = shadow.copy()
        frame.alpha_composite(art, AT)
        whole.append(frame)
        only = Image.new("RGBA", FRAME)
        only.paste(art, AT, Image.fromarray(np.minimum(np.array(front), np.array(art.getchannel("A")))))
        near.append(only)
    return whole + near


def sheet():
    out = Image.new("RGBA", (FRAME[0] * 4, FRAME[1]))
    for i, frame in enumerate(frames()):
        out.paste(frame, (i * FRAME[0], 0))
    return out


def numbers():
    """What the client counts with, from the anchor."""
    gx, gy = px(GROUND)
    return {name: (px(place)[0] - gx, px(place)[1] - gy) for name, place in (("UP", STAND), ("LADDER", FOOT), ("LANTERN", LANTERN))}


def check():
    with Image.open(SHEET) as had:
        if had.convert("RGBA").tobytes() != sheet().tobytes():
            raise SystemExit("watch-hut.png is not a fresh paint")
    with open(CLIENT, encoding="utf-8") as f:
        text = f.read()
    for name in ("UP", "LADDER"):
        if "const %s := Vector2(%d, %d)" % ((name,) + numbers()[name]) not in text:
            raise SystemExit("watch_hut.gd: %s is not %s" % (name, numbers()[name]))
    if "const FRAME := Vector2(%d, %d)" % FRAME not in text:
        raise SystemExit("watch_hut.gd: FRAME is not %s" % (FRAME,))
    with open(MIGRATION, encoding="utf-8") as f:
        text = f.read()
    for want in ("%d.0 / %d, %d.0 / %d" % (px(GROUND)[0], FRAME[0], px(GROUND)[1], FRAME[1]),):
        if not re.search(re.escape(want), text):
            raise SystemExit("the migration does not have the anchor " + want)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    if args.check:
        check()
        return
    path = os.path.join(args.out, "watch-hut.png") if args.out else SHEET
    sheet().save(path)
    print(os.path.normpath(path), sheet().size, "anchor", px(GROUND), numbers())


if __name__ == "__main__":
    main()
