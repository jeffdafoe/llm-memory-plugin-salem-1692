extends SceneTree

## Headless harness for the login check at page load (client/scripts/auth.gd,
## LLM-1154): only 401 and 403 may delete the saved login. Any other failure
## keeps it and asks again.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/auth_verify_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## auth.gd runs in the tree with its real HTTPRequest, against a small server in
## this process that gives the answers a test lines up.

const TESTS := [
    "_test_refusal_deletes_login",
    "_test_other_errors_keep_login_and_retry",
    "_test_answer_about_old_token_is_ignored",
    "_test_logout_stops_retry",
    "_test_retry_wait_grows",
]

## auth.gd with the browser's storage replaced by a variable.
class TestAuth extends "res://scripts/auth.gd":
    var saved := "saved-token"

    func _load_token() -> String:
        return ""

    func _save_token(token: String) -> void:
        saved = token

    func _clear_token() -> void:
        saved = ""

var _auth: TestAuth = null
var _server := TCPServer.new()
var _peers: Array = []
var _answers: Array = []   # [status, body] for the next requests; the last one repeats
var _asked: Array = []     # the request texts the server got
var _ready_count := 0
var _login_count := 0
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check("server listens", _server.listen(0, "127.0.0.1"), OK)
    process_frame.connect(_serve)
    for t in TESTS:
        _current = t
        _start()
        await call(t)
        _auth.free()
    for t in TESTS:
        _check("%s ran to its end" % t, _completed.has(t), true)
    print("\n[auth_verify_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[auth_verify_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _done() -> void:
    _completed[_current] = true


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


## A client that has just loaded the page with a saved login, before the check.
func _start() -> void:
    _answers = []
    _asked = []
    _ready_count = 0
    _login_count = 0
    _auth = TestAuth.new()
    root.add_child(_auth)
    _auth.auth_ready.connect(func(): _ready_count += 1)
    _auth.logged_in.connect(func(): _login_count += 1)
    _auth.api_base = "http://127.0.0.1:%d" % _server.get_local_port()
    _auth.session_token = "saved-token"
    _auth._verify_retry_seconds = 0.05


func _serve() -> void:
    while _server.is_connection_available():
        _peers.append(_server.take_connection())
    for peer in _peers.duplicate():
        peer.poll()
        if peer.get_status() != StreamPeerTCP.STATUS_CONNECTED:
            _peers.erase(peer)
            continue
        if peer.get_available_bytes() <= 0 or _answers.is_empty():
            continue
        _asked.append(peer.get_utf8_string(peer.get_available_bytes()))
        var answer: Array = _answers[0]
        if _answers.size() > 1:
            _answers.pop_front()
        var body: String = answer[1]
        peer.put_data(("HTTP/1.1 %d X\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s" % [answer[0], body.length(), body]).to_utf8_buffer())


## Waits until cond is true, for at most 5 seconds.
func _until(label: String, cond: Callable) -> void:
    var deadline := Time.get_ticks_msec() + 5000
    while not cond.call():
        if Time.get_ticks_msec() > deadline:
            _check(label, "timed out", "done")
            return
        await process_frame


func _test_refusal_deletes_login() -> void:
    for code in [401, 403]:
        _auth.session_token = "saved-token"
        _auth.saved = "saved-token"
        _ready_count = 0
        _answers = [[code, "{}"]]
        _auth._verify_token()
        await _until("%d: auth_ready" % code, func(): return _ready_count > 0)
        _check("%d: saved login" % code, _auth.saved, "")
        _check("%d: token" % code, _auth.session_token, "")
        _check("%d: logged in" % code, _auth.authenticated, false)
    _done()


func _test_other_errors_keep_login_and_retry() -> void:
    _answers = [[502, "<html>"], [429, ""], [503, "{}"], [500, "{}"], [404, ""], [200, "not json"], [200, "[]"], [200, "{}"], [200, "{\"login_username\":null}"], [200, "{\"login_username\":5}"],
        [200, "{\"login_username\":\"wendy\",\"can_edit\":true}"]]
    var lined_up := _answers.size()
    _auth._verify_token()
    var saved_all_along := [true]
    await _until("a good answer", func():
        if _auth.saved != "saved-token" or _auth.session_token != "saved-token":
            saved_all_along[0] = false
        if _login_count > 0:
            return true
        _auth._verify_retry_seconds = minf(_auth._verify_retry_seconds, 0.05) # no long waits here
        return false)
    _check("the login was kept all along", saved_all_along[0], true)
    _check("requests", _asked.size(), lined_up)
    _check("auth_ready waits for the real answer", _ready_count, 1)
    _check("logged in", _auth.authenticated, true)
    _check("username", _auth.username, "wendy")
    _check("can edit", _auth.can_edit, true)
    _check("the next outage starts with a short wait", _auth._verify_retry_seconds, _auth.VERIFY_RETRY_FIRST_SECONDS)
    _done()


## The player logs in by hand while the check of the old login is on its way.
func _test_answer_about_old_token_is_ignored() -> void:
    _auth._verify_token()
    _auth.session_token = "new-token"
    _auth.saved = "new-token"
    _auth._on_verify_response(HTTPRequest.RESULT_SUCCESS, 401, PackedByteArray(), "saved-token")
    _check("new login is kept", _auth.saved, "new-token")
    _check("new token is kept", _auth.session_token, "new-token")
    _check("no signal", _ready_count, 0)
    _done()


func _test_logout_stops_retry() -> void:
    _answers = [[502, ""]]
    _auth._verify_token()
    await _until("the first failure", func(): return _auth._verify_retry_seconds > 0.05)
    _auth.logout()
    var asked := _asked.size()
    await create_timer(0.3).timeout
    _check("requests after logout", _asked.size(), asked)
    _done()


func _test_retry_wait_grows() -> void:
    _auth._verify_retry_seconds = _auth.VERIFY_RETRY_FIRST_SECONDS
    var waits := []
    for i in 7:
        waits.append(_auth._verify_retry_seconds)
        _auth._on_verify_response(HTTPRequest.RESULT_CANT_CONNECT, 0, PackedByteArray(), "saved-token")
    _check("waits", waits, [2.0, 4.0, 8.0, 16.0, 32.0, 60.0, 60.0])
    _check("login is kept", _auth.saved, "saved-token")
    _auth.logout()
    _done()
