"""Review renders of the low and tool poses WITH their props, as the game
shows them: a chair under seat, a well rim and bucket before kneel, the cow
at milk, the anvil before smith. Props are drawn the rig's way for review only.

    python tools/char-art/context_preview.py seat,kneel,milk,smith OUT.png

The cow is the livestock prototype's (a cow.py with finish() and side());
set COW_PROTOTYPE to its folder. Without it, milk renders with no cow.
"""
import sys
import os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from PIL import Image, ImageDraw, ImageFont
import preview as V, work_poses as W, rig as R, poses as P


def label_font():
    for name in ("segoeui.ttf", "DejaVuSans.ttf", "Arial.ttf"):
        try:
            return ImageFont.truetype(name, 16)
        except OSError:
            pass
    return ImageFont.load_default()


FONT = label_font()
WOOD = [R.hexrgb("a87444"), R.hexrgb("7e5230"), R.hexrgb("553620")]
STONE = [R.hexrgb("b4b0a6"), R.hexrgb("8a867c"), R.hexrgb("5e5a52")]
IRON = [R.hexrgb("8c929c"), R.hexrgb("5e646e"), R.hexrgb("3a3e46")]
WATER = [R.hexrgb("7aa6c8"), R.hexrgb("4e7ea6"), R.hexrgb("2e5274")]
PAL = WOOD + STONE + IRON + WATER + [R.OUTLINE]
CX, FEET = R.CX, R.FEET


def prop(draw):
    c = R.Canvas(); draw(c); return R.finish(c.img, PAL, None)


def rect(m, x0, y0, x1, y1):
    R.poly(m, [(x0, y0), (x1, y0), (x1, y1), (x0, y1)])


def chair(facing, front):
    """A plain joined chair: seat at the seated hip height. front=True draws
    the parts in front of the sitter (the north view's back rest)."""
    seat_y = FEET - 9
    def d(c):
        m = R.Canvas.mask()
        if facing == "east":
            if front:
                return
            rect(m, CX - 9, seat_y - 1, CX + 4, seat_y + 1.5)             # seat
            for x in (CX - 8, CX + 2.5):
                rect(m, x, seat_y, x + 1.6, FEET - 2)                       # legs
            rect(m, CX - 9, seat_y - 20, CX - 7.2, seat_y)                 # back post
            rect(m, CX - 9, seat_y - 18, CX - 7.2, seat_y - 15)
        elif facing == "south":
            if front:
                # The seat's front rail under the thighs and the front legs.
                rect(m, CX - 12, seat_y, CX + 12, seat_y + 2.2)
                for x in (CX - 12, CX + 10.2):
                    rect(m, x, seat_y, x + 1.8, FEET - 1)
                c.fill(m, WOOD, 0.8, 0.5)
                return
            rect(m, CX - 12, seat_y - 26, CX + 12, seat_y - 23)            # top rail, out past the shoulders
            for x in (CX - 12, CX + 10.2):
                rect(m, x, seat_y - 26, x + 1.8, seat_y)
        else:
            if not front:
                return
            rect(m, CX - 9, seat_y - 24, CX + 9, seat_y - 21)
            rect(m, CX - 9, seat_y - 12, CX + 9, seat_y - 10)
            for x in (CX - 9, CX + 7.2):
                rect(m, x, seat_y - 24, x + 1.8, FEET - 2)
        c.fill(m, WOOD, 0.8, 0.5)
    return prop(d)


def stones(c, x0, y0, x1, y1, course=4.0):
    """A coursed stone wall in the box: each course a row of stones, joints
    staggered, so it reads as masonry and not a slab."""
    import math as _m
    y = y0
    row = 0
    while y < y1 - 0.5:
        h = min(course, y1 - y)
        x = x0 - (3.0 if row % 2 else 0.0)
        while x < x1:
            w = 6.0 + (row * 7 + int(x)) % 3
            m = R.Canvas.mask()
            rect(m, max(x0, x) + 0.4, y + 0.4, min(x1, x + w) - 0.4, y + h - 0.4)
            c.fill(m, STONE, 1.0, 0.6)
            x += w
        y += h
        row += 1


