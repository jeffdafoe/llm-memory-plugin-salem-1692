extends Node
## One cart of the village as the engine has it (LLM-1578, LLM-1582; engine cart.go).
## village_carts.gd feeds it the world read's `carts` and the cart_changed frames; a
## DrawnCart draws it.
##
## A frame comes for every tile the engine moves the team, on a block of 2x2 tiles named
## by its north-west one. The cart is led along the middles of those blocks and never
## farther, so it waits when the engine waits, and goes round when the engine goes
## round. The way the driver's walk announces is not used for that: the engine can
## change it.
##
## While somebody leads it, he is drawn beside the team, on its left. The engine has
## him on the team's own tile.

## How fast each kind goes, as a share of walking pace: the engine moves oxen on every
## second step of the walkers (engine/sim/cart.go cartBuild.stepDivisor).
const PACE_OX := 0.5
const PACE_HORSE := 1.0
const FACING_WAYS := {"east": Vector2.RIGHT, "south": Vector2.DOWN, "west": Vector2.LEFT, "north": Vector2.UP}
## Farther than this from where it is bound, a new place is no step, px: it was put
## there, or a stretch was missed.
const NO_STEP := 72.0
## Its pace by how far the engine is ahead, px: a little slow at first, so that it does
## not stand at the end of every tile until the next frame comes.
const NEAR := 32.0
const FAR := 72.0
## Where the driver walks, from the middle of the team: this far to its left, when it
## goes up or down the screen and when it goes across it; and a little lower, where the
## near ox's hooves are. At a horse he walks by its head.
const BESIDE_OX := Vector2(44, 32)
const BESIDE_HORSE := Vector2(28, 30)
const LOWER := Vector2(0, 6)
const BY_THE_HEAD := 22.0
## How fast he gets to his place there: from where he took them, and round the outside
## of a turn. Px a second.
const CATCH_UP := 110.0
## Nearer than this he has his place, and beside oxen the goad is up, px.
const AT_HIS_PLACE := 24.0

var world: Node2D = null
## The engine's name for it, and what draws it: "ox", "horse" or "pack".
var id := ""
var kind := "ox"
## The cart on the map, or null.
var cart: DrawnCart = null

var _led := Vector2.ZERO            # the last place it was led to
## What the engine has done since, in order: {at}, a block it went on to; or {at, turned},
## they turned the cart there by hand to that facing.
var _steps: Array[Dictionary] = []
var _facing := ""                   # after all of those
var _driver := ""                   # the id of who leads it, "" while it stands
var _unhitched := false             # it stands without its team, for the night

## The middle of the block of a north-west tile, in the world.
static func block_middle(tile_x: int, tile_y: int) -> Vector2:
    return VillageApi.tile_to_world(tile_x, tile_y) + Vector2.ONE * float(VillageApi.tile_size) / 2.0

## The cart as the engine tells it, from the world read or a frame, or null when the
## village does not have it any more.
func apply(state) -> void:
    var driver := str(state.get("driver", "")) if state is Dictionary else ""
    if _driver != "" and driver != _driver:
        _let_go(_driver)
    _driver = driver
    if not (state is Dictionary):
        if cart != null and is_instance_valid(cart):
            cart.queue_free()
        cart = null
        _steps.clear()
        return
    var at := block_middle(int(state.get("x", 0)), int(state.get("y", 0)))
    var facing := str(state.get("facing", "south"))
    var bound: Vector2 = _led if _steps.is_empty() else _steps[-1]["at"]
    var is_new := cart == null or not is_instance_valid(cart)
    if is_new:
        kind = str(state.get("kind", "ox"))
        cart = HorseCart.new() if kind == "horse" else PackHorse.new() if kind == "pack" else OxCart.new()
        if cart is HorseCart:
            cart.set_coat_of(id)
        cart.z_index = 10                       # among the villagers and the buildings
        world.objects_node.add_child(cart)
    if is_new or bound.distance_to(at) > NO_STEP:
        _led = at
        _steps.clear()
        _put(at, facing, state.get("trail", []))
    elif bound != at:
        _steps.append({"at": at})
    elif facing != _facing:
        _steps.append({"at": at, "turned": facing})
    _facing = facing
    var goods = state.get("load", {})
    cart.set_load(goods if goods is Dictionary else {})
    _tie(str(state.get("post", "")))
    _unhitched = bool(state.get("unhitched", false))
    _hitch()

