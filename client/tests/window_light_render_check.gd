extends SceneTree

## Rendered look of the lit buildings' light at night (LLM-1343). Not a CI
## suite: the headless renderer draws nothing, so this runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/window_light_render_check.gd -- out.png ZOOM [compare|doors] NAME...
## NAME is a building's sheet without its folder (meeting_house, inn, ...). The
## buildings stand in a row, lit, on real ground under the night tint, each with
## the light window_light.gd gives it. "compare": each beside itself under the
## round light it had before. "doors": with its front door's light full on.

const TerrainRenderer = preload("res://scripts/terrain_renderer.gd")
const NIGHT := Color("#202A35")
const COLOR := Color("#FFB872")
## Frame size and anchor (world px), and the round light before: radius, offset,
## pair offset (asset_state_light, 2026-12-15).
const BUILDINGS := {
    "meeting_house": [Vector2(416, 512), Vector2(197, 407), 150, Vector2(-21, 0), 60],
    "tavern": [Vector2(352, 400), Vector2(182, 310), 160, Vector2(-30, -40), 40],
    "inn": [Vector2(352, 400), Vector2(180, 314), 150, Vector2(-6, -30), 32],
    "workshop": [Vector2(304, 256), Vector2(142, 180), 150, Vector2(-26, -18), 40],
    "mill": [Vector2(312, 312), Vector2(158, 239), 160, Vector2(40, -26), 27],
    "ironmaster_cottage": [Vector2(188, 164), Vector2(106, 124), 110, Vector2(20, -21), 0],
    "house_west_small": [Vector2(256, 256), Vector2(144, 181), 100, Vector2(12, -17), 17],
    "house_south_small": [Vector2(256, 256), Vector2(144, 181), 100, Vector2(24, -20), 30],
    "house_west_medium": [Vector2(256, 256), Vector2(107, 189), 100, Vector2(25, -20), 30],
    "house_north_small": [Vector2(192, 224), Vector2(91, 172), 100, Vector2(-19, -19), 19],
    "cider-mill": [Vector2(332, 244), Vector2(149, 228), 130, Vector2(5, -60), 0],
}

var _out := ""
var _tick := 0


func _initialize() -> void:
    create_timer(30.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_setup, CONNECT_ONE_SHOT)


func _setup() -> void:
    var args := Array(OS.get_cmdline_user_args())
    if args.size() < 3:
        printerr("window_light_render_check: give -- <out.png> <zoom> [compare|doors] <building>...")
        quit(2)
        return
    var out: String = args.pop_front()
    var zoom := float(args.pop_front())
    var mode := ""
    if args[0] in ["compare", "doors"]:
        mode = args.pop_front()
    var shown: Array = []       # [name, the round light?]
    for building in args:
        if mode == "compare":
            shown.append([building, true])
        shown.append([building, false])

    var ground := Node2D.new()
    ground.set_script(TerrainRenderer)
    var data: Array = []
    for y in 70:
        var row: Array = []
        for x in 140:
            row.append(1 if absi(y - 41) <= 1 else (3 if (x / 7 + y / 5) % 3 == 0 else 2))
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
    for i in shown.size():
        var building: String = shown[i][0]
        var spec: Array = BUILDINGS[building]
        var sheet := "res://assets/structures/%s.png" % building
        var house := Node2D.new()
        house.position = middle + Vector2((i - (shown.size() - 1) / 2.0) * 1280.0 / zoom / shown.size(), 60)
        house.z_index = 10
        var art := Sprite2D.new()
        art.texture = load(sheet)
        art.centered = false
        art.region_enabled = true
        art.region_rect = Rect2(Vector2(spec[0].x, 0), spec[0])
        art.position = -spec[1]
        house.add_child(art)
        if shown[i][1]:
            for side in ([0] if spec[4] == 0 else [-spec[4], spec[4]]):
                var old := PointLight2D.new()
                old.texture = _round()
                old.texture_scale = spec[2] / 128.0
                old.offset = spec[3] + Vector2(side, 0)
                old.color = COLOR
                house.add_child(old)
        else:
            var light: PointLight2D = WindowLight.for_sheet(sheet)
            light.color = COLOR
            light.energy = WindowLight.ENERGY
            house.add_child(light)
            var door: PointLight2D = WindowLight.for_door(sheet) if mode == "doors" else null
            if door != null:
                door.energy = WindowLight.ENERGY
                var leaf: Dictionary = _door_of(sheet)
                var open := Sprite2D.new()
                open.texture = leaf["art"]
                open.centered = false
                open.region_enabled = true
                open.region_rect = Rect2(leaf["frame"] * Vector2(leaf["steps"] - 1, 1), leaf["frame"])
                open.position = leaf["at"]
                house.add_child(open)
                house.add_child(door)
        get_root().add_child(house)
    var camera := Camera2D.new()
    camera.zoom = Vector2(zoom, zoom)
    camera.position = middle
    get_root().add_child(camera)
    camera.make_current()
    _out = out


func _door_of(sheet: String) -> Dictionary:
    var Doors: GDScript = load("res://scripts/building_doors.gd")
    for door in Doors.DOORS.values():
        if door["sheet"] == sheet:
            return door
    return {}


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


func _process(_delta: float) -> bool:
    if _out == "":
        return false
    _tick += 1
    if _tick == 8 and get_root().get_texture().get_image().save_png(_out) != OK:
        printerr("window_light_render_check: could not save " + _out)
        quit(1)
    return _tick >= 8
