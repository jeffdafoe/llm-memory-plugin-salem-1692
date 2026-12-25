"""Pack the hand-drawn villagers (frames.py) into game sheets and the rig table
(LLM-1067): one sheet per wardrobe layer and figure, one per held tool, and
rig.json. Seconds, not minutes: nothing is painted or shrunk.

A sheet holds each different picture of its layer once, cut to its edges; rig.json
"sheets" says where each 128 px cell's is and where it goes in the cell. Laid out
as whole cells the village's clothes took 300 MB on a player's device, almost all
of it empty; they take about 4.

    python tools/char-art/handpack.py client/assets/characters
    python tools/char-art/rig_table.py client/assets/characters
"""
import json
import os
import sys

from PIL import Image

import frames as F
import rig as R

SHEET_W = 256
# Bottom to top; a layer missing from a frame is an empty cell.
ORDER = ("cloak_back", "body", "stockings", "shoes", "buckled_shoes", "breeches", "boots", "cuffed_boots", "shirt", "belt",
         "skirt", "bodice", "waistcoat", "apron", "apron_bib", "gloves", "cloak", "cape", "neckerchief", "gown", "bands", "beard", "beard_short",
         "hair", "hair_cropped", "hair_bushy", "hair_bound", "hair_bob", "hair_bob_fringe", "hair_long", "hair_shorn", "hair_balding", "hair_judge",
         "coif", "spectacles", "hat_felt", "hat_soft", "hat_low", "hat_straw")
METAL, WOOD = R.SLOTS["tool_metal"], R.SLOTS["tool_wood"]
TOOL = {"Q": METAL[1], "P": METAL[2], "N": METAL[3], "M": METAL[4], "W": WOOD[1], "U": WOOD[2], "T": R.hexrgb("2c1c10"),
        "g": R.hexrgb("f0b040"), "8": R.hexrgb("c8602c"),
        "1": R.hexrgb("4a463e"), "4": R.hexrgb("eee8d6"), "3": R.hexrgb("d2cab2"), "2": R.hexrgb("a9a18c"),        # hot iron, then linen
        "K": R.hexrgb("cc8a4e"), "O": R.hexrgb("9c5c30"), "R": R.hexrgb("6c3a1e"), "p": R.hexrgb("efe6d0")}     # the fiddle and its bow
RAMPS = {"axe": {"tool_metal": 6, "tool_wood": 6}, "scythe": {"tool_metal": 6, "tool_wood": 6}, "hammer": {"tool_metal": 6, "tool_wood": 6},
         "tongs": {"tool_metal": 6},
         "mug": {"tool_metal": 6}, "spoon": {"tool_metal": 6}, "bread": {"tool_wood": 6}, "dipper": {"tool_metal": 6, "tool_wood": 6},
         "crank": {"tool_metal": 6, "tool_wood": 6}, "broom": {"tool_wood": 6}, "rag": {}, "ladle": {"tool_metal": 6, "tool_wood": 6}, "fiddle": {}, "goad": {"tool_metal": 6, "tool_wood": 1}}
# The engine names a sheet per figure for these even when they match
# (wardrobe.go salemSharedLayers lists the layers it does not).
PER_FIGURE = ("cloak_back", "hair_long")
KNEES, ANKLES = [[4.4, -10.5], [-4.4, -10.5]], [[4.6, -3.0], [-4.6, -3.0]]


def image(px, colours=None):
    im = Image.new("RGBA", (R.CELL, R.CELL))
    p = im.load()
    for (x, y), c in px.items():
        x, y = 48 + x, 26 + y
        if not (0 <= x < R.CELL and 0 <= y < R.CELL):
            raise ValueError("a pixel at %s is off the cell" % ((x, y),))
        p[x, y] = (colours[c] if colours else c) + (255,)
    return im


def sheet(cells):
    """(the packed sheet, [x, y, w, h, left, top] for each cell): the cell's art
    is at x, y on the sheet and left, top in the cell. An empty cell is the clear
    pixel at 0, 0."""
    cuts, where = {}, []
    for im in cells:
        box = im.getbbox()
        if box is None:
            where.append(None)
            continue
        cut = im.crop(box)
        key = (cut.size, cut.tobytes())
        cuts.setdefault(key, cut)
        where.append((key, box))
    at, x, y, row = {}, 2, 0, 1                              # 1 px clear between pictures
    for key, cut in sorted(cuts.items(), key=lambda kv: (-kv[1].height, -kv[1].width, kv[0][1])):
        if x + cut.width > SHEET_W:
            x, y, row = 0, y + row + 1, 0
        at[key] = (x, y)
        x, row = x + cut.width + 1, max(row, cut.height)
    out = Image.new("RGBA", (SHEET_W, y + row))
    for key, cut in cuts.items():
        out.paste(cut, at[key])
    return out, [[0, 0, 1, 1, 0, 0] if w is None else [*at[w[0]], w[1][2] - w[1][0], w[1][3] - w[1][1], w[1][0], w[1][1]] for w in where]


