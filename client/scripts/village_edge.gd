extends Node2D
## The village's edge (LLM-1564): thick woods round the land that sink into the
## dark, so that nobody sees that the map is a rectangle.
##
## The woods are a kind of ground, Terrain.THICK_WOODS in the map data, and the
## engine lets nobody walk on it. This node draws them: a dark floor, still trees
## from one sheet a season, and the dark they end in. The trees are not village
## objects, so nobody can fell them. Past the map's edge the woods go on for
## MARGIN tiles, also over a road, which stays open to walkers up to its last
## tile; only water goes on as water.
##
## Everything comes from two numbers per tile. depth is how deep in the woods it
## lies, counted from the open land: a road through the woods is as deep as the
## trees beside it. It says how dark a tree is, and where the camera stops
## (view_limits). into_woods is the way to the nearest tile that is not woods.
##
## A village without thick woods has no edge: nothing is drawn, and the camera
## stops at the map.

const Terrain := preload("res://scripts/terrain.gd")
const Sheet := preload("res://scripts/village_edge_sheet.gd")
const FloorShader := preload("res://scripts/village_edge_floor.gdshader")
const TreesShader := preload("res://scripts/village_edge_trees.gdshader")
const EndShader := preload("res://scripts/village_edge_end.gdshader")

const TILE := 32.0
## Tiles drawn past the map on each side.
const MARGIN := 24
## A way through the woods up to twice this many tiles wide is not open land.
const WAY := 6.0
const FAR := 999.0

## Trees sink into the dark between these depths, each as a whole.
const SHADE_BEGINS := 4.0
const SHADE_FULL := 12.0
## And whatever is there between these, until nothing can be seen. The camera
## stops at SIGHT.
const END_BEGINS := 10.0
const END_FULL := 23.0
const SIGHT := 14.0
## Over the placed objects and the people, as the fog in the woods (night_shade.gd).
const END_Z := 12

const SHEET := "res://assets/trees/edge-woods-%s.png"
const RENDER_SCALE := 2.0
const ANCHOR := Vector2(0.5, 0.93)
## The colours of the dark for each look: what a tree sinks to (dark, and dim for
## how much of its own light and shade is left), the floor, and the end.
const DARK := {
    "summer": {"dark": Color(0.020, 0.062, 0.074), "dim": Color(0.17, 0.36, 0.34),
        "floor": Color(0.055, 0.105, 0.075), "end": Color(0.034, 0.078, 0.110)},
    "autumn": {"dark": Color(0.048, 0.050, 0.060), "dim": Color(0.32, 0.27, 0.25),
        "floor": Color(0.085, 0.080, 0.065), "end": Color(0.040, 0.050, 0.068)},
    "winter": {"dark": Color(0.040, 0.052, 0.064), "dim": Color(0.27, 0.31, 0.32),
        "floor": Color(0.058, 0.066, 0.066), "end": Color(0.036, 0.052, 0.070)},
    "snowy": {"dark": Color(0.060, 0.105, 0.165), "dim": Color(0.40, 0.50, 0.62),
        "floor": Color(0.062, 0.110, 0.185), "end": Color(0.048, 0.085, 0.140)},
}

## North of the village the woods are seen from the front and stand dense: a
## tree in each cell of this many tiles, moved about inside it.
const NORTH_STEP := Vector2(2.55, 1.6)
const NORTH_KINDS := ["white-pine", "white-pine", "white-pine", "hemlock", "hemlock", "hemlock",
    "red-oak", "red-oak", "white-ash", "sugar-maple", "american-chestnut", "paper-birch"]
## Elsewhere such rows would pile up into a steep wall and spoil the tilt of the
## game. There the rows stand this far apart, so that a tree is seen from crown to
## foot, and tall pines are few.
const ROWS_STEP := Vector2(2.8, 4.7)
const ROWS_KINDS := ["hemlock", "hemlock", "white-pine", "red-oak", "red-oak", "american-chestnut",
    "american-chestnut", "sugar-maple", "white-ash", "paper-birch"]
