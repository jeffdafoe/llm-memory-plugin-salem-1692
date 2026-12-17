extends RefCounted
## A building's front door on the map (LLM-1225): the Tavern's and the Inn's
## (LLM-1241) swing inward for whoever goes in or comes out and shut behind
## them, as does House West (Small)'s (LLM-1259); the Workshop's barn doors (LLM-1246)
## swing out, and stand open while its keeper is in. The engine has them
## on the door tile (the asset's door offset) as they pass; nothing here moves
## anyone.
##
## The door is open while anyone shown whose walk ends or starts on the door
## tile is within REACH of it (a walk past the door leaves it shut), and for
## HOLD seconds after someone goes in or comes out (passed(),
## from world.gd's inside change): a villager who steps in is hidden on the door
## tile at once, and one who comes out shows there before their walk starts.
## A door with `keeper_holds` is also open the whole time the building's keeper
## (a villager whose work_structure_id is it) is inside: Lewis at work in his
## shop has the doors thrown back.
##
## A building with a `wheel` (the Mill's water wheel, LLM-1258) has it drawn
## over its picture always (the building's own frames have no wheel): it turns
## at WHEEL_RUN steps a second with the sluice gate up while the keeper is in,
## and at WHEEL_LEAK, the gate shut but leaking, while they are out, easing
## between the two. Its sheet's rows, down: the gate up then shut, by day,
## then the same lit. The Mill's room turns its gearing with it (wheel_step).
## While the building is lit, its open door throws light on the ground before it,
## brighter as it swings wider (LLM-1343, window_light.gd). The door, the wheel
## and that light come up and go down with the building's windows (LLM-1350,
## light_ramps.gd).
## world.gd registers each placed building (placed()), ticks this every frame,
## and calls draw() when it draws a building anew.