def cell_image(outdir, rig, path, n):
    """Cell n of a packed sheet, whole."""
    x, y, w, h, left, top = rig["sheets"][path][n]
    im = Image.new("RGBA", (R.CELL, R.CELL))
    im.paste(Image.open(os.path.join(outdir, path)).convert("RGBA").crop((x, y, x + w, y + h)), (left, top))
    return im


def save_pair(outdir, rig, folder, name, straight, curved):
    os.makedirs(os.path.join(outdir, folder), exist_ok=True)
    entry = {"sheet": "%s/%s.png" % (folder, name)}
    (im, rig["sheets"][entry["sheet"]]), (im_c, cells_c) = sheet(straight), sheet(curved)
    im.save(os.path.join(outdir, entry["sheet"]), optimize=True)
    path = os.path.join(outdir, "%s/%s_curved.png" % (folder, name))
    if name in PER_FIGURE or any(a.tobytes() != b.tobytes() for a, b in zip(straight, curved)):
        entry["curved"] = "%s/%s_curved.png" % (folder, name)
        rig["sheets"][entry["curved"]] = cells_c
        im_c.save(path, optimize=True)
    elif os.path.exists(path):
        os.remove(path)
    return entry


def rel(p):
    """A grid point from the ground point under the feet."""
    return [round(p[0] - 15.5, 2), round(p[1] - 63, 2)]


def points(fr, name):
    hands = [rel(h) for h in fr.hands] or [[12.0, -27.0 + fr.drop], [-12.0, -27.0 + fr.drop]]
    if len(hands) == 1:
        hands.append(hands[0])
    out = {"hands": hands[:2], "head": rel((15.5 + fr.lean, 12 + fr.drop)), "crown": rel((15.5 + fr.lean, fr.drop)),
           "knees": KNEES, "ankles": ANKLES}
    if fr.tool:
        out["tool"] = rel(fr.tool)
    elif name == "north_chop":
        out["tool"] = [0.0, -24.0]
    return out


def pack(outdir):
    cat = F.catalogue()
    cells = {"straight": [], "curved": []}
    seen, props, table, pts = {}, {}, {}, {"straight": {}, "curved": {}}
    for name, frames in cat.items():
        kind = F.PROP.get(name.split("_")[1])
        entry = {"frames": []}
        if kind and not any(m.prop for m, _, _ in frames):
            kind = None
        if kind:
            entry["prop"] = kind
        for fig in pts:
            pts[fig][name] = []
        for man, woman, ms in frames:
            c = F.cut(man, woman)
            key = repr([sorted((k, sorted(v.items())) for k, v in c[fig].items()) for fig in ("straight", "curved")])
            if key not in seen:
                seen[key] = len(cells["straight"])
                for fig in cells:
                    cells[fig].append(c[fig])
            f = {"cell": seen[key], "ms": ms}
            if kind:
                poses = props.setdefault(kind, [])
                f["prop"] = {"pose": len(poses), "x": 0, "y": 0}
                if name.startswith("north"):
                    f["prop"]["behind"] = True
                poses.append((man.prop, woman.prop))
            entry["frames"].append(f)
            pts["straight"][name].append(points(man, name))
            pts["curved"][name].append(points(woman, name))
        table[name] = entry
    rig = {"cell": R.CELL, "ground": [R.CX, R.FEET], "figures": ["straight", "curved"], "layers": {}, "props": {}, "sheets": {},
           "animations": table, "points": pts}
    missing = set(cells["straight"][0]) - set(ORDER)
    if missing:
        raise ValueError("layers with no place in ORDER: %s" % sorted(missing))
    for layer in ORDER:
        rig["layers"][layer] = save_pair(outdir, rig, "layers", layer, *([image(c.get(layer, {})) for c in cells[fig]]
                                                                         for fig in ("straight", "curved")))
    for kind, poses in props.items():
        entry = save_pair(outdir, rig, "props", kind, *([image(p[i], TOOL) for p in poses] for i in (0, 1)))
        rig["props"][kind] = {**entry, "cell_size": R.CELL, "ramps": RAMPS[kind]}
    # The empty rows above the tallest standing head, its hat on.
    idle = [f["cell"] for name, a in table.items() if name.endswith("_idle") for f in a["frames"]]
    rig["head_room"] = min(26 + y for fig in cells for n in idle for layer in cells[fig][n].values() for _, y in layer)
    with open(os.path.join(outdir, "rig.json"), "w", encoding="utf-8", newline="\n") as fh:
        json.dump(rig, fh, separators=(",", ":"))
        fh.write("\n")
    print("%d cells, %d animations, props %s; per figure: %s" % (len(cells["straight"]), len(table), {k: len(v) for k, v in props.items()},
          [k for k, v in rig["layers"].items() if "curved" in v]))


if __name__ == "__main__":
    pack(sys.argv[1] if len(sys.argv) > 1 else ".")
