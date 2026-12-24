extends CanvasLayer

## The story popup (LLM-893): a sheet of worn parchment for each step of the
## player's story. The engine keeps the story and says what the player has not
## seen yet (`unseen` in the story object of /pc/me and of the story_changed
## frame, in the order to show it); this shows one item at a time and says which
## was closed (seen → main.gd POSTs pc/story/seen).
##
## Kinds: offer (a new step), finish (a step done, with a wax seal and the
## Standing it gave), catch_up (steps the player had done before they were
## offered, in one sheet), omen (a scene, no title), rank and rank_down. A kind
## not known here still shows its title and text.
##
## It opens by itself, so it waits for a fit moment: `must_wait` (another window,
## asleep, a half-written line) holds it for as long as that lasts, `talk_fresh`
## (somebody has just spoken) only for TALK_WAIT_MAX, as a full Tavern never goes
## quiet. The next item follows on the same sheet at once.
##
## The sheet and button are operator-managed art served from
## /tilesets/parchment-ui/ ("Pixel Parchment UI Kit" by The Bee's Knees — see the
## credits scroll), with plain colours until they land. The seal is our own.

const FONT_PATH := "res://assets/fonts/IMFellEnglish-Regular.ttf"
const ITALIC_PATH := "res://assets/fonts/IMFellEnglish-Italic.ttf"
const CAPS_PATH := "res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf"
const SEAL_PATH := "res://assets/ui/wax-seal.png"
const SHEET_ART := "/tilesets/parchment-ui/story-sheet.png"
const BUTTON_ART := "/tilesets/parchment-ui/story-button.png"

const SHEET_WIDTH := 500
const SCREEN_MARGIN := 20.0
## Screen px per art pixel of the seal.
const SEAL_PIXEL := 2

const COLOR_INK := Color(0.20, 0.14, 0.07)
const COLOR_RUBRIC := Color(0.52, 0.13, 0.09)
const COLOR_ORNAMENT := Color(0.52, 0.38, 0.23)
const COLOR_PAPER := Color(0.83, 0.72, 0.58)
const COLOR_PAPER_EDGE := Color(0.45, 0.31, 0.17)
const COLOR_BUTTON := Color(0.82, 0.67, 0.44)

const FADE_SEC := 0.35
## The sheet comes unasked: a press already on its way must not close it.
const PRESS_GUARD_MSEC := 400
## How long talk alone may hold the sheet back, in seconds.
const TALK_WAIT_MAX := 60.0
## How long a closed item stays closed after the engine took it, in ms: a /pc/me
## answer sent before that still lists it. Not for good, as a rank's key comes
## back when the player falls and climbs again.
const CLOSED_KEEP_MSEC := 15000

signal opened()
signal closed()
## The player closed the item with this key: POST it.
signal seen(key: String)

## Asked before the sheet opens by itself; see the top.
var must_wait: Callable = Callable()
var talk_fresh: Callable = Callable()
## Test seams: the Texture2D for a served path (or null), and the clock in ms.
var texture_hook: Callable = Callable()
var clock: Callable = Time.get_ticks_msec

var sheet: PanelContainer = null
var page: VBoxContainer = null
var turn_button: Button = null
## The item on the sheet; {} when closed.
var item: Dictionary = {}

var _root: Control = null
var _words: RichTextLabel = null
var _font: Font = null
var _italic: Font = null
var _caps: Font = null
var _queue: Array = []
var _mission: Dictionary = {}
## Key -> when the engine took it (ms), or -1 while it has not.
var _closed_keys: Dictionary = {}
var _sending: Dictionary = {}
var _talk_waited := 0.0
var _shown_msec := 0
var _tween: Tween = null
## The field that had the keyboard when the sheet came, on a desktop.
var _typing_in: Control = null
## Escape went down on the sheet and is not up yet.
var _escape_held := false

static var _textures: Dictionary = {}
var _fetching: Dictionary = {}


func _ready() -> void:
    layer = 4
    _font = load(FONT_PATH)
    _italic = load(ITALIC_PATH)
    _caps = load(CAPS_PATH)
    _build_ui()
    visible = false
    set_process(false)
    get_viewport().size_changed.connect(_fit)


