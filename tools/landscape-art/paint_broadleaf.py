"""Asks an image model for the two paintings of a broadleaf tree, through
OpenRouter: in summer leaf, and then the same tree bare.

    python tools/landscape-art/paint_broadleaf.py --name red-oak-1 --key-file FILE --out DIR

The prompts are in paintings/broadleaves.json. The first call sends our hemlock
painting as the example of the style; the second sends the summer picture it got
back and asks for the very same tree without its leaves, which keeps the trunk
and the limbs where they are. It writes DIR/<name>-leaf.png and -bare.png, a few
cents each. Every call gives another tree, so this never touches paintings/:
look at the pair, then bring it in with

    python tools/landscape-art/broadleaves.py --import LEAF.png BARE.png --name NAME

The key is an OpenRouter key, read from a file outside the repo.
"""

import argparse
import base64
import io
import json
import os

from PIL import Image

from evergreens import PAINTINGS
from paint_evergreen import ask


def on_grey(im):
    page = Image.new("RGBA", im.size, (128, 128, 128, 255))
    page.alpha_composite(im)
    out = io.BytesIO()
    page.convert("RGB").save(out, "PNG")
    return base64.b64encode(out.getvalue()).decode()


def main():
    parser = argparse.ArgumentParser(description="Have an image model paint one broadleaf tree, in leaf and bare.")
    parser.add_argument("--name", required=True, help="a tree in paintings/broadleaves.json")
    parser.add_argument("--key-file", required=True, help="a file that holds an OpenRouter key")
    parser.add_argument("--out", required=True, help="where the pictures go")
    args = parser.parse_args()
    with open(os.path.join(PAINTINGS, "broadleaves.json"), encoding="utf-8") as f:
        book = json.load(f)
    with open(args.key_file, encoding="utf-8-sig") as f:
        key = f.read().strip()
    tree = book["trees"][args.name]
    os.makedirs(args.out, exist_ok=True)

    def paint(which, prompt, reference):
        picture, cost = ask({
            "model": book["model"], "n": 1, "resolution": "1K", "aspect_ratio": tree["aspect_ratio"],
            "output_format": "png", "background": "transparent", "prompt": prompt,
            "input_references": [{"type": "image_url", "image_url": {"url": "data:image/png;base64," + reference}}],
        }, key)
        path = os.path.join(args.out, "%s-%s.png" % (args.name, which))
        with open(path, "wb") as f:
            f.write(picture)
        print("wrote %s, cost $%s" % (path, cost))
        return Image.open(io.BytesIO(picture)).convert("RGBA")

    example = Image.open(os.path.join(PAINTINGS, "hemlock-2.png")).convert("RGBA")
    framed = Image.new("RGBA", (example.width + 80, example.height + 60))
    framed.paste(example, (40, 30))
    leaf = paint("leaf", tree["subject"] + book["style"] + tree["shape"] + book["finish"], on_grey(framed))
    paint("bare", book["bare"], on_grey(leaf))


if __name__ == "__main__":
    main()
