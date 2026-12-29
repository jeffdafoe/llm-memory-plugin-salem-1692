extends Node
## Autoloaded singleton — handles authentication with the llm-memory API.
## In a browser the login is in a cookie that scripts cannot read.

signal auth_ready        # Emitted when auth check completes (logged in or not)
signal logged_in         # Emitted on successful login
signal session_expired   # Emitted when the server rejects our token with 401 mid-session

# Current auth state
var authenticated: bool = false
var username: String = ""
var can_edit: bool = false
# An admin of this village, who need not be an operator (LLM-1618).
var village_admin: bool = false

# Grows with every login and logout, so that an answer about an earlier one is
# told apart from an answer about this one.
var session := 0

# Only for a login without a cookie: the desktop build, or an llm-memory from
# before the cookie. Never saved.
var _token: String = ""

# API base URL
var api_base: String = ""

# How long to wait before the login check is tried again (LLM-1154). The wait
# doubles after each failure, up to the longest, and starts over with the next
# login.
const VERIFY_RETRY_FIRST_SECONDS := 2.0
const VERIFY_RETRY_LONGEST_SECONDS := 60.0
# Gives up on an answer that never comes, so that the retry can start. The
# engine itself may wait 15 seconds for llm-memory.
const VERIFY_TIMEOUT_SECONDS := 30.0
var _verify_retry_seconds := VERIFY_RETRY_FIRST_SECONDS

func _ready() -> void:
    if OS.has_feature("web"):
        api_base = JavaScriptBridge.eval("window.location.origin", true)
        # Left by a client from before the cookie.
        JavaScriptBridge.eval("localStorage.removeItem('salem_session_token')")
        _verify_login()
    else:
        api_base = "http://zbbs.local"
        auth_ready.emit()

## Try to log in with username and password via llm-memory admin login.
func login(user: String, password: String) -> void:
    session += 1
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var payload = JSON.stringify({
        "username": user,
        "password": password,
        "cookie": OS.has_feature("web"),
    })

    var url: String = api_base + "/llm/admin/login"

    http.request_completed.connect(_on_login_response.bind(http))
    var headers = ["Content-Type: application/json"]
    var err = http.request(url, headers, HTTPClient.METHOD_POST, payload)
    if err != OK:
        push_error("Auth: request() returned error " + str(err))

func _on_login_response(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    var body_text: String = body.get_string_from_utf8()

    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Login failed: result=" + str(result) + " code=" + str(response_code) + " body=" + body_text)
        # Emit auth_ready so the login screen can reset
        authenticated = false
        auth_ready.emit()
        return

    var json = JSON.parse_string(body_text)
    if not json is Dictionary:
        push_error("Login response is not JSON: " + body_text)
        authenticated = false
        auth_ready.emit()
        return

    _token = str(json.get("session_token", ""))
    _verify_retry_seconds = VERIFY_RETRY_FIRST_SECONDS

    # Now ask who we are
    _verify_login()

## Ask the engine's /pc/me endpoint if we are logged in, and as whom.
func _verify_login() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = VERIFY_TIMEOUT_SECONDS
    add_child(http)

    var asked := session
    http.request_completed.connect(func(result: int, response_code: int, _headers: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        _on_verify_response(result, response_code, body, asked)
    )
    # v2 has no GET /api/me; the PC bootstrap read POST /api/village/pc/me is
    # the authenticated identity check. A 200 means the login is valid and in
    # the salem realm; the body carries login_username + can_edit.
    var err = http.request(api_base + "/api/village/pc/me", auth_headers(false), HTTPClient.METHOD_POST, "")
    if err != OK:
        # The request did not start, so request_completed will not fire.
        http.queue_free()
        _retry_verify(asked)

## asked is the session the question was about. The player can log in or out
## while the answer is on its way; then it is about a login that is no longer ours.
func _on_verify_response(result: int, response_code: int, body: PackedByteArray, asked: int) -> void:
    if asked != session:
        return

    # 401: not logged in, or the login has expired. 403: the login is good, but
    # the account is not a member of this village. Both need another login.
    if result == HTTPRequest.RESULT_SUCCESS and (response_code == 401 or response_code == 403):
        _token = ""
        authenticated = false
        _verify_retry_seconds = VERIFY_RETRY_FIRST_SECONDS
        auth_ready.emit()
        return

    var json = null
    if result == HTTPRequest.RESULT_SUCCESS and response_code == 200:
        json = JSON.parse_string(body.get_string_from_utf8())
    # login_username is in every answer of the engine. Without it the 200 came
    # from something in between.
    var login = null
    if json is Dictionary:
        login = json.get("login_username")
    if not login is String or login == "":
        # No answer about the login: the engine is restarting, or the server is
        # busy. auth_ready waits for a real answer.
        _retry_verify(asked)
        return

    authenticated = true
    username = login
    can_edit = json.get("can_edit", false)
    village_admin = json.get("admin", false)
    _verify_retry_seconds = VERIFY_RETRY_FIRST_SECONDS
    auth_ready.emit()
    logged_in.emit()

func _retry_verify(asked: int) -> void:
    var wait := _verify_retry_seconds
    _verify_retry_seconds = minf(wait * 2.0, VERIFY_RETRY_LONGEST_SECONDS)
    get_tree().create_timer(wait).timeout.connect(func():
        if asked == session:
            _verify_login()
    )

## Log out. Only the server can delete the cookie, so the player stays logged in
## when it does not answer; then this returns false.
func logout() -> bool:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = VERIFY_TIMEOUT_SECONDS
    add_child(http)
    var code := 0
    if http.request(api_base + "/llm/admin/logout", auth_headers(), HTTPClient.METHOD_POST, "{}") == OK:
        var answer: Array = await http.request_completed
        code = answer[1]
    http.queue_free()
    # 401 and 403: the login had ended already.
    if not code in [200, 401, 403] and _token == "":
        return false
    _forget_login()
    return true

func _forget_login() -> void:
    session += 1
    _token = ""
    authenticated = false
    username = ""
    can_edit = false
    village_admin = false

## Who sees the editor and the config. The engine asks for an admin again at each change.
func may_edit() -> bool:
    return can_edit or village_admin

func is_authenticated() -> bool:
    return authenticated

## The WebSocket protocols that log in the live connection. A browser sends the
## cookie itself. Without one, the token goes here, never in the URL: URLs are
## written to logs.
func socket_protocols() -> PackedStringArray:
    if _token == "":
        return PackedStringArray()
    return PackedStringArray(["bearer", _token])

## Returns the headers array most API calls need: a Content-Type for
## JSON bodies (toggleable for GETs that don't post anything), the player this
## page shows (the engine refuses the call when another tab has logged in as
## someone else since), and the token when there is no cookie.
func auth_headers(include_content_type: bool = true) -> PackedStringArray:
    var headers := PackedStringArray()
    if include_content_type:
        headers.append("Content-Type: application/json")
    if authenticated:
        headers.append("X-Village-Player: " + username)
    if _token != "":
        headers.append("Authorization: Bearer " + _token)
    return headers

## Called by HTTP callbacks when the server returns 401. Forgets the dead
## login and emits session_expired so the UI can re-show the login screen.
## Idempotent — safe to call from multiple concurrent in-flight requests.
func notify_session_expired() -> void:
    if not authenticated:
        return  # Already cleared — subsequent 401s are noise
    _forget_login()
    session_expired.emit()

## Helper for HTTP callbacks. Returns true if the response was authed, false
## on 401 (after notifying). Callers use this to short-circuit their success
## path when auth fails.
func check_response(response_code: int) -> bool:
    if response_code == 401:
        notify_session_expired()
        return false
    return true
