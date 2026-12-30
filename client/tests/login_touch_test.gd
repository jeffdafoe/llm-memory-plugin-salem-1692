extends SceneTree

## Headless harness for the LLM-1390 login screen on a phone or tablet
## (client/scripts/login_screen.gd, client/scenes/login_screen.tscn).
##
## Covers: the password field asks the browser for a password input (no
## auto-capital) and the username field for a URL input; desktop keeps the
## centred box with the fields stacked; touch puts the username, password and
## Enter button in one row at the top of the screen, with finger-size fields
## and no smaller text than the touch text scale gives; hide_form hides the
## row and show_form brings it back; and the CSS px conversion.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/login_touch_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The OrientationGuard autoload is in the tree; each test sets its touch flag
## before building the screen (the screen reads it in _ready).

const TESTS := [
    "_test_keyboard_types",
    "_test_desktop_unchanged",
    "_test_touch_row_at_top",
    "_test_touch_hide_and_show_form",
    "_test_touch_refits_on_resize",
    "_test_design_px_per_css",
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
    _check_all_tests_ran()
    print("\n[login_touch_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[login_touch_test] ALL PASS")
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
            _check("harness — %s is in TESTS" % name, listed.has(name), true)


## A phone held sideways, read as CSS px (the desktop pixel ratio is 1). The
## headless window is otherwise 64x64.
const PHONE_WINDOW := Vector2i(844, 390)


func _build(touch: bool) -> Control:
    _guard._touch_text = touch
    root.size = PHONE_WINDOW
    var login: Control = load("res://scenes/login_screen.tscn").instantiate()
    root.add_child(login)
    await process_frame
    await process_frame
    return login


func _test_keyboard_types() -> void:
    var login := await _build(false)
    _check("password field — password keyboard", login.password_field.virtual_keyboard_type, LineEdit.KEYBOARD_TYPE_PASSWORD)
    _check("password field — still masked", login.password_field.secret, true)
    _check("username field — URL keyboard", login.username_field.virtual_keyboard_type, LineEdit.KEYBOARD_TYPE_URL)
    login.free()
    _done()


func _test_desktop_unchanged() -> void:
    var login := await _build(false)
    _check("desktop — no form row", login._form_row, null)
    _check("desktop — username still in the column", login.username_field.get_parent(), login.get_node("Panel/VBox"))
    _check("desktop — panel width", login.panel.offset_right - login.panel.offset_left, 360.0)
    _check("desktop — panel centred vertically", login.panel.anchor_top, 0.5)
    _check("desktop — no font override on the field", login.username_field.has_theme_font_size_override("font_size"), false)
    login.free()
    _done()


func _test_touch_row_at_top() -> void:
    var login := await _build(true)
    var row: HBoxContainer = login._form_row
    _check("touch — form row built", row != null, true)
    if row == null:
        login.free()
        _done()
        return
    _check("touch — row holds the username", login.username_field.get_parent(), row)
    _check("touch — row holds the password", login.password_field.get_parent(), row)
    _check("touch — row holds the button", login.login_button.get_parent(), row)
    _check("touch — row replaces the fields in the column", row.get_index(), login.title.get_index() + 2)
    _check("touch — panel anchored at the top", login.panel.anchor_top, 0.0)
    _check("touch — panel near the top", login.panel.global_position.y < 40.0, true)
    var per_css: float = login.design_px_per_css(Vector2(login.get_window().size), login.get_viewport_rect().size, 1.0)
    _check("touch — field a finger high", login.username_field.size.y >= login.TOUCH_FIELD_CSS * per_css - 0.5, true)
    _check("touch — button as high as the field", login.login_button.size.y, login.username_field.size.y)
    var field_font: int = login.username_field.get_theme_font_size("font_size")
    _check("touch — field text at least the touch text scale", field_font >= _guard.text_size(16), true)
    _check("touch — field text at least 17 CSS px", field_font >= roundi(login.TOUCH_TEXT_CSS * per_css), true)
    _check("touch — panel wider than the desktop box", login.panel.size.x > 360.0, true)
    _check("touch — panel inside the window", login.panel.size.x <= login.get_viewport_rect().size.x, true)
    login.free()
    _done()


func _test_touch_hide_and_show_form() -> void:
    var login := await _build(true)
    login.hide_form()
    _check("hide_form — row hidden", login._form_row.visible, false)
    _check("hide_form — loading shown", login.loading_label.visible, true)
    _check("hide_form — privacy link hidden", login.privacy_link.visible, false)
    login.show_form()
    _check("show_form — row shown", login._form_row.visible, true)
    _check("show_form — privacy link shown", login.privacy_link.visible, true)
    _check("show_form — loading hidden", login.loading_label.visible, false)
    login.free()
    _done()


## A form built at tablet size, then the window turns phone-sized: the layout
## follows (root size_changed), the panel stays on screen with an error shown.
func _test_touch_refits_on_resize() -> void:
    _guard._touch_text = true
    root.size = Vector2i(1280, 800)
    var login: Control = load("res://scenes/login_screen.tscn").instantiate()
    root.add_child(login)
    await process_frame
    await process_frame
    var tablet_height: float = login.username_field.size.y
    root.size = PHONE_WINDOW
    login.set_message("Invalid username or password, and a longer note so the line has to wrap on a phone")
    await process_frame
    await process_frame
    var visible_size: Vector2 = login.get_viewport_rect().size
    var per_css: float = login.design_px_per_css(Vector2(login.get_window().size), visible_size, 1.0)
    _check("resize — fields grow for the phone", login.username_field.size.y > tablet_height, true)
    _check("resize — field a finger high", login.username_field.size.y >= login.TOUCH_FIELD_CSS * per_css - 0.5, true)
    _check("resize — top inset follows", is_equal_approx(login.panel.global_position.y, login.TOUCH_TOP_CSS * per_css), true)
    _check("resize — panel left edge on screen", login.panel.global_position.x >= 0.0, true)
    _check("resize — panel right edge on screen", login.panel.global_position.x + login.panel.size.x <= visible_size.x, true)
    # The narrowest phone held sideways.
    root.size = Vector2i(640, 360)
    await process_frame
    await process_frame
    visible_size = login.get_viewport_rect().size
    _check("narrow phone — panel left edge on screen", login.panel.global_position.x >= 0.0, true)
    _check("narrow phone — panel right edge on screen", login.panel.global_position.x + login.panel.size.x <= visible_size.x, true)
    login.free()
    _done()


func _test_design_px_per_css() -> void:
    var script: GDScript = load("res://scripts/login_screen.gd")
    # A phone sideways: 844x390 CSS at devicePixelRatio 3 is a 2532x1170 window;
    # the 720-high design then shows 1558x720.
    var phone: float = script.design_px_per_css(Vector2(2532, 1170), Vector2(1558, 720), 3.0)
    _check("phone — about 1.85 design px per CSS px", absf(phone - 720.0 / 390.0) < 0.01, true)
    # A tablet: 1280x800 CSS at ratio 2 shows the design at 1:1 CSS.
    var tablet: float = script.design_px_per_css(Vector2(2560, 1600), Vector2(1280, 800), 2.0)
    _check("tablet — one design px per CSS px", is_equal_approx(tablet, 1.0), true)
    _check("zero-high window — no divide by zero", script.design_px_per_css(Vector2(0, 0), Vector2(1280, 720), 1.0), 1.0)
    _done()
