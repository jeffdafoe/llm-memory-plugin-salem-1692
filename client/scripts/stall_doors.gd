extends RefCounted
## The keeper's door in a market stall's side, on the map (LLM-1189). The engine
## has a keeper inside on the door tile; the client draws them at the counter
## (the asset's stand tile). They walk between the two, and the door swings
## inward for them and shuts behind them, as in the stall's window (LLM-1179).
##
## A walk through a stall's door carries "doors" in its "walking" meta:
## [{stall, at (the door, world px), leaving}]. world.gd ticks this every frame.

## The door standing open, by the sheet of the stall it is in
## (tools/structure-art/stalls.py): STEPS frames of the swing for an open stall, then
## for a shut one, on a row for each condition of wear.
const ART := {
    "res://assets/structures/stall-wood.png": preload("res://assets/structures/stall-door-wood.png"),
    "res://assets/structures/stall-tiled.png": preload("res://assets/structures/stall-door-tiled.png"),
    "res://assets/structures/stall-fancy.png": preload("res://assets/structures/stall-door-fancy.png"),
    "res://assets/structures/stall-wood-smithy.png": preload("res://assets/structures/stall-door-wood-smithy.png"),
    "res://assets/structures/stall-tiled-smithy.png": preload("res://assets/structures/stall-door-tiled-smithy.png"),
    "res://assets/structures/stall-fancy-smithy.png": preload("res://assets/structures/stall-door-fancy-smithy.png"),
    "res://assets/structures/smithy.png": preload("res://assets/structures/smithy-door.png"),
}
const STEPS := 3
const FRAME := Vector2(32, 96)
## Where a frame lies in the stall's back picture, and the back picture of a
## shut stall: its column in the stall's sheet.
const AT := Vector2(112, 84)
## A sheet whose door lies elsewhere in its picture: [AT, FRAME] for it. The
## Smithy (LLM-1264) is turned, its frame wider (stalls.py SMITHY_DOOR_BOX).
const PLACES := {
    "res://assets/structures/smithy.png": [Vector2(128, 84), Vector2(32, 96)],
}
const SHUT_COLUMN := 3
const ART_NODE := "SideDoor"
## The door is open for anyone going through it within REACH world px of it, and
## swings in SWING seconds.
const REACH := 40.0
const SWING := 0.45
## The walk from the counter to the door is time the engine does not know of:
## they make it up by walking this much faster at most.
const CATCH_UP := 1.25
## Further from the door than this on arrival, they are put at the counter.
const NEAR := 96.0

var _world: Node2D
## How far open each door is, 0 to 1, while it is not shut.
var _swing := {}
## Stalls still drawn open until whoever left is out and the door has shut: what
## draws them as they are.
var _held := {}


func _init(world: Node2D) -> void:
    _world = world


## Where a stall's keeper stands and where its door is, world px, or {} for
## anything else (a stall is drawn in two layers), and once it is gone.
func _places(sid: String) -> Dictionary:
    var node = _world.placed_objects.get(sid)
    if not is_instance_valid(node) or not node.has_meta("back_layer"):
        return {}
    var stand = _world.inside_point(sid, "stand")
    var door = _world.inside_point(sid, "door")
    return {} if stand == null or door == null else {"stand": stand, "door": door}


## Whether someone is drawn inside a stall: past its door, toward its counter.
func _indoors(container: Node2D, places: Dictionary) -> bool:
    var stand: Vector2 = places["stand"]
    return container.position.distance_to(stand) < stand.distance_to(places["door"])


func _doors_of(container: Node2D) -> Array:
    var walk = container.get_meta("walking") if container.has_meta("walking") else null
    return walk.get("doors", []) if walk is Dictionary else []


## The way out for someone drawn inside a stall who sets off along `route` (world
## px, from the tile the engine has them on): {path, speed, door}, or {} for
## anyone else.
func way_out(container: Node2D, route: Array) -> Dictionary:
    var sids: Array = _doors_of(container).map(func(d): return d["stall"])
    if bool(container.get_meta("inside", false)):
        sids.append(str(container.get_meta("inside_structure_id", "")))
    for sid in sids:
        var places := _places(sid)
        if places.is_empty() or not _indoors(container, places):
            continue
        var door: Vector2 = places["door"]
        var extra: float = container.position.distance_to(door) + door.distance_to(route[0])
        var length := 0.0
        for i in range(1, route.size()):
            length += (route[i - 1] as Vector2).distance_to(route[i])
        return {"path": [door] + route, "door": {"stall": sid, "at": door, "leaving": true},
            "speed": minf(CATCH_UP, (length + extra) / length) if length > 0.0 else 1.0}
    return {}


## The way in for someone the engine has just put inside `sid`: the points they
## walk through to its counter. Empty when they are there already, came from too
## far off to walk it, or the place has no counter.
func way_in(container: Node2D, sid: String) -> Array:
    var places := _places(sid)
    if places.is_empty():
        return []
    if _indoors(container, places):
        return [] if container.position.distance_to(places["stand"]) < 1.0 else [places["stand"]]
    if container.position.distance_to(places["door"]) > NEAR:
        return []
    return [places["door"], places["stand"]]


