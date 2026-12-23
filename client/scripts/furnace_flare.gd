extends Node2D
## The Bloomery's fire blazing up while the tongs are in it (LLM-1477). By day
## the furnace is banked to a bed of dull coals; stirred, it flares:
##   - the blaze of the shed's own night picture fades in over the mouth and the
##     ground before it (by night it is there already);
##   - a warm glow is added over the mouth, the stone and the yard round it. It
##     takes no part in the village's light, so it shows by day and by night.
## furnace_work.gd calls stoke() on every frame the tongs are in. When the calls
## stop, the fire sinks back by itself, so nothing has to put it out. Looks only.
##
## A child of the Bloomery, over its picture and its haze: the blaze shines
## through the thin smoke at the mouth.

const NAME := "FurnaceFlare"
const SHEET := preload("res://assets/structures/bloomery.png")
const FIRE_ONLY := preload("res://scripts/furnace_flare.gdshader")
## The mouth and its light on the ground, frame px, and where the night picture
## and the anchor are on the sheet (tools/structure-art/bloomery.json).
const MOUTH := Rect2(56, 120, 46, 38)
const LIT_FRAME := Vector2(208, 0)
const ANCHOR := Vector2(102, 144)
## The glow: its middle from the anchor (the coals) and its reach, world px.
const COALS := Vector2(-27, -4)
const GLOW_REACH := 56
## Over the painted blaze its red is soon at the full, and more green would turn
## the fire green: the inside adds little of it.
const GLOW_INNER := Color(1.0, 0.25, 0.25, 0.32)
const GLOW_NEAR := Color(1.0, 0.36, 0.14, 0.4)
const GLOW_MID := Color(1.0, 0.4, 0.1, 0.24)
const GLOW_OUTER := Color(1.0, 0.3, 0.06, 0.0)
## How fast it blazes up and sinks back, share of the full blaze a second.
const RISE := 3.0
const SINK := 0.8
## The glow's flicker: a share of it, and two beats (rad a second) that never
## fall in step.
const FLICKER := 0.12
const BEATS := Vector2(11.0, 17.3)

## How high the fire is now, 0 (banked) to 1 (full blaze).
var heat := 0.0
var _to := 0.0
var _time := 0.0
var _blaze: Sprite2D
var _glow: Sprite2D


## The Bloomery's flare, made the first time it is stirred.
static func of(bloomery: Node2D) -> Node2D:
    var flare: Node2D = bloomery.get_node_or_null(NAME)
    if flare == null:
        flare = load("res://scripts/furnace_flare.gd").new()
        flare.name = NAME
        bloomery.add_child(flare)
    return flare


## The shed's picture is made anew at dusk and dawn (event_client.gd
## _redraw_object), last of its children: the fire goes back over it, for as long
## as it burns.
func _over_the_picture() -> void:
    var shed := get_parent()
    for i in range(shed.get_child_count() - 1, get_index(), -1):
        if shed.get_child(i) is Sprite2D:
            shed.move_child(self, i)
            return


func _init() -> void:
    var look := AtlasTexture.new()
    look.atlas = SHEET
    look.region = Rect2(MOUTH.position + LIT_FRAME, MOUTH.size)
    _blaze = Sprite2D.new()
    _blaze.texture = look
    _blaze.centered = false
    _blaze.position = MOUTH.position - ANCHOR
    var fire_only := ShaderMaterial.new()
    fire_only.shader = FIRE_ONLY
    fire_only.set_shader_parameter("day_shift", -LIT_FRAME / SHEET.get_size())
    _blaze.material = fire_only
    add_child(_blaze)

    var fade := Gradient.new()
    fade.set_color(0, GLOW_INNER)
    fade.set_color(1, GLOW_OUTER)
    fade.add_point(0.3, GLOW_NEAR)
    fade.add_point(0.5, GLOW_MID)
    var light := GradientTexture2D.new()
    light.gradient = fade
    light.width = GLOW_REACH * 2
    light.height = GLOW_REACH * 2
    light.fill = GradientTexture2D.FILL_RADIAL
    light.fill_from = Vector2(0.5, 0.5)
    light.fill_to = Vector2(1.0, 0.5)
    _glow = Sprite2D.new()
    _glow.texture = light
    _glow.position = COALS
    # Added onto what is under it, as light is; unshaded, so the night's tint
    # does not darken it.
    var add := CanvasItemMaterial.new()
    add.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    add.light_mode = CanvasItemMaterial.LIGHT_MODE_UNSHADED
    _glow.material = add
    add_child(_glow)
    _show()


## The tongs are in the fire: blaze up to `how_high` (0 to 1) this frame.
func stoke(how_high := 1.0) -> void:
    _to = how_high
    set_process(true)


func _process(delta: float) -> void:
    _time += delta
    heat = move_toward(heat, _to, delta * (RISE if _to > heat else SINK))
    _to = 0.0       # until the next stoke
    _over_the_picture()
    _show()
    if heat <= 0.0:
        set_process(false)


func _show() -> void:
    visible = heat > 0.0
    _blaze.modulate.a = heat
    var beat := (sin(_time * BEATS.x) + sin(_time * BEATS.y)) / 2.0
    _glow.modulate.a = heat * (1.0 - FLICKER + FLICKER * beat)
