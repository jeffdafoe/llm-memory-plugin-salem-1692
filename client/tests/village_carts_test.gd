extends SceneTree

## Headless harness for the village's carts (LLM-1578, LLM-1582, village_carts.gd): what the
## engine sends (the world read, cart_changed for every tile, a walk of kind "cart",
## the arrival) through event_client.gd and world.gd's own step, to the cart and its driver
## on the map.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/village_carts_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_the_cart_comes_goes_and_moves",
    "_test_a_trip",
    "_test_it_waits_when_the_engine_waits",
    "_test_it_takes_every_turn_and_never_jumps",
    "_test_loading_in_the_middle_of_a_wait",
    "_test_arriving_while_it_is_still_behind",
    "_test_turned_by_hand",
    "_test_turned_by_hand_while_it_is_still_behind",
    "_test_loading_after_a_turn",
    "_test_the_cart_is_taken_from_under_him",
    "_test_no_oxen_at_night",
    "_test_two_carts_and_the_world_read",
    "_test_a_horse_cart",
]
const SHEET := "/tilesets/test/villager.png"

## The one cart that most of the tests are about, whether the village has it or not.
class OneCart extends RefCounted:
    var carts: Node
    var it: Node:
        get: return carts.carts.get("c", null)
    var cart: DrawnCart:
        get: return it.cart if it != null else null
    var _led: Vector2:
        get: return it._led

    func apply(state) -> void:
        carts.changed("c", state)

    func leads(npc: String) -> bool:
        return carts.led_by(npc) != null

    func his_place() -> Vector2:
        return it.his_place()

