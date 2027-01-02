extends SceneTree

## Headless harness for scenery that says what it is (LLM-1556),
## client/scripts/object_tooltip.gd SCENERY_LABELS: a survey stake at a house lot
## has no name of its own, and the tooltip still tells a player what it is. Other
## unnamed scenery stays silent, a name wins, and the editor shows the asset's name.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/object_tooltip_scenery_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_a_stake_says_what_it_is",
    "_test_a_letter_in_a_stake",
    "_test_a_lot_says_whose_it_is",
    "_test_other_scenery_is_silent",
    "_test_a_name_wins",
    "_test_the_editor_shows_the_asset",
    "_test_a_forest_tree_says_its_logs",
    "_test_corn_says_how_it_stands",
    "_test_corn_in_the_tooltip",
]
## The states of a live corn plant that is a shock in autumn, and of one that is not.
const CORN_STATES := [
    {"state": "shoots", "tags": ["month-4", "month-5"]},
    {"state": "half-grown", "tags": ["month-6"]},
    {"state": "tall", "tags": ["month-7", "month-8"]},
    {"state": "stubble", "tags": ["month-12", "month-1", "month-2", "month-3"]},
]
const SHOCK := {"state": "autumn", "tags": ["month-9", "month-10", "month-11", "harvest-24"]}
const NO_SHOCK := {"state": "autumn", "tags": ["month-9", "month-10", "month-11"]}
const ASSETS := {
    "stake": {"name": "Survey Stake 2", "category": "survey"},
    "tree": {"name": "Birch Tree 2", "category": "tree"},
    "corn": {"name": "Corn 2", "category": "crops", "states": CORN_STATES + [SHOCK]},
    "corn4": {"name": "Corn 4", "category": "crops", "states": CORN_STATES + [NO_SHOCK]},
    "wheat": {"name": "Wheat", "category": "crops", "states": [{"state": "growth-6", "tags": ["growth-6"]}]},
}

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


class FakeEditor extends CanvasLayer:
    var active := true


