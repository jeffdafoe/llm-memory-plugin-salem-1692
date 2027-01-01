extends SceneTree

## Headless harness for the rules of the night watch (LLM-1622), night_watch.gd: the
## ways through the maze, the pieces, the animals, waves and acorns, and putting a watch
## away. It plays whole watches; nothing is drawn.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/night_watch_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Watch = preload("res://scripts/night_watch.gd")
const Why = Watch.Why
const Run = Watch.Run
const Ground = Watch.Ground
const Trick = Watch.Trick

const TESTS := [
    "_test_the_first_watch_is_for_beginners",
    "_test_fields_and_tables_are_sound",
    "_test_unknown_names_make_no_watch",
    "_test_open_field_is_walked_straight",
    "_test_last_way_is_never_closed",
    "_test_no_gap_in_the_woods_is_walled_off",
    "_test_each_wave_comes_out_where_it_was_seen",
    "_test_slanting_wall_is_a_wall",
    "_test_nothing_is_built_in_woods_or_corn",
    "_test_nothing_is_built_on_an_animal",
    "_test_nobody_is_shut_in",
    "_test_nobody_is_cut_off_behind",
    "_test_duck_does_not_shut_in_a_deer",
    "_test_in_a_jump_nothing_turns_it",
    "_test_nobody_is_shut_in_during_a_jump",
    "_test_selling_opens_the_way",
    "_test_deer_jump_one_piece_and_not_two",
    "_test_deer_jump_only_pieces",
    "_test_deer_jumps_right_into_the_corn",
    "_test_crows_do_not_mind_the_maze",
    "_test_building_and_selling_at_random",
    "_test_apple_makes_the_wish_smaller",
    "_test_apples_do_not_hold_an_animal_for_good",
    "_test_apple_for_one_who_left",
    "_test_smoke_slows_and_does_not_add_up",
    "_test_dog_chases_it_back",
    "_test_dog_goes_anywhere",
    "_test_dog_goes_round_the_pieces",
    "_test_dog_leaves_a_shut_in_deer_alone",
    "_test_dog_waits_where_the_deer_lands",
    "_test_dog_is_not_shut_in",
    "_test_dog_takes_another_way_when_one_is_closed",
    "_test_dogs_do_not_hold_an_animal_for_good",
    "_test_chased_to_the_woods_it_waits_there",
    "_test_chased_it_runs",
    "_test_chased_it_does_not_run_through_the_corn",
    "_test_duck_goes_for_the_largest",
    "_test_duck_sits_down_on_the_way",
    "_test_duck_sits_down_in_front_of_somebody",
    "_test_sitting_duck_gets_up_when_sold",
    "_test_second_duck_and_louder_duck",
    "_test_raccoon_takes_the_apples",
    "_test_raccoon_plays_one_trick",
    "_test_raccoon_that_is_startled_gets_nothing",
    "_test_raccoon_and_a_piece_that_is_sold",
    "_test_a_tipped_pot",
    "_test_groundhog_goes_under_a_wall",
    "_test_groundhog_finds_its_place",
    "_test_groundhog_plans_with_one_tunnel",
    "_test_groundhog_is_not_shut_in_from_below",
    "_test_groundhog_walks_where_digging_saves_little",
    "_test_groundhog_under_the_ground_is_safe",
    "_test_groundhog_that_is_startled_stays_on_this_side",
    "_test_the_watches_of_other_days",
    "_test_scarecrow_startles_each_of_them_once",
    "_test_a_row_of_scarecrows_is_passed",
    "_test_scarecrow_does_not_reach_under_the_ground",
    "_test_moses_fires_when_he_is_told",
    "_test_an_upgrade_takes_time",
    "_test_an_upgrade_calls_them_home",
    "_test_no_second_moses_out_of_saved_data",
    "_test_acorns_pay_for_pieces",
    "_test_a_choice_at_the_start_and_pay_for_each_wave",
    "_test_waves_come_and_can_be_called",
    "_test_each_wave_wishes_for_more",
    "_test_corn_runs_out",
    "_test_same_seed_same_watch",
    "_test_long_pause_loses_no_corn",
    "_test_put_away_and_carry_on",
    "_test_put_away_before_two_gaps",
    "_test_put_away_only_at_rest",
    "_test_bad_data_makes_no_watch",
    "_test_a_maze_holds_more_than_a_row",
    "_test_a_pot_among_boys_holds_more_rabbits_than_a_boy",
    "_test_short_watch_needs_pieces",
    "_test_short_watch_can_be_won",
]