var _world: Node2D = null
var oc: OneCart = null
var _events = null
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
        _world.carts.free()
        _world.free()
        _events.free()
    for t: String in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[village_carts_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("  FAIL  %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## world.gd off the tree, so that nothing is fetched, with its carts and one villager.
func _build() -> void:
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = {SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    _world.objects_node = Node2D.new()
    _world.carts = load("res://scripts/village_carts.gd").new()
    _world.carts.world = _world
    oc = OneCart.new()
    oc.carts = _world.carts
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
    var s := {"x": x, "y": y, "id": "c", "kind": "ox", "facing": facing, "load": {"wood": wood} if wood > 0 else {}}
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
        for id in _world.placed_npcs:
            var c: Node2D = _world.placed_npcs[id]
            var led: Node = _world.carts.led_by(id)
            if led != null:
                led.walk_driver(c, 0.05)
            elif c.has_meta("walking"):
                _world._tick_npc_walk(c)
        for cart: Node in _world.carts.carts.values():
            cart._process(0.05)
            cart.cart._process(0.05)
        if each.is_valid():
            each.call()


func _anim(c: Node2D) -> String:
    return str(_world._npc_sprite(c).animation)


## The pair stands half of ROUNDING short of the place it was led to.
func _pair_of(place: Vector2, way: Vector2) -> Vector2:
    return place - way * OxCart.ROUNDING / 2.0


func _test_the_cart_comes_goes_and_moves() -> void:
    oc.apply(null)
    _check("no cart in the village", oc.cart, null)
    oc.apply(_state(100, 100, "west", "", 3))
    _check("the cart stands where the engine says", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(100, 100), Vector2.LEFT)), true)
    _check("facing as it says", [oc.cart.team_facing, oc.cart.cart_facing], ["west", "west"])
    _check("with its load", oc.cart._load, 3 * OxCartTable.BOARD_LEVELS)
    _check("among the villagers", oc.cart.get_parent(), _world.objects_node)
    var first: DrawnCart = oc.cart
    oc.apply(_state(100, 100, "west", "", 1))
    _check("the same cart, unloaded", [oc.cart == first, oc.cart._load], [true, OxCartTable.BOARD_LEVELS])
    oc.apply(_state(140, 90, "south"))
    _check("put somewhere else: it is there at once", [oc.cart == first, oc.cart.pair_at().is_equal_approx(_pair_of(_middle(140, 90), Vector2.DOWN))], [true, true])
    oc.apply(null)
    _check("taken away", oc.cart, null)
    _done()


## The engine's step: a frame, then the time of two ticks of its walkers.
const STEP_TIME := 4.0 / 3.0

## Lead Amos and the cart over tiles as the engine does: the walk, then a frame a tile.
func _set_out(tiles: Array, facing: String) -> Node2D:
    var amos := _amos()
    oc.apply(_state(tiles[0][0], tiles[0][1], facing))
    oc.apply(_state(tiles[0][0], tiles[0][1], facing, "amos"))
    _events._on_npc_walking({"id": "amos", "path": _path(tiles), "dest_kind": "cart", "attempt_id": 1})
    return amos


func _step(from: Array, to: Array, driver := "amos") -> void:
    var facing: String = {[1, 0]: "east", [0, 1]: "south", [-1, 0]: "west", [0, -1]: "north"}[[to[0] - from[0], to[1] - from[1]]]
    oc.apply(_state(to[0], to[1], facing, driver))


func _test_a_trip() -> void:
    var tiles := []
    for i in 9:
        tiles.append([100 + i, 100])
    var amos := _set_out(tiles, "east")
    _check("he is on the way with the oxen", [oc.leads("amos"), amos.has_meta("walking")], [true, true])
    var seen := {"stood": 0, "anims": {}}
    for i in range(1, 9):
        _step(tiles[i - 1], tiles[i])
        _run(STEP_TIME, func():
            if i > 2 and i < 8:
                seen.anims[_anim(amos)] = true
                seen.stood += 1 if oc.cart.is_standing() else 0)
        _check("tile %d: no more than two behind the engine" % i, _middle(tiles[i][0], 100).x - oc._led.x <= 64.0, true)
        _check("tile %d: never ahead of it" % i, oc._led.x <= _middle(tiles[i][0], 100).x, true)
    _check("it does not stand between two tiles", seen.stood, 0)
    _check("he walks with his goad all the way", seen.anims.keys(), ["east_drive"])
    _check("on their left", [amos.position.y < oc.cart.pair_at().y - 20.0, absf(amos.position.x - oc.cart.pair_at().x) < 3.0], [true, true])
    _done()


func _test_it_waits_when_the_engine_waits() -> void:
    var amos := _set_out([[100, 100], [101, 100], [102, 100], [102, 101], [102, 102]], "east")
    _step([100, 100], [101, 100])
    _run(STEP_TIME)
    # Somebody stands at the turn: the engine says nothing for a while.
    _run(12.0)
    _check("it stands where the engine has it", [oc.cart.pair_at().is_equal_approx(_pair_of(_middle(101, 100), Vector2.RIGHT)), oc.cart.is_standing()], [true, true])
    _check("and he with it", _anim(amos), "east_goad")
    _step([101, 100], [102, 100])
    _run(0.5)
    _check("then it goes on", [oc.cart.is_standing(), _anim(amos)], [false, "east_drive"])
    _done()


func _test_it_takes_every_turn_and_never_jumps() -> void:
    var tiles := [[100, 100], [101, 100], [102, 100], [102, 101], [102, 102], [103, 102], [104, 102], [104, 101], [104, 100], [104, 99]]
    _set_out(tiles, "east")
    var seen := {"at": oc._led, "jump": 0.0, "off": 0.0}
    for i in range(1, tiles.size()):
        _step(tiles[i - 1], tiles[i])
        _run(STEP_TIME, func():
            seen.jump = maxf(seen.jump, seen.at.distance_to(oc._led))
            seen.at = oc._led
            # Always on the line between two blocks of the way.
            var off := INF
            for k in range(1, tiles.size()):
                off = minf(off, Geometry2D.get_closest_point_to_segment(oc._led, _middle(tiles[k - 1][0], tiles[k - 1][1]), _middle(tiles[k][0], tiles[k][1])).distance_to(oc._led))
            seen.off = maxf(seen.off, off))
    _check("it never jumps", seen.jump < 3.0, true)
    _check("it is led along the way, turn for turn", seen.off < 0.01, true)
    _done()


## A client that comes while the engine waits. The world read and the people come in
## either order.
func _test_loading_in_the_middle_of_a_wait() -> void:
    var walk := {"x": 110, "walk": {"id": "amos", "path": _path([[110, 100], [111, 100], [112, 100]]), "dest_kind": "cart", "attempt_id": 5}}
    var amos := _amos(walk)
    _run(0.1)
    _check("no cart yet: he is on his way all the same", [oc.cart, amos.has_meta("walking")], [null, true])
    oc.apply(_state(110, 100, "east", "amos", 2))
    _run(8.0)
    _check("the cart waits where the engine has it", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(110, 100), Vector2.RIGHT)), true)
    _check("he waits beside it", [amos.position.distance_to(oc.his_place()) < 1.0, _anim(amos)], [true, "east_goad"])
    _step([110, 100], [111, 100])
    _run(STEP_TIME)
    _check("and goes on with it", oc.cart.pair_at().x > _pair_of(_middle(110, 100), Vector2.RIGHT).x + 20.0, true)
    _done()


