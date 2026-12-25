"""LLM-1067: the work poses, for both figures.

The head and torso are the approved pixels (views.py), moved in whole pixels: a
lean shifts each row of the torso by its own whole number. Arms, bent legs and
tools are drawn here at final size by limb() and poly(), which colour each pixel
once: an outline, and light from the upper left.

A figure is a dict {(x, y): character} in the standing grid's coordinates, so a
raised axe can run off the 32x64 grid. Each pose is a function -> [(figure, ms)].
"""
import math

import rest as RS
import seat as S
import views as V
import walk as W

RAMPS = {            # outline, light, middle, dark
    "sleeve": "1432", "sleeve_far": "1322", "skin": "klSs", "skin_far": "kSss",
    "breeches": "qytr", "breeches_far": "qtrr", "stocking": "uzxv", "stocking_far": "uvvv",
    "shoe": "cffd", "shoe_far": "cddd", "metal": "MQPN", "wood": "TWWU", "skirt": "FJIG",
}


class Arm(str):
    """A pixel of an arm (frames.py cuts the other garments round it)."""


class Hand(Arm):
    """A pixel of a hand, or of a glove on it."""


class Tool(str):
    """A pixel of what is held: the game draws it as a prop of its own."""


# What each figure dict was drawn with, by id: {"head": (lean, drop), "hands":
# [...], "tool": (x, y)}. frames.py reads it. It keeps each dict, so that a new one
# never gets a dead one's id, and its hands with it.
META = {}


def meta(f):
    return META.setdefault(id(f), ({"head": (0, 0), "hands": [], "tool": None}, f))[0]


def _kind(ramp):
    if ramp.split("_")[0] in ("sleeve", "skin"):
        return Arm
    return Tool if ramp in ("metal", "wood", "crust") else str


def put(f, pixels):
    f.update(pixels)


def _edge(inside, p):
    x, y = p
    return any(q not in inside for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))


def limb(f, pts, radii, ramp, outline=True):
    """A tapering limb along the points pts, radius radii[i] at each."""
    out, light, mid, dark = (_kind(ramp)(c) for c in RAMPS[ramp])
    inside = {}
    x0, x1 = min(p[0] for p in pts) - 6, max(p[0] for p in pts) + 6
    y0, y1 = min(p[1] for p in pts) - 6, max(p[1] for p in pts) + 6
    for y in range(math.floor(y0), math.ceil(y1) + 1):
        for x in range(math.floor(x0), math.ceil(x1) + 1):
            best = None
            for (a, b), (ra, rb) in zip(zip(pts, pts[1:]), zip(radii, radii[1:])):
                dx, dy = b[0] - a[0], b[1] - a[1]
                n = dx * dx + dy * dy
                t = max(0.0, min(1.0, ((x - a[0]) * dx + (y - a[1]) * dy) / n)) if n else 0.0
                cx, cy, r = a[0] + t * dx, a[1] + t * dy, ra + t * (rb - ra)
                d = math.hypot(x - cx, y - cy) - r
                if best is None or d < best[0]:
                    best = (d, ((cx - x) * 0.75 + (cy - y) * 0.65) / r)
            if best[0] <= 0:
                inside[(x, y)] = best[1]
    for p, lit in inside.items():
        if outline and _edge(inside, p):
            f[p] = out
        else:
            f[p] = light if lit > 0.15 else mid if lit > -0.35 else dark


def poly(f, pts, ramp):
    """A filled polygon with an outline, lit along its upper left."""
    out, light, mid, dark = (_kind(ramp)(c) for c in RAMPS[ramp])
    inside = set()
    ys = [p[1] for p in pts]
    for y in range(math.floor(min(ys)), math.ceil(max(ys)) + 1):
        xs = []
        for (ax, ay), (bx, by) in zip(pts, pts[1:] + pts[:1]):
            if (ay <= y < by) or (by <= y < ay):
                xs.append(ax + (y - ay) * (bx - ax) / (by - ay))
        for a, b in zip(sorted(xs)[::2], sorted(xs)[1::2]):
            inside |= {(x, y) for x in range(round(a), round(b) + 1)}
    for x, y in inside:
        if _edge(inside, (x, y)):
            f[(x, y)] = out
        else:
            f[(x, y)] = light if (x - 2, y) not in inside or (x, y - 2) not in inside else mid


def stick(f, a, b, ramp="wood", thick=2):
    """A haft thick px wide from a to b, with an outline."""
    n = max(abs(b[0] - a[0]), abs(b[1] - a[1]))
    flat = abs(b[0] - a[0]) > abs(b[1] - a[1])
    out, light, mid, dark = (Tool(c) for c in RAMPS[ramp])
    core = {}
    for i in range(int(n) + 1):
        x, y = round(a[0] + (b[0] - a[0]) * i / n), round(a[1] + (b[1] - a[1]) * i / n)
        for k in range(thick):
            core[(x, y + k) if flat else (x + k, y)] = light if k == 0 else dark
    for x, y in core:
        for q in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)):
            if q not in core:
                f.setdefault(q, None)
                f[q] = out
    f.update(core)


# ---- bodies without arms -------------------------------------------------------

GRIDS = {("man", "south"): V.MAN_SOUTH, ("man", "north"): V.MAN_NORTH, ("man", "east"): W.TORSO_E,
         ("woman", "south"): V.WOMAN_SOUTH, ("woman", "north"): V.WOMAN_NORTH}


def _woman_e():
    rows = list(V.WOMAN_EAST)
    for y in range(21, 38):
        rows[y] = W._inpaint(rows[y], {x for x in range(10, 21) if rows[y][x] in W.ARM_CH and y < 34 and 12 <= x <= 18
                                       or rows[y][x] in W.SKIN and y > 28})
    return rows


GRIDS[("woman", "east")] = _woman_e()
WAIST = {"man": 38, "woman": 33}


def upper(f, who, facing, drop=0, lean=0):
    """Head and torso, without arms: lowered by drop, leaning lean px at the
    head (a whole-pixel shift per row, none at the waist)."""
    meta(f)["head"] = (lean, drop)
    grid = GRIDS[(who, facing)]
    last = WAIST[who]
    lo, hi = (0, 31) if facing == "east" else ((7, 24) if who == "man" else (8, 23))
    for y in range(last + 1):
        dx = lean if y <= 20 else round(lean * (last - y) / (last - 20))
        for x, ch in enumerate(grid[y]):
            if ch != "." and (y <= 20 or lo <= x <= hi):
                f[(x + dx, y + drop)] = ch
    if who == "woman" and facing == "south":                 # the bodice's point over the apron
        for y in range(34, 39):
            for x, ch in enumerate(grid[y]):
                if ch in "ABCD":
                    f[(x, y + drop)] = ch


def rows(f, grid, y0, y1, dy=0, dx=0, keep=None):
    for y in range(y0, y1 + 1):
        for x, ch in enumerate(grid[y]):
            if ch != "." and (keep is None or keep(x, y, ch)):
                f[(x + dx, y + dy)] = ch


def segs(f, items, dy=0, dx=0):
    for y, x, s in items:
        for i, ch in enumerate(s):
            if ch != ".":
                f[(x + i + dx, y + dy)] = ch