## The stall door at a point (world px), as a walk carries it, or {}. Whoever is
## on a door's tile is inside: the engine goes by the tile
## (structureForActorTile).
func door_at(at: Vector2) -> Dictionary:
    for sid in _world.placed_objects:
        var places := _places(str(sid))
        if not places.is_empty() and at.distance_to(places["door"]) < 1.0:
            return {"stall": str(sid), "at": places["door"], "leaving": false}
    return {}


## Whether someone's walk to `end` sets out from inside a stall.
func leaving_for(container: Node2D, end: Vector2) -> bool:
    for d in _doors_of(container):
        if d["leaving"]:
            return container.get_meta("walking")["path"][-1] == end
    return false


## Whether someone is on foot by the door of the place whose inside they have
## just entered or left ("" for outdoors): their walk places them.
func on_foot(container: Node2D, inside_sid: String) -> bool:
    for d in _doors_of(container):
        if inside_sid == "" or d["stall"] == inside_sid:
            return true
    return false


## Keep a stall that has shut drawn open while its keeper is still on the way
## out; `redraw` draws it (called with its node) once the door has shut behind
## them. False when there is nothing to wait for.
func hold(node: Node2D, redraw: Callable) -> bool:
    var sid := str(node.get_meta("object_id", ""))
    _held.erase(sid)
    if not StallScenes.shut(Catalog.assets, node) or not (_swing.has(sid) or _someone_leaving(sid)):
        return false
    # Drawn shut already: nothing to keep open.
    if _drawn_shut(node):
        return false
    _held[sid] = redraw
    return true


func _someone_leaving(sid: String) -> bool:
    var places := _places(sid)
    if places.is_empty():
        return false
    for id in _world.placed_npcs:
        var container = _world.placed_npcs[id]
        if not is_instance_valid(container):
            continue
        for d in _doors_of(container):
            if d["stall"] == sid and d["leaving"] and _indoors(container, places):
                return true
    return false


func tick(delta: float) -> void:
    var wanted := {}
    for id in _world.placed_npcs:
        var container = _world.placed_npcs[id]
        if not is_instance_valid(container):
            continue
        for d in _doors_of(container):
            if container.position.distance_to(d["at"]) <= REACH:
                wanted[d["stall"]] = true
    for sid in wanted:
        if not _swing.has(sid):
            _swing[sid] = 0.0
            var stall = _world.placed_objects.get(sid)
            if is_instance_valid(stall):
                _world.play_sound_at("outhouse_door", stall.global_position)
    for sid in _swing.keys():
        _swing[sid] = move_toward(_swing[sid], 1.0 if wanted.has(sid) else 0.0, delta / SWING)
        if _swing[sid] <= 0.0 and not wanted.has(sid):
            _swing.erase(sid)
        var node = _world.placed_objects.get(sid)
        if is_instance_valid(node):
            draw(node)
    for sid in _held.keys():
        if _swing.has(sid) or _someone_leaving(sid):
            continue
        var redraw: Callable = _held[sid]
        _held.erase(sid)
        var node = _world.placed_objects.get(sid)
        if is_instance_valid(node):
            redraw.call(node)


## Draw a stall's door as far open as it is, over its back picture. world.gd
## calls it too when it draws that picture anew.
func draw(node: Node2D) -> void:
    var back := _back_of(node)
    if back == null:
        return
    var art: Sprite2D = back.get_node_or_null(ART_NODE)
    var swing: float = _swing.get(str(node.get_meta("object_id", "")), 0.0)
    var sheet_path := str(back.get_meta("sheet", ""))
    var sheet: Texture2D = ART.get(sheet_path)
    var place: Array = PLACES.get(sheet_path, [AT, FRAME])
    var frame: Vector2 = place[1]
    if swing <= 0.0 or sheet == null:
        if art != null:
            art.visible = false
        return
    var picture: Sprite2D = back.get_child(0)
    if art == null:
        art = Sprite2D.new()
        art.name = ART_NODE
        art.texture = sheet
        art.centered = false
        art.region_enabled = true
        art.scale = picture.scale
        art.position = picture.position + place[0] * picture.scale
        back.add_child(art)
    var region: Rect2 = (picture.texture as AtlasTexture).region
    var column := mini(int(swing * STEPS), STEPS - 1) + (STEPS if _drawn_shut(node) else 0)
    art.region_rect = Rect2(Vector2(column, region.position.y / region.size.y) * frame, frame)
    art.visible = true


func _back_of(node: Node2D) -> Node2D:
    var back = node.get_meta("back_layer") if node.has_meta("back_layer") else null
    return back if is_instance_valid(back) else null


## Whether a stall's picture is the shut one.
func _drawn_shut(node: Node2D) -> bool:
    var back := _back_of(node)
    if back == null:
        return true
    var region: Rect2 = ((back.get_child(0) as Sprite2D).texture as AtlasTexture).region
    return int(region.position.x / region.size.x) == SHUT_COLUMN
