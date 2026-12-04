extends RefCounted
## A villager for the suites: a sprite payload on our own rig in plain clothes,
## and its sheets, loaded from the package.

const LAYERS := "res://assets/characters/layers/"
const BODY := LAYERS + "body.png"


## A sprite payload wearing the named pieces (SalemRig.LAYERS) over the body.
static func sprite(pieces: Array = []) -> Dictionary:
    var layers: Array = [{"sheet": BODY, "ramps": {"skin": 0}}]
    for piece in pieces:
        layers.append({"sheet": LAYERS + str(piece) + ".png", "ramps": {}})
    return {
        "id": "s1", "name": "Villager", "sheet": BODY, "rig": SalemRig.RIG,
        "frame_width": SalemRig.CELL_SIZE, "frame_height": SalemRig.CELL_SIZE, "render_scale": 1.0,
        "layers": layers, "animations": [],
    }


## Every sheet a payload needs, by path.
static func sheets(sprite_data: Dictionary = sprite()) -> Dictionary:
    var out := {}
    for path in FarmerDoll.sheet_paths(sprite_data):
        out[path] = load(path)
    return out