def legs(f, who, facing, drop=0, idle=False):
    """Standing legs or skirt; a low drop shortens them from the top."""
    if who == "woman":
        skirt(f, facing, drop)
    elif facing == "east" and idle:
        segs(f, W.LEG_STRAIGHT)
        segs(f, W.SEAT)
    elif facing == "east":                                   # a working stance, the near foot ahead
        segs(f, [(y, x - 1, "".join(W.DARKER.get(c, c) for c in t)) for y, x, t in W.LEG_BACK])
        segs(f, W.LEG_FWD)
        segs(f, W.SEAT)
    else:
        rows(f, V.MAN_SOUTH if facing == "south" else V.MAN_NORTH, 39, 63)


def skirt(f, facing, drop=0):
    """Her skirt from the waist, its straight middle rows left out by drop."""
    grid = {"south": V.WOMAN_SOUTH, "north": V.WOMAN_NORTH, "east": V.WOMAN_EAST}[facing]
    body = (lambda x, y, ch: ch not in "kSsl" and not (facing != "east" and ch in "ABCD"))
    cut = 42
    for y in range(34, 64):
        if cut <= y < cut + drop:
            continue
        row = grid[y]
        if facing == "east" and y < 38:
            row = W._inpaint(row, {x for x in range(12, 21) if row[x] in W.SKIN})
        for x, ch in enumerate(row):
            if ch != "." and body(x, y, ch):
                f[(x, y + (drop if y < cut else 0))] = ch


# ---- arms ----------------------------------------------------------------------

SHOULDER = {("man", "south"): ((4, 25), (27, 25)), ("woman", "south"): ((4, 25), (27, 25)),
            ("man", "north"): ((4, 25), (27, 25)), ("woman", "north"): ((4, 25), (27, 25)),
            ("man", "east"): ((15, 25), (17, 25)), ("woman", "east"): ((15, 25), (17, 25))}


def elbow(a, b, bend, length=15.0):
    """The middle joint between shoulder a and hand b, out to the side bend."""
    dx, dy = b[0] - a[0], b[1] - a[1]
    d = math.hypot(dx, dy) or 1.0
    h = math.sqrt(max(0.0, (length / 2) ** 2 - (d / 2) ** 2)) * bend
    return ((a[0] + b[0]) / 2 - dy / d * h, (a[1] + b[1]) / 2 + dx / d * h)


def arm(f, who, sh, hand, bend=1, far=False, dark=False, el=None):
    """An arm from sh to hand. bend is the side the elbow goes to; far the arm
    beyond the body; dark the one on the shaded side."""
    el = el or elbow(sh, hand, bend)
    tone = "_far" if far or dark else ""
    dx, dy = hand[0] - el[0], hand[1] - el[1]
    d = math.hypot(dx, dy) or 1.0
    wrist = (hand[0] - dx / d * 2.5, hand[1] - dy / d * 2.5)
    meta(f)["hands"].append(hand)
    if who == "man":
        limb(f, [wrist, hand], [2.0, 2.5], "skin" + tone)
        limb(f, [sh, el, wrist], [3.6, 3.1, 2.4], "sleeve" + tone)
    else:
        # Fuller below the elbow, narrow at the wrist, then the hand.
        full = (el[0] + (wrist[0] - el[0]) * 0.35, el[1] + (wrist[1] - el[1]) * 0.35)
        fore = lambda: limb(f, [el, full, wrist, hand], [2.6 if raised else 3.0, 3.1, 2.0, 2.8], "skin" + tone)
        raised = hand[1] < el[1] - 3
        if not raised:
            fore()
        limb(f, [sh, (sh[0] + (el[0] - sh[0]) * 0.55, sh[1] + (el[1] - sh[1]) * 0.55)], [3.9, 3.9], "sleeve" + tone)
        if raised:
            fore()
    for y in range(math.floor(hand[1]) - 4, math.ceil(hand[1]) + 5):
        for x in range(math.floor(hand[0]) - 4, math.ceil(hand[0]) + 5):
            ch = f.get((x, y))
            if isinstance(ch, Arm) and ch in "klSs" and math.hypot(x - hand[0], y - hand[1]) < 3.6:
                f[(x, y)] = Hand(ch)


def back_arm(f, who, sh, el, dark=False):
    """An arm seen from behind whose forearm is beyond the body: to the elbow,
    a woman's bare below her short sleeve."""
    tone = "_far" if dark else ""
    if who == "man":
        limb(f, [sh, el], [3.8, 3.1], "sleeve" + tone)
        return
    mid = (sh[0] + (el[0] - sh[0]) * 0.55, sh[1] + min(7.0, (el[1] - sh[1]) * 0.55))
    limb(f, [mid, el], [2.9, 2.4], "skin" + tone)
    limb(f, [sh, mid], [3.9, 3.8], "sleeve" + tone)


def fist(f, at, far=False):
    limb(f, [at, at], [2.5, 2.5], "skin_far" if far else "skin")


# ---- chopping ------------------------------------------------------------------

def axe(f, a, b):
    meta(f)["tool"] = b
    _axe(f, a, b)


def _axe(f, a, b):
    """An axe: the haft from its butt a to its head b, the bit to the clockwise
    side of the swing."""
    dx, dy = b[0] - a[0], b[1] - a[1]
    d = math.hypot(dx, dy)
    ux, uy = dx / d, dy / d
    nx, ny = -uy, ux
    stick(f, a, b)

    def at(u, n):
        return (b[0] + ux * u + nx * n, b[1] + uy * u + ny * n)
    poly(f, [at(-2.5, -2), at(1.5, -2), at(2.5, 3), at(4, 7), at(-5, 7), at(-3, 3)], "metal")


def chop_east(who):
    out = []
    # Shouldered with the weight back; over the top; down, the back bent into
    # it; held; lifted; swung up again. Frame 2 is the blow (WorkAim).
    for lean, drop, hand, head, ms in ((-3, 0, (23, 13), (7, -3), 220), (1, 0, (29, 17), (37, -3), 70), (6, 3, (30, 36), (41, 50), 80),
                                       (5, 3, (30, 35), (41, 49), 260), (3, 1, (30, 29), (44, 32), 130), (-1, 0, (28, 17), (32, -5), 130)):
        f = {}
        legs(f, who, "east", drop)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        sx, fx = sx + lean, fx + lean
        arm(f, who, (fx, fy + drop), (hand[0] + 1, hand[1] + 1), -1, far=True)
        upper(f, who, "east", drop, lean)
        butt = (hand[0] - (head[0] - hand[0]) * 0.25, hand[1] - (head[1] - hand[1]) * 0.25)
        axe(f, butt, head)
        arm(f, who, (sx, sy + drop), hand, -1)
        out.append((f, ms))
    return out


def chop_south(who):
    out = []
    #       drop hand      axe head   butt      far hand   far elbow  near elbow
    for drop, hand, head, butt, far, el, near_el, ms in (
            (0, (9, 25), (-4, 7), (20, 38), (18, 35), (28, 32), (2, 32), 220), (0, (12, 25), (4, 3), (17, 38), (16, 33), (27, 33), (3, 32), 70),
            (4, (14, 44), (15, 60), (15, 38), (17, 41), (26, 36), (5, 36), 80), (3, (14, 43), (15, 59), (15, 37), (17, 40), (26, 36), (5, 36), 260),
            (1, (13, 37), (10, 52), (16, 32), (17, 34), (27, 33), (4, 33), 130), (0, (10, 29), (-2, 17), (20, 38), (18, 35), (28, 32), (2, 33), 130)):
        f = {}
        legs(f, who, "south", drop)
        upper(f, who, "south", drop)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        axe(f, butt, head)
        arm(f, who, (rx, ry + drop), far, dark=True, el=el)
        arm(f, who, (lx, ly + drop), hand, el=near_el)
        out.append((f, ms))
    return out


