extends SceneTree

## Headless harness for LLM-1563, looking closely at a thing: where a press on it
## lands and where the ground beside it does, how near the player stands, the marks
## in a text, every picture's place for its words, and closing the window.
##
##   godot --headless --path client --script res://tests/look_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The map and the main script are the real ones without their start
## (fixtures/quiet_world.gd, quiet_main.gd), as that asks a server.

const TESTS := ["_test_text", "_test_press_rect", "_test_find", "_test_tap", "_test_meant", "_test_near", "_test_pictures", "_test_close"]
const SHEET := "res://assets/burying-ground/headstones.png"

var _failures := 0
var _checks := 0
var _completed := {}
var _look: CanvasLayer = null


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _look = load("res://scripts/look_panel.gd").new()
    root.add_child(_look)
    for t in TESTS:
        call(t)
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.has(t), true)
    print("\n[look_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        print("  FAIL ", label, "\n    got:  ", got, "\n    want: ", want)


func _test_text() -> void:
    var lines: Array = _look.lines_of("Some words\n# A ~NA~ME\n\n_Lost_\n  x ")
    _check("the kinds", lines.map(func(l): return l["kind"]), ["plain", "large", "gap", "slanted", "plain"])
    _check("a mark is not a letter", _word(lines[1]), "A NAME")
    _check("worn letters", lines[1]["letters"].map(func(l): return l[1]), [false, false, true, true, false, false])
    _check("slanted, without its marks", _word(lines[3]), "Lost")
    _check("spaces round a line go", _word(lines[4]), "x")
    _check("no text is one gap", _look.lines_of("").map(func(l): return l["kind"]), ["gap"])
    _completed["_test_text"] = true


func _word(line: Dictionary) -> String:
    return "".join(line["letters"].map(func(l): return l[0]))


func _stone(column: int) -> AtlasTexture:
    var texture := AtlasTexture.new()
    texture.atlas = load(SHEET)
    texture.region = Rect2(column * 80, 0, 80, 64)
    return texture


func _test_press_rect() -> void:
    var small := _stone(8)     # Headstone 9, sunk: 18 px high
    var solid := LookSpots.solid_part(small)
    _check("the stone is much narrower than its frame", solid.size.x < 40.0 and solid.size.x > 12.0, true)
    var frame := Rect2(1000, 1000, 80, 64)
    var mouse := LookSpots.press_rect(small, frame, 1.0, false, false)
    _check("a mouse: the stone and a hair round it", mouse, Rect2(frame.position + solid.position, solid.size).grow(LookSpots.EDGE))
    var finger := LookSpots.press_rect(small, frame, 1.0, true, false)
    _check("a finger gets more", finger.size.x > mouse.size.x and finger.size.y > mouse.size.y, true)
    var phone := LookSpots.press_rect(small, frame, 0.4, true, true)
    _check("never more than the most, zoomed out on a phone", phone.size, solid.size + Vector2.ONE * 2.0 * LookSpots.EDGE_TOUCH_MAX)
    # Zoomed in, the stone is as large as a finger already.
    _check("a big thing on the screen gets no more", LookSpots.press_rect(small, frame, 8.0, true, true), mouse)
    # Twice the size on the map: a texture px is two world px.
    var twice := LookSpots.press_rect(small, Rect2(1000, 1000, 160, 128), 1.0, false, false)
    _check("render scale", twice.size, solid.size * 2.0 + Vector2.ONE * 2.0 * LookSpots.EDGE)
    _completed["_test_press_rect"] = true


## Stones on the map, in a viewport of its own whose camera looks at `at`.
func _yard(objects: Array, zoom := 1.0) -> Node2D:
    var vp := SubViewport.new()
    vp.size = Vector2i(800, 600)
    root.add_child(vp)
    var world: Node2D = load("res://tests/fixtures/quiet_world.gd").new()
    vp.add_child(world)
    vp.canvas_transform = Transform2D(0.0, Vector2.ONE * zoom, 0.0, Vector2.ZERO)
    for o in objects:
        root.get_node("Catalog").assets[o["id"]] = {"anchor_x": 34.0 / 80.0, "anchor_y": 54.0 / 64.0}
        var node := Node2D.new()
        node.position = o["at"]
        node.set_meta("asset_id", o["id"])
        node.set_meta("look", o["look"])
        node.set_meta("effective_loiter_offset_x", 0)
        node.set_meta("effective_loiter_offset_y", 1)
        var sprite := Sprite2D.new()
        sprite.texture = _stone(o["column"])
        node.add_child(sprite)
        world.placed_objects[o["id"]] = node
        world.add_child(node)
    return world


func _test_find() -> void:
    var world := _yard([
        {"id": "stone", "at": Vector2(400, 300), "column": 0, "look": true},
        {"id": "next", "at": Vector2(464, 300), "column": 1, "look": true},
        {"id": "plain", "at": Vector2(400, 500), "column": 0, "look": false},
    ])
    _check("on the stone", world.look_object_at(Vector2(400, 280)), "stone")
    _check("on its neighbour", world.look_object_at(Vector2(464, 280)), "next")
    _check("beside it", world.look_object_at(Vector2(432, 296)), "")
    _check("the ground beside it is for walking", world.find_object_at(Vector2(432, 296)), {})
    _check("a click on it finds it too", world.find_object_at(Vector2(400, 280)).get("id"), "stone")
    _check("a thing with no look", world.look_object_at(Vector2(400, 480)), "")
    _check("is still found by its whole frame", world.find_object_at(Vector2(432, 496)).get("id"), "plain")
    var guard: Node = root.get_node("OrientationGuard")
    var beside := Vector2(400 + 20, 285)
    _check("a mouse just beside the stone", world.look_object_at(beside), "")
    guard._touch_text = true
    _check("a finger there means the stone", world.look_object_at(beside), "stone")
    guard._touch_text = false
    world.get_viewport().canvas_transform = Transform2D(0.0, Vector2(2, 2), 0.0, Vector2(-400, -200))
    _check("with the camera moved and zoomed", world.look_object_at(Vector2(400, 360)), "stone")
    world.get_viewport().free()
    _completed["_test_find"] = true


## A tap: beside the stone it opens, from further off on arrival, and a walk
## somewhere else forgets it.
func _test_tap() -> void:
    root.get_node("Auth").api_base = "http://127.0.0.1:9"     # nothing answers there
    var world := _yard([{"id": "stone", "at": Vector2(400, 300), "column": 0, "look": true}])
    var main: Node = load("res://tests/fixtures/quiet_main.gd").new()
    root.add_child(main)
    main.world = world
    main._pc_actor_id = "me"
    var me := Node2D.new()
    world.add_child(me)
    world.placed_npcs["me"] = me
    var on_stone := Vector2(400, 280)

    me.position = Vector2(400, 330)
    main._post_pc_move_to_screen(on_stone)
    _check("beside it", main.looked, ["stone"])
    _check("without a walk", main._pc_http_move == null, true)

    main.looked.clear()
    me.position = Vector2(100, 100)
    main._post_pc_move_to_screen(on_stone)
    _check("from further off: not yet", main.looked, [])
    _check("but it waits for the walk", main._pending_look_id, "stone")
    main._on_event_npc_arrived("somebody", 400, 330, "north")
    _check("somebody else arriving is nothing", main.looked, [])
    main._on_event_npc_arrived("me", 100, 100, "north")
    _check("an earlier walk's end, far from it, is not it", [main.looked, main._pending_look_id], [[], "stone"])
    me.position = Vector2(400, 330)
    main._on_event_npc_arrived("me", 400, 330, "north")
    _check("it opens on arrival, once", [main.looked, main._pending_look_id], [["stone"], ""])

    main.looked.clear()
    me.position = Vector2(100, 100)
    main._pc_http_move.cancel_request()
    main._post_pc_move_to_screen(on_stone)
    main._pc_http_move.cancel_request()
    main._post_pc_move_to_screen(Vector2(700, 500))
    me.position = Vector2(400, 330)
    main._on_event_npc_arrived("me", 400, 330, "north")
    _check("a walk elsewhere forgets it", main.looked, [])

    # The walk ended out of reach: a later walk that passes there opens nothing.
    main.looked.clear()
    me.position = Vector2(100, 100)
    main._pc_http_move.cancel_request()
    main._post_pc_move_to_screen(on_stone)
    main._look_walk_taken = true
    main._on_event_npc_arrived("me", 100, 100, "north")
    _check("its own walk ended elsewhere", main._pending_look_id, "")

    # An answer still on its way is dropped when the player does something else.
    main._pc_http_look = HTTPRequest.new()
    main.add_child(main._pc_http_look)
    main._pc_http_look.request("http://127.0.0.1:9/")
    main._pc_http_move.cancel_request()
    main._post_pc_move_to_screen(Vector2(700, 500))
    _check("the look's request is cancelled", main._pc_http_look.get_http_client_status(), HTTPClient.STATUS_DISCONNECTED)
    main.free()
    world.get_viewport().free()
    _completed["_test_tap"] = true


## Near a stone, but on something with a use of its own: that comes first. Grass does
## not, and right on the stone the stone is meant.
func _test_meant() -> void:
    var world := _yard([
        {"id": "stone", "at": Vector2(400, 300), "column": 0, "look": true},
        {"id": "other", "at": Vector2(424, 302), "column": 0, "look": false},
    ])
    var main: Node = load("res://tests/fixtures/quiet_main.gd").new()
    root.add_child(main)
    main.world = world
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    var near := Vector2(400 + 20, 285)
    var other: Node2D = world.placed_objects["other"]
    _check("grass beside it", main._look_meant(near), "stone")
    for use in [["has_interior", true], ["display_name", "Well"], ["tags", ["outhouse"]]]:
        other.set_meta(use[0], use[1])
        _check("a thing with a use: " + use[0], main._look_meant(near), "")
        _check("right on the stone", main._look_meant(Vector2(400, 280)), "stone")
        other.remove_meta(use[0])
    # A big stone with a small one beside it: right on the edge of the big one the
    # middle of the small one is nearer, and its room reaches there.
    world.get_viewport().free()
    world = _yard([
        {"id": "big", "at": Vector2(400, 300), "column": 4, "look": true},
        {"id": "small", "at": Vector2(438, 300), "column": 8, "look": true},
    ])
    main.world = world
    var node: Node2D = world.placed_objects["big"]
    var big: Rect2 = world._look_press_rect(node.get_child(0), world.compute_object_hit_rect(node, node.get_child(0)), Transform2D.IDENTITY, true)
    var on_edge := Vector2(big.end.x - 1.0, 292.0)
    _check("the small one's room wins there", world.look_object_at(on_edge), "small")
    _check("but the press is right on the big one", main._look_meant(on_edge), "big")
    guard._touch_text = false
    main.free()
    world.get_viewport().free()
    _completed["_test_meant"] = true


func _test_near() -> void:
    var stone := Node2D.new()
    stone.position = Vector2(10 * 32 + 9, 10 * 32 + 9)
    stone.set_meta("effective_loiter_offset_x", 0)
    stone.set_meta("effective_loiter_offset_y", 5)
    var pc := Node2D.new()
    for c in [[10, 11, true], [12, 12, true], [13, 10, false], [10, 13, false], [11, 16, true], [10, 17, false]]:
        pc.position = Vector2(c[0] * 32 + 16, c[1] * 32 + 16)
        _check("from tile %d, %d" % [c[0], c[1]], LookSpots.near(pc, stone), c[2])
    pc.position = Vector2(10 * 32 + 16, 11 * 32 + 16)
    pc.set_meta("walking", {"path": [pc.position, Vector2(900, 900)]})
    _check("walking past is not standing there", LookSpots.near(pc, stone), false)
    stone.free()
    pc.free()
    _completed["_test_near"] = true


func _test_pictures() -> void:
    _check("no such picture", _look.open_look("nothing-here", "x"), false)
    _check("and no window", _look.is_open(), false)
    var looks: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://assets/looks/looks.json"))
    _check("the fourteen graves", looks.size() >= 14, true)
    for name in looks:
        _check(name + " opens", _look.open_look(name, "A first line of plain words\n# A LONG ENOUGH NAME\nand one more line"), true)
        _check(name + ": the words are inside it", Rect2(0, 0, 1, 1).encloses(_look._area), true)
        var widest := 0.0
        for line in _look._lines:
            widest = maxf(widest, _look._line_width(line, _look._unit))
        _check(name + ": the words fit", widest <= _look._area.size.x * _look.picture.size.x + 2.0, true)
        _check(name + ": the window is on the screen", _look._root.get_viewport_rect().encloses(Rect2(_look.frame.position, _look.frame.size)), true)
    _look.close()
    _completed["_test_pictures"] = true


func _test_close() -> void:
    var seen: Array = []
    _look.opened.connect(func(): seen.append("opened"))
    _look.closed.connect(func(): seen.append("closed"))
    _look.open_look("grave-1", "x")
    var press := InputEventMouseButton.new()
    press.button_index = MOUSE_BUTTON_LEFT
    press.pressed = true
    _look._on_press(press)
    _look.close()
    _check("a press beside it closes it, once", seen, ["opened", "closed"])
    _check("the stone itself takes the press", _look.frame.mouse_filter, Control.MOUSE_FILTER_STOP)
    _look.open_look("grave-1", "")
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    key.pressed = true
    _look._input(key)
    _check("Escape closes it", _look.is_open(), false)
    _completed["_test_close"] = true
