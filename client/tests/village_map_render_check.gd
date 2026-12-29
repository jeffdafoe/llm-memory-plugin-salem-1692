extends SceneTree
## Draws the map's window for a look at it. Not a CI suite: the headless renderer draws
## nothing. Runs windowed, by hand.

const DIR := "C:/temp/llm/map1615/"
var _frames := 0
var _shots: Array = []
var _vp: SubViewport = null
var _panel: CanvasLayer = null


func _initialize() -> void:
    create_timer(30.0).timeout.connect(quit.bind(2))     # never left running
    _shots = JSON.parse_string(FileAccess.get_file_as_string(DIR + OS.get_cmdline_user_args()[0]))
    process_frame.connect(_tick)


func _start(shot: Dictionary) -> void:
    if _vp != null:
        _vp.queue_free()
    _vp = SubViewport.new()
    var scale := float(shot.get("dpr", 1.5))
    _vp.size = Vector2i(Vector2(1280, 720) * scale)
    _vp.size_2d_override = Vector2i(1280, 720)
    _vp.size_2d_override_stretch = true
    _vp.render_target_update_mode = SubViewport.UPDATE_ALWAYS
    root.add_child(_vp)
    var field := ColorRect.new()
    field.color = Color(0.29, 0.36, 0.20)
    field.set_anchors_preset(Control.PRESET_FULL_RECT)
    var back := CanvasLayer.new()
    back.layer = -1
    back.add_child(field)
    _vp.add_child(back)
    var bar_layer := CanvasLayer.new()
    bar_layer.layer = 3
    _vp.add_child(bar_layer)
    var bar := PanelContainer.new()
    bar.set_script(load("res://scripts/top_bar.gd"))
    bar_layer.add_child(bar)
    _panel = load("res://scripts/village_map_panel.gd").new()
    _vp.add_child(_panel)
    if shot.has("font"):
        var f := FontFile.new()
        f.load_dynamic_font(DIR + "fonts/" + shot["font"])
        _panel.view.note_font = f
    var list: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(DIR + "list.json"))
    var img := Image.load_from_file(DIR + shot["map"])
    img.generate_mipmaps()
    _panel.lay_out(Vector2(list["map_w"], list["map_h"]), Vector2(1280, 720), 40.0)
    _panel.view.set_map(list, ImageTexture.create_from_image(img))


func _tick() -> void:
    _frames += 1
    if _frames == 1:
        if _shots.is_empty():
            quit(0)
            return
        _start(_shots[0])
    if _frames == 8 and _shots[0].has("zoom"):
        var z: Array = _shots[0]["zoom"]
        _panel.view.zoom(Vector2(z[0], z[1]), z[2])
    if _frames == 16:
        var shot: Dictionary = _shots.pop_front()
        _vp.get_texture().get_image().save_png(DIR + "out/" + shot["out"])
        _frames = 0
