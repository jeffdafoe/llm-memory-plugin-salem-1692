extends SceneTree

## Headless harness for LLM-1591: the village view goes along with the player's
## character on their walks (client/scripts/camera.gd, view_follow.gd).
##
## Covers: a walk starts it, also from far off the screen and a second walk ordered
## during the first; a drag ends it until the next walk, a trembling tap does not;
## the view waits while a finger is down; a zoom or a pinch leaves it on during a
## walk and ends it while they stand; the zoom stays as the player set it; the
## village's edge; the talk panel; whole screen pixels; a window over the village;
## and what starts no follow: the editor, being put somewhere, a wait on the way,
## the step out of an outhouse.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/camera_follow_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## Frames are stepped by hand (_frames), so nothing depends on the clock. Presses go
## in through Input, as the browser's do.

const TESTS := [
    "_test_a_walk_takes_the_view_along",
    "_test_from_off_the_screen",
    "_test_the_same_at_any_frame_rate",
    "_test_a_new_walk_during_a_walk",
    "_test_a_drag_ends_it",
    "_test_a_drag_then_the_wheel_in_one_frame",
    "_test_a_mouse_drag_ends_it",
    "_test_a_trembling_tap_does_not",
    "_test_a_finger_down_holds_the_view",
    "_test_a_walk_that_starts_during_a_drag",
    "_test_a_walk_that_starts_as_a_drag_ends",
    "_test_a_zoom_on_a_walk",
    "_test_a_zoom_while_they_stand",
    "_test_a_pinch_on_a_walk",
    "_test_they_stop_during_a_pinch",
    "_test_the_edge_of_the_village",
    "_test_over_the_talk_panel",
    "_test_whole_screen_pixels",
    "_test_behind_a_window",
    "_test_not_in_the_editor",
    "_test_put_somewhere",
    "_test_no_new_walk",
    "_test_a_glide_gives_way",
    "_test_nobody_there",
]

var _camera: Camera2D = null
var _me: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    # The view stands on whole screen pixels, and the headless window is so small
    # that one of its pixels is many of the village's.
    root.size = Vector2i(1280, 720)
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _current = t
        _fresh()
        call(t)
        _touch(0, Vector2.ZERO, false)
        _touch(1, Vector2.ZERO, false)
        _camera.free()
        if is_instance_valid(_me):
            _me.free()
    for t in TESTS:
        _check("harness — %s ran to its end" % t, _completed.has(t), true)
    print("\n[camera_follow_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[camera_follow_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s — %s: got %s, want %s" % [_current, label, got, want])


func _done() -> void:
    _completed[_current] = true


func _fresh() -> void:
    _camera = load("res://scripts/camera.gd").new()
    root.add_child(_camera)
    # Only _frames moves it.
    _camera.set_process(false)
    _camera.map_bounds = Rect2(-5000, -5000, 10000, 10000)
    _camera.ZOOM_MIN = 0.3
    _camera.position = Vector2.ZERO
    _me = Node2D.new()
    root.add_child(_me)
    _camera.find_pc = func() -> Node2D: return _me


func _walk(number: int) -> void:
    _me.set_meta("walking", {"attempt_id": number})


func _stop() -> void:
    _me.remove_meta("walking")


## `count` frames, the character going `way` world pixels in each.
func _frames(count: int, way := Vector2.ZERO, delta := 0.05) -> void:
    for i in count:
        if is_instance_valid(_me):
            _me.position += way
        _camera._process(delta)


## Where the character is drawn, from the middle of the free part of the screen.
func _off_middle() -> Vector2:
    return (_me.position - _camera.position) * _camera.zoom - Vector2(0, _camera._free_middle())


func _in_the_middle() -> bool:
    return _off_middle().length() < 1.5


func _window(at: Vector2) -> Vector2:
    return root.get_final_transform() * at


func _touch(index: int, at: Vector2, pressed: bool) -> void:
    var e := InputEventScreenTouch.new()
    e.index = index
    e.position = _window(at)
    e.pressed = pressed
    Input.parse_input_event(e)
    Input.flush_buffered_events()


func _move(index: int, at: Vector2) -> void:
    var e := InputEventScreenDrag.new()
    e.index = index
    e.position = _window(at)
    Input.parse_input_event(e)
    Input.flush_buffered_events()


func _mouse(button: MouseButton, at: Vector2, pressed: bool) -> void:
    var e := InputEventMouseButton.new()
    e.button_index = button
    e.position = _window(at)
    e.pressed = pressed
    Input.parse_input_event(e)
    Input.flush_buffered_events()


func _mouse_to(at: Vector2, mask: int) -> void:
    var e := InputEventMouseMotion.new()
    e.position = _window(at)
    e.button_mask = mask
    Input.parse_input_event(e)
    Input.flush_buffered_events()


