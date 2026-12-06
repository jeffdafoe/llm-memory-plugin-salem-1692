extends Sprite2D
## A smithy stall's forge fire on the map, moving (LLM-1247): the forge's mouth in
## FRAMES pictures (tools/structure-art/stalls.py FIRE_BOX), drawn over the stall's open
## inside picture, a new one at uneven steps and in no set order, never the same
## one twice running. Looks only: nothing in the engine reads it.
##
## world.gd sync_back_layer puts it in an open smithy's inside picture, which it
## draws anew whenever the stall opens or shuts, so a shut stall has none.

## The frames, by the sheet of the stall they go over: the inside is the same
## there in every condition of wear, so one row serves every row of the sheet.
const ART := {
    "res://assets/structures/stall-wood-smithy.png": preload("res://assets/structures/stall-fire-wood-smithy.png"),
    "res://assets/structures/stall-tiled-smithy.png": preload("res://assets/structures/stall-fire-tiled-smithy.png"),
    "res://assets/structures/stall-fancy-smithy.png": preload("res://assets/structures/stall-fire-fancy-smithy.png"),
    "res://assets/structures/smithy.png": preload("res://assets/structures/smithy-fire.png"),
}
const FRAMES := 6
## Where the frames lie, world px from the stall's anchor (the frame's (64, 200)):
## FIRE_BOX's corner, (30, 96) in the frame.
const AT := Vector2(-34.0, -104.0)
## The Smithy's (LLM-1264), turned with its forge: SMITHY_FIRE_BOX's corner, from
## its anchor at the frame's (76, 200).
const SMITHY := "res://assets/structures/smithy.png"
const SMITHY_AT := Vector2(-40.0, -82.0)
## How long a frame shows, seconds, give or take SPREAD of it: about 7 a second.
const STEP := 0.14
const SPREAD := 0.35

var _wait := 0.0


## The fire for a stall drawn from `sheet`, or null when that stall has no forge.
static func over(sheet: String) -> Sprite2D:
    var art = ART.get(sheet)
    if art == null:
        return null
    var fire = load("res://scripts/forge_fire.gd").new()
    fire.texture = art
    fire.hframes = FRAMES
    fire.centered = false
    fire.position = SMITHY_AT if sheet == SMITHY else AT
    fire.frame = randi() % FRAMES
    return fire


func _process(delta: float) -> void:
    _wait -= delta
    if _wait > 0.0:
        return
    _wait = STEP * randf_range(1.0 - SPREAD, 1.0 + SPREAD)
    # One of the other frames: a frame shown twice running reads as a stall.
    frame = (frame + 1 + randi() % (FRAMES - 1)) % FRAMES
