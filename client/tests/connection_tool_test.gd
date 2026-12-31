extends SceneTree

## Headless harness for client/scripts/connection_tool.gd (LLM-1626): an owner places a Road
## Sign in the editor, chooses the village that it leads to, and reads how the connection
## stands.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/connection_tool_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The real editor panel against a pretend engine. The engine's half, with the same answers,
## is engine/sim/httpapi/village_connections_test.go and road_signs_test.go.

const TESTS := [
    "_test_the_button_places_a_sign",
    "_test_no_coordinator",
    "_test_no_list_for_a_moment",
    "_test_who_would_like_a_connection",
    "_test_a_new_sign",
    "_test_each_state",
    "_test_the_list",
    "_test_nobody_else",
    "_test_add_and_remove",
    "_test_a_road_asks_first",
    "_test_move_from_another_sign",
    "_test_the_sign_changes_during_a_question",
    "_test_an_answer_after_a_newer_frame",
    "_test_an_older_frame_during_an_order",
    "_test_he_has_gone_on_meanwhile",
    "_test_refusals",
    "_test_open_an_old_road_again",
    "_test_cannot_close",
    "_test_late_readings_of_the_roads",
    "_test_words_of_strangers",
    "_test_it_asks_again",
    "_test_it_stands_still",
    "_test_late_answers",
    "_test_another_sign_is_selected",
    "_test_which_objects",
    "_test_a_post_becomes_a_sign",
    "_test_logout",
    "_test_wiring",
]

const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""
const SIGN := "s1"
const POST := "796d76b4-9a3b-4541-9852-98d389c1906a"
const GET_ALL := "GET connections"
const GET_ROADS := "GET roads"
const SET := "POST admin/object/set-leads-to"
const AGAIN := "POST admin/connections/open-again"
const NO_COORDINATOR := "This village has no coordinator, so it cannot be connected with other villages."

