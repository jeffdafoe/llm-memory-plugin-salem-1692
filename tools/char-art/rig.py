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
    "skin": [hexrgb(h) for h in ("f8d8b8", "d89878", "885848")],
    "hair": [hexrgb(h) for h in ("f8f0e0", "c8c8b8", "8898a0", "686878", "503850")],
    "c4": [hexrgb(h) for h in ("fab6c1", "d76ea2", "b7437b", "5b2a54")],
    "c3": [hexrgb(h) for h in ("58e0a0", "289860", "205040")],
    "c3b": [hexrgb(h) for h in ("f8a070", "d84848", "942132")],
    "tool_metal": [hexrgb(h) for h in ("ffffff", "dee1ec", "ada2c1", "6f659b", "463f5f")],
    "tool_wood": [hexrgb(h) for h in ("e7a054", "be602b", "722d19")],
}
EYE_WHITE = hexrgb("f8f8f8")

# Three more skin placeholders for the hand-drawn heads (LLM-1067, heads.py):
# a soft shadow between the ramp's middle and dark, a blush, and a skin-coloured
# outline. Each skin ramp in farmer_palettes.gd carries the matching three, so
# they dye with the skin.
SKIN_SHADOW = hexrgb("b4705c")
SKIN_BLUSH = hexrgb("e48c80")
SKIN_LINE = hexrgb("5c3430")
