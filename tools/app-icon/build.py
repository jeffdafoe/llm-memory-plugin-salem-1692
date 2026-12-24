#!/usr/bin/env python3
"""Make the game's icon from its painting: a lit lantern in the fog.

    python tools/app-icon/build.py     (from the repository root; needs Pillow)

lantern.png was painted by an image model; lantern.json has the model and the
prompt. The same prompt gives another picture each time, so the painting itself
is the source.

Writes client/assets/ui/app-icon.png, 512 x 512. It is project.godot's
config/icon, so the web export makes the browser tab's icon from it, and the
home screen uses that file too. client/web/icon-192.png is the second size that
Chrome asks for; client/web/manifest.json names both. Android may cut the icon
to a circle: the lantern stays inside the middle 80%.
"""
from pathlib import Path

from PIL import Image

SOURCE = Path(__file__).with_name("lantern.png")
OUTPUTS = {"client/assets/ui/app-icon.png": 512, "client/web/icon-192.png": 192}
# The painting has a light edge and rounded corners, a few px wide.
EDGE = 16


def main():
    painting = Image.open(SOURCE).convert("RGB")
    inside = (EDGE, EDGE, painting.width - EDGE, painting.height - EDGE)
    for path, size in OUTPUTS.items():
        painting.crop(inside).resize((size, size), Image.LANCZOS).save(path, optimize=True)


if __name__ == "__main__":
    main()
