extends SceneTree

## Headless harness for Joseph's Mill's own building (LLM-1258): its door,
## which runs on the Inn's machinery (building_doors.gd; tavern_door_test.gd
## tests how a door swings for people coming and going), and its water wheel,
## which building_doors.gd draws over the building always. Places the Mill the
## way world.gd does (_place_object, the catalog values migration
## LLM-1258-mill-building sets) and checks what is the Mill's own:
##   - the door's and the wheel's boxes line up with the building's picture
##     (their rims, which neither the door nor the wheel changes, match the
##     picture under them, clear pixels counting as alike), in every row;
##   - the door tile is the asset's door offset from the anchor tile;
##   - the wheel is drawn from the first tick, where the painter cut it, and
##     turns at WHEEL_LEAK with the gate shut while Joseph is out and at
##     WHEEL_RUN with it up while he is in, easing between, in the lit rows at
##     night;
##   - the room's gearing follows the wheel (wheel_step), and the room's entry
##     says so (interior_panel_test.gd drives the gearing sprite itself);
##   - a state change redrawn through the event path keeps the same door and
##     wheel holders over the new picture, the wheel in the lit rows, its
##     phase kept;
##   - a placement replaced under the same id starts its wheel afresh.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/mill_building_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_boxes_line_up_with_the_picture",
    "_test_door_tile",
    "_test_wheel_barely_turns_while_he_is_out",
    "_test_wheel_runs_while_he_is_in",
    "_test_room_gearing_follows_the_wheel",
    "_test_redraw_keeps_door_and_wheel_on_top",
    "_test_a_replaced_placement_starts_its_wheel_afresh",
]

## Loaded when the run starts: the script uses the Catalog autoload, which a
## preload at compile time would not find.
var Doors: GDScript

