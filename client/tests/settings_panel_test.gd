extends SceneTree

## Headless harness for the window "Village settings" (LLM-1666): village_settings.gd (what
## the engine told, a change on its way, late answers) against a pretend engine,
## settings_panel.gd and setting_row.gd: values as an admin reads them and as they are
## stored, refusals, Undo, the pages, the search, day and night, and the wiring in main.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/settings_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_shown_and_stored",
    "_test_pages",
    "_test_every_setting_has_its_line",
    "_test_a_switch",
    "_test_a_switch_the_other_way_round",
    "_test_a_number",
    "_test_a_field_is_saved_when_it_is_left",
    "_test_escape_takes_back",
    "_test_a_refusal",
    "_test_no_answer",
    "_test_undo",
    "_test_when_a_change_works",
    "_test_fixed",
    "_test_a_long_text",
    "_test_a_long_text_that_is_not_saved",
    "_test_changed_only",
    "_test_search",
    "_test_logout",
    "_test_a_late_401",
    "_test_it_cannot_be_read",
    "_test_read_while_he_types",
    "_test_an_old_answer",
    "_test_day_and_night",
    "_test_upright",
    "_test_turned",
    "_test_main",
]

const ROUTE := "/api/village/admin/settings"
const WAGE := "constable_wage_per_day"

class Village extends Node:
    var current_phase := "night"
    var village_hour := 19

