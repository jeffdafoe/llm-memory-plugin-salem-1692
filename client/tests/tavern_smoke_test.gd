extends SceneTree

## Headless harness for the Tavern's chimney smoke (LLM-1224): the Tavern
## always smokes, wood smoke while its hearth burns and a wisp while it has no
## wood on it (LLM-1631). Places the Tavern the way world.gd does
## (_place_object, the catalog values migration LLM-1584-tavern-exterior sets)
## and checks:
##   - the flue the client puffs from is the dark mouth of the chimney painted
##     on the sheet (tools/structure-art/tavern.py), so the smoke leaves the chimney;
##   - a fire burning at load (hearth_lit_until ahead of the engine clock)
##     gives wood smoke; a cold hearth and a fire already burned out, a wisp;
##   - object_hearth_changed changes it to wood smoke, and one without
##     lit_until to a wisp;
##   - it sinks to a wisp by itself when the engine clock passes lit_until, and
##     wood on it after that brings the wood smoke back;
##   - before the first world read gives the engine clock, a fire with a
##     burn-out time gives wood smoke;
##   - a building with no hearth chimney gets no smoke from the frame;
##   - a resync (world.reset_world_state, then the objects placed again) from a
##     burning read and then a cold one leaves one smoke each time, the old
##     Tavern's smoke gone with it.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/tavern_smoke_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_flue_is_the_chimney",
    "_test_smoke_follows_the_fire",
    "_test_no_chimney_no_smoke",
    "_test_resync_replaces_the_smoke",
]

const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")

