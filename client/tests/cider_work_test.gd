extends SceneTree

## Headless harness for the cider mill at work (LLM-1561, cider_work.gd): the pole and
## the bar lie in the workers' hands, the work goes on only while the engine says that
## a batch is made, one alone takes turns, a second and a third share it out, nobody
## walks through the yard's things, and everybody is put back when they stop. With nothing
## to press (LLM-1718) the mill's people have chores, callers have places, and the wright
## is seen at his equipment job, here and in any other open building.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/cider_work_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const CiderWork = preload("res://scripts/cider_work.gd")
const MILL_ID := "mill"
const BAY := Vector2(2288, 112)
const LAYERS := [["body", {"skin": 2}], ["breeches", {"c3": 3}], ["shirt", {"c4": 26}], ["shoes", {"c4": 37}], ["hair", {"hair": 2}]]
const TESTS := ["_test_the_hands_hold_the_pole", "_test_the_hands_hold_the_bar", "_test_the_way_round", "_test_nobody_works_without_a_batch",
    "_test_one_alone_takes_turns", "_test_three_share_the_work", "_test_a_walk_wins", "_test_tapping_a_keg_is_no_yard_work", "_test_a_customer_does_not_work", "_test_the_appearance_event_starts_and_stops_it",
    "_test_the_mills_people_do_chores", "_test_callers_keep_their_places", "_test_the_wright_goes_round_with_his_tools", "_test_the_wright_keeps_clear_of_the_pressing",
    "_test_a_fresh_read_is_no_walk", "_test_the_mill_goes_while_he_mends", "_test_the_wright_without_a_press", "_test_more_people_than_chores", "_test_the_wright_elsewhere"]

var _failures := 0
var _checks := 0
var _world: Node = null
var _work: Node = null


