extends SceneTree

## Headless harness for the panel of the night watch (LLM-1622), night_watch_panel.gd. It
## is played as a player does it: by presses, moves and touches sent to the window.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/night_watch_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Watch = preload("res://scripts/night_watch.gd")
const Why = Watch.Why
## Loaded at run time, not preloaded: it names the OrientationGuard autoload, which exists
## only once the tree is up.
var PanelScript: GDScript = null

const TESTS := [
    "_test_everything_is_on_the_screen",
    "_test_a_reason_for_every_refusal",
    "_test_cells_between",
    "_test_opening",
    "_test_not_on_a_phone",
    "_test_cards",
    "_test_a_press_can_be_moved",
    "_test_a_row_of_fences",
    "_test_a_fence_shows_that_it_joins",
    "_test_a_press_that_is_lost",
    "_test_let_go_over_a_button",
    "_test_the_window_changes",
    "_test_a_tablet_may_be_turned",
    "_test_refused",
    "_test_too_dear",
    "_test_acorns_come_and_go_under_a_resting_mouse",
    "_test_each_piece_says_what_it_does",
    "_test_turned_with_a_piece_selected",
    "_test_the_page_at_the_start",
    "_test_the_finger_shows_its_cell",
    "_test_a_piece_that_stands",
    "_test_moses_fires_by_a_press",
    "_test_a_pot_that_lies_there",
    "_test_the_animals_of_the_day",
    "_test_sending",
    "_test_pause",
    "_test_closing_ends_the_watch",
    "_test_closing_asks_first",
    "_test_closing_frees_the_pictures",
    "_test_the_season",
    "_test_the_end",
    "_test_a_whole_watch_by_mouse",
    "_test_a_whole_watch_by_touch",
]

## [name, the window, on a touch screen, and whether the device is held upright although
## the window is wide: beside another one]
const SCREENS := [
    ["desktop", Vector2i(1280, 720), false],
    ["desktop, 4:3", Vector2i(1280, 960), false],
    ["desktop, wide", Vector2i(2560, 1080), false],
    ["desktop, low", Vector2i(1280, 520), false],
    ["touch screen, low", Vector2i(1280, 560), true],
    ["tablet, sideways", Vector2i(1024, 768), true],
    ["tablet, upright", Vector2i(768, 1024), true],
    ["long tablet, upright", Vector2i(600, 960), true],
    ["split screen, just wide", Vector2i(1100, 720), true, true],
    ["split screen, just narrow", Vector2i(1099, 720), true, true],
    ["split screen, small", Vector2i(720, 720), true, true],
]


class FakeWorld:
    extends Node2D
    var village_season := "winter"
    var village_date := ""
    var snow := true
    func snowy_ground() -> bool:
        return snow


var _checks := 0
var _failures := 0
var _completed := {}
var _current := ""
var _panel: CanvasLayer = null
var _touch := false
var _was_size := Vector2i.ZERO
var _was_base := Vector2i.ZERO


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    PanelScript = load("res://scripts/night_watch_panel.gd")
    _was_size = root.size
    _was_base = root.content_scale_size
    for t in TESTS:
        _current = t
        await call(t)
    for m in get_method_list():
        var n: String = m["name"]
        if n.begins_with("_test_"):
            _check("harness — %s ran to completion" % n, _completed.has(n), true)
    print("\n[night_watch_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[night_watch_panel_test] ALL PASS")
        quit(0)
    else:
        quit(1)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    if _panel != null:
        _panel.free()
        _panel = null
    root.get_node("OrientationGuard").let_turn(false)
    root.get_node("OrientationGuard")._touch_text = false
    root.size = _was_size
    root.get_node("OrientationGuard")._apply_base()
    root.content_scale_size = _was_base
    _completed[_current] = true


# --- The player's hands ------------------------------------------------------


## An open panel on such a screen. Time stands still in it: _run() moves it on.
func _start(window := Vector2i(1280, 720), touch := false, season := "winter", snow := true) -> void:
    if _panel != null:
        _panel.free()
    _touch = touch
    var guard := root.get_node("OrientationGuard")
    guard._touch_text = touch
    root.size = window
    guard._apply_base()
    _panel = PanelScript.new()
    root.add_child(_panel)
    var world := FakeWorld.new()
    world.village_season = season
    world.snow = snow
    _panel.add_child(world)
    _panel.world = world
    _panel.open()
    _panel.page.close()
    _hold()
    await _settle()


## The tests move the time, not the frames.
func _hold() -> void:
    _panel.set_process(false)
    _panel.stage.set_process(false)


func _settle() -> void:
    await process_frame
    await process_frame


func _run(seconds: float) -> void:
    for i in roundi(seconds * 30.0):
        _tick()


func _tick() -> void:
    _panel._process(1.0 / 30.0)
    if _panel.stage.playing:
        _panel.stage.advance(1.0 / 30.0)


func _send(e: InputEvent) -> void:
    Input.parse_input_event(e)
    Input.flush_buffered_events()


func _press(at: Vector2, down: bool) -> void:
    if _touch:
        var t := InputEventScreenTouch.new()
        t.position = root.get_final_transform() * at
        t.pressed = down
        _send(t)
        return
    var m := InputEventMouseButton.new()
    m.button_index = MOUSE_BUTTON_LEFT
    m.position = root.get_final_transform() * at
    m.pressed = down
    _send(m)


func _move(at: Vector2, held := true) -> void:
    if _touch:
        var d := InputEventScreenDrag.new()
        d.position = root.get_final_transform() * at
        _send(d)
        return
    var m := InputEventMouseMotion.new()
    m.position = root.get_final_transform() * at
    m.button_mask = MOUSE_BUTTON_MASK_LEFT if held else 0
    _send(m)


func _tap(at: Vector2) -> void:
    if not _touch:
        _move(at, false)
    _press(at, true)
    _press(at, false)


func _tap_on(c: Control) -> void:
    _check("%s: %s can be pressed" % [_current, c.get("text")], c.is_visible_in_tree(), true)
    _tap(c.get_global_rect().get_center())


func _cell(x: int, y: int) -> int:
    return y * _panel.watch().cols + x


func _at(x: int, y: int) -> Vector2:
    return _panel.stage.global_position + (Vector2(x, y) + Vector2(0.5, 0.5)) * 32.0 * _panel.stage.stretch()


func _kind_at(x: int, y: int) -> String:
    var p: Watch.Piece = _panel.watch().piece_at(_cell(x, y))
    return p.kind if p != null else ""


## Takes a card by pressing it, if it is not the chosen one.
func _take(kind: String) -> void:
    if _panel.chosen != kind:
        _tap_on(_panel.cards[kind])


# --- Where everything is -----------------------------------------------------


func _shown(from: Control, out: Array[Control]) -> void:
    for c in from.get_children():
        if c is Control and c.is_visible_in_tree():
            out.append(c)
            _shown(c, out)


func _fits(where: String) -> void:
    var screen := root.get_visible_rect().grow(0.5)
    var out: Array[Control] = []
    _shown(_panel.root, out)
    for c in out:
        var r := c.get_global_rect()
        _check("%s: %s %s is on the screen: %s" % [where, c.get_class(), c.get("text"), r], screen.encloses(r), true)
        if c is Button or c is Label:
            _check("%s: the text of %s has room" % [where, c.get("text")], c.size.x + 0.5 >= c.get_combined_minimum_size().x, true)
        var card := c.get_parent()
        if card is Button:
            _check("%s: what is on a button fits it (%s in %s)" % [where, c.get_combined_minimum_size(), card.size],
                card.size.x >= c.get_combined_minimum_size().x and card.size.y >= c.get_combined_minimum_size().y, true)
    # Nothing lies on anything else, but for what is meant to float over the field.
    var solid: Array[Control] = [_panel.counters, _panel.pause_button, _panel.close_button, _panel.stage, _panel.send_button]
    for c in [_panel.title, _panel.again_button]:
        if c.visible:
            solid.append(c)
    for card in _panel.cards.values():
        solid.append(card)
    for i in solid.size():
        _check("%s: %s is in the frame" % [where, solid[i].get("text")], _panel.sheet.get_global_rect().encloses(solid[i].get_global_rect()), true)
        for j in i:
            _check("%s: %d and %d lie apart" % [where, i, j], solid[i].get_global_rect().intersects(solid[j].get_global_rect()), false)


