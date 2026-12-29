extends VBoxContainer
## The size of the village's land, in the editor's terrain mode (LLM-1618). An admin adds
## rows or columns on one side, and takes the last growth back. A part of editor_panel.gd,
## below the list of brushes.
##
## Each change is looked at first: the engine works out the result and changes nothing
## (dry_run). The routes are those of the umbilical, for admins
## (engine/sim/httpapi/umbilical_terrain.go).
##
## The brush is away while one of the two forms is open, so that nobody paints on land that
## is about to change. Strokes that are not saved are saved first.

## A form is open (or closed again): the list of brushes makes room for it.
signal form_opened(open: bool)

const ROUTE := "/api/village/admin/terrain/"
## A pause in choosing before the engine is asked.
const LOOK_DELAY := 0.25
## And when the land is not here that the engine has, because a load of it has failed.
var look_again := 3.0
const MOST_LOOKS := 5
var _looks := 0           # that ended without the engine's land, since the last choice
const GROW_TIMEOUT := 45.0
## Taking back saves the whole village first.
const TAKE_BACK_TIMEOUT := 120.0
const MOST := 1024 # sim.MaxMapSide
const STEP := 5
const MAP_BOX := Vector2i(120, 110)
const MOST_IN_THE_WAY := 8
const SIDES := ["north", "east", "south", "west"]
const COLOR_WARN := Color(0.92, 0.78, 0.42)
const COLOR_NEW_LAND := Color(0.94, 0.82, 0.38)
const DARK_GRASS := 3
const THICK_WOODS := 8
const MONTHS := ["January", "February", "March", "April", "May", "June", "July", "August", "September",
    "October", "November", "December"]
const NUMBERS := ["No", "One", "Two", "Three", "Four", "Five", "Six"]

## editor_panel.gd, for the look of a button and the colours of the brushes.
var panel: Control = null
var world: Node = null:
    set(value):
        world = value
        if world != null and not world.edge_changed.is_connected(_on_land_here):
            world.edge_changed.connect(_on_land_here)
        _show_size()

var _form := ""           # "", "grow" or "back"
var _busy := false        # a change is under way
var _asked := 0           # counts the looks; the answer to an older one is no longer wanted
var _looked_at := ""      # the version of the land that the last look was for
var _side := "north"
var _base: Image = null   # the village's land, a pixel a tile; null when it has to be drawn

var _size_box: VBoxContainer = null
var _size_label: Label = null
var _size_said: Label = null
var _grow_button: Button = null
var _back_button: Button = null

var _grow_box: VBoxContainer = null
var _side_buttons := {}
var _map: TextureRect = null
var _count_header: Label = null
var _count_field: LineEdit = null
var _grow_said: Label = null
var _grow_sign: Label = null
var _grow_go: Button = null
var _grow_close: Button = null
var _count_buttons: Array[Button] = []

var _back_box: VBoxContainer = null
var _back_said: Label = null
var _back_way: Label = null
var _back_note: Label = null
var _back_go: Button = null
var _back_close: Button = null
var _back_again := false  # the main button looks again, because the growth cannot be taken back now

var _timer: Timer = null


func _ready() -> void:
    add_theme_constant_override("separation", 0)
    _timer = Timer.new()
    _timer.one_shot = true
    _timer.wait_time = LOOK_DELAY
    _timer.timeout.connect(_look)
    add_child(_timer)
    _build_size()
    _build_grow()
    _build_back()
    _show_form("")


## Terrain mode is left: no form is open when it is entered again.
func reset() -> void:
    _say("")
    _show_form("")


# --- The parts ---

func _box() -> VBoxContainer:
    var box := VBoxContainer.new()
    box.add_theme_constant_override("separation", 5)
    add_child(box)
    return box

func _header(box: Control, text: String) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", panel.COLOR_LABEL)
    label.add_theme_font_size_override("font_size", 11)
    box.add_child(label)
    return label

func _text(box: Control, color: Color) -> Label:
    var label := Label.new()
    label.add_theme_font_override("font", panel._font)
    label.add_theme_font_size_override("font_size", 13)
    label.add_theme_color_override("font_color", color)
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.custom_minimum_size.x = 10 # with autowrap, or the width follows the longest word only
    box.add_child(label)
    return label

func _button(box: Control, text: String, act: Callable) -> Button:
    var button: Button = panel._make_tool_button(text)
    button.pressed.connect(act)
    box.add_child(button)
    return button

