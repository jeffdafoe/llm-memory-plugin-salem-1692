extends SceneTree

## Headless regression harness for the lights of placed objects (world.gd
## attach_state_light).
##
## What this file exists to catch:
##
##  1. A light with a pair_offset_x (the double lamp post, LLM-1210) draws two
##     equal lights, one each side of its offset; any other light draws one.
##  2. Lighting a lamp again leaves no light of its old state behind.
##  3. A lit building gets the one light painted for it (LLM-1343,
##     window_light.gd), in its row's colour, not round ones, and its roof is
##     not in it; its open door's light is there only while it is lit.
##  4. The Bloomery's light is its furnace's (LLM-1479): it falls on the yard
##     before the mouth and not behind the shed, and it is no round disc;
##     its smoke is lit apart, by a light without the shed's shape in it.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/state_light_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_one_light",
    "_test_a_pair_of_lights",
    "_test_changing_state_replaces_the_pair",
    "_test_a_building_gets_its_own_light",
    "_test_every_building_light",
    "_test_the_bloomery_lights_its_yard",
    "_test_an_open_door_throws_light_only_when_lit",
]

const MEETING_HOUSE := "res://assets/structures/meeting_house.png"
## Each building's anchor in its frame, px (its painter's ANCHOR_PX).
const ANCHORS := {"meeting_house": Vector2i(197, 407), "tavern": Vector2i(220, 329), "inn": Vector2i(170, 272),
    "workshop": Vector2i(142, 180), "mill": Vector2i(158, 239), "ironmaster_cottage": Vector2i(106, 124),
    "house_west_small": Vector2i(144, 181), "house_south_small": Vector2i(144, 181),
    "house_west_medium": Vector2i(107, 189), "house_north_small": Vector2i(91, 172),
    "bloomery": Vector2i(102, 144), "cider-mill": Vector2i(149, 228), "sawmill": Vector2i(176, 200)}

var _world: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""

func _initialize() -> void:
    # The scripts use the Catalog autoload, in the tree from the first frame.
    process_frame.connect(_run, CONNECT_ONE_SHOT)

func _run() -> void:
    _world = load("res://scripts/world.gd").new()
    for t in TESTS:
        _current = t
        call(t)
    _world.free()
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t))
    print("\n[state_light_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[state_light_test] ALL PASS")
    quit(1 if _failures > 0 else 0)

func _done() -> void:
    _completed[_current] = true

func _check(label: String, ok: bool) -> void:
    _checks += 1
    if not ok:
        _failures += 1
        print("  FAIL: ", label)

func _lamp(pair: int) -> Dictionary:
    return {"state": "lit", "light": {"color": "#FFAA55", "radius": 96, "energy": 1.0,
        "offset_x": 5, "offset_y": -7, "pair_offset_x": pair,
        "flicker_amplitude": 0.05, "flicker_period_ms": 400}}

func _lights(container: Node2D) -> Array:
    return container.get_children().filter(func(n): return n is PointLight2D and not n.is_queued_for_deletion())

func _test_one_light() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(0))
    var lights := _lights(post)
    _check("one light, at its offset", lights.size() == 1 and lights[0].offset == Vector2(5, -7))
    var lamp := _lamp(0)
    lamp["light"].erase("pair_offset_x")
    _world.attach_state_light(post, lamp)
    _check("one light when the engine sends no pair_offset_x", _lights(post).size() == 1)
    post.free()
    _done()

func _test_a_pair_of_lights() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(32))
    var lights := _lights(post)
    _check("two lights", lights.size() == 2)
    if lights.size() == 2:
        _check("one each side of the offset",
            lights[0].offset == Vector2(-27, -7) and lights[1].offset == Vector2(37, -7))
        for light in lights:
            _check("each as wide as a single lamp's", is_equal_approx(light.texture_scale, 96.0 / 128.0))
            _check("each as bright as a single lamp's, give or take its flicker", absf(light.energy - 1.0) <= 0.0501)
    post.free()
    _done()

func _test_changing_state_replaces_the_pair() -> void:
    var post := Node2D.new()
    root.add_child(post)
    _world.attach_state_light(post, _lamp(32))
    _world.attach_state_light(post, _lamp(32))
    _check("lit again: still two lights", _lights(post).size() == 2)
    _world.attach_state_light(post, {"state": "unlit"})
    _check("put out: no light", _lights(post).is_empty())
    post.free()
    _done()

