extends RefCounted
## Fish that roam their water (LLM-1269). A placed school (Shiners, Perch,
## Brook Trout) is the school's home: in play its fish swim all round the
## water it is in, and its own picture (the school milling on the spot,
## tools/landscape-art/fish.py) shows only while the editor is open, so the
## home can be seen, picked and dragged there.
##
## The water is the connected water (terrain shallow or deep) from the home
## tile, or from a water tile beside it (a home placed on the bank still
## roams), no further than LEASH_TILES from the home, so a school in a long
## river keeps to its own stretch. A school with no water there keeps its
## picture and has no fish. The fish may swim on any of that water, but every
## place they head for is on open water (tiles that are water on all eight
## sides, clear of the painted bank) where there is any; narrow water, such as
## a neck between two basins, they only pass through.
##
## The first fish leads: it picks a place, swims there in bursts and glides,
## rests a while, and picks again. Where it cannot swim straight there, it
## takes a route through the water, tile by tile, cut short wherever a straight
## line is clear. The others keep loosely to places round it, and take a route
## of their own when the leader is out of straight sight. Every move is checked
## along its whole length, so no fish crosses a dry corner. Each fish's picture
## is the row of <piece>-swim.png nearest its heading, bent while it turns;
## the tail beats faster the faster it goes. The fish draw at UNDER_BRIDGE_Z,
## so they pass under bridge decks and docks.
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
## the leader rests at each place it reaches (seconds, least and most), how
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
## The leader gives up on a place it has not reached in GIVE_UP seconds
## plus GIVE_UP_PER times the time its route takes at cruising speed.
const GIVE_UP := 8.0
const GIVE_UP_PER := 2.5
## A fish whose move was refused (the bank ahead) slows to STALL_PACE of its
## cruise for STALL seconds, turning onto its route before it speeds up.
const STALL := 0.5
const STALL_PACE := 0.25
## A follower out of straight sight of its place takes a new route this often.
const REROUTE := 0.75
## A frame hitch moves a fish no further than this many seconds' worth.
const LONGEST_STEP := 0.1
## Reaching a place or a turn of a route: within this many world px.
const ARRIVE := 6.0
const UNDER_BRIDGE_Z := 0
const WATER := [5, 6]
const FOUR_WAYS := [Vector2i(1, 0), Vector2i(-1, 0), Vector2i(0, 1), Vector2i(0, -1)]
## Meta on a home picture this hid, so only those are shown again.
const HIDDEN_META := "roaming_fish_hidden"

var editing := false

var _world: Node2D
var _rng := RandomNumberGenerator.new()
## object id -> {node, kind, home, version, water (Dictionary of Vector2i),
## open (Array of Vector2i, the places to head for), fish (Array)}
var _schools := {}
## asset id -> SpriteFrames, one animation per sheet row.
var _frames := {}


func _init(world: Node2D) -> void:
    _world = world
    _rng.randomize()


## Seed the fish's choices, for tests.
func seed_choices(value: int) -> void:
    _rng.seed = value


## A placed object: keep it if it is a school. A new node under an id already
## kept (a redraw, or the editor's own node replacing the echo of it) keeps
## the fish and takes the water again.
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
        school = {"kind": kind, "fish": [], "water": {}, "open": []}
        _schools[sid] = school
    school.node = node
    school.version = -1


func tick(delta: float) -> void:
    delta = minf(delta, LONGEST_STEP)
    for sid in _schools.keys():
        var school: Dictionary = _schools[sid]
        if not is_instance_valid(school.node):
            _forget(sid)
            continue
        var home := _tile_of(school.node.position)
        if school.version != _world.water_version or school.get("home") != home:
            _take_water(school, home)
        var roams: bool = not school.water.is_empty()
        _show_home(school.node, editing or not roams)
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
    return not school.is_empty() and school.node == node and not school.water.is_empty()


## The fish of a school, for tests: [{sprite, pos, heading, speed, ...}].
func fish_of(object_id: String) -> Array:
    return _schools.get(object_id, {}).get("fish", [])


## The water a school's fish may swim on, for tests.
func water_of(object_id: String) -> Array:
    return _schools.get(object_id, {}).get("water", {}).keys()


## The places its fish head for, for tests.
func open_of(object_id: String) -> Array:
    return _schools.get(object_id, {}).get("open", [])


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


## Hide the home's pictures, or show again only those this hid: a picture
## hidden for any other reason stays as it is.
func _show_home(node: Node2D, show: bool) -> void:
    for child in node.get_children():
        if not (child is Sprite2D or child is AnimatedSprite2D):
            continue
        if show:
            if child.has_meta(HIDDEN_META):
                child.remove_meta(HIDDEN_META)
                child.visible = true
        elif child.visible:
            child.set_meta(HIDDEN_META, true)
            child.visible = false


func _tile_size() -> float:
    return float(VillageApi.tile_size)


