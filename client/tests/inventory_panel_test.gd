extends SceneTree

## Headless harness for the Your Pack item actions (LLM-800,
## client/scripts/inventory_panel.gd) and the player's own duck quacking
## (client/scripts/familiar_quack.gd).
##
## Covers: a row with actions draws one button per action with its label and a
## row without draws none; a press emits item_action_requested and disables the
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
    "_test_description_box",
    "_test_full_pack_scrolls",
    "_test_description_box_real_clicks",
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


## label text -> [button texts] for every item row on the panel.
func _rows(p: Control) -> Dictionary:
    var out := {}
    for child in p._content.get_children():
        if child.is_queued_for_deletion() or not (child is HBoxContainer):
            continue
        var label := ""
        var buttons: Array = []
        for c in child.get_children():
            if c is Button:
                buttons.append(c.text)
            elif c is Label and label == "":
                label = c.text
        out[label] = buttons
    return out


func _button(p: Control, row_label: String) -> Button:
    for child in p._content.get_children():
        if child.is_queued_for_deletion() or not (child is HBoxContainer):
            continue
        # The row's first Label is its name; the pack header leads with a spacer.
        var children: Array = child.get_children()
        var name_label: Label = null
        for c in children:
            if c is Label:
                name_label = c
                break
        if name_label != null and name_label.text == row_label:
            for c in children:
                if c is Button:
                    return c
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
    await process_frame
    await process_frame
    var ui: Control = p.ui_panel()
    var b := _button(p, "Duck pendant")
    _check("open: visible to the camera", ui.is_visible_in_tree(), true)
    _check("open: covers a row button", ui.get_global_rect().has_point(b.get_global_rect().get_center()), true)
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
    var counts := 0
    for child in p._content.get_children():
        if child is HBoxContainer and not child.is_queued_for_deletion():
            for c in child.get_children():
                if c is Label and c.text.begins_with("×"):
                    counts += 1
    _check("pitched tent: no count", counts, 0)
    _button(p, "Tent — pitched by the Inn").pressed.emit()
    _check("Strike asks for strike", log, ["tent:strike"])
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


## The description boxes on the panel, in order: their texts.
func _descriptions(p: Control) -> Array:
    var out: Array = []
    for child in p._content.get_children():
        if child.is_queued_for_deletion() or not (child is PanelContainer):
            continue
        out.append((child.get_child(0) as Label).text)
    return out


## The name Label of the row whose name is row_label, or null.
func _name_label(p: Control, row_label: String) -> Label:
    for child in p._content.get_children():
        if child.is_queued_for_deletion() or not (child is HBoxContainer):
            continue
        for c in child.get_children():
            if c is Label:
                if c.text == row_label:
                    return c
                break
    return null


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


func _tap_name(p: Control, row_label: String) -> void:
    _drag(_name_label(p, row_label), 0.0)


## LLM-1410: more rows than the screen holds scroll under the title, and the
## pack stays under its button; a short pack has no scroll and shrinks again.
func _test_full_pack_scrolls() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    var many: Array = []
    for i in 60:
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


## LLM-894: a tap on a described good's name opens its description under the
## row; a second tap closes it, a tap on another opens that one instead, and it
## stays open across a poll. A good with no description has no tappable name.
func _test_description_box() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    var items := [
        {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": ["eat"],
            "description": "A round loaf."},
        {"item_kind": "tent", "display_label": "Tent", "quantity": 1, "category": "gear", "actions": ["pitch"],
            "description": "A canvas tent."},
        {"item_kind": "nail", "display_label": "Nails", "quantity": 3, "category": "tool", "actions": []},
    ]
    p.set_inventory(items)
    p.show_at(Rect2(600, 0, 32, 32))
    _check("closed at first", _descriptions(p), [])
    _check("a described name takes taps", _name_label(p, "Bread").mouse_filter, Control.MOUSE_FILTER_PASS)
    _check("a name with no description does not", _name_label(p, "Nails").mouse_filter, Control.MOUSE_FILTER_IGNORE)

    _drag(_name_label(p, "Bread"), 40.0)
    _check("a drag that begins on a name opens nothing", _descriptions(p), [])
    _drag(_name_label(p, "Bread"), 0.0, 40.0)
    _check("nor one that comes back to it", _descriptions(p), [])
    _tap_name(p, "Bread")
    _check("a tap opens it", _descriptions(p), ["A round loaf."])
    _check("the box sits under its row", p._content.get_child(p._content.get_children().find(_name_label(p, "Bread").get_parent()) + 1) is PanelContainer, true)
    _check("the rows keep their buttons", _rows(p).get("Bread"), ["Eat"])
    _tap_name(p, "Tent")
    _check("a tap on another opens that one instead", _descriptions(p), ["A canvas tent."])
    p.set_inventory(items)
    _check("a poll keeps it open", _descriptions(p), ["A canvas tent."])
    _tap_name(p, "Tent")
    _check("a second tap closes it", _descriptions(p), [])
    _tap_name(p, "Bread")
    p.close()
    p.show_at(Rect2(600, 0, 32, 32))
    _check("closing the pack closes it", _descriptions(p), [])
    p.free()
    _done()


## LLM-894: real clicks through the viewport's GUI dispatch. The tapped name
## is freed by the rebuild its own click starts; the next click must find the
## rebuilt name and close the box, without an engine error or a close of the
## pack.
func _test_description_box_real_clicks() -> void:
    var p: Control = load(PANEL_PATH).new()
    root.add_child(p)
    p.set_inventory([{"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food",
        "actions": ["eat"], "description": "A round loaf."}])
    p.show_at(Rect2(600, 0, 32, 32))
    await process_frame
    await process_frame
    _click(_name_label(p, "Bread").get_global_rect().get_center())
    await process_frame
    await process_frame
    _check("a real click opens it", _descriptions(p), ["A round loaf."])
    _check("the pack stays open", p.visible, true)
    _click(_name_label(p, "Bread").get_global_rect().get_center())
    await process_frame
    await process_frame
    _check("a second real click on the rebuilt name closes it", _descriptions(p), [])
    _check("the pack still stays open", p.visible, true)
    p.free()
    _done()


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
