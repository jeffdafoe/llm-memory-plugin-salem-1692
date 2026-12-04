"""LLM-1067: sleeping, drinking and sitting on the ground, drawn from the
approved standing figures (views.py). The head and torso are the approved
pixels; the arms, legs and skirts below are drawn here.

The mug is a prop of its own in the game; here it is drawn in place (palette
characters MNPQ), last.
"""
import seat as S
import views as V
import walk as W

GROUND = 17            # how far sitting on the ground lowers the head and body


def _copy(grid, skip=()):
    g = W.blank()
    for y, r in enumerate(grid):
        for x, ch in enumerate(r):
            if ch != "." and (x, y) not in skip:
                g[y][x] = ch
    return g


def _down(grid, last, skip=(), by=GROUND):
    g = W.blank()
    for y in range(last + 1):
        for x, ch in enumerate(grid[y]):
            if ch != "." and (x, y) not in skip:
                g[y + by][x] = ch
    return g


# ---- asleep: only the head shows, on the pillow --------------------------------

def doze(grid):
    """The south view with its eyes shut: a lid line where each eye was."""
    g = [list(r) for r in grid]
    for y in range(12, 16):
        for x in range(6, 26):
            if g[y][x] in "ew":
                g[y][x] = "S"
    for x0, x1 in ((11, 13), (18, 20)):
        for x in range(x0, x1 + 1):
            g[14][x] = "k"
    return ["".join(r) for r in g]


def man_doze():
    return doze(V.MAN_SOUTH)


def woman_doze():
    return doze(V.WOMAN_SOUTH)


# ---- drinking ------------------------------------------------------------------

MUG_UP = [(17, 13, "MMMMMM"), (18, 12, "MQPPPPNM"), (19, 12, "MQPNNPNM"), (20, 12, "MPPNNPNM"), (21, 12, "MPPPPNNM"),
          (22, 12, "MNNNNNNM"), (23, 13, "MMMMMM")]
MUG_LOW = [(24, 13, "MMMMMMM"), (25, 13, "MNNNNNM"), (26, 13, "MQPPPNM"), (27, 13, "MQPPPNM"), (28, 13, "MQPPPNM"),
           (29, 13, "MQPPPNM"), (30, 13, "MPPNNNM"), (31, 13, "MMMMMMM")]
MUG_E_UP = [(13, 27, "MMM"), (14, 26, "MPPNM"), (15, 25, "MQPPPM"), (16, 24, "MQPPPNM"), (17, 25, "MPPPNM"),
            (18, 26, "MNNM"), (19, 27, "MM")]
MUG_E_LOW = [(22, 25, "MMMMMM"), (23, 25, "MNNNNM"), (24, 25, "MQPPNM"), (25, 25, "MQPPNM"), (26, 25, "MQPPNM"),
             (27, 25, "MPNNNM"), (28, 25, "MMMMMM")]


def _arm_hole(grid, x1, y0, y1):
    """The near arm's pixels at the viewer's left, to be drawn again."""
    return {(x, y) for y in range(y0, y1 + 1) for x in range(0, x1 + 1)}


MAN_UP = [
    (29, 1, "133322221"), (30, 1, "133222221"), (31, 2, "1222221"), (32, 3, "11111"),
    (28, 1, "1333332221"), (27, 3, "133333221"), (26, 5, "13333221"), (25, 6, "1333321"), (24, 7, "1333321"),
    (24, 8, "144431"), (23, 8, "kSSSk"), (22, 8, "klSSSk"), (21, 8, "klSSSk"), (20, 8, "klSSSk"),
    (19, 9, "kSSk"), (18, 9, "kkk")]
MAN_LOW = [
    (27, 2, "13333331"), (28, 1, "133333333441"), (29, 1, "133333333441"), (30, 1, "133322222331"), (31, 2, "12222222331"),
    (32, 3, "1111111111"),
    (27, 10, "kSSk"), (28, 10, "klSSSk"), (29, 10, "klSSSk"), (30, 10, "kSSSsk"), (31, 11, "kkkk")]


def man_drink_south():
    out = []
    for arm, mug in ((MAN_UP, MUG_UP), (MAN_LOW, MUG_LOW)):
        g = _copy(V.MAN_SOUTH, _arm_hole(V.MAN_SOUTH, 6, 30, 38))
        W.draw(g, arm)
        W.draw(g, mug)
        out.append(S._rows(g))
    return out


WOMAN_UP = [
    (32, 4, "kkkk"), (31, 2, "kSSSssk"), (30, 2, "klSSSSsk"), (29, 2, "klSSSSSsk"), (28, 3, "klSSSSSsk"), (27, 5, "klSSSSsk"),
    (26, 6, "klSSSsk"), (25, 7, "klSSsk"), (24, 8, "klSSk"), (23, 8, "kSSSk"), (22, 8, "klSSSk"), (21, 8, "klSSSk"),
    (20, 8, "klSSSk"), (19, 9, "kSSk"), (18, 9, "kkk")]
