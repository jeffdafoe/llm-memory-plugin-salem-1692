extends Node
## A villager working the Bloomery's furnace on the map (LLM-1261). The shed is
## open, so whoever is inside is drawn on its door tile at the furnace mouth;
## this node, a child of their container (world.gd _sync_furnace_work), makes
## them work there in bouts instead of standing still:
##   - a bout is BOUT_MIN..BOUT_MAX seconds at one task (TASKS: hammering the
##     bloom at the anvil, or the tongs in the furnace mouth), then
##     REST_MIN..REST_MAX standing. No bellows: the room's pull pose faces the
##     furnace with no bellows drawn before him on the map, and reads as waving;
##   - the anvil and the mouth are painted in the shed's sheet, so each task has
##     its place there (LLM-1477): he walks to where its tool lands on it. The
##     poses are side-on and both places are worked facing east;
##   - each hammer blow throws sparks off the anvil (forge_sparks.gd);
##   - the fire blazes up while the tongs are in it, higher as he pushes them
##     deeper (furnace_flare.gd);
##   - while the stack bursts (ChimneySmoke.burst_here at least BURST_STOP) the
##     furnace is being charged and pours smoke: he stops, walks back upwind out
##     of the haze (STAND_BACK), waits facing the furnace, and walks back to his
##     work once it has passed.
## Anything else that animates him (a walk, a source activity, a rest) wins:
## he is eased back onto his tile and starts afresh after. Looks only: the engine
## reads none of it. Only the drawn sprite moves, never the container, so his
## tile and his place in the y-sort stay the door tile's.

const BOUT_MIN := 6.0
const BOUT_MAX := 14.0
const REST_MIN := 2.0
const REST_MAX := 6.0
## The tasks, each a pose and its weight; "at", the place it works, world px from
## the Bloomery's anchor (tools/structure-art/bloomery.py paints both); and
## "tool", where the pose's tool lands, cell px from the feet, facing east.
const TASKS := [
    # Hammering the bloom: the blow (interior_panel.gd SMITH_JAW) on the
    # anvil's face.
    {"pose": "smith", "weight": 5, "at": Vector2(-11, 17), "tool": Vector2(23, -23)},
    # Turning the bloom: the tongs' jaw (SalemRig.POINTS east_tongs) in the
    # coals.
    {"pose": "tongs", "weight": 2, "at": Vector2(-27, -1), "tool": Vector2(39, -42)},
]
const FACING := "east"
## The smith pose's frame where the blow lands (interior_panel.gd
## SMITH_STRIKE_FRAME).
const STRIKE_FRAME := 2
const ForgeSparks = preload("res://scripts/forge_sparks.gd")
## How high the fire blazes with the tongs in it, and on the frame of the pose
## that pushes them deeper (salem_rig.gd east_tongs).
const BLAZE := 0.8
const BLAZE_PUSH := 1.0
const PUSH_FRAME := 1
const FurnaceFlare = preload("res://scripts/furnace_flare.gd")
const BURST_STOP := 0.1
## Where he stands while a burst passes, from his tile (world px): south-west,
## upwind of the village's west-to-east wind and clear of the haze.
const STAND_BACK := Vector2(-48, 64)

## world.gd: draws the poses, walks, and says whether something else animates him.
var world: Node
## The Bloomery he works (its FurnaceStack says when it bursts).
var bloomery: Node2D

## "rest", "to" (walking to his work), "work", "out" (walking back from the
## furnace), "back" (standing back).
var state := "rest"
var _left := 0.0
## Whether this node has the sprite off his tile. The sprite's place on the tile
## is then its "work_base" and the walk its "work_tween", as for every other step
## to work (world.gd _step_work_sprite), so either can take over from the other.
var _away := false
var _moved = null       # the sprite this node moved (he may be drawn anew)
var _tween: Tween = null
var _task: Dictionary = TASKS[0]
var _frame := -1        # the hammering pose's frame last seen


