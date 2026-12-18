extends SceneTree

## Rendered check of the crate lid's touch aim (LLM-1399). Not a CI suite: the
## headless renderer draws nothing. Runs windowed, by hand:
##   godot_console --path client --resolution 1920x1080 --script res://tests/lid_aim_render_check.gd
## 1080 px high gives the stage k = 3, as on a phone in landscape. Saves
## C:/tmp/llm/lid-aim/none.png (no aim) and aimed.png (the front-left nail aimed).

const StageScript = preload("res://scripts/repair_stage.gd")
const OUT_DIR := "C:/tmp/llm/lid-aim/"

var _stage: Control = null
var _frames := 0


func _initialize() -> void:
    create_timer(15.0).timeout.connect(func(): quit(1))
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    var layer := CanvasLayer.new()
    root.add_child(layer)
    var back := ColorRect.new()
    back.color = Color("2b2118")
    back.size = Vector2(1920, 1080)
    layer.add_child(back)
    _stage = Control.new()
    _stage.set_script(StageScript)
    layer.add_child(_stage)
    var layers: Dictionary = StageScript.closeup_layers("crate")
    _stage.setup("Nail the Lid Down", "crosswise", layers["broken"], layers["sound"], 5, 0, "crate")
    _stage.start_game()
    _stage.relayout()
    _stage.game.aims = true
    _stage._process(_stage.game.show_len() + 0.01)
    process_frame.connect(_shoot)


func _shoot() -> void:
    _frames += 1
    if _frames == 3:
        _save("none")
        _stage.game.aimed = 2
        _stage.queue_redraw()
    elif _frames == 6:
        _save("aimed")
        print("k = ", _stage.k)
        quit(0)


func _save(name: String) -> void:
    var img := root.get_texture().get_image()
    var size := Vector2i(int(StageScript.ART_W * _stage.k), int(_stage.custom_minimum_size.y * _stage._stretch.y))
    img = img.get_region(Rect2i(Vector2i.ZERO, size))
    img.save_png(OUT_DIR + name + ".png")
