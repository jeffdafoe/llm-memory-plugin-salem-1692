extends SceneTree

## Headless harness for client/scripts/land_size.gd (LLM-1618): an admin makes the village's
## land bigger in the editor's terrain mode, and takes that back.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/land_size_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The real editor panel, world.gd and terrain_saver.gd, against a small server in this
## process that gives the answers a test lines up. The engine's own half, with the same
## requests, is engine/sim/httpapi/admin_terrain_test.go.

const TESTS := [
    "_test_look_grow_and_take_back",
    "_test_words_of_a_look",
    "_test_each_side_on_the_map",
    "_test_unsaved_strokes_are_saved_first",
    "_test_strokes_that_cannot_be_saved",
    "_test_the_brush_is_away",
    "_test_take_back_refused",
    "_test_no_growth",
    "_test_refusals",
    "_test_somebody_else_changes_the_land",
    "_test_left_while_it_grows",
    "_test_the_news_comes_first",
    "_test_an_older_answer",
    "_test_what_was_growth",
]

const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""
const SAVER := """extends "res://scripts/terrain_saver.gd"
var kept := ""
func _write_cache(text: String) -> void:
    kept = text
func _read_cache() -> String:
    return kept
"""
const LOOK := "POST admin/terrain/grow"
const BACK := "POST admin/terrain/undo-grow"
const LOAD := "GET terrain"
const SAVE := "PUT terrain"

