extends RefCounted
## Fish that roam their water (LLM-1269). A placed school (Shiners, Perch,
## Brook Trout) is the school's home: in play its fish swim all round the
## water it is in, and its own picture (the school milling on the spot,
## tools/landscape-art/fish.py) shows only while the editor is open, so the
## home can be seen, picked and dragged there. A school with no water at its
## home keeps that picture and has no roaming fish.
##
## The water is the connected water (terrain shallow or deep) round the
## school's home tile, no further than LEASH_TILES from it, so a school in a
## long river keeps to its own stretch. Fish swim only on tiles that are water
## on all eight sides, clear of the painted bank; a water too narrow for that
## lends its every tile instead.
##
## The first fish leads: it picks a point in the water it can swim to in a
## straight line, swims there in bursts and glides, rests a while, and picks
## again. The others keep loosely to places round it. Each fish's picture is
## the row of <piece>-swim.png nearest its heading, bent while it turns; the
## tail beats faster the faster it goes. The fish draw at UNDER_BRIDGE_Z, so
## they pass under bridge decks and docks.
##
## Nothing here reaches the engine: each player sees their own fish. world.gd
## registers each placed object (placed()), ticks this every frame, and counts
## terrain changes (water_version); main.gd sets editing.

## The swim sheets' layout (fish.py "roaming"); fish.py --check reads these
## four lines.
const SWIM_FRAME := Vector2i(28, 28)
const HEADINGS := 16
const BENDS := 3
const BEAT_FRAMES := 8

const SHINERS := "019e5f00-c401-7a10-9e00-000000600001"
const PERCH := "019e5f00-c401-7a10-9e00-000000600002"
const BROOK_TROUT := "019e5f00-c401-7a10-9e00-000000601001"

## Per school: its swim sheet, how many fish, their cruising and bursting
## speeds (world px a second), how fast they turn (radians a second), how long
## the leader rests at each point it reaches (seconds, least and most), how
## often it bursts (seconds between, least and most), and how far the others
## keep from it (world px).
const SCHOOLS := {
    SHINERS: {"art": preload("res://assets/trees/shiners-swim.png"), "count": 5, "cruise": 16.0,
        "burst": 48.0, "turn": 3.4, "rest": Vector2(0.0, 1.0), "every": Vector2(0.8, 2.2), "spread": 14.0},
    PERCH: {"art": preload("res://assets/trees/perch-swim.png"), "count": 3, "cruise": 11.0,
        "burst": 34.0, "turn": 2.4, "rest": Vector2(0.5, 3.0), "every": Vector2(1.2, 3.0), "spread": 18.0},
    BROOK_TROUT: {"art": preload("res://assets/trees/brook-trout-swim.png"), "count": 1, "cruise": 9.0,
        "burst": 64.0, "turn": 2.0, "rest": Vector2(3.0, 9.0), "every": Vector2(2.5, 6.0), "spread": 0.0},
}

const LEASH_TILES := 12
## The schools' render_scale (migration LLM-967k).
const RENDER_SCALE := 2.0
## The water's plane seen from the game's angle (fish.py SQUASH): a fish
## crossing the screen up or down covers less of it than one going across.
const SQUASH := 0.8
## Tail beats a second at cruising speed.
const BEAT_RATE := 1.5
## A fish turning faster than this (radians a second) shows bent.
const BEND_AT := 0.6
## The leader gives up on a point it has not reached in this long.
const GIVE_UP := 12.0
const UNDER_BRIDGE_Z := 0
const WATER := [5, 6]

var editing := false

var _world: Node2D
var _rng := RandomNumberGenerator.new()
## object id -> {node, kind, home, version, swim (Array of Vector2i),
## swim_set (Dictionary), fish (Array)}
var _schools := {}
## asset id -> SpriteFrames, one animation per sheet row.
var _frames := {}


func _init(world: Node2D) -> void:
    _world = world
    _rng.randomize()


