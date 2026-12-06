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


## The most points wood_texels keeps of one drawing.
const WOOD_POINTS := 2048
## How far, in texels, a blow may fall from a drawn texel and still land: room
## for a step's float error, not a reach.
const CONTACT := 0.01

## A sprite's drawing: its alpha as one byte per texel, row by row, 1 drawn and
## 0 not. {mask, width, height}.
static func drawing(img: Image) -> Dictionary:
    var rgba := img
    if rgba.get_format() != Image.FORMAT_RGBA8:
        rgba = img.duplicate()
        rgba.convert(Image.FORMAT_RGBA8)
    var w := rgba.get_width()
    var h := rgba.get_height()
    var data := rgba.get_data()
    var mask := PackedByteArray()
    mask.resize(w * h)
    for i in w * h:
        mask[i] = 1 if data[i * 4 + 3] > 0 else 0
    return {"mask": mask, "width": w, "height": h}


## Where a blow may land on a drawing (LLM-1239): its drawn texels with every
## texel within inset of them drawn too, so the blade bites in; the drawn
## texels when nothing is that thick. Spread over max_points at most (thin).
## Texel positions; none when nothing is drawn. A diagonal log's box is mostly
## empty ground, which the box aim struck.
static func wood_texels(d: Dictionary, inset: int, max_points: int = WOOD_POINTS) -> PackedVector2Array:
    var w: int = d["width"]
    var h: int = d["height"]
    var mask: PackedByteArray = d["mask"]
    # A summed-area table of the mask, one row and column of zeros ahead: the
    # drawn count of any square in four reads.
    var sw := w + 1
    var sat := PackedInt32Array()
    sat.resize(sw * (h + 1))
    for y in h:
        var row := 0
        for x in w:
            row += mask[y * w + x]
            sat[(y + 1) * sw + x + 1] = sat[y * sw + x + 1] + row
    var whole := (2 * inset + 1) * (2 * inset + 1)
    var inner := PackedVector2Array()
    var drawn := PackedVector2Array()
    for y in h:
        for x in w:
            if mask[y * w + x] == 0:
                continue
            drawn.append(Vector2(x, y))
            if x < inset or y < inset or x + inset >= w or y + inset >= h:
                continue
            var x0 := x - inset
            var y0 := y - inset
            var x1 := x + inset + 1
            var y1 := y + inset + 1
            if sat[y1 * sw + x1] - sat[y0 * sw + x1] - sat[y1 * sw + x0] + sat[y0 * sw + x0] == whole:
                inner.append(Vector2(x, y))
    return thin(inner if not inner.is_empty() else drawn, max_points)


## points cut to max_points at most: one per cell of the finest square grid
## that keeps within it, so a thin line keeps points all along its length.
static func thin(points: PackedVector2Array, max_points: int) -> PackedVector2Array:
    if max_points <= 0:
        return PackedVector2Array()
    if points.size() <= max_points:
        return points
    var cell := maxi(2, ceili(sqrt(float(points.size()) / max_points)))
    var out := _one_per_cell(points, cell)
    while out.size() > max_points:
        cell += 1
        out = _one_per_cell(points, cell)
    return out


## The first of points in each cell of a grid cell texels square.
static func _one_per_cell(points: PackedVector2Array, cell: int) -> PackedVector2Array:
    var seen := {}
    var out := PackedVector2Array()
    for p in points:
        var key := Vector2i(floori(p.x / cell), floori(p.y / cell))
        if not seen.has(key):
            seen[key] = true
            out.append(p)
    return out


## Whether p, in texel coordinates, falls on a drawn texel of the drawing
## (within CONTACT).
static func on_drawing(d: Dictionary, p: Vector2) -> bool:
    var w: int = d["width"]
    var h: int = d["height"]
    var mask: PackedByteArray = d["mask"]
    for y in range(floori(p.y - CONTACT), floori(p.y + CONTACT) + 1):
        for x in range(floori(p.x - CONTACT), floori(p.x + CONTACT) + 1):
            if x >= 0 and y >= 0 and x < w and y < h and mask[y * w + x] == 1:
                return true
    return false


## Where the axe head lands, world px: the feet, the drawn step, and the
## facing's strike point (of points: strike_points for the sprite) at
## draw_scale.
static func strike_point(feet: Vector2, step: Vector2, facing: String, draw_scale: float,
        points: Dictionary) -> Vector2:
    return feet + step + points.get(facing, Vector2.ZERO) * draw_scale
