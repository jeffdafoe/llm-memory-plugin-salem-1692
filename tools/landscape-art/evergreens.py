"""Finishes salem's evergreens from large paintings: the white pines and the
hemlocks, and a sapling and a half-grown tree of each (paint_young.py).

    python tools/landscape-art/evergreens.py            # client/assets/trees/white-pine-1..4.png, hemlock-1..3.png
    python tools/landscape-art/evergreens.py --out DIR  # somewhere else
    python tools/landscape-art/evergreens.py --check    # the sheets are these paintings, and sound
    python tools/landscape-art/evergreens.py --import RAW.png --name white-pine-5

Unlike the other trees, these are not drawn by a script. An image model painted
each one large (paint_evergreen.py; paintings/evergreens.json keeps the model
and the prompts), and paintings/<name>.png is that painting on the canvas this
script works on, with a clear background. A model does not paint the same tree
twice, so the paintings are sources: keep them.

Everything after the painting is done here, so every look of a tree is the same
tree, pixel for pixel:

- finish: build.py's shrink to frame size, our own colours, outline and shadow.
- snow:   lies on each needle mass that is lighter than what is above it.
- wind:   the maples' light-wind puff (build.PUFF / LEAN), made from the still
          sprite: needle clusters lean one pixel, the top first and longest, and
          a few needles show paler. Trunk, limbs and shadow never move.

The paintings are larger than the trees are now: a pine stood 230 px tall, seven
villagers, and a hemlock 180. Beside the houses that was too tall (Jeff), so they
are finished at 143 and 126 px, four and a half villagers and four.

A sheet is two rows of the kind's frames (a pine's 96x160, a hemlock's
104x144), anchor 0.5/0.93, render_scale 2:
`default` (LOOP frames at LOOP_FPS) and `winter-snowy` (one still frame). LOOP is
28, not the maples' 36, so that a row stays inside the 4096 px that some phones
allow a texture; at 5 fps it lasts about as long.

Needs Pillow and numpy. The committed sheets were made with Pillow 13.0.0 and
numpy 2.5.5; another version may round or draw random numbers differently, and
then --check says so.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageChops, ImageFilter

import build as B

S = B.S
HERE = os.path.dirname(os.path.abspath(__file__))
PAINTINGS = os.path.join(HERE, "paintings")

LOOP, LOOP_FPS = 28, 5
PUFF_AT = LOOP - len(B.PUFF)
MAX_TEXTURE = 4096
WIDEST = 138                   # a painting, frame px
SOLID = 200                    # alpha: the tree is above it, its shadow below

# Grey-brown bark, a little cooler than the maple's.
BARK = ["221c1a", "3b322d", "574a42", "76675b", "998a7a"]
SNOW_SHADE = "9fb2c4"          # the underside of lying snow
SNOW_EDGE = "8499ae"           # the outline where snow meets the air
LUMA = np.array([.3, .59, .11])


class Kind:
    """What makes one kind of evergreen its own."""

    def __init__(self, frame, painted, tall, bole, needles, warm, pale, crown_y, migration, olive=False):
        self.frame = frame            # width, height, anchor
        self.painted = painted        # foot to tip of its paintings in paintings/, frame px
        self.tall = tall              # and on the sheet: finish() shrinks the painting to it
        self.bole = bole              # rows above the anchor that are only trunk
        self.needles = needles        # the needles' colours, dark to light
        self.warm = warm              # and where the sun has warmed them
        self.pale = pale              # a needle's underside, shown in the wind
        self.crown_y = crown_y        # the crown's middle, frame px: the shadow hangs on it
        self.migration = migration and os.path.join(B.ROOT, "migrations", migration)
        self.olive = olive            # its needles run to olive (olive_to_green)
        self.foot = round(frame[1] * frame[2])
        self.species = B.Species(
            frame=frame, looks=["default"], leafy=("default",),
            crown=(frame[0] * S * 0.5, crown_y * S, 48 * S, 100 * S),
            bark=BARK, twig=BARK, crown_bark=BARK, extra_bark=[],
            ramps={"default": (needles, warm, None)}, underside={}, foot={},
        )


KINDS = {
    # Soft blue-green, and a warmer green where the sun has bleached it.
    "white-pine": Kind(
        frame=(96, 160, 0.93), painted=230, tall=143, bole=14, crown_y=160 * 0.46, migration="LLM-1575-smaller-evergreens_up.sql",
        needles=["10211a", "1a3528", "264c39", "37674a", "50865c", "78a874", "a8cc94"],
        warm=["17281a", "264226", "385c30", "4f7a3c", "6e9a4c", "96ba66", "c2d88a"], pale="96baa0"),
    # A deeper, warmer green than the pine's, yellow-green on the lit tips. Its
    # branches hang almost to the ground.
    "hemlock": Kind(
        frame=(104, 144, 0.93), painted=180, tall=126, bole=6, crown_y=144 * 0.93 - 126 * 0.52, migration="LLM-1575-smaller-evergreens_up.sql",
        needles=["0e1c12", "18301c", "244628", "345f32", "4c7c3e", "70994e", "9cba68"],
        warm=["141e10", "24341a", "385024", "506c2e", "6c8a3c", "90a850", "b8c672"], pale="9cb47c", olive=True),
}

# What grows back where one was felled (broadleaves.py has the leafy ones).
for grown in list(KINDS):
    k = KINDS[grown]
    for age, (frame, painted, tall, bole) in {"sapling": ((48, 48, 0.93), 44, 33, 2), "young": ((68, 92, 0.93), 104, 78, 4)}.items():
        KINDS["%s-%s" % (age, grown)] = Kind(frame=frame, painted=painted, tall=tall, bole=bole, crown_y=frame[1] * 0.93 - tall * 0.5, migration=None,
                                             needles=k.needles, warm=k.warm, pale=k.pale, olive=k.olive)

# name -> (snow seed, wind seed). The fourth is storm-battered: a broken top and
# one long low limb. Place it rarely.
TREES = {
    "white-pine-1": (7, 97),
    "white-pine-2": (7, 98),
    "white-pine-3": (7, 99),
    "white-pine-4": (7, 100),
    "hemlock-1": (7, 97),
    "hemlock-2": (7, 98),
    "hemlock-3": (7, 100),
    "sapling-white-pine-1": (7, 97),
    "sapling-hemlock-1": (7, 98),
    "young-white-pine-1": (7, 99),
    "young-hemlock-1": (7, 100),
}


def kind_of(name):
    return KINDS[name.rsplit("-", 1)[0]]


def near(mask):
    """How many of a pixel's eight neighbours are in the mask."""
    return sum(np.roll(np.roll(mask, dy, 0), dx, 1).astype(int) for dy in (-1, 0, 1) for dx in (-1, 0, 1)) - mask


