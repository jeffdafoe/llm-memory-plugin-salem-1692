extends SceneTree

## Rendered look check for villagers on our own rig (LLM-1067; not a CI suite:
## the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/villager_render_check.gd
## Builds every outfit in ROWS (a JSON dump of the live salem_base npc_sprite
## rows) with the client's own FarmerDoll on the real terrain, and saves the six
## walk frames as OUT_DIR/crowd-<zoom>-<frame>.png, the dolls facing south,
## east, north and west in turn. With "-- poses" after the script each doll
## plays another of the rig's motions instead (poses-<zoom>-<frame>.png). Run
## the --import step first.

const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"
const VIEW := Vector2i(1280, 720)
const ZOOMS := [1.0, 2.0]
const W := 40
const H := 23
const COLUMNS := 9

# The approved woman, whose apron no live row wears yet.
const WOMAN := ["body_curved", "shoes_curved", "shirt_curved", "skirt_curved", "bodice_curved", "apron_curved", "coif"]
const WOMAN_RAMPS := [{"skin": 1}, {"c4": 37}, {"c4": 25}, {"c3": 3}, {"c3": 33}, {"c4": 25}, {"c4": 25}]

# The motions "poses" shows, one to a doll.
const POSES := ["east_chop", "south_chop", "east_scythe", "south_pick", "east_eat", "west_drink", "south_sit", "east_smith",
    "west_reach", "south_seat", "east_pull", "south_drink", "west_chop", "east_milk", "north_eat", "south_scythe", "east_snack",
    "west_kneel", "east_sit", "south_doze", "north_sit", "west_scythe", "south_pull", "east_pick", "south_kneel"]

var _poses := false
var _dolls: Array = []
var _camera: Camera2D = null
var _tick := 0
var _shot := 0


func _initialize() -> void:
    _poses = OS.get_cmdline_user_args().has("poses")
    var hard := Timer.new()
    hard.wait_time = 45.0
    hard.autostart = true
    hard.timeout.connect(func(): quit(2))
    get_root().add_child(hard)
    get_root().size = VIEW
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    _camera = Camera2D.new()
    _camera.position = Vector2(W * 16, H * 16)
    get_root().add_child(_camera)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.set("map_data", _map())
    ground.set("map_width", W)
    ground.set("map_height", H)
    get_root().add_child(ground)
    ground.call("rebuild")
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    var layers: Array = []
    for i in WOMAN.size():
        layers.append({"sheet": "res://assets/characters/layers/%s.png" % WOMAN[i], "ramps": WOMAN_RAMPS[i]})
    rows.push_front({"layers": layers, "name": "Approved woman"})
    var order: Array = SalemRig.LAYERS.keys()
    for i in rows.size():
        # Bottom to top as the rig stacks them now (a dump may be older).
        (rows[i]["layers"] as Array).sort_custom(func(a, b): return _rank(order, a) < _rank(order, b))
        var missing := _add(rows[i]["layers"], i)
        if missing != "":
            print("FAIL %s: no sheet %s" % [rows[i]["name"], missing])
    print("dolls: %d of %d" % [_dolls.size(), rows.size()])


func _rank(order: Array, layer: Dictionary) -> int:
    var sheet := str(layer["sheet"]).get_file().trim_suffix(".png").trim_suffix("_curved")
    return -1 if sheet == "body" else order.find(sheet)


func _map() -> Array:
    var rows: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            row.append(1 if y in [8, 9, 14, 15] else 2)     # dirt paths in grass
        rows.append(row)
    return rows


## Build one villager as world.gd _build_character_sprite does. Returns the
## first sheet that did not load, or "".
func _add(layers: Array, i: int) -> String:
    var data := {"rig": "salem_base", "layers": layers}
    var sheets := {}
    var missing := ""
    for path in FarmerDoll.sheet_paths(data):
        sheets[path] = load(path) if ResourceLoader.exists(path) else null
        if sheets[path] == null and missing == "":
            missing = path
    var doll := FarmerDoll.new()
    doll.setup(data, sheets)
    if doll.sprite_frames == null:
        doll.free()
        return missing if missing != "" else "body"
    doll.centered = false
    var at := Vector2(W * 16 + (i % COLUMNS - COLUMNS / 2) * 66, H * 16 + (i / COLUMNS - 1) * 110 + 40)
    doll.position = at - Vector2(128 * FarmerDoll.ANCHOR.x, 128 * FarmerDoll.ANCHOR.y)
    get_root().add_child(doll)
    doll.animation = POSES[i % POSES.size()] if _poses else ["south", "east", "north", "west"][i % 4] + "_walk"
    doll.pause()
    _dolls.append(doll)
    return missing


func _process(_delta: float) -> bool:
    # Each shot: set the frame, let two frames draw, save.
    _tick += 1
    var zoom: float = ZOOMS[_shot / 6]
    if _tick == 1:
        _camera.make_current()
        _camera.zoom = Vector2(zoom, zoom)
        for doll in _dolls:
            doll.frame = (_shot % 6) % doll.sprite_frames.get_frame_count(doll.animation)
    elif _tick == 4:
        get_root().get_texture().get_image().save_png("%s%s-%d-%d.png" % [OUT_DIR, "poses" if _poses else "crowd", int(zoom), _shot % 6])
        _shot += 1
        _tick = 0
        if _shot >= ZOOMS.size() * 6:
            print("done")
            quit(0)
            return true
    return false
