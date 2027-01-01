extends SceneTree

## Headless harness for LLM-1623, the watch hut: a press on it, the walk there, the question,
## the climb, the game, and the three ways down.
##
##   godot --headless --path client --script res://tests/watch_request_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The map and the main script are the real ones without their start
## (fixtures/quiet_world.gd, quiet_main.gd).

const TESTS := ["_test_the_walk", "_test_the_words", "_test_not_over_another_window", "_test_not_on_a_phone", "_test_the_first_watch", "_test_the_first_watch_on_a_phone",
    "_test_up_and_the_game", "_test_down", "_test_fall", "_test_the_engine_takes_them_back", "_test_another_player",
    "_test_who_was_up_before", "_test_refused", "_test_what_it_brought", "_test_lost_answers", "_test_the_engine_starts_anew", "_test_the_front"]
const SHEET := "res://assets/structures/watch-hut.png"
const HUT := "hut"
const AT := Vector2(400, 400)
const ON_HUT := Vector2(400, 300)
const HOME := AT + Vector2(32, 32)

var _failures := 0
var _checks := 0
var _completed := {}
var _world: Node2D = null
var _main: Node = null
var _request: CanvasLayer = null
var _game: Game = null
var _fetch: Fetch = null
var _clock := 0.0


## Stands in for the game's window.
class Game extends CanvasLayer:
    signal closed()
    var waiting := false
    var on := true
    var watch_name := "short"
    var told := []
    var at_its_end := true
    func tell_outcome(words: String) -> bool:
        if at_its_end:
            told.append(words)
        return at_its_end
    func is_on() -> bool:
        return on
    func open() -> void:
        visible = true
    func close() -> void:
        if visible:
            visible = false
            closed.emit()
    func is_waiting() -> bool:
        return waiting
    func pause() -> void:
        pass


