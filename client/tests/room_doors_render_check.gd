extends "res://tests/court_render_check.gd"

## Rendered check of people going through a room's doors (LLM-1534; not a CI suite:
## the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/room_doors_render_check.gd -- <out dir>
## In the Meeting House a villager leaves by the front door and comes back, and the
## Magistrate comes in and goes by his own; a picture every EVERY seconds as
## <out dir>/doors-<n>.png.

const EVERY := 0.1
const LENGTH := 16.0


func _tick() -> void:
    _clock += root.get_process_delta_time()
    var walker: Node2D = _world.placed_npcs["p5"]
    _once("in", 0.3, func():
        _world.placed_npcs["court-magistrate"] = _him
        _panel.refresh())
    _once("leave", 0.8, func():
        walker.set_meta("inside", false)
        walker.set_meta("inside_structure_id", "")
        _panel.refresh())
    _once("out", 7.5, func():
        _world.placed_npcs.erase("court-magistrate")
        _panel.refresh())
    _once("back", 9.5, func():
        walker.set_meta("inside", true)
        walker.set_meta("inside_structure_id", MEETING)
        _panel.refresh())
    if _clock >= _shots * EVERY:
        root.get_texture().get_image().save_png("%s/doors-%03d.png" % [_out, _shots])
        _shots += 1
    if _clock > LENGTH:
        quit(0)
