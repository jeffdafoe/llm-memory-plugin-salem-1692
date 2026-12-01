"""Hair styles of the character rig (LLM-966). Each style is one layer in the
hair slot (layers.ORDER: hair_<style>, the plain "hair" being the collar
length one in layers.py), painted in the hair ramp from the pose's head.

A style is a mask per facing built round the head joint h (the head is an
ellipse 9.4 x 10 about h facing south and north, 8.8 x 10 facing east with
the face toward +x), minus the face. Hair that falls behind the shoulders
(long and loose) is cut by the body where the body is nearer: facing south
and east the torso and arms are in front of it; facing north it lies over
the back.
"""
import math

from PIL import ImageChops

import rig as R


def _face_south(h, top=3.0, rx=7.8, ry=8.0):
    m = R.Canvas.mask()
    R.ellipse(m, h[0], h[1] + top, rx, ry)
    return m


def _face_east(h, top=3.6, rx=5.4, ry=7.0):
    m = R.Canvas.mask()
    R.ellipse(m, h[0] + 4.6, h[1] + top, rx, ry)
    return m


def _tufts(m, cx, cy, rx, ry, a0, a1, n, r):
    """Small round tufts along an elliptical arc (angles in degrees, 0 =
    +x, 90 = down), so a full style has a broken, bushy edge."""
    for i in range(n):
        t = math.radians(a0 + (a1 - a0) * i / max(1, n - 1))
        R.ellipse(m, cx + rx * math.cos(t), cy + ry * math.sin(t), r, r)


def _behind_body(pose, m):
    """m cut where the torso, neck or arms are in front of it (the facings
    where loose hair falls behind the shoulders)."""
    cover = R.Canvas.mask()
    for part in ("torso", "neck", "uarm_l", "farm_l", "hand_l", "uarm_r", "farm_r", "hand_r"):
        cover = ImageChops.lighter(cover, R.shape(pose, part, 1.6))
    return ImageChops.subtract(m, cover)


def cropped(pose):
    """Cropped close to the skull with a flat top: a short man's cut."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 3.2, 10.0, 7.4)
        m = ImageChops.subtract(m, _face_south(h, 2.4, 8.4, 8.6))
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.8, 10.0, 9.8)
        R.poly(m, [(h[0] - 9.8, h[1]), (h[0] + 9.8, h[1]), (h[0] + 8.6, h[1] + 5.5), (h[0] - 8.6, h[1] + 5.5)])
    else:
        R.ellipse(m, h[0] - 1.0, h[1] - 2.8, 9.4, 7.8)
        R.poly(m, [(h[0] - 9.6, h[1] - 2), (h[0] - 1, h[1] - 4), (h[0] - 1.5, h[1] + 4.5), (h[0] - 8.6, h[1] + 5.5)])
        m = ImageChops.subtract(m, _face_east(h, 3.0, 5.8, 7.4))
    # The flat top: nothing above a level line across the crown.
    flat = R.Canvas.mask()
    R.poly(flat, [(0, 0), (R.CELL, 0), (R.CELL, h[1] - 10.2), (0, h[1] - 10.2)])
    return ImageChops.subtract(m, flat)


def bushy(pose):
    """Thick, full hair standing out round the head, a broken tufted edge."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 3.0, 11.8, 9.6)
        _tufts(m, h[0], h[1] - 3.0, 11.6, 9.6, 160, 380, 9, 2.0)
        for k in (-1, 1):
            R.poly(m, [(h[0] + k * 12.0, h[1] - 2), (h[0] + k * 6.8, h[1] - 4), (h[0] + k * 7.6, h[1] + 5.5),
                       (h[0] + k * 11.4, h[1] + 6.0)])
        m = ImageChops.subtract(m, _face_south(h, 3.4, 7.6, 7.8))
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.6, 12.0, 11.6)
        _tufts(m, h[0], h[1] - 0.6, 11.8, 11.4, 150, 390, 10, 2.0)
        R.poly(m, [(h[0] - 11.6, h[1]), (h[0] + 11.6, h[1]), (h[0] + 10.6, h[1] + 9.0), (h[0] - 10.6, h[1] + 9.0)])
    else:
        R.ellipse(m, h[0] - 1.8, h[1] - 2.6, 11.2, 9.6)
        _tufts(m, h[0] - 1.8, h[1] - 2.6, 11.0, 9.4, 120, 330, 9, 2.0)
        R.poly(m, [(h[0] - 12.0, h[1] - 2), (h[0] + 1, h[1] - 4), (h[0] + 0.5, h[1] + 8.0), (h[0] - 10.6, h[1] + 9.0)])
        m = ImageChops.subtract(m, _face_east(h, 3.8, 5.2, 6.8))
    return m


