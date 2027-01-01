"""Shared painting kit for salem's room interiors (LLM-969). Every pixel is
drawn here, no pack art.

A room's geometry is in room pixels, one 16 px square per map tile: every
rect, sort line, cover, animation offset and goods cell in client/scripts/
interior_rooms.gd and stall_scenes.gd, and the engine's floor plans. The art
is painted at DENSITY art pixels per room pixel (set_density; 2 for the
painted rooms, twice the detail in the same room), on a canvas S = 4 x
DENSITY canvas px per room px, then shrink() boxes it down to the art size
and snaps every pixel to the room's palette. Painters always work in room
pixels; the density only changes how finely they come out.

The view is the rooms' own: the back wall seen head-on across the top of the
room, the floor and the furniture seen from above at a slant, light from the
upper left (as all salem art).

Each room writes three kinds of sheet to client/assets/interiors/:
  <room>_common.png   the room without its furniture: walls, floor, the
                      things on them that nobody walks behind, the shadows
                      the furniture casts on the floor
  <room>_pieces.png   every piece of furniture where it stands in the room
                      (the room's size, transparent between pieces); the
                      client cuts each piece and each bed's cover out of it
  <anim>.png          an animation strip, frames side by side
A room with a window also writes
  <room>_daylight.png the daylight in its windows and on its floor, alone
                      (the room's size, transparent elsewhere); the common
                      sheet is the room at night, so the client fades this
                      over it as the light outside changes (LLM-1212)

The kit: palettes (1690s New England materials), the canvas (Room), wall and
floor painters, set dressing (things on the walls and floor), furniture
painters that draw a piece into its rect, the hearth and its fire strip, and
the shrink. A room module (homes.py, ...) composes them and lists its pieces'
rects, which must equal the room's entry in interior_rooms.gd (room_entry).
"""

import math
import os
import random
import re
import sys
import tempfile

from PIL import Image, ImageChops, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.normpath(os.path.join(HERE, "..", ".."))
OUT_DIR = os.path.join(ROOT, "client", "assets", "interiors")
ROOMS_GD = os.path.join(ROOT, "client", "scripts", "interior_rooms.gd")
sys.path.insert(0, os.path.join(ROOT, "tools", "landscape-art"))
import build as B  # noqa: E402  (the tree art's colour helpers: rgb, ramp, mix, nearest)

DENSITY = 1                 # art px per room px
S = 4 * DENSITY             # canvas px per room px


def set_density(d):
    """Paint at d art px per room px from here on."""
    global DENSITY, S
    DENSITY, S = d, 4 * d


# Whether the windows paint daylight (the panes lit, the light on the floor)
# or night (dark panes, no light on the floor). Only split_daylight sets it.
DAYLIGHT_ON = True


def split_daylight(build):
    """(night, daylight): build() painted at night, and the pixels the
    daylight changes, alone, painted by day. The client draws the daylight
    over the night sheet, faded by the light outside: at full day the two
    give back the day paint pixel for pixel. A painter must draw the same
    thing both times but for its windows (each room seeds its own random),
    so the two paints differ only where the light falls. Both are kept by
    build, so a room's two sheets cost one pair of paints."""
    global DAYLIGHT_ON
    if build not in _SPLITS:
        try:
            DAYLIGHT_ON = False
            night = build()
            DAYLIGHT_ON = True
            day = build()
        finally:
            DAYLIGHT_ON = True
        _SPLITS[build] = (night, daylight_layer(night, day))
    return _SPLITS[build]


_SPLITS = {}


# How worn a business's room is painted (LLM-1263): 0 sound, 1 worn, 2 badly
# worn, after the engine's sim.BusinessCondition. The client picks the
# sheets by the building's condition. Only wearing() sets it; wear.py's
# painters read it, and draw nothing at 0, so a sound room's sheets are
# unchanged by them.
WEAR = 0


def wearing(level, build):
    """A builder that paints build() at wear `level`. Keep the returned
    builder (a module-level name), so split_daylight's cache sees the same
    object each time."""
    def worn():
        global WEAR
        try:
            WEAR = level
            return build()
        finally:
            WEAR = 0
    return worn


def daylight_layer(night, day):
    """The day paint's pixels that differ from the night paint in any
    channel, alone (transparent elsewhere). The client lays it over the
    night sheet source-over, which cannot make a pixel less opaque, so both
    paints must have the same alpha everywhere, and a changed pixel must be
    opaque: ValueError otherwise."""
    if night.getchannel("A").tobytes() != day.getchannel("A").tobytes():
        raise ValueError("the night and day paints differ in opacity")
    diff = ImageChops.difference(night.convert("RGB"), day.convert("RGB"))
    r, g, b = diff.split()
    changed = ImageChops.lighter(ImageChops.lighter(r, g), b).point(lambda v: 255 if v else 0)
    if ImageChops.multiply(changed, ImageChops.invert(day.getchannel("A"))).getbbox() is not None:
        raise ValueError("the daylight changes a pixel that is not opaque")
    lit = Image.new("RGBA", day.size, (0, 0, 0, 0))
    lit.paste(day, (0, 0), changed)
    return lit


# ---------------------------------------------------------------- palettes
# Lime plaster, whitewashed, warm, smoked darker toward the ceiling and
# dirtier low down.
PLASTER = ["5e5444", "786c58", "92866e", "aa9e84", "bfb49a", "d2c8ae", "e2dac2"]
# Oak framing timbers, dark with age and smoke.
TIMBER = ["1c140c", "2c2014", "3e2e1e", "523e28", "684f34", "7e6242", "947652"]
# Wide pine floorboards, honey-brown, worn paler where people walk.
FLOOR = ["32221a", "463020", "5c4028", "725232", "88643c", "9c7848", "b08c58"]
# Fieldstone, grey-brown; mortar between.
STONE = ["2a2622", "3e3830", "544c42", "6c6254", "847866", "9c907a", "b4a88e", "c8bea4"]
MORTAR = ["38302a", "4e4438"]
SOOT = ["0e0c0a", "1a1612", "28221c"]
# Furniture: joined oak and pine, oiled.
OAK = ["24180c", "382614", "4e3620", "664a2c", "7e5e38", "967446", "ae8a56", "c4a068"]
# Wool coverlets dyed with madder, indigo; undyed linen; redware; pewter.
MADDER = ["3e1610", "5a2018", "782e22", "963e2c", "b0543a"]
INDIGO = ["18202e", "243246", "34465e", "4a5e7a", "647a96"]
LINEN = ["6e6650", "928a70", "b2aa8c", "ccc4a6", "e2dcc0"]
REDWARE = ["4a2012", "6e3018", "924422", "b05a30", "c87a48"]
PEWTER = ["3a3c40", "56585c", "74767a", "929498", "b0b2b4"]
IRON = ["141414", "26262a", "3a3a40", "54545c", "70707a"]
HERB = ["2c3418", "424c22", "5a6630", "76804a", "929a62"]
STRAW = ["5a4a24", "7a6630", "9a8440", "b8a058", "d0bc78"]
# Leaded casement glass, greenish, and the daylight beyond it.
GLASS = ["2e3a36", "46564e", "6a7e72", "9aae9e", "c8d6c4"]
DAYLIGHT = ["d8d0ae", "ece4c2", "f8f2d8"]
FIRE = ["5a1404", "8e2608", "c2440e", "e86e1a", "f6a032", "fcd468", "fff4c4"]

ROOM_PALETTE = (PLASTER + TIMBER + FLOOR + STONE + MORTAR + SOOT + GLASS + DAYLIGHT + OAK + LINEN + REDWARE
                + PEWTER + IRON + HERB + STRAW + MADDER + INDIGO)
PIECE_PALETTE = OAK + MADDER + INDIGO + LINEN + IRON + TIMBER + REDWARE + PEWTER + STRAW
FIRE_PALETTE = FIRE + SOOT + STONE + OAK


def ramp(cols, t):
    return B.ramp(cols, t)


# ---------------------------------------------------------------- canvas

class Room:
    """A canvas the size of a room (w x h room px), painted at S, with a
    shade layer for cast shadows (on the floor sheet)."""

    def __init__(self, w, h):
        self.w, self.h = w, h
        self.lay = Image.new("RGBA", (w * S, h * S), (0, 0, 0, 0))
        self.d = ImageDraw.Draw(self.lay)
        self.shade = Image.new("L", (w * S, h * S), 0)
        self.sd = ImageDraw.Draw(self.shade)

    def rect(self, x0, y0, x1, y1, col):
        # Canvas px, inclusive; a sliver thinner than a canvas px still
        # draws one row or column rather than inverting.
        a, b = int(round(x0 * S)), int(round(y0 * S))
        self.d.rectangle((a, b, max(a, int(round(x1 * S)) - 1), max(b, int(round(y1 * S)) - 1)), fill=col)

    def poly(self, pts, col):
        self.d.polygon([(x * S, y * S) for x, y in pts], fill=col)

    def line(self, pts, col, w=1.0):
        self.d.line([(x * S, y * S) for x, y in pts], fill=col, width=max(1, int(w * S)))

    def ellipse(self, x0, y0, x1, y1, col):
        a, b = x0 * S, y0 * S
        self.d.ellipse((a, b, max(a, x1 * S - 1), max(b, y1 * S - 1)), fill=col)

    def shadow(self, x0, y0, x1, y1, strength=150):
        """A soft cast shadow on the floor (an oval), folded into the floor
        sheet by shrink()."""
        self.sd.ellipse((x0 * S, y0 * S, x1 * S - 1, y1 * S - 1), fill=strength)

    def speckle(self, x0, y0, x1, y1, n, cols, tones, rnd, size=(0.25, 0.6)):
        """n flecks of cols at tones, inside the rect: texture (plaster grit,
        stone grain, wear)."""
        for _ in range(int(n)):
            x, y = rnd.uniform(x0, x1), rnd.uniform(y0, y1)
            r = rnd.uniform(*size)
            self.rect(x, y, x + r, y + r * rnd.uniform(0.6, 1.4), ramp(cols, rnd.choice(tones)))


