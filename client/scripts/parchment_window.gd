extends CanvasLayer

## The frame of the dialogs on worn parchment, those with buttons at the bottom. What is the
## same for all of them is here and nowhere else: the sheet and its art, the buttons, the
## cross, the dark behind it, Escape, who has the keyboard, and the sizes on a phone.
##
## What is on the sheet is the window's own. It builds that in _build_contents, from the
## parts here that fit (_head, _ornament, _scroll, _label, _button, _choice) and from its
## own. The story popup (story_panel.gd) and the note for a door (note_panel.gd) do so. Left
## alone, _build_contents makes a window with a title, a cross, pages that scroll, a sentence
## at the foot and buttons: "For your attention"
## (attention_panel.gd) and the village's coordinator (coordinator_panel.gd). Those build
## their pages in _build_pages and _build_buttons, and fill them in _refill and _show_page.
##
## The village's map (village_map_panel.gd) and the credits scroll are no dialogs, and have
## their own paper.
##
## The parchment is operator-managed art served from /tilesets/parchment-ui/ ("Pixel
## Parchment UI Kit" by The Bee's Knees, see the credits scroll), with plain paper until it
## lands.
##
## Texts can hold names from strangers. They go into a Label, never into a RichTextLabel.

signal opened
signal closed

const Art := preload("res://scripts/attention_art.gd")
const GameMenu := preload("res://scripts/game_menu.gd")
const FONT := preload("res://assets/fonts/IMFellEnglish-Regular.ttf")
const ITALIC := preload("res://assets/fonts/IMFellEnglish-Italic.ttf")
const CAPS := preload("res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf")

const SHEET_ART := "/tilesets/parchment-ui/story-sheet.png"
const BUTTON_ART := "/tilesets/parchment-ui/story-button.png"
## The roll at the top left and the torn edges of the sheet, in art px. They keep their
## size when it is stretched.
const SHEET_MARGIN_LEFT := 78
const SHEET_MARGIN_TOP := 52
const SHEET_MARGIN_RIGHT := 30
const SHEET_MARGIN_BOTTOM := 30

## Of the whole sheet, in design px.
const WIDTH := 540
const UPRIGHT_WIDTH := 690.0
const PAD_SIDE := 40
const PAD_TOP := 14
const PAD_BOTTOM := 26
const SCREEN_MARGIN := 12.0
const TITLE := 24
const PICTURE_SIDE := 44
const LINE_HEIGHT := 64.0
## A finger's height upright, where a design px is smaller.
const UPRIGHT_TAP := 80.0
## Frames that a page has to be up before it counts as shown.
const SHOWN_FRAMES := 2

const COLOR_INK := Color(0.20, 0.14, 0.07)
## What was read, and the small print.
const COLOR_FADED := Color(0.43, 0.32, 0.20)
const COLOR_RUBRIC := Color(0.52, 0.13, 0.09)
const COLOR_RULE := Color(0.52, 0.38, 0.23)
## Where the art is not there yet.
const COLOR_PAPER := Color(0.83, 0.72, 0.58)
const COLOR_PAPER_EDGE := Color(0.45, 0.31, 0.17)
const COLOR_BUTTON := Color(0.82, 0.67, 0.44)

## Can the player see this window now? main.gd says no for a hidden browser tab, or
## another window over this one.
var on_screen: Callable = func() -> bool: return true
## The clock, and how far this device's is from UTC, in minutes. A test sets them.
var clock: Callable = Time.get_unix_time_from_system
var bias: Callable = func() -> int: return int(Time.get_time_zone_from_system().get("bias", 0))
## The Texture2D for a served path, or null. A test sets it.
var texture_hook: Callable = Callable()

## A number of the window's own enum of pages.
var page := 0

## What a window can set before super() in its _ready: the width of its sheet, in design
## px, and the room from the edge of the sheet to what is on it (left, top, right, bottom).
var wide := WIDTH
var pads := Vector4(PAD_SIDE, PAD_TOP, PAD_SIDE, PAD_BOTTOM)

var sheet: PanelContainer = null
var back_button: Button = null
var title_label: Label = null
var close_button: Button = null
var when_label: Label = null
var foot_label: Label = null
## Page -> its ScrollContainer. Each keeps its own place while another is shown.
var scrolls: Dictionary = {}

