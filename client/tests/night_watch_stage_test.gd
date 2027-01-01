extends SceneTree

## Headless harness for the stage of the night watch (LLM-1622), night_watch_stage.gd:
## what it would draw, from watches that are really played. Nothing is drawn.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/night_watch_stage_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Watch = preload("res://scripts/night_watch.gd")
const Stage = preload("res://scripts/night_watch_stage.gd")
const Art = preload("res://scripts/night_watch_art.gd")
const Cells = preload("res://scripts/night_watch_cells.gd")
const Run = Watch.Run

const TESTS := [
    "_test_whole_watches_in_every_season",
    "_test_fences_join",
    "_test_fences_join_at_corners",
    "_test_a_jump_is_drawn_where_it_is",
    "_test_corn_that_is_eaten_is_gone",
    "_test_the_crib_gets_emptier",
    "_test_a_watch_that_is_carried_on",
    "_test_the_boy",
    "_test_nobody_is_at_home_and_out",
    "_test_eyes_where_the_next_ones_wait",
    "_test_one_thought_at_a_time",
    "_test_an_acorn_for_each_one_sent_home",
    "_test_cells_under_the_finger",
    "_test_an_apple_keeps_its_way",
    "_test_opening_counts_nothing_twice",
    "_test_the_end",
    "_test_two_ducks",
    "_test_the_sitting_duck_looks_at_them",
    "_test_moses_pays",
    "_test_the_nearest_sheaf",
    "_test_stars_for_the_level",
    "_test_scarecrow_and_moses",
    "_test_a_piece_that_is_made_better",
    "_test_a_raccoon_robs_the_boy",
    "_test_a_raccoon_tips_the_pot",
    "_test_a_groundhog_goes_under",
]

var _checks := 0
var _failures := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _current = t
        call(t)
    for m in get_method_list():
        var n: String = m["name"]
        if n.begins_with("_test_"):
            _check("harness — %s ran to completion" % n, _completed.has(n), true)
    await _draws_in_the_tree()
    await _the_ground_follows()
    print("\n[night_watch_stage_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[night_watch_stage_test] ALL PASS")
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


func _stage(season := "summer", snowy := false, rich := 100000) -> Stage:
    var w := Watch.start("corn", "short", 7)
    w.acorns = rich
    var s := Stage.new()
    s.size = Vector2(1056, 484)
    s.open(w, season, snowy)
    return s


func _cell(s: Stage, x: int, y: int) -> int:
    return y * s.watch.cols + x


func _all(s: Stage, who: String, move := "") -> Array:
    return s.pictures().filter(func(p: Stage.Picture) -> bool: return p.who == who and (move == "" or p.move == move))


func _play(s: Stage, seconds: float) -> void:
    for i in roundi(seconds * 30.0):
        s.advance(1.0 / 30.0)


## One animal on this cell that nothing sends home.
func _one(s: Stage, kind: String, x: int, y: int) -> Watch.Animal:
    var a: Watch.Animal = s.watch._come_out(kind)
    a.cell = _cell(s, x, y)
    a.pos = s.watch.middle(a.cell)
    a.wish = INF
    return a


## A maze with all five kinds of pieces in it.
func _build(s: Stage) -> void:
    for column in [[5, 1, 7], [9, 3, 9], [13, 1, 7], [17, 3, 9]]:
        for y in range(column[1], column[2] + 1):
            var kind := "fence"
            if y == 5:
                kind = {5: "apples", 9: "dog", 13: "smoke", 17: "duck"}[column[0]]
            elif y == 3 or y == 7:
                kind = "apples"
            _check("%s stands in %d, %d" % [kind, column[0], y], s.watch.place(kind, _cell(s, column[0], y)), Watch.Why.OK)


