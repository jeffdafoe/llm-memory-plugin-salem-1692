class_name DrawnCart
extends Node2D
## A team and the cart behind it on the map (LLM-1578, LLM-1582), whatever draws it:
## OxCart is the lumberyard's yoked pair, HorseCart a horse between the shafts. The
## driver who walks beside the team is an ordinary villager and is not drawn here.
##
## start() puts it on the ground, then lead() is told each new place of the team, a few
## pixels on from the last. The team does not follow that line to the pixel: it cuts the
## corners of the engine's square steps, so it goes straight down a road that runs on
## the slant. The cart is pulled behind it, as a real one is: the axle is always reach
## from the team and rolls toward it, so it swings round after a turn.
##
## The team, what joins it to the cart, and the cart are nodes of their own, each at its
## own place on the ground, so that the village's y-sorting puts a villager behind,
## between or in front of them. This node itself stays at 0, 0.
##
## The engine drives by the same numbers (engine/sim/cart.go cartBuilds).

## The length of road over which a corner is rounded, px: two tiles, so that a road on
## the slant (one tile across, one tile down) looks the same from every place on it.
const ROUNDING := 64.0
## How long a frame of the standing oxen is shown, seconds.
const STILL_TIME := 0.33
## The pair is standing when it has not been led for this long, seconds.
const STOPS_AFTER := 0.15
const FACINGS := ["east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"]
## The longest step the cart is pulled in at once, px. The axle stays behind the pair
## only while a step is much shorter than its reach.
const STEP := 8.0

## A node that draws some pictures of the sheet at its own place. lift is how far its
## place is from the ground point the pictures are measured from.
class Part extends Node2D:
    var sheet: Texture2D
    var cells: Array = []
    var lift := Vector2.ZERO

    func show_cells(at: Vector2, now: Array, up := Vector2.ZERO) -> void:
        position = at + up
        if now != cells or up != lift:       # the drawing has the lift in it
            cells = now
            lift = up
            queue_redraw()

    func _draw() -> void:
        for cell in cells:
            if not cell.is_empty() and cell[2] != 0:
                # A negative width is the picture mirrored.
                draw_texture_rect_region(sheet, Rect2(Vector2(cell[4], cell[5]) - lift, Vector2(cell[2], cell[3])), Rect2(cell[0], cell[1], absi(cell[2]), cell[3]))

## From the middle of the team to the middle of the axle, px. The picture is painted to it.
var reach := 0.0
## The way the team and the cart face now.
var team_facing := "south"
var cart_facing := "south"

var _track: Array[Vector2] = []     # the places led to, oldest first, a little more than ROUNDING of them
var _pair := Vector2.ZERO           # where the team is, on the rounded line
var _axle := Vector2.ZERO
var _walked := 0.0
var _rolled := 0.0
var _since_led := INF
var _still := 0.0


func _init() -> void:
    y_sort_enabled = true

## A part of the picture, from a sheet.
func _part(sheet: Texture2D) -> Part:
    var part := Part.new()
    part.sheet = sheet
    part.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    add_child(part)
    return part

## Which pictures it shows for the way the track and the cart lie. anew: it was put down,
## and keeps no view it had.
func _face(_anew: bool) -> void:
    pass

func _show() -> void:
    pass

## What lies on the cart: the engine's goods to their level.
func set_load(_load: Dictionary) -> void:
    pass

## Whether the team is there. Without it the cart stands with its pole on the ground.
func set_hitched(_hitched: bool) -> void:
    pass

## Put it down as if it had come straight along heading and been led to a place. Like
## after any lead(), the team itself is half of ROUNDING short of that place
## (pair_at()), with the cart straight behind.
func start(at: Vector2, heading: Vector2) -> void:
    var way := heading.normalized() if heading.length() > 0.0 else Vector2.DOWN
    _track = [at - way * ROUNDING, at]
    _pair = _rounded()
    _axle = _pair - way * reach
    _face(true)
    _since_led = INF
    _show()

## Lead the team on to a place, straight from the last one. A place farther off than
## ROUNDING is no road driven (the driver was moved, or the client missed a stretch):
## it is put down there, the team and the cart in one line as they lay.
func lead(to: Vector2) -> void:
    if _track.is_empty():
        start(to, Vector2.DOWN)
        return
    var from := _track[-1]
    var far := from.distance_to(to)
    if far < 0.01:
        return
    if far > ROUNDING:
        start(to, _pair - _axle)
        return
    var steps := ceili(far / STEP)
    for i in range(1, steps + 1):
        _pull(from.lerp(to, float(i) / steps))
    _face(false)
    _since_led = 0.0
    _show()

func _pull(to: Vector2) -> void:
    _track.append(to)
    while _track.size() > 2 and _length() - _track[0].distance_to(_track[1]) >= ROUNDING:
        _track.remove_at(0)
    var pair := _rounded()
    _walked += pair.distance_to(_pair)
    _pair = pair
    var axle := _pair - _axle.direction_to(_pair) * reach
    _rolled += axle.distance_to(_axle)
    _axle = axle

## Where the team and the axle are on the ground.
func pair_at() -> Vector2:
    return _pair

func axle_at() -> Vector2:
    return _axle

func is_standing() -> bool:
    return _since_led >= STOPS_AFTER

func _process(delta: float) -> void:
    if _track.is_empty():
        return
    var stood := is_standing()
    var pose := int(_still / STILL_TIME)
    _since_led += delta
    if is_standing():
        _still += delta
        if not stood or int(_still / STILL_TIME) != pose:
            _show()

func _length() -> float:
    var sum := 0.0
    for i in range(1, _track.size()):
        sum += _track[i].distance_to(_track[i - 1])
    return sum

## The place back px behind the last one, along the track.
func _tail(back: float) -> Vector2:
    var left := back
    for i in range(_track.size() - 1, 0, -1):
        var step := _track[i].distance_to(_track[i - 1])
        if step >= left:
            return _track[i].move_toward(_track[i - 1], left)
        left -= step
    return _track[0]

## The mean of the last ROUNDING px of the track: on a straight road half of that
## behind the last place, and at a corner inside it.
func _rounded() -> Vector2:
    var sum := Vector2.ZERO
    var left := ROUNDING
    for i in range(_track.size() - 1, 0, -1):
        var step := minf(_track[i].distance_to(_track[i - 1]), left)
        sum += (_track[i] + _track[i].move_toward(_track[i - 1], step)) / 2.0 * step
        left -= step
    return (sum + _track[0] * left) / ROUNDING