def bound(pose):
    """Drawn smoothly back from a centre parting and bound in a knot at the
    nape: a woman's hair worn up."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.8, 10.2, 8.2)
        for k in (-1, 1):
            R.poly(m, [(h[0] + k * 10.2, h[1] - 2), (h[0] + k * 6.6, h[1] - 3), (h[0] + k * 7.4, h[1] + 3.5),
                       (h[0] + k * 9.6, h[1] + 3.5)])
        m = ImageChops.subtract(m, _face_south(h, 2.8, 7.8, 8.0))
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.8, 10.2, 10.2)
        # The knot at the nape, inside the hair's outline: ringed in the
        # shade colour and painted again over the hair, so it reads as a
        # separate coil.
        knot, ring = R.Canvas.mask(), R.Canvas.mask()
        R.ellipse(ring, h[0], h[1] + 5.4, 5.2, 4.2)
        R.ellipse(knot, h[0], h[1] + 5.4, 4.0, 3.0)
        return [m, ("dark", ImageChops.subtract(ring, knot)), knot]
    else:
        R.ellipse(m, h[0] - 1.0, h[1] - 2.4, 9.4, 8.4)
        R.poly(m, [(h[0] - 9.8, h[1] - 2), (h[0] + 1, h[1] - 4), (h[0] + 0.5, h[1] + 5.0), (h[0] - 8.4, h[1] + 5.5)])
        R.ellipse(m, h[0] - 9.0, h[1] + 4.4, 4.0, 3.8)      # the knot
        m = ImageChops.subtract(m, _face_east(h, 3.4, 5.6, 7.0))
    return m


def bob(pose, fringe=False):
    """Straight, cut level at the chin all round; with fringe, cut straight
    across the brow too."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.6, 10.8, 8.8)
        # The ends cut on a slant, a pixel longer at the outside, so the
        # chin-length edge is not one level line (a helmet).
        R.poly(m, [(h[0] - 11.0, h[1] - 2), (h[0] + 11.0, h[1] - 2), (h[0] + 10.8, h[1] + 9.4), (h[0] + 8.0, h[1] + 8.0),
                   (h[0] - 8.0, h[1] + 8.0), (h[0] - 10.8, h[1] + 9.4)])
        face = _face_south(h, 4.8 if fringe else 3.2, 7.4, 6.6 if fringe else 7.8)
        if fringe:
            # The fringe's straight edge across the brow.
            R.poly(face, [(h[0] - 7.4, h[1] - 0.6), (h[0] + 7.4, h[1] - 0.6), (h[0] + 7.4, h[1] + 5), (h[0] - 7.4, h[1] + 5)])
        m = ImageChops.subtract(m, face)
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.4, 10.8, 10.6)
        R.poly(m, [(h[0] - 10.8, h[1]), (h[0] + 10.8, h[1]), (h[0] + 10.6, h[1] + 9.6), (h[0] + 4.0, h[1] + 8.4),
                   (h[0] - 4.0, h[1] + 8.4), (h[0] - 10.6, h[1] + 9.6)])
    else:
        R.ellipse(m, h[0] - 0.8, h[1] - 2.4, 10.0, 8.8)
        R.poly(m, [(h[0] - 10.6, h[1] - 2), (h[0] + 2.4, h[1] - 4), (h[0] + 2.0, h[1] + 8.0), (h[0] - 4.0, h[1] + 8.4),
                   (h[0] - 10.4, h[1] + 9.6)])
        m = ImageChops.subtract(m, _face_east(h, 4.6 if fringe else 3.6, 5.4, 6.2 if fringe else 7.0))
    return m


def bob_fringe(pose):
    return bob(pose, fringe=True)


