extends SceneTree

## Headless harness for the cider mill at work (LLM-1561, cider_work.gd): the pole and
## the bar lie in the workers' hands, the work goes on only while the engine says that
## a batch is made, one alone takes turns, a second and a third share it out, nobody
## walks through the yard's things, and everybody is put back when they stop.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/cider_work_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const CiderWork = preload("res://scripts/cider_work.gd")
const MILL_ID := "mill"
const BAY := Vector2(2288, 112)
const LAYERS := [["body", {"skin": 2}], ["breeches", {"c3": 3}], ["shirt", {"c4": 26}], ["shoes", {"c4": 37}], ["hair", {"hair": 2}]]
const TESTS := ["_test_the_hands_hold_the_pole", "_test_the_hands_hold_the_bar", "_test_the_way_round", "_test_nobody_works_without_a_batch",
    "_test_one_alone_takes_turns", "_test_three_share_the_work", "_test_a_walk_wins", "_test_tapping_a_keg_is_no_yard_work", "_test_a_customer_does_not_work", "_test_the_appearance_event_starts_and_stops_it"]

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
    _run_for(0.2)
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
    _run_for(0.2)
    _check("the job is done: back at the bay", customer.position, BAY)
    _check("the keeper goes on", _work.workers(), ["z-keeper"])


func _test_the_appearance_event_starts_and_stops_it() -> void:
    var npc := _person("reuben")
    _world.apply_npc_appearance_changed({"id": "reuben", "work_clothes": "cider-mill", "clothes_wear": 0, "making": "cider_keg"})
    _run_for(12.0)
    _check("he is at work", npc.position != BAY, true)
    _world.apply_npc_appearance_changed({"id": "reuben", "work_clothes": "", "clothes_wear": 0, "making": ""})
    _run_for(0.2)
    _check("he has stopped", npc.position, BAY)
