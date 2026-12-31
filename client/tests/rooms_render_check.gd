extends "res://tests/interior_panel_test.gd"

## Rendered check of people in their rooms (not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/rooms_render_check.gd
## Opens each room in SCENES with villagers at its stations and what they are
## served, and saves six frames of each as OUT_DIR/room-<scene>-<frame>.png.

var ROWS := OS.get_environment("OUTFIT_ROWS") if OS.has_environment("OUTFIT_ROWS") else "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"
const TAVERN_ID := "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
const INN_ID := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
# Room -> [station id, outfit row, what they are served, asleep].
const SCENES := [
    [TAVERN_ID, [["seat_west", 0, "stew"], ["seat_east", 6, "stew"], ["bar", 1, "bread"], ["bar_middle", 2, "ale"], ["bar_north", 3, "stew"]]],
    [TAVERN_ID, [["stage", 3, ""], ["seat_west", 0, "stew"], ["bar", 6, "ale"], ["bar_north", 7, ""]]],     # Lewis Walker plays (LLM-1205)
    [INN_ID, [["bench_west", 0, "porridge"], ["bench_east", 6, "porridge"], ["rocking_chair", 3, ""]]],
    ["home:home_blue_tiny", [["chair_west", 0, ""], ["chair_east", 6, ""], ["bed_north", 1, "", true], ["bed_south", 6, "", true]]],
    ["home:home_red_small", [["chair_east", 2, ""], ["bed", 6, "", true]]],
    ["home:home_ironmaster", [["stool", 2, ""], ["bed", 6, "", true]]],     # LLM-1301
]

var _scene := -1
var _ticks := 0


func _run_once() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    root.size = Vector2i(1280, 720)
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    process_frame.connect(_tick)


func _open(scene: Array) -> void:
    _clear_people()
    _panel.close()
    _world.meals = {}
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    for i in scene[1].size():
        var who: Array = scene[1][i]
        var data := {"id": "s%d" % i, "sheet": rows[who[1]]["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
            "frame_height": 128, "render_scale": 1.0, "layers": rows[who[1]]["layers"], "animations": []}
        for path in PaperDoll.sheet_paths(data):
            _world._npc_sheets[path] = load(path)
        var id := "p%d" % i
        _person(id, data, scene[0], {"dormant": "sleeping"} if who.size() > 3 else {})
        for st in _catalog().rooms[scene[0]]["stations"]:
            if str(st["id"]) == who[0]:
                _world.placed_npcs[id].set_meta("room_square", st["square"])
        if who[0] == "stage":
            _world.music_at = scene[0]
            _world.music_by = id
    for i in scene[1].size():
        if str(scene[1][i][2]) != "":
            _world.apply_npc_meal_started({"id": "p%d" % i, "item": scene[1][i][2], "structure_id": scene[0], "credits": 1})
    _panel.open(scene[0])


func _tick() -> void:
    _ticks += 1
    if _scene >= 0 and _ticks % 12 == 0:
        root.get_texture().get_image().save_png("%sroom-%d-%d.png" % [OUT_DIR, _scene, _ticks / 12 - 1])
    if _scene < 0 or _ticks >= 12 * 8:
        _ticks = 0
        _scene += 1
        if _scene >= SCENES.size():
            quit(0)
            return
        _open(SCENES[_scene])
