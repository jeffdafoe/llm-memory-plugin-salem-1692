"""Every frame of the hand-drawn villagers (LLM-1067) as wardrobe layers.

catalogue() lists each animation's frames, drawn for both figures from the
approved target (target/*.py); cut() splits one into layers by colour and maps
the target's colours onto each layer's placeholder ramp (as hand.py describes),
so any outfit and dye works in any pose. Head pieces, hats and outer wear are
placed on the frame's head and shoulders. Nothing here is painted large, shrunk,
rotated or scaled.
"""
import os
import sys

import hand as H
import heads as HD
import rig as R
import worn

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "target"))
import judge as J  # noqa: E402
import rest as RS  # noqa: E402
import seat as S   # noqa: E402
import views as V  # noqa: E402
import walk as W   # noqa: E402
import wear as X   # noqa: E402
import work as K   # noqa: E402

WHO = {"straight": "man", "curved": "woman"}
SKIN = "kSsl"
OUTER = ("cloak", "cloak_back", "cape", "neckerchief", "bands")
WALK_MS = 135


class Frame:
    """One figure in one pose: px {(x, y): character}, how far its head and
    shoulders are from standing (lean, drop), and what it holds."""

    def __init__(self, px, facing, lean=0, drop=0, shut=False, closed=False, sway=0, kick=(0, 0), meta=None):
        self.prop = {p: ch for p, ch in px.items() if isinstance(ch, K.Tool)}
        self.px = {p: ch for p, ch in px.items() if not isinstance(ch, K.Tool)}
        self.facing, self.lean, self.drop = facing, lean, drop
        self.shut, self.closed, self.sway, self.kick = shut, closed, sway, kick
        self.hands = (meta or {}).get("hands", [])
        self.tool = (meta or {}).get("tool")
        self.arms = self._arms()

    def _arms(self):
        """Where the arms are: drawn as arms, or a sleeve or bare skin below the
        neck. Other garments are cut round them."""
        d, out = self.drop, set()
        for (x, y), ch in self.px.items():
            if isinstance(ch, K.Arm):
                out.add((x, y))
            elif y < 21 + d:
                continue
            elif ch in SKIN:
                neck = y <= 23 + d and (11 <= x <= 20 if self.facing != "east" else 15 <= x <= 23)
                if not neck:
                    out.add((x, y))
            elif ch in "1234" and y <= 46 + d // 2:
                side = x <= 7 or x >= 24 if self.facing != "east" else 12 <= x <= 18 and y <= 34 + d
                if side:
                    out.add((x, y))
        return out


def _plain(grid):
    return {(x, y): ch for y, r in enumerate(grid) for x, ch in enumerate(r) if ch != "."}


def _tagged(grid, segs):
    """A grid figure with its raised arm (segs) and its mug marked."""
    px = _plain(grid)
    for y, x, s in segs:
        for i, ch in enumerate(s):
            if px.get((x + i, y)) == ch:
                px[(x + i, y)] = (K.Hand if ch in SKIN and y < 32 else K.Arm)(ch)
    return {p: K.Tool(ch) if ch in "MNPQ" else ch for p, ch in px.items()}


def _work(fn, facing):
    """Frames from a target/work.py function, both figures: [(man, woman, ms)]."""
    out = []
    for (m, ms), (w, _) in zip(fn("man"), fn("woman")):
        pair = []
        for f in (m, w):
            info = K.meta(f)
            lean, drop = info["head"]
            pair.append(Frame(f, facing, lean, drop, meta=info))
        out.append((pair[0], pair[1], ms))
    return out


_KEEP = []          # the target's dicts, kept alive for work.META


def _keep(fn):
    def call(who):
        frames = fn(who)
        _KEEP.append(frames)
        return frames
    return call


