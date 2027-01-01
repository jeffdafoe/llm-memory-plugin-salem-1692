extends SceneTree

## Rendered check of a tree that is felled and cut up (LLM-1722, felled_tree.gd; not a CI
## suite: the headless renderer draws nothing). By hand, with a display or under xvfb:
##   godot --path client --fixed-fps 25 --script res://tests/felling_render_check.gd -- <out dir> <look> <kind,...> [every] [seconds] [zoom]
## look: summer, autumn, winter or winter-snowy. Each kind ("red-oak-1") stands with a man of
## its own, who chops for three seconds, sees it fall and cuts it up, through world.gd and
## event_client.gd as the engine's news would. Saves every `every`-th frame as
## <out dir>/<n>.jpg and, as sounds.txt, when each sound is heard.

const QUIET := "extends \"res://scripts/world.gd\"\nvar heard := []\nvar clock := 0.0\nfunc _ready() -> void:\n    pass\nfunc _process(_d: float) -> void:\n    pass\nfunc play_sound_at(sound: String, _at: Vector2) -> float:\n    heard.append([sound, clock])\n    return 0.0\n"
const FULL := {"red-oak": [144, 152], "white-ash": [112, 144], "sugar-maple": [112, 128], "american-chestnut": [136, 144],
    "paper-birch": [96, 144], "white-pine": [96, 160], "hemlock": [104, 144]}
const GREEN := ["white-pine", "hemlock"]
const CLOTHES := [["body", {"skin": 5}], ["breeches", {"c3": 23}], ["boots", {"c4": 36}], ["shirt", {"c4": 25}], ["neckerchief", {"c4": 4}], ["hair_bushy", {"hair": 37}]]
const CHOPS := 3.0
const PER_ROW := 4
const ROOM := Vector2(420, 380)

var _world: Node2D
var _events: Node
var _kinds: PackedStringArray
var _look := ""
var _out := ""
var _every := 1
var _seconds := 36.0
var _time := 0.0
var _n := -5
var _step := 0


func _initialize() -> void:
    create_timer(900.0).timeout.connect(quit.bind(2))
    var args := OS.get_cmdline_user_args()
    _out = args[0]
    _look = args[1]
    _kinds = args[2].split(",")
    _every = int(args[3]) if args.size() > 3 else 1
    _seconds = float(args[4]) if args.size() > 4 else 36.0
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    var catalog: Node = root.get_node("Catalog")
    var quiet := GDScript.new()
    quiet.source_code = QUIET
    quiet.reload()
    _world = quiet.new()
    root.add_child(_world)
    _world.y_sort_enabled = true
    _world.objects_node = _world
    _events = load("res://scripts/event_client.gd").new()
    _events.world = _world
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    var map: Array = []
    for y in 60:
        var row: Array = []
        for x in 90:
            row.append(2)
        map.append(row)
    ground.set("map_data", map)
    ground.set("map_width", 90)
    ground.set("map_height", 60)
    ground.set("first_tile", Vector2i(-10, -15))
    ground.z_index = -10
    root.add_child(ground)
    ground.call("rebuild")
    ground.call("set_season", _look.get_slice("-", 0), _look == "winter-snowy")
    for i in _kinds.size():
        var name := _kinds[i]
        _catalog_entry(catalog, name)
        var at := Vector2(i % PER_ROW, i / PER_ROW) * ROOM + Vector2(112, 320) - Vector2(0, 16)
        _world._place_object({"id": "t%d" % i, "asset_id": name, "x": at.x, "y": at.y, "current_state": _state("growth-4"),
            "display_name": name, "effective_loiter_offset_x": 0, "effective_loiter_offset_y": 0, "refreshes": [{"attribute": "", "gather_item": "log", "available_quantity": 6}]})
        _man(i, at)
    var camera := Camera2D.new()
    var wide := mini(_kinds.size(), PER_ROW)
    var deep := ceili(_kinds.size() / float(PER_ROW))
    camera.position = Vector2(wide * ROOM.x, deep * ROOM.y) / 2.0 + Vector2(0, 20)
    camera.zoom = Vector2.ONE * (float(OS.get_cmdline_user_args()[5]) if OS.get_cmdline_user_args().size() > 5 else 1.0)
    root.add_child(camera)
    camera.make_current()
    process_frame.connect(_tick)


