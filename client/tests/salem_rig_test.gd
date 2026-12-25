extends SceneTree

## Headless harness for our own character rig (LLM-966): the generated
## SalemRig table against the sheets packed under res://assets/characters/,
## PaperDoll drawing a salem_base sprite (figure, anchor, props, west
## mirrored from east), world.gd loading packed sheets and building the doll,
## and WorkAim's points read from the rig.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/salem_rig_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_table_fits_sheets",
    "_test_west_mirrors_east",
    "_test_doll_straight",
    "_test_doll_curved",
    "_test_cloak_back_draws_under_the_body",
    "_test_composed_outfit_draws_cloak_back_under_the_body",
    "_test_every_wardrobe_sheet_is_packed",
    "_test_west_frame_mirrors_layers_and_prop",
    "_test_world_loads_packed_sheets",
    "_test_world_refuses_non_art",
    "_test_world_builds_salem_doll",
    "_test_first_load_drains_a_salem_villager",
    "_test_unstartable_sheet_request_drains",
    "_test_work_aim_points",
    "_test_work_clothes_and_wear",
    "_test_outfit_change_keeps_the_look",
    "_test_lean_moves_patches_above_the_waist_only",
    "_test_bend_reaches_down_and_push_holds_the_pole",
    "_test_the_drover_holds_his_goad",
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
    _run_all()
    _check_all_tests_ran()
    _world.free()
    print("\n[salem_rig_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[salem_rig_test] ALL PASS")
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


## A salem_base sprite payload in every painted layer, for figure.
func _sprite_data(figure: String) -> Dictionary:
    var key := "curved" if figure == "curved" else "sheet"
    # The body first, as every outfit lists it; then the rest in table order,
    # the cloak's back half (drawn under the body) marked behind by name.
    var body: Dictionary = SalemRig.LAYERS["body"]
    var layers := [{"sheet": body.get(key, body["sheet"]), "ramps": {}}]
    for layer_name in SalemRig.LAYERS:
        if layer_name == "body":
            continue
        var entry: Dictionary = SalemRig.LAYERS[layer_name]
        var spec := {"sheet": entry.get(key, entry["sheet"]), "ramps": {}}
        if layer_name == "cloak_back":
            spec["behind"] = true
        layers.append(spec)
    return {
        "id": "s1", "name": "Villager", "sheet": layers[0]["sheet"], "rig": SalemRig.RIG,
        "frame_width": SalemRig.CELL_SIZE, "frame_height": SalemRig.CELL_SIZE, "render_scale": 1.0,
        "layers": layers, "animations": [],
    }


func _sheets(data: Dictionary) -> Dictionary:
    var out := {}
    for path in PaperDoll.sheet_paths(data):
        out[path] = load(path)
    return out


func _doll(figure: String) -> PaperDoll:
    var data := _sprite_data(figure)
    var doll := PaperDoll.new()
    doll.setup(data, _sheets(data))
    return doll


func _test_table_fits_sheets() -> void:
    var top := 0
    for anim in SalemRig.ANIMATIONS.values():
        for f in anim["frames"]:
            top = maxi(top, int(f["cell"]))
    for layer_name in SalemRig.LAYERS:
        for key in SalemRig.LAYERS[layer_name]:
            var path := str(SalemRig.LAYERS[layer_name][key])
            var tex := load(path) as Texture2D
            _check("%s packed" % path, tex != null, true)
            if tex == null:
                continue
            _check_cells(path, tex, top + 1)
    for prop_name in SalemRig.PROPS:
        var prop: Dictionary = SalemRig.PROPS[prop_name]
        var poses := 0
        for anim in SalemRig.ANIMATIONS.values():
            if str(anim.get("prop", "")) != prop_name:
                continue
            for f in anim["frames"]:
                if f.has("prop"):
                    poses = maxi(poses, int(f["prop"]["pose"]) + 1)
        for key in ["sheet", "curved"]:
            if not prop.has(key):
                continue
            var tex := load(str(prop[key])) as Texture2D
            _check("%s %s packed" % [prop_name, key], tex != null, true)
            if tex == null:
                continue
            _check_cells(str(prop[key]), tex, poses)
    _done()