var _world: Node2D = null
var _panel: PanelContainer = null
var _tool: VBoxContainer = null
var _heard: Array = []     # the tool's signals
var _asked: Array = []     # ["METHOD route", body or null, the Callable for the answer]
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    root.size = Vector2i(1280, 720)
    root.get_node("Catalog").assets[_road_sign()] = {"name": "Road Sign", "category": "sign"}
    root.get_node("Catalog").assets[POST] = {"name": "Wood Sign Post", "category": "sign"}
    for t in TESTS:
        _start()
        await call(t)
        _completed[t] = true
        _panel.free()
        _world.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.get(t, false), true)
    print("\n[connection_tool_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[connection_tool_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _road_sign() -> String:
    return load("res://scripts/connection_tool.gd").ROAD_SIGN


func _start() -> void:
    _heard = []
    _asked = []
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    _world = quiet.new()
    var objects := Node2D.new()
    objects.name = "Objects"
    _world.add_child(objects)
    root.add_child(_world)
    _panel = load("res://scripts/editor_panel.gd").new()
    # As main.gd does it: in the tree and visible for a moment before it has the world.
    root.add_child(_panel)
    _check("nobody asks before there is a world", _panel.connection_tool._reading, false)
    _panel.visible = false
    _panel.world = _world
    _tool = _panel.connection_tool
    _tool._timer.stop()
    _tool.send = func(method: int, route: String, body: String, answer: Callable) -> void:
        _asked.append([("GET " if method == HTTPClient.METHOD_GET else "POST ") + route.trim_prefix("/api/village/"), JSON.parse_string(body) if body != "" else null, answer])
    _tool.place_wanted.connect(func(yes: bool) -> void:
        _heard.append(yes)
        _tool.set_placing(yes))
    _tool.coordinator_wanted.connect(func() -> void: _heard.append("coordinator"))
    _tool.asking.connect(func(open: bool) -> void: _heard.append("asks" if open else "asked"))
    _world.object_sign_changed.connect(_panel.on_sign_changed)
    _panel.visible = true


## Answers the oldest request on this route that waits, and drops it.
func _answer(route: String, status: int, body = {}) -> void:
    for one in _asked:
        if one[0] == route:
            _asked.erase(one)
            one[2].call(status, body if body is String else JSON.stringify(body))
            return
    _check("somebody asked for " + route, _routes(), [route])


func _routes() -> Array:
    return _asked.map(func(one) -> String: return one[0])


func _body(route: String):
    for one in _asked:
        if one[0] == route:
            return one[1]
    return "not asked"


func _village(id: String, name: String, online := true) -> Dictionary:
    return {"id": id, "name": name, "online": online, "address": "https://%s.example.com" % name.to_lower()}


func _row(id: String, name: String, state: String, more := {}) -> Dictionary:
    var out := {"id": id, "name": name, "state": state, "online": true, "their_sign": false, "sign": {"id": SIGN, "tile_x": 12, "tile_y": 40}, "address": "https://%s.example.com" % name.to_lower()}
    out.merge(more, true)
    return out


func _all(connections := [], villages = [_village("b", "Beverly"), _village("i", "Ipswich"), _village("m", "Marblehead", false)], more := {}) -> Dictionary:
    var out := {"contract_version": 2, "link": "linked", "villages": villages, "connections": connections}
    out.merge(more, true)
    return out


## A sign that leads to these villages, [[id, name], ...], and it is selected.
func _select(leads := [], id := SIGN, asset := "") -> void:
    _stand(leads, id, asset if asset != "" else _road_sign())
    _panel.show_selection({"asset_id": asset if asset != "" else _road_sign(), "object_id": id})


func _stand(leads: Array, id: String, asset: String) -> void:
    var node := Node2D.new()
    _world.add_child(node)
    node.set_meta("asset_id", asset)
    node.set_meta("object_id", id)
    node.set_meta("sign", _says(leads))
    _world.placed_objects[id] = node


func _says(leads: Array):
    if leads.is_empty():
        return null
    return {"words": "Some Road", "leads_to": leads.map(func(one) -> Dictionary: return {"id": one[0], "name": one[1], "open": false})}


func _shows(box: Control) -> Array:
    var out: Array = []
    for one in box.find_children("*", "Label", true, false):
        if one.is_visible_in_tree() and one.text != "":
            out.append(one.text)
    return out


func _words() -> Array:
    return _shows(_tool._box)


func _press(text: String, nth := 0) -> void:
    var found: Array = []
    for button in _tool._box.find_children("*", "Button", true, false):
        if button.text == text or button.text == "" and text in _shows(button):
            found.append(button)
    if found.size() <= nth:
        _check("a button " + text, _words(), "")
        return
    if not found[nth].disabled:
        found[nth].pressed.emit()


func _test_the_button_places_a_sign() -> void:
    _check("the catalog reads once who is there", _routes(), [GET_ALL])
    _answer(GET_ALL, 200, _all())
    _check("only the button", _shows(_tool.catalog_box), [])
    _tool._place.pressed.emit()
    _check("it reads the list first", [_heard, _routes(), _shows(_tool.catalog_box)], [[], [GET_ALL], ["One moment…"]])
    _answer(GET_ALL, 200, _all())
    _check("then the sign is on the pointer", [_heard, _tool._place.text], [[true], "Cancel"])
    _check("and it says what to do", _shows(_tool.catalog_box)[0].begins_with("Press the ground beside a road, near where it leaves the map."), true)
    _tool._place.pressed.emit()
    _check("no more", [_heard, _tool._place.text, _shows(_tool.catalog_box)], [[true, false], "Add village connection", []])
    _tool._on_time()
    _check("the catalog does not go on asking", _routes(), [])


func _test_no_coordinator() -> void:
    _answer(GET_ALL, 200, _all([], null, {"link": "none", "message": NO_COORDINATOR}))
    _check("nobody is told before he asks", [_shows(_tool.catalog_box), _tool._to_coordinator.visible], [[], false])
    _tool._place.pressed.emit()
    _answer(GET_ALL, 200, _all([], null, {"link": "none", "message": NO_COORDINATOR}))
    _check("no sign, and why", [_heard, _shows(_tool.catalog_box), _tool._to_coordinator.visible], [[], [NO_COORDINATOR], true])
    _tool._to_coordinator.pressed.emit()
    _check("the window for it", _heard, ["coordinator"])
    _tool._on_time()
    _check("it waits for a list", _routes(), [GET_ALL])
    _answer(GET_ALL, 200, _all())
    _check("there is one", [_shows(_tool.catalog_box), _tool._to_coordinator.visible, _heard], [[], false, ["coordinator"]])

    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "no_link", {"online": false, "address": ""})], null, {"link": "none", "message": NO_COORDINATOR}))
    _check("a sign without a coordinator", _words(), ["THIS SIGN LEADS TO", "Beverly", "Nobody can say now", "There is no connection to the coordinator.", NO_COORDINATOR])
    _press("Connect villages…")
    _check("the window from here", _heard, ["coordinator", "coordinator"])


