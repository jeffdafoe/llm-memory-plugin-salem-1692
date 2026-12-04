"""Pack the hand-drawn animals (target/cow.py, target/animals.py, LLM-1071) into
sheets for npc_sprite: one animation to a row, left to right, feet on one line.

    python tools/char-art/animalpack.py client/assets/animals

Writes <name>.png for each animal and animals.json: frame size, anchor_y and
each row's (facing, animation, frames, fps), for the migration that points the
livestock at them. West is east mirrored.

A duck's sheet also holds what the client draws under it (world.gd
_DECAL_RIPPLE_CELLS and _DECAL_SHADOW_CELL): two frames of the ripple round a
swimming duck, and its shadow on land.
"""
import json
import math
import os
import sys

from PIL import Image, ImageDraw, ImageOps

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "target"))
import animals as A  # noqa: E402
import cow as C      # noqa: E402

# name: (frame w, h, {facing: the art's middle column}, {animation: fn(facing)})
MID = {"cow": {"south": 24, "north": 24, "east": 37}, "duck": {"south": 12, "north": 12, "east": 15},
       "hen": {"south": 12, "north": 12, "east": 15}, "sheep": {"south": 19, "north": 19, "east": 25}}


def _cow(coat):
    return {"walk": lambda f: getattr(C, "walk_" + f)(coat), "idle": lambda f: getattr(C, "idle_" + f)(coat)}


def _duck(coat):
    fn = {"south": A.duck_south, "north": A.duck_north, "east": A.duck_east}
    return {"walk": lambda f: A.duck_walk(f, coat), "idle": lambda f: [(fn[f](coat), 1000)], "swim": lambda f: A.duck_swim(f, coat)}


ANIMALS = {}
for coat in C.COATS:
    ANIMALS["cow_" + coat] = ("cow", (112, 72), _cow(coat))
for coat in A.DUCKS:
    ANIMALS["duck_" + coat] = ("duck", (48, 40), _duck(coat))
for kind in A.HENS:
    ANIMALS[kind] = ("hen", (56, 48), {"walk": lambda f, k=kind: A.hen_walk(f, k), "idle": lambda f, k=kind: A.hen_idle(f, k)})
ANIMALS["sheep"] = ("sheep", (80, 60), {"walk": A.sheep_walk, "idle": A.sheep_idle})


def frame(px, size, mid):
    """One frame: the art's middle on the frame's, feet (row 63) 3 px up."""
    w, h = size
    im = Image.new("RGBA", size)
    p = im.load()
    for (x, y), c in px.items():
        x, y = int(round(x)) - mid + w // 2, int(round(y)) - 63 + h - 4
        if not (0 <= x < w and 0 <= y < h):
            raise ValueError("a pixel at %s is outside the %s frame" % ((x, y), size))
        p[x, y] = tuple(int(c[i:i + 2], 16) for i in (0, 2, 4)) + (255,)
    return im


WATERLINE = 33                # the row below a swimming duck, in its frame
RIPPLE = ((166, 214, 219, 235), (98, 162, 172, 220))
SHADOW = (20, 28, 16, 70)


def ring(size, rx, ry, gap):
    """A broken ring on the water: lit on the near side, fading at the back."""
    im = Image.new("RGBA", size)
    for x in range(size[0]):
        for y in range(size[1]):
            dx, dy = (x + 0.5 - size[0] / 2) / rx, (y + 0.5 - WATERLINE + 1) / ry
            a = math.degrees(math.atan2(dy, dx)) % 360
            if abs(math.hypot(dx, dy) - 1) < 0.5 / ry * (1 + abs(dy)) and not any((a - g) % 360 < 26 for g in gap):
                im.putpixel((x, y), RIPPLE[0 if a < 180 else 1])
    return im


def decals(size):
    """(ripple, ripple, shadow), each a frame of the sheet."""
    shade = Image.new("RGBA", size)
    ImageDraw.Draw(shade).ellipse((size[0] / 2 - 10, size[1] - 7, size[0] / 2 + 9, size[1] - 2), fill=SHADOW)
    return [ring(size, 15, 4.2, (70, 200, 300)), ring(size, 18, 5.2, (20, 120, 250)), shade]


def pack(outdir):
    os.makedirs(outdir, exist_ok=True)
    table = {}
    for name, (kind, size, anims) in ANIMALS.items():
        rows, spec = [], []
        for anim, fn in anims.items():
            for facing in ("south", "north", "east", "west"):
                src = "east" if facing == "west" else facing
                got = fn(src)
                ims = [frame(px, size, MID[kind][src]) for px, _ in got]
                if facing == "west":
                    ims = [ImageOps.mirror(im) for im in ims]
                rows.append(ims)
                spec.append([facing, anim, len(ims), round(1000 * len(got) / sum(ms for _, ms in got), 2)])
        out = Image.new("RGBA", (size[0] * max(len(r) for r in rows), size[1] * len(rows)))
        for j, r in enumerate(rows):
            for i, im in enumerate(r):
                out.paste(im, (i * size[0], j * size[1]))
        if kind == "duck":
            for i, im in enumerate(decals(size)):
                out.paste(im, ((3 + i) * size[0], 4 * size[1]))
        out.save(os.path.join(outdir, name + ".png"), optimize=True)
        table[name] = {"frame": list(size), "anchor_y": round((size[1] - 3) / size[1], 5), "rows": spec}
    with open(os.path.join(outdir, "animals.json"), "w", encoding="utf-8", newline="\n") as fh:
        json.dump(table, fh, indent=1)
        fh.write("\n")
    print(len(table), "animals")


if __name__ == "__main__":
    pack(sys.argv[1] if len(sys.argv) > 1 else ".")