## A packed sheet has every cell, each on the sheet and inside the rig's cell.
func _check_cells(path: String, tex: Texture2D, count: int) -> void:
    var cells := PaperDoll.cells_of(path)
    _check("%s has every cell" % path, cells.size() >= count, true)
    var on_sheet := Rect2(Vector2.ZERO, tex.get_size())
    var in_cell := Rect2(0, 0, SalemRig.CELL_SIZE, SalemRig.CELL_SIZE)
    var bad := cells.filter(func(c): return not c[0].has_area() or not on_sheet.encloses(c[0]) or not in_cell.encloses(Rect2(c[1], c[0].size)))
    _check("%s: every cell on the sheet and in its place" % path, bad, [])


func _test_west_mirrors_east() -> void:
    # The feet stand on the cell's centre line, so a mirrored cell keeps them
    # where they were.
    _check("feet on the centre line", SalemRig.GROUND.x, SalemRig.CELL_SIZE / 2.0)
    var anims := PaperDoll.rig_animations()
    for anim_name in SalemRig.ANIMATIONS:
        if not str(anim_name).begins_with("east_"):
            continue
        var west_name := "west_" + str(anim_name).substr(5)
        _check("%s derived" % west_name, anims.has(west_name), true)
        var east: Array = SalemRig.ANIMATIONS[anim_name]["frames"]
        var west: Array = anims[west_name]["frames"]
        _check("%s frame count" % west_name, west.size(), east.size())
        for i in mini(east.size(), west.size()):
            _check("%s[%d] cell" % [west_name, i], west[i]["cell"], east[i]["cell"])
            _check("%s[%d] mirrored" % [west_name, i], bool(west[i].get("flip", false)), not bool(east[i].get("flip", false)))
    _check("SalemRig keeps only drawn facings", SalemRig.ANIMATIONS.has("west_walk"), false)
    _done()


func _test_doll_straight() -> void:
    var doll := _doll("straight")
    _check("figure", doll.figure, "straight")
    _check("anchored on the feet", PaperDoll.ANCHOR, Vector2(0.5, 88.0 / 128.0))
    _check("one child per layer above the body, and the prop", doll.get_child_count(), SalemRig.LAYERS.size())
    var tex: AtlasTexture = doll.sprite_frames.get_frame_texture("east_walk", 1)
    var cell: int = SalemRig.ANIMATIONS["east_walk"]["frames"][1]["cell"]
    var at: Array = PaperDoll.cells_of(str(SalemRig.LAYERS["body"]["sheet"]))[cell]
    _check("the cell's art in its place", [tex.region, tex.margin.position, tex.get_size()], [at[0], at[1], Vector2(128, 128)])
    _check("straight prop sheet", doll._prop_textures["axe"], load(SalemRig.PROPS["axe"]["sheet"]))
    doll.free()
    _done()


func _test_doll_curved() -> void:
    var data := _sprite_data("curved")
    _check("curved body names the figure", PaperDoll.figure_of(data), "curved")
    var paths := PaperDoll.sheet_paths(data)
    _check("curved axe listed", paths.has(SalemRig.PROPS["axe"]["curved"]), true)
    _check("straight axe not listed", paths.has(SalemRig.PROPS["axe"]["sheet"]), false)
    _check("a shared prop is listed once", paths.has(SalemRig.PROPS["hammer"]["sheet"]), true)
    var doll := _doll("curved")
    _check("figure", doll.figure, "curved")
    _check("curved prop sheet", doll._prop_textures["axe"], load(SalemRig.PROPS["axe"]["curved"]))
    _check("shared prop sheet", doll._prop_textures["hammer"], load(SalemRig.PROPS["hammer"]["sheet"]))
    doll.free()
    _done()


## The cloak's back half is a child drawn under the body (the doll node is
## the body), every other layer over it: show_behind_parent puts a child
## under its parent whatever its place among the children.
func _test_cloak_back_draws_under_the_body() -> void:
    var doll := _doll("straight")
    var behind := {}
    for child in doll.get_children():
        if child is AnimatedSprite2D:
            behind[(child as AnimatedSprite2D).sprite_frames.get_frame_texture("south_idle", 0).atlas.resource_path] = child.show_behind_parent
    _check("cloak back is under the body", behind.get(str(SalemRig.LAYERS["cloak_back"]["sheet"]), null), true)
    _check("cloak front is over it", behind.get(str(SalemRig.LAYERS["cloak"]["sheet"]), null), false)
    _check("skirt is over it", behind.get(str(SalemRig.LAYERS["skirt"]["sheet"]), null), false)
    _check("the body is the doll itself", doll.sprite_frames.get_frame_texture("south_idle", 0).atlas.resource_path,
        str(SalemRig.LAYERS["body"]["sheet"]))
    doll.free()
    _done()


