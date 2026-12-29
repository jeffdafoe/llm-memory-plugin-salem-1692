extends CanvasLayer

## The window "For your attention" (LLM-1642): what needs the player, one line for
## each thing, like the notifications of a phone. A press on a line opens the thing.
## His letters are one of the lines and open in this window too: first the list of
## them, then one letter with its whole text.
##
## attention.gd holds the list and the letters and talks to the engine; this shows
## them, and says what was really on the screen (`on_screen`), because only that
## counts as seen or read.
##
## It lies on the worn parchment of the story popup (story_panel.gd): operator-managed
## art served from /tilesets/parchment-ui/, with plain paper until it lands.
##
## Titles and texts can hold names from strangers. They go into a Label, never into
## a RichTextLabel.

signal opened
signal closed
## A line that opens a place: show this tile.
signal place_pressed(tile: Vector2i)

const Art := preload("res://scripts/attention_art.gd")
const GameMenu := preload("res://scripts/game_menu.gd")
const StoryPanel := preload("res://scripts/story_panel.gd")
const FONT := preload("res://assets/fonts/IMFellEnglish-Regular.ttf")
const ITALIC := preload("res://assets/fonts/IMFellEnglish-Italic.ttf")
const CAPS := preload("res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf")
const ICONS := preload("res://assets/fonts/lucide.ttf")
const ICON_KEPT := 0xE060     # bookmark

enum Page { LIST, LETTERS, LETTER }

## Of the whole sheet, in design px.
const WIDTH := 540
const UPRIGHT_WIDTH := 690.0
const PAD_SIDE := 40
const PAD_TOP := 14
const PAD_BOTTOM := 26
const SCREEN_MARGIN := 12.0
const TITLE := 24
## A letter's title can be long.
const LETTER_TITLE := 20
const PICTURE_SIDE := 44
const LETTER_PICTURE_SIDE := 32
const LINE_HEIGHT := 64.0
const LETTER_LINE_HEIGHT := 56.0
## A finger's height upright, where a design px is smaller.
const UPRIGHT_TAP := 80.0
## Frames that a page has to be up before it counts as shown.
const SHOWN_FRAMES := 2

const COLOR_INK := Color(0.20, 0.14, 0.07)
## What was read, and the small print.
const COLOR_FADED := Color(0.43, 0.32, 0.20)
const COLOR_RUBRIC := Color(0.52, 0.13, 0.09)
const COLOR_RULE := Color(0.52, 0.38, 0.23)
## How much of its picture a letter has that was read.
const READ_PICTURE := 0.45

## The list and the letters (attention.gd), set before the window is in the tree.
var attention: Node = null
## Can the player see this window now? main.gd says no for a hidden browser tab, or
## another window over this one.
var on_screen: Callable = func() -> bool: return true
## The clock, and how far this device's is from UTC, in minutes. A test sets them.
var clock: Callable = Time.get_unix_time_from_system
var bias: Callable = func() -> int: return int(Time.get_time_zone_from_system().get("bias", 0))
## The Texture2D for a served path, or null. A test sets it.
var texture_hook: Callable = Callable()

var page := Page.LIST
## The open letter, as it was last told. It stays on the screen when it is pushed out.
var letter: Dictionary = {}
var letter_gone := false

var sheet: PanelContainer = null
var back_button: Button = null
var title_label: Label = null
var close_button: Button = null
var when_label: Label = null
var line_rows: VBoxContainer = null
var letter_rows: VBoxContainer = null
var body_label: Label = null
var foot_label: Label = null
var keep_button: Button = null
## Page -> its ScrollContainer. Each keeps its own place while another is shown.
var scrolls: Dictionary = {}

var _root: Control = null
var _column: VBoxContainer = null
## As wide as the cross, so that the title is in the middle.
var _beside: Control = null
var _font: Font = null
var _italic: Font = null
var _caps: Font = null
var _fetching: Dictionary = {}
## Page -> the rows as they are drawn, to leave them be when nothing changed.
var _drawn: Dictionary = {}
## The place in the letters that is kept while new lines are laid out, and which
## asking for it counts.
var _kept_place: Array = []
var _places_asked := 0
var _refused := ""
## Frames until what is on the page counts as shown; -1 when it was told.
var _to_tell := -1
## The field that had the keyboard when the window came, on a desktop.
var _typing_in: Control = null
## Escape went down on the window and is not up yet.
var _escape_held := false