func _test_no_list_for_a_moment() -> void:
    _answer(GET_ALL, 0, "")
    _tool._place.pressed.emit()
    _answer(GET_ALL, 0, "")
    _check("no answer", [_heard, _shows(_tool.catalog_box)], [[], [_tool.NOT_READ]])
    _tool._place.pressed.emit()
    _answer(GET_ALL, 200, _all([], null, {"link": "down", "message": "No connection now."}))
    _check("the link is down", [_shows(_tool.catalog_box), _tool._to_coordinator.visible], [["No connection now."], false])
    _tool._place.pressed.emit()
    _answer(GET_ALL, 200, _all([], null, {"link": "no_list"}))
    _check("no list and no word", _shows(_tool.catalog_box), ["There is no list of the villages now."])
    _tool._place.pressed.emit()
    _answer(GET_ALL, 403, {"error": "admin privileges required"})
    _check("no admin", _shows(_tool.catalog_box), ["Only an admin of this village can do that."])


func _test_who_would_like_a_connection() -> void:
    var wants := func(names: Array) -> Array: return names.map(func(n) -> Dictionary: return _row(n, n, "wanted", {"sign": null, "their_sign": true}))
    _answer(GET_ALL, 200, _all(wants.call(["Beverly"])))
    _check("one", _shows(_tool.catalog_box), ["Beverly would like a connection."])
    _tool.refresh()
    _answer(GET_ALL, 200, _all(wants.call(["Beverly", "Lynn"])))
    _check("two", _shows(_tool.catalog_box), ["Beverly and Lynn would like a connection."])
    _tool.refresh()
    _answer(GET_ALL, 200, _all(wants.call(["Beverly", "Lynn", "Wenham"])))
    _check("more", _shows(_tool.catalog_box), ["Beverly and 2 other villages would like a connection."])


func _test_a_new_sign() -> void:
    _answer(GET_ALL, 200, _all())
    _panel.show_selection({"asset_id": _road_sign(), "object_id": ""})
    _check("before the engine has given it an id", [_tool.visible, _words()], [true, ["THIS SIGN LEADS TO", "One moment…"]])
    _check("no name to type", [_panel._name_input.visible, _panel._name_header.visible], [false, false])
    _answer(GET_ALL, 200, _all())
    _check("nor a village to press", _words(), ["THIS SIGN LEADS TO", "One moment…"])
    _select()
    _check("then the list, from the last answer", _words().slice(0, 4), ["THIS SIGN LEADS TO", "Nowhere yet. Choose a village:", "CHOOSE A VILLAGE", "Beverly"])


