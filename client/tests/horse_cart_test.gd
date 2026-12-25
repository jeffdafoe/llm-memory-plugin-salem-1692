extends SceneTree

## Headless check of the generated HorseCartTable against its two sheets (LLM-1582): every
## picture lies on its sheet and has something on it, every view of the cart has the parts
## it needs, and every coat of the horse walks and stands in every view.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/horse_cart_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const SIDE := ["shadow", "far", "back", "front", "near"]        # with a wheel that turns
const ALONG := ["shadow", "back", "front"]                      # coming or going

var _failures := 0
var _checks := 0


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


## The cells of name, or [] and a failure when there are none.
func _cells(table: Dictionary, name: String) -> Array:
    var cells: Array = table.get(name, [])
    _check("%s is there" % name, cells.is_empty(), false)
    return cells


## Each frame is another picture: a wheel that turns, a leg that steps.
func _moves(table: Dictionary, name: String, frames: int) -> void:
    var seen := {}
    for cell in _cells(table, name):
        seen[str(cell.slice(0, 2))] = true
    _check("%s: %d pictures, no two the same" % [name, frames], seen.size(), frames)


func _run() -> void:
    _fits(HorseCartTable.CART, HorseCartTable.CART_SHEET)
    _fits(HorseCartTable.HORSE, HorseCartTable.HORSE_SHEET)
    for facing in ["south", "southwest", "west", "northwest", "north", "northeast", "east", "southeast"]:
        var drawn: String = HorseCartTable.MIRROR.get(facing, facing)
        for layer in (ALONG if drawn in ["south", "north"] else SIDE):
            _cells(HorseCartTable.CART, "%s-%s" % [drawn, layer])
        if not drawn in ["south", "north"]:                    # there the wheels stand on edge
            _moves(HorseCartTable.CART, drawn + "-front", HorseCartTable.TURNS)
            _moves(HorseCartTable.CART, drawn + "-back", HorseCartTable.TURNS)
        _check("%s: places for four goods" % facing, HorseCartTable.SPOTS.get(drawn, []).size(), 4)
        _check("%s: a place for the horse" % facing, HorseCartTable.HITCH.has(drawn), true)
    _check("mirrored views", [HorseCartTable.MIRROR.get("east"), HorseCartTable.MIRROR.get("southeast"), HorseCartTable.MIRROR.get("northeast")], ["west", "southwest", "northwest"])
    for load in ["basket", "keg", "sack", "bundle", "crate"]:
        _cells(HorseCartTable.CART, "load-" + load)
    _cells(HorseCartTable.CART, "post")
    for coat in ["bay", "dun", "grey"]:
        for wear in ["halter", "harness"]:
            for facing in ["east", "south", "north"]:
                var name := "%s-%s-%s-" % [coat, wear, facing]
                _check(name + "walk", _cells(HorseCartTable.HORSE, name + "walk").size(), HorseCartTable.WALK)
                _check(name + "still", HorseCartTable.HORSE.get(name + "still", []).size() > 1, true)
    print("\n[horse_cart_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _fits(cells: Dictionary, sheet_path: String) -> void:
    var picture := load(sheet_path) as Texture2D
    _check("%s loads" % sheet_path, picture != null, true)
    if picture == null:
        return
    var sheet: Image = picture.get_image()
    var all := Rect2i(Vector2i.ZERO, sheet.get_size())
    for name in cells:
        for cell in cells[name]:
            var at := Rect2i(cell[0], cell[1], cell[2], cell[3])
            var on: bool = at.has_area() and all.encloses(at)
            _check("%s lies on its sheet" % name, on, true)
            if on:
                _check("%s is not empty" % name, sheet.get_region(at).is_invisible(), false)
