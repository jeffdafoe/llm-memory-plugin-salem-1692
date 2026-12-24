extends SceneTree

## Headless harness for typing on a phone or tablet held upright (LLM-1410): the talk
## panel is all talk until a tap on it opens the phone's own keyboard, with the
## input row just above it; a message sent, or the keyboard put away, brings
## the talk back. The keyboard's height and its Enter key are set here, as no
## browser reports them.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/phone_typing_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const UPRIGHT := Vector2i(780, 1688)
const SIDEWAYS := Vector2i(1688, 780)
const TABLET := Vector2i(1200, 1920)
const ROOM_BOTTOM := 740.0
const PhoneKeyboard = preload("res://scripts/phone_keyboard.gd")
## The panel without its server: what it would send is kept instead.
const OFFLINE_PANEL := """
extends "res://scripts/talk_panel.gd"
var sent := []
func _post_speak(text: String) -> void:
    sent.append(text)
func _refresh_state() -> void:
    pass
func _poll_village_activity() -> void:
    pass
"""
const TESTS := [
    "_test_reading_is_all_talk",
    "_test_tap_on_the_talk_types",
    "_test_drag_header_and_buttons_do_not_type",
    "_test_panel_keeps_above_the_keyboard",
    "_test_newest_line_shows_when_the_keyboard_comes_late",
    "_test_without_a_room",
    "_test_send_brings_the_talk_back",
    "_test_touches_while_typing",
    "_test_enter_sends",
    "_test_pasted_line_break_does_not_send",
    "_test_keyboard_put_away_keeps_the_draft",
    "_test_unreported_keyboard_is_guessed",
    "_test_page_made_shorter_is_not_guessed",
    "_test_village_tab_does_not_type",
    "_test_turning_sideways_and_back",
    "_test_on_a_tablet",
    "_test_world_tap_releases_text_focus",
    "_test_share_reading",
]

