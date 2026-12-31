extends RefCounted
## Reads the texts out of a script, for the tests that ask a font for every sign in them.

## The double-quoted literals on the code part of each line (comments cut).
static func of(src: String) -> Array:
    var out: Array = []
    for line in src.split("\n"):
        var in_str := false
        var cur := ""
        var i := 0
        while i < line.length():
            var ch := line[i]
            if in_str:
                if ch == "\\" and i + 1 < line.length():
                    # Decode \uXXXX and \UXXXXXX as GDScript does, so an escaped
                    # glyph is checked as the glyph, not as its hex digits.
                    var esc := line[i + 1]
                    var width := 4 if esc == "u" else (6 if esc == "U" else 0)
                    if width > 0 and i + 2 + width <= line.length() and line.substr(i + 2, width).is_valid_hex_number():
                        cur += char(line.substr(i + 2, width).hex_to_int())
                        i += 2 + width
                        continue
                    cur += esc
                    i += 2
                    continue
                if ch == "\"":
                    out.append(cur)
                    cur = ""
                    in_str = false
                else:
                    cur += ch
            elif ch == "\"":
                in_str = true
            elif ch == "#":
                break
            i += 1
    return out
