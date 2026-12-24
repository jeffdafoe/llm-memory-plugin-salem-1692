extends Sprite2D
## A pointer that draws the player's eye to something (LLM-855): a gold arrow
## with a soft candle glow behind it (LLM-1558), painted by
## tools/landscape-art/pointer.py. The tip goes on what it points at and the
## arrow hangs down and to the right of it. Once every PERIOD seconds it draws
## back POKE along the diagonal while the glow dims, then pokes in again as the
## glow brightens.
##
## Make one with on() for the middle of the box of what it points at (a room
## spot's tap rect, a map object's rect), or with at() for an exact point. The
## box or point must already be in the coordinates of the node the pointer is
## added to: neither converts. A Control's global rect, or one from another
## CanvasLayer, needs converting first.

const ART := preload("res://assets/ui/pointer.png")
## On the same canvas as ART, so it needs no offset of its own.
const GLOW := preload("res://assets/ui/pointer-glow.png")
## The arrow's tip in the picture, and the arrow's long side there, in the
## picture's pixels. `pointer.py --check` holds both to the art.
const TIP := Vector2(87, 85)
const ART_LONG := 192.0
## How long the arrow is drawn, in the parent's units, at art_scale 1.
const LENGTH := 16.0
const PERIOD := 1.44
## How far it draws back each way, in the parent's units, at art_scale 1.
const POKE := 2.0
const GLOW_MIN := 0.35

## Where the tip touches, in the parent's coordinates.
var tip := Vector2.ZERO
var glow: Sprite2D
var _art_scale := 1.0
var _time := 0.0


## A pointer whose tip touches point. art_scale draws it bigger, and its poke
## with it.
static func at(point: Vector2, art_scale := 1.0) -> Sprite2D:
    var pointer = load("res://scripts/pointer.gd").new()
    pointer.tip = point
    pointer._art_scale = art_scale
    pointer._dress()
    pointer.pose(0.0)
    return pointer


## A pointer whose tip touches the middle of box.
static func on(box: Rect2, art_scale := 1.0) -> Sprite2D:
    return at(box.get_center(), art_scale)


func _dress() -> void:
    texture = ART
    centered = false
    # A large picture drawn small: smoothed, unlike the pixel art round it.
    texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    scale = Vector2.ONE * LENGTH / ART_LONG * _art_scale
    glow = Sprite2D.new()
    glow.texture = GLOW
    glow.centered = false
    glow.show_behind_parent = true
    # Light: it brightens what is behind it instead of covering it.
    var light := CanvasItemMaterial.new()
    light.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    glow.material = light
    add_child(glow)


## The pointer t seconds into its pulse.
func pose(t: float) -> void:
    # 0 → 1 → 0 over one period: drawn back and dimmed, then in.
    var wave := 0.5 - 0.5 * cos(fmod(t, PERIOD) / PERIOD * TAU)
    position = tip - TIP * scale + Vector2.ONE * wave * POKE * _art_scale
    glow.modulate.a = lerpf(1.0, GLOW_MIN, wave)


func _process(delta: float) -> void:
    _time += delta
    pose(_time)
