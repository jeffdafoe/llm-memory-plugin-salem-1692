"""LLM-1067: the seated figures (a chair or bench), drawn from the approved
standing ones. The rig's seat pose drops the head and body 8 px and keeps the
feet on the floor, so the head and torso are the approved pixels moved down
DROP; the legs, skirts and arms below are drawn here, pixel by pixel.

Light comes from the upper left: the tops of the thighs (the lap) are lit and
the cloth that drops from the knees is in shade.
"""
import views as V
import walk as W

DROP = 8
SKIRT = set("FGIJ")
LINEN = set("1234")


def _top(grid, last, drop_px=()):
    """Rows 0..last of grid moved down DROP, without the (x, y) drop_px."""
    g = W.blank()
    for y in range(last + 1):
        for x, ch in enumerate(grid[y]):
            if ch != "." and (x, y) not in drop_px:
                g[y + DROP][x] = ch
    return g


def _mirror(segs, swap):
    """The other side's arm: mirrored in place, each string given by swap
    (the far side is in shade, so it is not a plain mirror)."""
    return [(y, 31 - (x + len(s) - 1), swap.get(s, s[::-1])) for y, x, s in segs]


def _rows(g):
    return ["".join(r) for r in g]


# ---- the man -------------------------------------------------------------------

def _man_arm_px(grid, y0, y1):
    return {(x, y) for y in range(y0, y1 + 1) for x in list(range(0, 7)) + list(range(25, 32))}


FOREARM = [   # from the elbow in to the lap
    (38, 1, "1332221"), (39, 2, "1333221"), (40, 3, "1333221"), (41, 4, "1333221"), (42, 5, "1332221"),
    (43, 6, "1332221"), (44, 7, "1332221"), (45, 8, "1444431"),
    (46, 9, "klSSk"), (47, 9, "klSSsk"), (48, 10, "kSSsk"), (49, 11, "kkk"),
]
SHADE_ARM = {"1332221": "1322221", "1333221": "1322221", "1444431": "1333321",
             "klSSk": "kSSsk", "klSSsk": "kSSSsk", "kSSsk": "kSssk"}

LEGS_SOUTH = [
    (47, 7, "qyyyttttqqtttttrrq"), (48, 6, "qyyyytttrqqttyytttrq"), (49, 6, "qyyyytttrqqtyyytttrq"),
    (50, 6, "qyyyytttrqqtyyytttrq"), (51, 6, "qyyytttrrqqyyytttrrq"), (52, 6, "qyyttttrrqqyyttttrrq"),
    (53, 6, "qtttttrrrqqtttttrrrq"), (54, 6, "qrrrjjrrrqqrrrjjrrrq"),
] + [(y, x, s) for x in (7, 17) for y, s in (
    (55, "uzxxxxvu"), (56, "uzxxxxvu"), (57, "uzxxxvvu"), (58, "uzxxxvvu"), (59, "uxxvvvvu"), (60, "cddjjjdc"))] + [
    (61, 6, "cddfffddc"), (62, 6, "cdffddddc"), (63, 6, "ccccccccc"),
    (61, 17, "cddfffddc"), (62, 17, "cdffddddc"), (63, 17, "ccccccccc"),
]


def man_south():
    g = _top(V.MAN_SOUTH, 38, _man_arm_px(V.MAN_SOUTH, 30, 38))
    W.draw(g, LEGS_SOUTH)
    W.draw(g, _mirror(FOREARM, SHADE_ARM))
    W.draw(g, FOREARM)
    return _rows(g)


# From behind, on a bench: the hips rest on the seat, the bench's front edge
# (rows 57-60) is before them, and the heels, tucked back, show underneath.
LEGS_NORTH = [
    (47, 7, "qyytttttrrttttrrrq"), (48, 6, "qyytttttttttttttrrrq"), (49, 6, "qyyttttttrrtttttrrrq"),
    (50, 6, "qyyttttttrrtttttrrrq"), (51, 6, "qyttttttrrrrttttrrrq"), (52, 7, "qrrrrrrqqrrrrrrrq"[:8] + "qqrrrrrrrq"),
    (53, 8, "qqqqqqqqqqqqqqqq"),
] + [(y, x, "uxxvvvu") for x in (8, 17) for y in range(59, 65)] + [
    (y, x, s) for x in (8, 17) for y, s in ((65, "cffffdc"), (66, "cfffddc"), (67, "cffdddc"), (68, "ccccccc"))]