# ---- eating --------------------------------------------------------------------

def spoon(f, a, b):
    """A pewter spoon from the hand a to its bowl b: bright, no outline, so it
    shows against a dark table."""
    n = max(abs(b[0] - a[0]), abs(b[1] - a[1]))
    for i in range(int(n) + 1):
        f[(round(a[0] + (b[0] - a[0]) * i / n), round(a[1] + (b[1] - a[1]) * i / n))] = Tool("P")
    x, y = round(b[0]), round(b[1])
    for q in ((x, y), (x + 1, y), (x, y - 1), (x + 1, y - 1)):
        f[q] = Tool("Q")
    f[(x, y + 1)] = f[(x + 1, y + 1)] = Tool("N")


def bread(f, a, b):
    limb(f, [a, b], [2.6, 2.6], "crust")


def mug(f, a, b):
    x, y = round(a[0]) + 1, round(a[1]) - 4
    for i, r in enumerate(("MMMMMM", "MNNNNM", "MQPPNM", "MQPPNM", "MQPPNM", "MPNNNM", "MMMMMM")):
        segs(f, [(y + i, x, r)])


RAMPS["crust"] = "TWWU"
# From the dish to the mouth and back: the elbow, the hand, the spoon's bowl.
# Standing grid rows; a seated diner's are DROP lower.
BITES = [((21, 31), (29, 34), (35, 36), 500), ((20, 32), (28, 28), (33, 25), 120), ((19, 31), (27, 23), (24, 18), 500),
         ((20, 32), (28, 28), (33, 25), 120)]


def eat_east(who, seated=True, food=spoon):
    """Spoon to the mouth and back; the body stays still."""
    out = []
    dy = S.DROP if seated else 0
    for el, hand, tip, ms in BITES:
        f = {}
        if seated:
            rows(f, getattr(S, who + "_east")(arm=False), 0, 63)
        else:
            legs(f, who, "east", idle=True)
            upper(f, who, "east")
        hand, tip = (hand[0], hand[1] + dy), (tip[0], tip[1] + dy)
        sx, sy = SHOULDER[(who, "east")][0]
        food(f, hand, tip)
        arm(f, who, (sx, sy + dy), hand, el=(el[0], el[1] + dy))
        out.append((f, ms))
    return out


def eat_bar(who):
    return eat_east(who, seated=False, food=bread)


def eat_bread(who):
    return eat_east(who, food=bread)


def eat_north(who):
    """On the bench, from behind: the elbow comes out and up as the hand, out
    of sight, goes to the mouth."""
    out = []
    grid = getattr(S, who + "_north")()
    for out_, up, ms in ((0, 0, 450), (1, 1, 120), (2, 3, 450), (1, 1, 120)):
        f = {}
        rows(f, grid, 0, len(grid) - 1, keep=lambda x, y, ch: not (x >= (25 if who == "man" else 24) and 28 < y < 43))
        sh = (27, 33)
        el = (28 + out_, 39 - up)
        back_arm(f, who, sh, el, dark=True)
        out.append((f, ms))
    return out


# ---- the low poses -------------------------------------------------------------

CROUCH = {"east": 10, "south": 8, "north": 8}       # the man's, so hair and hats sit alike on both


def settled(f, facing):
    """Her skirt settled on the ground as she crouches: the one she sits in,
    its upright rows repeated to the height of her waist."""
    grid = getattr(RS, "woman_sit_" + facing)(arms=False)
    top, want, have = 34 + CROUCH[facing], 64 - 34 - CROUCH[facing], 64 - 51
    for y in range(want):
        src = 51 + (y if y < 4 else max(4, y - (want - have)))
        for x, ch in enumerate(grid[src]):
            if ch != ".":                                    # the bodice's point is drawn with her body
                f[(x, top + y)] = "4" if src < 60 and ch in "ABCDE" and facing == "south" else ch


def squat(f, who, facing):
    """Legs bent low (or a skirt settling); returns how far the body drops."""
    if who == "woman":
        settled(f, facing)
        return CROUCH[facing]
    if facing == "east":                                     # one knee down, the near foot ahead
        limb(f, [(14, 51), (17, 59)], [4.0, 3.4], "breeches_far")
        limb(f, [(16, 60), (7, 61)], [2.8, 2.4], "stocking_far")
        limb(f, [(6, 59), (5, 62)], [2.2, 1.8], "shoe_far")
        limb(f, [(23, 52), (23, 59)], [3.3, 2.8], "stocking")
        segs(f, [(60, 20, "cdddjc"), (61, 19, "cddfffddcc"), (62, 19, "cdffddddddc"), (63, 19, "ccccccccccc")])
        limb(f, [(13, 52), (23, 51)], [5.0, 4.0], "breeches")
        return 10
    if facing == "south":
        segs(f, S.LEGS_SOUTH)
    else:
        segs(f, [(y, x, "uxvvvvvu") for x in (7, 17) for y in range(54, 61)])
        rows(f, V.MAN_NORTH, 60, 63)
        segs(f, [(47, 7, "qyyttttttttttttrrq"), (48, 7, "qyttttttttttttttrq"), (49, 6, "qyytttttttrtttttrrrq"),
                 (50, 5, "qyyttttttttrttttttrrrq"), (51, 5, "qyttttttttrrrttttttrrq"), (52, 4, "qyyttttttttrqrttttttrrrq"),
                 (53, 4, "qytttttttrrqqqrrttttrrrq"), (54, 4, "qytttttrrrq..qrrtttttrrq"), (55, 5, "qrrrrrrrq....qrrrrrrrq"),
                 (56, 6, "qqqqqqqq....qqqqqqqq")])
    return 8


def _sides(f, who, facing, drop, left, right, before=False):
    """Both arms of a front or back view: each (hand, elbow)."""
    (lx, ly), (rx, ry) = SHOULDER[(who, facing)]
    arm(f, who, (lx, ly + drop), left[0], el=left[1])
    arm(f, who, (rx, ry + drop), right[0], el=right[1], dark=True)


def _mir(hand, el):
    return (31 - hand[0], hand[1]), (31 - el[0], el[1])


def _front(who, facing, frames):
    """Front and back views of two-handed work: (how low, hand, elbow, ms), the
    other arm mirrored. From behind the arms are beyond the body."""
    out = []
    for low, hand, el, ms in frames:
        f = {}
        if facing == "north":
            g = {}
            drop = squat({}, who, facing) if low == "squat" else low
            _sides(g, who, facing, drop, (hand, el), _mir(hand, el))
            f.update(g)
        if low == "squat":
            drop = squat(f, who, facing)
        else:
            drop = low
            legs(f, who, facing, low)
        upper(f, who, facing, drop)
        if facing == "south":
            _sides(f, who, facing, drop, (hand, el), _mir(hand, el))
        else:                                                # the upper arms show beside the back
            for sh, e in ((SHOULDER[(who, facing)][0], el), (SHOULDER[(who, facing)][1], _mir(hand, el)[1])):
                back_arm(f, who, (sh[0], sh[1] + drop), e, dark=sh[0] > 16)
        out.append((f, ms))
    return out


