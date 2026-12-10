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
##   - the village's breeze stays between calm and breezy, is the same for the
##     same place and time, rolls west to east at BREEZE_SPEED, and has both
##     calms and blows across a day.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/bloomery_smoke_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_flue_is_the_stack",
    "_test_pall_levels_and_spreads",
    "_test_furnace_bursts",
    "_test_smoke_follows_the_workers",
    "_test_village_breeze",
]

const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")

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
    _check("big puffs come in steps of 4 px", ChimneySmoke.radius_step(101), 100)
    _check("small puffs keep every size", ChimneySmoke.radius_step(17), 17)
    # A chimney's puff at radius 27 draws at 27, as before; the stack's steps.
    var grown := {"age": 1.0, "largest": 27}
    chimney = ChimneySmoke.new()
    chimney.life = 1.0
    _check("a chimney draws every radius (27)", chimney._radius(grown), 27)
    chimney.free()
    stack = ChimneySmoke.new()
    stack.stack()
    stack.life = 1.0
    _check("the stack's puffs step (27 -> 24)", stack._radius(grown), 24)
    stack.free()
    var haze = ChimneySmoke.new()
    haze.haze()
    _check("the haze's puffs step too", haze.stepped, true)
    haze.free()
    _done()


const LIFE_CHECK := 6.0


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
    _check("the haze does not", haze.bursts, false)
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
