extends VBoxContainer

## One setting in the window of settings_panel.gd: its name and what it does at the left,
## its value at the right, and under them what there is to say about the value. A change is
## saved at once: a switch when it is pressed, a field on Enter or when it loses the
## keyboard. Only a long text has a button for it.

const VillageSettings := preload("res://scripts/village_settings.gd")
const Switch := preload("res://scripts/brown_switch.gd")

const COLOR_NAME := Color(0.95, 0.82, 0.58)
const COLOR_DIM := Color(0.68, 0.58, 0.43)
const COLOR_CHANGED := Color(0.90, 0.68, 0.34)
const COLOR_PROBLEM := Color(0.92, 0.55, 0.42)
const VALUE_WIDTH := 250.0
const NUMBER_WIDTH := 84.0
const LONG_LINES := 9

var model: Node = null
var key := ""
## In the page of everything a setting is known by its key.
var by_key := false
## Turns a design px into one of this screen.
var px := Callable()
var tap := PeriodTheme.TAP_H

var switch: BaseButton = null
var field: LineEdit = null
var long_field: TextEdit = null
var save_button: Button = null
var undo_button: Button = null
var note_label: Label = null
var problem_label: Label = null

var _unit_label: Label = null
## The value that the field was last filled with; for a long text the one that is saved.
var _filled := ""


func _ready() -> void:
    add_theme_constant_override("separation", 3)
    var one: Dictionary = model.setting(key)
    var top := HBoxContainer.new()
    top.add_theme_constant_override("separation", 18)
    add_child(top)
    var words := VBoxContainer.new()
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    words.add_theme_constant_override("separation", 0)
    top.add_child(words)
    var named := str(one.get("name", ""))
    words.add_child(_label(key if by_key or named == "" else named, 17, COLOR_NAME))
    if by_key and named != "":
        words.add_child(_label(named, 14, COLOR_DIM))
    elif str(one.get("about", "")) != "":
        words.add_child(_label(str(one["about"]), 14, COLOR_DIM))
    if one.get("long") == true:
        _build_long()
    else:
        top.add_child(_build_value(one))
    var foot := HBoxContainer.new()
    foot.add_theme_constant_override("separation", 18)
    add_child(foot)
    note_label = _label("", 14, COLOR_CHANGED)
    foot.add_child(note_label)
    undo_button = PeriodTheme.button("Undo", px.call(14))
    undo_button.custom_minimum_size = Vector2(px.call(70), tap * 0.7)
    undo_button.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    undo_button.mouse_filter = Control.MOUSE_FILTER_PASS
    undo_button.pressed.connect(func() -> void: model.undo(key))
    # Under the value.
    var below := HBoxContainer.new()
    below.custom_minimum_size.x = px.call(int(VALUE_WIDTH))
    below.add_child(undo_button)
    foot.add_child(below)
    problem_label = _label("", 14, COLOR_PROBLEM)
    add_child(problem_label)
    fill()


