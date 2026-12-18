extends SceneTree

## Rendered check of the talk panel on a phone (LLM-1402; not a CI suite: the
## headless renderer draws nothing). Runs windowed, by hand, at a phone's
## landscape screen (844x390 CSS px at a device pixel ratio of 2):
##   godot_console --path client --resolution 1688x780 --script res://tests/phone_talk_render_check.gd
## Builds the talk panel as on a phone (touch text, the phone layout), with a
## few lines of talk and our keyboard up, over a plain field, and saves one
## frame as OUT_DIR/phone-talk.png.

const OUT_DIR := "C:/tmp/llm/llm1402/"
# A hard stop in case a frame never comes (a windowed run left open).
const QUIT_AFTER_SEC := 20.0

var _talk: CanvasLayer = null
var _frames := 0


func _initialize() -> void:
    create_timer(QUIT_AFTER_SEC).timeout.connect(func() -> void: quit(1))
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    DirAccess.make_dir_recursive_absolute(OUT_DIR)
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    guard._phone = true
    ThemeDB.fallback_font_size = guard.text_size(ThemeDB.fallback_font_size)

    var field := ColorRect.new()
    field.color = Color(0.29, 0.36, 0.20)
    field.set_anchors_preset(Control.PRESET_FULL_RECT)
    var back := CanvasLayer.new()
    back.layer = -1
    back.add_child(field)
    root.add_child(back)

    _talk = load("res://scripts/talk_panel.gd").new()
    root.add_child(_talk)
    # No server here: stop the /pc/me poll so its failure path does not hide
    # the sheet.
    _talk.refresh_timer.stop()
    if _talk.http_me.request_completed.is_connected(_talk._on_me_completed):
        _talk.http_me.request_completed.disconnect(_talk._on_me_completed)
    _talk.context_label.text = "General Store"
    _talk.huddle_members = [{"name": "Elizabeth Porter", "role": "storekeeper"}]
    _talk._update_nearby_chips()
    _talk._append_log_line("You", "Do you have anything to eat?")
    _talk._append_log_line("Elizabeth Porter", "Bread from this morning, and a wedge of cheese if you have the coin.")
    _talk._append_log_line("You", "How much for the cheese?")
    _talk.is_open = true
    _talk.sheet_anchor.visible = true
    _talk.talk_launcher.visible = false
    _talk.speech_input.text = "Two coins, then"
    _talk._show_own_keyboard()
    _talk._update_responsive_layout()
    process_frame.connect(_tick)


func _tick() -> void:
    _frames += 1
    if _frames < 10:
        return
    var path := OUT_DIR + "phone-talk.png"
    root.get_texture().get_image().save_png(path)
    print("saved ", path, " visible rect ", root.get_visible_rect().size)
    quit(0)
