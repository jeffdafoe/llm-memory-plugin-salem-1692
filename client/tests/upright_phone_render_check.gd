extends "res://tests/rooms_render_check.gd"

## Rendered check of the Tavern on a phone after a bit of talk, sideways and
## upright (LLM-1410). Not a CI suite: the headless renderer draws nothing.
## Runs windowed, by hand, once per picture:
##   godot_console --path client --resolution 640x360 --script res://tests/upright_phone_render_check.gd -- upright
##   godot_console --path client --resolution 460x990 --script res://tests/upright_phone_render_check.gd -- upright window
## The words after "--": "upright" (else sideways); "typing", upright with the
## phone's keyboard open, a grey block here; "draft", upright with words not
## sent; "nokeys", sideways with our keyboard down;
## "asleep", the top bar of a sleeper; "outside", no room open; "inn", the Inn
## for the Tavern; "dpr3", three
## device px to a CSS px, else two; "window", drawn in the window itself.
## Without "window" the phone's screen (390x844 CSS px) is a SubViewport, as an
## upright one is taller than a monitor. Its 2D override stands in for the
## project's stretch. Clothes come out in the wrong colours there when the room
## is cut; in a window, as in the game, they do not.
## Saves OUT_DIR/tavern-<words>.png.

const PHONE_OUT_DIR := "C:/tmp/llm/upright/"
const PHONE_KEYS := 0.39     # the share of the screen, from a screenshot of an Android phone
const TALK := [
    ["You", "Evening. Is there stew tonight?"],
    ["John Ellis", "There is, and it's hot. Three coins the bowl, with bread."],
    ["You", "And a cup of cider?"],
    ["John Ellis", "Cider's gone till the carter comes. Ale, if you'll have it."],
    ["You", "Ale, then. Who's the fellow by the fire?"],
    ["John Ellis", "That's Lewis Walker. He'll play later if the room's kind to him."],
    ["You", "Is he any good?"],
    ["Lewis Walker", "Good enough that nobody's thrown a cup at me yet."],
]

var _vp: Viewport = null
var _words: PackedStringArray = []
var _talk: CanvasLayer = null
var _frames := 0


func _run_once() -> void:
    create_timer(40.0).timeout.connect(quit.bind(2))     # never left running
    _words = OS.get_cmdline_user_args()
    # Set as the web build sets them on a phone, before any panel is built.
    var guard: Node = root.get_node("OrientationGuard")
    guard._touch_text = true
    guard._phone = true
    ThemeDB.fallback_font_size = guard.text_size(ThemeDB.fallback_font_size)
    if _words.has("window"):
        guard._apply_base()
        _vp = root
    else:
        var screen := Vector2i(390, 844) if _words.has("upright") else Vector2i(844, 390)
        screen *= 3 if _words.has("dpr3") else 2
        guard._upright = guard.is_upright_phone(true, screen)
        var base := Vector2(guard.design_base(guard._upright))
        var scale := minf(screen.x / base.x, screen.y / base.y)
        var sub := SubViewport.new()
        sub.size = screen
        sub.size_2d_override = Vector2i((Vector2(screen) / scale).round())
        sub.size_2d_override_stretch = true
        sub.render_target_update_mode = SubViewport.UPDATE_ALWAYS
        root.add_child(sub)
        _vp = sub

    # What shows of the village behind the room window.
    var field := ColorRect.new()
    field.color = Color(0.29, 0.36, 0.20)
    field.set_anchors_preset(Control.PRESET_FULL_RECT)
    var back := CanvasLayer.new()
    back.layer = -1
    back.add_child(field)
    _vp.add_child(back)

    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    _vp.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"

    _build_talk()
    _build_top_bar()
    _panel.set_talk_sheet(_talk.talk_sheet)
    _panel.talk_top_changed.connect(_talk.set_room_bottom)
    if not _words.has("outside"):
        # The player's character is the first guest.
        _panel.pc_actor_id = "p0"
        _open(SCENES[2] if _words.has("inn") else SCENES[0])
    process_frame.connect(_tick)


func _build_talk() -> void:
    _talk = load("res://scripts/talk_panel.gd").new()
    _vp.add_child(_talk)
    # No server here: stop the /pc/me poll so its failure path does not hide
    # the sheet.
    _talk.refresh_timer.stop()
    if _talk.http_me.request_completed.is_connected(_talk._on_me_completed):
        _talk.http_me.request_completed.disconnect(_talk._on_me_completed)
    _talk.context_label.text = "Tavern"
    _talk.huddle_members = [{"name": "John Ellis", "role": "tavern keeper"}, {"name": "Lewis Walker", "role": "wright"}]
    _talk._update_nearby_chips()
    for line in TALK:
        _talk._append_log_line(line[0], line[1])
    _talk.is_open = true
    _talk.sheet_anchor.visible = true
    _talk.talk_launcher.visible = false
    var upright := _words.has("upright")
    if not upright or _words.has("typing") or _words.has("draft"):
        _talk.speech_input.text = "I'll take the stew and an ale"
    _talk._update_responsive_layout()
    if upright:
        _talk._update_tap_hint()
        if _words.has("typing"):
            _talk.keyboard_share = func() -> float: return PHONE_KEYS
            _talk._start_typing()
            _build_phone_keys()
    elif not _words.has("nokeys"):
        _talk._show_own_keyboard()
        _talk._update_responsive_layout()


## Where the phone draws its own keyboard over the page.
func _build_phone_keys() -> void:
    var layer := CanvasLayer.new()
    layer.layer = 100
    var keys := ColorRect.new()
    keys.color = Color(0.82, 0.84, 0.86)
    keys.anchor_top = 1.0 - PHONE_KEYS
    keys.anchor_right = 1.0
    keys.anchor_bottom = 1.0
    layer.add_child(keys)
    _vp.add_child(layer)


func _build_top_bar() -> void:
    var layer := CanvasLayer.new()
    layer.layer = _talk.layer + 1
    _vp.add_child(layer)
    var bar: PanelContainer = load("res://scripts/top_bar.gd").new()
    layer.add_child(bar)
    bar.set_village_date("1692-12-21", "winter")
    bar.set_village_hour(19)
    bar.set_needs({"hunger": 6, "thirst": 4, "tiredness": 9})
    bar.set_purse(14, [])
    bar.set_username("jeff")
    bar.set_character_name("Jefferey Dafoe")
    bar.set_dress_visible(true)
    bar.set_lodging("the Inn", "through 23 December")
    if _words.has("asleep"):
        bar.set_sleep_state(true, "the Hannah Boggs Inn", "1692-12-22T11:00:00Z")


func _tick() -> void:
    _frames += 1
    if _frames < 30:
        return
    DirAccess.make_dir_recursive_absolute(PHONE_OUT_DIR)
    var path := "%stavern-%s.png" % [PHONE_OUT_DIR, "-".join(_words)]
    _vp.get_texture().get_image().save_png(path)
    print("saved ", path, " visible ", _vp.get_visible_rect().size, " stretch ", _panel._stretch,
        " room k ", _panel.k, " talk ", _panel.talk_height(), " stage ", _panel.stage.custom_minimum_size)
    quit(0)
