extends SceneTree

## Rendered look of the dark where the player has not been (LLM-1693). Not a CI
## suite: the headless renderer draws nothing, so this runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/seen_ground_render_check.gd -- DIR
## and once more with --resolution 540x960 for an upright phone. With --headless it
## only runs through, to find errors.
##
## A village with thick woods round it, a road, three houses and lamps, drawn by the
## real terrain_renderer.gd, village_edge.gd and seen_ground.gd. He has walked along
## the road from the west. Writes into DIR:
##   day, night, snow, autumn   the edge of the dark across open ground, and the bare
##                              land in the dark, without colour
##   woods                      where the dark meets the dark end of the woods
##   houses                     the near house whole; the far one not there at all;
##                              at night no light of the far one's lamp may show
##   far                        the whole village from far off
##   holes                      two dark places in open ground, and no sign of a dark
##                              strip that is one tile wide (at the right)
##   hidden                     two small houses in the light that he has not seen: dark
##                              spots, and no sign of their pink (this one is checked)
##   opening-0 to opening-4     five moments of one step into the dark
## Exits 0 after writing them, 1 when one could not be written.

const TerrainRenderer := preload("res://scripts/terrain_renderer.gd")
const VillageEdge := preload("res://scripts/village_edge.gd")
const SeenGround := preload("res://scripts/seen_ground.gd")
const Terrain := preload("res://scripts/terrain.gd")

const TILE := 32.0
const FIRST := Vector2i(-10, -8)
const W := 140
const H := 90
const NIGHT := Color("#202A35")
const LAMP := Color("#FFB872")
## Sheet, frame and anchor (window_light_render_check.gd), and the tile it stands on.
const HOUSES := {
    "near": ["tavern", Vector2(464, 392), Vector2(220, 329), Vector2i(62, 26)],
    "seen": ["house_west_medium", Vector2(256, 256), Vector2(107, 189), Vector2i(42, 28)],
    "far": ["inn", Vector2(376, 336), Vector2(170, 272), Vector2i(78, 26)],
}
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _world: Node2D = null
var _ground: Node2D = null
var _dark: Node2D = null
var _camera: Camera2D = null
var _dir := ""
var _failed := false


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2)) # never left running
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    var args := OS.get_cmdline_user_args()
    _dir = args[0] if args.size() > 0 else "user://"
    _build()
    # Along the road from the west, to the near house.
    for x in range(28, 57):
        _dark.look_from(Vector2i(x, 32))
    _dark.tick(1.0)
    var edge := Vector2(68, 32)
    await _shot("day", edge, 1.0, "summer", Color.WHITE)
    await _shot("night", edge, 1.0, "summer", NIGHT)
    await _shot("snow", edge, 1.0, "snowy", Color.WHITE)
    await _shot("autumn", edge, 1.0, "autumn", Color(1.0, 0.85, 0.7))
    await _shot("houses", Vector2(68, 26), 0.8, "summer", Color.WHITE)
    await _shot("houses-night", Vector2(68, 26), 0.8, "summer", NIGHT)
    for y in range(32, 8, -1):
        _dark.look_from(Vector2i(45, y))
    _dark.tick(1.0)
    await _shot("woods", Vector2(45, 6), 0.8, "summer", Color.WHITE)
    await _shot("woods-night", Vector2(45, 6), 0.8, "summer", NIGHT)
    await _shot("far", Vector2(60, 36), 0.3, "summer", Color.WHITE)
    _dark.look_from(Vector2i(57, 32))
    for i in 5:
        _dark.tick(SeenGround.OPENING_SECONDS / 5.0)
        await _shot("opening-%d" % i, edge, 1.5, "summer", Color.WHITE)
    var dark_tiles := []
    for y in range(35, 43):
        for x in range(60, 80):
            if x < 65 and y < 40 or x > 69 and x < 77 or x == 79:
                dark_tiles.append(Vector2i(x, y))
    _all_but(dark_tiles)
    await _shot("holes", edge, 1.0, "summer", Color.WHITE)
    await _hidden_house()
    _world.free()
    print("seen_ground_render_check: %s" % ("FAILED" if _failed else "done, %s" % _dir))
    quit(1 if _failed else 0)


## A small pink house in a gap between lit ground, and one that lies on the edge of the light:
## he has not seen them, and no pink may be in the picture.
func _hidden_house() -> void:
    var gap := []
    for tile: Vector2i in [Vector2i(66, 37), Vector2i(74, 38)]:
        var pink := Image.create(30, 30, false, Image.FORMAT_RGBA8)
        pink.fill(Color(1.0, 0.0, 1.0))
        var house := Node2D.new()
        house.set_meta("has_interior", true)
        # The picture lies in this one tile: without a catalog its anchor is 0.5, 0.85.
        house.position = Vector2(tile) * TILE + Vector2(16.0, 1.0 + 0.85 * 30.0)
        house.z_index = 10
        var art := Sprite2D.new()
        art.texture = ImageTexture.create_from_image(pink)
        art.position.y = -0.35 * 30.0
        house.add_child(art)
        house.add_child(_lamp())
        _world.get_node("Objects").add_child(house)
        _world.placed_objects["pink %s" % tile] = house
        var tiles: Rect2i = SeenGround._tiles_of(_world.compute_object_hit_rect(house, art))["whole"]
        for y in range(tiles.position.y, tiles.end.y):
            for x in range(tiles.position.x, tiles.end.x):
                gap.append(Vector2i(x, y))
    _all_but(gap)
    await _shot("hidden", Vector2(68, 32), 1.0, "summer", Color.WHITE)
    if DisplayServer.get_name() == "headless":
        return
    var picture := root.get_texture().get_image()
    for y in picture.get_height():
        for x in picture.get_width():
            var c := picture.get_pixel(x, y)
            if minf(c.r, c.b) - c.g > 0.05:
                printerr("a hidden house shows through at %d, %d: %s" % [x, y, c])
                _failed = true
                return