def _side(who, frames, tool=None):
    """Side views: (low, lean, near hand, near elbow, far hand, ms)."""
    out = []
    for low, lean, hand, el, far, ms in frames:
        f = {}
        if low == "squat":
            drop = squat(f, who, "east")
        else:
            drop = low
            legs(f, who, "east", low)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        arm(f, who, (fx + lean, fy + drop), far, -1, far=True)
        upper(f, who, "east", drop, lean)
        if tool:
            tool(f, len(out), hand)
        arm(f, who, (sx + lean, sy + drop), hand, -1, el=el)
        out.append((f, ms))
    return out


def pull_east(who):
    mid = (1, 1, (28, 38), None, (30, 37), 110)
    return _side(who, [(3, 5, (32, 41), None, (34, 40), 260), mid, (1, -4, (21, 34), (9, 36), (24, 33), 320), mid])


def pull_south(who):
    mid = (1, (13, 39), (3, 34), 110)
    return _front(who, "south", [(3, (13, 43), (5, 37), 260), mid, (0, (12, 30), (2, 36), 320), mid])


def pull_north(who):
    mid = (1, (12, 34), (3, 35), 110)
    return _front(who, "north", [(3, (12, 40), (4, 37), 260), mid, (0, (10, 30), (2, 35), 320), mid])


def haul_north(who):
    """Working a bellows by the rope over their head, back to us: both hands up on
    the rope, then down to the chest with their weight on it. The second frame is
    the rope down."""
    out = []
    (lx, ly), (rx, ry) = SHOULDER[(who, "north")]
    for low, hands, els, ms in ((0, ((13, -3), (18, 0)), ((1, 11), (30, 12)), 380), (4, None, ((1, 38), (30, 38)), 420),
                                (1, ((12, 9), (19, 11)), ((-1, 18), (32, 19)), 130)):
        f = {}
        legs(f, who, "north", low)
        if hands:                                            # the raised arms are beyond the head
            g = {}
            arm(g, who, (rx - 1, ry + low), hands[1], el=els[1], dark=True)
            arm(g, who, (lx + 1, ly + low), hands[0], el=els[0])
            f.update({p: ch for p, ch in g.items() if not isinstance(p, str)})
            meta(f)["hands"] = meta(g)["hands"]
        upper(f, who, "north", low)
        if not hands:
            back_arm(f, who, (rx, ry + low), els[1], dark=True)
            back_arm(f, who, (lx, ly + low), els[0])
        out.append((f, ms))
    return out


# Picking is one-handed: the near arm (from the front and back, the one on the
# viewer's left) goes down to the plant and brings the pick up; the other hand
# rests on the knee, then hangs.

def pick_east(who):
    knee = (24, 49) if who == "man" else (19, 44)
    return _side(who, [("squat", 5, (29, 57), (25, 45), knee, 380), (6, 5, (28, 49), (22, 43), (19, 45), 120), (1, 1, (26, 33), (19, 39), (18, 40), 380),
                       (6, 5, (28, 49), (22, 43), (19, 45), 120)])


def _pick(who, facing):
    out = []
    for low, hand, el, rest, rest_el, ms in (("squat", (12, 57), (2, 45), (25, 49), (29, 42), 380),
                                             (5, (12, 49), (2, 42), (27, 45), (29, 38), 120), (1, (13, 34), (4, 36), (27, 41), (28, 33), 380),
                                             (5, (12, 49), (2, 42), (27, 45), (29, 38), 120)):
        f, drop = {}, low
        if low == "squat":
            drop = squat(f, who, facing)
        else:
            legs(f, who, facing, low)
        upper(f, who, facing, drop)
        (lx, ly), (rx, ry) = SHOULDER[(who, facing)]
        arm(f, who, (rx, ry + drop), rest, el=rest_el, dark=True)
        if facing == "south":
            arm(f, who, (lx, ly + drop), hand, el=el)
        else:                                                # from behind, the forearm is beyond the body
            back_arm(f, who, (lx, ly + drop), (el[0], el[1] - 1))
        out.append((f, ms))
    return out


def pick_south(who):
    return _pick(who, "south")


def pick_north(who):
    return _pick(who, "north")


# At a well: standing beside it, a long-handled dipper into the shared bucket and
# up to the mouth. (The rig calls it kneel, the pose it replaces.)

def dipper(f, a, b):
    """A long-handled dipper from its handle's end a to its cup, whose middle is b."""
    meta(f)["tool"] = b
    stick(f, a, b, "wood", 1)
    x, y = round(b[0]), round(b[1])
    for i, r in enumerate(("MMMMM", "MNNNM", "MQPNM", "MQPNM", ".MMM.")):
        for k, ch in enumerate(r):
            if ch != ".":
                f[(x - 2 + k, y - 2 + i)] = Tool(ch)


def crank_east(who):
    """Winding a well's windlass: both hands on the crank's handle, round and
    round, the back going down with it. The crank is a prop: it is fitted to
    the roller, whose end is at HUB, and seen a little from behind, so it
    turns through a narrow ring."""
    hub = (36, 28)
    out = []
    #       crank's end   low lean
    turn = [((-1, -8), 0, 2), ((3, -5), 0, 3), ((4, 3), 1, 5), ((1, 8), 3, 6), ((-3, 6), 3, 4), ((-4, -3), 1, 2)]
    for (dx, dy), low, lean in turn:
        end = (hub[0] + dx, hub[1] + dy)
        hand = (end[0] - 8, end[1])
        f = {}
        legs(f, who, "east", low)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        upper(f, who, "east", low, lean)
        stick(f, hub, end, "wood", 3)
        stick(f, (end[0] - 10, end[1]), (end[0] + 1, end[1]), "wood", 2)
        for x, y in ((0, 0), (1, 0), (0, 1), (1, 1)):          # the roller's iron pin
            f[(hub[0] + x, hub[1] + y)] = Tool("N")
        arm(f, who, (fx + lean, fy + low), (hand[0] + 4, hand[1]), -1, far=True)
        arm(f, who, (sx + lean, sy + low), hand, -1)
        meta(f)["tool"] = hub
        out.append((f, 120))
    return out


def kneel_east(who):
    #        hand      handle's end  cup
    held = [((33, 31), (31, 30), (59, 34)), ((31, 27), (30, 30), (49, 19)), ((30, 23), (40, 29), (25, 17)), ((31, 27), (30, 30), (49, 19))]
    return _side(who, [(2, 6, held[0][0], (25, 35), (17, 38), 650), (1, 3, held[1][0], (22, 35), (17, 38), 180),
                       (0, 0, held[2][0], (21, 33), (16, 38), 900), (1, 3, held[3][0], (22, 35), (17, 38), 180)],
                 lambda f, i, hand: dipper(f, held[i][1], held[i][2]))


def kneel_south(who):
    out = []
    #                       drop hand      elbow    cup
    for drop, hand, el, cup, ms in ((3, (10, 41), (2, 36), (12, 50), 650), (1, (8, 32), (1, 35), (15, 34), 160),
                                    (0, (7, 25), (1, 33), (15, 19), 900), (1, (8, 32), (1, 35), (15, 34), 160)):
        f = {}
        legs(f, who, "south", drop)
        upper(f, who, "south", drop)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        arm(f, who, (rx, ry + drop), (27, 40), el=(28, 32), dark=True)
        dipper(f, hand, cup)
        arm(f, who, (lx, ly + drop), hand, el=el)
        out.append((f, ms))
    return out


