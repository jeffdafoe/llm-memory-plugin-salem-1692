extends SceneTree

## Headless harness for client/scripts/terrain_saver.gd (LLM-1489): how the land that an
## admin paints goes to the engine, and what stays in the browser until it is there.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/terrain_saver_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The real world.gd paints and loads, against a small server in this process that
## gives the answers a test lines up.

const TESTS := [
    "_test_strokes_during_a_save",
    "_test_land_changed_by_another",
    "_test_engine_away",
    "_test_not_logged_in",
    "_test_land_of_an_earlier_session",
    "_test_old_land_is_put_away",
    "_test_load_during_a_save",
    "_test_news_during_a_save",
    "_test_answer_lost",
    "_test_two_tabs",
    "_test_painting_before_the_land_is_here",
    "_test_land_of_another_size",
    "_test_news_of_a_larger_village",
    "_test_the_village_grows",
    "_test_no_first_tile",
    "_test_news_during_a_load",
    "_test_kept_painting_of_another_size",
]

const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""
# The browser's storage, which a headless client has not.
const SAVER := """extends "res://scripts/terrain_saver.gd"
var kept := ""
func _write_cache(text: String) -> void:
    kept = text
func _read_cache() -> String:
    return kept
"""

# The first tile of the land that every village begins with.
const START := Vector2i(-100, -136)

var _auth: Node = null
var _world: Node2D = null
var _saver: Node = null
var _server := TCPServer.new()
var _peers: Array = []     # [peer, the bytes it sent so far]
var _answers: Array = []   # [status, body] for the next requests, in their order
var _asked: Array = []     # [method, body as a Dictionary or null]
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
        _world.free()
        _completed[t] = _completed.get(t, false)
    for t in TESTS:
        _check("%s ran to its end" % t, _completed[t], true)
    print("\n[terrain_saver_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[terrain_saver_test] ALL PASS")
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


## An admin who has loaded land v1, all grass.
func _start() -> void:
    _answers = []
    _asked = []
    _auth.authenticated = true
    _auth.username = "wendy"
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
    _world.map_data = []
    for y in _world.map_height:
        var row: Array = []
        row.resize(_world.map_width)
        row.fill(2)
        _world.map_data.append(row)
    _saver.version = "v1"
    _saver.loaded = true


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
        _asked.append([text.get_slice(" ", 0), JSON.parse_string(text.substr(head + 4)) if wanted > 0 else null])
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


func _idle() -> bool:
    return not _saver._saving


## The engine's answer to a load: land of one kind of tile, as large as the one that is
## here if no other area is asked for.
func _land(tile: int, version: String, first := Vector2i.MAX, size := Vector2i.ZERO) -> Array:
    if size == Vector2i.ZERO:
        first = _world.first_tile
        size = Vector2i(_world.map_width, _world.map_height)
    var bytes := PackedByteArray()
    bytes.resize(size.x * size.y)
    bytes.fill(tile)
    return [200, JSON.stringify({"map_w": size.x, "map_h": size.y, "first_x": first.x, "first_y": first.y, "pad_x": 0, "pad_y": 0,
        "tile_size": 32, "data": Marshalls.raw_to_base64(bytes), "version": version})]


## The world's area: its first tile, width and height, and that map_data has that size.
func _area() -> Array:
    var rows: int = _world.map_data.size()
    _check("rows", rows, _world.map_height)
    _check("columns", _world.map_data[rows - 1].size(), _world.map_width)
    return [_world.first_tile, Vector2i(_world.map_width, _world.map_height)]


## The tile that request i sent for the map's first cell and the one beside it.
func _sent_tiles(i: int) -> Array:
    var bytes := Marshalls.base64_to_raw(_asked[i][1]["data"])
    _check("request %d: tiles" % i, bytes.size(), _world.map_width * _world.map_height)
    return [bytes[0], bytes[1]]


func _paint(x: int, tile: int) -> void:
    _world.paint_terrain(_world.first_tile.x + x, _world.first_tile.y, tile)


