extends SceneTree

## Headless harness for the village's ox cart (LLM-1578, village_ox_cart.gd): what the
## engine sends (the world read, ox_cart_changed, a walk of kind "ox_cart", the
## arrival) through event_client.gd and world.gd's own step, to the cart and its driver
## on the map.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/village_ox_cart_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_the_cart_comes_goes_and_moves",
    "_test_a_trip",
    "_test_a_second_way_in_the_middle_of_a_trip",
    "_test_loading_in_the_middle_of_a_trip",
    "_test_the_driver_is_an_ordinary_villager_again",
]
const SHEET := "/tilesets/test/villager.png"

var _world: Node2D = null
var _events = null
var _clock := 100.0
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t: String in TESTS:
        _current = t
        _build()
        call(t)
        _world.objects_node.free()
        _world.ox_cart.free()
        _world.free()
        _events.free()
    for t: String in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[village_ox_cart_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("  FAIL  %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## world.gd off the tree, so that nothing is fetched, with its ox cart and one villager.
func _build() -> void:
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = {SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    _world.objects_node = Node2D.new()
    _world.ox_cart = Node.new()
    _world.ox_cart.set_script(load("res://scripts/village_ox_cart.gd"))
    _world.ox_cart.world = _world
    _world._walk_clock_override_s = _clock
    _events = load("res://scripts/event_client.gd").new()
    _events.world = _world
    _world.event_client = _events


func _amos(more := {}) -> Node2D:
    var anims := []
    for d in ["south", "east", "north", "west"]:
        for kind in ["idle", "walk", "drive", "goad"]:
            anims.append({"direction": d, "animation": kind, "row_index": 0, "frame_count": 1})
    var row := {"id": "amos", "display_name": "Amos", "kind": "npc_stateful", "state": "idle", "x": 100, "y": 104, "facing": "south",
        "sprite": {"id": "p", "sheet": SHEET, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}}
    row.merge(more)
    _world._on_npcs_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), JSON.stringify([row]).to_utf8_buffer(), HTTPRequest.new())
    return _world.placed_npcs["amos"]


func _state(x: int, y: int, facing: String, driver := "", wood := 0) -> Dictionary:
    var s := {"x": x, "y": y, "facing": facing, "wood": wood, "boards": 0}
    if driver != "":
        s["driver"] = driver
    return s


func _middle(x: int, y: int) -> Vector2:
    return root.get_node("VillageApi").tile_to_world(x, y) + Vector2(16, 16)


func _path(tiles: Array) -> Array:
    return tiles.map(func(t): return {"x": t[0], "y": t[1]})


## Let the village run for a while, in frames of a twentieth of a second.
func _run(seconds: float, each := Callable()) -> void:
    for i in roundi(seconds * 20.0):
        _clock += 0.05
        _world._walk_clock_override_s = _clock
        for id in _world.placed_npcs:
            var c: Node2D = _world.placed_npcs[id]
            if _world.ox_cart.is_driving(c):
                _world.ox_cart.walk_driver(c, 0.05)
            elif c.has_meta("walking"):
                _world._tick_npc_walk(c)
        _world.ox_cart._process(0.05)
        if each.is_valid():
            each.call()


func _anim(c: Node2D) -> String:
    return str(_world._npc_sprite(c).animation)


## The pair stands half of ROUNDING short of the place it was led to.
func _pair_of(place: Vector2, way: Vector2) -> Vector2:
    return place - way * OxCart.ROUNDING / 2.0


func _test_the_cart_comes_goes_and_moves() -> void:
    var oc = _world.ox_cart
    oc.apply(null)
    _check("no cart in the village", oc.cart, null)
    oc.apply(_state(100, 100, "west", "", 3))
    _check("the cart stands where the engine says", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(100, 100), Vector2.LEFT)), true)
    _check("facing as it says", [oc.cart.ox_facing, oc.cart.cart_facing], ["west", "west"])
    _check("with its load", oc.cart._load, 3 * OxCartTable.BOARD_LEVELS)
    _check("among the villagers", oc.cart.get_parent(), _world.objects_node)
    var first: OxCart = oc.cart
    oc.apply(_state(100, 100, "west", "", 1))
    _check("the same cart, unloaded", [oc.cart == first, oc.cart._load], [true, OxCartTable.BOARD_LEVELS])
    oc.apply(_state(140, 90, "south"))
    _check("put somewhere else: it is there at once", [oc.cart == first, oc.cart.pair_at().is_equal_approx(_pair_of(_middle(140, 90), Vector2.DOWN))], [true, true])
    oc.apply(null)
    _check("taken away", oc.cart, null)
    _done()


