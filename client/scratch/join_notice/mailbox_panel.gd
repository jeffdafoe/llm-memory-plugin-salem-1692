extends "res://scratch/join_notice/join_requests_panel.gd"
## SCRATCH, LLM-1638 with the player's mailbox (Jeff, 2026-12-29: "maybe we can fold that
## user mailbox thing we designed into this?"): the letter in the bar opens the letters.
## What waits for an answer stands at the top with a gold edge until somebody has given
## it. A letter is finished text; it is bright until it was read, and then dim.

## {title, line, when, state}: state is "waits", "new" or "read". Made up.
const LETTERS := [
    {"title": "The Magistrate has ruled in your case", "line": "It was against Ezekiel Crane, about a shovel.", "when": "yesterday", "state": "new"},
    {"title": "Your order has lapsed", "line": "Two shovels from Ezekiel Crane. The deposit is lost.", "when": "2 days ago", "state": "new"},
    {"title": "Prudence Ward has read your note", "line": "You left it at the door on Saturday.", "when": "3 days ago", "state": "read"},
]


func _back_words() -> String:
    return "All letters"


func _fill(chosen: int) -> void:
    if chosen >= 0:
        _build_request(_requests[chosen], true)
        return
    _head("Your letters")
    var list := VBoxContainer.new()
    list.add_theme_constant_override("separation", _px(6))
    _column.add_child(list)
    var rows: Array = []
    for request in _requests:
        rows.append({"title": "%s would like to join your coordinator" % JoinLook.plain(request["name"]), "line": "Waits for your answer",
            "when": request["waited"] + " ago", "state": "waits"})
    rows.append_array(LETTERS)
    for row in rows:
        list.add_child(_letter(row))


func _letter(row: Dictionary) -> Button:
    var waits: bool = row["state"] == "waits"
    var line := PeriodTheme.button("", _px(16))
    line.custom_minimum_size.y = maxf(_px(56), _tap())
    if waits:
        for state in ["normal", "hover", "pressed"]:
            line.add_theme_stylebox_override(state, PeriodTheme.box(Color(0.30, 0.21, 0.10), JoinLook.BRIGHT_GOLD))
    var words := VBoxContainer.new()
    words.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
    words.offset_left = _px(14)
    words.offset_right = -_px(14)
    words.alignment = BoxContainer.ALIGNMENT_CENTER
    words.add_theme_constant_override("separation", 0)
    words.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(words)
    var title_color := Color(1.0, 0.95, 0.85)
    if row["state"] == "read":
        title_color = JoinLook.DIM
    var line_color := JoinLook.DIM
    if waits:
        line_color = JoinLook.BRIGHT_GOLD
    var title := JoinLook.label(row["title"], _px(17), title_color)
    title.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
    words.add_child(title)
    # The time stands on the lower line, so that the title has the whole width on a tablet.
    var under := HBoxContainer.new()
    under.add_theme_constant_override("separation", _px(12))
    under.mouse_filter = Control.MOUSE_FILTER_IGNORE
    words.add_child(under)
    var more := JoinLook.label(row["line"], _px(14), line_color)
    more.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    more.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
    under.add_child(more)
    under.add_child(JoinLook.label(row["when"], _px(14), JoinLook.DIM))
    return line
