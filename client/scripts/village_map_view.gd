extends Control
## The village's map as it lies in its window (LLM-1615): the engine's picture, the names
## over it, and the pen notes where a road leaves for another village. It can be zoomed and
## dragged. A press on it gives the tile there, or the middle of the named thing.
##
## It knows nothing of requests: village_map_panel.gd gives it a list and a picture.

## Somebody pressed a place. In world pixels.
signal place_pressed(world_pos: Vector2)

const COLOR_INK := Color(0.17, 0.11, 0.06)
const COLOR_HALO := Color(0.95, 0.90, 0.78, 0.85)
const COLOR_PEN := Color(0.13, 0.16, 0.36)
## Design px.
const NAME_SIZE := 13
const HOVER_COLOR := Color(0.55, 0.13, 0.07)
const NOTE_SIZE := 27
## How the pen notes slant, in radians: up to the right.
const NOTE_SLANT := -0.10
## How far a note stands from the end of its road, and from the edge of the sheet.
const NOTE_REACHES := [30.0, 45.0, 60.0, 80.0, 110.0]
const NOTE_MARGIN := 8.0
## The best length for the line from a note to its road, and the shortest that reads as one.
const LINE_LENGTH := 46.0
const LINE_LEAST := 26.0
const ARROW := 7.0
const PEN_WIDTH := 1.6
## From a name to the thing it names, and between two names.
const NAME_GAP := 2.0
const NAME_AIR := Vector2(3.0, 0.0)
## One turn of the wheel, and the largest size of a tile, in design px.
const ZOOM_STEP := 1.25
const LARGEST_TILE := 20.0
## A press that moves further than this drags the map.
const DRAG_START := 6.0

var name_font: Font = null
var note_font: Font = null
var pen_color := COLOR_PEN

var _picture: Texture2D = null
## Tiles: the north-west one, and how many.
var _land := Rect2i()
var _tile_size := 32
var _names: Array = []

## Design px for a tile, and where the land's north-west corner is in this control.
var _tile_px := 1.0
var _corner := Vector2.ZERO
## What is written now: {text, at, rect, thing, size, small}.
var _written: Array = []
var _notes: Array = []
var _hover := ""

var _pressed_at := Vector2.INF
var _dragging := false


func _ready() -> void:
    clip_contents = true
    mouse_filter = Control.MOUSE_FILTER_STOP
    texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    resized.connect(fit)
    mouse_exited.connect(func(): _set_hover(""))


## A map to show: the engine's list, and the picture of the whole land without numbers.
func set_map(list: Dictionary, picture: Texture2D) -> void:
    var land := Rect2i(int(list["first_x"]), int(list["first_y"]), int(list["map_w"]), int(list["map_h"]))
    _picture = picture
    _names = list.get("names", [])
    _tile_size = int(list["tile_size"])
    var same: bool = land == _land
    _land = land
    if same:
        _write()
    else:
        fit()


# --- where is what ---

## Design px for a tile when the whole land is in sight.
func fit_tile_px() -> float:
    if not _land.has_area() or size.x <= 0.0 or size.y <= 0.0:
        return 1.0
    return minf(size.x / _land.size.x, size.y / _land.size.y)


func fit() -> void:
    _tile_px = fit_tile_px()
    _settle()


## Zoom by a factor, with what lies under `at` staying there.
func zoom(at: Vector2, factor: float) -> void:
    var least := fit_tile_px()
    var before := _tile_px
    _tile_px = clampf(_tile_px * factor, least, maxf(least, LARGEST_TILE))
    _corner = at - (at - _corner) * (_tile_px / before)
    _settle()


## Keep the land on the sheet: in the middle where it is smaller, else without a gap.
func _settle() -> void:
    var drawn := Vector2(_land.size) * _tile_px
    for axis in 2:
        var room: float = size[axis] - drawn[axis]
        _corner[axis] = room / 2.0 if room >= -0.01 else clampf(_corner[axis], room, 0.0)
    _write()


## The tile at a point of this control. Off the land it is a tile that the land has not.
func tile_at(at: Vector2) -> Vector2i:
    return _land.position + Vector2i(((at - _corner) / _tile_px).floor())


## Where some tiles are drawn.
func rect_of(area: Rect2) -> Rect2:
    return Rect2(_corner + (area.position - Vector2(_land.position)) * _tile_px, area.size * _tile_px)


## The middle of a tile in world pixels.
func world_of_tile(tile: Vector2i) -> Vector2:
    return (Vector2(tile) + Vector2(0.5, 0.5)) * _tile_size


static func area_of(thing: Dictionary) -> Rect2:
    var a: Dictionary = thing["area"]
    return Rect2(a["x"], a["y"], a["w"], a["h"])


