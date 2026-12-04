extends SceneTree

## Rendered check of outfits (not a CI suite: the headless renderer draws nothing).
## Runs windowed, by hand:
##   godot_console --path client --script res://tests/outfits_render_check.gd -- rows.json out.png
## Each outfit of rows.json ({name, layers}) facing south, east and north, named.

const COLUMNS := 6

var _tick := 0


func _initialize() -> void:
    create_timer(30.0).timeout.connect(quit.bind(2))     # never left running
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(OS.get_cmdline_user_args()[0]))
    get_root().size = Vector2i(1280, 720)
    var ground := ColorRect.new()
    ground.color = Color("587c3e")
    ground.size = Vector2(2000, 2000)
    get_root().add_child(ground)
    for i in rows.size():
        var data := {"rig": "salem_base", "layers": rows[i]["layers"]}
        var sheets := {}
        for path in FarmerDoll.sheet_paths(data):
            sheets[path] = load(path)
            if sheets[path] == null:
                print("FAIL %s: no sheet %s" % [rows[i]["name"], path])
        var at := Vector2(i % COLUMNS * 212 + 6, i / COLUMNS * 116)
        for j in 3:
            var doll := FarmerDoll.new()
            doll.setup(data, sheets)
            doll.position = at + Vector2(j * 64 - 32, -4)
            get_root().add_child(doll)
            doll.animation = ["south", "east", "north"][j] + "_idle"
        var label := Label.new()
        label.text = rows[i]["name"]
        label.position = at + Vector2(48, 86)
        label.add_theme_font_size_override("font_size", 13)
        get_root().add_child(label)


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 6:
        get_root().get_texture().get_image().save_png(OS.get_cmdline_user_args()[1])
    return _tick >= 6
