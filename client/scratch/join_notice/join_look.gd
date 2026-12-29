extends RefCounted
## SCRATCH, LLM-1638: what the notice and the window of the requests share. A look
## only: nothing here talks to a server.
##
## A request is {name, address, since, waited, code}. Name and address are the claim of
## a stranger: they go into a Label only (never a RichTextLabel), through plain().

const FONT := preload("res://assets/fonts/IMFellEnglish-Regular.ttf")
const ICONS := preload("res://assets/fonts/lucide.ttf")
const ICON_MAIL := 0xE10F

const TEXT := Color(0.92, 0.84, 0.70)
const DIM := Color(0.68, 0.60, 0.47)
const GOLD := Color(0.95, 0.82, 0.58)
const BRIGHT_GOLD := Color(0.98, 0.80, 0.36)

const NAME_MOST := 40


## A stranger's text on one line: no line breaks or control letters, and not endless.
static func plain(text: String, most: int = NAME_MOST) -> String:
    var out := ""
    for letter in text:
        var code := letter.unicode_at(0)
        # Control letters, and those that turn the direction of the text round.
        if code < 32 or code == 127 or (code >= 0x200B and code <= 0x200F) or (code >= 0x2028 and code <= 0x202E) or (code >= 0x2066 and code <= 0x2069):
            letter = " "
        out += letter
    out = out.strip_edges()
    if out.length() > most:
        out = out.left(most - 1).strip_edges() + "…"
    return out


static func sentence(requests: Array) -> String:
    if requests.size() == 1:
        return "%s would like to join your coordinator." % plain(requests[0]["name"])
    return "%d villages would like to join your coordinator." % requests.size()


static func label(text: String, size: int, color: Color, font: Font = FONT) -> Label:
    var l := Label.new()
    l.text = text
    l.mouse_filter = Control.MOUSE_FILTER_IGNORE
    l.add_theme_font_override("font", font)
    l.add_theme_font_size_override("font_size", size)
    l.add_theme_color_override("font_color", color)
    return l
