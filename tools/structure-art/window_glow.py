"""Paints the light each lit building throws at night (LLM-1343):
client/assets/structures/<sheet>-glow.png, the texture of one Godot light
(client/scripts/window_light.gd), white with its strength in alpha, worked out
from the building's own plan and lit picture. The roof and the far side stay
dark: the plain round light the buildings had before lit them too, and read as
a disc round the house.

    python tools/structure-art/window_glow.py                          # every building
    python tools/structure-art/window_glow.py --building meeting_house # one of them
    python tools/structure-art/window_glow.py --out DIR                # elsewhere (prototypes)
    python tools/structure-art/window_glow.py --check                  # fresh paints, the client's table

Four parts, the strongest at each pixel:
  - what the lit frame paints differently from the day one (the panes, the
    lantern's horn, the warm sills, the crack under the door), so the painted
    firelight shows in the dark; read off the sheet, so whatever stands in
    front of a window hides its light too;
  - a soft halo on the wall round the bright part of that, cut off at the eaves;
  - a patch on the ground out from each ground-floor window, widening and dying
    away as it goes, and a thin one at the foot of the door;
  - round the lantern by the door, where there is one, a glow on the wall behind
    it and a pool on the ground under it.

<sheet>-door-glow.png, for a building whose door swings (building_doors.gd), is
the light through the open door: the doorway and the ground before it.

Run it after a building's painter: it reads the sheets that painter wrote.
"""

import argparse
import os
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

import house
import inn
import ironmaster_cottage
import meeting_house
import mill
import tavern
import workshop

ART = inn.OUT_DIR
CLIENT = os.path.join(inn.B.ROOT, "client", "scripts", "window_light.gd")
DENSITY = 2
PAD = 48                # pack px round the building's frame: the ground light runs past it

# The look Jeff picked (B, 2026-12-15), its patches a little brighter at the wall
# and narrower after the designer's review. GROUND: a patch's strength at the wall;
# CARRY: how far it runs (ground px) from a window whose head is at HEAD, a
# taller one further; SPREAD: how much it widens for each px out; HALO, HALO_R:
# the wall's glow round an opening, and how far it reaches (pack px).
GROUND, CARRY, HEAD, SPREAD = 0.74, 30.0, 26.0, 0.42
HALO, HALO_R = 0.55, 6.0
CRACK = (0.5, 7.0, 0.1)         # under a shut door: strength, carry, spread
LANTERN = (0.5, 15.0, 0.9)      # the pool under a door lantern, the same
LANTERN_WALL = (0.6, 13.0)      # its glow on the wall behind it: strength, reach (pack px)
OPEN_DOOR = (0.8, 30.0, 0.45)   # out of an open one, the same
DOORWAY = (0.28, 0.9)           # the doorway itself at its head and its foot: the fire is low in the room


def outline(f, points):
    return [f(s, h) for s, h in points]


def box(f, s0, s1, h0, h1):
    return outline(f, ((s0, h0), (s1, h0), (s1, h1), (s0, h1)))


def west_gable(m):
    return outline(m.side(0), ((0, 0), (m.VD, 0), (m.VD, m.E - m.OV), (m.RV, m.E + m.PEAK - m.OV), (0, m.E - m.OV)))


# Each building: its painter; the walls a halo may fall on; the ground-floor
# windows that throw light on the ground, (wall, s, s, head, share of the full
# strength), a wall being "front" (s along u), "east" or "west" (s along v); the
# door's wall; the lantern that hangs by it, (u, h) on the front (the painter's
# lantern()), or None.
def of_house(m):
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - 1.0), west_gable(m)],
                windows=[("front", s0, s1, h1, 1.0) for s0, s1, _h0, h1, _cloth in m.WINDOWS],
                door={"west": "west", "south": "front", "north": None}[m.DOOR_WALL], lantern=None)


