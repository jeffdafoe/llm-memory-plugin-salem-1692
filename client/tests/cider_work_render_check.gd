extends "res://tests/cider_work_test.gd"

## Rendered check of the cider mill at work (LLM-1561, cider_work.gd; not a CI suite:
## the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --fixed-fps 12 --script res://tests/cider_work_render_check.gd -- <out dir> [people] [seconds]
## The mill and its yard's things as the migration places them, on plain ground, worked
## by one, two or three people through world.gd itself. Saves <out dir>/cider-<n>.jpg.

const MARKS := {"mill": Vector2(149, 228), "press": Vector2(90, 93), "stone": Vector2(95, 86), "heap": Vector2(42, 44)}

var _out := ""
var _n := 0
var _shots := 0


func _run() -> void:
    var args := OS.get_cmdline_user_args()
    _out = args[0]
    _shots = int(float(args[2] if args.size() > 2 else "30") * 12.0)
    root.size = Vector2i(960, 600)
    var ground := ColorRect.new()
    ground.color = Color("8f8a80")
    ground.position = Vector2(1500, -600)
    ground.size = Vector2(1800, 1400)
    root.add_child(ground)
    _setup()
    _world.y_sort_enabled = true
    for id in MARKS:
        (_world.placed_objects[id].get_child(0) as Sprite2D).centered = false
        (_world.placed_objects[id].get_child(0) as Sprite2D).position = -MARKS[id]
    for i in int(args[1] if args.size() > 1 else "3"):
        var npc := _person("p%d" % i, "cider_keg" if i == 0 else "")
        var doll: AnimatedSprite2D = _world._npc_sprite(npc)
        doll.centered = false
        doll.position = -PaperDoll.ANCHOR * 128.0
    var camera := Camera2D.new()
    camera.position = Vector2(2400, 60)
    camera.zoom = Vector2(2, 2)
    root.add_child(camera)
    camera.make_current()
    process_frame.connect(_shoot)


func _shoot() -> void:
    if _n > 3:
        root.get_texture().get_image().save_jpg("%s/cider-%03d.jpg" % [_out, _n - 4], 0.95)
    _n += 1
    if _n > _shots + 4:
        quit()
    _work._process(1.0 / 12.0)