func _test_each_state() -> void:
    _answer(GET_ALL, 200, _all())
    _select([["b", "Beverly"]])
    _answer(GET_ROADS, 200, {"signs": []})
    var at := "beverly.example.com"
    _check("the list does not have it yet", _words().slice(1, 3), ["Beverly", "One moment…"])
    for one in [
        ["connected", ["Beverly", at, "Connected"]],
        ["waiting", ["Beverly", at, "Waiting for Beverly", "The road opens when its owner places a sign to your village."]],
        ["opening", ["Beverly", at, "The road opens in a moment"]],
        ["offline", ["Beverly", at, "Beverly is offline", "The road opens again when it is back."]],
        ["shut", ["Beverly", at, "The road is impassable now", "Something is wrong with one of the two villages."]],
        ["parted", ["Beverly", at, "The road was closed", "Whoever runs the coordinator closed it. A sign does not open it again."]],
        ["unknown", ["Beverly", at, "Not known", "The coordinator does not have this village in its list."]],
        ["no_link", ["Beverly", at, "Nobody can say now", "There is no connection to the coordinator."]],
        ["quite_new", ["Beverly", at, "Quite New"]],
    ]:
        _answer(GET_ALL, 200, _all([_row("b", "Beverly", one[0])], []))
        _check(one[0], _words(), ["THIS SIGN LEADS TO"] + one[1])
        _tool.refresh()
        _answer(GET_ROADS, 200, {"signs": []})
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "shut")], [], {"message": "All roads of this village are impassable. The coordinator says: too many coins"}))
    _check("our own village is the reason", _words()[-1], "All roads of this village are impassable. The coordinator says: too many coins")


func _test_the_list() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([
        _row("b", "Beverly", "connected"),
        _row("i", "Ipswich", "wanted", {"sign": null, "their_sign": true}),
        _row("l", "Lynn", "waiting", {"sign": {"id": "s2", "tile_x": -3, "tile_y": 7}}),
        _row("w", "Wenham", "connected", {"sign": null}),
        _row("d", "Danvers", "parted", {"sign": null}),
    ], [_village("b", "Beverly"), _village("i", "Ipswich"), _village("l", "Lynn"), _village("w", "Wenham"), _village("d", "Danvers"), _village("m", "Marblehead", false)]))
    _check("the others, in the engine's order", _words().slice(4), ["ADD ANOTHER VILLAGE",
        "Ipswich", "ipswich.example.com", "Would like a connection",
        "Lynn", "lynn.example.com", "The sign at (-3, 7) leads there",
        "Wenham", "wenham.example.com", "Has a road to us without a sign",
        "Danvers", "danvers.example.com", "Its road was closed at the coordinator",
        "Marblehead", "offline", "marblehead.example.com"])


func _test_nobody_else() -> void:
    _select()
    _answer(GET_ALL, 200, _all([], []))
    _check("an empty list", _words(), ["THIS SIGN LEADS TO", "Nowhere yet.", "Nobody else is there yet."])
    _tool.refresh()
    _answer(GET_ALL, 200, _all([], null, {"link": "down", "message": "No connection now."}))
    _check("no list is another thing", _words(), ["THIS SIGN LEADS TO", "Nowhere yet.", "No connection now."])


func _test_add_and_remove() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "waiting")]))
    _press("Ipswich")
    _check("the old village goes along", _body(SET), {"object_id": SIGN, "village_ids": ["b", "i"]})
    _press("Marblehead")
    _press("Remove")
    _check("one order at a time", _routes().count(SET), 1)
    _answer(SET, 200, {"id": SIGN, "display_name": "Beverly and Ipswich road", "sign": _says([["b", "Beverly"], ["i", "Ipswich"]])})
    _check("it is on the sign at once", "Ipswich" in _words().slice(0, 6), true)
    _check("and the state is read", _routes().count(GET_ALL), 1)
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "waiting"), _row("i", "Ipswich", "waiting")]))
    _press("Remove")
    _check("nobody is asked, as there is no road", [_body(SET), _heard], [{"object_id": SIGN, "village_ids": ["i"]}, []])
    _answer(SET, 200, {"id": SIGN, "sign": _says([["i", "Ipswich"]])})
    _answer(GET_ALL, 200, _all([_row("i", "Ipswich", "waiting")]))
    _press("Remove")
    _check("the last one", _body(SET), {"object_id": SIGN, "village_ids": []})
    _answer(SET, 200, {"id": SIGN, "sign": null})
    _answer(GET_ALL, 200, _all())
    _check("nowhere", _words().slice(0, 2), ["THIS SIGN LEADS TO", "Nowhere yet. Choose a village:"])