WOMAN_LOW = [
    (27, 9, "kkkkk"), (28, 3, "kkkkkklSSSk"), (29, 2, "klSSSSSSSSSk"), (30, 2, "klSSSSSSSSSk"), (31, 2, "kSSSSSSsSSSk"), (32, 3, "kSssskkkkkk"),
    (33, 4, "kkkk")]


def woman_drink_south():
    out = []
    for arm, mug in ((WOMAN_UP, MUG_UP), (WOMAN_LOW, MUG_LOW)):
        g = _copy(V.WOMAN_SOUTH, {(x, y) for x, y in _arm_hole(V.WOMAN_SOUTH, 7, 29, 37)
                                  if V.WOMAN_SOUTH[y][x] in "kSsl"})
        W.draw(g, arm)
        W.draw(g, mug)
        out.append(S._rows(g))
    return out


SLEEVE_E = [(21, 12, "1344431"), (22, 12, "1344431"), (23, 12, "1344431"), (24, 12, "13443321"), (25, 13, "1343321"),
            (26, 13, "13433221")]
MAN_E_UP = SLEEVE_E + [
    (27, 14, "1333322221"), (28, 14, "1333332221"), (29, 15, "133222221"), (30, 16, "1111111"),
    (26, 19, "133321"), (25, 20, "133321"), (24, 20, "133321"), (23, 21, "144431"), (22, 21, "144431"),
    (21, 21, "kSSSk"), (20, 21, "klSSSk"), (19, 21, "klSSSk"), (18, 22, "klSSk"), (17, 23, "kkk")]
MAN_E_LOW = SLEEVE_E + [
    (25, 20, "111"), (26, 16, "133333441"), (27, 14, "1333333333441"), (28, 14, "1333322222331"), (29, 15, "11222211111"),
    (30, 17, "1111"),
    (24, 23, "kkk"), (25, 22, "kSSSk"), (26, 22, "klSSSk"), (27, 22, "kSSSsk"), (28, 23, "kkkk")]


def man_drink_east():
    out = []
    for arm, mug in ((MAN_E_UP, MUG_E_UP), (MAN_E_LOW, MUG_E_LOW)):
        g = _copy(W.TORSO_E)
        W.draw(g, W.SEAT)
        W.draw(g, W.LEG_STRAIGHT)
        W.draw(g, mug)
        W.draw(g, arm)
        out.append(S._rows(g))
    return out


def _woman_e_torso():
    rows = list(V.WOMAN_EAST)
    for y in range(29, 38):
        rows[y] = W._inpaint(rows[y], {x for x in range(12, 21) if rows[y][x] in W.SKIN})
    return rows


WOMAN_E_UP = [
    (31, 15, "kkkkk"), (30, 13, "kSSSSSsk"), (29, 13, "klSSSSSSk"), (28, 14, "klSSSSSsk"), (27, 16, "klSSSSsk"), (26, 18, "klSSSk"),
    (25, 19, "klSSk"), (24, 20, "klSSk"), (23, 20, "klSSk"), (22, 21, "klSSk"), (21, 21, "kSSSk"), (20, 21, "klSSSk"), (19, 21, "klSSSk"),
    (18, 22, "klSSk"), (17, 23, "kkk")]
WOMAN_E_LOW = [
    (25, 22, "kkk"), (26, 15, "kkkkkklSSSk"), (27, 14, "klSSSSSSSSSk"), (28, 13, "klSSSSSSSSSSk"), (29, 13, "kSSSSSSsssSSk"), (30, 14, "kSssssskkkk"),
    (31, 15, "kkkkkk")]


def woman_drink_east():
    out = []
    for arm, mug in ((WOMAN_E_UP, MUG_E_UP), (WOMAN_E_LOW, MUG_E_LOW)):
        g = _copy(_woman_e_torso())
        W.draw(g, mug)
        W.draw(g, arm)
        out.append(S._rows(g))
    return out


# From behind the forearm and the mug are out of sight; the elbow lifts.

def man_drink_north():
    out = []
    for lift in (1, 0):
        g = _copy(V.MAN_NORTH, {(x, y) for y in range(30 - lift, 39) for x in range(25, 32)})
        W.draw(g, [(30 - lift, 25, "132221"), (31 - lift, 25, "12221"), (32 - lift, 26, "111")])
        out.append(S._rows(g))
    return out


def woman_drink_north():
    out = []
    for lift in (1, 0):
        g = _copy(V.WOMAN_NORTH, {(x, y) for y in range(29, 38) for x in range(23, 32)
                                  if V.WOMAN_NORTH[y][x] in "kSsl"})
        W.draw(g, [(29, 24, "kSssk"), (30, 24, "kSsk")][:2 - lift] + [(31 - lift, 25, "kk")])
        out.append(S._rows(g))
    return out


