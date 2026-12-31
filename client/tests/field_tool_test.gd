extends SceneTree

## Headless harness for client/scripts/field_tool.gd (LLM-1635): an admin lays a whole field in
## the editor, puts a fence around one that stands, and removes them.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/field_tool_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The real editor panel and world.gd, against a small server in this process that gives the
## answers a test lines up. The engine's own half, with the same requests, is
## engine/sim/httpapi/field_handlers_test.go.

const TESTS := [
    "_test_look_lay_and_take_back",
    "_test_the_outline",
    "_test_a_part_with_another_crop",
    "_test_plants_in_no_field",
    "_test_change_a_field",
    "_test_give_a_field",
    "_test_changed_meanwhile",
    "_test_undo_that_is_lost",
    "_test_problems",
    "_test_an_older_answer",
    "_test_refused_after_the_look",
    "_test_nobody_harvests_it",
    "_test_unsaved_strokes_are_saved_first",
    "_test_the_ground_could_not_be_painted",
    "_test_a_fence_around_a_field",
    "_test_words_of_a_removal",
    "_test_left_in_the_middle",
    "_test_left_while_the_painting_is_saved",
    "_test_drawn_before_the_choices_are_here",
    "_test_a_piece_between_two_fields",
    "_test_something_else_is_selected",
    "_test_many_things_in_one_frame",
    "_test_a_season_at_once",
    "_test_the_button_is_under_scenes",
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
const OPTIONS := "GET admin/field/options"
const LAY := "POST admin/field/lay"
const FENCE := "POST admin/field/fence"
const DELETE := "POST admin/field/delete"
const MAKE := "POST admin/field/make"
const LOOK := "POST admin/field/look"
const CHANGE := "POST admin/field/change"
const GIVE := "POST admin/field/give"
const UNDO := "POST admin/field/undo"
const FIELD := "f1"

var _auth: Node = null
var _world: Node2D = null
var _saver: Node = null
var _panel: PanelContainer = null
var _tool: VBoxContainer = null
var _opened: Array = []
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
    root.size = Vector2i(1280, 720) # the handles are measured on the screen
    for t in TESTS:
        _start()
        await call(t)
        _check("%s: answers left" % t, _answers.size(), 0)
        _panel.free()
        _world.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.get(t, false), true)
    print("\n[field_tool_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[field_tool_test] ALL PASS")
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


func _start() -> void:
    _answers = []
    _asked = []
    _opened = []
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
    var grass := PackedByteArray()
    grass.resize(40 * 30)
    grass.fill(2)
    _world.set_terrain_bytes(grass, 40, 30, Vector2i.ZERO)
    _saver.version = "v1"
    _saver.loaded = true
    _panel = load("res://scripts/editor_panel.gd").new()
    root.add_child(_panel)
    # The part above the catalog asks too, and would take an answer that is meant for the field.
    _panel.connection_tool.send = func(_method: int, _route: String, _body: String, _answer: Callable) -> void: pass
    _panel.world = _world
    _tool = _panel.field_tool
    _tool.opened.connect(func(open: bool) -> void: _opened.append(open))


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
        peer.put_data(("HTTP/1.1 %d X\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s" % [answer[0], answer[1].to_utf8_buffer().size(), answer[1]]).to_utf8_buffer())


func _until(label: String, cond: Callable) -> void:
    var deadline := Time.get_ticks_msec() + 5000
    while not cond.call():
        if Time.get_ticks_msec() > deadline:
            _check(label, "timed out", "done")
            return
        await process_frame


func _options(corn_farmers := []) -> Array:
    var moses := [{"id": "moses", "name": "Moses James"}]
    return [200, JSON.stringify({"crops": [{"crop": "wheat", "name": "Wheat", "farmers": moses + [{"id": "ann", "name": "Ann"}]},
        {"crop": "carrots", "name": "Carrots", "farmers": moses}, {"crop": "corn", "name": "Corn", "farmers": corn_farmers}],
        "fences": [{"id": "zigzag", "name": "Zigzag Rail Fence"}, {"id": "ranch", "name": "Ranch Fence"}]})]


## A plan of the engine for the outline (2, 3) to (13, 12).
func _plan(more := {}) -> Array:
    var body := {"dry_run": true, "field_id": FIELD, "outline": {"x": 2, "y": 3, "w": 12, "h": 10}, "plants": 45, "problems": [], "warnings": [],
        "parts": [{"kind": "gate", "asset_id": "gate", "state": "default", "x": 200.0, "y": 109.0}], "earth": [{"x": 4, "y": 5}]}
    body.merge(more, true)
    return [200, JSON.stringify(body)]


func _at(x: int, y: int) -> Vector2:
    return Vector2(x, y) * 32 + Vector2(16, 16)


func _open() -> void:
    _answers = [_options()]
    _tool.open_lay()
    await _until("the choices", func(): return _tool._said.text.begins_with("Draw the outline"))
    _asked = []


## Draws an outline and waits for the plan of it.
func _draw(a := Vector2i(2, 3), b := Vector2i(13, 12), answer := _plan()) -> void:
    _answers = [answer]
    _tool.press(_at(a.x, a.y))
    _tool.drag_to(_at(b.x, b.y))
    _tool.release()
    await _until("the plan", func(): return _answers.is_empty() and (not _tool._go.disabled or _tool._warned.visible))


