"""Wear in a business's rooms (LLM-1263): the marks a room shows as the
building runs down, after the engine's condition (sim.BusinessCondition):
worn, then badly worn. The client draws the room's worn sheets for the
building's condition and the clean ones when it is sound or mended.

Every painter here reads common.WEAR (1 worn, 2 badly worn, set only by
common.wearing) and draws nothing at 0, so a sound room's sheets do not
change. Each draws with a Random of its own, never the room's, so a worn
room is its clean paint with the marks on it, stroke for stroke.

What a room shows, and at which level, is the room module's choice
(tavern.py, inn.py); the look follows Jeff's picks (Inn "C", Tavern "B"):
  - use: floors trodden paler along the ways people go; table, bar and desk
    tops worn where people sit and lean; stair treads worn in the middle;
    the stage worn where the player stands; soot climbing the chimney
    breast; dirtier bottles and casks; a ragged stage curtain;
  - damage: split logs, a rotted chunk, cracks and fallen plaster, a sprung
    wainscot board, loose and missing stage boards, a small broken-out
    floorboard with its piece lying beside it, a plank over a broken window.
Rules from his review: no fallen chinking between logs, no water stains,
nothing on the floor under a hole in a wall, a broken-floor hole too small
to fall into, and no two damaged things alike. Everything grows with the
level.
"""

import math
import random

from PIL import Image, ImageChops, ImageDraw, ImageFilter

import common as C
from common import ramp

# Strength of each kind of use wear by level (0 sound, 1 worn, 2 badly worn):
# the mask alpha (0-255) of the paler floor along the paths, of the worn
# patches on a top, and of the wear on stairs and the stage.
PATHS = (0, 135, 205)
TOPS = (0, 60, 95)
FEET = (0, 90, 150)
# The soot over the fire: how far up the breast it climbs (a share of the
# height above the lintel) and its alpha where it is thickest.
SOOT = ((0.0, 0), (0.65, 195), (1.0, 250))


def level():
    return C.WEAR


# ---------------------------------------------------------------- helpers

def _soft(room, draw, col, alpha, blur):
    """Lay col (a hex or an rgb) through a mask drawn by draw(ImageDraw, S),
    blurred by `blur` room px, at most `alpha`."""
    mask = Image.new("L", room.lay.size, 0)
    draw(ImageDraw.Draw(mask), C.S)
    if blur:
        mask = mask.filter(ImageFilter.GaussianBlur(blur * C.S))
    if alpha < 255:
        mask = mask.point(lambda v: v * alpha // 255)
    rgb = C.B.rgb(col) if isinstance(col, str) else col
    room.lay.paste(Image.new("RGBA", room.lay.size, rgb), (0, 0), mask)


def _blob(cx, cy, rx, ry, rnd, n=16, lo=0.55):
    """An irregular closed outline round (cx, cy): never a ruled shape."""
    pts, k = [], rnd.uniform(lo, 1.0)
    for i in range(n):
        a = 2 * math.pi * i / n
        k = max(lo, min(1.0, k + rnd.uniform(-0.22, 0.22)))
        pts.append((cx + rx * k * math.cos(a), cy + ry * k * math.sin(a)))
    return pts


def _wavy(x, y0, y1, rnd, wob=0.6, step=1.6):
    pts, y = [(x, y0)], y0
    while y < y1:
        y = min(y1, y + rnd.uniform(step * 0.6, step * 1.3))
        x += rnd.uniform(-wob, wob)
        pts.append((x, y))
    return pts


def _ring(room, cx, cy, r=1.4):
    """An old ring left by a wet tankard (tavern.ring_stain's shape)."""
    room.ellipse(cx - r, cy - r * 0.6, cx + r, cy + r * 0.6, ramp(C.OAK, 0.38))
    room.ellipse(cx - r + 0.35, cy - r * 0.6 + 0.3, cx + r - 0.35, cy + r * 0.6 - 0.3, ramp(C.OAK, 0.52))


def _box_px(box):
    """A room-px box (x0, y0, x1, y1) as a canvas-px crop box."""
    return tuple(int(round(v * C.S)) for v in box)


def snapshot(room, box):
    """The canvas under box before a painter draws there, or None when the
    room is sound (grime() and ragged() then do nothing)."""
    if not level():
        return None
    return room.lay.crop(_box_px(box))


def _changed(before, room, box):
    """The pixels a painter changed inside box since snapshot(): an L mask
    the size of the box. Any channel counts, alpha too: a pixel made
    see-through with its colour kept is changed."""
    r, g, b, a = ImageChops.difference(before, room.lay.crop(_box_px(box))).split()
    diff = ImageChops.lighter(ImageChops.lighter(r, g), ImageChops.lighter(b, a))
    return diff.point(lambda v: 255 if v else 0)


# ---------------------------------------------------------------- use

def paths(room, routes, seed, floor=None, scale=1.0):
    """The floor trodden paler along the ways people go (routes: lists of
    room-px points): a soft band along each route and pale scuffs running
    with it. Paint it with the floor, before the walls, stairs and stage,
    so they cover any of it that reaches them. floor: the floor's palette
    (boards by default; a stall's trodden earth). scale: a share of the
    usual strength, for a small room the ways cross most of."""
    strength = int(PATHS[level()] * scale)
    if not strength:
        return
    S = C.S
    rnd = random.Random(seed)
    mask = Image.new("L", room.lay.size, 0)
    m = ImageDraw.Draw(mask)
    for pts in routes:
        for (ax, ay), (bx, by) in zip(pts, pts[1:]):
            n = max(1, int(math.hypot(bx - ax, by - ay) / 2))
            for i in range(n + 1):
                t = i / n
                cx, cy = ax + (bx - ax) * t, ay + (by - ay) * t
                rx = 5.5 + rnd.uniform(-0.8, 0.8)
                m.ellipse(((cx - rx) * S, (cy - rx * 0.6) * S, (cx + rx) * S, (cy + rx * 0.6) * S), fill=strength)
    mask = mask.filter(ImageFilter.GaussianBlur(2.2 * S))
    floor = floor or C.FLOOR
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(floor[-2])), (0, 0), mask)
    for pts in routes:
        for (ax, ay), (bx, by) in zip(pts, pts[1:]):
            ln = math.hypot(bx - ax, by - ay)
            ux, uy = (bx - ax) / ln, (by - ay) / ln
            for _ in range(int(ln * strength / 90)):
                t = rnd.random()
                cx, cy = ax + (bx - ax) * t + rnd.gauss(0, 2.2), ay + (by - ay) * t + rnd.gauss(0, 1.4)
                sl = rnd.uniform(0.8, 2.4)
                room.line([(cx, cy), (cx + ux * sl, cy + uy * sl * 0.6)], ramp(floor, rnd.uniform(0.66, 0.86)), 0.3)


