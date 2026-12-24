extends "res://tests/interior_panel_test.gd"

## Headless harness for turning a phone during play (LLM-1410): the real room
## window and talk panel, wired as main.gd wires them, with a room open and our
## keyboard up, turned sideways -> upright -> sideways through the root's own
## size_changed. Upright has no use for our keyboard, so it is down after. Again
## with the room zoomed in. Upright, the Pay box takes the talk panel's place and
## puts the phone's keyboard away (LLM-1499).
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/upright_phone_turn_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const SIDEWAYS := Vector2i(1688, 780)
const UPRIGHT := Vector2i(780, 1688)
## A height the player chose for the talk panel; turning must not lose it.
const SAVED_HEIGHT := 340.0

var _talk: CanvasLayer = null


func _run_once() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    guard._phone = true
    # Connected before the panels are built, as the guard's own handler is.
    root.size_changed.connect(guard._apply_base)
    root.size = SIDEWAYS
    guard._apply_base()

    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    _talk = load("res://scripts/talk_panel.gd").new()
    root.add_child(_talk)
    # No server here: the failed /pc/me request would hide the sheet.
    _talk.refresh_timer.stop()
    if _talk.http_me.request_completed.is_connected(_talk._on_me_completed):
        _talk.http_me.request_completed.disconnect(_talk._on_me_completed)
    _panel.set_talk_sheet(_talk.talk_sheet)
    _panel.talk_top_changed.connect(_talk.set_room_bottom)
    _talk.sheet_anchor.visible = true
    _talk._show_own_keyboard()
    _talk._persisted_panel_height = SAVED_HEIGHT
    _talk._update_responsive_layout()
    _panel.open(_tavern())
    await _settle()

    await _turn_there_and_back("fit")
    _panel.zoom_steps = 1
    _panel._relayout()
    await _settle()
    await _turn_there_and_back("zoomed")

    print("\n[upright_phone_turn_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


## The Tavern: a wide room, cut at the sides upright.
func _tavern() -> String:
    return "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9"


func _settle() -> void:
    for i in 6:
        await process_frame


func _turn_there_and_back(what: String) -> void:
    # Where all is with our keyboard down; then up, to turn with.
    _talk._hide_own_keyboard()
    await _settle()
    var room: Rect2 = _panel.sheet.get_global_rect()
    var talk: Rect2 = _talk.talk_sheet.get_global_rect()
    _check("%s, sideways: the design is 720 high" % what, roundi(root.get_visible_rect().size.y), 720)

    _talk._show_own_keyboard()
    await _settle()
    _check("%s, sideways: our keyboard is up" % what, _talk.own_keyboard.visible, true)

    root.size = UPRIGHT
    await _settle()
    _check("%s, upright: our keyboard is down" % what, _talk.own_keyboard.visible, false)
    var screen: Vector2 = root.get_visible_rect().size
    var up_room: Rect2 = _panel.sheet.get_global_rect()
    var up_talk: Rect2 = _talk.talk_sheet.get_global_rect()
    _check("%s, upright: the design is 720 wide" % what, roundi(screen.x), 720)
    _check("%s, upright: the room is on the screen" % what, up_room.position.x >= -0.5 and up_room.end.x <= screen.x + 0.5, true)
    _check("%s, upright: the room is under the top bar" % what, up_room.position.y >= _panel.top_bar_height(), true)
    _check("%s, upright: the talk panel does not cover the room" % what, up_room.end.y <= up_talk.position.y + 0.5, true)
    _check("%s, upright: the talk panel begins under the room's space" % what, absf(up_talk.position.y - _panel._talk_top) < 1.0, true)
    _check("%s, upright: the room in the middle of its space" % what,
        absf((up_room.position.y - _panel.top_bar_height()) - (up_talk.position.y - up_room.end.y)) < 2.0, true)
    _check("%s, upright: the talk panel ends at the bottom" % what, absf(up_talk.end.y - screen.y) < 1.0, true)
    if _panel.zoom_steps == 0:
        _check("%s, upright: the room's whole height shows" % what, _panel._view.y, float(_panel.room["size"].y))
    _check("%s, upright: no grip" % what, _talk.resize_grip.visible, false)
    await _pay_box_upright(what, up_room)

    root.size = SIDEWAYS
    await _settle()
    _check("%s, back: the room is where it was" % what, _near(_panel.sheet.get_global_rect(), room), true)
    _check("%s, back: so is the talk panel" % what, _near(_talk.talk_sheet.get_global_rect(), talk), true)
    _check("%s, back: the grip" % what, _talk.resize_grip.visible, true)
    _check("%s, back: the saved height" % what, _talk._persisted_panel_height, SAVED_HEIGHT)


func _pay_box_upright(what: String, room: Rect2) -> void:
    var talk: Rect2 = _talk.talk_sheet.get_global_rect()
    var box: CanvasLayer = _talk.pay_panel
    box.send_hook = func(_route, _body): pass
    # A keyboard over two fifths of the screen while a field has the focus.
    _talk.keyboard_share = func() -> float: return 0.4
    _talk._start_typing()
    await _settle()
    box.open()
    await _settle()
    _check("%s, Pay box: the talk's keyboard is away" % what, _talk.typing, false)
    _check("%s, Pay box: in the talk panel's place" % what, _near(box.sheet.get_global_rect(), talk), true)
    _check("%s, Pay box: clear of the room" % what, box.sheet.get_global_rect().position.y >= room.end.y - 0.5, true)
    _check("%s, Pay box: a count raises no keyboard" % what, box.amount_stepper["field"].focus_mode, Control.FOCUS_NONE)
    # Held for real: a step after the wait, then one after another.
    var steps := [0]
    var held: Button = box._button("+", Callable())
    box.offers_page.add_child(held)
    box._hold_to_count(held, func(): steps[0] += 1)
    held.button_down.emit()
    await create_timer(box.HOLD_WAIT_S + 4.0 * box.HOLD_STEP_S).timeout
    held.button_up.emit()
    _check("%s, Pay box: a held button counts on" % what, steps[0] >= 2, true)
    var counted: int = steps[0]
    await create_timer(3.0 * box.HOLD_STEP_S).timeout
    _check("%s, Pay box: and stops when let go" % what, steps[0], counted)
    held.free()
    box._show_page(box.Page.GIVE)
    box.give_for_field.grab_focus()
    await _settle()
    var tall: float = root.get_visible_rect().size.y
    _check("%s, Pay box: its own field stays over the keyboard" % what, absf(box.sheet.get_global_rect().end.y - tall * 0.6) < 2.0, true)
    box.close()
    await _settle()
    _check("%s, Pay box shut: the talk panel as it was" % what, _near(_talk.talk_sheet.get_global_rect(), talk), true)


func _near(a: Rect2, b: Rect2) -> bool:
    if (a.position - b.position).length() <= 1.0 and (a.size - b.size).length() <= 1.0:
        return true
    printerr("       got %s, want %s" % [a, b])
    return false
