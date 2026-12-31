extends SceneTree

## Headless harness for the window "Connect villages" (LLM-1638): coordinator.gd (the
## state, the orders, the answers that come late) against a pretend engine, and
## coordinator_panel.gd: every state of a village with its coordinator, every refusal,
## the villages that ask to join, Approve and Refuse, names from strangers, phone sizes,
## and the wiring in main.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/coordinator_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_every_state",
    "_test_a_state_not_known_here",
    "_test_it_cannot_be_read",
    "_test_join",
    "_test_every_refusal",
    "_test_travelers",
    "_test_no_answer",
    "_test_ask_again",
    "_test_leave",
    "_test_call_it_off",
    "_test_lost",
    "_test_leaving",
    "_test_the_frame",
    "_test_old_answers",
    "_test_seen",
    "_test_answered",
    "_test_only_admins",
    "_test_requests_in_the_window",
    "_test_requests_from_the_list",
    "_test_the_only_request",
    "_test_the_only_request_is_another_one_now",
    "_test_a_request",
    "_test_same_key",
    "_test_warnings",
    "_test_approve_and_refuse",
    "_test_he_goes_on_while_it_is_decided",
    "_test_a_refused_decision",
    "_test_answered_by_somebody_else",
    "_test_a_request_changes_while_it_is_read",
    "_test_a_second_press",
    "_test_strangers_names",
    "_test_plain",
    "_test_back_and_escape",
    "_test_keyboard",
    "_test_sizes",
    "_test_words_for_time",
    "_test_main",
]

const NOW := "2026-12-30T18:00:00Z"
const ROUTE := "/api/village/coordinator"

## State -> what the engine says, and the buttons that the window must have.
const STATES := {
    "none": [{"coordinator": "", "message": "This village has no coordinator. Enter the address of one, and it can be connected with other villages."}, ["Ask to join (off)"]],
    "asking, with a code": [{"state": "asking", "code": "K7QM-2XRD", "message": "Waiting for the owner of world.example.com. Send them this code."}, ["Call it off"]],
    "asking": [{"message": "world.example.com is looking whether this village can be reached at its address."}, ["Call it off"]],
    "joined": [{"linked": true, "message": "This village is connected to world.example.com."}, ["Leave"]],
    "joined, not linked": [{"state": "joined", "message": "There is no connection to world.example.com now. This village tries again by itself."}, ["Leave"]],
    "joined, with a code": [{"state": "joined", "code": "K7QM-2XRD", "message": "world.example.com does not know this village any more. Its owner has to approve it again. Send them this code."}, ["Leave"]],
    "declined": [{"ask_again_at": "2026-12-31T08:00:00.123Z", "message": "The owner of world.example.com has refused this village. You can ask again a day after that."}, ["Ask again (off)", "Leave"]],
    "declined, a day later": [{"state": "declined", "ask_again_at": "2026-12-30T17:59:00Z", "message": "The owner of world.example.com has refused this village. You can ask again."}, ["Ask again", "Leave"]],
    "ended": [{"message": "The owner of world.example.com has ended the connection of this village. You can ask to join again."}, ["Ask again", "Leave"]],
    "unanswered": [{"message": "The owner of world.example.com has not answered for two weeks, so this village does not ask any more. You can ask again."}, ["Ask again", "Leave"]],
    "lost": [{"message": "This server has lost its key for world.example.com. Join world.example.com again, or leave it."}, ["Join again", "Leave"]],
    "leaving": [{"message": "This village is leaving world.example.com."}, []],
}

const BEVERLY := {"code": "K7QM-2XRD", "name": "Beverly", "address": "https://beverly.example.com", "since": "2026-12-30T14:02:11Z", "known": "", "warning": ""}
const IPSWICH := {"code": "B4TN-90HS", "name": "Ipswich", "address": "https://ipswich.example.net", "since": "2026-12-29T14:02:11Z", "known": "", "warning": ""}

