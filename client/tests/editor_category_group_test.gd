extends SceneTree

## Headless harness for LLM-1572: a top heading over categories in the editor's
## list of things to place (client/scripts/catalog.gd, editor_panel.gd).
##
##   - the catalog puts an asset with a category_group under that group, and one
##     without a group under its category, as before;
##   - the panel lists groups and ungrouped categories together by name, all
##     closed; a group opens to its categories, and a category to its things.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/editor_category_group_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## Both scripts are instantiated off-tree via .new(), so _ready() never fires.

const TESTS := [
    "_test_the_catalog_splits_grouped_from_ungrouped",
    "_test_headings_are_by_name_and_closed",
    "_test_a_group_opens_to_its_categories_and_they_to_their_things",
]

const ASSETS := [
    {"id": "t1", "name": "Birch Tree", "category": "tree"},
    {"id": "b1", "name": "Bedroll", "category": "camp", "category_group": "scenes"},
    {"id": "b2", "name": "Camp Stool", "category": "camp", "category_group": "scenes"},
    {"id": "h1", "name": "Headstone 1", "category": "burying-ground", "category_group": "scenes"},
    {"id": "p1", "name": "Crate", "category": "prop"},
    # What lies on a closed road, which only the engine places (LLM-1629): in no list.
    {"id": "r1", "name": "Road mire", "category": "road-blockage"},
]

var _failures := 0
var _checks := 0
var _completed := {}


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    for name in TESTS:
        call(name)
        _completed[name] = true
    for name in TESTS:
        _check(_completed.has(name), "%s ran" % name)
    print("\n[editor_category_group_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[editor_category_group_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(ok: bool, what: String) -> void:
    _checks += 1
    if not ok:
        _failures += 1
        print("FAIL: " + what)


func _catalog() -> Node:
    var catalog: Node = load("res://scripts/catalog.gd").new()
    catalog._parse_catalog(ASSETS.duplicate(true))
    return catalog


## The panel's list, filled from ASSETS.
func _list() -> VBoxContainer:
    var panel: PanelContainer = load("res://scripts/editor_panel.gd").new()
    panel._catalog_container = VBoxContainer.new()
    var catalog := _catalog()
    panel._add_catalog_sections(catalog.categories, catalog.category_groups)
    return panel._catalog_container


## The heading of a section, which a margin may hold.
func _heading(section: Node) -> Button:
    var first := section.get_child(0)
    return first if first is Button else first.get_child(0)


## The sections of a list. The field tool's button in SCENES is none (LLM-1635).
func _sections(list: Node) -> Array:
    return list.get_children().filter(func(child): return not child is Button)


func _headings(list: Node) -> Array:
    return _sections(list).map(func(section): return _heading(section).text)


func _things(section: Node) -> Array:
    return section.get_child(1).get_children().map(func(item): return item.tooltip_text)


func _test_the_catalog_splits_grouped_from_ungrouped() -> void:
    var catalog := _catalog()
    _check(catalog.categories.keys() == ["tree", "prop"], "only ungrouped categories stay on top (got %s)" % str(catalog.categories.keys()))
    _check(catalog.category_groups.keys() == ["scenes"], "one group (got %s)" % str(catalog.category_groups.keys()))
    var scenes: Dictionary = catalog.category_groups.get("scenes", {})
    _check(scenes.get("camp", []).size() == 2, "both camp things are in scenes > camp")
    _check(scenes.get("burying-ground", []).size() == 1, "the headstone is in scenes > burying-ground")
    _check(catalog.assets.size() == ASSETS.size(), "every asset is still found by id")


func _test_headings_are_by_name_and_closed() -> void:
    var list := _list()
    _check(_headings(list) == ["PROP", "SCENES", "TREE"], "groups and categories together, by name (got %s)" % str(_headings(list)))
    for section in list.get_children():
        _check(not section.get_child(1).visible, "%s starts closed" % _heading(section).text)


func _test_a_group_opens_to_its_categories_and_they_to_their_things() -> void:
    var scenes := _list().get_child(1)
    var body: Control = scenes.get_child(1)
    _heading(scenes).pressed.emit()
    _check(body.visible, "a click opens SCENES")
    _check(_headings(body) == ["BURYING-GROUND", "CAMP"], "its categories, by name (got %s)" % str(_headings(body)))
    var camp: Node = _sections(body)[1]
    _check(not camp.get_child(1).visible, "CAMP is still closed")
    _heading(camp).pressed.emit()
    _check(camp.get_child(1).visible, "a click opens CAMP")
    _check(not _sections(body)[0].get_child(1).visible, "BURYING-GROUND stays closed")
    _check(_things(camp) == ["Bedroll", "Camp Stool"], "the camp's things (got %s)" % str(_things(camp)))
    _heading(scenes).pressed.emit()
    _check(not body.visible, "a second click closes SCENES")
