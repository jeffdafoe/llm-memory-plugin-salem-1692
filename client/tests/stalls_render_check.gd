extends "res://tests/interior_panel_test.gd"

## Rendered check of people at the market stalls (not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/stalls_render_check.gd
## The General Store with its keeper and two buyers, then the smithy with the smith
## at the anvil and a hand at the bellows; saves frames of each as
## OUT_DIR/stall-<scene>-<frame>.png.

const ROWS := "C:/tmp/llm/llm1067/all26.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"

var _scene := -1
var _ticks := 0
var _wait := 0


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


func _dressed(who: String, trade := "") -> Dictionary:
    var row: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(ROWS)).filter(func(r): return r["name"] == who)[0]
    var data := {"id": who, "sheet": row["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128, "frame_height": 128,
        "render_scale": 1.0, "layers": row["layers"], "animations": [], "work_clothes": trade}
    for path in FarmerDoll.sheet_paths(data):
        _world._npc_sheets[path] = load(path)
    return data


func _open_stall(smithy: bool) -> void:
    _clear_people()
    _panel.close()
    _place_stall()
    _world.placed_objects[STALL].set_meta("tags", ["smithy"] if smithy else ["shop"])
    _panel.wares_hook = func(_s: String) -> Dictionary:
        return {"wares": [{"item": "nail" if smithy else "apples", "stock": "plenty"}, {"item": "skillet", "stock": "few"}],
            "making": ["horseshoe"] if smithy else []}
    _person("keeper", _dressed("Ezekiel Crane" if smithy else "Josiah Thorne", "smithy" if smithy else "shop"), STALL, {"work_structure_id": STALL})
    if smithy:
        _person("hand", _dressed("Abraham Warren"), STALL)
    else:
        _at_tile("buyer", _dressed("Hannah Boggs", "lodging"), Vector2i(9, 22))
        _at_tile("buyer2", _dressed("Solomon Colby"), Vector2i(7, 21))
    _panel.open(STALL)
    if smithy:
        _panel._take_up_work(_panel._tending())
        for child in _panel._staff.get_children():
            if str(child.name) == "hand":
                child.position = _panel._spot_point(_panel.room["bellows"])
                _panel._start_pull(child)


func _tick() -> void:
    _ticks += 1
    if _scene >= 0 and _ticks > 150 and _ticks % 10 == 0:
        root.get_texture().get_image().save_png("%sstall-%d-%d.png" % [OUT_DIR, _scene, (_ticks - 160) / 10])
    if _scene < 0 or _ticks >= 700:
        _ticks = 0
        _scene += 1
        if _scene >= 2:
            quit(0)
            return
        _open_stall(_scene == 1)
