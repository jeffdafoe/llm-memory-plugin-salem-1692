extends CanvasLayer
## The village's map (LLM-1615): a sheet of old paper over the game, with the picture that
## the engine draws and what is on it (village_map_view.gd). It opens from Your Pack: an admin
## always has one there, and a player can buy one (LLM-1646). A press on it closes it and looks at that place.
##
## Each time it opens it asks for the list of what is on the map, and for the picture only
## when the list has another version than the one it shows. So it also takes a village that
## has grown.
##
## Closes with Escape, the × and a press beside the sheet, as the other windows do. main.gd
## holds camera.modal_open while it is up.

const MapView := preload("res://scripts/village_map_view.gd")
const ROUTE := "/api/village/map"

const COLOR_PAPER := Color(0.925, 0.863, 0.714)
const COLOR_PAPER_EDGE := Color(0.62, 0.50, 0.32)
const COLOR_INK := Color(0.23, 0.165, 0.086)
const COLOR_INK_HOVER := Color(0.55, 0.13, 0.07)
## The torn sheet under the map, from the private tiles repo as the story window's: "Pixel
## Parchment UI Kit" by The Bee's Knees (credits scroll). Plain paper until it is there.
const SHEET_ART := "/tilesets/parchment-ui/story-sheet.png"
const SHEET_SLICE := {"left": 78.0, "top": 52.0, "right": 30.0, "bottom": 30.0}
## A little yellower than the art, as the paper of the map is.
const SHEET_TINT := Color(1.06, 1.05, 0.95)
## Design px.
const GAP := 14.0
## From the edge of the sheet to the map. The torn edge takes some of it.
const PAD_LEFT := 34.0
const PAD_RIGHT := 26.0
const PAD_BOTTOM := 24.0
const HEAD := 34.0
const HEAD_GAP := 8.0
## How much higher than the whole map the paper is on a phone held upright.
const UPRIGHT_ROOM := 1.7
## Without a map yet, the sheet has the shape of a new village.
const FIRST_LAND := Vector2(260, 204)
## Pixels for a tile in the picture. A large village gets fewer: a picture has at most
## MOST_PIXELS, and no side longer than LONGEST, which the engine draws and a phone can show.
const LARGEST_SCALE := 8
const MOST_PIXELS := 4.2e6
const LONGEST := 4096
## The village can change between the list and the picture. Then both are asked for again.
const TRIES := 3
const FAILED := "The map cannot be read just now. Try it again in a moment."
## He has sold it, or given it away.
const NONE := "You have no map of this village."

signal opened()
signal closed()
## In world pixels.
signal place_pressed(world_pos: Vector2)

var backdrop: ColorRect = null
var sheet: PanelContainer = null
var view: Control = null
var title: Label = null
var close_button: Button = null
## Words in place of a map: while the first one comes, or when none can be had.
var word: Label = null

## Sends one request: route, then func(code: int, headers: PackedStringArray, body:
## PackedByteArray). A test puts its own here.
var fetch: Callable = _fetch
var fetch_art: Callable = _fetch_art
var _has_art := false

var _head: Control = null
## The version of the map that the view shows, "" for none.
var _version := ""
var _land := FIRST_LAND
## Counts the questions, so that the answer to an old one is dropped.
var _asked := 0
var _http: HTTPRequest = null


func _ready() -> void:
    layer = 4
    _build()
    visible = false
    get_viewport().size_changed.connect(_lay_out)


