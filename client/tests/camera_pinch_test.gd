extends SceneTree

## Headless harness for the LLM-704 two-finger pinch (client/scripts/camera.gd).
## Godot's web build delivers a touch pinch as two InputEventScreenDrag
## streams, never as InputEventMagnifyGesture, so the camera tracks fingers by
## index and zooms by the change in their span.
##
## Every event goes in through Input, as the browser's do: Input merges drags,
## adds the mouse events it emulates from the first finger, and delivers them.
## _touch and _move build the events as Godot 4.8's web build does
## (DisplayServerWeb::_touch_callback), `relative` included: it is measured from
## the last finger in the same place in the browser's list of changed touches,
## not from the same finger.
##
## Covers: the zoom follows the fingers' span; the world point under their
## midpoint stays under it; the zoom limits; nothing moves when a finger lands
## or lifts, or on the first drag of the finger that stays; two fingers moving
## together pan and do not zoom, also at a zoom limit; trembling fingers do not
## zoom; one finger still pans, but not one that landed on a panel; a modal;
## three fingers; and touch_gesture_was_pinch, the flag main.gd reads so a finger from a pinch
## never walks the player.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/camera_pinch_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The camera runs in the tree (zoom math reads the viewport size). It follows a
## pinch once a frame, so _move waits for one.

const TESTS := [
    "_test_spread_doubles_the_picture_off_centre",
    "_test_pinch_halves_the_picture_off_centre",
    "_test_one_moving_finger_keeps_the_midpoint",
    "_test_zoom_stops_at_its_limits",
    "_test_two_fingers_moving_together_pan",
    "_test_landing_finger_moves_nothing",
    "_test_lifting_either_finger_moves_nothing",
    "_test_move_and_lift_in_one_frame",
    "_test_trembling_fingers_do_not_zoom",
    "_test_second_finger_marks_pinch_until_next_gesture",
    "_test_one_finger_still_pans",
    "_test_finger_from_a_panel_does_not_pan",
    "_test_pinch_with_a_finger_from_a_panel",
    "_test_finger_lifted_under_modal_is_forgotten",
    "_test_pinch_under_modal_or_panel_does_nothing",
    "_test_pinch_under_modal_closed_in_the_same_frame",
    "_test_finger_that_never_landed_is_ignored",
    "_test_third_finger_keeps_first_pair",
    "_test_third_finger_lands_between_two_drags",
    "_test_third_finger_takes_over_from_a_lifted_one",
]

