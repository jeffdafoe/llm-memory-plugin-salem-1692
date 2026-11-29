"""Check a pack (pack.py) for the character rig (LLM-966): rebuild every
animation frame of both figures, in the man's outfit and in the woman's,
from the packed sheets and rig.json the way the client's FarmerDoll composes
one (layer cells in wardrobe order, each recoloured, the prop in front or
behind), and compare it pixel for pixel with preview.character drawn
straight from the pose. Also checks that each rebuilt figure is exactly one
connected piece, and that each frame's tool point lies on its tool's art.

    python tools/char-art/check_pack.py OUTDIR

Takes about as long as the pack itself.
"""
import json
import math
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from PIL import Image  # noqa: E402

import pack as K     # noqa: E402
import preview as V  # noqa: E402
import rig as R      # noqa: E402

# How near an opaque tool pixel's centre a tool point must be, px.
TOOL_RADIUS = 2.0


def cut(im, n, size, cols=None, label="sheet"):
    """Cell n of sheet image im. A layer sheet is sliced with the table's
    columns, as the client slices it, and must be exactly that wide; a prop
    sheet's columns come from its width, as FarmerDoll._sync_prop derives
    them. A cell outside the sheet is an error: Pillow would pad the crop
    with transparent pixels, and an empty cell would then pass."""
    if cols is None:
        cols = im.width // size
    elif im.width != cols * size:
        raise ValueError("%s is %d px wide, not %d columns of %d" % (label, im.width, cols, size))
    if cols < 1:
        raise ValueError("%s is narrower than one %d px cell" % (label, size))
    if n < 0 or (n // cols + 1) * size > im.height:
        raise ValueError("%s has no cell %d" % (label, n))
    return im.crop(((n % cols) * size, (n // cols) * size, (n % cols + 1) * size, (n // cols + 1) * size))


def near_opaque(alpha, x, y, radius=TOOL_RADIUS):
    """Whether an opaque pixel of alpha has its centre within radius of the
    point (x, y) (continuous coordinates: pixel (i, j) covers i..i+1)."""
    for py in range(max(0, math.floor(y - radius)), min(alpha.height, math.ceil(y + radius) + 1)):
        for px in range(max(0, math.floor(x - radius)), min(alpha.width, math.ceil(x + radius) + 1)):
            if math.hypot(px + 0.5 - x, py + 0.5 - y) <= radius and alpha.getpixel((px, py)):
                return True
    return False


def pieces(im):
    """The sizes of im's separate opaque pieces (4-connected), largest first.
    A dressed figure is one piece; two mean a part floats free of the body
    (the south kneel's head once did, cut off by the raised forearms)."""
    a = im.getchannel("A").load()
    w, h = im.size
    seen = set()
    out = []
    for y in range(h):
        for x in range(w):
            if not a[x, y] or (x, y) in seen:
                continue
            stack = [(x, y)]
            seen.add((x, y))
            n = 0
            while stack:
                cx, cy = stack.pop()
                n += 1
                for nx, ny in ((cx + 1, cy), (cx - 1, cy), (cx, cy + 1), (cx, cy - 1)):
                    if 0 <= nx < w and 0 <= ny < h and a[nx, ny] and (nx, ny) not in seen:
                        seen.add((nx, ny))
                        stack.append((nx, ny))
            out.append(n)
    return sorted(out, reverse=True)


def sheet_for(entry, fig):
    return entry.get("curved", entry["sheet"]) if fig == "curved" else entry["sheet"]


def check(d, names=None):
    """Problems found in the pack in folder d, printed; returns their count.
    names limits the check to those animations (the tests check one frame
    of a doctored copy of the pack in seconds)."""
    rig = json.load(open(os.path.join(d, "rig.json")))
    C, COLS = rig["cell"], rig["columns"]
    sheets = {}

    def cell(path, n, size, cols=None):
        if path not in sheets:
            sheets[path] = Image.open(os.path.join(d, path)).convert("RGBA")
        return cut(sheets[path], n, size, cols, path)

    bad = 0
    total = 0
    for name, frames in K.animations():
        if names is not None and name not in names:
            continue
        anim = rig["animations"][name]
        for i, (pose, ms) in enumerate(frames):
            f = anim["frames"][i]
            if f["ms"] != ms:
                bad += 1
                print("MS", name, i, f["ms"], ms)
            for fig in R.FIGURES:
                total += 1
                prop = f.get("prop")
                tool = None
                if prop:
                    pe = rig["props"][anim["prop"]]
                    tool = V.recolour(cell(sheet_for(pe, fig), prop["pose"], pe["cell_size"]), pe["ramps"])
                # Both outfits, the man's and the woman's (skirt, bodice,
                # bound hair), are built from the packed sheets and compared
                # with a direct render, so every packed layer they wear is
                # read; each must also hold together as one piece.
                for label, outfit in (("man", V.OUTFIT), ("woman", V.WOMAN)):
                    want = V.character(R.as_figure(pose, "straight"), outfit, fig)
                    got = Image.new("RGBA", (C, C))
                    if prop and prop.get("behind"):
                        got.alpha_composite(tool, (prop["x"], prop["y"]))
                    for lname, _ in V.L.ORDER:
                        if lname in outfit:
                            layer = cell(sheet_for(rig["layers"][lname], fig), f["cell"], C, COLS)
                            got.alpha_composite(V.recolour(layer, outfit[lname]))
                    if prop and not prop.get("behind"):
                        got.alpha_composite(tool, (prop["x"], prop["y"]))
                    if got.tobytes() != want.tobytes():
                        bad += 1
                        print("MISMATCH", label, name, i, fig)
                    # Exactly one piece: none would be an empty frame.
                    parts = pieces(got)
                    if len(parts) != 1:
                        bad += 1
                        print("FIGURE NOT ONE PIECE", label, name, i, fig, parts)
                # The tool point is in body-cell px; the prop cell sits at
                # (x, y) in the body cell.
                pt = rig["points"][fig][name][i].get("tool")
                if prop:
                    x = pt[0] + rig["ground"][0] - prop["x"]
                    y = pt[1] + rig["ground"][1] - prop["y"]
                    if not near_opaque(tool.getchannel("A"), x, y):
                        bad += 1
                        print("TOOL POINT OFF THE TOOL", name, i, fig, pt)
    print("frames checked:", total, "bad:", bad)
    return bad


if __name__ == "__main__":
    sys.exit(1 if check(sys.argv[1] if len(sys.argv) > 1 else ".") else 0)
