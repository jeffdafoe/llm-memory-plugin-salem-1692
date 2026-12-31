extends "res://scripts/parchment_window.gd"

## The note window (LLM-19). After a knock nobody answers, the door popup's
## Leave a note opens this: a sheet of worn parchment with who the note is for,
## the note itself (at most MAX_CHARS), and [Pin it to the door] / [Never mind].
## Pin emits pinned(structure_id, recipient_id, text); main.gd POSTs
## pc/leave-note and closes it on success, or calls show_error with the reason.
##
## Who it is for: the people of the house, from the knock's note_for. One name
## is already chosen; with more, none is, and Pin waits until the player picks.
##
## The parchment, the buttons and the keys are the frame's (parchment_window.gd). The quill is
## art of the same kind, and without it the button has only words.

const PhoneKeyboard := preload("res://scripts/phone_keyboard.gd")

const MAX_CHARS := 200

const QUILL_ART := "/tilesets/parchment-ui/quill.png"
## Of the field, in design px.
const FIELD_HEIGHT := 104

## The player pinned the note: POST it.
signal pinned(structure_id: String, recipient_id: String, text: String)

var structure_id := ""
var recipient_id := ""
## Counts each opening, so an answer to a note sent from an earlier opening is
## not applied to this one (answers_session).
var session := 0

var house_label: Label = null
var for_label: Label = null
var only_name: Label = null
var names_row: HFlowContainer = null
var note_edit: TextEdit = null
var counter_label: Label = null
var error_label: Label = null
var pin_button: Button = null
var cancel_button: Button = null

var _sending := false


func _ready() -> void:
    wide = 480
    pads = Vector4(32, 30, 32, 36)
    super()


func _build_contents() -> void:
    _column.add_theme_constant_override("separation", 8)
    title_label = _centred("A note for the door", 21, COLOR_INK)
    _column.add_child(title_label)
    house_label = _centred("", 14, COLOR_FADED, _italic)
    _column.add_child(house_label)

    var for_row := HBoxContainer.new()
    for_row.add_theme_constant_override("separation", 8)
    _column.add_child(for_row)
    for_label = _label("For", 16, COLOR_FADED, _italic)
    for_label.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    for_row.add_child(for_label)
    only_name = _wrapped(_label("", 17, COLOR_INK))
    only_name.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    only_name.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    for_row.add_child(only_name)
    names_row = HFlowContainer.new()
    names_row.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    names_row.add_theme_constant_override("h_separation", 6)
    names_row.add_theme_constant_override("v_separation", 6)
    for_row.add_child(names_row)

    note_edit = TextEdit.new()
    note_edit.placeholder_text = "Write your note…"
    note_edit.wrap_mode = TextEdit.LINE_WRAPPING_BOUNDARY
    note_edit.custom_minimum_size.y = _px(FIELD_HEIGHT)
    note_edit.add_theme_font_override("font", _font)
    note_edit.add_theme_font_size_override("font_size", _px(17))
    note_edit.add_theme_color_override("font_color", COLOR_INK)
    note_edit.add_theme_color_override("font_placeholder_color", Color(COLOR_FADED, 0.45))
    note_edit.add_theme_color_override("caret_color", COLOR_INK)
    note_edit.add_theme_color_override("selection_color", Color(COLOR_RULE, 0.35))
    var writing := StyleBoxFlat.new()
    writing.bg_color = Color(1, 1, 1, 0.0)
    writing.border_color = Color(COLOR_FADED, 0.45)
    writing.border_width_bottom = 1
    writing.set_content_margin_all(4)
    note_edit.add_theme_stylebox_override("normal", writing)
    var writing_focus := writing.duplicate()
    writing_focus.border_color = COLOR_FADED
    note_edit.add_theme_stylebox_override("focus", writing_focus)
    note_edit.text_changed.connect(_on_text_changed)
    # The phone's keyboard sets the whole text, which is text_set, not
    # text_changed (LLM-1675).
    note_edit.text_set.connect(_on_text_changed)
    _column.add_child(note_edit)

    counter_label = _label("", 13, COLOR_FADED, _italic)
    counter_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
    _column.add_child(counter_label)
    error_label = _centred("", 14, COLOR_RUBRIC)
    error_label.visible = false
    _column.add_child(error_label)

    var buttons := HBoxContainer.new()
    buttons.alignment = BoxContainer.ALIGNMENT_CENTER
    buttons.add_theme_constant_override("separation", 14)
    _column.add_child(buttons)
    pin_button = _button(_on_pin_pressed, "Pin it to the door")
    cancel_button = _button(close, "Never mind")
    buttons.add_child(pin_button)
    buttons.add_child(cancel_button)
    for part in [title_label, house_label, for_row, error_label]:
        _fit_with(part)


