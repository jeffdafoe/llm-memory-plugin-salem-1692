extends SceneTree

## Headless harness for LLM-1372: the open talk panel docks along the bottom of
## the screen, centered and at most 960 wide, as short as its content allows;
## the top-edge grip drags the height only, and the saved height is the
## player's request, never a floor that our keyboard or a long draft raised.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/talk_panel_dock_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The panel saves the dragged height to user://talk_panel_height.json; the
## harness keeps any file already there and puts it back at the end.

const TESTS := [
    "_test_rests_docked_at_content_minimum",
    "_test_grip_centered_on_top_edge",
    "_test_click_saves_nothing",
    "_test_sideways_drag_keeps_capped_preference",
    "_test_drag_blocked_when_floor_above_cap",
    "_test_moved_dock_grip_still_takes_a_press",
    "_test_drag_up_saves_the_request",
    "_test_drag_to_floor_resets_to_automatic",
    "_test_saved_height_is_capped_not_raised",
    "_test_keyboard_grows_panel_without_saving",
    "_test_input_grows_to_four_lines",
    "_test_tablet_panel_stays_centered",
    "_test_phone_panel_runs_edge_to_edge",
    "_test_phone_focus_and_tap_keep_the_dock",
    "_test_upright_phone_panel_fills_under_the_room",
]

const HEIGHT_PATH := "user://talk_panel_height.json"

