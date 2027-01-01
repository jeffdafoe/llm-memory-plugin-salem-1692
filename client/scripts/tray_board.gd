extends Control
## Draws the chymist's tray (LLM-1702) and says which square was pressed. The rules are
## tray.gd, the window around it is tray_panel.gd.
##
## What goes on for a moment (a tile that comes down, a full line that goes, a tile that does
## not match) is in _moments and is over by itself. Nothing waits for it: the tray itself is
## always as it is now, so a quick player is never held up.

const Tray := preload("res://scripts/tray.gd")

const ART := "res://assets/tray/"
## Of the sheet of tiles (tools/tray-art/pack.py).
const TILE := 128
const ACROSS := 8
const POT := Vector2(280, 256)
## The frame of the painting, in its px, with the shadow it throws on the plate.
const FRAME_EDGE := 44.0
## The frame around the squares, as a share of a square.
const RIM := 0.36

const LAND_FOR := 0.16
const GO_FOR := 0.5
const NO_FOR := 0.9
const COLOR_LINE := Color(0.03, 0.02, 0.01, 0.75)
const COLOR_EDGE := Color(1.0, 0.9, 0.7, 0.09)
const COLOR_FITS := Color(1.0, 0.95, 0.82, 0.62)
const COLOR_TAKE := Color(1.0, 0.95, 0.82)
const COLOR_TAKE_UNDER := Color(0.1, 0.06, 0.04, 0.92)
const COLOR_NO := Color(1.0, 0.42, 0.24)

signal pressed(cell: int)

var tray: Tray = null
## Mark every square where the next tile fits, and for a skull every tile that it can take.
var hints := true

## Loaded when the game opens, not with the village: the art is a file of its own.
static var _art := {}
## {kind, cell, tile, left}: kind "land", "go" or "no".
var _moments: Array[Dictionary] = []


func _ready() -> void:
    texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    mouse_filter = Control.MOUSE_FILTER_STOP
    set_process(false)


static func art(name: String) -> Texture2D:
    if not _art.has(name):
        _art[name] = load(ART + name + ".webp")
    return _art[name]


static func forget_art() -> void:
    _art.clear()


## A picture of one tile, for what is not the board.
static func picture(tile: int) -> AtlasTexture:
    var out := AtlasTexture.new()
    out.atlas = art("tiles")
    out.region = _region(tile)
    return out


## The crucible with so many tiles in it; Tray.COALS + 1 is the cracked one.
static func crucible(full: int) -> AtlasTexture:
    var out := AtlasTexture.new()
    out.atlas = art("pots")
    out.region = Rect2(Vector2(POT.x * full, 0), POT)
    return out


static func _region(tile: int) -> Rect2:
    return Rect2(tile % ACROSS * TILE, tile / ACROSS * TILE, TILE, TILE)


## The size of the whole tray for squares of this many px.
static func size_for(square: float) -> Vector2:
    return (Vector2(Tray.COLS, Tray.ROWS) + Vector2.ONE * RIM * 2.0) * square


func square() -> float:
    return size.x / (Tray.COLS + RIM * 2.0)


func place_of(cell: int) -> Rect2:
    var s := square()
    return Rect2(Vector2(cell % Tray.COLS + RIM, cell / Tray.COLS + RIM) * s, Vector2.ONE * s)


## The square under a point, or -1.
func cell_at(at: Vector2) -> int:
    var p := at / square() - Vector2.ONE * RIM
    if p.x < 0 or p.y < 0 or p.x >= Tray.COLS or p.y >= Tray.ROWS:
        return -1
    return int(p.y) * Tray.COLS + int(p.x)


func _gui_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        accept_event()
        var cell := cell_at(event.position)
        if cell >= 0:
            pressed.emit(cell)


## A tray that has nothing to do with the one before.
func show_tray(which: Tray) -> void:
    tray = which
    _moments.clear()
    queue_redraw()


func laid(cell: int, done: Tray.Laid) -> void:
    if done.tile == Tray.SKULL:
        _moment("go", cell, done.taken, GO_FOR)
    elif done.cleared.is_empty():
        _moment("land", cell, done.tile, LAND_FOR)
    for at: int in done.cleared:
        _moment("go", at, done.cleared[at], GO_FOR)
    queue_redraw()


## Marks the tiles that the next one does not match, or a square where it cannot go.
func refuse(cells: Array[int]) -> void:
    _moments = _moments.filter(func(m: Dictionary) -> bool: return m["kind"] != "no")
    for cell in cells:
        _moment("no", cell, Tray.NONE, NO_FOR)