def top_wear(room, box, shape="rect", col=None, boost=1.0):
    """A table, bar or desk top worn by use, clipped to the top (box, room
    px; shape "rect" or "ellipse"). A rect top: a soft worn band along each
    edge people sit to, heavier at the places (one every 25 px, as the
    benches are laid out), the front lip rubbed, a few more rings. An oval
    top: worn at its two ends and the middle. col: the worn colour, pale
    oak by default (a dark top wears paler); a pale top wears darker, where
    hands leave it. Paint it once the top's boards are down and before
    anything is set on it."""
    strength = min(255, int(TOPS[level()] * boost))
    if not strength:
        return
    x0, y0, x1, y1 = box
    rnd = random.Random(int(x0 * 7 + y0 * 13 + x1))
    S = C.S
    col = C.B.rgb(col or C.OAK[-1])
    clip = Image.new("L", room.lay.size, 0)
    getattr(ImageDraw.Draw(clip), "ellipse" if shape == "ellipse" else "rectangle")(
        (x0 * S, y0 * S, x1 * S - 1, y1 * S - 1), fill=255)
    glow = Image.new("L", room.lay.size, 0)
    g = ImageDraw.Draw(glow)
    if shape == "ellipse":
        my = (y0 + y1) / 2
        spots = [(x0 + 4, my, 6, 4.5), (x1 - 4, my, 6, 4.5), ((x0 + x1) / 2, my + 1, 5, 3)]
    else:
        spots = []
        g.rectangle((x0 * S, (y1 - 4.0) * S, x1 * S, y1 * S), fill=int(strength * 0.45))
        if y1 - y0 > 9:
            g.rectangle((x0 * S, y0 * S, x1 * S, (y0 + 3.5) * S), fill=int(strength * 0.35))
        px = x0 + 10
        while px < x1 - 4:
            spots.append((px + rnd.uniform(-3, 3), y1 - 2.6, rnd.uniform(6, 9), rnd.uniform(2.6, 3.6)))
            if y1 - y0 > 9:
                spots.append((px + rnd.uniform(-3, 3), y0 + 2.4, rnd.uniform(5, 8), rnd.uniform(2.2, 3.0)))
            px += 25
    for cx, cy, rx, ry in spots:
        g.ellipse(((cx - rx) * S, (cy - ry) * S, (cx + rx) * S, (cy + ry) * S), fill=strength)
    glow = ImageChops.multiply(glow.filter(ImageFilter.GaussianBlur(2.4 * S)), clip)
    room.lay.paste(Image.new("RGBA", room.lay.size, col), (0, 0), glow)
    if shape != "ellipse":
        lip = Image.new("L", room.lay.size, 0)
        x = x0
        while x < x1:
            run = rnd.uniform(4, 12)
            if rnd.random() < 0.75:
                ImageDraw.Draw(lip).rectangle((x * S, (y1 - 1.0) * S, min(x1, x + run) * S, y1 * S - 1),
                                              fill=min(255, int(strength * 1.3)))
            x += run
        lip = ImageChops.multiply(lip.filter(ImageFilter.GaussianBlur(0.3 * S)), clip)
        room.lay.paste(Image.new("RGBA", room.lay.size, col), (0, 0), lip)
    for _ in range(int((x1 - x0) / 30) + (1 if strength > 90 else 0)):
        _ring(room, rnd.uniform(x0 + 4, x1 - 4), rnd.uniform(y0 + 2, y1 - 2))


def bar_end_wear(room, box):
    """A counter's end piece that runs north-south (box): worn along its
    outer edge where people stand at it and lean, heavier at the places,
    a couple of rings."""
    strength = TOPS[level()]
    if not strength:
        return
    x0, y0, x1, y1 = box
    rnd = random.Random(int(x0 * 3 + y0))
    S = C.S
    clip = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(clip).rectangle((x0 * S, y0 * S, x1 * S - 1, y1 * S - 1), fill=255)
    glow = Image.new("L", room.lay.size, 0)
    g = ImageDraw.Draw(glow)
    g.rectangle((x0 * S, y0 * S, (x0 + 4.5) * S, y1 * S), fill=int(strength * 0.45))
    for cy in (y0 + 9, y0 + 22, y0 + 36):
        cy += rnd.uniform(-2, 2)
        g.ellipse(((x0 - 1) * S, (cy - 6) * S, (x0 + 6.5) * S, (cy + 6) * S), fill=strength)
    glow = ImageChops.multiply(glow.filter(ImageFilter.GaussianBlur(2.2 * S)), clip)
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(C.OAK[-1])), (0, 0), glow)
    for _ in range(2):
        _ring(room, rnd.uniform(x0 + 3, x1 - 3), rnd.uniform(y0 + 14, y1 - 14))


def round_table_wear(room, x, y, w, h):
    """A small round table that goes first (the Tavern's by the door): its
    top worn harder than the others' from the start, knife scores and rings;
    badly worn, a plank split across and a chip out of its front edge.
    tavern.round_table's geometry: an oval top h * 0.58 tall from y + 0.6.
    Paint it once the top's planks are down and before what stands on it."""
    lvl = level()
    if not lvl:
        return
    top_h = h * 0.58
    top_wear(room, (x, y + 0.6, x + w, y + top_h + 0.6), "ellipse", boost=1.0 + 0.6 * lvl)
    rnd = random.Random(1717)
    cx, cy = x + w / 2, y + 0.6 + top_h / 2
    for _ in range(5 * lvl):
        sx, sy = cx + rnd.uniform(-w * 0.35, w * 0.3), cy + rnd.uniform(-top_h * 0.3, top_h * 0.3)
        room.line([(sx, sy), (sx + rnd.uniform(1.5, 3.5), sy + rnd.uniform(-0.6, 0.6))], ramp(C.OAK, 0.26), 0.25)
    for _ in range(2 * lvl):
        _ring(room, cx + rnd.uniform(-w * 0.3, w * 0.3), cy + rnd.uniform(-top_h * 0.25, top_h * 0.25))
    if lvl > 1:
        py = y + 0.6 + top_h * 2 / 3
        split, xa = [], x + 3.5
        while xa < x + w - 5:
            split.append((xa, py + rnd.uniform(-0.3, 0.3)))
            xa += rnd.uniform(1.5, 3)
        room.line(split, ramp(C.OAK, 0.08), 0.6)
        room.line([(px, py + 0.5) for px, py in split], ramp(C.OAK, 0.85), 0.25)
        ex, ey = x + w * 0.62, y + top_h + 0.4
        room.poly([(ex - 2.2, ey + 0.4), (ex - 0.6, ey - 1.6), (ex + 1.6, ey - 1.2), (ex + 2.4, ey + 0.6)], ramp(C.OAK, 0.62))
        room.poly([(ex - 2.2, ey + 0.4), (ex + 2.4, ey + 0.6), (ex + 2.0, ey + 1.6), (ex - 1.8, ey + 1.6)], ramp(C.OAK, 0.2))


