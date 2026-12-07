extends SceneTree

## Headless harness for the painted market stalls (LLM-968h, LLM-1118,
## LLM-1162): a keeper at a stall is seen between the booth's back picture and
## its front one, at the counter and at the side door. Places each painted
## stall the way world.gd does (_place_object, the catalog values migration
## LLM-1162-twice-as-deep-stalls sets) and checks what the look depends on:
##   - the keeper inside stands on the stand tile, a row behind the anchor, so
##     the y-sorted layer they share (z_index 10 both) draws them under the
##     front (on the anchor's own row the two would tie, and a tie goes to tree
##     order, which draws villagers last);
##   - over the keeper (head to counter) the front is empty when it is open and
##     solid when it is closed (the shutters are up);
##   - over a person on the door tile the front is empty and the back solid,
##     open and closed, so they are seen whole against the door;
##   - the back (state "<state>-back", tagged back_layer) is a node of its own
##     in the objects layer, sorting between the row behind and the keeper's,
##     its art lined up with the front's; it follows the stall when it moves,
##     changes with its state, is cleared by a state without one, and goes with
##     the stall when the stall is freed;
##   - a worn stall shows the row of its condition on both layers, with the
##     keeper still in view;
##   - a stall tagged with a trade has that trade's exterior on both layers;
##   - an open smithy's forge fire moves, over its mouth in the inside picture,
##     and a shut one has none (LLM-1247);
##   - an open stall has a lit lantern at night and none by day, and a shut one
##     has none (LLM-1211);
##   - a click on a stall in the editor selects the stall, not its back layer
##     (LLM-1232).
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/stall_keeper_view_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_keeper_between_the_layers",
    "_test_back_layer_lifecycle",
    "_test_fallback_skips_the_back_layer",
    "_test_wear_shows_on_both_layers",
    "_test_a_trade_has_its_own_exterior",
    "_test_lamp_in_an_open_stall_at_night",
    "_test_editor_click_picks_the_stall",
]

const StallLamp = preload("res://scripts/stall_lamp.gd")
const ForgeFire = preload("res://scripts/forge_fire.gd")

