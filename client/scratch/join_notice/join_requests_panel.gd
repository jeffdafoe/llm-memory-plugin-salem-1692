extends CanvasLayer
## SCRATCH, LLM-1638: the window that the notice opens. One request: who asks, the code
## to compare, Approve and Refuse. More than one: first a list, and a press on a line
## opens that request. The ✕ and a press beside the window decide nothing, and the
## notice stays.

const JoinLook := preload("res://scratch/join_notice/join_look.gd")
const WIDTH := 460
const LIST_MOST := 5

var _requests: Array = []
var _column: VBoxContainer = null
var _guard: Node = null


func open(requests: Array, chosen: int = -1) -> void:
    layer = 4
    _guard = get_node("/root/OrientationGuard")
    _requests = requests
    var dim := ColorRect.new()
    dim.color = Color(0, 0, 0, 0.4)
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    add_child(dim)
    var center := CenterContainer.new()
    center.set_anchors_preset(Control.PRESET_FULL_RECT)
    center.offset_top = _guard.top_bar_height()
    add_child(center)
    var sheet := PanelContainer.new()
    sheet.theme = PeriodTheme.build(JoinLook.FONT, _px(16))
    center.add_child(sheet)
    var pad := MarginContainer.new()
    for side in ["left", "right"]:
        pad.add_theme_constant_override("margin_" + side, _px(22))
    for side in ["top", "bottom"]:
        pad.add_theme_constant_override("margin_" + side, _px(16))
    sheet.add_child(pad)
    _column = VBoxContainer.new()
    _column.custom_minimum_size.x = _width()
    _column.add_theme_constant_override("separation", _px(12))
    pad.add_child(_column)
    _fill(chosen)


func _fill(chosen: int) -> void:
    if _requests.size() == 1:
        _build_request(_requests[0], false)
    elif chosen >= 0:
        _build_request(_requests[chosen], true)
    else:
        _build_list()


func _px(size: int) -> int:
    return _guard.text_size(size)


func _width() -> float:
    if _guard.is_upright():
        return 720.0 - 2.0 * _px(22) - 40.0
    return _px(WIDTH)


func _head(title: String) -> void:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", _px(12))
    _column.add_child(row)
    var words := JoinLook.label(title, _px(21), JoinLook.GOLD)
    words.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    row.add_child(words)
    var shut := PeriodTheme.button("×", _px(20))
    shut.custom_minimum_size = Vector2.ONE * _tap()
    shut.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
    row.add_child(shut)


## A finger's height upright, where a design px is smaller.
func _tap() -> float:
    if _guard.is_upright():
        return 80.0
    return PeriodTheme.TAP_H


func _build_request(request: Dictionary, from_list: bool) -> void:
    var who := JoinLook.plain(request["name"])
    if from_list:
        var back := PeriodTheme.button(_back_words(), _px(15))
        back.size_flags_horizontal = Control.SIZE_SHRINK_BEGIN
        back.custom_minimum_size.y = _tap() * 0.8
        _column.add_child(back)
    _head("%s would like to join your coordinator" % who)

    var facts := GridContainer.new()
    facts.columns = 2
    facts.add_theme_constant_override("h_separation", _px(14))
    facts.add_theme_constant_override("v_separation", _px(4))
    _column.add_child(facts)
    for pair in [["Village", who], ["Address", JoinLook.plain(request["address"], 120)],
            ["Waiting since", "%s (%s)" % [request["since"], request["waited"]]]]:
        var key := JoinLook.label(pair[0], _px(16), JoinLook.DIM)
        key.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
        facts.add_child(key)
        var value := JoinLook.label(pair[1], _px(16), JoinLook.TEXT)
        value.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
        value.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        facts.add_child(value)

    var well := PanelContainer.new()
    var inset := PeriodTheme.box(Color(0.06, 0.045, 0.03), Color(0.42, 0.32, 0.19))
    inset.content_margin_top = _px(10)
    inset.content_margin_bottom = _px(12)
    inset.content_margin_left = _px(16)
    inset.content_margin_right = _px(16)
    well.add_theme_stylebox_override("panel", inset)
    _column.add_child(well)
    var compare := VBoxContainer.new()
    compare.add_theme_constant_override("separation", _px(4))
    well.add_child(compare)
    compare.add_child(_centred("Compare this code before you approve", 16, JoinLook.GOLD))
    var code := _centred(request["code"], 34, Color(1.0, 0.95, 0.85))
    var spaced := FontVariation.new()
    # The plain font of the talk panel: in the village font a 1 is an I and a 0 is an o.
    spaced.base_font = ThemeDB.fallback_font
    spaced.spacing_glyph = _px(4)
    code.add_theme_font_override("font", spaced)
    compare.add_child(code)
    compare.add_child(_centred("The owner of the village sees a code too. Ask them which one it is. Approve only if both codes are the same. If they differ, refuse: somebody else may be using the name.", 15, JoinLook.TEXT))

    var buttons := HBoxContainer.new()
    buttons.alignment = BoxContainer.ALIGNMENT_CENTER
    buttons.add_theme_constant_override("separation", _px(14))
    _column.add_child(buttons)
    for word in ["Approve", "Refuse"]:
        var button := PeriodTheme.button(word, _px(18))
        button.custom_minimum_size = Vector2(_px(150), _tap())
        if word == "Approve":
            PeriodTheme.make_primary(button)
        buttons.add_child(button)


func _centred(text: String, size: int, color: Color) -> Label:
    var l := JoinLook.label(text, _px(size), color)
    l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    return l


func _back_words() -> String:
    return "All %d requests" % _requests.size()


func _build_list() -> void:
    _head("%d villages would like to join your coordinator" % _requests.size())
    var scroll := ScrollContainer.new()
    scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    var line_height := maxf(_px(56), _tap())
    var gap := _px(6)
    scroll.custom_minimum_size.y = mini(_requests.size(), LIST_MOST) * (line_height + gap) - gap
    _column.add_child(scroll)
    var list := VBoxContainer.new()
    list.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    list.add_theme_constant_override("separation", gap)
    scroll.add_child(list)
    for request in _requests:
        var line := PeriodTheme.button("", _px(16))
        line.custom_minimum_size.y = line_height
        line.mouse_filter = Control.MOUSE_FILTER_PASS
        list.add_child(line)
        var row := HBoxContainer.new()
        row.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
        row.offset_left = _px(14)
        row.offset_right = -_px(14)
        row.add_theme_constant_override("separation", _px(12))
        row.mouse_filter = Control.MOUSE_FILTER_IGNORE
        line.add_child(row)
        var who := VBoxContainer.new()
        who.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        who.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        who.add_theme_constant_override("separation", 0)
        who.mouse_filter = Control.MOUSE_FILTER_IGNORE
        row.add_child(who)
        for part in [[JoinLook.plain(request["name"]), 17, JoinLook.TEXT], [JoinLook.plain(request["address"], 120), 14, JoinLook.DIM]]:
            var words := JoinLook.label(part[0], _px(part[1]), part[2])
            words.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
            who.add_child(words)
        var waited := JoinLook.label(request["waited"] + " ago", _px(14), JoinLook.DIM)
        waited.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        row.add_child(waited)
    _column.add_child(_centred("Choose one to see its code, and to approve or refuse it.", 15, JoinLook.DIM))
