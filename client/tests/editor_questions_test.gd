extends SceneTree

## Headless harness for what the editor asks before it does it (LLM-1664): the question
## before an object, an NPC or a fence run is deleted (client/scripts/editor.gd), and the
## window for one refresh row (editor_panel.gd). The box itself is in brown_window_test.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/editor_questions_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const WORLD := "extends \"res://tests/fixtures/quiet_world.gd\"\nvar deleted: Array = []\nfunc _delete_object(id: String) -> void:\n\tdeleted.append(id)\n"

const TESTS := [
    "_test_an_object",
    "_test_it_went_meanwhile",
    "_test_an_npc",
    "_test_a_fence_run",
    "_test_the_map_waits",
    "_test_a_refresh_row",
]

var _main: Node = null
var _world: Node2D = null
var _editor: CanvasLayer = null
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    root.get_node("Auth").api_base = "http://127.0.0.1:9"     # nobody answers there
    for t in TESTS:
        _start()
        await call(t)
        _main.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.get(t, false), true)
    print("\n[editor_questions_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[editor_questions_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _start() -> void:
    _main = Node.new()
    _main.name = "Main"
    var script := GDScript.new()
    script.source_code = WORLD
    script.reload()
    _world = script.new()
    _world.name = "World"
    _main.add_child(_world)
    var camera := Camera2D.new()
    camera.name = "Camera"
    _main.add_child(camera)
    root.add_child(_main)
    _editor = load("res://scripts/editor.gd").new()
    _main.add_child(_editor)


func _object(id: String, name: String, tags := []) -> Node2D:
    var node := Node2D.new()
    node.set_meta("object_id", id)
    node.set_meta("display_name", name)
    node.set_meta("tags", tags)
    _world.add_child(node)
    _world.placed_objects[id] = node
    return node


func _press(words: String) -> void:
    for button in _editor._confirm.sheet.find_children("*", "Button", true, false):
        if button.text == words:
            button.pressed.emit()
            return
    _check("there is a button \"%s\"" % words, false, true)


func _test_an_object() -> void:
    var well := _object("w1", "Village Well")
    _editor.selected_object = well
    _editor.delete_selection()
    _check("it only asks", [_editor._confirm.is_open(), _world.deleted], [true, []])
    _check("the question", _editor._confirm._label.text, "Delete \"Village Well\"? This cannot be undone.")
    _press("Keep it")
    _check("kept, and still selected", [_editor._confirm.is_open(), _world.deleted, _editor.selected_object == well], [false, [], true])
    _editor.delete_selection()
    _press("Delete it")
    _check("deleted, and selected no more", [_editor._confirm.is_open(), _world.deleted, _editor.selected_object, _world.placed_objects.has("w1")],
        [false, ["w1"], null, false])
    _editor.selected_object = _object("w2", "")
    _editor.delete_selection()
    _check("one without a name", _editor._confirm._label.text, "Delete this object? This cannot be undone.")
    _completed["_test_an_object"] = true


## Another admin deletes it while the question is open.
func _test_it_went_meanwhile() -> void:
    var well := _object("w1", "Village Well")
    _editor.selected_object = well
    _editor.delete_selection()
    # As event_client.gd does it: the node is there until the end of the frame.
    _world.placed_objects.erase("w1")
    well.queue_free()
    _press("Delete it")
    _check("nothing more is deleted in that frame", [_editor._confirm.is_open(), _world.deleted], [false, []])
    well = _object("w2", "Village Well")
    _editor.selected_object = well
    _editor.delete_selection()
    well.free()
    _press("Delete it")
    _check("nor later", [_editor._confirm.is_open(), _world.deleted], [false, []])
    _completed["_test_it_went_meanwhile"] = true


func _requests() -> Array:
    return _editor.get_children().filter(func(child): return child is HTTPRequest)


func _test_an_npc() -> void:
    var goodman := Node2D.new()
    goodman.set_meta("npc_id", "n1")
    goodman.set_meta("display_name", "Josiah Thorne")
    _world.add_child(goodman)
    _editor.selected_npc = goodman
    # An NPC goes before an object that is selected too.
    _editor.selected_object = _object("w1", "Village Well")
    _editor.delete_selection()
    _check("the question", _editor._confirm._label.text, "Delete \"Josiah Thorne\"? This cannot be undone.")
    _press("Keep it")
    _check("kept", [_requests().size(), _editor.selected_npc == goodman], [0, true])
    _editor.delete_selection()
    _press("Delete the NPC")
    _check("the server is told, once", [_requests().size(), _editor.selected_npc], [1, null])
    _editor._confirm._on_yes()
    _check("a stray press tells it nothing", _requests().size(), 1)
    _completed["_test_an_npc"] = true


func _test_a_fence_run() -> void:
    for i in 3:
        _object("f%d" % i, "", ["fence-run:a"])
    var post := _object("f3", "", ["fence-run:a", "fence-run:b"])
    _editor.selected_object = _world.placed_objects["f0"]
    _editor.delete_selected_fence_run()
    _check("the question", _editor._confirm._label.text, "Delete this fence run (4 segments)? This cannot be undone.")
    _press("Keep it")
    _editor.selected_object = post
    _editor.delete_selected_fence_run()
    _check("a post of two runs", _editor._confirm._label.text.begins_with("This post is shared by 2 fence runs. Delete the oldest one (4 segments)?"), true)
    _press("Delete the fence")
    _check("the server is told", [_requests().size(), _editor.selected_object], [1, null])
    _completed["_test_a_fence_run"] = true


## editor.gd takes the mouse in _input, before the box: main.gd stops it on this signal.
func _test_the_map_waits() -> void:
    var log := []
    _editor.asking.connect(func(open: bool): log.append(open))
    var main: Node = load("res://scripts/main.gd").new()
    main.editor = _editor
    _editor.asking.connect(main._on_editor_asking.bind(_editor))
    _editor.selected_object = _object("w1", "Village Well")
    _editor.delete_selection()
    _check("asking", [log, _editor.popup_open], [[true], true])
    # The question about a field comes over it, and is answered first.
    main._on_editor_asking(true, _world)
    main._on_editor_asking(false, _world)
    _check("one is still open", _editor.popup_open, true)
    _press("Keep it")
    _check("answered", [log, _editor.popup_open], [[true, false], false])
    main.free()
    _completed["_test_the_map_waits"] = true


func _test_a_refresh_row() -> void:
    var panel: PanelContainer = load("res://scripts/editor_panel.gd").new()
    _main.add_child(panel)
    var log := []
    panel.asking.connect(func(open: bool): log.append(open))
    panel._refresh_attributes = [{"name": "thirst", "display_label": "Thirst"}]
    panel._refresh_attributes_loaded = true
    panel._items_catalog = [{"name": "water", "display_label": "Water"}]
    panel._items_loaded = true
    var row := {"attribute": "thirst", "amount": 8, "gather_item": "water", "infinite": false, "available": 10, "max": 10,
        "mode": "continuous", "period": 24, "has_dwell": false, "dwell_delta": -1, "dwell_period": 10}
    panel._refresh_rows_state = [row.duplicate()]
    panel._open_refresh_dialog(0)
    var form: CanvasLayer = panel._refresh_dialog
    var buttons: Array = form.sheet.find_children("*", "Button", true, false).filter(func(b): return b.text in ["Save", "Cancel"])
    _check("it is open", [form.is_open(), log, buttons.size()], [true, [true], 2])
    form._pressed_beside()
    _check("a press beside it does not lose what was typed", form.is_open(), true)
    _type(panel._rd["amount"], "5")
    buttons[1].pressed.emit()
    _check("Cancel leaves the row", [form.is_open(), panel._refresh_rows_state[0], log], [false, row, [true, false]])
    panel._open_refresh_dialog(0)
    _type(panel._rd["amount"], "5")
    buttons[0].pressed.emit()
    row["amount"] = 5
    _check("Save takes a number that is typed and not yet entered", [form.is_open(), panel._refresh_rows_state[0]], [false, row])
    panel._open_refresh_dialog(0)
    panel._reset_refresh_dialog()
    buttons[0].pressed.emit()
    _check("the row was loaded again: a stray Save writes nothing", [form.is_open(), panel._refresh_rows_state[0]], [false, row])
    _completed["_test_a_refresh_row"] = true


func _type(field: SpinBox, words: String) -> void:
    field.get_line_edit().grab_focus()
    field.get_line_edit().text = words
