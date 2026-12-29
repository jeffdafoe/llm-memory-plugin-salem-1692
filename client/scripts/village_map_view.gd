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
## A pen note grows less on a touch screen than print does: it is large already.
const NOTE_TOUCH_SCALE := 1.15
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
const NAME_AIR := 3.0
const CELL := 64.0
## While a hand moves the map, what is written is worked out anew in each frame, unless that
## took longer than this (microseconds) the last time. Then it goes along until the hand lifts.
const WRITE_QUICKLY := 6000
## A note is at most this share of the sheet wide, with letters of at least this size.
const NOTE_SHARE := 0.55
const NOTE_LEAST := 15
## One turn of the wheel, and the largest size of a tile, in design px.
const ZOOM_STEP := 1.25
const LARGEST_TILE := 20
## A press that moves further than this drags the map.
const DRAG_START := 6

var name_font: Font = null
var note_font: Font = null
var pen_color := COLOR_PEN

## Draws the picture, behind the names: only that is worn, and not what is written on it.
var _ground: Control = null
var _worn: ShaderMaterial = null
var _picture: Texture2D = null
## Tiles: the north-west one, and how many.
var _land := Rect2i()
var _tile_size := 32
var _names: Array = []

## Design px for a tile, and where the land's north-west corner is in this control.
var _tile_px := 1.0
var _corner := Vector2.ZERO
## What is written now. A name: {text, rect, thing, size}. A note: {text, at, size, line} and
## `letters`, some rectangles that cover the slanted words closely.
var _written: Array = []
var _notes: Array = []
## The map lies otherwise than when that was worked out (_write).
var _stale := false
var _write_took := 0
var _hover := ""

## The hand on the map: where the button went down, where it was last, and whether it drags.
var _pressed_at := Vector2.INF
var _hand := Vector2.ZERO
var _dragging := false
## Fingers on the screen, index -> place in this control, and the span and the middle of
## the first two that the map shows now.
var _fingers := {}
var _span := 0.0
var _middle := Vector2.ZERO
var _pinch_moved := false


func _ready() -> void:
    clip_contents = true
    mouse_filter = Control.MOUSE_FILTER_STOP
    texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    _worn = ShaderMaterial.new()
    _worn.shader = load("res://scripts/worn_map.gdshader")
    _worn.set_shader_parameter("noise", load("res://assets/terrain/edge-noise.png"))
    _ground = Control.new()
    _ground.show_behind_parent = true
    _ground.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _ground.material = _worn
    _ground.draw.connect(_draw_ground)
    add_child(_ground)
    resized.connect(fit)
    mouse_exited.connect(func(): _set_hover(""))


## A map to show: the engine's list, and the picture of the whole land without numbers.
func set_map(list: Dictionary, picture: Texture2D) -> void:
    var land := Rect2i(int(list["first_x"]), int(list["first_y"]), int(list["map_w"]), int(list["map_h"]))
    _picture = picture
    _names = list["names"].filter(is_thing)
    _tile_size = int(list["tile_size"])
    # The same land can stay as the hand has zoomed and dragged it.
    var same: bool = land == _land
    _land = land
    if same:
        _move()
    else:
        fit()


func forget() -> void:
    _picture = null
    _land = Rect2i()
    _names = []
    _move()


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
    _tile_px = clampf(_tile_px * factor, least, maxf(least, OrientationGuard.text_size(LARGEST_TILE)))
    _corner = at - (at - _corner) * (_tile_px / before)
    _settle()


## Keep the land on the sheet: in the middle where it is smaller, else without a gap.
func _settle() -> void:
    var drawn := Vector2(_land.size) * _tile_px
    for axis in 2:
        var room: float = size[axis] - drawn[axis]
        _corner[axis] = room / 2.0 if room >= -0.01 else clampf(_corner[axis], room, 0.0)
    _move()


## The names are worked out once a frame, however often the map moves in it.
func _move() -> void:
    _stale = true
    queue_redraw()
    if _ground != null:
        _ground.queue_redraw()


## The tile at a point of this control: at the very edge, and past it, the last one there.
func tile_at(at: Vector2) -> Vector2i:
    var tile := _land.position + Vector2i(((at - _corner) / _tile_px).floor())
    return tile.clamp(_land.position, _land.end - Vector2i.ONE)


