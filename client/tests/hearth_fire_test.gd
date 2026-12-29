extends SceneTree

## Headless harness for a room's hearth fire (HearthFire, LLM-1262). Checks:
##   - the fire stands at its anim's spot, one picture of its LAYERS wide; its
##     flames the sheet's first picture drawn by the fire shader at half scale
##     (density 2), told the picture's size in art px, the bed and the reach;
##     the glow centred on the coals;
##   - the flames' time runs with the clock, faster in a flare, and wraps;
##     two fires are not in step; the burn and the swell reach the shader;
##   - the swell wanders between SWELL_LOW and SWELL_HIGH, the glow with it;
##   - the glow is the fire's light at night and DAY_SHARE of it by day;
##   - the first look at the hearth is not a stoke, nor is finding the same
##     burn-out time again after a spell of not knowing it (-1), nor a
##     burn-out time already past; a later lit_until is: a flare, sparks
##     and a full burn; the flare fades;
##   - a hearth with under LOW_SECONDS of wood left, or none (LLM-1631), settles
##     no higher than LOW_CAP, and is low at once as the window opens; one with
##     plenty, or not known, and a home's are not held down;
##   - a poke flares it POKE and throws sparks;
##   - a burst's sparks leave one by one, a stray spark at once; sparks are
##     added onto the room;
##   - near the room's edge the glow is cut at the edge, the light still
##     where it was.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/hearth_fire_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_laid_at_its_spot",
    "_test_the_flames_run",
    "_test_swell",
    "_test_glow_day_and_night",
    "_test_stoke",
    "_test_low_hearth",
    "_test_poke",
    "_test_sparks",
    "_test_glow_stays_in_the_room",
]

