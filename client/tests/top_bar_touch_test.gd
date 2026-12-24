extends SceneTree

## Headless harness for the top bar (client/scripts/top_bar.gd): its height on a
## desktop, a touch screen (LLM-705) and a phone held upright (LLM-1393), with
## the camera's tap-blocking strip and the ticker following it; the needs; the
## purse; and that the row fits the design width awake and asleep.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/top_bar_touch_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The OrientationGuard autoload is in the tree; each test flips its touch
## flag before building the bar (the bar reads it in _ready).

const DESIGN_WIDTH := 1280.0

const TESTS := [
    "_test_desktop_bar",
    "_test_touch_bar_is_taller",
    "_test_needs_meters",
    "_test_purse",
    "_test_touch_row_fits_design_width",
    "_test_upright_phone",
]

var _guard: Node = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _guard = root.get_node("OrientationGuard")
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
    _guard._touch_text = false
    _guard._upright = false
    _check_all_tests_ran()
    print("\n[top_bar_touch_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[top_bar_touch_test] ALL PASS")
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


func _make_bar(touch: bool) -> Control:
    _guard._touch_text = touch
    var bar: Control = load("res://scripts/top_bar.gd").new()
    root.add_child(bar)
    return bar


func _camera_strip() -> float:
    var cam: Camera2D = load("res://scripts/camera.gd").new()
    var height: float = cam._top_bar_height()
    cam.free()
    return height


func _test_desktop_bar() -> void:
    var bar := _make_bar(false)
    _check("desktop bar min height 40", bar.custom_minimum_size.y, 40.0)
    _check("desktop bar bottom at 40", bar.offset_bottom, 40.0)
    _check("desktop camera blocks taps above 40", _camera_strip(), 40.0)
    _check("the name", bar.title_label.text, "Salem 1692")
    _check("no character yet: Menu alone", [bar.menu_button.visible, bar.pack_button.visible,
        bar.purse_chip.visible, bar.needs_label.visible], [true, false, false, false])
    bar.free()
    _done()


func _test_touch_bar_is_taller() -> void:
    var bar := _make_bar(true)
    _check("touch bar min height 60", bar.custom_minimum_size.y, 60.0)
    _check("touch bar bottom at 60", bar.offset_bottom, 60.0)
    var cam: Camera2D = load("res://scripts/camera.gd").new()
    _check("touch camera blocks taps above 60", cam._top_bar_height(), 60.0)
    _check("tap at y=50 is on the touch bar", cam._is_over_ui(Vector2(400, 50)), true)
    cam.free()
    bar.free()
    _done()


## A need is a word over a meter; the numbers are in the tooltip.
func _test_needs_meters() -> void:
    var bar := _make_bar(false)
    bar.set_needs({"hunger": 6, "thirst": 18, "tiredness": 24, "cold": 12})
    var shown: Array = []
    for key in ["hunger", "thirst", "tiredness"]:
        shown.append([bar._need_segments[key].word.text, bar._need_segments[key].meter.value])
    _check("words and meters", shown, [["Hunger", 6.0], ["Thirst", 18.0], ["Weariness", 24.0]])
    _check("a full meter is the peak", bar._need_segments["tiredness"].meter.max_value, 24.0)
    _check("cold has none (LLM-1503)", bar.needs_label.get_child_count(), 3)
    _check("the numbers on hover", bar.needs_label.tooltip_text, "Hunger: 6 / 24\nThirst: 18 / 24\nWeariness: 24 / 24")
    _check("each has its own colour", bar._need_segments["hunger"].word.get_theme_color("font_color")
        != bar._need_segments["thirst"].word.get_theme_color("font_color"), true)
    bar.set_needs({})
    _check("no character: hidden", bar.needs_label.visible, false)
    bar.free()
    _done()