func _test_everything_is_on_the_screen() -> void:
    for s in SCREENS:
        root.get_node("OrientationGuard")._screen_held = "portrait-primary" if s.size() > 3 else ""
        await _start(s[1], s[2])
        if root.size != s[1]:
            _check("the window can be %s" % s[1], root.size, s[1])
            continue
        _fits(s[0])
        var cell: float = _panel.stage.stretch() * 32.0
        _check("%s: the field keeps its shape" % s[0], _panel.stage.size.is_equal_approx(Vector2(24, 11) * cell), true)
        _check("%s: a cell has whole pixels" % s[0], cell, floorf(cell))
        var row: Array = [_panel.acorns_label, _panel.corn_label, _panel.wave_label, _panel.points_label].map(func(l: Label) -> float: return l.global_position.x)
        var sorted := row.duplicate()
        sorted.sort()
        _check("%s: acorns, corn, wave, points" % s[0], row, sorted)
        var beside: bool = is_equal_approx(_panel.counters.position.y, _panel.title.position.y) and _panel.title.visible
        var from: float = _panel.title.position.x + (_panel.title.size.x + PanelScript.PAD if beside else 0.0)
        _check("%s: from the title on" % s[0], absf(_panel.counters.position.x - from) <= 1.0, true)
        var w: Watch = _panel.watch()
        w.acorns = 7
        _panel._sync()
        await _settle()
        var corn_at: float = _panel.corn_label.global_position.x
        w.acorns = 888
        _panel._sync()
        await _settle()
        _check("%s: the corn stays in its place" % s[0], _panel.corn_label.global_position.x, corn_at)
        # More than a whole watch can bring.
        w.acorns = 1888
        w.points = 18888
        w.wave = 14
        w.to_next = 12.0
        _run(0.1)
        await _settle()
        _fits(s[0] + ", long numbers")
        for corner in [[1, 1], [20, 1], [1, 9], [20, 9], [10, 5]]:
            w.place("apples", _cell(corner[0], corner[1]))
            _panel.select(w.piece_at(_cell(corner[0], corner[1])))
            await _settle()
            _fits("%s, a piece in %s" % [s[0], corner])
            _check("%s: the popup does not hide the piece in %s" % [s[0], corner],
                _panel.popup.get_global_rect().has_point(_at(corner[0], corner[1])), false)
        # Each kind has other words in its popup, and Moses another button.
        w.acorns = 1000
        for kind: String in PanelScript.DOES:
            _panel.select(null)
            w.sell(w.piece_at(_cell(20, 1)))
            _check("%s: %s in the corner" % [s[0], kind], w.place(kind, _cell(20, 1)), Why.OK)
            _panel.select(w.piece_at(_cell(20, 1)))
            await _settle()
            _fits("%s, selected: %s" % [s[0], kind])
            _check("%s: the popup does not hide it: %s" % [s[0], kind], _panel.popup.get_global_rect().has_point(_at(20, 1)), false)
        w.acorns = 1888
        _panel.select(null)
        for kind: String in PanelScript.DOES:
            _panel._say(PanelScript.DOES[kind])
            await _settle()
            _fits("%s, what it does: %s" % [s[0], kind])
        _panel._say(PanelScript.WHY[Why.CLOSES])
        await _settle()
        _fits(s[0] + ", a refusal")
        _panel.pause()
        await _settle()
        _fits(s[0] + ", paused")
        _panel.go_on()
        _panel._eaten_in = {3: 2, 14: 11}
        w._end(Watch.State.WON)
        _panel._on_over(true)
        _panel.tell_outcome("The town pays for one watch a day, and you have had yours.\n3 baskets of corn are gone from the crib.")
        await _settle()
        _fits(s[0] + ", the end")
    root.get_node("OrientationGuard")._screen_held = ""
    _done()


# --- Words and cells ---------------------------------------------------------


func _test_a_reason_for_every_refusal() -> void:
    for why: int in Why.values():
        _check("a text for %d" % why, PanelScript.WHY.has(why) and (why == Why.OK or PanelScript.WHY[why] != ""), true)
    for kind in Watch.PIECES:
        _check("a card for %s" % kind, PanelScript.CARDS.has(kind), true)
        _check("what it does, in two lines: %s" % kind, PanelScript.DOES.get(kind, "").count("\n"), 1)
        _check("a word for each level of %s" % kind, Watch.PIECES[kind].size() <= PanelScript.LEVELS.size(), true)
    _done()


func _test_cells_between() -> void:
    _check("the next one", PanelScript.between(5, 6, 22), [6] as Array[int])
    _check("a row to the west", PanelScript.between(25, 22, 22), [24, 23, 22] as Array[int])
    _check("a slanting way has its corners", PanelScript.between(0, 2 * 22 + 2, 22).size(), 4)
    var at := 3 * 22 + 4
    for c in PanelScript.between(at, 8 * 22 + 15, 22):
        var step := absi(c % 22 - at % 22) + absi(c / 22 - at / 22)
        _check("each is beside the one before", step, 1)
        at = c
    _check("and it gets there", at, 8 * 22 + 15)
    _check("off the field: none", PanelScript.between(5, -1, 22), [] as Array[int])
    _check("back on it: that one", PanelScript.between(-1, 30, 22), [30] as Array[int])
    _done()


# --- Building ----------------------------------------------------------------


func _test_opening() -> void:
    _panel = PanelScript.new()
    root.add_child(_panel)
    _check("shut at first", [_panel.is_open(), _panel.visible], [false, false])
    _panel.pause()
    _panel.close()
    _panel.reset()
    var told := []
    _panel.opened.connect(func() -> void: told.append("opened"))
    _panel.closed.connect(func() -> void: told.append("closed"))
    _panel.open()
    _panel.open()
    _check("without a world it is summer", _panel.stage.season, "summer")
    _check("the fence is chosen", _panel.chosen, "fence")
    await _settle()
    _check("the field plays by itself", _panel.stage.clock > 0.0, true)
    _panel.close()
    _panel.close()
    _check("told once each", told, ["opened", "closed"])
    _done()


func _test_not_on_a_phone() -> void:
    var guard := root.get_node("OrientationGuard")
    var toasts: Node = root.get_node("Toast").ui_panel()
    var before := toasts.get_child_count()
    guard._phone = true
    _panel = PanelScript.new()
    root.add_child(_panel)
    var told := []
    _panel.opened.connect(func() -> void: told.append("opened"))
    _panel.open()
    _check("the phone stays upright", guard._may_turn, false)
    _check("it stays shut", [PanelScript.playable(), _panel.is_open(), _panel.visible, _panel.watch(), told], [false, false, false, null, []])
    _check("and says why", [toasts.get_child_count() - before, toasts.get_child(-1).get_meta("notice", "")], [1, PanelScript.TOO_SMALL])
    guard._phone = false
    _panel.open()
    _check("on a tablet it opens", [PanelScript.playable(), _panel.is_open()], [true, true])
    _done()