func _test_look_lay_and_take_back() -> void:
    _check("closed", [_tool.is_open(), _panel._field_scroll.visible, _panel._catalog_scroll.visible], [false, false, true])
    await _open()
    _check("open", [_opened, _panel._field_scroll.visible, _panel._catalog_scroll.visible, _tool._go.disabled, _tool._undo.visible], [[true], true, false, true, false])
    _check("the engine's first fence", _tool._fence, "zigzag")
    await _draw()
    _check("the look", _asked, [[LAY, {"crop": "wheat", "farmer": "moses", "fence": "zigzag", "x1": 2.0, "y1": 3.0, "x2": 13.0, "y2": 12.0, "dry_run": true}]])
    _check("in words", [_tool._said.text, _tool._warned.visible], ["12 x 10 tiles, 45 plants. The gate is at the top.", false])
    _check("the earth", _tool.ground._earth, [Vector2i(4, 5)])

    _asked = []
    _answers = [_plan({"dry_run": false, "undo": {"id": "s1", "what": "Field laid (wheat)"}})]
    _tool._go.pressed.emit()
    _check("nobody presses twice", [_tool._go.disabled, _tool._close.disabled], [true, true])
    _check("nor chooses", [_tool._crop_row.get_child(1).disabled, _tool._fence_row.get_child(1).disabled, _tool._farmer_box.disabled], [true, true, true])
    _tool._go.pressed.emit()
    _tool._change()
    _check("nor draws", _tool.press(_at(1, 1)), false)
    await _until("it is laid", func(): return _tool._said.text.begins_with("The field is laid"))
    _check("one field", [_asked.size(), _asked[0][1]["dry_run"]], [1, false])
    _check("ready for the next one", [_tool.ground.has_outline(), _tool._go.disabled, _tool._undo.visible, _saver.held], [false, true, true, false])
    _check("what the owner reads", _tool._said.text, "The field is laid, with 45 plants. Draw the next one, or close.")

    _asked = []
    _answers = [[200, JSON.stringify({"what": "Field laid (wheat)", "go": 45})]]
    _tool._undo.pressed.emit()
    var open: Array = []
    _tool.asking.connect(func(is_open: bool) -> void: open.append(is_open))
    await _until("the question", func(): return _tool._confirm.visible)
    _check("it only asks", _asked, [[UNDO, {"id": "s1", "dry_run": true}]])
    _check("in words", [_tool._confirm._label.text, _tool._confirm._yes.text], ["Undo this change? Field laid (wheat)\n45 plants go.\nThe earth stays as it is now.", "Undo it"])
    var escape := InputEventKey.new()
    escape.keycode = KEY_ESCAPE
    escape.pressed = true
    _tool._confirm._input(escape)
    _check("Escape is a no", [_tool._confirm.visible, _asked.size(), open], [false, 1, [true, false]])
    _answers = [[200, JSON.stringify({"what": "Field laid (wheat)", "go": 45})]]
    _tool._undo.pressed.emit()
    await _until("the question again", func(): return _tool._confirm.visible)
    _answers = [[200, JSON.stringify({"what": "Field laid (wheat)", "go": 45, "undo": {"id": "s0", "what": "Field removed (corn)"}})]]
    _tool._confirm._yes.pressed.emit()
    await _until("it is gone", func(): return _tool._said.text == "The change is undone.")
    _check("undone", _asked[2], [UNDO, {"id": "s1", "dry_run": false}])
    _check("and the one before it is next", _tool._undo.text, "Undo: Field removed (corn)…")
    _tool.close()
    _check("closed again", [_opened, _panel._catalog_scroll.visible, _tool.ground.visible], [[true, false], true, false])
    _completed["_test_look_lay_and_take_back"] = true


## Drawn from any corner, pulled at each handle, moved, and put back.
func _test_the_outline() -> void:
    await _open()
    var draw := func(a: Vector2i, b: Vector2i) -> Rect2i:
        _tool.press(_at(a.x, a.y))
        _tool.drag_to(_at(b.x, b.y))
        _tool._drag = ""
        return _tool.ground.outline
    var whole := Rect2i(5, 6, 10, 8)
    _check("from the north-west", draw.call(Vector2i(5, 6), Vector2i(14, 13)), whole)
    _tool.ground.outline = Rect2i()
    _check("from the south-east", draw.call(Vector2i(14, 13), Vector2i(5, 6)), whole)
    var places: Dictionary = _tool.ground.handle_places()
    _check("handles", [places.size(), places[Vector2i(-1, -1)], places[Vector2i(1, 0)]], [8, Vector2(5, 6) * 32, Vector2(15 * 32, 10 * 32)])
    for c in [[Vector2i(1, 0), Vector2i(18, 0), Rect2i(5, 6, 14, 8)], [Vector2i(-1, 0), Vector2i(3, 0), Rect2i(3, 6, 12, 8)],
            [Vector2i(0, 1), Vector2i(0, 9), Rect2i(5, 6, 10, 4)], [Vector2i(-1, -1), Vector2i(7, 7), Rect2i(7, 7, 8, 7)],
            [Vector2i(1, 0), Vector2i(2, 0), Rect2i(2, 6, 4, 8)]]: # over the other side
        _tool.ground.outline = whole
        _tool.press(_tool.ground.handle_places()[c[0]])
        _tool.drag_to(_at(c[1].x, c[1].y))
        _check("handle %s to %s" % [c[0], c[1]], _tool.ground.outline, c[2])
        _tool.cancel_drag()
        _check("put back", [_tool.ground.outline, _tool.dragging()], [whole, false])
    _check("moved", draw.call(Vector2i(8, 9), Vector2i(10, 8)), Rect2i(7, 5, 10, 8))
    _tool.ground.outline = whole
    _check("a press beside it draws another one", draw.call(Vector2i(25, 20), Vector2i(27, 21)), Rect2i(25, 20, 3, 2))
    _tool.press(_at(2, 2))
    _tool.ground.outline = Rect2i()
    _tool._before = Rect2i()
    _tool.cancel_drag()
    _check("nothing to ask", [_tool._go.disabled, _asked], [true, []])
    _tool._timer.stop()
    _completed["_test_the_outline"] = true