const SIDE_PINES := 0.16
## Deeper than this the trees of the rows get smaller: "@m" and "@s" on the sheet.
const MIDDLE_AT := 2.5
const SMALL_AT := 7.0
## Trees are drawn row by row, a node for each tile of height and this many of
## width, y-sorted with the people and the placed objects.
const ROW_TILES := 48
const EDITING_ALPHA := 0.35
const WAY_OUT := 4.0

enum { NORTH, SIDE, SOUTH }

var depth := PackedFloat32Array()
var into_woods := PackedFloat32Array()
var grid_w := 0
var grid_h := 0
## The village tile (0, 0) on the grid.
var pad := Vector2i.ZERO
var tree_count := 0
## Where the camera has to stop (camera.gd view_limits); empty without woods.
var limits := {}
var look := "summer"

## The places on closed roads (LLM-1629): what lies there ("art", an Image or null, drawn over
## "picture") the road under it ("road"), world pixels, and
## "west_east", the way that the road runs. No tree stands in the one or hides the other. The trees keep their places
## and are only not drawn, so they are back when the road is open. The woods beside a road are
## thin, as if one could walk through them, so a thicket of young trees stands at both ends of
## the place, on ground that is woods.
var _closed: Array[Dictionary] = []
var _thickets: Array[Node2D] = []
var _layer: Node2D = null
var _layer_z := 0

var _ground := PackedByteArray()
var _from_woods := PackedFloat32Array()
var _editing := false
var _rows: Array[Node2D] = []
var _floor: Node2D = null
var _end: Node2D = null
var _sheet: Texture2D = null
var _trees_material: ShaderMaterial = null

func _init() -> void:
    _floor = _part("Floor", FloorShader)
    _end = _part("End", EndShader)
    _end.z_index = END_Z
    _end.material.set_shader_parameter("begins", END_BEGINS)
    _end.material.set_shader_parameter("full", END_FULL)
    _floor.draw.connect(_draw_floor)
    _end.draw.connect(_draw_end)
    _trees_material = ShaderMaterial.new()
    _trees_material.shader = TreesShader

func _part(part_name: String, shader: Shader) -> Node2D:
    var part := Node2D.new()
    part.name = part_name
    # One texel a tile, read smooth.
    part.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
    part.material = ShaderMaterial.new()
    part.material.shader = shader
    add_child(part)
    return part

## The look for the world's season ("autumn") and whether snow lies.
static func look_for(season: String, snowy: bool) -> String:
    if snowy:
        return "snowy"
    return season if season in ["autumn", "winter"] else "summer"

func set_look(new_look: String) -> void:
    if new_look == look and _sheet != null:
        return
    look = new_look
    _show_look()

func _show_look() -> void:
    if _rows.is_empty():
        return
    _sheet = load(SHEET % look)
    var colours: Dictionary = DARK[look]
    _trees_material.set_shader_parameter("dark", colours["dark"])
    _trees_material.set_shader_parameter("dim", colours["dim"])
    _floor.material.set_shader_parameter("colour", colours["floor"])
    _end.material.set_shader_parameter("colour", colours["end"])
    for row in _rows + _thickets:
        row.queue_redraw()

## In the editor the woods are thin and nothing is dark, so that the ground under
## them can be seen and painted.
func set_editing(editing: bool) -> void:
    _editing = editing
    _end.visible = not editing
    for row in _rows + _thickets:
        row.modulate.a = EDITING_ALPHA if editing else 1.0

