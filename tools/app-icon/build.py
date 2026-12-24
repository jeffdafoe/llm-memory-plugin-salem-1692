#!/usr/bin/env python3
"""Make the game's icon and loading screen from one painting: a lantern in the fog.

    python tools/app-icon/build.py     (from the repository root; needs Pillow)

lantern.png was painted by an image model; lantern.json has the model and the
prompt. The same prompt gives another picture each time, so the painting itself
is the source.

- client/assets/ui/app-icon.png, 512 x 512: project.godot's config/icon. The web
  export makes the browser tab's icon from it, and the home screen uses that
  file too.
- client/web/icon-192.png: the second size that Chrome asks for.
  client/web/manifest.json names both. Android may cut the icon to a circle: the
  lantern stays inside the middle 80%.
- client/assets/ui/loading.png: project.godot's boot_splash/image, which the web
  page shows while the game loads. The painting fades out to BACKGROUND, which
  must be the same colour as boot_splash/bg_color, or a square shows. The name
  ends above the page's loading bar, which lies over the picture's lowest part
  on a wide screen.
"""
import math
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

SOURCE = Path(__file__).with_name("lantern.png")
ICONS = {"client/assets/ui/app-icon.png": 512, "client/web/icon-192.png": 192}
# The painting has a light edge and rounded corners, a few px wide.
EDGE = 16

LOADING = "client/assets/ui/loading.png"
LOADING_SIZE = 1024
LANTERN_SIZE = 820
LANTERN_TOP = 20
# The part of the lantern picture's radius over which it fades out.
FADE = 0.42
BACKGROUND = (17, 25, 33)
FONT = "client/assets/fonts/IMFellEnglish-Regular.ttf"
NAME, NAME_SIZE, NAME_Y, NAME_COLOUR = "Salem 1692", 92, 826, (222, 196, 146)


def fade_mask():
    """White in the middle, black at the edge, with a soft step between."""
    mask = Image.new("L", (LANTERN_SIZE, LANTERN_SIZE))
    radius = LANTERN_SIZE / 2
    for y in range(LANTERN_SIZE):
        for x in range(LANTERN_SIZE):
            out = math.hypot(x - radius, y - radius - 10) / radius
            step = max(0.0, min(1.0, (1.0 - out) / FADE))
            mask.putpixel((x, y), int(255 * step * step * (3 - 2 * step)))
    return mask


def loading_screen(painting):
    screen = Image.new("RGB", (LOADING_SIZE, LOADING_SIZE), BACKGROUND)
    lantern = painting.resize((LANTERN_SIZE, LANTERN_SIZE), Image.LANCZOS)
    screen.paste(lantern, ((LOADING_SIZE - LANTERN_SIZE) // 2, LANTERN_TOP), fade_mask())
    ImageDraw.Draw(screen).text((LOADING_SIZE / 2, NAME_Y), NAME, font=ImageFont.truetype(FONT, NAME_SIZE),
                                fill=NAME_COLOUR, anchor="mm")
    return screen


def main():
    whole = Image.open(SOURCE).convert("RGB")
    painting = whole.crop((EDGE, EDGE, whole.width - EDGE, whole.height - EDGE))
    for path, size in ICONS.items():
        painting.resize((size, size), Image.LANCZOS).save(path, optimize=True)
    loading_screen(painting).save(LOADING, optimize=True)


if __name__ == "__main__":
    main()
