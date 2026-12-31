extends "res://scripts/brown_window.gd"

## The window "Village settings", for the admins of the village (LLM-1666). It is made of
## what the engine tells (village_settings.gd); one line in it is setting_row.gd.
##
## On a wide screen the pages are at the left and the settings of one at the right. On a
## narrow one, a device held upright, the pages come first, and a press on one goes to its
## settings.

const PhoneKeyboard := preload("res://scripts/phone_keyboard.gd")
const Row := preload("res://scripts/setting_row.gd")
const GameMenu := preload("res://scripts/game_menu.gd")

const TITLE := "Village settings"
const WIDTH := 960.0
const HEIGHT := 500.0
const PAGES_WIDTH := 200.0
## Below this the pages and the settings do not fit beside each other.
const NARROW := 900.0
const SEARCH_WIDTH := 230.0
## A search begins at so many letters.
const SEARCH_FROM := 2
## The page of this setting has the buttons for day and night.
const PHASE_BESIDE := "world_dawn_time"

## The pages that are not one of the engine's. A page of the engine is its number.
const PAGES := -1
const CHANGED := -2
const EVERYTHING := -3
const FOUND := -4

## village_settings.gd, and the world for the hour and the phase; main.gd sets both.
var model: Node = null
var world: Node = null

var page := 0
var search_field: LineEdit = null
var back_button: Button = null
var pages_box: VBoxContainer = null
var page_buttons: Dictionary = {}
var about_label: Label = null
var scroll: ScrollContainer = null
var rows_box: VBoxContainer = null
## Key -> its line on this page.
var rows: Dictionary = {}
var day_button: Button = null
var night_button: Button = null

## Key -> a long text that is typed and not saved. It is there again when he comes back.
var _drafts: Dictionary = {}
var _pages_scroll: ScrollContainer = null
var _right: VBoxContainer = null
var _clock_label: Label = null
var _phase_problem: Label = null
## The form that it has now.
var _narrow := false
## The page before a search.
var _page_before := 0


func _ready() -> void:
    gap = 10
    super()
    layer = 5 # above the editor and the top bar, below the login
    model.changed.connect(_on_read)
    model.setting_changed.connect(_on_setting_changed)
    model.phase_changed.connect(_fill_phase)


func _build_contents() -> void:
    _head()
    title_label.text = TITLE
    var head: HBoxContainer = title_label.get_parent()
    head.add_theme_constant_override("separation", 10)
    back_button = PeriodTheme.button("‹", _px(20))
    back_button.custom_minimum_size.x = PeriodTheme.TAP_H
    back_button.pressed.connect(back)
    head.add_child(back_button)
    head.move_child(back_button, 0)
    search_field = LineEdit.new()
    search_field.placeholder_text = "Search"
    search_field.clear_button_enabled = true
    search_field.context_menu_enabled = false
    search_field.custom_minimum_size = Vector2(_px(int(SEARCH_WIDTH)), PeriodTheme.TAP_H)
    search_field.text_changed.connect(_on_search)
    head.add_child(search_field)
    head.move_child(search_field, title_label.get_index() + 1)

    var body := HBoxContainer.new()
    body.add_theme_constant_override("separation", 18)
    _column.add_child(body)
    _pages_scroll = _scroller()
    body.add_child(_pages_scroll)
    pages_box = VBoxContainer.new()
    pages_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    pages_box.add_theme_constant_override("separation", 4)
    _pages_scroll.add_child(pages_box)
    _right = VBoxContainer.new()
    _right.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _right.add_theme_constant_override("separation", 6)
    body.add_child(_right)
    about_label = _small("", COLOR_DIM)
    _right.add_child(about_label)
    scroll = _scroller()
    scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
    _right.add_child(scroll)
    # Room for the bar beside the lines.
    var beside := MarginContainer.new()
    beside.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    beside.add_theme_constant_override("margin_right", 14)
    scroll.add_child(beside)
    rows_box = VBoxContainer.new()
    rows_box.add_theme_constant_override("separation", 9)
    beside.add_child(rows_box)


