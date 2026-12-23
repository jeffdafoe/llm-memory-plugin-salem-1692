extends Node

## Carried lantern lights (LLM-846). A warm light on every actor whose horn
## lantern is lit, drawn by every client. The engine says when a lantern is lit
## and when it burns out (lantern_lit_until on /agents for a client that
## connects late, npc_lantern_changed when it is lit or put out); burning out on
## the clock sends nothing, so the light is taken off here at that time, on
## the engine's clock (world.engine_now_unix); until the first world read gives
## that clock, nothing is taken off.
##
## Like the night-vision light (night_shade.gd), each light is a child of the
## actor's container, looked up every frame: it moves with the actor, hides
## with it indoors, and finds the new node after a re-render. Its strength
## follows the night, so by day it is all but gone.
##
## A player at their own pitched tent hangs the lantern on its front pole: the
## light (and the lantern itself, HUNG_ART) is then a child of the tent and
## lights the camp, also while its owner is inside or asleep. Walking off takes
## it back in hand.

const COLOR := Color(1.0, 0.72, 0.38)
const ENERGY := 0.9
const RADIUS_PX := 96.0
## Flicker: a slow wobble of the energy, out of step between actors.
const FLICKER := 0.06
const FLICKER_HZ := 1.3

## How near their tent, in tiles (king's move), a player hangs the lantern up,
## and how far off they take it down. The gap keeps it from going back and forth
## on the edge. The camp's farthest piece, the stool, is 3 tiles from the tent.
const HANG_TILES := 4.0
const TAKE_TILES := 5.0
const TILE := 32.0
## Where the hung lantern's art sits from the tent's anchor (its hook,
## tools/landscape-art/camp.py HOOK), and the middle of its light on the ground below.
const HUNG_ART := preload("res://assets/trees/tent-lantern.png")
const HUNG_ART_AT := Vector2(-30.0, -60.8)
const HUNG_LIGHT_AT := Vector2(-20.0, -28.0)
const HUNG_RADIUS_PX := 80.0

const NightShadeScript = preload("res://scripts/night_shade.gd")
const WindowLight := preload("res://scripts/window_light.gd")

var world: Node2D = null
## Actor id -> engine unix time the lantern burns out.
var lit_until: Dictionary = {}
## Actor id -> the PointLight2D on that actor's container.
var _lights: Dictionary = {}
## Actor id -> the id of the tent their lantern hangs on. Kept apart from the
## light, which a tent's change of state or a resync takes away.
var _hung: Dictionary = {}
var _time := 0.0
## Frames that came while an /agents read was on its way. The read may predate
## them, so they are applied again, in order, over its answer.
var _loading := false
var _during_load: Array = []

## An /agents read was sent (world._load_npcs).
func begin_agents_load() -> void:
    _loading = true
    _during_load.clear()

## Replace every lit lantern from an /agents read (a load or a resync), then
## replay the frames that came while it was on its way.
func load_agents(agents: Array) -> void:
    lit_until.clear()
    for dto in agents:
        if dto is Dictionary:
            _set_lit(str(dto.get("id", "")), str(dto.get("lantern_lit_until", "")))
    for data in _during_load:
        _set_lit(str(data.get("id", "")), str(data.get("lit_until", "")))
    _loading = false
    _during_load.clear()

## An /agents read failed or brought nothing usable: stop keeping frames. The
## lanterns stay as the frames have already set them.
func end_agents_load() -> void:
    _loading = false
    _during_load.clear()

## An npc_lantern_changed frame: lit until lit_until, or out when it is absent.
func apply_changed(data: Dictionary) -> void:
    _set_lit(str(data.get("id", "")), str(data.get("lit_until", "")))
    if _loading:
        _during_load.append(data)

func _set_lit(id: String, until_iso: String) -> void:
    if id == "":
        return
    var until_unix: float = world._iso_to_unix(until_iso) if world != null else 0.0
    if until_unix > 0.0:
        lit_until[id] = until_unix
    else:
        lit_until.erase(id)

