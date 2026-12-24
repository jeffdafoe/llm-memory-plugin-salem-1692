extends SceneTree

## The frame rate report (LLM-1527, frame_rate.gd):
##
##  1. Loading is not measured, and the first report comes after a minute.
##  2. A report carries the slowest window since the last one, not the average.
##  3. A tab in the background is no slow frame.
##  4. The detail is flat and small, as the engine's client-event route wants it.
##
## Run headless: godot --headless --path client --script res://tests/frame_rate_test.gd

const FrameRate = preload("res://scripts/frame_rate.gd")

class StubWorld:
    extends Node2D
    var pad_x := 100
    var pad_y := 136
    var placed_objects := {}

var _failures := 0
var _sent: Array = []


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(1))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _check(ok: bool, what: String) -> void:
    if not ok:
        _failures += 1
        printerr("FAIL: ", what)


func _new_meter() -> Node:
    _sent.clear()
    var world := StubWorld.new()
    get_root().add_child(world)
    var meter := Node.new()
    meter.set_script(FrameRate)
    meter.world = world
    meter.report = func(kind: String, detail: Dictionary) -> void: _sent.append([kind, detail])
    world.add_child(meter)
    meter.set_process(false)
    return meter


func _play(meter: Node, seconds: float, fps: float) -> void:
    for i in int(round(seconds * fps)):
        meter.tick(1.0 / fps)


func _run() -> void:
    var s: Dictionary = FrameRate.summary(PackedFloat32Array([10.0, 10.0, 10.0, 10.0, 60.0]))
    _check(is_equal_approx(s["fps"], 50.0), "five frames in 100 ms are 50 fps, got %s" % s["fps"])
    _check(s["worst_ms"] == 60, "the worst frame is 60 ms")

    # Loading stutters at 5 fps; play runs at 60.
    var meter := _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 5.0)
    _play(meter, 50.0, 60.0)
    _check(_sent.is_empty(), "no report in the first minute")
    _play(meter, 40.0, 60.0)
    _check(_sent.size() == 1, "one report after a minute, got %d" % _sent.size())
    if _sent.size() == 1:
        var detail: Dictionary = _sent[0][1]
        _check(_sent[0][0] == "frame_rate", "the kind is frame_rate")
        _check(absf(detail["slow_fps"] - 60.0) < 1.0, "loading is not in it: %s" % detail["slow_fps"])
        _check(JSON.stringify(detail).length() < 1024, "the detail is under 1 KB")
        for key in ["fps", "slow_fps", "worst_ms", "tile_x", "tile_y", "zoom", "trees", "indoors", "system", "width", "height", "gpu"]:
            _check(detail.has(key), "the detail has " + key)
        for value in detail.values():
            _check(typeof(value) in [TYPE_BOOL, TYPE_INT, TYPE_FLOAT, TYPE_STRING], "the detail is flat")

    # One slow window among fast ones is the one that is sent.
    _sent.clear()
    _play(meter, 80.0, 60.0)
    _play(meter, FrameRate.WINDOW_SECONDS, 20.0)
    _play(meter, 100.0, 60.0)
    _check(_sent.size() == 1, "one more report after three minutes, got %d" % _sent.size())
    if _sent.size() == 1:
        _check(_sent[0][1]["slow_fps"] < 25.0, "the slow window is sent: %s" % _sent[0][1]["slow_fps"])

    # Away in another tab for a minute.
    meter = _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 60.0)
    _play(meter, 30.0, 60.0)
    meter.tick(60.0)
    _play(meter, 65.0, 60.0)
    _check(_sent.size() == 1 and _sent[0][1]["worst_ms"] < 100, "a gap is not a slow frame")

    # Trees in view: one in the middle, one with only its crown in, one far off.
    var world: Node2D = meter.world
    var catalog := get_root().get_node("Catalog")
    catalog.assets["frame-rate-tree"] = {"category": "tree"}
    for at in [Vector2(100, 100), Vector2(100, 600), Vector2(100, 5000)]:
        var tree := Node2D.new()
        tree.position = at
        tree.set_meta("asset_id", "frame-rate-tree")
        world.add_child(tree)
        world.placed_objects[str(at)] = tree
    _check(meter.trees_in(Rect2(0, 0, 640, 480)) == 2, "two trees show, got %d" % meter.trees_in(Rect2(0, 0, 640, 480)))

    if _failures == 0:
        print("frame_rate_test: all checks passed")
    quit(1 if _failures > 0 else 0)