func _test_whole_watches_in_every_season() -> void:
    var sheets := {}
    var seen := {}
    for look in [["spring", false], ["summer", false], ["autumn", false], ["winter", false], ["winter", true], ["", false]]:
        var s := _stage(look[0], look[1])
        s.watch._waves = Watch.WATCHES["both" if look[1] or look[0] == "summer" else "short"]
        _build(s)
        var wrong := 0
        var unsorted := 0
        var coarse := 0
        s.watch.send_next()
        for i in 1600:
            s.advance(1.0 / 30.0)
            if s.watch.may_send():
                s.watch.send_next()
            if i % 4:
                continue
            var last := -INF
            for p in s.pictures():
                if not sheets.has(p.sheet):
                    var t: Texture2D = load(p.sheet)
                    sheets[p.sheet] = Rect2(Vector2.ZERO, t.get_size())
                if not sheets[p.sheet].encloses(p.region) or not p.region.has_area() or not p.at.is_finite() or not p.at.has_area():
                    wrong += 1
                # The smoke is the village's.
                if p.who != "puff" and p.region.size != p.at.size * Cells.DENSITY:
                    coarse += 1
                if p.depth > 0.0:
                    if p.depth < last:
                        unsorted += 1
                    last = p.depth
                seen["%s/%s" % [p.who, p.move]] = true
        _check("%s: every picture is on its sheet" % [look], wrong, 0)
        _check("%s: every picture is as fine as its sheet" % [look], coarse, 0)
        _check("%s: the nearest is drawn last" % [look], unsorted, 0)
        _check("%s: something came" % [look], s.watch.wave > 3, true)
        s.free()
    for what in ["rabbit/walk", "rabbit/eat", "rabbit/home", "raccoon/walk", "groundhog/walk", "buck/flee", "crow/walk", "buck/jump", "doe/walk", "dog/run", "duck/run", "duck/back",
            "boy/throw", "boy/ready", "boy/idle", "boy_cold/throw", "kennel/out", "kennel_snow/home", "pot/smoke", "apple/fly", "acorn/falls", "bubble/corn", "puff/", "tree/"]:
        _check("%s has been drawn" % what, seen.has(what), true)
    _done()


func _test_fences_join() -> void:
    var s := _stage()
    for c in [[4, 4], [5, 4], [6, 4], [5, 3], [5, 5], [9, 8]]:
        s.watch.place("fence", _cell(s, c[0], c[1]))
    s.watch.place("apples", _cell(s, 7, 4))
    s.watch.place("fence", _cell(s, 7, 5))
    s.watch.place("fence", _cell(s, 7, 3))
    _check("a cross", _fence_at(s, 5, 4), "15")
    _check("an end", _fence_at(s, 4, 4), "2")
    _check("up to the boy", _fence_at(s, 6, 4), "10")
    _check("not over his feet", _fence_at(s, 7, 5), "0")
    _check("but down behind him", _fence_at(s, 7, 3), "4")
    _check("alone", _fence_at(s, 9, 8), "0")
    # A fence that is only aimed at: the ones beside it reach over, and nothing is built.
    var built := s.watch.pieces.size()
    s.joining = _cell(s, 10, 8)
    _check("it reaches over", _fence_at(s, 9, 8), "2")
    _check("the aimed one joins too", _aimed(s), "8")
    s.joining = _cell(s, 9, 9)
    _check("down to it", _fence_at(s, 9, 8), "4")
    _check("and up from it", _aimed(s), "1")
    s.joining = _cell(s, 10, 9)
    _check("across a corner", [_fence_at(s, 9, 8), _aimed(s)], ["se", "nw"])
    s.joining = _cell(s, 7, 6)
    _check("under a fence under a boy", [_fence_at(s, 7, 5), _aimed(s)], ["4", "1"])
    s.joining = -1
    _check("as before when nobody aims", [_fence_at(s, 9, 8), _fence_at(s, 7, 5)], ["0", "0"])
    _check("nothing was built", [s.watch.pieces.size(), _all(s, "fence").size()], [built, built - 1])
    # The last cell of a row and the first of the next one are not beside each other.
    s.watch.pieces.clear()
    s.watch._put("fence", _cell(s, s.watch.cols - 1, 7), 0)
    s.watch._put("fence", _cell(s, 0, 8), 0)
    _check("not round the edge", _all(s, "fence").map(func(p: Stage.Picture) -> String: return p.move), ["0", "0"])
    # But along every edge of the field two that touch at a corner are joined.
    var right := s.watch.cols - 1
    var low := s.watch.rows - 1
    for pair in [[0, 4, 1, 5, "se", "nw"], [right, 4, right - 1, 5, "sw", "ne"], [6, 0, 7, 1, "se", "nw"], [6, low - 1, 7, low, "se", "nw"]]:
        s.watch.pieces.clear()
        s.watch._put("fence", _cell(s, pair[0], pair[1]), 0)
        s.watch._put("fence", _cell(s, pair[2], pair[3]), 0)
        _check("at the edge %s" % [pair], [_fence_at(s, pair[0], pair[1]), _fence_at(s, pair[2], pair[3])], [pair[4], pair[5]])
    s.watch.pieces.clear()
    s.watch._put("fence", _cell(s, right, 6), 0)
    s.watch._put("fence", _cell(s, 0, 8), 0)
    _check("nor across a corner there", _all(s, "fence").map(func(p: Stage.Picture) -> String: return p.move), ["0", "0"])
    s.free()
    _done()