## The one button of a form that changes something.
func _main_button(box: Control, act: Callable) -> Button:
    var button := _button(box, "", act)
    for state in ["normal", "hover", "pressed"]:
        var style: StyleBoxFlat = button.get_theme_stylebox(state).duplicate()
        style.bg_color = Color(0.42, 0.35, 0.12) if state == "normal" else Color(0.50, 0.42, 0.15)
        style.border_color = Color(0.79, 0.66, 0.29)
        button.add_theme_stylebox_override(state, style)
    button.add_theme_color_override("font_color", Color(0.96, 0.90, 0.72))
    return button

func _build_size() -> void:
    _size_box = _box()
    var line := HSeparator.new()
    line.add_theme_color_override("separator_color", Color(0.4, 0.32, 0.2, 0.4))
    _size_box.add_child(line)
    _header(_size_box, "SIZE OF THE LAND")
    _size_label = _text(_size_box, panel.COLOR_TEXT)
    _size_said = _text(_size_box, COLOR_WARN)
    _size_said.visible = false
    _grow_button = _button(_size_box, "Make it bigger…", _open.bind("grow"))
    _back_button = _button(_size_box, "Take back the last growth…", _open.bind("back"))

func _build_grow() -> void:
    _grow_box = _box()
    _header(_grow_box, "MAKE THE LAND BIGGER")
    _text(_grow_box, panel.COLOR_TEXT_DIM).text = "New land is added on one side. Nothing in the old village moves."
    _header(_grow_box, "SIDE")
    # The sides stand round the map, where they lie.
    var cross := VBoxContainer.new()
    cross.add_theme_constant_override("separation", 4)
    _grow_box.add_child(cross)
    _side_button(cross, "north")
    var middle := HBoxContainer.new()
    middle.add_theme_constant_override("separation", 4)
    cross.add_child(middle)
    _side_button(middle, "west")
    _map = TextureRect.new()
    _map.custom_minimum_size = MAP_BOX
    _map.stretch_mode = TextureRect.STRETCH_KEEP_CENTERED
    _map.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    middle.add_child(_map)
    _side_button(middle, "east")
    _side_button(cross, "south")

    _count_header = _header(_grow_box, "ROWS")
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 4)
    _grow_box.add_child(row)
    for step in [-STEP, STEP]:
        var button := _button(row, "−" if step < 0 else "+", func() -> void: _set_count(_count() + step))
        button.size_flags_horizontal = Control.SIZE_FILL
        button.custom_minimum_size.x = 34
        _count_buttons.append(button)
    _count_field = LineEdit.new()
    _count_field.text = "20"
    _count_field.max_length = 4
    _count_field.alignment = HORIZONTAL_ALIGNMENT_CENTER
    _count_field.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _count_field.add_theme_font_override("font", panel._font)
    _count_field.add_theme_font_size_override("font_size", 14)
    _count_field.add_theme_color_override("font_color", panel.COLOR_TEXT)
    var field: StyleBoxFlat = _count_buttons[0].get_theme_stylebox("normal").duplicate()
    field.bg_color = Color(0.15, 0.12, 0.08)
    _count_field.add_theme_stylebox_override("normal", field)
    _count_field.add_theme_stylebox_override("focus", field)
    _count_field.text_changed.connect(func(_t: String) -> void: _look_soon())
    row.add_child(_count_field)
    row.move_child(_count_field, 1)

    _grow_said = _text(_grow_box, panel.COLOR_TEXT)
    _grow_sign = _text(_grow_box, COLOR_WARN)
    _grow_sign.visible = false
    _grow_go = _main_button(_grow_box, _grow)
    _grow_close = _button(_grow_box, "Back", _show_form.bind(""))

func _side_button(box: Control, side: String) -> void:
    var button := _button(box, side.capitalize(), func() -> void:
        _side = side
        _look_soon())
    if side in ["north", "south"]:
        button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
        button.custom_minimum_size.x = MAP_BOX.x
    else:
        button.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    _side_buttons[side] = button

func _build_back() -> void:
    _back_box = _box()
    _header(_back_box, "TAKE BACK THE LAST GROWTH")
    _back_said = _text(_back_box, panel.COLOR_TEXT)
    _back_way = _text(_back_box, panel.COLOR_TEXT)
    _back_note = _text(_back_box, panel.COLOR_TEXT_DIM)
    _back_go = _main_button(_back_box, func() -> void:
        if _back_again:
            _look_soon(0.01)
        else:
            _take_back())
    _back_close = _button(_back_box, "Keep it", _show_form.bind(""))


