extends SceneTree

## Headless harness for LLM-1401: the talk keyboard's autocorrect picks the
## word a player meant, leaves known words and the game's names alone, and
## keeps the typed capitals.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/talk_autocorrect_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const AutocorrectScript = preload("res://scripts/talk_autocorrect.gd")
const TalkKeyboardScript = preload("res://scripts/talk_keyboard.gd")

const TESTS := [
    "_test_word_list_loads",
    "_test_jeffs_line",
    "_test_common_typos",
    "_test_known_words_are_left",
    "_test_short_words",
    "_test_game_names",
    "_test_capitals",
    "_test_kept_words",
    "_test_neighbor_keys_cost_less",
    "_test_cost_at_the_limit",
    "_test_speed",
]

var _ac = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _ac = AutocorrectScript.new(TalkKeyboardScript.key_neighbors())
    var started := Time.get_ticks_msec()
    _ac.load_words()
    print("[talk_autocorrect_test] word list loaded in %d ms" % (Time.get_ticks_msec() - started))
    _check_test_list()
    for t in TESTS:
        _current = t
        _ac.set_game_words([])
        await call(t)
    _check_all_tests_ran()
    print("\n[talk_autocorrect_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[talk_autocorrect_test] ALL PASS")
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


## What the player gets for `typed`: the correction, or the word itself.
func _fixed(typed: String) -> String:
    var fix: String = _ac.correct(typed)
    return typed if fix.is_empty() else fix


func _test_word_list_loads() -> void:
    _check("the bundled list loads", _ac.is_loaded(), true)
    _check("a common word is known", _ac.is_known("anything"), true)
    _check("a possessive is known through its stem", _ac.is_known("smith's"), true)
    _check("a typo is not known", _ac.is_known("anytjin"), false)
    _done()


func _test_jeffs_line() -> void:
    var out := []
    for word in "Do yu have anytjin to eat".split(" "):
        out.append(_fixed(word))
    _check("Jeff's line at the General Store", " ".join(out), "Do you have anything to eat")
    _done()


func _test_common_typos() -> void:
    var cases := {
        "teh": "the", "hte": "the", "adn": "and", "taht": "that", "wiht": "with",
        "becuase": "because", "recieve": "receive", "freind": "friend",
        "dont": "don't", "didnt": "didn't", "doesnt": "doesn't", "youre": "you're",
        "hapy": "happy", "tommorow": "tomorrow", "beleive": "believe",
        "wierd": "weird", "untill": "until", "goverment": "government",
        "thier": "their", "waht": "what", "whta": "what", "knwo": "know",
        "becasue": "because", "somethign": "something", "pleese": "please",
        "thnaks": "thanks", "helo": "hello", "breda": "bread", "monye": "money",
        "wnat": "want", "bery": "very", "ehat": "what", "hpw": "how",
        "porrige": "porridge", "chese": "cheese", "anythin": "anything",
    }
    for typed in cases:
        _check("typo %s" % typed, _fixed(typed), cases[typed])
    _done()


func _test_known_words_are_left() -> void:
    for word in ["ten", "thee", "thou", "ye", "tankard", "pewter", "constable",
            "magistrate", "thatch", "colour", "color", "okay", "ok", "porridge", "ale",
            "cant", "wont"]:
        _check("known word %s is left" % word, _ac.correct(word), "")
    _done()


func _test_short_words() -> void:
    for word in ["a", "I", "to", "at", "it", "of", "on", "me", "x", "q"]:
        _check("short word %s is left" % word, _ac.correct(word), "")
    _check("one-letter typo is left", _ac.correct("z"), "")
    _check("im takes the apostrophe and a capital I", _fixed("im"), "I'm")
    _done()


func _test_game_names() -> void:
    _ac.set_game_words(["Ezekiel Crane", "Prudence Ward", "General Store", "bowl of stew", "Jacobsen's Mill"])
    _check("a villager's name is left", _ac.correct("Ezekiel"), "")
    _check("a lowercase name is left", _ac.correct("prudence"), "")
    _check("a name's possessive is left", _ac.correct("Ezekiel's"), "")
    _check("a mistyped name is corrected to the name", _fixed("Ezekeil"), "Ezekiel")
    _check("a mistyped name in lowercase takes the name's capital", _fixed("ezekeil"), "Ezekiel")
    _check("a mistyped name's possessive keeps its 's", _fixed("Ezekeil's"), "Ezekiel's")
    _check("a place word is known", _ac.correct("Jacobsen"), "")
    _ac.set_game_words([])
    _check("without the game's words the name is not known", _ac.is_known("Jacobsen"), false)
    _done()


func _test_capitals() -> void:
    _check("first capital stays", _fixed("Teh"), "The")
    _check("all capitals stay", _fixed("TEH"), "THE")
    _check("lowercase stays", _fixed("teh"), "the")
    _done()


func _test_kept_words() -> void:
    _check("a kept word is left", _ac.correct("yu", {"yu": true}), "")
    _check("kept is by lowercase", _ac.correct("Yu", {"yu": true}), "")
    _done()


func _test_neighbor_keys_cost_less() -> void:
    _check("a neighbour key costs less", _ac.distance("anytjing", "anything") < _ac.distance("anytxing", "anything"), true)
    _check("a swap costs less than two changes", _ac.distance("teh", "the") < 2.0, true)
    _check("a missed double costs less", _ac.distance("hapy", "happy") < _ac.distance("hapy", "hazpy"), true)
    _done()


## A cost that lands exactly on the limit is allowed: "abcd" -> "abdcx" is a
## swap and an added letter, 1.6, the limit for a 4-letter word.
func _test_cost_at_the_limit() -> void:
    var small = AutocorrectScript.new(TalkKeyboardScript.key_neighbors())
    small.set_words(PackedStringArray(["abdcx"]))
    _check("swap + insert", small.distance("abcd", "abdcx"), 1.6)
    _check("a word at exactly the limit is found", small.correct("abcd"), "abdcx")
    var three = AutocorrectScript.new(TalkKeyboardScript.key_neighbors())
    three.set_words(PackedStringArray(["xzwfjz"]))
    _check("three neighbour keys (1.8) are found", three.correct("xzqdhz"), "xzwfjz")
    _done()


## One correction must stay well inside a frame on a phone; the strip runs
## one after every key.
func _test_speed() -> void:
    var words := ["anytjin", "becuase", "somethign", "porrige", "yu", "qwzx", "tommorow", "xyzzyq"]
    var started := Time.get_ticks_usec()
    for w in words:
        _ac.correct(w)
    var each_ms := (Time.get_ticks_usec() - started) / 1000.0 / words.size()
    print("[talk_autocorrect_test] %.2f ms a correction" % each_ms)
    _check("a correction takes under 15 ms here", each_ms < 15.0, true)
    _done()
