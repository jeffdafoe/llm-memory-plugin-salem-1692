extends SceneTree

## Rendered check of the roaming fish (LLM-1269; not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/fish_render_check.gd
## Puts the three schools in an L-shaped pond on the real ground and lets
## roaming_fish.gd move them; saves a frame every EVERY seconds as
## OUT_DIR/fish-<n>.png.

const OUT_DIR := "C:/tmp/llm/fish-render/"
const VIEW := Vector2i(960, 640)
const SHOTS := 80
const EVERY := 0.25
const W := 30
const H := 20
const ZOOM := 1.5
# Asset id -> home tile.
const HOMES := {
    "019e5f00-c401-7a10-9e00-000000600001": Vector2i(9, 7),     # Shiners
    "019e5f00-c401-7a10-9e00-000000600002": Vector2i(19, 8),    # Perch
    "019e5f00-c401-7a10-9e00-000000601001": Vector2i(10, 13),   # Brook Trout
}

# world.gd on the tree without its start-up (the village fetch).
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _world: Node2D = null
var _clock := 0.0
var _next := 1.0
var _shot := 0


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _water(x: int, y: int) -> bool:
    # An L: a wide basin with an arm reaching down on the left.
    return (x >= 6 and x <= 23 and y >= 4 and y <= 10) or (x >= 6 and x <= 13 and y >= 4 and y <= 16)


func _build() -> void:
    get_root().size = VIEW
    var map: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            row.append(5 if _water(x, y) else 2)
        map.append(row)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.set("map_data", map)
    ground.set("map_width", W)
    ground.set("map_height", H)
    ground.z_index = -10
    get_root().add_child(ground)
    ground.call("rebuild")
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    _world = quiet.new()
    get_root().add_child(_world)
    _world.map_data = map
    _world.map_width = W
    _world.map_height = H
    _world.pad_x = 0
    _world.pad_y = 0
    _world.objects_node = Node2D.new()
    _world.objects_node.y_sort_enabled = true
    _world.add_child(_world.objects_node)
    var camera := Camera2D.new()
    camera.position = Vector2(15, 10) * 32
    camera.zoom = Vector2(ZOOM, ZOOM)
    get_root().add_child(camera)
    camera.make_current()
    for kind in HOMES:
        var node := Node2D.new()
        node.set_meta("object_id", kind)
        node.set_meta("asset_id", kind)
        node.position = (Vector2(HOMES[kind]) + Vector2(0.5, 0.5)) * 32
        _world.objects_node.add_child(node)
        _world.roaming_fish.placed(node)


func _process(delta: float) -> bool:
    if _world == null:
        return false
    _world.roaming_fish.tick(delta)
    _clock += delta
    if _clock >= _next:
        _next += EVERY
        get_root().get_texture().get_image().save_png("%sfish-%02d.png" % [OUT_DIR, _shot])
        _shot += 1
    return _shot >= SHOTS