func _test_arriving_while_it_is_still_behind() -> void:
    var tiles := [[100, 100], [101, 100], [102, 100], [102, 101], [102, 102]]
    var amos := _set_out(tiles, "east")
    # A slow connection: the last tiles, the end of the trip and the arrival at once.
    for i in range(1, tiles.size()):
        _step(tiles[i - 1], tiles[i])
    oc.apply(_state(102, 102, "south"))
    _events._on_npc_arrived({"id": "amos", "x": 104, "y": 102, "attempt_id": 1})
    _check("he leads it no more", oc.leads("amos"), false)
    var seen := {"corner": INF}
    _run(9.0, func(): seen.corner = minf(seen.corner, oc._led.distance_to(_middle(102, 100))))
    _check("it still goes round the corner", seen.corner < 3.0, true)
    _check("to its place", oc.cart.pair_at().is_equal_approx(_pair_of(_middle(102, 102), Vector2.DOWN)), true)
    _check("he stands where the engine has him", [amos.position, amos.has_meta("walking")], [root.get_node("VillageApi").tile_to_world(104, 102), false])
    _events._on_npc_walking({"id": "amos", "path": _path([[104, 102], [104, 101], [104, 100]]), "dest_kind": "position", "attempt_id": 2})
    var there: Vector2 = oc.cart.pair_at()
    _world._walk_clock_override_s = float(amos.get_meta("walking")["started_at_s"]) + 1.0
    _run(0.1)
    _check("he walks off, and the oxen stay", [amos.position.y < root.get_node("VillageApi").tile_to_world(104, 102).y - 32.0, _anim(amos), oc.cart.pair_at()], [true, "north_walk", there])
    _done()


func _test_turned_by_hand() -> void:
    var amos := _amos()
    oc.apply(_state(100, 100, "east"))
    oc.apply(_state(100, 100, "west"))
    _run(0.1)
    _check("on the same tiles, the other way round", [oc.cart.cart_facing, oc.cart.pair_at().is_equal_approx(_pair_of(_middle(100, 100), Vector2.LEFT))], ["west", true])
    oc.apply(_state(100, 100, "west", "amos"))
    _step([100, 100], [99, 100])
    _run(STEP_TIME)
    _check("and away", [oc.cart.cart_facing, amos.position.y > oc.cart.pair_at().y], ["west", true])
    _done()


func _test_the_cart_is_taken_from_under_him() -> void:
    var amos := _set_out([[100, 100], [101, 100], [102, 100]], "east")
    _step([100, 100], [101, 100])
    _run(STEP_TIME)
    oc.apply(null)
    var at := amos.position
    _run(2.0)
    _check("he stands, and does not go on alone", [oc.cart, amos.has_meta("walking"), amos.position, _anim(amos)], [null, false, at, "east_idle"])
    _done()


## The next trip begins with a turn by hand, while the end of the last one is still to
## come here.
func _test_turned_by_hand_while_it_is_still_behind() -> void:
    var tiles := [[100, 100], [101, 100], [102, 100], [102, 101], [102, 102]]
    _set_out(tiles, "east")
    for i in range(1, tiles.size()):
        _step(tiles[i - 1], tiles[i])
    oc.apply(_state(102, 102, "south"))
    oc.apply(_state(102, 102, "west"))
    oc.apply(_state(102, 102, "west", "amos"))
    _step([102, 102], [101, 102])
    var seen := {"corner": INF, "end": INF}
    _run(11.0, func():
        seen.corner = minf(seen.corner, oc._led.distance_to(_middle(102, 100)))
        seen.end = minf(seen.end, oc._led.distance_to(_middle(102, 102))))
    _check("it still goes round the last corner, to the end", [seen.corner < 3.0, seen.end < 3.0], [true, true])
    _check("and then away, turned", [oc._led.is_equal_approx(_middle(101, 102)), oc.cart.cart_facing], [true, "west"])
    _done()


## One client saw the cart come round a corner; another comes while it waits there. They
## see it standing alike.
func _test_loading_after_a_turn() -> void:
    var tiles := []
    for i in 10:
        tiles.append([100 + i, 100])
    tiles.append_array([[109, 101], [109, 102]])
    _set_out(tiles, "east")
    for i in range(1, tiles.size()):
        _step(tiles[i - 1], tiles[i])
    _run(25.0)
    var saw := [oc.cart.pair_at(), oc.cart.axle_at(), oc.cart.cart_facing, oc.cart.team_facing]
    _check("the cart is not straight behind them, or this shows nothing", absf(saw[1].x - saw[0].x) > 20.0, true)

    oc.apply(null)
    var state := _state(109, 102, "south", "amos")
    state["trail"] = _path(tiles.slice(tiles.size() - 9, tiles.size() - 1))
    oc.apply(state)
    _check("the pair", oc.cart.pair_at().distance_to(saw[0]) < 0.5, true)
    _check("the cart behind it", oc.cart.axle_at().distance_to(saw[1]) < 3.0, true)
    _check("facing alike", [oc.cart.cart_facing, oc.cart.team_facing], [saw[2], saw[3]])
    _done()