## Carrots in a field of wheat: a rectangle that is drawn inside. It goes with the outline, and
## is asked for with it.
func _test_a_part_with_another_crop() -> void:
    await _open()
    var parts := func() -> Array: return _tool._bed_list.get_children().map(func(button): return button.text)
    _check("no part before there is a field", [_tool._bed_row.get_child_count(), _tool._bed_row.get_child(0).text, _tool._bed_row.get_child(0).disabled], [2, "+ Carrots", true])
    _tool._farmer_box.item_selected.emit(1)
    await _draw()
    _check("Ann", _asked[0][1]["farmer"], "ann")
    _answers = [_plan()]
    _tool._bed_row.get_child(0).pressed.emit()
    await _until("asked", func(): return _answers.is_empty() and not _tool._go.disabled)
    _check("what to do", _tool._said.text, "12 x 10 tiles, 45 plants. The gate is at the top. Now draw the part for carrots inside of it.")

    _tool.press(_at(30, 20))
    _tool.drag_to(_at(33, 22))
    _answers = [_plan()]
    _tool.release()
    await _until("asked", func(): return _answers.is_empty() and not _tool._go.disabled)
    _check("beside the field is no part, and he can try again", [_tool._beds, _tool._bed_crop, _tool.ground.outline], [[], "carrots", Rect2i(2, 3, 12, 10)])

    _asked = []
    _tool.press(_at(5, 12))
    _tool.drag_to(_at(1, 6))
    _check("drawn as far as the fence", _tool.ground.beds, [Rect2i(3, 6, 3, 6)] as Array[Rect2i])
    _answers = [_plan({"crops": [{"crop": "wheat", "name": "Wheat", "plants": 30}, {"crop": "carrots", "name": "Carrots", "plants": 15}]})]
    _tool.release()
    await _until("asked", func(): return _answers.is_empty() and not _tool._go.disabled)
    var bed := {"crop": "carrots", "x1": 1.0, "y1": 6.0, "x2": 5.0, "y2": 12.0}
    _check("asked with it, for the one who harvests both", [_asked[-1][1].get("beds"), _asked[-1][1]["crop"], _asked[-1][1]["farmer"]], [[bed], "wheat", "moses"])
    _check("in words", [_tool._said.text, parts.call()], ["12 x 10 tiles, 45 plants: 30 wheat and 15 carrots. The gate is at the top.", ["Take out: carrots, 3 x 6"]])

    # Moved, and put back.
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(10, 9))
    _check("it goes with the field", [_tool.ground.outline, _tool.ground.beds], [Rect2i(4, 4, 12, 10), [Rect2i(5, 7, 3, 6)] as Array[Rect2i]])
    _tool.cancel_drag()
    _check("put back", [_tool.ground.outline, _tool._beds[0]["rect"]], [Rect2i(2, 3, 12, 10), Rect2i(1, 6, 5, 7)])
    # A side pulled over it: nothing of it is left.
    _tool.press(_tool.ground.handle_places()[Vector2i(-1, 0)])
    _tool.drag_to(_at(6, 6))
    _check("nothing of it is inside", _tool.ground.beds.size(), 0)
    _tool.cancel_drag()
    _check("it is there again", parts.call(), ["Take out: carrots, 3 x 6"])
    # A second one is begun, and given up.
    _tool._bed_row.get_child(1).pressed.emit()
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(10, 10))
    _check("two", _tool.ground.beds.size(), 2)
    _tool.cancel_drag()
    _check("one again", [_tool.ground.beds.size(), _tool._bed_crop], [1, ""])
    _tool._bed_list.get_child(0).pressed.emit()
    _check("taken out", [_tool._beds, parts.call(), _tool.ground.beds.size()], [[], [], 0])

    # All of it in the crop of a part, and corn, which nobody harvests with it.
    _tool._beds = [{"crop": "carrots", "rect": Rect2i(3, 4, 4, 4)}, {"crop": "corn", "rect": Rect2i(8, 4, 3, 3)}]
    _tool._beds_changed()
    # Two of the same with another between them: the button takes out its own.
    var same := {"crop": "carrots", "rect": Rect2i(4, 5, 4, 4)}
    _tool._beds = [same, {"crop": "corn", "rect": Rect2i(3, 4, 6, 6)}, same.duplicate()]
    _tool._beds_changed()
    _tool._bed_list.get_child(2).pressed.emit()
    _check("the last one", _tool._beds.map(func(one): return one["crop"]), ["carrots", "corn"])
    _check("carrots under the corn are none", _tool._crops_here(), ["wheat", "corn"])
    _tool._beds = [{"crop": "carrots", "rect": Rect2i(3, 4, 4, 4)}, {"crop": "corn", "rect": Rect2i(8, 4, 3, 3)}]
    _tool._beds_changed()
    _check("nobody for all three", _tool._farmer_note.text, "Nobody in the village harvests wheat, carrots and corn.")
    _tool._crop_row.get_child(1).pressed.emit()
    _check("carrots are no part of carrots", _tool._beds.map(func(one): return one["crop"]), ["corn"])
    _tool._beds = [{"crop": "corn", "rect": Rect2i(3, 4, 6, 6)}, {"crop": "wheat", "rect": Rect2i(5, 5, 6, 2)}, {"crop": "wheat", "rect": Rect2i(10, 9, 2, 2)}]
    _tool._crop_row.get_child(0).pressed.emit()
    _check("wheat over the corn stays wheat", _tool._beds.map(func(one): return [one["crop"], one["rect"].position.x]), [["corn", 3], ["wheat", 5]])
    _tool._timer.stop()
    _tool.close()
    _answers = [_options()]
    _tool.open_lay()
    await _until("a clean form", func(): return _tool._said.text.begins_with("Draw the outline"))
    _check("without parts", [_tool._beds, _tool.ground.beds.size()], [[], 0])
    _completed["_test_a_part_with_another_crop"] = true


## Wheat that stands in no field is made one, with its neighbors.
func _test_plants_in_no_field() -> void:
    var catalog := root.get_node("Catalog")
    var kept: Dictionary = catalog.assets
    catalog.assets = {"wheat": {"id": "wheat", "category": "crops", "field_crop": "wheat"}, "apple": {"id": "apple", "category": "crops"}}
    _tool.show_selected([], "a1", "apple")
    _check("an apple tree", _tool.parts_box.visible, false)
    _tool.show_selected([], "w1", "wheat")
    _check("wheat", [_tool.parts_box.visible, _tool._make.visible, _tool._add_fence.visible, _tool._drop_field.visible, _tool._shared_note.visible], [true, true, false, false, false])
    _answers = [[200, JSON.stringify({"plants": 134, "key": "k1", "crops": [{"crop": "wheat", "name": "Wheat", "plants": 52}, {"crop": "carrots", "name": "Carrots", "plants": 82}]})]]
    _tool._make.pressed.emit()
    await _until("the question", func(): return _tool._confirm.visible)
    _check("which plants", [_tool._confirm._label.text.get_slice("\n", 0), _tool._confirm._no.text], ["Make one field of all that stands here together: 52 wheat and 82 carrots?", "Not now"])
    _check("it only asks", _asked, [[MAKE, {"object_id": "w1", "dry_run": true}]])
    # Meanwhile somebody has placed another one: he is asked again.
    _answers = [[409, JSON.stringify({"code": "changed", "error": "x"})], [200, JSON.stringify({"plants": 135, "key": "k2", "crops": [{"crop": "wheat", "name": "Wheat", "plants": 135}]})]]
    _tool._confirm._yes.pressed.emit()
    await _until("asked again", func(): return _asked.size() == 3 and _tool._confirm.visible)
    _check("as it is now", _tool._confirm._label.text.get_slice("\n", 0), "Make one field of all that stands here together: 135 wheat?")
    _answers = [[200, JSON.stringify({"plants": 135, "field_id": "f9"})]]
    _tool._confirm._yes.pressed.emit()
    await _until("it is one", func(): return _asked.size() == 4 and not _tool._busy)
    _check("made", _asked[3], [MAKE, {"object_id": "w1", "key": "k2", "dry_run": false}])
    # The page hears of the tag while the plant is still selected.
    _panel._obj_tags_current_id = "w1"
    _panel.apply_object_tags_external("w1", ["field:f9"])
    _check("now it is part of a field", [_tool._make.visible, _tool._add_fence.visible, _tool._selected_id], [false, true, "f9"])
    # Something else is selected while the engine is asked.
    _tool.show_selected([], "w2", "wheat")
    _tool._make.pressed.emit()
    _tool.show_selected([], "w3", "wheat")
    _answers = [[200, JSON.stringify({"plants": 5, "crops": []})]]
    await _until("the late answer", func(): return _answers.is_empty())
    await create_timer(0.1).timeout
    _check("no question", _tool._confirm.visible, false)
    catalog.assets = kept
    _completed["_test_plants_in_no_field"] = true


