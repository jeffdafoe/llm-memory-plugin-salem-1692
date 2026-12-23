extends SceneTree

## Headless harness for a market stall's side door on the map (LLM-1189): a
## keeper walks between it and the counter without a jump, whichever way the
## engine's word arrives, and it opens for them and shuts behind them. Places a
## stall as world.gd does and drives event_client's handlers in the order the
## engine sends them; the walk runs on world.gd's test clock.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/stall_door_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_coming_in",
    "_test_going_out",
    "_test_a_step_out",
    "_test_the_stall_goes",
    "_test_turned_back",
    "_test_no_walk_to_make",
    "_test_faces_the_customers",
    "_test_a_passer_by",
    "_test_open_door_art",
    "_test_smithy_fire_and_smoke",
]

const KINDS := ["wood", "tiled", "fancy"]
const FRAME := Vector2i(160, 240)
## The Smithy (LLM-1264): its own sheet, a wider frame for the turned booth, on
## the stall's tiles, tagged with its trade as the Blacksmith is.
const SMITHY_FRAME := Vector2i(184, 240)
const TILE := Vector2i(10, 10)          # the stall's anchor tile
const STAND := Vector2(10 * 32 + 16, 9 * 32 + 16)
const DOOR := Vector2(12 * 32 + 16, 9 * 32 + 16)
const STEP := 1.0 / 60.0

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _world = null
var _events = null
var _stall: Node2D = null
var _keeper: Node2D = null


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[stall_door_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[stall_door_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: %s: got %s, want %s" % [_current, label, got, want])


func _done() -> void:
    _completed[_current] = true


## A stall in `state` and a villager at `at`, inside it or not.
func _set_up(state: String, at: Vector2, inside: bool, kind := "wood", condition := "") -> void:
    var catalog: Node = root.get_node("Catalog")
    var smithy := kind == "smithy"
    var sheet: String = "res://assets/structures/smithy.png" if smithy else "res://assets/structures/stall-%s.png" % kind
    var frame := SMITHY_FRAME if smithy else FRAME
    catalog.sheet_cache[sheet] = load(sheet)
    var states := []
    for s in [["open", "occupied"], ["closed", "unoccupied"], ["open-back", "back_layer"], ["closed-back", "back_layer"]]:
        states.append({"state": s[0], "sheet": sheet, "src_x": frame.x * states.size(), "src_y": 0,
            "src_w": frame.x, "src_h": frame.y, "tags": [s[1]]})
    catalog.assets["door-stall"] = {"anchor_x": 76.0 / 184.0 if smithy else 0.4, "anchor_y": 100.0 / 120.0, "render_scale": 1.0,
        "visible_when_inside": true, "stand_offset_x": 0, "stand_offset_y": -1,
        "door_offset_x": 2, "door_offset_y": -1, "states": states}
    _world = load("res://scripts/world.gd").new()
    _world.objects_node = Node2D.new()
    root.add_child(_world.objects_node)
    _events = load("res://scripts/event_client.gd").new()
    _events.world = _world
    _world._place_object({"id": "s1", "asset_id": "door-stall", "x": TILE.x * 32 + 16, "y": TILE.y * 32 + 16,
        "current_state": state, "condition": condition, "tags": ["smithy"] if smithy else []})
    _stall = _world.placed_objects["s1"]
    _keeper = Node2D.new()
    _keeper.position = at
    _keeper.set_meta("facing", "west")
    _keeper.set_meta("inside", inside)
    _keeper.set_meta("inside_structure_id", "s1" if inside else "")
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.sprite_frames = SpriteFrames.new()
    _keeper.add_child(sprite)
    _world.objects_node.add_child(_keeper)
    _world.placed_npcs["k"] = _keeper
    _world._walk_clock_override_s = Time.get_ticks_msec() / 1000.0


func _tear_down() -> void:
    root.get_node("Catalog").assets.erase("door-stall")
    _events.free()
    _world.objects_node.queue_free()
    _world.free()


func _padded(tile: Vector2i) -> Dictionary:
    var api: Node = root.get_node("VillageApi")
    return {"x": api.pad_x + tile.x, "y": api.pad_y + tile.y}


## The engine's npc_walking frame, and the test clock set to its start.
func _walk(tiles: Array, attempt: int) -> void:
    _events._on_npc_walking({"id": "k", "path": tiles.map(_padded), "attempt_id": attempt})
    if _keeper.has_meta("walking"):
        _keeper.get_meta("walking")["started_at_s"] = _world._walk_clock_override_s


func _inside_changed(sid: String, tile: Vector2i) -> void:
    _world.apply_npc_inside_change(_padded(tile).merged({"id": "k", "inside": sid != "", "inside_structure_id": sid}))


func _arrived(sid: String, tile: Vector2i, attempt: int) -> void:
    # By the walk, not its start time: the real clock may not have moved since.
    var was: Dictionary = _keeper.get_meta("walking", {})
    _events._on_npc_arrived(_padded(tile).merged({"id": "k", "structure_id": sid, "attempt_id": attempt}))
    if _keeper.has_meta("walking") and not is_same(_keeper.get_meta("walking"), was):
        _keeper.get_meta("walking")["started_at_s"] = _world._walk_clock_override_s


## Let `seconds` pass. Returns the furthest they moved in one frame, and whether
## the door ever stood wide open.
func _pass(seconds: float) -> Dictionary:
    var most := 0.0
    var wide := false
    for _i in range(int(round(seconds / STEP))):
        var was := _keeper.position
        _world._walk_clock_override_s += STEP
        _world._process(STEP)
        most = maxf(most, was.distance_to(_keeper.position))
        wide = wide or _door_step() % 3 == 2
    return {"most": most, "wide": wide}


## The open door's frame on show, or -1 when it is shut.
func _door_step() -> int:
    var art = _stall.get_meta("back_layer").get_node_or_null("SideDoor")
    return int(art.region_rect.position.x) / 32 if art != null and art.visible else -1


func _drawn_open() -> bool:
    var back: Sprite2D = _stall.get_meta("back_layer").get_child(0)
    return int(back.texture.region.position.x) == FRAME.x * 2


## A frame's step at the fastest walk, in px.
func _stride() -> float:
    return root.get_node("VillageApi").walk_speed_px_per_s() * 1.25 * STEP + 0.01


func _test_coming_in() -> void:
    _set_up("closed", DOOR + Vector2(64, 0), false)
    _walk([TILE + Vector2i(4, -1), TILE + Vector2i(3, -1), TILE + Vector2i(2, -1)], 1)
    var seen := _pass(1.0)
    _check("the door is open before they reach it", seen["wide"], true)
    _check("through the shut booth's dark doorway", _door_step(), 5)
    # The engine is a little ahead of the drawn walk.
    var at := _keeper.position
    _events._on_object_state_changed({"id": "s1", "state": "open"})
    _inside_changed("s1", TILE + Vector2i(2, -1))
    _arrived("s1", TILE + Vector2i(2, -1), 1)
    _check("no jump as the engine puts them inside", _keeper.position, at)
    _check("the stall opens at once", _drawn_open(), true)
    _check("its door still stands open", _door_step(), 2)
    _check("inside", _keeper.get_meta("inside"), true)
    seen = _pass(3.0)
    _check("no jump on the way to the counter", seen["most"] <= _stride(), true)
    _check("at the counter", _keeper.position, STAND)
    _check("standing", _keeper.has_meta("walking"), false)
    _check("the door shut behind them", _door_step(), -1)
    _tear_down()
    _done()


func _test_going_out() -> void:
    _set_up("open", STAND, true)
    var route := []
    for x in range(2, 12):
        route.append(TILE + Vector2i(x, -1))
    _walk(route, 1)
    _check("no jump as they set off", _keeper.position, STAND)
    var seen := _pass(0.66)
    # The engine's first step out: the stall shuts, they are outside.
    _events._on_object_state_changed({"id": "s1", "state": "closed"})
    _inside_changed("", TILE + Vector2i(3, -1))
    _check("the stall is shut, whatever it looks like", _stall.get_meta("current_state"), "closed")
    _check("drawn open while they are inside", _drawn_open(), true)
    var on := _pass(1.2)
    _check("no jump on the way out", maxf(seen["most"], on["most"]) <= _stride(), true)
    _check("the door opens for them", on["wide"], true)
    _check("still drawn open behind them", _drawn_open(), true)
    _pass(1.2)
    _check("the door shut behind them", _door_step(), -1)
    _check("then the stall", _drawn_open(), false)
    # The engine is there after 9 steps of 2/3 s; they have made up the way out.
    _pass(6.0 - 3.06)
    var end := DOOR + Vector2(9 * 32, 0)
    _check("caught up on arrival", _keeper.position.distance_to(end) < 2.0, true)
    _arrived("", TILE + Vector2i(11, -1), 1)
    _check("arrived", _keeper.position, end)
    _tear_down()
    _done()


## The stall deleted while its keeper is on the way out of it.
func _test_the_stall_goes() -> void:
    _set_up("open", STAND, true)
    _walk([TILE + Vector2i(2, -1), TILE + Vector2i(3, -1), TILE + Vector2i(4, -1)], 1)
    _pass(0.3)
    _events._on_object_state_changed({"id": "s1", "state": "closed"})
    _check("held open", _drawn_open(), true)
    _events._on_object_deleted({"id": "s1"})
    _world._process(STEP)
    await process_frame
    await process_frame
    for _i in range(240):
        _world._walk_clock_override_s += STEP
        _world._process(STEP)
    _check("they walk on", _keeper.position, DOOR + Vector2(64, 0))
    _check("nothing held", _world.stall_doors._held.size() + _world.stall_doors._swing.size(), 0)
    _tear_down()
    _done()


## One step out: the engine is there before they are drawn out of the door.
func _test_a_step_out() -> void:
    _set_up("open", STAND, true)
    _walk([TILE + Vector2i(2, -1), TILE + Vector2i(3, -1)], 1)
    _pass(0.66)
    _events._on_object_state_changed({"id": "s1", "state": "closed"})
    _inside_changed("", TILE + Vector2i(3, -1))
    var at := _keeper.position
    _arrived("", TILE + Vector2i(3, -1), 1)
    _check("no jump as the engine arrives", _keeper.position, at)
    _check("still inside", at.x < DOOR.x, true)
    var by_door := false
    var most := 0.0
    for _i in range(150):
        most = maxf(most, _pass(STEP)["most"])
        by_door = by_door or _door_step() % 3 == 2
    _check("the door opens for them", by_door, true)
    _check("no jump", most <= _stride(), true)
    _check("there", _keeper.position, DOOR + Vector2(32, 0))
    _check("standing", _keeper.has_meta("walking"), false)
    _pass(1.0)
    _check("the stall is shut", _drawn_open(), false)
    _tear_down()
    _done()


## Back in before they are out, and stopped on the doorstep.
func _test_turned_back() -> void:
    _set_up("open", STAND, true)
    _walk([TILE + Vector2i(2, -1), TILE + Vector2i(3, -1), TILE + Vector2i(4, -1)], 1)
    _pass(0.6)
    var at := _keeper.position
    _events._on_npc_move_stopped(_padded(TILE + Vector2i(2, -1)).merged({"id": "k", "attempt_id": 1}))
    _check("stopped: no jump", _keeper.position, at)
    _keeper.get_meta("walking")["started_at_s"] = _world._walk_clock_override_s
    _pass(2.0)
    _check("stopped: back at the counter", _keeper.position, STAND)
    _check("stopped: inside", _keeper.get_meta("inside"), true)
    # Off again, and somewhere else a moment later.
    _walk([TILE + Vector2i(2, -1), TILE + Vector2i(3, -1), TILE + Vector2i(4, -1)], 2)
    _pass(0.7)
    at = _keeper.position
    _walk([TILE + Vector2i(3, -1), TILE + Vector2i(3, 0), TILE + Vector2i(3, 1)], 3)
    _check("sent elsewhere: no jump", _keeper.position, at)
    _check("sent elsewhere: still by the door", _keeper.get_meta("walking")["path"][0], DOOR)
    _tear_down()
    _done()


func _test_no_walk_to_make() -> void:
    _set_up("open", STAND, true)
    _walk([TILE + Vector2i(2, -1)], 1)
    _arrived("s1", TILE + Vector2i(2, -1), 1)
    _check("nowhere to go: they stay at the counter", _keeper.position, STAND)
    _check("nowhere to go: standing", _keeper.has_meta("walking"), false)
    _tear_down()
    # Word of a walk that never showed: put at the counter.
    _set_up("closed", DOOR + Vector2(400, 0), false)
    _inside_changed("s1", TILE + Vector2i(2, -1))
    _arrived("s1", TILE + Vector2i(2, -1), 1)
    _check("from far off: at the counter", _keeper.position, STAND)
    _tear_down()
    _done()


## LLM-1481: however they got behind the counter, they face the customers.
func _test_faces_the_customers() -> void:
    # On foot by the door: the last leg goes west.
    _set_up("open", DOOR + Vector2(64, 0), false)
    _give_idles()
    _walk([TILE + Vector2i(4, -1), TILE + Vector2i(3, -1), TILE + Vector2i(2, -1)], 1)
    _pass(1.0)
    _inside_changed("s1", TILE + Vector2i(2, -1))
    _arrived("s1", TILE + Vector2i(2, -1), 1)
    _pass(0.3)
    _check("walking in: the way they go", _keeper.get_meta("facing"), "west")
    _pass(3.0)
    _check("walked in: at the counter", _keeper.position, STAND)
    _check("walked in: to the customers", _looks(), ["south", "south_idle"])
    _tear_down()
    # Put there while drawn far off, walking north.
    _set_up("open", DOOR + Vector2(0, 320), false)
    _give_idles()
    _walk([TILE + Vector2i(2, 9), TILE + Vector2i(2, -1)], 1)
    _pass(0.1)
    _inside_changed("s1", TILE + Vector2i(2, -1))
    _check("far off: walking north till they arrive", _looks(), ["north", "north_walk"])
    _arrived("s1", TILE + Vector2i(2, -1), 1)
    _check("put there: at the counter", _keeper.position, STAND)
    _check("put there: to the customers", _looks(), ["south", "south_idle"])
    _tear_down()
    # There already when the village loads, last saved facing east.
    _set_up("open", DOOR, true)
    _give_idles()
    _keeper.set_meta("facing", "east")
    _world._reapply_stand_offsets_for_inside_npcs()
    _check("on load: to the customers", _looks(), ["south", "south_idle"])
    # Work turns them, and they turn back when it is done.
    _keeper.set_meta("facing", "east")
    _world.play_npc_animation(_keeper, "east", "chop")
    _world._reapply_stand_offsets_for_inside_npcs()
    _check("at work: left to it", _looks(), ["east", "east_chop"])
    _world._apply_activity_animation(_keeper)
    _check("work done: to the customers", _looks(), ["south", "south_idle"])
    # The same work done elsewhere leaves them facing it.
    _keeper.set_meta("inside", false)
    _keeper.set_meta("facing", "east")
    _world.play_npc_animation(_keeper, "east", "chop")
    _world._apply_activity_animation(_keeper)
    _check("work done elsewhere: as they were", _looks(), ["east", "east_idle"])
    _tear_down()
    _done()


func _give_idles() -> void:
    var frames: SpriteFrames = (_keeper.get_node("CharacterSprite") as AnimatedSprite2D).sprite_frames
    for facing in ["north", "south", "east", "west"]:
        for kind in ["idle", "walk", "chop"]:
            frames.add_animation(facing + "_" + kind)
            # An animation with no frame is not played.
            frames.add_frame(facing + "_" + kind, PlaceholderTexture2D.new())


func _looks() -> Array:
    return [_keeper.get_meta("facing"), str((_keeper.get_node("CharacterSprite") as AnimatedSprite2D).animation)]


func _test_a_passer_by() -> void:
    _set_up("open", DOOR + Vector2(32, -64), false)
    _walk([TILE + Vector2i(3, -3), TILE + Vector2i(3, -2), TILE + Vector2i(3, -1), TILE + Vector2i(3, 0), TILE + Vector2i(3, 1)], 1)
    _check("the door stays shut", _pass(2.5)["wide"], false)
    _check("and shut", _door_step(), -1)
    _events._on_object_state_changed({"id": "s1", "state": "closed"})
    _check("the stall shuts at once with nobody in it", _drawn_open(), false)
    _tear_down()
    _done()


## The open door lies over its place in the back picture, on the stall's row for
## its wear: the frame's left column (the post by the door) is the picture's own.
func _test_open_door_art() -> void:
    for kind in KINDS + ["smithy"]:
        for look in [["", 0], ["worn", 1], ["badly_worn", 2]]:
            for state in ["open", "closed"]:
                _set_up(state, DOOR, false, kind, look[0])
                _keeper.set_meta("walking", {"start_pos": DOOR, "path": [DOOR], "speed": 1.0, "started_at_s": 0.0,
                    "doors": [{"stall": "s1", "at": DOOR, "leaving": false}]})
                _world.stall_doors.tick(1.0)
                var back: Node2D = _stall.get_meta("back_layer")
                var art: Sprite2D = back.get_node("SideDoor")
                var picture: Sprite2D = back.get_child(0)
                var label := "%s %s %s" % [kind, look[0], state]
                _check("%s: the frame" % label, art.region_rect.position,
                    Vector2(64 if state == "open" else 160, 96 * look[1]))
                if kind == "smithy":
                    _check("%s: the door's art" % label, art.texture.resource_path, "res://assets/structures/smithy-door.png")
                var door_img: Image = art.texture.get_image()
                var back_img: Image = picture.texture.atlas.get_image()
                var off := 0
                for y in range(96):
                    for x in [0, 31]:
                        var p := Vector2i(art.region_rect.position) + Vector2i(x, y)
                        var q := Vector2i(picture.texture.region.position + art.position - picture.position) + Vector2i(x, y)
                        # Importing recolours clear pixels.
                        var here := door_img.get_pixelv(p)
                        var there := back_img.get_pixelv(q)
                        if here != there and here.a + there.a > 0.0:
                            off += 1
                _check("%s: lies on the picture" % label, off, 0)
                _tear_down()
    _done()


## The Smithy's forge fire, lantern and smoke are its own, where its turned art
## has them: the fire's frames lie on the inside picture (their rim is its own
## pixels), and the chimney smokes from its flue.
func _test_smithy_fire_and_smoke() -> void:
    _set_up("open", STAND, true, "smithy")
    var back: Node2D = _stall.get_meta("back_layer")
    var picture: Sprite2D = back.get_child(0)
    var fire: Sprite2D = null
    var lamp: Node2D = null
    for child in back.get_children():
        if child is Sprite2D and child.texture != null and child.texture.resource_path.ends_with("smithy-fire.png"):
            fire = child
        elif child.get_script() == load("res://scripts/stall_lamp.gd"):
            lamp = child
    _check("the fire is the Smithy's", fire != null, true)
    _check("the lantern hangs", lamp != null, true)
    if fire != null:
        var fire_img: Image = fire.texture.get_image()
        var back_img: Image = picture.texture.atlas.get_image()
        var size := Vector2i(fire.texture.get_size()) / Vector2i(fire.hframes, 1)
        var off := 0
        for y in range(size.y):
            for x in [0, size.x - 1]:
                var p := Vector2i(x, y)
                var q := Vector2i(picture.texture.region.position + fire.position - picture.position) + Vector2i(x, y)
                var here := fire_img.get_pixelv(p)
                var there := back_img.get_pixelv(q)
                if here != there and here.a + there.a > 0.0:
                    off += 1
        _check("the fire lies on the inside picture", off, 0)
    if lamp != null:
        var light: PointLight2D = lamp.light
        _check("the lantern's light is the Smithy's", light.texture.resource_path, "res://assets/structures/smithy-glow.png")
    var smoke: Node2D = _stall.get_node_or_null(_world.CHIMNEY_SMOKE)
    _check("the forge smokes", smoke != null, true)
    if smoke != null:
        _check("from the Smithy's flue", smoke.flue, load("res://scripts/chimney_smoke.gd").SMITHY_FLUE)
    _tear_down()
    _done()
