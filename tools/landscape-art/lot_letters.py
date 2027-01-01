"""The letters that are cut into the posts of the house lots (LLM-1716).

    python tools/landscape-art/lot_letters.py            # writes client/assets/house-lots/lot-letters.png
    python tools/landscape-art/lot_letters.py --check    # the sheet is a fresh paint

One row of 27 cells, A to Z and a cross for a name that begins with none of them. A cut is fresh
wood, paler than the post, with its upper edge in shade: light comes from the upper left. They
are drawn by hand, as a post is eight px wide. client/scripts/lot_marks.gd puts them on the post.
"""
import argparse
import os

from PIL import Image

SHEET = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "client", "assets", "house-lots", "lot-letters.png")
CELL = (7, 9)           # a letter of 5 x 7 with a px of room round it
CUT, SHADE = (226, 200, 150, 255), (58, 38, 24, 255)
LETTERS = {
    "A": "01110 10001 10001 11111 10001 10001 10001", "B": "11110 10001 10001 11110 10001 10001 11110",
    "C": "01111 10000 10000 10000 10000 10000 01111", "D": "11110 10001 10001 10001 10001 10001 11110",
    "E": "11111 10000 10000 11110 10000 10000 11111", "F": "11111 10000 10000 11110 10000 10000 10000",
    "G": "01111 10000 10000 10011 10001 10001 01111", "H": "10001 10001 10001 11111 10001 10001 10001",
    "I": "11111 00100 00100 00100 00100 00100 11111", "J": "00111 00010 00010 00010 00010 10010 01100",
    "K": "10001 10010 10100 11000 10100 10010 10001", "L": "10000 10000 10000 10000 10000 10000 11111",
    "M": "10001 11011 10101 10101 10001 10001 10001", "N": "10001 11001 10101 10101 10011 10001 10001",
    "O": "01110 10001 10001 10001 10001 10001 01110", "P": "11110 10001 10001 11110 10000 10000 10000",
    "Q": "01110 10001 10001 10001 10101 10010 01101", "R": "11110 10001 10001 11110 10100 10010 10001",
    "S": "01111 10000 10000 01110 00001 00001 11110", "T": "11111 00100 00100 00100 00100 00100 00100",
    "U": "10001 10001 10001 10001 10001 10001 01110", "V": "10001 10001 10001 10001 10001 01010 00100",
    "W": "10001 10001 10001 10101 10101 11011 10001", "X": "10001 10001 01010 00100 01010 10001 10001",
    "Y": "10001 10001 01010 00100 00100 00100 00100", "Z": "11111 00001 00010 00100 01000 10000 11111",
    "+": "00000 00100 00100 11111 00100 00100 00000",
}


def sheet():
    out = Image.new("RGBA", (CELL[0] * len(LETTERS), CELL[1]))
    for i, rows in enumerate(LETTERS.values()):
        cut = {(x, y) for y, row in enumerate(rows.split()) for x, c in enumerate(row) if c == "1"}
        for x, y in cut:
            if (x - 1, y - 1) not in cut:
                out.putpixel((i * CELL[0] + x, y), SHADE)
        for x, y in cut:
            out.putpixel((i * CELL[0] + x + 1, y + 1), CUT)
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true")
    if ap.parse_args().check:
        with Image.open(SHEET) as had:
            if had.convert("RGBA").tobytes() != sheet().tobytes():
                raise SystemExit("lot-letters.png is not a fresh paint")
        return
    sheet().save(SHEET)
    print(os.path.normpath(SHEET), sheet().size)


if __name__ == "__main__":
    main()
