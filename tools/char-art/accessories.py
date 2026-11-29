"""Head accessories of the character rig (LLM-966): the linen coif, a
woman's close cap over the hair, and spectacles.

The coif is painted like a hat (c4), above the hair. Spectacles are placed
pixel by pixel after the shrink, round the face's own eye positions
(face.py), so the thin frames stay exact; they are in the tools' metal ramp
(an iron frame), and are not seen from behind.
"""
from PIL import Image, ImageChops

import rig as R


def coif(pose):
    """A white linen coif covering the top and back of the head and the hair,
    its front edge framing the face."""
    h = pose.j["head"]
    m = R.Canvas.mask()
    face = R.Canvas.mask()
    if pose.facing == "south":
        R.ellipse(m, h[0], h[1] - 2.0, 11.0, 9.8)
        R.poly(m, [(h[0] - 11.0, h[1] - 2), (h[0] + 11.0, h[1] - 2), (h[0] + 9.6, h[1] + 6.0), (h[0] - 9.6, h[1] + 6.0)])
        R.ellipse(face, h[0], h[1] + 3.2, 7.6, 7.8)
    elif pose.facing == "north":
        R.ellipse(m, h[0], h[1] - 0.6, 11.0, 10.8)
        R.poly(m, [(h[0] - 10.8, h[1]), (h[0] + 10.8, h[1]), (h[0] + 9.6, h[1] + 7.6), (h[0] - 9.6, h[1] + 7.6)])
    else:
        R.ellipse(m, h[0] - 1.6, h[1] - 1.6, 10.2, 10.0)
        # Full at the back, over a knot of hair bound at the nape.
        R.ellipse(m, h[0] - 8.4, h[1] + 4.2, 5.0, 4.8)
        R.poly(m, [(h[0] - 11.0, h[1] - 2), (h[0] + 1, h[1] - 6), (h[0] + 1.6, h[1] + 7.4), (h[0] - 9.6, h[1] + 8.0)])
        R.ellipse(face, h[0] + 4.8, h[1] + 3.6, 5.2, 7.2)
    m = ImageChops.subtract(m, face)
    c = R.Canvas()
    c.fill(m, R.ramp3("c4"), 2.0, 1.4)
    if pose.facing != "north":
        # The linen's turned-back edge framing the face: a light rim at the
        # face, then a darker seam behind it, so it reads as a cap's border
        # and not as a smooth dome.
        rim = ImageChops.subtract(R.grow(face, 1.0), face)
        seam = ImageChops.subtract(R.grow(face, 2.4), R.grow(face, 1.0))
        c.img.paste(R.ramp3("c4")[0] + (255,), (0, 0), ImageChops.multiply(rim, m))
        c.img.paste(R.ramp3("c4")[2] + (255,), (0, 0), ImageChops.multiply(seam, m))
    return R.finish(c.img, R.SLOTS["c4"] + [R.OUTLINE], R.darkest("c4"))


def spectacles(pose):
    """Round iron-framed spectacles over the eyes; nothing from behind."""
    img = Image.new("RGBA", (R.CELL, R.CELL), (0, 0, 0, 0))
    if pose.facing == "north":
        return img
    px = img.load()
    # The darkest iron step, so the frames read as iron and not as pale marks.
    frame = R.SLOTS["tool_metal"][4] + (255,)
    hx, hy = round(pose.j["head"][0]), round(pose.j["head"][1])

    def ring(x0, y0):
        # A 5 x 4 ring round an eye two pixels tall at (x0 + 2, y0 + 1).
        for x in range(x0 + 1, x0 + 4):
            px[x, y0] = frame
            px[x, y0 + 3] = frame
        for y in range(y0 + 1, y0 + 3):
            px[x0, y] = frame
            px[x0 + 4, y] = frame

    if pose.facing == "south":
        ring(hx - 6, hy)
        ring(hx + 1, hy)
        px[hx - 1, hy + 1] = frame        # the bridge
        px[hx, hy + 1] = frame
    else:
        ring(hx + 3, hy)
        for x in range(hx - 1, hx + 3):   # the side arm back to the ear
            px[x, hy + 1] = frame
    return img
