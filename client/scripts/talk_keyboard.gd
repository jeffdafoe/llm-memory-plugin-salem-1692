extends VBoxContainer

## The talk panel's own on-screen keyboard (LLM-861), for touch devices.
##
## A system keyboard covers about half of a landscape tablet, and a web page
## cannot size it. This one docks under the talk panel's Speak row, so its
## height is ours. It types straight into `target` (the talk panel's
## speech_input); the talk panel owns showing, hiding and sending.
##
## Keys are Buttons with button_mask 0: their own click handling is off and
## _on_key_input fires a key on the touch PRESS. A Button only hears the
## emulated mouse, and the emulated mouse follows the first finger alone, so a
## key pressed while another finger is still down (fast two-thumb typing) would
## be lost. Once a touch has reached a key, emulated mouse presses are dropped.
##
## Autocorrect (LLM-1401): space, a punctuation key or Speak checks the word
## just typed and puts a known word in place of a typo (talk_autocorrect.gd).
## A strip above the keys shows the correction before it is made; a tap on
## the typed word there keeps it. A backspace right after a correction puts
## the typed word back, and that word is not corrected again in this line.

signal send_pressed
signal system_pressed

const AutocorrectScript = preload("res://scripts/talk_autocorrect.gd")

const LETTER_ROWS := [
    ["q", "w", "e", "r", "t", "y", "u", "i", "o", "p"],
    ["a", "s", "d", "f", "g", "h", "j", "k", "l", "'"],
    ["shift", "z", "x", "c", "v", "b", "n", "m", ",", "."],
]
const SYMBOL_ROWS := [
    ["1", "2", "3", "4", "5", "6", "7", "8", "9", "0"],
    ["!", "?", "'", "\"", "-", ":", ";", "(", ")", "&"],
    ["@", "#", "$", "%", "*", "/", "+", "=", ",", "."],
]
const BOTTOM_ROW := ["page", "system", "space", "back", "send"]
# Every row sums to 10, so key columns line up.
const STRETCH := {"shift": 1.5, "page": 1.5, "system": 1.0, "space": 4.0, "back": 1.5, "send": 2.0}
const NARROW := {",": 0.75, ".": 0.75}
# Keys after which the word before them is checked (space and Speak too).
const CORRECT_AFTER := [",", ".", "!", "?", ":", ";", ")", "\""]
# A word right after one of these is part of something else (an amount, a
# tag), not a word to correct.
const NOT_A_WORD_AFTER := "0123456789@#/_$%&+=*"
# The strip's height, as a part of a key row's.
const STRIP_RATIO := 0.7

const BACK_REPEAT_DELAY := 0.45
const BACK_REPEAT_INTERVAL := 0.06
const FLASH_SEC := 0.09
# A first touch this soon after an emulated mouse press on the same key is the
# same tap.
const EMULATED_MOUSE_WINDOW_MSEC := 300

const KEY_COLOR := Color(0.30, 0.22, 0.13, 0.98)
const SPECIAL_COLOR := Color(0.21, 0.15, 0.09, 0.98)
const FLASH_COLOR := Color(0.58, 0.44, 0.25, 1.0)
const ON_COLOR := Color(0.46, 0.35, 0.20, 1.0)
const TEXT_COLOR := Color(0.94, 0.88, 0.75)

# Pixel icons, drawn here rather than font glyphs: a pixel font may lack
# ⌨ / ⌫ / ⇧, and a missing glyph only shows on the device.
const ICONS := {
    "system": [
        "############",
        "#..........#",
        "#.#.#.#.#..#",
        "#..........#",
        "#..#.#.#.#.#",
        "#..........#",
        "#..######..#",
        "#..........#",
        "############",
    ],
    "back": [
        "...#########",
        "..#........#",
        ".#..#...#..#",
        "#....#.#...#",
        "#.....#....#",
        "#....#.#...#",
        ".#..#...#..#",
        "..#........#",
        "...#########",
    ],
    "shift": [
        "....##....",
        "...#..#...",
        "..#....#..",
        ".#......#.",
        "###....###",
        "..#....#..",
        "..#....#..",
        "..#....#..",
        "..######..",
    ],
    "hide": [
        "#..........#",
        ".#........#.",
        "..#......#..",
        "...#....#...",
        "....#..#....",
        ".....##.....",
    ],
}

