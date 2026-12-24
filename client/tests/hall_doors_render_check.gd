extends "res://tests/court_render_check.gd"

## Rendered check of people going through the doors of an upstairs hall (LLM-1534;
## not a CI suite: the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/hall_doors_render_check.gd -- <out dir> [tavern]
## One comes out of room 2, one goes into room 3, one goes down the stairs; a picture
## every EVERY seconds as <out dir>/hall-<n>.png.

const EVERY := 0.1
const LENGTH := 6.0


func _run_once() -> void:
    super()
    var sid: String = str(InteriorRooms.ROOMS.keys()[0]) if OS.get_cmdline_user_args().has("tavern") else INN
    for i in 3:
        var c: Node2D = _world.placed_npcs["p%d" % (i + 1)]
        c.set_meta("inside_structure_id", sid)
        c.set_meta("room", ["bedroom_2", "hall", "hall"][i])
        c.set_meta("room_square", [[5, 3], [11, 3], [7, 4]][i])
    _panel.open(sid, "hall")


func _tick() -> void:
    _clock += root.get_process_delta_time()
    _once("go", 0.5, func():
        _world.placed_npcs["p1"].set_meta("room", "hall")
        _world.placed_npcs["p2"].set_meta("room", "bedroom_3")
        _world.placed_npcs["p3"].remove_meta("room")
        _panel.refresh())
    _once("walk", 2.0, func():
        _world.placed_npcs["p1"].set_meta("room_square", [6, 4])
        _panel.refresh())
    if _clock >= _shots * EVERY:
        root.get_texture().get_image().save_png("%s/hall-%03d.png" % [_out, _shots])
        _shots += 1
    if _clock > LENGTH:
        quit(0)