var _talk: CanvasLayer = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _saved_file := ""
var _had_file := false


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _had_file = FileAccess.file_exists(HEIGHT_PATH)
    if _had_file:
        _saved_file = FileAccess.get_file_as_string(HEIGHT_PATH)
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
        if _talk != null:
            _talk.free()
            _talk = null
    _restore_height_file()
    _check_all_tests_ran()
    print("\n[talk_panel_dock_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[talk_panel_dock_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _check_near(label: String, got: float, want: float) -> void:
    _check(label, absf(got - want) <= 0.5, true)
    if absf(got - want) > 0.5:
        printerr("       %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


func _restore_height_file() -> void:
    if _had_file:
        var f := FileAccess.open(HEIGHT_PATH, FileAccess.WRITE)
        if f != null:
            f.store_string(_saved_file)
    elif FileAccess.file_exists(HEIGHT_PATH):
        DirAccess.remove_absolute(ProjectSettings.globalize_path(HEIGHT_PATH))


## A talk panel shown open, with no saved height. touch builds it as on a
## touch device, with our keyboard. A phone layout is set by the caller
## (_set_phone), since the panel reads it on every layout pass.
func _open_panel(touch: bool = false) -> void:
    if FileAccess.file_exists(HEIGHT_PATH):
        DirAccess.remove_absolute(ProjectSettings.globalize_path(HEIGHT_PATH))
    var guard: Node = root.get_node("OrientationGuard")
    var was_touch: bool = guard._touch_text
    guard._touch_text = touch
    _talk = load("res://scripts/talk_panel.gd").new()
    root.add_child(_talk)
    guard._touch_text = was_touch
    # No server here: the panel's /pc/me request fails, and its failure path
    # (_set_no_pc_state) would hide the sheet mid-test.
    _talk.refresh_timer.stop()
    if _talk.http_me.request_completed.is_connected(_talk._on_me_completed):
        _talk.http_me.request_completed.disconnect(_talk._on_me_completed)
    _talk.sheet_anchor.visible = true
    await _settle()


func _settle() -> void:
    for i in 3:
        await process_frame


func _viewport() -> Vector2:
    return root.get_visible_rect().size


func _sheet() -> Control:
    return _talk.talk_sheet


func _press_grip(at_y: float) -> void:
    var press := InputEventMouseButton.new()
    press.button_index = MOUSE_BUTTON_LEFT
    press.pressed = true
    press.global_position = Vector2(640, at_y)
    _talk._on_resize_grip_input(press)


func _move_to(at_y: float, at_x: float = 640.0) -> void:
    var motion := InputEventMouseMotion.new()
    motion.global_position = Vector2(at_x, at_y)
    _talk._input(motion)


func _release() -> void:
    var release := InputEventMouseButton.new()
    release.button_index = MOUSE_BUTTON_LEFT
    release.pressed = false
    _talk._input(release)


func _test_rests_docked_at_content_minimum() -> void:
    await _open_panel()
    var vp := _viewport()
    var rect := _sheet().get_global_rect()
    _check("no saved height: no custom height", _sheet().custom_minimum_size.y, 0.0)
    _check_near("height is the content's minimum", rect.size.y, _sheet().get_minimum_size().y)
    _check_near("960 wide", rect.size.x, minf(960.0, vp.x - 40.0))
    _check_near("centered", rect.position.x, (vp.x - rect.size.x) / 2.0)
    _check_near("flush with the bottom edge", rect.end.y, vp.y)
    _check("short: under a third of the screen", rect.size.y < vp.y / 3.0, true)
    _check("the log keeps room for lines", _talk.log_scroll.size.y >= _talk._log_min_height(), true)
    _done()


func _test_grip_centered_on_top_edge() -> void:
    await _open_panel()
    var sheet := _sheet().get_global_rect()
    var grip := (_talk.resize_grip as Control).get_global_rect()
    _check("grip shown on desktop", _talk.resize_grip.is_visible_in_tree(), true)
    _check_near("grip on the top edge", grip.position.y, sheet.position.y)
    _check_near("grip centered", grip.get_center().x, sheet.get_center().x)
    # Inside the sheet's rect, so the camera's sheet registration covers it.
    _check("grip inside the sheet", sheet.encloses(grip), true)
    _done()


func _test_click_saves_nothing() -> void:
    await _open_panel()
    _talk._persisted_panel_height = 300.0
    _press_grip(500.0)
    _release()
    _check("a click keeps the saved height", _talk._persisted_panel_height, 300.0)
    _check("a click writes no file", FileAccess.file_exists(HEIGHT_PATH), false)
    _done()


func _test_sideways_drag_keeps_capped_preference() -> void:
    await _open_panel()
    var cap: float = _viewport().y * 0.5
    _talk._persisted_panel_height = cap + 200.0
    _talk._update_responsive_layout()
    await _settle()
    _check_near("a preference past the cap shows capped", _sheet().size.y, cap)
    _press_grip(500.0)
    _move_to(500.0, 900.0)
    _release()
    _check("a sideways move keeps the preference", _talk._persisted_panel_height, cap + 200.0)
    _check("a sideways move writes no file", FileAccess.file_exists(HEIGHT_PATH), false)
    # Up and back down to where it started: no change, nothing saved.
    _press_grip(500.0)
    _move_to(450.0)
    _move_to(500.0)
    _release()
    _check("a drag back to its start keeps the preference", _talk._persisted_panel_height, cap + 200.0)
    _done()


func _test_drag_blocked_when_floor_above_cap() -> void:
    await _open_panel()
    _talk._persisted_panel_height = 300.0
    # Content taller than half the screen, as our keyboard on a short screen.
    _talk.log_scroll.custom_minimum_size.y = _viewport().y
    await _settle()
    var start: float = _sheet().size.y
    _check("the floor is above the cap", _sheet().get_minimum_size().y > _viewport().y * 0.5, true)
    _press_grip(500.0)
    _move_to(300.0)
    await _settle()
    _check_near("no room to drag: the height stays", _sheet().size.y, start)
    _release()
    _check("a blocked drag keeps the preference", _talk._persisted_panel_height, 300.0)
    _check("a blocked drag writes no file", FileAccess.file_exists(HEIGHT_PATH), false)
    _done()


func _test_moved_dock_grip_still_takes_a_press() -> void:
    await _open_panel()
    var before := (_talk.resize_grip as Control).get_global_rect()
    var size_before: Vector2 = _sheet().size
    # Move the dock without resizing the sheet: lift it 60 off the bottom.
    _talk.sheet_anchor.add_theme_constant_override("margin_bottom", 60)
    await _settle()
    var sheet := _sheet().get_global_rect()
    var grip := (_talk.resize_grip as Control).get_global_rect()
    _check("the sheet kept its size", sheet.size, size_before)
    _check_near("the grip moved with the sheet", grip.position.y, before.position.y - 60.0)
    _check("the moved grip is still inside the sheet", sheet.encloses(grip), true)
    # A real press through the viewport at the grip's new center starts a drag.
    var press := InputEventMouseButton.new()
    press.button_index = MOUSE_BUTTON_LEFT
    press.pressed = true
    press.position = grip.get_center()
    press.global_position = grip.get_center()
    # In viewport coordinates: the headless window is smaller than the
    # viewport, and push_input would otherwise rescale the position.
    root.push_input(press, true)
    await process_frame
    _check("a press on the moved grip starts a drag", _talk._resize_dragging, true)
    _release()
    _done()


func _test_drag_up_saves_the_request() -> void:
    await _open_panel()
    var start: float = _sheet().size.y
    _press_grip(500.0)
    _move_to(420.0)
    await _settle()
    _check_near("dragging up 80 grows the panel by 80", _sheet().size.y, start + 80.0)
    _release()
    _check_near("the request is saved", _talk._persisted_panel_height, start + 80.0)
    _check("the file is written", FileAccess.file_exists(HEIGHT_PATH), true)
    _move_to(100.0)
    _check_near("no drag after release", _sheet().custom_minimum_size.y, start + 80.0)
    # Dragging far up stops at half the screen.
    _press_grip(500.0)
    _move_to(-2000.0)
    _release()
    _check_near("capped at half the screen", _talk._persisted_panel_height, _viewport().y * 0.5)
    _done()


func _test_drag_to_floor_resets_to_automatic() -> void:
    await _open_panel()
    _talk._persisted_panel_height = 300.0
    _talk._update_responsive_layout()
    await _settle()
    _press_grip(500.0)
    _move_to(900.0)
    _release()
    await _settle()
    _check("dragged to the floor: automatic again", _talk._persisted_panel_height, 0.0)
    _check("no custom height", _sheet().custom_minimum_size.y, 0.0)
    _check_near("back at the content's minimum", _sheet().size.y, _sheet().get_minimum_size().y)
    _done()


func _test_saved_height_is_capped_not_raised() -> void:
    await _open_panel()
    _talk._persisted_panel_height = 5000.0
    _talk._update_responsive_layout()
    _check_near("a saved height past half the screen is capped", _sheet().custom_minimum_size.y, _viewport().y * 0.5)
    _talk._persisted_panel_height = 10.0
    _talk._update_responsive_layout()
    _check("a saved height below the floor is not raised to it", _sheet().custom_minimum_size.y, 10.0)
    await _settle()
    _check_near("the floor governs what shows", _sheet().size.y, _sheet().get_minimum_size().y)
    _check("the preference itself is untouched", _talk._persisted_panel_height, 10.0)
    _done()


func _test_keyboard_grows_panel_without_saving() -> void:
    await _open_panel(true)
    var resting: float = _sheet().size.y
    _talk._show_own_keyboard()
    _talk._update_responsive_layout()
    await _settle()
    _check("keyboard up: the panel grows", _sheet().size.y > resting + 100.0, true)
    _check("keyboard up: no custom height set", _sheet().custom_minimum_size.y, 0.0)
    _check("keyboard up: nothing saved", _talk._persisted_panel_height, 0.0)
    _check_near("keyboard up: still flush with the bottom", _sheet().get_global_rect().end.y, _viewport().y)
    _talk._hide_own_keyboard()
    _talk._update_responsive_layout()
    await _settle()
    _check_near("keyboard down: back to the resting height", _sheet().size.y, resting)
    _done()


func _test_input_grows_to_four_lines() -> void:
    await _open_panel()
    var input: TextEdit = _talk.speech_input
    var one_line: float = input.size.y
    input.insert_text_at_caret("A bowl of stew, if you please.")
    await _settle()
    _check_near("a short line stays one line", input.size.y, one_line)
    var long_text := ""
    for i in 40:
        long_text += "Four coins is too dear for a bowl, John, and I will say so again. "
    input.insert_text_at_caret(long_text)
    await _settle()
    _check("a long draft wraps past four lines", input.get_total_visible_line_count() > 4, true)
    var style := input.get_theme_stylebox("normal")
    var four_lines: float = 4.0 * input.get_line_height() + style.get_minimum_size().y
    _check_near("the field stops at four lines", input.size.y, four_lines)
    _check("the panel stays on the screen", _sheet().get_global_rect().position.y >= 0.0, true)
    input.text = ""
    _talk._fit_speech_input()
    await _settle()
    _check_near("cleared: back to one line", input.size.y, one_line)
    _done()


func _set_phone(phone: bool) -> void:
    root.get_node("OrientationGuard")._phone = phone


## LLM-1402: a touch device that is not a phone (Wendy's tablet) keeps the
## desktop layout: 960 wide, centered, the grip shown.
func _test_tablet_panel_stays_centered() -> void:
    await _open_panel(true)
    var vp := _viewport()
    var rect := _sheet().get_global_rect()
    _check("tablet: not the phone layout", _talk.is_mobile, false)
    _check_near("tablet: 960 wide", rect.size.x, minf(960.0, vp.x - 40.0))
    _check_near("tablet: centered", rect.position.x, (vp.x - rect.size.x) / 2.0)
    _check("tablet: grip shown", _talk.resize_grip.is_visible_in_tree(), true)
    _done()


## LLM-1402: on a phone the panel and our keyboard run the screen's full
## width, so the outer keys are at the phone's sides under the thumbs. The
## grip and the saved height work as elsewhere.
func _test_phone_panel_runs_edge_to_edge() -> void:
    _set_phone(true)
    await _open_panel(true)
    var vp := _viewport()
    var rect := _sheet().get_global_rect()
    _check("phone: the phone layout", _talk.is_mobile, true)
    _check_near("phone: starts at the left edge", rect.position.x, 0.0)
    _check_near("phone: full width", rect.size.x, vp.x)
    _check_near("phone: flush with the bottom edge", rect.end.y, vp.y)
    _check("phone: grip shown", _talk.resize_grip.is_visible_in_tree(), true)
    _talk._show_own_keyboard()
    _talk._update_responsive_layout()
    await _settle()
    var keys: Rect2 = _talk.own_keyboard.get_global_rect()
    # Only the panel's padding (14 px) and border lie between a key and the
    # screen's edge.
    _check("phone: keyboard reaches the left edge", keys.position.x <= 20.0, true)
    _check("phone: keyboard reaches the right edge", keys.end.x >= vp.x - 20.0, true)
    _check_near("phone: keyboard up, still full width", _sheet().get_global_rect().size.x, vp.x)
    _talk._persisted_panel_height = 300.0
    _talk._hide_own_keyboard()
    _talk._update_responsive_layout()
    await _settle()
    _check_near("phone: a saved height applies", _sheet().size.y, maxf(300.0, _sheet().get_minimum_size().y))
    _check_near("phone: the saved height keeps full width", _sheet().get_global_rect().size.x, vp.x)
    _set_phone(false)
    _done()


## LLM-1402: on a phone the real path (focus the field, tap it for our
## keyboard, then focus leaves) settles to the same dock: full width, flush
## with the bottom, the saved height kept. The focus handler's phone-only
## refit (_mobile_refit_after_keyboard) runs here for the first time.
func _test_phone_focus_and_tap_keep_the_dock() -> void:
    _set_phone(true)
    await _open_panel(true)
    _talk._persisted_panel_height = 300.0
    _talk._update_responsive_layout()
    await _settle()
    var vp := _viewport()
    var resting: float = _sheet().size.y
    _check_near("phone: the saved height applies", resting, maxf(300.0, _sheet().get_minimum_size().y))
    _talk.speech_input.grab_focus()
    var tap := InputEventMouseButton.new()
    tap.button_index = MOUSE_BUTTON_LEFT
    tap.pressed = true
    _talk._on_speech_input_gui_input(tap)
    # The refit waits two frames after focus.
    await _settle()
    await _settle()
    _check("focused and tapped: our keyboard up", _talk.own_keyboard.visible, true)
    _check_near("focused: full width", _sheet().get_global_rect().size.x, vp.x)
    _check_near("focused: flush with the bottom", _sheet().get_global_rect().end.y, vp.y)
    _talk.speech_input.release_focus()
    await _settle()
    await _settle()
    _check("focus left: our keyboard down", _talk.own_keyboard.visible, false)
    _check_near("focus left: full width", _sheet().get_global_rect().size.x, vp.x)
    _check_near("focus left: back to the saved height", _sheet().size.y, resting)
    _check("focus left: the saved height kept", _talk._persisted_panel_height, 300.0)
    _set_phone(false)
    _done()


## LLM-1410: on a phone held upright the panel reaches up to the room window,
## with no grip, and saves nothing; without a room its own height rules again.
func _test_upright_phone_panel_fills_under_the_room() -> void:
    await _open_panel(true)
    var guard: Node = root.get_node("OrientationGuard")
    var was_phone: bool = guard._phone
    guard._phone = true
    _talk._update_responsive_layout()
    await _settle()
    var sideways_rest: float = _sheet().size.y
    guard._upright = true
    _talk._update_responsive_layout()
    await _settle()
    var rest: float = _sheet().size.y
    var bottom := _viewport().y - rest - 150.0
    _press_grip(bottom)
    _talk.set_room_bottom(bottom)
    await _settle()
    _check_near("reaches up to the room", _sheet().get_global_rect().position.y, bottom)
    _check("the grip is off", _talk.resize_grip.visible, false)
    _check("a drag under way ends", _talk._resize_dragging, false)
    _check("nothing saved", _talk._persisted_panel_height, 0.0)
    _talk.set_room_bottom(0.0)
    await _settle()
    _check_near("no room: its own height", _sheet().size.y, rest)
    _check("no room: the grip is back", _talk.resize_grip.visible, true)
    guard._upright = false
    _talk.set_room_bottom(bottom)
    await _settle()
    _check_near("sideways: a room does not set the height", _sheet().size.y, sideways_rest)
    guard._phone = was_phone
    _done()
