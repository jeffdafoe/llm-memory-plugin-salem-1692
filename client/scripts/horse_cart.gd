class_name HorseCart
extends DrawnCart
## A horse and the small cart behind it (LLM-1582), which anybody may have. The art and
## where each picture lies are tools/landscape-art/horse_cart.py's (HorseCartTable). How
## it moves is DrawnCart's.
##
## The shafts are stiff, so the horse takes its view from the cart's direction, not from
## its own steps, and on the slants it is seen from the side. The slanted pictures point
## LEAN degrees, not 45: the horse and the cart are drawn part of the way between where
## they are and where the picture has them (TRUE_SHARE), or the shafts would stand out
## beside its head in a bend.

## From the middle of the horse to the middle of the axle, px.
const REACH := 65.0
## How far the horse goes in one frame of its walk, and a wheel's tread in one of its
## turns, px.
const STRIDE := 3.2
const TREAD := 5.3
## Which way each painted view points, degrees, and where one view goes over to the
## next: halfway for the eye, not for the angle.
const LEAN := {"east": 0.0, "southeast": 26.0, "south": 90.0, "southwest": 154.0, "west": 180.0, "northwest": 206.0, "north": 270.0, "northeast": 334.0}
const VIEW_AT := {"east": 0.0, "southeast": 28.0, "south": 90.0, "southwest": 152.0, "west": 180.0, "northwest": 208.0, "north": 270.0, "northeast": 332.0}
const HOLD := 5.0
const TRUE_SHARE := 0.45
## The order in which the goods take the four places on the cart.
const GOODS := ["keg", "crate", "sack", "basket", "bundle"]
const COATS := ["bay", "dun", "grey"]
## The shadow under the horse, as under the other animals: half its size, px.
const SHADOW := Color(0.08, 0.06, 0.1, 0.27)
const SHADOW_SIDE := Vector2(34, 8)
const SHADOW_END := Vector2(15, 11)
## Where the rope is tied: at its muzzle, seen from the side facing east, and on the post,
## from the ground under each, px.
const MUZZLE := Vector2(43, -39)
const RING := Vector2(0, -33)
const ROPE := Color("b08a4a")
const ROPE_DARK := Color("6d4f2a")
const SAG := 7.0

var _goods: Array[String] = []
var _coat := "bay"
var _post = null                    # the foot of the hitching post, or null
var _under: Shade
var _shafts: Part
var _horse: Part
var _cart: Part
var _near: Part
var _rope: Rope

## The shadow of the horse, a flat oval with hard edges like the painted ones.
class Shade extends Node2D:
    var size := Vector2.ZERO

    func show_at(at: Vector2, now: Vector2) -> void:
        position = at
        if now != size:
            size = now
            queue_redraw()

    func _draw() -> void:
        for y in range(-int(size.y), int(size.y) + 1):
            var half := roundf(size.x * sqrt(maxf(0.0, 1.0 - pow(y / size.y, 2.0))))
            draw_rect(Rect2(4 - half, 3 + y, 2 * half + 1, 1), SHADOW)

## The rope from its halter to the post.
class Rope extends Node2D:
    var from := Vector2.ZERO
    var to := Vector2.ZERO

    func show_between(a: Vector2, b: Vector2, ground: float) -> void:
        position = Vector2(0, ground)
        var lift := Vector2(0, ground)
        if from != a - lift or to != b - lift:
            from = a - lift
            to = b - lift
            queue_redraw()

    func _draw() -> void:
        # Pixel by pixel, so that it is as coarse as what it ties together.
        var steps := maxi(1, int(absf(to.x - from.x)))
        for i in steps + 1:
            var t := float(i) / steps
            var at := (from.lerp(to, t) + Vector2(0, 4.0 * SAG * t * (1.0 - t))).round()
            draw_rect(Rect2(at, Vector2(1, 1)), ROPE)
            draw_rect(Rect2(at + Vector2(0, 1), Vector2(1, 1)), ROPE_DARK)

func _init() -> void:
    super()
    reach = REACH
    var cart: Texture2D = load(HorseCartTable.CART_SHEET)
    _under = Shade.new()
    add_child(_under)
    _shafts = _part(cart)
    _horse = _part(load(HorseCartTable.HORSE_SHEET))
    _cart = _part(cart)
    _near = _part(cart)
    _rope = Rope.new()
    add_child(_rope)
    _rope.visible = false

## The same cart always has the same horse.
func set_coat_of(id: String) -> void:
    _coat = COATS[absi(id.hash()) % COATS.size()]

