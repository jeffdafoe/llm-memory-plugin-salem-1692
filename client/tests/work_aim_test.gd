extends SceneTree

## Headless harness for LLM-743 (client/scripts/work_aim.gd, work_chips.gd): a
## repairer turns toward the work and steps in so the axe lands on its visible
## edge, and each blow throws chips coloured by what is being mended.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/work_aim_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_faces_and_steps_toward_the_work",
    "_test_step_is_capped",
    "_test_never_the_north_chop",
    "_test_inside_the_box_faces_its_centre",
    "_test_no_target_no_aim",
    "_test_strike_point",
    "_test_chip_palette",
    "_test_burst_throws_chips",
    "_test_world_wiring",
    "_test_debris_is_the_mark",
    "_test_reach_is_side_on",
    "_test_world_reach_steps_to_the_bush",
    "_test_world_fells_a_tree_at_the_trunk",
    "_test_world_well_drinkers_step_up_and_queue",
    "_test_well_walk_back_then_map_walk",
    "_test_map_walk_then_well_clears",
    "_test_well_redrink_during_walk_back",
    "_test_aims_at_the_wood_not_the_box",
    "_test_wood_texels",
    "_test_world_chops_a_diagonal_log",
]

## The aim and its points, apart from any rig's art.
const SCALE := 2.0
const MAX_STEP := 48.0
const STRIKE := {"south": Vector2(0.0, 11.5), "east": Vector2(31.5, -16.0), "west": Vector2(-31.5, -16.0), "north": Vector2(3.0, -37.5)}
const REACH := {"east": Vector2(10.5, -15.0), "west": Vector2(-10.5, -15.0)}

