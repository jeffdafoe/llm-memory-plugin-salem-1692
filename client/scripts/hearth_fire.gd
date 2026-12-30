class_name HearthFire
extends Node2D
## A hearth fire in a room window (LLM-1262): a room anim with "kind": "fire"
## (InteriorRooms), set at the anim's top-left in room px.
##
## Its sheet is LAYERS pictures of the firebox side by side (the back, the
## embers, the front; tools/interior-art fire_layers), and its flames are
## drawn between them by hearth_fire.gdshader: worked out afresh every frame,
## so the fire never shows the same beat twice. Its light falls on the hearth
## and the floor in front of it: a warm glow added onto the room, GLOW_SPREAD
## times the fire's width and GLOW_HEIGHT times its height, around the coals.
##
## The flames swell and settle (SWELL_*, a new height every few seconds,
## eased to), and the glow with them; the glow also flickers (FLICKER_*). Over
## the minutes the fire's burn wanders (BURN_*): it burns up for a while, then
## settles low. A hearth with under LOW_SECONDS of wood left, or none
## (LLM-1631: the Tavern's and the Inn's never go out in the room), burns no
## higher than LOW_CAP. By day the window's light washes the glow down to DAY_SHARE.
##
## A home's fire goes out while nobody is home (LLM-1277, put_out): its flames
## die away over OUT_SECONDS, its embers dull and its glow falls to EMBER_GLOW,
## and no spark pops. Somebody home again, it catches: a stoke, and the flames
## back over CATCH_SECONDS.
##
## Stoked (the hearth's lit_until moves later, object_hearth_changed) the fire
## flares, throws STOKE_SPARKS up the chimney and burns full; a poke at it (a
## keeper stirring the pot over it) flares it POKE and throws POKE_SPARKS. A
## flare fades over FLARE_SECONDS; while it lasts the flames stand taller and
## move up to FLARE_PACE times faster. A stray spark rises every
## POP_MIN..POP_MAX seconds.

const SHADER := preload("res://scripts/hearth_fire.gdshader")
const LAYERS := 3
## The flames' foot (a share of the picture's height down from its top: the
## painters' FIRE_BED) and their reach (a share of its height).
const BED := 0.8
const REACH := 0.74
const GLOW_SPREAD := 4.0
const GLOW_HEIGHT := 3.0
const GLOW_INNER := Color(1.0, 0.62, 0.26, 1.0)
const GLOW_MID := Color(1.0, 0.44, 0.12, 0.45)
const GLOW_OUTER := Color(1.0, 0.3, 0.06, 0.0)
const GLOW_ALPHA := 0.3
const DAY_SHARE := 0.45
## The swell: a new height SWELL_LOW..SWELL_HIGH every SWELL_STEP_MIN..MAX
## seconds, eased to at SWELL_EASE a second. The glow follows it, SWELL_LIGHT
## of its change.
const SWELL_LOW := 0.78
const SWELL_HIGH := 1.12
const SWELL_STEP_MIN := 0.8
const SWELL_STEP_MAX := 2.6
const SWELL_EASE := 0.35
const SWELL_LIGHT := 1.4
## The flicker: a new target FLICKER_LOW..1 every FLICKER_STEP_MIN..MAX
## seconds, eased to at FLICKER_EASE a second.
const FLICKER_LOW := 0.88
const FLICKER_STEP_MIN := 0.08
const FLICKER_STEP_MAX := 0.22
const FLICKER_EASE := 3.0
## The burn: a new target BURN_LOW..1 every BURN_MIN..BURN_MAX seconds,
## eased to at BURN_EASE a second (a full swing takes about ten seconds). The
## flames dim FLAME_DIM at the lowest burn.
const BURN_LOW := 0.55
const BURN_MIN := 20.0
const BURN_MAX := 60.0
const BURN_EASE := 0.045
const FLAME_DIM := 0.22
## The engine's DefaultHearthLowMinutes: under this much wood left the fire
## is low.
const LOW_SECONDS := 3600.0
const LOW_CAP := 0.6
const FLARE_SECONDS := 2.5
const FLARE_ALPHA := 0.35
const FLARE_PACE := 1.0
const FLARE_HEIGHT := 0.3
const POKE := 0.45
const STOKE_SPARKS := 12
const POKE_SPARKS := 4
const POP_MIN := 2.5
## Going out and catching again (put_out): how long each takes, and the glow
## left over the dull embers (a share of the fire's).
const OUT_SECONDS := 6.0
const CATCH_SECONDS := 1.5
const EMBER_GLOW := 0.2
const POP_MAX := 9.0
## The flames' time wraps here (seconds), so it never grows past what the
## shader's floats can step finely.
const TIME_WRAP := 3600.0
## A spark rises SPARK_RISE room px (a stoke's up to twice that) over
## SPARK_SECONDS, drifting up to SPARK_DRIFT either way, bright for the first
## SPARK_BRIGHT of its rise; a burst's sparks leave up to SPARK_SPREAD seconds
## apart.
const SPARK_RISE := 12.0
const SPARK_SECONDS := 1.1
const SPARK_DRIFT := 3.0
const SPARK_BRIGHT := 0.45
const SPARK_SPREAD := 0.6
const SPARK_COLOURS := [Color("fff4c4"), Color("fff4c4"), Color("fcd468")]