func _build_ui() -> void:
    _root = Control.new()
    _root.set_anchors_preset(Control.PRESET_FULL_RECT)
    _root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(_root)
    # A press on the dim does nothing: a finish or an omen cannot be read again.
    var dim := ColorRect.new()
    dim.color = Color(0, 0, 0, 0.5)
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    dim.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(dim)
    var center := CenterContainer.new()
    center.set_anchors_preset(Control.PRESET_FULL_RECT)
    center.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(center)
    sheet = PanelContainer.new()
    center.add_child(sheet)
    page = VBoxContainer.new()
    page.add_theme_constant_override("separation", OrientationGuard.text_size(6))
    sheet.add_child(page)
    turn_button = Button.new()
    turn_button.focus_mode = Control.FOCUS_NONE
    turn_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    turn_button.custom_minimum_size = Vector2(OrientationGuard.text_size(150), OrientationGuard.text_size(46))
    turn_button.add_theme_font_override("font", _font)
    turn_button.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        turn_button.add_theme_color_override(state, COLOR_INK)
    turn_button.pressed.connect(turn_page)
    _apply_art()


# --- the story ---

## The story object of /pc/me or of a story_changed frame. {} (no character, or
## /pc/me failed) empties the queue; a sheet already up stays, to be read.
func set_story(story: Dictionary) -> void:
    var mission = story.get("mission")
    _mission = mission if mission is Dictionary else {}
    var unseen = story.get("unseen")
    _queue = []
    _forget_old_closed()
    for entry in unseen if unseen is Array else []:
        if not entry is Dictionary:
            continue
        var key := str(entry.get("key", ""))
        if key == "":
            continue
        if _closed_keys.has(key):
            # The engine never got it: tell it again.
            if _closed_keys[key] < 0 and not _sending.has(key):
                _send(key)
            continue
        if key != str(item.get("key", "")):
            _queue.append(entry)
    _refresh_button()
    set_process(not visible and not _queue.is_empty())


## The engine's answer to `seen`. ok: it took the key.
func seen_answer(key: String, ok: bool) -> void:
    _sending.erase(key)
    if ok and _closed_keys.has(key):
        _closed_keys[key] = clock.call()


func _send(key: String) -> void:
    _sending[key] = true
    seen.emit(key)


func _forget_old_closed() -> void:
    for key in _closed_keys.keys():
        if _closed_keys[key] >= 0 and clock.call() - _closed_keys[key] > CLOSED_KEEP_MSEC:
            _closed_keys.erase(key)


func _process(delta: float) -> void:
    if visible or _queue.is_empty():
        set_process(false)
        return
    if must_wait.is_valid() and must_wait.call():
        return
    if _talk_waited < TALK_WAIT_MAX and talk_fresh.is_valid() and talk_fresh.call():
        _talk_waited += delta
        return
    _show(_queue.pop_front())


## The menu's row for the open step: what is not seen yet comes first, then the
## step itself, which was closed before and so is not sent again.
func open_mission() -> void:
    if visible:
        return
    if not _queue.is_empty():
        _show(_queue.pop_front())
    elif not _mission.is_empty():
        _show({"kind": "offer", "chapter": _mission.get("chapter", ""),
            "title": _mission.get("title", ""), "text": _mission.get("text", "")})


## The button and Escape: this item is read; the next one, or away.
func turn_page() -> void:
    if not visible or clock.call() - _shown_msec < PRESS_GUARD_MSEC:
        return
    var key := str(item.get("key", ""))
    if key != "":
        _closed_keys[key] = -1
        _send(key)
    if _queue.is_empty():
        _hide()
    else:
        _show(_queue.pop_front())


## Logout, or the session ended: nothing of this player stays.
func reset() -> void:
    _queue = []
    _mission = {}
    _closed_keys = {}
    _sending = {}
    # The login form has the keyboard now.
    _typing_in = null
    set_process(false)
    _hide()


func is_open() -> bool:
    return visible


func _hide() -> void:
    item = {}
    _talk_waited = 0.0
    if not visible:
        return
    visible = false
    # Not on a touch screen: there the focus would raise the keyboard.
    if is_instance_valid(_typing_in) and _typing_in.is_visible_in_tree() and not OrientationGuard.is_touch():
        _typing_in.grab_focus()
    _typing_in = null
    closed.emit()


func _show(entry: Dictionary) -> void:
    item = entry
    _shown_msec = clock.call()
    _apply_art()
    _fill_page()
    _fit()
    set_process(false)
    if _tween != null:
        _tween.kill()
    _tween = create_tween()
    if visible:
        # The next page of the same sheet: only the words come up.
        _root.modulate.a = 1.0
        page.modulate.a = 0.0
        _tween.tween_property(page, "modulate:a", 1.0, FADE_SEC)
        return
    page.modulate.a = 1.0
    _root.modulate.a = 0.0
    _tween.tween_property(_root, "modulate:a", 1.0, FADE_SEC)
    visible = true
    # Else what the player types goes, unseen, into the talk box under the sheet.
    _typing_in = get_viewport().gui_get_focus_owner()
    if _typing_in != null:
        _typing_in.release_focus()
    opened.emit()


