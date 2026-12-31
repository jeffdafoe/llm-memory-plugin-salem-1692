extends SceneTree

## Headless harness for LLM-1693 (client/scripts/seen_ground.gd): the parts of the
## village where the player has not been are dark, and nothing tells him what is there.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/seen_ground_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const SeenGround := preload("res://scripts/seen_ground.gd")
const VillageEdge := preload("res://scripts/village_edge.gd")
const Terrain := preload("res://scripts/terrain.gd")
const DarkShader := preload("res://scripts/seen_ground.gdshader")

const TESTS := [
    "_test_the_rule_of_the_engine",
    "_test_dark_only_with_a_login",
    "_test_the_record",
    "_test_a_record_that_is_no_record",
    "_test_the_land_changes",
    "_test_what_he_sees_while_the_engine_is_asked",
    "_test_walking_opens",
    "_test_a_tile_opens_slowly",
    "_test_squares_without_dark_are_not_drawn",
    "_test_a_building_opens_as_one",
    "_test_a_house_is_there_or_not",
    "_test_narrow_gaps",
    "_test_patches",
    "_test_patches_after_a_walk",
    "_test_the_land_near_the_open_ground",
    "_test_a_house_that_comes_later",
    "_test_the_wide_picture",
    "_test_the_land_in_the_dark",
    "_test_nothing_is_named_in_the_dark",
    "_test_words_in_the_dark",
    "_test_the_colour_of_the_hour",
    "_test_the_answers_of_the_engine",
    "_test_a_press_in_the_dark_walks",
]

const TILE := 32.0
const FIRST := Vector2i(-20, -10)
const W := 100
const H := 70

const QUIET_WORLD := """extends "res://scripts/world.gd"
var asked := 0
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
func _ask_seen_ground_again(_http: HTTPRequest) -> void:
    asked += 1
"""