func _scroller() -> ScrollContainer:
    var out := ScrollContainer.new()
    out.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    out.vertical_scroll_mode = ScrollContainer.SCROLL_MODE_RESERVE
    var bar := out.get_v_scroll_bar()
    for part in ["grabber", "grabber_highlight", "grabber_pressed"]:
        var brown := StyleBoxFlat.new()
        brown.bg_color = Color(PeriodTheme.COLOR_BORDER, 0.6 if part == "grabber" else 0.9)
        brown.set_corner_radius_all(4)
        bar.add_theme_stylebox_override(part, brown)
    return out


func _small(text: String, color: Color, size := 15) -> Label:
    var label := Label.new()
    label.text = text
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    label.add_theme_font_size_override("font_size", _px(size))
    label.add_theme_color_override("font_color", color)
    return label


# --- open and close ---

func open() -> void:
    search_field.text = ""
    page = PAGES if _is_narrow() else 0
    model.problems.clear()
    model.phase_problem = ""
    model.refresh()
    _build_pages()
    _show()
    _come_up()


func close() -> void:
    if visible:
        _leave_rows()
    super()


## What is typed in a field is saved, as when the field is left. A long text is not: it
## has a button.
func _leave_rows() -> void:
    for key in rows:
        var row = rows[key]
        if row.long_field == null:
            row.commit()
        elif row.is_typing():
            _drafts[key] = row.long_field.text
        else:
            _drafts.erase(key)


## Logout: nothing is sent any more.
func reset() -> void:
    for key in rows:
        rows[key].take_back()
    rows = {}
    _drafts = {}
    for old in rows_box.get_children():
        old.queue_free()
    super()


func back() -> void:
    for key in rows:
        var row = rows[key]
        if row.long_field != null and row.long_field.has_focus():
            row.long_field.release_focus()
            return
        if row.long_field == null and row.is_typing():
            row.take_back()
            return
    if search_field.text != "":
        search_field.text = ""
        _on_search("")
    elif _is_narrow() and page != PAGES:
        turn_to(PAGES)
    else:
        close()


# --- the pages ---

func turn_to(which: int) -> void:
    _leave_rows()
    page = which
    _show()
    scroll.scroll_vertical = 0


func _on_search(text: String) -> void:
    if text.strip_edges().length() >= SEARCH_FROM:
        if page != FOUND:
            _page_before = page
        turn_to(FOUND)
    elif page == FOUND:
        turn_to(_page_before)


func _on_read() -> void:
    if not visible:
        return
    _build_pages()
    if rows.is_empty():
        _show()
        return
    # The lines stay, as he may be typing in one.
    _mark_pages()
    for key in rows:
        rows[key].fill()
    _follow_changed()
    if model.failed:
        about_label.text = "The settings could not be read again, so these may be old."


func _on_setting_changed(key: String) -> void:
    if rows.has(key):
        rows[key].fill()
    _fill_changed_button()
    _follow_changed()


## The page "Changed" has what is changed now, but does not take a field away in which he
## types.
func _follow_changed() -> void:
    if page != CHANGED or not model.saving.is_empty() or not model.problems.is_empty():
        return
    var now: Array = model.changed_keys()
    if now.size() == rows.size() and rows.has_all(now):
        return
    var typing_in := get_viewport().gui_get_focus_owner()
    if typing_in == null or not rows_box.is_ancestor_of(typing_in):
        _build_rows()


func _build_pages() -> void:
    page_buttons = {}
    for old in pages_box.get_children():
        pages_box.remove_child(old)
        old.queue_free()
    for i in model.sections.size():
        _page_button(i, str(model.sections[i].get("name", "")))
    if model.known:
        # Set apart: these are no subjects.
        var apart := Control.new()
        apart.custom_minimum_size.y = 14.0
        pages_box.add_child(apart)
        _page_button(CHANGED, "")
        _page_button(EVERYTHING, "All %d settings" % model.settings.size())
        for which in [CHANGED, EVERYTHING]:
            page_buttons[which].add_theme_font_size_override("font_size", _px(15))
    _fill_changed_button()


func _page_button(which: int, text: String) -> void:
    var button := PeriodTheme.button(text, _px(17))
    button.alignment = HORIZONTAL_ALIGNMENT_LEFT
    button.custom_minimum_size.y = _tap() if _is_narrow() else 38.0
    button.mouse_filter = Control.MOUSE_FILTER_PASS
    button.pressed.connect(func() -> void:
        search_field.text = ""
        turn_to(which))
    pages_box.add_child(button)
    page_buttons[which] = button