## The next save waits for the version that the first one makes.
func _test_strokes_during_a_save() -> void:
    _saver.save()
    _check("nothing painted, nothing sent", _saver._saving, false)
    _paint(0, 5)
    _saver.save()
    _paint(1, 6)
    _saver.save()
    _answers = [[200, "{\"version\":\"v2\"}"], [200, "{\"version\":\"v3\"}"]]
    await _until("both saves", func(): return _asked.size() == 2 and _idle())
    _check("methods", [_asked[0][0], _asked[1][0]], ["PUT", "PUT"])
    _check("bases", [_asked[0][1]["base"], _asked[1][1]["base"]], ["v1", "v2"])
    _check("first save", _sent_tiles(0), [5, 2])
    _check("second save", _sent_tiles(1), [5, 6])
    _check("version", _saver.version, "v3")
    _check("saved", _saver.unsaved(), false)
    _check("nothing kept", _saver.kept, "")
    _completed["_test_strokes_during_a_save"] = true


func _test_land_changed_by_another() -> void:
    _paint(0, 5)
    _answers = [[409, "{}"], _land(3, "v9")]
    _saver.save()
    await _until("the refusal", _idle)
    _paint(1, 6)
    _check("nobody paints on the old land", [_saver.loaded, _saver.unsaved()], [false, false])
    await _until("the land as it is", func(): return _saver.version == "v9")
    _check("and one paints again", _saver.loaded, true)
    _check("requests", [_asked[0][0], _asked[1][0]], ["PUT", "GET"])
    _check("the painting is gone", _world.map_data[0][0], 3)
    _check("saved", _saver.unsaved(), false)
    _check("nothing kept", _saver.kept, "")
    _completed["_test_land_changed_by_another"] = true


func _test_engine_away() -> void:
    _paint(0, 5)
    _answers = [[502, "<html>"]]
    _saver.save()
    await _until("the answer", _idle)
    _check("still unsaved", _saver.unsaved(), true)
    _check("kept", JSON.parse_string(_saver.kept)["base"], "v1")
    # The connection is back.
    _answers = [[200, "{\"version\":\"v2\"}"]]
    _check("something to send", _saver.restore(), true)
    await _until("the second try", func(): return not _saver.unsaved())
    _check("the painting", _sent_tiles(1), [5, 2])
    _check("nothing kept", _saver.kept, "")
    _completed["_test_engine_away"] = true


func _test_not_logged_in() -> void:
    _auth.authenticated = false
    _paint(0, 5)
    _saver.save()
    _check("nothing sent", _saver._saving, false)
    _check("kept", _saver.kept != "", true)
    _completed["_test_not_logged_in"] = true


## The tab was closed before the save.
func _test_land_of_an_earlier_session() -> void:
    var bytes := PackedByteArray()
    bytes.resize(_world.map_width * _world.map_height)
    bytes.fill(4)
    _saver.version = ""
    _saver.kept = JSON.stringify({"width": _world.map_width, "height": _world.map_height, "data": Marshalls.raw_to_base64(bytes), "base": "v0"})
    _answers = [[200, "{\"version\":\"v2\"}"]]
    _check("something to send", _saver.restore(), true)
    _check("a second login signal", _saver.restore(), true)
    _check("on the map", _world.map_data[5][7], 4)
    await _until("the save", func(): return not _saver.unsaved())
    _check("one request", _asked.size(), 1)
    _check("its base is the land it was painted on", _asked[0][1]["base"], "v0")
    _completed["_test_land_of_an_earlier_session"] = true


## Clients before LLM-1489 kept land that no engine took, some of it for months.
func _test_old_land_is_put_away() -> void:
    var bytes := PackedByteArray()
    bytes.resize(_world.map_width * _world.map_height)
    bytes.fill(4)
    for kept in [JSON.stringify({"width": _world.map_width, "height": _world.map_height, "data": Marshalls.raw_to_base64(bytes), "saved_at": 1.0}),
            JSON.stringify({"width": 3, "height": 3, "data": "", "base": "v1"}), "[]", "not json"]:
        _saver.kept = kept
        _check("nothing to send: %.20s" % kept, _saver.restore(), false)
        _check("put away: %.20s" % kept, _saver.kept, "")
    _check("the map is as it was", _world.map_data[0][0], 2)
    _check("nothing sent", _saver._saving or _saver.unsaved(), false)
    _completed["_test_old_land_is_put_away"] = true


