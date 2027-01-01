extends Node2D
## A forest tree that falls, lies beside its stump and is cut up (LLM-1722). The
## engine has the tree in the state "felled" (sim.StateFelled), whose picture is
## the stump; this node, a child of the tree's container, draws the rest: the
## trunk and crown, their shadow and the pile of logs. It also says where the man who
## cuts it up stands (pose).
##
## The lying tree is the standing tree's own picture, turned about the cut by the
## shader (felled_tree.gdshader), so every kind and season has one.

const ForestTree = preload("res://scripts/forest_tree.gd")
const FelledShader = preload("res://scripts/felled_tree.gdshader")
const Terrain = preload("res://scripts/terrain.gd")
const WorkChipsScript = preload("res://scripts/work_chips.gd")
const LOGS := preload("res://assets/trees/cut-logs.png")

## Where each standing tree is cut, in px of its picture: the trunk's left and
## right edge, and the row of the cut, as high as its stump (cut_stumps.py).
const CUTS := {
    "white-pine-1": [44, 53, 140], "white-pine-2": [43, 54, 140], "white-pine-3": [43, 53, 140],
    "hemlock-1": [47, 58, 125], "hemlock-2": [47, 57, 125], "hemlock-3": [47, 56, 125],
    "red-oak-1": [64, 81, 126], "red-oak-2": [66, 80, 126], "red-oak-3": [66, 82, 126],
    "american-chestnut-1": [61, 75, 121], "american-chestnut-2": [61, 76, 121], "american-chestnut-3": [63, 73, 121],
    "sugar-maple-1": [51, 61, 110], "sugar-maple-2": [51, 62, 110], "sugar-maple-3": [52, 59, 110],
    "white-ash-1": [52, 60, 126], "white-ash-2": [55, 62, 126], "white-ash-3": [51, 61, 126],
    "paper-birch-1": [45, 51, 123], "paper-birch-2": [44, 52, 123], "paper-birch-3": [45, 52, 123],
}
## The rows of cut-logs.png (cut_logs.py), and a log's size in it.
const LOG_KINDS := ["white-pine", "hemlock", "red-oak", "american-chestnut", "sugar-maple", "white-ash", "paper-birch"]
const LOG_SIZE := Vector2(28, 12)
## Where each log goes on the pile, world px from its middle, in the order of cutting.
const PILE := [Vector2(-1, -7), Vector2(1, 1), Vector2(-1, 9), Vector2(2, -12), Vector2(-1, -4), Vector2(1, -17)]

## sim.CuttingUpDuration. The fall is at the start of it, and the last log is on the
## pile a moment before the end, when the engine takes it all away.
const CUTTING_SECONDS := 30.0
const PILE_SECONDS := 1.0
## It cracks and gives a little; then it falls. Together as long as in tree_fall.ogg
## from the crack to the crash (PULL is chosen for that).
const CRACK_SECONDS := 0.6
const PULL := 4.5
const START_ANGLE := 0.038
const START_SPEED := 0.05
## How long it stirs on the ground before he goes to it.
const SETTLE_SECONDS := 0.7
## How far the man steps back from it, world px.
const STEP_BACK := 26.0
## How wide a look at each side decides where it falls, world px: up the screen and down.
const SIDE_UP := 80.0
const SIDE_DOWN := 60.0
const SCALE := 2.0

enum Phase { CRACK, FALL, SETTLE, LYING }

var world: Node = null
var tree: Node2D = null
var phase := Phase.LYING
## 1 when it falls to the east, -1 to the west.
var side := 1
## How many logs are cut off and lie on the pile.
var logs := 0

var _cut: Array = []
var _foot := Vector2.ZERO       # the picture's px at the container's place
var _since := 0.0
var _angle := PI / 2.0
var _speed := 0.0
var _bend := 0.0
var _bend_speed := 0.0
var _squash := 1.0
var _left := CUTTING_SECONDS - PILE_SECONDS    # of the engine's window
var _next := 0.0                # until this log is through
var _top: TextureRect = null
var _cast: TextureRect = null   # the shadow under it as it lies
var _shade: TextureRect = null  # the shadow it had as it stood


