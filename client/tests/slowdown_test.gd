extends SceneTree

## The record of a slowdown (LLM-1630, slowdown.gd):
##
##  1. Under half of the device's own normal for five seconds in a row is written
##     when it is over; a shorter one is not. A device that is slow all the time has
##     nothing to write, and a slow start does not spoil the normal.
##  2. A frame of a second is a freeze, also before the normal is known. A slow spell
##     that begins with one is one record.
##  3. One record a minute. A spell longer than that is written once, while it runs.
##  4. Loading, a hidden tab and a device that slept are no slowdown, but a spell that
##     runs when the tab goes away is written then.
##  5. The place: the building, else the nearest place, and the character's own tile.
##  6. What can cost a long frame by itself is named.
##
## Run headless: godot --headless --path client --script res://tests/slowdown_test.gd

const FrameRate = preload("res://scripts/frame_rate.gd")
const Slowdown = preload("res://scripts/slowdown.gd")

class StubWorld:
    extends Node2D
    signal world_ready
    var placed_objects := {}
    var placed_npcs := {}
    var pc_actor_id := "me"
    var current_weather := "storm"
    var current_phase := "night"
    func is_snowing() -> bool:
        return false

var _failures := 0
var _sent: Array = []
var _leaving: Array = []
var _world: StubWorld = null


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(1))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _check(ok: bool, what: String) -> void:
    if not ok:
        _failures += 1
        printerr("FAIL: ", what)


## A meter in a village with a Tavern, a Sawmill, a tree between them, and the
## character outside, nearest to the tree.
func _new_meter(up := true) -> Node:
    _sent.clear()
    _leaving.clear()
    _world = StubWorld.new()
    get_root().add_child(_world)
    var catalog := get_root().get_node("Catalog")
    catalog.assets["slow-house"] = {"category": "structure", "name": "Timber House"}
    catalog.assets["slow-tree"] = {"category": "tree", "name": "Forest Oak"}
    _place("tavern", "slow-house", "Tavern", Vector2(0, 0))
    _place("sawmill", "slow-house", "Sawmill", Vector2(-3200, 0))
    _place("oak", "slow-tree", "Red Oak", Vector2(-2000, 0))
    _place("nameless", "slow-house", "", Vector2(-1960, 0))
    var me := Node2D.new()
    me.position = Vector2(-1950, 40)
    _world.add_child(me)
    _world.placed_npcs["me"] = me
    var meter := Node.new()
    meter.set_script(FrameRate)
    meter.world = _world
    meter.report = func(_kind: String, _detail: Dictionary) -> void: pass
    meter.slowdown.report = func(kind: String, detail: Dictionary, leaving: bool) -> void:
        _check(kind == "slowdown", "the kind is slowdown")
        _sent.append(detail)
        _leaving.append(leaving)
    _world.add_child(meter)
    meter.set_process(false)
    if up:
        _world.world_ready.emit()
        _play(meter, FrameRate.SETTLE_SECONDS, 5.0)
    return meter


func _place(id: String, asset: String, display_name: String, at: Vector2) -> void:
    var node := Node2D.new()
    node.position = at
    node.set_meta("asset_id", asset)
    node.set_meta("display_name", display_name)
    _world.add_child(node)
    _world.placed_objects[id] = node


func _play(meter: Node, seconds: float, fps: float) -> void:
    for i in int(round(seconds * fps)):
        meter.tick(1.0 / fps)


func _run() -> void:
    _test_drop()
    _test_normal()
    _test_freeze()
    _test_limit()
    _test_long_spell()
    _test_away()
    _test_loading()
    _test_place()
    _test_during()
    if _failures == 0:
        print("slowdown_test: all checks passed")
    quit(1 if _failures > 0 else 0)