def of_meeting_house(m):
    panes = [("front",) + m.LOWER[k] + (m.LOW_H[1], 1.0) for k in (1, 2)]
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - m.OV), box(m.side(m.UW), 0, m.VD, 0, m.E - m.OV)],
                windows=panes + [("east",) + m.END_LOWER[0] + (m.LOW_H[1], 0.6)],
                door="front", lantern=(m.DOOR[1] + 5.0, m.DOOR[2] - 5.0))


def of_inn(m):
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - m.OV), outline(m.side(m.UW), m.gable_outline())],
                windows=[("front", w[0], w[1], w[3], 1.0 - w[5]) for w in m.LOWER]
                + [("east", 9.0, 19.0, 27.0, 0.8), ("east", 42.0, 48.5, 27.0, 0.5)],
                door="front", lantern=(m.DOOR[0] - 4.4, m.DOOR[2] - 4.0))


def of_tavern(m):
    u0, u1, rise = m.XG
    end = m.side(m.UW)
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.G), box(m.front(-m.J), 0, m.UW, m.G, m.E - m.OV),
                       outline(m.front(-m.J), ((u0, m.E - 3.0), (u1, m.E - 3.0), ((u0 + u1) / 2, m.E + rise - m.OV))),
                       box(end, 0, m.VD, 0, m.G),
                       outline(end, ((-m.J, m.G), (m.VD, m.G), (m.VD, m.E), (m.RV, m.E + m.PEAK - m.OV), (-m.J, m.E)))],
                windows=[("front", 3.5, 11.0, 29.0, 0.5), ("front", 17.0, 30.0, 31.0, 1.0), ("front", 36.5, 48.0, 30.0, 1.0),
                         ("east", 26.0, 37.0, 30.0, 0.8)],
                door="front", lantern=(m.DOOR[0] - 3.4, m.DOOR[2] + 3.0))


def of_workshop(m):
    s0, s1, _h0, h1 = m.WINDOW
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - 1.0),
                       outline(m.side(m.UW), ((0, m.HIGH), (m.VD, m.HIGH), (m.VD, m.E), (m.RV, m.E + m.PEAK - m.OV), (0, m.E)))],
                windows=[("front", s0, s1, h1, 1.0)], door="front", lantern=(m.DOOR[1] + 11.0, m.DOOR[2] - 5.0))


def of_mill(m):
    u0, u1, out, foot = m.LUCAM
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - m.OV), outline(m.gable(0), m.end_outline()),
                       box(m.front(-out), u0, u1, foot, m.E)],
                windows=[("front", w[0], w[1], w[3], 1.0) for w in m.LOWER], door="front", lantern=(m.DOOR[1] + 4.6, m.DOOR[2] - 4.0))


def of_cottage(m):
    s0, s1, _h0, h1 = m.WINDOW
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - 1.0)], windows=[("front", s0, s1, h1, 1.0)], door="front", lantern=None)


BUILDINGS = {"meeting_house": (meeting_house, of_meeting_house), "tavern": (tavern, of_tavern), "inn": (inn, of_inn),
             "workshop": (workshop, of_workshop), "mill": (mill, of_mill), "ironmaster_cottage": (ironmaster_cottage, of_cottage)}
BUILDINGS.update({name: (house, of_house) for name in house.HOUSES})


def canvas(m):
    return (m.FW + 2 * PAD) * DENSITY, (m.FH + 2 * PAD) * DENSITY


def soft(values, radius):
    """`values` (0..1) blurred by `radius` pack px."""
    img = Image.fromarray(np.uint8(np.clip(values, 0, 1) * 255 + 0.5), "L")
    return np.asarray(img.filter(ImageFilter.GaussianBlur(radius * DENSITY)), float) / 255.0


def mask(m, polygons):
    img = Image.new("L", canvas(m), 0)
    d = ImageDraw.Draw(img)
    for points in polygons:
        d.polygon([((x + PAD) * DENSITY, (y + PAD) * DENSITY) for x, y in points], fill=255)
    return np.asarray(img, float) / 255.0


