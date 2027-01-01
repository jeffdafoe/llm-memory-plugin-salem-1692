extends RefCounted
## The watch hut by the corn (LLM-1623): a player climbs its ladder to keep watch, climbs down
## again, or falls out. The engine has them at the foot of the ladder the whole time
## (engine/sim/watch_hut.go); the way up and down is drawn here only, as with an outhouse
## (outhouse_door.gd). world.gd ticks this and hands it what the engine says.
##
## Somebody up there is drawn over the hut's own picture, and the hut's front over them: the
## roof, the near posts and the rail. That front lies in the same sheet, FRONT_ON frames on.

## The player has reached the platform, or the engine says that they are no longer up there.
signal climbed(who_id: String)
signal left(who_id: String, fell: bool)

## These three are the sheet's (tools/structure-art/watch_hut.py --check). From the anchor:
## the feet of somebody up there, and the foot of the ladder.
const FRAME := Vector2(184, 220)
const UP := Vector2(5, -68)
const LADDER := Vector2(21, 8)
const FRONT_ON := 2

## On the ladder a player goes this much of their walking speed.
const CLIMB := 0.45
## Drawn further from the hut than this, they are put up there at once.
const NEAR := 160.0
## Where somebody lands who falls out, how long that takes, and how long they lie there.
const LANDS := Vector2(-16, 30)
const FALL_FOR := 0.6
const LIES_FOR := 1.6
const TURNS := 3      # quarter turns in the air: they land on their side

enum { TO_LADDER, CLIMBING, IS_UP, CLIMBING_DOWN, GOING_HOME, FALLING, LYING }

var _world: Node2D
## By hut id: {who_id, who (the node that is held, or null), home (where the engine has them),
## stage, since}.
var _stays := {}
var _fronts := {}


func _init(world: Node2D) -> void:
    _world = world


## Who is up in a hut, or on the way up: "" when nobody is.
func holder(id: String) -> String:
    var stay: Dictionary = _stays.get(id, {})
    return stay["who_id"] if not stay.is_empty() and stay["stage"] in [TO_LADDER, CLIMBING, IS_UP] else ""


## The hut that a player is up in, or on the way up to, or "".
func hut_of(who_id: String) -> String:
    for id: String in _stays:
        if who_id != "" and holder(id) == who_id:
            return id
    return ""


## Whether a player is on the ladder or on the ground before it: a press does nothing then.
func is_busy(who_id: String) -> bool:
    for stay: Dictionary in _stays.values():
        if stay["who_id"] == who_id and stay["stage"] != IS_UP:
            return true
    return false


## What the object list says: who_id is up in this hut, or "" for nobody.
func meet(id: String, who_id: String) -> void:
    _let_go(id)
    if who_id != "":
        _stays[id] = {"who_id": who_id, "who": null, "home": Vector2.ZERO, "stage": IS_UP, "since": _now()}


## What the engine has just said (watch_hut_changed). move: up, down or fell.
func apply(id: String, who_id: String, move: String) -> void:
    var hut: Node2D = _world.placed_objects.get(id)
    var who: Node2D = _world.placed_npcs.get(who_id)
    if move == "up":
        _let_go(id)
        if hut != null:
            _climb(id, hut, who_id, who)
        return
    var stay: Dictionary = _stays.get(id, {})
    if not stay.is_empty() and stay["who_id"] == who_id:
        _come_down(id, stay, hut, move)
    left.emit(who_id, move == "fell")


func _come_down(id: String, stay: Dictionary, hut: Node2D, move: String) -> void:
    var who = stay["who"]
    if hut == null or not _holds(stay, hut):
        _let_go(id)
        return
    if move == "fell":
        who.remove_meta("walking")
        stay["from"] = who.position
        _stage(stay, FALLING)
    elif stay["stage"] == TO_LADDER:
        _walk(who, [stay["home"]])
        _stage(stay, GOING_HOME)
    else:
        who.remove_meta("walking")
        stay["from"] = who.position
        _stage(stay, CLIMBING_DOWN)