func _stands(x := 2, w := 12) -> Array:
    return [200, JSON.stringify({"field_id": FIELD, "outline": {"x": x, "y": 3, "w": w, "h": 10}, "fence": "zigzag", "key": "k%d" % w,
        "crops": [{"crop": "wheat", "name": "Wheat", "plants": 30}, {"crop": "carrots", "name": "Carrots", "plants": 15}]})]


## A thing that stands, with the tags and the asset.
func _thing(id: String, asset: String, tags: Array) -> Node2D:
    var node := Node2D.new()
    node.set_meta("tags", tags)
    node.set_meta("asset_id", asset)
    _world.add_child(node)
    _world.placed_objects[id] = node
    return node


## A field that stands is pulled larger and moved. What stands is faint while the plan shows it
## elsewhere.
func _test_change_a_field() -> void:
    var catalog := root.get_node("Catalog")
    var kept: Dictionary = catalog.assets
    catalog.assets = {"wheat": {"id": "wheat", "category": "crops", "field_crop": "wheat"}, "crib": {"id": "crib", "category": "prop"}, "rail": {"id": "rail", "category": "fence"}}
    var plant := _thing("w1", "wheat", ["field:" + FIELD])
    plant.modulate.a = 0.9
    var crib := _thing("c1", "crib", ["field:" + FIELD])
    var post := _thing("p1", "rail", ["field:" + FIELD, "fence-run:" + FIELD])
    var shared := _thing("p2", "rail", ["field:" + FIELD, "fence-run:" + FIELD, "field:b", "fence-run:b"])
    var other := _thing("w2", "wheat", ["field:b"])
    var clear := func() -> Array: return [plant, crib, post, shared, other].map(func(node): return snappedf(node.modulate.a, 0.01))
    _tool.show_selected(["field:" + FIELD])
    _check("offered", _tool._alter.visible, true)
    _answers = [_options(), _stands()]
    _tool._alter.pressed.emit()
    await _until("how it stands", func(): return _tool._was.has_area())
    _check("asked", _asked[1], [LOOK, {"field_id": FIELD}])
    _check("its outline, with handles", [_tool.ground.outline, _tool.ground.handles, _tool._go.disabled, _tool._go.text], [Rect2i(2, 3, 12, 10), true, true, "Change the field"])
    _check("no choices", [_tool._choices.visible, _tool._fence_box.visible], [false, false])
    _check("in words", _tool._said.text.begins_with("30 wheat and 15 carrots, 12 x 10 tiles."), true)
    _check("a press beside it is the camera's", [_tool.press(_at(30, 20)), _tool.dragging()], [false, false])

    _asked = []
    _tool.press(_tool.ground.handle_places()[Vector2i(1, 0)])
    _tool.drag_to(_at(17, 8))
    _answers = [_plan({"outline": {"x": 2, "y": 3, "w": 16, "h": 10}, "plants": 60, "new": 15, "gone": 0})]
    _tool.release()
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("larger", _asked, [[CHANGE, {"field_id": FIELD, "key": "k12", "dx": 0.0, "dy": 0.0, "x1": 2.0, "y1": 3.0, "x2": 17.0, "y2": 12.0, "dry_run": true}]])
    _check("in words", _tool._said.text, "16 x 10 tiles, 60 plants. New: 15. The gate is at the top.")
    _check("what the plan shows is faint, the crib and the neighbor's are not", clear.call(), [0.3, 1.0, 0.3, 1.0, 1.0])

    # Then moved. The plan goes along with the hand, and a drag that is given up changes nothing.
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(11, 7))
    _check("along with the hand", [_tool._shift, _tool.ground._parts.position], [Vector2i(3, -1), Vector2(96, -32)])
    _tool.cancel_drag()
    _check("put back", [_tool._shift, _tool.ground.outline, _tool.ground._parts.position], [Vector2i.ZERO, Rect2i(2, 3, 16, 10), Vector2.ZERO])
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(11, 7))
    _asked = []
    _answers = [_plan({"outline": {"x": 5, "y": 2, "w": 16, "h": 10}, "plants": 58, "new": 15, "gone": 2,
        "parts": [{"kind": "crib", "asset_id": "crib", "state": "", "x": 0.0, "y": 0.0}]})]
    _tool.release()
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("moved and larger", [_asked[-1][1]["dx"], _asked[-1][1]["dy"], _asked[-1][1]["x1"], _asked[-1][1]["x2"]], [3.0, -1.0, 5.0, 20.0])
    _check("in words", _tool._said.text, "16 x 10 tiles, 58 plants. New: 15. Taken away: 2. The crib stands beside it.")
    _check("the crib goes along", clear.call(), [0.3, 0.3, 0.3, 1.0, 1.0])

    # Pulled in again, so that the crib can stand where it is: it is clear again.
    _tool.press(_tool.ground.handle_places()[Vector2i(1, 0)])
    _tool.drag_to(_at(19, 7))
    _answers = [_plan()]
    _tool.release()
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("the crib is clear again", clear.call(), [0.3, 1.0, 0.3, 1.0, 1.0])

    _asked = []
    _answers = [_plan({"dry_run": false, "undo": {"id": "s2", "what": "Field changed (wheat and carrots)"}}), _stands(5, 16)]
    _tool._go.pressed.emit()
    await _until("it is changed", func(): return _tool._said.text.begins_with("The field is changed."))
    _check("once, and then how it stands", _asked.map(func(a): return a[0]), [CHANGE, LOOK])
    _check("all is clear again", [clear.call(), _tool._was, _tool._shift, _tool._go.disabled], [[0.9, 1.0, 1.0, 1.0, 1.0], Rect2i(5, 3, 16, 10), Vector2i.ZERO, true])
    _check("to undo", [_tool._undo.visible, _tool._undo.text], [true, "Undo: Field changed (wheat and carrots)…"])

    # Pulled and pulled back: nobody is asked, and it cannot be pressed.
    _asked = []
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(9, 8))
    _tool.drag_to(_at(8, 8))
    _tool.release()
    await create_timer(0.1).timeout
    _check("as it stands", [_asked, _tool._go.disabled, _tool._said.text], [[], true, "16 x 10 tiles, as it stands."])

    # Left in the middle: what stands is clear.
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(12, 8))
    _answers = [_plan()]
    _tool.release()
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("faint", plant.modulate.a < 0.5, true)
    _tool.close()
    _check("clear", clear.call(), [0.9, 1.0, 1.0, 1.0, 1.0])
    catalog.assets = kept
    _completed["_test_change_a_field"] = true


