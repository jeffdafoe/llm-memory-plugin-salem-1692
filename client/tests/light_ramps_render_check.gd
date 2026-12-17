extends SceneTree

## Rendered look of the lights coming up with the dusk (LLM-1350). Not a CI suite:
## the headless renderer draws nothing, so this runs windowed, by hand:
##   godot_console --path client --resolution 1280x440 --script res://tests/light_ramps_render_check.gd -- out.png ZOOM EVENT DATE MINUTES...
## The Inn, Lewis's Workshop and two houses, placed by world.gd under their live
## ids, on real ground under the live night tint, MINUTES after EVENT ("dusk" or
## "dawn") of DATE: a picture of each, in two columns. At dawn the keepers are in.
## SNOW=deep (light, dusting) in the environment lays snow on them.

const TerrainRenderer = preload("res://scripts/terrain_renderer.gd")
## [live id, asset id, sheet, frame size, anchor px, light radius, tags, x]
const BUILDINGS := [
    ["019d98af-ac9b-7833-8e03-5a7015bb5b0c", "cc041321-f924-4204-ad41-0e6688cafb0e", "inn", Vector2(352, 400), Vector2(180, 314), ["business", "lodging"], -420],
    ["019e0e3c-56fb-71a2-96b3-0f0740b6077b", "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca", "workshop", Vector2(304, 256), Vector2(142, 180), ["business"], -90],
    ["019d9dd2-846d-7648-90ed-0744921c130f", "247ac978-d75a-44c9-8287-4aa6c0840d8d", "house_west_small", Vector2(256, 256), Vector2(144, 181), [], 210],
    ["019da653-985d-7d6b-886f-6520b275655e", "f77dcbcb-e869-4ede-80c6-62abb5726fdf", "house_south_small", Vector2(256, 256), Vector2(144, 181), [], 470],
]

var _world: Node2D
var _out := ""
var _event := ""
var _minutes: Array = []
var _shots: Array[Image] = []
var _tick := 0


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_setup, CONNECT_ONE_SHOT)


func _setup() -> void:
    var args := Array(OS.get_cmdline_user_args())
    if args.size() < 5:
        printerr("light_ramps_render_check: give -- <out.png> <zoom> <dusk|dawn> <date> <minutes>...")
        quit(2)
        return
    var out: String = args.pop_front()
    var zoom := float(args.pop_front())
    _event = args.pop_front()
    var date: String = args.pop_front()
    for m in args:
        _minutes.append(float(m))

    var ground := Node2D.new()
    ground.set_script(TerrainRenderer)
    var data: Array = []
    for y in 70:
        var row: Array = []
        for x in 140:
            row.append(1 if absi(y - 37) <= 1 else (3 if (x / 7 + y / 5) % 3 == 0 else 2))
        data.append(row)
    ground.map_data = data
    ground.map_width = 140
    ground.map_height = 70
    get_root().add_child(ground)
    ground.set_season("winter", false)
    ground.rebuild()

    _world = load("res://scripts/world.gd").new()
    var objects := Node2D.new()
    objects.name = "Objects"
    _world.add_child(objects)
    get_root().add_child(_world)
    _world.set_process(false)
    _world.village_date = date
    _world.current_phase = "night" if _event == "dusk" else "day"
    _world.canvas_modulate = CanvasModulate.new()
    _world.add_child(_world.canvas_modulate)
    var catalog: Node = get_root().get_node("Catalog")
    var middle := Vector2(70, 33) * 32.0
    for b in BUILDINGS:
        var sheet := "res://assets/structures/%s.png" % b[2]
        catalog.sheet_cache[sheet] = load(sheet)
        catalog.assets[b[1]] = {"anchor_x": b[4].x / b[3].x, "anchor_y": b[4].y / b[3].y, "render_scale": 1.0, "category": "structure",
            "states": [
                {"state": "default", "sheet": sheet, "src_x": 0, "src_y": 0, "src_w": b[3].x, "src_h": b[3].y, "tags": ["day-active"]},
                {"state": "lit", "sheet": sheet, "src_x": b[3].x, "src_y": 0, "src_w": b[3].x, "src_h": b[3].y, "tags": ["night-active"],
                    "light": {"color": "#FFB872", "radius": 150, "energy": 1.0, "flicker_amplitude": 0.0, "flicker_period_ms": 0}}]}
        _world._place_object({"id": b[0], "asset_id": b[1], "x": middle.x + b[6], "y": middle.y + 100.0,
            "current_state": "lit" if _event == "dusk" else "default", "tags": b[5]})
        if b[5].has("business"):
            var keeper := Node2D.new()
            keeper.visible = false
            keeper.set_meta("inside", true)
            keeper.set_meta("inside_structure_id", b[0])
            keeper.set_meta("work_structure_id", b[0])
            _world.placed_npcs[b[0]] = keeper
        elif _event in ["dusk", "dawn"]:
            var times: Vector2 = _world.light_ramps.house_times(b[0], date, _event)
            print("%s: from %.0f to %.0f minutes after %s" % [b[2], times.x, times.y, _event])
    if OS.get_environment("SNOW") != "":
        ground.set_season("winter", true)
        _world.set_snow_tier(OS.get_environment("SNOW"))
    # Lewis's barn doors stand open while he is in.
    _world.building_doors.tick(1.0)
    var camera := Camera2D.new()
    camera.zoom = Vector2(zoom, zoom)
    camera.position = middle
    get_root().add_child(camera)
    camera.make_current()
    _out = out


func _process(_delta: float) -> bool:
    if _out == "":
        return false
    var step := _tick / 8
    if _tick % 8 == 0:
        var sky: float = _minutes[step] / 60.0
        _world._apply_sky(sky if _event == "dusk" else 1.0 - sky)
        _world.light_ramps.tick(1000.0)
        _world.building_doors.tick(0.1)
    elif _tick % 8 == 7:
        _shots.append(get_root().get_texture().get_image())
        if _shots.size() == _minutes.size():
            _save()
            return true
    _tick += 1
    return false


func _save() -> void:
    var size := _shots[0].get_size()
    var sheet := Image.create_empty(size.x * 2 + 8, (size.y + 8) * ((_shots.size() + 1) / 2) - 8, false, _shots[0].get_format())
    sheet.fill(Color.WHITE)
    for i in _shots.size():
        sheet.blit_rect(_shots[i], Rect2i(Vector2i.ZERO, size), Vector2i(i % 2 * (size.x + 8), i / 2 * (size.y + 8)))
    for keeper in _world.placed_npcs.values():
        keeper.free()
    if sheet.save_png(_out) != OK:
        printerr("light_ramps_render_check: could not save " + _out)
