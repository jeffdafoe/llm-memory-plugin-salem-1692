"""The Tavern (LLM-1584): fieldstone below, ochre plaster and oak above, a gabled porch
of two storeys over the door, facing almost south.

    python tools/structure-art/tavern.py            # writes client/assets/structures/tavern*.png
    python tools/structure-art/tavern.py --out DIR
    python tools/structure-art/tavern.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The house was painted large by an image model (paintings/tavern.webp, prompts and what
was done to it after in paintings/tavern.json). This script does the rest: it shrinks it,
snaps it to our colours, gives it its outline and its shadow on the ground, lights its
windows and opens its door.

The sheets, shown at render_scale 1:

  tavern.png         two frames: day, lit
  tavern-door.png    the door standing open at each of DOOR_ANGLES, inward on its west
                     hinges: day, and below it lit. Each is the box round the doorway;
                     building_doors.gd lays it over the picture

window_glow.py paints the light that the lit house throws, from the plan here: run it
after this. The plan is in units of 2 px, as in the other painters: u runs along the
front from the left corner (0) to the near one (UW), v back along the east end.
"""

import argparse
import math
import os
import sys

import numpy as np
from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import inn as I         # noqa: E402
import cider_mill as C  # noqa: E402  (snap, grounded, grid: how a painting becomes a sprite)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
SCRIPTS = os.path.join(B.ROOT, "client", "scripts")
MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1584-tavern-exterior_up.sql")
ASSET = "c0931ece-b4ae-4e51-9ba8-a095b7687300"

OCHRE = ["6e5230", "866538", "9c7840", "b08848", "c29852", "d0a65c", "dcb468", "e6c27a", "b87f3e", "c8924a"]
OAK = ["1b140f", "2a1f17", "3c2d21", "503c2c", "644c38", "785c44", "8c6e52", "120d0a"]
STONE = ["33322e", "4a4942", "605e54", "767468", "8c8a7c", "a19e8e", "6a6450", "7e6a56"]
SIGN = ["3a1614", "561f1c", "6e2a24", "84352c", "cfc39c", "e4d9b2", "f2eac8"]
MOSS = ["3a4022", "505628", "687034"]
COLOURS = list(dict.fromkeys(OCHRE + OAK + STONE + SIGN + MOSS + C.COLOURS))
LIGHTS = ["fff0b8", "ffe08e", "fbc766", "eda948", "d08a36", "a86828", "7a4a20", "543218"]     # firelight, and what it falls on
PALETTE, LIT = C.ramp(COLOURS), C.ramp(COLOURS + LIGHTS)

WIDE = 420                          # the house, px wide: its door is as high as a villager
K = WIDE / 935                      # px for each px of the painting
AT = (8, 10)                        # the art's place on its frame
FRAME = (464, 392)
FW, FH = FRAME[0] // 2, FRAME[1] // 2
FRAMES = ("default", "lit")

# ---------------------------------------------------------------- the plan

LEFT, NEAR, BACK = (42, 718), (846, 806), (900, 703)      # the foot of the walls on the painting: the front, then the east end


def on_frame(x, y):
    """A point of the painting on the frame, px."""
    return AT[0] + x * K, AT[1] + y * K


UW, VD = (NEAR[0] - LEFT[0]) * K / 2, 50.0
N = tuple(c / 2 for c in on_frame(*NEAR))
A = (-1.0, (LEFT[1] - NEAR[1]) / (NEAR[0] - LEFT[0]))
BV = ((BACK[0] - NEAR[0]) * K / 2 / VD, (BACK[1] - NEAR[1]) * K / 2 / VD)
G, E = 47.0, 82.0                   # the girt over the stone, the eaves
PORCH = 10.6                        # how far the porch stands before the front
PORCH_U = (120.0, 167.0)


def gp(u, v, h=0.0):
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


ANCHOR_PX = tuple(round(2 * c) for c in gp(UW / 2, VD / 2))      # the middle of the ground plan
DOOR = (134.9, 153.9, 34.0)         # u, u, its head, on the porch's front


# ---------------------------------------------------------------- the painting