## A field gets another farmer. Who can have it, and what comes with it, the engine says.
func _test_give_a_field() -> void:
    var stands: Dictionary = JSON.parse_string(_stands()[1])
    stands.merge({"farmer": "Moses James", "takers": [{"id": "ann", "name": "Ann"}, {"id": "hannah", "name": "Hannah Boggs"}]})
    var given := func(to: String, more := {}) -> Array:
        var body := {"from": "Moses James", "to": to, "lines": [{"name": "Wheat", "max": 30}, {"name": "Carrots", "max": 20}], "crib": "", "baskets": 0, "key": "g-" + to}
        body.merge(more, true)
        return _plan({"parts": [], "given": body})
    _tool.show_selected(["field:" + FIELD])
    _check("offered", _tool._give.visible, true)
    _answers = [_options(), [200, JSON.stringify(stands)], given.call("Ann")]
    _tool._give.pressed.emit()
    await _until("the look", func(): return not _tool._go.disabled)
    _check("asked", _asked.slice(1), [[LOOK, {"field_id": FIELD}], [GIVE, {"field_id": FIELD, "key": "k12", "farmer": "ann", "dry_run": true}]])
    _check("only the farmer is chosen", [_tool._choices.visible, _tool._fence_box.visible, _tool._farmer_box.visible, _tool._farmer_box.item_count, _tool.ground.handles, _tool.press(_at(5, 5))],
        [false, false, true, 2, false, false])
    _check("what Ann gets", [_tool._said.text, _tool._go.text], ["Ann will harvest it, and keep up to 30 wheat and up to 20 carrots in stock. Moses James will not go there any more.", "Give the field"])
    _asked = []
    _answers = [given.call("Hannah Boggs", {"crib": "goes", "baskets": 400})]
    _tool._farmer_box.item_selected.emit(1)
    await _until("asked for Hannah", func(): return _asked.size() == 1 and not _tool._go.disabled)
    _check("Hannah", [_asked[0][1]["farmer"], _tool._said.text.ends_with("\nThe crib goes along, with 400 baskets of corn.")], ["hannah", true])
    _check("a crib that stays, and a new one", _tool.given_words({"given": {"from": "Moses James", "to": "Ann", "lines": [{"name": "Corn", "max": 10}], "crib": "stays"}, "parts": [{"kind": "crib"}]}),
        "Ann will harvest it, and keep up to 10 corn in stock. Moses James will not go there any more.\nThe crib stays with Moses James, for the other corn.\nA new crib comes beside the field.")

    _asked = []
    var done: Dictionary = JSON.parse_string(given.call("Hannah Boggs")[1])
    done["undo"] = {"id": "s3", "what": "Field given away to Hannah Boggs (wheat and carrots)"}
    _answers = [[200, JSON.stringify(done)]]
    _tool._go.pressed.emit()
    await _until("given", func(): return _tool._said.text == "The field is given to Hannah Boggs.")
    _check("once", [_asked, _tool._go.disabled, _tool._farmer_part.visible, _tool._undo.visible], [[[GIVE, {"field_id": FIELD, "key": "g-Hannah Boggs", "farmer": "hannah", "dry_run": false}]], true, false, true])
    _tool.close()

    stands["takers"] = []
    _answers = [_options(), [200, JSON.stringify(stands)]]
    _tool.open_give(FIELD)
    await _until("nobody", func(): return _tool._farmer_note.visible and _answers.is_empty())
    await create_timer(0.1).timeout
    _check("nobody can have it", [_tool._farmer_note.text.begins_with("There is nobody"), _tool._farmer_box.visible, _tool._go.disabled], [true, false, true])
    # The form for a new field has its choices again.
    _answers = [_options()]
    _tool.open_lay()
    await _until("the choices", func(): return _tool._said.text.begins_with("Draw the outline"))
    _check("a new field", [_tool._choices.visible, _tool._farmer_part.visible, _tool._farmer_box.visible, _tool._farmer_note.visible, _tool._fence_box.visible], [true, true, true, false, true])
    _completed["_test_give_a_field"] = true


func _test_changed_meanwhile() -> void:
    _answers = [_options(), _stands()]
    _tool.open_change(FIELD)
    await _until("how it stands", func(): return _tool._was.has_area())
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(12, 8))
    _answers = [[409, JSON.stringify({"code": "changed", "error": "x"})]]
    _tool.release()
    await _until("it is asked how it stands", func(): return _tool._key == "")
    _check("nobody draws until that is known", [_tool.press(_at(8, 8)), _tool.dragging(), _tool._go.disabled], [false, false, true])
    _answers = [_stands(4, 9)]
    await _until("how it stands now", func(): return _tool._was == Rect2i(4, 3, 9, 10))
    _check("said, and nothing is moved", [_tool._said.text.begins_with(_tool.CHANGED), _tool._shift, _tool._go.disabled], [true, Vector2i.ZERO, true])
    # And gone.
    _tool.press(_at(8, 8))
    _tool.drag_to(_at(9, 8))
    _answers = [[404, JSON.stringify({"error": "field not found"})], [404, JSON.stringify({"error": "field not found"})]]
    _tool.release()
    await _until("said", func(): return _tool._warned.visible)
    _check("it is gone", [_tool._warned.text, _tool._go.disabled, _tool.press(_at(8, 8)), _tool.ground.has_outline()], ["This field is gone.", true, false, false])
    _completed["_test_changed_meanwhile"] = true


