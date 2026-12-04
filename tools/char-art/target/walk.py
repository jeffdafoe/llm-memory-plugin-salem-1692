"""LLM-1067 pilot: hand-drawn walk frames (6, at the rig's 135 ms), built
from the approved idle figures in views.py. Every leg and arm position is
drawn pixel by pixel below; frames are composed from them in whole pixels.

Facing east the near leg is in full colour and the far leg in its shade
tones, so the legs read as two when they pass. The body rises 1 px in the
passing frames (1, 2, 4, 5), as the rig's walk bobs the head.

Frames: 0 contact (near leg forward), 1 far leg lifting, 2 far leg passing,
3 contact (far leg forward), 4 near leg lifting, 5 near leg passing.
"""
import views as V

BOB = [0, 1, 1, 0, 1, 1]

# Far leg / far arm: each character in its shade tone.
DARKER = {"y": "r", "t": "r", "z": "v", "x": "v", "f": "d", "j": "d",
          "S": "s", "l": "s", "b": "s"}


def blank():
    return [["."] * 32 for _ in range(64)]


def put(g, y, x, s, shade=False):
    if not 0 <= y < len(g):
        return
    for i, ch in enumerate(s):
        if ch != "." and 0 <= x + i < 32:
            g[y][x + i] = DARKER.get(ch, ch) if shade else ch


def draw(g, segs, dy=0, shade=False):
    for y, x, s in segs:
        put(g, y - dy, x, s, shade)


# ---- man, facing east --------------------------------------------------------

def _rows(grid, y0, y1):
    """(y, x, s) segments of grid rows y0..y1, the opaque runs."""
    out = []
    for y in range(y0, y1 + 1):
        r = grid[y]
        x = 0
        while x < 32:
            if r[x] == ".":
                x += 1
                continue
            e = x
            while e < 32 and r[e] != ".":
                e += 1
            out.append((y, x, r[x:e]))
            x = e
    return out


IDLE_E = V.MAN_EAST

# The near arm as the idle figure holds it (x 12-19, rows 21-38).
ARM_HANG = [
    (21, 12, "1344431"), (22, 12, "1344431"), (23, 12, "1344431"), (24, 12, "1344321"),
    (25, 12, "1343321"), (26, 12, "1343221"), (27, 12, "1333221"), (28, 12, "1332221"),
    (29, 12, "1332221"), (30, 12, "1332221"), (31, 12, "1322221"), (32, 13, "132221"),
    (33, 13, "122221"), (34, 13, "144441"), (35, 14, "kSSsk"), (36, 14, "kSSSsk"),
    (37, 14, "kSsSsk"), (38, 15, "kkkk"),
]
# Swung back: the elbow 1 px behind, the hand 4 px behind.
ARM_BACK = ARM_HANG[:7] + [   # swung back: the hand 2 px behind
    (28, 12, "1332221"), (29, 12, "1332221"), (30, 11, "1332221"), (31, 11, "1322221"),
    (32, 11, "132221"), (33, 11, "122221"), (34, 11, "144441"), (35, 12, "kSSsk"),
    (36, 12, "kSSSsk"), (37, 12, "kSsSsk"), (38, 13, "kkkk"),
]
# Swung forward: the hand 3 px ahead.
ARM_FWD = ARM_HANG[:7] + [    # swung forward: the hand 2 px ahead
    (28, 12, "1332221"), (29, 12, "1332221"), (30, 13, "1332221"), (31, 13, "1322221"),
    (32, 15, "132221"), (33, 15, "122221"), (34, 15, "144441"), (35, 16, "kSSsk"),
    (36, 16, "kSSSsk"), (37, 16, "kSsSsk"), (38, 17, "kkkk"),
]
# The far hand where it shows past the body: ahead of it, or behind the back.
FAR_HAND_FWD = [(33, 21, "kssk"), (34, 21, "ksssk"), (35, 21, "kssk"), (36, 22, "kk")]
FAR_HAND_BACK = [(33, 7, "kssk"), (34, 6, "ksssk"), (35, 7, "kssk"), (36, 7, "kk")]

