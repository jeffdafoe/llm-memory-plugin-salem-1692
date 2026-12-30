extends Node

## The player's list "For your attention" and his letters (LLM-1642), as the
## engine tells them, and what the client tells the engine about them. The look
## is in attention_panel.gd (the windows) and name_turns.gd (the top bar).
##
## The list comes on /pc/me, in the frame attention_changed and in the answer of
## each POST, always as the same object {run, rev, lines}. `run` is another one
## after each start of the engine; within a run a lower `rev` is old news.
##
## What the player has seen or read is sent once it was on his screen. It is kept
## here until the engine has it, so one that failed goes out again with the next
## list. While his character sleeps it waits, because any POST of the player
## wakes him.

## The lines, or what is new in them, changed.
signal changed
## The letters, or whether they could be read, changed.
signal letters_changed
## A letter could not be kept or let go. The sentence is for the player.
signal keep_refused(id: String, sentence: String)

const SEEN_ROUTE := "/api/village/pc/attention/seen"
const READ_ROUTE := "/api/village/pc/letters/read"
const KEEP_ROUTE := "/api/village/pc/letters/keep"
const LETTERS_ROUTE := "/api/village/pc/letters"
const TIMEOUT := 15.0
## The letters come from a copy of the village that can be a moment older than the
## list. They are asked for again after this long, and twice as long each time.
const AGAIN_FIRST := 0.5
const AGAIN_MOST := 8.0
const NOT_KEPT := "That did not work. Try again in a moment."

## Is the player's character asleep? main.gd sets it.
var asleep: Callable = func() -> bool: return false
## Sends a request and calls answer(code, body) later; 0 is no answer. A test puts
## its own here.
var send: Callable = _send

## False until the engine has told a list, and again when there is none.
var known := false
var lines: Array = []
var letters: Array = []
## False until the letters were read once since they were opened.
var letters_known := false
var letters_failed := false

var _run := ""
var _rev := 0
var _actor_id := ""
var _letters_run := ""
var _letters_rev := 0
var _letters_open := false
var _letters_asked := false
var _again := AGAIN_FIRST
## Grows when all is forgotten: an answer to an older request is dropped.
var _session := 0
## The runs of the engine that are over: an answer of one can still be on its way.
var _over: Dictionary = {}
## What was shown and is not in the engine's list as seen yet: {kind: {id: true}} and
## {id: true}. false: the engine has refused it for good, so it is not sent again.
var _seen: Dictionary = {}
var _read: Dictionary = {}
var _seen_on_way := false
var _read_on_way := false
var _keep_on_way := false
var _more_seen := false


# --- the list ---

## The list of /pc/me: actor_id is the player's character there, "" for none.
## {} when the answer had no list.
func told(actor_id: String, attention: Dictionary) -> void:
    if actor_id != _actor_id:
        forget()
        _actor_id = actor_id
    if attention.is_empty():
        forget()
        return
    take(attention)
    send_shown()


## The frame attention_changed.
func frame(attention: Dictionary) -> void:
    # One that comes before the first /pc/me, or after the login ended, is nobody's yet.
    if _actor_id == "":
        return
    take(attention)
    send_shown()


func take(attention: Dictionary) -> void:
    var told_lines = attention.get("lines")
    var run := str(attention.get("run", ""))
    var rev := int(attention.get("rev", 0))
    if run == "" or not told_lines is Array:
        return
    if _over.has(run) or (known and run == _run and rev < _rev):
        return
    if known and run != _run:
        _over[_run] = true
    var was := [known, lines]
    known = true
    _run = run
    _rev = rev
    lines = told_lines.filter(func(line) -> bool: return line is Dictionary)
    if was != [known, lines]:
        changed.emit()
    if _letters_open and _letters_old():
        _ask_letters()


## Logout, another character, or no list: nothing of this player stays.
func forget() -> void:
    _session += 1
    var had := known
    known = false
    lines = []
    letters = []
    letters_known = false
    letters_failed = false
    _over = {}
    _run = ""
    _rev = 0
    _actor_id = ""
    _letters_run = ""
    _letters_rev = 0
    _letters_open = false
    _letters_asked = false
    _again = AGAIN_FIRST
    _seen = {}
    _read = {}
    _seen_on_way = false
    _read_on_way = false
    _keep_on_way = false
    if had:
        changed.emit()


