extends SceneTree

## Headless harness for the windows a player opens on a phone or tablet held
## upright (LLM-1410): the character window keeps every button on the screen, with
## goods to buy too, and turns back to its desktop layout; the notice board
## shows all of each notice, with its buttons on the screen.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/upright_windows_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const PHONE := Vector2i(780, 1688)
const TABLET := Vector2i(1200, 1920)
const SIDEWAYS := Vector2i(1280, 720)

var _guard: Node = null
var _failures := 0
var _checks := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    create_timer(50.0).timeout.connect(quit.bind(2))     # an abort in a test ends here
    _guard = root.get_node("OrientationGuard")
    _guard._touch_text = true
    # Connected before the windows are built, as the guard's own handler is.
    root.size_changed.connect(_guard._apply_base)
    await _test_character_window_on_a_desktop()
    for screen in [PHONE, TABLET]:
        await _test_character_window(screen)
        await _test_notice_board(screen)
    print("\n[upright_windows_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _turn(screen: Vector2i) -> void:
    root.size = screen
    _guard._apply_base()
    await _settle()


func _settle() -> void:
    for i in 6:
        await process_frame


## Every button in the window that shows is on the screen from side to side.
func _buttons_off_screen(window: Node) -> Array:
    var wide: float = root.get_visible_rect().size.x
    return window.find_children("*", "Button", true, false).filter(func(b: Button) -> bool:
        var at := b.get_global_rect()
        return b.is_visible_in_tree() and (at.position.x < 0.0 or at.end.x > wide)).map(func(b: Button) -> String: return b.text)


## Opened on a desktop, never upright: the name over the figure, the choices beside.
func _test_character_window_on_a_desktop() -> void:
    _guard._touch_text = false
    await _turn(SIDEWAYS)
    var creator: Control = load("res://scripts/character_creator.gd").new()
    root.add_child(creator)
    creator._in_flight = true
    creator.open(true, "Tess", {})
    await _settle()
    _check("desktop: the name over the figure", creator._name_edit.get_global_rect().end.y <= creator._preview_box.get_global_rect().position.y, true)
    _check("desktop: a name of one line", creator._name_edit.size.y < 60.0, true)
    _check("desktop: the figure is beside the choices", creator._figure.get_global_rect().end.x <= creator._rows.get_global_rect().position.x, true)
    creator.free()
    _guard._touch_text = true


func _test_character_window(screen: Vector2i) -> void:
    await _turn(screen)
    var creator: Control = load("res://scripts/character_creator.gd").new()
    root.add_child(creator)
    creator._in_flight = true      # no request of its own
    creator.open(true, "Tess", {})
    var wardrobe: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/wardrobe.json"))
    creator._on_wardrobe_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), JSON.stringify(wardrobe).to_utf8_buffer())
    # Nothing is held, so whatever comes up has goods to buy.
    creator._wardrobe["held"] = []
    for category in ["head", "over", "neck"]:
        creator._cycle(category, 1)
    creator._error.text = "The wardrobe could not be opened. Close and try again."
    await _settle()
    _check("%s, character: goods to buy show" % screen, creator._buy_panel.visible, true)
    _check("%s, character: every button on the screen" % screen, _buttons_off_screen(creator), [])
    var panel: Rect2 = creator._panel.get_global_rect()
    _check("%s, character: the window on the screen" % screen, root.get_visible_rect().grow(0.5).encloses(panel), true)
    _check("%s, character: the figure is over the choices" % screen, creator._figure.get_global_rect().end.y <= creator._rows.get_global_rect().position.y, true)
    _check("%s, character: Save in the window" % screen, panel.encloses(creator._save_button.get_global_rect()), true)
    _check("%s, character: the error in the window" % screen, panel.encloses(creator._error.get_global_rect()), true)

    await _turn(SIDEWAYS)
    _check("%s, character turned: the figure is beside the choices" % screen, creator._figure.get_global_rect().end.x <= creator._rows.get_global_rect().position.x, true)
    _check("%s, character turned: the error before Cancel" % screen, creator._error.get_index() < creator._cancel_button.get_index() and creator._error.get_parent() == creator._cancel_button.get_parent(), true)
    await _turn(screen)
    _check("%s, character turned back: every button on the screen" % screen, _buttons_off_screen(creator), [])
    creator.free()


func _test_notice_board(screen: Vector2i) -> void:
    await _turn(screen)
    var board: CanvasLayer = load("res://scripts/notice_panel.gd").new()
    root.add_child(board)
    board.show_for_object("board", "Notice Board", "\n".join([
        "A cow has strayed from the Ellis farm. Whoever finds her shall have a cheese for the trouble.",
        "The Tavern has fresh stew tonight, and Lewis Walker plays after dark.",
        "The fence by the common is down."]), null)
    await _settle()
    for i in 3:
        _check("%s, notice %d: all of it shows" % [screen, i], board.scrolls[i].get_child(0).size.y <= board.scrolls[i].size.y + 0.5, true)
    _check("%s, notices: the window on the screen" % screen, root.get_visible_rect().encloses(board.sheet.get_global_rect()), true)
    _check("%s, notices: every button on the screen" % screen, _buttons_off_screen(board), [])
    for button in [board.close_button, board.before_button, board.next_button]:
        _check("%s, notices: a finger's %s" % [screen, button.text], button.size.x >= 44.0 and button.size.y >= 44.0, true)
    var tall: float = board.sheet.size.y
    # As long as the engine lets them be, both lines.
    board.update_for_object("board", "\n".join(["The road is out. ".repeat(15).left(240), "The town pays. ".repeat(16).left(240)]), null, 2)
    await _settle()
    _check("%s, the longest notice: on the screen" % screen, root.get_visible_rect().encloses(board.sheet.get_global_rect()), true)
    _check("%s, the longest notice: a higher sheet" % screen, board.sheet.size.y > tall, true)
    board.update_for_object("board", "The well is mended.", null)
    await _settle()
    _check("%s, one short notice: small again" % screen, board.sheet.size.y < tall, true)
    board.free()
