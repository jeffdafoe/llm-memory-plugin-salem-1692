extends SceneTree

## Headless harness for LLM-828: a press on a visible control that stops the
## mouse does not also walk the player, whether or not somebody registered that
## control with the camera.
##
## main.gd is in the tree without its _ready (no login, no world), and every
## press goes through the viewport as in the game: hover, _input, then the GUI.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/press_on_control_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_mouse_alone",
    "_test_open_ground_walks",
    "_test_unregistered_control_does_not_walk",
    "_test_box_inside_a_panel_does_not_walk",
    "_test_box_under_a_2d_node_in_a_panel",
    "_test_full_screen_boxes_let_the_walk_through",
    "_test_hidden_control_walks",
    "_test_tooltip_walks",
    "_test_press_on_control_keeps_the_typing",
    "_test_trembling_tap_walks_and_drag_does_not",
]

const GROUND := Vector2(400, 400)

var _camera: Camera2D = null
var _main: Node2D = null
var _layer: CanvasLayer = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    root.size = Vector2i(1280, 720)
    var script := GDScript.new()
    script.source_code = "extends \"res://scripts/main.gd\"\nvar walks := []\nfunc _ready() -> void:\n    pass\nfunc _post_pc_move_to_screen(at: Vector2, _probed: bool = false) -> void:\n    walks.append(at)\n"
    script.reload()
    _main = script.new()
    # The three nodes of main.tscn that main.gd looks up; no village, no editor.
    _camera = load("res://scripts/camera.gd").new()
    for part in [[Node2D.new(), "World"], [_camera, "Camera"], [CanvasLayer.new(), "Editor"]]:
        part[0].name = part[1]
        _main.add_child(part[0])
    root.add_child(_main)
    _main.world = null
    _main.editor = null
    _main._pc_exists = true
    _layer = CanvasLayer.new()
    root.add_child(_layer)
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
        for c in _layer.get_children():
            c.free()
    _check_all_tests_ran()
    _main.free()
    print("\n[press_on_control_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[press_on_control_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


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


## How many walks a finger that goes along points sends. As the browser sends
## it: touch events, from which Godot makes the mouse press and release.
func _finger(points: Array) -> int:
    _main.walks = []
    for i in points.size() + 1:
        var event: InputEvent
        if i == 0 or i == points.size():
            event = InputEventScreenTouch.new()
            event.pressed = i == 0
        else:
            event = InputEventScreenDrag.new()
        event.position = points[mini(i, points.size() - 1)]
        Input.parse_input_event(event)
        Input.flush_buffered_events()
        await process_frame
    return _main.walks.size()


## The same with the mouse, which was somewhere else before.
func _click(at: Vector2) -> int:
    _main.walks = []
    for down in [true, false]:
        var event := InputEventMouseButton.new()
        event.button_index = MOUSE_BUTTON_LEFT
        event.pressed = down
        event.position = at
        event.global_position = at
        root.push_input(event, true)
        await process_frame
    return _main.walks.size()


## [walks by finger, walks by mouse] of a tap at `at`.
func _taps(at: Vector2) -> Array:
    return [await _finger([at]), await _click(at)]


## Notes the control under the pointer at each mouse press that box hears of.
func _note_hover(box: Control) -> Array:
    var seen := []
    box.gui_input.connect(func(event: InputEvent):
        if event is InputEventMouseButton and event.pressed:
            seen.append(root.gui_get_hovered_control()))
    return seen


func _add(control: Control, rect: Rect2, parent: Node = null) -> Control:
    (parent if parent != null else _layer).add_child(control)
    control.position = rect.position
    control.size = rect.size
    return control


func _test_open_ground_walks() -> void:
    _check("open ground walks", await _taps(GROUND), [1, 1])
    _done()


func _test_unregistered_control_does_not_walk() -> void:
    var button: Button = _add(Button.new(), Rect2(300, 300, 200, 200))
    var pressed := [0]
    button.pressed.connect(func(): pressed[0] += 1)
    await process_frame
    _check("the camera does not know the button", _camera._is_over_ui(GROUND), false)
    _check("a press on it does not walk", await _taps(GROUND), [0, 0])
    _check("the button gets its presses", pressed[0], 2)
    _check("a press beside it walks", await _taps(Vector2(600, 400)), [1, 1])
    _done()


## Clicks with no touch and no mouse motion before them: each has to find its own
## control. First in TESTS, before any touch.
func _test_mouse_alone() -> void:
    var button: Button = _add(Button.new(), Rect2(300, 300, 200, 200))
    var pressed := [0]
    button.pressed.connect(func(): pressed[0] += 1)
    await process_frame
    var beside := Vector2(600, 400)
    _check("ground, button, ground", [await _click(beside), await _click(GROUND), await _click(beside)], [1, 0, 1])
    _check("the button is pressed once", pressed[0], 1)
    _done()


## A container lets the mouse through to its parent (MOUSE_FILTER_PASS), so the
## control right under the pointer is not the one that stops the press.
func _test_box_inside_a_panel_does_not_walk() -> void:
    var panel := _add(PanelContainer.new(), Rect2(300, 300, 200, 200))
    var box := MarginContainer.new()
    panel.add_child(box)
    var seen := _note_hover(box)
    await process_frame
    _check("a press on the box does not walk", await _taps(GROUND), [0, 0])
    _check("the box was the control under each press", seen, [box, box])
    _done()


## Godot hands a press up through a 2D node between two controls (the talk
## panel's grip hangs from one), but not past a control set as top-level.
func _test_box_under_a_2d_node_in_a_panel() -> void:
    var panel := _add(Panel.new(), Rect2(300, 300, 200, 200))
    var got := [0]
    panel.gui_input.connect(func(event: InputEvent):
        if event is InputEventMouseButton and event.pressed:
            got[0] += 1)
    var between := Node2D.new()
    panel.add_child(between)
    var box := _add(MarginContainer.new(), Rect2(0, 0, 200, 200), between)
    var seen := _note_hover(box)
    await process_frame
    _check("a press on the box does not walk", await _click(GROUND), 0)
    _check("the box was the control under the press", seen, [box])
    _check("the panel gets the press", got[0], 1)
    box.top_level = true
    box.position = Vector2(300, 300)
    await process_frame
    _check("a press on a top-level box walks", await _click(GROUND), 1)
    _check("the top-level box was under the press", seen, [box, box])
    _check("the panel does not get that press", got[0], 1)
    _done()


func _test_full_screen_boxes_let_the_walk_through() -> void:
    for filter in [Control.MOUSE_FILTER_PASS, Control.MOUSE_FILTER_IGNORE]:
        var box := _add(VBoxContainer.new(), Rect2(0, 0, 1280, 720))
        box.mouse_filter = filter
        await process_frame
        _check("a full-screen box with mouse filter %d over the village: walks" % filter, await _taps(GROUND), [1, 1])
        box.free()
    _done()


func _test_hidden_control_walks() -> void:
    var button := _add(Button.new(), Rect2(300, 300, 200, 200))
    await process_frame
    await _taps(GROUND)
    button.visible = false
    await process_frame
    _check("a press where a hidden button was walks", await _taps(GROUND), [1, 1])
    _done()


## The two hover tooltips over the village are only read: a press on one is meant
## for what is behind it.
func _test_tooltip_walks() -> void:
    for part in [["object_tooltip", "_tooltip_panel"], ["actor_tooltip", "_panel"]]:
        var tooltip: CanvasLayer = load("res://scripts/%s.gd" % part[0]).new()
        root.add_child(tooltip)
        var panel: PanelContainer = tooltip.get(part[1])
        panel.position = Vector2(300, 300)
        panel.size = Vector2(200, 200)
        panel.visible = true
        await process_frame
        _check("%s is up over the ground" % part[0], panel.get_global_rect().has_point(GROUND), true)
        _check("a press on %s walks" % part[0], await _click(GROUND), 1)
        tooltip.free()
    _done()


## On a touch device the first press on open ground only takes the focus from a
## text field. A press on a control is not one.
func _test_press_on_control_keeps_the_typing() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var was: bool = guard._touch_text
    guard._touch_text = true
    var field: LineEdit = _add(LineEdit.new(), Rect2(700, 100, 200, 40))
    var button: Button = _add(Button.new(), Rect2(300, 300, 200, 200))
    button.focus_mode = Control.FOCUS_NONE
    await process_frame
    field.grab_focus()
    _check("a press on a control does not walk", await _finger([GROUND]), 0)
    _check("the field keeps the focus", field.has_focus(), true)
    _check("the first press on open ground does not walk", await _finger([Vector2(600, 400)]), 0)
    _check("it takes the focus away", field.has_focus(), false)
    _check("the next one walks", await _finger([Vector2(600, 400)]), 1)
    guard._touch_text = was
    _done()


func _test_trembling_tap_walks_and_drag_does_not() -> void:
    _check("a trembling finger walks", await _finger([GROUND, GROUND + Vector2(4, 3), GROUND + Vector2(-3, 2)]), 1)
    _check("a drag does not", await _finger([GROUND, GROUND + Vector2(20, 0), GROUND + Vector2(60, 0)]), 0)
    _done()
