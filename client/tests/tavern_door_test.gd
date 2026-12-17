extends SceneTree

## Headless harness for the Tavern's front door (LLM-1225): it swings inward for
## whoever goes in or comes out and shuts behind them. Places the Tavern the way
## world.gd does (_place_object, the catalog values migrations LLM-1224 and
## LLM-1225 set) and checks:
##   - the door sheet's box lines up with the building's picture (its one-pixel
##     rim, which the door never changes, matches the picture under it);
##   - the door tile is the asset's door offset from the anchor tile;
##   - a walk that ends on the door tile opens the door as it comes near; a walk
##     past the door, however near, leaves it shut;
##   - someone going in or coming out (an inside change) holds it open a moment,
##     then it shuts;
##   - the door shows the day look or the lit one with the building, and stays
##     over the picture when the building is drawn anew;
##   - driven through the engine frames and world._process (npc_walking, the
##     walk tick, npc_arrived, the inside change), a villager walking in opens
##     it as they come, it stays open through their going in, and shuts; the
##     same coming out;
##   - a Tavern placed anew under the same id while its door stands open
##     starts shut.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/tavern_door_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_box_lines_up_with_the_picture",
    "_test_walk_in_opens_it",
    "_test_going_in_holds_it_open",
    "_test_lit_look_and_redraw",
    "_test_walk_in_and_out_through_the_handlers",
    "_test_a_replacement_starts_shut",
]

## Loaded when the run starts: the script uses the Catalog autoload, which a
## preload at compile time would not find.
var Doors: GDScript

## As migrations LLM-1224-tavern-building and LLM-1225-tavern-door set them.
const TAVERN := "c0931ece-b4ae-4e51-9ba8-a095b7687300"
const SHEET := "res://assets/structures/tavern.png"
const FRAME := Vector2i(352, 400)
const ANCHOR := Vector2(182.0 / 352.0, 310.0 / 400.0)
const DOOR := Vector2i(1, 1)
const AT := Vector2(1520, 656)
const DOOR_TILE_CENTRE := Vector2(1552, 688)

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
    print("\n[tavern_door_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[tavern_door_test] ALL PASS")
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
    catalog.assets[TAVERN] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure", "door_offset_x": DOOR.x, "door_offset_y": DOOR.y,
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


func _setup() -> Array:
    _register()
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    world._place_object({"id": "tavern", "asset_id": TAVERN, "x": AT.x, "y": AT.y, "current_state": "default",
        "tags": ["business", "lodging", "tavern", "hearth"]})
    return [world, events, world.placed_objects["tavern"]]


func _free(world, events) -> void:
    for id in world.placed_npcs:
        world.placed_npcs[id].free()
    events.free()
    world.objects_node.queue_free()
    world.free()


## A villager shown at `pos` on a walk from `start` to `end`.
func _walker(world, id: String, pos: Vector2, start: Vector2, end: Vector2) -> Node2D:
    var person := Node2D.new()
    person.position = pos
    person.set_meta("walking", {"path": [end], "start_pos": start, "started_at_s": 0.0, "speed": 1.0})
    world.placed_npcs[id] = person
    return person


func _holder(tavern: Node2D) -> Node2D:
    return tavern.get_node_or_null(Doors.ART_NODE)


func _shown(tavern: Node2D) -> bool:
    var h := _holder(tavern)
    return h != null and h.visible


## The door's box sits on the picture where the painter cut it: its rim (which
## no step of the swing changes) is the picture's own pixels there, in both
## looks.
func _test_box_lines_up_with_the_picture() -> void:
    var picture: Image = load(SHEET).get_image()
    var doors: Image = load("res://assets/structures/tavern-door.png").get_image()
    var origin := Vector2i(ANCHOR * Vector2(FRAME)) + Vector2i(Doors.TAVERN_DOOR_AT)
    var size := Vector2i(Doors.TAVERN_DOOR_FRAME)
    _check("the door sheet is the steps across, two looks down", doors.get_size(), Vector2i(size.x * Doors.TAVERN_DOOR_STEPS, size.y * 2))
    for row in 2:
        for step in Doors.TAVERN_DOOR_STEPS:
            var mismatched := 0
            for x in size.x:
                for y in size.y:
                    if x != 0 and y != 0 and x != size.x - 1 and y != size.y - 1:
                        continue
                    var door_px := doors.get_pixel(step * size.x + x, row * size.y + y)
                    var house_px := picture.get_pixel(row * FRAME.x + origin.x + x, origin.y + y)
                    if door_px != house_px:
                        mismatched += 1
            _check("look %d step %d: the box's rim is the picture's" % [row, step], mismatched, 0)
    _done()


