extends Node

## The settings of the village, for its admins (LLM-1666): reads them, and changes one at a
## time. The look is in settings_panel.gd.
##
## The engine says all about them: the pages, the names, the units and the defaults
## (engine/sim/settings_about.go). A setting that is new there needs nothing here.
##
## A value is always the text of the setting table, "250" or "true". shown and stored turn
## it into what an admin reads, and back.

## All of them were read, or could not be.
signal changed
## This one is on its way, saved or refused.
signal setting_changed(key: String)
## The order for day or night was done or refused.
signal phase_changed

const Attention := preload("res://scripts/attention.gd")

const ROUTE := "/api/village/admin/settings"
const PHASE_ROUTE := "/api/village/admin/phase"
const TIMEOUT := 20.0
const NO_ANSWER := "No answer came, so it is not known whether that was saved."

## Sends a request and calls answer(code, body) later; 0 is no answer. A test puts its own
## here.
var send: Callable = _send

var known := false
var failed := false
## The pages: {name, about, keys}.
var sections: Array = []
## Key -> the setting, as the engine told it.
var settings: Dictionary = {}
## Key -> the value that is on its way.
var saving: Dictionary = {}
## Key -> why the last change was refused, as a sentence.
var problems: Dictionary = {}
var phase_busy := false
var phase_problem := ""

## Grows at each logout: an answer to an older request is dropped.
var _session := 0
var _asking := false
## A change was on its way when the last answer came: read them again after it.
var _once_more := false
## Grows with each change: what was read before it is old.
var _writes := 0


## Logout: nothing of it stays.
func forget() -> void:
    _session += 1
    known = false
    failed = false
    sections = []
    settings = {}
    saving = {}
    problems = {}
    phase_busy = false
    phase_problem = ""
    _asking = false
    _once_more = false


func refresh() -> void:
    if _asking:
        return
    _asking = true
    _once_more = false
    var writes := _writes
    _ask(HTTPClient.METHOD_GET, ROUTE, "", func(status: int, answer: Dictionary) -> void:
        _asking = false
        if not saving.is_empty():
            _once_more = true
            return
        if writes != _writes:
            refresh()
            return
        failed = not (status == 200 and answer.get("sections") is Array and answer.get("settings") is Array)
        if not failed:
            _take(answer)
        changed.emit())


func _take(answer: Dictionary) -> void:
    known = true
    sections = answer["sections"].filter(func(one) -> bool: return one is Dictionary and one.get("keys") is Array)
    settings = {}
    for one in answer["settings"]:
        if one is Dictionary and str(one.get("key", "")) != "":
            settings[str(one["key"])] = one


## value is as in the table. The old value stays until the engine has said yes.
func save(key: String, value: String) -> void:
    if saving.has(key) or not settings.has(key):
        return
    saving[key] = value
    problems.erase(key)
    setting_changed.emit(key)
    _ask(HTTPClient.METHOD_POST, ROUTE, JSON.stringify({"key": key, "value": value}), func(status: int, answer: Dictionary) -> void:
        saving.erase(key)
        _writes += 1
        if status == 200 and str(answer.get("key", "")) == key:
            settings[key] = answer
        elif status == 0:
            problems[key] = NO_ANSWER
            _once_more = true
        else:
            problems[key] = _why(key, answer)
        setting_changed.emit(key)
        if _once_more and saving.is_empty():
            refresh())


func undo(key: String) -> void:
    save(key, default_of(key))


## The engine names a setting by its key; the admin reads its name.
func _why(key: String, answer: Dictionary) -> String:
    var why := str(answer.get("error", ""))
    if why == "":
        return "That could not be saved."
    var named := str(settings.get(key, {}).get("name", ""))
    return Attention.sentence(why.replace(key, named) if named != "" else why)


## "day" or "night". The map hears of it by itself.
func force_phase(phase: String) -> void:
    if phase_busy:
        return
    phase_busy = true
    phase_problem = ""
    phase_changed.emit()
    _ask(HTTPClient.METHOD_POST, PHASE_ROUTE, JSON.stringify({"phase": phase}), func(status: int, answer: Dictionary) -> void:
        phase_busy = false
        if status != 200:
            var why := str(answer.get("error", ""))
            phase_problem = Attention.sentence(why) if why != "" else "That did not work."
        phase_changed.emit())


