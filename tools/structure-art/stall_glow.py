"""Paints the light of the lantern in an open market stall (LLM-1211):
client/assets/structures/stall-glow.png, the texture of one Godot light
(client/scripts/stall_lamp.gd), white with its strength in alpha.

The light fills the booth's two openings, between the counters and the eaves,
and falls on the ground past the counters. It is worked out from the booth's own
geometry (stalls.py), so the roof and the outside of the boards stay dark: a
plain round light would light the roof from above.

    python tools/structure-art/stall_glow.py [--out DIR]
"""

import argparse
import os

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

import stalls as ST

# The picture, in pack px of the stall's own frame: its left top corner, and its
# size. Two world px to a pack px, as in the stall's sheet.
LEFT, TOP = -24, 8
W, H = 128, 128
DENSITY = 2
# The lantern: where it hangs (client/scripts/stall_lamp.gd LANTERN_AT), pack px.
LANTERN = (28.0, 48.0)

# Each booth shape (stalls.py SHAPES) has its own light: the picture's name, its
# left top corner and the lantern, pack px of the shape's frame. The Smithy's
# lantern hangs at the stall's spot on its own turned plan, gp(12, 4, 32.26),
# to the half pixel; its picture is moved by its frame's margin.
LIGHTS = {
    "stall": ("stall-glow", (LEFT, TOP), LANTERN),
    "smithy": ("smithy-glow", (LEFT + ST.SMITHY_MARGIN, TOP), (34.5, 56.0)),
}

# How bright the openings are at the lantern, and at their far corners.
NEAR, FAR = 1.0, 0.62
REACH = 46.0
# The light on the ground: its strength at the counter's foot, how far the
# counter's shadow runs out from it, and how far the light carries (ground px).
GROUND = 0.62
SHADOW = 5.0
CARRY = 17.0


def grid():
    """The frame position (pack px) of each pixel's centre."""
    ys, xs = np.mgrid[0:H * DENSITY, 0:W * DENSITY]
    return LEFT + (xs + 0.5) / DENSITY, TOP + (ys + 0.5) / DENSITY


def openings():
    """The two openings over the counters, 0..1, with a soft edge."""
    u, side, c, h = ST.UW, ST.SIDE, ST.COUNTER - 2.0, ST.H
    img = Image.new("L", (W * DENSITY, H * DENSITY), 0)
    d = ImageDraw.Draw(img)
    for a, b in (((0, 0), (u, 0)), ((u, 0), (u, side))):
        quad = [ST.gp(*a, c), ST.gp(*b, c), ST.gp(*b, h), ST.gp(*a, h)]
        d.polygon([((x - LEFT) * DENSITY, (y - TOP) * DENSITY) for x, y in quad], fill=255)
    return np.asarray(img.filter(ImageFilter.GaussianBlur(1.6 * DENSITY / 2)), float) / 255.0


def ground(x, y):
    """The light on the ground outside the two counters, 0..1."""
    # The ground point (u, v) under each pixel: gp() the other way round.
    ax, ay = ST.A
    bx, by = ST.BV
    dx, dy = x - ST.N[0], y - ST.N[1]
    det = ax * by - ay * bx
    u = ST.UW - (dx * by - dy * bx) / det
    v = (ax * dy - ay * dx) / det
    # How far outside the booth, past either counter (0 inside it).
    out = np.hypot(np.maximum(0.0, -v), np.maximum(0.0, u - ST.UW))
    # Nothing lit past the ends of the openings, with a soft edge.
    ends = np.clip((u + 10.0) / 16.0, 0, 1) * np.clip((ST.SIDE + 8.0 - v) / 14.0, 0, 1)
    lit = np.clip(out / SHADOW, 0, 1) * np.exp(-(out / CARRY) ** 2)
    return np.where(out > 0, lit * ends, 0.0)


def paint(shape="stall"):
    global LEFT, TOP, LANTERN
    _name, (LEFT, TOP), LANTERN = LIGHTS[shape]
    was = ST.use_shape(shape)
    x, y = grid()
    away = np.clip(np.hypot(x - LANTERN[0], y - LANTERN[1]) / REACH, 0, 1)
    inside = openings() * (NEAR + (FAR - NEAR) * away)
    light = np.maximum(inside, GROUND * ground(x, y))
    alpha = Image.fromarray(np.uint8(np.clip(light, 0, 1) * 255 + 0.5), "L")
    img = Image.new("RGBA", alpha.size, (255, 255, 255, 0))
    img.putalpha(alpha.filter(ImageFilter.GaussianBlur(0.8)))
    ST.use_shape(was)
    return img


def main():
    parser = argparse.ArgumentParser(description="Paint the light of an open stall's lantern.")
    parser.add_argument("--out", default=ST.OUT_DIR, help="where the picture goes (default client/assets/structures)")
    args = parser.parse_args()
    os.makedirs(args.out, exist_ok=True)
    for shape, (name, _corner, _lantern) in LIGHTS.items():
        paint(shape).save(os.path.join(args.out, name + ".png"))
        print("painted", name)


if __name__ == "__main__":
    main()
