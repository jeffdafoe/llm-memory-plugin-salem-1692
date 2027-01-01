class_name PackHorse
extends DrawnCart
## The cider mill's packhorse (LLM-1713): a horse with up to two kegs on its back and no cart
## behind it. The pictures are tools/char-art/target/packhorse.py's (PackHorseTable). To the
## engine it is a cart like the others, its axle right behind the middle of the horse.

## From the middle of the horse to its axle, px.
const REACH := 8.0
## How far it goes in one frame of its walk, px: as HorseCart's.
const STRIDE := 3.2
## It keeps the view it has until it has turned this far past the next one, degrees.
const HOLD := 8.0
const VIEW_AT := {"east": 0.0, "south": 90.0, "west": 180.0, "north": 270.0}

var _kegs := 0
var _under: HorseCart.Shade
var _horse: Part


func _init() -> void:
    super()
    reach = REACH
    _under = HorseCart.Shade.new()
    _under.z_index = -1
    add_child(_under)
    _horse = _part(load(PackHorseTable.SHEET))


func set_load(goods: Dictionary) -> void:
    _kegs = clampi(int(goods.get("keg", 0)), 0, 2)
    if not _track.is_empty():
        _show()


## At night it is led in, and nothing of it stays outside.
func set_hitched(hitched: bool) -> void:
    visible = hitched


func _face(anew: bool) -> void:
    var angle := rad_to_deg((_pair - _axle).angle())
    if not anew and absf(wrapf(angle - VIEW_AT[team_facing], -180.0, 180.0)) < 45.0 + HOLD:
        return
    var off := INF
    for facing: String in VIEW_AT:
        var d := absf(wrapf(angle - VIEW_AT[facing], -180.0, 180.0))
        if d < off:
            off = d
            team_facing = facing
    cart_facing = team_facing


func _show() -> void:
    var at := _pair.round()
    var side := team_facing in ["east", "west"]
    var gait: Array = PackHorseTable.CELLS["%d-%s-%s" % [_kegs, team_facing, "still" if is_standing() else "walk"]]
    var pace := int(_still / STILL_TIME) if is_standing() else int(_walked / STRIDE)
    _under.show_at(at, HorseCart.SHADOW_SIDE if side else HorseCart.SHADOW_END)
    _horse.show_cells(at, [gait[pace % gait.size()]])
