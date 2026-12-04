"""Hand-drawn body frames in the rig (LLM-1067 pilot).

The approved target's idle figures (target/views.py) and walk frames
(target/walk.py) are whole villagers drawn pixel by pixel. This module cuts
each one into the wardrobe's layers by colour and maps every target colour
onto its layer's placeholder ramp, so the dye system recolours them like any
painted layer. Where a layer is hidden by another in the target (the shirt
under the waistcoat, the shift under the bodice, the petticoat under the
apron, the breeches' top under the waistcoat hem, the skin under the
clothes), it is filled in, so each layer stands alone in any outfit.

The straight figure takes the man's frames, the curved figure the woman's.
A layer the frame does not wear (a skirt on the straight figure, a waistcoat
on the curved) falls back to the painted rig, as does every pose that is not
idle or walk. The head (skull, hair, coif) is stamped by heads.py on every
pose, so it is the same here and in painted poses.
"""
import os
import sys

from PIL import Image

import heads as HD
import poses as P
import rig as R

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
import views as V   # noqa: E402
import walk as W    # noqa: E402

OX, OY = 48, 26          # a target grid's (0, 0) in the 128 px cell

C3, C4 = R.SLOTS["c3"], R.SLOTS["c4"]
BRASS = R.hexrgb("d8b45a")     # waistcoat buttons: fixed, never dyed
IRON = R.hexrgb("c8c8be")      # knee and shoe buckles: fixed
LACE = R.hexrgb("e6dcc4")      # bodice lacing: fixed linen

LINEN = {"4": C4[0], "3": C4[1], "2": C4[2], "1": C4[3]}
SKIN = dict(HD.SKIN_MAP)
HAIR = set(HD.HAIR)

# Frames per (figure, facing): [idle] + six walk frames.
FRAMES = {
    ("straight", "south"): [V.MAN_SOUTH] + W.man_south(),
    ("straight", "north"): [V.MAN_NORTH] + W.man_north(),
    ("straight", "east"): [V.MAN_EAST] + W.man_east(),
    ("curved", "south"): [V.WOMAN_SOUTH] + W.woman_south(),
    ("curved", "north"): [V.WOMAN_NORTH] + W.woman_north(),
    ("curved", "east"): [V.WOMAN_EAST] + W.woman_east(),
}

TOOL_KEYS = ("tool", "tool_behind", "blade")


def _key(pose):
    """pack.body_key's identity for a pose (kept here to avoid an import
    cycle: pack imports layers, which imports this)."""
    # The figure is part of it: facing east as_figure leaves the joints as
    # they are, so the straight and curved side poses are otherwise equal.
    return (pose.figure, pose.facing,
            tuple(sorted((k, x, y) for k, (x, y) in pose.j.items())),
            tuple(sorted(pose.depth.items())),
            tuple(sorted((k, str(v)) for k, v in pose.extra.items() if k not in TOOL_KEYS)))


_LOOKUP = None


def frame_of(pose):
    """(figure, facing, n) when pose is a hand-drawn frame: n 0 is idle,
    1-6 the walk frames."""
    global _LOOKUP
    if _LOOKUP is None:
        _LOOKUP = {}
        for f in ("south", "north", "east"):
            bases = [P.idle(f)] + [P.walk(f, i) for i in range(6)]
            for fig in R.FIGURES:
                for n, base in enumerate(bases):
                    _LOOKUP[_key(R.as_figure(base, fig))] = (fig, f, n)
    return _LOOKUP.get(_key(pose))


# ---- cutting a frame into layers ---------------------------------------------------

def _cells(grid):
    return {(x, y): ch for y, r in enumerate(grid) for x, ch in enumerate(r) if ch != "."}


# Every target colour's place in its garment's shading: 0 light, 1 mid, 2 dark,
# 3 outline.
TONE = {}
for _t, _chars in enumerate(("48yzfJDEgj", "37txCI", "26rvdBG", "15qucAF")):
    for _ch in _chars:
        TONE[_ch] = _t
SKIN_TONES = [SKIN[c] for c in "lSsk"]
LEG_CH = set("uvxz")
SHOE_CH = set("cdfj")
METAL = R.SLOTS["tool_metal"]


def _edge(px, x, y):
    return any((x + dx, y + dy) not in px for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)))


def _c3(ch):
    """A c3 garment's colour for a target character: three steps and the fixed
    black outline."""
    t = TONE[ch]
    return R.OUTLINE if t == 3 else C3[t]


