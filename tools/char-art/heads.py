"""Head pieces (LLM-1067): the skull with its face, the collar-length and cropped
hair, and the coif, cut from the approved drawings (target/views.py).

Each target character becomes a placeholder colour of the layer's slot, so the
dye system recolours the pieces like any other layer: hair in the 5-colour hair
ramp, the coif in the 4-colour c4 ramp, the skull in the skin ramp plus the three
head colours of rig.py, the eyes in the fixed outline black and eye white.
"""
import os
import sys

import rig as R

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import views as V  # noqa: E402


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
    if facing != "east":
        bald = {1: (12, 19), 2: (10, 21), 3: (9, 22), 4: (8, 23), 5: (8, 23), 6: (7, 24)}
    else:
        bald = {1: (12, 19), 2: (10, 21), 3: (8, 22), 4: (7, 23), 5: (7, 24), 6: (6, 24), 7: (6, 24)}
    for y, (a, b) in bald.items():                           # a full round crown, not an egg's
        for x in range(a, b + 1):
            top = x < bald.get(y - 1, (99, -1))[0] or x > bald.get(y - 1, (99, -1))[1]
            skin[(x, y)] = "k" if x in (a, b) or top else "l" if x < a + 2 or y == 2 or ((x - 12) / 3.2) ** 2 + ((y - 4.6) / 1.6) ** 2 < 1 else "S"
        for x in [q for q, r in list(skin) if r == y and not a <= q <= b]:
            del skin[(x, y)]
    if facing == "east":
        for y in range(15, 18):                              # no seam down from the ear ...
            skin[(14, y)] = "s" if y == 17 else "S"
        for x in range(9, 15):                               # ... and the nape runs on into the neck
            skin[(x, 18)] = "k" if x < 12 else "s"
        for y, x0 in ((19, 12), (20, 13)):
            for x in range(x0, 18):
                skin[(x, y)] = "k" if x == x0 else "s"
        skin[(15, 10)] = skin[(16, 10)] = "k"                # the top of the ear, which short hair hides
        skin[(6, 8)], skin[(7, 8)], skin[(15, 18)] = "k", "l", "s"
        for q in ((24, 8), (25, 9)):                         # the brow, upright over the eye
            skin[q] = "k"
    else:
        for x in range(13, 18) if facing == "north" else ():  # the nape's hollow
            skin[(x, 18)] = "s"
    return [(x, y, ch) for (x, y), ch in sorted(skin.items(), key=lambda kv: (kv[0][1], kv[0][0]))]


FACINGS = ("south", "east", "north")
PIECES = {
    "skull": {f: _skull(f) for f in FACINGS},
    "hair": {f: _pick(_grid("MAN", f), HAIR, 21) for f in FACINGS},
    "hair_cropped": {f: _pick(_grid("MAN_CROP", f), HAIR, 20) for f in FACINGS},
    "coif": {f: _pick(_grid("WOMAN", f), "1234", 20) for f in FACINGS},
}
PIECES["hair_cropped"]["east"] += [(14, y, "o") for y in (15, 16, 17)]
COLOURS = {"skull": SKIN_MAP, "hair": HAIR_MAP, "hair_cropped": HAIR_MAP, "coif": COIF_MAP}

# Facing south the eyes are rows 12-15 of the grid; asleep (doze) they shut
# to a lid on row 14.
LID_ROW = 14


