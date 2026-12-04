"""Paint the rooms' seats (LLM-1067): client/assets/interiors/seats.png.

    python tools/interior-art/seats.py            # paint the sheet
    python tools/interior-art/seats.py --check    # and that it is current

Each seat is two pictures, what is behind its sitter and what is in front of
them, drawn round the seated villager (tools/char-art/target/chair.py). The
client draws the sitter between them: interior_rooms.gd's SEATS says where each
picture is on this sheet (CELLS here) and a room's `seats` where they stand.
"""
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "char-art", "target"))
import chair  # noqa: E402

OUT = os.path.normpath(os.path.join(HERE, "..", "..", "client", "assets", "interiors", "seats.png"))
# Each seat's picture behind its sitter: (x, y, w, h); the one before them is
# right of it.
CELLS = {"ladder": (0, 0, chair.W, chair.H), "great": (80, 0, chair.W, chair.H), "stool": (160, 0, chair.W, chair.H),
         "bench": (0, 72, chair.BENCH_W, chair.BENCH_H)}


def paint():
    sheet = Image.new("RGBA", (240, 104), (0, 0, 0, 0))
    for kind, (x, y, w, _h) in CELLS.items():
        for i, part in enumerate(getattr(chair, kind)()):
            sheet.paste(part, (x + i * w, y))
    return sheet


if __name__ == "__main__":
    if "--check" in sys.argv[1:]:
        saved = Image.open(OUT).convert("RGBA")
        if saved.size != paint().size or saved.tobytes() != paint().tobytes():
            sys.exit("seats.png differs from a fresh paint (rerun seats.py)")
    else:
        paint().save(OUT)
        print("painted", OUT)
