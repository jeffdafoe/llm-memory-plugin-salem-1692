extends SceneTree

## Headless harness for the well's shared bucket (well_bucket.gd) and the
## drinkers world.gd counts at it: the first drinker hauls the bucket up and
## then drinks, later drinkers drink, the bucket stays up while anyone drinks
## and goes down after the last one. Someone still thirsty comes back to it for
## a turn now and then until the engine says they are done (LLM-1569).
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/well_bucket_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## world.gd is instantiated off-tree via .new() so _ready()
## never fires; tweens are stepped by hand.

const WellBucket = preload("res://scripts/well_bucket.gd")

const TESTS := [
    "_test_is_well",
    "_test_bucket_places",
    "_test_raise_and_lower",
    "_test_check_drinkers",
    "_test_world_shared_bucket",
    "_test_world_removed_drinker",
    "_test_world_cranks",
    "_test_world_hauler_leaves",
    "_test_turns",
    "_test_turns_wait_for_a_place",
    "_test_turn_not_taken",
    "_test_walking_off_ends_a_turn",
    "_test_turn_gives_way",
    "_test_map_walk_takes_over",
    "_test_turn_timer",
    "_test_drinking_at_from_the_agents_read",
]

const Villager = preload("res://tests/villager_fixture.gd")

# world.gd on the tree without its start-up (the village fetch). Compiled when
# the test runs: world.gd needs the autoloads, which are not there at load.
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""

