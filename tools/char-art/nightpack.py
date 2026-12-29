"""Pack the animals of the night watch and the boy (LLM-1622: target/deer.py, field.py,
duck.py, boy.py, yard.py, corn.py, crib.py) into one sheet, each different picture once and cut to its edges, and write the table
that says where they are:

    python tools/char-art/nightpack.py

writes client/assets/night-watch/animals.png and client/scripts/night_watch_cells.gd.
Then import in Godot, and commit both with the .import file. night_watch_art.gd reads
the table. South, north and east are packed; west is east mirrored.
"""
import functools
import json
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
sys.path.append(os.path.join(HERE, "..", "landscape-art"))
import animals as A  # noqa: E402
import boy as B      # noqa: E402
import corn as N     # noqa: E402
import crib as R     # noqa: E402
import deer as D     # noqa: E402
import duck as K     # noqa: E402
import fences         # noqa: E402
import field as F    # noqa: E402
import plants        # noqa: E402
import yard as Y     # noqa: E402

CLIENT = os.path.normpath(os.path.join(HERE, "..", "..", "client"))
SHEET = "assets/night-watch/animals.png"
TABLE = "scripts/night_watch_cells.gd"
WIDTH = 1024
GROUND = 64                    # the line under the feet, which are on row 63


def home(jump):
    """On the way home with nothing left to wish for: one leap after another. The jump from
    the push to the landing in half the time, 62 px each: 5 cells a second (HOME_SPEED)."""
    return [(f, ms // 2) for f, ms, _ in jump[8:16]]


def faster(frames, by):
    return [(f, round(ms / by)) for f, ms in frames]


def deer(kind):
    out = {}
    for facing in ("south", "north", "east"):
        def of(what):
            return getattr(D, what + "_" + facing)(kind)
        out[facing] = {"walk": of("walk"), "flee": of("flee"), "eat": of("eat"), "jump": of("jump"), "home": home(of("jump"))}
    return out


def small():
    rabbit, crow, dog = {}, {}, {}
    for facing, hop, sits, fly, gulp, run in (
            ("south", F.SOUTH["rabbit"], F.rabbit_south, F.SOUTH["crow"], F.crow_south, F.SOUTH["dog"]),
            ("north", F.NORTH["rabbit"], F.rabbit_north, F.NORTH["crow"], F.crow_north, F.NORTH["dog"]),
            ("east", F.rabbit_hop, None, F.crow_flight, None, F.dog_run)):
        # 5 cells a second for the way home, against the 2 of a hop and the 1.7 of the flight
        rabbit[facing] = {"walk": hop(), "flee": hop(True), "eat": F.rabbit_eats(sits), "home": faster(hop(), 2.5)}
        crow[facing] = {"walk": fly(), "flee": fly(False, True), "eat": F.crow_eats(gulp), "home": faster(fly(), 1.6), "fed": faster(fly(True), 1.6)}
        dog[facing] = {"run": run()}
    return rabbit, crow, dog


def duck(coat="mallard"):
    """He sits down facing the viewer's right, whichever way he was going, for the 3 s of the
    rules (SIT_TIME)."""
    return {facing: {"run": fn(coat), "back": A.duck_walk(facing, coat), "sit": faster(K.duck_sit(coat), 1.14)}
            for facing, fn in (("south", K.duck_charge_south), ("north", K.duck_charge_north), ("east", K.duck_charge))}


def boy(cold=False):
    return {facing: {"idle": B.idle(facing, cold), "ready": B.ready(facing, cold), "throw": B.throw(facing, cold)} for facing in ("south", "north", "east")}


def thing(**moves):
    """What stands still looks the same from everywhere, so it is there only once."""
    return {"south": moves}


def still(f):
    return [(f, 1000)]


def corn(kind):
    return thing(spring=N.breeze(kind), spring_shakes=N.shoots_shake(kind), spring_gone=still(N.pulled(kind)),
                 summer=N.rustle(kind), summer_shakes=N.shake(kind), summer_gone=still(N.eaten(kind)),
                 autumn=still(N.shock(kind)), autumn_shakes=N.shock_shakes(kind), autumn_gone=still(N.fallen(kind)))


def crib(snow):
    moves = {}
    for full in range(5):
        moves["fill%d" % full] = still(R.crib(full, snow))
        moves["fill%d_shakes" % full] = R.crib_shakes(full, snow)
    return thing(**moves)


@functools.lru_cache(None)
def _fence_piece(ways):
    """32 x 32, as the village's own (landscape-art/fences.py), and the joins that it lacks."""
    plants.use_frame(fences.CELL, fences.CELL, density=fences.DENSITY)
    known = {flags: 11 + i for i, (_, flags) in enumerate(fences.PIECES)}
    flags = tuple(ways >> k & 1 for k in range(4))
    return fences.shrink_shaded(*fences.paint_cell(flags, known.get(flags, 40 + ways)), fences.fence_palette())


def fence(snow):
    """Every way to join, as a maze needs: the movement is a number, 1 for a neighbor in the
    north, 2 east, 4 south, 8 west."""
    moves = {}
    for ways in range(16):
        px, f = _fence_piece(ways).load(), {}
        for x in range(32):
            for y in range(32):
                if px[x, y][3]:
                    f[(x, y + 38)] = "%02x%02x%02x%02x" % px[x, y]     # its posts end 26 px down in the cell
        if snow:                                             # on whatever looks up
            wood = {q for q, c in f.items() if c.endswith("ff")}
            for x, y in wood:
                if (x, y - 1) not in wood and y > 38:
                    f[(x, y)] = R.SNOW[3]
        moves[str(ways)] = still(f)
    return thing(**moves)


def things():
    apple = {}
    D.apple(apple, 8, GROUND - 5, False, 3.8)
    return {"kennel": thing(home=Y.kennel_home(), out=Y.kennel_empty()), "basket": thing(home=Y.basket_home(), out=Y.basket_empty()),
            "pot": thing(smoke=Y.pot_smokes()), "apple": thing(fly=still(apple)),
            "kennel_snow": thing(home=Y.kennel_home(True), out=Y.kennel_empty(True)), "corn0": corn(0), "corn1": corn(1),
            "crib": crib(False), "crib_snow": crib(True), "cob": thing(falls=N.cob_falls()), "apples": thing(full=still(Y.apples())), "bubble": thing(corn=still(Y.bubble())),
            "stars": thing(two=still(Y.stars(2)), three=still(Y.stars(3))),
            "fence": fence(False), "fence_snow": fence(True)}


# The column of a drawing that stands on the animal's place, from the front (and behind)
# and from the side. The duck's walk and his seat are drawn round columns of their own.
MID = {"doe": (24, 29), "buck": (24, 29), "spotted": (24, 29), "rabbit": (20, 19), "crow": (20, 16), "dog": (24, 28), "duck": (20, 16), "boy": (B.MID, B.MID),
       "kennel": (Y.MID, Y.MID), "basket": (Y.MID, Y.MID), "pot": (Y.MID, Y.MID), "apple": (8, 8)}
for _name in ("kennel_snow", "corn0", "corn1", "crib", "crib_snow", "cob", "apples", "bubble", "stars"):
    MID[_name] = (Y.MID, Y.MID)
MID["fence"] = MID["fence_snow"] = (16, 16)
MID["boy_cold"] = MID["boy"]
OWN_MID = {("duck", "back"): (12, 15), ("duck", "sit"): (14, 14)}


def cut(px, mid):
    """The picture without its empty edges, and where its corner is from the ground."""
    px = {(int(round(x)), int(round(y))): c for (x, y), c in px.items()}
    x0, y0 = min(x for x, _ in px), min(y for _, y in px)
    im = Image.new("RGBA", (max(x for x, _ in px) - x0 + 1, max(y for _, y in px) - y0 + 1))
    for (x, y), c in px.items():
        im.putpixel((x - x0, y - y0), tuple(int((c + "ff")[i:i + 2], 16) for i in (0, 2, 4, 6)))
    return im, x0 - mid, y0 - GROUND


def place(pictures):
    """Each picture's corner on the sheet: rows, the highest first. And the sheet's height."""
    at, x, y, row = {}, 0, 0, 0
    for key in sorted(pictures, key=lambda k: (-k[1][1], -k[1][0], k[0])):
        w, h = key[1]
        if x + w > WIDTH:
            x, y, row = 0, y + row + 1, 0
        at[key] = (x, y)
        x, row = x + w + 1, max(row, h)                      # a pixel between, so none bleeds
    return at, y + row


HEADER = '''class_name NightWatchCells
## Where the animals of the night watch, the boy and the things on the field are on
## their sheet.
## GENERATED by tools/char-art/nightpack.py: draw, pack again, and do not edit it.
## Read it through night_watch_art.gd.
##
## CELLS: six numbers a picture: x, y, width and height on the sheet, then left and top
## of the picture from the animal's place on the ground.
## FRAMES[animal][movement][facing]: a list of [picture, milliseconds]. In a jump there is
## a third number: how much of the way over is behind it.
## THROWN_FROM: where an apple leaves the boy's sling, from his place on the ground.

'''


def pack():
    rabbit, crow, dog = small()
    cast = {"doe": deer("doe"), "buck": deer("buck"), "spotted": deer("spotted"), "rabbit": rabbit, "crow": crow, "dog": dog, "duck": duck(), "boy": boy(), "boy_cold": boy(True), **things()}
    pictures, cells, index, frames = {}, [], {}, {}
    for name, facings in cast.items():
        for facing, moves in facings.items():
            for move, got in moves.items():
                mid = OWN_MID.get((name, move), MID[name])[facing == "east" and 1 or 0]
                row = []
                for f in got:
                    im, left, top = cut(f[0], mid)
                    key = (im.tobytes(), im.size)
                    pictures[key] = im
                    cell = (key, left, top)
                    if cell not in index:
                        index[cell] = len(cells)
                        cells.append(cell)
                    row.append([index[cell], f[1]] + [round(v, 3) for v in f[2:]])
                frames.setdefault(name, {}).setdefault(move, {})[facing] = row
    at, high = place(pictures)
    sheet = Image.new("RGBA", (WIDTH, high))
    for key, im in pictures.items():
        sheet.paste(im, at[key])
    os.makedirs(os.path.dirname(os.path.join(CLIENT, SHEET)), exist_ok=True)
    sheet.save(os.path.join(CLIENT, SHEET), optimize=True)
    flat = [n for key, left, top in cells for n in (*at[key], *key[1], left, top)]
    lines = [", ".join(map(str, flat[i:i + 24])) for i in range(0, len(flat), 24)]
    with open(os.path.join(CLIENT, TABLE), "w", encoding="utf-8", newline="\n") as fh:
        fh.write(HEADER)
        fh.write('const SHEET := "res://%s"\n' % SHEET)
        fh.write("const CELLS: Array = [\n    " + ",\n    ".join(lines) + ",\n]\n")
        fh.write("const FRAMES := {\n")
        for name, moves in frames.items():
            fh.write('    "%s": {\n' % name)
            for move, facings in moves.items():
                fh.write('        "%s": %s,\n' % (move, json.dumps(facings, separators=(", ", ": "))))
            fh.write("    },\n")
        fh.write("}\n")
        out = {facing: [x - B.MID, y - GROUND] for facing, (x, y) in B.RELEASE.items()}
        fh.write("const THROWN_FROM := %s\n" % json.dumps(out))
    print(len(cells), "cells,", len(pictures), "pictures, sheet", sheet.size)


if __name__ == "__main__":
    pack()
