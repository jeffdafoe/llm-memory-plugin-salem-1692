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

The Bloomery (LLM-1479) is an open shed with no windows: its light is its
furnace's, out of the mouth onto the yard (furnace_glow). <sheet>-haze-glow.png
is the same fire in the smoke that hangs before the shed (haze_glow): the first
one is cut to the shed's shape, which would show on the smoke as a stencil.

Run it after a building's painter: it reads the sheets that painter wrote.
"""

import argparse
import os
import random
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

import bloomery
import house
import inn
import ironmaster_cottage
import meeting_house
import mill
import painted_house
import tavern
import workshop

ART = painted_house.OUT_DIR
CLIENT = os.path.join(painted_house.SCRIPTS, "window_light.gd")
DENSITY = 2
WINDOW_PAD, FURNACE_PAD = 48, 76     # pack px round the building's frame: the ground light runs past it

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
# door's wall ("porch": the front of a porch that stands m.PORCH before the front); the lantern that hangs by it, (u, h) on the front (the painter's
# lantern()), or None.
def of_house(m):
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E - 1.0), west_gable(m)],
                windows=[("front", s0, s1, h1, 1.0) for s0, s1, _h0, h1, _cloth in m.WINDOWS],
                door={"west": "west", "south": "front", "north": None}[m.DOOR_WALL], lantern=None)


def of_meeting_house(m):
    # The two lower windows by the door and the one in the east end.
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E), box(m.side(m.UW), 0, m.VD, 0, m.E)],
                windows=[("front", m.along(186), m.along(222), 40.0, 1.0), ("front", m.along(445), m.along(482), 40.0, 0.85), ("east", 18.0, 37.0, 40.0, 0.6)],
                door="front", lantern=(m.along(406), 30.0))


def of_inn(m):
    # The common room's two windows and the one in the west end. The dormer has its painted light only.
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E), box(m.side(0), 0, m.VD, 0, m.E)],
                windows=[("front", 25.5, 34.5, 32.0, 0.8), ("front", 109.0, 118.0, 32.0, 1.0), ("west", 13.0, 22.5, 31.0, 0.5)],
                door="front", lantern=(m.DOOR[1] + 7.0, 23.0))


def of_tavern(m):
    p0, p1 = m.PORCH_U
    porch, end = m.front(-m.PORCH), m.side(m.UW)
    # The two lights of the taproom's window, the small room's by the barrels, the end wall's.
    return dict(walls=[box(m.front(0), 0, m.UW, 0, m.E), box(porch, p0, p1, 0, m.E - 4.0),
                       outline(porch, ((p0, m.E - 4.0), (p1, m.E - 4.0), ((p0 + p1) / 2, m.E + 22.0))), box(end, 0, m.VD, 0, m.E)],
                windows=[("front", 75.5, 97.5, 35.0, 1.0), ("front", 20.5, 33.0, 34.0, 0.8), ("east", 19.0, 31.0, 32.0, 0.6)],
                door="porch", lantern=(m.DOOR[1] + 5.5, 28.0))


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
BUILDINGS["bloomery"] = (bloomery, None)      # its own light (furnace_glow)


def pad(m):
    return FURNACE_PAD if m is bloomery else WINDOW_PAD


def canvas(m):
    return (m.FW + 2 * pad(m)) * DENSITY, (m.FH + 2 * pad(m)) * DENSITY


def soft(values, radius):
    """`values` (0..1) blurred by `radius` pack px."""
    img = Image.fromarray(np.uint8(np.clip(values, 0, 1) * 255 + 0.5), "L")
    return np.asarray(img.filter(ImageFilter.GaussianBlur(radius * DENSITY)), float) / 255.0


def mask(m, polygons):
    img = Image.new("L", canvas(m), 0)
    d = ImageDraw.Draw(img)
    for points in polygons:
        d.polygon([((x + pad(m)) * DENSITY, (y + pad(m)) * DENSITY) for x, y in points], fill=255)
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
    at = (slice(pad(m) * DENSITY, pad(m) * DENSITY + h), slice(pad(m) * DENSITY, pad(m) * DENSITY + w))
    out[0][at] = changed
    out[1][at] = changed * lit.max(2) / 255.0
    return out


def art(m):
    """Where the Bloomery's day frame is painted, 0..1."""
    sheet = Image.open(os.path.join(ART, "bloomery.png")).convert("RGBA")
    out = np.zeros(canvas(m)[::-1])
    w, h = m.FW * DENSITY, m.FH * DENSITY
    out[pad(m) * DENSITY:pad(m) * DENSITY + h, pad(m) * DENSITY:pad(m) * DENSITY + w] = np.asarray(sheet.crop((0, 0, w, h)))[..., 3] > 200
    return out