func _test_a_road_asks_first() -> void:
    _select([["b", "Beverly"], ["i", "Ipswich"]])
    for state in ["connected", "opening", "offline", "shut", "no_link"]:
        _answer(GET_ALL, 200, _all([_row("b", "Beverly", state), _row("i", "Ipswich", "waiting")]))
        _heard = []
        _press("Remove")
        _check(state + ": it asks", [_heard, _tool._confirm._label.text, _routes().has(SET)], [["asks"], "Remove the connection with Beverly? The road closes for both villages.", false])
        _tool._confirm._no.pressed.emit()
        _check(state + ": kept", [_heard, _routes().has(SET)], [["asks", "asked"], false])
        _tool.refresh()
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "connected")]))
    _press("Remove")
    # Meanwhile somebody else takes Ipswich off the sign.
    _world.apply_object_sign_changed({"id": SIGN, "sign": _says([["b", "Beverly"]])})
    _tool._confirm._yes.pressed.emit()
    _check("yes, and Ipswich does not come back", _body(SET), {"object_id": SIGN, "village_ids": []})


func _test_move_from_another_sign() -> void:
    _select([["i", "Ipswich"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "connected", {"sign": {"id": "s2", "tile_x": 12, "tile_y": 40}})]))
    var refused := {"error": "the sign \"Beverly road\" at tile (12,40) leads there already", "code": "other_sign", "village_id": "b", "sign_id": "s2", "tile_x": 12, "tile_y": 40}
    _press("Beverly")
    _answer(SET, 409, refused)
    _check("it asks", _tool._confirm._label.text, "The sign at tile (12, 40) leads to Beverly already. Move the connection to this sign?")
    _tool._confirm._no.pressed.emit()
    _check("left there", _routes().has(SET), false)
    _answer(GET_ALL, 200, _all())
    _press("Beverly")
    _answer(SET, 409, refused)
    _tool._confirm._yes.pressed.emit()
    _check("the same once more, with the word", _body(SET), {"object_id": SIGN, "village_ids": ["i", "b"], "move": true})
    _answer(SET, 200, {"id": SIGN, "sign": _says([["i", "Ipswich"], ["b", "Beverly"]]), "moved_from": ["s2"]})
    _check("moved", _tool._ids(), ["i", "b"])


func _test_the_sign_changes_during_a_question() -> void:
    _select([["i", "Ipswich"], ["l", "Lynn"]])
    _answer(GET_ALL, 200, _all())
    _press("Beverly")
    _answer(SET, 409, {"error": "x", "code": "other_sign", "village_id": "b", "sign_id": "s2", "tile_x": 1, "tile_y": 2})
    # Another admin takes Lynn off and adds Wenham.
    _world.apply_object_sign_changed({"id": SIGN, "sign": _says([["i", "Ipswich"], ["w", "Wenham"]])})
    _tool._confirm._yes.pressed.emit()
    _check("only Beverly is added to what is there now", _body(SET), {"object_id": SIGN, "village_ids": ["i", "w", "b"], "move": true})


func _test_an_answer_after_a_newer_frame() -> void:
    _select()
    _answer(GET_ALL, 200, _all())
    _press("Beverly")
    _world.apply_object_sign_changed({"id": SIGN, "sign": _says([["b", "Beverly"]])})
    _world.apply_object_sign_changed({"id": SIGN, "sign": _says([["b", "Beverly"], ["l", "Lynn"]])})
    _answer(SET, 200, {"id": SIGN, "sign": _says([["b", "Beverly"]])})
    _check("the newer one stays", _tool._ids(), ["b", "l"])