func _test_cards() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        _tap_on(_panel.cards["apples"])
        _check("the boy is chosen", _panel.chosen, "apples")
        _tap(_at(5, 5))
        _tap(_at(9, 5))
        _check("he stays chosen", [_kind_at(5, 5), _kind_at(9, 5), _panel.chosen], ["apples", "apples", "apples"])
        _check("paid for", _panel.watch().acorns, Watch.START_ACORNS - 20)
        _tap_on(_panel.cards["apples"])
        _check("put back", _panel.chosen, "")
        _tap(_at(12, 5))
        _check("nothing is built", _kind_at(12, 5), "")
        _check("and it says why", _panel.say_label.text, "Choose a piece first.")
        _panel.watch().acorns = 11
        _tick()
        var pale := []
        for kind in _panel.cards:
            pale.append(_panel.cards[kind].get_child(0).modulate.a < 1.0)
        _check("what costs too much is pale", pale, [false, false, true, true, true, true, true])
    _done()


func _test_a_press_can_be_moved() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        _take("apples")
        _press(_at(5, 5), true)
        _check("nothing stands before it is let go", _kind_at(5, 5), "")
        _move(_at(6, 5))
        _move(_at(7, 6))
        _check("aimed at the new place", _panel.aim_cell, _cell(7, 6))
        _press(_at(7, 6), false)
        _check("it stands where it was let go", [_kind_at(5, 5), _kind_at(7, 6), _panel.watch().pieces.size()], ["", "apples", 1])
        _press(_at(9, 5), true)
        _move(_panel.title.get_global_rect().get_center())
        _press(_panel.title.get_global_rect().get_center(), false)
        _check("let go off the field: nothing", _panel.watch().pieces.size(), 1)
    _done()


func _test_a_row_of_fences() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        _press(_at(8, 2), true)
        _check("a press alone builds nothing yet", _panel.watch().pieces.size(), 0)
        # As a quick hand does it: a few places far apart.
        _move(_at(8, 5))
        _move(_at(8, 7))
        _move(_at(10, 7))
        _press(_at(10, 7), false)
        var row := []
        for y in range(2, 8):
            row.append(_kind_at(8, y))
        _check("a fence in every cell", row, ["fence", "fence", "fence", "fence", "fence", "fence"])
        _check("round the corner", [_kind_at(9, 7), _kind_at(10, 7)], ["fence", "fence"])
        _check("and no more", _panel.watch().pieces.size(), 8)
        _check("one acorn each", _panel.watch().acorns, Watch.START_ACORNS - 8)
        _check("no complaint", _panel.say_box.visible, false)
        _check("no popup", _panel.selected, null)
        # Over what stands already, and on.
        _press(_at(8, 4), true)
        _move(_at(12, 4))
        _press(_at(12, 4), false)
        _check("on from a fence", [_panel.watch().pieces.size(), _panel.say_box.visible], [12, false])
        # The hand is quicker than its moves: let go farther on.
        _press(_at(2, 9), true)
        _press(_at(5, 9), false)
        _check("up to where it was let go", [_kind_at(2, 9), _kind_at(3, 9), _kind_at(4, 9), _kind_at(5, 9)], ["fence", "fence", "fence", "fence"])
        # Off the field and on again somewhere else: no row in between.
        _press(_at(14, 8), true)
        _move(_at(15, 8))
        _move(_at(15, 14))
        _move(_at(19, 8))
        _press(_at(19, 8), false)
        _check("nothing between where it left and came back", [_kind_at(15, 8), _kind_at(17, 8), _kind_at(19, 8)], ["fence", "", "fence"])
        # Too poor for the whole of it.
        _panel.watch().acorns = 2
        _press(_at(3, 1), true)
        _move(_at(3, 6))
        _press(_at(3, 6), false)
        _check("as far as the acorns go", [_kind_at(3, 2), _kind_at(3, 3), _panel.watch().acorns], ["fence", "", 0])
        _check("and it says so", _panel.say_label.text, "Not enough acorns: a fence costs 1.")
    _done()


## Something comes between in the middle of a press: another tab, or another window of the
## game. The letting go comes late or never.
func _test_a_fence_shows_that_it_joins() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        var with := "touch %s: " % touch
        var stage: Node = _panel.stage
        _tap(_at(9, 4))
        # Under a finger nothing is aimed at before the press.
        if touch:
            _press(_at(10, 4), true)
        else:
            _move(_at(10, 4), false)
        _check(with + "aimed at beside it", stage.joining, _cell(10, 4))
        _check(with + "both join", [_fence_at(9, 4), _aimed()], ["2", "8"])
        _check(with + "and it is not built yet", _kind_at(10, 4), "")
        if not touch:
            _press(_at(10, 4), true)
        _press(_at(10, 4), false)
        _check(with + "built, it looks as it was shown", [_fence_at(9, 4), _fence_at(10, 4), stage.joining], ["2", "8", -1])
        # Where it may not stand, nothing reaches over.
        _panel.watch()._come_out("rabbit").cell = _cell(8, 4)
        _press(_at(8, 4), true)
        if not touch:
            _move(_at(8, 4))
        _check(with + "not where an animal is", [_panel.aim_why, stage.joining, _fence_at(9, 4), _aimed()], [Why.ANIMAL, -1, "2", "0"])
        _press(_at(8, 4), false)
        # An animal comes and goes while the aim rests: no move of the mouse or the finger.
        _press(_at(11, 4), true)
        _check(with + "aimed at the other end", [stage.joining, _fence_at(10, 4)], [_cell(11, 4), "10"])
        var rabbit: Watch.Animal = _panel.watch()._come_out("rabbit")
        rabbit.cell = _cell(11, 4)
        _panel._process(PanelScript.ASK_AGAIN + 0.01)
        _check(with + "an animal came", [stage.joining, _fence_at(10, 4), _aimed()], [-1, "8", "0"])
        _panel.watch().animals.erase(rabbit)
        _panel._process(PanelScript.ASK_AGAIN + 0.01)
        _check(with + "and went", [stage.joining, _fence_at(10, 4), _aimed()], [_cell(11, 4), "10", "8"])
        # The press is lost: the window loses the focus, and nothing moves afterwards.
        _panel.notification(Node.NOTIFICATION_APPLICATION_FOCUS_OUT)
        _check(with + "a lost press", [stage.joining, _fence_at(10, 4)], [-1, "8"])
    # Another piece is no fence, and a mouse that leaves aims at nothing.
    await _start()
    _tap(_at(9, 4))
    _take("apples")
    _move(_at(10, 4), false)
    _check("not for a boy", [_panel._aiming(), _panel.stage.joining, _fence_at(9, 4)], [true, -1, "0"])
    _take("fence")
    _move(_at(10, 4), false)
    _check("for a fence again", _fence_at(9, 4), "2")
    _move(_at(10, 5), false)
    _check("at a corner too", [_aimed(), _panel.stage.fence_looks(_cell(9, 4)).map(func(l: RefCounted) -> String: return l.move)], ["nw", ["se"]])
    _move(Vector2(2, 2), false)
    _check("nobody aims", [_panel.stage.joining, _fence_at(9, 4)], [-1, "0"])
    # It ends with the watch.
    _move(_at(10, 4), false)
    _check("somebody aims again", [_panel.stage.joining, _fence_at(9, 4)], [_cell(10, 4), "2"])
    _panel.close()
    _check("closed", _panel.stage.joining, -1)
    _done()


## Where the fence in that cell is drawn to: 1 north, 2 east, 4 south, 8 west. "" for none.
func _fence_at(x: int, y: int) -> String:
    for p in _panel.stage.pictures():
        if p.who.begins_with("fence") and Vector2i((p.at.get_center() / 32.0).floor()) == Vector2i(x, y):
            return p.move
    return ""