func _moment(kind: String, cell: int, tile: int, time: float) -> void:
    _moments.append({"kind": kind, "cell": cell, "tile": tile, "left": time})
    set_process(true)


func _process(delta: float) -> void:
    for m in _moments:
        m["left"] -= delta
    _moments = _moments.filter(func(m: Dictionary) -> bool: return m["left"] > 0.0)
    set_process(not _moments.is_empty())
    queue_redraw()


func _draw() -> void:
    if tray == null:
        return
    var s := square()
    var inside := Rect2(place_of(0).position, Vector2(Tray.COLS, Tray.ROWS) * s)
    _draw_frame(inside)
    draw_texture_rect(art("plate-dark"), inside, false)
    var day := art("plate-bright")
    var part := day.get_size() / Vector2(Tray.COLS, Tray.ROWS)
    for cell in Tray.CELLS:
        var at := place_of(cell)
        if tray.bright[cell]:
            draw_texture_rect_region(day, at, Rect2(Vector2(cell % Tray.COLS, cell / Tray.COLS) * part, part))
        draw_rect(at.grow(-1.0), COLOR_EDGE, false, 1.0)
        draw_rect(at, COLOR_LINE, false, 1.0)
    var landing := {}
    for m in _moments:
        if m["kind"] == "land":
            landing[m["cell"]] = m["left"] / LAND_FOR
    for cell in Tray.CELLS:
        if tray.tiles[cell] != Tray.NONE:
            var high: float = landing.get(cell, 0.0)
            _draw_tile(tray.tiles[cell], place_of(cell), 1.0 + 0.3 * high, 1.0 - 0.5 * high)
        if hints and tray.why(cell) == Tray.Why.OK:
            _draw_mark(place_of(cell))
    for m in _moments:
        var at := place_of(m["cell"])
        if m["kind"] == "go":
            var left: float = m["left"] / GO_FOR
            _draw_tile(m["tile"], at, 0.4 + 0.6 * left, left)
        elif m["kind"] == "no":
            draw_rect(at.grow(-s * 0.03), Color(COLOR_NO, minf(1.0, m["left"] / NO_FOR * 2.0)), false, maxf(2.0, s * 0.06))


## A dot on an empty square. For a skull a cross in the corner of a tile: its sign stays clear.
func _draw_mark(at: Rect2) -> void:
    var s := at.size.x
    if tray.next != Tray.SKULL:
        draw_circle(at.get_center(), s * 0.13, COLOR_FITS)
        return
    var middle := at.position + Vector2(0.81, 0.19) * s
    draw_circle(middle, s * 0.17, COLOR_TAKE_UNDER, true, -1.0, true)
    for arm: Vector2 in [Vector2(1, 1), Vector2(1, -1)]:
        draw_line(middle - arm * s * 0.07, middle + arm * s * 0.07, COLOR_TAKE, maxf(2.0, s * 0.045), true)


## The oak round the plate, from the painting of the whole tray: its corners as they are, its
## sides stretched.
func _draw_frame(inside: Rect2) -> void:
    var all := art("frame")
    var whole := Rect2(Vector2.ZERO, size)
    var from := [0.0, FRAME_EDGE, all.get_width() - FRAME_EDGE, all.get_width()]
    var down := [0.0, FRAME_EDGE, all.get_height() - FRAME_EDGE, all.get_height()]
    var to_x := [0.0, inside.position.x, inside.end.x, whole.end.x]
    var to_y := [0.0, inside.position.y, inside.end.y, whole.end.y]
    for y in 3:
        for x in 3:
            if x == 1 and y == 1:
                continue
            draw_texture_rect_region(all, Rect2(to_x[x], to_y[y], to_x[x + 1] - to_x[x], to_y[y + 1] - to_y[y]),
                Rect2(from[x], down[y], from[x + 1] - from[x], down[y + 1] - down[y]))


func _draw_tile(tile: int, at: Rect2, scale_by: float, seen: float) -> void:
    var half := at.size * 0.47 * scale_by
    var where := Rect2(at.get_center() - half, half * 2.0)
    draw_rect(Rect2(where.position + Vector2(1.5, 2.5), where.size).grow(-at.size.x * 0.03), Color(0, 0, 0, 0.35 * seen))
    draw_texture_rect_region(art("tiles"), where, _region(tile), Color(1, 1, 1, seen))
