"""LLM-1713: the cider mill's packhorse: the farm horse (horse.py) with a wool blanket, a low
crossbuck and up to two kegs, one on each side. Drawn by hand in the horse's own
coordinates and the animals' flat tones; an image model's picture of the same horse with a
pack was the guide only, because shrunk it was too soft beside the others.

kegs: 0, 1 or 2. One alone is drawn on the side toward us whichever way the horse goes: on
the far side nobody would see that it carries anything.

    python tools/char-art/target/packhorse.py            # into the client: sheet and table
    python tools/char-art/target/packhorse.py --check    # is the client up to date?
    python tools/char-art/target/packhorse.py --show OUT.png
"""
import os
import sys

import horse
from cow import ball, egg, mix

OAK = ("2a170c", "5a3a20", "84592f", "a87a46", "c89c62")
IRON = ("1c1a1c", "3e3c40", "6a686c")
WOOL = ("2a2622", "59524a", "7a7266", "989080")
STICK = ("2a170c", "6a4828", "94693c", "b48a54")
COAT = "grey"                                   # brown kegs stand out on it
SLINGS = (17, 28)                               # where the ropes go round a keg
BUCKS = (17, 30)                                # where the crossed sticks stand


def _stick(f, x0, y0, x1, y1):
    n = max(abs(x1 - x0), abs(y1 - y0))
    for k in range(n + 1):
        x, y = round(x0 + (x1 - x0) * k / n), round(y0 + (y1 - y0) * k / n)
        for d in range(4):
            f[(x + d, y)] = STICK[(0, 3, 2, 0)[d]]
    for d in (1, 2):
        f[(x0 + d, y0 - 1)], f[(x0 + d, y0)] = STICK[0], STICK[3]


def _keg(f, x0, x1, cy, r, hoops, head):
    """Lying along the flank, its middle row cy, half as high as r at the bulge."""
    mid, half, body = (x0 + x1) / 2, (x1 - x0) / 2, {}
    for x in range(x0, x1 + 1):
        h = r - 1.8 * ((x - mid) / half) ** 2 - (2 if x in (x0, x1) else 0)
        for y in range(round(cy - h), round(cy + h) + 1):
            body[(x, y)] = (y - cy) / h
    for (x, y), v in body.items():
        if any(q not in body for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1))):
            f[(x, y)] = OAK[0]
        elif min(abs(v + 0.3), abs(v - 0.4)) < 0.5 / r:                       # between two staves
            f[(x, y)] = mix(OAK[1], OAK[2], 0.25)
        else:
            f[(x, y)] = OAK[4] if v < -0.62 else OAK[3] if v < -0.12 else OAK[2] if v < 0.5 else OAK[1]
    for (x, y), v in body.items():
        for hoop in hoops:
            at = x0 + hoop - round(1.6 * (1 - v * v)) + 1
            if x in (at, at + 1) and abs(v) < 0.95:
                f[(x, y)] = IRON[2] if x == at and -0.75 < v < -0.2 else IRON[1] if x == at or v < 0.1 else IRON[0]
    if head:                                                                  # its end, turned a little to us
        end = egg(x1 - 1.5, cy, 2.6, r - 2.6)
        for x, y in end:
            rim = any(q not in end for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))
            f[(x, y)] = OAK[0] if rim else OAK[2] if y < cy else OAK[1]


