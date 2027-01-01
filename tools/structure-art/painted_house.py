"""A house painted large by an image model, made into the game's sheets (the Tavern,
LLM-1584; the Inn, LLM-1586; the Meeting House, LLM-1711).

The painting shows the house by day with its door shut. Out of that one picture this makes
the lit look and the steps of the door's swing, shrinks each, snaps it to the house's own
colours and gives it its outline and its shadow. The painter (tavern.py, inn.py, meeting_house.py) has the
painting's measures and its plan; a House holds them.

The plan is in units of 2 px, as in the other painters: u runs along the front from its left
corner (0) to its right one (UW), v from the front back along an end wall.
"""

import math
import os
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "..", "landscape-art"))
sys.path.insert(0, HERE)

import build as B       # noqa: E402  (the kit is on the path above)
import cider_mill as C  # noqa: E402  (snap, grounded, grid: how a painting becomes a sprite)

OUT_DIR = os.path.join(B.ROOT, "client", "assets", "structures")
SCRIPTS = os.path.join(B.ROOT, "client", "scripts")
LOOKS = ("default", "lit")
LIGHTS = ["fff0b8", "ffe08e", "fbc766", "eda948", "d08a36", "a86828", "7a4a20", "543218"]     # firelight, and what it falls on


def polygon(size, points, soft=0.0):
    mask = Image.new("L", size, 0)
    ImageDraw.Draw(mask).polygon(points, fill=255)
    return mask.filter(ImageFilter.GaussianBlur(soft)) if soft else mask