## Stands in for the window that fetches the game's pictures: they are here already.
class Fetch extends CanvasLayer:
    var brought := 0
    func bring(_game: String, _title: String, act: Callable) -> void:
        brought += 1
        act.call()
    func close() -> void:
        pass


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("%s is in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _village()
        await call(t)
        _take_down()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.has(t), true)
    print("\n[watch_request_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        print("  FAIL ", label, "\n    got:  ", got, "\n    want: ", want)


func _village() -> void:
    root.get_node("Auth").api_base = "http://127.0.0.1:9"     # nothing answers there
    root.get_node("Auth").authenticated = true
    var catalog := root.get_node("Catalog")
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets["hut"] = {"anchor_x": 83.0 / 184, "anchor_y": 190.0 / 220, "render_scale": 1.0, "category": "watch-huts",
        "states": [{"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": 184, "src_h": 220, "tags": []}]}
    var vp := SubViewport.new()
    vp.size = Vector2i(800, 600)
    root.add_child(vp)
    _world = load("res://tests/fixtures/quiet_world.gd").new()
    vp.add_child(_world)
    if _world.objects_node == null:
        _world.objects_node = Node2D.new()
        _world.add_child(_world.objects_node)
    _world.set_process(false)
    _world.actor_names = {"m": "Moses James"}
    _request = load("res://scripts/watch_request.gd").new()
    root.add_child(_request)
    _game = Game.new()
    _game.visible = false
    _fetch = Fetch.new()
    _main = load("res://tests/fixtures/quiet_main.gd").new()
    root.add_child(_main)
    _main.world = _world
    _main.camera = load("res://scripts/camera.gd").new()
    _main.watch_request_layer = _request
    _main.night_watch_layer = _game
    _main.subgame_window = _fetch
    _main._pc_actor_id = "me"
    # As main.gd joins them.
    _request.accepted.connect(func(hut: String) -> void: _main._post_watch_hut(hut, "play"))
    _game.closed.connect(func() -> void: _main._post_watch_hut(_main._my_watch_hut, "down"))
    _world.watch_hut.climbed.connect(_main._on_hut_climbed)
    _world.watch_hut.left.connect(_main._on_hut_left)
    _clock = 0.0
    _world._walk_clock_override_s = 0.0
    _person("me", HOME)
    _place()


func _take_down() -> void:
    root.get_node("OrientationGuard")._phone = false
    for banner in root.get_node("Toast").ui_panel().get_children():
        root.get_node("Toast")._dismiss(banner)
    _request.free()
    _main.camera.free()
    _main.free()
    _game.free()
    _fetch.free()
    _world.get_viewport().free()


func _person(id: String, at: Vector2) -> Node2D:
    var who := Node2D.new()
    _world.placed_npcs[id] = who
    _world.add_child(who)
    who.position = at
    return who


func _place(watched_by := "", owner := "m") -> void:
    var data := {"id": HUT, "asset_id": "hut", "current_state": "default", "x": AT.x, "y": AT.y, "owner": owner, "tags": ["watch-hut"],
        "has_interior": false, "effective_loiter_offset_x": 1, "effective_loiter_offset_y": 1}
    if watched_by != "":
        data["watched_by"] = watched_by
    _world._place_object(JSON.parse_string(JSON.stringify(data)))


func _me() -> Node2D:
    return _world.placed_npcs["me"]


## What the engine sends.
func _says(move: String, who := "me") -> void:
    _world.apply_watch_hut_changed({"object_id": HUT, "actor_id": who, "move": move})


func _run(seconds: float) -> void:
    for i in int(seconds * 20.0):
        _clock += 0.05
        _world._walk_clock_override_s = _clock
        _world._process(0.05)


func _up() -> void:
    _says("up")
    _run(8.0)


func _said() -> Array:
    return root.get_node("Toast").ui_panel().get_children().map(func(b): return b.find_children("*", "Label", true, false)[0].text)


func _test_the_walk() -> void:
    _me().position = Vector2(48, 48)
    _main._post_pc_move_to_screen(ON_HUT)
    _check("from further off: not yet", [_request.is_open(), _main._pending_look_id], [false, HUT])
    _me().position = HOME
    _main._on_event_npc_arrived("me", HOME.x, HOME.y, "north")
    _check("it opens on arrival", _request.is_open(), true)
    _request.close()
    _main._post_pc_move_to_screen(ON_HUT)
    _check("and at once for somebody beside it", [_request.is_open(), _main.looked], [true, []])
    _completed["_test_the_walk"] = true


func _test_the_words() -> void:
    _main._look_at(HUT)
    _check("whose corn it is, and the pay", _request.words_label.text, _request.ASKED_BY % "Moses James" + "\n\n" + _request.PAY)
    _request.close()
    for owner in ["", "somebody who is gone"]:
        _world.placed_objects[HUT].set_meta("owner", owner)
        _main._look_at(HUT)
        _check("nobody's corn", _request.words_label.text, _request.ASKED + "\n\n" + _request.PAY)
        _request.close()
    _game.waiting = true
    _main._look_at(HUT)
    _check("a watch that waits", _request.words_label.text, _request.WAITING)
    _request.leave_button.pressed.emit()
    _check("not now", [_request.is_open(), _main._watch_hut_asked], [false, ""])
    _completed["_test_the_words"] = true


func _test_not_over_another_window() -> void:
    _main._set_modal_blocker("pay", true)
    _main._look_at(HUT)
    _check("another window is open", _request.is_open(), false)
    _completed["_test_not_over_another_window"] = true


func _test_not_on_a_phone() -> void:
    root.get_node("OrientationGuard")._phone = true
    _main._look_at(HUT)
    _check("it says why", [_request.is_open(), _said()], [false, [_main.NightWatchPanelScript.TOO_SMALL]])
    _completed["_test_not_on_a_phone"] = true


func _at_the_first_watch(yes: bool) -> void:
    _main._on_story({"mission": {"id": "useful-1" if yes else "useful-2"}})


func _test_the_first_watch() -> void:
    _at_the_first_watch(true)
    _check("the story's watch is the short one", _game.watch_name, "first")
    _at_the_first_watch(false)
    _check("the next one is not", _game.watch_name, "short")
    _at_the_first_watch(true)
    _main._on_story({})
    _check("nor without a story", _game.watch_name, "short")
    _completed["_test_the_first_watch"] = true


func _test_the_first_watch_on_a_phone() -> void:
    root.get_node("OrientationGuard")._phone = true
    _at_the_first_watch(true)
    _main._look_at(HUT)
    _check("they are asked, and no pay is promised", [_request.is_open(), _request.words_label.text], [true, _request.ASKED_BY % "Moses James"])
    _request.close()
    _up()
    _check("no game; the watch is over, and then they come down", [_game.visible, _main._watch_hut_asked, _main._watch_hut_next, _said()],
        [false, "over", [[HUT, "down", -1, 0]], [_main.NO_ROOM_FOR_IT]])
    _completed["_test_the_first_watch_on_a_phone"] = true


func _test_up_and_the_game() -> void:
    _main._look_at(HUT)
    _request.watch_button.pressed.emit()
    _check("asked of the engine, no game yet", [_request.is_open(), _main._watch_hut_asked, _game.visible], [false, "play", false])
    _says("up")
    _run(0.3)
    _check("on the way", [_world.watch_hut.is_busy("me"), _world.watch_hut.holder(HUT), _game.visible], [true, "me", false])
    _main._post_pc_move_to_screen(Vector2(50, 50))
    _check("a press does nothing", _main._pc_http_move, null)
    _run(8.0)
    _check("up there", [_me().position, _me().z_index > _world.OBJECT_Z, _world.watch_hut.is_busy("me")], [AT + _world.watch_hut.UP, true, false])
    _check("the game begins, once", [_game.visible, _fetch.brought], [true, 1])
    _completed["_test_up_and_the_game"] = true


func _test_down() -> void:
    _up()
    _game.close()
    _check("closing the game climbs down", _main._watch_hut_asked, "down")
    _says("down")
    _check("free at once for the next one", _world.watch_hut.holder(HUT), "")
    _run(0.3)
    _check("on the ladder", _me().position.y < AT.y and _me().position.y > AT.y + _world.watch_hut.UP.y, true)
    _run(8.0)
    _check("back where the engine has them", [_me().position, _me().z_index, _world.watch_hut.is_busy("me")], [HOME, _world.OBJECT_Z, false])

    # The pictures never came: nothing is open up there. A press brings them down.
    _main._pc_http_watch_hut.cancel_request()
    _main._watch_hut_asked = ""
    _up()
    _game.visible = false
    _main._post_pc_move_to_screen(Vector2(50, 50))
    _check("a press climbs down", [_main._watch_hut_asked, _main._pc_http_move], ["down", null])
    _completed["_test_down"] = true


func _test_fall() -> void:
    _up()
    _says("fell")
    _check("the game is away, and the player reads why", [_game.visible, _said().size()], [false, 1])
    _run(0.3)
    _check("in the air", [_me().rotation != 0.0, _me().position.y > AT.y + _world.watch_hut.UP.y - 20.0], [true, true])
    _run(0.6)
    _check("on the ground, on their side", [_me().position.round(), is_equal_approx(_me().rotation, -PI / 2.0)], [AT + _world.watch_hut.LANDS, true])
    _run(8.0)
    _check("on their feet again, where the engine has them", [_me().position, _me().rotation, _me().z_index], [HOME, 0.0, _world.OBJECT_Z])
    _completed["_test_fall"] = true


func _test_the_engine_takes_them_back() -> void:
    _up()
    _me().position = Vector2(100, 100)
    _run(0.1)
    _check("moved far off: drawn there, until the engine says that they are down", [_me().position, _game.visible, _me().z_index], [Vector2(100, 100), true, _world.OBJECT_Z])
    _says("down")
    _check("then the game is away", [_game.visible, _main._my_watch_hut, _world.watch_hut.holder(HUT), _me().position], [false, "", "", Vector2(100, 100)])
    _main._pc_http_watch_hut.cancel_request() if _main._pc_http_watch_hut != null else null
    _main._watch_hut_asked = ""
    _me().position = HOME
    _up()
    _me().position = HOME + Vector2(32, 0)
    _run(0.1)
    _check("put a step to the side: still up there", [_me().position, _game.visible], [AT + _world.watch_hut.UP, true])
    _says("down")
    _run(8.0)
    _check("and comes down to there", _me().position, HOME + Vector2(32, 0))

    _me().position = HOME
    _says("up")
    _run(0.3)
    _me().set_meta("walking", {"start_pos": HOME, "path": [Vector2(600, 432)], "speed": 10.0, "started_at_s": _clock, "attempt_id": 3})
    _run(0.1)
    _check("a walk of the engine's goes on", [_me().has_meta("walking"), _world.watch_hut.is_busy("me")], [true, false])
    _completed["_test_the_engine_takes_them_back"] = true


func _test_another_player() -> void:
    var ben := _person("ben", AT + Vector2(0, 32))
    _says("up", "ben")
    _run(8.0)
    _check("he is up, and no game opens here", [ben.position, _game.visible], [AT + _world.watch_hut.UP, false])
    _says("fell", "ben")
    _check("nor is it this player who fell", _said(), [])
    _says("up")
    _run(8.0)
    _check("the next one while he still gets up", [_world.watch_hut.holder(HUT), ben.rotation, ben.position], ["me", 0.0, AT + Vector2(0, 32)])
    _completed["_test_another_player"] = true


func _test_who_was_up_before() -> void:
    _world.placed_objects[HUT].free()
    _place("ben")
    _run(0.1)
    _check("not drawn yet", _world.watch_hut.holder(HUT), "ben")
    var ben := _person("ben", AT + Vector2(0, 32))
    _run(0.1)
    _check("drawn up there at once", ben.position, AT + _world.watch_hut.UP)
    _says("down", "ben")
    _run(8.0)
    _check("and comes down to his place", ben.position, AT + Vector2(0, 32))
    _completed["_test_who_was_up_before"] = true


func _test_refused() -> void:
    _main._post_watch_hut(HUT, "play")
    _main._on_watch_hut_answer(HTTPRequest.RESULT_SUCCESS, 422, PackedStringArray(), '{"error": "Somebody is up there already, keeping watch."}'.to_utf8_buffer())
    _check("somebody else is up there", [_said(), _game.visible, _main._watch_hut_asked], [["Somebody is up there already, keeping watch."], false, ""])
    # What is asked meanwhile waits, and is said in its order: the end of a watch brings the pay.
    _main._pc_http_watch_hut.cancel_request()
    _main._post_watch_hut(HUT, "play")
    _main._post_watch_hut(HUT, "over", 12)
    _main._post_watch_hut(HUT, "down")
    _check("one at a time", [_main._watch_hut_asked, _main._watch_hut_next], ["play", [[HUT, "over", 12, 0], [HUT, "down", -1, 0]]])
    _main._pc_http_watch_hut.cancel_request()
    _main._on_watch_hut_answer(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), "{}".to_utf8_buffer())
    _check("then the end", [_main._watch_hut_asked, _main._watch_hut_next], ["over", [[HUT, "down", -1, 0]]])
    _main._pc_http_watch_hut.cancel_request()
    _main._on_watch_hut_answer(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), "{}".to_utf8_buffer())
    _check("then the last", [_main._watch_hut_asked, _main._watch_hut_next], ["down", []])
    _completed["_test_refused"] = true