## The field has its own scrolling, so it gives way on a low screen.
func _low_part() -> Control:
    return note_edit


func _low_part_height() -> float:
    return _px(FIELD_HEIGHT)


## Open for structure `sid`, named `house`, with `recipients` ([{id, name}])
## the people a note may be for. Opening again while open starts afresh.
func open(sid: String, house: String, recipients: Array) -> void:
    structure_id = sid
    session += 1
    recipient_id = ""
    _sending = false
    house_label.text = house
    house_label.visible = house != ""
    note_edit.text = ""
    error_label.visible = false
    _fill_names(recipients)
    _refresh()
    _come_up()
    # Over the phone's keyboard, which is up as long as the window is.
    _keys_share = PhoneKeyboard.GUESS_SHARE if OrientationGuard.is_touch() else 0.0
    _fit()
    note_edit.grab_focus.call_deferred()


func close() -> void:
    if not visible:
        return
    structure_id = ""
    recipient_id = ""
    _sending = false
    super()


## Whether an answer to a note sent from opening `sent_session` still belongs
## here: the same opening, still open.
func answers_session(sent_session: int) -> bool:
    return visible and sent_session == session


## The engine's answer to the note sent from opening `sent_session` (HTTP code
## and body): pinned → close; refused → say why. An answer for an opening since
## closed or replaced is dropped — it is not this window's.
func take_answer(sent_session: int, code: int, body: String) -> void:
    if not answers_session(sent_session):
        return
    if code >= 200 and code < 300:
        close()
        return
    var parsed = JSON.parse_string(body)
    show_error(refusal_line(str(parsed.get("error", "")) if parsed is Dictionary else ""))


## The engine refused the note (or the request failed): say why and let the
## player try again.
func show_error(message: String) -> void:
    _sending = false
    error_label.text = message if message != "" else "The note could not be pinned."
    error_label.visible = true
    _refresh()


## The engine's refusal as a line for the window: its last reason, capitalised
## and closed with a full stop ("you cannot leave a note here: you are not at
## that door" → "You are not at that door.").
static func refusal_line(message: String) -> String:
    var reason := message.strip_edges()
    var cut := reason.rfind(": ")
    if cut >= 0:
        reason = reason.substr(cut + 2)
    if reason == "":
        return "The note could not be pinned."
    reason = reason.left(1).to_upper() + reason.substr(1)
    if not reason.ends_with(".") and not reason.ends_with("!") and not reason.ends_with("?"):
        reason += "."
    return reason


## One name: shown and chosen. More: a toggle per name, none chosen.
func _fill_names(recipients: Array) -> void:
    for c in names_row.get_children():
        names_row.remove_child(c)
        c.queue_free()
    var group := ButtonGroup.new()
    var people := recipients.filter(func(r): return r is Dictionary and str(r.get("id", "")) != "")
    only_name.visible = people.size() == 1
    names_row.visible = people.size() > 1
    if people.size() == 1:
        only_name.text = str(people[0].get("name", ""))
        recipient_id = str(people[0]["id"])
        return
    for r in people:
        var choice := _choice(str(r.get("name", "")), group)
        var id := str(r["id"])
        choice.toggled.connect(func(on: bool):
            if on:
                recipient_id = id
                _refresh())
        names_row.add_child(choice)


## TextEdit has no length cap: cut anything past MAX_CHARS, keeping the caret.
func _on_text_changed() -> void:
    if note_edit.text.length() > MAX_CHARS:
        var line := note_edit.get_caret_line()
        var col := note_edit.get_caret_column()
        note_edit.text = note_edit.text.substr(0, MAX_CHARS)
        note_edit.set_caret_line(mini(line, note_edit.get_line_count() - 1))
        note_edit.set_caret_column(col)
    error_label.visible = false
    _refresh()


func _refresh() -> void:
    var n := note_edit.text.strip_edges().length()
    counter_label.text = "%d / %d" % [note_edit.text.length(), MAX_CHARS]
    pin_button.disabled = _sending or recipient_id == "" or n == 0


## Whether the note may be pinned now (a recipient and some text).
func can_pin() -> bool:
    return not pin_button.disabled


func _on_pin_pressed() -> void:
    if not can_pin() or structure_id == "":
        return
    _sending = true
    _refresh()
    pinned.emit(structure_id, recipient_id, note_edit.text.strip_edges())


func _apply_art() -> void:
    super()
    pin_button.icon = _texture(QUILL_ART)
