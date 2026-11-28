"""Work poses for the character rig (LLM-966): every animation today's rig
plays besides idle and walk (client/scripts/farmer_rig.gd), built from the
standing landmarks with the hands and feet placed and the elbows and knees
solved (two-bone IK).

Each function returns the frames of one animation for one facing as a list
of (Pose, ms). ms 0 = held. The table of which facings each animation has
follows today's rig: reach, smith and milk are east only (west mirrors), doze
is south only.
"""
import math

from poses import frame_base, stand
from rig import CX, FEET

UPPER_ARM, FOREARM = 8.5, 7.5
THIGH, SHIN = 7.6, 7.2


def ik(a, target, l1, l2, bend):
    """The middle joint of a two-bone chain from a to target, bending to the
    side bend (+1 = clockwise from a→target, -1 = the other way)."""
    dx, dy = target[0] - a[0], target[1] - a[1]
    d = min(math.hypot(dx, dy), l1 + l2 - 0.01)
    d = max(d, abs(l1 - l2) + 0.01)
    base = math.atan2(dy, dx)
    cos_a = (l1 * l1 + d * d - l2 * l2) / (2 * l1 * d)
    ang = base + bend * math.acos(max(-1.0, min(1.0, cos_a)))
    return (a[0] + l1 * math.cos(ang), a[1] + l1 * math.sin(ang))


def body(facing, drop=0.0, lean=0.0, bob=0.0):
    """The upper landmarks lowered by drop (crouching, kneeling, sitting)
    and leaned forward by lean (east only), as a joint dict with no limbs
    yet."""
    p = stand(facing, bob, lean=lean)
    j = dict(p.j)
    for k in ("head", "neck", "chest", "pelvis", "sh_l", "sh_r", "hip_l", "hip_r"):
        x, y = j[k]
        j[k] = (x, y + drop)
    return j


def arm(j, s, hand, bend, facing="east"):
    """Place the hand; solve the elbow. In the side view the arm moves in the
    picture plane, so a two-bone solve is right. Front-on (south, north) an
    arm reaching toward or away from the viewer is foreshortened: the elbow
    stays near the line from shoulder to hand, a little out from the body,
    instead of splaying sideways as a flat solve would."""
    j["ha_" + s] = hand
    if facing == "east":
        j["el_" + s] = ik(j["sh_" + s], hand, UPPER_ARM, FOREARM, bend)
        return
    sh = j["sh_" + s]
    out = 1.0 if sh[0] >= CX else -1.0
    j["el_" + s] = ((sh[0] + hand[0]) / 2 + out * 1.8, (sh[1] + hand[1]) / 2)


def leg(j, s, ankle, bend):
    j["an_" + s] = ankle
    j["kn_" + s] = ik(j["hip_" + s], ankle, THIGH, SHIN, bend)


def pose(facing, j, depth=None, extra=None):
    from rig import Pose
    return Pose(facing, j, depth, extra)


def side_sign(facing):
    """x direction of the figure's left side on screen (south: viewer's
    right)."""
    return {"south": 1, "north": -1, "east": 0}[facing]


# --- tools held in both hands ----------------------------------------------------

