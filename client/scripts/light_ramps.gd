extends RefCounted
## How bright each placed light is now (LLM-1350): a building's windows come up
## with the dusk and go down with the dawn, each kind of building in its own
## time and every house in a time of its own, new each day. Looks only: nothing
## in the engine reads it.
##
## The engine's `lit` state says whether a building MAY be lit (at night; a
## workplace only while anybody awake is in it, LLM-1349). This says how far:
## a level, 0 the dark picture to 1 the lit one, which is
##  - the strength of its window light (window_light.gd, or a round one),
##  - how far its picture, its door and its water wheel are gone over to their
##    lit look (paint(), snow_cover.gdshader), and
##  - its open door's light (building_doors.gd).
##
## The ramps run on the sky's clock (world.evening_minutes(),
## world.dawn_minutes()), not the wall clock, so an operator's forced phase shows
## them too, at the sky's pace. Whatever else changes a level (somebody comes in
## or goes to bed, the lamplighter lights a lamp) takes CHANGE_SECONDS, or less
## while a forced sky runs: a level can always move as fast as the quickest ramp.
##
## At dawn the engine puts every building in its day state at once, so from then
## on the client says which are still lit: a house is, as it was all night, and a
## workplace is while anybody awake is in it, the engine's own rule
## (night_light.go). A load in the middle of the dawn therefore lands where
## everyone else is.
##
## This is the only writer of a placed light's energy, flicker included. A light
## with no dark picture to ramp from (a camp fire) burns at level 1.

## Minutes after dusk (7:00 PM) and dawn (7:00 AM).
## Inns light up first, to draw people in (Jeff): all the way by 7:45.
const INN_DUSK := Vector2(15.0, 45.0)
const INN_DAWN := Vector2(10.0, 40.0)
## Other workplaces and the Meeting House: as the stalls' lanterns
## (night_shade.gd night_factor).
const WORK_DUSK := Vector2(30.0, 60.0)
const WORK_DAWN := Vector2(0.0, 30.0)
## Houses: the earliest and latest start, and the shortest and longest ramp.
const HOUSE_DUSK_START := Vector2(30.0, 70.0)
const HOUSE_DUSK_TAKES := Vector2(5.0, 20.0)
const HOUSE_DAWN_START := Vector2(0.0, 25.0)
const HOUSE_DAWN_TAKES := Vector2(5.0, 15.0)
## The shortest of all these ramps, in minutes.
const QUICKEST_RAMP := 5.0
## How long a light that changes in the middle of the night takes.
const CHANGE_SECONDS := 4.0

const LitShader = preload("res://scripts/snow_cover.gdshader")

enum {LAMP, INN, WORK, HOUSE}

var _world: Node2D
## Each lit thing, by its node's instance id: {node, dark, lit (its two states, {}
## for a light that does not ramp), level, seed, lights: [{light, energy,
## flicker, period}], picture, shift}.
var _held := {}
## The phase at the last tick, and how far into it the sky was, in minutes.
var _phase := ""
var _minutes := 0.0
## The next tick puts every level where it should be, with no fade.
var _settle := false
## For a sprite gone part way to its lit look with no snow on it: the snow's own
## shader, at no depth.
var material := ShaderMaterial.new()


func _init(world: Node2D) -> void:
    _world = world
    material.shader = LitShader


## The dark and lit states of an asset that has both, the two the engine switches
## between at dusk and dawn, for a node in one of them. {} for any other: it keeps
## its own picture and light.
static func pair_of(asset_id: String, state: String) -> Dictionary:
    var dark = Catalog.get_state_for_tag(asset_id, "day-active")
    var lit = Catalog.get_state_for_tag(asset_id, "night-active")
    if dark == null or lit == null or not state in [str(dark.get("state", "")), str(lit.get("state", ""))]:
        return {}
    return {"dark": dark, "lit": lit}


## A placed node was drawn, in one of `pair` (pair_of()) and with these lights
## ({light, energy, flicker, period}): take them over. One already held keeps its level, so a redraw in its other
## state fades from where it was; a new one starts where it should be.
func hold(node: Node2D, pair: Dictionary, lights: Array) -> void:
    var id := node.get_instance_id()
    if pair.is_empty() and lights.is_empty():
        _held.erase(id)
        return
    var held := {"node": node, "dark": pair.get("dark", {}), "lit": pair.get("lit", {}), "lights": lights,
        "seed": float(hash(str(node.get_meta("object_id", id))) % 628) / 100.0, "picture": null, "shift": Vector2.ZERO}
    held["level"] = _held[id]["level"] if _held.has(id) else _target(held)
    _held[id] = held
    _take_picture(held)
    _show(held)


## How lit a node is now, 0 to 1 (null, or one not held: 0).
func level(node: Node) -> float:
    var held = _held.get(node.get_instance_id()) if node != null else null
    return held["level"] if held != null else 0.0


## Put every light where it should be at the next tick, with no fade: the sky was
## just set from the engine, or the villagers just came in (a load, a resync).
func settle() -> void:
    _settle = true


func tick(delta: float) -> void:
    var minutes: float = _world.evening_minutes() if _world.current_phase == "night" else _world.dawn_minutes()
    var sky := absf(minutes - _minutes) if _world.current_phase == _phase else 0.0
    _phase = _world.current_phase
    _minutes = minutes
    var most := delta / CHANGE_SECONDS + sky / QUICKEST_RAMP
    for id in _held.keys():
        var held: Dictionary = _held[id]
        if not is_instance_valid(held["node"]):
            _held.erase(id)
            continue
        var target := _target(held)
        held["level"] = target if _settle else move_toward(held["level"], target, most)
        _show(held)
    _settle = false


