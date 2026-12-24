"""Asks an image model for a large painting of an evergreen, through OpenRouter.

    python tools/landscape-art/paint_evergreen.py --name white-pine-1 --key-file FILE --out DIR

It sends the prompt that paintings/evergreens.json keeps for that name, with
our maple's own large painting (build.py's, before the shrink) as the example
of the style, and writes DIR/<name>.png. Each call costs a few cents and gives
a different tree, so this never touches paintings/: look at the result, then
bring it in with

    python tools/landscape-art/evergreens.py --import DIR/<name>.png --name <name>

The example matters: a small, blocky sprite gives blocky art. The key is an
OpenRouter key, read from a file outside the repo.
"""

import argparse
import base64
import io
import json
import os
import urllib.error
import urllib.request

from PIL import Image, ImageFilter

import build as B
from evergreens import PAINTINGS

URL = "https://openrouter.ai/api/v1/images"


def example():
    """Our first maple in summer, as build.py paints it, three times as large
    and on plain grey."""
    sp = B.SPECIES["maple"]
    seed = sp.variants[0][1]
    B.use_frame(sp)
    branches, twigs = B.colonize(sp, seed)
    tree = B.paint(sp, "default", seed, branches, twigs)[0]
    tree = tree.resize((tree.width * 3, tree.height * 3), Image.LANCZOS).filter(ImageFilter.GaussianBlur(1.2))
    page = Image.new("RGBA", tree.size, (128, 128, 128, 255))
    page.alpha_composite(tree)
    out = io.BytesIO()
    page.convert("RGB").save(out, "PNG")
    return base64.b64encode(out.getvalue()).decode()


def ask(body, key):
    """One picture from the model: its PNG bytes and what it cost, dollars."""
    request = urllib.request.Request(URL, data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json", "Authorization": "Bearer " + key})
    try:
        with urllib.request.urlopen(request, timeout=300) as response:
            answer = json.load(response)
    except urllib.error.HTTPError as e:
        raise SystemExit("OpenRouter said %d: %s" % (e.code, e.read().decode()[:500]))
    return base64.b64decode(answer["data"][0]["b64_json"]), answer.get("usage", {}).get("cost")


def main():
    parser = argparse.ArgumentParser(description="Have an image model paint one large evergreen.")
    parser.add_argument("--name", required=True, help="a tree in paintings/evergreens.json")
    parser.add_argument("--key-file", required=True, help="a file that holds an OpenRouter key")
    parser.add_argument("--out", required=True, help="where the picture goes")
    args = parser.parse_args()
    with open(os.path.join(PAINTINGS, "evergreens.json"), encoding="utf-8") as f:
        book = json.load(f)
    with open(args.key_file, encoding="utf-8-sig") as f:
        key = f.read().strip()
    kind = book["kinds"][args.name.rsplit("-", 1)[0]]
    body = {
        "model": book["model"], "n": 1, "resolution": "1K", "aspect_ratio": kind["aspect_ratio"],
        "output_format": "png", "background": "transparent",
        "prompt": " ".join((kind["subject"], kind["trees"][args.name], kind["style"])),
        "input_references": [{"type": "image_url", "image_url": {"url": "data:image/png;base64," + example()}}],
    }
    picture, cost = ask(body, key)
    os.makedirs(args.out, exist_ok=True)
    path = os.path.join(args.out, args.name + ".png")
    with open(path, "wb") as f:
        f.write(picture)
    print("wrote %s, cost $%s" % (path, cost))


if __name__ == "__main__":
    main()