## The frame of an order comes only during the next one, and says nothing against its answer.
func _test_an_older_frame_during_an_order() -> void:
    _select()
    _answer(GET_ALL, 200, _all([], [_village("b", "Beverly"), _village("l", "Lynn"), _village("w", "Wenham")]))
    _press("Beverly")
    _answer(SET, 200, {"id": SIGN, "sign": _says([["b", "Beverly"]])})
    _press("Lynn")
    _world.apply_object_sign_changed({"id": SIGN, "sign": _says([["b", "Beverly"]])})
    _answer(SET, 200, {"id": SIGN, "sign": _says([["b", "Beverly"], ["l", "Lynn"]])})
    _check("Lynn is on the sign", _tool._ids(), ["b", "l"])
    _press("Wenham")
    _check("and goes along with the third", _body(SET), {"object_id": SIGN, "village_ids": ["b", "l", "w"]})


func _test_he_has_gone_on_meanwhile() -> void:
    _answer(GET_ALL, 200, _all())
    _tool._place.pressed.emit()
    _panel.visible = false
    _answer(GET_ALL, 200, _all())
    _check("the editor was closed", _heard, [])
    _panel.visible = true
    _answer(GET_ALL, 200, _all())
    _check("and nothing comes later", _heard, [])
    _tool._place.pressed.emit()
    _tool.set_placing(false) # main.gd, when another tool is taken
    _answer(GET_ALL, 200, _all())
    _check("another tool was taken", _heard, [])
    for one in [[0, "", _tool.NOT_READ], [403, {}, "Only an admin of this village can do that."]]:
        _tool._place.pressed.emit()
        _answer(GET_ALL, one[0], one[1])
        _check("an older list is not enough", [_heard, _shows(_tool.catalog_box)], [[], [one[2]]])


func _test_refusals() -> void:
    _select()
    _answer(GET_ALL, 200, _all())
    for one in [
        [422, {"error": "there is no village b to connect with", "code": "unknown_village", "village_id": "b"}, "Beverly is not in the list any more."],
        [422, {"error": "a sign cannot lead there: at most 6 villages"}, "A sign cannot lead there: at most 6 villages."],
        [404, {"error": "village object not found"}, "This sign is gone."],
        [403, {"error": "admin privileges required"}, "Only an admin of this village can do that."],
        [500, "", "That did not work (500). Try again in a moment."],
        [0, "", _tool.NO_ANSWER],
    ]:
        _press("Beverly")
        _check("the last refusal is gone", _words().has(one[2]), false)
        _answer(SET, one[0], one[1])
        _check("refused with %d" % one[0], [_words().has(one[2]), _routes()], [true, [GET_ALL]])
        _answer(GET_ALL, 200, _all())
        _check("it stays after the list is read", _words().has(one[2]), true)


func _test_open_an_old_road_again() -> void:
    _select([["b", "Beverly"]])
    var old := _row("b", "Beverly", "old_sign", {"listed_name": "New Beverly", "address": "https://b.example.com"})
    _answer(GET_ALL, 200, _all([old], []))
    _check("who is there, and where, in whole", _words(), ["THIS SIGN LEADS TO", "Beverly", "The road is impassable", "This sign was set under another coordinator.",
        "New Beverly (https://b.example.com) is here too. Open the road again?"])
    for one in [
        [409, {"error": "x", "code": "changed"}, "New Beverly has another address now. Look at it again."],
        [409, {"error": "x", "code": "no_sign"}, "The sign to New Beverly was taken away meanwhile."],
        [422, {"error": "x", "code": "unknown_village"}, "New Beverly is not in the list any more."],
        [500, {"error": "the road cannot be opened again"}, "The road cannot be opened again."],
    ]:
        _press("Open it again")
        _check("the address that he has seen", _body(AGAIN), {"village_id": "b", "address": "https://b.example.com"})
        _answer(AGAIN, one[0], one[1])
        _check("refused with %s" % one[2], _words().has(one[2]), true)
        _answer(GET_ALL, 200, _all([old], []))
    _press("Open it again")
    _answer(AGAIN, 200, _all([_row("b", "New Beverly", "opening")], []))
    _check("opened", _words()[3], "The road opens in a moment")