def blur(a, radius):
    im = Image.fromarray(np.clip(a * 255, 0, 255).astype("uint8"))
    return np.asarray(im.filter(ImageFilter.GaussianBlur(radius)), float) / 255


def needles(a, kind):
    """The green of the tree. Never the lowest bole rows, where a greenish bark
    pixel would sway or take snow."""
    c = a[..., :3].astype(int)
    green = (a[..., 3] > SOLID) & (c[..., 1] > c[..., 0] + 3)
    green[kind.foot - kind.bole:] = False
    return green


# ---------------------------------------------------------------- the painting

def to_canvas(raw, kind):
    """A model's picture (clear background, any size) cut to the tree and scaled
    to this script's canvas, as tall as its kind is painted. The paintings are
    larger than the trees on the sheets (Kind.tall), so a tree can grow again."""
    im = Image.open(raw).convert("RGBA")
    im = im.crop(im.getchannel("A").point(lambda v: 255 if v > 128 else 0).getbbox())
    k = min(kind.painted * S / im.height, WIDEST * S / im.width)
    # premultiplied, or the clear pixels' colour bleeds into the edge
    return im.convert("RGBa").resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")


def olive_to_green(im):
    """Hemlock needles run to olive, red as strong as green, which the shrink
    reads as bark. Lift their green just past their red; the shrink picks our own
    colour by lightness, so this shows nowhere else. The bark is far redder."""
    a = np.asarray(im).astype(int)
    r, g, b = a[..., 0], a[..., 1], a[..., 2]
    olive = (r - g < 12) & (g - r <= 6) & (g - b > 8)
    a[..., 1][olive] = np.clip(r[olive] + 7, 0, 255)
    return Image.fromarray(a.astype("uint8"), "RGBA")