# --- What is shown ---

func _show_form(form: String) -> void:
    var was := _form
    _form = form
    _asked += 1 # nobody waits for the answer to an earlier look
    _timer.stop()
    _size_box.visible = form == ""
    _grow_box.visible = form == "grow"
    _back_box.visible = form == "back"
    if (was == "") != (form == ""):
        form_opened.emit(form != "")
    for button in [_grow_close, _back_close]:
        button.disabled = false
    _show_size()

func _show_size() -> void:
    if _size_label == null or world == null:
        return
    _size_label.text = _tiles(world.map_width, world.map_height) + " tiles"
    for button in [_grow_button, _back_button]:
        button.disabled = _busy or world.terrain_saver == null or not world.terrain_saver.loaded

func _say(text: String) -> void:
    _size_said.text = text
    _size_said.visible = text != ""

func _tiles(w: int, h: int) -> String:
    return "%d x %d" % [w, h]

## The land has come from the engine, or somebody has painted.
func _on_land_here() -> void:
    _base = null
    _show_size()
    # What was looked at is no longer the land. Each version is looked at once, so that this
    # ends also when the engine and this page never agree.
    if _form != "" and not _busy and world.terrain_saver.version != _looked_at:
        _look_soon()


# --- Asking the engine ---

func _open(form: String) -> void:
    if _busy:
        return
    _say("")
    _base = null
    _show_form(form)
    if form == "grow":
        _map.texture = ImageTexture.create_from_image(_small_map(_land_image()))
    _look_soon(0.01)

func _look_soon(delay := LOOK_DELAY) -> void:
    _asked += 1
    _looks = 0
    for side in SIDES:
        panel._set_tool_active(_side_buttons[side], side == _side)
    _count_header.text = _lines_word().to_upper()
    _grow_go.text = "Add %d %s in the %s" % [_count(), _lines_word(), _side]
    _grow_go.disabled = true
    if _form == "back":
        _show_back("Looking…", "", "", false, "Take it back")
        _back_go.disabled = true
    _timer.start(delay)

## A look at what would happen. It changes nothing.
func _look() -> void:
    if _form == "" or _busy:
        return
    _asked += 1
    var mine := _asked
    var form := _form
    if form == "grow" and (_count() < 1 or _count() > MOST):
        _say_grow("Write a number from 1 to %d." % MOST)
        return
    if not await world.terrain_saver.settle():
        if mine == _asked:
            _not_saved()
        return
    if mine != _asked:
        return
    if not world.terrain_saver.loaded:
        _wait_for_the_land()
        return
    _looked_at = world.terrain_saver.version
    var answer: Dictionary = await _send(form, true, GROW_TIMEOUT)
    if mine != _asked:
        return
    if answer["code"] == "changed":
        world.reload_terrain()
        _wait_for_the_land()
        return
    if form == "grow":
        _show_grow(answer)
    else:
        _show_take_back(answer)

## The engine has other land than this page. When it comes, _on_land_here looks again. When it
## does not, this looks some more times, and then the owner has to press.
func _wait_for_the_land() -> void:
    _looks += 1
    if _looks < MOST_LOOKS:
        _timer.start(look_again)
        if _form == "grow":
            _say_grow("Somebody else has changed the land. Looking again…")
        return
    var words := "The village has other land than this page, and it does not get here. "
    if _form == "grow":
        _say_grow(words + "Press a side to look again.")
    else:
        _show_back(words, "", "", true, "Look again")

func _grow() -> void:
    var count := _count()
    var words := "The land has %s more in the %s." % [_lines(count), _side]
    _change("grow", GROW_TIMEOUT, words + " The woods of the old edge stand in the middle now: paint them away, and close the new edge with thick woods.")

func _take_back() -> void:
    _change("back", TAKE_BACK_TIMEOUT, "The last growth is taken back.")

