extends SceneTree

## Headless harness for LLM-1600: the village view stands still on a walk and puts the
## player's character back in the middle when they come near the edge of the screen
## (client/scripts/camera.gd, view_follow.gd).
##
## Covers: near the edge, on every side, and far off the screen; a second walk ordered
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
    "_test_the_view_stands_still",
    "_test_near_the_edge",
    "_test_a_long_walk",
    "_test_from_off_the_screen",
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
    "_test_a_place_on_the_map",
    "_test_no_new_walk",
    "_test_a_glide_goes_first",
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
        var glide: Tween = _camera._center_on_tween
        if glide != null and glide.is_valid():
            # The scene tree ends a finished tween; a step by hand does not.
            if not glide.custom_step(delta):
                glide.kill()


## Where the character is drawn, from the middle of the free part of the screen.
func _off_middle() -> Vector2:
    var size: Vector2 = root.get_visible_rect().size
    return (_me.position - _camera.position) * _camera.zoom + size / 2.0 - _camera._free_part().get_center()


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


func _test_the_view_stands_still() -> void:
    _walk(1)
    _frames(80, Vector2(2.4, 1.0))
    _check("well inside the screen: not a pixel", _camera.position, Vector2.ZERO)
    _stop()
    _frames(20)
    _check("they stop: the same", _camera.position, Vector2.ZERO)
    _done()


func _test_near_the_edge() -> void:
    var free: Rect2 = _camera._free_part()
    var near: float = _camera.NEAR_EDGE * minf(free.size.x, free.size.y)
    var number := 0
    for side in [Vector2.LEFT, Vector2.RIGHT, Vector2.UP, Vector2.DOWN]:
        _camera.position = Vector2.ZERO
        _camera._view_follow.on = false
        var middle: Vector2 = free.get_center() - root.get_visible_rect().size / 2.0
        var edge: Vector2 = middle + side * free.size / 2.0
        number += 1
        _walk(number)
        _me.position = edge - side * (near + 2.0)
        _frames(5)
        _check("%s, not yet near: the view stands" % side, _camera.position, Vector2.ZERO)
        _me.position = edge - side * (near - 2.0)
        _frames(1)
        _check("%s, near: on its way, not there at once" % side, _camera.position != Vector2.ZERO and not _in_the_middle(), true)
        _frames(20)
        _check("%s, near: in the middle" % side, _in_the_middle(), true)
    _check("the zoom is as it was", _camera.zoom, Vector2.ONE)
    _done()


## 48 world pixels a second is the walking pace.
func _test_a_long_walk() -> void:
    _walk(1)
    var glides := 0
    var moved := 0
    var seen := true
    var was: Vector2 = _camera.position
    var gliding := false
    for i in 1200:
        _frames(1, Vector2(2.4, 0))
        var free: Rect2 = _camera._free_part()
        seen = seen and absf(_off_middle().x) < free.size.x / 2.0
        if _camera.position != was and not gliding:
            glides += 1
        gliding = _camera.position != was
        moved += 1 if gliding else 0
        was = _camera.position
    _check("always on the screen", seen, true)
    _check("a few glides", glides >= 3 and glides <= 8, true)
    _check("still for the rest of the way", moved < glides * 18, true)
    _done()


func _test_from_off_the_screen() -> void:
    _me.position = Vector2(-3000, 1500)
    _walk(1)
    _frames(20)
    _check("back in the middle within a second", _in_the_middle(), true)
    _done()


func _test_a_new_walk_during_a_walk() -> void:
    _walk(1)
    _frames(2)
    _drag(Vector2(300, 300), Vector2(100, 300))
    _me.position = Vector2(-600, 0)
    _frames(10)
    var at: Vector2 = _camera.position
    _check("dragged away", at.x > 100.0, true)
    _walk(2)
    _frames(60)
    _check("a new tap brings it back", _in_the_middle(), true)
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
    _frames(400, Vector2(-2.4, 0))
    _check("let go, they walk off the screen: stays", _camera.position, at)
    _stop()
    _frames(5)
    _check("they stop: stays", _camera.position, at)
    _walk(2)
    _frames(60)
    _check("their next walk brings it back", _in_the_middle(), true)
    # A drag in the middle of a glide.
    _me.position += Vector2(1500, 0)
    _frames(3)
    _drag(Vector2(300, 300), Vector2(200, 300))
    at = _camera.position
    _frames(20)
    _check("a drag stops the glide", _camera.position, at)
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
    _frames(400, Vector2(-2.4, 0))
    _check("stays where it was put", _camera.position, at)
    _done()