func _test_a_trip() -> void:
    var amos := _amos()
    var oc = _world.ox_cart
    oc.apply(_state(100, 100, "east"))
    oc.apply(_state(100, 100, "east", "amos"))
    _events._on_npc_walking({"id": "amos", "path": _path([[100, 100], [101, 100], [102, 100], [103, 100], [104, 100], [105, 100], [106, 100], [107, 100]]), "dest_kind": "ox_cart", "attempt_id": 1})
    _check("he is on the way with the oxen", oc.is_driving(amos), true)
    var start: Vector2 = oc.cart.pair_at()
    # Seven tiles at half pace take as long as fourteen on foot.
    var whole: float = 14.0 * root.get_node("VillageApi").LOCOMOTION_TICK_SECONDS
    _run(whole / 2.0)
    _check("half the way in half the time", absf(oc.cart.pair_at().x - start.x - 3.5 * 32.0) < 3.0, true)
    _check("he walks on their left, goad in hand", [amos.position.y < oc.cart.pair_at().y - 20.0, absf(amos.position.x - oc.cart.pair_at().x) < 3.0, _anim(amos)], [true, true, "east_drive"])
    _run(whole / 2.0 + 0.2)
    _check("the team is at the end of the way", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(107, 100), Vector2.RIGHT)), true)
    _check("he waits by them for the engine's word", [oc.is_driving(amos), _anim(amos)], [true, "east_goad"])
    _done()


func _test_a_second_way_in_the_middle_of_a_trip() -> void:
    _amos()
    var oc = _world.ox_cart
    oc.apply(_state(100, 100, "east", "amos"))
    _events._on_npc_walking({"id": "amos", "path": _path([[100, 100], [101, 100], [102, 100], [103, 100], [104, 100], [105, 100]]), "dest_kind": "ox_cart", "attempt_id": 1})
    _run(3.0)
    var last := {"at": oc.cart.pair_at(), "jump": 0.0, "back": 0.0}
    # The engine is a little behind what is drawn, then goes round somebody.
    _events._on_npc_walking({"id": "amos", "path": _path([[102, 100], [103, 100], [103, 101], [104, 101], [105, 101], [106, 101]]), "dest_kind": "ox_cart", "attempt_id": 2})
    _run(9.0, func():
        last.jump = maxf(last.jump, last.at.distance_to(oc.cart.pair_at()))
        last.back = maxf(last.back, last.at.x - oc.cart.pair_at().x)
        last.at = oc.cart.pair_at())
    _check("the cart never jumps", last.jump < 3.0, true)
    _check("nor goes back", last.back < 0.5, true)
    _check("and ends on the second way", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(106, 101), Vector2.RIGHT)), true)
    _done()


## The world read and the people come in either order.
func _test_loading_in_the_middle_of_a_trip() -> void:
    var walk := {"walk": {"id": "amos", "path": _path([[110, 100], [111, 100], [112, 100]]), "dest_kind": "ox_cart", "attempt_id": 5}}
    var oc = _world.ox_cart
    var amos := _amos(walk)
    _run(0.5)
    _check("no cart yet: he is on his way all the same", [oc.cart, oc.is_driving(amos)], [null, true])
    oc.apply(_state(110, 100, "east", "amos", 2))
    _run(0.1)
    _check("the cart is with him", oc.cart.pair_at().distance_to(_middle(110, 100)) < 2.0 * OxCart.ROUNDING, true)
    # Its arrival may have been missed: the walk ends by itself.
    _run(6.0)
    _check("and he does not stand there with his goad for good", [amos.has_meta("walking"), _anim(amos)], [false, "east_idle"])
    _done()


func _test_the_driver_is_an_ordinary_villager_again() -> void:
    var amos := _amos()
    var oc = _world.ox_cart
    oc.apply(_state(100, 100, "east", "amos"))
    _events._on_npc_walking({"id": "amos", "path": _path([[100, 100], [101, 100], [102, 100], [103, 100]]), "dest_kind": "ox_cart", "attempt_id": 1})
    _run(3.0)
    # The engine is there first, as it always is: a tick, or a whole tile.
    oc.apply(_state(103, 100, "east"))
    _events._on_npc_arrived({"id": "amos", "x": 103, "y": 99, "attempt_id": 1})
    _check("he leads no more", oc.is_driving(amos), false)
    _run(4.0)
    _check("the cart rolls on to its place", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(103, 100), Vector2.RIGHT)), true)
    _check("he stands where the engine has him", [amos.position, amos.has_meta("walking")], [root.get_node("VillageApi").tile_to_world(103, 99), false])
    _events._on_npc_walking({"id": "amos", "path": _path([[103, 99], [103, 98], [103, 97]]), "dest_kind": "position", "attempt_id": 2})
    var there: Vector2 = oc.cart.pair_at()
    _run(2.0)
    _check("he walks off and the oxen stay", [amos.position.y < root.get_node("VillageApi").tile_to_world(103, 99).y - 32.0, oc.cart.pair_at()], [true, there])
    _check("on foot", _anim(amos).ends_with("_walk"), true)
    _done()
