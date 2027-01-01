"""The Meeting House (LLM-1711): a grave, nearly square building of dark weathered
clapboard under a tall mossy hip roof, one big gable over its double door, an open belfry
with a bronze bell on the ridge, facing almost south.

    python tools/structure-art/meeting_house.py            # writes client/assets/structures/meeting_house*.png
    python tools/structure-art/meeting_house.py --out DIR
    python tools/structure-art/meeting_house.py --check    # the sheets equal a fresh paint, the numbers elsewhere are the art's

The house was painted large by an image model (paintings/meeting_house.webp, prompts in
paintings/meeting_house.json). painted_house.py does the rest, from the measures here: it
shrinks it, snaps it to our colours, gives it its outline and its shadow on the ground,
lights its windows and opens its door.

The chimney stands at the back wall and its foot is behind the roof, because the room's
fireplace is on the back wall, under the right gallery (tools/interior-art/meeting_house.py).
Move one only with the other. In the yard are the constable's stocks and whipping post west
of the door, a mounting block east of it.

The sheets, shown at render_scale 1:

  meeting_house.png         two frames: day, lit
  meeting_house-door.png    the two leaves standing open at each of the steps, inward, each
                            on its own jamb: day, and below it lit. Each is the box round
                            the doorway; building_doors.gd lays it over the picture

window_glow.py paints the light that the lit house throws, from the plan here: run it
after this. The plan is in units of 2 px, as in the other painters: u runs along the
front from the left corner (0) to the right one (UW), v back along the east end.
"""

import argparse
import os

from PIL import Image, ImageDraw

import painted_house as H
from painted_house import B, C

MIGRATION = os.path.join(B.ROOT, "migrations", "LLM-1711-meeting-house-painting_up.sql")
ASSET = "ff72e4d7-9e03-4405-81ab-1304fbd4549e"

BOARD = ["181511", "1f1b17", "292420", "352e27", "453b32", "504439", "5b4f43", "6a5d50", "8a7d6d"]
TRIM = ["3a332a", "4b4236", "5c5144", "75695b", "8e8170"]
SHINGLE = ["1b1814", "25221d", "302c24", "3d372e", "4d453a", "5a5244", "685f4f", "786e5e", "887e66"]
MOSS = ["33331f", "45452a", "585836", "6a6a45"]
BRICK = ["372119", "4c2c22", "61392c", "744536", "875445", "98705d"]
PLANK = ["241c14", "33291f", "403122", "554432", "63492f", "795f46", "95785d"]
GLASS = ["12161c", "1e252e", "2c3641", "404c58", "566470"]
BRONZE = ["2a2115", "463620", "64502f", "86703f", "a89058"]
IRON = ["17181a", "26282b", "3a3d41", "54585c"]
STONE = ["464034", "5b554a", "766f63", "8c8474", "a59c8c"]
COLOURS = list(dict.fromkeys(BOARD + TRIM + SHINGLE + MOSS + BRICK + PLANK + GLASS + BRONZE + IRON + STONE))

WIDE = 430                          # the house, px wide: its front is as wide as the room inside, its door a villager and a bit
K = WIDE / 757                      # px for each px of the painting
AT = (10, 10)                       # the art's place on its frame
FRAME = (484, 570)
FW, FH = FRAME[0] // 2, FRAME[1] // 2

# ---------------------------------------------------------------- the plan

LEFT, NEAR, BACK = (23, 891), (643, 944), (735, 790)      # the foot of the walls on the painting: the front, then the east end's back


def on_frame(x, y):
    """A point of the painting on the frame, px."""
    return AT[0] + x * K, AT[1] + y * K


UW, VD = (NEAR[0] - LEFT[0]) * K / 2, 87.0
N = tuple(c / 2 for c in on_frame(*NEAR))
A = (-1.0, (LEFT[1] - NEAR[1]) / (NEAR[0] - LEFT[0]))
BV = ((BACK[0] - NEAR[0]) * K / 2 / VD, (BACK[1] - NEAR[1]) * K / 2 / VD)
E = 87.0                            # the eaves


def gp(u, v, h=0.0):
    du = UW - u
    return (N[0] + du * A[0] + v * BV[0], N[1] + du * A[1] + v * BV[1] - h)


def front(v):
    return lambda s, h: gp(s, v, h)


def side(u):
    return lambda s, h: gp(u, s, h)


def along(x):
    """u of a point of the front, from its x on the painting."""
    return (x - LEFT[0]) * K / 2


# The door stands on its tile, one west of the anchor's and one south.
ANCHOR_PX = (226, 488)
DOOR = (along(286), along(379), 35.0)           # u, u, its head


# ---------------------------------------------------------------- the painting

DOORWAY = [(285, 777), (379, 783), (379, 906), (285, 899)]      # both leaves, shut
FLUE = [(613, 237), (649, 239), (638, 252), (605, 248)]
LAMP = [(402, 812), (410, 811), (410, 823), (402, 822)]         # the horn of the lantern by the door
# The glass: a box round each light, how bright its fire is, and what stands in it. The two
# lower windows by the door, and a lower one in the east end; the galleries are dark.
WINDOWS = [((186, 765, 222, 834), 0.84, "figure"), ((445, 788, 482, 857), 0.7, ""), ((662, 745, 682, 835), 0.5, "")]


def painting():
    im = Image.open(os.path.join(H.HERE, "paintings", "meeting_house.webp")).convert("RGBA")
    ImageDraw.Draw(im).polygon(FLUE, fill=(20, 15, 13, 255))
    return im


def shadows():
    """Down and to the right: off the east end, and a strip along the front's foot."""
    near, left, back = (on_frame(*p) for p in (NEAR, LEFT, BACK))
    return [[(near[0] - 26, near[1] - 2), back, (back[0] + 30, back[1] + 7), (near[0] + 22, near[1] + 9), (near[0] - 20, near[1] + 8)],
            [(left[0] + 4, left[1] - 6), (left[0] + 12, left[1] + 7), (near[0] - 20, near[1] + 8), (near[0] - 10, near[1] - 8)]]


HOUSE = H.House("meeting_house", "MEETING_HOUSE", ASSET, painting, COLOURS, WIDE, K, AT, FRAME, A, BV, ANCHOR_PX, FLUE, LAMP, DOORWAY, WINDOWS,
                angles=(35, 62, 90), floor=(6, 14), shadows=shadows(), double=True)


def main():
    ap = argparse.ArgumentParser(description="Paint the Meeting House.")
    ap.add_argument("--out", default=H.OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    HOUSE.save(args.out, args.check, MIGRATION)


if __name__ == "__main__":
    main()
