extends SceneTree

## Headless regression harness for LLM-1269 — a fish school's fish roam its
## water. In play they swim all over the open water round the school's home
## and never onto the bank or another pond; the home's own picture shows only
## in the editor; a school on land keeps its picture and has no fish; a long
## river is leashed round the home; painting the terrain retakes the water;
## removing the school takes its fish.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/roaming_fish_test.gd
## Exits 0 when every check passes, 1 if any check fails.

# world.gd on the tree without its start-up (the village fetch).
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""
# Loaded once the autoloads are up (it reads VillageApi), not preloaded.
var RoamingFish: GDScript
const LAND := 2
const SHALLOW := 5
const STEP := 0.05

var _failures := 0
var _checks := 0
var _finished := false


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    RoamingFish = load("res://scripts/roaming_fish.gd")
    _test_rows()
    _test_pond()
    _test_land()
    _test_river()
    _finished = true
    _check("ran to completion", _finished)
    print("\n[roaming_fish_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[roaming_fish_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, ok: bool) -> void:
    _checks += 1
    if not ok:
        _failures += 1
        print("  FAIL: ", label)


func _tile() -> float:
    return float(root.get_node("VillageApi").tile_size)


## A world whose map is land with the given water rectangles [x0, y0, x1, y1]
## (inclusive tiles).
func _world(width: int, height: int, ponds: Array) -> Node2D:
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    var world: Node2D = quiet.new()
    root.add_child(world)
    var map: Array = []
    for y in height:
        var row: Array = []
        for x in width:
            var t := LAND
            for p in ponds:
                if x >= p[0] and x <= p[2] and y >= p[1] and y <= p[3]:
                    t = SHALLOW
            row.append(t)
        map.append(row)
    world.map_data = map
    world.map_width = width
    world.map_height = height
    world.pad_x = 0
    world.pad_y = 0
    world.objects_node = Node2D.new()
    world.add_child(world.objects_node)
    return world


## A placed school at a tile, with its home picture.
func _school(world: Node2D, id: String, kind: String, tile: Vector2i) -> Node2D:
    var node := Node2D.new()
    node.set_meta("object_id", id)
    node.set_meta("asset_id", kind)
    node.position = (Vector2(tile) + Vector2(0.5, 0.5)) * _tile()
    node.add_child(Sprite2D.new())
    world.objects_node.add_child(node)
    world.roaming_fish.placed(node)
    return node


func _tile_of(pos: Vector2) -> Vector2i:
    return Vector2i((pos / _tile()).floor())


func _test_rows() -> void:
    _check("heading 0 straight is row 1", RoamingFish.row_for(0.0, 0) == 1)
    _check("a hair under heading 0 is still row 1", RoamingFish.row_for(TAU - 0.01, 0) == 1)
    _check("heading +y bent toward larger is row 14", RoamingFish.row_for(PI / 2.0, 1) == 14)
    _check("heading -x bent toward smaller is row 24", RoamingFish.row_for(PI, -1) == 24)


func _test_pond() -> void:
    # Pond A: tiles 2..9 x 2..8, so its open water (water on all eight sides)
    # is 3..8 x 3..7. Pond B lies apart from it.
    var world := _world(24, 20, [[2, 2, 9, 8], [14, 12, 19, 17]])
    var fish = world.roaming_fish
    var school := _school(world, "a", RoamingFish.SHINERS, Vector2i(5, 5))
    var other := _school(world, "x", "not-a-school", Vector2i(4, 4))
    fish.tick(STEP)
    var open := {}
    for y in range(3, 8):
        for x in range(3, 9):
            open[Vector2i(x, y)] = true
    var water: Array = fish.water_of("a")
    var same := water.size() == open.size()
    for t in water:
        same = same and open.has(t)
    _check("the school swims the pond's open water", same)
    _check("five shiners", fish.fish_of("a").size() == 5)
    _check("not a school: no fish", fish.fish_of("x").is_empty())
    _check("the home picture is hidden in play", not school.get_child(0).visible)
    _check("another object's picture is untouched", other.get_child(0).visible)
    _check("hover and click pass through the home in play", fish.hides(school))
    _check("but not through another object", not fish.hides(other))
    var sprite: AnimatedSprite2D = fish.fish_of("a")[0].sprite
    _check("a fish draws under bridge decks", sprite.z_index == RoamingFish.UNDER_BRIDGE_Z)
    _check("a fish is drawn in the world", sprite.get_parent() == world.objects_node)

    var visited := {}
    var strayed := 0
    var moved := 0.0
    var last: Vector2 = fish.fish_of("a")[0].pos
    for step in 4000:
        fish.tick(STEP)
        for f in fish.fish_of("a"):
            var t := _tile_of(f.pos)
            visited[t] = true
            if not open.has(t):
                strayed += 1
            if f.sprite.position != f.pos.round():
                strayed += 1
        moved += last.distance_to(fish.fish_of("a")[0].pos)
        last = fish.fish_of("a")[0].pos
    _check("no fish leaves the open water (%d strays)" % strayed, strayed == 0)
    _check("the school covers most of its pond (%d of %d tiles)" % [visited.size(), open.size()],
        visited.size() >= int(open.size() * 0.7))
    _check("the leader swims a fair way (%.0f px)" % moved, moved > 600.0)

    fish.editing = true
    fish.tick(STEP)
    _check("the home picture shows in the editor", school.get_child(0).visible)
    _check("the fish swim on in the editor", fish.fish_of("a").size() == 5)
    _check("the editor can pick the home", not fish.hides(school))
    fish.editing = false

    # Fill the pond's east half with land: the fish start again in what is left.
    for y in range(2, 9):
        for x in range(6, 10):
            world.paint_terrain(x, y, LAND)
    fish.tick(STEP)
    var inside := true
    for f in fish.fish_of("a"):
        var t := _tile_of(f.pos)
        inside = inside and t.x >= 3 and t.x <= 4 and t.y >= 3 and t.y <= 7
    _check("after the bank moves, every fish is in the water left", inside)

    # Drag the home to pond B: the school takes that water.
    school.position = (Vector2(16, 14) + Vector2(0.5, 0.5)) * _tile()
    fish.tick(STEP)
    var in_b := true
    for f in fish.fish_of("a"):
        var t := _tile_of(f.pos)
        in_b = in_b and t.x >= 15 and t.x <= 18 and t.y >= 13 and t.y <= 16
    _check("a school dragged to another pond swims there", in_b)

    var sprites: Array = []
    for f in fish.fish_of("a"):
        sprites.append(f.sprite)
    school.free()
    fish.tick(STEP)
    var gone: bool = fish.fish_of("a").is_empty()
    for s in sprites:
        gone = gone and (not is_instance_valid(s) or s.is_queued_for_deletion())
    _check("a removed school takes its fish", gone)
    world.free()


func _test_land() -> void:
    var world := _world(12, 12, [[8, 8, 10, 10]])
    var fish = world.roaming_fish
    var school := _school(world, "dry", RoamingFish.PERCH, Vector2i(2, 2))
    for step in 5:
        fish.tick(STEP)
    _check("a school on land has no fish", fish.fish_of("dry").is_empty())
    _check("a school on land keeps its picture", school.get_child(0).visible)
    _check("a school on land answers hover", not fish.hides(school))
    # A narrow ditch (one tile wide) has no open water: its every tile lends.
    var ditch := _world(12, 12, [[1, 5, 10, 5]])
    var trout := _school(ditch, "ditch", RoamingFish.BROOK_TROUT, Vector2i(4, 5))
    ditch.roaming_fish.tick(STEP)
    _check("a one-tile ditch is swum all along", ditch.roaming_fish.water_of("ditch").size() == 10)
    _check("one brook trout", ditch.roaming_fish.fish_of("ditch").size() == 1)
    world.free()
    ditch.free()


func _test_river() -> void:
    # A river 4 tiles wide right across a wide map.
    var world := _world(80, 10, [[0, 2, 79, 7]])
    var fish = world.roaming_fish
    _school(world, "r", RoamingFish.PERCH, Vector2i(40, 4))
    fish.tick(STEP)
    var leashed := true
    for t in fish.water_of("r"):
        leashed = leashed and absi(t.x - 40) <= RoamingFish.LEASH_TILES
    _check("a river school keeps to its stretch", leashed and not fish.water_of("r").is_empty())
    world.free()