## Fences that touch at a corner are a wall, and look like one.
func _test_fences_join_at_corners() -> void:
    for snowy in [false, true]:
        var s := _stage("winter" if snowy else "summer", snowy)
        var w := s.watch
        for c in [[4, 3], [5, 4], [6, 3], [7, 3], [6, 5]]:
            w._put("fence", _cell(s, c[0], c[1]), 0)
        _check("the end of a slant", _fence_at(s, 4, 3), "se")
        _check("the middle, the farthest first", _fence_at(s, 5, 4), "nw+ne+se")
        _check("from a slant into a row", _fence_at(s, 6, 3), "2+sw")
        _check("the other end", _fence_at(s, 6, 5), "nw")
        _check("a row is not touched by it", _fence_at(s, 7, 3), "8")
        # With a fence between them they are joined by way of that one.
        w._put("fence", _cell(s, 5, 5), 0)
        _check("no corner where a fence is between", [_fence_at(s, 5, 4), _fence_at(s, 6, 5)], ["nw+ne+4", "8"])
        # A piece that is no fence has no rails to take.
        w._put("apples", _cell(s, 8, 4), 0)
        _check("not to a boy", _fence_at(s, 7, 3), "8")
        s.free()
    # What looks like a wall is one: nobody walks through between two that are joined.
    var t := _stage()
    t.watch._put("fence", _cell(t, 8, 4), 0)
    t.watch._put("fence", _cell(t, 9, 5), 0)
    var steps: PackedInt32Array = t.watch._steps_from(_cell(t, 9, 4), false)
    var to := []
    for i in range(0, steps.size(), 2):
        to.append(steps[i])
    _check("nobody walks through", to.has(_cell(t, 8, 5)), false)
    t.free()
    _done()


## How the fence in that cell is drawn, the farthest picture first: "2+sw" has rails to the
## east and to the south-west corner. "" for none.
func _fence_at(s: Stage, x: int, y: int) -> String:
    var moves: Array[String] = []
    for p: Stage.Picture in s.pictures():
        if not p.who.begins_with("fence"):
            continue
        var foot := p.at.position - Art.look(p.who, p.move, "south", 0.0).at.position - Vector2(0, Stage.FOOT)
        if Vector2i((foot / Stage.CELL).floor()) == Vector2i(x, y):
            moves.append(p.move)
    return "+".join(moves)


func _aimed(s: Stage) -> String:
    return "+".join(s.fence_looks(s.joining).map(func(l: Art.Look) -> String: return l.move))


func _test_a_jump_is_drawn_where_it_is() -> void:
    var s := _stage()
    var w := s.watch
    for y in range(1, 9):
        w.place("fence", _cell(s, 8, y))
    var a: Watch.Animal = w._come_out("deer")
    a.wish = 1000000.0
    a.cell = _cell(s, 5, 2)
    a.pos = w.middle(a.cell)
    a.next = -1
    var before := -1.0
    var back := 0.0
    var jumped := false
    var most := 0.0
    var other := 0
    for i in 600:
        s.advance(1.0 / 30.0)
        if a.jumping:
            jumped = true
            if _all(s, s._look_of(a), "jump").size() != 1:
                other += 1
            var x := s._place(a).x
            if before >= 0.0:
                back = minf(back, x - before)
                most = maxf(most, x - before)
            before = x
        elif jumped:
            break
    _check("it jumped", jumped, true)
    _check("and one sees nothing else", other, 0)
    _check("and landed", a.jumping, false)
    _check("it steps back first", back < 0.0, true)
    _check("never farther than a quarter of the way at once", most < 0.6, true)
    _check("it lands where the rules have it", s._place(a), a.pos + s._beside(a))
    s.free()
    _done()


func _test_corn_that_is_eaten_is_gone() -> void:
    for season in ["spring", "summer", "autumn"]:
        var s := _stage(season)
        s.watch.send_next()
        _play(s, 0.1)
        _check("%s: the whole field" % season, _corn(s, season).size(), Watch.SHEAVES)
        for i in 1200:
            s.advance(1.0 / 30.0)
            if s.watch.sheaves < Watch.SHEAVES - 2:
                break
        _check("%s: they got through" % season, s.watch.sheaves < Watch.SHEAVES - 2, true)
        _check("%s: and it shakes" % season, _corn(s, season + "_shakes").size() >= 1, true)
        s.watch.animals.clear()
        s.watch._queue.clear()
        _play(s, 1.0)
        _check("%s: as many are gone" % season, _corn(s, season + "_gone").size(), Watch.SHEAVES - s.watch.sheaves)
        _check("%s: the others stand" % season, _corn(s, season).size(), s.watch.sheaves)
        s.free()
    _done()


func _corn(s: Stage, move: String) -> Array:
    return _all(s, "corn0", move) + _all(s, "corn1", move)