def well(facing):
    """A stone well rim before the kneeler, its water dark inside, a wooden
    bucket standing on the rim."""
    def d(c):
        if facing == "east":
            stones(c, CX + 13, FEET - 20, CX + 32, FEET - 1)
            m = R.Canvas.mask(); rect(m, CX + 9.5, FEET - 28, CX + 15.5, FEET - 20); c.fill(m, WOOD, 0.8, 0.5)
        elif facing == "south":
            stones(c, CX - 17, FEET - 4, CX + 17, FEET + 12)
            m = R.Canvas.mask(); R.ellipse(m, CX, FEET - 4, 17, 3.2); c.fill(m, STONE, 0.6, 0.4)
            m = R.Canvas.mask(); rect(m, CX - 3.5, FEET - 13, CX + 3.5, FEET - 5); c.fill(m, WOOD, 0.8, 0.5)
        else:
            m = R.Canvas.mask(); R.ellipse(m, CX, FEET - 30, 17, 5); c.fill(m, STONE, 0.6, 0.4)
            m = R.Canvas.mask(); R.ellipse(m, CX, FEET - 30, 13, 3.4); c.fill(m, WATER, 0.6, 0.4)
            stones(c, CX - 17, FEET - 30, CX + 17, FEET - 18)
    return prop(d)


def anvil():
    def d(c):
        m = R.Canvas.mask()
        R.poly(m, [(CX + 9, FEET - 29), (CX + 24, FEET - 29), (CX + 21, FEET - 25), (CX + 12, FEET - 25)])
        rect(m, CX + 14, FEET - 25, CX + 19, FEET - 12)
        rect(m, CX + 11, FEET - 12, CX + 22, FEET - 3)
        c.fill(m, IRON, 1.0, 0.6)
    return prop(d)


def cow_behind():
    """The prototype cow seen side-on, facing away from the milker, its udder
    at the milker's hands. None when no prototype is set."""
    folder = os.environ.get("COW_PROTOTYPE")
    if not folder:
        return None
    sys.path.append(folder)
    import cow as COW
    im = COW.finish(COW.side(0))
    out = Image.new("RGBA", (R.CELL * 2, R.CELL))
    # The udder (cow art about x=52, y=80) to the milker's hands (CX+14, FEET-15).
    out.alpha_composite(im, (int(CX + 14 - 52), int(FEET - 15 - 80)))
    return out.crop((0, 0, R.CELL, R.CELL))


def scene(name, facing, frames):
    out = []
    for p in frames:
        im = Image.new("RGBA", (R.CELL, R.CELL))
        ch = V.character(p)
        if name == "seat":
            im.alpha_composite(chair(facing, False)); im.alpha_composite(ch); im.alpha_composite(chair(facing, True))
        elif name == "kneel":
            if facing == "north":
                im.alpha_composite(well(facing)); im.alpha_composite(ch)
            else:
                im.alpha_composite(ch); im.alpha_composite(well(facing))
        elif name == "milk":
            cow = cow_behind()
            if cow is not None:
                im.alpha_composite(cow)
            im.alpha_composite(ch)
        elif name == "smith":
            im.alpha_composite(anvil()); im.alpha_composite(ch)
        else:
            im.alpha_composite(ch)
        out.append(im)
    return out


names = sys.argv[1].split(",")
rows = []
for name in names:
    fn, facings = W.ANIMATIONS[name]
    for f in facings:
        rows.append((name + " " + f, scene(name, f, [p for p, ms in fn(f)])))
out = Image.new("RGB", (160 + 6 * 192, len(rows) * 192), (70, 110, 60))
d = ImageDraw.Draw(out)
for r, (label, frames) in enumerate(rows):
    d.text((6, r * 192 + 80), label, font=FONT, fill=(255, 255, 255))
    for i, im in enumerate(frames):
        big = im.crop((16, 16, 112, 112)).resize((192, 192), Image.NEAREST)
        out.paste(big, (160 + i * 192, r * 192), big)
out.save(sys.argv[2])
print(len(rows), "rows")