func _state(stage: String) -> String:
    var look := str({"autumn": "autumn-leaves", "winter": "winter-clean"}.get(_look, _look)) if stage == "growth-4" else _look
    return stage if look == "summer" else look + "-" + stage


## The looks of a forest tree as the migrations write them.
func _catalog_entry(catalog: Node, name: String) -> void:
    var kind := name.rsplit("-", true, 1)[0]
    var w: int = FULL[kind][0]
    var h: int = FULL[kind][1]
    var sheet := "res://assets/trees/%s.png" % name
    var states: Array = []
    var add := func(state: String, path: String, x: int, y: int, fw: int, fh: int) -> void:
        states.append({"state": state, "sheet": path, "src_x": x, "src_y": y, "src_w": fw, "src_h": fh, "frame_count": 1, "frame_rate": 0.0, "tags": []})
        catalog.sheet_cache[path] = load(path)
    if kind in GREEN:
        add.call("growth-4", sheet, 0, 0, w, h)
        add.call("winter-snowy-growth-4", sheet, 0, h, w, h)
    else:
        var looks := {"": [0, 0], "autumn-leaves-": [0, 2], "winter-clean-": [1, 3], "winter-snowy-": [4, 3]}
        for look in looks:
            add.call(look + "growth-4", sheet, looks[look][0] * w, looks[look][1] * h, w, h)
    for stage in ["growth-1", "felled"]:
        var i := 0
        for look in ["", "autumn-", "winter-", "winter-snowy-"]:
            add.call(look + stage, "res://assets/trees/stump-%s.png" % kind, i * 48, 0, 48, 40)
            i += 1
    catalog.assets[name] = {"name": name, "category": "tree", "anchor_x": 0.5, "anchor_y": 0.93, "render_scale": 2.0, "z_index": 10, "states": states}
    # An evergreen has no autumn look of its own.
    if kind in GREEN and not _look in ["summer", "winter-snowy"]:
        states.append((states[0] as Dictionary).merged({"state": _state("growth-4")}, true))


func _man(i: int, at: Vector2) -> void:
    var layers: Array = []
    for piece in CLOTHES:
        layers.append({"sheet": "res://assets/characters/layers/%s.png" % piece[0], "ramps": piece[1]})
    var data := {"rig": "salem_base", "layers": layers}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    doll.centered = false
    doll.position = -PaperDoll.ANCHOR * 128.0
    var man := Node2D.new()
    man.position = at + Vector2(0, 4)
    man.z_index = 10
    man.add_child(doll)
    man.set_meta("facing", "south")
    man.set_meta("npc_id", "m%d" % i)
    _world.add_child(man)
    _world.placed_npcs["m%d" % i] = man


func _tell_men(kind: String) -> void:
    for i in _kinds.size():
        _world.apply_npc_source_activity_changed({"id": "m%d" % i, "kind": kind, "object_id": "t%d" % i if kind != "" else ""})


func _tell_trees(stage: String) -> void:
    for i in _kinds.size():
        _events._on_object_state_changed({"id": "t%d" % i, "state": _state(stage)})


func _tick() -> void:
    _n += 1
    if _n < 0:
        return
    if _n > 0 and (_n - 1) % _every == 0:
        root.get_texture().get_image().save_jpg("%s/%04d.jpg" % [_out, (_n - 1) / _every], 0.95)
    _world.clock = _time
    if _step == 0:
        _tell_men("harvest")
        _step = 1
    elif _step == 1 and _time >= CHOPS:
        _tell_trees("felled")
        _tell_men("harvest")
        _step = 2
    elif _step == 2 and _time >= CHOPS + 30.0:
        _tell_trees("growth-1")
        _tell_men("")
        _step = 3
    _time += 1.0 / 25.0
    if _time > _seconds:
        var file := FileAccess.open(_out + "/sounds.txt", FileAccess.WRITE)
        for one in _world.heard:
            file.store_line("%s %.3f" % one)
        file.close()
        _events.free()
        quit()