func _test_the_crib_gets_emptier() -> void:
    var s := _stage("winter", true)
    _check("full", _all(s, "crib_snow", "fill4").size(), 1)
    s.watch.sheaves = 1
    _check("the last of it", _all(s, "crib_snow", "fill1").size(), 1)
    s.watch.sheaves = 0
    _check("empty", _all(s, "crib_snow", "fill0").size(), 1)
    # Nothing of it stands where one builds.
    var crib: Stage.Picture = _all(s, "crib_snow")[0]
    _check("it is behind the field", crib.at.position.x >= (s.watch.cols - 2) * Stage.CELL, true)
    _check("and in the picture", crib.at.end.x <= s.field_size().x, true)
    s.free()
    s = _stage("winter", false)
    _check("without snow", _all(s, "crib", "fill4").size(), 1)
    s.free()
    _done()


func _test_a_watch_that_is_carried_on() -> void:
    var s := _stage()
    s.watch.sheaves = 15
    var w: Watch = Watch.carry_on(s.watch.save())
    _check("it can be carried on", w != null, true)
    s.open(w, "summer", false)
    _check("five are gone already", _corn(s, "summer_gone").size(), 5)
    s.free()
    _done()


func _test_the_boy() -> void:
    var s := _stage()
    var w := s.watch
    w.place("apples", _cell(s, 6, 3))
    _play(s, 0.5)
    _check("nobody comes", _all(s, "boy", "idle").size(), 1)
    var a: Watch.Animal = w._come_out("rabbit")
    a.wish = 1000.0
    a.cell = _cell(s, 2, 5)
    a.pos = w.middle(a.cell)
    _play(s, 0.1)
    _check("somebody comes", _all(s, "boy", "ready").size(), 1)
    var thrown := false
    for i in 120:
        s.advance(1.0 / 30.0)
        if not w.apples.is_empty():
            thrown = true
            break
    _check("he throws", thrown, true)
    _check("one sees it", _all(s, "boy", "throw").size(), 1)
    var apple: Stage.Picture = _all(s, "apple")[0]
    var boy: Stage.Picture = _all(s, "boy")[0]
    _check("it comes from his sling", apple.at.get_center().distance_to(boy.at.get_center()) < 45.0, true)
    _check("with his basket", _all(s, "apples").size(), 1)
    s.free()
    _done()


func _test_nobody_is_at_home_and_out() -> void:
    var s := _stage()
    var w := s.watch
    w.place("dog", _cell(s, 6, 3))
    w.place("duck", _cell(s, 8, 7))
    w.send_next()
    var both := 0
    var out := {}
    for i in 900:
        s.advance(1.0 / 30.0)
        for pair in [["kennel", "dog"], ["basket", "duck"]]:
            var away: bool = not _all(s, pair[1]).is_empty()
            if away == not _all(s, pair[0], "home").is_empty():
                both += 1
            if away:
                out[pair[1]] = true
    _check("either in it or out of it", both, 0)
    _check("both have been out", out.size(), 2)
    s.free()
    _done()


## A pair of eyes for each cell of the gap, until the wave comes.
func _test_eyes_where_the_next_ones_wait() -> void:
    var s := _stage()
    var w := s.watch
    _check("there from the beginning, in the middle", [_all(s, "eyes").size(), _rows_of_eyes(s)], [3, [4, 5, 6]])
    w.send_next()
    w.coming_from = [0, 2]
    _play(s, 0.3)
    var fading := _all(s, "eyes")
    _check("they go out", [fading.size(), fading[0].tint.a > 0.0 and fading[0].tint.a < 1.0], [3, true])
    _play(s, 0.4)
    _check("none while they come out", _all(s, "eyes").size(), 0)
    while not w._queue.is_empty():
        s.advance(1.0 / 30.0)
    _play(s, Stage.EYES_FADE + 0.1)
    _check("then the next ones wait in both gaps", _rows_of_eyes(s), [1, 2, 8, 9])
    _check("and are all there", _all(s, "eyes").all(func(p: Stage.Picture) -> bool: return p.tint.a == 1.0), true)
    w._end(Watch.State.WON)
    _play(s, Stage.EYES_FADE + 0.1)
    _check("none after the end", _all(s, "eyes").size(), 0)
    _done()


func _rows_of_eyes(s: Stage) -> Array:
    var rows := _all(s, "eyes").map(func(p: Stage.Picture) -> int: return floori(p.at.get_center().y / Stage.CELL))
    rows.sort()
    return rows


func _test_one_thought_at_a_time() -> void:
    var s := _stage()
    s.watch.send_next()
    s.watch.send_next()
    var most := 0
    var first := -1.0
    var seconds := 0.0
    for i in 120:
        s.advance(1.0 / 30.0)
        var n := _all(s, "bubble").size()
        most = maxi(most, n)
        if n > 0:
            seconds += 1.0 / 30.0
            if first < 0.0:
                first = s.clock
    _check("never two", most, 1)
    _check("not at once", first >= Stage.THINKS_AFTER, true)
    _check("for about a second", absf(seconds - Stage.THINKS_FOR) < 0.1, true)
    s.free()
    _done()


