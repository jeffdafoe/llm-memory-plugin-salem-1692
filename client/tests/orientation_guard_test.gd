extends SceneTree

## Headless harness for the orientation guard (client/scripts/orientation_guard.gd,
## LLM-702, LLM-1410): on a phone or tablet the client covers itself while the
## screen is held sideways and swallows taps under the cover.
##
## Covers the cover decision (only a touch device, only when held sideways), which events the cover swallows, and that a covering guard
## really eats a pointer event before a node that reads _input — the reason the
## guard moves itself to the end of the root.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/orientation_guard_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The guard's _ready never enables itself here (not the web build), so the
## swallow test builds the cover and calls _apply directly.

const GUARD_PATH := "res://scripts/orientation_guard.gd"

const TESTS := [
    "_test_text_size_scales_only_on_touch",
    "_test_touch_device_decision",
    "_test_cover_decision_matrix",
    "_test_phone_decision",
    "_test_held_upright",
    "_test_pointer_event_classification",
    "_test_covering_guard_eats_taps_first",
    "_test_guard_stays_first_when_root_child_added",
]

var _guard_script: GDScript = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _guard_script = load(GUARD_PATH)
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    print("\n[orientation_guard_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[orientation_guard_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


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


## LLM-704: play-mode font sizes pass through text_size — unchanged off touch,
## times TOUCH_TEXT_SCALE (rounded) on a touch screen.
func _test_text_size_scales_only_on_touch() -> void:
    var guard: CanvasLayer = _guard_script.new()
    _check("desktop: 12 stays 12", guard.text_size(12), 12)
    _check("desktop: 13 stays 13", guard.text_size(13), 13)
    guard._touch_text = true
    _check("touch: 12 becomes 18", guard.text_size(12), 18)
    _check("touch: 13 rounds to 20", guard.text_size(13), 20)
    _check("touch: 52 (talk input height) becomes 78", guard.text_size(52), 78)
    _check("touch: speech bubble 14 becomes 17", guard.text_size(14, _guard_script.BUBBLE_TOUCH_TEXT_SCALE), 17)
    _check("touch: is_touch", guard.is_touch(), true)
    guard._touch_text = false
    _check("desktop: bubble scale ignored", guard.text_size(14, _guard_script.BUBBLE_TOUCH_TEXT_SCALE), 14)
    _check("desktop: not is_touch", guard.is_touch(), false)
    guard.free()
    _done()


const UA_WINDOWS := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"
const UA_ANDROID_DESKTOP_MODE := "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"
const UA_ANDROID := "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"
const UA_MAC := "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Safari/605.1.15"
const UA_CHROMEOS := "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/154.0.0.0 Safari/537.36"


## A docked Surface (Windows, touch points > 0) reported pointer:coarse with no
## fine pointer, so the decision reads the platform and touch points instead.
func _test_touch_device_decision() -> void:
    _check("docked Surface (Windows, touch) is desktop", _guard_script.is_touch_device(UA_WINDOWS, 10), false)
    _check("Windows desktop is desktop", _guard_script.is_touch_device(UA_WINDOWS, 0), false)
    _check("Android tablet in desktop mode is touch", _guard_script.is_touch_device(UA_ANDROID_DESKTOP_MODE, 10), true)
    _check("Android tablet is touch", _guard_script.is_touch_device(UA_ANDROID, 5), true)
    _check("iPad (Mac agent, touch) is touch", _guard_script.is_touch_device(UA_MAC, 5), true)
    _check("Mac computer is desktop", _guard_script.is_touch_device(UA_MAC, 0), false)
    _check("Linux desktop is desktop", _guard_script.is_touch_device(UA_ANDROID_DESKTOP_MODE, 0), false)
    _check("Chromebook with touch is desktop", _guard_script.is_touch_device(UA_CHROMEOS, 10), false)
    _check("empty agent, no touch is desktop", _guard_script.is_touch_device("", 0), false)
    _done()


func _test_cover_decision_matrix() -> void:
    _check("tablet upright does not cover", _guard_script.should_cover(true, Vector2i(1200, 2000)), false)
    _check("tablet sideways covers", _guard_script.should_cover(true, Vector2i(2000, 1200)), true)
    _check("phone sideways covers", _guard_script.should_cover(true, Vector2i(1688, 780), "landscape-primary"), true)
    _check("square tablet does not cover", _guard_script.should_cover(true, Vector2i(1500, 1500)), false)
    # Held upright, with the page made shorter by the browser for its keyboard.
    _check("a shorter page is not sideways", _guard_script.should_cover(true, Vector2i(1200, 1000), "portrait-primary"), false)
    _check("a tall half of a sideways screen does not cover", _guard_script.should_cover(true, Vector2i(900, 1200), "landscape-primary"), false)
    _check("sideways is allowed while a panel lets it turn", _guard_script.should_cover(true, Vector2i(2000, 1200), "landscape-primary", true), false)
    _check("and upright too", _guard_script.should_cover(true, Vector2i(1200, 2000), "portrait-primary", true), false)
    _check("narrow desktop window does not cover", _guard_script.should_cover(false, Vector2i(600, 900)), false)
    _check("desktop landscape does not cover", _guard_script.should_cover(false, Vector2i(1920, 1080)), false)
    _done()


## LLM-1402: a phone by its screen's short side in CSS px (screen.width and
## screen.height are CSS px at any device pixel ratio, and the short side is
## the same in either orientation). Each sample names its screen.
func _test_phone_decision() -> void:
    _check("iPhone 14 (390 x 844) is a phone", _guard_script.is_phone_screen(true, 390.0), true)
    _check("Pixel 8 (412 x 915) is a phone", _guard_script.is_phone_screen(true, 412.0), true)
    _check("iPhone Pro Max (430 x 932) is a phone", _guard_script.is_phone_screen(true, 430.0), true)
    _check("small Android phone (360 x 640) is a phone", _guard_script.is_phone_screen(true, 360.0), true)
    _check("Android tablet (800 x 1280) is not a phone", _guard_script.is_phone_screen(true, 800.0), false)
    _check("Samsung Tab (712 x 1138) is not a phone", _guard_script.is_phone_screen(true, 712.0), false)
    _check("iPad mini (744 x 1133) is not a phone", _guard_script.is_phone_screen(true, 744.0), false)
    _check("phone-size desktop window is not a phone", _guard_script.is_phone_screen(false, 390.0), false)
    _check("unknown screen size is not a phone", _guard_script.is_phone_screen(true, 0.0), false)
    var guard: CanvasLayer = _guard_script.new()
    _check("off the web: not a phone", guard.is_phone(), false)
    guard.free()
    _done()


## LLM-1410: phones and tablets play upright, where the design is 720 wide.
func _test_held_upright() -> void:
    var was_size := root.size
    var was_base := root.content_scale_size
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    for device: Array in [["phone", Vector2i(780, 1688), true], ["tablet", Vector2i(1200, 1920), false]]:
        var what: String = device[0]
        var tall: Vector2i = device[1]
        guard._phone = device[2]
        root.size = tall
        guard._apply_base()
        _check("%s upright: the base" % what, root.content_scale_size, Vector2i(720, 720))
        _check("%s upright: is_upright" % what, guard.is_upright(), true)
        if root.size == tall:
            _check("%s upright: 720 design px wide" % what, roundf(root.get_visible_rect().size.x), 720.0)
            _check("%s upright: as tall as the screen" % what,
                roundf(root.get_visible_rect().size.y), roundf(720.0 * tall.y / tall.x))
        # A cover is over the sideways screen; under it, the layout of a desktop.
        root.size = Vector2i(tall.y, tall.x)
        guard._apply_base()
        _check("%s sideways: the base" % what, root.content_scale_size, Vector2i(1280, 720))
        _check("%s sideways: is_upright" % what, guard.is_upright(), false)
    guard._phone = false
    guard._touch_text = false
    root.size = Vector2i(780, 1688)
    guard._apply_base()
    _check("a tall desktop window: the base stays", root.content_scale_size, Vector2i(1280, 720))
    _check("a tall desktop window: not upright", guard.is_upright(), false)
    root.size = was_size
    root.content_scale_size = was_base
    _done()


func _test_pointer_event_classification() -> void:
    _check("mouse button swallowed", _guard_script.is_pointer_event(InputEventMouseButton.new()), true)
    _check("mouse motion swallowed", _guard_script.is_pointer_event(InputEventMouseMotion.new()), true)
    _check("screen touch swallowed", _guard_script.is_pointer_event(InputEventScreenTouch.new()), true)
    _check("screen drag swallowed", _guard_script.is_pointer_event(InputEventScreenDrag.new()), true)
    _check("pinch swallowed", _guard_script.is_pointer_event(InputEventMagnifyGesture.new()), true)
    _check("pan gesture swallowed", _guard_script.is_pointer_event(InputEventPanGesture.new()), true)
    _check("key passes", _guard_script.is_pointer_event(InputEventKey.new()), false)
    _done()


## The guard sits BEFORE the _input reader in the root, the way an autoload sits
## before the main scene. Covering must move it to the end so it eats the tap
## before the reader sees it; uncovering lets taps through again.
func _test_covering_guard_eats_taps_first() -> void:
    var guard: CanvasLayer = _guard_script.new()
    root.add_child(guard)
    var reader := _InputReader.new()
    root.add_child(reader)
    guard._build_cover()

    guard._apply(true)
    _check("covered: guard moved to the end of the root", guard.get_index(), root.get_child_count() - 1)
    _check("covered: cover shown", guard._cover.visible, true)
    root.push_input(_tap())
    _check("covered: reader never saw the tap", reader.seen, 0)

    guard._apply(false)
    _check("uncovered: cover hidden", guard._cover.visible, false)
    root.push_input(_tap())
    _check("uncovered: reader saw the tap", reader.seen, 1)

    guard.free()
    reader.free()
    _done()


## A root child added AFTER the cover went up (a scene change, a popup) must not
## get ahead of the guard: the guard moves back to the end and still eats the tap.
func _test_guard_stays_first_when_root_child_added() -> void:
    var guard: CanvasLayer = _guard_script.new()
    root.add_child(guard)
    guard._build_cover()
    guard._watch_root()
    guard._apply(true)

    var late := _InputReader.new()
    root.add_child(late)
    _check("guard moved back to the end of the root", guard.get_index(), root.get_child_count() - 1)
    root.push_input(_tap())
    _check("late reader never saw the tap", late.seen, 0)

    guard._apply(false)
    var later := _InputReader.new()
    root.add_child(later)
    _check("uncovered: guard stays put when a child is added", later.get_index(), root.get_child_count() - 1)

    guard.free()
    late.free()
    later.free()
    _done()


func _tap() -> InputEventMouseButton:
    var e := InputEventMouseButton.new()
    e.button_index = MOUSE_BUTTON_LEFT
    e.pressed = true
    e.position = Vector2(10, 10)
    return e


class _InputReader extends Node:
    var seen := 0

    func _input(event: InputEvent) -> void:
        if event is InputEventMouseButton:
            seen += 1
