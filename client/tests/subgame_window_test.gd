extends SceneTree

## Headless harness for the window that fetches the art of a big subgame (LLM-1674),
## subgame_window.gd, against a small server in this file, and for the list of these games.
## That the web build itself is whole is checked by tools/check_subgames.gd, in each deploy.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/subgame_window_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Files = preload("res://scripts/subgame_files.gd")

const TESTS := [
    "_test_the_list_and_the_preset",
    "_test_here_already",
    "_test_not_in_the_build",
    "_test_a_newer_version",
    "_test_a_broken_file",
    "_test_too_large",
    "_test_a_dead_line",
    "_test_closed_meanwhile",
    "_test_a_logout_meanwhile",
    "_test_no_server_and_then_one",
    "_test_under_another_window",
]
const FOLDER := "res://no-such-folder-%d"

var _checks := 0
var _failures := 0
var _completed := {}
var _current := ""
var _server := TCPServer.new()
## Any free port the first time, then the same one: a fixed number fails when another run has it.
var _port := 0
var _callers: Array[StreamPeerTCP] = []
## What the server answers: the status, what it says it sends, and what it sends.
var _status := 200
var _body := PackedByteArray()
var _holds := false
var _asked: Array[String] = []
var _fresh: Array[bool] = []  # whether it was asked past the browser's store
var _window: CanvasLayer = null
var _opened := 0
var _games := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    var listed := {}
    for t in TESTS:
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    process_frame.connect(_serve)
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[subgame_window_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[subgame_window_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    if _window != null:
        _window.free()
        _window = null
    _completed[_current] = true


func _serve() -> void:
    while _server.is_listening() and _server.is_connection_available():
        _callers.append(_server.take_connection())
    for caller in _callers.duplicate():
        caller.poll()
        if _holds or caller.get_available_bytes() == 0:
            continue
        var request: String = caller.get_utf8_string(caller.get_available_bytes())
        _asked.append(request.get_slice(" ", 1))
        _fresh.append(request.contains("Cache-Control: no-cache"))
        caller.put_data(("HTTP/1.1 %d X\r\nContent-Length: %d\r\nConnection: close\r\n\r\n" % [_status, _body.size()]).to_utf8_buffer())
        caller.put_data(_body)
        _callers.erase(caller)


## A window for a game whose art is not here, and a server that has it.
func _start() -> void:
    _games += 1
    _opened = 0
    _status = 200
    _holds = false
    _asked.clear()
    _fresh.clear()
    _callers.clear()
    if not _server.is_listening():
        _check("the test's server listens", _server.listen(_port, "127.0.0.1"), OK)
        _port = _server.get_local_port()
    var folder := FOLDER % _games
    var path := OS.get_temp_dir().path_join("subgame-window-test-%d.pck" % OS.get_process_id())
    var packer := PCKPacker.new()
    packer.pck_start(path)
    packer.add_file(folder + "/art.txt", "res://project.godot")
    packer.flush()
    _body = FileAccess.get_file_as_bytes(path)
    DirAccess.remove_absolute(path)
    _window = load("res://scripts/subgame_window.gd").new()
    root.add_child(_window)
    _window.from = "http://127.0.0.1:%d" % _port
    _window.folders = {"test": folder}
    _window.made = {"test": {"file": "test-%d.%d.pck" % [_games, OS.get_process_id()], "size": float(_body.size())}}


func _bring() -> void:
    _window.bring("test", "The Test", func() -> void: _opened += 1)


## Until the window has an answer, for 5 s at most.
func _wait(done: Callable) -> void:
    var end := Time.get_ticks_msec() + 5000
    while not done.call() and Time.get_ticks_msec() < end:
        await process_frame
    _check("%s: it came to an end" % _current, done.call(), true)


func _some_frames() -> void:
    for i in 20:
        await process_frame


## [what it says, whether there is a bar, whether it can be tried again]
func _says() -> Array:
    return [_window.words.text, _window.bar.visible, _window.again.visible]


func _test_the_list_and_the_preset() -> void:
    var presets := ConfigFile.new()
    presets.load("res://export_presets.cfg")
    var left_out: PackedStringArray = presets.get_value("preset.0", "exclude_filter").split(",")
    for game: String in Files.FOLDERS:
        var folder: String = Files.FOLDERS[game]
        _check("%s: its art is not in the main file" % game, left_out.has(folder.trim_prefix("res://") + "/*"), true)
        _check("%s: its art is in the project" % game, DirAccess.dir_exists_absolute(folder), true)
        _check("%s: nginx knows a file of this name" % game, RegEx.create_from_string("^[a-z-]+$").search(game) != null, true)
    _check("the main file has the list", presets.get_value("preset.0", "include_filter").split(",").has(Files.LIST.trim_prefix("res://")), true)
    _done()


func _test_here_already() -> void:
    await _start()
    _window.folders = {"test": "res://scripts"}
    _bring()
    _check("it opens at once, without a window", [_opened, _window.is_open(), _asked.size()], [1, false, 0])
    _done()


func _test_not_in_the_build() -> void:
    await _start()
    _window.made = {}
    _bring()
    _check("a plain sentence", [_window.is_open(), _says()], [true, [_window.FAILED, false, true]])
    _done()


func _test_a_newer_version() -> void:
    await _start()
    _status = 404
    _bring()
    await _wait(func() -> bool: return not _window.bar.visible)
    _check("reload the page", [_says(), _opened], [[_window.TOO_OLD, false, false], 0])
    _done()


func _test_a_broken_file() -> void:
    await _start()
    _body = _body.slice(0, _body.size() / 2)
    _bring()
    await _wait(func() -> bool: return not _window.bar.visible)
    _check("half of the file is a failure", [_says(), _opened], [[_window.FAILED, false, true], 0])
    _check("and nothing of it is loaded", DirAccess.dir_exists_absolute(_window.folders["test"]), false)
    _done()


func _test_too_large() -> void:
    await _start()
    _body.append_array(PackedByteArray([1, 2, 3]))
    _bring()
    await _wait(func() -> bool: return not _window.bar.visible)
    _check("a longer file is a failure", [_says(), _opened], [[_window.FAILED, false, true], 0])
    _done()


func _test_a_dead_line() -> void:
    await _start()
    _holds = true
    _window.patience = 0.2
    _bring()
    await _wait(func() -> bool: return not _window.bar.visible)
    _check("it does not wait for ever", [_says(), _opened], [[_window.FAILED, false, true], 0])
    _holds = false
    _callers.clear()
    _window.patience = 5.0
    _window.again.pressed.emit()
    await _wait(func() -> bool: return _opened > 0)
    _check("trying again does not join the dead request", _fresh[-1], true)
    _done()


func _test_a_logout_meanwhile() -> void:
    await _start()
    var told := []
    _window.closed.connect(func() -> void: told.append("closed"))
    _bring()
    await _wait(func() -> bool: return _window._opens_in >= 0)
    call_group("dialog_windows", "reset")  # as main.gd does
    await _some_frames()
    _check("nothing opens, and the village is free again", [_opened, _window.is_open(), told], [0, false, ["closed"]])
    _done()


func _test_closed_meanwhile() -> void:
    await _start()
    _holds = true
    _bring()
    await _some_frames()
    _check("it says how large it is", [_window.words.text.contains(" MB"), _window.bar.visible, _window.again.visible], [true, true, false])
    _window.close()
    _holds = false
    await _some_frames()
    _check("nothing opens after that", [_opened, _window.is_open()], [0, false])
    _bring()
    await _wait(func() -> bool: return _opened > 0)
    _check("the next time it does", [_opened, _window.is_open()], [1, false])
    _check("from the browser's store, if it is there", _fresh.has(true), false)
    _done()


func _test_no_server_and_then_one() -> void:
    await _start()
    _server.stop()
    _bring()
    await _wait(func() -> bool: return not _window.bar.visible)
    _check("no line", _says(), [_window.FAILED, false, true])
    _check("the server is back", _server.listen(_port, "127.0.0.1"), OK)
    _window.again.pressed.emit()
    _check("trying again", [_window.bar.visible, _window.again.visible], [true, false])
    await _wait(func() -> bool: return _opened > 0)
    _check("it opened once, and the window is gone", [_opened, _window.is_open()], [1, false])
    _check("the art is here", FileAccess.file_exists(_window.folders["test"] + "/art.txt"), true)
    _check("by the name in the list", _asked, ["/subgames/" + _window.made["test"]["file"]] as Array[String])
    _bring()
    _check("the second time there is no download", [_opened, _asked.size()], [2, 1])
    _done()


func _test_under_another_window() -> void:
    await _start()
    _bring()
    var door: CanvasLayer = load("res://scripts/door_panel.gd").new()
    root.add_child(door)
    door.open("walker", "Walker Residence")
    await _wait(func() -> bool: return _window.bar.value == 1.0)
    await _some_frames()
    _check("the game waits for the door", _opened, 0)
    door.close()
    await _wait(func() -> bool: return _opened > 0)
    _check("and opens then", [_opened, _window.is_open()], [1, false])
    door.free()
    _done()
