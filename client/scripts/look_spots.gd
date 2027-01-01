class_name LookSpots
## Where a player presses, and stands, to look closely at a thing (LLM-1563). A
## placed object can be looked at when the engine says so (`look` in the object
## list), and a road sign, to read it (LLM-1628). The window is look_panel.gd;
## main.gd joins the two. The corn, its crib and the watch hut are pressed in the same way,
## to keep watch (LLM-1623, watch_request.gd).
##
## Nothing shows that a thing can be looked at, neither a mark on the map nor the
## pointer over it: a player finds it out of curiosity. (A road sign shows its name,
## as each named thing does.)

## How near the thing's own tile, and the tile where its visitors stand, the player
## reads it, in king's moves: the engine's lookReach and lookPinReach (sim/look.go).
const REACH := 2
const PIN_REACH := 1

## World px round what is drawn of it that still count as a press on it.
const EDGE := 2.0
## A finger wants this much of the screen, in design px; but a small thing takes no
## more than EDGE_TOUCH_MAX round it, as the ground beside it is for walking.
const FINGER := 48.0
const FINGER_PHONE := 80.0
const EDGE_TOUCH_MAX := 12.0

## Texture region -> its solid part, in texture px. Finding it reads the pixels.
static var _solid: Dictionary = {}


static func can_look(node: Node2D) -> bool:
    return bool(node.get_meta("look", false)) or is_sign(node) or is_watch(node)


## A signpost that leads to another village. What it says is in its `sign`, which an
## ordinary object does not have.
static func is_sign(node: Node2D) -> bool:
    return node.has_meta("sign") and node.get_meta("sign") is Dictionary


## A thing at which the night watch begins (world.gd, _place_object).
static func is_watch(node: Node2D) -> bool:
    return bool(node.get_meta("night_watch", false))


## Whether an asset is such a thing: the catalog says so, by a tag on its states.
static func is_watch_asset(asset: Dictionary) -> bool:
    for state in asset.get("states", []):
        var tags = state.get("tags", [])
        if tags is Array and tags.has("night-watch"):
            return true
    return false


## Whether the character stands near enough to read it.
static func near(pc: Node2D, node: Node2D) -> bool:
    var tile := StallScenes.standing_tile(pc)
    var at := Vector2i(int(floor(node.position.x / StallScenes.TILE)), int(floor(node.position.y / StallScenes.TILE)))
    var pin := StallScenes.pin_tile(node)
    return maxi(absi(tile.x - at.x), absi(tile.y - at.y)) <= REACH or maxi(absi(tile.x - pin.x), absi(tile.y - pin.y)) <= PIN_REACH


## Where it is drawn, in world px, without its frame's empty margin and its shadow.
static func drawn_rect(texture: Texture2D, frame: Rect2) -> Rect2:
    var solid := solid_part(texture)
    var scale := frame.size / texture.get_size()
    return Rect2(frame.position + solid.position * scale, solid.size * scale)


## Where a press lands on it, in world px. frame is where its whole picture is
## drawn, zoom the camera's. Its frame alone will not do: a small stone's is three
## times as wide as the stone.
static func press_rect(texture: Texture2D, frame: Rect2, zoom: float, touch: bool, phone: bool) -> Rect2:
    var rect := drawn_rect(texture, frame)
    if not touch:
        return rect.grow(EDGE)
    var want := (FINGER_PHONE if phone else FINGER) / maxf(zoom, 0.01)
    return rect.grow_individual(_edge(want, rect.size.x), _edge(want, rect.size.y), _edge(want, rect.size.x), _edge(want, rect.size.y))


static func _edge(want: float, have: float) -> float:
    return clampf((want - have) / 2.0, EDGE, EDGE_TOUCH_MAX)


## The box round a picture's solid pixels: its cast shadow is not the thing.
static func solid_part(texture: Texture2D) -> Rect2:
    var whole := Rect2(Vector2.ZERO, texture.get_size())
    var key = texture
    if texture is AtlasTexture:
        key = [texture.atlas, texture.region]
    if _solid.has(key):
        return _solid[key]
    var image := texture.get_image()
    if image == null:
        return whole
    if image.is_compressed():
        image.decompress()
    var low := Vector2i(image.get_width(), image.get_height())
    var high := Vector2i(-1, -1)
    for y in image.get_height():
        for x in image.get_width():
            if image.get_pixel(x, y).a > 0.6:
                low = Vector2i(mini(low.x, x), mini(low.y, y))
                high = Vector2i(maxi(high.x, x), maxi(high.y, y))
    var rect := whole if high.x < 0 else Rect2(low, high - low + Vector2i.ONE)
    _solid[key] = rect
    return rect
