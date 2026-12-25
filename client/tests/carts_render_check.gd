extends SceneTree

## Rendered check of the carts (LLM-1578, LLM-1582; not a CI suite: the headless renderer
## draws nothing). Runs windowed, by hand:
##   godot_console --path client --script res://tests/carts_render_check.gd
## Drives four carts at twice an ox's pace on the real ground: round a square, along steps
## (a road on the slant), and two that stand; a driver walks beside the first. Saves a
## frame every 0.5 s of driving as OUT_DIR/<kind>-<n>.png. "-- parade" after the
## script saves one picture instead: every direction with a full, a half and an empty
## cart. "horse" beside it draws horse carts, and one of those that stand is tied to a
## post. Run the --import step first.

const OUT_DIR := "C:/tmp/llm/carts/check/"
const VIEW := Vector2i(1280, 880)
const W := 50
const H := 36
const SPEED := 48.0
const SHOTS := 64
const DRIVE := 0.5                 # seconds driven between two pictures
const L := "res://assets/characters/layers/"
const MAN := [["body", {"skin": 0}], ["breeches", {"c3": 3}], ["boots", {"c4": 37}], ["shirt", {"c4": 25}], ["waistcoat", {"c3": 21}],
    ["hair", {"hair": 37}], ["hat_felt", {"c3": 3, "c4": 37}]]
const WAYS := {"east": Vector2.RIGHT, "southeast": Vector2(1, 1), "south": Vector2.DOWN, "southwest": Vector2(-1, 1), "west": Vector2.LEFT,
    "northwest": Vector2(-1, -1), "north": Vector2.UP, "northeast": Vector2(1, -1)}

var _village: Node2D = null
var _driven: Array = []            # [cart, its road, how far along it]
var _man: PaperDoll = null
var _shot := 0
var _wait := 0
var _parade := false
var _horse := false


func _initialize() -> void:
    _parade = OS.get_cmdline_user_args().has("parade")
    _horse = OS.get_cmdline_user_args().has("horse")
    create_timer(55.0).timeout.connect(quit.bind(2))     # never left running
    process_frame.connect(_build, CONNECT_ONE_SHOT)


func _build() -> void:
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    get_root().size = VIEW
    var map: Array = []
    for y in H:
        var row: Array = []
        for x in W:
            row.append(1 if _parade or (x in range(2, 5) or x in range(12, 15) or y in range(3, 6) or y in range(16, 19)) and x < 21 or absi(x - y - 12) < 3 else 2)
        map.append(row)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.set("map_data", map)
    ground.set("map_width", W)
    ground.set("map_height", H)
    get_root().add_child(ground)
    ground.call("rebuild")
    _village = Node2D.new()
    _village.y_sort_enabled = true
    _village.z_index = 10
    get_root().add_child(_village)
    var camera := Camera2D.new()
    camera.position = Vector2(672, 480) if not _parade else Vector2(800, 576)
    camera.zoom = Vector2.ONE * (0.85 if _parade else 0.95)
    get_root().add_child(camera)
    camera.make_current()
    if _parade:
        var i := 0
        for facing: String in WAYS:
            for k in 3:
                _add(Vector2(270 + (i % 4) * 350, 235 + (i / 4) * 480 + k * 155) + (WAYS[facing] as Vector2).normalized() * 40, WAYS[facing], [3, 1, 0][k], [2, 1, 0][k])
            i += 1
    else:
        _drive([Vector2(112, 144), Vector2(112, 560), Vector2(432, 560), Vector2(432, 144), Vector2(112, 144)], 3, 1)
        var steps: Array = [Vector2(560, 144)]
        for n in 20:
            steps.append(steps[-1] + (Vector2(32, 0) if n % 2 == 0 else Vector2(0, 32)))
        _drive(steps, 0, 2)
        var tied := _add(Vector2(230, 350), Vector2.LEFT, 2, 0)
        if _horse:
            _post_for(tied)
        _add(Vector2(1180, 300), Vector2.UP, 1, 1)
        _man = _driver()
    _shot = 0


func _add(at: Vector2, way: Vector2, wood: int, boards: int) -> DrawnCart:
    var cart: DrawnCart = HorseCart.new() if _horse else OxCart.new()
    _village.add_child(cart)
    cart.start(at, way)
    if cart is HorseCart:
        cart.set_coat_of(str(at))
        cart.set_load([{}, {"keg": 1}, {"basket": 3}, {"keg": 1, "crate": 1, "sack": 1, "basket": 1}][wood])
    else:
        cart.set_load({"wood": wood, "boards": boards})
    return cart


func _post_for(cart: HorseCart) -> void:
    var post := Sprite2D.new()
    var cell: Array = HorseCartTable.CART["post"][0]
    post.texture = load(HorseCartTable.CART_SHEET)
    post.region_enabled = true
    post.region_rect = Rect2(cell[0], cell[1], cell[2], cell[3])
    post.centered = false
    post.offset = Vector2(cell[4], cell[5])
    post.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    post.position = cart.pair_at() + Vector2(-80, 0)
    _village.add_child(post)
    cart.tie(post.position)


func _drive(road: Array, wood: int, boards: int) -> void:
    _driven.append([_add(road[0], road[1] - road[0], wood, boards), road, 0.0])


func _driver() -> PaperDoll:
    var data := {"rig": "salem_base", "layers": MAN.map(func(m): return {"sheet": L + m[0] + ".png", "ramps": m[1]})}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    doll.position = -128 * PaperDoll.ANCHOR
    var at := Node2D.new()
    at.add_child(doll)
    _village.add_child(at)
    return doll


static func _along(road: Array, far: float) -> Vector2:
    var left := far
    for i in range(1, road.size()):
        var step: float = road[i - 1].distance_to(road[i])
        if left <= step:
            return (road[i - 1] as Vector2).move_toward(road[i], left)
        left -= step
    return road[-1]


func _process(_delta: float) -> bool:
    if _village == null:
        return false
    _wait += 1
    if _wait == 1:
        for one in _driven:
            for n in 12:                                 # in small steps, as the client moves people
                one[2] += SPEED * DRIVE / 12.0
                one[0].lead(_along(one[1], one[2]))
        if _man != null:
            # On the left of the pair, as a drover walks.
            var cart: DrawnCart = _driven[0][0]
            var way: Vector2 = {"south": Vector2.DOWN, "north": Vector2.UP, "east": Vector2.RIGHT, "west": Vector2.LEFT}[cart.team_facing]
            var left := Vector2(way.y, -way.x)
            (_man.get_parent() as Node2D).position = cart.pair_at() + left * (44.0 if way.x == 0.0 else 32.0) + Vector2(0, 6)
            if _horse:
                (_man.get_parent() as Node2D).position = cart.pair_at() + left * (28.0 if way.x == 0.0 else 30.0) + way * 22.0 + Vector2(0, 6)
            _man.play(cart.team_facing + ("_walk" if _horse else "_drive"))
            _man.pause()
            _man.frame = _shot * 4 % 6
    elif _wait == 4:
        _wait = 0
        get_root().get_texture().get_image().save_png(OUT_DIR + ("horse" if _horse else "ox") + ("-parade.png" if _parade else "-%02d.png" % _shot))
        _shot += 1
    return _parade and _shot > 0 or _shot >= SHOTS
