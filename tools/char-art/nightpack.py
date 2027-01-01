"""Pack the animals of the night watch and the boy (LLM-1622: target/deer.py, field.py,
duck.py, boy.py, yard.py, corn.py, crib.py, railfence.py) into one sheet, each different picture once and cut to its edges, and write the table
that says where they are:

    python tools/char-art/nightpack.py

writes client/assets/night-watch/ and client/scripts/night_watch_cells.gd.
Then import in Godot, and commit all of it with the .import files (they ask for mipmaps,
and for the smaller, lossy form in the game). night_watch_art.gd reads
the table. South, north and east are packed; west is east mirrored.

The game shows a cell of the field much larger than the 32 px that all this is drawn for, so
the sheet has DENSITY times as many pixels as the drawings, while the table and all places
stay in px of the drawings. The animals and the boy are painted (paintings/night-watch: one
picture for each drawing, found by the drawing itself); everything else is doubled by
twice(). A drawing of theirs that has no painting is doubled too, and named at the end:
paint it, or it looks coarser than the pictures before and after it. That ends in an
error, so that it is not committed by mistake; --draft lets it pass while you draw.

The trees round the field are the village's (client/assets/trees/edge-woods-*.png), doubled,
in woods-<look>.webp.
"""
import hashlib
import json
import os
import re
import sys

import numpy as np
from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import animals as A  # noqa: E402
import boy as B      # noqa: E402
import corn as N     # noqa: E402
import crib as R     # noqa: E402
import railfence as L  # noqa: E402
import deer as D     # noqa: E402
import duck as K     # noqa: E402
import field as F    # noqa: E402
import yard as Y     # noqa: E402

CLIENT = os.path.normpath(os.path.join(HERE, "..", "..", "client"))
SHEET = "assets/night-watch/animals.webp"
TABLE = "scripts/night_watch_cells.gd"
WIDTH = 1024                    # in px of the drawings, as GAP
GAP = 2                        # between two pictures, or the smaller mipmaps would mix them
DENSITY = 2
LARGEST = 4096                 # px a side: the largest texture that some tablets take
PAINTINGS = os.path.join(HERE, "paintings", "night-watch")
PAINTED = ("doe", "buck", "spotted", "rabbit", "crow", "dog", "duck", "boy", "boy_cold", "kennel", "kennel_snow", "basket")
# The trees that night_watch_stage.gd puts round the field, and the looks of the woods.
WOODS = ("hemlock-1@s", "hemlock-2@s", "hemlock-3@s", "white-pine-1@s", "white-pine-2@s", "white-pine-3@s", "red-oak-1@s", "red-oak-3@s",
         "paper-birch-1@s", "paper-birch-3@s", "sugar-maple-1@s", "sapling-hemlock-1", "sapling-white-pine-1")
LOOKS = ("summer", "autumn", "winter", "snowy")
TREES = "assets/trees/edge-woods-%s.png"
WOODS_SHEET = "assets/night-watch/woods-%s.webp"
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


def fence(snow):
    """Every way to join, as a maze needs: the movement is a number, 1 for a neighbor in the
    north, 2 east, 4 south, 8 west. And the rails to one that only touches its corner."""
    return thing(**{str(ways): still(L.rail_fence(ways, snow)) for ways in range(16)},
                 **{toward: still(L.corner_rails(toward, snow)) for toward in ("nw", "ne", "sw", "se")})


def things():
    apple = {}
    D.apple(apple, 8, GROUND - 5, False, 3.8)
    return {"kennel": thing(home=Y.kennel_home(), out=Y.kennel_empty()), "basket": thing(home=Y.basket_home(), out=Y.basket_empty()),
            "pot": thing(smoke=Y.pot_smokes()), "apple": thing(fly=still(apple)),
            "kennel_snow": thing(home=Y.kennel_home(True), out=Y.kennel_empty(True)), "corn0": corn(0), "corn1": corn(1),
            "crib": crib(False), "crib_snow": crib(True), "acorn": thing(falls=Y.acorn_falls()), "apples": thing(full=still(Y.apples())), "bubble": thing(corn=still(Y.bubble())),
            "stars": thing(two=still(Y.stars(2)), three=still(Y.stars(3))), "eyes": thing(look=Y.eyes()),
            "fence": fence(False), "fence_snow": fence(True)}


