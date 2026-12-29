"""LLM-1622: Moses's corn. A clump of it stands on a cell, higher than a deer, and it is one
of the sheaves that the player looks after. When somebody has eaten it, only stubs are
left. And the cob that an animal drops when it goes home: the money of the game.
The ground on row 63, the middle on column 20.
"""
import math

from cow import egg, mix
from field import _fill, _stroke
from work import _edge

MID = 20
# outline, dark, middle, light, highlight: late in the summer, green going to gold
LEAF = ("1e2c10", "4a6420", "6c8a2c", "92ac3c", "bccc58")
DRY = ("3a2c10", "8a7228", "b09a3c", "d0ba58", "e8d684")
HUSK = ("5a5a1c", "98a040", "bcc45c", "dce088")
GRAIN = ("7a4a08", "d8961c", "f4c030", "fce070")
TASSEL = ("5a3c14", "a87c34", "d4aa58")


def _leaf(f, x, y, way, long, droop, tones, sway=0.0, rise=7):
    """It goes up out of the stalk and hangs over. way: -1 left, 1 right."""
    pts = []
    for i in range(9):
        t = i / 8
        px = x + way * long * t + sway * t * t * 2
        py = y - rise * math.sin(min(1, t * 1.6) * math.pi / 2) + droop * t * t * t
        pts.append((px, py, 1.8 * math.sin(math.pi * min(1, 0.3 + t * 0.7)) + 0.3))
    m = _stroke(pts)
    for a, b in m:
        if _edge(m, (a, b)):
            f[(a, b)] = tones[0]
        else:
            f[(a, b)] = tones[4] if not _edge(m, (a, b + 1)) and (a + b) % 5 == 0 else tones[3] if way < 0 else tones[2]