## The Meeting House's lit state, as migration LLM-1303 has its light.
func _meeting_house() -> Dictionary:
    return {"state": "lit", "sheet": MEETING_HOUSE, "light": {"color": "#FFB872", "radius": 150, "energy": 1.0,
        "offset_x": -21, "offset_y": 0, "pair_offset_x": 60, "flicker_amplitude": 0.1, "flicker_period_ms": 1500}}

func _test_a_building_gets_its_own_light() -> void:
    var WindowLight: GDScript = load("res://scripts/window_light.gd")
    var house := Node2D.new()
    root.add_child(house)
    _world.attach_state_light(house, _meeting_house())
    _world.attach_state_light(house, _meeting_house())
    var lights := _lights(house)
    _check("one light, for all its row says a pair", lights.size() == 1)
    if lights.size() == 1:
        var glow: Dictionary = WindowLight.GLOWS[MEETING_HOUSE]
        _check("the one painted for it", lights[0].texture == glow["glow"])
        _check("its corner where the painter put it",
            lights[0].position - lights[0].texture.get_size() / 2.0 == glow["glow_at"])
        _check("in the row's colour", lights[0].color.is_equal_approx(Color.html("#FFB872")))
        _check("at its painted size", lights[0].texture_scale == 1.0)
    _world.attach_state_light(house, {"state": "default", "sheet": MEETING_HOUSE})
    _check("dark by day", _lights(house).is_empty())
    house.free()
    _done()

## Every building's light, laid over its picture: strong on a window (the solid
## patch the lit frame brightens most: 5 px square, so not a glint on a latch),
## nothing on the roof, 12 px under its top edge in the columns over the anchor.
func _test_every_building_light() -> void:
    var WindowLight: GDScript = load("res://scripts/window_light.gd")
    _check("thirteen buildings", WindowLight.GLOWS.size() == 13)
    for sheet in WindowLight.GLOWS:
        var glow: Image = (WindowLight.GLOWS[sheet]["glow"] as Texture2D).get_image()
        var art: Image = (load(sheet) as Texture2D).get_image()
        var frame := Vector2i(art.get_width() / 2, art.get_height())
        _check("%s: an anchor" % sheet, ANCHORS.has(sheet.get_file().get_basename()))
        var anchor: Vector2i = ANCHORS.get(sheet.get_file().get_basename(), Vector2i.ZERO)
        # A pixel of the frame, in the light's texture.
        var shift := -anchor - Vector2i(WindowLight.GLOWS[sheet]["glow_at"])
        var pane := Vector2i.ZERO
        var gain := 0.0
        for y in range(2, frame.y - 2, 2):
            for x in range(2, frame.x - 2, 2):
                var more := _least_gain(art, frame.x, x, y)
                if more > gain:
                    gain = more
                    pane = Vector2i(x, y)
        _check("%s: a window found" % sheet, gain > 0.0)
        _check("%s: it is lit" % sheet, _alpha(glow, pane + shift) > 0.9)
        for x in [anchor.x - 16, anchor.x, anchor.x + 16]:
            var y := 0
            while y < frame.y and art.get_pixel(x + frame.x, y).a == 0.0:
                y += 1
            _check("%s: the roof at x %d is dark" % [sheet, x], _alpha(glow, Vector2i(x, y + 12) + shift) < 0.02)
    _done()

