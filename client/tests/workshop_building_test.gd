extends SceneTree

## Headless harness for Lewis's Workshop's own building (LLM-1246): its barn
## doors, which run on the Tavern's and the Inn's machinery (building_doors.gd;
## tavern_door_test.gd tests how a door swings for people coming and going).
## Places the Workshop the way world.gd does (_place_object, the catalog
## values migration LLM-1246-workshop-building sets) and checks what is the
## Workshop's own:
##   - the door sheet's box lines up with the building's picture (its one-pixel
##     rim, which the doors never change, matches the picture under it, clear
##     pixels counting as alike), in both looks;
##   - the door tile is the asset's door offset from the anchor tile, and a walk
##     that ends there throws the doors open, in the lit look at night;
##   - the doors stand open the whole time the Workshop's keeper (a villager
##     whose work_structure_id is it) is inside, and shut once he has gone; a
##     customer inside alone does not hold them; a keeper already inside when
##     the world's snapshot is drawn (no one passing the door) opens them.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/workshop_building_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_box_lines_up_with_the_picture",
    "_test_walk_in_opens_them",
    "_test_open_while_the_keeper_is_in",
    "_test_open_for_a_keeper_in_the_snapshot",
]

## Loaded when the run starts: the script uses the Catalog autoload, which a
## preload at compile time would not find.
var Doors: GDScript

## As migration LLM-1246-workshop-building sets them.
const SHOP := "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"
const SHEET := "res://assets/structures/workshop.png"
const FRAME := Vector2i(304, 256)
const ANCHOR := Vector2(142.0 / 304.0, 180.0 / 256.0)
const DOOR := Vector2i(-1, 1)
const AT := Vector2(2608, 496)
## The anchor's tile (81, 15) plus the door offset: (80, 16).
const DOOR_TILE_CENTRE := Vector2(2576, 528)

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
    print("\n[workshop_building_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[workshop_building_test] ALL PASS")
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
    catalog.assets[SHOP] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure", "door_offset_x": DOOR.x, "door_offset_y": DOOR.y,
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


## A world with the Workshop placed in `state`.
func _setup(state: String) -> Array:
    _register()
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    if state == "lit":
        world.current_phase = "night"
        world._apply_sky(world.EVENING_END)
    world._place_object({"id": "shop", "asset_id": SHOP, "x": AT.x, "y": AT.y, "current_state": state,
        "tags": ["business", "wright"]})
    return [world, world.placed_objects["shop"]]


func _free(world) -> void:
    for id in world.placed_npcs:
        world.placed_npcs[id].free()
    world.objects_node.queue_free()
    world.free()


func _shown(shop: Node2D) -> bool:
    var h: Node2D = shop.get_node_or_null(Doors.ART_NODE)
    return h != null and h.visible


## The doors' box sits on the picture where the painter cut it: its rim (which
## no step of the swing changes) is the picture's own pixels there, in both
## looks.
func _test_box_lines_up_with_the_picture() -> void:
    var picture: Image = load(SHEET).get_image()
    var doors: Image = load("res://assets/structures/workshop-door.png").get_image()
    var door: Dictionary = Doors.door_of(SHOP)
    _check("the Workshop has doors", door.is_empty(), false)
    _check("its keeper holds them open", door.get("keeper_holds", false), true)
    var origin := Vector2i(ANCHOR * Vector2(FRAME)) + Vector2i(Doors.WORKSHOP_DOOR_AT)
    var size := Vector2i(Doors.WORKSHOP_DOOR_FRAME)
    _check("the door sheet is the steps across, two looks down", doors.get_size(), Vector2i(size.x * Doors.WORKSHOP_DOOR_STEPS, size.y * 2))
    for row in 2:
        for step in Doors.WORKSHOP_DOOR_STEPS:
            var mismatched := 0
            for x in size.x:
                for y in size.y:
                    if x != 0 and y != 0 and x != size.x - 1 and y != size.y - 1:
                        continue
                    var a := doors.get_pixel(step * size.x + x, row * size.y + y)
                    var b := picture.get_pixel(row * FRAME.x + origin.x + x, origin.y + y)
                    # Two clear pixels are the same, whatever colour the import's
                    # alpha-border fix gave them (it takes their neighbours', and
                    # the box's rim is mostly open ground).
                    if a != b and not (a.a == 0.0 and b.a == 0.0):
                        mismatched += 1
            _check("look %d step %d: the box's rim is the picture's" % [row, step], mismatched, 0)
    _done()