## A step that cannot be undone any more is said, and the one before it is next.
func _test_undo_that_is_lost() -> void:
    var options: Dictionary = JSON.parse_string(_options()[1])
    options["undo"] = {"id": "s5", "what": "Field changed (corn)"}
    _answers = [[200, JSON.stringify(options)]]
    _tool.open_lay()
    await _until("the choices", func(): return _tool._said.text.begins_with("Draw the outline"))
    _check("a change of before", _tool._undo.text, "Undo: Field changed (corn)…")
    options["undo"] = {"id": "s4", "what": "Field laid (corn)"}
    _answers = [[409, JSON.stringify({"code": "undo_lost", "error": "it was changed"})], [200, JSON.stringify(options)]]
    _tool._undo.pressed.emit()
    await _until("the next one", func(): return _tool._undo.text == "Undo: Field laid (corn)…")
    _check("no question", _tool._confirm.visible, false)
    # The engine is asked again, and a newer change tells of itself before the answer comes.
    _answers = [[409, JSON.stringify({"code": "undo_lost", "error": "it was changed"})]]
    _asked = []
    _tool._undo.pressed.emit()
    await _until("asked", func(): return _asked.size() == 1)
    await create_timer(0.1).timeout
    _tool._note_undo({"undo": {"id": "s9", "what": "Field laid (wheat)"}})
    _answers = [[200, JSON.stringify(options)]]
    await _until("the late answer", func(): return _answers.is_empty())
    await create_timer(0.1).timeout
    _check("the newer one stays", _tool._undo_step["id"], "s9")
    _check("words", _tool.undo_words({"what": "Field laid (corn)", "go": 20, "baskets": 100}), "Undo this change? Field laid (corn)\n20 plants go.\nThe crib goes, with 100 baskets of corn.\nThe earth stays as it is now.")
    _completed["_test_undo_that_is_lost"] = true


func _test_problems() -> void:
    await _open()
    var problems: Array = []
    for i in 7:
        problems.append({"code": "thing", "text": "Thing %d is in the way." % i, "tiles": [{"x": i, "y": 4}]})
    await _draw(Vector2i(2, 3), Vector2i(13, 12), _plan({"problems": problems}))
    _check("nothing to press", _tool._go.disabled, true)
    _check("the first five", _tool._warned.text.split("\n").size(), 6)
    _check("and how many more", _tool._warned.text.ends_with("And 2 more."), true)
    _check("where", _tool.ground._bad.size(), 7)
    # Another crop: asked again, and the red is gone meanwhile.
    _answers = [_plan({"warnings": ["What does not fit is lost."], "parts": [{"kind": "crib", "asset_id": "crib", "state": "", "x": 0.0, "y": 0.0}]})]
    _tool._crop_row.get_child(1).pressed.emit()
    _check("asked again", [_tool.ground._bad, _tool._go.disabled], [[], true])
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("asked for", _asked[1][1]["crop"], "carrots")
    _check("a warning stops nothing", [_tool._said.text, _tool._warned.text], ["12 x 10 tiles, 45 plants. A crib comes with it.", "What does not fit is lost."])
    # And no fence.
    _answers = [_plan()]
    _tool._fence_row.get_child(2).pressed.emit()
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("asked for", _asked[2][1]["fence"], "")
    _completed["_test_problems"] = true


## The outline has changed since the engine was asked: its answer is not shown.
func _test_an_older_answer() -> void:
    await _open()
    _tool.press(_at(2, 3))
    _tool.drag_to(_at(5, 6))
    _tool._look()
    _tool.drag_to(_at(13, 12))
    _tool._timer.stop()
    _answers = [_plan({"plants": 4})]
    await _until("the old answer", func(): return _answers.is_empty())
    await create_timer(0.1).timeout
    _check("not shown", [_tool._go.disabled, _tool._said.text], [true, "12 x 10 tiles"])
    _answers = [_plan()]
    _tool.release()
    await _until("the new one", func(): return not _tool._go.disabled)
    _completed["_test_an_older_answer"] = true


func _test_refused_after_the_look() -> void:
    await _open()
    await _draw()
    _answers = [[409, JSON.stringify({"code": "refused", "error": "the field cannot be laid: Oak.", "problems": [{"code": "on_line", "text": "On the line of the fence: Oak.", "tiles": [{"x": 2, "y": 5}]}]})]]
    _tool._go.pressed.emit()
    await _until("the refusal", func(): return _tool._warned.visible)
    _check("said, and shown", [_tool._warned.text, _tool.ground._bad, _tool._undo.visible, _tool.ground.has_outline()], ["On the line of the fence: Oak.", [Vector2i(2, 5)], false, true])
    for c in [[409, {"code": "farmer", "error": "x"}, "The farmer does not harvest that any more. Open the form again."], [403, {}, "Only an admin of this village can do that."],
            [500, {"error": "the village did not answer"}, "The village did not answer."]]:
        await _draw(Vector2i(20, 3), Vector2i(25, 12), [c[0], JSON.stringify(c[1])])
        _check("%d" % c[0], [_tool._warned.text, _tool._go.disabled], [c[2], true])
        _tool.ground.outline = Rect2i()
    _completed["_test_refused_after_the_look"] = true


func _test_nobody_harvests_it() -> void:
    await _open()
    _tool._crop_row.get_child(2).pressed.emit()
    _check("said", [_tool._farmer_note.visible, _tool._farmer_note.text, _tool._farmer_box.visible], [true, "Nobody in the village harvests corn.", false])
    _tool.press(_at(2, 3))
    _tool.drag_to(_at(13, 12))
    _tool.release()
    await create_timer(0.1).timeout
    _check("nobody is asked", [_asked, _tool._go.disabled], [[], true])
    # Back to wheat, for the second farmer.
    _answers = [_plan()]
    _tool._crop_row.get_child(0).pressed.emit()
    _tool._farmer_box.item_selected.emit(1)
    await _until("the plan", func(): return not _tool._go.disabled)
    _check("Ann", _asked[0][1]["farmer"], "ann")
    _completed["_test_nobody_harvests_it"] = true


func _test_unsaved_strokes_are_saved_first() -> void:
    await _open()
    await _draw()
    _world.paint_terrain(30, 20, 5)
    _asked = []
    _answers = [[200, "{\"version\":\"v2\"}"], _plan({"dry_run": false})]
    _tool._go.pressed.emit()
    await _until("it is laid", func(): return _tool._said.text.begins_with("The field is laid"))
    _check("first the painting", _asked.map(func(a): return a[0]), ["PUT terrain", LAY])
    # A painting that cannot be saved: nothing is laid.
    await _draw(Vector2i(20, 3), Vector2i(31, 12))
    _world.paint_terrain(31, 21, 5)
    _asked = []
    _answers = [[500, "{}"]]
    _tool._go.pressed.emit()
    await _until("the words", func(): return _tool._warned.visible)
    _check("not laid", [_asked.size(), _tool._said.text.begins_with("The field is laid"), _saver.held], [1, false, false])
    _check("he can try again", _tool._go.disabled, false)
    _completed["_test_unsaved_strokes_are_saved_first"] = true


func _test_the_ground_could_not_be_painted() -> void:
    await _open()
    await _draw()
    _answers = [_plan({"dry_run": false, "ground": "the earth is not painted"})]
    _tool._go.pressed.emit()
    await _until("it is laid", func(): return _tool._said.text.begins_with("The field is laid"))
    _check("said", [_tool._warned.visible, _tool._warned.text.contains("Dirt brush")], [true, true])
    _completed["_test_the_ground_could_not_be_painted"] = true


