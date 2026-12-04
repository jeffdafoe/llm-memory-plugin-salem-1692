"""Hand-pixelled head pieces (LLM-1067): the skull with its face, the
collar-length and cropped hair, and the coif. They are cut from the approved
target (target/views.py: whole villagers drawn pixel by pixel at final size)
and stamped on a pose's head joint in whole pixels, never shrunk, scaled or
rotated. The rig still decides where the head is (the pose) and what is in
front of it (rig.nearer_cover); only the pixels come from the target.

The target grids are 32x64 figures standing as the rig's idle figure does:
grid (0, 0) is cell (48, 26), and the idle head joint is (64, 38) facing
south and north, (65.2, 38) facing east. ORIGIN is a grid's top-left
relative to the rounded head joint, so a piece follows the head in every
frame (the walk's 1 px bob, a bow).

Each target character becomes a placeholder colour of the layer's slot, so
the dye system recolours the pieces like any painted layer: hair in the
5-colour hair ramp, the coif in the 4-colour c4 ramp, the skull in the skin
ramp plus the three head colours of rig.SWAP_SLOTS["skin"], the eyes in the
fixed outline black and eye white.
"""
import os
import sys

from PIL import Image

import rig as R

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import views as V  # noqa: E402

ORIGIN = {"south": (-16, -12), "north": (-16, -12), "east": (-17, -12)}

HAIR = "*LHho"                     # target hair, light to dark
HAIR_MAP = dict(zip(HAIR, R.SLOTS["hair"]))
SKIN_MAP = {"l": R.SLOTS["skin"][0], "S": R.SLOTS["skin"][1], "m": R.SLOTS["skin"][2],
            "s": R.SKIN_SHADOW, "b": R.SKIN_BLUSH, "k": R.SKIN_LINE,
            "e": R.OUTLINE, "w": R.EYE_WHITE}
COIF_MAP = dict(zip("4321", R.SLOTS["c4"]))


def _grid(look, facing):
    return getattr(V, f"{look}_{facing.upper()}")


def _pick(rows, colours, last_row):
    """Pixels of rows[0..last_row] whose character colours maps: (x, y, char)."""
    return [(x, y, ch) for y, r in enumerate(rows[:last_row + 1]) for x, ch in enumerate(r) if ch in colours]


def _skull(facing):
    """A whole bald head with the face: the cropped man's head, his hair
    replaced by skin (outlined at the edge, lit on the upper left), so any
    hair style can sit on it and a bald look still has a crown."""
    rows = _grid("MAN_CROP", facing)[:21]
    skin = {(x, y): ch for x, y, ch in _pick(rows, SKIN_MAP, 20)}
    hair = {(x, y) for x, y, _ in _pick(rows, HAIR, 20)}
    # A round crown under the boxy cropped hair, and no fringe shadow on it.
    hair = {(x, y) for x, y in hair if y >= 9 or ((x - 15.5) / 9.4) ** 2 + ((y - 10.5) / 10.2) ** 2 <= 1}
    if facing != "north":
        skin = {p: ("S" if ch == "s" and p[1] <= 10 else ch) for p, ch in skin.items()}
    head = set(skin) | hair
    for x, y in hair:
        if any((x + dx, y + dy) not in head for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1))):
            skin[(x, y)] = "k"
        elif (x - 1, y) not in head or (x, y - 1) not in head or (x - 2, y) not in head or (x, y - 2) not in head:
            skin[(x, y)] = "l"
        else:
            skin[(x, y)] = "S"
    return [(x, y, ch) for (x, y), ch in sorted(skin.items(), key=lambda kv: (kv[0][1], kv[0][0]))]


FACINGS = ("south", "east", "north")
PIECES = {
    "skull": {f: _skull(f) for f in FACINGS},
    "hair": {f: _pick(_grid("MAN", f), HAIR, 21) for f in FACINGS},
    "hair_cropped": {f: _pick(_grid("MAN_CROP", f), HAIR, 20) for f in FACINGS},
    "coif": {f: _pick(_grid("WOMAN", f), "1234", 20) for f in FACINGS},
}
COLOURS = {"skull": SKIN_MAP, "hair": HAIR_MAP, "hair_cropped": HAIR_MAP, "coif": COIF_MAP}

# Facing south the eyes are rows 12-15 of the grid; asleep (doze) they shut
# to a lid on row 14.
LID_ROW = 14


def _small(mask):
    """A paint-scale mask brought to art px: covered where most of the pixel is."""
    m = mask.resize((R.CELL, R.CELL), Image.BOX)
    return m.point(lambda v: 255 if v > 127 else 0)


def head_cover(pose):
    """Art-px mask of what is nearer the viewer than the head (a raised hand,
    a mug): the pieces are cut there, as painted layers are."""
    return _small(R.nearer_cover(pose, "head")).load()


def stamp(img, pose, piece, cover=None):
    """Stamp piece on img at pose's head joint, cut by cover."""
    hx, hy = round(pose.j["head"][0]), round(pose.j["head"][1])
    ox, oy = ORIGIN[pose.facing]
    colours = COLOURS[piece]
    shut = piece == "skull" and pose.extra.get("eyes") == "shut"
    px = img.load()
    for x, y, ch in PIECES[piece][pose.facing]:
        if shut and ch in "ew":
            ch = "k" if y == LID_ROW else "S"
        cx, cy = hx + ox + x, hy + oy + y
        if not (0 <= cx < R.CELL and 0 <= cy < R.CELL):
            continue
        if cover is not None and cover[cx, cy]:
            continue
        px[cx, cy] = colours[ch] + (255,)
    return img


def layer(piece):
    """A layer function (pose -> image) drawing one head piece alone."""
    def draw(pose):
        # Not cut by a raised arm, as the painted hair and coif never were:
        # the curved figure's arms sit nearer in, so a cut would need a second
        # sheet, and the engine shares these layers between the figures
        # (salemSharedLayers).
        img = Image.new("RGBA", (R.CELL, R.CELL), (0, 0, 0, 0))
        return stamp(img, pose, piece)
    draw.__name__ = piece
    return draw


def replace_head(img, pose):
    """The painted body layer with its head swapped for the skull: the painted
    head (and its outline ring) is cleared, then the skull is stamped. What is
    nearer than the head stays painted, so a hand in front of the face keeps
    its place."""
    cover = head_cover(pose)
    old = _small(R.part_shape(pose, "head", 1.5)).load()
    # part_shape's inflate leaves the side view's nose its own size, so its
    # outline is cleared by a grown mask, in front of the face only (the same
    # growth under the chin would cut the neck).
    nose = _small(R.grow(R.part_shape(pose, "head"), 2)).load()
    face = pose.j["head"][0] + 7 if pose.facing == "east" else R.CELL
    neck = _small(R.part_shape(pose, "neck", 0.0)).load()
    hy = round(pose.j["head"][1])
    px = img.load()
    for y in range(R.CELL):
        for x in range(R.CELL):
            # Keep the neck below the chin; the skull carries its own chin.
            if (old[x, y] or (x > face and y < hy + 7 and nose[x, y])) and not cover[x, y] and not (neck[x, y] and y > hy + 8):
                px[x, y] = (0, 0, 0, 0)
    return stamp(img, pose, "skull", cover)
