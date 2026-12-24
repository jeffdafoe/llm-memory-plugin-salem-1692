"""Finishes salem's broadleaf trees from large paintings: red oaks, white ashes,
sugar maples, American chestnuts and paper birches, and the saplings and
half-grown trees of each (paint_young.py), for a forest that grows back.

    python tools/landscape-art/broadleaves.py            # client/assets/trees/<name>.png
    python tools/landscape-art/broadleaves.py --out DIR --trees red-oak-1,sugar-maple-2
    python tools/landscape-art/broadleaves.py --check
    python tools/landscape-art/broadleaves.py --import LEAF.png BARE.png --name red-oak-4

An image model paints each tree twice (paint_broadleaf.py): in summer leaf, and
then, given that picture, the very same tree bare. paintings/<name>-leaf.webp
and -bare.webp are those two on this script's canvas, on the same spot; they are
sources, for a model never paints the same tree twice. All eight looks of
build.LOOKS come from them, so a tree keeps its limbs through the year:

- the leafy looks colour the crown by its lightness, two ramps mixed in patches
  as build.py mixes them, so September and October are the summer tree turned;
- the bare looks add fallen leaves, or snow along the limbs.

Size, colours, outline, shadow and fallen leaves are build.py's; the wind is
evergreens.py's rustle.

A sheet has four rows of frames, anchor 0.5/0.93, render_scale 2. Rows 0 to 2
are `default`, `autumn-clean` and `autumn-leaves`, a loop each; row 3 holds the
five still looks side by side, in STILL order (a row each would double what the
sheet takes in a tablet's memory). A loop is as long as fits the 4096 px that
some phones allow a texture.

Needs Pillow and numpy, the versions named in evergreens.py.
"""

import argparse
import os
import random
import re
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

import build as B
import evergreens as E

S = B.S
LEAFY = ["default", "autumn-clean", "autumn-leaves"]
STILL = ["autumn-bare", "winter-clean", "winter-leaves", "winter-snowy-top", "winter-snowy"]
ANCHOR = 0.93


ALL_WAYS = ((-1, 0), (1, 0), (0, -1), (0, 1))
UP_LEFT = ((-1, 0), (0, -1))


def turning(start, speed, most=1.0):
    """How far a patch (0..1) has turned from its first ramp to its second."""
    return lambda p: np.clip((p - start) * speed, 0, most)


class Kind:
    """What makes one kind of broadleaf its own."""

    def __init__(self, frame, bark, ramps, pale, fallen, foot, migration, twig=None, marks=(), fatten=ALL_WAYS, leaf_fatten=(), bole=22):
        self.fw, self.fh = frame
        self.loop, self.fps = (36, 6) if self.fw * 36 <= E.MAX_TEXTURE else (28, 5)
        self.ramps = ramps            # leafy look -> (ramp, ramp, turning)
        self.pale = pale              # leafy look -> a leaf's underside, shown in the wind
        self.fallen, self.foot = fallen, foot
        # Which ways a bare twig grows by a painting pixel (four on dense, fine
        # twigs makes clots), and the same for the tree in leaf: a sapling's stem.
        self.fatten, self.leaf_fatten = fatten, leaf_fatten
        self.migration = migration and os.path.join(B.ROOT, "migrations", migration)
        self.bole = bole              # rows above the anchor that are only trunk, frame px
        self.look_args = dict(bark=bark, ramps=ramps, pale=pale, fallen=fallen, twig=twig, marks=marks)
        self.species = B.Species(
            frame=(self.fw, self.fh, ANCHOR), looks=LEAFY + STILL, leafy=tuple(LEAFY), crown=(self.fw * S * 0.5, self.fh * S * 0.4, 1, 1),
            bark=bark, twig=twig or bark, crown_bark=bark + (twig or []), extra_bark=(twig or []) + list(marks), ramps={k: (a, b, None) for k, (a, b, _) in ramps.items()},
            underside={}, fallen=fallen, foot={"autumn-leaves": foot, "autumn-bare": foot}, foot_spread=self.fw * 0.15)


    def younger(self, frame, bole, foot, **kw):
        """The same tree not yet grown: its colours, on a smaller frame. The
        catalog has no row for it yet, so there is no migration to check."""
        return Kind(frame=frame, bole=bole, foot=foot, migration=None, **kw, **self.look_args)


