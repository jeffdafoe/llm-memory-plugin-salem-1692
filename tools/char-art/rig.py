"""The character rig (LLM-966): a posed 2D skeleton, the body parts hung on it,
and the painter that turns a pose into one layer of a character.

Every layer (the body, hair, each piece of clothing) is drawn from the same
pose, so the layers line up wherever they are stacked. Each body part carries
a depth (larger = nearer the viewer). A layer drawing part P is cut wherever a
nearer part covers P, whatever layer dresses that nearer part: a waistcoat is
cut around the near arm in a side view, so the near arm shows in front of it
whether the arm is in a sleeve or bare. The layers stay independent; the
game stacks them in wardrobe order.

Drawing follows the painted props: shapes painted at S times the art size,
shaded (lit from the upper left), shrunk by area averaging, snapped to the
layer's colour ramps and outlined. Each layer is drawn in the palette-swap
placeholder ramps (client/scripts/farmer_palettes.gd BASE), so the game's dye
system recolours it.
"""
import math

from PIL import Image, ImageChops, ImageDraw

S = 8                 # paint scale
CELL = 128            # art px per frame (density 2)
CX = 64.0             # body centre line
FEET = 88.0           # ground line, art px
OUTLINE = (0x18, 0x18, 0x18)


def hexrgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


# Placeholder ramps, light to dark (farmer_palettes.gd BASE).
SLOTS = {
    "skin": [hexrgb(h) for h in ("f8d8b8", "d89878", "885848")],
    "hair": [hexrgb(h) for h in ("f8f0e0", "c8c8b8", "8898a0", "686878", "503850")],
    "c4": [hexrgb(h) for h in ("fab6c1", "d76ea2", "b7437b", "5b2a54")],
    "c3": [hexrgb(h) for h in ("58e0a0", "289860", "205040")],
    "c3b": [hexrgb(h) for h in ("f8a070", "d84848", "942132")],
    "tool_metal": [hexrgb(h) for h in ("ffffff", "dee1ec", "ada2c1", "6f659b", "463f5f")],
    "tool_wood": [hexrgb(h) for h in ("e7a054", "be602b", "722d19")],
}
EYE_WHITE = hexrgb("f8f8f8")

# Three more skin placeholders for the hand-drawn heads (LLM-1067, heads.py):
# a soft shadow between the ramp's middle and dark, a blush, and a skin-coloured
# outline. The painter never snaps to them (SLOTS["skin"] stays the 3-ramp);
# each skin ramp in farmer_palettes.gd carries the matching three, derived
# from its own colours by skin_extras.py, so they dye with the skin.
SKIN_SHADOW = hexrgb("b4705c")
SKIN_BLUSH = hexrgb("e48c80")
SKIN_LINE = hexrgb("5c3430")

# Every placeholder the palette swap replaces, per slot, in RAMPS order.
SWAP_SLOTS = dict(SLOTS)
SWAP_SLOTS["skin"] = SLOTS["skin"] + [SKIN_SHADOW, SKIN_BLUSH, SKIN_LINE]


def ramp3(slot):
    """(light, base, shade) from a slot's ramp: the 3-ramps as they are, the
    longer ramps from their middle, keeping the lightest off the clothes."""
    r = SLOTS[slot]
    if len(r) == 3:
        return r
    if slot in ("hair", "tool_metal"):
        return [r[1], r[2], r[3]]
    return [r[0], r[1], r[2]]


def darkest(slot):
    return SLOTS[slot][-1]


# --- the skeleton -------------------------------------------------------------

class Pose:
    """Joint positions in art px for one frame, the facing, and per-part depth
    overrides. Joints: head (centre), neck, chest, pelvis, sh_l/sh_r
    (shoulders), el_l/el_r, ha_l/ha_r (hands), hip_l/hip_r, kn_l/kn_r, an_l/an_r
    (ankles). l/r are the figure's own left and right: facing south the
    figure's right is on the viewer's left.

    figure is the body type (FIGURES). The pose functions build the straight
    figure; as_figure fits a pose to another."""

    def __init__(self, facing, joints, depth=None, extra=None, figure="straight"):
        self.facing = facing
        self.j = joints
        self.depth = depth or {}
        self.extra = extra or {}
        self.figure = figure
        self.masks = {}       # the painter's mask cache (shape, nearer_cover)


