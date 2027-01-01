extends "res://tests/court_render_check.gd"

## Rendered check of the blanket on the Tavern's stage and the store room behind it (LLM-1702;
## not a CI suite: the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/stage_blanket_render_check.gd -- <out dir> [store] [upright] [condition]
## In the Tavern: nobody behind the blanket, then somebody; one goes in to them, and comes
## out. In the store: two at the table, and one who walks about. A picture every EVERY seconds
## as <out dir>/blanket-<n>.png.

const EVERY := 0.2
const LENGTH := 10.0

var _inside := false


func _run_once() -> void:
    super()
    if OS.get_cmdline_user_args().has("upright"):
        root.size = Vector2i(800, 1280)
    _panel.close()
    _inside = OS.get_cmdline_user_args().has("store")
    var tavern := str(InteriorRooms.ROOMS.keys()[0])
    # Nobody here but three; the keeper and some guests stay for company.
    var squares := [[17, 5], [1, 4], [4, 4], [6, 4], [3, 6], [8, 4], [13, 6], [14, 4], [10, 6]]
    for i in 9:
        var c: Node2D = _world.placed_npcs["p%d" % i]
        c.set_meta("inside_structure_id", tavern)
        c.set_meta("work_structure_id", tavern if i == 0 else "")
        c.set_meta("room_square", squares[i])
    if not _inside:
        # Two are out at first; one stands at the blanket.
        for i in [2, 3]:
            _world.placed_npcs["p%d" % i].set_meta("inside", false)
    if _inside:
        for i in [1, 2, 3]:
            _world.placed_npcs["p%d" % i].set_meta("room", "store")
        _world.placed_npcs["p1"].set_meta("room_square", [1, 6])
    for condition in ["worn", "badly_worn"]:
        if OS.get_cmdline_user_args().has(condition):
            _world.placed_objects[tavern] = Node2D.new()
            _world.placed_objects[tavern].set_meta("condition", condition)
    _panel.open(tavern, "store" if _inside else "")


func _tick() -> void:
    _clock += root.get_process_delta_time()
    var p1: Node2D = _world.placed_npcs["p1"]
    if _inside:
        _once("walk", 1.0, func(): _walk_to(p1, [[1, 6], [1, 5], [2, 5], [3, 5], [3, 4], [3, 3]]))
        _once("behind", 4.0, func(): _walk_to(p1, [[3, 3], [3, 2], [4, 2]]))
        _once("corner", 7.0, func(): _walk_to(p1, [[4, 2], [3, 2], [2, 2], [1, 2], [0, 2]]))
    else:
        _once("lit", 1.5, func():
            _world.placed_npcs["p2"].set_meta("inside", true)
            _world.placed_npcs["p2"].set_meta("room", "store")
            _panel.refresh())
        _once("in", 3.5, func():
            p1.set_meta("room", "store")
            p1.set_meta("room_square", [1, 6])
            _panel.refresh())
        _once("out", 7.0, func():
            p1.remove_meta("room")
            p1.set_meta("room_square", [1, 4])
            _panel.refresh())
    if _clock >= _shots * EVERY:
        root.get_texture().get_image().save_png("%s/blanket-%03d.png" % [_out, _shots])
        _shots += 1
    if _clock > LENGTH:
        quit(0)


func _walk_to(c: Node2D, path: Array) -> void:
    c.set_meta("room_path", path)
    c.set_meta("room_walk", int(c.get_meta("room_walk", 0)) + 1)
    c.set_meta("room_square", path[-1])
    _panel.refresh()