def _stalk(f, x, top, sway, tones, leaves, cob=None, tassel=True):
    """One plant. leaves: (height over the ground, way, long, droop). cob: (height, way)."""
    def at(h):
        return x + sway * (h / 50) ** 2 * 2.4, 63 - h
    pts = [(*at(h), 1.5 if h < 30 else 1.1) for h in range(0, top + 1, 4)]
    if tassel:
        tx, ty = at(top)
        for dx, dy in ((-5, -5), (-3, -8), (0, -9), (3, -8), (5, -4)):
            for i in range(9):
                q = (round(tx + dx * i / 8 + sway * 0.4 * i / 8), round(ty + dy * i / 8))
                f[q] = TASSEL[2] if i % 3 else TASSEL[1]
                f.setdefault((q[0] + 1, q[1]), TASSEL[0])
    m = {q for q in _stroke(pts) if q[1] < 64}
    for a, b in m:
        f[(a, b)] = tones[0] if _edge(m, (a, b)) and b < 63 else tones[1] if b % 9 == 0 else tones[2]
    for h, way, long, droop in leaves:
        px, py = at(h)
        _leaf(f, px, py, way, long * 1.45, droop * 1.35, tones, sway * h / 50)
    if cob:
        h, way = cob
        px, py = at(h)
        px += way * 3.4
        ear = _stroke([(px, py, 2.6), (px + way * 1.6, py - 7, 2.2), (px + way * 2, py - 10, 1)])
        _fill(f, ear, GRAIN[1:], GRAIN[0])
        for a, b in ear:
            if not _edge(ear, (a, b)):
                f[(a, b)] = GRAIN[3] if (a + b) % 3 == 0 else GRAIN[2]
        husk = {q for q in ear if q[1] > py - 4 + (q[0] % 3)} | egg(px, py + 1.5, 2.8, 2.4)
        _fill(f, husk, HUSK[1:], HUSK[0])
        for i in range(4):                                   # its silk
            f[(round(px + way * 2 + (i % 2) * way), round(py - 11 - i // 2))] = TASSEL[1]


PLANTS = (
    ((9, 48, ((12, -1, 9, 12), (20, 1, 8, 11), (30, -1, 9, 13), (40, 1, 7, 10)), (24, -1), 0),
     (31, 46, ((10, 1, 9, 11), (18, -1, 8, 11), (29, 1, 9, 13), (38, -1, 7, 11)), (22, 1), 1),
     (20, 52, ((14, 1, 9, 12), (22, -1, 10, 13), (34, 1, 10, 14), (43, -1, 8, 11)), (27, 1), 0)),
    ((8, 45, ((9, 1, 9, 12), (19, -1, 9, 12), (28, 1, 9, 12), (37, -1, 8, 11)), (21, -1), 1),
     (30, 50, ((13, -1, 9, 12), (22, 1, 9, 12), (33, -1, 9, 13), (42, 1, 7, 10)), (26, 1), 0),
     (19, 49, ((11, -1, 9, 12), (20, 1, 10, 13), (31, -1, 10, 14), (40, 1, 8, 11)), (24, -1), 0)),
)


def tall(kind=0, sway=0.0):
    f = {}
    for i, (x, top, leaves, cob, dry) in enumerate(PLANTS[kind]):
        tones = tuple(mix(a, b, 0.55 if dry else 0.12) for a, b in zip(LEAF, DRY))
        if i < 2:                                            # the two behind are darker
            tones = tuple(mix(t, LEAF[0], 0.16) for t in tones)
        _stalk(f, x, top, sway * (1.0 if i != 1 else 0.8), tones, leaves, cob)
    return f


def rustle(kind=0):
    """The wind goes through it."""
    return [(tall(kind, s), 260) for s in (0.0, 0.7, 1.2, 0.8, 0.0, -0.5)]


def shake(kind=0):
    """Somebody is in there."""
    return [(tall(kind, s), 70) for s in (0.0, 2.6, 0.6, -2.4, -0.4, 2.0)]


def _core(f, x, y, way=1):
    """What is left of a cob."""
    m = _stroke([(x, y, 1.6), (x + way * 7, y - 1, 1.4)])
    _fill(f, m, ("c8b080", "e4d2a4", "f2e6c4"), "6a5230")
    for i in range(1, 7, 2):
        f[(round(x + way * i), round(y - i / 7))] = "b89a64"
    f[(round(x + way * 4), y - 2)] = GRAIN[2]                # one grain, overlooked


def eaten(kind=0):
    """Stubs, a plant that was only trodden on, and what they did not want."""
    f = {}
    tones = tuple(mix(a, b, 0.6) for a, b in zip(LEAF, DRY))
    for x, top, lean in ((9, 9, -1), (31, 7, 1), (20, 12, 0)) if kind == 0 else ((8, 7, 0), (30, 11, 1), (19, 8, -1)):
        m = {q for q in _stroke([(x, 63, 1.5), (x + lean, 63 - top, 1.5)]) if q[1] < 64}
        for q in m:
            f[q] = tones[0] if _edge(m, q) and q[1] < 63 else tones[2]
        f[(x + lean, 62 - top)] = f[(x + lean + 1, 63 - top)] = tones[4]      # bitten off, not cut
        if x != 20 and x != 19:
            _leaf(f, x, 61, -1 if x < 20 else 1, 8, 4, tones, rise=3)
    if kind == 0:
        fallen = _stroke([(24, 58, 1.4), (34, 60, 1.2), (39, 61, 0.8)])
    else:
        fallen = _stroke([(14, 59, 1.4), (6, 60, 1.2), (1, 62, 0.8)])
    for q in fallen:
        f[q] = tones[0] if _edge(fallen, q) else tones[3]
    _core(f, 12 if kind == 0 else 23, 61)
    return {q: c for q, c in f.items() if q[1] < 64}


def cob(turn=0):
    """turn 0 to 3: it falls, and turns over."""
    f = {}
    a = math.pi / 4 + turn * math.pi / 2
    dx, dy = math.cos(a), -math.sin(a)
    x, y = MID, 56
    ear = _stroke([(x - dx * 2, y - dy * 2, 3), (x + dx * 3, y + dy * 3, 2.7), (x + dx * 6, y + dy * 6, 1.2)])
    _fill(f, ear, GRAIN[1:], GRAIN[0])
    for q in ear:
        if not _edge(ear, q):
            f[q] = GRAIN[3] if (q[0] + q[1]) % 3 == 0 else GRAIN[2] if (q[0] - q[1]) % 3 else GRAIN[1]
    for s in (-1, 1):                                        # the husk, folded back
        h = _stroke([(x - dx * 3, y - dy * 3, 2), (x - dx * 5 + s * dy * 3.4, y - dy * 5 - s * dx * 3.4, 0.9)])
        _fill(f, h, HUSK[1:], HUSK[0])
    return f


def cob_falls():
    return [(cob(i), 90) for i in range(4)]
