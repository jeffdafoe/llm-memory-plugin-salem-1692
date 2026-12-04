extends SceneTree

## Rendered check of drinking at a well (not a CI suite: the headless renderer
## draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/well_render_check.gd
## Villagers on the tiles round a well's loiter pin start drinking one after
## another, through world.gd itself; saves a frame every 0.15 s as
## OUT_DIR/well-<n>.png.

const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"
const VIEW := Vector2i(960, 640)
const SHOTS := 60
const EVERY := 0.15
# Where each stands, tiles from the well, and when they start drinking, seconds.
const DRINKERS := [[Vector2(1, 1), 0.0], [Vector2(0, 2), 2.0], [Vector2(2, 2), 3.0]]


# world.gd on the tree without its start-up (the village fetch). Compiled when
# the check runs: world.gd needs the autoloads, which are not there at load.
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""


var _world: Node2D = null
var _people: Array = []
var _clock := 0.0
var _next := 0.0
var _shot := 0


func _initialize() -> void:
    create_timer(40.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    get_root().size = VIEW
    var camera := Camera2D.new()
    camera.position = Vector2(0, -20)
    camera.zoom = Vector2(3, 3)
    get_root().add_child(camera)
    camera.make_current()
    var ground := ColorRect.new()
    ground.color = Color("587c3e")
    ground.size = Vector2(1200, 1200)
    ground.position = Vector2(-600, -600)
    get_root().add_child(ground)
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    _world = quiet.new()
    _world.y_sort_enabled = true
    get_root().add_child(_world)
    _world.objects_node = _world
    var well := Node2D.new()
    var art := Sprite2D.new()
    art.centered = false
    var whole := AtlasTexture.new()
    whole.atlas = load("res://assets/trees/well-roofed.png")
    whole.region = Rect2(0, 0, 96, 160)
    art.texture = whole
    art.position = Vector2(-48, -136)
    well.add_child(art)
    well.set_meta("refreshes", [{"attribute": "thirst", "gather_item": ""}, {"attribute": "", "gather_item": "water"}])
    _world.add_child(well)
    _world.placed_objects["w1"] = well
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    for i in DRINKERS.size():
        var data := {"rig": "salem_base", "layers": rows[[0, 6, 1, 2, 9][i]]["layers"]}
        var sheets := {}
        for path in FarmerDoll.sheet_paths(data):
            sheets[path] = load(path)
        var doll := FarmerDoll.new()
        doll.setup(data, sheets)
        doll.name = "CharacterSprite"
        doll.centered = false
        doll.position = -Vector2(128 * FarmerDoll.ANCHOR.x, 128 * FarmerDoll.ANCHOR.y)
        doll.play("south_idle")
        var c := Node2D.new()
        c.position = DRINKERS[i][0] * 32.0
        c.set_meta("facing", "south")
        c.add_child(doll)
        _world.add_child(c)
        _world.placed_npcs["p%d" % i] = c
        _people.append(c)


func _process(delta: float) -> bool:
    if _people.is_empty():
        return false
    _clock += delta
    for i in DRINKERS.size():
        var c: Node2D = _people[i]
        if not c.has_meta("started") and _clock >= DRINKERS[i][1]:
            c.set_meta("started", true)
            c.set_meta("source_activity_kind", "refresh")
            c.set_meta("source_activity_object_id", "w1")
            _world._apply_activity_animation(c)
    if _clock >= _next:
        _next += EVERY
        get_root().get_texture().get_image().save_png("%swell-%02d.png" % [OUT_DIR, _shot])
        _shot += 1
    return _shot >= SHOTS
