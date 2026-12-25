"""The Tavern (LLM-1584): fieldstone below, ochre plaster and oak above, a gabled porch
of two storeys over the door, facing almost south.

    python tools/structure-art/tavern.py            # writes client/assets/structures/tavern*.png
    python tools/structure-art/tavern.py --out DIR
    python tools/structure-art/tavern.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The house was painted large by an image model (paintings/tavern.webp, prompts and what
was done to it after in paintings/tavern.json). painted_house.py does the rest, from the
measures here: it shrinks it, snaps it to our colours, gives it its outline and its shadow
on the ground, lights its windows and opens its door.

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
import os

from PIL import Image, ImageDraw

import painted_house as H
from painted_house import B, C

MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1584-tavern-exterior_up.sql")
ASSET = "c0931ece-b4ae-4e51-9ba8-a095b7687300"

OCHRE = ["6e5230", "866538", "9c7840", "b08848", "c29852", "d0a65c", "dcb468", "e6c27a", "b87f3e", "c8924a"]
OAK = ["1b140f", "2a1f17", "3c2d21", "503c2c", "644c38", "785c44", "8c6e52", "120d0a"]
STONE = ["33322e", "4a4942", "605e54", "767468", "8c8a7c", "a19e8e", "6a6450", "7e6a56"]
SIGN = ["3a1614", "561f1c", "6e2a24", "84352c", "cfc39c", "e4d9b2", "f2eac8"]
MOSS = ["3a4022", "505628", "687034"]
COLOURS = list(dict.fromkeys(OCHRE + OAK + STONE + SIGN + MOSS + C.COLOURS))

WIDE = 420                          # the house, px wide: its door is as high as a villager
K = WIDE / 935                      # px for each px of the painting
AT = (8, 10)                        # the art's place on its frame
FRAME = (464, 392)
FW, FH = FRAME[0] // 2, FRAME[1] // 2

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
    im = Image.open(os.path.join(H.HERE, "paintings", "tavern.webp")).convert("RGBA")
    ImageDraw.Draw(im).polygon(FLUE, fill=(20, 15, 13, 255))
    return im


def shadows():
    near, left, back = (on_frame(*p) for p in (NEAR, LEFT, BACK))
    foot = on_frame(778, 826)        # the porch's near corner
    return [[(near[0] - 26, near[1] - 2), back, (back[0] + 30, back[1] + 7), (near[0] + 20, near[1] + 9), (foot[0] + 14, foot[1] + 6), (foot[0] - 16, foot[1] - 2)],
            [(left[0] + 6, left[1] - 6), (left[0] + 10, left[1] + 13), (foot[0] - 60, foot[1] + 6), (foot[0] - 20, foot[1] - 12)]]


HOUSE = H.House("tavern", "TAVERN", ASSET, painting, COLOURS, WIDE, K, AT, FRAME, A, BV, ANCHOR_PX, FLUE, LAMP, DOORWAY, WINDOWS,
                angles=(70, 84, 100),        # late steps: the leaf narrows on a still hinge
                floor=(9, 18), shadows=shadows())


def main():
    ap = argparse.ArgumentParser(description="Paint the Tavern.")
    ap.add_argument("--out", default=H.OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    HOUSE.save(args.out, args.check, MIGRATION)


if __name__ == "__main__":
    main()