## Where some tiles are drawn.
func rect_of(area: Rect2) -> Rect2:
    return Rect2(_corner + (area.position - Vector2(_land.position)) * _tile_px, area.size * _tile_px)


## The middle of a tile in world pixels.
func world_of_tile(tile: Vector2i) -> Vector2:
    return (Vector2(tile) + Vector2(0.5, 0.5)) * _tile_size


## Whether an entry of the list has all that is read of it here. What has not is left out.
static func is_thing(entry) -> bool:
    if not (entry is Dictionary and entry.has("id") and entry.has("name") and entry.has("kind")):
        return false
    var numbers := func(where, keys: Array) -> bool:
        return where is Dictionary and keys.all(func(k): return where.get(k) is float or where.get(k) is int)
    if not numbers.call(entry.get("area"), ["x", "y", "w", "h"]):
        return false
    if entry.has("note") and not numbers.call(entry["note"], ["x", "y"]):
        return false
    var leads_to = entry.get("leads_to", [])
    return leads_to is Array and leads_to.all(func(to): return to is Dictionary)


static func area_of(thing: Dictionary) -> Rect2:
    var a: Dictionary = thing["area"]
    return Rect2(a["x"], a["y"], a["w"], a["h"])


## The middle of a thing's tiles in world pixels.
func world_of_thing(thing: Dictionary) -> Vector2:
    return area_of(thing).get_center() * _tile_size


# --- the names ---

## Which names go first when there is not room for all: shops and public places, then
## homes, then wells and bridges, whose names say little. Of each the larger ones first.
static func ranked(names: Array) -> Array:
    var rank := func(n: Dictionary) -> int:
        if n["kind"] in ["well", "bridge"]:
            return 2
        return 1 if n.get("home", false) else 0
    var out := names.filter(func(n): return str(n.get("kind", "")) in ["building", "place", "well", "bridge"] and str(n.get("name", "")) != "")
    out.sort_custom(func(a, b):
        var ra: int = rank.call(a)
        var rb: int = rank.call(b)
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
    var began := Time.get_ticks_usec()
    _stale = false
    _written = []
    _notes = []
    if name_font == null or note_font == null or not _land.has_area():
        return
    var sheet := Rect2(Vector2.ZERO, size)
    # Neither a name nor a note covers another house.
    var houses: Array[Rect2] = []
    # Where the names of houses and places would like to be, and what it costs a note to be
    # there: the name of a shop is wanted more than that of a home.
    var wanted: Array = []
    for thing in _names:
        var own := rect_of(area_of(thing))
        if not own.grow(60.0).intersects(sheet):
            continue
        if thing.get("kind") == "building":
            houses.append(own)
        if thing.get("kind") in ["building", "place"]:
            wanted.append([own.grow_individual(34.0, 0.0, 34.0, 20.0), 40.0 if thing.get("home", false) else 120.0])
    _write_notes(sheet, houses, wanted)
    # What a name must not lie on. A house stands in the way of all names but its own.
    var taken := {}
    for house in houses:
        _take(taken, house)
    for note in _notes:
        for piece in note["letters"]:
            _take(taken, piece)
        for point in note["line"]:
            _take(taken, Rect2(point, Vector2.ZERO).grow(2.0))
    var px := OrientationGuard.text_size(NAME_SIZE)
    for thing in ranked(_names):
        var own := rect_of(area_of(thing))
        if not own.intersects(sheet):
            continue
        var text := str(thing["name"])
        var room := name_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px)
        for corner in _places_for_name(own, room):
            var rect := Rect2(corner, room)
            if not sheet.encloses(rect):
                continue
            if _is_taken(taken, rect.grow_individual(NAME_AIR, -2.0, NAME_AIR, -2.0), own):
                continue
            _take(taken, rect)
            _written.append({"text": text, "rect": rect, "thing": thing, "size": px, "from": own.get_center()})
            break
    _write_took = Time.get_ticks_usec() - began