## The side on which a tree at `tree` has the most room to fall: 1 east, -1 west.
## Every client has the same village, so all see it fall the same way.
static func side_of(w: Node, a_tree: Node2D) -> int:
    var reach := SCALE * 130.0
    var crowded := {1: 0.0, -1: 0.0}
    for id in w.placed_objects:
        var node = w.placed_objects[id]
        if not is_instance_valid(node) or node == a_tree or node.get_parent() != a_tree.get_parent():
            continue
        var at: Vector2 = node.position - a_tree.position
        var building := bool(node.get_meta("has_interior", false))
        var margin := 96.0 if building else 0.0
        if at.y < -SIDE_UP - margin or at.y > SIDE_DOWN + margin or absf(at.x) > reach + margin:
            continue
        crowded[1 if at.x >= 0.0 else -1] += 6.0 if building else (0.3 if ForestTree.is_low(node) else 1.0)
    for s in crowded:
        for i in 3:
            if w.terrain_at(a_tree.position + Vector2(s * reach * (i + 1) / 3.0, 0.0)) in [Terrain.SHALLOW_WATER, Terrain.DEEP_WATER]:
                crowded[s] += 2.0
    return -1 if crowded[-1] < crowded[1] else 1


## The picture that a standing tree in `state` shows now, {sheet: Texture2D, name,
## region}, for the fall to go on from, or {} when it is not a forest tree's.
static func picture_of(catalog: Node, a_tree: Node2D, state: String) -> Dictionary:
    for child in a_tree.get_children():
        if child.is_queued_for_deletion():
            continue
        var art: Texture2D = null
        if child is Sprite2D:
            art = child.texture
        elif child is AnimatedSprite2D and child.sprite_frames != null:
            art = child.sprite_frames.get_frame_texture(child.animation, child.frame)
        if art is AtlasTexture and art.atlas != null:
            var info = catalog.get_state(str(a_tree.get_meta("asset_id", "")), state)
            return {} if info == null else _picture(art.atlas, str(info.get("sheet", "")), art.region)
    return {}


static func _picture(sheet: Texture2D, path: String, region: Rect2) -> Dictionary:
    var kind := path.get_file().get_basename()
    return {"sheet": sheet, "name": kind, "region": region} if CUTS.has(kind) and sheet != null else {}


## The picture of the whole tree in the look that the felled tree's state has.
static func standing_picture(catalog: Node, asset_id: String, state: String) -> Dictionary:
    var want := ForestTree.standing_state(state)
    var found = catalog.get_state(asset_id, want)
    if found == null or str(found.get("state", "")) != want:        # an evergreen has fewer looks
        found = catalog.get_state(asset_id, "growth-%d" % ForestTree.FULL)
    if found == null:
        return {}
    var texture: AtlasTexture = catalog.get_sprite_texture(found)
    return {} if texture == null else _picture(texture.atlas, str(found.get("sheet", "")), texture.region)


## Draw picture; falling from a stand, or lying there already.
func setup(a_world: Node, a_tree: Node2D, picture: Dictionary, falls: bool) -> void:
    world = a_world
    tree = a_tree
    _shade = _quad()
    _cast = _quad()
    _top = _quad()
    _cast.material.set_shader_parameter("mode", 1)
    _shade.material.set_shader_parameter("mode", 2)
    dress(picture)
    if falls:
        phase = Phase.CRACK
        _angle = START_ANGLE * 0.5
        _squash = 0.0
        side = side_of(world, tree)
        world.play_sound_at("tree_fall", tree.global_position)
    else:
        # When the village loads, its other things may come after this tree.
        _find_side.call_deferred()
    _draw_tree()


func _find_side() -> void:
    if is_instance_valid(world) and is_instance_valid(tree):
        side = side_of(world, tree)
        _draw_tree()


## Take on picture: the season's look can change as it lies there.
func dress(picture: Dictionary) -> void:
    _cut = CUTS[picture["name"]]
    var region: Rect2 = picture["region"]
    _foot = Vector2(roundf(region.size.x * 0.5), roundf(region.size.y * 0.93))
    var half := ceilf(_tall() + 40.0)
    for quad: TextureRect in [_shade, _cast, _top]:
        quad.texture = picture["sheet"]
        quad.size = Vector2(half, half) * 2.0 * SCALE
        # The picture's px lie where they lay in the standing sprite.
        quad.position = -quad.size / 2.0 + (_foot - region.size * Vector2(0.5, 0.93)) * SCALE
        var m: ShaderMaterial = quad.material
        m.set_shader_parameter("size", Vector2(half, half) * 2.0)
        m.set_shader_parameter("region", Vector4(region.position.x, region.position.y, region.size.x, region.size.y))
        m.set_shader_parameter("axis", (_cut[0] + _cut[1]) / 2.0)
        m.set_shader_parameter("half_trunk", (_cut[1] - _cut[0]) / 2.0 + 1.0)
        m.set_shader_parameter("tall", _tall())
    set_meta("kind", str(picture["name"]).rsplit("-", true, 1)[0])