def shrink(room, palette, outline=0.0, shadow_dark=0.45, ring=0.0):
    """The canvas to art size (room px x DENSITY): box-average, snap to the
    palette. With outline, a covered pixel whose lower neighbour is uncovered
    is darkened that much, and with ring, one with any other uncovered
    neighbour by ring, so the pieces stand apart from the floor; the shade
    layer darkens the covered floor under it by up to shadow_dark."""
    w, h = room.w * DENSITY, room.h * DENSITY
    small = room.lay.resize((w, h), Image.BOX)
    shade = room.shade.resize((w, h), Image.BOX)
    sp, hp = small.load(), shade.load()
    pal = [B.rgb(c)[:3] for c in palette]
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    op = out.load()

    def bare(nx, ny):
        return not (0 <= nx < w and 0 <= ny < h) or sp[nx, ny][3] < 128

    for y in range(h):
        for x in range(w):
            r, g, b, a = sp[x, y]
            if a < 128:
                continue
            # Box averaging with transparent pixels darkens the colour by
            # the alpha it took in: undo it before snapping.
            k = 255.0 / a
            c = (min(255, int(r * k)), min(255, int(g * k)), min(255, int(b * k)))
            if hp[x, y]:
                f = 1.0 - shadow_dark * hp[x, y] / 255.0
                c = (int(c[0] * f), int(c[1] * f), int(c[2] * f))
            c = B.nearest(c, pal)
            if outline and bare(x, y + 1):
                c = B.nearest(tuple(int(v * (1.0 - outline)) for v in c), pal)
            elif ring and (bare(x - 1, y) or bare(x + 1, y) or bare(x, y - 1)):
                c = B.nearest(tuple(int(v * (1.0 - ring)) for v in c), pal)
            op[x, y] = c + (255,)
    return out


PIECE_PAD = 8                # room px of margin round a piece while it is painted


def solid_outside(lay, box):
    """The bounding box (canvas px) of the canvas pixels outside box (canvas
    px, exclusive end) that are solid, alpha 128 or more, or None. This is
    the check on the canvas before the shrink: a stroke on the one canvas
    row just past a rect (a rectangle or ellipse whose end is drawn AT
    x + w or y + h, Pillow's endpoints being inclusive) averages away in the
    shrunk art but still leaves a faint row at the client's crop edge. A
    faint glow past the rect (a blurred light, alpha under 128) is allowed:
    the shrink drops it."""
    solid = lay.split()[3].point(lambda a: 255 if a >= 128 else 0)
    solid.paste(0, box)
    return solid.getbbox()


def paint_pieces(w, h, pieces, palette, outline=0.35, ring=0.18):
    """The pieces sheet (w x h room px). pieces: [((x, y, pw, ph), painter)],
    painter(room, x, y, pw, ph) drawing the piece into that rect in room px.

    The client cuts every piece (and every bed's cover) out of this sheet by
    its rect, so:
      - no two rects may overlap: the client would cut both sprites from the
        same pixels and one piece's art would ride in the other's sprite;
      - nothing of a piece may land outside its rect, where it would be
        clipped: no canvas pixel at alpha 128 or above (solid_outside, which
        sees a one-row stroke the shrink would average away; a fainter glow
        is allowed there), and no spill in the shrunk art (which catches
        what outlining or resampling adds);
      - a piece must paint something.
    Each piece is painted alone on a canvas PIECE_PAD room px bigger than the
    sheet on every side (so a stroke that runs off the sheet's edge is still
    seen), checked on the canvas, shrunk, checked again, and pasted into the
    sheet cropped to its rect. Any breach raises ValueError naming the
    piece."""
    rects = [r for r, _p in pieces]
    for i, (ax, ay, aw, ah) in enumerate(rects):
        for bx, by, bw, bh in rects[i + 1:]:
            if ax < bx + bw and bx < ax + aw and ay < by + bh and by < ay + ah:
                raise ValueError("pieces %s and %s overlap" % ((ax, ay, aw, ah), (bx, by, bw, bh)))
    pad = PIECE_PAD
    sheet = Image.new("RGBA", (w * DENSITY, h * DENSITY), (0, 0, 0, 0))
    for (x, y, pw, ph), painter in pieces:
        room = Room(w + 2 * pad, h + 2 * pad)
        painter(room, x + pad, y + pad, pw, ph)
        spill = solid_outside(room.lay, tuple(int(round(v * S)) for v in (x + pad, y + pad, x + pad + pw, y + pad + ph)))
        if spill is not None:
            raise ValueError("piece %s lays a solid stroke outside its rect on the canvas, at %s (room px, sheet origin)"
                             % ((x, y, pw, ph), tuple(round(v / S - pad, 2) for v in spill)))
        art = shrink(room, palette, outline=outline, ring=ring)
        box = ((x + pad) * DENSITY, (y + pad) * DENSITY, (x + pad + pw) * DENSITY, (y + pad + ph) * DENSITY)
        outside = art.copy()
        outside.paste((0, 0, 0, 0), box)
        if outside.getbbox() is not None:
            b = outside.getbbox()
            raise ValueError("piece %s paints outside its rect, at %s (art px, sheet origin)"
                             % ((x, y, pw, ph), tuple(v - pad * DENSITY for v in b)))
        cut = art.crop(box)
        if cut.getbbox() is None:
            raise ValueError("piece %s paints nothing" % ((x, y, pw, ph),))
        sheet.alpha_composite(cut, (x * DENSITY, y * DENSITY))
    return sheet


def selftest():
    """paint_pieces' own guards, run by every room module's --check (no CI
    runs these tools, and a removed guard would leave every sheet
    unchanged). Each case draws a valid mark inside a piece's rect; the
    spill cases add a one-canvas-pixel stroke just past the rect's bottom or
    right edge (the exclusive end, where Pillow's inclusive ends put a
    stroke drawn AT y + h or x + w). A solid stroke there must be refused by
    the canvas check, a faint one accepted, and the mark alone accepted.
    Returns the failures (empty when all hold)."""
    fails = []
    x, y, w, h = 8, 8, 20, 20

    def mark(room, px, py, pw, ph):
        room.rect(px + 2, py + 2, px + pw - 2, py + ph - 2, ramp(OAK, 0.5))

    def stroke(edge, alpha):
        def painter(room, px, py, pw, ph):
            mark(room, px, py, pw, ph)
            d = ImageDraw.Draw(room.lay)
            x0, y0, x1, y1 = (int(round(v * S)) for v in (px, py, px + pw, py + ph))
            col = (80, 60, 40, alpha)
            if edge == "bottom":
                d.line([(x0, y1), (x1 - 1, y1)], fill=col)
            else:
                d.line([(x1, y0), (x1, y1 - 1)], fill=col)
        return painter

    def run(painter):
        try:
            paint_pieces(64, 64, [((x, y, w, h), painter)], OAK)
            return None
        except ValueError as e:
            return str(e)

    for edge in ("bottom", "right"):
        err = run(stroke(edge, 255))
        if err is None or "on the canvas" not in err:
            fails.append("a solid stroke one canvas px past the %s edge is not refused by the canvas check (%s)"
                         % (edge, err))
        err = run(stroke(edge, 60))
        if err is not None:
            fails.append("a faint stroke past the %s edge is refused: %s" % (edge, err))
    err = run(mark)
    if err is not None:
        fails.append("a mark inside its rect is refused: %s" % err)
    fails += _daylight_selftest()
    fails += _wear_selftest()
    return fails


def _wear_selftest():
    """check_wear's own cases (LLM-1265), since a room module's sheets
    alone cannot show a guard gone: a whole condition removed from both the
    builders and the entry, a declared field the room has no sheet for, and
    worn sheets on a room that declares none are each a fault; a room
    painted whole in every condition is not."""
    fails = []
    res = "res://assets/interiors/%s.png"
    whole = {"worn": {"sheet": res % "r_worn"}, "badly_worn": {"sheet": res % "r_badly_worn"}}
    sheets = {"r_worn": None, "r_badly_worn": None}
    cases = (
        ("a room painted whole", ("sheet",), None, sheets, whole, False),
        ("a condition gone from the builders and the entry", ("sheet",), None, {"r_worn": None},
         {"worn": whole["worn"]}, True),
        ("a declared daylight the room does not have", ("sheet", "daylight"), None, sheets, whole, True),
        ("worn sheets on a room that declares none", (), None, sheets, {}, True),
    )
    for label, wears, daylight, painted, entry, bad in cases:
        faults = check_wear("r", "r", "r_pieces", daylight, painted, {"wear": entry}, wears)
        if bool(faults) != bad:
            fails.append("check_wear, %s: %s" % (label, faults or "passed"))
    return fails


def _daylight_selftest():
    """daylight_layer and room_entry's daylight (LLM-1212): a one-step
    change in blue alone is kept, so the night with the layer over it is the
    day again; a change of opacity is refused; a commented-out "daylight" in
    an entry is not read as the room's."""
    fails = []
    night = Image.new("RGBA", (4, 2), (40, 50, 60, 255))
    day = night.copy()
    day.putpixel((1, 0), (40, 50, 61, 255))
    day.putpixel((2, 1), (200, 190, 150, 255))
    if Image.alpha_composite(night, daylight_layer(night, day)).tobytes() != day.tobytes():
        fails.append("the night with its daylight layer over it is not the day (a one-step blue change lost?)")
    faded = day.copy()
    faded.putpixel((3, 0), (40, 50, 60, 128))
    try:
        daylight_layer(night, faded)
        fails.append("a daylight that changes a pixel's opacity is not refused")
    except ValueError:
        pass
    # Half-transparent in both paints but a different colour: the same alpha,
    # so only the changed-pixel guard can refuse it.
    see_through_night, see_through_day = night.copy(), day.copy()
    see_through_night.putpixel((0, 1), (40, 50, 60, 128))
    see_through_day.putpixel((0, 1), (200, 190, 150, 128))
    try:
        daylight_layer(see_through_night, see_through_day)
        fails.append("a daylight that changes a half-transparent pixel is not refused")
    except ValueError:
        pass
    lines = ['const ROOMS := {', '    "x": {', '        "sheet": "res://a.png",',
             '        %s"daylight": "res://b.png",', '        "size": Vector2i(4, 2),', '    },', '}', '']
    for prefix, want in (("", "res://b.png"), ("# ", None)):
        text = "\n".join(lines) % prefix
        with tempfile.NamedTemporaryFile("w", suffix=".gd", delete=False, encoding="utf-8") as f:
            f.write(text)
        try:
            got = room_entry("x", f.name)["daylight"]
        finally:
            os.remove(f.name)
        if got != want:
            fails.append("room_entry reads %r as the daylight of an entry with %r" % (got, lines[3] % prefix))
    return fails


# ---------------------------------------------------------------- walls and floors

