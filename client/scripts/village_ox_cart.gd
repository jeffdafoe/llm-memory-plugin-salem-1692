extends Node
## The village's ox cart as the engine has it (LLM-1578; engine ox_cart.go). There is
## one or none. world.gd feeds it the world read's `ox_cart`, the ox_cart_changed
## frames, and the walk of whoever leads it (a walk of kind "ox_cart"); OxCart draws
## the oxen and the cart.
##
## The engine moves the team a tile at a time, on a block of 2x2 tiles named by its
## north-west one, and tells only the way. This walks that way at the engine's pace on
## the middles of the blocks, leads the cart along it, and puts the driver beside the
## oxen, on their left. When he has arrived the cart rolls on to its last block by
## itself, and he is an ordinary villager again.

const FACING_WAYS := {"east": Vector2.RIGHT, "south": Vector2.DOWN, "west": Vector2.LEFT, "north": Vector2.UP}
const DRIVE_KIND := "ox_cart"
## Where the driver walks, from the middle of the pair: this far to their left, when
## they go up or down the screen and when they go across it; and a little lower, where
## the near ox's hooves are.
const BESIDE := Vector2(44, 32)
const LOWER := Vector2(0, 6)
## How fast he gets to his place there: from where he took them, and round the outside
## of a turn. Px a second.
const CATCH_UP := 110.0
## Nearer than this he has his place, and the goad is up, px.
const AT_HIS_PLACE := 24.0

var world: Node2D = null
## The cart on the map, or null.
var cart: OxCart = null

var _led := Vector2.INF             # the last place it was led to
var _goal := Vector2.INF            # where the standing cart belongs
var _driver: Node2D = null          # who leads it, while he is on his way

## The middle of the block of a north-west tile, in the world.
static func block_middle(tile_x: int, tile_y: int) -> Vector2:
    return VillageApi.tile_to_world(tile_x, tile_y) + Vector2.ONE * float(VillageApi.tile_size) / 2.0

## The cart as the engine tells it: the world read's ox_cart, or null for none.
func apply(state) -> void:
    if not (state is Dictionary):
        _clear()
        return
    var at := block_middle(int(state.get("x", 0)), int(state.get("y", 0)))
    var way: Vector2 = FACING_WAYS.get(str(state.get("facing", "south")), Vector2.DOWN)
    if cart == null or not is_instance_valid(cart):
        cart = OxCart.new()
        cart.z_index = 10                       # among the villagers and the buildings
        world.objects_node.add_child(cart)
        _put(at, way)
    cart.set_load(int(state.get("wood", 0)), int(state.get("boards", 0)))
    if str(state.get("driver", "")) != "":
        _goal = Vector2.INF                     # his walk leads it
        return
    _goal = at
    if _led.distance_to(at) > OxCart.ROUNDING * 2.0:
        _put(at, way)                           # put somewhere else, or a stretch was missed

func _clear() -> void:
    if cart != null and is_instance_valid(cart):
        cart.queue_free()
    cart = null
    _led = Vector2.INF
    _goal = Vector2.INF

func _put(at: Vector2, way: Vector2) -> void:
    _led = at
    cart.start(at, way)

## A walk with the oxen (npc_walking of kind "ox_cart", or the rest of one when this
## client loads).
func take(container: Node2D, data: Dictionary) -> void:
    var path: Array = []
    for p in data.get("path", []):
        path.append(block_middle(int(p.get("x", 0)), int(p.get("y", 0))))
    if path.is_empty():
        return
    var start: Vector2 = path[0]
    if _led != Vector2.INF and _led.distance_to(start) <= OxCart.ROUNDING:
        # From where the cart is drawn, which is a little behind the engine's or ahead
        # of it. Not back to the way's first block when that is passed already.
        start = _led
        if path.size() > 1 and start.distance_to(path[1]) <= path[0].distance_to(path[1]):
            path.pop_front()
    _driver = container
    _goal = Vector2.INF
    container.set_meta("inside", false)
    container.visible = true
    container.set_meta("walking", {
        "start_pos": start,
        "path": path,
        "speed": VillageApi.walk_speed_px_per_s() * world.OX_CART_PACE,
        "started_at_s": _now(),
        "attempt_id": int(data.get("attempt_id", 0)),
        "doors": [],
        "ox_cart": true,
    })
    if cart != null and _led.distance_to(start) > OxCart.ROUNDING:
        _put(start, path[1] - start if path.size() > 1 else Vector2.DOWN)

## Each frame while somebody is on a walk with the oxen; world._process calls it in
## place of the ordinary step.
func walk_driver(container: Node2D, delta: float) -> void:
    var walk: Dictionary = container.get_meta("walking")
    var left: float = (_now() - float(walk["started_at_s"])) * float(walk["speed"])
    var at: Vector2 = walk["start_pos"]
    var there := true
    for to: Vector2 in walk["path"]:
        var leg := at.distance_to(to)
        if left < leg:
            at = at.move_toward(to, left)
            there = false
            break
        left -= leg
        at = to
    if cart == null:
        container.position = at                 # its frame is still to come
        return
    if at != _led:
        _led = at
        cart.lead(at)
    var place := his_place()
    container.position = container.position.move_toward(place, CATCH_UP * delta)
    var by_them := container.position.distance_to(place) <= AT_HIS_PLACE
    var facing: String = cart.ox_facing if by_them else world.facing_from_vec(place - container.position)
    container.set_meta("facing", facing)
    if there and bool(walk.get("finish_idle", false)):
        container.remove_meta("walking")        # the arrival was before this client came
        world.play_npc_animation(container, facing, "idle")
        return
    world.play_npc_animation(container, facing, "goad" if there and by_them else "drive" if by_them else "walk")

## Where the driver walks: on the left of the pair.
func his_place() -> Vector2:
    var way := cart.axle_at().direction_to(cart.pair_at())
    return cart.pair_at() + Vector2(way.y, -way.x) * BESIDE + LOWER

func _process(delta: float) -> void:
    if _driver != null and (not is_instance_valid(_driver) or not is_driving(_driver)):
        _driver = null
    if cart == null or _driver != null or _goal == Vector2.INF or _led == _goal:
        return
    _led = _led.move_toward(_goal, VillageApi.walk_speed_px_per_s() * world.OX_CART_PACE * delta)
    cart.lead(_led)

static func is_driving(container: Node2D) -> bool:
    var walk = container.get_meta("walking") if container.has_meta("walking") else null
    return walk is Dictionary and walk.has("ox_cart")

func _now() -> float:
    return world._walk_clock_override_s if world._walk_clock_override_s >= 0.0 else Time.get_ticks_msec() / 1000.0