func _climb(id: String, hut: Node2D, who_id: String, who: Node2D) -> void:
    if who == null or not who.visible or who.position.distance_to(hut.position) > NEAR:
        meet(id, who_id)
        climbed.emit(who_id)
        return
    # They may still be on the last steps of the walk here.
    var home: Vector2 = who.get_meta("walking")["path"][-1] if who.has_meta("walking") else who.position
    _stays[id] = {"who_id": who_id, "who": who, "home": home, "stage": TO_LADDER, "since": _now()}
    _walk(who, [hut.position + LADDER])


func _stage(stay: Dictionary, stage: int) -> void:
    stay["stage"] = stage
    stay["since"] = _now()


func _now() -> float:
    var now: float = _world._walk_clock_override_s
    return now if now >= 0.0 else Time.get_ticks_msec() / 1000.0


## Whether the player is still where this put them. Once the engine has moved them they are
## its own again.
func _holds(stay: Dictionary, hut: Node2D) -> bool:
    var who = stay["who"]
    if not is_instance_valid(who):
        return false
    if who.has_meta("walking"):
        return who.get_meta("walking").has("watch_hut")
    return stay["stage"] != IS_UP or who.position.distance_to(hut.position + UP) < 1.0


## The player is the engine's again, where it has them.
func _let_go(id: String) -> void:
    var stay: Dictionary = _stays.get(id, {})
    _stays.erase(id)
    _undraw(id)
    if stay.is_empty() or not is_instance_valid(stay["who"]):
        return
    var who: Node2D = stay["who"]
    who.rotation = 0.0
    who.z_index = _world.OBJECT_Z
    var hut = _world.placed_objects.get(id)
    if is_instance_valid(hut) and not _holds(stay, hut):
        return
    who.remove_meta("walking")
    who.position = stay["home"]
    _idle(who)


func _idle(who: Node2D) -> void:
    who.set_meta("facing", "south")
    _world.play_npc_animation(who, "south", "idle")


func _walk(who: Node2D, path: Array) -> void:
    who.set_meta("walking", {
        "start_pos": who.position,
        "path": path,
        "speed": _speed(who),
        "started_at_s": _now(),
        "attempt_id": 0,
        "finish_idle": true,
        "watch_hut": true,
    })
    var facing: String = _world.facing_from_vec(path[0] - who.position)
    who.set_meta("facing", facing)
    _world.play_npc_animation(who, facing, "walk")


func _speed(who: Node2D) -> float:
    return VillageApi.walk_speed_px_per_s() * _world.npc_walk_speed_factor(who)


## On the ladder, `into` seconds after the first rung. They look at it on the way down too, so
## this is not a walk, which turns somebody to where they go. Says whether they are there.
func _rungs(stay: Dictionary, to: Vector2, into: float) -> bool:
    var who: Node2D = stay["who"]
    var t := minf(into * _speed(who) * CLIMB / maxf(stay["from"].distance_to(to), 1.0), 1.0)
    who.position = stay["from"].lerp(to, t)
    who.set_meta("facing", "north")
    _world.play_npc_animation(who, "north", "walk")
    return t >= 1.0


func tick() -> void:
    for id: String in _stays.keys():
        var stay: Dictionary = _stays[id]
        var hut = _world.placed_objects.get(id)
        if not is_instance_valid(hut):
            _let_go(id)
            continue
        _take_hold(stay, hut)
        if stay["who"] == null:
            continue     # not drawn yet
        if stay["stage"] == IS_UP and not _holds(stay, hut):
            _wait(id, stay, hut)
            continue
        if not _holds(stay, hut):
            _let_go(id)
            continue
        _go_on(id, stay, hut)
        if _stays.has(id):
            stay["who"].z_index = _world.OBJECT_Z + 1
            _draw(id, hut)