const KINDS := ["wood", "tiled", "fancy"]
const NAMES := {"wood": "Market Stall (Grey)", "tiled": "Market Stall (Brown)", "fancy": "Market Stall (Red)"}
## As migration LLM-1162-twice-as-deep-stalls sets them.
const ANCHOR := Vector2(32.0 / 80.0, 100.0 / 120.0)
const FRAME := Vector2i(160, 240)
const DOOR := Vector2i(2, -1)
const STAND := Vector2i(0, -1)
const BEHIND_ROW := -2
## What shows of the keeper, world px from their feet: from the top of the
## head (62 px up; a tall hat's crown may tuck under the eave) to the long
## counter's top, between the posts. tools/structure-art/stalls.py KEEPER_WINDOW.
const KEEPER := Rect2i(-12, -62, 22, 32)
## A person on the door tile, world px from their feet, right of the middle
## post. tools/structure-art/stalls.py DOOR_WINDOW.
const AT_DOOR := Rect2i(-10, -62, 26, 54)
## The stall's anchor tile.
const TILE := Vector2i(3, 5)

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
    print("\n[stall_keeper_view_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[stall_keeper_view_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## The catalog entry migration LLM-1118 leaves for `kind`.
func _register(catalog: Node, kind: String) -> String:
    var sheet: String = "res://assets/structures/stall-%s.png" % kind
    catalog.sheet_cache[sheet] = load(sheet)
    var asset_id: String = "stall-" + kind
    catalog.assets[asset_id] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "visible_when_inside": true, "stand_offset_x": STAND.x, "stand_offset_y": STAND.y,
        "states": [
            {"state": "open", "sheet": sheet, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["occupied"]},
            {"state": "closed", "sheet": sheet, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["unoccupied"]},
            {"state": "open-back", "sheet": sheet, "src_x": FRAME.x * 2, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["back_layer"]},
            {"state": "closed-back", "sheet": sheet, "src_x": FRAME.x * 3, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["back_layer"]},
            # No stall has it: a state without a back layer.
            {"state": "bare", "sheet": sheet, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": []}]}
    return asset_id


## Counts of empty and solid pixels of `sprite` under `rect` at `feet`.
## `holder` is the node whose position the sprite's is relative to.
func _coverage(holder: Node2D, sprite: Sprite2D, feet: Vector2, rect: Rect2i = KEEPER) -> Vector2i:
    var tex: AtlasTexture = sprite.texture
    var img: Image = tex.atlas.get_image()
    var empty := 0
    var solid := 0
    for dy in range(rect.position.y, rect.end.y):
        for dx in range(rect.position.x, rect.end.x):
            var p: Vector2 = feet + Vector2(dx, dy) - holder.position - sprite.position
            var px := Vector2i(p) + Vector2i(tex.region.position)
            var a: float = img.get_pixelv(px).a
            if a == 0.0:
                empty += 1
            elif a == 1.0:
                solid += 1
    return Vector2i(empty, solid)


func _test_keeper_between_the_layers() -> void:
    var catalog: Node = root.get_node("Catalog")
    var area := KEEPER.size.x * KEEPER.size.y
    for kind in KINDS:
        var asset_id := _register(catalog, kind)
        for state in ["open", "closed"]:
            var world = load("res://scripts/world.gd").new()
            world.objects_node = Node2D.new()
            # The placement on its anchor tile's centre, as LLM-968h snaps it.
            var at := Vector2(TILE.x * 32 + 16, TILE.y * 32 + 16)
            world._place_object({"id": "s1", "asset_id": asset_id, "x": at.x, "y": at.y,
                "current_state": state, "display_name": "Stall"})
            var stall: Node2D = world.placed_objects["s1"]
            var keeper := Node2D.new()
            world._apply_stand_offset_if_applicable(keeper, true, "s1")
            var label: String = "%s %s" % [kind, state]
            _check("%s: keeper on the stand tile" % label, keeper.position,
                Vector2((TILE.x + STAND.x) * 32 + 16, (TILE.y + STAND.y) * 32 + 16))
            _check("%s: keeper drawn before the front (less y)" % label, keeper.position.y < stall.position.y, true)
            var front: Vector2i = _coverage(stall, stall.get_child(0), keeper.position)
            var back = stall.get_meta("back_layer") if stall.has_meta("back_layer") else null
            if state == "open":
                _check("%s: the keeper is clear of the front" % label, front.x, area)
            else:
                _check("%s: the shutters cover where the keeper would be" % label, front.y, area)
            _check("%s: a back layer" % label, back != null, true)
            if back != null:
                var behind_y := float((TILE.y + BEHIND_ROW) * 32 + 16)
                _check("%s: the back sorts before the keeper" % label, back.position.y < keeper.position.y, true)
                _check("%s: the back sorts after the row behind" % label, back.position.y > behind_y, true)
                _check("%s: the back is in the objects layer" % label, back.get_parent() == world.objects_node, true)
                var inner: Sprite2D = back.get_child(0)
                _check("%s: the back lines up with the front" % label,
                    back.position + inner.position, stall.position + (stall.get_child(0) as Sprite2D).position)
                _check("%s: the back's frame" % label, int(inner.texture.region.position.x), FRAME.x * (2 if state == "open" else 3))
                if state == "open":
                    _check("%s: the inside fills behind the keeper" % label, _coverage(back, inner, keeper.position).y, area)
                # Someone arriving at the side door, on the stand tile's row.
                var at_door := Vector2((TILE.x + DOOR.x) * 32 + 16, (TILE.y + DOOR.y) * 32 + 16)
                var door_area := AT_DOOR.size.x * AT_DOOR.size.y
                _check("%s: at the door, drawn over the back and under the front" % label,
                    back.position.y < at_door.y and at_door.y < stall.position.y, true)
                _check("%s: at the door, clear of the front" % label, _coverage(stall, stall.get_child(0), at_door, AT_DOOR).x, door_area)
                _check("%s: at the door, the wall and door behind" % label, _coverage(back, inner, at_door, AT_DOOR).y, door_area)
            keeper.free()
            world.objects_node.free()
            world.free()
    _done()


## The live paths, through event_client's handlers: object_moved (to a
## placement on its tile's top edge, then its bottom edge, where a sort point
## taken from the placement's own y would tie the door row or pass the
## keeper), object_state_changed closed then open (the front's frame swaps,
## the inside goes and comes back with one follower), object_deleted.
func _test_back_layer_lifecycle() -> void:
    var catalog: Node = root.get_node("Catalog")
    var asset_id := _register(catalog, "tiled")
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    # In the tree, so the RemoteTransform2D runs and queue_free lands.
    root.add_child(world.objects_node)
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    var at := Vector2(TILE.x * 32 + 16, TILE.y * 32 + 16)
    world._place_object({"id": "s1", "asset_id": asset_id, "x": at.x, "y": at.y,
        "current_state": "open", "display_name": "Stall"})
    var stall: Node2D = world.placed_objects["s1"]
    _check("lifecycle: open has an inside", stall.has_meta("back_layer"), true)
    for edge in [0.0, 31.0]:
        var to := Vector2((TILE.x + 2) * 32 + 16, (TILE.y + 1) * 32 + edge)
        events._on_object_moved({"id": "s1", "x": to.x, "y": to.y})
        await process_frame
        await process_frame
        var back: Node2D = stall.get_meta("back_layer") if stall.has_meta("back_layer") else null
        _check("lifecycle: an inside after a move (edge %d)" % edge, back != null, true)
        if back == null:
            continue
        var keeper_y := float((TILE.y + 1 + STAND.y) * 32 + 16)
        var behind_y := float((TILE.y + 1 + BEHIND_ROW) * 32 + 16)
        _check("lifecycle: the inside sorts before the keeper (edge %d)" % edge, back.position.y < keeper_y, true)
        _check("lifecycle: the inside sorts after the row behind (edge %d)" % edge, back.position.y > behind_y, true)
        var inner: Sprite2D = back.get_child(0)
        _check("lifecycle: the inside lines up after the move (edge %d)" % edge,
            back.position + inner.position, stall.position + (stall.get_child(0) as Sprite2D).position)
        _check("lifecycle: one follower after the move (edge %d)" % edge,
            stall.get_children().filter(func(c): return c is RemoteTransform2D).size(), 1)
    var first: Node2D = stall.get_meta("back_layer")
    events._on_object_state_changed({"id": "s1", "state": "closed"})
    await process_frame
    _check("lifecycle: closing frees the inside", is_instance_valid(first), false)
    _check("lifecycle: closed shows the closed frame", _front_region_x(stall), FRAME.x)
    _check("lifecycle: closed has its side wall", stall.has_meta("back_layer"), true)
    if stall.has_meta("back_layer"):
        _check("lifecycle: closed's back frame", int((stall.get_meta("back_layer").get_child(0) as Sprite2D).texture.region.position.x), FRAME.x * 3)
    # Straight from closed to open, as a keeper arriving does.
    var wall: Node2D = stall.get_meta("back_layer")
    events._on_object_state_changed({"id": "s1", "state": "open"})
    await process_frame
    _check("lifecycle: opening frees the closed side wall", is_instance_valid(wall), false)
    _check("lifecycle: one back after opening", world.objects_node.get_children().filter(func(c): return c.has_meta("back_layer_of")).size(), 1)
    _check("lifecycle: opening shows the inside", int((stall.get_meta("back_layer").get_child(0) as Sprite2D).texture.region.position.x), FRAME.x * 2)
    _check("lifecycle: one follower after opening",stall.get_children().filter(func(c): return c is RemoteTransform2D).size(), 1)
    events._on_object_state_changed({"id": "s1", "state": "bare"})
    await process_frame
    _check("lifecycle: a state without a back layer clears it", stall.has_meta("back_layer"), false)
    _check("lifecycle: and its follower", stall.get_node_or_null(world.BACK_LAYER_FOLLOW), null)
    events._on_object_state_changed({"id": "s1", "state": "open"})
    await process_frame
    _check("lifecycle: reopening makes an inside", stall.has_meta("back_layer"), true)
    _check("lifecycle: reopened shows the open front", _front_region_x(stall), 0)
    _check("lifecycle: one follower after reopening",
        stall.get_children().filter(func(c): return c is RemoteTransform2D).size(), 1)
    var back: Node2D = stall.get_meta("back_layer")
    events._on_object_deleted({"id": "s1"})
    await process_frame
    await process_frame
    _check("lifecycle: the inside goes with the stall", is_instance_valid(back), false)
    _check("lifecycle: nothing left in the layer", world.objects_node.get_child_count(), 0)
    events.free()
    world.objects_node.queue_free()
    world.free()
    _done()


## A stall's wear (sim.BusinessCondition) moves both its pictures to the
## condition's row: on load, on object_condition_changed, through a change of
## state, and back when it is mended.
func _test_wear_shows_on_both_layers() -> void:
    var catalog: Node = root.get_node("Catalog")
    for kind in KINDS:
        var asset_id := _register(catalog, kind)
        var world = load("res://scripts/world.gd").new()
        world.objects_node = Node2D.new()
        root.add_child(world.objects_node)
        var events = load("res://scripts/event_client.gd").new()
        events.world = world
        var at := Vector2(TILE.x * 32 + 16, TILE.y * 32 + 16)
        world._place_object({"id": "s1", "asset_id": asset_id, "x": at.x, "y": at.y,
            "current_state": "open", "condition": "worn"})
        var stall: Node2D = world.placed_objects["s1"]
        _check("%s: worn on load" % kind, _rows(stall), [1, 1])
        for step in [["badly_worn", 2], ["", 0], ["worn", 1]]:
            events._handle_message(JSON.stringify({"type": "object_condition_changed", "data": {"id": "s1", "condition": step[0]}}))
            await process_frame
            _check("%s: condition '%s'" % [kind, step[0]], _rows(stall), [step[1], step[1]])
            var keeper := Vector2((TILE.x + STAND.x) * 32 + 16, (TILE.y + STAND.y) * 32 + 16)
            _check("%s: the keeper in view, condition '%s'" % [kind, step[0]],
                _coverage(stall, _front(stall), keeper).x, KEEPER.size.x * KEEPER.size.y)
        for state in [["closed", 1, 3], ["open", 0, 2]]:
            events._on_object_state_changed({"id": "s1", "state": state[0]})
            await process_frame
            _check("%s: still worn when %s" % [kind, state[0]], _rows(stall), [1, 1])
            _check("%s: the %s frames" % [kind, state[0]], _columns(stall), [state[1], state[2]])
        events._on_object_condition_changed({"id": "gone", "condition": "worn"})
        events.free()
        world.objects_node.queue_free()
        world.free()
    var plain := {"sheet": "res://assets/trees/well.png", "src_y": 0, "src_h": 64}
    _check("a sheet without worn looks keeps its frame", catalog.worn_look(plain, "worn"), plain)
    _done()


## The smithy tag gives a stall the smithy's exterior, through wear and a change
## of state, and taking the tag off gives the market's back.
func _test_a_trade_has_its_own_exterior() -> void:
    var catalog: Node = root.get_node("Catalog")
    for kind in KINDS:
        var asset_id := _register(catalog, kind)
        catalog.assets[asset_id]["name"] = NAMES[kind]
        var plain := "res://assets/structures/stall-%s.png" % kind
        var smithy := "res://assets/structures/stall-%s-smithy.png" % kind
        _check("%s: the smithy's sheet" % kind, catalog.trade_sheet(plain, "smithy"), smithy)
        # The database names only the market's sheet: loading the catalog brings
        # the trade's.
        catalog.sheet_cache.clear()
        var entry: Dictionary = catalog.assets[asset_id].duplicate()
        entry.merge({"id": asset_id, "category": "structure"})
        catalog._on_catalog_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(),
            JSON.stringify([entry]).to_utf8_buffer(), HTTPRequest.new())
        _check("%s: the catalog loads the smithy's sheet" % kind, catalog.sheet_cache.has(smithy), true)
        var world = load("res://scripts/world.gd").new()
        world.objects_node = Node2D.new()
        root.add_child(world.objects_node)
        var events = load("res://scripts/event_client.gd").new()
        events.world = world
        var at := Vector2(TILE.x * 32 + 16, TILE.y * 32 + 16)
        world._place_object({"id": "s1", "asset_id": asset_id, "x": at.x, "y": at.y,
            "current_state": "open", "condition": "worn", "tags": ["business", "smithy"]})
        var stall: Node2D = world.placed_objects["s1"]
        _check("%s: a smithy on load" % kind, _sheets(stall), [smithy, smithy])
        _check("%s: and worn" % kind, _rows(stall), [1, 1])
        _check("%s: its chimney smokes" % kind, stall.get_node("ChimneySmoke").lit, true)
        _check_forge_fire(kind, stall)
        events._on_object_state_changed({"id": "s1", "state": "closed"})
        await process_frame
        _check("%s: a smithy when shut" % kind, _sheets(stall), [smithy, smithy])
        _check("%s: the fire out when shut" % kind, stall.get_node("ChimneySmoke").lit, false)
        _check("%s: no forge fire when shut" % kind, _fire_of(stall), null)
        for step in [[["business"], plain], [["smithy"], smithy]]:
            events._handle_message(JSON.stringify({"type": "village_object_tags_updated", "data": {"id": "s1", "tags": step[0]}}))
            await process_frame
            _check("%s: tagged %s" % [kind, step[0]], _sheets(stall), [step[1], step[1]])
        events.free()
        world.objects_node.queue_free()
        world.free()
    _check("a stall with no exterior for the trade keeps its own", catalog.trade_sheet("res://assets/trees/well.png", "smithy"), "")
    _done()


## An open smithy's forge fire: its own frames, lined up over the forge's mouth
## in the inside picture (stalls.py FIRE_BOX, frame px (30, 96)), a different
## frame at each step and every frame in turn.
func _check_forge_fire(kind: String, stall: Node2D) -> void:
    var fire: Sprite2D = _fire_of(stall)
    _check("%s: a forge fire" % kind, fire != null, true)
    if fire == null:
        return
    var back: Sprite2D = stall.get_meta("back_layer").get_child(0)
    _check("%s: the fire's frames" % kind, fire.texture.resource_path, "res://assets/structures/stall-fire-%s-smithy.png" % kind)
    _check("%s: the fire over the forge's mouth" % kind, fire.position - back.position, Vector2(30, 96))
    _check("%s: under the lantern" % kind, fire.get_index() < _lamp_of(stall).get_index(), true)
    var seen := {fire.frame: true}
    var repeats := 0
    for i in 60:
        var was := fire.frame
        fire._process(1.0)
        repeats += 1 if fire.frame == was else 0
        seen[fire.frame] = true
    _check("%s: never the same frame twice running" % kind, repeats, 0)
    _check("%s: every frame shows" % kind, seen.size(), ForgeFire.FRAMES)


func _fire_of(stall: Node2D) -> Sprite2D:
    for child in (stall.get_meta("back_layer") as Node2D).get_children():
        if child.get_script() == ForgeFire:
            return child
    return null


## The sheets a stall's front and back pictures are cut from.
func _sheets(stall: Node2D) -> Array:
    var back: Sprite2D = stall.get_meta("back_layer").get_child(0)
    return [_front(stall).texture.atlas.resource_path, back.texture.atlas.resource_path]


## The live front sprite of a stall.
func _front(stall: Node2D) -> Sprite2D:
    for c in stall.get_children():
        if c is Sprite2D and not c.is_queued_for_deletion():
            return c
    return null


## The sheet columns (LAYERS) of a stall's front and back pictures.
func _columns(stall: Node2D) -> Array:
    var back: Sprite2D = stall.get_meta("back_layer").get_child(0)
    return [int(_front(stall).texture.region.position.x) / FRAME.x, int(back.texture.region.position.x) / FRAME.x]


## The sheet rows of a stall's front and back pictures.
func _rows(stall: Node2D) -> Array:
    var front := int(_front(stall).texture.region.position.y) / FRAME.y
    var back: Sprite2D = stall.get_meta("back_layer").get_child(0)
    return [front, int(back.texture.region.position.y) / FRAME.y]


## The source x of the front's live sprite (the one not queued for freeing).
func _front_region_x(stall: Node2D) -> int:
    for c in stall.get_children():
        if c is Sprite2D and not c.is_queued_for_deletion():
            return int((c as Sprite2D).texture.region.position.x)
    return -1


## Catalog.get_state's fallback for an unknown state never answers with a
## back layer, even listed first (LLM-1118).
func _test_fallback_skips_the_back_layer() -> void:
    var catalog: Node = root.get_node("Catalog")
    catalog.assets["back-first"] = {"states": [
        {"state": "open-back", "tags": ["back_layer"]},
        {"state": "open", "tags": ["occupied"]}]}
    _check("fallback: not the back layer", catalog.get_state("back-first", "gone").get("state", ""), "open")
    _check("fallback: the back layer by its own name", catalog.get_state("back-first", "open-back").get("state", ""), "open-back")
    _check("fallback: the back layer for open", catalog.get_back_layer_state("back-first", "open").get("state", ""), "open-back")
    catalog.assets.erase("back-first")
    _done()


func _lamp_of(stall: Node2D) -> Node2D:
    for child in (stall.get_meta("back_layer") as Node2D).get_children():
        if child is StallLamp:
            return child
    return null


func _test_lamp_in_an_open_stall_at_night() -> void:
    var asset_id := _register(root.get_node("Catalog"), "tiled")
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    world._phase_pos = 1.0
    world._place_object({"id": "s1", "asset_id": asset_id, "x": 112.0, "y": 176.0,
        "current_state": "open", "display_name": "Stall"})
    var stall: Node2D = world.placed_objects["s1"]
    var lamp := _lamp_of(stall)
    _check("open: a lantern", lamp != null, true)
    _check("open: a market stall has no forge fire", _fire_of(stall), null)
    _check("open: lined up with the stall", lamp.position.y + (stall.get_meta("back_layer") as Node2D).position.y, stall.position.y)
    _check("night: lit", lamp.visible and lamp.light.enabled and lamp.light.energy > 1.0, true)
    world._phase_pos = 0.0
    lamp._process(0.0)
    _check("day: no lantern, no light", lamp.visible or lamp.light.enabled, false)
    world._phase_pos = 1.0
    stall.set_meta("current_state", "closed")
    world.sync_back_layer(stall)
    _check("shut: no lantern", _lamp_of(stall), null)
    world.objects_node.free()
    world.free()
    _done()


## LLM-1232: a click on a stall in the editor selects the stall, never its
## back layer. The back is a sibling node in the objects layer with a sprite of
## its own, sorting lower than the stall, so a nearest-node pick landed on it
## for most clicks on the booth: no asset id (a 0x0 outline at the wrong place)
## and no object id (no loiter pin).
func _test_editor_click_picks_the_stall() -> void:
    var asset_id := _register(root.get_node("Catalog"), "tiled")
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    world.objects_node.name = "Objects"
    world.add_child(world.objects_node)
    world._place_object({"id": "s1", "asset_id": asset_id, "x": 112.0, "y": 176.0,
        "current_state": "open", "display_name": "Stall"})
    var stall: Node2D = world.placed_objects["s1"]
    var back: Node2D = stall.get_meta("back_layer") if stall.has_meta("back_layer") else null
    _check("pick: the stall has a back layer", back != null, true)
    var editor = load("res://scripts/editor.gd").new()
    editor.world = world
    var tooltip = load("res://scripts/object_tooltip.gd").new()
    tooltip.world = world
    if back != null:
        # On the back's own sort point, where it is the nearer of the two.
        for at in [back.position, stall.position, stall.position + Vector2(0.0, -40.0)]:
            _check("pick: %s selects the stall" % str(at), editor._find_object_at_world(at), stall)
            _check("pick: %s hovers the stall" % str(at), tooltip._find_object_at_world(at), stall)
    editor.free()
    tooltip.free()
    world.free()
    _done()
