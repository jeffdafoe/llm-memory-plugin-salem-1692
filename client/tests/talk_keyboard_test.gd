extends SceneTree

## Headless harness for LLM-861: the talk panel's own on-screen keyboard types
## into its target field, and a tap on the village while a field has focus only
## takes the focus away (LLM-828). LLM-1401: the keyboard's autocorrect, its
## strip and its undo.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/talk_keyboard_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The keyboard and a TextEdit target are added to the root; keys are fired
## through press() and through the key Buttons' gui_input, as a touch would.

const TalkKeyboardScript = preload("res://scripts/talk_keyboard.gd")

const TESTS := [
    "_test_letters_capitalise_a_sentence",
    "_test_shift_is_one_letter",
    "_test_backspace_and_its_repeat",
    "_test_symbols_page",
    "_test_send_and_system_signals",
    "_test_emulated_mouse_then_first_touch_types_once",
    "_test_mouse_only_device_types",
    "_test_touch_then_emulated_mouse_types_once",
    "_test_second_finger_types",
    "_test_icons_are_drawn",
    "_test_world_tap_releases_text_focus",
    "_test_talk_field_touch_opens_own_keyboard",
    "_test_system_keyboard_round_trip",
    "_test_space_corrects_jeffs_line",
    "_test_punctuation_and_speak_correct",
    "_test_backspace_undoes_a_correction",
    "_test_strip_shows_and_keeps",
    "_test_game_names_are_not_corrected",
    "_test_no_correction_inside_other_text",
    "_test_strip_fits_the_height",
    "_test_selection_is_not_corrected",
    "_test_catalog_names_reach_the_keyboard",
]

var _keyboard: VBoxContainer = null
var _field: TextEdit = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _field = TextEdit.new()
    root.add_child(_field)
    _keyboard = TalkKeyboardScript.new()
    _keyboard.target = _field
    root.add_child(_keyboard)
    _keyboard.set_key_size(48.0, 18)
    _check_test_list()
    for t in TESTS:
        _current = t
        _reset()
        await call(t)
    _check_all_tests_ran()
    print("\n[talk_keyboard_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[talk_keyboard_test] ALL PASS")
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


func _reset() -> void:
    _field.text = ""
    _keyboard.set_game_words([])
    _keyboard.stop_repeat()
    if _keyboard.symbols_on:
        _keyboard.press("page")
    _keyboard.refresh_auto_shift()


func _type(ids: Array) -> void:
    for id in ids:
        _keyboard.press(id)
        _keyboard.release(id)


func _key(id: String) -> Button:
    return _keyboard._keys.get(id)


func _touch(id: String, index: int, pressed: bool) -> void:
    var event := InputEventScreenTouch.new()
    event.index = index
    event.pressed = pressed
    _key(id).gui_input.emit(event)


func _emulated_mouse(id: String, pressed: bool) -> void:
    var event := InputEventMouseButton.new()
    event.button_index = MOUSE_BUTTON_LEFT
    event.pressed = pressed
    event.device = InputEvent.DEVICE_ID_EMULATION
    _key(id).gui_input.emit(event)


func _test_letters_capitalise_a_sentence() -> void:
    _check("empty field: shift is on", _keyboard.shift_on, true)
    _type(["h", "i", ".", "space", "y", "o"])
    _check("a sentence start takes a capital", _field.text, "Hi. Yo")
    _check("mid-word: shift is off", _keyboard.shift_on, false)
    _done()


func _test_shift_is_one_letter() -> void:
    _field.text = "x"
    _field.set_caret_column(1)
    _keyboard.refresh_auto_shift()
    _type(["a", "shift", "b", "c"])
    _check("shift capitalises the next letter only", _field.text, "xaBc")
    _done()


func _test_backspace_and_its_repeat() -> void:
    _type(["a", "b", "c", "back"])
    _check("backspace removes one letter", _field.text, "Ab")
    _keyboard.press("back")
    _check("held backspace: the repeat is running", _keyboard._back_timer.is_stopped(), false)
    _keyboard._on_back_repeat()
    _check("a repeat removes one more", _field.text, "")
    _keyboard.release("back")
    _check("let go: the repeat stops", _keyboard._back_timer.is_stopped(), true)
    _check("emptied field: shift is back on", _keyboard.shift_on, true)
    _done()


func _test_symbols_page() -> void:
    _keyboard.press("page")
    _check("123: the symbols page", _keyboard.symbols_on, true)
    _check("123: a digit key exists", _key("1") != null, true)
    _check("123: no shift key", _key("shift") == null, true)
    _type(["1", "?"])
    _check("symbols are not capitalised", _field.text, "1?")
    _keyboard.press("page")
    _check("ABC: back to letters", _key("q") != null, true)
    _done()


