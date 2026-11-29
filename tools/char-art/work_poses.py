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
        keys = [((CX - 4, FEET - 50), 0.0, 0.0), ((CX + 8, FEET - 44), 3.0, 0.0),
                ((CX + 14, FEET - 26), 5.5, 2.5), ((CX + 12, FEET - 30), 3.5, 1.0)]
        for (hand, lean, dip), ms in zip(keys, (180, 80, 80, 300)):
            j = body("east", lean=lean, drop=dip)
            for s in ("l", "r"):
                arm(j, s, (hand[0] + (0.8 if s == "l" else -0.8), hand[1]), -1)
                leg(j, s, (CX + (3 if s == "l" else -3), FEET - 3), 1)
            out.append((pose("east", j, {"uarm_r": -0.5, "farm_r": -0.4, "hand_r": 1.25}), ms))
    else:
        k = side_sign(facing)
        keys = [(-(k) * 9, FEET - 50, 0.0), (-(k) * 3, FEET - 44, 0.0), (0, FEET - 24, 2.5), (0, FEET - 28, 1.0)]
        for (hx, hy, dip), ms in zip(keys, (180, 80, 80, 300)):
            j = body(facing, drop=dip)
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
        keys = [(-k * 11, -k, 180), (-k * 3, -k * 0.5, 80), (k * 8, k, 80), (k * 9, k, 300)]
        for hx, twist, ms in keys:
            j = body(facing, drop=2.0)
            for name in ("sh_l", "sh_r", "head", "neck", "chest"):
                j[name] = (j[name][0] + twist * 1.2, j[name][1])
            for s in ("l", "r"):
                ks = k if s == "l" else -k
                # The leading hand low on the snath, the other high and wide.
                low = (s == "l") == (hx < 0)
                hand = (CX + hx + (ks * 5.0 if not low else 0), FEET - (21 if low else 36))
                arm(j, s, hand, 1 if ks > 0 else -1, facing)
                leg(j, s, (CX + ks * 5.4, FEET - 3), -1 if ks > 0 else 1)
            out.append((pose(facing, j, {"farm_l": 1.0, "farm_r": 1.0, "hand_l": 1.1, "hand_r": 1.1} if facing == "south" else None), ms))
    return out


def pull(facing):
    """Hands forward on a rope or a plant, then hauled back with a lean."""
    out = []
    if facing == "east":
        for lean, hand, ms in ((3.5, (CX + 15, FEET - 30), 300), (-3.0, (CX + 5, FEET - 33), 300)):
            j = body("east", lean=lean, drop=1.0)
            for s in ("l", "r"):
                arm(j, s, (hand[0] + (0.5 if s == "l" else -0.5), hand[1]), -1)
                leg(j, s, (CX + (5 if s == "l" else -3), FEET - 3), 1)
            out.append((pose("east", j, {"hand_r": 1.25}), ms))
    else:
        k = side_sign(facing)
        # Reach: hands together far out in front, low; haul: hands drawn in to
        # the chest, elbows out to the sides, body up and back.
        for hx, hy, drop, ms in ((1.5, FEET - 22, 2.0, 300), (5.5, FEET - 34, -1.0, 300)):
            j = body(facing, drop=drop)
            for s in ("l", "r"):
                ks = k if s == "l" else -k
                arm(j, s, (CX + ks * hx, hy), 1 if ks > 0 else -1, facing)
                if hy < FEET - 30:
                    sh = j["sh_" + s]
                    j["el_" + s] = (sh[0] + ks * 3.5, sh[1] + 5.0)
                leg(j, s, (CX + ks * 5.0, FEET - 3), -1 if ks > 0 else 1)
            near = 1.0 if facing == "south" else -1.0
            out.append((pose(facing, j, {"farm_l": near, "farm_r": near, "hand_l": near * 1.1, "hand_r": near * 1.1}), ms))
    return out


# --- low poses -------------------------------------------------------------------
#
# Standing, the hips are at FEET - 17. Low poses drop the whole upper body and
# place the knees and feet explicitly: a two-bone solve folds a leg the right
# way only when the knee's place is known, and in these poses it is the knee
# that carries the silhouette.

NEAR_LOW = {"thigh_l": 0.9, "shin_l": 0.8, "foot_l": 0.8, "uarm_l": 1.2, "farm_l": 1.3, "hand_l": 1.5}


def kneel_legs_east(j):
    """One knee down: the far knee on the ground with its shin lying back
    along it; the near foot planted forward, its shin upright and thigh
    level, so the near knee stands in front of the far shin."""
    hip = j["hip_l"]
    j["kn_l"], j["an_l"] = (hip[0] + 7.5, FEET - 10.5), (hip[0] + 7.8, FEET - 3)
    hr = j["hip_r"]
    j["kn_r"], j["an_r"] = (hr[0] + 1.5, FEET - 2.5), (hr[0] - 6.0, FEET - 2.5)