## Stands in for the talk panel, which reads the purse anew.
class Purse extends CanvasLayer:
    var read := 0
    func _refresh_state() -> void:
        read += 1


func _test_what_it_brought() -> void:
    var purse := Purse.new()
    _main.talk_panel_layer = purse
    var answer := func(moment: String, body: String) -> void:
        _main._watch_hut_asked = moment
        _main._on_watch_hut_answer(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), body.to_utf8_buffer())
    answer.call("over", '{"coins": 6, "baskets": 2, "words": "Moses James hands you 6 coins.\\n2 baskets are gone."}')
    _check("on the card at the end, and the purse is read", [_game.told, _said(), purse.read], [["Moses James hands you 6 coins.\n2 baskets are gone."], [], 1])
    _game.at_its_end = false
    answer.call("over", '{"baskets": 1, "words": "No pay.\\n1 basket is gone."}')
    _check("closed already: over the village, and the purse is as it was", [_game.told.size(), _said(), purse.read], [1, ["No pay. 1 basket is gone."], 1])
    answer.call("over", "{}")
    answer.call("play", '{"words": "not for this"}')
    _check("nothing to say", [_said().size(), purse.read], [1, 1])
    _main.talk_panel_layer = null
    purse.free()
    _completed["_test_what_it_brought"] = true


