extends SceneTree

## Rendered check of the ironmaster working the Bloomery's furnace (LLM-1261,
## furnace_work.gd; not a CI suite: the headless renderer draws nothing). Runs
## windowed, by hand:
##   godot_console --path client --script res://tests/furnace_work_render_check.gd -- <out dir> [night]
## Malcolm (his live outfit, in the Bloomery's work clothes) on the door tile,
## through world.gd itself: a bout at the anvil, one with the tongs, a rest;
## then the stack bursts, he stands back out of the smoke, and walks back in
## when it has passed. Saves a frame every EVERY s as <out dir>/work-<n>.png.

const SHEET := "res://assets/structures/bloomery.png"
const FRAME := Vector2(208, 196)
const ANCHOR := Vector2(102, 144)
## His tile from the anchor, as in the village (2026-12-23): the Bloomery stands
## at (3361.74, 274.68), off the tile grid; the door tile's centre is (3344, 304).
const DOOR_TILE := Vector2(-17.74, 29.32)
const VIEW := Vector2i(640, 480)
const ZOOM := 4.5       # the window scales the view down about 3x: about 1.5x on screen
const EVERY := 0.1
const SHOTS := 230
## Malcolm Reid's layers (npc_sprite 0c9b0f46-…, 2026-12-10).
const MALCOLM := {"rig": "salem_base", "work_clothes": "bloomery", "layers": [
    {"ramps": {"skin": 7}, "sheet": "res://assets/characters/layers/body.png"},
    {"ramps": {"c3": 1}, "sheet": "res://assets/characters/layers/stockings.png"},
    {"ramps": {"c4": 37}, "sheet": "res://assets/characters/layers/shoes.png"},
    {"ramps": {"c3": 32}, "sheet": "res://assets/characters/layers/breeches.png"},
    {"ramps": {"c4": 26}, "sheet": "res://assets/characters/layers/shirt.png"},
    {"ramps": {"hair": 2}, "sheet": "res://assets/characters/layers/beard.png"},
    {"ramps": {"hair": 2}, "sheet": "res://assets/characters/layers/hair_balding.png"}]}
## Seconds -> what happens: a task forced for the review (its index in TASKS, or
## a rest), the burst on or off.
const PLAN := [
    [0.0, "task", 0], [6.0, "task", 1], [11.5, "rest", 0],
    [13.0, "burst", 1.0], [19.0, "burst", 0.0]]

# world.gd on the tree without its start-up (the village fetch). Compiled when
# the check runs: world.gd needs the autoloads, which are not there at load.
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _out := ""
var _world: Node2D = null
var _work: Node = null
var _smokes: Array = []
var _clock := 0.0
var _next := 0.0
var _shot := 0
var _step := 0


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    _out = OS.get_cmdline_user_args()[0]
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    get_root().size = VIEW
    var camera := Camera2D.new()
    camera.position = Vector2(-30, -20)
    camera.zoom = Vector2(ZOOM, ZOOM)
    get_root().add_child(camera)
    camera.make_current()
    var ground := ColorRect.new()
    ground.color = Color("7c9e54")
    ground.size = Vector2(1600, 1200)
    ground.position = Vector2(-800, -600)
    get_root().add_child(ground)
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    _world = quiet.new()
    _world.y_sort_enabled = true
    get_root().add_child(_world)
    _world.objects_node = _world
    var bloomery := Node2D.new()
    var art := Sprite2D.new()
    art.texture = load(SHEET)
    art.centered = false
    art.region_enabled = true
    art.region_rect = Rect2(Vector2.ZERO, FRAME)
    art.position = -ANCHOR
    bloomery.add_child(art)
    _world.add_child(bloomery)
    if OS.get_cmdline_user_args().has("night"):
        # The shed's lit picture and its own light, under the night's tint.
        art.region_rect.position.x = FRAME.x
        var tint := CanvasModulate.new()
        tint.color = Color("#202A35")
        get_root().add_child(tint)
        var fire: PointLight2D = WindowLight.for_sheet(SHEET)
        fire.color = Color("#FFA050")
        fire.energy = WindowLight.ENERGY
        bloomery.add_child(fire)
    var stack := ChimneySmokeScript.new()
    stack.name = "FurnaceStack"
    stack.stack()
    stack.z_index = 1
    bloomery.add_child(stack)
    var haze := ChimneySmokeScript.new()
    haze.name = "FurnaceHaze"
    haze.haze()
    bloomery.add_child(haze)
    _smokes = [stack, haze]
    for s in _smokes:
        s.set_breeze(0.3)
        s.set_burst(0.0)
        for i in 900:
            s._process(1.0 / 30.0)
    var sheets := {}
    for path in PaperDoll.sheet_paths(MALCOLM):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(MALCOLM, sheets)
    doll.name = "CharacterSprite"
    doll.centered = false
    doll.position = -Vector2(128 * PaperDoll.ANCHOR.x, 128 * PaperDoll.ANCHOR.y)
    doll.play("south_idle")
    var malcolm := Node2D.new()
    malcolm.position = DOOR_TILE
    malcolm.set_meta("facing", "south")
    malcolm.set_meta("inside", true)
    malcolm.add_child(doll)
    _world.add_child(malcolm)
    _work = FurnaceWorkScript.new()
    _work.world = _world
    _work.bloomery = bloomery
    malcolm.add_child(_work)


func _process(delta: float) -> bool:
    if _work == null:
        return false
    _clock += delta
    while _step < PLAN.size() and _clock >= PLAN[_step][0]:
        var p: Array = PLAN[_step]
        if p[1] == "burst":
            for s in _smokes:
                s.set_burst(p[2])
        elif p[1] == "task":
            _work._start_bout(FurnaceWorkScript.TASKS[p[2]])
        else:
            _work.state = "rest"
            _work._show("east", "idle")
        _step += 1
    # Hold each task for the review: the bout's own timer would pick at random.
    if _work.state in ["work", "rest"]:
        _work._left = 999.0
    if _clock >= _next:
        _next += EVERY
        get_root().get_texture().get_image().save_png("%s/work-%03d.png" % [_out, _shot])
        _shot += 1
    return _shot >= SHOTS


const ChimneySmokeScript = preload("res://scripts/chimney_smoke.gd")
const WindowLight = preload("res://scripts/window_light.gd")
const FurnaceWorkScript = preload("res://scripts/furnace_work.gd")
