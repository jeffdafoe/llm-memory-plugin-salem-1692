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
    "_test_other_scenery_is_silent",
    "_test_a_name_wins",
    "_test_the_editor_shows_the_asset",
    "_test_a_forest_tree_says_its_logs",
]
const ASSETS := {
    "stake": {"name": "Survey Stake 2", "category": "survey"},
    "tree": {"name": "Birch Tree 2", "category": "tree"},
}

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


class FakeEditor extends CanvasLayer:
    var active := true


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


func _test_other_scenery_is_silent() -> void:
    _check("a tree with no name", _label("tree"), "")
    _done()


func _test_a_name_wins() -> void:
    _check("a stake with a name", _label("stake", "Goodman Cole's lot"), "Goodman Cole's lot")
    _done()


func _test_the_editor_shows_the_asset() -> void:
    _check("a stake in the editor", _label("stake", "", true), "Survey Stake 2")
    _done()
