extends SceneTree

## Headless harness for the window of the chymist's tray (LLM-1702), tray_panel.gd and
## tray_board.gd: played with mouse events sent to the window, on every kind of screen.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/tray_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Tray = preload("res://scripts/tray.gd")
## Loaded at run time: it names autoloads, which exist only once the tree is up.
var PanelScript: GDScript = null

const TESTS := [
    "_test_the_page_comes_first_and_once",
    "_test_a_tile_is_laid_where_the_press_is",
    "_test_a_press_that_does_not_fit",
    "_test_the_skull",
    "_test_the_crucible_by_its_button",
    "_test_a_line_goes",
    "_test_won_and_on_to_the_next",
    "_test_cracked_and_again",
    "_test_one_that_is_over_does_not_come_back",
    "_test_another_tray",
    "_test_kept_for_each_player",
    "_test_an_old_file_does_no_harm",
    "_test_closing",
    "_test_on_somebodys_table",
    "_test_everything_is_on_the_screen",
    "_test_the_menu_line",
]
## Name, window, touch.
const SCREENS := [
    ["desktop", Vector2i(1280, 720), false],
    ["wide", Vector2i(1920, 1080), false],
    ["tablet upright", Vector2i(800, 1280), true],
    ["large tablet upright", Vector2i(1200, 1920), true],
    ["phone", Vector2i(360, 740), true],
    ["tall phone", Vector2i(390, 844), true],
]
const KEPT := "user://tray_panel_test.cfg"