func _ready() -> void:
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
    if not is_instance_valid(bloomery) or (_away and _moved != _sprite()):
        # The Bloomery is gone, or he was drawn anew in the middle of it: the
        # walk or the bout went with the old one.
        if _away:
            _home_now()
            state = "rest"
            _left = randf_range(REST_MIN, REST_MAX)
            _show(FACING, "idle")
        return
    var burst := bursting()
    if burst and state in ["rest", "to", "work"]:
        _stand_back()
        return
    if not burst and state == "back":
        _start_bout(pick_task(randf()))
        return
    if state in ["out", "back", "to"]:
        return
    if state == "work":
        _work_shows(_sprite().frame)
    _left -= delta
    if _left > 0.0:
        return
    if state == "work":
        state = "rest"
        _left = randf_range(REST_MIN, REST_MAX)
        _show(FACING, "idle")
        return
    _start_bout(pick_task(randf()))


## Walk to the task's place, then work at it for a bout.
func _start_bout(task: Dictionary) -> void:
    state = "to"
    _task = task
    _frame = -1
    _walk(place(task), func() -> void:
        state = "work"
        _left = randf_range(BOUT_MIN, BOUT_MAX)
        _show(FACING, str(task["pose"])))


## What the work itself shows on this frame of the pose: the fire up round the
## tongs, or sparks as the hammer lands.
func _work_shows(frame: int) -> void:
    if _task["pose"] == "tongs":
        FurnaceFlare.of(bloomery).stoke(BLAZE_PUSH if frame == PUSH_FRAME else BLAZE)
    elif frame != _frame and frame == STRIKE_FRAME:
        var c := get_parent() as Node2D
        var sparks := ForgeSparks.new()
        sparks.name = "ForgeSparks"
        sparks.position = bloomery.position + (_task["at"] as Vector2) - c.position
        c.add_child(sparks)
    _frame = frame


## Where he stands for a task, from his tile (world px): the pose's tool on the
## thing it works. Read from where the Bloomery stands, which is not on the tile
## grid.
func place(task: Dictionary) -> Vector2:
    var c := get_parent() as Node2D
    var tool: Vector2 = task["tool"] * absf(_sprite().scale.x)
    return bloomery.position + (task["at"] as Vector2) - tool - c.position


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
    state = "out"
    _walk(STAND_BACK, func() -> void:
        state = "back"
        _show("north", "idle"))


## Walk the drawn sprite to `step` from his tile, then call done. With the world
## off the tree (tests) he is there at once.
func _walk(step: Vector2, done: Callable) -> void:
    var sprite: AnimatedSprite2D = _sprite()
    _stop_tween(sprite)
    if not sprite.has_meta("work_base"):
        sprite.set_meta("work_base", sprite.position)
    _away = true
    _moved = sprite
    var to: Vector2 = sprite.get_meta("work_base") + step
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
    sprite.set_meta("work_tween", _tween)


## Give the sprite up (something else takes him over): ease it back onto his
## tile, unless world.gd has already stepped it to other work.
func _home_now() -> void:
    if not _away:
        return
    _away = false
    var sprite = _sprite()
    var ours: bool = sprite != null and (not sprite.has_meta("work_tween") or sprite.get_meta("work_tween") == _tween)
    if _tween != null and _tween.is_valid():
        _tween.kill()
    _tween = null
    if not ours or not sprite.has_meta("work_base"):
        return
    if world.is_inside_tree() and sprite.is_inside_tree():
        world._step_work_sprite(sprite, Vector2.ZERO)
        return
    sprite.position = sprite.get_meta("work_base")
    sprite.remove_meta("work_base")


## Stop whatever is moving the sprite: this node's walk, or a step back onto the
## tile from other work.
func _stop_tween(sprite: AnimatedSprite2D) -> void:
    if sprite.has_meta("work_tween"):
        var old = sprite.get_meta("work_tween")
        if old is Tween and old.is_valid():
            old.kill()
        sprite.remove_meta("work_tween")
    _tween = null