## How many lines wait for the player: the number in the menu.
func waiting() -> int:
    return lines.filter(func(line: Dictionary) -> bool: return bool(line.get("waits", false))).size()


## The ids of a line that the player has not been shown yet.
func new_in(line: Dictionary) -> Array:
    var ids = line.get("new")
    var shown: Dictionary = _seen.get(str(line.get("kind", "")), {})
    return ids.filter(func(id) -> bool: return not shown.has(str(id))) if ids is Array else []


## The kinds with something new, in the order of the list: one icon for each.
func new_kinds() -> Array:
    var kinds: Array = []
    for line in lines:
        var kind := str(line.get("kind", ""))
        if not kinds.has(kind) and not new_in(line).is_empty():
            kinds.append(kind)
    return kinds


## The list was on the screen, with all that is in it.
func list_shown() -> void:
    for line in lines:
        _add_seen(str(line.get("kind", "")), new_in(line))
    _shown_more()


## The letters were on the screen: those of them that the list calls new are seen.
func letters_shown() -> void:
    var there := letters.map(func(letter: Dictionary) -> String: return str(letter.get("id", "")))
    for line in lines:
        if str(line.get("kind", "")) == "letters":
            _add_seen("letters", new_in(line).filter(func(id) -> bool: return there.has(str(id))))
    _shown_more()


func _add_seen(kind: String, ids: Array) -> void:
    if ids.is_empty():
        return
    var shown: Dictionary = _seen.get_or_add(kind, {})
    for id in ids:
        shown[str(id)] = true
    _more_seen = true


func _shown_more() -> void:
    if not _more_seen:
        return
    _more_seen = false
    changed.emit()
    send_shown()


## Send what was shown and is not told yet.
func send_shown() -> void:
    if asleep.call():
        return
    var kinds := {}
    for kind in _seen:
        var ids := _to_send(_seen[kind])
        if not ids.is_empty():
            kinds[kind] = ids
    if not kinds.is_empty() and not _seen_on_way:
        _seen_on_way = true
        _post(SEEN_ROUTE, {"seen": kinds}, func(code: int, answer: Dictionary) -> void:
            _seen_on_way = false
            for kind in kinds:
                _settle(_seen[kind], kinds[kind], code)
            _after(code, answer))
    var read := _to_send(_read)
    if not read.is_empty() and not _read_on_way:
        _read_on_way = true
        _post(READ_ROUTE, {"ids": read}, func(code: int, answer: Dictionary) -> void:
            _read_on_way = false
            _settle(_read, read, code)
            _after(code, answer))


func _to_send(shown: Dictionary) -> Array:
    return shown.keys().filter(func(id: String) -> bool: return shown[id])


## Taken: the engine's own list says it from now on. Refused for good: not sent again.
## Any other answer, or none: it goes out again with the next list.
func _settle(shown: Dictionary, ids: Array, code: int) -> void:
    for id in ids:
        if _is_good(code):
            shown.erase(id)
        elif code >= 400 and code < 500 and not code in [401, 408, 429]:
            shown[id] = false


## What was shown while the POST was on its way goes out now.
func _after(code: int, answer: Dictionary) -> void:
    if _is_good(code):
        _take_answer(answer)
        send_shown()


func _is_good(code: int) -> bool:
    return code >= 200 and code < 300


func _take_answer(answer: Dictionary) -> void:
    var attention = answer.get("attention")
    if attention is Dictionary:
        take(attention)


# --- the letters ---

## The window with the letters opened, or closed.
func open_letters() -> void:
    _letters_open = true
    _again = AGAIN_FIRST
    if not letters_known or _letters_old():
        _ask_letters()


func close_letters() -> void:
    _letters_open = false


func letter(id: String) -> Dictionary:
    for one in letters:
        if str(one.get("id", "")) == id:
            return one
    return {}