# The body types, as the old rig's "figure" pick: straight, and curved (a
# woman's figure: narrower shoulders and waist, wider hips, slimmer arms, a
# bust).
FIGURES = ("straight", "curved")


def curved(pose):
    return pose.figure == "curved"


# How far the curved figure's arms sit nearer the centre line, facing south or
# north: its narrower shoulders. The arm's width is set by the elbows, so the
# joints move, not only the drawn shapes.
ARM_IN = 1.0


def as_figure(pose, figure):
    """pose fitted to figure: the same pose with the curved figure's arm
    joints moved in by ARM_IN (front and back views; the side view keeps
    them). Everything drawn from the pose (layers, tools, the face) and every
    point read off it follows, so the rig table's points are per figure."""
    j = dict(pose.j)
    depth, extra = dict(pose.depth), dict(pose.extra)
    if figure == "curved" and pose.facing != "east":
        cx = j["chest"][0]
        for s in ("l", "r"):
            for k in ("sh", "el", "ha"):
                x, y = j[k + "_" + s]
                j[k + "_" + s] = (x - ARM_IN if x > cx else x + ARM_IN, y)
    return Pose(pose.facing, j, depth, extra, figure)


# Depth of each part by facing: what is in front of what. A pose can override.
BASE_DEPTH = {
    "south": {"torso": 0, "pelvis": 0, "head": 2, "neck": 1,
              "uarm_l": 0.5, "farm_l": 0.6, "hand_l": 0.7, "uarm_r": 0.5, "farm_r": 0.6, "hand_r": 0.7,
              "thigh_l": -0.2, "shin_l": -0.3, "foot_l": -0.2, "thigh_r": -0.2, "shin_r": -0.3, "foot_r": -0.2},
    "north": {"torso": 0, "pelvis": 0, "head": 2, "neck": 1,
              "uarm_l": -0.5, "farm_l": -0.6, "hand_l": -0.7, "uarm_r": -0.5, "farm_r": -0.6, "hand_r": -0.7,
              "thigh_l": -0.2, "shin_l": -0.3, "foot_l": -0.2, "thigh_r": -0.2, "shin_r": -0.3, "foot_r": -0.2},
    # Facing east the figure's left side is toward the viewer.
    "east": {"torso": 0, "pelvis": 0, "head": 2, "neck": 1,
             "uarm_l": 1.0, "farm_l": 1.1, "hand_l": 1.2, "uarm_r": -1.0, "farm_r": -1.1, "hand_r": -1.2,
             "thigh_l": 0.4, "shin_l": 0.5, "foot_l": 0.6, "thigh_r": -0.4, "shin_r": -0.5, "foot_r": -0.6},
}

# Part widths in art px (start, end), the plain body.
WIDTH = {
    "uarm": (5.2, 4.6), "farm": (4.6, 4.0), "thigh": (7.2, 6.0), "shin": (5.4, 4.4),
}


# --- painting -------------------------------------------------------------------

class Canvas:
    def __init__(self):
        self.img = Image.new("RGBA", (CELL * S, CELL * S), (0, 0, 0, 0))

    @staticmethod
    def mask():
        return Image.new("L", (CELL * S, CELL * S), 0)

    def fill(self, m, ramp, band=2.2, light_band=1.4):
        """Fill mask m with ramp's base, a shaded band on its right and lower
        edges and a lit band on its left and upper edges (lit from the upper
        left)."""
        k = max(1, int(band * S))
        kl = max(1, int(light_band * S))
        right = ImageChops.subtract(m, ImageChops.offset(m, -k, 0))
        below = ImageChops.subtract(m, ImageChops.offset(m, 0, -k))
        left = ImageChops.subtract(m, ImageChops.offset(m, kl, 0))
        top = ImageChops.subtract(m, ImageChops.offset(m, 0, kl))
        shade = ImageChops.lighter(right, below)
        light = ImageChops.subtract(ImageChops.lighter(left, top), shade)
        for col, mm in ((ramp[1], m), (ramp[0], light), (ramp[2], shade)):
            self.img.paste(Image.new("RGBA", self.img.size, col + (255,)), (0, 0), mm)

    def dot(self, x, y, col, w=1.0, h=1.0):
        ImageDraw.Draw(self.img).rectangle((x * S, y * S, (x + w) * S - 1, (y + h) * S - 1), fill=col + (255,))