# The column of a drawing that stands on the animal's place, from the front (and behind)
# and from the side. The duck's walk and his seat are drawn round columns of their own.
MID = {"doe": (24, 29), "buck": (24, 29), "spotted": (24, 29), "rabbit": (20, 19), "crow": (20, 16), "dog": (24, 28), "duck": (20, 16), "boy": (B.MID, B.MID),
       "kennel": (Y.MID, Y.MID), "basket": (Y.MID, Y.MID), "pot": (Y.MID, Y.MID), "apple": (8, 8)}
for _name in ("kennel_snow", "corn0", "corn1", "crib", "crib_snow", "acorn", "apples", "bubble", "stars", "eyes"):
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
        if w > WIDTH:
            sys.exit("a picture of %d x %d px is wider than the sheet" % (w, h))
        if x + w > WIDTH:
            x, y, row = 0, y + row + GAP, 0
        at[key] = (x, y)
        x, row = x + w + GAP, max(row, h)
    return at, y + row


def _corners(a):
    """Twice as large: a corner takes the colour of its two neighbors where those agree, so
    a slanting edge gets half the steps (the Scale2x rule)."""
    p = np.pad(a, 1, mode="edge")
    up, down, left, right = p[:-2, 1:-1], p[2:, 1:-1], p[1:-1, :-2], p[1:-1, 2:]
    out = np.empty((a.shape[0] * 2, a.shape[1] * 2), a.dtype)
    edge = (up != down) & (left != right)
    out[::2, ::2] = np.where(edge & (left == up), up, a)
    out[::2, 1::2] = np.where(edge & (up == right), right, a)
    out[1::2, ::2] = np.where(edge & (down == left), left, a)
    out[1::2, 1::2] = np.where(edge & (right == down), down, a)
    return out


def twice(im):
    """A drawing at DENSITY 2: four times as large by its corners, then averaged down to twice."""
    a = np.array(im.convert("RGBA"))
    a[a[..., 3] == 0] = 0                                    # what cannot be seen has one colour
    large = _corners(_corners(a.view(np.uint32)[..., 0].copy()))
    px = np.ascontiguousarray(large)[..., None].view(np.uint8)
    return Image.fromarray(px, "RGBA").convert("RGBa").resize((im.width * 2, im.height * 2), Image.BOX).convert("RGBA")


def print_of(im):
    """What a drawing is known by in paintings/night-watch/index.json."""
    return hashlib.sha1(b"%d,%d," % im.size + im.tobytes()).hexdigest()[:16]


def paintings():
    """The painted pictures, by the drawing that each was made from."""
    out = {}
    with open(os.path.join(PAINTINGS, "index.json"), encoding="utf-8") as fh:
        index = json.load(fh)
    for name, places in index.items():
        out.update({key: (os.path.join(PAINTINGS, name + ".webp"), tuple(at)) for key, at in places.items()})
    return out


def finer(pictures):
    """Each picture at DENSITY, and which of them are painted."""
    painted, files, out, done = paintings(), {}, {}, set()
    for key, im in pictures.items():
        found = painted.get(print_of(im))
        if found is None:
            out[key] = twice(im)
            continue
        path, (x, y) = found
        if path not in files:
            files[path] = Image.open(path).convert("RGBA")
        at = (x, y, x + im.width * DENSITY, y + im.height * DENSITY)
        if x < 0 or y < 0 or at[2] > files[path].width or at[3] > files[path].height:
            sys.exit("the painting of drawing %s is not on %s: %s" % (print_of(im), path, at))
        out[key] = files[path].crop(at)
        done.add(key)
    return out, done


def save(pictures, at, high, path):
    size = (WIDTH * DENSITY, high * DENSITY)
    if max(size) > LARGEST:
        sys.exit("%s would be %d x %d px, more than %d" % (path, *size, LARGEST))
    sheet = Image.new("RGBA", size)
    for key, im in pictures.items():
        sheet.paste(im, (at[key][0] * DENSITY, at[key][1] * DENSITY))
    sheet.save(os.path.join(CLIENT, path), lossless=True, quality=60, method=3)
    return size


