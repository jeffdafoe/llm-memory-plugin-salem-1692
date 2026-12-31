extends SceneTree

## Headless harness for the look of "For your attention" (LLM-1642): the pictures that
## take turns with the name in the top bar (name_turns.gd) and the press on them, the
## menu row's place, the window with the list, the letters and one letter
## (attention_panel.gd), what counts as shown, Keep, names from strangers, long texts
## and phone sizes, and the wiring in main.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/attention_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_turns",
    "_test_a_press_on_the_name",
    "_test_the_place_to_press",
    "_test_lines",
    "_test_what_a_line_opens",
    "_test_an_empty_list",
    "_test_seen_only_on_the_screen",
    "_test_letters",
    "_test_read_when_it_was_open",
    "_test_keep",
    "_test_letters_come_while_one_is_open",
    "_test_the_open_letter_is_pushed_out",
    "_test_new_letters_do_not_move_the_list",
    "_test_a_press_while_the_answer_comes",
    "_test_a_finger_scrolls",
    "_test_strangers_names",
    "_test_escape",
    "_test_close",
    "_test_keyboard_does_not_reach_the_talk_box",
    "_test_sizes",
    "_test_ago",
    "_test_main",
]

const REQUEST := {"kind": "join_requests", "title": "Beverly would like to join your coordinator", "text": "It waits for your answer.",
    "at": "2026-12-30T14:00:00Z", "waits": true, "new": ["K7QM-2XRD"], "opens": {"what": "join_requests"}}
const MAIL := {"kind": "letters", "title": "You have 2 new letters", "text": "The newest: Your order has lapsed",
    "at": "2026-12-29T19:00:00Z", "waits": true, "new": ["l2", "l1"], "opens": {"what": "letters"}}
const PLACE := {"kind": "horse", "title": "Your horse needs to be fed", "text": "It stands by the Inn.",
    "at": "2026-12-30T08:00:00Z", "waits": true, "new": [], "opens": {"what": "place", "x": -3, "y": 12}}