def ellipse(m, cx, cy, rx, ry):
    ImageDraw.Draw(m).ellipse(((cx - rx) * S, (cy - ry) * S, (cx + rx) * S, (cy + ry) * S), fill=255)


def poly(m, pts):
    ImageDraw.Draw(m).polygon([(x * S, y * S) for x, y in pts], fill=255)


def limb(m, a, b, w0, w1=None):
    """A tapered limb a→b, width w0 at a and w1 at b, round ends."""
    w1 = w0 if w1 is None else w1
    (x0, y0), (x1, y1) = a, b
    dx, dy = x1 - x0, y1 - y0
    L = math.hypot(dx, dy) or 1.0
    nx, ny = -dy / L, dx / L
    poly(m, [(x0 + nx * w0 / 2, y0 + ny * w0 / 2), (x1 + nx * w1 / 2, y1 + ny * w1 / 2),
             (x1 - nx * w1 / 2, y1 - ny * w1 / 2), (x0 - nx * w0 / 2, y0 - ny * w0 / 2)])
    ellipse(m, x0, y0, w0 / 2, w0 / 2)
    ellipse(m, x1, y1, w1 / 2, w1 / 2)


def hull(points):
    """The convex hull of points (monotone chain), anticlockwise."""
    pts = sorted(set(points))
    if len(pts) < 3:
        return pts

    def cross(o, a, b):
        return (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0])

    lower, upper = [], []
    for p in pts:
        while len(lower) >= 2 and cross(lower[-2], lower[-1], p) <= 0:
            lower.pop()
        lower.append(p)
    for p in reversed(pts):
        while len(upper) >= 2 and cross(upper[-2], upper[-1], p) <= 0:
            upper.pop()
        upper.append(p)
    return lower[:-1] + upper[:-1]


def grow(m, px):
    """The mask grown by px art px (a max filter)."""
    from PIL import ImageFilter
    k = int(px * S) * 2 + 1
    return m.filter(ImageFilter.MaxFilter(k)) if k > 1 else m


# --- body part shapes -------------------------------------------------------------