## _input, not _unhandled_input: a stall's window under the sheet closes on Escape
## too, and would be asked first.
func _input(event: InputEvent) -> void:
    if not event is InputEventKey or event.keycode != KEY_ESCAPE:
        return
    if event.pressed and not event.echo:
        _escape_held = visible
    # The rest of a press that began here stays here, though it closed the sheet.
    if not visible and not _escape_held:
        return
    get_viewport().set_input_as_handled()
    if not event.pressed:
        _escape_held = false
    elif not event.echo:
        turn_page()


# --- the page ---

func _fill_page() -> void:
    for c in page.get_children():
        page.remove_child(c)
        if c != turn_button:
            c.queue_free()
    var chapter := str(item.get("chapter", ""))
    if chapter != "":
        page.add_child(_label(chapter, _caps, 17, COLOR_RUBRIC))
    var heading := heading_of(item)
    if heading != "":
        page.add_child(_label(heading, _font, 30, COLOR_INK))
    page.add_child(_ornament())
    _words = _story_text(str(item.get("text", "")))
    page.add_child(_words)
    var gain := int(item.get("standing_gain", 0))
    var kind := str(item.get("kind", ""))
    if kind in ["finish", "catch_up", "rank"]:
        page.add_child(_seal_row(gain))
    else:
        var gap := Control.new()
        gap.custom_minimum_size.y = OrientationGuard.text_size(4)
        page.add_child(gap)
    page.add_child(turn_button)
    _refresh_button()


## An item's heading. catch_up has no title of its own: it names the step when
## there was one, and its text lists them when there were more.
static func heading_of(entry: Dictionary) -> String:
    var title := str(entry.get("title", ""))
    var titles = entry.get("titles")
    if title == "" and titles is Array and titles.size() == 1:
        return str(titles[0])
    return title


func _refresh_button() -> void:
    turn_button.text = "Very well" if _queue.is_empty() else "Turn the page"


## The words, with a raised red initial, as a printed book opens a chapter.
func _story_text(text: String) -> RichTextLabel:
    var words := RichTextLabel.new()
    words.fit_content = true
    words.scroll_active = false
    words.mouse_filter = Control.MOUSE_FILTER_IGNORE
    words.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    var size := OrientationGuard.text_size(19)
    words.add_theme_font_override("normal_font", _font)
    words.add_theme_font_size_override("normal_font_size", size)
    words.add_theme_color_override("default_color", COLOR_INK)
    # The big letter's own descent would push the second line down.
    var big := OrientationGuard.text_size(40)
    var initial := FontVariation.new()
    initial.base_font = _font
    initial.spacing_bottom = roundi(_font.get_descent(size) - _font.get_descent(big))
    words.push_font(initial, big)
    words.push_color(COLOR_RUBRIC)
    # add_text, not BBCode: the words are the server's.
    words.add_text(text.left(1))
    words.pop()
    words.pop()
    words.add_text(text.substr(1))
    return words


func _seal_row(gain: int) -> HBoxContainer:
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", OrientationGuard.text_size(12))
    var seal := TextureRect.new()
    seal.texture = load(SEAL_PATH)
    seal.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    seal.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    seal.custom_minimum_size = seal.texture.get_size() * SEAL_PIXEL
    row.add_child(seal)
    if gain > 0:
        var words := _label("+%d Standing" % gain, _italic, 21, COLOR_RUBRIC)
        words.autowrap_mode = TextServer.AUTOWRAP_OFF
        words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        row.add_child(words)
    return row