var target: TextEdit = null
var shift_on := false
var symbols_on := false

var _rows: Array[HBoxContainer] = []
var _keys: Dictionary = {}  # key id -> Button, for the current page
var _key_height := 48.0
var _font_size := 18
var _touch_seen := false
var _emulated_press_id := ""
var _emulated_press_msec := -100000
var _back_timer: Timer = null

var autocorrect = null
var _strip: HBoxContainer = null
var _keep_button: Button = null
var _fix_label: Label = null
# The word the strip offers to keep, lowercase; "" when the strip is empty.
var _strip_word := ""
# Lowercase words the player kept in this line.
var _kept := {}
# The last correction, for a backspace to undo: line, start, typed, fixed,
# after (the key typed after it). Empty when there is none to undo.
var _last_fix := {}
# The last word looked up and its correction: the strip and the space key
# ask about the same word.
var _cached_word := ""
var _cached_fix := ""
var _strip_queued := false


func _init() -> void:
    add_theme_constant_override("separation", 4)
    mouse_filter = Control.MOUSE_FILTER_STOP
    _back_timer = Timer.new()
    _back_timer.one_shot = false
    _back_timer.timeout.connect(_on_back_repeat)
    add_child(_back_timer)
    autocorrect = AutocorrectScript.new(key_neighbors())
    autocorrect.load_words()
    _build_strip()


## Size the keys: one row's height and the label font size.
func set_key_size(key_height: float, font_size: int) -> void:
    if not _rows.is_empty() and is_equal_approx(key_height, _key_height) and font_size == _font_size:
        return
    _key_height = key_height
    _font_size = font_size
    _rebuild()


## The keyboard's height for a row height: the strip, four key rows and
## the separation between them.
static func height_for(key_height: float) -> float:
    return key_height * (4.0 + STRIP_RATIO) + 4.0 * 4.0


## The row height that makes the keyboard `height` tall.
static func key_height_for(height: float) -> float:
    return (height - height_for(0.0)) / (4.0 + STRIP_RATIO)


## Each letter key -> the letter keys that touch it on our layout, for the
## autocorrect: a finger that misses a key lands on one of these.
static func key_neighbors() -> Dictionary:
    var centers := {}  # key -> Vector2(column center, row)
    for row in LETTER_ROWS.size():
        var x := 0.0
        for id in LETTER_ROWS[row]:
            var width: float = STRETCH.get(id, NARROW.get(id, 1.0))
            if id.length() == 1:
                centers[id] = Vector2(x + width / 2.0, row)
            x += width
    var out := {}
    for a in centers:
        var near := []
        for b in centers:
            var d: Vector2 = centers[b] - centers[a]
            if a != b and absf(d.y) <= 1.0 and absf(d.x) <= 1.01:
                near.append(b)
        out[a] = near
    return out


## The game's own words for the autocorrect: names of people, goods and
## places, which it never corrects away.
func set_game_words(words: Array) -> void:
    autocorrect.set_game_words(words)
    _cached_word = ""
    _queue_strip()


## Turn shift on at the start of a sentence, as phone keyboards do.
func refresh_auto_shift() -> void:
    if symbols_on:
        return
    var before := text_before_caret()
    var at_start := before.strip_edges().is_empty() \
            or before.ends_with(". ") or before.ends_with("! ") or before.ends_with("? ")
    if at_start != shift_on:
        shift_on = at_start
        _relabel()
    # An empty field is a new line: words kept in the last one may be fixed.
    if target != null and target.text.is_empty():
        _kept.clear()
        _cached_word = ""
        _last_fix = {}
    _queue_strip()