func _test_a_trembling_tap_does_not() -> void:
    _walk(1)
    _me.position = Vector2(700, 0)
    _frames(2)
    _drag(Vector2(300, 300), Vector2(304, 303))
    _frames(60)
    _check("goes on to them", _in_the_middle(), true)
    _done()


func _test_a_finger_down_holds_the_view() -> void:
    _walk(1)
    _me.position = Vector2(900, 0)
    _frames(2)
    var at: Vector2 = _camera.position
    _touch(0, Vector2(300, 300), true)
    _frames(10)
    _check("the view waits, in mid-glide too", _camera.position, at)
    _touch(0, Vector2(300, 300), false)
    _frames(1)
    var first: float = _camera.position.x - at.x
    _check("goes on from there, no jump", first > 0.0 and first < 900.0 * 0.3, true)
    _frames(60)
    _check("and gets there", _in_the_middle(), true)
    _done()


func _test_a_walk_that_starts_during_a_drag() -> void:
    _touch(0, Vector2(300, 300), true)
    _move(0, Vector2(200, 300))
    _frames(2)
    _walk(1)
    _frames(2)
    _touch(0, Vector2(200, 300), false)
    var at: Vector2 = _camera.position
    _frames(500, Vector2(-2.4, 0))
    _check("the view is the player's", _camera.position, at)
    _done()


## No frame between the news of the walk and the drag, or the drag's end.
func _test_a_walk_that_starts_as_a_drag_ends() -> void:
    _walk(1)
    _drag(Vector2(300, 300), Vector2(200, 300))
    var at: Vector2 = _camera.position
    _frames(500, Vector2(-2.4, 0))
    _check("a whole drag in one frame: the view is the player's", _camera.position, at)
    _touch(0, Vector2(300, 300), true)
    _move(0, Vector2(200, 300))
    _frames(2)
    _walk(2)
    _touch(0, Vector2(200, 300), false)
    at = _camera.position
    _frames(500, Vector2(-2.4, 0))
    _check("set off in its last frame: the same", _camera.position, at)
    _walk(3)
    _frames(60)
    _check("their next walk brings it back", _in_the_middle(), true)
    _done()


func _test_a_zoom_on_a_walk() -> void:
    _walk(1)
    _frames(5)
    var pointer := Vector2(100, 100)
    var half: Vector2 = root.get_visible_rect().size / 2.0
    var under := func() -> Vector2: return _camera.position + (pointer - half) / _camera.zoom
    var before: Vector2 = under.call()
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, true)
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, false)
    _check("zoomed", _camera.zoom.x > 1.0, true)
    _check("about the pointer", (under.call() - before).length() < 0.01, true)
    var zoom: Vector2 = _camera.zoom
    _me.position += Vector2(900, 0)
    _frames(60)
    _check("still brings them back", _in_the_middle(), true)
    _check("at the player's zoom", _camera.zoom, zoom)
    # In mid-glide, with them well inside the screen by then.
    _me.position += Vector2(480, 0)
    _frames(6)
    _check("on its way", _camera._center_on_tween.is_valid(), true)
    before = under.call()
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, true)
    _mouse(MOUSE_BUTTON_WHEEL_UP, pointer, false)
    _frames(1)
    _check("about the pointer, a frame later too", (under.call() - before).length() < 0.01, true)
    _done()


func _test_a_zoom_while_they_stand() -> void:
    _walk(1)
    _frames(5)
    _stop()
    _frames(5)
    for i in 8:
        _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(20, 100), true)
        _mouse(MOUSE_BUTTON_WHEEL_UP, Vector2(20, 100), false)
    var at: Vector2 = _camera.position
    _check("they are out of the middle, near the edge", absf(_off_middle().x) > 450.0, true)
    _frames(20)
    _check("the view stays", _camera.position, at)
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
    _me.position += Vector2(900, 0)
    _frames(5)
    _check("waits for the fingers", _camera.position, at)
    _touch(1, Vector2(450, 200), false)
    # The finger left over slips before it lifts too.
    _move(0, Vector2(120, 200))
    _frames(1)
    _touch(0, Vector2(120, 200), false)
    _frames(60)
    _check("brings them back", _in_the_middle(), true)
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
    _me.position += Vector2(900, 0)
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
    _me.position += Vector2(900, 0)
    _frames(20)
    _check("they stand by now: the view is the player's", _camera.position, at)
    _done()