func _change(form: String, timeout: float, done: String) -> void:
    if _busy:
        return
    _busy = true
    world.terrain_saver.held = true
    _asked += 1
    for button in [_grow_go, _back_go]:
        button.disabled = true
        button.text = "One moment…"
    for button in [_grow_close, _back_close]:
        button.disabled = true
    _show_size()
    if not await world.terrain_saver.settle() or not world.terrain_saver.loaded:
        _busy = false
        world.terrain_saver.held = false
        _show_size()
        _not_saved()
        return
    var answer: Dictionary = await _send(form, false, timeout)
    _busy = false
    world.terrain_saver.held = false
    if answer["ok"]:
        # Nobody paints on the old land until the new one is here. The news of it can have
        # come before this answer, and then it is here already.
        if world.terrain_saver.version != str(answer["body"].get("version", "")):
            world.terrain_saver.loaded = false
            world.reload_terrain()
        _show_form("")
        _say(done)
        var land: Dictionary = answer["body"]["land"]
        _size_label.text = _tiles(int(land["w"]), int(land["h"])) + " tiles"
        return
    _show_size()
    if answer["code"] == "in_use" and _form == "back":
        _show_take_back(answer)
        return
    # The engine can have done it, and its answer was lost, or have done it and put the land
    # back. So the land is asked for, and nobody paints before it is here.
    world.terrain_saver.loaded = false
    world.reload_terrain()
    if answer["code"] == "changed":
        _show_form("")
        _say("The land was changed by somebody else in this moment, so nothing was done. Look again.")
        return
    _show_form("")
    _say(_refusal(answer))

func _not_saved() -> void:
    _show_form("")
    _say("Your painting is not saved yet, so the land stays as it is. Try again in a moment.")

## One request. "ok", the "code" of a refusal, and the "body".
func _send(form: String, dry: bool, timeout: float) -> Dictionary:
    var body := {"base": world.terrain_saver.version, "dry_run": dry}
    if form == "grow":
        body["side"] = _side
        body["count"] = _count()
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = timeout
    add_child(http)
    var out := {"ok": false, "code": "", "status": 0, "body": {}}
    if http.request(world.api_base + ROUTE + ("grow" if form == "grow" else "undo-grow"), Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify(body)) == OK:
        var got: Array = await http.request_completed
        if got[0] == HTTPRequest.RESULT_SUCCESS:
            out["status"] = got[1]
            var answer = JSON.parse_string(got[3].get_string_from_utf8())
            if answer is Dictionary:
                out["body"] = answer
                out["code"] = str(answer.get("code", ""))
                out["ok"] = got[1] == 200 and answer.get("land") is Dictionary
            Auth.check_response(got[1])
    http.queue_free()
    return out


# --- The answers in words ---

func _count() -> int:
    return _count_field.text.to_int() if _count_field.text.is_valid_int() else 0

func _set_count(count: int) -> void:
    _count_field.text = str(clampi(count, 1, MOST))
    _look_soon()

func _lines_word() -> String:
    return "rows" if _side in ["north", "south"] else "columns"

func _lines(count: int, word := "") -> String:
    if word == "":
        word = _lines_word()
    return "%d %s" % [count, word if count != 1 else word.trim_suffix("s")]

func _say_grow(text: String, sign := "") -> void:
    _grow_said.text = text
    _grow_sign.text = sign
    _grow_sign.visible = sign != ""

func _show_grow(answer: Dictionary) -> void:
    if not answer["ok"]:
        _say_grow(_refusal(answer))
        return
    var body: Dictionary = answer["body"]
    var land: Dictionary = body["land"]
    var edge: Array = body.get("edge", [])
    _say_grow("%s becomes %s tiles. %s" % [_tiles(world.map_width, world.map_height), _tiles(int(land["w"]), int(land["h"])), _goes_on(edge)],
        _signs(body.get("signs", [])))
    _map.texture = ImageTexture.create_from_image(_grown_map(edge))
    _grow_go.text = "Add %s in the %s" % [_lines(_count()), _side]
    _grow_go.disabled = false

func _goes_on(edge: Array) -> String:
    var found := {"road": 0, "water": 0}
    for run in edge:
        if run.get("goes_on", false) and found.has(run.get("kind")):
            found[run["kind"]] += 1
    var parts: Array[String] = []
    for kind in found:
        var n: int = found[kind]
        if n > 0:
            parts.append("%s %s%s" % [NUMBERS[n] if n < NUMBERS.size() else str(n), kind, "s" if n > 1 else ""])
    if parts.is_empty():
        return "No road and no water goes on into the new land. It is woods and dark grass."
    var one: bool = found["road"] + found["water"] == 1
    return "%s %s on into the new land. The rest is woods and dark grass." % [
        parts[0] + (" and " + parts[1].to_lower() if parts.size() > 1 else ""), "goes" if one else "go"]

