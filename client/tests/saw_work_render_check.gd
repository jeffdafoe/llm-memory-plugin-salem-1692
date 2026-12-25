extends "res://tests/saw_work_test.gd"

## Rendered check of the sawmill at work (LLM-1528, saw_work.gd; not a CI suite: the
## headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --fixed-fps 12 --script res://tests/saw_work_render_check.gd -- <out dir> [seconds] [day|lit] [from]
## The mill on plain ground, worked by one man through world.gd itself; from: where in the
## round of a cut to begin (35 is just before he brings the carriage back). Saves
## <out dir>/saw-<n>.jpg.

var _out := ""
var _n := 0
var _shots := 0


func _run() -> void:
    var args := OS.get_cmdline_user_args()
    if args.is_empty() or not DirAccess.dir_exists_absolute(args[0]):
        printerr("give a directory that exists for the pictures")
        quit(1)
        return
    _out = args[0]
    var seconds := args[1] if args.size() > 1 else "20"
    _shots = int(float(seconds) * 12.0) if seconds.is_valid_float() else 0
    if _shots < 1:
        printerr("give a number of seconds, not ", seconds)
        quit(1)
        return
    root.size = Vector2i(960, 640)
    var ground := ColorRect.new()
    ground.color = Color("6a9a45")
    ground.position = MILL_AT - Vector2(900, 900)
    ground.size = Vector2(1800, 1800)
    root.add_child(ground)
    _setup()
    _world.y_sort_enabled = true
    if args.size() > 2 and args[2] == "lit":
        _mill.get_child(0).free()
        _mill.add_child(_picture(1))
        _mill.set_meta("current_state", "lit")
    var npc := _person("jotham", "board")
    var doll: AnimatedSprite2D = _world._npc_sprite(npc)
    doll.centered = false
    doll.position = -PaperDoll.ANCHOR * 128.0
    _work.at = float(args[3]) if args.size() > 3 else 6.0
    var camera := Camera2D.new()
    camera.position = MILL_AT + Vector2(24, -50)
    camera.zoom = Vector2(2, 2)
    root.add_child(camera)
    camera.make_current()
    process_frame.connect(_shoot)


func _shoot() -> void:
    if _n > 3:
        var path := "%s/saw-%03d.jpg" % [_out, _n - 4]
        if root.get_texture().get_image().save_jpg(path, 0.95) != OK:
            printerr("cannot write ", path)
            quit(1)
            return
    _n += 1
    if _n >= _shots + 4:
        quit()
    _work._process(1.0 / 12.0)
