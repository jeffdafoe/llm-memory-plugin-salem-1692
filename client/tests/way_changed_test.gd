extends SceneTree

## Headless test for LLM-1583: a walk that goes on by another way, or waits, while
## it is drawn (event_client._on_npc_way_changed). No jump, no way through whoever is
## gone round, and a walker who waits stands.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/way_changed_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_goes_round",
    "_test_drawn_ahead_does_not_turn_back",
    "_test_waits_and_goes_on",
    "_test_old_walk_is_left_alone",
    "_test_far_off_is_put_there",
    "_test_far_behind_comes_by_the_old_way",
]
const NPC := "walker"
const FRAMES := 30

var _events = null
var _world: Node2D = null
var _npc: Node2D = null
var _tile := 0.0
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _events = load("res://scripts/event_client.gd").new()
    _world = load("res://scripts/world.gd").new()
    _world.stall_doors = load("res://scripts/stall_doors.gd").new(_world)
    _events.world = _world
    _tile = float(root.get_node("VillageApi").tile_size)
    for t in TESTS:
        _set_up()
        call(t)
        _world.placed_npcs.clear()
        _npc.free()
        _check("%s ran to its end" % t, _completed.has(t), true)
    for m in get_method_list():
        if String(m["name"]).begins_with("_test_"):
            _check("%s is in TESTS" % m["name"], m["name"] in TESTS, true)
    _events.free()
    _world.free()
    print("\n[way_changed_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _set_up() -> void:
    _npc = Node2D.new()
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.sprite_frames = SpriteFrames.new()
    for facing in ["north", "south", "east", "west"]:
        for kind in ["idle", "walk"]:
            sprite.sprite_frames.add_animation(facing + "_" + kind)
            sprite.sprite_frames.add_frame(facing + "_" + kind, PlaceholderTexture2D.new())
    _npc.add_child(sprite)
    _world.placed_npcs[NPC] = _npc


func _frame(tiles: Array, attempt: int) -> Dictionary:
    return {"id": NPC, "attempt_id": attempt, "path": tiles.map(func(t): return {"x": t.x, "y": t.y})}


func _at(x: float, y: float) -> Vector2:
    var api = root.get_node("VillageApi")
    return api.tile_to_world(0, 0) + Vector2(x, y) * _tile


func _animation() -> String:
    return String((_npc.get_node("CharacterSprite") as AnimatedSprite2D).animation)


## Let `tiles` tiles' worth of time go by. Returns the places drawn on the way.
func _walk_on(tiles: float) -> Array:
    var walk: Dictionary = _npc.get_meta("walking")
    var api = root.get_node("VillageApi")
    var from: float = walk.get("clock", walk["started_at_s"])
    var until: float = from + tiles * _tile / api.walk_speed_px_per_s()
    var places := []
    for i in range(1, FRAMES + 1):
        _world._walk_clock_override_s = lerpf(from, until, float(i) / FRAMES)
        _world._tick_npc_walk(_npc)
        places.append(_npc.position)
    walk["clock"] = until
    return places


func _test_goes_round() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 0), Vector2i(1, 0), Vector2i(2, 0), Vector2i(3, 0), Vector2i(4, 0), Vector2i(5, 0)], 3))
    _walk_on(1.4)
    var before := _npc.position
    # Somebody stands on (3, 0).
    _events._on_npc_way_changed(_frame([Vector2i(1, 1), Vector2i(2, 1), Vector2i(3, 1), Vector2i(4, 1), Vector2i(4, 0), Vector2i(5, 0)], 3))
    _check("no jump when the way changes", _npc.position, before)
    var last := before
    for place in _walk_on(6.5):
        _check("no step of a walk is a jump", last.distance_to(place) < _tile * 0.4, true)
        _check("not through whoever stands there", place.distance_to(_at(3, 0)) > _tile * 0.9, true)
        last = place
    _check("comes to the end", _npc.position, _at(5, 0))
    _completed["_test_goes_round"] = true


## Drawn at 1.8 while the engine has just stepped aside from tile 1.
func _test_drawn_ahead_does_not_turn_back() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 0), Vector2i(1, 0), Vector2i(2, 0), Vector2i(3, 0)], 3))
    _walk_on(1.8)
    var furthest := _npc.position.x
    _events._on_npc_way_changed(_frame([Vector2i(1, 1), Vector2i(2, 1), Vector2i(3, 1), Vector2i(3, 0)], 3))
    for place in _walk_on(2.0):
        _check("goes on forward", place.x >= furthest - 0.01, true)
        furthest = place.x
    _completed["_test_drawn_ahead_does_not_turn_back"] = true


func _test_waits_and_goes_on() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 0), Vector2i(1, 0), Vector2i(2, 0), Vector2i(3, 0)], 3))
    _walk_on(0.6)
    _events._on_npc_way_changed(_frame([Vector2i(1, 0)], 3))
    _walk_on(3.0)
    _check("waits on the tile the engine has them on", _npc.position, _at(1, 0))
    _check("and stands", _animation(), "east_idle")
    _check("the walk is still on", _npc.has_meta("walking"), true)
    _events._on_npc_way_changed(_frame([Vector2i(2, 0), Vector2i(3, 0)], 3))
    _check("walks again", _animation(), "east_walk")
    _walk_on(3.0)
    _check("comes to the end", _npc.position, _at(3, 0))
    _completed["_test_waits_and_goes_on"] = true


func _test_old_walk_is_left_alone() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 0), Vector2i(1, 0), Vector2i(2, 0)], 4))
    var walk: Dictionary = _npc.get_meta("walking")
    _events._on_npc_way_changed(_frame([Vector2i(9, 9), Vector2i(9, 8)], 3))
    _check("a change of the walk before says nothing", _npc.get_meta("walking"), walk)
    _completed["_test_old_walk_is_left_alone"] = true


## Round the corner of a house on (1, 1): straight over would lead through it.
func _test_far_behind_comes_by_the_old_way() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 1), Vector2i(0, 0), Vector2i(1, 0), Vector2i(2, 0), Vector2i(2, 1), Vector2i(2, 2)], 3))
    _walk_on(0.2)
    _events._on_npc_way_changed(_frame([Vector2i(3, 0), Vector2i(3, 1), Vector2i(3, 2)], 3))
    var by_the_way := INF
    for place in _walk_on(7.0):
        _check("not through the house", place.distance_to(_at(1, 1)) > _tile * 0.7, true)
        by_the_way = minf(by_the_way, place.distance_to(_at(1, 0)))
    _check("walks there by the old way, and is not put there", by_the_way < _tile * 0.2, true)
    _check("comes to the end", _npc.position, _at(3, 2))
    _completed["_test_far_behind_comes_by_the_old_way"] = true


func _test_far_off_is_put_there() -> void:
    _events._on_npc_walking(_frame([Vector2i(0, 0), Vector2i(1, 0)], 3))
    _events._on_npc_way_changed(_frame([Vector2i(9, 0), Vector2i(10, 0)], 3))
    _check("put on the way from far off", _npc.position, _at(9, 0))
    _completed["_test_far_off_is_put_there"] = true