var rng := RandomNumberGenerator.new()
## The fire's size in room px (one picture of its sheet).
var size := Vector2.ZERO
## Whether the fire is a hearth of the engine's, fed with wood (the Tavern's, the
## Inn's): a lit_until of 0 then says it has none on it. A home's is not: it
## reads 0 always, and its people keep it (put_out).
var fed := false
var _flames: Sprite2D = null
var _glow: Sprite2D = null
var _sparks: Node2D = null
var _time := 0.0
var _swell := 1.0
var _swell_to := 1.0
var _swell_left := 0.0
var _flicker := 1.0
var _flicker_to := 1.0
var _flicker_left := 0.0
var _burn := 1.0
var _burn_to := 1.0
var _burn_left := 0.0
var _flare := 0.0
var _pop_left := 0.0
## Whether the fire is out (put_out), and how far it is burning now: 1 alight,
## 0 out, eased between.
var _out := false
var _alight := 1.0
var _told := false
## The hearth's burn-out time last known (unix seconds); -1 until first
## known, so the time the window opens on (or finds again) is not taken for
## a stoke.
var _seen_until := -1.0


## Put up the fire from its anim record: `strip` its LAYERS pictures side by
## side at `density` art px a room px. Its glow is cut to `room` (the room's
## rect in room px), so no light falls past the room's edge.
func setup(strip: Texture2D, anim: Dictionary, density: int, room := Rect2()) -> void:
    rng.randomize()
    position = Vector2(int(anim.get("x", 0)), int(anim.get("y", 0)))
    size = Vector2(strip.get_width() / float(LAYERS), strip.get_height()) / density
    _glow = Sprite2D.new()
    _glow.name = "Glow"
    _glow.centered = false
    _glow.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    # Added onto the room under it, as light is, not laid over it.
    var add := CanvasItemMaterial.new()
    add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    _glow.material = add
    var gradient := Gradient.new()
    gradient.set_color(0, GLOW_INNER)
    gradient.set_color(1, GLOW_OUTER)
    gradient.add_point(0.45, GLOW_MID)
    var reach := Vector2(size.x * GLOW_SPREAD, size.y * GLOW_HEIGHT)
    var light := GradientTexture2D.new()
    light.gradient = gradient
    # Drawn in art px, so its rings step as finely as the room's art.
    light.width = maxi(1, int(reach.x * density))
    light.height = maxi(1, int(reach.y * density))
    light.fill = GradientTexture2D.FILL_RADIAL
    light.fill_from = Vector2(0.5, 0.5)
    light.fill_to = Vector2(1.0, 0.5)
    _glow.texture = light
    _glow.scale = Vector2.ONE / density
    var lit := Rect2(coals() - reach / 2.0, reach)
    var shown := lit.intersection(room) if room.has_area() else lit
    _glow.region_enabled = true
    _glow.region_rect = Rect2((shown.position - lit.position) * density, shown.size * density)
    _glow.position = shown.position - position
    add_child(_glow)
    _flames = Sprite2D.new()
    _flames.name = "Flames"
    _flames.centered = false
    _flames.texture = strip
    _flames.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    _flames.hframes = LAYERS
    _flames.frame = 0
    _flames.scale = Vector2.ONE / density
    var paint := ShaderMaterial.new()
    paint.shader = SHADER
    paint.set_shader_parameter("art", size * density)
    paint.set_shader_parameter("bed", BED)
    paint.set_shader_parameter("reach", REACH)
    # Each fire its own: no two hearths in step.
    paint.set_shader_parameter("seed", rng.randf_range(0.0, 50.0))
    _flames.material = paint
    add_child(_flames)
    _sparks = Node2D.new()
    _sparks.name = "Sparks"
    add_child(_sparks)
    _time = rng.randf_range(0.0, 100.0)
    _burn = rng.randf_range(BURN_LOW, 1.0)
    _burn_to = _burn
    _burn_left = rng.randf_range(BURN_MIN, BURN_MAX)
    _swell = rng.randf_range(SWELL_LOW, SWELL_HIGH)
    _swell_to = _swell
    _pop_left = rng.randf_range(POP_MIN, POP_MAX)
    _show(0.0)