## The engine's wardrobe as pc/wardrobe sends it (tests/fixtures/wardrobe.json,
## kept current by the engine's TestPlayerWardrobe_ClientFixture).
func _real_wardrobe() -> Dictionary:
    var parsed = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/wardrobe.json"))
    return parsed if parsed is Dictionary else {}


## The creator's real payload: an outfit composed by Outfit from the
## engine's wardrobe, drawn by PaperDoll from the packed sheets. The body is
## the doll itself and the cloak's back half is the only layer under it, in
## both figures (LLM-966 2b code_review: the builder must keep this contract).
func _test_composed_outfit_draws_cloak_back_under_the_body() -> void:
    var wardrobe := _real_wardrobe()
    _check("real wardrobe — the fixture loads", wardrobe.has("items"), true)
    for figure in SalemRig.FIGURES:
        var key := "curved" if figure == "curved" else "sheet"
        var picks := {"figure": figure, "items": {
            "body": {"item": "human", "ramps": {"skin": 1}},
            "shirt": {"item": "shirt", "ramps": {"c4": 25}},
            "lower": {"item": "skirt", "ramps": {"c3": 3}},
            "over": {"item": "bodice", "ramps": {"c3": 29}},
            "neck": {"item": "cloak_cape", "ramps": {"c3": 32}},
        }}
        var data := Outfit.preview_sprite(Outfit.compose(wardrobe, picks))
        var doll := PaperDoll.new()
        doll.setup(data, _sheets(data))
        _check("composed (%s) — the doll draws that figure" % figure, doll.figure, figure)
        var behind := {}
        for child in doll.get_children():
            if child is AnimatedSprite2D:
                behind[(child as AnimatedSprite2D).sprite_frames.get_frame_texture("south_idle", 0).atlas.resource_path] = child.show_behind_parent
        for layer_name in ["cloak", "cape", "skirt", "bodice", "shirt"]:
            _check("composed (%s) — %s is over the body" % [figure, layer_name],
                behind.get(str(SalemRig.LAYERS[layer_name][key]), null), false)
        _check("composed (%s) — the cloak back is under it" % figure,
            behind.get(str(SalemRig.LAYERS["cloak_back"][key]), null), true)
        _check("composed (%s) — the body is the doll itself" % figure,
            doll.sprite_frames.get_frame_texture("south_idle", 0).atlas.resource_path, str(SalemRig.LAYERS["body"][key]))
        doll.free()
    _done()


## Every sheet the engine's wardrobe names is a packed layer sheet of the
## table, for the figure it names it for.
func _test_every_wardrobe_sheet_is_packed() -> void:
    var packed := {}
    for layer_name in SalemRig.LAYERS:
        var entry: Dictionary = SalemRig.LAYERS[layer_name]
        packed[str(entry["sheet"])] = "sheet"
        if entry.has("curved"):
            packed[str(entry["curved"])] = "curved"
    var items: Array = _real_wardrobe().get("items", [])
    _check("wardrobe sheets — the fixture has items", items.is_empty(), false)
    for item in items:
        for layer in item.get("layers", []):
            _check("wardrobe sheets — %s straight" % item["id"], packed.get(str(layer["sheet"]), ""), "sheet")
            _check("wardrobe sheets — %s loads" % item["id"], ResourceLoader.exists(str(layer["sheet"])), true)
            if layer.has("curved"):
                _check("wardrobe sheets — %s curved" % item["id"], packed.get(str(layer["curved"]), ""), "curved")
    _done()


func _test_west_frame_mirrors_layers_and_prop() -> void:
    var doll := _doll("straight")
    doll.animation = "west_chop"
    doll.frame = 2
    var f: Dictionary = SalemRig.ANIMATIONS["east_chop"]["frames"][2]
    _check("body mirrored", doll.flip_h, true)
    for child in doll.get_children():
        if child is AnimatedSprite2D:
            _check("layer on the frame", [child.animation, child.frame], [&"west_chop", 2])
            _check("layer mirrored", child.flip_h, true)
    var prop: Sprite2D = doll.get_node("Prop")
    _check("prop shown", prop.visible, true)
    _check("prop mirrored", prop.flip_h, true)
    var at: Array = PaperDoll.cells_of(str(SalemRig.PROPS["axe"]["sheet"]))[int(f["prop"]["pose"])]
    _check("prop mirrored about the cell", prop.position.x, 128.0 - int(f["prop"]["x"]) - at[1].x - at[0].size.x)
    doll.animation = "east_chop"
    doll.frame = 2
    _check("east not mirrored", [doll.flip_h, prop.flip_h], [false, false])
    doll.free()
    _done()