OAK_GREEN = ["14281a", "20402a", "2f5830", "437036", "5c8a3e", "7ca64c", "a2c266"]
OAK_OLIVE = ["202e16", "324820", "48642a", "617e34", "7e9a42", "9eb656", "becc74"]
OAK_BRONZE = ["34210f", "543716", "745020", "93692c", "ae843e", "c6a05a"]
OAK_RED = ["341210", "521c16", "72291c", "913a24", "aa5032", "c07048"]
ASH_GREEN = ["16301e", "24482a", "366434", "4c803c", "689c48", "8cb85c", "b2d07a"]
ASH_FRESH = ["26381a", "3a5424", "547430", "70943c", "90b04c", "b0ca64", "cede88"]
ASH_GOLD = ["463410", "6e5418", "967624", "ba9836", "d6b650", "ead07a"]
ASH_PLUM = ["34181e", "54282c", "74383a", "945048", "b06e58", "ca9270"]

KINDS = {
    "red-oak": Kind(
        frame=(144, 152), bark=["1e1b19", "3a3531", "5a534c", "7e766c", "a29a8e"], migration="LLM-1525c-oak-ash_up.sql",
        ramps={"default": (OAK_GREEN, OAK_OLIVE, turning(0, 0.55)), "autumn-clean": (OAK_GREEN, OAK_BRONZE, turning(0.5, 2.5)),
               "autumn-leaves": (OAK_BRONZE, OAK_RED, turning(-0.25, 1))},
        pale={"default": "90b07e", "autumn-clean": "c0a468", "autumn-leaves": "d8a070"},
        fallen=["8a3a20", "a85c2c", "b8862e"], foot=30),
    "white-ash": Kind(
        frame=(112, 144), bark=["35312d", "56514b", "746e66", "948d83", "b2ab9f"], migration="LLM-1525c-oak-ash_up.sql",
        ramps={"default": (ASH_GREEN, ASH_FRESH, turning(0, 0.6)), "autumn-clean": (ASH_GREEN, ASH_GOLD, turning(0.45, 2.5)),
               "autumn-leaves": (ASH_GOLD, ASH_PLUM, turning(0.3, 1.15, 0.75))},
        pale={"default": "a2c294", "autumn-clean": "d0c078", "autumn-leaves": "e4cc90"},
        fallen=["d6b650", "ba9836", "864a58"], foot=20),
    # The painted maples of build.py, their colours kept.
    "sugar-maple": Kind(
        frame=(112, 128), bark=B.BARK, migration="LLM-1525d-sugar-maple_up.sql",
        ramps={"default": (B.GREEN, B.GREEN_WARM, turning(0, 0.6)), "autumn-clean": (B.GREEN, B.YELLOW, turning(0.55, 2.5)),
               "autumn-leaves": (B.YELLOW, B.RED, turning(0, 1))},
        pale={"default": "93b47c", "autumn-clean": "c8bf72", "autumn-leaves": "e8bc72"},
        fallen=B.LEAVES, foot=24),
    # The painted chestnuts and birches of build.py, their colours kept.
    "american-chestnut": Kind(
        frame=(136, 144), bark=B.CHESTNUT_BARK, migration="LLM-1525e-chestnut-birch_up.sql",
        ramps={"default": (B.CHESTNUT_GREEN, B.CHESTNUT_OLIVE, turning(0, 0.55)), "autumn-clean": (B.CHESTNUT_GREEN, B.CHESTNUT_GOLD, turning(0.5, 2.5)),
               "autumn-leaves": (B.CHESTNUT_GOLD, B.RUSSET, turning(0, 1))},
        pale={"default": "8cb08a", "autumn-clean": "c4b46a", "autumn-leaves": "e0bc7c"},
        fallen=["d99a3a", "b8862e", "c8702a"], foot=30),
    "paper-birch": Kind(
        frame=(96, 144), bark=B.BIRCH_BARK, twig=B.BIRCH_TWIG, marks=B.BIRCH_MARK, fatten=UP_LEFT,
        migration="LLM-1525e-chestnut-birch_up.sql",
        ramps={"default": (B.BIRCH_GREEN, B.BIRCH_LIME, turning(0, 0.6)), "autumn-clean": (B.BIRCH_GREEN, B.BIRCH_GOLD, turning(0.5, 2.5)),
               "autumn-leaves": (B.BIRCH_GOLD, B.BIRCH_AMBER, turning(0, 0.55))},
        pale={"default": "b0cc8c", "autumn-clean": "dccf7a", "autumn-leaves": "f4e28e"},
        fallen=["f0d03c", "d8b024", "d89628"], foot=18),
}