def lit_paint(name, m):
    """What the lit frame paints over the day one, and how bright it is, 0..1."""
    sheet = Image.open(os.path.join(ART, name + ".png")).convert("RGBA")
    w, h = m.FW * DENSITY, m.FH * DENSITY
    if sheet.size != (2 * w, h):
        sys.exit("%s: the sheet is %dx%d, not a day and a lit frame of %dx%d" % ((name,) + sheet.size + (w, h)))
    day, lit = (np.asarray(sheet.crop((k * w, 0, (k + 1) * w, h)), float) for k in (0, 1))
    shown = lit[..., 3] > 0
    day, lit = day[..., :3], lit[..., :3]
    changed = shown & (lit.sum(2) > day.sum(2))
    if not changed.any():
        sys.exit("%s: nothing in the lit frame is brighter than in the day one" % name)
    out = np.zeros((2,) + canvas(m)[::-1])
    at = (slice(PAD * DENSITY, PAD * DENSITY + h), slice(PAD * DENSITY, PAD * DENSITY + w))
    out[0][at] = changed
    out[1][at] = changed * lit.max(2) / 255.0
    return out


def ground(m):
    """The ground point (u, v) under each pixel: the painter's gp() the other
    way round."""
    (x0, y0), (xu, yu), (xv, yv) = m.gp(0, 0), m.gp(1, 0), m.gp(0, 1)
    ax, ay, bx, by = xu - x0, yu - y0, xv - x0, yv - y0
    w, h = canvas(m)
    ys, xs = np.mgrid[0:h, 0:w]
    dx, dy = (xs + 0.5) / DENSITY - PAD - x0, (ys + 0.5) / DENSITY - PAD - y0
    det = ax * by - ay * bx
    return (dx * by - dy * bx) / det, (ax * dy - ay * dx) / det


def away(m, point):
    """How far each pixel is from a point of the frame, pack px."""
    w, h = canvas(m)
    ys, xs = np.mgrid[0:h, 0:w]
    return np.hypot((xs + 0.5) / DENSITY - PAD - point[0], (ys + 0.5) / DENSITY - PAD - point[1])


def patch(m, wall, s0, s1, strength, carry, spread):
    """Light on the ground out from an opening s0 to s1 along its wall."""
    u, v = ground(m)
    along, out = {"front": (u, -v), "east": (v, u - m.UW), "west": (v, -u)}[wall]
    ahead = np.maximum(out, 0.0)
    half = (s1 - s0) / 2 + spread * ahead
    edge = 1.6 + 0.30 * ahead          # sharp at the wall, softer further out
    across = np.clip((half + edge - np.abs(along - (s0 + s1) / 2)) / (2 * edge), 0, 1)
    across = across * across * (3 - 2 * across)
    thin = np.sqrt((s1 - s0) / (2 * half))       # the same light over more ground
    return np.where(out > 0, strength * across * thin * np.exp(-(ahead / carry) ** 2), 0.0)


def picture(light):
    """The light as a texture cut to what it lights, and where its corner was."""
    alpha = np.uint8(soft(light, 0.4) * 255 + 0.5)
    alpha[alpha < 2] = 0
    ys, xs = np.nonzero(alpha)
    x0, y0, x1, y1 = xs.min(), ys.min(), xs.max() + 1, ys.max() + 1
    img = Image.new("RGBA", (int(x1 - x0), int(y1 - y0)), (255, 255, 255, 0))
    img.putalpha(Image.fromarray(alpha[y0:y1, x0:x1], "L"))
    return img, (int(x0), int(y0))


def swings(name):
    return os.path.exists(os.path.join(ART, name + "-door.png"))