var _world: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = Villager.sheets()
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    _world.free()
    print("\n[well_bucket_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[well_bucket_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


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


## A well as _place_object draws it: the painted 96x160 art at 1x, anchored at 0.5/0.85,
## with its drink row and its pail.
func _well() -> Node2D:
    var well := Node2D.new()
    var art := Sprite2D.new()
    art.centered = false
    art.scale = Vector2(1, 1)
    art.position = Vector2(-96 * 0.5, -160 * 0.85)
    well.add_child(art)
    well.set_meta("refreshes", [{"attribute": "thirst", "gather_item": ""}, {"attribute": "", "gather_item": "water"}])
    # In the tree, so the bucket's tweens step.
    root.add_child(well)
    return well


## A drinker standing below the well, facing east.
func _drinker() -> Node2D:
    var c := Node2D.new()
    var doll: AnimatedSprite2D = _world._build_character_sprite(Villager.sprite())
    c.add_child(doll)
    c.position = Vector2(0, 64)
    c.set_meta("facing", "east")
    doll.play("east_idle")
    return c


func _drink(c: Node2D, well_id: String) -> void:
    c.set_meta("source_activity_kind", "refresh")
    c.set_meta("source_activity_object_id", well_id)
    _world._apply_activity_animation(c)


func _stop(c: Node2D) -> void:
    c.set_meta("source_activity_kind", "")
    c.set_meta("source_activity_object_id", "")
    _world._apply_activity_animation(c)


## Run the bucket's tween to its end.
func _finish(bucket) -> void:
    if bucket.tween != null and bucket.tween.is_valid():
        bucket.tween.custom_step(10.0)


func _test_is_well() -> void:
    var well := _well()
    _check("pail row: a well", WellBucket.is_well(well), true)
    well.set_meta("refreshes", [{"attribute": "thirst", "gather_item": ""}])
    _check("drink row alone: not a well", WellBucket.is_well(well), false)
    well.set_meta("refreshes", "junk")
    _check("malformed rows: not a well", WellBucket.is_well(well), false)
    well.free()
    _done()


func _test_bucket_places() -> void:
    var well := _well()
    var bucket = WellBucket.of(well, func() -> int: return 1)
    _check("made", bucket != null, true)
    _check("the same bucket asked again", WellBucket.of(well, func() -> int: return 1), bucket)
    _check("drawn at the well's scale", bucket.scale, Vector2(1, 1))
    _check("drawn over the well's art", bucket.get_index() > well.get_child(0).get_index(), true)
    _check("down: hidden", bucket.visible, false)
    var art: Sprite2D = well.get_child(0)
    _check("mouth place in the well's coordinates", bucket._at(WellBucket.MOUTH), art.position + WellBucket.MOUTH)
    well.position = Vector2(100, 200)
    var at: Vector2 = well.position
    _check("its first place: beside it, turned to it", WellBucket.place(well, 0), {"at": at + Vector2(47, -7), "facing": "west"})
    _check("from the right: the place on the right", WellBucket.free_place(well, at + Vector2(64, 0), []), 0)
    _check("from the left: the one on the left", WellBucket.free_place(well, at + Vector2(-64, 0), []), 1)
    _check("a place taken is not given again", WellBucket.free_place(well, at + Vector2(64, 0), [0]), 1)
    _check("both taken: none", WellBucket.free_place(well, at, [0, 1]), -1)
    var bare := Node2D.new()
    root.add_child(bare)
    _check("no art yet: its places stand about it all the same", WellBucket.place(bare, 0)["at"], Vector2(47, -7))
    _check("no art: no bucket", WellBucket.of(bare, func() -> int: return 1), null)
    bare.free()
    var off := _well()
    root.remove_child(off)
    _check("well not on the map: no bucket", WellBucket.of(off, func() -> int: return 1), null)
    root.add_child(off)
    _check("back on the map: a bucket", WellBucket.of(off, func() -> int: return 1) != null, true)
    root.remove_child(off)
    _check("taken off the map with its bucket: none handed out", WellBucket.of(off, func() -> int: return 1), null)
    off.free()
    well.free()
    _done()


func _test_raise_and_lower() -> void:
    var well := _well()
    var bucket = WellBucket.of(well, func() -> int: return 1)
    _check("first raise starts a haul", bucket.raise(), true)
    _check("rising", bucket.state, WellBucket.State.RISING)
    _check("shown", bucket.visible, true)
    _check("starts down the shaft", bucket.position, bucket._at(WellBucket.MOUTH + Vector2(0, WellBucket.DEPTH)))
    _check("starts unseen", bucket.modulate.a, 0.0)
    _check("raise while rising: no second haul", bucket.raise(), false)
    _finish(bucket)
    _check("up", bucket.state, WellBucket.State.UP)
    _check("hangs at the mouth", bucket.position, bucket._at(WellBucket.MOUTH))
    _check("seen", bucket.modulate.a, 1.0)
    _check("raise while up: no haul", bucket.raise(), false)
    bucket.lower()
    _check("sinking", bucket.state, WellBucket.State.SINKING)
    _check("raise while sinking: hauled again", bucket.raise(), true)
    _check("rising again", bucket.state, WellBucket.State.RISING)
    var mid: Vector2 = bucket.position
    bucket.lower()
    _check("lowered mid-haul: sinks from where it was", bucket.position, mid)
    _finish(bucket)
    _check("down", bucket.state, WellBucket.State.DOWN)
    _check("down the shaft, not off to the side", bucket.position, bucket._at(WellBucket.MOUTH + Vector2(0, WellBucket.DEPTH)))
    _check("down: hidden again", bucket.visible, false)
    bucket.lower()
    _check("lower while down: stays down", bucket.state, WellBucket.State.DOWN)
    well.free()
    _done()


func _test_check_drinkers() -> void:
    var well := _well()
    var count := [1]
    var bucket = WellBucket.of(well, func() -> int: return count[0])
    bucket.raise()
    _finish(bucket)
    bucket.check_drinkers()
    _check("a drinker: stays up", bucket.state, WellBucket.State.UP)
    count[0] = 0
    bucket.check_drinkers()
    _check("nobody: goes down", bucket.state, WellBucket.State.SINKING)

    # The bucket's own Timer, unprompted: a drinker who vanishes without a clear
    # (nothing calls check_drinkers) still lets the bucket down.
    count[0] = 1
    bucket.raise()
    _finish(bucket)
    count[0] = 0
    await create_timer(WellBucket.CHECK * 2.0 + 0.2).timeout
    _check("timer: nobody left, goes down unprompted", bucket.state != WellBucket.State.UP, true)
    well.free()
    _done()


func _test_world_shared_bucket() -> void:
    var well := _well()
    _world.placed_objects["w1"] = well
    var a := _drinker()
    var b := _drinker()
    _world.placed_npcs["a"] = a
    _world.placed_npcs["b"] = b
    var doll_a: AnimatedSprite2D = a.get_node("CharacterSprite")
    var doll_b: AnimatedSprite2D = b.get_node("CharacterSprite")

    _drink(a, "w1")
    var bucket = well.get_node_or_null("WellBucket")
    _check("first drinker brings the bucket", bucket != null, true)
    _check("its sheet: the packed pail", bucket.texture != null and bucket.texture == WellBucket.PAIL, true)
    _check("coming up", bucket.state, WellBucket.State.RISING)
    _check("first drinker hauls, beside the well", doll_a.animation, &"west_crank")
    _check("faces the well", a.get_meta("facing"), "west")
    _check("counted at the well", _world._well_drinkers("w1"), 1)

    _drink(b, "w1")
    _check("second drinker waits for it, on the other side", doll_b.animation, &"east_idle")
    _check("two at the well", _world._well_drinkers("w1"), 2)

    # The haul is over: the hauler drinks too.
    _finish(bucket)
    _check("the bucket is up: both drink", [doll_a.animation, doll_b.animation], [&"west_kneel", &"east_kneel"])

    _stop(a)
    _check("first done: back to idle", doll_a.animation, &"west_idle")
    _check("one still drinking: bucket stays up", bucket.state, WellBucket.State.UP)
    _stop(b)
    _check("last done: bucket goes down", bucket.state, WellBucket.State.SINKING)
    _finish(bucket)

    # The next drinker hauls it up again.
    _drink(b, "w1")
    _check("bucket down: the next drinker hauls", doll_b.animation, &"west_crank")
    _stop(b)

    # Eating, or a harvest at the well (carrying water off), brings no bucket up.
    _finish(bucket)
    b.set_meta("source_activity_kind", "harvest")
    b.set_meta("source_activity_object_id", "w1")
    _world._apply_activity_animation(b)
    _check("water carry: no bucket", bucket.state, WellBucket.State.DOWN)
    _stop(b)

    _world.placed_npcs.erase("a")
    _world.placed_npcs.erase("b")
    _world.placed_objects.erase("w1")
    a.free()
    b.free()
    well.free()
    _done()


func _test_world_removed_drinker() -> void:
    var well := _well()
    _world.placed_objects["w1"] = well
    var a := _drinker()
    _world.placed_npcs["a"] = a
    _drink(a, "w1")
    var bucket = well.get_node("WellBucket")
    _finish(bucket)
    _world.remove_npc_by_id("a")
    _check("the only drinker removed: bucket goes down", bucket.state, WellBucket.State.SINKING)
    _world.placed_objects.erase("w1")
    well.free()
    _done()


## A villager turns the crank beside the roller, from whichever
## side they came, then steps in and drinks.
func _test_world_cranks() -> void:
    var well := _well()
    var art: Sprite2D = well.get_child(0)
    var whole := AtlasTexture.new()
    whole.atlas = load("res://assets/trees/well-roofed.png")
    whole.region = Rect2(0, 0, 96, 160)
    art.texture = whole
    _world.placed_objects["w1"] = well
    var a := Node2D.new()
    var doll: AnimatedSprite2D = _world._build_character_sprite(Villager.sprite())
    a.add_child(doll)
    a.position = Vector2(-64, 0)
    _world.placed_npcs["a"] = a
    _drink(a, "w1")
    _check("hauls at the crank", doll.animation, &"west_crank")
    _check("from beside the roller's end", _world._well_aim(a, well),
        {"facing": "west", "step": well.position + Vector2(-48, -136) + WellBucket.CRANK["at"] - a.position})
    var bucket = well.get_node("WellBucket")
    bucket.tween.custom_step(0.1)
    _check("the crank is off the well while they turn it", (art.texture as AtlasTexture).region.position.x, 192.0)
    _finish(bucket)
    _check("and back on it after", art.texture, whole)
    _check("then drinks", doll.animation, &"west_kneel")
    _check("at the place nearest it", a.get_meta("well_place"), 0)
    _stop(a)
    _world.placed_npcs.erase("a")
    _world.placed_objects.erase("w1")
    a.free()
    well.free()
    _done()


## The hauler goes while the bucket is still rising: it sinks, and the next one
## there brings it up and drinks. The same when the hauler is removed.
func _test_world_hauler_leaves() -> void:
    for removed in [false, true]:
        var well := _well()
        _world.placed_objects["w1"] = well
        var a := _drinker()
        var b := _drinker()
        _world.placed_npcs["a"] = a
        _world.placed_npcs["b"] = b
        _drink(a, "w1")
        _drink(b, "w1")
        var doll: AnimatedSprite2D = b.get_node("CharacterSprite")
        var bucket = well.get_node("WellBucket")
        bucket.tween.custom_step(0.5)
        if removed:
            _world.remove_npc_by_id("a")
        else:
            _stop(a)
        _check("the next one hauls (removed: %s)" % removed, [bucket.state, str(doll.animation).ends_with("_crank")], [WellBucket.State.RISING, true])
        _finish(bucket)
        _check("and drinks", [bucket.state, str(doll.animation).ends_with("_kneel")], [WellBucket.State.UP, true])
        _stop(b)
        _check("last one gone: it goes down", bucket.state, WellBucket.State.SINKING)
        if not removed:
            # A well drawn again mid-haul: whoever is seen to first hauls its new
            # bucket, and the old hauler leaving does not let it down.
            _finish(bucket)
            _drink(a, "w1")
            _drink(b, "w1")
            bucket.free()
            _world._apply_activity_animation(b)
            bucket = well.get_node("WellBucket")
            _stop(a)
            _check("the new bucket keeps coming up", [bucket.state, bucket.hauler == b], [WellBucket.State.RISING, true])
            _stop(b)
        _world.placed_npcs.erase("a")
        _world.placed_npcs.erase("b")
        _world.placed_objects.erase("w1")
        if not removed:
            a.free()
        b.free()
        well.free()
    _done()


func _doll(c: Node2D) -> AnimatedSprite2D:
    return c.get_node("CharacterSprite")


## A well on the map as "w1" with its pin on the drinkers' tile, and so many
## drinkers there.
func _at_the_well(n: int) -> Array:
    var well := _well()
    well.set_meta("effective_loiter_offset_x", 0)
    well.set_meta("effective_loiter_offset_y", 2)
    _world.placed_objects["w1"] = well
    var out := [well]
    for i in n:
        var c := _drinker()
        _world.placed_npcs["p%d" % i] = c
        out.append(c)
    return out


func _clear(there: Array) -> void:
    for i in there.size() - 1:
        _world.placed_npcs.erase("p%d" % i)
    _world.placed_objects.erase("w1")
    for node in there:
        node.free()


func _started(i: int, well_id: String = "w1") -> void:
    _world.apply_npc_drinking_started({"id": "p%d" % i, "object_id": well_id})


func _ended(i: int, well_id: String = "w1") -> void:
    _world.apply_npc_drinking_ended({"id": "p%d" % i, "object_id": well_id})


## The first drink, the engine's frames in the order it sends them.
func _first_drink(there: Array, i: int) -> void:
    _drink(there[i + 1], "w1")
    _finish(there[0].get_node("WellBucket"))
    _started(i)
    _stop(there[i + 1])


func _test_turns() -> void:
    var there := _at_the_well(1)
    var a: Node2D = there[1]
    _first_drink(there, 0)
    var bucket = there[0].get_node("WellBucket")
    _check("after the first drink: off the bucket", [_doll(a).animation.ends_with("_idle"), a.has_meta("well_drink_at")], [true, false])
    _check("still thirsty: the bucket stays up", bucket.state, WellBucket.State.UP)
    bucket.check_drinkers()
    _check("and its own check leaves it up", bucket.state, WellBucket.State.UP)
    for turn in 2:
        _world._on_well_turn_timer(a)
        _check("turn %d: drinks, no crank" % turn, _doll(a).animation.ends_with("_kneel"), true)
        _check("turn %d: the dips are timed from the bucket" % turn, a.get_meta("well_turn"), "drinking")
        _started(0)
        _check("turn %d: the start sent again leaves it be" % turn, a.get_meta("well_turn"), "drinking")
        _world._on_well_turn_timer(a)
        _check("turn %d over: steps back" % turn, [_doll(a).animation.ends_with("_idle"), a.has_meta("well_turn")], [true, false])
        _check("turn %d over: the bucket stays up" % turn, bucket.state, WellBucket.State.UP)
    _world._on_well_turn_timer(a)
    _ended(0, "w2")
    _check("the end of a drink elsewhere: not theirs", a.has_meta("well_turn"), true)
    _ended(0)
    _check("quenched mid-turn: steps back", [_doll(a).animation.ends_with("_idle"), a.has_meta("drinking_at")], [true, false])
    _check("nobody thirsty left: the bucket goes down", bucket.state, WellBucket.State.SINKING)
    _finish(bucket)
    _world._on_well_turn_timer(a)
    _check("and no more turns", a.has_meta("well_turn"), false)

    # Loaded while someone is between two turns: the bucket is down, so the turn
    # hauls it up first and drinks once it is there.
    _started(0)
    _world._on_well_turn_timer(a)
    _check("bucket down: the turn hauls it", _doll(a).animation.ends_with("_crank"), true)
    _check("not drinking yet", a.get_meta("well_turn"), "going")
    _finish(bucket)
    _check("then drinks", [_doll(a).animation.ends_with("_kneel"), a.get_meta("well_turn")], [true, "drinking"])
    _clear(there)
    _done()


## Two places at the bucket: a third takes no turn until one is free.
func _test_turns_wait_for_a_place() -> void:
    var there := _at_the_well(3)
    for i in 3:
        _first_drink(there, i)
        _check("%d: the bucket stays up for the thirsty" % i, there[0].get_node("WellBucket").state, WellBucket.State.UP)
    for i in 3:
        _world._on_well_turn_timer(there[i + 1])
    _check("two take their turn, the third keeps to their tile",
        [there[1].has_meta("well_turn"), there[2].has_meta("well_turn"), there[3].has_meta("well_turn")], [true, true, false])
    _check("on either side", there[1].get_meta("well_place") != there[2].get_meta("well_place"), true)
    _world._on_well_turn_timer(there[1])
    _world._on_well_turn_timer(there[3])
    _check("a place free: the third drinks", _doll(there[3]).animation.ends_with("_kneel"), true)
    _clear(there)
    _done()


func _test_turn_not_taken() -> void:
    var there := _at_the_well(1)
    var a: Node2D = there[1]
    var set_up := {
        "off the well's pin": func(): a.position = Vector2(320, 64),
        "busy at something": func(): a.set_meta("source_activity_kind", "harvest"),
        "asleep": func(): a.set_meta("dormant", "sleeping"),
        "indoors": func(): a.set_meta("inside", true),
        "the well is broken": func(): there[0].set_meta("current_state", "damaged"),
    }
    _started(0)
    for why in set_up:
        set_up[why].call()
        _world._on_well_turn_timer(a)
        _check("no turn: %s" % why, a.has_meta("well_turn"), false)
        a.position = Vector2(0, 64)
        a.set_meta("source_activity_kind", "")
        a.set_meta("dormant", "")
        a.set_meta("inside", false)
        there[0].set_meta("current_state", "default")
    _world._on_well_turn_timer(a)
    _check("none of those: a turn", a.has_meta("well_turn"), true)
    _clear(there)
    _done()


## The walk owns the sprite from its start; the engine's end comes later.
func _test_walking_off_ends_a_turn() -> void:
    for in_turn in [true, false]:
        var there := _at_the_well(1)
        var a: Node2D = there[1]
        _first_drink(there, 0)
        var bucket = there[0].get_node("WellBucket")
        if in_turn:
            _world._on_well_turn_timer(a)
        a.set_meta("walking", {"path": [Vector2(320, 64)]})
        _world.end_well_walk_back(a)
        _doll(a).play("east_walk")
        _check("walking off (in a turn: %s): no turn" % in_turn, [a.has_meta("well_turn"), a.has_meta("well_drink_at")], [false, false])
        bucket.check_drinkers()
        _check("the bucket goes down", bucket.state, WellBucket.State.SINKING)
        _world._on_well_turn_timer(a)
        _check("no turn on the way", a.has_meta("well_turn"), false)
        _ended(0)
        _check("the late end leaves the walk alone", _doll(a).animation, &"east_walk")
        _clear(there)
    _done()


## A turn breaks off for a new well, a real drink and sleep, and its timer does
## not end what took over.
func _test_turn_gives_way() -> void:
    var there := _at_the_well(1)
    var a: Node2D = there[1]
    var bucket = null
    _first_drink(there, 0)
    bucket = there[0].get_node("WellBucket")

    _world._on_well_turn_timer(a)
    _started(0, "w2")
    _check("drinking at another well: off this one's bucket",
        [a.has_meta("well_turn"), a.has_meta("well_drink_at"), a.get_meta("drinking_at")], [false, false, "w2"])
    _check("which goes down", bucket.state, WellBucket.State.SINKING)
    _ended(0, "w1")
    _check("the first well's late end: still drinking at the second", a.get_meta("drinking_at"), "w2")
    _finish(bucket)

    _started(0)
    _world._on_well_turn_timer(a)
    _finish(bucket)
    _world.apply_npc_source_activity_changed({"id": "p0", "kind": "refresh", "object_id": "w1"})
    _check("a real drink: takes the turn over at the bucket",
        [a.has_meta("well_turn"), _doll(a).animation.ends_with("_kneel")], [false, true])
    _world._on_well_turn_timer(a)
    _check("the timer leaves it alone", [a.has_meta("well_turn"), _doll(a).animation.ends_with("_kneel")], [false, true])
    _world.apply_npc_source_activity_changed({"id": "p0"})
    _check("over: back to idle, the bucket up", [_doll(a).animation.ends_with("_idle"), bucket.state], [true, WellBucket.State.UP])

    _world._on_well_turn_timer(a)
    _world.apply_npc_dormancy_changed({"id": "p0", "state": "sleeping"})
    _check("asleep: no turn", [a.has_meta("well_turn"), a.has_meta("well_drink_at")], [false, false])
    _clear(there)
    _done()


## A walk on the map through the real npc_walking and npc_arrived handlers, with
## the drawn steps running: started while they step in to the bucket, while they
## drink, and while they step back.
func _test_map_walk_takes_over() -> void:
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    var off_tree := _world
    _world = quiet.new()
    root.add_child(_world)
    _world._npc_sheets = Villager.sheets()
    var events = load("res://scripts/event_client.gd").new()
    events.world = _world
    var api = root.get_node("VillageApi")
    for phase in ["stepping in", "drinking", "stepping back"]:
        var there := _at_the_well(1)
        var a: Node2D = there[1]
        var doll := _doll(a)
        _world.add_child(a)
        a.position = api.tile_to_world(0, 2)
        there[0].position = api.tile_to_world(0, 0)
        var stands := doll.position
        _started(0)
        _world._on_well_turn_timer(a)
        if phase != "stepping in":
            # Along the walk to the crank, the haul and the step in to drink.
            for i in 8:
                if doll.has_meta("work_tween") and doll.get_meta("work_tween").is_valid():
                    doll.get_meta("work_tween").custom_step(10.0)
                _finish(there[0].get_node("WellBucket"))
            _check("%s: got to the bucket" % phase, a.get_meta("well_turn", ""), "drinking")
        if phase == "stepping back":
            _world._on_well_turn_timer(a)
            _check("%s: on the way" % phase, doll.has_meta("well_walk_back"), true)
        events._on_npc_walking({"id": "p0", "attempt_id": 1, "path": [{"x": 0, "y": 2}, {"x": 1, "y": 2}, {"x": 5, "y": 2}]})
        _check("%s: the map walk has the sprite" % phase, doll.animation, &"east_walk")
        await create_timer(0.5).timeout
        _check("%s: and keeps it" % phase, doll.animation, &"east_walk")
        _check("%s: drawn where they are" % phase, doll.position.is_equal_approx(stands), true)
        events._on_npc_arrived({"id": "p0", "attempt_id": 1, "x": 5, "y": 2})
        if a.has_meta("walking"):
            _world._walk_clock_override_s = Time.get_ticks_msec() / 1000.0 + 60.0
            _world._tick_npc_walk(a)
            _world._walk_clock_override_s = -1.0
        _check("%s: idle on arrival" % phase, doll.animation.ends_with("_idle"), true)
        _check("%s: nothing left of the turn" % phase,
            [a.has_meta("well_turn"), a.has_meta("well_drink_at"), doll.has_meta("well_walk"), doll.has_meta("well_walk_back"), doll.has_meta("work_base")],
            [false, false, false, false, false])
        _clear(there)
    events.free()
    _world.free()
    _world = off_tree
    _done()


## On the tree the turns come by themselves.
func _test_turn_timer() -> void:
    var there := _at_the_well(1)
    var a: Node2D = there[1]
    root.add_child(a)
    _started(0)
    var timer: Timer = a.get_node("WellTurns")
    _check("the first turn: in 20 to 30 seconds", timer.time_left >= 19.0 and timer.time_left <= 30.0, true)
    timer.start(0.05)
    await create_timer(0.3).timeout
    _check("the timer starts the turn", a.has_meta("well_turn"), true)
    _finish(there[0].get_node("WellBucket"))
    _check("two dips long", timer.time_left > 3.0 and timer.time_left <= _world.WELL_TURN_DRINK, true)
    timer.start(0.05)
    await create_timer(0.3).timeout
    _check("and ends it", a.has_meta("well_turn"), false)
    _check("the next one is on its way", timer.time_left >= 19.0, true)
    _world._on_well_turn_timer(a)
    _check("in a turn: the short wait", timer.time_left <= _world.WELL_TURN_LIMIT, true)
    _started(0, "w2")
    _check("another well: a full wait again", timer.time_left >= 19.0, true)
    _ended(0, "w1")
    _check("the first well's late end leaves it running", timer.is_stopped(), false)
    _ended(0, "w2")
    _check("done: no timer", timer.is_stopped(), true)
    _clear(there)
    _done()


## A client that loads while someone is drinking on: the read names the well,
## through normalize_agent and _render_npc.
func _test_drinking_at_from_the_agents_read() -> void:
    var there := _at_the_well(0)
    var objects := Node2D.new()
    root.add_child(objects)
    _world.objects_node = objects
    for at in ["w1", ""]:
        var dto := {"id": "loaded", "x": 0, "y": 0, "facing": "south", "sprite": Villager.sprite()}
        if at != "":
            dto["drinking_at"] = at
        _world._render_npc(root.get_node("VillageApi").normalize_agent(dto))
        var c: Node2D = _world.placed_npcs.get("loaded", null)
        _check("drawn", c != null, true)
        if c != null:
            _check("drinking at %s" % [at], str(c.get_meta("drinking_at", "")), at)
            var timer: Timer = c.get_node_or_null("WellTurns")
            _check("turns to come: %s" % [at != ""], timer != null and not timer.is_stopped(), at != "")
            _world.placed_npcs.erase("loaded")
            c.free()
    _world.objects_node = null
    objects.free()
    _clear(there)
    _done()
