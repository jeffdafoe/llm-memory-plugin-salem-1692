extends SceneTree

## Headless harness for a home's chimney smoke and its fire going out
## (LLM-1277). Checks:
##   - each painted home's flue is on the top of its painted stack, open air
##     above it (flue_offset in tools/structure-art/house.py, and in
##     ironmaster_cottage.py for the Ironmaster's Cottage, LLM-1367);
##   - a painted home always smokes: wood smoke while a villager is home, the
##     banked fire's wisp while nobody is; a player inside does not count, nor
##     a villager in another building; a villager coming in, going out, or
##     taken off the map changes it; a home placed with a villager already in
##     it burns; loaded through the villager list (_render_npc), a player
##     already in it leaves it wisping and a villager already in it sets it
##     burning, with no inside change; a building that is no painted home gets
##     no home smoke;
##   - a villager's home that nothing smokes for is warned of, once a picture;
##     a home with a flue, a hearth building, a player's home and one not on
##     the map are not;
##   - the wisp is fainter, paler, much smaller and rarer than the wood smoke;
##   - puffs keep the look they left with when the fire changes;
##   - a room fire put out dies away over OUT_SECONDS, flameless; caught
##     again it is stoked and burns in CATCH_SECONDS; the first word on it
##     is taken at once.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/home_smoke_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_flues_are_the_stacks",
    "_test_smoke_follows_who_is_home",
    "_test_cottage_smokes",
    "_test_home_without_a_flue_is_warned_of",
    "_test_wisp_is_thin",
    "_test_puffs_keep_their_look",
    "_test_fire_goes_out_and_catches",
]

const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")

