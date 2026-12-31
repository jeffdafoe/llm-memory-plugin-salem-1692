extends SceneTree

## Headless harness for the game menu (LLM-1393, client/scripts/game_menu.gd),
## the top bar's Menu and Pack buttons, and the player's Standing (LLM-893).
##
## Covers: real clicks on the bar arrive with a room open; the menu opens and
## closes, on its button, on a press outside and on Esc; Pack opens with one
## press from an open menu, and Menu from an open pack; rows are a finger high
## on a phone; the admin rows; the name; sound, first in the menu, and its slider
## dragged beside the bar and off the menu; and Standing from /pc/me and from the story_changed
## frame.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/game_menu_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_bar_works_inside_a_room",
    "_test_press_outside_closes",
    "_test_pack_and_menu_change_over",
    "_test_touch",
    "_test_another_window_closes_it",
    "_test_logout_puts_it_away",
    "_test_rows",
    "_test_admin_rows",
    "_test_name",
    "_test_sound",
    "_test_sound_is_first_and_can_be_dragged",
    "_test_a_drag_from_the_slider_leaves_the_map",
    "_test_phone_sizes",
    "_test_as_tall_as_its_contents",
    "_test_standing",
    "_test_standing_reaches_the_menu",
    "_test_editor_leaves_the_menu_alone",
    "_test_the_night_watch_is_for_those_who_are_named",
    "_test_for_your_attention",
]

const STORY := {"standing": 10, "rank": {"id": "stranger", "name": "Stranger", "at": 0},
    "next_rank": {"id": "sojourner", "name": "Sojourner", "at": 50}, "prose": "No one here knows your name."}