# What grows back where a tree was felled: a sapling a little taller than a
# man, then a half-grown tree.
for grown in list(KINDS):
    KINDS["sapling-" + grown] = KINDS[grown].younger((56, 60), bole=6, foot=6, fatten=UP_LEFT, leaf_fatten=ALL_WAYS)
    KINDS["young-" + grown] = KINDS[grown].younger((88, 104), bole=12, foot=14, fatten=UP_LEFT)

# name -> (foot to top in frame px, seed)
TREES = {
    "red-oak-1": (128, 31), "red-oak-2": (136, 47), "red-oak-3": (132, 11),
    "white-ash-1": (128, 12), "white-ash-2": (122, 5), "white-ash-3": (120, 26),
    "sugar-maple-1": (110, 9), "sugar-maple-2": (108, 38), "sugar-maple-3": (112, 21),
    "american-chestnut-1": (112, 3), "american-chestnut-2": (126, 14), "american-chestnut-3": (128, 45),
    "paper-birch-1": (126, 5), "paper-birch-2": (124, 17), "paper-birch-3": (122, 33),
    "sapling-red-oak-1": (44, 31), "sapling-white-ash-1": (48, 12), "sapling-sugar-maple-1": (45, 9),
    "sapling-american-chestnut-1": (44, 3), "sapling-paper-birch-1": (48, 5),
    "young-red-oak-1": (84, 31), "young-white-ash-1": (88, 12), "young-sugar-maple-1": (82, 9),
    "young-american-chestnut-1": (84, 3), "young-paper-birch-1": (90, 5),
}


def kind_of(name):
    return KINDS[name.rsplit("-", 1)[0]]


def painting(name, which):
    return os.path.join(E.PAINTINGS, "%s-%s.webp" % (name, which))


# ---------------------------------------------------------------- the paintings

def solid_box(im):
    return im.getchannel("A").point(lambda v: 255 if v > 128 else 0).getbbox()


