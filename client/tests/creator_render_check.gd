extends SceneTree

## Rendered check of the character creator (not a CI suite: the headless renderer
## draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/creator_render_check.gd -- rows.json name out.png
## Opens it on the outfit called name in rows.json ({name, layers}), with the
## wardrobe the engine serves (tests/fixtures/wardrobe.json).

var _creator: Node = null
var _tick := 0


func _initialize() -> void:
    create_timer(30.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_open, CONNECT_ONE_SHOT)


func _open() -> void:
    get_root().size = Vector2i(1280, 800)
    var args := OS.get_cmdline_user_args()
    var row: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(args[0])).filter(func(r): return r["name"] == args[1])[0]
    _creator = load("res://scripts/character_creator.gd").new()
    _creator.world = load("res://scripts/world.gd").new()
    get_root().add_child(_creator)
    _creator._in_flight = true      # no request of its own
    _creator.open(true, args[1], {"rig": "salem_base", "sheet": row["layers"][0]["sheet"], "layers": row["layers"]})
    var wardrobe: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/wardrobe.json"))
    wardrobe["held"] = wardrobe.get("goods", {}).keys()
    _creator._on_wardrobe_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), JSON.stringify(wardrobe).to_utf8_buffer())


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 20:
        get_root().get_texture().get_image().save_png(OS.get_cmdline_user_args()[2])
    return _tick >= 20