var _world: Node2D = null
var _dark: Node2D = null
var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    root.size = Vector2i(1280, 720)
    for t in TESTS:
        _check("harness — %s exists" % t, has_method(t), true)
    for m in get_method_list():
        if str(m["name"]).begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], TESTS.has(m["name"]), true)
    var script := GDScript.new()
    script.source_code = QUIET_WORLD
    script.reload()
    for t in TESTS:
        _world = script.new()
        var objects := Node2D.new()
        objects.name = "Objects"
        _world.add_child(objects)
        root.add_child(_world)
        _world.pc_actor_id = "me"
        _dark = SeenGround.new()
        _dark.world = _world
        _world.seen_ground = _dark
        _world.add_child(_dark)
        _dark.patch_size = 1
        _dark.set_land(FIRST, W, H)
        _dark.begin()
        await call(t)
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
        _world.free()
    print("\n[seen_ground_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[seen_ground_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done(t: String) -> void:
    _completed[t] = true


static func _middle(tile: Vector2i) -> Vector2:
    return (Vector2(tile) + Vector2(0.5, 0.5)) * TILE


func _dark_at(x: int, y: int) -> bool:
    return _world.is_dark(_middle(Vector2i(x, y)))


## The engine's answer for a land where these tiles are seen.
static func _answer(first: Vector2i, w: int, h: int, tiles: Array, sight := 11) -> Dictionary:
    var bits := PackedByteArray()
    bits.resize((w * h + 7) >> 3)
    for tile: Vector2i in tiles:
        var i := (tile.y - first.y) * w + tile.x - first.x
        bits[i >> 3] |= 1 << (i & 7)
    return {"first_x": first.x, "first_y": first.y, "map_w": w, "map_h": h, "sight": sight, "seen": Marshalls.raw_to_base64(bits)}


## Somebody who stands on a tile.
func _person(id: String, tile: Vector2i) -> Node2D:
    var who := Node2D.new()
    who.set_meta("npc_id", id)
    who.position = _middle(tile)
    var sprite := Sprite2D.new()
    sprite.texture = ImageTexture.create_from_image(Image.create(32, 32, false, Image.FORMAT_RGBA8))
    sprite.position = Vector2(-16, -32)
    sprite.centered = false
    who.add_child(sprite)
    _world.get_node("Objects").add_child(who)
    _world.placed_npcs[id] = who
    return who


## A thing whose picture is w x h tiles, and stands with the middle of its foot at
## the south edge of a tile (its anchor is 0.5, 0.85, as without a catalog).
func _thing(id: String, tile: Vector2i, w: int, h: int, building := true) -> Node2D:
    var thing := Node2D.new()
    thing.set_meta("object_id", id)
    thing.set_meta("has_interior", building)
    thing.position = Vector2(tile.x + 0.5, tile.y + 1.0) * TILE
    var sprite := Sprite2D.new()
    sprite.texture = ImageTexture.create_from_image(Image.create(w * 32, h * 32, false, Image.FORMAT_RGBA8))
    thing.add_child(sprite)
    _world.get_node("Objects").add_child(thing)
    _world.placed_objects[id] = thing
    _dark.buildings_changed()
    return thing


## The same tiles as TestInSight in engine/sim/seen_ground_internal_test.go.
func _test_the_rule_of_the_engine() -> void:
    var at := Vector2i(-7, 3)
    for one in [[0, 0, true], [11, 0, true], [-11, 0, true], [0, 11, true], [11, 3, true],
            [12, 0, false], [0, -12, false], [11, 4, false], [9, 9, false], [8, 8, true]]:
        _check("%d, %d" % [one[0], one[1]], SeenGround.in_sight(at, at + Vector2i(one[0], one[1]), 11), one[2])
    _done("_test_the_rule_of_the_engine")


func _test_dark_only_with_a_login() -> void:
    var other := SeenGround.new()
    other.set_land(FIRST, W, H)
    _check("behind the login screen", [other.visible, other.is_dark(Vector2.ZERO)], [false, false])
    other.set_editing(true)
    other.begin()
    _check("a login while the editor is open", other.visible, false)
    other.set_editing(false)
    _check("after the editor", [other.visible, other.is_dark(Vector2.ZERO)], [true, true])
    other.free()
    _check("everything is dark before the engine has answered", [_dark_at(0, 0), _dark_at(79, 59)], [true, true])
    _dark.set_editing(true)
    _check("nothing is dark in the editor", _dark_at(0, 0), false)
    _dark.set_editing(false)
    _dark.set_land(FIRST, 0, 0)
    _check("a village without land", _dark_at(0, 0), false)
    _done("_test_dark_only_with_a_login")


func _test_the_record() -> void:
    var tiles := [Vector2i(-20, -10), Vector2i(0, 0), Vector2i(7, 0), Vector2i(8, 0), Vector2i(79, 59)]
    _dark.take_record(_answer(FIRST, W, H, tiles, 9))
    for y in range(FIRST.y, FIRST.y + H):
        for x in range(FIRST.x, FIRST.x + W):
            if _dark_at(x, y) == tiles.has(Vector2i(x, y)):
                _check("tile %d, %d" % [x, y], _dark_at(x, y), not tiles.has(Vector2i(x, y)))
    _check("how far he sees", _dark.sight, 9)
    _check("it is open at once", _dark._shown[_dark._nearest(Vector2i(0, 0))], 255)
    _check("past the map as on its last tile", [_dark_at(-90, -80), _dark_at(-90, 0), _dark_at(200, 200)], [false, true, false])
    # The next one takes its place: another login, or a new connection.
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(3, 3)]))
    _check("a new record", [_dark_at(3, 3), _dark_at(0, 0)], [false, true])
    _dark.forget()
    _check("no character", _dark_at(3, 3), true)
    _done("_test_the_record")


func _test_a_record_that_is_no_record() -> void:
    _check("a good one", _dark.take_record(_answer(FIRST, W, H, [Vector2i(3, 3)], 9)), true)
    var good := _answer(FIRST, W, H, [])
    for change in [{"map_h": H + 30}, {"map_w": 0}, {"map_w": -W, "map_h": -H}, {"map_w": "x"}, {"map_w": 1e9}, {"map_w": W + 0.5}, {"first_x": -1e12}, {"sight": 0},
            {"sight": null}, {"first_x": "1"}, {"seen": ""}, {"seen": 4}, {"seen": null}]:
        var bad := good.duplicate()
        bad.merge(change, true)
        _check("%s is refused" % change, _dark.take_record(bad), false)
    _check("so is nothing at all", _dark.take_record({}), false)
    _check("and all is as it was", [_dark_at(3, 3), _dark.sight], [false, 9])
    _done("_test_a_record_that_is_no_record")


