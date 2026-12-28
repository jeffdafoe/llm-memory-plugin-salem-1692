extends SceneTree

## The frame rate report (LLM-1527, frame_rate.gd):
##
##  1. Loading is not measured, and the first report comes after a minute.
##  2. A report carries the slowest window since the last one, not the average.
##  3. A freeze counts; a hidden tab does not, even one that still gets frames.
##  4. The trees are the most that were in view during the window, not at its end.
##  5. The detail is flat and small, as the engine's client-event route wants it.
##
## Run headless: godot --headless --path client --script res://tests/frame_rate_test.gd

const FrameRate = preload("res://scripts/frame_rate.gd")

class StubWorld:
    extends Node2D
    var first_tile := Vector2i(-100, -136)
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

    var mixed := PackedFloat32Array()
    for i in 100:
        mixed.append(50.0 if i % 10 == 0 else 10.0)
    _check(is_equal_approx(FrameRate.summary(mixed)["slow_fps"], 20.0), "one frame in ten at 50 ms is a slow rate of 20")

    # Loading stutters at 5 fps; play runs at 60.
    var meter := _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 5.0)
    _play(meter, 59.0, 60.0)
    _check(_sent.is_empty(), "no report in the first minute")
    # The report waits for the window that is running, 20 seconds at most.
    _play(meter, FrameRate.WINDOW_SECONDS + 1.5, 60.0)
    _check(_sent.size() == 1, "one report after a minute, got %d" % _sent.size())
    if _sent.size() == 1:
        var detail: Dictionary = _sent[0][1]
        _check(_sent[0][0] == "frame_rate", "the kind is frame_rate")
        _check(absf(detail["slow_fps"] - 60.0) < 1.0, "loading is not in it: %s" % detail["slow_fps"])
        _check(JSON.stringify(detail).to_utf8_buffer().size() < 1024, "the detail is under 1 KB")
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

    # A freeze of 1.2 seconds in a window that is not the slowest one.
    meter = _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 60.0)
    _play(meter, 10.0, 60.0)
    meter.tick(1.2)
    _play(meter, 12.0, 60.0)
    _play(meter, 60.0, 30.0)
    _check(_sent.size() == 1 and _sent[0][1]["worst_ms"] == 1200, "a freeze is reported")
    _check(_sent.size() == 1 and _sent[0][1]["slow_fps"] < 31.0, "with the slowest window")

    # The same freeze, and away to another tab before its window is over.
    meter = _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 60.0)
    meter.tick(1.2)
    meter.set_hidden(true)
    meter.set_hidden(false)
    _play(meter, 80.0, 60.0)
    _check(_sent.size() == 1 and _sent[0][1]["worst_ms"] == 1200, "a freeze in a broken-off window is reported")

    # A hidden tab that still gets a frame a second.
    meter = _new_meter()
    _play(meter, FrameRate.SETTLE_SECONDS, 60.0)
    _play(meter, 30.0, 60.0)
    meter.set_hidden(true)
    _play(meter, 300.0, 1.0)
    _check(_sent.is_empty(), "nothing is measured while the tab is hidden")
    meter.set_hidden(false)
    _play(meter, 65.0, 60.0)
    _check(_sent.size() == 1 and _sent[0][1]["worst_ms"] < 100, "nor is it a slow frame after")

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

    # Out of the wood just before the window ends: the report still has its trees.
    meter = _new_meter()
    world = meter.world
    _play(meter, FrameRate.SETTLE_SECONDS, 60.0)
    var tree := Node2D.new()
    tree.position = get_root().get_canvas_transform().affine_inverse() * (get_root().get_visible_rect().size / 2.0)
    tree.set_meta("asset_id", "frame-rate-tree")
    world.add_child(tree)
    world.placed_objects["near"] = tree
    _play(meter, 15.0, 20.0)
    world.placed_objects.clear()
    _play(meter, 70.0, 60.0)
    _check(_sent.size() == 1 and _sent[0][1]["trees"] == 1, "the most trees in view of the slow window")

    if _failures == 0:
        print("frame_rate_test: all checks passed")
    quit(1 if _failures > 0 else 0)