func _test_walk_in_opens_it() -> void:
    var parts := _setup()
    var world = parts[0]
    var tavern: Node2D = parts[2]
    _check("the door tile's centre", world.building_doors.door_point(tavern), DOOR_TILE_CENTRE)
    # Someone walking past, one tile south of the door: it stays shut.
    var passer := _walker(world, "p", DOOR_TILE_CENTRE + Vector2(0, 32), DOOR_TILE_CENTRE + Vector2(-200, 32), DOOR_TILE_CENTRE + Vector2(200, 32))
    world.building_doors.tick(0.1)
    world.building_doors.tick(1.0)
    _check("a walk past: shut", _shown(tavern), false)
    passer.free()
    world.placed_npcs.erase("p")
    # Someone walking in: shut while far off, opening as they come near.
    var guest := _walker(world, "g", DOOR_TILE_CENTRE + Vector2(-200, 64), DOOR_TILE_CENTRE + Vector2(-200, 64), DOOR_TILE_CENTRE)
    world.building_doors.tick(0.1)
    _check("a walk in, far off: shut", _shown(tavern), false)
    guest.position = DOOR_TILE_CENTRE + Vector2(0, 40)
    world.building_doors.tick(0.1)
    _check("a walk in, near: opening", _shown(tavern), true)
    _check("a walk in, near: part open", world.building_doors.swing_of("tavern") > 0.0 and world.building_doors.swing_of("tavern") < 1.0, true)
    world.building_doors.tick(1.0)
    _check("a walk in: wide open", world.building_doors.swing_of("tavern"), 1.0)
    var art: Sprite2D = _holder(tavern).get_child(0)
    _check("wide open: the last step, the day look", art.region_rect.position, Vector2(2 * Doors.TAVERN_DOOR_FRAME.x, 0))
    # They arrive and the walk is over (hidden inside): it shuts.
    guest.remove_meta("walking")
    world.building_doors.tick(1.0)
    _check("arrived: shut", _shown(tavern), false)
    # Someone coming out: their walk starts on the door tile.
    _walker(world, "o", DOOR_TILE_CENTRE + Vector2(0, 8), DOOR_TILE_CENTRE, DOOR_TILE_CENTRE + Vector2(-200, 64))
    world.building_doors.tick(0.2)
    _check("a walk out: open", _shown(tavern), true)
    _free(world, parts[1])
    _done()


func _test_going_in_holds_it_open() -> void:
    var parts := _setup()
    var world = parts[0]
    var tavern: Node2D = parts[2]
    # The engine puts someone inside the Tavern: the door opens for them.
    var person := Node2D.new()
    person.set_meta("inside_structure_id", "")
    world.placed_npcs["v"] = person
    world.apply_npc_inside_change({"id": "v", "inside": true, "inside_structure_id": "tavern"})
    world.building_doors.tick(0.3)
    _check("gone in: the door opens", _shown(tavern), true)
    world.building_doors.tick(Doors.HOLD + 1.0)
    world.building_doors.tick(1.0)
    _check("after a moment: shut", _shown(tavern), false)
    # And for them coming out.
    world.apply_npc_inside_change({"id": "v", "inside": false, "inside_structure_id": null})
    world.building_doors.tick(0.3)
    _check("come out: the door opens", _shown(tavern), true)
    # Somewhere with no door: nothing.
    world.building_doors.passed("elsewhere")
    _check("no door elsewhere", world.building_doors.swing_of("elsewhere"), 0.0)
    _free(world, parts[1])
    _done()


func _test_lit_look_and_redraw() -> void:
    var parts := _setup()
    var world = parts[0]
    var events = parts[1]
    var tavern: Node2D = parts[2]
    world.building_doors.passed("tavern")
    world.building_doors.tick(1.0)
    world.current_phase = "night"
    world._apply_sky(world.EVENING_END)
    events._on_object_state_changed({"id": "tavern", "state": "lit"})
    world.light_ramps.tick(world.light_ramps.CHANGE_SECONDS)
    world.building_doors.draw(tavern)
    await process_frame
    var holder := _holder(tavern)
    _check("redrawn: the door is still there", holder != null and is_instance_valid(holder) and holder.visible, true)
    var pictures := tavern.get_children().filter(func(c): return c is Sprite2D and not c.is_queued_for_deletion())
    _check("redrawn: one picture", pictures.size(), 1)
    _check("redrawn: the door over the new picture", tavern.get_children().find(holder) > tavern.get_children().find(pictures[0]), true)
    var art: Sprite2D = holder.get_child(0)
    _check("lit: all the way to its lit look", art.get_instance_shader_parameter("lit_level"), 1.0)
    _check("lit: the lit look", art.get_instance_shader_parameter("lit_shift") * art.texture.get_size(), Vector2(0, Doors.TAVERN_DOOR_FRAME.y))
    _free(world, events)
    _done()


