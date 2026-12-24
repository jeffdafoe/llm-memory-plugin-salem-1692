extends SceneTree

## Headless harness for the pointer that draws a player's eye (pointer.gd,
## LLM-855): where its tip lands, its picture, and its pulse.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/pointer_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Pointer = preload("res://scripts/pointer.gd")

const TESTS := [
    "_test_at_a_point",
    "_test_on_a_box",
    "_test_art",
    "_test_pulse",
    "_test_scaled_pulse",
    "_test_runs_on_its_own",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[pointer_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[pointer_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


## Where the arrow's tip is drawn, in the parent's coordinates.
func _drawn_tip(p: Sprite2D) -> Vector2:
    return p.position + Pointer.TIP * p.scale


func _near(got: Vector2, want: Vector2) -> bool:
    return got.distance_to(want) < 0.001


func _test_at_a_point() -> void:
    var p = Pointer.at(Vector2(40.5, 12.0))
    _check("the tip is on the point", _near(_drawn_tip(p), Vector2(40.5, 12.0)), true)
    _check("not centred", p.centered, false)
    _check("the glow is bright at rest", p.glow.modulate.a, 1.0)
    _check("smoothed, not blocky", p.texture_filter, CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS)
    p.free()
    _done()


func _test_on_a_box() -> void:
    var p = Pointer.on(Rect2(62, 14, 36, 34))
    _check("the tip is on the box's middle", _near(_drawn_tip(p), Vector2(80, 31)), true)
    p.free()
    _done()


## The numbers the script holds are the picture's own.
func _test_art() -> void:
    var image: Image = Pointer.ART.get_image()
    var solid := Rect2i()
    var first := Vector2i(-1, -1)
    for y in image.get_height():
        for x in image.get_width():
            if image.get_pixel(x, y).a8 <= 200:
                continue
            var here := Vector2i(x, y)
            solid = Rect2i(here, Vector2i.ONE) if first.x < 0 else solid.merge(Rect2i(here, Vector2i.ONE))
            if first.x < 0 or x + y < first.x + first.y:
                first = here
    _check("TIP is the solid pixel nearest the upper left", Vector2(first), Pointer.TIP)
    _check("ART_LONG is the arrow's long side", absf(maxi(solid.size.x, solid.size.y) - Pointer.ART_LONG) <= 2.0, true)
    _check("the glow is on the same canvas", Pointer.GLOW.get_size(), Pointer.ART.get_size())
    _check("the picture has the smaller copies it is drawn from", image.has_mipmaps(), true)
    _check("so has the glow", Pointer.GLOW.get_image().has_mipmaps(), true)
    _done()


func _test_pulse() -> void:
    var p = Pointer.at(Vector2(10, 10))
    p.pose(Pointer.PERIOD / 2.0)
    _check("half a pulse: drawn back along the diagonal", _near(_drawn_tip(p), Vector2(10, 10) + Vector2.ONE * Pointer.POKE), true)
    _check("half a pulse: the glow is dim", is_equal_approx(p.glow.modulate.a, Pointer.GLOW_MIN), true)
    _check("the arrow itself does not fade", p.modulate.a, 1.0)
    p.pose(Pointer.PERIOD)
    _check("a full pulse: back on the point", _near(_drawn_tip(p), Vector2(10, 10)), true)
    _check("a full pulse: the glow is bright", p.glow.modulate.a, 1.0)
    p.free()
    _done()


func _test_scaled_pulse() -> void:
    var one = Pointer.at(Vector2(10, 10))
    var p = Pointer.at(Vector2(10, 10), 2.0)
    _check("drawn at the scale", _near(p.scale, one.scale * 2.0), true)
    _check("the tip stays on the point", _near(_drawn_tip(p), Vector2(10, 10)), true)
    p.pose(Pointer.PERIOD / 2.0)
    _check("the poke grows with it", _near(_drawn_tip(p), Vector2(10, 10) + Vector2.ONE * Pointer.POKE * 2.0), true)
    one.free()
    p.free()
    _done()


func _test_runs_on_its_own() -> void:
    var p = Pointer.at(Vector2(10, 10))
    root.add_child(p)
    await process_frame
    await process_frame
    _check("on the tree its clock runs by itself", p._time > 0.0, true)
    p.free()
    _done()