func _initialize() -> void:
    create_timer(120.0).timeout.connect(quit.bind(2))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    for name in TESTS:
        _setup()
        call(name)
        _world.free()
    print("\n[cider_work_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _thing(id: String, asset_id: String, at: Vector2, sheet: String, size: Vector2) -> Node2D:
    var node := Node2D.new()
    node.position = at
    node.set_meta("object_id", id)
    node.set_meta("asset_id", asset_id)
    var art := Sprite2D.new()
    var cut := AtlasTexture.new()
    cut.atlas = load("res://assets/structures/%s.png" % sheet)
    cut.region = Rect2(Vector2.ZERO, size)
    art.texture = cut
    node.add_child(art)
    _world.add_child(node)
    _world.placed_objects[id] = node
    return node


func _setup() -> void:
    # world.gd without its start-up (the village fetch).
    var quiet := GDScript.new()
    quiet.source_code = "extends \"res://scripts/world.gd\"\nfunc _ready() -> void:\n    pass\nfunc _process(_delta: float) -> void:\n    pass\n"
    quiet.reload()
    _world = quiet.new()
    root.add_child(_world)
    _world.objects_node = _world
    var mill := _thing(MILL_ID, CiderWork.MILL, Vector2(2320, 80), "cider-mill", Vector2(332, 244))
    _thing("press", CiderWork.PRESS, Vector2(2352, 112), "cider-press", Vector2(179, 121))
    _thing("stone", CiderWork.GRINDER, Vector2(2544, 176), "cider-grinder", Vector2(190, 145))
    _thing("heap", CiderWork.HEAP, Vector2(2224, 144), "cider-heap", Vector2(92, 58))
    _world.sync_cider_work(mill)
    _world.sync_cider_work(mill)
    _work = mill.get_node("CiderWork")
    _check("one node does the work", mill.get_children().filter(func(c): return c.get_script() == CiderWork).size(), 1)
    _work.set_process(false)        # stepped by hand


func _person(id: String, making := "", inside := MILL_ID, clothes := "") -> Node2D:
    var layers := []
    for e in LAYERS:
        layers.append({"sheet": "res://assets/characters/layers/%s.png" % e[0], "ramps": e[1]})
    var data := {"rig": SalemRig.RIG, "layers": layers, "making": making, "work_clothes": clothes}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    doll.name = "CharacterSprite"
    var npc := Node2D.new()
    npc.position = BAY
    npc.set_meta("facing", "south")
    npc.set_meta("inside", inside != "")
    npc.set_meta("inside_structure_id", inside)
    npc.set_meta("sprite_data", data)
    npc.add_child(doll)
    _world.add_child(npc)
    _world.placed_npcs[id] = npc
    return npc


func _run_for(seconds: float, each := Callable()) -> void:
    for i in int(seconds * 30.0):
        _work._process(1.0 / 30.0)
        if each.is_valid():
            each.call()


func _anim(npc: Node2D) -> String:
    return String(_world._npc_sprite(npc).animation)


func _frame_of(id: String) -> Vector2:
    return ((_world.placed_objects[id].get_child(0) as Sprite2D).texture as AtlasTexture).region.position


func _test_the_hands_hold_the_pole() -> void:
    for i in 96:
        var u := i / 96.0
        var way := CiderWork.facing(CiderWork.heading(u))
        var hands: Array = SalemRig.POINTS["straight"][("east" if way == "west" else way) + "_push"][0]["hands"]
        var mid := Vector2((hands[0][0] + hands[1][0]) / 2.0 * (-1.0 if way == "west" else 1.0), (hands[0][1] + hands[1][1]) / 2.0)
        var off := CiderWork.grind_feet(u) + mid - CiderWork.pole_end(u)
        _check("round %d, %s: the hands are at the pole's end (%s)" % [i, way, off], off.length() < 14.0, true)
        _check("round %d: the feet are clear of the trough" % i, Vector2(CiderWork.grind_feet(u).x / 47.0, (CiderWork.grind_feet(u).y - 2.0) / 20.5).length() > 1.0, true)


func _test_the_hands_hold_the_bar() -> void:
    _check("a place for every frame of the press", CiderWork.BAR.size(), CiderWork.PRESS_FRAMES)
    for i in CiderWork.PRESS_FRAMES:
        var feet := CiderWork.press_feet(i / float(CiderWork.PRESS_FRAMES))
        _check("frame %d: he stands beside the press, out of the barn" % i, feet.x > 40.0 and 112.0 + feet.y > 82.0, true)


func _test_the_way_round() -> void:
    var yard: Array = _work._yard()
    _check("the yard's three things", yard.size(), 3)
    for to in [Vector2(2415, 100), Vector2(2620, 176), Vector2(2476, 188), Vector2(2270, 149)]:
        var from := BAY
        for p in CiderWork.way_round(BAY, to, yard):
            for i in 33:
                var at: Vector2 = from.lerp(p, i / 32.0)
                for box in yard:
                    _check("to %s: over nothing" % to, (box as Rect2).grow(-4.0).has_point(at) and not (box as Rect2).has_point(to), false)
            from = p
        _check("to %s: he gets there" % to, from, to)


func _test_nobody_works_without_a_batch() -> void:
    var npc := _person("reuben")
    _person("passer", "iron", "")
    _run_for(5.0)
    _check("he stands in the bay", npc.position, BAY)
    _check("the stone stands", _frame_of("stone"), Vector2.ZERO)


func _test_one_alone_takes_turns() -> void:
    var npc := _person("reuben", "cider_keg")
    var seen := {}
    var note := func() -> void:
        seen[_anim(npc).get_slice("_", 1)] = true
        if _frame_of("press") != Vector2.ZERO:
            seen["pressed"] = true
    _run_for(40.0, note)
    _check("he walked, and pushed the pole", seen.has("walk") and seen.has("push"), true)
    _check("the stone went round", _frame_of("stone") != Vector2.ZERO, true)
    _run_for(25.0, note)
    _check("and then pressed", seen.has("pull"), true)
    _check("the press went down", seen.has("pressed"), true)
    npc.get_meta("sprite_data")["making"] = ""
    _run_for(12.0)
    _check("the batch is done: he is back in the bay", npc.position, BAY)
    _check("standing", _anim(npc), "south_idle")
    var stone := _frame_of("stone")
    _run_for(3.0)
    _check("and the stone stands where it was", _frame_of("stone"), stone)


func _test_three_share_the_work() -> void:
    # The keeper is the one in the mill's clothes, whatever the order of the ids.
    var keeper := _person("z-keeper", "cider_keg", MILL_ID, "cider-mill")
    var hand := _person("a-hand", "cider_keg")
    var carrier := _person("b-hand", "cider_keg")
    var tipped := {"full": false, "emptied": false, "near": 1000.0}
    _run_for(12.0)
    _check("the keeper presses", _anim(keeper), "west_pull")
    _check("the hand is at the pole", _anim(hand).ends_with("_push"), true)
    _run_for(60.0, func() -> void:
        var b = carrier.get_node_or_null("CiderBasket")
        if b != null:
            tipped["full"] = tipped["full"] or (b.region_rect.position.x == 60.0 and _anim(carrier) == "east_walk")
            tipped["emptied"] = tipped["emptied"] or (tipped["full"] and b.region_rect.position.x == 0.0)
        tipped["near"] = minf(tipped["near"], carrier.position.distance_to(hand.position)))
    _check("never in the way of the one at the pole (%d px)" % tipped["near"], tipped["near"] > 24.0, true)
    _check("the third carries a full basket over", tipped["full"], true)
    _check("and tips it out", tipped["emptied"], true)
    _world.placed_npcs.erase("a-hand")
    hand.free()
    _run_for(12.0)
    _check("the hand has gone: the carrier takes the pole", _anim(carrier).ends_with("_push"), true)
    _check("without the basket", carrier.get_node_or_null("CiderBasket") == null or carrier.get_node("CiderBasket").is_queued_for_deletion(), true)


func _test_a_walk_wins() -> void:
    var npc := _person("reuben", "cider_keg")
    _run_for(12.0)
    # The engine has him set off: the walk places him, and this leaves him alone.
    npc.set_meta("walking", true)
    npc.position = Vector2(2000, 300)
    _run_for(1.0)
    _check("where the walk put him", npc.position, Vector2(2000, 300))
    # Also when the walk begins on the very spot where he worked.
    npc.remove_meta("walking")
    npc.position = BAY
    _run_for(12.0)
    var spot := npc.position
    _check("he is at work again", spot != BAY, true)
    npc.set_meta("walking", true)
    _run_for(0.2)
    _check("the walk's start is left alone", npc.position, spot)


## Only a keg is pressed: who taps one into mugs stays out of the yard.
func _test_tapping_a_keg_is_no_yard_work() -> void:
    var tapper := _person("reuben", "cider")
    _run_for(12.0)
    _check("alone at the tap: he stays", tapper.position, BAY)
    _person("jerusha", "cider_keg")
    _run_for(12.0)
    _check("nor is he taken as her helper", tapper.position, BAY)


func _test_a_customer_does_not_work() -> void:
    var keeper := _person("z-keeper", "cider_keg", MILL_ID, "cider-mill")
    var customer := _person("a-customer")
    _run_for(12.0)
    _check("the keeper is alone at the work", _work.workers(), ["z-keeper"])
    _check("he works", keeper.position != BAY, true)
    _check("the customer stays at the bay", customer.position, BAY)
    # Hired: the engine's event brings them to the pole, and the next one back.
    _world.apply_npc_appearance_changed({"id": "a-customer", "work_clothes": "", "clothes_wear": 0, "making": "cider_keg"})
    _run_for(12.0)
    _check("hired: they are at the pole", _anim(customer).ends_with("_push"), true)
    _check("and the keeper presses", _anim(keeper), "west_pull")
    _world.apply_npc_appearance_changed({"id": "a-customer", "work_clothes": "", "clothes_wear": 0, "making": ""})
    _run_for(12.0)
    _check("the job is done: back at the bay", customer.position, BAY)
    _check("the keeper goes on", _work.workers(), ["z-keeper"])


func _test_the_appearance_event_starts_and_stops_it() -> void:
    var npc := _person("reuben")
    _world.apply_npc_appearance_changed({"id": "reuben", "work_clothes": "cider-mill", "clothes_wear": 0, "making": "cider_keg"})
    _run_for(12.0)
    _check("he is at work", npc.position != BAY, true)
    _world.apply_npc_appearance_changed({"id": "reuben", "work_clothes": "", "clothes_wear": 0, "making": ""})
    _run_for(12.0)
    _check("he has stopped", npc.position, BAY)


## Reuben, whose post and mill it is, and Jerusha, who lives with him.
func _household() -> Array:
    var keeper := _person("reuben", "", MILL_ID, "cider-mill")
    keeper.set_meta("work_structure_id", MILL_ID)
    keeper.set_meta("home_structure_id", "cottage")
    var daughter := _person("jerusha")
    daughter.set_meta("home_structure_id", "cottage")
    _world.placed_objects[MILL_ID].set_meta("owner", "reuben")
    return [keeper, daughter]


func _service(npc: Node2D, on: bool, at := MILL_ID) -> void:
    _world.apply_npc_source_activity_changed({"id": _world.placed_npcs.find_key(npc), "kind": "service" if on else "", "object_id": at if on else ""})


func _pose_kind(npc: Node2D) -> String:
    return _anim(npc).get_slice("_", 1)


func _test_the_mills_people_do_chores() -> void:
    var people := _household()
    var caller := _person("a-caller")
    var seen := [{}, {}]
    var least := {"near": 1000.0}
    var yard: Array = _work._yard()
    _run_for(150.0, func() -> void:
        for i in 2:
            seen[i][_pose_kind(people[i])] = true
            for box in yard:
                _check("nobody stands in the yard's things", (box as Rect2).grow(-4.0).has_point(people[i].position), false)
        if _pose_kind(people[0]) != "walk" and _pose_kind(people[1]) != "walk":
            least["near"] = minf(least["near"], people[0].position.distance_to(people[1].position)))
    for i in 2:
        _check("sweeps, looks to the kegs, and stands between", seen[i].has("sweep") and seen[i].has("reach") and seen[i].has("idle"), true)
    _check("never both at one chore (%d px)" % least["near"], least["near"] > 30.0, true)
    _check("the caller keeps the bay", caller.position, BAY)
    _check("the press and the stone stand", [_frame_of("press"), _frame_of("stone")], [Vector2.ZERO, Vector2.ZERO])
    # A batch comes on: he goes to it, she keeps out of the way of the pole.
    people[0].get_meta("sprite_data")["making"] = "cider_keg"
    _run_for(12.0)
    _check("a batch: he is at the pole", _pose_kind(people[0]), "push")
    _run_for(60.0, func() -> void:
        if _pose_kind(people[0]) == "push" and _pose_kind(people[1]) != "walk":
            _check("she is out of his way", people[0].position.distance_to(people[1].position) > 24.0, true))
    people[1].set_meta("walking", true)
    _run_for(0.2)
    _check("who sets off plays at the usual pace", _world._npc_sprite(people[1]).speed_scale, 1.0)


func _test_callers_keep_their_places() -> void:
    var callers := []
    for i in 6:
        callers.append(_person("c%d" % i))
    _run_for(12.0)
    for i in 6:
        for j in i:
            _check("%d and %d stand apart" % [i, j], callers[i].position.distance_to(callers[j].position) > 20.0, true)
    _check("the first has the bay", callers[0].position, BAY)
    var second: Vector2 = callers[1].position
    _world.placed_npcs.erase("c0")
    callers[0].free()
    var late := _person("a-late")
    _run_for(8.0)
    _check("one has gone: the next stays where they are", callers[1].position, second)
    _check("who comes then has the free place", late.position, BAY)
    # A player is never moved, and has the bay to themselves.
    var player := _person("player")
    player.set_meta("actor_kind", "pc")
    _run_for(12.0)
    _check("the player is where the engine has them", player.position, BAY)
    _check("the caller makes room", late.position.distance_to(BAY) > 30.0, true)


func _test_the_wright_goes_round_with_his_tools() -> void:
    _household()
    var wright := _person("lewis")
    _service(wright, true)
    _check("the world itself has him hammer", _anim(wright), "east_smith")
    var seen := {}
    _run_for(60.0, func() -> void: seen["%s %s" % [_pose_kind(wright), "press" if wright.position.x < 2440.0 else "stone"]] = true)
    for what in ["smith press", "tongs press", "wipe stone", "smith stone"]:
        _check("he is at: " + what, seen.has(what), true)
    _service(wright, false)
    _run_for(12.0)
    _check("the job is done: he waits like any caller", [wright.position, _anim(wright)], [BAY, "south_idle"])


func _test_the_wright_keeps_clear_of_the_pressing() -> void:
    var keeper: Node2D = _household()[0]
    keeper.get_meta("sprite_data")["making"] = "cider_keg"
    var wright := _person("lewis")
    _service(wright, true)
    var least := {"near": 1000.0}
    var tools := {}
    var near := func() -> void:
        if _pose_kind(wright) != "walk":
            tools[_pose_kind(wright)] = true
            if _pose_kind(keeper) != "walk":
                least["near"] = minf(least["near"], wright.position.distance_to(keeper.position))
    _run_for(140.0, near)
    _check("one alone at the work: he is at the other thing (%d px)" % least["near"], least["near"] > 40.0, true)
    _check("with his tools", tools.has("smith") and tools.has("tongs") and tools.has("wipe"), true)
    _person("a-hand", "cider_keg")
    _run_for(25.0)
    _check("both in use: he rubs down the kegs", [wright.position, _anim(wright)], [Vector2(2238, 84), "west_wipe"])
    var daughter: Node2D = _world.placed_npcs["jerusha"]
    _run_for(60.0, func() -> void: _check("and she leaves them to him", _pose_kind(daughter) == "reach", false))


func _test_a_fresh_read_is_no_walk() -> void:
    var people := _household()
    _run_for(1.0 / 30.0)
    var walked := {}
    people[0].position = BAY
    _run_for(0.1, func() -> void: walked[_pose_kind(people[0])] = true)
    _check("put on his tile by a fresh read: back in his place at once", people[0].position.distance_to(BAY) > 30.0 and not walked.has("walk"), true)
    people[0].free()
    _world.placed_npcs.erase("reuben")
    var again := _person("reuben", "", MILL_ID, "cider-mill")
    again.set_meta("work_structure_id", MILL_ID)
    _run_for(0.1, func() -> void: walked[_pose_kind(again)] = true)
    _check("drawn anew: the same", again.position.distance_to(BAY) > 30.0 and not walked.has("walk"), true)


## The mill is taken off the map, or drawn anew, in the middle of his job.
func _test_the_mill_goes_while_he_mends() -> void:
    var wright := _person("lewis")
    _service(wright, true)
    _run_for(20.0)
    _check("he is at it", wright.position != BAY, true)
    _world._npc_sprite(wright).speed_scale = 0.5
    _work.get_parent().remove_child(_work)
    _work.free()
    _check("back at the bay, and the job goes on", [wright.position, _pose_kind(wright)], [BAY, "smith"])
    _check("at the usual pace", _world._npc_sprite(wright).speed_scale, 1.0)
    _service(wright, false)
    _check("until the engine ends it", _pose_kind(wright), "idle")


func _test_the_wright_without_a_press() -> void:
    var wright := _person("lewis")
    _service(wright, true)
    _run_for(3.0)
    _world.placed_objects["press"].free()
    _world.placed_objects.erase("press")
    _run_for(8.0)
    _check("no press: he is at the grinder", [wright.position.x > 2440.0, _pose_kind(wright)], [true, "wipe"])
    _world.placed_objects["stone"].free()
    _world.placed_objects.erase("stone")
    _run_for(12.0)
    _check("nor a grinder: the kegs", [wright.position, _anim(wright)], [Vector2(2238, 84), "west_wipe"])
    _thing("stone", CiderWork.GRINDER, Vector2(2544, 176), "cider-grinder", Vector2(190, 145))
    _run_for(12.0)
    _check("one is put there again", wright.position.x > 2440.0, true)


func _test_more_people_than_chores() -> void:
    var people := []
    for i in 6:
        people.append(_person("p%d" % i))
        people[i].set_meta("work_structure_id", MILL_ID)
    var hands: Dictionary = _work._hands
    var apart := func() -> void:
        var taken := {}
        for id in hands:
            if hands[id].has("chore"):
                _check("one chore, one of them", taken.has(hands[id]["chore"]), false)
                taken[hands[id]["chore"]] = true
    _run_for(40.0, apart)
    _check("four are at chores", hands.values().filter(func(h): return h.has("chore")).size(), CiderWork.CHORES.size())
    # A batch comes on while one sweeps by the grinder.
    var sweeper: Node2D = null
    for i in 60 * 30:
        _run_for(0.04)
        for id in hands:
            if hands[id].get("chore", -1) == CiderWork.BY_THE_GRINDER and hands[id]["step"] == "work":
                sweeper = _world.placed_npcs[id]
        if sweeper != null:
            break
    _check("one sweeps by the grinder", sweeper != null, true)
    var presser: Node2D = people[0] if people[0] != sweeper else people[1]
    presser.get_meta("sprite_data")["making"] = "cider_keg"
    _run_for(12.0)
    _check("he has left it (%s)" % sweeper.position, sweeper.position.x < 2440.0, true)
    _check("nobody waits on top of another", people.all(func(a): return people.all(func(b): return a == b or _pose_kind(a) == "walk" or _pose_kind(b) == "walk" or a.position.distance_to(b.position) > 20.0)), true)
    _run_for(30.0, func() -> void:
        apart.call()
        _check("none by the grinder while it goes", _work._in_use(CiderWork.GRINDER) and hands.values().any(func(h): return h["job"] == "chores" and h.get("chore", -1) == CiderWork.BY_THE_GRINDER), false))


## In any other open building the world has him hammer where he stands.
func _test_the_wright_elsewhere() -> void:
    var wright := _person("lewis", "", "stall")
    for facing in ["south", "west"]:
        wright.set_meta("facing", facing)
        _service(wright, true, "stall")
        _check("come %s: he hammers" % facing, _anim(wright), "west_smith" if facing == "west" else "east_smith")
        _service(wright, false)
        _check("and stops", _pose_kind(wright), "idle")
    _service(wright, true, "stall")
    _world.play_npc_animation(wright, "east", "walk")
    _service(wright, false)
    _check("a walk that has begun goes on", _anim(wright), "east_walk")
    # The job begins while the client still draws the walk in.
    wright.set_meta("walking", true)
    wright.set_meta("facing", "east")
    _world.play_npc_animation(wright, "east", "walk")
    _service(wright, true, "stall")
    _check("the walk in goes on", _anim(wright), "east_walk")
    wright.remove_meta("walking")
    _world._apply_activity_animation(wright)
    _check("there: he hammers", _anim(wright), "east_smith")
    # Straight from the job to one that has its own way out of the pose (milking).
    _service(wright, true, "stall")
    _world.apply_npc_source_activity_changed({"id": "lewis", "kind": "milk", "object_id": "stall"})
    _check("milking", _pose_kind(wright), "milk")
    # The ironmaster's own hammering is not the wright's: no word of the engine ends it.
    _world.play_npc_animation(wright, "east", "smith")
    _service(wright, false)
    _check("the Bloomery's own work is left alone", _anim(wright), "east_smith")
