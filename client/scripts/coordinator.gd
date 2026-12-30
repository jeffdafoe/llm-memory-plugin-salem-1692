extends Node

## How this village stands with its coordinator, through which it reaches the villages of
## other owners (LLM-1638), and what an admin tells the engine about it. The look is in
## coordinator_panel.gd.
##
## GET /api/village/coordinator tells all of it, and each POST answers with the same
## object. The frame coordinator_changed has no content: it says "ask again".

## The state, an order on its way, or a refusal changed.
signal changed
## A village that asked to join has its answer. village is its name as the admin read it.
signal decided(with_code: String, village: String, approved: bool)
## The last order was refused, or nobody knows (problem).
signal refused
## The owner of the coordinator has answered while this admin was here.
signal answered(message: String)

const Attention := preload("res://scripts/attention.gd")

const ROUTE := "/api/village/coordinator"
const ORDERS := "/api/village/admin/coordinator/"
const JOIN := "join"
const ASK_AGAIN := "ask-again"
const LEAVE := "leave"
const DECIDE := "decide"
const SEEN := "seen"
## The engine waits up to 30 seconds for the coordinator.
const TIMEOUT := 40.0
## A GET that failed goes out again after this long, and twice as long each time.
const AGAIN_FIRST := 1.0
const AGAIN_MOST := 15.0
const NO_ANSWER := "No answer came, so it is not known whether that was done. This page is read again now."

## Sends a request and calls answer(code, body) later; 0 is no answer. A test puts
## its own here.
var send: Callable = _send

## Only an admin of the village may ask any of it.
var admin := false
## False until the engine has told the state.
var known := false
## The answer of the engine, as it came.
var state: Dictionary = {}
var failed := false
## The order that is on its way, or "".
var busy := ""
## Why the last order was refused, as a sentence, or "".
var problem := ""
## The village that asks to join and that this was about: its code and its name, both ""
## for this village itself.
var about := ""
var about_name := ""
## How many times the engine has told the state.
var told := 0
## Who keeps the village from leaving: {name, village, guest}.
var travelers: Array = []

## Grows at each logout: an answer to an older request is dropped.
var _session := 0
## The last GET. An order that goes out makes one on its way old.
var _asked := 0
var _asking := false
## Something changed while a request was on its way.
var _once_more := false
var _seen_on_way := false
var _told_of := ""
var _again := AGAIN_FIRST


## After the login.
func begin(is_admin: bool) -> void:
    forget()
    admin = is_admin
    changed.emit()
    refresh()


## Logout, or no admin any more: nothing of it stays.
func forget() -> void:
    _session += 1
    admin = false
    known = false
    state = {}
    failed = false
    busy = ""
    forget_problem()
    _asking = false
    _once_more = false
    _seen_on_way = false
    _told_of = ""
    _again = AGAIN_FIRST
    changed.emit()


## Reads the state again: a window opened, or the engine says that something changed.
func refresh() -> void:
    if not admin:
        return
    if busy != "" or _asking:
        _once_more = true
        return
    _once_more = false
    _asking = true
    _asked += 1
    var mine := _asked
    _ask(HTTPClient.METHOD_GET, ROUTE, "", func(status: int, answer: Dictionary) -> void:
        if mine != _asked:
            return
        _asking = false
        if status == 403:
            forget()
            return
        failed = not _is_good(status, answer)
        if not failed:
            _again = AGAIN_FIRST
            _take(answer)
        changed.emit()
        if failed:
            _refresh_later()
        elif _once_more:
            refresh())


func _refresh_later() -> void:
    var session := _session
    get_tree().create_timer(_again).timeout.connect(func() -> void:
        if session == _session and failed:
            refresh())
    _again = minf(_again * 2.0, AGAIN_MOST)


func _is_good(status: int, answer: Dictionary) -> bool:
    return status == 200 and answer.get("state") is String


func _take(answer: Dictionary) -> void:
    var first := not known
    told += 1
    known = true
    failed = false
    state = answer
    # Once for each answer: one that was read a moment ago can come unread once more.
    var which := which_answer()
    if unread() and which != _told_of:
        _told_of = which
        if not first:
            answered.emit(message())


## The coordinator's last answer, as against an earlier or a later one.
func which_answer() -> String:
    return stands() + str(state.get("since"))


# --- what the engine told ---

func stands() -> String:
    return str(state.get("state", ""))


func host() -> String:
    return str(state.get("coordinator", ""))


func code() -> String:
    return str(state.get("code", ""))


func message() -> String:
    return str(state.get("message", ""))


## The coordinator has answered, and no admin has read it yet.
func unread() -> bool:
    return known and state.get("answer_read") == false


