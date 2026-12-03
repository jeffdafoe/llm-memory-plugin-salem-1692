extends SceneTree

## Headless harness for the painted market stalls (LLM-968h, LLM-1118): a
## keeper inside a stall is seen between the booth's inside and its front.
## Places each painted stall the way world.gd does (_place_object, the catalog
## values migration LLM-1118-deep-stalls sets) with a keeper inside
## (_apply_stand_offset_if_applicable) and checks what the look depends on:
##   - the keeper stands on the stand tile, a row behind the stall's anchor;
##   - the keeper's y is less than the stall's, so the y-sorted layer they
##     share (z_index 10 both) draws the keeper first, under the front (on
##     the anchor's own row the two would tie, and a tie goes to tree order,
##     which draws villagers last);
##   - over the keeper (hat to counter) the front's own pixels are empty when
##     it is open (the keeper shows) and solid when it is closed (the
##     shutters are up);
##   - open, the inside (state open-back, tagged back_layer) is a node of its
##     own in the objects layer, sorting between the door row and the
##     keeper, its art lined up with the front's and solid behind the keeper;
##     it follows the stall when the stall moves, goes when the stall closes,
##     and goes with the stall when the stall is freed. Closed has none.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/stall_keeper_view_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_keeper_between_the_layers",
    "_test_back_layer_lifecycle",
]

const KINDS := ["wood", "tiled", "fancy"]
## As migration LLM-1118-deep-stalls sets them.
const ANCHOR_Y := 100.0 / 120.0
const FRAME := Vector2i(128, 240)
const STAND := Vector2i(0, -1)
const DOOR_ROW := -2
## What shows of the keeper, world px from their feet: from the top of the
## tallest hat (70 px up) to the long counter's top, between the posts.
const KEEPER := Rect2i(-12, -70, 22, 40)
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
    var sheet: String = "res://assets/trees/stall-%s.png" % kind
    catalog.sheet_cache[sheet] = load(sheet)
    var asset_id: String = "stall-" + kind
    catalog.assets[asset_id] = {"anchor_x": 0.5, "anchor_y": ANCHOR_Y, "render_scale": 1.0,
        "visible_when_inside": true, "stand_offset_x": STAND.x, "stand_offset_y": STAND.y,
        "states": [
            {"state": "open", "sheet": sheet, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["occupied"]},
            {"state": "closed", "sheet": sheet, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["unoccupied"]},
            {"state": "open-back", "sheet": sheet, "src_x": FRAME.x * 2, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["back_layer"]}]}
    return asset_id


## Counts of empty and solid pixels of `sprite` under the keeper's rect.
## `holder` is the node whose position the sprite's is relative to.
func _coverage(holder: Node2D, sprite: Sprite2D, keeper: Vector2) -> Vector2i:
    var tex: AtlasTexture = sprite.texture
    var img: Image = tex.atlas.get_image()
    var empty := 0
    var solid := 0
    for dy in range(KEEPER.position.y, KEEPER.end.y):
        for dx in range(KEEPER.position.x, KEEPER.end.x):
            var p: Vector2 = keeper + Vector2(dx, dy) - holder.position - sprite.position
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
                _check("%s: an inside layer" % label, back != null, true)
                if back != null:
                    var door_y := float((TILE.y + DOOR_ROW) * 32 + 16)
                    _check("%s: the inside sorts before the keeper" % label, back.position.y < keeper.position.y, true)
                    _check("%s: the inside sorts after the door row" % label, back.position.y > door_y, true)
                    _check("%s: the inside is in the objects layer" % label, back.get_parent() == world.objects_node, true)
                    var inner: Sprite2D = back.get_child(0)
                    _check("%s: the inside lines up with the front" % label,
                        back.position + inner.position, stall.position + (stall.get_child(0) as Sprite2D).position)
                    _check("%s: the inside fills behind the keeper" % label, _coverage(back, inner, keeper.position).y, area)
            else:
                _check("%s: the shutters cover where the keeper would be" % label, front.y, area)
                _check("%s: no inside layer" % label, back == null, true)
            keeper.free()
            world.objects_node.free()
            world.free()
    _done()


func _test_back_layer_lifecycle() -> void:
    var catalog: Node = root.get_node("Catalog")
    var asset_id := _register(catalog, "tiled")
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    # In the tree, so the RemoteTransform2D runs and queue_free lands.
    root.add_child(world.objects_node)
    var at := Vector2(TILE.x * 32 + 16, TILE.y * 32 + 16)
    world._place_object({"id": "s1", "asset_id": asset_id, "x": at.x, "y": at.y,
        "current_state": "open", "display_name": "Stall"})
    var stall: Node2D = world.placed_objects["s1"]
    var back: Node2D = stall.get_meta("back_layer") if stall.has_meta("back_layer") else null
    _check("lifecycle: open has an inside", back != null, true)
    var lift: float = back.position.y - stall.position.y
    # Moved (the editor's drag, object_moved): the inside follows.
    stall.position += Vector2(64, 32)
    await process_frame
    await process_frame
    _check("lifecycle: the inside follows a move", back.position, stall.position + Vector2(0, lift))
    # Closed (object_state_changed): the inside goes.
    stall.set_meta("current_state", "closed")
    world.sync_back_layer(stall)
    await process_frame
    _check("lifecycle: closing frees the inside", is_instance_valid(back), false)
    _check("lifecycle: closed has no inside", stall.has_meta("back_layer"), false)
    _check("lifecycle: closed has no follower", stall.get_node_or_null(world.BACK_LAYER_FOLLOW), null)
    # Open again, then the stall freed (deleted, or the reconnect rebuild).
    stall.set_meta("current_state", "open")
    world.sync_back_layer(stall)
    back = stall.get_meta("back_layer") if stall.has_meta("back_layer") else null
    _check("lifecycle: reopening makes one inside", back != null, true)
    _check("lifecycle: one follower", stall.get_children().filter(func(c): return c is RemoteTransform2D).size(), 1)
    stall.queue_free()
    await process_frame
    await process_frame
    _check("lifecycle: the inside goes with the stall", is_instance_valid(back), false)
    _check("lifecycle: nothing left in the layer", world.objects_node.get_child_count(), 0)
    world.objects_node.queue_free()
    world.free()
    _done()
