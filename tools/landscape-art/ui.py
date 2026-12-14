"""Paints salem's small UI art (LLM-970): the speech bubble, the note pinned
to a door and the room window's wear plaque (LLM-858). Every pixel is drawn
here, no pack art.

    python tools/landscape-art/ui.py
    python tools/landscape-art/ui.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/ui.py --check     # the bubble's 9-slice contract, sizes, a fresh paint

Writes client/assets/ui/:

    speech-bubble.png   64x48, the 9-slice speech_bubble.gd draws
    door-note.png       16x21, the paper world.gd pins to a door
    wear-plaque.png     48x18, the 9-slice interior_panel.gd lays on the room
                        window's title band when the place is worn

The bubble keeps the layout speech_bubble.gd's constants describe, so the
code reads it unchanged: column 40 and the columns beside it are the same top
to bottom (repeating it widens the bubble), rows 16 to 32 are all the same
(repeating one of them makes it taller), the top band is rows 0-15, the
bottom band rows 33-47, and the tail's point is pixel (12, 38). The text sits
at (15, 14) with room 34x3 before the bubble grows; the fill ends at column 50
and row 34. It is drawn at 2 screen pixels per art pixel, like the rest of
the UI's pixel art. The door note is density 2 (16x21, shown
at scale 1, a little larger than the old paper), like the painted village
around it.
"""

import argparse
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
OUT_DIR = os.path.normpath(os.path.join(HERE, "..", "..", "client", "assets", "ui"))


def rgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


# --- speech bubble ------------------------------------------------------------
#
# Parchment in walnut ink: a warm cream fill, a dark brown outline with
# rounded corners, a lit top edge and a shaded bottom and right edge just
# inside the outline, and a short hooked tail off the bottom-left corner.

BUBBLE = (64, 48)
BODY = (11, 11, 52, 36)       # left, top, right, bottom of the outline, inclusive
RADIUS = 4
TAIL_TIP = (12, 38)
SLICE_COL = 40
TOP_ROWS = 16
MIDDLE_ROWS = (16, 32)        # inclusive: all identical
BOTTOM_ROW = 33
TEXT_ORIGIN = (15, 14)        # compact coordinates (no middle rows)
TEXT_ROOM = (34, 3)
LAST_FILL_COL = 50
LAST_FILL_ROW = 34            # sheet row

INK = rgb("2a1c12")           # the outline, and speech_bubble.gd STEM_COLOR
FILL = rgb("f3e8cf")
LIT = rgb("fcf6e6")
SHADE = rgb("dcc9a4")


def in_body(x, y):
    """The rounded rectangle BODY, outline included."""
    l, t, r, b = BODY
    if not (l <= x <= r and t <= y <= b):
        return False
    # Distance into a corner square, measured to pixel centres.
    cx = l + RADIUS if x < l + RADIUS else (r - RADIUS if x > r - RADIUS else x)
    cy = t + RADIUS if y < t + RADIUS else (b - RADIUS if y > b - RADIUS else y)
    return (x - cx) ** 2 + (y - cy) ** 2 <= RADIUS * RADIUS + 1


# The tail, as rows of (first, last) inside columns, below the body's bottom
# outline row; its point is TAIL_TIP.
TAIL_ROWS = {
    BODY[3]: (16, 21),   # the opening through the bottom outline
    BODY[3] + 1: (14, 18),
    BODY[3] + 2: (12, 15),
}


def in_tail(x, y):
    span = TAIL_ROWS.get(y)
    return span is not None and span[0] <= x <= span[1]