## When a village that was refused may ask again, in Unix time; 0 for now.
func ask_again_at() -> int:
    var at = state.get("ask_again_at")
    return Time.get_unix_time_from_datetime_string(at) if at is String and at != "" else 0


## The village is the one on the coordinator's own server, whose admins let others in.
func lets_others_in() -> bool:
    return state.get("requests") is Array


func requests() -> Array:
    return state["requests"].filter(func(one) -> bool: return one is Dictionary) if lets_others_in() else []


func request(with_code: String) -> Dictionary:
    for one in requests():
        if str(one.get("code", "")) == with_code:
            return one
    return {}


## Who is between two villages now, and is called home when the village leaves.
func between() -> Array:
    var people = state.get("travelers")
    return _people(people) if people is Dictionary else []


## When the village has left at the latest, in Unix time; 0 when it does not leave.
func leaves_until() -> int:
    var going = state.get("leaving")
    var at = going.get("until") if going is Dictionary else null
    return Time.get_unix_time_from_datetime_string(at) if at is String and at != "" else 0


## Who is still on the way home, while the village leaves.
func leaving() -> Array:
    var going = state.get("leaving")
    return _people(going) if going is Dictionary else []


func _people(told: Dictionary) -> Array:
    var out: Array = []
    for list in ["away", "guests"]:
        var people = told.get(list)
        if people is Array:
            for one in people:
                if one is Dictionary:
                    out.append({"name": str(one.get("name", "")), "village": str(one.get("village", "")), "guest": list == "guests"})
    return out


# --- what an admin does ---

func join(address: String) -> void:
    _order(JOIN, {"address": address})


func ask_again() -> void:
    _order(ASK_AGAIN, {})


func leave() -> void:
    _order(LEAVE, {})


## known_as is what the admin has read in the request: when it is something else by now,
## the coordinator says no, and he looks again.
func decide(village: String, with_code: String, approve: bool, known_as: String) -> void:
    _order(DECIDE, {"code": with_code, "approve": approve, "known": known_as}, func() -> void:
        decided.emit(with_code, village, approve), village)


## The last refusal, with the village that it is about.
func whole_problem() -> String:
    return problem if about_name == "" else "%s: %s" % [about_name, problem]


func forget_problem() -> void:
    problem = ""
    about = ""
    about_name = ""
    travelers = []


## An admin has had the answer on his screen, and closes the window. Not sooner: the
## engine can have another sentence from then on.
func seen() -> void:
    if not unread() or _seen_on_way:
        return
    _seen_on_way = true
    var which := which_answer()
    _ask(HTTPClient.METHOD_POST, ORDERS + SEEN, "{}", func(status: int, _answer: Dictionary) -> void:
        _seen_on_way = false
        # Nothing else of the answer: it can be older than what is here. If this failed,
        # it goes out again when the window is opened again.
        if status == 200 and which == which_answer():
            state["answer_read"] = true
            changed.emit())


func _order(name: String, body: Dictionary, done := Callable(), village := "") -> void:
    if busy != "" or not admin:
        return
    busy = name
    forget_problem()
    # A GET on its way can be from before this order.
    if _asking:
        _asking = false
        _asked += 1
    changed.emit()
    _ask(HTTPClient.METHOD_POST, ORDERS + name, JSON.stringify(body), func(status: int, answer: Dictionary) -> void:
        busy = ""
        var good := _is_good(status, answer)
        if good:
            _take(answer)
            if done.is_valid():
                done.call()
        elif status == 0:
            problem = NO_ANSWER
        else:
            problem = Attention.sentence(str(answer.get("error", "")))
            travelers = _people(answer)
        if not good:
            about = str(body.get("code", ""))
            about_name = village
        changed.emit()
        if not good:
            refused.emit()
        if not good or _once_more:
            refresh())


# --- the wire ---

func _ask(method: int, route: String, body: String, answer: Callable) -> void:
    var session := _session
    send.call(method, route, body, func(status: int, text: String) -> void:
        if session != _session:
            return
        var data = JSON.parse_string(text) if text != "" else null
        answer.call(status, data if data is Dictionary else {}))


func _send(method: int, route: String, body: String, answer: Callable) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = TIMEOUT
    add_child(http)
    http.request_completed.connect(func(result: int, status: int, _headers: PackedStringArray, bytes: PackedByteArray) -> void:
        http.queue_free()
        Auth.check_response(status)
        answer.call(status if result == HTTPRequest.RESULT_SUCCESS else 0, bytes.get_string_from_utf8()))
    if http.request(Auth.api_base + route, Auth.auth_headers(), method, body) != OK:
        http.queue_free()
        # Later, as an answer would come: the caller is not done yet.
        answer.call_deferred(0, "")