## From the furnace's mouth (its painter's mouth_offset): lit out over the yard
## it faces, down and left, and not as far behind the shed, up and right.
func _test_the_bloomery_lights_its_yard() -> void:
    var WindowLight: GDScript = load("res://scripts/window_light.gd")
    var spec: Dictionary = WindowLight.GLOWS["res://assets/structures/bloomery.png"]
    var glow: Image = (spec["glow"] as Texture2D).get_image()
    var mouth := Vector2i(-27, -6) - Vector2i(spec["glow_at"])
    for out in [Vector2i(-24, 40), Vector2i(-40, 46)]:
        _check("the yard %s from the mouth is lit" % out, _alpha(glow, mouth + out) > 0.25)
        _check("as far behind it is dark", _alpha(glow, mouth - out * 2) < 0.02)
    # The smoke before the shed takes a soft light of its own, not the one cut to
    # the shed's shape; a lamp or a lantern still reaches it.
    var shed := Node2D.new()
    root.add_child(shed)
    var haze: Node2D = load("res://scripts/chimney_smoke.gd").new()
    haze.haze()
    var lit := {"state": "lit", "sheet": "res://assets/structures/bloomery.png", "light": {"color": "#FFA050",
        "radius": 150, "energy": 1.0, "offset_x": -27, "offset_y": -6, "flicker_amplitude": 0.18, "flicker_period_ms": 900}}
    _world.attach_state_light(shed, lit)
    _world.attach_state_light(shed, lit)
    var lights := _lights(shed)
    _check("two lights: the shed's and its smoke's", lights.size() == 2)
    if lights.size() == 2:
        _check("the first is the shed's, off the smoke",
            lights[0].texture == spec["glow"] and lights[0].range_item_cull_mask & haze.light_mask == 0
            and lights[0].range_item_cull_mask & shed.light_mask != 0)
        _check("the second is the smoke's, on it only",
            lights[1].texture == spec["haze"] and lights[1].range_item_cull_mask & haze.light_mask != 0
            and lights[1].range_item_cull_mask & shed.light_mask == 0)
        _check("both in the row's colour", lights[0].color == lights[1].color)
        _check("both as bright", is_equal_approx(lights[0].energy, lights[1].energy))
    _world.attach_state_light(shed, _lamp(0))
    var lamp: PointLight2D = _lights(shed)[0]
    _check("a lamp lights the shed and the smoke",
        lamp.range_item_cull_mask & haze.light_mask != 0 and lamp.range_item_cull_mask & shed.light_mask != 0)
    haze.free()
    shed.free()
    _done()

## The least the lit frame brightens any pixel of the 5 px square round (x, y),
## 0 unless the building is painted all over it: the import gives the clear
## pixels round the Bloomery's sparks the sparks' colour.
func _least_gain(art: Image, lit_x: int, x: int, y: int) -> float:
    var least := 1.0
    for dy in range(-2, 3):
        for dx in range(-2, 3):
            if art.get_pixel(x + dx, y + dy).a == 0.0:
                return 0.0
            var lit := art.get_pixel(lit_x + x + dx, y + dy)
            least = minf(least, lit.get_luminance() - art.get_pixel(x + dx, y + dy).get_luminance())
            if least <= 0.0:
                return 0.0
    return least

func _alpha(image: Image, at: Vector2i) -> float:
    if not Rect2i(Vector2i.ZERO, image.get_size()).has_point(at):
        return 0.0
    return image.get_pixelv(at).a

func _test_an_open_door_throws_light_only_when_lit() -> void:
    var Doors: GDScript = load("res://scripts/building_doors.gd")
    for asset_id in Doors.DOORS:
        var doors: RefCounted = Doors.new(_world)
        var house := Node2D.new()
        root.add_child(house)
        house.set_meta("asset_id", asset_id)
        house.set_meta("object_id", "house")
        _world.light_ramps._held[house.get_instance_id()] = {"level": 1.0}
        doors._swing["house"] = 1.0
        doors.draw(house)
        var light: PointLight2D = null
        for child in house.get_node("FrontDoor").get_children():
            if child is PointLight2D:
                light = child
        _check("%s: an open door has a light" % asset_id, light != null)
        if light != null:
            var wide := light.energy
            _check("%s: on when lit" % asset_id, light.enabled and wide > 0.0 and light.is_visible_in_tree())
            doors._swing["house"] = 0.5
            doors.draw(house)
            _check("%s: half as bright half open" % asset_id, is_equal_approx(light.energy, wide / 2.0))
            doors._swing["house"] = 0.0
            doors.draw(house)
            _check("%s: gone with the door shut, the house still lit" % asset_id, not light.is_visible_in_tree())
            doors._swing["house"] = 1.0
            _world.light_ramps._held[house.get_instance_id()]["level"] = 0.5
            doors.draw(house)
            _check("%s: half as bright with the house half lit" % asset_id, is_equal_approx(light.energy, wide / 2.0))
            _world.light_ramps._held.erase(house.get_instance_id())
            doors.draw(house)
            _check("%s: off by day" % asset_id, not light.enabled)
        house.free()
    _done()
