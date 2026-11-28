extends RefCounted
## Where a repairer's axe lands (LLM-743). The farmer chop (farmer_rig.gd
## *_chop) puts the axe head at a fixed point from the feet on its strike
## frame, a different point for each facing. aim() picks the facing and the
## step that put that point on the target's visible edge. The step moves only
## the drawn sprite; the engine position, pathing and reach are untouched.

## The axe head on the strike frame, in body-cell px from the feet
## (FarmerDoll.ANCHOR), measured from the axe sheet (farmer_tool_001): south
## cell 133 pose 3 turned blade-down, east cell 165 pose 6 blade-up, west its
## mirror, north cell 149 pose 3.
const STRIKE := {
    "south": Vector2(0.0, 11.5),
    "east": Vector2(31.5, -16.0),
    "west": Vector2(-31.5, -16.0),
    "north": Vector2(3.0, -37.5),
}
const FACING_DIR := {
    "south": Vector2(0, 1),
    "east": Vector2(1, 0),
    "west": Vector2(-1, 0),
    "north": Vector2(0, -1),
}
## The strike frame's index in every *_chop animation.
const STRIKE_FRAME := 2
## The facings a swing is aimed with. The pack's north chop is a back view that
## rises from low-left to overhead — it reads as a swing the wrong way (Jeff,
## LLM-747) — so work to the north takes a side swing and a step instead.
const AIM_FACINGS := ["south", "east", "west"]
## How far inside the target's visible box the blade lands, world px.
const BITE := 4.0

## A gatherer's fingertips on the reach (farmer_rig.gd *_reach, cell 40), in
## body-cell px from the feet, measured from the body sheet. The pose is drawn
## side-on only, so it is aimed east or west.
const REACH := {
    "east": Vector2(10.5, -15.0),
    "west": Vector2(-10.5, -15.0),
}
const REACH_FACINGS := ["east", "west"]

## A drinker's face and hands at a well's rim on the kneel (farmer_rig.gd
## *_kneel, cells 130 / 146 / 162), in body-cell px from the feet, measured
## from the body sheet: the front of the crouch for each facing. The haul up
## (pull) takes the same step, so the hauler is at the rim too.
const KNEEL := {
    "south": Vector2(0.0, 5.0),
    "east": Vector2(16.0, -10.0),
    "west": Vector2(-16.0, -10.0),
    "north": Vector2(0.0, -18.0),
}
const KNEEL_FACINGS := ["south", "east", "west", "north"]

## Our own rig (LLM-966) draws these from SalemRig.POINTS, the points each
## frame was painted from, per figure: built once per figure and kind.
static var _salem_points: Dictionary = {}


## The strike, reach or kneel points for sprite: the constants above for a
## farmer-base or pack sprite, the rig's own points for a salem_base doll.
static func strike_points(sprite: Node) -> Dictionary:
    return _points_for(sprite, "strike", STRIKE)

static func reach_points(sprite: Node) -> Dictionary:
    return _points_for(sprite, "reach", REACH)

static func kneel_points(sprite: Node) -> Dictionary:
    return _points_for(sprite, "kneel", KNEEL)


static func _points_for(sprite: Node, kind: String, fallback: Dictionary) -> Dictionary:
    if not (sprite is FarmerDoll) or (sprite as FarmerDoll).rig_name != SalemRig.RIG:
        return fallback
    var figure := (sprite as FarmerDoll).figure
    var key := figure + "/" + kind
    if not _salem_points.has(key):
        _salem_points[key] = salem_points(figure, kind)
    return _salem_points[key]


## kind's points on our own rig for figure, west mirrored from east:
##   strike — the axe's edge on the chop's STRIKE_FRAME;
##   reach  — the front hand at the reach's farthest frame;
##   kneel  — the front of the crouch: the front knee facing south, the front
##            hand or knee facing east, the head facing north (bent over the
##            rim).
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
        "kneel":
            out["south"] = Vector2(0.0, _front(anims["south_kneel"][0]["knees"], 1))
            var east := Vector2(-INF, 0)
            for p in anims["east_kneel"][0]["hands"] + anims["east_kneel"][0]["knees"]:
                if float(p[0]) > east.x:
                    east = _vec(p)
            out["east"] = east
            out["north"] = _vec(anims["north_kneel"][0]["head"])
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
## feet. Each facing's step moves its point to the nearest point of rect (inset
## by BITE); the shortest step wins, a tie going to the facing that points at
## rect's centre. The step is capped at max_step. {} for a rect with no area.
static func aim(feet: Vector2, rect: Rect2, draw_scale: float, max_step: float,
        points: Dictionary = STRIKE, facings: Array = AIM_FACINGS) -> Dictionary:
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
        var landed := Vector2(clampf(strike.x, inner.position.x, inner.end.x), clampf(strike.y, inner.position.y, inner.end.y))
        var step := landed - strike
        var dot: float = FACING_DIR[facing].dot(to_center)
        var length := step.length()
        if length < best_len - 0.5 or (absf(length - best_len) <= 0.5 and dot > best_dot):
            best = {"facing": facing, "step": step}
            best_len = length
            best_dot = dot
    best["step"] = (best["step"] as Vector2).limit_length(max_step)
    return best


## Where the axe head lands, world px: the feet, the drawn step, and the
## facing's strike point (of points: strike_points for the sprite) at
## draw_scale.
static func strike_point(feet: Vector2, step: Vector2, facing: String, draw_scale: float,
        points: Dictionary = STRIKE) -> Vector2:
    return feet + step + points.get(facing, Vector2.ZERO) * draw_scale