var _guard: Node = null
var _layer: CanvasLayer = null
var _bar: Control = null
var _menu: Control = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _guard = root.get_node("OrientationGuard")
    root.size = Vector2i(1280, 720)     # headless, the window opens far smaller
    _check_test_list()
    for t in TESTS:
        _current = t
        _guard._touch_text = false
        _guard._upright = false
        _build_bar()
        await call(t)
        _layer.free()
    _check_all_tests_ran()
    print("\n[game_menu_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[game_menu_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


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


## The bar on the layer main.gd puts it on, for a player with a purse.
func _build_bar() -> void:
    var script: GDScript = load("res://scripts/top_bar.gd")
    _layer = CanvasLayer.new()
    _layer.layer = script.LAYER
    root.add_child(_layer)
    _bar = script.new()
    _layer.add_child(_bar)
    _menu = _bar.menu
    _bar.set_purse(14, [])


## A real left click, through the viewport: input handlers, then the GUI.
func _click(at: Vector2) -> void:
    for down in [true, false]:
        var event := InputEventMouseButton.new()
        event.button_index = MOUSE_BUTTON_LEFT
        event.pressed = down
        event.position = at
        event.global_position = at
        root.push_input(event, true)
        await process_frame


func _centre(control: Control) -> Vector2:
    return control.get_global_rect().get_center()


## The room window's backdrop fills the screen and takes presses. The bar was
## under it, so nothing on it could be pressed inside a building.
func _test_bar_works_inside_a_room() -> void:
    var room := CanvasLayer.new()
    room.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(room)
    room.visible = true
    var packs := [0]
    _bar.inventory_toggle_requested.connect(func(_r): packs[0] += 1)
    await process_frame
    _check("the room's backdrop covers the bar", room.backdrop.get_global_rect().encloses(_bar.get_global_rect()), true)
    await _click(_centre(_bar.pack_button))
    _check("Pack is pressed", packs[0], 1)
    await _click(_centre(_bar.menu_button))
    _check("Menu opens", _menu.visible, true)
    var credits := [0]
    _menu.credits_pressed.connect(func(): credits[0] += 1)
    await process_frame
    await _click(_centre(_menu.credits_row))
    _check("a row in the menu, over the room, is pressed", credits[0], 1)
    _check("and the menu is put away", _menu.visible, false)
    room.free()
    _done()


func _test_press_outside_closes() -> void:
    await process_frame
    await _click(_centre(_bar.menu_button))
    _check("Menu opens it", _menu.visible, true)
    await process_frame
    _check("at the right edge, on the screen",
        [_menu.ui_panel().get_global_rect().end.x, _menu.ui_panel().get_global_rect().size.x], [root.get_visible_rect().size.x - 6.0, 300.0])
    await _click(_centre(_bar.menu_button))
    _check("Menu closes it", _menu.visible, false)

    # What a press on the world would do: main.gd's walk is an _input handler.
    var world: Node = Node.new()
    var script := GDScript.new()
    script.source_code = "extends Node\nvar presses := 0\nfunc _input(e: InputEvent) -> void:\n    if e is InputEventMouseButton and e.pressed:\n        presses += 1\n"
    script.reload()
    world.set_script(script)
    root.add_child(world)
    root.move_child(world, 0)     # input reaches later nodes first
    _menu.toggle()
    await process_frame
    await _click(Vector2(100, 400))
    _check("a press outside closes it", _menu.visible, false)
    _check("and is not also a walk", world.get("presses"), 0)
    await _click(Vector2(100, 400))
    _check("the next press is", world.get("presses"), 1)
    world.free()

    _menu.toggle()
    var esc := InputEventKey.new()
    esc.keycode = KEY_ESCAPE
    esc.pressed = true
    root.push_input(esc, true)
    _check("Esc closes it", _menu.visible, false)
    _done()


func _test_pack_and_menu_change_over() -> void:
    var pack: Control = load("res://scripts/inventory_panel.gd").new()
    var pack_layer := CanvasLayer.new()
    pack_layer.layer = 4
    pack_layer.add_child(pack)
    root.add_child(pack_layer)
    _bar.inventory_toggle_requested.connect(func(rect: Rect2):
        if pack.visible:
            pack.close()
        else:
            pack.show_at(rect))
    await process_frame
    await _click(_centre(_bar.menu_button))
    await _click(_centre(_bar.pack_button))
    _check("Pack with the menu open: one press", [_menu.visible, pack.visible], [false, true])
    await process_frame
    await _click(_centre(_bar.menu_button))
    _check("Menu with the pack open: one press", [_menu.visible, pack.visible], [true, false])
    pack_layer.free()
    _done()


## A finger, as the browser sends it: touch events, from which Godot makes the
## mouse press and release that the GUI and main.gd's walk read.
func _tap(at: Vector2) -> void:
    for down in [true, false]:
        var touch := InputEventScreenTouch.new()
        touch.pressed = down
        touch.position = at
        Input.parse_input_event(touch)
        Input.flush_buffered_events()
        await process_frame


## The whole tap: nothing of one that closes the menu may start a walk, which
## main.gd arms on the press and sends on the release.
func _test_touch() -> void:
    var world: Node = Node.new()
    var script := GDScript.new()
    script.source_code = "extends Node\nvar armed := false\nvar walks := 0\nfunc _input(e: InputEvent) -> void:\n    if e is InputEventMouseButton:\n        if e.pressed:\n            armed = true\n        elif armed:\n            armed = false\n            walks += 1\n"
    script.reload()
    world.set_script(script)
    root.add_child(world)
    root.move_child(world, 0)
    await process_frame
    await _tap(Vector2(100, 400))
    _check("a tap on the village walks", world.get("walks"), 1)
    await _tap(_centre(_bar.menu_button))
    _check("a tap on Menu opens it", _menu.visible, true)
    await _tap(_centre(_bar.menu_button))
    _check("and closes it", _menu.visible, false)
    _menu.toggle()
    world.set("walks", 0)
    await _tap(Vector2(100, 400))
    _check("a tap outside closes it and does not walk", [_menu.visible, world.get("walks")], [false, 0])
    world.free()
    _done()


## main.gd's own path: the Pay box can open by itself over the open menu, which
## would then take the first press on it. A room's window leaves the menu be.
func _test_another_window_closes_it() -> void:
    var main: Node2D = load("res://scripts/main.gd").new()
    main.camera = load("res://scripts/camera.gd").new()
    main.top_bar = _bar
    _menu.toggle()
    main._set_modal_blocker("interior", true)
    _check("a room opens: the menu stays", _menu.visible, true)
    main._set_modal_blocker("talk_pay", true)
    _check("the Pay box opens: the menu goes", _menu.visible, false)
    main.camera.free()
    main.free()
    _done()


func _test_logout_puts_it_away() -> void:
    _menu.toggle()
    _bar.visible = false
    _check("the bar goes, the menu too", _menu.visible, false)
    _done()


func _test_rows() -> void:
    var heard: Array = []
    _menu.clothes_pressed.connect(func(): heard.append("clothes"))
    _menu.logout_pressed.connect(func(): heard.append("logout"))
    _check("no character yet: no clothes", _menu.clothes_row.visible, false)
    _menu.set_clothes_visible(true)
    _check("a character: clothes", _menu.clothes_row.visible, true)
    for row in [_menu.clothes_row, _menu.logout_row]:
        _menu.toggle()
        row.pressed.emit()
        _check("a row puts the menu away", _menu.visible, false)
    _check("each row asks for its own", heard, ["clothes", "logout"])
    _done()


func _test_admin_rows() -> void:
    _check("a player has neither", [_menu.edit_row.visible, _menu.settings_row.visible], [false, false])
    _menu.set_admin(true)
    _check("the editor is for an operator too, the settings are not", [_menu.edit_row.visible, _menu.settings_row.visible], [true, false])
    _menu.set_settings_visible(true)
    _check("an admin of the village has both", [_menu.edit_row.visible, _menu.settings_row.visible], [true, true])
    var edits: Array = []
    _menu.edit_toggled.connect(func(on: bool): edits.append(on))
    _menu.edit_row.pressed.emit()
    _check("while editing the row says how to stop", _menu._edit_text.text, "Stop editing")
    _menu.edit_row.pressed.emit()
    _check("and back", _menu._edit_text.text, "Edit the village")
    _check("on, then off", edits, [true, false])
    _menu.edit_row.pressed.emit()
    _menu.set_admin(false)
    _menu.set_admin(true)
    _check("logged out while editing: not editing after", _menu._edit_text.text, "Edit the village")
    _guard._touch_text = true
    _menu.set_admin(true)
    _check("no editor on a touch screen", [_menu.edit_row.visible, _menu.settings_row.visible], [false, true])
    _done()


func _test_name() -> void:
    _menu.set_username("jeff")
    _check("no character: the login", _menu.name_label.text, "jeff")
    _menu.set_character_name("Jefferey")
    _check("the character", _menu.name_label.text, "Jefferey")
    _menu.set_character_name("")
    _check("the character gone: the login", _menu.name_label.text, "jeff")
    _done()


func _test_sound() -> void:
    var sound: Node = root.get_node("Sound")
    var was := [sound.volume, sound.muted]
    sound.set_volume(0.5)
    sound.set_muted(false)
    _menu.toggle()
    _check("opens on what is set", [_menu.sound_slider.value, _menu.mute_button.text], [0.5, "Mute"])
    _menu.mute_button.pressed.emit()
    _check("Mute mutes, and offers Unmute", [sound.muted, _menu.mute_button.text], [true, "Unmute"])
    _check("and keeps the menu open", _menu.visible, true)
    _menu.sound_slider.value = 0.8
    _check("the slider sets the volume and unmutes", [is_equal_approx(sound.volume, 0.8), sound.muted], [true, false])
    sound.set_volume(was[0])
    sound.set_muted(was[1])
    _done()


## Press at the first place, move through the others, and let go at the last: a
## finger as the browser sends it, or a mouse.
func _drag(touch: bool, places: Array) -> void:
    for i in places.size() + 1:
        var at: Vector2 = places[mini(i, places.size() - 1)]
        var ends: bool = i == 0 or i == places.size()
        var event: InputEvent
        if touch:
            event = InputEventScreenTouch.new() if ends else InputEventScreenDrag.new()
        else:
            event = InputEventMouseButton.new() if ends else InputEventMouseMotion.new()
            event.global_position = at
            if ends:
                event.button_index = MOUSE_BUTTON_LEFT
            else:
                event.button_mask = MOUSE_BUTTON_MASK_LEFT
        if ends:
            event.pressed = i == 0
        event.position = at
        if touch:
            Input.parse_input_event(event)
            Input.flush_buffered_events()
        else:
            root.push_input(event, true)
        await process_frame


## LLM-1643: sound is the first row, for a player with no character too. That puts
## the slider right under the bar and its Menu button: a drag that strays onto
## them must neither close the menu nor press anything.
func _test_sound_is_first_and_can_be_dragged() -> void:
    var sound: Node = root.get_node("Sound")
    var was := [sound.volume, sound.muted]
    # The three layouts; a tablet and a phone held sideways share "touch".
    for layout in ["mouse", "touch", "touch upright"]:
        var touch: bool = layout != "mouse"
        _guard._touch_text = touch
        _guard._upright = layout == "touch upright"
        _layer.free()
        _build_bar()
        var packs := [0]
        _bar.inventory_toggle_requested.connect(func(_r): packs[0] += 1)
        _menu.toggle()
        for i in 3:
            await process_frame
        var panel: Rect2 = _menu.ui_panel().get_global_rect()
        var row: Rect2 = _menu.sound_row.get_global_rect()
        _check("%s: sound is at the top of the panel" % layout, [_menu.sound_row.is_visible_in_tree(), row.position.y - panel.position.y], [true, 1.0])
        _check("%s: over the name, under the bar" % layout,
            [row.end.y <= _menu.name_label.get_global_rect().position.y, row.position.y > _bar.get_global_rect().end.y], [true, true])
        var box: StyleBoxFlat = _menu.sound_row.get_theme_stylebox("panel")
        _check("%s: its line is under it" % layout, [box.border_width_top, box.border_width_bottom], [0, 1])
        var slider: Rect2 = _menu.sound_slider.get_global_rect()
        var left := Vector2(slider.position.x + 1.0, slider.get_center().y)
        sound.set_volume(0.5)
        await _drag(touch, [slider.get_center(), Vector2(slider.end.x - 2.0, left.y), left])
        _check("%s: dragged to the left end" % layout, [sound.volume, _menu.visible], [0.0, true])
        for button in ["pack_button", "menu_button"]:
            await _drag(touch, [left, slider.get_center(), Vector2(slider.end.x + 40.0, left.y), _centre(_bar.get(button))])
            _check("%s: let go on %s: still open, nothing pressed" % [layout, button], [_menu.visible, packs[0]], [true, 0])
            # The slider has let go too: a move after it changes nothing.
            var there: float = sound.volume
            _check("%s: the drag went up" % layout, there > 0.0, true)
            var move := InputEventMouseMotion.new()
            move.position = left
            move.global_position = left
            root.push_input(move, true)
            _check("%s: the drag has ended" % layout, sound.volume, there)
        _menu.close()
    sound.set_volume(was[0])
    sound.set_muted(was[1])
    _done()


## LLM-1644: a finger that slid from the slider past the menu's edge took the
## village along.
func _test_a_drag_from_the_slider_leaves_the_map() -> void:
    var sound: Node = root.get_node("Sound")
    var was := [sound.volume, sound.muted]
    for touch in [false, true]:
        _guard._touch_text = touch
        _layer.free()
        _build_bar()
        var camera: Camera2D = load("res://scripts/camera.gd").new()
        root.add_child(camera)
        camera.map_bounds = Rect2(-5000, -5000, 10000, 10000)
        camera.position = Vector2.ZERO
        camera.register_ui_panel(_menu.ui_panel())
        _menu.toggle()
        for i in 3:
            await process_frame
        sound.set_volume(0.5)
        var from: Vector2 = _centre(_menu.sound_slider)
        await _drag(touch, [from, Vector2(700, from.y), Vector2(500, from.y)])
        _check("touch %s: the slider went to zero" % touch, sound.volume, 0.0)
        _check("touch %s: the map stood still" % touch, camera.position, Vector2.ZERO)
        await _drag(touch, [Vector2(500, 400), Vector2(400, 400)])
        _check("touch %s: a drag on the map pans" % touch, camera.position.x >= 100.0, true)
        camera.free()
    sound.set_volume(was[0])
    sound.set_muted(was[1])
    _done()


## Built again as on a phone: text sizes are read once, in _ready.
func _test_phone_sizes() -> void:
    _guard._touch_text = true
    _guard._upright = true
    _layer.free()
    _build_bar()
    _menu.set_clothes_visible(true)
    _menu.set_night_watch_visible(true)
    _menu.set_attention(true, 3)
    _menu.set_character_name("Goodwife Temperance Whitcombe of the Marsh")
    _menu.set_story(STORY)
    _menu.toggle()
    for i in 3:
        await process_frame
    for row in [_menu.attention_row, _menu.clothes_row, _menu.night_watch_row, _menu.sound_row, _menu.credits_row, _menu.logout_row]:
        _check("a row is a finger high", row.size.y, 88.0)
    var panel: Control = _menu.ui_panel()
    _check("under the bar", panel.get_global_rect().position.y, _guard.top_bar_height() + 6.0)
    _check("long names wrap, the panel is no wider", panel.size.x, 460.0)
    var tall := panel.size.y
    # The shortest phone, 360x640 CSS px, is 1280 design px high upright.
    _check("fits a short phone", panel.get_global_rect().end.y <= 1000.0, true)
    # Turned sideways it is lower: every row and the bar.
    _guard._upright = false
    root.size_changed.emit()
    for i in 3:
        await process_frame
    _check("turned: still open", _menu.visible, true)
    _check("turned: under the lower bar", panel.get_global_rect().position.y, 66.0)
    _check("turned: fits the 720 design height", panel.get_global_rect().end.y <= 720.0, true)
    _check("turned: lower rows, and the panel shrank", panel.size.y < tall, true)
    _done()


## As in the game: everything arrives while the menu is shut, and only then is
## it opened. The wrapped lines take their real height a frame or two after they
## show, and the panel must follow them down.
func _test_as_tall_as_its_contents() -> void:
    _menu.set_username("jeff")
    _menu.set_village_date("1692-12-24", "winter")
    _menu.set_village_hour(10)
    for i in 3:
        await process_frame
    _menu.set_character_name("Jefferey")
    _menu.set_clothes_visible(true)
    _menu.set_story(STORY)
    for i in 3:
        await process_frame
    for opened in ["first", "second"]:
        await _click(_centre(_bar.menu_button))
        for i in 5:
            await process_frame
        var panel: Control = _menu.ui_panel()
        _check("%s opening: no empty space under Logout" % opened,
            [panel.size.y, panel.get_global_rect().end.y - _menu.logout_row.get_global_rect().end.y],
            [panel.get_combined_minimum_size().y, 1.0])
        _menu.close()
    _done()


func _test_standing() -> void:
    _check("no story: no Standing", _menu.standing_box.visible, false)
    _menu.set_story(STORY)
    _check("rank, next and the village's line", [_menu.standing_box.visible, _menu.rank_label.text,
        _menu.next_rank_label.text, _menu.prose_label.text],
        [true, "Stranger", "next: Sojourner", "No one here knows your name."])
    _check("10 of the way to 50", is_equal_approx(_menu.standing_bar.value, 0.2), true)
    # JSON numbers are floats, and a bar runs from the rank held, not from 0.
    _menu.set_story({"standing": 100.0, "rank": {"name": "Sojourner", "at": 50.0},
        "next_rank": {"name": "Inhabitant", "at": 150.0}, "prose": ""})
    _check("half way from 50 to 150", is_equal_approx(_menu.standing_bar.value, 0.5), true)
    _check("no line: none shown", _menu.prose_label.visible, false)
    _menu.set_story({"standing": 1800, "rank": {"name": "Selectman", "at": 1700}, "next_rank": null, "prose": "x"})
    _check("the top rank: full, and no next", [_menu.standing_bar.value, _menu.next_rank_label.text], [1.0, ""])
    _menu.set_story({})
    _check("the character gone: hidden", _menu.standing_box.visible, false)
    _done()


## Both ways in: the /pc/me poll through the talk panel, and the live frame.
func _test_standing_reaches_the_menu() -> void:
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    root.add_child(talk)
    talk.refresh_timer.stop()
    talk.http_me.cancel_request()
    talk.story_changed.connect(_menu.set_story)
    talk._apply_pc_state({"exists": true, "actor_id": "pc", "story": STORY})
    _check("/pc/me", _menu.rank_label.text, "Stranger")
    talk._apply_pc_state({"exists": true, "actor_id": "pc"})
    _check("/pc/me with no story hides it", _menu.standing_box.visible, false)
    talk._apply_pc_state({"exists": true, "actor_id": "pc", "story": STORY})
    talk._apply_pc_state({"exists": false})
    _check("no character hides it", _menu.standing_box.visible, false)
    talk.free()

    var events: Node = load("res://scripts/event_client.gd").new()
    events.story_changed.connect(_menu.set_story)
    events._handle_message(JSON.stringify({"type": "story_changed", "data": {"standing": 60,
        "rank": {"id": "sojourner", "name": "Sojourner", "at": 50},
        "next_rank": {"id": "inhabitant", "name": "Inhabitant", "at": 150}, "prose": "", "mission": null, "unseen": []}}))
    _check("the live frame", [_menu.standing_box.visible, _menu.rank_label.text], [true, "Sojourner"])
    events.free()
    _done()


## The editor reads the mouse before the GUI: a press on the menu over the map
## must not place or pick something under it.
func _test_editor_leaves_the_menu_alone() -> void:
    var editor: CanvasLayer = load("res://scripts/editor.gd").new()
    editor.camera = load("res://scripts/camera.gd").new()
    editor.camera.register_ui_panel(_menu.ui_panel())
    _menu.set_admin(true)
    _menu.toggle()
    for i in 2:
        await process_frame
    var at := _centre(_menu.edit_row)
    _check("the open menu is not the map", editor._is_over_ui(at), true)
    _menu.close()
    _check("closed, it is", editor._is_over_ui(at), false)
    editor.camera.free()
    editor.free()
    _done()


## LLM-1622: no line in the menu unless the engine says so, and none on a phone.
func _test_the_night_watch_is_for_those_who_are_named() -> void:
    var opened := [0]
    _menu.night_watch_pressed.connect(func() -> void: opened[0] += 1)
    _menu.toggle()
    await process_frame
    _check("not there by itself", _menu.night_watch_row.is_visible_in_tree(), false)
    var main: GDScript = load("res://scripts/main.gd")
    _check("the engine does not say it", main.may_play_night_watch({"exists": true, "can_edit": true}), false)
    _check("the engine names another game", main.may_play_night_watch({"test_games": ["another"]}), false)
    _check("the engine says yes", main.may_play_night_watch({"test_games": ["another", "night-watch"]}), true)
    _guard._phone = true
    _check("but not on a phone", main.may_play_night_watch({"test_games": ["another", "night-watch"]}), false)
    _guard._phone = false
    # What main.gd does with the answer at a login: a named player, then another one.
    var game: Node = main.new()
    game.top_bar = _bar
    game._camera_to_pc = false
    var there := []
    for answer in ['{"exists": true, "sprite_id": "s", "test_games": ["night-watch"]}', '{"exists": true, "sprite_id": "s"}', '{"exists": true, "sprite_id": "s", "test_games": ["night-watch"]}']:
        game._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), answer.to_utf8_buffer())
        there.append(_menu.night_watch_row.visible)
    _check("the line follows the answer", there, [true, false, true])
    game.free()
    for i in 3:
        await process_frame
    await _click(_centre(_menu.night_watch_row))
    _check("pressed: the menu closes and says so", [_menu.visible, opened[0]], [false, 1])
    _done()


