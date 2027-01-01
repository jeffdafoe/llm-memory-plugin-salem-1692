extends SceneTree

## Headless harness for the touch-screen tooltip (LLM-1391),
## client/scripts/touch_tooltip.gd and its use in object_tooltip.gd. A touch
## screen has no hover, so a tap shows the tooltip for TouchTooltip.HOLD_SEC,
## then it fades out over FADE_SEC; the next press anywhere hides it at once,
## and so does a modal panel.
##
## Covers: the hold-then-fade opacity curve; a left press means "hide" and its
## release means "show" only when the finger never panned (even out and back),
## no second finger came down (a pinch), and both press and release were
## eligible (not over a panel, no modal); other buttons, motion and a release
## with no press mean nothing; the clock runs from start() and
## stops on stop(). In object_tooltip.gd: _process fades the panel, hides it and
## forgets the object when the time is up (so a late berry count cannot show
## it), and hides it at once under a modal.
##
## Also the same tooltip on a desktop mouse (LLM-1535), driven through _input
## with a stub village: the house under the pointer shows its tooltip, but not
## while a modal window (a room) is open or a UI panel is under the pointer; a
## tooltip already up hides when a modal opens with no mouse motion; and a
## repair answer that comes in later does not bring it back.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/touch_tooltip_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## In the touch tests the object tooltip is instantiated off-tree via .new() so
## _ready() never fires; the test hands it the panel, label and hovered node
## _process touches. The mouse tests put it in the tree, for its real panel and
## the viewport.

const TESTS := [
    "_test_alpha_holds_then_fades",
    "_test_press_hides_and_tap_release_shows",
    "_test_pan_release_does_not_show",
    "_test_pan_out_and_back_does_not_show",
    "_test_second_finger_cancels_the_tap",
    "_test_ineligible_press_or_release_does_not_show",
    "_test_other_events_mean_nothing",
    "_test_clock_runs_from_start_until_stop",
    "_test_object_tooltip_fades_then_hides",
    "_test_object_tooltip_late_count_after_expiry_is_dropped",
    "_test_object_tooltip_hides_under_modal",
    "_test_object_tooltip_modal_during_tap_cancels_it",
    "_test_mouse_shows_the_house_under_it",
    "_test_mouse_shows_nothing_under_a_modal",
    "_test_mouse_shows_nothing_over_a_ui_panel",
    "_test_mouse_tooltip_hides_when_a_modal_opens",
    "_test_mouse_late_answer_under_a_modal_is_dropped",
]

const CAMERA_STUB_SOURCE := """
extends Node
var modal_open := false
var over_ui := false
func _is_over_ui(_pos: Vector2) -> bool:
    return over_ui
"""

## The village the mouse tests hover: every object's hit rect covers HOUSE_RECT.
const WORLD_STUB_SOURCE := """
extends Node2D
class Fish:
    func hides(_node: Node2D) -> bool:
        return false
var roaming_fish := Fish.new()
var placed_npcs := {}
var village_season := "winter"
func compute_object_hit_rect(_child: Node2D, _sprite: Node2D) -> Rect2:
    return Rect2(100, 100, 200, 200)
func is_dark(_at: Vector2) -> bool:
    return false
"""
const ON_HOUSE := Vector2(150, 150)

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    print("\n[touch_tooltip_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[touch_tooltip_test] ALL PASS")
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
        call(t)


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


func _button(pos: Vector2, pressed: bool, button := MOUSE_BUTTON_LEFT) -> InputEventMouseButton:
    var e := InputEventMouseButton.new()
    e.button_index = button
    e.position = pos
    e.pressed = pressed
    return e


func _test_alpha_holds_then_fades() -> void:
    var hold := TouchTooltip.HOLD_SEC
    var fade := TouchTooltip.FADE_SEC
    _check_near("full at the tap", TouchTooltip.alpha_at(0.0), 1.0)
    _check_near("full just before the hold ends", TouchTooltip.alpha_at(hold - 0.01), 1.0)
    _check_near("full as the fade starts", TouchTooltip.alpha_at(hold), 1.0)
    _check_near("half way through the fade", TouchTooltip.alpha_at(hold + fade / 2.0), 0.5)
    _check_near("gone when the fade ends", TouchTooltip.alpha_at(hold + fade), 0.0)
    _check_near("stays gone after", TouchTooltip.alpha_at(hold + fade + 5.0), 0.0)
    _check("hold is about two seconds", hold, 2.0)
    _done()


