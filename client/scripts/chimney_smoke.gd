extends Node2D
## Smoke from a smithy's chimney on the map (LLM-1198): dark puffs leave the flue
## while the forge is lit, swell, drift off on the wind and thin out. The node
## stays while the last of them fade.

## The flue, from the stall's anchor, world px (tools/tree-art/stalls.py chimney).
const FLUE := Vector2(-16, -174)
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

## Puffs by radius, in two shapes each, made once.
static var _shapes: Dictionary = {}
var _puffs: Array = []      # {age, x, sway, shape}
var _next := 0.0
var _clock := 0.0


func _process(delta: float) -> void:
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
        var color := SOOT.lerp(THIN, t)
        color.a = SOOT.a * minf(1.0, age / 0.3) * pow(1.0 - t, 1.2)
        draw_texture(_puff(r, puff["shape"]), (FLUE + at).round() - Vector2(r + 1, r + 1), color)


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