var _root: Control = null
var _column: VBoxContainer = null
## As wide as the cross, so that the title is in the middle.
var _beside: Control = null
## Every button made by _button, for the art and the size.
var _paper_buttons: Array[Button] = []
var _font: Font = null
var _italic: Font = null
var _caps: Font = null
## The pictures by their served path, for all these windows, and the ones on their way.
static var _textures: Dictionary = {}
static var _fetching: Dictionary = {}
## Page -> the rows as they are drawn, to leave them be when nothing changed.
var _drawn: Dictionary = {}
## Frames until what is on the page counts as shown; -1 when it was told.
var _to_tell := -1
## The share of the screen's height at the bottom that the window leaves free.
var _keys_share := 0.0
## The field that had the keyboard when the window came, on a desktop.
var _typing_in: Control = null
## Escape went down on the window and is not up yet.
var _escape_held := false


func _ready() -> void:
    layer = 4
    add_to_group("parchment_windows")
    _font = _with_fallback(FONT)
    _italic = _with_fallback(ITALIC)
    _caps = _with_fallback(CAPS)
    _build_ui()
    visible = false
    set_process(false)
    get_viewport().size_changed.connect(_on_resized)


# --- what each window has of its own ---

## Adds everything that is on the sheet to _column.
func _build_contents() -> void:
    _head()
    when_label = _label("", 16, COLOR_FADED, _italic)
    when_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    _column.add_child(when_label)
    _column.add_child(_ornament())
    _build_pages()
    foot_label = _label("", 15, COLOR_FADED, _italic)
    foot_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    foot_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    _column.add_child(foot_label)
    _build_buttons()
    for words in [title_label, foot_label]:
        _fit_with(words)


## Adds the pages to _column, each in a _scroll.
func _build_pages() -> void:
    pass


## Adds the buttons to _column. One of them is back_button.
func _build_buttons() -> void:
    pass


## Draws the page that is open again, with its texts as they are now.
func _refill() -> void:
    pass


## The page was on the screen.
func _page_shown() -> void:
    pass


## Escape: to the page before this one, or away.
func back() -> void:
    close()


## A press beside the sheet.
func _pressed_beside() -> void:
    close()


## The part that gets lower, and scrolls, when the screen is too low for the whole window,
## and its height when there is room.
func _low_part() -> Control:
    return scrolls.get(page)


func _low_part_height() -> float:
    return scrolls[page].get_child(0).get_combined_minimum_size().y


# --- the frame ---

## Greek and Cyrillic names, which the village's fonts do not have.
func _with_fallback(font: Font) -> Font:
    var out := FontVariation.new()
    out.base_font = font
    out.fallbacks = [ThemeDB.fallback_font]
    return out


func _build_ui() -> void:
    _root = Control.new()
    _root.set_anchors_preset(Control.PRESET_FULL_RECT)
    _root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(_root)
    var dim := ColorRect.new()
    dim.color = Color(0, 0, 0, 0.45)
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    dim.gui_input.connect(_on_backdrop_input)
    _root.add_child(dim)
    var center := CenterContainer.new()
    center.name = "Center"
    center.set_anchors_preset(Control.PRESET_FULL_RECT)
    center.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(center)
    sheet = PanelContainer.new()
    center.add_child(sheet)
    _column = VBoxContainer.new()
    _column.add_theme_constant_override("separation", _px(6))
    sheet.add_child(_column)
    _build_contents()
    _apply_art()


func _on_backdrop_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        _pressed_beside()


# --- parts for the sheet ---

## The title and the cross. The title is in the middle: at the left is the roll of the
## parchment.
func _head() -> void:
    var head := HBoxContainer.new()
    head.add_theme_constant_override("separation", 0)
    _column.add_child(head)
    _beside = Control.new()
    head.add_child(_beside)
    title_label = _label("", TITLE, COLOR_INK, _caps)
    title_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    title_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    title_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    title_label.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    head.add_child(title_label)
    close_button = Button.new()
    close_button.text = "×"
    close_button.flat = true
    close_button.focus_mode = Control.FOCUS_NONE
    close_button.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    close_button.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
    close_button.add_theme_font_override("font", _font)
    close_button.add_theme_font_size_override("font_size", _px(26))
    close_button.add_theme_color_override("font_color", COLOR_INK)
    for state in ["font_hover_color", "font_pressed_color"]:
        close_button.add_theme_color_override(state, COLOR_RUBRIC)
    close_button.pressed.connect(close)
    head.add_child(close_button)