## A thing of a field is selected: what can be done with the field depends on its fence.
func _test_a_fence_around_a_field() -> void:
    _tool.show_selected(["business"])
    _check("no field", _tool.parts_box.visible, false)
    _tool.show_selected(["field:" + FIELD])
    _check("without a fence", [_tool.parts_box.visible, _tool._add_fence.visible, _tool._drop_fence.visible], [true, true, false])
    _answers = [_options(), _plan({"plants": 0})]
    _tool._add_fence.pressed.emit()
    await _until("the line", func(): return not _tool._go.disabled)
    _check("asked", _asked[1], [FENCE, {"field_id": FIELD, "fence": "zigzag", "dry_run": true}])
    _check("the outline is the engine's", [_tool.ground.outline, _tool.ground.handles, _tool._said.text], [Rect2i(2, 3, 12, 10), false, "12 x 10 tiles. The gate is at the top."])
    _check("no choice of a crop, and none of no fence", [_tool._choices.visible, _tool._fence_row.get_child_count(), _tool.press(_at(5, 5))], [false, 2, false])
    _answers = [_plan({"dry_run": false, "plants": 0})]
    _tool._go.pressed.emit()
    await _until("it stands", func(): return _tool._said.text == "The fence stands.")
    _tool.close()

    var post := Node2D.new()
    post.set_meta("tags", ["field:" + FIELD, "fence-run:" + FIELD])
    _world.add_child(post)
    _world.placed_objects["p"] = post
    _tool.show_selected(["field:" + FIELD])
    _check("with a fence", [_tool._add_fence.visible, _tool._drop_fence.visible], [false, true])
    _asked = []
    _tool._drop_fence.pressed.emit()
    _check("asked at once", [_tool._confirm.visible, _asked], [true, []])
    _answers = [[200, JSON.stringify({"fence": 36})]]
    _tool._confirm._yes.pressed.emit()
    await _until("the removal", func(): return _asked.size() == 1 and not _tool._busy)
    _check("only the fence", _asked[0], [DELETE, {"field_id": FIELD, "only_fence": true}])
    _completed["_test_a_fence_around_a_field"] = true


func _test_words_of_a_removal() -> void:
    for c in [[{"plants": 59, "fence": 52, "gate": true, "crib": true, "baskets": 400}, "Remove the whole field: 59 plants, the fence, the gate and the crib with 400 baskets of corn?"],
            [{"plants": 20}, "Remove the whole field: 20 plants?"], [{"plants": 20, "crib": true, "baskets": 0}, "Remove the whole field: 20 plants and the empty crib?"],
            [{"plants": 20, "crib_stays": true}, "Remove the whole field: 20 plants?\nThe crib stays, for the farmer's other corn."]]:
        _check("%s" % c[0], _tool.remove_words(c[0]), c[1] + "\nThe earth stays bare. The rest can be undone: Scenes, Field…")
    _completed["_test_words_of_a_removal"] = true


## Closed while the engine is asked, and opened again.
func _test_left_in_the_middle() -> void:
    await _open()
    _tool.press(_at(2, 3))
    _tool.drag_to(_at(13, 12))
    _tool.release()
    _tool._look()
    _tool.close()
    _answers = [_plan()]
    await _until("the late answer", func(): return _answers.is_empty())
    await create_timer(0.1).timeout
    _check("nothing is shown", [_tool.ground.visible, _tool.ground._earth, _tool.dragging()], [false, [], false])
    await _open()
    _check("a clean form", [_tool.ground.has_outline(), _tool._go.disabled], [false, true])
    _completed["_test_left_in_the_middle"] = true


## The form of the fence is left while the strokes before it are saved. The fence goes up all
## the same, and nothing else is laid.
func _test_left_while_the_painting_is_saved() -> void:
    _tool.show_selected(["field:" + FIELD])
    _answers = [_options(), _plan({"plants": 0})]
    _tool._add_fence.pressed.emit()
    await _until("the line", func(): return not _tool._go.disabled)
    _world.paint_terrain(30, 20, 5)
    _asked = []
    _tool._go.pressed.emit() # no answer yet, so the save stays under way
    await _until("the save", func(): return _saver._saving)
    _tool.close()
    _answers = [[200, "{\"version\":\"v2\"}"], _plan({"dry_run": false, "plants": 0})]
    await _until("done", func(): return not _tool._busy)
    _check("the fence, as it was asked for", _asked.map(func(a): return a[0]), ["PUT terrain", FENCE])
    _check("this one", _asked[1][1], {"field_id": FIELD, "fence": "zigzag", "dry_run": false})
    _check("it stays closed", [_tool.is_open(), _tool.ground.visible, _saver.held], [false, false, false])
    _completed["_test_left_while_the_painting_is_saved"] = true


func _test_drawn_before_the_choices_are_here() -> void:
    await _open()
    _tool.close()
    _answers = []
    _tool.open_lay() # the second time, and the engine is slow
    _check("no choices of the last time", [_tool._crop_row.get_child_count(), _tool._farmer_box.visible], [0, false])
    _check("nobody draws", [_tool.press(_at(2, 3)), _tool.dragging(), _tool.ground.has_outline()], [false, false, false])
    _answers = [_options()]
    await _until("the choices", func(): return _tool._crop_row.get_child_count() == 3)
    await _draw()
    _check("now he does", _tool._go.disabled, false)
    _completed["_test_drawn_before_the_choices_are_here"] = true


## It has the tags of both, in the one order or the other. Which one is meant is not clear.
func _test_a_piece_between_two_fields() -> void:
    for tags in [["field:a", "field:b"], ["fence-run:b", "field:b", "field:a"]]:
        _tool.show_selected(tags)
        _check("%s" % [tags], [_tool.parts_box.visible, _tool._shared_note.visible, _tool._add_fence.visible, _tool._drop_fence.visible, _tool._drop_field.visible], [true, true, false, false, false])
    _tool.show_selected(["field:a"])
    _check("a plant of one", [_tool._shared_note.visible, _tool._drop_field.visible], [false, true])
    _tool.show_selected([])
    _check("nothing", _tool.parts_box.visible, false)
    _completed["_test_a_piece_between_two_fields"] = true