def ground(m):
    """The ground point (u, v) under each pixel: the painter's gp() the other
    way round."""
    (x0, y0), (xu, yu), (xv, yv) = m.gp(0, 0), m.gp(1, 0), m.gp(0, 1)
    ax, ay, bx, by = xu - x0, yu - y0, xv - x0, yv - y0
    w, h = canvas(m)
    ys, xs = np.mgrid[0:h, 0:w]
    dx, dy = (xs + 0.5) / DENSITY - pad(m) - x0, (ys + 0.5) / DENSITY - pad(m) - y0
    det = ax * by - ay * bx
    return (dx * by - dy * bx) / det, (ax * dy - ay * dx) / det


def away(m, point):
    """How far each pixel is from a point of the frame, pack px."""
    w, h = canvas(m)
    ys, xs = np.mgrid[0:h, 0:w]
    return np.hypot((xs + 0.5) / DENSITY - pad(m) - point[0], (ys + 0.5) / DENSITY - pad(m) - point[1])


def patch(m, wall, s0, s1, strength, carry, spread):
    """Light on the ground out from an opening s0 to s1 along its wall."""
    u, v = ground(m)
    along, out = {"front": (u, -v), "porch": (u, -v - getattr(m, "PORCH", 0.0)), "east": (v, u - m.UW), "west": (v, -u)}[wall]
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


# The Bloomery's light, the look Jeff picked (2026-12-22). FIRE: the fire's strength on the ground at the mouth, how far it carries
# (ground px) and how sharply it keeps to the front (the power of the cosine
# off the way the mouth faces). ASIDE: how much sooner it dies to either side. FACE: its glow on the stones round the mouth,
# strength and reach (pack px). UNDER: what comes back off the stones and the
# roof's underside onto the floor and out of the open sides, strength and reach
# (ground px). RAGGED: how unevenly the fire carries, a share of its reach, and
# how patchy it lies on rough ground, a share of its strength.
FIRE = (1.0, 44.0, 0.9)
ASIDE = 1.5
FACE = (0.66, 12.0)
UNDER = (0.58, 31.0)
RAGGED = (0.2, 0.14)
# The fire in the smoke about the shed: strength and reach (pack px), and how
# much flatter than round it is.
HAZE = (0.8, 33.0, 0.8)


def blockers(m):
    """What stands before the fire and throws a shadow: the ground point, how
    far across it is, how much it hides and how far its shadow runs before the
    light has closed in again (ground px): the front posts, the ore heap, the
    anvil on its stump."""
    return [((0.7, 0.0), 0.9, 0.8, 16.0), ((m.UW / 2, 0.0), 0.9, 0.85, 16.0), ((8.5, -7.5), 3.6, 0.32, 7.0), ((38.0, -7.0), 2.2, 0.6, 9.0)]


def smooth_noise(x, seed):
    """-1..1, wandering, a new value each whole step of x."""
    values = np.random.RandomState(seed).uniform(-1, 1, 512)
    k = np.floor(x).astype(int)
    t = x - k
    t = t * t * (3 - 2 * t)
    return values[k % 512] * (1 - t) + values[(k + 1) % 512] * t


def ground_noise(u, v, step, seed):
    """-1..1 over the ground, patches about `step` px across."""
    x, y = u / step, v / step
    row = np.floor(y).astype(int)
    t = y - row
    t = t * t * (3 - 2 * t)
    values = np.random.RandomState(seed).uniform(-1, 1, (64, 64))
    col = np.floor(x).astype(int)
    s = x - col
    s = s * s * (3 - 2 * s)

    def at(r):
        return values[r % 64, col % 64] * (1 - s) + values[r % 64, (col + 1) % 64] * s
    return at(row) * (1 - t) + at(row + 1) * t


