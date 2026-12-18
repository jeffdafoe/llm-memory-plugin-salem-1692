extends "res://tests/rooms_render_check.gd"

## Rendered check of the way out of a room on a phone (LLM-1392; not a CI
## suite: the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1560x720 --script res://tests/door_point_render_check.gd
## A phone held sideways (19.5:9), as the client stretches it: 720 canvas px
## high. Touch text sizes. Opens the Inn with the player just in at the front
## door, under a stand-in top bar and talk panel, and saves frames as
## DOOR_OUT_DIR/door-<state>-<n>.png: talk closed and at rest, each early in
## the door's pointer and after it has gone.

const DOOR_OUT_DIR := "C:/tmp/llm/llm1392/"
const POINTER_ART := "C:/dev/llm-memory-village-tiles/tilesets/tiny-swords/ui/pointer.png"
const SIZE := Vector2(1560, 720)
# [name, talk height in canvas px]
const STATES := [["closed", 0.0], ["rest", 282.0]]
# Frames saved per state, and when (ms after the window opens).
const SHOTS := [400, 6000]

var _talk: PanelContainer = null
var _state := -1
var _opened_at := 0
var _shot := 0


func _run_once() -> void:
    root.get_node("OrientationGuard")._touch_text = true
    super._run_once()
    create_timer(40.0).timeout.connect(quit.bind(2))
    root.size = Vector2i(SIZE)
    DirAccess.make_dir_recursive_absolute(DOOR_OUT_DIR)
    _panel._textures["/tilesets/tiny-swords/ui/pointer.png"] = ImageTexture.create_from_image(Image.load_from_file(POINTER_ART))
    var bar_layer := CanvasLayer.new()
    bar_layer.layer = 1
    root.add_child(bar_layer)
    var bar := ColorRect.new()
    bar.color = Color(0.16, 0.11, 0.07)
    bar.size = Vector2(SIZE.x, root.get_node("OrientationGuard").text_size(40))
    bar_layer.add_child(bar)
    var layer := CanvasLayer.new()
    layer.layer = _panel.layer + 1
    root.add_child(layer)
    _talk = PanelContainer.new()
    layer.add_child(_talk)
    _panel.set_talk_sheet(_talk)


func _tick() -> void:
    if _state < 0 or _shot >= SHOTS.size():
        _state += 1
        if _state >= STATES.size():
            quit(0)
            return
        _shot = 0
        _set_state()
        _opened_at = Time.get_ticks_msec()
        return
    if Time.get_ticks_msec() - _opened_at >= SHOTS[_shot]:
        root.get_texture().get_image().save_png("%sdoor-%s-%d.png" % [DOOR_OUT_DIR, STATES[_state][0], _shot])
        _shot += 1


func _set_state() -> void:
    var height: float = STATES[_state][1]
    _talk.visible = height > 0.0
    _talk.position = Vector2((SIZE.x - 960.0) / 2.0, SIZE.y - height)
    _talk.size = Vector2(960, height)
    _panel.close()
    _open_inn()


## The Inn with two at the benches, the player on the front door's square.
func _open_inn() -> void:
    _clear_people()
    _panel.close()
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    var who := [["bench_west", 0], ["bench_east", 6], ["", 3]]
    for i in who.size():
        var data := {"id": "s%d" % i, "sheet": rows[who[i][1]]["layers"][0]["sheet"], "rig": SalemRig.RIG, "frame_width": 128,
            "frame_height": 128, "render_scale": 1.0, "layers": rows[who[i][1]]["layers"], "animations": []}
        for path in PaperDoll.sheet_paths(data):
            _world._npc_sheets[path] = load(path)
        var id := "p%d" % i if who[i][0] != "" else "pc"
        _person(id, data, INN_ID)
        var square = _catalog().rooms[INN_ID]["door"]["square"]
        for st in _catalog().rooms[INN_ID]["stations"]:
            if str(st["id"]) == who[i][0]:
                square = st["square"]
        _world.placed_npcs[id].set_meta("room_square", square)
    _panel.open(INN_ID)