func _test_cannot_close() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ROADS, 200, {"signs": [{"id": "s2", "cannot_close": "another sign"}, {"id": SIGN, "cannot_close": "People could walk around it."}]})
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "connected")], []))
    _check("it is said", _words()[-1], "People could walk around it.")
    _tool.refresh()
    _answer(GET_ROADS, 200, {"signs": [{"id": SIGN}]})
    _check("and no more", _words()[-1], "Connected")


func _test_late_readings_of_the_roads() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "connected")]))
    _tool.refresh()
    _check("one at a time", _routes().count(GET_ROADS), 1)
    _press("Ipswich")
    _answer(SET, 200, {"id": SIGN, "sign": _says([["b", "Beverly"], ["i", "Ipswich"]])})
    _check("a new one after an order", _routes().count(GET_ROADS), 2)
    var old: Callable = _asked.filter(func(one) -> bool: return one[0] == GET_ROADS)[0][2]
    _asked = _asked.filter(func(one) -> bool: return one[2] != old)
    _answer(GET_ROADS, 200, {"signs": [{"id": SIGN}]})
    old.call(200, JSON.stringify({"signs": [{"id": SIGN, "cannot_close": "People could walk around it."}]}))
    _check("the one from before it says nothing", _words().has("People could walk around it."), false)


func _test_words_of_strangers() -> void:
    _select([["b", ""]])
    _answer(GET_ALL, 200, _all([_row("b", "", "waiting", {"address": ""})], [{"id": "i", "name": "[b]Ip\u202Es\nwich[/b]", "online": true, "address": "https://" + "a".repeat(300)}, {"id": "n", "name": "", "online": true, "address": ""}]))
    var words := _words()
    _check("no name", words.slice(1, 3), [_tool.NAMELESS, "Waiting for " + _tool.NAMELESS])
    _check("as it is written, on one line", words.has("[b]Ip s wich[/b]"), true)
    _check("a long address is cut", words.any(func(w) -> bool: return w.begins_with("aaa") and w.length() == _tool.ADDRESS_MOST), true)
    _check("nobody can press a link", _tool.find_children("*", "RichTextLabel", true, false), [])


func _test_it_asks_again() -> void:
    _select()
    _tool._on_time()
    _check("one reading at a time", _routes(), [GET_ALL])
    _answer(GET_ALL, 0, "")
    _check("no answer", _words(), ["THIS SIGN LEADS TO", "Nowhere yet.", _tool.NOT_READ])
    _tool._on_time()
    _answer(GET_ALL, 200, _all())
    _check("there it is", _words().has(_tool.NOT_READ), false)
    _panel.show_selection({})
    _answer(GET_ALL, 200, _all()) # of the catalog, which has come back
    _tool._on_time()
    _check("closed, it asks no more", _routes(), [])
    _select([["b", "Beverly"]])
    _panel.visible = false
    _asked = []
    _tool._reading = false
    _tool._on_time()
    _check("nor when the editor is closed", _routes(), [])


func _test_it_stands_still() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "waiting")]))
    var before: Array = _tool._box.get_children()
    _tool.refresh()
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "waiting")]))
    _check("the same answer moves nothing under the finger", _tool._box.get_children(), before)


func _test_late_answers() -> void:
    _select()
    _answer(GET_ALL, 200, _all())
    _tool.refresh()
    _press("Beverly")
    _answer(SET, 200, {"id": SIGN, "sign": _says([["b", "Beverly"]])})
    # The first of the two is from before the order.
    _answer(GET_ALL, 200, _all([], []))
    _check("an answer from before the order counts for nothing", _words().has("ADD ANOTHER VILLAGE"), true)
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "waiting")]))
    _check("the next one counts", _words().has("Waiting for Beverly"), true)


func _test_another_sign_is_selected() -> void:
    _select()
    _answer(GET_ALL, 200, _all())
    _press("Beverly")
    _select([["i", "Ipswich"]], "s2")
    _answer(SET, 409, {"error": "x", "code": "other_sign", "tile_x": 1, "tile_y": 2})
    _check("no question about the first one", [_heard, _tool._problem], [[], ""])
    _answer(GET_ALL, 200, _all([_row("i", "Ipswich", "connected", {"sign": {"id": "s2", "tile_x": 1, "tile_y": 2}})]))
    _press("Remove")
    _panel.show_selection({})
    _check("a question goes with its sign", [_heard, _tool._confirm.visible], [["asks", "asked"], false])
    _tool._confirm._yes.pressed.emit()
    _check("and does nothing", _routes().has(SET), false)


