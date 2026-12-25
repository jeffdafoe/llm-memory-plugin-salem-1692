extends SceneTree

## Headless harness for the ox cart (LLM-1578): the generated OxCartTable against its
## sheet, and OxCart: the pole's length held through turns, the corners rounded, the
## views turning without a flicker, the load, and the order of its parts on the ground.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/ox_cart_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_table_fits_the_sheet",
    "_test_the_cart_follows_straight_behind",
    "_test_a_corner_keeps_the_pole_and_is_rounded",
    "_test_a_stepped_road_is_driven_straight",
    "_test_the_load",
    "_test_standing_and_walking",
    "_test_the_order_on_the_ground",
    "_test_the_pole_stays_on_the_cart_in_a_turn",
    "_test_jumps_and_going_back",
    "_test_small_and_equal_steps",
    "_test_a_view_holds",
]
const TILE := 32.0

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t: String in TESTS:
        _current = t
        await call(t)
    for t: String in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[ox_cart_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        print("  ok    ", label)
        return
    _failures += 1
    printerr("  FAIL  %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _cart(at: Vector2, way: Vector2) -> OxCart:
    var cart := OxCart.new()
    get_root().add_child(cart)
    cart.start(at, way)
    return cart


## Lead the cart along a road in small steps; after each, call each_step.
func _drive(cart: OxCart, road: Array, each_step := Callable()) -> void:
    for i in range(1, road.size()):
        var n := ceili((road[i] as Vector2).distance_to(road[i - 1]) / 2.0)
        for k in range(1, n + 1):
            cart.lead((road[i - 1] as Vector2).lerp(road[i], float(k) / n))
            if each_step.is_valid():
                each_step.call()


func _test_table_fits_the_sheet() -> void:
    var sheet: Texture2D = load(OxCartTable.SHEET)
    var whole := Rect2(Vector2.ZERO, sheet.get_size())
    var off := []
    for part in OxCartTable.CELLS:
        for cell in OxCartTable.CELLS[part]:
            if not whole.encloses(Rect2(cell[0], cell[1], cell[2], cell[3])):
                off.append(part)
    _check("every picture lies on the sheet", off, [])
    var missing := []
    for facing: String in OxCart.FACINGS:
        for part in {"shadow": 1, "pole": 1, "back": OxCartTable.TURNS, "front": OxCartTable.TURNS, "load": OxCartTable.WOOD_LEVELS * OxCartTable.BOARD_LEVELS}:
            if not OxCartTable.CELLS.has("%s-%s" % [facing, part]):
                missing.append("%s-%s" % [facing, part])
        var loads: Array = OxCartTable.CELLS[facing + "-load"]
        _check("%s: a picture for each load" % facing, loads.size(), OxCartTable.WOOD_LEVELS * OxCartTable.BOARD_LEVELS)
        _check("%s: only the empty cart's load is no picture" % facing, loads.map(func(c): return c[2] == 0).count(true), 1)
        _check("%s: the first load is the empty one" % facing, loads[0][2], 0)
        _check("%s: the wheels' turns" % facing, [OxCartTable.CELLS[facing + "-back"].size(), OxCartTable.CELLS[facing + "-front"].size()], [OxCartTable.TURNS, OxCartTable.TURNS])
    for facing in ["south", "north", "east", "west"]:
        _check("%s: the oxen's walk" % facing, OxCartTable.CELLS["ox-%s-front-walk" % facing].size(), OxCartTable.WALK)
        _check("%s: they stand" % facing, OxCartTable.CELLS.has("ox-%s-front-still" % facing), true)
    _check("no part is missing", missing, [])
    _done()


func _test_the_cart_follows_straight_behind() -> void:
    for facing: String in OxCart.FACINGS:
        var way := Vector2.RIGHT.rotated(deg_to_rad(45.0 * OxCart.FACINGS.find(facing)))
        var cart := _cart(Vector2(1000, 1000), way)
        _check("%s: the cart faces it at the start" % facing, cart.cart_facing, facing)
        _drive(cart, [Vector2(1000, 1000), Vector2(1000, 1000) + way * 200])
        _check("%s: and on the road" % facing, cart.cart_facing, facing)
        _check("%s: the axle is the pole's length behind" % facing, cart.axle_at().distance_to(cart.pair_at() - way * OxCart.REACH) < 0.5, true)
        cart.free()
    _done()


func _test_a_corner_keeps_the_pole_and_is_rounded() -> void:
    var corner := Vector2(1000, 1000)
    var cart := _cart(Vector2(700, 1000), Vector2.RIGHT)
    var seen := {"reach": 0.0, "corner": INF, "ox": ["east"], "cart": ["east"]}
    _drive(cart, [Vector2(700, 1000), corner, Vector2(1000, 1400)], func():
        seen.reach = maxf(seen.reach, absf(cart.pair_at().distance_to(cart.axle_at()) - OxCart.REACH))
        seen.corner = minf(seen.corner, cart.pair_at().distance_to(corner))
        if seen.ox[-1] != cart.team_facing:
            seen.ox.append(cart.team_facing)
        if seen.cart[-1] != cart.cart_facing:
            seen.cart.append(cart.cart_facing))
    _check("the pole keeps its length", seen.reach < 0.01, true)
    _check("the pair cuts the corner, by less than half a tile", seen.corner > 4.0 and seen.corner < TILE / 2, true)
    _check("the oxen turn once", seen.ox, ["east", "south"])
    _check("the cart swings round over the slant", seen.cart, ["east", "southeast", "south"])
    cart.free()
    _done()


func _test_a_stepped_road_is_driven_straight() -> void:
    var road: Array = [Vector2(1000, 1000)]
    for i in 24:
        road.append(road[-1] + (Vector2(TILE, 0) if i % 2 == 0 else Vector2(0, TILE)))
    var cart := _cart(road[0], Vector2(1, 1))
    var seen := {"ox": [], "cart": [], "off": 0.0}
    _drive(cart, road, func():
        if cart.pair_at().x < 1100:
            return
        if not seen.ox.has(cart.team_facing):
            seen.ox.append(cart.team_facing)
        if not seen.cart.has(cart.cart_facing):
            seen.cart.append(cart.cart_facing)
        # The middle of the steps runs half a step beside their first corner.
        seen.off = maxf(seen.off, absf((cart.pair_at() - Vector2(1000 + TILE / 4, 1000 - TILE / 4)).dot(Vector2(1, -1).normalized()))))
    _check("the oxen keep one view all the way", seen.ox.size(), 1)
    _check("the cart is on the slant all the way", seen.cart, ["southeast"])
    _check("the pair keeps within a quarter tile of the straight line", seen.off < TILE / 4, true)
    cart.free()
    _done()


func _test_the_load() -> void:
    var cart := _cart(Vector2.ZERO, Vector2.LEFT)
    var loads: Array = OxCartTable.CELLS["west-load"]
    _check("empty at first", cart._cart.cells[2], loads[0])
    cart.set_load({"wood": 3, "boards": 2})
    _check("a full load", cart._cart.cells[2], loads[-1])
    cart.set_load({"boards": 1})
    _check("some boards", cart._cart.cells[2], loads[1])
    cart.set_load({"wood": 9, "boards": -4})
    _check("no more than there are pictures for", cart._cart.cells[2], loads[(OxCartTable.WOOD_LEVELS - 1) * OxCartTable.BOARD_LEVELS])
    cart.free()
    _done()


func _test_standing_and_walking() -> void:
    var cart := _cart(Vector2.ZERO, Vector2.RIGHT)
    _check("it stands until it is led", cart.is_standing(), true)
    _check("standing oxen", OxCartTable.CELLS["ox-east-front-still"].has(cart._near.cells[0]), true)
    var wheels := {}
    _drive(cart, [Vector2.ZERO, Vector2(60, 0)], func(): wheels[cart._cart.cells[3]] = true)
    _check("it walks when led", cart.is_standing(), false)
    _check("walking oxen", OxCartTable.CELLS["ox-east-front-walk"].has(cart._near.cells[0]), true)
    _check("the wheels go through all their turns", wheels.size(), OxCartTable.TURNS)
    cart.lead(Vector2(60, 0))
    cart._process(OxCart.STOPS_AFTER + 0.01)
    _check("and stands again when it is led no farther", cart.is_standing(), true)
    cart.free()
    _done()


## From the back of the screen to the front.
func _order(cart: OxCart) -> Array:
    var parts := [["far", cart._far], ["pole", cart._pole], ["cart", cart._cart], ["near", cart._near]].filter(func(p): return not p[1].cells.is_empty())
    parts.sort_custom(func(a, b): return a[1].position.y < b[1].position.y)
    return parts.map(func(p): return p[0])


func _test_the_order_on_the_ground() -> void:
    for one in [[Vector2.LEFT, ["far", "pole", "cart", "near"]], [Vector2.RIGHT, ["far", "pole", "cart", "near"]], [Vector2.DOWN, ["cart", "pole", "near"]],
            [Vector2.UP, ["pole", "near", "cart"]]]:
        var cart := _cart(Vector2(400, 400), one[0])
        _check("%s: back to front" % cart.cart_facing, _order(cart), one[1])
        var near: Dictionary = {"at": cart._near.position + Vector2(cart._near.cells[0][4], cart._near.cells[0][5]) - cart._near.lift}
        _check("%s: a part's place on the ground does not move its picture" % cart.cart_facing, near.at, cart.pair_at() + Vector2(cart._near.cells[0][4], cart._near.cells[0][5]))
        cart.free()
    _done()


## A pole that is only moved keeps what it drew: it must draw again when its place in
## the sorting changes, or its picture leaves the cart.
func _test_the_pole_stays_on_the_cart_in_a_turn() -> void:
    var cart := _cart(Vector2(700, 1000), Vector2.RIGHT)
    await process_frame
    var seen := {"drawn": Vector2.INF, "off": 0.0, "lifts": {}}
    # What _draw() put on the screen: the lift it was called with.
    cart._pole.draw.connect(func(): seen.drawn = cart._pole.lift)
    cart._pole.queue_redraw()
    for i in 60:
        cart.lead(Vector2(700, 1000) + Vector2(minf(i, 20) * 6, maxf(i - 20, 0) * 6))
        await process_frame
        seen.off = maxf(seen.off, (cart._pole.position - seen.drawn).distance_to(cart.axle_at()))
        if cart.cart_facing == "southeast":
            seen.lifts[seen.drawn] = true
    _check("the pole's picture stays at the axle", seen.off < 0.01, true)
    _check("while its place in the sorting moved under one picture", seen.lifts.size() > 5, true)
    cart.free()
    _done()


func _test_jumps_and_going_back() -> void:
    var cart := _cart(Vector2.ZERO, Vector2.RIGHT)
    var short := {"reach": INF}
    # Straight back over the axle, in the longest steps that are driven.
    for i in range(1, 6):
        cart.lead(Vector2(-60 * i, 0))
        short.reach = minf(short.reach, cart.pair_at().distance_to(cart.axle_at()))
    _check("going back never shortens the pole", absf(short.reach - OxCart.REACH) < 0.01, true)
    cart.free()
    for to in [Vector2(-142, 0), Vector2(-400, 0), Vector2(5000, 3000)]:
        cart = _cart(Vector2.ZERO, Vector2.RIGHT)
        cart.lead(to)
        _check("a jump to %s puts it down there" % to, cart.pair_at().is_equal_approx(to - Vector2(OxCart.ROUNDING / 2, 0)), true)
        _check("a jump to %s: facing as it did, the cart behind" % to, [cart.cart_facing, cart.axle_at().is_equal_approx(cart.pair_at() - Vector2(OxCart.REACH, 0))], ["east", true])
        cart.free()
    # In a turn, the oxen already south and the cart still nearer east: in one line after it.
    cart = _cart(Vector2.ZERO, Vector2.RIGHT)
    _drive(cart, [Vector2.ZERO, Vector2(0, 50)])
    var pole := (cart.pair_at() - cart.axle_at()).normalized()
    _check("in a turn the two face apart", [cart.team_facing, cart.cart_facing], ["south", "east"])
    cart.lead(Vector2(2000, 2000))
    _check("a jump in a turn puts both in line along the pole", [cart.team_facing, cart.cart_facing], ["east", "east"])
    _check("which keeps its direction", (cart.pair_at() - cart.axle_at()).normalized().is_equal_approx(pole), true)
    cart.free()
    _done()


func _test_small_and_equal_steps() -> void:
    var cart := _cart(Vector2.ZERO, Vector2.RIGHT)
    cart.lead(Vector2(0.4, 0))
    _check("a first step of less than a pixel is driven", [cart.is_standing(), cart.pair_at().is_equal_approx(Vector2(0.4 - OxCart.ROUNDING / 2, 0))], [false, true])
    cart._process(OxCart.STOPS_AFTER * 0.6)
    cart.lead(Vector2(0.4, 0))
    _check("the same place again is no step: still walking", cart.is_standing(), false)
    cart._process(OxCart.STOPS_AFTER * 0.6)
    cart.lead(Vector2(0.4, 0))
    _check("and it does not keep the oxen walking", cart.is_standing(), true)
    var poses := {}
    for i in 6:
        cart._process(OxCart.STILL_TIME * 1.01)
        poses[cart._near.cells] = true
    _check("standing, they chew and blink", poses.size() > 2, true)
    cart.free()
    _done()


func _test_a_view_holds() -> void:
    for one in [[8, 22.5], [4, 45.0]]:
        var line: float = one[1]
        for side in [1.0, -1.0]:
            var inside := Vector2.RIGHT.rotated(deg_to_rad(side * (line + OxCart.HOLD - 0.5)))
            var past := Vector2.RIGHT.rotated(deg_to_rad(side * (line + OxCart.HOLD + 0.5)))
            _check("%d views, side %d: east holds inside the margin" % [one[0], side], OxCart._view(inside, one[0], "east"), "east")
            _check("%d views, side %d: and turns past it" % [one[0], side], OxCart._view(past, one[0], "east") != "east", true)
            # West is where an angle goes over from 180 to -180.
            _check("%d views, side %d: west holds" % [one[0], side], OxCart._view(-inside, one[0], "west"), "west")
            _check("%d views, side %d: west turns" % [one[0], side], OxCart._view(-past, one[0], "west") != "west", true)
    _done()
