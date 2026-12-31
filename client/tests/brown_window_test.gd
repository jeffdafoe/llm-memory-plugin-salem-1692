extends SceneTree

## Headless harness for the frame of the brown popups (client/scripts/brown_window.gd, on
## dialog_window.gd): what is the same for every one of them, asked of each. What a popup
## has of its own is in the suite of that popup. A new one gets a line in _windows.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/brown_window_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_one_frame",
    "_test_one_look_of_the_buttons",
    "_test_a_press_beside_it",
    "_test_escape_stays_in_the_window",
    "_test_under_another_window",
    "_test_the_keyboard_comes_back",
    "_test_on_every_screen",
    "_test_the_sheet_gets_smaller_again",
    "_test_feeding_is_told_on_a_yes_only",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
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
    print("\n[brown_window_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[brown_window_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


# --- the popups ---

## Not a popup with buttons at the foot, but a window with a list: its buttons are lower.
const SETTINGS := "the settings"

## Name -> [the popup in the tree, how it is opened].
func _windows() -> Dictionary:
    var out := {}
    var door: CanvasLayer = load("res://scripts/door_panel.gd").new()
    out["door"] = [door, func(): door.open("walker", "Walker Residence")]
    var feed: CanvasLayer = load("res://scripts/feed_prompt.gd").new()
    out["feeding"] = [feed, func(): feed.open("cow", "Cow 2", "sage")]
    var board: CanvasLayer = load("res://scripts/notice_panel.gd").new()
    out["notices"] = [board, func(): board.show_for_object("board", "Notice Board", "The well is mended.\nA cow has strayed.", null)]
    var question: CanvasLayer = load("res://scripts/confirm_box.gd").new()
    out["a question"] = [question, func(): question.ask("Remove the whole field?", "Remove the field", func(): pass)]
    var form: CanvasLayer = load("res://scripts/form_box.gd").new()
    out["a form"] = [form, func(): form.open("Edit refresh")]
    var model: Node = load("res://scripts/village_settings.gd").new()
    model.send = func(_method, _route, _body, answer): answer.call(200, FileAccess.get_file_as_string("res://tests/fixtures/village_settings.json"))
    var settings: CanvasLayer = load("res://scripts/settings_panel.gd").new()
    settings.model = model
    settings.add_child(model)
    out[SETTINGS] = [settings, func(): settings.open()]
    for name in out:
        root.add_child(out[name][0])
    return out


func _free(windows: Dictionary) -> void:
    for name in windows:
        windows[name][0].free()


func _escape(pressed := true, held := false) -> void:
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    key.pressed = pressed
    key.echo = held
    root.push_input(key)


func _click(at: Vector2) -> void:
    for down in [true, false]:
        var press := InputEventMouseButton.new()
        press.button_index = MOUSE_BUTTON_LEFT
        press.pressed = down
        press.position = at
        press.global_position = at
        root.push_input(press)


# --- the tests ---

func _look_of(box: StyleBox) -> Array:
    return ["bg_color", "border_color", "border_width_left", "border_width_bottom", "corner_radius_top_left", "corner_radius_bottom_right",
        "shadow_size", "shadow_color"].map(func(property): return box.get(property))


func _test_one_frame() -> void:
    var windows := _windows()
    var want := _look_of(PeriodTheme.build(ThemeDB.fallback_font, 16).get_stylebox("panel", "PanelContainer"))
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        _check("%s: hidden until it is opened" % name, window.is_open(), false)
        windows[name][1].call()
        _check("%s: the brown frame" % name, _look_of(window.sheet.get_theme_stylebox("panel")), want)
        # Those of the editor lie over its panel and the top bar.
        _check("%s: the tier of the windows" % name, window.layer, 5 if name in ["a question", "a form", SETTINGS] else 4)
        window.close()
    _free(windows)
    _done()


## A button that a popup makes for itself is found here: it has another look. The main
## button has its own, and the cross its size.
func _test_one_look_of_the_buttons() -> void:
    var windows := _windows()
    var looks := {}
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        if name == SETTINGS:
            continue
        for button in window.sheet.find_children("*", "Button", true, false):
            var look := [button.get_theme_color("font_color"), button.get_theme_color("font_hover_color"), button.focus_mode, button.custom_minimum_size.y]
            if button != window.close_button:
                look.append_array([button.get_theme_font_size("font_size"), button.custom_minimum_size.x])
            for state in ["normal", "hover", "pressed", "disabled"]:
                look.append_array(_look_of(button.get_theme_stylebox(state)))
            var kind := "cross" if button == window.close_button else ("main" if button.has_theme_stylebox_override("normal") else "plain")
            looks.get_or_add(kind, {})[str(look)] = "%s, %s" % [name, button.text]
    for kind in ["plain", "main", "cross"]:
        _check("one look for every %s button: %s" % [kind, str(looks.get(kind, {}).values())], looks.get(kind, {}).size(), 1)
    _free(windows)
    _done()


func _test_a_press_beside_it() -> void:
    var was: Vector2i = root.size
    root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
    root.size = Vector2i(1280, 720)
    var windows := _windows()
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        var log := []
        window.opened.connect(func(): log.append("opened"))
        window.closed.connect(func(): log.append("closed"))
        windows[name][1].call()
        for i in 6:
            await process_frame
        _click(window.sheet.get_global_rect().position + Vector2(4, 40))
        _check("%s: a press on it does not" % name, window.is_open(), true)
        _click(window.sheet.get_global_rect().position - Vector2(10, 10))
        if name == "a form":
            _check("a form: nor does a press beside it, as something may be typed", [window.is_open(), log], [true, ["opened"]])
        else:
            _check("%s: a press beside it closes it" % name, [window.is_open(), log], [false, ["opened", "closed"]])
        window.close()
        _check("%s: closed once" % name, log.size(), 2)
    _free(windows)
    root.size = was
    _done()


## A stall's window under these closes on Escape too, and is not to get any part of the press.
func _test_escape_stays_in_the_window() -> void:
    var windows := _windows()
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        windows[name][1].call()
        _escape()
        _check("%s: Escape closes it, and goes no further" % name, [window.is_open(), root.is_input_handled()], [false, true])
        _escape(false)
        _check("%s: nor does the release" % name, root.is_input_handled(), true)
        _escape()
        _check("%s: the next press is for the others" % name, root.is_input_handled(), false)
        _escape(false)
    _free(windows)
    _done()


## The Pay box is of a higher layer, the mending of the same one and later in the tree. Both
## take Escape only after _input, so a popup under them has to leave it.
func _test_under_another_window() -> void:
    var windows := _windows()
    var pay: CanvasLayer = load("res://scripts/pay_panel.gd").new()
    pay.send_hook = func(_route, _body): pass
    var mending: CanvasLayer = load("res://scripts/repair_panel.gd").new()
    var over := {"the Pay box": [pay, pay.open],
        "mending": [mending, func(): mending.show_offer({"object_id": "x", "site_kind": "road", "form": "fence", "steps": 3, "chest_can_pay": true})]}
    var talk := LineEdit.new()
    root.add_child(talk)
    for other in over:
        root.add_child(over[other][0])
        over[other][0].add_to_group("modal_windows")
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        for other in over:
            # Those of the editor are of a higher layer than the mending.
            if over[other][0].layer < window.layer:
                continue
            windows[name][1].call()
            over[other][1].call()
            _escape()
            _check("%s under %s: Escape closes the upper one" % [name, other], [window.is_open(), over[other][0].is_open()], [true, false])
            _escape(true, true)
            _check("%s: not by a key that is held down" % name, window.is_open(), true)
            _escape(false)
            _escape()
            _check("%s: then this one" % name, window.is_open(), false)
            _escape(false)
        pay.open()
        pay._show_page(pay.Page.GIVE)
        pay.give_for_field.grab_focus()
        windows[name][1].call()
        _check("%s: it leaves the keyboard to the window above it" % name, pay.give_for_field.has_focus(), true)
        window.close()
        pay.close()
        talk.grab_focus()
        windows[name][1].call()
        pay.open()
        pay._show_page(pay.Page.GIVE)
        pay.give_for_field.grab_focus()
        window.close()
        _check("%s: closed under it, it does not take the keyboard for the talk box" % name, pay.give_for_field.has_focus(), true)
        pay.close()
    talk.free()
    for other in over:
        over[other][0].free()
    _free(windows)
    _done()


func _test_the_keyboard_comes_back() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var windows := _windows()
    var field := LineEdit.new()
    root.add_child(field)
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        field.grab_focus()
        windows[name][1].call()
        _check("%s: the talk box does not have the keyboard" % name, field.has_focus(), false)
        await process_frame
        window.close()
        _check("%s: and has it again" % name, field.has_focus(), true)
        guard._touch_text = true
        windows[name][1].call()
        window.close()
        _check("%s: not on a touch screen, where it would come up" % name, field.has_focus(), false)
        guard._touch_text = false
        field.grab_focus()
        windows[name][1].call()
        window.reset()
        _check("%s: nor after a logout" % name, [field.has_focus(), window.is_open()], [false, false])
    field.free()
    _free(windows)
    _done()


## Name, touch, held upright, pixels.
const SCREENS := [
    ["a desktop", false, false, Vector2i(1280, 720)],
    ["a phone held sideways", true, false, Vector2i(1558, 720)],
    ["a phone held upright", true, true, Vector2i(720, 1558)],
]

func _test_on_every_screen() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var was: Vector2i = root.size
    root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
    for screen in SCREENS:
        guard._touch_text = screen[1]
        guard._upright = screen[2]
        root.size = screen[3]
        var windows := _windows()
        for name in windows:
            var window: CanvasLayer = windows[name][0]
            windows[name][1].call()
            for i in 6:
                await process_frame
            var what := "%s, %s" % [screen[0], name]
            var sheet: Rect2 = window.sheet.get_global_rect()
            var bar: float = guard.top_bar_height()
            _check("%s: on the screen, under the bar" % what, Rect2(Vector2(0, bar), Vector2(screen[3]) - Vector2(0, bar)).encloses(sheet), true)
            for button in window.sheet.find_children("*", "Button", true, false):
                if name != SETTINGS and button.is_visible_in_tree():
                    _check("%s, %s: on the sheet, and as high as a finger" % [what, button.text],
                        [sheet.encloses(button.get_global_rect()), button.size.y >= PeriodTheme.TAP_H], [true, true])
            # Turned while it is open.
            var turned := Vector2(screen[3].y, screen[3].x)
            root.size = turned
            for i in 6:
                await process_frame
            _check("%s, turned: on the screen" % what, [window.is_open(), Rect2(Vector2.ZERO, turned).encloses(window.sheet.get_global_rect())], [true, true])
            root.size = screen[3]
            window.close()
        _free(windows)
    guard._touch_text = false
    guard._upright = false
    root.size = was
    _done()


## Words that come and go on an open popup: the sheet is as high as what is on it, no more.
func _test_the_sheet_gets_smaller_again() -> void:
    var was: Vector2i = root.size
    root.size = Vector2i(1280, 720)
    var windows := _windows()
    var door: CanvasLayer = windows["door"][0]
    var tall := {}
    for house in ["The Residence of the Widow Walker and of her Sons and Daughters, by the Common", "Cole"]:
        door.open("a", house)
        for i in 6:
            await process_frame
        tall[house] = door.sheet.size.y
        _check("%s: no bare frame" % house, door.sheet.size.y, door.sheet.get_combined_minimum_size().y)
        var middle: float = door.sheet.get_global_rect().get_center().y
        _check("%s: in the middle" % house, absf(middle - (720.0 + root.get_node("OrientationGuard").top_bar_height()) / 2.0) <= 2.0, true)
    _check("a short name takes less room than a long one", tall["Cole"] < tall.values()[0], true)
    _free(windows)
    root.size = was
    _done()


func _test_feeding_is_told_on_a_yes_only() -> void:
    var windows := _windows()
    var feed: CanvasLayer = windows["feeding"][0]
    var log := []
    feed.closed.connect(func(): log.append("closed"))
    feed.accepted.connect(func(id: String): log.append(id))
    var buttons: Array = feed.sheet.find_children("*", "Button", true, false)
    feed.open("cow", "Cow 2", "sage")
    _check("the question", feed._label.text, "Feed Cow 2 some sage?")
    buttons[1].pressed.emit()
    _check("not now: only closes", log, ["closed"])
    feed.open("cow", "Cow 2", "sage")
    buttons[0].pressed.emit()
    _check("feed her: closes, then tells whom", log, ["closed", "closed", "cow"])
    buttons[0].pressed.emit()
    _check("closed: a stray press feeds nobody", log.size(), 3)
    # Asked about another one in the moment it closes.
    feed.closed.connect(func(): feed.open("goat", "Goat 1", "sage"), CONNECT_ONE_SHOT)
    feed.open("cow", "Cow 2", "sage")
    buttons[0].pressed.emit()
    _check("the yes is for the one it was asked about", log.back(), "cow")
    _free(windows)
    _done()
