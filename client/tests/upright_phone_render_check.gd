extends "res://tests/rooms_render_check.gd"

## THE tool for seeing any play screen or popup on a phone (LLM-1410, LLM-1499):
## the real top bar, room window and talk panel, with the phone's keyboard, and a
## popup over them. Look at a phone layout here, never at a popup alone on a plain
## field. A new popup gets a line in POPUPS and its steps below. Not a CI suite: the headless renderer draws nothing.
## Runs windowed, by hand, once per picture:
##   godot_console --path client --resolution 640x360 --script res://tests/upright_phone_render_check.gd -- upright
##   godot_console --path client --resolution 460x990 --script res://tests/upright_phone_render_check.gd -- upright window
## The words after "--": "upright" (else sideways); "typing", upright with the
## phone's keyboard open, a grey block here; "draft", upright with words not
## sent; "tablet", a tablet (800x1280 CSS px) in place of a phone;
## "asleep", the top bar of a sleeper; "menu", the game menu open; "desktop", a
## desktop in place of a phone, in the window (--resolution 1280x720); "outside", no room open; "inn", the Inn
## for the Tavern; "dpr3", three
## device px to a CSS px, else two; "window", drawn in the window itself.
## Without "window" the phone's screen (390x844 CSS px) is a SubViewport, as an
## upright one is taller than a monitor. Its 2D override stands in for the
## project's stretch. Clothes come out in the wrong colours there when the room
## is cut; in a window, as in the game, they do not.
## A name from POPUPS plays that popup's steps, one picture each, joined left to
## right. Works with "upright", "outside" and "inn" too:
##   godot_console --path client --resolution 640x360 --script res://tests/upright_phone_render_check.gd -- upright pay
## Saves PHONE_OUT_DIR/tavern-<words>.png.

const PHONE_OUT_DIR := "C:/tmp/llm/upright/"
const PHONE_KEYS := 0.39     # the share of the screen, from a screenshot of an Android phone
const TABLET_KEYS := 0.3     # a guess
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

## Popup -> its steps, methods here, in the order a player meets them.
const POPUPS := {
    # A popup of the Toast autoload is in the window, not the SubViewport: "window".
    "cold": ["_step_cold"],
    "credits": ["_step_credits", "_step_credits_end"],
    "pay": ["_step_typing", "_step_pay_opens", "_step_pay_deal", "_step_pay_give_note"],
    "story": ["_step_story_catch_up", "_step_story_omen", "_step_story_finish", "_step_story_rank", "_step_story_rank_down", "_step_story_offer"],
}
const STEP_FRAMES := 30
const STEP_GAP := 24

var _steps: Array = []
var _shots: Array = []
var _keys: CanvasLayer = null

var _vp: Viewport = null
var _words: PackedStringArray = []
var _talk: CanvasLayer = null
var _frames := 0


func _run_once() -> void:
    create_timer(40.0).timeout.connect(quit.bind(2))     # never left running
    _words = OS.get_cmdline_user_args()
    # Set as the web build sets them on a phone, before any panel is built.
    var guard: Node = root.get_node("OrientationGuard")
    var desktop := _words.has("desktop")
    guard._touch_text = not desktop
    guard._phone = not desktop and not _words.has("tablet")
    ThemeDB.fallback_font_size = guard.text_size(ThemeDB.fallback_font_size)
    if desktop or _words.has("window"):
        guard._apply_base()
        _vp = root
    else:
        var screen := Vector2i(800, 1280) if _words.has("tablet") else Vector2i(390, 844)
        if not _words.has("upright"):
            screen = Vector2i(screen.y, screen.x)
        screen *= 3 if _words.has("dpr3") else 2
        guard._upright = not guard.is_sideways(screen, "")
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
    for word in _words:
        _steps.append_array(POPUPS.get(word, []))
    if not _steps.is_empty():
        call(_steps[0])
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
            _talk.keyboard_share = _keys_share
            _talk._start_typing()
            _build_phone_keys()


func _keys_share() -> float:
    return TABLET_KEYS if _words.has("tablet") else PHONE_KEYS