## As the Tavern's fire: three pictures of 24 x 18 room px at density 2.
const ANIM := {"sheet": "res://assets/interiors/tavern_fire.png", "frames": 3, "fps": 8.0, "x": 200, "y": 46, "kind": "fire"}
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
        call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[hearth_fire_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[hearth_fire_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## A fire put up in the tree, its rng seeded so a run is the same each time.
func _fire(seed_value := 1262) -> HearthFire:
    var fire := HearthFire.new()
    root.add_child(fire)
    var strip := ImageTexture.create_from_image(Image.create(HearthFire.LAYERS * 24 * 2, 18 * 2, false, Image.FORMAT_RGBA8))
    fire.setup(strip, ANIM, 2)
    fire.rng.seed = seed_value
    return fire


func _sparks(fire: HearthFire) -> int:
    return fire.get_node("Sparks").get_child_count()


func _param(fire: HearthFire, name: String) -> Variant:
    return ((fire.get_node("Flames") as Sprite2D).material as ShaderMaterial).get_shader_parameter(name)


func _test_laid_at_its_spot() -> void:
    var fire := _fire()
    var flames: Sprite2D = fire.get_node("Flames")
    var glow: Sprite2D = fire.get_node("Glow")
    _check("at the anim's spot, one picture's size in room px", [fire.position, fire.size], [Vector2(200, 46), Vector2(24, 18)])
    _check("the flames: the sheet's first picture at half scale", [flames.hframes, flames.frame, flames.scale, flames.position],
        [HearthFire.LAYERS, 0, Vector2(0.5, 0.5), Vector2.ZERO])
    _check("drawn by the fire shader", (flames.material as ShaderMaterial).shader, HearthFire.SHADER)
    _check("told the picture in art px, the bed and the reach", [_param(fire, "art"), _param(fire, "bed"), _param(fire, "reach")],
        [Vector2(48, 36), HearthFire.BED, HearthFire.REACH])
    _check("the coals low in the middle, on the bed", fire.coals(), Vector2(212, 46 + 18 * HearthFire.BED))
    var reach := glow.region_rect.size * glow.scale
    _check("the glow spreads round the fire", reach, Vector2(24 * HearthFire.GLOW_SPREAD, 18 * HearthFire.GLOW_HEIGHT))
    _check("the glow centred on the coals", fire.position + glow.position + reach / 2.0, fire.coals())
    _check("the glow is added onto the room", (glow.material as CanvasItemMaterial).blend_mode, CanvasItemMaterial.BLEND_MODE_ADD)
    _check("the glow under the flames", glow.get_index() < flames.get_index(), true)
    fire.free()
    _done()


func _test_the_flames_run() -> void:
    var fire := _fire()
    var other := _fire(7)
    _check("two fires not in step", _param(fire, "seed") != _param(other, "seed"), true)
    fire._time = 10.0
    fire.tick(0.5, 0.0, 0.0, 0.0)
    _check("the flames' time runs with the clock", is_equal_approx(float(_param(fire, "t")), 10.5), true)
    fire._flare = 1.0
    fire.tick(0.1, 0.0, 0.0, 0.0)
    _check("faster in a flare", float(_param(fire, "t")) - 10.5 > 0.1 * (1.0 + HearthFire.FLARE_PACE * 0.9), true)
    fire._flare = 0.0
    fire._time = HearthFire.TIME_WRAP - 0.05
    fire.tick(0.1, 0.0, 0.0, 0.0)
    _check("it wraps, never past TIME_WRAP", float(_param(fire, "t")) < 1.0, true)
    fire._burn = HearthFire.BURN_LOW
    fire._burn_to = HearthFire.BURN_LOW
    fire._swell = 0.9
    fire._swell_to = 0.9
    fire.tick(0.01, 0.0, 0.0, 0.0)
    _check("the burn and the swell reach the shader", [_param(fire, "burn"), _param(fire, "swell")], [fire._burn, fire._swell])
    _check("burning low, the flames dimmed", (fire.get_node("Flames") as Sprite2D).modulate.r < 0.9, true)
    fire.free()
    other.free()
    _done()


func _test_swell() -> void:
    var fire := _fire()
    var lowest := 9.0
    var highest := 0.0
    # A minute: it wanders, never out of its band.
    for i in 600:
        fire.tick(0.1, 0.0, 0.0, 0.0)
        lowest = minf(lowest, fire._swell)
        highest = maxf(highest, fire._swell)
    _check("the swell stays in its band", lowest >= HearthFire.SWELL_LOW - 0.001 and highest <= HearthFire.SWELL_HIGH + 0.001, true)
    _check("the swell wanders", highest - lowest > 0.12, true)
    fire._flare = 0.0
    fire._swell = HearthFire.SWELL_LOW
    var low := fire.light()
    fire._swell = HearthFire.SWELL_HIGH
    _check("the glow swells with the flames", fire.light() > low * 1.3, true)
    fire.free()
    _done()


func _test_glow_day_and_night() -> void:
    var fire := _fire()
    var glow: Sprite2D = fire.get_node("Glow")
    fire.tick(0.01, 0.0, 0.0, 0.0)
    var night := glow.modulate.a
    _check("at night the glow is the fire's light", is_equal_approx(night, fire.light()), true)
    _check("a fire's light is there", night > 0.1, true)
    fire._show(1.0)
    _check("by day the window light washes it", is_equal_approx(glow.modulate.a, fire.light() * HearthFire.DAY_SHARE), true)
    fire.free()
    _done()


func _test_stoke() -> void:
    var fire := _fire()
    fire.tick(0.01, 0.0, NOW + 600.0, NOW)
    _check("the first look is not a stoke", [fire._flare, _sparks(fire) <= 1], [0.0, true])
    fire.tick(0.01, 0.0, NOW + 600.0, NOW)
    _check("the same burn-out time is not a stoke", fire._flare, 0.0)
    # Its building gone a while (not known), then found with the same time.
    fire.tick(0.01, 0.0, -1.0, NOW)
    fire.tick(0.01, 0.0, NOW + 600.0, NOW)
    _check("found again at the same time: no stoke", fire._flare, 0.0)
    var before := _sparks(fire)
    fire._burn = HearthFire.BURN_LOW
    fire.tick(0.01, 0.0, NOW + 4000.0, NOW)
    _check("wood on: it flares", fire._flare > 0.99, true)
    _check("throws sparks", _sparks(fire) - before >= HearthFire.STOKE_SPARKS, true)
    _check("and burns full", fire._burn, 1.0)
    _check("brighter than any calm fire", fire.light() > HearthFire.GLOW_ALPHA * HearthFire.SWELL_HIGH, true)
    for i in int(HearthFire.FLARE_SECONDS * 10) + 1:
        fire.tick(0.1, 0.0, NOW + 4000.0, NOW)
    _check("the flare dies down", fire._flare, 0.0)
    # Out (0), then read again with its burn-out time already past: still
    # out, no stoke.
    fire.tick(0.01, 0.0, 0.0, NOW)
    fire.tick(0.01, 0.0, NOW - 100.0, NOW)
    _check("a past burn-out time is not a stoke", fire._flare, 0.0)
    # Relit from out: an out hearth reads 0.
    fire.tick(0.01, 0.0, 0.0, NOW)
    fire.tick(0.01, 0.0, NOW + 3000.0, NOW)
    _check("relit from out: a stoke", fire._flare > 0.99, true)
    # A room with no hearth of the engine's never reads a stoke.
    var home := _fire(7)
    for i in 100:
        home.tick(0.1, 0.0, 0.0, 0.0)
    _check("no hearth: no stoke", home._flare, 0.0)
    fire.free()
    home.free()
    _done()


func _test_low_hearth() -> void:
    var fire := _fire()
    # The cap at its edges: wood left over 0 and under LOW_SECONDS.
    _check("a second of wood left: low", fire._top(NOW + 1.0, NOW), HearthFire.LOW_CAP)
    _check("just under LOW_SECONDS left: low", fire._top(NOW + HearthFire.LOW_SECONDS - 1.0, NOW), HearthFire.LOW_CAP)
    _check("LOW_SECONDS left: not low", fire._top(NOW + HearthFire.LOW_SECONDS, NOW), 1.0)
    _check("its time just now: low", fire._top(NOW, NOW), HearthFire.LOW_CAP)
    _check("its time passed: low", fire._top(NOW - 60.0, NOW), HearthFire.LOW_CAP)
    _check("a home's, or not known: not held down", [fire._top(0.0, NOW), fire._top(-1.0, NOW), fire._top(NOW + 60.0, 0.0)], [1.0, 1.0, 1.0])
    fire.fed = true
    _check("a fed hearth with no wood on it: low, the clock known or not", [fire._top(0.0, NOW), fire._top(0.0, 0.0)], [HearthFire.LOW_CAP, HearthFire.LOW_CAP])
    _check("a fed hearth not known: not held down", fire._top(-1.0, NOW), 1.0)
    # As the window opens: low at once with no wood, untouched with plenty.
    for until in [0.0, NOW - 60.0, NOW + 1800.0, NOW + 7200.0]:
        var opened := _fire()
        opened.fed = true
        opened._burn = 1.0
        opened._burn_to = 1.0
        opened.tick(0.0, 0.0, until, NOW)
        _check("opened with %s s of wood" % (until - NOW), opened._burn, 1.0 if until > NOW + 3600.0 else HearthFire.LOW_CAP)
        _check("and it burns, not out", [opened.is_out(), opened._alight], [false, 1.0])
        # Its building off the map a while (a resync): held as last known.
        opened._burn_to = 1.0
        opened._burn_left = 100.0
        for i in 100:
            opened.tick(0.1, 0.0, -1.0, NOW)
        _check("not known a while, with %s s of wood before" % (until - NOW), opened._burn, 1.0 if until > NOW + 3600.0 else HearthFire.LOW_CAP)
        opened.free()
    var lowest := 1.0
    var highest := 0.0
    # Ten minutes with plenty of wood: it wanders, never under BURN_LOW.
    for i in 6000:
        fire.tick(0.1, 0.0, NOW + 7200.0, NOW)
        lowest = minf(lowest, fire._burn)
        highest = maxf(highest, fire._burn)
    _check("plenty of wood: never under BURN_LOW", lowest >= HearthFire.BURN_LOW - 0.001, true)
    _check("plenty of wood: its burn wanders", highest - lowest > 0.1, true)
    # Under an hour left: it settles no higher than LOW_CAP.
    for i in 600:
        fire.tick(0.1, 0.0, NOW + 1800.0, NOW)
    var top := 0.0
    for i in 3000:
        fire.tick(0.1, 0.0, NOW + 1800.0, NOW)
        top = maxf(top, fire._burn)
    _check("low on wood: no higher than LOW_CAP", top <= HearthFire.LOW_CAP + 0.001, true)
    fire.free()
    _done()


func _test_poke() -> void:
    var fire := _fire()
    var before := _sparks(fire)
    fire.poke()
    _check("a poke flares it a little", fire._flare, HearthFire.POKE)
    _check("and throws a few sparks", _sparks(fire) - before, HearthFire.POKE_SPARKS)
    fire._flare = 0.9
    fire.poke()
    _check("a poke does not damp a bigger flare", fire._flare, 0.9)
    fire.free()
    _done()


func _test_sparks() -> void:
    var fire := _fire()
    for mote in fire.get_node("Sparks").get_children():
        mote.free()
    fire._throw(1, 1.0)
    var lone: ColorRect = fire.get_node("Sparks").get_child(0)
    _check("a stray spark shows at once", lone.modulate.a, 1.0)
    _check("added onto the room", (lone.material as CanvasItemMaterial).blend_mode, CanvasItemMaterial.BLEND_MODE_ADD)
    lone.free()
    fire.stoke()
    var waiting := 0
    for mote in fire.get_node("Sparks").get_children():
        if mote.modulate.a == 0.0:
            waiting += 1
    _check("a burst's sparks leave one by one, not all at once", waiting > HearthFire.STOKE_SPARKS / 2, true)
    fire.free()
    _done()


func _test_glow_stays_in_the_room() -> void:
    # A home's fire: 16 x 16 room px at (12, 36) in a 112 x 144 room, so its
    # glow (64 x 48) would reach 12 px past the west wall.
    var anim := {"sheet": "res://assets/interiors/home_fire.png", "frames": 3, "fps": 8.0, "x": 12, "y": 36, "kind": "fire"}
    var room := Rect2(0, 0, 112, 144)
    var fire := HearthFire.new()
    root.add_child(fire)
    fire.setup(ImageTexture.create_from_image(Image.create(HearthFire.LAYERS * 32, 32, false, Image.FORMAT_RGBA8)), anim, 2, room)
    var glow: Sprite2D = fire.get_node("Glow")
    var shown := Rect2(fire.position + glow.position, glow.region_rect.size * glow.scale)
    _check("the glow ends at the west wall", [shown.position.x, shown.end.x], [0.0, 20.0 + 32.0])
    _check("all of it in the room", room.encloses(shown), true)
    _check("the light's middle where it was: the strip's left part cut", glow.region_rect.position.x, 12.0 * 2)
    fire.free()
    _done()
