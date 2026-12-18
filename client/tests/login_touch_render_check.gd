extends SceneTree

## Rendered check of the LLM-1390 touch login (not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand, at a phone-like size, with
## the touch flag forced on (it is set only in the web build):
##   godot_console --path client --resolution 844x390 --script res://tests/login_touch_render_check.gd -- out.png [keyboard]
## With "keyboard", a dark band covers the bottom half, where a phone keyboard
## sits when the user types.

var _tick := 0


func _initialize() -> void:
    create_timer(20.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_open, CONNECT_ONE_SHOT)


func _open() -> void:
    root.get_node("OrientationGuard")._touch_text = true
    var layer := CanvasLayer.new()
    root.add_child(layer)
    var login: Control = load("res://scenes/login_screen.tscn").instantiate()
    layer.add_child(login)
    login.username_field.text = "jeff"
    if OS.get_cmdline_user_args().has("keyboard"):
        var band := ColorRect.new()
        band.color = Color(0.1, 0.1, 0.12, 0.92)
        band.anchor_top = 0.5
        band.anchor_right = 1.0
        band.anchor_bottom = 1.0
        layer.add_child(band)


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 20:
        root.get_texture().get_image().save_png(OS.get_cmdline_user_args()[0])
    return _tick >= 20
