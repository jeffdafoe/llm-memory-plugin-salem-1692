extends RefCounted
## Where a repairer's axe lands (LLM-743). The chop puts the axe head at a fixed
## point from the feet on its strike frame, a different point for each facing
## (SalemRig.POINTS). aim() picks the facing and the step that put that point on
## the target's visible edge. The step moves only the drawn sprite; the engine
## position, pathing and reach are untouched.

const FACING_DIR := {
    "south": Vector2(0, 1),
    "east": Vector2(1, 0),
    "west": Vector2(-1, 0),
    "north": Vector2(0, -1),
}
## The strike frame's index in every *_chop animation.
const STRIKE_FRAME := 2
## The facings a swing is aimed with. A north chop is seen from behind and reads
## as a swing the wrong way (Jeff, LLM-747), so work to the north takes a side
## swing and a step instead.
const AIM_FACINGS := ["south", "east", "west"]
## How far inside the target's visible box the blade lands, world px.
const BITE := 4.0

## The reach into a bush is drawn side-on only, so it is aimed east or west.
const REACH_FACINGS := ["east", "west"]

## The rig's points per figure and kind (salem_points), each built once.
static var _salem_points: Dictionary = {}


## Where sprite's axe or hands land, in cell px from the feet, by facing.
static func strike_points(sprite: Node) -> Dictionary:
    return _points_for(sprite, "strike")

static func reach_points(sprite: Node) -> Dictionary:
    return _points_for(sprite, "reach")


static func _points_for(sprite: Node, kind: String) -> Dictionary:
    var figure: String = (sprite as FarmerDoll).figure if sprite is FarmerDoll else "straight"
    var key := figure + "/" + kind
    if not _salem_points.has(key):
        _salem_points[key] = salem_points(figure, kind)
    return _salem_points[key]


## kind's points for figure, west mirrored from east:
##   strike — the axe's edge on the chop's STRIKE_FRAME;
##   reach  — the front hand at the reach's farthest frame;
static func salem_points(figure: String, kind: String) -> Dictionary:
    var anims: Dictionary = SalemRig.POINTS.get(figure, SalemRig.POINTS["straight"])
    var out := {}
    match kind:
        "strike":
            for facing in ["south", "east", "north"]:
                out[facing] = _vec(anims[facing + "_chop"][STRIKE_FRAME]["tool"])
        "reach":
            var best := Vector2(-INF, 0)
            for f in anims["east_reach"]:
                for p in f["hands"]:
                    if float(p[0]) > best.x:
                        best = _vec(p)
            out["east"] = best
    if out.has("east"):
        out["west"] = Vector2(-out["east"].x, out["east"].y)
    return out


static func _vec(p: Array) -> Vector2:
    return Vector2(float(p[0]), float(p[1]))


## The largest coordinate axis of a list of points.
static func _front(points: Array, axis: int) -> float:
    var best := -INF
    for p in points:
        best = maxf(best, float(p[axis]))
    return best


## The facing and drawn step (world px) that land the axe head (or the facing's
## point in points) on rect, for a sprite drawn at draw_scale with its feet at
## feet. Each facing's step moves its point to the nearest point of wood (the
## drawn pixels, object_map_wood) or, with no wood, of rect (inset by BITE); the
## shortest step wins, a tie going to the facing that points at rect's centre.
## The step is capped at max_step. {} for a rect with no area.
static func aim(feet: Vector2, rect: Rect2, draw_scale: float, max_step: float,
        points: Dictionary, facings: Array = AIM_FACINGS,
        wood: PackedVector2Array = PackedVector2Array()) -> Dictionary:
    if not rect.has_area():
        return {}
    var inner := rect.grow(-BITE)
    if not inner.has_area():
        inner = Rect2(rect.get_center(), Vector2.ZERO)
    var to_center := rect.get_center() - feet
    var best := {}
    var best_len := INF
    var best_dot := -INF
    for facing in facings:
        var strike: Vector2 = feet + points[facing] * draw_scale
        var landed := nearest(strike, wood) if not wood.is_empty() \
            else Vector2(clampf(strike.x, inner.position.x, inner.end.x), clampf(strike.y, inner.position.y, inner.end.y))
        var step := landed - strike
        var dot: float = FACING_DIR[facing].dot(to_center)
        var length := step.length()
        if length < best_len - 0.5 or (absf(length - best_len) <= 0.5 and dot > best_dot):
            best = {"facing": facing, "step": step}
            best_len = length
            best_dot = dot
    best["step"] = (best["step"] as Vector2).limit_length(max_step)
    return best


## The point of points nearest p; p itself when points is empty.
static func nearest(p: Vector2, points: PackedVector2Array) -> Vector2:
    var best := p
    var best_d := INF
    for q in points:
        var d := p.distance_squared_to(q)
        if d < best_d:
            best = q
            best_d = d
    return best


## The most points wood_texels keeps of one sprite; a bigger drawing is sampled
## on a coarser grid.
const WOOD_POINTS := 2048

## Where a blow may land on img (LLM-1239): its drawn texels with every texel
## within inset of them drawn too, so the blade bites in, sampled every stride
## texels (WOOD_POINTS at most). A drawing thinner than that everywhere keeps
## its drawn texels. {texels: texel positions, stride}; no texels when nothing
## is drawn. A diagonal log's box is mostly empty ground, which the box aim
## struck.
static func wood_texels(img: Image, inset: int) -> Dictionary:
    var used := img.get_used_rect()
    if not used.has_area():
        return {"texels": PackedVector2Array(), "stride": 1}
    var stride := maxi(1, ceili(sqrt(float(used.get_area()) / WOOD_POINTS)))
    var inner := PackedVector2Array()
    var drawn := PackedVector2Array()
    for y in range(used.position.y, used.end.y, stride):
        for x in range(used.position.x, used.end.x, stride):
            if img.get_pixel(x, y).a <= 0.0:
                continue
            drawn.append(Vector2(x, y))
            if _drawn_around(img, x, y, inset):
                inner.append(Vector2(x, y))
    return {"texels": inner if not inner.is_empty() else drawn, "stride": stride}


## Whether every texel within r of (x, y) is drawn.
static func _drawn_around(img: Image, x: int, y: int, r: int) -> bool:
    for dy in range(-r, r + 1):
        for dx in range(-r, r + 1):
            var tx := x + dx
            var ty := y + dy
            if tx < 0 or ty < 0 or tx >= img.get_width() or ty >= img.get_height():
                return false
            if img.get_pixel(tx, ty).a <= 0.0:
                return false
    return true


## Where the axe head lands, world px: the feet, the drawn step, and the
## facing's strike point (of points: strike_points for the sprite) at
## draw_scale.
static func strike_point(feet: Vector2, step: Vector2, facing: String, draw_scale: float,
        points: Dictionary) -> Vector2:
    return feet + step + points.get(facing, Vector2.ZERO) * draw_scale
