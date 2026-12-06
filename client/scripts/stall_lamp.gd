extends Node2D
## The lantern in an open market stall (LLM-1211): it hangs under the eave over the
## counter and lights the booth from inside, and the ground in front of it, while
## it is dark. Looks only: nothing in the engine reads it.
##
## world.gd sync_back_layer hangs it in the stall's inside picture, which it draws
## anew whenever the stall opens or shuts, so a stall kept drawn open for its keeper
## on the way out (stall_doors.gd hold) keeps its light too. It is drawn under the
## keeper and the roof.

const ART := preload("res://assets/trees/tent-lantern.png")
## The shape of the light, from the booth's geometry (tools/structure-art/stall_glow.py).
const GLOW := preload("res://assets/structures/stall-glow.png")

## World px from the stall's anchor (the frame's (64, 200), tools/structure-art/stalls.py).
const LANTERN_AT := Vector2(-16.0, -114.0)
const GLOW_AT := Vector2(-112.0, -184.0)
## The Smithy's (LLM-1264), turned: the lantern at the stall's spot on its turned
## plan, and its own light (stall_glow.py LIGHTS), from its anchor at the
## frame's (76, 200).
const SMITHY := "res://assets/structures/smithy.png"
const SMITHY_GLOW := preload("res://assets/structures/smithy-glow.png")
const SMITHY_LANTERN_AT := Vector2(-15.0, -98.0)
const SMITHY_GLOW_AT := Vector2(-112.0, -184.0)

const COLOR := Color(1.0, 0.72, 0.38)
const ENERGY := 1.5
## The flame's slow wobble, as the carried lantern's (lantern_lights.gd).
const FLICKER := 0.05
const FLICKER_HZ := 1.1

const NightShadeScript = preload("res://scripts/night_shade.gd")

var light := PointLight2D.new()
var _world: Node2D
var _seed := 0.0


## `sheet`: the stall's back picture's sheet, which says which booth it is.
func _init(world: Node2D, stall_id: String, sheet := "") -> void:
    var smithy := sheet == SMITHY
    _world = world
    _seed = float(hash(stall_id) % 628) / 100.0
    var art := Sprite2D.new()
    art.texture = ART
    art.centered = false
    art.position = SMITHY_LANTERN_AT if smithy else LANTERN_AT
    # Its own colours: the night would dim the flame, and its light tints it green.
    var own := CanvasItemMaterial.new()
    own.light_mode = CanvasItemMaterial.LIGHT_MODE_UNSHADED
    art.material = own
    add_child(art)
    light.texture = SMITHY_GLOW if smithy else GLOW
    light.color = COLOR
    light.position = (SMITHY_GLOW_AT if smithy else GLOW_AT) + light.texture.get_size() / 2.0
    add_child(light)
    _burn()


func _process(_delta: float) -> void:
    if is_instance_valid(_world):       # the tests free it first
        _burn()


## Follow the night: nothing hangs there by day.
func _burn() -> void:
    var night: float = NightShadeScript.night_factor(_world._phase_pos)
    visible = night > 0.0
    light.enabled = night > 0.0
    modulate.a = minf(1.0, night * 3.0)
    var time := Time.get_ticks_msec() / 1000.0
    light.energy = ENERGY * night * (1.0 + FLICKER * sin(TAU * FLICKER_HZ * time + _seed))