func _test_send_and_system_signals() -> void:
    var sent := [0]
    var switched := [0]
    var on_send := func(): sent[0] += 1
    var on_system := func(): switched[0] += 1
    _keyboard.send_pressed.connect(on_send)
    _keyboard.system_pressed.connect(on_system)
    _type(["send", "system"])
    _check("Speak key sends", sent[0], 1)
    _check("keyboard key asks for the system keyboard", switched[0], 1)
    _check("neither types", _field.text, "")
    _keyboard.send_pressed.disconnect(on_send)
    _keyboard.system_pressed.disconnect(on_system)
    _done()


func _test_emulated_mouse_then_first_touch_types_once() -> void:
    _keyboard._touch_seen = false
    _emulated_mouse("a", true)
    _touch("a", 0, true)
    _emulated_mouse("a", false)
    _touch("a", 0, false)
    _check("a first tap whose emulated mouse comes first types once", _field.text, "A")
    _check("the first touch marks touches as seen", _keyboard._touch_seen, true)
    _done()


func _test_mouse_only_device_types() -> void:
    _keyboard._touch_seen = false
    _emulated_mouse("a", true)
    _emulated_mouse("a", false)
    _emulated_mouse("b", true)
    _emulated_mouse("b", false)
    _check("with no touch reaching the keys, the emulated mouse types", _field.text, "Ab")
    _done()


func _test_touch_then_emulated_mouse_types_once() -> void:
    _touch("a", 0, true)
    _emulated_mouse("a", true)
    _touch("a", 0, false)
    _emulated_mouse("a", false)
    _check("a tap types once, not again for its emulated mouse", _field.text, "A")
    _done()


func _test_second_finger_types() -> void:
    _touch("a", 0, true)
    _touch("b", 1, true)
    _touch("a", 0, false)
    _touch("b", 1, false)
    _check("a key pressed while another finger is down types", _field.text, "Ab")
    _done()


func _test_icons_are_drawn() -> void:
    var icon: ImageTexture = TalkKeyboardScript.make_icon("back", 2)
    _check("the backspace icon is 24x18 at scale 2", icon.get_size(), Vector2(24, 18))
    _check("the backspace key shows an icon, no text", _key("back").icon != null and _key("back").text == "", true)
    _done()


func _test_world_tap_releases_text_focus() -> void:
    _field.grab_focus()
    _check("field focused", _field.has_focus(), true)
    _check("a focused field: the tap takes the focus", load("res://scripts/main.gd").release_text_focus(root), true)
    _check("the field lost focus", _field.has_focus(), false)
    _check("nothing focused: the tap walks", load("res://scripts/main.gd").release_text_focus(root), false)
    _done()


## A talk panel built as on a touch device, so it has its own keyboard.
func _touch_talk_panel() -> CanvasLayer:
    var guard: Node = root.get_node("OrientationGuard")
    var was_touch: bool = guard._touch_text
    guard._touch_text = true
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    root.add_child(talk)
    guard._touch_text = was_touch
    return talk


func _test_talk_field_touch_opens_own_keyboard() -> void:
    var talk := _touch_talk_panel()
    _check("touch device: the panel has its own keyboard", talk.own_keyboard != null, true)
    _check("touch device: the field opens no system keyboard", talk.speech_input.virtual_keyboard_enabled, false)
    _check("before a tap: ours is down", talk.own_keyboard.visible, false)
    var touch := InputEventScreenTouch.new()
    touch.pressed = true
    talk.speech_input.gui_input.emit(touch)
    _check("a touch on the field opens ours", talk.own_keyboard.visible, true)
    talk._hide_own_keyboard()
    var click := InputEventMouseButton.new()
    click.button_index = MOUSE_BUTTON_LEFT
    click.pressed = true
    talk.speech_input.gui_input.emit(click)
    _check("an emulated mouse press on the field opens ours", talk.own_keyboard.visible, true)
    talk.free()
    _done()


func _test_system_keyboard_round_trip() -> void:
    var talk := _touch_talk_panel()
    talk._show_own_keyboard()
    talk.own_keyboard.press("system")
    _check("switch key: ours goes down", talk.own_keyboard.visible, false)
    _check("switch key: system mode on", talk.system_keyboard, true)
    _check("switch key: the field may open the device keyboard", talk.speech_input.virtual_keyboard_enabled, true)
    talk._on_keyboard_button_pressed()
    _check("Speak-row key: ours comes back", talk.own_keyboard.visible, true)
    _check("Speak-row key: system mode ends", talk.system_keyboard, false)
    _check("Speak-row key: the field opens no system keyboard", talk.speech_input.virtual_keyboard_enabled, false)
    talk._on_keyboard_button_pressed()
    _check("Speak-row key again: ours goes down", talk.own_keyboard.visible, false)
    talk.free()
    _done()


## Type a line as keys: a space is the space key.
func _type_text(text: String) -> void:
    for ch in text:
        _type(["space"] if ch == " " else [ch.to_lower()])


