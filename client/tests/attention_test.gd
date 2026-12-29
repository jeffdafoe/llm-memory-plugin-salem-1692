extends SceneTree

## Headless harness for the state of "For your attention" and the letters (LLM-1642,
## client/scripts/attention.gd) against a pretend server: which object counts (run and
## rev), what is new, what is sent as seen and read and when again, a sleeping player,
## the letters that are older than the list, Keep and its refusals, and logout. And
## the ways in: /pc/me through the talk panel, and the frame.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/attention_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_which_object_counts",
    "_test_new_and_waiting",
    "_test_seen_is_sent_once",
    "_test_a_failed_seen_is_sent_again",
    "_test_what_came_later_stays_new",
    "_test_asleep_nothing_is_sent",
    "_test_letters_follow_the_list",
    "_test_old_letters_are_dropped",
    "_test_the_engine_starts_again",
    "_test_late_answers_of_the_last_run",
    "_test_letters_that_fail",
    "_test_read",
    "_test_keep",
    "_test_keep_refused",
    "_test_forget",
    "_test_answers_for_the_last_player",
    "_test_bad_objects",
    "_test_from_pc_me",
    "_test_from_the_frame",
]

const REQUEST := {"kind": "join_requests", "title": "Beverly would like to join your coordinator", "text": "It waits.",
    "at": "2026-12-30T14:02:11Z", "waits": true, "new": ["K7QM-2XRD"], "opens": {"what": "join_requests"}}