def kneel_north(who):
    """From behind, the arm reaches over the rim and comes back to the mouth."""
    out = []
    for drop, el, ms in ((3, (29, 35), 650), (1, (30, 34), 160), (0, (31, 31), 900), (1, (30, 34), 160)):
        f = {}
        meta(f)["tool"] = (20, 26)
        legs(f, who, "north", drop)
        upper(f, who, "north", drop)
        (lx, ly), (rx, ry) = SHOULDER[(who, "north")]
        arm(f, who, (lx, ly + drop), (4, 40), el=(3, 32))
        back_arm(f, who, (rx, ry + drop), el, dark=True)
        out.append((f, ms))
    return out


def reach_east(who):
    return _side(who, [(0, 5, (34, 22), (25, 30), (17, 36), 420), (0, 3, (31, 28), (22, 34), (17, 36), 110),
                       (0, 0, (25, 33), (18, 37), (16, 36), 320), (0, 3, (31, 28), (22, 34), (17, 36), 110)])


def milk_east(who):
    return _side(who, [("squat", 5, (32, 52), None, (34, 45), 170), ("squat", 5, (32, 49), None, (34, 48), 90),
                       ("squat", 5, (32, 45), None, (34, 52), 170), ("squat", 5, (32, 49), None, (34, 48), 90)])


# ---- hammering -----------------------------------------------------------------

def _hammer(f, a, b):
    meta(f)["tool"] = b
    dx, dy = b[0] - a[0], b[1] - a[1]
    d = math.hypot(dx, dy)
    ux, uy, nx, ny = dx / d, dy / d, -dy / d, dx / d
    stick(f, a, b)

    def at(u, n):
        return (b[0] + ux * u + nx * n, b[1] + uy * u + ny * n)
    poly(f, [at(-2.5, -4), at(2.5, -4), at(2.5, 6), at(-2.5, 6)], "metal")


# Raised, coming down, the blow, half raised, a second blow, resting, lifted. The
# blow is frame 2, where the client rings the anvil (SMITH_STRIKE_FRAME).
BLOWS = [((24, 12), (14, 1)), ((29, 21), (36, 9)), ((30, 36), (41, 41)), ((28, 24), (30, 11)), ((30, 36), (41, 41)), ((28, 32), (39, 33)),
         ((27, 20), (28, 7))]


def smith_east(who):
    def tool(f, i, hand):
        # The far hand's tongs hold the work on the anvil. The work itself
        # (bar, rough shape or the item, hot or cold) is the client's
        # (interior_panel.gd, LLM-1248), drawn where the jaw closes, so the
        # piece can change shape and cool as he works it.
        stick(f, (32, 37), (39, 43), "metal", 1)
        _hammer(f, BLOWS[i][0], BLOWS[i][1])
    iron = (31, 36)
    return _side(who, [(0, -2, BLOWS[0][0], None, iron, 220), (1, 1, BLOWS[1][0], None, iron, 60), (2, 4, BLOWS[2][0], None, iron, 110),
                       (0, 1, BLOWS[3][0], None, iron, 150), (2, 4, BLOWS[4][0], None, iron, 110), (1, 3, BLOWS[5][0], None, iron, 280),
                       (0, 0, BLOWS[6][0], None, iron, 120)], tool)


# ---- the forge (LLM-1248) ------------------------------------------------------

def _tongs(f, hand, tip):
    """Smith's tongs held at `hand`, the handle running back past it, the jaw
    at `tip` (the frame's tool point: where the client draws the work)."""
    meta(f)["tool"] = tip
    dx, dy = tip[0] - hand[0], tip[1] - hand[1]
    d = math.hypot(dx, dy)
    tail = (hand[0] - dx / d * 4, hand[1] - dy / d * 4)
    stick(f, tail, tip, "metal", 1)
    # The jaw's lip, a px proud of the reins.
    jx, jy = round(tip[0]), round(tip[1])
    for q in ((jx, jy - 1), (jx + (1 if dx > 0 else -1), jy - 1)):
        f[q] = Tool(RAMPS["metal"][1])


def _tongs_frames(who, frames):
    """Side view, both hands on the tongs: (low, lean, near hand, far hand,
    jaw, ms)."""
    tips = [t for _, _, _, _, t, _ in frames]

    def tool(f, i, hand):
        _tongs(f, hand, tips[i])
    return _side(who, [(low, lean, near, None, far, ms) for low, lean, near, far, _, ms in frames], tool)


def tongs_east(who):
    """The work in the forge's coals: the tongs out level into the fire, a
    push deeper, a turn of the work."""
    return _tongs_frames(who, [(0, 3, (29, 33), (24, 35), (54, 22), 520), (1, 5, (31, 32), (26, 34), (56, 21), 360),
                               (0, 3, (29, 32), (24, 34), (54, 21), 420)])


def quench_east(who):
    """The finished work into the quench tub at their feet: held over the
    water, plunged, swirled."""
    return _tongs_frames(who, [(1, 3, (29, 37), (25, 35), (40, 40), 300), (3, 5, (30, 39), (26, 37), (40, 46), 800),
                               (2, 4, (30, 38), (26, 36), (41, 46), 500)])


# ---- mowing --------------------------------------------------------------------

def blade(f, heel, tip, bow):
    """A scythe's blade: a thin crescent from heel to tip, bowed to one side."""
    dx, dy = tip[0] - heel[0], tip[1] - heel[1]
    d = math.hypot(dx, dy)
    nx, ny = -dy / d * bow, dx / d * bow
    pts = [(heel[0] + dx * t + nx * 4 * t * (1 - t) * 4, heel[1] + dy * t + ny * 4 * t * (1 - t) * 4) for t in (0, .25, .5, .75, 1)]
    limb(f, pts, [2.4, 2.4, 2.2, 1.7, 0.8], "metal")


def scythe_east(who):
    out = []
    #      top of the snath, heel, tip, lean, behind her
    for top, heel, tip, lean, behind, ms in (((11, 23), (27, 62), (44, 67), -1, False, 200), ((17, 23), (38, 60), (53, 56), 2, False, 90),
                                             ((22, 24), (40, 51), (47, 39), 4, True, 90), ((22, 24), (39, 49), (45, 37), 4, True, 260),
                                             ((19, 22), (39, 50), (53, 45), 2, False, 130), ((14, 22), (34, 55), (50, 54), 0, False, 130)):
        f = {}
        meta(f)["tool"] = tip
        if behind:
            blade(f, heel, tip, 0.5)
        legs(f, who, "east", 0)

        def on(t):
            return (top[0] + (heel[0] - top[0]) * t, top[1] + (heel[1] - top[1]) * t)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        upper(f, who, "east", 0, lean)
        stick(f, top, heel)
        if not behind:
            blade(f, heel, tip, -0.5)
        arm(f, who, (fx + lean, fy), on(0.55), -1, far=True)
        arm(f, who, (sx + lean, sy), on(0.28), -1)
        out.append((f, ms))
    return out


def _mow(who, facing, frames):
    out = []
    for sway, top, heel, tip, bow, ms in frames:
        f = {}
        meta(f)["tool"] = tip

        def on(t):
            return (top[0] + (heel[0] - top[0]) * t, top[1] + (heel[1] - top[1]) * t)
        tool = {}
        blade(tool, heel, tip, bow)
        stick(tool, top, heel)
        if facing == "north":
            f.update(tool)
        legs(f, who, facing, 1)
        upper(f, who, facing, 1, sway)
        (lx, ly), (rx, ry) = SHOULDER[(who, facing)]
        lx, rx = lx + sway, rx + sway
        left = heel[0] < 15
        a, b = (on(0.6), on(0.33)) if left else (on(0.33), on(0.6))
        if facing == "south":
            f.update(tool)
            arm(f, who, (rx, ry + 1), b, el=(29, 33), dark=True)
            arm(f, who, (lx, ly + 1), a, el=(2, 33))
        else:
            back_arm(f, who, (lx, ly + 1), (2 if left else 4, 35))
            back_arm(f, who, (rx, ry + 1), (27 if left else 29, 35), dark=True)
        out.append((f, ms))
    return out


