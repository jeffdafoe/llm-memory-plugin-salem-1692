"""What every layer of a villager is drawn to (LLM-966): the 128 px cell, where the
feet stand in it, and the placeholder colours the client's dye system recolours
(client/scripts/farmer_palettes.gd BASE).
"""


CELL = 128            # art px per frame (density 2)
CX = 64.0             # body centre line
FEET = 88.0           # ground line, art px
OUTLINE = (0x18, 0x18, 0x18)


def hexrgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))


# Placeholder ramps, light to dark (farmer_palettes.gd BASE).
SLOTS = {
    "skin": [hexrgb(h) for h in ("f8d8b9", "d89879", "885849")],
    "hair": [hexrgb(h) for h in ("f8f0e1", "c8c8b9", "8898a1", "686879", "503851")],
    "c4": [hexrgb(h) for h in ("fab6c2", "d76ea3", "b7437c", "5b2a55")],
    "c3": [hexrgb(h) for h in ("58e0a1", "289861", "205041")],
    "c3b": [hexrgb(h) for h in ("f8a071", "d84849", "942133")],
    "tool_metal": [hexrgb(h) for h in ("ffffff", "dee1ed", "ada2c2", "6f659c", "463f60")],
    "tool_wood": [hexrgb(h) for h in ("e7a055", "be602c", "722d1a")],
}
EYE_WHITE = hexrgb("f8f8f8")

# Three more skin placeholders for the hand-drawn heads (LLM-1067, heads.py):
# a soft shadow between the ramp's middle and dark, a blush, and a skin-coloured
# outline. Each skin ramp in farmer_palettes.gd carries the matching three, so
# they dye with the skin.
SKIN_SHADOW = hexrgb("b4705c")
SKIN_BLUSH = hexrgb("e48c80")
SKIN_LINE = hexrgb("5c3430")