## Every button on parchment is made here, and gets its look in _apply_art.
func _button(act: Callable, words := "") -> Button:
    var button := Button.new()
    button.text = words
    button.focus_mode = Control.FOCUS_NONE
    button.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    button.add_theme_font_override("font", _font)
    button.add_theme_font_size_override("font_size", _px(18))
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        button.add_theme_color_override(state, COLOR_INK)
    button.add_theme_color_override("font_disabled_color", Color(COLOR_INK, 0.45))
    button.pressed.connect(act)
    _paper_buttons.append(button)
    return button


## One of several words of which one can be chosen: written on the paper, with a line under
## it, and shaded when it is the one. The group sees to it that it is only one.
func _choice(words: String, group: ButtonGroup) -> Button:
    var choice := Button.new()
    choice.text = words
    choice.toggle_mode = true
    choice.button_group = group
    choice.focus_mode = Control.FOCUS_NONE
    choice.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    choice.custom_minimum_size.y = _tap() - 6.0
    choice.add_theme_font_override("font", _font)
    choice.add_theme_font_size_override("font_size", _px(16))
    choice.add_theme_color_override("font_color", COLOR_FADED)
    for state in ["font_hover_color", "font_pressed_color", "font_hover_pressed_color"]:
        choice.add_theme_color_override(state, COLOR_INK)
    var plain := StyleBoxFlat.new()
    plain.bg_color = Color(COLOR_RULE, 0.0)
    plain.border_color = Color(COLOR_FADED, 0.45)
    plain.border_width_bottom = 1
    plain.content_margin_left = 8
    plain.content_margin_right = 8
    var chosen := plain.duplicate()
    chosen.bg_color = Color(COLOR_RULE, 0.25)
    chosen.border_color = COLOR_INK
    chosen.border_width_bottom = 2
    chosen.corner_radius_top_left = 4
    chosen.corner_radius_top_right = 4
    for state in ["normal", "hover"]:
        choice.add_theme_stylebox_override(state, plain)
    for state in ["pressed", "hover_pressed"]:
        choice.add_theme_stylebox_override(state, chosen)
    return choice


## A printer's rule: two lines and a diamond. reach is from the middle to an end.
func _ornament(reach := 110, height := 16) -> Control:
    var rule := Control.new()
    rule.custom_minimum_size.y = _px(height)
    rule.mouse_filter = Control.MOUSE_FILTER_IGNORE
    rule.draw.connect(func() -> void:
        var k := _px(10) / 10.0
        var c := rule.size / 2.0
        rule.draw_line(c - Vector2(reach, 0) * k, c - Vector2(10, 0) * k, COLOR_RULE, k)
        rule.draw_line(c + Vector2(10, 0) * k, c + Vector2(reach, 0) * k, COLOR_RULE, k)
        rule.draw_colored_polygon(PackedVector2Array([c + Vector2(0, -4) * k, c + Vector2(5, 0) * k,
            c + Vector2(0, 4) * k, c + Vector2(-5, 0) * k]), COLOR_RULE))
    return rule


func _rows() -> VBoxContainer:
    var rows := VBoxContainer.new()
    rows.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    rows.add_theme_constant_override("separation", 0)
    return rows


func _scroll(of_page: int, inner: Control) -> ScrollContainer:
    var scroll := ScrollContainer.new()
    scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    scroll.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    scroll.add_child(inner)
    # In ink: the bar of the theme is made for the dark windows.
    var bar := scroll.get_v_scroll_bar()
    bar.add_theme_stylebox_override("scroll", _bar_box(Color(COLOR_RULE, 0.25)))
    for part in ["grabber", "grabber_highlight", "grabber_pressed"]:
        bar.add_theme_stylebox_override(part, _bar_box(COLOR_RULE))
    _fit_with(inner)
    scrolls[of_page] = scroll
    return scroll