## Take the land (world.map_data) and plant the woods into layer, which y-sorts
## them with the people, at z.
func set_land(map: Array, width: int, height: int, first_tile: Vector2i, layer: Node2D, z: int) -> void:
    for row in _rows:
        row.queue_free()
    _rows.clear()
    _layer = layer
    _layer_z = z
    tree_count = 0
    limits = {}
    grid_w = width + 2 * MARGIN
    grid_h = height + 2 * MARGIN
    pad = Vector2i(MARGIN, MARGIN) - first_tile
    var has_woods := _lay_ground(map, width, height)
    visible = has_woods
    if not has_woods:
        depth.clear()
        into_woods.clear()
        return
    _measure(width, height)
    limits = _measure_limits()
    var depth_texture := _texture(depth)
    _end.material.set_shader_parameter("depth", depth_texture)
    _floor.material.set_shader_parameter("depth", depth_texture)
    _floor.material.set_shader_parameter("into_woods", _texture(into_woods))
    for part in [_floor, _end]:
        part.material.set_shader_parameter("grid", Vector2(grid_w, grid_h))
        part.material.set_shader_parameter("pad", Vector2(pad))
        part.queue_redraw()
    _plant(layer, z)
    _grow_thickets()
    _show_look()

## The ground with its margin: past the map water goes on, and woods stand
## everywhere else. Returns whether there are thick woods at all.
func _lay_ground(map: Array, width: int, height: int) -> bool:
    _ground.resize(grid_w * grid_h)
    var woods := false
    for y in grid_h:
        var row: Array = map[clampi(y - MARGIN, 0, height - 1)]
        var inside_y := y >= MARGIN and y < MARGIN + height
        var i := y * grid_w
        for x in grid_w:
            var tile: int = row[clampi(x - MARGIN, 0, width - 1)]
            if inside_y and x >= MARGIN and x < MARGIN + width:
                woods = woods or tile == Terrain.THICK_WOODS
            elif tile != Terrain.SHALLOW_WATER and tile != Terrain.DEEP_WATER:
                tile = Terrain.THICK_WOODS
            _ground[i + x] = tile
    return woods

func _measure(width: int, height: int) -> void:
    var count := grid_w * grid_h
    _from_woods.resize(count)
    _from_woods.fill(0.0)
    into_woods.resize(count)
    into_woods.fill(FAR)
    for y in range(MARGIN, MARGIN + height):
        for i in range(y * grid_w + MARGIN, y * grid_w + MARGIN + width):
            if _ground[i] != Terrain.THICK_WOODS:
                into_woods[i] = 0.0
                _from_woods[i] = FAR
    _spread(into_woods)
    _spread(_from_woods)
    depth.resize(count)
    depth.fill(FAR)
    for i in count:
        if _from_woods[i] > WAY:
            depth[i] = 0.0
    _spread(depth)
    for i in count:
        var d := depth[i]
        if d > 0.0:
            depth[i] = maxf(0.0, d - WAY)
    # Past the map the floor goes dark at once, or the last tile of a road would
    # be seen to go on under the trees. Water sinks slowly.
    for y in grid_h:
        var past_y := maxi(MARGIN - y, y - MARGIN - height + 1)
        # A row of the map has only its two ends past it.
        for x: int in (range(grid_w) if past_y > 0 else range(MARGIN) + range(MARGIN + width, grid_w)):
            var past := maxi(past_y, maxi(MARGIN - x, x - MARGIN - width + 1))
            var i := y * grid_w + x
            into_woods[i] = maxf(into_woods[i], 4.0 + past) if _ground[i] == Terrain.THICK_WOODS else 0.4 * past
    # The outermost ring is the full dark, and everything drawn past it reads the ring.
    for x in grid_w:
        _fill_dark(x)
        _fill_dark((grid_h - 1) * grid_w + x)
    for y in grid_h:
        _fill_dark(y * grid_w)
        _fill_dark(y * grid_w + grid_w - 1)

func _fill_dark(i: int) -> void:
    depth[i] = FAR
    into_woods[i] = FAR

## Distance in tiles to the nearest zero of field, in two sweeps over the grid.
## The outermost ring only passes on what is there; it is MARGIN tiles away from
## anything that counts.
func _spread(field: PackedFloat32Array) -> void:
    const DIAGONAL := 1.41421
    var w := grid_w
    for y in range(1, grid_h - 1):
        for i in range(y * w + 1, y * w + w - 1):
            var v := field[i]
            if v == 0.0:
                continue
            v = minf(minf(v, field[i - 1] + 1.0), minf(field[i - w] + 1.0, minf(field[i - w - 1], field[i - w + 1]) + DIAGONAL))
            field[i] = v
    for y in range(grid_h - 2, 0, -1):
        for i in range(y * w + w - 2, y * w, -1):
            var v := field[i]
            if v == 0.0:
                continue
            v = minf(minf(v, field[i + 1] + 1.0), minf(field[i + w] + 1.0, minf(field[i + w - 1], field[i + w + 1]) + DIAGONAL))
            field[i] = v