func _fill_changed_button() -> void:
    if page_buttons.has(CHANGED):
        page_buttons[CHANGED].text = "Changed (%d)" % model.changed_keys().size()


func _show() -> void:
    var narrow := _is_narrow()
    _narrow = narrow
    _pages_scroll.visible = not narrow or page == PAGES
    _right.visible = not narrow or page != PAGES
    back_button.visible = narrow and page != PAGES
    _mark_pages()
    _build_rows()
    _fit()


func _mark_pages() -> void:
    for which in page_buttons:
        _mark(page_buttons[which], which == page and not _is_narrow())


func _mark(button: Button, on: bool) -> void:
    for part in ["normal", "hover", "pressed"]:
        button.remove_theme_stylebox_override(part)
    for part in ["font_color", "font_hover_color"]:
        button.remove_theme_color_override(part)
    if on:
        PeriodTheme.make_primary(button)
    elif page_buttons.find_key(button) in [CHANGED, EVERYTHING]:
        button.add_theme_color_override("font_color", COLOR_DIM)
        button.add_theme_stylebox_override("normal", PeriodTheme.box(Color(0, 0, 0, 0), Color(0, 0, 0, 0)))
    else:
        button.add_theme_stylebox_override("normal", PeriodTheme.box(Color(0, 0, 0, 0), Color(0, 0, 0, 0)))


func _build_rows() -> void:
    rows = {}
    day_button = null
    night_button = null
    _clock_label = null
    _phase_problem = null
    for old in rows_box.get_children():
        rows_box.remove_child(old)
        old.queue_free()
    title_label.text = TITLE
    if not model.known:
        about_label.text = "The settings could not be read. Close this window and open it again." if model.failed else "Reading the settings."
        return
    match page:
        PAGES:
            pass
        CHANGED:
            var changed: Array = model.changed_keys()
            _about("Changed", "What is not at its default." if not changed.is_empty() else "Every setting is at its default.")
            _add_rows(changed)
        FOUND:
            var found: Array = model.found(search_field.text)
            _about("Search", "%d settings." % found.size() if found.size() != 1 else "One setting.")
            _add_rows(found)
        EVERYTHING:
            _about("Everything", "All %d settings by their keys. You will seldom need these." % model.settings.size())
            for group in model.groups():
                _add_heading(group[0])
                _add_rows(group[1], true)
        _:
            if page >= model.sections.size():
                return
            var section: Dictionary = model.sections[page]
            _about(str(section.get("name", "")), str(section.get("about", "")) + ".")
            if PHASE_BESIDE in section["keys"]:
                _add_phase()
            _add_rows(section["keys"], false, true)


## On a narrow screen the title is that of the page.
func _about(named: String, about: String) -> void:
    if _is_narrow():
        title_label.text = named
    about_label.text = about


func _add_rows(keys: Array, by_key := false, headings := false) -> void:
    for key in keys:
        if not model.settings.has(key):
            continue
        var heading := str(model.setting(key).get("heading", "")) if headings else ""
        if heading != "":
            _add_heading(heading)
        elif rows_box.get_child_count() > 0 and not rows_box.get_child(-1) is ColorRect:
            _add_line()
        var row := Row.new()
        row.model = model
        row.key = key
        row.by_key = by_key
        row.px = _px
        row.tap = _row_tap()
        rows_box.add_child(row)
        rows[key] = row
        for typed_in in [row.field, row.long_field]:
            if typed_in != null:
                typed_in.focus_exited.connect(_follow_changed, CONNECT_DEFERRED)
        if _drafts.has(key) and row.long_field != null:
            row.long_field.text = _drafts[key]
            row.fill()


func _add_heading(text: String) -> void:
    if rows_box.get_child_count() > 0:
        var apart := Control.new()
        apart.custom_minimum_size.y = 8.0
        rows_box.add_child(apart)
    rows_box.add_child(_small(text, COLOR_TEXT, 20))
    _add_line()


func _row_tap() -> float:
    return _tap() if OrientationGuard.is_touch() else 36.0