def chop(facing):
    """Axe: raised over the right shoulder, struck down in front, held at
    the end of the stroke. Frames as today's rig: 180, 80, 80, 300 ms."""
    out = []
    if facing == "east":
        keys = [((CX - 4, FEET - 50), 0.0), ((CX + 8, FEET - 44), 3.0), ((CX + 12, FEET - 30), 4.0), ((CX + 12, FEET - 30), 4.0)]
        for (hand, lean), ms in zip(keys, (180, 80, 80, 300)):
            j = body("east", lean=lean)
            for s in ("l", "r"):
                arm(j, s, (hand[0] + (0.8 if s == "l" else -0.8), hand[1]), -1)
                leg(j, s, (CX + (3 if s == "l" else -3), FEET - 3), 1)
            out.append((pose("east", j, {"uarm_r": -0.5, "farm_r": -0.4, "hand_r": 1.25}), ms))
    else:
        k = side_sign(facing)
        keys = [(-(k) * 9, FEET - 50), (-(k) * 3, FEET - 44), (0, FEET - 30), (0, FEET - 30)]
        for (hx, hy), ms in zip(keys, (180, 80, 80, 300)):
            j = body(facing)
            hx = CX + hx
            for s in ("l", "r"):
                ks = k if s == "l" else -k
                arm(j, s, (hx + ks * 1.2, hy), 1 if ks > 0 else -1, facing)
                leg(j, s, (CX + ks * 5.4, FEET - 3), -1 if ks > 0 else 1)
            near = 1.0 if facing == "south" else -1.0
            raised = hy < FEET - 40
            # Raised, the arms are beside the head and show from behind too;
            # struck down in front, they are toward (south) or away from
            # (north) the viewer.
            d = ({"uarm_l": 2.2, "uarm_r": 2.2, "farm_l": 2.3, "farm_r": 2.3, "hand_l": 2.4, "hand_r": 2.4}
                 if raised else {"farm_l": near, "farm_r": near, "hand_l": near * 1.1, "hand_r": near * 1.1})
            out.append((pose(facing, j, d), ms))
    return out


def scythe(facing):
    """The backhand strike: hands low to the right, swept across, held."""
    out = []
    if facing == "east":
        keys = [(CX - 8, FEET - 30), (CX + 4, FEET - 22), (CX + 12, FEET - 26), (CX + 12, FEET - 26)]
        for hand, ms in zip(keys, (180, 80, 80, 300)):
            j = body("east", drop=2.0, lean=2.5)
            for s in ("l", "r"):
                arm(j, s, (hand[0] + (2 if s == "l" else -2), hand[1] + (0 if s == "l" else -5)), -1)
                leg(j, s, (CX + (4 if s == "l" else -4), FEET - 3), 1)
            out.append((pose("east", j), ms))
    else:
        k = side_sign(facing)
        xs = [-k * 10, -k * 2, k * 8, k * 8]
        for hx, ms in zip(xs, (180, 80, 80, 300)):
            j = body(facing, drop=2.0)
            for s in ("l", "r"):
                ks = k if s == "l" else -k
                arm(j, s, (CX + hx + ks * 2.5, FEET - 28 + (0 if s == "l" else -4)), 1 if ks > 0 else -1, facing)
                leg(j, s, (CX + ks * 5.4, FEET - 3), -1 if ks > 0 else 1)
            out.append((pose(facing, j, {"farm_l": 1.0, "farm_r": 1.0, "hand_l": 1.1, "hand_r": 1.1} if facing == "south" else None), ms))
    return out


def pull(facing):
    """Hands forward on a rope or a plant, then hauled back with a lean."""
    out = []
    if facing == "east":
        for lean, hx, ms in ((3.0, CX + 13, 300), (-2.0, CX + 5, 300)):
            j = body("east", lean=lean, drop=1.0)
            for s in ("l", "r"):
                arm(j, s, (hx + (0.5 if s == "l" else -0.5), FEET - 30), -1)
                leg(j, s, (CX + (5 if s == "l" else -3), FEET - 3), 1)
            out.append((pose("east", j, {"hand_r": 1.25}), ms))
    else:
        k = side_sign(facing)
        for hy, drop, ms in ((FEET - 26, 1.5, 300), (FEET - 30, 0.0, 300)):
            j = body(facing, drop=drop)
            for s in ("l", "r"):
                ks = k if s == "l" else -k
                arm(j, s, (CX + ks * 3.0, hy), 1 if ks > 0 else -1, facing)
                leg(j, s, (CX + ks * 5.0, FEET - 3), -1 if ks > 0 else 1)
            near = 1.0 if facing == "south" else -1.0
            out.append((pose(facing, j, {"farm_l": near, "farm_r": near, "hand_l": near * 1.1, "hand_r": near * 1.1}), ms))
    return out


# --- low poses -------------------------------------------------------------------

