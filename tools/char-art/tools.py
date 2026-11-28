"""Tools held in the work poses (LLM-966): the axe, the smith's hammer, the
scythe and the mug, drawn from the pose's hands so they follow the swing.

A pose names its tool in pose.extra["tool"]; pose.extra["tool_behind"] puts
it under the character (the raised axe seen from behind). Drawn the rig's
way (painted large, shrunk, snapped, outlined) in plain wood and iron
colours; as prop sheets these become the palette-swap tool ramps.
"""
import math

from PIL import ImageDraw

import rig as R

WOOD = [R.hexrgb("b07c48"), R.hexrgb("8a5a34"), R.hexrgb("5c3a20")]
IRON = [R.hexrgb("d8dce2"), R.hexrgb("9aa0aa"), R.hexrgb("5e6470")]
PEWTER = [R.hexrgb("c8c4b8"), R.hexrgb("9a968a"), R.hexrgb("66625a")]
PALETTE = WOOD + IRON + PEWTER + [R.OUTLINE]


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
    m = R.Canvas.mask(); R.poly(m, head); c.fill(m, IRON, 0.8, 0.5)


def hammer(c, pose):
    j = pose.j
    hand = j["ha_l"]
    dx, dy = unit(j["el_l"], hand)
    end = (hand[0] + dx * 10, hand[1] + dy * 10)
    m = R.Canvas.mask(); R.limb(m, (hand[0] - dx * 1.5, hand[1] - dy * 1.5), end, 1.8); c.fill(m, WOOD, 0.5, 0.3)
    nx, ny = -dy, dx
    m = R.Canvas.mask(); R.limb(m, (end[0] - nx * 3.0, end[1] - ny * 3.0), (end[0] + nx * 3.6, end[1] + ny * 3.6), 4.0)
    c.fill(m, IRON, 0.8, 0.5)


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
    c.fill(m, IRON, 0.6, 0.4)


def mug(c, pose):
    hand = pose.j["ha_l"] if pose.facing == "east" else pose.j["ha_r"]
    m = R.Canvas.mask()
    ImageDraw.Draw(m).rectangle(((hand[0] - 2.4) * R.S, (hand[1] - 5.6) * R.S, (hand[0] + 2.6) * R.S, (hand[1] + 0.8) * R.S), fill=255)
    c.fill(m, PEWTER, 1.0, 0.8)
    m = R.Canvas.mask(); R.ellipse(m, hand[0] + 0.1, hand[1] - 5.6, 2.5, 0.9); c.fill(m, [PEWTER[0]] * 3, 0.1, 0.1)


DRAW = {"axe": axe, "hammer": hammer, "scythe": scythe, "mug": mug}


def layer(pose):
    """The tool layer for pose, or None."""
    kind = pose.extra.get("tool")
    if not kind:
        return None
    c = R.Canvas()
    DRAW[kind](c, pose)
    return R.finish(c.img, PALETTE, None)
