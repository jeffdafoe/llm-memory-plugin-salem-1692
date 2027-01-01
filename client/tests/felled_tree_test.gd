extends SceneTree

## Headless harness for a tree that is felled and cut up (LLM-1722,
## client/scripts/felled_tree.gd): where each tree is cut, how long it falls and to which
## side, what the man at it does, and that it comes and goes with the engine's state.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/felled_tree_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_every_forest_tree_has_its_cut",
    "_test_state_names",
    "_test_falls_in_time_with_the_sound",
    "_test_falls_where_there_is_room",
    "_test_comes_and_goes_with_the_state",
    "_test_six_logs_in_the_engines_time",
    "_test_left_and_taken_up_again",
]
const QUIET := "extends \"res://scripts/world.gd\"\nvar heard := []\nvar water := Rect2()\nfunc _ready() -> void:\n    pass\nfunc _process(_d: float) -> void:\n    pass\nfunc play_sound_at(sound: String, _at: Vector2) -> float:\n    heard.append(sound)\n    return 0.0\nfunc terrain_at(at: Vector2) -> int:\n    return 6 if water.has_point(at) else 2\n"
const KINDS := {"red-oak": [144, 152], "white-ash": [112, 144], "sugar-maple": [112, 128], "american-chestnut": [136, 144],
    "paper-birch": [96, 144], "white-pine": [96, 160], "hemlock": [104, 144]}