## The rectangles that are taken, sorted into squares of CELL design px, so that a large
## village need not compare each name with all the others.
static func _take(taken: Dictionary, rect: Rect2) -> void:
    for cell in _cells(rect):
        if not taken.has(cell):
            taken[cell] = []
        taken[cell].append(rect)


static func _is_taken(taken: Dictionary, rect: Rect2, but: Rect2) -> bool:
    for cell in _cells(rect):
        for other in taken.get(cell, []):
            if other != but and other.intersects(rect):
                return true
    return false


static func _cells(rect: Rect2) -> Array[Vector2i]:
    var out: Array[Vector2i] = []
    var first := Vector2i((rect.position / CELL).floor())
    var last := Vector2i((rect.end / CELL).floor())
    for y in range(first.y, last.y + 1):
        for x in range(first.x, last.x + 1):
            out.append(Vector2i(x, y))
    return out


## The map has moved under what is written on it: each name goes with its thing, and each
## note with the end of its road.
func _carry() -> void:
    for w in _written:
        w["rect"].position += rect_of(area_of(w["thing"])).get_center() - w["from"]
        w["from"] = rect_of(area_of(w["thing"])).get_center()
    for note in _notes:
        var way: Vector2 = _corner + note["on_land"] * _tile_px - note["line"][-1]
        note["at"] += way
        note["line"] = Transform2D(0.0, way) * note["line"]


## Where a name can stand at its thing, the best first: under it, over it, beside it, then
## under and over it but moved to one side.
static func _places_for_name(own: Rect2, room: Vector2) -> Array[Vector2]:
    var middle := own.get_center()
    var under := own.end.y + NAME_GAP - 1.0
    var over := own.position.y - room.y - NAME_GAP + 1.0
    var left := own.end.x - room.x
    return [
        Vector2(middle.x - room.x / 2.0, under), Vector2(middle.x - room.x / 2.0, over),
        Vector2(own.end.x + NAME_GAP + 2.0, middle.y - room.y / 2.0),
        Vector2(own.position.x - room.x - NAME_GAP - 2.0, middle.y - room.y / 2.0),
        Vector2(own.position.x, under), Vector2(left, under), Vector2(own.position.x, over), Vector2(left, over)]


func _write_notes(sheet: Rect2, houses: Array[Rect2], wanted: Array) -> void:
    var inside := sheet.grow(-NOTE_MARGIN)
    var signs := []
    for thing in _names:
        if thing.get("kind") != "sign" or not thing.has("note") or note_text(thing) == "":
            continue
        var tile: Dictionary = thing["note"]
        var end := rect_of(Rect2(tile["x"], tile["y"], 1, 1)).get_center()
        if sheet.grow(_tile_px * 2.0).has_point(end):
            # The road ends at the edge of the sheet. The line meets it a little further in.
            signs.append([note_text(thing), end.clamp(inside.position, inside.end)])
    for i in signs.size():
        var others: Array[Vector2] = []
        for j in signs.size():
            if j != i:
                others.append(signs[j][1])
        var note := _place_note(signs[i][0], signs[i][1], inside, others, houses, wanted)
        if not note.is_empty():
            _notes.append(note)