def catalogue():
    """{animation: [(man's Frame, woman's Frame, ms)]} in the game's order."""
    out = {}
    for f in ("south", "north", "east"):
        out[f + "_idle"] = [(Frame(_plain(getattr(V, "MAN_" + f.upper())), f, closed=True),
                             Frame(_plain(getattr(V, "WOMAN_" + f.upper())), f, closed=True), 0)]
    for f in ("south", "north", "east"):
        m, w = getattr(W, "man_" + f)(), getattr(W, "woman_" + f)()
        sway = W.SWAY if f != "east" else (0, -1, -1, 0, -1, -1)
        kick = W.KICK.get(f, [(0, 0)] * 6)
        out[f + "_walk"] = [tuple(Frame(_plain(g), f, drop=-W.BOB[i], closed=True, sway=sway[i], kick=kick[i]) for g in pair) + (WALK_MS,)
                            for i, pair in enumerate(zip(m, w))]
    for name, facings in (("chop", "south north east"), ("scythe", "south north east"), ("pull", "south north east"),
                          ("pick", "south north east")):
        for f in facings.split():
            out["%s_%s" % (f, name)] = _work(_keep(getattr(K, "%s_%s" % (name, f))), f)
    arms = {("man", "south"): (RS.MAN_UP, RS.MAN_LOW), ("woman", "south"): (RS.WOMAN_UP, RS.WOMAN_LOW),
            ("man", "east"): (RS.MAN_E_UP, RS.MAN_E_LOW), ("woman", "east"): (RS.WOMAN_E_UP, RS.WOMAN_E_LOW)}
    for f in ("south", "north", "east"):
        both = [[Frame(_tagged(g, arms.get((who, f), ((), ()))[i]), f) for i, g in enumerate(getattr(RS, "%s_drink_%s" % (who, f))())]
                for who in ("man", "woman")]
        up, low = [(both[0][i], both[1][i]) for i in (0, 1)]
        if f == "north":
            out["north_drink"] = [up + (700,), low + (500,)]
            continue
        half = []
        for who in ("man", "woman"):
            px = K.drink_half(who, f)
            _KEEP.append(px)
            half.append(Frame(px, f))
        out[f + "_drink"] = [up + (600,), (half[0], half[1], 120), low + (450,), (half[0], half[1], 120)]
    for f in ("south", "north", "east"):
        out[f + "_kneel"] = _work(_keep(getattr(K, "kneel_" + f)), f)
    for f in ("south", "north", "east"):
        out[f + "_sit"] = [(Frame(_plain(getattr(RS, "man_sit_" + f)()), f, drop=RS.GROUND),
                            Frame(_plain(getattr(RS, "woman_sit_" + f)()), f, drop=RS.GROUND), 0)]
    for f in ("south", "north", "east"):
        out[f + "_seat"] = [(Frame(_plain(getattr(S, "man_" + f)()), f, drop=S.DROP), Frame(_plain(getattr(S, "woman_" + f)()), f, drop=S.DROP), 0)]
    out["east_reach"] = _work(_keep(K.reach_east), "east")
    out["east_smith"] = _work(_keep(K.smith_east), "east")
    out["east_tongs"] = _work(_keep(K.tongs_east), "east")
    out["east_quench"] = _work(_keep(K.quench_east), "east")
    out["east_milk"] = _work(_keep(K.milk_east), "east")
    out["east_crank"] = _work(_keep(K.crank_east), "east")
    out["north_haul"] = _work(_keep(K.haul_north), "north")
    out["south_fiddle"] = _work(_keep(K.fiddle_south), "south")
    out["east_fiddle"] = _work(_keep(K.fiddle_east), "east")
    # Beside the ox cart: the walk with a goad, and standing with it.
    for f in ("south", "north", "east"):
        sway = W.SWAY if f != "east" else (0, -1, -1, 0, -1, -1)
        kick = W.KICK.get(f, [(0, 0)] * 6)
        for name, fn in (("drive", K.drive), ("goad", K.goad)):
            got = [_keep(lambda who, fn=fn: fn(who, f))(who) for who in ("man", "woman")]
            out["%s_%s" % (f, name)] = [tuple(Frame(px, f, drop=K.meta(px)["head"][1], closed=True, sway=sway[i] if name == "drive" else 0,
                                                    kick=kick[i] if name == "drive" else (0, 0), meta=K.meta(px)) for px in (man, woman))
                                        + (ms if name == "drive" else 0,) for i, ((man, ms), (woman, _)) in enumerate(zip(*got))]
    out["south_doze"] = [(Frame(_plain(V.MAN_SOUTH), "south", shut=True), Frame(_plain(V.WOMAN_SOUTH), "south", shut=True), 0)]
    # Eating: at a table, on a bench from behind, and standing at the bar.
    for name, fn, f, low in (("east_eat", K.eat_east, "east", S.DROP), ("north_eat", K.eat_north, "north", S.DROP),
                             ("east_snack", K.eat_bar, "east", 0)):
        frames = _work(_keep(fn), f)
        for man, woman, _ in frames:
            for fr in (man, woman):
                fr.drop = low
                fr.arms = fr._arms()
        out[name] = frames
    for name in ("south_sweep", "east_sweep", "south_wipe", "east_wipe", "east_stir"):
        f, motion = name.split("_")
        out[name] = _work(_keep(getattr(K, "%s_%s" % (motion, f))), f)
    for f in ("south", "north", "east"):
        out[f + "_bend"] = _work(_keep(getattr(K, "bend_" + f)), f)
    for f in ("south", "north", "east"):
        out[f + "_push"] = _work(_keep(getattr(K, "push_" + f)), f)
    return out


