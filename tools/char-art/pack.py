"""Pack the character rig (LLM-966) into game sheets and the rig table.

    python tools/char-art/pack.py OUTDIR

Writes, under OUTDIR:

  layers/<layer>.png         one sheet per wardrobe layer (layers.ORDER), the
                             straight figure, in the palette-swap placeholder
                             ramps.
  layers/<layer>_curved.png  the curved figure's sheet, only for a layer whose
                             art differs between the figures (hair and shoes
                             come out the same; the body and clothes differ).
  props/<tool>.png           one sheet per held tool, in the tool placeholder
                             ramps; props/<tool>_curved.png when it differs
                             (the curved figure's hands sit nearer the body).
  rig.json                   the rig table.

Every layer sheet shares one cell layout: CELL px cells, COLUMNS per row,
cell n at column n % COLUMNS, row n // COLUMNS. A pose that recurs (the pick
and reach return to idle) is drawn once and its cell reused. A prop sheet
has the same full-size cells, one per distinct tool pose; a tool's curved
sheet numbers its poses the same way, so one table serves both figures.

rig.json, in the shape of client/scripts/farmer_rig.gd:

  cell, columns          the cell size and sheet width in cells
  ground                 [x, y] of the ground point under the feet, cell px
  figures                ["straight", "curved"]
  layers                 {layer: {"sheet": file, "curved": file?}}
  props                  {tool: {"sheet": file, "curved": file?, "cell_size",
                          "ramps"}}
  animations             {"<facing>_<name>": {"prop"?: tool, "frames": [{cell,
                          ms, "prop"?: {pose, x, y, behind?}}]}}; ms 0 holds
                          the frame. South, north and east only: west is east
                          mirrored, as the client derives it.
  points                 {figure: {animation: [per frame {hands, head, crown,
                          knees, ankles, tool?}]}}: each point [x, y] in cell
                          px from the ground point (+y down), read off the pose
                          the frame was drawn from: joint positions (ankles are
                          the ankle joints, about 3 px above the sole), the
                          crown the head's top edge, tool the held tool's
                          working point (axe edge, hammer face, scythe tip,
                          mug rim). These are continuous coordinates about
                          the cell's centre line, so a west frame (east
                          mirrored) negates x. This replaces the points
                          work_aim.gd measured off the Mana Seed sheets.
"""
import json
import math
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import layers as L       # noqa: E402
import poses as P        # noqa: E402
import rig as R          # noqa: E402
import tools as T        # noqa: E402
import work_poses as W   # noqa: E402

COLUMNS = 8
WALK_MS = 135
FACINGS = ("south", "north", "east")
# pose.extra keys that change only the held tool, not the body's art.
TOOL_KEYS = ("tool", "tool_behind", "blade")


def animations():
    """[(animation name, [(pose, ms), ...])] for every animation the rig
    plays, straight figure."""
    out = []
    for f in FACINGS:
        out.append((f + "_idle", [(P.idle(f), 0)]))
    for f in FACINGS:
        out.append((f + "_walk", [(P.walk(f, i), WALK_MS) for i in range(6)]))
    for name, (fn, facings) in W.ANIMATIONS.items():
        for f in facings:
            out.append((f + "_" + name, fn(f)))
    return out


def _round(v):
    return round(v, 3)


def body_key(pose):
    """What the body and clothing layers are drawn from: two frames with the
    same key draw the same cell."""
    return (pose.facing,
            # Exact joint values: rounding here could merge two poses that
            # draw differently (as_figure moves a joint either side of the
            # chest a different way).
            tuple(sorted((k, x, y) for k, (x, y) in pose.j.items())),
            tuple(sorted(pose.depth.items())),
            tuple(sorted((k, str(v)) for k, v in pose.extra.items() if k not in TOOL_KEYS)))


def tool_key(pose):
    return (body_key(pose)[:3], tuple(sorted((k, str(pose.extra[k])) for k in TOOL_KEYS if k in pose.extra)))


def rel(p):
    return [_round(p[0] - R.CX), _round(p[1] - R.FEET)]


def points(pose, tool_point):
    j = pose.j
    out = {
        "hands": [rel(j["ha_l"]), rel(j["ha_r"])],
        "head": rel(j["head"]),
        # The crown: the head's top edge (rig.part_shape draws the head 10 px
        # tall about its centre).
        "crown": rel((j["head"][0], j["head"][1] - 10.0)),
        "knees": [rel(j["kn_l"]), rel(j["kn_r"])],
        "ankles": [rel(j["an_l"]), rel(j["an_r"])],
    }
    if tool_point is not None:
        out["tool"] = rel(tool_point)
    return out