func _tile_of(pos: Vector2) -> Vector2i:
    return Vector2i((pos / _tile_size()).floor())


func _centre_of(tile: Vector2i) -> Vector2:
    return (Vector2(tile) + Vector2(0.5, 0.5)) * _tile_size()


func _is_water(tile: Vector2i) -> bool:
    return WATER.has(_world.terrain_at(_centre_of(tile)))


## Find the school's water from its home tile (or a water tile beside it).
## With no water the school keeps nothing and tick() frees its fish; fish
## left outside water that is still there start again inside it.
func _take_water(school: Dictionary, home: Vector2i) -> void:
    school.home = home
    school.version = _world.water_version
    var water := {}
    var queue: Array[Vector2i] = []
    for d in [Vector2i.ZERO] + FOUR_WAYS:
        if _is_water(home + d):
            queue.append(home + d)
            water[home + d] = true
            break
    # Breadth-first over the water, four ways, within the leash.
    while not queue.is_empty():
        var t: Vector2i = queue.pop_front()
        for d in FOUR_WAYS:
            var n: Vector2i = t + d
            if water.has(n) or absi(n.x - home.x) > LEASH_TILES or absi(n.y - home.y) > LEASH_TILES:
                continue
            if _is_water(n):
                water[n] = true
                queue.append(n)
    var open: Array = []
    for t in water:
        var all_water := true
        for dy in range(-1, 2):
            for dx in range(-1, 2):
                if not _is_water(t + Vector2i(dx, dy)):
                    all_water = false
        if all_water:
            open.append(t)
    if open.is_empty():
        open = water.keys()
    school.water = water
    school.open = open
    if water.is_empty():
        return
    for f in school.fish:
        f.route = []
        if not water.has(_tile_of(f.pos)):
            f.pos = _point_in(open[_rng.randi() % open.size()])
            f.target = f.pos


func _point_in(tile: Vector2i) -> Vector2:
    var inset := 4.0
    var ts := _tile_size()
    return Vector2(tile) * ts + Vector2(_rng.randf_range(inset, ts - inset), _rng.randf_range(inset, ts - inset))


func _spawn(school: Dictionary) -> void:
    var spec: Dictionary = SCHOOLS[school.kind]
    var frames := _frames_for(school.kind)
    var start := _point_in(school.open[_rng.randi() % school.open.size()])
    if school.water.has(_tile_of(school.node.position)):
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
            "target": start, "route": [], "rest": _rng.randf_range(0.0, 1.5), "chase": 0.0,
            "give_up": GIVE_UP, "stall": 0.0, "reroute": 0.0, "burst": 0.0,
            "next_burst": _rng.randf_range(spec.every.x, spec.every.y),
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
    var want_speed: float = spec.cruise
    if i == 0:
        if f.rest > 0.0:
            f.rest -= delta
            want_speed = 0.0
            if f.rest <= 0.0:
                f.target = _point_in(school.open[_rng.randi() % school.open.size()])
                f.route = _route(school, f.pos, f.target)
                f.chase = 0.0
                f.give_up = GIVE_UP + GIVE_UP_PER * _length(f.pos, f.route) / spec.cruise
        else:
            f.chase += delta
            while not f.route.is_empty() and f.pos.distance_to(f.route[0]) < ARRIVE:
                f.route.pop_front()
            if f.route.is_empty() or f.chase > f.give_up:
                f.route = []
                f.rest = _rng.randf_range(spec.rest.x, spec.rest.y)
                want_speed = 0.0
    else:
        # Keep to a place round the leader, turned with it, drifting a little:
        # straight there while it is in straight sight, else by a route.
        var leader: Dictionary = school.fish[0]
        f.wander += delta * 0.7
        var slot: Vector2 = f.slot.rotated(leader.heading + 0.4 * sin(f.wander))
        var place: Vector2 = leader.pos + Vector2(slot.x, slot.y * SQUASH)
        if not school.water.has(_tile_of(place)):
            place = leader.pos
        f.reroute -= delta
        if _clear(school, f.pos, place):
            f.route = [place]
        elif f.route.is_empty() or f.reroute <= 0.0:
            f.route = _route(school, f.pos, place)
            f.reroute = REROUTE
        while f.route.size() > 1 and f.pos.distance_to(f.route[0]) < ARRIVE:
            f.route.pop_front()
        var gap: float = f.pos.distance_to(place)
        want_speed = clampf(gap * 1.2, 0.0, spec.burst) if gap > 3.0 else school.fish[0].speed * 0.5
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
    if f.stall > 0.0:
        f.stall -= delta
        want_speed = minf(want_speed, spec.cruise * STALL_PACE)
    var rate := 90.0 if want_speed > f.speed else 25.0
    f.speed = move_toward(f.speed, want_speed, rate * delta)
    # Turn toward the next turn of its route on the water's plane, no faster
    # than the kind turns.
    var turned := 0.0
    if not f.route.is_empty() and (want_speed > 0.0 or f.stall > 0.0):
        var to_goal: Vector2 = f.route[0] - f.pos
        if to_goal.length() > 1.0:
            var want := atan2(to_goal.y / SQUASH, to_goal.x)
            var diff := wrapf(want - f.heading, -PI, PI)
            turned = clampf(diff, -spec.turn * delta, spec.turn * delta)
            f.heading = wrapf(f.heading + turned, 0.0, TAU)
    f.turning = turned / delta if delta > 0.0 else 0.0
    var step: Vector2 = Vector2(cos(f.heading), sin(f.heading) * SQUASH) * f.speed * delta
    var next: Vector2 = f.pos + step
    if _clear(school, f.pos, next):
        f.pos = next
    else:
        # The bank ahead: slow right down and turn onto a fresh route to the
        # same place (the leader's chase keeps counting toward its give_up).
        f.speed *= 0.5
        f.stall = STALL
        var goal: Vector2 = f.target if i == 0 else (f.route.back() if not f.route.is_empty() else f.pos)
        f.route = _route(school, f.pos, goal)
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