## Loaded in _run_once: it names Auth, which is not there yet when this file is read.
var Settings: GDScript = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _told: Dictionary = {}
var _model: Node = null
var _panel: CanvasLayer = null
var _village: Village = null
## Requests that wait for an answer: [method, route, body, answer].
var _out: Array = []


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    create_timer(80.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    Settings = load("res://scripts/village_settings.gd")
    var listed := {}
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    _told = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/village_settings.json"))
    root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
    root.size = Vector2i(1280, 720)
    for t in TESTS:
        _current = t
        _build()
        await call(t)
        _panel.free()
        _model.free()
        _village.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[settings_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: %s: got %s, want %s" % [_current, label, got, want])


func _done() -> void:
    _completed[_current] = true


func _build() -> void:
    _out = []
    _model = Settings.new()
    _model.send = func(method: int, route: String, body: String, answer: Callable) -> void:
        _out.append([method, route, body, answer])
    root.add_child(_model)
    _village = Village.new()
    root.add_child(_village)
    _panel = load("res://scripts/settings_panel.gd").new()
    _panel.model = _model
    _panel.world = _village
    root.add_child(_panel)


## Answers the oldest request.
func _answer(status: int, body: Dictionary) -> void:
    _out.pop_front()[3].call(status, JSON.stringify(body) if status != 0 else "")


func _open(which := 0) -> void:
    _panel.open()
    _answer(200, _told)
    _panel.turn_to(which)


func _one(key: String, changes := {}) -> Dictionary:
    for one in _told["settings"]:
        if one["key"] == key:
            return one.merged(changes, true)
    return {}


## What the oldest request wants to change: [key, value], or [] for another request.
func _asked() -> Array:
    if _out.is_empty() or _out[0][0] != HTTPClient.METHOD_POST or _out[0][1] != ROUTE:
        return []
    var body: Dictionary = JSON.parse_string(_out[0][2])
    return [body["key"], body["value"]]


func _row(key: String):
    return _panel.rows.get(key)


func _type(key: String, text: String) -> void:
    _row(key).field.grab_focus()
    _row(key).field.text = text


func _escape() -> void:
    for down in [true, false]:
        var key := InputEventKey.new()
        key.keycode = KEY_ESCAPE
        key.pressed = down
        root.push_input(key)


# --- the tests ---

func _test_shown_and_stored() -> void:
    var plain := {"kind": "int"}
    var percent := {"kind": "int", "per": 10.0}
    var minutes := {"kind": "duration", "per": 60.0}
    for row in [[plain, "12", "12"], [percent, "100", "10"], [percent, "25", "2.5"], [minutes, "3600", "60"], [minutes, "90", "1.5"], [percent, "0", "0"]]:
        _check("%s is read as" % [row], Settings.shown(row[0], row[1]), row[2])
        _check("%s is stored as" % [row], Settings.stored(row[0], row[2]), row[1])
    _check("spaces go", Settings.stored(plain, " 7 "), "7")
    _check("no number goes as it is, for the engine to refuse", Settings.stored(percent, "many"), "many")
    _check("a long text keeps its spaces", Settings.stored({"kind": "string", "long": true}, "# A\n"), "# A\n")
    for opposite in [false, true]:
        var one := {"kind": "bool", "opposite": opposite}
        for on in [false, true]:
            _check("a switch there and back, %s" % opposite, Settings.is_on(one, Settings.stored_switch(one, on)), on)
    _check("the other way round, on is false", Settings.stored_switch({"opposite": true}, true), "false")
    _check("a unit from the key", Settings.unit_of({"key": "x_interval_seconds", "kind": "duration"}), "seconds")
    _check("the unit in words is first", Settings.unit_of({"key": "x_seconds", "kind": "duration", "unit": "minutes"}), "minutes")
    _done()


func _test_pages() -> void:
    _panel.open()
    _check("until it is read", [_panel.about_label.text, _panel.rows.size()], ["Reading the settings.", 0])
    _answer(200, _told)
    var names: Array = _told["sections"].map(func(section): return section["name"])
    _check("the engine's pages, and two more", _panel.pages_box.find_children("*", "Button", true, false).map(func(b): return b.text),
        names + ["Changed (3)", "All %d settings" % _told["settings"].size()])
    for i in names.size():
        _panel.page_buttons[i].pressed.emit()
        _check("%s: its settings in their order" % names[i], _panel.rows.keys(), _told["sections"][i]["keys"])
        _check("%s: only the first page has day and night" % names[i], _panel.day_button != null, i == 0)
    _done()


func _test_every_setting_has_its_line() -> void:
    _open(_panel.EVERYTHING)
    _check("all of them", _panel.rows.size(), _told["settings"].size())
    _check("by key", _row(WAGE).find_children("*", "Label", true, false)[0].text, WAGE)
    _done()


func _test_a_switch() -> void:
    _open()
    var row = _row("eco_enabled")
    _check("off, and it says so", [row.switch.button_pressed, row._unit_label.text], [false, "Off"])
    row.switch.button_pressed = true
    row.switch.pressed.emit()
    _check("sent at once", _asked(), ["eco_enabled", "true"])
    _check("not twice", row.switch.disabled, true)
    _answer(200, _one("eco_enabled", {"value": "true"}))
    _check("on", [row.switch.button_pressed, row.switch.disabled, row._unit_label.text, row.undo_button.visible], [true, false, "On", false])
    _done()


func _test_a_switch_the_other_way_round() -> void:
    _open()
    var row = _row("agent_ticks_paused")
    _check("not paused is on", row.switch.button_pressed, true)
    row.switch.button_pressed = false
    row.switch.pressed.emit()
    _check("off is paused", _asked(), ["agent_ticks_paused", "true"])
    _answer(200, _one("agent_ticks_paused", {"value": "true"}))
    _check("and stays off", row.switch.button_pressed, false)
    _check("the default is told the other way round too", row.note_label.text, "Changed. The default is on.")
    _done()


func _test_a_number() -> void:
    _open(3)
    var row = _row("well_damage_chance_permille")
    _check("25 permille", [row.field.text, row._unit_label.text, row.note_label.text], ["2.5", "%", "Changed. The default is 10 %."])
    _type("well_damage_chance_permille", "7.5")
    row.field.text_submitted.emit("7.5")
    _check("Enter sends it as it is stored", [_asked(), _out.size()], [["well_damage_chance_permille", "75"], 1])
    _check("meanwhile", [row.field.editable, row.field.text, row.note_label.text], [false, "7.5", "Saving…"])
    _answer(200, _one("well_damage_chance_permille", {"value": "75"}))
    _check("saved", [row.field.editable, row.field.text, _model.value_of("well_damage_chance_permille")], [true, "7.5", "75"])
    row.field.grab_focus()
    row.field.release_focus()
    _check("nothing typed, nothing sent", _out.size(), 0)
    _done()


func _test_a_field_is_saved_when_it_is_left() -> void:
    _open(2)
    _type(WAGE, "18")
    _panel.turn_to(0)
    _check("another page", [_asked(), _out.size()], [[WAGE, "18"], 1])
    _answer(200, _one(WAGE, {"value": "18"}))
    _panel.turn_to(2)
    _check("it is there", _row(WAGE).field.text, "18")
    _type(WAGE, "20")
    _panel.close()
    _check("the window is closed", [_asked(), _out.size()], [[WAGE, "20"], 1])
    _done()


func _test_escape_takes_back() -> void:
    _open(2)
    _type(WAGE, "99")
    _escape()
    _check("the old value, and the window is open", [_row(WAGE).field.text, _panel.is_open(), _out.size()], ["16", true, 0])
    _type(WAGE, "18")
    _model.settings[WAGE] = _one(WAGE, {"value": "17"})
    _panel._on_read()
    _check("another admin changed it: what he types stays", _row(WAGE).field.text, "18")
    _escape()
    _check("and Escape gives the value of now", [_row(WAGE).field.text, _out.size()], ["17", 0])
    _escape()
    _check("then it closes", [_panel.is_open(), _out.size()], [false, 0])
    _done()


func _test_a_refusal() -> void:
    _open()
    _type("world_dawn_time", "banana")
    _row("world_dawn_time").field.release_focus()
    _answer(400, {"error": "world_dawn_time must be a time such as 07:00, got \"banana\""})
    var row = _row("world_dawn_time")
    _check("the old value stays, and it says why, by the name", [row.field.text, row.problem_label.text, row.problem_label.visible],
        ["07:00", "Dawn must be a time such as 07:00, got \"banana\".", true])
    _type("world_dawn_time", "06:30")
    row.field.release_focus()
    _check("the next try takes the words away", row.problem_label.visible, false)
    _answer(200, _one("world_dawn_time", {"value": "06:30"}))
    _check("saved", [row.field.text, row.problem_label.visible], ["06:30", false])
    _done()


func _test_no_answer() -> void:
    _open(2)
    _type(WAGE, "18")
    _row(WAGE).field.release_focus()
    _answer(0, {})
    _check("it does not say that it failed or worked", _row(WAGE).problem_label.text, _model.NO_ANSWER)
    _check("and reads them again", _out[0][0], HTTPClient.METHOD_GET)
    var told := _told.duplicate(true)
    for one in told["settings"]:
        if one["key"] == WAGE:
            one["value"] = "18"
    _answer(200, told)
    _check("it was saved after all", _row(WAGE).field.text, "18")
    _done()


func _test_undo() -> void:
    _open(2)
    var row = _row(WAGE)
    _check("changed", [row.note_label.text, row.undo_button.visible], ["Changed. The default is 12 coins a day.", true])
    _check("at its default there is nothing to undo", _row("public_works_bounty").undo_button.visible, false)
    row.undo_button.pressed.emit()
    _check("the default is sent", _asked(), [WAGE, "12"])
    _answer(200, _one(WAGE, {"value": "12"}))
    _check("as it was", [row.field.text, row.undo_button.visible, row.note_label.get_parent().visible], ["12", false, false])
    _check("one less is changed", _panel.page_buttons[_panel.CHANGED].text, "Changed (2)")
    _done()


func _test_when_a_change_works() -> void:
    _open(_panel.EVERYTHING)
    var words := {}
    for one in _told["settings"]:
        if one.get("fixed") != true:
            words[one["takes_effect"]] = one["key"]
    _check("the fixture has all three", words.has_all(["immediately", "on_restart", "unaudited"]), true)
    _check("after a restart: always said", _row(words["on_restart"]).note_label.text.contains("after a restart"), true)
    var key: String = words["unaudited"]
    _check("not known: silent until it is changed", _row(key).note_label.text, "")
    _model.settings[key] = _one(key, {"value": "123456"})
    _row(key).fill()
    _check("not known: it does not claim that it works", _row(key).note_label.text.contains("may need a restart"), true)
    _done()


func _test_fixed() -> void:
    _open(2)
    var row = _row("village_name")
    _check("plain words, no field", [row.field, row._unit_label.text, row.undo_button.visible], [null, "Salem", false])
    _done()


func _test_a_long_text() -> void:
    _open(1)
    var key := "privacy_policy"
    _check("nothing to save", _row(key).save_button.disabled, true)
    _row(key).long_field.text = "# Privacy\n\nWe keep little."
    _row(key).long_field.text_changed.emit()
    _check("only its button saves it", [_row(key).save_button.disabled, _out.size()], [false, 0])
    _row(key).long_field.grab_focus()
    _escape()
    _check("Escape does not take a long text away", [_row(key).long_field.text.length(), _panel.is_open()], [26, true])
    _panel.turn_to(0)
    _panel.close()
    _check("nor is it sent", _out.size(), 0)
    _panel.open()
    _answer(200, _told)
    _panel.turn_to(1)
    _check("it is there again, and can be saved", [_row(key).long_field.text, _row(key).save_button.disabled], ["# Privacy\n\nWe keep little.", false])
    _row(key).save_button.pressed.emit()
    _check("as it is", _asked(), [key, "# Privacy\n\nWe keep little."])
    _answer(200, _one(key, {"value": "# Privacy\n\nWe keep little."}))
    _check("saved", [_row(key).save_button.disabled, _row(key).note_label.text], [true, "Changed."])
    _done()


func _test_a_long_text_that_is_not_saved() -> void:
    _open(1)
    var key := "privacy_policy"
    var words := "# Privacy\n"
    _row(key).long_field.text = words
    _row(key).save_button.disabled = false
    _row(key).save_button.pressed.emit()
    _check("on its way", [_row(key).long_field.editable, _row(key).long_field.text], [false, words])
    _panel.turn_to(0)
    _answer(400, {"error": "privacy_policy is too long"})
    _panel.turn_to(1)
    _check("refused: his words stay, and it says why", [_row(key).long_field.text, _row(key).save_button.disabled, _row(key).problem_label.text],
        [words, false, "Privacy policy is too long."])
    _row(key).save_button.pressed.emit()
    _answer(0, {})
    _answer(200, _told)
    _check("no answer, and not saved: they stay", [_row(key).long_field.text, _row(key).save_button.disabled], [words, false])
    _row(key).save_button.pressed.emit()
    _answer(200, _one(key, {"value": "# Privacy"}))
    _check("saved, without the spaces at the end", [_row(key).long_field.text, _row(key).save_button.disabled], ["# Privacy", true])
    _done()


func _test_changed_only() -> void:
    _open(_panel.CHANGED)
    var keys: Array = _panel.rows.keys()
    keys.sort()
    _check("those that are not at their default", keys, [WAGE, "eco_enabled", "well_damage_chance_permille"])
    _row(WAGE).undo_button.pressed.emit()
    _answer(200, _one(WAGE, {"value": "12"}))
    _check("Undo takes it off the page", [_panel.rows.has(WAGE), _panel.rows.size(), _panel.page_buttons[_panel.CHANGED].text], [false, 2, "Changed (2)"])
    _model.settings[WAGE] = _one(WAGE)
    _panel._on_read()
    _check("changed by somebody else: it is there", _panel.rows.has(WAGE), true)
    _type(WAGE, "18")
    _model.settings["eco_enabled"] = _one("eco_enabled", {"value": "true"})
    _panel._on_read()
    _check("not while he types", _panel.rows.has("eco_enabled"), true)
    _escape()
    await process_frame
    _check("but when he has ended", [_panel.rows.has("eco_enabled"), _panel.rows.has(WAGE), _out.size()], [false, true, 0])
    for key in keys:
        _model.settings[key] = _one(key, {"value": _one(key)["default"]})
    _panel.turn_to(_panel.CHANGED)
    _check("none", [_panel.rows.size(), _panel.about_label.text], [0, "Every setting is at its default."])
    _done()


func _test_search() -> void:
    _open(2)
    _panel.search_field.text = "w"
    _panel.search_field.text_changed.emit("w")
    _check("one letter is no search", _panel.page, 2)
    for words in ["wage", "CONSTABLE'S wage", "constable_wage", "town chest"]:
        _panel.search_field.text = words
        _panel.search_field.text_changed.emit(words)
        _check("found by %s" % words, _panel.rows.has(WAGE), true)
    var found: Array = _model.found("court")
    var names: Array = found.map(func(key): return _model.setting(key).has("name"))
    _check("those with a name are first", names.find(false) > 0 and names.rfind(true) < names.find(false), true)
    _panel.search_field.text = "zzz"
    _panel.search_field.text_changed.emit("zzz")
    _check("nothing", [_panel.rows.size(), _panel.about_label.text], [0, "0 settings."])
    _escape()
    _check("Escape ends the search, on the page before", [_panel.is_open(), _panel.search_field.text, _panel.page], [true, "", 2])
    _done()


func _test_logout() -> void:
    _open(2)
    _type(WAGE, "18")
    _panel.reset()
    _model.forget()
    _check("what is typed is not sent", [_out.size(), _panel.is_open(), _model.known], [0, false, false])
    _open(2)
    _type(WAGE, "18")
    _row(WAGE).field.release_focus()
    _panel.reset()
    _model.forget()
    _answer(200, _one(WAGE, {"value": "18"}))
    _check("a late answer changes nothing", [_model.settings, _model.saving], [{}, {}])
    _done()


func _test_a_late_401() -> void:
    var auth: Node = root.get_node("Auth")
    var ended := []
    var hear := func() -> void: ended.append(true)
    auth.session_expired.connect(hear)
    auth._token = "of now"
    auth.authenticated = true
    _model.refresh()
    _model.forget()
    _answer(401, {})
    _check("of the login before: the login of now stays", ended.size(), 0)
    auth.session_expired.connect(_model.forget, CONNECT_ONE_SHOT)
    var told := []
    _model.changed.connect(func() -> void: told.append(true))
    _model.refresh()
    _answer(401, {})
    _check("of the login of now: it ends, and the answer goes no further", [ended.size(), told.size(), _model.failed], [1, 0, false])
    auth.session_expired.disconnect(hear)
    _done()


func _test_it_cannot_be_read() -> void:
    _panel.open()
    _answer(403, {"error": "no"})
    _check("it says so", [_panel.about_label.text.contains("could not be read"), _panel.page_buttons.size()], [true, 0])
    _panel.close()
    _open(2)
    _model.refresh()
    _answer(500, {})
    _check("the old ones stay, and it says so", [_row(WAGE).field.text, _panel.about_label.text.contains("may be old")], ["16", true])
    _done()


func _test_read_while_he_types() -> void:
    _open(2)
    _type(WAGE, "18")
    var field = _row(WAGE).field
    _model.refresh()
    _answer(200, _told)
    _check("his field stays, and the keyboard in it", [_row(WAGE).field == field, field.text, field.has_focus()], [true, "18", true])
    _done()


## A list that was read before a change is older than the change.
func _test_an_old_answer() -> void:
    _open(2)
    _model.refresh()
    _type(WAGE, "18")
    _row(WAGE).field.release_focus()
    var read = _out.pop_front()
    read[3].call(200, JSON.stringify(_told))
    _check("while the change is on its way it is not taken", [_out.size(), _model.saving.has(WAGE)], [1, true])
    _answer(200, _one(WAGE, {"value": "18"}))
    _check("the change stays, and they are read again", [_model.value_of(WAGE), _out[0][0]], ["18", HTTPClient.METHOD_GET])
    _answer(200, _told)
    _model.refresh()
    _model.save(WAGE, "19")
    _out[1][3].call(200, JSON.stringify(_one(WAGE, {"value": "19"})))
    _out.remove_at(1)
    _answer(200, _told)
    _check("nor when the change is done first", [_model.value_of(WAGE), _out.size()], ["19", 1])
    _done()


func _test_day_and_night() -> void:
    _open()
    _check("night: only day can be pressed", [_panel.day_button.disabled, _panel.night_button.disabled], [false, true])
    _check("the hour", _panel._clock_label.text, "It is night now (7pm). Dawn and dusk change it.")
    _panel.day_button.pressed.emit()
    _check("the order", [_out[0][1], JSON.parse_string(_out[0][2])], ["/api/village/admin/phase", {"phase": "day"}])
    _check("not twice", [_panel.day_button.disabled, _panel.night_button.disabled], [true, true])
    _answer(422, {"error": "no such phase"})
    _check("refused", [_panel._phase_problem.text, _panel.day_button.disabled], ["No such phase.", false])
    _panel.day_button.pressed.emit()
    _village.current_phase = "day"
    _panel.on_time_changed()
    _answer(200, {"from": "night", "to": "day", "objects_affected": 3})
    _check("day", [_panel.day_button.disabled, _panel.night_button.disabled, _panel._phase_problem.visible], [true, false, false])
    _done()


func _test_upright() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    guard._upright = true
    root.size = Vector2i(720, 1558)
    _panel.open()
    _answer(200, _told)
    _check("the pages first", [_panel._pages_scroll.visible, _panel._right.visible, _panel.back_button.visible], [true, false, false])
    _panel.page_buttons[2].pressed.emit()
    _check("then its settings, with its name above", [_panel._pages_scroll.visible, _panel._right.visible, _panel.title_label.text], [false, true, "The village"])
    _escape()
    _check("Escape goes back to the pages", [_panel.is_open(), _panel.page], [true, _panel.PAGES])
    _escape()
    _check("and away", _panel.is_open(), false)
    guard._touch_text = false
    guard._upright = false
    root.size = Vector2i(1280, 720)
    _done()


func _test_turned() -> void:
    for which in [_panel.PAGES, 2]:
        root.size = Vector2i(720, 1558)
        _panel.open()
        _answer(200, _told)
        if which != _panel.PAGES:
            _panel.turn_to(which)
        root.size = Vector2i(1280, 720)
        await process_frame
        _check("wide, from %d: both parts" % which, [_panel._pages_scroll.visible, _panel._right.visible, _panel.page], [true, true, maxi(0, which)])
        _check("wide, from %d: with its lines" % which, _panel.rows.is_empty(), false)
        root.size = Vector2i(720, 1558)
        await process_frame
        _check("narrow again: the settings", [_panel._pages_scroll.visible, _panel._right.visible], [false, true])
        _panel.close()
    root.size = Vector2i(1280, 720)
    _done()


## The wiring in main.gd, which needs a login to run.
func _test_main() -> void:
    var main := FileAccess.get_file_as_string("res://scripts/main.gd")
    for line in ["top_bar.menu.settings_pressed.connect(_on_settings_pressed)", "settings_panel_layer.model = village_settings", "settings_panel_layer.world = world",
            "village_settings.forget()", "top_bar.menu.set_settings_visible(Auth.village_admin)", "world.phase_set.connect(settings_panel_layer.on_time_changed)"]:
        _check(line, main.contains(line), true)
    _done()