func _build() -> void:
    backdrop = ColorRect.new()
    backdrop.color = Color(0, 0, 0, 0.45)
    backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
    backdrop.mouse_filter = Control.MOUSE_FILTER_STOP
    backdrop.gui_input.connect(_on_backdrop_input)
    add_child(backdrop)

    sheet = PanelContainer.new()
    sheet.mouse_filter = Control.MOUSE_FILTER_STOP
    _dress_sheet(null)
    add_child(sheet)
    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", 0)
    sheet.add_child(column)

    _head = Control.new()
    _head.mouse_filter = Control.MOUSE_FILTER_IGNORE
    column.add_child(_head)
    title = Label.new()
    title.set_anchors_preset(Control.PRESET_FULL_RECT)
    title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    title.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    title.clip_text = true
    title.add_theme_font_override("font", load("res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf"))
    title.add_theme_font_size_override("font_size", OrientationGuard.text_size(22))
    title.add_theme_color_override("font_color", COLOR_INK)
    _head.add_child(title)
    close_button = Button.new()
    close_button.text = "×"
    close_button.flat = true
    close_button.focus_mode = Control.FOCUS_NONE
    close_button.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    close_button.add_theme_font_override("font", load("res://assets/fonts/IMFellEnglish-Regular.ttf"))
    close_button.add_theme_font_size_override("font_size", OrientationGuard.text_size(24))
    close_button.add_theme_color_override("font_color", COLOR_INK)
    for state in ["font_hover_color", "font_pressed_color"]:
        close_button.add_theme_color_override(state, COLOR_INK_HOVER)
    close_button.set_anchors_preset(Control.PRESET_RIGHT_WIDE)
    close_button.grow_horizontal = Control.GROW_DIRECTION_BEGIN
    close_button.pressed.connect(close)
    _head.add_child(close_button)

    var line := PanelContainer.new()
    line.add_theme_stylebox_override("panel", StyleBoxEmpty.new())
    line.size_flags_vertical = Control.SIZE_EXPAND_FILL
    column.add_child(line)
    view = MapView.new()
    view.name_font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    view.note_font = load("res://assets/fonts/LaBelleAurore-Regular.ttf")
    view.place_pressed.connect(func(at: Vector2) -> void: place_pressed.emit(at))
    line.add_child(view)
    word = Label.new()
    word.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    word.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    word.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    word.mouse_filter = Control.MOUSE_FILTER_IGNORE
    word.add_theme_font_override("font", load("res://assets/fonts/IMFellEnglish-Italic.ttf"))
    word.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    word.add_theme_color_override("font_color", COLOR_INK)
    line.add_child(word)


func _dress_sheet(art: Texture2D) -> void:
    var paper: StyleBox
    if art == null:
        var flat := StyleBoxFlat.new()
        flat.bg_color = COLOR_PAPER
        flat.border_color = COLOR_PAPER_EDGE
        flat.set_border_width_all(2)
        flat.shadow_color = Color(0, 0, 0, 0.5)
        flat.shadow_size = 14
        paper = flat
    else:
        var torn := StyleBoxTexture.new()
        torn.texture = art
        torn.modulate_color = SHEET_TINT
        for side in SHEET_SLICE:
            torn.set("texture_margin_" + side, SHEET_SLICE[side])
        paper = torn
    paper.content_margin_left = PAD_LEFT
    paper.content_margin_right = PAD_RIGHT
    paper.content_margin_top = HEAD_GAP
    paper.content_margin_bottom = PAD_BOTTOM
    sheet.add_theme_stylebox_override("panel", paper)


## The sheet is as large as the screen under the top bar lets it be, in the shape of the
## land, so that the map fills it.
func _lay_out() -> void:
    var screen := backdrop.get_viewport_rect().size
    var top: float = OrientationGuard.top_bar_height()
    var head := maxf(HEAD, OrientationGuard.text_size(int(HEAD)))
    if OrientationGuard.is_touch():
        head = maxf(head, PeriodTheme.TAP_H)
    _head.custom_minimum_size.y = head
    close_button.offset_left = -head
    var free := Vector2(screen.x - 2.0 * GAP, screen.y - top - 2.0 * GAP)
    # All of the sheet that is not map.
    var around := Vector2(PAD_LEFT + PAD_RIGHT, HEAD_GAP + head + PAD_BOTTOM)
    var tile := minf((free.x - around.x) / _land.x, (free.y - around.y) / _land.y)
    var map := _land * tile
    if OrientationGuard.is_upright():
        # A phone held upright: bare paper over and under the map, for when it is zoomed.
        map.y = minf(map.y * UPRIGHT_ROOM, free.y - around.y)
    sheet.size = (map + around).floor()
    sheet.position = Vector2((screen.x - sheet.size.x) / 2.0, top + GAP + (free.y - sheet.size.y) / 2.0).round()


func is_open() -> bool:
    return visible


func open() -> void:
    if visible:
        return
    visible = true
    _lay_out()
    # A map from before stays in sight while the engine is asked if it is still right.
    view.fit()
    opened.emit()
    _get_art()
    refresh()


## Once. It needs no login, and without it the paper is plain.
func _get_art() -> void:
    if _has_art:
        return
    fetch_art.call(func(code: int, _headers: PackedStringArray, png: PackedByteArray) -> void:
        var img := Image.new()
        if _has_art or code != 200 or img.load_png_from_buffer(png) != OK:
            return
        _has_art = true
        _dress_sheet(ImageTexture.create_from_image(img)))


func _fetch_art(answered: Callable) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = 30.0
    add_child(http)
    http.request_completed.connect(func(result: int, code: int, headers: PackedStringArray, body: PackedByteArray) -> void:
        http.queue_free()
        answered.call(code if result == HTTPRequest.RESULT_SUCCESS else 0, headers, body))
    if http.request(VillageApi.api_base + SHEET_ART) != OK:
        http.queue_free()


