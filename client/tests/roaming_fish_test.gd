extends SceneTree

## Headless regression harness for LLM-1269 — a fish school's fish roam its
## water. In play they swim all over the water round the school's home and
## never onto land or into another pond, and head only for open water; they
## pass through a narrow bent neck into a second basin; the home's own picture
## shows only in the editor, and a picture hidden for another reason stays
## hidden; a school on land keeps its picture and has no fish, unless it is on
## the bank; a long river is leashed round the home; painting the terrain
## retakes the water, dry and wet again; a frame hitch crosses no land, nor
## does a short move across a dry corner; the editor's save replacing the
## echo under the same id keeps one set of fish; removing the school takes
## its fish.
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
const LAND := 2
const SHALLOW := 5
const STEP := 0.05

# Loaded once the autoloads are up (it reads VillageApi), not preloaded.
var RoamingFish: GDScript
var _failures := 0
var _checks := 0
var _finished := false


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    RoamingFish = load("res://scripts/roaming_fish.gd")
    _test_rows()
    _test_pond()
    _test_neck()
    _test_dry_and_wet()
    _test_land()
    _test_river()
    _test_redraw()
    _test_corner()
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
    world.roaming_fish.seed_choices(1269)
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


func _is_water(world: Node2D, pos: Vector2) -> bool:
    return world.terrain_at(pos) == SHALLOW


func _rect(x0: int, y0: int, x1: int, y1: int) -> Dictionary:
    var out := {}
    for y in range(y0, y1 + 1):
        for x in range(x0, x1 + 1):
            out[Vector2i(x, y)] = true
    return out


func _same(tiles: Array, want: Dictionary) -> bool:
    if tiles.size() != want.size():
        return false
    for t in tiles:
        if not want.has(t):
            return false
    return true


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
    # A second picture another part of the client has hidden.
    var kept_hidden := Sprite2D.new()
    kept_hidden.visible = false
    school.add_child(kept_hidden)
    var other := _school(world, "x", "not-a-school", Vector2i(4, 4))
    fish.tick(STEP)
    var open := _rect(3, 3, 8, 7)
    _check("the school's water is pond A", _same(fish.water_of("a"), _rect(2, 2, 9, 8)))
    _check("it heads for pond A's open water", _same(fish.open_of("a"), open))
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
    var off_open := 0
    var moved := 0.0
    var last: Vector2 = fish.fish_of("a")[0].pos
    for step in 4000:
        fish.tick(STEP)
        for f in fish.fish_of("a"):
            visited[_tile_of(f.pos)] = true
            if not _is_water(world, f.pos) or _tile_of(f.pos).x > 9:
                strayed += 1
            if f.sprite.position != f.pos.round():
                strayed += 1
        var leader: Dictionary = fish.fish_of("a")[0]
        if not open.has(_tile_of(leader.target)):
            off_open += 1
        moved += last.distance_to(leader.pos)
        last = leader.pos
    _check("no fish leaves pond A's water (%d strays)" % strayed, strayed == 0)
    _check("the leader only heads for open water", off_open == 0)
    var covered := 0
    for t in open:
        if visited.has(t):
            covered += 1
    _check("the school covers most of its pond (%d of %d open tiles)" % [covered, open.size()],
        covered >= int(open.size() * 0.7))
    _check("the leader swims a fair way (%.0f px)" % moved, moved > 600.0)

    fish.editing = true
    fish.tick(STEP)
    _check("the home picture shows in the editor", school.get_child(0).visible)
    _check("a picture hidden elsewhere stays hidden in the editor", not kept_hidden.visible)
    _check("the fish swim on in the editor", fish.fish_of("a").size() == 5)
    _check("the editor can pick the home", not fish.hides(school))
    fish.editing = false
    fish.tick(STEP)
    _check("back in play the home picture hides again", not school.get_child(0).visible)
    fish.editing = true
    fish.tick(STEP)
    _check("and that other picture is still hidden", not kept_hidden.visible)
    fish.editing = false

    # A frame hitch: a whole second in one tick moves no fish onto land.
    var dry := 0
    for n in 40:
        fish.tick(1.0)
        for f in fish.fish_of("a"):
            if not _is_water(world, f.pos):
                dry += 1
    _check("a frame hitch crosses no land (%d dry)" % dry, dry == 0)

    # Fill the pond's east half with land: the fish start again in what is left.
    for y in range(2, 9):
        for x in range(6, 10):
            world.paint_terrain(x, y, LAND)
    fish.tick(STEP)
    var inside := true
    for f in fish.fish_of("a"):
        inside = inside and _is_water(world, f.pos)
    _check("after the bank moves, every fish is in the water left", inside)

    # Drag the home to pond B: the school takes that water.
    school.position = (Vector2(16, 14) + Vector2(0.5, 0.5)) * _tile()
    fish.tick(STEP)
    var in_b := true
    for f in fish.fish_of("a"):
        var t := _tile_of(f.pos)
        in_b = in_b and t.x >= 14 and t.x <= 19 and t.y >= 12 and t.y <= 17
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