func depth_at(x: int, y: int) -> float:
    if x < 1 or y < 1 or x >= grid_w - 1 or y >= grid_h - 1:
        return FAR
    return depth[y * grid_w + x]

## How much of a traveler is seen at a place on the way out: 0 on the map's last
## tile, where the engine sets him down and takes him away, and all of him WAY_OUT
## tiles further in. 1 everywhere without woods.
func seen_on_the_way(at: Vector2) -> float:
    if depth.is_empty():
        return 1.0
    var place := at / TILE + Vector2(pad) - Vector2(MARGIN, MARGIN)
    var size := Vector2(grid_w, grid_h) - 2.0 * Vector2(MARGIN, MARGIN)
    var from_edge := minf(minf(place.x, place.y), minf(size.x - place.x, size.y - place.y))
    return smoothstep(0.5, WAY_OUT, from_edge)

## Keep the woods off closed roads: [{"picture": Rect2, "road": Rect2, "art": Image,
## "west_east": bool}, ...].
func set_closed_roads(closed: Array[Dictionary]) -> void:
    if closed == _closed:
        return
    _closed = closed
    for row in _rows:
        row.queue_redraw()
    _grow_thickets()

## Whether a tree drawn in rect, its foot at foot, stands on what lies on a closed road or
## hides the road there. Only the middle of the crown counts.
func on_a_closed_road(foot: Vector2, rect: Rect2) -> bool:
    for place in _closed:
        if _lies_at(place, foot) or _hides(place["road"], foot, rect):
            return true
    return false

## How far a point is from the middle of a closed place: 1 on the oval in its picture.
func _from_middle(place: Dictionary, at: Vector2) -> float:
    var picture: Rect2 = place["picture"]
    return ((at - picture.get_center()) / (picture.size * 0.5)).length()

## Whether what lies on a closed road is drawn at a place.
func lies_on_a_road(at: Vector2) -> bool:
    return _closed.any(func(place: Dictionary) -> bool: return _lies_at(place, at))

## The same of one of them. A tree may stand on the outermost of its two ends.
func _lies_at(place: Dictionary, at: Vector2) -> bool:
    var picture: Rect2 = place["picture"]
    if not picture.has_point(at) or _from_middle(place, at) > 0.95:
        return false
    var art: Image = place.get("art")
    if art == null:
        return true
    var pixel := Vector2i((at - picture.position) / picture.size * Vector2(art.get_size()))
    return art.get_pixelv(pixel.clamp(Vector2i.ZERO, art.get_size() - Vector2i.ONE)).a > 0.0

func _hides(road: Rect2, foot: Vector2, rect: Rect2) -> bool:
    return foot.y > road.position.y and rect.grow_individual(-rect.size.x * 0.2, -rect.size.y * 0.08, -rect.size.x * 0.2, 0.0).intersects(road)

const THICKET_STEP := 24.0
const THICKET_REACH := 1.75