func _test_world_loads_packed_sheets() -> void:
    var path := str(SalemRig.LAYERS["body"]["sheet"])
    var got := {}
    _world.get_or_load_npc_sheet(path, func(tex: Texture2D): got["tex"] = tex, func(): got["failed"] = true)
    _check("packed sheet loads at once", got.get("tex", null) is Texture2D, true)
    _check("no failure", got.has("failed"), false)
    _check("cached", _world._npc_sheets.has(path), true)
    _world._npc_sheets.clear()
    _done()


func _test_world_refuses_non_art() -> void:
    for path in ["res://scripts/world.gd", "res://assets/../project.godot", "res://assets/characters/layers/nothing.png"]:
        var got := {}
        _world.get_or_load_npc_sheet(path, func(_tex: Texture2D): got["tex"] = true, func(): got["failed"] = true)
        _check("%s refused" % path, [got.has("tex"), got.has("failed")], [false, true])
        _check("%s marked failed" % path, _world._failed_sheets.has(path), true)
    _world._failed_sheets.clear()
    _done()


func _test_world_builds_salem_doll() -> void:
    var data := _sprite_data("straight")
    var loaded := {}
    _world._load_sprite_sheets(data, func(): loaded["done"] = true)
    _check("every sheet loaded from the package", loaded.has("done"), true)
    var spr: AnimatedSprite2D = _world._build_character_sprite(data)
    _check("salem sprite builds a PaperDoll", spr is PaperDoll, true)
    _check("drawn at scale 1", spr.scale, Vector2.ONE)
    _check("anchored on the feet", spr.position, Vector2(-64.0, -88.0))
    _check("head room above the head", _world._head_room(spr), SalemRig.HEAD_ROOM)
    spr.free()
    _world._npc_sheets.clear()
    _done()


## The village's first agent load (_on_npcs_loaded) fetches each sheet with
## _download_npc_sheet, not get_or_load_npc_sheet. A res:// sheet sent there as
## an HTTP request could not start, never completed, and kept the villager
## pending, so world_ready never fired and the village never loaded (the
## 2a deploy). It must load from the package and drain the villager.
func _test_first_load_drains_a_salem_villager() -> void:
    _world.objects_node = Node2D.new()
    var row := {"id": "john", "display_name": "John", "kind": "npc_stateful", "state": "idle", "x": 10, "y": 12,
        "facing": "south", "inside_structure_id": "", "sprite": _sprite_data("straight")}
    var npc: Dictionary = root.get_node("VillageApi").normalize_agent(JSON.parse_string(JSON.stringify(row)))
    _world._pending_npcs = [npc]
    _world._npcs_response_received = true
    _world._village_loaded = true
    for path in _world._sprite_sheet_paths(npc["sprite"]):
        _world._download_npc_sheet(path)
    _check("no villager left pending", _world._pending_npcs.size(), 0)
    _check("the villager is placed", _world.placed_npcs.has("john"), true)
    _check("world ready", _world._world_ready_emitted, true)
    _check("no sheet failed", _world._failed_sheets.size(), 0)
    for c in _world.objects_node.get_children():
        c.free()
    _world.placed_npcs.clear()
    _world.objects_node.free()
    _world.objects_node = null
    _world._npc_sheets.clear()
    _world._npcs_render_complete = false
    _world._world_ready_emitted = false
    _done()