class FakeWorld extends Node2D:
    var village_season := "winter"
    var placed_npcs := {}

    func get_owner_display_name(_owner: String) -> String:
        return "Moses James"


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    var catalog: Node = root.get_node("Catalog")
    for id in ASSETS:
        catalog.assets[id] = ASSETS[id]
    for t in TESTS:
        _current = t
        call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[object_tooltip_scenery_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[object_tooltip_scenery_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


## A forest tree (LLM-1527): the logs of a full one, and why a growing one gives none.
func _test_a_forest_tree_says_its_logs() -> void:
    var forest = load("res://scripts/forest_tree.gd")
    _check("a full tree", forest.logs_text(6, "winter-leaves-growth-4"), "6 logs")
    _check("a stump", forest.logs_text(0, "winter-growth-1"), "Felled, and growing back")
    _check("a sapling", forest.logs_text(0, "growth-2"), "Too young to fell")
    _check("no growth in a village tree's look", forest.stage("autumn-clean"), 0)
    _done()


## What the tooltip says over an object, or "" when it is not shown.
func _label(asset: String, display_name := "", editing := false) -> String:
    var tip = load("res://scripts/object_tooltip.gd").new()
    root.add_child(tip)
    var editor := FakeEditor.new()
    if editing:
        tip.editor = editor
    var node := Node2D.new()
    node.set_meta("asset_id", asset)
    node.set_meta("display_name", display_name)
    tip._show_tooltip(node)
    var said: String = tip._name_label.text if tip._tooltip_panel.visible else ""
    node.free()
    editor.free()
    tip.free()
    return said


func _test_a_stake_says_what_it_is() -> void:
    _check("a stake", _label("stake"), "Survey stake")
    _done()


## A player's letter in the post of a lot (LLM-1716): drawn, told, and gone with its tag.
func _test_a_letter_in_a_stake() -> void:
    var marks: GDScript = load("res://scripts/lot_marks.gd")
    var post := Node2D.new()
    var drawn := func(tags: Array) -> Array:
        post.set_meta("tags", tags)
        marks.draw(post)
        return post.get_children().map(func(c): return [c.get_meta(marks.GROUP), c.region_rect.position.x, c.position.y])
    _check("one letter", drawn.call(["x", "lot-mark:J:some-id"]), [["J", 63.0, -19.0]])
    _check("two, one above the other", drawn.call(["lot-mark:J:a", "lot-mark:W:b"]), [["J", 63.0, -19.0], ["W", 154.0, -28.0]])
    _check("no third", drawn.call(["lot-mark:A:a", "lot-mark:B:b", "lot-mark:C:c"]).size(), 2)
    _check("none", drawn.call([]), [])
    _check("told", marks.words(["lot-mark:J:a", "lot-mark:+:b", "lot-mark:W:c"]), "Cut into the wood: J, W")
    _check("nothing to tell", [marks.words(["lot-mark:+:b"]), marks.words(["lot-mark:", "lot-mark:j:a"]), marks.words(null)], ["", "", ""])
    post.free()
    _done()


## The post of a lot that the town gave to a player (LLM-1725) says whose it is, once.
func _test_a_lot_says_whose_it_is() -> void:
    var marks: GDScript = load("res://scripts/lot_marks.gd")
    _check("somebody's", _lot("moses-id", false), ["Moses James's lot", false])
    _check("nobody's", _lot("", false), ["Survey stake", false])
    _check("in the editor", _lot("moses-id", true), ["Survey Stake 2", true])
    _check("an owner the client does not know", marks.lot_of("some-id", "some-id"), "Somebody's lot")
    _done()


## What the tooltip calls a post with this owner, and whether it has an owner's line too.
func _lot(owner: String, editing: bool) -> Array:
    var tip = load("res://scripts/object_tooltip.gd").new()
    root.add_child(tip)
    var world := FakeWorld.new()
    tip.world = world
    var editor := FakeEditor.new()
    if editing:
        tip.editor = editor
    var node := Node2D.new()
    node.set_meta("asset_id", "stake")
    node.set_meta("owner", owner)
    tip._show_tooltip(node)
    var said := [tip._name_label.text, tip._owner_label.visible]
    for thing in [node, editor, world, tip]:
        thing.free()
    return said


func _test_other_scenery_is_silent() -> void:
    _check("a tree with no name", _label("tree"), "")
    _done()


func _test_a_name_wins() -> void:
    _check("a stake with a name", _label("stake", "Goodman Cole's lot"), "Goodman Cole's lot")
    _done()


func _test_the_editor_shows_the_asset() -> void:
    _check("a stake in the editor", _label("stake", "", true), "Survey Stake 2")
    _done()


## Corn through the year (LLM-1705).
func _test_corn_says_how_it_stands() -> void:
    var corn = load("res://scripts/corn_plant.gd")
    var catalog: Node = root.get_node("Catalog")
    for c in [
        ["corn", "shoots", "spring", "Just sprouting"],
        ["corn", "half-grown", "summer", "Knee-high"],
        ["corn", "tall", "summer", "Tall, the ears filling"],
        ["corn", "autumn", "autumn", "Cut and drying in a shock"],
        ["corn4", "autumn", "autumn", "Cut"],
        ["corn", "stubble", "autumn", "Cut"], # husked
        ["corn", "stubble", "winter", "Stubble until spring"],
        ["corn", "no such look", "winter", ""],
        ["wheat", "growth-6", "summer", ""],
        ["tree", "autumn", "autumn", ""],
    ]:
        _check("%s, %s in %s" % [c[0], c[1], c[2]], corn.status(catalog.assets[c[0]], c[1], c[2]), c[3])
    _done()


## The whole panel: one name for all kinds, the owner and the status, also after the
## server said that there is nothing to gather. The next thing does not keep the line.
func _test_corn_in_the_tooltip() -> void:
    var tip = load("res://scripts/object_tooltip.gd").new()
    root.add_child(tip)
    var world := FakeWorld.new()
    tip.world = world
    var node := Node2D.new()
    node.set_meta("asset_id", "corn4")
    node.set_meta("current_state", "stubble")
    tip._show_tooltip(node)
    _check("corn nobody owns is shown", tip._tooltip_panel.visible, true)
    node.set_meta("owner", "moses")
    tip._show_tooltip(node)
    _check("corn's name", tip._name_label.text, "Corn")
    _check("corn's owner", tip._owner_label.text, "Owner: Moses James")
    node.set_meta("object_id", "plant")
    tip._hovered_node = node
    tip._on_count_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(),
        "{\"gatherable\": false}".to_utf8_buffer(), HTTPRequest.new(), "plant")
    _check("corn's status", tip._berry_label.text if tip._berry_label.visible else "", "Stubble until spring")
    node.remove_meta("object_id")
    var editor := FakeEditor.new()
    tip.editor = editor
    tip._show_tooltip(node)
    _check("the editor tells the kinds apart", tip._name_label.text, "Corn 4")
    tip.editor = null
    node.set_meta("asset_id", "wheat")
    tip._show_tooltip(node)
    _check("the status is gone over wheat", tip._berry_label.visible, false)
    editor.free()
    node.free()
    world.free()
    tip.free()
    _done()