func _test_press_hides_and_tap_release_shows() -> void:
    var t := TouchTooltip.new()
    _check("press hides", t.tap_for(_button(Vector2(100, 100), true)), TouchTooltip.Tap.HIDE)
    _check("release in place shows", t.tap_for(_button(Vector2(100, 100), false)), TouchTooltip.Tap.SHOW)
    t.tap_for(_button(Vector2(100, 100), true))
    var jitter := Vector2(100 + TouchTooltip.TAP_SLOP_PX, 100)
    _check("release within the slop shows", t.tap_for(_button(jitter, false)), TouchTooltip.Tap.SHOW)
    _done()


func _test_pan_release_does_not_show() -> void:
    var t := TouchTooltip.new()
    t.tap_for(_button(Vector2(100, 100), true))
    var panned := Vector2(100 + TouchTooltip.TAP_SLOP_PX + 1.0, 100)
    _check("release after a pan shows nothing", t.tap_for(_button(panned, false)), TouchTooltip.Tap.NONE)
    _done()


func _motion(pos: Vector2) -> InputEventMouseMotion:
    var e := InputEventMouseMotion.new()
    e.position = pos
    return e


func _finger(index: int, pressed: bool) -> InputEventScreenTouch:
    var e := InputEventScreenTouch.new()
    e.index = index
    e.pressed = pressed
    return e


func _test_pan_out_and_back_does_not_show() -> void:
    var t := TouchTooltip.new()
    t.tap_for(_button(Vector2(100, 100), true))
    t.tap_for(_motion(Vector2(130, 100)))
    t.tap_for(_motion(Vector2(100, 100)))
    _check("release back at the press point after a pan", t.tap_for(_button(Vector2(100, 100), false)), TouchTooltip.Tap.NONE)
    # Small jitter inside the slop is still a tap.
    t.tap_for(_button(Vector2(100, 100), true))
    t.tap_for(_motion(Vector2(104, 103)))
    _check("jitter within the slop is a tap", t.tap_for(_button(Vector2(100, 100), false)), TouchTooltip.Tap.SHOW)
    _done()


## Godot dispatches the mouse event it emulates from the first finger before
## that finger's own ScreenTouch, so the order here is the real one.
func _test_second_finger_cancels_the_tap() -> void:
    var t := TouchTooltip.new()
    t.tap_for(_button(Vector2(50, 50), true))
    t.tap_for(_finger(0, true))
    t.tap_for(_finger(1, true))
    t.tap_for(_finger(1, false))
    _check("first finger lifted last after a pinch", t.tap_for(_button(Vector2(50, 50), false)), TouchTooltip.Tap.NONE)
    t.tap_for(_finger(0, false))
    # First finger lifted first: the second finger is still down.
    t.tap_for(_button(Vector2(50, 50), true))
    t.tap_for(_finger(0, true))
    t.tap_for(_finger(1, true))
    _check("first finger lifted first after a pinch", t.tap_for(_button(Vector2(50, 50), false)), TouchTooltip.Tap.NONE)
    t.tap_for(_finger(0, false))
    t.tap_for(_finger(1, false))
    # The next tap after the pinch still works.
    _check("next tap hides", t.tap_for(_button(Vector2(50, 50), true)), TouchTooltip.Tap.HIDE)
    t.tap_for(_finger(0, true))
    _check("next tap shows", t.tap_for(_button(Vector2(50, 50), false)), TouchTooltip.Tap.SHOW)
    t.tap_for(_finger(0, false))
    _done()


func _test_ineligible_press_or_release_does_not_show() -> void:
    var t := TouchTooltip.new()
    _check("a press over a panel still hides", t.tap_for(_button(Vector2(10, 10), true), false), TouchTooltip.Tap.HIDE)
    _check("release just off the panel", t.tap_for(_button(Vector2(15, 10), false), true), TouchTooltip.Tap.NONE)
    t.tap_for(_button(Vector2(10, 10), true), true)
    _check("release over a panel or under a modal", t.tap_for(_button(Vector2(10, 10), false), false), TouchTooltip.Tap.NONE)
    _done()


func _test_other_events_mean_nothing() -> void:
    var t := TouchTooltip.new()
    _check("release with no press", t.tap_for(_button(Vector2(5, 5), false)), TouchTooltip.Tap.NONE)
    _check("right press", t.tap_for(_button(Vector2(5, 5), true, MOUSE_BUTTON_RIGHT)), TouchTooltip.Tap.NONE)
    _check("wheel", t.tap_for(_button(Vector2(5, 5), true, MOUSE_BUTTON_WHEEL_UP)), TouchTooltip.Tap.NONE)
    _check("motion", t.tap_for(_motion(Vector2(5, 5))), TouchTooltip.Tap.NONE)
    _check("finger down", t.tap_for(_finger(0, true)), TouchTooltip.Tap.NONE)
    t.tap_for(_finger(0, false))
    # A press that was a tap is used up: a second release does not show again.
    t.tap_for(_button(Vector2(5, 5), true))
    t.tap_for(_button(Vector2(5, 5), false))
    _check("second release", t.tap_for(_button(Vector2(5, 5), false)), TouchTooltip.Tap.NONE)
    _done()