def paint(name):
    """Each texture of a building's light: file name -> (picture, its left top
    corner from the anchor in world px)."""
    m, plan_of = BUILDINGS[name]
    if m is house:
        house.use(name)
    plan = plan_of(m)
    changed, bright = lit_paint(name, m)
    wall_mask = soft(mask(m, plan["walls"]), 0.4)
    halo = soft(bright, HALO_R)
    light = np.maximum(soft(changed, 0.3), halo / max(halo.max(), 1 / 255) * HALO * wall_mask)
    for wall, s0, s1, head, share in plan["windows"]:
        light = np.maximum(light, patch(m, wall, s0, s1, GROUND * share, CARRY * head / HEAD, SPREAD))
    if plan["door"]:
        light = np.maximum(light, patch(m, plan["door"], m.DOOR[0] + 1, m.DOOR[1] - 1, *CRACK))
    if plan["lantern"] is not None:
        u, h = plan["lantern"]
        strength, reach = LANTERN_WALL
        light = np.maximum(light, strength * np.exp(-(away(m, m.gp(u, 0, h)) / reach) ** 2) * wall_mask)
        light = np.maximum(light, patch(m, "front", u - 3, u + 3, *LANTERN))
    pictures = {name + "-glow": picture(light)}
    if swings(name):
        s0, s1, head = m.DOOR
        f = m.front(0) if plan["door"] == "front" else m.side(0)
        bands = 12
        doorway = np.zeros(canvas(m)[::-1])
        for k in range(bands):
            t = 1 - (k + 0.5) / bands
            strength = DOORWAY[0] + (DOORWAY[1] - DOORWAY[0]) * t * t
            doorway = np.maximum(doorway, strength * mask(m, [box(f, s0, s1, head * k / bands, head * (k + 1) / bands)]))
        door = np.maximum(soft(doorway, 0.5), patch(m, plan["door"], s0, s1, *OPEN_DOOR))
        pictures[name + "-door-glow"] = picture(door)
    ax, ay = m.ANCHOR_PX
    return {key: (img, (x - PAD * DENSITY - ax, y - PAD * DENSITY - ay)) for key, (img, (x, y)) in pictures.items()}


def rows(name, pictures):
    """The building's lines in window_light.gd."""
    out = ['    "res://assets/structures/%s.png": {' % name]
    for key, field in ((name + "-glow", "glow"), (name + "-door-glow", "door")):
        if key in pictures:
            out.append('        "%s": preload("res://assets/structures/%s.png"), "%s_at": Vector2(%d, %d),' % ((field, key, field) + pictures[key][1]))
    return "\n".join(out + ["    },"])


def check(names):
    """Each texture is what this script paints now, and the client's table has
    it where the art does."""
    ok = True
    client = open(CLIENT, encoding="utf-8").read()
    for name in names:
        pictures = paint(name)
        for key, (img, _at) in pictures.items():
            saved = Image.open(os.path.join(ART, key + ".png")).convert("RGBA")
            if saved.size != img.size or saved.tobytes() != img.tobytes():
                print("%s: the saved light differs from a fresh paint (rerun window_glow.py)" % key)
                ok = False
        if rows(name, pictures) not in client:
            print("window_light.gd: not these lines:\n" + rows(name, pictures))
            ok = False
    return ok


def main():
    parser = argparse.ArgumentParser(description="Paint the light salem's lit buildings throw at night.")
    parser.add_argument("--building", choices=sorted(BUILDINGS), help="only this one")
    parser.add_argument("--out", default=ART, help="where the pictures go (default client/assets/structures)")
    parser.add_argument("--check", action="store_true", help="check the pictures instead of painting them")
    args = parser.parse_args()
    names = [args.building] if args.building else list(BUILDINGS)
    if args.check:
        sys.exit(0 if check(names) else 1)
    os.makedirs(args.out, exist_ok=True)
    for name in names:
        pictures = paint(name)
        for key, (img, _at) in pictures.items():
            img.save(os.path.join(args.out, key + ".png"))
        print(rows(name, pictures))


if __name__ == "__main__":
    main()