func _ready() -> void:
    layer = 4
    _font = _with_fallback(FONT)
    _italic = _with_fallback(ITALIC)
    _caps = _with_fallback(CAPS)
    _build_ui()
    visible = false
    set_process(false)
    get_viewport().size_changed.connect(_on_resized)
    attention.changed.connect(_on_changed)
    attention.letters_changed.connect(_on_letters_changed)
    attention.keep_refused.connect(_on_keep_refused)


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
    dim.gui_input.connect(func(event: InputEvent) -> void:
        if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
            close())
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

    # The title is in the middle: at the left is the roll of the parchment.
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
    when_label = _label("", 16, COLOR_FADED, _italic)
    when_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    _column.add_child(when_label)
    _column.add_child(_ornament())

    line_rows = _rows()
    _column.add_child(_scroll(Page.LIST, line_rows))
    letter_rows = _rows()
    _column.add_child(_scroll(Page.LETTERS, letter_rows))
    body_label = _label("", 19, COLOR_INK)
    body_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    body_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    var margins := StyleBoxEmpty.new()
    margins.content_margin_left = _px(10)
    margins.content_margin_right = _px(10)
    margins.content_margin_bottom = _px(12)
    body_label.add_theme_stylebox_override("normal", margins)
    _column.add_child(_scroll(Page.LETTER, body_label))

    foot_label = _label("", 15, COLOR_FADED, _italic)
    foot_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    foot_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    _column.add_child(foot_label)
    var buttons := HBoxContainer.new()
    buttons.alignment = BoxContainer.ALIGNMENT_CENTER
    buttons.add_theme_constant_override("separation", _px(16))
    _column.add_child(buttons)
    back_button = _button(back)
    buttons.add_child(back_button)
    keep_button = _button(func() -> void:
        _refused = ""
        attention.keep_letter(str(letter.get("id", "")), not bool(letter.get("kept", false))))
    buttons.add_child(keep_button)
    for words in [title_label, foot_label]:
        words.minimum_size_changed.connect(func() -> void: _fit_height.call_deferred())
    _apply_art()


func _button(act: Callable) -> Button:
    var button := Button.new()
    button.focus_mode = Control.FOCUS_NONE
    button.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    button.add_theme_font_override("font", _font)
    button.add_theme_font_size_override("font_size", _px(18))
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        button.add_theme_color_override(state, COLOR_INK)
    button.add_theme_color_override("font_disabled_color", Color(COLOR_INK, 0.45))
    button.pressed.connect(act)
    return button


## A printer's rule: two lines and a diamond, as in the story popup.
func _ornament() -> Control:
    var rule := Control.new()
    rule.custom_minimum_size.y = _px(16)
    rule.mouse_filter = Control.MOUSE_FILTER_IGNORE
    rule.draw.connect(func() -> void:
        var k := _px(10) / 10.0
        var c := rule.size / 2.0
        rule.draw_line(c - Vector2(110, 0) * k, c - Vector2(10, 0) * k, COLOR_RULE, k)
        rule.draw_line(c + Vector2(10, 0) * k, c + Vector2(110, 0) * k, COLOR_RULE, k)
        rule.draw_colored_polygon(PackedVector2Array([c + Vector2(0, -4) * k, c + Vector2(5, 0) * k,
            c + Vector2(0, 4) * k, c + Vector2(-5, 0) * k]), COLOR_RULE))
    return rule


func _rows() -> VBoxContainer:
    var rows := VBoxContainer.new()
    rows.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    rows.add_theme_constant_override("separation", 0)
    return rows


func _scroll(of_page: Page, inner: Control) -> ScrollContainer:
    var scroll := ScrollContainer.new()
    scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    scroll.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    scroll.add_child(inner)
    # In ink: the bar of the theme is made for the dark windows.
    var bar := scroll.get_v_scroll_bar()
    bar.add_theme_stylebox_override("scroll", _bar_box(Color(COLOR_RULE, 0.25)))
    for part in ["grabber", "grabber_highlight", "grabber_pressed"]:
        bar.add_theme_stylebox_override(part, _bar_box(COLOR_RULE))
    # The height of wrapped words is known once they are laid out.
    inner.minimum_size_changed.connect(func() -> void: _fit_height.call_deferred())
    scrolls[of_page] = scroll
    return scroll


