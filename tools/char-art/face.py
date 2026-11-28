"""Faces for the character rig (LLM-966), placed pixel by pixel on the finished
(shrunk and snapped) body layer, so every face pixel is exactly where it is
put — a shrink blurs and re-snaps small features into blots.

Positions are relative to the head joint rounded to whole art px. Colours
are the body layer's own: the fixed outline black and eye white (never
swapped) and the skin ramp's darkest (recoloured with the skin).
"""
import rig as R

DARK = R.OUTLINE
WHITE = R.EYE_WHITE


def stamp(img, pose, style):
    """Draw the face for pose's facing in one of the styles below."""
    if pose.facing == "north":
        return img
    px = img.load()
    hx, hy = round(pose.j["head"][0]), round(pose.j["head"][1])
    skin_dark = R.darkest("skin")
    skin_shade = R.SLOTS["skin"][1]

    def put(x, y, c):
        if px[x, y][3]:
            px[x, y] = c + (255,)

    if pose.facing == "south":
        eyes = [(hx - 4, hy + 1), (hx + 3, hy + 1)]
        if pose.extra.get("eyes") == "shut":
            # Asleep: a short closed lid under each eye.
            for x, y in eyes:
                put(x - 1, y + 1, skin_dark); put(x, y + 1, skin_dark)
            return img
        if style == "a":
            # A dark pupil two pixels tall with a white beside it, outer side.
            for (x, y), outer in zip(eyes, (-1, 1)):
                put(x, y, DARK); put(x, y + 1, DARK)
                put(x + outer, y, WHITE)
        elif style == "b":
            # Soft: two-pixel eyes in the skin's darkest, no mouth.
            for x, y in eyes:
                put(x, y, skin_dark); put(x, y + 1, skin_dark)
        else:
            # Soft eyes and a faint, short mouth and nose shadow.
            for x, y in eyes:
                put(x, y, skin_dark); put(x, y + 1, skin_dark)
            put(hx, hy + 4, skin_shade)
            put(hx - 1, hy + 7, skin_shade); put(hx, hy + 7, skin_shade)
    else:  # east
        x, y = hx + 5, hy + 1
        if style == "a":
            put(x, y, DARK); put(x, y + 1, DARK); put(x - 1, y, WHITE)
        elif style == "b":
            put(x, y, skin_dark); put(x, y + 1, skin_dark)
        else:
            put(x, y, skin_dark); put(x, y + 1, skin_dark)
            put(x + 2, y + 6, skin_shade)
    return img