## As migration LLM-1258-mill-building sets them.
const MILL := "1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61"
const SHEET := "res://assets/structures/mill.png"
const FRAME := Vector2i(312, 312)
const ANCHOR := Vector2(158.0 / 312.0, 239.0 / 312.0)
## The anchor in frame px, whole.
const ANCHOR_PX := Vector2i(158, 239)
const DOOR := Vector2i(1, 1)
const AT := Vector2(2928, -2064)
## The anchor's tile (91, -65) plus the door offset: (92, -64).
const DOOR_TILE_CENTRE := Vector2(2960, -2032)
const MILL_ID := "b6f5fdfb-ca48-492d-978e-55239b8e53a1"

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
    print("\n[mill_building_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[mill_building_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _near(label: String, got: float, want: float, within: float) -> void:
    _checks += 1
    if absf(got - want) <= within:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s (within %s)" % [label, got, want, within])


func _done() -> void:
    _completed[_current] = true


func _register() -> void:
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets[MILL] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure", "door_offset_x": DOOR.x, "door_offset_y": DOOR.y,
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


## A world with the Mill placed in `state`.
func _setup(state: String) -> Array:
    _register()
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    if state == "lit":
        world.current_phase = "night"
        world._apply_sky(world.EVENING_END)
    world._place_object({"id": "mill", "asset_id": MILL, "x": AT.x, "y": AT.y, "current_state": state,
        "tags": ["business", "wholesaler"]})
    return [world, world.placed_objects["mill"]]


func _free(world) -> void:
    for id in world.placed_npcs:
        world.placed_npcs[id].free()
    world.objects_node.queue_free()
    world.free()


## Joseph at work inside the Mill, hidden as world.gd hides him.
func _joseph_in(world) -> Node2D:
    var v := Node2D.new()
    v.position = DOOR_TILE_CENTRE
    v.visible = false
    v.set_meta("inside", true)
    v.set_meta("inside_structure_id", "mill")
    v.set_meta("work_structure_id", "mill")
    world.placed_npcs["joseph"] = v
    return v


## The cell of its sheet the wheel shows: the lit one, where it has gone all the
## way over to its lit look.
func _wheel_cell(mill: Node2D) -> Rect2:
    var holder: Node2D = mill.get_node_or_null(Doors.WHEEL_NODE)
    if holder == null:
        return Rect2()
    var art: Sprite2D = holder.get_child(0)
    var cell := art.region_rect
    if art.material != null and art.get_instance_shader_parameter("lit_level") == 1.0:
        cell.position += art.get_instance_shader_parameter("lit_shift") * art.texture.get_size()
    return cell


## How many of a box's rim pixels, in a sheet's cell, differ from the
## building's picture under it (in the frame `look`).
func _rim_mismatch(cells: Image, cell: Vector2i, size: Vector2i, picture: Image, look: int, origin: Vector2i) -> int:
    var bad := 0
    for x in size.x:
        for y in size.y:
            if x != 0 and y != 0 and x != size.x - 1 and y != size.y - 1:
                continue
            var a := cells.get_pixel(cell.x * size.x + x, cell.y * size.y + y)
            var b := picture.get_pixel(look * FRAME.x + origin.x + x, origin.y + y)
            # Two clear pixels are the same, whatever colour the import's
            # alpha-border fix gave them.
            if a != b and not (a.a == 0.0 and b.a == 0.0):
                bad += 1
    return bad


func _test_boxes_line_up_with_the_picture() -> void:
    var picture: Image = load(SHEET).get_image()
    var door: Dictionary = Doors.door_of(MILL)
    _check("the Mill has a door", door.is_empty(), false)
    _check("its keeper does not hold the door", door.get("keeper_holds", false), false)
    _check("the Mill has a wheel", door.has("wheel"), true)
    var doors: Image = load("res://assets/structures/mill-door.png").get_image()
    var size := Vector2i(Doors.MILL_DOOR_FRAME)
    var origin := ANCHOR_PX + Vector2i(Doors.MILL_DOOR_AT)
    _check("the door sheet is the steps across, two looks down", doors.get_size(), Vector2i(size.x * Doors.MILL_DOOR_STEPS, size.y * 2))
    for row in 2:
        for step in Doors.MILL_DOOR_STEPS:
            _check("door look %d step %d: the box's rim is the picture's" % [row, step],
                _rim_mismatch(doors, Vector2i(step, row), size, picture, row, origin), 0)
    var wheel: Image = load("res://assets/structures/mill-wheel.png").get_image()
    size = Vector2i(Doors.MILL_WHEEL_FRAME)
    origin = ANCHOR_PX + Vector2i(Doors.MILL_WHEEL_AT)
    _check("the wheel sheet is the steps across, four rows down", wheel.get_size(), Vector2i(size.x * Doors.MILL_WHEEL_STEPS, size.y * 4))
    # Rows: the gate up and shut by day, then by night.
    for row in 4:
        for step in Doors.MILL_WHEEL_STEPS:
            _check("wheel row %d step %d: the box's rim is the picture's" % [row, step],
                _rim_mismatch(wheel, Vector2i(step, row), size, picture, row / 2, origin), 0)
    _done()


func _test_door_tile() -> void:
    var parts := _setup("default")
    var world = parts[0]
    var mill: Node2D = parts[1]
    _check("the door tile's centre", world.building_doors.door_point(mill), DOOR_TILE_CENTRE)
    _free(world)
    _done()


func _test_wheel_barely_turns_while_he_is_out() -> void:
    var parts := _setup("default")
    var world = parts[0]
    var mill: Node2D = parts[1]
    world.building_doors.tick(0.0)
    var holder: Node2D = mill.get_node_or_null(Doors.WHEEL_NODE)
    _check("the wheel is drawn from the first tick", holder != null and holder.visible, true)
    if holder != null:
        _check("the wheel is drawn where the painter cut it", (holder.get_child(0) as Sprite2D).position, Doors.MILL_WHEEL_AT)
    _check("Joseph out by day: the gate-shut row", _wheel_cell(mill).position.y, Doors.MILL_WHEEL_FRAME.y)
    for _i in 100:
        world.building_doors.tick(0.1)
    _near("Joseph out: ten seconds turn it WHEEL_LEAK steps a second",
        _wheel_cell(mill).position.x / Doors.MILL_WHEEL_FRAME.x, floorf(10.0 * Doors.WHEEL_LEAK), 1.0)
    _free(world)
    _done()


func _test_wheel_runs_while_he_is_in() -> void:
    var parts := _setup("lit")
    var world = parts[0]
    var mill: Node2D = parts[1]
    var joseph := _joseph_in(world)
    # Joseph already in when the wheel is first seen: it is already running.
    var steps: int = Doors.MILL_WHEEL_STEPS
    var before := 0.0
    var after := 0.0
    world.building_doors.tick(0.0)
    _check("Joseph in at night: the lit gate-up row", _wheel_cell(mill).position.y, 2 * Doors.MILL_WHEEL_FRAME.y)
    before = world.building_doors._wheel_at["mill"]
    world.building_doors.tick(0.5)
    after = world.building_doors._wheel_at["mill"]
    _near("Joseph in: half a second turns it WHEEL_RUN / 2 steps", fposmod(after - before, steps), Doors.WHEEL_RUN * 0.5, 0.01)
    # He goes out: the gate drops at once, the wheel slows over a few seconds.
    joseph.set_meta("inside", false)
    joseph.set_meta("inside_structure_id", "")
    world.building_doors.tick(0.1)
    _check("Joseph gone at night: the lit gate-shut row", _wheel_cell(mill).position.y, 3 * Doors.MILL_WHEEL_FRAME.y)
    _check("Joseph gone: still turning fast at first", world.building_doors._wheel_pace["mill"] > Doors.WHEEL_RUN - 1.0, true)
    for _i in 30:
        world.building_doors.tick(0.1)
    _near("Joseph gone three seconds: down to the leak's pace", world.building_doors._wheel_pace["mill"], Doors.WHEEL_LEAK, 0.001)
    _free(world)
    _done()


func _test_room_gearing_follows_the_wheel() -> void:
    var parts := _setup("default")
    var world = parts[0]
    _joseph_in(world)
    world.building_doors.tick(0.0)
    world.building_doors.tick(0.75)
    var at: float = world.building_doors._wheel_at["mill"]
    _check("the gearing is at the wheel's step", world.building_doors.wheel_step("mill", Doors.MILL_WHEEL_STEPS), int(at))
    _check("a strip of other length: the same part of the cycle", world.building_doors.wheel_step("mill", 8), int(at / 2.0))
    _check("a building with no wheel: step 0", world.building_doors.wheel_step("nowhere", 16), 0)
    var room: Dictionary = InteriorRooms.ROOMS.get(MILL_ID, {})
    _check("the Mill has a room", room.is_empty(), false)
    var turning: Array = room.get("anims", []).filter(func(a): return str(a.get("turns_with", "")) == "wheel")
    _check("its gearing turns with the wheel", turning.size(), 1)
    if turning.size() == 1:
        # The room's strip is one cycle of the wheel, in frames of its own.
        _check("the gearing's strip is a whole cycle of 48 frames", int(turning[0]["frames"]), 48)
    _free(world)
    _done()


func _test_redraw_keeps_door_and_wheel_on_top() -> void:
    _register()
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    world._place_object({"id": "mill", "asset_id": MILL, "x": AT.x, "y": AT.y, "current_state": "default",
        "tags": ["business", "wholesaler"]})
    var mill: Node2D = world.placed_objects["mill"]
    _joseph_in(world)
    world.building_doors.passed("mill")
    world.building_doors.tick(0.0)
    world.building_doors.tick(1.0)
    var wheel: Node2D = mill.get_node_or_null(Doors.WHEEL_NODE)
    var door: Node2D = mill.get_node_or_null(Doors.ART_NODE)
    var at: float = world.building_doors._wheel_at["mill"]
    _check("before: the door is open", door != null and door.visible, true)
    world.current_phase = "night"
    world._apply_sky(world.EVENING_END)
    events._on_object_state_changed({"id": "mill", "state": "lit"})
    world.light_ramps.tick(world.light_ramps.CHANGE_SECONDS)
    world.building_doors.tick(0.0)
    await process_frame
    _check("redrawn: the same wheel holder", mill.get_node_or_null(Doors.WHEEL_NODE) == wheel and is_instance_valid(wheel), true)
    _check("redrawn: the same door holder", mill.get_node_or_null(Doors.ART_NODE) == door and is_instance_valid(door), true)
    var pictures := mill.get_children().filter(func(c): return c is Sprite2D and not c.is_queued_for_deletion())
    _check("redrawn: one picture", pictures.size(), 1)
    if pictures.size() == 1:
        var kids := mill.get_children()
        _check("redrawn: the wheel over the new picture", kids.find(wheel) > kids.find(pictures[0]), true)
        _check("redrawn: the door over the new picture", kids.find(door) > kids.find(pictures[0]), true)
    _check("redrawn: the wheel's phase kept", world.building_doors._wheel_at["mill"], at)
    _check("redrawn at night: the lit gate-up row", _wheel_cell(mill).position.y, 2 * Doors.MILL_WHEEL_FRAME.y)
    world.building_doors.tick(0.1)
    _check("ticked on: still the lit gate-up row", _wheel_cell(mill).position.y, 2 * Doors.MILL_WHEEL_FRAME.y)
    for id in world.placed_npcs:
        world.placed_npcs[id].free()
    events.free()
    world.objects_node.queue_free()
    world.free()
    _done()


## A building node as world.gd's _place_object leaves one, for placed().
func _node(asset: String) -> Node2D:
    var n := Node2D.new()
    n.position = AT
    n.set_meta("object_id", "mill")
    n.set_meta("asset_id", asset)
    n.set_meta("current_state", "default")
    return n


func _test_a_replaced_placement_starts_its_wheel_afresh() -> void:
    _register()
    var world = load("res://scripts/world.gd").new()
    var doors = world.building_doors
    var first := _node(MILL)
    doors.placed(first)
    doors.tick(0.0)
    doors.tick(5.0)
    _check("the first Mill's wheel has turned", doors._wheel_at.get("mill", 0.0) > 0.0, true)
    # Redrawn in place (the same node placed again): the wheel keeps its phase.
    var at: float = doors._wheel_at["mill"]
    doors.placed(first)
    _check("the same node placed again: the phase kept", doors._wheel_at.get("mill", -1.0), at)
    # Replaced under the same id by something with no door, then by a Mill
    # again: no phase survives either change.
    var plain := _node("not-a-door-asset")
    doors.placed(plain)
    _check("replaced by something doorless: no wheel phase left", doors._wheel_at.has("mill"), false)
    _check("replaced by something doorless: no wheel pace left", doors._wheel_pace.has("mill"), false)
    var second := _node(MILL)
    doors.placed(second)
    _check("a Mill again: no phase carried over", doors._wheel_at.has("mill"), false)
    doors.tick(0.0)
    _check("a Mill again: its wheel starts at the first step", doors.wheel_step("mill", Doors.MILL_WHEEL_STEPS), 0)
    for n in [first, plain, second]:
        n.free()
    world.free()
    _done()