def paint_bubble():
    W, H = BUBBLE
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    px = im.load()
    l, t, r, b = BODY

    def shape(x, y):
        return in_body(x, y) or in_tail(x, y)

    for y in range(H):
        for x in range(W):
            if not shape(x, y):
                continue
            edge = not all(shape(x + dx, y + dy) for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)))
            # The tail's opening breaks the bottom outline: those pixels are
            # inside the tail, so they fill rather than draw ink.
            if y == b and in_tail(x, y) and TAIL_ROWS[y][0] < x < TAIL_ROWS[y][1]:
                edge = False
            if edge or (x, y) == TAIL_TIP:
                px[x, y] = INK + (255,)
            elif y == t + 1 and l + RADIUS - 1 <= x <= r - RADIUS + 1:
                px[x, y] = LIT + (255,)
            elif (y == b - 1 and x > TAIL_ROWS[b][1]) or x == r - 1:
                px[x, y] = SHADE + (255,)
            else:
                px[x, y] = FILL + (255,)
    return im


# --- door note ---------------------------------------------------------------
#
# A sheet of laid paper tacked to the door at its top centre: a few lines of
# hand-written ink, uneven in length and height, the lower right corner
# curling forward with a soft shadow under it, and a dark iron tack with a
# lit head. The paper fills the frame, so at scale 1 it is a little larger in
# the world than the old 7x9 note at scale 2.

NOTE = (16, 21)
PAPER = rgb("ecdcb8")
PAPER_LIT = rgb("f6ead0")
PAPER_EDGE = rgb("b89c6c")
PAPER_SHADE = rgb("cdb68a")
INK_LINE = rgb("5e4a36")
TACK = rgb("26211d")
TACK_RIM = rgb("4a423b")
TACK_LIT = rgb("b3aca2")

# Lines of writing: (base row, first x, last x, the columns left blank
# between words, the columns where the hand dips a pixel, bold). Handwriting
# is uneven: lines stop short and the pen drifts; a bold line is pressed
# harder, two pixels deep. The last line is a short signature to the right.
WRITING = (
    (6, 3, 12, (7,), (10, 11), True),
    (10, 3, 11, (6, 7), (9, 10), False),
    (13, 3, 12, (5, 9), (11, 12), False),
    (17, 7, 11, (), (8, 9), False),
)


def paint_door_note():
    W, H = NOTE
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    px = im.load()
    l, t, r, b = 0, 2, W - 1, H - 1

    # The curled corner: the bottom-right triangle is turned up, so the paper
    # there is cut away and a folded flap lies over it.
    def cut(x, y):
        return x + y > r + b - 4

    for y in range(t, b + 1):
        for x in range(l, r + 1):
            if cut(x, y):
                continue
            edge = x in (l, r) or y in (t, b) or cut(x + 1, y) or cut(x, y + 1)
            if edge:
                px[x, y] = PAPER_EDGE + (255,)
            elif x == l + 1 or y == t + 1:
                px[x, y] = PAPER_LIT + (255,)
            else:
                px[x, y] = PAPER + (255,)
    # The flap: the corner folded back over the face, its underside darker.
    for (x, y) in ((r - 3, b - 1), (r - 2, b - 2), (r - 1, b - 3), (r - 2, b - 1), (r - 1, b - 2), (r - 3, b - 2), (r - 2, b - 3)):
        px[x, y] = PAPER_SHADE + (255,)
    # A soft shadow on the door under the lifted corner.
    for (x, y) in ((r, b - 1), (r, b), (r - 1, b)):
        px[x, y] = (0, 0, 0, 55)
    # The writing: each line one pixel high (two when bold), dipping a pixel
    # here and there.
    for row, x0, x1, gaps, dips, bold in WRITING:
        for x in range(x0, x1 + 1):
            if x in gaps:
                continue
            y = row + (1 if x in dips else 0)
            for yy in ((y, y + 1) if bold else (y,)):
                if px[x, yy][3] == 255 and px[x, yy][:3] in (PAPER, PAPER_LIT):
                    px[x, yy] = INK_LINE + (240,)
    # The tack: a dark round head three pixels across, with a lit spot,
    # through the top centre.
    cx = W // 2 - 1
    for (x, y), col in (
        ((cx, 0), TACK_RIM), ((cx + 1, 0), TACK_RIM),
        ((cx - 1, 1), TACK_RIM), ((cx, 1), TACK), ((cx + 1, 1), TACK), ((cx + 2, 1), TACK_RIM),
        ((cx - 1, 2), TACK_RIM), ((cx, 2), TACK), ((cx + 1, 2), TACK), ((cx + 2, 2), TACK_RIM),
        ((cx, 3), TACK_RIM), ((cx + 1, 3), TACK_RIM),
        ((cx, 1), TACK_LIT),
    ):
        px[x, y] = col + (255,)
    return im


