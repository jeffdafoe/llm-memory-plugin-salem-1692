"""A whole villager cut into the wardrobe's layers (LLM-1067).

The drawings (target/) are whole villagers, pixel by pixel. This module cuts one
into layers by colour and maps every colour onto its layer's placeholder ramp, so
the dye system recolours it. Where a layer is hidden by another in the drawing
(the shirt under the waistcoat, the shift under the bodice, the petticoat under
the apron, the skin under the clothes) it is filled in, so each layer stands alone
in any outfit.
"""
import os
import sys

import heads as HD
import rig as R

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "target"))
from work import Arm  # noqa: E402


C3, C4 = R.SLOTS["c3"], R.SLOTS["c4"]
BRASS = R.hexrgb("d8b45a")     # waistcoat buttons: fixed, never dyed
IRON = R.hexrgb("c8c8be")      # knee and shoe buckles: fixed
LACE = R.hexrgb("e6dcc4")      # bodice lacing: fixed linen

LINEN = {"4": C4[0], "3": C4[1], "2": C4[2], "1": C4[3]}
SKIN = dict(HD.SKIN_MAP)
HAIR = set(HD.HAIR)


# ---- cutting a frame into layers ---------------------------------------------------

def _cells(grid):
    if isinstance(grid, dict):
        return grid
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
    px = {p: ch for p, ch in _cells(grid).items() if (p[1] >= 20 - bob and ch not in HAIR) or isinstance(ch, Arm)}
    buckle = 50 if bob > -5 else 57 if bob > -15 else 60      # a knee's buckle above, a shoe's below
    out = {k: {} for k in ("body", "shirt", "waistcoat", "breeches", "stockings", "shoes", "buckled_shoes")}
    wc = {p for p, ch in px.items() if ch in "5678g"}
    for (x, y), ch in px.items():
        if ch in SKIN:
            out["body"][(x, y)] = SKIN[ch]
        elif ch in "1234":
            out["shirt"][(x, y)] = LINEN[ch]
        elif ch in "5678g":
            out["waistcoat"][(x, y)] = BRASS if ch == "g" else _c3(ch)
        elif ch in "qrty" or (ch == "j" and y <= buckle):
            out["breeches"][(x, y)] = IRON if ch == "j" else _c3(ch)
        elif ch in LEG_CH:
            out["stockings"][(x, y)] = _c3(ch)
        elif ch in SHOE_CH:
            out["shoes"][(x, y)] = IRON if ch == "j" else C4[max(1, TONE[ch] + (ch == "f"))]
            out["buckled_shoes"][(x, y)] = METAL[1] if ch == "j" else out["shoes"][(x, y)]
    # The far leg, all in shade in the target, in the middle tone but for its
    # edge: a dye's dark step alone is nearly black.
    for (x, y), ch in px.items():
        if ch == "v" and facing == "east":
            a, b = x, x
            while px.get((a - 1, y), ".") in LEG_CH and px.get((a - 1, y)) != "u":
                a -= 1
            while px.get((b + 1, y), ".") in LEG_CH and px.get((b + 1, y)) != "u":
                b += 1
            if all(px[(i, y)] == "v" for i in range(a, b + 1)) and y < 57 and x < b:
                out["stockings"][(x, y)] = C3[1]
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
          if (p[1] >= 20 - bob and ch not in HAIR and not (ch in "1234" and p[1] < 21 - bob)) or isinstance(ch, Arm)}
    out = {k: {} for k in ("body", "shirt", "bodice", "skirt", "apron", "stockings", "shoes", "buckled_shoes")}
    waist = 33 - bob                 # the bodice's last row; the apron band is below it
    for (x, y), ch in px.items():
        if ch in SKIN:
            out["body"][(x, y)] = SKIN[ch]
        elif ch in "1234":
            # The apron's bow rises a row above its band, behind the back.
            apron = not isinstance(ch, Arm) and y >= waist or (facing == "east" and x < 11 and y >= waist - 1)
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
        if (x, y) in skirt or y <= waist or ch not in "1234ABCDE" or isinstance(ch, Arm):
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