## Up to four goods, each on a place of its own.
func set_load(goods: Dictionary) -> void:
    _goods.clear()
    for good: String in GOODS:
        for i in int(goods.get(good, 0)):
            if _goods.size() < 4:
                _goods.append(good)
    if not _track.is_empty():
        _show()

## Tie it to a post, by the ground under the post, or loose it (null).
func tie(post) -> void:
    _post = post
    if not _track.is_empty():
        _show()

func _face(anew: bool) -> void:
    var angle := rad_to_deg((_pair - _axle).angle())
    if anew or (_facing_at(angle) != cart_facing and _facing_at(angle - HOLD) != cart_facing and _facing_at(angle + HOLD) != cart_facing):
        cart_facing = _facing_at(angle)
    team_facing = "west" if cart_facing.ends_with("west") else "east" if cart_facing.ends_with("east") else cart_facing

static func _facing_at(angle: float) -> String:
    var best := ""
    var off := INF
    for facing: String in FACINGS:
        var d := absf(wrapf(angle - VIEW_AT[facing], -180.0, 180.0))
        if d < off:
            off = d
            best = facing
    return best

## Where the horse and the axle are drawn.
func drawn_at() -> Array[Vector2]:
    var lean: float = LEAN[cart_facing]
    var angle := deg_to_rad(lean + wrapf(rad_to_deg((_pair - _axle).angle()) - lean, -180.0, 180.0) * TRUE_SHARE)
    var hitch: Array = HorseCartTable.HITCH[HorseCartTable.MIRROR.get(cart_facing, cart_facing)]
    # Coming and going it is painted shorter.
    var apart := REACH if hitch[0] != 0 else absf(hitch[1])
    var half := Vector2.from_angle(angle) * apart / 2.0
    var middle := (_pair + _axle) / 2.0
    return [middle + half, middle - half]

## The cells of a part of the cart in the view it has, turned to the wheel's turn. A
## mirrored view is told by a negative width (Part draws it so).
func _cell(part: String, turn := 0) -> Array:
    var painted: String = HorseCartTable.MIRROR.get(cart_facing, cart_facing)
    var cells: Array = HorseCartTable.CART.get(painted + "-" + part, [])
    return [] if cells.is_empty() else _seen(cells[turn % cells.size()], painted != cart_facing)

static func _seen(cell: Array, mirrored: bool) -> Array:
    return [cell[0], cell[1], -cell[2], cell[3], -cell[4] - cell[2] + 1, cell[5]] if mirrored else cell

func _show() -> void:
    var at := drawn_at()
    var horse := at[0].round()
    var axle := at[1].round()
    var turn := int(_rolled / TREAD) % HorseCartTable.TURNS
    var side := team_facing in ["east", "west"]
    var gait: Array = HorseCartTable.HORSE["%s-harness-%s-%s" % [_coat, "east" if side else team_facing, "still" if is_standing() else "walk"]]
    var pace := int(_still / STILL_TIME) if is_standing() else int(_walked / STRIDE)
    # The horse is in front of the cart, unless the cart is clearly nearer.
    var horse_y := maxf(horse.y, axle.y) + 0.5 if horse.y >= axle.y - 4.0 else horse.y
    var back := minf(horse_y, axle.y) - 1.0
    _under.show_at(Vector2(horse.x, horse.y), SHADOW_SIDE if side else SHADOW_END)
    _under.z_index = -1
    _shafts.show_cells(axle, [_cell("shadow"), _cell("far")], Vector2(0, back - axle.y))
    _horse.show_cells(horse, [_seen(gait[pace % gait.size()], team_facing == "west")], Vector2(0, horse_y - horse.y))
    var body: Array = [_cell("back", turn)]
    var painted: String = HorseCartTable.MIRROR.get(cart_facing, cart_facing)
    var spots: Array = HorseCartTable.SPOTS[painted]
    var order := range(_goods.size())
    order.sort_custom(func(a, b): return spots[a][1] < spots[b][1])
    for i in order:
        var good: Array = HorseCartTable.CART["load-" + _goods[i]][0]
        var x: int = -spots[i][0] if painted != cart_facing else spots[i][0]
        body.append([good[0], good[1], good[2], good[3], good[4] + x, good[5] + spots[i][1]])
    body.append(_cell("front", turn))
    _cart.show_cells(axle, body)
    _near.show_cells(axle, [_cell("near")], Vector2(0, maxf(horse_y, axle.y) + 0.5 - axle.y))
    _rope.visible = _post != null and is_standing() and side
    if _rope.visible:
        var muzzle := MUZZLE if team_facing == "east" else Vector2(-MUZZLE.x, MUZZLE.y)
        _rope.show_between(horse + muzzle, (_post as Vector2) + RING, maxf(horse_y, (_post as Vector2).y) + 0.5)