func _test_neck() -> void:
    # Two basins joined by a one-tile neck with a bend in it: east from basin
    # A along row 3, down column 9, east along row 10 into basin B, all
    # inside the leash.
    var world := _world(20, 15, [[1, 1, 6, 5], [7, 3, 9, 3], [9, 4, 9, 10], [10, 10, 11, 10], [12, 8, 17, 12]])
    var fish = world.roaming_fish
    _school(world, "n", RoamingFish.PERCH, Vector2i(5, 3))
    fish.tick(STEP)
    _check("basin B is in the school's water", fish.water_of("n").has(Vector2i(17, 12)))
    var neck := [Vector2i(8, 3), Vector2i(9, 6), Vector2i(11, 10)]
    var water: Array = fish.water_of("n")
    var through := true
    for t in neck:
        through = through and water.has(t)
    _check("the neck is the school's water", through)
    var heads_for_neck := false
    for t in fish.open_of("n"):
        heads_for_neck = heads_for_neck or neck.has(t)
    _check("but no fish heads for the neck", not heads_for_neck)
    var leader_in_b := false
    var all_in_b := false
    var dry := 0
    for step in 12000:
        fish.tick(STEP)
        var in_b := 0
        for f in fish.fish_of("n"):
            if not _is_water(world, f.pos):
                dry += 1
            if _tile_of(f.pos).x >= 13:
                in_b += 1
        leader_in_b = leader_in_b or _tile_of(fish.fish_of("n")[0].pos).x >= 13
        all_in_b = all_in_b or in_b == fish.fish_of("n").size()
        if all_in_b:
            break
    _check("the leader swims through the neck into basin B", leader_in_b)
    _check("the whole school follows it there", all_in_b)
    _check("nobody leaves the water on the way (%d dry)" % dry, dry == 0)
    world.free()


func _test_dry_and_wet() -> void:
    var world := _world(12, 12, [[2, 2, 8, 8]])
    var fish = world.roaming_fish
    var school := _school(world, "w", RoamingFish.PERCH, Vector2i(5, 5))
    for n in 20:
        fish.tick(STEP)
    var sprites: Array = []
    for f in fish.fish_of("w"):
        sprites.append(f.sprite)
    _check("a wet school has its three perch", sprites.size() == 3)
    for y in range(2, 9):
        for x in range(2, 9):
            world.paint_terrain(x, y, LAND)
    fish.tick(STEP)
    var gone: bool = fish.fish_of("w").is_empty()
    for s in sprites:
        gone = gone and (not is_instance_valid(s) or s.is_queued_for_deletion())
    _check("drained dry, its fish go", gone)
    _check("drained dry, the home picture shows", school.get_child(0).visible)
    _check("drained dry, hover finds the home", not fish.hides(school))
    for y in range(2, 9):
        for x in range(2, 9):
            world.paint_terrain(x, y, SHALLOW)
    fish.tick(STEP)
    _check("wet again, exactly one school's fish", fish.fish_of("w").size() == 3)
    _check("wet again, the home picture hides", not school.get_child(0).visible)
    var live := 0
    for c in world.objects_node.get_children():
        if c is AnimatedSprite2D and not c.is_queued_for_deletion():
            live += 1
    _check("and only those fish are drawn (%d)" % live, live == 3)
    world.free()