def plaster_wall(room, x0, x1, top, bottom, rnd):
    """Limewashed plaster from top to bottom: smoked a little darker under
    the ceiling, dirtier toward the floor, grit and trowel marks, a few
    patches and cracks."""
    for y in range(int(top * 4), int(bottom * 4)):
        yy = y / 4
        f = (yy - top) / max(1, bottom - top)
        t = 0.66 + 0.08 * math.sin(f * math.pi) - 0.12 * f * f - 0.08 * (1 - f) ** 4
        room.rect(x0, yy, x1, yy + 0.25, ramp(PLASTER, t))
    # Trowel strokes: broad faint sweeps.
    for _ in range(int((x1 - x0) * (bottom - top) / 60)):
        px, py = rnd.uniform(x0, x1 - 6), rnd.uniform(top + 1, bottom - 2)
        room.ellipse(px, py, px + rnd.uniform(5, 11), py + rnd.uniform(1.0, 2.2), ramp(PLASTER, rnd.uniform(0.58, 0.78)))
    room.speckle(x0, top, x1, bottom, (x1 - x0) * (bottom - top) / 9, PLASTER, (0.35, 0.45, 0.8), rnd)
    # Where the limewash has worn off: a patch of the brown daub under it.
    for _ in range(max(1, int((x1 - x0) / 70))):
        px, py = rnd.uniform(x0 + 4, x1 - 10), rnd.uniform(top + (bottom - top) * 0.5, bottom - 5)
        room.ellipse(px, py, px + rnd.uniform(4, 7), py + rnd.uniform(2, 3.5), ramp(PLASTER, 0.22))
        room.ellipse(px + 0.6, py + 0.5, px + rnd.uniform(3, 5), py + 2.0, ramp(PLASTER, 0.32))
    for _ in range(max(1, int((x1 - x0) / 45))):
        cx, cy = rnd.uniform(x0 + 4, x1 - 4), rnd.uniform(top + 4, bottom - 8)
        pts = [(cx, cy)]
        for _k in range(4):
            cx, cy = cx + rnd.uniform(-1.6, 1.6), cy + rnd.uniform(0.8, 2.2)
            pts.append((cx, cy))
        room.line(pts, ramp(PLASTER, 0.3), 0.25)


def timber(room, x0, y0, x1, y1, tone=0.45, rnd=None):
    """A hewn oak timber (a post, a girt, a beam): lit along its top and left
    edges, shaded on its right and lower edges, adze marks, checks (the long
    cracks in old oak), a peg head at its ends."""
    room.rect(x0, y0, x1, y1, ramp(TIMBER, tone))
    horizontal = (x1 - x0) > (y1 - y0)
    if rnd is not None:
        # Grain along the timber.
        for _ in range(int(max(x1 - x0, y1 - y0) / 3)):
            if horizontal:
                gy, gx = rnd.uniform(y0 + 0.6, y1 - 0.6), rnd.uniform(x0, x1 - 4)
                room.rect(gx, gy, gx + rnd.uniform(3, 10), gy + 0.25, ramp(TIMBER, tone + rnd.choice((-0.12, 0.1))))
            else:
                gx, gy = rnd.uniform(x0 + 0.6, x1 - 0.6), rnd.uniform(y0, y1 - 4)
                room.rect(gx, gy, gx + 0.25, gy + rnd.uniform(3, 10), ramp(TIMBER, tone + rnd.choice((-0.12, 0.1))))
        # Adze marks: short scoops across the grain.
        for _ in range(int(max(x1 - x0, y1 - y0) / 7)):
            if horizontal:
                ax = rnd.uniform(x0 + 1, x1 - 2)
                room.line([(ax, y0 + 0.8), (ax + 0.9, y1 - 0.8)], ramp(TIMBER, tone - 0.15), 0.3)
            else:
                ay = rnd.uniform(y0 + 1, y1 - 2)
                room.line([(x0 + 0.8, ay), (x1 - 0.8, ay + 0.9)], ramp(TIMBER, tone - 0.15), 0.3)
        # A long check.
        if horizontal:
            cy, cx = (y0 + y1) / 2 + rnd.uniform(-0.6, 0.6), rnd.uniform(x0, x1 - 20)
            room.rect(cx, cy, cx + rnd.uniform(10, 20), cy + 0.3, ramp(TIMBER, 0.05))
        else:
            cx, cy = (x0 + x1) / 2 + rnd.uniform(-0.4, 0.4), rnd.uniform(y0, max(y0 + 1, y1 - 18))
            room.rect(cx, cy, cx + 0.3, cy + rnd.uniform(8, 16), ramp(TIMBER, 0.05))
    room.rect(x0, y0, x1, min(y1, y0 + 0.7), ramp(TIMBER, tone + 0.38))
    room.rect(x0, y0, min(x1, x0 + 0.7), y1, ramp(TIMBER, tone + 0.3))
    room.rect(x0, max(y0, y1 - 0.7), x1, y1, ramp(TIMBER, tone - 0.3))
    room.rect(max(x0, x1 - 0.7), y0, x1, y1, ramp(TIMBER, tone - 0.24))


def floorboards(room, x0, y0, x1, y1, rnd, board=6.5):
    """Wide pine boards running left to right, joints staggered, each board
    its own shade: grain lines, knots, a few nail heads, wear in the middle
    of the room. Returns each board's rect (x0, y0, x1, y1), for marks
    that must sit on one board (wear.broken_board)."""
    boards = []
    y = y0
    while y < y1:
        h = min(board + rnd.uniform(-0.8, 0.8), y1 - y)
        x = x0 - rnd.uniform(0, 40)
        while x < x1:
            length = rnd.uniform(36, 80)
            a, b = max(x0, x), min(x1, x + length)
            if b - a > 0.5:
                t = 0.5 + rnd.uniform(-0.09, 0.09)
                room.rect(a, y, b, y + h, ramp(FLOOR, t))
                boards.append((a, y, b, y + h))
                # Grain: long thin streaks, a little wavy.
                for _ in range(int((b - a) * h / 14)):
                    gy = y + rnd.uniform(0.6, h - 0.6)
                    gx = rnd.uniform(a, b - 4)
                    gl = rnd.uniform(4, 16)
                    room.line([(gx, gy), (gx + gl / 2, gy + rnd.uniform(-0.35, 0.35)), (min(b, gx + gl), gy)],
                              ramp(FLOOR, t + rnd.choice((-0.1, -0.06, 0.08))), 0.25)
                # A knot now and then, the grain bent round it.
                if rnd.random() < 0.35:
                    kx, ky = rnd.uniform(a + 3, max(a + 3.1, b - 3)), y + rnd.uniform(1.6, h - 1.6)
                    room.ellipse(kx - 1.0, ky - 0.6, kx + 1.0, ky + 0.6, ramp(FLOOR, t - 0.2))
                    room.ellipse(kx - 0.5, ky - 0.3, kx + 0.4, ky + 0.25, ramp(FLOOR, t - 0.32))
                    room.line([(kx - 3.5, ky - 1.2), (kx, ky - 1.0), (kx + 3.5, ky - 1.2)], ramp(FLOOR, t - 0.1), 0.25)
                # The lit upper edge of the board, faint.
                room.rect(a, y, b, y + 0.3, ramp(FLOOR, t + 0.1))
                # The butt joint, with its nails.
                if b < x1:
                    room.rect(b - 0.4, y, b, y + h, ramp(FLOOR, 0.2))
                    for ny in (y + 1.2, y + h - 1.6):
                        room.rect(b - 1.5, ny, b - 0.9, ny + 0.6, ramp(IRON, 0.3))
            x += length
        # The seam between boards.
        room.rect(x0, y + h - 0.4, x1, y + h, ramp(FLOOR, 0.16))
        y += h
    return boards


def wear(room, cx, cy, rx, ry, strength=40):
    """Floor worn paler and smoother where people walk: a soft patch."""
    glow = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(glow).ellipse(((cx - rx) * S, (cy - ry) * S, (cx + rx) * S, (cy + ry) * S), fill=strength)
    glow = glow.filter(ImageFilter.GaussianBlur(4 * S))
    room.lay.paste(Image.new("RGBA", room.lay.size, B.rgb(FLOOR[-2])), (0, 0), glow)


# ---------------------------------------------------------------- the near wall and its door (LLM-1233)

# The near wall is cut away so the room shows; what is left of it is its sill
# beam, cut at the floor, across the whole bottom of the room, in the room's
# own top timber (Jeff: "nearly the same color as the top beam on the
# opposite wall"). The room's bottom-edge door is a gap cut in the beam with
# a sill in it; the client draws the door itself (near_door.py) in the gap.
NEAR_BEAM = 4.0            # the beam's depth, room px
NEAR_GAP = 20.0            # the doorway's width, room px
# Each room's bottom-edge door, by its ROOMS key (a structure id or a house
# type's art): the x of its middle, the plan's door `at` x
# (engine/sim/roomlayout/layouts.json; near_door.py --check holds them equal).
NEAR_DOORS = {
    "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9": 224,    # the Tavern's common room: the street door
    "tavern_guest": 72,                             # a Tavern guest room: the door to the hall
    "019d98af-ac9b-7833-8e03-5a7015bb5b0c": 64,     # the Inn's entry hall: the street door
    "inn_guest": 72,                                # an Inn guest room: the door to the hall
    "019e0e3c-56fb-71a2-96b3-0f0740b6077b": 56,     # Lewis's Workshop: the shop's doors
    "b6f5fdfb-ca48-492d-978e-55239b8e53a1": 104,    # Joseph's Mill: the doors under the lucam
    "019d98b1-5e4d-73fa-9fd3-21b119c37965": 104,    # the cider mill: the open bay
    "019d9dd0-27db-728f-843a-5c9276b340d1": 88,     # the Meeting House: the double door in the middle of the front
    "home_red_tiny": 56,
    "home_red_medium": 56,
    "home_red_small": 56,
    "home_blue_tiny": 56,
    "home_ironmaster": 40,                          # the Ironmaster's Cottage: its door a little west of the front's middle
}


def near_wall(room, key, w, h, rnd, tone=0.42):
    """The near wall's sill beam along the bottom (y h - NEAR_BEAM to h) with
    the doorway of NEAR_DOORS[key] cut in it: a hewn timber in the room's top
    timber tone, its upper edge a little uneven so it reads as a log and not
    a border; in the gap a worn plank sill, its inner edge dark and uneven,
    and past it the dark of the way through. Paint it last, over the floor."""
    by = h - NEAR_BEAM
    cx = NEAR_DOORS[key]
    lx0, lx1 = cx - NEAR_GAP / 2, cx + NEAR_GAP / 2
    for x0, x1 in ((0, lx0), (lx1, w)):
        timber(room, x0, by, x1, h, tone, rnd)
        x = x0
        while x < x1:
            nx = min(x1, x + rnd.uniform(3, 8))
            bump = rnd.uniform(-0.5, 0.6)
            if bump > 0:
                room.rect(x, by - bump, nx, by, ramp(TIMBER, tone + 0.18))
            else:
                room.rect(x, by, nx, by - bump, ramp(FLOOR, 0.3))
            x = nx
    # The beam's cut ends at the doorway: the left lit, the right in shade.
    room.rect(lx0 - 0.6, by, lx0, h, ramp(TIMBER, tone + 0.3))
    room.rect(lx1, by, lx1 + 0.6, h, ramp(TIMBER, max(0.0, tone - 0.18)))
    # The sill, worn lighter through the middle, and the dark beyond it.
    sill_y = by + 0.6
    room.rect(lx0, h - 1.2, lx1, h, ramp(SOOT, 0.12))
    room.rect(lx0, sill_y, lx1, h - 1.2, ramp(OAK, 0.36))
    room.poly([(lx0 + 4, sill_y + 0.6), (lx1 - 4, sill_y + 0.6), (lx1 - 6, h - 1.2), (lx0 + 6, h - 1.2)], ramp(OAK, 0.5))
    room.line([(lx0 + 2, sill_y + 1.6), (lx0 + 6, sill_y + 1.3)], ramp(OAK, 0.2), 0.25)
    x = lx0
    while x < lx1:
        nx = min(lx1, x + rnd.uniform(1.6, 3.2))
        room.rect(x, by - 0.1 + rnd.uniform(0, 0.4), nx, sill_y + 0.2, ramp(OAK, 0.16))
        x = nx


