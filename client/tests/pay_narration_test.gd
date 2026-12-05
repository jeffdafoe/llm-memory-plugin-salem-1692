extends SceneTree

## Headless regression for LLM-770 and LLM-1206: the talk panel's line for an
## offer or a sale names the goods as the engine words them (`goods` on the
## frame), never by the item key. Calls the panel's static TalkPanel.goods_phrase,
## which words those lines.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/pay_narration_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_goods_phrase",
]

var _talk: GDScript = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _talk = load("res://scripts/talk_panel.gd")
    for t in TESTS:
        _current = t
        call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[pay_narration_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[pay_narration_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _test_goods_phrase() -> void:
    _check("one good", _talk.goods_phrase({"item": "horn_lantern", "qty": 1, "goods": "a horn lantern"}), "a horn lantern")
    _check("a bundle", _talk.goods_phrase({"item": "", "qty": 0, "goods": "a horn lantern and a tallow candle",
        "lines": [{"item": "horn_lantern", "qty": 1}, {"item": "tallow_candle", "qty": 1}]}), "a horn lantern and a tallow candle")
    _check("no goods named", _talk.goods_phrase({"item": "", "qty": 0}), "an item")
    _completed[_current] = true