def man_north():
    """On a bench, seen from behind."""
    g = _top(V.MAN_NORTH, 38, _man_arm_px(V.MAN_NORTH, 32, 38))
    g += [["."] * 32 for _ in range(5)]
    W.draw(g, LEGS_NORTH)
    elbow = [(40, 2, "12221"), (41, 3, "111")]          # the forearms are in the lap
    W.draw(g, elbow)
    W.draw(g, _mirror(elbow, {}))
    return _rows(g)


LEGS_EAST = [
    (47, 9, "qyyyyyyyyyyyttrq"), (48, 8, "qyytttttttttttttrq"), (49, 8, "qytttttttttttttrrq"),
    (50, 8, "qtttttttttttttrrrq"), (51, 8, "qrttttttttrrttrrrq"), (52, 9, "qrrrrrrrrrrtttrrq"),
    (53, 10, "qqqqqqqqqrrjrrrq"),
    (54, 18, "uzxxxvvu"), (55, 18, "uzxxxvvu"), (56, 18, "uzxxvvu"), (57, 18, "uzxxvvu"), (58, 18, "uxxvvvu"),
    (59, 18, "uxvvvvu"), (60, 18, "cddddjc"), (61, 17, "cddfffdddcc"), (62, 17, "cdffddddddddc"),
    (63, 17, "ccccccccccccc"),
]
FAR_SHIN = [(y, 15, "uvvv") for y in range(54, 60)] + [(60, 15, "cddd"), (61, 14, "cddd"), (62, 14, "cddd"),
                                                       (63, 14, "cccc")]
ARM_EAST = [(y + DROP, x, s) for y, x, s in W.ARM_HANG[:8]] + [
    (37, 12, "1332221"), (38, 12, "13332221"), (39, 13, "13332221"), (40, 14, "13332221"), (41, 15, "1333221"),
    (42, 16, "1333221"), (43, 17, "144441"), (44, 18, "144441"),
    (45, 19, "klSSk"), (46, 19, "kSSSsk"), (47, 20, "kSSsk"), (48, 21, "kkk"),
]


def man_east(arm=True):
    g = _top(W.TORSO_E, 38)
    W.draw(g, FAR_SHIN)
    W.draw(g, LEGS_EAST)
    if arm:
        W.draw(g, ARM_EAST)
    return _rows(g)


# ---- the woman -----------------------------------------------------------------

def _span(table, y):
    return [v for k, v in sorted(table.items()) if k <= y][-1]


WOMAN_FOREARM = [     # fuller below the elbow, narrow at the wrist, then the hand
    (37, 2, "klSSSSsk"), (38, 2, "klSSSSsk"), (39, 3, "klSSSSsk"), (40, 4, "klSSSSsk"), (41, 5, "klSSSsk"), (42, 7, "klSSsk"),
    (43, 8, "klSSk"), (44, 9, "klSSsk"), (45, 9, "klSSSsk"), (46, 10, "klSSSsk"), (47, 11, "kSSSsk"), (48, 12, "kkkk"),
]


def _arm_px(grid, y0, y1):
    return {(x, y) for y in range(y0, y1 + 1) for x in list(range(0, 8)) + list(range(24, 32))
            if grid[y][x] in W.ARM_CH}


def woman_south():
    g = _top(V.WOMAN_SOUTH, 33, _arm_px(V.WOMAN_SOUTH, 29, 37))
    edge = {42: (8, 23), 43: (7, 24), 44: (6, 25), 46: (5, 26), 49: (4, 27), 58: (4, 27)}
    for y in range(42, 62):
        a, b = _span(edge, y)
        for x in range(a, b + 1):
            if x in (a, b) or y == 61:
                c = "F"
            elif y <= 48:
                c = "I" if x > a + 1 else "J"
            elif y <= 52:                                   # the knees catch the light
                c = "J" if a + 2 <= x <= a + 6 or b - 7 <= x <= b - 4 else "I"
            elif y == 53:
                c = "I"
            elif y == 54 or x >= b - 2 or x in (7, 24) or y == 60:
                c = "G"                                     # the drop from the knees
            else:
                c = "J" if x == a + 1 else "I"
            g[y][x] = c
    for y in range(42, 59):                                 # the apron over the lap
        a, b = (10, 21) if y >= 46 else (11, 20)
        for x in range(a, b + 1):
            if x in (a, b) or y == 58:
                c = "1"
            elif y <= 52:
                c = "4" if x <= 17 else "3"
            elif y <= 54:
                c = "2"
            else:
                c = "2" if x in (13, 18) else ("4" if x < 13 else "3")
            g[y][x] = c
    for y in range(34, 39):                                 # the bodice's point over it
        for x, ch in enumerate(V.WOMAN_SOUTH[y]):
            if ch in "ABCD":
                g[y + DROP][x] = ch
    for y in (62, 63):
        W.put(g, y, 0, V.WOMAN_SOUTH[y])
    W.draw(g, _mirror(WOMAN_FOREARM, SHADE_ARM))
    W.draw(g, WOMAN_FOREARM)
    return _rows(g)


