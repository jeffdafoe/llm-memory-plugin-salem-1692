extends SceneTree

## Headless harness for the rules of the chymist's tray (LLM-1702), tray.gd.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/tray_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Tray = preload("res://scripts/tray.gd")

const TESTS := [
    "_test_the_start",
    "_test_what_fits",
    "_test_a_full_line_goes",
    "_test_a_row_and_a_column_at_once",
    "_test_an_empty_tray_takes_it_anywhere",
    "_test_the_skull",
    "_test_the_crucible",
    "_test_all_bright_is_won",
    "_test_the_deal",
    "_test_kept_and_taken_up",
    "_test_what_is_not_a_tray",
    "_test_harder_and_harder",
]

var _checks := 0
var _failures := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    var listed := {}
    for t in TESTS:
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness: %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    for t in TESTS:
        _current = t
        call(t)
    for t in TESTS:
        _check("harness: %s ran to completion" % t, _completed.has(t), true)
    print("\n[tray_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[tray_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


static func _tile(sign_of: int, colour: int) -> int:
    return sign_of * Tray.COLOURS + colour


func _test_the_start() -> void:
    var tray := Tray.new(1, 5)
    _check("a blank in the middle", [tray.count(), tray.tiles[Tray.MIDDLE]], [1, Tray.BLANK])
    _check("its square is bright, the others not", tray.dark(), Tray.CELLS - 1)
    _check("beside a corner", Tray.beside(0), [1, 9] as Array[int])
    _check("beside the last one", Tray.beside(71), [62, 70] as Array[int])
    _check("beside the end of a row", Tray.beside(17), [8, 26, 16] as Array[int])
    _done()


func _test_what_fits() -> void:
    var tray := Tray.new(6, 5)
    tray.next = _tile(0, 0)
    _check("by itself", tray.why(0), Tray.Why.ALONE)
    _check("on another", tray.why(Tray.MIDDLE), Tray.Why.TAKEN)
    _check("beside the blank: four places", tray.places(), [31, 39, 41, 49] as Array[int])
    _check("laid", tray.lay(41) != null, true)
    _check("bright now", [tray.bright[41], tray.dark()], [1, Tray.CELLS - 2])
    tray.next = _tile(1, 1)
    _check("neither colour nor sign", [tray.why(42), tray.clashes(42)], [Tray.Why.CLASH, [41] as Array[int]])
    _check("and it is not laid", [tray.lay(42) == null, tray.tiles[42], tray.next], [true, Tray.NONE, _tile(1, 1)])
    tray.next = _tile(1, 0)
    _check("the same colour", tray.lay(42) != null, true)
    tray.next = _tile(1, 4)
    _check("the same sign", tray.lay(43) != null, true)
    # 33 touches 42 below it, and 34 beside it once that is there.
    tray.next = _tile(3, 0)
    tray.tiles[34] = _tile(5, 5)
    _check("it must match every one", [tray.why(33), tray.clashes(33)], [Tray.Why.CLASH, [34] as Array[int]])
    tray.next = Tray.BLANK
    _check("the blank fits there", tray.why(33), Tray.Why.OK)
    _done()


func _test_a_full_line_goes() -> void:
    var tray := Tray.new(1, 5)
    for cell in range(36, 44):
        tray.tiles[cell] = Tray.BLANK
    tray.next = _tile(2, 2)
    var done := tray.lay(44)
    _check("nine tiles went", done.cleared.size(), 9)
    _check("it says which", done.cleared[44], _tile(2, 2))
    _check("the row is empty and its last square bright", [tray.count(), tray.bright[44]], [0, 1])
    _done()


func _test_a_row_and_a_column_at_once() -> void:
    var tray := Tray.new(1, 5)
    for cell in range(36, 45):
        tray.tiles[cell] = Tray.BLANK
    for y in Tray.ROWS:
        tray.tiles[y * Tray.COLS + 2] = Tray.BLANK
    tray.tiles[38] = Tray.NONE
    tray.next = Tray.BLANK
    _check("the crossing counts once", tray.lay(38).cleared.size(), Tray.COLS + Tray.ROWS - 1)
    _check("nothing is left", tray.count(), 0)
    _done()


func _test_an_empty_tray_takes_it_anywhere() -> void:
    var tray := Tray.new(1, 5)
    tray.tiles.fill(Tray.NONE)
    tray.next = _tile(1, 1)
    _check("every square", tray.places().size(), Tray.CELLS)
    tray.next = Tray.SKULL
    _check("but not the skull", tray.places().size(), 0)
    _done()


func _test_the_skull() -> void:
    var tray := Tray.new(1, 5)
    tray.crucible = 2
    tray.next = Tray.SKULL
    _check("not on an empty square", tray.why(0), Tray.Why.EMPTY)
    var done := tray.lay(Tray.MIDDLE)
    _check("the tile is gone", [done.taken, tray.count()], [Tray.BLANK, 0])
    _check("its square stays bright", tray.bright[Tray.MIDDLE], 1)
    _check("it cools the crucible too", tray.crucible, 1)
    _done()


func _test_the_crucible() -> void:
    var tray := Tray.new(1, 5)
    for i in 3:
        tray.melt()
    _check("it holds three", [tray.crucible, tray.state], [3, Tray.State.ON])
    tray.next = Tray.BLANK
    tray.lay(41)
    _check("a tile laid cools it", tray.crucible, 2)
    tray.melt()
    tray.melt()
    _check("one more cracks it", tray.state, Tray.State.CRACKED)
    _check("then nothing goes any more", [tray.why(42), tray.lay(42) == null], [Tray.Why.OVER, true])
    var used := tray.used
    tray.melt()
    _check("nor into the crucible", tray.used, used)
    _done()


func _test_all_bright_is_won() -> void:
    var tray := Tray.new(1, 5)
    tray.bright.fill(1)
    tray.bright[41] = 0
    tray.next = Tray.BLANK
    tray.lay(41)
    _check("won", [tray.state, tray.dark()], [Tray.State.WON, 0])
    _done()


func _test_the_deal() -> void:
    for level in range(1, Tray.TRAYS.size() + 1):
        var tray := Tray.new(level, 77)
        var seen := {}
        var wrong := 0
        for i in 3000:
            var tile := tray._deal()
            seen[tile] = true
            if tile != Tray.SKULL and not tray._is_tile(tile):
                wrong += 1
        _check("tray %d deals only its own" % level, wrong, 0)
        _check("tray %d deals all of them, and no skull yet" % level, seen.size(), tray.signs() * tray.colours() + 1)
        tray.tiles.fill(Tray.BLANK)
        _check("tray %d has skulls later" % level, range(300).any(func(_i: int) -> bool: return tray._deal() == Tray.SKULL), true)
    _check("the same seed, the same tiles", Tray.new(3, 9).next, Tray.new(3, 9).next)
    _done()


func _test_kept_and_taken_up() -> void:
    var tray := Tray.new(4, 5)
    for i in 25:
        var places := tray.places()
        if places.is_empty():
            if tray.crucible < Tray.COALS:
                tray.melt()
        else:
            tray.lay(places[0])
    var again = Tray.carry_on(JSON.parse_string(JSON.stringify(tray.save())))
    _check("it is the same tray", again.save(), tray.save())
    _check("and can be played on", again.state, Tray.State.ON)
    _done()


func _test_what_is_not_a_tray() -> void:
    var good := Tray.new(1, 5).save()
    var bad := [null, 7, {}, []]
    for change: Array in [["level", 0], ["level", 99], ["level", "1"], ["crucible", 4], ["crucible", -1], ["next", -1], ["next", 38],
            ["next", _tile(5, 5)], ["used", -2], ["tiles", []], ["bright", "x"], ["tiles", range(100, 172)]]:
        var one: Dictionary = good.duplicate(true)
        one[change[0]] = change[1]
        bad.append(one)
    var skull: Dictionary = good.duplicate(true)
    skull["tiles"][3] = Tray.SKULL
    bad.append(skull)
    var done: Dictionary = good.duplicate(true)
    done["bright"].fill(1)
    bad.append(done)
    for data in bad:
        _check("refused: %s" % str(data).left(60), Tray.carry_on(data) == null, true)
    _check("the good one is taken", Tray.carry_on(good) != null, true)
    _done()


## A player who lays each tile where it first fits: often enough on the first tray, hardly ever
## on the last. Laying without a thought must not do.
func _test_harder_and_harder() -> void:
    var won: Array[int] = []
    for level: int in [1, Tray.TRAYS.size()]:
        var wins := 0
        for game in 25:
            var tray := Tray.new(level, 1000 + game)
            var pick := RandomNumberGenerator.new()
            pick.seed = game
            while tray.state == Tray.State.ON and tray.used < 700:
                var places := tray.places()
                if places.is_empty():
                    tray.melt()
                else:
                    tray.lay(places[pick.randi_range(0, places.size() - 1)])
            if tray.state == Tray.State.WON:
                wins += 1
        won.append(wins)
    _check("the first tray can be won by luck (%d of 25)" % won[0], won[0] >= 8, true)
    _check("the last one cannot (%d of 25)" % won[1], won[1] <= 2, true)
    _done()
