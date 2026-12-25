class_name OxCart
extends DrawnCart
## The lumberyard's ox cart (LLM-1578): a yoked pair of oxen and the two-wheeled cart
## they draw. The art and where each picture lies are tools/landscape-art/ox_cart.py's
## (OxCartTable). How it moves is DrawnCart's.

## From the middle of the pair to the middle of the axle, px. The pole is painted to
## this length.
const REACH := 78.0
## How far the pair goes in one frame of its walk, and a wheel's tread in one of its
## turns (a spoke's share of the tyre, in TURNS pictures), px.
const STRIDE := 3.0
const TREAD := 3.3
## How far past the halfway line between two views the direction must go before the
## picture changes, degrees: a pair going exactly on the slant does not flicker.
const HOLD := 8.0
## Where the far ox and the near one stand, from the middle of the pair, px down the
## screen: their places in the sorting.
const FAR_OX := -12.0
const NEAR_OX := 11.0

var _load := 0
var _on_prop := false               # no oxen: the pole rests on its prop (painted side on)
var _far: Part
var _pole: Part
var _cart: Part
var _near: Part

func _init() -> void:
    super()
    reach = REACH
    var sheet: Texture2D = load(OxCartTable.SHEET)
    _far = _part(sheet)
    _pole = _part(sheet)
    _cart = _part(sheet)
    _near = _part(sheet)

## Cordwood to level 3 (a full load), boards to level 2.
func set_load(goods: Dictionary) -> void:
    _load = clampi(int(goods.get("wood", 0)), 0, OxCartTable.WOOD_LEVELS - 1) * OxCartTable.BOARD_LEVELS + clampi(int(goods.get("boards", 0)), 0, OxCartTable.BOARD_LEVELS - 1)
    if not _track.is_empty():
        _show()

func set_hitched(hitched: bool) -> void:
    _far.visible = hitched
    _near.visible = hitched
    if _on_prop == hitched:
        _on_prop = not hitched
        if not _track.is_empty():
            _show()

func _face(anew: bool) -> void:
    team_facing = _view(_track[-1] - _tail(ROUNDING), 4, "" if anew else team_facing)
    cart_facing = _view(_pair - _axle, 8, "" if anew else cart_facing)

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
    var near: Array = cells["ox-%s-front-%s" % [team_facing, gait]]
    var far: Array = cells.get("ox-%s-back-%s" % [team_facing, gait], [])
    _far.show_cells(_pair, [far[pace % far.size()]] if not far.is_empty() else [], Vector2(0, FAR_OX))
    _near.show_cells(_pair, [near[pace % near.size()]], Vector2(0, NEAR_OX))
    _cart.show_cells(_axle, [cells[cart_facing + "-shadow"][0], cells[cart_facing + "-back"][turn], cells[cart_facing + "-load"][_load], cells[cart_facing + "-front"][turn]])
    # A hair behind the pair: so behind the near ox, and behind the cart unless the
    # cart is farther up the screen.
    var pole: Array = cells[cart_facing + "-pole"]
    if _on_prop:
        pole = cells.get(cart_facing + "-stand", pole)
    _pole.show_cells(_axle, [pole[0]], Vector2(0, _pair.y - _axle.y - 1.0))