## A pen note for the road that ends at a point, slanted, with a line of the same pen to
## that road: two roads can leave close together. Of the places round the end of the road
## it takes the cheapest. The dearest faults are to lie on another note, and a line that
## crosses another one or passes the end of another road, because that would show a wrong way.
func _place_note(text: String, end: Vector2, inside: Rect2, others: Array[Vector2], houses: Array[Rect2], wanted: Array) -> Dictionary:
    # A sign can lead to six villages: then smaller letters, and at last not all of them.
    var px := OrientationGuard.text_size(NOTE_SIZE, NOTE_TOUCH_SCALE)
    var room := inside.size.x * NOTE_SHARE
    var wide := note_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x
    if wide > room:
        px = clampi(int(px * room / wide), mini(NOTE_LEAST, px), px)
    while text.length() > 4 and note_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x > room:
        text = text.left(-4).strip_edges() + "..."
    wide = note_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, px).x
    # The letters without the empty space that the font keeps over and under them.
    var letters := Rect2(0, -px * 0.62, wide, px * 0.80)
    var box: Rect2 = Transform2D(NOTE_SLANT, Vector2.ZERO) * letters
    var reach_of_it := Rect2(end, Vector2.ZERO).grow_individual(box.size.x + NOTE_REACHES[-1], box.size.y + NOTE_REACHES[-1], box.size.x + NOTE_REACHES[-1], box.size.y + NOTE_REACHES[-1])
    houses = houses.filter(func(house): return house.intersects(reach_of_it))
    wanted = wanted.filter(func(name): return name[0].intersects(reach_of_it))
    var best := {}
    var least := INF
    for reach in NOTE_REACHES:
        for i in 24:
            var way := Vector2.from_angle(TAU * i / 24.0)
            var middle: Vector2 = end + way * reach + (box.size / 2.0) * way
            var corner := (middle - box.size / 2.0).clamp(inside.position, (inside.end - box.size).max(inside.position))
            var place := Transform2D(NOTE_SLANT, corner - box.position)
            var line := _pen_line(place, letters, end)
            var long := line[0].distance_to(end)
            if long < LINE_LEAST:
                continue
            var cost := absf(long - LINE_LENGTH)
            var pieces := _pieces(place, letters)
            for other in others:
                for piece in pieces:
                    if piece.grow(6.0).has_point(other):
                        cost += 1000.0
                if Geometry2D.get_closest_point_to_segment(other, line[0], end).distance_to(other) < 10.0:
                    cost += 600.0
            for note in _notes:
                if note["bounds"].grow(6.0).intersects(Rect2(corner, box.size)):
                    for piece in pieces:
                        for other in note["letters"]:
                            if piece.grow(4.0).intersects(other):
                                cost += 1000.0
                for piece in note["letters"]:
                    for point in line:
                        if piece.has_point(point):
                            cost += 500.0
                for piece in pieces:
                    for point in note["line"]:
                        if piece.has_point(point):
                            cost += 500.0
                if Geometry2D.segment_intersects_segment(line[0], end, note["line"][0], note["line"][-1]) != null:
                    cost += 1000.0
            if cost >= least:
                continue
            for house in houses:
                for piece in pieces:
                    if piece.intersects(house):
                        cost += 100.0
            for name in wanted:
                if pieces.any(func(piece): return piece.intersects(name[0])):
                    cost += name[1]
            if cost < least:
                least = cost
                best = {"text": text, "at": place.origin, "size": px, "bounds": Rect2(corner, box.size), "letters": pieces, "line": line,
                    "on_land": (end - _corner) / _tile_px}
    return best


## The slanted words as a few upright rectangles: one round all of them has empty corners.
static func _pieces(place: Transform2D, letters: Rect2) -> Array[Rect2]:
    var out: Array[Rect2] = []
    var count := clampi(ceili(letters.size.x / 40.0), 1, 8)
    var wide := letters.size.x / count
    for i in count:
        out.append(place * Rect2(letters.position + Vector2(i * wide, 0), Vector2(wide, letters.size.y)))
    return out


## From the letters of a note to the end of its road, a little bent, as a hand draws it.
func _pen_line(place: Transform2D, letters: Rect2, end: Vector2) -> PackedVector2Array:
    var near := (place.affine_inverse() * end).clamp(letters.position, letters.end)
    # Not from the very corner of the first or the last letter.
    var side := minf(12.0, letters.size.x / 2.0)
    near.x = clampf(near.x, letters.position.x + side, letters.end.x - side)
    var from: Vector2 = place * near
    from += (end - from).limit_length(4.0)
    var bend: Vector2 = (from + end) / 2.0 + (end - from).orthogonal() * 0.16
    var line: PackedVector2Array = []
    for i in 13:
        var t := i / 12.0
        line.append(from.lerp(bend, t).lerp(bend.lerp(end, t), t))
    return line


func _draw() -> void:
    if _stale:
        if _write_took > WRITE_QUICKLY and (_dragging or _fingers.size() >= 2) and _pressed_at.is_finite():
            _carry()
        else:
            _write()
    if _picture == null:
        return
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
        draw_polyline(PackedVector2Array([tip + back.rotated(0.5), tip, tip + back.rotated(-0.42)]), pen_color, PEN_WIDTH, true)
        draw_set_transform(n["at"], NOTE_SLANT)
        draw_string(note_font, Vector2.ZERO, n["text"], HORIZONTAL_ALIGNMENT_LEFT, -1, n["size"], pen_color)
    draw_set_transform(Vector2.ZERO)