def scythe_south(who):
    return _mow(who, "south", [(-2, (19, 28), (-3, 58), (-11, 68), 0.4, 200), (-1, (18, 28), (7, 63), (21, 70), 0.4, 90),
                               (2, (13, 28), (28, 63), (43, 63), 0.4, 90), (2, (13, 28), (31, 60), (46, 59), 0.4, 260),
                               (1, (15, 27), (24, 58), (39, 60), 0.4, 130), (-1, (17, 27), (8, 58), (2, 70), 0.4, 130)])


def scythe_north(who):
    return _mow(who, "north", [(2, (12, 28), (34, 54), (43, 46), -0.4, 200), (1, (14, 28), (25, 50), (39, 46), -0.4, 90),
                               (-2, (19, 28), (3, 50), (-11, 48), 0.4, 90), (-2, (19, 28), (-1, 52), (-16, 52), 0.4, 260),
                               (-1, (17, 28), (8, 49), (-6, 46), 0.4, 130), (1, (15, 28), (24, 49), (36, 42), -0.4, 130)])


def chop_north(who):
    """From behind the swing is out of sight beyond the body: the elbows lift
    and drop. (The client turns a chop to the north sideways, WorkAim.)"""
    return _front(who, "north", [(0, (12, 22), (2, 28), 220), (0, (12, 26), (2, 30), 70), (4, (12, 44), (4, 39), 80), (3, (12, 43), (4, 38), 260),
                                  (1, (12, 36), (4, 34), 130), (0, (12, 28), (2, 31), 130)])


# ---- housework ------------------------------------------------------------------

def broom(f, top, foot):
    """A besom: a stick from top down to a bundle of birch twigs, spread at foot."""
    meta(f)["tool"] = foot
    d = math.hypot(foot[0] - top[0], foot[1] - top[1])
    ux, uy = (foot[0] - top[0]) / d, (foot[1] - top[1]) / d
    neck = (foot[0] - ux * 12, foot[1] - uy * 12)
    stick(f, top, neck)
    poly(f, [(neck[0] - 2, neck[1]), (neck[0] + 2, neck[1]), (foot[0] + 5, foot[1]), (foot[0] + 1, foot[1] + 2), (foot[0] - 5, foot[1])], "wood")
    for k in (-3, 0, 3):                                     # twigs, and the withy round them
        for t in range(3, 12):
            f[(round(neck[0] + ux * t + k * t / 12), round(neck[1] + uy * t))] = Tool("U" if t % 3 else "T")
    for x in range(-2, 4):
        f[(round(neck[0]) + x, round(neck[1]) + 2)] = Tool("T")


def _held(f, x, y, rows_):
    """A held thing's pixels, its top left at (x, y)."""
    for i, r in enumerate(rows_):
        for k, ch in enumerate(r):
            if ch != ".":
                f[(x + k, y + i)] = Tool(ch)


def rag(f, at):
    """A linen cloth under the hand at `at`."""
    _held(f, round(at[0]) - 5, round(at[1]),
          ("..1111111...", ".144444441..", "14443444431.", "144444434431", ".1334443331.", "..11111111.."))


def ladle(f, a, b):
    """A long ladle from its handle's end a to its bowl, whose middle is b."""
    meta(f)["tool"] = b
    stick(f, a, b)
    _held(f, round(b[0]) - 3, round(b[1]) - 2, (".MMMMM.", "MQQPPNM", "MQPPNNM", ".MNNNM.", "..MMM.."))


NEAR_GRIP = 10.5                                         # px from the shoulder to the near hand on the broom


def sweep_east(who):
    out = []
    #                top      foot      lean
    for top, foot, lean, ms in (((13, 22), (29, 61), 0, 220), ((17, 22), (38, 61), 2, 90), ((20, 23), (46, 60), 4, 240),
                                ((18, 21), (40, 56), 2, 130), ((14, 20), (31, 56), 0, 130)):
        f = {}
        legs(f, who, "east", 0)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        upper(f, who, "east", 0, lean)

        def on(t):
            return (top[0] + (foot[0] - top[0]) * t, top[1] + (foot[1] - top[1]) * t)
        # The near hand grips the handle a forearm's reach from the shoulder, so the
        # elbow hangs at her side; nearer, it juts out behind or above her.
        near = (sx + lean, sy)
        grip = next((on(i / 100) for i in range(101) if math.dist(on(i / 100), near) >= NEAR_GRIP), foot)
        arm(f, who, (fx + lean, fy), on(0.45), 1, far=True)
        broom(f, top, foot)
        arm(f, who, near, grip, 1)
        out.append((f, ms))
    return out


def sweep_south(who):
    out = []
    for sway, top, foot, ms in ((-1, (20, 27), (-1, 60), 220), (0, (17, 27), (12, 64), 90), (1, (12, 27), (31, 61), 240),
                                (0, (15, 26), (18, 60), 130), (-1, (18, 26), (5, 57), 130)):
        f = {}
        legs(f, who, "south", 0)
        upper(f, who, "south", 0, sway)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]

        def on(t):
            return (top[0] + (foot[0] - top[0]) * t, top[1] + (foot[1] - top[1]) * t)
        broom(f, top, foot)
        low, high = on(0.42), on(0.16)
        a, b = (low, high) if foot[0] < 15 else (high, low)
        arm(f, who, (rx + sway, ry), b, el=(29, 33), dark=True)
        arm(f, who, (lx + sway, ly), a, el=(2, 33))
        out.append((f, ms))
    return out


def wipe_east(who):
    """Bent over a table's end, the far hand steady on its edge: the whole stroke
    lies past the feet by 14 px or more, on the table and not in the air before
    it (LLM-1517)."""
    #       lean  low  near hand
    turn = ((12, 5, (44, 41), 200), (11, 5, (40, 43), 110), (9, 4, (36, 43), 200), (11, 5, (40, 41), 110))
    return _side(who, [(low, lean, hand, None, (33, 40), ms) for lean, low, hand, ms in turn], lambda f, i, hand: rag(f, hand))


def wipe_south(who):
    out = []
    for lean, hand, el, ms in ((-1, (5, 41), (1, 34), 200), (0, (11, 42), (2, 35), 110), (1, (17, 41), (4, 36), 200), (0, (11, 40), (2, 35), 110)):
        f = {}
        legs(f, who, "south", 0)
        upper(f, who, "south", 1, lean)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        arm(f, who, (rx + lean, ry + 1), (26, 40), el=(30, 33), dark=True)
        rag(f, hand)
        arm(f, who, (lx + lean, ly + 1), hand, el=el)
        out.append((f, ms))
    return out


def bend_east(who):
    """Bent at the waist over something low, on straight legs, the far hand on the
    knee: the near arm goes out and down, then draws in to the feet. The back
    stays down for the whole round, so it reads as gathering, not as pumping."""
    #       lean  low  near hand
    turn = ((14, 8, (45, 53), 320), (13, 8, (41, 56), 120), (10, 7, (33, 48), 280), (13, 8, (40, 50), 120))
    knee = (25, 47) if who == "man" else (23, 45)
    return _side(who, [(low, lean, hand, None, knee, ms) for lean, low, hand, ms in turn])