func _grow_thickets() -> void:
    for tree in _thickets:
        tree.queue_free()
    _thickets.clear()
    if _layer == null or _rows.is_empty():
        return
    var rng := RandomNumberGenerator.new()
    for place in _closed:
        # Only at the two ends, and not along the road, which it would hide.
        var around: Rect2 = place["picture"]
        around = around.grow_individual(0.0, 3.0 * TILE, 0.0, 3.0 * TILE) if place["west_east"] else around.grow_individual(3.0 * TILE, 0.0, 3.0 * TILE, 0.0)
        for cy in int(around.size.y / THICKET_STEP):
            for cx in int(around.size.x / THICKET_STEP):
                var cell := Vector2i((around.position / THICKET_STEP).floor()) + Vector2i(cx, cy)
                rng.seed = hash(Vector3i(cell.x, cell.y, 3))
                var foot := ((Vector2(cell) + Vector2(rng.randf(), rng.randf())) * THICKET_STEP).round()
                var tile := Vector2i((foot / TILE).floor()) + pad
                var far := _from_middle(place, foot)
                if far > THICKET_REACH or lies_on_a_road(foot) or tile.x < 0 or tile.y < 0 or tile.x >= grid_w or tile.y >= grid_h \
                        or _ground[tile.y * grid_w + tile.x] != Terrain.THICK_WOODS:
                    continue
                var kind: String = ROWS_KINDS[rng.randi() % ROWS_KINDS.size()]
                var tree := ("young-%s-1" if far > 1.25 and rng.randf() < 0.35 else "sapling-%s-1") % kind
                var size: Vector2 = (Sheet.FRAMES[tree] as Rect2).size * RENDER_SCALE
                # Of no closed road, also when two lie side by side. A young tree on the near side
                # may stand before the road's edge, or that side is open.
                if _closed.any(func(other: Dictionary) -> bool:
                    var road: Rect2 = other["road"]
                    road.size.y -= 2.0 * TILE
                    return _hides(road, foot, Rect2(foot - size * ANCHOR, size))):
                    continue
                var light := 1.0 - smoothstep(SHADE_BEGINS, SHADE_FULL, depth_at(tile.x, tile.y))
                var node := Node2D.new()
                node.name = "Thicket_%d_%d" % [cell.x, cell.y]
                node.position = foot
                node.z_index = _layer_z
                node.material = _trees_material
                node.modulate.a = EDITING_ALPHA if _editing else 1.0
                # As a row of one tree, whose place is counted from the grid's corner.
                var row: Array = [[tree, foot / TILE + Vector2(pad), rng.randf() < 0.5, light]]
                node.draw.connect(_draw_trees.bind(node, row, false))
                _layer.add_child(node)
                _thickets.append(node)

## What the dark of the woods makes of a thing on the ground at a place, as its trees sink in it.
func shade_at(at: Vector2) -> Color:
    if depth.is_empty():
        return Color.WHITE
    var tile := Vector2i((at / TILE).floor()) + pad
    var light := 1.0 - smoothstep(SHADE_BEGINS, SHADE_FULL, depth_at(tile.x, tile.y))
    var dim: Color = DARK[look]["dim"]
    return Color(dim.r, dim.g, dim.b).lerp(Color.WHITE, light)

## A field as a texture, one texel a tile. Half floats: 16 bits can be read smooth
## in every browser, and the engine converts them much faster than a loop here could.
func _texture(field: PackedFloat32Array) -> ImageTexture:
    var image := Image.create_from_data(grid_w, grid_h, false, Image.FORMAT_RF, field.to_byte_array())
    image.convert(Image.FORMAT_RH)
    return ImageTexture.create_from_image(image)

## World pixels: by row of the grid the west and east end of what can be seen, by
## column the north and south end. A row with nothing to see has west INF. Empty
## when there is no open land at all.
func _measure_limits() -> Dictionary:
    var west := PackedFloat32Array()
    var east := PackedFloat32Array()
    var north := PackedFloat32Array()
    var south := PackedFloat32Array()
    west.resize(grid_h)
    east.resize(grid_h)
    north.resize(grid_w)
    south.resize(grid_w)
    west.fill(INF)
    east.fill(-INF)
    north.fill(INF)
    south.fill(-INF)
    var sight := false
    for y in grid_h:
        var top := (y - pad.y) * TILE
        for x in grid_w:
            if depth[y * grid_w + x] >= SIGHT:
                continue
            sight = true
            var left := (x - pad.x) * TILE
            if west[y] == INF:
                west[y] = left
            east[y] = left + TILE
            if north[x] == INF:
                north[x] = top
            south[x] = top + TILE
    if not sight:
        return {}
    return {"west": west, "east": east, "north": north, "south": south, "origin": Vector2(-pad) * TILE, "tile": TILE}