## Fire a key, as a press on it does. Ids: a character, or one of shift,
## page, system, space, back, send, and keep (the strip's typed word).
func press(id: String) -> void:
    _flash(id)
    # Only a backspace may undo the last correction, and only right after it.
    if id != "back" and id != "shift" and id != "page":
        _last_fix = {}
    match id:
        "shift":
            shift_on = not shift_on
            _relabel()
        "page":
            symbols_on = not symbols_on
            shift_on = false
            _rebuild()
            refresh_auto_shift()
        "system":
            system_pressed.emit()
        "send":
            _correct_before_caret("")
            send_pressed.emit()
        "space":
            _correct_before_caret(" ")
            _type(" ")
        "back":
            if not _undo_fix():
                _backspace()
            _back_timer.start(BACK_REPEAT_DELAY)
        "keep":
            if not _strip_word.is_empty():
                _keep(_strip_word)
        _:
            if id in CORRECT_AFTER:
                _correct_before_caret(id)
            _type(id.to_upper() if shift_on and not symbols_on else id)
            if shift_on and not symbols_on:
                shift_on = false
                _relabel()
    _queue_strip()


## A finger or the mouse came off a key: ends a held backspace.
func release(id: String) -> void:
    if id == "back":
        _back_timer.stop()


func stop_repeat() -> void:
    _back_timer.stop()


func _type(s: String) -> void:
    if target == null:
        return
    target.insert_text_at_caret(s)
    if s == " ":
        refresh_auto_shift()


func _backspace() -> void:
    if target == null:
        return
    target.backspace()
    refresh_auto_shift()


func _on_back_repeat() -> void:
    _backspace()
    _queue_strip()
    _back_timer.wait_time = BACK_REPEAT_INTERVAL


## The word that ends at the caret: {line, start, word}, or {} when the caret
## is not at the end of a word. Apostrophes around the word are not part of
## it ('yu' is the word yu).
func _word_at_caret() -> Dictionary:
    # With a selection, the next key replaces it: there is no word to fix.
    if target == null or target.has_selection() or target.get_caret_count() > 1:
        return {}
    var line := target.get_caret_line()
    var column := target.get_caret_column()
    var text := target.get_line(line)
    if column < text.length() and _is_word_char(text.unicode_at(column)):
        return {}
    var start := column
    while start > 0 and _is_word_char(text.unicode_at(start - 1)):
        start -= 1
    var end := column
    while start < end and text.unicode_at(start) == 39:
        start += 1
    while end > start and text.unicode_at(end - 1) == 39:
        end -= 1
    if end != column or start == end:
        return {}
    if start > 0 and NOT_A_WORD_AFTER.contains(text[start - 1]):
        return {}
    return {"line": line, "start": start, "word": text.substr(start, end - start)}


static func _is_word_char(c: int) -> bool:
    return (c >= 65 and c <= 90) or (c >= 97 and c <= 122) or c == 39


## Put the correction of the word before the caret in its place. `after` is
## the key about to be typed, kept for the undo.
func _correct_before_caret(after: String) -> void:
    var at := _word_at_caret()
    if at.is_empty():
        return
    var typed: String = at["word"]
    var fixed := _correction(typed)
    if fixed.is_empty():
        return
    var line: int = at["line"]
    var start: int = at["start"]
    target.remove_text(line, start, line, start + typed.length())
    target.set_caret_line(line)
    target.set_caret_column(start)
    target.insert_text_at_caret(fixed)
    _last_fix = {"line": line, "start": start, "typed": typed, "fixed": fixed, "after": after}


## A backspace right after a correction: the typed word goes back, the key
## typed after it stays, and the word is kept for this line. False when there
## is nothing to undo (the backspace then deletes as usual).
func _undo_fix() -> bool:
    if _last_fix.is_empty() or target == null:
        return false
    var fix := _last_fix
    _last_fix = {}
    # A backspace over a selection deletes the selection.
    if target.has_selection() or target.get_caret_count() > 1:
        return false
    var line: int = fix["line"]
    var start: int = fix["start"]
    var fixed: String = fix["fixed"]
    var typed: String = fix["typed"]
    var after: String = fix["after"]
    var end := start + fixed.length() + after.length()
    # The text must still be as the correction left it, caret and all.
    if target.get_caret_line() != line or target.get_caret_column() != end \
            or target.get_line(line).substr(start, end - start) != fixed + after:
        return false
    target.remove_text(line, start, line, start + fixed.length())
    target.set_caret_line(line)
    target.set_caret_column(start)
    target.insert_text_at_caret(typed)
    target.set_caret_column(start + typed.length() + after.length())
    _keep(typed.to_lower())
    return true


