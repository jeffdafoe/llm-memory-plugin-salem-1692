extends SceneTree

## Headless harness for the login in client/scripts/auth.gd. The check at page load
## (LLM-1154): only 401 and 403 mean "log in again"; after any other failure the
## game asks again. The login itself is in a cookie the game cannot read
## (LLM-1136), so only the server can end it.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/auth_verify_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## auth.gd runs in the tree with its real HTTPRequest, against a small server in
## this process that gives the answers a test lines up.

const TESTS := [
    "_test_refusal_shows_login",
    "_test_other_errors_retry",
    "_test_answer_about_earlier_login_is_ignored",
    "_test_logout",
    "_test_logout_stops_retry",
    "_test_login_without_cookie",
    "_test_retry_wait_grows",
]

const AuthScript := preload("res://scripts/auth.gd")

var _auth: Node = null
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
        await process_frame # a test can end inside one of _auth's signals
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


## A client that has just loaded the page, before the check.
func _start() -> void:
    _answers = []
    _asked = []
    _ready_count = 0
    _login_count = 0
    _auth = AuthScript.new()
    root.add_child(_auth)
    _auth.auth_ready.connect(func(): _ready_count += 1)
    _auth.logged_in.connect(func(): _login_count += 1)
    _auth.api_base = "http://127.0.0.1:%d" % _server.get_local_port()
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


func _test_refusal_shows_login() -> void:
    for code in [401, 403]:
        _ready_count = 0
        _answers = [[code, "{}"]]
        _auth._verify_login()
        await _until("%d: auth_ready" % code, func(): return _ready_count > 0)
        _check("%d: logged in" % code, _auth.is_authenticated(), false)
    _done()


func _test_other_errors_retry() -> void:
    _answers = [[502, "<html>"], [429, ""], [503, "{}"], [500, "{}"], [404, ""], [200, "not json"], [200, "[]"], [200, "{}"], [200, "{\"login_username\":null}"], [200, "{\"login_username\":5}"],
        [200, "{\"login_username\":\"wendy\",\"can_edit\":true}"]]
    var lined_up := _answers.size()
    _auth._verify_login()
    await _until("a good answer", func():
        if _login_count > 0:
            return true
        _auth._verify_retry_seconds = minf(_auth._verify_retry_seconds, 0.05) # no long waits here
        return false)
    _check("requests", _asked.size(), lined_up)
    _check("auth_ready waits for the real answer", _ready_count, 1)
    _check("logged in", _auth.is_authenticated(), true)
    _check("username", _auth.username, "wendy")
    _check("can edit", _auth.can_edit, true)
    # Who sees the editor (LLM-1618): an operator, or an admin of this village.
    for c in [["\"can_edit\":true", true], ["\"can_edit\":false,\"admin\":true", true], ["\"can_edit\":false,\"admin\":false", false], ["\"can_edit\":false", false]]:
        _auth.username = ""
        _answers = [[200, "{\"login_username\":\"olive\",%s}" % c[0]]]
        _auth._verify_login()
        await _until("olive", func(): return _auth.username == "olive")
        _check("%s: the editor" % c[0], _auth.may_edit(), c[1])
    _auth.village_admin = true
    _auth._forget_login()
    _check("nobody is logged in", _auth.may_edit(), false)
    _auth._verify_retry_seconds = _auth.VERIFY_RETRY_FIRST_SECONDS
    _auth.authenticated = true
    _auth.username = "wendy"
    _check("the next outage starts with a short wait", _auth._verify_retry_seconds, _auth.VERIFY_RETRY_FIRST_SECONDS)
    _check("no token in the page", _auth.socket_protocols(), PackedStringArray())
    _check("calls name the player", _auth.auth_headers(false), PackedStringArray(["X-Village-Player: wendy"]))
    _done()


## The player logs in by hand while the check of the old login is on its way.
func _test_answer_about_earlier_login_is_ignored() -> void:
    var asked: int = _auth.session
    _answers = [[502, ""]]
    _auth.login("wendy", "password")
    _auth._on_verify_response(HTTPRequest.RESULT_SUCCESS, 401, PackedByteArray(), asked)
    _check("no signal", _ready_count, 0)
    _done()


## Only the server's answer ends the login.
func _test_logout() -> void:
    for code in [502, 429, 404, 200, 401, 403]:
        _auth.authenticated = true
        _auth.username = "wendy"
        _asked = []
        _answers = [[code, "{}"]]
        var ended: bool = code in [200, 401, 403]
        _check("%d: result" % code, await _auth.logout(), ended)
        _check("%d: logged in" % code, _auth.is_authenticated(), not ended)
        _check("%d: path" % code, _asked[0].begins_with("POST /llm/admin/logout "), true)
    _done()


func _test_logout_stops_retry() -> void:
    _answers = [[502, ""]]
    _auth._verify_login()
    await _until("the first failure", func(): return _auth._verify_retry_seconds > 0.05)
    _answers = [[200, "{}"]]
    await _auth.logout()
    var asked := _asked.size()
    await create_timer(0.3).timeout
    _check("requests after logout", _asked.size(), asked)
    _done()


## The desktop build has no cookies, and an older llm-memory sets none: then the
## answer has the token.
func _test_login_without_cookie() -> void:
    _answers = [[200, "{\"session_token\":\"tok\"}"], [200, "{\"login_username\":\"wendy\"}"], [502, ""]]
    _auth.login("wendy", "password")
    await _until("logged in", func(): return _login_count > 0)
    _check("the check sends the token", _asked[1].contains("Authorization: Bearer tok"), true)
    _check("the live connection sends it", _auth.socket_protocols(), PackedStringArray(["bearer", "tok"]))
    _check("logout needs no server", await _auth.logout(), true)
    _check("no token after logout", _auth.socket_protocols(), PackedStringArray())
    _done()


func _test_retry_wait_grows() -> void:
    _auth._verify_retry_seconds = _auth.VERIFY_RETRY_FIRST_SECONDS
    var waits := []
    for i in 7:
        waits.append(_auth._verify_retry_seconds)
        _auth._on_verify_response(HTTPRequest.RESULT_CANT_CONNECT, 0, PackedByteArray(), _auth.session)
    _check("waits", waits, [2.0, 4.0, 8.0, 16.0, 32.0, 60.0, 60.0])
    _auth.session += 1 # ends the retries
    _done()
