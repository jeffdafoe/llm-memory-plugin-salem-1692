extends SceneTree

## Headless harness for LLM-1628, the road signs: what a sign says comes in with the
## object list, changes with the live frame and after a reconnect, also while the
## player reads; the painted words; and a walk that the engine refuses in words.
##
##   godot --headless --path client --script res://tests/road_sign_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The map and the main script are the real ones without their start
## (fixtures/quiet_world.gd, quiet_main.gd). Frames go in as the text that the
## engine sends.

const TESTS := ["_test_load", "_test_frame", "_test_read", "_test_changes_while_reading", "_test_reconnect",
    "_test_painted_words", "_test_refused_walk"]
const SHEET := "res://assets/trees/sign-post.png"
const POST := "post"
const AT := Vector2(400, 400)
const ON_POST := Vector2(400, 360)
const LONGEST_NAME := 40     # villagename.MaxLen in the engine
const OPEN := {"words": "Beverly Road", "leads_to": [{"id": "b", "name": "Beverly", "open": true}]}
const SHUT := {"words": "Beverly Road", "leads_to": [{"id": "b", "name": "Beverly", "open": false}]}
const NO_ROAD := {"words": "Beverly Road", "leads_to": [{"id": "b", "name": "Beverly", "open": false, "no_road": true}]}
const RENAMED := {"words": "Wenham Road", "leads_to": [{"id": "b", "name": "Wenham", "open": true}]}