def tread_wear(room, a, b, t0, t1, light, k):
    """One tread of a stair seen head-on (tavern.stair_passage), k from the
    bottom: worn hollow and pale in the middle where boots go, its nosing
    rubbed round there. Only the lower, lit treads; the fade above covers
    the rest."""
    strength = FEET[level()]
    if not strength or k >= 7:
        return
    S = C.S
    mid = (a + b) / 2 + (k % 2 - 0.5) * 0.8
    mask = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(mask).ellipse(((mid - 4.5) * S, (t0 + 0.2) * S, (mid + 4.5) * S, (t1 - 0.2) * S),
                                 fill=int(strength * light))
    clip = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(clip).rectangle((a * S, t0 * S, b * S, t1 * S), fill=255)
    mask = ImageChops.multiply(mask.filter(ImageFilter.GaussianBlur(0.8 * S)), clip)
    room.lay.paste(Image.new("RGBA", room.lay.size, ramp(C.OAK, 0.25 + 0.75 * light)), (0, 0), mask)
    room.rect(mid - 3, t1 - 0.6, mid + 3, t1, ramp(C.OAK, 0.3 + 0.7 * light))
    room.rect(mid - 2.2, t1 - 0.2, mid + 2.2, t1 + 0.3, ramp(C.OAK, 0.1 + 0.3 * light))


def side_stair_wear(room, x0, x1, foot, top, steps, seed):
    """A stair seen side on (inn.stair_up, same arguments): each nosing worn
    round and pale in its middle, and boot scuffs dark on the stair's side
    just under some of them, more as it wears."""
    strength = FEET[level()]
    if not strength:
        return
    rnd = random.Random(seed)
    run, rise = (x1 - x0) / steps, (foot - top) / steps
    for i in range(steps):
        xa = x0 + i * run
        yt = foot - (i + 1) * rise
        room.rect(xa + run * 0.2, yt - 0.9, xa + run * 0.8, yt - 0.3, ramp(C.OAK, 1.0))
        room.rect(xa + run * 0.3, yt - 0.3, xa + run * 0.7, yt + 0.15, ramp(C.OAK, 0.72))
        if rnd.random() < 0.4 + strength / 400:
            sx = xa + rnd.uniform(0.6, run - 1.4)
            room.rect(sx, yt + 0.6, sx + rnd.uniform(0.8, 1.6), yt + 1.1, ramp(C.OAK, 0.26))


def stage_wear(room, along, down, back, seed):
    """The middle of a corner stage (tavern.stage, same along / down /
    back), where the player stands and stamps: worn pale and smooth,
    scuffed along the boards. Clipped to the stage's top."""
    strength = FEET[level()]
    if not strength:
        return
    S = C.S
    rnd = random.Random(seed)
    top = back - 6.0
    clip = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(clip).polygon([(0, top * S), (along * S, top * S), (0, (top + down) * S)], fill=255)
    glow = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(glow).ellipse((along * 0.09 * S, (top + 3) * S, along * 0.6 * S, (top + 14) * S), fill=strength)
    glow = ImageChops.multiply(glow.filter(ImageFilter.GaussianBlur(2.0 * S)), clip)
    room.lay.paste(Image.new("RGBA", room.lay.size, ramp(C.OAK, 0.82)), (0, 0), glow)
    for _ in range(int(strength / 6)):
        sx, sy = rnd.uniform(along * 0.12, along * 0.55), rnd.uniform(top + 4, top + 13)
        if sy - top < down * (1 - sx / along) - 1:
            room.line([(sx, sy), (sx + rnd.uniform(1.0, 2.6), sy - rnd.uniform(0.1, 0.8))], ramp(C.OAK, rnd.uniform(0.7, 0.9)), 0.3)


def stage_board(room, along, down, back, x0, x1, gone=False):
    """One upright board boxing in a corner stage's open edge (tavern.stage,
    same along / down / back), between x0 and x1: leaning out at its foot,
    with the dark under the stage behind it, its lit edge and a nail left
    standing; or, gone, only the dark gap, a nail and a splinter."""
    rise = 6.0
    top = back - rise

    def edge(x):
        return top + down * (1 - x / along)
    room.poly([(x0, edge(x0) + 0.8), (x1, edge(x1) + 0.8), (x1, edge(x1) + rise), (x0, edge(x0) + rise)], ramp(C.SOOT, 0.05))
    if gone:
        room.rect(x0 + 0.6, edge(x0) + 1.4, x0 + 1.2, edge(x0) + 2.0, ramp(C.IRON, 0.6))
        room.line([(x1 - 0.2, edge(x1) + 0.9), (x1 - 0.6, edge(x1) + 3.4)], ramp(C.OAK, 0.6), 0.35)
        return
    lean = 3.2
    board = [(x0 + 0.3, edge(x0) + 1.0), (x1 - 0.2, edge(x1) + 1.0),
             (x1 + lean, edge(x1) + rise + 0.6), (x0 + lean + 0.4, edge(x0) + rise + 0.6)]
    room.poly(board, ramp(C.OAK, 0.4))
    room.line([board[0], board[3]], ramp(C.OAK, 0.72), 0.4)
    room.line([board[1], board[2]], ramp(C.OAK, 0.15), 0.4)
    room.rect(x0 + 1.2, edge(x0) + 1.6, x0 + 1.9, edge(x0) + 2.3, ramp(C.IRON, 0.8))