## LLM-1571: a coin stack and the bare number. "47 c" read as a temperature.
func _test_purse() -> void:
    var bar := _make_bar(false)
    bar.set_purse(47, [])
    await process_frame
    var stack: TextureRect = bar.purse_chip.get_child(0)
    _check("the number alone", bar.coins_label.text, "47")
    _check("the stack is left of it", [stack.texture != null, stack.custom_minimum_size, stack.position.x < bar.coins_label.position.x],
        [true, Vector2(26, 26), true])
    _check("the words on hover", bar.purse_chip.tooltip_text, "Your purse: 47 coins.")
    _check("the bar grows no taller", bar.get_combined_minimum_size().y, 40.0)
    bar.set_purse(-1, [])
    _check("no character: hidden", bar.purse_chip.visible, false)
    bar.free()
    _done()


func _test_touch_row_fits_design_width() -> void:
    var bar := _make_bar(true)
    bar.set_purse(1234, [])
    bar.set_needs({"hunger": 14, "thirst": 9, "tiredness": 20})
    await process_frame
    _check("touch row fits the 1280 design width", bar.get_combined_minimum_size().x <= DESIGN_WIDTH, true)
    bar.set_sleep_state(true, "the Hannah Boggs Inn", "2026-12-22T11:00:00Z")
    await process_frame
    _check("asleep: fits too", bar.get_combined_minimum_size().x <= DESIGN_WIDTH, true)
    bar.free()
    _done()


## LLM-1410, LLM-1393: on a phone held upright the row is 720 wide. Awake and
## asleep it fits, Pack and Menu are a finger's size, and turning the phone
## changes the bar with everything that keeps clear of it.
func _test_upright_phone() -> void:
    _guard._upright = true
    var bar: PanelContainer = _make_bar(true)
    var ticker: PanelContainer = load("res://scripts/village_ticker.gd").new()
    root.add_child(ticker)
    bar.set_needs({"hunger": 24, "thirst": 24, "tiredness": 24})
    bar.set_purse(12345, [])
    await process_frame
    _check("awake: fits 720", bar.get_combined_minimum_size().x <= 720.0, true)
    _check("the name on two lines", bar.title_label.text, "Salem\n1692")
    # 81 design px is 44 CSS px at 390 CSS px across, the least for a finger;
    # the buttons lose 8 of the bar's 88.
    for button in [bar.pack_button, bar.menu_button]:
        _check("a finger's size", button.custom_minimum_size, Vector2(80, 80))
    _check("the bar, the camera and the ticker agree", [bar.offset_bottom, _camera_strip(), ticker.offset_top], [88.0, 88.0, 88.0])
    _check("the bar grows no taller than that", bar.get_combined_minimum_size().y, 88.0)

    bar.set_sleep_state(true, "the Hannah Boggs Inn", "2026-12-22T11:00:00Z")
    await process_frame
    _check("asleep: fits 720", bar.get_combined_minimum_size().x <= 720.0, true)
    _check("asleep: Wake up and Menu alone", [bar.sleep_chip.visible, bar.menu_button.visible, bar.pack_button.visible,
        bar.purse_chip.visible, bar.needs_label.visible], [true, true, false, false, false])
    _check("asleep: Wake up is a finger high", bar.wake_button.custom_minimum_size.y, 80.0)
    _check("asleep: says when they wake", bar.sleep_label.text.contains("wake "), true)
    _check("asleep: the place is off", bar.sleep_label.text.contains("Boggs"), false)

    _guard._upright = false
    root.size_changed.emit()
    _check("turned sideways: the place is back", bar.sleep_label.text.contains("Boggs"), true)
    _check("turned sideways: the bar, the camera and the ticker", [bar.offset_bottom, _camera_strip(), ticker.offset_top], [60.0, 60.0, 60.0])
    _check("turned sideways: the name on one line", bar.title_label.text, "Salem 1692")
    bar.set_sleep_state(false, "", "")
    _check("awake again: all back", [bar.pack_button.visible, bar.purse_chip.visible, bar.needs_label.visible], [true, true, true])
    ticker.free()
    bar.free()
    _done()
