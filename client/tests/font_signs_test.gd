extends SceneTree

## Headless harness for the signs in the client's texts (LLM-1677): every sign must be in
## the font that draws it. A desktop run takes a missing one from a font of the computer,
## so it looks right there; a browser has no such font and shows a box with a code.
##
## The texts are drawn in IM Fell English, the icons (the private use area) in Lucide. A
## sign that comes from the server is not seen here, nor one in a text between single
## quotes or over more than one line.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/font_signs_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Literals := preload("res://tests/fixtures/string_literals.gd")
const TEXT_FONT := "res://assets/fonts/IMFellEnglish-Regular.ttf"
const ICON_FONT := "res://assets/fonts/lucide.ttf"

var _failures := 0
var _checks := 0


func _initialize() -> void:
    var text_font: Font = load(TEXT_FONT)
    var icon_font: Font = load(ICON_FONT)
    _check("the test finds a missing sign", _missing("a \u2212 b \u2715", text_font, icon_font), ["U+2212", "U+2715"])
    _check("and an icon that is there", _missing("\uE0B2", text_font, icon_font), [])
    var scripts := _scripts("res://scripts")
    _check("there are scripts to read", scripts.size() > 50, true)
    var signs := 0
    for path in scripts:
        for words in Literals.of(FileAccess.get_file_as_string(path)):
            for i in words.length():
                signs += 1 if words.unicode_at(i) > 126 else 0
            _check("%s: \"%s\"" % [path, words], _missing(words, text_font, icon_font), [])
    _check("there are signs beyond ASCII among them", signs > 50, true)
    print("\n[font_signs_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[font_signs_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _scripts(folder: String) -> Array:
    var out: Array = []
    for file in DirAccess.get_files_at(folder):
        if file.ends_with(".gd"):
            out.append(folder.path_join(file))
    for inner in DirAccess.get_directories_at(folder):
        out.append_array(_scripts(folder.path_join(inner)))
    return out


func _missing(words: String, text_font: Font, icon_font: Font) -> Array:
    var out: Array = []
    for i in words.length():
        var code := words.unicode_at(i)
        var font := icon_font if code >= 0xE000 and code <= 0xF8FF else text_font
        if code >= 32 and not font.has_char(code):
            out.append("U+%04X" % code)
    return out
