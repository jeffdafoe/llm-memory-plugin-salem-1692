"""LLM-1067: side-on chairs in two parts, drawn at final size round the seated
villager (seat.py): what is behind the sitter and what is in front of them.

Same frame as the figures: (0, 0) is the sitter's grid, facing east, row 63 the
line their feet stand on. A chair runs a little past it (its near legs stand
nearer the viewer than the sitter's feet), so the canvas is W x H with the grid
at column OX.
"""
from PIL import Image, ImageDraw

OX, W, H = 4, 40, 72
OAK = ["24180c", "382614", "4e3620", "664a2c", "7e5e38", "967446", "ae8a56", "c4a068"]
STRAW = ["5a4a24", "7a6630", "9a8440", "b8a058", "d0bc78"]
MADDER = ["3e1610", "5a2018", "782e22", "963e2c", "b0543a"]


def c(hexa):
    return tuple(int(hexa[i:i + 2], 16) for i in (0, 2, 4)) + (255,)


class Part:
    def __init__(self):
        self.im = Image.new("RGBA", (W, H))
        self.d = ImageDraw.Draw(self.im)

    def box(self, x0, y0, x1, y1, col):
        self.d.rectangle((x0 + OX, y0, x1 + OX, y1), fill=c(col))

    def post(self, x, y0, y1, tone=0):
        """A turned post 3 px wide, lit on its left."""
        self.box(x, y0, x + 2, y1, OAK[4 - tone])
        self.box(x, y0, x, y1, OAK[6 - tone])
        self.box(x + 2, y0, x + 2, y1, OAK[1])

    def knob(self, x, y, tone=0):
        self.box(x, y, x + 2, y + 2, OAK[5 - tone])
        self.box(x, y, x + 1, y, OAK[7 - tone])
        self.box(x + 2, y + 1, x + 2, y + 2, OAK[2])
        self.box(x, y + 3, x + 2, y + 3, OAK[1])


SEAT = 53      # the near edge of the seat; the sitter's thighs rest on it


def ladder():
    """(behind, before): a ladder-back chair with a rush seat."""
    b, f = Part(), Part()
    back(b, 25)
    rush(b)
    seat_front(f)
    f.post(5, 33, 68)
    f.knob(5, 29)
    return b.im, f.im


def back(b, top, rungs=(34, 40, 46)):
    """The far posts and legs, and the slats from the near post to the far."""
    b.post(12, top + 4, 62, 2)
    b.knob(12, top, 2)
    b.post(21, SEAT - 3, 62, 2)
    for y in rungs:
        for i in range(5):
            x, t = 7 + i, y - (2 * i + 2) // 3
            b.box(x, t, x, t + 3, OAK[4])
            b.box(x, t, x, t, OAK[6])
            b.box(x, t + 3, x, t + 3, OAK[1])


def rush(b):
    for i, y in enumerate(range(SEAT - 7, SEAT + 1)):
        x0 = 12 - (i * 5) // 7
        for x in range(x0, x0 + 12):
            b.box(x, y, x, y, STRAW[4] if i == 0 else STRAW[2 + (x - x0) % 2] if i % 3 else STRAW[1])


def seat_front(f):
    f.box(7, SEAT, 18, SEAT + 1, STRAW[3])                   # the seat's near edge
    for x in range(8, 18, 2):
        f.box(x, SEAT, x, SEAT + 1, STRAW[1])
    f.box(7, SEAT + 2, 18, SEAT + 3, OAK[4])
    f.box(7, SEAT + 4, 18, SEAT + 4, OAK[1])
    f.box(8, 62, 16, 62, OAK[4])                             # the stretcher
    f.box(8, 63, 16, 63, OAK[1])
    f.post(16, SEAT + 2, 68)


def great():
    """(behind, before): the Inn's great chair, with arms and a red cushion."""
    b, f = Part(), Part()
    back(b, 22, (32, 38))
    rush(b)
    b.box(13, 43, 23, 44, OAK[3])                            # the far arm and its post
    b.box(13, 43, 23, 43, OAK[5])
    b.post(21, 45, SEAT - 4, 2)
    for i, y in enumerate(range(SEAT - 7, SEAT)):            # the cushion
        x0 = 13 - (i * 5) // 7
        b.box(x0, y, x0 + 9, y, MADDER[4] if i == 0 else MADDER[3])
    seat_front(f)
    f.box(9, SEAT - 1, 15, SEAT, MADDER[2])
    f.box(9, SEAT + 1, 15, SEAT + 1, MADDER[0])
    f.post(5, 30, 68)
    f.knob(5, 26)
    f.post(16, 46, 68)
    f.box(8, 44, 19, 46, OAK[5])                             # the near arm
    f.box(8, 44, 19, 44, OAK[7])
    f.box(8, 46, 19, 46, OAK[1])
    return b.im, f.im


BENCH_W, BENCH_H = 96, 30      # art px; the seat's far edge is row 0


def bench():
    """(behind, before): the Inn's long bench seen from the front. The seat's
    top is behind its sitters; its front edge and legs are before them, with
    the floor (and the sitters' feet) showing underneath."""
    parts = [Image.new("RGBA", (BENCH_W, BENCH_H)) for _ in range(2)]
    (b, f) = (ImageDraw.Draw(p) for p in parts)

    def box(d, x0, y0, x1, y1, col):
        d.rectangle((x0, y0, x1, y1), fill=c(col))
    for x in (13, 80):                                       # the far legs
        box(b, x, 12, x + 2, 19, OAK[2])
        box(b, x, 12, x, 19, OAK[3])
    box(b, 1, 0, 94, 11, OAK[5])                             # the seat
    box(b, 1, 0, 94, 0, OAK[7])
    for x, y, n in ((6, 3, 17), (40, 2, 22), (74, 4, 15), (18, 6, 25), (58, 7, 19), (4, 9, 13), (36, 9, 16), (80, 9, 10)):
        box(b, x, y, x + n, y, OAK[4])
        box(b, x + 2, y + 1, x + n - 4, y + 1, OAK[6])
    box(f, 0, 12, 95, 12, OAK[7])                            # its front edge
    box(f, 0, 13, 95, 14, OAK[4])
    box(f, 0, 15, 95, 15, OAK[1])
    for x in (7, 85):                                        # the near legs
        box(f, x, 16, x + 3, 27, OAK[4])
        box(f, x, 16, x, 27, OAK[6])
        box(f, x + 3, 16, x + 3, 27, OAK[1])
        box(f, x, 27, x + 3, 27, OAK[1])
    return parts


def stool():
    """(behind, before): a low joined stool, its seat at a chair's height."""
    b, f = Part(), Part()
    b.post(12, SEAT - 3, 62, 2)
    b.post(21, SEAT - 3, 62, 2)
    for i, y in enumerate(range(SEAT - 7, SEAT + 1)):
        x0 = 12 - (i * 5) // 7
        b.box(x0, y, x0 + 11, y, OAK[7] if i == 0 else OAK[5] if i % 3 else OAK[4])
    f.box(6, SEAT, 18, SEAT + 2, OAK[5])
    f.box(6, SEAT, 18, SEAT, OAK[7])
    f.box(6, SEAT + 3, 18, SEAT + 3, OAK[1])
    f.box(8, 62, 16, 62, OAK[4])
    f.box(8, 63, 16, 63, OAK[1])
    f.post(6, SEAT + 4, 68)
    f.post(16, SEAT + 4, 68)
    return b.im, f.im