## A placed object: keep it if it is a school. A new node under an id already
## kept (a redraw) keeps the fish and takes the water again.
func placed(node: Node2D) -> void:
    var sid := str(node.get_meta("object_id", ""))
    var kind := str(node.get_meta("asset_id", ""))
    var school: Dictionary = _schools.get(sid, {})
    if not SCHOOLS.has(kind):
        if not school.is_empty():
            _forget(sid)
        return
    if not school.is_empty() and school.kind != kind:
        _forget(sid)
        school = {}
    if school.is_empty():
        school = {"kind": kind, "fish": []}
        _schools[sid] = school
    school.node = node
    school.version = -1


func tick(delta: float) -> void:
    for sid in _schools.keys():
        var school: Dictionary = _schools[sid]
        if not is_instance_valid(school.node):
            _forget(sid)
            continue
        var home := _tile_of(school.node.position)
        if school.version != _world.water_version or school.get("home") != home:
            _take_water(school, home)
        var roams: bool = not school.swim.is_empty()
        for child in school.node.get_children():
            if child is Sprite2D or child is AnimatedSprite2D:
                child.visible = editing or not roams
        if not roams:
            _free_fish(school)
            continue
        if school.fish.is_empty():
            _spawn(school)
        for i in school.fish.size():
            _swim(school, i, delta)


## Whether a placed object is a school's home hidden in play: hover and click
## pass through it, as they would through the open water.
func hides(node: Node2D) -> bool:
    if editing:
        return false
    var school: Dictionary = _schools.get(str(node.get_meta("object_id", "")), {})
    return not school.is_empty() and school.node == node and not school.get("swim", []).is_empty()


## The fish of a school, for tests: [{sprite, pos, heading, speed, ...}].
func fish_of(object_id: String) -> Array:
    return _schools.get(object_id, {}).get("fish", [])


## The tiles a school's fish swim on, for tests.
func water_of(object_id: String) -> Array:
    return _schools.get(object_id, {}).get("swim", [])


## The sheet row for a heading on the water's plane (radians, 0 toward +x,
## counting toward +y) and a bend (-1, 0, 1).
static func row_for(heading: float, bend: int) -> int:
    var h := posmod(roundi(heading / TAU * HEADINGS), HEADINGS)
    return h * BENDS + bend + 1


func _forget(sid: String) -> void:
    _free_fish(_schools[sid])
    _schools.erase(sid)


func _free_fish(school: Dictionary) -> void:
    for f in school.fish:
        if is_instance_valid(f.sprite):
            f.sprite.queue_free()
    school.fish = []


func _tile_size() -> float:
    return float(VillageApi.tile_size)


func _tile_of(pos: Vector2) -> Vector2i:
    return Vector2i((pos / _tile_size()).floor())


func _centre_of(tile: Vector2i) -> Vector2:
    return (Vector2(tile) + Vector2(0.5, 0.5)) * _tile_size()


func _is_water(tile: Vector2i) -> bool:
    return WATER.has(_world.terrain_at(_centre_of(tile)))


## Find the school's water from its home tile (or a water tile next to it).
## Fish already out on water that is no longer theirs start again inside it.
func _take_water(school: Dictionary, home: Vector2i) -> void:
    school.home = home
    school.version = _world.water_version
    var starts: Array[Vector2i] = []
    for d in [Vector2i.ZERO, Vector2i(1, 0), Vector2i(-1, 0), Vector2i(0, 1), Vector2i(0, -1)]:
        if _is_water(home + d):
            starts.append(home + d)
            break
    var region := {}
    if not starts.is_empty():
        var start: Vector2i = starts[0]
        # Breadth-first over the water, four ways, within the leash.
        var queue: Array[Vector2i] = [start]
        region[start] = true
        while not queue.is_empty():
            var t: Vector2i = queue.pop_front()
            for d in [Vector2i(1, 0), Vector2i(-1, 0), Vector2i(0, 1), Vector2i(0, -1)]:
                var n: Vector2i = t + d
                if region.has(n) or absi(n.x - home.x) > LEASH_TILES or absi(n.y - home.y) > LEASH_TILES:
                    continue
                if _is_water(n):
                    region[n] = true
                    queue.append(n)
    var swim: Array = []
    for t in region:
        var open := true
        for dy in range(-1, 2):
            for dx in range(-1, 2):
                if not _is_water(t + Vector2i(dx, dy)):
                    open = false
        if open:
            swim.append(t)
    if swim.is_empty():
        swim = region.keys()
    school.swim = swim
    school.swim_set = {}
    for t in swim:
        school.swim_set[t] = true
    for f in school.fish:
        if not school.swim_set.has(_tile_of(f.pos)):
            f.pos = _point_in(swim[_rng.randi() % swim.size()])
            f.target = f.pos


