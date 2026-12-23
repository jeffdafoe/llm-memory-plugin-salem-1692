extends SceneTree

## Rendered look of the Bloomery's furnace light at night (LLM-1479). Not a CI suite: the
## headless renderer draws nothing, so this runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/bloomery_light_render_check.gd -- <out.png> <zoom> [empty|burst]
## The Bloomery lit under the night tint, on real ground, smoking, Malcolm at
## the furnace on his door tile: on the left under the plain round light it had
## before (its asset_state_light row), on the right under its own
## (window_light.gd). "empty": nobody at the furnace. "burst": the furnace just
## charged and pouring smoke.

const TerrainRenderer = preload("res://scripts/terrain_renderer.gd")
const ChimneySmokeScript = preload("res://scripts/chimney_smoke.gd")
const NIGHT := Color("#202A35")
const COLOR := Color("#FFA050")
const SHEET := "res://assets/structures/bloomery.png"
const FRAME := Vector2(208, 196)
const ANCHOR := Vector2(102, 144)
const DOOR_TILE := Vector2(-32, 32)
## Malcolm Reid's layers (npc_sprite 0c9b0f46-…, 2026-12-10).
const MALCOLM := {"rig": "salem_base", "work_clothes": "bloomery", "layers": [
    {"ramps": {"skin": 7}, "sheet": "res://assets/characters/layers/body.png"},
    {"ramps": {"c3": 1}, "sheet": "res://assets/characters/layers/stockings.png"},
    {"ramps": {"c4": 37}, "sheet": "res://assets/characters/layers/shoes.png"},
    {"ramps": {"c3": 32}, "sheet": "res://assets/characters/layers/breeches.png"},
    {"ramps": {"c4": 26}, "sheet": "res://assets/characters/layers/shirt.png"},
    {"ramps": {"hair": 2}, "sheet": "res://assets/characters/layers/beard.png"},
    {"ramps": {"hair": 2}, "sheet": "res://assets/characters/layers/hair_balding.png"}]}

var _out := ""
var _tick := 0
var _before: Array = []
var _after: Array = []
var _left: Image = null


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_setup, CONNECT_ONE_SHOT)


func _setup() -> void:
    var args := OS.get_cmdline_user_args()
    if args.size() < 2:
        printerr("bloomery_light_render_check: give -- <out.png> <zoom> [empty|burst]")
        quit(2)
        return
    var zoom := float(args[1])
    var mode := args[2] if args.size() > 2 else ""
    var ground := Node2D.new()
    ground.set_script(TerrainRenderer)
    var data: Array = []
    for y in 70:
        var row: Array = []
        for x in 140:
            row.append(3 if (x / 7 + y / 5) % 3 == 0 else 2)
        data.append(row)
    ground.map_data = data
    ground.map_width = 140
    ground.map_height = 70
    get_root().add_child(ground)
    ground.set_season("winter", false)
    ground.rebuild()
    var tint := CanvasModulate.new()
    tint.color = NIGHT
    get_root().add_child(tint)

    var WindowLight: GDScript = load("res://scripts/window_light.gd")
    var middle := Vector2(70, 33) * 32.0
    var shed := Node2D.new()
    shed.position = middle + Vector2(0, 30)
    shed.z_index = 10
    get_root().add_child(shed)
    var art := Sprite2D.new()
    art.texture = load(SHEET)
    art.centered = false
    art.region_enabled = true
    art.region_rect = Rect2(Vector2(FRAME.x, 0), FRAME)
    art.position = -ANCHOR
    shed.add_child(art)
    var round := PointLight2D.new()
    round.texture = _round()
    round.texture_scale = 150.0 / 128.0
    round.offset = Vector2(-27, -6)
    round.range_item_cull_mask = WindowLight.REACHES_SMOKE
    _before = [round]
    _after = [WindowLight.for_sheet(SHEET), WindowLight.for_haze(SHEET)]
    for light in _before + _after:
        light.color = COLOR
        light.energy = WindowLight.ENERGY if light in _after else 1.0
        light.enabled = light in _before
        shed.add_child(light)
    var stack := ChimneySmokeScript.new()
    stack.stack()
    shed.add_child(stack)
    var haze := ChimneySmokeScript.new()
    haze.haze()
    shed.add_child(haze)
    for smoke in [stack, haze]:
        smoke.set_breeze(0.3)
        smoke.set_burst(1.0 if mode == "burst" else 0.0)
        for step in 900:
            smoke._process(1.0 / 30.0)
        smoke.set_process(false)        # the same smoke in both pictures
    if mode != "empty":
        var sheets := {}
        for path in PaperDoll.sheet_paths(MALCOLM):
            sheets[path] = load(path)
        var doll := PaperDoll.new()
        doll.setup(MALCOLM, sheets)
        doll.centered = false
        doll.position = DOOR_TILE - Vector2(128 * PaperDoll.ANCHOR.x, 128 * PaperDoll.ANCHOR.y)
        doll.play("south_idle")
        shed.add_child(doll)
    var camera := Camera2D.new()
    camera.zoom = Vector2(zoom, zoom)
    camera.position = middle
    get_root().add_child(camera)
    camera.make_current()
    _out = args[0]


## world.gd _get_light_gradient().
func _round() -> Texture2D:
    var fade := Gradient.new()
    fade.set_color(0, Color(1, 1, 1, 1))
    fade.set_color(1, Color(1, 1, 1, 0))
    var tex := GradientTexture2D.new()
    tex.gradient = fade
    tex.fill = GradientTexture2D.FILL_RADIAL
    tex.fill_from = Vector2(0.5, 0.5)
    tex.fill_to = Vector2(1.0, 0.5)
    tex.width = 256
    tex.height = 256
    return tex


## The middle of the window under the one light, then under the other, side by
## side in one picture: drawn one at a time, so neither lights the other's half.
func _process(_delta: float) -> bool:
    if _out == "":
        return false
    _tick += 1
    if _tick == 8:
        _left = get_root().get_texture().get_image()
        for light in _before + _after:
            light.enabled = light in _after
    if _tick < 16:
        return false
    var right := get_root().get_texture().get_image()
    var size := _left.get_size()
    var middle := Rect2i(size.x / 4, 0, size.x / 2, size.y)
    var both := Image.create(size.x, size.y, false, _left.get_format())
    both.blit_rect(_left, middle, Vector2i.ZERO)
    both.blit_rect(right, middle, Vector2i(size.x / 2, 0))
    if both.save_png(_out) != OK:
        printerr("bloomery_light_render_check: could not save " + _out)
        quit(1)
    return true