def woods():
    """The trees round the field in every look. Gives where each is, the same on all sheets."""
    with open(os.path.join(CLIENT, "scripts", "village_edge_sheet.gd"), encoding="utf-8") as fh:
        frames = {name: tuple(map(int, at)) for name, *at in re.findall(r'"([^"]+)": Rect2i?\((\d+), *(\d+), *(\d+), *(\d+)\)', fh.read())}
    keys = {name: (name, frames[name][2:]) for name in WOODS}
    at, high = place(list(keys.values()))
    for look in LOOKS:
        whole = Image.open(os.path.join(CLIENT, TREES % look)).convert("RGBA")
        cuts = {keys[name]: twice(whole.crop((x, y, x + w, y + h))) for name, (x, y, w, h) in frames.items() if name in keys}
        save(cuts, at, high, WOODS_SHEET % look)
    return {name: (*at[key], *key[1]) for name, key in keys.items()}


HEADER = '''class_name NightWatchCells
## Where the animals of the night watch, the boy and the things on the field are on
## their sheet.
## GENERATED by tools/char-art/nightpack.py: draw, pack again, and do not edit it.
## Read it through night_watch_art.gd.
##
## All places and sizes are in px of the drawings. The sheets have DENSITY times as many
## pixels: multiply a place on a sheet by it.
##
## CELLS: six numbers a picture: x, y, width and height on the sheet, then left and top
## of the picture from the animal's place on the ground.
## FRAMES[animal][movement][facing]: a list of [picture, milliseconds]. In a jump there is
## a third number: how much of the way over is behind it.
## THROWN_FROM: where an apple leaves the boy's sling, from his place on the ground.
## WOODS: where each tree round the field is on WOODS_SHEET, the same for every look.

'''


def pack(draft=False):
    rabbit, crow, dog = small()
    cast = {"doe": deer("doe"), "buck": deer("buck"), "spotted": deer("spotted"), "rabbit": rabbit, "crow": crow, "dog": dog, "duck": duck(), "boy": boy(), "boy_cold": boy(True), **things()}
    pictures, cells, index, frames, whose = {}, [], {}, {}, {}
    for name, facings in cast.items():
        for facing, moves in facings.items():
            for move, got in moves.items():
                mid = OWN_MID.get((name, move), MID[name])[facing == "east" and 1 or 0]
                row = []
                for f in got:
                    im, left, top = cut(f[0], mid)
                    key = (im.tobytes(), im.size)
                    pictures[key] = im
                    whose.setdefault(key, (name, move, facing))
                    cell = (key, left, top)
                    if cell not in index:
                        index[cell] = len(cells)
                        cells.append(cell)
                    row.append([index[cell], f[1]] + [round(v, 3) for v in f[2:]])
                frames.setdefault(name, {}).setdefault(move, {})[facing] = row
    at, high = place(pictures)
    fine, painted = finer(pictures)
    os.makedirs(os.path.dirname(os.path.join(CLIENT, SHEET)), exist_ok=True)
    size = save(fine, at, high, SHEET)
    trees = woods()
    flat = [n for key, left, top in cells for n in (*at[key], *key[1], left, top)]
    lines = [", ".join(map(str, flat[i:i + 24])) for i in range(0, len(flat), 24)]
    with open(os.path.join(CLIENT, TABLE), "w", encoding="utf-8", newline="\n") as fh:
        fh.write(HEADER)
        fh.write('const SHEET := "res://%s"\n' % SHEET)
        fh.write("const DENSITY := %d\n" % DENSITY)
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
        fh.write('const WOODS_SHEET := "res://%s"\n' % WOODS_SHEET)
        fh.write("const WOODS := {\n")
        for name, at_ in trees.items():
            fh.write('    "%s": Rect2(%d, %d, %d, %d),\n' % (name, *at_))
        fh.write("}\n")
    print(len(cells), "cells,", len(pictures), "pictures,", len(painted), "of them painted, sheet", size)
    missing = [whose[key] for key in whose if whose[key][0] in PAINTED and key not in painted]
    for name, move, facing in missing:
        print("NOT PAINTED, only doubled:", name, move, facing)
    if missing and not draft:
        sys.exit("%d drawings have no painting" % len(missing))


if __name__ == "__main__":
    pack("--draft" in sys.argv[1:])