def part_shape(pose, part, inflate=0.0):
    """The silhouette of one body part in pose, grown by inflate art px (the
    thickness of a garment over it)."""
    j = pose.j
    m = Canvas.mask()
    f = pose.facing
    side = part[-1] if part[-2:] in ("_l", "_r") else ""
    key = part[:-2] if side else part
    cv = curved(pose)
    if key == "torso":
        sw = (9.6 if f != "east" else 7.4) + inflate        # half shoulder width
        ww = (8.2 if f != "east" else 7.0) + inflate        # half waist width
        if cv:
            sw -= 1.5 if f != "east" else 0.5
            ww -= 2.4 if f != "east" else 0.8
        c, p = j["chest"], j["pelvis"]
        if cv and f != "east":
            # A waist above the pelvis, flaring out to the hips: the hanging
            # arms cover the hip line itself, so the curve shows in the gap
            # between the arm and the body.
            # The ribcage keeps its width down to rib_y, then the sides notch
            # in to the waist just above the waistband.
            rib_y, wy = c[1] + 6, p[1] - 4
            rib = sw - 0.6
            waist = ww - 0.6
            hip = ww + 2.0
            poly(m, [(c[0] - sw, c[1] - 1 - inflate * 0.5), (c[0] + sw, c[1] - 1 - inflate * 0.5),
                     (c[0] + rib, rib_y), (p[0] + waist, wy), (p[0] + hip, p[1] + inflate * 0.3),
                     (p[0] - hip, p[1] + inflate * 0.3), (p[0] - waist, wy), (c[0] - rib, rib_y)])
        else:
            poly(m, [(c[0] - sw, c[1] - 1 - inflate * 0.5), (c[0] + sw, c[1] - 1 - inflate * 0.5),
                     (p[0] + ww, p[1] + inflate * 0.3), (p[0] - ww, p[1] + inflate * 0.3)])
        if f == "east":
            ellipse(m, c[0] - 0.4, c[1] + 1.5, sw + 0.6, 3.6 + inflate * 0.5)
        else:
            for s in (-1, 1):
                ellipse(m, c[0] + s * (sw - 1.2), c[1] + 1.2, 3.0 + inflate * 0.5, 3.0 + inflate * 0.5)
        if cv:
            m = ImageChops.lighter(m, bust_shape(pose, inflate))
    elif key == "pelvis":
        p = j["pelvis"]
        hw = (8.0 if f != "east" else 6.6) + inflate
        if cv:
            hw += 2.6 if f != "east" else 0.5
        poly(m, [(p[0] - hw, p[1] - 3), (p[0] + hw, p[1] - 3), (p[0] + hw - 0.6, p[1] + 4 + inflate * 0.5),
                 (p[0] - hw + 0.6, p[1] + 4 + inflate * 0.5)])
    elif key == "neck":
        n, c = j["neck"], j["chest"]
        limb(m, n, (c[0], c[1] - 1), 5.2 + inflate, 5.6 + inflate)
    elif key == "head":
        h = j["head"]
        rx, ry = (9.4, 10.0) if f != "east" else (8.8, 10.0)
        ellipse(m, h[0], h[1], rx + inflate, ry + inflate)
        if f == "east":
            ellipse(m, h[0] + 8.4, h[1] + 2.6, 1.8, 2.0)     # the nose
    elif key == "uarm":
        w0, w1 = (w * (0.88 if cv else 1.0) for w in WIDTH["uarm"])
        limb(m, j["sh_" + side], j["el_" + side], w0 + inflate * 2, w1 + inflate * 2)
    elif key == "farm":
        w0, w1 = (w * (0.88 if cv else 1.0) for w in WIDTH["farm"])
        limb(m, j["el_" + side], j["ha_" + side], w0 + inflate * 2, w1 + inflate * 2)
    elif key == "hand":
        h = j["ha_" + side]
        hr = 0.9 if cv else 1.0
        ellipse(m, h[0], h[1] + 0.6, 2.4 * hr + inflate, 2.6 * hr + inflate)
    elif key == "thigh":
        w0, w1 = WIDTH["thigh"]
        if cv:
            w0 += 2.4 if f != "east" else 0.6
        limb(m, j["hip_" + side], j["kn_" + side], w0 + inflate * 2, w1 + inflate * 2)
    elif key == "shin":
        w0, w1 = WIDTH["shin"]
        limb(m, j["kn_" + side], j["an_" + side], w0 + inflate * 2, w1 + inflate * 2)
    elif key == "foot":
        a = j["an_" + side]
        if f == "east":
            ellipse(m, a[0] + 2.0, a[1] + 1.6, 3.8 + inflate, 2.2 + inflate)
        else:
            ellipse(m, a[0], a[1] + 1.4, 3.2 + inflate, 2.4 + inflate)
    return m


def bust_shape(pose, inflate=0.0):
    """The curved figure's bust, an empty mask for the straight figure. It is
    part of the torso's silhouette (part_shape), and the layers fill it again
    over the torso (layers.dressed) so its lower edge takes the shaded band
    and reads as a fold, with no outline between it and the torso. Facing
    north it is hidden by the back."""
    m = Canvas.mask()
    if not curved(pose) or pose.facing == "north":
        return m
    c = pose.j["chest"]
    if pose.facing == "east":
        # Forward of the chest (the torso's front edge is about c + 7): a
        # slope from the upper chest down to the fullest point, then a
        # rounded underside, so the contour has no step.
        poly(m, [(c[0] + 4.0, c[1] + 0.5 - inflate), (c[0] + 7.3 + inflate * 0.6, c[1] + 2.0),
                 (c[0] + 8.7 + inflate, c[1] + 5.5), (c[0] + 4.0, c[1] + 7.5)])
        ellipse(m, c[0] + 6.2, c[1] + 5.8, 2.6 + inflate, 2.4 + inflate)
    else:
        for s in (-1, 1):
            ellipse(m, c[0] + s * 3.2, c[1] + 5.8, 3.6 + inflate, 3.0 + inflate)
    return m