var _guard: Node = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _a: Node = null
var _panel: CanvasLayer = null
var _out: Array = []
var _rev := 1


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
        _a.free()
    _screen(Vector2i(1280, 720), false, false)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[attention_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _screen(size: Vector2i, touch: bool, upright: bool) -> void:
    _guard._touch_text = touch
    _guard._upright = upright
    root.content_scale_size = Vector2i.ZERO
    root.size = size


func _build() -> void:
    _out = []
    _rev = 1
    _a = load("res://scripts/attention.gd").new()
    _a.send = func(_method: int, route: String, body: String, answer: Callable) -> void:
        _out.append({"route": route.trim_prefix("/api/village/pc/"), "body": JSON.parse_string(body) if body != "" else null, "answer": answer})
    root.add_child(_a)
    _panel = load("res://scripts/attention_panel.gd").new()
    _panel.attention = _a
    _panel.clock = func() -> float: return float(Time.get_unix_time_from_datetime_string("2026-12-30T18:00:00Z"))
    _panel.bias = func() -> int: return -300
    _panel.texture_hook = func(_path: String) -> Texture2D: return null
    root.add_child(_panel)


func _tell(lines: Array) -> void:
    _rev += 1
    _a.told("pc", JSON.parse_string(JSON.stringify({"run": "a", "rev": _rev, "lines": lines})))


func _letter(id: String, read := false, kept := false, body := "Words of it.") -> Dictionary:
    return {"id": id, "kind": "ruling", "title": "Letter " + id, "body": body, "at": "2026-12-29T19:00:00Z", "read": read, "kept": kept}


func _answer(route: String, code: int, body = {}) -> void:
    for i in _out.size():
        if _out[i]["route"] == route:
            var o: Dictionary = _out.pop_at(i)
            o["answer"].call(code, JSON.stringify(body))
            return
    _check("a request to %s is out" % route, _routes(), [route])


func _routes() -> Array:
    return _out.map(func(o: Dictionary) -> String: return o["route"])


func _settle(frames := 5) -> void:
    for i in frames:
        await process_frame


## The window with these letters on the screen.
func _open_letters(letters: Array) -> void:
    _tell([MAIL])
    _panel.open()
    _panel.show_letters()
    _answer("letters", 200, {"run": "a", "rev": _rev, "letters": letters})
    await _settle()


func _tell_letters(letters: Array) -> void:
    _tell([MAIL])
    _answer("letters", 200, {"run": "a", "rev": _rev, "letters": letters})


func _words(node: Node) -> Array:
    return node.find_children("*", "Label", true, false).filter(func(l: Label) -> bool: return l.is_visible_in_tree()) \
        .map(func(l: Label) -> String: return l.text)


func _mouse(at: Vector2, down: bool) -> void:
    var event := InputEventMouseButton.new()
    event.button_index = MOUSE_BUTTON_LEFT
    event.pressed = down
    event.position = at
    event.global_position = at
    root.push_input(event, true)


func _click(at: Vector2) -> void:
    _mouse(at, true)
    await process_frame
    _mouse(at, false)
    await process_frame


func _centre(control: Control) -> Vector2:
    return control.get_global_rect().get_center()


# --- the top bar ---

func _bar() -> Control:
    var bar: Control = load("res://scripts/top_bar.gd").new()
    var layer := CanvasLayer.new()
    layer.add_child(bar)
    root.add_child(layer)
    return bar


func _test_turns() -> void:
    var bar := _bar()
    var turns: Button = bar.name_turns
    _check("nothing new: only the name, no clock, nothing to press", [turns.visible, turns.is_processing(), bar.title_label.self_modulate.a], [false, false, 1.0])
    turns.set_kinds(["join_requests", "letters"])
    _check("new: it runs", [turns.visible, turns.is_processing(), turns._icons.size()], [true, true, 2])
    _check("it begins with the name, whole", [bar.title_label.self_modulate.a, turns._icons[0].visible, turns._icons[1].visible], [1.0, false, false])
    _check("a round is three turns", is_equal_approx(turns.round_seconds(), 3 * 1.44), true)
    var there: Array = []
    for turn in 3:
        turns.pose(1.44 * (turn + 0.5))
        there.append([bar.title_label.self_modulate.a, turns._icons[0].visible, turns._icons[1].visible])
    _check("the name, the first, the second", there, [[1.0, false, false], [0.0, true, false], [0.0, false, true]])
    turns._process(1.44 * 1.2)
    var time: float = turns._time
    turns.set_kinds(["join_requests", "letters"])
    _check("told the same again: it goes on", [turns._time, turns._icons.size()], [time, 2])
    turns.set_kinds(["something_else", "letters", "another_thing"])
    _check("kinds with the same picture share one turn", turns._icons.map(func(i: Node2D) -> String: return i.get_child(1).texture.resource_path.get_file()), ["attention-seal.png", "attention-letter.png"])
    turns.set_kinds(["something_else"])
    _check("a kind not known here: the plain seal", turns._icons[0].get_child(1).texture.resource_path, "res://assets/ui/attention-seal.png")
    turns.pose(1.44 * 1.5)
    turns.set_kinds([])
    _check("seen: the name is back, the clock stands", [turns.visible, turns.is_processing(), bar.title_label.self_modulate.a], [false, false, 1.0])
    bar.get_parent().free()
    _done()


## Real clicks, with a room open under the bar.
func _test_a_press_on_the_name() -> void:
    var bar := _bar()
    bar.get_parent().layer = bar.LAYER
    var room := CanvasLayer.new()
    room.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(room)
    room.visible = true
    bar.name_turns.pressed.connect(_panel.open)
    _tell([MAIL])
    await _settle()
    await _click(_centre(bar.title_label))
    _check("nothing new shows: no press", _panel.visible, false)
    bar.name_turns.set_kinds(["letters"])
    for turn in [0.5, 1.5]:
        bar.name_turns.set_process(false)
        bar.name_turns.pose(1.44 * turn)
        await _click(Vector2(3, 3))
        _check("whichever shows, from the corner of the screen on: it opens", _panel.visible, true)
        _panel.close()
    room.free()
    bar.get_parent().free()
    _done()


## A finger needs about 48 CSS px: 88 design px on a phone held upright, 60 on a tablet.
func _test_the_place_to_press() -> void:
    for screen in [[Vector2i(1280, 720), false, false], [Vector2i(1280, 800), true, false], [Vector2i(720, 1560), true, true]]:
        _screen(screen[0], screen[1], screen[2])
        var bar := _bar()
        bar.set_purse(14, [])
        bar.set_needs({"hunger": 1, "thirst": 1, "tiredness": 1})
        bar.name_turns.set_kinds(["letters"])
        await _settle()
        var place: Rect2 = bar.name_turns.get_global_rect()
        _check("%s: as high as the bar" % screen[0], place.size.y, _guard.top_bar_height())
        _check("%s: from the edge, and wide" % screen[0], [place.position.x, place.size.x >= 88.0], [0.0, true])
        _check("%s: not over the needs" % screen[0], place.end.x <= bar.needs_label.get_global_rect().position.x, true)
        _check("%s: the picture is over the middle of the name" % screen[0],
            absf(bar.name_turns._icons[0].global_position.x - _centre(bar.title_label).x) < 1.0, true)
        bar.get_parent().free()
    _done()


# --- the list ---

func _test_lines() -> void:
    _panel.open()
    _check("no list: it does not open", _panel.visible, false)
    _tell([REQUEST, _with(MAIL, {"waits": false, "title": "Your letters"})])
    _panel.open()
    await _settle()
    _check("its head", [_panel.title_label.text, _panel.back_button.visible], ["For your attention", false])
    _check("title, text and time of each", _words(_panel.line_rows),
        ["Beverly would like to join your coordinator", "It waits for your answer.", "4 hours ago", "Your letters", "The newest: Your order has lapsed", "yesterday"])
    _tell([MAIL])
    await _settle()
    _check("one is dealt with: it goes", _words(_panel.line_rows)[0], "You have 2 new letters")
    _done()


func _with(line: Dictionary, changes: Dictionary) -> Dictionary:
    var out := line.duplicate(true)
    out.merge(changes, true)
    return out


func _test_what_a_line_opens() -> void:
    var places: Array = []
    _panel.place_pressed.connect(func(tile: Vector2i): places.append(tile))
    _tell([PLACE, REQUEST, _with(REQUEST, {"kind": "new_kind", "opens": {"what": "what_is_this"}}),
        _with(PLACE, {"opens": {"what": "place"}}), _with(REQUEST, {"opens": null}), MAIL])
    _panel.open()
    await _settle()
    var rows: Array = _panel.line_rows.get_children()
    _check("which can be pressed", rows.map(func(r: Control) -> bool: return r.get_meta("opens")), [true, true, false, false, false, true])
    _check("a kind not known here has a picture", rows[2].find_children("*", "TextureRect", true, false)[0].texture.atlas.resource_path, "res://assets/ui/attention-seal.png")
    await _click(_centre(rows[2]))
    _check("a press on one that opens nothing", [_panel.visible, _panel.page, places], [true, _panel.Page.LIST, []])
    await _click(_centre(rows[0]))
    _check("a place", places, [Vector2i(-3, 12)])
    var requests := [0]
    _panel.requests_pressed.connect(func(): requests[0] += 1)
    await _click(_centre(rows[1]))
    _check("the villages that ask to join", requests[0], 1)
    await _click(_centre(rows[5]))
    _check("the letters", [_panel.page, _panel.title_label.text], [_panel.Page.LETTERS, "Your letters"])
    _done()


func _test_an_empty_list() -> void:
    _tell([])
    _panel.open()
    await _settle()
    _check("it says so", _words(_panel.line_rows), ["Nothing needs your attention."])
    _check("nothing is sent", _out, [])
    _tell([MAIL])
    _tell([])
    _a.told("pc", {})
    _check("no list any more: it closes", _panel.visible, false)
    _done()


func _test_seen_only_on_the_screen() -> void:
    var on_screen := [false]
    _panel.on_screen = func() -> bool: return on_screen[0]
    _tell([REQUEST])
    _panel.open()
    await _settle(10)
    _check("in a hidden tab: not seen", [_out, _a.new_kinds()], [[], ["join_requests"]])
    on_screen[0] = true
    await _settle()
    _check("the tab is back: seen", [_routes(), _a.new_kinds()], [["attention/seen"], []])
    _answer("attention/seen", 200)
    _tell([_with(REQUEST, {"new": ["NEW1"]})])
    await _settle()
    _check("another comes while it is open", _out.map(func(o): return o["body"]), [{"seen": {"join_requests": ["NEW1"]}}])
    _answer("attention/seen", 200)
    _panel.close()
    _tell([_with(REQUEST, {"new": ["NEW2"]})])
    await _settle(10)
    _check("closed: it stays new", [_out, _a.new_kinds()], [[], ["join_requests"]])
    _done()


# --- the letters ---

func _test_letters() -> void:
    _tell([MAIL])
    _panel.open()
    _panel.show_letters()
    _check("on their way", _words(_panel.letter_rows), ["Fetching your letters."])
    _answer("letters", 0)
    _check("they did not come", _words(_panel.letter_rows), ["Your letters could not be fetched. Trying again."])
    await create_timer(0.7).timeout
    _answer("letters", 200, {"run": "a", "rev": _rev, "letters": [_letter("l2", false, false, "One.\n\nTwo."), _letter("l1", true, true)]})
    await _settle()
    _check("title, first words, time", _words(_panel.letter_rows),
        ["Letter l2", "One. Two.", "yesterday", "Letter l1", "Words of it.", String.chr(_panel.ICON_KEPT), "yesterday"])
    var titles: Array = _panel.letter_rows.get_children().map(func(r: Node) -> Color:
        return r.find_children("*", "Label", true, false)[0].get_theme_color("font_color"))
    _check("dark ink until read, then faded", titles, [_panel.COLOR_INK, _panel.COLOR_FADED])
    _check("the mark is on the kept one", _panel.letter_rows.find_children("Kept", "", true, false).size(), 1)
    _check("the letters shown are seen, none is read", [_routes().count("attention/seen"), _routes().has("letters/read")], [1, false])
    _panel.back()
    _check("back to the list", [_panel.page, _panel.visible], [_panel.Page.LIST, true])
    _panel.close()
    _out = []
    _tell([MAIL])
    _panel.open()
    _panel.show_letters()
    _answer("letters", 200, {"run": "a", "rev": _rev, "letters": []})
    _check("none", _words(_panel.letter_rows), ["You have no letters."])
    _done()


func _test_read_when_it_was_open() -> void:
    await _open_letters([_letter("l2", false, false, "One.\n\nTwo."), _letter("l1")])
    _out = []
    var on_screen := [false]
    _panel.on_screen = func() -> bool: return on_screen[0]
    await _click(_centre(_panel.letter_rows.get_child(0)))
    await _settle()
    _check("the letter", [_panel.page, _panel.title_label.text, _panel.when_label.text, _panel.body_label.text],
        [_panel.Page.LETTER, "Letter l2", "yesterday", "One.\n\nTwo."])
    _check("in a hidden tab: not read", _out, [])
    on_screen[0] = true
    await _settle()
    _check("on the screen: read", [_routes(), _out[0]["body"]], [["letters/read"], {"ids": ["l2"]}])
    _panel.back()
    await _settle()
    _check("back: it is faded now", _panel.letter_rows.get_child(0).find_children("*", "Label", true, false)[0].get_theme_color("font_color"), _panel.COLOR_FADED)
    _done()


func _test_keep() -> void:
    await _open_letters([_letter("l1", true)])
    _panel.show_letter("l1")
    await _settle()
    _out = []
    _check("offered", [_panel.keep_button.text, _panel.keep_button.disabled], ["Keep", false])
    await _click(_centre(_panel.keep_button))
    _check("asked", [_out[0]["body"], _panel.keep_button.disabled], [{"id": "l1", "keep": true}, true])
    _answer("letters/keep", 409, {"error": "you can keep 50 letters; let another one go first", "code": "full"})
    await _settle()
    _check("full: the engine's sentence, and Keep again", [_panel.foot_label.text, _panel.keep_button.text, _panel.keep_button.disabled],
        ["You can keep 50 letters; let another one go first.", "Keep", false])
    await _click(_centre(_panel.keep_button))
    _answer("letters/keep", 200)
    await _settle()
    _check("kept", [_panel.keep_button.text, _panel.foot_label.text], ["Let it go", "You keep this letter. It stays until you let it go."])
    await _click(_centre(_panel.keep_button))
    _check("and let go", _out[0]["body"], {"id": "l1", "keep": false})
    _answer("letters/keep", 200)
    _a.asleep = func() -> bool: return true
    await _settle()
    _check("asleep: not now", [_panel.keep_button.disabled, _panel.foot_label.text.begins_with("You are asleep.")], [true, true])
    _done()


func _test_letters_come_while_one_is_open() -> void:
    await _open_letters([_letter("l1", true, false, "\n".join(range(80).map(func(i: int) -> String: return "Line %d" % i)))])
    _panel.show_letter("l1")
    await _settle()
    var scroll: ScrollContainer = _panel.scrolls[_panel.Page.LETTER]
    scroll.scroll_vertical = 300
    _tell_letters([_letter("l3"), _letter("l2"), _letter("l1", true, true)])
    await _settle()
    _check("the open one stays, at its place, and is kept now", [_panel.title_label.text, scroll.scroll_vertical, _panel.keep_button.text], ["Letter l1", 300, "Let it go"])
    _panel.back()
    await _settle()
    _check("the new ones are in the list", _panel.letter_rows.get_child_count(), 3)
    _done()


func _test_the_open_letter_is_pushed_out() -> void:
    await _open_letters([_letter("l2"), _letter("l1", true, false, "The words.")])
    _panel.show_letter("l1")
    await _settle()
    _tell_letters([_letter("l3"), _letter("l2")])
    await _settle()
    _check("he can read it to the end", [_panel.visible, _panel.body_label.text], [true, "The words."])
    _check("it says so, and cannot be kept", [_panel.foot_label.text, _panel.keep_button.visible], ["This letter is no longer among your letters.", false])
    _panel.back()
    _panel.show_letter("l2")
    _check("the next letter can", _panel.keep_button.visible, true)
    _done()


func _test_new_letters_do_not_move_the_list() -> void:
    var many := range(30).map(func(i: int) -> Dictionary: return _letter("l%d" % (30 - i), true))
    await _open_letters(many)
    var scroll: ScrollContainer = _panel.scrolls[_panel.Page.LETTERS]
    _tell_letters([_letter("l31")] + many)
    await _settle()
    _check("at the top: the new one shows", scroll.scroll_vertical, 0)
    scroll.scroll_vertical = 500
    await _settle()
    var twelfth := func() -> float: return _panel.letter_rows.get_children().filter(func(r: Node) -> bool: return _words(r)[0] == "Letter l12")[0].get_global_rect().position.y
    var at: float = twelfth.call()
    _tell_letters([_letter("l33"), _letter("l32"), _letter("l31")] + many)
    await _settle()
    _check("further down: what he looks at stays", twelfth.call(), at)
    many.pop_front()
    _tell_letters([_letter("l34")] + many)
    await _settle()
    _check("also when others are pushed out", twelfth.call(), at)
    _tell_letters([_letter("l35"), _letter("l34")] + many)
    _tell_letters([_letter("l37"), _letter("l36"), _letter("l35"), _letter("l34")] + many)
    await _settle()
    _check("also twice in one moment", twelfth.call(), at)
    var top: String = _panel._anchors()[0]["id"]
    _tell_letters(([_letter("l34")] + many).filter(func(l: Dictionary) -> bool: return l["id"] != top))
    await _settle()
    _check("also when the letter at the top is the one that goes", twelfth.call(), at)
    _panel.show_letter("l12")
    await _settle()
    _panel.back()
    await _settle()
    _check("and after a letter too", twelfth.call(), at)
    _done()


## The answer to "seen" comes a moment after the list opened.
func _test_a_press_while_the_answer_comes() -> void:
    _tell([MAIL])
    _panel.open()
    await _settle()
    var at := _centre(_panel.line_rows.get_child(0))
    _mouse(at, true)
    _rev += 1
    _answer("attention/seen", 200, {"attention": {"run": "a", "rev": _rev, "lines": [_with(MAIL, {"new": []})]}})
    await process_frame
    _mouse(at, false)
    _check("the press is not lost", _panel.page, _panel.Page.LETTERS)
    _done()


## A finger's drag upwards from here, as the browser sends it.
func _drag_up(from: Vector2) -> void:
    for down in [true, false]:
        if not down:
            for i in 10:
                var drag := InputEventScreenDrag.new()
                drag.position = from - Vector2(0, 20 * (i + 1))
                drag.relative = Vector2(0, -20)
                Input.parse_input_event(drag)
                Input.flush_buffered_events()
                await process_frame
        var touch := InputEventScreenTouch.new()
        touch.pressed = down
        touch.position = from if down else from - Vector2(0, 200)
        Input.parse_input_event(touch)
        Input.flush_buffered_events()
        await process_frame


## On a phone and on a tablet, each page: the finger goes down on a line or on the words.
func _test_a_finger_scrolls() -> void:
    # A ScrollContainer follows a finger only where there is a touch screen.
    Input.emulate_touch_from_mouse = true
    _check("there is a touch screen", DisplayServer.is_touchscreen_available(), true)
    var long := "\n".join(range(120).map(func(i: int) -> String: return "Line %d of a long letter" % i))
    for screen in [Vector2i(720, 1280), Vector2i(720, 1152)]:
        _screen(screen, true, true)
        _panel.free()
        _a.free()
        _build()
        _tell(range(25).map(func(_i): return REQUEST) + [MAIL])
        _panel.open()
        await _settle(8)
        await _drag_up(_centre(_panel.line_rows.get_child(6)))
        _check("%s: the list scrolls, from a line that opens nothing too" % screen, _panel.scrolls[_panel.Page.LIST].scroll_vertical > 100, true)
        _panel.show_letters()
        _answer("letters", 200, {"run": "a", "rev": _rev, "letters": range(30).map(func(i): return _letter("l%d" % i, true, false, long))})
        await _settle(8)
        await _drag_up(_centre(_panel.letter_rows.get_child(6)))
        _check("%s: the letters scroll, and none opens" % screen, [_panel.scrolls[_panel.Page.LETTERS].scroll_vertical > 100, _panel.page], [true, _panel.Page.LETTERS])
        _panel.show_letter("l3")
        await _settle(8)
        await _drag_up(_centre(_panel.scrolls[_panel.Page.LETTER]))
        _check("%s: a long letter scrolls" % screen, _panel.scrolls[_panel.Page.LETTER].scroll_vertical > 100, true)
    Input.emulate_touch_from_mouse = false
    _done()


func _test_strangers_names() -> void:
    var name := "[b]Glou%scester[/b] %d {0} Приве́т"
    _tell([_with(REQUEST, {"title": name, "text": name}), MAIL])
    _panel.open()
    await _settle()
    _check("as it is, not as markup", _words(_panel.line_rows).slice(0, 2), [name, name])
    _panel.show_letters()
    _answer("letters", 200, {"run": "a", "rev": _rev, "letters": [_with(_letter("l1", true), {"title": name, "body": name})]})
    _check("in the letters", _words(_panel.letter_rows).slice(0, 2), [name, name])
    _panel.show_letter("l1")
    _check("in the letter", [_panel.title_label.text, _panel.body_label.text], [name, name])
    _check("no label with markup anywhere", _panel.find_children("*", "RichTextLabel", true, false), [])
    _check("Cyrillic, which the village's font lacks", [_panel.FONT.has_char(0x041F), _panel._font.has_char(0x041F)], [false, true])
    _done()


# --- the window ---

func _test_escape() -> void:
    await _open_letters([_letter("l1")])
    _panel.show_letter("l1")
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    var pages: Array = []
    for i in 3:
        key.pressed = true
        key.echo = false
        root.push_input(key)
        pages.append([_panel.visible, _panel.page])
        key.echo = true
        root.push_input(key)
        _check("a held key goes no further, and nobody else gets it", [[_panel.visible, _panel.page], root.is_input_handled()], [pages[i], true])
        key.echo = false
        key.pressed = false
        root.push_input(key)
    _check("one page back each time, then away", pages, [[true, _panel.Page.LETTERS], [true, _panel.Page.LIST], [false, _panel.Page.LIST]])
    key.pressed = true
    root.push_input(key)
    _check("a new press is for the others", root.is_input_handled(), false)
    _panel.open()
    _panel.on_screen = func() -> bool: return false
    root.push_input(key)
    _check("another window lies over it: it is meant for that", [root.is_input_handled(), _panel.visible], [false, true])
    _done()


func _test_close() -> void:
    var heard: Array = []
    _panel.opened.connect(func(): heard.append("opened"))
    _panel.closed.connect(func(): heard.append("closed"))
    await _open_letters([_letter("l1")])
    await _click(_centre(_panel.close_button))
    _check("the cross closes it from any page", [_panel.visible, heard], [false, ["opened", "closed"]])
    _panel.open()
    await _settle()
    _check("it opens on the list", _panel.page, _panel.Page.LIST)
    await _click(Vector2(20, 600))
    _check("a press beside it closes it", _panel.visible, false)
    _done()


func _test_keyboard_does_not_reach_the_talk_box() -> void:
    var talk := LineEdit.new()
    root.add_child(talk)
    talk.grab_focus()
    _tell([MAIL])
    _panel.open()
    _check("open: the talk box has no keyboard", talk.has_focus(), false)
    _panel.close()
    _check("closed: it has it again", talk.has_focus(), true)
    _panel.open()
    _panel.reset()
    _check("logout: not then", [talk.has_focus(), _panel.visible], [false, false])
    talk.free()
    _done()


func _test_sizes() -> void:
    var long := "\n\n".join(range(12).map(func(i: int) -> String: return "The Magistrate has heard the complaint of Ezekiel Crane, that you took a shovel from his yard and did not bring it back, and rules this %d. " % i))
    var name := "Beverly by the Sea and all the Villages of Cape Ann would like to join your worl"
    for screen in [[Vector2i(1280, 720), false, false], [Vector2i(1280, 800), true, false], [Vector2i(720, 1152), true, true], [Vector2i(720, 1280), true, true]]:
        _screen(screen[0], screen[1], screen[2])
        _panel.free()
        _a.free()
        _build()
        var view := Rect2(0, _guard.top_bar_height(), screen[0].x, screen[0].y - _guard.top_bar_height())
        var finger := 80.0 if screen[2] else 44.0
        _tell(range(20).map(func(_i): return _with(REQUEST, {"title": name, "text": name + name})) + [MAIL])
        _panel.open()
        await _settle(8)
        _check("%s, the list: on the screen, under the bar" % screen[0], view.encloses(_panel.sheet.get_global_rect()), true)
        var words: Array = _panel.line_rows.get_child(0).find_children("*", "Label", true, false)
        _check("%s, the list: all the words of a line can be read" % screen[0],
            [words[0].get_visible_line_count() == words[0].get_line_count(), words[1].get_visible_line_count() == words[1].get_line_count()], [true, true])
        _check("%s, the list: it scrolls" % screen[0], _panel.line_rows.size.y > _panel.scrolls[_panel.Page.LIST].size.y, true)
        _check("%s, the list: a line is a finger high" % screen[0], _panel.line_rows.get_child(20).size.y >= finger, true)
        _panel.show_letters()
        _answer("letters", 200, {"run": "a", "rev": _rev, "letters": range(100).map(func(i): return _with(_letter("l%d" % i, true, false, long), {"title": name}))})
        await _settle(8)
        _check("%s, 100 letters: on the screen" % screen[0], view.encloses(_panel.sheet.get_global_rect()), true)
        _panel.show_letter("l3")
        await _settle(8)
        _check("%s, a long letter: on the screen" % screen[0], view.encloses(_panel.sheet.get_global_rect()), true)
        _check("%s, a long letter: it scrolls" % screen[0], _panel.body_label.size.y > _panel.scrolls[_panel.Page.LETTER].size.y, true)
        for button in [_panel.keep_button, _panel.close_button]:
            _check("%s: a finger's button, in the window" % screen[0],
                [_panel.sheet.get_global_rect().encloses(button.get_global_rect()), button.size.y >= finger and button.size.x >= finger], [true, true])
        _panel.back()
        await _settle(3)
        var wide: float = _panel.sheet.size.x
        _tell_letters([_letter("l1", true)])
        await _settle(8)
        _check("%s, one letter: the window is small again, and as wide" % screen[0], [_panel.sheet.size.y < view.size.y * 0.6, _panel.sheet.size.x], [true, wide])
    _done()


func _test_ago() -> void:
    var now := float(Time.get_unix_time_from_datetime_string("2026-12-30T18:00:00Z"))
    var words := {
        "2026-12-30T18:00:30Z": "just now",
        "2026-12-30T17:58:30Z": "a minute ago",
        "2026-12-30T17:20:00Z": "40 minutes ago",
        "2026-12-30T17:00:00Z": "an hour ago",
        "2026-12-30T05:30:00Z": "12 hours ago",     # half past midnight there
        "2026-12-30T04:30:00Z": "yesterday",
        "2026-12-29T05:30:00Z": "yesterday",
        "2026-12-29T04:30:00Z": "2 days ago",
        "2026-12-23T18:00:00Z": "23 December",
        "2025-12-01T18:00:00Z": "long ago",
        "": "",
        "soon": "",
    }
    for at in words:
        _check("'%s'" % at, _panel.ago(at, now, -300), words[at])
    var night := float(Time.get_unix_time_from_datetime_string("2026-12-30T05:30:00Z"))
    _check("half an hour after midnight", _panel.ago("2026-12-30T03:30:00Z", night, -300), "2 hours ago")
    _done()


## main.gd's own wiring, without a login: the bar, the menu, the window and a place.
func _test_main() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.camera = load("res://scripts/camera.gd").new()
    main.editor = load("res://scripts/editor.gd").new()
    main.top_bar = _bar()
    main.talk_panel_layer = load("res://scripts/talk_panel.gd").new()
    main.world = load("res://scripts/world.gd").new()
    main.world.village_edge = load("res://scripts/village_edge.gd").new()
    main.world.seen_ground = load("res://scripts/seen_ground.gd").new()
    var holder := Node.new()
    root.add_child(holder)
    main._build_attention()
    main.attention.send = func(_m, _r, _b, _answer): pass
    for part in [main.attention, main.attention_panel_layer]:
        main.remove_child(part)
        holder.add_child(part)
    var menu: Control = main.top_bar.menu
    var list := {"run": "a", "rev": 1, "lines": [REQUEST, MAIL]}
    _check("no list: no row, no icon", [menu.attention_row.visible, main.top_bar.name_turns.visible], [false, false])
    main.talk_panel_layer.attention_told.emit("pc", list)
    _check("two things: two icons, and the number", [main.top_bar.name_turns._kinds, menu.attention_row.visible, menu.attention_count.text], [["join_requests", "letters"], true, "2"])
    menu.toggle()
    menu.attention_row.pressed.emit()
    _check("the row opens the list", [main.attention_panel_layer.visible, menu.visible, main.camera.modal_open, main.editor.popup_open], [true, false, true, true])
    _check("it is on the screen", main._window_on_screen("attention"), true)
    _check("no story comes over it", main._story_must_wait(), true)
    main._set_modal_blocker("candle_prompt", true)
    _check("another window is over it", main._window_on_screen("attention"), false)
    main.attention_panel_layer.close()
    main.top_bar.name_turns.pressed.emit()
    _check("and it does not open under one", main.attention_panel_layer.visible, false)
    main._set_modal_blocker("candle_prompt", false)
    _check("closed: the village has the presses again", [main.camera.modal_open, main.editor.popup_open], [false, false])
    main.top_bar.name_turns.pressed.emit()
    _check("the icon opens it too", main.attention_panel_layer.visible, true)
    main._pc_sleeping_until = "2026-12-25T12:00:00Z"
    _check("asleep", main.attention.asleep.call(), true)
    main._show_login_screen("")
    _check("logout: nothing stays", [main.attention.known, main.attention_panel_layer.visible, menu.attention_row.visible, main.top_bar.name_turns.visible], [false, false, false, false])
    holder.free()
    main.top_bar.get_parent().free()
    main.talk_panel_layer.free()
    main.camera.free()
    main.world.village_edge.free()
    main.world.seen_ground.free()
    main.world.free()
    main.editor.free()
    main.free()
    _done()