func _test_an_acorn_for_each_one_sent_home() -> void:
    var s := _stage()
    var w := s.watch
    var a: Watch.Animal = w._come_out("deer")
    s.advance(1.0 / 30.0)
    w._change_mind(a, 1000.0)
    s.advance(1.0 / 30.0)
    _check("it drops one", _all(s, "acorn").size(), 1)
    _check("and goes home", _all(s, s._look_of(a), "home").size(), 1)
    _play(s, Stage.ACORN_TIME + 0.1)
    _check("which is picked up", _all(s, "acorn").size(), 0)
    s.free()
    _done()


func _test_cells_under_the_finger() -> void:
    var s := _stage()
    var by := s.stretch()
    _check("it keeps its shape", is_equal_approx(by, 1056.0 / s.field_size().x), true)
    _check("a cell", s.cell_under(Vector2(3.5, 2.5) * Stage.CELL * by), _cell(s, 3, 2))
    _check("the corn is no cell", s.cell_under(Vector2(22.5, 5.5) * Stage.CELL * by), -1)
    _check("nor is what is outside", s.cell_under(Vector2(-3, 10)), -1)
    s.free()
    _done()


## Thrown once, it keeps the place where it left the sling, whatever the boy does then.
func _test_an_apple_keeps_its_way() -> void:
    var s := _stage()
    var w := s.watch
    w.place("apples", _cell(s, 8, 5))
    var a: Watch.Animal = w._come_out("deer")
    a.wish = 1000.0
    a.cell = _cell(s, 5, 5)
    a.pos = w.middle(a.cell)
    for i in 60:
        s.advance(1.0 / 30.0)
        if not w.apples.is_empty():
            break
    var apple: Watch.Apple = w.apples[0]
    var from: Vector2 = s._flights[apple].from
    _check("it leaves the sling to the west", from, s._ground(w.middle(_cell(s, 8, 5))) - Vector2(5, 0) + Art.thrown_from("west"))
    apple.time = 1.0
    var boy: Watch.Piece = w.pieces[0]
    s._boys[boy.id] = {"at": s.clock, "facing": "east"}
    s.advance(1.0 / 30.0)
    _check("he throws another way", s._flights[apple].from, from)
    w.sell(boy)
    s.advance(1.0 / 30.0)
    _check("he is sold", s._flights[apple].from, from)
    _check("and it flies on", _all(s, "apple").size(), 1)
    apple.t = 0.0
    var seen: Stage.Picture = _all(s, "apple")[0]
    _check("one sees it there", seen.at.get_center().distance_to(from) < 4.0, true)
    w._change_mind(a, 10000.0)
    var to: Vector2 = s._flights[apple].to
    s.advance(1.0 / 30.0)
    s.advance(1.0 / 30.0)
    _check("it still flies", s._flights.has(apple), true)
    _check("it does not follow it home", s._flights[apple].to, to)
    s.open(w, "summer", false)
    _check("nor is it lost when the watch is opened again", _all(s, "apple").size(), 1)
    _play(s, 1.5)
    _check("nothing is kept of it", s._flights.size(), 0)
    _check("nor of him", s._boys.size() <= 1, true)
    _play(s, 2.0)
    _check("in the end nothing", s._boys.size(), 0)
    s.free()
    _done()


func _test_opening_counts_nothing_twice() -> void:
    var s := _stage()
    var fresh := Stage.new()
    _check("before a watch is open", fresh.cell_under(Vector2(5, 5)), -1)
    fresh.free()
    var w := Watch.start("corn", "short", 1)
    var a: Watch.Animal = w._come_out("rabbit")
    w._eat_corn(a)
    s.open(w, "summer", false)
    s.advance(1.0 / 30.0)
    _check("one is gone and not two", s._eaten.size(), 1)
    # The same stage again.
    s.open(Watch.start("corn", "short", 2), "summer", false)
    _check("a new field is whole", _corn(s, "summer").size(), Watch.SHEAVES)
    _check("and empty", _all(s, "rabbit").size(), 0)
    s.free()
    _done()