## Where the phone draws its own keyboard over the page.
func _build_phone_keys() -> void:
    var layer := CanvasLayer.new()
    layer.layer = 100
    var keys := ColorRect.new()
    keys.color = Color(0.82, 0.84, 0.86)
    keys.anchor_top = 1.0 - _keys_share()
    keys.anchor_right = 1.0
    keys.anchor_bottom = 1.0
    layer.add_child(keys)
    _vp.add_child(layer)
    _keys = layer


## The keyboard is drawn while some field has the phone's focus, as on a phone.
func _follow_keys() -> void:
    if _steps.is_empty():
        return
    var field: Control = _vp.gui_get_focus_owner()
    var up := field is LineEdit or field is TextEdit
    if up and _keys == null:
        _build_phone_keys()
    if _keys != null:
        _keys.visible = up


func _step_cold() -> void:
    root.get_node("Toast").notice("You are getting cold. Any roof will help, and a lit fire is better.")


# --- the credits scroll ---

var _credits: CanvasLayer = null

func _step_credits() -> void:
    _credits = load("res://scripts/credits_scroll.gd").new()
    _vp.add_child(_credits)
    _credits.open()


func _step_credits_end() -> void:
    _credits._roll = _credits.Roll.OFF
    _credits.body_scroll.scroll_vertical = 100000


# --- the Pay box (LLM-1499) ---

func _step_typing() -> void:
    _talk.keyboard_share = func() -> float: return _keys_share() if _keys != null and _keys.visible else 0.0
    _talk.speech_input.text = ""
    if _words.has("upright"):
        _talk._start_typing()


func _step_pay_opens() -> void:
    var box = _talk.pay_panel
    box.send_hook = func(_route, _body): pass
    box.set_catalog([
        {"name": "stew", "display_label": "Stew", "disposition": "eat_here", "one": "bowl of stew", "many": "bowls of stew"},
        {"name": "ale", "display_label": "Ale", "disposition": "choice", "one": "mug of ale", "many": "mugs of ale"},
        {"name": "bread", "display_label": "Bread", "disposition": "choice", "one": "loaf of bread", "many": "loaves of bread"},
        {"name": "flour", "display_label": "Flour", "disposition": "take_home", "one": "bag of flour", "many": "bags of flour"}])
    _talk.character_name = "Jefferey"
    _talk.pc_coins = 14
    _talk.pc_inventory = [{"item_kind": "flour", "quantity": 2, "tradeable": 2, "actions": []}]
    _talk.vendor_mentions = {"John Ellis": ["ale", "bread"]}
    _talk.vendor_mention_prices = {"John Ellis": {"ale": 2, "bread": 2}}
    _talk.vendor_last_lines = {"John Ellis": "There is, and it's hot. Three coins the bowl, with bread."}
    box.quotes = [{"quote_id": 1, "seller": "John Ellis", "item": "stew", "qty": 1, "amount": 3,
        "consume_now": true, "targeted": true, "lines": []}]
    box._open_by_itself("John Ellis")


func _step_pay_deal() -> void:
    var box = _talk.pay_panel
    box.start_deal("John Ellis", "ale")
    box._on_qty(2)
    box._on_add_good("flour")
    box._on_amount(1)


func _step_pay_give_note() -> void:
    _talk.pay_panel.start_give("John Ellis")
    _talk.pay_panel.give_for_field.grab_focus()


# --- the story popup (LLM-893) ---

const STORY_ART := "C:/dev/llm-memory-village-tiles"     # the private art, not in this repo

var _story: CanvasLayer = null

func _story_sheet(item: Dictionary, more: bool = false) -> void:
    if _story == null:
        _story = load("res://scripts/story_panel.gd").new()
        _story.texture_hook = func(path: String) -> Texture2D:
            var img := Image.load_from_file(OS.get_environment("STORY_ART") + path if OS.has_environment("STORY_ART") else STORY_ART + path)
            return ImageTexture.create_from_image(img) if img != null else null
        _vp.add_child(_story)
    _story._queue = [{}] if more else []
    _story._show(item)


