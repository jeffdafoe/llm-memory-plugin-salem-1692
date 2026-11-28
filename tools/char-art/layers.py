"""Layers of the character rig (LLM-966): the body and each wardrobe piece,
drawn from a pose. Each layer paints its parts nearest-last, every part cut
where a nearer body part covers it (rig.nearer_cover), in its slot's
placeholder ramp, then rig.finish shrinks, snaps and outlines it.

The stacking order (who covers whom) is the wardrobe's, not this file's:
body, stockings, shoes, breeches, shirt, waistcoat, hair — as the old rig's
numbered layer folders.
"""
from PIL import ImageChops

import face as F
import rig as R

# The face style (face.py); the review picks one.
FACE = "a"


def dressed(c, pose, parts, slot, inflate, band=2.2, light=1.2, clip=None):
    """Paint parts of pose (nearest last) as one garment in slot's ramp, each
    grown by inflate and cut by nearer parts. clip, if given, is a mask the
    garment is limited to (a waistcoat stops at the waist)."""
    ramp = R.ramp3(slot)
    for part in sorted(parts, key=lambda p: R.depth(pose, p)):
        m = R.shape(pose, part, inflate)
        m = ImageChops.subtract(m, R.nearer_cover(pose, part))
        if clip is not None:
            m = ImageChops.multiply(m, clip)
        c.fill(m, ramp, band, light)
        if part == "torso" and R.curved(pose):
            # The bust filled again over the torso: a shaded band on its lower
            # edge models it, with no lit band (a lit top edge reads as a
            # shelf) and no outline (rig.bust_shape).
            b = ImageChops.subtract(R.bust_shape(pose, inflate), R.nearer_cover(pose, part))
            if clip is not None:
                b = ImageChops.multiply(b, clip)
            c.fill(b, ramp, 1.0, 0.01)


def body(pose):
    c = R.Canvas()
    dressed(c, pose, R.PARTS, "skin", 0.0, 1.6, 1.0)
    img = R.finish(c.img, R.SLOTS["skin"] + [R.OUTLINE], R.darkest("skin"))
    return F.stamp(img, pose, FACE)


def hair_collar(pose):
    """Collar-length hair: a cap over the crown, falling to the jaw at the
    sides and to the nape at the back."""
    c = R.Canvas()
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.6, 10.4, 8.4)
        for k in (-1, 1):
            R.poly(m, [(h[0] + k * 10.4, h[1] - 2), (h[0] + k * 6.5, h[1] - 4), (h[0] + k * 7.6, h[1] + 6), (h[0] + k * 10.2, h[1] + 6.5)])
        face = R.Canvas.mask(); R.ellipse(face, h[0], h[1] + 3.0, 7.8, 8.0)
        m = ImageChops.subtract(m, face)
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.5, 10.4, 10.6)
        R.poly(m, [(h[0] - 10.2, h[1]), (h[0] + 10.2, h[1]), (h[0] + 9.4, h[1] + 8.5), (h[0] - 9.4, h[1] + 8.5)])
    else:
        R.ellipse(m, h[0] - 1.2, h[1] - 2.4, 9.6, 8.6)
        R.poly(m, [(h[0] - 10.2, h[1] - 2), (h[0] + 1, h[1] - 4), (h[0] + 0.5, h[1] + 8.6), (h[0] - 8.6, h[1] + 8.8)])
        face = R.Canvas.mask(); R.ellipse(face, h[0] + 4.6, h[1] + 3.6, 5.4, 7.0)
        m = ImageChops.subtract(m, face)
    c.fill(m, R.ramp3("hair"), 2.4, 1.6)
    return R.finish(c.img, R.SLOTS["hair"] + [R.OUTLINE], R.darkest("hair"))


def shirt(pose):
    c = R.Canvas()
    dressed(c, pose, ["torso", "uarm_l", "farm_l", "uarm_r", "farm_r"], "c4", 0.5, 2.4, 1.0)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def waistcoat(pose):
    c = R.Canvas()
    j = pose.j
    # Down to just below the waist.
    clip = R.Canvas.mask()
    R.poly(clip, [(0, 0), (R.CELL, 0), (R.CELL, j["pelvis"][1] + 1.5), (0, j["pelvis"][1] + 1.5)])
    dressed(c, pose, ["torso"], "c3", 1.0, 2.8, 1.2, clip=clip)
    if pose.facing == "south":
        ch = j["chest"]
        # The open neck: the shirt shows in a V; buttons down the front.
        v = R.Canvas.mask(); R.poly(v, [(ch[0] - 3.6, ch[1] - 1.5), (ch[0] + 3.6, ch[1] - 1.5), (ch[0], ch[1] + 6)])
        c.img.paste((0, 0, 0, 0), (0, 0), v)
        # Buttons only where the waistcoat is painted: not past the hem, not
        # over a nearer hand.
        buttons = R.Canvas.mask()
        for i in range(4):
            R.poly(buttons, [(ch[0] - 0.5, ch[1] + 7 + i * 4), (ch[0] + 0.5, ch[1] + 7 + i * 4),
                             (ch[0] + 0.5, ch[1] + 8 + i * 4), (ch[0] - 0.5, ch[1] + 8 + i * 4)])
        buttons = ImageChops.multiply(buttons, c.img.getchannel("A"))
        c.img.paste(R.darkest("c3") + (255,), (0, 0), buttons)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def breeches(pose):
    c = R.Canvas()
    # The thighs, ending just below the knee.
    dressed(c, pose, ["pelvis", "thigh_l", "thigh_r"], "c3", 0.7, 2.2, 1.2)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def stockings(pose):
    c = R.Canvas()
    dressed(c, pose, ["shin_l", "shin_r"], "c3", 0.3, 1.6, 1.0)
    return R.finish(c.img, R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c3"))


def shoes(pose):
    c = R.Canvas()
    dressed(c, pose, ["foot_l", "foot_r"], "c4", 0.5, 1.2, 0.8)
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


# Wardrobe order, bottom to top.
ORDER = [("body", body), ("stockings", stockings), ("shoes", shoes), ("breeches", breeches),
         ("shirt", shirt), ("waistcoat", waistcoat), ("hair", hair_collar)]