## At night the cart stands there without its oxen; not before it has come to its place, and
## in the morning they are back.
func _test_no_oxen_at_night() -> void:
    await _build()
    var oxen := func() -> Array: return [(oc.cart as OxCart)._far.visible, (oc.cart as OxCart)._near.visible]
    oc.apply(_state(10, 10, "east"))
    _check("by day they are there", oxen.call(), [true, true])
    var home := _state(12, 10, "east")
    home["unhitched"] = true
    oc.apply(_state(11, 10, "east"))
    oc.apply(home)
    _check("on its last steps they still draw it", oxen.call(), [true, true])
    await _run(4.0)
    _check("in its place it stands alone", oxen.call(), [false, false])
    _check("and is still there itself", (oc.cart as OxCart)._cart.visible, true)
    oc.apply(_state(12, 10, "east"))
    _check("in the morning they are back", oxen.call(), [true, true])
    _done()


func _horse(id: String, x: int, y: int, facing: String, more := {}) -> Dictionary:
    var state := {"id": id, "kind": "horse", "x": x, "y": y, "facing": facing}
    state.merge(more)
    return state


func _test_two_carts_and_the_world_read() -> void:
    _world.carts.apply_all([_state(100, 100, "east"), _horse("h", 120, 100, "west")])
    var ox: DrawnCart = _world.carts.carts["c"].cart
    var horse: DrawnCart = _world.carts.carts["h"].cart
    _check("each is drawn as what it is", [ox is OxCart, horse is HorseCart], [true, true])
    _world.carts.changed("h", _horse("h", 119, 100, "west"))
    _run(2.0)
    _check("one goes, the other stays", [_world.carts.carts["h"]._led, _world.carts.carts["c"]._led], [_middle(119, 100), _middle(100, 100)])
    _world.carts.apply_all([_horse("h", 119, 100, "west")])
    _check("the next world read has one left", [_world.carts.carts.keys(), _world.carts.carts["h"].cart == horse], [["h"], true])
    _world.carts.apply_all(null)
    _check("and one without carts has none", _world.carts.carts.size(), 0)
    _done()


func _test_a_horse_cart() -> void:
    var amos := _amos()
    _world.carts.changed("h", _horse("h", 100, 100, "east", {"load": {"keg": 1, "basket": 2}}))
    _world.carts.changed("h", _horse("h", 100, 100, "east", {"driver": "amos", "load": {"keg": 1, "basket": 2}}))
    var it: Node = _world.carts.carts["h"]
    _check("its goods", it.cart._goods, ["keg", "basket", "basket"] as Array[String])
    _events._on_npc_walking({"id": "amos", "path": _path([[100, 100], [101, 100], [102, 100], [103, 100], [104, 100]]), "dest_kind": "cart", "attempt_id": 1})
    var api = root.get_node("VillageApi")
    _check("announced at a walker's pace", is_equal_approx(amos.get_meta("walking")["speed"], api.walk_speed_px_per_s()), true)
    var seen := {}
    for i in range(1, 5):
        _world.carts.changed("h", _horse("h", 100 + i, 100, "east", {"driver": "amos"}))
        _run(float(api.tile_size) / api.walk_speed_px_per_s(), func():
            if i > 2:
                seen[_anim(amos)] = true)
        _check("tile %d: no more than two behind the engine" % i, _middle(100 + i, 100).x - it._led.x <= 64.0, true)
    _check("he leads it on foot, without a goad", seen.keys(), ["east_walk"])
    _check("by its head, on its left", [amos.position.y < it.cart.pair_at().y, amos.position.x > it.cart.pair_at().x], [true, true])
    var post := Node2D.new()
    post.position = _middle(108, 100)
    _world.placed_objects["post"] = post
    _world.carts.changed("h", _horse("h", 104, 100, "east", {"post": "post"}))
    _run(3.0)
    _check("tied to the post", [it.cart._post, it.cart._rope.visible], [post.position, true])
    _world.carts.changed("h", _horse("h", 104, 100, "east", {"driver": "amos"}))
    _check("and loose again", [it.cart._post, it.cart._rope.visible], [null, false])
    _world.placed_objects.clear()
    post.free()
    _done()