var _auth: Node = null
var _world: Node2D = null
var _saver: Node = null
var _panel: PanelContainer = null
var _size: VBoxContainer = null
var _brush: Array = []     # the types of ground that the panel gave to the editor
var _server := TCPServer.new()
var _peers: Array = []     # [peer, the bytes it sent so far]
var _answers: Array = []   # [status, body] for the next requests, in their order
var _asked: Array = []     # ["METHOD path", body as a Dictionary or null]
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    _check("server listens", _server.listen(0, "127.0.0.1"), OK)
    process_frame.connect(_serve)
    _auth = root.get_node("Auth")
    for t in TESTS:
        _start()
        await call(t)
        _check("%s: answers left" % t, _answers.size(), 0)
        _panel.free()
        _world.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.get(t, false), true)
    print("\n[land_size_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[land_size_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _made(source: String) -> GDScript:
    var script := GDScript.new()
    script.source_code = source
    script.reload()
    return script


## An admin in terrain mode, in a village of 20 x 10 tiles from (-4, -6) on: grass, with a
## road that leaves in the north at column 0 and woods in the west.
func _start() -> void:
    _answers = []
    _asked = []
    _brush = []
    _auth.authenticated = true
    _auth.username = "owner"
    _world = _made(QUIET_WORLD).new()
    var objects := Node2D.new()
    objects.name = "Objects"
    _world.add_child(objects)
    root.add_child(_world)
    _world.api_base = "http://127.0.0.1:%d" % _server.get_local_port()
    _saver = _made(SAVER).new()
    _saver.world = _world
    _world.add_child(_saver)
    _world.terrain_saver = _saver
    _world.terrain_renderer = load("res://scripts/terrain_renderer.gd").new()
    _world.add_child(_world.terrain_renderer)
    _world.village_edge = load("res://scripts/village_edge.gd").new()
    _world.add_child(_world.village_edge)
    _world.objects_node = objects
    _world.set_terrain_bytes(_ground(20, 10), 20, 10, Vector2i(-4, -6))
    _saver.version = "v1"
    _saver.loaded = true
    _panel = load("res://scripts/editor_panel.gd").new()
    root.add_child(_panel)
    # The part above the catalog asks too, and would take an answer that is meant for the land.
    _panel.connection_tool.send = func(_method: int, _route: String, _body: String, _answer: Callable) -> void: pass
    _panel.world = _world
    _panel.terrain_type_selected.connect(func(t: int) -> void: _brush.append(t))
    _panel._on_terrain_pressed()
    _size = _panel._land_size


func _ground(w: int, h: int) -> PackedByteArray:
    var bytes := PackedByteArray()
    for y in h:
        for x in w:
            bytes.append(1 if x == 4 and y < h - 2 else (8 if x == 0 else 2))
    return bytes


func _serve() -> void:
    while _server.is_connection_available():
        _peers.append([_server.take_connection(), PackedByteArray()])
    for entry in _peers.duplicate():
        var peer: StreamPeerTCP = entry[0]
        peer.poll()
        if peer.get_status() != StreamPeerTCP.STATUS_CONNECTED:
            _peers.erase(entry)
            continue
        if peer.get_available_bytes() > 0:
            entry[1].append_array(peer.get_data(peer.get_available_bytes())[1])
        var text: String = entry[1].get_string_from_utf8()
        var head := text.find("\r\n\r\n")
        if head < 0 or _answers.is_empty():
            continue
        var wanted := 0
        for line in text.left(head).split("\r\n"):
            if line.to_lower().begins_with("content-length:"):
                wanted = int(line.get_slice(":", 1))
        if text.length() - head - 4 < wanted:
            continue
        _asked.append([text.get_slice(" ", 0) + " " + text.get_slice(" ", 1).trim_prefix("/api/village/"), JSON.parse_string(text.substr(head + 4)) if wanted > 0 else null])
        var answer: Array = _answers.pop_front()
        entry[1] = PackedByteArray()
        peer.put_data(("HTTP/1.1 %d X\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s" % [answer[0], answer[1].length(), answer[1]]).to_utf8_buffer())


func _until(label: String, cond: Callable) -> void:
    var deadline := Time.get_ticks_msec() + 5000
    while not cond.call():
        if Time.get_ticks_msec() > deadline:
            _check(label, "timed out", "done")
            return
        await process_frame



func _load(version: String, first: Vector2i, w: int, h: int) -> Array:
    return [200, JSON.stringify({"map_w": w, "map_h": h, "first_x": first.x, "first_y": first.y, "tile_size": 32,
        "data": Marshalls.raw_to_base64(_ground(w, h)), "version": version})]


func _land(x: int, y: int, w: int, h: int, more := {}) -> Array:
    var body := {"version": "v1", "dry_run": true, "land": {"x": x, "y": y, "w": w, "h": h}, "edge": [], "signs": []}
    body.merge(more, true)
    return [200, JSON.stringify(body)]


## Opens a form and waits for the answers.
func _look(button: Button, answers: Array) -> void:
    _answers = answers
    button.pressed.emit()
    await _until("the look", func(): return _answers.is_empty())
    await _until("it is shown", func(): return not _size._back_go.disabled if _size._form == "back" else not _size._grow_go.disabled or _size._grow_said.text != "")


func _asked_for() -> Array:
    return _asked.map(func(a): return a[0])


## The whole way of the ticket. The new land comes with a load, and the brush paints a road
## there, which is saved as always.
func _test_look_grow_and_take_back() -> void:
    _check("the size", _size._size_label.text, "20 x 10 tiles")
    _size._count_field.text = "6"
    await _look(_size._grow_button, [_land(-4, -12, 20, 16, {"edge": [{"kind": "road", "from": 0, "to": 0, "goes_on": true}]})])
    _check("the look", _asked, [[LOOK, {"base": "v1", "dry_run": true, "side": "north", "count": 6.0}]])
    _check("the main button", [_size._grow_go.text, _size._grow_go.disabled], ["Add 6 rows in the north", false])
    _check("the land is as it was", [_world.map_height, _saver.version], [10, "v1"])
    _asked = []
    _answers = [_land(-4, -12, 20, 16, {"version": "v2", "dry_run": false}), _load("v2", Vector2i(-4, -12), 20, 16)]
    _size._grow_go.pressed.emit()
    _check("nobody presses twice", [_size._grow_go.disabled, _size._grow_button.disabled, _size._grow_close.disabled], [true, true, true])
    _size._grow()
    await _until("the new land", func(): return _saver.version == "v2")
    _check("the requests", _asked_for(), [LOOK, LOAD])
    _check("the growth", _asked[0][1], {"base": "v1", "dry_run": false, "side": "north", "count": 6.0})
    _check("the size", [_size._size_label.text, _world.first_tile], ["20 x 16 tiles", Vector2i(-4, -12)])
    _check("the brushes are back", [_panel._terrain_list.visible, _size._form], [true, ""])
    _check("what the owner reads", _size._size_said.text.begins_with("The land has 6 rows more in the north."), true)

    # The news of our own growth asks for nothing.
    var events: Node = load("res://scripts/event_client.gd").new()
    root.add_child(events)
    events.set_process(false)
    events.world = _world
    events._on_terrain_updated({"version": "v2"})
    events._process(5.0)
    # Also when it was here before the land was.
    _saver.version = "v1"
    events._on_terrain_updated({"version": "v2"})
    _saver.version = "v2"
    events._process(5.0)
    events.free()
    await create_timer(0.05).timeout
    _check("loaded once", _asked.size(), 2)

    _asked = []
    _world.paint_terrain(5, -10, 1)
    _answers = [[200, "{\"version\":\"v3\"}"]]
    _saver.save()
    await _until("the road", func(): return not _saver.unsaved())
    _asked = []
    await _look(_size._back_button, [_land(-4, -6, 20, 10, {"grown_at": "2026-12-29T20:20:00Z", "grown_by": "owner"})])
    _check("one can go back", _size._back_close.disabled, false)
    _check("the look back", _asked, [[BACK, {"base": "v3", "dry_run": true}]])
    var said: String = _size._back_said.text
    _check("what goes: %s" % said, [said.begins_with("6 rows in the north were added by owner on "), said.ends_with(" 20 x 16 becomes 20 x 10 tiles again.")], [true, true])
    _asked = []
    _answers = [_land(-4, -6, 20, 10, {"version": "v1", "dry_run": false}), _load("v1", Vector2i(-4, -6), 20, 10)]
    _size._back_go.pressed.emit()
    await _until("the old land", func(): return _saver.version == "v1")
    _check("the requests", _asked_for(), [BACK, LOAD])
    _check("not a look", _asked[0][1], {"base": "v3", "dry_run": false})
    _check("the size", _size._size_label.text, "20 x 10 tiles")
    _completed["_test_look_grow_and_take_back"] = true


func _test_words_of_a_look() -> void:
    var run := func(kind: String): return {"kind": kind, "from": 0, "to": 1, "goes_on": true}
    for c in [[[], "No road and no water goes on into the new land. It is woods and dark grass."],
            [[run.call("road")], "One road goes on into the new land. The rest is woods and dark grass."],
            [[run.call("water"), run.call("road")], "One road and one water go on into the new land. The rest is woods and dark grass."],
            [[run.call("road"), run.call("road")], "Two roads go on into the new land. The rest is woods and dark grass."],
            [[{"kind": "road", "from": 0, "to": 1, "goes_on": false}], "No road and no water goes on into the new land. It is woods and dark grass."]]:
        _check("%d runs" % c[0].size(), _size._goes_on(c[0]), c[1])
    await _look(_size._grow_button, [_land(-4, -26, 20, 30, {"signs": [{"id": "s", "name": "Beverly road", "x": 1, "y": -5}]})])
    _check("what comes", _size._grow_said.text.begins_with("20 x 10 becomes 20 x 30 tiles. "), true)
    _check("the sign", _size._grow_sign.text, "The sign “Beverly road” stands at this edge. Move it to the new end of the road afterwards.")
    _size._side_buttons["west"].pressed.emit()
    _check("columns", [_size._count_header.text, _size._grow_go.text, _size._grow_go.disabled], ["COLUMNS", "Add 20 columns in the west", true])
    _answers = [_land(-24, -6, 40, 10)]
    await _until("the look", func(): return not _size._grow_go.disabled)
    _check("asked", _asked[1][1]["side"], "west")
    _check("no sign there", _size._grow_sign.text, "")
    # One row, and numbers that are none.
    _size._set_count(1)
    _answers = [_land(-5, -6, 21, 10)]
    await _until("the look", func(): return not _size._grow_go.disabled)
    _check("one", _size._grow_go.text, "Add 1 column in the west")
    for bad in ["", "0", "-3", "x", "9999"]:
        _size._count_field.text = bad
        _size._look_soon(0.01)
        await _until("the words", func(): return _size._grow_said.text.begins_with("Write a number"))
        _check("%s: nothing to press" % bad, _size._grow_go.disabled, true)
    _check("nobody asked the engine", _asked.size(), 3)
    _completed["_test_words_of_a_look"] = true


## The new land lies on the right side of the small map, with the road and the woods.
func _test_each_side_on_the_map() -> void:
    var road: Color = _panel.TERRAIN_TYPES[0]["color"]
    var dark: Color = _panel.TERRAIN_TYPES[3]["color"]
    var woods: Color = _panel.TERRAIN_TYPES[5]["color"]
    _check("the brushes", [_panel.TERRAIN_TYPES[0]["id"], _panel.TERRAIN_TYPES[3]["id"], _panel.TERRAIN_TYPES[5]["id"]], [1, 3, 8])
    var edge := [{"kind": "road", "from": 0, "to": 0, "goes_on": true}]
    _size._count_field.text = "5"
    var same := func(got: Color, want: Color) -> bool: return Vector3(got.r - want.r, got.g - want.g, got.b - want.b).length() < 0.02
    for c in [["north", Vector2i(20, 15), Vector2i(4, 2), road, Vector2i(9, 2), dark, Vector2i(0, 2), woods],
            ["south", Vector2i(20, 15), Vector2i(4, 12), dark, Vector2i(9, 12), dark, Vector2i(0, 12), woods],
            ["west", Vector2i(25, 10), Vector2i(2, 4), woods, Vector2i(2, 9), woods, Vector2i(9, 3), road],
            ["east", Vector2i(25, 10), Vector2i(22, 4), dark, Vector2i(22, 9), dark, Vector2i(4, 3), road]]:
        _size._side = c[0]
        # The south has no road at its edge, and the engine says so.
        var all: Image = _whole(edge if c[0] == "north" else [])
        _check("%s: the size" % c[0], all.get_size(), c[1])
        for i in [2, 4, 6]:
            _check("%s: tile %s is %s" % [c[0], c[i], all.get_pixelv(c[i])], same.call(all.get_pixelv(c[i]), c[i + 1]), true)
        var small: Image = _size._grown_map([])
        _check("%s: it fits" % c[0], small.get_width() <= 120 and small.get_height() <= 110, true)
        var corner := Vector2i.ZERO if c[0] in ["north", "west"] else small.get_size() - Vector2i.ONE
        _check("%s: the frame" % c[0], same.call(small.get_pixelv(corner), _size.COLOR_NEW_LAND), true)
    _completed["_test_each_side_on_the_map"] = true


## The map before it is made small.
func _whole(edge: Array) -> Image:
    return _size._grown_land(edge)[0]


func _test_unsaved_strokes_are_saved_first() -> void:
    _world.paint_terrain(5, 0, 5)
    await _look(_size._grow_button, [[200, "{\"version\":\"v2\"}"], _land(-4, -26, 20, 30)])
    _check("first the painting", _asked_for(), [SAVE, LOOK])
    _check("the look is for the land with it", _asked[1][1]["base"], "v2")
    # And with a save that is under way.
    _size._show_form("")
    _world.paint_terrain(6, 0, 5)
    _saver.save()
    _world.paint_terrain(7, 0, 5)
    await _look(_size._grow_button, [[200, "{\"version\":\"v3\"}"], [200, "{\"version\":\"v4\"}"], _land(-4, -26, 20, 30)])
    _check("both saves", _asked_for().slice(2), [SAVE, SAVE, LOOK])
    _check("the look is for the last one", _asked[4][1]["base"], "v4")
    _completed["_test_unsaved_strokes_are_saved_first"] = true


func _test_strokes_that_cannot_be_saved() -> void:
    for answer in [[502, ""], [200, "no version"]]:
        _asked = []
        _world.paint_terrain(5, 0, 5 if answer[0] == 502 else 6)
        _answers = [answer]
        _size._grow_button.pressed.emit()
        await _until("the words", func(): return _size._size_said.text.begins_with("Your painting is not saved yet"))
        _check("the engine is not asked", _asked_for(), [SAVE])
        _check("closed", [_size._form, _panel._terrain_list.visible], ["", true])
        _check("the strokes are kept", _saver.unsaved(), true)
    # The engine refuses them for good: they are gone, the land is loaded, and is looked at.
    _asked = []
    _answers = [[409, "{\"version\":\"v7\"}"], _load("v7", Vector2i(-4, -6), 20, 10), _land(-4, -26, 20, 30)]
    _size._grow_button.pressed.emit()
    await _until("the look", func(): return not _size._grow_go.disabled)
    _check("on the land as it is", [_asked[-1][0], _asked[-1][1]["base"]], [LOOK, "v7"])
    _completed["_test_strokes_that_cannot_be_saved"] = true


func _test_the_brush_is_away() -> void:
    var item: Control = _panel._terrain_list.get_child(1)
    var press := InputEventMouseButton.new()
    press.button_index = MOUSE_BUTTON_LEFT
    press.pressed = true
    _panel._on_terrain_item_input(press, item, 1)
    _check("a brush", _brush, [1])
    await _look(_size._grow_button, [_land(-4, -26, 20, 30)])
    _check("no brush", [_brush, _panel._selected_terrain_item, _panel._terrain_list.visible], [[1, 0], null, false])
    # Terrain mode is left and entered again.
    _panel._on_terrain_pressed()
    _panel._on_terrain_pressed()
    _check("the brushes", [_panel._terrain_list.visible, _size._form], [true, ""])
    await _look(_size._grow_button, [_land(-4, -26, 20, 30)])
    _panel.exit_terrain_mode()
    _check("closed", _size._form, "")
    # After a growth nobody paints before the new land is here.
    _panel._on_terrain_pressed()
    await _look(_size._grow_button, [_land(-4, -26, 20, 30)])
    _answers = [_land(-4, -26, 20, 30, {"version": "v2"})]
    _size._grow_go.pressed.emit()
    await _until("the answer", func(): return _size._form == "")
    _world.paint_terrain(5, 0, 5)
    _check("not painted", [_saver.unsaved(), _size._grow_button.disabled], [false, true])
    _answers = [_load("v2", Vector2i(-4, -26), 20, 30)]
    await _until("the land", func(): return _saver.loaded)
    _world.paint_terrain(5, 0, 5)
    _check("painted", [_saver.unsaved(), _size._grow_button.disabled], [true, false])
    _completed["_test_the_brush_is_away"] = true


func _test_take_back_refused() -> void:
    var way := [{"kind": "thing", "id": "w", "name": "Well", "x": 12, "y": -148}, {"kind": "person", "id": "a", "name": "Ann Putnam", "x": 1, "y": 1, "coming": false},
        {"kind": "person", "id": "j", "name": "John Ellis", "x": 1, "y": 1, "coming": true}, {"kind": "cart", "id": "ox", "name": "ox", "x": 3, "y": -140}]
    var refused := [409, JSON.stringify({"error": "x", "code": "in_use", "in_the_way": way})]
    await _look(_size._back_button, [refused])
    _check("who and what", _size._back_way.text, "Well, at 12, -148\nAnn Putnam is there\nJohn Ellis is on the way there\nA cart, at 3, -140")
    _check("the buttons", [_size._back_go.text, _size._back_close.text], ["Look again", "Back"])
    # They have left. When it is done, somebody has come back in this moment.
    _answers = [_land(-4, -1, 20, 5)]
    _size._back_go.pressed.emit()
    await _until("the look", func(): return _size._back_go.text == "Take it back" and not _size._back_go.disabled)
    _check("the list is gone", _size._back_way.visible, false)
    _answers = [refused]
    _size._back_go.pressed.emit()
    await _until("the refusal", func(): return _size._back_go.text == "Look again")
    _check("only looks and one try", _asked.map(func(a): return a[1]["dry_run"]), [true, true, false])
    _check("one can go back", [_size._back_close.text, _size._back_close.disabled], ["Back", false])
    _check("the list is there", [_size._back_way.visible, _size._form, _saver.loaded], [true, "back", true])
    # A whole wood.
    var many: Array = []
    for i in 30:
        many.append(way[0])
    _answers = [[409, JSON.stringify({"error": "x", "code": "in_use", "in_the_way": many})]]
    _size._back_go.pressed.emit()
    await _until("the list", func(): return _size._back_way.text.ends_with("and 22 more"))
    _completed["_test_take_back_refused"] = true


func _test_no_growth() -> void:
    await _look(_size._back_button, [[409, "{\"error\":\"x\",\"code\":\"no_growth\"}"]])
    _check("the words", _size._back_said.text.begins_with("There is no growth to take back."), true)
    _check("nothing to take back", _size._back_again, true)
    _completed["_test_no_growth"] = true


func _test_refusals() -> void:
    for c in [[400, "{\"error\":\"x\",\"code\":\"too_large\"}", "The land cannot get that large."], [403, "{\"error\":\"admin required\"}", "Only an admin"],
            [503, "{\"error\":\"the terrain can be saved again after the next start of the engine\"}", "The terrain can be saved again after the next start of the engine."],
            [502, "<html>", "That did not work (502)."], [200, "[]", "That did not work (200)."]]:
        _size._grow_said.text = ""
        await _look(_size._grow_button, [[c[0], c[1]]])
        _check("%d: %s" % [c[0], _size._grow_said.text], _size._grow_said.text.begins_with(c[2]), true)
        _check("%d: nothing to press" % c[0], _size._grow_go.disabled, true)
        _size._show_form("")
    # The growth itself: it may have been done, so the land is asked for.
    _size._grow_said.text = ""
    await _look(_size._grow_button, [_land(-4, -26, 20, 30)])
    _asked = []
    _answers = [[500, "{\"error\":\"the database does not say\"}"], _load("v2", Vector2i(-4, -26), 20, 30)]
    _size._grow_go.pressed.emit()
    await _until("the land", func(): return _saver.version == "v2")
    _check("asked", _asked_for(), [LOOK, LOAD])
    _check("the words", _size._size_said.text, "The database does not say.")
    _check("the land as it is", _size._size_label.text, "20 x 30 tiles")
    _completed["_test_refusals"] = true


func _test_somebody_else_changes_the_land() -> void:
    # Before the look, and the page has not heard of it.
    _answers = [[409, "{\"error\":\"x\",\"code\":\"changed\",\"version\":\"v2\"}"], _load("v2", Vector2i(-4, -6), 25, 10), _land(-4, -26, 25, 30)]
    _size._grow_button.pressed.emit()
    await _until("the second look", func(): return not _size._grow_go.disabled)
    _check("asked", _asked_for(), [LOOK, LOAD, LOOK])
    _check("for the new land", _asked[2][1]["base"], "v2")
    _check("from its size", _size._grow_said.text.begins_with("25 x 10 becomes 25 x 30"), true)
    # While the form is open.
    _asked = []
    _answers = [_load("v3", Vector2i(-4, -6), 26, 10), _land(-4, -26, 26, 30)]
    _world.reload_terrain()
    await _until("a look at it", func(): return _asked.size() == 2 and not _size._grow_go.disabled)
    _check("for the newest land", _asked[1][1]["base"], "v3")
    # Between the look and the growth.
    _asked = []
    _answers = [[409, "{\"error\":\"x\",\"code\":\"changed\",\"version\":\"v4\"}"], _load("v4", Vector2i(-4, -6), 27, 10)]
    _size._grow_go.pressed.emit()
    await _until("the land", func(): return _saver.version == "v4")
    _check("nothing was done", _size._size_said.text.begins_with("The land was changed by somebody else"), true)
    _check("the size", _size._size_label.text, "27 x 10 tiles")
    # The load of the new land fails. The form looks again by itself.
    _size.look_again = 0.7
    for form in [_size._grow_button, _size._back_button]:
        _asked = []
        var next: String = "v5" if form == _size._grow_button else "v6"
        _answers = [[409, "{\"error\":\"x\",\"code\":\"changed\"}"], [502, ""], [409, "{\"error\":\"x\",\"code\":\"changed\"}"], _load(next, Vector2i(-4, -6), 27, 10), _land(-4, -6, 27, 5)]
        form.pressed.emit()
        await _until("the look after all", func(): return _answers.is_empty() and not (_size._grow_go if form == _size._grow_button else _size._back_go).disabled)
        _check("asked", _asked_for(), [LOOK, LOAD, LOOK, LOAD, LOOK] if form == _size._grow_button else [BACK, LOAD, BACK, LOAD, BACK])
        _check("for the new land", _asked[-1][1]["base"], next)
        _size._show_form("")
    # The land never comes. That has an end, and a press begins anew.
    _size.look_again = 0.2
    for form in [_size._grow_button, _size._back_button]:
        _asked = []
        _answers = []
        for i in _size.MOST_LOOKS:
            _answers.append([409, "{\"error\":\"x\",\"code\":\"changed\"}"])
            _answers.append(_load("v6", Vector2i(-4, -6), 27, 10))
        form.pressed.emit()
        await _until("it gives up", func(): return "does not get here" in _size._grow_said.text + _size._back_said.text and _answers.is_empty())
        await create_timer(0.4).timeout
        _check("no more requests", _asked.size(), 2 * _size.MOST_LOOKS)
        _answers = [_land(-4, -6, 27, 5)]
        (_size._side_buttons["south"] if form == _size._grow_button else _size._back_go).pressed.emit()
        await _until("the look", func(): return _answers.is_empty() and not (_size._grow_go if form == _size._grow_button else _size._back_go).disabled)
        _size._show_form("")
    _completed["_test_somebody_else_changes_the_land"] = true


## Terrain mode is left while the engine works. The new land comes all the same.
func _test_left_while_it_grows() -> void:
    await _look(_size._grow_button, [_land(-4, -26, 20, 30)])
    _size._grow_go.pressed.emit()
    _panel.exit_terrain_mode()
    _panel._on_terrain_pressed()
    _check("no second one", _size._grow_button.disabled, true)
    _size._open("grow")
    _check("still closed", _size._form, "")
    _world.paint_terrain(5, 0, 5)
    _check("nobody paints on the old land", [_saver.unsaved(), _world.map_data[6][9]], [false, 2])
    _answers = [_land(-4, -26, 20, 30, {"version": "v2"}), _load("v2", Vector2i(-4, -26), 20, 30)]
    await _until("the new land", func(): return _saver.version == "v2")
    _check("the buttons work again", _size._grow_button.disabled, false)
    _world.paint_terrain(5, 0, 5)
    _check("and the brush", _saver.unsaved(), true)
    _completed["_test_left_while_it_grows"] = true


## Taking back saves the whole village, and the news of the smaller land is faster. The owner
## has left the form. In the second round the village could not be saved, so the engine has put
## the larger land back.
func _test_the_news_comes_first() -> void:
    await _look(_size._back_button, [_land(-4, -1, 20, 5)])
    _size._back_go.pressed.emit()
    await _until("it is sent", func(): return not _peers.is_empty())
    _panel.exit_terrain_mode()
    _panel._on_terrain_pressed()
    _saver.version = "small" # what event_client.gd and the load do
    _world.set_terrain_bytes(_ground(20, 5), 20, 5, Vector2i(-4, -1))
    _world.paint_terrain(5, 0, 5)
    _check("not yet", _saver.unsaved(), false)
    _asked = []
    _answers = [_land(-4, -1, 20, 5, {"version": "small", "dry_run": false})]
    await _until("the answer", func(): return not _size._busy)
    _check("no second load", [_asked_for(), _saver.loaded], [[BACK], true])
    _world.paint_terrain(5, 0, 5)
    _answers = [[200, "{\"version\":\"v9\"}"]]
    _saver.save()
    await _until("the stroke", func(): return not _saver.unsaved())
    _check("saved on the smaller land", _asked[1][1]["base"], "small")

    await _look(_size._back_button, [_land(-4, -1, 20, 3)])
    _size._back_go.pressed.emit()
    await _until("it is sent", func(): return not _peers.is_empty())
    _saver.version = "smaller"
    _world.set_terrain_bytes(_ground(20, 3), 20, 3, Vector2i(-4, -1))
    _asked = []
    # The first load fails, and the second is slow.
    _saver.load_again = 0.05
    _answers = [[500, "{\"error\":\"the village could not be saved, so the growth was not taken back\"}"], [502, ""]]
    await _until("the refusal", func(): return _answers.is_empty() and not _size._busy)
    await create_timer(0.2).timeout
    _world.paint_terrain(5, -1, 6)
    _check("nobody paints on the smaller land", [_saver.unsaved(), _saver.loaded, _world.map_height], [false, false, 3])
    _answers = [_load("v9", Vector2i(-4, -1), 20, 5)]
    await _until("the land from before", func(): return _saver.version == "v9")
    _check("asked", _asked_for(), [BACK, LOAD, LOAD])
    _check("its size", [_size._size_label.text, _saver.held, _saver.loaded], ["20 x 5 tiles", false, true])
    _check("the words", _size._size_said.text, "The village could not be saved, so the growth was not taken back.")
    _completed["_test_the_news_comes_first"] = true


## The admin chooses another side before the answer for the first one is here.
func _test_an_older_answer() -> void:
    _size._grow_button.pressed.emit()
    await create_timer(0.1).timeout
    _size._side_buttons["east"].pressed.emit()
    _answers = [_land(-4, -26, 20, 30)]
    await _until("the first answer", func(): return _answers.is_empty())
    await create_timer(0.05).timeout
    _check("not shown", [_size._grow_go.disabled, _size._grow_said.text], [true, ""])
    _answers = [_land(-4, -6, 40, 10)]
    await _until("the second", func(): return not _size._grow_go.disabled)
    _check("shown", [_size._grow_go.text, _size._grow_said.text.begins_with("20 x 10 becomes 40 x 10")], ["Add 20 columns in the east", true])
    _completed["_test_an_older_answer"] = true


func _test_what_was_growth() -> void:
    for c in [[-4, 0, 20, 4, "6 rows in the north were"], [-4, -6, 20, 9, "1 row in the south was"],
            [0, -6, 16, 10, "4 columns in the west were"], [-4, -6, 15, 10, "5 columns in the east were"]]:
        _check(c[4], _size._last_growth({"x": c[0], "y": c[1], "w": c[2], "h": c[3]}), c[4])
    _check("no time", _size._when(""), "an unknown day")
    _completed["_test_what_was_growth"] = true