class House:
    """name: the sheets' name. const: its name in building_doors.gd. asset: its id.
    k: px of the frame for each px of the painting; at: the art's place on the frame.
    along, back: the plan's axes A and BV. anchor: frame px.
    flue, lamp (the lantern's horn), doorway (the shut leaf from its top left corner round,
    hinges on the left): on the painting. windows: a box round each light, how bright its
    fire is, and what stands in it ("", "cloth", "figure").
    angles: the steps of the door's swing, inward. floor: how far the floor's back edge
    drops from left to right, and how far a board runs aside on its way in.
    double: the doorway has two leaves that meet in its middle, each hinged on its own side.
    shadows: polygons on the frame."""

    def __init__(self, name, const, asset, painting, colours, wide, k, at, frame, along, back, anchor,
                 flue, lamp, doorway, windows, angles, floor, shadows, double=False):
        self.name, self.const, self.asset = name, const, asset
        self.palettes = C.ramp(colours), C.ramp(colours + LIGHTS)
        self.wide, self.k, self.at, self.frame = wide, k, at, frame
        self.along, self.back, self.anchor = along, back, anchor
        self.flue, self.lamp, self.doorway, self.windows = flue, lamp, doorway, windows
        self.angles, self.floor, self.shadows = angles, floor, shadows
        self.double = double
        self.painting = painting

    def on_frame(self, x, y):
        """A point of the painting on the frame, px."""
        return self.at[0] + x * self.k, self.at[1] + y * self.k

    # ------------------------------------------------------------ the painting

    def lighted(self, im):
        """The windows firelit, each its own brightness, the lantern burning, and a warm edge
        on the wall round them."""
        a = np.array(im).astype(float)
        r, g, b = a[..., 0], a[..., 1], a[..., 2]
        glass = (b >= r - 4) & (r + g + b < 420) & (a[..., 3] > 200)      # everything else in a window is warmer or paler
        warmth = np.zeros(r.shape)
        out = a.copy()
        for (x0, y0, x1, y1), fire, inside in self.windows:
            yy, xx = np.mgrid[y0:y1, x0:x1].astype(float)
            s, t = (xx - x0) / (x1 - x0), (yy - y0) / (y1 - y0)
            k = fire * (0.62 + 0.42 * t - 0.25 * (s - 0.5) ** 2)
            if inside == "cloth":           # drawn half across
                k = np.where(s < 0.45 + 0.05 * np.sin(t * 9), k * 0.6, k)
            elif inside == "figure":        # somebody at the table by the window
                body = (((s - 0.5) / 0.2) ** 2 + ((t - 0.5) / 0.15) ** 2 < 1) | (((s - 0.5) / 0.36) ** 2 + ((t - 1.0) / 0.38) ** 2 < 1)
                k = np.where(body, k * 0.4, k)
            shade = 0.88 + 0.24 * np.clip((r + g + b)[y0:y1, x0:x1] / 260, 0, 1)
            k = np.clip(k * shade, 0, 1)[..., None]
            fire_colour = np.array([96, 50, 22]) * (1 - k) + np.array([255, 216, 128]) * k
            here = glass[y0:y1, x0:x1]
            out[y0:y1, x0:x1, :3][here] = fire_colour[here]
            warmth[y0:y1, x0:x1][here] = k[..., 0][here]
        horn = np.array(polygon(im.size, self.lamp)) > 0
        out[..., :3][horn] = (255, 226, 146)
        lit = Image.fromarray((warmth * 255).astype("uint8"))
        near, wide = (np.array(lit.filter(ImageFilter.GaussianBlur(q))).astype(float) / 255 for q in (9, 24))
        halo = near + 0.9 * wide
        x, y = np.mean(self.lamp, axis=0)
        yy, xx = np.mgrid[0:a.shape[0], 0:a.shape[1]]
        halo = np.maximum(halo, 0.7 * np.exp(-(((xx - x) / 44.0) ** 2 + ((yy - y - 22) / 70.0) ** 2)))
        rest = ~(horn | (warmth > 0))
        glow = halo[..., None] * np.array([92, 52, 14]) * (0.35 + a[..., :3].mean(-1, keepdims=True) / 200)
        out[..., :3] = np.where(rest[..., None], np.clip(out[..., :3] + glow, 0, 255), out[..., :3])
        return Image.fromarray(out.round().astype("uint8"), "RGBA")

    def leaves(self):
        """Each leaf: the x of its hinges and of its free edge, on the painting."""
        (x0, _), (x1, _), _, _ = self.doorway
        return [(x0, (x0 + x1) / 2), (x1, (x0 + x1) / 2)] if self.double else [(x0, x1)]

    def swing(self, im, room, d, hinge, free, top, foot, slope, angle, lit):
        """One leaf on the picture of the room, swung `angle` degrees. top, foot: its hinge
        side's ends."""
        half = self.k / 2
        way = 1 if free > hinge else -1
        w = abs(free - hinge) * half
        du, dv = way * w * math.cos(math.radians(angle)), w * math.sin(math.radians(angle))
        fx, fy = (du + dv * self.back[0]) / half, (-du * self.along[1] + dv * self.back[1]) / half
        if fx * way <= 2:
            return                  # it stands behind its jamb
        k = (free - hinge) / fx
        leaf = im.transform(im.size, Image.AFFINE, (k, 0, hinge - k * hinge, slope * k - fy / fx, 1, -(slope * k - fy / fx) * hinge), Image.BICUBIC)
        shape = polygon(im.size, [(hinge, top - 40), (hinge + fx, top - 40 + fy), (hinge + fx, foot + fy), (hinge, foot)])
        dim = 0.62 if not lit else 0.8
        leaf = Image.merge("RGBA", [c.point(lambda v, q=q: min(255, int(v * q))) for c, q in zip(leaf.split()[:3], (dim, dim * (1 if not lit else 0.82), dim * (1 if not lit else 0.6)))] + [Image.new("L", im.size, 255)])
        room.paste(leaf, (0, 0), shape)
        d.line([(hinge + fx, top - 40 + fy), (hinge + fx, foot + fy)], fill=(30, 22, 16, 255), width=3)

    def open_door(self, im, angle, lit):
        """The door swung `angle` degrees inward on its hinges: the room behind it, and the
        leaf, narrower the wider it stands. Nothing outside the doorway changes."""
        (x0, y0), (x1, y1), (x2, y2), (x3, y3) = self.doorway
        room = Image.new("RGBA", im.size, (0, 0, 0, 0))
        d = ImageDraw.Draw(room)
        top, foot = min(y0, y1), max(y2, y3)
        # Flat tones out of the palette itself: a gradient would snap to every hue between.
        tones = [B.rgb(c) for c in (("120d0a", "1b140f", "2a1f17", "3c2d21") if not lit else ("543218", "7a4a20", "a86828", "d08a36"))]
        for y in range(int(top), int(foot) + 1):
            t = ((y - top) / (foot - top)) ** 1.4
            d.line((x0, y, x1, y), fill=tones[min(3, int(t * 4))])
        # The floor: boards running in, daylight or firelight on them.
        back = y3 - 34
        drop, aside = self.floor
        boards, seams = (B.rgb(c) for c in (("785c44", "503c2c") if not lit else ("eda948", "a86828")))
        d.polygon([(x0, back), (x1, back + drop), (x2, y2), (x3, y3)], fill=boards)
        for n in range(1, 6):
            s = n / 6
            d.line([(x3 + (x2 - x3) * s, y3 + (y2 - y3) * s), (x0 + (x1 - x0) * s + aside, back + drop * s)], fill=seams, width=2)
        # The leaves: the shut door's picture, each free edge gone back into the room.
        slope = (y1 - y0) / (x1 - x0)
        for hinge, free in self.leaves():
            self.swing(im, room, d, hinge, free, y0 + slope * (hinge - x0), y3 + (y2 - y3) * (hinge - x3) / (x2 - x3), slope, angle, lit)
        d.line([(x0, y0), (x1, y1)], fill=(18, 13, 11, 255), width=5)      # the head's shadow
        out = im.copy()
        out.paste(room, (0, 0), polygon(im.size, self.doorway))
        return out

    # ------------------------------------------------------------ the sheets

    def picture(self, lit=False, angle=0):
        im = self.painting()
        im = self.lighted(im) if lit else im
        if angle:
            im = self.open_door(im, angle, lit)
        art = C.snap(im, (self.wide, round(im.height * self.k)), palette=self.palettes[lit])
        return C.grounded(art, self.frame, self.at, self.shadows)

    def day_and_lit(self, angle=0):
        """The two looks. By night only what is brighter changes: the palette's other
        small differences stay as they are by day."""
        day, lit = self.picture(False, angle), self.picture(True, angle)
        a, b = np.array(day), np.array(lit)
        if not angle:
            same = b[..., :3].astype(int).sum(-1) <= a[..., :3].astype(int).sum(-1) + 6
            b[same] = a[same]
            lit = Image.fromarray(b, "RGBA")
        return day, lit

    def door_box(self):
        """The part of a frame that the open door changes, and two pixels round it."""
        xs, ys = zip(*(self.on_frame(*p) for p in self.doorway))
        return math.floor(min(xs)) - 2, math.floor(min(ys)) - 2, math.ceil(max(xs)) + 2, math.ceil(max(ys)) + 2

    def door_at(self):
        """The client's <const>_DOOR_AT and <const>_DOOR_FRAME."""
        x0, y0, x1, y1 = self.door_box()
        return (x0 - self.anchor[0], y0 - self.anchor[1]), (x1 - x0, y1 - y0)

    def flue_offset(self):
        """The flue from the anchor, world px (chimney_smoke.gd)."""
        x, y = self.on_frame(*np.mean(self.flue, axis=0))
        return round(x - self.anchor[0]), round(y - self.anchor[1])

    def doorway_px(self):
        """The frame's pixels that the doorway touches."""
        return np.array(polygon(self.frame, [self.on_frame(*p) for p in self.doorway]).filter(ImageFilter.MaxFilter(3))) > 0

    def paint(self):
        """The sheets, and what is wrong with the open doors."""
        shut = self.day_and_lit()
        box, doorway = self.door_box(), self.doorway_px()
        bad, cells = [], []
        inside = np.zeros((self.frame[1], self.frame[0]), bool)
        inside[box[1] + 1:box[3] - 1, box[0] + 1:box[2] - 1] = True
        steps = [self.day_and_lit(angle) for angle in self.angles]
        for look, name in enumerate(LOOKS):
            still = np.array(shut[look])
            for angle, pair in zip(self.angles, steps):
                swung = np.array(pair[look])
                changed = (swung != still).any(-1)
                if look == 0 and (changed & ~inside).any():
                    bad.append("the door open %d changes the %s frame outside its box" % (angle, name))
                if not changed[inside].any():
                    bad.append("the door does not open at %d in the %s frame" % (angle, name))
                # The lit frame keeps the day's pixels where nothing glows: so does the box round the doorway.
                swung[~doorway] = still[~doorway]
                cells.append(Image.fromarray(swung, "RGBA").crop(box))
        return {self.name + ".png": C.grid(list(shut), 2), self.name + "-door.png": C.grid(cells, len(self.angles))}, bad

    def problems(self, sheets, out, migration):
        """What differs from a fresh paint, and which numbers elsewhere are not the art's."""
        bad = []
        for name, sheet in sheets.items():
            path = os.path.join(out, name)
            saved = Image.open(path).convert("RGBA") if os.path.exists(path) else None
            if saved is None or saved.size != sheet.size or saved.tobytes() != sheet.tobytes():
                bad.append("%s is not what the script paints" % name)
        w, h = self.frame
        for k, look in enumerate(LOOKS):
            f = np.array(sheets[self.name + ".png"])[:, k * w:(k + 1) * w, 3]
            if f[0].any() or f[-1].any() or f[:, 0].any() or f[:, -1].any():
                bad.append("%s.png: the %s frame is cut off at its edge" % (self.name, look))
        place, size = self.door_at()
        wanted = {
            os.path.join(SCRIPTS, "building_doors.gd"): ["const %s_DOOR_AT := Vector2(%d, %d)\n" % ((self.const,) + place), "const %s_DOOR_FRAME := Vector2(%d, %d)\n" % ((self.const,) + size),
                                                         "const %s_DOOR_STEPS := %d\n" % (self.const, len(self.angles))],
            os.path.join(SCRIPTS, "chimney_smoke.gd"): ['"%s": Vector2(%d, %d),' % ((self.asset,) + self.flue_offset())],
            migration: ["anchor_x = (%d.0 / %d.0)::double precision, anchor_y = (%d.0 / %d.0)::double precision" % (self.anchor[0], w, self.anchor[1], h)]
            + ["('%s', %d, 0, %d, %d)" % (look, k * w, w, h) for k, look in enumerate(LOOKS)],
        }
        for path, lines in wanted.items():
            with open(path, encoding="utf-8") as f:
                text = f.read()
            bad += ["%s has no %s" % (os.path.basename(path), line.strip()) for line in lines if line not in text]
        return bad

    def save(self, out, check, migration):
        """Write the sheets to `out`, or check the ones there."""
        sheets, bad = self.paint()
        if check:
            bad += self.problems(sheets, out, migration)
            print("\n".join(bad) or "ok: %d sheets" % len(sheets))
            sys.exit(1 if bad else 0)
        if bad:
            sys.exit("\n".join(bad))
        os.makedirs(out, exist_ok=True)
        for name, sheet in sheets.items():
            sheet.save(os.path.join(out, name), optimize=True)
        print("painted %s; anchor %s, flue %s, door box at %s size %s" % ((self.name, self.anchor, self.flue_offset()) + self.door_at()))