## The letter was opened on the screen.
func read_letter(id: String) -> void:
    var one := letter(id)
    if one.is_empty() or bool(one.get("read", false)):
        return
    one["read"] = true
    _read[id] = true
    letters_changed.emit()
    send_shown()


## Whether a letter can be kept or let go just now.
func can_keep() -> bool:
    return not _keep_on_way and not asleep.call()


func keep_letter(id: String, keep: bool) -> void:
    if not can_keep():
        return
    _keep_on_way = true
    letters_changed.emit()
    _post(KEEP_ROUTE, {"id": id, "keep": keep}, func(code: int, answer: Dictionary) -> void:
        _keep_on_way = false
        var why := str(answer.get("code", ""))
        if _is_good(code):
            var one := letter(id)
            if not one.is_empty():
                one["kept"] = keep
            _take_answer(answer)
        elif why == "full":
            keep_refused.emit(id, sentence(str(answer.get("error", ""))))
        elif why == "gone":
            _letters_run = ""
            _ask_letters()
        else:
            keep_refused.emit(id, NOT_KEPT)
        letters_changed.emit())


## The engine's words begin small and have no stop.
static func sentence(words: String) -> String:
    if words == "":
        return NOT_KEPT
    return words.left(1).to_upper() + words.substr(1) + ("" if words.right(1) in [".", "!", "?"] else ".")


## The letters are older than the list.
func _letters_old() -> bool:
    return _letters_run != _run or _letters_rev < _rev


func _ask_letters() -> void:
    if _letters_asked:
        return
    _letters_asked = true
    _ask(HTTPClient.METHOD_GET, LETTERS_ROUTE, "", _on_letters)


func _on_letters(code: int, answer: Dictionary) -> void:
    _letters_asked = false
    var told_letters = answer.get("letters")
    var good := _is_good(code) and told_letters is Array
    if good:
        var run := str(answer.get("run", ""))
        var rev := int(answer.get("rev", 0))
        # Older than the list: what was just read would look unread again. The first
        # ones may be a moment older; those of a run that is over never count.
        if not _over.has(run) and (not letters_known or run != _run or rev >= _rev):
            _letters_run = run
            _letters_rev = rev
            letters = told_letters.filter(func(one) -> bool: return one is Dictionary)
            for one in letters:
                if _read.has(str(one.get("id", ""))):
                    one["read"] = true
            letters_known = true
    letters_failed = not good and not letters_known
    letters_changed.emit()
    if _letters_open and (not good or _letters_old()):
        _ask_letters_later()
    else:
        _again = AGAIN_FIRST


func _ask_letters_later() -> void:
    var session := _session
    get_tree().create_timer(_again).timeout.connect(func() -> void:
        if session == _session and _letters_open and (not letters_known or _letters_old()):
            _ask_letters())
    _again = minf(_again * 2.0, AGAIN_MOST)


# --- the wire ---

func _post(route: String, body: Dictionary, answer: Callable) -> void:
    var run := _run
    _ask(HTTPClient.METHOD_POST, route, JSON.stringify(body), func(code: int, data: Dictionary) -> void:
        # The engine has started again meanwhile and may not know of it: as if no
        # answer had come.
        if run != _run:
            answer.call(0, {})
        else:
            answer.call(code, data))


func _ask(method: int, route: String, body: String, answer: Callable) -> void:
    var session := _session
    send.call(method, route, body, func(code: int, text: String) -> void:
        if session != _session:
            return
        var data = JSON.parse_string(text) if text != "" else null
        answer.call(code, data if data is Dictionary else {}))


func _send(method: int, route: String, body: String, answer: Callable) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = TIMEOUT
    add_child(http)
    http.request_completed.connect(func(result: int, code: int, _headers: PackedStringArray, bytes: PackedByteArray) -> void:
        http.queue_free()
        Auth.check_response(code)
        answer.call(code if result == HTTPRequest.RESULT_SUCCESS else 0, bytes.get_string_from_utf8()))
    if http.request(Auth.api_base + route, Auth.auth_headers(), method, body) != OK:
        http.queue_free()
        # Later, as an answer would come: the caller is not done yet.
        answer.call_deferred(0, "")