## How the fence under the mouse or the finger is drawn.
func _aimed() -> String:
    return "+".join(_panel._aim_looks().map(func(l: RefCounted) -> String: return l.move))


func _test_a_press_that_is_lost() -> void:
    for touch in [false, true]:
        for when in ["before the first wave", "playing", "paused"]:
            for kind in ["fence", "apples"]:
                await _start(Vector2i(1280, 720), touch)
                var w: Watch = _panel.watch()
                _take(kind)
                if when != "before the first wave":
                    _panel._on_send_pressed()
                if when == "paused":
                    _panel.pause()
                _press(_at(8, 2), true)
                _move(_at(8, 3))
                if kind == "fence":
                    _panel.notification(Node.NOTIFICATION_APPLICATION_FOCUS_OUT)
                else:
                    _panel.pause()
                var before := [w.pieces.size(), w.acorns]
                _move(_at(8, 7))
                _check("%s, %s: nothing more" % [when, kind], [w.pieces.size(), w.acorns], before)
                _press(_at(8, 7), false)
                _check("%s, %s: nor by letting go" % [when, kind], [w.pieces.size(), w.acorns], before)
                _check("%s: paused only when there is something to stop" % when, _panel.paused, when != "before the first wave")
                _tap(_at(14, 7))
                _check("%s, %s: the next tap works" % [when, kind], _kind_at(14, 7), kind)
    _done()


func _test_let_go_over_a_button() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        _take("apples")
        for b in [_panel.cards["dog"], _panel.close_button, _panel.send_button]:
            _press(_at(8, 5), true)
            _move(b.get_global_rect().get_center())
            _press(b.get_global_rect().get_center(), false)
        _check("neither the field nor the button", [_panel.watch().pieces.size(), _panel.chosen, _panel.is_open(), _panel.watch().wave], [0, "apples", true, 0])
        _take("fence")
        for moved in [false, true]:
            _press(_at(8, 5), true)
            if moved:
                _move(_panel.send_button.get_global_rect().get_center())
            _press(_panel.send_button.get_global_rect().get_center(), false)
            _check("nor a fence (moved: %s)" % moved, [_panel.watch().pieces.size(), _panel.watch().acorns, _panel.watch().wave], [0, Watch.START_ACORNS, 0])
    _done()


## The device is turned, or the window made smaller, with something open in it.
func _test_the_window_changes() -> void:
    await _start(Vector2i(1024, 768), true)
    var w: Watch = _panel.watch()
    w.acorns = 500
    w.place("apples", _cell(20, 9))
    _panel.select(w.piece_at(_cell(20, 9)))
    await _settle()
    for size in [Vector2i(600, 960), Vector2i(1024, 768), Vector2i(768, 1024)]:
        root.size = size
        root.get_node("OrientationGuard")._apply_base()
        await _settle()
        _fits("turned to %s" % size)
        w.pieces[0].busy = 0.0
        _panel._sync()
        _tap_on(_panel.better_button if w.pieces[0].level < 2 else _panel.sell_button)
        await _settle()
    _check("each press counted", w.pieces.size(), 0)
    w.place("apples", _cell(20, 9))
    _check("a new one in its place is not selected", [_panel.selected, _panel.popup.visible], [null, false])
    w._end(Watch.State.WON)
    _panel._on_over(true)
    await _settle()
    root.size = Vector2i(1024, 768)
    root.get_node("OrientationGuard")._apply_base()
    await _settle()
    _fits("turned at the end")
    _tap_on(_panel.end_again)
    _check("and it goes on", _panel.watch() == w, false)
    _done()


func _test_refused() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        var w: Watch = _panel.watch()
        _tap(_at(5, 0))
        _check("in the woods", _panel.say_label.text, PanelScript.WHY[Why.GROUND])
        _check("it can be read", _panel.say_box.is_visible_in_tree(), true)
        _run(PanelScript.SAY_FOR + 0.2)
        _check("for a while", _panel.say_box.visible, false)
        _tap(_at(23, 5))
        _check("beside the field, where the corn is", w.pieces.size(), 0)
        _take("duck")
        w.acorns = 24
        _tap(_at(5, 5))
        _check("too dear", _panel.say_label.text, "Not enough acorns: a duck costs 25.")
        w.acorns = 500
        _take("fence")
        _press(_at(7, 1), true)
        _move(_at(7, 9))
        _press(_at(7, 9), false)
        _check("the last way stays open", [w.pieces.size(), _panel.say_label.text], [8, PanelScript.WHY[Why.CLOSES]])
        w._come_out("rabbit")
        var a: Watch.Animal = w.animals[0]
        a.cell = _cell(4, 4)
        a.pos = w.middle(a.cell)
        _tap(_at(4, 4))
        _check("somebody is there", _panel.say_label.text, PanelScript.WHY[Why.ANIMAL])
    _done()


## A card that cannot be paid for is dead, and the field does not turn red for it.
func _test_too_dear() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720), touch)
        var w: Watch = _panel.watch()
        w.acorns = 24
        _panel._process(0.0)
        _check("only the duck and Moses are too dear", _panel.cards.keys().filter(func(k: String) -> bool: return _panel.cards[k].disabled), ["duck", "moses"])
        _tap_on(_panel.cards["duck"])
        _check("it cannot be taken", _panel.chosen, "fence")
        w.acorns = 25
        _panel._process(0.0)
        _tap_on(_panel.cards["duck"])
        _check("with the last acorn it can", _panel.chosen, "duck")
        _press(_at(5, 5), true)
        _check("it shows where it would stand", _panel._aiming(), true)
        _press(_at(5, 5), false)
        _check("bought, and the card is dead", [_kind_at(5, 5), w.acorns, _panel.cards["duck"].disabled], ["duck", 0, true])
        _press(_at(12, 5), true)
        _check("nothing is shown in red", _panel._aiming(), false)
        _press(_at(12, 5), false)
        _check("the tap says why", [w.pieces.size(), _panel.say_label.text], [1, "Not enough acorns: a duck costs 25."])
        w.acorns = 25
        _panel._process(0.0)
        _check("still chosen when there are acorns", [_panel.chosen, _panel.cards["duck"].disabled], ["duck", false])
        _tap(_at(12, 5))
        _check("and it can be built", _kind_at(12, 5), "duck")
    _done()


## The mouse does not move, so nothing but the acorns can bring the aim back.
func _test_acorns_come_and_go_under_a_resting_mouse() -> void:
    await _start()
    var w: Watch = _panel.watch()
    w.acorns = 25
    _panel._process(0.0)
    _take("duck")
    w.acorns = 24
    _move(_at(12, 5), false)
    _run(1.0)
    await _settle()
    _check("too dear, so nothing is shown", _panel._aiming(), false)
    var drawn := [0]
    _panel.aim.draw.connect(func() -> void: drawn[0] += 1)
    w.acorns = 25
    _run(0.4)
    await _settle()
    _check("paid for, it is drawn again", [_panel._aiming(), _panel.aim_why, drawn[0] > 0], [true, Why.OK, true])
    # And with the acorns spent it goes, the mouse still in its place.
    _press(_at(12, 5), true)
    await _settle()
    drawn[0] = 0
    _press(_at(12, 5), false)
    await _settle()
    _check("spent, it is wiped away", [w.acorns, _panel._aiming(), drawn[0] > 0], [0, false, true])
    _done()