func _test_drop() -> void:
    var meter := _new_meter()
    meter.slowdown.windows = func() -> String: return "talk, pack"
    _play(meter, 90.0, 22.0)
    _play(meter, 4.0, 8.0)
    _play(meter, 10.0, 22.0)
    _check(_sent.is_empty(), "four slow seconds are not written")
    _play(meter, 10.0, 12.0)
    _play(meter, 10.0, 22.0)
    _check(_sent.is_empty(), "nor is a rate just over half")

    _play(meter, 6.0, 8.0)
    # One good second in the middle does not end it.
    _play(meter, 1.0, 22.0)
    _play(meter, 6.0, 8.0)
    _check(_sent.is_empty(), "nothing is written before it is over")
    _play(meter, 5.0, 22.0)
    _check(_sent.size() == 1, "one record for one drop, got %d" % _sent.size())
    if _sent.size() != 1:
        return
    var detail: Dictionary = _sent[0]
    print("slowdown_test: a record ", JSON.stringify(detail))
    _check(detail["what"] == "slow" and detail["end"] == "recovered", "a drop that ended")
    _check(detail["fps"] > 7.5 and detail["fps"] < 10.0, "the rate during it, got %s" % detail["fps"])
    _check(detail["normal_fps"] == 22, "the normal of this device, got %s" % detail["normal_fps"])
    _check(absf(detail["seconds"] - 13.0) < 1.6, "how long it was, without the good seconds after it, got %s" % detail["seconds"])
    _check(detail["worst_ms"] == 125, "the longest frame, got %s" % detail["worst_ms"])
    _check(detail["weather"] == "storm" and detail["phase"] == "night", "the weather and the night")
    _check(detail["window"] == "talk, pack", "the windows that were open")
    _check(detail["during"] == "", "nothing else happened")
    _check(detail["device"] == "computer", "the kind of device")
    for key in ["zoom", "trees", "system", "width", "height", "gpu"]:
        _check(detail.has(key), "the detail has " + key)
    for value in detail.values():
        _check(typeof(value) in [TYPE_BOOL, TYPE_INT, TYPE_FLOAT, TYPE_STRING], "the detail is flat")
    _check(JSON.stringify(detail).to_utf8_buffer().size() < 1024, "the detail is under 1 KB")
    _check(_leaving[0] == false, "nobody is leaving")


func _test_normal() -> void:
    # Slow all the time.
    var meter := _new_meter()
    _play(meter, 600.0, 7.0)
    _check(_sent.is_empty(), "a device that is always slow has no slowdown")
    _check(meter.slowdown.normal() == 7, "its normal is slow")

    # Before the normal is known, a low rate means nothing.
    meter = _new_meter()
    _play(meter, 40.0, 60.0)
    _play(meter, 8.0, 10.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.is_empty(), "nothing is compared before the normal is known")

    # Two slow minutes at the start, then five good ones.
    meter = _new_meter()
    _play(meter, 120.0, 12.0)
    _play(meter, 300.0, 50.0)
    _check(_sent.is_empty(), "a slow start is no slowdown")
    _play(meter, 10.0, 15.0)
    _play(meter, 5.0, 50.0)
    _check(_sent.size() == 1 and _sent[0]["normal_fps"] >= 49, "and it does not spoil the normal")

    # A fast screen: 65 is under half of 144 and slow for nobody.
    meter = _new_meter()
    _play(meter, 90.0, 144.0)
    _play(meter, 10.0, 65.0)
    _play(meter, 5.0, 144.0)
    _check(_sent.is_empty(), "a rate that is fast enough is no slowdown")

    # The normal follows the last twenty minutes, and forgets what is older.
    meter = _new_meter()
    _play(meter, 1300.0, 50.0)
    _play(meter, 1300.0, 20.0)
    _check(meter.slowdown.normal() in [19, 20], "the normal follows the device, got %s" % meter.slowdown.normal())
    _play(meter, 1300.0, 50.0)
    _check(meter.slowdown.normal() in [49, 50], "and follows it back, got %s" % meter.slowdown.normal())
    _check(meter.slowdown._rates.size() == Slowdown.NORMAL_SECONDS, "no more seconds are kept than that")