func _test_clock_runs_from_start_until_stop() -> void:
    var t := TouchTooltip.new()
    _check("not running before start", t.is_running(), false)
    _check_near("no opacity before start", t.alpha(1000), 0.0)
    t.start(1000)
    _check("running after start", t.is_running(), true)
    _check_near("full at start", t.alpha(1000), 1.0)
    _check_near("full one second on", t.alpha(2000), 1.0)
    var mid := 1000 + int((TouchTooltip.HOLD_SEC + TouchTooltip.FADE_SEC / 2.0) * 1000.0)
    _check_near("half in the fade", t.alpha(mid), 0.5)
    t.stop()
    _check("stopped", t.is_running(), false)
    _check_near("no opacity after stop", t.alpha(mid), 0.0)
    _done()


## An off-tree object tooltip with its panel, berry label, a hovered object and
## a stub camera, its touch clock started `ago_sec` back. The panel starts
## hidden: _place_tooltip needs a viewport, which an off-tree node lacks.
func _tooltip(ago_sec: float) -> Dictionary:
    var tip = load("res://scripts/object_tooltip.gd").new()
    var panel := PanelContainer.new()
    panel.visible = false
    var berry := Label.new()
    var repair := Label.new()
    var node := Node2D.new()
    node.set_meta("object_id", "obj-1")
    var stub := GDScript.new()
    stub.source_code = CAMERA_STUB_SOURCE
    stub.reload()
    var camera := Node.new()
    camera.set_script(stub)
    tip._tooltip_panel = panel
    tip._berry_label = berry
    tip._repair_label = repair
    tip._hovered_node = node
    tip.camera = camera
    tip._touch.start(Time.get_ticks_msec() - int(ago_sec * 1000.0))
    return {"tip": tip, "panel": panel, "berry": berry, "repair": repair, "node": node, "camera": camera}


func _free(parts: Dictionary) -> void:
    for key in ["node", "berry", "repair", "panel", "camera", "tip"]:
        parts[key].free()


func _test_object_tooltip_fades_then_hides() -> void:
    var parts := _tooltip(TouchTooltip.HOLD_SEC + TouchTooltip.FADE_SEC / 2.0)
    parts.tip._process(0.0)
    _check("still running mid-fade", parts.tip._touch.is_running(), true)
    _check("fading", parts.panel.modulate.a > 0.2 and parts.panel.modulate.a < 0.8, true)
    _check("object kept mid-fade", parts.tip._hovered_node, parts.node)
    parts.tip._touch.start(Time.get_ticks_msec() - int((TouchTooltip.HOLD_SEC + TouchTooltip.FADE_SEC + 0.1) * 1000.0))
    parts.tip._process(0.0)
    _check("stopped when the time is up", parts.tip._touch.is_running(), false)
    _check("hidden", parts.panel.visible, false)
    _check("object forgotten", parts.tip._hovered_node, null)
    _check("opacity reset for the next show", parts.panel.modulate.a, 1.0)
    _free(parts)
    _done()


## A bare bush's tooltip waits for its berry count. If the count comes back
## after the tooltip's time is up, it must not show the panel.
func _test_object_tooltip_late_count_after_expiry_is_dropped() -> void:
    var parts := _tooltip(TouchTooltip.HOLD_SEC + TouchTooltip.FADE_SEC + 0.1)
    parts.tip._process(0.0)
    var body := JSON.stringify({"gatherable": true, "item": "berries", "available": 4}).to_utf8_buffer()
    parts.tip._on_count_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), body, HTTPRequest.new(), "obj-1")
    _check("late count does not show the panel", parts.panel.visible, false)
    _check("late count writes no line", parts.berry.text, "")
    _free(parts)
    _done()


func _test_object_tooltip_hides_under_modal() -> void:
    var parts := _tooltip(0.1)
    parts.camera.modal_open = true
    parts.tip._process(0.0)
    _check("stopped under a modal", parts.tip._touch.is_running(), false)
    _check("object forgotten", parts.tip._hovered_node, null)
    _free(parts)
    _done()


