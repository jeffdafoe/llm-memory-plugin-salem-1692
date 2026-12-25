extends SceneTree

## Headless regression harness for LLM-1350: the lights come up with the dusk and
## go down with the dawn (light_ramps.gd, and world.gd's evening clock).
##
## What this file exists to catch:
##
##  1. Nothing snaps: at the moment of dusk, and of dawn, no light has moved.
##  2. The order: inns from 7:15 and full at 7:45 PM; the other workplaces as the
##     stalls, 7:30 to 8:00; every house in its own time, the last full by 8:30.
##  3. A house's times are drawn from its id and the village date: the same on
##     every client and after a reload, others the next day.
##  4. The picture, the light and the open door go up and down together.
##  5. A load in the middle of dusk or dawn lands at the right point at once.
##  6. A dark workplace stays dark (LLM-1349), at dawn too.
##  7. A light that changes in the night fades, and a redraw does not restart it.
##  8. A forced phase takes the sky's pace, the late houses included.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/light_ramps_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_the_evening_in_order",
    "_test_houses_draw_their_own_times",
    "_test_the_morning",
    "_test_picture_light_and_door_agree",
    "_test_a_load_lands_where_the_sky_is",
    "_test_a_workplace_at_dawn_follows_who_is_in",
    "_test_a_change_in_the_night_fades",
    "_test_wear_in_the_middle_of_a_ramp",
    "_test_a_lamp_is_the_lamplighters",
    "_test_a_forced_night_lights_the_late_houses",
    "_test_a_forced_sky_does_not_outrun_the_houses",
    "_test_turning_the_sky_round_does_not_snap",
    "_test_another_state_keeps_its_own_picture_and_light",
    "_test_snow_and_the_lit_look_share_the_picture",
]

const NOW := 1796500000.0
const DATE := "1692-12-16"
const LIGHT := {"color": "#FFB872", "radius": 150, "energy": 1.0, "offset_x": 0, "offset_y": 0,
    "pair_offset_x": 0, "flicker_amplitude": 0.0, "flicker_period_ms": 0}
