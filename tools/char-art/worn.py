"""LLM-1067: the hand-drawn hair, hats and outer wear (target/wear.py) as rig
layers: every target character becomes its slot's placeholder colour, so the
dye system recolours them.
"""
import os
import sys

import heads as HD
import rig as R

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "target"))
import wear as X  # noqa: E402
import work as K  # noqa: E402

C3, C4, METAL = R.SLOTS["c3"], R.SLOTS["c4"], R.SLOTS["tool_metal"]
BRASS = R.hexrgb("d8b45a")


def ramp(name, colours):
    """{character: colour} for a work.RAMPS ramp: outline, light, middle, dark."""
    return dict(zip(K.RAMPS[name], colours))


C3_RAMP = (R.OUTLINE, C3[0], C3[1], C3[2])
C4_RAMP = (C4[3], C4[0], C4[1], C4[2])
WOOL = {**ramp("wool", C3_RAMP), "g": BRASS}


def _hat(kind):
    felt, band = X.HATS[kind][:2]
    # The band's characters differ from the felt's, so each takes its own slot.
    return {**ramp(band, C3_RAMP), **ramp(felt, C4_RAMP)}


LAYERS = {
    "hair_shorn": (X.shorn, HD.HAIR_MAP), "hair_balding": (X.balding, HD.HAIR_MAP),
    "beard": (X.beard, HD.HAIR_MAP), "beard_short": (X.beard_short, HD.HAIR_MAP),
    "hair_bushy": (X.bushy, HD.HAIR_MAP), "hair_bound": (X.bound, HD.HAIR_MAP), "hair_bob": (X.bob, HD.HAIR_MAP),
    "hair_bob_fringe": (X.bob_fringe, HD.HAIR_MAP), "hair_long": (X.long, HD.HAIR_MAP),
    "hat_felt": (X.hat_felt, _hat("felt")), "hat_soft": (X.hat_soft, _hat("soft")), "hat_low": (X.hat_low, _hat("low")),
    "hat_straw": (X.hat_straw, _hat("straw")), "spectacles": (X.spectacles, {"N": METAL[3]}),
    "neckerchief": (X.neckerchief, ramp("ribbon", C4_RAMP)), "cape": (X.cape, WOOL), "cloak": (X.cloak, WOOL),
}