DOORWAY = [(631, 649), (716, 657), (716, 797), (631, 793)]      # the leaf, shut: hinges on the left
FLUE = [(305, 19), (342, 25), (332, 36), (297, 32)]
LAMP = [(739, 680), (753, 681), (750, 701), (741, 700)]         # the horn of the lantern by the door
# The glass: a box round each light, how bright its fire is, and what stands in it.
WINDOWS = [((372, 600, 424, 682), 1.0, ""), ((424, 604, 480, 692), 0.86, "figure"), ((130, 570, 192, 658), 0.6, ""),
           ((612, 468, 650, 546), 0.5, "cloth"), ((650, 470, 690, 550), 0.76, ""), ((690, 474, 724, 552), 0.4, "cloth"),
           ((128, 370, 192, 460), 0.3, "cloth"), ((866, 590, 884, 680), 0.55, "")]


def painting():
    im = Image.open(os.path.join(HERE, "paintings", "tavern.webp")).convert("RGBA")
    ImageDraw.Draw(im).polygon(FLUE, fill=(20, 15, 13, 255))
    return im


def polygon(size, points, soft=0.0):
    mask = Image.new("L", size, 0)
    ImageDraw.Draw(mask).polygon(points, fill=255)
    return mask.filter(ImageFilter.GaussianBlur(soft)) if soft else mask


def lighted(im):
    """The windows firelit, each its own brightness, the lantern burning, and a warm edge
    on the wall round them."""
    a = np.array(im).astype(float)
    r, g, b = a[..., 0], a[..., 1], a[..., 2]
    glass = (b >= r - 4) & (r + g + b < 420) & (a[..., 3] > 200)      # everything else in a window is brown wood
    warmth = np.zeros(r.shape)
    out = a.copy()
    for (x0, y0, x1, y1), fire, inside in WINDOWS:
        yy, xx = np.mgrid[y0:y1, x0:x1].astype(float)
        s, t = (xx - x0) / (x1 - x0), (yy - y0) / (y1 - y0)
        k = fire * (0.62 + 0.42 * t - 0.25 * (s - 0.5) ** 2)
        if inside == "cloth":           # drawn half across
            k = np.where(s < 0.45 + 0.05 * np.sin(t * 9), k * 0.6, k)
        elif inside == "figure":        # somebody at the table by the window
            body = (((s - 0.5) / 0.2) ** 2 + ((t - 0.5) / 0.15) ** 2 < 1) | (((s - 0.5) / 0.36) ** 2 + ((t - 1.0) / 0.38) ** 2 < 1)
            k = np.where(body, k * 0.4, k)
        shade = 0.88 + 0.24 * np.clip((r + g + b)[y0:y1, x0:x1] / 260, 0, 1)
        k = np.clip(k * shade, 0, 1)[..., None]
        fire_colour = np.array([96, 50, 22]) * (1 - k) + np.array([255, 216, 128]) * k
        here = glass[y0:y1, x0:x1]
        out[y0:y1, x0:x1, :3][here] = fire_colour[here]
        warmth[y0:y1, x0:x1][here] = k[..., 0][here]
    horn = np.array(polygon(im.size, LAMP)) > 0
    out[..., :3][horn] = (255, 226, 146)
    lit = Image.fromarray((warmth * 255).astype("uint8"))
    near, wide = (np.array(lit.filter(ImageFilter.GaussianBlur(q))).astype(float) / 255 for q in (9, 24))
    halo = near + 0.9 * wide
    x, y = np.mean(LAMP, axis=0)
    yy, xx = np.mgrid[0:a.shape[0], 0:a.shape[1]]
    halo = np.maximum(halo, 0.7 * np.exp(-(((xx - x) / 44.0) ** 2 + ((yy - y - 22) / 70.0) ** 2)))
    rest = ~(horn | (warmth > 0))
    glow = halo[..., None] * np.array([92, 52, 14]) * (0.35 + a[..., :3].mean(-1, keepdims=True) / 200)
    out[..., :3] = np.where(rest[..., None], np.clip(out[..., :3] + glow, 0, 255), out[..., :3])
    return Image.fromarray(out.round().astype("uint8"), "RGBA")