def import_pair(leaf, bare, name):
    """The model's two pictures onto the canvas: the same scale and the same
    spot, the trunk's foot on the anchor."""
    kind, (tall, _) = kind_of(name), TREES[name]
    B.use_frame(kind.species)
    leaf, bare = Image.open(leaf).convert("RGBA"), Image.open(bare).convert("RGBA")
    if bare.size != leaf.size:
        bare = bare.resize(leaf.size, Image.LANCZOS)
    box = solid_box(leaf)
    k = tall * S / (box[3] - box[1])
    foot = solid_box(leaf.crop((0, box[3] - 14, leaf.width, box[3])))
    x = round(B.W / 2 - (foot[0] + foot[2]) / 2 * k)
    canvases = {}
    for which, im in (("leaf", leaf), ("bare", bare)):
        big = im.convert("RGBa").resize((round(im.width * k), round(im.height * k)), Image.LANCZOS).convert("RGBA")
        y = round(B.BASE_Y + S - solid_box(im)[3] * k)
        left, top, right, _ = solid_box(big)
        if x + left < 0 or y + top < 0 or x + right > B.W:
            raise SystemExit("%s: the %s tree does not fit its frame; make it lower in TREES" % (name, which))
        canvas = Image.new("RGBA", (B.W, B.H))
        canvas.paste(big.crop((max(0, -x), max(0, -y), big.width, big.height)), (max(0, x), max(0, y)))
        canvases[which] = canvas
    for which, canvas in canvases.items():
        canvas.save(painting(name, which), lossless=True, quality=100, method=6)


def crown_of(a, bole):
    """Which pixels of the summer painting are leaves: green, or the yellow-olive
    of a sunlit tuft. Bark is redder and greyer; its few greenish flecks are
    alone among bark, or down at the foot, and would turn and sway like leaves."""
    r, g, b, alpha = (a[..., i].astype(int) for i in range(4))
    top = np.maximum(np.maximum(r, g), b)
    leaf = (alpha > 40) & ((g > r + 2) | ((g - b > .27 * top) & (r - g < .12 * top)))
    most = np.asarray(Image.fromarray((leaf * 255).astype("uint8")).filter(ImageFilter.MedianFilter(9))) > 0
    leaf &= most
    leaf[int(B.BASE_Y) - bole * S:] = False
    return leaf