# --- what the engine told ---

func setting(key: String) -> Dictionary:
    return settings.get(key, {})


func value_of(key: String) -> String:
    return str(setting(key).get("value", ""))


func default_of(key: String) -> String:
    return str(setting(key).get("default", ""))


func is_fixed(key: String) -> bool:
    return setting(key).get("fixed") == true


func is_changed(key: String) -> bool:
    return settings.has(key) and not is_fixed(key) and value_of(key) != default_of(key)


func changed_keys() -> Array:
    return settings.keys().filter(is_changed)


func section_of(key: String) -> String:
    for section in sections:
        if key in section["keys"]:
            return str(section.get("name", ""))
    return ""


## The settings that have all of these words somewhere in what an admin can read of them:
## first those with a name.
func found(words: String) -> Array:
    var wanted := words.to_lower().split(" ", false)
    var out := settings.keys().filter(func(key: String) -> bool:
        var one := setting(key)
        var text := " ".join([key, key.replace("_", " "), one.get("name", ""), one.get("about", ""), section_of(key)]).to_lower()
        for word in wanted:
            if not text.contains(word):
                return false
        return true)
    var has_name := func(key: String) -> bool: return str(setting(key).get("name", "")) != ""
    return out.filter(has_name) + out.filter(func(key: String) -> bool: return not has_name.call(key))


## All keys in groups by their first word, for the page of everything: [[name, keys], …].
func groups() -> Array:
    var by_word := {}
    for key in settings:
        var word: String = key.get_slice("_", 0)
        by_word.get_or_add(word, []).append(key)
    var out := []
    var rest := []
    for word in by_word:
        if by_word[word].size() < 3:
            rest.append_array(by_word[word])
        else:
            out.append([word.capitalize(), by_word[word]])
    out.sort_custom(func(a, b) -> bool: return a[0] < b[0])
    if not rest.is_empty():
        rest.sort()
        out.append(["Other", rest])
    return out


## The unit of a setting; that of a length of time without words is in its key.
static func unit_of(one: Dictionary) -> String:
    var unit := str(one.get("unit", ""))
    if unit == "" and one.get("kind") == "duration":
        unit = str(one.get("key", "")).get_slice("_", str(one.get("key", "")).get_slice_count("_") - 1)
        return "milliseconds" if unit == "ms" else unit
    return unit


## Is the switch on, for a stored "true" or "false"?
static func is_on(one: Dictionary, value: String) -> bool:
    return (value == "true") != (one.get("opposite") == true)


static func stored_switch(one: Dictionary, on: bool) -> String:
    return "true" if on != (one.get("opposite") == true) else "false"


## What an admin reads for a stored value: 25 permille are 2.5 %.
static func shown(one: Dictionary, value: String) -> String:
    if one.get("kind") == "bool":
        return "on" if is_on(one, value) else "off"
    var per := _per(one)
    if per == 1 or not value.is_valid_int():
        return value
    if value.to_int() % per == 0:
        return str(value.to_int() / per)
    return String.num(value.to_int() / float(per), 2)


## The stored value for what an admin typed. What is no number goes to the engine as it is,
## which says no in words.
static func stored(one: Dictionary, typed: String) -> String:
    if one.get("long") == true:
        return typed
    var text := typed.strip_edges()
    var per := _per(one)
    if per == 1 or not text.is_valid_float():
        return text
    return str(roundi(text.to_float() * per))


static func _per(one: Dictionary) -> int:
    var per = one.get("per")
    return maxi(1, int(per)) if per is float or per is int else 1


# --- the wire ---

func _ask(method: int, route: String, body: String, answer: Callable) -> void:
    var session := _session
    send.call(method, route, body, func(status: int, text: String) -> void:
        # Before the check of the login too: a late 401 is not about the login of now.
        if session != _session:
            return
        Auth.check_response(status)
        # And after it: a 401 of now logs him out, and nothing of this is left.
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
        answer.call(status if result == HTTPRequest.RESULT_SUCCESS else 0, bytes.get_string_from_utf8()))
    if http.request(Auth.api_base + route, Auth.auth_headers(), method, body) != OK:
        http.queue_free()
        # Later, as an answer would come: the caller is not done yet.
        answer.call_deferred(0, "")
