extends "res://scripts/parchment_window.gd"

## The notices of a village board, to read (ZBBS-112, on parchment since LLM-1672). Comes up
## after the player walked to a placement tagged `noticeboard_content` that has text on it.
##
## The frame is parchment_window.gd. One notice is on the sheet at a time, with buttons to the
## one before and the next (the arrow keys too). The sheet is as high as the longest one
## needs, so that the buttons stay where they are. A ruling of the Magistrate ends with his
## wax seal. The text stays current when the board changes while somebody reads
## (world.object_content_changed).

const SEAL_PATH := "res://assets/ui/wax-seal.png"
const BARE := "The board is bare."
const RULING := " ruled on the matter concerning "

var open_for_object_id: String = ""
var world: Node2D = null
## The notices in the order of the board, one over the other, each in a scroll of its own
## (scrolls, by its place). Only the one that is read shows.
var notices: MarginContainer = null
## The place of the one that is read.
var at := 0
var before_button: Button = null
var next_button: Button = null
var count_label: Label = null

var _turn_row: HBoxContainer = null
var _found: Array = []
var _text := ""
var _pinned := 0
var _posted_at := ""
## How far down the notice is to be scrolled once it is laid out; -1 when that is done.
var _to_scroll := -1


func _ready() -> void:
    wide = 520
    var side := _px(44)
    pads = Vector4(side, _px(16), side, _px(30))
    super()


## Wire the world reference and connect to its content-changed signal.
## main.gd calls this once after the World node is reachable.
func attach_world(world_ref: Node2D) -> void:
    if world == world_ref:
        return
    if world != null and world.has_signal("object_content_changed"):
        if world.object_content_changed.is_connected(update_for_object):
            world.object_content_changed.disconnect(update_for_object)
    world = world_ref
    if world != null and world.has_signal("object_content_changed"):
        world.object_content_changed.connect(update_for_object)


func _build_contents() -> void:
    _head()
    when_label = _centred("", 16, COLOR_FADED, _italic)
    _column.add_child(when_label)
    _column.add_child(_ornament())
    notices = MarginContainer.new()
    notices.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    for side in ["top", "bottom"]:
        notices.add_theme_constant_override("margin_" + side, _px(8))
    _column.add_child(notices)
    _turn_row = HBoxContainer.new()
    before_button = _button(turn.bind(-1), "Previous")
    _turn_row.add_child(before_button)
    count_label = _centred("", 16, COLOR_FADED, _italic)
    count_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    count_label.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    _turn_row.add_child(count_label)
    next_button = _button(turn.bind(1), "Next")
    _turn_row.add_child(next_button)
    _column.add_child(_turn_row)
    _fit_with(title_label)


## Opens for a board. content_text and content_posted_at may be null: a board that was
## cleared while the player walked to it is shown bare.
func show_for_object(object_id: String, display_name: String, content_text, content_posted_at, pinned := 0) -> void:
    if object_id == "":
        return
    open_for_object_id = object_id
    title_label.text = display_name if display_name != "" else "Notice Board"
    # Opened again, the same board is read from its top too.
    _found = []
    _drawn = {}
    at = 0
    _set_content(content_text, content_posted_at, pinned)
    _come_up()
    _fit()


## The board changed. Only the one that is read matters.
func update_for_object(object_id: String, content_text, content_posted_at, pinned := 0) -> void:
    if open_for_object_id == "" or object_id != open_for_object_id:
        return
    _set_content(content_text, content_posted_at, pinned)


func close() -> void:
    open_for_object_id = ""
    super()


func _set_content(content_text, content_posted_at, pinned: int) -> void:
    _text = "" if content_text == null else str(content_text)
    _posted_at = "" if content_posted_at == null else str(content_posted_at)
    _pinned = pinned
    var read = _found[at] if at < _found.size() else null
    _found = notices_of(_text, _pinned)
    # The reader stays on the same notice and at the same place in it, where it is still up.
    var down := _scrolled() if read in _found else 0
    if at >= _found.size() or _found[at] != read:
        at = _found.find(read) if read in _found else clampi(at, 0, maxi(_found.size() - 1, 0))
    _fill(down)


## The screen was turned or resized.
func _refill() -> void:
    _fill(_scrolled())


func _scrolled() -> int:
    if _to_scroll >= 0:
        return _to_scroll
    return scrolls[at].scroll_vertical if scrolls.has(at) else 0


func _fill(down: int) -> void:
    var when := ago(_posted_at, clock.call(), bias.call()) if not _found.is_empty() else ""
    when_label.text = "Posted " + when if when != "" else ""
    when_label.visible = when != ""
    if _redraw_notices():
        for notice in _found if not _found.is_empty() else [[]]:
            notices.add_child(_scroll(scrolls.size(), _notice(notice)))
        _to_scroll = down
        _scroll_down()
    _show_notice()


