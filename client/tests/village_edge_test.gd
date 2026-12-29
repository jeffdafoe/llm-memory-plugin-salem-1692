extends SceneTree

## Headless harness for client/scripts/village_edge.gd and the camera's outline
## (LLM-1564): the thick woods round the village, and a view that never shows what
## lies behind them.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/village_edge_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Edge := preload("res://scripts/village_edge.gd")
const Sheet := preload("res://scripts/village_edge_sheet.gd")
const Terrain := preload("res://scripts/terrain.gd")

const TESTS := [
    "_test_no_woods",
    "_test_where_trees_stand",
    "_test_depth_on_a_road",
    "_test_seasons",
    "_test_editing",
    "_test_closed_road",
    "_test_travelers",
    "_test_view_stays_in_sight",
    "_test_view_reaches_everything",
    "_test_view_slides",
    "_test_view_glides_round_a_corner",
    "_test_view_of_the_whole_village",
    "_test_panel_loosens_the_view",
    "_test_view_in_the_editor",
    "_test_world_refreshes_the_edge",
]

const WIDTH := 160
const HEIGHT := 120
const PAD := Vector2i(40, 30)

const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _edge: Node2D = null
var _layer: Node2D = null
var _camera: Camera2D = null
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _layer = Node2D.new()
        root.add_child(_layer)
        _edge = Edge.new()
        root.add_child(_edge)
        _camera = load("res://scripts/camera.gd").new()
        root.add_child(_camera)
        _camera.map_bounds = Rect2(Vector2(-PAD) * 32.0, Vector2(WIDTH, HEIGHT) * 32.0)
        _camera.ZOOM_MIN = 0.05
        await call(t)
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
        for node in [_camera, _edge, _layer]:
            node.free()
    print("\n[village_edge_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[village_edge_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done(test: String) -> void:
    _completed[test] = true


## Grass with a crooked belt of woods, deep in the south-west corner. A road leaves
## in the north and in the west, a river in the east.
func _land(woods: bool = true) -> Array:
    var map: Array = []
    for y in HEIGHT:
        var row: Array = []
        for x in WIDTH:
            var from_edge := mini(mini(x, y), mini(WIDTH - 1 - x, HEIGHT - 1 - y))
            var tile := Terrain.LIGHT_GRASS
            if woods and (from_edge < 7 + int(4.0 * sin(x * 0.2) + 3.0 * sin(y * 0.3)) or (x < 40 and y > 80)):
                tile = Terrain.THICK_WOODS
            if y < 60 and absi(x - 70) < 2 or x < 70 and absi(y - 60) < 2:
                tile = Terrain.DIRT
            if x > 100 and absi(y - 40) < 5:
                tile = Terrain.DEEP_WATER
            row.append(tile)
        map.append(row)
    return map


func _grow(woods: bool = true) -> Array:
    var map := _land(woods)
    _edge.set_land(map, WIDTH, HEIGHT, -PAD, _layer, 10)
    return map


## The trees that stand: [name, tile of the map], from the nodes that draw them.
func _trees() -> Array:
    var out := []
    for row in _edge._rows:
        for tree in row.draw.get_connections()[0]["callable"].get_bound_arguments()[1]:
            out.append([tree[0], Vector2i((tree[1] as Vector2).floor()) - Vector2i(Edge.MARGIN, Edge.MARGIN), tree[3]])
    return out


func _ground(map: Array, at: Vector2i) -> int:
    return map[clampi(at.y, 0, HEIGHT - 1)][clampi(at.x, 0, WIDTH - 1)]


func _test_no_woods() -> void:
    _grow(false)
    _check("nothing is drawn", _edge.visible, false)
    _check("no trees", _edge.tree_count, 0)
    _camera.view_limits = _edge.limits
    _camera.position = Vector2(-99999, -99999)
    _camera._clamp_position()
    var half: Vector2 = _camera.get_viewport_rect().size / 2.0
    _check("the view stops at the map", _camera.position, _camera.map_bounds.position + half)
    # A map that is all woods has nothing to keep the view to either.
    var wild: Array = []
    for y in HEIGHT:
        var row: Array = []
        row.resize(WIDTH)
        row.fill(Terrain.THICK_WOODS)
        wild.append(row)
    _edge.set_land(wild, WIDTH, HEIGHT, -PAD, _layer, 10)
    _check("no limits in a map that is all woods", _edge.limits, {})
    # Woods that go away take everything along.
    _grow()
    _check("woods stand", _edge.tree_count > 100, true)
    _grow(false)
    _check("and are gone", [_edge.tree_count, _edge._rows.size(), _edge.limits], [0, 0, {}])
    _done("_test_no_woods")


func _test_where_trees_stand() -> void:
    var map := _grow()
    var trees := _trees()
    _check("every tree is on a row", trees.size(), _edge.tree_count)
    var astray := 0
    var past := 0
    var over_road := 0
    var small_north := 0
    var small_south := 0
    var unknown := {}
    for tree in trees:
        var at: Vector2i = tree[1]
        var outside := at.x < 0 or at.y < 0 or at.x >= WIDTH or at.y >= HEIGHT
        var ground := _ground(map, at)
        if not Sheet.FRAMES.has(tree[0]):
            unknown[tree[0]] = true
        if outside:
            past += 1
            if ground == Terrain.DIRT:
                over_road += 1
            if ground == Terrain.DEEP_WATER:
                astray += 1
        elif ground != Terrain.THICK_WOODS:
            astray += 1
        if str(tree[0]).ends_with("@s"):
            if at.y < 20 and at.x > 45 and at.x < 110:
                small_north += 1
            if at.y > 100 and at.x > 50:
                small_south += 1
    _check("no tree on open ground or water", astray, 0)
    _check("the woods go on past the map", past > 100, true)
    _check("they close over a road past the map", over_road > 0, true)
    _check("every tree is on the sheet", unknown.keys(), [])
    _check("the trees get small in the south", small_south > 10, true)
    _check("and not in the north", small_north, 0)
    _done("_test_where_trees_stand")


func _test_depth_on_a_road() -> void:
    _grow()
    var m: int = Edge.MARGIN
    _check("the open village has no depth", _edge.depth_at(80 + m, 60 + m), 0.0)
    _check("the road is as deep as the trees beside it",
            absf(_edge.depth_at(70 + m, m) - _edge.depth_at(76 + m, m)) < 2.0, true)
    _check("and dark at the edge of the map", _edge.depth_at(70 + m, m) > Edge.SHADE_BEGINS - 1.0, true)
    # Trees get darker with their depth.
    var light := {true: 0.0, false: 0.0}
    var count := {true: 0, false: 0}
    for tree in _trees():
        var deep: bool = _edge.depth_at(tree[1].x + m, tree[1].y + m) > 8.0
        light[deep] += tree[2]
        count[deep] += 1
    _check("deep trees are darker", light[true] / count[true] < 0.5 * light[false] / count[false], true)
    _done("_test_depth_on_a_road")


func _test_seasons() -> void:
    _check("looks", [Edge.look_for("spring", false), Edge.look_for("", false), Edge.look_for("autumn", false),
            Edge.look_for("winter", false), Edge.look_for("winter", true), Edge.look_for("autumn", true)],
            ["summer", "summer", "autumn", "winter", "snowy", "snowy"])
    _edge.set_look("autumn")
    _grow()
    var before := _trees()
    _check("woods that come later have the season", _edge._sheet.resource_path, "res://assets/trees/edge-woods-autumn.png")
    var size: Vector2 = _edge._sheet.get_size()
    for look in Edge.DARK:
        _edge.set_look(look)
        _check("%s has its sheet" % look, _edge._sheet.resource_path, "res://assets/trees/edge-woods-%s.png" % look)
        _check("%s has the same layout" % look, _edge._sheet.get_size(), size)
        _check("%s has its dark" % look, _edge._trees_material.get_shader_parameter("dark"), Edge.DARK[look]["dark"])
    _check("no tree moved", _trees(), before)
    for name in Sheet.FRAMES:
        if not Rect2(Vector2.ZERO, size).encloses(Sheet.FRAMES[name]):
            _check("%s lies on the sheet" % name, false, true)
    _done("_test_seasons")


func _test_editing() -> void:
    _grow()
    _edge.set_editing(true)
    _check("no dark over the ground", _edge._end.visible, false)
    _check("thin trees", is_equal_approx(_edge._rows[0].modulate.a, Edge.EDITING_ALPHA), true)
    _grow()
    _check("thin after a stroke of the brush too", is_equal_approx(_edge._rows[0].modulate.a, Edge.EDITING_ALPHA), true)
    _edge.set_editing(false)
    _check("dark again", [_edge._end.visible, _edge._rows[0].modulate.a], [true, 1.0])
    _done("_test_editing")


func _trees_with_places() -> Array:
    var out := []
    for row in _edge._rows:
        out.append_array(row.draw.get_connections()[0]["callable"].get_bound_arguments()[1])
    return out


## What lies on a closed road (LLM-1629): no tree on it, none before the road, and a thicket at
## both of its ends as long as it lies there.
func _test_closed_road() -> void:
    _edge.set_land(_land(), WIDTH, HEIGHT, -PAD, _layer, 10)
    _edge.set_look("summer")
    var drawn := func() -> Array:
        var feet: Array = []
        for tree in _trees_with_places():
            var size: Vector2 = (Sheet.FRAMES[tree[0]] as Rect2).size * Edge.RENDER_SCALE
            var foot: Vector2 = ((tree[1] - Vector2(_edge.pad)) * 32.0).round()
            if not _edge.on_a_closed_road(foot, Rect2(foot - size * Edge.ANCHOR, size)):
                feet.append(foot)
        return feet
    var before: int = drawn.call().size()
    var children: int = _layer.get_child_count()
    # A road in the middle of the woods, from north to south.
    var middle := Vector2.ZERO
    for y in range(20, HEIGHT - 20):
        for x in range(8, WIDTH - 8):
            if middle == Vector2.ZERO and _edge.depth_at(x + Edge.MARGIN, y + Edge.MARGIN) > 3.0 and _edge._ground[(y + Edge.MARGIN) * _edge.grid_w + x + Edge.MARGIN] == Terrain.THICK_WOODS:
                middle = (Vector2(x, y) - Vector2(PAD)) * 32.0
    var picture := Rect2(middle - Vector2(134, 90), Vector2(268, 180))
    var road := Rect2(middle - Vector2(64, 80), Vector2(128, 160))
    var closed: Array[Dictionary] = [{"picture": picture, "road": road, "art": null, "west_east": false}]
    _edge.set_closed_roads(closed)
    var after: Array = drawn.call()
    _check("trees make room", after.size() < before, true)
    _check("none stands on it", after.any(func(foot): return _edge._from_middle(closed[0], foot) < 0.95), false)
    _check("a thicket grows", _edge._thickets.size() > 0 and _layer.get_child_count() > children, true)
    _check("at its ends, not on it", _edge._thickets.any(func(tree): return _edge._lies_at(closed[0], tree.position)), false)
    _check("and not along the road", _edge._thickets.any(func(tree): return tree.position.y < picture.position.y - 24.0 or tree.position.y > picture.end.y + 24.0), false)
    _edge.set_look("winter")
    _edge.set_closed_roads([] as Array[Dictionary])
    await process_frame
    _check("the road is open: every tree is back", drawn.call().size(), before)
    _check("and the thicket is gone", _layer.get_child_count(), children)
    _check("in the open nothing is dark", _edge.shade_at(Vector2(WIDTH / 2.0, HEIGHT / 2.0) * 32.0 - Vector2(PAD) * 32.0), Color.WHITE)
    _check("deep in the woods it is", _edge.shade_at(-Vector2(PAD) * 32.0 - Vector2(320, 320)).v < 0.6, true)
    var world = load("res://scripts/world.gd").new()
    _check("the washout's water runs", world._flow_material("res://assets/roads/road-washout.png") != null, true)
    _check("the mire stands still", world._flow_material("res://assets/roads/road-mire.png"), null)
    world.free()
    _done("_test_closed_road")


func _test_travelers() -> void:
    var at := func(x: float) -> Vector2: return Vector2(x + 0.5 - PAD.x, 60.5 - PAD.y) * 32.0
    _check("seen everywhere without woods", _edge.seen_on_the_way(at.call(0)), 1.0)
    _grow()
    _check("not seen on the last tile", _edge.seen_on_the_way(at.call(0)), 0.0)
    var half: float = _edge.seen_on_the_way(at.call(2))
    _check("half seen on the way", half > 0.2 and half < 0.8, true)
    _check("seen in the village", _edge.seen_on_the_way(at.call(5)), 1.0)
    _done("_test_travelers")


## Every place the camera can be moved to, at some zooms.
func _targets() -> Array:
    var out := []
    for y in range(-60, HEIGHT + 60, 9):
        for x in range(-60, WIDTH + 60, 9):
            out.append(Vector2(x - PAD.x, y - PAD.y) * 32.0)
    return out


## No view shows only the dark: at each end of it lies something in sight.
func _test_view_stays_in_sight() -> void:
    _grow()
    _camera.view_limits = _edge.limits
    var size: Vector2 = _camera.get_viewport_rect().size
    for zoom in [0.7, 1.0, 2.0]:
        _camera.zoom = Vector2.ONE * zoom
        var blind := 0
        for target in _targets():
            var at: Vector2 = _camera._clamp_position_value(target)
            var tile := Vector2i((at / 32.0).floor()) + PAD + Vector2i(Edge.MARGIN, Edge.MARGIN)
            if _edge.depth_at(tile.x, tile.y) >= Edge.SIGHT:
                blind += 1
        _check("zoom %.1f: the middle of the view is in sight" % zoom, blind, 0)
    # In the south-west corner the view stops at the woods, not at the map.
    _camera.zoom = Vector2.ONE * 2.0
    var corner: Vector2 = _camera._clamp_position_value(Vector2(-99999, (112 - PAD.y) * 32.0))
    _check("the deep corner keeps the view out", corner.x - size.x / 4.0 > (12 - PAD.x) * 32.0, true)
    _done("_test_view_stays_in_sight")


func _test_view_reaches_everything() -> void:
    var map := _grow()
    _camera.view_limits = _edge.limits
    var size: Vector2 = _camera.get_viewport_rect().size
    for zoom in [0.4, 0.7, 1.0, 3.0]:
        _camera.zoom = Vector2.ONE * zoom
        var hidden := 0
        for y in range(0, HEIGHT, 3):
            for x in range(0, WIDTH, 3):
                if map[y][x] == Terrain.THICK_WOODS:
                    continue
                var tile := Rect2(Vector2(x - PAD.x, y - PAD.y) * 32.0, Vector2(32, 32))
                var at: Vector2 = _camera._clamp_position_value(tile.get_center())
                if not Rect2(at - size / (2.0 * zoom), size / zoom).grow(0.5).encloses(tile):
                    hidden += 1
        _check("zoom %.1f: every open tile can be seen" % zoom, hidden, 0)
    _done("_test_view_reaches_everything")


## A small move of the hand never throws the view far.
func _test_view_slides() -> void:
    _grow()
    _camera.view_limits = _edge.limits
    for zoom in [0.7, 1.0]:
        _camera.zoom = Vector2.ONE * zoom
        for along in ["x", "y"]:
            var worst := 0.0
            for side in [-99999.0, 99999.0]:
                var last := Vector2.INF
                for step in 900:
                    var target := Vector2(side, (step * 0.15 - PAD.y) * 32.0) if along == "y" else Vector2((step * 0.2 - PAD.x) * 32.0, side)
                    var at: Vector2 = _camera._clamp_position_value(target)
                    if last != Vector2.INF:
                        worst = maxf(worst, at.distance_to(last))
                    last = at
            _check("zoom %.1f, along %s: the view slides (worst step %d px)" % [zoom, along, worst], worst < 100.0, true)
    _done("_test_view_slides")


## A glide to a villager keeps to the outline at every step, and to limits that
## change on the way.
func _test_view_glides_round_a_corner() -> void:
    # A glide stands on whole screen pixels, and one of the headless window's own is
    # about 20 of the village's.
    var was_size := root.size
    root.size = Vector2i(1280, 720)
    _grow()
    _camera.view_limits = _edge.limits
    _camera.zoom = Vector2.ONE * 3.0
    # The two places whose straight way cuts the deepest through the woods.
    var from := Vector2.ZERO
    var to := Vector2.ZERO
    var deepest := 0.0
    for y in range(60, HEIGHT, 4):
        for x in range(0, 60, 4):
            var a: Vector2 = _camera._clamp_position_value(Vector2(0 - PAD.x, y - PAD.y) * 32.0)
            var b: Vector2 = _camera._clamp_position_value(Vector2(x - PAD.x, HEIGHT - PAD.y) * 32.0)
            var middle := (a + b) / 2.0
            var off: float = middle.distance_to(_camera._clamp_position_value(middle))
            if off > deepest:
                deepest = off
                from = a
                to = b
    _check("a straight way leaves the outline", deepest > 32.0, true)
    _camera.position = from
    var end: Vector2 = _camera._clamp_position_value(to)
    _camera.center_on(to)
    var astray := 0
    var steps := 0
    while _camera._center_on_tween.is_running() and steps < 600:
        await process_frame
        steps += 1
        if _camera.position.distance_to(_camera._clamp_position_value(_camera.position)) > 1.0:
            astray += 1
    _check("no step of the glide does", [astray, steps > 2], [0, true])
    _check("it arrives", _camera.position.distance_to(end) < 1.0, true)

    # The woods grow while the view is on its way to a place that they close.
    _camera.position = from
    _camera.center_on(to)
    await process_frame
    var map := _land()
    for y in range(HEIGHT - 45, HEIGHT):
        for x in range(0, 90):
            map[y][x] = Terrain.THICK_WOODS
    _edge.set_land(map, WIDTH, HEIGHT, -PAD, _layer, 10)
    _camera.view_limits = _edge.limits
    _check("the old end is closed now", end.distance_to(_camera._clamp_position_value(end)) > 32.0, true)
    astray = 0
    steps = 0
    while _camera._center_on_tween.is_running() and steps < 600:
        await process_frame
        steps += 1
        if _camera.position.distance_to(_camera._clamp_position_value(_camera.position)) > 1.0:
            astray += 1
    _check("the rest of the glide keeps to the new outline", [astray, steps > 2], [0, true])
    root.size = was_size
    _done("_test_view_glides_round_a_corner")


func _test_view_of_the_whole_village() -> void:
    _grow()
    _camera.view_limits = _edge.limits
    _camera.zoom = Vector2.ONE * 0.08
    var a: Vector2 = _camera._clamp_position_value(Vector2(-9999, -9999))
    var b: Vector2 = _camera._clamp_position_value(Vector2(9999, 9999))
    _check("zoomed out, the village stands still", a.distance_to(b) < 64.0, true)
    var middle: Vector2 = _camera.map_bounds.get_center()
    _check("in the middle", a.distance_to(middle) < 12 * 32.0, true)
    _done("_test_view_of_the_whole_village")


func _test_panel_loosens_the_view() -> void:
    _grow()
    _camera.view_limits = _edge.limits
    var free: Vector2 = _camera._clamp_position_value(Vector2(-99999, 0))
    var panel := Control.new()
    panel.size = Vector2(240, _camera.get_viewport_rect().size.y)
    root.add_child(panel)
    _camera.register_ui_panel(panel, true)
    var beside: Vector2 = _camera._clamp_position_value(Vector2(-99999, 0))
    _check("the view goes on by the width of the panel", free.x - beside.x, 240.0)
    panel.free()
    _done("_test_panel_loosens_the_view")


func _test_view_in_the_editor() -> void:
    _grow()
    _camera.view_limits = _edge.limits
    _camera.editor_active = true
    var half: Vector2 = _camera.get_viewport_rect().size / 2.0
    _check("the editor sees the whole map", _camera._clamp_position_value(Vector2(-99999, 99999)),
            Vector2(_camera.map_bounds.position.x + half.x, _camera.map_bounds.end.y - half.y))
    _done("_test_view_in_the_editor")


## The real world.gd: new land, a stroke of the brush and a season reach the woods.
func _test_world_refreshes_the_edge() -> void:
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    var world: Node2D = quiet.new()
    var objects := Node2D.new()
    objects.name = "Objects"
    world.add_child(objects)
    root.add_child(world)
    world.objects_node = objects
    world.map_width = WIDTH
    world.map_height = HEIGHT
    world.first_tile = -PAD
    world.village_edge = Edge.new()
    world.add_child(world.village_edge)
    world.terrain_renderer = load("res://scripts/terrain_renderer.gd").new()
    world.add_child(world.terrain_renderer)
    world._edge_timer = Timer.new()
    world._edge_timer.one_shot = true
    world._edge_timer.wait_time = 0.05
    world._edge_timer.timeout.connect(world._refresh_edge)
    world.add_child(world._edge_timer)
    var changes := [0]
    world.edge_changed.connect(func() -> void: changes[0] += 1)

    world.map_data = _land(false)
    var bytes := PackedByteArray()
    for row in _land():
        for tile in row:
            bytes.append(tile)
    world.set_terrain_bytes(bytes, WIDTH, HEIGHT, -PAD)
    _check("the village's land brings its woods", [changes[0], world.village_edge.tree_count > 100], [1, true])
    _check("they stand among the objects", objects.get_child_count(), world.village_edge._rows.size())

    world.village_season = "winter"
    world.set_snow_tier("deep")
    _check("snow lies on them", world.village_edge.look, "snowy")
    world.set_snow_tier("none")
    _check("and melts", world.village_edge.look, "winter")

    var count: int = world.village_edge.tree_count
    for y in range(40, 60):
        for x in range(85, 100):
            world.paint_terrain(x - PAD.x, y - PAD.y, Terrain.THICK_WOODS)
    _check("the woods wait for the end of the stroke", world.village_edge.tree_count, count)
    await create_timer(0.3).timeout
    _check("then they grow", world.village_edge.tree_count > count, true)
    _check("once", changes[0], 2)

    var guest := Node2D.new()
    world.add_child(guest)
    guest.position = Vector2(0.5 - PAD.x, 60.5 - PAD.y) * 32.0
    world._show_on_the_way("vstr-0123abcd", guest)
    _check("a visitor on the last tile is not seen", guest.modulate.a, 0.0)
    guest.modulate.a = 1.0
    world._show_on_the_way("019e5f00-c401-7a10-9e00-000000000001", guest)
    _check("a villager there is", guest.modulate.a, 1.0)
    # He waits there while the woods go: nothing hides him any more.
    world.placed_npcs["vstr-0123abcd"] = guest
    world._show_on_the_way("vstr-0123abcd", guest)
    _check("he is hidden first", guest.modulate.a, 0.0)
    world.map_data = _land(false)
    world._refresh_edge()
    _check("a visitor who waits is seen when the woods are gone", guest.modulate.a, 1.0)
    world.placed_npcs.clear()
    world.free()
    _done("_test_world_refreshes_the_edge")
