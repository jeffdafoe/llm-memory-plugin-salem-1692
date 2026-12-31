extends SceneTree

## Headless harness for the Your Pack item actions (LLM-800,
## client/scripts/inventory_panel.gd) and the player's own duck quacking
## (client/scripts/familiar_quack.gd).
##
## Covers: a tap on a good's icon opens its card (LLM-1645) in the middle of the screen,
## with arrows to the other goods (LLM-1651), and a poll keeps it open; the card of a good with actions has one button per action with its label and
## one without has none; the room key; a press emits item_action_requested and disables the
## buttons until action_finished; a refusal draws nothing in the pack (main.gd
## pops it up as a notice, LLM-798); the duck quacks once on coming to rest beside its owner,
## not while walking, not for someone else's duck, not when the owner is indoors.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/inventory_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const PANEL_PATH := "res://scripts/inventory_panel.gd"
const QUACK_PATH := "res://scripts/familiar_quack.gd"

const TESTS := [
    "_test_rows_draw_their_action_buttons",
    "_test_press_requests_and_waits",
    "_test_refusal_is_not_drawn_in_the_pack",
    "_test_success_redraws_from_the_answer",
    "_test_older_poll_does_not_undo_the_answer",
    "_test_ui_panel_covers_the_popover",
    "_test_own_duck_quacks_on_arrival",
    "_test_own_duck_quacks_when_you_set_off",
    "_test_duck_keeps_watch_when_you_rest_or_sleep",
    "_test_agents_load_tags_the_own_duck",
    "_test_no_quack_walking_indoors_or_for_another",
    "_test_is_beside",
    "_test_follow_reach_boundary",
    "_test_tent_rows",
    "_test_food_and_drink_rows",
    "_test_lantern_rows",
    "_test_close_button_closes",
    "_test_ward_rows",
    "_test_card",
    "_test_card_in_the_middle",
    "_test_arrows",
    "_test_press_beside_the_card",
    "_test_card_keys",
    "_test_phone_turned_with_a_card_open",
    "_test_grid",
    "_test_room_key",
    "_test_full_pack_scrolls",
    "_test_card_real_clicks",
    "_test_poll_between_press_and_release",
    "_test_another_card_while_an_action_is_asked",
]