func _bar_box(color: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = color
    box.set_corner_radius_all(3)
    box.content_margin_left = 3
    box.content_margin_right = 3
    return box


# --- open and close ---

func open() -> void:
    if visible or not attention.known:
        return
    visible = true
    set_process(true)
    # Else what the player types goes, unseen, into the talk box under the window.
    _typing_in = get_viewport().gui_get_focus_owner()
    if _typing_in != null:
        _typing_in.release_focus()
    opened.emit()
    _apply_art()
    _show_page(Page.LIST)


func close() -> void:
    if not visible:
        return
    visible = false
    set_process(false)
    _to_tell = -1
    letter = {}
    attention.close_letters()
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


## From a letter to the letters, and from them to the list.
func back() -> void:
    match page:
        Page.LETTER:
            _show_page(Page.LETTERS)
        Page.LETTERS:
            attention.close_letters()
            _show_page(Page.LIST)
        _:
            close()


func show_letters() -> void:
    attention.open_letters()
    scrolls[Page.LETTERS].scroll_vertical = 0
    _show_page(Page.LETTERS)


func show_letter(id: String) -> void:
    var one: Dictionary = attention.letter(id)
    if one.is_empty():
        return
    letter = one
    letter_gone = false
    _refused = ""
    scrolls[Page.LETTER].scroll_vertical = 0
    _show_page(Page.LETTER)


## What a line opens, or an invalid Callable: then it cannot be pressed. A new kind
## of thing is connected here.
## LLM-1638: "join_requests" opens the window with the requests.
func _opens(target) -> Callable:
    if not target is Dictionary:
        return Callable()
    match str(target.get("what", "")):
        "letters":
            return show_letters
        "place":
            if target.get("x") != null and target.get("y") != null:
                var tile := Vector2i(int(target["x"]), int(target["y"]))
                return func() -> void: place_pressed.emit(tile)
    return Callable()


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


# --- what was shown ---

func _process(_delta: float) -> void:
    if page == Page.LETTER and keep_button.disabled == attention.can_keep():
        _fill_foot()
    if _to_tell < 0 or not on_screen.call():
        return
    _to_tell -= 1
    if _to_tell >= 0:
        return
    match page:
        Page.LIST:
            attention.list_shown()
        Page.LETTERS:
            attention.letters_shown()
        Page.LETTER:
            attention.read_letter(str(letter.get("id", "")))


# --- the pages ---

func _on_changed() -> void:
    if not visible:
        return
    if not attention.known:
        close()
        return
    if page == Page.LIST:
        _fill_list()
    # Something new can have come into a line that looks the same.
    if page != Page.LETTER:
        _to_tell = SHOWN_FRAMES


func _on_letters_changed() -> void:
    if not visible:
        return
    if page == Page.LETTERS:
        _fill_letters()
    elif page == Page.LETTER:
        var now: Dictionary = attention.letter(str(letter.get("id", "")))
        letter_gone = now.is_empty()
        if not letter_gone:
            letter = now
        _fill_foot()


func _on_keep_refused(id: String, sentence: String) -> void:
    if visible and page == Page.LETTER and id == str(letter.get("id", "")):
        _refused = sentence
        _fill_foot()


func _show_page(which: Page) -> void:
    page = which
    _kept_place = []
    _places_asked += 1
    for of_page in scrolls:
        scrolls[of_page].visible = of_page == page
    foot_label.visible = page == Page.LETTER
    keep_button.visible = page == Page.LETTER
    when_label.visible = page == Page.LETTER
    back_button.visible = page != Page.LIST
    back_button.text = "All letters" if page == Page.LETTER else "Back"
    title_label.add_theme_font_size_override("font_size", _px(LETTER_TITLE if page == Page.LETTER else TITLE))
    _fit()
    match page:
        Page.LIST:
            title_label.text = "For your attention"
            _fill_list()
        Page.LETTERS:
            title_label.text = "Your letters"
            _fill_letters()
        Page.LETTER:
            title_label.text = str(letter.get("title", ""))
            when_label.text = _when(letter)
            body_label.text = str(letter.get("body", ""))
            _fill_foot()
    _to_tell = SHOWN_FRAMES


func _fill_list() -> void:
    var rows: Array = attention.lines.map(func(line: Dictionary) -> Dictionary:
        return {"kind": str(line.get("kind", "")), "title": str(line.get("title", "")), "text": str(line.get("text", "")),
            "waits": bool(line.get("waits", false)), "opens": line.get("opens"), "when": _when(line)})
    if not _redraw(Page.LIST, line_rows, rows):
        return
    for row in rows:
        line_rows.add_child(_thing(row))
    if rows.is_empty():
        line_rows.add_child(_sentence("Nothing needs your attention."))


func _fill_letters() -> void:
    var words := ""
    if attention.letters_failed:
        words = "Your letters could not be fetched. Trying again."
    elif not attention.letters_known:
        words = "Fetching your letters."
    elif attention.letters.is_empty():
        words = "You have no letters."
    # Not while they are on the way: those of the last time may be older.
    var rows: Array = [words] if words != "" else attention.letters.map(func(one: Dictionary) -> Dictionary:
        return {"id": str(one.get("id", "")), "title": str(one.get("title", "")), "body": str(one.get("body", "")),
            "read": bool(one.get("read", false)), "kept": bool(one.get("kept", false)), "when": _when(one)})
    var anchors := _anchors()
    if not _redraw(Page.LETTERS, letter_rows, rows):
        return
    if words != "":
        letter_rows.add_child(_sentence(words))
        return
    for row in rows:
        letter_rows.add_child(_letter_line(row))
    _stay_at(anchors)
    _to_tell = SHOWN_FRAMES


## The letters from the top of what shows on, each with how far it is scrolled past;
## [] at the top of the list.
func _anchors() -> Array:
    # The last new lines have no places yet: what was kept for them counts still.
    if not _kept_place.is_empty():
        return _kept_place
    var at: int = scrolls[Page.LETTERS].scroll_vertical
    if at <= 0:
        return []
    return letter_rows.get_children().filter(func(row: Control) -> bool:
        return row.has_meta("id") and row.position.y + row.size.y > at).map(func(row: Control) -> Dictionary:
            return {"id": row.get_meta("id"), "past": at - row.position.y})


## New letters come in at the top: what the player looks at stays where it is.
func _stay_at(anchors: Array) -> void:
    if anchors.is_empty():
        return
    _kept_place = anchors
    _places_asked += 1
    var asked := _places_asked
    # The new lines have their places once they are laid out.
    await get_tree().process_frame
    if asked != _places_asked:
        return
    _kept_place = []
    var rows := {}
    for row in letter_rows.get_children():
        rows[row.get_meta("id", "")] = row
    for anchor in anchors:
        # The first of them can have been pushed out.
        if rows.has(anchor["id"]):
            scrolls[Page.LETTERS].scroll_vertical = roundi(rows[anchor["id"]].position.y + anchor["past"])
            return


## Clears the page for new rows, or says that it shows these already.
func _redraw(of_page: Page, box: VBoxContainer, rows: Array) -> bool:
    if _drawn.has(of_page) and _drawn[of_page] == rows:
        return false
    # A copy: the letters are marked as read in place.
    _drawn[of_page] = rows.duplicate(true)
    for child in box.get_children():
        box.remove_child(child)
        child.queue_free()
    return true


func _fill_foot() -> void:
    var kept := bool(letter.get("kept", false))
    keep_button.visible = not letter_gone
    keep_button.text = "Let it go" if kept else "Keep"
    keep_button.disabled = not attention.can_keep()
    foot_label.add_theme_color_override("font_color", COLOR_RUBRIC if _refused != "" else COLOR_FADED)
    if letter_gone:
        foot_label.text = "This letter is no longer among your letters."
    elif _refused != "":
        foot_label.text = _refused
    elif attention.asleep.call():
        foot_label.text = "You are asleep. You can keep a letter when you are awake."
    elif kept:
        foot_label.text = "You keep this letter. It stays until you let it go."
    else:
        foot_label.text = "When you have too many letters, the oldest go. A letter that you keep stays."


# --- the lines ---

## One thing that needs the player: its picture, what it is, and since when.
func _thing(row: Dictionary) -> Control:
    var line := _line(LINE_HEIGHT, _opens(row["opens"]))
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", _px(12))
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(box)
    box.add_child(_picture(row["kind"], PICTURE_SIDE))
    var words := _words()
    box.add_child(words)
    words.add_child(_wrapped(_label(row["title"], 19, COLOR_INK if row["waits"] else COLOR_FADED)))
    words.add_child(_under(_wrapped(_label(row["text"], 15, COLOR_FADED)), row["when"], false))
    return line


## A letter in the list: dark ink until it was read, then faded.
func _letter_line(row: Dictionary) -> Control:
    var line := _line(LETTER_LINE_HEIGHT, show_letter.bind(row["id"]))
    line.set_meta("id", row["id"])
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", _px(12))
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(box)
    var picture := _picture("letters", LETTER_PICTURE_SIDE)
    if row["read"]:
        picture.modulate.a = READ_PICTURE
    box.add_child(picture)
    var words := _words()
    box.add_child(words)
    words.add_child(_one_line(_label(row["title"], 18, COLOR_FADED if row["read"] else COLOR_INK)))
    # The first words of it, on one line.
    var text := _one_line(_label(" ".join(row["body"].left(160).split("\n", false)), 14, COLOR_FADED))
    words.add_child(_under(text, row["when"], row["kept"]))
    return line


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


## The time stands on the lower line, so that the title has the whole width.
func _under(text: Label, when: String, kept: bool) -> HBoxContainer:
    var under := HBoxContainer.new()
    under.add_theme_constant_override("separation", _px(8))
    under.mouse_filter = Control.MOUSE_FILTER_IGNORE
    text.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    under.add_child(text)
    if kept:
        var mark := _label(String.chr(ICON_KEPT), 14, COLOR_RUBRIC, ICONS)
        mark.name = "Kept"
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
    if not visible:
        return
    _fit()
    if page == Page.LIST:
        _fill_list()
    elif page == Page.LETTERS:
        _fill_letters()


func _fit() -> void:
    var bar: float = OrientationGuard.top_bar_height()
    _root.get_node("Center").offset_top = bar
    var wide: float = UPRIGHT_WIDTH if OrientationGuard.is_upright() else float(_px(WIDTH))
    sheet.custom_minimum_size.x = minf(wide, get_viewport().get_visible_rect().size.x - 2.0 * SCREEN_MARGIN)
    var tap := _tap()
    close_button.custom_minimum_size = Vector2.ONE * tap
    _beside.custom_minimum_size.x = tap
    for button in [back_button, keep_button]:
        button.custom_minimum_size = Vector2(_px(150), maxf(tap, _px(46)))
    _fit_height.call_deferred()


## The page is as tall as what is on it, until the screen is full. Then it scrolls.
func _fit_height() -> void:
    if not visible:
        return
    var scroll: ScrollContainer = scrolls[page]
    var others := sheet.get_combined_minimum_size().y - scroll.get_combined_minimum_size().y
    var room := get_viewport().get_visible_rect().size.y - OrientationGuard.top_bar_height() - 2.0 * SCREEN_MARGIN - others
    var inner: Control = scroll.get_child(0)
    scroll.custom_minimum_size.y = maxf(minf(inner.get_combined_minimum_size().y, room), _px(40))


# --- the parchment ---

## The parchment and the buttons, or plain stand-ins for a picture not here yet.
func _apply_art() -> void:
    var paper := _texture(StoryPanel.SHEET_ART)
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
        flat.bg_color = StoryPanel.COLOR_PAPER
        flat.border_color = StoryPanel.COLOR_PAPER_EDGE
        flat.set_border_width_all(2)
        box = flat
    box.content_margin_left = PAD_SIDE
    box.content_margin_right = PAD_SIDE
    box.content_margin_top = PAD_TOP
    box.content_margin_bottom = PAD_BOTTOM
    sheet.add_theme_stylebox_override("panel", box)

    var tab := _texture(StoryPanel.BUTTON_ART)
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
            var fill: Color = StoryPanel.COLOR_BUTTON
            flat.bg_color = Color(fill.r * light, fill.g * light, fill.b * light, 0.5 if state == "disabled" else 1.0)
            flat.border_color = StoryPanel.COLOR_PAPER_EDGE
            flat.set_border_width_all(1)
            flat.set_corner_radius_all(4)
            face = flat
        for button in [back_button, keep_button]:
            button.add_theme_stylebox_override(state, face)


## A picture by its served path, null until it lands (_apply_art runs then). The
## story popup has the same ones, and one that it has fetched is not fetched again.
func _texture(path: String) -> Texture2D:
    if texture_hook.is_valid():
        return texture_hook.call(path)
    if not StoryPanel._textures.has(path):
        _fetch(path)
    return StoryPanel._textures.get(path)


func _fetch(path: String) -> void:
    if _fetching.has(path) or not is_inside_tree() or not visible:
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = 15.0
    add_child(http)
    _fetching[path] = true
    http.request_completed.connect(func(result: int, code: int, _headers, body: PackedByteArray) -> void:
        http.queue_free()
        _fetching.erase(path)
        var img := Image.new()
        if result != HTTPRequest.RESULT_SUCCESS or code != 200 or img.load_png_from_buffer(body) != OK:
            push_warning("Parchment download failed: %s code=%d" % [path, code])
            return
        StoryPanel._textures[path] = ImageTexture.create_from_image(img)
        _apply_art())
    if http.request(Auth.api_base + path) != OK:
        _fetching.erase(path)
        http.queue_free()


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
