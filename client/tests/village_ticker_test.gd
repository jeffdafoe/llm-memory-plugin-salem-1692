extends SceneTree

## Headless harness for the ticker's broken-things band (LLM-654) in
## client/scripts/village_ticker.gd: the world read's `damaged` lines are
## parsed, shown AHEAD of the atmosphere in one band, cleared when mended, and a
## mended well with no atmosphere blanks the band instead of leaving the stale
## line scrolling.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/village_ticker_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The ticker is instantiated off-tree via .new() so _ready() never fires; the
## tests hand it only the nodes the path under test touches.

const TESTS := [
    "_test_band_composition",
    "_test_world_read_parses_damaged",
    "_test_world_read_parses_court",
    "_test_mended_with_no_atmosphere_blanks_the_band",
    "_test_build_info_reads_and_compares",
    "_test_stale_build_leads_the_band",
    "_test_mended_ahead_of_the_screen_is_cut",
    "_test_mended_last_entry_keeps_its_visible_separator",
    "_test_empty_pass_ends_at_once",
    "_test_the_measured_edge_is_the_drawn_edge",
    "_test_changed_text_ahead_of_the_screen",
    "_test_new_lines_wait_for_the_next_pass",
    "_test_outdated_pending_line_is_dropped",
]

const SEP := "   ~   "
const WELL := "The windlass at the Well by the Mill is down."
const RAILS := "Rails have come down on the fence by the Mansion."
const SIGN := "The arms of the signpost by the Inn hang crooked."
const MIST := "Mist on the green."

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    await _run_all()
    _check_all_tests_ran()
    print("\n[village_ticker_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[village_ticker_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        await call(t)


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _ticker():
    return load("res://scripts/village_ticker.gd").new()


func _news_line(t) -> String:
    return SEP.join(t._news.map(func(entry): return entry.text))


func _body(dict: Dictionary) -> PackedByteArray:
    return JSON.stringify(dict).to_utf8_buffer()


func _test_band_composition() -> void:
    var t = _ticker()
    t._atmosphere_line = "Mist on the green."
    _check("atmosphere alone", t._band_line(), "Mist on the green.")
    t._news.assign([{"id": "w1", "text": "The windlass at the Well by the Mill is down."}])
    _check("broken things lead the atmosphere", t._band_line(),
        "The windlass at the Well by the Mill is down.   ~   Mist on the green.")
    t._atmosphere_line = ""
    _check("broken things alone", t._band_line(), "The windlass at the Well by the Mill is down.")
    t.free()
    _done()


## A firing alarm owns the band, so _refresh_band returns before touching the
## label or timer — which lets the parse be checked off-tree.
func _test_world_read_parses_damaged() -> void:
    var t = _ticker()
    t._alarm_line = "*** ENGINE ALARM ***"
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({
        "atmosphere": "Mist on the green.",
        "damaged": [
            {"object_id": "w1", "text": "The windlass at the Well by the Mill is down."},
            {"object_id": "bad", "text": 5},
        ],
    }))
    _check("damaged line parsed, bad entry skipped", _news_line(t), "The windlass at the Well by the Mill is down.")
    _check("atmosphere kept", t._atmosphere_line, "Mist on the green.")
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({"atmosphere": "Mist on the green."}))
    _check("a mended well clears the line", _news_line(t), "")
    t.free()
    _done()


## LLM-706: the court's notices follow the broken things in the same news line,
## and clear when the world read stops carrying them.
func _test_world_read_parses_court() -> void:
    var t = _ticker()
    t._alarm_line = "*** ENGINE ALARM ***"
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({
        "damaged": [{"object_id": "w1", "text": "The windlass at the Well by the Mill is down."}],
        "court": [
            {"case_id": "case-1", "text": "A matter concerning Josiah Thorne goes before the magistrates in Salem Town at noon on 24 October."},
            {"case_id": "bad", "text": null},
        ],
    }))
    _check("court line follows the broken things", _news_line(t),
        "The windlass at the Well by the Mill is down.   ~   A matter concerning Josiah Thorne goes before the magistrates in Salem Town at noon on 24 October.")
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({"court": [
        {"case_id": "case-1", "text": "The magistrates in Salem Town have ruled on the matter concerning Josiah Thorne. They found no case. The matter is closed."},
    ]}))
    _check("court line alone", _news_line(t),
        "The magistrates in Salem Town have ruled on the matter concerning Josiah Thorne. They found no case. The matter is closed.")
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({}))
    _check("an expired ruling clears the line", _news_line(t), "")
    t.free()
    _done()


func _test_mended_with_no_atmosphere_blanks_the_band() -> void:
    var t = _ticker()
    var label := Label.new()
    var timer := Timer.new()
    t._label = label
    t._repeat_timer = timer
    t._active_line = "The windlass at the Well by the Mill is down."
    label.text = t._active_line
    t._refresh_band()
    _check("band blanked", t._active_line, "")
    _check("label cleared", label.text, "")
    label.free()
    timer.free()
    t.free()
    _done()