def firelight(m):
    """The fire on the ground before the mouth: strongest along the way it
    faces, ragged at its edge, the posts and heaps throwing shadows through it."""
    strength, carry, facing = FIRE
    m0, m1, _crown = m.MOUTH
    u, v = ground(m)
    out = m.FURNACE[2] - v
    mid = (m0 + m1) / 2
    angle = np.arctan2(u - mid, np.maximum(out, 1e-3))
    reach = carry * (1 + RAGGED[0] * (0.7 * smooth_noise(angle * 2.6 + 40, 1475) + 0.3 * smooth_noise(angle * 7.0 + 80, 1476)))
    seen = np.zeros(u.shape)
    samples = 15
    for s in np.linspace(m0 + 1, m1 - 1, samples):
        clear = np.ones(u.shape)
        du, dv = u - s, v - m.FURNACE[2]
        long = np.maximum(np.hypot(du, dv), 1e-3)
        for (bu, bv), r, hides, runs in blockers(m):
            pu, pv = bu - s, bv - m.FURNACE[2]
            along = (pu * du + pv * dv) / long
            off = np.abs(pu * dv - pv * du) / long
            past = np.maximum(long - along - r * 0.5, 0)
            behind = np.clip(past / 1.5, 0, 1) * np.exp(-past / runs) * (along > 0)
            edge = 0.5 + 0.12 * past                 # softer the further it runs
            clear *= 1 - hides * behind * np.clip((r + edge - off) / (2 * edge), 0, 1)
        seen += clear / samples
    r = np.hypot(ASIDE * np.maximum(np.abs(u - mid) - (m1 - m0) / 2, 0), out)
    patchy = 1 + RAGGED[1] * ground_noise(u + 200, v + 200, 5.0, 1477) * np.clip(r / 14, 0, 1)
    turned = np.cos(angle) ** facing
    # Soft where it leaves the stones, so the mouth's line is no hard cut.
    leaves = np.clip(out / 1.2, 0, 1)
    return strength * seen * turned * patchy * np.exp(-(r / reach) ** 1.6) * leaves


def furnace_glow(m):
    """The Bloomery's light, 0..1: the fire on the ground, on the stones round
    its mouth and, thin, under the roof; the roof and the stack hide it."""
    changed, _bright = lit_paint("bloomery", m)
    fr, _ea = m.furnace_maps()
    m0, m1, crown = m.MOUTH
    mouth = fr((m0 + m1) / 2, crown * 0.45)
    light = firelight(m)
    u0, u1, _v0, _v1 = m.FURNACE
    face = soft(mask(m, [outline(fr, ((u0, 0), (u1, 0), (u1, m.FURNACE_H), (u0, m.FURNACE_H)))]), 0.4)
    strength, reach = FACE
    light = np.maximum(light, strength * np.exp(-(away(m, mouth) / reach) ** 1.5) * face)
    # Under the roof, and out of the open west and east sides.
    u, v = ground(m)
    strength, reach = UNDER
    x, y = u - (m0 + m1) / 2, v - m.FURNACE[2]
    # What stands on the floor is lit up its height too: the back boards, the bellows.
    # Only where the shed is painted: the grass seen between its posts is far behind it.
    inside = mask(m, [outline(m.front(0), ((0, 0), (m.UW, 0), (m.UW, m.E), (0, m.E))),
                      outline(m.side(m.UW), ((0, 0), (m.VD, 0), (m.VD, m.E), (0, m.E)))]) * art(m)
    d = np.minimum(np.hypot(x, y), np.where(inside > 0.5, away(m, mouth) / 1.2, 1e3))
    wide = 1 + 0.25 * smooth_noise(np.arctan2(y, x) * 1.6 + 20, 1478)
    # The back wall keeps it off the ground behind.
    kept = np.maximum(inside, np.clip((m.VD - v) / 12, 0, 1))
    light = np.maximum(light, strength * np.exp(-(d / (reach * wide)) ** 2) * kept)
    # The roof, the gable and the stack: nothing of the fire falls on them.
    lay, draw, _shade, _sd = m.canvas()
    m.roof(draw, random.Random(1))
    m.stack(draw, random.Random(1))
    top = lay.getchannel("A").resize((m.FW * DENSITY, m.FH * DENSITY), Image.BOX)
    over = Image.new("L", canvas(m), 0)
    over.paste(top, (pad(m) * DENSITY, pad(m) * DENSITY))
    gable = mask(m, [outline(m.side(m.UW), ((0, m.E - 0.2), (m.VD, m.E - 0.2), (m.RV, m.E + m.PEAK)))])
    light = light * (1 - np.maximum(soft(np.asarray(over, float) / 255.0, 0.3), gable))
    return np.maximum(light, soft(changed, 0.3))