func _test_a_walk_takes_the_view_along() -> void:
    _me.position = Vector2(200, 100)
    _frames(20)
    _check("standing: the view stays", _camera.position, Vector2.ZERO)
    _walk(1)
    _frames(1)
    _check("sets off after them, not at once", _camera.position.x > 0.0 and not _in_the_middle(), true)
    _frames(60)
    _check("they are in the middle", _in_the_middle(), true)
    # 48 world pixels a second is the walking pace.
    _frames(60, Vector2(2.4, 0))
    _check("in step, a few pixels behind", _off_middle().x > 0.0 and _off_middle().x < 12.0, true)
    _stop()
    _frames(60)
    _check("comes to rest on them", _in_the_middle(), true)
    _check("the zoom is as it was", _camera.zoom, Vector2.ONE)
    _done()


func _test_from_off_the_screen() -> void:
    _me.position = Vector2(-3000, 1500)
    _walk(1)
    _frames(20)
    var half: Vector2 = root.get_visible_rect().size / 2.0
    _check("in sight within a second", absf(_off_middle().x) < half.x and absf(_off_middle().y) < half.y, true)
    _check("and near the middle", _off_middle().length() < 20.0, true)
    _done()


func _test_the_same_at_any_frame_rate() -> void:
    var places: Array = []
    for rate in [20, 60]:
        _camera.position = Vector2.ZERO
        _me.position = Vector2(600, 0)
        _camera._view_follow.on = false
        _walk(rate)
        _frames(rate / 4, Vector2.ZERO, 1.0 / rate)
        places.append(_camera.position.x)
    _check("as far after a quarter of a second", absf(places[0] - places[1]) < 2.0, true)
    _done()


func _test_a_new_walk_during_a_walk() -> void:
    _walk(1)
    _frames(2)
    _drag(Vector2(300, 300), Vector2(100, 300))
    _me.position = Vector2(500, 0)
    _frames(10)
    _check("dragged away", _in_the_middle(), false)
    _walk(2)
    _frames(60)
    _check("a new tap takes it along again", _in_the_middle(), true)
    _done()


func _drag(from: Vector2, to: Vector2) -> void:
    _touch(0, from, true)
    _move(0, to)
    _touch(0, to, false)


func _test_a_drag_ends_it() -> void:
    _walk(1)
    _frames(5)
    # All in one frame.
    _drag(Vector2(300, 300), Vector2(200, 300))
    var at: Vector2 = _camera.position
    _check("the drag moved the view", at.x > 50.0, true)
    _frames(20, Vector2(2.4, 0))
    _check("let go, still walking: stays", _camera.position, at)
    _stop()
    _frames(5)
    _check("they stop: stays", _camera.position, at)
    _walk(2)
    _frames(60)
    _check("their next walk takes it along", _in_the_middle(), true)
    _done()


func _test_a_drag_then_the_wheel_in_one_frame() -> void:
    _walk(1)
    _frames(60)
    _drag(Vector2(300, 300), Vector2(200, 300))
    var pointer := Vector2(100, 100)
    var half: Vector2 = root.get_visible_rect().size / 2.0
    var under := func() -> Vector2: return _camera.position + (pointer - half) / _camera.zoom
    var before: Vector2 = under.call()
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, true)
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, false)
    _check("zoomed", _camera.zoom.x > 1.0, true)
    _check("about the pointer", (under.call() - before).length() < 0.01, true)
    _done()


func _test_a_mouse_drag_ends_it() -> void:
    _walk(1)
    _frames(5)
    _mouse(MOUSE_BUTTON_LEFT, Vector2(300, 300), true)
    _mouse_to(Vector2(250, 300), MOUSE_BUTTON_MASK_LEFT)
    _frames(3)
    _mouse(MOUSE_BUTTON_LEFT, Vector2(250, 300), false)
    var at: Vector2 = _camera.position
    _check("the drag moved the view", at.x > 40.0, true)
    _frames(20, Vector2(2.4, 0))
    _check("stays where it was put", _camera.position, at)
    _done()


func _test_a_trembling_tap_does_not() -> void:
    _walk(1)
    _me.position = Vector2(300, 0)
    _frames(2)
    _drag(Vector2(300, 300), Vector2(304, 303))
    _frames(60)
    _check("goes on after them", _in_the_middle(), true)
    _done()


func _test_a_finger_down_holds_the_view() -> void:
    _walk(1)
    _me.position = Vector2(300, 0)
    _frames(2)
    var at: Vector2 = _camera.position
    _touch(0, Vector2(300, 300), true)
    _frames(10)
    _check("the view waits", _camera.position, at)
    _touch(0, Vector2(300, 300), false)
    _frames(1)
    var first: float = _camera.position.x - at.x
    _check("goes on from there, no jump", first > 0.0 and first < 300.0 * 0.3, true)
    _frames(60)
    _check("and catches up", _in_the_middle(), true)
    _done()


