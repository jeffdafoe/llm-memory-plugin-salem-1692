"""The door in a room's near wall (LLM-1233), painted for every room that has
one: the room's own sheet carries the near wall's sill beam with the doorway
cut in it (common.near_wall); the client draws this door in the gap and
swings it as people go through.

    python tools/interior-art/near_door.py            paint the sheets
    python tools/interior-art/near_door.py --check    check them

The near wall is cut away so the room shows, and the door is cut at the same
height: shut, a panel of light weathered oak in a dark outline standing in
the gap (light so it is found: Wendy could not find a darker one), a strap
hinge from the left, a thumb latch at the right; turning, it stands on its
hinge at the beam's cut end, its face, a dark free edge, narrower at the far
end, and a see-through shadow on the floor down and right of it with a little
light spilling in past it.

Two sheets, three frames side by side (shut, half, open), each FRAME room px
at density 2, the doorway's middle at FRAME's x middle and the room's bottom
edge at its bottom:
  near_door.png         the door, opaque, snapped to the palette
  near_door_shade.png   its floor shadow and the light past it, see-through;
                        the client draws it under the door
"""

import argparse
import json
import math
import os
import random
import re
import sys

from PIL import Image, ImageDraw

import common as C
from common import ramp

C.set_density(2)

FRAME = (32, 24)            # room px
ANGLES = (0, 28, 52)        # shut, half, open: degrees in from the beam's line
CUT = 5.0                   # how high the turned door stands, cut like the wall
FLOOR_K = 0.78              # depth on the floor, foreshortened
SHEETS = ("near_door", "near_door_shade")
LAYOUTS = os.path.join(C.ROOT, "engine", "sim", "roomlayout", "layouts.json")
RES = "res://assets/interiors/near_door.png"


def frame(angle, seed=1233):
    """One frame: (the door, its shade)."""
    rnd = random.Random(seed)
    w, h = FRAME
    room = C.Room(w, h)
    by = h - C.NEAR_BEAM
    lx0, lx1 = w / 2 - C.NEAR_GAP / 2, w / 2 + C.NEAR_GAP / 2
    gap = C.NEAR_GAP
    d = C.DENSITY
    shade = Image.new("RGBA", (w * d, h * d), (0, 0, 0, 0))
    a = math.radians(angle)
    hx, hy = lx0, by + 0.4                    # the hinge, at the beam's cut end
    length = gap - 0.4
    fx, fy = hx + length * math.cos(a), hy - length * math.sin(a) * FLOOR_K
    if not angle:
        top = by + 2.6 - CUT - 1.4
        room.rect(lx0 - 0.2, top - 0.4, lx1 + 0.2, by + 2.8, ramp(C.OAK, 0.02))
        room.rect(lx0 + 0.2, top, lx1 - 0.2, by + 2.4, ramp(C.OAK, 0.72))
        room.rect(lx0 + 0.2, top, lx1 - 0.2, top + 0.6, ramp(C.OAK, 0.95))
        for k in range(1, 5):
            px = lx0 + k * gap / 5
            room.rect(px - 0.2, top + 0.4, px + 0.3, by + 2.4, ramp(C.OAK, 0.3))
        sy = top + 2.2
        room.rect(lx0 + 0.2, sy, lx0 + gap * 0.6, sy + 0.8, ramp(C.IRON, 0.3))
        room.rect(lx0 + 0.2, sy, lx0 + gap * 0.6, sy + 0.3, ramp(C.IRON, 0.6))
        room.ellipse(lx0 - 0.9, sy - 0.6, lx0 + 1.3, sy + 1.4, ramp(C.IRON, 0.25))
        room.rect(lx1 - 3.2, top + 2.0, lx1 - 2.3, top + 4.4, ramp(C.IRON, 0.3))
        for nx in (lx0 + 5.5, lx0 + 13.2):
            room.rect(nx, top, nx + 0.8, top + 0.7, ramp(C.OAK, 0.4))
    else:
        # Its shadow on the floor, down and right (light from the upper
        # left), and a little light spilling in past it, never a wedge.
        sd = ImageDraw.Draw(shade)
        sd.polygon([(hx * d, hy * d), (fx * d, fy * d), ((fx + 2.6) * d, (fy + 1.4) * d), ((hx + 2.6) * d, (hy + 0.2) * d)],
                   fill=(10, 6, 4, 110))
        spill = 1.6 + 2.0 * math.sin(a)
        sd.polygon([((hx + 3) * d, by * d), ((lx1 - 0.6) * d, by * d), ((lx1 - 1.6) * d, (by - spill) * d),
                    ((hx + 5) * d, (by - spill * 0.6) * d)], fill=(255, 214, 150, 40))
        far_cut = CUT * 0.78                 # the far end narrower in perspective
        tone = 0.74 - 0.1 * math.sin(a)
        room.poly([(hx, hy - CUT), (fx, fy - far_cut), (fx, fy), (hx, hy)], ramp(C.OAK, tone))
        for k in range(1, 5):
            t = k / 5
            px, py = hx + (fx - hx) * t, hy + (fy - hy) * t
            room.line([(px, py - CUT + (CUT - far_cut) * t + 0.2), (px, py - 0.2)], ramp(C.OAK, tone - 0.3), 0.35)
        room.line([(hx, hy - 1.8), (hx + (fx - hx) * 0.6, hy + (fy - hy) * 0.6 - 1.8)], ramp(C.IRON, 0.25), 0.8)
        room.line([(hx, hy - CUT), (fx, fy - far_cut)], ramp(C.OAK, 0.95), 0.7)
        room.line([(hx, hy), (fx, fy)], ramp(C.OAK, 0.2), 0.45)
        room.poly([(fx, fy - far_cut), (fx + 0.9, fy - far_cut + 0.4), (fx + 0.9, fy + 0.4), (fx, fy)], ramp(C.OAK, 0.22))
        for t in (0.3, 0.62):
            px, py = hx + (fx - hx) * t, hy + (fy - hy) * t - CUT + (CUT - far_cut) * t
            room.rect(px, py, px + 0.8, py + 0.7, ramp(C.OAK, 0.4))
        lx, ly = hx + (fx - hx) * 0.86, hy + (fy - hy) * 0.86 - 2.0
        room.rect(lx - 0.45, ly - 0.9, lx + 0.45, ly + 0.9, ramp(C.IRON, 0.3))
    return C.shrink(room, C.PIECE_PALETTE, outline=0.25), shade


