"""LLM-1622: the zigzag fence of split rails, as settlers laid it: each rail lies crosswise on
the ends of the next ones, with no post and no nail. It shows its rails whichever way it
runs, which the fence of posts and rails does not: straight up and down that one is a pole.

A cell is 32 x 32. For all sixteen joins: 1 for a neighbor in the north, 2 east, 4 south,
8 west. Given with the ground on row 63 and the cell's left edge at 0; the upper edge of
the cell is row 38.
"""
import math

from field import _stroke

# outline, dark, middle, light, highlight; the pale wood where a rail was split off
WOOD = ("2a1c10", "5a4026", "7d5c38", "a07c4e", "c09c68")
CUT = "d8bc88"
SNOW = "f8fbfd"
COURSES = 4                    # rails on top of each other
OVER = 2.4                     # px that they stick out where they cross
CX, CY = 16, 58                # the middle of the cell, on the ground


def _rail(f, a, b, tone, snow, wood=WOOD):
    m = _stroke([(*a, 1.35), (*b, 1.35)])
    for x, y in m:
        if (x, y + 1) not in m:
            f[(x, y)] = wood[0]
        elif (x, y - 1) not in m:
            f[(x, y)] = SNOW if snow else wood[4]
        else:
            f[(x, y)] = wood[3 - (tone + (x + y) // 7) % 2]
    for x, y in (a, b):
        f[(round(x), round(y))] = CUT


def rail_fence(ways, snow=False):
    n, e, s, w = (ways >> k & 1 for k in range(4))
    legs = []                                                # each from joint to joint, on the ground
    if n:                                                    # up and down it turns more often, or one would see only edges
        legs += [((CX + 7, CY - 24), (CX - 7, CY - 12)), ((CX - 7, CY - 12), (CX + 4, CY))]
    if s:
        legs += [((CX + 4, CY), (CX + 7, CY + 8))]
    if w:
        legs += [((-3, CY + 3), (CX + 1, CY - 2))]
    if e:
        legs += [((CX - 1, CY - 2), (35, CY + 3))]
    if not ways:                                             # two that lie across each other
        legs += [((5, CY + 3), (27, CY - 2)), ((5, CY - 2), (27, CY + 3))]
    return _lay(legs, snow)


def corner_rails(toward, snow=False):
    """From the middle of a cell to one of its corners: "ne", "se", "sw" or "nw". The fence that
    touches it there brings the other half, and the two bend to different sides."""
    east, south = 1 if toward[1] == "e" else -1, toward[0] == "s"
    bend = (CX + 11 * east, CY + 2) if south else (CX + 5 * east, CY - 13)
    return _lay([((CX, CY - 2), bend), (bend, (CX + 16 * east, CY + (16 if south else -16)))], snow)


def _lay(legs, snow):
    legs.sort(key=lambda leg: leg[0][1] + leg[1][1])
    f = {}
    for k in range(COURSES):                                 # course by course, or nothing lies on anything
        for i, (a, b) in enumerate(legs):
            up = k * 4 + i % 2 * 2
            dx, dy = b[0] - a[0], b[1] - a[1]
            far = math.hypot(dx, dy)
            ox, oy = dx / far * OVER, dy / far * OVER
            _rail(f, (a[0] - ox, a[1] - oy - up), (b[0] + ox, b[1] + oy - up), i + k, snow and k == COURSES - 1)
    return f