func _test_a_walk_that_starts_during_a_drag() -> void:
    _touch(0, Vector2(300, 300), true)
    _move(0, Vector2(200, 300))
    _frames(2)
    _walk(1)
    _frames(2)
    _touch(0, Vector2(200, 300), false)
    var at: Vector2 = _camera.position
    _frames(20, Vector2(2.4, 0))
    _check("the view is the player's", _camera.position, at)
    _done()


## No frame between the news of the walk and the drag, or the drag's end.
func _test_a_walk_that_starts_as_a_drag_ends() -> void:
    _walk(1)
    _drag(Vector2(300, 300), Vector2(200, 300))
    var at: Vector2 = _camera.position
    _frames(20, Vector2(2.4, 0))
    _check("a whole drag in one frame: the view is the player's", _camera.position, at)
    _touch(0, Vector2(300, 300), true)
    _move(0, Vector2(200, 300))
    _frames(2)
    _walk(2)
    _touch(0, Vector2(200, 300), false)
    at = _camera.position
    _frames(20, Vector2(2.4, 0))
    _check("set off in its last frame: the same", _camera.position, at)
    _walk(3)
    _frames(60)
    _check("their next walk takes it along", _in_the_middle(), true)
    _done()


func _test_a_zoom_on_a_walk() -> void:
    _walk(1)
    _frames(60)
    _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(100, 100), true)
    _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(100, 100), false)
    _check("zoomed", _camera.zoom.x > 1.0, true)
    _check("about them, not the pointer", _in_the_middle(), true)
    var zoom: Vector2 = _camera.zoom
    _frames(60, Vector2(2.4, 0))
    _stop()
    _frames(60)
    _check("still goes along", _in_the_middle(), true)
    _check("at the player's zoom", _camera.zoom, zoom)
    _done()


func _test_a_zoom_while_they_stand() -> void:
    _walk(1)
    _frames(5)
    _stop()
    _frames(5)
    _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(100, 100), true)
    _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(100, 100), false)
    var at: Vector2 = _camera.position
    _check("about the pointer", _in_the_middle(), false)
    _frames(20)
    _check("stays there", _camera.position, at)
    _done()


func _test_a_pinch_on_a_walk() -> void:
    _walk(1)
    _frames(5)
    _touch(0, Vector2(200, 200), true)
    _touch(1, Vector2(400, 200), true)
    _move(0, Vector2(150, 200))
    _move(1, Vector2(450, 200))
    _frames(1)
    var zoom: Vector2 = _camera.zoom
    _check("zoomed", zoom.x > 1.2, true)
    var at: Vector2 = _camera.position
    _frames(5, Vector2(2.4, 0))
    _check("waits for the fingers", _camera.position, at)
    _touch(1, Vector2(450, 200), false)
    # The finger left over slips before it lifts too.
    _move(0, Vector2(120, 200))
    _frames(1)
    _touch(0, Vector2(120, 200), false)
    _frames(60)
    _check("goes along again", _in_the_middle(), true)
    _check("at the zoom the fingers set", _camera.zoom, zoom)

    _stop()
    _frames(5)
    _touch(0, Vector2(200, 200), true)
    _touch(1, Vector2(400, 200), true)
    _move(1, Vector2(500, 260))
    _frames(1)
    _touch(1, Vector2(500, 260), false)
    _touch(0, Vector2(200, 200), false)
    at = _camera.position
    _frames(20)
    _check("while they stand, a pinch frees the view", _camera.position, at)
    _done()


func _test_they_stop_during_a_pinch() -> void:
    _walk(1)
    _frames(20)
    _touch(0, Vector2(200, 200), true)
    _touch(1, Vector2(400, 200), true)
    _frames(1)
    _stop()
    _move(1, Vector2(500, 260))
    _frames(1)
    _touch(1, Vector2(500, 260), false)
    _touch(0, Vector2(200, 200), false)
    var at: Vector2 = _camera.position
    _frames(20)
    _check("they stand by now: the view is the player's", _camera.position, at)
    _done()


