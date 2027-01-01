extends SceneTree

## Headless harness for the Meeting House building (LLM-1303): its double door in
## the middle of the front, which runs on the Tavern's machinery
## (building_doors.gd; tavern_door_test.gd tests how that behaves). Places the
## Meeting House the way world.gd does (_place_object, the catalog values
## migrations LLM-1303-meeting-house-building and LLM-1711-meeting-house-painting set) and checks what is its own:
##   - the door sheet's box lines up with the building's picture (its one-pixel
##     rim, which the door never changes, matches the picture under it), in
##     both looks;
##   - the door tile is the asset's door offset from the anchor tile, and a walk
##     that ends there opens the door, in the lit look at night;
##   - driven through the engine frames and world._process (npc_walking, the
##     walk tick, npc_arrived, the inside change), a villager walking up the
##     path from the south opens it as they come, it stays open as they go in
##     and shuts; coming out and walking off south opens it and it shuts
##     behind them;
##   - the chimney of its fireplace (LLM-1580) smokes while the fire burns, and not
##     when it has no wood; it stops by itself when the fire has burned down.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/meeting_house_building_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_box_lines_up_with_the_picture",
    "_test_walk_in_opens_it",
    "_test_walk_in_and_out_through_the_handlers",
    "_test_hearth_chimney",
]

const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")
## Loaded when the run starts: the script uses the Catalog autoload, which a
## preload at compile time would not find.
var Doors: GDScript