def patches(seed):
    """build.py's patches of colour over the canvas, 0..1."""
    at = B.value_noise(seed, 4)
    coarse = np.array([[at(x * 8, y * 8) for x in range(B.W // 8)] for y in range(B.H // 8)])
    return np.asarray(Image.fromarray((coarse * 255).astype("uint8")).resize((B.W, B.H), Image.BILINEAR), float) / 255


def along(ramp, v):
    c = np.array([B.rgb(h)[:3] for h in ramp], float)
    x = np.clip(v, 0, 1) * (len(c) - 1)
    i = np.minimum(x.astype(int), len(c) - 2)
    t = (x - i)[..., None]
    return c[i] * (1 - t) + c[i + 1] * t


def thicken(im, ways):
    """A twig finer than a frame pixel would break into dots in the shrink."""
    fat = Image.new("RGBA", im.size)
    for dx, dy in ways:
        fat.alpha_composite(im.transform(im.size, Image.AFFINE, (1, 0, dx, 0, 1, dy)))
    fat.alpha_composite(im)
    return fat


SQUASH = 0.26                  # how flat the shadow lies


def shadow_row(y, middle):
    """Where on the ground row y of the tree casts its shadow: the crown's
    middle a little above the foot."""
    return B.BASE_Y - 6 * S + (y - middle) * SQUASH


def widest_run(row):
    """The longest unbroken run of True in a row."""
    ends = np.flatnonzero(np.diff(np.r_[0, np.asarray(row, int), 0]))
    return int(max(ends[1::2] - ends[::2], default=0))


def trunk_width(alpha, low):
    """How wide the trunk is just under the crown, canvas px."""
    return int(np.median([widest_run(row) for row in np.asarray(alpha)[low + 1:low + 1 + 4 * S] > 128]))


def cast_shadow(body, crown_rows, crown=None):
    """build.py's shadow, hung on the crown's own middle and pushed less far
    right: these crowns nearly fill their frames. The trunk casts none in front
    of the foot, where it would be a stub sticking out toward us: not the bare
    trunk under the crown, nor what of it shows between the low limbs. There
    only the leaves cast it (crown: which pixels they are), or on a bare tree
    all wood much thinner than the trunk."""
    top, low = crown_rows
    middle = (top + low) / 2
    alpha = body.getchannel("A")
    a = np.array(alpha)
    a[low + 1:] = 0
    front = round(middle + 6 * S / SQUASH)      # from this row down it falls in front of the foot
    if front <= low:
        if crown is not None:
            casts = crown
        else:
            n = max(3, int(trunk_width(alpha, low) * .6) | 1)
            thick = alpha.point(lambda v: 255 if v > 128 else 0).filter(ImageFilter.MinFilter(n)).filter(ImageFilter.MaxFilter(n + 4))
            casts = np.asarray(thick) == 0
        a[front:][~casts[front:]] = 0
    lean, dx = 0.03, 2 * S
    e, f = 1 / SQUASH, middle - (B.BASE_Y - 6 * S) / SQUASH
    return Image.fromarray(a).transform((B.W, B.H), Image.AFFINE,
                                        (1, lean * e, -dx - lean * B.BASE_Y + lean * f, 0, e, f), resample=Image.BILINEAR)


def stub(still, foot, trunk):
    """Whether a bare tree's shadow has a block near the trunk's width (frame
    px) in front of the foot, two rows deep. The limbs' own hatch is finer."""
    dark = still[foot + 1:, :, 3] == B.SHADOW[3]
    return trunk >= 4 and any(widest_run(a & b) >= .75 * trunk for a, b in zip(dark, dark[1:]))


# ---------------------------------------------------------------- the snow

def snow(im, seed, bole, floor=None):
    """Snow along the upper side of the limbs, deeper on the thick ones, and here
    and there on a twig. floor: only above this row, a dusting on the top."""
    a = np.asarray(im).copy()
    solid = a[..., 3] > E.SOLID
    h, w = solid.shape
    rnd = np.random.default_rng(seed)
    foot = round(h * ANCHOR)
    # how thick the wood is, straight down from each pixel
    thick, run = np.zeros((h, w), int), np.zeros(w, int)
    for y in range(h - 1, -1, -1):
        run = np.where(solid[y], run + 1, 0)
        thick[y] = run
    top = solid.copy()
    top[1:] &= ~solid[:-1]
    top[foot - bole - 4:] = False
    if floor is not None:
        top[floor:] = False
    lit, mid, edge = B.rgb(B.SNOW[2]), B.rgb(B.SNOW[0]), B.rgb("8d9eae")
    for y, x in zip(*np.nonzero(top)):
        t, bare_above = thick[y, x], y > 0 and not solid[y - 1, x]
        if t <= 2:
            if bare_above and rnd.random() < (.5 if floor is None else .3):
                a[y - 1, x] = lit
            continue
        if rnd.random() < (.06 if floor is None else .4):
            continue
        if bare_above:
            a[y - 1, x] = edge        # or it is lost against snowy ground
        a[y, x] = lit
        if floor is None and t >= 4:
            a[y + 1, x] = lit if t >= 6 else mid
        if floor is None and t >= 8:
            a[y + 2, x] = mid
    out = Image.fromarray(a)
    if floor is None:
        half = max(min(14, bole), w * .13)
        ImageDraw.Draw(out).ellipse((w / 2 - half, foot - 2, w / 2 + half + 2, foot + 3), fill=B.rgb("eef3f7"))
    return out


# ---------------------------------------------------------------- sheets

def in_leaf(name):
    """The summer painting, and which of its pixels are the crown."""
    kind = kind_of(name)
    B.use_frame(kind.species)
    leaf = Image.open(painting(name, "leaf")).convert("RGBA")
    if kind.leaf_fatten:
        leaf = thicken(leaf, kind.leaf_fatten)
    return leaf, crown_of(np.asarray(leaf), kind.bole)


def in_winter(name):
    """The bare painting."""
    return thicken(Image.open(painting(name, "bare")).convert("RGBA"), kind_of(name).fatten)


def rows_of(crown):
    """The crown's top and lowest row."""
    rows = np.nonzero(crown.any(1))[0]
    return int(rows.min()), int(rows.max())


def looks(name):
    """Every look's still sprite, and the crown's mask in the frame."""
    kind, (_, seed) = kind_of(name), TREES[name]
    sp = kind.species
    leaf, crown = in_leaf(name)
    bare = in_winter(name)
    a = np.asarray(leaf)
    mask = Image.fromarray((crown * 255).astype("uint8"))
    lum = a[..., :3].astype(float) @ E.LUMA
    dark, light = np.percentile(lum[crown & (a[..., 3] > E.SOLID)], (1, 99))
    v = np.clip((lum - dark) / (light - dark), 0, 1) ** .85
    patch = patches(seed)
    crown_rows = rows_of(crown)
    out = {}
    for look in LEAFY + STILL:
        ramps, crown_mask = None, None
        if look in LEAFY:
            first, second, turned = kind.ramps[look]
            hue = turned(patch)[..., None]
            c = a.copy()
            c[crown, :3] = (along(first, v) * (1 - hue) + along(second, v) * hue)[crown].astype("uint8")
            body, ramps, crown_mask = Image.fromarray(c), (first, second), mask
        else:
            body = bare.copy()
        shadow = cast_shadow(body, crown_rows, crown if look in LEAFY else None)
        if look in sp.foot:
            B.foot_leaves(ImageDraw.Draw(body), random.Random(seed + 3), sp.foot[look], sp.fallen, sp)
        if look == "winter-leaves":
            B.foot_leaves(ImageDraw.Draw(body), random.Random(seed + 4), 16, B.DRY_LEAVES, sp)
        sprite = B.shrink(sp, look, body, shadow, crown_mask, ramps)
        if look == "winter-snowy":
            sprite = snow(sprite, seed, kind.bole)
        if look == "winter-snowy-top":
            sprite = snow(sprite, seed, kind.bole, floor=round(sum(crown_rows) / 2 / S))
        out[look] = np.asarray(sprite)
    small = np.asarray(mask.resize((kind.fw, kind.fh), Image.BOX)) >= 128
    return out, small


def build_sheet(name):
    kind, (_, seed) = kind_of(name), TREES[name]
    sprites, crown = looks(name)
    sheet = Image.new("RGBA", (kind.loop * kind.fw, 4 * kind.fh))
    for row, look in enumerate(LEAFY):
        for i, f in enumerate(E.rustle(sprites[look], seed + 60, crown & (sprites[look][..., 3] > E.SOLID), kind.pale[look], kind.loop)):
            sheet.paste(Image.fromarray(f), (i * kind.fw, row * kind.fh))
    for i, look in enumerate(STILL):
        sheet.paste(Image.fromarray(sprites[look]), (i * kind.fw, 3 * kind.fh))
    return sheet


def rect(kind, look):
    """src_x, src_y, frames and fps of a look, as the catalog has them."""
    if look in LEAFY:
        return 0, LEAFY.index(look) * kind.fh, kind.loop, kind.fps
    return STILL.index(look) * kind.fw, 3 * kind.fh, 1, 0


def check(out_dir, names):
    """The sheets are these paintings, finished; each is sound; and the
    migrations name their sheets, frames and loops."""
    bad = []
    for name in names:
        kind = kind_of(name)
        fw, fh, foot = kind.fw, kind.fh, round(kind.fh * ANCHOR)
        path = os.path.join(out_dir, name + ".png")
        if not os.path.exists(path):
            bad.append("%s: missing" % name)
            continue
        a = np.asarray(Image.open(path).convert("RGBA"))
        if a.shape != (4 * fh, kind.loop * fw, 4) or a.shape[1] > E.MAX_TEXTURE:
            bad.append("%s: is %s" % (name, a.shape))
            continue
        if (a != np.asarray(build_sheet(name))).any():
            bad.append("%s: is not what this script paints" % name)
        top, low = rows_of(in_leaf(name)[1])
        ground = int(shadow_row(low, (top + low) / 2) / S) + 1      # the first row below the crown's shadow, frame px
        trunk = trunk_width(in_winter(name).getchannel("A"), low) / S
        for look in LEAFY + STILL:
            x, y, count, _ = rect(kind, look)
            frames = [a[y:y + fh, x + i * fw:x + (i + 1) * fw] for i in range(count)]
            still = frames[0]
            solid = still[..., 3] > E.SOLID
            stem = solid[foot - 6, fw // 2 - 2:fw // 2 + 2]
            if not (stem[1:].all() if fw > 56 else stem.any()):       # a sapling's stem is a pixel or two wide
                bad.append("%s %s: the trunk is not on the anchor" % (name, look))
            if (still[ground:, :, 3] == B.SHADOW[3]).any() or look in STILL and stub(still, foot, trunk):
                bad.append("%s %s: the trunk's shadow sticks out in front" % (name, look))
            if count > 1 and any((f != still).any() for f in frames[:count - len(B.PUFF)]):
                bad.append("%s %s: moves outside the puff" % (name, look))
            for i, f in enumerate(frames):
                if (f[:, [0, -1], 3] > E.SOLID).any() or (f[0, :, 3] > 0).any():
                    bad.append("%s %s: frame %d touches the frame's edge" % (name, look, i))
                if (f[foot - kind.bole:] != still[foot - kind.bole:]).any():
                    bad.append("%s %s: frame %d moves the trunk's foot" % (name, look, i))
        if (a[3 * fh:, len(STILL) * fw:, 3] > 0).any():
            bad.append("%s: something lies beside the still looks" % name)
    for kind_name in sorted({n.rsplit("-", 1)[0] for n in names}):
        bad += check_migration(kind_name)
    for line in bad:
        print("BAD", line)
    print("%d broadleaf trees checked, %d problems" % (len(names), len(bad)))
    return not bad


def check_migration(kind_name):
    kind = KINDS[kind_name]
    if kind.migration is None:
        return []
    if not os.path.exists(kind.migration):
        return ["%s is missing" % kind.migration]
    with open(kind.migration, encoding="utf-8") as f:
        sql = "\n".join(line.split("--")[0] for line in f)
    bad = ["the migration does not name %s's sheet" % n for n in TREES
           if kind_of(n) is kind and "'res://assets/trees/%s.png'" % n not in sql]
    for look in LEAFY + STILL:
        x, y, count, fps = rect(kind, look)
        if not re.search(r"\('%s',\s*'%s',\s*%d,\s*%d,\s*%d,\s*%d,\s*%d,\s*%d\)" % (kind_name, look, x, y, kind.fw, kind.fh, count, fps), sql):
            bad.append("the migration's row for %s %s is not %s" % (kind_name, look, (x, y, kind.fw, kind.fh, count, fps)))
    return bad


def main():
    parser = argparse.ArgumentParser(description="Finish salem's broadleaf trees from their paintings.")
    parser.add_argument("--out", default=B.OUT_DIR, help="where the sheets go (default client/assets/trees)")
    parser.add_argument("--trees", default=",".join(TREES), help="comma-separated names (default all)")
    parser.add_argument("--check", action="store_true", help="check the sheets instead of making them")
    parser.add_argument("--import", dest="pair", nargs=2, metavar=("LEAF", "BARE"), help="a model's two pictures, into paintings/")
    parser.add_argument("--name", help="with --import: the tree's name")
    args = parser.parse_args()
    names = args.trees.split(",")
    if args.pair:
        if args.name not in TREES:
            parser.error("--import needs --name, a tree in TREES")
        import_pair(*args.pair, args.name)
        return
    if args.check:
        sys.exit(0 if check(args.out, names) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name in names:
        build_sheet(name).save(os.path.join(args.out, name + ".png"), optimize=True)
        print("painted", name)


if __name__ == "__main__":
    main()