var _checks := 0
var _failures := 0
var _current := ""
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    for t in TESTS:
        _current = t
        call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[night_watch_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[night_watch_test] ALL PASS")
        quit(0)
    else:
        quit(1)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## Every _test_ method is listed in TESTS once, and every name has a method.
func _check_test_list() -> void:
    var methods := {}
    for m in get_method_list():
        var n: String = m["name"]
        if n.begins_with("_test_"):
            methods[n] = true
    var seen := {}
    for t in TESTS:
        _check("harness — %s is a method" % t, methods.has(t), true)
        _check("harness — %s listed once" % t, seen.has(t), false)
        seen[t] = true
    for n in methods:
        _check("harness — %s is in TESTS" % n, seen.has(n), true)


# --- Helpers -----------------------------------------------------------------


## A watch with acorns to spare, in which no wave comes by itself.
func _watch(rng_seed := 1622) -> Watch:
    var w: Watch = Watch.start("corn", "short", rng_seed)
    w.acorns = 100000
    return w


func _cell(w: Watch, x: int, y: int) -> int:
    return y * w.cols + x


## An animal that has just come out of the woods in this row.
func _animal(w: Watch, kind: String, y := 5) -> Watch.Animal:
    var a: Watch.Animal = w._come_out(kind)
    a.cell = _cell(w, 0, y)
    a.pos = w.middle(a.cell)
    a.land = w.middle(_cell(w, w.cols - 1, y))
    return a


## An animal standing on this cell.
func _animal_at(w: Watch, kind: String, x: int, y: int) -> Watch.Animal:
    var a := _animal(w, kind)
    a.cell = _cell(w, x, y)
    a.pos = w.middle(a.cell)
    return a


## A wall across the whole field at column x, but for the rows in `gaps`. Answers how
## many pieces were refused.
func _wall(w: Watch, x: int, gaps: Array) -> int:
    var refused := 0
    for y in range(1, w.rows - 1):
        if not gaps.has(y) and w.place("apples", _cell(w, x, y)) != Why.OK:
            refused += 1
    return refused


## Takes away the throwers' apples, for tests that only want walls.
func _only_walls(w: Watch) -> void:
    for p in w.pieces:
        p.wait = INF


func _step_for(w: Watch, seconds: float) -> void:
    for i in roundi(seconds / Watch.STEP):
        w.step()


## Seconds until the animal is out of the game, or -1 if it still is not after `limit`.
func _time_out(w: Watch, a: Watch.Animal, limit := 120.0) -> float:
    var t := 0.0
    while t < limit:
        w.step()
        t += Watch.STEP
        if a.gone:
            return t
    return -1.0


## Steps until `is_so` holds. A fault that keeps it from ever holding is a failed check,
## not a test run that hangs.
func _until(w: Watch, what: String, is_so: Callable, limit := 120.0) -> bool:
    for i in roundi(limit / Watch.STEP):
        if is_so.call():
            return true
        w.step()
    _check("%s, within %d s" % [what, roundi(limit)], is_so.call(), true)
    return is_so.call()


## How deep a dog or duck is in the cell of a piece that is not its own, in cells.
func _depth_in_a_piece(w: Watch, p: Watch.Piece, r: Watch.Runner) -> float:
    var c := w.cell_at(r.pos)
    if c == p.cell or w.ground[c] == Ground.OPEN:
        return 0.0
    var off := (r.pos - w.middle(c)).abs()
    return 0.5 - maxf(off.x, off.y)


func _count(events: Array[Dictionary], what: String) -> int:
    var n := 0
    for e in events:
        if e["what"] == what:
            n += 1
    return n


# --- Fields and tables -------------------------------------------------------


func _test_fields_and_tables_are_sound() -> void:
    for f: String in Watch.FIELDS:
        var lines: Array = Watch.FIELDS[f]
        for line: String in lines:
            _check("%s — every row is as wide as the first" % f, line.length(), lines[0].length())
        var w: Watch = Watch.start(f, "short", 1)
        _check("%s — has woods" % f, w.woods.is_empty(), false)
        _check("%s — has corn" % f, w.corn.is_empty(), false)
        var in_gaps: Array[int] = []
        for gap in w.gaps:
            in_gaps.append_array(gap)
        _check("%s — every way out is in one gap" % f, in_gaps, w.woods)
        for c in w.woods:
            _check("%s — a way from the woods" % f, w._map(false, false)[c] < Watch.FAR, true)
        # The dogs depend on it: two places that reach the corn reach each other.
        var open := w.ground.duplicate()
        for c in w.ground.size():
            if not w.corn.has(c):
                w.ground[c] = Ground.WILD
        var from_one: PackedInt32Array = w._distances([w.corn[0]] as Array[int], false)
        _check("%s — the corn is in one piece" % f, w.corn.all(func(c: int) -> bool: return from_one[c] < Watch.FAR), true)
        w.ground = open
    for name: String in Watch.WATCHES:
        for wave: Array in Watch.WATCHES[name]:
            _check("%s — a wave is not empty" % name, wave.is_empty(), false)
            for group: Array in wave:
                _check("%s — knows %s" % [name, group[0]], Watch.ANIMALS.has(group[0]), true)
                _check("%s — some of them" % name, group[1] > 0, true)
    # Each level of a piece has the same numbers as the first, and none is worse.
    for kind: String in Watch.PIECES:
        var levels: Array = Watch.PIECES[kind]
        for i in range(1, levels.size()):
            _check("%s level %d — same fields" % [kind, i], levels[i].keys(), levels[0].keys())
            for key: String in levels[i]:
                var more: float = levels[i][key] - levels[i - 1][key]
                if key == "every" or key == "slows":
                    more = -more  # less is better
                if key != "cost":
                    _check("%s level %d — %s is no worse" % [kind, i, key], more >= 0.0, true)
    _done()


func _test_unknown_names_make_no_watch() -> void:
    _check("unknown field", Watch.start("moon", "short", 1), null)
    _check("unknown watch", Watch.start("corn", "forever", 1), null)
    var w := _watch()
    _check("unknown piece", w.place("cannon", _cell(w, 5, 5)), Why.UNKNOWN)
    _done()


# --- The ways ----------------------------------------------------------------


func _test_open_field_is_walked_straight() -> void:
    var w := _watch()
    var a := _animal(w, "rabbit")
    var t := _time_out(w, a)
    # 21 cells from the middle of the first to the middle of the last.
    _check("a rabbit takes the straight way", absf(t - 21.0 / Watch.ANIMALS["rabbit"]["speed"]) < 0.1, true)
    _check("it ate", a.fed, true)
    _check("one sheaf less", w.sheaves, Watch.SHEAVES - 1)
    _check("it keeps its row", is_equal_approx(a.pos.y, 5.5), true)
    _done()


func _test_last_way_is_never_closed() -> void:
    var w := _watch()
    _check("a wall with a gap is allowed", _wall(w, 8, [3]), 0)
    var before := w.acorns
    _check("the gap is not closed", w.place("apples", _cell(w, 8, 3)), Why.CLOSES)
    _check("a refused piece costs nothing", w.acorns, before)
    _check("and is not there", w.piece_at(_cell(w, 8, 3)), null)
    # Right in front of the woods, and of the corn.
    w = _watch()
    _check("first before the woods", w.place("apples", _cell(w, 1, 4)), Why.OK)
    _check("second before the woods", w.place("apples", _cell(w, 1, 5)), Why.OK)
    _check("not the third", w.place("apples", _cell(w, 1, 6)), Why.CLOSES)
    _check("first before the corn", w.place("apples", _cell(w, 20, 6)), Why.OK)
    _check("second before the corn", w.place("apples", _cell(w, 20, 5)), Why.OK)
    _check("not the third there", w.place("apples", _cell(w, 20, 4)), Why.CLOSES)
    _done()


## Each of the three needs its way, the two where nobody is coming from too.
func _test_no_gap_in_the_woods_is_walled_off() -> void:
    for closed: Array in [[1, 2], [4, 5, 6], [8, 9]]:
        var w := _watch()
        _check("three gaps", w.gaps.map(func(g: PackedInt32Array) -> Array: return Array(g).map(func(c: int) -> int: return c / w.cols)), [[1, 2], [4, 5, 6], [8, 9]])
        var refused := 0
        for y: int in closed:
            if w.place("fence", _cell(w, 1, y)) == Why.CLOSES:
                refused += 1
        _check("the last piece before the gap in rows %s" % [closed], refused, 1)
    _done()


## The first waves out of the middle, each later one out of another gap than the one before it,
## and the last ones out of two. Where they wait is where they come out.
func _test_each_wave_comes_out_where_it_was_seen() -> void:
    var singles := {}
    var pairs := {}
    for rng_seed in 12:
        var w := _watch(rng_seed)
        var before: Array[int] = []
        while w.wave < w.waves_total():
            var seen := w.awaited().duplicate()
            var n := w.wave + 1
            if n <= Watch.MIDDLE_WAVES:
                _check("wave %d comes out of the middle" % n, seen, [1])
            elif n < Watch.TWO_GAPS_FROM:
                _check("wave %d: one gap, and not the same again" % n, [seen.size(), seen == before], [1, false])
                singles[seen[0]] = true
            else:
                _check("wave %d: two gaps" % n, [seen.size(), seen[0] < seen[-1]], [2, true])
                pairs[str(seen)] = true
            before = seen
            var out := {}
            var first_two := 0
            for c in _wave_comes_out(w):
                for gap in w.gaps.size():
                    if w.gaps[gap].has(c):
                        out[gap] = true
                first_two += 1
                # Not only by chance: that leaves a gap empty too seldom for a test to see it.
                if first_two == 2 and seen.size() == 2:
                    _check("wave %d: the first two out of both" % n, out.size(), 2)
            var used := out.keys()
            used.sort()
            _check("wave %d comes out of all of them and of no other" % n, used, seen)
        _check("after the last one nobody waits", w.awaited(), [])
    _check("every gap has its turn", singles.size(), 3)
    _check("and every two", pairs.size(), 3)
    # Somebody's first watch has five waves and never two gaps at once.
    _check("a beginner has one at a time", Watch.WATCHES["first"].size() < Watch.TWO_GAPS_FROM, true)
    _done()


## Sends the next wave and gives the cell where each of them came out. Then they are gone.
func _wave_comes_out(w: Watch) -> Array[int]:
    var cells: Array[int] = []
    w.send_next()
    _check("nobody waits while they come out", w.awaited(), [])
    while not w._queue.is_empty():
        # The newcomer takes its first step at once, but is still in its cell then.
        w.step()
        if not w.animals.is_empty():
            cells.append(w.animals[0].cell)
            w.animals.clear()
    return cells


func _test_slanting_wall_is_a_wall() -> void:
    var w := _watch()
    for i in range(1, 9):
        _check("slanting piece %d" % i, w.place("apples", _cell(w, 4 + i, i)), Why.OK)
    _check("the last one would close it", w.place("apples", _cell(w, 13, 9)), Why.CLOSES)
    _done()


func _test_nothing_is_built_in_woods_or_corn() -> void:
    var w := _watch()
    _check("the way out of the woods", w.place("apples", _cell(w, 0, 5)), Why.GROUND)
    _check("the way into the corn", w.place("apples", _cell(w, 21, 5)), Why.GROUND)
    _check("the woods", w.place("apples", _cell(w, 0, 0)), Why.GROUND)
    _check("no cell", w.place("apples", -1), Why.GROUND)
    _check("past the last cell", w.place("apples", w.cols * w.rows), Why.GROUND)
    _check("outside", w.cell_at(Vector2(-0.1, 3)), -1)
    _check("outside below", w.cell_at(Vector2(3, w.rows)), -1)
    _check("inside", w.cell_at(Vector2(3.9, 2.1)), _cell(w, 3, 2))
    _check("open ground", w.place("apples", _cell(w, 3, 2)), Why.OK)
    _check("not twice", w.place("smoke", _cell(w, 3, 2)), Why.TAKEN)
    _done()


func _test_nothing_is_built_on_an_animal() -> void:
    var w := _watch()
    var a := _animal(w, "rabbit")
    if not _until(w, "it walks", func() -> bool: return a.pos.x >= 5.8):
        return
    _check("it is between two cells", [a.cell, a.next], [_cell(w, 5, 5), _cell(w, 6, 5)])
    _check("not where it was", w.may_place("apples", a.cell), Why.ANIMAL)
    _check("not where it goes", w.may_place("apples", a.next), Why.ANIMAL)
    _check("but in front of that", w.may_place("apples", _cell(w, 7, 5)), Why.OK)
    var crow := _animal_at(w, "crow", 10, 3)
    _check("under a crow", w.may_place("apples", crow.cell), Why.OK)
    _done()


func _test_nobody_is_shut_in() -> void:
    var w := _watch()
    var a := _animal_at(w, "rabbit", 10, 2)
    for p: Array in [[9, 1], [9, 2], [9, 3], [10, 3], [11, 3], [11, 2]]:
        _check("a pen, piece %s" % [p], w.place("apples", _cell(w, p[0], p[1])), Why.OK)
    _check("its door stays open", w.place("apples", _cell(w, 11, 1)), Why.CLOSES)
    a.gone = true
    w._clear_gone()
    _check("an empty pen may be closed", w.place("apples", _cell(w, 11, 1)), Why.OK)
    # A deer gets out of that pen by a jump, so long as the fence is thin.
    var deer := _animal_at(w, "deer", 10, 2)
    for p: Array in [[8, 2], [10, 4]]:
        _check("thicker fence %s" % [p], w.place("apples", _cell(w, p[0], p[1])), Why.OK)
    # Out to the right it still jumps; from (10, 1) as well.
    _check("one way to jump is left", w.place("apples", _cell(w, 12, 1)), Why.OK)
    _check("another", w.place("apples", _cell(w, 8, 1)), Why.OK)
    _check("not the last", w.place("apples", _cell(w, 12, 2)), Why.CLOSES)
    _only_walls(w)
    _check("and it gets to the corn", _time_out(w, deer) > 0.0 and deer.fed, true)
    _done()


## An animal that crosses a corner can be sent back to the cell it comes from. That one
## must not be cut off meanwhile.
func _test_nobody_is_cut_off_behind() -> void:
    var w := _watch()
    w.place("fence", _cell(w, 4, 5))
    w.place("fence", _cell(w, 5, 6))
    var a := _animal_at(w, "rabbit", 5, 5)
    a.wish = 1000.0
    a.next = _cell(w, 6, 4)
    a.pos = Vector2(5.9, 5.1)
    _check("beside the corner it crosses", w.place("fence", _cell(w, 6, 5)), Why.OK)
    _check("not on the other side too", w.place("fence", _cell(w, 5, 4)), Why.CLOSES)
    w._startle(a, 1.0)
    _check("it gets out again", _time_out(w, a) > 0.0 and a.fed, true)
    _done()


## A deer jumps over a piece but not over the duck, so the duck may not sit where a piece
## could stand.
func _test_duck_does_not_shut_in_a_deer() -> void:
    var w := _watch()
    var deer := _animal_at(w, "deer", 10, 2)
    for c: Array in [[10, 1], [9, 2], [10, 3], [8, 2], [10, 4]]:
        _check("the pocket, %s" % [c], w.place("fence", _cell(w, c[0], c[1])), Why.OK)
    w.place("duck", _cell(w, 14, 2))
    var duck: Watch.Runner = w.pieces[-1].runners[0]
    var door := _cell(w, 11, 2)
    duck.sit = door
    w._sit_down(duck)
    _check("the duck does not sit in the door", [duck.run, w.ground[door]], [Run.BACK, Ground.OPEN])
    _check("a fence may stand there", w.place("fence", door), Why.OK)
    w.sell(w.piece_at(_cell(w, 14, 2)))
    _check("the deer jumps over it", _time_out(w, deer) > 0.0 and deer.fed, true)
    _done()


## In the air nothing stops or turns it: it only wishes for less.
func _test_in_a_jump_nothing_turns_it() -> void:
    var w := _watch()
    w.place("fence", _cell(w, 8, 5))
    var deer := _animal_at(w, "deer", 7, 5)
    w.step()
    _check("it jumps", deer.jumping, true)
    var wish := deer.wish
    w._startle(deer, 1.0)
    _check("it wishes for less", deer.wish, wish - 1.0)
    _check("no fright is used up", [deer.scare_left, deer.scare_again], [0.0, 0.0])
    _until(w, "it lands", func() -> bool: return not deer.jumping)
    w._startle(deer, 1.0)
    _check("on the ground it takes fright", deer.scare_left > 0.0, true)
    # The last of its wish goes while it is in the air, right before the corn.
    w = _watch()
    w.place("fence", _cell(w, 20, 5))
    deer = _animal_at(w, "deer", 19, 5)
    _until(w, "it is nearly over", func() -> bool: return deer.pos.x > 21.0)
    _check("still in the air", deer.jumping, true)
    w._startle(deer, deer.wish)
    _step_for(w, 1.0)
    _check("it runs home and has not eaten", [deer.gone, deer.fed, w.sheaves], [true, false, Watch.SHEAVES])
    _done()


## Two cells with a fence between them, and a deer in the air over it: it needs a way out
## of there as much as one that stands.
func _test_nobody_is_shut_in_during_a_jump() -> void:
    var w := _watch()
    var deer := _animal_at(w, "deer", 10, 2)
    for c: Array in [[11, 2], [10, 1], [12, 1], [9, 2], [8, 2], [10, 3], [10, 4], [12, 3], [12, 4], [14, 2]]:
        _check("the pocket, %s" % [c], w.place("fence", _cell(w, c[0], c[1])), Why.OK)
    w.step()
    _check("it jumps", [deer.jumping, deer.next], [true, _cell(w, 12, 2)])
    _check("the last way out stays open", w.place("fence", _cell(w, 13, 2)), Why.CLOSES)
    _check("it gets out", _time_out(w, deer) > 0.0 and deer.fed, true)
    _done()


func _test_selling_opens_the_way() -> void:
    var w := _watch()
    _wall(w, 8, [1])
    var long: int = w._map(false, false)[_cell(w, 0, 5)]
    w.sell(w.piece_at(_cell(w, 8, 5)))
    var short: int = w._map(false, false)[_cell(w, 0, 5)]
    _check("the way is straight again", short, 21 * Watch.STRAIGHT)
    _check("it was longer", long > short, true)
    _check("the cell can be built on again", w.may_place("dog", _cell(w, 8, 5)), Why.OK)
    _done()


func _test_deer_jump_one_piece_and_not_two() -> void:
    var w := _watch()
    _wall(w, 8, [1])
    _only_walls(w)
    var deer := _animal(w, "deer")
    var rabbit := _animal(w, "rabbit")
    var highest := 99.0
    for i in 1800:
        w.step()
        highest = minf(highest, deer.pos.y)
    _check("the deer jumped", _count(w.take_events(), "jump"), 1)
    _check("and kept its row", is_equal_approx(highest, 5.5), true)
    _check("the rabbit went round", w._map(false, false)[_cell(w, 0, 5)] > 21 * Watch.STRAIGHT, true)
    rabbit.gone = true
    w._clear_gone()
    _wall(w, 9, [1])
    _only_walls(w)
    deer = _animal(w, "deer")
    highest = 99.0
    for i in 1800:
        w.step()
        highest = minf(highest, deer.pos.y)
    _check("no jump over two", _count(w.take_events(), "jump"), 0)
    _check("it went round by the gap", is_equal_approx(highest, 1.5), true)
    _check("it ate", deer.fed, true)
    _done()


func _test_deer_jump_only_pieces() -> void:
    var w := _watch()
    var before := _cell(w, 7, 5)
    var behind := _cell(w, 9, 5)
    var tells := {Ground.PIECE: true, Ground.WILD: false, Ground.DUCK: false}
    for what: int in tells:
        w.ground[_cell(w, 8, 5)] = what
        _check("a deer jumps over %d" % what, w._steps_from(before, true).has(behind), tells[what])
        _check("a rabbit never does, %d" % what, w._steps_from(before, false).has(behind), false)
    w.ground[_cell(w, 8, 5)] = Ground.PIECE
    w.ground[behind] = Ground.WILD
    _check("nor into a tree", w._steps_from(before, true).has(behind), false)
    _done()


func _test_deer_jumps_right_into_the_corn() -> void:
    var w := _watch()
    w.place("fence", _cell(w, 20, 5))
    var deer := _animal_at(w, "deer", 19, 5)
    _check("it gets there", _time_out(w, deer, 10.0) > 0.0, true)
    _check("by a jump", _count(w.take_events(), "jump"), 1)
    _check("and eats", [deer.fed, w.sheaves], [true, Watch.SHEAVES - 1])
    _done()


func _test_crows_do_not_mind_the_maze() -> void:
    var w := _watch()
    var open := _time_out(w, _animal(w, "crow"))
    _check("the first crow got there", open > 0.0 and w.sheaves == Watch.SHEAVES - 1, true)
    _wall(w, 8, [1])
    _wall(w, 12, [9])
    _only_walls(w)
    _check("just as fast over the walls", _time_out(w, _animal(w, "crow")), open)
    _done()


## Builds, sells and improves at random while waves come, and looks after each step
## whether everybody who is out still has a way.
func _test_building_and_selling_at_random() -> void:
    var bad := {"shut in": 0, "on a piece": 0, "way closed": 0, "maps old": 0, "stuck": 0, "dog in a piece": 0, "dog shut in": 0}
    var ducks_sat := 0
    var dog_maps := 0
    var refused := 0
    var jumps := 0
    var tricks := {"stolen": 0, "tipped": 0, "up": 0}
    for s in 8:
        var w := _watch(s)
        if s % 2:
            w._waves = Watch.WATCHES["both"]
            # Something to dig under. What is built at random makes nobody go a long way round.
            _two_walls(w)
        var rng := RandomNumberGenerator.new()
        rng.seed = 5000 + s
        var kinds: Array = Watch.PIECES.keys()
        if s % 4 == 1:
            # Among so many dogs, ducks and pots nobody gets to finish a tunnel.
            kinds = ["fence", "apples"]
            # And one begins right at the wall, before chance has opened it somewhere.
            _animal_at(w, "groundhog", 7, 5).wish = INF
        var since := {}  # animal id: [last place, seconds there]
        for i in 2400:
            # It never ends: there is always corn, and always another wave.
            w.sheaves = Watch.SHEAVES
            if w.wave == 15 and w._queue.is_empty():
                w.wave = 5
            if w.may_send() and w.animals.size() < 12:
                w.send_next()
            # More raccoons and groundhogs than the waves bring in so short a time.
            if s % 2 and i % 90 == 0:
                w._come_out("raccoon" if i % 180 else "groundhog").wish = INF
            if i % 4 == 0:
                var c := _cell(w, rng.randi_range(1, w.cols - 2), rng.randi_range(1, w.rows - 2))
                if rng.randf() < 0.75 or w.pieces.is_empty():
                    if w.place(kinds[rng.randi_range(0, kinds.size() - 1)], c) == Why.CLOSES:
                        refused += 1
                elif rng.randf() < 0.2:
                    w.improve(w.pieces[rng.randi_range(0, w.pieces.size() - 1)])
                else:
                    w.sell(w.pieces[rng.randi_range(0, w.pieces.size() - 1)])
            w.step()
            if w.woods.any(func(at: int) -> bool: return w._map(false, false)[at] >= Watch.FAR):
                bad["way closed"] += 1
            for a in w.animals:
                if a.flies:
                    continue
                var at := a.cell
                if a.next >= 0:
                    at = a.next
                var ways := w._map(false, a.jumps)
                # Behind it as well: it may be sent back. In a jump or under the ground it is not.
                if ways[at] >= Watch.FAR or (ways[a.cell] >= Watch.FAR and not a.jumping and a.trick != Trick.UNDER):
                    bad["shut in"] += 1
                if w.ground[a.cell] != Ground.OPEN or w.ground[at] != Ground.OPEN:
                    bad["on a piece"] += 1
                var was: Array = since.get(a.id, [Vector2.INF, 0.0])
                if was[0] == a.pos and a.trick == Trick.NONE:
                    was[1] += Watch.STEP
                else:
                    was = [a.pos, 0.0]
                since[a.id] = was
                # Longer than an apple and the longest fright at the edge of the woods together.
                if was[1] > 4.5:
                    bad["stuck"] += 1
            for p in w.pieces:
                if p.kind != "dog":
                    continue
                var dog: Watch.Runner = p.runners[0]
                # A piece put up beside the corner it is just cutting may be touched.
                if _depth_in_a_piece(w, p, dog) > 0.15:
                    bad["dog in a piece"] += 1
                if w._next_on_way(dog.cell, p.cell) < 0 or not w._has_way_out(p.cell, w._map(false, false)):
                    bad["dog shut in"] += 1
            if i % 200 == 0 and w._map(false, false) != w._distances(w.corn, false):
                bad["maps old"] += 1
            if i % 50 == 0:
                for goal: int in w._ways_to:
                    dog_maps += 1
                    if w._ways_to[goal] != w._distances([goal] as Array[int], false):
                        bad["maps old"] += 1
        var events := w.take_events()
        ducks_sat += _count(events, "sit")
        jumps += _count(events, "jump")
        for what: String in tricks:
            tricks[what] += _count(events, what)
    for what: String in tricks:
        _check("at random — %s happened" % what, tricks[what] > 0, true)
    for what: String in bad:
        _check("at random — %s" % what, bad[what], 0)
    _check("at random — ducks did sit down", ducks_sat > 0, true)
    _check("at random — dogs had maps to look at", dog_maps > 0, true)
    _check("at random — deer did jump", jumps > 0, true)
    _check("at random — ways were kept open", refused > 0, true)
    _done()


# --- Pieces ------------------------------------------------------------------


func _test_apple_makes_the_wish_smaller() -> void:
    var w := _watch()
    w.place("apples", _cell(w, 4, 4))
    var a := _animal(w, "deer")
    var full := a.wish
    if not _until(w, "an apple hits", func() -> bool: return a.wish < full):
        return
    _check("one apple's worth", is_equal_approx(full - a.wish, Watch.PIECES["apples"][0]["takes"]), true)
    var at := a.pos
    w.step()
    _check("it stops and eats", a.pos, at)
    # A rabbit's last wish: it drops its acorn and runs home.
    var rabbit := _animal_at(w, "rabbit", 4, 5)
    rabbit.wish = 0.5
    a.gone = true
    w._clear_gone()
    var acorns := w.acorns
    _time_out(w, rabbit)
    _check("sent home, not fed", rabbit.fed, false)
    _check("its acorn", w.acorns, acorns + 1)
    _check("no corn is lost", w.sheaves, Watch.SHEAVES)
    _check("it is on its way home", w.leaving.has(rabbit), true)
    _step_for(w, 10.0)
    _check("and gone from the field", w.leaving.is_empty(), true)
    _done()


func _test_apples_do_not_hold_an_animal_for_good() -> void:
    var w := _watch()
    for x in range(2, 20):
        w.place("apples", _cell(w, x, 3))
        w.place("apples", _cell(w, x, 7))
    var a := _animal(w, "deer")
    a.wish = 1000000.0
    var t := _time_out(w, a)
    _check("it gets there", a.fed, true)
    _check("not much later than without", t < 21.0 / Watch.ANIMALS["deer"]["speed"] * 1.35, true)
    _done()


func _test_apple_for_one_who_left() -> void:
    var w := _watch()
    w.place("apples", _cell(w, 6, 4))
    w.place("apples", _cell(w, 6, 6))
    var a := _animal_at(w, "rabbit", 5, 5)
    a.wish = 1.0
    w.step()
    _check("one apple is enough, so one is thrown", w.apples.size(), 1)
    # A dog sends it home while the apple is in the air.
    w._startle(a, 1.0)
    var acorns := w.acorns
    _step_for(w, 3.0)
    _check("the apple lands", _count(w.take_events(), "land"), 1)
    _check("and brings no second acorn", w.acorns, acorns)
    _check("nothing left in the air", w.apples.is_empty(), true)
    # Two rabbits: each thrower takes its own.
    var one := _animal_at(w, "rabbit", 5, 5)
    var two := _animal_at(w, "rabbit", 4, 5)
    one.wish = 1.0
    two.wish = 1.0
    w.step()
    _check("one apple each", [one.coming > 0.0, two.coming > 0.0], [true, true])
    _done()


func _test_smoke_slows_and_does_not_add_up() -> void:
    var one := _watch()
    one.place("smoke", _cell(one, 8, 4))
    var two := _watch()
    two.place("smoke", _cell(two, 8, 4))
    two.place("smoke", _cell(two, 8, 6))
    var free := _watch()
    var t_free := _time_out(free, _animal(free, "rabbit"))
    var t_one := _time_out(one, _animal(one, "rabbit"))
    var t_two := _time_out(two, _animal(two, "rabbit"))
    # A straight walk past one pot takes about 10 seconds without it. Less than this and the
    # player does not see that it does anything (Jeff, 2026-12-31).
    _check("much slower through smoke", t_one > t_free + 2.5, true)
    _check("no slower through two", absf(t_two - t_one) < 0.05, true)
    var crow_free := _watch()
    var t_crow := _time_out(crow_free, _animal(crow_free, "crow"))
    _check("the crow got there", t_crow > 0.0, true)
    _check("crows fly above it", _time_out(one, _animal(one, "crow")), t_crow)
    _done()


func _test_dog_chases_it_back() -> void:
    var w := _watch()
    w.place("dog", _cell(w, 8, 4))
    var dog: Watch.Runner = w.pieces[0].runners[0]
    var crow := _animal(w, "crow")
    _step_for(w, 8.0)
    _check("not after a crow", dog.run, Run.REST)
    crow.gone = true
    w._clear_gone()
    var a := _animal(w, "deer")
    a.wish = 500.0
    var farthest := 0.0
    for i in 900:
        if a.scare_left > 0.0:
            break
        w.step()
        farthest = maxf(farthest, a.pos.x)
    _check("the dog has startled it", a.scare_left > 0.0, true)
    _check("the dog has reached it", dog.pos.distance_to(a.pos) < 1.0, true)
    _check("it wishes for less", is_equal_approx(a.wish, 500.0 - Watch.PIECES["dog"][0]["takes"]), true)
    _step_for(w, 1.0)
    _check("it ran back", a.pos.x < farthest - 1.0, true)
    var home := false
    for i in 300:
        w.step()
        if dog.run == Run.REST and dog.pos == w.pieces[0].pos:
            home = true
    _check("the dog went home in between", home, true)
    _done()


## The last guard: anywhere on the field, and always the one nearest to the corn.
func _test_dog_goes_anywhere() -> void:
    var w := _watch()
    w.place("dog", _cell(w, 2, 2))
    var dog: Watch.Runner = w.pieces[0].runners[0]
    _animal_at(w, "rabbit", 3, 5)
    var last := _animal_at(w, "deer", 16, 5)
    last.wish = 1000.0
    w.step()
    _check("not the one next to the kennel", [dog.run, dog.target], [Run.OUT, last])
    _check("across the whole field", _until(w, "the dog reaches it", func() -> bool: return last.scare_left > 0.0, 5.0), true)
    # From a kennel near the corn it is there sooner.
    var times := []
    for x: int in [2, 15]:
        w = _watch()
        w.place("dog", _cell(w, x, 2))
        var a := _animal_at(w, "deer", 17, 5)
        a.wish = 1000.0
        for i in 300:
            if a.scare_left > 0.0:
                break
            w.step()
        times.append(w.clock)
    _check("where the kennel stands makes the difference", times[0] > times[1] + 1.0, true)
    _done()


func _test_dog_goes_round_the_pieces() -> void:
    var times := []
    for walls: bool in [false, true]:
        var w := _watch()
        w.place("dog", _cell(w, 6, 2))
        if walls:
            _check("the walls stand", [_wall(w, 9, [9]), _wall(w, 12, [1])], [0, 0])
            _only_walls(w)
        var dog: Watch.Runner = w.pieces[0].runners[0]
        var a := _animal_at(w, "rabbit", 15, 7)
        a.wish = 1000.0
        a.eat_left = INF  # it stays where it is
        var deepest := 0.0
        var lowest := 0.0
        var far := 0.0
        while a.scare_left <= 0.0 and w.clock < 20.0:
            var was := dog.pos
            w.step()
            deepest = maxf(deepest, _depth_in_a_piece(w, w.pieces[0], dog))
            far = maxf(far, was.distance_to(dog.pos))
            if dog.pos.x < 10.0:
                lowest = maxf(lowest, dog.pos.y)
        _check("it gets there, walls: %s" % walls, a.scare_left > 0.0, true)
        times.append(w.clock)
        a.gone = true
        while dog.run != Run.REST and w.clock < 40.0:
            w.step()
            deepest = maxf(deepest, _depth_in_a_piece(w, w.pieces[0], dog))
        _check("and home again, walls: %s" % walls, [dog.run, dog.pos, dog.cell], [Run.REST, w.pieces[0].pos, w.pieces[0].cell])
        _check("never in a piece, walls: %s" % walls, deepest, 0.0)
        _check("no faster than a dog runs", far <= Watch.PIECES["dog"][0]["speed"] * Watch.STEP + 0.001, true)
        if walls:
            _check("through the gap", lowest > 9.0, true)
    _check("the walls cost it time", times[1] > times[0] + 1.0, true)
    _done()


## A place that only a jump leads to: no way for the dog.
func _test_dog_leaves_a_shut_in_deer_alone() -> void:
    var w := _watch()
    w.place("dog", _cell(w, 6, 5))
    var dog: Watch.Runner = w.pieces[0].runners[0]
    var deer := _animal_at(w, "deer", 15, 1)
    deer.wish = 1000.0
    deer.eat_left = INF
    for at: Array in [[14, 1], [14, 2], [15, 2], [16, 2], [16, 1]]:
        _check("the wall stands at %s" % [at], w.place("fence", _cell(w, at[0], at[1])), Why.OK)
    _step_for(w, 3.0)
    _check("the dog stays at home", [dog.run, deer.scare_left], [Run.REST, 0.0])
    var rabbit := _animal_at(w, "rabbit", 3, 8)
    w.step()
    _check("and goes after the next one", [dog.run, dog.target], [Run.OUT, rabbit])
    _done()


## Over a fence the deer is where the dog cannot be.
func _test_dog_waits_where_the_deer_lands() -> void:
    var w := _watch()
    _wall(w, 10, [9])
    _only_walls(w)
    w.place("dog", _cell(w, 14, 3))
    var dog: Watch.Runner = w.pieces[-1].runners[0]
    var deer := _animal_at(w, "deer", 9, 2)
    deer.wish = 1000.0
    w._walk(deer)
    _check("it jumps", [deer.jumping, deer.next], [true, _cell(w, 11, 2)])
    var deepest := 0.0
    while deer.wish == 1000.0 and w.clock < 5.0:
        w.step()
        deepest = maxf(deepest, _depth_in_a_piece(w, w.pieces[-1], dog))
    _check("the dog reaches it", [deer.wish < 1000.0, dog.pos.distance_to(deer.pos) <= Watch.TOUCH], [true, true])
    _check("and is not in the fence", deepest, 0.0)
    _done()


func _test_dog_is_not_shut_in() -> void:
    var w := _watch()
    w.place("dog", _cell(w, 8, 5))
    var dog: Watch.Runner = w.pieces[0].runners[0]
    for at: Array in [[7, 5], [8, 4], [8, 6]]:
        _check("a piece beside the kennel at %s" % [at], w.place("fence", _cell(w, at[0], at[1])), Why.OK)
    _check("its last way out stays open", w.place("fence", _cell(w, 9, 5)), Why.SHUTS_IN)
    # A hole with no way out is no place for a kennel, but for anything else.
    for at: Array in [[13, 1], [15, 1]]:
        w.place("fence", _cell(w, at[0], at[1]))
    w.place("fence", _cell(w, 14, 2))
    _check("no kennel in a hole", w.place("dog", _cell(w, 14, 1)), Why.SHUTS_IN)
    _check("but a boy", w.place("apples", _cell(w, 14, 1)), Why.OK)
    # A dog that is out, in a lane with one end.
    w = _watch()
    w.place("dog", _cell(w, 4, 5))
    dog = w.pieces[0].runners[0]
    for x in range(12, 17):
        w.place("fence", _cell(w, x, 2))
    w.place("fence", _cell(w, 16, 1))
    var a := _animal_at(w, "rabbit", 15, 1)
    a.wish = 1000.0
    a.eat_left = INF
    _until(w, "the dog is in the lane", func() -> bool: return dog.cell == _cell(w, 14, 1))
    _check("nobody builds on it", w.may_place("fence", dog.cell), Why.ANIMAL)
    a.gone = true
    w._clear_gone()
    _check("nor behind it", w.may_place("fence", _cell(w, 12, 1)), Why.SHUTS_IN)
    _until(w, "the dog is at home", func() -> bool: return dog.run == Run.REST)
    _check("then it may be closed", w.may_place("fence", _cell(w, 12, 1)), Why.OK)
    # A saved watch with a shut in kennel was not played.
    var data: Dictionary = w.save()
    _check("put away and taken up again", Watch.carry_on(data) != null, true)
    for at: Array in [[3, 5], [5, 5], [4, 4], [4, 6]]:
        data["pieces"].append({"kind": "fence", "cell": _cell(w, at[0], at[1]), "level": 0})
    _check("not with the kennel walled in", Watch.carry_on(data), null)
    _done()


## The nearer gap is closed while the dog is on its way there, and opened again.
func _test_dog_takes_another_way_when_one_is_closed() -> void:
    var w := _watch()
    w.place("dog", _cell(w, 6, 3))
    _check("the wall stands", _wall(w, 10, [2, 9]), 0)
    _only_walls(w)
    var kennel: Watch.Piece = w.pieces[0]
    var dog: Watch.Runner = kennel.runners[0]
    var a := _animal_at(w, "rabbit", 14, 3)
    a.wish = 1000.0
    a.eat_left = INF
    var goal := a.cell
    _until(w, "the dog is before the gap", func() -> bool: return dog.cell == _cell(w, 9, 2), 3.0)
    var short: int = w._way_to(goal)[dog.cell]
    _check("its next cell is the gap", w._next_on_way(dog.cell, goal), _cell(w, 10, 2))
    _check("the gap is closed", w.place("fence", _cell(w, 10, 2)), Why.OK)
    _check("now the way is longer", w._way_to(goal)[dog.cell] > short, true)
    var deepest := 0.0
    var lowest := 0.0
    while a.scare_left <= 0.0 and w.clock < 20.0:
        w.step()
        deepest = maxf(deepest, _depth_in_a_piece(w, kennel, dog))
        lowest = maxf(lowest, dog.pos.y)
    _check("it gets there by the other gap", [a.scare_left > 0.0, lowest > 9.0, deepest], [true, true, 0.0])
    w.sell(w.piece_at(_cell(w, 10, 2)))
    _check("the short way is there again", w._way_to(goal)[_cell(w, 9, 2)], short)
    a.gone = true
    _check("and it goes home", _until(w, "the dog is at home", func() -> bool: return dog.run == Run.REST, 10.0), true)
    _done()


func _test_dogs_do_not_hold_an_animal_for_good() -> void:
    var w := _watch()
    for x in range(3, 19, 2):
        w.place("dog", _cell(w, x, 3))
        w.place("dog", _cell(w, x, 7))
    var a := _animal(w, "rabbit")
    a.wish = 1000000.0
    _check("it gets there at last", _time_out(w, a, 300.0) > 0.0 and a.fed, true)
    _done()


func _test_chased_to_the_woods_it_waits_there() -> void:
    var w := _watch()
    var a := _animal(w, "rabbit")
    _step_for(w, 0.2)
    w._startle(a, 1.0)
    _step_for(w, 1.0)
    _check("back at the woods", w.woods.has(a.cell) and a.next == -1, true)
    _check("still out", a.gone, false)
    _check("then it tries again", _time_out(w, a) > 0.0 and a.fed, true)
    _done()


func _test_chased_it_runs() -> void:
    var w := _watch()
    var a := _animal_at(w, "rabbit", 12, 5)
    a.wish = 1000.0
    _step_for(w, 0.5)
    var walked := a.pos.x - 12.5
    w._startle(a, 1.0)
    var from := a.pos.x
    _step_for(w, 0.5)
    _check("back, and faster than it came", is_equal_approx(from - a.pos.x, walked * Watch.FLEE_SPEED), true)
    _step_for(w, Watch.SCARE_TIME)
    from = a.pos.x
    _step_for(w, 0.5)
    _check("then it walks again", is_equal_approx(a.pos.x - from, walked), true)
    _done()


## The lane is closed behind it, so the only way back to the woods is through the corn.
## It does not take that one: it stands until the fright is over.
func _test_chased_it_does_not_run_through_the_corn() -> void:
    var w := _watch()
    var a := _animal_at(w, "rabbit", 18, 4)
    a.wish = 1000.0
    for x in range(14, 21):
        w.place("fence", _cell(w, x, 5))
    for y in range(1, 5):
        _check("the lane is closed at row %d" % y, w.place("fence", _cell(w, 14, y)), Why.OK)
    w._startle(a, 1.0)
    _step_for(w, Watch.SCARE_TIME - 0.1)
    _check("it has not eaten in its fright", [a.fed, a.pos], [false, w.middle(_cell(w, 18, 4))])
    _check("then it goes on", _time_out(w, a) > 0.0 and a.fed, true)
    _done()


func _test_duck_goes_for_the_largest() -> void:
    var w := _watch()
    w.place("duck", _cell(w, 8, 4))
    var duck: Watch.Runner = w.pieces[0].runners[0]
    var chased := 0
    for i in 40:
        w.animals.clear()
        w._stand_up(duck)
        duck.run = Run.REST
        duck.pos = w.pieces[0].pos
        duck.wait = 0.0
        _animal_at(w, "rabbit", 8, 5)
        var deer := _animal_at(w, "deer", 12, 7)
        _animal_at(w, "crow", 8, 4)
        w.step()
        if duck.run == Run.OUT:
            chased += 1
            _check("the deer and not the rabbit next to it", duck.target, deer)
    _check("mostly it chases", chased > 20, true)
    _check("sometimes it sits down instead", chased < 40, true)
    _done()


func _test_duck_sits_down_on_the_way() -> void:
    var w := _watch()
    _wall(w, 10, [5, 6])
    w.place("duck", _cell(w, 8, 4))
    _only_walls(w)
    var duck: Watch.Runner = w.pieces[-1].runners[0]
    duck.sit = _cell(w, 10, 5)
    duck.run = Run.GO_SIT
    var a := _animal(w, "rabbit")
    a.wish = 1000000.0
    _step_for(w, 1.0)
    _check("it sits", [duck.run, w.ground[_cell(w, 10, 5)]], [Run.SIT, Ground.DUCK])
    _check("nobody builds on the duck", w.may_place("apples", _cell(w, 10, 5)), Why.TAKEN)
    _check("nor closes the way beside it", w.may_place("apples", _cell(w, 10, 6)), Why.CLOSES)
    _step_for(w, Watch.SIT_TIME)
    _check("it gets up", [duck.run == Run.SIT, w.ground[_cell(w, 10, 5)]], [false, Ground.OPEN])
    # In the only gap it does not sit down.
    a.gone = true
    w._clear_gone()
    _check("one gap is left", w.place("apples", _cell(w, 10, 6)), Why.OK)
    duck.sit = _cell(w, 10, 5)
    duck.run = Run.GO_SIT
    _step_for(w, 1.0)
    _check("not in the last gap", w.ground[_cell(w, 10, 5)], Ground.OPEN)
    _done()


## In front of whoever is coming, and looking at him. Then it goes on to chase.
func _test_duck_sits_down_in_front_of_somebody() -> void:
    var w := _watch()
    w.place("duck", _cell(w, 9, 3))
    var p: Watch.Piece = w.pieces[0]
    var duck: Watch.Runner = p.runners[0]
    var a := _animal_at(w, "deer", 6, 5)
    a.wish = 1000.0
    var spot: int = w._spot_in_front(p, duck)
    _check("a few steps ahead of it", spot, _cell(w, 6 + Watch.SIT_NEAREST, 5))
    _check("looking at it", duck.to_west, true)
    duck.sit = spot
    duck.run = Run.GO_SIT
    _check("it sits before the deer is there", _until(w, "the duck sits", func() -> bool: return duck.run == Run.SIT, 3.0) and a.pos.x < 9.0, true)
    var highest := 0.0
    for i in roundi(Watch.SIT_TIME / Watch.STEP) + 2:
        if duck.run != Run.SIT:
            break
        w.step()
        highest = maxf(highest, absf(a.pos.y - 5.5))
    _check("the deer walks round it", highest >= 0.9, true)
    _check("then the duck goes for the deer", [duck.run, duck.target], [Run.OUT, a])
    _check("and the way is open again", [w.ground[spot], w._map(false, false)[_cell(w, 0, 5)]], [Watch.Ground.OPEN, 21 * Watch.STRAIGHT])
    a.gone = true
    w._clear_gone()
    w.step()
    _check("the deer is gone: back to the basket", [duck.run, duck.target], [Run.BACK, null])
    # The cell that somebody is walking into is the first one ahead.
    w = _watch()
    w.place("duck", _cell(w, 9, 3))
    p = w.pieces[0]
    a = _animal_at(w, "deer", 6, 5)
    a.next = _cell(w, 7, 5)
    a.pos.x += 0.5
    _check("somebody between two cells", w._spot_in_front(p, p.runners[0]), _cell(w, 6 + Watch.SIT_NEAREST, 5))
    # Round the end of a wall and back toward the woods: they come from the other side.
    w = _watch()
    w.place("fence", _cell(w, 10, 1))
    for y in range(2, 6):
        w.place("fence", _cell(w, 10, y))
    for x in range(5, 10):
        w.place("fence", _cell(w, x, 5))
    w.place("duck", _cell(w, 12, 4))
    p = w.pieces[-1]
    _animal_at(w, "rabbit", 9, 4).wish = 1000.0
    spot = w._spot_in_front(p, p.runners[0])
    _check("the way leads back to the woods", spot >= 0 and spot % w.cols < 9, true)
    _check("so it looks to the corn", p.runners[0].to_west, false)
    # In a lane one cell wide it would close the way. A crow, or nobody, is not worth it.
    w = _watch()
    for x in range(1, 21):
        w.place("fence", _cell(w, x, 3))
        w.place("fence", _cell(w, x, 7))
        if x % 2 == 0:
            for y: int in [4, 6]:
                w.place("fence", _cell(w, x, y))
            w.place("fence", _cell(w, x + 1, 4))
            w.place("fence", _cell(w, x + 1, 6))
    w.place("duck", _cell(w, 10, 1))
    p = w.pieces[-1]
    _check("nobody is there", w._spot_in_front(p, p.runners[0]), -1)
    _animal_at(w, "crow", 8, 5)
    _check("a crow", w._spot_in_front(p, p.runners[0]), -1)
    _animal_at(w, "rabbit", 8, 5)
    _check("not where that closes the way", w._spot_in_front(p, p.runners[0]), -1)
    _done()


func _test_sitting_duck_gets_up_when_sold() -> void:
    var w := _watch()
    w.place("duck", _cell(w, 8, 4))
    var duck: Watch.Runner = w.pieces[0].runners[0]
    duck.sit = _cell(w, 9, 5)
    duck.run = Run.GO_SIT
    _step_for(w, 1.0)
    _check("it sits", w.ground[_cell(w, 9, 5)], Ground.DUCK)
    w.sell(w.pieces[0])
    _check("the ground is free", w.ground.count(Ground.DUCK) + w.ground.count(Ground.PIECE), 0)
    _check("and the way straight", w._map(false, false)[_cell(w, 0, 5)], 21 * Watch.STRAIGHT)
    _done()


func _test_second_duck_and_louder_duck() -> void:
    var w := _watch()
    w.place("duck", _cell(w, 8, 4))
    var p: Watch.Piece = w.pieces[0]
    var deer := _animal_at(w, "deer", 8, 6)
    var close := _animal_at(w, "rabbit", 8, 6)
    var near := _animal_at(w, "rabbit", 8, 6)
    var far := _animal_at(w, "rabbit", 14, 6)
    close.pos.x += 0.6
    near.pos.x += 0.75
    close.wish = 1000.0
    near.wish = 1000.0
    p.runners[0].target = deer
    w._reach(p, p.runners[0])
    _check("the first duck startles it, and whoever is right beside it", [deer.scare_left > 0.0, close.scare_left > 0.0, near.scare_left > 0.0], [true, true, false])
    deer.scare_again = 0.0
    w.improve(p)
    w._reach(p, p.runners[0])
    _check("the louder one reaches a little farther", [near.scare_left > 0.0, far.scare_left > 0.0], [true, false])
    _check("one duck so far", p.runners.size(), 1)
    p.busy = 0.0
    w.improve(p)
    _check("then there are two", p.runners.size(), 2)
    _check("and no more", w.may_improve(p), Why.BEST)
    _done()


# --- Raccoons and groundhogs -------------------------------------------------


func _test_raccoon_takes_the_apples() -> void:
    var w := _watch()
    w.place("apples", _cell(w, 8, 4))
    w.place("apples", _cell(w, 14, 4))
    var boy: Watch.Piece = w.pieces[0]
    var a := _animal(w, "raccoon")
    a.wish = INF
    if not _until(w, "it stands beside the boy", func() -> bool: return a.trick == Trick.STEAL):
        return
    var at := a.pos
    _check("the first boy it comes past", a.prey, boy)
    _step_for(w, Watch.STEAL_TIME - 0.2)
    _check("it stands still for it", a.pos, at)
    _check("he has apples until then", boy.robbed, 0.0)
    _step_for(w, 0.3)
    _check("then he has none, and it has one", [boy.robbed > 0.0, a.loot, a.trick], [true, true, Trick.NONE])
    w.take_events()
    var thrown := 0
    for i in roundi((Watch.ROBBED_TIME - 0.3) / Watch.STEP):
        w.step()
        for e in w.take_events():
            if e["what"] == "throw" and e["pos"] == boy.pos:
                thrown += 1
    _check("he throws nothing", thrown, 0)
    a.gone = true
    w._clear_gone()
    _animal_at(w, "rabbit", 8, 5)
    _step_for(w, 1.0)
    _check("later he throws again", _count(w.take_events(), "throw") > 0, true)
    _done()


func _test_raccoon_plays_one_trick() -> void:
    var w := _watch()
    for x in [6, 10, 14]:
        w.place("smoke", _cell(w, x, 4))
    var a := _animal(w, "raccoon")
    _time_out(w, a)
    var events := w.take_events()
    _check("one pot, and then the corn", [_count(events, "push"), _count(events, "tipped"), _count(events, "ate")], [1, 1, 1])
    var tipped: Array = events.filter(func(e: Dictionary) -> bool: return e["what"] == "tipped")
    _check("the first one", tipped.map(func(e: Dictionary) -> Vector2: return e["pos"]), [w.pieces[0].pos])
    # Two that come together do not both go for the same one.
    w = _watch()
    w.place("apples", _cell(w, 8, 4))
    w.place("apples", _cell(w, 12, 4))
    for i in 2:
        _animal(w, "raccoon").wish = INF
    _step_for(w, 14.0)
    _check("each has its own", _count(w.take_events(), "stolen"), 2)
    _done()


func _test_raccoon_that_is_startled_gets_nothing() -> void:
    for kind in ["apples", "smoke"]:
        var w := _watch()
        w.place(kind, _cell(w, 8, 4))
        var a := _animal(w, "raccoon")
        a.wish = INF
        if not _until(w, "it is at it", func() -> bool: return a.trick != Trick.NONE):
            return
        _step_for(w, 1.0)
        w._startle(a, 1.0)
        _check("it runs", [a.trick, a.scare_left > 0.0], [Trick.NONE, true])
        _time_out(w, a)
        var p: Watch.Piece = w.pieces[0]
        _check("no harm is done, and there is no second try", [p.robbed, p.tipped, a.loot, a.fed], [0.0, false, false, true])
    _done()


func _test_raccoon_and_a_piece_that_is_sold() -> void:
    for kind in ["apples", "smoke"]:
        var w := _watch()
        w.place(kind, _cell(w, 8, 4))
        var a := _animal(w, "raccoon")
        a.wish = INF
        if not _until(w, "it is at it", func() -> bool: return a.trick != Trick.NONE):
            return
        _step_for(w, 0.5)
        var at := a.pos
        w.sell(w.pieces[0])
        # Another one in its place at once is not what it was after.
        w.place(kind, _cell(w, 8, 4))
        _step_for(w, 0.3)
        _check("it goes on at once", [a.trick, a.prey, a.pos.x > at.x], [Trick.NONE, null, true])
        _time_out(w, a)
        var events := w.take_events()
        _check("with empty hands", [a.loot, a.fed, _count(events, "stolen"), _count(events, "tipped")], [false, true, 0, 0])
        _check("and the new one is as it was", [w.pieces[0].robbed, w.pieces[0].tipped], [0.0, false])
    _done()


func _test_a_tipped_pot() -> void:
    var w := _watch()
    w.place("smoke", _cell(w, 8, 4))
    var p: Watch.Piece = w.pieces[0]
    _check("one that stands cannot be set up", w.right(p), false)
    p.tipped = true
    var a := _animal_at(w, "rabbit", 8, 5)
    w.step()
    _check("no smoke comes out of it", a.slow, 1.0)
    var acorns := w.acorns
    _check("the player sets it up", [w.right(p), p.tipped, w.acorns], [true, false, acorns])
    w.step()
    _check("and it smokes", a.slow < 1.0, true)
    # Otherwise it lies there until the field is empty.
    p.tipped = true
    w.step()
    _check("not by itself", p.tipped, true)
    a.gone = true
    w.step()
    w.step()
    _check("until all are gone", p.tipped, false)
    _done()


## Two walls with their gaps at opposite ends: a long way for who walks it.
func _two_walls(w: Watch, kind := "fence", thick := 1) -> void:
    for y in range(1, w.rows - 1):
        for i in thick:
            if y != 1:
                w.place(kind, _cell(w, 8 - i, y))
            if y != 9:
                w.place(kind, _cell(w, 10 + i, y))


func _test_groundhog_goes_under_a_wall() -> void:
    for thick in [1, 2]:
        var w := _watch()
        _two_walls(w, "fence", thick)
        var walker := _animal(w, "groundhog")
        walker.digs = false
        var round_it := _time_out(w, walker)
        w.take_events()
        var set_out := w.clock
        var a := _animal(w, "groundhog")
        if not _until(w, "it digs", func() -> bool: return a.trick == Trick.DIG):
            return
        var at := a.pos
        var to := a.next
        _check("it comes up beyond the wall", w.middle(to) - at, Vector2(thick + 1, 0))
        _check("nothing is built where it comes up", w.may_place("fence", to), Why.ANIMAL)
        _step_for(w, Watch.DIG_TIME - 0.1)
        _check("it digs on the spot", a.pos, at)
        _until(w, "it is under the ground", func() -> bool: return a.trick == Trick.UNDER)
        _until(w, "it comes up", func() -> bool: return a.trick == Trick.UP)
        _check("there", [a.pos, a.cell, a.next], [w.middle(to), to, -1])
        _time_out(w, a)
        var events := w.take_events()
        _check("once, and it gets to the corn", [_count(events, "dig"), _count(events, "up"), a.fed], [1, 1, true])
        _check("sooner than on foot", w.clock - set_out < round_it, true)
    _done()


## Where the way does not lead along the wall it goes there by itself.
func _test_groundhog_finds_its_place() -> void:
    var w := _watch()
    for y in range(1, w.rows - 1):
        if y != 1:
            w.place("fence", _cell(w, 6, y))
        if y != 9:
            w.place("fence", _cell(w, 11, y))
    var a := _animal(w, "groundhog")
    a.wish = INF
    _time_out(w, a)
    var digs: Array = w.take_events().filter(func(e: Dictionary) -> bool: return e["what"] == "dig")
    _check("one tunnel", digs.size(), 1)
    _check("right at a wall", digs.size() == 1 and (is_equal_approx(digs[0]["pos"].x, 5.5) or is_equal_approx(digs[0]["pos"].x, 10.5)), true)
    # Not into the corn, and not where the other side has no way on.
    w = _watch()
    for y in range(1, w.rows - 1):
        if y != 1:
            w.place("fence", _cell(w, 20, y))
    _time_out(w, _animal(w, "groundhog", 6))
    _check("not under the last wall before the corn", _count(w.take_events(), "dig"), 0)
    _done()


## It has one tunnel and knows it: no way is planned with two.
func _test_groundhog_plans_with_one_tunnel() -> void:
    var bad := 0
    var compared := 0
    for s in 6:
        var w := _watch(s)
        var rng := RandomNumberGenerator.new()
        rng.seed = 900 + s
        for i in 110:
            w.place("fence", _cell(w, rng.randi_range(1, w.cols - 2), rng.randi_range(1, w.rows - 2)))
        # By hand: on foot all the way, or on foot to some tunnel and on foot behind it.
        var walk := w._map(false, false)
        for c in range(0, w.ground.size(), 3):
            if w.ground[c] != Ground.OPEN or w.corn.has(c):
                continue
            var from_here := w._distances([c] as Array[int], false, w.corn)
            var best: int = walk[c]
            for t in w.ground.size():
                if w.ground[t] != Ground.OPEN or w.corn.has(t) or from_here[t] >= Watch.FAR:
                    continue
                var steps := w._steps_from(t, false, true)
                for i in range(0, steps.size(), 2):
                    if steps[i + 1] > Watch.DIG_SAVES and walk[steps[i]] < Watch.FAR:
                        best = mini(best, from_here[t] + steps[i + 1] + walk[steps[i]])
            compared += int(best < walk[c])
            bad += int(w._dig_map()[c] != best)
    _check("every cell is as far as by hand", bad, 0)
    _check("and tunnels did matter", compared > 0, true)
    _done()


## Under the ground it has a way on as well, and nobody takes it away.
func _test_groundhog_is_not_shut_in_from_below() -> void:
    var w := _watch()
    # A pocket with one opening, beside the open field.
    for c in [[8, 5], [9, 4], [10, 4], [9, 6], [10, 6]]:
        w.place("fence", _cell(w, c[0], c[1]))
    _check("the opening may be closed while nobody is there", w.may_place("fence", _cell(w, 11, 5)), Why.OK)
    var a := _animal_at(w, "groundhog", 7, 5)
    a.wish = INF
    a.digs = false
    a.next = _cell(w, 9, 5)
    a.trick = Trick.DIG
    a.trick_left = 0.1
    _until(w, "it is under the ground", func() -> bool: return a.trick == Trick.UNDER)
    _check("not where it comes up", w.may_place("fence", a.next), Why.ANIMAL)
    _check("nor in its way out", w.may_place("fence", _cell(w, 11, 5)), Why.CLOSES)
    _time_out(w, a)
    _check("it gets to the corn", a.fed, true)
    _done()


func _test_groundhog_walks_where_digging_saves_little() -> void:
    # A wall of three, one with its gap close by, and no wall.
    var w := _watch()
    _two_walls(w, "fence", 3)
    _time_out(w, _animal(w, "groundhog"))
    _check("three are too thick", _count(w.take_events(), "dig"), 0)
    w = _watch()
    for y in range(4, 7):
        w.place("fence", _cell(w, 8, y))
    _time_out(w, _animal(w, "groundhog"))
    _check("a few steps round it", _count(w.take_events(), "dig"), 0)
    w = _watch()
    _two_walls(w)
    _time_out(w, _animal(w, "rabbit"))
    _check("a rabbit does not dig", _count(w.take_events(), "dig"), 0)
    _done()


func _test_groundhog_under_the_ground_is_safe() -> void:
    var w := _watch()
    _two_walls(w)
    var a := _animal(w, "groundhog")
    a.wish = 500.0
    if not _until(w, "it digs", func() -> bool: return a.trick == Trick.DIG):
        return
    w.place("apples", _cell(w, 12, 8))
    w.place("dog", _cell(w, 14, 5))
    _until(w, "it is under the ground", func() -> bool: return a.trick == Trick.UNDER)
    # Whoever threw before that throws in vain.
    var wish := a.wish
    w._startle(a, 50.0)
    w.take_events()
    while a.trick == Trick.UNDER:
        w.step()
    _check("nothing reaches it", a.wish, wish)
    _check("and nobody throws", _count(w.take_events(), "throw"), 0)
    _check("nor did it run", a.scare_left, 0.0)
    _check("no apple is counted for it", a.coming, 0.0)
    _until(w, "the boy sees it again", func() -> bool: return a.coming > 0.0)
    _done()


func _test_groundhog_that_is_startled_stays_on_this_side() -> void:
    var w := _watch()
    _two_walls(w)
    var a := _animal(w, "groundhog")
    a.wish = INF
    if not _until(w, "it digs", func() -> bool: return a.trick == Trick.DIG):
        return
    var cell := a.cell
    _step_for(w, 1.0)
    w._startle(a, 1.0)
    _check("it is where it was", [a.cell, a.next, a.trick], [cell, -1, Trick.NONE])
    w.step()
    _check("and runs", a.scare_left > 0.0, true)
    w.take_events()
    _time_out(w, a)
    _check("then it walks round", [_count(w.take_events(), "dig"), a.fed], [0, true])
    _done()


## On another day other animals come, but it is the same watch.
func _test_the_watches_of_other_days() -> void:
    var usual: Array = Watch.WATCHES["short"]
    for name: String in ["raccoons", "groundhogs", "both"]:
        var waves: Array = Watch.WATCHES[name]
        _check("%s — as many waves" % name, waves.size(), usual.size())
        for i in mini(3, waves.size()):
            _check("%s — wave %d is the usual one" % [name, i + 1], waves[i], usual[i])
        for i in waves.size():
            _check("%s — wave %d comes as quickly" % [name, i + 1], waves[i].all(func(g: Array) -> bool: return g[2] == usual[i][0][2]), true)
        var w := _play_short(_maze_plan(), 1, name)
        print("[night_watch_test] %s: wave %d, %d sheaves" % [name, w.wave, w.sheaves])
        _check("%s — a plain maze wins" % name, w.state, Watch.State.WON)
        _check("%s — who comes" % name, [w.kinds().has("raccoon"), w.kinds().has("groundhog")], [name != "groundhogs", name != "raccoons"])
    for day: String in Watch.DAYS:
        _check("a day has a watch: %s" % day, Watch.WATCHES.has(day) and day != "first", true)
    # One day after the other, over the end of a year too, and back where it began after eight.
    var dates := ["1692-12-28", "1692-12-29", "1692-12-30", "1692-12-31", "1693-01-01", "1693-01-02", "1693-01-03", "1693-01-04"]
    var row: Array = dates.map(func(d: String) -> String: return Watch.of_the_day(d))
    var from := 0
    while from < 8 and row != range(8).map(func(i: int) -> String: return Watch.DAYS[(from + i) % 8]):
        from += 1
    _check("the days follow each other", from < 8, true)
    _check("after eight the first comes again", Watch.of_the_day("1693-01-05"), row[0])
    for bad in ["", "soon", "1692-12", "1692-xx-01"]:
        _check("no day, the usual watch: %s" % bad, Watch.of_the_day(bad), "short")
    _done()


# --- The scarecrow, Moses, and the pause for an upgrade ------------------------


func _test_scarecrow_startles_each_of_them_once() -> void:
    var w := _watch()
    w.place("scarecrow", _cell(w, 8, 4))
    var p: Watch.Piece = w.pieces[0]
    var a := _animal(w, "deer")
    a.wish = 500.0
    var crow := _animal(w, "crow")
    crow.wish = 500.0
    var far := _animal(w, "rabbit", 9)
    far.wish = 500.0
    if not _until(w, "the gust comes", func() -> bool: return _count(w.take_events(), "gust") > 0):
        return
    # The crow is the faster one.
    _check("the crow turns round", [crow.scare_left > 0.0, a.scare_left], [true, 0.0])
    _check("nobody far away", far.scare_left, 0.0)
    _check("then it hangs still", p.wait > 0.0, true)
    p.wait = 0.0
    _time_out(w, a)
    _time_out(w, crow)
    _check("both got past it in the end", [a.fed, crow.fed], [true, true])
    _check("once each", [a.wish, crow.wish], [500.0 - Watch.PIECES["scarecrow"][0]["takes"], 500.0 - Watch.PIECES["scarecrow"][0]["takes"]])
    _check("for who comes while it hangs still there is none", p.known.size(), 2)
    # A crow goes back toward the woods, and not out of the field.
    crow = _animal(w, "crow")
    crow.wish = 500.0
    crow.pos.x = 2.0
    w._startle(crow, 1.0)
    _step_for(w, Watch.SCARE_TIME)
    w.take_events()
    _check("a crow flies back, as far as the woods", crow.pos.x >= 0.5 and crow.pos.x < 0.7, true)
    _step_for(w, 1.0)
    _check("and comes again", crow.pos.x > 1.0, true)
    _done()


## Several of them do not hold anybody for good.
func _test_a_row_of_scarecrows_is_passed() -> void:
    for kind in ["crow", "rabbit"]:
        var w := _watch()
        for x in [6, 8, 10, 12, 14]:
            _check("one stands at %d" % x, [w.place("scarecrow", _cell(w, x, 4)), w.place("scarecrow", _cell(w, x, 6))], [Why.OK, Why.OK])
        var a := _animal(w, kind)
        a.wish = INF
        var t := _time_out(w, a, 90.0)
        _check("a %s gets past ten of them" % kind, a.fed and t > 0.0, true)
        _check("not without a fright", _count(w.take_events(), "gust") > 1, true)
    _done()


func _test_scarecrow_does_not_reach_under_the_ground() -> void:
    var w := _watch()
    _two_walls(w)
    var a := _animal(w, "groundhog")
    a.wish = INF
    _until(w, "it is under the ground", func() -> bool: return a.trick == Trick.UNDER)
    w._put("scarecrow", _cell(w, 9, 7), 2)
    w._put("moses", _cell(w, 12, 5), 0)
    w.take_events()
    w.fire()
    w.step()
    _check("neither he nor Moses", [a.trick, a.scare_left, _count(w.take_events(), "gust")], [Trick.UNDER, 0.0, 0])
    _done()


func _test_moses_fires_when_he_is_told() -> void:
    var w := _watch()
    _check("nobody there to fire", [w.may_fire(), w.fire()], [false, false])
    _check("Moses comes", w.place("moses", _cell(w, 10, 5)), Why.OK)
    _check("and there is one of him", w.place("moses", _cell(w, 12, 5)), Why.ONE_MOSES)
    var near: Array = []
    for what in [["rabbit", 6, 4], ["deer", 8, 7], ["raccoon", 13, 5]]:
        var a := _animal_at(w, what[0], what[1], what[2])
        a.wish = 500.0
        near.append(a)
    var crow := _animal(w, "crow")
    crow.pos = Vector2(7.5, 5.5)
    crow.wish = 500.0
    near.append(crow)
    var far := _animal_at(w, "rabbit", 2, 5)
    far.wish = 500.0
    var weak := _animal_at(w, "rabbit", 9, 7)
    weak.wish = 1.0
    _step_for(w, 0.2)
    _check("not by himself", near.any(func(a: Watch.Animal) -> bool: return a.scare_left > 0.0), false)
    var acorns := w.acorns
    _check("now", [w.may_fire(), w.fire()], [true, true])
    _check("all who hear it run, the crow too", near.all(func(a: Watch.Animal) -> bool: return a.scare_left > 0.0), true)
    _check("and wish for less", near.all(func(a: Watch.Animal) -> bool: return is_equal_approx(a.wish, 500.0 - Watch.PIECES["moses"][0]["takes"])), true)
    _check("not who is far away", [far.scare_left, far.wish], [0.0, 500.0])
    _check("one had enough and goes home", [weak.gone, w.leaving.has(weak), w.animals.has(weak), w.acorns], [true, true, false, acorns + 1])
    _check("he has to load", [w.may_fire(), w.fire()], [false, false])
    _step_for(w, Watch.PIECES["moses"][0]["every"] - 0.5)
    _check("for a good while", w.may_fire(), false)
    # His shot also frightens who has just recovered from another fright.
    var late := _animal_at(w, "rabbit", 9, 6)
    late.wish = 500.0
    w._startle(late, 1.0)
    late.scare_left = 0.0
    w._startle(late, 1.0)
    _check("not a dog, so soon", late.scare_left, 0.0)
    w.pieces[0].wait = 0.0
    w.fire()
    _check("but Moses", late.scare_left > 0.0, true)
    w.pieces[0].wait = 0.5
    # To sell him and have him back does not load the musket.
    w.sell(w.pieces[0])
    w.place("moses", _cell(w, 10, 5))
    _check("not loaded by selling him", w.may_fire(), false)
    _step_for(w, 0.6)
    _check("and then he can again", w.may_fire(), true)
    w._end(Watch.State.WON)
    _check("not after the end", w.fire(), false)
    _done()


## A piece does nothing while it is made better.
func _test_an_upgrade_takes_time() -> void:
    for kind: String in Watch.PIECES:
        var levels: Array = Watch.PIECES[kind]
        for i in levels.size():
            _check("%s level %d: a pause, but for the first" % [kind, i], levels[i].get("pause", 0.0) > 0.0, i > 0)
    var w := _watch()
    w.place("apples", _cell(w, 8, 4))
    var boy: Watch.Piece = w.pieces[0]
    var a := _animal_at(w, "rabbit", 8, 5)
    a.wish = INF
    a.eat_left = INF  # it stays where it is
    _check("better", w.improve(boy), Why.OK)
    _check("not twice at once", w.improve(boy), Why.BUSY)
    w.take_events()
    _step_for(w, 5.9)
    _check("he throws nothing", _count(w.take_events(), "throw"), 0)
    _step_for(w, 0.3)
    var events := w.take_events()
    _check("then he does, and better", [_count(events, "better"), _count(events, "throw") > 0, w.stats(boy)["takes"]], [1, true, Watch.PIECES["apples"][1]["takes"]])
    # Smoke, scarecrow and musket.
    w = _watch()
    for what in [["smoke", 8, 4], ["scarecrow", 9, 4], ["moses", 10, 4]]:
        w.place(what[0], _cell(w, what[1], what[2]))
    for p in w.pieces:
        w.improve(p)
    a = _animal_at(w, "rabbit", 9, 5)
    a.wish = INF
    a.eat_left = INF
    _step_for(w, 2.0)
    _check("no smoke, no gust, no shot", [a.slow, a.scare_left, w.may_fire(), w.fire()], [1.0, 0.0, false, false])
    # A raccoon finds nothing to do there.
    w = _watch()
    w.place("smoke", _cell(w, 8, 4))
    w.pieces[0].busy = INF
    a = _animal(w, "raccoon")
    a.wish = INF
    _time_out(w, a)
    _check("not for a raccoon", _count(w.take_events(), "push"), 0)
    _done()


func _test_an_upgrade_calls_them_home() -> void:
    for kind in ["dog", "duck"]:
        var w := _watch()
        w.place(kind, _cell(w, 10, 4))
        var p: Watch.Piece = w.pieces[0]
        var r: Watch.Runner = p.runners[0]
        var a := _animal_at(w, "deer", 6, 5)
        a.wish = INF
        if not _until(w, "the %s is out" % kind, func() -> bool: return r.run == Run.OUT or r.run == Run.GO_SIT):
            return
        w.improve(p)
        _check("the %s turns round" % kind, r.run, Run.BACK)
        _until(w, "the %s is home" % kind, func() -> bool: return r.run == Run.REST, 6.0)
        # There is always somebody to chase, and it stays at home until the pause is over.
        _check("the %s is home before the pause is over" % kind, p.busy > 2.0, true)
        r.wait = 0.0
        var out_early := false
        for i in roundi(20.0 / Watch.STEP):
            if p.busy <= 0.0:
                break
            a = _animal_at(w, "deer", 7, 5)
            a.wish = INF
            w.animals = [a] as Array[Watch.Animal]
            w.step()
            out_early = out_early or (p.busy > 0.0 and r.run != Run.REST)
        _check("the %s stays at home" % kind, [out_early, p.busy], [false, 0.0])
        _until(w, "the %s goes out again" % kind, func() -> bool: return r.run != Run.REST, 1.0)
    # The duck that sits on the way gets up, and the way is open again.
    var w := _watch()
    w.place("duck", _cell(w, 10, 4))
    var duck: Watch.Runner = w.pieces[0].runners[0]
    duck.run = Run.GO_SIT
    duck.sit = _cell(w, 10, 6)
    w._sit_down(duck)
    _check("it sits", w.ground[_cell(w, 10, 6)], Ground.DUCK)
    w.improve(w.pieces[0])
    _check("it gets up", [duck.run, w.ground[_cell(w, 10, 6)]], [Run.BACK, Ground.OPEN])
    _done()


func _test_no_second_moses_out_of_saved_data() -> void:
    var w := _rested()
    w.place("moses", _cell(w, 18, 2))
    var data := w.save()
    _check("one is fine", Watch.carry_on(data) != null, true)
    data["pieces"].append({"kind": "moses", "cell": _cell(w, 18, 8), "level": 0})
    _check("two are not", Watch.carry_on(data), null)
    _done()


# --- Acorns, waves, the end ----------------------------------------------------


func _test_acorns_pay_for_pieces() -> void:
    var w: Watch = Watch.start("corn", "short", 1)
    w.acorns = 12
    _check("too dear", w.place("dog", _cell(w, 5, 5)), Why.ACORNS)
    _check("an apple thrower", w.place("apples", _cell(w, 5, 5)), Why.OK)
    _check("paid", w.acorns, 2)
    var p: Watch.Piece = w.pieces[0]
    _check("no acorns to improve it", w.improve(p), Why.ACORNS)
    _check("still the first level", p.level, 0)
    w.acorns = 20
    _check("now it can", w.improve(p), Why.OK)
    _check("paid again", w.acorns, 0)
    _check("worth three quarters of 30", w.worth(p), 22)
    _check("sold", w.sell(p), true)
    _check("the acorns", w.acorns, 22)
    _check("not sold twice", [w.sell(p), w.acorns], [false, 22])
    _check("not improved after that", w.improve(p), Why.UNKNOWN)
    _done()


## The first round is a choice, and Moses pays for each wave that is over.
func _test_a_choice_at_the_start_and_pay_for_each_wave() -> void:
    var w: Watch = Watch.start("corn", "short", 1)
    var one_of_each := 0
    for kind: String in Watch.PIECES:
        one_of_each += int(Watch.PIECES[kind][0]["cost"])
        _check("%s can be the first, but for Moses" % kind, w.may_place(kind, _cell(w, 5, 5)), Why.OK if kind != "moses" else Why.ACORNS)
    _check("one of everything is too much", w.acorns * 2 < one_of_each, true)
    w.sheaves = Watch.SHEAVES
    var before := w.acorns
    w.send_next()
    w.step()
    _check("not while they are out", w.acorns, before)
    for a in w.animals:
        a.gone = true
    if not _until(w, "the first wave is over", func() -> bool: return w._queue.is_empty() and w.animals.is_empty()):
        return
    _check("paid once", [w.acorns, _count(w.take_events(), "pay")], [before + Watch.WAVE_PAY, 1])
    _step_for(w, 1.0)
    _check("and no more", w.acorns, before + Watch.WAVE_PAY)
    # Called while they are out: paid as the next one begins.
    w.send_next()
    if not _until(w, "the second wave is out", func() -> bool: return w._queue.is_empty()):
        return
    _check("somebody is still out", w.animals.is_empty(), false)
    w.take_events()
    w.send_next()
    _check("paid for the second", [w.acorns, _count(w.take_events(), "pay")], [before + 2 * Watch.WAVE_PAY, 1])
    # The last one pays for the one before, and nothing for itself.
    w = _watch()
    w.wave = w.waves_total() - 1
    w._owed = Watch.WAVE_PAY
    w.send_next()
    _check("paid for the one before the last", _count(w.take_events(), "pay"), 1)
    w._queue.clear()
    _step_for(w, 1.0)
    _check("won", [w.state, _count(w.take_events(), "pay")], [Watch.State.WON, 0])
    _done()


func _test_waves_come_and_can_be_called() -> void:
    var w := _watch()
    _step_for(w, 60.0)
    _check("the first wave waits to be called", [w.wave, w.animals.size()], [0, 0])
    _check("called", w.send_next(), true)
    _check("no points for the first", w.points, 0)
    w.step()
    _check("one comes out at once", w.animals.size(), 1)
    _check("not the next wave while this one comes out", w.send_next(), false)
    var all_out := func() -> bool: return w._queue.is_empty()
    if not _until(w, "the first wave comes out", all_out):
        return
    _check("early", w.send_next(), true)
    _check("points for the seconds", w.points, roundi(Watch.WAVE_GAP) * Watch.EARLY_POINTS)
    if not _until(w, "the second wave comes out", all_out):
        return
    _step_for(w, Watch.WAVE_GAP - 0.5)
    _check("the next is not there yet", w.wave, 2)
    _step_for(w, 1.0)
    _check("it comes by itself", w.wave, 3)
    _done()


func _test_each_wave_wishes_for_more() -> void:
    var w := _watch()
    w.wave = 1
    _check("the first wave as in the table", w._come_out("rabbit").wish, 10.0)
    w.wave = 3
    _check("the third more", is_equal_approx(w._come_out("rabbit").wish, 10.0 * 1.12 * 1.12), true)
    _done()


func _test_corn_runs_out() -> void:
    var w := _watch()
    w.sheaves = 2
    for i in 4:
        _animal(w, "rabbit")
    _step_for(w, 12.0)
    _check("lost", [w.state, w.sheaves], [Watch.State.LOST, 0])
    _check("told once", _count(w.take_events(), "over"), 1)
    _check("nothing more is built", w.place("apples", _cell(w, 5, 5)), Why.OVER)
    _check("no more waves", w.send_next(), false)
    _done()


## What a watch looks like in numbers, to compare two.
func _digest(w: Watch) -> Array:
    var out := [w.state, w.sheaves, w.acorns, w.points, w.wave, snappedf(w.clock, 0.001)]
    for a in w.animals:
        out.append([a.kind, a.pos, a.wish])
    for p in w.pieces:
        for r in p.runners:
            out.append([r.pos, r.run])
    return out


func _play(rng_seed: int, dt: float, seconds: float) -> Array:
    var w := _watch(rng_seed)
    _wall(w, 6, [2])
    w.place("duck", _cell(w, 8, 4))
    w.place("dog", _cell(w, 8, 8))
    w.send_next()
    # Whole steps are counted, so that both hand over the same time.
    var steps := roundi(seconds / Watch.STEP)
    var per := roundi(dt / Watch.STEP)
    var trace := []
    for i in range(0, steps, per):
        w.update(per * Watch.STEP + 0.000001)
        # Every ten seconds: at a single moment the field may be empty in every watch.
        if (i + per) % 300 == 0:
            trace.append(_digest(w))
    return trace


func _test_same_seed_same_watch() -> void:
    var one := _play(7, Watch.STEP, 100.0)
    _check("the same again", _play(7, Watch.STEP, 100.0), one)
    _check("the same with a slow picture", _play(7, Watch.STEP * 3.0, 100.0), one)
    _check("another seed is another watch", _play(8, Watch.STEP, 100.0) == one, false)
    _done()


func _test_long_pause_loses_no_corn() -> void:
    var w := _watch()
    _animal(w, "rabbit")
    w.update(3600.0)
    _check("an hour away is a moment", w.clock > 0.0 and w.clock <= Watch.MAX_CATCH_UP, true)
    _check("no corn lost", w.sheaves, Watch.SHEAVES)
    var before := w.clock
    w.update(-5.0)
    _check("time does not run back", w.clock, before)
    _done()


# --- Putting a watch away ----------------------------------------------------


## A watch with a maze, at rest after its first wave.
func _rested() -> Watch:
    var w := _watch(99)
    _wall(w, 6, [2])
    w.place("duck", _cell(w, 8, 4))
    w.improve(w.pieces[-1])
    w.send_next()
    w.step()
    _until(w, "the field is empty", w.resting)
    return w


func _test_put_away_and_carry_on() -> void:
    var w := _rested()
    var text := JSON.stringify(w.save())
    var back: Watch = Watch.carry_on(JSON.parse_string(text))
    _check("there is a watch", back != null, true)
    _check("the same corn, acorns, points and wave",
        [back.sheaves, back.acorns, back.points, back.wave], [w.sheaves, w.acorns, w.points, w.wave])
    _check("the same time to the next wave", is_equal_approx(back.to_next, w.to_next), true)
    _check("the same maze", back.ground, w.ground)
    _check("the same ways", back._map(false, false), w._map(false, false))
    _check("the same luck", back._rng.state, w._rng.state)
    _check("the next ones wait in the same place", [back.awaited(), back.awaited().is_empty()], [w.awaited(), false])
    _check("the levels too", back.pieces[-1].level, 1)
    _check("whole numbers stay whole", back.acorns is int and back.wave is int, true)
    var again: Watch = Watch.carry_on(JSON.parse_string(text))
    for i in 1500:
        back.step()
        again.step()
    _check("carried on twice, the same watch twice", _digest(again), _digest(back))
    # The watch that was put away goes on the same way, once everybody is in their place.
    for piece in w.pieces:
        piece.wait = 0.0
        for runner in piece.runners:
            w._stand_up(runner)
            runner.run = Run.REST
            runner.pos = piece.pos
            runner.wait = 0.0
    for i in 1500:
        w.step()
    _check("and the same as without the pause", _digest(w), _digest(back))
    _check("and it does go on", back.wave > 1, true)
    var fresh: Watch = Watch.start("corn", "short", 5)
    _check("before the first wave too", Watch.carry_on(fresh.save()) != null, true)
    _done()


## The saved watch does not only know the two gaps: it goes on out of the same cells.
func _test_put_away_before_two_gaps() -> void:
    var w := _watch(31)
    while w.wave < Watch.TWO_GAPS_FROM - 1:
        _wave_comes_out(w)
    var back: Watch = Watch.carry_on(JSON.parse_string(JSON.stringify(w.save())))
    _check("two gaps are next", [back.awaited().size(), back.awaited()], [2, w.awaited()])
    while w.wave < w.waves_total():
        _check("wave %d: out of the same cells" % (w.wave + 1), _wave_comes_out(back), _wave_comes_out(w))
        _check("and the same gaps after it", back.awaited(), w.awaited())
    _done()


func _test_put_away_only_at_rest() -> void:
    var w := _watch()
    w.send_next()
    _check("not while a wave comes out", w.save(), {})
    w.step()
    _check("not with an animal out", w.save(), {})
    w.sheaves = 0
    w.step()
    _check("not when it is over", w.save(), {})
    _done()


func _test_bad_data_makes_no_watch() -> void:
    var good := _rested().save()
    _check("the good one is good", Watch.carry_on(good) != null, true)
    _check("nothing", Watch.carry_on({}), null)
    for key: String in good:
        var without := good.duplicate(true)
        without.erase(key)
        _check("without %s" % key, Watch.carry_on(without), null)
    var bad := {
        "version": 1, "field": "moon", "watch": 7, "rng": "abc", "wave": 15, "to_next": -1.0,
        "clock": INF, "sheaves": 0, "acorns": "many", "points": NAN, "pieces": "none", "gaps": 1,
    }
    for key: String in bad:
        var one := good.duplicate(true)
        one[key] = bad[key]
        _check("bad %s" % key, Watch.carry_on(one), null)
    for key: String in ["wave", "sheaves", "acorns", "points", "clock", "to_next"]:
        var one := good.duplicate(true)
        one[key] = 1e300
        _check("%s past all numbers" % key, Watch.carry_on(one), null)
    for key: String in ["version", "wave", "sheaves", "acorns", "points"]:
        var one := good.duplicate(true)
        one[key] += 0.5
        _check("half a %s" % key, Watch.carry_on(one), null)
    var late := good.duplicate(true)
    late["to_next"] = Watch.WAVE_GAP + 1.0
    _check("a wave too far off", Watch.carry_on(late), null)
    var luck := good.duplicate(true)
    luck["rng"] = "99999999999999999999999"
    _check("luck past 64 bits", Watch.carry_on(luck), null)
    var more := good.duplicate(true)
    more["sheaves"] = Watch.SHEAVES + 1
    _check("more corn than there is", Watch.carry_on(more), null)
    # [waves that are over, gaps of the next one]: no gaps at all, and then what the rules never do.
    for row: Array in [[5, []], [5, [3]], [5, [-1]], [5, [0.5]], [5, ["north"]], [12, [1, 1]], [12, [2, 0]], [12, [0, 1, 2]],
            [0, [0, 2]], [0, [0]], [2, [2]], [3, [1]], [3, [0, 2]], [9, [0, 1]], [10, [1]]]:
        var one := good.duplicate(true)
        one["wave"] = row[0]
        one["gaps"] = row[1]
        _check("after %d waves out of the gaps %s" % row, Watch.carry_on(one), null)
    for row: Array in [[0, [1]], [2, [1]], [3, [0]], [4, [1]], [9, [2]], [10, [0, 1]], [14, [0, 2]]]:
        var one := good.duplicate(true)
        one["wave"] = row[0]
        one["gaps"] = row[1]
        _check("but after %d waves out of %s" % row, Watch.carry_on(one) != null, true)
    # Mazes that could not have been built.
    var closed: Array = []
    for y in range(1, 10):
        closed.append({"kind": "apples", "cell": 5 + y * 22, "level": 0})
    var rows := {
        "a closed way": closed,
        "two in one cell": [closed[0], closed[0]],
        "a piece in the woods": [{"kind": "apples", "cell": 0, "level": 0}],
        "a piece off the field": [{"kind": "apples", "cell": 9999, "level": 0}],
        "an unknown piece": [{"kind": "cannon", "cell": 30, "level": 0}],
        "a level too high": [{"kind": "apples", "cell": 30, "level": 3}],
        "a level below the first": [{"kind": "apples", "cell": 30, "level": -1}],
        "half a cell": [{"kind": "apples", "cell": 30.5, "level": 0}],
        "half a level": [{"kind": "apples", "cell": 30, "level": 0.5}],
        "no piece at all": ["apples"],
    }
    for what: String in rows:
        var one := good.duplicate(true)
        one["pieces"] = rows[what]
        _check(what, Watch.carry_on(one), null)
    _done()


# --- Whole watches -----------------------------------------------------------


## Full walls of fence, two cells apart, with gaps by turns at the top and the bottom, and
## throwers in them from the middle rows outward: [piece, x, y] in the order of building.
func _maze_plan() -> Array:
    var plan: Array = [["apples", 8, 5], ["apples", 10, 5], ["apples", 8, 4]]
    for x: int in [8, 10, 6, 12, 4, 14]:
        var gap := 1
        if x % 4 == 2:
            gap = 9
        for d: int in [0, 1, -1, 2, -2, 3, -3, 4, -4]:
            if 5 + d != gap:
                plan.append(["fence", x, 5 + d])
    for d: int in [0, 1, -1, 2, -2, 3, -3]:
        for x: int in [8, 10, 6, 12]:
            plan.append(["apples", x, 5 + d])
    return plan


## Two rows of throwers along the straight way, and two more behind them.
func _row_plan() -> Array:
    var plan: Array = []
    for off: int in [1, 2]:
        for x in range(4, 18):
            plan.append(["apples", x, 5 - off])
            plan.append(["apples", x, 5 + off])
    return plan


## Builds as much of the plan as there are acorns for. A thrower takes a fence's place.
## A cell with an animal in it is tried again the next time; any other refusal is a fault
## of the plan.
func _build(w: Watch, plan: Array) -> void:
    while not plan.is_empty():
        var c := _cell(w, plan[0][1], plan[0][2])
        var there := w.piece_at(c)
        if there != null and (there.kind == plan[0][0] or plan[0][0] == "fence"):
            plan.pop_front()
            continue
        if w.acorns < int(Watch.PIECES[plan[0][0]][0]["cost"]):
            return
        if there != null:
            w.sell(there)
        var why := w.place(plan[0][0], c)
        if why == Why.ANIMAL:
            return
        _check("the plan's %s" % [plan[0]], why, Why.OK)
        plan.pop_front()


## How many of 20 rabbits, with the wish of wave `level`, get to the corn past what 300
## acorns build. They come `apart` seconds after each other.
func _get_past(plan: Array, level: int, rng_seed: int, apart := 0.25) -> int:
    var w := _watch(rng_seed)
    w.acorns = 300
    _build(w, plan)
    w.wave = level
    w.to_next = INF  # only these 20
    for i in 20:
        w._queue.append(["rabbit", apart])
    for i in roundi(180.0 / Watch.STEP):
        w.sheaves = Watch.SHEAVES
        w.step()
    var events := w.take_events()
    _check("all 20 went home or ate", _count(events, "ate") + _count(events, "home"), 20)
    return _count(events, "ate")


## The point of the game. When this fails after a change of the numbers, the maze is
## no longer worth building.
func _test_a_maze_holds_more_than_a_row() -> void:
    var maze := _get_past(_maze_plan(), 18, 3)
    var row := _get_past(_row_plan(), 18, 3)
    print("[night_watch_test] past the maze %d of 20, past the row %d" % [maze, row])
    _check("for the same acorns a maze holds more than a row", maze + 3 <= row, true)
    # Also as far apart as the rabbits of the last wave of only rabbits really come. Both hold
    # that wave itself; stronger rabbits show which of the two has more in reserve.
    var apart: float = Watch.WATCHES["short"][12][0][2]
    maze = _get_past(_maze_plan(), 24, 3, apart)
    row = _get_past(_row_plan(), 24, 3, apart)
    print("[night_watch_test] %.2f s apart: past the maze %d of 20, past the row %d" % [apart, maze, row])
    _check("and at the pace of the watch", maze + 3 <= row, true)
    _done()


## What the pot is for. Six boys in a maze, and in the middle of them one more piece.
func _test_a_pot_among_boys_holds_more_rabbits_than_a_boy() -> void:
    var past := {}
    for kind: String in ["apples", "smoke"]:
        past[kind] = 0
        for level: int in [10, 12, 13]:
            var plan: Array = [[kind, 10, 4]]
            for c: Array in [[8, 5], [10, 5], [6, 5], [12, 5], [8, 6], [10, 6]]:
                plan.append(["apples", c[0], c[1]])
            for x: int in [6, 8, 10, 12]:
                for y in range(1, 10):
                    var gap := 9 if x % 4 == 2 else 1
                    if y != gap and [x, y] != [10, 4]:
                        plan.append(["fence", x, y])
            past[kind] += _get_past(plan, level, 3)
    print("[night_watch_test] past six boys and a boy %d of 60, and a pot %d" % [past["apples"], past["smoke"]])
    _check("a pot holds more rabbits than one more boy", past["smoke"] + 3 <= past["apples"], true)
    _done()


## Plays the short watch with the acorns it gives. Waves come by themselves.
## A player's first watch (LLM-1716): short, lost by nobody who puts up a few boys, and even
## somebody who does nothing sees it to its end.
func _test_the_first_watch_is_for_beginners() -> void:
    for rng_seed in [1, 2, 3, 4]:
        var boys := []
        for x in [6, 9, 12, 15]:
            boys.append(["apples", x, 4])
        var w := _play_short(boys, rng_seed, "first")
        _check("a few boys hold it", [w.state, w.wave, w.sheaves > Watch.SHEAVES / 2], [Watch.State.WON, 5, true])
        _check("in less than four minutes", w.clock < 240.0, true)
        var idle := _play_short([], rng_seed, "first")
        _check("without any piece it ends too", idle.state != Watch.State.ON, true)
    _done()


func _play_short(plan: Array, rng_seed: int, watch := "short") -> Watch:
    var w: Watch = Watch.start("corn", watch, rng_seed)
    for i in roundi(1200.0 / Watch.STEP):
        if w.state != Watch.State.ON:
            break
        # Twice a second is often enough to build.
        if roundi(w.clock / Watch.STEP) % 15 == 0:
            _build(w, plan)
            if plan.is_empty():
                for p in w.pieces:
                    w.improve(p)
        if w.wave == 0:
            w.send_next()
        w.step()
    return w


func _test_short_watch_needs_pieces() -> void:
    var w := _play_short([], 1)
    _check("nobody watches: the corn is gone", w.state, Watch.State.LOST)
    _done()


func _test_short_watch_can_be_won() -> void:
    for s in 2:
        var w := _play_short(_maze_plan(), s)
        print("[night_watch_test] short watch, seed %d: wave %d, %d sheaves, %d acorns, %d points, %d s"
            % [s, w.wave, w.sheaves, w.acorns, w.points, roundi(w.clock)])
        _check("a plain maze wins, seed %d" % s, w.state, Watch.State.WON)
    _done()
