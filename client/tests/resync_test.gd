extends SceneTree

## Headless regression for LLM-1201: what a client reads on connecting, or
## connecting again, brings back what only live frames had told it. Runs the real
## load path: raw /api/village/agents rows through world._on_npcs_loaded, and a
## /pc/me answer through main.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/resync_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The scripts are instantiated off-tree via .new() so _ready()/@onready never fire.

const TESTS := [
    "_test_agents_load_brings_back_walk_meal_and_room",
    "_test_pc_me_says_whether_the_player_sleeps",
    "_test_view_goes_to_the_player_after_a_rebuild",
]

var _world: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""

func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = {SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    _world.objects_node = Node2D.new()
    _check_test_list()
    _run_all()
    _world.objects_node.free()
    _world.free()
    _check_all_tests_ran()
    print("\n[resync_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[resync_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        call(t)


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


const SHEET := "/tilesets/test/villager.png"


## A one-sheet sprite in the render subset, its sheet seeded so it builds.
func _sprite() -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    return {"id": "p", "sheet": SHEET, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}


## The VillageApi autoload (its global name does not compile in a --script run).
func _api() -> Node:
    return root.get_node("VillageApi")


func _row(id: String, more: Dictionary) -> Dictionary:
    var row := {"id": id, "display_name": id, "kind": "npc_stateful", "state": "idle", "x": 10, "y": 12,
        "facing": "south", "sprite": _sprite()}
    row.merge(more)
    return row


func _answer(data) -> PackedByteArray:
    return JSON.stringify(data).to_utf8_buffer()


func _test_agents_load_brings_back_walk_meal_and_room() -> void:
    var events = load("res://scripts/event_client.gd").new()
    events.world = _world
    _world.event_client = events
    var tavern := "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
    var rows := [
        _row("walker", {"walk": {"id": "walker", "path": [{"x": 10, "y": 12}, {"x": 13, "y": 12}], "dest_kind": "position", "attempt_id": 7}}),
        _row("eater", {"inside_structure_id": tavern, "meal": {"item": "stew", "structure_id": tavern, "credits": 2}}),
        _row("lodger", {"inside_structure_id": tavern, "room": "bedroom_2"}),
    ]
    _world._on_npcs_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(rows), HTTPRequest.new())

    var walker: Node2D = _world.placed_npcs["walker"]
    _check("on the way", walker.has_meta("walking"), true)
    if walker.has_meta("walking"):
        var walk: Dictionary = walker.get_meta("walking")
        _check("to where the engine says", walk["path"][-1], _api().tile_to_world(13, 12))
        # The arrival frame may have been missed: the walk ends by itself.
        _world._walk_clock_override_s = walk["started_at_s"] + 60.0
        _world._tick_npc_walk(walker)
        _check("and stops there", [walker.has_meta("walking"), walker.position], [false, _api().tile_to_world(13, 12)])
        _world._walk_clock_override_s = -1.0
    _check("nobody else walks", _world.placed_npcs["eater"].has_meta("walking"), false)

    _check("the stew is still on", _world.meal_of("eater", tavern), "stew")
    var ended := {"id": "eater", "item": "stew", "structure_id": tavern}
    _world.apply_npc_meal_ended(ended)
    _check("one need met of two", _world.meal_of("eater", tavern), "stew")
    _world.apply_npc_meal_ended(ended)
    _check("eaten up", _world.meal_of("eater", tavern), "")

    _check("upstairs in their room", _world.placed_npcs["lodger"].get_meta("room", ""), "bedroom_2")
    _check("in the common room", _world.placed_npcs["eater"].has_meta("room"), false)
    _world.event_client = null
    events.free()
    _done()


func _test_pc_me_says_whether_the_player_sleeps() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main._camera_to_pc = false
    var me := {"exists": true, "actor_id": "pc", "sprite_id": "s", "sleeping_until": "2026-12-05T11:00:00Z"}
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    _check("loaded asleep: the sleep screen is up", main._pc_sleeping_until, "2026-12-05T11:00:00Z")
    main._pc_sleep_frame = false  # as a new request does
    me["sleeping_until"] = "2026-12-05T13:00:00Z"
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    _check("woke and slept again while disconnected: the new wake time", main._pc_sleeping_until, "2026-12-05T13:00:00Z")
    main._pc_sleep_frame = false
    main._on_pc_sleep_ended("pc", "manual")
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    _check("woke while the answer was on its way: stays awake", main._pc_sleeping_until, "")
    main._pc_sleep_frame = false
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    main._pc_sleep_frame = false
    me.erase("sleeping_until")
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    _check("woke while disconnected: it is down", main._pc_sleeping_until, "")
    main.free()
    _done()


## What main.gd asks of these on a reconnect, without the loading.
class QuietWorld extends Node2D:
    var pc_actor_id := ""
    var placed_npcs := {}
    var terrain_saver := QuietSaver.new()
    var rebuilds := 0
    var seen_asked := 0

    func reset_world_state() -> void:
        rebuilds += 1

    func reload_terrain() -> void:
        pass

    func load_seen_ground() -> void:
        seen_asked += 1

    func load_objects() -> void:
        pass

    func _load_world_phase() -> void:
        pass


class QuietSaver:
    func restore() -> bool:
        return false


class QuietEditor extends CanvasLayer:
    var active := false

    func _deselect() -> void:
        pass

    func _deselect_npc() -> void:
        pass


class SeenCamera extends Camera2D:
    var modal_open := false
    var went_to: Array[Vector2] = []

    func center_on(at: Vector2) -> void:
        went_to.append(at)


## At login and after every rebuild of the village, once; not on the other /pc/me
## answers, and not while an admin works on the map (LLM-1574).
func _test_view_goes_to_the_player_after_a_rebuild() -> void:
    var main: Node2D = load("res://tests/fixtures/quiet_main.gd").new()
    var world := QuietWorld.new()
    var camera := SeenCamera.new()
    var editor := QuietEditor.new()
    main.world = world
    main.camera = camera
    main.editor = editor
    var me := {"exists": true, "actor_id": "pc", "sprite_id": "s", "x": 142, "y": 161}
    var answer := func() -> void:
        main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), _answer(me))
    var first: Vector2 = _api().tile_to_world(142, 161)
    var second: Vector2 = _api().tile_to_world(120, 150)

    answer.call()
    _check("login: to the player", camera.went_to, [first] as Array[Vector2])
    me["x"] = 120
    me["y"] = 150
    answer.call()
    _check("a later answer: the view stays", camera.went_to, [first] as Array[Vector2])

    main._on_ws_reconnected()
    _check("the village is rebuilt and the player asked for", [world.rebuilds, main.refetches], [1, 1])
    _check("and what ground he has seen", world.seen_asked, 1)
    main._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 502, PackedStringArray(), PackedByteArray())
    _check("the view waits for a good answer", camera.went_to, [first] as Array[Vector2])
    answer.call()
    _check("rebuilt: to where the player is now", camera.went_to, [first, second] as Array[Vector2])
    answer.call()
    _check("once for each rebuild", camera.went_to, [first, second] as Array[Vector2])

    editor.active = true
    main._on_ws_reconnected()
    answer.call()
    _check("in edit mode the view stays", camera.went_to, [first, second] as Array[Vector2])
    editor.active = false
    answer.call()
    _check("and does not jump when edit mode ends", camera.went_to, [first, second] as Array[Vector2])

    main.free()
    world.free()
    camera.free()
    editor.free()
    _done()