## LLM-740: the deploy-stamped file is read trimmed; a missing or empty one is
## a local build. Only two known, different builds are stale.
func _test_build_info_reads_and_compares() -> void:
    var info = load("res://scripts/build_info.gd")
    var path := "user://build_info_test.txt"
    _check("missing file is dev", info.read("user://no_such_build_info.txt"), "dev")
    var file := FileAccess.open(path, FileAccess.WRITE)
    file.store_string("00aa2b90\n")
    file.close()
    _check("stamped file read trimmed", info.read(path), "00aa2b90")
    file = FileAccess.open(path, FileAccess.WRITE)
    file.close()
    _check("empty file is dev", info.read(path), "dev")
    DirAccess.remove_absolute(path)
    _check("different builds are stale", info.is_stale("00aa2b90", "d39271bc"), true)
    _check("same build is not stale", info.is_stale("00aa2b90", "00aa2b90"), false)
    _check("local client is never stale", info.is_stale("dev", "d39271bc"), false)
    _check("local engine is never stale", info.is_stale("00aa2b90", ""), false)
    _check("unset client is never stale", info.is_stale("", "d39271bc"), false)
    _done()


## A world read from a newer engine puts the reload notice ahead of the news;
## the same build clears it. (Alarm set so the parse is checked off-tree.)
func _test_stale_build_leads_the_band() -> void:
    var t = _ticker()
    t._alarm_line = "*** ENGINE ALARM ***"
    t._client_build = "00aa2b90"
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({
        "build": "d39271bc",
        "atmosphere": "Mist on the green.",
        "damaged": [{"object_id": "w1", "text": "The windlass at the Well by the Mill is down."}],
    }))
    _check("stale notice leads the band", t._band_line(),
        t.STALE_TEXT + "   ~   The windlass at the Well by the Mill is down.   ~   Mist on the green.")
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({"build": "00aa2b90", "atmosphere": "Mist on the green."}))
    _check("same build clears the notice", t._band_line(), "Mist on the green.")
    t._on_world_state_completed(0, 200, PackedStringArray(), _body({"build": 7, "atmosphere": "Mist on the green."}))
    _check("a non-string build is ignored", t._stale_line, "")
    t.free()
    _done()


## A ticker in the tree (its label measures text), with a pass running over
## the world read `dict`. Without an await, _process moves nothing.
func _running(dict: Dictionary):
    var t = _ticker()
    root.add_child(t)
    _read(t, dict)
    return t


func _read(t, dict: Dictionary) -> void:
    t._on_world_state_completed(0, 200, PackedStringArray(), _body(dict))


func _width(t, text: String) -> float:
    var font: Font = t._label.get_theme_font("font")
    return font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, t._label.get_theme_font_size("font_size")).x


## Scroll the pass on until `shown` has just come onto the screen, and `more`
## pixels of what follows it.
func _scroll_past(t, shown: String, more: float) -> void:
    t._label_x = t.size.x - _width(t, shown) - more
    t._label.position.x = t._label_x


## LLM-1670: mended while the pass runs. Ahead of the screen it is cut with one
## separator; on the screen, or partly, it stays. The label never moves.
func _test_mended_ahead_of_the_screen_is_cut() -> void:
    var well := {"object_id": "w1", "text": WELL}
    var rails := {"object_id": "r1", "text": RAILS}
    var sign := {"object_id": "s1", "text": SIGN}
    var t = _running({"atmosphere": MIST, "damaged": [well, rails, sign]})
    _check("the pass runs", [t._scrolling, t._label.text], [true, SEP.join([WELL, RAILS, SIGN, MIST])])

    # A few pixels of the rails line are on the screen.
    _scroll_past(t, WELL + SEP, 5.0)
    var x: float = t._label_x
    _read(t, {"atmosphere": MIST, "damaged": [well, rails]})
    _check("ahead of the screen: cut", t._label.text, SEP.join([WELL, RAILS, MIST]))
    _check("the label stays where it was", [t._label_x, t._label.position.x], [x, x])
    _check("the pass ends with the shorter text", t._label_width, t._label.size.x)
    _check("nothing waits: the pass is up to date", t._pending_line, "")

    _read(t, {"atmosphere": MIST, "damaged": []})
    _check("on the screen: both stay", t._label.text, SEP.join([WELL, RAILS, MIST]))
    _check("the label still stays", [t._label_x, t._label.position.x], [x, x])
    _check("they are gone from the next pass", t._pending_line, MIST)
    t._on_scroll_finished()
    _check("the next pass", t._label.text, MIST)
    t.free()
    _done()


