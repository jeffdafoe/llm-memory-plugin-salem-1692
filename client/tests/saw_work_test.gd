extends SceneTree

## Headless harness for the sawmill at work (LLM-1528, saw_work.gd): the log rides past
## the blade only while the engine says that a batch is made and is drawn sawn only on
## the far side of it, the wheel turns only then, the sawyer stands on the floor before
## the mill's picture and is put back when he stops, and the node stays on top when the
## mill's picture is made anew.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/saw_work_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const SawWork = preload("res://scripts/saw_work.gd")
const MILL_ID := "mill"
const MILL_AT := Vector2(-848, -496)
const DOOR := Vector2(-912, -432)
const LAYERS := [["body", {"skin": 2}], ["breeches", {"c3": 3}], ["shirt", {"c4": 26}], ["shoes", {"c4": 37}], ["hair", {"hair": 2}]]
const TESTS := ["_test_the_round_of_a_cut", "_test_the_log_is_sawn_past_the_blade", "_test_the_log_comes_back_sawn", "_test_nobody_works_without_a_batch",
    "_test_the_sawyer_stands_by_the_saw", "_test_the_blade_goes_into_the_log", "_test_dust_flies_while_it_cuts", "_test_the_lever_is_in_his_hands", "_test_a_walk_wins", "_test_each_has_a_place", "_test_everybody_works_while_it_saws", "_test_the_heap_grows_and_is_swept", "_test_the_helper_goes_with_the_log", "_test_the_mills_own_man_saws", "_test_customers_and_players", "_test_a_crowd", "_test_it_lets_everybody_go", "_test_the_places_are_seen", "_test_it_stays_on_top", "_test_the_sheets_fit",
    "_test_the_wright_is_at_the_wheel"]

var _failures := 0
var _checks := 0
var _world: Node = null
var _mill: Node2D = null
var _work: Node = null