## The engine has moved somebody who is up there. Whether they still are is for the engine to
## say (it does within seconds), so until then they are drawn where it has them, and up there
## again when that is at the hut.
func _wait(id: String, stay: Dictionary, hut: Node2D) -> void:
    var who: Node2D = stay["who"]
    who.z_index = _world.OBJECT_Z
    _undraw(id)
    if not who.has_meta("walking") and who.position.distance_to(hut.position) <= NEAR:
        stay["home"] = who.position
        _put_up(stay, hut)


## Somebody who was up there already when the village was drawn, or whose picture was made anew.
func _take_hold(stay: Dictionary, hut: Node2D) -> void:
    if is_instance_valid(stay["who"]) or stay["stage"] != IS_UP:
        return
    stay["who"] = _world.placed_npcs.get(stay["who_id"])
    if stay["who"] != null:
        stay["home"] = stay["who"].position
        _put_up(stay, hut)


func _put_up(stay: Dictionary, hut: Node2D) -> void:
    stay["who"].remove_meta("walking")
    stay["who"].position = hut.position + UP
    _idle(stay["who"])
    _stage(stay, IS_UP)


func _go_on(id: String, stay: Dictionary, hut: Node2D) -> void:
    var who: Node2D = stay["who"]
    var into: float = _now() - stay["since"]
    match stay["stage"]:
        TO_LADDER when not who.has_meta("walking"):
            stay["from"] = who.position
            _stage(stay, CLIMBING)
        CLIMBING when _rungs(stay, hut.position + UP, into):
            _put_up(stay, hut)
            climbed.emit(stay["who_id"])
        CLIMBING_DOWN when _rungs(stay, hut.position + LADDER, into):
            _walk(who, [stay["home"]])
            _stage(stay, GOING_HOME)
        GOING_HOME when not who.has_meta("walking"):
            _let_go(id)
        FALLING:
            var t := minf(into / FALL_FOR, 1.0)
            var to: Vector2 = hut.position + LANDS
            # Out over the rail first, and faster and faster down.
            who.position = Vector2(lerpf(stay["from"].x, to.x, t), lerpf(stay["from"].y, to.y, t * t) - 18.0 * sin(t * PI))
            # By quarters: a picture of pixels turned by less is a smear.
            who.rotation = -PI / 2.0 * mini(int(t * (TURNS + 1)), TURNS)
            if t >= 1.0:
                who.rotation = -PI / 2.0
                _world.play_sound_at("section_drop", who.global_position)
                _world.puff_of_dust(who)
                _stage(stay, LYING)
        LYING when into >= LIES_FOR:
            who.rotation = 0.0
            _walk(who, [stay["home"]])
            _stage(stay, GOING_HOME)


## The hut's front, over whoever is on the ladder or up there. It is the hut's own picture,
## some frames on, so its snow and its lantern are the hut's too.
func _draw(id: String, hut: Node2D) -> void:
    var own: Sprite2D = null
    for child in hut.get_children():
        if child is Sprite2D:
            own = child
            break
    if own == null or not own.texture is AtlasTexture:
        return
    var front = _fronts.get(id)
    if not is_instance_valid(front):
        front = Sprite2D.new()
        front.texture = AtlasTexture.new()
        front.z_index = _world.OBJECT_Z + 2
        front.z_as_relative = false
        front.set_meta("front", true)
        hut.add_child(front)
        _fronts[id] = front
    front.texture.atlas = own.texture.atlas
    front.texture.region = Rect2(own.texture.region.position + Vector2(FRONT_ON * FRAME.x, 0), FRAME)
    for what in ["centered", "offset", "position", "scale", "texture_filter", "modulate", "material"]:
        front.set(what, own.get(what))
    if own.material is ShaderMaterial:
        for what in ["region_top", "lit_shift", "lit_level"]:
            front.set_instance_shader_parameter(what, own.get_instance_shader_parameter(what))


func _undraw(id: String) -> void:
    if is_instance_valid(_fronts.get(id)):
        _fronts[id].queue_free()
    _fronts.erase(id)