func _keep(lower: String) -> void:
    _kept[lower] = true
    _cached_word = ""


## The correction for `typed`, or "".
func _correction(typed: String) -> String:
    if typed != _cached_word:
        _cached_word = typed
        _cached_fix = autocorrect.correct(typed, _kept)
    return _cached_fix


## The strip above the keys: the typed word, which a tap keeps, and the word
## space would put in its place.
func _build_strip() -> void:
    _strip = HBoxContainer.new()
    _strip.add_theme_constant_override("separation", 8)
    _strip.mouse_filter = Control.MOUSE_FILTER_IGNORE
    add_child(_strip)
    _keep_button = Button.new()
    _keep_button.name = "KeepWord"
    _keep_button.focus_mode = Control.FOCUS_NONE
    _keep_button.button_mask = 0
    _keep_button.mouse_filter = Control.MOUSE_FILTER_STOP
    for state in ["font_color", "font_hover_color", "font_pressed_color", "font_focus_color"]:
        _keep_button.add_theme_color_override(state, TEXT_COLOR)
    _set_key_color(_keep_button, SPECIAL_COLOR)
    var box: StyleBox = _keep_button.get_theme_stylebox("normal")
    box.set_content_margin(SIDE_LEFT, 12)
    box.set_content_margin(SIDE_RIGHT, 12)
    _keep_button.gui_input.connect(_on_key_input.bind("keep"))
    _strip.add_child(_keep_button)
    _fix_label = Label.new()
    _fix_label.name = "FixWord"
    _fix_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    _fix_label.add_theme_color_override("font_color", FLASH_COLOR.lightened(0.45))
    _fix_label.size_flags_vertical = Control.SIZE_FILL
    _strip.add_child(_fix_label)
    _update_strip()


## The strip is brought up to date once a frame, not once a key: a fast
## typist's keys, or a held backspace, share one lookup.
func _queue_strip() -> void:
    if _strip_queued:
        return
    _strip_queued = true
    _update_strip.call_deferred()


func _update_strip() -> void:
    _strip_queued = false
    if _strip == null:
        return
    var typed := ""
    var fixed := ""
    var at := _word_at_caret()
    if not at.is_empty():
        typed = at["word"]
        fixed = _correction(typed)
    _strip_word = typed.to_lower() if not fixed.is_empty() else ""
    _keep_button.visible = not fixed.is_empty()
    _fix_label.visible = not fixed.is_empty()
    _keep_button.text = "\"%s\"" % typed
    _fix_label.text = fixed


## The strip's look for the key size.
func _size_strip() -> void:
    _strip.custom_minimum_size = Vector2(0, roundf(_key_height * STRIP_RATIO))
    # A finger-sized target, however short the typed word.
    _keep_button.custom_minimum_size = Vector2(roundf(_key_height * 2.0), 0)
    _keep_button.add_theme_font_size_override("font_size", _font_size)
    _fix_label.add_theme_font_size_override("font_size", _font_size)


func text_before_caret() -> String:
    if target == null:
        return ""
    var line := target.get_caret_line()
    var before := target.get_line(line).substr(0, target.get_caret_column())
    for i in range(line - 1, -1, -1):
        before = target.get_line(i) + "\n" + before
    return before


func _on_key_input(event: InputEvent, id: String) -> void:
    if event is InputEventScreenTouch:
        if event.pressed:
            # The first touch may come after the emulated mouse press of the
            # same tap, which has typed it already.
            var same_tap := not _touch_seen and id == _emulated_press_id \
                    and Time.get_ticks_msec() - _emulated_press_msec <= EMULATED_MOUSE_WINDOW_MSEC
            _touch_seen = true
            if not same_tap:
                press(id)
        else:
            release(id)
        accept_event()
    elif event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
        var emulated: bool = event.device == InputEvent.DEVICE_ID_EMULATION
        if event.pressed:
            # Once touches reach the keys, the emulated mouse only repeats them.
            if emulated and _touch_seen:
                pass
            else:
                if emulated:
                    _emulated_press_id = id
                    _emulated_press_msec = Time.get_ticks_msec()
                press(id)
        else:
            release(id)
        accept_event()


