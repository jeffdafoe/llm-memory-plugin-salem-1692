extends "res://tests/interior_panel_test.gd"

## Rendered check of the wear scroll (LLM-858; not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand, at each size to check:
##   godot_console --path client --resolution 1280x720 --script res://tests/wear_scroll_render_check.gd
## SCROLL_ART is a local copy of the kit's scroll (purchased art, served from
## /tilesets/parchment-ui/ live; not in this repo). Opens each room in SCENES
## worn or badly worn with villagers at its stations, and saves a frame once
## the scroll has faded in as OUT_DIR/wear-<scene>-<width>x<height>.png.

const SCROLL_ART := "C:/dev/llm-memory-village-tiles/tilesets/parchment-ui/parchment-scroll.png"
const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm858/"
const TAVERN_ID := "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
const INN_ID := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
## The scroll is fully in by WEAR_DELAY + WEAR_FADE_IN (0.9 s).
const SHOT_TICKS := 90
# [room, condition, [station id, outfit row]].
const SCENES := [
    [TAVERN_ID, "worn", [["seat_west", 0], ["seat_east", 6], ["bar", 1], ["bar_middle", 2]]],
    [TAVERN_ID, "badly_worn", [["seat_west", 0], ["seat_east", 6], ["bar", 1], ["bar_middle", 2]]],
    [INN_ID, "badly_worn", [["bench_west", 0], ["bench_east", 6], ["rocking_chair", 3]]],
]

var _scene := -1
var _ticks := 0
var _scroll: Texture2D = null


func _run_once() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    _scroll = ImageTexture.create_from_image(Image.load_from_file(SCROLL_ART))
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    var catalog: Node = _catalog()
    _panel.texture_hook = func(path: String) -> Texture2D:
        if path == _panel.WEAR_SCROLL_PATH:
            return _scroll
        var packed: String = catalog.packed_sheet_path(path) if path.begins_with("res://") else ""
        return load(packed) as Texture2D if packed != "" and ResourceLoader.exists(packed) else null
    process_frame.connect(_tick)


func _open(scene: Array) -> void:
    _clear_people()
    _panel.close()
    _panel._wear_shown = {}
    _world.meals = {}
    for id in _world.placed_objects.keys():
        _world.placed_objects[id].free()
    _world.placed_objects.clear()
    var building := Node2D.new()
    building.set_meta("condition", scene[1])
    _world.placed_objects[scene[0]] = building
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    for i in scene[2].size():
        var who: Array = scene[2][i]
        var data := {"id": "s%d" % i, "sheet": rows[who[1]]["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
            "frame_height": 128, "render_scale": 1.0, "layers": rows[who[1]]["layers"], "animations": []}
        for path in PaperDoll.sheet_paths(data):
            _world._npc_sheets[path] = load(path)
        var id := "p%d" % i
        _person(id, data, scene[0])
        for st in _catalog().rooms[scene[0]]["stations"]:
            if str(st["id"]) == who[0]:
                _world.placed_npcs[id].set_meta("room_square", st["square"])
    _panel.open(scene[0])


func _tick() -> void:
    _ticks += 1
    if _scene >= 0 and _ticks == SHOT_TICKS:
        var size := root.get_texture().get_size()
        root.get_texture().get_image().save_png("%swear-%d-%dx%d.png" % [OUT_DIR, _scene, size.x, size.y])
    if _scene < 0 or _ticks >= SHOT_TICKS + 2:
        _ticks = 0
        _scene += 1
        if _scene >= SCENES.size():
            quit(0)
            return
        _open(SCENES[_scene])