## LLM-1642: its place in the menu, and the number at the right end of the row.
func _test_for_your_attention() -> void:
    _check("no list: no row", _menu.attention_row.visible, false)
    _menu.set_attention(true, 0)
    _check("nothing waits: the row, no number", [_menu.attention_row.visible, _menu.attention_count.text], [true, ""])
    _menu.set_attention(true, 12)
    _menu.set_clothes_visible(true)
    _menu.set_story({"mission": {"title": "A Fire of Your Own"}})
    _menu.toggle()
    for i in 3:
        await process_frame
    var tops: Array = [_menu.sound_row, _menu.name_label, _menu.story_row, _menu.attention_row, _menu.clothes_row].map(
        func(c: Control) -> float: return c.get_global_rect().position.y)
    var sorted := tops.duplicate()
    sorted.sort()
    _check("under the story's step, over the clothes", tops, sorted)
    var number: Rect2 = _menu.attention_count.get_global_rect()
    _check("the number is at the right end", [_menu.attention_count.text, _menu.attention_row.get_global_rect().end.x - number.end.x], ["12", 12.0])
    var heard := [0]
    _menu.attention_pressed.connect(func(): heard[0] += 1)
    await _click(_centre(_menu.attention_row))
    _check("it asks for the list, and the menu is out of its way", [heard[0], _menu.visible], [1, false])
    _done()
