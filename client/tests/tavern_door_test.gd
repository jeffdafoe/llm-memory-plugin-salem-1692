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
##     over the picture when the building is drawn anew.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/tavern_door_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_box_lines_up_with_the_picture",
    "_test_walk_in_opens_it",
    "_test_going_in_holds_it_open",
    "_test_lit_look_and_redraw",
]

## Loaded when the run starts: the script uses the Catalog autoload, which a
## preload at compile time would not find.
var Doors: GDScript

## As migrations LLM-1224-tavern-building and LLM-1225-tavern-door set them.
const TAVERN := "c0931ece-b4ae-4e51-9ba8-a095b7687300"
const SHEET := "res://assets/trees/tavern.png"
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
    var doors: Image = load("res://assets/trees/tavern-door.png").get_image()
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
    events._on_object_state_changed({"id": "tavern", "state": "lit"})
    await process_frame
    var holder := _holder(tavern)
    _check("redrawn: the door is still there", holder != null and is_instance_valid(holder) and holder.visible, true)
    var pictures := tavern.get_children().filter(func(c): return c is Sprite2D and not c.is_queued_for_deletion())
    _check("redrawn: one picture", pictures.size(), 1)
    _check("redrawn: the door over the new picture", tavern.get_children().find(holder) > tavern.get_children().find(pictures[0]), true)
    var art: Sprite2D = holder.get_child(0)
    _check("lit: the lit look", int(art.region_rect.position.y), int(Doors.TAVERN_DOOR_FRAME.y))
    _free(world, events)
    _done()
