extends RefCounted
## An outhouse's door, on the map: it opens for a player going in, shuts behind
## them, and opens again to let them out. The engine has them standing where they
## stopped the whole time (engine/sim/outhouse.go); the steps in and out are drawn
## here only. world.gd starts each stay (apply_outhouse_used) and ticks this.
##
## While the door is off its latch the house is drawn in two layers, and whoever
## is in the doorway stands between them: the dark inside over the house's own
## picture, and its front, with the doorway cut out and the door, sorted at the
## sill.

## The inside, then the front at each step of the door's swing
## (tools/structure-art/outhouse.py).
const ART := preload("res://assets/structures/outhouse-door.png")
const FRAME := Vector2(80, 136)
const STEPS := 3
## Where a frame lies from the house's picture.
const AT := Vector2(-16, 0)
## World px from the house: its sill, where a player stands inside, and the
## ground before the door, where they turn to it.
const SILL := 12.0
const INSIDE := Vector2(-7, 4)
const STEP := Vector2(-7, 30)
## The door swings in SWING seconds, and is open for anyone within REACH world px
## of INSIDE.
const SWING := 0.4
const REACH := 24.0
## Seconds before the stay's end that the door opens to let them out: the swing,
## then the steps back to where they stood.
const WAY_OUT := 1.8
## Drawn further from the door than this, they do not walk in: they are hidden.
const NEAR := 96.0

enum { GOING_IN, INSIDE_IT, COMING_OUT, GOING_HOME, LET_GO }

var _world: Node2D
## Stays by outhouse id: {house, who, home (where the engine has them), stage}.
## One lasts until finish(), whatever becomes of the player.
var _stays := {}
## How far open each door is, 0 to 1, while it is not shut, by outhouse id, and
## what it is drawn with: [the inside, the front].
var _swing := {}
var _layers := {}


func _init(world: Node2D) -> void:
    _world = world


## Walk a player in. False when they are out of sight or drawn too far off.
func go_in(id: String, house: Node2D, who: Node2D) -> bool:
    for old in _stays.keys():
        if old == id or _stays[old]["who"] == who:
            finish(old)
    if who == null or not is_instance_valid(who) or not who.visible or who.position.distance_to(house.position) > NEAR:
        return false
    # They may still be on the last steps of the walk here.
    var home: Vector2 = who.get_meta("walking")["path"][-1] if who.has_meta("walking") else who.position
    _stays[id] = {"house": house, "who": who, "home": home, "stage": GOING_IN}
    _walk(who, _by_the_step(house, home) + [house.position + INSIDE])
    return true


## Whether the stay at an outhouse is this player's: the next one can go in just
## as the last one's time is up.
func is_in(id: String, who: Node2D) -> bool:
    return _stays.has(id) and _stays[id]["who"] == who


## Open the door for whoever is inside.
func let_out(id: String) -> void:
    var stay: Dictionary = _stays[id]
    if not _holds(stay):
        return
    var who: Node2D = stay["who"]
    who.remove_meta("walking")
    who.position = stay["house"].position + INSIDE
    stay["stage"] = COMING_OUT
    _idle(who)
    who.visible = true


## End a stay: a player still in it is put back where the engine has them.
func finish(id: String) -> void:
    var stay: Dictionary = _stays.get(id, {})
    _stays.erase(id)
    if stay.is_empty() or not is_instance_valid(stay["who"]) or not _holds(stay):
        return
    var who: Node2D = stay["who"]
    who.remove_meta("walking")
    who.position = stay["home"]
    _idle(who)
    who.visible = _world._compute_npc_visible(bool(who.get_meta("inside", false)), str(who.get_meta("inside_structure_id", "")))


## Whether a player in an outhouse is out of sight: not on the way in or out.
func hides(who: Node2D) -> bool:
    for id in _stays:
        if _stays[id]["who"] == who:
            return _stays[id]["stage"] == INSIDE_IT and not _swing.has(id)
    return true


## Whether the player is still where this put them: on its walk, or standing in
## the outhouse. Once the engine has moved them they are its own again.
func _holds(stay: Dictionary) -> bool:
    var who: Node2D = stay["who"]
    if stay["stage"] == LET_GO:
        return false
    if who.has_meta("walking"):
        return who.get_meta("walking").has("outhouse")
    if stay["stage"] == GOING_HOME:
        return false
    if not is_instance_valid(stay["house"]):
        return true
    return who.position.distance_to(stay["house"].position + INSIDE) < 1.0


