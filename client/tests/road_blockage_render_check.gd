extends SceneTree

## Rendered look of what lies on a closed road (LLM-1629; not a CI suite: the
## headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/road_blockage_render_check.gd -- DIR PREFIX GROUND
## Three roads out of a wood, 1, 2 and 3 tiles wide, on the real ground, with our
## own trees and a villager. Each has the picture DIR/PREFIX-<width>-<summer|winter>.png
## on it. PREFIX "we" draws the roads from west to east. GROUND is summer or winter.
## Writes DIR/scene-PREFIX-GROUND-<zoom>.png at 1x and at play zoom.

const SalemRig = preload("res://scripts/salem_rig.gd")
const Woods = preload("res://scripts/village_edge_sheet.gd")
const VIEW := Vector2i(1280, 720)
const ZOOMS := [1.0, 0.4]
const W := 100
const H := 60
const MID := Vector2i(50, 30)
const WOMAN := ["body_curved", "shoes_curved", "shirt_curved", "skirt_curved", "bodice_curved", "apron_curved", "coif"]
const WOMAN_RAMPS := [{"skin": 1}, {"c4": 37}, {"c4": 25}, {"c3": 3}, {"c3": 33}, {"c4": 25}, {"c4": 25}]
# How far from the middle each road begins, and how wide it is.
const NORTH_SOUTH := [[-14, 1], [-2, 2], [10, 3]]
const WEST_EAST := [[-9, 1], [-2, 2], [6, 3]]

var _dir := ""
var _prefix := "ns"
var _ground := "summer"
var _west_east := false
var _roads: Array = NORTH_SOUTH
var _camera: Camera2D = null
var _tick := 0
var _shot := 0


func _initialize() -> void:
    var args := OS.get_cmdline_user_args()
    _dir = args[0]
    _prefix = args[1]
    _ground = args[2]
    _west_east = _prefix.begins_with("we")
    if _west_east:
        _roads = WEST_EAST
    get_root().size = VIEW
    var hard := Timer.new()
    hard.wait_time = 40.0
    hard.autostart = true
    hard.timeout.connect(func(): quit(2))
    get_root().add_child(hard)
    _camera = Camera2D.new()
    _camera.position = Vector2(MID * 32) + Vector2(16, 0)
    get_root().add_child(_camera)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.set("map_data", _map())
    ground.set("map_width", W)
    ground.set("map_height", H)
    get_root().add_child(ground)
    ground.call("rebuild")
    ground.call("set_season", _ground, false)
    var things := Node2D.new()
    things.y_sort_enabled = true
    get_root().add_child(things)
    _trees(things)
    for road in _roads:
        var texture := ImageTexture.create_from_image(Image.load_from_file("%s/%s-%d-%s.png" % [_dir, _prefix, road[1], _ground]))
        var s := Sprite2D.new()
        s.texture = texture
        s.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        # The middle of the road, on the row where it is closed. It lies on the ground.
        s.position = _at(road[0] + road[1] / 2.0, -3.5)
        get_root().add_child(s)
        get_root().move_child(s, things.get_index())
    _villager(things, _at(1.6, 1.5) if not _west_east else _at(1.2, 0.5))


## A point by its tiles along the edge of the wood and out of the wood.
func _at(along: float, out: float) -> Vector2:
    return (Vector2(MID) + (Vector2(out, along) if _west_east else Vector2(along, out))) * 32


func _is_road(x: int, y: int) -> bool:
    var along := (y - MID.y) if _west_east else (x - MID.x)
    for road in _roads:
        if along >= road[0] and along < road[0] + road[1]:
            return true
    return false


func _in_wood(x: int, y: int) -> bool:
    return ((x - MID.x) if _west_east else (y - MID.y)) < 0 and not _is_road(x, y)


func _map() -> Array:
    var rows: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            row.append(1 if _is_road(x, y) else (3 if _in_wood(x, y) else 2))
        rows.append(row)
    return rows


func _trees(parent: Node2D) -> void:
    var sheet: Texture2D = load("res://assets/trees/edge-woods-%s.png" % _ground)
    var kinds: Array = Woods.FRAMES.keys().filter(func(k): return k.ends_with("@m") or k.ends_with("@s"))
    var rng := RandomNumberGenerator.new()
    rng.seed = 7
    for y in H:
        for x in W:
            # Not right beside a road: no crown hides what is looked at.
            if not _in_wood(x, y) or rng.randf() > 0.55 or _near_the_place(x, y):
                continue
            var frame: Rect2 = Woods.FRAMES[kinds[rng.randi() % kinds.size()]]
            var piece := AtlasTexture.new()
            piece.atlas = sheet
            piece.region = frame
            var s := Sprite2D.new()
            s.texture = piece
            s.centered = false
            s.offset = Vector2(-frame.size.x * 0.5, -frame.size.y * 0.93)
            s.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
            s.position = Vector2(x * 32 + rng.randf_range(8, 24), y * 32 + rng.randf_range(8, 28))
            parent.add_child(s)


## No tree right beside a road, and no crown over the place where it is closed.
func _near_the_place(x: int, y: int) -> bool:
    if range(-1, 2).any(func(d): return _is_road(x + d, y) or _is_road(x, y + d)):
        return true
    if _west_east:
        return x > MID.x - 7 and range(1, 5).any(func(d): return _is_road(x, y - d))
    return y > MID.y - 6 and range(-3, 4).any(func(d): return _is_road(x + d, y))


func _villager(parent: Node2D, at: Vector2) -> void:
    var layers: Array = []
    for i in WOMAN.size():
        layers.append({"sheet": "res://assets/characters/layers/%s.png" % WOMAN[i], "ramps": WOMAN_RAMPS[i]})
    var data := {"rig": "salem_base", "layers": layers}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path) if ResourceLoader.exists(path) else null
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    if doll.sprite_frames == null:
        print("no villager")
        return
    doll.centered = false
    doll.position = at - Vector2(128 * PaperDoll.ANCHOR.x, 128 * PaperDoll.ANCHOR.y)
    parent.add_child(doll)
    doll.animation = "north_walk"
    doll.pause()


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 1:
        _camera.make_current()
        _camera.zoom = Vector2.ONE * ZOOMS[_shot]
    elif _tick == 5:
        get_root().get_texture().get_image().save_png("%s/scene-%s-%s-%d.png" % [_dir, _prefix, _ground, int(ZOOMS[_shot] * 100)])
        _shot += 1
        _tick = 0
        if _shot >= ZOOMS.size():
            print("done")
            quit(0)
            return true
    return false