func _test_walk_in_opens_them() -> void:
    var parts := _setup("lit")
    var world = parts[0]
    var shop: Node2D = parts[1]
    _check("the door tile's centre", world.building_doors.door_point(shop), DOOR_TILE_CENTRE)
    var guest := Node2D.new()
    guest.position = DOOR_TILE_CENTRE + Vector2(0, 40)
    guest.set_meta("walking", {"path": [DOOR_TILE_CENTRE], "start_pos": DOOR_TILE_CENTRE + Vector2(0, 160), "started_at_s": 0.0, "speed": 1.0})
    world.placed_npcs["g"] = guest
    world.building_doors.tick(1.0)
    world.building_doors.tick(1.0)
    var holder: Node2D = shop.get_node_or_null(Doors.ART_NODE)
    _check("a walk in: the doors are shown", holder != null and holder.visible, true)
    _check("a walk in: wide open", world.building_doors.swing_of("shop"), 1.0)
    if holder != null:
        var art: Sprite2D = holder.get_child(0)
        _check("wide open at night: all the way to its lit look", art.get_instance_shader_parameter("lit_level"), 1.0)
        _check("wide open at night: the last step, the lit look",
            art.region_rect.position + art.get_instance_shader_parameter("lit_shift") * art.texture.get_size(),
            Vector2(2 * Doors.WORKSHOP_DOOR_FRAME.x, Doors.WORKSHOP_DOOR_FRAME.y))
        _check("the doors are drawn where the painter cut them", art.position, Doors.WORKSHOP_DOOR_AT)
    _free(world)
    _done()


## Someone inside the Workshop, hidden as world.gd hides them.
func _inside(world, id: String, works_here: bool) -> Node2D:
    var v := Node2D.new()
    v.position = DOOR_TILE_CENTRE
    v.visible = false
    v.set_meta("inside", true)
    v.set_meta("inside_structure_id", "shop")
    v.set_meta("work_structure_id", "shop" if works_here else "elsewhere")
    world.placed_npcs[id] = v
    return v


## Ticks of `seconds` in all; whether the doors were shown on every tick, and
## at the end.
func _ticks(world, shop: Node2D, seconds: float) -> Dictionary:
    var always := true
    for _i in range(int(round(seconds / 0.1))):
        world.building_doors.tick(0.1)
        always = always and _shown(shop)
    return {"always": always, "now": _shown(shop)}


func _test_open_while_the_keeper_is_in() -> void:
    var parts := _setup("default")
    var world = parts[0]
    var shop: Node2D = parts[1]
    # A customer alone inside: the doors stay shut once their hold is over.
    var customer := _inside(world, "c", false)
    world.building_doors.passed("shop")
    _check("a customer alone inside: shut after the hold", _ticks(world, shop, 5.0)["now"], false)
    # Lewis comes in to work: the doors open and stay open as long as he is in.
    var lewis := _inside(world, "lewis", true)
    var _swinging := _ticks(world, shop, 1.0)
    var working := _ticks(world, shop, 60.0)
    _check("the keeper in: open on every tick", working["always"], true)
    _check("the keeper in: wide open", world.building_doors.swing_of("shop"), 1.0)
    # He goes out (outside the engine has him on the door tile, shown): the
    # doors shut once he is gone, though the customer is still in.
    lewis.set_meta("inside", false)
    lewis.set_meta("inside_structure_id", "")
    lewis.visible = true
    lewis.position = DOOR_TILE_CENTRE + Vector2(0, 200)
    _check("the keeper gone: shut", _ticks(world, shop, 5.0)["now"], false)
    world.placed_npcs.erase("c")
    customer.free()
    _free(world)
    _done()


const NPC_SHEET := "/tilesets/test/villager.png"


## A one-sheet sprite in the render subset, its sheet seeded so it builds.
func _sprite() -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    return {"id": "p", "sheet": NPC_SHEET, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}


## Lewis is in his shop when the world is first drawn: the snapshot's row goes
## through VillageApi.normalize_agent and world._render_npc as on login, no
## inside change and no passed() follow, and the doors open and stay open.
func _test_open_for_a_keeper_in_the_snapshot() -> void:
    var parts := _setup("default")
    var world = parts[0]
    var shop: Node2D = parts[1]
    world._npc_sheets = {NPC_SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    var api: Node = root.get_node("VillageApi")
    var row := {"id": "lewis", "display_name": "Lewis Walker", "kind": "npc_stateful", "state": "idle", "x": 80, "y": 16,
        "facing": "south", "inside_structure_id": "shop", "work_structure_id": "shop", "sprite": _sprite()}
    world._render_npc(api.normalize_agent(JSON.parse_string(JSON.stringify(row))))
    _check("Lewis is placed from the snapshot", world.placed_npcs.has("lewis"), true)
    var held := _ticks(world, shop, 30.0)
    _check("Lewis in from the start: the doors open", held["now"], true)
    _check("Lewis in from the start: wide open", world.building_doors.swing_of("shop"), 1.0)
    _free(world)
    _done()
