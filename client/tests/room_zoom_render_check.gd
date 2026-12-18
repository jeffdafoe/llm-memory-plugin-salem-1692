extends "res://tests/interior_panel_test.gd"

## Rendered check of a room window on a phone in landscape (LLM-1400; not a CI
## suite: the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/room_zoom_render_check.gd
## A window the size of a phone's screen in device px (844x390 CSS at DPR 3)
## shows the Tavern with people in it, a guest speaking, once per entry in
## SHOTS: [file name, zoom steps above the fit, the room's point (art px) to
## zoom about, the talk panel's height in canvas px (0: closed; a plain
## stand-in across the screen's bottom)]. Saves OUT_DIR/<name>.png.

const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1400/"
const TAVERN_ID := "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"
const PHONE := Vector2i(2532, 1170)
const PEOPLE := [["seat_west", 0, "stew"], ["seat_east", 6, "stew"], ["bar", 1, "bread"], ["bar_middle", 2, "ale"], ["bar_north", 3, "stew"]]
const SHOTS := [["tavern-phone-fit", 0, Vector2(200, 80), 0.0], ["tavern-phone-zoom-3-inside", 3, Vector2(200, 80), 0.0],
    ["tavern-phone-fit-talk-open", 0, Vector2(200, 80), 440.0]]

var _shot := -1
var _ticks := 0
var _talk: ColorRect = null


func _run_once() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    root.size = PHONE
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    var front := CanvasLayer.new()
    front.layer = 4
    root.add_child(front)
    _talk = ColorRect.new()
    _talk.color = Color(0.13, 0.11, 0.09)
    _talk.visible = false
    front.add_child(_talk)
    _panel.set_talk_sheet(_talk)
    _seat_people()
    process_frame.connect(_tick)


func _seat_people() -> void:
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    for i in PEOPLE.size():
        var who: Array = PEOPLE[i]
        var data := {"id": "s%d" % i, "sheet": rows[who[1]]["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
            "frame_height": 128, "render_scale": 1.0, "layers": rows[who[1]]["layers"], "animations": []}
        for path in PaperDoll.sheet_paths(data):
            _world._npc_sheets[path] = load(path)
        var id := "p%d" % i
        _person(id, data, TAVERN_ID)
        for st in _catalog().rooms[TAVERN_ID]["stations"]:
            if str(st["id"]) == who[0]:
                _world.placed_npcs[id].set_meta("room_square", st["square"])
    for i in PEOPLE.size():
        if str(PEOPLE[i][2]) != "":
            _world.apply_npc_meal_started({"id": "p%d" % i, "item": PEOPLE[i][2], "structure_id": TAVERN_ID, "credits": 1})


func _tick() -> void:
    _ticks += 1
    if _shot >= 0 and _ticks == 20:
        var img := root.get_texture().get_image()
        print("%s: %dx%d, k=%d (fit %d, most %d)" % [SHOTS[_shot][0], img.get_width(), img.get_height(), _panel.k, _panel._fit_k, _panel._most_k])
        img.save_png("%s%s.png" % [OUT_DIR, SHOTS[_shot][0]])
    if _shot < 0 or _ticks >= 24:
        _ticks = 0
        _shot += 1
        if _shot >= SHOTS.size():
            quit(0)
            return
        _panel.close()
        var screen := root.get_visible_rect().size
        var talk: float = SHOTS[_shot][3]
        _talk.position = Vector2(0, screen.y - talk)
        _talk.size = Vector2(screen.x, talk)
        _talk.visible = talk > 0.0
        _panel.open(TAVERN_ID)
        var art: Vector2 = SHOTS[_shot][2]
        _panel.zoom_to(SHOTS[_shot][1], (art - _panel._pan) * float(_panel.k) / _panel._stretch)
        _panel.say("p0", "A fine stew tonight, and the fire is warm.")