func _test_the_edge_of_the_village() -> void:
    _camera.map_bounds = Rect2(-1000, -1000, 4000, 4000)
    var half: Vector2 = root.get_visible_rect().size / 2.0
    var end: float = -1000.0 + half.x
    # At the end already: they walk to the very edge, and along it.
    _camera.position = Vector2(end, 500)
    _me.position = Vector2(-500, 500)
    _walk(1)
    _frames(100, Vector2(-5, 0))
    _check("the view has nowhere to go", _camera.position, Vector2(end, 500))
    var moves := 0
    for i in 100:
        var was: Vector2 = _camera.position
        _frames(1, Vector2(0, 1.0))
        moves += 1 if _camera.position != was else 0
    _check("along the edge: it does not creep with them", moves, 0)
    # 60 px of room: it goes there before they leave the screen, once.
    _camera.position = Vector2(end + 60.0, 500)
    _me.position = Vector2(-500, 500)
    var glides := 0
    var gliding := false
    var seen := true
    for i in 200:
        var was: Vector2 = _camera.position
        _frames(1, Vector2(-2.4, 0))
        if _camera.position != was and not gliding:
            glides += 1
        gliding = _camera.position != was
        seen = seen and _me.position.x > _camera.position.x - half.x
    _check("a little room: one glide", glides, 1)
    _check("to the end", absf(_camera.position.x - end) <= 1.0, true)
    _check("they never left the screen", seen, true)
    _done()


func _test_over_the_talk_panel() -> void:
    var size: Vector2 = root.get_visible_rect().size
    var sheet := Panel.new()
    sheet.size = Vector2(size.x, size.y * 0.4)
    sheet.position = Vector2(0, size.y * 0.6)
    sheet.visible = false
    root.add_child(sheet)
    _camera.talk_sheet = sheet
    var drawn := func() -> float: return (_me.position.y - _camera.position.y) * _camera.zoom.y + size.y / 2.0
    var top: float = _camera._top_bar_height()
    _me.position = Vector2(0, size.y * 0.2)
    _walk(1)
    _frames(5)
    _stop()
    _frames(5)
    _check("no panel: the view stands", _camera.position, Vector2.ZERO)
    sheet.visible = true
    _frames(30)
    _check("it opens over them: in the middle above it", absf(drawn.call() - (top + size.y * 0.6) / 2.0) < 1.5, true)
    var at: Vector2 = _camera.position
    sheet.free()
    _frames(30)
    _check("gone: the view stands", _camera.position, at)
    _done()


func _test_whole_screen_pixels() -> void:
    _camera.zoom = Vector2(1.1, 1.1)
    _me.position = Vector2(700, 300)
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
    _me.position = Vector2(700, 0)
    _frames(60)
    _check("brings them back behind it", _in_the_middle(), true)
    _camera.modal_open = false
    _me.position = Vector2(1500, 0)
    _frames(60)
    _check("a release the window took holds nothing", _in_the_middle(), true)
    _done()


func _test_not_in_the_editor() -> void:
    _me.position = Vector2(900, 0)
    _walk(1)
    _frames(3)
    _check("on its way", _camera._center_on_tween.is_valid(), true)
    _camera.editor_active = true
    var at: Vector2 = _camera.position
    _frames(150, Vector2(5, 0))
    _walk(2)
    _frames(150, Vector2(5, 0))
    _check("the editor's view stays", _camera.position, at)
    _camera.editor_active = false
    _frames(150, Vector2(5, 0))
    _check("closed during the walk: stays", _camera.position, at)
    _walk(3)
    _frames(60)
    _check("the next walk brings it back", _in_the_middle(), true)
    _done()


func _test_put_somewhere() -> void:
    _me.position = Vector2(700, 300)
    _frames(20)
    _check("carried, woken or back: the view stays", _camera.position, Vector2.ZERO)
    _done()


## A place pressed on the village's map (LLM-1615), in the middle of a walk.
func _test_a_place_on_the_map() -> void:
    _walk(1)
    _frames(5, Vector2(2.4, 0))
    _camera.go_and_stay(Vector2(3000, -2000))
    _frames(40, Vector2(2.4, 0))
    _check("the view goes there and stays, as he walks on", _camera.position.distance_to(Vector2(3000, -2000)) < 1.5, true)
    _walk(2)
    _frames(40)
    _check("the next walk brings it back to him", _in_the_middle(), true)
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
    _frames(500, Vector2(-2.4, 0))
    _check("the view stays", _camera.position, at)
    _done()


## main.gd glides to them after a reconnect: the walk they are on does not cut in.
func _test_a_glide_goes_first() -> void:
    _camera.center_on(Vector2(1000, 0))
    var glide: Tween = _camera._center_on_tween
    _walk(1)
    _frames(3)
    _check("the glide goes on", _camera._center_on_tween, glide)
    _frames(60)
    _check("then they are far off the screen: back to them", _in_the_middle(), true)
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