const INN := "cc041321-f924-4204-ad41-0e6688cafb0e"
const WORKSHOP := "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"
const HOUSE := "247ac978-d75a-44c9-8287-4aa6c0840d8d"
const LAMP_POST := "734bb07d-001f-4cd7-8514-9d72113cd8b7"
const SHEETS := {INN: ["res://assets/structures/inn.png", Vector2i(376, 336)],
    WORKSHOP: ["res://assets/structures/workshop.png", Vector2i(304, 256)],
    HOUSE: ["res://assets/structures/house_west_small.png", Vector2i(256, 256)],
    LAMP_POST: ["res://assets/trees/lamp-post.png", Vector2i(96, 160)]}

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _world: Node2D = null


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _register()
    for t in TESTS:
        _current = t
        _world = _new_world()
        await call(t)
        for node in _world.placed_npcs.values():
            node.free()
        _world.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[light_ramps_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[light_ramps_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _near(label: String, got: float, want: float, off := 0.001) -> void:
    _checks += 1
    if absf(got - want) <= off:
        return
    _failures += 1
    printerr("[FAIL] %s: got %f, want %f" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _register() -> void:
    var catalog: Node = root.get_node("Catalog")
    for asset_id in SHEETS:
        var sheet: String = SHEETS[asset_id][0]
        var size: Vector2i = SHEETS[asset_id][1]
        var lamp: bool = asset_id == LAMP_POST
        var by := ["lamplighter-target"] if lamp else []
        catalog.sheet_cache[sheet] = load(sheet)
        catalog.assets[asset_id] = {"anchor_x": 0.5, "anchor_y": 0.8, "render_scale": 1.0,
            "category": "prop" if lamp else "structure", "states": [
                {"state": "unlit" if lamp else "default", "sheet": sheet, "src_x": 0, "src_y": 0,
                    "src_w": size.x, "src_h": size.y, "tags": ["day-active"] + by},
                {"state": "lit", "sheet": sheet, "src_x": size.x, "src_y": 0,
                    "src_w": size.x, "src_h": size.y, "tags": ["night-active"] + by, "light": LIGHT}]}


## A world by day, with its sky (a CanvasModulate), in the tree for its tweens.
func _new_world() -> Node2D:
    var world: Node2D = load("res://scripts/world.gd").new()
    var objects := Node2D.new()
    objects.name = "Objects"
    world.add_child(objects)
    root.add_child(world)
    world.set_process(false)        # the tests tick it
    world.canvas_modulate = CanvasModulate.new()
    world.add_child(world.canvas_modulate)
    world._engine_clock_unix = NOW
    world._engine_clock_read_ms = Time.get_ticks_msec()
    world.village_date = DATE
    return world


func _place(id: String, asset_id: String, state: String, tags := []) -> Node2D:
    _world._place_object({"id": id, "asset_id": asset_id, "x": 112.0, "y": 176.0, "current_state": state, "tags": tags})
    return _world.placed_objects[id]


func _keeper(sid: String, dormant := "") -> Node2D:
    var keeper := Node2D.new()
    keeper.set_meta("inside", true)
    keeper.set_meta("inside_structure_id", sid)
    keeper.set_meta("work_structure_id", sid)
    keeper.set_meta("dormant", dormant)
    _world.placed_npcs["keeper-" + sid] = keeper
    return keeper


## The sky `minutes` after dusk (or dawn), everything where it should be by then.
func _at(phase: String, minutes: float) -> void:
    _world.current_phase = phase
    _world._apply_sky(minutes / 60.0 if phase == "night" else 1.0 - minutes / 60.0)
    _world.light_ramps.tick(1000.0)


func _level(node: Node2D) -> float:
    return _world.light_ramps.level(node)


func _test_the_evening_in_order() -> void:
    var inn := _place("inn", INN, "lit", ["business", "lodging"])
    var shop := _place("shop", WORKSHOP, "lit", ["business"])
    var hall := _place("hall", WORKSHOP, "lit", ["meeting-house"])
    var house := _place("house", HOUSE, "lit")
    _at("night", 0.0)
    for node in [inn, shop, hall, house]:
        _near("7:00 PM: nothing has lit up", _level(node), 0.0)
    _at("night", 15.0)
    _near("7:15: the Inn is about to", _level(inn), 0.0)
    _at("night", 30.0)
    _near("7:30: the Inn is half way", _level(inn), 0.5)
    _near("7:30: the Workshop is dark", _level(shop), 0.0)
    _near("7:30: every house is dark", _level(house), 0.0)
    _at("night", 45.0)
    _near("7:45: the Inn is full", _level(inn), 1.0)
    _near("7:45: the Workshop is half way, as the stalls", _level(shop),
        load("res://scripts/night_shade.gd").night_factor(_world._phase_pos))
    _near("7:45: the Meeting House with it", _level(hall), 0.5)
    _at("night", 60.0)
    _near("8:00: the Workshop is full", _level(shop), 1.0)
    _at("night", 90.0)
    _near("8:30: every house is full", _level(house), 1.0)
    _done()


func _test_houses_draw_their_own_times() -> void:
    var ramps: GDScript = load("res://scripts/light_ramps.gd")
    var starts := {}
    for i in 200:
        var dusk: Vector2 = ramps.house_times("house-%d" % i, DATE, "dusk")
        var dawn: Vector2 = ramps.house_times("house-%d" % i, DATE, "dawn")
        if dusk.x < 30.0 or dusk.x > 70.0 or dusk.y - dusk.x < 5.0 or dusk.y - dusk.x > 20.0:
            _check("house %d: a sensible dusk" % i, dusk, "start 30..70, takes 5..20")
        if dawn.x < 0.0 or dawn.y > 40.0 or dawn.y - dawn.x < 5.0:
            _check("house %d: a sensible dawn" % i, dawn, "0..40, takes 5..15")
        starts[int(dusk.x / 10.0)] = true
    _check("the starts fill 7:30 to 8:10", starts.size() >= 4, true)
    # Fixed values: another client, or this one tomorrow, must draw the same.
    var one: Vector2 = ramps.house_times("019d9dd2-846d-7648-90ed-0744921c130f", DATE, "dusk")
    _check("the same house and day: the same times", ramps.house_times("019d9dd2-846d-7648-90ed-0744921c130f", DATE, "dusk"), one)
    _check("the next day: other times", ramps.house_times("019d9dd2-846d-7648-90ed-0744921c130f", "1692-12-17", "dusk") == one, false)
    _check("the next house: other times", ramps.house_times("019d9dd1-b776-7869-a6ff-d319f72d2278", DATE, "dusk") == one, false)
    # And the world uses them.
    var house := _place("house", HOUSE, "lit")
    var times: Vector2 = ramps.house_times("house", DATE, "dusk")
    _at("night", times.x)
    _near("its start: still dark", _level(house), 0.0)
    _at("night", (times.x + times.y) / 2.0)
    _near("half way through its ramp: half lit", _level(house), 0.5)
    _world.village_date = "1692-12-17"
    _world.light_ramps.tick(1000.0)
    _check("the next evening, the same minute: not the same", absf(_level(house) - 0.5) > 0.01, true)
    _done()


## The engine puts every building in its day state at 7:00 AM sharp.
func _test_the_morning() -> void:
    var inn := _place("inn", INN, "default", ["business", "lodging"])
    var shop := _place("shop", WORKSHOP, "default", ["business"])
    var house := _place("house", HOUSE, "default")
    _keeper("inn")
    _keeper("shop")
    _at("day", 0.0)
    for node in [inn, shop, house]:
        _near("7:00 AM: still full", _level(node), 1.0)
    _at("day", 15.0)
    _near("7:15: the Workshop half way down", _level(shop), 0.5)
    _at("day", 25.0)
    _near("7:25: the Inn half way down", _level(inn), 0.5)
    var dawn: Vector2 = load("res://scripts/light_ramps.gd").house_times("house", DATE, "dawn")
    _at("day", (dawn.x + dawn.y) / 2.0)
    _near("the house goes down in its own time", _level(house), 0.5)
    _at("day", 40.0)
    for node in [inn, shop, house]:
        _near("7:40: all dark", _level(node), 0.0)
    _at("day", 60.0)
    _near("by day: dark", _level(house), 0.0)
    _done()


func _picture(node: Node2D) -> Sprite2D:
    for child in node.get_children():
        if child is Sprite2D and not child.is_queued_for_deletion():
            return child
    return null


func _light(node: Node2D) -> PointLight2D:
    for child in node.get_children():
        if child is PointLight2D and not child.is_queued_for_deletion():
            return child
    return null


func _test_picture_light_and_door_agree() -> void:
    var inn := _place("inn", INN, "lit", ["business", "lodging"])
    _world.building_doors._swing["inn"] = 1.0
    for step in [[0.0, 0.0], [30.0, 0.5], [45.0, 1.0]]:
        _at("night", step[0])
        _world.building_doors.draw(inn)
        var picture := _picture(inn)
        var glow := _light(inn)
        var leaf: Sprite2D = inn.get_node("FrontDoor").get_child(0)
        var spill: PointLight2D = inn.get_node("FrontDoor").get_child(1)
        var at := "%d minutes in" % step[0]
        _check("%s: the picture is cut from the dark look" % at, (picture.texture as AtlasTexture).region.position, Vector2.ZERO)
        _near("%s: the window light" % at, glow.energy / 1.5, step[1])
        _near("%s: the open door's light" % at, spill.energy / 1.5, step[1])
        _check("%s: the lights are off when dark" % at, [glow.enabled, spill.enabled], [step[1] > 0.0, step[1] > 0.0])
        if step[1] == 0.0:
            _check("%s: no shader on a dark building" % at, picture.material == null and leaf.material == null, true)
            continue
        _near("%s: the picture's lit look" % at, picture.get_instance_shader_parameter("lit_level"), step[1])
        _near("%s: the door's lit look" % at, leaf.get_instance_shader_parameter("lit_level"), step[1])
        _check("%s: the lit look is the next frame over" % at,
            picture.get_instance_shader_parameter("lit_shift") * picture.texture.atlas.get_size(), Vector2(SHEETS[INN][1].x, 0))
    _done()


func _iso(unix: float) -> String:
    return Time.get_datetime_string_from_unix_time(int(unix)) + "Z"


func _test_a_load_lands_where_the_sky_is() -> void:
    # The village may come before the world read says it is dusk.
    var inn := _place("inn", INN, "lit", ["business", "lodging"])
    var late := _place("late", HOUSE, "lit")
    _world.sync_phase_from_world("night", _iso(NOW - 1800.0), _iso(NOW))
    _world.light_ramps.tick(0.0)
    _near("a load at 7:30 PM: the Inn half way, at once", _level(inn), 0.5)
    var times: Vector2 = load("res://scripts/light_ramps.gd").house_times("late", DATE, "dusk")
    var mid := (times.x + times.y) / 2.0
    _world.sync_phase_from_world("night", _iso(NOW - mid * 60.0), _iso(NOW))
    _world.light_ramps.tick(0.0)
    _near("a load in the middle of a house's ramp", _level(late), 0.5, 0.01)
    _near("the evening runs on past full night", _world.evening_minutes(), mid, 0.05)
    _world.sync_phase_from_world("night", _iso(NOW - 4800.0), _iso(NOW))
    _near("8:20 PM: the sky is at full night", _world._phase_pos, 1.0)
    _near("8:20 PM: the evening is not over", _world.evening_minutes(), 80.0)
    _world.sync_phase_from_world("night", _iso(NOW - 20000.0), _iso(NOW))
    _world.light_ramps.tick(0.0)
    _near("a load in the night: full", _level(late), 1.0)
    late.set_meta("current_state", "default")
    var dawn: Vector2 = load("res://scripts/light_ramps.gd").house_times("late", DATE, "dawn")
    _world.sync_phase_from_world("day", _iso(NOW - (dawn.x + dawn.y) * 30.0), _iso(NOW))
    _world.light_ramps.tick(0.0)
    _near("a load in the dawn: the house half way down", _level(late), 0.5, 0.01)
    _done()


func _test_a_workplace_at_dawn_follows_who_is_in() -> void:
    var shop := _place("shop", WORKSHOP, "default", ["business"])
    _at("night", 400.0)
    _near("at night the engine's state rules: dark", _level(shop), 0.0)
    _at("day", 10.0)
    _near("dawn, nobody in: dark", _level(shop), 0.0)
    var keeper := _keeper("shop", "sleeping")
    _at("day", 10.0)
    _near("dawn, the keeper asleep in it: dark", _level(shop), 0.0)
    keeper.set_meta("dormant", "resting")
    _at("day", 10.0)
    _near("dawn, the keeper only resting: on its way down", _level(shop), 2.0 / 3.0)
    keeper.set_meta("work_structure_id", "elsewhere")
    _at("day", 10.0)
    _near("dawn, a guest in it: the same", _level(shop), 2.0 / 3.0)
    keeper.set_meta("actor_kind", "pc")
    _at("day", 10.0)
    _near("dawn, a player who may have logged off: dark", _level(shop), 0.0)
    _world.pc_actor_id = "keeper-shop"
    _at("day", 10.0)
    _near("dawn, this client's own player: lit", _level(shop), 2.0 / 3.0)
    keeper.set_meta("inside", false)
    _at("day", 10.0)
    _near("dawn, they go out: dark", _level(shop), 0.0)
    _done()


func _test_a_change_in_the_night_fades() -> void:
    var events = load("res://scripts/event_client.gd").new()
    events.world = _world
    var shop := _place("shop", WORKSHOP, "default", ["business"])
    _at("night", 200.0)
    var seconds: float = _world.light_ramps.CHANGE_SECONDS
    events._on_object_state_changed({"id": "shop", "state": "lit"})
    _near("he comes in: not lit at once", _level(shop), 0.0)
    _world.light_ramps.tick(seconds / 2.0)
    _near("half way", _level(shop), 0.5)
    await process_frame
    _near("the new picture too", _picture(shop).get_instance_shader_parameter("lit_level"), 0.5)
    events._on_object_state_changed({"id": "shop", "state": "default"})
    _near("he turns round: it goes down from there", _level(shop), 0.5)
    _world.light_ramps.tick(seconds / 4.0)
    _near("a quarter of the fade later", _level(shop), 0.25)
    _world.light_ramps.tick(seconds)
    _check("out", [_level(shop), _light(shop).enabled], [0.0, false])
    events.free()
    _done()


## A business wears down in the middle of its ramp: it is drawn anew, as lit as it was.
func _test_wear_in_the_middle_of_a_ramp() -> void:
    var events = load("res://scripts/event_client.gd").new()
    events.world = _world
    var inn := _place("inn", INN, "lit", ["business", "lodging"])
    _at("night", 30.0)
    events._on_object_condition_changed({"id": "inn", "condition": "worn"})
    _near("as lit as before", _level(inn), 0.5)
    _near("its new light too", _light(inn).energy / 1.5, 0.5)
    _near("and its new picture", _picture(inn).get_instance_shader_parameter("lit_level"), 0.5)
    events.free()
    _done()


func _test_a_lamp_is_the_lamplighters() -> void:
    var lamp := _place("lamp", LAMP_POST, "unlit")
    _at("night", 5.0)
    _near("7:05, not yet reached: dark", _level(lamp), 0.0)
    lamp.set_meta("current_state", "lit")
    _world.light_ramps.tick(_world.light_ramps.CHANGE_SECONDS / 2.0)
    _near("he lights it: it fades up at once, whatever the sky", _level(lamp), 0.5)
    _at("day", 30.0)
    _near("dawn, not yet put out: lit", _level(lamp), 1.0)
    _done()


## 8 seconds run the sky, and half as long again the late houses.
func _test_a_forced_night_lights_the_late_houses() -> void:
    _world.set_phase("night", true, true)
    _world._phase_tween.custom_step(6.0)
    _near("six seconds in: 7:45 PM", _world.evening_minutes(), 45.0, 0.01)
    _near("the sky with it", _world._phase_pos, 0.75)
    _world._phase_tween.custom_step(5.0)
    _near("eleven seconds in: past full night", _world.evening_minutes(), 82.5, 0.01)
    _near("the sky stays at night", _world._phase_pos, 1.0)
    _world._phase_tween.custom_step(2.0)
    _near("twelve seconds: the evening is over", _world.evening_minutes(), 90.0)
    _world.set_phase("day", true, true)
    _world._phase_tween.custom_step(4.0)
    _near("a forced day starts from full night", _world._phase_pos, 0.5, 0.001)
    _near("dawn's minutes", _world.dawn_minutes(), 30.0, 0.05)
    _done()


## A forced sky at 30 frames a second, six of them to a quick house's whole ramp:
## every house is where its times say, all the way, up and down.
func _test_a_forced_sky_does_not_outrun_the_houses() -> void:
    var ramps: GDScript = load("res://scripts/light_ramps.gd")
    var houses := {}
    for i in 30:
        houses["h%d" % i] = _place("h%d" % i, HOUSE, "lit")
    _world.light_ramps.tick(0.0)
    for phase in ["night", "day"]:
        _world.set_phase(phase, true, true)
        _world.light_ramps.tick(1.0 / 30.0)
        var worst := 0.0
        for _i in 12 * 30:
            if _world._phase_tween.is_valid():
                _world._phase_tween.custom_step(1.0 / 30.0)
            _world.light_ramps.tick(1.0 / 30.0)
            for id in houses:
                var want: float = ramps.ramp(_world.evening_minutes(), ramps.house_times(id, DATE, "dusk")) if phase == "night" \
                    else 1.0 - ramps.ramp(_world.dawn_minutes(), ramps.house_times(id, DATE, "dawn"))
                worst = maxf(worst, absf(_level(houses[id]) - want))
        _near("forced %s: no house off its times" % phase, worst, 0.0)
        for id in houses:
            _near("forced %s: %s there at the end" % [phase, id], _level(houses[id]), 1.0 if phase == "night" else 0.0)
    _done()


## A forced day before the late houses have lit: nothing jumps on.
func _test_turning_the_sky_round_does_not_snap() -> void:
    var house := _place("house", HOUSE, "lit")
    _world.set_phase("night", true, true)
    _world._phase_tween.custom_step(4.0)
    _world.light_ramps.tick(0.0)
    _near("half way to night: dark", _level(house), 0.0)
    _world.set_phase("day", true, true)
    var last := _level(house)
    var most := 0.0
    for _i in 120:
        if _world._phase_tween.is_valid():
            _world._phase_tween.custom_step(1.0 / 30.0)
        _world.light_ramps.tick(1.0 / 30.0)
        most = maxf(most, absf(_level(house) - last))
        last = _level(house)
    _check("no jump in any frame (%.3f)" % most, most < 0.1, true)
    _near("dark at the end", last, 0.0)
    _done()


## A third state on the same sheet is neither dark nor lit: its own art, its own light.
func _test_another_state_keeps_its_own_picture_and_light() -> void:
    var catalog: Node = root.get_node("Catalog")
    var states: Array = catalog.assets[WORKSHOP]["states"]
    states.append({"state": "burnt", "sheet": SHEETS[WORKSHOP][0], "src_x": 10, "src_y": 0, "src_w": 304, "src_h": 256, "tags": []})
    states.append({"state": "burning", "sheet": SHEETS[WORKSHOP][0], "src_x": 20, "src_y": 0, "src_w": 304, "src_h": 256, "tags": [], "light": LIGHT})
    var events = load("res://scripts/event_client.gd").new()
    events.world = _world
    var shop := _place("shop", WORKSHOP, "lit", ["business"])
    _at("night", 90.0)
    events._on_object_state_changed({"id": "shop", "state": "burnt"})
    _world.light_ramps.tick(0.1)
    _near("burnt: its own picture", (_picture(shop).texture as AtlasTexture).region.position.x, 10.0)
    _check("burnt: no light, no lit look", [_light(shop), _level(shop)], [null, 0.0])
    events._on_object_state_changed({"id": "shop", "state": "burning"})
    _at("day", 60.0)
    _near("burning by day: its own picture", (_picture(shop).texture as AtlasTexture).region.position.x, 20.0)
    _near("burning by day: its own light, full", _light(shop).energy / 1.5, 1.0)
    states.resize(2)
    events.free()
    _done()


func _test_snow_and_the_lit_look_share_the_picture() -> void:
    var house := _place("house", HOUSE, "lit")
    _at("night", 90.0)
    var picture := _picture(house)
    _check("lit, no snow: the shader at no depth", picture.material, _world.light_ramps.material)
    _world.set_snow_tier("deep")
    _check("snow falls: the snow's material", picture.material, _world._current_snow_material())
    _near("still lit", picture.get_instance_shader_parameter("lit_level"), 1.0)
    _world.set_snow_tier("none")
    _check("the snow melts at night: still the lit look", picture.material, _world.light_ramps.material)
    _world.set_snow_tier("deep")
    _at("day", 60.0)
    _check("by day in snow: the snow's material", picture.material, _world._current_snow_material())
    _near("dark under it", picture.get_instance_shader_parameter("lit_level"), 0.0)
    _world.set_snow_tier("none")
    _check("by day, no snow: no shader", picture.material, null)
    _done()
