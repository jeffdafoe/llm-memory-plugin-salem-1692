extends "res://tests/rooms_render_check.gd"

## Rendered check of the room window above the docked talk panel (LLM-1387;
## not a CI suite: the headless renderer draws nothing). Runs windowed, by
## hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/room_above_talk_render_check.gd
## Opens the Tavern with villagers at the bar, under a stand-in for the talk
## panel (a 960 px sheet on the bottom edge), and saves one frame each as
## OUT_DIR/above-talk-<state>.png: talk closed, at rest (188 px), dragged to
## half the screen, and that last panned up to the room's top.

const TALK_OUT_DIR := "C:/tmp/llm/llm1387/"
const STATES := [["closed", 0.0, false], ["rest", 188.0, false], ["half", 360.0, false], ["half-top", 360.0, true]]

var _talk: PanelContainer = null
var _state := -1


func _run_once() -> void:
    super._run_once()
    DirAccess.make_dir_recursive_absolute(TALK_OUT_DIR)
    var layer := CanvasLayer.new()
    layer.layer = _panel.layer + 1
    root.add_child(layer)
    _talk = PanelContainer.new()
    layer.add_child(_talk)
    _panel.set_talk_sheet(_talk)


func _tick() -> void:
    _ticks += 1
    if _state < 0:
        _open(SCENES[0])
        _state = 0
        _ticks = 0
        _set_state()
        return
    if _ticks % 20 != 0:
        return
    root.get_texture().get_image().save_png("%sabove-talk-%s.png" % [TALK_OUT_DIR, STATES[_state][0]])
    _state += 1
    if _state >= STATES.size():
        quit(0)
        return
    _set_state()


func _set_state() -> void:
    var height: float = STATES[_state][1]
    _talk.visible = height > 0.0
    _talk.position = Vector2(160, 720 - height)
    _talk.size = Vector2(960, height)
    _panel._relayout()
    if bool(STATES[_state][2]):
        _panel._set_pan(Vector2(_panel._pan.x, 0))