func _step_story_catch_up() -> void:
    _story_sheet({"kind": "catch_up", "chapter": "Arrival", "titles": ["Make Camp", "A Fire of Your Own"], "standing_gain": 20,
        "text": "You have already made a start here: your tent stands and your fire burns."}, true)


func _step_story_omen() -> void:
    _story_sheet({"kind": "omen", "text": "The fire sinks all at once, as if a hand were laid on it, and then burns on as before."}, true)


func _step_story_finish() -> void:
    _story_sheet({"kind": "finish", "chapter": "Arrival", "title": "Make Camp", "standing_gain": 10,
        "text": "Your tent stands. Whatever else this place gives you, you have a roof of your own."}, true)


func _step_story_rank() -> void:
    _story_sheet({"kind": "rank", "title": "Sojourner", "text": "The town has marked you a Sojourner."}, true)


func _step_story_rank_down() -> void:
    _story_sheet({"kind": "rank_down", "title": "Sojourner", "text": "The town no longer counts you among its Inhabitants."})


func _step_story_offer() -> void:
    _story_sheet({"kind": "offer", "chapter": "Arrival", "title": "A Word with Your Neighbors",
        "text": "The common room at the Inn is crowded, and a bed there costs coin. You carry a tent. Find a patch of open grass, away from the doors and the pens, and pitch it."})


func _build_top_bar() -> void:
    var layer := CanvasLayer.new()
    var bar_script: GDScript = load("res://scripts/top_bar.gd")
    layer.layer = bar_script.LAYER
    _vp.add_child(layer)
    var bar: PanelContainer = bar_script.new()
    layer.add_child(bar)
    bar.menu.set_village_date("1692-12-21", "winter")
    bar.menu.set_village_hour(19)
    bar.set_needs({"hunger": 6, "thirst": 4, "tiredness": 9})
    bar.set_purse(14, [])
    bar.menu.set_character_name("Jefferey Dafoe")
    bar.menu.set_clothes_visible(true)
    bar.menu.set_lodging("the Inn", "through 23 December")
    bar.menu.set_story({"standing": 10, "rank": {"id": "stranger", "name": "Stranger", "at": 0},
        "next_rank": {"id": "sojourner", "name": "Sojourner", "at": 50}, "prose": "No one here knows your name.",
        "mission": {"title": "A Fire of Your Own"}})
    if _words.has("menu"):
        bar.menu.set_admin(_words.has("desktop"))
        bar.menu.toggle()
    if _words.has("asleep"):
        bar.set_sleep_state(true, "the Hannah Boggs Inn", "2026-12-22T12:00:00Z")


func _tick() -> void:
    _frames += 1
    _follow_keys()
    if _frames < STEP_FRAMES:
        return
    if not _steps.is_empty():
        _shots.append(_vp.get_texture().get_image())
        _steps.pop_front()
        _frames = 0
        if not _steps.is_empty():
            call(_steps[0])
            return
        _save_steps()
        quit(0)
        return
    DirAccess.make_dir_recursive_absolute(PHONE_OUT_DIR)
    var path := "%stavern-%s.png" % [PHONE_OUT_DIR, "-".join(_words)]
    _vp.get_texture().get_image().save_png(path)
    print("saved ", path, " visible ", _vp.get_visible_rect().size, " stretch ", _panel._stretch,
        " room k ", _panel.k, " talk ", _panel.talk_height(), " stage ", _panel.stage.custom_minimum_size)
    quit(0)


func _save_steps() -> void:
    var one: Vector2i = _shots[0].get_size()
    var strip := Image.create(one.x * _shots.size() + STEP_GAP * (_shots.size() - 1), one.y, false, Image.FORMAT_RGBA8)
    strip.fill(Color.WHITE)
    for i in _shots.size():
        _shots[i].convert(Image.FORMAT_RGBA8)
        strip.blit_rect(_shots[i], Rect2i(Vector2i.ZERO, one), Vector2i(i * (one.x + STEP_GAP), 0))
    DirAccess.make_dir_recursive_absolute(PHONE_OUT_DIR)
    var path := "%stavern-%s.png" % [PHONE_OUT_DIR, "-".join(_words)]
    strip.save_png(path)
    print("saved ", path, " steps ", _shots.size())