## New words have their height, and can be scrolled, only some frames later.
func _scroll_down() -> void:
    var scroll: ScrollContainer = scrolls[at]
    for i in 3:
        await get_tree().process_frame
    # Not when it was drawn again meanwhile, or another one was turned to.
    if _to_scroll >= 0 and is_instance_valid(scroll) and scrolls.get(at) == scroll:
        scroll.scroll_vertical = _to_scroll
        _to_scroll = -1


func _redraw_notices() -> bool:
    if _drawn.get(page) == _found:
        return false
    _drawn[page] = _found.duplicate(true)
    scrolls = {}
    for child in notices.get_children():
        notices.remove_child(child)
        child.queue_free()
    return true


func _notice(lines: Array) -> VBoxContainer:
    var box := _rows()
    box.alignment = BoxContainer.ALIGNMENT_CENTER
    box.size_flags_vertical = Control.SIZE_EXPAND_FILL
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    box.add_theme_constant_override("separation", _px(8))
    if lines.is_empty():
        box.add_child(_sentence(BARE))
        return box
    box.add_child(_centred(lines[0], 22))
    if lines.size() > 1:
        box.add_child(_centred(lines[1], 19, COLOR_INK, _italic))
    # Only the town's own are pairs: the crier may tell of a ruling too.
    if lines.size() > 1 and RULING in lines[0]:
        box.add_child(_sealed_rule())
    return box


## To the next notice (1) or the one before (-1).
func turn(way: int) -> void:
    if at + way < 0 or at + way >= _found.size():
        return
    at += way
    _to_scroll = -1
    scrolls[at].scroll_vertical = 0
    _show_notice()


func _show_notice() -> void:
    # The others are clear and not hidden: hidden words are not laid out, and the sheet is
    # as high as the longest notice. Nor may they take the touches or show a bar.
    for i in scrolls:
        var read: bool = i == at
        scrolls[i].modulate.a = 1.0 if read else 0.0
        scrolls[i].mouse_filter = Control.MOUSE_FILTER_STOP if read else Control.MOUSE_FILTER_IGNORE
        scrolls[i].vertical_scroll_mode = ScrollContainer.SCROLL_MODE_AUTO if read else ScrollContainer.SCROLL_MODE_SHOW_NEVER
    _turn_row.visible = _found.size() > 1
    before_button.disabled = at == 0
    next_button.disabled = at >= _found.size() - 1
    count_label.text = "%d of %d" % [at + 1, _found.size()]


func _input(event: InputEvent) -> void:
    super(event)
    if visible and _takes_keys() and event is InputEventKey and event.pressed and event.keycode in [KEY_LEFT, KEY_RIGHT]:
        get_viewport().set_input_as_handled()
        turn(-1 if event.keycode == KEY_LEFT else 1)


## The board's text as notices, each an Array of its one or two lines. The board has one line
## for each slip in its picture. The first `pinned` lines are the town's own, and those go in
## pairs: the matter, and what comes of it (TownNoticeLines in the engine).
static func notices_of(text: String, pinned: int) -> Array:
    var lines := []
    for raw in text.split("\n", false):
        if raw.strip_edges() != "":
            lines.append(raw.strip_edges())
    var found := []
    var i := 0
    while i < lines.size():
        var take := 2 if i + 1 < mini(pinned, lines.size()) else 1
        found.append(lines.slice(i, i + take))
        i += take
    return found


## The printer's rule with a wax seal for its diamond.
func _sealed_rule() -> Control:
    var seal: Texture2D = load(SEAL_PATH)
    var rule := Control.new()
    var k := _px(10) / 10.0
    var side := seal.get_size() * k
    rule.custom_minimum_size.y = side.y + 4.0 * k
    rule.mouse_filter = Control.MOUSE_FILTER_IGNORE
    rule.draw.connect(func() -> void:
        var c := rule.size / 2.0
        for way in [-1.0, 1.0]:
            rule.draw_line(c + Vector2(way * (side.x / 2.0 + 6.0 * k), 0), c + Vector2(way * 110.0 * k, 0), COLOR_RULE, k)
        rule.draw_texture_rect(seal, Rect2((c - side / 2.0).round(), side), false))
    return rule


func _low_part() -> Control:
    return notices


## As the longest notice needs, whichever one is read.
func _low_part_height() -> float:
    var most := 0.0
    for i in scrolls:
        most = maxf(most, scrolls[i].get_child(0).get_combined_minimum_size().y)
    return most + 2.0 * _px(8)