## What would go is asked, and meanwhile he selects something else: no question comes up. And
## one that is up goes away.
func _test_something_else_is_selected() -> void:
    var gone := [200, JSON.stringify({"plants": 5})]
    _tool.show_selected(["field:a"])
    _tool._drop_field.pressed.emit()
    _tool.show_selected(["field:b"])
    _answers = [gone]
    await _until("the late answer", func(): return _answers.is_empty())
    await create_timer(0.1).timeout
    _check("no question", [_tool._confirm.visible, _tool._remove_id], [false, ""])
    _answers = [gone]
    _tool._drop_field.pressed.emit()
    await _until("the question", func(): return _tool._confirm.visible)
    _tool.show_selected([])
    _check("it is away", [_tool._confirm.visible, _tool._remove_id], [false, ""])
    _asked = []
    _tool._remove()
    _check("nothing is removed", [_asked, _tool._busy], [[], false])
    _completed["_test_something_else_is_selected"] = true


## The frames of a field: many new things, new tags and states, and many gone.
func _test_many_things_in_one_frame() -> void:
    var catalog := root.get_node("Catalog")
    var kept: Dictionary = catalog.assets
    catalog.assets = {"wheat": {"id": "wheat", "name": "Wheat", "category": "crops", "default_state": "a",
        "states": [{"state": "a", "sheet": "res://assets/trees/wheat.png", "src_x": 0, "src_y": 0, "src_w": 32, "src_h": 64},
            {"state": "b", "sheet": "res://assets/trees/wheat.png", "src_x": 32, "src_y": 0, "src_w": 32, "src_h": 64}]}}
    catalog.sheet_cache["res://assets/trees/wheat.png"] = load("res://assets/trees/wheat.png")
    var events: Node = load("res://scripts/event_client.gd").new()
    root.add_child(events)
    events.set_process(false)
    events.world = _world
    var things: Array = []
    for i in 3:
        things.append({"id": "w%d" % i, "asset_id": "wheat", "x": 32.0 * i, "y": 64.0, "current_state": "a", "display_name": "Wheat", "tags": ["field:f1"]})
    var tell := func(type: String, data: Dictionary) -> void: events._handle_message(JSON.stringify({"type": type, "data": data}))
    tell.call("objects_created", {"objects": things})
    tell.call("objects_created", {"objects": things}) # told twice
    _check("they stand", [_world.placed_objects.size(), _world.placed_objects["w1"].get_meta("display_name")], [3, "Wheat"])
    tell.call("objects_changed", {"objects": [{"id": "w1", "state": "b", "tags": ["field:f1", "field:f2"]}, {"id": "gone", "state": "b", "tags": []},
        {"id": "w2", "state": "a", "tags": [], "owner": "ann", "x": 96.0, "y": 32.0, "loiter_offset_x": 0, "loiter_offset_y": 1, "effective_loiter_offset_x": 0, "effective_loiter_offset_y": 1}]})
    _check("where people stand at it", [_world.placed_objects["w1"].has_meta("loiter_offset_y"), _world.placed_objects["w2"].get_meta("loiter_offset_y"),
        _world.placed_objects["w2"].get_meta("effective_loiter_offset_y")], [false, 1.0, 1.0])
    _check("changed", [_world.placed_objects["w1"].get_meta("tags"), _world.placed_objects["w1"].get_meta("current_state")], [["field:f1", "field:f2"], "b"])
    _check("whose it is", _world.placed_objects["w2"].get_meta("owner"), "ann")
    _check("where it stands", [_world.placed_objects["w1"].position, _world.placed_objects["w2"].position], [Vector2(32, 64), Vector2(96, 32)])
    tell.call("objects_deleted", {"ids": ["w0", "w1", "gone"]})
    _check("one is left", _world.placed_objects.keys(), ["w2"])
    events.free()
    catalog.assets = kept
    _completed["_test_many_things_in_one_frame"] = true


## The season turns every tree of a village as large as the live one (LLM-1662). All its frames
## can be read in one frame of the game.
func _test_a_season_at_once() -> void:
    const SHEET := "res://assets/trees/wheat.png"
    var catalog := root.get_node("Catalog")
    var kept: Dictionary = catalog.assets
    catalog.assets = {"tree": {"id": "tree", "name": "Tree", "category": "tree", "default_state": "default",
        "states": [{"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": 32, "src_h": 64},
            {"state": "winter-snowy", "tags": ["season-winter-snowy"], "sheet": SHEET, "src_x": 32, "src_y": 0, "src_w": 32, "src_h": 64}]}}
    catalog.sheet_cache[SHEET] = load(SHEET)
    var events: Node = load("res://scripts/event_client.gd").new()
    root.add_child(events)
    events.set_process(false)
    events.world = _world
    var told: Array = []
    events.object_state_changed.connect(func(id: String) -> void: told.append(id))
    var before: Array = _world.placed_objects.keys()
    for i in 760:
        _world._place_object({"id": "t%d" % i, "asset_id": "tree", "x": 32.0 * (i % 80), "y": 64.0 * (i / 80), "current_state": "default", "tags": ["shade"]})
    var frames: Array = []
    for from in range(0, 760, 50):
        var some: Array = []
        for i in range(from, mini(from + 50, 760)):
            some.append({"id": "t%d" % i, "state": "winter-snowy", "tags": ["shade"]})
        frames.append(JSON.stringify({"type": "objects_changed", "data": {"objects": some}}))
    var bytes := 0
    for frame in frames:
        bytes += frame.to_utf8_buffer().size()
    _check("they fit into one frame of the game", [frames.size() <= events.MAX_PACKETS_PER_FRAME, bytes < events.INBOUND_BUFFER_BYTES], [true, true])
    for frame in frames:
        events._handle_message(frame)
    await process_frame
    await process_frame
    var wrong := 0
    for i in 760:
        var node: Node2D = _world.placed_objects["t%d" % i]
        var sprites := node.get_children().filter(func(child): return child is Sprite2D)
        if node.get_meta("current_state") != "winter-snowy" or node.get_meta("tags") != ["shade"] or sprites.size() != 1 \
                or sprites[0].texture.region.position.x != 32.0:
            wrong += 1
    _check("every tree is in snow", [wrong, told.size()], [0, 760])
    for i in 760:
        events._on_object_deleted({"id": "t%d" % i})
    _check("nothing is left", _world.placed_objects.keys(), before)
    events.free()
    catalog.assets = kept
    _completed["_test_a_season_at_once"] = true


func _test_the_button_is_under_scenes() -> void:
    _panel._add_catalog_sections({"tree": []}, {"scenes": {"camp": []}})
    var scenes: Node = _panel._catalog_container.get_child(0)
    var button: Button = scenes.get_child(1).get_child(0)
    _check("the button", button.text, "Field…")
    _answers = [_options()]
    button.pressed.emit()
    await _until("the form", func(): return _tool._crop_row.get_child_count() == 3)
    _completed["_test_the_button_is_under_scenes"] = true
