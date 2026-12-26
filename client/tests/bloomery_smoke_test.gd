extends SceneTree

## Headless harness for the Bloomery's smoke and the village's wind (LLM-1261).
## Checks:
##   - the stack's flue is the dark top of the stack painted on the sheet
##     (tools/structure-art/bloomery.py flue_offset);
##   - the Bloomery smokes (stack and haze) while anyone is inside it and stops
##     when the last one leaves; a villager inside another building does not
##     light it; a Bloomery placed with someone already inside smokes; the
##     haze is in the shed's layer, so whoever stands before the shed is
##     drawn over it, and the stack's smoke is over everyone;
##   - the stack billows in bursts at uneven gaps, the same for everyone at a
##     given time, and trickles between; a chimney does not;
##   - the haze swells and thins with the bursts;
##   - a villager inside the Bloomery works its furnace in bouts (hammer,
##     tongs, rests), stands back out of a burst and comes back after,
##     and stops when something else takes him over or he leaves;
##   - bog ore is dug with the hatchet's swing, throwing peat and ore;
##   - the village's breeze stays between calm and breezy, is the same for the
##     same place and time, rolls west to east at BREEZE_SPEED, and has both
##     calms and blows across a day;
##   - none of the painted puffs looks like a regular figure such as a star
##     (LLM-1590), or much like another one turned;
##   - every size of them on the sheet holds about the smoke its radius says,
##     and each radius drawn finds its row.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/bloomery_smoke_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_flue_is_the_stack",
    "_test_pall_levels_and_spreads",
    "_test_furnace_bursts",
    "_test_haze_follows_the_bursts",
    "_test_furnace_work",
    "_test_furnace_flare",
    "_test_forge_sparks",
    "_test_furnace_work_cut_short",
    "_test_pit_is_dug",
    "_test_smoke_follows_the_workers",
    "_test_village_breeze",
    "_test_puffs_are_uneven",
    "_test_puff_sizes",
]

const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")
const FurnaceWork = preload("res://scripts/furnace_work.gd")
const WorkChips = preload("res://scripts/work_chips.gd")