func _test_lost_answers() -> void:
    var answer := func(code: int) -> void:
        _main._pc_http_watch_hut.cancel_request()
        _main._on_watch_hut_answer(HTTPRequest.RESULT_TIMEOUT if code == 0 else HTTPRequest.RESULT_SUCCESS, code, PackedStringArray(), PackedByteArray())
    _main._post_watch_hut(HUT, "play")
    # Nothing listens at that address, which the request finds out sooner or later: only what
    # `answer` says counts here.
    _main._pc_http_watch_hut.request_completed.disconnect(_main._on_watch_hut_answer)
    _up()
    answer.call(0)
    _check("up there before the answer was lost: the game goes on", [_game.visible, _said()], [true, []])
    # The refusal of another watch: somebody else has the hut. Nothing more is said of it.
    _main._post_watch_hut(HUT, "play")
    _main._post_watch_hut(HUT, "over")
    _world.watch_hut.meet(HUT, "ben")
    answer.call(422)
    _check("refused: the game is away, and no word more", [_game.visible, _main._watch_hut_asked, _main._watch_hut_next], [false, "", []])
    for banner in root.get_node("Toast").ui_panel().get_children():
        banner.free()
    # The end of a watch got lost: it goes again, with its sheaves, before what waits behind it.
    _world.watch_hut.meet(HUT, "me")
    _main._my_watch_hut = HUT
    _game.visible = true
    _game.on = false
    _main.watch_hut_again = 0.05
    var later := func() -> void:
        await create_timer(0.15).timeout
    for then in ["down", "play"]:
        _game.told = []
        _main._post_watch_hut(HUT, "over", 7)
        _main._post_watch_hut(HUT, then)
        answer.call(0)
        _check("lost, and %s waits: nothing overtakes it" % then, [_main._watch_hut_asked, _main._watch_hut_next], ["", [[HUT, "over", 7, 1], [HUT, then, -1, 0]]])
        await later.call()
        _check("said again", [_main._watch_hut_asked, _main._watch_hut_sent], ["over", [HUT, "over", 7, 1]])
        answer.call(503)
        await later.call()
        _main._pc_http_watch_hut.cancel_request()
        _main._on_watch_hut_answer(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), '{"coins": 4, "words": "You get 4 coins."}'.to_utf8_buffer())
        _check("heard at last: the pay, and then %s" % then, [_game.told, _main._watch_hut_asked, _main._watch_hut_next], [["You get 4 coins."], then, []])
        answer.call(200)
        await later.call()
        _check("and that was all after %s" % then, [_main._watch_hut_asked, _main._watch_hut_next], ["", []])

    # A press in the meantime does not overtake it either, and an engine that never answers is
    # not asked for ever.
    _main._post_watch_hut(HUT, "over", 7)
    answer.call(0)
    _main._post_watch_hut(HUT, "down")
    _check("the end first", [_main._watch_hut_asked, _main._watch_hut_next], ["over", [[HUT, "down", -1, 0]]])
    _main._watch_hut_sent[3] = _main.WATCH_OVER_TRIES
    answer.call(0)
    _check("given up", [_main._watch_hut_asked, _main._watch_hut_next], ["down", []])
    answer.call(200)
    await later.call()

    _main._post_watch_hut(HUT, "over", 7)
    _main._post_watch_hut(HUT, "down")
    answer.call(0)
    root.get_node("Auth").authenticated = false
    await later.call()
    _check("logged out: nothing more is said", [_main._watch_hut_asked, _main._watch_hut_next], ["", []])
    root.get_node("Auth").authenticated = true

    # The engine was started anew, and the word of a game that goes on does not reach it.
    _game.on = true
    _game.visible = true
    _main._my_watch_hut = HUT
    _world.watch_hut.meet(HUT, "")
    _main._world_ready_fired = true
    _main._settle_watch_hut()
    answer.call(0)
    _check("the game is still open, and nobody is told to try again", [_game.visible, _said()], [true, []])
    await later.call()
    _check("the hut is asked for again", _main._watch_hut_asked, "play")
    _world.watch_hut.meet(HUT, "ben")
    answer.call(422)
    _check("taken meanwhile: the game is away", [_game.visible, _main._my_watch_hut], [false, ""])
    _completed["_test_lost_answers"] = true