## The coals, in the room's px: where the light comes from and sparks rise.
func coals() -> Vector2:
    return position + Vector2(size.x / 2.0, size.y * BED)


## How bright the glow is now, before the day washes it (0..1-ish).
func light() -> float:
    var swell := 1.0 + (_swell - 1.0) * SWELL_LIGHT
    return (GLOW_ALPHA * _burn * swell * _flicker + FLARE_ALPHA * _flare) * lerpf(EMBER_GLOW, 1.0, _alight)


## Let the fire go out (`out`: a home with nobody in it, LLM-1277) or catch
## again: out, it dies away; caught from out, it is stoked. The first word on
## it is how it is when the window opens: so at once, with no easing.
func put_out(out: bool) -> void:
    var first := not _told
    _told = true
    if out == _out and not first:
        return
    var was := _out
    _out = out
    if first:
        _alight = 0.0 if out else 1.0
    elif was:
        stoke()


## `lit_until` as tick takes it, and for -1 the last one seen (-1 when there is none).
func last_known(lit_until: float) -> float:
    return lit_until if lit_until >= 0.0 else _seen_until


## Whether the fire is out (put_out).
func is_out() -> bool:
    return _out


## Run the fire on by `delta` seconds. `daylight` is how much day comes in
## the windows (0..1); `lit_until` the hearth's burn-out time (unix seconds:
## 0 when it has none of the engine's or is out, -1 when not known just now,
## as while its building is not placed) and `now` the engine clock (0 when
## not known).
func tick(delta: float, daylight: float, lit_until: float, now: float) -> void:
    if _flames == null:
        return
    if lit_until >= 0.0:
        # A burn-out time already past (a world read of a hearth gone out)
        # is not wood on the fire.
        if _seen_until >= 0.0 and lit_until > _seen_until and (now <= 0.0 or lit_until > now):
            stoke()
        elif _seen_until < 0.0:
            # The first look at the hearth: a low fire is low as the window opens.
            _burn = minf(_burn, _top(lit_until, now))
        _seen_until = lit_until
    _time = fmod(_time + delta * (1.0 + FLARE_PACE * _flare), TIME_WRAP)
    _swell_left -= delta
    if _swell_left <= 0.0:
        _swell_left = rng.randf_range(SWELL_STEP_MIN, SWELL_STEP_MAX)
        _swell_to = rng.randf_range(SWELL_LOW, SWELL_HIGH)
    _swell = move_toward(_swell, _swell_to, SWELL_EASE * delta)
    _flicker_left -= delta
    if _flicker_left <= 0.0:
        _flicker_left = rng.randf_range(FLICKER_STEP_MIN, FLICKER_STEP_MAX)
        _flicker_to = rng.randf_range(FLICKER_LOW, 1.0)
    _flicker = move_toward(_flicker, _flicker_to, FLICKER_EASE * delta)
    _burn_left -= delta
    if _burn_left <= 0.0:
        _burn_left = rng.randf_range(BURN_MIN, BURN_MAX)
        _burn_to = rng.randf_range(BURN_LOW, 1.0)
    # Not known just now: held to what was last known of it.
    var wood_until := lit_until if lit_until >= 0.0 else _seen_until
    _burn = move_toward(_burn, minf(_burn_to, _top(wood_until, now)), BURN_EASE * delta)
    _flare = maxf(0.0, _flare - delta / FLARE_SECONDS)
    _alight = move_toward(_alight, 0.0 if _out else 1.0, delta / (OUT_SECONDS if _out else CATCH_SECONDS))
    _pop_left -= delta
    if _pop_left <= 0.0:
        _pop_left = rng.randf_range(POP_MIN, POP_MAX)
        if not _out:
            _throw(1, 1.0)
    _show(daylight)