## As migration LLM-1584-tavern-exterior sets them.
const TAVERN := "c0931ece-b4ae-4e51-9ba8-a095b7687300"
const SHEET := "res://assets/structures/tavern.png"
const FRAME := Vector2i(464, 392)
const ANCHOR := Vector2(220.0 / 464.0, 329.0 / 392.0)
const AT := Vector2(1584, 656)
const NOW := 1796500000.0

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[tavern_smoke_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[tavern_smoke_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _register(catalog: Node) -> void:
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets[TAVERN] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure",
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


## A world with its engine clock at `now` (0: no world read yet).
func _world(now: float) -> Node2D:
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    world._engine_clock_unix = now
    world._engine_clock_read_ms = Time.get_ticks_msec()
    return world


func _free(world, events = null) -> void:
    if events != null:
        events.free()
    world.objects_node.queue_free()
    world.free()


func _iso(unix: float) -> String:
    return Time.get_datetime_string_from_unix_time(int(unix)) + "Z"


func _place(world, until: String, id := "tavern", asset := TAVERN) -> Node2D:
    var data := {"id": id, "asset_id": asset, "x": AT.x, "y": AT.y, "current_state": "default",
        "tags": ["business", "lodging", "tavern", "hearth"]}
    if until != "":
        data["hearth_lit_until"] = until
    world._place_object(data)
    return world.placed_objects[id]


## What leaves the chimney: "wood" smoke, a "wisp", or "none".
func _smoke_of(node: Node2D) -> String:
    var smoke = node.get_node_or_null("HearthSmoke")
    if smoke == null or not smoke.lit:
        return "none"
    match [smoke.every, smoke.largest, smoke.soot]:
        [ChimneySmoke.EVERY, ChimneySmoke.LARGEST, ChimneySmoke.WOOD_SMOKE]:
            return "wood"
        [ChimneySmoke.WISP_EVERY, ChimneySmoke.WISP_LARGEST, ChimneySmoke.WISP_SMOKE]:
            return "wisp"
    return "neither"


## The flue sits on the dark mouth of the painted chimney, in both looks.
func _test_flue_is_the_chimney() -> void:
    var img: Image = load(SHEET).get_image()
    var flue: Vector2 = ChimneySmoke.hearth_flue(TAVERN)
    _check("the Tavern has a hearth chimney", flue != null, true)
    for frame in 2:
        var p := Vector2i(ANCHOR * Vector2(FRAME) + flue) + Vector2i(FRAME.x * frame, 0)
        var c := img.get_pixelv(p)
        _check("frame %d: the flue pixel is the flue's dark (%s)" % [frame, c], c.a == 1.0 and c.r < 0.12 and c.g < 0.12 and c.b < 0.12, true)
        # A few pixels above it is open sky: the chimney's top is there.
        _check("frame %d: open air above the flue" % frame, img.get_pixelv(p + Vector2i(0, -12)).a, 0.0)
    _done()


func _test_smoke_follows_the_fire() -> void:
    _register(root.get_node("Catalog"))
    # Burning at load.
    var world = _world(NOW)
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    var tavern := _place(world, _iso(NOW + 3600.0))
    _check("burning at load: wood smoke", _smoke_of(tavern), "wood")
    var smoke = tavern.get_node("HearthSmoke")
    _check("the smoke leaves the Tavern's flue", smoke.flue, ChimneySmoke.hearth_flue(TAVERN))
    # Put out (a frame without lit_until), then stoked again.
    events._handle_message(JSON.stringify({"type": "object_hearth_changed", "data": {"id": "tavern", "at": _iso(NOW)}}))
    _check("put out: a wisp", _smoke_of(tavern), "wisp")
    events._handle_message(JSON.stringify({"type": "object_hearth_changed", "data": {"id": "tavern", "lit_until": _iso(NOW + 600.0), "at": _iso(NOW)}}))
    _check("stoked: wood smoke", _smoke_of(tavern), "wood")
    await process_frame
    await process_frame
    _check("still wood smoke before its time", _smoke_of(tavern), "wood")
    # The engine clock passes the burn-out time: it sinks with no frame.
    world._engine_clock_unix = NOW + 601.0
    world._engine_clock_read_ms = Time.get_ticks_msec()
    await process_frame
    await process_frame
    _check("burned out on the clock: a wisp", _smoke_of(tavern), "wisp")
    events._handle_message(JSON.stringify({"type": "object_hearth_changed", "data": {"id": "tavern", "lit_until": _iso(NOW + 7200.0), "at": _iso(NOW + 601.0)}}))
    await process_frame
    await process_frame
    _check("wood on it again: wood smoke", _smoke_of(tavern), "wood")
    _check("the same smoke all along", tavern.get_node("HearthSmoke"), smoke)
    _free(world, events)

    # A cold hearth and a fire already out at load.
    for until in ["", _iso(NOW - 60.0)]:
        world = _world(NOW)
        tavern = _place(world, until)
        _check("cold or out at load (%s): a wisp" % until, _smoke_of(tavern), "wisp")
        await process_frame
        await process_frame
        _check("cold or out at load (%s): still a wisp" % until, _smoke_of(tavern), "wisp")
        _free(world)

    # No engine clock yet: a fire with a burn-out time counts as burning.
    world = _world(0.0)
    tavern = _place(world, _iso(NOW + 3600.0))
    _check("before the clock: wood smoke", _smoke_of(tavern), "wood")
    await process_frame
    _check("before the clock: still wood smoke a frame later", _smoke_of(tavern), "wood")
    _free(world)
    _done()


## The smoke emitters anywhere under the objects layer.
func _emitters(world) -> int:
    return world.objects_node.find_children(HEARTH_SMOKE_NAME, "", true, false).filter(
        func(n): return is_instance_valid(n) and not n.is_queued_for_deletion()).size()

const HEARTH_SMOKE_NAME := "HearthSmoke"


## A resync rebuilds the village from a fresh read: the old Tavern and its
## smoke go, and the new one smokes as the read says its fire is.
func _test_resync_replaces_the_smoke() -> void:
    _register(root.get_node("Catalog"))
    var world = _world(NOW)
    var first := _place(world, _iso(NOW + 3600.0))
    _check("before the resync: one smoke", _emitters(world), 1)
    world.reset_world_state()
    var burning := _place(world, _iso(NOW + 3600.0))
    await process_frame
    _check("the old Tavern is freed", is_instance_valid(first), false)
    _check("a burning read: one smoke", _emitters(world), 1)
    _check("a burning read: wood smoke", _smoke_of(burning), "wood")
    world.reset_world_state()
    var cold := _place(world, "")
    await process_frame
    _check("the burning Tavern is freed", is_instance_valid(burning), false)
    _check("a cold read: one smoke", _emitters(world), 1)
    _check("a cold read: a wisp", _smoke_of(cold), "wisp")
    _free(world)
    _done()


## A hearth in a building with no chimney drawn (any other asset) smokes nowhere.
func _test_no_chimney_no_smoke() -> void:
    var catalog: Node = root.get_node("Catalog")
    var entry: Dictionary = catalog.assets[TAVERN].duplicate(true)
    catalog.assets["cottage"] = entry
    var world = _world(NOW)
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    var cottage := _place(world, _iso(NOW + 3600.0), "cottage", "cottage")
    _check("a hearth with no chimney: no smoke at load", cottage.get_node_or_null("HearthSmoke"), null)
    events._handle_message(JSON.stringify({"type": "object_hearth_changed", "data": {"id": "cottage", "lit_until": _iso(NOW + 600.0), "at": _iso(NOW)}}))
    _check("a hearth with no chimney: no smoke from a frame", cottage.get_node_or_null("HearthSmoke"), null)
    _free(world, events)
    _done()