## A sheet path no request can start for is a failed sheet at once.
## A villager waiting on a sheet no request can start for leaves the pending
## list at once and the world becomes ready: a missing packed sheet, and (off
## tree, with no api_base) an HTTP request that cannot start. The villager is
## not drawn — its only sheet failed — but it cannot hold up the load.
func _test_unstartable_sheet_request_drains() -> void:
    for path in ["res://assets/characters/layers/nothing.png", "/tilesets/nothing.png"]:
        var sprite := {"id": "s", "name": "Nobody", "sheet": path, "frame_width": 32, "frame_height": 32,
            "render_scale": 2.0, "animations": []}
        if path.begins_with("res://"):
            sprite = {"id": "s", "name": "Nobody", "sheet": path, "rig": SalemRig.RIG, "frame_width": 128,
                "frame_height": 128, "render_scale": 1.0, "layers": [{"sheet": path, "ramps": {}}], "animations": []}
        _world._pending_npcs = [{"id": "nobody", "sprite": sprite}]
        _world._npcs_response_received = true
        _world._village_loaded = true
        _world._npcs_render_complete = false
        _world._world_ready_emitted = false
        # Every sheet the villager needs, as the first load fetches them (a
        # salem doll also needs its rig's prop sheets, which load), the failing
        # one last: a later sheet's success re-drains too, and would hide a
        # failure that does not.
        for sheet in _world._sprite_sheet_paths(sprite):
            if sheet != path:
                _world._download_npc_sheet(sheet)
        _check("%s: waits on its last sheet" % path, _world._pending_npcs.size(), 1)
        _world._download_npc_sheet(path)
        _check("%s marked failed" % path, _world._failed_sheets.has(path), true)
        _check("%s: the waiting villager drained" % path, _world._pending_npcs.size(), 0)
        _check("%s: world ready" % path, _world._world_ready_emitted, true)
        _check("%s: nothing drawn for it" % path, _world.placed_npcs.has("nobody"), false)
        _world._failed_sheets.clear()
    _world._npcs_render_complete = false
    _world._world_ready_emitted = false
    _done()


func _test_work_aim_points() -> void:
    var WorkAim = load("res://scripts/work_aim.gd")
    for figure in SalemRig.FIGURES:
        var doll := _doll(figure)
        var strike: Dictionary = WorkAim.strike_points(doll)
        var east: Array = SalemRig.POINTS[figure]["east_chop"][WorkAim.STRIKE_FRAME]["tool"]
        _check("%s east strike is the axe edge" % figure, strike["east"], Vector2(east[0], east[1]))
        _check("%s west strike mirrored" % figure, strike["west"], Vector2(-east[0], east[1]))
        for facing in WorkAim.AIM_FACINGS:
            _check("%s strike %s" % [figure, facing], strike.has(facing), true)
        var reach: Dictionary = WorkAim.reach_points(doll)
        for facing in WorkAim.REACH_FACINGS:
            _check("%s reach %s" % [figure, facing], reach.has(facing), true)
        _check("%s reach is out in front" % figure, reach["east"].x > 0.0 and reach["west"].x < 0.0, true)
        _check("%s strike point uses the rig" % figure,
            WorkAim.strike_point(Vector2.ZERO, Vector2.ZERO, "east", 1.0, strike), Vector2(east[0], east[1]))
        doll.free()
    _done()


## LLM-1561: everybody can bend to something low and push a pole. Bending, the
## reaching hand stays low for the whole round, so it never looks like pumping;
## pushing, both hands stay on the pole while the legs walk. Neither holds a thing.
func _test_bend_reaches_down_and_push_holds_the_pole() -> void:
    for figure in SalemRig.FIGURES:
        for facing in ["south", "north", "east"]:
            for pose in ["bend", "push"]:
                var name := "%s_%s" % [facing, pose]
                _check("%s holds nothing" % name, SalemRig.ANIMATIONS[name].has("prop"), false)
                _check("%s frames" % name, SalemRig.ANIMATIONS[name]["frames"].size(), 4 if pose == "bend" else 6)
        for i in 4:
            var hand: Array = SalemRig.POINTS[figure]["east_bend"][i]["hands"][1]
            _check("%s bend %d: the hand is out in front and below the hip" % [figure, i], hand[0] > 15.0 and hand[1] > -18.0, true)
        # Where the two hands grip, px from the feet: the pole is laid there.
        var grip := {"south": [[6.5, -23.0], [-6.5, -23.0]], "north": [[6.5, -25.0], [-6.5, -25.0]], "east": [[19.5, -28.0], [18.5, -26.0]]}
        for facing in grip:
            for i in 6:
                var hands: Array = SalemRig.POINTS[figure][facing + "_push"][i]["hands"]
                for h in 2:
                    _check("%s %s push %d: hand %d stays on the pole" % [figure, facing, i, h],
                        Vector2(hands[h][0], hands[h][1]), Vector2(grip[facing][h][0], grip[facing][h][1]))
    _done()


