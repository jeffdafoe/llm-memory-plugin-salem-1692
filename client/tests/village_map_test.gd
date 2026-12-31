extends SceneTree

## Headless harness for the village's map (LLM-1615): the window (village_map_panel.gd), the
## map in it (village_map_view.gd), and the way from the pack to the camera (main.gd).
##
## Covers: a press on each corner and edge gives that tile, with the whole map in sight and
## zoomed, for a village whose land does not begin at (0,0) and for one that has grown; a
## press on a name; a drag, a wheel and two fingers; the list first and the picture only
## when it is new, and both again when they do not belong together; answers that are late,
## broken or refused; how it closes; the notes at the ends of roads; the order of the names.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/village_map_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_a_press_on_every_edge",
    "_test_the_tile_is_the_engines",
    "_test_zoom_keeps_the_place_and_the_edges",
    "_test_a_name_goes_to_the_middle_of_its_area",
    "_test_a_drag_is_no_press",
    "_test_two_fingers",
    "_test_a_finger_beside_the_map",
    "_test_a_pinch_that_is_broken_off",
    "_test_bare_paper_is_no_place",
    "_test_the_picture_only_when_it_is_new",
    "_test_a_village_that_has_grown",
    "_test_list_and_picture_belong_together",
    "_test_no_map_to_be_had",
    "_test_nobody_who_may_not_have_it",
    "_test_broken_entries_are_left_out",
    "_test_an_old_answer_is_dropped",
    "_test_closing_ends_the_request",
    "_test_forget",
    "_test_how_it_closes",
    "_test_the_torn_sheet",
    "_test_the_scale_of_the_picture",
    "_test_headers",
    "_test_note_words",
    "_test_notes_of_roads_that_are_close",
    "_test_a_long_note_stays_on_the_sheet",
    "_test_the_order_of_names",
    "_test_names_are_plain_text",
    "_test_names_go_along_with_the_hand",
    "_test_the_pack_opens_it",
    "_test_a_place_moves_the_camera",
]

## A village of 104 x 80 tiles, whose land begins west and north of world (0,0). Smaller ones
## fill the sheet with tiles so large that nothing can be zoomed.
const LAND := Rect2i(-40, -53, 104, 80)