## The Tavern (migration LLM-1224-tavern-building) and its door sheet
## (tools/structure-art/tavern.py build_door_sheet): TAVERN_DOOR_STEPS frames of the
## swing across, the day look then the lit one down, each a box over the
## doorway that lies TAVERN_DOOR_AT world px from the anchor. tavern.py --check
## reads these three lines.
const TAVERN := "c0931ece-b4ae-4e51-9ba8-a095b7687300"
const TAVERN_DOOR_AT := Vector2(14, -40)
const TAVERN_DOOR_FRAME := Vector2(26, 80)
const TAVERN_DOOR_STEPS := 3
## The Inn (migration LLM-1241-inn-building) and its door sheet, the same way
## (tools/structure-art/inn.py build_door_sheet); inn.py --check reads these
## four lines.
const INN := "cc041321-f924-4204-ad41-0e6688cafb0e"
const INN_DOOR_AT := Vector2(-30, -42)
const INN_DOOR_FRAME := Vector2(26, 70)
const INN_DOOR_STEPS := 3
## The Workshop (migration LLM-1246-workshop-building) and its barn doors'
## sheet (tools/structure-art/workshop.py build_door_sheet), the same way;
## workshop.py --check reads these four lines.
const WORKSHOP := "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"
const WORKSHOP_DOOR_AT := Vector2(-64, -44)
const WORKSHOP_DOOR_FRAME := Vector2(78, 78)
const WORKSHOP_DOOR_STEPS := 3
## The Mill (migration LLM-1258-mill-building), its door sheet and its wheel
## sheet (tools/structure-art/mill.py build_door_sheet, build_wheel_sheet):
## MILL_WHEEL_STEPS steps of the wheel's turn from one arm to the next across,
## four rows down, each a box that lies MILL_WHEEL_AT world px from the anchor.
## mill.py --check reads these seven lines.
const MILL := "1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61"
const MILL_DOOR_AT := Vector2(22, -57)
const MILL_DOOR_FRAME := Vector2(38, 70)
const MILL_DOOR_STEPS := 3
const MILL_WHEEL_AT := Vector2(-134, -65)
const MILL_WHEEL_FRAME := Vector2(102, 126)
const MILL_WHEEL_STEPS := 16
## House West (Small) (migrations LLM-1259-house-west-small, LLM-1273-house-west-wider), the small homes
## whose door is in the west gable end, and its door sheet (tools/structure-art/house.py
## build_door_sheet), the same way; house.py --check reads these four lines.
const HOUSE_WEST_SMALL := "247ac978-d75a-44c9-8287-4aa6c0840d8d"
const HOUSE_WEST_SMALL_DOOR_AT := Vector2(-56, -59)
const HOUSE_WEST_SMALL_DOOR_FRAME := Vector2(16, 72)
const HOUSE_WEST_SMALL_DOOR_STEPS := 3
## House South (Small) (migration LLM-1275-house-south-small), the small homes
## whose door is in the long south wall, painted by the same house.py; its
## --check reads these four lines too.
const HOUSE_SOUTH_SMALL := "f77dcbcb-e869-4ede-80c6-62abb5726fdf"
const HOUSE_SOUTH_SMALL_DOOR_AT := Vector2(16, -47)
const HOUSE_SOUTH_SMALL_DOOR_FRAME := Vector2(26, 66)
const HOUSE_SOUTH_SMALL_DOOR_STEPS := 3
## House West (Medium) (migration LLM-1278-house-west-medium), the medium homes,
## their door in the west gable end too, painted by the same house.py; its
## --check reads these four lines too.
const HOUSE_WEST_MEDIUM := "79a9bd4f-71fe-4ab8-8898-542de79f870c"
const HOUSE_WEST_MEDIUM_DOOR_AT := Vector2(-65, -49)
const HOUSE_WEST_MEDIUM_DOOR_FRAME := Vector2(20, 72)
const HOUSE_WEST_MEDIUM_DOOR_STEPS := 3
## The Meeting House (migration LLM-1303-meeting-house-building), its double door
## in the middle of the front, and its door sheet (tools/structure-art/meeting_house.py
## build_door_sheet), the same way; meeting_house.py --check reads these four lines.
const MEETING_HOUSE := "ff72e4d7-9e03-4405-81ab-1304fbd4549e"
const MEETING_HOUSE_DOOR_AT := Vector2(-47, -39)
const MEETING_HOUSE_DOOR_FRAME := Vector2(52, 90)
const MEETING_HOUSE_DOOR_STEPS := 3
const DOORS := {
    TAVERN: {"art": preload("res://assets/structures/tavern-door.png"), "sheet": "res://assets/structures/tavern.png", "at": TAVERN_DOOR_AT,
        "frame": TAVERN_DOOR_FRAME, "steps": TAVERN_DOOR_STEPS},
    INN: {"art": preload("res://assets/structures/inn-door.png"), "sheet": "res://assets/structures/inn.png", "at": INN_DOOR_AT,
        "frame": INN_DOOR_FRAME, "steps": INN_DOOR_STEPS},
    WORKSHOP: {"art": preload("res://assets/structures/workshop-door.png"), "sheet": "res://assets/structures/workshop.png", "at": WORKSHOP_DOOR_AT,
        "frame": WORKSHOP_DOOR_FRAME, "steps": WORKSHOP_DOOR_STEPS, "keeper_holds": true},
    MILL: {"art": preload("res://assets/structures/mill-door.png"), "sheet": "res://assets/structures/mill.png", "at": MILL_DOOR_AT,
        "frame": MILL_DOOR_FRAME, "steps": MILL_DOOR_STEPS,
        "wheel": {"art": preload("res://assets/structures/mill-wheel.png"), "at": MILL_WHEEL_AT,
            "frame": MILL_WHEEL_FRAME, "steps": MILL_WHEEL_STEPS}},
    HOUSE_WEST_SMALL: {"art": preload("res://assets/structures/house_west_small-door.png"), "sheet": "res://assets/structures/house_west_small.png", "at": HOUSE_WEST_SMALL_DOOR_AT,
        "frame": HOUSE_WEST_SMALL_DOOR_FRAME, "steps": HOUSE_WEST_SMALL_DOOR_STEPS},
    HOUSE_SOUTH_SMALL: {"art": preload("res://assets/structures/house_south_small-door.png"), "sheet": "res://assets/structures/house_south_small.png", "at": HOUSE_SOUTH_SMALL_DOOR_AT,
        "frame": HOUSE_SOUTH_SMALL_DOOR_FRAME, "steps": HOUSE_SOUTH_SMALL_DOOR_STEPS},
    HOUSE_WEST_MEDIUM: {"art": preload("res://assets/structures/house_west_medium-door.png"), "sheet": "res://assets/structures/house_west_medium.png", "at": HOUSE_WEST_MEDIUM_DOOR_AT,
        "frame": HOUSE_WEST_MEDIUM_DOOR_FRAME, "steps": HOUSE_WEST_MEDIUM_DOOR_STEPS},
    MEETING_HOUSE: {"art": preload("res://assets/structures/meeting_house-door.png"), "sheet": "res://assets/structures/meeting_house.png", "at": MEETING_HOUSE_DOOR_AT,
        "frame": MEETING_HOUSE_DOOR_FRAME, "steps": MEETING_HOUSE_DOOR_STEPS},
}
## A Node2D holds the door's sprite: redrawing a building frees its Sprite2D
## children, and the holder must outlive that.
const ART_NODE := "FrontDoor"
const WindowLight := preload("res://scripts/window_light.gd")
const WHEEL_NODE := "Wheel"
## The wheel's pace, steps of its sheet a second: driven (MILL_WHEEL_STEPS
## steps are an eighth of a turn, so 12 is about five and a half turns a
## minute), and with the gate shut, the leak barely moving it. It eases from
## one to the other at WHEEL_EASE steps a second, every second.
const WHEEL_RUN := 12.0
const WHEEL_LEAK := 0.6
const WHEEL_EASE := 6.0
const TILE := 32.0
const REACH := 48.0
const SWING := 0.45
const HOLD := 1.2

