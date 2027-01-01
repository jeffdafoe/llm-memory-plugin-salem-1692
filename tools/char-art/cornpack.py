"""Pack Moses's corn and his crib for the village (LLM-1623), from the drawings of the night
watch (target/corn.py, target/crib.py):

    python tools/char-art/cornpack.py
    python tools/char-art/cornpack.py --out DIR   # elsewhere
    python tools/char-art/cornpack.py --check     # the sheets are a fresh pack, nothing cut off

client/assets/trees/corn.png: two plants (rows), five looks (columns): shoots, half grown,
tall, shock, stubble. One shock holds the stalks of many plants, so in autumn only some
plants show it and the others show stubble: that is for the catalog to say. client/assets/structures/corn-crib.png: five fillings (columns), empty
to heaped up, without and with snow (rows). The order is that of the migration.

Then import in Godot, and commit both with their .import files. Needs Pillow.
"""
import argparse
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import corn  # noqa: E402
import crib  # noqa: E402

CORN = os.path.join("client", "assets", "trees", "corn.png")
CRIB = os.path.join("client", "assets", "structures", "corn-crib.png")
SHADOW = (18, 22, 14, 110)     # as landscape-art's build.py has it
CORN_W, CORN_H = 64, 76        # a cell; the drawing's middle (20) is on column 28, its ground (63) on row 70
CRIB_WIDE = 128                # four tiles; in the game it is smaller
CRIB_W, CRIB_H = 148, 108      # its middle on column 68, its ground on row 101
CAST = (0.2, 0.09)             # how much of its height a shadow is long, to the right and down
LOOKS = ((corn.shoots, None), (corn.half_grown, CAST), (corn.tall, CAST), (corn.shock, CAST), (corn.stubble, None))


def rgba(c):
    return tuple(int((c + "ff")[i:i + 2], 16) for i in (0, 2, 4, 6))


def cell(f, size, mid, ground, cast):
    """The drawing with its shadow on the ground, to the lower right as of all that stands
    in the village. cast: as CAST, or None for what is too low for one."""
    im = Image.new("RGBA", size)
    dx, dy = mid - 20, ground - 63
    for x, y in f if cast else ():                           # the shape, laid down flat
        high = 63 - y
        at = (round(x + dx + high * cast[0]), round(ground - 1 + (high * cast[1])))
        if 0 <= at[0] < size[0] and 0 <= at[1] < size[1]:
            im.putpixel(at, SHADOW)
    for (x, y), c in f.items():
        at = (round(x) + dx, round(y) + dy)
        if not (0 <= at[0] < size[0] and 0 <= at[1] < size[1]):
            raise SystemExit(f"cut off at {at} of {size}")
        im.putpixel(at, rgba(c))
    return im


def sheets():
    plants = Image.new("RGBA", (CORN_W * len(LOOKS), CORN_H * 2))
    for kind in range(2):
        for i, (look, cast) in enumerate(LOOKS):
            plants.paste(cell(look(kind), (CORN_W, CORN_H), 28, 70, cast), (i * CORN_W, kind * CORN_H))
    store = Image.new("RGBA", (CRIB_W * 5, CRIB_H * 2))
    for snow in range(2):
        for full in range(5):
            f = crib.crib(full, bool(snow), wide=CRIB_WIDE, weathered=True)
            store.paste(cell(f, (CRIB_W, CRIB_H), 68, 101, (0.14, 0.06)), (full * CRIB_W, snow * CRIB_H))
    return {CORN: plants, CRIB: store}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    for name, im in sheets().items():
        path = os.path.normpath(os.path.join(HERE, "..", "..", name))
        if args.out:
            path = os.path.join(args.out, os.path.basename(name))
        if args.check:
            with Image.open(path) as had:
                if had.size != im.size or had.convert("RGBA").tobytes() != im.tobytes():
                    raise SystemExit(f"{path} is not a fresh pack")
            continue
        im.save(path)
        print(path, im.size)


if __name__ == "__main__":
    main()
