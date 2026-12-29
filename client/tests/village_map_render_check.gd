extends SceneTree
## Draws the window with the village's map (village_map_panel.gd), for a look at it. Not a CI
## suite: the headless renderer draws nothing. Runs windowed, by hand, and quits by itself:
##   godot_console --path client --position -4000,-4000 --resolution 320x180 --audio-driver Dummy
##     --script res://tests/village_map_render_check.gd -- <map.json> <map.png> <out.png> [words]
## The first two are answers of the engine: /umbilical/map, and /umbilical/map.png?scale=8.
## Words: "upright" or "sideways", a phone; "tablet"; else a desktop. "zoom=x,y,factor": zoomed
## at that place of the map. "pack": Your Pack with the row that opens it.

var _frames := 0
var _args: PackedStringArray = []
var _vp: SubViewport = null
var _panel: CanvasLayer = null


func _initialize() -> void:
    create_timer(30.0).timeout.connect(quit.bind(2))     # never left running
    _args = OS.get_cmdline_user_args()
    process_frame.connect(_tick)


func _start() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var pixels := Vector2i(1920, 1080)
    var design := Vector2(1280, 720)
    if _args.has("upright") or _args.has("sideways") or _args.has("tablet"):
        guard._touch_text = true
        guard._phone = not _args.has("tablet")
        pixels = Vector2i(1280, 800) if _args.has("tablet") else (Vector2i(780, 1688) if _args.has("upright") else Vector2i(1688, 780))
        guard._upright = not guard.is_sideways(pixels, "")
        design = Vector2(guard.design_base(guard._upright))
    var scale := minf(pixels.x / design.x, pixels.y / design.y)
    _vp = SubViewport.new()
    _vp.size = pixels
    _vp.size_2d_override = Vector2i((Vector2(pixels) / scale).round())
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
    if _args.has("pack"):
        bar.set_purse(14, [])
        var pack_layer := CanvasLayer.new()
        pack_layer.layer = 4
        _vp.add_child(pack_layer)
        var pack: Control = load("res://scripts/inventory_panel.gd").new()
        pack_layer.add_child(pack)
        pack.set_inventory([
            {"item_kind": "village_map", "display_label": "Map of Salem", "quantity": 0, "uncounted": true, "actions": ["open"],
                "description": "The whole village on one sheet: the houses, the roads and the water. Press a place on it to look there."},
            {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": ["eat"]},
            {"item_kind": "lantern", "display_label": "Horn lantern", "quantity": 1, "category": "tool", "actions": ["light"]}])
        pack.show_at(Rect2(design.x - 180.0, 4, 70, 32))
        pack.toggle_description("village_map")
        return
    _panel = load("res://scripts/village_map_panel.gd").new()
    var list := FileAccess.get_file_as_bytes(_args[0])
    var version := str(JSON.parse_string(list.get_string_from_utf8())["version"])
    _panel.fetch = func(route: String, answered: Callable) -> void:
        if route.contains(".png"):
            answered.call(200, PackedStringArray(["x-map-version: " + version]), FileAccess.get_file_as_bytes(_args[1]))
        else:
            answered.call(200, PackedStringArray(), list)
    # The parchment is not in this repo: "sheet=<story-sheet.png>", else plain paper.
    _panel.fetch_art = func(answered: Callable) -> void:
        for word in _args:
            if word.begins_with("sheet="):
                answered.call(200, PackedStringArray(), FileAccess.get_file_as_bytes(word.trim_prefix("sheet=")))
    _vp.add_child(_panel)
    _panel.open()


func _tick() -> void:
    _frames += 1
    if _frames == 1:
        _start()
    if _frames == 8:
        for word in _args:
            if word.begins_with("zoom="):
                var z := word.trim_prefix("zoom=").split_floats(",")
                _panel.view.zoom(Vector2(z[0], z[1]), z[2])
    if _frames == 16:
        _vp.get_texture().get_image().save_png(_args[2])
        quit(0)