def crouch(facing, drop=8.0):
    """Squatting low, hands down in front (pick, kneel)."""
    j = body(facing, drop=drop, lean=3.0 if facing == "east" else 0.0)
    if facing == "east":
        for s in ("l", "r"):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 6.5 + (0.5 if s == "l" else -1.0), hip[1] - 1.5)
            j["an_" + s] = (hip[0] + 1.5 + (0.5 if s == "l" else -1.0), FEET - 3)
            arm(j, s, (CX + 10 + (1 if s == "l" else -1), FEET - 6), -1)
        return pose("east", j, {"thigh_l": 0.9, "shin_l": 0.8, "uarm_l": 1.2, "farm_l": 1.3, "hand_l": 1.4})
    k = side_sign(facing)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        leg(j, s, (CX + ks * 5.5, FEET - 3), -1 if ks > 0 else 1)
        j["kn_" + s] = (CX + ks * 7.5, j["hip_" + s][1] + (3 if facing == "south" else 1))
        arm(j, s, (CX + ks * 3.0, FEET - 8), 1 if ks > 0 else -1, facing)
    near = 1.0 if facing == "south" else -1.0
    return pose(facing, j, {"thigh_l": near * 0.9, "thigh_r": near * 0.9, "shin_l": near * 0.8, "shin_r": near * 0.8,
                            "farm_l": near * 1.2, "farm_r": near * 1.2, "hand_l": near * 1.3, "hand_r": near * 1.3})


def pick(facing):
    """Down to the ground and back up (180 ms crouch, then stand)."""
    from poses import idle
    return [(crouch(facing), 300), (idle(facing), 300)]


def kneel(facing):
    """Held low: drinking from a bucket on a well's rim."""
    return [(crouch(facing, drop=7.0), 0)]


def sit(facing):
    """Sitting on the ground, knees up, hands on the knees."""
    if facing == "east":
        j = body("east", drop=12.0)
        for s in ("l", "r"):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 6.0 + (0.5 if s == "l" else -1.0), hip[1] - 5.0)
            j["an_" + s] = (hip[0] + 10.0 + (0.5 if s == "l" else -1.0), FEET - 3)
            arm(j, s, (j["kn_" + s][0] - 1, j["kn_" + s][1] + 1), -1)
        return [(pose("east", j, {"thigh_l": 0.9, "shin_l": 0.8, "uarm_l": 1.2, "farm_l": 1.3, "hand_l": 1.4}), 0)]
    k = side_sign(facing)
    j = body(facing, drop=12.0)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        hip = j["hip_" + s]
        if facing == "south":
            # Knees up toward the viewer, feet in front of them.
            j["kn_" + s] = (CX + ks * 5.5, hip[1] - 1.0)
            j["an_" + s] = (CX + ks * 4.0, FEET + 3)
        else:
            j["kn_" + s] = (CX + ks * 5.5, hip[1] - 1.0)
            j["an_" + s] = (CX + ks * 5.0, hip[1] + 2.0)
        arm(j, s, (j["kn_" + s][0], j["kn_" + s][1] + 0.5), 1 if ks > 0 else -1, facing)
    near = 1.0 if facing == "south" else -1.0
    return [(pose(facing, j, {"thigh_l": near * 0.9, "thigh_r": near * 0.9, "shin_l": near * 1.0, "shin_r": near * 1.0,
                              "foot_l": near * 1.0, "foot_r": near * 1.0, "hand_l": near * 1.2, "hand_r": near * 1.2}), 0)]


def seat(facing):
    """Sitting on a chair or bench: thighs level, shins down, hands in the lap."""
    if facing == "east":
        j = body("east", drop=7.0)
        for s in ("l", "r"):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 7.4, hip[1])
            j["an_" + s] = (hip[0] + 7.4, FEET - 3)
            arm(j, s, (hip[0] + 5, hip[1] - 1), -1)
        return [(pose("east", j, {"thigh_l": 0.9, "shin_l": 0.8, "uarm_l": 1.2, "farm_l": 1.3, "hand_l": 1.4}), 0)]
    k = side_sign(facing)
    j = body(facing, drop=7.0)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        hip = j["hip_" + s]
        j["kn_" + s] = (CX + ks * 4.6, hip[1] + (3.0 if facing == "south" else 0.5))
        j["an_" + s] = (CX + ks * 4.6, FEET - 3)
        arm(j, s, (CX + ks * 3.0, hip[1] + 1), 1 if ks > 0 else -1, facing)
    near = 1.0 if facing == "south" else -1.0
    return [(pose(facing, j, {"thigh_l": near * 0.9, "thigh_r": near * 0.9, "hand_l": near * 1.2, "hand_r": near * 1.2}), 0)]


