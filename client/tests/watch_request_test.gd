extends SceneTree

## Headless harness for LLM-1623, the way into the night watch: a press on the corn, its crib
## or the watch hut, the walk there, the question, and the game.
##
##   godot --headless --path client --script res://tests/watch_request_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The map and the main script are the real ones without their start
## (fixtures/quiet_world.gd, quiet_main.gd).

const TESTS := ["_test_what_it_begins_at", "_test_beside_it", "_test_the_walk", "_test_the_words", "_test_the_answer",
    "_test_not_over_another_window", "_test_not_on_a_phone"]
const SHEET := "res://assets/structures/corn-crib.png"
const HUT := "hut"
const AT := Vector2(400, 400)
const ON_HUT := Vector2(400, 360)

var _failures := 0
var _checks := 0
var _completed := {}
var _world: Node2D = null
var _main: Node = null
var _request: CanvasLayer = null


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("%s is in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _village()
        call(t)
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
    var catalog := root.get_node("Catalog")
    catalog.sheet_cache[SHEET] = load(SHEET)
    for kind in [["hut", ["night-watch"]], ["shed", []]]:
        catalog.assets[kind[0]] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0, "category": "prop",
            "states": [{"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": 148, "src_h": 108, "tags": kind[1]}]}
    var vp := SubViewport.new()
    vp.size = Vector2i(800, 600)
    root.add_child(vp)
    _world = load("res://tests/fixtures/quiet_world.gd").new()
    vp.add_child(_world)
    if _world.objects_node == null:
        _world.objects_node = Node2D.new()
        _world.add_child(_world.objects_node)
    _world.actor_names = {"m": "Moses James"}
    _request = load("res://scripts/watch_request.gd").new()
    root.add_child(_request)
    _main = load("res://tests/fixtures/quiet_main.gd").new()
    root.add_child(_main)
    _main.world = _world
    _main.camera = load("res://scripts/camera.gd").new()
    _main.watch_request_layer = _request
    _main._pc_actor_id = "me"
    _world.placed_npcs["me"] = Node2D.new()
    _world.add_child(_world.placed_npcs["me"])
    _stand(AT + Vector2(32, 0))
    _place(HUT, "hut")


func _take_down() -> void:
    root.get_node("OrientationGuard")._phone = false
    _request.free()
    _main.camera.free()
    _main.free()
    _world.get_viewport().free()


func _stand(at: Vector2) -> void:
    _world.placed_npcs["me"].position = at


func _place(id: String, asset: String, owner := "m") -> void:
    _world._place_object(JSON.parse_string(JSON.stringify({"id": id, "asset_id": asset, "current_state": "default",
        "x": AT.x, "y": AT.y, "owner": owner, "has_interior": false, "effective_loiter_offset_x": 0, "effective_loiter_offset_y": 0})))


func _test_what_it_begins_at() -> void:
    _place("shed", "shed")
    _check("the catalog says it", LookSpots.is_watch(_world.placed_objects[HUT]), true)
    _check("another thing", LookSpots.is_watch(_world.placed_objects["shed"]), false)
    _completed["_test_what_it_begins_at"] = true


func _test_beside_it() -> void:
    _main._post_pc_move_to_screen(ON_HUT)
    _check("without a walk and without a look", [_request.is_open(), _main._pc_http_move == null, _main.looked], [true, true, []])
    _completed["_test_beside_it"] = true


func _test_the_walk() -> void:
    _stand(Vector2(48, 48))
    _main._post_pc_move_to_screen(ON_HUT)
    _check("from further off: not yet", [_request.is_open(), _main._pending_look_id], [false, HUT])
    _stand(AT + Vector2(-32, 32))
    _main._on_event_npc_arrived("me", AT.x, AT.y, "north")
    _check("it opens on arrival", _request.is_open(), true)
    _completed["_test_the_walk"] = true


func _test_the_words() -> void:
    _main._look_at(HUT)
    _check("whose corn it is", _request.words_label.text.begins_with("Moses James asks"), true)
    _check("the answers", [_request.watch_button.text, _request.leave_button.text], ["Keep watch", "Not now"])
    _request.close()
    for owner in ["", "somebody who is gone"]:
        _place("other", "hut", owner)
        _main._look_at("other")
        _check("nobody's corn", _request.words_label.text, _request.ASKED)
        _request.close()
    _request.open("Moses James", true)
    _check("a watch that waits", [_request.words_label.text, _request.watch_button.text], [_request.WAITING, "Go on"])
    _completed["_test_the_words"] = true


func _test_the_answer() -> void:
    var yes := [0]
    _request.accepted.connect(func() -> void: yes[0] += 1)
    _main._look_at(HUT)
    _request.leave_button.pressed.emit()
    _check("not now", [_request.is_open(), yes[0]], [false, 0])
    _main._look_at(HUT)
    _request.watch_button.pressed.emit()
    _check("yes: it is away before the game comes", [_request.is_open(), yes[0]], [false, 1])
    _completed["_test_the_answer"] = true


func _test_not_over_another_window() -> void:
    _main._set_modal_blocker("pay", true)
    _main._look_at(HUT)
    _check("another window is open", _request.is_open(), false)
    _completed["_test_not_over_another_window"] = true


func _test_not_on_a_phone() -> void:
    root.get_node("OrientationGuard")._phone = true
    _world.placed_objects[HUT].free()
    _place(HUT, "hut")
    _check("no press for the game", LookSpots.can_look(_world.placed_objects[HUT]), false)
    _main._post_pc_move_to_screen(ON_HUT)
    _check("no question beside it, only the walk", [_request.is_open(), _main._pending_look_id], [false, ""])
    _completed["_test_not_on_a_phone"] = true