func _test_the_engine_starts_anew() -> void:
    _up()
    _main._watch_hut_asked = ""
    _world.reset_world_state()
    _place()
    _person("me", HOME)
    _main._on_world_ready()
    _check("the game goes on, and the hut is asked for again", [_game.visible, _main._watch_hut_asked], [true, "play"])
    _up()
    _check("up there again", _me().position, AT + _world.watch_hut.UP)

    # The watch was over already: no place up there any more.
    _main._pc_http_watch_hut.cancel_request()
    _main._watch_hut_asked = ""
    _game.on = false
    _world.reset_world_state()
    _place()
    _person("me", HOME)
    _main._on_world_ready()
    _check("a watch that is over is put away", [_game.visible, _main._watch_hut_asked], [false, ""])

    # The page was loaded anew: no game, and the engine still has them up there.
    _game.visible = false
    _main._my_watch_hut = ""
    _main._pc_http_watch_hut.cancel_request()
    _main._watch_hut_asked = ""
    _world.reset_world_state()
    _place("me")
    _person("me", HOME)
    _run(0.1)
    _main._on_world_ready()
    _check("they climb down", _main._watch_hut_asked, "down")
    _completed["_test_the_engine_starts_anew"] = true


func _test_the_front() -> void:
    var fronts := func() -> Array:
        return _world.placed_objects[HUT].get_children().filter(func(c): return c.has_meta("front") and not c.is_queued_for_deletion())
    _check("nobody up there: the hut as it is", fronts.call().size(), 0)
    _up()
    var all: Array = fronts.call()
    _check("one front, over the player", [all.size(), all[0].z_index > _me().z_index], [1, true])
    _check("its picture", all[0].texture.region, Rect2(368, 0, 184, 220))
    _says("down")
    _run(8.0)
    _check("gone with them", fronts.call().size(), 0)
    _completed["_test_the_front"] = true