def sheets():
    """{name: sheet}: the frames side by side."""
    w, h = FRAME
    d = C.DENSITY
    door = Image.new("RGBA", (w * d * len(ANGLES), h * d), (0, 0, 0, 0))
    shade = Image.new("RGBA", door.size, (0, 0, 0, 0))
    for i, angle in enumerate(ANGLES):
        f, s = frame(angle)
        door.paste(f, (i * w * d, 0))
        shade.paste(s, (i * w * d, 0))
    return {"near_door": door, "near_door_shade": shade}


def off_bottom(path=LAYOUTS):
    """The near doors (plan_doors' plans) whose square is not on the plan's
    bottom row or whose feet are not on it: the client draws the near door at
    the room's bottom edge, so a door anywhere else would be drawn where it
    is not."""
    bad = []
    for plan in json.load(open(path, encoding="utf-8"))["rooms"]:
        door = plan["door"]
        if door.get("leads") == "common" or plan.get("art") == "tent":
            continue
        rows = len(plan["grid"])
        sq, at = door["square"], door["at"]
        if sq[1] != rows - 1 or not (rows - 1) * 16 <= at[1] <= rows * 16:
            bad.append((plan.get("art") or plan["structure_id"], sq, at))
    return bad


def plan_doors(path=LAYOUTS):
    """{ROOMS key: door x} for every floor plan whose door is on its bottom
    edge and leads out of the room it is in — the street door of a common
    room or home, a guest room's door to the hall — keyed as the client keys
    the room's art: a structure's own plan by its id, a house type's or a room
    upstairs' by its art. The tent's flap is not a door and is left out."""
    out = {}
    for plan in json.load(open(path, encoding="utf-8"))["rooms"]:
        door = plan["door"]
        if door.get("leads") == "common" or plan.get("art") == "tent":
            continue
        key = plan.get("art") or plan["structure_id"]
        out[key] = door["at"][0]
    return out


def entry_near_doors(path=C.ROOMS_GD):
    """The ROOMS keys of interior_rooms.gd whose entry names the near door."""
    text = open(path, encoding="utf-8").read()
    text = text[text.index("const ROOMS := {"):]
    keys = []
    for m in re.finditer(r'\n    "([^"]+)": \{(.*?)\n    \},', text, re.S):
        if re.search(r'^        "near_door": "%s",?$' % re.escape(RES), m.group(2), re.M):
            keys.append(m.group(1))
    return sorted(keys)


def check(out_dir):
    ok = True
    fresh = sheets()
    w, h = FRAME
    for name in SHEETS:
        saved = Image.open(os.path.join(out_dir, name + ".png")).convert("RGBA")
        if saved.size != fresh[name].size or saved.tobytes() != fresh[name].tobytes():
            print("%s: the saved sheet differs from a fresh paint (rerun near_door.py)" % name)
            ok = False
        if saved.size != (w * C.DENSITY * len(ANGLES), h * C.DENSITY):
            print("%s: %dx%d, not %d frames of %dx%d room px at density %d" % ((name,) + saved.size + (len(ANGLES), w, h, C.DENSITY)))
            ok = False
    # Every frame holds the door inside its doorway's width.
    door = fresh["near_door"]
    for i in range(len(ANGLES)):
        box = door.crop((i * w * C.DENSITY, 0, (i + 1) * w * C.DENSITY, h * C.DENSITY)).getbbox()
        if box is None:
            print("near_door frame %d is empty" % i)
            ok = False
    plans = plan_doors()
    if plans != C.NEAR_DOORS:
        print("common.NEAR_DOORS %s is not the floor plans' bottom-edge doors %s" % (C.NEAR_DOORS, plans))
        ok = False
    for key, sq, at in off_bottom():
        print("%s: the door (square %s, at %s) is not on the plan's bottom row" % (key, sq, at))
        ok = False
    entries = entry_near_doors()
    if entries != sorted(C.NEAR_DOORS):
        print("interior_rooms.gd names the near door in %s, not in exactly %s" % (entries, sorted(C.NEAR_DOORS)))
        ok = False
    print("near_door: ok" if ok else "near_door: FAILED")
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint the door in a room's near wall.")
    parser.add_argument("--out", default=C.OUT_DIR)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.check:
        sys.exit(0 if check(args.out) else 1)
    for name, im in sheets().items():
        im.save(os.path.join(args.out, name + ".png"))
        print("painted", name)


if __name__ == "__main__":
    main()