def soot(room, x0, x1, mouth_x0, mouth_x1, lintel, seed):
    """Smoke that came out of the mouth instead of up the flue, blackening
    the breast above the fire in tongues: higher, wider and darker at each
    level. Clipped to the breast (x0-x1, from the top to the lintel). Paint
    it on the breast's stone, before what hangs or stands on it."""
    lvl = level()
    if not lvl:
        return
    S = C.S
    rnd = random.Random(seed)
    reach, alpha = SOOT[lvl][0] * lintel, SOOT[lvl][1]
    mask = Image.new("L", room.lay.size, 0)
    m = ImageDraw.Draw(mask)
    n = 6
    for i in range(n):
        cx = mouth_x0 + (mouth_x1 - mouth_x0) * (i + 0.5) / n + rnd.uniform(-1.5, 1.5)
        tip = lintel - reach * rnd.uniform(0.55, 1.0)
        spread = (mouth_x1 - mouth_x0) / n * (2.0 + 0.7 * lvl)
        for k in range(12):
            t = k / 12
            y = lintel - (lintel - tip) * t
            w = spread * (0.5 + t * 0.9)
            m.ellipse(((cx - w) * S, (y - 1.5) * S, (cx + w) * S, (y + 1.5) * S), fill=int(alpha * (1 - t * 0.45)))
    mask = mask.filter(ImageFilter.GaussianBlur(1.6 * S))
    clip = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(clip).rectangle((x0 * S, 0, x1 * S, (lintel + 0.5) * S), fill=255)
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(C.SOOT[0])), (0, 0), ImageChops.multiply(mask, clip))