# The body without the near arm: the waistcoat filled in where the arm hung.
_TORSO_FILL = {21: "5777777", 22: "8777777", 23: "8777777", 24: "8777777", 25: "8777777",
               26: "8777777", 27: "7777777", 28: "7777776", 29: "7777776", 30: "7777766",
               31: "7777666", 32: "7776666", 33: "7766666", 34: "7666666", 35: "666666666",
               36: "6666666666", 37: "6666666655", 38: "555555555"}


def _torso_e(grid=IDLE_E):
    g = [list(r) for r in grid[:39]]
    for y, fill in _TORSO_FILL.items():
        x0 = 12 if y < 35 else 10
        for i, ch in enumerate(fill):
            if g[y][x0 + i] != "." or y >= 35:
                g[y][x0 + i] = ch
    return ["".join(r) for r in g]


TORSO_E = _torso_e()

# Seat of the breeches (both legs), rows 39-42.
SEAT = [(39, 10, "qyytttttrrq"), (40, 9, "qyyttttttrrq"), (41, 9, "qyytttttttrrq"), (42, 9, "qyttttttttrrq")]

# Leg poses, rows 43-63, the near leg's colours; DARKER makes a far leg.
LEG_STRAIGHT = _rows(IDLE_E, 43, 63)
LEG_FWD = [   # heel strike in front: a short step
    (43, 13, "qytttrq"), (44, 13, "qytttrq"), (45, 14, "qytttrq"), (46, 14, "qyttrrq"),
    (47, 14, "qrrjrrq"), (48, 15, "uzxxxvu"), (49, 15, "uzxxxvu"), (50, 15, "uzxxvvu"),
    (51, 15, "uzxxvu"), (52, 16, "uzxxvu"), (53, 16, "uzxvvu"), (54, 16, "uzxvvu"),
    (55, 16, "uzxvu"), (56, 16, "uxxvu"), (57, 16, "uxvvu"), (58, 16, "uxvvu"),
    (59, 16, "cddjdc"), (60, 15, "cddfffdc"), (61, 15, "cdffddddc"), (62, 15, "cdddddcc"),
    (63, 15, "cccccc"),
]
LEG_BACK = [  # pushing off behind, the heel just raised
    (43, 11, "qytttrq"), (44, 11, "qytttrq"), (45, 10, "qytttrq"), (46, 10, "qyttrrq"),
    (47, 10, "qrrjrrq"), (48, 9, "uzxxxvu"), (49, 9, "uzxxxvu"), (50, 9, "uzxxvvu"),
    (51, 9, "uzxxvu"), (52, 8, "uzxxvu"), (53, 8, "uzxvvu"), (54, 8, "uzxvvu"),
    (55, 8, "uzxvu"), (56, 7, "uxxvu"), (57, 7, "uxvvu"), (58, 7, "uxvvu"),
    (59, 7, "cddjdc"), (60, 7, "cdffdddc"), (61, 8, "cdddddc"), (62, 9, "cccccc"),
    (63, 12, "ccc"),
]
LEG_LIFT = [  # lifting off behind: the foot 2 px up
    (43, 11, "qytttrq"), (44, 11, "qytttrq"), (45, 11, "qytttrq"), (46, 10, "qyttrrq"),
    (47, 10, "qrrjrrq"), (48, 9, "uzxxvu"), (49, 9, "uzxxvu"), (50, 9, "uzxxvu"),
    (51, 8, "uzxvvu"), (52, 8, "uzxvvu"), (53, 8, "uzxvu"), (54, 7, "uzxvu"),
    (55, 7, "uxvvu"), (56, 7, "uxvvu"), (57, 6, "cddjc"), (58, 6, "cddfdc"),
    (59, 7, "cdffdc"), (60, 8, "cccc"),
]
LEG_PASS = [  # swinging through under the body, the foot just off the ground
    (43, 12, "qytttrq"), (44, 13, "qytttrq"), (45, 13, "qytttrq"), (46, 13, "qyttrrq"),
    (47, 13, "qrrjrrq"), (48, 13, "uzxxxvu"), (49, 13, "uzxxvvu"), (50, 13, "uzxxvu"),
    (51, 13, "uzxxvu"), (52, 13, "uzxvvu"), (53, 13, "uzxvvu"), (54, 13, "uxxvvu"),
    (55, 13, "uxvvvu"), (56, 13, "uxvvvu"), (57, 13, "uxvvvu"), (58, 13, "cddjdc"),
    (59, 13, "cddffddc"), (60, 13, "cdffdddc"), (61, 14, "cccccc"),
]