func _test_the_end() -> void:
    var s := _stage()
    var w := s.watch
    w.place("dog", _cell(s, 6, 5))
    w.send_next()
    var ends := []
    # The last one that ate has turned round already: the stage is done with this frame.
    s.over.connect(func(won: bool) -> void: ends.append([won, w.leaving.any(func(a: Watch.Animal) -> bool: return a.fed and s._actors["a%d" % a.id].facing == "west")]))
    for i in 60:
        s.advance(1.0 / 30.0)
    w.sheaves = 1
    for a in w.animals:
        a.wish = 1000.0  # more than the dog can take away
    for i in 1500:
        s.advance(1.0 / 30.0)
        if w.state != Watch.State.ON:
            break
    _check("it is lost", ends, [[false, true]])
    var still := {}
    for key in s._actors:
        if not key.begins_with("a") or w.animals.any(func(a: Watch.Animal) -> bool: return key == "a%d" % a.id):
            still[key] = s._actors[key].seconds
    _check("somebody is left standing", still.is_empty(), false)
    _play(s, 6.0)
    _check("nobody thinks of corn any more", s._thought_at < s.clock - 5.0, true)
    for key in still:
        _check("%s stands still" % key, s._actors[key].seconds, still[key])
    _check("the others are home", w.leaving.is_empty(), true)
    _check("told once", ends.size(), 1)
    # Whoever hears it may open the next watch at once.
    s.open(Watch.start("corn", "short", 3), "summer", false)
    s.over.connect(func(_won: bool) -> void: s.open(Watch.start("corn", "short", 4), "winter", true), CONNECT_ONE_SHOT)
    s.watch.sheaves = 0
    s.advance(1.0 / 30.0)
    _check("the next one is open", [s.watch.state, s.clock, s.season], [Watch.State.ON, 0.0, "winter"])
    s.free()
    _done()


func _test_two_ducks() -> void:
    var s := _stage()
    var w := s.watch
    w.place("duck", _cell(s, 8, 7))
    var p: Watch.Piece = w.pieces[0]
    for level in 2:
        _check("better", w.improve(p), Watch.Why.OK)
        p.busy = 0.0
    _check("there are two", p.runners.size(), 2)
    s.advance(1.0 / 30.0)
    _check("both in it", [_all(s, "basket", "home").size(), _all(s, "duck").size()], [1, 0])
    p.runners[0].run = Run.BACK
    p.runners[0].pos = Vector2(3.5, 3.5)
    _check("one is out", [_all(s, "basket", "home").size(), _all(s, "duck").size()], [1, 1])
    p.runners[1].run = Run.BACK
    p.runners[1].pos = Vector2(4.5, 3.5)
    _check("both are out", [_all(s, "basket", "out").size(), _all(s, "duck").size()], [1, 2])
    w.sell(p)
    s.advance(1.0 / 30.0)
    _check("sold, and nobody is left behind", [_all(s, "basket").size(), _all(s, "duck").size(), s._actors.size()], [0, 0, 0])
    s.free()
    _done()


func _test_the_sitting_duck_looks_at_them() -> void:
    var s := _stage()
    var w := s.watch
    w.place("duck", _cell(s, 8, 7))
    var duck: Watch.Runner = w.pieces[0].runners[0]
    duck.run = Run.SIT
    duck.left = 2.0
    duck.sit = _cell(s, 10, 5)
    duck.pos = w.middle(duck.sit)
    for to_west: bool in [true, false]:
        duck.to_west = to_west
        s.refresh()
        _check("to the woods: %s" % to_west, _all(s, "duck", "sit").map(func(p: Stage.Picture) -> bool: return p.mirrored), [to_west])
    s.free()
    _done()


func _test_moses_pays() -> void:
    var s := _stage()
    var paid := []
    s.paid.connect(func(acorns: int) -> void: paid.append(acorns))
    s.watch.send_next()
    s.advance(1.0 / 30.0)
    s.watch._queue.clear()
    s.watch.animals[0].gone = true
    s.advance(1.0 / 30.0)
    _check("the stage tells it", paid, [Watch.WAVE_PAY])
    s.free()
    _done()


func _test_the_nearest_sheaf() -> void:
    var s := _stage()
    s._lose_sheaf(Stage.sheaf_place(9, s.watch.rows) + Vector2(-0.2, 0.05), s.clock)
    _check("that one", s._eaten.keys(), [9])
    s.clock += Stage.SHAKE_TIME - 0.05
    _check("it still shakes", [_corn(s, "summer_shakes").size(), _corn(s, "summer_gone").size()], [1, 0])
    s.clock += 0.1
    _check("and is gone", [_corn(s, "summer_shakes").size(), _corn(s, "summer_gone").size()], [0, 1])
    s.free()
    _done()


