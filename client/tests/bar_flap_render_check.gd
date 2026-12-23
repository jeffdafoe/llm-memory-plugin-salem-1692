extends "res://tests/interior_panel_test.gd"

## Rendered check of the Tavern's bar flap (LLM-1480; not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/bar_flap_render_check.gd
## The keeper comes in from the village, goes to the hearth and back, and up
## the stairs, with guests at the bar: a frame every FRAME_MS as
## OUT_DIR/flap-<walk>-<n>.png.

const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1480/"
const TAVERN := "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
const KEEPER_ROW := 1
const FRAME_MS := 125
const APRON := {"sheet": "res://assets/characters/layers/apron.png", "ramps": {"c4": 25}}

var _kc: Node2D = null
var _walk_no := -1
var _frame := 0
var _next_ms := 0
var _still := 0


func _run_once() -> void:
    create_timer(75.0).timeout.connect(quit.bind(2))     # never left running
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    var catalog: Node = _catalog()
    _panel.texture_hook = func(path: String) -> Texture2D:
        var packed: String = catalog.packed_sheet_path(path) if path.begins_with("res://") else ""
        return load(packed) as Texture2D if packed != "" and ResourceLoader.exists(packed) else null
    for pair in [["silas", 0, [14, 4]], ["anne", 2, [11, 6]]]:
        _dressed(pair[0], pair[1]).set_meta("room_square", pair[2])
    _panel.open(TAVERN)
    process_frame.connect(_tick)


func _dressed(id: String, row: int) -> Node2D:
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    var layers: Array = rows[row]["layers"]
    if row == KEEPER_ROW:
        layers.insert(layers.size() - 1, APRON)
    var data := {"id": "s%d" % row, "sheet": layers[0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
        "frame_height": 128, "render_scale": 1.0, "layers": layers, "animations": []}
    for path in PaperDoll.sheet_paths(data):
        _world._npc_sheets[path] = load(path)
    return _person(id, data, TAVERN, {"work_structure_id": TAVERN} if row == KEEPER_ROW else {})


## The next walk: in, to the hearth, back, up the stairs.
func _set_off() -> void:
    var out := [[17, 5], [17, 6], [17, 7], [16, 7], [15, 7], [14, 7], [14, 6], [14, 5], [14, 4], [13, 4]]
    match _walk_no:
        0:
            _kc = _dressed("keeper", KEEPER_ROW)
        1:
            _world.apply_npc_room_square_change({"id": "keeper", "structure_id": TAVERN, "square": [13, 4], "path": out})
        2:
            out.reverse()
            _world.apply_npc_room_square_change({"id": "keeper", "structure_id": TAVERN, "square": [17, 5], "path": out})
        3:
            _kc.set_meta("room", "hall")
        _:
            quit(0)
            return
    _panel.refresh()


func _under_way() -> bool:
    for child in _panel._people.get_children():
        if child.has_meta("walking"):
            return true
    return _panel._flap_swing > 0.0


func _tick() -> void:
    if Time.get_ticks_msec() < _next_ms:
        return
    _next_ms = Time.get_ticks_msec() + FRAME_MS
    # A few frames standing between the walks.
    _still = 0 if _walk_no >= 0 and _under_way() else _still + 1
    if _walk_no >= 0:
        root.get_texture().get_image().save_png("%sflap-%d-%03d.png" % [OUT_DIR, _walk_no, _frame])
        _frame += 1
    if _still >= 5:
        _still = 0
        _walk_no += 1
        _frame = 0
        _set_off()