def way_wear(room, cx, cy, toward, seed):
    """The floor worn where everyone passes through a way at (cx, cy) — a
    door, the foot or the head of the stairs — the one cue for the places
    that are not otherwise obvious (Jeff): a soft pale patch, a stronger one
    right at the way, and scuffs along the boards thinning out into the room
    (toward: -1 the room is up the picture, +1 down). Paint it with the
    floor, before the walls and stairs, so they cover what reaches them."""
    wear(room, cx, cy + toward * 4, 11, 12, 150)
    wear(room, cx, cy, 8, 6, 170)
    sr = random.Random(seed)
    for _ in range(46):
        dy = sr.triangular(0.0, 13.0, 0.0)
        sx = cx + sr.gauss(0, 4.2 + dy * 0.35)
        sy = cy + toward * dy
        room.rect(sx, sy, sx + sr.uniform(0.8, 2.8), sy + 0.35, ramp(FLOOR, sr.uniform(0.62, 0.86)))


def wall_foot(room, x0, x1, y):
    """The sill timber where the back wall meets the floor, and the shadow
    line under it."""
    room.rect(x0, y - 2.2, x1, y, ramp(TIMBER, 0.42))
    room.rect(x0, y - 2.2, x1, y - 1.6, ramp(TIMBER, 0.72))
    room.rect(x0, y, x1, y + 1.2, ramp(FLOOR, 0.06))


def casement(room, x0, y0, x1, y1):
    """A small casement window with diamond leading in an oak frame;
    daylight through it, brighter in the upper panes."""
    timber(room, x0 - 1.6, y0 - 1.6, x1 + 1.6, y1 + 1.6, 0.42)
    for y in range(int(y0 * 4), int(y1 * 4)):
        yy = y / 4
        room.rect(x0, yy, x1, yy + 0.25, pane(0.9 - 0.7 * (yy - y0) / (y1 - y0)))
    # The diamond quarrels: leading at 45 degrees both ways.
    step = 2.6
    k = x0 - (y1 - y0)
    while k < x1:
        room.line([(max(x0, k), y0 + max(0, x0 - k)), (min(x1, k + (y1 - y0)), y0 + min(y1 - y0, x1 - k))],
                  ramp(GLASS, 0.15), 0.3)
        room.line([(max(x0, k), y1 - max(0, x0 - k)), (min(x1, k + (y1 - y0)), y1 - min(y1 - y0, x1 - k))],
                  ramp(GLASS, 0.15), 0.3)
        k += step
    # The mullion, the sill, a candlestick on it.
    timber(room, (x0 + x1) / 2 - 0.7, y0, (x0 + x1) / 2 + 0.7, y1, 0.42)
    room.rect(x0 - 2.4, y1 + 1.0, x1 + 2.4, y1 + 2.6, ramp(TIMBER, 0.55))
    room.rect(x0 - 2.4, y1 + 1.0, x1 + 2.4, y1 + 1.5, ramp(TIMBER, 0.85))
    room.rect(x0 - 2.4, y1 + 2.2, x1 + 2.4, y1 + 2.6, ramp(TIMBER, 0.2))
    cx = x1 - 3
    room.rect(cx - 1.4, y1 + 0.2, cx + 1.4, y1 + 1.0, ramp(PEWTER, 0.6))
    room.rect(cx - 0.5, y1 - 2.6, cx + 0.5, y1 + 0.2, ramp(PEWTER, 0.5))
    room.rect(cx - 0.45, y1 - 6.0, cx + 0.45, y1 - 2.6, ramp(LINEN, 0.9))


def pane(t):
    """A pane's colour, t from 0 (low in the window) to 1 (high): the
    daylight beyond the glass by day, and by night the dark sky, a little
    less dark high up."""
    return ramp(DAYLIGHT, t) if DAYLIGHT_ON else ramp(INDIGO, 0.05 + 0.3 * t)


def light_pool(room, x0, y0, x1, y1, strength=70):
    """Daylight from a window lying on the floor: a pale patch angled down
    and right, soft at its edges, fading toward its far end. None at night."""
    if not DAYLIGHT_ON:
        return
    glow = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(glow).polygon([(x0 * S, y0 * S), (x1 * S, y0 * S), ((x1 + 10) * S, y1 * S), ((x0 + 10) * S, y1 * S)],
                                 fill=strength)
    fade = Image.new("L", room.lay.size, 0)
    fd = ImageDraw.Draw(fade)
    for i in range(16):
        t = i / 16
        fd.rectangle((0, (y0 + (y1 - y0) * t) * S, room.lay.size[0], (y0 + (y1 - y0) * (t + 1 / 16)) * S),
                     fill=int(255 * (1 - 0.7 * t)))
    glow = ImageChops.multiply(glow.filter(ImageFilter.GaussianBlur(2.5 * S)), fade)
    room.lay.paste(Image.new("RGBA", room.lay.size, B.rgb(DAYLIGHT[0])), (0, 0), glow)


# ---------------------------------------------------------------- set dressing (on the room sheet)

def herb_bundles(room, x0, x1, y, rnd, n=4):
    """Bunches of herbs hung head-down to dry from a girt at y: stems tied
    with twine, leaves fanning out below."""
    for i in range(n):
        cx = x0 + (i + 0.5) * (x1 - x0) / n + rnd.uniform(-1, 1)
        drop = rnd.uniform(3.0, 5.0)
        room.line([(cx, y), (cx, y + drop)], ramp(STRAW, 0.4), 0.3)
        room.rect(cx - 0.7, y + drop, cx + 0.7, y + drop + 1.0, ramp(STRAW, 0.6))
        tone = rnd.uniform(0.3, 0.7)
        for k in range(9):
            a = math.radians(rnd.uniform(-35, 35))
            ln = rnd.uniform(3.5, 7.0)
            room.line([(cx, y + drop + 0.8), (cx + math.sin(a) * ln, y + drop + 0.8 + math.cos(a) * ln)],
                      ramp(HERB, tone + rnd.uniform(-0.2, 0.2)), 0.5)
        room.ellipse(cx - 1.4, y + drop + 5.5, cx + 1.4, y + drop + 8.0, ramp(HERB, tone - 0.15))


def peg_rail(room, x0, x1, y, rnd, things=("hat", "cloak")):
    """A board with turned pegs, and what hangs on them: a felt hat, a wool
    cloak, a basket."""
    room.rect(x0, y, x1, y + 1.6, ramp(TIMBER, 0.55))
    room.rect(x0, y, x1, y + 0.5, ramp(TIMBER, 0.85))
    pegs = [x0 + (i + 0.5) * (x1 - x0) / len(things) for i in range(len(things))]
    for px, thing in zip(pegs, things):
        room.rect(px - 0.5, y + 0.4, px + 0.5, y + 1.8, ramp(OAK, 0.7))
        if thing == "hat":
            room.ellipse(px - 4.0, y + 1.8, px + 4.0, y + 3.4, ramp(IRON, 0.25))
            room.rect(px - 2.2, y - 1.6, px + 2.2, y + 2.4, ramp(IRON, 0.3))
            room.rect(px - 2.2, y - 1.6, px + 2.2, y - 1.0, ramp(IRON, 0.55))
            room.rect(px - 2.2, y + 1.2, px + 2.2, y + 1.8, ramp(STRAW, 0.3))
        elif thing == "cloak":
            room.poly([(px - 1.4, y + 1.4), (px + 1.4, y + 1.4), (px + 4.4, y + 17), (px - 4.6, y + 17)], ramp(MADDER, 0.35))
            room.poly([(px - 1.4, y + 1.4), (px - 0.2, y + 1.4), (px - 2.4, y + 17), (px - 4.6, y + 17)], ramp(MADDER, 0.55))
            for fx in (px - 1.8, px + 1.0):
                room.line([(fx, y + 4), (fx + rnd.uniform(-0.6, 0.6), y + 16.5)], ramp(MADDER, 0.15), 0.35)
        elif thing == "basket":
            room.ellipse(px - 4, y + 2.5, px + 4, y + 9, ramp(STRAW, 0.45))
            room.line([(px - 3, y + 4), (px, y + 1.4), (px + 3, y + 4)], ramp(STRAW, 0.6), 0.5)
            for k in range(4):
                room.rect(px - 3.5, y + 4.4 + k * 1.2, px + 3.5, y + 4.7 + k * 1.2, ramp(STRAW, 0.25))


def shelf(room, x0, x1, y, rnd, wares=("jug", "plate", "bowl", "plate", "jug")):
    """A plank shelf on two brackets and the crockery on it: redware jugs
    and bowls, pewter plates stood on edge."""
    room.rect(x0, y, x1, y + 1.3, ramp(OAK, 0.7))
    room.rect(x0, y, x1, y + 0.4, ramp(OAK, 0.92))
    room.rect(x0, y + 1.3, x1, y + 1.7, ramp(PLASTER, 0.25))
    for bx in (x0 + 2, x1 - 3):
        room.poly([(bx, y + 1.3), (bx + 1.2, y + 1.3), (bx + 1.2, y + 4.5)], ramp(OAK, 0.5))
    step = (x1 - x0) / len(wares)
    for i, ware in enumerate(wares):
        cx = x0 + (i + 0.5) * step
        if ware == "jug":
            room.ellipse(cx - 1.9, y - 4.6, cx + 1.9, y + 0.2, ramp(REDWARE, 0.5))
            room.rect(cx - 1.0, y - 6.0, cx + 1.0, y - 4.2, ramp(REDWARE, 0.45))
            room.ellipse(cx - 1.4, y - 4.2, cx - 0.2, y - 2.0, ramp(REDWARE, 0.85))
            room.line([(cx + 1.6, y - 5.0), (cx + 2.8, y - 3.6), (cx + 1.8, y - 1.6)], ramp(REDWARE, 0.35), 0.45)
        elif ware == "bowl":
            room.ellipse(cx - 2.6, y - 2.6, cx + 2.6, y + 0.2, ramp(REDWARE, 0.55))
            room.ellipse(cx - 2.3, y - 2.6, cx + 2.3, y - 1.4, ramp(REDWARE, 0.25))
        else:
            room.ellipse(cx - 2.8, y - 5.6, cx + 2.8, y + 0.1, ramp(PEWTER, 0.55))
            room.ellipse(cx - 1.8, y - 4.6, cx + 1.8, y - 0.9, ramp(PEWTER, 0.42))
            room.ellipse(cx - 2.2, y - 5.2, cx - 0.4, y - 3.4, ramp(PEWTER, 0.95))