func _test_freeze() -> void:
    var meter := _new_meter()
    _play(meter, 5.0, 60.0)
    meter.tick(0.9)
    _play(meter, 3.0, 60.0)
    _check(_sent.is_empty(), "a frame of 0.9 seconds is no freeze")
    meter.tick(1.4)
    _play(meter, 3.0, 60.0)
    _check(_sent.size() == 1, "a freeze is written before the normal is known")
    if _sent.size() == 1:
        _check(_sent[0]["what"] == "freeze" and _sent[0]["worst_ms"] == 1400, "with its length")
        _check(_sent[0]["normal_fps"] == 0 and not _sent[0].has("fps"), "and no rate to compare")
        _check(_sent[0]["place"] == "near Sawmill", "and its place")

    # A long freeze by itself is not five slow seconds.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(7.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["what"] == "freeze", "seven seconds in one frame are a freeze")

    # A freeze and short dips after it, never five slow seconds in a row.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(1.4)
    for i in 3:
        _play(meter, 2.0, 12.0)
        _play(meter, 2.0, 60.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["what"] == "freeze", "short dips do not add up to a drop")

    # A freeze, one good second, and slow after it.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(1.4)
    _play(meter, 1.0, 60.0)
    _play(meter, 10.0, 12.0)
    _play(meter, 80.0, 60.0)
    _check(_sent.size() == 1, "a drop that begins with a freeze is one record, got %d" % _sent.size())
    _check(_sent.size() == 1 and _sent[0]["what"] == "slow" and _sent[0]["worst_ms"] == 1400, "the drop, with the freeze in it")


func _test_limit() -> void:
    var meter := _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(1.2)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1, "the first goes out at once")
    meter.tick(1.1)
    _play(meter, 5.0, 60.0)
    _play(meter, 8.0, 12.0)
    _play(meter, 5.0, 60.0)
    meter.tick(1.3)
    _play(meter, 25.0, 60.0)
    _check(_sent.size() == 1, "the others wait, got %d" % _sent.size())
    _play(meter, 15.0, 60.0)
    _check(_sent.size() == 2, "one more after a minute, got %d" % _sent.size())
    if _sent.size() == 2:
        _check(_sent[1]["what"] == "slow" and _sent[1]["missed"] == 2, "the longest of them, which counts the others")
        _check(not _sent[0].has("missed"), "the first missed none")
    _play(meter, 120.0, 60.0)
    _check(_sent.size() == 2, "and nothing after that")


func _test_long_spell() -> void:
    var meter := _new_meter()
    _play(meter, 300.0, 60.0)
    _play(meter, 58.0, 12.0)
    _check(_sent.is_empty(), "a spell that runs waits for its end")
    _play(meter, 4.0, 12.0)
    _check(_sent.size() == 1 and _sent[0]["end"] == "still_slow", "or for a minute")
    _play(meter, 150.0, 12.0)
    _play(meter, 100.0, 60.0)
    _check(_sent.size() == 1, "and is not written again, got %d" % _sent.size())
    _play(meter, 8.0, 12.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 2, "the next one is")


func _test_away() -> void:
    # The page closes in the middle of a drop.
    var meter := _new_meter()
    _play(meter, 90.0, 60.0)
    _play(meter, 8.0, 12.0)
    meter.set_hidden(true)
    _check(_sent.size() == 1 and _sent[0]["end"] == "page_left", "a drop that runs when the tab goes is written then")
    _check(_leaving == [true], "as the last thing a page does")
    # A hidden tab gets a frame a second.
    _play(meter, 300.0, 1.0)
    meter.set_hidden(false)
    _play(meter, 90.0, 60.0)
    _check(_sent.size() == 1, "a hidden tab is no slowdown, got %d" % _sent.size())

    # A freeze that the player answers by closing the page, in the same second.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(1.5)
    meter.set_hidden(true)
    _check(_sent.size() == 1 and _sent[0]["what"] == "freeze" and _leaving == [true], "nor is a freeze lost")

    # Three slow seconds, then away: no record, and they do not count after it.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    _play(meter, 3.0, 12.0)
    meter.set_hidden(true)
    meter.set_hidden(false)
    _play(meter, 3.0, 12.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.is_empty(), "what comes before and after is not one spell")

    # A device that slept with the tab in front.
    meter = _new_meter()
    _play(meter, 90.0, 60.0)
    meter.tick(FrameRate.AWAY_SECONDS + 1.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.is_empty(), "a device that slept did not freeze")


func _test_loading() -> void:
    # A slow device loads for a minute.
    var meter := _new_meter(false)
    _play(meter, 60.0, 5.0)
    meter.tick(3.0)
    _world.world_ready.emit()
    meter.tick(2.0)
    _play(meter, 10.0, 5.0)
    _play(meter, 90.0, 60.0)
    _check(_sent.is_empty(), "loading and the fade-in are no slowdown")
    # A reconnect says that the village is there once more; it is no new start.
    _world.world_ready.emit()
    meter.tick(1.5)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1, "a reconnect does not stop the measuring")