func _signs(signs: Array) -> String:
    var names: Array[String] = []
    for sign in signs:
        names.append("“%s”" % sign.get("name", ""))
    match names.size():
        0:
            return ""
        1:
            return "The sign %s stands at this edge. Move it to the new end of the road afterwards." % names[0]
    return "The signs %s stand at this edge. Move them to the new ends of their roads afterwards." % " and ".join(names)

func _show_take_back(answer: Dictionary) -> void:
    if answer["code"] == "in_use":
        var way: Array = answer["body"].get("in_the_way", [])
        var lines: Array[String] = []
        for one in way.slice(0, MOST_IN_THE_WAY):
            lines.append(_in_the_way(one))
        if way.size() > MOST_IN_THE_WAY:
            lines.append("and %d more" % (way.size() - MOST_IN_THE_WAY))
        _show_back("Not now. Something is on the land that would go:", "\n".join(lines),
            "Move or delete the things, and wait until the people have left.", true, "Look again")
        return
    if answer["code"] == "no_growth":
        _show_back("There is no growth to take back. The village has the land that it started with, or the last growths are too long ago.", "", "", true, "Look again")
        return
    if not answer["ok"]:
        _show_back(_refusal(answer), "", "", true, "Look again")
        return
    var body: Dictionary = answer["body"]
    var land: Dictionary = body["land"]
    var what := _last_growth(land)
    _show_back("%s added by %s on %s. %s becomes %s tiles again." % [what, body.get("grown_by", "?"), _when(str(body.get("grown_at", ""))),
        _tiles(world.map_width, world.map_height), _tiles(int(land["w"]), int(land["h"]))],
        "", "What was painted on the new land goes with it. What was painted on the old land stays.", false, "Take it back")

func _show_back(said: String, way: String, note: String, again: bool, go: String) -> void:
    _back_said.text = said
    _back_said.add_theme_color_override("font_color", COLOR_WARN if way != "" else panel.COLOR_TEXT)
    _back_way.text = way
    _back_way.visible = way != ""
    _back_note.text = note
    _back_note.visible = note != ""
    _back_again = again
    _back_go.text = go
    _back_go.disabled = false
    _back_close.text = "Back" if again else "Keep it"
    _back_close.disabled = false

func _in_the_way(one: Dictionary) -> String:
    var name := str(one.get("name", ""))
    if one.get("kind") == "person":
        return name + (" is on the way there" if one.get("coming", false) else " is there")
    if one.get("kind") == "cart" or name == "":
        name = "A cart" if one.get("kind") == "cart" else "Something"
    return "%s, at %d, %d" % [name, int(one.get("x", 0)), int(one.get("y", 0))]

## What goes when the land is as small as this again: "20 rows in the north were".
func _last_growth(land: Dictionary) -> String:
    var first: Vector2i = world.first_tile
    var rows: int = world.map_height - int(land["h"])
    var columns: int = world.map_width - int(land["w"])
    var side := "north" if first.y < int(land["y"]) else "south"
    if columns > 0:
        side = "west" if first.x < int(land["x"]) else "east"
    var count := maxi(rows, columns)
    return "%s in the %s %s" % [_lines(count, "columns" if columns > 0 else "rows"), side, "were" if count != 1 else "was"]

## The engine's time in the reader's own: "29 December, 15:20".
func _when(at: String) -> String:
    var unix := int(Time.get_unix_time_from_datetime_string(at))
    if unix <= 0:
        return "an unknown day"
    var here := Time.get_datetime_dict_from_unix_time(unix + int(Time.get_time_zone_from_system().get("bias", 0)) * 60)
    return "%d %s, %d:%02d" % [here["day"], MONTHS[here["month"] - 1], here["hour"], here["minute"]]

func _refusal(answer: Dictionary) -> String:
    if answer["code"] == "too_large":
        return "The land cannot get that large. A village has at most %d tiles on a side, and 512 x 512 in all." % MOST
    match int(answer["status"]):
        0:
            return "The village did not answer. Look at the size of the land before you try again."
        401:
            return "You are logged out."
        403:
            return "Only an admin of this village can change its land."
    var words := str(answer["body"].get("error", ""))
    if words == "":
        return "That did not work (%d). Try again in a moment." % int(answer["status"])
    return words.left(1).to_upper() + words.substr(1) + "."


