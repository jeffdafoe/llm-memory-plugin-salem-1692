extends Node2D
## The old blanket at the back of the Tavern's stage (LLM-1702), which hangs before the way to
## the store room. Shut, its foot is dark; with somebody in there, a candle's light comes from
## behind it, under its whole width, and drawn aside it shows a little of the room as the
## candle flickers. tools/interior-art/tavern_store.py paints the sheets.
##
## interior_panel.gd puts it on the wall, under everyone, and says how it hangs (hang).

## The frames of the cloth's sheet: the whole blanket, then what is laid over OPEN.
enum {SHUT, LIT, OPEN, HIGH, DARK}
const FRAMES := 5
## The frames of the light on the stage, which is added to it.
enum {FROM_UNDER, FROM_DOORWAY, FROM_HIGH}
const LIGHT_FRAMES := 3
## Seconds of one slow swell of the light under the cloth, and of the flame's whole play.
const SWELL := 4.0
const PLAY := 7.7
## How dark the doorway is with nobody in the room.
const UNLIT := 0.8

var _lit := false
var _aside := false
var _cloth: Array[Sprite2D] = []
var _light: Array[Sprite2D] = []


func setup(entry: Dictionary, cloth: Texture2D, light: Texture2D, density: int) -> void:
    _cloth = _layers(cloth, FRAMES, entry["at"], density)
    _light = _layers(light, LIGHT_FRAMES, entry["light_at"], density)
    var add := CanvasItemMaterial.new()
    add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    for spr in _light:
        spr.material = add
    hang(false, false)


func _layers(sheet: Texture2D, frames: int, at: Vector2, density: int) -> Array[Sprite2D]:
    var out: Array[Sprite2D] = []
    for i in frames:
        var spr := Sprite2D.new()
        spr.centered = false
        spr.texture = sheet
        spr.hframes = frames
        spr.frame = i
        spr.scale = Vector2.ONE / density
        spr.position = at
        add_child(spr)
        out.append(spr)
    return out


## `lit`: somebody is in the store room. `aside`: somebody goes through now.
func hang(lit: bool, aside: bool) -> void:
    _lit = lit
    _aside = aside
    _cloth[SHUT].visible = not aside
    _cloth[LIT].visible = lit and not aside
    _cloth[OPEN].visible = aside
    _cloth[HIGH].visible = aside and lit
    _cloth[DARK].visible = aside
    _light[FROM_UNDER].visible = lit and not aside
    _light[FROM_DOORWAY].visible = aside and lit
    _light[FROM_HIGH].visible = aside and lit
    _burn(Time.get_ticks_msec() / 1000.0)


func _process(_delta: float) -> void:
    if _lit:
        _burn(Time.get_ticks_msec() / 1000.0)


## The light as it is at `now` (s): by the clock, so that a redraw of the room does not jump.
func _burn(now: float) -> void:
    if not _aside:
        var glow := swell(now)
        _cloth[LIT].modulate.a = glow
        _light[FROM_UNDER].modulate.a = glow
        return
    var high := flame(now) if _lit else 0.0
    _cloth[HIGH].modulate.a = maxf(0.0, high)
    _cloth[DARK].modulate.a = maxf(0.0, -high) * 0.9 if _lit else UNLIT
    _light[FROM_HIGH].modulate.a = maxf(0.0, high)
    _light[FROM_DOORWAY].modulate.a = clampf(1.0 + high * 2.2, 0.0, 1.0)


## How bright the light under the cloth is: a slow swell with a small quick one on it, 0.8 to 1.
static func swell(now: float) -> float:
    var t := TAU * now / SWELL
    return 0.9 + 0.075 * sin(t) + 0.025 * sin(4.0 * t + 1.0)


## How high the candle burns: 0 as usual, up to 1, and a little under 0 when it ducks. Quick
## small play on a slow one; once in PLAY seconds it ducks twice, and once it flares.
static func flame(now: float) -> float:
    var t := fposmod(now / PLAY, 1.0)
    var v := 0.46
    for wave in [[2, 0.1, 0.15], [5, 0.37, 0.10], [11, 0.6, 0.08], [17, 0.15, 0.06], [23, 0.8, 0.05]]:
        v += float(wave[2]) * sin(TAU * (float(wave[0]) * t + float(wave[1])))
    v += 0.38 * exp(-pow((t - 0.72) / 0.03, 2.0))
    v -= 0.42 * exp(-pow((t - 0.30) / 0.016, 2.0)) + 0.30 * exp(-pow((t - 0.345) / 0.012, 2.0))
    return clampf(v, -0.25, 1.0)