func _quad() -> TextureRect:
    var quad := TextureRect.new()
    quad.mouse_filter = Control.MOUSE_FILTER_IGNORE
    quad.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    quad.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    quad.material = ShaderMaterial.new()
    quad.material.shader = FelledShader
    add_child(quad)
    return quad


## The tree's height over the cut, px of its picture.
func _tall() -> float:
    return float(_cut[2])


func _process(delta: float) -> void:
    _since += delta
    _left = maxf(0.0, _left - delta)
    match phase:
        Phase.CRACK:
            _angle = START_ANGLE * (0.5 if _since < CRACK_SECONDS / 2.0 else 1.0)
            if _since >= CRACK_SECONDS:
                _begin(Phase.FALL)
                _speed = START_SPEED
                for to in [Vector2.LEFT, Vector2.RIGHT]:
                    _throw(Vector2(0, (_cut[2] - _foot.y) * SCALE), _bark(), to)
                _call_worker()
        Phase.FALL:
            # In equal small steps, so that it takes as long on a slow device.
            var steps := maxi(1, ceili(delta * 240.0))
            for i in steps:
                _speed += PULL * sin(_angle) * delta / steps
                _angle += _speed * delta / steps
            _bend = lerpf(_bend, _speed * 4.5, minf(1.0, delta * 7.0))
            if _angle >= PI / 2.0:
                _land()
        Phase.SETTLE:
            _speed += 5.0 * delta
            _angle = minf(PI / 2.0, _angle + _speed * delta)
            if _angle >= PI / 2.0:
                _speed = -_speed * 0.25 if _speed > 0.15 else 0.0
            var step := minf(delta, 0.04)
            _bend_speed += (-_bend * 160.0 - _bend_speed * 9.0) * step
            _bend += _bend_speed * step
            _squash = minf(1.0, _squash + delta * 8.0)
            if _since >= SETTLE_SECONDS:
                _angle = PI / 2.0
                _bend = 0.0
                _squash = 1.0
                _begin(Phase.LYING)
                _call_worker()
        Phase.LYING:
            var who := _worker()
            if who == null:
                set_process(false)      # it lies there; pose starts the clock again
                return
            _next -= delta
            if _next <= 0.0 and logs < PILE.size():
                _cut_log()
                if logs < PILE.size():
                    _share()
                _call_worker()
            return
    _draw_tree()


func _begin(next: Phase) -> void:
    phase = next
    _since = 0.0


func _land() -> void:
    _angle = PI / 2.0
    _speed = -0.55
    _bend_speed = -60.0
    _begin(Phase.SETTLE)
    var bits: Array = _bark() if not str(get_meta("kind")) in ["white-pine", "hemlock"] else [Color8(62, 110, 74), Color8(40, 84, 62)]
    for i in 9:
        var x := side * (30.0 + i * (_tall() * SCALE - 60.0) / 8.0)
        for to in [Vector2.LEFT, Vector2.RIGHT]:
            _throw(Vector2(x, randf_range(-6.0, 34.0)), WorkChipsScript.DUST, to)
        _throw(Vector2(x, randf_range(-30.0, 20.0)), bits, Vector2(side, 0))


func _bark() -> Array:
    return WorkChipsScript.BARK + WorkChipsScript.WOOD


func _throw(at: Vector2, colors: Array, back: Vector2) -> void:
    var chips := WorkChipsScript.new()
    chips.position = at
    chips.z_index = 1
    add_child(chips)
    chips.burst(colors, back)