func _test_scarecrow_and_moses() -> void:
    for look in [["summer", false, "scarecrow", "moses"], ["winter", false, "scarecrow", "moses_cold"], ["winter", true, "scarecrow_snow", "moses_cold"]]:
        var s := _stage(look[0], look[1])
        s.watch.place("scarecrow", _cell(s, 8, 4))
        s.watch.place("moses", _cell(s, 14, 5))
        _play(s, 0.1)
        _check("%s: both wait" % [look], [_all(s, look[2], "still").size(), _all(s, look[3], "waits").size()], [1, 1])
        _one(s, "rabbit", 8, 5)
        _play(s, 0.2)
        _check("%s: the wind catches him" % [look], _all(s, look[2], "gust").size(), 1)
        _play(s, 1.6)
        _check("%s: and lets go" % [look], _all(s, look[2], "still").size(), 1)
        s.watch.fire()
        _play(s, 0.1)
        _check("%s: he fires" % [look], [_all(s, look[3], "fires").size(), s._fired_far], [1, Watch.PIECES["moses"][0]["reach"]])
        # Sold and bought again at once: that one has not fired.
        s.watch.sell(s.watch.piece_at(_cell(s, 14, 5)))
        s.watch.place("moses", _cell(s, 12, 7))
        _check("%s: a new one does not fire" % [look], _all(s, look[3], "fires").size(), 0)
        _play(s, 2.5)
        _check("%s: he loads" % [look], _all(s, look[3], "loads").size(), 1)
        s.free()
    _done()


## Pale, with a ring that fills.
func _test_a_piece_that_is_made_better() -> void:
    var s := _stage()
    s.watch.place("apples", _cell(s, 8, 4))
    s.watch.place("smoke", _cell(s, 12, 4))
    _play(s, 0.1)
    _check("nothing at first", [s.rings().size(), _all(s, "boy")[0].tint], [0, Color.WHITE])
    for p in s.watch.pieces:
        s.watch.improve(p)
    _play(s, 3.0)
    _check("half of it is over", [s.rings().size(), absf(s.rings()[0][1] - 0.5) < 0.02], [2, true])
    _check("he is pale, and it gives no smoke", [_all(s, "boy")[0].tint, _all(s, "puff").size()], [Stage.BUSY, 0])
    _play(s, 3.2)
    _check("done", [s.rings().size(), _all(s, "boy")[0].tint, _all(s, "puff").is_empty(), _all(s, "stars", "two").size()], [0, Color.WHITE, false, 2])
    s.free()
    _done()


## The raccoon steps up to the side where the basket is, and the boy has none left.
func _test_a_raccoon_robs_the_boy() -> void:
    for from in [[8, 5, "west"], [7, 4, "east"], [9, 4, "west"]]:
        var s := _stage()
        s.watch.place("apples", _cell(s, 8, 4))
        var boy: Watch.Piece = s.watch.pieces[0]
        boy.wait = INF
        var a := _one(s, "raccoon", from[0], from[1])
        _play(s, 0.1)
        _play(s, 0.9)
        var look: Stage.Picture = _all(s, "raccoon")[0]
        _check("%s: he takes it" % [from], [look.move, look.mirrored], ["steal", from[2] == "west"])
        _check("%s: the boy has his apples" % [from], [_all(s, "apples").size(), _all(s, "apples_gone").size()], [1, 0])
        var beside := look.at.get_center().x - s._ground(boy.pos).x
        _check("%s: beside the boy, not on him" % [from], beside > 15.0 if from[2] == "west" else beside < -15.0, true)
        _play(s, 1.0)
        _check("%s: then he has none" % [from], [_all(s, "apples").size(), _all(s, "apples_gone").size()], [0, 1])
        _check("%s: and it walks off with one" % [from], _all(s, "raccoon")[0].move, "loot")
        _check("%s: back on its way" % [from], s._place(a).distance_to(a.pos) < 0.3, true)
        s.free()
    _done()


func _test_a_raccoon_tips_the_pot() -> void:
    for from in [[7, 4, false], [9, 4, true], [8, 5, false]]:
        var s := _stage()
        s.watch.place("smoke", _cell(s, 8, 4))
        _one(s, "raccoon", from[0], from[1])
        _play(s, 0.5)
        _check("%s: it smokes" % [from], [_all(s, "pot").size(), _all(s, "puff").is_empty()], [1, false])
        _check("%s: he pushes" % [from], _all(s, "raccoon")[0].move, "push")
        _play(s, 1.2)
        _check("%s: it lies there without smoke" % [from], [_all(s, "pot").size(), _all(s, "pot_tipped").size(), _all(s, "puff").size()], [0, 1, 0])
        _check("%s: on the side that he pushed it to" % [from], _all(s, "pot_tipped")[0].mirrored, from[2])
        _check("%s: it was not him" % [from], _all(s, "raccoon")[0].move, "innocent")
        s.watch.right(s.watch.pieces[0])
        _check("%s: it can be set up" % [from], [_all(s, "pot").size(), _all(s, "pot_tipped").size()], [1, 0])
        s.free()
    _done()


