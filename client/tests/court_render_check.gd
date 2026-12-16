extends "res://tests/interior_panel_test.gd"

## Rendered check of a court day in the Meeting House (LLM-1326; not a CI suite: the
## headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/court_render_check.gd -- <out dir>
## The room fills, the Magistrate comes in by his door, speaks a long line from the
## pulpit and leaves; a picture every STEP seconds as <out dir>/court-<n>.png. Villagers
## wear what the wardrobe fixture's first pieces give; he wears the migration's look.

const STEP := 0.4
const MIGRATION := "../migrations/LLM-1326-magistrate-look_up.sql"
const LONG := "Hannah Boggs paid fifty-two coins for flour and meat, and the meat was never set down. Twelve coins more she gave for the same meat. The court finds that the twelve were paid twice over, and Josiah Thorne shall return them before he leaves this house. Neither of you is blamed for dishonesty; it was a muddle at a busy counter."

var _clock := 0.0
var _shots := 0
var _him: Node2D
var _out := ""
var _did := {}


func _run_once() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    root.size = Vector2i(1280, 720)
    _out = OS.get_cmdline_user_args()[0]
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    var pieces := ["hair_cropped", "hair_bushy", "hair", "hair_balding", "hair_bound", "coif"]
    for i in 9:
        var layers := [_layer("body", {"skin": i % 5}), _layer("stockings", {"c3": 28}), _layer("shoes", {"c4": 37}),
            _layer("breeches", {"c3": 32}), _layer("shirt", {"c4": 25}), _layer("waistcoat", {"c3": [33, 20, 2, 29, 22][i % 5]}),
            _layer(pieces[i % 5], {"hair": [37, 36, 31, 2, 39][i % 5]})]
        _person("p%d" % i, _look(layers), MEETING, {"work_structure_id": MEETING} if i == 0 else {})
    var sql := FileAccess.get_file_as_string(ProjectSettings.globalize_path("res://").path_join(MIGRATION))
    var from := sql.find("'[\n") + 1
    _him = Node2D.new()
    _him.set_meta("inside", true)
    _him.set_meta("inside_structure_id", MEETING)
    _him.set_meta("sprite_data", _look(JSON.parse_string(sql.substr(from, sql.find("]')", from) + 1 - from))))
    _him.set_meta("room_square", _catalog().rooms[MEETING]["court"]["square"])
    _panel.open(MEETING)
    process_frame.connect(_tick)


func _layer(name: String, ramps: Dictionary) -> Dictionary:
    return {"sheet": "res://assets/characters/layers/%s.png" % name, "ramps": ramps}


func _look(layers: Array) -> Dictionary:
    var data := {"id": str(layers.hash()), "sheet": layers[0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
        "frame_height": 128, "render_scale": 1.0, "layers": layers, "animations": []}
    for path in PaperDoll.sheet_paths(data):
        _world._npc_sheets[path] = load(path)
    return data


func _once(what: String, at: float, act: Callable) -> void:
    if _clock >= at and not _did.has(what):
        _did[what] = true
        act.call()


func _tick() -> void:
    _clock += root.get_process_delta_time()
    _once("in", 1.0, func():
        _world.placed_npcs["court-magistrate"] = _him
        _panel.refresh())
    _once("say", 5.2, func(): _panel.say("court-magistrate", LONG))
    _once("out", 9.0, func():
        _world.placed_npcs.erase("court-magistrate")
        _panel.refresh())
    if _clock >= _shots * STEP:
        root.get_texture().get_image().save_png("%s/court-%02d.png" % [_out, _shots])
        _shots += 1
    if _clock > 13.0:
        quit(0)