var _panel: CanvasLayer = null
var _asked: Array = []       # the routes, in order
var _answers: Dictionary = {}     # what the engine would say: list, code, png_version
var _pressed: Array = []
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    root.size = Vector2i(1280, 720)
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _current = t
        _fresh()
        call(t)
        _panel.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[village_map_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[village_map_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s — %s: got %s, want %s" % [_current, label, got, want])


func _done() -> void:
    _completed[_current] = true


# --- a village and its engine ---

func _list(land: Rect2i, version := "one", names := []) -> Dictionary:
    return {"version": version, "village": "Salem", "map_w": land.size.x, "map_h": land.size.y,
        "first_x": land.position.x, "first_y": land.position.y, "tile_size": 32, "names": names}


func _house(id: String, area: Rect2i, more := {}) -> Dictionary:
    var out := {"id": id, "name": id, "kind": "building", "area": {"x": area.position.x, "y": area.position.y, "w": area.size.x, "h": area.size.y}}
    out.merge(more, true)
    return out


func _sign(id: String, tile: Vector2i, leads_to: Array) -> Dictionary:
    return {"id": id, "name": "road", "kind": "sign", "area": {"x": tile.x, "y": tile.y, "w": 1, "h": 1},
        "leads_to": leads_to, "note": {"x": tile.x, "y": tile.y}}


func _fresh() -> void:
    _asked = []
    _pressed = []
    _answers = {"list": _list(LAND), "code": 200, "png_code": 200, "png_version": ""}
    _panel = load("res://scripts/village_map_panel.gd").new()
    _panel.fetch = _engine
    _panel.fetch_art = func(_answered): pass
    root.add_child(_panel)
    _panel.place_pressed.connect(func(at: Vector2): _pressed.append(at))


func _engine(route: String, answered: Callable) -> void:
    _asked.append(route)
    if _answers.has("later"):
        _answers["later"].append(func(): _answer(route, answered))
    else:
        _answer(route, answered)


func _answer(route: String, answered: Callable) -> void:
    var list: Dictionary = _answers["list"]
    if not route.contains(".png"):
        answered.call(_answers["code"], PackedStringArray(), JSON.stringify(list).to_utf8_buffer())
        return
    var scale := int(route.get_slice("scale=", 1))
    var img := Image.create(int(list["map_w"]) * scale, int(list["map_h"]) * scale, false, Image.FORMAT_RGB8)
    var version: String = _answers["png_version"] if _answers["png_version"] != "" else str(list["version"])
    answered.call(_answers["png_code"], PackedStringArray(["content-type: image/png", "x-map-version: " + version]), img.save_png_to_buffer())


## Open it with a village, and let the containers find their sizes.
func _open(list: Dictionary) -> void:
    _answers["list"] = list
    _panel.open()
    _settle()


func _settle() -> void:
    for node in [_panel.sheet, _panel.sheet.get_child(0), _panel.view.get_parent()]:
        node.notification(Container.NOTIFICATION_SORT_CHILDREN)
    _panel.view.fit()
    _panel.view._write()


## A press with the mouse on a point of the map, through the window as in the game.
func _click(at: Vector2) -> void:
    var where: Vector2 = _panel.view.get_global_transform() * at
    _button(where, true)
    _button(where, false)


func _button(where: Vector2, down: bool, which := MOUSE_BUTTON_LEFT) -> void:
    var event := InputEventMouseButton.new()
    event.button_index = which
    event.pressed = down
    event.position = where
    event.global_position = where
    root.push_input(event, true)


func _mouse_to(where: Vector2) -> void:
    var event := InputEventMouseMotion.new()
    event.position = where
    event.global_position = where
    event.button_mask = MOUSE_BUTTON_MASK_LEFT
    root.push_input(event, true)


func _middle_of(tile: Vector2i) -> Vector2:
    return Vector2(tile) * 32.0 + Vector2(16, 16)


# --- where a press goes ---

func _test_a_press_on_every_edge() -> void:
    for land in [LAND, Rect2i(0, 0, 104, 80), Rect2i(7, 40, 120, 50), Rect2i(-300, -20, 70, 110)]:
        _panel.free()
        _fresh()
        _open(_list(land))
        var view: Control = _panel.view
        var last: Vector2i = land.end - Vector2i.ONE
        var middle: Vector2i = land.position + land.size / 2
        for zoomed in [1.0, 3.0]:
            for tile in [land.position, last, Vector2i(land.position.x, last.y), Vector2i(last.x, land.position.y),
                    Vector2i(middle.x, land.position.y), Vector2i(middle.x, last.y), Vector2i(land.position.x, middle.y), Vector2i(last.x, middle.y), middle]:
                view.fit()
                if zoomed > 1.0:
                    # Zoom in on that tile, as the wheel does.
                    view.zoom(view.rect_of(Rect2(tile, Vector2.ONE)).get_center(), zoomed)
                    view.zoom(view.rect_of(Rect2(tile, Vector2.ONE)).get_center(), zoomed)
                var box: Rect2 = view.rect_of(Rect2(tile, Vector2.ONE))
                # The middle of the tile, and just inside of its corners.
                var tried := 0
                for at in [box.get_center(), box.position + Vector2(0.6, 0.6), box.end - Vector2(0.6, 0.6)]:
                    # A tile at the edge that has grown under the mouse can be half out of sight.
                    if not Rect2(Vector2.ZERO, view.size).has_point(at):
                        continue
                    tried += 1
                    _pressed.clear()
                    _click(at)
                    _check("land %s, zoom %s, tile %s at %s" % [land, zoomed, tile, at], _pressed, [_middle_of(tile)])
                _check("land %s, zoom %s, tile %s is in sight" % [land, zoomed, tile], tried >= 1, true)
                if zoomed > 1.0:
                    _check("land %s is zoomed" % land, view._tile_px > view.fit_tile_px() * 1.5, true)
    _done()


## What the engine says of a pixel of its picture: part.x + (pixel - left) / scale, rounded
## down. Here the picture is of the whole land without numbers, so left and top are 0.
func _test_the_tile_is_the_engines() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    var scale := int(_asked[1].get_slice("scale=", 1))
    var drawn: Rect2 = view.rect_of(Rect2(LAND))
    for x in range(0, LAND.size.x * scale, 7):
        for y in [0, 3, 4 * scale, LAND.size.y * scale - 1]:
            var pixel := Vector2(x, y) + Vector2(0.5, 0.5)
            var at: Vector2 = drawn.position + pixel / (Vector2(LAND.size) * scale) * drawn.size
            _check("pixel %s" % pixel, view.tile_at(at), LAND.position + Vector2i(x / scale, y / scale))
    _done()


func _test_zoom_keeps_the_place_and_the_edges() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    var at: Vector2 = view.size * Vector2(0.4, 0.55)
    var tile: Vector2i = view.tile_at(at)
    var before: float = view._tile_px
    var where: Vector2 = view.get_global_transform() * at
    _button(where, true, MOUSE_BUTTON_WHEEL_UP)
    _button(where, true, MOUSE_BUTTON_WHEEL_UP)
    _check("the wheel makes it larger", view._tile_px > before * 1.5, true)
    _check("the same tile is under the mouse", view.tile_at(at), tile)
    for i in 20:
        _button(where, true, MOUSE_BUTTON_WHEEL_UP)
    _check("not without end", view._tile_px <= maxf(view.LARGEST_TILE, before), true)
    for i in 40:
        _button(where, true, MOUSE_BUTTON_WHEEL_DOWN)
    _check("and back to the whole land", is_equal_approx(view._tile_px, before), true)
    view.zoom(Vector2.ZERO, 3.0)
    view._corner = Vector2(500, 500)
    view._settle()
    _check("no bare paper beside a large map", view._corner, Vector2.ZERO)
    _done()


func _test_a_name_goes_to_the_middle_of_its_area() -> void:
    _open(_list(LAND, "one", [_house("Tavern", Rect2i(2, -4, 5, 3))]))
    var view: Control = _panel.view
    _check("it is written", view._written.size(), 1)
    var box: Rect2 = view._written[0]["rect"]
    _check("beside its house", box.intersects(view.rect_of(Rect2(2, -4, 5, 3))), false)
    _click(box.get_center())
    _check("the middle of the area", _pressed, [Vector2(4.5, -2.5) * 32.0])
    _done()


func _test_a_drag_is_no_press() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    view.zoom(view.size / 2.0, 3.0)
    var from: Vector2 = view.get_global_transform() * (view.size / 2.0)
    var tile: Vector2i = view.tile_at(view.size / 2.0)
    _button(from, true)
    _mouse_to(from + Vector2(20, 10))
    _mouse_to(from + Vector2(50, 30))
    _button(from + Vector2(50, 30), false)
    _check("no press", _pressed, [])
    _check("the map went along", view.tile_at(view.size / 2.0 + Vector2(50, 30)), tile)
    _button(from, true)
    _mouse_to(from + Vector2(2, 2))
    _button(from + Vector2(2, 2), false)
    _check("a hand that trembles presses", _pressed.size(), 1)
    _done()


func _finger(index: int, at: Vector2, down: bool) -> void:
    var event := InputEventScreenTouch.new()
    event.index = index
    event.position = _panel.view.get_global_transform() * at
    event.pressed = down
    root.push_input(event, true)


func _finger_to(index: int, at: Vector2) -> void:
    var event := InputEventScreenDrag.new()
    event.index = index
    event.position = _panel.view.get_global_transform() * at
    # What the web build can send here: the other finger's way.
    event.relative = Vector2(400, 0)
    root.push_input(event, true)


func _test_two_fingers() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    var before: float = view._tile_px
    var middle: Vector2 = view.size / 2.0
    var tile: Vector2i = view.tile_at(middle)
    var place: Vector2 = view.get_global_transform() * middle
    _finger(0, middle - Vector2(50, 0), true)
    _button(place - Vector2(50, 0), true)     # the first finger is a mouse too
    _finger(1, middle + Vector2(50, 0), true)
    _finger_to(0, middle - Vector2(60, 0))
    _finger_to(1, middle + Vector2(60, 0))
    _check("nothing between two events", is_equal_approx(view._tile_px, before), true)
    view._process(0.016)
    _check("as much larger as the fingers went apart", snappedf(view._tile_px / before, 0.01), 1.2)
    _check("the place between them stays", view.tile_at(middle), tile)
    _finger(1, middle + Vector2(60, 0), false)
    _button(place - Vector2(60, 0), false)
    _finger(0, middle - Vector2(60, 0), false)
    _check("two fingers are no press", _pressed, [])
    _done()


## One finger on the sheet's head and one that taps the map: that is a tap.
func _test_a_finger_beside_the_map() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    var before: float = view._tile_px
    var middle: Vector2 = view.size / 2.0
    _finger(0, Vector2(20, -20), true)
    _finger(1, middle, true)
    _finger_to(0, Vector2(200, -20))
    view._process(0.016)
    _check("no pinch", [view._tile_px, view._fingers.size()], [before, 1])
    _click(middle)
    _check("a press", _pressed.size(), 1)
    _done()


## The window closes, or the page loses the focus, while two fingers are down: nobody says
## that they lift. The next tap is a tap.
func _test_a_pinch_that_is_broken_off() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    var middle: Vector2 = view.size / 2.0
    for how in ["closed", "focus"]:
        _pressed.clear()
        _finger(0, middle - Vector2(50, 0), true)
        _button(view.get_global_transform() * (middle - Vector2(50, 0)), true)
        _finger(1, middle + Vector2(50, 0), true)
        if how == "closed":
            _panel.close()
            _open(_list(LAND))
        else:
            view.notification(NOTIFICATION_APPLICATION_FOCUS_OUT)
        _check(how + ": nothing is held", [view._fingers.size(), view._pressed_at.is_finite(), view._dragging], [0, false, false])
        _finger(0, middle, true)
        _click(middle)
        _finger(0, middle, false)
        _check(how + ": then a tap", _pressed.size(), 1)
    _done()


func _test_bare_paper_is_no_place() -> void:
    _open(_list(LAND))
    var view: Control = _panel.view
    view.size = Vector2(view.size.x, view.size.y * 2.0)
    view.fit()
    _check("the land is in the middle", view.rect_of(Rect2(LAND)).position.y > 10.0, true)
    view._press(Vector2(view.size.x / 2.0, 3.0))
    _check("nothing over it", _pressed, [])
    view._press(view.rect_of(Rect2(LAND)).position + Vector2(1, 1))
    _check("but its first tile", _pressed, [_middle_of(LAND.position)])
    _done()


# --- what it asks the engine ---

func _test_the_picture_only_when_it_is_new() -> void:
    _open(_list(LAND))
    _check("the list, then the picture", _asked, ["/api/village/map", "/api/village/map.png?scale=8"])
    _check("the title", _panel.title.text, "Map of Salem")
    _check("no words over it", _panel.word.text, "")
    _panel.close()
    _asked.clear()
    _open(_list(LAND))
    _check("the same version: only the list", _asked, ["/api/village/map"])
    _panel.close()
    _asked.clear()
    # A new building, or painted land.
    _open(_list(LAND, "two", [_house("Bakery", Rect2i(0, 0, 4, 3))]))
    _check("another version: both", _asked, ["/api/village/map", "/api/village/map.png?scale=8"])
    _check("with the new building", _panel.view._written.map(func(w): return w["text"]), ["Bakery"])
    _panel.close()
    var renamed := _list(LAND, "two")
    renamed["village"] = "Beverly"
    _open(renamed)
    _check("a new name of the village", _panel.title.text, "Map of Beverly")
    _done()


func _test_a_village_that_has_grown() -> void:
    _open(_list(LAND))
    var shape: Vector2 = _panel.sheet.size
    # 20 rows more in the north, while the map is open: main.gd calls refresh.
    var grown := Rect2i(LAND.position - Vector2i(0, 20), LAND.size + Vector2i(0, 20))
    _answers["list"] = _list(grown, "two")
    _panel.refresh()
    _settle()
    _check("the sheet has another shape", _panel.sheet.size.x < shape.x, true)
    for tile in [grown.position, LAND.position, grown.end - Vector2i.ONE]:
        _pressed.clear()
        _click(_panel.view.rect_of(Rect2(tile, Vector2.ONE)).get_center())
        _check("tile %s" % tile, _pressed, [_middle_of(tile)])
    _done()


func _test_list_and_picture_belong_together() -> void:
    _answers["png_version"] = "another"
    _open(_list(LAND))
    _check("asked three times", _asked.size(), 6)
    _check("then it says so", _panel.word.text, _panel.FAILED)
    _check("and shows none", _panel.view._picture, null)
    _answers["png_version"] = ""
    _panel.refresh()
    _check("the next time it is there", [_panel.word.text, _panel.view._picture != null], ["", true])
    _done()


func _test_no_map_to_be_had() -> void:
    for code in [0, 403, 503]:
        _answers["code"] = code
        _open(_list(LAND))
        _check("%d: words" % code, _panel.word.text, _panel.NONE if code == 403 else _panel.FAILED)
        _click(Vector2(50, 50))
        _check("%d: no place to press" % code, _pressed, [])
        _panel.close()
    _answers["code"] = 200
    for broken in [{}, {"version": "x"}, _list(Rect2i(0, 0, 0, 5))]:
        _open(broken)
        _check("a broken list: words", _panel.word.text, _panel.FAILED)
        _panel.close()
    _open(_list(LAND))
    _panel.close()
    _answers["code"] = 503
    _open(_list(LAND))
    _check("a map from before stays", [_panel.word.text, _panel.view._picture != null], ["", true])
    _done()


## He was an admin when he opened it the last time, or he has sold his map since.
func _test_nobody_who_may_not_have_it() -> void:
    _open(_list(LAND, "one", [_house("Tavern", Rect2i(2, -4, 5, 3))]))
    _panel.close()
    _answers["code"] = 403
    _open(_list(LAND))
    _check("the old map is gone", [_panel.view._picture, _panel.view._names, _panel.word.text], [null, [], _panel.NONE])
    _click(Vector2(50, 50))
    _check("and no place to press", _pressed, [])
    _panel.close()
    _answers["code"] = 200
    _open(_list(LAND, "one", [_house("Tavern", Rect2i(2, -4, 5, 3))]))
    _answers["code"] = 403
    _panel.refresh()
    _check("it goes while it is open too", [_panel.is_open(), _panel.view._picture, _panel.word.text], [true, null, _panel.NONE])
    _done()


func _test_broken_entries_are_left_out() -> void:
    var good := _house("Tavern", Rect2i(2, -4, 5, 3))
    _open(_list(LAND, "one", [null, 7, {}, {"id": "a", "name": "a", "kind": "building"}, {"id": "a", "name": "a", "kind": "building", "area": {"x": 1}},
        _house("b", Rect2i(0, 0, 3, 3), {"kind": "sign", "note": "here", "leads_to": []}), _house("c", Rect2i(0, 0, 3, 3), {"kind": "sign", "leads_to": [null]}), good]))
    _check("only the Tavern", _panel.view._written.map(func(w): return w["text"]), ["Tavern"])
    _done()


## A real request, to nowhere: closing the window ends it.
func _test_closing_ends_the_request() -> void:
    _panel.fetch = _panel._fetch
    _ask_there("http://127.0.0.1:9")
    _panel.open()
    var http: HTTPRequest = _panel._http
    _check("it is on its way", http != null, true)
    _panel.close()
    _check("it has ended", [_panel._http, http.is_queued_for_deletion()], [null, true])
    # Its answer was in already: the login that it speaks of can be over, and another be there.
    var auth: Node = root.get_node("Auth")
    var expired := [0]
    var count := func(): expired[0] += 1
    auth.session_expired.connect(count)
    auth.authenticated = true
    http.request_completed.emit(HTTPRequest.RESULT_SUCCESS, 401, PackedStringArray(), PackedByteArray())
    _check("a late 401 logs nobody out", [expired[0], auth.authenticated], [0, true])
    _panel.open()
    _panel._http.request_completed.emit(HTTPRequest.RESULT_SUCCESS, 401, PackedStringArray(), PackedByteArray())
    _check("but the one that is waited for does", expired[0], 1)
    auth.session_expired.disconnect(count)
    auth.authenticated = false
    _done()


func _ask_there(url: String) -> void:
    root.get_node("VillageApi").api_base = url


func _test_an_old_answer_is_dropped() -> void:
    _answers["later"] = []
    _panel.open()
    var late: Callable = _answers["later"][0]
    _panel.close()
    late.call()
    _check("no picture asked for after it has closed", _asked.size(), 1)
    _panel.open()
    _answers["later"][1].call()
    _panel.close()
    _answers["later"][2].call()
    _check("nor one taken", _panel.view._picture, null)
    _done()


func _test_forget() -> void:
    _open(_list(LAND, "one", [_house("Tavern", Rect2i(2, -4, 5, 3))]))
    _panel.forget()
    _check("closed", _panel.is_open(), false)
    _check("nothing left of it", [_panel.view._picture, _panel.view._names], [null, []])
    _asked.clear()
    _open(_list(LAND))
    _check("the next one asks for both", _asked.size(), 2)
    _done()


# --- how it closes ---

func _test_how_it_closes() -> void:
    var closed := [0]
    _panel.closed.connect(func(): closed[0] += 1)
    _open(_list(LAND))
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    key.pressed = true
    root.push_input(key, true)
    _check("Escape", [_panel.is_open(), closed[0]], [false, 1])
    _open(_list(LAND))
    _panel.close_button.pressed.emit()
    _check("the ×", [_panel.is_open(), closed[0]], [false, 2])
    _open(_list(LAND))
    _button(_panel.sheet.position - Vector2(10, -50), true)
    _check("beside the sheet", [_panel.is_open(), closed[0]], [false, 3])
    _button(_panel.sheet.position - Vector2(10, -50), false)
    _open(_list(LAND))
    _button(_panel.sheet.position + Vector2(8, 60), true)
    _button(_panel.sheet.position + Vector2(8, 60), false)
    _check("not on its paper", _panel.is_open(), true)
    _done()


# --- small parts ---

## The art of the sheet is not in this repo. Without it the paper is plain, and the map lies
## at the same place on both.
func _test_the_torn_sheet() -> void:
    var asked := [0]
    var answer := [404, PackedByteArray()]
    _panel.fetch_art = func(answered: Callable):
        asked[0] += 1
        answered.call(answer[0], PackedStringArray(), answer[1])
    _open(_list(LAND))
    var where: Rect2 = _panel.view.get_global_rect()
    _check("plain paper", _panel.sheet.get_theme_stylebox("panel") is StyleBoxFlat, true)
    _panel.close()
    answer[0] = 200
    answer[1] = Image.create(465, 273, false, Image.FORMAT_RGBA8).save_png_to_buffer()
    _open(_list(LAND))
    _check("the torn sheet", _panel.sheet.get_theme_stylebox("panel") is StyleBoxTexture, true)
    _check("the map is where it was", _panel.view.get_global_rect(), where)
    _panel.close()
    _open(_list(LAND))
    _check("asked for until it is there, and then no more", asked[0], 2)
    _done()


func _test_the_scale_of_the_picture() -> void:
    for size in [[260, 204, 8], [512, 512, 4], [724, 724, 2], [1024, 1024, 2], [1024, 100, 4], [10, 10, 8]]:
        var scale: int = _panel.scale_for(size[0], size[1])
        _check("%d x %d" % [size[0], size[1]], scale, size[2])
        _check("%d x %d: not too long" % [size[0], size[1]], scale * maxi(size[0], size[1]) <= _panel.LONGEST, true)
    _done()


func _test_headers() -> void:
    var headers := PackedStringArray(["Date: Tue, 29 Dec 2026 15:00:00 GMT", "x-map-version:  abc "])
    _check("in small letters", _panel.header(headers, "X-Map-Version"), "abc")
    _check("with a colon in it", _panel.header(headers, "date"), "Tue, 29 Dec 2026 15:00:00 GMT")
    _check("not there", _panel.header(headers, "X-Other"), "")
    _done()


func _test_note_words() -> void:
    var beverly := {"id": "b", "name": "Beverly", "open": true}
    var ipswich := {"id": "i", "name": "Ipswich", "open": false}
    var nobody := {"id": "n", "name": "", "open": true}
    var words := func(leads_to): return _panel.view.note_text(_sign("s", Vector2i.ZERO, leads_to))
    _check("open", words.call([beverly]), "to Beverly")
    _check("impassable", words.call([ipswich]), "to Ipswich (closed)")
    _check("no road yet", words.call([{"id": "m", "name": "Marblehead", "open": false, "no_road": true}]), "to Marblehead (closed)")
    _check("two", words.call([beverly, ipswich]), "to Beverly, Ipswich (closed)")
    _check("one without a name", words.call([nobody, beverly]), "to Beverly")
    _check("none with a name", words.call([nobody]), "")
    _open(_list(LAND, "one", [_sign("s", Vector2i(-40, 0), [nobody])]))
    _check("then there is no note", _panel.view._notes.size(), 0)
    _done()


## Two roads that leave close together: each line goes to its own road and they do not cross,
## on every kind of screen (the size of the sheet).
func _test_notes_of_roads_that_are_close() -> void:
    var land := Rect2i(-100, -136, 260, 204)
    for ends in [[Vector2i(-100, 13), Vector2i(-100, 18)], [Vector2i(159, -30), Vector2i(159, -24)], [Vector2i(40, 67), Vector2i(48, 67)], [Vector2i(-100, 66), Vector2i(-92, 67)]]:
        _panel.close()
        _open(_list(land, str(ends), [
            _sign("a", ends[0], [{"id": "b", "name": "Beverly", "open": true}]),
            _sign("b", ends[1], [{"id": "m", "name": "Marblehead", "open": false}])]))
        # A phone held sideways and upright, a desktop, and a large one.
        for width in [620.0, 690.0, 760.0, 1200.0]:
            var view: Control = _panel.view
            view.size = Vector2(width, width * 204.0 / 260.0)
            view.fit()
            view._write()
            var what := "%s, %d wide" % [ends, width]
            _check(what + ": both are written", view._notes.size(), 2)
            var sheet := Rect2(Vector2.ZERO, view.size)
            for i in 2:
                var tip: Vector2 = view._notes[i]["line"][-1]
                var own: float = tip.distance_to(view.rect_of(Rect2(ends[i], Vector2.ONE)).get_center())
                var other: float = tip.distance_to(view.rect_of(Rect2(ends[1 - i], Vector2.ONE)).get_center())
                _check(what + ": line %d goes to its own road" % i, own < other, true)
                _check(what + ": note %d is on the sheet" % i, sheet.encloses(view._notes[i]["bounds"]), true)
            var a: PackedVector2Array = view._notes[0]["line"]
            var b: PackedVector2Array = view._notes[1]["line"]
            _check(what + ": the lines do not cross", Geometry2D.segment_intersects_segment(a[0], a[-1], b[0], b[-1]), null)
            var over := false
            for one in view._notes[0]["letters"]:
                for two in view._notes[1]["letters"]:
                    over = over or one.intersects(two)
            _check(what + ": the words are not on each other", over, false)
    _done()


func _test_a_long_note_stays_on_the_sheet() -> void:
    var six := []
    for i in 6:
        six.append({"id": str(i), "name": "Marblehead upon the Rocks Number %d" % i, "open": false})
    _open(_list(LAND, "one", [_sign("s", Vector2i(63, 0), six)]))
    var view: Control = _panel.view
    _check("one note", view._notes.size(), 1)
    _check("on the sheet", Rect2(Vector2.ZERO, view.size).encloses(view._notes[0]["bounds"]), true)
    _done()


func _test_the_order_of_names() -> void:
    var names := [
        _house("Well", Rect2i(0, 0, 9, 9), {"kind": "well"}),
        _house("Small Home", Rect2i(0, 0, 3, 3), {"home": true}),
        _house("Large Home", Rect2i(0, 0, 9, 9), {"home": true}),
        _house("Stall", Rect2i(0, 0, 4, 3)),
        _house("Burying Ground", Rect2i(0, 0, 1, 1), {"kind": "place"}),
        _house("Tavern", Rect2i(0, 0, 13, 10)),
        _house("Post", Rect2i(0, 0, 1, 1), {"kind": "sign"}),
        _house("", Rect2i(0, 0, 5, 5))]
    _check("shops and places, homes, wells", _panel.view.ranked(names).map(func(n): return n["name"]),
        ["Tavern", "Stall", "Burying Ground", "Large Home", "Small Home", "Well"])
    # Many on one place: the first goes in, and no two lie on each other.
    var crowd := []
    for i in 30:
        crowd.append(_house("Residence %d" % i, Rect2i(i % 6, i / 6, 1, 1), {"home": true}))
    crowd.append(_house("Tavern", Rect2i(2, 5, 1, 1)))
    _open(_list(LAND, "one", crowd))
    var written: Array = _panel.view._written
    _check("the Tavern is written", written.any(func(w): return w["text"] == "Tavern"), true)
    var over := 0
    for i in written.size():
        for j in i:
            if written[i]["rect"].grow(-2.0).intersects(written[j]["rect"].grow(-2.0)):
                over += 1
    _check("no name on another", over, 0)
    _done()


## The names of other villages come from outside. They are drawn as they are.
func _test_names_are_plain_text() -> void:
    var odd := "[b]Bev[/b] [img]x[/img]"
    _open(_list(LAND, "one", [_house(odd, Rect2i(0, 0, 3, 3)), _sign("s", Vector2i(-40, 0), [{"id": "b", "name": odd, "open": true}])]))
    _check("a house", _panel.view._written[0]["text"], odd)
    _check("a village", _panel.view._notes[0]["text"].begins_with("to [b]Bev[/b]"), true)
    var rich := _panel.find_children("*", "RichTextLabel", true, false)
    _check("nothing here reads BBCode", rich.size(), 0)
    _done()


## In a large village the names are not worked out anew while a hand moves the map.
func _test_names_go_along_with_the_hand() -> void:
    _open(_list(LAND, "one", [_house("Tavern", Rect2i(-30, -4, 5, 3)), _sign("s", Vector2i(-40, 0), [{"id": "b", "name": "Beverly", "open": true}])]))
    var view: Control = _panel.view
    view.zoom(Vector2(0, view.size.y * 0.66), 1.5)
    view._write()
    _check("both are there", [view._written.size(), view._notes.size()], [1, 1])
    var name_was: Rect2 = view._written[0]["rect"]
    var tip_was: Vector2 = view._notes[0]["line"][-1]
    var words_were: Vector2 = view._notes[0]["at"]
    var corner_was: Vector2 = view._corner
    view._corner -= Vector2(12, 7)
    view._settle()
    view._carry()
    var way: Vector2 = view._corner - corner_was
    _check("the map has moved", way.length() > 5.0, true)
    _check("the name", (view._written[0]["rect"].position - name_was.position).is_equal_approx(way), true)
    _check("the line", (view._notes[0]["line"][-1] - tip_was).is_equal_approx(way), true)
    _check("the words", (view._notes[0]["at"] - words_were).is_equal_approx(way), true)
    _done()


# --- from the pack to the camera ---

func _test_the_pack_opens_it() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.village_map_layer = _panel
    # That of an admin, and one that a player has bought (LLM-1646).
    for row in [{"item_kind": "village_map", "display_label": "Map of Salem", "quantity": 0, "uncounted": true, "actions": ["open"]},
            {"item_kind": "map", "display_label": "Map of Salem", "quantity": 1, "category": "gear", "capabilities": ["portable", "map"], "actions": ["open"]}]:
        var kind: String = row["item_kind"]
        var pack: Control = load("res://scripts/inventory_panel.gd").new()
        root.add_child(pack)
        pack.item_action_requested.connect(main._on_item_action_requested.bind(pack))
        pack.set_inventory([row])
        pack.show_at(Rect2(600, 0, 32, 32))
        pack.toggle_card(kind)
        var buttons := pack.find_children("*", "Button", true, false).filter(func(b): return b.text == "Open")
        _check("%s: a button to open it" % kind, buttons.size(), 1)
        buttons[0].pressed.emit()
        _check("%s: the map is open, the pack closed and not waiting" % kind, [_panel.is_open(), pack.visible, pack._busy], [true, false, false])
        _check("%s: no other request" % kind, main.get_child_count(), 0)
        _panel.close()
        pack.free()
    main.free()
    _done()


func _test_a_place_moves_the_camera() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.village_map_layer = _panel
    var camera: Camera2D = load("res://scripts/camera.gd").new()
    root.add_child(camera)
    camera.set_process(false)
    camera.find_pc = func() -> Node2D: return null
    camera.ZOOM_MIN = 0.3
    camera.map_bounds = Rect2(Vector2(LAND.position) * 320.0, Vector2(LAND.size) * 320.0)
    main.camera = camera
    _panel.place_pressed.connect(main._on_map_place_pressed)
    _open(_list(LAND))
    var tile := LAND.position + LAND.size / 2
    _click(_panel.view.rect_of(Rect2(tile, Vector2.ONE)).get_center())
    _check("the map closes", _panel.is_open(), false)
    camera._center_on_tween.custom_step(1.0)
    _check("the camera is there", camera.position.distance_to(_middle_of(tile)) < 1.5, true)
    camera.free()
    main.free()
    _done()