## LLM-1067: working clothes go on where the rig stacks them and come off again;
## an apron someone already wears is not put on twice; worn cloth fades and skin
## and outlines do not.
func _test_work_clothes_and_wear() -> void:
    var worn := func(names: Array) -> PaperDoll:
        var layers := []
        for n in names:
            layers.append({"sheet": SalemRig.LAYERS[n]["sheet"], "ramps": {"c4": 25} if n == "shirt" else {}})
        var data := {"sheet": layers[0]["sheet"], "rig": SalemRig.RIG, "layers": layers}
        var doll := PaperDoll.new()
        doll.setup(data, _sheets(data))
        return doll
    var names := func(doll: PaperDoll) -> Array:
        return doll._layers.map(func(l): return PaperDoll._layer_name(doll._specs_of[l]))
    # Listed out of order: stacked as the rig does.
    var smith: PaperDoll = worn.call(["body", "hat_felt", "shirt", "breeches"])
    _check("stacked in the rig's order", names.call(smith), ["breeches", "shirt", "hat_felt"])
    var off: Array = smith.get_children()
    smith.set_look("smithy", 0)
    _check("leathers on, under the hat", names.call(smith), ["breeches", "shirt", "apron_bib", "gloves", "hat_felt"])
    _check("drawn in that order, the tool on top", smith.get_children().slice(0, 5) + [smith._prop], smith._layers + [smith.get_child(5)])
    smith.set_look("smithy", 0)
    _check("already on: nothing added", smith._layers.size(), 5)
    smith.set_look("shop", 0)
    _check("another trade's instead", names.call(smith), ["breeches", "shirt", "apron_bib", "hat_felt"])
    smith.set_look("", 0)
    _check("off again", smith.get_children(), off)
    smith.set_look("a trade with none", 0)
    _check("no such clothes: none on", smith.get_children(), off)
    var keeper: PaperDoll = worn.call(["body", "shirt", "apron"])
    keeper.set_look("tavern", 0)
    _check("her own apron is enough", names.call(keeper), ["shirt", "apron"])
    var dye: Array = DyePalettes.RAMPS["c4"][37]
    var faded: Array = PaperDoll._faded(dye, 0.72)
    _check("worn cloth is faded, its outline not", [faded[0] != dye[0], faded[3]], [true, dye[3]])
    _check("new cloth is not", PaperDoll._faded(dye, 0.0), dye)
    smith.free()
    keeper.free()
    _done()


## LLM-1243: a lean moves the head and chest, not the legs, so in a leaning frame
## a shirt's patches move sideways with the head and a pair of breeches' do not.
func _test_lean_moves_patches_above_the_waist_only() -> void:
    var layers := []
    for n in ["body", "shirt", "breeches"]:
        layers.append({"sheet": SalemRig.LAYERS[n]["sheet"], "ramps": {}})
    var data := {"sheet": layers[0]["sheet"], "rig": SalemRig.RIG, "layers": layers}
    var doll := PaperDoll.new()
    doll.setup(data, _sheets(data))
    doll.set_look("", 2)
    var lean := 0.0
    var lean_frame := 0
    var poses: Array = SalemRig.POINTS["straight"]["east_sweep"]
    for i in poses.size():
        if absf(poses[i]["head"][0]) > absf(lean):
            lean = poses[i]["head"][0]
            lean_frame = i
    _check("east_sweep has a leaning frame", lean != 0.0, true)
    var stood: Array = SalemRig.POINTS["straight"]["south_idle"][0]["head"]
    var drop: float = poses[lean_frame]["head"][1] - stood[1]
    for at in ["east_sweep", "west_sweep"]:
        doll.animation = at
        doll.frame = lean_frame
        var shift := {}
        for layer in doll._layers:
            var garment := PaperDoll._layer_name(doll._specs_of[layer])
            var drawn: AtlasTexture = layer.sprite_frames.get_frame_texture(layer.animation, layer.frame)
            var from: Vector2 = layer.material.get_shader_parameter("patch_from")
            shift[garment] = from - (drawn.region.position - drawn.margin.position + PaperDoll.PATCH_ORIGIN)
        _check(at + ": the shirt's patches lean with the head", shift["shirt"], Vector2(lean, drop).round())
        _check(at + ": the breeches' patches stay over the legs", shift["breeches"], Vector2(0, drop).round())
    doll.free()
    _done()