var _world: Node2D
## Placed buildings with a door, by object id -> their node.
var _buildings := {}
## How far open each door is, 0 to 1, while it is not shut.
var _swing := {}
## Seconds each door stays open for someone who has just gone through.
var _hold := {}
## Each wheel's place in its sheet's cycle (steps, fractional) and its pace.
var _wheel_at := {}
var _wheel_pace := {}


func _init(world: Node2D) -> void:
    _world = world


## The door a placed building's asset has, or {}.
static func door_of(asset_id: String) -> Dictionary:
    return DOORS.get(asset_id, {})


## A building was placed: keep it if it has a door. A new node under an id
## already kept (a resync, a redraw from scratch) starts shut: the old one's
## swing and hold go with it, as does the id if the new one has no door.
func placed(node: Node2D) -> void:
    var sid := str(node.get_meta("object_id", ""))
    if _buildings.get(sid) != node:
        _swing.erase(sid)
        _hold.erase(sid)
        _wheel_at.erase(sid)
        _wheel_pace.erase(sid)
    if door_of(str(node.get_meta("asset_id", ""))).is_empty():
        _buildings.erase(sid)
    else:
        _buildings[sid] = node


## Someone went in or came out of `sid` ("" or a building with no door: no-op).
func passed(sid: String) -> void:
    if _buildings.has(sid):
        _hold[sid] = HOLD


## Where a building's door tile's centre is, world px: its anchor tile plus the
## asset's door offset.
func door_point(node: Node2D) -> Vector2:
    var asset: Dictionary = Catalog.assets.get(str(node.get_meta("asset_id", "")), {})
    var off := Vector2(float(asset.get("door_offset_x", 0)), float(asset.get("door_offset_y", 0)))
    var tile := (node.position / TILE).floor() + off
    return tile * TILE + Vector2(TILE, TILE) / 2.0