PROP = {"chop": "axe", "scythe": "scythe", "drink": "mug", "smith": "hammer", "tongs": "tongs", "quench": "tongs", "eat": "spoon", "snack": "bread", "kneel": "dipper", "crank": "crank",
        "sweep": "broom", "wipe": "rag", "stir": "ladle", "fiddle": "fiddle", "drive": "goad", "goad": "goad"}

# ---- cutting -------------------------------------------------------------------


def _low(fr):
    return fr.drop > 4


def _own(fr, fig):
    """The garments this figure's own frame shows (hand.py's cut)."""
    bob = -fr.drop
    out = (H._man if fig == "straight" else H._woman)(fr.px, bob, fr.facing)
    if fig == "curved":
        _close(out, fr)
    hands = {p: ch for p, ch in fr.px.items() if isinstance(ch, K.Hand)}
    if hands:
        out["gloves"] = {p: H.C4["lSsk".index(ch)] for p, ch in hands.items()}
    return out


def _close(out, fr):
    """Petticoat and shift made whole under the apron and bodice, so an outfit
    without those shows no gap at the waist."""
    waist = 33 + fr.drop
    cover = (set(out["apron"]) | set(out["bodice"]) | {p for p, ch in fr.px.items() if ch in "ABCDE"}) - fr.arms
    inside = {}
    for x, y in set(out["bodice"]) | set(out["skirt"]) | set(out["shirt"]) | set(out["apron"]):
        a, b = inside.get(y, (99, -1))
        inside[y] = (min(a, x), max(b, x))
    rows = {}
    for x, y in out["skirt"]:
        a, b = rows.get(y, (99, -1))
        rows[y] = (min(a, x), max(b, x))
    for x, y in cover:
        if y >= waist and (x, y) not in out["skirt"]:
            # Side on, the apron's bow hangs clear behind her; front and back
            # the whole row is hers, even where an arm hides the skirt's edge.
            a, b = inside[y] if fr.facing != "east" else rows.get(y) or rows.get(y + 1) or rows.get(y + 2) or (99, -1)
            if a <= x <= b:
                out["skirt"][(x, y)] = H.C3[1]
        if y <= waist + 1 and (x, y) not in out["shirt"] and (fr.facing != "east" or (x, y) in out["bodice"]):
            out["shirt"][(x, y)] = H.C4[2]