func _idle(who: Node2D) -> void:
    who.set_meta("facing", "south")
    _world.play_npc_animation(who, "south", "idle")


## Someone who stands to one side goes round by the ground before the door.
func _by_the_step(house: Node2D, home: Vector2) -> Array:
    var step := house.position + STEP
    return [step] if absf(home.x - step.x) > 12.0 else []


func _walk(who: Node2D, path: Array) -> void:
    var now: float = _world._walk_clock_override_s
    who.set_meta("walking", {
        "start_pos": who.position,
        "path": path,
        "speed": VillageApi.walk_speed_px_per_s() * _world.npc_walk_speed_factor(who),
        "started_at_s": now if now >= 0.0 else Time.get_ticks_msec() / 1000.0,
        "attempt_id": 0,
        "finish_idle": true,
        "outhouse": true,
    })
    var facing: String = _world.facing_from_vec(path[0] - who.position)
    who.set_meta("facing", facing)
    _world.play_npc_animation(who, facing, "walk")


func tick(delta: float) -> void:
    var wanted := {}
    for id in _stays.keys():
        var stay: Dictionary = _stays[id]
        if not is_instance_valid(stay["who"]) or not is_instance_valid(stay["house"]):
            finish(id)
        elif _open_for(id, stay):
            wanted[id] = true
    for id in wanted:
        if not _swing.has(id):
            _swing[id] = 0.0
    for id in _swing.keys():
        _swing[id] = move_toward(_swing[id], 1.0 if wanted.has(id) else 0.0, delta / SWING)
        # The house can go (the editor) while its door is open.
        var house = _world.placed_objects.get(id)
        if not is_instance_valid(house) or (_swing[id] <= 0.0 and not wanted.has(id)):
            _swing.erase(id)
            _undraw(id)
        else:
            _draw(id, house)
    for id in _stays:
        if _stays[id]["stage"] == INSIDE_IT and not _swing.has(id):
            _stays[id]["who"].visible = false


## Move a stay on to its next stage when it is due, and say whether the door
## should be open for it.
func _open_for(id: String, stay: Dictionary) -> bool:
    var who: Node2D = stay["who"]
    var house: Node2D = stay["house"]
    if stay["stage"] != GOING_HOME and stay["stage"] != LET_GO and not _holds(stay):
        stay["stage"] = LET_GO
        who.visible = _world._compute_npc_visible(bool(who.get_meta("inside", false)), str(who.get_meta("inside_structure_id", "")))
    match stay["stage"]:
        GOING_IN:
            if who.has_meta("walking"):
                return true
            stay["stage"] = INSIDE_IT
            _idle(who)
        COMING_OUT:
            if _swing.get(id, 0.0) >= 1.0:
                stay["stage"] = GOING_HOME
                _walk(who, _by_the_step(house, stay["home"]) + [stay["home"]])
            return true
        GOING_HOME:
            return _holds(stay) and who.position.distance_to(house.position + INSIDE) <= REACH
    return false


## Draw a house's door as far open as it is.
func _draw(id: String, house: Node2D) -> void:
    # A house placed anew under the same id took the old one's inside with it.
    if _layers.has(id) and not is_instance_valid(_layers[id][0]):
        _undraw(id)
    if not _layers.has(id):
        var pictures := house.get_children().filter(func(c): return c is Sprite2D)
        if pictures.is_empty():
            return
        var at: Vector2 = pictures[0].position + AT
        var inside := _layer(at)
        inside.region_rect = Rect2(Vector2.ZERO, FRAME)
        house.add_child(inside)
        var front := Node2D.new()
        front.z_index = house.z_index
        front.position = house.position + Vector2(0, SILL)
        front.add_child(_layer(at - Vector2(0, SILL)))
        house.get_parent().add_child(front)
        _layers[id] = [inside, front]
    var step := mini(int(_swing[id] * STEPS), STEPS - 1)
    _layers[id][1].get_child(0).region_rect = Rect2(Vector2((1 + step) * FRAME.x, 0), FRAME)


func _undraw(id: String) -> void:
    for layer in _layers.get(id, []):
        if is_instance_valid(layer):
            layer.queue_free()
    _layers.erase(id)


func _layer(at: Vector2) -> Sprite2D:
    var art := Sprite2D.new()
    art.texture = ART
    art.centered = false
    art.region_enabled = true
    art.position = at
    return art
