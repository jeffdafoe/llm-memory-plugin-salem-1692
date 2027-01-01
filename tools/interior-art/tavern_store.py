"""The Tavern's store room, and the blanket it is behind (LLM-1702).

    python tools/interior-art/tavern_store.py            # write the sheets
    python tools/interior-art/tavern_store.py --check    # a fresh paint, sizes, and the rooms' entries

Painted large by an image model (paintings/store-*.webp, prompts in paintings/store.json).
This shrinks them to density 2 and takes from each only what is wanted: the model moves the
lantern and the fiddle a little every time, so of a painting of the Tavern's corner nothing
is used but the cloth, the doorway behind it, and the light on the stage before it.

  tavern_store_common.png   the store room, lit by the one candle on its table
  tavern_store_pieces.png   its furniture again, cut out where it stands, for people to
                            stand behind and sit before
  tavern_store_tray.png     what lies on its table while somebody sits at it
  tavern_blanket.png        the blanket, a frame each: shut, light behind it, drawn aside,
                            the same with the candle high, and the dark of the doorway
  tavern_blanket_light.png  the light on the stage, to be added to it: from under the blanket,
                            from the open doorway, and what the high candle adds to that

interior_rooms.gd's entries have the places and sizes that are here in BLANKET.
"""
import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageDraw

