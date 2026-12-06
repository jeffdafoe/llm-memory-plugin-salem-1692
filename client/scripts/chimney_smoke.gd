extends Node2D
## Smoke from a chimney on the map: dark puffs leave a smithy's flue while the
## forge is lit (LLM-1198), paler wood smoke the Tavern's and the Inn's while
## their hearth burns (LLM-1224, LLM-1241). Puffs swell, drift off on the wind and thin out. The node stays
## while the last of them fade.

## The smithy's flue, from the stall's anchor, world px (tools/structure-art/stalls.py chimney).
const FLUE := Vector2(-16, -174)
## The Smithy's (LLM-1264), turned: from its anchor (stalls.py smithy_flue).
const SMITHY_FLUE := Vector2(-19, -156)
const SMITHY := "res://assets/structures/smithy.png"
## Buildings whose chimney smokes while their hearth burns: asset id -> the
## flue from the anchor, world px (tools/structure-art/tavern.py and
## tools/structure-art/inn.py flue_offset).
const HEARTH_FLUES := {
    "c0931ece-b4ae-4e51-9ba8-a095b7687300": Vector2(27, -261),     # the Tavern (LLM-1224)
    "cc041321-f924-4204-ad41-0e6688cafb0e": Vector2(37, -231),     # the Inn (LLM-1241, LLM-1264)
}
## Wood smoke off a hearth: paler and thinner than the forge's coal smoke.
const WOOD_SMOKE := Color(0.52, 0.5, 0.48, 0.6)
const WOOD_THIN := Color(0.78, 0.77, 0.75, 0.0)
const LIFE := 7.0
const EVERY := 0.42
const RISE := 17.0
## The wind's pace, and how far and how often it rises and drops.
const WIND := 7.0
const GUST := 0.9
const GUST_SECONDS := 6.0
const SMALLEST := 3
const LARGEST := 16
const SOOT := Color(0.09, 0.08, 0.08, 0.8)
const THIN := Color(0.34, 0.33, 0.33, 0.0)

## Whether the fire is burning.
var lit := true
## Where the puffs leave, and their colour new and fading.
var flue := FLUE
var soot := SOOT
var thin := THIN
## A hearth's fire goes out on the clock, with no word from the engine: the
## engine time it burns out (0: no end) and the engine clock to read it on
## (world.engine_now_unix, which is 0 until the first world read).
var out_at := 0.0
var clock := Callable()

## Puffs by radius, in two shapes each, made once.
static var _shapes: Dictionary = {}
var _puffs: Array = []      # {age, x, sway, shape}
var _next := 0.0
var _clock := 0.0


## The forge flue of a smithy stall drawn from `sheet`.
static func forge_flue(sheet: String) -> Vector2:
    return SMITHY_FLUE if sheet == SMITHY else FLUE


## The flue of a building whose chimney smokes while its hearth burns, or null.
static func hearth_flue(asset_id: String):
    return HEARTH_FLUES.get(asset_id, null)


func _process(delta: float) -> void:
    if lit and out_at > 0.0 and clock.is_valid():
        var now: float = clock.call()
        if now > 0.0 and now >= out_at:
            lit = false
    _next -= delta
    if lit and _next <= 0.0:
        _next = EVERY * randf_range(0.6, 1.5)
        _puffs.append({"age": 0.0, "x": 0.0, "sway": randf() * TAU, "shape": randi() % 2})
    # The wind takes a puff as it leaves the chimney's lee.
    _clock += delta
    var wind := WIND * (1.0 + GUST * sin(_clock * TAU / GUST_SECONDS))
    for puff in _puffs:
        puff["age"] += delta
        puff["x"] += wind * minf(1.0, puff["age"] / 1.5) * delta
    _puffs = _puffs.filter(func(p): return p["age"] < LIFE)
    if not lit and _puffs.is_empty():
        set_process(false)
    queue_redraw()


func light(on: bool) -> void:
    lit = on
    if on:
        set_process(true)


func _draw() -> void:
    for puff in _puffs:         # the oldest, highest and largest, first
        var t: float = puff["age"] / LIFE
        var age: float = puff["age"]
        var at := Vector2(puff["x"] + sin(puff["sway"] + age * 1.3) * 4.0 * t, -RISE * age * (1.0 - 0.25 * t))
        var r := int(round(lerpf(SMALLEST, LARGEST, sqrt(t))))
        var color := soot.lerp(thin, t)
        color.a = soot.a * minf(1.0, age / 0.3) * pow(1.0 - t, 1.2)
        draw_texture(_puff(r, puff["shape"]), (flue + at).round() - Vector2(r + 1, r + 1), color)


## A lumpy round puff of radius r, lighter up and to the left, as the village is lit.
static func _puff(r: int, shape: int) -> Texture2D:
    var key := r * 2 + shape
    if not _shapes.has(key):
        var side := 2 * r + 3
        var img := Image.create_empty(side, side, false, Image.FORMAT_RGBA8)
        for y in side:
            for x in side:
                var v := Vector2(x - r - 1, y - r - 1)
                var edge := r * (0.86 + 0.14 * sin(v.angle() * 5.0 + shape * 2.1))
                if v.length() <= edge:
                    var lift := 1.0 if v.x + v.y < -r * 0.45 else 0.72
                    img.set_pixel(x, y, Color(lift, lift, lift, 1.0 if v.length() < edge * 0.8 else 0.6))
        _shapes[key] = ImageTexture.create_from_image(img)
    return _shapes[key]
