"""Paints salem's small UI art (LLM-970): the speech bubble, the note pinned
to a door and the room window's wear plaque (LLM-858). Every pixel is drawn
here, no pack art.

    python tools/landscape-art/ui.py
    python tools/landscape-art/ui.py --out DIR   # elsewhere (prototypes)
    python tools/landscape-art/ui.py --check     # the bubble's 9-slice contract, sizes, a fresh paint

Writes client/assets/ui/:

    speech-bubble.png   64x48, the 9-slice speech_bubble.gd draws
    door-note.png       16x21, the paper world.gd pins to a door
    wear-plaque.png     35x18, the 9-slice interior_panel.gd lays on the room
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
# The room window's "this place is worn" sign, knocked together from three
# planks of weathered lumber laid one above another: their long edges are
# sawn straight, but no two planks end at the same place and each end is
# splintered (the end grain rough and darker). Each plank is its own shade,
# lit along its top and shaded along its bottom, with a dark seam between
# them, a nail at each plank's end and a knot in one. A soft shadow falls a
# pixel to the lower right. The words are burnt into it by the client, in
# dark brown.
#
# interior_panel.gd 9-slices it across only: columns PLAQUE_SLICE to
# W - PLAQUE_SLICE - 2 are the same top to bottom (the grain runs level), so
# the middle stretches to fit the words and the uneven ends stay whole. Its
# height is never stretched. Drawn at 3 screen pixels per art pixel.

PLAQUE_SLICE = 11
PLAQUE = (PLAQUE_SLICE * 2 + 12 + 1, 18)   # three planks and two seams, 17 rows; the shadow a pixel out
SIGN_H = 17
# Each plank: (first row, last row, base, light, dark). Slightly different
# lumber, so they read as three pieces.
PLANKS = (
    (0, 3, rgb("a68c66"), rgb("bea681"), rgb("8a7152")),
    (5, 11, rgb("9a8160"), rgb("b09775"), rgb("7f684b")),
    (13, 16, rgb("ab9370"), rgb("c2ab88"), rgb("8e7656")),
)
SEAM = rgb("2a2017")
END_GRAIN = rgb("6e5940")
END_DEEP = rgb("54432f")
NAIL = rgb("2b2622")
NAIL_LIT = rgb("6b625a")
SHADOW = (0, 0, 0, 120)
# Where each plank's end stops, in from the sheet's edge, per row of the
# plank (left end, then right end): uneven between planks, splintered within
# one. A value a row of the plank: the outer planks are four rows, the
# middle one, wider, carries the words.
ENDS_L = ((3, 1, 2, 4), (0, 2, 1, 0, 1, 2, 3), (6, 4, 5, 7))
ENDS_R = ((1, 0, 2, 3), (6, 4, 5, 5, 7, 6, 5), (2, 4, 3, 5))
KNOT = (PLAQUE[0] - 1 - 9, 8)                      # in the middle plank's right end


def plank_at(y):
    for i, (top, bottom, *_c) in enumerate(PLANKS):
        if top <= y <= bottom:
            return i
    return None


def on_sign(x, y):
    W = PLAQUE[0] - 1
    if not (0 <= y < SIGN_H and 0 <= x < W):
        return False
    i = plank_at(y)
    if i is None:
        return False
    r = y - PLANKS[i][0]
    return ENDS_L[i][r] <= x <= W - 1 - ENDS_R[i][r]


def paint_plaque():
    W, H = PLAQUE
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    px = im.load()
    for y in range(H):
        for x in range(W):
            if not on_sign(x, y):
                if on_sign(x - 1, y - 1):
                    px[x, y] = SHADOW
                elif plank_at(y) is None and 0 <= y < SIGN_H and on_sign(x, y - 1) and on_sign(x, y + 1):
                    px[x, y] = SEAM + (255,)
                continue
            i = plank_at(y)
            top, bottom, base, light, dark = PLANKS[i]
            # The end grain: the first two columns in from a splintered end.
            end = not on_sign(x - 1, y) or not on_sign(x + 1, y)
            near_end = not on_sign(x - 2, y) or not on_sign(x + 2, y)
            if end:
                c = END_DEEP
            elif near_end:
                c = END_GRAIN
            elif y == top:
                c = light
            elif y == bottom:
                c = dark
            elif y == top + 1:
                c = tuple(min(255, v + 6) for v in base)
            else:
                c = base
            px[x, y] = c + (255,)
    # A nail near each plank's ends, on its middle row.
    for i, (top, bottom, *_c) in enumerate(PLANKS):
        mid = (top + bottom) // 2
        r = mid - top
        for nx in (ENDS_L[i][r] + 3, W - 2 - ENDS_R[i][r] - 4):
            px[nx, mid] = NAIL_LIT + (255,)
            px[nx + 1, mid] = NAIL + (255,)
    kx, ky = KNOT
    px[kx, ky] = END_DEEP + (255,)
    px[kx + 1, ky] = END_GRAIN + (255,)
    return im


def check_plaque(im):
    """The across-only 9-slice contract interior_panel.gd relies on: the
    middle columns are the same top to bottom, the ends PLAQUE_SLICE wide
    (the right one and the shadow's column)."""
    W, H = im.size
    px = im.load()
    col = lambda x: [px[x, y] for y in range(H)]
    ok = True
    for x in range(PLAQUE_SLICE, W - PLAQUE_SLICE - 1):
        if col(x) != col(PLAQUE_SLICE):
            print(f"plaque: column {x} differs from column {PLAQUE_SLICE} (the middle must stretch cleanly)")
            ok = False
    for ends in (ENDS_L, ENDS_R):
        mids = [e[((t + b) // 2) - t] for e, (t, b, *_c) in zip(ends, PLANKS)]
        if max(max(e) for e in ends) >= PLAQUE_SLICE or max(mids) + 5 > PLAQUE_SLICE:
            print("plaque: a plank's end or its nail reaches past the end slice")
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