def cast_shadow(crown, kind):
    """The crown's shape squashed onto the ground and pushed right, as build.py's
    trees cast theirs, but flatter: this crown is twice as tall, and at the
    maples' squash its shadow would run off the frame. Smoothed first, or the
    squash turns every limb tip into a one-pixel streak."""
    k = kind.tall / 200                      # a small tree's is smaller all round
    sq, lean, dx = 0.17, 0.03, round(5 * k) * S
    e, f = 1 / sq, kind.species.crown[1] - (B.BASE_Y - 5 * S) / sq
    alpha = crown.filter(ImageFilter.GaussianBlur(8 * S * k)).point(lambda v: 255 if v > 84 else 0)
    return alpha.transform((B.W, B.H), Image.AFFINE,
                           (1, lean * e, -dx - lean * B.BASE_Y + lean * f, 0, e, f), resample=Image.BILINEAR)


def finish(painting, kind):
    """The still summer sprite."""
    B.use_frame(kind.species)
    im = olive_to_green(painting) if kind.olive else painting
    k = kind.tall / kind.painted
    im = im.convert("RGBa").resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")
    # It stands on its trunk's foot, not on the middle of its box.
    foot = im.crop((0, int(im.height * .97), im.width, im.height)).getchannel("A").point(lambda v: 255 if v > 128 else 0).getbbox()
    fx = (foot[0] + foot[2]) // 2 if foot else im.width // 2
    x = max(2 * S, min(B.W // 2 - fx, B.W - im.width - 2 * S))
    body = Image.new("RGBA", (B.W, B.H))
    body.alpha_composite(im, (x, max(0, int(B.BASE_Y) - im.height + S)))
    r, g, _, alpha = body.split()
    green = ImageChops.subtract(g, r).point(lambda v: 255 if v > 4 else 0)
    crown = ImageChops.multiply(green, alpha.point(lambda v: 255 if v > 128 else 0))
    sprite = B.shrink(kind.species, "default", body, cast_shadow(crown, kind), crown, (kind.needles, kind.warm))
    return despeck(np.asarray(sprite), kind)


def despeck(a, kind):
    """The shrink reads a pale, greyish needle tip as bark, a pink speck among
    the needles: give it the needle colour of its own lightness."""
    ramp = np.array([B.rgb(h)[:3] for h in kind.needles], float)
    solid, green = a[..., 3] > SOLID, needles(a, kind)
    lum = a[..., :3].astype(float) @ LUMA
    speck = solid & ~green & (lum > 62) & (near(green) >= 3)
    foot = np.nonzero(solid.any(1))[0].max()
    trunk = np.median(np.nonzero(solid[foot - kind.tall // 8])[0])
    speck &= abs(np.arange(a.shape[1])[None, :] - trunk) > 3
    out = a.copy()
    out[speck, :3] = ramp[abs(lum[speck][:, None] - (ramp @ LUMA)[None]).argmin(1)]
    return out


# ---------------------------------------------------------------- the snow

def snow(a, seed, kind):
    """Snow where a needle mass is lighter than what is above it: open air, or
    the shade under the next mass up."""
    h, w = a.shape[:2]
    c = a.astype(float)
    solid, green = c[..., 3] > SOLID, needles(a, kind)
    lum = c[..., :3] @ LUMA / 255 * solid
    soft = blur(lum, 1.6)
    up4, up7 = np.zeros_like(soft), np.zeros_like(soft)
    up4[4:], up7[7:] = soft[:-4], soft[:-7]
    # judged against the light around it, so the shaded side gets its snow too
    around = blur(lum, 14) / np.maximum(blur(solid.astype(float), 14), .05)
    gain = np.clip(.42 / np.maximum(around, .12), .85, 1.9)
    ledge = np.maximum(soft - up7, (soft - up4) * 1.3) * gain
    rnd = np.random.default_rng(seed)
    drift = blur(rnd.random((h, w)), 3.0)
    drift = (drift - drift.mean()) / drift.std()
    score = blur(np.clip(ledge * 3.2, 0, 1), 0.9) + drift * .085 + (rnd.random((h, w)) - .5) * .06
    lies = green & (score > .40 / .95)
    for _ in range(2):         # no single flecks, no single holes
        n = near(lies)
        lies = (lies & (n >= 3)) | (green & (n >= 6))

    out = c.copy()
    out[green, :3] = np.clip(c[green, :3] * [.90, .96, 1.04], 0, 255)     # colder needles under a winter sky
    dull, mid, bright = (np.array(B.rgb(x)[:3], float) for x in B.SNOW)
    for y, x in zip(*np.nonzero(lies)):
        top, bottom = not lies[y - 1, x], y + 1 < h and not lies[y + 1, x]
        right = x + 1 < w and not lies[y, x + 1]
        v = soft[y, x]
        out[y, x, :3] = B.rgb(SNOW_SHADE)[:3] if bottom else dull if (right or v < .28) else bright if (top or v > .42) else mid
    # The dark outline over snow reads as loose dots: it becomes the snow's own edge.
    air = ~solid
    for y in range(1, h - 1):
        for x in range(1, w - 1):
            if solid[y, x] and not lies[y, x] and lies[y:y + 2, x - 1:x + 2].any() and air[y - 1:y + 2, x - 1:x + 2].any():
                out[y, x, :3] = B.rgb(SNOW_EDGE)[:3]
    return np.clip(out, 0, 255).astype("uint8")


# ---------------------------------------------------------------- the wind

def wind(a, seed, kind):
    """LOOP frames: the still tree, then the puff at the end of the loop."""
    return rustle(a, seed, needles(a, kind), kind.pale, LOOP)


def rustle(a, seed, green, pale_colour, loop):
    """`loop` frames of a still sprite in a light wind. `green` is what may move
    (broadleaves.py passes a crown of any colour), `pale_colour` the undersides."""
    h, w = a.shape[:2]
    rnd = np.random.default_rng(seed)
    solid = a[..., 3] > SOLID
    total = a[..., :3].astype(int).sum(2)
    leaf = green | (solid & (total < 110) & (near(green) >= 2))            # the needles and their outline
    ys, xs = np.nonzero(leaf)
    top, foot = ys.min(), ys.max()
    # Clusters: the needle pixels nearest each of n random ones, wider than tall
    # as the plumes are.
    n = max(24, len(ys) // 70)
    seeds = np.stack([ys, xs], 1)[rnd.choice(len(ys), n, replace=False)]
    yy, xx = np.mgrid[:h, :w]
    best, cell = np.full((h, w), 1e9), np.zeros((h, w), int)
    for i, (y, x) in enumerate(seeds):
        d = (yy - y) ** 2 * 1.9 + (xx - x) ** 2
        closer = d < best
        best[closer], cell[closer] = d[closer], i
    height = np.clip((foot - seeds[:, 0]) / (foot - top), 0, 1)
    threshold = .30 + .55 * rnd.random(n)
    period, phase, stirs = rnd.integers(4, 7, n), rnd.integers(0, 6, n), rnd.random(n)
    fleck = rnd.random((h, w))

    frames = [a] * loop
    for i, (stir, lean) in enumerate(zip(B.PUFF, B.LEAN)):
        f = a.copy()
        moving = leaf & (lean * (.25 + .75 * height) >= threshold)[cell]
        for y, x in zip(*np.nonzero(moving)):     # what a leaning cluster uncovers at the crown's edge
            if x and not moving[y, x - 1] and not solid[y, x - 1]:
                f[y, x] = a[y, x - 1]
        y, x = np.nonzero(moving[:, :-1])
        f[y, x + 1] = a[y, x]
        turned = ((i + phase) % period < 2) & (stirs < stir * .42)
        pale = np.roll(green & turned[cell] & (fleck < .34) & (total > 135), 0, 1)
        f[pale, :3] = np.clip(f[pale, :3] * .72 + np.array(B.rgb(pale_colour)[:3]) * .28, 0, 255).astype("uint8")
        frames[loop - len(B.PUFF) + i] = f
    return frames


# ---------------------------------------------------------------- sheets

def build_sheet(name):
    kind, (snow_seed, wind_seed) = kind_of(name), TREES[name]
    fw, fh = kind.frame[:2]
    still = finish(Image.open(os.path.join(PAINTINGS, name + ".png")).convert("RGBA"), kind)
    sheet = Image.new("RGBA", (LOOP * fw, 2 * fh))
    for i, f in enumerate(wind(still, wind_seed, kind)):
        sheet.paste(Image.fromarray(f), (i * fw, 0))
    sheet.paste(Image.fromarray(snow(still, snow_seed, kind)), (0, fh))
    return sheet


def check_migration(kind_name, kind):
    """The catalog migration gives each of this kind's sheets its frame."""
    if kind.migration is None:
        return []
    if not os.path.exists(kind.migration):
        return ["%s is missing" % kind.migration]
    with open(kind.migration, encoding="utf-8") as f:
        sql = "\n".join(line.split("--")[0] for line in f)
    return ["the %s migration does not give %s the frame %dx%d" % (kind_name, name, *kind.frame[:2])
            for name in TREES if kind_of(name) is kind
            and "'res://assets/trees/%s.png', %d, %d)" % (name, *kind.frame[:2]) not in sql]


def check(out_dir):
    """The sheets are these paintings, finished; and each is sound."""
    bad = []
    for name in TREES:
        kind = kind_of(name)
        fw, fh = kind.frame[:2]
        path = os.path.join(out_dir, name + ".png")
        if not os.path.exists(path):
            bad.append("%s: missing" % name)
            continue
        have = Image.open(path).convert("RGBA")
        if have.size != (LOOP * fw, 2 * fh) or have.width > MAX_TEXTURE:
            bad.append("%s: is %s" % (name, have.size))
            continue
        a = np.asarray(have)
        if (a != np.asarray(build_sheet(name))).any():
            bad.append("%s: is not what this script paints" % name)
        frames = [a[:fh, i * fw:(i + 1) * fw] for i in range(LOOP)] + [a[fh:, :fw]]
        still = frames[0]
        if (a[fh:, fw:, 3] > 0).any():
            bad.append("%s: the snowy row has more than one frame" % name)
        if any((f != still).any() for f in frames[:PUFF_AT]):
            bad.append("%s: moves outside the puff" % name)
        solid = still[..., 3] > SOLID
        foot = kind.foot
        trunk = solid[foot - 6, fw // 2 - 3:fw // 2 + 4]
        if not trunk.any() or not solid[foot - 1].any() or solid[foot + 1:].any():
            bad.append("%s: the trunk is not on the anchor" % name)
        for i, f in enumerate(frames):
            if (f[:, [0, -1], 3] > 0).any() or (f[0, :, 3] > 0).any():
                bad.append("%s: frame %d touches the frame's edge" % (name, i))
            if (f[foot - kind.bole:] != still[foot - kind.bole:]).any():
                bad.append("%s: frame %d moves the trunk's foot" % (name, i))
        if ((frames[-1][..., 3] > SOLID) != solid).any():
            bad.append("%s: the snowy tree has another shape" % name)
    for kind_name, kind in KINDS.items():
        bad += check_migration(kind_name, kind)
    for line in bad:
        print("BAD", line)
    print("%d evergreens checked, %d problems" % (len(TREES), len(bad)))
    return not bad


def main():
    parser = argparse.ArgumentParser(description="Finish salem's evergreens from their paintings.")
    parser.add_argument("--out", default=B.OUT_DIR, help="where the sheets go (default client/assets/trees)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of making them")
    parser.add_argument("--import", dest="raw", help="cut a model's picture to the canvas, into paintings/")
    parser.add_argument("--name", help="with --import: the painting's name")
    args = parser.parse_args()
    if args.raw:
        if not args.name:
            parser.error("--import needs --name")
        to_canvas(args.raw, kind_of(args.name)).save(os.path.join(PAINTINGS, args.name + ".png"), optimize=True)
        return
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name in TREES:
        build_sheet(name).save(os.path.join(args.out, name + ".png"), optimize=True)
        print("painted", name)


if __name__ == "__main__":
    main()