## main.gd also calls this on logout.
func close() -> void:
    _stop_asking()
    if not visible:
        return
    visible = false
    closed.emit()


## On logout: the next one to log in on this page may be nobody who has a map.
func forget() -> void:
    close()
    _drop_map()


func _drop_map() -> void:
    _version = ""
    view.forget()


## The answer to what was asked is not wanted any more, also not what it says of the login:
## the next player can be there by then.
func _stop_asking() -> void:
    _asked += 1
    if is_instance_valid(_http):
        _http.cancel_request()
        _http.queue_free()
    _http = null


## Ask what the village looks like now. main.gd also calls this when its land has changed.
func refresh() -> void:
    if not visible:
        return
    _stop_asking()
    if _version == "":
        title.text = "Map of the village"
        word.text = "Unfolding the map..."
    _ask(_asked, TRIES)


func _ask(asked: int, tries: int) -> void:
    if tries <= 0:
        _fail()
        return
    fetch.call(ROUTE, func(code: int, _headers: PackedStringArray, body: PackedByteArray) -> void:
        if asked != _asked:
            return
        var list = JSON.parse_string(body.get_string_from_utf8()) if code == 200 else null
        if not (list is Dictionary and _is_map(list)):
            _fail(code)
            return
        if str(list["version"]) == _version:
            # The village can have a new name for the same map.
            _set_title(list)
            word.text = ""
            return
        var scale := scale_for(int(list["map_w"]), int(list["map_h"]))
        fetch.call("%s.png?scale=%d" % [ROUTE, scale], func(png_code: int, headers: PackedStringArray, png: PackedByteArray) -> void:
            if asked != _asked:
                return
            if png_code != 200:
                _fail(png_code)
                return
            if header(headers, "X-Map-Version") != str(list["version"]):
                _ask(asked, tries - 1)
                return
            _show(list, png, scale)))


static func _is_map(list: Dictionary) -> bool:
    for key in ["version", "map_w", "map_h", "first_x", "first_y", "tile_size", "names"]:
        if not list.has(key):
            return false
    return list["names"] is Array and int(list["map_w"]) > 0 and int(list["map_h"]) > 0


func _show(list: Dictionary, png: PackedByteArray, scale: int) -> void:
    var land := Vector2i(int(list["map_w"]), int(list["map_h"]))
    var img := Image.new()
    if img.load_png_from_buffer(png) != OK or img.get_size() != land * scale:
        _fail()
        return
    # Without them a sheet that is smaller than the picture loses thin lines.
    img.generate_mipmaps()
    _version = str(list["version"])
    _set_title(list)
    word.text = ""
    var larger := _land != Vector2(land)
    _land = Vector2(land)
    if larger:
        _lay_out()
    view.set_map(list, ImageTexture.create_from_image(img))


func _set_title(list: Dictionary) -> void:
    var village := str(list.get("village", ""))
    title.text = "Map of " + (village if village != "" else "the village")


## A map that is there already stays, as it may only be a little old. But not for somebody
## who may not have one any more.
func _fail(code := 0) -> void:
    if code == 403:
        _drop_map()
        title.text = "Map of the village"
    if _version == "":
        word.text = NONE if code == 403 else FAILED


static func scale_for(w: int, h: int) -> int:
    var most := mini(int(sqrt(MOST_PIXELS / (w * h))), LONGEST / maxi(w, h))
    return clampi(most, 1, LARGEST_SCALE)


## A header of an answer, "" when it is not there. Browsers write the names in small letters.
static func header(headers: PackedStringArray, wanted: String) -> String:
    for line in headers:
        var colon := line.find(":")
        if colon > 0 and line.left(colon).strip_edges().to_lower() == wanted.to_lower():
            return line.substr(colon + 1).strip_edges()
    return ""


func _fetch(route: String, answered: Callable) -> void:
    var http := HTTPRequest.new()
    _http = http
    http.accept_gzip = false
    http.timeout = 30.0
    add_child(http)
    http.request_completed.connect(func(result: int, code: int, headers: PackedStringArray, body: PackedByteArray) -> void:
        http.queue_free()
        # An answer that was in when its request was cancelled can still come here.
        if http != _http or not Auth.check_response(code):
            return
        answered.call(code if result == HTTPRequest.RESULT_SUCCESS else 0, headers, body))
    if http.request(VillageApi.api_base + route, Auth.auth_headers(false)) != OK:
        http.queue_free()
        answered.call(0, PackedStringArray(), PackedByteArray())


func _on_backdrop_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT and event.pressed:
        close()
        get_viewport().set_input_as_handled()


func _unhandled_input(event: InputEvent) -> void:
    if visible and event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
        close()
        get_viewport().set_input_as_handled()