def bend_south(who):
    out = []
    for lean, low, hand, el, ms in ((-1, 8, (3, 57), (0, 45), 320), (0, 8, (8, 58), (1, 46), 120),
                                    (1, 7, (15, 56), (4, 46), 280), (0, 8, (8, 55), (1, 45), 120)):
        f = {}
        legs(f, who, "south", low)
        upper(f, who, "south", low, lean)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        arm(f, who, (rx + lean, ry + low), (24, 48), el=(31, 42), dark=True)
        arm(f, who, (lx + lean, ly + low), hand, el=el)
        out.append((f, ms))
    return out


def bend_north(who):
    out = []
    for lean, low, hand, el, ms in ((-1, 8, (3, 52), (0, 44), 320), (0, 8, (7, 53), (1, 45), 120),
                                    (1, 7, (13, 51), (2, 44), 280), (0, 8, (7, 50), (1, 44), 120)):
        f = {}
        (lx, ly), (rx, ry) = SHOULDER[(who, "north")]
        arm(f, who, (rx + lean, ry + low), (25, 47), el=(31, 42), far=True, dark=True)
        arm(f, who, (lx + lean, ly + low), hand, el=el, far=True)
        legs(f, who, "north", low)
        upper(f, who, "north", low, lean)
        back_arm(f, who, (lx + lean, ly + low), el)
        back_arm(f, who, (rx + lean, ry + low), (31, 42), dark=True)
        out.append((f, ms))
    return out


def _stride(f, who, facing, i):
    """The legs or skirt of the walk's frame i, without the arms that swing there."""
    grid = getattr(W, "%s_%s" % (who, facing))()[i]
    skirt_ = W._woman_side_grid(("stride", "back", "fwd")[i % 3], hand=False) if (who, facing) == ("woman", "east") else None
    for y in range(WAIST[who] + 1, 64):
        for x, ch in enumerate(skirt_[y] if skirt_ and y < 61 else grid[y]):
            # The swinging arms: beside the body from the front, by their colour side on.
            swung = y < 46 and not skirt_ and (ch in "klSs1234" if facing == "east" else not 7 <= x <= 24)
            if ch != "." and not swung:
                f[(x, y)] = ch


PUSH_MS = 165                                            # a walk against a weight


def push_east(who):
    """Walking a pole round: leaning in, both hands on it at the chest."""
    out = []
    for i in range(6):
        f, drop = {}, 1 - W.BOB[i]
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        arm(f, who, (fx + 8, fy + drop), (35, 35), el=(28, 38), far=True)
        _stride(f, who, "east", i)
        upper(f, who, "east", drop, 8)
        arm(f, who, (sx + 8, sy + drop), (34, 37), el=(22, 39))
        out.append((f, PUSH_MS))
    return out


def push_south(who):
    out = []
    for i in range(6):
        f, drop = {}, 3 - W.BOB[i]
        _stride(f, who, "south", i)
        upper(f, who, "south", drop)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        arm(f, who, (rx, ry + drop), (22, 40), el=(30, 38), dark=True)
        arm(f, who, (lx, ly + drop), (9, 40), el=(1, 38))
        out.append((f, PUSH_MS))
    return out


def push_north(who):
    out = []
    for i in range(6):
        f, drop = {}, 2 - W.BOB[i]
        (lx, ly), (rx, ry) = SHOULDER[(who, "north")]
        # The hands are hidden by the body, but the rig must know where they grip.
        arm(f, who, (rx, ry + drop), (22, 38), el=(30, 37), far=True, dark=True)
        arm(f, who, (lx, ly + drop), (9, 38), el=(1, 37), far=True)
        _stride(f, who, "north", i)
        upper(f, who, "north", drop)
        back_arm(f, who, (lx, ly + drop), (1, 37))
        back_arm(f, who, (rx, ry + drop), (30, 37), dark=True)
        out.append((f, PUSH_MS))
    return out


def stir_east(who):
    #        hand      ladle's cup
    at = [((30, 23), (44, 35)), ((33, 23), (48, 34)), ((32, 25), (47, 36)), ((29, 25), (43, 36))]
    return _side(who, [(0, 4, h, None, (25, 38), 190) for h, _ in at], lambda f, i, hand: ladle(f, (hand[0] - 3, hand[1] - 3), at[i][1]))


# ---- drinking from a mug --------------------------------------------------------

def _mug_at(f, segs_, dx, dy):
    for y, x, t in segs_:
        for i, ch in enumerate(t):
            f[(x + i + dx, y + dy)] = Tool(ch)


def drink_half(who, facing):
    """The mug halfway between the mouth and the chest."""
    f = {}
    if facing == "east":
        legs(f, who, "east", idle=True)
        upper(f, who, "east")
        _mug_at(f, RS.MUG_E_LOW, 0, -4)
        arm(f, who, SHOULDER[(who, "east")][0], (24, 23), el=(19, 31))
    else:
        legs(f, who, "south")
        upper(f, who, "south")
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        arm(f, who, (rx, ry), (27, 37), el=(28, 31), dark=True)
        _mug_at(f, RS.MUG_LOW, 0, -4)
        arm(f, who, (lx, ly), (11, 25), el=(3, 32))
    return f

# ---- the fiddle ----------------------------------------------------------------

# Held on the far shoulder, the neck coming out to the hand: from the chin end,
# which way it points, its two round bouts (how far along, radius), where the
# scroll is, and how flat it is seen. Then the bow: where it crosses the strings,
# which way it points, its length.
FRONT = {"chin": (17.5, 22.5), "axis": (0.76, 0.65), "bouts": ((5.0, 5.7), (12.3, 4.5)), "scroll": 25, "flat": 1.0,
         "cross": (24.0, 28.5), "bow": (0.96, -0.28), "length": 27}
SIDE = {"chin": (19.5, 23.0), "axis": (0.97, 0.24), "bouts": ((4.2, 4.9), (10.4, 3.9)), "scroll": 21, "flat": 0.74,
        "cross": (28.5, 26.0), "bow": (0.2, -0.98), "length": 23}
RAMPS["neck"] = "TTRR"                                      # a dark fingerboard


def fiddle(f, hold):
    (ax, ay), (ux, uy), flat, end = hold["chin"], hold["axis"], hold["flat"], hold["scroll"]
    long = end / 25                                          # the details keep their places along it

    def at(u, n=0.0):
        return round(ax + u * ux - n * flat * uy), round(ay + u * uy + n * flat * ux)
    stick(f, at(14 * long), at(end), "neck", 2)
    inside = {}
    for y in range(10, 52):
        for x in range(6, 48):
            u, n = (x - ax) * ux + (y - ay) * uy, ((y - ay) * ux - (x - ax) * uy) / flat
            if any(math.hypot(u - c, n) <= r for c, r in hold["bouts"]):
                inside[(x, y)] = n
    for p, n in inside.items():
        f[p] = Tool("T" if _edge(inside, p) else "K" if n < -1.6 else "O" if n < 2.4 else "R")
    for u in range(round(9 * long), round(15 * long)):       # the fingerboard, over the body
        f[at(u)] = Tool("T")
    for n in (-1, 0, 1):                                     # the bridge
        f[at(6.4 * long, n)] = Tool("p")
    for n in (-3, 3):                                        # the sound holes
        f[at(7.6 * long, n)] = Tool("T")
    x, y = at(end)
    for q, ch in (((x, y), "O"), ((x + 1, y), "O"), ((x, y + 1), "R"), ((x + 1, y + 1), "R"), ((x + 2, y), "T"), ((x + 2, y + 1), "T"),
                  ((x, y + 2), "T"), ((x + 1, y + 2), "T"), ((x + 1, y - 1), "T")):
        f[q] = Tool(ch)