func _test_the_land_changes() -> void:
    # The record is of an older, smaller land.
    var tiles := [Vector2i(0, 0), Vector2i(29, 19)]
    _dark.take_record(_answer(Vector2i(-3, -5), 33, 25, tiles))
    _check("an older land", [_dark_at(0, 0), _dark_at(29, 19), _dark_at(30, 19)], [false, false, true])
    _dark.sight = 3
    _dark.look_from(Vector2i(50, 40))
    # And the land comes after the record, and grows while the page is open.
    _dark.set_land(FIRST - Vector2i(13, 9), W + 13, H + 9)
    _check("the land has grown", [_dark_at(0, 0), _dark_at(29, 19), _dark_at(50, 43), _dark_at(-30, -15)], [false, false, false, true])
    _dark.set_land(FIRST, W, H)
    _check("and was taken back", [_dark_at(0, 0), _dark_at(50, 43), _dark_at(30, 19)], [false, false, true])
    # A record of the land that is here, a strip taken away and made again.
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(0, 0), Vector2i(79, 0)]))
    _dark.set_land(FIRST, W - 10, H)
    _dark.set_land(FIRST, W, H)
    _check("the new strip is new to him", [_dark_at(0, 0), _dark_at(79, 0)], [false, true])
    # The record comes before its land.
    _dark.set_land(FIRST, W - 10, H)
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(0, 0), Vector2i(79, 0)]))
    _dark.set_land(FIRST, W, H)
    _check("the land after the record", [_dark_at(0, 0), _dark_at(79, 0)], [false, false])
    _done("_test_the_land_changes")


func _test_what_he_sees_while_the_engine_is_asked() -> void:
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(-15, 50)], 5))
    _dark.begin()
    var me := _person("me", Vector2i(10, 10))
    _dark.tick(0.016)
    me.position = _middle(Vector2i(40, 10))
    _dark.tick(0.016)
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(3, 3)], 5))
    _dark.tick(0.016)
    _check("it is kept, and the rest is the engine's", [_dark_at(10, 10), _dark_at(40, 10), _dark_at(3, 3), _dark_at(-15, 50)], [false, false, false, true])
    # The login is over, and his character still stands there.
    _dark.forget()
    _dark.tick(0.016)
    _check("nobody looks round after a login", [_dark_at(40, 10), _dark_at(3, 3)], [true, true])
    _dark.begin()
    _dark.tick(0.016)
    _check("the next one does", _dark_at(40, 10), false)
    _done("_test_what_he_sees_while_the_engine_is_asked")


func _test_walking_opens() -> void:
    _dark.take_record(_answer(FIRST, W, H, [], 5))
    var me := _person("me", Vector2i(10, 10))
    _person("npc", Vector2i(60, 40))
    _dark.tick(0.016)
    _check("round him", [_dark_at(10, 10), _dark_at(15, 10), _dark_at(16, 10)], [false, false, true])
    _check("not round anybody else", _dark_at(60, 40), true)
    for step in 80:
        me.position.x += 8.0
        _dark.tick(0.016)
    _check("where he goes", [_dark_at(30, 10), _dark_at(35, 10), _dark_at(36, 10)], [false, false, true])
    _check("and where he was", _dark_at(6, 10), false)
    me.position = _middle(Vector2i(79, 59)) # the last tile of the land
    _dark.tick(0.016)
    _check("at the corner", [_dark_at(79, 59), _dark_at(73, 59)], [false, true])
    _world.placed_npcs.erase("me")
    _dark.tick(0.016)
    _check("without a character nothing closes", _dark_at(79, 59), false)
    _done("_test_walking_opens")


func _test_a_tile_opens_slowly() -> void:
    _dark.take_record(_answer(FIRST, W, H, [], 5))
    _person("me", Vector2i(10, 10))
    var i: int = _dark._nearest(Vector2i(10, 10))
    var last := 0
    var most := 0
    for frame in 60:
        _dark.tick(1.0 / 60.0)
        most = maxi(most, _dark._shown[i] - last)
        last = _dark._shown[i]
    _check("it is open in the end", [last, _dark._opening.size()], [255, 0])
    _check("without a jump", most <= 10, true)
    _check("the picture has it", _dark._wide.get_pixel(10, 6).r, 1.0)
    _check("and the dark beside it", _dark._wide.get_pixel(17, 6).r, 0.0)
    _done("_test_a_tile_opens_slowly")


func _test_squares_without_dark_are_not_drawn() -> void:
    var all := []
    for y in range(FIRST.y, FIRST.y + 48):
        for x in range(FIRST.x, FIRST.x + 48):
            if Vector2i(x, y) != Vector2i(0, 5):
                all.append(Vector2i(x, y))
    _dark.take_record(_answer(FIRST, W, H, all, 2))
    _check("one dark tile", [_dark._dark_at_block(0), _dark._dark_in_block[1]], [true, 1])
    _dark.look_from(Vector2i(0, 5))
    _check("it has opened", [_dark._dark_in_block[1], _dark._dark_at_block(0), _dark._redraw_after], [0, false, true])
    _check("beside the dark", _dark._dark_at_block(2), true)
    _dark.tick(1.0)
    _check("drawn anew when the tile is open", _dark._redraw_after, false)
    var count := 0
    for n in _dark._dark_in_block:
        count += n
    _check("the count of dark tiles", count, _dark._open.count(0))
    _done("_test_squares_without_dark_are_not_drawn")