# ---- sitting on the ground -----------------------------------------------------

D = GROUND - S.DROP

def _lap(g, spans, y0):
    """Crossed legs' breeches: one smooth shape, lit on its upper left."""
    for i, (a, b) in enumerate(spans):
        for x in range(a, b + 1):
            edge = x in (a, b) or i == len(spans) - 1
            g[y0 + i][x] = "q" if edge else "y" if x < a + 4 and i < 4 else "r" if x > b - 5 or i > len(spans) - 3 else "t"
    for i in (0, 1, 2):                                      # the outline where a row steps out past the one above
        a, b = spans[i]
        c, d = spans[i + 1]
        for x in list(range(c, a)) + list(range(b + 1, d + 1)):
            g[y0 + i + 1][x] = "q"


# Cross-legged: the knees low and wide, the shins crossed in front, each shoe
# under the other knee. (y, x, s), the far shin first.
SHINS = [
    (58, 20, "uxxvvu"), (59, 16, "uuxxxvvvu"), (60, 12, "uxxxxvvvuu"), (61, 9, "uxxxvvvuu"), (62, 9, "uvvvuuu"),
    (59, 5, "cccc"), (60, 4, "cffddc"), (61, 4, "cfdddc"), (62, 4, "cddddc"), (63, 5, "cccccc"),
    (58, 6, "uzzxxu"), (59, 6, "uzzxxxxuu"), (60, 9, "uzzxxxxvuu"), (61, 12, "uuzxxxxvvu"), (62, 15, "uuxxxvvu"),
    (63, 17, "uuuuu"),
    (59, 23, "cccc"), (60, 22, "cffddc"), (61, 22, "cffddc"), (62, 22, "cddddc"), (63, 21, "cccccc"),
]


def man_sit_south():
    g = _down(V.MAN_SOUTH, 38)                               # the arms hang to the knees
    lap = W.blank()
    _lap(lap, [(7, 24), (4, 27), (2, 29), (1, 30), (1, 30), (1, 30), (1, 30), (2, 29), (4, 27)], 54)
    for y in range(54, 63):
        for x in range(32):
            if lap[y][x] != "." and g[y][x] not in "kSsl":
                g[y][x] = lap[y][x]
    W.draw(g, SHINS)
    return S._rows(g)


def man_sit_north():
    g = _down(V.MAN_NORTH, 38)
    lap = W.blank()
    _lap(lap, [(7, 24), (6, 25), (4, 27), (2, 29), (1, 30), (1, 30), (1, 30), (2, 29), (4, 27)], 55)
    for y in range(55, 64):
        for x in range(32):
            if lap[y][x] != "." and g[y][x] not in "kSsl":
                g[y][x] = lap[y][x]
    for y in range(57, 62):                                  # the seat's seam
        g[y][15] = "r"
    return S._rows(g)


MAN_SIT_EAST = [    # cross-legged: the near thigh along the ground, its shin folded under
    (54, 9, "qyyyyyyyyqqqq"), (55, 8, "qyyttttttttyyyyqqq"), (56, 8, "qyttttttttttttttyyyq"),
    (57, 8, "qytttttttttttttttttyyq"), (58, 8, "qttttttttttttttttttttrq"), (59, 8, "qtttttttttttttttttttrrq"),
    (60, 8, "qrttttttrrrrrrrrrrrrjrq"), (61, 8, "qrrrrrrquxxxxxxxxxxvvuq"), (62, 9, "qqqqqcddduvvvvvvvvvuu"),
    (63, 13, "ccccccuuuuuuuuu"),
    (61, 13, "cddcuxxxxxxxxxxvvu"), (62, 12, "cdffdcuvvvvvvvvvuu"), (63, 12, "cccccccuuuuuuuuu")]
MAN_SIT_ARM_E = [(y + D, x, s) for y, x, s in S.ARM_EAST]


def man_sit_east():
    g = _down(W.TORSO_E, 38)
    W.draw(g, MAN_SIT_EAST)
    W.draw(g, MAN_SIT_ARM_E)
    return S._rows(g)


def _skirt(g, edge, y0, colour):
    for y in range(y0, 64):
        a, b = S._span(edge, y)
        for x in range(a, b + 1):
            g[y][x] = "F" if x in (a, b) or y == 63 else colour(x, y, a, b)


# The hem's lowest row in each column, from the middle out: the skirt lies on
# the ground in a curve, dipping where its folds end.
HEM = [63, 63, 63, 62, 62, 63, 63, 63, 62, 61, 62, 62, 61, 60, 59, 58]


