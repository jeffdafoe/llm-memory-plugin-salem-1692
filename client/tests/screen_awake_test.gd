extends SceneTree

## Keeping the screen on (LLM-1589, screen_awake.gd): when the lock is asked for
## and when it is let go. What the page then does with a late answer, a refusal or
## a browser without the lock is JavaScript (KEEP_AWAKE_JS), which does not run
## headless.
##
## Run headless: godot --headless --path client --script res://tests/screen_awake_test.gd

const ScreenAwake = preload("res://scripts/screen_awake.gd")
const LIMIT := int(ScreenAwake.IDLE_LIMIT_SECONDS * 1000.0)

const TESTS := [
    "_test_held_only_in_the_village",
    "_test_let_go_after_the_limit_and_taken_again_on_input",
    "_test_input_moves_the_limit",
    "_test_let_go_while_hidden_and_taken_again_on_return",
    "_test_a_refused_lock_is_asked_for_again_on_input",
    "_test_input_outside_the_village_or_hidden_asks_nothing",
    "_test_leaving_the_tree_lets_go",
    "_test_without_a_browser_nothing_happens",
]

var _failures := 0
var _current := ""
var _completed := {}
var _asked: Array = []


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(1))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    for method in get_script().get_script_method_list():
        if str(method["name"]).begins_with("_test_"):
            _check(method["name"] in TESTS, "%s is not in TESTS" % method["name"])
    for test: String in TESTS:
        _current = test
        call(test)
        _check(_completed.has(test), "did not run to its end")
    print("ALL PASS" if _failures == 0 else "%d FAILED" % _failures)
    quit(0 if _failures == 0 else 1)


func _check(ok: bool, what: String) -> void:
    if not ok:
        _failures += 1
        printerr("FAIL %s: %s" % [_current, what])


func _expect_asked(want: Array, what: String) -> void:
    _check(_asked == want, "%s: asked %s, want %s" % [what, _asked, want])
    _asked.clear()


func _done() -> void:
    _completed[_current] = true


## Its own timer is stopped: a test says itself what time it is.
func _new_node() -> Node:
    _asked.clear()
    var node := Node.new()
    node.set_script(ScreenAwake)
    node.keep_awake = func(on: bool) -> void: _asked.append(on)
    get_root().add_child(node)
    node.get_child(0).stop()
    return node


func _test_held_only_in_the_village() -> void:
    var node := _new_node()
    node.check(1000)
    _expect_asked([], "on the login screen")
    node.set_in_village(true, 2000)
    _expect_asked([true], "the village is there, with no touch yet")
    node.check(3000)
    _expect_asked([], "nothing changed")
    node.set_in_village(false, 4000)
    _expect_asked([false], "back on the login screen")
    node.free()
    _done()


func _test_let_go_after_the_limit_and_taken_again_on_input() -> void:
    var node := _new_node()
    node.set_in_village(true, 0)
    node.mark_input(5000)
    _asked.clear()
    node.check(5000 + LIMIT - 1)
    _expect_asked([], "just before the limit")
    node.check(5000 + LIMIT)
    _expect_asked([false], "at the limit")
    node.check(5000 + LIMIT * 2)
    _expect_asked([], "long after it")
    node.set_in_village(false, 5000 + LIMIT * 2)
    node.set_in_village(true, 5000 + LIMIT * 2)
    _expect_asked([], "a reconnect with nobody there")
    node.mark_input(5000 + LIMIT * 3)
    _expect_asked([true], "the next input")
    node.free()
    _done()


func _test_input_moves_the_limit() -> void:
    var node := _new_node()
    node.set_in_village(true, 0)
    node.mark_input(LIMIT - 1)
    _asked.clear()
    node.check(LIMIT + 1)
    _expect_asked([], "the limit counts from the last input")
    node.check(LIMIT * 2)
    _expect_asked([false], "and then it is over")
    node.free()
    _done()


func _test_let_go_while_hidden_and_taken_again_on_return() -> void:
    var node := _new_node()
    node.set_in_village(true, 0)
    _asked.clear()
    node.set_hidden(true, 1000)
    _expect_asked([false], "another app is in front")
    # Longer away than the limit: coming back is itself a sign of the player.
    node.set_hidden(false, LIMIT * 4)
    _expect_asked([true], "back on the page")
    node.check(LIMIT * 5)
    _expect_asked([false], "the limit counts from the return")
    node.free()
    _done()


## The browser tells the page of a refusal, not this node, so each input asks.
func _test_a_refused_lock_is_asked_for_again_on_input() -> void:
    var node := _new_node()
    node.set_in_village(true, 0)
    _asked.clear()
    node.mark_input(1000)
    _expect_asked([true], "input while it believes the lock is held")
    node.free()
    _done()


func _test_input_outside_the_village_or_hidden_asks_nothing() -> void:
    var node := _new_node()
    node.mark_input(1000)
    _expect_asked([], "typing the password")
    node.set_in_village(true, 2000)
    node.set_hidden(true, 3000)
    _asked.clear()
    node.mark_input(4000)
    _expect_asked([], "a hidden page")
    node.free()
    _done()


func _test_leaving_the_tree_lets_go() -> void:
    var node := _new_node()
    node.set_in_village(true, 0)
    _asked.clear()
    node.free()
    _expect_asked([false], "the village is gone")
    _done()


## The desktop build, with its own keep_awake: no page to ask, and no error.
func _test_without_a_browser_nothing_happens() -> void:
    var node := Node.new()
    node.set_script(ScreenAwake)
    get_root().add_child(node)
    node.set_in_village(true, 0)
    node.mark_input(1000)
    node.check(1000 + LIMIT)
    _check(node._on_input == null and node._on_visibility == null, "no listeners off the web")
    node.free()
    _done()