func _test_land() -> void:
    var world := _world(12, 12, [[8, 8, 10, 10]])
    var fish = world.roaming_fish
    var school := _school(world, "dry", RoamingFish.PERCH, Vector2i(5, 9))
    var bank := _school(world, "bank", RoamingFish.PERCH, Vector2i(7, 9))
    for step in 5:
        fish.tick(STEP)
    _check("a school two tiles from water has no fish", fish.fish_of("dry").is_empty())
    _check("it keeps its picture", school.get_child(0).visible)
    _check("and answers hover", not fish.hides(school))
    _check("a school on the bank beside water roams it", fish.fish_of("bank").size() == 3)
    _check("on that water", _same(fish.water_of("bank"), _rect(8, 8, 10, 10)))
    # A narrow ditch (one tile wide) has no open water: its every tile is a
    # place to head for.
    var ditch := _world(12, 12, [[1, 5, 10, 5]])
    _school(ditch, "ditch", RoamingFish.BROOK_TROUT, Vector2i(4, 5))
    ditch.roaming_fish.tick(STEP)
    _check("a one-tile ditch is swum all along", ditch.roaming_fish.open_of("ditch").size() == 10)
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


func _test_redraw() -> void:
    # The editor's own node replaces the echo of it under the same id, through
    # world._on_object_saved: the echo goes, the fish stay with the new node.
    var world := _world(12, 12, [[2, 2, 8, 8]])
    var fish = world.roaming_fish
    var echo := _school(world, "d", RoamingFish.SHINERS, Vector2i(5, 5))
    world.placed_objects["d"] = echo
    for n in 10:
        fish.tick(STEP)
    var before: Array = []
    for f in fish.fish_of("d"):
        before.append(f.sprite)
    var own := Node2D.new()
    own.set_meta("asset_id", RoamingFish.SHINERS)
    own.position = echo.position
    own.add_child(Sprite2D.new())
    world.objects_node.add_child(own)
    var http := HTTPRequest.new()
    world.add_child(http)
    world._on_object_saved(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(),
        JSON.stringify({"id": "d"}).to_utf8_buffer(), http, own)
    _check("the save takes the echo away", echo.is_queued_for_deletion())
    fish.tick(STEP)
    var same: bool = fish.fish_of("d").size() == before.size()
    for i in before.size():
        same = same and fish.fish_of("d")[i].sprite == before[i]
    _check("the save keeps the one set of fish", same)
    _check("the editor's node is the home now, hidden", fish.hides(own) and not own.get_child(0).visible)
    var live := 0
    for c in world.objects_node.get_children():
        if c is AnimatedSprite2D and not c.is_queued_for_deletion():
            live += 1
    _check("only five fish are drawn (%d)" % live, live == 5)
    world.free()


func _test_corner() -> void:
    # Tiles (0,1), (1,0) and (1,1) are water, (0,0) is land: all one water,
    # four ways round (1,1). A short move from (0.96, 1.02) to (1.02, 0.96),
    # in tiles, starts and ends in water but cuts across the dry corner.
    var world := _world(4, 4, [[1, 0, 1, 1], [0, 1, 1, 1]])
    var fish = world.roaming_fish
    _school(world, "c", RoamingFish.BROOK_TROUT, Vector2i(1, 1))
    fish.tick(STEP)
    var t := _tile()
    _check("the corner water is one water", fish.water_of("c").size() == 3)
    _check("a short move across a dry corner is refused",
        not fish.clears("c", Vector2(0.96, 1.02) * t, Vector2(1.02, 0.96) * t))
    _check("a line exactly through the dry corner is refused",
        not fish.clears("c", Vector2(0.5, 1.5) * t, Vector2(1.5, 0.5) * t))
    _check("round by the wet tile is clear",
        fish.clears("c", Vector2(0.5, 1.5) * t, Vector2(1.5, 1.5) * t) and fish.clears("c", Vector2(1.5, 1.5) * t, Vector2(1.5, 0.5) * t))
    _check("a move inside one tile is clear", fish.clears("c", Vector2(1.2, 1.2) * t, Vector2(1.8, 1.7) * t))
    _check("a move onto land is refused", not fish.clears("c", Vector2(1.5, 0.5) * t, Vector2(0.5, 0.5) * t))
    world.free()