def long(pose):
    """Long and loose, falling past the shoulders with a wavy edge: in front
    of the shoulders beside the face, behind them below that."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.8, 10.6, 8.6)
        front = R.Canvas.mask()
        for k in (-1, 1):
            R.poly(front, [(h[0] + k * 10.8, h[1] - 2), (h[0] + k * 6.8, h[1] - 3), (h[0] + k * 7.6, h[1] + 9),
                           (h[0] + k * 11.2, h[1] + 10)])
        back = R.Canvas.mask()
        R.poly(back, [(h[0] - 11.4, h[1] + 4), (h[0] + 11.4, h[1] + 4), (h[0] + 11.0, h[1] + 22), (h[0] - 11.0, h[1] + 22)])
        _tufts(back, h[0], h[1] + 21.0, 10.0, 1.0, 180, 360, 6, 1.6)
        m = ImageChops.lighter(ImageChops.lighter(m, front), _behind_body(pose, back))
        m = ImageChops.subtract(m, _face_south(h, 3.0, 7.6, 8.0))
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.6, 10.8, 10.6)
        R.poly(m, [(h[0] - 10.8, h[1]), (h[0] + 10.8, h[1]), (h[0] + 10.6, h[1] + 21), (h[0] - 10.6, h[1] + 21)])
        _tufts(m, h[0], h[1] + 21.0, 9.8, 1.0, 0, 180, 6, 1.6)
        # Two dark strands falling down the back part the hair into locks.
        strands = R.Canvas.mask()
        for k in (-1, 1):
            R.poly(strands, [(h[0] + k * 3.2, h[1] + 3), (h[0] + k * 4.0, h[1] + 3), (h[0] + k * 4.6, h[1] + 20),
                             (h[0] + k * 3.8, h[1] + 20)])
        return [m, ("dark", ImageChops.multiply(strands, m))]
    else:
        R.ellipse(m, h[0] - 1.0, h[1] - 2.4, 9.8, 8.6)
        R.poly(m, [(h[0] - 10.4, h[1] - 2), (h[0] + 1.6, h[1] - 4), (h[0] + 0.6, h[1] + 8.0), (h[0] - 9.0, h[1] + 9.0)])
        back = R.Canvas.mask()
        R.poly(back, [(h[0] - 10.4, h[1] + 2), (h[0] - 2.0, h[1] + 2), (h[0] - 3.4, h[1] + 21), (h[0] - 10.8, h[1] + 21)])
        _tufts(back, h[0] - 7.0, h[1] + 20.6, 3.6, 0.6, 0, 180, 3, 1.6)
        # Facing east the hair lies down the back; only the near arm is in
        # front of it.
        cover = R.Canvas.mask()
        for part in ("uarm_l", "farm_l", "hand_l"):
            cover = ImageChops.lighter(cover, R.shape(pose, part, 1.6))
        m = ImageChops.lighter(m, ImageChops.subtract(back, cover))
        m = ImageChops.subtract(m, _face_east(h, 3.6, 5.4, 7.0))
    return m


def balding(pose):
    """Bald on top, with a fringe of hair left round the sides and the back
    of the head at ear level: an older man's hair."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "south":
        # Only the sides show from the front: a patch over each ear.
        for k in (-1, 1):
            # Inside the head's own outline, so it hugs the skull.
            R.poly(m, [(h[0] + k * 9.4, h[1] - 2.4), (h[0] + k * 7.6, h[1] - 3.2), (h[0] + k * 7.6, h[1] + 4.4),
                       (h[0] + k * 9.0, h[1] + 4.8)])
        m = ImageChops.subtract(m, _face_south(h, 3.0, 7.6, 8.0))
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.5, 10.4, 10.4)
        R.poly(m, [(h[0] - 10.2, h[1]), (h[0] + 10.2, h[1]), (h[0] + 9.2, h[1] + 6.0), (h[0] - 9.2, h[1] + 6.0)])
        # The bare crown: its lower edge dips in the middle of the back of
        # the head and rises toward the ears.
        crown = R.Canvas.mask()
        R.ellipse(crown, h[0], h[1] - 6.4, 11.4, 9.2)
        m = ImageChops.subtract(m, crown)
    else:
        # A band of even depth round the back of the head at ear level (a
        # horseshoe from the side), its front end round at the ear.
        R.poly(m, [(h[0] - 10.0, h[1] - 2.6), (h[0] + 0.2, h[1] - 0.2), (h[0] + 0.2, h[1] + 3.4),
                   (h[0] - 8.8, h[1] + 6.6)])
        R.ellipse(m, h[0] - 0.2, h[1] + 1.6, 1.4, 1.9)
        # Small tufts along its lower edge, so it reads as hair and not a pad.
        for t in (0.25, 0.55, 0.85):
            R.ellipse(m, h[0] - 8.8 + 9.0 * t, h[1] + 6.6 - 3.2 * t + 0.5, 1.1, 1.1)
        crown = R.Canvas.mask()
        R.ellipse(crown, h[0] + 1.5, h[1] - 7.0, 11.0, 8.2)
        m = ImageChops.subtract(m, crown)
        m = ImageChops.subtract(m, _face_east(h, 3.4, 5.4, 7.0))
    skull = R.Canvas.mask()
    if pose.facing == "east":
        R.ellipse(skull, h[0] - 0.4, h[1], 9.6, 10.6)
    else:
        R.ellipse(skull, h[0], h[1] - 0.2, 10.2, 10.8)
    return ImageChops.multiply(m, skull)


