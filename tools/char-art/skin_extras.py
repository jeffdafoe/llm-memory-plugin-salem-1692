"""Give every skin ramp in client/scripts/farmer_palettes.gd the three extra
colours the hand-drawn heads use (LLM-1067; rig.SKIN_SHADOW, SKIN_BLUSH,
SKIN_LINE), derived from the ramp's own light, middle and dark, and add the
three placeholders to BASE["skin"]. Running it again changes nothing.

    python tools/char-art/skin_extras.py
"""
import os
import re

import rig as R

HERE = os.path.dirname(os.path.abspath(__file__))
PALETTES = os.path.join(HERE, "..", "..", "client", "scripts", "farmer_palettes.gd")


def hx(c):
    return "%02x%02x%02x" % tuple(max(0, min(255, round(v))) for v in c)


def mix(a, b, t):
    return tuple(a[i] + (b[i] - a[i]) * t for i in range(3))


def extras(ramp):
    """(shadow, blush, line) for a [light, mid, dark] skin ramp."""
    light, mid, dark = (R.hexrgb(h) for h in ramp[:3])
    shadow = mix(mid, dark, 0.4)                 # the face's soft shade
    blush = mix(mid, (0xe0, 0x68, 0x68), 0.35)   # cheeks, warmer than the middle
    line = tuple(v * 0.62 for v in dark)         # outline, darker than the dark
    return [hx(shadow), hx(blush), hx(line)]


def main():
    src = open(PALETTES, encoding="utf-8").read()
    base = '"skin": ["f8d8b8", "d89878", "885848"]'
    placeholders = ", ".join(f'"{hx(c)}"' for c in (R.SKIN_SHADOW, R.SKIN_BLUSH, R.SKIN_LINE))
    if base in src:
        src = src.replace(base, base[:-1] + ", " + placeholders + "]", 1)
    start = src.index('    "skin": [\n', src.index("const RAMPS"))
    end = src.index("    ],\n", start)
    block = src[start:end]

    def widen(m):
        colours = re.findall(r'"([0-9a-f]{6})"', m.group(0))
        if len(colours) != 3:
            return m.group(0)
        return "[" + ", ".join(f'"{c}"' for c in colours + extras(colours)) + "]"

    block = re.sub(r'\[("[0-9a-f]{6}"(?:,\s*"[0-9a-f]{6}")*)\]', widen, block)
    src = src[:start] + block + src[end:]
    open(PALETTES, "w", encoding="utf-8", newline="").write(src)
    print("ok")


if __name__ == "__main__":
    main()