func _add_line() -> void:
    var line := ColorRect.new()
    line.color = Color(PeriodTheme.COLOR_BORDER, 0.28)
    line.custom_minimum_size.y = 1.0
    line.mouse_filter = Control.MOUSE_FILTER_IGNORE
    rows_box.add_child(line)


# --- day and night ---

func _add_phase() -> void:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 18)
    var words := VBoxContainer.new()
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    words.add_theme_constant_override("separation", 0)
    row.add_child(words)
    words.add_child(_small("Day or night", COLOR_TITLE, 17))
    _clock_label = _small("", COLOR_DIM, 14)
    words.add_child(_clock_label)
    _phase_problem = _small("", Row.COLOR_PROBLEM, 14)
    words.add_child(_phase_problem)
    var buttons := HBoxContainer.new()
    buttons.custom_minimum_size.x = _px(int(Row.VALUE_WIDTH))
    buttons.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    buttons.add_theme_constant_override("separation", 8)
    row.add_child(buttons)
    day_button = _phase_button("Day", "day")
    night_button = _phase_button("Night", "night")
    buttons.add_child(day_button)
    buttons.add_child(night_button)
    rows_box.add_child(row)
    _fill_phase()


func _phase_button(text: String, phase: String) -> Button:
    var button := PeriodTheme.button(text, _px(16))
    button.custom_minimum_size = Vector2(_px(84), _row_tap())
    button.mouse_filter = Control.MOUSE_FILTER_PASS
    button.pressed.connect(func() -> void: model.force_phase(phase))
    return button


func _fill_phase() -> void:
    if day_button == null:
        return
    var night: bool = world != null and world.current_phase == "night"
    var hour: int = world.village_hour if world != null else -1
    var clock := " (%s)" % GameMenu.hour_text(hour) if hour >= 0 else ""
    _clock_label.text = "It is %s now%s. Dawn and dusk change it." % ["night" if night else "day", clock]
    day_button.disabled = model.phase_busy or not night
    night_button.disabled = model.phase_busy or night
    _phase_problem.text = model.phase_problem
    _phase_problem.visible = model.phase_problem != ""


## main.gd tells it when the phase or the hour of the village changed.
func on_time_changed() -> void:
    _fill_phase()


# --- sizes ---

func _is_narrow() -> bool:
    return get_viewport().get_visible_rect().size.x < NARROW


func _on_resized() -> void:
    # It was turned: the other form.
    if visible and _narrow != _is_narrow():
        if page == PAGES:
            page = 0
        _leave_rows()
        _build_pages()
        _show()
    super()


func _fit() -> void:
    var narrow := _is_narrow()
    var room: float = get_viewport().get_visible_rect().size.x - 2.0 * SCREEN_MARGIN
    sheet.custom_minimum_size.x = room if narrow else minf(_px(int(WIDTH)), room)
    # The height that it had as the low part of the other form.
    (scroll if page == PAGES else _pages_scroll).custom_minimum_size.y = 0.0
    _pages_scroll.custom_minimum_size.x = 0.0 if narrow else _px(int(PAGES_WIDTH))
    _pages_scroll.size_flags_horizontal = Control.SIZE_EXPAND_FILL if narrow else Control.SIZE_FILL
    super()


## Always as tall as the screen allows, so that it does not jump from page to page.
func _low_part() -> Control:
    return _pages_scroll if page == PAGES else scroll


func _low_part_height() -> float:
    return 2000.0 if _is_narrow() else HEIGHT


## The phone's keyboard covers the lower part of the screen while a field is typed in.
func _process(_delta: float) -> void:
    if not visible or not OrientationGuard.is_touch():
        return
    var typing_in := get_viewport().gui_get_focus_owner()
    var typing: bool = typing_in != null and sheet.is_ancestor_of(typing_in)
    var keys: float = 0.0
    if typing:
        keys = PhoneKeyboard.share()
        if keys == 0.0:
            keys = PhoneKeyboard.GUESS_SHARE
    if is_equal_approx(keys, _keys_share):
        return
    _keys_share = keys
    _fit()
    if typing:
        _bring_into_view.call_deferred(typing_in)


func _bring_into_view(field: Control) -> void:
    await get_tree().process_frame
    if is_instance_valid(field) and scroll.is_ancestor_of(field):
        scroll.ensure_control_visible(field)