func _test_space_corrects_jeffs_line() -> void:
    _type_text("do yu have anytjin to eat ")
    _check("space corrects each typo", _field.text, "Do you have anything to eat ")
    _done()


func _test_punctuation_and_speak_correct() -> void:
    _type_text("yu")
    _type([","])
    _type_text(" teh")
    _type(["."])
    _check("a comma and a period correct the word before them", _field.text, "You, the.")
    _field.text = ""
    _keyboard.refresh_auto_shift()
    var at_send := [""]
    var on_send := func(): at_send[0] = _field.text
    _keyboard.send_pressed.connect(on_send)
    _type_text("i have anytjin")
    _type(["send"])
    _keyboard.send_pressed.disconnect(on_send)
    _check("Speak corrects the last word before it sends", at_send[0], "I have anything")
    _done()


func _test_backspace_undoes_a_correction() -> void:
    _type_text("yu ")
    _check("corrected", _field.text, "You ")
    _type(["back"])
    _check("a backspace right after puts the typed word back", _field.text, "Yu ")
    _check("the caret stays after the space", _keyboard.text_before_caret(), "Yu ")
    _type(["back"])
    _check("the next backspace deletes", _field.text, "Yu")
    _type_text(" yu ")
    _check("the kept word is not corrected again in this line", _field.text, "Yu yu ")
    _type_text("teh ")
    _type(["a", "back", "back", "back"])
    _check("after another key a backspace only deletes", _field.text, "Yu yu th")
    _field.text = ""
    _keyboard.refresh_auto_shift()
    _type_text("yu ")
    _check("a new line corrects the word again", _field.text, "You ")
    _done()


func _test_strip_shows_and_keeps() -> void:
    _type_text("yu")
    _keyboard._update_strip()
    _check("the strip shows the typed word", _keyboard._keep_button.visible and _keyboard._keep_button.text == "\"Yu\"", true)
    _check("the strip shows the correction", _keyboard._fix_label.text, "You")
    var tap := InputEventScreenTouch.new()
    tap.pressed = true
    _keyboard._keep_button.gui_input.emit(tap)
    _keyboard._update_strip()
    _check("a tap on the typed word empties the strip", _keyboard._keep_button.visible, false)
    _type(["space"])
    _check("the kept word is left", _field.text, "Yu ")
    _keyboard._update_strip()
    _check("after a space the strip is empty", _keyboard._fix_label.visible, false)
    _type_text("the")
    _keyboard._update_strip()
    _check("a known word: the strip is empty", _keyboard._keep_button.visible, false)
    _done()


func _test_game_names_are_not_corrected() -> void:
    _keyboard.set_game_words(["Ezekiel Crane", "Goody Thorne"])
    _type_text("goody thorne and ezekeil ")
    _check("names are left, a mistyped name becomes the name", _field.text, "Goody thorne and Ezekiel ")
    _done()


func _test_no_correction_inside_other_text() -> void:
    _keyboard.press("page")
    _type(["1", "2"])
    _keyboard.press("page")
    _type_text("yu ")
    _check("a word joined to a number is left", _field.text, "12yu ")
    _field.text = "yu"
    _field.set_caret_column(1)
    _type(["space"])
    _check("a space inside a word does not correct", _field.text, "y u")
    _done()


func _test_strip_fits_the_height() -> void:
    var height := 300.0
    var key_height: float = TalkKeyboardScript.key_height_for(height)
    _check("the keyboard height round-trips", is_equal_approx(TalkKeyboardScript.height_for(key_height), height), true)
    _check("a key's neighbours on our layout", TalkKeyboardScript.key_neighbors()["h"].has("j"), true)
    _check("far keys are not neighbours", TalkKeyboardScript.key_neighbors()["h"].has("n"), false)
    _done()


func _test_selection_is_not_corrected() -> void:
    _field.text = "Yu teh"
    _field.select(0, 3, 0, 6)
    _type(["space"])
    _check("space over a selection replaces it, no correction", _field.text, "Yu  ")
    _field.text = ""
    _keyboard.refresh_auto_shift()
    _type_text("yu ")
    _check("corrected", _field.text, "You ")
    _field.select(0, 0, 0, 4)
    _type(["back"])
    _check("backspace over a selection right after a correction deletes it", _field.text, "")
    _done()


func _test_catalog_names_reach_the_keyboard() -> void:
    var talk := _touch_talk_panel()
    talk._show_own_keyboard()
    var kb = talk.own_keyboard
    for ch in "wanr":
        kb.press(ch)
    await process_frame
    _check("before the catalog: the strip offers a correction", kb._keep_button.visible, true)
    talk.pay_panel.set_catalog([{"name": "wanr", "display_label": "wanr"}])
    await process_frame
    _check("the catalog arriving clears the strip without a key", kb._keep_button.visible, false)
    _check("the catalog's goods are known", kb._correction("wanr"), "")
    talk.free()
    _done()