## A load does not paint over a stroke, and land from before a save is not taken for
## the land after it.
func _test_load_during_a_save() -> void:
    _world.reload_terrain()
    _paint(0, 5)
    _answers = [_land(3, "v1")]
    await _until("the load", func(): return _asked.size() == 1 and _answers.is_empty())
    await create_timer(0.1).timeout
    _check("the stroke stays", [_world.map_data[0][0], _saver.version], [5, "v1"])

    _world.reload_terrain()
    _saver._saved_edits = _saver._edits
    _saver.version = "v2" # the save ended first
    _answers = [_land(3, "v1"), _land(5, "v2")]
    await _until("a second load", func(): return _asked.size() == 3)
    await _until("the new land", func(): return _world.map_data[0][1] == 5)
    _check("version", _saver.version, "v2")
    _completed["_test_load_during_a_save"] = true


## Our own save is news too. What another admin saves right after it is loaded.
func _test_news_during_a_save() -> void:
    _check("another version", _saver.land_changed("v2"), true)
    _check("the land we have", _saver.land_changed("v1"), false)
    _paint(0, 5)
    _saver.save()
    _check("our own save", _saver.land_changed("v2"), false)
    _answers = [[200, "{\"version\":\"v2\"}"]]
    await _until("the save", _idle)
    await create_timer(0.1).timeout
    _check("no load for our own save", _asked.size(), 1)

    _paint(1, 5)
    _saver.save()
    _saver.land_changed("v3")
    _check("another admin's save", _saver.land_changed("v4"), false)
    _answers = [[200, "{\"version\":\"v3\"}"], _land(6, "v4")]
    await _until("his land", func(): return _saver.version == "v4")
    _check("on the map", _world.map_data[0][0], 6)
    _completed["_test_news_during_a_save"] = true


## The engine took a save, and its answer did not arrive. The next stroke is on that
## land, so it must not be lost, not even when the tab was closed in between.
func _test_answer_lost() -> void:
    # The engine's version of the same land (engine/sim/terrain_test.go).
    _check("version", _saver._version_of(_saver._flat()), "b04dbd616cfc4867486824e8373a1767370196ba0e30ea794f30bfb63be496e0")
    for closed in [false, true]:
        _saver.version = "v1"
        _asked = []
        _paint(0, 5 if not closed else 6)
        _answers = [[502, ""]]
        _saver.save()
        await _until("no answer", _idle)
        var taken: String = _saver._version_of(_saver._flat())
        _paint(1, 5 if not closed else 6)
        if closed:
            _auth.authenticated = false
            _saver.save()
            _auth.authenticated = true
            var kept: String = _saver.kept
            _saver.free()
            _saver = _made(SAVER).new()
            _saver.world = _world
            _saver.kept = kept
            _saver.loaded = false
            _world.add_child(_saver)
            _world.terrain_saver = _saver
        _answers = [[409, JSON.stringify({"error": "x", "version": taken})], [200, "{\"version\":\"v3\"}"]]
        _saver.restore()
        await _until("the later stroke", func(): return _saver.version == "v3")
        _check("bases", [_asked[1][1]["base"], _asked[2][1]["base"]], ["v1", taken])
        _check("both strokes", _sent_tiles(2), [6, 6] if closed else [5, 5])
        _check("nothing kept", _saver.kept, "")
    _completed["_test_answer_lost"] = true


## Another tab has kept a painting in the same place.
func _test_two_tabs() -> void:
    _paint(0, 5)
    _saver.save()
    _saver.kept = "the other tab's"
    _answers = [[200, "{\"version\":\"v2\"}"]]
    await _until("the save", _idle)
    _check("still kept", _saver.kept, "the other tab's")
    _completed["_test_two_tabs"] = true