def planted(leg, bob):
    """A straight leg on the ground while the body is bob px up: rows above
    the ankle move up, one stocking row repeats, the foot stays down."""
    if not bob:
        return leg
    out = []
    for y, x, s in leg:
        if y <= 55:
            out.append((y - bob, x, s))
        if y == 55:
            out.append((55, x, s))
        if y > 55:
            out.append((y, x, s))
    return out


def lifted(leg, bob):
    return [(y - bob, x, s) for y, x, s in leg]


def _frame_e(near, far, arm, far_hand, bob, torso=None):
    g = blank()
    if far_hand:
        draw(g, far_hand, bob, shade=True)
    for y, row in enumerate(torso or TORSO_E):
        put(g, y - bob, 0, row)
    draw(g, far, shade=True)
    draw(g, SEAT, bob)
    draw(g, near)
    draw(g, arm, bob)
    return ["".join(r) for r in g]


def _walk_e(torso):
    return [
        _frame_e(LEG_FWD, LEG_BACK, ARM_BACK, FAR_HAND_FWD, 0, torso),
        _frame_e(planted(LEG_STRAIGHT, 1), lifted(LEG_LIFT, 1), ARM_HANG, None, 1, torso),
        _frame_e(planted(LEG_STRAIGHT, 1), lifted(LEG_PASS, 1), ARM_HANG, None, 1, torso),
        _frame_e(LEG_BACK, LEG_FWD, ARM_FWD, FAR_HAND_BACK, 0, torso),
        _frame_e(lifted(LEG_LIFT, 1), planted(LEG_STRAIGHT, 1), ARM_HANG, None, 1, torso),
        _frame_e(lifted(LEG_PASS, 1), planted(LEG_STRAIGHT, 1), ARM_HANG, None, 1, torso),
    ]


def man_east():
    return _walk_e(TORSO_E)


def man_crop_east():
    return _walk_e(_torso_e(V.MAN_CROP_EAST))


# ---- facing south and north: the legs step, the arms swing ----------------------
# The same step as facing east: frame 0 contact (the viewer's left foot ahead),
# 1 and 2 the right leg swinging through, 3 contact (right ahead), 4 and 5 the
# left. The ground is seen from above, so the foot nearer the viewer is lower on
# the screen: coming, that is the one ahead; going, the one behind.

# (left, right) how far each foot is above the standing ground line, in px.
STEP = {"south": [(-1, 3), (0, 5), (1, 4), (3, -1), (5, 0), (4, 1)],
        "north": [(2, 0), (1, 4), (0, 5), (0, 2), (4, 1), (5, 0)]}
# The foot in the air in each frame: 0 the left, 1 the right, None neither.
AIR = [None, 1, 1, None, 0, 0]
# (left, right) how much longer each arm is drawn. The arm opposite the foot
# ahead swings ahead: coming, it is nearer and longer; going, shorter.
SWING = {"south": [(-2, 2), (-1, 1), (1, -1), (2, -2), (1, -1), (-1, 1)],
         "north": [(2, -2), (1, -1), (-1, 1), (-2, 2), (-1, 1), (1, -1)]}
# How far a skirt's or a cloak's hem swings to the side, a step behind the legs.
SWAY = [1, -1, -2, -1, 1, 2]
# (left, right) how far a cloak's hem is kicked up over each leg.
KICK = {"south": [(0, 1), (0, 3), (0, 2), (1, 0), (3, 0), (2, 0)],
        "north": [(0, 1), (0, 4), (0, 4), (1, 0), (4, 0), (4, 0)]}