# --- one-arm and east-only poses ----------------------------------------------------

def drink(facing):
    """A mug raised to the mouth and lowered (right hand)."""
    out = []
    for up, ms in ((True, 400), (False, 300)):
        j = body(facing)
        h = j["head"]
        if facing == "east":
            target = (h[0] + 6, h[1] + 6) if up else (CX + 7, FEET - 34)
            arm(j, "l", target, -1)
            d = {"uarm_l": 1.2, "farm_l": 1.3, "hand_l": 2.5}
        else:
            k = side_sign(facing)
            target = (CX - k * 2.5, h[1] + 7) if up else (CX - k * 7, FEET - 34)
            arm(j, "r", target, -1 if k > 0 else 1, facing)
            near = 1.0 if facing == "south" else -1.0
            d = {"farm_r": near * 1.2, "hand_r": near * 2.5}
        out.append((pose(facing, j, d), ms))
    return out


def reach(facing="east"):
    """Leaning in, both hands into a bush or low boughs, and back."""
    from poses import idle
    j = body("east", lean=4.0)
    for s in ("l", "r"):
        arm(j, s, (CX + 15 + (1 if s == "l" else -1), FEET - 42 + (0 if s == "l" else -2)), -1)
        leg(j, s, (CX + (4 if s == "l" else -3), FEET - 3), 1)
    return [(pose("east", j, {"hand_r": 1.25}), 500), (idle("east"), 300)]


def smith(facing="east"):
    """Hammer at the anvil: raise, strike, strike, strike, rest."""
    keys = [((CX + 2, FEET - 56), 200), ((CX + 13, FEET - 34), 100), ((CX + 4, FEET - 52), 150),
            ((CX + 13, FEET - 34), 100), ((CX + 10, FEET - 38), 300)]
    out = []
    for hand, ms in keys:
        j = body("east", lean=2.0)
        arm(j, "l", hand, -1)
        arm(j, "r", (CX + 12, FEET - 33), -1)   # the far hand holds the iron on the anvil
        for s in ("l", "r"):
            leg(j, s, (CX + (4 if s == "l" else -3), FEET - 3), 1)
        out.append((pose("east", j, {"hand_r": -1.25}), ms))
    return out


def milk(facing="east"):
    """Kneeling beside the cow, hands working at the udder."""
    out = []
    for dy, ms in ((0.0, 180), (2.0, 180)):
        j = body("east", drop=14.0, lean=2.0)
        for s in ("l", "r"):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 6.0, FEET - 4)
            j["an_" + s] = (hip[0] - 3.0, FEET - 3)
            arm(j, s, (CX + 12 + (1 if s == "l" else -1), FEET - 16 + (dy if s == "l" else 2 - dy)), -1)
        out.append((pose("east", j, {"thigh_l": 0.9, "shin_l": 0.8, "uarm_l": 1.2, "farm_l": 1.3, "hand_l": 1.4}), ms))
    return out


def doze(facing="south"):
    """Asleep standing (shown only as the head on a pillow): eyes shut."""
    j = body("south")
    return [(pose("south", j, None, {"eyes": "shut"}), 0)]


# name: (function, facings) — today's rig's table.
ANIMATIONS = {
    "chop": (chop, ("south", "north", "east")),
    "scythe": (scythe, ("south", "north", "east")),
    "pull": (pull, ("south", "north", "east")),
    "pick": (pick, ("south", "north", "east")),
    "reach": (reach, ("east",)),
    "drink": (drink, ("south", "north", "east")),
    "kneel": (kneel, ("south", "north", "east")),
    "sit": (sit, ("south", "north", "east")),
    "smith": (smith, ("east",)),
    "milk": (milk, ("east",)),
    "seat": (seat, ("south", "north", "east")),
    "doze": (doze, ("south",)),
}