var _failures := 0
var _checks := 0
var _completed := {}
var _world: Node2D = null
var _main: Node = null
var _look: CanvasLayer = null
var _events: Node = null


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("%s is in TESTS" % m["name"], TESTS.has(m["name"]), true)
    for t in TESTS:
        _village()
        call(t)
        _take_down()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.has(t), true)
    print("\n[road_sign_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        print("  FAIL ", label, "\n    got:  ", got, "\n    want: ", want)


## A village with the player in it, and what main.gd joins together.
func _village() -> void:
    root.get_node("Auth").api_base = "http://127.0.0.1:9"     # nothing answers there
    var catalog := root.get_node("Catalog")
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets["signpost"] = {"anchor_x": 0.5, "anchor_y": 0.85, "render_scale": 1.0, "category": "sign",
        "states": [{"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": 96, "src_h": 128, "tags": []}]}
    var vp := SubViewport.new()
    vp.size = Vector2i(800, 600)
    root.add_child(vp)
    _world = load("res://tests/fixtures/quiet_world.gd").new()
    vp.add_child(_world)
    if _world.objects_node == null:
        _world.objects_node = Node2D.new()
        _world.add_child(_world.objects_node)
    _look = load("res://scripts/look_panel.gd").new()
    root.add_child(_look)
    _main = load("res://tests/fixtures/quiet_main.gd").new()
    root.add_child(_main)
    _main.world = _world
    _main.camera = load("res://scripts/camera.gd").new()
    _main.look_panel_layer = _look
    _look.opened.connect(_main._on_look_opened)
    _look.closed.connect(_main._on_look_closed)
    _world.object_sign_changed.connect(_main._on_object_sign_changed)
    _events = load("res://scripts/event_client.gd").new()
    _events.world = _world
    _main._pc_actor_id = "me"
    _place_player(AT + Vector2(32, 0))


func _place_player(at: Vector2) -> void:
    if not _world.placed_npcs.has("me"):
        _world.placed_npcs["me"] = Node2D.new()
        _world.add_child(_world.placed_npcs["me"])
    _world.placed_npcs["me"].position = at


func _take_down() -> void:
    for banner in root.get_node("Toast").ui_panel().get_children():
        root.get_node("Toast")._dismiss(banner)
    _events.free()
    _look.free()
    _main.camera.free()
    _main.free()
    _world.get_viewport().free()


## One object of GET /api/village/objects.
func _load_post(sign = null, id := POST) -> void:
    var data := {"id": id, "asset_id": "signpost", "current_state": "default", "x": AT.x, "y": AT.y,
        "has_interior": false, "effective_loiter_offset_x": 0, "effective_loiter_offset_y": 0}
    if sign != null:
        data["sign"] = sign
        data["display_name"] = "Beverly road"
    _world._place_object(JSON.parse_string(JSON.stringify(data)))


func _frame(type: String, data: Dictionary) -> void:
    _events._handle_message(JSON.stringify({"type": type, "data": data}))


func _said() -> Array:
    return root.get_node("Toast").ui_panel().get_children().map(func(b): return b.find_children("*", "Label", true, false)[0].text)


func _test_load() -> void:
    _load_post(SHUT)
    _load_post(null, "plain")
    _check("what the sign says", _world.sign_words(POST), "Beverly Road")
    _check("one can look at it", LookSpots.can_look(_world.placed_objects[POST]), true)
    _check("an ordinary post says nothing", _world.sign_words("plain"), "")
    _check("and one cannot look at it", LookSpots.can_look(_world.placed_objects["plain"]), false)
    _check("nor does an object that is not there", _world.sign_words("gone"), "")
    _completed["_test_load"] = true


func _test_frame() -> void:
    _load_post()
    _frame("object_sign_changed", {"id": POST, "sign": OPEN})
    _check("it becomes a sign", [_world.sign_words(POST), LookSpots.can_look(_world.placed_objects[POST])], ["Beverly Road", true])
    _frame("object_sign_changed", {"id": POST, "sign": SHUT})
    _check("a closed road: the board has the name alone", _world.sign_words(POST), "Beverly Road")
    _frame("object_sign_changed", {"id": POST, "sign": RENAMED})
    _check("it changes", _world.sign_words(POST), "Wenham Road")
    _frame("object_sign_changed", {"id": "gone", "sign": OPEN})
    _check("a frame for another object", _world.sign_words(POST), "Wenham Road")
    _frame("object_sign_changed", {"id": POST, "sign": null})
    _check("it is an ordinary post again", [_world.sign_words(POST), LookSpots.can_look(_world.placed_objects[POST])], ["", false])
    _completed["_test_frame"] = true


func _test_read() -> void:
    _load_post(NO_ROAD)
    _main._post_pc_move_to_screen(ON_POST)
    _check("beside it, a press opens it", [_look.is_open(), _look._sentence], [true, "Beverly Road"])
    _check("without a walk and without asking the server", [_main._pc_http_move == null, _main.looked], [true, []])
    _look.close()
    _check("closed, nobody reads it", _main._read_sign_id, "")

    _place_player(Vector2(48, 48))
    _main._post_pc_move_to_screen(ON_POST)
    _check("from further off: not yet", [_look.is_open(), _main._pending_look_id], [false, POST])
    _place_player(AT + Vector2(-32, 32))
    _main._on_event_npc_arrived("me", AT.x, AT.y, "north")
    _check("it opens on arrival", [_look.is_open(), _main._read_sign_id], [true, POST])
    _look.close()

    _main._set_modal_blocker("pay", true)
    _main._look_at(POST)
    _check("not over another window", _look.is_open(), false)
    _completed["_test_read"] = true


func _test_changes_while_reading() -> void:
    _load_post(OPEN)
    _load_post(OPEN, "other")
    _main._look_at(POST)
    _frame("object_sign_changed", {"id": "other", "sign": RENAMED})
    _check("another sign changes", _look._sentence, "Beverly Road")
    _look.words.modulate.a = 0.99
    _frame("object_sign_changed", {"id": POST, "sign": SHUT})
    _check("the road closes: the board stays as it is", [_look.is_open(), _look._sentence, _look.words.modulate.a > 0.9], [true, "Beverly Road", true])
    _frame("object_sign_changed", {"id": POST, "sign": RENAMED})
    _check("the words change in the open window", [_look.is_open(), _look._sentence, _painted()], [true, "Wenham Road", "Wenham Road"])
    _frame("object_sign_changed", {"id": POST, "sign": null})
    _check("a sign no more: the window closes", [_look.is_open(), _main._read_sign_id, _main.camera.modal_open], [false, "", false])

    _main._look_at("other")
    _frame("object_deleted", {"id": "other"})
    _check("so it does when the sign is taken away", _look.is_open(), false)

    # A grave that opens in place of a sign is nobody's sign.
    _frame("object_sign_changed", {"id": POST, "sign": OPEN})
    _main._look_at(POST)
    _look.open_look("grave-1", "A NAME")
    _frame("object_sign_changed", {"id": POST, "sign": RENAMED})
    _frame("object_deleted", {"id": POST})
    _check("a grave stays as it is", [_look.is_open(), _look._painted, _lines()], [true, false, ["A NAME"]])
    _completed["_test_changes_while_reading"] = true


func _test_reconnect() -> void:
    _load_post(OPEN)
    _main._look_at(POST)
    _world.reset_world_state()
    _load_post(RENAMED)
    _main._on_world_ready()
    _check("what was missed shows", [_look.is_open(), _look._sentence], [true, "Wenham Road"])
    _world.reset_world_state()
    _load_post()
    _main._on_world_ready()
    _check("a sign no more", _look.is_open(), false)
    _load_post(OPEN)
    _main._look_at(POST)
    _world.reset_world_state()
    _main._on_world_ready()
    _check("gone from the village", _look.is_open(), false)
    _completed["_test_reconnect"] = true


## The painted lines, joined again.
func _painted() -> String:
    return " ".join(_lines())


func _lines() -> Array:
    return _look._lines.map(func(line): return "".join(line["letters"].map(func(l): return l[0])))


func _test_painted_words() -> void:
    _check("a short name stands in one line", _shown("Beverly Road"), ["Beverly Road"])
    _check("lines of like length", _shown("Marblehead and Gloucester Road"), ["Marblehead and", "Gloucester Road"])
    var long := "Beverly, Ipswich, Marblehead, Gloucester, Andover and Topsfield Road"
    var longest := ", ".join(range(6).map(func(i): return "W".repeat(LONGEST_NAME))) + " Road"
    for words in [long, longest, "Road out of the village", "# St_Johns~ Road", "Llanfairpwllgwyngyllgogerychwyrndrob Road"]:
        _shown(words)
        _check("all of it, as it is: " + words, _painted(), words)
        var box: Vector2 = _look._area.size * _look.picture.size
        var widest: float = _look._lines.map(func(line): return _look._line_width(line, _look._unit)).max()
        _check("above the least size: " + words, _look._unit > _look.SIZE_LEAST, true)
        _check("inside the board: " + words, widest <= box.x + 1.0 and _look._lines.size() * _look.LINE * _look._unit <= box.y + 1.0, true)
    _completed["_test_painted_words"] = true


func _shown(words: String) -> Array:
    _look.open_look(_main.ROAD_SIGN_PICTURE, words)
    return _lines()


func _test_refused_walk() -> void:
    _main._ensure_pc_http_move()
    var answer := func(code: int, body: String) -> void:
        _main._pc_http_move.request_completed.emit(HTTPRequest.RESULT_SUCCESS, code, PackedStringArray(), body.to_utf8_buffer())
    var woods := "There are only woods that way. The Beverly road leaves the village to the west."
    answer.call(422, JSON.stringify({"error": "position is outside the map"}))
    answer.call(500, "")
    answer.call(422, "[]")
    answer.call(422, JSON.stringify({"error": "x", "code": null}))
    _check("without a code, nothing", _said(), [])
    answer.call(422, JSON.stringify({"code": "woods", "error": woods}))
    _check("the woods", _said(), [woods])
    answer.call(422, JSON.stringify({"code": "woods", "error": woods}))
    root.get_node("Toast").warning("Something else")
    answer.call(422, JSON.stringify({"code": "woods"}))
    _check("a code without words touches no other banner", _said(), [woods, "Something else"])
    root.get_node("Toast")._dismiss(root.get_node("Toast").ui_panel().get_child(-1))
    answer.call(422, JSON.stringify({"code": "woods", "error": woods}))
    _check("a second click there: no second banner", _said(), [woods])
    answer.call(422, JSON.stringify({"code": "road", "error": "The Beverly road is impassable."}))
    _check("the road", _said(), [woods, "The Beverly road is impassable."])
    answer.call(200, JSON.stringify({"code": "road", "error": "x"}))
    _check("a walk that is taken says nothing", _said().size(), 2)
    _completed["_test_refused_walk"] = true