var _checks := 0
var _failures := 0
var _completed := {}
var _current := ""
var _panel: CanvasLayer = null
var _was_size := Vector2i.ZERO
var _was_base := Vector2i.ZERO


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    PanelScript = load("res://scripts/tray_panel.gd")
    _was_size = root.size
    _was_base = root.content_scale_size
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness: %s is registered in TESTS" % m["name"], m["name"] in TESTS, true)
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness: %s ran to completion" % t, _completed.has(t), true)
    print("\n[tray_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[tray_panel_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _drop()
    DirAccess.remove_absolute(KEPT)
    root.get_node("Auth").username = ""
    root.get_node("OrientationGuard")._touch_text = false
    root.size = _was_size
    root.get_node("OrientationGuard")._apply_base()
    root.content_scale_size = _was_base
    _completed[_current] = true


func _drop() -> void:
    if _panel != null:
        _panel.free()
        _panel = null


## An open window for a player, on such a screen. With page the first page is still up.
func _start(who := "ann", window := Vector2i(1280, 720), touch := false, page := false) -> void:
    _drop()
    root.get_node("Auth").username = who
    var guard := root.get_node("OrientationGuard")
    guard._touch_text = touch
    root.size = window
    guard._apply_base()
    _panel = PanelScript.new()
    root.add_child(_panel)
    _panel.kept_at = KEPT
    _panel.open()
    if not page:
        _panel.page.close()
    await _settle()


func _settle() -> void:
    for i in 4:
        await process_frame


func _press(at: Vector2) -> void:
    for down in [true, false]:
        var e := InputEventMouseButton.new()
        e.button_index = MOUSE_BUTTON_LEFT
        e.pressed = down
        e.button_mask = MOUSE_BUTTON_MASK_LEFT if down else 0
        # A window takes px of the screen, not of the design.
        e.position = root.get_final_transform() * at
        e.global_position = e.position
        Input.parse_input_event(e)
        Input.flush_buffered_events()
    await _settle()


func _press_cell(cell: int) -> void:
    await _press(_panel.board.get_global_transform() * _panel.board.place_of(cell).get_center())


func _press_on(c: Control) -> void:
    await _press(c.get_global_rect().get_center())


func _tray() -> Tray:
    return _panel.board.tray


func _test_the_page_comes_first_and_once() -> void:
    await _start("ann", Vector2i(1280, 720), false, true)
    _check("the page is up", _panel.page.visible, true)
    await _press_cell(41)
    _check("a press beside it lays nothing", [_tray().used, _panel.page.visible], [0, true])
    await _press_on(_panel.page.begin_button)
    _check("Play puts it away", [_panel.page.visible, _panel.visible], [false, true])
    await _start("ann", Vector2i(1280, 720), false, true)
    _check("not again the next time", _panel.page.visible, false)
    await _press_on(_panel.help_button)
    _check("but from its button", _panel.page.visible, true)
    _done()


func _test_a_tile_is_laid_where_the_press_is() -> void:
    await _start()
    _tray().next = 0
    await _press_cell(41)
    _check("laid", [_tray().tiles[41], _tray().bright[41], _tray().used], [0, 1, 1])
    _check("the number of dark squares", _panel.left_label.text, "Tray 1. 70 dark squares left.")
    _check("each cell is under its own middle", range(Tray.CELLS).all(func(c: int) -> bool:
        return _panel.board.cell_at(_panel.board.place_of(c).get_center()) == c), true)
    _check("the frame is no cell", _panel.board.cell_at(Vector2(2, 2)), -1)
    _done()


func _test_a_press_that_does_not_fit() -> void:
    await _start()
    _tray().next = 0
    await _press_cell(0)
    _check("alone", [_tray().used, _panel.say_label.text], [0, _panel.WHY[Tray.Why.ALONE]])
    await _press_cell(Tray.MIDDLE)
    _check("taken", [_tray().used, _panel.say_label.text], [0, _panel.WHY[Tray.Why.TAKEN]])
    _tray().tiles[41] = 0
    _tray().next = Tray.COLOURS + 1
    await _press_cell(42)
    _check("a clash", [_tray().used, _panel.say_label.text], [0, _panel.WHY[Tray.Why.CLASH]])
    _check("the tile that is wrong is marked", _panel.board._moments.filter(func(m: Dictionary) -> bool: return m["kind"] == "no").map(func(m: Dictionary) -> int: return m["cell"]), [41])
    _done()


func _test_the_skull() -> void:
    await _start()
    _tray().tiles[41] = 0
    _tray().bright[41] = 1
    _tray().next = Tray.SKULL
    _panel._show_all()
    _check("it says what to do", _panel.say_label.text, _panel.SAY_SKULL)
    _check("the tiles are where it can go", _tray().places(), [Tray.MIDDLE, 41] as Array[int])
    await _press_cell(42)
    _check("not on an empty square", [_tray().used, _panel.say_label.text], [0, _panel.WHY[Tray.Why.EMPTY]])
    await _press_cell(41)
    _check("the tile is gone, its square stays bright", [_tray().used, _tray().tiles[41], _tray().bright[41]], [1, Tray.NONE, 1])
    _done()


func _test_the_crucible_by_its_button() -> void:
    await _start()
    for i in 3:
        await _press_on(_panel.melt_button)
    _check("full, and it says so", [_tray().crucible, _panel.say_label.text], [3, _panel.SAY_FULL])
    _check("its picture", _panel.pot_picture.texture.region.position.x, 3 * 280.0)
    _done()


func _test_a_line_goes() -> void:
    await _start()
    for cell in range(36, 44):
        _tray().tiles[cell] = Tray.BLANK
    _tray().next = Tray.BLANK
    await _press_cell(44)
    _check("gone at once, though it is still seen", [_tray().count(), _panel.board._moments.size()], [0, 9])
    _check("it says why", _panel.say_label.text, _panel.SAY_LINE)
    _panel.board._process(1.0)
    _check("and then it is not seen", _panel.board._moments.size(), 0)
    _done()


func _test_won_and_on_to_the_next() -> void:
    await _start()
    _tray().bright.fill(1)
    _tray().bright[41] = 0
    _tray().next = Tray.BLANK
    await _press_cell(41)
    _check("it says so", [_panel.end_card.visible, _panel.end_title.text], [true, "Every square is bright"])
    await _press_cell(31)
    _check("no more tiles", _tray().used, 1)
    await _press_on(_panel.end_button)
    _check("the second tray", [_tray().level, _tray().used, _panel.end_card.visible], [2, 0, false])
    _check("its number alone is marked", _panel.level_buttons.map(func(b: Button) -> bool: return b.button_pressed), [false, true, false, false, false, false])
    _panel._start(Tray.TRAYS.size())
    _tray().bright.fill(1)
    _tray().bright[41] = 0
    _tray().next = Tray.BLANK
    await _press_cell(41)
    await _press_on(_panel.end_button)
    _check("after the last one, the last one", _tray().level, Tray.TRAYS.size())
    _done()


func _test_cracked_and_again() -> void:
    await _start()
    _panel._start(3)
    _tray().crucible = 3
    await _press_on(_panel.melt_button)
    _check("cracked", [_panel.end_title.text, _panel.melt_button.disabled], ["The crucible cracked", true])
    _check("the picture of it", _panel.pot_picture.texture.region.position.x, 4 * 280.0)
    await _press_on(_panel.end_button)
    _check("the same tray, new", [_tray().level, _tray().used, _tray().crucible, _panel.melt_button.disabled], [3, 0, 0, false])
    _done()


func _test_one_that_is_over_does_not_come_back() -> void:
    for won: bool in [true, false]:
        await _start("ann" if won else "ben")
        _panel._start(2)
        _panel._seconds = 95.0
        if won:
            _tray().bright.fill(1)
            _tray().bright[41] = 0
            _tray().next = Tray.BLANK
            await _press_cell(41)
        else:
            _tray().crucible = 3
            await _press_on(_panel.melt_button)
        _check("over", _panel.end_card.visible, true)
        # The page is loaded again before the window is closed.
        var file := ConfigFile.new()
        file.load(KEPT)
        _check("kept: a new one, not played yet", [file.get_value(_panel._whose, "seconds"), int(file.get_value(_panel._whose, "tray")["used"])], [0.0, 0])
        await _press_on(_panel.close_button)
        _panel.open()
        _check("opened again: a new one of the same kind", [_tray().level, _tray().used, _panel.end_card.visible, _panel._seconds], [2, 0, false, 0.0])
    _done()


func _test_another_tray() -> void:
    await _start()
    await _press_on(_panel.level_buttons[4])
    _check("the fifth", [_tray().level, _panel.level_buttons[4].button_pressed, _panel.level_buttons[0].button_pressed], [5, true, false])
    await _press_on(_panel.melt_button)
    await _press_on(_panel.again_button)
    _check("begun again", [_tray().level, _tray().used], [5, 0])
    await _press_on(_panel.hint_box)
    _check("no dots", _panel.board.hints, false)
    _done()


func _test_kept_for_each_player() -> void:
    await _start("ann")
    _tray().next = 0
    await _press_cell(41)
    await _press_on(_panel.hint_box)
    var left := _tray().save()
    await _start("ben")
    _check("ben has his own", [_tray().used, _panel.board.hints], [0, true])
    await _start("ann")
    _check("ann finds hers", [_tray().save(), _panel.board.hints], [left, false])
    # As main.gd does at a logout, for each window over the village.
    call_group("dialog_windows", "reset")
    _check("a logout closes it", _panel.visible, false)
    root.get_node("Auth").username = "ben"
    _panel.open()
    _check("also in one page, after a logout", _tray().used, 0)
    _done()


func _test_an_old_file_does_no_harm() -> void:
    var file := ConfigFile.new()
    for key in ["tray", "seconds", "told", "dots"]:
        file.set_value("ann", key, "x")
    file.save(KEPT)
    await _start()
    _check("a new tray", [_tray().level, _tray().used], [1, 0])
    _done()


func _test_closing() -> void:
    await _start()
    var closed := [0]
    _panel.closed.connect(func() -> void: closed[0] += 1)
    await _press(Vector2(3, 400))
    _check("not by a press beside it", _panel.visible, true)
    await _press_on(_panel.close_button)
    _check("by the cross", [_panel.visible, closed[0]], [false, 1])
    _check("the art is given back", [_panel.next_picture.texture == null, _panel.Board._art.size()], [true, 0])
    _panel.open()
    _check("and it opens again", [_panel.visible, _panel.next_picture.texture != null], [true, true])
    _done()


## Somebody whose tray it is says something to what happens at it (LLM-1702).
func _test_on_somebodys_table() -> void:
    await _start()
    var heard := []
    var tell := func(moment: String, begun: bool, answered: Callable) -> void:
        heard.append([moment, begun])
        answered.call("" if moment == "cracked" else "He says: %s." % moment)
    _panel.close()
    _check("from the menu nobody hears of it", heard, [])
    _panel.open_with(tell)
    await _settle()
    _check("sat down", [heard, _panel.say_label.text], [[["sat", false]], "\"He says: sat.\""])
    _tray().next = 0
    await _press_cell(41)
    _check("the next move has its own hint", _panel.say_label.text, _panel.SAY_FIRST if _tray().next < Tray.BLANK else _panel.say_label.text)
    _panel.close()
    _check("got up", heard[-1], ["rose", true])
    _panel.open_with(tell)
    _check("and back", heard[-1], ["sat", true])
    _tray().bright.fill(1)
    _tray().bright[42] = 0
    _tray().next = Tray.BLANK
    await _press_cell(42)
    _check("a tale to a finished tray", [heard[-1], _panel.end_tale.visible, _panel.end_tale.text], [["done", true], true, "\"He says: done.\""])
    await _press_on(_panel.end_button)
    _check("not to the next one", [_panel.end_card.visible, _panel.end_tale.visible], [false, false])
    for i in 4:
        await _press_on(_panel.melt_button)
    _check("nothing said, nothing shown", [heard[-1], _panel.end_card.visible, _panel.end_tale.visible], [["cracked", true], true, false])
    var said := heard.size()
    _panel.close()
    _panel.open()
    await _settle()
    _panel.close()
    _check("a tray that is over is not got up from, and the menu's again tells nobody", heard.size(), said)
    _done()


func _test_everything_is_on_the_screen() -> void:
    for s: Array in SCREENS:
        await _start("ann", s[1], s[2])
        if root.size != s[1]:
            _check("the window can be %s" % s[1], root.size, s[1])
            continue
        var screen := root.get_visible_rect()
        for say: String in _panel.WHY.values() + [_panel.SAY_FIRST, _panel.SAY_LINE, _panel.SAY_FULL]:
            _panel.say_label.text = say
            await _settle()
            _check("%s: the window is on it (%s)" % [s[0], say.left(20)], screen.encloses(_panel.sheet.get_global_rect()), true)
        for c: Control in [_panel.board, _panel.melt_button, _panel.say_label, _panel.again_button, _panel.help_button, _panel.hint_box, _panel.close_button] + _panel.level_buttons:
            _check("%s: %s is on the sheet" % [s[0], c], _panel.sheet.get_global_rect().encloses(c.get_global_rect()), true)
        for say: String in _panel.WHY.values() + [_panel.SAY_FIRST, _panel.SAY_LINE, _panel.SAY_FULL]:
            _panel.say_label.text = say
            await _settle()
            _check("%s: there is room for these words (%s)" % [s[0], say.left(20)], _panel.say_label.get_combined_minimum_size().y <= _panel._say_room.size.y, true)
        var square: float = _panel.board.square() * root.get_final_transform().get_scale().x
        _check("%s: a square is %.0f px" % [s[0], square], square >= (32.0 if s[1].x < 500 else 60.0), true)
        _panel.page.open()
        await _settle()
        _check("%s: the page is on it" % s[0], screen.encloses(_panel.page.sheet.get_global_rect()), true)
    _done()


## Only for those to whom the engine opens it.
func _test_the_menu_line() -> void:
    var guard := root.get_node("OrientationGuard")
    guard._apply_base()
    var bar: Control = load("res://scripts/top_bar.gd").new()
    root.add_child(bar)
    await _settle()
    var game: Node = load("res://scripts/main.gd").new()
    game.top_bar = bar
    game._camera_to_pc = false
    var there := []
    for games in ['', ', "test_games": ["night-watch"]', ', "test_games": ["night-watch", "tray"]', '']:
        var answer := '{"exists": true, "sprite_id": "s"%s}' % games
        game._on_pc_me_completed(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), answer.to_utf8_buffer())
        there.append(bar.menu.tray_row.visible)
    _check("the line follows the answer", there, [false, false, true, false])
    game.free()
    bar.free()
    _done()