def haze_glow(m):
    """The fire in the smoke, 0..1: soft all round from the mouth, no edge of
    the shed in it, its reach wandering so it is no disc."""
    strength, reach, flat = HAZE
    fr, _ea = m.furnace_maps()
    m0, m1, crown = m.MOUTH
    x0, y0 = fr((m0 + m1) / 2, crown * 0.45)
    w, h = canvas(m)
    ys, xs = np.mgrid[0:h, 0:w]
    x, y = (xs + 0.5) / DENSITY - pad(m) - x0, ((ys + 0.5) / DENSITY - pad(m) - y0) / flat
    # Round the circle and back to where it began, so the edge has no seam.
    turn = np.arctan2(y, x)
    wide = 1 + 0.16 * np.sin(turn * 2 + 0.7) + 0.09 * np.sin(turn * 3 + 2.1) + 0.05 * np.sin(turn * 5 + 4.0)
    return strength * np.exp(-(np.hypot(x, y) / (reach * wide)) ** 1.6)


def swings(name):
    return os.path.exists(os.path.join(ART, name + "-door.png"))


def paint(name):
    """Each texture of a building's light: file name -> (picture, its left top
    corner from the anchor in world px)."""
    if name == "bloomery":
        return placed(bloomery, {name + "-glow": picture(furnace_glow(bloomery)),
                                 name + "-haze-glow": picture(haze_glow(bloomery))})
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
        wall = "porch" if plan["door"] == "porch" else "front"
        light = np.maximum(light, strength * np.exp(-(away(m, m.gp(u, -m.PORCH if wall == "porch" else 0, h)) / reach) ** 2) * wall_mask)
        light = np.maximum(light, patch(m, wall, u - 3, u + 3, *LANTERN))
    pictures = {name + "-glow": picture(light)}
    if swings(name):
        s0, s1, head = m.DOOR
        f = {"front": lambda: m.front(0), "porch": lambda: m.front(-m.PORCH), "west": lambda: m.side(0)}[plan["door"]]()
        bands = 12
        doorway = np.zeros(canvas(m)[::-1])
        for k in range(bands):
            t = 1 - (k + 0.5) / bands
            strength = DOORWAY[0] + (DOORWAY[1] - DOORWAY[0]) * t * t
            doorway = np.maximum(doorway, strength * mask(m, [box(f, s0, s1, head * k / bands, head * (k + 1) / bands)]))
        door = np.maximum(soft(doorway, 0.5), patch(m, plan["door"], s0, s1, *OPEN_DOOR))
        pictures[name + "-door-glow"] = picture(door)
    return placed(m, pictures)


def placed(m, pictures):
    """Each picture with its corner from the building's anchor, world px."""
    ax, ay = m.ANCHOR_PX
    return {key: (img, (x - pad(m) * DENSITY - ax, y - pad(m) * DENSITY - ay)) for key, (img, (x, y)) in pictures.items()}


def rows(name, pictures):
    """The building's lines in window_light.gd."""
    out = ['    "res://assets/structures/%s.png": {' % name]
    for key, field in ((name + "-glow", "glow"), (name + "-door-glow", "door"), (name + "-haze-glow", "haze")):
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