const STEP := 1.0 / 30.0
## The door tile, and three tiles south of it, as tile coordinates (unpadded).
const DOOR_T := Vector2i(48, 21)


func _padded(tile: Vector2i) -> Dictionary:
    var api: Node = root.get_node("VillageApi")
    return {"x": api.pad_x + tile.x, "y": api.pad_y + tile.y}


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


## Let `seconds` pass through world._process; whether the door was shown on
## any tick, on every tick, and on the last.
func _pass(world, tavern: Node2D, seconds: float) -> Dictionary:
    var ever := false
    var always := true
    for _i in range(int(round(seconds / STEP))):
        world._walk_clock_override_s += STEP
        world._process(STEP)
        ever = ever or _shown(tavern)
        always = always and _shown(tavern)
    return {"ever": ever, "always": always, "now": _shown(tavern)}


func _test_walk_in_and_out_through_the_handlers() -> void:
    var parts := _setup()
    var world = parts[0]
    var events = parts[1]
    var tavern: Node2D = parts[2]
    world._walk_clock_override_s = 1000.0
    var api: Node = root.get_node("VillageApi")
    var start := DOOR_T + Vector2i(0, 3)
    var v := _villager(world, api.tile_to_world(api.pad_x + start.x, api.pad_y + start.y))
    # In: npc_walking up to the door tile.
    var path := []
    for k in range(3, -1, -1):
        path.append(_padded(DOOR_T + Vector2i(0, k)))
    events._on_npc_walking({"id": "v", "path": path, "attempt_id": 1})
    v.get_meta("walking")["started_at_s"] = world._walk_clock_override_s
    var first := _pass(world, tavern, 0.2)
    _check("walking in, three tiles off: shut", first["ever"], false)
    var coming := _pass(world, tavern, 4.0)
    _check("walking in: the door opened as they came", coming["ever"], true)
    _check("walking in: open as they reach it", coming["now"], true)
    # Arrived: npc_arrived, then the engine puts them inside (hidden).
    events._on_npc_arrived(_padded(DOOR_T).merged({"id": "v", "structure_id": "tavern", "attempt_id": 1}))
    world.apply_npc_inside_change(_padded(DOOR_T).merged({"id": "v", "inside": true, "inside_structure_id": "tavern"}))
    var handoff := _pass(world, tavern, 0.3)
    _check("going in: open on every tick of the handoff", handoff["always"], true)
    var after := _pass(world, tavern, 3.0)
    _check("in: shut behind them", after["now"], false)
    # Out: the engine puts them outside on the door tile, then they walk off.
    world.apply_npc_inside_change(_padded(DOOR_T).merged({"id": "v", "inside": false, "inside_structure_id": ""}))
    var out_path := []
    for k in range(0, 4):
        out_path.append(_padded(DOOR_T + Vector2i(0, k)))
    events._on_npc_walking({"id": "v", "path": out_path, "attempt_id": 2})
    v.get_meta("walking")["started_at_s"] = world._walk_clock_override_s
    var leaving := _pass(world, tavern, 0.3)
    _check("coming out: the door opens", leaving["now"], true)
    var gone := _pass(world, tavern, 5.0)
    _check("out and away: shut", gone["now"], false)
    world.placed_npcs.erase("v")
    v.free()
    _free(world, events)
    _done()


func _test_a_replacement_starts_shut() -> void:
    var parts := _setup()
    var world = parts[0]
    var events = parts[1]
    var old: Node2D = parts[2]
    world.building_doors.passed("tavern")
    world.building_doors.tick(1.0)
    _check("the old Tavern's door stands open", _shown(old), true)
    # A resync places it anew under the same id, the old node not yet freed.
    world._place_object({"id": "tavern", "asset_id": TAVERN, "x": AT.x, "y": AT.y, "current_state": "default",
        "tags": ["business", "lodging", "tavern", "hearth"]})
    var fresh: Node2D = world.placed_objects["tavern"]
    _check("a new node", fresh != old, true)
    world.building_doors.tick(0.1)
    _check("the new Tavern's door starts shut", _shown(fresh), false)
    _check("no swing carried over", world.building_doors.swing_of("tavern"), 0.0)
    old.queue_free()
    _free(world, events)
    _done()
