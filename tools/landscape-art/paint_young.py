"""Asks an image model for the stumps, saplings and half-grown trees that stand
where a tree was felled, through OpenRouter.

    python tools/landscape-art/paint_young.py --key-file FILE --out DIR [--name sapling-red-oak-1]

The prompts are in paintings/young.json. Each call sends the full-grown tree's
own painting as the example; a leafy tree is then asked for once more, bare, as
paint_broadleaf.py does. It writes DIR/<name>.png, or <name>-leaf.png and
-bare.png, a few cents each, and skips what DIR already holds. Look at them,
then bring them in with --import of broadleaves.py, evergreens.py or
cut_stumps.py.

The key is an OpenRouter key, read from a file outside the repo. OpenRouter
sets money aside for each picture while it is made, so an account with under
about two dollars left is refused ("402").
"""

import argparse
import json
import os

from PIL import Image

from evergreens import PAINTINGS
from paint_broadleaf import on_grey
from paint_evergreen import ask


def example(name):
    leafy = os.path.join(PAINTINGS, name + "-leaf.webp")
    tree = Image.open(leafy if os.path.exists(leafy) else os.path.join(PAINTINGS, name + ".png")).convert("RGBA")
    framed = Image.new("RGBA", (tree.width + 80, tree.height + 60))
    framed.paste(tree, (40, 30))
    return on_grey(framed)


def main():
    parser = argparse.ArgumentParser(description="Have an image model paint the forest's stumps and young trees.")
    parser.add_argument("--name", help="one picture in paintings/young.json (default all)")
    parser.add_argument("--key-file", required=True, help="a file that holds an OpenRouter key")
    parser.add_argument("--out", required=True, help="where the pictures go")
    args = parser.parse_args()
    with open(os.path.join(PAINTINGS, "young.json"), encoding="utf-8") as f:
        book = json.load(f)
    with open(os.path.join(PAINTINGS, "broadleaves.json"), encoding="utf-8") as f:
        bare = json.load(f)["bare"]
    with open(args.key_file, encoding="utf-8-sig") as f:
        key = f.read().strip()
    os.makedirs(args.out, exist_ok=True)

    def paint(path, shape, prompt, reference):
        if os.path.exists(path):
            return
        picture, cost = ask({
            "model": book["model"], "n": 1, "resolution": "1K", "aspect_ratio": shape,
            "output_format": "png", "background": "transparent", "prompt": prompt,
            "input_references": [{"type": "image_url", "image_url": {"url": "data:image/png;base64," + reference}}],
        }, key)
        with open(path + ".part", "wb") as f:       # a half-written picture must not pass for one
            f.write(picture)
        os.replace(path + ".part", path)
        print("wrote %s, cost $%s" % (path, cost), flush=True)

    for name in [args.name] if args.name else book["pictures"]:
        want = book["pictures"][name]
        first = os.path.join(args.out, name + ("-leaf.png" if want["bare"] else ".png"))
        paint(first, want["aspect_ratio"], want["prompt"], example(want["like"]))
        if want["bare"]:
            paint(os.path.join(args.out, name + "-bare.png"), want["aspect_ratio"], bare, on_grey(Image.open(first).convert("RGBA")))


if __name__ == "__main__":
    main()