func _test_a_groundhog_goes_under() -> void:
    var s := _stage()
    for y in range(1, 9):
        s.watch.place("fence", _cell(s, 8, y))
    var a := _one(s, "groundhog", 7, 2)
    _play(s, 1.0)
    _check("it digs", [_all(s, "groundhog")[0].move, _all(s, "heap").size()], ["dig", 0])
    _play(s, 1.2)
    _check("nobody is to be seen", [a.trick, _all(s, "groundhog").size(), _all(s, "heap").size()], [Watch.Trick.UNDER, 0, 1])
    _check("nor a shadow", s.shadows().any(func(h: Array) -> bool: return h[0].distance_to(s._ground(a.pos)) < 8.0), false)
    _play(s, 1.2)
    _check("it comes up, in its own heap", [_all(s, "groundhog")[0].move, _all(s, "heap").size()], ["up", 1])
    _play(s, 2.0)
    _check("and walks on", [_all(s, "groundhog")[0].move, _all(s, "heap").size()], ["walk", 2])
    s.watch.place("fence", _cell(s, 7, 2))
    s.refresh()
    _check("a piece on the heap", _all(s, "heap").size(), 1)
    s.watch.sell(s.watch.piece_at(_cell(s, 7, 2)))
    s.refresh()
    _check("and when that is sold, no heap", _all(s, "heap").size(), 1)
    _play(s, Stage.HEAP_TIME)
    _check("later the earth is flat again", _all(s, "heap").size(), 0)
    s.free()
    # It faces its tunnel, whichever way it came.
    s = _stage()
    for x in [5, 8]:
        s.watch.place("fence", _cell(s, x, 4))
    a = _one(s, "groundhog", 7, 4)
    s._actor("a%d" % a.id, a.pos).facing = "east"
    a.digs = false
    a.next = _cell(s, 4, 4)
    a.trick = Watch.Trick.DIG
    a.trick_left = Watch.DIG_TIME
    _play(s, 0.5)
    _check("it digs to the west", [_all(s, "groundhog")[0].move, _all(s, "groundhog")[0].mirrored], ["dig", true])
    _play(s, Watch.DIG_TIME - 0.5 + 3.0 / Watch.UNDER_SPEED + 0.5)
    _check("and comes up so", [_all(s, "groundhog")[0].move, _all(s, "groundhog")[0].mirrored], ["up", true])
    s.free()
    _done()


func _test_stars_for_the_level() -> void:
    var s := _stage()
    var w := s.watch
    for i in 4:
        w.place(["apples", "smoke", "dog", "duck"][i], _cell(s, 3 + 3 * i, 5))
    w.place("fence", _cell(s, 16, 5))
    _check("the first level has none", _all(s, "stars").size(), 0)
    for want in ["two", "three"]:
        for p in w.pieces:
            w.improve(p)
        _check("not before it is done", _all(s, "stars", want).size(), 0)
        for p in w.pieces:
            p.busy = 0.0
        _check("each has its stars, but not the fence", [_all(s, "stars").size(), _all(s, "stars", want).size()], [4, 4])
    for p in _all(s, "stars"):
        var cell := s.watch.cell_at(p.at.get_center() / Stage.CELL)
        _check("they lie in the piece's own cell", w.piece_at(cell) != null, true)
    for kind in Watch.PIECES:
        _check("%s has a mark for every level" % kind, Watch.PIECES[kind].size() <= Stage.STARS.size(), true)
    s.free()
    _done()


## In the tree, so that _draw() runs, also with something mirrored in it.
func _draws_in_the_tree() -> void:
    var s := _stage("winter", true)
    _build(s)
    root.add_child(s)
    var drawn := [0]
    s.draw.connect(func() -> void: drawn[0] += 1)
    s.watch.send_next()
    s.playing = true
    for i in 5:
        await process_frame
    _check("it plays and draws by itself", drawn[0] >= 3 and s.clock > 0.0, true)
    s.playing = false
    await process_frame
    await process_frame
    var before: int = drawn[0]
    s.watch.sell(s.watch.pieces[0])
    s.refresh()
    await process_frame
    await process_frame
    _check("a sale in a pause is drawn", drawn[0], before + 1)
    s.free()


## The ground is drawn only when it has to be: for another season on the same stage, and for
## another size.
func _the_ground_follows() -> void:
    var s := _stage("summer", false)
    var drawn := [0]
    s._floor.draw.connect(func() -> void: drawn[0] += 1)
    root.add_child(s)
    await process_frame
    await process_frame
    _check("the ground is drawn", drawn[0] > 0, true)
    drawn[0] = 0
    s.refresh()
    await process_frame
    await process_frame
    _check("not again with each picture", drawn[0], 0)
    s.open(s.watch, "winter", true)
    await process_frame
    await process_frame
    _check("again in the snow, at the same size", drawn[0], 1)
    s.size *= 0.5
    await process_frame
    await process_frame
    _check("again at another size", drawn[0], 2)
    _check("it fills the stage", s._floor.get_global_rect(), s.get_global_rect())
    _check("a press goes through it", s._floor.mouse_filter, Control.MOUSE_FILTER_IGNORE)
    s.free()
