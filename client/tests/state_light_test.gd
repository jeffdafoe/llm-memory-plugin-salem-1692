extends SceneTree

## Headless regression harness for the lights of placed objects (world.gd
## attach_state_light).
##
## What this file exists to catch:
##
##  1. A light with a pair_offset_x (the double lamp post, LLM-1210) draws two
##     equal lights, one each side of its offset; any other light draws one.
##  2. Lighting a lamp again leaves no light of its old state behind.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/state_light_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_one_light",
    "_test_a_pair_of_lights",
    "_test_changing_state_replaces_the_pair",
]

var _world: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""

func _initialize() -> void:
    _world = load("res://scripts/world.gd").new()
    for t in TESTS:
        _current = t
        call(t)
    _world.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t))
    print("\n[state_light_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[state_light_test] ALL PASS")
    quit(1 if _failures > 0 else 0)

func _done() -> void:
    _completed[_current] = true

func _check(label: String, ok: bool) -> void:
    _checks += 1
    if not ok:
        _failures += 1
        print("  FAIL: ", label)

func _lamp(pair: int) -> Dictionary:
    return {"state": "lit", "light": {"color": "#FFAA55", "radius": 96, "energy": 1.0,
        "offset_x": 5, "offset_y": -7, "pair_offset_x": pair,
        "flicker_amplitude": 0.05, "flicker_period_ms": 400}}

func _lights(container: Node2D) -> Array:
    return container.get_children().filter(func(n): return n is PointLight2D and not n.is_queued_for_deletion())

func _test_one_light() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(0))
    var lights := _lights(post)
    _check("one light, at its offset", lights.size() == 1 and lights[0].offset == Vector2(5, -7))
    var lamp := _lamp(0)
    lamp["light"].erase("pair_offset_x")
    _world.attach_state_light(post, lamp)
    _check("one light when the engine sends no pair_offset_x", _lights(post).size() == 1)
    post.free()
    _done()

func _test_a_pair_of_lights() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(32))
    var lights := _lights(post)
    _check("two lights", lights.size() == 2)
    if lights.size() == 2:
        _check("one each side of the offset",
            lights[0].offset == Vector2(-27, -7) and lights[1].offset == Vector2(37, -7))
        for light in lights:
            _check("each as wide as a single lamp's", is_equal_approx(light.texture_scale, 96.0 / 128.0))
            _check("each as bright as a single lamp's", is_equal_approx(light.energy, 1.0))
    post.free()
    _done()

func _test_changing_state_replaces_the_pair() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(32))
    _world.attach_state_light(post, _lamp(32))
    _check("lit again: still two lights", _lights(post).size() == 2)
    _world.attach_state_light(post, {"state": "unlit"})
    _check("put out: no light", _lights(post).is_empty())
    post.free()
    _done()