var _aim = null
var _chips = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _aim = load("res://scripts/work_aim.gd")
    _chips = load("res://scripts/work_chips.gd")
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[work_aim_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[work_aim_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## The live complaint: the work off to one side, and the axe swung the other
## way from a tile off. Each side picks its own facing and closes the gap.
func _test_faces_and_steps_toward_the_work() -> void:
    var feet := Vector2.ZERO
    # East strike lands at (63, -32); the box's near edge is 100, bite 4.
    var east: Dictionary = _aim.aim(feet, Rect2(100, -60, 40, 60), SCALE, MAX_STEP, STRIKE)
    _check("work to the east: face east", east.get("facing"), "east")
    _check("work to the east: step in to its edge", east.get("step"), Vector2(41, 0))
    var west: Dictionary = _aim.aim(feet, Rect2(-140, -60, 40, 60), SCALE, MAX_STEP, STRIKE)
    _check("work to the west: face west", west.get("facing"), "west")
    _check("work to the west: step in to its edge", west.get("step"), Vector2(-41, 0))
    # South strike lands at (0, 23); the box starts at 30.
    var south: Dictionary = _aim.aim(feet, Rect2(-20, 30, 40, 30), SCALE, MAX_STEP, STRIKE)
    _check("work below: face south", south.get("facing"), "south")
    _check("work below: step down to it", south.get("step"), Vector2(0, 11))
    # North strike lands at (6, -75); the box ends at -100.
    var north: Dictionary = _aim.aim(feet, Rect2(-20, -140, 40, 40), SCALE, MAX_STEP, STRIKE)
    # LLM-747: never the north chop — a side swing steps up to it. East strike
    # (63,-32) to the box's corner (16,-104) is (-47,-72), capped.
    _check("work above: a side swing, not north", north.get("facing"), "east")
    _check("work above: step up to it, capped", (north.get("step") as Vector2).is_equal_approx(Vector2(-47, -72).limit_length(MAX_STEP)), true)
    _done()


func _test_step_is_capped() -> void:
    var far: Dictionary = _aim.aim(Vector2.ZERO, Rect2(300, -60, 40, 60), SCALE, MAX_STEP, STRIKE)
    _check("far work: still faces it", far.get("facing"), "east")
    _check("far work: step capped", far.get("step"), Vector2(MAX_STEP, 0))
    _done()


## Standing within a big sprite's box (behind a building) every strike lands;
## the facing that points at the box's centre wins and nothing steps.
func _test_inside_the_box_faces_its_centre() -> void:
    var inside: Dictionary = _aim.aim(Vector2.ZERO, Rect2(-200, -300, 400, 320), SCALE, MAX_STEP, STRIKE)
    # Every side strike lands; north is never aimed, so the first side wins.
    _check("inside: a side swing", inside.get("facing"), "east")
    _check("inside: no step", inside.get("step"), Vector2.ZERO)
    _done()


func _test_no_target_no_aim() -> void:
    _check("empty rect: no aim", _aim.aim(Vector2.ZERO, Rect2(), SCALE, MAX_STEP, STRIKE), {})
    _check("flat rect: no aim", _aim.aim(Vector2.ZERO, Rect2(10, 10, 0, 20), SCALE, MAX_STEP, STRIKE), {})
    # A box smaller than the bite aims at its centre.
    var tiny: Dictionary = _aim.aim(Vector2.ZERO, Rect2(98, -26, 6, 6), SCALE, MAX_STEP, STRIKE)
    _check("tiny box: lands on its centre", _aim.strike_point(Vector2.ZERO, tiny["step"], tiny["facing"], SCALE, STRIKE), Vector2(101, -23))
    _done()


func _test_strike_point() -> void:
    _check("strike point: feet + step + strike at scale",
        _aim.strike_point(Vector2(10, 20), Vector2(5, 0), "east", SCALE, STRIKE), Vector2(10 + 5 + 63, 20 - 32))
    _check("strike point: unknown facing is the stepped feet",
        _aim.strike_point(Vector2(10, 20), Vector2(5, 0), "up", SCALE, STRIKE), Vector2(15, 20))
    _done()


func _test_chip_palette() -> void:
    var tree: Array = _chips.palette("Fallen Maple Old maple")
    _check("tree: bark", tree.has(_chips.BARK[0]), true)
    _check("tree: leaf", tree.has(_chips.LEAF[0]), true)
    var well: Array = _chips.palette("Well by the Mill")
    _check("well: stone", well.has(_chips.STONE[0]), true)
    _check("well: wood", well.has(_chips.WOOD[0]), true)
    for name in ["White Ash", "Paper Birch", "Chestnut", "Hemlock", "Red Oak"]:
        _check("%s: bark" % name, _chips.palette(name).has(_chips.BARK[0]), true)
    _check("fence: wood only", _chips.palette("North fence"), _chips.WOOD)
    _check("unknown: wood", _chips.palette(""), _chips.WOOD)
    _done()


func _test_burst_throws_chips() -> void:
    var node = _chips.new()
    node.burst(_chips.WOOD, Vector2(-1, 0))
    _check("burst: COUNT chips", node._chips.size(), _chips.COUNT)
    var all_up := true
    for chip in node._chips:
        if (chip["vel"] as Vector2).y >= 0.0:
            all_up = false
    _check("burst: every chip starts upward", all_up, true)
    node.burst([], Vector2(-1, 0))
    _check("burst: no colours adds nothing", node._chips.size(), _chips.COUNT)
    node.free()
    _done()


const Villager = preload("res://tests/villager_fixture.gd")
## Where a villager's sprite stands over its feet.
const BASE := -SalemRig.GROUND


func _villager() -> PaperDoll:
    var doll := PaperDoll.new()
    doll.setup(Villager.sprite(), Villager.sheets())
    doll.name = "CharacterSprite"
    doll.position = BASE
    return doll


## world.gd end to end. A repairer drawn before the object it works keeps its
## stand and throws no chips, then turns and steps in when the object appears;
## a capped step short of a distant object throws no chips, one that reaches
## does; the end of the work steps back to the exact stand, and a return cut
## short by new work still steps from the original stand.
func _test_world_wiring() -> void:
    var world = load("res://scripts/world.gd").new()
    var doll := _villager()
    var npc := Node2D.new()
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["n1"] = npc
    # Frozen: only _strike() reaches the strike frame, so chips are counted exactly.
    doll.speed_scale = 0.0
    npc.set_meta("facing", "south")
    npc.set_meta("source_activity_kind", "repair")
    npc.set_meta("source_activity_object_id", "t1")

    world._apply_activity_animation(npc)
    _check("no target yet: keeps the walk's facing", doll.animation, &"south_chop")
    _check("no target yet: no step", doll.has_meta("work_base"), false)
    npc.set_meta("facing", "north")
    world._apply_activity_animation(npc)
    _check("no target, walked north: a side swing, not the north chop", doll.animation, &"east_chop")
    _strike(doll)
    _check("no target yet: no chips", _chip_count(npc), 0)

    # A 40x40 sprite drawn only in its bottom-right 10x10, anchored at
    # (0.5, 0.85): at (140, 0) the drawn part is (150,-4)-(160,6).
    var img := Image.create(40, 40, false, Image.FORMAT_RGBA8)
    img.fill_rect(Rect2i(30, 30, 10, 10), Color.WHITE)
    # Placed through the real render path, which re-aims whoever works it.
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache["test://work-target"] = ImageTexture.create_from_image(img)
    catalog.assets["test-work-target"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://work-target", "src_x": 0, "src_y": 0, "src_w": 40, "src_h": 40}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "t1", "asset_id": "test-work-target", "x": 140.0, "y": 0.0})
    var target: Node2D = world.placed_objects.get("t1", null)
    _check("object placed", target != null, true)
    _check("visible rect: cut to the drawn pixels", world.object_visible_rect(target), Rect2(150, -4, 10, 10))
    _check("object appears: turned east", npc.get_meta("facing"), "east")
    _check("object appears: chopping east", doll.animation, &"east_chop")
    _check("stand kept for the step back", doll.get_meta("work_base", Vector2.INF), BASE)
    await create_timer(0.35).timeout
    _check("far object: step capped", doll.position.is_equal_approx(BASE + Vector2(128.5, 13).limit_length(48)), true)
    _strike(doll)
    _check("far object: the capped swing falls short, no chips", _chip_count(npc), 0)

    # Drawn part now (50,-4)-(60,6): the east strike (25.5,-13) steps (28.5,13).
    target.position = Vector2(40, 0)
    world._reaim_work_on("t1")
    await create_timer(0.35).timeout
    var near := BASE + Vector2(28.5, 13)
    _check("near object: stepped all the way", doll.position.is_equal_approx(near), true)
    _strike(doll)
    _check("near object: the blow throws chips", _chip_count(npc), 1)

    npc.set_meta("source_activity_kind", "")
    world._apply_activity_animation(npc)
    _check("work done: idle", doll.animation, &"east_idle")
    await create_timer(0.35).timeout
    _check("work done: back on the stand", doll.position.is_equal_approx(BASE), true)
    _check("work done: stand forgotten", doll.has_meta("work_base"), false)

    # Step in, start back, and take the work up again halfway home: the step
    # is measured from the original stand, not from where the sprite was.
    npc.set_meta("source_activity_kind", "repair")
    world._apply_activity_animation(npc)
    await create_timer(0.35).timeout
    npc.set_meta("source_activity_kind", "")
    world._apply_activity_animation(npc)
    await create_timer(0.1).timeout
    npc.set_meta("source_activity_kind", "repair")
    world._apply_activity_animation(npc)
    _check("cut-short return: stand unchanged", doll.get_meta("work_base", Vector2.INF), BASE)
    await create_timer(0.35).timeout
    _check("cut-short return: no double step", doll.position.is_equal_approx(near), true)

    # A sprite swap while stepped in (the real _swap_npc_sprite path): the new
    # sprite's stand is its own anchor, nothing stale rides over from the old
    # one, and it steps in exactly once.
    world._npc_sheets = Villager.sheets()
    world._swap_npc_sprite("n1", Villager.sprite())
    var swapped: AnimatedSprite2D = npc.get_node("CharacterSprite")
    _check("swap: a new sprite", swapped != doll, true)
    _check("swap: stand is the new sprite's anchor", (swapped.get_meta("work_base", Vector2.INF) as Vector2).is_equal_approx(BASE), true)
    _check("swap: still chopping east", swapped.animation, &"east_chop")
    await create_timer(0.35).timeout
    _check("swap: stepped in once", swapped.position.is_equal_approx(BASE + Vector2(28.5, 13)), true)

    npc.queue_free()
    world.objects_node.free()
    catalog.assets.erase("test-work-target")
    catalog.sheet_cache.erase("test://work-target")
    world.free()
    _done()


## Run the chop to its strike frame.
func _strike(doll: AnimatedSprite2D) -> void:
    doll.frame = 1
    doll.frame = _aim.STRIKE_FRAME


func _chip_count(npc: Node2D) -> int:
    var n := 0
    for child in npc.get_children():
        if child.get_script() == _chips and not child.is_queued_for_deletion():
            n += 1
    return n


## LLM-1239: a log lying corner to corner leaves its box's bottom-left corner
## empty ground. A worker below that corner aimed at the box struck the ground;
## aimed at the wood, the blow lands on a drawn point.
func _test_aims_at_the_wood_not_the_box() -> void:
    var box := Rect2(-60, -100, 120, 80)
    # The log: from the box's top-left corner to its bottom-right.
    var wood := PackedVector2Array()
    for i in 31:
        wood.append(Vector2(-56 + 4 * i, -96 + 2.4 * i))
    var feet := Vector2(-40, 0)
    var by_box: Dictionary = _aim.aim(feet, box, SCALE, 1000.0, STRIKE)
    var at_box: Vector2 = _aim.strike_point(feet, by_box["step"], by_box["facing"], SCALE, STRIKE)
    _check("box aim: lands off the wood", _aim.nearest(at_box, wood).distance_to(at_box) > 10.0, true)
    var by_wood: Dictionary = _aim.aim(feet, box, SCALE, 1000.0, STRIKE, _aim.AIM_FACINGS, wood)
    var at_wood: Vector2 = _aim.strike_point(feet, by_wood["step"], by_wood["facing"], SCALE, STRIKE)
    _check("wood aim: lands on a drawn point", wood.has(at_wood.round()) or _aim.nearest(at_wood, wood).distance_to(at_wood) < 0.01, true)
    _check("no wood: the box aim", _aim.aim(feet, box, SCALE, 1000.0, STRIKE, _aim.AIM_FACINGS, PackedVector2Array()), by_box)
    _done()


func _test_wood_texels() -> void:
    var img := Image.create(10, 10, false, Image.FORMAT_RGBA8)
    _check("nothing drawn: no texels", _aim.wood_texels(_aim.drawing(img), 1).size(), 0)
    img.fill_rect(Rect2i(2, 2, 6, 6), Color.WHITE)
    _check("inset 0: every drawn texel", _aim.wood_texels(_aim.drawing(img), 0).size(), 36)
    var inner: PackedVector2Array = _aim.wood_texels(_aim.drawing(img), 1)
    _check("inset 1: one texel in from the edge", inner.size(), 16)
    _check("inset 1: starts one in", inner[0], Vector2(3, 3))
    var line := Image.create(10, 10, false, Image.FORMAT_RGBA8)
    line.fill_rect(Rect2i(0, 4, 10, 1), Color.WHITE)
    _check("thinner than the inset: the drawn texels", _aim.wood_texels(_aim.drawing(line), 2).size(), 10)
    # A one-texel anti-diagonal: no grid of rows and columns may skip it.
    var diagonal := Image.create(101, 101, false, Image.FORMAT_RGBA8)
    for x in 101:
        diagonal.set_pixel(x, 100 - x, Color.WHITE)
    var across: PackedVector2Array = _aim.wood_texels(_aim.drawing(diagonal), 1)
    _check("anti-diagonal: every texel", across.size(), 101)
    # Cut to 20 points, still spread along the whole line.
    var cut: PackedVector2Array = _aim.wood_texels(_aim.drawing(diagonal), 1, 20)
    _check("anti-diagonal cut: at most 20", cut.size() <= 20 and cut.size() > 0, true)
    var lo := INF
    var hi := -INF
    for p in cut:
        _check("anti-diagonal cut: on the line", p.x + p.y, 100.0)
        lo = minf(lo, p.x)
        hi = maxf(hi, p.x)
    _check("anti-diagonal cut: from one end", lo < 10.0, true)
    _check("anti-diagonal cut: to the other", hi > 90.0, true)
    _check("no budget: no points", _aim.thin(across, 0).size(), 0)
    var solid := Image.create(65, 125, false, Image.FORMAT_RGBA8)
    solid.fill(Color.WHITE)
    _check("big drawing: WOOD_POINTS at most", _aim.wood_texels(_aim.drawing(solid), 0).size() <= _aim.WOOD_POINTS, true)
    # The drawing reads any format's alpha.
    var rgb := Image.create(4, 4, false, Image.FORMAT_LA8)
    rgb.set_pixel(1, 2, Color(1, 1, 1, 1))
    var d: Dictionary = _aim.drawing(rgb)
    _check("drawing: a drawn texel", _aim.on_drawing(d, Vector2(1, 2)), true)
    _check("drawing: its far corner", _aim.on_drawing(d, Vector2(1.99, 2.99)), true)
    _check("drawing: half a texel off", _aim.on_drawing(d, Vector2(0.5, 2.5)), false)
    _done()


## world.gd end to end on a diagonal log: the worker stands below the empty
## corner of its box; the blow lands on the drawn band and throws chips.
func _test_world_chops_a_diagonal_log() -> void:
    var world = load("res://scripts/world.gd").new()
    var catalog: Node = root.get_node("Catalog")
    # A 60x40 sprite: a band 6 texels thick from top-left to bottom-right.
    var img := Image.create(60, 40, false, Image.FORMAT_RGBA8)
    for x in 60:
        var y := int(x * 34.0 / 60.0)
        img.fill_rect(Rect2i(x, y, 1, 6), Color.WHITE)
    catalog.sheet_cache["test://log"] = ImageTexture.create_from_image(img)
    catalog.assets["test-log"] = {"anchor_x": 0.5, "anchor_y": 0.5, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://log", "src_x": 0, "src_y": 0, "src_w": 60, "src_h": 40}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "log", "asset_id": "test-log", "x": 0.0, "y": 0.0})
    var log_node: Node2D = world.placed_objects["log"]
    var wood: PackedVector2Array = world.object_map_wood(log_node)
    _check("wood: read off the texture", wood.is_empty(), false)
    _check("wood: inside the visible rect", world.object_map_rect(log_node).has_point(wood[0]), true)

    var doll := _villager()
    doll.speed_scale = 0.0
    var npc := Node2D.new()
    # Below the box's empty bottom-left corner (the box is (-30,-20)-(30,20)).
    npc.position = Vector2(-22, 34)
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["n1"] = npc
    npc.set_meta("facing", "south")
    npc.set_meta("source_activity_kind", "repair")
    npc.set_meta("source_activity_object_id", "log")
    world._apply_activity_animation(npc)
    await create_timer(0.35).timeout
    var facing := str(npc.get_meta("facing"))
    var step: Vector2 = doll.position - (doll.get_meta("work_base", doll.position) as Vector2)
    var at: Vector2 = npc.position + _aim.strike_point(Vector2.ZERO, step, facing, doll.scale.x, _aim.strike_points(doll))
    var tx := int(floor(at.x + 30))
    var ty := int(floor(at.y + 20))
    var on_band := tx >= 0 and tx < 60 and ty >= 0 and ty < 40 and img.get_pixel(tx, ty).a > 0.0
    _check("the blow lands on the drawn band", on_band, true)
    _strike(doll)
    _check("the blow on the wood throws chips", _chip_count(npc), 1)
    # A blow in the box but off the band (one px above it, where a tolerance
    # around the nearest drawn point still took it) does not land; on the
    # band it does. Column 30 of the band is texel rows 17..22; the sprite's
    # texel (0, 0) is at map (-30, -20).
    var band := Vector2(30.5, 17.5) + Vector2(-30, -20)
    _check("blow on the band lands", world._blow_lands(log_node, band), true)
    _check("blow one px off the band misses", world._blow_lands(log_node, band + Vector2(0, -1)), false)
    _check("blow in the box's empty corner misses", world._blow_lands(log_node, Vector2(-25, 15)), false)
    # A frame that draws nothing takes no blow, though its rect is all there is.
    catalog.sheet_cache["test://bare"] = ImageTexture.create_from_image(Image.create(20, 20, false, Image.FORMAT_RGBA8))
    catalog.assets["test-bare"] = {"anchor_x": 0.5, "anchor_y": 0.5, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://bare", "src_x": 0, "src_y": 0, "src_w": 20, "src_h": 20}]}
    world._place_object({"id": "bare", "asset_id": "test-bare", "x": 200.0, "y": 0.0})
    _check("blank frame: no wood", world.object_map_wood(world.placed_objects["bare"]).is_empty(), true)
    _check("blank frame: a blow in its rect misses", world._blow_lands(world.placed_objects["bare"], Vector2(200, 0)), false)
    catalog.assets.erase("test-bare")
    catalog.sheet_cache.erase("test://bare")

    npc.queue_free()
    world.objects_node.free()
    catalog.assets.erase("test-log")
    catalog.sheet_cache.erase("test://log")
    world.free()
    _done()


## A damaged business: the swing's mark is its debris overlay (attached to the
## building, so drawn relative to it), not the building's nearest edge; the
## overlay arriving after the worker re-aims them; chips fly as branches for
## storm debris and only when the blow lands on the debris.
func _test_debris_is_the_mark() -> void:
    var world = load("res://scripts/world.gd").new()
    var catalog: Node = root.get_node("Catalog")
    var solid := func(w: int, h: int) -> ImageTexture:
        var img := Image.create(w, h, false, Image.FORMAT_RGBA8)
        img.fill(Color.WHITE)
        return ImageTexture.create_from_image(img)
    catalog.sheet_cache["test://biz"] = solid.call(200, 100)
    catalog.sheet_cache["test://debris"] = solid.call(20, 20)
    catalog.assets["test-biz"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://biz", "src_x": 0, "src_y": 0, "src_w": 200, "src_h": 100}]}
    catalog.assets["test-debris"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "storm", "sheet": "test://debris", "src_x": 0, "src_y": 0, "src_w": 20, "src_h": 20}]}
    world.objects_node = Node2D.new()

    var doll := _villager()
    doll.speed_scale = 0.0
    var npc := Node2D.new()
    npc.position = Vector2(240, 30)
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["n1"] = npc
    npc.set_meta("facing", "south")
    npc.set_meta("source_activity_kind", "repair")
    npc.set_meta("source_activity_object_id", "biz")

    # The building: (200,-85)-(400,15). The worker below its front edge.
    world._place_object({"id": "biz", "asset_id": "test-biz", "x": 300.0, "y": 0.0})
    world._apply_activity_animation(npc)
    _check("no debris yet: the building is the mark", world._work_target(npc), world.placed_objects["biz"])

    # The debris, attached at the building's anchor: drawn at (290,-17)-(310,3).
    world._place_object({"id": "deb", "asset_id": "test-debris", "x": 300.0, "y": 0.0,
        "attached_to": "biz", "tags": ["debris"], "current_state": "storm"})
    var debris: Node2D = world.placed_objects["deb"]
    _check("debris: drawn as the building's child", debris.get_parent(), world.placed_objects["biz"])
    _check("debris: map rect adds the building's position", world.object_map_rect(debris), Rect2(290, -17, 20, 20))
    _check("debris arrives: it is the mark", world._work_target(npc), debris)
    _check("debris arrives: faces it", npc.get_meta("facing"), "east")
    await create_timer(0.35).timeout
    # East strike from (240,30) lands at (265.5,17); the debris's wood is its
    # texels 4 in from the edge, (294..305, -13..-2) (a texel's far edge is one
    # in from the box's).
    _check("debris arrives: stepped onto it", doll.position.is_equal_approx(BASE + Vector2(28.5, -19)), true)
    _strike(doll)
    var chips: Array = []
    for child in npc.get_children():
        if child.get_script() == _chips:
            chips.append(child)
    _check("blow on the debris: chips", chips.size(), 1)
    var has_leaf := false
    for chip in chips[0]._chips if chips.size() > 0 else []:
        if _chips.LEAF.has(chip["color"]) or _chips.BARK.has(chip["color"]):
            has_leaf = true
    _check("storm debris: branch chips", has_leaf, true)
    _check("worn debris reads as boards", world._work_target_name(_named_debris("worn")), "boards")
    _check("storm debris reads as branch", world._work_target_name(_named_debris("storm")), "branch")

    npc.queue_free()
    world.objects_node.free()
    for key in ["test-biz", "test-debris"]:
        catalog.assets.erase(key)
    for key in ["test://biz", "test://debris"]:
        catalog.sheet_cache.erase(key)
    world.free()
    _done()


func _named_debris(state: String) -> Node2D:
    var n := Node2D.new()
    n.set_meta("tags", ["debris"])
    n.set_meta("current_state", state)
    n.queue_free()
    return n


## A bush gather reaches side-on: the hands (21,-30 at scale 2) step to the
## bush's near edge, and a bush above or below still gets an east or west reach.
func _test_reach_is_side_on() -> void:
    var east: Dictionary = _aim.aim(Vector2.ZERO, Rect2(60, -40, 30, 40), SCALE, MAX_STEP, REACH, _aim.REACH_FACINGS)
    _check("bush to the east: reach east", east.get("facing"), "east")
    _check("bush to the east: hands to its edge", east.get("step"), Vector2(43, 0))
    var west: Dictionary = _aim.aim(Vector2.ZERO, Rect2(-90, -40, 30, 40), SCALE, MAX_STEP, REACH, _aim.REACH_FACINGS)
    _check("bush to the west: reach west", west.get("facing"), "west")
    _check("bush to the west: hands to its edge", west.get("step"), Vector2(-43, 0))
    var facings := {}
    for gx in range(-4, 5):
        for gy in range(-4, 5):
            var aim: Dictionary = _aim.aim(Vector2.ZERO, Rect2(gx * 40 - 10, gy * 40 - 10, 20, 20), SCALE, MAX_STEP, REACH, _aim.REACH_FACINGS)
            facings[aim.get("facing", "")] = true
    _check("every bush position: east or west only", facings.keys().all(func(f): return f in ["east", "west"]), true)
    _check("the axe turns to the work below", _aim.aim(Vector2.ZERO, Rect2(-20, 30, 40, 30), SCALE, MAX_STEP, STRIKE).get("facing"), "south")
    _check("reach mirrored west in the rig", PaperDoll.rig_animations().has("west_reach"), true)
    _done()


## world.gd end to end: Ezekiel's complaint. A gatherer a tile off a berry bush
## turns to it, reaches, and steps in so the hands land on it; done, he steps
## back to his stand.
## A forest tree (LLM-1527) is felled with the axe, and the blow lands on the
## trunk, though the crown hangs nearer to the man.
func _test_world_fells_a_tree_at_the_trunk() -> void:
    var world = load("res://scripts/world.gd").new()
    var doll := _villager()
    var npc := Node2D.new()
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["n1"] = npc
    npc.set_meta("facing", "south")
    npc.set_meta("source_activity_kind", "harvest")
    npc.set_meta("source_activity_object_id", "t1")

    # A tree 200 px wide, drawn whole, its foot 60 px to the east of the man.
    var img := Image.create(200, 200, false, Image.FORMAT_RGBA8)
    img.fill(Color.WHITE)
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache["test://oak"] = ImageTexture.create_from_image(img)
    catalog.assets["test-oak"] = {"anchor_x": 0.5, "anchor_y": 0.93, "render_scale": 1.0, "category": "tree",
        "states": [{"state": "growth-4", "sheet": "test://oak", "src_x": 0, "src_y": 0, "src_w": 200, "src_h": 200}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "t1", "asset_id": "test-oak", "x": 60.0, "y": 0.0, "current_state": "growth-4",
        "refreshes": [{"attribute": "", "gather_item": "log"}]})
    _check("felling: the axe swings east", doll.animation, &"east_chop")
    var aim: Dictionary = world._work_aim(npc, doll)
    var hit: Vector2 = _aim.strike_point(npc.position, aim.get("step", Vector2.ZERO), "east", doll.scale.x, _aim.strike_points(doll))
    _check("felling: the blow is on the trunk", Rect2(50, -44, 20, 40).has_point(hit), true)

    npc.queue_free()
    world.objects_node.free()
    catalog.assets.erase("test-oak")
    catalog.sheet_cache.erase("test://oak")
    world.free()
    _done()


func _test_world_reach_steps_to_the_bush() -> void:
    var world = load("res://scripts/world.gd").new()
    var doll := _villager()
    var npc := Node2D.new()
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["n1"] = npc
    npc.set_meta("facing", "south")
    npc.set_meta("source_activity_kind", "harvest")
    npc.set_meta("source_activity_object_id", "b1")

    # A 40x40 bush drawn whole, anchored at (0.5, 0.85): at (-80, 0) it is
    # (-100,-34)-(-60,6), inset (-96,-30)-(-64,2).
    var img := Image.create(40, 40, false, Image.FORMAT_RGBA8)
    img.fill(Color.WHITE)
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache["test://bush"] = ImageTexture.create_from_image(img)
    catalog.assets["test-bush"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://bush", "src_x": 0, "src_y": 0, "src_w": 40, "src_h": 40}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "b1", "asset_id": "test-bush", "x": -80.0, "y": 0.0,
        "refreshes": [{"attribute": "", "gather_item": "raspberries"}]})
    _check("bush placed", world.placed_objects.has("b1"), true)
    _check("bush appears: reaching west", doll.animation, &"west_reach")
    _check("bush appears: turned west", npc.get_meta("facing"), "west")
    await create_timer(0.35).timeout
    # West hands at (-18.5,-41) land on the wood's corner (-65,-30).
    _check("stepped in: hands on the bush", doll.position.is_equal_approx(BASE + Vector2(-46.5, 11)), true)

    npc.set_meta("source_activity_kind", "")
    world._apply_activity_animation(npc)
    _check("gather done: idle", doll.animation, &"west_idle")
    await create_timer(0.35).timeout
    _check("gather done: back on the stand", doll.position.is_equal_approx(BASE), true)

    npc.queue_free()
    world.objects_node.free()
    catalog.assets.erase("test-bush")
    catalog.sheet_cache.erase("test://bush")
    world.free()
    _done()


## LLM-747: whatever side the work is on, the aim is never the north chop.
func _test_never_the_north_chop() -> void:
    var north_picks := 0
    for gx in range(-4, 5):
        for gy in range(-4, 5):
            var aim: Dictionary = _aim.aim(Vector2.ZERO, Rect2(gx * 40 - 10, gy * 40 - 10, 20, 20), SCALE, MAX_STEP, STRIKE)
            if aim.get("facing", "") == "north":
                north_picks += 1
    _check("no target position picks the north chop", north_picks, 0)
    _done()


## world.gd end to end: each drinker at a well has a place of their own round it
## (WellBucket.PLACES), kept while they drink and free again once they stop.
func _test_world_well_drinkers_step_up_and_queue() -> void:
    var world = load("res://scripts/world.gd").new()
    var people := []
    for at in [Vector2(0, 64), Vector2(0, 96)]:
        var doll := _villager()
        var npc := Node2D.new()
        npc.position = at
        npc.add_child(doll)
        root.add_child(npc)
        npc.set_meta("facing", "south")
        people.append(npc)
    world.placed_npcs["front"] = people[0]
    world.placed_npcs["back"] = people[1]
    var front: AnimatedSprite2D = people[0].get_node("CharacterSprite")
    var back: AnimatedSprite2D = people[1].get_node("CharacterSprite")

    # A painted 96x160 well drawn whole at 1x, anchored at (0.5, 0.85): at
    # (0, 0) its art is (-48,-136)-(48,24), the places beside
    # it (47, -7) and (-47, -7). Off the map (objects_node is off the tree), so no
    # bucket comes up and nobody hauls: both drink.
    var img := Image.create(96, 160, false, Image.FORMAT_RGBA8)
    img.fill(Color.WHITE)
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache["test://well"] = ImageTexture.create_from_image(img)
    catalog.assets["test-well"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://well", "src_x": 0, "src_y": 0, "src_w": 96, "src_h": 160}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "w1", "asset_id": "test-well", "x": 0.0, "y": 0.0, "display_name": "Well",
        "refreshes": [{"attribute": "thirst", "gather_item": ""}, {"attribute": "", "gather_item": "water"}]})
    for npc in people:
        npc.set_meta("source_activity_kind", "refresh")
        npc.set_meta("source_activity_object_id", "w1")
        world._apply_activity_animation(npc)
    _check("the first stands beside it", front.animation, &"west_kneel")
    _check("the second on the other side", back.animation, &"east_kneel")
    await create_timer(0.35).timeout
    _check("first: in their place", front.position.is_equal_approx(BASE + Vector2(47, -7) - people[0].position), true)
    _check("second: in theirs", back.position.is_equal_approx(BASE + Vector2(-47, -7) - people[1].position), true)

    # Both places taken: the next waits, looking at the well.
    var third := Node2D.new()
    var doll := _villager()
    third.add_child(doll)
    third.position = Vector2(0, 64)
    root.add_child(third)
    world.placed_npcs["third"] = third
    third.set_meta("source_activity_kind", "refresh")
    third.set_meta("source_activity_object_id", "w1")
    world._apply_activity_animation(third)
    _check("both taken: waits, looking at the well", doll.animation, &"north_idle")

    # The first is done: back where they stood, and the one waiting takes over.
    # LLM-1231: the way back from their place (47,-71 off their tile, ~85 px) is
    # walked at walking speed, not eased in WORK_STEP_TIME.
    people[0].set_meta("source_activity_kind", "")
    people[0].set_meta("source_activity_object_id", "")
    world._apply_activity_animation(people[0])
    _check("one freed: the next drinks there", doll.animation, &"west_kneel")
    _check("first done: walks back", front.animation, &"south_walk")
    await create_timer(0.35).timeout
    _check("first done: not slid back", front.position.distance_to(BASE) > 50.0, true)
    # A re-apply on the way (a reaim, a sprite swap) keeps the walk going.
    world._apply_activity_animation(people[0])
    _check("first done: still walking", front.animation, &"south_walk")
    await create_timer(1.6).timeout
    _check("first done: back on their tile", front.position.is_equal_approx(BASE), true)
    _check("first done: stands there", front.animation, &"south_idle")
    _check("first done: no stand offset left", front.has_meta("work_base"), false)

    # Removed, not cleared: a place comes free all the same.
    people[0].set_meta("source_activity_kind", "refresh")
    people[0].set_meta("source_activity_object_id", "w1")
    world._apply_activity_animation(people[0])
    _check("first again: waits now", str(front.animation).ends_with("_idle"), true)
    world.remove_npc_by_id("third")
    _check("one removed: the next drinks", front.animation, &"west_kneel")
    people[0].queue_free()

    people[1].queue_free()
    world.objects_node.free()
    catalog.assets.erase("test-well")
    catalog.sheet_cache.erase("test://well")
    world.free()
    _done()


## LLM-1231 rig: one villager drinking at a well, driven through the real
## movement path (event_client's npc_walking / npc_arrived handlers). She stands
## on the village's tile (0,2), world (16,80); the well's art at (0,0) puts her place beside
## it at (47,-7), so her drawn sprite is stepped (31,-87) off her tile. Off the
## map (objects_node is off the tree), so she steps there rather than walking.
const DRINK_STEP := Vector2(31, -87)

## The village's tile (x, 2) as the engine sends it, counted from the map's corner.
func _her_row(x: int) -> Dictionary:
    var api: Node = root.get_node("VillageApi")
    return {"x": api.pad_x + x, "y": api.pad_y + 2}

func _well_drinker_rig() -> Dictionary:
    var world = load("res://scripts/world.gd").new()
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    var doll := _villager()
    var npc := Node2D.new()
    npc.position = root.get_node("VillageApi").tile_to_world(_her_row(0)["x"], _her_row(0)["y"])
    npc.add_child(doll)
    root.add_child(npc)
    world.placed_npcs["d1"] = npc
    npc.set_meta("facing", "south")
    var img := Image.create(96, 160, false, Image.FORMAT_RGBA8)
    img.fill(Color.WHITE)
    var catalog: Node = root.get_node("Catalog")
    catalog.sheet_cache["test://well"] = ImageTexture.create_from_image(img)
    catalog.assets["test-well"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0,
        "states": [{"state": "default", "sheet": "test://well", "src_x": 0, "src_y": 0, "src_w": 96, "src_h": 160}]}
    world.objects_node = Node2D.new()
    world._place_object({"id": "w1", "asset_id": "test-well", "x": 0.0, "y": 0.0, "display_name": "Well",
        "refreshes": [{"attribute": "thirst", "gather_item": ""}, {"attribute": "", "gather_item": "water"}]})
    _start_drink(world, npc)
    return {"world": world, "events": events, "npc": npc, "doll": doll}

func _start_drink(world, npc: Node2D) -> void:
    npc.set_meta("source_activity_kind", "refresh")
    npc.set_meta("source_activity_object_id", "w1")
    world._apply_activity_animation(npc)

func _end_drink(world, npc: Node2D) -> void:
    npc.set_meta("source_activity_kind", "")
    npc.set_meta("source_activity_object_id", "")
    world._apply_activity_animation(npc)

## Two tiles east from her tile, as the engine sends a walk.
func _walk_east(events) -> void:
    events._on_npc_walking({"id": "d1", "path": [_her_row(0), _her_row(1), _her_row(2)]})

## Move the map walk's clock to `seconds` into the walk and tick it once.
func _tick_walk(world, npc: Node2D, seconds: float) -> void:
    world._walk_clock_override_s = float(npc.get_meta("walking")["started_at_s"]) + seconds
    world._tick_npc_walk(npc)

func _free_well_rig(rig: Dictionary) -> void:
    rig["npc"].queue_free()
    rig["events"].free()
    rig["world"].objects_node.free()
    rig["world"].free()
    var catalog: Node = root.get_node("Catalog")
    catalog.assets.erase("test-well")
    catalog.sheet_cache.erase("test://well")

## The drink ends and she starts back; then the engine sends her off on a map
## walk. The map walk takes the sprite over: its facing and walk animation, the
## way back cut to the short ease, no flag left; on arrival she stands idle.
func _test_well_walk_back_then_map_walk() -> void:
    var rig := _well_drinker_rig()
    var world = rig["world"]
    var npc: Node2D = rig["npc"]
    var doll: AnimatedSprite2D = rig["doll"]
    await create_timer(0.35).timeout
    _check("drinking in her place", doll.position.is_equal_approx(BASE + DRINK_STEP), true)
    _end_drink(world, npc)
    _check("done: walks back", doll.animation, &"south_walk")
    await create_timer(0.3).timeout
    _walk_east(rig["events"])
    _check("map walk: its own facing", doll.animation, &"east_walk")
    _check("map walk: the way back given up", doll.has_meta("well_walk_back"), false)
    await create_timer(0.35).timeout
    _tick_walk(world, npc, 0.5)
    _check("map walk: still walking east", doll.animation, &"east_walk")
    _check("map walk: sprite back on the container", doll.position.is_equal_approx(BASE), true)
    _check("map walk: no stand offset left", doll.has_meta("work_base"), false)
    # The old walk back's end never comes to stand her up mid-walk.
    await create_timer(2.0).timeout
    _check("map walk: not stood up by the old walk back", doll.animation, &"east_walk")
    _tick_walk(world, npc, 5.0)
    rig["events"]._on_npc_arrived({"id": "d1"}.merged(_her_row(2)))
    _check("arrived: idle", doll.animation, &"east_idle")
    _check("arrived: on the container", doll.position.is_equal_approx(BASE), true)
    _check("arrived: no flag", doll.has_meta("well_walk_back"), false)
    world._walk_clock_override_s = -1.0
    _free_well_rig(rig)
    _done()

## The engine sends the map walk first and closes the drink after it: she
## never turns back toward her tile; the map walk's facing and animation hold,
## and the step off her tile eases away.
func _test_map_walk_then_well_clears() -> void:
    var rig := _well_drinker_rig()
    var world = rig["world"]
    var npc: Node2D = rig["npc"]
    var doll: AnimatedSprite2D = rig["doll"]
    await create_timer(0.35).timeout
    _walk_east(rig["events"])
    _check("map walk: walking east", doll.animation, &"east_walk")
    _end_drink(world, npc)
    _check("drink closed: still the map walk", doll.animation, &"east_walk")
    _check("drink closed: no walk back", doll.has_meta("well_walk_back"), false)
    _check("drink closed: facing kept", npc.get_meta("facing"), "east")
    await create_timer(0.35).timeout
    _tick_walk(world, npc, 0.5)
    _check("map walk: sprite back on the container", doll.position.is_equal_approx(BASE), true)
    _check("map walk: no stand offset left", doll.has_meta("work_base"), false)
    _tick_walk(world, npc, 5.0)
    rig["events"]._on_npc_arrived({"id": "d1"}.merged(_her_row(2)))
    _check("arrived: idle", doll.animation, &"east_idle")
    _check("arrived: no flag", doll.has_meta("well_walk_back"), false)
    world._walk_clock_override_s = -1.0
    _free_well_rig(rig)
    _done()

## A new drink at the same well starts while she is walking back: she takes her
## place again, and the old walk back neither pulls her to her tile nor stands
## her up when it would have ended.
func _test_well_redrink_during_walk_back() -> void:
    var rig := _well_drinker_rig()
    var world = rig["world"]
    var npc: Node2D = rig["npc"]
    var doll: AnimatedSprite2D = rig["doll"]
    await create_timer(0.35).timeout
    _end_drink(world, npc)
    _check("done: walks back", doll.animation, &"south_walk")
    await create_timer(0.5).timeout
    _start_drink(world, npc)
    _check("again: kneels in her place", doll.animation, &"west_kneel")
    _check("again: the way back given up", doll.has_meta("well_walk_back"), false)
    await create_timer(2.5).timeout
    _check("again: still kneeling", doll.animation, &"west_kneel")
    _check("again: in her place, not on her tile", doll.position.is_equal_approx(BASE + DRINK_STEP), true)
    _free_well_rig(rig)
    _done()