func _process(delta: float) -> void:
    if world == null:
        return
    _time += delta
    refresh(world.engine_now_unix(), NightShadeScript.night_factor(world._phase_pos))

## Drop lanterns that have burned out (now_unix 0: no engine clock yet, keep
## them), put a light on every actor still carrying a lit one, and set each
## light's strength for the night.
func refresh(now_unix: float, night: float) -> void:
    if now_unix > 0.0:
        for id in lit_until.keys():
            if now_unix >= float(lit_until[id]):
                lit_until.erase(id)
    for id in _lights.keys():
        if not lit_until.has(id):
            _drop_light(id)
    for id in _hung.keys():
        if not lit_until.has(id):
            _hung.erase(id)
    for id in lit_until:
        # Untyped, light and holder both: a holder's own queue_free can free
        # them before this runs, and a typed variable refuses a freed instance.
        var container = _container(id)
        var tent = _tent_hung_on(id, container)
        var holder = tent if tent != null else container
        var light = _lights.get(id, null)
        if light != null and (not is_instance_valid(light) or light.is_queued_for_deletion() or holder == null or light.get_parent() != holder):
            _drop_light(id)
            light = null
        if holder == null:
            continue
        if light == null:
            light = PointLight2D.new()
            light.name = "Lantern"
            light.texture = world._get_light_gradient()
            light.range_item_cull_mask = WindowLight.REACHES_SMOKE
            light.texture_scale = RADIUS_PX / 128.0
            light.color = COLOR
            if tent != null:
                _hang(light)
            holder.add_child(light)
            _lights[id] = light
        var wobble := 1.0 + FLICKER * sin(TAU * FLICKER_HZ * _time + float(hash(id) % 628) / 100.0)
        light.energy = ENERGY * night * wobble
        light.enabled = night > 0.0

func _drop_light(id: String) -> void:
    var light = _lights.get(id, null)
    if is_instance_valid(light):
        light.queue_free()
    _lights.erase(id)

## The actor's own tent while their lantern hangs on it, else null. It hangs
## while they are at the tent (HANG_TILES to hang it, TAKE_TILES to take it down)
## or inside it.
func _tent_hung_on(id: String, container):
    if container == null:
        return null
    var tent_id := str(container.get_meta("home_structure_id", ""))
    var tent = world.placed_objects.get(tent_id, null)
    if _is_pitched_tent(tent):
        var off: Vector2 = (container.global_position - tent.global_position).abs() / TILE
        var reach: float = TAKE_TILES if _hung.get(id, "") == tent_id else HANG_TILES
        if str(container.get_meta("inside_structure_id", "")) == tent_id or maxf(off.x, off.y) <= reach:
            _hung[id] = tent_id
            return tent
    _hung.erase(id)
    return null

static func _is_pitched_tent(node) -> bool:
    return is_instance_valid(node) and not node.is_queued_for_deletion()             and str(node.get_meta("asset_id", "")) == Camp.TENT_ASSET_ID             and str(node.get_meta("current_state", "")) != "packed"

## Make light a lantern hanging on a tent: its art on the hook, its light on
## the ground below.
func _hang(light: PointLight2D) -> void:
    light.texture_scale = HUNG_RADIUS_PX / 128.0
    light.offset = HUNG_LIGHT_AT
    var art := Sprite2D.new()
    art.texture = HUNG_ART
    art.centered = false
    art.position = HUNG_ART_AT
    light.add_child(art)

## The actor's container, or null when it is absent or freed.
func _container(id: String):
    var container = world.placed_npcs.get(id, null)
    if container == null or not is_instance_valid(container):
        return null
    return container

## The light on an actor, or null when it carries none.
func light_for(id: String) -> PointLight2D:
    var light = _lights.get(id, null)
    if light == null or not is_instance_valid(light):
        return null
    return light