func _point_in(tile: Vector2i) -> Vector2:
    var inset := 4.0
    var ts := _tile_size()
    return Vector2(tile) * ts + Vector2(_rng.randf_range(inset, ts - inset), _rng.randf_range(inset, ts - inset))


func _spawn(school: Dictionary) -> void:
    var spec: Dictionary = SCHOOLS[school.kind]
    var frames := _frames_for(school.kind)
    var start := _point_in(school.swim[_rng.randi() % school.swim.size()])
    if school.swim_set.has(_tile_of(school.node.position)):
        start = school.node.position
    for i in int(spec.count):
        var sprite := AnimatedSprite2D.new()
        sprite.sprite_frames = frames
        sprite.scale = Vector2(RENDER_SCALE, RENDER_SCALE)
        sprite.z_index = UNDER_BRIDGE_Z
        # Deeper fish are fainter (fish.py paints them at one depth).
        sprite.modulate.a = _rng.randf_range(0.75, 1.0)
        var heading := _rng.randf_range(0.0, TAU)
        sprite.play("r%d" % row_for(heading, 0))
        sprite.set_frame_and_progress(_rng.randi() % BEAT_FRAMES, _rng.randf())
        _world.objects_node.add_child(sprite)
        var slot := Vector2.ZERO
        if i > 0:
            slot = Vector2.from_angle(_rng.randf_range(0.0, TAU)) * float(spec.spread) * _rng.randf_range(0.5, 1.0)
        school.fish.append({
            "sprite": sprite, "pos": start, "heading": heading, "speed": 0.0, "turning": 0.0,
            "target": start, "rest": _rng.randf_range(0.0, 1.5), "chase": 0.0,
            "burst": 0.0, "next_burst": _rng.randf_range(spec.every.x, spec.every.y),
            "slot": slot, "wander": _rng.randf_range(0.0, TAU),
        })
        _place(school.fish[i], spec.cruise)


func _frames_for(kind: String) -> SpriteFrames:
    if _frames.has(kind):
        return _frames[kind]
    var art: Texture2D = SCHOOLS[kind].art
    var frames := SpriteFrames.new()
    frames.remove_animation("default")
    for row in HEADINGS * BENDS:
        var anim := "r%d" % row
        frames.add_animation(anim)
        frames.set_animation_speed(anim, BEAT_RATE * BEAT_FRAMES)
        frames.set_animation_loop(anim, true)
        for col in BEAT_FRAMES:
            var atlas := AtlasTexture.new()
            atlas.atlas = art
            atlas.region = Rect2(Vector2(col, row) * Vector2(SWIM_FRAME), Vector2(SWIM_FRAME))
            frames.add_frame(anim, atlas)
    _frames[kind] = frames
    return frames