const MAIL := {"kind": "letters", "title": "You have 2 new letters", "text": "The newest: a ruling",
    "at": "2026-12-29T19:10:00Z", "waits": true, "new": ["l2", "l1"], "opens": {"what": "letters"}}

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _a: Node = null
## What went out and has no answer yet: {route, body, answer}.
var _out: Array = []
var _changes := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    var listed := {}
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    for t in TESTS:
        _current = t
        _out = []
        _a = load("res://scripts/attention.gd").new()
        _a.send = func(_method: int, route: String, body: String, answer: Callable) -> void:
            _out.append({"route": route.trim_prefix("/api/village/pc/"), "body": JSON.parse_string(body) if body != "" else null, "answer": answer})
        root.add_child(_a)
        _changes = 0
        _a.changed.connect(func(): _changes += 1)
        await call(t)
        _a.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[attention_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## Numbers as JSON gives them.
func _list(rev: int, lines: Array, run := "a") -> Dictionary:
    return JSON.parse_string(JSON.stringify({"run": run, "rev": rev, "lines": lines}))


func _with(line: Dictionary, changes: Dictionary) -> Dictionary:
    var out := line.duplicate(true)
    out.merge(changes, true)
    return out


func _letter(id: String, read := false, kept := false) -> Dictionary:
    return {"id": id, "kind": "ruling", "title": "Letter " + id, "body": "Words.", "at": "2026-12-29T19:10:00Z", "read": read, "kept": kept}


func _letters(rev: int, letters: Array, run := "a") -> Dictionary:
    return {"run": run, "rev": rev, "letters": letters}


func _routes() -> Array:
    return _out.map(func(o: Dictionary) -> String: return o["route"])


## Answer the oldest request of this route.
func _answer(route: String, code: int, body = {}) -> void:
    for i in _out.size():
        if _out[i]["route"] == route:
            var o: Dictionary = _out.pop_at(i)
            o["answer"].call(code, JSON.stringify(body))
            return
    _check("a request to %s is out" % route, _routes(), [route])


func _titles() -> Array:
    return _a.lines.map(func(line: Dictionary) -> String: return line["title"])


func _test_which_object_counts() -> void:
    _check("nothing told: no list", [_a.known, _a.waiting()], [false, 0])
    _a.told("pc", _list(17, [MAIL]))
    _check("told", [_a.known, _titles()], [true, [MAIL["title"]]])
    _a.told("pc", _list(16, [REQUEST, MAIL]))
    _check("a lower rev is old news", _titles(), [MAIL["title"]])
    _a.told("pc", _list(17, [REQUEST]))
    _check("an equal one is taken", _titles(), [REQUEST["title"]])
    _a.told("pc", _list(3, [MAIL], "b"))
    _check("another run is taken with any rev", _titles(), [MAIL["title"]])
    _a.told("pc", _list(99, [REQUEST], "a"))
    _check("a late answer of the run that is over is not", _titles(), [MAIL["title"]])
    _a.told("pc", _list(4, [], "b"))
    _check("an empty list is a list", [_a.known, _titles()], [true, []])
    var before := _changes
    _a.told("pc", _list(9, [], "b"))
    _check("a higher rev with the same lines changes nothing", _changes, before)
    _a.told("pc", {})
    _check("no list any more", _a.known, false)
    _done()


func _test_new_and_waiting() -> void:
    _a.told("pc", _list(1, [REQUEST, _with(REQUEST, {"new": ["X"]}), _with(MAIL, {"waits": false, "new": []})]))
    _check("what waits is counted", _a.waiting(), 2)
    _check("one icon for each kind that is new", _a.new_kinds(), ["join_requests"])
    _a.told("pc", _list(2, [REQUEST, MAIL]))
    _check("in the order of the list", _a.new_kinds(), ["join_requests", "letters"])
    _done()


func _test_seen_is_sent_once() -> void:
    _a.told("pc", _list(1, [REQUEST, MAIL]))
    _a.list_shown()
    _check("the ids go out", [_routes(), _out[0]["body"]],
        [["attention/seen"], {"seen": {"join_requests": ["K7QM-2XRD"], "letters": ["l2", "l1"]}}])
    _check("the icons stop at once", _a.new_kinds(), [])
    _check("the lines stay", _a.waiting(), 2)
    _a.list_shown()
    _a.told("pc", _list(1, [REQUEST, MAIL]))
    _check("not twice", _routes(), ["attention/seen"])
    _answer("attention/seen", 200, {"attention": _list(2, [_with(REQUEST, {"new": []}), _with(MAIL, {"new": []})])})
    _a.told("pc", _list(1, [REQUEST, MAIL]))
    _check("an old answer of /pc/me brings no icon back", [_a.new_kinds(), _out], [[], []])
    # The same code in a new request is new again only when the engine says so.
    _a.told("pc", _list(3, [REQUEST]))
    _check("new again", _a.new_kinds(), ["join_requests"])
    _done()


func _test_a_failed_seen_is_sent_again() -> void:
    _a.told("pc", _list(1, [REQUEST]))
    _a.list_shown()
    for code in [0, 500, 429]:
        _answer("attention/seen", code)
        _check("%d: not at once" % code, _out, [])
        _check("%d: no icon all the same" % code, _a.new_kinds(), [])
        _a.told("pc", _list(1, [REQUEST]))
        _check("%d: with the next list" % code, [_routes(), _out[0]["body"]], [["attention/seen"], {"seen": {"join_requests": ["K7QM-2XRD"]}}])
    _answer("attention/seen", 404, {"error": "no character"})
    _a.told("pc", _list(1, [REQUEST]))
    _check("refused for good: not again, and no icon", [_out, _a.new_kinds()], [[], []])
    _a.told("pc", _list(2, [_with(REQUEST, {"new": ["K7QM-2XRD", "NEW1"]})]))
    _a.list_shown()
    _check("the next one goes without it", _out[0]["body"], {"seen": {"join_requests": ["NEW1"]}})
    _done()


func _test_what_came_later_stays_new() -> void:
    _a.told("pc", _list(1, [REQUEST]))
    _a.list_shown()
    _a.frame(_list(2, [_with(REQUEST, {"new": ["NEW1", "K7QM-2XRD"]})]))
    _check("a request that came after the press", _a.new_in(_a.lines[0]), ["NEW1"])
    _a.list_shown()
    _check("waits for the answer to the first", _routes(), ["attention/seen"])
    _answer("attention/seen", 200, {"attention": _list(3, [_with(REQUEST, {"new": ["NEW1"]})])})
    _check("and then goes alone, at once", _out.map(func(o): return o["body"]), [{"seen": {"join_requests": ["NEW1"]}}])
    _done()


## Any POST of the player wakes his character.
func _test_asleep_nothing_is_sent() -> void:
    var asleep := [true]
    _a.asleep = func() -> bool: return asleep[0]
    _a.told("pc", _list(1, [MAIL]))
    _a.list_shown()
    _a.open_letters()
    _answer("letters", 200, _letters(1, [_letter("l1")]))
    _a.read_letter("l1")
    _a.keep_letter("l1", true)
    _check("nothing goes out", _out, [])
    _check("it looks seen and read", [_a.new_kinds(), _a.letters[0]["read"], _a.can_keep()], [[], true, false])
    asleep[0] = false
    _a.told("pc", _list(1, [MAIL]))
    _check("awake: it goes out", [_routes(), _out[1]["body"]], [["attention/seen", "letters/read"], {"ids": ["l1"]}])
    _done()


func _test_letters_follow_the_list() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _check("not asked for before they are opened", _out, [])
    _a.open_letters()
    _check("asked for", [_routes(), _a.letters_known], [["letters"], false])
    _answer("letters", 200, _letters(5, [_letter("l2"), _letter("l1")]))
    _check("there", [_a.letters_known, _a.letters.size(), _out], [true, 2, []])
    _a.frame(_list(6, [_with(MAIL, {"new": ["l3", "l2", "l1"]})]))
    _check("a higher rev: again", _routes(), ["letters"])
    _a.frame(_list(7, [MAIL]))
    _check("one at a time", _routes(), ["letters"])
    _answer("letters", 200, _letters(7, [_letter("l3"), _letter("l2"), _letter("l1")]))
    _check("three", [_a.letters.size(), _out], [3, []])
    _a.letters_shown()
    _check("the letters on the screen are seen", _out[0]["body"], {"seen": {"letters": ["l2", "l1"]}})
    _out = []
    _a.close_letters()
    _a.frame(_list(8, [MAIL]))
    _check("closed: not asked for", _out, [])
    _a.open_letters()
    _check("opened again: older than the list, so asked for", _routes(), ["letters"])
    _done()


## The letters come from a copy of the village that can be a moment older.
func _test_old_letters_are_dropped() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l1")]))
    _a.read_letter("l1")
    _answer("letters/read", 200, {"attention": _list(6, [_with(MAIL, {"new": []})])})
    _answer("letters", 200, _letters(5, [_letter("l1")]))
    _check("an older answer does not make it unread", _a.letters[0]["read"], true)
    _check("not again at once", _out, [])
    await create_timer(0.7).timeout
    _check("again a little later", _routes(), ["letters"])
    _answer("letters", 200, _letters(6, [_letter("l1", true)]))
    await create_timer(1.2).timeout
    _check("then it is content", _out, [])
    _done()


func _test_the_engine_starts_again() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l1")]))
    _a.frame(_list(6, [MAIL]))
    _a.list_shown()
    _a.told("pc", _list(1, [MAIL], "b"))
    _answer("letters", 200, _letters(6, []))
    _check("letters of the run that is over are dropped", _a.letters.size(), 1)
    _answer("attention/seen", 0)
    _a.told("pc", _list(1, [MAIL], "b"))
    _check("what was shown is told to the new one", _routes().has("attention/seen"), true)
    await create_timer(0.7).timeout
    _answer("letters", 200, _letters(1, [_letter("l1"), _letter("l0")], "b"))
    _check("and its letters count", [_a.letters.size(), _routes().has("letters")], [2, false])
    _done()


## An answer of the run that is over comes after the new run's list.
func _test_late_answers_of_the_last_run() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _a.list_shown()
    _a.frame(_list(1, [MAIL], "b"))
    _answer("letters", 200, _letters(5, [_letter("old")]))
    _check("its letters never count, not as the first ones either", [_a.letters_known, _a.letters], [false, []])
    _answer("attention/seen", 200, {"attention": _list(6, [_with(MAIL, {"new": []})])})
    _a.frame(_list(1, [MAIL], "b"))
    _check("the new run may not know what was seen: told again", _routes().has("attention/seen"), true)
    await create_timer(0.7).timeout
    _answer("letters", 200, _letters(1, [_letter("l1")], "b"))
    _a.read_letter("l1")
    _a.keep_letter("l1", true)
    _a.frame(_list(1, [MAIL], "c"))
    _answer("letters/keep", 200, {"attention": _list(2, [MAIL], "b")})
    _answer("letters/read", 200, {"attention": _list(2, [MAIL], "b")})
    _check("not kept, and he can try again", [_a.letter("l1")["kept"], _a.can_keep()], [false, true])
    _a.frame(_list(1, [MAIL], "c"))
    _check("read is told again", _routes().has("letters/read"), true)
    _done()


func _test_letters_that_fail() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _answer("letters", 0)
    _check("it says so", [_a.letters_failed, _a.letters_known], [true, false])
    await create_timer(0.7).timeout
    _check("and tries again", _routes(), ["letters"])
    _answer("letters", 200, _letters(5, [_letter("l1")]))
    _check("they come", [_a.letters_failed, _a.letters_known], [false, true])
    _a.frame(_list(6, [MAIL]))
    _answer("letters", 502)
    _check("those that are there stay", [_a.letters_failed, _a.letters.size()], [false, 1])
    _a.close_letters()
    await create_timer(0.7).timeout
    _check("closed: no more tries", _out, [])
    _done()


func _test_read() -> void:
    _a.told("pc", _list(5, [_with(MAIL, {"new": []})]))
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l2"), _letter("l1", true)]))
    _a.read_letter("l1")
    _a.read_letter("nobody")
    _check("one that was read is not sent", _out, [])
    _a.read_letter("l2")
    _check("the other is", [_routes(), _out[0]["body"], _a.letter("l2")["read"]], [["letters/read"], {"ids": ["l2"]}, true])
    _answer("letters/read", 503)
    _a.frame(_list(6, [_with(MAIL, {"new": []})]))
    _check("it failed: again with the next list", _routes(), ["letters", "letters/read"])
    _answer("letters", 200, _letters(6, [_letter("l2")]))
    _check("the engine does not know it yet: read all the same", _a.letter("l2")["read"], true)
    _done()


func _test_keep() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l2"), _letter("l1")]))
    _a.keep_letter("l1", true)
    _check("asked", [_routes(), _out[0]["body"], _a.can_keep()], [["letters/keep"], {"id": "l1", "keep": true}, false])
    _a.keep_letter("l2", true)
    _check("one at a time", _routes(), ["letters/keep"])
    _check("not kept before the engine says so", _a.letter("l1")["kept"], false)
    _answer("letters/keep", 200, {"attention": _list(6, [MAIL])})
    _check("kept", [_a.letter("l1")["kept"], _a.can_keep()], [true, true])
    _answer("letters", 200, _letters(6, [_letter("l2"), _letter("l1", false, true)]))
    _a.keep_letter("l1", false)
    _answer("letters/keep", 200, {"attention": _list(7, [MAIL])})
    _check("let go", _a.letter("l1")["kept"], false)
    _done()


func _test_keep_refused() -> void:
    var told: Array = []
    _a.keep_refused.connect(func(id: String, sentence: String): told.append([id, sentence]))
    _a.told("pc", _list(5, [MAIL]))
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l2"), _letter("l1")]))
    _a.keep_letter("l1", true)
    _answer("letters/keep", 409, {"error": "you can keep 50 letters; let another one go first", "code": "full"})
    _check("full: the engine's sentence", told, [["l1", "You can keep 50 letters; let another one go first."]])
    _a.keep_letter("l1", true)
    _answer("letters/keep", 0)
    _check("no answer: ours", told[1], ["l1", _a.NOT_KEPT])
    _check("not kept, and he can try again", [_a.letter("l1")["kept"], _a.can_keep()], [false, true])
    _a.keep_letter("l1", true)
    _answer("letters/keep", 404, {"error": "that letter is no longer there", "code": "gone"})
    _check("gone: the letters are read again, no sentence", [_routes(), told.size()], [["letters"], 2])
    _answer("letters", 200, _letters(5, [_letter("l2")]))
    _check("and it is gone", _a.letter("l1"), {})
    _done()


func _test_forget() -> void:
    _a.told("pc", _list(5, [REQUEST, MAIL]))
    _a.list_shown()
    _a.open_letters()
    _answer("letters", 200, _letters(5, [_letter("l1")]))
    _a.told("other", _list(5, [MAIL]))
    _check("another character: his list, his letters, nothing seen", [_titles(), _a.letters, _a.letters_known, _a.new_kinds()],
        [[MAIL["title"]], [], false, ["letters"]])
    _a.told("", {})
    _check("no character", [_a.known, _a.lines, _a.new_kinds()], [false, [], []])
    _a.frame(_list(9, [MAIL]))
    _check("a frame for nobody", _a.known, false)
    _done()


func _test_answers_for_the_last_player() -> void:
    _a.told("pc", _list(5, [MAIL]))
    _a.list_shown()
    _a.open_letters()
    _a.told("other", _list(5, []))
    _answer("attention/seen", 200, {"attention": _list(9, [REQUEST])})
    _answer("letters", 200, _letters(9, [_letter("l1")]))
    _check("answers for the last player are dropped", [_titles(), _a.letters], [[], []])
    _a.told("other", _list(6, [MAIL]))
    _a.open_letters()
    _check("and hold nothing back", _routes(), ["letters"])
    _done()


func _test_bad_objects() -> void:
    for bad in [{"run": "a"}, {"run": "", "rev": 1, "lines": []}, {"run": "a", "rev": 1, "lines": "x"}, {"lines": []}]:
        _a.told("pc", bad)
        _check("not a list: %s" % bad, _a.known, false)
    _a.told("pc", {"run": "a", "rev": 1.0, "lines": [3, null, {}, {"kind": "x", "new": null, "waits": true}]})
    _check("lines that are none are left out, bare ones do no harm", [_a.lines.size(), _a.waiting(), _a.new_kinds()], [2, 1, []])
    _a.list_shown()
    _check("nothing to tell", _out, [])
    _done()


func _test_from_pc_me() -> void:
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    root.add_child(talk)
    talk.refresh_timer.stop()
    talk.http_me.cancel_request()
    talk.attention_told.connect(_a.told)
    talk._apply_pc_state({"exists": true, "actor_id": "pc", "attention": _list(5, [MAIL])})
    _check("the list comes from /pc/me", _titles(), [MAIL["title"]])
    talk._on_me_completed(HTTPRequest.RESULT_CANT_CONNECT, 0, PackedStringArray(), PackedByteArray())
    _check("a lost connection leaves it", _a.known, true)
    talk._apply_pc_state({"exists": true, "actor_id": "pc"})
    _check("an engine without lists: none", _a.known, false)
    talk._apply_pc_state({"exists": true, "actor_id": "pc", "attention": _list(5, [MAIL])})
    talk._apply_pc_state({"exists": false})
    _check("no character: none", _a.known, false)
    talk.free()
    _done()


func _test_from_the_frame() -> void:
    var events: Node = load("res://scripts/event_client.gd").new()
    events.attention_changed.connect(_a.frame)
    _a.told("pc", _list(5, []))
    events._handle_message(JSON.stringify({"type": "attention_changed", "data": _list(6, [REQUEST])}))
    _check("the frame reaches it", _titles(), [REQUEST["title"]])
    events.free()
    _done()
