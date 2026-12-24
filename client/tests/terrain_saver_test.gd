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


## The engine's answer to a load: land of one kind of tile.
func _land(tile: int, version: String) -> Array:
    var bytes := PackedByteArray()
    bytes.resize(_world.map_width * _world.map_height)
    bytes.fill(tile)
    return [200, JSON.stringify({"map_w": _world.map_width, "map_h": _world.map_height, "pad_x": _world.pad_x, "pad_y": _world.pad_y,
        "tile_size": 32, "data": Marshalls.raw_to_base64(bytes), "version": version})]


## The tile that request i sent for the map's first cell and the one beside it.
func _sent_tiles(i: int) -> Array:
    var bytes := Marshalls.base64_to_raw(_asked[i][1]["data"])
    _check("request %d: tiles" % i, bytes.size(), _world.map_width * _world.map_height)
    return [bytes[0], bytes[1]]


func _paint(x: int, tile: int) -> void:
    _world.paint_terrain(x - _world.pad_x, -_world.pad_y, tile)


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
    await _until("the land as it is", func(): return _saver.version == "v9")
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