## A new outfit keeps how the clothes look now, even if that changed while its
## sheets were loading; clothes made good again lose their patches.
func _test_outfit_change_keeps_the_look() -> void:
    var data := _sprite_data("straight")
    for path in PaperDoll.sheet_paths(data):
        _world._npc_sheets[path] = load(path)
    var c := Node2D.new()
    c.set_meta("facing", "south")
    c.set_meta("sprite_data", data)
    c.add_child(_world._build_character_sprite(data))
    _world.placed_npcs["look"] = c
    var outfit := _sprite_data("straight")
    outfit["layers"] = outfit["layers"].filter(func(l): return not str(l["sheet"]).contains("apron") and not str(l["sheet"]).contains("gloves"))
    for l in outfit["layers"]:
        if str(l["sheet"]).get_file() == "shirt.png":
            l["ramps"] = {"c4": 3}     # a dye, so wear has something to fade
    _world.apply_npc_appearance_changed({"id": "look", "work_clothes": "smithy", "clothes_wear": 2})
    _world._swap_npc_sprite("look", outfit)
    var doll: PaperDoll = _world._npc_sprite(c)
    _check("the new outfit, in the smith's leathers", [doll._work_clothes, c.get_meta("sprite_data")["clothes_wear"]], ["smithy", 2])
    var shirt: AnimatedSprite2D = doll._layers.filter(func(l): return PaperDoll._layer_name(doll._specs_of[l]) == "shirt")[0]
    _check("threadbare: patched", shirt.material.get_shader_parameter("patched"), true)
    _world.apply_npc_appearance_changed({"id": "look", "work_clothes": "", "clothes_wear": 1})
    _check("worn: faded but not patched", [shirt.has_meta("patch"), shirt.material.get_shader_parameter("patched")], [false, null])
    var ramps: Dictionary = doll._specs_of[shirt].get("ramps", {})
    var dyed: PackedVector3Array = shirt.material.get_shader_parameter("swap_to")
    _check("worn: the light fade", [dyed == PaperDoll._swap_material(ramps, 0.2).get_shader_parameter("swap_to"),
        dyed == PaperDoll._swap_material(ramps, 0.45).get_shader_parameter("swap_to"),
        dyed == PaperDoll._swap_material(ramps, 0.0).get_shader_parameter("swap_to")], [true, false, false])
    _world.apply_npc_appearance_changed({"id": "look", "work_clothes": "", "clothes_wear": 0})
    _check("good again: not", [shirt.has_meta("patch"), shirt.material.get_shader_parameter("patched")], [false, null])
    _world.placed_npcs.erase("look")
    c.free()
    _done()


## The walk and the stance beside the ox cart (LLM-1578), for both figures: the goad is
## drawn in every frame, up to the hand (which covers it: 5 px round its middle).
func _test_the_drover_holds_his_goad() -> void:
    for facing in ["south", "north", "east"]:
        for motion in {"drive": 6, "goad": 1}:
            var anim: String = "%s_%s" % [facing, motion]
            var frames: Array = SalemRig.ANIMATIONS[anim]["frames"]
            _check("%s frames" % anim, frames.size(), {"drive": 6, "goad": 1}[motion])
            for figure: String in SalemRig.FIGURES:
                var prop: Dictionary = SalemRig.PROPS["goad"]
                var path := str(prop.get("curved" if figure == "curved" else "sheet", prop["sheet"]))
                var image: Image = (load(path) as Texture2D).get_image()
                var missed := []
                for i in frames.size():
                    var cell: Array = PaperDoll.cells_of(path)[int(frames[i]["prop"]["pose"])]
                    var hand: Vector2 = SalemRig.GROUND + Vector2(SalemRig.POINTS[figure][anim][i]["hands"][0][0], SalemRig.POINTS[figure][anim][i]["hands"][0][1])
                    if not _paint_near(image, cell, hand, 5):
                        missed.append(i)
                _check("%s %s: the goad is at the hand" % [figure, anim], missed, [])
    _done()


## Whether a packed cell (PaperDoll.cells_of) has a painted pixel within reach px of a
## point of the cell.
func _paint_near(image: Image, cell: Array, at: Vector2, reach: int) -> bool:
    var on_sheet := Rect2i(cell[0])
    for y in on_sheet.size.y:
        for x in on_sheet.size.x:
            if (cell[1] + Vector2(x, y)).distance_to(at) <= reach and image.get_pixel(on_sheet.position.x + x, on_sheet.position.y + y).a > 0.5:
                return true
    return false