def _legwear(px):
    """Boots, cut from the legs and feet the target draws: the leather takes
    the shading of the stocking and shoe under it."""
    legs = {p: ch for p, ch in px.items() if ch in LEG_CH or (ch in SHOE_CH and p[1] >= 55)}
    boots = {p: C4[min(3, TONE[ch] + (1 if ch == "j" else 0))] for p, ch in legs.items()}
    cuffed = dict(boots)
    tops = {}
    for (x, y), ch in legs.items():
        if ch in LEG_CH:
            tops[x] = min(tops.get(x, 99), y)
    for (x, y), ch in legs.items():
        d = y - tops.get(x, 99)
        if 0 <= d <= 2 and TONE[ch] != 3:
            cuffed[(x, y)] = C4[max(0, TONE[ch] - 1)]       # the turned-down cuff
        elif d == 3:
            cuffed[(x, y)] = C4[3]                          # its fold
    return boots, cuffed


def _gloves(px, top):
    return {p: C4["lSsk".index(ch)] for p, ch in px.items() if ch in "lSsk" and p[1] >= top}


def _belt(px, cloth, rows, facing):
    """A belt across the cloth pixels of some rows, lit on top, buckled in
    front."""
    belt = {p: C3[min(2, rows.index(p[1]))] for p in cloth if p[1] in rows}
    if facing == "south":
        for p in belt:
            if p[0] in (15, 16):
                belt[p] = METAL[1]
    return belt


def _man(grid, bob=0, facing="south"):
    """{layer: {(x, y): colour}} for one of the man's frames. bob: how far
    the frame's body is raised (the head rows end bob px higher)."""
    px = {p: ch for p, ch in _cells(grid).items() if p[1] >= 20 - bob and ch not in HAIR}
    out = {k: {} for k in ("body", "shirt", "waistcoat", "breeches", "stockings", "shoes", "buckled_shoes")}
    wc = {p for p, ch in px.items() if ch in "5678g"}
    for (x, y), ch in px.items():
        if ch in SKIN:
            out["body"][(x, y)] = SKIN[ch]
        elif ch in "1234":
            out["shirt"][(x, y)] = LINEN[ch]
        elif ch in "5678g":
            out["waistcoat"][(x, y)] = BRASS if ch == "g" else _c3(ch)
        elif ch in "qrty" or (ch == "j" and y <= 50):
            out["breeches"][(x, y)] = IRON if ch == "j" else _c3(ch)
        elif ch in LEG_CH:
            out["stockings"][(x, y)] = _c3(ch)
        elif ch in SHOE_CH:
            out["shoes"][(x, y)] = IRON if ch == "j" else C4[max(1, TONE[ch] + (ch == "f"))]
            out["buckled_shoes"][(x, y)] = METAL[1] if ch == "j" else out["shoes"][(x, y)]
    # The shirt under the waistcoat: its own linen, shaded as the waistcoat is.
    for p in wc:
        out["shirt"].setdefault(p, C4[TONE[px[p]]])
    # The breeches' top under the waistcoat hem: their top row carried up.
    tops = {}
    for (x, y) in out["breeches"]:
        tops[x] = min(tops.get(x, 99), y)
    for x, top in tops.items():
        for y in range(top - 3, top):
            if (x, y) in wc:
                out["breeches"].setdefault((x, y), out["breeches"][(x, top)])
    out["boots"], out["cuffed_boots"] = _legwear(px)
    out["gloves"] = _gloves(px, 33 - bob)
    out["belt"] = _belt(px, wc, (36 - bob, 37 - bob, 38 - bob), facing)
    _skin_under(px, out["body"])
    return out