func _build() -> void:
    var script := GDScript.new()
    script.source_code = QUIET_WORLD
    script.reload()
    _world = script.new()
    var objects := Node2D.new()
    objects.name = "Objects"
    objects.y_sort_enabled = true
    _world.add_child(objects)
    root.add_child(_world)

    var land: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            var tile: int = Terrain.THICK_WOODS if mini(mini(x, W - 1 - x), mini(y, H - 1 - y)) < 8 + (x * 7 + y * 3) % 4 else (3 if (x / 7 + y / 5) % 3 == 0 else 2)
            if absi(y + FIRST.y - 32) <= 1:
                tile = 1
            row.append(tile)
        land.append(row)
    _ground = Node2D.new()
    _ground.set_script(TerrainRenderer)
    _ground.map_data = land
    _ground.map_width = W
    _ground.map_height = H
    _ground.first_tile = FIRST
    _world.add_child(_ground)
    _world.terrain_renderer = _ground
    _world.village_edge = VillageEdge.new()
    _world.add_child(_world.village_edge)
    _world.move_child(_ground, 0)
    _world.move_child(_world.village_edge, 1)
    _world.village_edge.set_land(land, W, H, FIRST, objects, 10)
    _world.canvas_modulate = CanvasModulate.new()
    _world.add_child(_world.canvas_modulate)

    var catalog: Node = root.get_node("Catalog")
    for id in HOUSES:
        var spec: Array = HOUSES[id]
        var frame := AtlasTexture.new()
        frame.atlas = load("res://assets/structures/%s.png" % spec[0])
        frame.region = Rect2(Vector2(spec[1].x, 0), spec[1])
        catalog.assets[id] = {"anchor_x": spec[2].x / spec[1].x, "anchor_y": spec[2].y / spec[1].y}
        var house := Node2D.new()
        house.set_meta("asset_id", id)
        house.set_meta("has_interior", true)
        house.position = (Vector2(spec[3]) + Vector2(0.5, 0.5)) * TILE
        house.z_index = 10
        var art := Sprite2D.new()
        art.texture = frame
        art.centered = false
        art.position = -spec[2]
        house.add_child(art)
        house.add_child(_lamp())
        objects.add_child(house)
        _world.placed_objects[id] = house

    _dark = SeenGround.new()
    _dark.world = _world
    _world.seen_ground = _dark
    _world.add_child(_dark)
    _dark.set_land(FIRST, W, H, land)
    _dark.begin()

    _camera = Camera2D.new()
    _world.add_child(_camera)
    _camera.make_current()


func _all_but(tiles: Array) -> void:
    _dark.begin() # or the ground where he has walked here would stay open
    var bits := PackedByteArray()
    bits.resize((W * H + 7) >> 3)
    bits.fill(255)
    for tile: Vector2i in tiles:
        var i := (tile.y - FIRST.y) * W + tile.x - FIRST.x
        bits[i >> 3] &= ~(1 << (i & 7))
    if not _dark.take_record({"first_x": FIRST.x, "first_y": FIRST.y, "map_w": W, "map_h": H, "sight": 11, "seen": Marshalls.raw_to_base64(bits)}):
        _failed = true


func _lamp() -> PointLight2D:
    var fade := Gradient.new()
    fade.set_color(0, Color(1, 1, 1, 1))
    fade.set_color(1, Color(1, 1, 1, 0))
    var round_light := GradientTexture2D.new()
    round_light.gradient = fade
    round_light.fill = GradientTexture2D.FILL_RADIAL
    round_light.fill_from = Vector2(0.5, 0.5)
    round_light.fill_to = Vector2(1.0, 0.5)
    round_light.width = 256
    round_light.height = 256
    var lamp := PointLight2D.new()
    lamp.texture = round_light
    lamp.texture_scale = 2.0
    lamp.color = LAMP
    return lamp


func _shot(picture: String, middle: Vector2, zoom: float, look: String, tint: Color) -> void:
    _camera.position = middle * TILE
    _camera.zoom = Vector2(zoom, zoom)
    _world.village_edge.set_look(look)
    _world.canvas_modulate.color = tint
    for house in _world.placed_objects.values():
        house.get_child(1).enabled = tint == NIGHT
    _ground.set_season("winter" if look == "snowy" else look, look == "snowy")
    _dark.tick(0.0)
    for i in 3:
        await process_frame
    if DisplayServer.get_name() == "headless":
        return
    await RenderingServer.frame_post_draw
    var path := _dir.path_join("seen-ground-%s-%d.png" % [picture, root.size.x])
    if root.get_texture().get_image().save_png(path) != OK:
        _failed = true
        printerr("could not write %s" % path)