var _camera: Camera2D = null
var _web_slots := {}  # place in the changed-touches list -> last window position there
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    await _run_all()
    _check_all_tests_ran()
    print("\n[camera_pinch_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[camera_pinch_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _check_near(label: String, got: float, want: float) -> void:
    _check(label, absf(got - want) < 0.001, true)
    if absf(got - want) >= 0.001:
        printerr("       %s: got %f, want %f" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        _fresh_camera()
        await call(t)
        _camera.free()
        for index in 3:
            _touch(index, Vector2.ZERO, false)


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


## A camera at zoom 1 in the middle of a map with room on every side, with the
## ZOOM_MIN floor low enough that a pinch-out has room.
func _fresh_camera() -> void:
    _camera = load("res://scripts/camera.gd").new()
    root.add_child(_camera)
    _camera.map_bounds = Rect2(-5000, -5000, 10000, 10000)
    _camera.ZOOM_MIN = 0.3
    _camera.zoom = Vector2.ONE
    _camera.position = Vector2.ZERO


## The canvas is what the camera works in; events carry window positions, and the
## headless window is far smaller than the canvas.
func _window(at: Vector2) -> Vector2:
    return root.get_final_transform() * at


## A finger lands or lifts. The browser lists only that finger as changed.
func _touch(index: int, at: Vector2, pressed: bool) -> void:
    var e := InputEventScreenTouch.new()
    e.index = index
    e.position = _window(at)
    e.pressed = pressed
    _web_slots[0] = e.position
    Input.parse_input_event(e)
    Input.flush_buffered_events()


## Fingers move in one browser event: finger index -> its new canvas position.
func _move(fingers: Dictionary) -> void:
    var slot := 0
    for index in fingers:
        var e := InputEventScreenDrag.new()
        e.index = index
        e.position = _window(fingers[index])
        e.relative = e.position - _web_slots.get(slot, Vector2.ZERO)
        _web_slots[slot] = e.position
        slot += 1
        Input.parse_input_event(e)
    Input.flush_buffered_events()
    # process_frame comes before the nodes' _process, so the second one is
    # after it.
    await process_frame
    await process_frame


## The world point drawn at a canvas position.
func _world_at(at: Vector2) -> Vector2:
    return _camera.position + (at - root.get_visible_rect().size / 2.0) / _camera.zoom.x


func _check_close(label: String, got: Vector2, want: Vector2, within: float) -> void:
    var ok := got.distance_to(want) <= within
    _check(label, ok, true)
    if not ok:
        printerr("       %s: got %s, want %s" % [label, got, want])


func _check_zoom(label: String, want: float) -> void:
    var ok := absf(_camera.zoom.x - want) <= want * 0.05
    _check(label, ok, true)
    if not ok:
        printerr("       %s: got %f, want about %f" % [label, _camera.zoom.x, want])


func _test_spread_doubles_the_picture_off_centre() -> void:
    var held := _world_at(Vector2(350, 300))
    _touch(0, Vector2(250, 300), true)
    _touch(1, Vector2(450, 300), true)
    for k in range(1, 11):
        await _move({0: Vector2(250 - 10 * k, 300), 1: Vector2(450 + 10 * k, 300)})
        _check_close("spread step %d keeps the point under the fingers" % k, _world_at(Vector2(350, 300)), held, 0.1)
    _check_zoom("span x2 doubles the picture", 2.0)
    _done()


func _test_pinch_halves_the_picture_off_centre() -> void:
    var held := _world_at(Vector2(900, 800))
    _touch(0, Vector2(700, 800), true)
    _touch(1, Vector2(1100, 800), true)
    for k in range(1, 11):
        await _move({0: Vector2(700 + 10 * k, 800), 1: Vector2(1100 - 10 * k, 800)})
        _check_close("pinch step %d keeps the point under the fingers" % k, _world_at(Vector2(900, 800)), held, 0.1)
    _check_zoom("span x0.5 halves the picture", 0.5)
    _done()


## One finger rests and the other does all the moving: the midpoint travels.
func _test_one_moving_finger_keeps_the_midpoint() -> void:
    var held := _world_at(Vector2(400, 300))
    _touch(0, Vector2(300, 300), true)
    _touch(1, Vector2(500, 300), true)
    await _move({1: Vector2(600, 340)})
    await _move({1: Vector2(700, 380)})
    _check_close("the point follows the midpoint", _world_at(Vector2(500, 340)), held, 0.1)
    _done()


func _test_zoom_stops_at_its_limits() -> void:
    _touch(0, Vector2(500, 600), true)
    _touch(1, Vector2(600, 600), true)
    await _move({0: Vector2(200, 600), 1: Vector2(1000, 600)})
    _check_near("zoom stops at ZOOM_MAX", _camera.zoom.x, _camera.ZOOM_MAX)
    await _move({0: Vector2(560, 600), 1: Vector2(600, 600)})
    _check_near("zoom stops at ZOOM_MIN", _camera.zoom.x, _camera.ZOOM_MIN)
    _done()


func _test_two_fingers_moving_together_pan() -> void:
    for zoom_level in [1.0, _camera.ZOOM_MAX, 0.6]:
        _camera.ZOOM_MIN = 0.6
        _camera.zoom = Vector2(zoom_level, zoom_level)
        _camera.position = Vector2.ZERO
        var held := _world_at(Vector2(500, 600))
        _touch(0, Vector2(400, 600), true)
        _touch(1, Vector2(600, 600), true)
        for k in range(1, 6):
            await _move({0: Vector2(400 - 30 * k, 600), 1: Vector2(600 - 30 * k, 600)})
        _check_near("moving together at zoom %.1f does not zoom" % zoom_level, _camera.zoom.x, zoom_level)
        _check_close("moving together at zoom %.1f takes the village along" % zoom_level, _world_at(Vector2(350, 600)), held, 0.1)
        _touch(1, Vector2(450, 600), false)
        _touch(0, Vector2(250, 600), false)
    _done()


## A second finger that lands late, in the middle of a one-finger drag.
func _test_landing_finger_moves_nothing() -> void:
    _touch(0, Vector2(300, 300), true)
    await _move({0: Vector2(340, 300)})
    var position: Vector2 = _camera.position
    _touch(1, Vector2(800, 700), true)
    await process_frame
    _check("the view stays when the second finger lands", _camera.position, position)
    _check("the zoom stays when the second finger lands", _camera.zoom, Vector2.ONE)
    await _move({0: Vector2(341, 300)})
    _check_close("its first drag moves the view a little", _camera.position, position, 2.0)
    _done()


func _test_lifting_either_finger_moves_nothing() -> void:
    for lifted in [0, 1]:
        _camera.position = Vector2.ZERO
        var spots := [Vector2(300, 300), Vector2(700, 500)]
        _touch(0, spots[0], true)
        _touch(1, spots[1], true)
        spots = [Vector2(280, 300), Vector2(720, 500)]
        await _move({0: spots[0], 1: spots[1]})
        var position: Vector2 = _camera.position
        var zoom: Vector2 = _camera.zoom
        _touch(lifted, spots[lifted], false)
        await process_frame
        _check("finger %d lifts: the view stays" % lifted, _camera.position, position)
        var stays: int = 1 - lifted
        await _move({stays: spots[stays] + Vector2(1, 0)})
        _check_close("finger %d lifted: the other's first pixel is no jump" % lifted, _camera.position, position, 3.0)
        await _move({stays: spots[stays] + Vector2(41, 0)})
        _check("finger %d lifted: the other pans on" % lifted, _camera.position.x < position.x - 20.0, true)
        _check("finger %d lifted: the other does not zoom" % lifted, _camera.zoom, zoom)
        _touch(stays, spots[stays] + Vector2(41, 0), false)
    _done()


## The last move of a pinch and the lift can come in the same frame: the move
## still counts, and the lift adds nothing.
func _test_move_and_lift_in_one_frame() -> void:
    _touch(0, Vector2(300, 600), true)
    _touch(1, Vector2(500, 600), true)
    _move({0: Vector2(200, 600), 1: Vector2(600, 600)})
    _touch(1, Vector2(600, 600), false)
    _check_zoom("the last move zoomed", 2.0)
    await process_frame
    await process_frame
    _check_zoom("and only once", 2.0)
    _done()


func _test_trembling_fingers_do_not_zoom() -> void:
    _touch(0, Vector2(500, 600), true)
    _touch(1, Vector2(700, 600), true)
    await _move({0: Vector2(450, 600), 1: Vector2(750, 600)})
    await _move({0: Vector2(448, 600), 1: Vector2(752, 600)})
    var zoom: Vector2 = _camera.zoom
    var position: Vector2 = _camera.position
    for k in 10:
        var shake := 2.0 if k % 2 == 0 else 0.0
        await _move({0: Vector2(448 + shake, 600), 1: Vector2(752 - shake, 600)})
        _check("tremble %d leaves the zoom" % k, _camera.zoom, zoom)
        _check_close("tremble %d leaves the view" % k, _camera.position, position, 0.1)
    _done()


## The flag main.gd reads: false for a plain tap, true once a second finger
## lands (and stays true through the release), false again at the next tap.
func _test_second_finger_marks_pinch_until_next_gesture() -> void:
    _touch(0, Vector2(300, 300), true)
    _check("one finger is not a pinch", _camera.touch_gesture_was_pinch, false)
    _touch(1, Vector2(400, 300), true)
    _check("second finger marks a pinch", _camera.touch_gesture_was_pinch, true)
    _touch(1, Vector2(400, 300), false)
    _touch(0, Vector2(300, 300), false)
    _check("still a pinch when the last finger lifts", _camera.touch_gesture_was_pinch, true)
    _touch(0, Vector2(300, 300), true)
    _check("next first finger clears it", _camera.touch_gesture_was_pinch, false)
    _done()


## The first finger pans twice, by its own drag and by the mouse motion that
## Input emulates from it, so the village moves two pixels for one.
func _test_one_finger_still_pans() -> void:
    _touch(0, Vector2(300, 300), true)
    await _move({0: Vector2(280, 300)})
    _check_close("one-finger drag pans", _camera.position, Vector2(40, 0), 0.01)
    _check("one-finger drag leaves zoom alone", _camera.zoom, Vector2.ONE)
    _done()


## A panel at the left of the screen, as the game menu is at the right.
func _panel() -> Control:
    var panel := Control.new()
    root.add_child(panel)
    panel.position = Vector2(0, 200)
    panel.size = Vector2(300, 400)
    _camera.register_ui_panel(panel)
    return panel


## LLM-1644: until it is lifted. Its next drag, from the map, pans.
func _test_finger_from_a_panel_does_not_pan() -> void:
    var panel := _panel()
    _touch(0, Vector2(200, 300), true)
    await _move({0: Vector2(400, 300)})
    await _move({0: Vector2(500, 300)})
    _check("off the panel: the view stays", _camera.position, Vector2.ZERO)
    _touch(0, Vector2(500, 300), false)
    _touch(0, Vector2(500, 300), true)
    await _move({0: Vector2(480, 300)})
    _check_close("lifted, then a drag on the map: pans", _camera.position, Vector2(40, 0), 0.01)
    panel.free()
    _done()


## LLM-1644: it pinches as any other. When the other finger lifts, it still does
## not pan; when it lifts itself, the other one does.
func _test_pinch_with_a_finger_from_a_panel() -> void:
    for lifted in [1, 0]:
        _camera.zoom = Vector2.ONE
        _camera.position = Vector2.ZERO
        var panel := _panel()
        _touch(0, Vector2(250, 300), true)
        _touch(1, Vector2(450, 300), true)
        var held := _world_at(Vector2(350, 300))
        await _move({0: Vector2(350, 300), 1: Vector2(750, 300)})
        _check_zoom("finger %d to lift: span x2 doubles the picture" % lifted, 2.0)
        _check_close("finger %d to lift: about the fingers" % lifted, _world_at(Vector2(550, 300)), held, 0.1)
        var position: Vector2 = _camera.position
        var stays: int = 1 - lifted
        var at := Vector2(350 + 400 * stays, 300)
        _touch(lifted, Vector2(350 + 400 * lifted, 300), false)
        await _move({stays: at + Vector2(40, 0)})
        _check("finger %d lifted: does the other pan" % lifted, _camera.position.x < position.x - 10.0, stays == 1)
        if stays == 0:
            _check("the one from the panel leaves the view", _camera.position, position)
        _touch(stays, at + Vector2(40, 0), false)
        panel.free()
    _done()


## code_review (LLM-704): a finger lifted while a modal is open must be
## forgotten, or the next one-finger drag reads as a pinch and never pans.
func _test_finger_lifted_under_modal_is_forgotten() -> void:
    _touch(0, Vector2(300, 300), true)
    _camera.modal_open = true
    _touch(0, Vector2(300, 300), false)
    _camera.modal_open = false
    _check("no finger left recorded", _camera._touches.size(), 0)
    _touch(1, Vector2(300, 300), true)
    await _move({1: Vector2(280, 300)})
    _check_close("next one-finger drag pans", _camera.position, Vector2(40, 0), 0.01)
    _check("next one-finger drag leaves zoom alone", _camera.zoom, Vector2.ONE)
    _done()


## Under a modal or over a panel a pinch does nothing, and what the fingers did
## there is not made up for afterwards.
func _test_pinch_under_modal_or_panel_does_nothing() -> void:
    _touch(0, Vector2(400, 600), true)
    _touch(1, Vector2(600, 600), true)
    _camera.modal_open = true
    await _move({0: Vector2(300, 600), 1: Vector2(700, 600)})
    _check("no zoom under a modal", _camera.zoom, Vector2.ONE)
    _camera.modal_open = false
    await _move({0: Vector2(299, 600), 1: Vector2(701, 600)})
    _check("no zoom made up for after the modal", _camera.zoom, Vector2.ONE)
    var panel := Control.new()
    root.add_child(panel)
    panel.position = Vector2(450, 550)
    panel.size = Vector2(100, 100)
    _camera.register_ui_panel(panel)
    await _move({0: Vector2(200, 600), 1: Vector2(800, 600)})
    _check("no zoom over a panel", _camera.zoom, Vector2.ONE)
    _check("no pan over a panel", _camera.position, Vector2.ZERO)
    _camera.unregister_ui_panel(panel)
    panel.free()
    _done()


## code_review (LLM-1566): a drag under a modal that closes before the next
## frame.
func _test_pinch_under_modal_closed_in_the_same_frame() -> void:
    _touch(0, Vector2(400, 600), true)
    _touch(1, Vector2(600, 600), true)
    _camera.modal_open = true
    _move({0: Vector2(300, 700), 1: Vector2(700, 700)})
    _camera.modal_open = false
    await process_frame
    await process_frame
    _check("the drag under the modal does not zoom", _camera.zoom, Vector2.ONE)
    _check("the drag under the modal does not pan", _camera.position, Vector2.ZERO)
    _done()


## code_review (LLM-1566): the third finger lands when one finger of the pair
## has moved and the other has not yet.
func _test_third_finger_lands_between_two_drags() -> void:
    _camera.zoom = Vector2(_camera.ZOOM_MAX, _camera.ZOOM_MAX)
    var held := _world_at(Vector2(500, 600))
    _touch(0, Vector2(400, 600), true)
    _touch(1, Vector2(600, 600), true)
    _move({0: Vector2(370, 600)})
    _touch(2, Vector2(800, 900), true)
    await _move({1: Vector2(570, 600)})
    _check_near("the third finger leaves the zoom", _camera.zoom.x, _camera.ZOOM_MAX)
    _check_close("the village still follows the pair", _world_at(Vector2(470, 600)), held, 0.1)
    _done()


## code_review (LLM-1566): a finger of the pair lifts and the third takes its
## place, from where it is.
func _test_third_finger_takes_over_from_a_lifted_one() -> void:
    _touch(0, Vector2(300, 600), true)
    _touch(1, Vector2(500, 600), true)
    _touch(2, Vector2(900, 900), true)
    await _move({0: Vector2(250, 600), 1: Vector2(550, 600)})
    var zoom: Vector2 = _camera.zoom
    var position: Vector2 = _camera.position
    _touch(0, Vector2(250, 600), false)
    await process_frame
    await _move({1: Vector2(551, 600)})
    _check("the handover leaves the zoom", _camera.zoom, zoom)
    _check_close("the handover leaves the view", _camera.position, position, 1.0)
    _done()


## code_review (LLM-1566): the tablet's cover takes the landing of two fingers
## and is gone when they move.
func _test_finger_that_never_landed_is_ignored() -> void:
    await _move({0: Vector2(400, 600), 1: Vector2(600, 600)})
    await _move({0: Vector2(300, 600), 1: Vector2(700, 600)})
    _check("no zoom", _camera.zoom, Vector2.ONE)
    _check("no pan", _camera.position, Vector2.ZERO)
    _check("no finger recorded", _camera._touches.size(), 0)
    _done()


## A third finger joins without changing the pinch pair (the first two
## fingers down); moving it alone does not zoom.
func _test_third_finger_keeps_first_pair() -> void:
    _touch(0, Vector2(300, 600), true)
    _touch(1, Vector2(500, 600), true)
    _touch(2, Vector2(350, 700), true)
    await _move({2: Vector2(350, 900)})
    _check("third finger alone does not zoom", _camera.zoom, Vector2.ONE)
    _check("third finger alone does not pan", _camera.position, Vector2.ZERO)
    await _move({1: Vector2(700, 600)})
    _check_zoom("first pair still drives the zoom", 2.0)
    _done()