def woman_north():
    """On a bench, seen from behind: her skirt spreads on the seat, and its hem
    and her heels show underneath."""
    g = _top(V.WOMAN_NORTH, 38, _arm_px(V.WOMAN_NORTH, 30, 38))
    g += [["."] * 32 for _ in range(5)]
    edge = {42: (8, 23), 43: (7, 24), 45: (6, 25), 48: (5, 26), 53: (6, 25)}
    for y in range(42, 54):
        a, b = _span(edge, y)
        for x in range(a, b + 1):
            if g[y][x] in LINEN:                            # the bow
                continue
            if x in (a, b) or y == 53:
                c = "F"
            elif x >= b - 2 or x in (11, 20) or y == 52:
                c = "G"
            else:
                c = "J" if x == a + 1 else "I"
            g[y][x] = c
    for y in range(59, 66):                                 # the skirt beyond the bench, in its shade
        for x in range(7, 25):
            g[y][x] = "F" if x in (7, 24) or y == 65 else ("G" if x in (11, 16, 20) or x > 21 or y == 64 else "I")
    for x in (10, 17):
        W.draw(g, [(66, x, "cfffdc"), (67, x, "cffddc"), (68, x, "cccccc")])
    elbow = [(38, 4, "kSsk"), (39, 5, "kk")]
    W.draw(g, elbow)
    W.draw(g, _mirror(elbow, {}))
    return _rows(g)


def woman_east(arm=True):
    src = [r for r in V.WOMAN_EAST]
    for y in range(29, 34):                                 # the bodice behind the forearm
        src[y] = W._inpaint(src[y], {x for x in range(12, 20) if src[y][x] in W.SKIN})
    g = _top(src, 33)
    # The petticoat follows her: over the hips, along the thighs, round the
    # knees, then straight down from them, clear of the seat's legs behind.
    top = {42: (10, 19), 43: (9, 21), 44: (8, 23), 45: (8, 25), 46: (8, 26), 47: (8, 27), 53: (9, 27),
           54: (11, 27), 55: (12, 27), 56: (13, 27)}
    for y in range(42, 62):
        a, b = _span(top, y)
        for x in range(a, b + 1):
            if x in (a, b) or y == 61:
                c = "F"
            elif y <= 46:
                c = "J" if x < 18 else "I"                  # the lap, lit along its top
            elif 51 <= y <= 54 and x <= 15:
                c = "G"                                     # the thighs' underside
            elif y == 60 or (y >= 50 and x in (18, 22)):
                c = "G"                                     # folds dropping from the knees
            elif y >= 50 and x == 17:
                c = "J"
            else:
                c = "I" if x > a + 1 else "J"
            g[y][x] = c
    for y in range(42, 59):                                 # the apron: over the lap and down the front
        a, b = {42: (16, 19), 43: (17, 21), 44: (18, 23), 45: (19, 25), 46: (21, 26), 47: (22, 27)}.get(y, (23, 27))
        for x in range(a, b + 1):
            c = "1" if x in (a, b) or y == 58 else ("4" if y <= 48 or x <= a + 2 else "3")
            g[y][x] = c
    W.draw(g, [(41, 8, "14"), (42, 7, "1441"), (43, 7, "141"), (44, 7, "14")])   # the bow
    W.put(g, 62, 18, "cddffddc")
    W.put(g, 63, 18, "cccccccccc")
    if arm:
        W.draw(g, WOMAN_FOREARM_E)
    return _rows(g)


WOMAN_FOREARM_E = [
    (37, 12, "klSSSsk"), (38, 12, "klSSSSsk"), (39, 13, "klSSSSsk"), (40, 14, "klSSSSsk"), (41, 15, "klSSSSsk"), (42, 17, "klSSsk"),
    (43, 18, "klSSk"), (44, 19, "klSSSk"), (45, 19, "klSSSsk"), (46, 20, "kSSSsk"), (47, 21, "kkkk")]
