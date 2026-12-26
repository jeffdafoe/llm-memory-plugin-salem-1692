extends Node
## Keeps a tablet's or phone's screen on while somebody plays (LLM-1589). Salem
## is often sat with and read, and the device would go dark in mid-conversation.
##
## The browser's Screen Wake Lock is held while the player is in the village, and
## let go IDLE_LIMIT_SECONDS after the last touch, click, key or typing, so that a
## tablet put down still goes to sleep.
##
## This node decides when; KEEP_AWAKE_JS does the asking, because the browser
## answers later and the player may be gone by then. Off the web it does nothing.

## With no input for this long, the device may sleep as it normally does.
const IDLE_LIMIT_SECONDS := 600.0
const CHECK_SECONDS := 5.0

## What counts as input, listened for in the page and not in _input(): text from
## the device's own keyboard never becomes an InputEvent (Godot sets the field's
## whole text), and panels mark events as handled before other nodes see them.
## A mouse that only moves is left out: a computer counts that itself.
const INPUT_EVENTS := ["pointerdown", "pointerup", "keydown", "input"]

## window.__salemKeepAwake(on), safe to call again with the same answer. One
## request is open at a time and one lock held at most.
##
## - An answer that comes when the lock is no longer wanted is given straight back.
## - The browser drops the lock by itself when the page is hidden, and may at any
##   time; `released` tells. A request open at that moment is refused, so one more
##   is made if the lock was asked for again meanwhile (`again`).
## - A refusal (a battery saver, say) is swallowed; the next input asks again.
## - Made once a page: a second copy could not let go of the first one's lock.
const KEEP_AWAKE_JS := """
(function () {
    if (window.__salemKeepAwake) return;
    var wanted = false, asking = false, again = false, lock = null;
    function settle() {
        if (!wanted) {
            if (lock) lock.release().catch(function () {});
            lock = null;
            return;
        }
        if (!navigator.wakeLock || (lock && !lock.released)) return;
        if (asking) { again = true; return; }
        asking = true;
        again = false;
        navigator.wakeLock.request('screen').then(function (given) {
            asking = false;
            lock = given;
            settle();
        }, function () {
            asking = false;
            if (again) settle();
        });
    }
    window.__salemKeepAwake = function (on) { wanted = on; settle(); };
})();
"""

## Asks the browser for the lock (true) or gives it back (false); a test puts its
## own here.
var keep_awake: Callable = _keep_awake

var _in_village := false
var _hidden := false
var _on := false
## In Time.get_ticks_msec(), which starts at 0 when the game is opened. That
## counts as input too: a player who is logged in already need not touch anything.
var _last_input_ms := 0
## Kept, or the browser's callbacks die.
var _on_input: JavaScriptObject = null
var _on_visibility: JavaScriptObject = null


func _ready() -> void:
    var timer := Timer.new()
    timer.wait_time = CHECK_SECONDS
    timer.autostart = true
    timer.timeout.connect(func() -> void: check(Time.get_ticks_msec()))
    add_child(timer)
    _watch_the_page()


func _watch_the_page() -> void:
    if not OS.has_feature("web"):
        return
    JavaScriptBridge.eval(KEEP_AWAKE_JS, true)
    var document := JavaScriptBridge.get_interface("document")
    if document == null:
        return
    _on_input = JavaScriptBridge.create_callback(
        func(_event: Array) -> void: mark_input(Time.get_ticks_msec()))
    # true: heard on the way down to the element, before Godot's own listeners
    # there can stop the event.
    for kind: String in INPUT_EVENTS:
        document.addEventListener(kind, _on_input, true)
    _on_visibility = JavaScriptBridge.create_callback(
        func(_event: Array) -> void: set_hidden(bool(document.hidden), Time.get_ticks_msec()))
    document.addEventListener("visibilitychange", _on_visibility)
    _hidden = bool(document.hidden)


## The page outlives the village: take the listeners off it and let the lock go.
func _exit_tree() -> void:
    set_in_village(false, Time.get_ticks_msec())
    if _on_input == null:
        return
    var document := JavaScriptBridge.get_interface("document")
    if document != null:
        for kind: String in INPUT_EVENTS:
            document.removeEventListener(kind, _on_input, true)
        document.removeEventListener("visibilitychange", _on_visibility)
    _on_input = null
    _on_visibility = null


func set_in_village(in_village: bool, now_ms: int) -> void:
    _in_village = in_village
    check(now_ms)


func set_hidden(hidden: bool, now_ms: int) -> void:
    _hidden = hidden
    if hidden:
        check(now_ms)
    else:
        mark_input(now_ms)  # somebody came back to the page


func mark_input(now_ms: int) -> void:
    _last_input_ms = now_ms
    if _on:
        keep_awake.call(true)  # again: the browser may have refused it, or dropped it
    else:
        check(now_ms)


## Asks only when the answer changes, so the timer costs nothing.
func check(now_ms: int) -> void:
    var on := _in_village and not _hidden and now_ms - _last_input_ms < IDLE_LIMIT_SECONDS * 1000.0
    if on == _on:
        return
    _on = on
    keep_awake.call(on)


func _keep_awake(on: bool) -> void:
    if OS.has_feature("web"):
        JavaScriptBridge.eval("window.__salemKeepAwake(%s);" % on, true)