PARTS = ["torso", "pelvis", "neck", "head", "uarm_l", "farm_l", "hand_l", "uarm_r", "farm_r", "hand_r",
         "thigh_l", "shin_l", "foot_l", "thigh_r", "shin_r", "foot_r"]


def depth(pose, part):
    return pose.depth.get(part, BASE_DEPTH[pose.facing][part])


def shape(pose, part, inflate):
    """part_shape, cached on the pose (every layer of a frame asks for the
    same silhouettes). The cache lives and dies with the pose, so a new pose
    never sees another's masks."""
    key = (part, inflate)
    if key not in pose.masks:
        pose.masks[key] = part_shape(pose, part, inflate)
    return pose.masks[key]


def nearer_cover(pose, part, pad=0.6):
    """Everything nearer the viewer than part, as one mask: each nearer part
    as thick as the thickest garment over it (1 art px) plus pad, so a cut
    leaves room for the nearer part's own outline."""
    key = ("cover:" + part, pad)
    if key in pose.masks:
        return pose.masks[key]
    d = depth(pose, part)
    m = Canvas.mask()
    for other in PARTS:
        if other != part and depth(pose, other) > d:
            m = ImageChops.lighter(m, shape(pose, other, 1.0 + pad))
    pose.masks[key] = m
    return m


def forget(pose):
    """Drop a pose's cached masks (a full-size mask is 1 MB; a pose kept for
    later, like the packer's cell list, should not hold them)."""
    pose.masks.clear()


def finish(big, palette, lit_outline=None):
    """Shrink by area averaging, snap to palette, outline. The outline is
    the fixed black on shadowed edges and lit_outline (a swappable dark of the
    layer's own ramp) on the lit upper and left edges."""
    small = big.resize((CELL, CELL), Image.BOX)
    px = small.load()
    for y in range(CELL):
        for x in range(CELL):
            # resize() of an RGBA image averages premultiplied and returns
            # straight alpha, so r, g, b are already the covered colour.
            r, g, b, a = px[x, y]
            if a < 110:
                px[x, y] = (0, 0, 0, 0)
                continue
            best = min(palette, key=lambda c: (c[0] - r) ** 2 + (c[1] - g) ** 2 + (c[2] - b) ** 2)
            px[x, y] = best + (255,)
    despeckle(px)
    out = small.copy()
    po = out.load()

    def opaque(x, y):
        return 0 <= x < CELL and 0 <= y < CELL and px[x, y][3]

    for y in range(CELL):
        for x in range(CELL):
            if px[x, y][3]:
                continue
            right, below, left, above = opaque(x + 1, y), opaque(x, y + 1), opaque(x - 1, y), opaque(x, y - 1)
            if not (right or below or left or above):
                continue
            if lit_outline and (right or below) and not (left or above):
                po[x, y] = lit_outline + (255,)
            else:
                po[x, y] = OUTLINE + (255,)
    return out


def despeckle(px):
    """A pixel whose colour none of its eight neighbours shares is snap noise;
    it takes the colour most of its opaque neighbours have."""
    changed = []
    for y in range(1, CELL - 1):
        for x in range(1, CELL - 1):
            c = px[x, y]
            if not c[3]:
                continue
            around = [px[x + dx, y + dy] for dx in (-1, 0, 1) for dy in (-1, 0, 1) if dx or dy]
            if c in around:
                continue
            solid = [a for a in around if a[3]]
            if len(solid) >= 5:
                changed.append((x, y, max(set(solid), key=solid.count)))
    for x, y, c in changed:
        px[x, y] = c