## How far open the door of `sid` is, 0 (shut) to 1.
func swing_of(sid: String) -> float:
    return _swing.get(sid, 0.0)


func tick(delta: float) -> void:
    for sid in _buildings.keys():
        if not is_instance_valid(_buildings[sid]):
            _buildings.erase(sid)
            _swing.erase(sid)
            _hold.erase(sid)
            _wheel_at.erase(sid)
            _wheel_pace.erase(sid)
    var wanted := {}
    for sid in _hold.keys():
        _hold[sid] -= delta
        if _hold[sid] > 0.0:
            wanted[sid] = true
        else:
            _hold.erase(sid)
    for sid in _buildings:
        if wanted.has(sid):
            continue
        if door_of(str(_buildings[sid].get_meta("asset_id", ""))).get("keeper_holds", false) and _keeper_in(sid):
            wanted[sid] = true
            continue
        var at := door_point(_buildings[sid])
        for id in _world.placed_npcs:
            var person = _world.placed_npcs[id]
            if is_instance_valid(person) and person.visible and _through(person, at) \
                    and person.position.distance_to(at) <= REACH:
                wanted[sid] = true
                break
    for sid in wanted:
        if not _swing.has(sid):
            _swing[sid] = 0.0
            _world.play_sound_at("outhouse_door", door_point(_buildings[sid]))
    for sid in _swing.keys():
        _swing[sid] = move_toward(_swing[sid], 1.0 if wanted.has(sid) else 0.0, delta / SWING)
        if _swing[sid] <= 0.0 and not wanted.has(sid):
            _swing.erase(sid)
        draw(_buildings[sid])
    for sid in _buildings:
        var wheel: Dictionary = door_of(str(_buildings[sid].get_meta("asset_id", ""))).get("wheel", {})
        if wheel.is_empty():
            continue
        # A wheel first seen starts at the pace it should have, so one that
        # comes into view while Joseph is in is already turning.
        var driven := _keeper_in(sid)
        var want := WHEEL_RUN if driven else WHEEL_LEAK
        var pace: float = move_toward(_wheel_pace.get(sid, want), want, WHEEL_EASE * delta)
        _wheel_pace[sid] = pace
        _wheel_at[sid] = fmod(_wheel_at.get(sid, 0.0) + pace * delta, float(wheel["steps"]))
        _draw_wheel(_buildings[sid], wheel, driven)


## Which step of its cycle the wheel of `sid` is at, 0 to `steps` - 1 (a
## building without one, or not yet ticked: 0). The Mill's room turns its
## gearing to it, `steps` being its own strip's frames.
func wheel_step(sid: String, steps: int) -> int:
    var wheel: Dictionary = {}
    if _buildings.has(sid) and is_instance_valid(_buildings[sid]):
        wheel = door_of(str(_buildings[sid].get_meta("asset_id", ""))).get("wheel", {})
    if wheel.is_empty() or steps <= 0:
        return 0
    return int(_wheel_at.get(sid, 0.0) / float(wheel["steps"]) * steps) % steps


## Whether the door of `sid` stands open for its keeper being in (a door with
## `keeper_holds`): the room's own near door (interior_panel.gd) stays open
## with it and makes no sound (LLM-1293).
func keeper_holds_open(sid: String) -> bool:
    if not _buildings.has(sid) or not is_instance_valid(_buildings[sid]):
        return false
    return door_of(str(_buildings[sid].get_meta("asset_id", ""))).get("keeper_holds", false) and _keeper_in(sid)