## The middle of a thing's tiles in world pixels.
func world_of_thing(thing: Dictionary) -> Vector2:
    return area_of(thing).get_center() * _tile_size


# --- the names ---

## Which names go first when there is not room for all: houses and places, the larger
## before the smaller, then wells and bridges, whose names say little.
static func ranked(names: Array) -> Array:
    var out := names.filter(func(n): return str(n.get("kind", "")) in ["building", "place", "well", "bridge"] and str(n.get("name", "")) != "")
    out.sort_custom(func(a, b):
        var ra := 1 if a["kind"] in ["well", "bridge"] else 0
        var rb := 1 if b["kind"] in ["well", "bridge"] else 0
        if ra != rb:
            return ra < rb
        var sa: float = area_of(a).get_area()
        var sb: float = area_of(b).get_area()
        if sa != sb:
            return sa > sb
        return str(a["id"]) < str(b["id"]))
    return out


## What stands on the map at the end of a road: "to Beverly, Ipswich (closed)". Empty when
## no village there has a name.
static func note_text(sign: Dictionary) -> String:
    var words: PackedStringArray = []
    for to in sign.get("leads_to", []):
        var village := str(to.get("name", ""))
        if village != "":
            words.append(village if to.get("open", false) else village + " (closed)")
    return "to " + ", ".join(words) if not words.is_empty() else ""


## Works out what is written where, for the size and the place of the map now.
func _write() -> void:
    _written = []
    _notes = []
    queue_redraw()
    if name_font == null or not _land.has_area():
        return
    var sheet := Rect2(Vector2.ZERO, size)
    var taken: Array[Rect2] = []
    # Neither a name nor a note covers another house.
    var houses: Array[Rect2] = []
    for thing in _names:
        if thing.get("kind") == "building":
            houses.append(rect_of(area_of(thing)))
    for thing in _names:
        if thing.get("kind") == "sign" and thing.has("note") and note_text(thing) != "":
            var note := _place_note(note_text(thing), thing["note"], sheet, taken, houses)
            if not note.is_empty():
                _notes.append(note)
                taken.append(note["bounds"])
                for point in note["line"]:
                    taken.append(Rect2(point, Vector2.ZERO).grow(2.0))
    var px := OrientationGuard.text_size(NAME_SIZE)
    for thing in ranked(_names):
        var own := rect_of(area_of(thing))
        if not own.intersects(sheet):
            continue
        var text := str(thing["name"])
        var room := name_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px)
        var middle := own.get_center()
        for corner in [
                Vector2(middle.x - room.x / 2.0, own.end.y + NAME_GAP - 1),
                Vector2(middle.x - room.x / 2.0, own.position.y - room.y - NAME_GAP + 1),
                Vector2(own.end.x + NAME_GAP + 2, middle.y - room.y / 2.0),
                Vector2(own.position.x - room.x - NAME_GAP - 2, middle.y - room.y / 2.0)]:
            var rect := Rect2(corner, room)
            if not sheet.encloses(rect):
                continue
            var bumps := func(other: Rect2) -> bool: return other.intersects(rect.grow_individual(NAME_AIR.x, -2, NAME_AIR.x, -2))
            if taken.any(bumps) or houses.any(func(h): return h != own and bumps.call(h)):
                continue
            taken.append(rect)
            _written.append({"text": text, "rect": rect, "thing": thing, "size": px})
            break


## A pen note for the road that leaves at a tile, slanted, with a line of the same pen to
## that road: two roads can leave close together. Of the places round the end of the road
## it takes the nearest that is free of what is in `taken` and of the houses.
func _place_note(text: String, tile: Dictionary, sheet: Rect2, taken: Array[Rect2], houses: Array[Rect2]) -> Dictionary:
    var end := rect_of(Rect2(tile["x"], tile["y"], 1, 1)).get_center()
    if not sheet.grow(_tile_px * 2.0).has_point(end):
        return {}
    # The road ends at the edge of the sheet. The line meets it a little further in.
    var inside := sheet.grow(-NOTE_MARGIN)
    end = end.clamp(inside.position, inside.end)
    var px := OrientationGuard.text_size(NOTE_SIZE)
    var wide := note_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x
    # The letters without the empty space that the font keeps over and under them.
    var letters := Rect2(0, -px * 0.62, wide, px * 0.80)
    var turn := Transform2D(NOTE_SLANT, Vector2.ZERO)
    var box: Rect2 = turn * letters
    var best := {}
    var least := INF
    for reach in NOTE_REACHES:
        for i in 24:
            var way := Vector2.from_angle(TAU * i / 24.0)
            var middle: Vector2 = end + way * reach + (box.size / 2.0) * way
            var at := Rect2(middle - box.size / 2.0, box.size)
            at.position = at.position.clamp(inside.position, (inside.end - box.size).max(inside.position))
            var origin := at.position - box.position
            var line := _pen_line(Transform2D(NOTE_SLANT, origin), letters, end)
            var long := line[0].distance_to(end)
            if long < LINE_LEAST:
                continue
            var cost := absf(long - LINE_LENGTH)
            for other in taken:
                if at.intersects(other.grow(4.0)):
                    cost += 1000.0
                for point in line:
                    if other.has_point(point):
                        cost += 200.0
            for house in houses:
                if at.intersects(house):
                    cost += 100.0
            if cost < least:
                least = cost
                best = {"text": text, "at": origin, "size": px, "bounds": at, "line": line}
    return best