## The team is led away only when the cart is where it belongs, also here.
func _hitch() -> void:
    cart.set_hitched(not _unhitched or not _steps.is_empty())

## Tie the team to a hitching post, "" for none.
func _tie(post_id: String) -> void:
    if not (cart is HorseCart):
        return
    var post = world.placed_objects.get(post_id, null) if post_id != "" else null
    cart.tie(post.position if is_instance_valid(post) else null)

## Put the cart down. With the way it came (blocks, oldest first), it is drawn over that
## first, so that it stands as it does for those who saw it come.
func _put(at: Vector2, facing: String, trail) -> void:
    var way: Array[Vector2] = []
    if trail is Array:
        for p in trail:
            way.append(block_middle(int(p.get("x", 0)), int(p.get("y", 0))))
    way.append(at)
    cart.start(way[0], way[1] - way[0] if way.size() > 1 else FACING_WAYS.get(facing, Vector2.DOWN))
    for place in way.slice(1):
        cart.lead(place)

## Whether this villager is on the road with the cart: then walk_driver draws him.
func leads(npc_id: String) -> bool:
    return cart != null and npc_id != "" and npc_id == _driver

## He leads it no more. The frame that says where he stands comes next.
func _let_go(npc_id: String) -> void:
    var container: Node2D = world.placed_npcs.get(npc_id, null)
    if container == null or not container.has_meta("walking") or not container.get_meta("walking").has("cart"):
        return
    container.remove_meta("walking")
    world.play_npc_animation(container, str(container.get_meta("facing", "south")), "idle")

## His walk with a cart, as npc_walking announces it. It marks him as walking for
## whoever asks, and is what is drawn of him only when this client has not read the cart
## yet.
static func announce(container: Node2D, data: Dictionary, its_kind: String) -> void:
    var path: Array = []
    for p in data.get("path", []):
        path.append(block_middle(int(p.get("x", 0)), int(p.get("y", 0))))
    if path.is_empty():
        return
    container.set_meta("inside", false)
    container.visible = true
    container.set_meta("walking", {
        "start_pos": path[0],
        "path": path,
        "speed": pace_of(its_kind),
        "started_at_s": Time.get_ticks_msec() / 1000.0,
        "attempt_id": int(data.get("attempt_id", 0)),
        "doors": [],
        "cart": true,
    })

## Each frame while he leads it; world._process calls it in place of the ordinary step.
func walk_driver(container: Node2D, delta: float) -> void:
    var place := his_place()
    container.position = container.position.move_toward(place, CATCH_UP * delta)
    var by_them := container.position.distance_to(place) <= AT_HIS_PLACE
    var facing: String = cart.team_facing if by_them else world.facing_from_vec(place - container.position)
    container.set_meta("facing", facing)
    var stands := by_them and cart.is_standing()
    if kind == "ox":
        world.play_npc_animation(container, facing, "walk" if not by_them else "goad" if stands else "drive")
    else:
        world.play_npc_animation(container, facing, "idle" if stands else "walk")

## Where the driver walks: on the left of the team.
func his_place() -> Vector2:
    var way := cart.axle_at().direction_to(cart.pair_at())
    var left := Vector2(way.y, -way.x)
    if kind == "ox":
        return cart.pair_at() + left * BESIDE_OX + LOWER
    return cart.pair_at() + left * BESIDE_HORSE + way * BY_THE_HEAD + LOWER

static func pace_of(its_kind: String) -> float:
    return VillageApi.walk_speed_px_per_s() * (PACE_OX if its_kind == "ox" else PACE_HORSE)

func _process(delta: float) -> void:
    if cart == null or _steps.is_empty():
        return
    var ahead := 0.0
    var from := _led
    for step in _steps:
        ahead += from.distance_to(step["at"])
        from = step["at"]
    var far := pace_of(kind) * delta * (0.85 if ahead < NEAR else 1.0 if ahead < FAR else 1.4)
    while not _steps.is_empty():
        var to: Vector2 = _steps[0]["at"]
        var leg := minf(far, _led.distance_to(to))
        _led = _led.move_toward(to, leg)
        far -= leg
        cart.lead(_led)
        if _led != to:
            return
        var turned := str(_steps.pop_front().get("turned", ""))
        if turned != "":
            _put(_led, turned, [])
    _hitch()