func _test_painting_before_the_land_is_here() -> void:
    for answer in [_land(3, "v1"), [200, _land(3, "")[1].replace(JSON.parse_string(_land(3, "")[1])["data"], "")]]:
        _saver.version = ""
        _saver.loaded = false
        _world.map_data[0][0] = 2
        var before := _asked.size()
        _world.reload_terrain()
        _paint(0, 5)
        _check("not painted yet", [_world.map_data[0][0], _saver.unsaved()], [2, false])
        _answers = [answer]
        await _until("the load", func(): return _saver.loaded)
        _check("one request", _asked.size(), before + 1)
        _paint(0, 5)
        _check("painted", [_world.map_data[0][0], _saver.unsaved()], [5, true])
        _saver._saved_edits = _saver._edits
    _check("a village without land", _saver.version, "")
    _completed["_test_painting_before_the_land_is_here"] = true


## A village of another size than ours. Its land begins at a tile with numbers below 0.
func _test_land_of_another_size() -> void:
    var api: Node = root.get_node("VillageApi")
    var first := Vector2i(-20, -7)
    var size := Vector2i(150, 160)
    _world.reload_terrain()
    _answers = [_land(3, "v7", first, size)]
    await _until("the land", func(): return _saver.version == "v7")
    _check("its area", _area(), [first, size])
    for tile in [first, first + size - Vector2i.ONE, Vector2i(-1, -1), Vector2i(0, 0), Vector2i(100, 136)]:
        var at: Vector2 = api.tile_to_world(tile.x, tile.y)
        _check("tile %s and back" % tile, api.world_to_tile(at), tile)
        _check("tile %s is on the land" % tile, _world.terrain_at(at), 3)
        _world.paint_terrain(tile.x, tile.y, 5)
        _check("tile %s painted" % tile, _world.map_data[tile.y - first.y][tile.x - first.x], 5)
        _check("tile %s is water now" % tile, _world.terrain_at(at), 5)
    for tile in [first - Vector2i(1, 0), first - Vector2i(0, 1), first + Vector2i(size.x, 0), first + Vector2i(0, size.y)]:
        _check("tile %s is off the land" % tile, _world.terrain_at(api.tile_to_world(tile.x, tile.y)), -1)
    _answers = [[200, "{\"version\":\"v8\"}"]]
    _saver.save()
    await _until("the save", func(): return not _saver.unsaved())
    _check("the size in the save", [int(_asked[1][1]["width"]), int(_asked[1][1]["height"])], [size.x, size.y])
    # The engine's version of the same land (engine/sim/terrain_test.go).
    _world.set_terrain_bytes(PackedByteArray([1, 2, 3, 4, 5, 6]), 3, 2, Vector2i(-2, -1))
    _check("version", _saver._version_of(_saver._flat()), "11cb7ba6f625f3b8d74d76ffbedf877856ab81c4be8849455070c45de7739da4")
    _completed["_test_land_of_another_size"] = true


## The village grows to the north and the west while the page is open. The engine says that
## there is new land, and the page takes it: the ground, the woods at the edge and what the
## camera stops at. Nobody and nothing moves.
func _test_news_of_a_larger_village() -> void:
    var api: Node = root.get_node("VillageApi")
    _world.terrain_renderer = load("res://scripts/terrain_renderer.gd").new()
    _world.add_child(_world.terrain_renderer)
    _world.village_edge = load("res://scripts/village_edge.gd").new()
    _world.add_child(_world.village_edge)
    _world.objects_node = _world.get_node("Objects")
    var told := [0]
    _world.edge_changed.connect(func() -> void: told[0] += 1)
    var well := Node2D.new()
    well.position = Vector2(500, -300)
    _world.get_node("Objects").add_child(well)
    _world.placed_objects["well"] = well
    var ann := Node2D.new()
    ann.position = api.tile_to_world(3, 5)
    _world.get_node("Objects").add_child(ann)
    _world.placed_npcs["ann"] = ann
    var events: Node = load("res://scripts/event_client.gd").new()
    events.set_process(false)
    events.world = _world
    root.add_child(events)
    events.set_process(false)

    events._on_terrain_updated({"version": "v1"})
    events._process(5.0)
    _check("the land that is here is not asked for", _asked.size(), 0)
    # A wood round the new land, so that there is an edge.
    var size := Vector2i(270, 228)
    var land: Dictionary = JSON.parse_string(_land(3, "grown", Vector2i(-110, -160), size)[1])
    var bytes := Marshalls.base64_to_raw(land["data"])
    for i in bytes.size():
        if mini(mini(i % size.x, i / size.x), mini(size.x - 1 - i % size.x, size.y - 1 - i / size.x)) < 3:
            bytes[i] = 8
    land["data"] = Marshalls.raw_to_base64(bytes)
    _answers = [[200, JSON.stringify(land)]]
    events._on_terrain_updated({"version": "grown"})
    events._process(5.0)
    await _until("the grown land", func(): return _saver.version == "grown")
    _check("one request", _asked.size(), 1)
    _check("its area", _area(), [Vector2i(-110, -160), size])
    _check("the ground", [_world.terrain_renderer.map_width, _world.terrain_renderer.map_height, _world.terrain_renderer.first_tile],
        [size.x, size.y, Vector2i(-110, -160)])
    _check("told of the edge", told[0], 1)
    _check("the camera's rows", _world.village_edge.limits["west"].size(), size.y + 2 * 24)
    _check("the camera's first tile", _world.village_edge.limits["origin"], Vector2(-110 - 24, -160 - 24) * 32.0)
    _check("nobody moved", [well.position, ann.position], [Vector2(500, -300), api.tile_to_world(3, 5)])
    events.free()
    _completed["_test_news_of_a_larger_village"] = true