func _plant(layer: Node2D, z: int) -> void:
    var rows := {}
    _plant_north(rows)
    _plant_rows(rows)
    for key: Vector2i in rows:
        var trees: Array = rows[key]
        trees.sort_custom(func(a: Array, b: Array) -> bool: return a[1].y < b[1].y)
        tree_count += trees.size()
        var row := Node2D.new()
        row.name = "EdgeWoods_%d_%d" % [key.x, key.y]
        row.z_index = z
        row.material = _trees_material
        row.modulate.a = EDITING_ALPHA if _editing else 1.0
        row.position.y = (key.y - pad.y + 0.5) * TILE
        row.draw.connect(_draw_trees.bind(row, trees, true))
        layer.add_child(row)
        _rows.append(row)

## Which side of the village a place in the woods is on, by how the depth grows.
func _facing(x: int, y: int) -> int:
    const REACH := 4
    var slope := depth_at(x, mini(y + REACH, grid_h - 2)) - depth_at(x, maxi(y - REACH, 1))
    if slope < -0.8 * REACH:
        return NORTH
    return SOUTH if slope > 0.8 * REACH else SIDE

## Calls plant(tile, place, rng) for each cell of step with a place in the woods
## that can be seen. The dice depend on the cell alone, so a tree keeps its place
## whatever happens to the woods beside it.
func _each_place(step: Vector2, salt: int, spread: Vector2, plant: Callable) -> void:
    var rng := RandomNumberGenerator.new()
    for cy in int(grid_h / step.y):
        for cx in int(grid_w / step.x):
            # Most of the map is open: skip a cell whose middle is far from any woods.
            if _from_woods[mini(int((cy + 0.5) * step.y), grid_h - 1) * grid_w + mini(int((cx + 0.75) * step.x), grid_w - 1)] > 2.0 * step.y:
                continue
            rng.seed = hash(Vector3i(cx, cy, salt))
            var place := Vector2(
                (cx + rng.randf_range(spread.x, 1.0 - spread.x) + (0.5 if cy % 2 == 1 else 0.0)) * step.x,
                (cy + rng.randf_range(spread.y, 1.0 - spread.y)) * step.y)
            var tile := Vector2i(place)
            if tile.x >= grid_w or tile.y >= grid_h:
                continue
            var i := tile.y * grid_w + tile.x
            if _ground[i] == Terrain.THICK_WOODS and depth[i] <= END_FULL:
                plant.call(tile, place, rng)

func _add_tree(rows: Dictionary, tree: String, tile: Vector2i, place: Vector2, rng: RandomNumberGenerator) -> void:
    var key := Vector2i(tile.x / ROW_TILES, tile.y)
    if not rows.has(key):
        rows[key] = []
    var light := 1.0 - smoothstep(SHADE_BEGINS, SHADE_FULL, depth_at(tile.x, tile.y))
    rows[key].append([tree, place, rng.randf() < 0.5, light])

func _plant_north(rows: Dictionary) -> void:
    _each_place(NORTH_STEP, 1, Vector2(0.1, 0.1), func(tile: Vector2i, place: Vector2, rng: RandomNumberGenerator) -> void:
        if _facing(tile.x, tile.y) != NORTH:
            return
        var kind: String = NORTH_KINDS[rng.randi() % NORTH_KINDS.size()]
        var tree := "%s-%d" % [kind, 1 + rng.randi() % 3]
        # The wood's own edge is low: saplings and half-grown trees.
        var inside := into_woods[tile.y * grid_w + tile.x]
        if inside < 2.0:
            tree = ("sapling-%s-1" if rng.randf() < 0.55 else "young-%s-1") % kind
        elif inside < 3.5 and rng.randf() < 0.5:
            tree = "young-%s-1" % kind
        _add_tree(rows, tree, tile, place, rng))