func _initialize() -> void:
    create_timer(120.0).timeout.connect(quit.bind(2))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    for name in TESTS:
        _setup()
        call(name)
        _world.free()
    print("\n[saw_work_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _setup() -> void:
    # world.gd without its start-up (the village fetch).
    var quiet := GDScript.new()
    quiet.source_code = "extends \"res://scripts/world.gd\"\nfunc _ready() -> void:\n    pass\nfunc _process(_delta: float) -> void:\n    pass\n"
    quiet.reload()
    _world = quiet.new()
    root.add_child(_world)
    _world.objects_node = _world
    _mill = Node2D.new()
    _mill.position = MILL_AT
    _mill.set_meta("object_id", MILL_ID)
    _mill.set_meta("asset_id", SawWork.MILL)
    _mill.set_meta("current_state", "default")
    _mill.add_child(_picture(0))
    _world.add_child(_mill)
    _world.placed_objects[MILL_ID] = _mill
    _world.sync_saw_work(_mill)
    _world.sync_saw_work(_mill)
    _work = _mill.get_node("SawWork")
    _check("one node does the work", _mill.get_children().filter(func(c): return c.get_script() == SawWork).size(), 1)
    _work.set_process(false)        # stepped by hand


func _picture(col: int) -> Sprite2D:
    var art := Sprite2D.new()
    var cut := AtlasTexture.new()
    cut.atlas = load("res://assets/structures/sawmill.png")
    cut.region = Rect2(Vector2(col * SawWork.FRAME.x, 0), SawWork.FRAME)
    art.texture = cut
    art.centered = false
    art.position = -SawWork.ANCHOR
    return art


func _person(id: String, making := "", inside := MILL_ID) -> Node2D:
    var layers := []
    for e in LAYERS:
        layers.append({"sheet": "res://assets/characters/layers/%s.png" % e[0], "ramps": e[1]})
    var data := {"rig": SalemRig.RIG, "layers": layers, "making": making}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    doll.name = "CharacterSprite"
    var npc := Node2D.new()
    npc.position = DOOR
    npc.set_meta("facing", "south")
    npc.set_meta("inside", inside != "")
    npc.set_meta("inside_structure_id", inside)
    npc.set_meta("sprite_data", data)
    npc.add_child(doll)
    _world.add_child(npc)
    _world.placed_npcs[id] = npc
    return npc


func _run_for(seconds: float) -> void:
    for i in int(seconds * 30.0):
        _work._process(1.0 / 30.0)


func _test_the_round_of_a_cut() -> void:
    _check("a cut begins at the log's end", SawWork.log_corner(0.0), SawWork.CUT_FROM)
    _check("halfway through the cut", SawWork.cut_done(SawWork.CUT_SECONDS / 2.0), 0.5)
    _check("the carriage waits at the end", SawWork.cut_done(SawWork.CUT_SECONDS + 1.0), 1.0)
    _check("and is back before the next", SawWork.cut_done(SawWork.round_seconds() - 0.1), 0.0)
    var last := 0.0
    var t := 0.0
    while t < SawWork.CUT_SECONDS:
        _check("the log only goes forward at %.1f" % t, SawWork.cut_done(t) >= last, true)
        last = SawWork.cut_done(t)
        t += 0.5
    for i in 40:
        var lift := SawWork.saw_lift(i / 40.0)
        _check("the saw stays in its frame", lift >= 0.0 and lift <= SawWork.STROKE, true)


## The two parts of the log meet along the blade and make the whole of it.
func _test_the_log_is_sawn_past_the_blade() -> void:
    for t in [0.0, 10.0, 20.0, 33.0]:
        var corner := SawWork.log_corner(t)
        var area := 0.0
        for past in [false, true]:
            var piece := SawWork.log_piece(corner, past)
            for p in piece:
                var side: float = (p - SawWork.BLADE).cross(SawWork.DEPTH)
                _check("%.0f s: the %s part is on its side of the blade" % [t, "sawn" if past else "whole"], side <= 1.0 if past else side >= -1.0, true)
            for i in piece.size():
                area += piece[i].cross(piece[(i + 1) % piece.size()]) / 2.0
        _check("%.0f s: the parts are the log" % t, absf(absf(area) - SawWork.LOG_FRAME.x * SawWork.LOG_FRAME.y) < 2.0, true)


## On the way back the cut goes with the log: it does not heal as it passes the blade.
func _test_the_log_comes_back_sawn() -> void:
    var width := func(t: float) -> float:
        var xs := []
        for p in SawWork.log_piece(SawWork.log_corner(t), true, SawWork.cut_end(t)):
            xs.append(p.x)
        return xs.max() - xs.min()
    var done: float = width.call(SawWork.CUT_SECONDS)
    var t := SawWork.CUT_SECONDS
    while t < SawWork.round_seconds():
        _check("%.1f s: as much of it is sawn" % t, absf(width.call(t) - done) < 1.5, true)
        t += 0.4
    _check("a fresh log for the next cut", width.call(0.0) < done * 0.5, true)


func _test_nobody_works_without_a_batch() -> void:
    var npc := _person("jotham")
    npc.set_meta("work_structure_id", MILL_ID)
    var at: float = _work.at
    _run_for(20.0)
    _check("nothing made: the log stands", _work.at, at)
    _check("nothing made: the wheel only drips", _work.wheel_pace, SawWork.WHEEL_DRIP)
    _check("nothing made: he waits by the saw", npc.position, _on_floor(SawWork.WAITING[0][0]))
    _check("and stands still", String(_world._npc_sprite(npc).animation), "west_idle")


func _test_the_sawyer_stands_by_the_saw() -> void:
    var npc := _person("jotham", "board")
    npc.set_meta("work_structure_id", MILL_ID)
    _person("enos")
    _run_for(5.0)
    _check("he is on the mill's floor", npc.position, MILL_AT + SawWork.SAWYER - SawWork.ANCHOR)
    _check("he sorts before the mill's picture", npc.position.y > _mill.position.y, true)
    _check("the wheel is up to speed", _work.wheel_pace, SawWork.WHEEL_RUN)
    _check("he faces the saw", String(_world._npc_sprite(npc).animation), "west_idle")
    var hauled := false
    for i in int(SawWork.round_seconds() * 30.0):
        _work._process(1.0 / 30.0)
        hauled = hauled or String(_world._npc_sprite(npc).animation) == "west_pull"
    _check("he hauls the carriage back", hauled, true)
    (npc.get_meta("sprite_data") as Dictionary)["making"] = ""
    _run_for(10.0)
    _check("done: he waits by the saw", npc.position, _on_floor(SawWork.WAITING[0][0]))
    _check("done: the wheel runs down", _work.wheel_pace, SawWork.WHEEL_DRIP)


## The near half of the log hides the blade: it is seen down to the cut on the log's top,
## which stays at one height while the log rides past.
func _test_the_blade_goes_into_the_log() -> void:
    var log_art := SawWork.LOG_SHEET.get_image()
    if log_art.is_compressed():
        log_art.decompress()
    for t in [5.0, 10.0, 20.0, SawWork.CUT_SECONDS]:       # before 4 s the log has not come to it
        var corner := SawWork.log_corner(t)
        var y := SawWork.kerf(corner)
        _check("%.0f s: the cut is where the blade is" % t, absf(y - 169.0) <= 1.5, true)
        var x := int(SawWork.BLADE.x - corner.x)
        var top := 0
        while top < int(SawWork.LOG_FRAME.y) and log_art.get_pixel(x, top).a < 0.5:
            top += 1
        _check("%.0f s: it goes in on the log's top, not at its near side" % t, y - corner.y - top >= 0.0 and y - corner.y - top <= 14.0, true)
    for stroke in [0.0, 0.5]:
        var above := SawWork.kerf(SawWork.log_corner(10.0)) - (SawWork.SASH_AT.y - SawWork.saw_lift(stroke))
        _check("some of the blade is seen above it", above > 30.0 and above < SawWork.SASH_FRAME.y, true)


func _test_dust_flies_while_it_cuts() -> void:
    _work.at = 1.0
    _check("nobody saws: no dust", _work.dusty(), false)
    var npc := _person("jotham", "board")
    _run_for(1.0)
    _check("the log has not come to the blade: none", _work.dusty() or not _work.grains().is_empty(), false)
    while not SawWork.biting(_work.at):
        _work._process(1.0 / 30.0)
    _check("it comes to it soon", _work.at < 5.0, true)
    var most := 0
    for i in 60:
        _work._process(1.0 / 30.0)
        most = maxi(most, _work.grains().size())
        for grain in _work.grains():
            var at: Vector2 = grain[0]
            if absf(at.x - SawWork.BLADE.x) > 30.0 or at.y < 150.0 or at.y > 222.0:
                _check("a grain is at %s, away from the saw" % at, true, false)
    _check("dust flies, and not too much of it", most >= 5 and most <= SawWork.GRAINS, true)
    # Wherever in a stroke the cut ends: nothing new is in the air afterwards.
    for part in 6:
        _work.at = SawWork.CUT_SECONDS - 0.7
        _work.stroke_at = part / 6.0
        while SawWork.biting(_work.at):
            _work._process(1.0 / 30.0)
        var before: int = _work.grains().size()
        _check("the last of it falls after the cut", _work.dusty(), true)
        for i in 20:
            _work._process(1.0 / 30.0)
            _check("and it only gets less", _work.grains().size() <= before, true)
            before = _work.grains().size()
    _run_for(1.0)
    _check("none while the carriage waits", _work.dusty() or not _work.grains().is_empty(), false)
    _work.at = SawWork.round_seconds() - 0.05
    most = 0
    for i in 180:
        _work._process(1.0 / 30.0)
        most = maxi(most, _work.grains().size())
    _check("and again with the next log", most > 0, true)
    npc.set_meta("walking", true)
    _run_for(1.0)
    _check("he has left it: none", _work.dusty() or not _work.grains().is_empty(), false)


func _test_the_lever_is_in_his_hands() -> void:
    var npc := _person("jotham", "board")
    _work.at = 5.0
    _run_for(0.2)
    _check("while it cuts, the lever stands", _work.lever_step(), 0)
    _work.at = SawWork.CUT_SECONDS + SawWork.REST_SECONDS + 0.5
    _run_for(0.2)
    var doll: AnimatedSprite2D = _world._npc_sprite(npc)
    var art := SawWork.LEVER_SHEET.get_image()
    if art.is_compressed():
        art.decompress()
    for figure in ["straight", "curved"]:
        var points: Array = SalemRig.POINTS[figure]["east_pull"]
        for frame in points.size():
            doll.frame = frame
            var step: int = _work.lever_step()
            _check("pose %d has a lever of its own" % frame, step, [1, 2, 3, 2][frame])
            # He faces west: the points are mirrored. The lever's wood is at his nearer hand.
            var hand: Vector2 = SawWork.SAWYER + Vector2(-points[frame]["hands"][0][0], points[frame]["hands"][0][1]) - SawWork.LEVER_AT
            var held := false
            for dx in range(-2, 3):
                held = held or art.get_pixel(int(step * SawWork.LEVER_FRAME.x + hand.x) + dx, int(hand.y)).a > 0.5
            _check("%s, pose %d: it is in his hand" % [figure, frame], held, true)


func _test_a_walk_wins() -> void:
    var npc := _person("jotham", "board")
    _run_for(1.0)
    npc.set_meta("walking", true)
    npc.position = DOOR + Vector2(0, 40)
    _run_for(0.2)
    _check("he walks on from where he is", npc.position, DOOR + Vector2(0, 40))
    # A read of the village while he is at work puts him on the engine's tile again.
    npc.remove_meta("walking")
    npc.position = DOOR
    _run_for(1.0)
    npc.position = DOOR + Vector2(32, 0)
    _run_for(0.2)
    _check("put on his tile again: back to the saw", npc.position, SawWork.stand(MILL_AT))
    npc.set_meta("dormant", "sleeping")
    _run_for(0.2)
    _check("and home to the tile the engine gave him last", npc.position, DOOR + Vector2(32, 0))


func _on_floor(place: Vector2) -> Vector2:
    return MILL_AT + place - SawWork.ANCHOR


func _pose_of(npc: Node2D) -> String:
    return String(_world._npc_sprite(npc).animation)


## Jotham, who owns the mill, his son, and a hired hand, as on 2027-01-01.
func _crew(making := "") -> Array:
    _mill.set_meta("owner", "jotham")
    var hand := _person("abraham", making)       # a hired hand has the batch on too
    var father := _person("jotham", making)
    var son := _person("enos")
    for npc in [father, son]:
        npc.set_meta("work_structure_id", MILL_ID)
    return [father, son, hand]


func _apart(people: Array, what: String) -> void:
    for i in people.size():
        for j in i:
            _check("%s: %d and %d stand apart" % [what, j, i], people[i].position.distance_to(people[j].position) > 20.0, true)


## Three people inside are three people on the screen.
func _test_each_has_a_place() -> void:
    var people := _crew()
    _run_for(0.1)
    _apart(people, "the saw stands")
    _check("the hired hand, whom nothing marks as one now, keeps to the steps", people[2].position, DOOR)
    for npc in people:
        _check("nobody works", _pose_of(npc).ends_with("_idle") or _pose_of(npc) == "default", true)       # default: not touched
    people[1].set_meta("walking", true)
    people[1].position += Vector2(5, 0)
    var at: Vector2 = people[1].position
    _run_for(0.5)
    _check("who sets off is let go", people[1].position, at)


func _test_everybody_works_while_it_saws() -> void:
    for making in ["board", "firewood"]:
        if making == "firewood":
            _world.free()
            _setup()
        var people := _crew(making)
        var seen := [{}, {}, {}]
        for i in int(SawWork.round_seconds() * 30.0):
            _work._process(1.0 / 30.0)
            for k in 3:
                seen[k][_pose_of(people[k])] = true
            if i == 300:
                _apart(people, making)
        _check(making + ": the father saws", seen[0].has("west_pull"), true)
        _check(making + ": the son guides the log and sweeps", seen[1].has("east_push") and seen[1].has("east_sweep"), true)
        _check(making + ": the hand has the yard work", seen[2].has("east_bend" if making == "board" else "east_chop"), true)
        for npc in people:
            (npc.get_meta("sprite_data") as Dictionary)["making"] = ""
        _run_for(15.0)
        for npc in people:
            _check(making + ": it is over, all stand", _pose_of(npc).ends_with("_idle"), true)
            _check(making + ": at their own pace again", _world._npc_sprite(npc).speed_scale, 1.0)


func _test_the_heap_grows_and_is_swept() -> void:
    var people := _crew("board")
    var full := false
    var cleared := 0
    var held_again := false
    var before := 0.0
    for i in int(SawWork.round_seconds() * 60.0):
        _work._process(1.0 / 30.0)
        if _work.sweeping:
            _check("the broom only takes away", _work.heap < before + 0.01, true)
        full = full or _work.heap >= 1.0
        if before > 0.0 and _work.heap <= 0.0:
            cleared += 1
            _check("a clean floor: the broom rests at once", _work.sweeping or not _work.swept().is_empty(), false)
        held_again = held_again or (cleared == 1 and SawWork.biting(_work.at) and _pose_of(people[1]) == "east_push")
        before = _work.heap
    _check("it grows to a full heap", full, true)
    _check("and is swept off, more than once", cleared >= 2, true)
    _check("then he takes hold of the log again", held_again, true)
    # He stops in the middle of it: the helper clears the floor before he rests.
    _work.heap = 0.6
    for npc in people:
        (npc.get_meta("sprite_data") as Dictionary)["making"] = ""
    _run_for(12.0)
    _check("the saw stands: the floor is swept", _work.heap, 0.0)
    # Another takes the broom over and clears the floor: the first does not sweep again.
    _world.free()
    _setup()
    people = _crew("board")
    _work.at = 10.0
    _work.heap = 1.0
    _run_for(2.0)
    _check("the son sweeps", _pose_of(people[1]), "east_sweep")
    people[1].set_meta("dormant", "resting")
    _run_for(3.0)
    _check("the hand takes the broom over", _pose_of(people[2]), "east_sweep")
    people[1].remove_meta("dormant")
    _work.heap = 0.3
    _work._broom = false
    _run_for(3.0)
    _check("the son is back at the log", _pose_of(people[1]), "east_push")
    # Nobody to sweep: it grows no further than full.
    _world.free()
    _setup()
    _person("jotham", "board")
    _run_for(40.0)
    _check("alone: a full heap and no more", _work.heap, 1.0)
    _check("alone: nobody sweeps", _work.sweeping or not _work.swept().is_empty(), false)
    var last := 0
    for step in SawWork.HEAP_STEPS:
        var art: Image = SawWork.heap_image(step + 1)
        var count := 0
        for x in art.get_width():
            for y in art.get_height():
                count += 1 if art.get_pixel(x, y).a > 0.5 else 0
        _check("step %d is larger than the one before" % step, count > last, true)
        last = count


## While he guides it, his hands stay at one spot of the log, and that is on the log.
func _test_the_helper_goes_with_the_log() -> void:
    var son: Node2D = _crew("board")[1]
    _work.at = 1.0
    var log_art := SawWork.LOG_SHEET.get_image()
    if log_art.is_compressed():
        log_art.decompress()
    var hands: Array = SalemRig.POINTS["straight"]["east_push"][0]["hands"][0]
    var spots := []
    for i in int(SawWork.round_seconds() * 30.0):
        if _work.heap >= 0.9:
            break
        _work._process(1.0 / 30.0)
        if _pose_of(son) != "east_push" or son.position.x >= _on_floor(SawWork.GUIDE_FROM).x + SawWork.GUIDE_LENGTH - 1.0:
            continue
        var spot: Vector2 = son.position - MILL_AT + SawWork.ANCHOR + Vector2(hands[0], hands[1]) - SawWork.log_corner(_work.at)
        spots.append(spot.x)
        _check("his hands are on the log at %.1f s" % _work.at, log_art.get_pixel(int(spot.x), int(spot.y)).a > 0.5, true)
    _check("the heap grew meanwhile", _work.heap >= 0.9, true)
    _check("he guides it for a while", spots.size() > 150, true)
    _check("and goes at its pace", not spots.is_empty() and spots.max() - spots.min() <= 3.0, true)


func _test_the_mills_own_man_saws() -> void:
    _crew("board")
    _run_for(0.1)
    _check("the owner saws, not the hired hand", _work.sawyer(_work._inside()), "jotham")


func _test_customers_and_players() -> void:
    var people := _crew("board")
    var player := _person("player", "board")      # the engine never says so of a player
    player.set_meta("actor_kind", "pc")
    var buyer := _person("buyer")
    var second := _person("second")
    _run_for(3.0)
    _check("a player is where the engine has him", player.position, DOOR)
    for npc in [buyer, second]:
        _check("a customer does no work", _pose_of(npc), "south_idle")
        _check("and stays by the steps", npc.position.distance_to(DOOR) < 60.0, true)
    _apart([player, buyer, second] + people, "a full mill")
    # The engine puts a customer elsewhere: his place goes with its tile, at once.
    var off: Vector2 = second.position - DOOR
    second.position = DOOR + Vector2(64, 0)
    _work._process(1.0 / 30.0)
    _check("he is beside his new tile on the next frame", second.position, DOOR + Vector2(64, 0) + off)
    for npc in people + [player, buyer, second]:
        npc.remove_meta("inside_structure_id")
    _run_for(0.1)


## More people than there are places: still nobody stands on another.
func _test_a_crowd() -> void:
    var people := []
    for i in 6:
        people.append(_person("worker%d" % i))
        people[i].set_meta("work_structure_id", MILL_ID)
    for i in 7:
        people.append(_person("buyer%d" % i))
    _run_for(0.1)
    for i in people.size():
        for j in i:
            _check("%d and %d are not in one place" % [j, i], people[i].position.distance_to(people[j].position) > 12.0, true)


## The mill goes, or its work does: all are back on the engine's tile at their own pace.
func _test_it_lets_everybody_go() -> void:
    var people := _crew("board")
    _run_for(4.0)
    _check("he guides at a slow pace", _world._npc_sprite(people[1]).speed_scale < 1.0, true)
    people[1].set_meta("walking", true)
    _work._process(1.0 / 30.0)
    _check("who walks off walks at his own pace", _world._npc_sprite(people[1]).speed_scale, 1.0)
    people[1].remove_meta("walking")
    people[1].position = DOOR
    _run_for(4.0)
    _work.free()
    for npc in people:
        _check("on the engine's tile", npc.position, DOOR)
        _check("and standing", _pose_of(npc), "south_idle")
        _check("at his own pace", _world._npc_sprite(npc).speed_scale, 1.0)


## Who stands higher than the mill's anchor sorts behind its picture.
func _test_the_places_are_seen() -> void:
    var places := [SawWork.SAWYER, SawWork.GUIDE_FROM, SawWork.SWEEPER]
    for place in SawWork.WAITING + SawWork.YARD.values():
        places.append(place[0])
    for place in places:
        _check("%s is before the mill's picture" % place, place.y > SawWork.ANCHOR.y, true)


## At dusk the mill's picture is made anew, after this node.
func _test_it_stays_on_top() -> void:
    _mill.remove_child(_mill.get_child(0))
    _mill.add_child(_picture(1))
    _mill.set_meta("current_state", "lit")
    _work._process(0.01)
    _check("the work is drawn over the new picture", _work.get_index(), _mill.get_child_count() - 1)
    _check("and by the lantern's light", _work.lit(), true)


func _test_the_sheets_fit() -> void:
    _check("mill", (load("res://assets/structures/sawmill.png") as Texture2D).get_size(), SawWork.FRAME * Vector2(2, 1))
    _check("front", SawWork.FRONT_SHEET.get_size(), SawWork.FRAME * Vector2(2, 1))
    _check("wheel", SawWork.WHEEL_SHEET.get_size(), SawWork.WHEEL_CELL * Vector2(SawWork.WHEEL_STEPS, 2))
    _check("log", SawWork.LOG_SHEET.get_size(), SawWork.LOG_FRAME * Vector2(1, 2))
    _check("sash", SawWork.SASH_SHEET.get_size(), SawWork.SASH_FRAME * Vector2(2, 1))
    _check("lever", SawWork.LEVER_SHEET.get_size(), SawWork.LEVER_FRAME * Vector2(4, 1))


## The wright at his equipment job (LLM-1718) is at the wheel with one tool after another,
## clear of those who saw.
func _test_the_wright_is_at_the_wheel() -> void:
    var people := _crew("board")
    var wright := _person("lewis")
    _world.apply_npc_source_activity_changed({"id": "lewis", "kind": "service", "object_id": MILL_ID})
    _run_for(8.0)
    var spot := MILL_AT + SawWork.WRIGHT - SawWork.ANCHOR
    var seen := {}
    for i in 30 * 25:
        _work._process(1.0 / 30.0)
        seen[_pose_of(wright)] = true
        for npc in people:
            _check("out of their way", npc.position.distance_to(wright.position) > 24.0, true)
    _check("by the wheel", wright.position, spot)
    _check("with each of his tools", seen.keys().all(func(a): return a in ["east_smith", "east_tongs", "east_wipe"]) and seen.size() == 3, true)
    _world.apply_npc_source_activity_changed({"id": "lewis", "kind": "", "object_id": ""})
    _run_for(12.0)
    _check("the job is done: at the steps", _pose_of(wright).ends_with("_idle") and wright.position.distance_to(DOOR) < 60.0, true)
    # The mill goes in the middle of a job: he hammers on where the engine has him.
    _world.apply_npc_source_activity_changed({"id": "lewis", "kind": "service", "object_id": MILL_ID})
    _run_for(12.0)
    _check("at the wheel again", wright.position, spot)
    _mill.remove_child(_work)
    _work.free()
    _check("the mill is gone: on his tile, still at the job", [wright.position, _pose_of(wright).ends_with("_smith")], [DOOR, true])