## When its card is chosen, and when one that stands is selected.
func _test_each_piece_says_what_it_does() -> void:
    for screen in [[Vector2i(1280, 720), false], [Vector2i(600, 960), true]]:
        await _start(screen[0], screen[1])
        var upright: bool = screen[1]
        var w: Watch = _panel.watch()
        _check("nothing before the player does something", _panel.say_label.text, "")
        for kind: String in PanelScript.DOES:
            # The fence is chosen from the beginning.
            if _panel.chosen == kind:
                _tap_on(_panel.cards[kind])
            w.acorns = 100
            _panel._process(0.0)
            _tap_on(_panel.cards[kind])
            _check("%s: its card" % kind, [_panel.chosen, _panel.say_label.text, _panel.say_box.visible], [kind, PanelScript.DOES[kind], true])
            _tap(_at(9, 5))
            _check("%s: read, and it goes when one is built" % kind, [_kind_at(9, 5), _panel.say_label.text], [kind, ""])
            _tap(_at(9, 5))
            await _settle()
            _check("%s: one that stands" % kind, [_panel.popup.visible, _panel.popup_does.visible, _panel.popup_does.text], [true, not upright, PanelScript.DOES[kind]])
            _check("%s: upright it is over the field" % kind, _panel.say_label.text, PanelScript.DOES[kind] if upright else "")
            _tap_on(_panel.sell_button)
        # Long enough to read, and then it goes by itself.
        _tap_on(_panel.cards["smoke"])
        _panel._process(PanelScript.TELL_FOR - 0.5)
        _check("still there", _panel.say_label.text, PanelScript.DOES["smoke"])
        _panel._process(1.0)
        _check("gone", _panel.say_label.text, "")
        _tap_on(_panel.cards["dog"])
        _tap_on(_panel.cards["dog"])
        _check("put back, it says nothing", [_panel.chosen, _panel.say_label.text], ["", ""])
        # One that is too dear.
        w.acorns = 5
        _panel._process(0.0)
        _tap_on(_panel.cards["smoke"])
        _check("too dear, and it still says it", [_panel.cards["smoke"].disabled, _panel.chosen, _panel.say_label.text], [true, "", PanelScript.DOES["smoke"]])
    _done()


## The popup has the words on a wide screen and the field on a narrow one, also when a tablet
## is turned with the piece selected.
func _test_turned_with_a_piece_selected() -> void:
    await _start(Vector2i(1280, 720), true)
    var w: Watch = _panel.watch()
    w.acorns = 100
    w.place("smoke", _cell(9, 5))
    _panel.select(w.piece_at(_cell(9, 5)))
    _check("wide: in the popup", [_panel.popup_does.visible, _panel.say_label.text], [true, ""])
    root.size = Vector2i(720, 1280)
    root.get_node("OrientationGuard")._apply_base()
    await _settle()
    _check("turned: over the field", [_panel.popup.visible, _panel.popup_does.visible, _panel.say_label.text], [true, false, PanelScript.DOES["smoke"]])
    _panel._say("")
    root.size = Vector2i(1280, 720)
    root.get_node("OrientationGuard")._apply_base()
    await _settle()
    _check("and back", [_panel.popup_does.visible, _panel.say_label.text], [true, ""])
    _done()


## It says what is going on, once, and the game waits under it.
func _test_the_page_at_the_start() -> void:
    for window in [Vector2i(1280, 720), Vector2i(1920, 1080), Vector2i(1024, 768), Vector2i(800, 1280)]:
        for touch in [false, true]:
            await _start(window, touch)
            var where := "%s, touch %s" % [window, touch]
            _check("%s: only once" % where, _panel.page.is_open(), false)
            _panel.close()
            _panel.open()
            _check("%s: not when he comes back" % where, _panel.page.is_open(), false)
            # Somebody else logs in.
            _panel.reset()
            _panel.open()
            _hold()
            await _settle()
            await _settle()
            _check("%s: for the next player" % where, _panel.page.is_open(), true)
            _check("%s: how it is won" % where, _panel.page.goal_label.text, "Hold out for all 15 waves. If any corn is left then, you have won.")
            _check("%s: over the game" % where, _panel.page.layer > _panel.layer, true)
            var sheet: Rect2 = _panel.page.sheet.get_global_rect()
            _check("%s: all of it is on the screen" % where, root.get_visible_rect().encloses(sheet), true)
            _check("%s: every picture is there" % where, _panel.page.pictures.values().all(func(p: TextureRect) -> bool: return p.texture != null), true)
            _tap(sheet.position + Vector2(sheet.size.x / 2.0, 20.0))
            _check("%s: a press on it builds nothing" % where, [_panel.watch().pieces.size(), _panel.page.is_open()], [0, true])
            _tap_on(_panel.page.begin_button)
            _check("%s: away, and the watch has not begun" % where, [_panel.page.is_open(), _panel.is_open(), _panel.watch().wave], [false, true, 0])
            _tap(_at(9, 3))
            _check("%s: then one can build" % where, _kind_at(9, 3), "fence")
    # A press beside it does nothing, not in the game under it either.
    for touch in [false, true]:
        for at in ["the field", "the start"]:
            await _start(Vector2i(1280, 720), touch)
            _panel.reset()
            _panel.open()
            _hold()
            await _settle()
            await _settle()
            var there: Vector2 = _at(1, 5) if at == "the field" else _panel.send_button.get_global_rect().end - Vector2(12, 12)
            _check("%s is beside it" % at, _panel.page.sheet.get_global_rect().has_point(there), false)
            _tap(there)
            _check("beside it, on %s, touch %s" % [at, touch], [_panel.page.is_open(), _panel.watch().pieces.size(), _panel.watch().wave], [true, 0, 0])
            _tap_on(_panel.page.begin_button)
            _check("nor does putting it away", [_panel.page.is_open(), _panel.watch().pieces.size(), _panel.watch().wave], [false, 0, 0])
            _tap(there)
            _check("and then the game has it", _panel.watch().pieces.size() + _panel.watch().wave, 1)
    # Escape puts the page away, and not the game with it.
    _panel.reset()
    _panel.open()
    for down in [true, false]:
        var key := InputEventKey.new()
        key.keycode = KEY_ESCAPE
        key.pressed = down
        _send(key)
    _check("Escape", [_panel.page.is_open(), _panel.is_open()], [false, true])
    _panel.reset()
    _panel.open()
    _panel.close()
    _check("it goes with the game", _panel.page.is_open(), false)
    _done()


func _test_the_finger_shows_its_cell() -> void:
    await _start(Vector2i(600, 960), true)
    _take("apples")
    _press(_at(6, 4), true)
    _check("aimed at while it is down", [_panel.aim_cell, _panel._by_finger, _panel._aiming()], [_cell(6, 4), true, true])
    _move(_at(6, 0))
    _check("and it knows that this will not do", _panel.aim_why, Why.GROUND)
    _press(_at(6, 0), false)
    _check("a finger that is gone points at nothing", _panel.aim_cell, -1)
    await _start()
    _take("apples")
    _move(_at(6, 4), false)
    _check("a mouse shows it before the press", [_panel.aim_cell, _panel._by_finger, _panel._aiming()], [_cell(6, 4), false, true])
    _tap(_at(6, 4))
    _check("on a piece there is nothing to aim at", [_panel.aim_cell, _panel._aiming()], [_cell(6, 4), false])
    # An animal comes to that cell while the mouse rests on it.
    _move(_at(9, 4), false)
    _check("free", _panel.aim_why, Why.OK)
    _panel.watch()._come_out("rabbit").cell = _cell(9, 4)
    _panel._process(PanelScript.ASK_AGAIN + 0.01)
    _check("not free any more", _panel.aim_why, Why.ANIMAL)
    _done()