def _woman(grid, bob=0, facing="south"):
    px = {p: ch for p, ch in _cells(grid).items()
          if p[1] >= 20 - bob and ch not in HAIR and not (ch in "1234" and p[1] < 21 - bob)}
    out = {k: {} for k in ("body", "shirt", "bodice", "skirt", "apron", "stockings", "shoes", "buckled_shoes")}
    waist = 33 - bob                 # the bodice's last row; the apron band is below it
    for (x, y), ch in px.items():
        if ch in SKIN:
            out["body"][(x, y)] = SKIN[ch]
        elif ch in "1234":
            # The apron's bow rises a row above its band, behind the back.
            apron = y >= waist or (facing == "east" and x < 11 and y >= waist - 1)
            out["apron" if apron else "shirt"][(x, y)] = LINEN[ch]
        elif ch in "ABCDE":
            out["bodice"][(x, y)] = LACE if ch == "E" else _c3(ch)
        elif ch in "FGIJ":
            out["skirt"][(x, y)] = _c3(ch)
        elif ch in LEG_CH:
            out["stockings"][(x, y)] = _c3(ch)
        elif ch in SHOE_CH:
            out["shoes"][(x, y)] = IRON if ch == "j" else C4[max(1, TONE[ch] + (ch == "f"))]
            out["buckled_shoes"][(x, y)] = METAL[1] if ch == "j" else out["shoes"][(x, y)]
    # The shift under the bodice, down to the waist.
    for p, ch in px.items():
        if ch in "ABCDE" and p[1] <= waist:
            out["shirt"].setdefault(p, C4[TONE[ch]])
    # The bodice under the apron's bow, where the bow crosses it behind.
    for (x, y) in out["apron"]:
        if y <= waist and any((x - d, y) in out["bodice"] for d in range(1, 10))                 and any((x + d, y) in out["bodice"] for d in range(1, 10)):
            out["bodice"][(x, y)] = C3[1]
    # The petticoat under the apron and the bodice's point. From the side the
    # apron IS the front of the skirt, so it is filled to the apron's front
    # edge; the bow behind the back is left out.
    skirt, span = out["skirt"], {}
    for (x, y) in skirt:
        span[y] = min(span.get(y, 99), x)
    body = {p for p, ch in px.items() if ch in "FGIJ1234ABCDEkSsl"}
    for (x, y), ch in px.items():
        if (x, y) in skirt or y <= waist or ch not in "1234ABCDE":
            continue
        below = [r for r in span if r >= y]
        if not below or x < span[min(below)]:
            continue
        left, right = px.get((x - 1, y)), px.get((x + 1, y))
        if (x + 1, y) not in body or (x - 1, y) not in body:
            skirt[(x, y)] = R.OUTLINE
        elif ch in "12" and not (left == "1" and right == "1"):
            skirt[(x, y)] = C3[2]                 # a fold where the apron had one
        else:
            skirt[(x, y)] = C3[1]
    out["gloves"] = _gloves(px, 34 - bob)
    out["belt"] = _belt(px, {p for p, ch in px.items() if ch in "ABCDE"}, (waist - 1, waist), facing)
    # (The bow hangs clear of her body, so there is no skin under it.)
    _skin_under({p: ch for p, ch in px.items() if p[1] <= waist + 2 and (p in out["bodice"] or p in skirt
                 or p in out["shirt"])}, out["body"])
    return out


def _skin_under(px, body):
    """Skin under the clothes, shaded as the cloth over it, so a bare leg has
    its form and no outfit shows a hole."""
    for p, ch in px.items():
        if p not in body:
            body[p] = SKIN_TONES[TONE[ch]]


_CUT = {}


def _own(fig, facing, n):
    key = (fig, facing, n)
    if key not in _CUT:
        bob = 0 if n == 0 else W.BOB[n - 1]
        _CUT[key] = (_man if fig == "straight" else _woman)(FRAMES[key[:2]][n], bob, facing)
    return _CUT[key]


_FULL = {}


def _cut(fig, facing, n):
    """Every layer of a frame. A garment only the other figure's frames wear
    (a woman's breeches, a man's skirt) is borrowed from them, cut where this
    figure's hands and near sleeve show."""
    key = (fig, facing, n)
    if key in _FULL:
        return _FULL[key]
    own = {k: dict(v) for k, v in _own(fig, facing, n).items()}
    other = _own("curved" if fig == "straight" else "straight", facing, n)
    bob = 0 if n == 0 else W.BOB[n - 1]
    if fig == "curved":
        # Legs under the petticoat, for a woman in breeches: the man's, down
        # to the hem; her own feet below it.
        hem = 62 - bob
        for name in ("body", "stockings", "shoes", "buckled_shoes", "boots", "cuffed_boots"):
            mine = {p: c for p, c in own.get(name, {}).items() if name == "body" or p[1] >= hem}
            theirs = {p: c for p, c in other[name].items() if 39 - bob <= p[1] < hem}
            own[name] = {**theirs, **mine}
        # Boots and shoes show the same foot under the hem.
        for name in ("boots", "cuffed_boots"):
            own[name].update({p: c for p, c in own["shoes"].items() if p[1] >= hem})
    frame = _cells(FRAMES[(fig, facing)][n])
    front = {p for p, ch in frame.items() if p[1] >= 21 - bob and (
        ch in "kSsl" or (ch in "1234" and p[1] <= 34 - bob
                         and (12 <= p[0] <= 18 if facing == "east" else (p[0] <= 7 or p[0] >= 24))))}
    for name, pixels in other.items():
        if name not in own:
            own[name] = {p: c for p, c in pixels.items() if p not in front}
    _FULL[key] = own
    return own


def _image(pixels):
    im = Image.new("RGBA", (R.CELL, R.CELL), (0, 0, 0, 0))
    px = im.load()
    for (x, y), c in pixels.items():
        px[OX + x, OY + y] = c + (255,)
    return im


def wrap(name, painted):
    """A layer function: the hand-drawn layer for an idle or walk frame of a
    figure that wears it, else the painted rig's."""
    def draw(pose):
        f = frame_of(pose)
        if f is not None:
            layers = _cut(*f)
            if name in layers:
                im = _image(layers[name])
                if name == "body":
                    HD.stamp(im, pose, "skull", HD.head_cover(pose))
                return im
        return painted(pose)
    draw.__name__ = name
    return draw
