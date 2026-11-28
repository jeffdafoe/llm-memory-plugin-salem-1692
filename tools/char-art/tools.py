"""Tools held in the work poses (LLM-966): the axe, the smith's hammer, the
scythe and the mug, drawn from the pose's hands so they follow the swing.

A pose names its tool in pose.extra["tool"]; pose.extra["tool_behind"] puts
it under the character (the raised axe seen from behind). Drawn the rig's
way (painted large, shrunk, snapped, outlined) in the palette-swap tool
placeholder ramps (farmer_palettes.gd BASE tool_metal / tool_wood), so each
tool's prop sheet is recoloured by the ramps in RAMPS.

Each draw function also returns the tool's working point in art px: the axe
and hammer heads, the scythe's blade tip, the mug's rim. The rig table
carries it as data (pack.py), for the client to aim a swing with.
"""
import math

from PIL import ImageDraw

import rig as R

WOOD = R.ramp3("tool_wood")
METAL = R.ramp3("tool_metal")
PALETTE = R.SLOTS["tool_wood"] + R.SLOTS["tool_metal"] + [R.OUTLINE]

# The ramps each tool's prop sheet is shown in (index into the family in
# farmer_palettes.gd RAMPS): iron and pewter greys, a mid wood.
RAMPS = {
    "axe": {"tool_metal": 1, "tool_wood": 1},
    "hammer": {"tool_metal": 1, "tool_wood": 1},
    "scythe": {"tool_metal": 1, "tool_wood": 1},
    "mug": {"tool_metal": 3},
}


def unit(a, b):
    dx, dy = b[0] - a[0], b[1] - a[1]
    L = math.hypot(dx, dy) or 1.0
    return dx / L, dy / L


def grip_dir(pose):
    """The direction the held tool points: along the forearms (elbow to
    hand), averaged over both arms when both hold it."""
    j = pose.j
    ds = [unit(j["el_" + s], j["ha_" + s]) for s in ("l", "r")]
    x, y = sum(d[0] for d in ds), sum(d[1] for d in ds)
    L = math.hypot(x, y) or 1.0
    return x / L, y / L


def axe(c, pose):
    j = pose.j
    hand = ((j["ha_l"][0] + j["ha_r"][0]) / 2, (j["ha_l"][1] + j["ha_r"][1]) / 2)
    dx, dy = grip_dir(pose)
    butt = (hand[0] - dx * 3, hand[1] - dy * 3)
    # Long enough that the raised head clears the hair (designer round 4).
    end = (hand[0] + dx * 14.5, hand[1] + dy * 14.5)
    m = R.Canvas.mask(); R.limb(m, butt, end, 1.8); c.fill(m, WOOD, 0.6, 0.4)
    # The head: a wedge across the end of the haft, the edge leading.
    nx, ny = -dy, dx
    head = [(end[0] - dx * 1.0 - nx * 1.0, end[1] - dy * 1.0 - ny * 1.0),
            (end[0] + dx * 1.5 - nx * 1.0, end[1] + dy * 1.5 - ny * 1.0),
            (end[0] + dx * 2.6 + nx * 4.5, end[1] + dy * 2.6 + ny * 4.5),
            (end[0] - dx * 2.2 + nx * 4.5, end[1] - dy * 2.2 + ny * 4.5)]
    m = R.Canvas.mask(); R.poly(m, head); c.fill(m, METAL, 0.8, 0.5)
    # The middle of the cutting edge.
    return (end[0] + dx * 0.2 + nx * 4.5, end[1] + dy * 0.2 + ny * 4.5)


def hammer(c, pose):
    j = pose.j
    hand = j["ha_l"]
    dx, dy = unit(j["el_l"], hand)
    end = (hand[0] + dx * 10, hand[1] + dy * 10)
    m = R.Canvas.mask(); R.limb(m, (hand[0] - dx * 1.5, hand[1] - dy * 1.5), end, 1.8); c.fill(m, WOOD, 0.5, 0.3)
    nx, ny = -dy, dx
    m = R.Canvas.mask(); R.limb(m, (end[0] - nx * 3.0, end[1] - ny * 3.0), (end[0] + nx * 3.6, end[1] + ny * 3.6), 4.0)
    c.fill(m, METAL, 0.8, 0.5)
    # The striking face.
    return (end[0] + nx * 3.6, end[1] + ny * 3.6)


def scythe(c, pose):
    """The snath runs through both hands (upper to lower) and on to the
    heel; the blade curves out from the heel toward the swing."""
    j = pose.j
    a, b = sorted((j["ha_l"], j["ha_r"]), key=lambda p: p[1])
    dx, dy = unit(a, b)
    top = (a[0] - dx * 5, a[1] - dy * 5)
    heel = (b[0] + dx * 9, b[1] + dy * 9)
    m = R.Canvas.mask(); R.limb(m, top, heel, 1.6); c.fill(m, WOOD, 0.5, 0.3)
    sweep = pose.extra.get("blade", 1.0)      # +1 = blade toward +x
    pts = []
    for i in range(9):
        t = i / 8
        pts.append((heel[0] + sweep * 15 * t, heel[1] - 1.5 * math.sin(math.pi * t) + 1.5 * t))
    m = R.Canvas.mask()
    for p0, p1 in zip(pts, pts[1:]):
        R.limb(m, p0, p1, 2.8 * (1 - 0.45 * (pts.index(p0) / 8)))
    c.fill(m, METAL, 0.6, 0.4)
    return pts[-1]


def mug(c, pose):
    hand = pose.j["ha_l"] if pose.facing == "east" else pose.j["ha_r"]
    m = R.Canvas.mask()
    ImageDraw.Draw(m).rectangle(((hand[0] - 2.4) * R.S, (hand[1] - 5.6) * R.S, (hand[0] + 2.6) * R.S, (hand[1] + 0.8) * R.S), fill=255)
    c.fill(m, METAL, 1.0, 0.8)
    m = R.Canvas.mask(); R.ellipse(m, hand[0] + 0.1, hand[1] - 5.6, 2.5, 0.9); c.fill(m, [METAL[0]] * 3, 0.1, 0.1)
    return (hand[0] + 0.1, hand[1] - 5.6)


DRAW = {"axe": axe, "hammer": hammer, "scythe": scythe, "mug": mug}


def draw(pose):
    """(the tool layer, its working point) for pose, or (None, None)."""
    kind = pose.extra.get("tool")
    if not kind:
        return None, None
    c = R.Canvas()
    point = DRAW[kind](c, pose)
    return R.finish(c.img, PALETTE, None), point


def layer(pose):
    """The tool layer for pose, or None."""
    return draw(pose)[0]