func _label(text: String, font: Font, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.add_theme_font_override("font", font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    label.add_theme_color_override("font_color", color)
    return label


## A printer's rule: two lines and a diamond, as on the credits scroll.
func _ornament() -> Control:
    var rule := Control.new()
    rule.custom_minimum_size.y = OrientationGuard.text_size(14)
    rule.mouse_filter = Control.MOUSE_FILTER_IGNORE
    rule.draw.connect(func():
        var k := OrientationGuard.text_size(10) / 10.0
        var c := rule.size / 2.0
        rule.draw_line(c - Vector2(70, 0) * k, c - Vector2(10, 0) * k, COLOR_ORNAMENT, k)
        rule.draw_line(c + Vector2(10, 0) * k, c + Vector2(70, 0) * k, COLOR_ORNAMENT, k)
        rule.draw_colored_polygon(PackedVector2Array([c + Vector2(0, -4) * k, c + Vector2(5, 0) * k,
            c + Vector2(0, 4) * k, c + Vector2(-5, 0) * k]), COLOR_ORNAMENT))
    return rule


func _fit() -> void:
    var room := get_viewport().get_visible_rect().size - Vector2.ONE * SCREEN_MARGIN * 2.0
    sheet.custom_minimum_size.x = minf(OrientationGuard.text_size(SHEET_WIDTH), room.x)
    if _words != null:
        _words.fit_content = true
        _words.scroll_active = false
        _words.custom_minimum_size.y = 0.0
        _words.mouse_filter = Control.MOUSE_FILTER_IGNORE
        _fit_height.call_deferred()
    # A sheet that needs less than the last one does not shrink by itself.
    sheet.set_deferred("size", Vector2.ZERO)


## Words too long for the screen scroll, so that the button, a phone's only way
## out, is always on it. Their height is known once they are laid out.
func _fit_height() -> void:
    await get_tree().process_frame
    if not visible or not is_instance_valid(_words) or not _words.fit_content:
        return
    # The screen as it is now: it can have turned since this was asked for.
    var over := sheet.get_combined_minimum_size().y - (get_viewport().get_visible_rect().size.y - SCREEN_MARGIN * 2.0)
    if over <= 0.0:
        return
    var height := _words.get_combined_minimum_size().y - over
    _words.fit_content = false
    _words.scroll_active = true
    _words.mouse_filter = Control.MOUSE_FILTER_STOP
    _words.custom_minimum_size.y = maxf(height, OrientationGuard.text_size(60))
    sheet.set_deferred("size", Vector2.ZERO)


# --- art ---

## The parchment and button, or plain stand-ins for a picture not here yet.
func _apply_art() -> void:
    var pad_x := OrientationGuard.text_size(46)
    var pad_y := OrientationGuard.text_size(30)
    var paper := _texture(SHEET_ART)
    var box: StyleBox = null
    if paper != null:
        # The roll at the top left and the torn edges keep their size.
        var art := StyleBoxTexture.new()
        art.texture = paper
        art.texture_margin_left = 78
        art.texture_margin_top = 52
        art.texture_margin_right = 30
        art.texture_margin_bottom = 30
        box = art
    else:
        var flat := StyleBoxFlat.new()
        flat.bg_color = COLOR_PAPER
        flat.border_color = COLOR_PAPER_EDGE
        flat.set_border_width_all(2)
        box = flat
    box.content_margin_left = pad_x
    box.content_margin_right = pad_x
    box.content_margin_top = pad_y
    box.content_margin_bottom = pad_y
    sheet.add_theme_stylebox_override("panel", box)

    var tab := _texture(BUTTON_ART)
    for state in ["normal", "hover", "pressed"]:
        var light: float = {"normal": 1.0, "hover": 1.1, "pressed": 0.88}[state]
        var face: StyleBox = null
        if tab != null:
            var art := StyleBoxTexture.new()
            art.texture = tab
            art.texture_margin_left = 24
            art.texture_margin_right = 24
            art.texture_margin_top = 10
            art.texture_margin_bottom = 10
            art.modulate_color = Color(light, light, light)
            face = art
        else:
            var flat := StyleBoxFlat.new()
            flat.bg_color = Color(COLOR_BUTTON.r * light, COLOR_BUTTON.g * light, COLOR_BUTTON.b * light)
            flat.border_color = COLOR_PAPER_EDGE
            flat.set_border_width_all(1)
            flat.set_corner_radius_all(4)
            face = flat
        face.content_margin_left = 18
        face.content_margin_right = 18
        turn_button.add_theme_stylebox_override(state, face)


## A picture by its served path, null until it lands (_apply_art runs then). One
## that failed is asked for again when the next sheet opens.
func _texture(path: String) -> Texture2D:
    if texture_hook.is_valid():
        return texture_hook.call(path)
    if not _textures.has(path):
        _fetch(path)
    return _textures.get(path)


func _fetch(path: String) -> void:
    if _fetching.has(path) or not is_inside_tree():
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    _fetching[path] = true
    http.request_completed.connect(func(result: int, code: int, _headers, body: PackedByteArray):
        http.queue_free()
        _fetching.erase(path)
        var img := Image.new()
        if result != HTTPRequest.RESULT_SUCCESS or code != 200 or img.load_png_from_buffer(body) != OK:
            push_warning("Story art download failed: %s code=%d" % [path, code])
            return
        _textures[path] = ImageTexture.create_from_image(img)
        _apply_art())
    if http.request(Auth.api_base + path) != OK:
        _fetching.erase(path)
        http.queue_free()