func _test_a_building_opens_as_one() -> void:
    # Six tiles wide and eight high. Its foot is at (20, 20), so it reaches up to row 14.
    _thing("house", Vector2i(20, 20), 6, 8)
    _thing("far", Vector2i(60, 40), 6, 8)
    _thing("oak", Vector2i(40, 20), 6, 8, false)
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(20, 21), Vector2i(40, 21)], 3))
    _dark.tick(0.016)
    _check("its whole picture", [_dark_at(18, 15), _dark_at(22, 15), _dark_at(22, 20)], [false, false, false])
    # The tiles 17 to 23 and 14 to 22 have some of the picture.
    _check("four tiles round it, without the corners", [_dark_at(27, 18), _dark_at(25, 10), _dark_at(26, 11), _dark_at(27, 10)], [false, false, false, true])
    _check("not the ground further off", _dark_at(28, 18), true)
    _check("not the other house", _dark_at(60, 38), true)
    _check("a tree is no house", _dark_at(41, 16), true)
    var me := _person("me", Vector2i(60, 48))
    _dark.tick(0.016)
    _check("too far off yet", _dark_at(60, 34), true)
    me.position = _middle(Vector2i(60, 44))
    _dark.tick(0.016)
    _check("a part of it is in sight", [_dark_at(60, 34), _dark_at(62, 40)], [false, false])
    _check("what is open round a house is not seen ground", _dark._seen[_dark._nearest(Vector2i(60, 34))], 0)
    # One that is built where he can see it.
    _thing("new", Vector2i(60, 47), 4, 12)
    _dark.tick(0.016)
    _check("a new house", _dark._dark_buildings.size(), 0)
    # The far house is moved away, and the near one is taken down.
    var far: Node2D = _world.placed_objects["far"]
    far.position = Vector2(0.5, 41.0) * TILE
    _world.placed_objects["house"].free()
    _world.placed_objects.erase("house")
    _dark.buildings_changed()
    _dark.tick(0.016)
    _check("where they stood it is dark, but for the ground that he has seen", [_dark_at(60, 32), _dark_at(18, 15), _dark_at(60, 42), _dark_at(20, 21)], [true, true, false, false])
    _check("and the new house is still open", [_dark_at(60, 38), _dark._opening.size()], [false, 0])
    _done("_test_a_building_opens_as_one")


## Never a half of a house, in the light round another one.
func _test_a_house_is_there_or_not() -> void:
    _thing("inn", Vector2i(20, 20), 6, 8) # the tiles 17 to 23
    _thing("next", Vector2i(28, 20), 6, 8) # 25 to 31, in the light round the inn
    _thing("behind", Vector2i(20, 14), 4, 6) # its foot is behind the roof of the inn
    _thing("over the edge", Vector2i(FIRST.x - 2, 40), 4, 4) # only its last half tile is on the land
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(20, 21)], 3))
    _dark.tick(0.016)
    _check("the inn", [_dark_at(17, 15), _dark_at(23, 20)], [false, false])
    _check("light on the free side of it", _dark_at(14, 18), false)
    var next := 0
    for x in range(25, 32):
        for y in range(14, 23):
            next += int(not _dark_at(x, y))
    _check("nothing of the one beside it", next, 0)
    _check("all of the one that it covers a part of", [_dark_at(18, 10), _dark_at(21, 14)], [false, false])
    _check("over the edge: not seen yet", _dark_at(FIRST.x, 39), true)
    _dark.sight = 1
    _dark.look_from(Vector2i(25, 20))
    _check("a step nearer", [_dark_at(31, 14), _dark_at(25, 14)], [false, false])
    _dark.look_from(Vector2i(FIRST.x, 39))
    _check("over the edge: seen", [_dark_at(FIRST.x + 3, 39), _dark._dark_buildings.size()], [false, 0])
    _done("_test_a_house_is_there_or_not")


