"""Hats of the character rig (LLM-966). Each hat is one layer above the hair
(layers.ORDER: hat_<style>), painted in c4 with its band in c3, so a hat
takes two dyes as the old rig's hats did.

Seen from the rig's three-quarter view, a hat is a brim (a wide flat
ellipse round the head a little above the brow) and a crown rising from its
middle. The crown hides the brim's back half; the brim's front half is in
front of the crown's foot. So each hat paints: the brim's back half, the
crown, the band round the crown's foot, then the brim's front half. Facing
north the order is the same (the brim's near half is then the back of the
hat). Facing east the brim is a narrow ellipse, longer in front.
"""
from PIL import ImageChops

import rig as R

# Each hat: brim half-width and half-depth, crown half-width at its foot and
# top, crown height, the brim's droop at its sides (a soft hat), and the
# brim's height above the head joint.
HATS = {
    "felt": dict(brim=(15.0, 4.6), crown=(8.4, 7.4), height=10.0, droop=0.0, lift=6.4),
    "soft": dict(brim=(15.5, 5.0), crown=(8.4, 6.6), height=7.0, droop=2.6, lift=6.0),
    "low": dict(brim=(12.4, 3.8), crown=(8.2, 7.8), height=5.6, droop=0.0, lift=6.6),
    "straw": dict(brim=(16.0, 4.8), crown=(8.0, 6.8), height=7.4, droop=0.8, lift=6.2),
}


def _brim(h, facing, spec):
    """The whole brim mask, its back half and its front half."""
    bx, by = spec["brim"]
    cy = h[1] - spec["lift"]
    whole, back = R.Canvas.mask(), R.Canvas.mask()
    if facing == "east":
        cx = h[0] + 1.6
        R.ellipse(whole, cx, cy, bx * 0.92, by * 0.7)
    else:
        cx = h[0]
        R.ellipse(whole, cx, cy, bx, by)
        if spec["droop"]:
            # The soft brim sags at the sides.
            for k in (-1, 1):
                R.ellipse(whole, cx + k * (bx - 3.6), cy + spec["droop"], 3.8, by * 0.75)
    R.poly(back, [(0, 0), (R.CELL, 0), (R.CELL, cy), (0, cy)])
    back = ImageChops.multiply(whole, back)
    return whole, back, ImageChops.subtract(whole, back), (cx, cy)


def _crown(h, facing, spec, centre):
    cx, cy = centre
    w0, w1 = spec["crown"]
    top = cy - spec["height"]
    m = R.Canvas.mask()
    if facing == "east":
        cx = h[0] - 0.4
        w0, w1 = w0 * 0.92, w1 * 0.92
    R.poly(m, [(cx - w0, cy), (cx + w0, cy), (cx + w1, top + 1.5), (cx - w1, top + 1.5)])
    # A rounded top: an ellipse across the crown's top edge.
    R.ellipse(m, cx, top + 1.5, w1, 1.8)
    band = R.Canvas.mask()
    R.poly(band, [(cx - w0, cy - 2.4), (cx + w0, cy - 2.4), (cx + w0, cy + 0.4), (cx - w0, cy + 0.4)])
    return m, ImageChops.multiply(band, m)


def layer(name):
    spec = HATS[name]

    def paint(pose):
        h = pose.j["head"]
        c = R.Canvas()
        hat, band = R.ramp3("c4"), R.ramp3("c3")
        whole, back, front, centre = _brim(h, pose.facing, spec)
        crown, crown_band = _crown(h, pose.facing, spec, centre)
        c.fill(back, hat, 1.2, 0.8)
        c.fill(crown, hat, 2.2, 1.2)
        c.fill(crown_band, band, 0.8, 0.5)
        if name == "straw":
            # The plait of a straw hat: a darker line every other row
            # across the crown.
            rows = R.Canvas.mask()
            y = int(centre[1] - spec["height"]) + 1
            while y < centre[1] - 2.6:
                R.poly(rows, [(0, y), (R.CELL, y), (R.CELL, y + 0.5), (0, y + 0.5)])
                y += 2
            c.img.paste(hat[2] + (255,), (0, 0), ImageChops.multiply(rows, crown))
        c.fill(front, hat, 1.2, 0.8)
        return R.finish(c.img, R.SLOTS["c4"] + R.SLOTS["c3"] + [R.OUTLINE], R.darkest("c4"))
    paint.__name__ = "hat_" + name
    return paint


STYLES = [("hat_" + name, layer(name)) for name in HATS]