## The village grows while an admin is painting. His save has an old version.
func _test_the_village_grows() -> void:
    var api: Node = root.get_node("VillageApi")
    var well := Vector2(500, -300)
    var tile_before: Vector2i = api.world_to_tile(well)
    _paint(0, 5)
    # The news of the growth does not take his strokes away.
    _world.reload_terrain()
    _answers = [_land(3, "grown", Vector2i(-110, -160), Vector2i(270, 228))]
    await _until("the first load", func(): return _asked.size() == 1 and _answers.is_empty())
    await create_timer(0.1).timeout
    _check("still painting on the old land", [_world.map_data[0][0], _saver.version, _area()], [5, "v1", [START, Vector2i(260, 204)]])
    _answers = [[409, JSON.stringify({"error": "x", "version": "grown"})], _land(3, "grown", Vector2i(-110, -160), Vector2i(270, 228))]
    _saver.save()
    await _until("the grown land", func(): return _saver.version == "grown")
    _check("the size and the version of what he sent", [int(_asked[1][1]["width"]), int(_asked[1][1]["height"]), _asked[1][1]["base"]], [260, 204, "v1"])
    _check("its area", _area(), [Vector2i(-110, -160), Vector2i(270, 228)])
    _check("the painting is gone", [_saver.unsaved(), _saver.kept], [false, ""])
    _check("the well is where it was", api.world_to_tile(well), tile_before)
    _check("and on land", _world.terrain_at(well), 3)
    _check("old corner", _world.terrain_at(api.tile_to_world(-100, -136)), 3)
    _check("new corner", _world.terrain_at(api.tile_to_world(-110, -160)), 3)
    # And back again: the growth was taken back.
    _world.reload_terrain()
    _answers = [_land(2, "v1", START, Vector2i(260, 204))]
    await _until("the old land", func(): return _saver.version == "v1")
    _check("the old area", _area(), [START, Vector2i(260, 204)])
    _check("new corner is off the land", _world.terrain_at(api.tile_to_world(-110, -160)), -1)
    _completed["_test_the_village_grows"] = true


## A painting of an earlier session keeps its own size, whatever the page has by now.
func _test_kept_painting_of_another_size() -> void:
    _world.reload_terrain()
    _answers = [_land(3, "a", Vector2i(-4, -6), Vector2i(50, 40))]
    await _until("the land", func(): return _saver.version == "a")
    _world.paint_terrain(_world.first_tile.x, _world.first_tile.y, 5)
    _auth.authenticated = false
    _saver.save()
    var kept: String = _saver.kept
    _auth.authenticated = true
    _world.free()
    _start()
    _saver.kept = kept
    _check("something to send", _saver.restore(), true)
    _check("with its area", _area(), [Vector2i(-4, -6), Vector2i(50, 40)])
    _check("the stroke", _world.map_data[0][0], 5)
    # The village has grown since.
    _answers = [[409, JSON.stringify({"error": "x", "version": "b"})], _land(2, "b", Vector2i(-4, -9), Vector2i(50, 43))]
    await _until("the village's land", func(): return _saver.version == "b")
    _check("its base", _asked[0][1]["base"], "a")
    _check("the village's area", _area(), [Vector2i(-4, -9), Vector2i(50, 43)])
    _completed["_test_kept_painting_of_another_size"] = true