def _man_apron(own, fr):
    """A man's apron, cut from the clothes it covers, so it moves as they do:
    tied at the waist, to below the knee; bibbed, up to the chest too. c4."""
    d = fr.drop
    cloth = set(own["breeches"]) | set(own["stockings"]) | set(own["waistcoat"])
    legs = {}
    hem = 54 if not _low(fr) else 59
    for x, y in cloth:
        if 36 + d <= y <= hem and (x, y) not in fr.arms:
            legs.setdefault(y, []).append(x)
    m = set()
    if fr.facing == "north":
        m = {(x, y) for y in (37 + d, 38 + d) for x in legs.get(y, ())}
    else:
        for y, xs in legs.items():
            a, b = min(xs), max(xs)
            if fr.facing == "east":
                a = max(a, a + (b - a) // 3) if y > 38 + d else a
            m |= {(x, y) for x in range(a, b + 1) if (x, y) not in fr.arms}
    bib = {p for p in own["waistcoat"] if 26 + d <= p[1] < 37 + d and p not in fr.arms
           and (11 <= p[0] <= 20 if fr.facing == "south" else p[0] >= 18 + fr.lean // 2 if fr.facing == "east" else False)}
    if fr.facing == "north":                                 # the straps crossed on the back
        for i in range(15):
            for x in (10 + i * 10 // 14, 21 - i * 10 // 14):
                for q in ((x, 22 + i + d), (x + 1, 22 + i + d)):
                    if q in own["waistcoat"]:
                        bib.add(q)

    def colour(mask):
        px = {}
        for x, y in mask:
            edge = any(q not in mask for q in ((x - 1, y), (x + 1, y), (x, y + 1)))
            fold = (x + (y > 46)) % 7 == 4 and y > 41 + d
            px[(x, y)] = H.C4[3] if edge or y == 38 + d and fr.facing != "north" else H.C4[2] if fold or x > 20 else H.C4[0] if x < 12 or (x + 1) % 7 == 4 and y > 41 + d else H.C4[1]
        return px
    plain = colour(m)
    if fr.facing == "north":
        for dx, dy in ((-2, -1), (-1, -1), (1, -1), (2, -1), (-2, 1), (2, 1), (-1, 1), (1, 1)):
            plain[(15 + dx, 38 + d + dy)] = H.C4[0]
    return plain, {**colour(bib), **plain}


def _stamp(pixels, colours, fr, hold=()):
    """Placed on the frame's head and shoulders, cut by hold."""
    out = {}
    for (x, y), ch in pixels.items():
        q = (x + fr.lean, y + fr.drop)
        if q not in hold:
            out[q] = colours[ch]
    return out


def _outer(fr):
    """The cloak, cape and neckerchief on this frame."""
    f, raised = fr.facing, {p for p in fr.arms}
    out = {}
    if fr.closed:
        out["cloak"] = _stamp(X.cloak(f, "wool", fr.sway, fr.kick), worn.WOOL, fr)
        out["cloak_back"] = {}
        out["cape"] = _stamp(X.cape(f), worn.WOOL, fr)
    else:
        # Thrown back over the shoulders, so the arms are free.
        base = Frame.__new__(Frame)
        base.lean, base.drop = 0, 0
        hem = 58 if not _low(fr) or f != "north" else 60
        back = _stamp(X.cloak_back(f, "wool", fr.drop, fr.lean, hem), worn.WOOL, base)
        yoke = _stamp(X.cloak_yoke(f, "wool", fr.drop, fr.lean), worn.WOOL, base)
        if f == "north":
            out["cloak_back"], out["cloak"] = {}, {p: c for p, c in {**back, **yoke}.items() if p not in raised}
        else:
            out["cloak_back"], out["cloak"] = back, {p: c for p, c in yoke.items()}
        out["cape"] = {p: c for p, c in _stamp(X.cape(f), worn.WOOL, fr).items() if p not in raised}
    tagged = {p for p, ch in fr.px.items() if isinstance(ch, K.Arm)}
    out["neckerchief"] = _stamp(X.neckerchief(f), worn.LAYERS["neckerchief"][1], fr, tagged)
    return out


HAND_ROW = 35        # the top of a hand hanging still, in the standing grid


def _judge(fr, own):
    """The Magistrate's gown and bands (target/judge.py) on a frame where he
    stands or walks: nobody else wears them, and he does nothing else, so every
    other pose's cells are empty. The sleeves follow the frame's hands, and
    whatever shows of the clothes under the gown is his coat."""
    if not fr.closed or fr.prop:
        return {"gown": {}, "bands": {}}
    hands = [p for p in fr.arms if fr.px[p] in SKIN and p[1] > 30]
    if fr.facing == "east":
        # The near hand hangs at columns 14-19; one past the body is the far one's.
        out = [p for p in hands if not 12 <= p[0] <= 21]
        far = None if not out else 7 if out[0][0] > 15 else -8
        px = J.gown_east(fr.sway, {7: -4, -8: 4}.get(far, 0), far)
    else:
        swing = [min(y for x, y in hands if (x > 15) == side) - fr.drop - HAND_ROW for side in (False, True)]
        px = (J.gown_south if fr.facing == "south" else J.gown_north)(fr.sway, fr.kick, swing)
    gown = _stamp(px, worn.GOWN, fr)
    top = min(y for _, y in gown)
    for name in ("waistcoat", "shirt", "breeches"):
        for (x, y), c in own[name].items():
            if (x, y) not in gown and y >= top:
                gown[(x, y)] = worn.GOWN["O"] if c in (R.OUTLINE, H.C4[3]) else worn.GOWN["K" if c in (H.C3[0], H.C4[0]) else "k"]
    return {"gown": gown, "bands": _stamp(J.bands(fr.facing), worn.BANDS, fr)}


def _head(fr):
    """Hair, coif, hats and spectacles on this frame's head."""
    out = {}
    for name in ("hair", "hair_cropped", "coif"):
        colours = HD.COLOURS[name]
        out[name] = {(x + fr.lean, y + fr.drop): colours[ch] for x, y, ch in HD.PIECES[name][fr.facing]}
    for name, (fn, colours) in worn.LAYERS.items():
        if name not in OUTER:
            out[name] = _stamp(fn(fr.facing), colours, fr)
    return out


def _skull(fr):
    out = {}
    for x, y, ch in HD.PIECES["skull"][fr.facing]:
        if fr.shut and ch in "ew":
            ch = "k" if y == HD.LID_ROW else "S"
        out[(x + fr.lean, y + fr.drop)] = HD.SKIN_MAP[ch]
    return out


def cut(man, woman):
    """{figure: {layer: {(x, y): colour}}} for one frame of both figures."""
    fr = {"straight": man, "curved": woman}
    own = {fig: _own(fr[fig], fig) for fig in fr}
    judge = _judge(fr["straight"], own["straight"])          # one figure's, drawn for both
    out = {}
    for fig, other in (("straight", "curved"), ("curved", "straight")):
        f, mine = fr[fig], {k: dict(v) for k, v in own[fig].items()}
        theirs = own[other]
        if fig == "curved":
            # Legs under the petticoat, for a woman in breeches: the man's, kept
            # within the petticoat so a skirted outfit never shows them.
            under = set(mine["skirt"]) | set(mine["apron"])
            top = 39 + f.drop
            for name in ("body", "stockings", "shoes", "buckled_shoes", "boots", "cuffed_boots"):
                got = {p: c for p, c in theirs[name].items() if p[1] >= top and p in under and p not in fr[other].arms}
                mine[name] = {**got, **mine.get(name, {})}
            for name in ("boots", "cuffed_boots"):
                mine[name].update({p: c for p, c in mine["shoes"].items() if p not in under})
        for name, px in theirs.items():
            if name not in mine:
                mine[name] = {p: c for p, c in px.items() if p not in f.arms}
        apron, bib = _man_apron(own["straight"], fr["straight"])
        if fig == "straight":
            mine["apron"] = apron
        mine["apron_bib"] = bib if fig == "straight" else {**{p: c for p, c in bib.items() if p[1] < 34 + f.drop and p not in f.arms}, **mine["apron"]}
        raised = {p: ch for p, ch in f.px.items() if isinstance(ch, K.Arm) and ch in SKIN}
        mine["body"] = {**mine["body"], **_skull(f), **{p: HD.SKIN_MAP[ch] for p, ch in raised.items()}}
        mine.update(_outer(f))
        mine.update(judge)
        mine.update(_head(f))
        out[fig] = mine
    return out
