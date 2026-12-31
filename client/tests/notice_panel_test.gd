extends SceneTree

## Headless harness for the notices of a village board (client/scripts/notice_panel.gd): one
## notice at a time, with buttons to turn. What every window on parchment does is in
## parchment_window_test.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/notice_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const WELL := "The well by the common is broken.\nThe town pays 6 coins to the hand who mends it."
const RULING := "The Magistrate has ruled on the matter concerning Anne Walker.\nHe found no case. The matter is closed."
const STEW := "The Tavern has fresh stew tonight."
const COW := "A cow has strayed."
const LONG := "Take heed upon the road by the mill, for the snow makes it slippery. "

const TESTS := [
    "_test_the_lines_that_go_together",
    "_test_turning",
    "_test_the_arrow_keys",
    "_test_one_notice_and_none",
    "_test_the_board_changes",
    "_test_the_words_of_strangers",
    "_test_the_seal",
    "_test_the_time",
    "_test_the_sheet_keeps_its_size",
    "_test_a_long_notice_on_a_low_screen",
    "_test_a_finger_on_the_words",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


## As much of World as the window knows.
class Village extends Node2D:
    signal object_content_changed(object_id: String, content_text, content_posted_at, pinned: int)


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
    root.size = Vector2i(1280, 720)
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[notice_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[notice_panel_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _board(text, pinned := 0, posted_at = null) -> CanvasLayer:
    var board: CanvasLayer = load("res://scripts/notice_panel.gd").new()
    board.texture_hook = func(_path: String) -> Texture2D: return null
    root.add_child(board)
    board.show_for_object("board", "Notice Board", text, posted_at, pinned)
    return board


## The words of the notice that shows. More than one that shows is a fault.
func _read(board: CanvasLayer) -> Array:
    var out := []
    for i in board.scrolls:
        if board.scrolls[i].modulate.a > 0.0:
            for label in board.scrolls[i].find_children("*", "Label", true, false):
                out.append(label.text)
    return out


func _turns(board: CanvasLayer) -> Array:
    return [not board.before_button.disabled, board.count_label.text, not board.next_button.disabled]


func _settle() -> void:
    for i in 8:
        await process_frame


## Was the press taken?
func _key(code: Key) -> bool:
    var taken := false
    for down in [true, false]:
        var key := InputEventKey.new()
        key.keycode = code
        key.pressed = down
        root.push_input(key)
        if down:
            taken = root.is_input_handled()
    return taken


# --- the tests ---

func _test_the_lines_that_go_together() -> void:
    var script: GDScript = load("res://scripts/notice_panel.gd")
    var both := [Array(WELL.split("\n")), Array(RULING.split("\n"))]
    _check("nothing", script.notices_of("", 0), [])
    _check("the crier's: a line each", script.notices_of(STEW + "\n" + COW, 0), [[STEW], [COW]])
    _check("the town's: two lines each", script.notices_of(WELL + "\n" + RULING, 4), both)
    _check("the town's, then the crier's", script.notices_of("\n".join([WELL, STEW, COW]), 2), [both[0], [STEW], [COW]])
    _check("bare lines are none", script.notices_of("\n %s \n\n%s\n" % [STEW, COW], 0), [[STEW], [COW]])
    _check("a count of more lines than there are", script.notices_of(WELL, 6), [both[0]])
    _check("a count that is odd: the last is alone", script.notices_of(WELL + "\n" + STEW, 3), [both[0], [STEW]])
    _done()


func _test_turning() -> void:
    var board := _board("\n".join([WELL, STEW, COW]), 2)
    _check("the first notice", [_read(board), _turns(board)], [Array(WELL.split("\n")), [false, "1 of 3", true]])
    board.before_button.pressed.emit()
    _check("nothing before the first", board.at, 0)
    board.next_button.pressed.emit()
    _check("the second", [_read(board), _turns(board)], [[STEW], [true, "2 of 3", true]])
    board.next_button.pressed.emit()
    _check("the last", [_read(board), _turns(board)], [[COW], [true, "3 of 3", false]])
    board.next_button.pressed.emit()
    _check("nothing after the last", board.at, 2)
    board.before_button.pressed.emit()
    _check("and back", _read(board), [STEW])
    board.close()
    board.show_for_object("board", "Notice Board", "\n".join([WELL, STEW, COW]), null, 2)
    _check("opened again: the first", [_read(board), _turns(board)], [Array(WELL.split("\n")), [false, "1 of 3", true]])
    board.free()
    _done()


func _test_the_arrow_keys() -> void:
    var board := _board(STEW + "\n" + COW)
    var taken := _key(KEY_RIGHT)
    _check("right: the next", [_read(board), taken], [[COW], true])
    _key(KEY_RIGHT)
    _check("right at the last: stays", _read(board), [COW])
    _key(KEY_LEFT)
    _check("left: the one before", _read(board), [STEW])
    # The Pay box can come up over it, with fields where the arrows move.
    var pay: CanvasLayer = load("res://scripts/pay_panel.gd").new()
    root.add_child(pay)
    pay.add_to_group("modal_windows")
    pay.open()
    _key(KEY_RIGHT)
    _check("under another window: the keys are for that", _read(board), [STEW])
    pay.free()
    board.close()
    taken = _key(KEY_RIGHT)
    _check("closed: the keys are for the village", [board.at, taken], [0, false])
    board.free()
    _done()


func _test_one_notice_and_none() -> void:
    var board := _board(WELL, 2)
    _check("one notice: no buttons", [_read(board), board.before_button.is_visible_in_tree(), board.next_button.is_visible_in_tree()], [Array(WELL.split("\n")), false, false])
    for nothing in [null, "", " \n "]:
        board.show_for_object("board", "", nothing, "2026-12-30T17:14:00Z")
        _check("a bare board", [_read(board), board.when_label.visible, board.next_button.is_visible_in_tree()], [["The board is bare."], false, false])
    _check("a board with no name of its own", board.title_label.text, "Notice Board")
    board.free()
    _done()


func _test_the_board_changes() -> void:
    var village := Village.new()
    root.add_child(village)
    var board := _board(STEW + "\n" + COW)
    board.attach_world(village)
    board.attach_world(village)
    board.turn(1)
    village.object_content_changed.emit("another", RULING, null, 2)
    _check("another board: nothing", _read(board), [COW])
    village.object_content_changed.emit("board", "\n".join([WELL, STEW, COW]), null, 2)
    _check("the same notice, now the third", [_read(board), board.count_label.text], [[COW], "3 of 3"])
    village.object_content_changed.emit("board", WELL + "\n" + STEW, null, 2)
    _check("it was taken down: the last one", [_read(board), _turns(board)], [[STEW], [true, "2 of 2", false]])
    village.object_content_changed.emit("board", "", null, 0)
    _check("all were", _read(board), ["The board is bare."])
    village.object_content_changed.emit("board", STEW + "\n" + STEW + "\n" + COW, null, 0)
    board.turn(1)
    village.object_content_changed.emit("board", STEW + "\n" + STEW + "\n" + WELL, null, 0)
    _check("two that read the same: he stays on his", board.at, 1)
    board.close()
    village.object_content_changed.emit("board", COW, null, 0)
    _check("closed: it stays closed", board.is_open(), false)
    board.free()
    village.free()
    _done()


## A notice can name a visitor, whose name is a stranger's.
func _test_the_words_of_strangers() -> void:
    var board := _board("[b]Tom[/b] sells rope.")
    _check("no markup", _read(board), ["[b]Tom[/b] sells rope."])
    _check("no label with markup", board.sheet.find_children("*", "RichTextLabel", true, false), [])
    board.free()
    _done()


func _test_the_seal() -> void:
    var board := _board("\n".join([RULING, WELL, STEW]), 4)
    var things: Array = range(3).map(func(i: int) -> int: return board.scrolls[i].get_child(0).get_child_count())
    _check("only under a ruling", things, [3, 2, 1])
    board.free()
    board = _board("Hear ye: the Magistrate has ruled on the matter concerning Anne Walker.")
    _check("not where the crier tells of one", board.scrolls[0].get_child(0).get_child_count(), 1)
    board.free()
    _done()


func _test_the_time() -> void:
    var board := _board(STEW)
    _check("not known: no line", board.when_label.visible, false)
    board.clock = func() -> float: return Time.get_unix_time_from_datetime_string("2026-12-30T19:20:00")
    board.bias = func() -> int: return 0
    board.update_for_object("board", COW, "2026-12-30T17:14:05.123456Z")
    _check("in words", [board.when_label.visible, board.when_label.text], [true, "Posted 2 hours ago"])
    board.free()
    _done()


func _test_the_sheet_keeps_its_size() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    for upright in [false, true]:
        guard._upright = upright
        root.size = Vector2i(720, 1558) if upright else Vector2i(1280, 720)
        var board := _board("\n".join([STEW, LONG.repeat(3), RULING]))
        await _settle()
        var sheet: Rect2 = board.sheet.get_global_rect()
        var button: Vector2 = board.next_button.global_position
        for i in 3:
            _check("upright %s, notice %d: all of it shows" % [upright, i], board.scrolls[i].get_child(0).size.y <= board.scrolls[i].size.y + 0.5, true)
            _check("upright %s, notice %d: the same sheet, the button where it was" % [upright, i],
                [board.sheet.get_global_rect(), board.next_button.global_position], [sheet, button])
            board.turn(1)
            await _settle()
        board.update_for_object("board", STEW + "\n" + COW, null)
        await _settle()
        _check("upright %s, the long one was taken down: smaller" % upright, board.sheet.size.y < sheet.size.y, true)
        board.free()
    guard._upright = false
    root.size = Vector2i(1280, 720)
    _done()


func _bar(board: CanvasLayer, i: int) -> bool:
    return board.scrolls[i].get_v_scroll_bar().visible


func _test_a_long_notice_on_a_low_screen() -> void:
    root.size = Vector2i(1280, 420)
    var board := _board(STEW + "\n" + LONG.repeat(6))
    await _settle()
    _check("the window on the screen", root.get_visible_rect().encloses(board.sheet.get_global_rect()), true)
    _check("the short one does not scroll into bare paper", [_bar(board, 0), board.scrolls[0].get_child(0).size.y <= board.scrolls[0].size.y + 0.5], [false, true])
    board.turn(1)
    await _settle()
    _check("the long one scrolls", [_bar(board, 1), board.scrolls[1].get_child(0).size.y > board.scrolls[1].size.y], [true, true])
    board.scrolls[1].scroll_vertical = 30
    board.turn(-1)
    board.turn(1)
    _check("turned to again: from its top", board.scrolls[1].scroll_vertical, 0)
    board.scrolls[1].scroll_vertical = 30
    board.update_for_object("board", "\n".join([WELL, COW, LONG.repeat(6)]), null, 2)
    board.update_for_object("board", "\n".join([WELL, LONG.repeat(6)]), null, 2)
    await _settle()
    _check("another notice changed, twice: he stays at his place", [board.at, board.scrolls[1].scroll_vertical], [1, 30])
    root.size = Vector2i(1280, 430)
    await _settle()
    _check("resized: too", [board.at, board.scrolls[1].scroll_vertical], [1, 30])
    board.update_for_object("board", STEW + "\n" + "Another. ".repeat(60), null)
    await _settle()
    _check("his was replaced: from the top", [board.at, board.scrolls[1].scroll_vertical], [1, 0])
    for i in 2:
        board.show_for_object("board", "Notice Board", LONG.repeat(6), null)
        await _settle()
        _check("opened again: from the top", board.scrolls[0].scroll_vertical, 0)
        board.scrolls[0].scroll_vertical = 30
        board.close()
    board.free()
    root.size = Vector2i(1280, 720)
    _done()


## The words must leave the touches to their scroll, and the notices that do not show too.
func _test_a_finger_on_the_words() -> void:
    root.size = Vector2i(1280, 420)
    var board := _board("\n".join([STEW, LONG.repeat(6), COW]))
    board.turn(1)
    await _settle()
    var at: Vector2 = board.scrolls[1].get_global_rect().get_center()
    var wheel := InputEventMouseButton.new()
    wheel.button_index = MOUSE_BUTTON_WHEEL_DOWN
    wheel.pressed = true
    wheel.position = at
    wheel.global_position = at
    root.push_input(wheel)
    await _settle()
    _check("over the words: the one that is read scrolls", [board.scrolls[1].scroll_vertical > 0, board.scrolls[2].scroll_vertical], [true, 0])
    board.scrolls[1].scroll_vertical = 0
    # As the touch screen's driver sends it.
    var touch := InputEventScreenTouch.new()
    touch.position = at
    touch.pressed = true
    root.push_input(touch)
    for i in 5:
        var move := InputEventScreenDrag.new()
        move.relative = Vector2(0, -12)
        move.position = at + Vector2(0, -12 * (i + 1))
        root.push_input(move)
        await process_frame
    _check("a finger on the words scrolls the one that is read, and no other",
        [board.scrolls[1].scroll_vertical > 0, board.scrolls[0].scroll_vertical, board.scrolls[2].scroll_vertical], [true, 0, 0])
    touch = touch.duplicate()
    touch.pressed = false
    root.push_input(touch)
    for control in board.scrolls[1].get_child(0).find_children("*", "Control", true, false):
        _check("%s takes no touches" % control, control.mouse_filter, Control.MOUSE_FILTER_IGNORE)
    board.free()
    root.size = Vector2i(1280, 720)
    _done()