## A painting that an older page has kept names no corner, or the one of another way of
## counting (first_x and first_y). It is of the land
## that every village began with, also when other land is here.
func _test_no_first_tile() -> void:
    var shifted := _land(3, "a", Vector2i(-4, -6), Vector2i(50, 40))
    _world.reload_terrain()
    _answers = [shifted]
    await _until("shifted land", func(): return _saver.version == "a")
    var bytes := PackedByteArray()
    bytes.resize(30 * 20)
    bytes.fill(4)
    _saver.kept = JSON.stringify({"width": 30, "height": 20, "data": Marshalls.raw_to_base64(bytes), "base": "old",
        "first_x": 0, "first_y": 0})
    _check("something to send", _saver.restore(), true)
    _check("the painting's area", _area(), [START, Vector2i(30, 20)])
    var now: Dictionary = JSON.parse_string(_land(3, "b", Vector2i(5, 6), Vector2i(60, 50))[1])
    _answers = [[409, JSON.stringify({"error": "x", "version": "b"})], [200, JSON.stringify(now)]]
    await _until("the engine's land", func(): return _saver.version == "b")
    _check("what was sent", [int(_asked[1][1]["width"]), int(_asked[1][1]["height"]), _asked[1][1]["base"], Marshalls.base64_to_raw(_asked[1][1]["data"])],
        [30, 20, "old", bytes])
    _check("the engine's area", _area(), [Vector2i(5, 6), Vector2i(60, 50)])
    _completed["_test_no_first_tile"] = true


## A growth is taken back, and the engine puts it under the village again, because it could
## not save. The first piece of news is loaded, and the second tells of the land that this page
## still shows: it must not end with the smaller land.
func _test_news_during_a_load() -> void:
    var events: Node = load("res://scripts/event_client.gd").new()
    events.world = _world
    root.add_child(events)
    events.set_process(false)
    events._on_terrain_updated({"version": "small"})
    events._process(5.0)
    await _until("the load goes out", func(): return not _peers.is_empty())
    events._on_terrain_updated({"version": "v1"})
    var shown := [0]
    var count := func() -> void: shown[0] += 1
    _world.village_edge = load("res://scripts/village_edge.gd").new()
    _world.add_child(_world.village_edge)
    _world.terrain_renderer = load("res://scripts/terrain_renderer.gd").new()
    _world.add_child(_world.terrain_renderer)
    _world.objects_node = _world.get_node("Objects")
    _world.edge_changed.connect(count)
    # The second load fails: the smaller land must not have been shown in between.
    _answers = [_land(3, "small", Vector2i(-4, -6), Vector2i(50, 40)), [502, ""]]
    await _until("both loads", func(): return _asked.size() == 2)
    await create_timer(0.1).timeout
    _check("the land as it is", [_area(), _saver.version, _saver.loaded], [[START, Vector2i(260, 204)], "v1", true])
    _check("never shown", shown[0], 0)
    events._process(5.0)
    # The second piece of news comes before the first is loaded: there is nothing to do.
    events._on_terrain_updated({"version": "small"})
    events._on_terrain_updated({"version": "v1"})
    events._process(5.0)
    await create_timer(0.05).timeout
    _check("no more loads", _asked.size(), 2)
    # News that is older than the land in the answer is no reason for another load.
    events._on_terrain_updated({"version": "v2"})
    events._process(5.0)
    _answers = [_land(4, "v3")]
    await _until("the newest land", func(): return _saver.version == "v3")
    await create_timer(0.05).timeout
    _check("one load", [_asked.size(), shown[0]], [3, 1])
    events.free()
    _completed["_test_news_during_a_load"] = true