def _slice(grid, y0, y1, x0, x1, keep=None):
    rows = []
    for y in range(y0, y1 + 1):
        r = grid[y][x0:x1 + 1]
        if keep is not None:
            r = "".join(ch if ch in keep else "." for ch in r)
        rows.append(r)
    return rows


def _stretch(rows, n, at):
    """rows made n long by repeating, or dropping, the row at index at."""
    rows = list(rows)
    while len(rows) < n:
        rows.insert(at, rows[at])
    while len(rows) > n:
        rows.pop(at)
    return rows


def _place(g, rows, y0, x0):
    for i, r in enumerate(rows):
        put(g, y0 + i, x0, r)


MAN_ARMS = ((0, 6), (25, 31))
MAN_LEGS = ((7, 15), (16, 24))


def _recolour(rows, idx, cols, src_ch, dst_ch):
    if idx < len(rows):
        r = list(rows[idx])
        for c in cols:
            if c < len(r) and r[c] in src_ch:
                r[c] = dst_ch
        rows[idx] = "".join(r)


def _knee(leg, raise_, facing):
    """Light and shade on a leg swinging through (rows: breeches 0-4 with the
    knee band at 4, stockings from 5). Facing the viewer the bent knee comes
    forward into the light and the shin below it falls back into shade; from
    behind a crease shows behind the knee, the calf catches the light and the
    sole turns up."""
    leg = list(leg)
    if facing == "south":
        for i in (1, 2, 3):
            _recolour(leg, i, (2, 3, 4, 5), "tr", "y")
        for i in range(6, len(leg) - 4):
            _recolour(leg, i, range(2, 7), "xz", "v")
    else:
        _recolour(leg, 3, (2, 3, 4, 5, 6), "ty", "r")
        _recolour(leg, 5, (2, 3, 4, 5), "xz", "v")
        for i in (7, 8):
            _recolour(leg, i, (3, 4), "x", "z")
        for i in (-3, -2):
            _recolour(leg, len(leg) + i, range(9), "f", "d")
    return leg


def _walk_front_man(grid, facing="south"):
    frames = []
    for f in range(6):
        bob = BOB[f]
        g = blank() + [["."] * 32]                # the near foot comes a row lower
        # Head, body and seat, without the arms and the legs below the seat.
        for y in range(0, 43):
            row = list(grid[y])
            if 22 <= y <= 38:
                for a, b in MAN_ARMS:
                    for x in range(a, b + 1):
                        row[x] = "."
            put(g, y - bob, 0, "".join(row))
        for side, ((a, b), raise_) in enumerate(zip(MAN_LEGS, STEP[facing][f])):
            leg = _slice(grid, 43, 63, a, b)
            if side == AIR[f]:
                leg = _knee(leg, raise_, facing)
                leg.pop(1)                        # the thigh, seen end on
            leg = _stretch(leg, 21 - raise_ + bob, 9)
            _place(g, leg, 43 - bob, a)
        for (a, b), swing in zip(MAN_ARMS, SWING[facing][f]):
            arm = _slice(grid, 22, 38, a, b)
            arm = _stretch(arm, 17 + swing, 8)
            _place(g, arm, 22 - bob, a)
        frames.append(["".join(r) for r in g])
    return frames


def man_south():
    return _walk_front_man(V.MAN_SOUTH)


def man_north():
    return _walk_front_man(V.MAN_NORTH, "north")


# The woman: her legs are under the petticoat. The foot nearer the viewer shows
# whole below the hem, which rides up over it, and the other hardly at all; the
# knee ahead presses a light fold into the cloth, and the hem swings.
ARM_CH = set("1234kSsl")
WOMAN_ARMS = ((0, 7), (24, 31))
WOMAN_FEET = (8, 16)
# A foot by how many rows of it show.
FOOT = {0: [], 1: [".cddddc."], 2: [".cdffdc.", ".cccccc."], 3: [".cddddc.", "cddffddc", "cccccccc"]}
SHOWN = {"south": [(3, 1), (2, 0), (2, 1), (1, 3), (0, 2), (1, 2)],
         "north": [(1, 3), (1, 2), (2, 1), (3, 1), (2, 1), (1, 2)]}