## A narrow strip between lit ground is no dark finger, but a house in it stays dark.
func _test_narrow_gaps() -> void:
    var lit := []
    for y in range(0, 20):
        for x in range(0, 30):
            # Dark: 4 tiles wide, 5 tiles wide, and a hole of one tile.
            if not (x >= 6 and x < 10) and not (x >= 16 and x < 21) and Vector2i(x, y) != Vector2i(25, 5):
                lit.append(Vector2i(x, y))
    _thing("shed", Vector2i(8, 12), 1, 1)
    _dark.take_record(_answer(FIRST, W, H, lit, 1))
    _dark.tick(0.016)
    _check("four tiles, and one", [_dark_at(6, 3), _dark_at(9, 3), _dark_at(25, 5)], [false, false, false])
    _check("not five", [_dark_at(16, 3), _dark_at(18, 3), _dark_at(20, 3)], [true, true, true])
    _check("nor past the last lit ground", [_dark_at(30, 3), _dark_at(-1, 3), _dark_at(3, 20)], [true, true, true])
    _check("a house in the gap", [_dark_at(8, 12), _dark_at(8, 9)], [true, false])
    _check("it is not seen ground", _dark._seen[_dark._nearest(Vector2i(8, 3))], 0)
    # As he walks: the wide one gets narrow, and opens slowly.
    _dark.look_from(Vector2i(16, 3))
    _dark.tick(0.016)
    _check("the strip got narrow", [_dark_at(18, 3), _dark_at(18, 8)], [false, true])
    _check("and it opens slowly", _dark._shown[_dark._nearest(Vector2i(18, 3))] < 60, true)
    var walked: PackedByteArray = _dark._open.duplicate()
    _dark._begin_again()
    _dark.tick(0.016)
    _check("a new start gives the same", _dark._open == walked, true)
    _done("_test_narrow_gaps")


## The patches as in the game. The other tests look at single tiles.
func _begin_with_patches() -> void:
    _dark.patch_size = SeenGround.PATCH
    _dark._make_patches()
    _dark._begin_again()


## A patch opens whole, and no other one with it.
func _test_patches() -> void:
    _begin_with_patches()
    var tiles := 0
    var largest := 0
    for patch in _dark._patches:
        tiles += _dark._patches[patch].size()
        largest = maxi(largest, _dark._patches[patch].size())
    _check("each tile is in one patch", tiles, W * H)
    _check("none is much larger than its size", largest < 700, true)
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(30, 25)], 1))
    _dark.tick(0.016)
    var mine: Array = _dark._patches[_dark._patch_of[_dark._nearest(Vector2i(30, 25))]]
    _check("one seen tile opens its patch", [_dark._lit.count(1), mine.all(func(i: int) -> bool: return _dark._open[i] == 1)], [mine.size(), true])
    _check("the rest of it is not seen ground", _dark._seen.count(1), 1)
    # The land grows to the north and the west: the same tiles are together.
    var was := {}
    for i in mine:
        was[FIRST + Vector2i(i % W, floori(float(i) / W))] = true
    _dark.set_land(FIRST - Vector2i(7, 5), W + 7, H + 5)
    _dark.tick(0.016)
    var kept := true
    for tile in was:
        kept = kept and not _dark_at(tile.x, tile.y)
    _check("it is open on the grown land too", kept, true)
    _done("_test_patches")


## However he has walked, and whatever houses he came by, a reload gives the same.
func _test_patches_after_a_walk() -> void:
    _begin_with_patches()
    var random := RandomNumberGenerator.new()
    random.seed = 1698
    var differ := []
    for walk in 10:
        for n in 6:
            _thing("house %d" % n, Vector2i(random.randi_range(-10, 70), random.randi_range(0, 55)), 4, 5)
        _dark.take_record(_answer(FIRST, W, H, [], random.randi_range(2, 8)))
        _dark.tick(0.016)
        var at := Vector2i(random.randi_range(-10, 40), random.randi_range(0, 50))
        for step in 40:
            at = (at + Vector2i(random.randi_range(0, 1), random.randi_range(-1, 1))).clamp(FIRST, FIRST + Vector2i(W - 1, H - 1))
            _dark.look_from(at)
            _dark.tick(0.016)
        _dark._show_wide()
        var walked := [_dark._lit.duplicate(), _dark._open.duplicate(), _dark._glimpse.duplicate()]
        _check("harness — walk %d leaves some dark" % walk, _dark._open.count(0) > 0, true)
        _dark._begin_again()
        _dark.tick(0.016)
        _dark._show_wide()
        if [_dark._lit, _dark._open, _dark._glimpse] != walked:
            differ.append(walk)
        for n in 6:
            _world.placed_objects["house %d" % n].free()
            _world.placed_objects.erase("house %d" % n)
        _dark.buildings_changed()
    _check("walks that a reload shows in another way", differ, [])
    _done("_test_patches_after_a_walk")


## The land in the dark gets darker with the distance from the open ground, and it stays dark
## for whoever asks.
func _test_the_land_near_the_open_ground() -> void:
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(FIRST.x, 20)], 1))
    _dark.tick(1.0)
    var row := floori(float(20 - FIRST.y) / SeenGround.CELL)
    var light := []
    for x in [0, 1, 5, 10, 15, 20, 32]:
        light.append(_dark._wide.get_pixel(x, row).b8)
    var falling := light.duplicate()
    falling.sort()
    falling.reverse()
    _check("most beside it, less and less, and none far off", [light[0], light == falling, light[1] > light[3], light[3] > light[5], light[6]], [255, true, true, true, 0])
    _check("nothing is named there", _dark_at(FIRST.x + 3, 20), true)
    _dark.forget()
    _dark.tick(0.016)
    _check("nobody has seen anything", _dark._wide.get_pixel(0, row).b8, 0)
    _done("_test_the_land_near_the_open_ground")