## No atmosphere, and the last entry is mended while the separator before it is
## on the screen: the separator stays, the entry does not come.
func _test_mended_last_entry_keeps_its_visible_separator() -> void:
    var well := {"object_id": "w1", "text": WELL}
    var t = _running({"damaged": [well, {"object_id": "r1", "text": RAILS}]})
    _scroll_past(t, WELL, 5.0)
    _read(t, {"damaged": [well]})
    _check("the separator on the screen stays", t._label.text, WELL + SEP)
    _check("the next pass has none", t._pending_line, WELL)
    t.free()

    t = _running({"damaged": [well, {"object_id": "r1", "text": RAILS}]})
    _scroll_past(t, "", 5.0)
    _read(t, {"damaged": [well]})
    _check("a separator ahead of the screen goes too", t._label.text, WELL)
    t.free()
    _done()


## The only line is mended before it comes on, while another thing broke: the
## new line must not wait behind an empty pass.
func _test_empty_pass_ends_at_once() -> void:
    var t = _running({"damaged": [{"object_id": "w1", "text": WELL}]})
    _read(t, {"damaged": [{"object_id": "r1", "text": RAILS}]})
    _check("the new line runs now", [t._scrolling, t._label.text, t._pending_line], [true, RAILS, ""])
    _check("from the right edge", t._label_x, t.size.x + t.SIDE_PADDING)
    t.free()
    _done()


## _is_on_screen measures with the font and the band's width; the player sees
## the label's own glyphs, clipped by _clip. After layout the two agree.
func _test_the_measured_edge_is_the_drawn_edge() -> void:
    var t = _running({"atmosphere": MIST, "damaged": [{"object_id": "w1", "text": WELL}, {"object_id": "r1", "text": RAILS}]})
    await process_frame
    await process_frame
    var clip: Rect2 = t._clip.get_global_rect()
    _check("the band is laid out", clip.size.x > 100.0, true)
    var before := WELL + SEP
    for step in [[-1.5, false], [1.5, true]]:
        _scroll_past(t, before, step[0])
        var drawn: float = t._label.get_global_rect().position.x + t._label.get_character_bounds(before.length()).position.x
        _check("%s px: the first letter is drawn inside the clip" % step[0], drawn < clip.end.x, step[1])
        _check("%s px: measured the same" % step[0], t._is_on_screen(before), step[1])
    t.free()
    _done()


## Several sites told in one line under one id: when one of the others is
## mended the line changes its text, and takes it if it is still ahead.
func _test_changed_text_ahead_of_the_screen() -> void:
    var two := "Rails have come down in two places on the fence by the Mansion."
    var well := {"object_id": "w1", "text": WELL}
    var t = _running({"atmosphere": MIST, "damaged": [well, {"object_id": "r1", "text": two}]})
    _scroll_past(t, WELL, 0.0)
    _read(t, {"atmosphere": MIST, "damaged": [well, {"object_id": "r1", "text": RAILS}]})
    _check("ahead of the screen: the new text", t._label.text, SEP.join([WELL, RAILS, MIST]))
    _scroll_past(t, WELL + SEP, 5.0)
    _read(t, {"atmosphere": MIST, "damaged": [well, {"object_id": "r1", "text": two}]})
    _check("on the screen: the old text", t._label.text, SEP.join([WELL, RAILS, MIST]))
    t.free()
    _done()


## New damage, a changed court line and a new atmosphere come with the next
## pass, also when a mended entry is cut by the same read.
func _test_new_lines_wait_for_the_next_pass() -> void:
    var t = _running({
        "atmosphere": MIST,
        "damaged": [{"object_id": "w1", "text": WELL}, {"object_id": "r1", "text": RAILS}],
        "court": [{"case_id": "c1", "text": "The case is heard at noon."}],
    })
    _scroll_past(t, WELL, 0.0)
    _read(t, {
        "atmosphere": "Rain at last.",
        "damaged": [{"object_id": "s1", "text": SIGN}, {"object_id": "w1", "text": WELL}],
        "court": [{"case_id": "c1", "text": "The matter is closed."}],
    })
    _check("only the mended line leaves", t._label.text, SEP.join([WELL, "The case is heard at noon.", MIST]))
    _check("the rest waits", t._pending_line, SEP.join([SIGN, WELL, "The matter is closed.", "Rain at last."]))
    t.free()
    _done()


## Broken and mended again during one pass: the line queued in between is
## outdated and must not follow.
func _test_outdated_pending_line_is_dropped() -> void:
    var t = _running({"atmosphere": MIST})
    _read(t, {"atmosphere": MIST, "damaged": [{"object_id": "w1", "text": WELL}]})
    _check("the break waits for the next pass", t._pending_line, WELL + SEP + MIST)
    _read(t, {"atmosphere": MIST})
    _check("mended before that: nothing waits", t._pending_line, "")
    t.free()
    _done()