import common as C

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "..", "..", "client", "assets", "interiors")
ROOM = (256, 204)               # art px: 128 x 102 room px
CANDLE = (178, 112)             # where the store's light is, art px
CORNER = 150                    # the paintings of the corner are this wide and high in art px
TOP, FOOT = 14, 116             # the blanket's pole, and the stage's back edge
CLOTH = (56, FOOT - TOP)
LIGHT = (66, 26)                # the stage's boards before it
# Room px, as in the Tavern's entry in interior_rooms.gd.
BLANKET = {"at": (0, TOP // 2), "light_at": (0, FOOT // 2)}
# The store's furniture: its rect and the line it sorts by, room px, as in its entry; and its
# outline on a picture of the room 1024 px wide.
PIECES = {
    "bench": ((86, 33, 31, 14, 41), [[(703, 265), (922, 265), (936, 293), (936, 308), (922, 310), (922, 354), (906, 354), (900, 310), (725, 310), (716, 354), (703, 354), (704, 310), (688, 306), (688, 293)]]),
    "stool_west": ((62, 57, 10, 14, 69), [[(500, 480), (512, 466), (530, 461), (550, 464), (565, 474), (568, 492), (562, 500), (572, 540), (562, 542), (548, 508), (547, 562), (535, 562), (527, 508), (508, 550), (497, 549), (508, 502), (500, 492)]]),
    "stool_east": ((97, 57, 11, 14, 69), [[(788, 478), (800, 463), (822, 457), (843, 462), (854, 475), (853, 490), (846, 497), (858, 541), (849, 544), (832, 504), (820, 557), (809, 556), (812, 504), (795, 535), (784, 537), (796, 497), (788, 490)]]),
    "table": ((69, 47, 30, 34, 68), [[(558, 462), (570, 436), (600, 416), (645, 406), (700, 405), (692, 390), (704, 383), (718, 390), (716, 408), (752, 418), (780, 442), (787, 470), (778, 498), (764, 512), (764, 566), (748, 566), (746, 524), (684, 538), (682, 638), (660, 638), (658, 538), (596, 522), (594, 584), (576, 582), (576, 510), (562, 490)]]),
    "stool_near": ((90, 70, 11, 15, 83), [[(727, 585), (738, 571), (762, 566), (787, 572), (800, 585), (799, 600), (791, 607), (804, 655), (795, 658), (775, 614), (767, 674), (754, 674), (752, 614), (733, 657), (722, 655), (735, 607), (727, 600)]]),
    "crates": ((92, 75, 35, 23, 96), [[(740, 690), (758, 678), (830, 664), (845, 638), (930, 604), (1008, 640), (1012, 756), (930, 778), (886, 770), (806, 778), (746, 768), (738, 740)]]),
}
# What lies on the table: the rect it is cut out by, room px, and its outlines as above.
TRAY = ((71, 51, 25, 15), [[(574, 469), (656, 416), (757, 459), (756, 468), (678, 523), (670, 520), (576, 478)],
    [(598, 498), (610, 492), (634, 504), (630, 516), (612, 518), (600, 508)], [(706, 503), (720, 496), (732, 499), (728, 486), (742, 482), (757, 488), (750, 499), (752, 510), (738, 516), (722, 514)]])
EXTRA = ["5a2420", "40171a", "6b2a26", "33120f", "4a1a16", "2e1210", "787c80", "3a3f42", "ffd98a", "f0b45a", "fff0c0",
         "0e0a08", "171210", "221a15"]
PALETTE = np.array([[int(c[i:i + 2], 16) for i in (0, 2, 4)]
                    for c in dict.fromkeys(C.ROOM_PALETTE + C.PIECE_PALETTE + EXTRA)], float)


def painting(name, size):
    im = Image.open(os.path.join(HERE, "paintings", "store-%s.webp" % name)).convert("RGB")
    return np.array(im.resize(size, Image.BOX)).astype(float)


def nearest(rgb):
    flat = rgb.reshape(-1, 3)
    out = np.empty_like(flat)
    for i in range(0, len(flat), 4096):
        out[i:i + 4096] = PALETTE[((flat[i:i + 4096, None] - PALETTE) ** 2).sum(-1).argmin(-1)]
    return out.reshape(rgb.shape)


def picture(rgb, alpha=None):
    a = np.full(rgb.shape[:2], 255.0) if alpha is None else alpha
    return Image.fromarray(np.dstack([np.clip(rgb, 0, 255), a]).round().astype("uint8"), "RGBA")


def store(name="room"):
    w, h = ROOM
    im = painting(name, ROOM)
    y, x = np.mgrid[0:h, 0:w]
    # The model hung a bright new cloth beside the way in: make it the blanket's wool.
    red = (im[..., 0] - im[..., 1] > 22) & (im[..., 1] < im[..., 0] * 0.62) & (x < 30) & (y > 100)
    im[red] = im[red].mean(-1, keepdims=True) * np.array([1.12, 0.50, 0.46])
    # Full light by the table and a third of it in the corners, as in interior_panel.gd's
    # _by_candle, which puts the people in the same light; and some from the Tavern at the way in.
    far = np.hypot((x - CANDLE[0]) / w, (y - CANDLE[1]) / h * 0.85)
    light = np.clip(1.22 - 1.25 * np.clip(far - 0.06, 0, None), 0.36, 1.18)
    light = np.maximum(light, 0.95 * np.clip(1 - np.hypot((x - 14) / 34, (y - 165) / 75), 0, 1) ** 0.5)
    lit = np.clip(im * light[..., None], 0, 255)
    # The rooms' colours have no wool as dull as this: snapped to them it comes out in spots.
    return picture(np.where(red[..., None], lit, nearest(lit)))


def cut_out(outlines):
    """Which art px of the room are inside the outlines."""
    big = Image.new("L", (1024, 816))
    for outline in outlines:
        ImageDraw.Draw(big).polygon(outline, fill=255)
    return np.array(big.resize(ROOM, Image.BOX)) > 100


def pieces():
    cut = np.array(store())
    cut[..., 3] = np.any([cut_out(outlines) for _, outlines in PIECES.values()], axis=0) * 255
    cut[cut[..., 3] == 0] = 0
    return Image.fromarray(cut)


def tray():
    """Cut from a painting of the same room with it on the table."""
    (x, y, w, h), outlines = TRAY
    cut = np.array(store("tray"))
    cut[~cut_out(outlines)] = 0
    return Image.fromarray(cut[y * 2:(y + h) * 2, x * 2:(x + w) * 2])


def corner(name):
    return painting(name, (CORNER, CORNER))


def blanket():
    """The frames of the cloth. Right of it there is nothing: the wall is the room's own."""
    w, h = CLOTH
    cut = {"dark": 54, "lit": 53, "open": w, "high": w}
    frames = []
    for name in ("dark", "lit", "open"):
        alpha = np.zeros((h, w))
        alpha[:, :cut[name]] = 255
        frames.append(picture(corner(name)[TOP:FOOT, :w], alpha))
    low, high = corner("open")[TOP:FOOT, :w], corner("high")[TOP:FOOT, :w]
    x = np.arange(w)[None, :]
    cloth = (low[..., 0] - low[..., 1] > 26) & (low[..., 1] < low[..., 0] * 0.55) & (x < 31)
    inside = np.zeros((h, w), bool)
    inside[33 - TOP:, 27:48] = True                 # under the lintel, left of the post
    inside &= ~cloth
    frames.append(picture(high, inside * 255.0))
    frames.append(picture(np.zeros((h, w, 3)), inside * 255.0))
    return row(frames)


def stage_light():
    w, h = LIGHT
    room = np.array(Image.open(os.path.join(OUT, "tavern_common.png")).convert("RGB")).astype(float)[FOOT:FOOT + h, :w]
    fade = np.clip((w - np.arange(w)) / 8, 0, 1)[None, :, None]

    def added(name):
        return np.clip(corner(name)[FOOT:FOOT + h, :w] - room, 0, None) * fade
    low = added("open")
    return row([picture(f) for f in (added("lit"), low, np.clip(added("high") - low, 0, None))])


def row(frames):
    out = Image.new("RGBA", (sum(f.width for f in frames), frames[0].height))
    for i, f in enumerate(frames):
        out.paste(f, (i * f.width, 0))
    return out


SHEETS = {"tavern_store_common": store, "tavern_store_pieces": pieces, "tavern_store_tray": tray, "tavern_blanket": blanket, "tavern_blanket_light": stage_light}


def check():
    wrong = []
    for name, paint in SHEETS.items():
        have = Image.open(os.path.join(OUT, name + ".png")).convert("RGBA")
        fresh = paint()
        if have.size != fresh.size or np.abs(np.array(have).astype(int) - np.array(fresh).astype(int)).max() > 0:
            wrong.append("%s.png is not what this script paints" % name)
    store_entry = C.room_entry("tavern_store")
    with open(C.ROOMS_GD, encoding="utf-8") as f:
        tavern = f.read()
    if tuple(store_entry["size"]) != (ROOM[0] // 2, ROOM[1] // 2):
        wrong.append("tavern_store's size is %s" % (store_entry["size"],))
    if store_entry["pieces"] != [rect for rect, _ in PIECES.values()]:
        wrong.append("tavern_store's pieces are not where this script cuts them")
    (x, y, w, h), outlines = TRAY
    if store_entry["tray"] != (x, y, w, h):
        wrong.append("tavern_store's tray is at %s" % (store_entry["tray"],))
    cut = {name: (rect, outlines) for name, (rect, outlines) in PIECES.items()} | {"tray": ((x, y, w, h, 0), outlines)}
    for name, ((x, y, w, h, _), outlines) in cut.items():
        mask = cut_out(outlines)
        mask[y * 2:(y + h) * 2, x * 2:(x + w) * 2] = False
        if mask.any():
            wrong.append("%s is cut off by its rect" % name)
    for key, at in BLANKET.items():
        if '"%s": Vector2(%d, %d)' % (key, *at) not in tavern:
            wrong.append("the Tavern's blanket has no %s %s" % (key, at))
    return wrong


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--out", default=OUT)
    args = ap.parse_args()
    if args.check:
        found = check()
        print("\n".join(found) or "ok")
        sys.exit(1 if found else 0)
    for name, paint in SHEETS.items():
        paint().save(os.path.join(args.out, name + ".png"), optimize=True)
