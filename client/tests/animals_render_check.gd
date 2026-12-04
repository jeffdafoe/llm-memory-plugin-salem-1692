extends SceneTree

## Rendered check of the village's animals (not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/animals_render_check.gd
## Walks every animal of assets/animals/animals.json back and forth at a grazer's
## speed on the real ground, the ducks crossing a pond, through world.gd's own
## sprite, decal and animation code; saves a frame every 0.125 s as
## OUT_DIR/animals-<n>.png.

const TABLE := "res://assets/animals/animals.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"
const VIEW := Vector2i(960, 640)
const SHOTS := 64
const EVERY := 0.125
const SPEED := 24.0
const W := 34
const H := 26
# Animal -> where it starts, which way it goes first, and for how long it walks
# before it stops, seconds. Px from the middle of the view.
const HERD := [
    ["cow_white", Vector2(-210, -90), "east", 4.0], ["cow_grey", Vector2(-10, -50), "west", 3.0], ["cow_golden", Vector2(60, -120), "south", 2.5],
    ["cow_russet", Vector2(110, -40), "north", 2.0], ["sheep", Vector2(-200, 10), "east", 3.0], ["sheep", Vector2(-190, 60), "south", 2.0],
    ["sheep", Vector2(210, -70), "west", 2.0], ["hen", Vector2(-60, 10), "east", 2.0], ["rooster", Vector2(-70, 60), "west", 1.5],
    ["duck_mallard", Vector2(-30, 94), "east", 8.0], ["duck_silver", Vector2(130, 78), "west", 2.0], ["duck_yellow", Vector2(90, 70), "south", 1.0],
    ["duck_brown", Vector2(200, 30), "west", 3.0],
]
const STEP := {"south": Vector2.DOWN, "north": Vector2.UP, "east": Vector2.RIGHT, "west": Vector2.LEFT}

# world.gd on the tree without its start-up (the village fetch).
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _world: Node2D = null
var _clock := 0.0
var _next := 0.5
var _shot := 0
var _herd: Array = []


func _initialize() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    get_root().size = VIEW
    var map: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            row.append(5 if x > 17 and x < 24 and y > 13 and y < 17 else 2)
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
    _world.y_sort_enabled = true
    get_root().add_child(_world)
    _world.map_data = map
    _world.map_width = W
    _world.map_height = H
    _world.pad_x = 0
    _world.pad_y = 0
    var camera := Camera2D.new()
    camera.position = Vector2(W, H) * 16
    camera.zoom = Vector2(2, 2)
    get_root().add_child(camera)
    camera.make_current()
    var table: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(TABLE))
    for one in HERD:
        var spec: Dictionary = table[one[0]]
        var sheet := "res://assets/animals/%s.png" % one[0]
        _world._npc_sheets[sheet] = load(sheet)
        var anims: Array = []
        for i in spec["rows"].size():
            var r: Array = spec["rows"][i]
            anims.append({"direction": r[0], "animation": r[1], "row_index": i, "frame_count": r[2], "frame_rate": r[3]})
        var data := {"id": one[0], "sheet": sheet, "frame_width": spec["frame"][0], "frame_height": spec["frame"][1],
            "render_scale": 1.0, "anchor_y": spec["anchor_y"], "animations": anims}
        var c := Node2D.new()
        c.set_meta("behaviors", ["waterfowl"] if str(one[0]).begins_with("duck") else ["grazer"])
        c.position = camera.position + one[1]
        var spr: AnimatedSprite2D = _world._build_character_sprite(data)
        c.add_child(spr)
        _world.add_child(c)
        _world._ensure_ground_decal(c, data, _world._npc_sheets[sheet])
        _herd.append([c, one[2], one[3]])


func _process(delta: float) -> bool:
    if _herd.is_empty():
        return false
    _clock += delta
    for one in _herd:
        var walks: bool = _clock < one[2]
        if walks:
            one[0].position += STEP[one[1]] * SPEED * delta
        _world.play_npc_animation(one[0], one[1], "walk" if walks else "idle")
    if _clock >= _next:
        _next += EVERY
        get_root().get_texture().get_image().save_png("%sanimals-%02d.png" % [OUT_DIR, _shot])
        _shot += 1
    return _shot >= SHOTS
