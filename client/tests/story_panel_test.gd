extends SceneTree

## Headless harness for the story popup (LLM-893, client/scripts/story_panel.gd)
## and its wiring: the order of the items, when it may open by itself, what is
## sent when one is closed and when that failed, a rank that comes back, the
## words and seal of each kind, reading the open step again from the menu, and
## what main.gd holds it back for.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/story_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const FINISH := {"key": "finish:arrival-1", "kind": "finish", "chapter": "Arrival", "title": "Make Camp",
    "text": "Your tent stands.", "standing_gain": 10.0}
const OFFER := {"key": "offer:arrival-2", "kind": "offer", "chapter": "Arrival", "title": "A Fire of Your Own",
    "text": "A camp without a fire is a cold camp."}
const RANK := {"key": "rank:sojourner", "kind": "rank", "title": "Sojourner", "text": "The town has marked you a Sojourner."}
const MISSION := {"id": "arrival-2", "chapter": "Arrival", "title": "A Fire of Your Own",
    "text": "A camp without a fire is a cold camp."}

const TESTS := [
    "_test_items_in_order",
    "_test_waits_for_a_fit_moment",
    "_test_talk_holds_it_only_so_long",
    "_test_a_press_on_its_way_does_not_close_it",
    "_test_a_late_answer_does_not_show_it_again",
    "_test_a_failed_seen_is_sent_again",
    "_test_a_rank_can_come_back",
    "_test_a_step_that_arrives_while_reading",
    "_test_kinds",
    "_test_read_the_open_step_again",
    "_test_reset",
    "_test_art_and_stand_in",
    "_test_the_words_are_not_markup",
    "_test_escape",
    "_test_a_long_page_keeps_its_button",
    "_test_keyboard_does_not_reach_the_talk_box",
    "_test_menu_row",
    "_test_talk_panel_says_when",
    "_test_main_holds_it_back",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _now := 100000
var _sent: Array = []
var _panel: CanvasLayer = null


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
        _open_panel()
        await call(t)
        _panel.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[story_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[story_panel_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _open_panel() -> void:
    _sent = []
    _panel = load("res://scripts/story_panel.gd").new()
    _panel.texture_hook = func(_path): return null
    _panel.ticks = func() -> int: return _now
    _panel.seen.connect(func(key): _sent.append(key))
    root.add_child(_panel)


func _story(unseen: Array, mission = MISSION) -> Dictionary:
    return {"standing": 10, "mission": mission, "unseen": unseen}


## Close the sheet as a player does, once it has been up a while.
func _turn() -> void:
    _now += 1000
    _panel.turn_button.pressed.emit()


func _shown() -> String:
    return str(_panel.item.get("key", "")) if _panel.visible else "closed"


## Every word on the sheet but the button's.
func _words() -> Array:
    var out: Array = []
    for c in _panel.sheet.find_children("*", "", true, false):
        if c is Label:
            out.append(c.text)
        elif c is RichTextLabel:
            out.append(c.get_parsed_text())
    return out


func _has_seal() -> bool:
    return _panel.sheet.find_children("*", "TextureRect", true, false).any(
        func(picture): return picture.texture == load("res://assets/ui/wax-seal.png"))


func _test_items_in_order() -> void:
    var log: Array = []
    _panel.opened.connect(func(): log.append("opened"))
    _panel.closed.connect(func(): log.append("closed"))
    _panel.set_story(_story([FINISH, RANK, OFFER]))
    _check("not inside the call: the window opens on a frame of its own", _panel.visible, false)
    _panel._process(0.1)
    _check("the first item", [_shown(), _panel.turn_button.text], ["finish:arrival-1", "Turn the page"])
    _turn()
    _check("the second, on the same sheet", [_shown(), _panel.turn_button.text], ["rank:sojourner", "Turn the page"])
    _turn()
    _check("the last one says so", [_shown(), _panel.turn_button.text], ["offer:arrival-2", "Very well"])
    _turn()
    _check("away", _shown(), "closed")
    _check("each was told to the engine", _sent, ["finish:arrival-1", "rank:sojourner", "offer:arrival-2"])
    _check("one window, not three", log, ["opened", "closed"])
    _done()


func _test_waits_for_a_fit_moment() -> void:
    var busy := [true]
    _panel.must_wait = func() -> bool: return busy[0]
    _panel.set_story(_story([OFFER]))
    for i in 200:
        _panel._process(1.0)
    _check("held for as long as it lasts", _shown(), "closed")
    busy[0] = false
    _panel._process(0.1)
    _check("then it opens", _shown(), "offer:arrival-2")
    _done()


func _test_talk_holds_it_only_so_long() -> void:
    var talk := [true]
    _panel.talk_fresh = func() -> bool: return talk[0]
    _panel.set_story(_story([FINISH]))
    for i in 59:
        _panel._process(1.0)
    _check("somebody has just spoken", _shown(), "closed")
    # The /pc/me poll tells the same story again: the wait goes on, not anew.
    _panel.set_story(_story([FINISH]))
    _panel._process(1.0)
    _panel._process(1.0)
    _check("a room that never goes quiet", _shown(), "finish:arrival-1")
    _turn()
    _panel.set_story(_story([OFFER]))
    _panel._process(1.0)
    _check("the next one waits for quiet again", _shown(), "closed")
    talk[0] = false
    _panel._process(1.0)
    _check("quiet", _shown(), "offer:arrival-2")
    _done()


func _test_a_press_on_its_way_does_not_close_it() -> void:
    _panel.set_story(_story([FINISH, OFFER]))
    _panel._process(0.1)
    _now += 100
    _panel.turn_button.pressed.emit()
    _check("too soon after it came", [_shown(), _sent], ["finish:arrival-1", []])
    _now += 400
    _panel.turn_button.pressed.emit()
    _now += 100
    _panel.turn_button.pressed.emit()
    _check("a double press turns one page", [_shown(), _sent], ["offer:arrival-2", ["finish:arrival-1"]])
    _done()


func _test_a_late_answer_does_not_show_it_again() -> void:
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    _panel.set_story(_story([OFFER]))
    _check("the one being read is not queued behind itself", _panel.turn_button.text, "Very well")
    _turn()
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    _check("sent, not answered yet", [_shown(), _sent.size()], ["closed", 1])
    _panel.seen_answer("offer:arrival-2", true)
    _now += 3000
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    _check("a poll asked before the answer", [_shown(), _sent.size()], ["closed", 1])
    _done()


func _test_a_failed_seen_is_sent_again() -> void:
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    _turn()
    _panel.seen_answer("offer:arrival-2", false)
    _now += 60000
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    _check("not shown again, only told again", [_shown(), _sent], ["closed", ["offer:arrival-2", "offer:arrival-2"]])
    _panel.set_story(_story([OFFER]))
    _check("one at a time", _sent.size(), 2)
    _done()


func _test_a_rank_can_come_back() -> void:
    _panel.set_story(_story([RANK]))
    _panel._process(0.1)
    _turn()
    _panel.seen_answer("rank:sojourner", true)
    _panel.set_story(_story([]))
    _now += 3600000
    _panel.set_story(_story([RANK]))
    _panel._process(0.1)
    _check("fallen, and climbed again", _shown(), "rank:sojourner")
    _done()


func _test_a_step_that_arrives_while_reading() -> void:
    _panel.set_story(_story([FINISH]))
    _panel._process(0.1)
    _check("alone", _panel.turn_button.text, "Very well")
    _panel.set_story(_story([FINISH, OFFER]))
    _check("the button knows there is more", [_shown(), _panel.turn_button.text], ["finish:arrival-1", "Turn the page"])
    # A /pc/me that failed says {}: the sheet stays to be read.
    _panel.set_story({})
    _check("the poll failed", [_shown(), _panel.turn_button.text], ["finish:arrival-1", "Very well"])
    _done()


func _test_kinds() -> void:
    var catch_up := {"key": "catch_up", "kind": "catch_up", "chapter": "Arrival",
        "titles": ["Make Camp"], "text": "You have already made a start here: your tent stands.", "standing_gain": 10}
    var both: Dictionary = catch_up.duplicate()
    both["titles"] = ["Make Camp", "A Fire of Your Own"]
    var omen := {"key": "omen:1", "kind": "omen", "text": "The fire sinks as if a hand were laid on it."}
    var down := {"key": "rank_down:stranger", "kind": "rank_down", "title": "Stranger", "text": "The town no longer counts you."}
    # item, the words on the sheet, whether it is sealed
    for row in [
        [FINISH, ["Arrival", "Make Camp", "Your tent stands.", "+10 Standing"], true],
        [OFFER, ["Arrival", "A Fire of Your Own", "A camp without a fire is a cold camp."], false],
        [catch_up, ["Arrival", "Make Camp", "You have already made a start here: your tent stands.", "+10 Standing"], true],
        [both, ["Arrival", "You have already made a start here: your tent stands.", "+10 Standing"], true],
        [omen, ["The fire sinks as if a hand were laid on it."], false],
        [RANK, ["Sojourner", "The town has marked you a Sojourner."], true],
        [down, ["Stranger", "The town no longer counts you."], false],
        [{"key": "x:1", "kind": "x", "title": "New", "text": "Later kinds."}, ["New", "Later kinds."], false],
    ]:
        _panel._show(row[0])
        _check("%s: the words" % row[0]["kind"], _words(), row[1])
        _check("%s: the seal" % row[0]["kind"], _has_seal(), row[2])
    _done()


func _test_read_the_open_step_again() -> void:
    _panel.set_story(_story([]))
    _panel.open_mission()
    _check("the step, as it was offered", _words(), ["Arrival", "A Fire of Your Own", "A camp without a fire is a cold camp."])
    _turn()
    _check("closed, and nothing sent", [_panel.visible, _sent], [false, []])
    _panel.set_story(_story([FINISH, OFFER]))
    _panel.open_mission()
    _check("what is not seen yet comes first", _shown(), "finish:arrival-1")
    _turn()
    _turn()
    _panel.set_story(_story([], null))
    _panel.open_mission()
    _check("no open step: nothing", _panel.visible, false)
    _done()


func _test_reset() -> void:
    var closed := [0]
    _panel.closed.connect(func(): closed[0] += 1)
    _panel.set_story(_story([FINISH, OFFER]))
    _panel._process(0.1)
    _panel.reset()
    _check("logout takes it down", [_panel.visible, closed[0]], [false, 1])
    _panel._process(0.1)
    _panel.open_mission()
    _check("and leaves nothing for the next player", [_panel.visible, _sent], [false, []])
    _done()


func _test_art_and_stand_in() -> void:
    _panel._show(OFFER)
    _check("no art: plain paper", _panel.sheet.get_theme_stylebox("panel") is StyleBoxFlat, true)
    var picture := ImageTexture.create_from_image(Image.create(120, 100, false, Image.FORMAT_RGBA8))
    var asked := {}
    _panel.texture_hook = func(path):
        asked[path] = true
        return picture
    _panel._apply_art()
    _check("the sheet", _panel.sheet.get_theme_stylebox("panel") is StyleBoxTexture, true)
    _check("the button", _panel.turn_button.get_theme_stylebox("normal") is StyleBoxTexture, true)
    _check("the served files", asked.keys(),
        ["/tilesets/parchment-ui/story-sheet.png", "/tilesets/parchment-ui/story-button.png"])
    _done()


func _test_the_words_are_not_markup() -> void:
    _panel._show({"key": "k", "kind": "offer", "title": "T", "text": "[b]So[/b] it reads."})
    _check("shown as written", _words(), ["T", "[b]So[/b] it reads."])
    _panel._show({"key": "k", "kind": "offer", "title": "T", "text": ""})
    _check("no text at all", _words(), ["T", ""])
    _done()


func _test_escape() -> void:
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    key.pressed = true
    _panel.set_story(_story([OFFER]))
    _panel._process(0.1)
    # As the engine sends it: whatever is under the sheet must not get it too.
    root.push_input(key)
    _check("too soon: held, and not passed on", [_panel.visible, root.is_input_handled()], [true, true])
    _now += 1000
    key.echo = true
    root.push_input(key)
    _check("a held key does not turn pages", [_panel.visible, root.is_input_handled()], [true, true])
    key.echo = false
    root.push_input(key)
    _check("Escape is the button", [_panel.visible, _sent, root.is_input_handled()], [false, ["offer:arrival-2"], true])
    key.echo = true
    root.push_input(key)
    _check("still held: it stays here", root.is_input_handled(), true)
    key.echo = false
    key.pressed = false
    root.push_input(key)
    _check("and its release", root.is_input_handled(), true)
    key.pressed = true
    root.push_input(key)
    _check("a new press is for the others", root.is_input_handled(), false)
    _done()


func _test_a_long_page_keeps_its_button() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    _panel.free()
    _open_panel()
    var screen: Vector2 = root.get_visible_rect().size
    for case in [["short", 1, false], ["long", 60, true], ["short again", 1, false]]:
        _panel._show({"key": "k", "kind": "offer", "chapter": "Arrival", "title": "Make Camp",
            "text": "You carry a tent, and the evening is coming on. ".repeat(case[1])})
        for i in 6:
            await process_frame
        var button: Rect2 = _panel.turn_button.get_global_rect()
        _check("%s: the button is on the screen" % case[0], button.end.y <= screen.y and button.position.y >= 0.0, true)
        _check("%s: the sheet too" % case[0], _panel.sheet.size.y <= screen.y, true)
        _check("%s: the words scroll" % case[0], _panel._text.size.y > _panel._text_scroll.size.y + 0.5, case[2])
    # The screen turns twice before the first fit is done: the last one counts.
    _panel._show({"key": "k", "kind": "offer", "title": "T", "text": "You carry a tent. ".repeat(150)})
    var was: Vector2i = root.size
    root.size = Vector2i(was.x, was.y * 2)
    root.size = Vector2i(was.x, was.y * 3 / 4)
    for i in 6:
        await process_frame
    _check("turned twice: the button is on the screen",
        _panel.turn_button.get_global_rect().end.y <= root.get_visible_rect().size.y, true)
    root.size = was
    guard._touch_text = false
    _done()


func _test_keyboard_does_not_reach_the_talk_box() -> void:
    var field := LineEdit.new()
    root.add_child(field)
    field.grab_focus()
    _panel.set_story(_story([FINISH, OFFER]))
    _panel._process(0.1)
    _check("the sheet takes the keyboard away", field.has_focus(), false)
    _turn()
    _check("the next page too", field.has_focus(), false)
    _turn()
    _check("and gives it back", field.has_focus(), true)
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    _panel._show(OFFER)
    _turn()
    _check("not on a touch screen", field.has_focus(), false)
    guard._touch_text = false
    field.grab_focus()
    _panel._show(OFFER)
    _panel.reset()
    _check("nor after a logout", field.has_focus(), false)
    field.free()
    _done()


func _test_menu_row() -> void:
    var menu: Control = load("res://scripts/game_menu.gd").new()
    root.add_child(menu)
    _check("no story: no row", menu.story_row.visible, false)
    menu.set_story(_story([]))
    _check("the open step's name", [menu.story_row.visible, menu._story_text.text], [true, "A Fire of Your Own"])
    var heard := [0]
    menu.story_pressed.connect(func(): heard[0] += 1)
    menu.toggle()
    menu.story_row.pressed.emit()
    _check("it asks for the sheet, and the menu is out of its way", [heard[0], menu.visible], [1, false])
    menu.set_story(_story([], null))
    _check("no open step: no row", menu.story_row.visible, false)
    menu.free()
    _done()


func _test_talk_panel_says_when() -> void:
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    root.add_child(talk)
    talk.refresh_timer.stop()
    talk.http_me.cancel_request()
    _check("nobody has spoken", [talk.talk_is_fresh(), talk.is_writing()], [false, false])
    talk._append_log_line("John Ellis", "Good day.", "speech_npc", true)
    _check("an old line, loaded again", talk.talk_is_fresh(), false)
    talk._append_log_line("John Ellis", "Good day.", "speech_npc")
    _check("a line just now", talk.talk_is_fresh(), true)
    talk._last_line_msec = Time.get_ticks_msec() - talk.TALK_FRESH_MSEC - 1
    _check("a while ago", talk.talk_is_fresh(), false)
    talk.speech_input.text = "Is there st"
    _check("a half-written line", talk.is_writing(), true)
    talk.speech_input.text = " "
    _check("an empty one", talk.is_writing(), false)
    talk.typing = true
    _check("a phone's keyboard is up", talk.is_writing(), true)
    talk.typing = false
    talk.free()
    _done()


func _test_main_holds_it_back() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.camera = load("res://scripts/camera.gd").new()
    var pack := CanvasLayer.new()
    var pack_panel := Control.new()
    pack_panel.visible = false
    pack.add_child(pack_panel)
    main.inventory_panel_layer = pack
    _check("nothing in the way", main._story_must_wait(), false)
    main._set_modal_blocker("interior", true)
    _check("in a room", main._story_must_wait(), false)
    main._set_modal_blocker("door", true)
    _check("another window", main._story_must_wait(), true)
    main._set_modal_blocker("door", false)
    main._pc_sleeping_until = "2026-12-25T12:00:00Z"
    _check("asleep", main._story_must_wait(), true)
    main._pc_sleeping_until = ""
    pack_panel.visible = true
    _check("the pack is open", main._story_must_wait(), true)
    pack_panel.visible = false
    _check("free again", main._story_must_wait(), false)
    main.story_panel_layer = _panel
    main._on_story(_story([OFFER]))
    _panel._process(0.1)
    _check("the story reaches it", _shown(), "offer:arrival-2")
    pack.free()
    main.camera.free()
    main.free()
    _done()