def grime(room, before, box, kind, cx, cy, size):
    """What a painter just drew inside box (since snapshot) dirtied: duller
    and darker, more at each level. kind "bottle" (cx, cy: the bottle's foot
    middle, size its scale): dust on its shoulders; "cask" (cx, cy its head's
    middle, size the head's radius): drip runs down the head and a stain
    under the tap."""
    lvl = level()
    if not lvl or before is None:
        return
    mask = _changed(before, room, box)
    dark = (95, 160)[lvl - 1] if kind == "bottle" else (80, 140)[lvl - 1]
    patch = Image.new("RGBA", mask.size, C.B.rgb(C.MORTAR[0]))
    room.lay.paste(patch, _box_px(box)[:2], mask.point(lambda v: v * dark // 255))
    rnd = random.Random(int(cx * 10 + cy * 10))
    if kind == "bottle":
        for _ in range(4 * lvl):
            dx, dy = rnd.uniform(-1.6, 1.4) * size, rnd.uniform(-3.4, -2.2) * size
            room.rect(cx + dx, cy + dy, cx + dx + 0.45, cy + dy + 0.4, ramp(C.PLASTER, 0.25))
    else:
        for _ in range(2 * lvl):
            sx = cx + rnd.uniform(-size * 0.5, size * 0.5)
            sy = cy + rnd.uniform(-size * 0.1, size * 0.3)
            room.line([(sx, sy), (sx + rnd.uniform(-0.3, 0.3), sy + rnd.uniform(2, 4) * lvl)], ramp(C.OAK, 0.12), 0.45)
        room.ellipse(cx - 2.0, cy + size * 0.45 + 2.8, cx + 2.4, cy + size * 0.45 + 4.6, ramp(C.OAK, 0.14))


def ragged(room, wall, box, x0, y0, x1, y1, cols):
    """A hung cloth just painted (x0-x1, from its pole at y0 to its hem
    about y1; box the snapshot's box, wall what was under it) torn as the
    house runs down: notches torn up into the hem, holes worn through, a
    slit when badly worn, threads hanging, grime toward the hem. A tear
    shows the wall that was there before the cloth was hung. cols: the
    cloth's palette, for the threads."""
    lvl = level()
    if not lvl or wall is None:
        return
    S = C.S
    bx, by = _box_px(box)[:2]
    cloth = _changed(wall, room, box)
    rr = random.Random(1709 + lvl)
    tear = Image.new("L", cloth.size, 0)
    t = ImageDraw.Draw(tear)

    def px(x, y):
        return (x * S - bx, y * S - by)
    notches = (4, 7)[lvl - 1]
    for i in range(notches):
        nx = x0 + (x1 - x0) * (i + rr.uniform(0.2, 0.8)) / notches
        depth = rr.uniform(2.0, 4.5) * lvl
        half = rr.uniform(0.8, 2.0)
        t.polygon([px(nx - half, y1 + 3), px(nx + rr.uniform(-0.6, 0.6), y1 - depth), px(nx + half, y1 + 3)], fill=255)
    for _ in range((1, 3)[lvl - 1]):
        hx, hy = rr.uniform(x0 + 3, x1 - 3), rr.uniform(y0 + 8, y1 - 10)
        pts = _blob(hx, hy, rr.uniform(0.9, 1.6) * lvl ** 0.5, rr.uniform(0.7, 1.3) * lvl ** 0.5, rr, 10, 0.5)
        t.polygon([px(qx, qy) for qx, qy in pts], fill=255)
    if lvl > 1:
        sx = rr.uniform(x0 + 5, x1 - 6)
        t.line([px(qx, qy) for qx, qy in _wavy(sx, y1 - 16, y1 + 2, rr, 0.5, 1.4)], fill=255, width=int(0.9 * S))
    tear = ImageChops.multiply(tear, cloth)
    room.lay.paste(wall, (bx, by), tear)
    grime_mask = Image.new("L", cloth.size, 0)
    gd = ImageDraw.Draw(grime_mask)
    for i in range(20):
        yy = y0 + (y1 + 2 - y0) * i / 20
        gd.rectangle((0, yy * S - by, cloth.size[0], (yy + (y1 - y0) / 20 + 0.1) * S - by),
                     fill=int((40 + 50 * lvl) * (i / 20) ** 1.5))
    room.lay.paste(Image.new("RGBA", cloth.size, C.B.rgb(C.SOOT[1])), (bx, by),
                   ImageChops.multiply(grime_mask, ImageChops.subtract(cloth, tear)))
    for _ in range(6 * lvl):
        fx = rr.uniform(x0 + 0.5, x1 - 0.5)
        room.line([(fx, y1 - rr.uniform(0, 1.5)), (fx + rr.uniform(-0.4, 0.4), y1 + rr.uniform(1.0, 3.0))],
                  ramp(cols, rr.uniform(0.15, 0.45)), 0.22)


# ---------------------------------------------------------------- damage

def split_log(room, seams, x0, x1, near_y, cols, seed):
    """A log split along its length, in the course under the seam nearest
    near_y (seams: tavern.log_wall's): a jagged dark check down the middle
    of its face, widest in the middle, a lit lip under it."""
    rnd = random.Random(seed)
    y = min(seams, key=lambda s: abs(s - near_y)) + 3.6
    pts, x = [], x0
    while x < x1:
        pts.append((x, y + rnd.uniform(-0.45, 0.45)))
        x += rnd.uniform(1.4, 3.0)
    pts.append((x1, y))
    n = len(pts)
    for i in range(n - 1):
        w = 0.5 + 1.0 * math.sin(math.pi * (i + 0.5) / (n - 1))
        (ax, ay), (bx, by) = pts[i], pts[i + 1]
        room.line([(ax, ay + w * 0.55 + 0.35), (bx, by + w * 0.55 + 0.35)], ramp(cols, 1.0), 0.5)
        room.line([(ax, ay), (bx, by)], ramp(cols, 0.0), w)


def rot_hole(room, cx, cy, rx, ry, cols, seed):
    """A chunk rotted and broken out of a log: a ragged dark hole, the
    splintered wood round it paler, its upper lip casting a shadow in."""
    rnd = random.Random(seed)
    pts = []
    for i in range(18):
        a = 2 * math.pi * i / 18
        k = rnd.uniform(0.55, 1.0) if i % 2 else rnd.uniform(0.8, 1.1)
        pts.append((cx + rx * k * math.cos(a), cy + ry * k * math.sin(a)))
    room.poly([(px + 0.6, py + 0.6) for px, py in pts], ramp(cols, 0.85))
    room.poly(pts, ramp(C.SOOT, 0.05))
    room.poly(pts[9:] + [pts[0]], ramp(C.SOOT, 0.0))
    for _ in range(5):
        a = rnd.uniform(0, 2 * math.pi)
        sx, sy = cx + rx * math.cos(a), cy + ry * math.sin(a)
        room.line([(sx, sy), (sx + math.cos(a) * rnd.uniform(1.2, 2.4), sy + math.sin(a) * 0.6)], ramp(cols, 0.9), 0.3)


def _lying_piece(room, px, py, ln, wd, ang, rnd, tone=0.6):
    """A broken length of floorboard lying loose on the boards, turned askew
    (ang radians) so it crosses their seams: its shadow, a dark outline
    round it, its top the floor's colour with grain and splintered ends,
    its thickness a strip along its near edge. Depth drawn at 3/4 (the
    view is slanted). tone: its top's on the floor's ramp."""
    ca, sa = math.cos(ang), math.sin(ang)
    lx, ly = ln * ca, ln * sa * 0.75
    wx, wy = -wd * sa, wd * ca * 0.75

    def at(u, v):
        return (px + lx * u + wx * v, py + ly * u + wy * v)
    face = [at(0, 0), at(1, 0)]
    for k in (0.3, 0.65):
        face.append(at(1 + rnd.uniform(-0.14, 0.05), k))
    face += [at(1, 1), at(0, 1)]
    for k in (0.65, 0.3):
        face.append(at(rnd.uniform(-0.05, 0.14), k))
    near = [at(0, 1), at(1, 1), (at(1, 1)[0], at(1, 1)[1] + 0.7), (at(0, 1)[0], at(0, 1)[1] + 0.7)]
    room.poly([(x + 0.8, y + 1.0) for x, y in face + near], ramp(C.FLOOR, 0.0))
    for dx, dy in ((-0.4, 0), (0.4, 0), (0, -0.4), (0, 0.4)):
        room.poly([(x + dx, y + dy) for x, y in face], ramp(C.SOOT, 0.3))
        room.poly([(x + dx, y + dy) for x, y in near], ramp(C.SOOT, 0.3))
    room.poly(near, ramp(C.FLOOR, 0.2))
    room.poly(face, ramp(C.FLOOR, tone))
    room.line([at(0.05, 0.08), at(0.95, 0.08)], ramp(C.FLOOR, 0.82), 0.3)
    for v in (0.4, 0.72):
        room.line([at(0.1, v), at(0.9, v + rnd.uniform(-0.05, 0.05))], ramp(C.FLOOR, 0.44), 0.25)
    nx, ny = at(0.5, 0.3)
    room.rect(nx, ny, nx + 0.6, ny + 0.6, ramp(C.IRON, 0.4))


def broken_board(room, boards, x0, x1, y, seed, snug=False):
    """A short length of one floorboard broken out (boards: what
    common.floorboards returned; the board under ((x0 + x1) / 2, y)): the
    dark under the floor, the far board's edge showing, splintered ends,
    and the broken piece lying askew right beside the hole. Kept short (a
    few room px), so no one could fall in. snug (LLM-1265): the hole's
    broken ends lit pale so its edge reads against the boards, and the piece
    lying against the hole's end, turned less, so it reads as the board
    broken out of it rather than a thing dropped (the common rooms keep the
    look Jeff approved in LLM-1263)."""
    rnd = random.Random(seed)
    mx = (x0 + x1) / 2
    a, top, b, bot = next(bd for bd in boards if bd[0] <= mx < bd[2] and bd[1] <= y < bd[3])
    x0, x1 = max(a + 0.5, x0), min(b - 0.5, x1)
    hole = [(x0, top)]
    for t in (0.25, 0.5):
        hole.append((x0 + rnd.uniform(-1.2, 1.4), top + (bot - top) * t))
    hole.append((x0 + rnd.uniform(-0.5, 0.8), bot))
    hole.append((x1 + rnd.uniform(-0.8, 0.5), bot))
    for t in (0.65, 0.35):
        hole.append((x1 + rnd.uniform(-1.4, 1.2), top + (bot - top) * t))
    hole.append((x1, top))
    room.poly(hole, ramp(C.SOOT, 0.05))
    room.rect(x0, top, x1, top + 1.0, ramp(C.FLOOR, 0.2))
    for px, py in hole[1:3] + hole[5:7]:
        room.line([(px, py), (px + rnd.uniform(-1.8, 1.8), py + rnd.uniform(-0.4, 0.4))], ramp(C.FLOOR, 0.9), 0.35)
    if not snug:
        _lying_piece(room, x1 + 2.2, top - 1.6, (x1 - x0) * 0.9, (bot - top) * 0.75, 0.5, rnd)
        return
    # The broken ends, raw and pale, down each side of the hole, and the
    # near edge's lip.
    room.line(hole[:4], ramp(C.FLOOR, 0.95), 0.45)
    room.line(hole[4:], ramp(C.FLOOR, 0.95), 0.45)
    room.line([hole[3], hole[4]], ramp(C.FLOOR, 0.8), 0.35)
    _lying_piece(room, x1 - 0.4, top - 0.2, (x1 - x0) * 0.95, (bot - top) * 0.85, 0.14, rnd, 0.74)


def board_over_window(room, x0, y0, x1, y1, seed):
    """A broken leaf of a casement (x0-x1, y0-y1: its glass) with a rough
    plank nailed across it: the plank's ends past the frame, its grain and a
    split, two nails at each end; cracks in the glass round it."""
    rnd = random.Random(seed)
    mid = (x0 + x1) / 2
    cx, cy = x0 + (x1 - x0) * 0.72, y0 + (y1 - y0) * 0.2
    for d in ((-2.6, -1.2), (2.4, 1.5), (-0.6, 2.6), (1.8, -2.0)):
        room.line([(cx, cy), (cx + d[0] + rnd.uniform(-0.3, 0.3), cy + d[1])], ramp(C.SOOT, 0.25), 0.3)
    py0, py1 = y0 + (y1 - y0) * 0.45, y0 + (y1 - y0) * 0.45 + 4.2
    sl = 0.9
    plank = [(x0 - 2.5, py0 + sl), (mid + 3.5, py0 - sl), (mid + 3.5, py1 - sl), (x0 - 2.5, py1 + sl)]
    room.poly([(px + 0.6, py + 0.8) for px, py in plank], ramp(C.SOOT, 0.4))
    room.poly(plank, ramp(C.OAK, 0.52))
    room.line([plank[0], plank[1]], ramp(C.OAK, 0.8), 0.4)
    room.line([plank[3], plank[2]], ramp(C.OAK, 0.22), 0.4)
    for g in (0.35, 0.65):
        room.line([(x0 - 1.5, py0 + sl + (py1 - py0) * g), (mid + 2.5, py0 - sl + (py1 - py0) * g)], ramp(C.OAK, 0.4), 0.22)
    room.line([(mid - 2, py0 + 1.6), (mid + 2.5, py0 + 0.9)], ramp(C.OAK, 0.15), 0.3)
    for nx in (x0 - 1.0, mid + 2.0):
        for ny in (0.28, 0.72):
            yy = py0 + (py1 - py0) * ny + (sl if nx < mid else -sl)
            room.rect(nx - 0.4, yy - 0.4, nx + 0.4, yy + 0.4, ramp(C.IRON, 0.8))


def crack(room, x, y0, y1, seed):
    """A crack down plaster: a jagged dark line, a lit lip, branches."""
    rnd = random.Random(seed)
    pts = _wavy(x, y0, y1, rnd, 1.2, 2.0)
    room.line([(px + 0.4, py + 0.25) for px, py in pts], ramp(C.PLASTER, 0.98), 0.3)
    room.line(pts, ramp(C.PLASTER, 0.0), 0.5)
    for i in (len(pts) // 4, len(pts) // 2, 3 * len(pts) // 4):
        bx, by = pts[i]
        d = rnd.choice((-1, 1))
        room.line([(bx, by), (bx + d * 1.8, by + 1.0), (bx + d * 3.6, by + 0.6)], ramp(C.PLASTER, 0.08), 0.35)


def fallen_plaster(room, cx, cy, rx, ry, seed):
    """A patch of plaster come away: a jagged hole, the split lath behind it
    in thin uneven strips with the dark between, some broken short, the
    broken edge lit round its lower right, its upper left lip casting a
    shadow in, cracks running out. Nothing on the floor under it."""
    rnd = random.Random(seed)
    S = C.S
    pts = []
    for i in range(26):
        a = 2 * math.pi * i / 26
        k = rnd.uniform(0.55, 1.0) if i % 2 else rnd.uniform(0.8, 1.15)
        pts.append((cx + rx * k * math.cos(a), cy + ry * k * math.sin(a)))
    clip = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(clip).polygon([(px * S, py * S) for px, py in pts], fill=255)
    lit = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(lit).polygon([((px + 0.8) * S, (py + 0.7) * S) for px, py in pts], fill=255)
    room.lay.paste(Image.new("RGBA", room.lay.size, ramp(C.PLASTER, 0.98)), (0, 0), lit)
    room.lay.paste(Image.new("RGBA", room.lay.size, ramp(C.SOOT, 0.3)), (0, 0), clip)
    y = cy - ry * 1.3
    while y < cy + ry * 1.3:
        strip = Image.new("L", room.lay.size, 0)
        lx0, lx1 = cx - rx * 2, cx + rx * 2
        if rnd.random() < 0.3:
            lx1 = rnd.uniform(cx - rx * 0.3, cx + rx * 0.5)
        sl = rnd.uniform(-0.25, 0.25)
        ImageDraw.Draw(strip).polygon([(lx0 * S, y * S), (lx1 * S, (y + sl) * S),
                                       (lx1 * S, (y + 0.9 + sl) * S), (lx0 * S, (y + 0.9) * S)], fill=255)
        room.lay.paste(Image.new("RGBA", room.lay.size, ramp(C.OAK, rnd.uniform(0.5, 0.72))), (0, 0),
                       ImageChops.multiply(strip, clip))
        y += rnd.uniform(1.45, 1.75)
    shade = ImageChops.subtract(clip, ImageChops.offset(clip, int(0.8 * S), int(0.8 * S)))
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(C.SOOT[1])), (0, 0), shade.point(lambda v: v * 200 // 255))
    for _ in range(4):
        a = rnd.uniform(0, 2 * math.pi)
        sx, sy = cx + rx * math.cos(a), cy + ry * math.sin(a)
        room.line([(sx, sy), (sx + math.cos(a) * 2.5 + rnd.uniform(-1, 1), sy + math.sin(a) * 2.5 + rnd.uniform(-1, 1)),
                   (sx + math.cos(a) * 5, sy + math.sin(a) * 5 + rnd.uniform(-1, 1))], ramp(C.PLASTER, 0.05), 0.4)


def loose_wainscot(room, x0, x1, top, bottom, paint):
    """A wainscot board (x0-x1) sprung from its nails, its foot kicked out:
    the dark gap behind it down one side, its edge scraped to the wood.
    paint: the wainscot's palette."""
    room.poly([(x0, top + 1), (x0 + 0.6, top + 1), (x0 + 2.0, bottom), (x0, bottom)], ramp(C.SOOT, 0.05))
    room.poly([(x0 + 0.6, top + 1), (x1 + 0.2, top + 1), (x1 + 1.6, bottom), (x0 + 2.0, bottom)], ramp(paint, 0.66))
    room.line([(x0 + 0.6, top + 1), (x0 + 2.0, bottom)], ramp(C.OAK, 0.72), 0.45)
    room.line([(x1 + 0.2, top + 1), (x1 + 1.6, bottom)], ramp(paint, 0.15), 0.45)
    room.rect(x0 + 1.2, top + 1.6, x0 + 2.0, top + 2.4, ramp(C.SOOT, 0.0))
    room.rect(x0 + 2.4, bottom - 2.4, x0 + 3.2, bottom - 1.6, ramp(C.SOOT, 0.0))


# ---------------------------------------------------------------- the other rooms (LLM-1265)

def light_soot(room, cx, y, reach, seed):
    """Smoke from a candle or lantern hung at (cx, y), blackening the wall
    above it in a narrow tongue: taller and darker at each level."""
    lvl = level()
    if not lvl:
        return
    S = C.S
    rnd = random.Random(seed)
    top = y - reach * (0.6, 1.0)[lvl - 1]
    mask = Image.new("L", room.lay.size, 0)
    m = ImageDraw.Draw(mask)
    for k in range(10):
        t = k / 10
        yy = y - (y - top) * t
        w = 1.4 + 2.4 * t + rnd.uniform(-0.4, 0.4)
        m.ellipse(((cx - w) * S, (yy - 1.2) * S, (cx + w) * S, (yy + 1.2) * S), fill=int((130, 190)[lvl - 1] * (1 - t * 0.6)))
    room.lay.paste(Image.new("RGBA", room.lay.size, C.B.rgb(C.SOOT[0])), (0, 0), mask.filter(ImageFilter.GaussianBlur(1.0 * S)))


def _outside(t):
    """The outdoors seen through a hole in a wall or a shutter, t 0 (low)
    to 1 (high): a dim grey-green by day (the glass's colours, not the
    window's glare, so a hole wider than a seam does not shine), the night
    by night."""
    return ramp(C.GLASS, 0.45 + 0.35 * t) if C.DAYLIGHT_ON else ramp(C.INDIGO, 0.05 + 0.3 * t)


def board_gap(room, x, top, bottom, cols, seed, width=0.6):
    """A seam in a board wall sprung open: a jagged gap with daylight (or
    the night) through it, the board's edge beside it lit, a nail pulled."""
    rnd = random.Random(seed)
    pts = _wavy(x, top, bottom, rnd, 0.25, 2.2)
    for (ax, ay), (bx, by) in zip(pts, pts[1:]):
        t = 0.5 + 0.5 * math.sin(math.pi * (ay - top) / (bottom - top))
        w = width * (0.5 + t)
        room.poly([(ax - w / 2, ay), (ax + w / 2, ay), (bx + w / 2, by), (bx - w / 2, by)], C.pane(0.25 + 0.2 * t))
        room.line([(ax + w / 2 + 0.2, ay), (bx + w / 2 + 0.2, by)], ramp(cols, 0.9), 0.3)
    ny = top + (bottom - top) * rnd.uniform(0.3, 0.6)
    room.rect(x + 0.9, ny, x + 1.9, ny + 0.5, ramp(C.IRON, 0.5))


def broken_wall_board(room, x0, x1, y0, y1, cols, seed):
    """A short length of a board in a board wall broken out low down: the
    hole's ragged ends, the daylight (or the night) through it, splinters,
    the boards either side's lit edges. Nothing lies under it."""
    rnd = random.Random(seed)
    hole = [(x0, y0 + rnd.uniform(0, 1.5))]
    for t in (0.33, 0.66):
        hole.append((x0 + (x1 - x0) * t, y0 + rnd.uniform(-1.5, 1.5)))
    hole.append((x1, y0 + rnd.uniform(0, 1.5)))
    hole.append((x1, y1 - rnd.uniform(0, 1.2)))
    for t in (0.6, 0.3):
        hole.append((x0 + (x1 - x0) * t, y1 + rnd.uniform(-1.4, 1.0)))
    hole.append((x0, y1 - rnd.uniform(0, 1.2)))
    room.poly([(px + 0.5, py + 0.5) for px, py in hole], ramp(cols, 0.95))
    room.poly(hole, _outside(0.5))
    room.line(hole[:4], ramp(cols, 0.0), 0.5)
    for px, py in (hole[1], hole[2], hole[5], hole[6]):
        room.line([(px, py), (px + rnd.uniform(-0.8, 0.8), py + rnd.uniform(-1.8, 1.8))], ramp(cols, 0.85), 0.3)


def stuffed_pane(room, cx, cy, seed):
    """A broken quarrel in a casement stuffed with a wad of rag: the rag's
    folds, cracks running out into the glass round it."""
    rnd = random.Random(seed)
    for d in ((-2.4, -1.0), (2.2, 1.4), (-0.5, 2.4), (1.6, -2.0)):
        room.line([(cx, cy), (cx + d[0] + rnd.uniform(-0.3, 0.3), cy + d[1])], ramp(C.SOOT, 0.25), 0.25)
    pts = _blob(cx, cy, 1.9, 1.6, rnd, 12, 0.7)
    room.poly([(px + 0.4, py + 0.4) for px, py in pts], ramp(C.SOOT, 0.3))
    room.poly(pts, ramp(C.LINEN, 0.42))
    room.line([(cx - 1.2, cy - 0.3), (cx + 0.8, cy + 0.5)], ramp(C.LINEN, 0.2), 0.3)
    room.line([(cx - 0.4, cy - 1.0), (cx + 0.2, cy + 0.9)], ramp(C.LINEN, 0.7), 0.25)


def cracked_glass(room, x0, y0, x1, y1, seed):
    """A looking glass cracked across from a corner: a dark crack and its
    branches, a lit edge along one side."""
    rnd = random.Random(seed)
    sx, sy = x1 - 0.6, y0 + (y1 - y0) * 0.3
    pts = [(sx, sy)]
    while pts[-1][0] > x0 + 0.8:
        px, py = pts[-1]
        pts.append((px - rnd.uniform(0.9, 1.8), min(y1 - 0.6, py + rnd.uniform(0.2, 1.4))))
    room.line([(px + 0.3, py + 0.3) for px, py in pts], ramp(C.GLASS, 0.95), 0.25)
    room.line(pts, ramp(C.SOOT, 0.15), 0.35)
    bx, by = pts[len(pts) // 2]
    room.line([(bx, by), (bx + 1.2, by + 2.2)], ramp(C.SOOT, 0.2), 0.25)


def rug_wear(room, x0, y0, x1, y1, seed):
    """A braided rug walked thin: its middle worn pale toward the floor;
    badly worn, a hole worn through it with the boards showing and the braid
    unravelled round the hole."""
    lvl = level()
    if not lvl:
        return
    rnd = random.Random(seed)
    cx, cy = (x0 + x1) / 2 + 2, (y0 + y1) / 2
    _soft(room, lambda d, S: d.ellipse(((cx - 8) * S, (cy - 4) * S, (cx + 8) * S, (cy + 4) * S), fill=255),
          ramp(C.STRAW, 0.45), (70, 110)[lvl - 1], 2.0)
    if lvl > 1:
        hx, hy = cx + 4, cy + 1.5
        pts = _blob(hx, hy, 2.4, 1.6, rnd, 12, 0.6)
        room.poly(pts, ramp(C.FLOOR, 0.35))
        room.line([(hx - 2.0, hy), (hx + 2.0, hy + 0.2)], ramp(C.FLOOR, 0.15), 0.25)
        for _ in range(6):
            a = rnd.uniform(0, 2 * math.pi)
            px, py = hx + 2.4 * math.cos(a), hy + 1.6 * math.sin(a)
            room.line([(px, py), (px + math.cos(a) * rnd.uniform(0.8, 1.8), py + math.sin(a) * rnd.uniform(0.4, 1.0))],
                      ramp(C.STRAW, rnd.uniform(0.3, 0.6)), 0.25)


def shutter_board_gone(room, x0, y0, x1, y1, seed):
    """Boards of a shutter (x0-x1, y0-y1) gone: the outdoors through the
    gap (by day lighter toward the top, by night the sky), the braces'
    broken ends, a nail left."""
    rnd = random.Random(seed)
    for k in range(int((y1 - y0 - 0.8) * 4)):
        yy = y0 + 0.4 + k / 4
        room.rect(x0, yy, x1, yy + 0.25, _outside(1.0 - (yy - y0) / (y1 - y0)))
    room.rect(x0, y0 + 0.4, x0 + 0.4, y1 - 0.4, ramp(C.OAK, 0.15))
    for by in (y0 + 2, y1 - 3.4):
        room.poly([(x0, by), (x0 + rnd.uniform(0.6, 1.4), by + 0.4), (x0, by + 1.4)], ramp(C.OAK, 0.5))
    room.rect(x1 - 0.9, y0 + 3, x1 - 0.3, y0 + 3.6, ramp(C.IRON, 0.6))


def down_tread_wear(room, a, b, y, tone):
    """A tread of a stair going down, seen from above at the walkway (y its
    nosing): worn pale and hollow in the middle."""
    strength = FEET[level()]
    if not strength:
        return
    mid = (a + b) / 2
    room.rect(mid - 4, y + 0.2, mid + 4, y + 2.6, ramp(C.OAK, min(1.0, tone + 0.18 * strength / 150)))
    room.rect(mid - 2.6, y, mid + 2.6, y + 0.6, ramp(C.OAK, min(1.0, tone + 0.4)))


def board_split(room, x, y0, y1, cols, seed):
    """An upright board split down its length (a stall's back wall, a
    counter's front): a jagged dark check, widest in the middle, a lit lip
    beside it."""
    rnd = random.Random(seed)
    pts = _wavy(x, y0, y1, rnd, 0.35, 1.8)
    n = len(pts)
    for i in range(n - 1):
        w = 0.35 + 0.6 * math.sin(math.pi * (i + 0.5) / (n - 1))
        (ax, ay), (bx, by) = pts[i], pts[i + 1]
        room.line([(ax + w * 0.5 + 0.3, ay), (bx + w * 0.5 + 0.3, by)], ramp(cols, 0.85), 0.3)
        room.line([(ax, ay), (bx, by)], ramp(cols, 0.0), w)


def roof_light(room, x0, x1, bands, seed, hole=None, cols=None):
    """Daylight through a stall's roof as it wears: slivers where boards or
    shingles have slipped, in the roof's field between its timbers (bands:
    the (top, bottom) of each run of the field), dark-edged gaps with the
    sky dim through them; more at badly worn, and a dark ragged hole (cx,
    cy, rx, ry) with the sky through its middle and a broken board (cols:
    the roof's wood) hanging out of it."""
    lvl = level()
    if not lvl:
        return
    rnd = random.Random(seed)
    for _ in range((3, 6)[lvl - 1]):
        y0, y1 = rnd.choice(bands)
        ln = rnd.uniform(1.8, 2.8)
        # The gap with its dark border (0.3 above and below) inside the band.
        if y1 - y0 < ln + 1.2:
            continue
        lx, ly = rnd.uniform(x0 + 6, x1 - 6), rnd.uniform(y0 + 0.6, y1 - ln - 0.6)
        # A gap where a board has slipped: its dark edges, the sky dim
        # through it.
        room.rect(lx - 0.4, ly - 0.3, lx + 1.2, ly + ln + 0.3, ramp(C.SOOT, 0.05))
        room.rect(lx, ly, lx + 0.8, ly + ln, ramp(C.GLASS, rnd.uniform(0.55, 0.7)))
    if lvl > 1 and hole:
        # A dark, ragged opening the size of the boards gone, broken ends
        # jutting into it, the sky dim through its middle; a broken length
        # hanging down out of it on its last nail, outlined dark.
        cx, cy, rx, ry = hole
        pts = _blob(cx, cy, rx * 1.25, ry * 1.3, rnd, 18, 0.62)
        room.poly(pts, ramp(C.SOOT, 0.03))
        room.poly(_blob(cx - rx * 0.1, cy - ry * 0.1, rx * 0.75, ry * 0.6, rnd, 12, 0.7), ramp(C.GLASS, 0.6))
        for k in range(0, len(pts), 3):
            px, py = pts[k]
            room.poly([(px, py), (px + (cx - px) * 0.35, py + (cy - py) * 0.35 + rnd.uniform(-0.4, 0.4)),
                       (px + rnd.uniform(-0.6, 0.6), py + rnd.uniform(0.4, 0.9))], ramp(cols, 0.3))
        hx, hy = cx + rx * 0.55, cy + ry * 0.7
        plank = [(hx - 1.0, hy - 0.4), (hx + 1.0, hy - 0.2), (hx + 2.8, hy + 7.4), (hx + 0.8, hy + 7.8)]
        room.poly([(px + 0.6, py + 0.6) for px, py in plank], ramp(C.SOOT, 0.1))
        for dx, dy in ((-0.35, 0), (0.35, 0), (0, 0.35)):
            room.poly([(px + dx, py + dy) for px, py in plank], ramp(C.SOOT, 0.05))
        room.poly(plank, ramp(cols, 0.5))
        room.line([plank[0], plank[3]], ramp(cols, 0.78), 0.35)
        room.line([(hx + 0.8, hy + 7.8), (hx + 1.6, hy + 8.3), (hx + 2.8, hy + 7.4)], ramp(cols, 0.8), 0.3)


def counter_chip(room, x, edge, front, cols):
    """A piece broken off a counter's front edge (edge: the top's near
    edge, front: where its face starts): the dark notch, the raw wood lit
    inside it."""
    room.poly([(x - 2.4, edge - 0.6), (x - 0.8, edge - 1.8), (x + 1.8, edge - 1.4), (x + 2.6, front)], ramp(cols, 0.9))
    room.poly([(x - 2.4, edge - 0.6), (x + 2.6, front), (x + 2.0, front + 1.0), (x - 1.8, front + 0.8)], ramp(cols, 0.1))