PRESS = [0, None, 1, 1, None, 0]                 # the side whose knee is in the cloth
# (left, right) how far the hem rides up over each foot.
HEM = {"south": [(2, 0), (1, 0), (0, 1), (0, 2), (0, 1), (1, 0)],
       "north": [(0, 2), (0, 2), (0, 1), (2, 0), (2, 0), (1, 0)]}


def _hem(grid, lifts, sway):
    """The skirt with its lowest rows raised over each foot, the edges of the
    raised part a row lower. The skirt is moved by sway afterwards."""
    g = [list(r) for r in grid]
    for foot, up in zip(WOMAN_FEET, lifts):
        x0 = foot - sway
        for x in range(x0, x0 + 8):
            k = up - (1 if x in (x0, x0 + 7) else 0)
            if k > 0:
                col = [g[y][x] for y in range(64)]
                for y in range(57, 62):
                    g[y][x] = col[y + k] if y + k <= 61 else "."
    return ["".join(r) for r in g]


def _walk_front_woman(grid, facing="south"):
    frames = []
    for f in range(6):
        bob = BOB[f]
        g = blank() + [["."] * 32]
        # Feet first: the skirt is drawn over them.
        for x, shown, up in zip(WOMAN_FEET, SHOWN[facing][f], HEM[facing][f]):
            rows = FOOT[shown]
            if shown:
                above = bob + up
                # All shoe: a bare ankle would show the ground through it.
                rows = ["cddddddc" if up else ".cddddc."] * above + rows
                _place(g, rows, 62 - above, x)
        skirt = _hem(grid, HEM[facing][f], SWAY[f])
        for y in range(0, 62):
            row = list(skirt[y])
            if 22 <= y <= 37:
                for a, b in WOMAN_ARMS:
                    for x in range(a, b + 1):
                        if row[x] in ARM_CH:
                            row[x] = "."
            if facing == "south" and PRESS[f] is not None and 47 <= y <= 55:
                for x in ((11, 12) if PRESS[f] == 0 else (18, 19)):
                    row[x] = {"2": "4", "3": "4", "I": "J", "G": "I"}.get(row[x], row[x])
            s = "".join(row)
            by = 0 if y < 46 else SWAY[f] if abs(SWAY[f]) < 2 or y >= 53 else SWAY[f] // abs(SWAY[f])
            if by:
                s = ("." * by + s[:-by]) if by > 0 else (s[-by:] + "." * -by)
            put(g, y - bob, 0, s)
        for (a, b), swing in zip(WOMAN_ARMS, SWING[facing][f]):
            arm = _slice(grid, 22, 37, a, b, keep=ARM_CH)
            arm = _stretch(arm, 16 + max(-1, swing), 9)
            _place(g, arm, 22 - bob, a)
        frames.append(["".join(r) for r in g])
    return frames


def woman_south():
    return _walk_front_woman(V.WOMAN_SOUTH)


def woman_north():
    return _walk_front_woman(V.WOMAN_NORTH, "north")


# ---- the woman facing east --------------------------------------------------------
# The forearm swings 2 px back or forward; the feet show under the hem in a
# stride at contact (the front foot's toe up, the back heel raised), and the
# hem spreads 1 px each way with them.

SKIN = set("kSsl")


def _inpaint(row, holes):
    """Fill holes (x positions) from the nearest non-hole pixel on the left,
    or the right: what the swung forearm uncovers."""
    out = list(row)
    for x in holes:
        for d in (1, 2, 3, -1, -2, -3):
            src = x - d
            if 0 <= src < 32 and src not in holes and row[src] != ".":
                out[x] = row[src]
                break
    return "".join(out)


