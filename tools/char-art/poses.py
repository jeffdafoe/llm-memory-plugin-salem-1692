"""Poses for the character rig (LLM-966): joint positions per frame and facing.

Proportions: about 60 art px from crown to feet (64 with the shoes and outline),
the head about a third of the height, as the prototype Jeff and designer
judged at game zoom. The figure stands on FEET, centred on CX.
"""
import math

from rig import CX, FEET, Pose


def frame_base(bob=0.0):
    """The vertical landmarks of a standing figure, raised by bob (negative =
    up)."""
    top = FEET - 60 + bob
    return {
        "top": top,
        "head_y": top + 10,
        "neck_y": top + 19,
        "chest_y": top + 23,
        "pelvis_y": top + 40,
        "hip_y": top + 43,
    }


def stand(facing, bob=0.0, arms=None, legs=None, depth=None, lean=0.0):
    """A pose built from the standing landmarks. arms/legs: per side, a dict
    of joint overrides; lean: the upper body's shift forward (east) in art px."""
    b = frame_base(bob)
    j = {}
    if facing == "east":
        j["head"] = (CX + 1.2 + lean, b["head_y"])
        j["neck"] = (CX + 0.5 + lean * 0.8, b["neck_y"])
        j["chest"] = (CX + lean * 0.6, b["chest_y"])
        j["pelvis"] = (CX - 0.5, b["pelvis_y"])
        for s in ("l", "r"):
            j["sh_" + s] = (CX + 0.5 + lean * 0.6, b["chest_y"] + 2.5)
            j["el_" + s] = (CX + 0.5 + lean * 0.6, b["chest_y"] + 11)
            j["ha_" + s] = (CX + 1.2 + lean * 0.6, b["chest_y"] + 18.5)
            j["hip_" + s] = (CX - 0.5, b["hip_y"])
            j["kn_" + s] = (CX - 0.5, b["hip_y"] + 7.6)
            j["an_" + s] = (CX - 0.5, FEET - 3)
    else:
        # Facing south the figure's right side is on the viewer's left.
        sign = {"r": -1, "l": 1} if facing == "south" else {"r": 1, "l": -1}
        j["head"] = (CX, b["head_y"])
        j["neck"] = (CX, b["neck_y"])
        j["chest"] = (CX, b["chest_y"])
        j["pelvis"] = (CX, b["pelvis_y"])
        for s in ("l", "r"):
            k = sign[s]
            j["sh_" + s] = (CX + k * 10.0, b["chest_y"] + 2)
            j["el_" + s] = (CX + k * 11.8, b["chest_y"] + 10)
            j["ha_" + s] = (CX + k * 12.2, b["chest_y"] + 18)
            j["hip_" + s] = (CX + k * 4.2, b["hip_y"])
            j["kn_" + s] = (CX + k * 4.4, (b["hip_y"] + FEET - 3) / 2 - 0.5)
            j["an_" + s] = (CX + k * 4.6, FEET - 3)
    for s, over in (arms or {}).items():
        j.update({k + "_" + s: v for k, v in over.items()})
    for s, over in (legs or {}).items():
        j.update({k + "_" + s: v for k, v in over.items()})
    return Pose(facing, j, depth)


def idle(facing):
    return stand(facing)


def walk(facing, f):
    """Walk frame f of 6. Frames 0 and 3 are contact poses (feet furthest
    apart, body lowest); the swinging leg bends and clears the ground between
    them; the arms swing opposite the legs."""
    p = 2 * math.pi * f / 6
    bob = -1.6 * abs(math.sin(p))
    b = frame_base(bob)
    arms, legs = {}, {}
    if facing == "east":
        hip = (CX - 0.5, b["hip_y"])
        for s, off in (("l", 0.0), ("r", math.pi)):
            q = p + off
            swing = max(0.0, -math.sin(q))
            a = 0.72 * math.cos(q) + 0.35 * swing
            kn = (hip[0] + 7.6 * math.sin(a), hip[1] + 7.6 * math.cos(a))
            a2 = a - 1.6 * swing
            an = (kn[0] + 7.2 * math.sin(a2), kn[1] + 7.2 * math.cos(a2))
            legs[s] = {"hip": hip, "kn": kn, "an": an}
            # The arm on the same side swings against its leg.
            aa = -0.75 * math.cos(q)
            sh = (CX + 0.5, b["chest_y"] + 2.5)
            el = (sh[0] + 8.5 * math.sin(aa), sh[1] + 8.5 * math.cos(aa))
            ha = (el[0] + 7.5 * math.sin(aa + 0.25), el[1] + 7.5 * math.cos(aa + 0.25))
            arms[s] = {"sh": sh, "el": el, "ha": ha}
    else:
        sign = {"r": -1, "l": 1} if facing == "south" else {"r": 1, "l": -1}
        for s, off in (("r", 0.0), ("l", math.pi)):
            k = sign[s]
            q = p + off
            reach = 2.4 * math.cos(q) * (1 if facing == "south" else -1)
            lift = 3.6 * max(0.0, -math.sin(q))
            hip = (CX + k * 4.2, b["hip_y"])
            an = (CX + k * (4.6 - 0.2 * lift), FEET - 3 + reach - lift)
            kn = ((hip[0] + an[0]) / 2, (hip[1] + an[1]) / 2 - 0.5 + 0.3 * lift)
            legs[s] = {"hip": hip, "kn": kn, "an": an}
            swing = math.cos(q + math.pi)
            sh = (CX + k * 10.0, b["chest_y"] + 2)
            el = (CX + k * (11.8 - 0.6 * max(0.0, swing)), b["chest_y"] + 10 - swing * 1.2)
            ha = (CX + k * (12.2 - 1.6 * max(0.0, swing)), b["chest_y"] + 18 - swing * 3.8)
            arms[s] = {"sh": sh, "el": el, "ha": ha}
    return stand(facing, bob, arms, legs)