var _felled = null
var _forest = null
var _catalog: Node = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _felled = load("res://scripts/felled_tree.gd")
    _forest = load("res://scripts/forest_tree.gd")
    _catalog = root.get_node("Catalog")
    var states: Array = []
    for one in [["growth-4", "white-pine-1", 0, 96, 160], ["growth-1", "stump-white-pine", 0, 48, 40], ["felled", "stump-white-pine", 0, 48, 40],
            ["winter-felled", "stump-white-pine", 96, 48, 40]]:
        var sheet := "res://assets/trees/%s.png" % one[1]
        _catalog.sheet_cache[sheet] = load(sheet)
        states.append({"state": one[0], "sheet": sheet, "src_x": one[2], "src_y": 0, "src_w": one[3], "src_h": one[4]})
    _catalog.assets["test-pine"] = {"anchor_x": 0.5, "anchor_y": 0.93, "render_scale": 2.0, "category": "tree", "states": states}
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    _catalog.assets.erase("test-pine")
    print("\n[felled_tree_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[felled_tree_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _new_world() -> Node2D:
    var quiet := GDScript.new()
    quiet.source_code = QUIET
    quiet.reload()
    var world: Node2D = quiet.new()
    root.add_child(world)
    world.objects_node = world
    return world


func _plant(world: Node2D, id: String, at: Vector2, state: String) -> Node2D:
    world._place_object({"id": id, "asset_id": "test-pine", "x": at.x, "y": at.y, "current_state": state,
        "refreshes": [{"attribute": "", "gather_item": "log"}]})
    return world.placed_objects[id]


func _man(world: Node2D, tree_id: String, at: Vector2) -> Node2D:
    var data := {"rig": "salem_base", "layers": [{"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}}]}
    var sheets := {}
    for path in PaperDoll.sheet_paths(data):
        sheets[path] = load(path)
    var doll := PaperDoll.new()
    doll.setup(data, sheets)
    var man := Node2D.new()
    man.position = at
    man.add_child(doll)
    man.set_meta("facing", "south")
    world.add_child(man)
    world.placed_npcs["man"] = man
    world.apply_npc_source_activity_changed({"id": "man", "kind": "harvest", "object_id": tree_id})
    return man


func _tell(world: Node2D, id: String, state: String) -> void:
    var events = load("res://scripts/event_client.gd").new()
    events.world = world
    events._on_object_state_changed({"id": id, "state": state})
    events.free()


## The trunk is whole at the cut in every season, and the cut lies over the foot.
func _test_every_forest_tree_has_its_cut() -> void:
    _check("trees with a cut", _felled.CUTS.size(), 21)
    for kind in KINDS:
        _check("%s has logs" % kind, _felled.LOG_KINDS.has(kind), true)
        for v in [1, 2, 3]:
            var name := "%s-%d" % [kind, v]
            var cut: Array = _felled.CUTS[name]
            var art: Image = load("res://assets/trees/%s.png" % name).get_image()
            if art.is_compressed():
                art.decompress()
            # In every look; the outline may lie a pixel or two in from the edge of another's.
            var solid := true
            for look in [[0, 0], [0, 1]] if kind in ["white-pine", "hemlock"] else [[0, 0], [0, 1], [0, 2], [0, 3], [1, 3], [2, 3], [3, 3], [4, 3]]:
                for x in range(cut[0] + 2, cut[1] - 2):
                    solid = solid and art.get_pixel(look[0] * KINDS[kind][0] + x, look[1] * KINDS[kind][1] + cut[2]).a > 0.9
            _check("%s: the trunk is whole at the cut" % name, solid, true)
            var high: float = roundf(KINDS[kind][1] * 0.93) - cut[2]
            _check("%s: cut between knee and hip" % name, high >= 7.0 and high <= 16.0, true)
    _check("the logs' sheet", load("res://assets/trees/cut-logs.png").get_size(), _felled.LOG_SIZE * Vector2(1, _felled.LOG_KINDS.size()))
    _done()


func _test_state_names() -> void:
    for state in ["felled", "autumn-felled", "winter-snowy-felled"]:
        _check("%s is felled" % state, _forest.is_felled(state), true)
    for state in ["growth-1", "winter-growth-4", "", "default"]:
        _check("%s is not felled" % state, _forest.is_felled(state), false)
    _check("whole again: summer", _forest.standing_state("felled"), "growth-4")
    _check("whole again: autumn", _forest.standing_state("autumn-felled"), "autumn-leaves-growth-4")
    _check("whole again: winter", _forest.standing_state("winter-felled"), "winter-clean-growth-4")
    _check("whole again: snow", _forest.standing_state("winter-snowy-felled"), "winter-snowy-growth-4")
    _check("tooltip", _forest.logs_text(6, "winter-felled"), "Felled, and not cut up yet")
    _done()


## tree_fall.ogg crashes 2.47 s after its crack, whatever the frame rate.
func _test_falls_in_time_with_the_sound() -> void:
    for rate in [60.0, 12.0]:
        var world := _new_world()
        var tree := _plant(world, "t", Vector2(200, 200), "growth-4")
        _tell(world, "t", "felled")
        var lying: Node2D = tree.get_node("FelledTree")
        _check("it cracks", world.heard, ["tree_fall"])
        var took := 0.0
        while lying.phase != lying.Phase.SETTLE and took < 6.0:
            lying._process(1.0 / rate)
            took += 1.0 / rate
        _check("at %d frames a second it lands after %.2f s" % [rate, took], absf(took - 2.47) < 0.13, true)
        world.free()
    _done()


func _test_falls_where_there_is_room() -> void:
    var world := _new_world()
    var tree := _plant(world, "t", Vector2(1000, 1000), "growth-4")
    _check("open ground", _felled.side_of(world, tree), 1)
    _plant(world, "east", Vector2(1100, 1010), "growth-4")
    _check("a tree to the east", _felled.side_of(world, tree), -1)
    world.water = Rect2(700, 900, 200, 200)
    _check("a pond to the west is worse", _felled.side_of(world, tree), 1)
    _plant(world, "far", Vector2(880, 1400), "growth-4")
    _check("what stands far below does not count", _felled.side_of(world, tree), 1)
    world.free()
    _done()


func _test_comes_and_goes_with_the_state() -> void:
    var world := _new_world()
    var tree := _plant(world, "t", Vector2(200, 200), "winter-felled")
    var lying: Node2D = tree.get_node_or_null("FelledTree")
    _check("loaded felled: it lies there", lying != null and lying.phase == lying.Phase.LYING, true)
    _check("without a sound", world.heard, [])
    _check("no wood in it for the night", _forest.is_low(tree), true)
    _tell(world, "t", "felled")
    _check("another season: the same one lies there", tree.get_node_or_null("FelledTree"), lying)
    _tell(world, "t", "growth-1")
    _check("cut up: gone", tree.has_node("FelledTree"), false)
    _tell(world, "t", "growth-4")
    _check("grown: nothing lies there", tree.has_node("FelledTree"), false)
    world.free()
    _done()


## The man chops from the side away from the fall, steps back, goes to the crown and
## works to the foot; the sixth log is on the pile before the engine's 30 seconds end.
func _test_six_logs_in_the_engines_time() -> void:
    var world := _new_world()
    var tree := _plant(world, "t", Vector2(200, 200), "growth-4")
    var man := _man(world, "t", Vector2(200, 204))
    var doll: AnimatedSprite2D = man.get_child(0)
    _check("he chops from the west", doll.animation, &"east_chop")
    _tell(world, "t", "felled")
    world.apply_npc_source_activity_changed({"id": "man", "kind": "harvest", "object_id": "t"})
    var lying: Node2D = tree.get_node("FelledTree")
    _check("it cracks: he looks", doll.animation, &"east_idle")
    var strike: Dictionary = {"east": Vector2(25, -13), "west": Vector2(-25, -13)}
    var time := 0.0
    var reached := []
    while time < 30.0:
        lying._process(0.1)
        time += 0.1
        if lying.phase == lying.Phase.FALL:
            _check_once("he stands clear", lying.pose(man, strike)["step"].x < -50.0, true)
        elif lying.phase == lying.Phase.LYING and lying.logs < 6:
            var at: float = lying.pose(man, strike)["step"].x
            if reached.is_empty() or reached[-1] != at:
                reached.append(at)
    _check("six places along the trunk", reached.size(), 6)
    var inward := true
    for i in range(1, reached.size()):
        inward = inward and reached[i] < reached[i - 1]
    _check("from the crown to the foot", inward, true)
    _check("six logs in 30 s", lying.logs, 6)
    _check("then he is done", lying.pose(man, strike)["motion"], "idle")
    world.free()
    _done()


var _once := {}

func _check_once(label: String, got, want) -> void:
    if not _once.has(label) or got != want:
        _once[label] = true
        _check(label, got, want)


## He walks off: it lies there as far as he came, and nothing more happens. Whoever takes
## it up has a whole window for what is left.
func _test_left_and_taken_up_again() -> void:
    var world := _new_world()
    var tree := _plant(world, "t", Vector2(200, 200), "felled")
    var man := _man(world, "t", Vector2(200, 204))
    var lying: Node2D = tree.get_node("FelledTree")
    for i in 150:
        lying._process(0.1)
    var cut: int = lying.logs
    _check("some logs after 15 s", cut > 0 and cut < 6, true)
    world.apply_npc_source_activity_changed({"id": "man", "kind": ""})
    _check("he is not at the tree any more", man.has_meta("at_felled_tree"), false)
    _check("nor drawn before it", man.get_child(0).z_index, 0)
    for i in 300:
        lying._process(0.1)
    _check("nobody cuts, and it stays", lying.logs, cut)
    _check("its clock stands", lying.is_processing(), false)
    world.apply_npc_source_activity_changed({"id": "man", "kind": "harvest", "object_id": "t"})
    _check("its clock runs again", lying.is_processing(), true)
    for i in 285:
        lying._process(0.1)
    _check("the rest before the last second", lying.logs >= 5, true)
    for i in 10:
        lying._process(0.1)
    _check("all six", lying.logs, 6)
    world.free()
    _done()
