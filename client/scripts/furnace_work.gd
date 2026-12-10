extends Node
## A villager working the Bloomery's furnace on the map (LLM-1261). The shed is
## open, so whoever is inside is drawn on its door tile at the furnace mouth;
## this node, a child of their container (world.gd _sync_furnace_work), makes
## them work there in bouts instead of standing still:
##   - a bout is BOUT_MIN..BOUT_MAX seconds at one task (TASKS: hammering the
##     bloom at the anvil, or the tongs), then REST_MIN..REST_MAX standing. No
##     bellows: the room's pull pose faces the furnace with no bellows drawn
##     before him on the map, and reads as waving;
##   - the poses are side-on: east or west, turning TURN_CHANCE of the time;
##   - while the stack bursts (ChimneySmoke.burst_here at least BURST_STOP) the
##     furnace is being charged and pours smoke: he stops, walks back upwind out
##     of the haze (STAND_BACK), waits facing the furnace, and walks back in once
##     it has passed.
## Anything else that animates him (a walk, a source activity, a rest) wins:
## he is put back on his tile and starts afresh after. Looks only: the engine
## reads none of it. Only the drawn sprite moves, never the container, so his
## tile and his place in the y-sort stay the door tile's.

const BOUT_MIN := 6.0
const BOUT_MAX := 14.0
const REST_MIN := 2.0
const REST_MAX := 6.0
## The tasks, each a pose and its weight.
const TASKS := [
    {"pose": "smith", "weight": 5},     # hammering the bloom
    {"pose": "tongs", "weight": 2},     # turning the bloom
]
const TURN_CHANCE := 0.3
const BURST_STOP := 0.1
## Where he stands while a burst passes, from his tile (world px): south-west,
## upwind of the village's west-to-east wind and clear of the haze.
const STAND_BACK := Vector2(-48, 64)

## world.gd: draws the poses, walks, and says whether something else animates him.
var world: Node
## The Bloomery he works (its FurnaceStack says when it bursts).
var bloomery: Node2D

## "rest", "work", "out" (walking back from the furnace), "back" (standing
## back), "in" (walking in again).
var state := "rest"
var _left := 0.0
var _facing := "east"
var _base = null        # the sprite's place on his tile while he is away from it
var _tween: Tween = null


func _ready() -> void:
    _facing = "east" if randf() < 0.5 else "west"
    _left = randf_range(REST_MIN, REST_MAX)


func _exit_tree() -> void:
    if not is_instance_valid(world):
        return
    _home_now()
    var c := get_parent() as Node2D
    var sprite = _sprite()
    if c != null and sprite != null:
        for task in TASKS:
            if str(sprite.animation).ends_with("_" + str(task["pose"])):
                world.play_npc_animation(c, str(c.get_meta("facing", "south")), "idle")


func _process(delta: float) -> void:
    var c := get_parent() as Node2D
    if c == null or world == null or _sprite() == null:
        return
    if c.has_meta("walking") or world._work_animation(c) != "":
        _home_now()
        state = "rest"
        _left = randf_range(REST_MIN, REST_MAX)
        return
    var burst := bursting()
    if burst and state in ["rest", "work"]:
        _stand_back()
        return
    if not burst and state == "back":
        _walk_in()
        return
    if state in ["out", "back", "in"]:
        return
    _left -= delta
    if _left > 0.0:
        return
    if state == "work":
        state = "rest"
        _left = randf_range(REST_MIN, REST_MAX)
        _show(_facing, "idle")
        return
    state = "work"
    _left = randf_range(BOUT_MIN, BOUT_MAX)
    if randf() < TURN_CHANCE:
        _facing = "west" if _facing == "east" else "east"
    var task := pick_task(randf())
    _show(_facing, str(task["pose"]))


## The task for a roll r in [0, 1), by TASKS' weights.
static func pick_task(r: float) -> Dictionary:
    var total := 0.0
    for task in TASKS:
        total += float(task["weight"])
    var at := r * total
    for task in TASKS:
        at -= float(task["weight"])
        if at < 0.0:
            return task
    return TASKS[-1]


## Whether the Bloomery's stack is bursting now.
func bursting() -> bool:
    var stack = bloomery.get_node_or_null("FurnaceStack") if is_instance_valid(bloomery) else null
    return stack != null and stack.burst_here() >= BURST_STOP


func _sprite():
    var c := get_parent() as Node2D
    return world._npc_sprite(c) if c != null and world != null else null


func _show(facing: String, pose: String) -> void:
    var c := get_parent() as Node2D
    c.set_meta("facing", facing)
    world.play_npc_animation(c, facing, pose)


func _stand_back() -> void:
    var sprite: AnimatedSprite2D = _sprite()
    _base = sprite.position
    state = "out"
    _walk(sprite, _base + STAND_BACK, func() -> void:
        state = "back"
        _show("north", "idle"))


func _walk_in() -> void:
    state = "in"
    _walk(_sprite(), _base, func() -> void:
        _base = null
        state = "rest"
        _left = randf_range(REST_MIN, REST_MAX)
        _show(_facing, "idle"))


## Walk the drawn sprite to `to`, then call done. With the world off the tree
## (tests) he is there at once.
func _walk(sprite: AnimatedSprite2D, to: Vector2, done: Callable) -> void:
    if _tween != null and _tween.is_valid():
        _tween.kill()
    var way := to - sprite.position
    if not world.is_inside_tree() or way.length() < 1.0:
        sprite.position = to
        done.call()
        return
    _show(world.facing_from_vec(way), "walk")
    _tween = sprite.create_tween()
    var speed: float = get_node("/root/VillageApi").walk_speed_px_per_s()      # an autoload, read at run time
    _tween.tween_property(sprite, "position", to, way.length() / speed)
    _tween.tween_callback(done)


## Put the sprite back on his tile at once (something else takes him over).
func _home_now() -> void:
    if _tween != null and _tween.is_valid():
        _tween.kill()
    _tween = null
    var sprite = _sprite()
    if _base != null and sprite != null:
        sprite.position = _base
    _base = null