func _test_the_edge_of_the_village() -> void:
    _camera.map_bounds = Rect2(-1000, -1000, 4000, 4000)
    _camera.position = Vector2(500, 500)
    _me.position = Vector2(200, 500)
    _walk(1)
    var half: Vector2 = root.get_visible_rect().size / 2.0
    _frames(60, Vector2(-20, 0))
    _check("stops at the edge", absf(_camera.position.x - (-1000 + half.x)) <= 1.0, true)
    _check("they walk on", _me.position.x, -1000.0)
    # Back the other way, the view waits until they are in the middle again.
    var at: Vector2 = _camera.position
    _frames(10, Vector2(20, 0))
    _check("they come back: the view waits", _camera.position, at)
    _frames(60, Vector2(20, 0))
    _stop()
    _frames(60)
    _check("and goes along again", _in_the_middle(), true)
    _done()


func _test_over_the_talk_panel() -> void:
    var size: Vector2 = root.get_visible_rect().size
    var sheet := Panel.new()
    sheet.size = Vector2(size.x, size.y * 0.4)
    sheet.position = Vector2(0, size.y * 0.6)
    sheet.visible = false
    root.add_child(sheet)
    _camera.talk_sheet = sheet
    _walk(1)
    _frames(60)
    var drawn := func() -> float: return (_me.position.y - _camera.position.y) * _camera.zoom.y + size.y / 2.0
    var top: float = _camera._top_bar_height()
    _check("no panel: between the top bar and the screen's end", absf(drawn.call() - (top + size.y) / 2.0) < 1.5, true)
    _stop()
    sheet.visible = true
    _frames(60)
    _check("it opens after the walk: between the two", absf(drawn.call() - (top + size.y * 0.6) / 2.0) < 1.5, true)
    _camera.zoom = Vector2(2, 2)
    _frames(60)
    _check("the same closer up", absf(drawn.call() - (top + size.y * 0.6) / 2.0) < 1.5, true)
    sheet.free()
    _frames(60)
    _check("gone: as before", absf(drawn.call() - (top + size.y) / 2.0) < 1.5, true)
    _done()


func _test_whole_screen_pixels() -> void:
    _camera.zoom = Vector2(1.1, 1.1)
    _walk(1)
    var worst := 0.0
    for i in 40:
        _frames(1, Vector2(2.4, 1.1))
        # Where the world's origin is drawn, in the screen's own pixels.
        var origin: Vector2 = root.get_final_transform().get_scale() \
            * (root.get_visible_rect().size / 2.0 - _camera.position * _camera.zoom)
        worst = maxf(worst, (origin - origin.round()).length())
    _check("the world stands on whole pixels", worst < 0.02, true)
    _done()


func _test_behind_a_window() -> void:
    _touch(0, Vector2(300, 300), true)
    _camera.modal_open = true
    _touch(0, Vector2(300, 300), false)
    _walk(1)
    _me.position = Vector2(300, 0)
    _frames(60)
    _check("goes along behind it", _in_the_middle(), true)
    _camera.modal_open = false
    _me.position = Vector2(600, 0)
    _frames(60)
    _check("a release the window took holds nothing", _in_the_middle(), true)
    _done()


func _test_not_in_the_editor() -> void:
    _walk(1)
    _frames(5)
    _camera.editor_active = true
    var at: Vector2 = _camera.position
    _frames(20, Vector2(5, 0))
    _walk(2)
    _frames(20, Vector2(5, 0))
    _check("the editor's view stays", _camera.position, at)
    _camera.editor_active = false
    _frames(20, Vector2(5, 0))
    _check("closed during the walk: stays", _camera.position, at)
    _walk(3)
    _frames(60)
    _check("the next walk takes it along", _in_the_middle(), true)
    _done()


func _test_put_somewhere() -> void:
    _me.position = Vector2(700, 300)
    _frames(20)
    _check("carried, woken or back: the view stays", _camera.position, Vector2.ZERO)
    _done()


func _test_no_new_walk() -> void:
    _walk(1)
    _frames(5)
    _drag(Vector2(300, 300), Vector2(200, 300))
    var at: Vector2 = _camera.position
    # A wait or another way round: the same walk's number.
    _me.set_meta("walking", {"attempt_id": 1, "waits": true})
    _frames(5, Vector2(2.4, 0))
    _stop()
    _frames(1)
    _me.set_meta("walking", {"attempt_id": 0, "outhouse": true})
    _frames(20, Vector2(2.4, 0))
    _check("the view stays", _camera.position, at)
    _done()


## After a reconnect main.gd glides to them; on a walk the follow does that itself.
func _test_a_glide_gives_way() -> void:
    _camera.center_on(Vector2(1000, 0))
    _walk(1)
    _frames(1)
    _check("the glide ends", _camera._center_on_tween.is_valid(), false)
    _done()


func _test_nobody_there() -> void:
    _walk(1)
    _frames(2)
    var at: Vector2 = _camera.position
    _me.free()
    _camera.find_pc = func() -> Node2D: return null
    _frames(5)
    _check("the village is loading again: the view stays", _camera.position, at)
    _done()