## A house that is placed, or that a thing becomes, while he plays: as after a reload.
func _test_a_house_that_comes_later() -> void:
    var lit := []
    for y in range(0, 20):
        for x in range(0, 30):
            if x < 6 or x > 9:
                lit.append(Vector2i(x, y))
    _dark.take_record(_answer(FIRST, W, H, lit, 1))
    _dark.tick(0.016)
    _check("the gap is open", _dark_at(8, 12), false)
    _thing("shed", Vector2i(8, 12), 1, 1)
    _dark.tick(0.016)
    _check("a shed is placed in it", [_dark_at(8, 12), _dark_at(8, 8)], [true, false])
    _check("and hidden", [_dark._hidden.get_pixel(8 - FIRST.x, 12 - FIRST.y).r8, _dark._hidden.get_pixel(8 - FIRST.x, 8 - FIRST.y).r8], [255, 0])
    var barn := _thing("barn", Vector2i(8, 4), 1, 1, false)
    _dark.tick(0.016)
    _check("a thing is no house", _dark_at(8, 4), false)
    var events: Node = load("res://scripts/event_client.gd").new()
    events.world = _world
    events._on_object_promoted_to_structure({"id": "barn"})
    _check("harness — it is one now", barn.get_meta("has_interior"), true)
    _dark.tick(0.016)
    _check("until it is one", _dark_at(8, 4), true)
    var before := [_dark._lit.duplicate(), _dark._open.duplicate(), _dark._light_in_cell.duplicate()]
    _dark.take_record(_answer(FIRST, W, H, lit, 1))
    _dark.tick(0.016)
    _check("a reload gives the same", [_dark._lit, _dark._open, _dark._light_in_cell] == before, true)
    _dark.look_from(Vector2i(8, 12))
    _check("he comes to the shed", [_dark_at(8, 12), _dark._hidden.get_pixel(8 - FIRST.x, 12 - FIRST.y).r8], [false, 0])
    events.free()
    _done("_test_a_house_that_comes_later")


## The picture with a texel for 3 x 3 tiles, from which the shader makes the long fade.
func _test_the_wide_picture() -> void:
    var land: Array = []
    for y in H:
        var row := []
        row.resize(W)
        row.fill(Terrain.THICK_WOODS if y < 5 else Terrain.LIGHT_GRASS)
        land.append(row)
    _dark.set_land(FIRST, W, H, land)
    var all := []
    for y in range(FIRST.y, FIRST.y + 3):
        for x in range(FIRST.x, FIRST.x + 4):
            all.append(Vector2i(x, y))
    _dark.take_record(_answer(FIRST, W, H, all, 1))
    var texel := func(x: int, y: int) -> Array:
        var c: Color = _dark._wide.get_pixel(x, y)
        return [c.r8, c.g8]
    _check("its size", _dark._wide.get_size(), Vector2i(ceili(W / 3.0), ceili(H / 3.0)))
    _check("open woods, a third open, dark, half woods, no woods", [texel.call(0, 0), texel.call(1, 0), texel.call(2, 0), texel.call(0, 1), texel.call(0, 2)],
        [[255, 255], [85, 255], [0, 255], [0, 170], [0, 0]])
    _dark.look_from(Vector2i(FIRST.x + 10, FIRST.y + 10))
    for frame in 60:
        _dark.tick(1.0 / 60.0)
    _check("nine tiles that he has seen just now", texel.call(3, 3)[0] > 0, true)
    var sum := 0
    for light in _dark._light_in_cell:
        sum += light
    _check("the light of all is kept", sum, 255 * _dark._open.count(1))
    var first_row: Array = land[0]
    first_row.fill(Terrain.LIGHT_GRASS)
    _dark.set_land(FIRST, W, H, land)
    _check("the woods were painted over", texel.call(2, 0), [0, 170])
    _done("_test_the_wide_picture")