def bow(f, hold, far):
    """The bow, the hand far px back from the strings: pale hair, dark stick."""
    (cx, cy), (dx, dy) = hold["cross"], hold["bow"]
    stick_at = (0, -1) if abs(dx) > abs(dy) else (-1, 0)
    for i in range(hold["length"] + 1):
        x, y = round(cx + (i - far) * dx), round(cy + (i - far) * dy)
        f[(x, y)] = Tool("p")
        f[(x + stick_at[0], y + stick_at[1])] = Tool("T")
    return round(cx - far * dx), round(cy - far * dy)


# How far back the hand is, how low the body, ms: drawn down, pushed up, and the
# body dips on the beat.
STROKES = ((9, 0, 130), (13, 0, 80), (18, 1, 160), (14, 0, 80), (10, 0, 110), (15, 0, 80), (18, 1, 130), (13, 0, 80))


# The fingertips on the neck: the hand is under it, and only they come up over
# the strings.
FINGERS = ((31, 33, "k"), (32, 34, "S"), (33, 33, "k"), (33, 34, "k"), (33, 35, "S"), (34, 35, "k"), (34, 36, "S"), (35, 36, "k"))
FINGERS_SIDE = ((33, 25, "k"), (34, 26, "S"), (35, 25, "k"), (36, 26, "S"), (37, 26, "k"))


def fiddle_south(who):
    out = []
    for far, low, ms in STROKES:
        f, g = {}, {}
        legs(f, who, "south")
        upper(f, who, "south", low)
        (lx, ly), (rx, ry) = SHOULDER[(who, "south")]
        fiddle(g, FRONT)
        hand = bow(g, FRONT, far)
        arm(f, who, (rx, ry + low), (31, 38 + low), el=(35, 32 + low), dark=True)
        f.update({(x, y + low): ch for (x, y), ch in g.items()})
        for x, y, ch in FINGERS:
            f[(x, y + low)] = Hand(ch)
        arm(f, who, (lx, ly + low), (hand[0], hand[1] + low), el=(1 - (far > 12) * 2, 33 + low - (far > 16)))
        out.append((f, ms))
    return out


def fiddle_east(who):
    """Side on: the near arm bows, the far one is out under the neck."""
    out = []
    for far, low, ms in STROKES:
        f, g = {}, {}
        legs(f, who, "east", idle=True)
        (sx, sy), (fx, fy) = SHOULDER[(who, "east")]
        arm(f, who, (fx, fy + low), (34, 30 + low), el=(27, 34 + low), far=True)
        upper(f, who, "east", low)
        fiddle(g, SIDE)
        hand = bow(g, SIDE, far - 3)
        f.update({(x, y + low): ch for (x, y), ch in g.items()})
        for x, y, ch in FINGERS_SIDE:
            f[(x, y + low)] = Hand(ch)
        arm(f, who, (sx, sy + low), (hand[0], hand[1] + low), el=(15, 36 + low))
        out.append((f, ms))
    return out


def _goad(f, hand, butt, tip):
    """The drover's goad (LLM-1578): a thin peeled stick longer than his arm, an
    iron point at its tip."""
    stick(f, butt, tip, thick=1)
    f[tip] = f[(tip[0], tip[1] - 1)] = Tool("P")
    meta(f)["tool"] = tip


def _armless(who, facing, grid):
    """A walking or standing grid without the arm that takes the goad: the near one
    side on, his right one from in front and behind."""
    f = {(x, y): ch for y, r in enumerate(grid) for x, ch in enumerate(r) if ch != "."}
    if facing == "east":
        return f
    right = facing == "north"                                # of the picture
    lo, hi = ((25, 31) if right else (0, 6)) if who == "man" else ((24, 31) if right else (0, 7))
    return {(x, y): ch for (x, y), ch in f.items() if not (lo <= x <= hi and 21 <= y <= 40)}


def _drive_grid(who, facing, i):
    """Frame i of the walk, or standing (i None), its near arm left out side on."""
    if facing != "east":
        return getattr(W, "%s_%s" % (who, facing))()[i] if i is not None else getattr(V, "%s_%s" % (who.upper(), facing.upper()))
    if who == "man":
        if i is None:
            return W._frame_e(W.LEG_STRAIGHT, W.LEG_STRAIGHT, [], None, 0)
        bob = W.BOB[i]
        near, far = ((W.LEG_FWD, W.LEG_BACK), (W.LEG_STRAIGHT, W.LEG_LIFT), (W.LEG_STRAIGHT, W.LEG_PASS), (W.LEG_BACK, W.LEG_FWD),
                     (W.LEG_LIFT, W.LEG_STRAIGHT), (W.LEG_PASS, W.LEG_STRAIGHT))[i]
        near, far = (W.planted(g, bob) if g is W.LEG_STRAIGHT else W.lifted(g, bob) for g in (near, far))
        return W._frame_e(near, far, [], W.FAR_HAND_FWD if i == 0 else W.FAR_HAND_BACK if i == 3 else None, bob)
    bob = 0 if i is None else W.BOB[i]
    grid = V.WOMAN_EAST if i is None else W.woman_east()[i]
    torso = GRIDS[("woman", "east")]
    return [torso[y + bob] if y + bob < 38 else grid[y] for y in range(64)]


def _drive(who, facing, frames):
    out = []
    for i in frames:
        f = _armless(who, facing, _drive_grid(who, facing, i))
        bob = 0 if i is None else W.BOB[i]
        sway = 0 if i is None else (0, 1, 1, 0, -1, -1)[i]
        meta(f)["head"] = (0, -bob)
        left, right = SHOULDER[(who, facing)]
        if facing == "east":
            hand = (left[0] + 11 + sway, left[1] + 9 - bob)
            _goad(f, hand, (hand[0] - 5, hand[1] + 11), (hand[0] + 17, hand[1] - 37 + sway))
            arm(f, who, (left[0], left[1] - bob), hand, el=(left[0] - 0.5, left[1] + 9.5 - bob))
        elif facing == "south":
            hand = (0, 34 - bob + sway)
            _goad(f, hand, (hand[0] + 3, hand[1] + 12), (hand[0] - 11, hand[1] - 37 + sway))
            arm(f, who, (left[0], left[1] - bob), hand, el=(left[0] - 4.5, left[1] + 8.5 - bob))
        else:
            hand = (31, 32 - bob - sway)
            _goad(f, hand, (hand[0] - 3, hand[1] + 12), (hand[0] + 11, hand[1] - 37 - sway))
            back_arm(f, who, (right[0], right[1] - bob), (right[0] + 3, right[1] + 9 - bob), dark=True)
            meta(f)["hands"].append(hand)
        out.append((f, 135))
    return out


def drive(who, facing):
    """Walking beside the oxen, the goad over the fist."""
    return _drive(who, facing, range(6))


def goad(who, facing):
    """Standing by them with it."""
    return _drive(who, facing, [None])