## As migrations LLM-1273, LLM-1275, LLM-1278, LLM-1292 and LLM-1261 set them:
## the house, its sheet, its anchor and its frame.
const HOUSES := {
    "247ac978-d75a-44c9-8287-4aa6c0840d8d": ["res://assets/structures/house_west_small.png", Vector2(144.0 / 256.0, 181.0 / 256.0), Vector2i(256, 256)],
    "f77dcbcb-e869-4ede-80c6-62abb5726fdf": ["res://assets/structures/house_south_small.png", Vector2(144.0 / 256.0, 181.0 / 256.0), Vector2i(256, 256)],
    "79a9bd4f-71fe-4ab8-8898-542de79f870c": ["res://assets/structures/house_west_medium.png", Vector2(107.0 / 256.0, 189.0 / 256.0), Vector2i(256, 256)],
    "177028b2-e591-4725-9d6d-e321c9f8d589": ["res://assets/structures/house_north_small.png", Vector2(91.0 / 192.0, 172.0 / 224.0), Vector2i(192, 224)],
    COTTAGE: ["res://assets/structures/ironmaster_cottage.png", Vector2(106.0 / 188.0, 124.0 / 164.0), Vector2i(188, 164)],
}
const COTTAGE := "df8c4075-715e-4750-a9af-1fba98ee7390"
const SOUTH := "f77dcbcb-e869-4ede-80c6-62abb5726fdf"
const AT := Vector2(1008, -624)
const NOW := 1796500000.0
## As the home's fire: three pictures of 24 x 18 room px at density 2.
const FIRE_ANIM := {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 12, "y": 36, "kind": "fire"}

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[home_smoke_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[home_smoke_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _register(catalog: Node) -> void:
    for id in HOUSES:
        var sheet: String = HOUSES[id][0]
        var anchor: Vector2 = HOUSES[id][1]
        var frame: Vector2i = HOUSES[id][2]
        catalog.sheet_cache[sheet] = load(sheet)
        catalog.assets[id] = {"anchor_x": anchor.x, "anchor_y": anchor.y, "render_scale": 1.0,
            "category": "structure",
            "states": [
                {"state": "default", "sheet": sheet, "src_x": 0, "src_y": 0, "src_w": frame.x, "src_h": frame.y, "tags": ["day-active"]},
                {"state": "lit", "sheet": sheet, "src_x": frame.x, "src_y": 0, "src_w": frame.x, "src_h": frame.y, "tags": ["night-active"]}]}


func _world() -> Node2D:
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    world._engine_clock_unix = NOW
    world._engine_clock_read_ms = Time.get_ticks_msec()
    return world


func _free(world) -> void:
    world.objects_node.queue_free()
    world.free()


func _place(world, id: String, asset := SOUTH) -> Node2D:
    world._place_object({"id": id, "asset_id": asset, "x": AT.x, "y": AT.y, "current_state": "default", "tags": []})
    return world.placed_objects[id]


## A character standing out of doors, the shape world.gd keeps, in
## placed_npcs: a villager, or with kind "pc" a player.
func _person(world, id: String, kind := "npc_stateful") -> Node2D:
    var v := Node2D.new()
    v.position = AT
    v.set_meta("facing", "south")
    v.set_meta("inside", false)
    v.set_meta("inside_structure_id", "")
    v.set_meta("actor_kind", kind)
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.sprite_frames = SpriteFrames.new()
    v.add_child(sprite)
    world.objects_node.add_child(v)
    world.placed_npcs[id] = v
    return v


## The inside change the engine sends, through world.apply_npc_inside_change.
func _go(world, id: String, inside: String) -> void:
    world.apply_npc_inside_change({"id": id, "inside": inside != "", "inside_structure_id": inside, "x": 31, "y": -20})


## The home's chimney: "" none, "wood" a villager home, "wisp" nobody.
func _smoke(home: Node2D) -> String:
    var smoke = home.get_node_or_null("HomeSmoke")
    if smoke == null:
        return ""
    if not smoke.lit:
        return "out"
    return "wood" if smoke.soot == ChimneySmoke.WOOD_SMOKE else ("wisp" if smoke.soot == ChimneySmoke.WISP_SMOKE else "?")


## Each painted home's flue is on its stack's capstone, open air a little
## above it, in both frames.
func _test_flues_are_the_stacks() -> void:
    _check("every painted home has a flue", ChimneySmoke.HOME_FLUES.keys().size(), HOUSES.size())
    for id in HOUSES:
        var sheet: String = HOUSES[id][0]
        var anchor: Vector2 = HOUSES[id][1]
        var frame: Vector2i = HOUSES[id][2]
        var img: Image = load(sheet).get_image()
        var flue: Vector2 = ChimneySmoke.home_flue(id)
        for look in 2:
            var p := Vector2i(anchor * Vector2(frame) + flue) + Vector2i(frame.x * look, 0)
            _check("%s frame %d: the flue pixel is on the stack" % [sheet.get_file(), look], img.get_pixelv(p).a > 0.9, true)
            _check("%s frame %d: open air above the flue" % [sheet.get_file(), look], img.get_pixelv(p + Vector2i(0, -10)).a, 0.0)
    _check("no flue for another building", ChimneySmoke.home_flue("235f7d16-af53-474f-a8ce-d5fd868caf2d"), null)
    _done()


func _test_smoke_follows_who_is_home() -> void:
    _register(root.get_node("Catalog"))
    var world = _world()
    var home := _place(world, "fox")
    _check("an empty home: the wisp", _smoke(home), "wisp")
    _check("its smoke leaves the painted flue", home.get_node("HomeSmoke").flue, ChimneySmoke.home_flue(SOUTH))
    _check("its smoke is over whoever walks behind the house", home.get_node("HomeSmoke").z_index, 1)
    _person(world, "jeff", "pc")
    _person(world, "ann")
    _person(world, "ben")
    _go(world, "jeff", "fox")
    _check("a player alone inside: still the wisp", _smoke(home), "wisp")
    _go(world, "ann", "workshop")
    _check("a villager in another building: the wisp", _smoke(home), "wisp")
    _go(world, "ann", "fox")
    _check("a villager comes home: wood smoke", _smoke(home), "wood")
    _go(world, "ben", "fox")
    _go(world, "ann", "")
    _check("one goes out, one still home: wood smoke", _smoke(home), "wood")
    _go(world, "ben", "")
    _check("the last villager goes out: the wisp", _smoke(home), "wisp")
    _go(world, "ann", "fox")
    world.remove_npc_by_id("ann")
    _check("the villager home taken off the map: the wisp", _smoke(home), "wisp")
    # Its fire goes out for want of wood, as home_fire_changed tells it (LLM-1581).
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    _go(world, "ben", "fox")
    events._handle_message(JSON.stringify({"type": "home_fire_changed", "data": {"id": "fox", "out": true, "at": "2027-01-13T12:00:00Z"}}))
    _check("no wood, and a villager home: no smoke at all", [_smoke(home), world.home_fire_out("fox")], ["out", true])
    _go(world, "ben", "")
    _check("no wood, and nobody home: no wisp", _smoke(home), "out")
    _go(world, "ben", "fox")
    events._handle_message(JSON.stringify({"type": "home_fire_changed", "data": {"id": "fox", "out": false, "at": "2027-01-13T12:10:00Z"}}))
    _check("wood has come: wood smoke", [_smoke(home), world.home_fire_out("fox")], ["wood", false])
    events._handle_message(JSON.stringify({"type": "home_fire_changed", "data": {"id": "nowhere", "out": true}}))
    events.free()
    world.sync_home_smoke(null)
    world.sync_home_smoke(world.objects_node)
    _check("a null or other node is a no-op", world.objects_node.get_node_or_null("HomeSmoke"), null)
    var west := _place(world, "colby", "247ac978-d75a-44c9-8287-4aa6c0840d8d")
    _check("House West smokes from its own flue", west.get_node("HomeSmoke").flue, ChimneySmoke.home_flue("247ac978-d75a-44c9-8287-4aa6c0840d8d"))
    _free(world)

    # Placed after a villager is already in it (a reload): it burns.
    world = _world()
    _person(world, "cal")
    world.placed_npcs["cal"].set_meta("inside_structure_id", "ellis")
    world.placed_npcs["cal"].set_meta("inside", true)
    home = _place(world, "ellis")
    _check("placed with a villager already home: wood smoke", _smoke(home), "wood")
    _free(world)

    # The other load order: the home placed first, then the villager list
    # loads people already in it, through the real render path (the kind
    # copied off the actor's row, the smoke synced after they are placed).
    world = _world()
    world._npc_sheets = {NPC_SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    home = _place(world, "marsh")
    world._render_npc(_row("jeff", "marsh", "pc"))
    _check("a player loaded in: placed", world.placed_npcs.has("jeff"), true)
    _check("a player loaded in: the kind kept", str(world.placed_npcs["jeff"].get_meta("actor_kind", "")), "pc")
    _check("a player loaded in: still the wisp", _smoke(home), "wisp")
    world._render_npc(_row("dan", "marsh", "npc_stateful"))
    _check("a villager loaded in: wood smoke, with no inside change", _smoke(home), "wood")
    _free(world)
    _done()


## The Ironmaster's Cottage (LLM-1367) smokes from its own chimney by the same
## rule: Malcolm in, wood smoke; out at the Bloomery, the wisp.
func _test_cottage_smokes() -> void:
    _register(root.get_node("Catalog"))
    var world = _world()
    var cottage := _place(world, "cottage", COTTAGE)
    _check("the empty cottage: the wisp", _smoke(cottage), "wisp")
    var smoke = cottage.get_node_or_null("HomeSmoke")
    _check("from the middle of its own capstone", smoke.flue if smoke != null else null, Vector2(52, -112))
    _person(world, "malcolm")
    _go(world, "malcolm", "cottage")
    _check("Malcolm in: wood smoke", _smoke(cottage), "wood")
    _go(world, "malcolm", "bloomery")
    _check("Malcolm at work: the wisp", _smoke(cottage), "wisp")
    _free(world)
    _done()


const TAVERN := "c0931ece-b4ae-4e51-9ba8-a095b7687300"


## Hears the client's own warnings of a home without smoke.
class Heard extends Logger:
    var homes: Array = []

    func _log_error(_function: String, _file: String, _line: int, code: String, rationale: String, _editor_notify: bool, error_type: int, _backtraces: Array) -> void:
        var said := code + rationale
        if error_type == Logger.ERROR_TYPE_WARNING and "no chimney smoke" in said:
            homes.append(said.get_slice("asset ", 1).get_slice(",", 0))


func _test_home_without_a_flue_is_warned_of() -> void:
    var catalog: Node = root.get_node("Catalog")
    _register(catalog)
    for id in ["shack", "barn", TAVERN]:
        catalog.assets[id] = catalog.assets[SOUTH].duplicate(true)
    var heard := Heard.new()
    OS.add_logger(heard)
    var world = _world()
    world._npc_sheets = {NPC_SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    _place(world, "fox")
    _place(world, "tavern", TAVERN)
    _place(world, "shack-1", "shack")
    _place(world, "shack-2", "shack")
    _place(world, "barn-1", "barn")
    world._render_npc(_row("ann", "", "npc_stateful", "fox"))
    world._render_npc(_row("john", "", "npc_stateful", "tavern"))
    world._render_npc(_row("eve", "", "npc_shared", ""))
    world._render_npc(_row("gus", "", "npc_shared", "not-on-the-map"))
    world._render_npc(_row("jeff", "", "pc", "shack-1"))
    _check("homes that smoke, no home, a home off the map, a player's home: no warning", heard.homes, [])
    world._render_npc(_row("ben", "", "npc_shared", "shack-1"))
    _check("a villager's home nothing smokes for: warned of", heard.homes, ["shack"])
    world._render_npc(_row("cal", "", "npc_shared", "shack-2"))
    _check("another of the same picture: not again", heard.homes, ["shack"])
    world.apply_npc_home_structure_change({"id": "ann", "home_structure_id": "barn-1"})
    _check("a villager given such a home: warned of", heard.homes, ["shack", "barn"])
    world.apply_npc_home_structure_change({"id": "ann", "home_structure_id": null})
    _check("a home taken away: nothing more", heard.homes, ["shack", "barn"])
    OS.remove_logger(heard)
    _free(world)
    _done()


const NPC_SHEET := "/tilesets/test/villager.png"


## An actor's row as the villager list serves it (AgentDTO), normalized.
func _row(id: String, inside: String, kind: String, home := "") -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    var sprite := {"id": "p", "sheet": NPC_SHEET, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}
    var api: Node = root.get_node("VillageApi")
    return api.normalize_agent(JSON.parse_string(JSON.stringify({"id": id, "display_name": id, "kind": kind,
        "state": "idle", "x": 31, "y": -20, "facing": "south", "inside_structure_id": inside, "home_structure_id": home, "sprite": sprite})))


## The banked fire's wisp: rarer and smaller than wood smoke, and dark as it
## leaves, then pale, so it shows on snow and on grass alike (LLM-1631).
func _test_wisp_is_thin() -> void:
    var smoke = ChimneySmoke.new()
    smoke.wood_fire(false)
    _check("the wisp's pace and size", [smoke.every, smoke.smallest, smoke.largest],
        [ChimneySmoke.WISP_EVERY, ChimneySmoke.WISP_SMALLEST, ChimneySmoke.WISP_LARGEST])
    _check("rarer than wood smoke", ChimneySmoke.WISP_EVERY > ChimneySmoke.EVERY, true)
    _check("two thirds the size at most", ChimneySmoke.WISP_LARGEST * 3 <= ChimneySmoke.LARGEST * 2, true)
    _check("no denser", ChimneySmoke.WISP_SMOKE.a <= ChimneySmoke.WOOD_SMOKE.a, true)
    _check("it leaves darker than wood smoke, for the snow", ChimneySmoke.WISP_SMOKE.get_luminance() < ChimneySmoke.WOOD_SMOKE.get_luminance(), true)
    _check("and fades paler, for the grass", ChimneySmoke.WISP_THIN.get_luminance() > ChimneySmoke.WOOD_THIN.get_luminance(), true)
    smoke.wood_fire(true)
    _check("burning: a chimney's pace and size in wood smoke", [smoke.every, smoke.smallest, smoke.largest, smoke.soot, smoke.thin],
        [ChimneySmoke.EVERY, ChimneySmoke.SMALLEST, ChimneySmoke.LARGEST, ChimneySmoke.WOOD_SMOKE, ChimneySmoke.WOOD_THIN])
    smoke.free()
    _done()


## The fire changes: the puffs in the air keep the look they left with, the
## new ones take the new look, the first of them at once.
func _test_puffs_keep_their_look() -> void:
    var smoke = ChimneySmoke.new()
    smoke.set_breeze(0.0)
    smoke.wood_fire(true)
    seed(1277)
    for i in 60:
        smoke._process(1.0 / 30.0)
    var wood: int = smoke._puffs.size()
    _check("burning: wood smoke puffs", wood > 0, true)
    smoke.wood_fire(false)
    smoke._process(1.0 / 30.0)
    var looks := []
    for puff in smoke._puffs:
        looks.append(puff["soot"])
    _check("the puffs already up keep their wood smoke", looks.slice(0, wood).all(func(c): return c == ChimneySmoke.WOOD_SMOKE), true)
    _check("the first wisp leaves at once", looks.back(), ChimneySmoke.WISP_SMOKE)
    _check("the wisp's puff is the wisp's size", [smoke._puffs.back()["smallest"], smoke._puffs.back()["largest"]],
        [ChimneySmoke.WISP_SMALLEST, ChimneySmoke.WISP_LARGEST])
    smoke.free()
    _done()


func _test_fire_goes_out_and_catches() -> void:
    var fire := HearthFire.new()
    root.add_child(fire)
    fire.setup(ImageTexture.create_from_image(Image.create(HearthFire.LAYERS * 24 * 2, 18 * 2, false, Image.FORMAT_RGBA8)), FIRE_ANIM, 2)
    fire.rng.seed = 1277
    fire.put_out(true)
    fire.tick(0.016, 0.0, -1.0, NOW)
    _check("first word out: out at once, no stoke", [fire.is_out(), fire._alight, fire._flare], [true, 0.0, 0.0])
    _check("out: the shader draws no flame", _param(fire, "alight"), 0.0)
    var glow_out := fire.light()
    fire.put_out(false)
    _check("caught again: stoked", fire._flare, 1.0)
    for i in int(HearthFire.CATCH_SECONDS * 60.0) + 2:
        fire.tick(1.0 / 60.0, 0.0, -1.0, NOW)
    _check("burning in CATCH_SECONDS", fire._alight, 1.0)
    fire._flare = 0.0
    _check("the embers' glow is a share of the fire's", glow_out < fire.light() * 0.5, true)
    fire.put_out(true)
    var sparks := fire.get_node("Sparks").get_child_count()
    fire.tick(HearthFire.OUT_SECONDS / 2.0, 0.0, -1.0, NOW)
    _check("going out: half way down in half of OUT_SECONDS", is_equal_approx(fire._alight, 0.5), true)
    _check("no spark pops from a fire going out", fire.get_node("Sparks").get_child_count() <= sparks, true)
    fire.tick(HearthFire.OUT_SECONDS, 0.0, -1.0, NOW)
    _check("out", fire._alight, 0.0)
    fire.put_out(true)
    _check("told again it is out: no change", [fire.is_out(), fire._flare], [true, 0.0])
    fire.free()

    var lit := HearthFire.new()
    root.add_child(lit)
    lit.setup(ImageTexture.create_from_image(Image.create(HearthFire.LAYERS * 24 * 2, 18 * 2, false, Image.FORMAT_RGBA8)), FIRE_ANIM, 2)
    lit.put_out(false)
    _check("first word burning: burning, no stoke", [lit.is_out(), lit._alight, lit._flare], [false, 1.0, 0.0])
    lit.free()
    _done()


func _param(fire: HearthFire, name: String) -> Variant:
    return ((fire.get_node("Flames") as Sprite2D).material as ShaderMaterial).get_shader_parameter(name)
