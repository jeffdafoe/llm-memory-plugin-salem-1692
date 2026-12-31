extends SceneTree

## Headless harness for what the editor leaves to the windows over the map
## (client/scripts/editor.gd). It reads the mouse and the keys in _input, before the GUI:
## a press on the pack, on the talk panel or on any other control must not select, place
## or paint what is behind it (LLM-1676), and the Delete key belongs to a field only while
## something is written in it (LLM-1678).
##
## Every press and key goes through the viewport as in the game: hover, _input, then the GUI.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/editor_press_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const EDITOR := "extends \"res://scripts/editor.gd\"\nvar presses := []\nfunc _on_left_press(at: Vector2) -> void:\n\tpresses.append(at)\n"
const GROUND := Vector2(640, 500)
const ITEMS := [
    {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "actions": []},
    {"item_kind": "ale", "display_label": "Ale", "quantity": 1, "actions": []},
]

const TESTS := [
    "_test_the_ground_is_the_editors",
    "_test_the_pack",
    "_test_the_talk_panel",
    "_test_a_control_nobody_registered",
    "_test_the_delete_key",
]

var _main: Node = null
var _world: Node2D = null
var _camera: Camera2D = null
var _editor: CanvasLayer = null
var _layer: CanvasLayer = null
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    root.size = Vector2i(1280, 720)
    root.get_node("Auth").api_base = "http://127.0.0.1:9"     # nobody answers there
    for t in TESTS:
        _start()
        await process_frame
        await call(t)
        _main.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.get(t, false), true)
    print("\n[editor_press_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[editor_press_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


## The parts of main.tscn that the editor needs, in the order of the game: the windows come
## after the editor, so they hear of a press first.
func _start() -> void:
    _main = Node.new()
    _main.name = "Main"
    _world = load("res://tests/fixtures/quiet_world.gd").new()
    _camera = load("res://scripts/camera.gd").new()
    var script := GDScript.new()
    script.source_code = EDITOR
    script.reload()
    _editor = script.new()
    _layer = CanvasLayer.new()
    _layer.layer = 4
    for part in [[_world, "World"], [_camera, "Camera"], [_editor, "Editor"], [_layer, "Windows"]]:
        part[0].name = part[1]
        _main.add_child(part[0])
    root.add_child(_main)
    _editor.active = true
    _camera.editor_active = true


func _click(at: Vector2, which := MOUSE_BUTTON_LEFT) -> void:
    for down in [true, false]:
        var event := InputEventMouseButton.new()
        event.button_index = which
        event.pressed = down
        event.position = at
        event.global_position = at
        root.push_input(event, true)
        await process_frame


## The presses that the editor took for the map, of one on `at`.
func _taken(at: Vector2) -> int:
    _editor.presses = []
    await _click(at)
    return _editor.presses.size()


func _centre(control: Control) -> Vector2:
    return control.get_global_rect().get_center()


func _test_the_ground_is_the_editors() -> void:
    for mode in _editor.Mode.values():
        _editor.set_mode(mode)
        _check("mode %d: open ground" % mode, await _taken(GROUND), 1)
    _completed["_test_the_ground_is_the_editors"] = true


func _test_the_pack() -> void:
    var pack: Control = load("res://scripts/inventory_panel.gd").new()
    _layer.add_child(pack)
    # As main.gd does it.
    _camera.register_ui_panel(pack.ui_panel())
    _camera.register_ui_panel(pack.card_layer())
    pack.set_inventory(ITEMS)
    for mode in _editor.Mode.values():
        _editor.set_mode(mode)
        pack.show_at(Rect2(1000, 0, 32, 32))
        for i in 2:
            await process_frame
        _check("mode %d: a press on a good in the pack is not the map's" % mode, await _taken(_centre(pack._tile_node(0))), 0)
        _check("mode %d: the good's card opens" % mode, pack.card_layer().visible, true)
        await process_frame
        _check("mode %d: nor is one on the card" % mode, await _taken(_centre(pack._card_place.get_child(-1))), 0)
        pack.close()
    pack.show_at(Rect2(1000, 0, 32, 32))
    for i in 2:
        await process_frame
    _editor.set_mode(_editor.Mode.PLACE)
    await _click(_centre(pack._head), MOUSE_BUTTON_RIGHT)
    _check("a right press on the pack does not put down what is to be placed", _editor.current_mode, _editor.Mode.PLACE)
    pack.close()
    _check("the pack is closed: the map again", await _taken(GROUND), 1)
    _completed["_test_the_pack"] = true


func _test_the_talk_panel() -> void:
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    _main.add_child(talk)
    # The refused request for the player would hide the panel, sooner or later.
    talk.http_me.cancel_request()
    talk.refresh_timer.stop()
    for part in [talk.get_input_eating_control(), talk.get_launcher_control()]:
        _camera.register_ui_panel(part)
        # Whatever holds it is shown, so that this part is on the screen.
        var up: Node = part
        while up is CanvasItem:
            up.visible = true
            up = up.get_parent()
        talk.visible = true
        for i in 2:
            await process_frame
        _check("%s is on the screen" % part.name, part.is_visible_in_tree() and part.get_global_rect().has_area(), true)
        _check("a press on %s is not the map's" % part.name, await _taken(_centre(part)), 0)
    _completed["_test_the_talk_panel"] = true


func _test_a_control_nobody_registered() -> void:
    var button := Button.new()
    _layer.add_child(button)
    button.position = GROUND - Vector2(50, 50)
    button.size = Vector2(100, 100)
    var pressed := [0]
    button.pressed.connect(func(): pressed[0] += 1)
    await process_frame
    _check("the camera does not know the button", _camera._is_over_ui(GROUND), false)
    _check("a press on it is not the map's", await _taken(GROUND), 0)
    _check("the button gets it", pressed[0], 1)
    button.visible = false
    await process_frame
    _check("hidden, it is the map again", await _taken(GROUND), 1)
    _completed["_test_a_control_nobody_registered"] = true


func _press_delete() -> void:
    for down in [true, false]:
        var event := InputEventKey.new()
        event.keycode = KEY_DELETE
        event.physical_keycode = KEY_DELETE
        event.pressed = down
        root.push_input(event, true)
        await process_frame


func _test_the_delete_key() -> void:
    var well := Node2D.new()
    well.set_meta("object_id", "w1")
    well.set_meta("display_name", "Village Well")
    _world.add_child(well)
    _world.placed_objects["w1"] = well
    _editor.selected_object = well
    var button := Button.new()
    var line := LineEdit.new()
    var text := TextEdit.new()
    var number := SpinBox.new()
    for control in [button, line, text, number]:
        _layer.add_child(control)
    for part in [["nothing", null, true], ["a button", button, true], ["a field of one line", line, false],
            ["a field of more lines", text, false], ["a number", number.get_line_edit(), false]]:
        root.gui_release_focus()
        if part[1] != null:
            part[1].grab_focus()
        _check("%s has the focus" % part[0], root.gui_get_focus_owner(), part[1])
        await _press_delete()
        _check("%s has the focus: does Delete ask?" % part[0], _editor._confirm.is_open(), part[2])
        _editor._confirm.close()
        _check("%s: the well is still selected" % part[0], _editor.selected_object, well)
    line.text = "Well"
    line.grab_focus()
    line.edit()
    line.caret_column = 0
    await _press_delete()
    _check("in a field it takes the letter", line.text, "ell")
    _completed["_test_the_delete_key"] = true