# --- wear plaque -------------------------------------------------------------
#
# A small walnut nameplate for the room window's frame, which is dark with
# its title in gold-cream: a near-black outline with rounded corners, a brass
# bead inside it (lit along the top and left, shaded along the bottom and
# right), a dark groove, and a walnut field with level grain, its top row
# catching the light and its bottom row in shade, and a brass stud in each
# corner. The words are drawn on it by the client, in the title's gold-cream.
#
# interior_panel.gd 9-slices it across only: columns PLAQUE_SLICE to
# W - PLAQUE_SLICE - 1 are the same top to bottom (the grain runs level), so
# the middle stretches to fit the words and the corners and studs stay whole.
# Its height is never stretched. Drawn at 2 screen pixels per art pixel.

PLAQUE = (48, 18)
PLAQUE_SLICE = 6
PLAQUE_RADIUS = 2
PLAQUE_OUTLINE = rgb("140d08")
BRASS = rgb("b08a4a")
BRASS_LIT = rgb("e2c07a")
BRASS_SHADE = rgb("6e5428")
GROOVE = rgb("21150c")
WALNUT = rgb("3d2717")
WALNUT_DARK = rgb("33200f")
WALNUT_LIGHT = rgb("47301d")
WALNUT_TOP = rgb("543a24")
WALNUT_FOOT = rgb("2c1b0e")
# The field's grain, a colour a row from the top of the field down.
GRAIN = (WALNUT_TOP, WALNUT, WALNUT_LIGHT, WALNUT, WALNUT, WALNUT_DARK, WALNUT,
         WALNUT_LIGHT, WALNUT, WALNUT_DARK, WALNUT, WALNUT_FOOT)
STUDS = ((4, 4), (42, 4), (4, 12), (42, 12))   # each stud's top-left pixel


def in_plaque(x, y, inset):
    """The plaque's rounded rectangle, `inset` pixels in from its edge."""
    W, H = PLAQUE
    l, t, r, b = inset, inset, W - 1 - inset, H - 1 - inset
    if not (l <= x <= r and t <= y <= b):
        return False
    rad = max(0, PLAQUE_RADIUS - inset)
    cx = l + rad if x < l + rad else (r - rad if x > r - rad else x)
    cy = t + rad if y < t + rad else (b - rad if y > b - rad else y)
    return (x - cx) ** 2 + (y - cy) ** 2 <= rad * rad + 1


def paint_plaque():
    W, H = PLAQUE
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    px = im.load()
    for y in range(H):
        for x in range(W):
            if not in_plaque(x, y, 0):
                continue
            if not in_plaque(x, y, 1):
                c = PLAQUE_OUTLINE
            elif not in_plaque(x, y, 2):
                # The bead: lit where it faces up or left, shaded down or right.
                if y == 1 or (x == 1 and y < H - 2):
                    c = BRASS_LIT
                elif y == H - 2 or x == W - 2:
                    c = BRASS_SHADE
                else:
                    c = BRASS
            elif not in_plaque(x, y, 3):
                c = GROOVE
            else:
                c = GRAIN[y - 3]
            px[x, y] = c + (255,)
    for sx, sy in STUDS:
        px[sx, sy] = BRASS_LIT + (255,)
        px[sx + 1, sy] = BRASS + (255,)
        px[sx, sy + 1] = BRASS + (255,)
        px[sx + 1, sy + 1] = BRASS_SHADE + (255,)
    return im


