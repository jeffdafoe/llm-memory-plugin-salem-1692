"""Check a pack (pack.py) for the character rig (LLM-966): rebuild every
animation frame of both figures from the packed sheets and rig.json the way
the client's FarmerDoll composes one (layer cells in wardrobe order, each
recoloured, the prop in front or behind), and compare it pixel for pixel
with preview.character drawn straight from the pose. Also checks that each
frame's tool point lies on its tool's art.

    python tools/char-art/check_pack.py OUTDIR

Takes about as long as the pack itself.
"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from PIL import Image

import pack as K
import preview as V
import rig as R

D = sys.argv[1] if len(sys.argv) > 1 else "."
rig = json.load(open(os.path.join(D, "rig.json")))
C, COLS = rig["cell"], rig["columns"]


def cut(path, n, size, cols=None):
    """Cell n of a sheet. A layer sheet is sliced with the table's columns,
    as the client slices it, and must be exactly that wide; a prop sheet's
    columns come from its width, as FarmerDoll._sync_prop derives them."""
    im = Image.open(os.path.join(D, path)).convert("RGBA")
    if cols is None:
        cols = im.width // size
    elif im.width != cols * size:
        raise SystemExit("%s is %d px wide, not %d columns of %d" % (path, im.width, cols, size))
    return im.crop(((n % cols) * size, (n // cols) * size, (n % cols + 1) * size, (n // cols + 1) * size))


def sheet_for(entry, fig):
    return entry.get("curved", entry["sheet"]) if fig == "curved" else entry["sheet"]


bad = 0
total = 0
for name, frames in K.animations():
    anim = rig["animations"][name]
    for i, (pose, ms) in enumerate(frames):
        f = anim["frames"][i]
        assert f["ms"] == ms, (name, i)
        for fig in R.FIGURES:
            total += 1
            want = V.character(R.as_figure(pose, "straight"), V.OUTFIT, fig)
            got = Image.new("RGBA", (C, C))
            prop = f.get("prop")
            tool = None
            if prop:
                kind = anim["prop"]
                pe = rig["props"][kind]
                tool = V.recolour(cut(sheet_for(pe, fig), prop["pose"], pe["cell_size"]), pe["ramps"])
                if prop.get("behind"):
                    got.alpha_composite(tool, (prop["x"], prop["y"]))
            for lname, _ in V.L.ORDER:
                if lname in V.OUTFIT:
                    got.alpha_composite(V.recolour(cut(sheet_for(rig["layers"][lname], fig), f["cell"], C, COLS), V.OUTFIT[lname]))
            if prop and not prop.get("behind"):
                got.alpha_composite(tool, (prop["x"], prop["y"]))
            if got.tobytes() != want.tobytes():
                bad += 1
                print("MISMATCH", name, i, fig)
            # The tool point lies on (or within 2 px of) an opaque tool pixel.
            # The point is in body-cell px; the prop cell sits at (x, y) in
            # the body cell.
            pt = rig["points"][fig][name][i].get("tool")
            if prop:
                x = pt[0] + rig["ground"][0] - prop["x"]
                y = pt[1] + rig["ground"][1] - prop["y"]
                a = tool.getchannel("A")
                near = any(a.getpixel((int(x + dx), int(y + dy))) for dx in (-2, -1, 0, 1) for dy in (-2, -1, 0, 1)
                           if 0 <= x + dx < tool.width and 0 <= y + dy < tool.height)
                if not near:
                    bad += 1
                    print("TOOL POINT OFF THE TOOL", name, i, fig, pt)
print("frames checked:", total, "bad:", bad)
sys.exit(1 if bad else 0)