## From the letters of a note to the end of its road, a little bent, as a hand draws it.
func _pen_line(place: Transform2D, letters: Rect2, end: Vector2) -> PackedVector2Array:
    var near := (place.affine_inverse() * end).clamp(letters.position, letters.end)
    # Not from the very corner of the first or the last letter.
    near.x = clampf(near.x, letters.position.x + minf(12.0, letters.size.x / 2.0), letters.end.x - minf(12.0, letters.size.x / 2.0))
    var from: Vector2 = place * near
    from += (end - from).limit_length(4.0)
    var bend: Vector2 = (from + end) / 2.0 + (end - from).orthogonal() * 0.16
    var line: PackedVector2Array = []
    for i in 13:
        var t := i / 12.0
        line.append(from.lerp(bend, t).lerp(bend.lerp(end, t), t))
    return line


func _draw() -> void:
    if _picture == null:
        return
    draw_texture_rect(_picture, Rect2(_corner, Vector2(_land.size) * _tile_px), false)
    for w in _written:
        var base: Vector2 = w["rect"].position + Vector2(0, name_font.get_ascent(w["size"]))
        var ink := HOVER_COLOR if _hover == str(w["thing"]["id"]) else COLOR_INK
        draw_string_outline(name_font, base, w["text"], HORIZONTAL_ALIGNMENT_LEFT, -1, w["size"], 5, COLOR_HALO)
        draw_string(name_font, base, w["text"], HORIZONTAL_ALIGNMENT_LEFT, -1, w["size"], ink)
    for n in _notes:
        draw_set_transform(Vector2.ZERO)
        var line: PackedVector2Array = n["line"]
        draw_polyline(line, pen_color, PEN_WIDTH, true)
        var tip := line[-1]
        var back := (line[-3] - tip).normalized() * OrientationGuard.text_size(ARROW)
        draw_polyline([tip + back.rotated(0.5), tip, tip + back.rotated(-0.42)], pen_color, PEN_WIDTH, true)
        draw_set_transform(n["at"], NOTE_SLANT)
        draw_string(note_font, Vector2.ZERO, n["text"], HORIZONTAL_ALIGNMENT_LEFT, -1, n["size"], pen_color)
    draw_set_transform(Vector2.ZERO)


# --- the hand on it ---

## The thing whose name or tiles are at a point.
func _thing_at(at: Vector2) -> Dictionary:
    for w in _written:
        if w["rect"].has_point(at):
            return w["thing"]
    return {}


func _set_hover(id: String) -> void:
    if id != _hover:
        _hover = id
        queue_redraw()
    mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if id != "" else Control.CURSOR_ARROW


func _gui_input(event: InputEvent) -> void:
    if event is InputEventMouseButton:
        if event.pressed and event.button_index == MOUSE_BUTTON_WHEEL_UP:
            zoom(event.position, ZOOM_STEP)
        elif event.pressed and event.button_index == MOUSE_BUTTON_WHEEL_DOWN:
            zoom(event.position, 1.0 / ZOOM_STEP)
        elif event.button_index == MOUSE_BUTTON_LEFT:
            if event.pressed:
                _pressed_at = event.position
                _dragging = false
            else:
                var tapped := _pressed_at.is_finite() and not _dragging
                _pressed_at = Vector2.INF
                if tapped:
                    _press(event.position)
        accept_event()
    elif event is InputEventMouseMotion:
        if _pressed_at.is_finite():
            if not _dragging and event.position.distance_to(_pressed_at) > DRAG_START:
                _dragging = true
            if _dragging:
                _corner += event.relative
                _settle()
        else:
            _set_hover(str(_thing_at(event.position).get("id", "")))
        accept_event()


func _press(at: Vector2) -> void:
    var thing := _thing_at(at)
    if not thing.is_empty():
        place_pressed.emit(world_of_thing(thing))
        return
    var tile := tile_at(at)
    if _land.has_point(tile):
        place_pressed.emit(world_of_tile(tile))
