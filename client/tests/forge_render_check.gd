extends "res://tests/interior_panel_test.gd"

## Rendered check of the smithy's forge work (LLM-1248, LLM-1256; not a CI suite: the
## headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/forge_render_check.gd
## Ezekiel Crane making horseshoes, Abraham Warren his hand: each SHOTS state
## held still (the work's place, shape and heat, the keeper's step and frame)
## and saved as OUT_DIR/forge-<shot>.png, then FLAMES frames of the fire alone
## as OUT_DIR/flames-<n>.png.

const ROWS := "C:/tmp/llm/llm1067/all26.json"
const OUT_DIR := "C:/tmp/llm/llm1256/"
const FLAMES := 12
## name, where the keeper stands (spot or a point between), animation, frame,
## the work {where, stage, heat} (a horseshoe), the hand pulling, a burst
## (sparks, the quench's steam, the finished piece laid on the counter).
const SHOTS := [
    ["heat", "forge", "west_tongs", 1, {"where": "hand", "stage": 0, "heat": 0.7}, true, ""],
    ["carry", "between", "south_walk", 2, {"where": "hand", "stage": 0, "heat": 1.0}, false, ""],
    ["strike", "anvil", "west_smith", 2, {"where": "hand", "stage": 1, "heat": 0.9}, false, "sparks"],
    ["shaped", "anvil", "west_smith", 0, {"where": "hand", "stage": 2, "heat": 0.4}, false, ""],
    ["quench", "forge", "west_quench", 1, {"where": "hand", "stage": 2, "heat": 0.0}, false, "steam"],
    ["left_in_fire", "home", "south_idle", 0, {"where": "fire", "stage": 1, "heat": 1.0}, false, ""],
    ["left_on_anvil", "home", "south_idle", 0, {"where": "anvil", "stage": 1, "heat": 0.5}, false, ""],
    ["first_dip", "forge", "west_quench", 0, {"where": "hand", "stage": 2, "heat": 0.4, "done": true}, false, "steam"],
    ["laid", "home", "south_idle", 0, {"where": ""}, false, "laid"],
]

var _shot := -1
var _ticks := 0


func _run_once() -> void:
    create_timer(90.0).timeout.connect(quit.bind(2))     # never left running
    root.size = Vector2i(1280, 720)
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    _panel.sound_hook = func(_n: String) -> void: pass
    _clear_people()
    _place_stall()
    _world.placed_objects[STALL].set_meta("tags", ["smithy"])
    _panel.wares_hook = func(_s: String) -> Dictionary:
        return {"wares": [{"item": "horseshoe", "stock": "plenty"}, {"item": "nail", "stock": "few"}], "making": ["horseshoe"]}
    _person("keeper", _dressed("Ezekiel Crane", "smithy"), STALL, {"work_structure_id": STALL})
    _person("hand", _dressed("Abraham Warren"), STALL)
    _panel.open(STALL)
    process_frame.connect(_tick)


func _dressed(who: String, trade := "") -> Dictionary:
    var row: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(ROWS)).filter(func(r): return r["name"] == who)[0]
    var data := {"id": who, "sheet": row["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128, "frame_height": 128,
        "render_scale": 1.0, "layers": row["layers"], "animations": [], "work_clothes": trade}
    for path in PaperDoll.sheet_paths(data):
        _world._npc_sheets[path] = load(path)
    return data


func _pose(i: int) -> void:
    var shot: Array = SHOTS[i]
    var room: Dictionary = _panel.room
    var keeper: Node2D = _panel._tending()
    var hand: Node2D = _panel._staff.get_node("hand")
    _panel.set_process(false)
    var forge: Vector2 = _panel._spot_point(room["forge"])
    var anvil: Vector2 = _panel._spot_point(room["anvil"])
    keeper.position = {"forge": forge, "anvil": anvil, "between": (forge + anvil) / 2.0, "home": keeper.get_meta("home")}[shot[1]]
    var step: String = {"west_tongs": "heat", "west_smith": "smith", "west_quench": "quench"}.get(shot[2], "to_anvil")
    for key in ["forge", "forge_left", "forge_total", "forge_frame"]:
        keeper.remove_meta(key)
    if str(shot[1]) != "home":
        keeper.set_meta("forge", step)
        if step != "to_anvil":
            keeper.set_meta("forge_left", 3.0)
            keeper.set_meta("forge_total", 6.0)
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    spr.play(StringName(shot[2]))
    spr.pause()
    spr.frame = int(shot[3])
    _panel._work = _panel._no_work()
    _panel._work.merge(shot[4], true)
    _panel._work["item"] = "horseshoe"
    hand.position = _panel._spot_point(room["bellows"]) if shot[5] else hand.get_meta("home")
    var hand_spr: AnimatedSprite2D = _panel._sprite_of(hand)
    if shot[5]:
        hand_spr.play(&"north_haul")
        hand_spr.pause()
        hand_spr.frame = 1
        _panel._flare = 1.0
    else:
        hand_spr.play(&"south_idle")
        _panel._flare = 0.0
    _panel._flames.frame = (i % 6) + (6 if shot[5] else 0)
    _panel._fire.modulate.a = 0.6 if shot[5] else 0.2
    _panel._show_work()
    match str(shot[6]):
        "sparks":
            _panel._sparks(keeper.position + _panel._jaw_offset(keeper, _panel.SMITH_JAW))
        "steam":
            _panel._steam(keeper.position + _panel._jaw_offset(keeper, _panel._tool_point(keeper)), _panel.QUENCH_STEAM)
        "laid":
            _panel._lay_on_counter()


func _tick() -> void:
    _ticks += 1
    if _ticks < 30:
        return
    if _shot < SHOTS.size():
        # Each shot posed, then saved a few frames on (sparks and steam a
        # moment into their flight).
        if (_ticks - 30) % 12 == 0:
            if _shot >= 0:
                root.get_texture().get_image().save_png("%sforge-%s.png" % [OUT_DIR, SHOTS[_shot][0]])
            _shot += 1
            if _shot < SHOTS.size():
                _pose(_shot)
        return
    # The fire alone, its frames as the window steps them.
    var n := _shot - SHOTS.size()
    if n == 0:
        _pose(5)
        _panel._work = _panel._no_work()
        _panel._clear_laid()
        _panel._show_work()
        _panel.set_process(true)
    if (_ticks - 30) % 4 == 0:
        root.get_texture().get_image().save_png("%sflames-%d.png" % [OUT_DIR, n])
        _shot += 1
        if n == FLAMES / 2:
            _panel._flare = 1.0
        if n >= FLAMES:
            quit(0)