## The shader of the dark draws the same land as terrain_renderer.gd.
func _test_the_land_in_the_dark() -> void:
    _dark.tick(0.016)
    _check("without a land there is only the colour", _dark.material.get_shader_parameter("land_light"), 0.0)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.map_data = [[Terrain.DIRT, Terrain.LIGHT_GRASS]]
    ground.map_width = 2
    ground.map_height = 1
    _world.add_child(ground)
    ground.rebuild()
    _world.terrain_renderer = ground
    _world.village_edge = VillageEdge.new()
    _world.add_child(_world.village_edge)
    for look in ["summer", "snowy"]:
        ground.set_season("winter" if look == "snowy" else look, look == "snowy")
        _world.village_edge.look = look
        _dark.tick(0.016)
        for parameter in SeenGround.LAND_PARAMETERS:
            var value = _dark.material.get_shader_parameter(parameter)
            _check("%s, %s" % [look, parameter], [value != null, value], [true, ground.material.get_shader_parameter(parameter)])
        _check("%s, how light" % look, _dark.material.get_shader_parameter("land_light"), 0.16 if look == "snowy" else 0.30)
    _world.terrain_renderer = null
    _dark.tick(0.016)
    _check("the land is gone", _dark.material.get_shader_parameter("land_light"), 0.0)
    _world.terrain_renderer = ground
    _dark.tick(0.016)
    _check("and there again", _dark.material.get_shader_parameter("land_light"), 0.16)
    var names: Array = DarkShader.get_shader_uniform_list().map(func(one: Dictionary) -> String: return one["name"])
    for parameter in SeenGround.LAND_PARAMETERS + ["hidden", "wide", "grid", "first", "colour", "tint", "land_light", "glass"]:
        _check("the shader has %s" % parameter, names.has(parameter), true)
    _done("_test_the_land_in_the_dark")


func _test_nothing_is_named_in_the_dark() -> void:
    _thing("house", Vector2i(10, 10), 4, 4)
    _person("npc", Vector2i(20, 10))
    var people := CanvasLayer.new()
    people.set_script(load("res://scripts/actor_tooltip.gd"))
    var things := CanvasLayer.new()
    things.set_script(load("res://scripts/object_tooltip.gd"))
    for tip in [people, things]:
        root.add_child(tip)
        tip.world = _world
    var on_house := _middle(Vector2i(10, 9))
    var on_npc := _middle(Vector2i(20, 10)) - Vector2(0, 10)
    var all := func() -> Array:
        return [_world.find_object_at(on_house).get("id", ""), things._find_object_at(on_house) != null, people.is_press_over_actor(on_npc)]
    _check("in the dark", all.call(), ["", false, false])
    _dark.set_editing(true)
    _check("in the editor", all.call(), ["house", true, true])
    _dark.set_editing(false)
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(10, 9), Vector2i(20, 9), Vector2i(20, 10)]))
    _check("in the light", all.call(), ["house", true, true])
    people.free()
    things.free()
    _done("_test_nothing_is_named_in_the_dark")


func _test_words_in_the_dark() -> void:
    var npc := _person("npc", Vector2i(20, 10))
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(21, 10)]))
    _world._spawn_speech_bubble("npc", "Good day to you, neighbor. It is cold for the time of the year.")
    var bubble: Node2D = npc.get_node(NodePath(_world.SPEECH_BUBBLE_NODE_NAME))
    _check("no bubble in the dark, not for one frame", bubble.visible, false)
    npc.position = _middle(Vector2i(21, 10))
    _dark.tick(0.016)
    _check("he comes out of it", bubble.visible, true)
    npc.position = _middle(Vector2i(22, 10))
    _dark.tick(0.016)
    _check("and goes in again", bubble.visible, false)
    _done("_test_words_in_the_dark")


func _test_the_colour_of_the_hour() -> void:
    _world.canvas_modulate = CanvasModulate.new()
    _world.add_child(_world.canvas_modulate)
    _world.village_edge = VillageEdge.new()
    _world.add_child(_world.village_edge)
    for look in VillageEdge.DARK:
        for tint in [Color.WHITE, Color(0.125, 0.165, 0.208)]:
            _world.village_edge.look = look
            _world.canvas_modulate.color = tint
            _dark.tick(0.016)
            var end: Color = VillageEdge.DARK[look]["end"]
            _check("%s, %s" % [look, tint], (_dark.material.get_shader_parameter("colour") as Vector3).is_equal_approx(Vector3(end.r * tint.r, end.g * tint.g, end.b * tint.b)), true)
    _done("_test_the_colour_of_the_hour")