func _test_a_piece_that_stands() -> void:
    for screen in [[Vector2i(1280, 720), false], [Vector2i(1024, 768), true], [Vector2i(600, 960), true]]:
        await _start(screen[0], screen[1])
        var w: Watch = _panel.watch()
        _take("apples")
        _tap(_at(9, 5))
        _tap(_at(9, 5))
        var boy := w.piece_at(_cell(9, 5))
        _check("selected, though a card is chosen", [_panel.selected, _panel.popup.visible], [boy, true])
        await _settle()
        _check("what he is", _panel.popup_label.text, "Boy with a sling, first level")
        _check("better, and what he brings", [_panel.better_button.text, _panel.sell_button.text], ["Better: 20", "Sell: 7"])
        _tap_on(_panel.better_button)
        _check("he is better", [boy.level, w.acorns, _panel.popup_label.text], [1, Watch.START_ACORNS - 30, "Boy with a sling, second level"])
        _check("but not yet", [_panel.better_button.text, _panel.better_button.disabled], ["Ready in 6", true])
        boy.busy = 0.0
        w.acorns = 44
        _tick()
        _check("too dear to press", [_panel.better_button.text, _panel.better_button.disabled], ["Better: 45", true])
        w.acorns = 45
        _tick()
        await _settle()
        _tap_on(_panel.better_button)
        boy.busy = 0.0
        _panel._sync()
        _check("the best", [boy.level, _panel.popup_label.text, _panel.better_button.visible], [2, "Boy with a sling, best level", false])
        _tap(_at(3, 2))
        _check("a tap beside it only puts the popup away", [_panel.selected, _panel.popup.visible, w.pieces.size(), _panel.chosen], [null, false, 1, "apples"])
        _tap(_at(9, 5))
        await _settle()
        _tap_on(_panel.sell_button)
        _check("sold", [w.pieces.size(), w.acorns, _panel.popup.visible], [0, floori(75 * 0.75), false])
        _take("fence")
        _tap(_at(9, 5))
        _tap(_at(9, 5))
        await _settle()
        _check("a fence has one level and brings nothing", [_panel.popup_label.text, _panel.better_button.visible, _panel.sell_button.text], ["Fence", false, "Take away"])
        _tap_on(_panel.sell_button)
        _check("taken away", w.pieces.size(), 0)
    _done()


func _test_moses_fires_by_a_press() -> void:
    for screen in [[Vector2i(1280, 720), false], [Vector2i(1024, 768), true], [Vector2i(600, 960), true]]:
        await _start(screen[0], screen[1])
        var w: Watch = _panel.watch()
        w.acorns = 120
        _tick()
        _take("moses")
        _tap(_at(12, 5))
        _check("he is there, and his card is dead", [_kind_at(12, 5), w.acorns, _panel.cards["moses"].disabled], ["moses", 70, true])
        var a: Watch.Animal = w._come_out("deer")
        a.pos = w.middle(_cell(9, 5))
        a.cell = _cell(9, 5)
        a.wish = 400.0
        _tap(_at(12, 5))
        await _settle()
        _fits("Moses is selected, %s" % screen[0])
        _check("he can fire", [_panel.fire_button.text, _panel.fire_button.disabled], ["Fire!", false])
        _tap_on(_panel.fire_button)
        _check("he fires, and the popup is out of the way", [a.scare_left > 0.0, _panel.selected], [true, null])
        _tap(_at(12, 5))
        await _settle()
        _check("he loads", [_panel.fire_button.text, _panel.fire_button.disabled], ["Loads: 20", true])
        w.pieces[0].wait = 0.0
        w.wave = 1
        _panel.pause()
        _tick()
        _check("not while the watch is paused", [_panel.fire_button.disabled, _panel.paused], [true, true])
        _panel.go_on()
        _panel.select(null)
        w.place("apples", _cell(4, 2))
        _panel.select(w.piece_at(_cell(4, 2)))
        _check("nobody else has that button", _panel.fire_button.visible, false)
    _done()


## A raccoon has pushed it over: one press sets it up, the next one selects it as always.
func _test_a_pot_that_lies_there() -> void:
    for touch in [false, true]:
        await _start(Vector2i(1280, 720) if not touch else Vector2i(1024, 768), touch)
        var w: Watch = _panel.watch()
        w.acorns = 100
        w.place("smoke", _cell(9, 5))
        w.place("fence", _cell(4, 2))
        var pot := w.piece_at(_cell(9, 5))
        # As the rules have it: a raccoon beside it, in a wave.
        var a: Watch.Animal = w._come_out("raccoon")
        a.cell = _cell(8, 5)
        a.pos = w.middle(a.cell)
        a.wish = INF
        for i in 90:
            if pot.tipped:
                break
            _tick()
        _tick()
        _check("it lies there, and the player is told", [pot.tipped, _panel.say_label.text], [true, _panel.POT_FELL])
        _panel.select(w.piece_at(_cell(4, 2)))
        var acorns := w.acorns
        _tap(_at(9, 5))
        _check("one press sets it up", [pot.tipped, w.acorns, w.pieces.size()], [false, acorns, 2])
        _check("and selects nothing", [_panel.selected, _panel.say_label.text], [null, ""])
        _tap(_at(9, 5))
        _check("the next one selects it", _panel.selected, pot)
        # Also while the watch is paused, as building does.
        pot.tipped = true
        _panel.select(null)
        w.wave = 1
        _panel.pause()
        _tap(_at(9, 5))
        _check("in a pause too", [_panel.paused, pot.tipped], [true, false])
    _done()


func _test_the_animals_of_the_day() -> void:
    var more: String = load("res://scripts/night_watch_more_cells.gd").SHEET
    var seen := {}
    for day in range(1, 17):
        await _start()
        _panel.world.village_date = "1692-12-%02d" % day
        _panel.new_watch(1)
        var which: String = _panel.watch().watch_name
        _check("day %d: the watch of that day" % day, which, Watch.of_the_day(_panel.world.village_date))
        seen[which] = seen.get(which, 0) + 1
        _check("day %d: its pictures are here before the first wave" % day, _panel.stage._textures.has(more), which != "short")
    _check("each kind of day comes round", seen, {"short": 6, "raccoons": 4, "groundhogs": 4, "both": 2})
    # Who climbs up again on the next day has the animals of that day.
    await _start()
    _panel.world.village_date = "1692-01-03"
    _panel.new_watch(1)
    _hold()
    _panel.close()
    await _settle()
    _check("closed: nobody holds the second sheet", ResourceLoader.has_cached(more), false)
    _panel.world.village_date = "1692-01-04"
    _check("the next day is another one", [Watch.of_the_day("1692-01-03"), Watch.of_the_day("1692-01-04")], ["raccoons", "groundhogs"])
    _panel.open()
    _hold()
    _check("the watch of that day", _panel.watch().watch_name, "groundhogs")
    _check("and its pictures are here", _panel.stage._textures.has(more), true)
    # A player's first watch is the same on every day.
    _panel.watch_name = "first"
    _panel.new_watch(1)
    _check("the first watch stays", _panel.watch().watch_name, "first")
    _panel.reset()
    _panel.open()
    _check("its page knows that it is shorter", _panel.page.goal_label.text, PanelScript.PageScript.GOAL % 5)
    _panel.page.close()
    _done()


## Turned in the middle of a wave: the same watch goes on, and a press that was under way
## builds nothing. Only while the panel is open.
func _test_a_tablet_may_be_turned() -> void:
    var guard := root.get_node("OrientationGuard")
    await _start(Vector2i(768, 1024), true)
    _check("open: it may turn", guard._may_turn, true)
    var w: Watch = _panel.watch()
    _tap_on(_panel.send_button)
    _run(3.0)
    var upright: float = _panel.stage.stretch() * root.get_final_transform().get_scale().x
    _check("upright only the number of sheaves", _panel.corn_label.text, "20 of 20")
    _take("apples")
    _press(_at(8, 5), true)
    root.size = Vector2i(1024, 768)
    guard._apply_base()
    await _settle()
    _press(_at(8, 5), false)
    _check("nothing was built by turning", w.pieces.size(), 0)
    _tap(_at(8, 5))
    _check("and the next tap builds", _kind_at(8, 5), "apples")
    _check("the same watch, not paused", [_panel.watch() == w, w.wave, _panel.paused], [true, 1, false])
    var sideways: float = _panel.stage.stretch() * root.get_final_transform().get_scale().x
    _check("sideways the field is at least a third larger", sideways / upright > 1.33, true)
    _run(0.1)
    await _settle()
    _check("sideways the words too", _panel.corn_label.text, "Moses's corn: 20 of 20")
    _fits("sideways, in a wave")
    _panel.close()
    _check("shut: upright again", guard._may_turn, false)
    _panel.open()
    _hold()
    _panel.reset()
    _check("logged out: upright again", guard._may_turn, false)
    _done()