func _freeze_place(meter: Node) -> Dictionary:
    _sent.clear()
    _play(meter, 70.0, 60.0)
    meter.tick(1.2)
    _play(meter, 3.0, 60.0)
    _check(_sent.size() == 1, "one freeze, one record")
    return _sent[0] if _sent.size() == 1 else {}


func _test_place() -> void:
    var meter := _new_meter()
    var me: Node2D = _world.placed_npcs["me"]
    var detail := _freeze_place(meter)
    _check(detail.get("place") == "near Sawmill", "outside: the nearest place with a name, not a tree, got %s" % detail.get("place"))
    # x -1950 is in the tile that begins at -1952, counted from world (0,0).
    _check(detail.get("tile_x") == -61 and detail.get("tile_y") == 1, "his own tile, got %s, %s" % [detail.get("tile_x"), detail.get("tile_y")])

    me.set_meta("inside", true)
    me.set_meta("inside_structure_id", "tavern")
    _check(_freeze_place(meter).get("place") == "Tavern", "inside: the building, however far its door is")
    me.set_meta("inside_structure_id", "nameless")
    _check(_freeze_place(meter).get("place") == "Timber House", "a building without a name of its own")
    me.set_meta("inside", false)
    _place("long", "slow-house", "x".repeat(300), me.position)
    _check(str(_freeze_place(meter).get("place")).length() == Slowdown.LONGEST_NAME, "a long name is cut")

    # Slow outside, and into the Tavern before that is long enough.
    _world.placed_objects.erase("long")
    _play(meter, 70.0, 60.0)
    _sent.clear()
    _play(meter, 3.0, 12.0)
    me.set_meta("inside", true)
    me.set_meta("inside_structure_id", "tavern")
    meter.slowdown.happened("entering a room")
    _play(meter, 6.0, 12.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["place"] == "near Sawmill" and _sent[0]["during"] == "", "the place where it began")
    # But a freeze on the way in belongs to the room.
    me.set_meta("inside", false)
    _play(meter, 70.0, 60.0)
    _sent.clear()
    _play(meter, 2.0, 12.0)
    me.set_meta("inside", true)
    meter.slowdown.happened("entering a room")
    meter.tick(1.2)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["place"] == "Tavern" and _sent[0]["during"] == "entering a room", "a freeze: where it was")
    me.set_meta("inside", false)

    # The village is taken down for a reconnect, the character too.
    meter.slowdown.reconnecting()
    _world.placed_npcs.clear()
    _world.placed_objects.clear()
    detail = _freeze_place(meter)
    _check(detail.get("place") == "near Sawmill" and detail.get("tile_x") == -61, "in a reconnect: where he was before it")
    # Slow from the rebuilding on, and long enough only after it.
    _play(meter, 70.0, 60.0)
    _sent.clear()
    _play(meter, 3.0, 12.0)
    _world.world_ready.emit()
    _play(meter, 5.0, 12.0)
    _play(meter, 5.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["place"] == "near Sawmill", "also when it ends meanwhile")
    _check(_freeze_place(meter).get("place") == "", "after the reconnect that place is forgotten")

    # Nobody yet: a new player in the character window.
    meter = _new_meter()
    _world.placed_npcs.clear()
    detail = _freeze_place(meter)
    _check(detail.get("place") == "" and not detail.has("tile_x"), "no character, no place")


func _test_during() -> void:
    var meter := _new_meter()
    _play(meter, 90.0, 60.0)
    meter.slowdown.happened("entering a room")
    meter.tick(1.2)
    _play(meter, 3.0, 60.0)
    _check(_sent.size() == 1 and _sent[0]["during"] == "entering a room", "a freeze on the way into a room says so")
    _play(meter, 70.0, 60.0)
    meter.tick(1.2)
    _play(meter, 3.0, 60.0)
    _check(_sent.size() == 2 and _sent[1]["during"] == "", "a later one does not")
    _play(meter, 70.0, 60.0)
    meter.set_hidden(true)
    meter.set_hidden(false)
    meter.tick(1.2)
    _play(meter, 3.0, 60.0)
    _check(_sent.size() == 3 and _sent[2]["during"] == "coming back", "nor one as the player comes back")
