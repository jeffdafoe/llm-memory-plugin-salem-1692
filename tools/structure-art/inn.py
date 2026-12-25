"""The Inn (LLM-1586): two storeys of red clapboard under grey shingles, two dormers, a
brick chimney right of the middle, facing almost south and turned the other way from the
Tavern.

    python tools/structure-art/inn.py            # writes client/assets/structures/inn*.png
    python tools/structure-art/inn.py --out DIR
    python tools/structure-art/inn.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The house was painted large by an image model (paintings/inn.webp, prompts and what was done
to it after in paintings/inn.json). painted_house.py does the rest, from the measures here:
it shrinks it, snaps it to our colours, gives it its outline and its shadow on the ground,
lights its windows and opens its door.

The horseshoe over the door, points up, is the ward the engine counts: the placement carries
ward_horseshoe. The sign is a bed.

The sheets, shown at render_scale 1:

  inn.png         two frames: day, lit
  inn-door.png    the door standing open at each of the steps, inward on its west hinges:
                  day, and below it lit. Each is the box round the doorway;
                  building_doors.gd lays it over the picture

window_glow.py paints the light that the lit house throws, from the plan here: run it
after this. The plan is in units of 2 px, as in the other painters: u runs along the
front from the left corner (0) to the right one (UW), v back along the west end.
"""

import argparse
import os

from PIL import Image, ImageDraw

import painted_house as H
from painted_house import B, C

MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1586-inn-exterior_up.sql")
ASSET = "cc041321-f924-4204-ad41-0e6688cafb0e"

RED = ["2f120f", "431915", "551f1a", "64261f", "702b25", "7c332b", "883c33", "96483c"]
CREAM = ["5e4a3a", "7a6856", "968672", "aa9a84", "c0ae94", "d4c3a8"]
SHINGLE = ["1b1612", "2b231d", "40372e", "544a40", "655b4f", "766a5e", "857869", "998876"]
BRICK = ["3e231c", "5a3227", "704234", "865342", "9c6650"]
PLANK = ["271f17", "413123", "533f2d", "634b33", "70533a", "806245"]
GLASS = ["12161c", "1e252e", "2c3641", "404c58"]
SIGN = ["1c2c4e", "2a4170", "355290", "8c2a20", "b0382a", "ddd0b2", "efe4c8"]
COLOURS = list(dict.fromkeys(RED + CREAM + SHINGLE + BRICK + PLANK + GLASS + SIGN + C.COLOURS))

WIDE = 344                          # the house, px wide: its door fits a villager, and it is smaller than the Tavern
K = WIDE / 917                      # px for each px of the painting
AT = (8, 10)                        # the art's place on its frame
FRAME = (376, 336)
FW, FH = FRAME[0] // 2, FRAME[1] // 2

# ---------------------------------------------------------------- the plan

LEFT, NEAR, BACK = (122, 840), (862, 761), (43, 764)      # the foot of the walls on the painting: the front, then the west end's back


def on_frame(x, y):
    """A point of the painting on the frame, px."""
    return AT[0] + x * K, AT[1] + y * K


UW, VD = (NEAR[0] - LEFT[0]) * K / 2, 40.0
N = tuple(c / 2 for c in on_frame(*NEAR))
A = (-1.0, (LEFT[1] - NEAR[1]) / (NEAR[0] - LEFT[0]))
BV = ((BACK[0] - LEFT[0]) * K / 2 / VD, (BACK[1] - LEFT[1]) * K / 2 / VD)
G, E = 39.0, 73.0                   # the beam under the upper storey, the eaves


def gp(u, v, h=0.0):
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


# The door stands in the middle of its tile, one east of the anchor's, and the front's foot
# on the tiles before it.
ANCHOR_PX = (170, 272)
DOOR = (63.4, 78.8, 29.8)           # u, u, its head


# ---------------------------------------------------------------- the painting

DOORWAY = [(459, 642), (542, 634), (542, 786), (459, 793)]      # the leaf, shut: hinges on the left
FLUE = [(521, 9), (566, 5), (580, 12), (529, 17)]
LAMP = [(574, 659), (588, 657), (588, 674), (575, 676)]         # the horn of the lantern by the door
# The glass: a box round each light, how bright its fire is, and what stands in it. Two of
# the guests' rooms are dark.
WINDOWS = [((702, 608, 750, 698), 0.84, "figure"), ((257, 655, 306, 751), 0.7, ""), ((78, 622, 95, 722), 0.55, ""),
           ((259, 455, 309, 549), 0.5, "cloth"), ((703, 410, 751, 501), 0.34, "cloth"), ((267, 290, 307, 358), 0.42, "")]


def painting():
    im = Image.open(os.path.join(H.HERE, "paintings", "inn.webp")).convert("RGBA")
    ImageDraw.Draw(im).polygon(FLUE, fill=(20, 15, 13, 255))
    return im


def shadows():
    """Down and to the right: off the east end, and a strip along the front's foot."""
    near, left = on_frame(*NEAR), on_frame(*LEFT)
    return [[(near[0] - 20, near[1] - 30), (near[0] + 30, near[1] - 22), (near[0] + 32, near[1] - 8), (near[0] + 12, near[1] + 9), (near[0] - 30, near[1] + 10)],
            [(left[0] + 4, left[1] - 6), (left[0] + 12, left[1] + 5), (near[0] - 20, near[1] + 10), (near[0] - 10, near[1] - 8)]]


HOUSE = H.House("inn", "INN", ASSET, painting, COLOURS, WIDE, K, AT, FRAME, A, BV, ANCHOR_PX, FLUE, LAMP, DOORWAY, WINDOWS,
                angles=(32, 54, 90),         # the end wall is on the west: the leaf is soon behind the jamb
                floor=(-8, -14), shadows=shadows())


def main():
    ap = argparse.ArgumentParser(description="Paint the Inn.")
    ap.add_argument("--out", default=H.OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    HOUSE.save(args.out, args.check, MIGRATION)


if __name__ == "__main__":
    main()