def sheet(cells):
    rows = math.ceil(len(cells) / COLUMNS)
    out = Image.new("RGBA", (R.CELL * COLUMNS, R.CELL * rows), (0, 0, 0, 0))
    for n, im in enumerate(cells):
        out.alpha_composite(im, ((n % COLUMNS) * R.CELL, (n // COLUMNS) * R.CELL))
    return out


def save_pair(folder, name, straight, curved, outdir):
    """Write name.png, and name_curved.png when the curved sheet differs.
    The entry for rig.json."""
    os.makedirs(os.path.join(outdir, folder), exist_ok=True)
    entry = {"sheet": folder + "/" + name + ".png"}
    straight.save(os.path.join(outdir, entry["sheet"]))
    curved_path = folder + "/" + name + "_curved.png"
    if straight.tobytes() != curved.tobytes():
        entry["curved"] = curved_path
        curved.save(os.path.join(outdir, curved_path))
    elif os.path.exists(os.path.join(outdir, curved_path)):
        # A repack where the figures now match: drop the old curved sheet.
        os.remove(os.path.join(outdir, curved_path))
    return entry


def pack(outdir):
    anims = animations()

    # The cell layout and the prop pose numbering, from the straight figure.
    cells, cell_of = [], {}
    tool_poses, tool_pose_of = {}, {}
    table = {}
    for name, frames in anims:
        entry = {"frames": []}
        for pose, ms in frames:
            k = body_key(pose)
            if k not in cell_of:
                cell_of[k] = len(cells)
                cells.append(pose)
            f = {"cell": cell_of[k], "ms": ms}
            kind = pose.extra.get("tool")
            if kind:
                entry["prop"] = kind
                tk = tool_key(pose)
                poses = tool_poses.setdefault(kind, [])
                if tk not in tool_pose_of:
                    tool_pose_of[tk] = len(poses)
                    poses.append(pose)
                f["prop"] = {"pose": tool_pose_of[tk], "x": 0, "y": 0}
                if pose.extra.get("tool_behind"):
                    f["prop"]["behind"] = True
            entry["frames"].append(f)
        table[name] = entry

    rig = {"cell": R.CELL, "columns": COLUMNS, "ground": [R.CX, R.FEET], "figures": list(R.FIGURES),
           "layers": {}, "props": {}, "animations": table, "points": {}}

    # Each layer's cells, per figure.
    drawn = {fig: {name: [] for name, _ in L.ORDER} for fig in R.FIGURES}
    for n, base in enumerate(cells):
        for fig in R.FIGURES:
            pose = R.as_figure(base, fig)
            for name, fn in L.ORDER:
                drawn[fig][name].append(fn(pose))
            R.forget(pose)
        print("cell %d/%d" % (n + 1, len(cells)), flush=True)
    for name, _ in L.ORDER:
        rig["layers"][name] = save_pair("layers", name, sheet(drawn["straight"][name]),
                                        sheet(drawn["curved"][name]), outdir)

    # Each tool's poses, per figure.
    for kind, poses in tool_poses.items():
        by_fig = {fig: sheet([T.draw(R.as_figure(p, fig))[0] for p in poses]) for fig in R.FIGURES}
        entry = save_pair("props", kind, by_fig["straight"], by_fig["curved"], outdir)
        entry["cell_size"] = R.CELL
        entry["ramps"] = T.RAMPS[kind]
        rig["props"][kind] = entry

    # The points, per figure and frame.
    for fig in R.FIGURES:
        per = {}
        for name, frames in anims:
            per[name] = []
            for pose, _ in frames:
                fitted = R.as_figure(pose, fig)
                per[name].append(points(fitted, T.draw(fitted)[1] if fitted.extra.get("tool") else None))
        rig["points"][fig] = per

    with open(os.path.join(outdir, "rig.json"), "w", encoding="utf-8", newline="\n") as fh:
        json.dump(rig, fh, indent=1)
        fh.write("\n")
    print("%d cells, %d animations, props %s" % (len(cells), len(table),
          {k: len(v) for k, v in tool_poses.items()}))


if __name__ == "__main__":
    out = sys.argv[1] if len(sys.argv) > 1 else "."
    os.makedirs(out, exist_ok=True)
    pack(out)
