extends SceneTree

## Rendered check of working clothes and wear (not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/trades_render_check.gd
## Each of WHO off duty, then in their trade's clothes, then those worn and
## threadbare; saves the six walk frames as OUT_DIR/trades-<frame>.png.

const ROWS := "C:/tmp/llm/llm1067/live_outfits.json"
const OUT_DIR := "C:/tmp/llm/llm1067/client/"
const WHO := [["John Ellis (salem)", "tavern"], ["Ezekiel Crane", "smithy"], ["Lewis Walker", "wright"], ["Elizabeth Ellis", "lodging"], ["Moses James", "shop"]]

var _dolls: Array = []
var _tick := 0


func _initialize() -> void:
    create_timer(40.0).timeout.connect(quit.bind(2))     # never left running
    get_root().size = Vector2i(1200, 560)
    var ground := ColorRect.new()
    ground.color = Color("587c3e")
    ground.size = Vector2(2000, 2000)
    get_root().add_child(ground)
    var rows: Array = JSON.parse_string(FileAccess.get_file_as_string(ROWS))
    for i in WHO.size():
        var row: Dictionary = rows.filter(func(r): return r["name"] == WHO[i][0])[0]
        for j in 4:
            var data := {"rig": "salem_base", "layers": row["layers"], "work_clothes": WHO[i][1] if j > 0 else "", "clothes_wear": maxi(0, j - 1)}
            var sheets := {}
            for path in FarmerDoll.sheet_paths(data):
                sheets[path] = load(path)
            var doll := FarmerDoll.new()
            doll.setup(data, sheets)
            doll.scale = Vector2(2, 2)
            doll.position = Vector2(i * 236 - 64 + j % 2 * 112 - 56 + 40, j / 2 * 270 - 40)
            get_root().add_child(doll)
            doll.animation = ["south", "south", "south", "south"][j] + "_walk"
            doll.pause()
            _dolls.append(doll)


func _process(_delta: float) -> bool:
    _tick += 1
    for doll in _dolls:
        doll.frame = (_tick / 5) % 6
    if _tick % 5 == 4:
        get_root().get_texture().get_image().save_png("%strades-%d.png" % [OUT_DIR, _tick / 5])
    return _tick >= 30
