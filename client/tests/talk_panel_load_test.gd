extends SceneTree

## Headless harness for LLM-1568: the game loads with the talk panel shut, also
## when the player loads among people. It still opens by itself when the player
## meets somebody after that, and when a knock is answered.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/talk_panel_load_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const CHECKS := 16

var _talk: CanvasLayer = null
var _failures := 0
var _checks := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _test_loads_shut_among_people()
    _test_loads_alone_then_meets_someone()
    _test_new_character_starts_shut()
    _test_an_answered_knock_opens_it()
    _test_comes_back_after_a_failed_answer()
    # An abort in a test skips its last checks, so the count is part of the test.
    if _checks != CHECKS:
        _failures += 1
        printerr("[FAIL] %d checks ran, want %d" % [_checks, CHECKS])
    print("\n[talk_panel_load_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[talk_panel_load_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


## A panel as the game makes it, before the server's first answer.
func _new_panel() -> void:
    if _talk != null:
        _talk.free()
    _talk = load("res://scripts/talk_panel.gd").new()
    root.add_child(_talk)
    # No server here: the answers come from _answer.
    _talk.refresh_timer.stop()
    if _talk.http_me.request_completed.is_connected(_talk._on_me_completed):
        _talk.http_me.request_completed.disconnect(_talk._on_me_completed)


## The server's answer about the player's character, with this many people near.
func _answer(people: int) -> void:
    var members := []
    for i in people:
        members.append({"name": "Villager %d" % i, "kind": "npc"})
    _talk._apply_pc_state({"exists": true, "character_name": "Tester", "actor_id": "pc-1", "huddle_members": members})


func _test_loads_shut_among_people() -> void:
    _new_panel()
    _answer(2)
    _check("shut after a load among people", _talk.is_open, false)
    _check("its sheet does not show", _talk.sheet_anchor.visible, false)
    _check("the button to open it shows", _talk.talk_launcher.visible, true)
    _answer(2)
    _check("still shut at the next answer", _talk.is_open, false)
    _talk.open()
    _check("the player can open it", _talk.is_open, true)
    _talk.minimize()
    _answer(0)
    _answer(1)
    _check("opens when the player leaves them and meets somebody", _talk.is_open, true)


func _test_loads_alone_then_meets_someone() -> void:
    _new_panel()
    _answer(0)
    _check("shut after a load alone", _talk.is_open, false)
    _answer(1)
    _check("opens on meeting somebody", _talk.is_open, true)
    _talk.close()
    _answer(1)
    _check("stays shut once the player has closed it", _talk.is_open, false)


func _test_new_character_starts_shut() -> void:
    _new_panel()
    _talk._apply_pc_state({"exists": false})
    _check("shut with no character", _talk.is_open, false)
    _answer(1)
    _check("shut when the new character starts among people", _talk.is_open, false)


func _test_an_answered_knock_opens_it() -> void:
    _new_panel()
    _answer(0)
    _talk.force_open_after_refresh()
    _check("a knock alone does not open it", _talk.is_open, false)
    _answer(1)
    _check("an answered knock opens it", _talk.is_open, true)


## A request that fails hides the panel; the talk must not stay lost.
func _test_comes_back_after_a_failed_answer() -> void:
    _new_panel()
    _answer(2)
    _talk.open()
    _check("the player opened it", _talk.is_open, true)
    _talk._on_me_completed(HTTPRequest.RESULT_TIMEOUT, 0, PackedStringArray(), PackedByteArray())
    _check("a failed answer hides it", _talk.is_open, false)
    _answer(2)
    _check("the next good answer brings it back", _talk.is_open, true)
