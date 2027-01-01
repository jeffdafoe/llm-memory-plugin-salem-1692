extends SceneTree

## Headless harness for LLM-755: a click lands on a person only on their
## body, never on their sprite frame's empty margin, and never on the
## player's own character — so walk clicks near people walk. Also the
## occupation the popup shows under a villager's name (LLM-1717).
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/actor_click_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## world.gd is instantiated off-tree via
## .new() so _ready() never fires — the tooltip only uses its placed_npcs.

const TESTS := [
    "_test_body_not_frame",
    "_test_own_character_never_clicked",
    "_test_small_sprite_kept_in_its_frame",
    "_test_occupation_under_the_name",
]

const Villager = preload("res://tests/villager_fixture.gd")
const PACK := "/tilesets/test/one-sheet.png"
const TILE := 32.0

var _world: Node2D = null
var _tip: CanvasLayer = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = Villager.sheets()
    _world._npc_sheets[PACK] = _blank(128, 256)
    _world.objects_node = Node2D.new()
    _tip = CanvasLayer.new()
    _tip.set_script(load("res://scripts/actor_tooltip.gd"))
    root.add_child(_tip)
    _tip.world = _world
    _check_test_list()
    for t in TESTS:
        _current = t
        call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    _tip.free()
    for c in _world.placed_npcs.values():
        c.free()
    _world.objects_node.free()
    _world.free()
    print("\n[actor_click_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[actor_click_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _check_test_list() -> void:
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, TESTS.has(name), true)


func _blank(w: int, h: int) -> Texture2D:
    return ImageTexture.create_from_image(Image.create(w, h, false, Image.FORMAT_RGBA8))


func _pack() -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    return {"id": "p", "sheet": PACK, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}


## A person as world.gd places them: a container at the feet holding the sprite.
func _place(id: String, sprite: Dictionary, feet: Vector2) -> Node2D:
    var c := Node2D.new()
    c.position = feet
    c.add_child(_world._build_character_sprite(sprite))
    _world.placed_npcs[id] = c
    return c


func _clear() -> void:
    for c in _world.placed_npcs.values():
        c.free()
    _world.placed_npcs.clear()
    _tip.pc_actor_id = ""


## The canvas is not moved in this harness, so a screen point is a world point.
func _hit(at: Vector2) -> String:
    var node: Node2D = _tip._find_actor_at(at)
    if node == null:
        return ""
    for id in _world.placed_npcs:
        if _world.placed_npcs[id] == node:
            return str(id)
    return "?"


func _test_body_not_frame() -> void:
    _clear()
    var feet := Vector2(20 * TILE, 20 * TILE)
    _place("villager", Villager.sprite(), feet)
    _check("a click on the body finds them", _hit(feet + Vector2(0, -30)), "villager")
    _check("a click at the feet finds them", _hit(feet + Vector2(0, -2)), "villager")
    # Inside the frame, outside the body: these walk.
    _check("a tile and a half to the side walks", _hit(feet + Vector2(1.5 * TILE, -20)), "")
    _check("over the head walks", _hit(feet + Vector2(0, -75)), "")
    _check("a tile below the feet walks", _hit(feet + Vector2(0, TILE)), "")
    var pack_feet := Vector2(30 * TILE, 20 * TILE)
    _place("chef", _pack(), pack_feet)
    _check("a pack sprite's body finds them", _hit(pack_feet + Vector2(0, -30)), "chef")
    _check("beside a pack sprite walks", _hit(pack_feet + Vector2(0.8 * TILE, -10)), "")
    _done()


func _test_own_character_never_clicked() -> void:
    _clear()
    var feet := Vector2(20 * TILE, 20 * TILE)
    _place("me", Villager.sprite(), feet)
    _check("before the id is known, it is a person", _hit(feet + Vector2(0, -30)), "me")
    _tip.pc_actor_id = "me"
    _check("your own body walks", _hit(feet + Vector2(0, -30)), "")
    # Someone standing on top of you is still found.
    _place("visitor", Villager.sprite(), feet + Vector2(4, 0))
    _check("someone at your side is found", _hit(feet + Vector2(4, -30)), "visitor")
    _done()


func _test_small_sprite_kept_in_its_frame() -> void:
    # A 16 x 16 frame drawn at 1x, its feet at the frame's bottom middle: the
    # body box is cut to the picture.
    var box: Rect2 = _tip.body_rect(Vector2(100, 100), Vector2(-8, -16), Vector2(16, 16), Vector2.ONE)
    _check("cut to the frame", box, Rect2(Vector2(92, 84), Vector2(16, 16)))
    # The box is the same size whatever scale the sprite is drawn at.
    var at_one: Rect2 = _tip.body_rect(Vector2.ZERO, Vector2(-64, -88), Vector2(128, 128), Vector2.ONE)
    var at_two: Rect2 = _tip.body_rect(Vector2.ZERO, Vector2(-64, -82), Vector2(64, 64), Vector2(2, 2))
    _check("the body, 56 px above the feet to 4 below, at either scale", [at_one, at_two],
        [_tip.BODY_BOX, _tip.BODY_BOX])
    _done()


## What the popup shows under the name of a villager who arrives from the engine
## as this /agents row; "" when the line is hidden.
func _occupation_shown(row: Dictionary) -> String:
    _clear()
    var full := {"id": "v", "display_name": "V", "llm_memory_agent": "salem-vendor", "sprite": Villager.sprite()}
    full.merge(row, true)
    var api: Node = load("res://scripts/village_api.gd").new()
    _world._render_npc(api.normalize_agent(full))
    api.free()
    return _occupation_line()


func _occupation_line() -> String:
    _tip._show_panel_for(_world.placed_npcs["v"], Vector2.ZERO)
    return _tip._role_label.text if _tip._role_label.visible else ""


## LLM-1717: Lewis Walker is the wright, and he also plays the fiddle.
func _test_occupation_under_the_name() -> void:
    _check("the role, not the first attribute",
        _occupation_shown({"role": "wright", "attributes": ["fiddler", "worker"]}), "Wright")
    _check("a role of two words", _occupation_shown({"role": "cider maker", "attributes": ["merchant"]}), "Cider maker")
    _check("no role: the attribute that is an occupation",
        _occupation_shown({"attributes": ["businessowner", "dairykeeper"]}), "Dairykeeper")
    _check("no role: two that are none, then one that is",
        _occupation_shown({"attributes": ["businessowner", "forage_range", "merchant"]}), "Merchant")
    _check("an attribute of two words", _occupation_shown({"attributes": ["town_crier"]}), "Town crier")
    _occupation_shown({"attributes": ["businessowner", "merchant"]})
    _world.apply_npc_attributes_changed({"id": "v", "attributes": ["businessowner"]})
    _check("no role, the occupation taken away: no line", _occupation_line(), "")
    _occupation_shown({"role": "wright", "attributes": ["worker"]})
    _world.apply_npc_attributes_changed({"id": "v", "attributes": ["fiddler", "worker"]})
    _check("a new attribute leaves the role as it is", _occupation_line(), "Wright")
    _check("no role and no occupation: no line", _occupation_shown({"attributes": ["fiddler"]}), "")
    _check("nothing at all: no line", _occupation_shown({}), "")
    _check("a player: no line", _occupation_shown({"llm_memory_agent": "", "role": "wright"}), "")
    _clear()
    _done()