func _draw_tree() -> void:
    var drop := smoothstep(deg_to_rad(48.0), PI / 2.0, _angle)
    var high: float = _foot.y - _cut[2]
    var edge: float = _cut[1] if side > 0 else _cut[0]
    # It turns on the edge of the cut, then its foot slides off the stump to the ground.
    var at := Vector2(edge - _foot.x + side * 3.0 * drop, -high + (high - 1.0) * drop).round()
    var kept := 1.0 - float(logs) / PILE.size()
    for quad: TextureRect in [_top, _cast]:
        var m: ShaderMaterial = quad.material
        m.set_shader_parameter("pivot", Vector2(edge, _cut[2]))
        m.set_shader_parameter("at", at + (Vector2(1, 4) if quad == _cast else Vector2.ZERO))
        m.set_shader_parameter("angle", side * _angle)
        m.set_shader_parameter("side", float(side))
        m.set_shader_parameter("bend", _bend)
        m.set_shader_parameter("under", lerpf(1.0, 0.66, _squash))
        m.set_shader_parameter("over", lerpf(1.0, 0.86, _squash))
        m.set_shader_parameter("kept", kept)
    var lies := smoothstep(deg_to_rad(50.0), deg_to_rad(88.0), _angle)
    _cast.visible = lies > 0.0
    _cast.material.set_shader_parameter("strength", lies)
    # The standing tree's shadow lies as it lay, and goes as the tree does.
    var stands := 1.0 - smoothstep(deg_to_rad(10.0), deg_to_rad(70.0), _angle)
    _shade.visible = stands > 0.0
    _shade.material.set_shader_parameter("strength", stands)
    _shade.material.set_shader_parameter("pivot", Vector2(_foot))


## One log more is off the trunk and on the pile, on the side away from the tree.
func _cut_log() -> void:
    var log_ := Sprite2D.new()
    log_.texture = LOGS
    log_.region_enabled = true
    log_.region_rect = Rect2(Vector2(0, LOG_SIZE.y * maxi(0, LOG_KINDS.find(str(get_meta("kind"))))), LOG_SIZE)
    log_.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    log_.scale = Vector2(SCALE, SCALE)
    log_.position = Vector2(-side * (34.0 + (_cut[1] - _cut[0]) * 2.0), 0.0) + PILE[logs]
    add_child(log_)
    _throw(Vector2(_cut_x(), -12.0), _bark(), Vector2(-side, 0))
    logs += 1
    _draw_tree()


## Where he cuts next, world px east of the tree: log by log from the crown to the foot.
func _cut_x() -> float:
    var edge: float = (_cut[1] if side > 0 else _cut[0]) - _foot.x
    return SCALE * (edge + side * (3.0 + _tall() * (PILE.size() - 1 - logs) / PILE.size()))


## The time for this log: an even share of what is left of the engine's window.
func _share() -> void:
    _next = _left / (PILE.size() - logs)


## Whoever works on this tree now, or null.
func _worker() -> Node2D:
    for id in world.placed_npcs:
        var who = world.placed_npcs[id]
        if is_instance_valid(who) and str(who.get_meta("source_activity_kind", "")) == "harvest" \
                and str(who.get_meta("source_activity_object_id", "")) == str(tree.get_meta("object_id", "")):
            return who
    return null


func _call_worker() -> void:
    var who := _worker()
    if who != null:
        world._apply_activity_animation(who)


## What the man at this tree does now, {facing, motion, step}: he watches it fall a
## step back, then cuts it up. step is where his sprite goes from his tile, or null to
## stay where it is.
func pose(who: Node2D, strike: Dictionary) -> Dictionary:
    var facing := "east" if side > 0 else "west"
    match phase:
        Phase.CRACK:
            return {"facing": facing, "motion": "idle", "step": null}
        Phase.FALL, Phase.SETTLE:
            return {"facing": facing, "motion": "idle", "step": tree.position + Vector2(-side * (36.0 + STEP_BACK), 3.0) - who.position}
    if not is_processing():
        # He comes to a tree that lay there: a window of its own.
        _left = CUTTING_SECONDS - PILE_SECONDS
        _next = 0.0
        set_process(true)
    if logs == PILE.size():
        return {"facing": facing, "motion": "idle", "step": null}
    var at := Vector2(_cut_x(), -4.0) - Vector2(strike[facing])
    var step := tree.position + at - who.position
    if _next <= 0.0:
        var way: float = step.length() / world.walk_speed()
        _left = maxf(1.0, _left - way)
        _share()
        _next += way
        _left += way
    return {"facing": facing, "motion": "chop", "step": step}