## One fish's step: where it is heading for, how fast, its turn and its move.
func _swim(school: Dictionary, i: int, delta: float) -> void:
    var spec: Dictionary = SCHOOLS[school.kind]
    var f: Dictionary = school.fish[i]
    var leader: Dictionary = school.fish[0]
    var want_speed: float = spec.cruise
    var goal: Vector2
    if i == 0:
        if f.rest > 0.0:
            f.rest -= delta
            want_speed = 0.0
            if f.rest <= 0.0:
                f.target = _next_point(school, f.pos)
                f.chase = 0.0
        else:
            f.chase += delta
            if f.pos.distance_to(f.target) < 6.0 or f.chase > GIVE_UP:
                f.rest = _rng.randf_range(spec.rest.x, spec.rest.y)
                want_speed = 0.0
        goal = f.target
    else:
        # Keep to a place round the leader, turned with it, drifting a little.
        f.wander += delta * 0.7
        var slot: Vector2 = f.slot.rotated(leader.heading + 0.4 * sin(f.wander))
        goal = leader.pos + Vector2(slot.x, slot.y * SQUASH)
        var gap: float = f.pos.distance_to(goal)
        want_speed = clampf(gap * 1.2, 0.0, spec.burst) if gap > 3.0 else leader.speed * 0.5
    # Bursts: a quick kick of the tail, then a glide back to cruising.
    if want_speed > 0.0:
        f.next_burst -= delta
        if f.next_burst <= 0.0:
            f.burst = 0.35
            f.next_burst = _rng.randf_range(spec.every.x, spec.every.y)
    if f.burst > 0.0:
        f.burst -= delta
        if want_speed > 0.0:
            want_speed = maxf(want_speed, spec.burst)
    var rate := 90.0 if want_speed > f.speed else 25.0
    f.speed = move_toward(f.speed, want_speed, rate * delta)
    # Turn toward the goal on the water's plane, no faster than the kind turns.
    var to_goal: Vector2 = goal - f.pos
    var turned := 0.0
    if to_goal.length() > 1.0 and f.speed > 0.5:
        var want := atan2(to_goal.y / SQUASH, to_goal.x)
        var diff := wrapf(want - f.heading, -PI, PI)
        turned = clampf(diff, -spec.turn * delta, spec.turn * delta)
        f.heading = wrapf(f.heading + turned, 0.0, TAU)
    f.turning = turned / delta if delta > 0.0 else 0.0
    var step: Vector2 = Vector2(cos(f.heading), sin(f.heading) * SQUASH) * f.speed * delta
    var next: Vector2 = f.pos + step
    if school.swim_set.has(_tile_of(next)):
        f.pos = next
    elif i == 0:
        # The bank ahead: pick somewhere else.
        f.speed *= 0.5
        f.target = _next_point(school, f.pos)
        f.chase = 0.0
    else:
        f.speed *= 0.5
    _place(f, spec.cruise)


func _place(f: Dictionary, cruise: float) -> void:
    var sprite: AnimatedSprite2D = f.sprite
    sprite.position = f.pos.round()
    var bend := 0
    if absf(f.turning) > BEND_AT:
        bend = 1 if f.turning > 0.0 else -1
    var anim := "r%d" % row_for(f.heading, bend)
    if sprite.animation != anim:
        var frame := sprite.frame
        var progress := sprite.frame_progress
        sprite.play(anim)
        sprite.set_frame_and_progress(frame, progress)
    sprite.speed_scale = clampf(0.3 + 0.7 * f.speed / cruise, 0.3, 2.5)


## A point in the school's water it can reach from `from` in a straight line;
## failing that, one in its own tile or the next.
func _next_point(school: Dictionary, from: Vector2) -> Vector2:
    var swim: Array = school.swim
    for attempt in 10:
        var p := _point_in(swim[_rng.randi() % swim.size()])
        if _clear(school, from, p):
            return p
    var here := _tile_of(from)
    var near: Array = []
    for dy in range(-1, 2):
        for dx in range(-1, 2):
            var t := here + Vector2i(dx, dy)
            if school.swim_set.has(t):
                near.append(t)
    if near.is_empty():
        return from
    return _point_in(near[_rng.randi() % near.size()])


func _clear(school: Dictionary, a: Vector2, b: Vector2) -> bool:
    var steps := int(ceil(a.distance_to(b) / (_tile_size() * 0.25)))
    for k in range(1, steps + 1):
        if not school.swim_set.has(_tile_of(a.lerp(b, float(k) / steps))):
            return false
    return true