def _woman_east(grid, swing, feet, spread, bob, swish=0, under=None):
    g = blank()
    for (y, x, s, shade) in feet:
        put(g, y, x, s, shade)
    arm = {}
    for y in range(29, 38):
        holes = [x for x in range(13, 20) if grid[y][x] in SKIN]
        arm[y] = [(x, grid[y][x]) for x in holes]
        if under is not None and y >= 34:
            row = "".join(under[y][x] if x in holes else grid[y][x] for x in range(32))
        else:
            row = _inpaint(grid[y], set(holes))
        put(g, y - bob, 0, row)
    for y in list(range(0, 29)) + list(range(38, 62)):
        row = grid[y]
        if spread and y >= 56:
            r = list(row)
            xs = [x for x, ch in enumerate(r) if ch != "."]
            r[xs[0] - 1] = r[xs[0]]
            r[xs[-1] + 1] = r[xs[-1]]
            row = "".join(r)
        if swish and y >= 56:
            # The hem swishes: the lower rows ride 1 px back or forward.
            row = ("." + row[:-1]) if swish > 0 else (row[1:] + ".")
        put(g, y - bob, 0, row)
    for y, px in arm.items():
        dx = swing if y > 29 else (swing // 2)
        for x, ch in px:
            put(g, y - bob, x + dx, ch)
    return ["".join(r) for r in g]


FOOT_FRONT = [(62, 19, "cddfffdc"), (63, 19, "ccccc")]
FOOT_BACK = [(62, 10, "cddc"), (63, 11, "ccc")]
FOOT_IDLE = [(62, 14, "cddffddc"), (63, 14, "cccccccccc")]


def _feet(near, far):
    return [(y, x, s, True) for y, x, s in far] + [(y, x, s, False) for y, x, s in near]


def woman_east():
    grid = V.WOMAN_EAST
    idle_bob = [(y, x, s, False) for y, x, s in FOOT_IDLE] + [(61, 15, "uxxvu", False)]
    return [
        _woman_east(grid, -2, _feet(FOOT_FRONT, FOOT_BACK), True, 0),
        _woman_east(grid, 0, idle_bob, False, 1, -1),
        _woman_east(grid, 0, idle_bob, False, 1, 1),
        _woman_east(grid, 2, _feet(FOOT_BACK, FOOT_FRONT), True, 0),
        _woman_east(grid, 0, idle_bob, False, 1, -1),
        _woman_east(grid, 0, idle_bob, False, 1, 1),
    ]


# ---- the woman's petticoat from the side, redrawn per walk state ------------------
# Not a flat trapezoid: full over the hips, falling nearly straight, flaring
# at the hem, with fold ridges (a lit pixel, its shade beside it) gathered at
# the waist and spreading toward the hem. The folds move with the walk: in
# the stride the forward knee presses a highlight into the front and the
# back folds trail; passing, the lower folds swing back, then forward.

# Per row: back outline x, apron's inner edge x, front outline x.
SKIRT_E = {
    35: (10, 19, 23), 36: (9, 19, 23), 37: (8, 20, 24), 38: (8, 20, 24),
    39: (7, 20, 24), 40: (7, 20, 24), 41: (7, 20, 24), 42: (7, 20, 24),
    43: (7, 21, 25), 44: (7, 21, 25), 45: (7, 21, 25), 46: (7, 21, 25), 47: (7, 21, 25),
    48: (6, 21, 25), 49: (6, 21, 25), 50: (6, 21, 25), 51: (6, 21, 25), 52: (6, 21, 25),
    53: (6, 22, 26), 54: (6, 22, 26), 55: (6, 22, 26), 56: (6, 22, 26),
    57: (5, 22, 26), 58: (5, 22, 26), 59: (5, 22, 26), 60: (5, 22, 26), 61: (5, 22, 26),
}
APRON_END = 57          # the apron's hem row; below it the skirt shows to the front
# Fold ridges: x at the waist (row 38) and at the hem (row 60).
FOLDS_E = [(11, 9), (14, 13), (17, 17)]


def _fold_x(i, y, state):
    top, hem = FOLDS_E[i]
    t = max(0.0, min(1.0, (y - 38) / 22))
    x = top + (hem - top) * t
    low = max(0.0, (y - 48) / 12)               # how far down the lower skirt
    if state == "back":                          # passing: the hem swings back
        x -= round(1.5 * low)
    elif state == "fwd":                         # ...then forward
        x += round(1.5 * low)
    elif state == "stride":
        if i == 2:                               # the front fold rides over the knee
            x += round(2 * max(0.0, min(1.0, (y - 42) / 8)))
        if i == 0:                               # the back fold trails the back leg
            x -= round(2 * low)
    return round(x)


def skirt_side(state):
    """Rows 34-61 of the woman's side figure: bow, band, petticoat, apron.
    state: stride (contact frames), back or fwd (passing frames)."""
    g = blank()
    put(g, 34, 7, "1441" + "33333333" + "4431")
    put(g, 35, 8, "141")
    put(g, 36, 9, "14")
    put(g, 37, 9, "1")
    for y, (bx, ax, fx) in SKIRT_E.items():
        if state == "stride" and y >= 52:
            bx -= 1                               # the hem spreads with the stride
        if state == "back" and y >= 56:
            bx -= 1
        if state == "fwd" and y >= 56:
            fx += 1
        apron = y <= APRON_END
        right = ax - 1 if apron else fx - 1
        row = ["."] * 32
        row[bx] = "F"
        for x in range(bx + 1, right + 1):
            row[x] = "I"
        row[bx + 1] = "J"                         # the lit back edge
        if y <= 37:                               # tight gathers at the waist
            for x in range(bx + 2, right + 1):
                row[x] = "J" if (x - bx) % 3 == 0 else ("G" if (x - bx) % 3 == 1 else "I")
        else:
            for i in range(len(FOLDS_E)):
                if i == 1 and y < 42:             # the middle fold starts lower
                    continue
                x = _fold_x(i, y, state)
                if bx + 2 <= x <= right - 1:
                    row[x] = "J"
                    if y >= 47 and x + 2 <= right - 1:
                        row[x + 2] = "G"          # wider below the knee
                    else:
                        row[x + 1] = "G"
            row[right] = "G"                      # shade under the apron's edge
        if state == "stride" and 45 <= y <= 50:
            for x in (18, 19):                    # the knee pressing the cloth
                if bx + 2 <= x <= right:
                    row[x] = "J"
        if y >= 60:
            for x in range(bx + 1, right + 1):
                if row[x] != "J":
                    row[x] = "G"
        if apron:
            row[ax] = "1"
            for x in range(ax + 1, fx):
                row[x] = "4" if x <= ax + 2 else "3"
            row[fx] = "1"
            if y == APRON_END:
                for x in range(ax, fx + 1):
                    row[x] = "1"
        else:
            row[fx] = "F"
        if y == 61:
            row = ["F" if ch != "." else "." for ch in row]
        put(g, y, 0, "".join(row))
    return ["".join(r) for r in g][34:62]


def _woman_side_grid(state, hand=True):
    """The approved side figure with its skirt redrawn for state; the hand
    kept in front of it, or left off (hand=False: what lies under it)."""
    base = [list(r) for r in V.WOMAN_EAST]
    skirt = skirt_side(state)
    for i, row in enumerate(skirt):
        y = 34 + i
        keep = {x: base[y][x] for x in range(12, 21) if hand and y <= 37 and base[y][x] in SKIN}
        base[y] = list(row)
        for x, ch in keep.items():
            base[y][x] = ch
    return ["".join(r) for r in base]


def woman_east():
    stride, back, fwd = (_woman_side_grid(s) for s in ("stride", "back", "fwd"))
    under = _woman_side_grid("stride", hand=False)
    idle_bob = [(y, x, s, False) for y, x, s in FOOT_IDLE] + [(61, 15, "uxxvu", False)]
    return [
        _woman_east(stride, -2, _feet(FOOT_FRONT, FOOT_BACK), False, 0, under=under),
        _woman_east(back, 0, idle_bob, False, 1),
        _woman_east(fwd, 0, idle_bob, False, 1),
        _woman_east(stride, 2, _feet(FOOT_BACK, FOOT_FRONT), False, 0, under=under),
        _woman_east(back, 0, idle_bob, False, 1),
        _woman_east(fwd, 0, idle_bob, False, 1),
    ]