# --- The course of a watch ---------------------------------------------------


func _test_sending() -> void:
    await _start()
    var w: Watch = _panel.watch()
    _run(30.0)
    _check("nobody comes before the start", [w.wave, _panel.send_label.text], [0, "Start the watch"])
    _tap_on(_panel.send_button)
    _check("the first wave", [w.wave, _panel.wave_label.text], [1, "Wave 1 of 15"])
    _check("not two at once", _panel.send_button.disabled, true)
    _tap_on(_panel.send_button)
    _check("a second press does nothing", w.wave, 1)
    for i in 600:
        if not w.may_send():
            _tick()
    _check("they are all out of the woods", w.may_send(), true)
    w.to_next = 11.6
    _tick()
    _check("how long, and what for", _panel.send_more.text, "in 12 seconds, or now for 60 points")
    w.to_next = 0.9
    _tick()
    _check("one", _panel.send_more.text, "in 1 second, or now for 5 points")
    w.to_next = 11.9
    var points := w.points
    _tap_on(_panel.send_button)
    _check("sent early", [w.wave, w.points - points], [2, 60])
    w.wave = w.waves_total()
    w._queue.clear()
    _tick()
    _check("the last one", [_panel.send_button.disabled, _panel.send_label.text], [true, "The last wave"])
    _done()


func _test_pause() -> void:
    await _start()
    var w: Watch = _panel.watch()
    _check("nothing to pause yet", _panel.pause_button.disabled, true)
    _tap_on(_panel.send_button)
    _run(1.0)
    _tap_on(_panel.pause_button)
    var then := w.clock
    _run(1.0)
    _check("time stands still", [_panel.paused, w.clock, _panel.pause_button.text, _panel.send_label.text], [true, then, "Go on", "Go on"])
    _check("it says so", _panel.say_label.text, "Paused. You can still build.")
    await _settle()
    var drawn := [0]
    _panel.stage.draw.connect(func() -> void: drawn[0] += 1)
    _tap(_at(9, 3))
    await _settle()
    _check("one can build, and sees it", [_kind_at(9, 3), drawn[0] > 0], ["fence", true])
    _tap_on(_panel.send_button)
    _run(1.0)
    _check("the large button goes on, and sends nobody", [_panel.paused, w.wave, w.clock > then, _panel.say_box.visible], [false, 1, true, false])
    for what in [Node.NOTIFICATION_APPLICATION_FOCUS_OUT, Node.NOTIFICATION_WM_WINDOW_FOCUS_OUT]:
        root.propagate_notification(what)
        _check("another tab: a pause", _panel.paused, true)
        _panel.go_on()
    _panel.pause()
    _tick()
    _tap_on(_panel.again_button)
    _check("from the start", [_panel.watch() == w, _panel.watch().wave, _panel.watch().pieces.size(), _panel.paused], [false, 0, 0, false])
    _check("and that button is gone", _panel.again_button.visible, false)
    _done()


## Whatever closes it: who climbs up again begins a new one (LLM-1721).
func _test_closing_ends_the_watch() -> void:
    for when in ["before the first wave", "playing", "paused"]:
        await _start()
        var w: Watch = _panel.watch()
        _tap(_at(9, 3))
        if when != "before the first wave":
            _tap_on(_panel.send_button)
            _run(3.0)
        if when == "paused":
            _tap_on(_panel.pause_button)
        _panel.close()
        _check("%s: shut, and the watch is gone" % when, [_panel.is_open(), _panel.visible, _panel.stage.playing, _panel.is_on(), _panel.watch()], [false, false, false, false, null])
        await _settle()
        _panel.open()
        _hold()
        _check("%s: a new one, from the start" % when, [_panel.watch() == w, _panel.watch().wave, _panel.watch().pieces.size(), _panel.watch().acorns, _panel.paused, _panel.stage.playing],
            [false, 0, 0, Watch.START_ACORNS, false, true])
        _check("%s: and nothing of the old one is shown" % when, [_panel.again_button.visible, _panel.pause_button.text, _panel.say_box.visible], [false, "Pause", false])
    _done()


func _escape() -> void:
    for down in [true, false]:
        var key := InputEventKey.new()
        key.keycode = KEY_ESCAPE
        key.pressed = down
        _send(key)


func _test_closing_asks_first() -> void:
    # Nothing is lost before the first wave.
    await _start()
    _tap(_at(9, 3))
    _tap_on(_panel.close_button)
    _check("before the first wave it does not ask", [_panel.is_open(), _panel.question.is_open()], [false, false])
    for screen in [[Vector2i(1280, 720), false], [Vector2i(600, 960), true]]:
        for paused in [false, true]:
            var where := "touch %s, paused %s" % [screen[1], paused]
            await _start(screen[0], screen[1])
            var w: Watch = _panel.watch()
            _tap(_at(9, 3))
            _tap_on(_panel.send_button)
            _run(3.0)
            if paused:
                _tap_on(_panel.pause_button)
            var then := w.clock
            _tap_on(_panel.close_button)
            await _settle()
            _run(1.0)
            _check("%s: it asks, and the animals wait" % where, [_panel.question.is_open(), _panel.is_open(), w.clock], [true, true, then])
            _check("%s: over the game" % where, _panel.question.layer > _panel.layer, true)
            _check("%s: all of it is on the screen" % where, root.get_visible_rect().encloses(_panel.question.sheet.get_global_rect()), true)
            # A press beside it does nothing, not in the game under it either.
            var beside := _at(1, 1)
            _check("%s: that is beside it" % where, _panel.question.sheet.get_global_rect().has_point(beside), false)
            _tap(beside)
            _tap(_panel.again_button.get_global_rect().get_center())
            _check("%s: a press beside it" % where, [_panel.question.is_open(), w.pieces.size(), _panel.watch() == w, _panel.paused], [true, 1, true, true])
            _tap_on(_panel.question._no)
            _check("%s: a no, and all is as it was" % where, [_panel.question.is_open(), _panel.is_open(), _panel.watch() == w, _panel.paused], [false, true, true, paused])
            _run(1.0)
            _check("%s: the time goes on, or does not" % where, w.clock > then, not paused)
            # Escape asks as the button does, and a second one is a no.
            _panel.select(w.pieces[0])
            _escape()
            _check("%s: Escape puts the popup away first" % where, [_panel.selected, _panel.question.is_open()], [null, false])
            _escape()
            _check("%s: then it asks" % where, [_panel.question.is_open(), _panel.is_open()], [true, true])
            _escape()
            _check("%s: and a second one stays" % where, [_panel.question.is_open(), _panel.is_open(), _panel.paused], [false, true, paused])
            var closed := [0]
            _panel.closed.connect(func() -> void: closed[0] += 1)
            _tap_on(_panel.close_button)
            await _settle()
            _tap_on(_panel.question._yes)
            _check("%s: a yes, told once" % where, [_panel.question.is_open(), _panel.is_open(), _panel.stage.playing, _panel.watch(), closed[0]], [false, false, false, null, 1])
    # The engine takes them down while they are asked.
    await _start()
    _tap_on(_panel.send_button)
    _tap_on(_panel.close_button)
    _panel.close()
    _check("the question goes with the game", [_panel.question.is_open(), _panel.is_open(), _panel.stage.playing], [false, false, false])
    # Logged out, which shuts every window by itself.
    await _start()
    _tap_on(_panel.send_button)
    _tap_on(_panel.close_button)
    _panel.question.reset()
    _panel.reset()
    _check("and with a logout", [_panel.question.is_open(), _panel.is_open(), _panel.stage.playing], [false, false, false])
    _done()