## As migrations LLM-1303-meeting-house-building and LLM-1711-meeting-house-painting set them.
const HOUSE := "ff72e4d7-9e03-4405-81ab-1304fbd4549e"
const SHEET := "res://assets/structures/meeting_house.png"
const FRAME := Vector2i(484, 570)
const ANCHOR := Vector2(226.0 / 484.0, 488.0 / 570.0)
const DOOR := Vector2i(-1, 1)
const AT := Vector2(560, -1488)
const DOOR_TILE_CENTRE := Vector2(528, -1456)
const NOW := 1796500000.0

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    Doors = load("res://scripts/building_doors.gd")
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[meeting_house_building_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[meeting_house_building_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _register() -> void:
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets[HOUSE] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure", "door_offset_x": DOOR.x, "door_offset_y": DOOR.y,
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


## A world with its engine clock at NOW and the home placed in `state`.
func _setup(state: String, lit_until := "") -> Array:
    _register()
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    if state == "lit":
        world.current_phase = "night"
        world._apply_sky(world.EVENING_END)
    world._engine_clock_unix = NOW
    world._engine_clock_read_ms = Time.get_ticks_msec()
    var data := {"id": "home", "asset_id": HOUSE, "x": AT.x, "y": AT.y, "current_state": state, "tags": []}
    if lit_until != "":
        data["hearth_lit_until"] = lit_until
    world._place_object(data)
    return [world, world.placed_objects["home"]]


func _free(world) -> void:
    for id in world.placed_npcs:
        world.placed_npcs[id].free()
    world.objects_node.queue_free()
    world.free()


## The door's box sits on the picture where the painter cut it: its rim (which
## no step of the swing changes) is the picture's own pixels there, in both
## looks.
func _test_box_lines_up_with_the_picture() -> void:
    var picture: Image = load(SHEET).get_image()
    var doors: Image = load("res://assets/structures/meeting_house-door.png").get_image()
    var door: Dictionary = Doors.door_of(HOUSE)
    _check("the Meeting House has a door", door.is_empty(), false)
    # Rounded: an anchor fraction times the frame can land a hair under the pixel, and Vector2i truncates.
    var origin := Vector2i((ANCHOR * Vector2(FRAME)).round()) + Vector2i(Doors.MEETING_HOUSE_DOOR_AT)
    var size := Vector2i(Doors.MEETING_HOUSE_DOOR_FRAME)
    _check("the door sheet is the steps across, two looks down", doors.get_size(), Vector2i(size.x * Doors.MEETING_HOUSE_DOOR_STEPS, size.y * 2))
    for row in 2:
        for step in Doors.MEETING_HOUSE_DOOR_STEPS:
            var mismatched := 0
            for x in size.x:
                for y in size.y:
                    if x != 0 and y != 0 and x != size.x - 1 and y != size.y - 1:
                        continue
                    if doors.get_pixel(step * size.x + x, row * size.y + y) != picture.get_pixel(row * FRAME.x + origin.x + x, origin.y + y):
                        mismatched += 1
            _check("look %d step %d: the box's rim is the picture's" % [row, step], mismatched, 0)
    _done()


func _test_walk_in_opens_it() -> void:
    var parts := _setup("lit")
    var world = parts[0]
    var house: Node2D = parts[1]
    _check("the door tile's centre", world.building_doors.door_point(house), DOOR_TILE_CENTRE)
    var guest := Node2D.new()
    guest.position = DOOR_TILE_CENTRE + Vector2(0, 40)
    guest.set_meta("walking", {"path": [DOOR_TILE_CENTRE], "start_pos": DOOR_TILE_CENTRE + Vector2(0, 160), "started_at_s": 0.0, "speed": 1.0})
    world.placed_npcs["g"] = guest
    world.building_doors.tick(1.0)
    world.building_doors.tick(1.0)
    var holder: Node2D = house.get_node_or_null(Doors.ART_NODE)
    _check("a walk in: the door is shown", holder != null and holder.visible, true)
    _check("a walk in: wide open", world.building_doors.swing_of("home"), 1.0)
    if holder != null:
        var art: Sprite2D = holder.get_child(0)
        _check("wide open at night: all the way to its lit look", art.get_instance_shader_parameter("lit_level"), 1.0)
        _check("wide open at night: the last step, the lit look",
            art.region_rect.position + art.get_instance_shader_parameter("lit_shift") * art.texture.get_size(),
            Vector2(2 * Doors.MEETING_HOUSE_DOOR_FRAME.x, Doors.MEETING_HOUSE_DOOR_FRAME.y))
        _check("the door is drawn where the painter cut it", art.position, Doors.MEETING_HOUSE_DOOR_AT)
    _free(world)
    _done()


## The chimney of the fireplace (LLM-1580): its smoke leaves at the flue the painter
## gives, while the fire burns. With no wood on it there is none, and none in a village
## whose Meeting House is no hearth.
func _test_hearth_chimney() -> void:
    for case in [["burning", NOW + 3600.0, true], ["burned down", NOW - 3600.0, false], ["no hearth", 0.0, false]]:
        var until: float = case[1]
        var parts := _setup("default", Time.get_datetime_string_from_unix_time(int(until)) + "Z" if until > 0.0 else "")
        var smoke = parts[1].get_node_or_null("HearthSmoke")
        _check(case[0] + ": the chimney is there", smoke != null, true)
        if smoke != null:
            _check(case[0] + ": the flue", smoke.flue, ChimneySmoke.hearth_flue(HOUSE))
            _check(case[0] + ": smoke", smoke.lit, case[2])
            if case[2]:
                # It burns down with nobody telling the client.
                var world = parts[0]
                smoke._process(STEP)
                _check("a puff is up", smoke._puffs.size() > 0, true)
                world._engine_clock_unix = until + 1.0
                world._engine_clock_read_ms = Time.get_ticks_msec()
                smoke._process(STEP)
                _check("burned down since: no more smoke", smoke.lit, false)
                for i in int(smoke.life / STEP) + 30:
                    smoke._process(STEP)
                _check("the last puffs drift off, and it rests", [smoke._puffs.size(), smoke.is_processing()], [0, false])
                # Fed again, as object_hearth_changed does it.
                parts[1].set_meta("hearth_lit_until", until + 3600.0)
                world.sync_hearth_smoke(parts[1])
                _check("fed again: the same chimney smokes", [parts[1].get_node_or_null("HearthSmoke") == smoke, smoke.lit, smoke.is_processing()], [true, true, true])
                smoke._process(STEP)
                _check("fed again: a fresh puff, and it goes on", [smoke._puffs.size(), smoke.lit], [1, true])
        _free(parts[0])
    _check("the Inn keeps its wisp", "cc041321-f924-4204-ad41-0e6688cafb0e" in ChimneySmoke.GOES_OUT, false)
    _done()


const STEP := 1.0 / 30.0
## The door tile, as tile coordinates (unpadded): the anchor's tile (17, -47)
## plus the door offset.
const DOOR_T := Vector2i(16, -46)


func _padded(tile: Vector2i) -> Dictionary:
    var api: Node = root.get_node("VillageApi")
    return {"x": tile.x, "y": tile.y}


## A villager the way the walk code expects one: a sprite to animate.
func _villager(world, at: Vector2) -> Node2D:
    var v := Node2D.new()
    v.position = at
    v.set_meta("facing", "north")
    v.set_meta("inside", false)
    v.set_meta("inside_structure_id", "")
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.sprite_frames = SpriteFrames.new()
    v.add_child(sprite)
    world.objects_node.add_child(v)
    world.placed_npcs["v"] = v
    return v


func _shown(house: Node2D) -> bool:
    var h: Node2D = house.get_node_or_null(Doors.ART_NODE)
    return h != null and h.visible


## Let `seconds` pass through world._process; whether the door was shown on
## any tick, on every tick, and on the last.
func _pass(world, house: Node2D, seconds: float) -> Dictionary:
    var ever := false
    var always := true
    for _i in range(int(round(seconds / STEP))):
        world._walk_clock_override_s += STEP
        world._process(STEP)
        ever = ever or _shown(house)
        always = always and _shown(house)
    return {"ever": ever, "always": always, "now": _shown(house)}


func _test_walk_in_and_out_through_the_handlers() -> void:
    var parts := _setup("default")
    var world = parts[0]
    var house: Node2D = parts[1]
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    world._walk_clock_override_s = 1000.0
    var api: Node = root.get_node("VillageApi")
    _check("the door tile is under the door", api.tile_to_world(DOOR_T.x, DOOR_T.y), DOOR_TILE_CENTRE)
    var start := DOOR_T + Vector2i(0, 3)
    var v := _villager(world, api.tile_to_world(start.x, start.y))
    # In: npc_walking up the path from the south to the door tile.
    var path := []
    for k in range(3, -1, -1):
        path.append(_padded(DOOR_T + Vector2i(0, k)))
    events._on_npc_walking({"id": "v", "path": path, "attempt_id": 1})
    v.get_meta("walking")["started_at_s"] = world._walk_clock_override_s
    var first := _pass(world, house, 0.2)
    _check("walking in, three tiles off: shut", first["ever"], false)
    var coming := _pass(world, house, 4.0)
    _check("walking in: the door opened as they came", coming["ever"], true)
    _check("walking in: open as they reach it", coming["now"], true)
    events._on_npc_arrived(_padded(DOOR_T).merged({"id": "v", "structure_id": "home", "attempt_id": 1}))
    world.apply_npc_inside_change(_padded(DOOR_T).merged({"id": "v", "inside": true, "inside_structure_id": "home"}))
    var handoff := _pass(world, house, 0.3)
    _check("going in: open on every tick of the handoff", handoff["always"], true)
    var after := _pass(world, house, 3.0)
    _check("in: shut behind them", after["now"], false)
    # Out: the engine puts them outside on the door tile, then they walk off south.
    world.apply_npc_inside_change(_padded(DOOR_T).merged({"id": "v", "inside": false, "inside_structure_id": ""}))
    var out_path := []
    for k in range(0, 4):
        out_path.append(_padded(DOOR_T + Vector2i(0, k)))
    events._on_npc_walking({"id": "v", "path": out_path, "attempt_id": 2})
    v.get_meta("walking")["started_at_s"] = world._walk_clock_override_s
    var leaving := _pass(world, house, 0.3)
    _check("coming out: the door opens", leaving["now"], true)
    var gone := _pass(world, house, 5.0)
    _check("out and away: shut", gone["now"], false)
    world.placed_npcs.erase("v")
    v.free()
    events.free()
    _free(world)
    _done()
