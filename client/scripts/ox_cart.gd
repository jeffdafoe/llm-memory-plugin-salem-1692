class_name OxCart
extends Node2D
## The lumberyard's ox cart (LLM-1578): a yoked pair of oxen and the two-wheeled cart
## they draw. The art and where each picture lies are tools/landscape-art/ox_cart.py's
## (OxCartTable). The driver who walks beside them is an ordinary villager and is not
## drawn here.
##
## start() puts it on the ground, then lead() is told each new place of the team, a few
## pixels on from the last. The pair does not follow that line to the pixel: it cuts the
## corners of the engine's square steps, so it goes straight down a road that runs on
## the slant. The cart is pulled behind it by its pole, as a real one is: the axle is
## always REACH from the pair and rolls toward it, so it swings round after a turn.
##
## The oxen, the pole and the cart are nodes of their own, each at its own place on the
## ground, so that the village's y-sorting puts a villager behind, between or in front
## of them. This node itself stays at 0, 0.

## From the middle of the pair to the middle of the axle, px. The pole is painted to
## this length.
const REACH := 78.0
## The length of road over which a corner is rounded, px: two tiles, so that a road on
## the slant (one tile across, one tile down) looks the same from every place on it.
const ROUNDING := 64.0
## How far the pair goes in one frame of its walk, and a wheel's tread in one of its
## turns (a spoke's share of the tyre, in TURNS pictures), px.
const STRIDE := 3.0
const TREAD := 3.3
## How long a frame of the standing oxen is shown, seconds.
const STILL_TIME := 0.33
## The pair is standing when it has not been led for this long, seconds.
const STOPS_AFTER := 0.15
## How far past the halfway line between two views the direction must go before the
## picture changes, degrees: a pair going exactly on the slant does not flicker.
const HOLD := 8.0
const FACINGS := ["east", "southeast", "south", "southwest", "west", "northwest", "north", "northeast"]
## Where the far ox and the near one stand, from the middle of the pair, px down the
## screen: their places in the sorting.
const FAR_OX := -12.0
const NEAR_OX := 11.0
## The longest step the cart is pulled in at once, px. The axle stays behind the pair
## only while a step is much shorter than the pole.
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
            if cell[2] > 0:
                draw_texture_rect_region(sheet, Rect2(Vector2(cell[4], cell[5]) - lift, Vector2(cell[2], cell[3])), Rect2(cell[0], cell[1], cell[2], cell[3]))

## The way the oxen and the cart face now.
var ox_facing := "south"
var cart_facing := "south"

var _load := 0
var _track: Array[Vector2] = []     # the places led to, oldest first, a little more than ROUNDING of them
var _pair := Vector2.ZERO           # where the pair is, on the rounded line
var _axle := Vector2.ZERO
var _walked := 0.0
var _rolled := 0.0
var _since_led := INF
var _still := 0.0
var _far := Part.new()
var _pole := Part.new()
var _cart := Part.new()
var _near := Part.new()

func _init() -> void:
    y_sort_enabled = true
    var sheet: Texture2D = load(OxCartTable.SHEET)
    for part: Part in [_far, _pole, _cart, _near]:
        part.sheet = sheet
        part.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        add_child(part)

## Put it down as if it had come straight along heading and been led to a place. Like
## after any lead(), the pair itself is half of ROUNDING short of that place
## (pair_at()), with the cart straight behind.
func start(at: Vector2, heading: Vector2) -> void:
    var way := heading.normalized() if heading.length() > 0.0 else Vector2.DOWN
    _track = [at - way * ROUNDING, at]
    _pair = _rounded()
    _axle = _pair - way * REACH
    ox_facing = _view(way, 4, "")
    cart_facing = _view(way, 8, "")
    _since_led = INF
    _show()

## Lead the pair on to a place, straight from the last one. A place farther off than
## ROUNDING is no road driven (the driver was moved, or the client missed a stretch):
## it is put down there, the pair and the cart in one line along the pole as it lay.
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
    ox_facing = _view(_track[-1] - _tail(ROUNDING), 4, ox_facing)
    cart_facing = _view(_pair - _axle, 8, cart_facing)
    _since_led = 0.0
    _show()

func _pull(to: Vector2) -> void:
    _track.append(to)
    while _track.size() > 2 and _length() - _track[0].distance_to(_track[1]) >= ROUNDING:
        _track.remove_at(0)
    var pair := _rounded()
    _walked += pair.distance_to(_pair)
    _pair = pair
    var axle := _pair - _axle.direction_to(_pair) * REACH
    _rolled += axle.distance_to(_axle)
    _axle = axle

## What lies on the cart: cordwood 0 (none) to 3 (a full load), boards 0 to 2.
func set_load(wood: int, boards: int) -> void:
    _load = clampi(wood, 0, OxCartTable.WOOD_LEVELS - 1) * OxCartTable.BOARD_LEVELS + clampi(boards, 0, OxCartTable.BOARD_LEVELS - 1)
    if not _track.is_empty():
        _show()

## Where the pair and the axle are on the ground.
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

## Which of the views (4 or 8 of them) faces along way; now is kept while way is no
## more than HOLD past the line to the next one.
static func _view(way: Vector2, views: int, now: String) -> String:
    var apart := 360.0 / views
    var angle := rad_to_deg(way.angle())
    var held := FACINGS.find(now)
    if held >= 0 and absf(wrapf(angle - held * 45.0, -180.0, 180.0)) <= apart / 2.0 + HOLD:
        return now
    return FACINGS[posmod(roundi(angle / apart), views) * (8 / views)]

func _show() -> void:
    var cells := OxCartTable.CELLS
    var gait := "still" if is_standing() else "walk"
    var pace := int(_still / STILL_TIME) if is_standing() else int(_walked / STRIDE)
    var turn := int(_rolled / TREAD) % OxCartTable.TURNS
    var near: Array = cells["ox-%s-front-%s" % [ox_facing, gait]]
    var far: Array = cells.get("ox-%s-back-%s" % [ox_facing, gait], [])
    _far.show_cells(_pair, [far[pace % far.size()]] if not far.is_empty() else [], Vector2(0, FAR_OX))
    _near.show_cells(_pair, [near[pace % near.size()]], Vector2(0, NEAR_OX))
    _cart.show_cells(_axle, [cells[cart_facing + "-shadow"][0], cells[cart_facing + "-back"][turn], cells[cart_facing + "-load"][_load], cells[cart_facing + "-front"][turn]])
    # A hair behind the pair: so behind the near ox, and behind the cart unless the
    # cart is farther up the screen.
    _pole.show_cells(_axle, [cells[cart_facing + "-pole"][0]], Vector2(0, _pair.y - _axle.y - 1.0))