func _test_the_answers_of_the_engine() -> void:
    var http := HTTPRequest.new()
    _world.add_child(http)
    _world._seen_http = http
    var tell := func(code: int, body: String, from: HTTPRequest = http, result := HTTPRequest.RESULT_SUCCESS) -> void:
        _world._on_seen_ground_loaded(result, code, PackedStringArray(), body.to_utf8_buffer(), from)
    tell.call(200, JSON.stringify(_answer(FIRST, W, H, [Vector2i(3, 3)])))
    _check("the record", [_dark_at(3, 3), _world.asked], [false, 0])
    for bad in [[503, ""], [429, "{}"], [403, "{\"code\":\"held\"}"], [200, "[1]"], [200, "{}"]]:
        tell.call(bad[0], bad[1])
    tell.call(0, "", http, HTTPRequest.RESULT_CANT_CONNECT)
    _check("what is no answer is asked again, and nothing closes", [_world.asked, _dark_at(3, 3)], [6, false])
    var old := HTTPRequest.new()
    _world.add_child(old)
    tell.call(404, "", old)
    _check("an old answer", _dark_at(3, 3), false)
    tell.call(404, "")
    _world._ask_seen_ground_when_back()
    _check("no character here", [_dark_at(3, 3), _world.asked], [true, 6])
    _person("me", Vector2i(50, 50))
    _world._ask_seen_ground_when_back()
    _world._ask_seen_ground_when_back()
    _check("he comes back from a journey: asked once", _world.asked, 7)
    tell.call(200, JSON.stringify(_answer(FIRST, W, H, [Vector2i(3, 3)])))
    _check("and sees what he saw before", _dark_at(3, 3), false)
    _world.forget_seen_ground()
    _check("the login is over", _dark_at(3, 3), true)
    tell.call(200, JSON.stringify(_answer(FIRST, W, H, [Vector2i(3, 3)])))
    _check("an answer for the player before", _dark_at(3, 3), true)
    _done("_test_the_answers_of_the_engine")


## Through main.gd and over a real connection: what the page asks the engine for, and
## what it tells the player when the engine refuses.
func _test_a_press_in_the_dark_walks() -> void:
    var server := TCPServer.new()
    _check("harness — a port", server.listen(0, "127.0.0.1"), OK)
    var auth: Node = root.get_node("Auth")
    var base: String = auth.api_base
    auth.api_base = "http://127.0.0.1:%d" % server.get_local_port()
    var script := GDScript.new()
    script.source_code = "extends \"res://scripts/main.gd\"\nfunc _ready() -> void:\n    pass\n"
    script.reload()
    var main: Node2D = script.new()
    for part in [[Node2D.new(), "World"], [Camera2D.new(), "Camera"], [CanvasLayer.new(), "Editor"]]:
        part[0].name = part[1]
        main.add_child(part[0])
    root.add_child(main)
    main.world = _world
    _thing("house", Vector2i(10, 10), 4, 4)
    # Where the house is on the screen. The pointer is somewhere else.
    var camera: Camera2D = main.get_node("Camera")
    camera.position = _middle(Vector2i(14, 12))
    camera.force_update_scroll()
    await process_frame
    var at: Vector2 = root.get_canvas_transform() * _middle(Vector2i(10, 9))

    var dark: Dictionary = await _press(main, server, at)
    _check("a press in the dark walks to the ground there", dark.get("destination", {}), {"kind": "position", "position": {"x": 10.0, "y": 9.0}})
    _check("and knows that it was dark", main._pc_move_purpose, "dark")
    for i in 100:
        if main._pc_move_purpose == "":
            break
        await create_timer(0.02).timeout
    var words := root.get_node("Toast").find_children("*", "Label", true, false).map(func(l: Label) -> String: return l.text)
    _check("the refusal does not say what is there", words, ["You cannot see a way there."])
    _dark.take_record(_answer(FIRST, W, H, [Vector2i(10, 9)]))
    var light: Dictionary = await _press(main, server, at)
    _check("in the light it goes into the house", light.get("destination", {}), {"kind": "structure_enter", "structure_id": "house"})
    auth.api_base = base
    main.world = null
    main.free()
    server.stop()
    _done("_test_a_press_in_the_dark_walks")


## Press there, and return what came to the engine. It refuses.
func _press(main: Node2D, server: TCPServer, at: Vector2) -> Dictionary:
    main._post_pc_move_to_screen(at)
    var peer: StreamPeerTCP = null
    var text := ""
    for i in 200:
        await create_timer(0.02).timeout
        if peer == null and server.is_connection_available():
            peer = server.take_connection()
        if peer == null:
            continue
        peer.poll()
        if peer.get_available_bytes() > 0:
            text += peer.get_utf8_string(peer.get_available_bytes())
        var body := text.get_slice("\r\n\r\n", 1) if text.contains("\r\n\r\n") else ""
        if body.ends_with("}"):
            var answer := "{\"error\":\"a house stands there\"}"
            peer.put_data(("HTTP/1.1 422 No\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s" % [answer.length(), answer]).to_utf8_buffer())
            var json = JSON.parse_string(body)
            return json if json is Dictionary else {}
    return {}