def beard_mask(pose):
    """A full beard: from the sideburns down over the jaw and chin, and a
    little below the chin; below the eyes, and nothing seen from behind."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    if pose.facing == "north":
        return m
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1], 9.4, 10.0)
        R.ellipse(m, h[0], h[1] + 8.4, 4.6, 3.4)           # below the chin
        # Its top edge: high at the sideburns, down over the cheeks to the
        # moustache under the nose.
        top = R.Canvas.mask()
        R.poly(top, [(0, 0), (R.CELL, 0), (R.CELL, h[1] + 0.4), (h[0] + 9.6, h[1] + 0.4), (h[0] + 6.6, h[1] + 4.6),
                     (h[0] + 2.6, h[1] + 5.6), (h[0] - 2.6, h[1] + 5.6), (h[0] - 6.6, h[1] + 4.6),
                     (h[0] - 9.6, h[1] + 0.4), (0, h[1] + 0.4)])
        m = ImageChops.subtract(m, top)
        # Clear of the eyes, whatever the edge does near them.
        eyes = R.Canvas.mask()
        R.poly(eyes, [(h[0] - 6.6, h[1] - 1.0), (h[0] + 6.6, h[1] - 1.0), (h[0] + 6.6, h[1] + 3.0), (h[0] - 6.6, h[1] + 3.0)])
        m = ImageChops.subtract(m, eyes)
    else:
        R.ellipse(m, h[0], h[1], 8.8, 10.0)
        R.ellipse(m, h[0] + 4.4, h[1] + 8.0, 3.2, 2.8)     # below the chin
        # Only the jaw, from the ear forward, below a line from the sideburn
        # down to the upper lip.
        top = R.Canvas.mask()
        R.poly(top, [(0, 0), (R.CELL, 0), (R.CELL, h[1] + 5.4), (h[0] + 9.6, h[1] + 5.4), (h[0] + 3.0, h[1] + 4.0),
                     (h[0] + 1.2, h[1] + 0.4), (h[0] - 0.6, h[1] + 0.4), (h[0] - 0.6, R.CELL), (0, R.CELL)])
        m = ImageChops.subtract(m, top)
        eye = R.Canvas.mask()
        R.poly(eye, [(h[0] + 3.0, h[1] - 1.0), (h[0] + 7.0, h[1] - 1.0), (h[0] + 7.0, h[1] + 3.0), (h[0] + 3.0, h[1] + 3.0)])
        m = ImageChops.subtract(m, eye)
    return m


def beard(pose):
    """The beard layer, in the hair ramp: over the body, the collar and any
    neckerchief, cut where a hand or a held mug is nearer than the head."""
    c = R.Canvas()
    m = ImageChops.subtract(beard_mask(pose), R.nearer_cover(pose, "head"))
    c.fill(m, R.ramp3("hair"), 1.8, 1.0)
    return R.finish(c.img, R.SLOTS["hair"] + [R.OUTLINE], R.darkest("hair"))


def layer(style):
    """The layer function for a style: the mask painted in the hair ramp,
    shrunk and outlined like layers.hair_collar."""
    def paint(pose):
        c = R.Canvas()
        masks = style(pose)
        # A style returns its mask, or a list: the whole hair, then parts
        # painted again over it (a knot) so their shaded edges show, or
        # ("dark", mask) strands drawn flat in the shade colour.
        for i, m in enumerate(masks if isinstance(masks, list) else [masks]):
            if isinstance(m, tuple):
                # ("dark", mask): strands drawn flat in the shade colour.
                c.img.paste(R.ramp3("hair")[2] + (255,), (0, 0), m[1])
            else:
                c.fill(m, R.ramp3("hair"), 2.4 if i == 0 else 1.6, 1.6 if i == 0 else 1.2)
        return R.finish(c.img, R.SLOTS["hair"] + [R.OUTLINE], R.darkest("hair"))
    paint.__name__ = "hair_" + style.__name__
    return paint


STYLES = [("hair_cropped", cropped), ("hair_bushy", bushy), ("hair_bound", bound), ("hair_bob", bob),
          ("hair_bob_fringe", bob_fringe), ("hair_long", long), ("hair_balding", balding)]