func _test_which_objects() -> void:
    _select([], "p1", POST)
    _check("an ordinary post", [_tool.visible, _panel._name_input.visible], [false, true])
    _select([["b", "Beverly"]], "p2", POST)
    _check("one that an operator has pointed", [_tool.visible, _panel._name_input.visible], [true, false])
    _panel.show_selection({"asset_id": "lamp", "object_id": "l1"})
    _check("a lamp", [_tool.visible, _panel._name_input.visible], [false, true])
    _select()
    _panel.show_npc_selection({"npc_id": "n1"})
    _check("a villager", _tool.visible, false)


func _test_a_post_becomes_a_sign() -> void:
    _select([], "p1", POST)
    _world.apply_object_sign_changed({"id": "p1", "sign": _says([["b", "Beverly"]])})
    _check("an operator points it", [_tool.visible, _panel._name_input.visible, _words()[1]], [true, false, "Beverly"])
    _world.apply_object_sign_changed({"id": "p1", "sign": null})
    _check("and no more", [_tool.visible, _panel._name_input.visible], [false, true])
    _panel.show_selection({})
    _world.apply_object_sign_changed({"id": "p1", "sign": _says([["b", "Beverly"]])})
    _check("not when it is no longer selected", _tool.visible, false)


func _test_logout() -> void:
    _select([["b", "Beverly"]])
    _answer(GET_ALL, 200, _all([_row("b", "Beverly", "connected")]))
    _press("Remove")
    _tool._confirm._yes.pressed.emit()
    _tool.forget()
    _answer(SET, 200, {"id": SIGN, "sign": null})
    _check("nothing of it stays", [_tool.visible, _tool._state, _tool._ids(), _tool._busy], [false, {}, [], false])
    _check("and the sign is as it was", _tool._leads(SIGN).size(), 1)


## The rest of the way: what main.gd ties together, and what editor.gd says of a sign.
func _test_wiring() -> void:
    var source := FileAccess.get_file_as_string("res://scripts/main.gd")
    for line in ["world.object_saved.connect(editor.on_object_saved)", "world.object_sign_changed.connect(editor_panel.on_sign_changed)", "editor_panel.connection_tool.set_placing(", "editor_panel.connection_tool.forget()"]:
        _check("main.gd has " + line, source.contains(line), true)

    var main := Node.new()
    main.name = "Main"
    for part in [[load("res://tests/fixtures/quiet_world.gd"), "World"], [load("res://scripts/camera.gd"), "Camera"], [load("res://scripts/editor.gd"), "Editor"]]:
        var node: Node = part[0].new()
        node.name = part[1]
        main.add_child(node)
    root.add_child(main)
    var editor: CanvasLayer = main.get_node("Editor")
    var ids: Array = []
    editor.object_selected.connect(func(info: Dictionary) -> void: ids.append(info["object_id"]))
    var placed := Node2D.new()
    main.get_node("World").add_child(placed)
    editor.selected_object = placed
    placed.set_meta("object_id", "new")
    editor.on_object_saved(placed)
    _check("the panel hears the id of what was just placed", ids, ["new"])
    editor.selected_object = null
    editor.on_object_saved(placed)
    _check("but not when it is no longer selected", ids, ["new"])
    placed.set_meta("display_name", "Beverly road")
    _check("an ordinary thing", editor._delete_words(placed, "this object"), "Delete \"Beverly road\"? This cannot be undone.")
    placed.set_meta("sign", _says([["b", "Beverly"]]))
    _check("a sign takes its connection along", editor._delete_words(placed, "this object"), "Delete the sign of the Beverly road? Its connection ends, for the other village too.")
    main.free()