func _rebuild() -> void:
    _back_timer.stop()
    for row in _rows:
        remove_child(row)
        row.queue_free()
    _rows.clear()
    _keys.clear()
    _size_strip()
    var rows: Array = (SYMBOL_ROWS if symbols_on else LETTER_ROWS).duplicate()
    rows.append(BOTTOM_ROW)
    for ids in rows:
        var row := HBoxContainer.new()
        row.add_theme_constant_override("separation", 4)
        row.mouse_filter = Control.MOUSE_FILTER_IGNORE
        add_child(row)
        _rows.append(row)
        for id in ids:
            row.add_child(_make_key(id))
    _relabel()


func _make_key(id: String) -> Button:
    var key := Button.new()
    key.name = "Key_" + id
    key.focus_mode = Control.FOCUS_NONE
    key.button_mask = 0
    key.mouse_filter = Control.MOUSE_FILTER_STOP
    key.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    key.size_flags_stretch_ratio = STRETCH.get(id, NARROW.get(id, 1.0))
    key.custom_minimum_size = Vector2(0, _key_height)
    key.add_theme_font_size_override("font_size", _font_size)
    for state in ["font_color", "font_hover_color", "font_pressed_color", "font_focus_color"]:
        key.add_theme_color_override(state, TEXT_COLOR)
    var special: bool = STRETCH.has(id)
    _set_key_color(key, SPECIAL_COLOR if special else KEY_COLOR)
    if ICONS.has(id):
        key.icon = make_icon(id, maxi(1, roundi(_key_height / 24.0)))
        key.icon_alignment = HORIZONTAL_ALIGNMENT_CENTER
    elif id == "page":
        key.text = "ABC" if symbols_on else "123"
    elif id == "send":
        key.text = "Speak"
    elif id == "space":
        key.text = ""
    else:
        key.text = id
    key.gui_input.connect(_on_key_input.bind(id))
    _keys[id] = key
    return key


func _relabel() -> void:
    for id in _keys:
        var key: Button = _keys[id]
        if id.length() == 1 and not symbols_on:
            key.text = id.to_upper() if shift_on else id
    if _keys.has("shift"):
        _set_key_color(_keys["shift"], ON_COLOR if shift_on else SPECIAL_COLOR)


func _flash(id: String) -> void:
    if not _keys.has(id) or not is_inside_tree():
        return
    var key: Button = _keys[id]
    var rest := SPECIAL_COLOR if STRETCH.has(id) else KEY_COLOR
    _set_key_color(key, FLASH_COLOR)
    get_tree().create_timer(FLASH_SEC).timeout.connect(func():
        if is_instance_valid(key):
            _set_key_color(key, ON_COLOR if id == "shift" and shift_on else rest))


func _set_key_color(key: Button, color: Color) -> void:
    var box := StyleBoxFlat.new()
    box.bg_color = color
    box.border_color = Color(0.55, 0.42, 0.24, 0.6)
    box.set_border_width_all(1)
    box.set_corner_radius_all(5)
    for state in ["normal", "hover", "pressed", "focus", "disabled"]:
        key.add_theme_stylebox_override(state, box)


## One of the ICONS as a texture, each grid cell `scale` pixels square.
static func make_icon(kind: String, scale: int) -> ImageTexture:
    var grid: Array = ICONS[kind]
    var w: int = grid[0].length()
    var h: int = grid.size()
    var image := Image.create(w * scale, h * scale, false, Image.FORMAT_RGBA8)
    image.fill(Color(0, 0, 0, 0))
    for y in h:
        for x in w:
            if grid[y][x] == "#":
                image.fill_rect(Rect2i(x * scale, y * scale, scale, scale), TEXT_COLOR)
    return ImageTexture.create_from_image(image)