## The turns of a route through the school's water from `from` to `to`: tile
## by tile (four ways, so never across a dry corner), each straight run
## between turns cut short where a straight line is clear. Ends at `to`.
## Empty when `to` cannot be reached from `from`.
func _route(school: Dictionary, from: Vector2, to: Vector2) -> Array:
    if _clear(school, from, to):
        return [to]
    var start := _tile_of(from)
    var goal := _tile_of(to)
    var water: Dictionary = school.water
    if not water.has(start) or not water.has(goal):
        return []
    var came := {start: start}
    var queue: Array[Vector2i] = [start]
    while not queue.is_empty() and not came.has(goal):
        var t: Vector2i = queue.pop_front()
        for d in FOUR_WAYS:
            var n: Vector2i = t + d
            if water.has(n) and not came.has(n):
                came[n] = t
                queue.append(n)
    if not came.has(goal):
        return []
    var tiles: Array = []
    var at := goal
    while at != start:
        tiles.push_front(at)
        at = came[at]
    var points: Array = []
    for t in tiles:
        points.append(_centre_of(t))
    points[-1] = to
    # Keep only the turns: from each kept point, the furthest point in
    # straight sight.
    var route: Array = []
    var here := from
    var k := 0
    while k < points.size():
        var far := k
        for j in range(points.size() - 1, k, -1):
            if _clear(school, here, points[j]):
                far = j
                break
        route.append(points[far])
        here = points[far]
        k = far + 1
    return route


## How far a route is to swim from `from`.
func _length(from: Vector2, route: Array) -> float:
    var total := 0.0
    var here := from
    for p in route:
        total += here.distance_to(p)
        here = p
    return total


## Whether the straight line from a to b stays on the school's water: every
## tile it enters, walked cell by cell along the grid (so a short move across
## a dry corner is caught, not just its ends). A line through a grid corner
## needs both tiles beside the corner to be water too.
func _clear(school: Dictionary, a: Vector2, b: Vector2) -> bool:
    var water: Dictionary = school.water
    var ts := _tile_size()
    var p := a / ts
    var d := b / ts - p
    var cell := Vector2i(p.floor())
    var end := Vector2i((b / ts).floor())
    if not water.has(cell):
        return false
    var step := Vector2i(1 if d.x > 0.0 else -1, 1 if d.y > 0.0 else -1)
    # How far along the line (0 at a, 1 at b) it next crosses a column or a
    # row line, and how far one whole tile is in each direction.
    var next_x := INF
    var next_y := INF
    var per_x := INF
    var per_y := INF
    if d.x != 0.0:
        per_x = absf(1.0 / d.x)
        next_x = (float(cell.x + (1 if d.x > 0.0 else 0)) - p.x) / d.x
    if d.y != 0.0:
        per_y = absf(1.0 / d.y)
        next_y = (float(cell.y + (1 if d.y > 0.0 else 0)) - p.y) / d.y
    var left := absi(end.x - cell.x) + absi(end.y - cell.y)
    while cell != end and left > 0:
        if absf(next_x - next_y) < 1e-9:
            if not water.has(cell + Vector2i(step.x, 0)) or not water.has(cell + Vector2i(0, step.y)):
                return false
            cell += step
            next_x += per_x
            next_y += per_y
            left -= 2
        elif next_x < next_y:
            cell.x += step.x
            next_x += per_x
            left -= 1
        else:
            cell.y += step.y
            next_y += per_y
            left -= 1
        if not water.has(cell):
            return false
    return water.has(end)


## Whether a school's fish may swim straight from a to b, for tests.
func clears(object_id: String, a: Vector2, b: Vector2) -> bool:
    var school: Dictionary = _schools.get(object_id, {})
    return not school.is_empty() and _clear(school, a, b)
