extends RefCounted
## The light a lit building throws at night (LLM-1343): out of its windows onto
## the wall round them and the ground before them, the roof and the far side
## left dark. Each is a texture painted from the building's own plan and lit
## picture by tools/structure-art/window_glow.py, whose --check reads GLOWS:
## "glow" is the light while the building is lit, "door" the light through its
## open front door (building_doors.gd), each with its left top corner in world
## px from the building's anchor. Looks only: nothing in the engine reads it.
##
## The colour, energy and flicker are still the lit state's asset_state_light
## row. The Bloomery (LLM-1479) has no windows: its light is its furnace's, out
## of the mouth onto the yard; "haze" is the same fire in the smoke before the
## shed. The row's radius and offsets are for a round light (a lamp post's) and are not
## used for a building in this table; a building not in it gets the round light.

const GLOWS := {
    "res://assets/structures/meeting_house.png": {
        "glow": preload("res://assets/structures/meeting_house-glow.png"), "glow_at": Vector2(-217, -76),
        "door": preload("res://assets/structures/meeting_house-door-glow.png"), "door_at": Vector2(-134, -38),
    },
    "res://assets/structures/tavern.png": {
        "glow": preload("res://assets/structures/tavern-glow.png"), "glow_at": Vector2(-247, -163),
        "door": preload("res://assets/structures/tavern-door-glow.png"), "door_at": Vector2(-11, -28),
    },
    "res://assets/structures/inn.png": {
        "glow": preload("res://assets/structures/inn-glow.png"), "glow_at": Vector2(-171, -125),
        "door": preload("res://assets/structures/inn-door-glow.png"), "door_at": Vector2(-120, -42),
    },
    "res://assets/structures/workshop.png": {
        "glow": preload("res://assets/structures/workshop-glow.png"), "glow_at": Vector2(-171, -95),
        "door": preload("res://assets/structures/workshop-door-glow.png"), "door_at": Vector2(-160, -37),
    },
    "res://assets/structures/mill.png": {
        "glow": preload("res://assets/structures/mill-glow.png"), "glow_at": Vector2(-93, -154),
        "door": preload("res://assets/structures/mill-door-glow.png"), "door_at": Vector2(29, -50),
    },
    "res://assets/structures/ironmaster_cottage.png": {
        "glow": preload("res://assets/structures/ironmaster_cottage-glow.png"), "glow_at": Vector2(-64, -48),
    },
    "res://assets/structures/house_west_small.png": {
        "glow": preload("res://assets/structures/house_west_small-glow.png"), "glow_at": Vector2(-80, -97),
        "door": preload("res://assets/structures/house_west_small-door-glow.png"), "door_at": Vector2(-186, -58),
    },
    "res://assets/structures/house_south_small.png": {
        "glow": preload("res://assets/structures/house_south_small-glow.png"), "glow_at": Vector2(-69, -97),
        "door": preload("res://assets/structures/house_south_small-door-glow.png"), "door_at": Vector2(3, -47),
    },
    "res://assets/structures/house_west_medium.png": {
        "glow": preload("res://assets/structures/house_west_medium-glow.png"), "glow_at": Vector2(-86, -87),
        "door": preload("res://assets/structures/house_west_medium-door-glow.png"), "door_at": Vector2(-190, -48),
    },
    "res://assets/structures/house_north_small.png": {
        "glow": preload("res://assets/structures/house_north_small-glow.png"), "glow_at": Vector2(-127, -98),
    },
    "res://assets/structures/bloomery.png": {
        "glow": preload("res://assets/structures/bloomery-glow.png"), "glow_at": Vector2(-254, -140),
        "haze": preload("res://assets/structures/bloomery-haze-glow.png"), "haze_at": Vector2(-229, -149),
    },
    # The cider mill (LLM-1561) has no door: a lantern in its open bay. Its light is
    # painted with the barn, by tools/structure-art/cider_mill.py.
    "res://assets/structures/cider-mill.png": {
        "glow": preload("res://assets/structures/cider-mill-glow.png"), "glow_at": Vector2(-239, -318),
    },
    # The sawmill (LLM-1528) is open in front: a lantern by the saw
    # (tools/structure-art/sawmill.py).
    "res://assets/structures/sawmill.png": {
        "glow": preload("res://assets/structures/sawmill-glow.png"), "glow_at": Vector2(-266, -290),
    },
}
## How much brighter than the row's energy: these lights are spread thin, and
## the panes must show their painted fire at full.
const ENERGY := 1.5
## The render layer (a CanvasItem's light_mask) of smoke that hangs before a lit
## building, and the lights that reach it as well as everything else. The
## building's own light does not: it is cut to the building's shape, and the cut
## would show on the smoke like a stencil. for_haze() lights the smoke instead.
const SMOKE_LAYER := 2
const REACHES_SMOKE := 1 | SMOKE_LAYER
const DOOR_COLOR := Color(1.0, 0.72, 0.45)


## The building light for a state drawn from `sheet`, or null when it has none.
static func for_sheet(sheet: String) -> PointLight2D:
    return _light(sheet, "glow")


## The light through the open front door of the building drawn from `sheet`.
static func for_door(sheet: String) -> PointLight2D:
    var light := _light(sheet, "door")
    if light != null:
        light.color = DOOR_COLOR
        light.energy = 0.0
    return light


## The light in the smoke before the building drawn from `sheet`, on that smoke
## only, or null when it has none.
static func for_haze(sheet: String) -> PointLight2D:
    var light := _light(sheet, "haze")
    if light != null:
        light.range_item_cull_mask = SMOKE_LAYER
    return light


static func _light(sheet: String, part: String) -> PointLight2D:
    var glow: Dictionary = GLOWS.get(sheet, {})
    if not glow.has(part):
        return null
    var light := PointLight2D.new()
    light.texture = glow[part]
    # A light's texture is centred on it.
    light.position = glow[part + "_at"] + light.texture.get_size() / 2.0
    return light