def check_plaque(im):
    """The across-only 9-slice contract interior_panel.gd relies on."""
    W, H = im.size
    px = im.load()
    col = lambda x: [px[x, y] for y in range(H)]
    ok = True
    for x in range(PLAQUE_SLICE, W - PLAQUE_SLICE):
        if col(x) != col(PLAQUE_SLICE):
            print(f"plaque: column {x} differs from column {PLAQUE_SLICE} (the middle must stretch cleanly)")
            ok = False
    for sx, sy in STUDS:
        if PLAQUE_SLICE <= sx <= W - PLAQUE_SLICE - 2:
            print(f"plaque: the stud at {sx} is in the stretched middle")
            ok = False
    return ok


# --- output -----------------------------------------------------------------

def paint_all():
    return {"speech-bubble.png": paint_bubble(), "door-note.png": paint_door_note(),
            "wear-plaque.png": paint_plaque()}


SIZES = {"speech-bubble.png": BUBBLE, "door-note.png": NOTE, "wear-plaque.png": PLAQUE}


def check_bubble(im):
    """The 9-slice contract speech_bubble.gd relies on."""
    ok = True
    W, H = im.size
    px = im.load()
    row = lambda y: [px[x, y] for x in range(W)]
    col = lambda x: [px[x, y] for y in range(H)]
    for y in range(MIDDLE_ROWS[0] + 1, MIDDLE_ROWS[1] + 1):
        if row(y) != row(MIDDLE_ROWS[0]):
            print(f"bubble: row {y} differs from row {MIDDLE_ROWS[0]} (the middle rows must repeat)")
            ok = False
    for x in (SLICE_COL - 1, SLICE_COL + 1):
        if col(x) != col(SLICE_COL):
            print(f"bubble: column {x} differs from column {SLICE_COL} (the slice column must repeat)")
            ok = False
    if px[TAIL_TIP][:3] != INK or px[TAIL_TIP][3] != 255:
        print(f"bubble: the tail's point {TAIL_TIP} is not solid ink")
        ok = False
    if any(px[x, y][3] for x in range(W) for y in range(TAIL_TIP[1] + 1, H)):
        print("bubble: something is drawn below the tail's point")
        ok = False
    # The text box must sit inside the fill at the compact size: compact row
    # r is sheet row r in the top band and r - TOP_ROWS + BOTTOM_ROW below.
    tx, ty = TEXT_ORIGIN
    rw, rh = TEXT_ROOM
    for cy in range(ty, ty + rh):
        sy = cy if cy < TOP_ROWS else cy - TOP_ROWS + BOTTOM_ROW
        for x in range(tx, tx + rw):
            if px[x, sy] not in (FILL + (255,), LIT + (255,)):
                print(f"bubble: text room pixel ({x}, compact {cy}) is not fill")
                return False
    if px[LAST_FILL_COL, 20][:3] != FILL or px[LAST_FILL_COL + 1, 20][:3] == FILL:
        print(f"bubble: the fill does not end at column {LAST_FILL_COL}")
        ok = False
    if px[30, LAST_FILL_ROW][:3] != FILL or px[30, LAST_FILL_ROW + 1][:3] == FILL:
        print(f"bubble: the fill does not end at row {LAST_FILL_ROW}")
        ok = False
    return ok


def check(images, out_dir):
    ok = check_bubble(images["speech-bubble.png"])
    ok = check_plaque(images["wear-plaque.png"]) and ok
    for name, im in images.items():
        if im.size != SIZES[name]:
            print(f"{name}: size {im.size}, want {SIZES[name]}")
            ok = False
        on_disk = os.path.join(out_dir, name)
        if not os.path.exists(on_disk):
            print(f"{name}: not written")
            ok = False
            continue
        disk = Image.open(on_disk).convert("RGBA")
        if disk.size != SIZES[name] or disk.tobytes() != im.tobytes():
            print(f"{name}: differs from a fresh paint (run without --check)")
            ok = False
    return ok


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", default=OUT_DIR)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    images = paint_all()
    if args.check:
        sys.exit(0 if check(images, args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name, im in images.items():
        im.save(os.path.join(args.out, name))
        print(os.path.join(args.out, name), im.size)


if __name__ == "__main__":
    main()