func _label(text: String, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    label.add_theme_font_size_override("font_size", px.call(size))
    label.add_theme_color_override("font_color", color)
    return label


func _build_value(one: Dictionary) -> Control:
    var box := HBoxContainer.new()
    box.custom_minimum_size.x = px.call(int(VALUE_WIDTH))
    box.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    box.add_theme_constant_override("separation", 8)
    _unit_label = _label("", 14, COLOR_DIM)
    _unit_label.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    if model.is_fixed(key):
        _unit_label.add_theme_font_size_override("font_size", px.call(16))
        _unit_label.add_theme_color_override("font_color", PeriodTheme.COLOR_TEXT)
        box.add_child(_unit_label)
        return box
    if one.get("kind") == "bool":
        switch = Switch.new()
        switch.custom_minimum_size = Vector2(px.call(52), tap)
        switch.pressed.connect(_on_switch)
        box.add_child(switch)
        box.add_child(_unit_label)
        return box
    field = LineEdit.new()
    field.custom_minimum_size.y = tap
    field.mouse_filter = Control.MOUSE_FILTER_PASS
    field.context_menu_enabled = false
    field.add_theme_font_size_override("font_size", px.call(16))
    field.text_submitted.connect(func(_text: String) -> void: field.release_focus())
    field.focus_exited.connect(commit)
    box.add_child(field)
    if one.get("kind") in ["int", "duration", "float"]:
        field.virtual_keyboard_type = LineEdit.KEYBOARD_TYPE_NUMBER_DECIMAL
        field.alignment = HORIZONTAL_ALIGNMENT_RIGHT
        field.custom_minimum_size.x = px.call(int(NUMBER_WIDTH))
        _unit_label.text = VillageSettings.unit_of(one)
        box.add_child(_unit_label)
    elif _is_time(str(one.get("default", ""))):
        field.alignment = HORIZONTAL_ALIGNMENT_RIGHT
        field.custom_minimum_size.x = px.call(int(NUMBER_WIDTH))
    else:
        field.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    return box


## A time of day such as 07:00.
static func _is_time(value: String) -> bool:
    return value.length() == 5 and value[2] == ":" and value.replace(":", "").is_valid_int()


func _build_long() -> void:
    long_field = TextEdit.new()
    long_field.custom_minimum_size.y = px.call(22) * LONG_LINES
    long_field.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
    long_field.add_theme_font_size_override("font_size", px.call(15))
    long_field.add_theme_color_override("font_color", PeriodTheme.COLOR_TEXT)
    long_field.add_theme_stylebox_override("normal", PeriodTheme.box(Color(0.20, 0.14, 0.08), Color(0.42, 0.32, 0.19)))
    long_field.add_theme_stylebox_override("focus", PeriodTheme.box(Color(0.20, 0.14, 0.08), Color(0.78, 0.62, 0.34)))
    long_field.text_changed.connect(_fill_save)
    add_child(long_field)
    save_button = PeriodTheme.button("Save", px.call(PeriodTheme.BUTTON_TEXT))
    save_button.custom_minimum_size = Vector2(px.call(110), tap)
    save_button.size_flags_horizontal = Control.SIZE_SHRINK_END
    PeriodTheme.make_primary(save_button)
    save_button.pressed.connect(commit)
    add_child(save_button)


# --- what it shows ---

func fill() -> void:
    var one: Dictionary = model.setting(key)
    var busy: bool = model.saving.has(key)
    var fixed: bool = model.is_fixed(key)
    var value: String = model.saving[key] if busy else model.value_of(key)
    var shown := VillageSettings.shown(one, value)
    if fixed and _unit_label != null:
        _unit_label.text = shown
    elif switch != null:
        switch.set_pressed_no_signal(VillageSettings.is_on(one, value))
        switch.disabled = busy
        _unit_label.text = "On" if switch.button_pressed else "Off"
    elif field != null:
        # What is being typed now stays.
        if not is_typing():
            field.text = shown
            _filled = shown
        field.editable = not busy
    elif long_field != null:
        # What he wrote stays until it is saved, also when it was refused.
        var clean := not is_typing()
        _filled = VillageSettings.shown(one, model.value_of(key))
        if (clean or not is_typing()) and long_field.text != _filled:
            long_field.text = _filled
        long_field.editable = not busy
        _fill_save()
    var note := _note(one, busy, fixed)
    note_label.text = note
    undo_button.visible = model.is_changed(key) and not busy
    note_label.get_parent().visible = note != "" or undo_button.visible
    problem_label.text = str(model.problems.get(key, ""))
    problem_label.visible = problem_label.text != ""


func _note(one: Dictionary, busy: bool, fixed: bool) -> String:
    if busy:
        return "Saving…"
    if fixed:
        return "" if str(one.get("name", "")) != "" else "This cannot change here."
    var out := PackedStringArray()
    if model.is_changed(key):
        out.append(_changed(one))
    match str(one.get("takes_effect", "")):
        "on_restart":
            out.append("A change works after a restart of the engine.")
        "unaudited":
            if model.is_changed(key):
                out.append("It may need a restart of the engine.")
    return " ".join(out)


func _changed(one: Dictionary) -> String:
    if one.get("long") == true:
        return "Changed."
    var default := VillageSettings.shown(one, model.default_of(key))
    if default == "":
        return "Changed. It is empty by default."
    var unit := VillageSettings.unit_of(one)
    if unit != "" and not unit.contains("("):
        default += " " + unit
    return "Changed. The default is %s." % default


func _fill_save() -> void:
    save_button.disabled = not is_typing() or not long_field.editable


# --- changing it ---

## Is there something typed that is not saved?
func is_typing() -> bool:
    if field != null:
        return field.editable and field.text != _filled
    # The engine takes the spaces round a text away.
    return long_field != null and long_field.text.strip_edges() != _filled.strip_edges()


func commit() -> void:
    if not is_typing():
        return
    if long_field != null:
        model.save(key, long_field.text)
        return
    _filled = field.text
    model.save(key, VillageSettings.stored(model.setting(key), field.text))


## What was typed goes, and the value stays: that of now, which can be another one than
## when he began to type.
func take_back() -> void:
    if field != null:
        _filled = VillageSettings.shown(model.setting(key), model.value_of(key))
        field.text = _filled
        field.release_focus()
    elif long_field != null:
        long_field.text = _filled
        long_field.release_focus()
        _fill_save()


func _on_switch() -> void:
    model.save(key, VillageSettings.stored_switch(model.setting(key), switch.button_pressed))