func _draw_ground() -> void:
    if _picture == null:
        return
    var land := rect_of(Rect2(_land))
    _worn.set_shader_parameter("land", Vector4(land.position.x, land.position.y, land.size.x, land.size.y))
    _worn.set_shader_parameter("sheet", size)
    _ground.draw_texture_rect(_picture, land, false)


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
                _hand = event.position
                _dragging = false
            else:
                var tapped := _pressed_at.is_finite() and not _dragging
                _pressed_at = Vector2.INF
                _dragging = false
                _move()
                if tapped:
                    _press(event.position)
        accept_event()
    elif event is InputEventMagnifyGesture:
        zoom(event.position, event.factor)
        accept_event()
    elif event is InputEventMouseMotion:
        # A finger is a mouse too: the first of two that pinch does not also drag.
        if _pressed_at.is_finite() and _fingers.size() < 2:
            if event.position.distance_to(_pressed_at) > OrientationGuard.text_size(DRAG_START):
                _dragging = true
            if _dragging:
                _corner += event.position - _hand
                _settle()
        elif not _pressed_at.is_finite():
            _set_hover(str(_thing_at(event.position).get("id", "")))
        _hand = event.position
        accept_event()


## Two fingers zoom and move the map, as in the village (camera.gd). The web build sends a
## pinch only as two streams of touches, and each finger's own way is measured from its last
## place, never from event.relative, which there can be the other finger's.
##
## A finger counts when it came down on the map, and then wherever it goes until it lifts.
func _input(event: InputEvent) -> void:
    if not is_visible_in_tree():
        return
    if event is InputEventScreenTouch:
        var at := _here(event.position)
        if event.pressed:
            if not Rect2(Vector2.ZERO, size).has_point(at):
                return
        elif not _fingers.has(event.index):
            return
        _follow_pinch()
        if event.pressed:
            _fingers[event.index] = at
        else:
            _fingers.erase(event.index)
        if _fingers.size() >= 2:
            # Not a tap any more, also when one of the two lifts first.
            _dragging = true
            _hold()
    elif event is InputEventScreenDrag and _fingers.has(event.index):
        _fingers[event.index] = _here(event.position)
        _pinch_moved = _fingers.size() >= 2


func _process(_delta: float) -> void:
    _follow_pinch()


## The window closed, or the page lost the focus: a finger or a button that lifts now is
## never told here.
func _notification(what: int) -> void:
    if what == NOTIFICATION_APPLICATION_FOCUS_OUT or what == NOTIFICATION_WM_WINDOW_FOCUS_OUT \
            or (what == NOTIFICATION_VISIBILITY_CHANGED and not is_visible_in_tree()):
        let_go()


func let_go() -> void:
    _fingers.clear()
    _pinch_moved = false
    _pressed_at = Vector2.INF
    _dragging = false


func _here(screen: Vector2) -> Vector2:
    return get_global_transform().affine_inverse() * screen


## Measure the two fingers as they are, without moving the map.
func _hold() -> void:
    _pinch_moved = false
    var at: Array = _fingers.values()
    _span = maxf((at[0] as Vector2).distance_to(at[1]), 40.0)
    _middle = (at[0] + at[1]) / 2.0


## Once a frame, not once an event: between the events of two fingers the span is wrong.
func _follow_pinch() -> void:
    if not _pinch_moved or _fingers.size() < 2:
        return
    var span := _span
    var middle := _middle
    _hold()
    _corner += _middle - middle
    zoom(_middle, _span / span)


func _press(at: Vector2) -> void:
    if _picture == null:
        return
    var thing := _thing_at(at)
    if not thing.is_empty():
        place_pressed.emit(world_of_thing(thing))
    elif rect_of(Rect2(_land)).grow(1.0).has_point(at):     # and not the bare paper round the land
        place_pressed.emit(world_of_tile(tile_at(at)))