var _guard: Node = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _c: Node = null
var _panel: CanvasLayer = null
var _out: Array = []
var _clock := 0.0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    create_timer(80.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    _guard = root.get_node("OrientationGuard")
    var listed := {}
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    for t in TESTS:
        _current = t
        _screen(Vector2i(1280, 720), false, false)
        _build()
        await call(t)
        _panel.free()
        _c.free()
    _screen(Vector2i(1280, 720), false, false)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[coordinator_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: %s: got %s, want %s" % [_current, label, got, want])


func _done() -> void:
    _completed[_current] = true


func _screen(size: Vector2i, touch: bool, upright: bool) -> void:
    _guard._touch_text = touch
    _guard._upright = upright
    root.content_scale_size = Vector2i.ZERO
    root.size = size


func _build() -> void:
    _out = []
    _clock = float(Time.get_unix_time_from_datetime_string(NOW))
    _c = load("res://scripts/coordinator.gd").new()
    _c.send = func(method: int, route: String, body: String, answer: Callable) -> void:
        _out.append({"get": method == HTTPClient.METHOD_GET, "route": route, "body": JSON.parse_string(body) if body != "" else null, "answer": answer})
    root.add_child(_c)
    _panel = load("res://scripts/coordinator_panel.gd").new()
    _panel.coordinator = _c
    _panel.clock = func() -> float: return _clock
    _panel.bias = func() -> int: return -300
    _panel.texture_hook = func(_path: String) -> Texture2D: return null
    root.add_child(_panel)


## What GET /api/village/coordinator says; every POST answers the same.
func _dto(changes := {}) -> Dictionary:
    var out := {"contract_version": 2, "state": "none", "coordinator": "world.example.com", "code": "", "since": "2026-12-30T14:02:11.482Z",
        "linked": false, "message": "A sentence.", "answer_read": true, "ask_again_at": null, "leaving": null, "requests": null}
    out.merge(changes, true)
    return out


func _own(requests: Array, changes := {}) -> Dictionary:
    return _dto({"state": "joined", "linked": true, "message": "This village is connected to world.example.com.", "requests": requests}.merged(changes, true))


## Answers the oldest request that is out.
func _answer(code: int, body = {}) -> void:
    if _out.is_empty():
        _check("a request is out", false, true)
        return
    _out.pop_front()["answer"].call(code, JSON.stringify(body))


func _what() -> Array:
    return _out.map(func(o: Dictionary) -> String: return ("GET " if o["get"] else "POST ") + o["route"].trim_prefix("/api/village/"))


## An admin who has logged in, with this state told.
func _told(dto: Dictionary) -> void:
    _c.begin(true)
    _answer(200, dto)


## The window open on this state, and its buttons ready.
func _open(dto: Dictionary) -> void:
    _told(dto)
    _panel.open()
    _answer(200, dto)
    await _ready_now()


func _ready_now() -> void:
    _panel._held_until = 0
    _panel._off_until = 0
    await _settle()


func _settle(frames := 5) -> void:
    for i in frames:
        await process_frame


func _words(node: Node) -> Array:
    return node.find_children("*", "Label", true, false).filter(func(l: Label) -> bool: return l.is_visible_in_tree()) \
        .map(func(l: Label) -> String: return l.text)


func _buttons() -> Array:
    return [_panel.go_button, _panel.end_button].filter(func(b: Button) -> bool: return b.is_visible_in_tree()) \
        .map(func(b: Button) -> String: return b.text + (" (off)" if b.disabled else ""))


func _foot() -> String:
    return _panel.foot_label.text if _panel.foot_label.visible else ""


func _click(at: Vector2) -> void:
    for down in [true, false]:
        var event := InputEventMouseButton.new()
        event.button_index = MOUSE_BUTTON_LEFT
        event.pressed = down
        event.position = at
        event.global_position = at
        root.push_input(event, true)
        await process_frame


func _centre(control: Control) -> Vector2:
    return control.get_global_rect().get_center()


# --- the states ---

func _test_every_state() -> void:
    _check("the engine's states", STATES.keys().filter(func(s): return not "," in s),
        ["none", "asking", "joined", "declined", "ended", "unanswered", "lost", "leaving"])
    for which in STATES:
        var dto := _dto(STATES[which][0])
        if not STATES[which][0].has("state"):
            dto["state"] = which
        await _open(dto)
        _check("%s: the engine's sentence" % which, _panel.message_label.text, dto["message"])
        _check("%s: the buttons" % which, _buttons(), STATES[which][1])
        _check("%s: the code" % which, [_panel.code_box.is_visible_in_tree(), _panel.code_label.text], [dto["code"] != "", dto["code"]])
        _check("%s: the place for an address" % which, _panel.address_field.is_visible_in_tree(), which == "none")
        _check("%s: the title, and no way back" % which, [_panel.title_label.text, _panel.back_button.visible], ["Connect villages", false])
        _panel.close()
        _c.forget()
        _out = []
    _done()


## An engine that is newer than the page.
func _test_a_state_not_known_here() -> void:
    await _open(_dto({"state": "sleeping", "message": "The coordinator sleeps."}))
    _check("its sentence, and no button", [_panel.message_label.text, _buttons()], ["The coordinator sleeps.", []])
    _done()


func _test_it_cannot_be_read() -> void:
    _c._again = 0.02
    _c.begin(true)
    _c._again = 0.02
    _panel.open()
    _check("on its way", [_words(_panel.scrolls[_panel.Page.STANDS]), _buttons(), _what()], [["Asking how this village stands."], [], ["GET coordinator"]])
    _answer(502, {})
    _check("it did not come", [_words(_panel.scrolls[_panel.Page.STANDS]), _buttons()], [["This could not be read. Trying again."], []])
    await create_timer(0.1).timeout
    _check("asked again by itself", _what(), ["GET coordinator"])
    _answer(200, [1])
    _check("not what it should be: the same", _c.failed, true)
    await create_timer(0.1).timeout
    _answer(200, _dto({"message": "There it is."}))
    _check("there it is", [_panel.message_label.text, _c.failed], ["There it is.", false])
    _done()


# --- what an admin does ---

func _test_join() -> void:
    await _open(_dto())
    _check("no address: no button", _buttons(), ["Ask to join (off)"])
    _panel.address_field.text = "  world.example.com "
    _panel.address_field.text_changed.emit(_panel.address_field.text)
    _check("an address", _buttons(), ["Ask to join"])
    await _click(_centre(_panel.go_button))
    _check("it is sent", [_what(), _out[0]["body"]], [["POST admin/coordinator/join"], {"address": "world.example.com"}])
    _check("meanwhile nothing can be pressed or written", [_buttons(), _panel.address_field.editable, _foot()],
        [["Ask to join (off)"], false, "One moment. This can take some seconds."])
    _answer(200, _dto({"state": "asking", "code": "K7QM-2XRD", "message": "Waiting."}))
    _check("the code is there", [_panel.code_label.text, _buttons(), _foot(), _out], ["K7QM-2XRD", ["Call it off"], "", []])
    _panel.close()
    _check("the address is not kept", _panel.address_field.text, "")

    await _open(_dto())
    _panel.address_field.text = "b.example.com"
    _panel.address_field.text_changed.emit("b.example.com")
    _panel.address_field.text_submitted.emit("b.example.com")
    _check("Enter does it too", _what(), ["POST admin/coordinator/join"])
    _done()


func _test_every_refusal() -> void:
    var refusals := {
        "address": [422, "the address of a coordinator is like world.example.com"],
        "not_now": [409, "this village has a coordinator already, or is asking one. Leave it first"],
        "leave_first": [409, "this village belongs to world.example.com. Leave it first, or ask it again"],
        "too_early": [409, "the owner has refused this village. You can ask again a day after that"],
        "old_signs": [409, "the road signs of this village still lead to villages at a.example.com. Take them away first, or join a.example.com again"],
        "not_stored": [503, "the server could not store it, so nothing has changed. Try again"],
        "try_again": [503, "This takes longer than usual. Look again in a moment."],
        "no_place": [503, "this engine has no place to keep the key (STATE_DIRECTORY)"],
        "no_address": [503, "this engine does not know the address of its own village (VILLAGE_ADDRESS)"],
        "no_id": [503, "this village has no id"],
        "stopping": [503, "the engine is stopping"],
    }
    await _open(_dto())
    _panel.address_field.text = "b.example.com"
    _panel.address_field.text_changed.emit("b.example.com")
    for code in refusals:
        await _click(_centre(_panel.go_button))
        _answer(refusals[code][0], {"error": refusals[code][1], "code": code, "ask_again_at": "2026-12-31T08:00:00Z"})
        var words: String = refusals[code][1]
        _check("%s: its sentence" % code, _foot(), words.left(1).to_upper() + words.substr(1).trim_suffix(".") + ".")
        _check("%s: in red" % code, _panel.foot_label.get_theme_color("font_color"), _panel.COLOR_RUBRIC)
        _check("%s: what was typed stays, and can be sent again" % code, [_panel.address_field.text, _buttons()], ["b.example.com", ["Ask to join"]])
        _check("%s: the state is read again" % code, _what(), ["GET coordinator"])
        _answer(200, _dto())
        _check("%s: and the sentence stays" % code, _foot() != "", true)
    await _click(_centre(_panel.go_button))
    _check("the next try takes it away", _foot(), "One moment. This can take some seconds.")
    _answer(500, {})
    _check("one without words", _foot(), "That did not work. Try again in a moment.")
    _panel.close()
    _panel.open()
    _check("opened again: it is gone", _foot(), "")
    _done()


func _test_travelers() -> void:
    await _open(_dto({"state": "joined", "linked": true}))
    _panel._end()
    await _ready_now()
    _panel._end()
    _answer(409, {"code": "travelers", "error": "somebody is between two villages. This village can leave when all of its people are home and no guest is here",
        "away": [{"name": "Josiah Thorne", "village": "Beverly"}], "guests": [{"name": "John [b]Ellis[/b]", "village": "Ipswich"}]})
    _check("who it is", _words(_panel.people_rows), ["Josiah Thorne is in Beverly.", "John [b]Ellis[/b] of Ipswich is a guest here."])
    _check("why", _foot().begins_with("Somebody is between two villages."), true)
    _check("on the first page", _panel.page, _panel.Page.STANDS)
    _answer(200, _dto({"state": "joined", "linked": true}))
    await _ready_now()
    _panel._end()
    _panel.back()
    _check("another page and back: it is gone", [_words(_panel.people_rows), _foot()], [[], ""])
    _done()


func _test_no_answer() -> void:
    await _open(_dto({"state": "asking"}))
    await _click(_centre(_panel.end_button))
    _answer(0)
    _check("nobody knows", _foot(), _c.NO_ANSWER)
    _check("so it is read again", _what(), ["GET coordinator"])
    _answer(200, _dto({"message": "Left."}))
    _check("and shown", _panel.message_label.text, "Left.")
    _done()


func _test_ask_again() -> void:
    var dto := _dto({"state": "declined", "ask_again_at": "2026-12-31T08:00:00Z"})
    await _open(dto)
    _check("when", _foot(), "This village can ask again in 14 hours.")
    _panel._go()
    _check("not yet", [_buttons(), _out], [["Ask again (off)", "Leave"], []])
    _clock += 14 * 3600.0
    await _settle()
    _check("the time has come: the button works, and the engine is asked for its words", [_buttons(), _foot(), _what()], [["Ask again", "Leave"], "", ["GET coordinator"]])
    _answer(200, dto)
    await _click(_centre(_panel.go_button))
    _check("asked again", [_what(), _out[0]["body"]], [["POST admin/coordinator/ask-again"], {}])
    _answer(200, _dto({"state": "asking"}))
    _check("it asks", _buttons(), ["Call it off"])
    _done()


func _test_leave() -> void:
    await _open(_dto({"state": "joined", "linked": true}))
    await _click(_centre(_panel.end_button))
    _check("it asks first", [_panel.title_label.text, _panel.back_button.text, _out], ["Leave world.example.com?", "Stay", []])
    _check("what that does", _panel.leave_label.text.contains("has to approve it"), true)
    _check("not the one that lets others in", _panel.leave_label.text.contains("Nobody can do that"), false)
    await _ready_now()
    await _click(_centre(_panel.back_button))
    _check("stay", [_panel.page, _out], [_panel.Page.STANDS, []])
    await _ready_now()
    await _click(_centre(_panel.end_button))
    await _ready_now()
    await _click(_centre(_panel.end_button))
    _check("leave", [_what(), _out[0]["body"], _panel.page], [["POST admin/coordinator/leave"], {}, _panel.Page.STANDS])
    _answer(200, _dto())
    _check("left", _panel.address_field.visible, true)
    _panel.close()
    await _open(_own([]))
    await _click(_centre(_panel.end_button))
    _check("the coordinator's own village", _panel.leave_label.text.contains("Nobody can do that in the game then."), true)
    _c.refresh()
    _answer(200, _dto({"state": "ended"}))
    _check("it ended meanwhile: nothing to leave", _panel.page, _panel.Page.STANDS)
    _done()


func _test_call_it_off() -> void:
    await _open(_dto({"state": "asking", "code": "K7QM-2XRD"}))
    await _click(_centre(_panel.end_button))
    _check("at once", _what(), ["POST admin/coordinator/leave"])
    _done()


func _test_lost() -> void:
    await _open(_dto({"state": "lost"}))
    await _click(_centre(_panel.go_button))
    _check("the same coordinator", [_what(), _out[0]["body"]], [["POST admin/coordinator/join"], {"address": "world.example.com"}])
    _done()


## Part 3 of LLM-1638 tells who is still on the way home.
func _test_leaving() -> void:
    await _open(_dto({"state": "leaving", "message": "This village is leaving.", "leaving": {"until": null,
        "away": [{"name": "Josiah Thorne", "village": "Beverly"}], "guests": []}}))
    _check("who is still away", [_words(_panel.people_rows), _buttons()], [["Josiah Thorne is in Beverly."], []])
    _c.refresh()
    _answer(200, _dto({"state": "leaving", "leaving": {"away": null}}))
    _check("nobody any more", [_words(_panel.people_rows), _foot()], [[], ""])
    _c.refresh()
    _answer(200, _dto({"state": "leaving", "leaving": {"until": "2026-12-30T18:19:30Z", "away": [], "guests": []}}))
    _check("until when", _foot(), "It is done in 20 minutes at the latest.")
    _panel.close()
    await _open(_dto({"state": "joined", "travelers": {"away": [{"name": "Josiah Thorne", "village": "Beverly"}], "guests": [{"name": "John Ellis", "village": "Beverly"}]}}))
    _panel._end()
    _check("who travels, before he confirms", _panel.leave_label.text.begins_with("Josiah Thorne is in Beverly. John Ellis of Beverly is a guest here.\nWhoever travels is called home first."), true)
    _done()


# --- the state ---

func _test_the_frame() -> void:
    await _open(_dto({"state": "asking", "code": "K7QM-2XRD"}))
    _check("nothing is asked by itself", _out, [])
    _c.refresh()
    _c.refresh()
    _c.refresh()
    _check("three frames: one request", _what(), ["GET coordinator"])
    _answer(200, _dto({"state": "asking"}))
    _check("and one more, for the later ones", _what(), ["GET coordinator"])
    _answer(200, _dto({"state": "joined", "linked": true, "message": "Connected."}))
    _check("the open window follows", [_panel.message_label.text, _panel.code_box.visible, _buttons(), _out], ["Connected.", false, ["Leave"], []])
    _done()


func _test_old_answers() -> void:
    await _open(_dto())
    _c.refresh()
    var old: Dictionary = _out.pop_front()
    _c.join("world.example.com")
    _c.leave()
    _check("one order at a time", _what(), ["POST admin/coordinator/join"])
    old["answer"].call(200, JSON.stringify(_dto({"message": "Old."})))
    _check("an answer from before the order does not count", _c.message(), "A sentence.")
    _c.refresh()
    _check("a frame during the order waits", _what(), ["POST admin/coordinator/join"])
    _answer(200, _dto({"state": "asking"}))
    _check("and is not lost", [_c.stands(), _what()], ["asking", ["GET coordinator"]])
    var late: Dictionary = _out.pop_front()
    _c.forget()
    late["answer"].call(200, JSON.stringify(_dto()))
    _check("after the logout nothing counts", [_c.known, _c.admin], [false, false])
    _done()


func _test_seen() -> void:
    var there := [false]
    _panel.on_screen = func() -> bool: return there[0]
    var dto := _dto({"state": "joined", "linked": true, "answer_read": false})
    await _open(dto)
    _check("in a hidden tab: not read", [_c.unread(), _out], [true, []])
    _panel.close()
    _check("closed again: still not", _out, [])
    _panel.open()
    _answer(200, dto)
    there[0] = true
    await _settle()
    _check("on the screen: it stays until he closes the window", [_out, _c.unread()], [[], true])
    _panel.close()
    _check("closed: read", _what(), ["POST admin/coordinator/seen"])
    _answer(200, dto.merged({"answer_read": true}, true))
    _check("and known here", _c.unread(), false)
    for again in ["it failed: it stays new", "the next time it goes out again"]:
        _panel.open()
        _answer(200, dto)
        await _settle()
        _panel.close()
        if again.begins_with("it failed"):
            _answer(503, {})
        _check(again, [_c.unread(), _what()], [true, [] if again.begins_with("it failed") else ["POST admin/coordinator/seen"]])
    var late: Dictionary = _out.pop_front()
    _c.refresh()
    _answer(200, _dto({"state": "ended", "since": "2026-12-30T17:00:00Z", "answer_read": false}))
    late["answer"].call(200, "{}")
    _check("a later answer is not taken for read by it", _c.unread(), true)
    _panel.open()
    _answer(200, dto)
    await _settle()
    _panel.reset()
    _check("a logout sends nothing", _out, [])
    _done()


## For the brown banner of an admin who is in the game.
func _test_answered() -> void:
    var heard: Array = []
    _c.answered.connect(func(message: String): heard.append(message))
    var declined := _dto({"state": "declined", "answer_read": false, "message": "Refused.", "since": "2026-12-30T17:00:00Z"})
    _told(declined)
    _check("at the login: only the mark in the menu", [heard, _c.unread()], [[], true])
    _told(_dto({"state": "asking"}))
    _c.refresh()
    _answer(200, declined)
    _check("while he is there", heard, ["Refused."])
    _c.refresh()
    _answer(200, declined)
    _check("once", heard, ["Refused."])
    _done()


func _test_only_admins() -> void:
    _c.begin(false)
    _c.refresh()
    _panel.open()
    _panel.open_requests()
    _check("nobody else asks or opens it", [_out, _panel.visible], [[], false])
    await _open(_dto())
    _c.refresh()
    _answer(403, {"error": "forbidden"})
    _check("no admin any more: it closes", [_panel.visible, _c.admin, _c.known], [false, false, false])
    _done()


# --- the villages that ask to join ---

func _test_requests_in_the_window() -> void:
    await _open(_dto({"state": "joined"}))
    _check("another village: nothing about them", _panel.asking_rows.visible, false)
    _panel.close()
    await _open(_own([]))
    _check("nobody asks", _words(_panel.asking_rows), ["No village asks to join now."])
    _c.refresh()
    _answer(200, _own([BEVERLY.merged({"known": "revoked"}, true)]))
    _check("one that is not in \"For your attention\" is here", _words(_panel.asking_rows)[0], "Beverly would like to join your coordinator")
    _c.refresh()
    _answer(200, _own([IPSWICH, BEVERLY]))
    _check("two", _words(_panel.asking_rows)[0], "2 villages would like to join your coordinator")
    await _settle()
    await _click(_centre(_panel.asking_rows.get_child(0)))
    _check("a press opens the list", _panel.page, _panel.Page.REQUESTS)
    _panel.back()
    _check("and back", _panel.page, _panel.Page.STANDS)
    _done()


func _test_requests_from_the_list() -> void:
    var back := [0]
    _panel.back_to_attention.connect(func(): back[0] += 1)
    _told(_own([IPSWICH, BEVERLY]))
    _panel.open_requests()
    await _settle()
    _check("the list", [_panel.page, _panel.title_label.text], [_panel.Page.REQUESTS, "2 villages would like to join your coordinator"])
    _check("name, address, time", _words(_panel.request_rows), ["Ipswich", "https://ipswich.example.net", "yesterday", "Beverly", "https://beverly.example.com", "3 hours ago"])
    await _click(_centre(_panel.request_rows.get_child(1)))
    _check("a press opens one", [_panel.page, _panel.title_label.text], [_panel.Page.REQUEST, "Beverly would like to join your coordinator"])
    _panel.back()
    _check("back to the list", _panel.page, _panel.Page.REQUESTS)
    _panel.back()
    _check("and to \"For your attention\"", [_panel.visible, back[0]], [false, 1])
    _out = []
    _c.forget()
    _c.begin(true)
    _panel.open_requests()
    _check("not told yet", _words(_panel.request_rows), ["Asking who would like to join."])
    _answer(200, _dto({"state": "joined", "message": "There is no connection."}))
    _check("no list while there is no connection", _words(_panel.request_rows)[0].ends_with("nobody can say who asks. There is no connection."), true)
    _done()


func _test_the_only_request() -> void:
    var back := [0]
    _panel.back_to_attention.connect(func(): back[0] += 1)
    _c.begin(true)
    _panel.open_requests()
    _answer(200, _own([BEVERLY]))
    _check("it opens when it is told", _panel.page, _panel.Page.REQUEST)
    _panel.back()
    _check("back goes past the list", [_panel.visible, back[0]], [false, 1])
    _panel.open()
    _panel._turn_to(_panel.Page.REQUESTS)
    _panel.show_request("K7QM-2XRD")
    _panel.back()
    _check("but not when he came from it", _panel.page, _panel.Page.REQUESTS)
    _done()


## What was known at the login is old when the window opens.
func _test_the_only_request_is_another_one_now() -> void:
    _told(_own([BEVERLY]))
    _panel.open_requests()
    _check("at once", _panel.title_label.text, "Beverly would like to join your coordinator")
    _answer(200, _own([IPSWICH]))
    _check("the one that asks now", [_panel.page, _panel.title_label.text, _foot()], [_panel.Page.REQUEST, "Ipswich would like to join your coordinator", ""])
    _panel.close()
    _panel.open_requests()
    _answer(200, _own([IPSWICH, BEVERLY]))
    _check("one that still asks stays", _panel.title_label.text, "Ipswich would like to join your coordinator")
    _panel.close()
    _told(_own([BEVERLY]))
    _panel.open_requests()
    _c._again = 0.02
    _answer(502)
    _check("a read that failed says nothing about it", _panel.title_label.text, "Beverly would like to join your coordinator")
    await create_timer(0.1).timeout
    _answer(200, _own([]))
    _check("nobody", [_panel.page, _words(_panel.request_rows)], [_panel.Page.REQUESTS, ["No village asks to join now."]])
    _done()


func _open_request(request: Dictionary, others := []) -> void:
    _told(_own([request] + others))
    _panel.open_requests()
    _panel.show_request(request["code"])
    _out = []
    _c._asking = false
    await _ready_now()


func _test_a_request() -> void:
    await _open_request(BEVERLY)
    _check("all of it", _words(_panel.one_rows), ["Village", "Beverly", "Address", "https://beverly.example.com",
        "Waiting since", "30 December, 9:02 am (3 hours ago)", _panel.COMPARE, "K7QM-2XRD", _panel.HOW_TO_COMPARE])
    _check("the buttons", [_buttons(), _panel.back_button.text], [["Approve", "Refuse"], "Back"])
    _panel.close()
    _check("the cross decides nothing", _out, [])
    var long := "https://" + "a".repeat(200) + ".example.com"
    await _open_request(BEVERLY.merged({"address": long}, true))
    _check("a long address: whole", _words(_panel.one_rows)[3], long)
    _done()


func _test_same_key() -> void:
    await _open_request(BEVERLY.merged({"known": "same_key", "warning": "You need not compare the code."}, true))
    _check("no box with the code", [_panel.one_rows.find_children("Code", "", true, false), _words(_panel.one_rows).has("K7QM-2XRD")], [[], false])
    _check("the warning", _words(_panel.one_rows).back(), "You need not compare the code.")
    await _click(_centre(_panel.go_button))
    _check("known goes back", _out[0]["body"], {"code": "K7QM-2XRD", "approve": true, "known": "same_key"})
    _done()


func _test_warnings() -> void:
    for known in ["member", "back", "revoked", "a_new_word"]:
        await _open_request(BEVERLY.merged({"known": known, "warning": "About Beverly: %s." % known}, true))
        _check("%s: as it is, and the code" % known, [_words(_panel.one_rows)[6], _words(_panel.one_rows)[8]], ["About Beverly: %s." % known, "K7QM-2XRD"])
        await _click(_centre(_panel.end_button))
        _check("%s: goes back" % known, _out[0]["body"], {"code": "K7QM-2XRD", "approve": false, "known": known})
        _panel.close()
        _c.forget()
        _out = []
    _done()


func _test_approve_and_refuse() -> void:
    await _open_request(BEVERLY, [IPSWICH])
    await _click(_centre(_panel.go_button))
    _check("approve", [_what(), _out[0]["body"]], [["POST admin/coordinator/decide"], {"code": "K7QM-2XRD", "approve": true, "known": ""}])
    _check("meanwhile", [_buttons(), _foot()], [["Approve (off)", "Refuse (off)"], "One moment. This can take some seconds."])
    _panel._go()
    _panel._end()
    _check("nothing goes out twice", _out.size(), 1)
    _answer(200, _own([IPSWICH]))
    _check("said, over the others", [_panel.page, _foot(), _words(_panel.request_rows)[0]], [_panel.Page.REQUESTS, "Beverly is approved. It connects by itself in a moment.", "Ipswich"])
    await _settle()
    await _click(_centre(_panel.request_rows.get_child(0)))
    await _ready_now()
    await _click(_centre(_panel.end_button))
    _answer(200, _own([]))
    _check("refused, and nobody is left", [_foot(), _words(_panel.request_rows), _panel.title_label.text], ["Ipswich is refused. It can ask again in a day.", ["No village asks to join now."], "Your coordinator"])
    _panel.back()
    _check("back to where he came from", _panel.visible, false)
    _done()


func _test_he_goes_on_while_it_is_decided() -> void:
    for code in [200, 409]:
        await _open_request(BEVERLY, [IPSWICH])
        _panel._go()
        _panel.back()
        _panel.show_request("B4TN-90HS")
        _answer(code, _own([IPSWICH]) if code == 200 else {"code": "refused", "error": "about Beverly"})
        _check("%d: what is for the banner" % code, [_panel.shows_problem(), _c.whole_problem()], [false, "" if code == 200 else "Beverly: About Beverly."])
        _check("%d: the other village stays open, and reads nothing about Beverly" % code, [_panel.page, _panel.title_label.text, _foot(), _buttons()],
            [_panel.Page.REQUEST, "Ipswich would like to join your coordinator", "", ["Approve", "Refuse"]])
        _panel.close()
        _out = []
    await _open_request(BEVERLY, [IPSWICH])
    _panel._go()
    _panel.back()
    _answer(200, _own([IPSWICH]))
    _check("on the list he reads it", _foot(), "Beverly is approved. It connects by itself in a moment.")
    _panel.show_request("B4TN-90HS")
    await _ready_now()
    _panel._go()
    var told: Array = []
    _c.refused.connect(func(): told.append([_panel.shows_problem(), _c.whole_problem()]))
    _panel.close()
    _panel.open()
    _answer(409, {"code": "refused", "error": "No"})
    _check("not on the page about this village itself", [told, _foot()], [[[false, "Ipswich: No."]], ""])
    _panel._turn_to(_panel.Page.REQUESTS)
    _c.decide("Ipswich", "B4TN-90HS", true, "")
    _out.pop_back()["answer"].call(409, JSON.stringify({"code": "refused", "error": "No"}))
    _check("on the list, with the name", [told.size(), _foot()], [2, "Ipswich: No."])
    _panel.close()
    _done()


func _test_a_refused_decision() -> void:
    var refusals := {
        "refused": [409, "The coordinator says: this village was refused already. It can ask again with another key"],
        "not_own": [409, "this village decides about no requests now: it is not the coordinator's own, or there is no connection to the coordinator"],
        "no_answer": [503, "the coordinator has not answered. Look at the list again before you decide once more"],
        "try_again": [503, "This takes longer than usual. Look again in a moment."],
        "code": [422, "a code is like K7QM-2XRD"],
        "approve": [422, "approve must be true or false"],
        "known": [422, "known must be that of the request in the list"],
    }
    await _open_request(BEVERLY)
    for code in refusals:
        await _click(_centre(_panel.go_button))
        _answer(refusals[code][0], {"error": refusals[code][1], "code": code})
        _check("%s: its sentence, on the same page" % code, [_panel.page, _foot().to_lower()], [_panel.Page.REQUEST, refusals[code][1].trim_suffix(".").to_lower() + "."])
        _check("%s: the list is read again" % code, _what(), ["GET coordinator"])
        _answer(200, _own([BEVERLY]))
        _check("%s: once more is possible" % code, _buttons(), ["Approve", "Refuse"])
    await _click(_centre(_panel.go_button))
    _answer(503, {"error": "the coordinator has not answered", "code": "no_answer"})
    _answer(200, _own([]))
    _check("it was done after all: no buttons", [_buttons(), _foot()], [[], "The coordinator has not answered."])
    _done()


func _test_answered_by_somebody_else() -> void:
    await _open_request(BEVERLY)
    _c.refresh()
    _answer(200, _own([IPSWICH]))
    _check("it stays to be read, without buttons", [_panel.title_label.text, _buttons(), _foot()],
        ["Beverly would like to join your coordinator", [], "This request is not there any more. It was answered, or called off."])
    _done()


func _test_a_request_changes_while_it_is_read() -> void:
    await _open_request(BEVERLY)
    _c.refresh()
    _answer(200, _own([BEVERLY.merged({"known": "revoked", "warning": "You have ended the connection of Beverly before."}, true)]))
    _check("the warning, and no quick press", [_words(_panel.one_rows).has("You have ended the connection of Beverly before."), _buttons(), _foot()],
        [true, ["Approve (off)", "Refuse (off)"], "This request has just changed. Please read it again."])
    _panel._go()
    _check("nothing goes out", _out, [])
    await _ready_now()
    _check("after a moment they work", _buttons(), ["Approve", "Refuse"])
    await _click(_centre(_panel.go_button))
    _check("with what he has read", _out[0]["body"]["known"], "revoked")
    _done()


## Two quick presses on "Leave", or on a village in the list.
func _test_a_second_press() -> void:
    await _open(_dto({"state": "joined"}))
    _panel._end()
    _panel._end()
    _check("the question is not answered by it", [_panel.page, _out], [_panel.Page.LEAVE, []])
    await create_timer(_panel.HOLD_PAGE + 0.1).timeout
    _panel._end()
    _check("then it works", _what(), ["POST admin/coordinator/leave"])
    _done()


func _test_strangers_names() -> void:
    var name := "[b]Glou%scester[/b] %d {0} Приве́т"
    var stranger := BEVERLY.merged({"name": name, "address": "https://[url]x[/url].example.com", "known": "back", "warning": name + " was here."}, true)
    await _open_request(stranger, [IPSWICH])
    _check("as it is, not as markup", [_panel.title_label.text, _words(_panel.one_rows)[1], _words(_panel.one_rows)[3], _words(_panel.one_rows)[6]],
        [name + " would like to join your coordinator", name, "https://[url]x[/url].example.com", name + " was here."])
    _panel.back()
    _check("in the list", _words(_panel.request_rows).slice(0, 2), [name, "https://[url]x[/url].example.com"])
    await _ready_now()
    _panel.show_request("K7QM-2XRD")
    await _ready_now()
    _panel._go()
    _answer(200, _own([]))
    _check("when it is approved", _foot(), name + " is approved. It connects by itself in a moment.")
    _check("no label with markup anywhere", _panel.find_children("*", "RichTextLabel", true, false), [])
    _done()


func _test_plain() -> void:
    _check("line breaks and turned text", _panel.plain("Bev\ner\u202Ely\u200B \u2066x\u061C", 40), "Bev er ly   x")
    _check("not endless", _panel.plain("a".repeat(60), 40), "a".repeat(39) + "…")
    _check("letters of other languages stay", _panel.plain("Приве́т Ελλάδα 村", 40), "Приве́т Ελλάδα 村")
    _done()


# --- the window ---

func _test_back_and_escape() -> void:
    await _open_request(BEVERLY, [IPSWICH])
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    var pages: Array = []
    for i in 2:
        for down in [true, false]:
            key.pressed = down
            root.push_input(key)
        pages.append([_panel.visible, _panel.page])
    _check("one page back each time, then away", pages, [[true, _panel.Page.REQUESTS], [false, _panel.Page.REQUESTS]])
    _panel.open()
    await _settle()
    await _click(Vector2(20, 600))
    _check("a press beside it closes it", _panel.visible, false)
    _panel.open()
    await _settle()
    await _click(_centre(_panel.close_button))
    _check("and the cross", _panel.visible, false)
    _done()


func _test_keyboard() -> void:
    var talk := LineEdit.new()
    root.add_child(talk)
    talk.grab_focus()
    await _open(_dto())
    _check("the talk box has no keyboard", talk.has_focus(), false)
    _panel.address_field.grab_focus()
    _c.refresh()
    _answer(200, _dto({"message": "Another sentence."}))
    _check("news do not take the field away", [_panel.address_field.has_focus(), _panel.message_label.text], [true, "Another sentence."])
    _panel.close()
    _check("closed: the talk box has it again", talk.has_focus(), true)
    talk.free()
    _done()


func _test_sizes() -> void:
    var name := "Beverly by the Sea and all the Villages of Cape Ann"
    var long := BEVERLY.merged({"name": name, "address": "https://a-very-long-name-of-a-server.villages-of-cape-ann.example.com", "known": "same",
        "warning": name + " has the key from before the coordinator's database was restored, so you need not compare the code. Have you ended its connection or given it a new key since that backup?"}, true)
    for screen in [[Vector2i(1280, 720), false, false], [Vector2i(1280, 800), true, false], [Vector2i(720, 1152), true, true], [Vector2i(720, 1560), true, true]]:
        _screen(screen[0], screen[1], screen[2])
        _panel.free()
        _c.free()
        _build()
        var view := Rect2(0, _guard.top_bar_height(), screen[0].x, screen[0].y - _guard.top_bar_height())
        var finger := 80.0 if screen[2] else 44.0
        await _open(_dto(STATES["none"][0]))
        await _settle(8)
        _check("%s, the address: on the screen" % screen[0], view.encloses(_panel.sheet.get_global_rect()), true)
        if screen[1]:
            _check("%s, the address: over the phone's keyboard" % screen[0], _panel.go_button.get_global_rect().end.y <= screen[0].y * 0.61, true)
        _check("%s, the address: a finger high" % screen[0], _panel.address_field.size.y >= finger, true)
        _panel.close()
        await _open_request(long, range(20).map(func(i): return long.merged({"code": "C%d" % i}, true)))
        await _settle(8)
        _check("%s, a request: on the screen" % screen[0], view.encloses(_panel.sheet.get_global_rect()), true)
        for button in [_panel.go_button, _panel.end_button, _panel.back_button, _panel.close_button]:
            _check("%s: a finger's button, in the window" % screen[0],
                [_panel.sheet.get_global_rect().encloses(button.get_global_rect()), button.size.y >= finger and button.size.x >= finger], [true, true])
        _panel.back()
        await _settle(8)
        _check("%s, the list: on the screen, and it scrolls" % screen[0],
            [view.encloses(_panel.sheet.get_global_rect()), _panel.request_rows.size.y > _panel.scrolls[_panel.Page.REQUESTS].size.y], [true, true])
        _panel.close()
        await _open(_own([]))
        await _settle(8)
        _check("%s: no room is kept for a keyboard now" % screen[0], absf(_centre(_panel.sheet).y - view.get_center().y) < 2.0, true)
    _done()


func _test_words_for_time() -> void:
    for pair in [[-5.0, "a minute"], [59.0, "a minute"], [61.0, "2 minutes"], [3000.0, "50 minutes"], [3600.0, "an hour"], [3601.0, "2 hours"], [86400.0, "24 hours"]]:
        _check("%d seconds" % pair[0], _panel.how_long(pair[0]), pair[1])
    for pair in [["2026-12-30T17:30:00Z", "30 December, 12:30 pm (30 minutes ago)"], ["2026-12-30T05:05:00Z", "30 December, 12:05 am (12 hours ago)"], ["", ""], ["soon", ""]]:
        _check("'%s'" % pair[0], _panel._at_and_ago(pair[0]), pair[1])
    _done()


## main.gd's own wiring, without a login.
func _test_main() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.camera = load("res://scripts/camera.gd").new()
    main.editor = load("res://scripts/editor.gd").new()
    var layer := CanvasLayer.new()
    main.top_bar = load("res://scripts/top_bar.gd").new()
    layer.add_child(main.top_bar)
    root.add_child(layer)
    main.talk_panel_layer = load("res://scripts/talk_panel.gd").new()
    main.world = load("res://scripts/world.gd").new()
    main.world.village_edge = load("res://scripts/village_edge.gd").new()
    main.world.seen_ground = load("res://scripts/seen_ground.gd").new()
    var holder := Node.new()
    root.add_child(holder)
    main._build_attention()
    main._build_coordinator()
    main.attention.send = func(_m, _r, _b, _answer): pass
    main.coordinator.send = func(method: int, route: String, _b, answer: Callable):
        _out.append({"get": method == HTTPClient.METHOD_GET, "route": route, "answer": answer})
    for part in [main.attention, main.attention_panel_layer, main.coordinator, main.coordinator_panel_layer]:
        main.remove_child(part)
        holder.add_child(part)
    var menu: Control = main.top_bar.menu
    var window: CanvasLayer = main.coordinator_panel_layer
    main.coordinator.begin(false)
    _check("a player has no such row", menu.coordinator_row.visible, false)
    _guard._touch_text = true
    main.coordinator.begin(true)
    _check("an admin has it, on a phone too", [menu.coordinator_row.visible, menu.coordinator_news.text, _what()], [true, "", ["GET coordinator"]])
    _guard._touch_text = false
    _answer(200, _own([BEVERLY], {"answer_read": false}))
    _check("the coordinator has answered: a mark", menu.coordinator_news.text, "new")
    menu.toggle()
    menu.coordinator_row.pressed.emit()
    _check("the row opens it", [window.visible, menu.visible, main.camera.modal_open, main.editor.popup_open], [true, false, true, true])
    _check("it is on the screen", main._window_on_screen("coordinator"), true)
    _check("nothing else opens over it", [main._story_must_wait(), main._window_on_screen("attention")], [true, false])
    window.close()
    _check("closed: the village has the presses again", [main.camera.modal_open, main.editor.popup_open], [false, false])
    main.talk_panel_layer.attention_told.emit("pc", {"run": "a", "rev": 1, "lines": [{"kind": "join_requests", "title": "Beverly would like to join your coordinator",
        "text": "It waits for your answer.", "at": NOW, "waits": true, "new": ["K7QM-2XRD"], "opens": {"what": "join_requests"}}]})
    main._open_attention()
    main.attention_panel_layer.requests_pressed.emit()
    _check("the line opens the request", [main.attention_panel_layer.visible, window.visible, window.page, main.editor.popup_open], [false, true, window.Page.REQUEST, true])
    window.back()
    _check("and back to the list", [main.attention_panel_layer.visible, window.visible, main.camera.modal_open], [true, false, true])
    main.attention_panel_layer.close()
    main._set_modal_blocker("candle_prompt", true)
    menu.coordinator_pressed.emit()
    _check("it does not open under another window", window.visible, false)
    main._set_modal_blocker("candle_prompt", false)
    menu.coordinator_pressed.emit()
    main._show_login_screen("")
    _check("logout: nothing stays", [window.visible, main.coordinator.known, menu.coordinator_row.visible], [false, false, false])

    var events: Node = load("res://scripts/event_client.gd").new()
    var frames := [0]
    events.coordinator_changed.connect(func(): frames[0] += 1)
    events._handle_message(JSON.stringify({"type": "coordinator_changed"}))
    _check("the frame", frames[0], 1)
    events.free()
    holder.free()
    layer.free()
    main.talk_panel_layer.free()
    main.camera.free()
    main.world.village_edge.free()
    main.world.seen_ground.free()
    main.world.free()
    main.editor.free()
    main.free()
    _done()