def open_door(im, angle, lit):
    """The door swung `angle` degrees inward on its west hinges: the room behind it, and the
    leaf, narrower the wider it stands. Nothing outside the doorway changes."""
    (x0, y0), (x1, y1), (x2, y2), (x3, y3) = DOORWAY
    room = Image.new("RGBA", im.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(room)
    top, foot = min(y0, y1), max(y2, y3)
    # Flat tones out of the palette itself: a gradient would snap to every hue between.
    tones = [B.rgb(c) for c in (("120d0a", "1b140f", "2a1f17", "3c2d21") if not lit else ("543218", "7a4a20", "a86828", "d08a36"))]
    for y in range(int(top), int(foot) + 1):
        t = ((y - top) / (foot - top)) ** 1.4
        d.line((x0, y, x1, y), fill=tones[min(3, int(t * 4))])
    # The floor: boards running in, daylight or firelight on them.
    back = y3 - 34
    boards, seams = (B.rgb(c) for c in (("785c44", "503c2c") if not lit else ("eda948", "a86828")))
    d.polygon([(x0, back), (x1, back + 9), (x2, y2), (x3, y3)], fill=boards)
    for k in range(1, 6):
        s = k / 6
        d.line([(x3 + (x2 - x3) * s, y3 + (y2 - y3) * s), (x0 + (x1 - x0) * s + 18, back + 9 * s)], fill=seams, width=2)
    # The leaf: the shut one's picture, its free edge gone back into the room.
    w = (x1 - x0) * K / 2
    du, dv = w * math.cos(math.radians(angle)), w * math.sin(math.radians(angle))
    fx, fy = (du + dv * BV[0]) / (K / 2), (-du * A[1] + dv * BV[1]) / (K / 2)
    if fx > 2:
        slope = (y1 - y0) / (x1 - x0)
        k = (x1 - x0) / fx
        leaf = im.transform(im.size, Image.AFFINE, (k, 0, x0 - k * x0, slope * k - fy / fx, 1, -(slope * k - fy / fx) * x0), Image.BICUBIC)
        shape = polygon(im.size, [(x0, y0 - 40), (x0 + fx, y0 - 40 + fy), (x0 + fx, y3 + fy), (x0, y3)])
        dim = 0.62 if not lit else 0.8
        leaf = Image.merge("RGBA", [c.point(lambda v, q=q: min(255, int(v * q))) for c, q in zip(leaf.split()[:3], (dim, dim * (1 if not lit else 0.82), dim * (1 if not lit else 0.6)))] + [Image.new("L", im.size, 255)])
        room.paste(leaf, (0, 0), shape)
        d.line([(x0 + fx, y0 - 40 + fy), (x0 + fx, y3 + fy)], fill=(30, 22, 16, 255), width=3)
    d.line([(x0, y0), (x1, y1)], fill=(18, 13, 11, 255), width=5)      # the head's shadow
    out = im.copy()
    out.paste(room, (0, 0), polygon(im.size, DOORWAY))
    return out


# ---------------------------------------------------------------- the sheets

def frame(lit=False, angle=0):
    im = painting()
    im = lighted(im) if lit else im
    if angle:
        im = open_door(im, angle, lit)
    art = C.snap(im, (WIDE, round(im.height * K)), palette=LIT if lit else PALETTE)
    near, left, back = (on_frame(*p) for p in (NEAR, LEFT, BACK))
    foot = on_frame(778, 826)        # the porch's near corner
    return C.grounded(art, FRAME, AT, [
        [(near[0] - 26, near[1] - 2), back, (back[0] + 30, back[1] + 7), (near[0] + 20, near[1] + 9), (foot[0] + 14, foot[1] + 6), (foot[0] - 16, foot[1] - 2)],
        [(left[0] + 6, left[1] - 6), (left[0] + 10, left[1] + 13), (foot[0] - 60, foot[1] + 6), (foot[0] - 20, foot[1] - 12)]])


def day_and_lit(angle=0):
    """The two looks. By night only what is brighter changes: the palette's other
    small differences stay as they are by day."""
    day, lit = frame(False, angle), frame(True, angle)
    a, b = np.array(day), np.array(lit)
    if not angle:
        same = b[..., :3].astype(int).sum(-1) <= a[..., :3].astype(int).sum(-1) + 6
        b[same] = a[same]
        lit = Image.fromarray(b, "RGBA")
    return day, lit


DOOR_ANGLES = (70, 84, 100)         # late steps: the leaf narrows on a still hinge


def door_box():
    """The part of a frame that the open door changes, and two pixels round it."""
    xs, ys = zip(*(on_frame(*p) for p in DOORWAY))
    return math.floor(min(xs)) - 2, math.floor(min(ys)) - 2, math.ceil(max(xs)) + 2, math.ceil(max(ys)) + 2


def door_at():
    """The client's TAVERN_DOOR_AT and TAVERN_DOOR_FRAME."""
    x0, y0, x1, y1 = door_box()
    return (x0 - ANCHOR_PX[0], y0 - ANCHOR_PX[1]), (x1 - x0, y1 - y0)


def flue_offset():
    """The flue from the anchor, world px (chimney_smoke.gd)."""
    x, y = on_frame(*np.mean(FLUE, axis=0))
    return round(x - ANCHOR_PX[0]), round(y - ANCHOR_PX[1])


def paint():
    """The sheets, and what is wrong with the open doors."""
    shut = day_and_lit()
    box = door_box()
    bad, cells = [], []
    inside = np.zeros((FRAME[1], FRAME[0]), bool)
    inside[box[1] + 1:box[3] - 1, box[0] + 1:box[2] - 1] = True
    steps = [day_and_lit(angle) for angle in DOOR_ANGLES]
    for look, name in enumerate(FRAMES):
        still = np.array(shut[look])
        for angle, pair in zip(DOOR_ANGLES, steps):
            swung = np.array(pair[look])
            changed = (swung != still).any(-1)
            if look == 0 and (changed & ~inside).any():
                bad.append("the door open %d changes the %s frame outside its box" % (angle, name))
            if not changed[inside].any():
                bad.append("the door does not open at %d in the %s frame" % (angle, name))
            # The lit frame keeps the day's pixels where nothing glows: so does the box round the doorway.
            swung[~doorway_px()] = still[~doorway_px()]
            cells.append(Image.fromarray(swung, "RGBA").crop(box))
    return {"tavern.png": C.grid(list(shut), 2), "tavern-door.png": C.grid(cells, len(DOOR_ANGLES))}, bad


def doorway_px():
    """The frame's pixels that the doorway touches."""
    return np.array(polygon(FRAME, [on_frame(*p) for p in DOORWAY]).filter(ImageFilter.MaxFilter(3))) > 0


def problems(sheets, out):
    bad = []
    for name, sheet in sheets.items():
        path = os.path.join(out, name)
        saved = Image.open(path).convert("RGBA") if os.path.exists(path) else None
        if saved is None or saved.size != sheet.size or saved.tobytes() != sheet.tobytes():
            bad.append("%s is not what the script paints" % name)
    for k, name in enumerate(FRAMES):
        f = np.array(sheets["tavern.png"])[:, k * FRAME[0]:(k + 1) * FRAME[0], 3]
        if f[0].any() or f[-1].any() or f[:, 0].any() or f[:, -1].any():
            bad.append("tavern.png: the %s frame is cut off at its edge" % name)
    (ax, ay), size = door_at()
    wanted = {
        os.path.join(SCRIPTS, "building_doors.gd"): ["const TAVERN_DOOR_AT := Vector2(%d, %d)\n" % (ax, ay), "const TAVERN_DOOR_FRAME := Vector2(%d, %d)\n" % size,
                                                     "const TAVERN_DOOR_STEPS := %d\n" % len(DOOR_ANGLES)],
        os.path.join(SCRIPTS, "chimney_smoke.gd"): ['"%s": Vector2(%d, %d),' % ((ASSET,) + flue_offset())],
        MIGRATION: ["anchor_x = (%d.0 / %d.0)::double precision, anchor_y = (%d.0 / %d.0)::double precision" % (ANCHOR_PX[0], FRAME[0], ANCHOR_PX[1], FRAME[1])]
        + ["('%s', %d, 0, %d, %d)" % (name, k * FRAME[0], *FRAME) for k, name in enumerate(FRAMES)],
    }
    for path, lines in wanted.items():
        with open(path, encoding="utf-8") as f:
            text = f.read()
        bad += ["%s has no %s" % (os.path.basename(path), line.strip()) for line in lines if line not in text]
    return bad


def main():
    ap = argparse.ArgumentParser(description="Paint the Tavern.")
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    sheets, bad = paint()
    if args.check:
        bad += problems(sheets, args.out)
        print("\n".join(bad) or "ok: %d sheets" % len(sheets))
        sys.exit(1 if bad else 0)
    if bad:
        sys.exit("\n".join(bad))
    os.makedirs(args.out, exist_ok=True)
    for name, sheet in sheets.items():
        sheet.save(os.path.join(args.out, name), optimize=True)
    print("painted the Tavern; anchor %s, flue %s, door box at %s size %s" % ((ANCHOR_PX, flue_offset()) + door_at()))


if __name__ == "__main__":
    main()
