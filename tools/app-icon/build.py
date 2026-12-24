#!/usr/bin/env python3
r"""Make the game's icon and loading screen from two paintings: a lantern in the fog.

    python tools/app-icon/build.py     (from the repository root; needs Pillow, numpy)

lantern.png was painted by an image model; lantern.json has the model and the
prompt. The same prompt gives another picture each time, so the painting itself
is the source. lantern-out.png is the same lantern with its candle out, made by
sending lantern.png back to the model (lantern-out.json). The two line up.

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
- client/web/loading-art.js: the same picture in three layers, for the lamp that
  flickers and goes out (client/web/loading.js): lit but without its flame, the
  flame, and unlit. They are data: addresses in one script, so they come
  together, and nginx has the browser check them for a new copy like the game's
  other scripts. The clap of its lightning is in there too: thunder.mp3, the
  first 3 seconds of the game's thunder_close.ogg from where the strike begins:
    ffmpeg -ss 0.1 -t 3 -i client/assets/sound/thunder_close.ogg \
      -af "volume=0.6,afade=t=out:st=1.2:d=1.8" -ac 1 -b:a 64k thunder.mp3
"""
import base64
import io
import json
import math
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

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

UNLIT_SOURCE = Path(__file__).with_name("lantern-out.png")
THUNDER = Path(__file__).with_name("thunder.mp3")
ART = "client/web/loading-art.js"
NAME_UNLIT = (52, 62, 76)
# The flame in lantern.png, in its px: the box painted over, the part of the box
# that can be flame, and the box of the flame's own picture.
FLAME_AREA = (491, 548, 534, 636)
FLAME_INSIDE = (493, 552, 532, 634)
FLAME_BOX = (480, 540, 545, 645)
# The wick, which the flame hides in part, from the wax up. The flame turns about
# its lowest point.
WICK = [(512.6, 643), (512.2, 630), (511, 622)]
FLAME_FOOT = (512, 628)
WICK_COLOUR = (70, 46, 38)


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


def loading_screen(painting, name_colour=NAME_COLOUR):
    screen = Image.new("RGB", (LOADING_SIZE, LOADING_SIZE), BACKGROUND)
    lantern = painting.resize((LANTERN_SIZE, LANTERN_SIZE), Image.LANCZOS)
    screen.paste(lantern, ((LOADING_SIZE - LANTERN_SIZE) // 2, LANTERN_TOP), fade_mask())
    ImageDraw.Draw(screen).text((LOADING_SIZE / 2, NAME_Y), NAME, font=ImageFont.truetype(FONT, NAME_SIZE),
                                fill=name_colour, anchor="mm")
    return screen


def without_edge(whole):
    return whole.crop((EDGE, EDGE, whole.width - EDGE, whole.height - EDGE))


def take_out_flame(whole):
    """The painting without its flame, and the flame alone."""
    lit = np.asarray(whole, float)
    left, top, right, bottom = FLAME_AREA
    bare = lit.copy()
    # Each row of the pane goes smoothly from its colour left of the flame to
    # its colour right of it.
    across = np.linspace(0, 1, right - left)[:, None]
    for y in range(top, bottom):
        bare[y, left:right] = (lit[y, left - 4:left].mean(0) * (1 - across)
                               + lit[y, right:right + 4].mean(0) * across)
    soft = Image.fromarray(bare.astype("uint8")).filter(ImageFilter.GaussianBlur(2))
    bare[top:bottom, left:right] = np.asarray(soft, float)[top:bottom, left:right]

    # A pixel is flame as far as it is brighter than the pane behind it.
    left, top, right, bottom = FLAME_INSIDE
    alpha = np.zeros(lit.shape[:2])
    brighter = np.clip((lit - bare).sum(-1) / 150, 0, 1)
    alpha[top:bottom, left:right] = brighter[top:bottom, left:right]
    alpha = Image.fromarray((alpha * 255).astype("uint8")).filter(ImageFilter.GaussianBlur(0.6))
    flame = whole.convert("RGBA")
    flame.putalpha(alpha)

    # The wick at six times its size, then shrunk, so that its edge is smooth.
    pane = Image.fromarray(bare.astype("uint8"))
    x, y, size, scale = 490, 600, 50, 6
    wick = pane.crop((x, y, x + size, y + size)).resize((size * scale, size * scale), Image.LANCZOS)
    ImageDraw.Draw(wick).line([((px - x) * scale, (py - y) * scale) for px, py in WICK],
                              fill=WICK_COLOUR, width=20, joint="curve")
    pane.paste(wick.resize((size, size), Image.LANCZOS), (x, y))
    return pane, flame.crop(FLAME_BOX)


def night(whole):
    """The unlit painting, darker and colder: its own fog is almost as bright as
    the lit one's. Amber is weak in blue, so the blue channel alone also loses
    the last warm light on the branch and the metal."""
    blue = np.clip(np.asarray(whole, float)[..., 2], 0, 170)
    light = 142.5 * (blue / 150) ** 1.25
    return Image.fromarray(np.stack([light * 0.40, light * 0.53, light * 0.68], -1).astype("uint8"))


def data_address(picture, quality):
    out = io.BytesIO()
    picture.save(out, "WEBP", quality=quality)
    return "data:image/webp;base64," + base64.b64encode(out.getvalue()).decode()


def loading_art(whole):
    pane, flame = take_out_flame(whole)
    unlit = night(Image.open(UNLIT_SOURCE).convert("RGB"))
    # From lantern.png's px to a share of the loading picture.
    scale = LANTERN_SIZE / (whole.width - 2 * EDGE)
    left = ((FLAME_BOX[0] - EDGE) * scale + (LOADING_SIZE - LANTERN_SIZE) // 2) / LOADING_SIZE
    top = ((FLAME_BOX[1] - EDGE) * scale + LANTERN_TOP) / LOADING_SIZE
    share = lambda part: f"{100 * part:.3f}%"
    art = {
        "lit": data_address(loading_screen(without_edge(pane)), 88),
        "unlit": data_address(loading_screen(without_edge(unlit), NAME_UNLIT), 88),
        "flame": data_address(flame.resize((flame.width * 2, flame.height * 2), Image.LANCZOS), 92),
        "flameBox": {
            "left": share(left),
            "top": share(top),
            "width": share(flame.width * scale / LOADING_SIZE),
            "height": share(flame.height * scale / LOADING_SIZE),
            "transformOrigin": share((FLAME_FOOT[0] - FLAME_BOX[0]) / flame.width) + " "
                               + share((FLAME_FOOT[1] - FLAME_BOX[1]) / flame.height),
        },
        "thunder": base64.b64encode(THUNDER.read_bytes()).decode(),
    }
    return ("// Written by tools/app-icon/build.py. Do not edit.\n"
            f"window.salemLampArt = {json.dumps(art, indent=4)};\n")


def main():
    whole = Image.open(SOURCE).convert("RGB")
    painting = without_edge(whole)
    for path, size in ICONS.items():
        painting.resize((size, size), Image.LANCZOS).save(path, optimize=True)
    loading_screen(painting).save(LOADING, optimize=True)
    Path(ART).write_text(loading_art(whole), encoding="utf-8", newline="\n")


if __name__ == "__main__":
    main()