## The sheet takes about 40 MB, so nobody may hold it while the panel is shut.
func _test_closing_frees_the_pictures() -> void:
    var sheet: String = load("res://scripts/night_watch_cells.gd").SHEET
    for season in ["winter", "summer"]:
        await _start(Vector2i(1280, 720), false, season, false)
        _panel.stage._texture(sheet)  # as drawing does, which a headless run leaves out
        _check("%s: the sheet is in use" % season, ResourceLoader.has_cached(sheet), true)
        var corn: Rect2 = _panel.corn_icon.texture.region
        _panel.close()
        await _settle()
        _check("%s: nobody holds the sheet" % season, ResourceLoader.has_cached(sheet), false)
        _panel.open()
        _hold()
        _check("%s: the corn is back on the bar" % season, _panel.corn_icon.texture.region, corn)
        for kind in _panel.cards:
            _check("%s: %s is back on its card" % [season, kind], _panel.cards[kind].get_meta("picture").texture != null, true)
        for acorn in _panel._acorns:
            _check("%s: the acorn is back" % season, acorn.texture != null, true)
    _done()


func _test_the_season() -> void:
    for look in [["winter", true, "winter"], ["winter", false, "winter"], ["autumn", false, "autumn"], ["", false, ""]]:
        await _start(Vector2i(1280, 720), false, look[0], look[1])
        _check("%s: that of the village" % [look], [_panel.stage.season, _panel.stage.snowy], [look[2], look[1]])
        _check("%s: the corn is on the bar" % [look], _panel.corn_icon.texture != null and _panel.corn_icon.size.x > 10.0, true)
        for kind in _panel.cards:
            _check("%s: %s is on its card" % [look, kind], _panel.cards[kind].get_meta("picture").texture.region.has_area(), true)
    await _start()
    var full: Rect2 = _panel.corn_icon.texture.region
    _panel.watch().sheaves = 4
    _tick()
    _check("the crib on the bar gets emptier", _panel.corn_icon.texture.region == full, false)
    _done()


func _test_the_end() -> void:
    await _start()
    var w: Watch = _panel.watch()
    w.wave = 3
    w.sheaves = 18
    _tick()
    w.wave = 5
    w.sheaves = 11
    _tick()
    _press(_at(5, 5), true)
    var left := []
    _panel.ended.connect(func(sheaves: int) -> void: left.append(sheaves))
    _check("no outcome before the end", _panel.tell_outcome("too early"), false)
    w._end(Watch.State.WON)
    _panel._on_over(true)
    _check("it says what is left", left, [11])
    _check("won", [_panel.end_card.visible, _panel.end_title.text], [true, "The corn is safe"])
    _check("what is left, and where it went", _panel.end_text.text, "Moses has 11 of his 20 sheaves.\nYou have 0 points.\nMost of it went in wave 5: 7 sheaves.")
    var words: String = _panel.end_text.text
    _check("what it brought comes after it", [_panel.tell_outcome("You get 7 coins."), _panel.end_text.text], [true, words + "\nYou get 7 coins."])
    _press(_at(5, 5), false)
    _tap(_at(2, 2))
    _tap_on(_panel.cards["dog"])
    _check("nothing can be built", [w.pieces.size(), _panel.chosen], [0, "fence"])
    _check("no pause, no wave", [_panel.pause_button.disabled, _panel.send_button.disabled], [true, true])
    await _settle()
    _tap_on(_panel.end_close)
    _check("shut, and nobody reads an outcome there", [_panel.is_open(), _panel.tell_outcome("too late")], [false, false])
    _panel.open()
    _hold()
    _check("one that is over is not kept", [_panel.watch() == w, _panel.end_card.visible], [false, false])
    _panel._on_over(true)
    _check("not one lost", _panel.end_text.text, "Moses has all his 20 sheaves.\nYou have 0 points.")
    _done()


# --- Whole watches -----------------------------------------------------------


## The good maze of night_watch_test.gd: [kind, x, y].
func _good_maze() -> Array:
    var plan: Array = [["apples", 8, 5], ["apples", 10, 5], ["apples", 8, 4]]
    for x: int in [8, 10, 6, 12, 4, 14]:
        var gap := 1
        if x % 4 == 2:
            gap = 9
        for d: int in [0, 1, -1, 2, -2, 3, -3, 4, -4]:
            if 5 + d != gap:
                plan.append(["fence", x, 5 + d])
    for d: int in [0, 1, -1, 2, -2, 3, -3]:
        for x: int in [8, 10, 6, 12]:
            plan.append(["apples", x, 5 + d])
    return plan


## What a hand does with the plan now: at most one piece, by pressing only.
func _build_on(plan: Array) -> void:
    while not plan.is_empty():
        var kind: String = plan[0][0]
        var x: int = plan[0][1]
        var y: int = plan[0][2]
        var there := _kind_at(x, y)
        if there == kind or (there != "" and kind == "fence"):
            plan.pop_front()
            continue
        if _panel.watch().acorns < int(Watch.PIECES[kind][0]["cost"]):
            return
        if there != "":
            _tap(_at(x, y))
            await process_frame
            _tap_on(_panel.sell_button)
        _take(kind)
        _tap(_at(x, y))
        if _kind_at(x, y) == kind:
            plan.pop_front()
        return


func _play_to_the_end(plan: Array) -> void:
    await _build_on(plan)
    var ticks := 0
    while _panel.watch().state == Watch.State.ON and ticks < 30 * 60 * 15:
        if ticks % 6 == 0:
            await _build_on(plan)
        if _panel.watch().wave == 0 and ticks > 300:
            _tap_on(_panel.send_button)
        _tick()
        ticks += 1
    await _settle()


func _test_a_whole_watch_by_mouse() -> void:
    await _start()
    _panel.new_watch(1)
    _hold()
    await _play_to_the_end(_good_maze())
    var w: Watch = _panel.watch()
    _check("won, after all waves", [w.state, w.wave], [Watch.State.WON, 15])
    _check("the end is told", [_panel.end_card.visible, _panel.end_title.text], [true, "The corn is safe"])
    _tap_on(_panel.end_again)
    _check("one press, and the next one begins", [_panel.watch() == w, _panel.watch().state, _panel.end_card.visible, _panel.stage.playing], [false, Watch.State.ON, false, true])
    _done()


## On a tablet, and with two boys only: lost.
func _test_a_whole_watch_by_touch() -> void:
    await _start(Vector2i(600, 960), true)
    _panel.new_watch(2)
    _hold()
    await _play_to_the_end([["apples", 8, 5], ["apples", 10, 5], ["fence", 9, 5], ["smoke", 9, 4], ["dog", 12, 4]])
    var w: Watch = _panel.watch()
    _check("lost", [w.state, w.sheaves], [Watch.State.LOST, 0])
    _check("the end is told", [_panel.end_card.visible, _panel.end_title.text], [true, "The corn is gone"])
    _tap_on(_panel.end_again)
    _check("one press, and the next one begins", [_panel.watch() == w, _panel.watch().state, _panel.end_card.visible], [false, Watch.State.ON, false])
    _done()