const ITEMS := [
    {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": []},
    {"item_kind": "duck_pendant", "display_label": "Duck pendant", "quantity": 1, "category": "charm", "actions": ["wear"]},
    {"item_kind": "silver_locket", "display_label": "Silver locket", "quantity": 1, "category": "charm", "actions": ["remove"]},
    {"item_kind": "parchment", "display_label": "Parchment", "quantity": 3, "category": "writing"},
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    await _run_all()
    _check_all_tests_ran()
    print("\n[inventory_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[inventory_panel_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        await call(t)


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


func _panel(log: Array) -> Control:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.item_action_requested.connect(func(kind: String, action: String): log.append("%s:%s" % [kind, action]))
    p.set_inventory(ITEMS)
    p.show_at(Rect2(600, 0, 32, 32))
    return p


## The kinds in the grid, as they lie.
func _kinds(p: Control) -> Array:
    var out: Array = []
    for row in p._content.get_children():
        if row is HBoxContainer and not row.is_queued_for_deletion():
            for tile in row.get_children():
                out.append(_kind_of(p, tile))
    return out


## A tile has no words. Its icon is named after its kind.
func _kind_of(_p: Control, tile: Control) -> String:
    return (tile.get_child(0) as TextureRect).texture.resource_path.get_file().get_basename()


func _tile(p: Control, kind: String) -> Control:
    for row in p._content.get_children():
        if row is HBoxContainer and not row.is_queued_for_deletion():
            for tile in row.get_children():
                if _kind_of(p, tile) == kind:
                    return tile
    return null


func _card(p: Control) -> PanelContainer:
    if not p._card_layer.is_visible_in_tree():
        return null
    for child in p._card_place.get_children():
        if child is PanelContainer and not child.is_queued_for_deletion():
            return child
    return null


## The words on the open card, top to bottom.
func _card_words(p: Control) -> Array:
    var out: Array = []
    if _card(p) != null:
        for child in _card(p).find_child("Words", true, false).get_children():
            if child is Label:
                out.append(child.text)
    return out


## The actions, without the arrows.
func _card_buttons(p: Control) -> Array:
    if _card(p) == null:
        return []
    return _card(p).find_children("*", "Button", true, false).filter(func(b): return not b.name in ["Back", "Forward"])


func _arrow(p: Control, called: String) -> Button:
    return null if _card(p) == null else _card(p).find_child(called, true, false)


## label text -> [button texts] for every good: each card is opened in turn.
func _rows(p: Control) -> Dictionary:
    var out := {}
    var was: String = p._open_id
    for entry in p._items:
        p._open_id = str(entry["item_kind"])
        p._rebuild()
        if _card(p) != null:
            out[_card_words(p)[0]] = _card_buttons(p).map(func(b): return b.text)
    p._open_id = was
    p._rebuild()
    return out


## The first button on a good's card, which is opened for it.
func _button(p: Control, label: String) -> Button:
    for entry in p._items:
        if entry["display_label"] == label:
            p._open_id = str(entry["item_kind"])
            p._rebuild()
            var buttons := _card_buttons(p)
            return null if buttons.is_empty() else buttons[0]
    return null


func _note_text(p: Control) -> String:
    for child in p._content.get_children():
        if not child.is_queued_for_deletion() and child is Label and child.autowrap_mode != TextServer.AUTOWRAP_OFF:
            return child.text
    return ""


func _test_rows_draw_their_action_buttons() -> void:
    var p := _panel([])
    var rows := _rows(p)
    _check("bread: no buttons", rows.get("Bread"), [])
    _check("duck pendant: Wear", rows.get("Duck pendant"), ["Wear"])
    _check("silver locket worn: Remove", rows.get("Silver locket"), ["Remove"])
    _check("no actions key: no buttons", rows.get("Parchment"), [])
    p.free()
    _done()


func _test_press_requests_and_waits() -> void:
    var log: Array = []
    var p := _panel(log)
    _button(p, "Duck pendant").pressed.emit()
    _check("press asks to wear the duck pendant", log, ["duck_pendant:wear"])
    _check("buttons wait while it is asked", _button(p, "Silver locket").disabled, true)
    _button(p, "Silver locket").pressed.emit()
    _check("a press while waiting asks nothing", log.size(), 1)
    p.action_finished()
    _check("answered: buttons back", _button(p, "Silver locket").disabled, false)
    _check("success: no line", _note_text(p), "")
    p.free()
    _done()


func _test_refusal_is_not_drawn_in_the_pack() -> void:
    var p := _panel([])
    _button(p, "Duck pendant").pressed.emit()
    p.action_finished()
    _check("refused: no line in the pack", _note_text(p), "")
    _check("refused: buttons back", _button(p, "Duck pendant").disabled, false)
    p.close()
    p.free()
    _done()


func _test_success_redraws_from_the_answer() -> void:
    var log: Array = []
    var p := _panel(log)
    _button(p, "Duck pendant").pressed.emit()
    var after: Array = ITEMS.duplicate(true)
    after[1]["actions"] = ["remove"]
    p.action_finished(after)
    _check("the row shows Remove at once", _rows(p).get("Duck pendant"), ["Remove"])
    _check("and it is pressable", _button(p, "Duck pendant").disabled, false)
    _button(p, "Duck pendant").pressed.emit()
    _check("a second press asks to remove, not to wear again", log, ["duck_pendant:wear", "duck_pendant:remove"])
    p.action_finished(after)
    p.free()
    _done()


## /pc/me sent before the Wear, answered after it: the rows stay as the Wear's
## answer left them. A poll sent later still lands.
func _test_older_poll_does_not_undo_the_answer() -> void:
    var p := _panel([])
    # /pc/me number 5 is in flight when the Wear's answer arrives.
    _button(p, "Duck pendant").pressed.emit()
    var after: Array = ITEMS.duplicate(true)
    after[1]["actions"] = ["remove"]
    p.action_finished(after, 5)
    p.set_inventory(ITEMS, 5)
    _check("the poll already in flight is dropped", _rows(p).get("Duck pendant"), ["Remove"])
    p.set_inventory(ITEMS, 4)
    _check("an even older one too", _rows(p).get("Duck pendant"), ["Remove"])
    p.set_inventory(ITEMS, 6)
    _check("a later poll lands", _rows(p).get("Duck pendant"), ["Wear"])
    p.set_inventory(after)
    _check("an unstamped update lands", _rows(p).get("Duck pendant"), ["Remove"])
    p.free()
    _done()


## main.gd registers ui_panel() with the camera so a press on a row button is
## not also a walk: it must cover the buttons while open and drop out closed.
func _test_ui_panel_covers_the_popover() -> void:
    var p := _panel([])
    var ui: Control = p.ui_panel()
    p.toggle_card("duck_pendant")
    for i in 3:
        await process_frame
    var b: Button = _card_buttons(p)[0]
    _check("open: visible to the camera", ui.is_visible_in_tree(), true)
    _check("open: the card's layer covers its button", [p.card_layer().is_visible_in_tree(), p.card_layer().get_global_rect().has_point(b.get_global_rect().get_center())], [true, true])
    p.toggle_card("duck_pendant")
    _check("card closed: only the pack", [ui.is_visible_in_tree(), p.card_layer().is_visible_in_tree()], [true, false])
    p.close()
    _check("closed: out of the camera's way", ui.is_visible_in_tree(), false)
    p.free()
    _done()


## A stand-in world: just the placed_npcs map familiar_quack reads.
func _world() -> Node2D:
    var s := GDScript.new()
    s.source_code = "extends Node2D\nvar placed_npcs := {}\n"
    s.reload()
    var w := Node2D.new()
    w.set_script(s)
    root.add_child(w)
    return w


func _actor(w: Node2D, id: String, pos: Vector2, familiar_of := "") -> Node2D:
    var c := Node2D.new()
    c.position = pos
    c.set_meta("npc_id", id)
    if familiar_of != "":
        c.set_meta("familiar_of", familiar_of)
    w.add_child(c)
    w.placed_npcs[id] = c
    return c


func _quacker(w: Node2D, pc_id: String, log: Array) -> Node:
    var q: Node = load(QUACK_PATH).new()
    q.world = w
    q.pc_actor_id = pc_id
    q.quacked.connect(func(kind: String): log.append(kind))
    return q


func _test_own_duck_quacks_on_arrival() -> void:
    var w := _world()
    _actor(w, "pc", Vector2(1000, 1000))
    var duck := _actor(w, "fam-1", Vector2(0, 1000), "pc")
    var log: Array = []
    var q := _quacker(w, "pc", log)
    q._process(0.1)
    _check("far off: quiet", log.size(), 0)
    duck.set_meta("walking", {})
    duck.position = Vector2(1040, 1000)
    q._process(0.1)
    _check("beside but still walking: quiet", log.size(), 0)
    duck.remove_meta("walking")
    q._process(0.1)
    _check("comes to rest beside: one quack", log.size(), 1)
    q._process(100.0)
    _check("standing together: no more quacks (LLM-804, no timer)", log.size(), 1)
    q.free()
    w.free()
    _done()


## LLM-812: the duck quacks when IT sets off after the player — the player sets
## off with it beside them outdoors, and it starts walking within FOLLOW_WINDOW.
## The player setting off alone is quiet; a potter while the player stands is
## quiet; a duck that starts too late, or was far off, is quiet; MIN_GAP holds.
func _test_own_duck_quacks_when_you_set_off() -> void:
    var w := _world()
    var pc := _actor(w, "pc", Vector2(1000, 1000))
    var duck := _actor(w, "fam-1", Vector2(1040, 1000), "pc")
    var log: Array = []
    var q := _quacker(w, "pc", log)
    q._process(0.1)
    _check("arrival quack", log.size(), 1)
    q._process(5.0)
    pc.set_meta("walking", {})
    q._process(0.1)
    _check("the player sets off: the duck has not moved yet, quiet", log.size(), 1)
    q._process(2.0)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("the duck sets off after him: a quack", log.size(), 2)
    q._process(0.5)
    _check("still walking: no more", log.size(), 2)
    pc.remove_meta("walking")
    duck.remove_meta("walking")
    q._process(5.0)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("a potter while he stands: quiet", log.size(), 2)
    duck.remove_meta("walking")
    q._process(5.0)
    pc.set_meta("walking", {})
    q._process(0.1)
    q._process(q.FOLLOW_WINDOW + 1.0)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("the duck starts after the window: quiet", log.size(), 2)
    pc.remove_meta("walking")
    duck.remove_meta("walking")
    q._process(5.0)
    duck.position = Vector2(2000, 1000)
    pc.set_meta("walking", {})
    q._process(0.1)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("he sets off with the duck far off: quiet", log.size(), 2)
    pc.remove_meta("walking")
    duck.remove_meta("walking")
    duck.position = Vector2(1040, 1000)
    q._process(0.5)
    pc.set_meta("walking", {})
    q._process(0.1)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("back beside him, he sets off and it follows: a quack", log.size(), 3)
    pc.remove_meta("walking")
    duck.remove_meta("walking")
    q._process(0.5)
    pc.set_meta("walking", {})
    q._process(0.1)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("again inside MIN_GAP: quiet", log.size(), 3)
    # Code review: a short step that ends beside the duck, then a potter inside
    # the window, is not a follow.
    pc.remove_meta("walking")
    duck.remove_meta("walking")
    q._process(5.0)
    pc.set_meta("walking", {})
    q._process(0.1)
    pc.remove_meta("walking")
    pc.position = Vector2(1040 + 32, 1000)
    q._process(0.5)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("a step then a potter inside the window: quiet", log.size(), 3)
    # A walk that stops past FOLLOW_REACH: the duck sets off after the player
    # has stopped, and that is following.
    duck.remove_meta("walking")
    pc.position = Vector2(1000, 1000)
    q._process(5.0)
    pc.set_meta("walking", {})
    q._process(0.1)
    pc.remove_meta("walking")
    pc.position = Vector2(1040 + 4 * 32, 1000)
    q._process(1.0)
    duck.set_meta("walking", {})
    q._process(0.1)
    _check("he stops past its reach, then it follows: a quack", log.size(), 4)
    q.free()
    w.free()
    _done()


func _test_duck_keeps_watch_when_you_rest_or_sleep() -> void:
    var w := _world()
    var pc := _actor(w, "pc", Vector2(1000, 1000))
    var duck := _actor(w, "fam-1", Vector2(1040, 1000), "pc")
    var log: Array = []
    var q := _quacker(w, "pc", log)
    q._process(0.1)
    _check("arrival", log, ["quack"])
    pc.set_meta("inside", true)
    q.pc_slept()
    q._process(1.0)
    _check("lying down: not yet", log, ["quack"])
    q._process(1.5)
    _check("lying down: the watch quack, indoors too", log, ["quack", "watch"])
    q._process(10.0)
    _check("only once", log.size(), 2)
    pc.set_meta("inside", false)
    q.set_dwelling(PackedStringArray(["tiredness"]))
    q._process(2.5)
    _check("starts to rest: the watch quack", log, ["quack", "watch", "watch"])
    q.set_dwelling(PackedStringArray(["tiredness"]))
    q._process(2.5)
    _check("a rest under way: no repeat", log.size(), 3)
    q.set_dwelling(PackedStringArray(["thirst"]))
    q._process(2.5)
    _check("drinking is not resting", log.size(), 3)
    duck.position = Vector2(2000, 1000)
    q.set_dwelling(PackedStringArray(["tiredness"]))
    q._process(2.5)
    _check("duck far off: quiet", log.size(), 3)
    q.free()
    w.free()
    _done()


## LLM-810: the duck as the client really loads it — an /api/village/agents row
## through VillageApi.normalize_agent and world._render_npc — keeps its owner, so
## the player's own duck quacks. normalize_agent forwards a fixed list of fields,
## and familiar_of was missing from it: every loaded duck had no owner.
func _test_agents_load_tags_the_own_duck() -> void:
    var world = load("res://scripts/world.gd").new()
    var objects := Node2D.new()
    objects.name = "Objects"
    world.add_child(objects)
    root.add_child(world)
    var sheet := "tilesets/test/duck.png"
    world._npc_sheets[sheet] = ImageTexture.create_from_image(Image.create(192, 352, false, Image.FORMAT_RGBA8))
    var row := {"id": "fam-1", "display_name": "Jefferey's duck", "kind": "decorative", "state": "idle",
        "x": 80, "y": 120, "facing": "south", "familiar_of": "pc",
        "sprite": {"id": "s", "name": "Duck (mallard)", "sheet": sheet, "frame_width": 32, "frame_height": 32,
            "render_scale": 1.0, "behaviors": ["waterfowl", "ambient"], "animations": []}}
    world._render_npc(root.get_node("VillageApi").normalize_agent(row))
    var duck: Node2D = world.placed_npcs.get("fam-1")
    _check("the loaded duck knows its owner", str(duck.get_meta("familiar_of", "")) if duck != null else "<not rendered>", "pc")
    var pc := Node2D.new()
    pc.position = duck.position + Vector2(32, 0) if duck != null else Vector2.ZERO
    world.add_child(pc)
    world.placed_npcs["pc"] = pc
    var log: Array = []
    var q := _quacker(world, "pc", log)
    q._process(0.1)
    _check("and quacks beside its owner", log, ["quack"])
    q.free()
    world.free()
    _done()


func _test_no_quack_walking_indoors_or_for_another() -> void:
    var w := _world()
    var pc := _actor(w, "pc", Vector2(1000, 1000))
    _actor(w, "fam-2", Vector2(1040, 1000), "someone-else")
    var log: Array = []
    var q := _quacker(w, "pc", log)
    q._process(0.1)
    _check("another's duck beside: quiet", log.size(), 0)
    _actor(w, "fam-1", Vector2(1032, 1000), "pc")
    pc.set_meta("inside", true)
    q._process(0.1)
    _check("owner indoors: quiet", log.size(), 0)
    pc.set_meta("inside", false)
    q._process(0.1)
    _check("owner out: quacks", log.size(), 1)
    q.free()
    w.free()
    _done()


func _test_is_beside() -> void:
    var Q = load(QUACK_PATH)
    _check("3 tiles: beside", Q.is_beside(Vector2(0, 0), Vector2(96, 96)), true)
    _check("4 tiles: not", Q.is_beside(Vector2(0, 0), Vector2(128, 0)), false)
    _done()


## LLM-813: the follow cut-off sits between 2 and 3 tiles. The engine potters the
## duck on the ring exactly 2 out from a standing owner (FamiliarFollowRadius), so
## 2 tiles must not count as "past its reach" and 3 must — on either axis and
## the diagonal, statically and through _process (stop at 2: a potter, quiet;
## stop at 3: a follow, a quack).
func _test_follow_reach_boundary() -> void:
    var Q = load(QUACK_PATH)
    var o := Vector2(1000, 1000)
    for step in [Vector2(1, 0), Vector2(0, 1), Vector2(-1, 0), Vector2(0, -1), Vector2(1, 1), Vector2(-1, -1), Vector2(1, -1), Vector2(-1, 1)]:
        _check("2 tiles %s: within reach" % step, Q.beyond_follow_reach(o, o + step * 64.0), false)
        _check("3 tiles %s: past reach" % step, Q.beyond_follow_reach(o, o + step * 96.0), true)
    for c in [[2, 0], [3, 1]]:
        var w := _world()
        var pc := _actor(w, "pc", Vector2(1000, 1000))
        var duck := _actor(w, "fam-1", Vector2(1032, 1000), "pc")
        var log: Array = []
        var q := _quacker(w, "pc", log)
        q._process(0.1)
        q._process(5.0)
        log.clear()
        pc.set_meta("walking", {})
        q._process(0.1)
        pc.remove_meta("walking")
        pc.position = duck.position + Vector2(int(c[0]) * 32.0, 0)
        q._process(0.5)
        duck.set_meta("walking", {})
        q._process(0.1)
        _check("stopped %d tiles from the duck, then it walks" % int(c[0]), log.size(), int(c[1]))
        q.free()
        w.free()
    _done()


## LLM-798: the carried tent offers Pitch; a pitched tent is a count-less row
## that offers Strike and asks for it.
func _test_tent_rows() -> void:
    var log: Array = []
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.item_action_requested.connect(func(kind: String, action: String): log.append("%s:%s" % [kind, action]))
    p.set_inventory([{"item_kind": "tent", "display_label": "Tent", "quantity": 1, "capabilities": ["shelter"], "actions": ["pitch"]}])
    p.show_at(Rect2(600, 0, 32, 32))
    _check("carried tent: Pitch", _rows(p).get("Tent"), ["Pitch"])
    p.set_inventory([{"item_kind": "tent", "display_label": "Tent — pitched by the Inn", "quantity": 0, "pitched": true, "uncounted": true, "actions": ["strike"]}])
    _check("pitched tent: a row with Strike", _rows(p).get("Tent — pitched by the Inn"), ["Strike"])
    p.toggle_card("tent")
    _check("pitched tent: no number, and its card says where, and nothing of how many",
        [_tile(p, "tent").get_child_count(), _card_words(p)], [1, ["Tent — pitched by the Inn"]])
    _button(p, "Tent — pitched by the Inn").pressed.emit()
    _check("Strike asks for strike", log, ["tent:strike"])
    # An admin's map (LLM-1615).
    p.action_finished([{"item_kind": "village_map", "display_label": "Map of Salem", "quantity": 0, "uncounted": true, "actions": ["open"]}])
    _check("the map: its own icon, and Open", [_kinds(p), _rows(p)], [["village_map"], {"Map of Salem": ["Open"]}])
    # Maps as goods (LLM-1646): each has the map's icon, and only that of this village opens.
    var there := "The whole of Beverly on one sheet. You can open it when you are there."
    p.set_inventory([
        {"item_kind": "map", "display_label": "Map of Salem", "quantity": 1, "category": "gear", "capabilities": ["portable", "map"], "actions": ["open"]},
        {"item_kind": "map~beverly", "display_label": "Map of Beverly", "quantity": 1, "category": "material", "capabilities": ["portable", "map"], "actions": [], "description": there},
        {"item_kind": "eel_pie~beverly", "display_label": "Eel pie of Beverly", "quantity": 1, "category": "material", "capabilities": ["portable"], "actions": []},
    ])
    _check("maps of two villages", [_kinds(p), _rows(p)],
        [["village_map", "unknown", "village_map"], {"Map of Salem": ["Open"], "Eel pie of Beverly": [], "Map of Beverly": []}])
    p.toggle_card("map~beverly")
    _check("the card of the other one says why it has no button", _card_words(p), ["Map of Beverly", there])
    p.set_inventory([{"item_kind": "bread", "display_label": "Bread", "quantity": 0, "actions": []}])
    _check("an empty row that is not a tent stays hidden", _rows(p).has("Bread"), false)
    p.free()
    _done()


## LLM-888: food offers Eat, a drink Drink, and each press asks for it.
func _test_food_and_drink_rows() -> void:
    var log: Array = []
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.item_action_requested.connect(func(kind: String, action: String): log.append("%s:%s" % [kind, action]))
    p.set_inventory([
        {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": ["eat"]},
        {"item_kind": "ale", "display_label": "Ale", "quantity": 1, "category": "drink", "actions": ["drink"]},
    ])
    p.show_at(Rect2(600, 0, 32, 32))
    _check("bread: Eat", _rows(p).get("Bread"), ["Eat"])
    _check("ale: Drink", _rows(p).get("Ale"), ["Drink"])
    _button(p, "Bread").pressed.emit()
    p.action_finished()
    _button(p, "Ale").pressed.emit()
    _check("presses ask to eat and to drink", log, ["bread:eat", "ale:drink"])
    p.action_finished()
    p.free()
    _done()


## LLM-846: Light and Put out on the lantern; a part-burned candle says so.
func _test_lantern_rows() -> void:
    var log: Array = []
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.item_action_requested.connect(func(kind: String, action: String): log.append("%s:%s" % [kind, action]))
    p.set_inventory([
        {"item_kind": "horn_lantern", "display_label": "Horn lantern", "quantity": 1, "category": "gear", "actions": ["light"]},
        {"item_kind": "tallow_candle", "display_label": "Tallow candle", "quantity": 2, "category": "gear", "actions": []},
    ])
    p.show_at(Rect2(600, 0, 32, 32))
    _check("lantern: Light", _rows(p).get("Horn lantern"), ["Light"])
    _check("candle: no buttons", _rows(p).get("Tallow candle"), [])
    _button(p, "Horn lantern").pressed.emit()
    _check("press asks to light", log, ["horn_lantern:light"])
    p.action_finished([
        {"item_kind": "horn_lantern", "display_label": "Horn lantern", "quantity": 1, "category": "gear", "actions": ["put_out"]},
    ])
    _check("lit lantern: Put out", _rows(p).get("Horn lantern"), ["Put out"])
    p.set_inventory([
        {"item_kind": "horn_lantern", "display_label": "Horn lantern", "quantity": 1, "category": "gear", "actions": ["light"], "candle_left_minutes": 150},
    ])
    _check("part-burned candle: says so", _rows(p).get("Horn lantern"), ["Light (candle part burned)"])
    p.free()
    _done()


## LLM-888: the header's × closes the pack, empty or not.
func _test_close_button_closes() -> void:
    for items in [ITEMS, []]:
        var p: Control = load(PANEL_PATH).new()
        root.add_child(p)
        var closed := [0]
        p.closed.connect(func(): closed[0] += 1)
        p.set_inventory(items)
        p.show_at(Rect2(600, 0, 32, 32))
        var x: Button = p._head.get_child(0).get_child(2)
        _check("%d rows: the header has a button" % items.size(), x != null, true)
        if x != null:
            _check("%d rows: it reads ×" % items.size(), x.text, "×")
            x.pressed.emit()
        _check("%d rows: the press closes the pack" % items.size(), p.visible, false)
        _check("%d rows: closed once" % items.size(), closed[0], 1)
        p.free()
    _done()


## A press on c and its release `far` px lower, having been `out` px lower.
func _drag(c: Control, far: float, out := 0.0) -> void:
    for pressed in [true, false]:
        if not pressed and out > 0.0:
            var motion := InputEventMouseMotion.new()
            motion.global_position = Vector2(50, 50 + out)
            c.gui_input.emit(motion)
        var event := InputEventMouseButton.new()
        event.button_index = MOUSE_BUTTON_LEFT
        event.pressed = pressed
        event.global_position = Vector2(50, 50 if pressed else 50 + far)
        c.gui_input.emit(event)


## LLM-1410: more rows than the screen holds scroll under the title, and the
## pack stays under its button; a short pack has no scroll and shrinks again.
func _test_full_pack_scrolls() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    var many: Array = []
    for i in 100:
        many.append({"item_kind": "good%d" % i, "display_label": "Good %d" % i, "quantity": 1, "actions": ["eat"]})
    p.set_inventory(many)
    p.show_at(Rect2(600, 0, 32, 32))
    for i in 4:
        await process_frame
    var screen: Vector2 = p.get_viewport_rect().size
    _check("full: hangs under its button", p._panel.position.y, 36.0)
    _check("full: ends on the screen", p._panel.get_global_rect().end.y <= screen.y, true)
    _check("full: the rows scroll", p._content.size.y > p._scroll.size.y, true)
    _check("full: the title stays", p._head.is_visible_in_tree(), true)
    p.toggle_card("good99")
    for i in 5:
        await process_frame
    _check("full: the last good comes into view", p._scroll.get_global_rect().grow(1.0).encloses(_tile_at(p, 99).get_global_rect()), true)
    p.step_card(1)
    for i in 5:
        await process_frame
    _check("full: round to the first, which comes into view",
        [_card_words(p)[0], p._scroll.get_global_rect().grow(1.0).encloses(_tile_at(p, 0).get_global_rect())], ["Good 0", true])
    p.toggle_card("good0")
    p.toggle_card("good99")
    p.toggle_card("good99")
    # A long card on a phone held upright: all of it is on the screen, and its last button
    # takes a press, still after a poll.
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    guard._upright = true
    var window: Vector2i = root.size
    root.size = Vector2i(720, 1280)     # headless, it opens far smaller
    many[99].merge({"description": "A brown stoneware jug with a bearded face on its neck, come over from the Rhineland by way of London. Country people bury one by the hearth to turn ill-wishing away.",
        "actions": ["hang", "bury", "light"]}, true)
    p.set_inventory(many)
    p.toggle_card("good99")
    for i in 5:
        await process_frame
    p.set_inventory(many.duplicate(true))
    for i in 2:
        await process_frame
    var last: Button = _card_buttons(p)[-1]
    _check("full, upright: all of the card is on the screen", p.get_viewport_rect().encloses(_card(p).get_global_rect()), true)
    var asked: Array = []
    p.item_action_requested.connect(func(_kind: String, action: String): asked.append(action))
    _click(last.get_global_rect().get_center())
    _check("full, upright: and takes a press", asked, ["light"])
    p.action_finished()
    p.toggle_card("good99")
    root.size = window
    guard._touch_text = false
    guard._upright = false
    p.set_inventory(ITEMS)
    for i in 4:
        await process_frame
    _check("short: no scroll", p._content.size.y <= p._scroll.size.y, true)
    _check("short: small again", p._panel.size.y < screen.y / 2.0, true)
    var small: float = p._panel.size.y
    p.set_inventory(many)
    p.set_inventory(ITEMS)
    for i in 4:
        await process_frame
    _check("full and short in one frame: small", p._panel.size.y, small)
    p.free()
    _done()


## LLM-1645, LLM-894: a tap on an icon opens the good's card; a second tap closes it, a
## tap on another opens that one instead, and a poll keeps it open.
func _test_card() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    var items := [
        {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": ["eat"],
            "description": "A round loaf."},
        {"item_kind": "tent", "display_label": "Tent", "quantity": 1, "category": "gear", "actions": ["pitch"],
            "description": "A canvas tent."},
        {"item_kind": "nail", "display_label": "Nails", "quantity": 1, "category": "tool", "actions": []},
    ]
    p.set_inventory(items)
    p.show_at(Rect2(600, 0, 32, 32))
    _check("closed at first", _card(p), null)
    _drag(_tile(p, "bread"), 40.0)
    _check("a drag that begins on an icon opens nothing", _card(p), null)
    _drag(_tile(p, "bread"), 0.0, 40.0)
    _check("nor one that comes back to it", _card(p), null)
    _drag(_tile(p, "bread"), 0.0)
    _check("a tap opens it: name, how many, description", _card_words(p), ["Bread", "You have 2.", "A round loaf."])
    _check("and what can be done", _card_buttons(p).map(func(b): return b.text), ["Eat"])
    _drag(_tile(p, "tent"), 0.0)
    _check("a tap on another opens that one instead", _card_words(p), ["Tent", "A canvas tent."])
    _drag(_tile(p, "nail"), 0.0)
    _check("one with no description and no actions", [_card_words(p), _card_buttons(p)], [["Nails"], []])
    _drag(_tile(p, "tent"), 0.0)
    p.set_inventory(items)
    _check("a poll keeps it open", _card_words(p), ["Tent", "A canvas tent."])
    p.set_inventory([items[0]])
    _check("its good is gone: closed", _card(p), null)
    p.set_inventory(items)
    _check("the good is back: still closed", _card(p), null)
    _drag(_tile(p, "tent"), 0.0)
    _drag(_tile(p, "tent"), 0.0)
    _check("a second tap closes it", _card(p), null)
    _drag(_tile(p, "bread"), 0.0)
    p.close()
    p.show_at(Rect2(600, 0, 32, 32))
    _check("closing the pack closes it", _card(p), null)
    p.free()
    _done()


## The good at this place of the grid.
func _tile_at(p: Control, at: int) -> Control:
    var rows: Array = p._content.get_children().filter(func(n): return n is HBoxContainer and not n.is_queued_for_deletion())
    return rows[at / 5].get_child(at % 5)


func _key(code: Key, echo := false) -> void:
    var ev := InputEventKey.new()
    ev.keycode = code
    ev.pressed = true
    ev.echo = echo
    root.push_input(ev, true)


## The longest description of the live catalog, on each kind of screen: the card is in the
## middle, all of it on the screen, its words and its foot inside it. The arrows are a
## finger's size and stay where they are from a long card to a short one.
func _test_card_in_the_middle() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var window: Vector2i = root.size
    var items := [
        {"item_kind": "ale", "display_label": "Ale", "quantity": 1, "category": "a"},
        {"item_kind": "salt", "display_label": "Salt", "quantity": 12, "category": "b", "actions": ["eat"], "description": "Coarse bay salt in a canvas sack, up from the Boston docks — a pinch turns a plain pot into a good one."},
        {"item_kind": "witch_bottle", "display_label": "Witch bottle", "quantity": 2, "category": "c", "actions": ["bury"],
            "description": "A brown stoneware jug with a bearded face on its neck, come over from the Rhineland by way of London. Country people bury one by the hearth to turn ill-wishing away."},
    ]
    for layout in [["desktop", false, false, Vector2i(1280, 720)], ["sideways", true, false, Vector2i(1560, 720)], ["upright", true, true, Vector2i(720, 1280)]]:
        guard._touch_text = layout[1]
        guard._upright = layout[2]
        root.size = layout[3]
        var p: Control = load(PANEL_PATH).new()
        root.add_child(p)
        p.set_inventory(items)
        p.show_at(Rect2(600, 0, 32, 32))
        var arrows: Array = []
        for kind in ["ale", "salt", "witch_bottle"]:
            p.toggle_card(kind)
            for i in 4:
                await process_frame
            var on := "%s, %s" % [layout[0], kind]
            var card: Rect2 = _card(p).get_global_rect()
            var screen: Rect2 = p.get_viewport_rect()
            _check("%s: in the middle" % on, card.get_center().distance_to(screen.get_center()) < 1.5, true)
            _check("%s: on the screen" % on, screen.encloses(card), true)
            for part in _card(p).find_child("Words", true, false).get_children() + _card(p).find_child("Foot", true, false).get_children():
                _check("%s: %s is inside it" % [on, part], card.encloses(part.get_global_rect()), true)
            arrows.append(_arrow(p, "Forward").get_global_rect())
        _check("%s: the arrow is for a finger" % layout[0], arrows[0].size.x >= 44.0 and arrows[0].size.y >= 44.0, true)
        _check("%s: and stays from none to three lines" % layout[0], arrows[0], arrows[1])
        p.free()
    root.size = window
    guard._touch_text = false
    guard._upright = false
    _done()


## The arrows go through the pack in its order, and round. With one good there are none.
func _test_arrows() -> void:
    var p := _panel([])
    p.set_lodging("Inn", "for 3 more nights")
    p.toggle_card("lodging:room_key")
    var seen: Array = []
    for i in 6:
        seen.append(_card_words(p)[0])
        _arrow(p, "Forward").pressed.emit()
    _check("forward: the pack's order, and round", seen, ["Room key, Inn", "Duck pendant", "Silver locket", "Bread", "Parchment", "Room key, Inn"])
    _arrow(p, "Back").pressed.emit()
    _arrow(p, "Back").pressed.emit()
    _check("back, round to the last", _card_words(p)[0], "Parchment")
    _check("the pack shows which one is open", _tile(p, "parchment").get_theme_stylebox("panel").border_color, p.COLOR_QTY)
    p.set_lodging("", "")
    p.set_inventory([ITEMS[1]])
    p.toggle_card("duck_pendant")
    _check("one good: no arrows, and its action", [_arrow(p, "Back") == null, _arrow(p, "Forward") == null, _card_buttons(p).size()], [true, true, 1])
    p.step_card(1)
    _check("and nowhere to go", _card_words(p), ["Duck pendant"])
    p.set_inventory([ITEMS[0]])
    p.toggle_card("bread")
    _check("one good, no action: no foot", _card(p).find_child("Foot", true, false), null)
    p.free()
    _done()


## Real presses. Beside the card: back to the pack, and only the next one closes that. An
## icon and the × of the pack behind still take theirs, but not where the card lies on them.
func _test_press_beside_the_card() -> void:
    var window: Vector2i = root.size
    root.size = Vector2i(1280, 720)
    var p := _panel([])
    p.show_at(Rect2(1200, 0, 32, 32))
    var state := func() -> Array: return [p.visible, _card_words(p).slice(0, 1)]
    var settle := func() -> void:
        for i in 3:
            await process_frame
    p.toggle_card("bread")
    await settle.call()
    _check("the camera is told of the whole screen", [p.card_layer().is_visible_in_tree(), p.card_layer().get_global_rect()], [true, p.get_viewport_rect()])
    _click(_card(p).find_child("Words", true, false).get_global_rect().get_center())
    await settle.call()
    _check("on the card: nothing", state.call(), [true, ["Bread"]])
    _click(_arrow(p, "Forward").get_global_rect().get_center())
    await settle.call()
    _check("on an arrow", state.call(), [true, ["Parchment"]])
    _click(_tile(p, "duck_pendant").get_global_rect().get_center())
    await settle.call()
    _check("on an icon behind: that card", state.call(), [true, ["Duck pendant"]])
    _click(p._panel.get_global_rect().position + Vector2(5, 5))
    await settle.call()
    _check("on the pack's own ground: back to the pack", state.call(), [true, []])
    p.toggle_card("bread")
    await settle.call()
    _click(Vector2(100, 500))
    await settle.call()
    _check("beside it: back to the pack", [state.call(), p.card_layer().visible], [[true, []], false])
    _click(Vector2(100, 500))
    _check("the next one closes the pack", p.visible, false)
    p.show_at(Rect2(1200, 0, 32, 32))
    p.toggle_card("bread")
    await settle.call()
    _click(p._close_button.get_global_rect().get_center())
    _check("the pack's × closes both", [p.visible, p.card_layer().visible], [false, false])
    p.show_at(Rect2(1200, 0, 32, 32))
    p.toggle_card("bread")
    await settle.call()
    _click(Vector2(100, 10))
    _check("a press on the top bar closes both", p.visible, false)
    # The pack under the card.
    p.show_at(Rect2(780, 200, 32, 32))
    p.toggle_card("bread")
    await settle.call()
    var under: Vector2 = _tile(p, "duck_pendant").get_global_rect().get_center()
    _check("the card lies on the icon", _card(p).get_global_rect().has_point(under), true)
    _click(under)
    await settle.call()
    _check("the press is the card's", state.call(), [true, ["Bread"]])
    p.free()
    root.size = window
    _done()


## An upright phone is turned sideways: the open card is made again for that screen.
func _test_phone_turned_with_a_card_open() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var window: Vector2i = root.size
    guard._touch_text = true
    guard._upright = true
    root.size = Vector2i(720, 1280)
    var p := _panel([])
    p.toggle_card("duck_pendant")
    for i in 4:
        await process_frame
    guard._upright = false
    root.size = Vector2i(1560, 720)
    for i in 5:
        await process_frame
    var card: Rect2 = _card(p).get_global_rect()
    _check("turned: the same card, sideways, all on the screen",
        [_card_words(p)[0], card.size.x, p.get_viewport_rect().encloses(card)], ["Duck pendant", p.TOUCH_CARD_SIZE[0], true])
    p.free()
    root.size = window
    guard._touch_text = false
    guard._upright = false
    _done()


## Left and right go through the goods while a card is open; Esc goes back to the pack,
## and then closes it, but not both when it is held down.
func _test_card_keys() -> void:
    var p := _panel([])
    _key(KEY_RIGHT)
    _check("no card: the keys do nothing", _card(p), null)
    p.toggle_card("bread")
    _key(KEY_RIGHT)
    _check("right", _card_words(p)[0], "Parchment")
    _key(KEY_LEFT)
    _key(KEY_LEFT)
    _check("left", _card_words(p)[0], "Silver locket")
    _key(KEY_ESCAPE)
    _check("Esc: back to the pack", [_card(p), p.visible], [null, true])
    _key(KEY_ESCAPE, true)
    _check("held down: the pack stays", p.visible, true)
    _key(KEY_ESCAPE)
    _check("the next Esc closes it", p.visible, false)
    p.free()
    _done()


## The squares on each kind of screen: a finger's size, five to a row, with the number
## from two on. An open card moves nothing in the grid.
func _test_grid() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var items: Array = []
    for kind in ["apples", "axe", "boots", "bread", "carrots", "cheese", "cider"]:
        items.append({"item_kind": kind, "display_label": kind, "quantity": 1 if kind == "axe" else 12, "actions": ["eat"],
            "description": "Coarse bay salt in a canvas sack, up from the Boston docks — a pinch turns a plain pot into a good one."})
    items.append({"item_kind": "a_new_good", "display_label": "zither", "quantity": 1})
    items.append({"item_kind": "none", "display_label": "None left", "quantity": 0})
    for layout in [[false, false, 52.0], [true, false, 64.0], [true, true, 88.0]]:
        guard._touch_text = layout[0]
        guard._upright = layout[1]
        var p: Control = load(PANEL_PATH).new()
        root.add_child(p)
        p.set_inventory(items)
        p.show_at(Rect2(600, 0, 32, 32))
        p.toggle_card("carrots")
        for i in 5:
            await process_frame
        var on := "%d px" % layout[2]
        _check("%s: every good that is there, and one with no icon" % on, _kinds(p),
            ["apples", "axe", "boots", "bread", "carrots", "cheese", "cider", "unknown"])
        var tile := _tile(p, "carrots")
        _check("%s: the size" % on, tile.size, Vector2(layout[2], layout[2]))
        _check("%s: a number from two on" % on, [tile.get_child(1).text, _tile(p, "axe").get_child_count()], ["12", 1])
        var rows: Array = p._content.get_children().filter(func(n): return not n.is_queued_for_deletion())
        _check("%s: five and the rest, with a card open" % on, [rows.map(func(n): return n.get_child_count()), _card(p) != null], [[5, 3], true])
        _check("%s: no wider than five" % on, p._panel.size.x, layout[2] * 5 + 24.0 + 32.0)
        p.free()
    guard._touch_text = false
    guard._upright = false
    _done()


## A paid room is a key in the pack. It comes from the lodging, not from the goods.
func _test_room_key() -> void:
    var log: Array = []
    var p := _panel(log)
    p.set_lodging("Inn", "for 3 more nights")
    _check("first in the pack", _kinds(p)[0], "room_key")
    _check("no number", _tile(p, "room_key").get_child_count(), 1)
    p.toggle_card("lodging:room_key")
    _check("its card names the place and the nights", _card_words(p).slice(0, 2), ["Room key, Inn", "Paid for 3 more nights"])
    _check("nothing to do with it", _card_buttons(p), [])
    p.action_finished(ITEMS)
    _check("still there after an action's answer", _kinds(p)[0], "room_key")
    p.set_lodging("Inn", "until 11am today")
    _check("the card follows the time", _card_words(p)[1], "Paid until 11am today")
    # An operator can make a good of any name, also this one.
    p.set_inventory(ITEMS + [{"item_kind": "room_key", "display_label": "Another key", "quantity": 1, "actions": ["eat"]}])
    _check("a good of the same kind has a card of its own", [p._card_place.get_children().filter(func(n): return not n.is_queued_for_deletion()).size(), _card_words(p)[0]], [1, "Room key, Inn"])
    p.step_card(1)
    p.step_card(-1)
    _check("and the arrows know them apart", _card_words(p)[0], "Room key, Inn")
    p.set_inventory(ITEMS)
    p.set_lodging("", "")
    _check("the stay is over: gone, and its card", [_kinds(p).has("room_key"), _card(p)], [false, null])
    p.set_inventory([])
    p.set_lodging("Tavern", "")
    _check("all alone: the pack is not empty", [_kinds(p), p._content.get_children().any(func(n): return n is Label and not n.is_queued_for_deletion())], [["room_key"], false])
    p.free()

    # From /pc/me, through the talk panel, as main.gd connects it.
    var talk: CanvasLayer = load("res://scripts/talk_panel.gd").new()
    root.add_child(talk)
    talk.refresh_timer.stop()
    talk.http_me.cancel_request()
    p = _panel(log)
    talk.lodging_changed.connect(p.set_lodging)
    talk._apply_pc_state({"exists": true, "actor_id": "pc", "lodging": {"inn_name": "Inn", "until_label": "for 1 more night"}})
    _check("/pc/me brings it", _kinds(p)[0], "room_key")
    talk._apply_pc_state({"exists": false})
    _check("no character: gone", _kinds(p).has("room_key"), false)
    talk.free()
    p.free()
    _done()


## Real clicks through the viewport's GUI dispatch. The tapped icon is freed by the
## rebuild its own click starts; the next click must find the rebuilt one and close the
## card, without an engine error or a close of the pack.
func _test_card_real_clicks() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.set_inventory([{"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food",
        "actions": ["eat"], "description": "A round loaf."}])
    p.show_at(Rect2(600, 0, 32, 32))
    await process_frame
    await process_frame
    _click(_tile(p, "bread").get_global_rect().get_center())
    await process_frame
    await process_frame
    _check("a real click opens it", _card_words(p), ["Bread", "You have 2.", "A round loaf."])
    _check("the pack stays open", p.visible, true)
    var asked: Array = []
    p.item_action_requested.connect(func(kind: String, action: String): asked.append([kind, action]))
    _click(_card_buttons(p)[0].get_global_rect().get_center())
    await process_frame
    _check("a real click on its button", [asked, p.visible], [[["bread", "eat"]], true])
    p.action_finished()
    await process_frame
    await process_frame
    _click(_tile(p, "bread").get_global_rect().get_center())
    await process_frame
    await process_frame
    _check("a second real click on the rebuilt icon closes it", _card(p), null)
    _check("the pack still stays open", p.visible, true)
    p.free()
    _done()


## Nearly every poll brings the same goods. One that lands while the finger is down must
## not cost the tap.
func _test_poll_between_press_and_release() -> void:
    var p := _panel([])
    for i in 2:
        await process_frame
    var at: Vector2 = _tile(p, "duck_pendant").get_global_rect().get_center()
    _click_half(at, true)
    p.set_inventory(ITEMS.duplicate(true), 7)
    p.set_lodging("", "")
    await process_frame
    _click_half(at, false)
    _check("the tap opens the card", _card_words(p), ["Duck pendant"])
    p.free()
    _done()


## An action is on its way, the player opens another card, and a poll with other goods
## comes: one request, and buttons that work again only with the answer.
func _test_another_card_while_an_action_is_asked() -> void:
    var log: Array = []
    var p := _panel(log)
    _button(p, "Duck pendant").pressed.emit()
    p.toggle_card("silver_locket")
    p.set_inventory(ITEMS.slice(1), 3)
    var remove: Button = _card_buttons(p)[0]
    remove.pressed.emit()
    _check("still waiting: off, and nothing more is asked", [remove.disabled, log], [true, ["duck_pendant:wear"]])
    var after: Array = ITEMS.duplicate(true)
    after[2]["actions"] = ["wear"]
    p.action_finished(after, 4)
    _check("answered: the open card has the new action, and it is on",
        [_card_words(p)[0], _card_buttons(p)[0].text, _card_buttons(p)[0].disabled], ["Silver locket", "Wear", false])
    p.free()
    _done()


func _click_half(at: Vector2, pressed: bool) -> void:
    var ev := InputEventMouseButton.new()
    ev.button_index = MOUSE_BUTTON_LEFT
    ev.pressed = pressed
    ev.position = at
    ev.global_position = at
    root.push_input(ev, true)


func _click(at: Vector2) -> void:
    for pressed in [true, false]:
        var ev := InputEventMouseButton.new()
        ev.button_index = MOUSE_BUTTON_LEFT
        ev.pressed = pressed
        ev.position = at
        ev.global_position = at
        root.push_input(ev, true)


## LLM-845: the ward goods' buttons read as what the player does with them.
func _test_ward_rows() -> void:
    var log: Array = []
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.item_action_requested.connect(func(kind: String, action: String): log.append("%s:%s" % [kind, action]))
    p.set_inventory([
        {"item_kind": "horseshoe", "display_label": "Horseshoe", "quantity": 1, "category": "tool", "actions": ["hang"]},
        {"item_kind": "witch_bottle", "display_label": "Witch bottle", "quantity": 1, "category": "charm", "actions": ["bury"]},
    ])
    p.show_at(Rect2(600, 0, 32, 32))
    _check("horseshoe: Hang over the door", _rows(p).get("Horseshoe"), ["Hang over the door"])
    _check("witch bottle: Bury by the hearth", _rows(p).get("Witch bottle"), ["Bury by the hearth"])
    _button(p, "Horseshoe").pressed.emit()
    _check("Hang asks for hang", log, ["horseshoe:hang"])
    p.free()
    _done()
