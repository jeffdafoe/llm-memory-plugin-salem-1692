class_name FieldOutline
extends Node2D
## What the field tool draws on the ground (LLM-1635, field_tool.gd): the outline with its
## handles, and the parts that the engine says would be laid. A child of the world, above
## everything that stands there.

const TILE := 32
const PARTS_ALPHA := 0.8
const COLOR_LINE := Color(0.96, 0.88, 0.62)
const COLOR_BAD := Color(0.93, 0.35, 0.27)
const COLOR_BED := Color(0.62, 0.86, 0.95)
const COLOR_EARTH := Color(0.45, 0.31, 0.18, 0.45)
## Sizes on the screen, whatever the zoom is.
const LINE := 2.0
const HANDLE := 9.0
const HIT := 14.0

## In tiles. No size is no outline.
var outline := Rect2i():
    set(value):
        outline = value
        queue_redraw()
## The parts with another crop, as far as they are inside (LLM-1668).
var beds: Array[Rect2i] = []:
    set(value):
        beds = value
        queue_redraw()
## With handles to drag. The fence around a field that stands has none.
var handles := true
var _parts: Node2D = null
var _earth: Array = []   # Vector2i
var _bad: Array = []     # Vector2i, the tiles where something is in the way
var _zoom := 0.0


func _init() -> void:
    z_index = 1000
    _parts = Node2D.new()
    _parts.modulate.a = PARTS_ALPHA
    add_child(_parts)


func _process(_delta: float) -> void:
    # The handles keep their size on the screen.
    var zoom := get_viewport_transform().get_scale().x
    if not is_equal_approx(zoom, _zoom):
        _zoom = zoom
        queue_redraw()


func has_outline() -> bool:
    return outline.size.x > 0


## The outline in world pixels.
func area() -> Rect2:
    return Rect2(outline.position * TILE, outline.size * TILE)


## Where the eight handles are, by the way each one pulls: (-1, 0) is the west side.
func handle_places() -> Dictionary:
    var places := {}
    var a := area()
    for y in [-1, 0, 1]:
        for x in [-1, 0, 1]:
            if x != 0 or y != 0:
                places[Vector2i(x, y)] = a.get_center() + Vector2(x, y) * a.size / 2.0
    return places


## The handle at a place in the world, Vector2i.ZERO for none. The nearest one counts, because
## on a small outline they are close together.
func handle_at(at: Vector2) -> Vector2i:
    var best := Vector2i.ZERO
    var near := HIT / maxf(_scale(), 0.01)
    if not has_outline() or not handles:
        return best
    var places := handle_places()
    for way in places:
        var far: float = at.distance_to(places[way])
        if far <= near:
            near = far
            best = way
    return best


func _scale() -> float:
    return get_viewport_transform().get_scale().x if is_inside_tree() else 1.0


## Show what the engine has planned: its parts, the earth, and what is in the way.
func show_plan(parts: Array, earth: Array, bad: Array, scale_of: Callable) -> void:
    clear_plan()
    _earth = earth
    _bad = bad
    # From north to south, as the world draws them.
    var sorted := parts.duplicate()
    sorted.sort_custom(func(a, b): return float(a["y"]) < float(b["y"]))
    for part in sorted:
        var look := _sprite(part, scale_of)
        if look != null:
            _parts.add_child(look)
    queue_redraw()


## The plan goes along with the outline while the field is moved, until the engine has a new one.
func slide(by: Vector2i) -> void:
    _parts.position = Vector2(by * TILE)
    _earth = []
    _bad = []
    queue_redraw()


func clear_plan() -> void:
    _parts.position = Vector2.ZERO
    _earth = []
    _bad = []
    for child in _parts.get_children():
        _parts.remove_child(child)
        child.queue_free()
    queue_redraw()


func _sprite(part: Dictionary, scale_of: Callable) -> Sprite2D:
    var asset_id := str(part.get("asset_id", ""))
    var state = Catalog.get_state(asset_id, str(part.get("state", "")))
    var texture: AtlasTexture = Catalog.get_sprite_texture(state) if state != null else null
    if texture == null:
        return null
    var asset: Dictionary = Catalog.assets.get(asset_id, {})
    var look := Sprite2D.new()
    look.centered = false
    look.texture = texture
    look.scale = Vector2.ONE * float(scale_of.call(asset))
    look.offset = -texture.region.size * Vector2(asset.get("anchorX", asset.get("anchor_x", 0.5)), asset.get("anchorY", asset.get("anchor_y", 0.85)))
    look.position = Vector2(part["x"], part["y"])
    return look


func _draw() -> void:
    for tile in _earth:
        draw_rect(Rect2(tile * TILE, Vector2(TILE, TILE)), COLOR_EARTH)
    for tile in _bad:
        draw_rect(Rect2(tile * TILE, Vector2(TILE, TILE)), Color(COLOR_BAD, 0.45))
    if not has_outline():
        return
    var px := 1.0 / maxf(_scale(), 0.01)
    var color := COLOR_BAD if not _bad.is_empty() else COLOR_LINE
    draw_rect(area(), color, false, LINE * px)
    for bed in beds:
        draw_rect(Rect2(bed.position * TILE, bed.size * TILE), COLOR_BED, false, LINE * px)
    if not handles:
        return
    var places := handle_places()
    for way in places:
        var box := Rect2(places[way] - Vector2.ONE * HANDLE * px / 2.0, Vector2.ONE * HANDLE * px)
        draw_rect(box, color)
        draw_rect(box, Color(0.15, 0.1, 0.05), false, px)