def crouch(facing, drop=8.0):
    """Squatting low with both hands down in front (south/north pick)."""
    j = body(facing, drop=drop)
    k = side_sign(facing)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        j["kn_" + s] = (CX + ks * 7.5, j["hip_" + s][1] + (3 if facing == "south" else 1))
        j["an_" + s] = (CX + ks * 5.5, FEET - 3)
        arm(j, s, (CX + ks * 3.0, FEET - 6), 1 if ks > 0 else -1, facing)
    near = 1.0 if facing == "south" else -1.0
    return pose(facing, j, {"thigh_l": near * 0.9, "thigh_r": near * 0.9, "shin_l": near * 0.8, "shin_r": near * 0.8,
                            "farm_l": near * 1.2, "farm_r": near * 1.2, "hand_l": near * 1.3, "hand_r": near * 1.3})


def pick(facing):
    """Down to the ground and back up. Side view: the near foot planted
    ahead, the far leg folded under, the near hand on the ground beside the
    planted foot; on the way up the body still leans and the hand is lifting."""
    if facing != "east":
        from poses import idle
        rise = body(facing, drop=2.0)
        k = side_sign(facing)
        for s in ("l", "r"):
            ks = k if s == "l" else -k
            leg(rise, s, (CX + ks * 5.0, FEET - 3), -1 if ks > 0 else 1)
            arm(rise, s, (CX + ks * 6.0, FEET - 22), 1 if ks > 0 else -1, facing)
        return [(crouch(facing), 300), (pose(facing, rise), 300)]
    j = body("east", drop=9.0, lean=4.0)
    hip = j["hip_l"]
    j["kn_l"], j["an_l"] = (hip[0] + 7.0, hip[1] - 2.0), (hip[0] + 7.5, FEET - 3)
    hr = j["hip_r"]
    j["kn_r"], j["an_r"] = (hr[0] + 3.0, FEET - 3.0), (hr[0] - 4.5, FEET - 3)
    arm(j, "l", (hip[0] + 11.5, FEET - 3.5), -1)
    arm(j, "r", (hip[0] + 9.0, FEET - 9.0), -1)
    down = pose("east", j, NEAR_LOW)
    u = body("east", drop=3.0, lean=3.0)
    for s in ("l", "r"):
        leg(u, s, (CX + (5 if s == "l" else -3), FEET - 3), 1)
        arm(u, s, (CX + 10 + (1 if s == "l" else -1), FEET - 18), -1)
    return [(down, 300), (pose("east", u, {"hand_r": 1.25}), 300)]


def kneel(facing):
    """Held low on one knee, hands together over a bucket on a well's rim."""
    if facing == "east":
        j = body("east", drop=8.0, lean=4.0)
        for s, back in (("l", 0.0), ("r", -2.0)):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 3.0 + back, FEET - 2.5)
            j["an_" + s] = (hip[0] - 5.0 + back, FEET - 2.0)
        for s in ("l", "r"):
            arm(j, s, (CX + 12 + (1 if s == "l" else -1), FEET - 24), -1)
        return [(pose("east", j, dict(NEAR_LOW, hand_r=1.45)), 0)]
    k = side_sign(facing)
    j = body(facing, drop=10.0)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        # A wide base, as the old rig's kneel: knees well out past the hips
        # and on the ground, the feet tucked in under and behind them.
        j["kn_" + s] = (CX + ks * 9.5, FEET - 3.0)
        j["an_" + s] = (CX + ks * 6.0, FEET + (1.5 if facing == "north" else -1.0))
        if facing == "south":
            arm(j, s, (CX + ks * 1.6, FEET - 25), 1 if ks > 0 else -1, facing)
        else:
            # From behind, the arms reach forward round the rim, out past
            # the body on each side.
            arm(j, s, (CX + ks * 10.5, FEET - 25), 1 if ks > 0 else -1, facing)
    if facing == "south":
        # The head bowed to the cupped hands, drinking: the forearms raised
        # across the chest are nearer than the neck and cut it, so a head at
        # standing height would float clear of the body.
        for k_ in ("head", "neck"):
            j[k_] = (j[k_][0], j[k_][1] + 3.0)
        d = {"thigh_l": 0.5, "thigh_r": 0.5, "farm_l": 1.2, "farm_r": 1.2, "hand_l": 1.3, "hand_r": 1.3}
    else:
        d = {"thigh_l": -0.5, "thigh_r": -0.5, "uarm_l": 0.3, "uarm_r": 0.3, "farm_l": 0.4, "farm_r": 0.4,
             "hand_l": 0.5, "hand_r": 0.5}
    return [(pose(facing, j, d), 0)]