func _plant_rows(rows: Dictionary) -> void:
    _each_place(ROWS_STEP, 2, Vector2(0.15, 0.2), func(tile: Vector2i, place: Vector2, rng: RandomNumberGenerator) -> void:
        var facing := _facing(tile.x, tile.y)
        if facing == NORTH:
            return
        var kind: String = ROWS_KINDS[rng.randi() % ROWS_KINDS.size()]
        var tree := "%s-%d" % [kind, 1 + rng.randi() % 3]
        # By depth, so that a tree beside the road is as small as its neighbours.
        var deep := depth_at(tile.x, tile.y)
        if deep < MIDDLE_AT and rng.randf() < 0.4:
            tree = "young-%s-1" % kind
        elif facing == SIDE:
            if rng.randf() < SIDE_PINES:
                tree = "white-pine-%d" % (1 + rng.randi() % 3)
            elif deep >= SMALL_AT:
                tree += "@m"
        elif deep >= SMALL_AT:
            tree += "@s"
        elif deep >= MIDDLE_AT or kind == "hemlock" or kind == "white-pine":
            tree += "@m"
        _add_tree(rows, tree, tile, place, rng))

## The trees of one node. make_room: leave out those that are in the way on a closed road.
func _draw_trees(row: Node2D, trees: Array, make_room: bool) -> void:
    make_room = make_room and not _closed.is_empty()
    for tree: Array in trees:
        var frame: Rect2 = Sheet.FRAMES[tree[0]]
        var size: Vector2 = frame.size * RENDER_SCALE
        var foot: Vector2 = ((tree[1] - Vector2(pad)) * TILE - row.position).round()
        var rect := Rect2(foot - size * ANCHOR, size)
        if make_room and on_a_closed_road(foot + row.position, Rect2(rect.position + row.position, rect.size)):
            continue
        if tree[2]:
            rect.size.x = -rect.size.x
        # The shader reads the light in green; alpha stays free for the editor.
        row.draw_texture_rect_region(_sheet, rect, frame, Color(1.0, tree[3], 1.0))

func _draw_floor() -> void:
    _draw_blocks(_floor, into_woods, 0.0)

func _draw_end() -> void:
    _draw_blocks(_end, depth, END_BEGINS - 3.0)
    # And on, past the margin, for a view that holds the whole village.
    var whole := Rect2(Vector2(-pad) * TILE, Vector2(grid_w, grid_h) * TILE)
    var on := 400.0 * TILE
    _end.draw_rect(Rect2(whole.position - Vector2(on, on), Vector2(whole.size.x + 2.0 * on, on)), Color.WHITE)
    _end.draw_rect(Rect2(whole.position.x - on, whole.end.y, whole.size.x + 2.0 * on, on), Color.WHITE)
    _end.draw_rect(Rect2(whole.position.x - on, whole.position.y, on, whole.size.y), Color.WHITE)
    _end.draw_rect(Rect2(whole.end.x, whole.position.y, on, whole.size.y), Color.WHITE)

## Draws the blocks of the grid where field is above a value, or right beside such
## a tile, so that a view of the open village costs nothing.
func _draw_blocks(part: Node2D, field: PackedFloat32Array, above: float) -> void:
    const BLOCK := 16
    if field.is_empty():
        return
    for by in range(0, grid_h, BLOCK):
        for bx in range(0, grid_w, BLOCK):
            if _block_has(field, above, bx - 1, by - 1, mini(bx + BLOCK + 1, grid_w), mini(by + BLOCK + 1, grid_h)):
                var size := Vector2(mini(BLOCK, grid_w - bx), mini(BLOCK, grid_h - by)) * TILE
                part.draw_rect(Rect2(Vector2(Vector2i(bx, by) - pad) * TILE, size), Color.WHITE)

func _block_has(field: PackedFloat32Array, above: float, x0: int, y0: int, x1: int, y1: int) -> bool:
    for y in range(maxi(y0, 0), y1):
        for i in range(y * grid_w + maxi(x0, 0), y * grid_w + x1):
            if field[i] > above:
                return true
    return false