## Draw `sprite`, which shows a dark look, `how_far` of the way to the lit look
## `shift` (UV) away on the same sheet.
func paint(sprite: CanvasItem, shift: Vector2, how_far: float) -> void:
    if how_far > 0.0 and sprite.material == null:
        sprite.material = material
    elif how_far <= 0.0 and sprite.material == material:
        sprite.material = null
    if sprite.material != null:
        sprite.set_instance_shader_parameter("lit_shift", shift)
        sprite.set_instance_shader_parameter("lit_level", how_far)


## How far a ramp from `times.x` to `times.y` has come at `minutes`.
static func ramp(minutes: float, times: Vector2) -> float:
    return clampf((minutes - times.x) / (times.y - times.x), 0.0, 1.0)


## When a house's lights start and end their ramp, minutes after `event` ("dusk"
## or "dawn") of a village date: drawn from its id and the date, so every player
## sees the same and a reload changes nothing.
static func house_times(object_id: String, village_date: String, event: String) -> Vector2:
    var draw := ("%s|%s|%s" % [object_id, village_date, event]).md5_buffer()
    var start := HOUSE_DUSK_START if event == "dusk" else HOUSE_DAWN_START
    var takes := HOUSE_DUSK_TAKES if event == "dusk" else HOUSE_DAWN_TAKES
    var from := lerpf(start.x, start.y, draw.decode_u16(0) / 65535.0)
    return Vector2(from, from + lerpf(takes.x, takes.y, draw.decode_u16(2) / 65535.0))


func _target(held: Dictionary) -> float:
    if held["lit"].is_empty():
        return 1.0
    var node: Node2D = held["node"]
    var lit: bool = str(node.get_meta("current_state", "")) == str(held["lit"].get("state", ""))
    var kind := _kind(held)
    if kind == LAMP:
        return 1.0 if lit else 0.0
    if _world.current_phase == "night":
        return ramp(_world.evening_minutes(), _times(node, kind, "dusk")) if lit else 0.0
    if _world.dawn_minutes() >= 60.0:
        return 0.0
    if _workplace(node) and not _anybody_awake_in(str(node.get_meta("object_id", ""))):
        return 0.0
    return 1.0 - ramp(_world.dawn_minutes(), _times(node, kind, "dawn"))


func _times(node: Node2D, kind: int, event: String) -> Vector2:
    match kind:
        INN:
            return INN_DUSK if event == "dusk" else INN_DAWN
        WORK:
            return WORK_DUSK if event == "dusk" else WORK_DAWN
    return house_times(str(node.get_meta("object_id", "")), _world.village_date, event)


## A lamp is lit as soon as the engine says: by the lamplighter, on his round.
func _kind(held: Dictionary) -> int:
    var node: Node2D = held["node"]
    var asset: Dictionary = Catalog.assets.get(str(node.get_meta("asset_id", "")), {})
    if held["lit"].get("tags", []).has("lamplighter-target") or str(asset.get("category", "structure")) != "structure":
        return LAMP
    var tags: Array = node.get_meta("tags", [])
    if tags.has("lodging"):
        return INN
    return WORK if _workplace(node) else HOUSE


## Whether a villager, or this client's own player, is inside `sid` awake; one only
## resting counts. Other players do not: the engine leaves out those who have logged
## off, and nothing here says which they are.
func _anybody_awake_in(sid: String) -> bool:
    for id in _world.placed_npcs:
        var person = _world.placed_npcs[id]
        if is_instance_valid(person) and bool(person.get_meta("inside", false)) \
                and str(person.get_meta("inside_structure_id", "")) == sid \
                and str(person.get_meta("dormant", "")) != "sleeping" \
                and (str(person.get_meta("actor_kind", "")) != "pc" or str(id) == _world.pc_actor_id):
            return true
    return false


## A place lit by who is in it (the engine's nightLightStates).
static func _workplace(node: Node2D) -> bool:
    var tags: Array = node.get_meta("tags", [])
    return tags.has("business") or tags.has("meeting-house")


## The building's picture always shows its dark look, with the lit one brought up
## over it: both are on one sheet. A torch's lit look is an animation, so its
## picture changes with its state and only its light fades.
func _take_picture(held: Dictionary) -> void:
    var dark: Dictionary = held["dark"]
    var lit: Dictionary = held["lit"]
    if lit.is_empty() or Catalog.is_animated(dark) or Catalog.is_animated(lit) or dark.get("sheet") != lit.get("sheet"):
        return
    var look: AtlasTexture = Catalog.get_sprite_texture(dark)
    var lit_look: AtlasTexture = Catalog.get_sprite_texture(lit)
    if look == null or lit_look == null or look.region.size != lit_look.region.size:
        return
    for child in held["node"].get_children():
        if child is Sprite2D and not child.is_queued_for_deletion() and child.texture is AtlasTexture \
                and child.texture.atlas == look.atlas:
            child.texture = look
            held["picture"] = child
            held["shift"] = (lit_look.region.position - look.region.position) / look.atlas.get_size()


func _show(held: Dictionary) -> void:
    var now: float = held["level"]
    var picture = held["picture"]
    if picture != null and is_instance_valid(picture):
        paint(picture, held["shift"], now)
    # One reading for all of them, so that the lights of a building flicker together.
    var time := Time.get_ticks_msec() / 1000.0
    for entry in held["lights"]:
        var light: PointLight2D = entry["light"]
        var wobble := 1.0
        if entry["period"] > 0.0:
            wobble += entry["flicker"] * sin(TAU * time / entry["period"] + held["seed"])
        light.enabled = now > 0.0
        light.energy = entry["energy"] * now * wobble