## As migration LLM-1261-bloomery-art sets them.
const BLOOMERY := "235f7d16-af53-474f-a8ce-d5fd868caf2d"
const SHEET := "res://assets/structures/bloomery.png"
const FRAME := Vector2i(208, 196)
const ANCHOR := Vector2(102.0 / 208.0, 144.0 / 196.0)
const AT := Vector2(3250, 330)
const NOW := 1796500000.0

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[bloomery_smoke_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[bloomery_smoke_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _register(catalog: Node) -> void:
    catalog.sheet_cache[SHEET] = load(SHEET)
    catalog.assets[BLOOMERY] = {"anchor_x": ANCHOR.x, "anchor_y": ANCHOR.y, "render_scale": 1.0,
        "category": "structure",
        "states": [
            {"state": "default", "sheet": SHEET, "src_x": 0, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["day-active"]},
            {"state": "lit", "sheet": SHEET, "src_x": FRAME.x, "src_y": 0, "src_w": FRAME.x, "src_h": FRAME.y, "tags": ["night-active"]}]}


func _world() -> Node2D:
    var world = load("res://scripts/world.gd").new()
    world.objects_node = Node2D.new()
    root.add_child(world.objects_node)
    world._engine_clock_unix = NOW
    world._engine_clock_read_ms = Time.get_ticks_msec()
    return world


func _free(world) -> void:
    world.objects_node.queue_free()
    world.free()


func _place(world, id := "bloomery") -> Node2D:
    world._place_object({"id": id, "asset_id": BLOOMERY, "x": AT.x, "y": AT.y, "current_state": "default",
        "tags": ["business", "wholesaler", "bloomery"]})
    return world.placed_objects[id]


## A villager standing out of doors, the shape world.gd keeps (as
## house_west_small_test.gd builds it), in placed_npcs.
func _villager(world, id: String) -> Node2D:
    var v := Node2D.new()
    v.position = AT
    v.set_meta("facing", "south")
    v.set_meta("inside", false)
    v.set_meta("inside_structure_id", "")
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.sprite_frames = SpriteFrames.new()
    v.add_child(sprite)
    world.objects_node.add_child(v)
    world.placed_npcs[id] = v
    return v


## The inside change the engine sends, through world.apply_npc_inside_change.
func _go(world, id: String, inside: String) -> void:
    world.apply_npc_inside_change({"id": id, "inside": inside != "", "inside_structure_id": inside, "x": 162, "y": 123})


const NPC_SHEET := "/tilesets/test/villager.png"


## A villager row as the NPC list gives it (agent_room_square_test.gd's), for
## world._render_npc.
func _row(id: String, inside: String) -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    var sprite := {"id": "p", "sheet": NPC_SHEET, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}
    var api: Node = root.get_node("VillageApi")
    return api.normalize_agent(JSON.parse_string(JSON.stringify({"id": id, "display_name": id, "kind": "npc_stateful",
        "state": "idle", "x": 162, "y": 123, "facing": "south", "inside_structure_id": inside, "sprite": sprite})))


func _smoking(node: Node2D) -> Array:
    var out := []
    for part in ["FurnaceStack", "FurnaceHaze"]:
        var smoke = node.get_node_or_null(part)
        out.append(smoke != null and smoke.lit)
    return out


## The stack's flue is on the painted stack's top, open air above it, in both
## looks: dark by day; the lit look paints the stack's mouth glowing.
func _test_flue_is_the_stack() -> void:
    var img: Image = load(SHEET).get_image()
    for frame in 2:
        var p := Vector2i(ANCHOR * Vector2(FRAME) + ChimneySmoke.BLOOMERY_STACK) + Vector2i(FRAME.x * frame, 0)
        var c := img.get_pixelv(p)
        _check("frame %d: the flue pixel is on the stack (%s)" % [frame, c], c.a > 0.9, true)
        if frame == 0:
            _check("by day the flue pixel is dark (%s)" % c, c.r < 0.3 and c.g < 0.3 and c.b < 0.3, true)
        _check("frame %d: open air above the flue" % frame, img.get_pixelv(p + Vector2i(0, -10)).a, 0.0)
    _done()


## The stack's smoke climbs to its ceiling and levels off there, spreads out
## both ways, and its big puffs are drawn from few shapes. A chimney's smoke has
## no ceiling and keeps rising.
func _test_pall_levels_and_spreads() -> void:
    var stack = ChimneySmoke.new()
    stack.stack()
    stack.set_breeze(0.0)
    stack.set_burst(1.0)
    seed(1692)
    for i in int(ChimneySmoke.STACK_LIFE * 30.0):
        stack._process(1.0 / 30.0)
    var left := 0.0
    var right := 0.0
    var highest := 0.0
    for puff in stack._puffs:
        _check("every puff has a ceiling about the stack's",
            puff["ceiling"] >= ChimneySmoke.STACK_CEILING * 0.6 and puff["ceiling"] <= ChimneySmoke.STACK_CEILING * 1.3, true)
        left = minf(left, puff["x"])
        right = maxf(right, puff["x"])
        highest = maxf(highest, stack._height(puff))
    _check("never above the highest ceiling (%.0f)" % highest, highest <= ChimneySmoke.STACK_CEILING * 1.3, true)
    _check("up near its ceiling (%.0f)" % highest, highest > ChimneySmoke.STACK_CEILING * 0.9, true)
    # In a calm the wind still nudges east (WIND_CALM), so west is the test.
    _check("spreads west in a calm (%.0f px)" % left, left < -ChimneySmoke.STACK_SPLAY * 20.0, true)
    _check("and east (%.0f px)" % right, right > ChimneySmoke.STACK_SPLAY * 20.0, true)
    stack.free()
    var chimney = ChimneySmoke.new()
    var puff := {"age": LIFE_CHECK, "rise": ChimneySmoke.RISE}
    _check("a chimney's smoke keeps rising", chimney._height(puff) > chimney._height({"age": LIFE_CHECK / 2.0}), true)
    chimney.free()
    # Puffs swell a pixel at a time, the stack's too.
    stack = ChimneySmoke.new()
    stack.stack()
    stack.life = 1.0
    _check("the stack draws every radius (27)", stack._radius({"age": 1.0, "largest": 27}), 27)
    stack.free()
    _done()


const LIFE_CHECK := 6.0


## The haze is thick in a burst and thin between: fewer puffs, and fainter.
func _test_haze_follows_the_bursts() -> void:
    var counts := []
    var alpha := []
    for k in [0.0, 1.0]:
        var haze = ChimneySmoke.new()
        haze.haze()
        haze.set_breeze(0.0)
        haze.set_burst(k)
        seed(1692)
        for i in int(ChimneySmoke.HAZE_LIFE * 30.0):
            haze._process(1.0 / 30.0)
        counts.append(haze._puffs.size())
        alpha.append(haze._puffs[0]["soot"].a)
        haze.free()
    _check("fewer haze puffs between bursts (%d vs %d)" % counts, counts[0] * 3 < counts[1], true)
    _check("and fainter (%.3f vs %.3f)" % alpha, is_equal_approx(alpha[0], alpha[1] * ChimneySmoke.HAZE_TRICKLE_FADE), true)
    _check("in a burst, the haze as before (%.3f)" % alpha[1], is_equal_approx(alpha[1], ChimneySmoke.HAZE_CALM["soot"].a), true)
    _done()


## A villager with every pose the furnace work plays, to read off the sprite.
func _worker(world, id: String) -> Node2D:
    var v := _villager(world, id)
    var frames: SpriteFrames = v.get_node("CharacterSprite").sprite_frames
    var tex := ImageTexture.create_from_image(Image.create(4, 4, false, Image.FORMAT_RGBA8))
    for d in ["south", "north", "east", "west"]:
        for kind in ["idle", "walk", "smith", "tongs", "haul"]:     # haul: never played
            frames.add_animation(d + "_" + kind)
            frames.add_frame(d + "_" + kind, tex)
    return v


func _anim(v: Node2D) -> String:
    return str(v.get_node("CharacterSprite").animation)


func _test_furnace_work() -> void:
    _check("the tasks by weight: hammer", FurnaceWork.pick_task(0.0)["pose"], "smith")
    _check("the tongs", FurnaceWork.pick_task(0.95)["pose"], "tongs")
    _register(root.get_node("Catalog"))
    var world = _world()
    var bloomery := _place(world)
    var m := _worker(world, "malcolm")
    var lewis := _worker(world, "lewis")
    _go(world, "lewis", "workshop")
    _check("in another building: no furnace work", lewis.get_node_or_null("FurnaceWork"), null)
    _go(world, "malcolm", "bloomery")
    var work = m.get_node_or_null("FurnaceWork")
    _check("Malcolm goes in: he works the furnace", work != null and work.bloomery == bloomery, true)
    var stack = bloomery.get_node("FurnaceStack")
    var sprite: AnimatedSprite2D = m.get_node("CharacterSprite")
    var home := sprite.position

    # Two minutes with no burst: bouts of each task and rests, each task at its
    # own place, its tool on the anvil's face or in the coals, facing it.
    stack.set_burst(0.0)
    seed(7)
    var seen := {}
    var astray := []
    var facings := {}
    var bout_starts := 0
    var was := ""
    for i in 1200:
        work._process(0.1)
        var a := _anim(m)
        if a != was and not a.ends_with("_idle"):
            bout_starts += 1
        was = a
        seen[a.get_slice("_", 1)] = true
        if a.contains("_"):         # the test sprite's first animation is "default"
            facings[a.get_slice("_", 0)] = true
        for task in FurnaceWork.TASKS:
            var tool: Vector2 = m.position + sprite.position - home + (task["tool"] as Vector2)
            if a.ends_with("_" + str(task["pose"])) and not tool.is_equal_approx(bloomery.position + (task["at"] as Vector2)):
                astray.append([a, tool - bloomery.position])
    _check("hammers, works the tongs, and rests, and never the bellows (%s)" % str(seen.keys()),
        seen.has("smith") and seen.has("tongs") and seen.has("idle") and not seen.has("haul"), true)
    _check("in bouts (%d in two minutes)" % bout_starts, bout_starts >= 5 and bout_starts <= 20, true)
    _check("every blow and every reach lands on its work", astray, [])
    _check("always facing it: never the anvil behind him", facings.keys(), ["east"])
    _check("the anvil's place is on the painted anvil", _iron_at(FurnaceWork.TASKS[0]["at"]), true)
    _check("the tongs' place is in the painted coals", _coals_at(FurnaceWork.TASKS[1]["at"]), true)

    # A burst: he stands back upwind, facing the furnace, while it lasts.
    stack.set_burst(1.0)
    work._process(0.1)
    _check("a burst: he stands back", [work.state, sprite.position, _anim(m)],
        ["back", home + FurnaceWork.STAND_BACK, "north_idle"])
    for i in 100:
        work._process(0.1)
    _check("and stays back while it lasts", [work.state, sprite.position], ["back", home + FurnaceWork.STAND_BACK])
    stack.set_burst(0.05)
    work._process(0.1)
    var places := FurnaceWork.TASKS.map(func(t): return home + work.place(t))
    _check("it passes: he walks back to his work", [work.state, sprite.position in places], ["work", true])

    # Something else takes him over while he stands back: put back on his tile.
    stack.set_burst(1.0)
    work._process(0.1)
    m.set_meta("walking", true)
    work._process(0.1)
    _check("a walk takes him over: back on his tile", [work.state, sprite.position], ["rest", home])
    m.remove_meta("walking")
    work._process(0.1)
    _check("then a burst still stands him back", work.state, "back")

    # He leaves while standing back: no furnace work, his sprite on his tile.
    _go(world, "malcolm", "")
    _check("he walks out: the work stops", m.get_node_or_null("FurnaceWork"), null)
    _check("and his sprite is back on his tile", sprite.position, home)
    _free(world)
    _done()


## The fire blazes up while the tongs are in it and sinks back after; hammering
## leaves it banked. It lies over the haze and the shed's picture, also one made
## anew at dusk.
func _test_furnace_flare() -> void:
    var world = _world()
    var bloomery := _place(world)
    _worker(world, "malcolm")
    _go(world, "malcolm", "bloomery")
    var work = world.placed_npcs["malcolm"].get_node("FurnaceWork")
    bloomery.get_node("FurnaceStack").set_burst(0.0)
    work._start_bout(FurnaceWork.TASKS[0])
    work._process(0.1)
    _check("hammering: the fire stays banked", bloomery.get_node_or_null("FurnaceFlare"), null)
    work._start_bout(FurnaceWork.TASKS[1])
    work._process(0.1)
    var flare = bloomery.get_node_or_null("FurnaceFlare")
    _check("the tongs go in: a flare", flare != null, true)
    for i in 10:
        work._process(0.1)
        flare._process(0.1)
    _check("it blazes up, in sight", [flare.heat >= FurnaceWork.BLAZE, flare.visible], [true, true])
    _check("over the haze", flare.get_index() > bloomery.get_node("FurnaceHaze").get_index(), true)
    var picture := Sprite2D.new()
    bloomery.add_child(picture)
    flare._process(0.1)
    _check("the shed's picture made anew as the fire sinks: still over it",
        [flare.heat > 0.0, flare.get_index() > picture.get_index()], [true, true])
    work._start_bout(FurnaceWork.TASKS[0])
    for i in 20:
        work._process(0.1)
        flare._process(0.1)
    _check("the tongs are out: it sinks back to the coals", [flare.heat, flare.visible], [0.0, false])
    _free(world)
    _done()


## Each blow throws sparks off the anvil's face, once, on the frame it lands; the
## tongs throw none; and they are gone soon after.
func _test_forge_sparks() -> void:
    var world = _world()
    var bloomery := _place(world)
    var m := _worker(world, "malcolm")
    _go(world, "malcolm", "bloomery")
    var work = m.get_node("FurnaceWork")
    var thrown := func() -> Array: return m.get_children().filter(func(c): return c.get_script() == FurnaceWork.ForgeSparks)
    work._start_bout(FurnaceWork.TASKS[0])
    for frame in [0, 1]:
        work._work_shows(frame)
    _check("the hammer is up: no sparks", thrown.call().size(), 0)
    for i in 3:
        work._work_shows(FurnaceWork.STRIKE_FRAME)
    var sparks: Array = thrown.call()
    _check("the blow lands: one burst", sparks.size(), 1)
    _check("off the anvil's face", m.position + sparks[0].position, bloomery.position + (FurnaceWork.TASKS[0]["at"] as Vector2))
    work._work_shows(3)
    work._work_shows(FurnaceWork.STRIKE_FRAME)
    _check("the next blow: another", thrown.call().size(), 2)
    work._start_bout(FurnaceWork.TASKS[1])
    work._work_shows(FurnaceWork.STRIKE_FRAME)
    _check("the tongs: none", thrown.call().size(), 2)
    sparks[0]._process(FurnaceWork.ForgeSparks.LIFE.y)
    _check("and they go out", sparks[0].is_queued_for_deletion(), true)
    _free(world)
    _done()


## His work cut short: world.gd steps him to other work, he is drawn anew, or the
## Bloomery goes. None leaves him hammering, stuck on the way, or off his tile.
func _test_furnace_work_cut_short() -> void:
    var world = _world()
    var bloomery := _place(world)
    var m := _worker(world, "malcolm")
    _go(world, "malcolm", "bloomery")
    var work = m.get_node("FurnaceWork")
    var sprite: AnimatedSprite2D = m.get_node("CharacterSprite")
    var home := sprite.position
    bloomery.get_node("FurnaceStack").set_burst(0.0)

    # world.gd _step_work_sprite has him: its base, its tween.
    work._start_bout(FurnaceWork.TASKS[0])
    var theirs := create_tween()
    theirs.tween_interval(60.0)
    sprite.set_meta("work_tween", theirs)
    var at := sprite.position
    work._home_now()
    _check("stepped to other work: left to it", [sprite.get_meta("work_tween") == theirs, theirs.is_valid(), sprite.position, sprite.get_meta("work_base")],
        [true, true, at, home])
    theirs.kill()
    sprite.remove_meta("work_tween")
    sprite.remove_meta("work_base")
    sprite.position = home

    # Drawn anew on the way to the anvil: the walk's callback never comes.
    work._start_bout(FurnaceWork.TASKS[0])
    work.state = "to"
    var anew: AnimatedSprite2D = sprite.duplicate()
    anew.position = home
    anew.remove_meta("work_base")
    m.remove_child(sprite)
    sprite.free()
    anew.name = "CharacterSprite"
    m.add_child(anew)
    work._process(0.1)
    _check("drawn anew: he starts afresh, on his tile", [work.state, anew.position], ["rest", home])
    work._left = 0.0
    work._process(0.1)
    _check("and goes back to work", work.state, "work")

    # Drawn anew while he rests by the anvil: he does not stay idle for good.
    work.state = "rest"
    var again: AnimatedSprite2D = anew.duplicate()
    again.position = home
    again.remove_meta("work_base")
    m.remove_child(anew)
    anew.free()
    again.name = "CharacterSprite"
    m.add_child(again)
    work._process(0.1)
    work._left = 0.0
    work._process(0.1)
    _check("drawn anew at rest: he goes back to work too", work.state, "work")

    # The Bloomery goes.
    world.placed_objects.erase("bloomery")
    bloomery.free()
    work._process(0.1)
    _check("no Bloomery: he stops, on his tile", [work.state, again.position, _anim(m)], ["rest", home, "east_idle"])
    work._left = 0.0
    work._process(0.1)
    _check("and starts nothing", work.state, "rest")
    _free(world)
    _done()


## The painted sheet's pixel at a place (world px from the anchor), by day.
func _painted_at(at: Vector2) -> Color:
    return load(SHEET).get_image().get_pixelv(Vector2i((ANCHOR * Vector2(FRAME) + at).round()))


## Grey iron, the anvil's lit face.
func _iron_at(at: Vector2) -> bool:
    var c := _painted_at(at)
    return c.a > 0.9 and c.s < 0.2 and c.v > 0.3


## The glow in the furnace mouth.
func _coals_at(at: Vector2) -> bool:
    var c := _painted_at(at)
    return c.a > 0.9 and c.r > 0.5 and c.r > c.b * 2.0


func _test_pit_is_dug() -> void:
    var world = load("res://scripts/world.gd")
    _check("bog ore is dug with the hatchet's swing", world.HARVEST_ANIMATIONS.get("bog_ore", ""), "chop")
    _check("the pit throws peat and ore", WorkChips.palette("Bog Ore Pit"), WorkChips.ORE)
    _check("a hospital is no pit", WorkChips.palette("Hospital"), WorkChips.WOOD)
    _done()


## The furnace's bursts across a day: between trickle and full, smooth, at
## uneven gaps, a sixth of the time or so; the stack's puffs are few, small
## and faint in a trickle and come thick in a burst; a chimney ignores it.
func _test_furnace_bursts() -> void:
    var lo := 1.0
    var hi := 0.0
    var on := 0
    var n := 0
    var starts: Array = []
    var was := 0.0
    var smooth := true
    for i in 43200:         # a day, two seconds at a time
        var k := ChimneySmoke.furnace_burst(NOW + i * 2.0)
        lo = minf(lo, k)
        hi = maxf(hi, k)
        n += 1
        if k > 0.0:
            on += 1
            if was == 0.0:
                starts.append(i * 2.0)
        if absf(k - was) > 0.4:
            smooth = false
        was = k
    _check("never below a trickle", lo, 0.0)
    _check("full bursts (%.2f)" % hi, hi > 0.99, true)
    _check("bursting about a sixth of the day (%d of %d)" % [on, n],
        on > n * 0.1 and on < n * 0.25, true)
    _check("about a burst a cycle (%d)" % starts.size(),
        absi(starts.size() - int(86400.0 / ChimneySmoke.BURST_CYCLE)) <= 2, true)
    var shortest := INF
    var longest := 0.0
    for j in range(1, starts.size()):
        var gap: float = starts[j] - starts[j - 1]
        shortest = minf(shortest, gap)
        longest = maxf(longest, gap)
    _check("uneven gaps (%.0f to %.0f s)" % [shortest, longest], longest - shortest > ChimneySmoke.BURST_CYCLE * 0.5, true)
    _check("a burst never starts on the last's heels (%.0f s)" % shortest, shortest >= ChimneySmoke.BURST_LENGTH, true)
    _check("eases in and out", smooth, true)
    _check("the same time, the same burst",
        ChimneySmoke.furnace_burst(NOW + 1234.0), ChimneySmoke.furnace_burst(NOW + 1234.0))

    var counts := []
    for k in [0.0, 1.0]:
        var stack = ChimneySmoke.new()
        stack.stack()
        stack.set_breeze(0.0)
        stack.set_burst(k)
        seed(1692)
        for i in int(ChimneySmoke.STACK_LIFE * 30.0):
            stack._process(1.0 / 30.0)
        counts.append(stack._puffs.size())
        if k == 0.0:
            var faint := true
            for puff in stack._puffs:
                if puff["largest"] != float(ChimneySmoke.TRICKLE_LARGEST) or puff["soot"] != ChimneySmoke.TRICKLE_SOOT:
                    faint = false
            _check("a trickle's puffs are small and faint", faint, true)
        stack.free()
    _check("a trickle: a puff every second or two (%d in a minute)" % counts[0], counts[0] > 25 and counts[0] < 60, true)
    _check("a burst: the full pall (%d in a minute)" % counts[1], counts[1] > 180, true)
    var chimney = ChimneySmoke.new()
    chimney.set_burst(0.0)
    seed(1692)
    for i in int(ChimneySmoke.LIFE * 30.0):
        chimney._process(1.0 / 30.0)
    _check("a chimney ignores bursts (%d puffs)" % chimney._puffs.size(), chimney._puffs.size() > 10, true)
    chimney.free()
    _done()


func _test_smoke_follows_the_workers() -> void:
    _register(root.get_node("Catalog"))
    var world = _world()
    var bloomery := _place(world)
    _check("nobody inside: no smoke nodes", bloomery.get_node_or_null("FurnaceStack") == null and bloomery.get_node_or_null("FurnaceHaze") == null, true)
    _villager(world, "lewis")
    _villager(world, "malcolm")
    _villager(world, "hand")
    _go(world, "lewis", "workshop")
    _check("a villager in another building: no smoke", _smoking(bloomery), [false, false])
    _go(world, "malcolm", "bloomery")
    _check("Malcolm goes in: stack and haze", _smoking(bloomery), [true, true])
    var stack = bloomery.get_node("FurnaceStack")
    _check("the stack leaves the painted flue", stack.flue, ChimneySmoke.BLOOMERY_STACK)
    _check("the stack smokes a pall, not a chimney's thread",
        [stack.life, stack.every, stack.rise, stack.largest, stack.spread, stack.soot, stack.thin,
            stack.wobble, stack.vary, stack.ceiling, stack.splay],
        [ChimneySmoke.STACK_LIFE, ChimneySmoke.STACK_EVERY, ChimneySmoke.STACK_RISE, ChimneySmoke.STACK_LARGEST,
            ChimneySmoke.STACK_SPREAD, ChimneySmoke.STACK_SOOT, ChimneySmoke.STACK_THIN,
            ChimneySmoke.STACK_WOBBLE, ChimneySmoke.STACK_VARY, ChimneySmoke.STACK_CEILING, ChimneySmoke.STACK_SPLAY])
    _check("the stack smokes in bursts", stack.bursts, true)
    var haze = bloomery.get_node("FurnaceHaze")
    _check("the haze follows them", haze.bursts, true)
    _check("the haze keeps its own",
        [haze.life, haze.every, haze.smallest, haze.thin, haze.splay, haze.vary, haze.ceiling],
        [ChimneySmoke.HAZE_LIFE, ChimneySmoke.HAZE_EVERY, ChimneySmoke.HAZE_SMALLEST, ChimneySmoke.HAZE_THIN,
            ChimneySmoke.HAZE_SPLAY, ChimneySmoke.HAZE_VARY, 0.0])
    _go(world, "hand", "bloomery")
    _go(world, "malcolm", "")
    _check("Malcolm comes out, a hand still in: smokes", _smoking(bloomery), [true, true])
    _go(world, "hand", "")
    _check("the last worker walks out: the smoke stops", _smoking(bloomery), [false, false])
    _go(world, "hand", "bloomery")
    _go(world, "malcolm", "bloomery")
    # Removed from the map while inside: no inside change comes for them.
    world.remove_npc_by_id("hand")
    _check("one of two workers removed: still smokes", _smoking(bloomery), [true, true])
    world.remove_npc_by_id("malcolm")
    _check("the last worker removed: the smoke stops", _smoking(bloomery), [false, false])
    world.sync_furnace_smoke(null)
    world.sync_furnace_smoke(world.objects_node)
    _check("a null or other node is a no-op", true, true)
    _free(world)

    # The villager list loads Malcolm already inside a Bloomery placed before.
    world = _world()
    world._npc_sheets = {NPC_SHEET: ImageTexture.create_from_image(Image.create(128, 128, false, Image.FORMAT_RGBA8))}
    bloomery = _place(world)
    world._render_npc(_row("malcolm", "bloomery"))
    _check("Malcolm loaded inside: placed", world.placed_npcs.has("malcolm"), true)
    _check("Malcolm loaded inside: smokes", _smoking(bloomery), [true, true])
    # The haze is in the shed's layer, a villager's z: the y-sort draws it with
    # the shed, so the ironmaster before the shed at the mouth stands over it.
    # The stack's smoke is above everyone.
    var haze_node: Node2D = bloomery.get_node("FurnaceHaze")
    _check("the haze is in the shed's layer",
        [haze_node.z_index, haze_node.z_as_relative, bloomery.z_index],
        [0, true, world.placed_npcs["malcolm"].z_index])
    _check("the stack's smoke is over everyone", bloomery.get_node("FurnaceStack").z_index, 1)
    world._render_npc(_row("lewis", ""))
    _check("a villager loaded out of doors changes nothing", _smoking(bloomery), [true, true])
    _free(world)

    # The Bloomery placed after Malcolm, already inside, was loaded.
    world = _world()
    var m := _villager(world, "malcolm")
    m.set_meta("inside_structure_id", "bloomery")
    bloomery = _place(world)
    _check("placed with Malcolm inside: smokes", _smoking(bloomery), [true, true])
    _free(world)
    _done()


func _test_village_breeze() -> void:
    var lo := 1.0
    var hi := 0.0
    var calm := 0
    var breezy := 0
    var n := 0
    for i in 1440:          # a day, a minute at a time
        var b := ChimneySmoke.village_breeze(1000.0, NOW + i * 60.0)
        lo = minf(lo, b)
        hi = maxf(hi, b)
        n += 1
        if b < 0.1:
            calm += 1
        elif b > 0.9:
            breezy += 1
    _check("never below calm", lo >= 0.0, true)
    _check("never above breezy", hi <= 1.0, true)
    _check("calms in a day (%d of %d minutes)" % [calm, n], calm > n / 10, true)
    _check("blows in a day (%d of %d minutes)" % [breezy, n], breezy > n / 20, true)
    _check("the same place and time, the same breeze",
        ChimneySmoke.village_breeze(500.0, NOW + 77.0), ChimneySmoke.village_breeze(500.0, NOW + 77.0))
    # A gust felt at x reaches x + d d / BREEZE_SPEED seconds later.
    var drift_ok := true
    for i in 200:
        var t := NOW + i * 7.0
        var here := ChimneySmoke.village_breeze(400.0, t)
        var east := ChimneySmoke.village_breeze(400.0 + 2000.0, t + 2000.0 / ChimneySmoke.BREEZE_SPEED)
        if absf(here - east) > 1e-6:
            drift_ok = false
    _check("the breeze rolls west to east", drift_ok, true)
    # It changes smoothly: no jump bigger than a turn allows in a second.
    var smooth := true
    for i in 3600:
        var a := ChimneySmoke.village_breeze(0.0, NOW + i)
        var b := ChimneySmoke.village_breeze(0.0, NOW + i + 1.0)
        if absf(a - b) > 0.15:
            smooth = false
    _check("no sudden jumps", smooth, true)
    _done()


## Where a puff's picture has smoke, on a grid of 64 x 64 across it.
func _smoke_grid(img: Image, turn := 0.0) -> PackedByteArray:
    var out := PackedByteArray()
    var middle := Vector2(img.get_size()) / 2.0
    for y in 64:
        for x in 64:
            var at := (Vector2(x + 0.5, y + 0.5) / 64.0 * 2.0 - Vector2.ONE).rotated(turn) * middle + middle
            var px := Vector2i(at.floor())
            var on := Rect2i(Vector2i.ZERO, img.get_size()).has_point(px) and img.get_pixelv(px).a > 0.35
            out.append(1 if on else 0)
    return out


## How alike two grids are: the smoke they share over the smoke in either.
func _alike(a: PackedByteArray, b: PackedByteArray) -> float:
    var both := 0
    var either := 0
    for i in a.size():
        both += a[i] & b[i]
        either += a[i] | b[i]
    return float(both) / maxf(1.0, either)


func _test_puffs_are_uneven() -> void:
    var sheet: Image = ChimneySmoke.PUFFS.get_image()
    var largest: int = ChimneySmoke.PUFF_RADII[0]
    var puffs := []
    var grids := []
    for i in ChimneySmoke.PUFF_SHAPES:
        puffs.append(sheet.get_region(Rect2i(ChimneySmoke.puff_cell(largest, i))))
        grids.append(_smoke_grid(puffs[i]))
        # A figure of n points looks the same turned an n-th of the way round.
        for n in range(2, 9):
            var alike := _alike(grids[i], _smoke_grid(puffs[i], TAU / n))
            _check("puff %d — not a figure of %d points (%.2f)" % [i, n, alike], alike < 0.8, true)
    for a in puffs.size():
        for b in range(a + 1, puffs.size()):
            var most := 0.0
            for turn in 24:
                most = maxf(most, _alike(grids[a], _smoke_grid(puffs[b], TAU * turn / 24.0)))
            _check("puffs %d and %d — not the same one turned (%.2f)" % [a, b, most], most < 0.85, true)
    _done()


func _test_puff_sizes() -> void:
    var sheet: Image = ChimneySmoke.PUFFS.get_image()
    var whole := Rect2i(Vector2i.ZERO, sheet.get_size())
    for r: int in ChimneySmoke.PUFF_RADII:
        for i in ChimneySmoke.PUFF_SHAPES:
            var cell := Rect2i(ChimneySmoke.puff_cell(r, i))
            _check("puff %d at %d px — a cell of its own size" % [i, r], cell.size, Vector2i.ONE * ChimneySmoke.PUFF_SPAN * r)
            _check("puff %d at %d px — on the sheet" % [i, r], whole.encloses(cell), true)
            var smoke := 0.0
            for y in range(cell.position.y, cell.end.y):
                for x in range(cell.position.x, cell.end.x):
                    smoke += sheet.get_pixel(x, y).a
            # About a disc's; a long puff less, as its cell stops it.
            var share: float = smoke / (PI * r * r)
            _check("puff %d at %d px — as much smoke as its radius says (%.2f)" % [i, r, share], share > 0.4 and share < 1.2, true)
            # What the client leaves undrawn is clear.
            if r >= ChimneySmoke.PUFF_TRIM_FROM:
                var drawn: Rect2 = ChimneySmoke._trimmed(cell, i)
                var lost := 0
                for y in range(cell.position.y, cell.end.y):
                    for x in range(cell.position.x, cell.end.x):
                        if sheet.get_pixel(x, y).a > 0.0 and not drawn.encloses(Rect2(x, y, 1, 1)):
                            lost += 1
                _check("puff %d at %d px — drawn whole" % [i, r], lost, 0)
            # Nothing of it lies in the gap to the next one.
            var spill := 0.0
            for y in range(cell.position.y, cell.end.y):
                for g in ChimneySmoke.PUFF_GAP:
                    spill += sheet.get_pixel(cell.end.x + g, y).a if cell.end.x + g < sheet.get_width() else 0.0
            _check("puff %d at %d px — a clear gap after it" % [i, r], spill, 0.0)
    # A size between two rows shrinks the larger; past the largest, it is stretched.
    for want in [[1, 1], [5, 6], [13, 16], [17, 24], [49, 64], [64, 64], [200, 64]]:
        _check("a puff of %d px — from the row of %d" % want, ChimneySmoke.puff_cell(want[0], 0).size.x, float(ChimneySmoke.PUFF_SPAN * want[1]))
    _done()