## A modal that opens and closes while the finger is down: the release after it
## closes shows nothing, and the next clean tap still does.
func _test_object_tooltip_modal_during_tap_cancels_it() -> void:
    var parts := _tooltip(0.0)
    parts.tip._touch.stop()
    var t: TouchTooltip = parts.tip._touch
    _check("eligible press hides", t.tap_for(_button(Vector2(60, 60), true), true), TouchTooltip.Tap.HIDE)
    parts.camera.modal_open = true
    parts.tip._process(0.0)
    parts.camera.modal_open = false
    parts.tip._process(0.0)
    _check("release after the modal closed", t.tap_for(_button(Vector2(60, 60), false), true), TouchTooltip.Tap.NONE)
    t.tap_for(_button(Vector2(60, 60), true), true)
    parts.tip._process(0.0)
    _check("next clean tap shows", t.tap_for(_button(Vector2(60, 60), false), true), TouchTooltip.Tap.SHOW)
    _free(parts)
    _done()


## The object tooltip in the tree on a desktop, over a stub village with one
## named house. The house has no object_id, so a hover sends no request.
func _mouse_tooltip() -> Dictionary:
    var world_stub := GDScript.new()
    world_stub.source_code = WORLD_STUB_SOURCE
    world_stub.reload()
    var world := Node2D.new()
    world.set_script(world_stub)
    var objects := Node2D.new()
    objects.name = "Objects"
    world.add_child(objects)
    var house := Node2D.new()
    house.set_meta("display_name", "Boggs House")
    house.add_child(Sprite2D.new())
    objects.add_child(house)
    var camera_stub := GDScript.new()
    camera_stub.source_code = CAMERA_STUB_SOURCE
    camera_stub.reload()
    var camera := Node.new()
    camera.set_script(camera_stub)
    var tip = load("res://scripts/object_tooltip.gd").new()
    tip.world = world
    tip.camera = camera
    root.add_child(tip)
    return {"tip": tip, "world": world, "house": house, "camera": camera}


func _free_mouse(parts: Dictionary) -> void:
    for key in ["tip", "world", "camera"]:
        parts[key].free()


func _test_mouse_shows_the_house_under_it() -> void:
    var parts := _mouse_tooltip()
    parts.tip._input(_motion(ON_HOUSE))
    _check("shown over the house", parts.tip._tooltip_panel.visible, true)
    _check("with its name", parts.tip._name_label.text, "Boggs House")
    parts.tip._process(0.0)
    _check("still shown the next frame", parts.tip._tooltip_panel.visible, true)
    _free_mouse(parts)
    _done()


func _test_mouse_shows_nothing_under_a_modal() -> void:
    var parts := _mouse_tooltip()
    parts.camera.modal_open = true
    parts.tip._input(_motion(ON_HOUSE))
    _check("nothing shown behind a room window", parts.tip._tooltip_panel.visible, false)
    _check("nothing hovered", parts.tip._hovered_node, null)
    parts.camera.modal_open = false
    parts.tip._input(_motion(ON_HOUSE))
    _check("shown again once the window is shut", parts.tip._tooltip_panel.visible, true)
    _free_mouse(parts)
    _done()


func _test_mouse_shows_nothing_over_a_ui_panel() -> void:
    var parts := _mouse_tooltip()
    parts.tip._input(_motion(ON_HOUSE))
    parts.camera.over_ui = true
    parts.tip._input(_motion(ON_HOUSE))
    _check("hidden over a panel", parts.tip._tooltip_panel.visible, false)
    _check("nothing hovered", parts.tip._hovered_node, null)
    _free_mouse(parts)
    _done()


func _test_mouse_tooltip_hides_when_a_modal_opens() -> void:
    var parts := _mouse_tooltip()
    parts.tip._input(_motion(ON_HOUSE))
    parts.camera.modal_open = true
    parts.tip._process(0.0)
    _check("hidden with no mouse motion", parts.tip._tooltip_panel.visible, false)
    _check("house forgotten", parts.tip._hovered_node, null)
    _free_mouse(parts)
    _done()


## An unnamed object (a fence rail) keeps its panel hidden until the server says
## it needs repair. If a room opens first, that answer must not show the panel.
func _test_mouse_late_answer_under_a_modal_is_dropped() -> void:
    var body := JSON.stringify({"repair": {"fact": "The rail is broken", "bounty": 2, "chest_can_pay": true}}).to_utf8_buffer()
    for modal in [false, true]:
        var parts := _mouse_tooltip()
        parts.house.remove_meta("display_name")
        parts.tip._input(_motion(ON_HOUSE))
        _check("unnamed object waits hidden", parts.tip._tooltip_panel.visible, false)
        parts.house.set_meta("object_id", "obj-1")
        parts.camera.modal_open = modal
        parts.tip._process(0.0)
        parts.tip._on_count_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), body, HTTPRequest.new(), "obj-1")
        _check("late repair answer shows the panel, modal %s" % modal, parts.tip._tooltip_panel.visible, not modal)
        _free_mouse(parts)
    _done()