def _pack_side(near, far, by):
    """near, far: whether a keg hangs on the side toward us and on the other."""
    t = {}
    blanket = {(x, y) for x in range(13, 41) for y in range(15, 34) if not (x in (13, 40) and y in (15, 16, 33))}
    ball(t, blanket, WOOL[1:], 27, 22, 16, 13, WOOL[0])
    for x in range(14, 40):                                                   # the stripe woven along its edge
        t[(x, 31)] = mix(WOOL[3], "e0d6c0", 0.5)
    for y in range(34, 46):                                                   # the girth
        for x in range(25, 30):
            t[(x + (y - 34) // 5, y)] = horse.LEATHER[0 if x in (25, 29) else 2 if x == 26 else 1]
    if far:
        behind = {}
        _keg(behind, 16, 38, 17, 5, (6, 16), False)
        t.update({p: c for p, c in behind.items() if p[1] < 16})
    for a in BUCKS:
        _stick(t, a + 4, 11, a + 1, 20)
        _stick(t, a - 1, 11, a + 2, 20)
        for dx in range(1, 6):
            t[(a + dx, 14)], t[(a + dx, 15)] = horse.ROPE[2], horse.ROPE[0]
    if near:
        _keg(t, 11, 37, 28, 8.6, (2, 12, 21), True)
        for a in SLINGS:
            for y in range(14, 38):
                v = (y - 28) / 8.6
                x = a + 2 - (round(2.4 * (1 - v * v)) if y > 19 else 0)
                t[(x, y)], t[(x + 1, y)] = horse.ROPE[2 if y < 30 else 1], horse.ROPE[0]
    return {(x, y + by): c for (x, y), c in t.items()}


def _side(_facing, kegs, frame, bob):
    """Seen from the side: frame is the horse facing east."""
    f = dict(frame)
    f.update(_pack_side(kegs >= 1, kegs == 2, -bob))
    f.update({p: c for p, c in frame.items() if p[0] > 37 and c in horse.MANE})     # the mane hangs before it
    return f


def _keg_end(f, cx, cy):
    """A keg from its end, as it hangs beside a horse that comes or goes."""
    ball(f, egg(cx, cy, 8.2, 8.6), OAK[1:], cx, cy, 8.6, 9, OAK[0])
    for p in egg(cx, cy, 6.8, 7.2) - egg(cx, cy, 5.6, 6.0):
        f[p] = IRON[1] if p[1] < cy else IRON[0]
    for dx in (-2, 2):
        for dy in range(-4, 5):
            f[(round(cx + dx), round(cy + dy))] = OAK[1]


def _end(facing, kegs, frame, bob):
    """Coming or going: the kegs hang behind the chest or the rump, and stand out beside it."""
    f, by, cx = {}, -bob, 24
    sides = {"south": (-1, 1), "north": (1, -1)}[facing]                      # its right, its left
    for s in (-1, 1):                                                         # the blanket's edges, down both flanks
        flap = {(cx + s * x, y + by) for x in range(10, 18) for y in range(20, 36) if not (x == 17 and y < 23)}
        ball(f, flap, WOOL[1:], cx + s * 13, 26 + by, 6, 9, WOOL[0])
    for hung, s in zip((kegs >= 1, kegs == 2), sides):
        if hung:
            _keg_end(f, cx + s * 18, 29 + by)
            for y in range(20, 23):                                           # the sling over its top
                f[(cx + s * 17, y + by)], f[(cx + s * 18, y + by)] = horse.ROPE[2], horse.ROPE[0]
    f.update(frame)
    if facing == "north":                                                     # over its back: blanket, sticks
        over = {(x, y + by) for x in range(cx - 12, cx + 13) for y in range(17, 23) if abs(x - cx) < 12 or y > 18}
        ball(f, over, WOOL[1:], cx, 19 + by, 13, 5, WOOL[0])
        _stick(f, cx + 5, 9 + by, cx - 5, 19 + by)
        _stick(f, cx - 8, 9 + by, cx + 3, 19 + by)
        f.update({p: c for p, c in frame.items() if p[1] >= 23 + by})
    return f


def draw(facing, kegs, i=None, blink=0):
    """{(x, y): colour}. i: a frame of the walk; None: standing, blink its frame."""
    side = facing in ("east", "west")
    view = "east" if side else facing
    frame = horse.stand(view, blink, COAT) if i is None else horse.walk(view, i, COAT)
    bob = 0 if i is None else 1 if i % 4 in (1, 2) else 0
    return (_side if side else _end)(facing, kegs, frame, bob)


# ---- into the client -----------------------------------------------------------------

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "..")
SHEET = os.path.join(ROOT, "client", "assets", "horse-cart", "packhorse.png")
TABLE = os.path.join(ROOT, "client", "scripts", "pack_horse_table.gd")
BOX = {"east": (-10, -14, 90, 66), "west": (-10, -14, 90, 66), "south": (-8, -14, 56, 66), "north": (-8, -14, 56, 66)}
MIDDLE, FOOT, SHEET_W = {"east": 31, "west": 31, "south": 24, "north": 24}, 8, 1024
FACINGS = ("east", "west", "south", "north")


def cells():
    """{name: [(picture, left, top)]}, from the ground under the horse's middle."""
    out = {}
    for kegs in range(3):
        for facing in FACINGS:
            for name, count in (("walk", 8), ("still", len(horse.STILL))):
                got = []
                for i in range(count):
                    im = horse.picture(draw(facing, kegs, i) if name == "walk" else draw(facing, kegs, None, i), facing, BOX[facing])
                    box = im.getbbox()
                    x0 = BOX[facing][0] - MIDDLE[facing]
                    left = -(x0 + im.width) + 1 + box[0] if facing == "west" else x0 + box[0]
                    got.append((im.crop(box), left, box[1] - 14 - 63 + FOOT))
                out["%d-%s-%s" % (kegs, facing, name)] = got
    return out


def build():
    from PIL import Image
    places, table, x, y, row = {}, {}, 0, 0, 0
    found = cells()
    pictures = sorted({im.tobytes() + bytes(str(im.size), "ascii"): im for got in found.values() for im, _, _ in got}.items(),
                      key=lambda p: (-p[1].height, p[0]))
    for key, im in pictures:
        if x + im.width > SHEET_W:
            x, y, row = 0, y + row + 1, 0
        places[key] = (x, y)
        x, row = x + im.width + 1, max(row, im.height)
    sheet = Image.new("RGBA", (SHEET_W, y + row))
    for key, im in pictures:
        sheet.paste(im, places[key])
    for name, got in found.items():
        table[name] = [[*places[im.tobytes() + bytes(str(im.size), "ascii")], im.width, im.height, left, top] for im, left, top in got]
    lines = ["class_name PackHorseTable", "extends RefCounted",
             "## Where each picture of the packhorse lies (LLM-1713): written by",
             "## tools/char-art/target/packhorse.py, do not edit. A cell is [x, y, width, height, left,",
             "## top], left and top from the ground under the horse's middle.", "",
             'const SHEET := "res://assets/horse-cart/packhorse.png"', "const CELLS := {"]
    lines += ['    "%s": %s,' % (name, table[name]) for name in table] + ["}", ""]
    return sheet, "\n".join(lines)


def show(path):
    from PIL import Image
    im = Image.new("RGBA", (4 * 104, 3 * 84), (110, 140, 80, 255))
    for kegs in range(3):
        for k, facing in enumerate(FACINGS):
            p = horse.picture(draw(facing, kegs, 1), facing, BOX[facing])
            im.alpha_composite(p, (k * 104 + (104 - p.width) // 2, kegs * 84 + 2))
    im.resize((im.width * 4, im.height * 4), 0).save(path)


def main():
    from PIL import Image
    if "--show" in sys.argv:
        show(sys.argv[sys.argv.index("--show") + 1])
        return
    sheet, table = build()
    if "--check" in sys.argv:
        with open(TABLE, encoding="utf-8") as f:
            same = f.read() == table
        same = same and Image.open(SHEET).convert("RGBA").tobytes() == sheet.tobytes()
        print("ok" if same else "the client has another packhorse: run this script")
        sys.exit(0 if same else 1)
    sheet.save(SHEET, optimize=True)
    with open(TABLE, "w", encoding="utf-8", newline="\n") as f:
        f.write(table)
    print(sheet.size)


if __name__ == "__main__":
    main()