## The height of wrapped words is known only once they are laid out: the window fits itself
## to the screen again then.
func _fit_with(part: Control) -> void:
    part.minimum_size_changed.connect(func() -> void: _fit_height.call_deferred())


func _bar_box(color: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = color
    box.set_corner_radius_all(3)
    box.content_margin_left = 3
    box.content_margin_right = 3
    return box


# --- open and close ---

## Shows the window on a page.
func _open_on(which: int) -> void:
    _come_up()
    _show_page(which)


func _come_up() -> void:
    if visible:
        return
    visible = true
    set_process(true)
    # Else what the player types goes, unseen, into the talk box under the window.
    _typing_in = get_viewport().gui_get_focus_owner()
    if _typing_in != null:
        _typing_in.release_focus()
    opened.emit()
    _apply_art()


func close() -> void:
    if not visible:
        return
    visible = false
    set_process(false)
    _to_tell = -1
    # Not on a touch screen: there the focus would raise the keyboard.
    if is_instance_valid(_typing_in) and _typing_in.is_visible_in_tree() and not OrientationGuard.is_touch():
        _typing_in.grab_focus()
    _typing_in = null
    closed.emit()


## Logout: the login form has the keyboard now.
func reset() -> void:
    _typing_in = null
    close()


func is_open() -> bool:
    return visible


## _input, not _unhandled_input: a stall's window under this one closes on Escape
## too, and would be asked first.
func _input(event: InputEvent) -> void:
    if not event is InputEventKey or event.keycode != KEY_ESCAPE:
        return
    if event.pressed and not event.echo:
        # Not when another window lies over this one: then it is meant for that.
        _escape_held = visible and on_screen.call()
    # The rest of a press that began here stays here, though it closed the window.
    if not _escape_held:
        return
    get_viewport().set_input_as_handled()
    if not event.pressed:
        _escape_held = false
    elif not event.echo:
        back()


# --- the pages ---

## The page alone, at its own place. A window sets its title and buttons and fills it.
func _show_page(which: int) -> void:
    page = which
    for of_page in scrolls:
        scrolls[of_page].visible = of_page == page
    _to_tell = SHOWN_FRAMES


func _process(_delta: float) -> void:
    if _to_tell < 0 or not on_screen.call():
        return
    _to_tell -= 1
    if _to_tell < 0:
        _page_shown()


## Clears the page for new rows, or says that it shows these already.
func _redraw(of_page: int, box: VBoxContainer, rows: Array) -> bool:
    if _drawn.has(of_page) and _drawn[of_page] == rows:
        return false
    # A copy: a row can be changed in place.
    _drawn[of_page] = rows.duplicate(true)
    for child in box.get_children():
        box.remove_child(child)
        child.queue_free()
    return true


# --- the lines ---

## A line has no box, only a thin rule under it. One that can be pressed gets darker
## under the pointer.
func _line(height: float, opens: Callable) -> PanelContainer:
    var line := PanelContainer.new()
    line.custom_minimum_size.y = _line_height(height)
    var still := _line_box(Color(COLOR_RULE, 0.0))
    line.add_theme_stylebox_override("panel", still)
    line.set_meta("opens", opens.is_valid())
    if not opens.is_valid():
        # The list gets the touches, so that a finger here scrolls it.
        line.mouse_filter = Control.MOUSE_FILTER_PASS
        return line
    PeriodTheme.on_tap(line, opens)
    var lit := _line_box(Color(COLOR_RULE, 0.22))
    line.mouse_entered.connect(func() -> void: line.add_theme_stylebox_override("panel", lit))
    line.mouse_exited.connect(func() -> void: line.add_theme_stylebox_override("panel", still))
    return line


func _line_box(fill: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = fill
    box.border_color = Color(COLOR_RULE, 0.45)
    box.border_width_bottom = 1
    box.content_margin_left = _px(6)
    box.content_margin_right = _px(6)
    box.content_margin_top = _px(4)
    box.content_margin_bottom = _px(4)
    return box


func _words() -> VBoxContainer:
    var words := VBoxContainer.new()
    words.alignment = BoxContainer.ALIGNMENT_CENTER
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    words.add_theme_constant_override("separation", 0)
    words.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return words


## The time stands on the lower line, so that the title has the whole width. mark comes
## before it, or null.
func _under(text: Label, when: String, mark: Control = null) -> HBoxContainer:
    var under := HBoxContainer.new()
    under.add_theme_constant_override("separation", _px(8))
    under.mouse_filter = Control.MOUSE_FILTER_IGNORE
    text.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    under.add_child(text)
    if mark != null:
        under.add_child(mark)
    var time := _label(when, 14, COLOR_FADED, _italic)
    time.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
    under.add_child(time)
    return under


func _picture(kind: String, side: int) -> TextureRect:
    var picture := TextureRect.new()
    # The files have room round the thing for the glow.
    var cut := AtlasTexture.new()
    cut.atlas = Art.picture(kind)
    cut.region = Rect2(Vector2.ONE * (Art.SIDE - Art.LONG) / 2.0, Vector2.ONE * Art.LONG)
    picture.texture = cut
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    picture.custom_minimum_size = Vector2.ONE * _px(side)
    picture.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return picture


func _sentence(words: String) -> Label:
    var label := _label(words, 18, COLOR_INK, _italic)
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.custom_minimum_size.y = _px(60)
    return label


func _one_line(label: Label) -> Label:
    label.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
    return label


## All of it: a line that opens nothing has no other place to be read.
func _wrapped(label: Label) -> Label:
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    return label


func _centred(words: String, size: int, color := COLOR_INK, font: Font = null) -> Label:
    var label := _wrapped(_label(words, size, color, font))
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    return label


func _label(words: String, font_size: int, color: Color, font: Font = null) -> Label:
    var label := Label.new()
    label.text = words
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    label.add_theme_font_override("font", font if font != null else _font)
    label.add_theme_font_size_override("font_size", _px(font_size))
    label.add_theme_color_override("font_color", color)
    return label


# --- sizes ---

func _px(design: int) -> int:
    return OrientationGuard.text_size(design)


func _tap() -> float:
    return UPRIGHT_TAP if OrientationGuard.is_upright() else PeriodTheme.TAP_H


func _line_height(design: float) -> float:
    return maxf(_px(int(design)), _tap())


## The screen was turned or resized: the lines have other heights.
func _on_resized() -> void:
    _drawn = {}
    if visible:
        _fit()
        _refill()


func _fit() -> void:
    var bar: float = OrientationGuard.top_bar_height()
    var center: Control = _root.get_node("Center")
    center.offset_top = bar
    center.anchor_bottom = 1.0 - _keys_share
    var most: float = UPRIGHT_WIDTH if OrientationGuard.is_upright() else float(_px(wide))
    sheet.custom_minimum_size.x = minf(most, get_viewport().get_visible_rect().size.x - 2.0 * SCREEN_MARGIN)
    var tap := _tap()
    if close_button != null:
        close_button.custom_minimum_size = Vector2.ONE * tap
        _beside.custom_minimum_size.x = tap
    for button in _paper_buttons:
        button.custom_minimum_size = Vector2(_px(150), maxf(tap, _px(46)))
    _fit_height.call_deferred()


## The window is as tall as what is on it, until the screen is full. Then one part gives way.
func _fit_height() -> void:
    if not visible:
        return
    var part := _low_part()
    var others := sheet.get_combined_minimum_size().y - part.get_combined_minimum_size().y
    var room := get_viewport().get_visible_rect().size.y * (1.0 - _keys_share) - OrientationGuard.top_bar_height() - 2.0 * SCREEN_MARGIN - others
    part.custom_minimum_size.y = maxf(minf(_low_part_height(), room), _px(40))
    # Wrapped words that have just come are very high until they are laid out. The sheet and
    # the container round it grow with them, and do not get smaller again by themselves. An
    # offset that is set makes the container take its size from its anchors again.
    var center: Container = sheet.get_parent()
    center.offset_bottom = 1.0
    center.offset_bottom = 0.0
    center.queue_sort()


# --- the parchment ---

## The parchment and the buttons, or plain stand-ins for a picture not here yet.
func _apply_art() -> void:
    var paper := _texture(SHEET_ART)
    var box: StyleBox = null
    if paper != null:
        var art := StyleBoxTexture.new()
        art.texture = paper
        art.texture_margin_left = SHEET_MARGIN_LEFT
        art.texture_margin_top = SHEET_MARGIN_TOP
        art.texture_margin_right = SHEET_MARGIN_RIGHT
        art.texture_margin_bottom = SHEET_MARGIN_BOTTOM
        box = art
    else:
        var flat := StyleBoxFlat.new()
        flat.bg_color = COLOR_PAPER
        flat.border_color = COLOR_PAPER_EDGE
        flat.set_border_width_all(2)
        box = flat
    box.content_margin_left = pads.x
    box.content_margin_top = pads.y
    box.content_margin_right = pads.z
    box.content_margin_bottom = pads.w
    sheet.add_theme_stylebox_override("panel", box)

    var tab := _texture(BUTTON_ART)
    var lights := {"normal": 1.0, "hover": 1.1, "pressed": 0.88, "disabled": 1.0}
    for state in lights:
        var light: float = lights[state]
        var face: StyleBox = null
        if tab != null:
            var art := StyleBoxTexture.new()
            art.texture = tab
            art.texture_margin_left = 24
            art.texture_margin_right = 24
            art.texture_margin_top = 10
            art.texture_margin_bottom = 10
            art.modulate_color = Color(light, light, light, 0.5 if state == "disabled" else 1.0)
            face = art
        else:
            var flat := StyleBoxFlat.new()
            var fill: Color = COLOR_BUTTON
            flat.bg_color = Color(fill.r * light, fill.g * light, fill.b * light, 0.5 if state == "disabled" else 1.0)
            flat.border_color = COLOR_PAPER_EDGE
            flat.set_border_width_all(1)
            flat.set_corner_radius_all(4)
            face = flat
        for button in _paper_buttons:
            button.add_theme_stylebox_override(state, face)


## A picture by its served path, null until it lands. All the windows share the pictures. The
## first window that is built asks for them, so they are there when one is opened. One that
## failed is asked for again when a window opens.
func _texture(path: String) -> Texture2D:
    if texture_hook.is_valid():
        return texture_hook.call(path)
    if not _textures.has(path):
        _fetch_art(path)
    return _textures.get(path)


func _fetch_art(path: String) -> void:
    if _fetching.has(path) or not is_inside_tree():
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = 15.0
    add_child(http)
    _fetching[path] = true
    # Also when this window is freed before the answer: else nobody asks again.
    http.tree_exited.connect(func() -> void: _fetching.erase(path))
    http.request_completed.connect(func(result: int, code: int, _headers, body: PackedByteArray) -> void:
        http.queue_free()
        _art_landed(path, code if result == HTTPRequest.RESULT_SUCCESS else 0, body))
    if http.request(Auth.api_base + path) != OK:
        http.queue_free()


func _art_landed(path: String, code: int, png: PackedByteArray) -> void:
    var img := Image.new()
    if code != 200 or img.load_png_from_buffer(png) != OK:
        push_warning("Parchment download failed: %s code=%d" % [path, code])
        return
    _textures[path] = ImageTexture.create_from_image(img)
    get_tree().call_group("parchment_windows", "_apply_art")


# --- the time ---

func _when(entry: Dictionary) -> String:
    return ago(str(entry.get("at", "")), clock.call(), bias.call())


## "4 hours ago", "yesterday", "3 days ago", or the date when it was a week ago or
## more. at is the engine's time (UTC), now is Unix time, bias_minutes the zone.
static func ago(at: String, now: float, bias_minutes: int) -> String:
    var then := Time.get_unix_time_from_datetime_string(at) if at != "" else 0
    if then <= 0:
        return ""
    var minutes := int((now - then) / 60.0)
    if minutes < 1:
        return "just now"
    if minutes < 60:
        return "a minute ago" if minutes == 1 else "%d minutes ago" % minutes
    var local := then + bias_minutes * 60
    var days := floori((now + bias_minutes * 60) / 86400.0) - floori(local / 86400.0)
    if days == 0 or minutes < 6 * 60:
        var hours := int(minutes / 60.0)
        return "an hour ago" if hours == 1 else "%d hours ago" % hours
    if days == 1:
        return "yesterday"
    if days < 7:
        return "%d days ago" % days
    if days < 330:
        return GameMenu.date_line(Time.get_date_string_from_unix_time(local))
    return "long ago"