def _round_hem(g):
    last = [HEM[int(abs(x - 15.5))] for x in range(32)]
    for x in range(32):
        step = min(last[max(0, x - 1)], last[min(31, x + 1)])
        for y in range(54, 64):
            if y > last[x]:
                g[y][x] = "."
            elif g[y][x] != "." and (y == last[x] or y > step):
                g[y][x] = "F"
            elif g[y][x] == "F" and y > 60:
                g[y][x] = "G"


def woman_sit_south(arms=True):
    g = _down(V.WOMAN_SOUTH, 33, S._arm_px(V.WOMAN_SOUTH, 29, 37))
    edge = {51: (8, 23), 52: (6, 25), 53: (4, 27), 54: (3, 28), 55: (2, 29), 57: (1, 30), 60: (0, 31), 63: (1, 30)}

    def colour(x, y, a, b):
        if y >= 62 or x >= b - 2:
            return "G"
        if y >= 56 and x in (5, 10, 21, 26):
            return "G"
        if y >= 56 and x in (6, 11, 22) or x == a + 1 or (53 <= y <= 55 and (a + 3 <= x <= a + 7 or 20 <= x <= 23)):
            return "J"
        return "I"
    _skirt(g, edge, 51, colour)
    for y in range(51, 62):                                  # the apron over her lap
        a, b = {51: (11, 20), 52: (10, 21), 53: (10, 21)}.get(y, (9, 22))
        for x in range(a, b + 1):
            end = 60 if 12 <= x <= 19 else 59
            if y <= end:
                g[y][x] = "1" if x in (a, b) or y == end else ("2" if x in (13, 18) and y > 56 else "4" if x < 17 else "3")
    _round_hem(g)
    for y in range(34, 39):
        for x, ch in enumerate(V.WOMAN_SOUTH[y]):
            if ch in "ABCD":
                g[y + GROUND][x] = ch
    if not arms:
        return S._rows(g)
    fore = [(y + D, x, s) for y, x, s in S.WOMAN_FOREARM]
    W.draw(g, S._mirror(fore, S.SHADE_ARM))
    W.draw(g, fore)
    return S._rows(g)


def woman_sit_north(arms=True):
    g = _down(V.WOMAN_NORTH, 38, S._arm_px(V.WOMAN_NORTH, 30, 38))
    edge = {51: (8, 23), 52: (6, 25), 53: (5, 26), 55: (3, 28), 57: (2, 29), 60: (1, 30), 63: (2, 29)}
    keep = {(x, y): g[y][x] for y in range(51, 64) for x in range(32) if g[y][x] in S.LINEN}

    def colour(x, y, a, b):
        if y >= 62 or x >= b - 2 or x in (9, 22) and y > 54 or x in (12, 19):
            return "G"
        return "J" if x == a + 1 or x in (10, 13) and y > 56 else "I"
    _skirt(g, edge, 51, colour)
    for (x, y), ch in keep.items():
        g[y][x] = ch
    _round_hem(g)
    if not arms:
        return S._rows(g)
    elbow = [(38 + D, 4, "kSsk"), (39 + D, 5, "kk")]
    W.draw(g, elbow)
    W.draw(g, S._mirror(elbow, {}))
    return S._rows(g)


def woman_sit_east(arms=True):
    src = list(V.WOMAN_EAST)
    for y in range(29, 34):
        src[y] = W._inpaint(src[y], {x for x in range(12, 20) if src[y][x] in W.SKIN})
    g = _down(src, 33)
    edge = {51: (9, 20), 52: (8, 22), 53: (7, 24), 54: (6, 25), 55: (6, 26), 56: (5, 27), 58: (4, 28), 60: (4, 28), 63: (5, 28)}

    def colour(x, y, a, b):
        if y >= 62 or y >= 57 and x in (9, 14, 19):
            return "G"
        return "J" if x == a + 1 or y <= 53 or y >= 57 and x in (10, 15) else "I"
    _skirt(g, edge, 51, colour)
    for y in range(51, 62):                                  # the apron over her knees
        a, b = {51: (16, 20), 52: (17, 22), 53: (19, 24), 54: (20, 25), 55: (21, 26)}.get(y, (22, min(27, S._span(edge, y)[1] - 1)))
        for x in range(a, b + 1):
            g[y][x] = "1" if x in (a, b) or y == 61 else ("4" if y <= 56 or x <= a + 2 else "3")
    W.draw(g, [(50, 8, "14"), (51, 7, "1441"), (52, 7, "141"), (53, 7, "14")])   # the bow
    W.draw(g, [(61, 28, "ccc"), (62, 27, "cffdc"), (63, 27, "ccccc")])           # a shoe's toe
    if not arms:
        return S._rows(g)
    W.draw(g, [(y + D, x, t) for y, x, t in S.WOMAN_FOREARM_E])
    return S._rows(g)