## Whether the keeper of `sid` (a villager who works there) is inside it.
func _keeper_in(sid: String) -> bool:
    for id in _world.placed_npcs:
        var person = _world.placed_npcs[id]
        if is_instance_valid(person) and bool(person.get_meta("inside", false))                 and str(person.get_meta("inside_structure_id", "")) == sid                 and str(person.get_meta("work_structure_id", "")) == sid:
            return true
    return false


## Whether someone is on a walk in or out by the door at `at`: it ends there,
## or set out from there.
func _through(person: Node2D, at: Vector2) -> bool:
    var walk = person.get_meta("walking") if person.has_meta("walking") else null
    if not (walk is Dictionary):
        return false
    var path: Array = walk.get("path", [])
    var start = walk.get("start_pos", null)
    return (not path.is_empty() and (path[-1] as Vector2).distance_to(at) < 1.0) \
        or (start is Vector2 and (start as Vector2).distance_to(at) < 1.0)


## Draw a building's door as far open as it is, as lit as the building
## (light_ramps.gd), over its picture. world.gd calls it too when it draws the building
## anew, which puts the picture back on top.
func draw(node: Node2D) -> void:
    var door := door_of(str(node.get_meta("asset_id", "")))
    if door.is_empty():
        return
    if door.has("wheel"):
        _draw_wheel(node, door["wheel"], _keeper_in(str(node.get_meta("object_id", ""))))
    var holder: Node2D = node.get_node_or_null(ART_NODE)
    var swing: float = _swing.get(str(node.get_meta("object_id", "")), 0.0)
    if swing <= 0.0:
        if holder != null:
            holder.visible = false
        return
    if holder == null:
        holder = Node2D.new()
        holder.name = ART_NODE
        var art := Sprite2D.new()
        art.texture = door["art"]
        art.centered = false
        art.region_enabled = true
        art.position = door["at"]
        holder.add_child(art)
        var glow := WindowLight.for_door(door["sheet"])
        if glow != null:
            holder.add_child(glow)
        node.add_child(holder)
    # Over the building's picture, whichever was drawn last.
    node.move_child(holder, -1)
    var frame: Vector2 = door["frame"]
    var column := mini(int(swing * door["steps"]), door["steps"] - 1)
    var art: Sprite2D = holder.get_child(0)
    art.region_rect = Rect2(Vector2(column, 0) * frame, frame)
    # The lit look is the sheet's second row.
    var lit: float = _world.light_ramps.level(node)
    _world.light_ramps.paint(art, Vector2(0, frame.y / art.texture.get_height()), lit)
    if holder.get_child_count() > 1:
        var light := holder.get_child(1) as PointLight2D
        light.enabled = lit > 0.0
        light.energy = WindowLight.ENERGY * swing * lit
    holder.visible = true


## Draw a building's wheel at its step, in the row for its gate (up when
## `driven`: its keeper is in), as lit as the building, over its picture (in its
## own holder, as the door's).
func _draw_wheel(node: Node2D, wheel: Dictionary, driven: bool) -> void:
    var holder: Node2D = node.get_node_or_null(WHEEL_NODE)
    if holder == null:
        holder = Node2D.new()
        holder.name = WHEEL_NODE
        var art := Sprite2D.new()
        art.texture = wheel["art"]
        art.centered = false
        art.region_enabled = true
        art.position = wheel["at"]
        holder.add_child(art)
        node.add_child(holder)
    # Over the building's picture: a redraw puts a new picture on top.
    if holder.get_index() < node.get_child_count() - 1:
        node.move_child(holder, -1)
    var sid := str(node.get_meta("object_id", ""))
    var frame: Vector2 = wheel["frame"]
    var column := int(_wheel_at.get(sid, 0.0)) % int(wheel["steps"])
    var art: Sprite2D = holder.get_child(0)
    art.region_rect = Rect2(Vector2(column, 0 if driven else 1) * frame, frame)
    # The lit look is two rows down.
    _world.light_ramps.paint(art, Vector2(0, 2.0 * frame.y / art.texture.get_height()), _world.light_ramps.level(node))