## Wood on the fire: it flares, throws sparks and burns full.
func stoke() -> void:
    _flare = 1.0
    _burn = 1.0
    _burn_to = 1.0
    _burn_left = rng.randf_range(BURN_MIN, BURN_MAX)
    _throw(STOKE_SPARKS, 2.0)


## Somebody at the fire (stirring the pot over it): a small flare and a few
## sparks.
func poke() -> void:
    _flare = maxf(_flare, POKE)
    _throw(POKE_SPARKS, 1.0)


## The highest the fire burns now: LOW_CAP with under LOW_SECONDS of wood left
## or none, else full (also when its wood is not known, and a home's).
func _top(lit_until: float, now: float) -> float:
    if fed and lit_until == 0.0:
        return LOW_CAP
    if lit_until > 0.0 and now > 0.0 and lit_until - now < LOW_SECONDS:
        return LOW_CAP
    return 1.0


func _show(daylight: float) -> void:
    _glow.modulate.a = light() * lerpf(1.0, DAY_SHARE, clampf(daylight, 0.0, 1.0))
    var low := clampf((1.0 - _burn) / (1.0 - BURN_LOW), 0.0, 1.0)
    _flames.modulate = Color.WHITE.darkened(FLAME_DIM * low)
    var paint := _flames.material as ShaderMaterial
    paint.set_shader_parameter("t", _time)
    paint.set_shader_parameter("burn", minf(1.0, _burn + FLARE_HEIGHT * _flare))
    paint.set_shader_parameter("swell", _swell * (1.0 + FLARE_HEIGHT * _flare))
    paint.set_shader_parameter("alight", _alight)


## `count` sparks up off the coals, rising up to `height` times SPARK_RISE,
## each bright as it leaves and fading as it climbs.
func _throw(count: int, height: float) -> void:
    var from := coals() - position - Vector2(0, size.y * 0.3)
    for i in count:
        var mote := ColorRect.new()
        mote.size = Vector2.ONE * 0.5
        mote.color = SPARK_COLOURS[rng.randi_range(0, SPARK_COLOURS.size() - 1)]
        mote.mouse_filter = Control.MOUSE_FILTER_IGNORE
        mote.position = from + Vector2(rng.randf_range(-size.x * 0.3, size.x * 0.3), 0)
        # Added onto the room, so a spark burns brighter than what is behind it.
        var add := CanvasItemMaterial.new()
        add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
        mote.material = add
        _sparks.add_child(mote)
        var to := mote.position + Vector2(rng.randf_range(-SPARK_DRIFT, SPARK_DRIFT),
            -SPARK_RISE * height * rng.randf_range(0.5, 1.0))
        var seconds := SPARK_SECONDS * rng.randf_range(0.7, 1.2)
        var wait := 0.0 if count == 1 else rng.randf_range(0.0, SPARK_SPREAD)
        mote.modulate.a = 0.0 if wait > 0.0 else 1.0
        var tween := mote.create_tween()
        tween.tween_interval(wait)
        tween.tween_property(mote, "modulate:a", 1.0, 0.0)
        tween.tween_property(mote, "position", to, seconds).set_ease(Tween.EASE_OUT).set_trans(Tween.TRANS_QUAD)
        tween.parallel().tween_property(mote, "modulate:a", 0.0, seconds * (1.0 - SPARK_BRIGHT)).set_delay(seconds * SPARK_BRIGHT).set_ease(Tween.EASE_IN)
        tween.tween_callback(mote.queue_free)
