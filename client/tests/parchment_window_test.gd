extends SceneTree

## Headless harness for the frame of the dialogs on parchment (client/scripts/
## parchment_window.gd): what is the same for every one of them, asked of each. What a
## window has of its own is in the suite of that window.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/parchment_window_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const PEOPLE := [{"id": "a", "name": "Anne Walker"}, {"id": "b", "name": "Lewis Walker"}]
const OFFER := {"key": "offer:1", "kind": "offer", "chapter": "Arrival", "title": "Make Camp", "text": "You carry a tent."}

const StampBox := preload("res://scripts/stamp_box.gd")

const TESTS := [
    "_test_one_frame",
    "_test_one_look_of_the_buttons",
    "_test_the_stamp_fits_every_button",
    "_test_the_art_is_asked_for_once",
    "_test_the_art_reaches_every_window",
    "_test_a_press_beside_it",
    "_test_escape_stays_in_the_window",
    "_test_under_another_window",
    "_test_the_keyboard_comes_back",
    "_test_on_every_screen",
    "_test_the_sheet_gets_smaller_again",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        if m["name"].begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % m["name"], listed.has(m["name"]), true)
    for t in TESTS:
        _current = t
        await call(t)
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)
    print("\n[parchment_window_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[parchment_window_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


# --- the windows ---

## Name -> [the window in the tree, how it is opened].
func _windows(art := func(_path: String) -> Texture2D: return null) -> Dictionary:
    var out := {}
    var story: CanvasLayer = load("res://scripts/story_panel.gd").new()
    story.ticks = func() -> int: return Time.get_ticks_msec() + 100000 if story.visible else 0
    out["story"] = [story, func(): story._show(OFFER)]
    var note: CanvasLayer = load("res://scripts/note_panel.gd").new()
    out["note"] = [note, func(): note.open("walker", "Walker Residence", PEOPLE)]
    var attention: CanvasLayer = load("res://scripts/attention_panel.gd").new()
    attention.attention = load("res://scripts/attention.gd").new()
    attention.attention.known = true
    attention.add_child(attention.attention)
    out["attention"] = [attention, attention.open]
    var board: CanvasLayer = load("res://scripts/notice_panel.gd").new()
    out["notices"] = [board, func(): board.show_for_object("board", "Notice Board", "The well is mended.\nA cow has strayed.", null)]
    for name in out:
        out[name][0].texture_hook = art
        root.add_child(out[name][0])
    return out


func _free(windows: Dictionary) -> void:
    for name in windows:
        windows[name][0].free()


func _picture() -> ImageTexture:
    return ImageTexture.create_from_image(Image.create(120, 100, false, Image.FORMAT_RGBA8))


func _escape(pressed := true, held := false) -> void:
    var key := InputEventKey.new()
    key.keycode = KEY_ESCAPE
    key.pressed = pressed
    key.echo = held
    root.push_input(key)


func _click(at: Vector2) -> void:
    for down in [true, false]:
        var press := InputEventMouseButton.new()
        press.button_index = MOUSE_BUTTON_LEFT
        press.pressed = down
        press.position = at
        press.global_position = at
        root.push_input(press)


# --- the tests ---

func _test_one_frame() -> void:
    var paper := _picture()
    var windows := _windows(func(_path: String) -> Texture2D: return paper)
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        windows[name][1].call()
        var box = window.sheet.get_theme_stylebox("panel")
        _check("%s: the sheet" % name, box is StyleBoxTexture and box.texture == paper, true)
        _check("%s: its roll and torn edges keep their size" % name,
            [box.texture_margin_left, box.texture_margin_top, box.texture_margin_right, box.texture_margin_bottom], [78.0, 52.0, 30.0, 30.0])
        _check("%s: the tier of the windows" % name, window.layer, 4)
        window.close()
    _free(windows)
    _done()


## A button that a window makes for itself is found here: it has another look.
func _test_one_look_of_the_buttons() -> void:
    for art in [null, _picture()]:
        var windows := _windows(func(_path: String) -> Texture2D: return art)
        var looks := {}
        for name in windows:
            var window: CanvasLayer = windows[name][0]
            windows[name][1].call()
            for button in window.sheet.find_children("*", "Button", true, false):
                if button == window.close_button or button.toggle_mode:
                    continue
                _check("%s, %s: made by the frame" % [name, button.text], window._paper_buttons.has(button), true)
                looks[_look(button)] = name
            window.close()
        _check("one look for all the buttons", looks.size(), 1)
        _free(windows)
    _done()


func _look(button: Button) -> String:
    var out := [button.get_theme_font_size("font_size"), button.get_theme_font("font").base_font.resource_path]
    for state in ["normal", "hover", "pressed", "disabled"]:
        var box := button.get_theme_stylebox(state)
        _check("%s, %s: a print of the stamp" % [button.text, state], box is StampBox, true)
        for property in ["ink", "size", "content_margin_left", "content_margin_top"]:
            out.append(str(box.get(property)))
    for color in ["font_color", "font_hover_color", "font_pressed_color", "font_disabled_color"]:
        out.append(button.get_theme_color(color))
    return str(out)


## The border is made of parts: they follow each other without a gap from end to end, each
## with its own piece of the picture, and a leaf keeps nearly its shape.
func _test_the_stamp_fits_every_button() -> void:
    for cuts in [StampBox.CUTS_X, StampBox.CUTS_Y]:
        var art: float = StampBox.ART.get_width() if cuts == StampBox.CUTS_X else StampBox.ART.get_height()
        _check("the cuts end with the picture", float(cuts[-1]), art)
        for length in [0.0, 60.0, 78.0, 79.0, 90.0, 150.0, 184.0, 300.0, 420.0, 600.0, 748.0, 1500.0]:
            var what := "%s art px long, of %s" % [length, cuts[-1]]
            var at := 0.0
            var joined := true
            for part in StampBox.parts(length, cuts):
                joined = joined and is_equal_approx(part[0], at) and part[1] >= part[0] and part[3] > part[2]
                at = part[1]
            _check("%s: no gap" % what, [joined, is_equal_approx(at, length)], [true, true])
        var of_full: Array = StampBox.parts(float(cuts[-1]), cuts)
        _check("as large as the picture: the picture", of_full.map(func(part): return [part[0], part[1]]), of_full.map(func(part): return [float(part[2]), float(part[3])]))
        var more: Array = StampBox.parts(float(cuts[-1]) + 4.0 * (cuts[2] - cuts[1]), cuts)
        _check("longer: more leaves", more.size(), of_full.size() + 4)
        for part in more:
            _check("and not longer ones", is_equal_approx(part[1] - part[0], float(part[3] - part[2])), true)
    _done()


func _test_the_art_is_asked_for_once() -> void:
    var script: GDScript = load("res://scripts/parchment_window.gd")
    script._textures.clear()
    # A port where nobody answers: the requests stay on their way for the test.
    var api: String = root.get_node("Auth").api_base
    root.get_node("Auth").api_base = "http://127.0.0.1:9"
    var windows := _windows(Callable())
    var asked := 0
    for name in windows:
        asked += _requests(windows[name][0])
    _check("the sheet and the quill, once for all the windows", asked, 2)
    # The window that asked is gone before the answer: another one asks again.
    var paths: Array = script._fetching.keys()
    _free(windows)
    _check("nothing is waited for that nobody asks", script._fetching.size(), 0)
    windows = _windows(Callable())
    _check("asked for again", script._fetching.keys(), paths)
    _free(windows)
    root.get_node("Auth").api_base = api
    _done()


func _requests(window: Node) -> int:
    return window.get_children().filter(func(child): return child is HTTPRequest).size()


func _test_the_art_reaches_every_window() -> void:
    var script: GDScript = load("res://scripts/parchment_window.gd")
    script._textures.clear()
    var api: String = root.get_node("Auth").api_base
    root.get_node("Auth").api_base = "http://127.0.0.1:9"
    var windows := _windows(Callable())
    for name in windows:
        windows[name][1].call()
        _check("%s: plain paper at first" % name, windows[name][0].sheet.get_theme_stylebox("panel") is StyleBoxFlat, true)
    var first: CanvasLayer = windows["story"][0]
    first._art_landed(script.SHEET_ART, 404, PackedByteArray())
    first._art_landed(script.SHEET_ART, 200, "no picture".to_utf8_buffer())
    _check("an answer that is no picture is not kept", script._textures.has(script.SHEET_ART), false)
    first._art_landed(script.SHEET_ART, 200, Image.create(465, 273, false, Image.FORMAT_RGBA8).save_png_to_buffer())
    for name in windows:
        _check("%s: the torn sheet" % name, windows[name][0].sheet.get_theme_stylebox("panel") is StyleBoxTexture, true)
    _free(windows)
    script._textures.clear()
    root.get_node("Auth").api_base = api
    _done()


## The story stays: a finish or an omen cannot be read again.
func _test_a_press_beside_it() -> void:
    var was: Vector2i = root.size
    root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
    root.size = Vector2i(1280, 720)
    var windows := _windows()
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        var log := []
        window.opened.connect(func(): log.append("opened"))
        window.closed.connect(func(): log.append("closed"))
        windows[name][1].call()
        for i in 6:
            await process_frame
        _click(window.sheet.get_global_rect().position + Vector2(4, 40))
        _check("%s: a press on it does not" % name, window.is_open(), true)
        _click(window.sheet.get_global_rect().position - Vector2(10, 10))
        if name == "story":
            _check("%s: a press beside it does not close it" % name, [window.is_open(), log], [true, ["opened"]])
        else:
            _check("%s: a press beside it closes it" % name, [window.is_open(), log], [false, ["opened", "closed"]])
        window.close()
        _check("%s: closed once" % name, log.size(), 2)
    _free(windows)
    root.size = was
    _done()


## The Pay box is of a higher layer, the mending of the same one and later in the tree. Both
## take Escape only after _input, so the notices under them have to leave it.
func _test_under_another_window() -> void:
    var windows := _windows()
    var pay: CanvasLayer = load("res://scripts/pay_panel.gd").new()
    pay.send_hook = func(_route, _body): pass
    var mending: CanvasLayer = load("res://scripts/repair_panel.gd").new()
    var over := {"the Pay box": [pay, pay.open],
        "mending": [mending, func(): mending.show_offer({"object_id": "x", "site_kind": "road", "form": "fence", "steps": 3, "chest_can_pay": true})]}
    var talk := LineEdit.new()
    root.add_child(talk)
    for other in over:
        root.add_child(over[other][0])
        over[other][0].add_to_group("modal_windows")
    var board: CanvasLayer = windows["notices"][0]
    for other in over:
        windows["notices"][1].call()
        over[other][1].call()
        _escape()
        _check("notices under %s: Escape closes the upper one" % other, [board.is_open(), over[other][0].is_open()], [true, false])
        _escape(true, true)
        _check("notices under %s: not by a key that is held down" % other, board.is_open(), true)
        _escape(false)
        _escape()
        _check("notices under %s: then this one" % other, board.is_open(), false)
        _escape(false)
    pay.open()
    pay._show_page(pay.Page.GIVE)
    pay.give_for_field.grab_focus()
    windows["notices"][1].call()
    _check("notices: they leave the keyboard to the window above", pay.give_for_field.has_focus(), true)
    board.close()
    pay.close()
    talk.grab_focus()
    windows["notices"][1].call()
    pay.open()
    pay._show_page(pay.Page.GIVE)
    pay.give_for_field.grab_focus()
    board.close()
    _check("notices closed under it: they do not take the keyboard for the talk box", pay.give_for_field.has_focus(), true)
    pay.close()
    talk.free()
    for other in over:
        over[other][0].free()
    _free(windows)
    _done()


## A stall's window under these closes on Escape too, and is not to get any part of the press.
func _test_escape_stays_in_the_window() -> void:
    var windows := _windows()
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        windows[name][1].call()
        _escape()
        _check("%s: Escape closes it, and goes no further" % name, [window.is_open(), root.is_input_handled()], [false, true])
        _escape(false)
        _check("%s: nor does the release" % name, root.is_input_handled(), true)
        _escape()
        _check("%s: the next press is for the others" % name, root.is_input_handled(), false)
        _escape(false)
    _free(windows)
    _done()


func _test_the_keyboard_comes_back() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var windows := _windows()
    var field := LineEdit.new()
    root.add_child(field)
    for name in windows:
        var window: CanvasLayer = windows[name][0]
        field.grab_focus()
        windows[name][1].call()
        _check("%s: the talk box does not have the keyboard" % name, field.has_focus(), false)
        await process_frame
        window.close()
        _check("%s: and has it again" % name, field.has_focus(), true)
        guard._touch_text = true
        windows[name][1].call()
        window.close()
        _check("%s: not on a touch screen, where it would come up" % name, field.has_focus(), false)
        guard._touch_text = false
        field.grab_focus()
        windows[name][1].call()
        window.reset()
        _check("%s: nor after a logout" % name, [field.has_focus(), window.is_open()], [false, false])
    # The note opens under "For your attention", which then closes over it.
    field.grab_focus()
    windows["attention"][1].call()
    windows["note"][1].call()
    windows["attention"][0].close()
    _check("not while another window is still open", field.has_focus(), false)
    field.free()
    _free(windows)
    _done()


## Name, touch, held upright, pixels.
const SCREENS := [
    ["a desktop", false, false, Vector2i(1280, 720)],
    ["a phone held sideways", true, false, Vector2i(1558, 720)],
    ["a phone held upright", true, true, Vector2i(720, 1558)],
]

func _test_on_every_screen() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var was: Vector2i = root.size
    for screen in SCREENS:
        guard._touch_text = screen[1]
        guard._upright = screen[2]
        root.size = screen[3]
        root.content_scale_mode = Window.CONTENT_SCALE_MODE_DISABLED
        var windows := _windows()
        for name in windows:
            var window: CanvasLayer = windows[name][0]
            windows[name][1].call()
            for i in 6:
                await process_frame
            var what := "%s, %s" % [screen[0], name]
            var room := Rect2(Vector2(0, guard.top_bar_height()), Vector2(screen[3]) - Vector2(0, guard.top_bar_height()))
            _check("%s: on the screen, under the bar" % what, room.encloses(window.sheet.get_global_rect()), true)
            var finger: float = window._tap()
            for button in window.sheet.find_children("*", "Button", true, false):
                if button.is_visible_in_tree() and not button.toggle_mode:
                    _check("%s, %s: on the sheet, and as high as a finger" % [what, button.text],
                        [window.sheet.get_global_rect().encloses(button.get_global_rect()), button.size.y >= finger], [true, true])
            # Turned while it is open.
            var turned := Vector2(screen[3].y, screen[3].x)
            root.size = turned
            for i in 6:
                await process_frame
            _check("%s, turned: on the screen" % what, [window.is_open(), Rect2(Vector2.ZERO, turned).encloses(window.sheet.get_global_rect())], [true, true])
            root.size = screen[3]
            window.close()
        _free(windows)
    guard._touch_text = false
    guard._upright = false
    root.size = was
    _done()


## Words that come and go on an open window: the sheet is as high as what is on it, no more.
func _test_the_sheet_gets_smaller_again() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var was: Vector2i = root.size
    for screen in SCREENS:
        guard._touch_text = screen[1]
        guard._upright = screen[2]
        root.size = screen[3]
        var windows := _windows()
        var note: CanvasLayer = windows["note"][0]
        var story: CanvasLayer = windows["story"][0]
        var steps := [
            ["two names", note, func(): note.open("walker", "Walker Residence", PEOPLE)],
            ["one name and a refusal", note, func():
                note.open("walker", "Walker Residence", [PEOPLE[0]])
                note.show_error("You are not at that door.")],
            ["a long page", story, func(): story._show({"key": "k", "kind": "finish", "chapter": "Arrival", "title": "Make Camp", "text": "You carry a tent. ".repeat(20)})],
            ["a short page", story, func(): story._show({"key": "l", "kind": "omen", "text": "The fire sinks."})],
        ]
        for step in steps:
            step[2].call()
            for i in 6:
                await process_frame
            var sheet: Control = step[1].sheet
            _check("%s, %s: no bare paper" % [screen[0], step[0]], sheet.size.y, sheet.get_combined_minimum_size().y)
            var room: Vector2 = Vector2(guard.top_bar_height(), screen[3].y * (1.0 - step[1]._keys_share))
            var over: float = sheet.global_position.y - room.x
            var under: float = room.y - sheet.get_global_rect().end.y
            if sheet.size.y <= room.y - room.x:
                _check("%s, %s: in the middle" % [screen[0], step[0]], absf(over - under) <= 2.0, true)
            else:
                _check("%s, %s: higher than its room, so right under the bar" % [screen[0], step[0]], absf(over) <= 2.0, true)
        _free(windows)
    guard._touch_text = false
    guard._upright = false
    root.size = was
    _done()