var _guard: Node = null
var _panel_script: GDScript = null
var _talk: CanvasLayer = null
var _covered := 0.0
var _enter: Variant = null
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))
    _guard = root.get_node("OrientationGuard")
    _guard._touch_text = true
    _guard._phone = true
    root.size_changed.connect(_guard._apply_base)
    _panel_script = GDScript.new()
    _panel_script.source_code = OFFLINE_PANEL
    _check("harness: the offline panel compiles", _panel_script.reload(), OK)
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("harness: %s is in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        await _open()
        await call(t)
        _check("harness: %s ran to the end" % t, _completed.has(t), true)
        _talk.free()
    print("\n[phone_typing_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _check_near(label: String, got: float, want: float) -> void:
    _checks += 1
    if absf(got - want) > 1.5:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _settle() -> void:
    for i in 6:
        await process_frame


func _open() -> void:
    root.size = UPRIGHT
    _guard._apply_base()
    _covered = 0.0
    _enter = null
    _talk = _panel_script.new()
    root.add_child(_talk)
    _talk.keyboard_share = func() -> float: return _covered
    _talk.keyboard_enter = _take_enter
    _talk._persisted_panel_height = 0.0
    _talk.is_open = true
    _talk.sheet_anchor.visible = true
    _talk.talk_launcher.visible = false
    for i in 30:
        _talk._append_log_line("John Ellis", "Line %d of the evening's talk at the counter." % i)
    _talk.set_room_bottom(ROOM_BOTTOM)
    await _settle()


func _take_enter() -> Variant:
    var text: Variant = _enter
    _enter = null
    return text


func _move(at: Vector2) -> void:
    var event := InputEventMouseMotion.new()
    event.button_mask = MOUSE_BUTTON_MASK_LEFT
    event.position = at
    event.global_position = at
    root.push_input(event, true)


func _button(at: Vector2, pressed: bool) -> void:
    var event := InputEventMouseButton.new()
    event.button_index = MOUSE_BUTTON_LEFT
    event.pressed = pressed
    event.position = at
    event.global_position = at
    root.push_input(event, true)


func _tap(at: Vector2) -> void:
    _button(at, true)
    _button(at, false)


func _middle(c: Control) -> Vector2:
    return c.get_global_rect().get_center()


func _screen() -> Vector2:
    return root.get_visible_rect().size


func _start(covered: float = 0.4) -> void:
    _tap(_middle(_talk.log_scroll))
    _covered = covered
    await _settle()


## Wait, by the clock: the keyboard's own timings are in seconds.
func _wait(seconds: float) -> void:
    await create_timer(seconds).timeout
    await _settle()


func _said() -> String:
    var last: RichTextLabel = _talk.log_vbox.get_child(_talk.log_vbox.get_child_count() - 1)
    return last.get_parsed_text()


func _test_reading_is_all_talk() -> void:
    _check("the phone is upright", _talk.tap_to_type, true)
    _check("no input row", _talk.input_row.is_visible_in_tree(), false)
    _check("a hint", [_talk.tap_hint.is_visible_in_tree(), _talk.tap_hint.text], [true, "Tap to speak…"])
    _check("Pay in the header", [_talk.pay_button.get_parent() == _talk.header_row, _talk.pay_button.is_visible_in_tree()], [true, true])
    _talk._focus_input_after_open()
    await _settle()
    _check("opening the panel types nothing", [_talk.typing, _talk.speech_input.has_focus()], [false, false])
    _completed["_test_reading_is_all_talk"] = true


func _test_tap_on_the_talk_types() -> void:
    # On a line of talk, on the names' row, and on the hint.
    var line: Control = _talk.log_vbox.get_child(_talk.log_vbox.get_child_count() - 1)
    for at in [_middle(line), _middle(_talk.nearby_scroll), _middle(_talk.tap_hint)]:
        _tap(at)
        await _settle()
        _check("a tap at %s types" % at, [_talk.typing, _talk.speech_input.has_focus(), _talk.input_row.is_visible_in_tree()], [true, true, true])
        _check("the phone's keyboard may open", _talk.speech_input.virtual_keyboard_enabled, true)
        _check("the header, the names and the hint are off",
            [_talk.header_row.visible, _talk.nearby_scroll.visible, _talk.tap_hint.visible], [false, false, false])
        _talk._stop_typing()
        await _settle()
        _check("and back", [_talk.header_row.visible, _talk.nearby_scroll.visible, _talk.tap_hint.visible, _talk.input_row.visible], [true, true, true, false])
    _completed["_test_tap_on_the_talk_types"] = true


func _test_drag_header_and_buttons_do_not_type() -> void:
    var at := _middle(_talk.log_scroll)
    _button(at, true)
    _button(at + Vector2(0, 60), false)
    await _settle()
    _check("a drag", _talk.typing, false)
    _check("a touch on the log at its newest line goes on following it", _talk.log_stick_bottom, true)
    _button(at, true)
    _move(at + Vector2(0, 60))
    _move(at + Vector2(0, 2))
    _button(at, false)
    await _settle()
    _check("a drag that comes back", _talk.typing, false)
    _button(at, true)
    _move(at + Vector2(0, 6))
    _button(at + Vector2(0, 6), false)
    await _settle()
    _check("an unsteady finger still taps", _talk.typing, true)
    _talk._stop_typing()
    await _settle()
    _tap(_talk.header_row.get_global_rect().position + Vector2(4, 4))
    await _settle()
    _check("the header", _talk.typing, false)
    # A press that began on the header and slid down is no tap on the talk.
    _button(_talk.header_row.get_global_rect().get_center(), true)
    _button(at, false)
    await _settle()
    _check("a press from the header", _talk.typing, false)
    _completed["_test_drag_header_and_buttons_do_not_type"] = true


func _test_panel_keeps_above_the_keyboard() -> void:
    var rest: Rect2 = _talk.talk_sheet.get_global_rect()
    _check_near("reading: to the bottom", rest.end.y, _screen().y)
    await _start(0.4)
    var up: Rect2 = _talk.talk_sheet.get_global_rect()
    _check_near("typing: ends at the keyboard", up.end.y, _screen().y * 0.6)
    _check_near("typing: the top stays under the room", up.position.y, rest.position.y)
    _check("typing: the input row is above the keyboard", _talk.input_row.get_global_rect().end.y <= _screen().y * 0.6, true)
    var bar: ScrollBar = _talk.log_scroll.get_v_scroll_bar()
    _check_near("typing: the newest line shows", _talk.log_scroll.scroll_vertical + _talk.log_scroll.size.y, bar.max_value)
    # Another page of the keyboard, taller.
    _covered = 0.45
    await _settle()
    _check_near("a taller keyboard", _talk.talk_sheet.get_global_rect().end.y, _screen().y * 0.55)
    _completed["_test_panel_keeps_above_the_keyboard"] = true


## A phone's keyboard slides up well after the tap. Once with a log that fits
## while reading, once with a long one the player has scrolled back in.
func _test_newest_line_shows_when_the_keyboard_comes_late() -> void:
    var bar: ScrollBar = _talk.log_scroll.get_v_scroll_bar()
    _talk.log_scroll.scroll_vertical = 0
    await _start(0.0)
    _covered = 0.4
    await _settle()
    _check_near("a long log", _talk.log_scroll.scroll_vertical + _talk.log_scroll.size.y, bar.max_value)
    _talk._stop_typing()
    while _talk.log_vbox.get_child_count() > 12:
        _talk.log_vbox.get_child(0).free()
    await _settle()
    _check("the short log fits while reading", bar.max_value <= bar.page, true)
    _covered = 0.0
    await _start(0.0)
    _covered = 0.4
    await _settle()
    _check("the short log no longer fits", bar.max_value > bar.page, true)
    _check_near("a short log", _talk.log_scroll.scroll_vertical + _talk.log_scroll.size.y, bar.max_value)
    _completed["_test_newest_line_shows_when_the_keyboard_comes_late"] = true


func _test_without_a_room() -> void:
    _talk.set_room_bottom(0.0)
    await _settle()
    await _start(0.4)
    _check_near("in the village: ends at the keyboard", _talk.talk_sheet.get_global_rect().end.y, _screen().y * 0.6)
    _check("no grip while typing", _talk.resize_grip.visible, false)
    _completed["_test_without_a_room"] = true


func _test_send_brings_the_talk_back() -> void:
    await _start()
    _talk.speech_input.text = "Evening, John"
    # The press alone: the touch closes the keyboard and the row goes with it.
    _button(_middle(_talk.speak_button), true)
    await _settle()
    _check("sent on the press", [_talk.sent, _said().contains("Evening, John")], [["Evening, John"], true])
    _check("reading again", [_talk.typing, _talk.speech_input.has_focus(), _talk.speech_input.text], [false, false, ""])
    _button(_middle(_talk.log_scroll), false)
    _covered = 0.0
    await _settle()
    _check("the release opens nothing", _talk.typing, false)
    _check_near("the full height", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    _completed["_test_send_brings_the_talk_back"] = true


func _test_touches_while_typing() -> void:
    await _start()
    _talk.speech_input.text = "Is there"
    _tap(_middle(_talk.speech_input))
    await _settle()
    _check("a tap on the field goes on typing", [_talk.typing, _talk.speech_input.has_focus()], [true, true])
    # The keyboard's height is still reported: the press alone must end it.
    var at := _middle(_talk.log_scroll)
    _button(at, true)
    await _settle()
    _check("a press on the talk ends it", [_talk.typing, _talk.tap_hint.text], [false, "Is there"])
    _button(at, false)
    await _settle()
    _check("its release does not begin again", _talk.typing, false)
    _check("nothing sent", _talk.sent, [])
    _completed["_test_touches_while_typing"] = true


func _test_enter_sends() -> void:
    await _start()
    # As the web build hands over the phone keyboard's text: the whole of it.
    root.push_text_input("A cup of ale")
    await _settle()
    _check("typed, not sent", [_talk.typing, _talk.speech_input.text], [true, "A cup of ale"])
    # The browser's copy at the key press, though the field has not caught up.
    _enter = "A cup of ale please"
    await _settle()
    _check("Enter sends the line whole", [_talk.sent, _said().contains("“A cup of ale please”")], [["A cup of ale please"], true])
    _check("Enter ends the typing", [_talk.typing, _talk.speech_input.text], [false, ""])
    var lines: int = _talk.log_vbox.get_child_count()
    await _start()
    _enter = ""
    await _settle()
    _check("Enter on nothing says nothing", [_talk.log_vbox.get_child_count(), _talk.sent.size(), _talk.typing, _talk.speech_input.text], [lines, 1, false, ""])
    # A long message wraps, and the field grows with it.
    await _start()
    var one: float = _talk.speech_input.size.y
    root.push_text_input("A long message that wraps. ".repeat(6))
    await _settle()
    _check("the field grows with the phone's text", _talk.speech_input.size.y > one * 1.5, true)
    _check_near("and stays above the keyboard", _talk.talk_sheet.get_global_rect().end.y, _screen().y * 0.6)
    _completed["_test_enter_sends"] = true


func _test_pasted_line_break_does_not_send() -> void:
    await _start()
    root.push_text_input("Two ales\n")
    await _settle()
    _check("pasted, not sent", [_talk.sent, _talk.typing, _talk.speech_input.text], [[], true, "Two ales\n"])
    _completed["_test_pasted_line_break_does_not_send"] = true


func _test_keyboard_put_away_keeps_the_draft() -> void:
    await _start()
    root.push_text_input("Is there stew")
    # A moment without a height, as the keyboard changes pages.
    _covered = 0.0
    await process_frame
    _covered = 0.4
    await _wait(0.4)
    _check("a moment's gap", _talk.typing, true)
    _covered = 0.0
    await _wait(0.5)
    _check("put away: reading", [_talk.typing, _talk.input_row.visible], [false, false])
    _check("the draft is the hint", _talk.tap_hint.text, "Is there stew")
    _check_near("the full height", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    await _start()
    _check("the draft is back in the field, the caret at its end",
        [_talk.speech_input.text, _talk.speech_input.get_caret_column()], ["Is there stew", 13])
    _completed["_test_keyboard_put_away_keeps_the_draft"] = true


func _test_unreported_keyboard_is_guessed() -> void:
    await _start(0.0)
    _check_near("no report yet: no move", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    await _wait(1.0)
    _check("still typing", _talk.typing, true)
    _check_near("guessed", _talk.talk_sheet.get_global_rect().end.y, _screen().y * (1.0 - PhoneKeyboard.GUESS_SHARE))
    # No report means the keyboard's going is not seen; a tap on the talk is
    # the way back.
    root.push_text_input("Is there stew")
    _tap(_middle(_talk.log_scroll))
    await _settle()
    _check("a tap ends it, the draft kept", [_talk.typing, _talk.tap_hint.text], [false, "Is there stew"])
    _check_near("the full height again", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    await _start(0.0)
    await _wait(1.0)
    _covered = 0.35
    await _settle()
    _check_near("a late report wins", _talk.talk_sheet.get_global_rect().end.y, _screen().y * 0.65)
    _completed["_test_unreported_keyboard_is_guessed"] = true


func _test_page_made_shorter_is_not_guessed() -> void:
    await _start(0.0)
    root.push_text_input("Is there stew")
    root.size = Vector2i(UPRIGHT.x, 1000)
    await _wait(1.0)
    _check("still typing", _talk.typing, true)
    _check_near("the panel is at the page's end", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    root.size = UPRIGHT
    await _wait(0.5)
    _check("the page is whole again: reading, the draft kept", [_talk.typing, _talk.tap_hint.text], [false, "Is there stew"])
    _completed["_test_page_made_shorter_is_not_guessed"] = true


func _test_village_tab_does_not_type() -> void:
    var auth: Node = root.get_node("Auth")
    auth.can_edit = true
    _talk._set_active_tab(true)
    await _settle()
    _check("no hint, no Pay", [_talk.tap_hint.visible, _talk.pay_button.visible], [false, false])
    _tap(_middle(_talk.village_scroll))
    await _settle()
    _check("a tap there", _talk.typing, false)
    _talk._set_active_tab(false)
    await _settle()
    _check("back on the room's", [_talk.tap_hint.visible, _talk.input_row.visible], [true, false])
    auth.can_edit = false
    _completed["_test_village_tab_does_not_type"] = true


func _test_turning_sideways_and_back() -> void:
    await _start()
    root.push_text_input("Half a line")
    _covered = 0.0
    root.size = SIDEWAYS
    await _settle()
    _check("sideways: the input row, nobody types",
        [_talk.tap_to_type, _talk.typing, _talk.input_row.visible, _talk.tap_hint.visible], [false, false, true, false])
    _talk._focus_input_after_open()
    await _settle()
    _check("sideways, under the cover: no keyboard is raised", _talk.speech_input.has_focus(), false)
    _check("sideways: Pay beside Speak", _talk.pay_button.get_index(), _talk.speak_button.get_index() - 1)
    _check("sideways: Speak as it was", [_talk.speak_button.action_mode, _talk.speak_button.focus_mode],
        [BaseButton.ACTION_MODE_BUTTON_RELEASE, Control.FOCUS_ALL])
    _check("sideways: the draft is in the field", _talk.speech_input.text, "Half a line")
    _check_near("sideways: at the bottom", _talk.talk_sheet.get_global_rect().end.y, _screen().y)
    root.size = UPRIGHT
    await _settle()
    _check("upright again: the draft is the hint", _talk.tap_hint.text, "Half a line")
    _completed["_test_turning_sideways_and_back"] = true


## A tablet is not a phone to the guard, and types the same way.
func _test_on_a_tablet() -> void:
    _guard._phone = false
    root.size = TABLET
    await _settle()
    _check("tablet: a tap on the talk types", _talk.tap_to_type, true)
    _check_near("tablet: edge to edge", _talk.talk_sheet.get_global_rect().size.x, _screen().x)
    _check_near("tablet: up to the room", _talk.talk_sheet.get_global_rect().position.y, ROOM_BOTTOM)
    _tap(_middle(_talk.log_scroll))
    _covered = 0.33
    await _settle()
    _check("tablet: typing", [_talk.typing, _talk.speech_input.has_focus()], [true, true])
    _check_near("tablet: the input is just over the keyboard", _talk.talk_sheet.get_global_rect().end.y, _screen().y * 0.67)
    _covered = 0.0
    await create_timer(0.6).timeout
    _check("tablet: the keyboard put away ends it", _talk.typing, false)
    _guard._phone = true
    _completed["_test_on_a_tablet"] = true


## LLM-828: a tap on the village takes the focus from a field, and does not walk.
func _test_world_tap_releases_text_focus() -> void:
    var main: GDScript = load("res://scripts/main.gd")
    await _start()
    _check("a focused field: the tap takes the focus", main.release_text_focus(root), true)
    _check("the field lost focus", _talk.speech_input.has_focus(), false)
    _check("nothing focused: the tap walks", main.release_text_focus(root), false)
    _completed["_test_world_tap_releases_text_focus"] = true


func _test_share_reading() -> void:
    _check("a keyboard", PhoneKeyboard.clean_share(0.39), 0.39)
    _check("the browser's bars", PhoneKeyboard.clean_share(0.08), 0.0)
    _check("no visualViewport", PhoneKeyboard.clean_share(-1.0), 0.0)
    _completed["_test_share_reading"] = true