def sit(facing):
    """Sitting on the ground: hips on it, both knees bent up, feet out in
    front, hands resting on the knees."""
    j = body(facing, drop=13.0)
    if facing == "east":
        for s, back in (("l", 0.0), ("r", -2.0)):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 7.0 + back, hip[1] - 6.0)
            j["an_" + s] = (hip[0] + 13.5 + back, FEET - 3)
            arm(j, s, (j["kn_" + s][0] + 1.0, j["kn_" + s][1] - 2.5), -1)
        return [(pose("east", j, NEAR_LOW), 0)]
    k = side_sign(facing)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        hip = j["hip_" + s]
        if facing == "south":
            # Knees up toward the viewer, in front of the lap; the shins run
            # down toward us to the feet.
            j["kn_" + s] = (CX + ks * 8.5, hip[1] - 0.5)
            j["an_" + s] = (CX + ks * 7.5, FEET + 2.5)
            arm(j, s, (CX + ks * 4.5, hip[1] - 1.5), 1 if ks > 0 else -1, facing)
        else:
            j["kn_" + s] = (CX + ks * 10.5, hip[1] - 3.0)
            j["an_" + s] = (CX + ks * 9.0, hip[1] - 1.0)
            arm(j, s, (CX + ks * 9.0, hip[1] - 2.0), 1 if ks > 0 else -1, facing)
    if facing == "south":
        d = {"thigh_l": 1.0, "thigh_r": 1.0, "shin_l": 1.1, "shin_r": 1.1, "foot_l": 1.1, "foot_r": 1.1,
             "uarm_l": 1.2, "uarm_r": 1.2, "farm_l": 1.3, "farm_r": 1.3, "hand_l": 1.5, "hand_r": 1.5}
    else:
        d = {"thigh_l": -0.2, "thigh_r": -0.2, "shin_l": -0.3, "shin_r": -0.3, "foot_l": -0.3, "foot_r": -0.3}
    return [(pose(facing, j, d), 0)]


def seat(facing):
    """Sitting on a chair or bench: hips back and down on the seat, knees
    bent sharply forward, feet planted under the knees, hands in the lap."""
    j = body(facing, drop=8.0)
    if facing == "east":
        for k_ in ("pelvis", "hip_l", "hip_r"):
            j[k_] = (j[k_][0] - 2.0, j[k_][1])
        for s, back in (("l", 0.0), ("r", -1.5)):
            hip = j["hip_" + s]
            j["kn_" + s] = (hip[0] + 8.0 + back, hip[1] + 0.5)
            j["an_" + s] = (hip[0] + 7.0 + back, FEET - 3)
            arm(j, s, (hip[0] + 5.5, hip[1] - 2.0), -1)
        return [(pose("east", j, NEAR_LOW), 0)]
    k = side_sign(facing)
    for s in ("l", "r"):
        ks = k if s == "l" else -k
        hip = j["hip_" + s]
        j["kn_" + s] = (CX + ks * 7.0, hip[1] + (4.5 if facing == "south" else 0.5))
        j["an_" + s] = (CX + ks * 6.5, FEET - (1.0 if facing == "south" else 3.0))
        arm(j, s, (CX + ks * 2.5, hip[1] + (1.0 if facing == "south" else -1.0)), 1 if ks > 0 else -1, facing)
    near = 1.0 if facing == "south" else -1.0
    return [(pose(facing, j, {"thigh_l": near * 0.9, "thigh_r": near * 0.9, "shin_l": near * 0.7, "shin_r": near * 0.7,
                              "hand_l": near * 1.2, "hand_r": near * 1.2}), 0)]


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
    keys = [((CX - 6, FEET - 49), 200, 0.0, 0.0), ((CX + 15, FEET - 27), 100, 2.5, 4.5),
            ((CX - 4, FEET - 48), 150, 0.0, 0.5), ((CX + 15, FEET - 27), 100, 2.5, 4.5),
            ((CX + 10, FEET - 33), 300, 0.5, 2.0)]
    out = []
    for hand, ms, dip, lean in keys:
        j = body("east", drop=dip, lean=lean)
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
        j = body("east", drop=7.0, lean=3.5)
        kneel_legs_east(j)
        for s in ("l", "r"):
            arm(j, s, (CX + 14 + (1 if s == "l" else -1), FEET - 15 + (dy if s == "l" else 2 - dy)), -1)
        out.append((pose("east", j, dict(NEAR_LOW, hand_r=1.45)), ms))
    return out


def doze(facing="south"):
    """Asleep standing (shown only as the head on a pillow): eyes shut."""
    j = body("south")
    return [(pose("south", j, None, {"eyes": "shut"}), 0)]


def with_tool(fn, kind, behind_north=False, blade=None):
    """Wrap an animation so each of its frames holds kind; the raised axe
    from behind is under the character."""
    def wrapped(facing):
        frames = fn(facing)
        for i, (p, ms) in enumerate(frames):
            p.extra["tool"] = kind
            if behind_north and facing == "north":
                p.extra["tool_behind"] = True
            if blade is not None:
                p.extra["blade"] = blade(facing, i)
        return frames
    return wrapped


def scythe_blade(facing, i):
    # The blade trails the sweep: it points back the way the hands came.
    k = side_sign(facing)
    if facing == "east":
        return 1.0
    return -k if i < 2 else k


chop = with_tool(chop, "axe", behind_north=True)
smith = with_tool(smith, "hammer")
scythe = with_tool(scythe, "scythe", blade=scythe_blade)
drink = with_tool(drink, "mug", behind_north=True)   # from behind, the mug is at the face, out of sight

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