def broom(room, x, y, h):
    """A besom broom leaning against the wall, its foot at (x, y)."""
    room.line([(x + 3.0, y - h), (x + 0.6, y - 5.5)], ramp(OAK, 0.6), 0.6)
    room.poly([(x - 1.0, y - 6.0), (x + 2.0, y - 6.4), (x + 3.0, y), (x - 2.4, y)], ramp(STRAW, 0.5))
    for k in range(5):
        bx = x - 1.6 + k * 1.1
        room.line([(bx + 0.6, y - 5.8), (bx, y - 0.2)], ramp(STRAW, 0.3 if k % 2 else 0.75), 0.25)
    room.rect(x - 1.0, y - 6.0, x + 2.2, y - 5.2, ramp(STRAW, 0.15))


def rag_rug(room, x0, y0, x1, y1, rnd):
    """A braided rag rug on the floor: an oval of braided rings in old,
    faded cloth colours, close in tone, each ring a run of slanted braid
    ticks."""
    cols = (MADDER, STRAW, INDIGO, LINEN, MADDER, STRAW, INDIGO)
    rings = 6
    cx, cy, rx, ry = (x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2, (y1 - y0) / 2
    room.ellipse(x0 + 0.8, y0 + 1.0, x1 + 0.8, y1 + 1.0, ramp(FLOOR, 0.12))
    for i in range(rings):
        f = 1 - i / rings
        col = cols[i % len(cols)]
        room.ellipse(cx - rx * f, cy - ry * f, cx + rx * f, cy + ry * f, ramp(col, 0.4))
        n = int(40 * f) + 8
        for k in range(n):
            a = 2 * math.pi * (k + 0.5 * (i % 2)) / n
            px, py = cx + rx * (f - 0.06) * math.cos(a), cy + ry * (f - 0.08) * math.sin(a)
            room.line([(px - 0.4, py - 0.3), (px + 0.4, py + 0.3)], ramp(col, 0.22), 0.3)
            room.line([(px - 0.4, py - 0.7), (px + 0.2, py - 0.3)], ramp(col, 0.6), 0.25)


# ---------------------------------------------------------------- the hearth

def hearth(room, x0, x1, top, wall_bottom, fire_box, rnd, irons=(0, 0)):
    """A fieldstone hearth and chimney breast on the back wall, from x0 to x1,
    the breast rising to top; fire_box (x, y, w, h) is the opening the fire
    plays in. An oak lintel over the mouth, tools by it, a stone apron on
    the floor. The trammel and pot over the fire hang in the fire's front
    layer (trammel_pot), so its flames rise behind them. irons (dx, dy)
    moves the fire irons off their place at the apron's right end."""
    fx, fy, fw, fh = fire_box
    room.rect(x0, top, x1, wall_bottom, ramp(MORTAR, 0.4))
    y = wall_bottom
    row = 0
    while y > top + 0.5:
        h = rnd.uniform(3.2, 4.6)
        t0 = max(top, y - h)
        x = x0 - (row % 2) * rnd.uniform(1.5, 3.0)
        while x < x1:
            w = rnd.uniform(4.5, 8.0)
            a, b = max(x0, x + 0.3), min(x1, x + w - 0.3)
            # A last course under 0.6 px tall would draw an inverted stone.
            if b - a > 1.0 and y - t0 > 0.6:
                tone = 0.5 + rnd.uniform(-0.18, 0.16)
                room.d.rounded_rectangle((a * S, (t0 + 0.3) * S, b * S, (y - 0.3) * S), radius=int(1.2 * S),
                                         fill=ramp(STONE, tone))
                room.speckle(a + 0.4, t0 + 0.8, b - 0.4, y - 0.8, (b - a) * h / 2.5, STONE,
                             (tone - 0.14, tone + 0.12), rnd, (0.25, 0.5))
                room.d.rounded_rectangle((a * S, (t0 + 0.3) * S, b * S, (t0 + 1.0) * S), radius=int(0.5 * S),
                                         fill=ramp(STONE, tone + 0.26))
                room.rect(a, t0 + 0.6, a + 0.5, y - 0.6, ramp(STONE, tone + 0.18))
                room.rect(b - 0.7, t0 + 1.0, b - 0.3, y - 0.3, ramp(STONE, tone - 0.24))
                room.rect(a + 0.4, y - 1.0, b - 0.3, y - 0.3, ramp(STONE, tone - 0.2))
            x += w
        y = t0
        row += 1
    # Soot staining up the breast above the mouth.
    soot = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(soot).ellipse(((fx - 2) * S, (top - 4) * S, (fx + fw + 2) * S, (fy + 2) * S), fill=120)
    soot = soot.filter(ImageFilter.GaussianBlur(3 * S))
    room.lay.paste(Image.new("RGBA", room.lay.size, B.rgb(SOOT[1])), (0, 0), soot)
    # The mouth under an oak lintel.
    room.rect(fx, fy, fx + fw, fy + fh, ramp(SOOT, 0.3))
    room.rect(fx + 1, fy + 1, fx + fw - 1, fy + fh, ramp(SOOT, 0.05))
    timber(room, fx - 2.5, fy - 3.4, fx + fw + 2.5, fy, 0.45, rnd)
    # The stone apron on the floor in front of it: big flat slabs.
    ax0, ax1 = fx - 5, fx + fw + 5
    room.rect(ax0 - 0.6, wall_bottom, ax1 + 0.6, wall_bottom + 6.4, ramp(STONE, 0.15))
    sx = ax0
    while sx < ax1:
        sw = min(ax1 - sx, rnd.uniform(6, 10))
        tone = 0.62 + rnd.uniform(-0.08, 0.08)
        room.rect(sx + 0.2, wall_bottom, sx + sw - 0.2, wall_bottom + 5.8, ramp(STONE, tone))
        room.rect(sx + 0.2, wall_bottom, sx + sw - 0.2, wall_bottom + 0.9, ramp(STONE, tone + 0.22))
        room.speckle(sx + 0.6, wall_bottom + 1.2, sx + sw - 0.6, wall_bottom + 5.2, sw * 2, STONE, (tone - 0.12, tone + 0.1), rnd)
        sx += sw
    # Fire irons and a pail of kindling by the hearth.
    ix, iy = ax1 + irons[0], wall_bottom + irons[1]
    room.line([(ix - 1.0, iy - 10), (ix + 0.4, iy + 1.0)], ramp(IRON, 0.45), 0.4)
    room.line([(ix + 0.6, iy - 9), (ix + 1.4, iy + 1.0)], ramp(IRON, 0.35), 0.4)
    room.ellipse(ix - 2.0, iy - 10.8, ix + 0.2, iy - 9.4, ramp(IRON, 0.6))


## A hearth fire's sheet is FIRE_LAYERS pictures of its firebox side by side:
## the back, the embers and the front. The client draws the flames between the
## embers and the front (hearth_fire.gdshader, LLM-1262), rising from FIRE_BED
## of the picture's height down from its top.
FIRE_LAYERS = 3
FIRE_BED = 0.8
FIRE_SOLID = FIRE_PALETTE + IRON


def fire_layers(back, embers, front, solid=FIRE_SOLID):
    """A fire's sheet from its three Rooms (each w x h room px): the back and
    front in `solid`, the embers in FIRE alone, as the client's shader reads
    them."""
    pics = [shrink(back, solid), shrink(embers, FIRE), shrink(front, solid)]
    w, h = pics[0].size
    out = Image.new("RGBA", (w * FIRE_LAYERS, h), (0, 0, 0, 0))
    for k, pic in enumerate(pics):
        out.paste(pic, (k * w, 0))
    return out


def trammel_pot(room, w):
    """The trammel, a ratcheted iron bar down from inside the flue, an S hook
    and a black pot on it: over a fire w room px wide (its front layer, in
    the fire's room px)."""
    tx = w / 2
    room.rect(tx - 0.35, 0, tx + 0.35, 4.2, ramp(IRON, 0.45))
    for k in range(4):
        room.rect(tx + 0.35, 0.6 + k, tx + 0.8, 1.0 + k, ramp(IRON, 0.6))
    room.ellipse(tx - 2.8, 4.0, tx + 2.8, 8.2, ramp(IRON, 0.2))
    room.ellipse(tx - 2.2, 4.4, tx - 0.4, 6.0, ramp(IRON, 0.6))
    room.line([(tx - 2.6, 4.6), (tx, 3.4), (tx + 2.6, 4.6)], ramp(IRON, 0.5), 0.3)


def fire_strip(w, h, seed=0, over=trammel_pot, solid=FIRE_SOLID):
    """A home's or the Inn's fire, w x h room px (fire_layers): the back an
    ash bed, the back log and the andirons' rear legs; the embers a bed of
    coals under it, a glowing crack along the back log and its burnt end; the
    front a log across it, its end glowing, and the andirons' front legs and
    knobs. `over(room, w)` hangs a pot over it on the front (trammel_pot,
    in `solid` colours). The flames rise between the logs and behind the
    pot."""
    rnd = random.Random(seed)
    bed = h * FIRE_BED
    back, embers, front = Room(w, h), Room(w, h), Room(w, h)
    back.rect(1, h - 2.6, w - 1, h - 0.4, ramp(SOOT, 0.12))
    for ax in (2.5, w - 3.5):
        back.rect(ax + 0.3, h - 4.0, ax + 0.9, h - 0.6, ramp(IRON, 0.2))
    back.line([(1.6, bed + 0.4), (w - 2.4, bed - 1.2)], ramp(OAK, 0.18), 2.0)
    back.line([(1.8, bed - 0.2), (w - 2.6, bed - 1.8)], ramp(OAK, 0.3), 0.5)
    embers.speckle(1.6, h - 2.4, w - 1.6, h - 0.6, w * 2.2, FIRE, (0.3, 0.55, 0.75), rnd, (0.35, 0.7))
    embers.rect(2.2, h - 1.4, w - 2.2, h - 0.6, ramp(FIRE, 0.4))
    embers.line([(3.6, bed - 0.1), (w - 4.2, bed - 1.3)], ramp(FIRE, 0.55), 0.4)
    embers.ellipse(w - 3.6, bed - 2.4, w - 1.8, bed - 0.4, ramp(FIRE, 0.7))
    front.line([(2.4, h - 1.6), (w - 3.0, h - 3.6)], ramp(OAK, 0.24), 2.0)
    front.line([(2.6, h - 2.4), (w - 3.2, h - 4.3)], ramp(OAK, 0.4), 0.5)
    front.ellipse(1.4, h - 2.8, 3.4, h - 0.8, ramp(FIRE, 0.6))
    front.ellipse(1.9, h - 2.3, 2.9, h - 1.3, ramp(FIRE, 0.85))
    for ax in (2.5, w - 3.5):
        front.rect(ax, h - 3.2, ax + 0.9, h - 0.4, ramp(IRON, 0.35))
        front.ellipse(ax - 0.3, h - 4.6, ax + 1.2, h - 3.1, ramp(IRON, 0.55))
        front.rect(ax + 0.1, h - 4.4, ax + 0.5, h - 4.0, ramp(IRON, 0.8))
    if over is not None:
        over(front, w)
    return fire_layers(back, embers, front, solid)


# ---------------------------------------------------------------- furniture

def coverlet(room, x0, y0, x1, y1, cols, rnd, pattern="check"):
    """A woven wool coverlet over a bed, kept inside its rect: a small
    two-tone check of cols crossed by thin undyed threads (pattern "check",
    a linsey-woolsey), a plaid with a ground of cols ("plaid"), or overshot
    diamonds in cols on undyed linen ("overshot"); soft folds down its length, its left edge lit and its right
    in shade."""
    # Woven on a layer of its own and pasted inside the rect, so a pattern
    # that runs past the edges is trimmed there.
    saved_lay, saved_d = room.lay, room.d
    room.lay = Image.new("RGBA", saved_lay.size, (0, 0, 0, 0))
    room.d = ImageDraw.Draw(room.lay)
    if pattern == "check":
        room.rect(x0, y0, x1, y1, ramp(cols, 0.42))
        cell = 2.0
        j = 0
        y = y0
        while y < y1:
            i = 0
            x = x0
            while x < x1:
                if (i + j) % 2 == 0:
                    room.rect(x, y, x + cell, y + cell, ramp(cols, 0.58))
                x += cell
                i += 1
            y += cell
            j += 1
        for k in range(int((x1 - x0) / 6) + 1):
            room.rect(x0 + 3 + k * 6, y0, x0 + 3.35 + k * 6, y1, ramp(LINEN, 0.45))
        for k in range(int((y1 - y0) / 6) + 1):
            room.rect(x0, y0 + 3 + k * 6, x1, y0 + 3.35 + k * 6, ramp(LINEN, 0.45))
    elif pattern == "plaid":
        # A homespun plaid: a ground of cols, indigo bands both ways of
        # uneven widths and spacing, a little darker where they cross (warp
        # and weft of one colour), a thin madder line in some of the gaps;
        # all of it dull, close in tone, the band edges broken by the wool's
        # flecks so it reads as cloth, not a printed tartan.
        room.rect(x0, y0, x1, y1, ramp(cols, 0.38))

        def bands(lo, hi):
            out, at = [], lo + rnd.uniform(0.5, 2.5)
            while at < hi:
                w = rnd.uniform(2.2, 4.4)
                out.append((at, w))
                at += w + rnd.uniform(3.6, 6.4)
            return out
        across, down = bands(x0, x1), bands(y0, y1)
        for bx, bw in across:
            room.rect(bx, y0, bx + bw, y1, ramp(INDIGO, 0.3))
        for by, bh in down:
            room.rect(x0, by, x1, by + bh, ramp(INDIGO, 0.3))
            for bx, bw in across:
                room.rect(bx, by, bx + bw, by + bh, ramp(INDIGO, 0.18))
        for (bx, bw), (nx, _w) in zip(across, across[1:]):
            if rnd.random() < 0.6:
                lx = (bx + bw + nx) / 2
                room.rect(lx - 0.2, y0, lx + 0.2, y1, ramp(MADDER, 0.32))
        for (by, bh), (ny, _h) in zip(down, down[1:]):
            if rnd.random() < 0.6:
                ly = (by + bh + ny) / 2
                room.rect(x0, ly - 0.2, x1, ly + 0.2, ramp(MADDER, 0.32))
        room.speckle(x0, y0, x1, y1, (x1 - x0) * (y1 - y0) / 3, cols, (0.28, 0.5), rnd, (0.3, 0.6))
        room.speckle(x0, y0, x1, y1, (x1 - x0) * (y1 - y0) / 5, INDIGO, (0.2, 0.36), rnd, (0.3, 0.6))
    else:
        room.rect(x0, y0, x1, y1, ramp(LINEN, 0.5))
        size = 5.0
        cy = y0 + size / 2
        r = 0
        while cy < y1 + size:
            cx = x0 + (size / 2 if r % 2 else 0)
            while cx < x1 + size:
                room.poly([(cx, cy - size / 2), (cx + size / 2, cy), (cx, cy + size / 2), (cx - size / 2, cy)],
                          ramp(cols, 0.42))
                room.poly([(cx, cy - size / 4), (cx + size / 4, cy), (cx, cy + size / 4), (cx - size / 4, cy)],
                          ramp(LINEN, 0.42))
                cx += size
            cy += size / 2
            r += 1
    woven = room.lay
    room.lay, room.d = saved_lay, saved_d
    box = tuple(int(round(v * S)) for v in (x0, y0, x1, y1))
    room.lay.alpha_composite(woven.crop(box), box[:2])
    # Folds: a darker run down the length with a lit crest beside it.
    for fx in (x0 + (x1 - x0) * 0.33, x0 + (x1 - x0) * 0.7):
        drift = rnd.uniform(-0.8, 0.8)
        shade = Image.new("L", room.lay.size, 0)
        ImageDraw.Draw(shade).line([(fx * S, (y0 + 2) * S), ((fx + drift) * S, (y1 - 0.5) * S)], fill=90,
                                   width=int(0.9 * S))
        room.lay.paste(Image.new("RGBA", room.lay.size, (20, 14, 10, 255)), (0, 0), shade)
        lit = Image.new("L", room.lay.size, 0)
        ImageDraw.Draw(lit).line([((fx - 1.0) * S, (y0 + 2) * S), ((fx - 1.0 + drift) * S, (y1 - 0.5) * S)], fill=60,
                                 width=int(0.5 * S))
        room.lay.paste(Image.new("RGBA", room.lay.size, (250, 240, 220, 255)), (0, 0), lit)
    room.rect(x0, y0, x0 + 0.8, y1, ramp(cols, 0.75))
    room.rect(x1 - 0.8, y0, x1, y1, ramp(cols, 0.2))


def pillow(room, cx, y, cols, tone=0.0):
    """A fat pillow 21 px wide and 8.5 deep, propped on the headboard, for a
    whole sleeper's head: a dark edge, a lit top, the hollow the head leaves."""
    def slab(x0, y0, x1, y1, r, t):
        room.d.rounded_rectangle(((cx + x0) * S, (y + y0) * S, (cx + x1) * S, (y + y1) * S), radius=int(r * S), fill=ramp(cols, t + tone))
    slab(-10.5, 0, 10.5, 8.5, 3.2, 0.2)
    slab(-10, 0.5, 10, 8.0, 2.8, 0.72)
    slab(-9, 1.0, 6.5, 4.5, 2.0, 0.97)
    slab(-6, 3.0, 6, 7.0, 2.0, 0.6)


def rope_bed(room, x, y, w, h, cover, rnd, pattern="check"):
    """A joined oak bed in the rooms' view, head to the back wall, seen from
    above at a slant: the tall panelled headboard against the wall; the
    mattress's top under the coverlet, a little narrower toward the head as
    it recedes; the coverlet hanging over the foot as a darker front face;
    the low footboard showing its lit top edge and its front, on short legs;
    side rails along both sides, the right one in shade (light from the
    upper left). The coverlet's top starts 12 px below the bed's top, where
    the room's `covers` rect starts, so a sleeper's head shows on the pillow
    above it, and everything down to the footboard is inside that rect."""
    head_bot = y + 10            # the headboard's foot, where the mattress begins
    top_end = y + h - 12.5       # the far edge of the drape: the mattress top ends here
    drape_end = y + h - 7        # the coverlet's hem, over the footboard
    foot_top = y + h - 7.5       # the footboard's top edge
    # The far (head) end is narrower than the near (foot) end: the bed
    # recedes toward the wall.
    inset_head, inset_foot = 5.4, 1.6
    head_l, head_r = x + 2.6, x + w - 2.6

    # The side rails and the frame under the mattress: a dark trapezoid,
    # the right side's face in shade.
    room.poly([(x + inset_head - 1.4, head_bot), (x + w - inset_head + 1.4, head_bot),
               (x + w - inset_foot + 1.4, foot_top), (x + inset_foot - 1.4, foot_top)], ramp(OAK, 0.3))
    room.poly([(x + w - inset_head + 0.2, head_bot), (x + w - inset_head + 1.4, head_bot),
               (x + w - inset_foot + 1.4, foot_top), (x + w - inset_foot + 0.2, foot_top)], ramp(OAK, 0.16))
    room.poly([(x + inset_head - 1.4, head_bot), (x + inset_head - 0.6, head_bot),
               (x + inset_foot - 0.6, foot_top), (x + inset_foot - 1.4, foot_top)], ramp(OAK, 0.6))

    # The headboard: a frame with two panels, a lit top rail, tall turned
    # posts with finials.
    # Everything stays inside the bed's rect (the client cuts the piece by
    # it): the finials' tops at the rect's top edge.
    room.rect(head_l + 1, y + 2.4, head_r - 1, head_bot, ramp(OAK, 0.5))
    room.rect(head_l + 1, y + 2.4, head_r - 1, y + 3.4, ramp(OAK, 0.92))
    for px0, px1 in ((head_l + 3.6, x + w / 2 - 1), (x + w / 2 + 1, head_r - 3.6)):
        room.rect(px0, y + 4.4, px1, y + 8.6, ramp(OAK, 0.34))
        room.rect(px0, y + 4.4, px1, y + 4.9, ramp(OAK, 0.16))
        room.rect(px0, y + 8.0, px1, y + 8.6, ramp(OAK, 0.66))
    for px in (head_l - 0.2, head_r - 2.6):
        room.rect(px, y + 1.8, px + 3, head_bot + 1.5, ramp(OAK, 0.56))
        room.rect(px, y + 1.8, px + 1, head_bot + 1.5, ramp(OAK, 0.82))
        room.rect(px + 2.2, y + 1.8, px + 3, head_bot + 1.5, ramp(OAK, 0.32))
        room.ellipse(px - 0.2, y, px + 3.2, y + 3.0, ramp(OAK, 0.72))
        room.ellipse(px + 0.3, y + 0.4, px + 1.5, y + 1.6, ramp(OAK, 0.98))
        room.rect(px, y + 5.4, px + 3, y + 6.0, ramp(OAK, 0.3))

    # The coverlet's top surface: woven, then trimmed to the receding
    # trapezoid by the frame drawn back over its corners.
    coverlet(room, x + inset_foot, head_bot + 2, x + w - inset_foot, top_end, cover, rnd, pattern)
    for side in (-1, 1):
        if side < 0:
            pts = [(x + inset_foot - 0.1, head_bot + 2), (x + inset_head, head_bot + 2), (x + inset_foot, top_end),
                   (x + inset_foot - 0.1, top_end)]
        else:
            pts = [(x + w - inset_head, head_bot + 2), (x + w - inset_foot + 0.1, head_bot + 2),
                   (x + w - inset_foot + 0.1, top_end), (x + w - inset_foot, top_end)]
        room.poly(pts, ramp(OAK, 0.3 if side < 0 else 0.16))
    # The mattress top lit toward the head and the left, a little shade
    # toward the foot.
    light = Image.new("L", room.lay.size, 0)
    ImageDraw.Draw(light).polygon([((x + inset_head) * S, (head_bot + 2) * S), ((x + w * 0.55) * S, (head_bot + 2) * S),
                                   ((x + w * 0.35) * S, top_end * S), ((x + inset_foot) * S, top_end * S)], fill=34)
    room.lay.paste(Image.new("RGBA", room.lay.size, (255, 246, 222, 255)), (0, 0),
                   light.filter(ImageFilter.GaussianBlur(2 * S)))
    # The coverlet over the foot: its front face hanging down, darker, the
    # hem a little uneven, wider than the top as it falls.
    front = [(x + inset_foot, top_end), (x + w - inset_foot, top_end),
             (x + w - inset_foot + 0.8, drape_end), (x + inset_foot - 0.8, drape_end)]
    room.poly(front, ramp(cover, 0.22))
    for k in range(5):
        fx = x + inset_foot + (k + 0.5) * (w - 2 * inset_foot) / 5
        room.line([(fx, top_end + 0.6), (fx + rnd.uniform(-0.4, 0.4), drape_end - 0.3)], ramp(cover, 0.1), 0.45)
    room.rect(x + inset_foot, top_end, x + w - inset_foot, top_end + 0.6, ramp(cover, 0.6))

    # The pillow and bolster on the mattress's head end, linen, seen from
    # above: lit tops, a shadow along their foot side.
    pillow(room, x + w / 2, y + 4, LINEN)
    # The sheet turned down over the coverlet's top edge.
    room.rect(x + inset_head - 0.2, y + 12, x + w - inset_head + 0.2, y + 14, ramp(LINEN, 0.88))
    room.rect(x + inset_head - 0.2, y + 13.4, x + w - inset_head + 0.2, y + 14, ramp(LINEN, 0.48))

    # The footboard: its lit top edge, its front face with a sunk panel,
    # short turned posts, the legs on the floor.
    room.rect(x + 0.5, foot_top, x + w - 0.5, foot_top + 1.1, ramp(OAK, 0.94))
    room.rect(x + 0.5, foot_top + 1.1, x + w - 0.5, y + h - 2.2, ramp(OAK, 0.5))
    room.rect(x + 5, foot_top + 2.0, x + w - 5, y + h - 3.2, ramp(OAK, 0.38))
    room.rect(x + 5, foot_top + 2.0, x + w - 5, foot_top + 2.5, ramp(OAK, 0.22))
    room.rect(x + 1, y + h - 2.8, x + w - 1, y + h - 2.2, ramp(OAK, 0.2))
    for px in (x, x + w - 3):
        room.rect(px, foot_top - 1.2, px + 3, y + h, ramp(OAK, 0.6))
        room.rect(px, foot_top - 1.2, px + 1, y + h, ramp(OAK, 0.84))
        room.rect(px + 2.2, foot_top - 1.2, px + 3, y + h, ramp(OAK, 0.3))
        room.ellipse(px, foot_top - 2.8, px + 3, foot_top - 0.4, ramp(OAK, 0.78))
        room.ellipse(px + 0.3, foot_top - 2.4, px + 1.5, foot_top - 1.4, ramp(OAK, 0.98))


def trestle_table(room, x, y, w, h, rnd=None, things=True):
    """A trestle table seen from above at a slant: a board top of two planks
    with grain, the front edge's thickness, two trestle legs and the
    stretcher below; on it a wooden trencher and spoon, a redware jug, a
    loaf."""
    top_h = h * 0.58
    rnd = rnd or random.Random(5)
    for lx in (x + 4, x + w - 7):
        room.rect(lx, y + top_h - 1, lx + 3, y + h - 1, ramp(OAK, 0.4))
        room.rect(lx, y + top_h - 1, lx + 1, y + h - 1, ramp(OAK, 0.64))
        room.rect(lx - 1.8, y + h - 2.4, lx + 4.8, y + h, ramp(OAK, 0.36))
        room.rect(lx - 1.8, y + h - 2.4, lx + 4.8, y + h - 1.9, ramp(OAK, 0.6))
    room.rect(x + 6, y + top_h + 3, x + w - 6, y + top_h + 4.8, ramp(OAK, 0.34))
    room.rect(x + 6, y + top_h + 3, x + w - 6, y + top_h + 3.5, ramp(OAK, 0.55))
    room.rect(x, y, x + w, y + top_h / 2, ramp(OAK, 0.78))
    room.rect(x, y + top_h / 2, x + w, y + top_h, ramp(OAK, 0.72))
    for _ in range(10):
        gy, gx = rnd.uniform(y + 0.6, y + top_h - 0.6), rnd.uniform(x, x + w - 6)
        room.rect(gx, gy, min(x + w, gx + rnd.uniform(4, 12)), gy + 0.25, ramp(OAK, rnd.choice((0.6, 0.66, 0.88))))
    room.rect(x, y + top_h / 2 - 0.3, x + w, y + top_h / 2 + 0.3, ramp(OAK, 0.3))
    room.rect(x, y, x + w, y + 0.7, ramp(OAK, 0.98))
    room.rect(x, y, x + 0.7, y + top_h, ramp(OAK, 0.9))
    room.rect(x, y + top_h, x + w, y + top_h + 2.4, ramp(OAK, 0.32))
    room.rect(x, y + top_h + 1.8, x + w, y + top_h + 2.4, ramp(OAK, 0.12))
    if things:
        # A trencher and spoon at the left, a jug at the right end, a loaf
        # between them ending clear of the jug, so none covers another at
        # any table width.
        room.ellipse(x + 4, y + 3.5, x + 12, y + 8.5, ramp(OAK, 0.5))
        room.ellipse(x + 5, y + 4.2, x + 11, y + 7.6, ramp(OAK, 0.62))
        room.line([(x + 9, y + 9.2), (x + 13, y + 7.6)], ramp(OAK, 0.4), 0.5)
        jx = x + w - 5
        lx1 = jx - 3.0
        lx0 = max(x + 13.6, lx1 - 7)
        # A table under 26 room px has no room for the loaf between the
        # trencher and the jug, so it has none.
        if lx1 - lx0 >= 4:
            room.ellipse(lx0, y + 2.2, lx1, y + 6.4, ramp(STRAW, 0.55))
            room.ellipse(lx0 + 0.6, y + 2.4, lx1 - 2, y + 4.4, ramp(STRAW, 0.85))
            room.line([(lx0 + 2, y + 3.0), (lx0 + 3, y + 5.4)], ramp(STRAW, 0.3), 0.3)
        room.ellipse(jx - 2.2, y + 1.0, jx + 2.2, y + 7.0, ramp(REDWARE, 0.5))
        room.ellipse(jx - 1.6, y + 1.4, jx - 0.2, y + 4.0, ramp(REDWARE, 0.85))
        room.rect(jx - 1.1, y + 0.2, jx + 1.1, y + 1.4, ramp(REDWARE, 0.42))


def blanket_chest(room, x, y, w, h):
    """A pine blanket chest seen from the front at a slant: the lid on top
    with its moulded edge, the front with two sunk panels, iron strap hinges
    over the lid's back edge, a lock plate and hasp, bracket feet."""
    lid_h = h * 0.36
    room.rect(x, y, x + w, y + lid_h, ramp(OAK, 0.8))
    room.rect(x, y, x + w, y + 0.7, ramp(OAK, 0.98))
    for hx in (x + 5, x + w - 9):
        room.rect(hx, y + 0.3, hx + 4, y + 1.3, ramp(IRON, 0.35))
        room.rect(hx, y + 0.3, hx + 4, y + 0.6, ramp(IRON, 0.7))
    room.rect(x, y + lid_h - 1.2, x + w, y + lid_h - 0.5, ramp(OAK, 0.62))
    room.rect(x, y + lid_h - 0.5, x + w, y + lid_h, ramp(OAK, 0.14))
    room.rect(x + 0.5, y + lid_h, x + w - 0.5, y + h - 1.6, ramp(OAK, 0.46))
    for px0, px1 in ((x + 2.5, x + w / 2 - 1.5), (x + w / 2 + 1.5, x + w - 2.5)):
        room.rect(px0, y + lid_h + 1.5, px1, y + h - 3.4, ramp(OAK, 0.34))
        room.rect(px0, y + lid_h + 1.5, px1, y + lid_h + 2.0, ramp(OAK, 0.18))
        room.rect(px0, y + h - 3.9, px1, y + h - 3.4, ramp(OAK, 0.6))
    room.rect(x + w / 2 - 1.4, y + lid_h + 0.4, x + w / 2 + 1.4, y + lid_h + 4.0, ramp(IRON, 0.45))
    room.rect(x + w / 2 - 0.3, y + lid_h + 1.4, x + w / 2 + 0.3, y + lid_h + 2.6, ramp(IRON, 0.05))
    room.rect(x + 0.5, y + h - 1.6, x + 3.5, y + h, ramp(OAK, 0.3))
    room.rect(x + w - 3.5, y + h - 1.6, x + w - 0.5, y + h, ramp(OAK, 0.3))
    room.rect(x + 3.5, y + h - 1.6, x + w - 3.5, y + h - 1.0, ramp(OAK, 0.22))


def cupboard(room, x, y, w, h):
    """A tall joined cupboard against the side wall, seen from the front: a
    moulded cornice, an open shelf of pewter and redware, two panelled doors,
    a drawer, a plinth on two feet."""
    room.rect(x + 0.5, y + 2, x + w - 0.5, y + h - 2, ramp(OAK, 0.5))
    room.rect(x + 0.5, y + 2, x + 1.2, y + h - 2, ramp(OAK, 0.72))
    room.rect(x, y, x + w, y + 2.6, ramp(OAK, 0.78))
    room.rect(x, y, x + w, y + 0.7, ramp(OAK, 0.98))
    room.rect(x, y + 1.4, x + w, y + 1.8, ramp(OAK, 0.5))
    room.rect(x, y + 2.6, x + w, y + 3.2, ramp(OAK, 0.18))
    # The open shelf: a pewter plate stood on edge, a redware cup.
    room.rect(x + 1.5, y + 4, x + w - 1.5, y + 14, ramp(OAK, 0.1))
    px = x + w * 0.38
    room.ellipse(px - 3.2, y + 5, px + 3.2, y + 12.6, ramp(PEWTER, 0.55))
    room.ellipse(px - 2.0, y + 6.2, px + 2.0, y + 11.4, ramp(PEWTER, 0.42))
    room.ellipse(px - 2.6, y + 5.6, px - 0.6, y + 8.4, ramp(PEWTER, 0.95))
    cx = x + w - 3.6
    room.rect(cx - 1.4, y + 9.4, cx + 1.4, y + 13.4, ramp(REDWARE, 0.5))
    room.rect(cx - 1.4, y + 9.4, cx - 0.6, y + 13.4, ramp(REDWARE, 0.8))
    room.rect(x + 1, y + 13.4, x + w - 1, y + 15.2, ramp(OAK, 0.74))
    room.rect(x + 1, y + 13.4, x + w - 1, y + 13.9, ramp(OAK, 0.95))
    for dy0, dy1 in ((y + 17, y + 30), (y + 31, y + h - 10)):
        room.rect(x + 1.5, dy0, x + w - 1.5, dy1, ramp(OAK, 0.56))
        room.rect(x + 3, dy0 + 1.6, x + w - 3, dy1 - 1.6, ramp(OAK, 0.4))
        room.rect(x + 3, dy0 + 1.6, x + w - 3, dy0 + 2.1, ramp(OAK, 0.22))
        room.rect(x + 3, dy1 - 2.1, x + w - 3, dy1 - 1.6, ramp(OAK, 0.7))
        room.ellipse(x + w - 3.8, (dy0 + dy1) / 2 - 0.7, x + w - 2.4, (dy0 + dy1) / 2 + 0.7, ramp(IRON, 0.65))
    room.rect(x + 1.5, y + h - 9, x + w - 1.5, y + h - 3.4, ramp(OAK, 0.54))
    room.rect(x + 1.5, y + h - 9, x + w - 1.5, y + h - 8.5, ramp(OAK, 0.82))
    room.ellipse(x + w / 2 - 1, y + h - 6.8, x + w / 2 + 1, y + h - 5.0, ramp(IRON, 0.6))
    room.rect(x + 0.5, y + h - 3.4, x + w - 0.5, y + h - 1.6, ramp(OAK, 0.32))
    room.rect(x + 0.5, y + h - 1.6, x + 3, y + h, ramp(OAK, 0.3))
    room.rect(x + w - 3, y + h - 1.6, x + w - 0.5, y + h, ramp(OAK, 0.3))


# ---------------------------------------------------------------- checks

def room_entry(key, path=ROOMS_GD):
    """The room's pieces, covers and anims from interior_rooms.gd, as
    {"pieces": [(x, y, w, h, sort_y)], "covers": {bed: (x, y, w, h)},
    "anims": [(sheet, frames, x, y)], "sheets": {sheet, pieces_sheet},
    "size": (w, h), "density": d, "daylight": its daylight sheet or None,
    "wear": {condition: {sheet, pieces_sheet, daylight}}}."""
    text = open(path, encoding="utf-8").read()
    m = re.search(r'\n    "%s": \{(.*?)\n    \},' % re.escape(key), text, re.S)
    if not m:
        raise ValueError("no room %s in %s" % (key, path))
    body = m.group(1)
    num = r"(-?\d+)"
    pieces = [tuple(int(v) for v in p) for p in re.findall(
        r'\{"x": %s, "y": %s, "w": %s, "h": %s, "sort_y": %s(?:, "when": "\w+")?(?:, "piece": "\w+")?\}' % (num, num, num, num, num),
        body.split('"covers"')[0].split('"anims"')[0])]
    covers = {k: tuple(int(v) for v in r) for k, *r in re.findall(
        r'"(\w+)": \{"x": %s, "y": %s, "w": %s, "h": %s\}' % (num, num, num, num),
        body.split('"covers"')[1].split('"anims"')[0])} if '"covers"' in body else {}
    anims = [(s, int(f), int(x), int(y)) for s, f, x, y in re.findall(
        r'\{"sheet": "([^"]+)", "frames": (\d+), "fps": [\d.]+, "x": (-?\d+), "y": (-?\d+)', body)]
    # The room's own sheets: the first of each key (an anim's "sheet" comes
    # later and is not the room's).
    sheets = {}
    for k, v in re.findall(r'"(sheet|pieces_sheet)": "([^"]+)"', body):
        sheets.setdefault(k, v)
    tray = re.search(r'"tray": \{"x": %s, "y": %s, "w": %s, "h": %s' % (num, num, num, num), body)
    size = tuple(int(v) for v in re.search(r'"size": Vector2i\((\d+), (\d+)\)', body).groups())
    dm = re.search(r'"density": (\d+)', body)
    # The entry's own field, a line of its own at the entry's indent: not a
    # commented-out one, nor one nested deeper.
    lm = re.search(r'^        "daylight": "([^"]+)",?$', body, re.M)
    return {"tray": tuple(int(v) for v in tray.groups()) if tray else None, "pieces": pieces, "covers": covers, "anims": anims, "sheets": sheets, "size": size,
            "density": int(dm.group(1)) if dm else 1, "daylight": lm.group(1) if lm else None,
            "wear": _wear_entry(key, body)}


def _wear_entry(key, body):
    """The entry's own `wear` field (LLM-1263) as {condition: {field: sheet}}:
    a line of its own at the entry's indent, its conditions a line each
    inside it, each {"field": "sheet", ...} in any order; {} without one. A
    line in the block that is not a condition raises, so nothing in it goes
    unread."""
    m = re.search(r'^        "wear": \{\n(.*?)^        \},?$', body, re.M | re.S)
    if not m:
        return {}
    wear = {}
    for line in m.group(1).splitlines():
        cm = re.fullmatch(r'            "(\w+)": \{(.*)\},?', line)
        if cm is None:
            if line.strip() and not line.strip().startswith("#"):
                raise ValueError("%s: a line in wear that is not a condition: %r" % (key, line))
            continue
        pairs = re.findall(r'"(\w+)": "([^"]+)"', cm.group(2))
        fields = dict(pairs)
        # Every field a "field": "sheet" pair, each once: nothing else in it.
        rest = re.sub(r'"\w+": "[^"]+"', "", cm.group(2)).replace(",", "").strip()
        if cm.group(1) in wear or not fields or rest or len(fields) != len(pairs):
            raise ValueError("%s: wear condition %s twice, with no sheets, or with a field that is not one" % (key, cm.group(1)))
        wear[cm.group(1)] = fields
    return wear


# The sheets a room can wear, by their field in its interior_rooms.gd entry.
# A room of a building that wears opts in by declaring "wears" in its ROOMS
# spec: the fields that change when worn (all of these, or fewer when, say,
# its pieces look the same worn, LLM-1265). A room that declares none wears
# nothing.
WEARS = ("sheet", "pieces_sheet", "daylight")
CONDITIONS = ("worn", "badly_worn")


def check_wear(key, common, pieces, daylight, sheets, entry, wears=(), extra=None):
    """What is wrong with a room's sheets for wear (LLM-1263, LLM-1265): a
    room that declares `wears` is painted in every condition, each whole
    (every field in `wears`, the daylight only when the room has daylight);
    one that declares none has no worn sheets; and its entry in
    interior_rooms.gd names exactly the painted sheets, and no others.
    `extra`: the room's further sheets that can wear, by their field (the
    Tavern's bar flap, LLM-1480)."""
    extra = extra or {}
    res = "res://assets/interiors/%s.png"
    faults = []
    want = {}
    # A declared field the room has no sheet for (a room without daylight
    # declaring "daylight", or a misspelt field) would otherwise drop out of
    # the comparison and let the condition pass without it.
    bases = {"sheet": common, "pieces_sheet": pieces, "daylight": daylight, **extra}
    unknown = sorted(f for f in wears if not bases.get(f))
    if unknown:
        faults.append("%s: declares it wears %s, which it has no sheet for" % (key, unknown))
    for condition in CONDITIONS:
        names = {"sheet": common, "pieces_sheet": pieces, **extra}
        if daylight:
            names["daylight"] = daylight
        every = {field: "%s_%s" % (name, condition) for field, name in names.items()}
        names = {field: n for field, n in every.items() if field in wears}
        painted = [n for n in names.values() if n in sheets]
        stray = sorted(n for field, n in every.items() if field not in wears and n in sheets)
        if stray:
            faults.append("%s: %s painted, a sheet the room does not declare it wears" % (key, stray))
        if not wears:
            continue
        if len(painted) < len(names):
            faults.append("%s: %s painted only as %s, not all of %s" % (key, condition, painted, sorted(names.values())))
        want[condition] = {field: res % n for field, n in names.items()}
    if entry["wear"] != want:
        faults.append("%s: interior_rooms.gd wear is %s, the painted %s" % (key, entry["wear"], want))
    return faults


def check_daylight(key, spec, sheets, entry):
    """What is wrong with a room's daylight (split_daylight): its entry in
    interior_rooms.gd names the sheet the room declares ("daylight"), or
    none if it declares none; the sheet is the room's size; it holds some
    light, and no more than a window's worth of the room (a painter that
    drew anything else differently the second time would show here)."""
    name = spec.get("daylight")
    want = "res://assets/interiors/%s.png" % name if name else None
    if entry["daylight"] != want:
        return ["%s: interior_rooms.gd daylight is %s, the painted %s" % (key, entry["daylight"], want)]
    if not name:
        return []
    lit = sheets[name]
    w, h = spec["size"][0] * DENSITY, spec["size"][1] * DENSITY
    if lit.size != (w, h):
        return ["%s: %s is %s, not the room's size at density %d" % (key, name, lit.size, DENSITY)]
    n = w * h - lit.getchannel("A").histogram()[0]
    if n == 0:
        return ["%s: %s holds no daylight" % (key, name)]
    if n > w * h // 5:
        return ["%s: %s changes %d of %d pixels, more than windows light" % (key, name, n, w * h)]
    return []