# --- The small map ---

## The village's land with a pixel for each tile.
func _land_image() -> Image:
    if _base != null:
        return _base
    var colors := PackedInt32Array()
    colors.resize(256)
    for t in panel.TERRAIN_TYPES:
        colors[t["id"]] = _pixel(t["color"])
    var pixels := PackedInt32Array()
    pixels.resize(world.map_width * world.map_height)
    var i := 0
    for row in world.map_data:
        for tile in row:
            pixels[i] = colors[tile]
            i += 1
    _base = Image.create_from_data(world.map_width, world.map_height, false, Image.FORMAT_RGBA8, pixels.to_byte_array())
    return _base

func _pixel(color: Color) -> int:
    return color.r8 | color.g8 << 8 | color.b8 << 16 | 255 << 24

## The same with the new land, which the engine has worked out: its roads and waters are in
## edge, and else thick woods go on and the rest becomes dark grass.
func _grown_map(edge: Array) -> Image:
    var grown := _grown_land(edge)
    return _small_map(grown[0], grown[1])

## A pixel for each tile, and where the new land is in it.
func _grown_land(edge: Array) -> Array:
    var old := _land_image()
    var count := _count()
    var size := old.get_size()
    var across := _side in ["north", "south"]
    var added := Rect2i(0, 0, size.x, count) if across else Rect2i(0, 0, count, size.y)
    var at := Vector2i.ZERO # of the old land
    match _side:
        "north": at.y = count
        "west": at.x = count
        "south": added.position.y = size.y
        "east": added.position.x = size.x
    var all := Image.create(size.x if across else size.x + count, size.y + count if across else size.y, false, Image.FORMAT_RGBA8)
    all.blit_rect(old, Rect2i(Vector2i.ZERO, size), at)
    var colors := {}
    for t in panel.TERRAIN_TYPES:
        colors[t["id"]] = t["color"]
    var first: int = world.first_tile.x if across else world.first_tile.y
    for n in size.x if across else size.y:
        var tile: int
        match _side:
            "north": tile = world.map_data[0][n]
            "south": tile = world.map_data[size.y - 1][n]
            "west": tile = world.map_data[n][0]
            _: tile = world.map_data[n][size.x - 1]
        var goes_on := tile == THICK_WOODS or edge.any(func(run) -> bool:
            return run.get("goes_on", false) and n + first >= int(run["from"]) and n + first <= int(run["to"]))
        var line := Rect2i(n, added.position.y, 1, count) if across else Rect2i(added.position.x, n, count, 1)
        all.fill_rect(line, colors.get(tile if goes_on else DARK_GRASS, Color.BLACK))
    return [all, added]

## Small enough for its place, with the new land in a light frame.
func _small_map(land: Image, added := Rect2i()) -> Image:
    var size := land.get_size()
    var scale := minf(float(MAP_BOX.x) / size.x, float(MAP_BOX.y) / size.y)
    var small: Image = land.duplicate()
    var to := Vector2i((Vector2(size) * scale).round()).max(Vector2i.ONE)
    small.resize(to.x, to.y, Image.INTERPOLATE_TRILINEAR)
    if added.size == Vector2i.ZERO:
        return small
    var from := Vector2i((Vector2(added.position) * scale).round()).min(to - Vector2i.ONE * 3).max(Vector2i.ZERO)
    var part := Rect2i(from, Vector2i((Vector2(added.size) * scale).round()).max(Vector2i.ONE * 3)).intersection(Rect2i(Vector2i.ZERO, to))
    var tint := Image.create(part.size.x, part.size.y, false, Image.FORMAT_RGBA8)
    tint.fill(Color(COLOR_NEW_LAND, 0.35))
    small.blend_rect(tint, Rect2i(Vector2i.ZERO, part.size), part.position)
    for line in [Rect2i(part.position, Vector2i(part.size.x, 1)), Rect2i(part.position.x, part.end.y - 1, part.size.x, 1),
            Rect2i(part.position, Vector2i(1, part.size.y)), Rect2i(part.end.x - 1, part.position.y, 1, part.size.y)]:
        small.fill_rect(line, COLOR_NEW_LAND)
    return small
