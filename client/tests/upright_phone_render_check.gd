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
## "asleep", the top bar of a sleeper; "menu", the game menu open (with "admin", as an admin has it); "desktop", a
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
## Saves PHONE_OUT_DIR/tavern-<words>.png. The environment can set PHONE_OUT_DIR, for a run in WSL.

var PHONE_OUT_DIR := OS.get_environment("PHONE_OUT_DIR") if OS.has_environment("PHONE_OUT_DIR") else "C:/tmp/llm/upright/"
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
    "attention": ["_step_attention_icon", "_step_attention", "_step_letters", "_step_letter", "_step_letter_long"],
    # A popup of the Toast autoload is in the window, not the SubViewport: "window".
    "cold": ["_step_cold"],
    "coordinator": ["_step_coordinator_none", "_step_coordinator_code", "_step_coordinator_declined", "_step_coordinator_own", "_step_coordinator_leave", "_step_coordinator_leaving"],
    "requests": ["_step_request", "_step_request_same_key", "_step_requests", "_step_request_done"],
    "credits": ["_step_credits", "_step_credits_end"],
    "pack": ["_step_talk", "_step_pack", "_step_pack_card", "_step_pack_key", "_step_pack_full"],
    "clothes": ["_step_clothes", "_step_clothes_new"],
    "mends": ["_step_mend_offer", "_step_mend_fence", "_step_mend_crate", "_step_mend_sign"],
    "mends2": ["_step_mend_post", "_step_mend_winch", "_step_mend_road", "_step_mend_shop"],
    "dance": ["_step_dance_floor", "_step_dance", "_step_dance_yes"],
    "door": ["_step_door", "_step_door_unanswered", "_step_note", "_step_feed"],
    "fire": ["_step_fire", "_step_fire_game", "_step_candle", "_step_notice"],
    "notice": ["_step_notice", "_step_notice_last", "_step_notice_one", "_step_notice_bare"],
    "grave": ["_step_look", "_step_look_long"],
    "settings": ["_step_settings", "_step_settings_page", "_step_settings_typing"],
    "sign": ["_step_sign", "_step_sign_two", "_step_sign_long"],
    "woods": ["_step_woods"],     # a Toast too
    "note": ["_step_note", "_step_note_ready"],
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
var _bar: PanelContainer = null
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
    if _steps.is_empty() or _words.has("desktop"):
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


# --- the pack, clothes, mending and the small popups (LLM-1410) ---

var _shown: Node = null

## One popup at a time: the last one goes. A Control gets a layer of its own.
func _popup(node: Node) -> Node:
    if _shown != null:
        _shown.queue_free()
    _shown = node
    if node is Control:
        _shown = CanvasLayer.new()
        _shown.layer = 5
        _shown.add_child(node)
    _vp.add_child(_shown)
    return node


const PACK_ITEMS := [
    {"item_kind": "bread", "display_label": "Bread", "quantity": 2, "category": "food", "actions": ["eat"]},
    {"item_kind": "duck_pendant", "display_label": "Duck pendant", "quantity": 1, "category": "charm", "actions": ["wear"]},
    {"item_kind": "horn_lantern", "display_label": "Horn lantern", "quantity": 1, "category": "tool", "actions": ["light"]},
    {"item_kind": "tent", "display_label": "Tent — pitched by the Inn", "quantity": 0, "pitched": true, "uncounted": true, "actions": ["strike"]},
    {"item_kind": "parchment", "display_label": "Parchment", "quantity": 3, "category": "writing"},
]
var _pack_box: Control = null

## The bare screen: the bar is laid out only after it is first drawn.
func _step_talk() -> void:
    pass


func _step_pack() -> void:
    _pack_box = _popup(load("res://scripts/inventory_panel.gd").new())
    _pack_box.set_inventory(PACK_ITEMS)
    _pack_box.set_lodging("Inn", "for 3 more nights")
    _pack_box.show_at(_bar.pack_button.get_global_rect())


func _step_pack_card() -> void:
    var items := PACK_ITEMS.duplicate(true)
    for item in items:
        item["description"] = "Baked this morning, dark and heavy, with a crust that would turn a knife. It keeps for three days."
    _pack_box.set_inventory(items)
    _pack_box.toggle_card("bread")


func _step_pack_key() -> void:
    _pack_box.toggle_card("lodging:room_key")


## One of everything that has an icon.
func _step_pack_full() -> void:
    var items := []
    for file in DirAccess.get_files_at("res://assets/ui/pack"):
        if file.ends_with(".png"):
            items.append({"item_kind": file.get_basename(), "display_label": file, "quantity": items.size() % 15 + 1, "actions": ["eat"]})
    _pack_box.toggle_card("lodging:room_key")
    _pack_box.set_inventory(items)


func _step_clothes(has_pc := true) -> void:
    var creator: Control = load("res://scripts/character_creator.gd").new()
    creator.world = _world
    _popup(creator)
    creator._in_flight = true      # no request of its own
    creator.open(has_pc, "Jefferey Dafoe" if has_pc else "", {})
    var wardrobe: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/wardrobe.json"))
    if has_pc:
        wardrobe["held"] = wardrobe.get("goods", {}).keys()
    creator._on_wardrobe_loaded(HTTPRequest.RESULT_SUCCESS, 200, PackedStringArray(), JSON.stringify(wardrobe).to_utf8_buffer())


func _step_clothes_new() -> void:
    _step_clothes(false)


func _mend(site: String, form: String, done := 0, play := true) -> void:
    var panel: CanvasLayer = _popup(load("res://scripts/repair_panel.gd").new())
    panel.send_hook = func(_route): return true
    panel.world = _world
    panel.show_offer({"object_id": "x", "site_kind": site, "form": form, "steps": 3, "steps_done": done, "bounty": 6,
        "chest_can_pay": true, "yours": play, "fact": "three rails of the fence by the common are down after the storm"})
    if play:
        panel._on_repair_pressed()


func _step_mend_offer() -> void:
    _mend("road", "fence", 0, false)

func _step_mend_fence() -> void:
    _mend("road", "fence")

func _step_mend_crate() -> void:
    _mend("road", "crate")

func _step_mend_sign() -> void:
    _mend("road", "signpost")

func _step_mend_post() -> void:
    _mend("well", "")

func _step_mend_winch() -> void:
    _mend("well", "", 2)

func _step_mend_road() -> void:
    _mend("road", "")

func _step_mend_shop() -> void:
    _mend("business", "")


func _step_door() -> void:
    _popup(load("res://scripts/door_panel.gd").new()).open("cole", "Cole Residence")

func _step_door_unanswered() -> void:
    _popup(load("res://scripts/door_panel.gd").new()).open_unanswered("cole", "Cole Residence", PEOPLE)

const PEOPLE := [{"id": "a", "name": "Nathaniel Cole"}, {"id": "b", "name": "Prudence Ward"}]

func _step_note() -> void:
    var note: CanvasLayer = load("res://scripts/note_panel.gd").new()
    note.texture_hook = _story_art
    _popup(note)
    note.open("cole", "Cole Residence", PEOPLE)

## One name, a long note and a refusal: the tallest that it gets.
func _step_note_ready() -> void:
    _shown.open("cole", "Cole Residence", [PEOPLE[0]])
    _shown.note_edit.text = "Mr. Cole, I came by about the fence at the common and found nobody in. ".repeat(2)
    _shown.note_edit.text_changed.emit()
    _shown.show_error("You are not at that door.")

func _step_feed() -> void:
    _popup(load("res://scripts/feed_prompt.gd").new()).open("cow", "Cow 2", "sage")


# --- a dance in the Tavern (LLM-1355) ---

## Lewis Walker plays, a couple dances by the stage, and the player has walked to
## the open floor in front of the long table.
func _step_dance_floor() -> void:
    _open([TAVERN_ID, [["bar", 2, ""], ["stage", 3, ""], ["dance_1", 0, ""], ["dance_2", 6, ""], ["seat_east", 1, "stew"], ["bar_north", 7, "ale"]]])
    _world.placed_npcs["p0"].set_meta("room_square", [6, 7])
    _world.placed_npcs["p2"].set_meta("room_chore", "dance_west")
    _world.placed_npcs["p3"].set_meta("room_chore", "dance_east")
    _panel.open(TAVERN_ID)

func _step_dance() -> void:
    var box: CanvasLayer = load("res://scripts/confirm_box.gd").new()
    _popup(box)
    box.ask("Music is playing and people are dancing. Would you like to join?", "Dance", func(): pass, "Not now")

## The one who sat at the round table has come.
func _step_dance_yes() -> void:
    _shown.close()
    _world.placed_npcs["p0"].set_meta("room_chore", "dance_west")
    _world.placed_npcs["p4"].set_meta("room_square", [7, 7])
    _world.placed_npcs["p4"].set_meta("room_chore", "dance_east")
    _world.meals = {}
    _panel.open(TAVERN_ID)


func _step_fire() -> void:
    _popup(load("res://scripts/fire_panel.gd").new()).open("fire")

func _step_fire_game() -> void:
    _shown._on_light_pressed()

func _step_candle() -> void:
    _popup(load("res://scripts/candle_prompt.gd").new()).show_prompt()

func _step_notice() -> void:
    _notice_board("The Magistrate has ruled on the matter concerning Josiah Thorne and Ezekiel Crane.\nHe found for Ezekiel Crane. The matter is closed.\nThe Magistrate has ruled on the matter concerning Reuben Winslade and Jotham Garrick.\nHe found no case. The matter is closed.")

## A full board: a pair of the town's lines, then a notice as long as the engine lets one be.
func _step_notice_last() -> void:
    _notice_board("The well by the common is broken — no water can be drawn there until it is mended.\nThe town pays 6 coins to the hand who mends it.\nGoodwife Ellis at the farm has cheese and meat for sale, four pence the piece.\nJohn Ellis at the tavern hath ale, bread, and stew for such as would warm themselves, at the common prices.\n" + "Take heed upon the road by the mill, for the snow makes it slippery and travel is hard for horse and foot. ".repeat(3).left(240), 2)
    _shown.turn(1)
    _shown.turn(1)
    _shown.turn(1)

func _step_notice_one() -> void:
    _notice_board("Goodwife Ellis at the farm has cheese and meat for sale, four pence the piece.", 0)

func _step_notice_bare() -> void:
    _notice_board("", 0)

func _notice_board(text: String, pinned := 4) -> void:
    var board: CanvasLayer = load("res://scripts/notice_panel.gd").new()
    board.texture_hook = _story_art
    board.clock = func() -> float: return Time.get_unix_time_from_datetime_string("2026-12-30T23:27:00")
    _popup(board)
    board.show_for_object("board", "Notice Board", text, "2026-12-30T21:25:13Z", pinned)


func _step_look() -> void:
    _popup(load("res://scripts/look_panel.gd").new()).open_look("grave-1", "HERE LYES\nMERCY THORNE\nAGED 31 YEARS")

func _step_look_long() -> void:
    _popup(load("res://scripts/look_panel.gd").new()).open_look("grave-5",
        "HERE LYES THE BODY OF\nCAPT. SAMUEL WARREN\nWHO DEPARTED THIS LIFE\nOCTOBER 3 1687\nIN THE 54 YEAR\nOF HIS AGE")


func _step_sign() -> void:
    _popup(load("res://scripts/look_panel.gd").new()).open_look("road-sign", "Beverly Road")

func _step_sign_two() -> void:
    _popup(load("res://scripts/look_panel.gd").new()).open_look("road-sign", "Marblehead and Gloucester Road")

func _step_sign_long() -> void:
    _popup(load("res://scripts/look_panel.gd").new()).open_look("road-sign", "Beverly, Ipswich, Marblehead, Gloucester, Andover and Topsfield Road")

func _step_woods() -> void:
    root.get_node("Toast").notice("There are only woods that way. The Beverly road leaves the village to the west.")


# --- "For your attention" and the letters (LLM-1642) ---

const LETTER_RULING := "The Magistrate has heard the complaint of Ezekiel Crane, that you took a shovel from his yard and did not bring it back. He finds that the shovel was lent to you, and that it was lent for a day and kept for nine. You shall bring it back before the Sabbath, and pay Ezekiel Crane two coins for the days he dug with his hands.\n\nWhat the Magistrate has ruled, he has ruled."

var _attention: Node = null
var _attention_panel: CanvasLayer = null

func _letter_at(hours: float) -> String:
    return Time.get_datetime_string_from_unix_time(int(Time.get_unix_time_from_system() - hours * 3600.0)) + "Z"


func _attention_letters() -> Array:
    var out := [
        {"id": "l1", "title": "The Magistrate has ruled in your case", "body": LETTER_RULING, "at": _letter_at(20), "read": false, "kept": false},
        {"id": "l2", "title": "Your order has lapsed", "body": "Ezekiel Crane did not have the two shovels ready in time. Your four coins are back in your purse.", "at": _letter_at(50), "read": false, "kept": false},
        {"id": "l3", "title": "Your room at the Inn is no longer held", "body": "Hannah Boggs has let the room to another. The two coins that you paid ahead are lost.", "at": _letter_at(77), "read": false, "kept": false},
        {"id": "l4", "title": "The Magistrate has ruled in the case of Prudence Ward", "body": "The hen is hers.\n\n" + LETTER_RULING, "at": _letter_at(125), "read": true, "kept": true},
    ]
    for i in 9:
        out.append({"id": "l%d" % (i + 5), "title": "Your order has lapsed", "body": "Ezekiel Crane did not have the nails ready in time. Your coins are back in your purse.", "at": _letter_at(240 + 30 * i), "read": true, "kept": i == 4})
    return out


func _step_attention_icon() -> void:
    _attention = load("res://scripts/attention.gd").new()
    _attention.send = func(method: int, _route: String, _body: String, answer: Callable) -> void:
        if method == HTTPClient.METHOD_GET:
            answer.call_deferred(200, JSON.stringify({"run": "a", "rev": 1, "letters": _attention_letters()}))
    _vp.add_child(_attention)
    _attention_panel = load("res://scripts/attention_panel.gd").new()
    _attention_panel.attention = _attention
    _attention_panel.texture_hook = _story_art
    _vp.add_child(_attention_panel)
    _attention.changed.connect(func():
        _bar.name_turns.set_kinds(_attention.new_kinds())
        _bar.menu.set_attention(_attention.known, _attention.waiting()))
    _attention.told("pc", {"run": "a", "rev": 1, "lines": [
        {"kind": "join_requests", "title": "Beverly would like to join your coordinator", "text": "It waits for your answer.",
            "at": _letter_at(4), "waits": true, "new": ["K7QM-2XRD"], "opens": {"what": "join_requests"}},
        {"kind": "letters", "title": "You have 3 new letters", "text": "The newest: The Magistrate has ruled in your case",
            "at": _letter_at(20), "waits": true, "new": ["l1", "l2", "l3"], "opens": {"what": "letters"}}]})
    # A still picture: in the middle of the letter's turn.
    _bar.name_turns.set_process(false)
    _bar.name_turns.pose(_bar.name_turns.SLOT * 2.5)


func _step_attention() -> void:
    _attention_panel.open()

func _step_letters() -> void:
    _attention_panel.show_letters()

func _step_letter() -> void:
    _attention_panel.show_letter("l1")

func _step_letter_long() -> void:
    var long: Dictionary = _attention.letter("l4")
    long["body"] = long["body"] + "\n\n" + "\n\n".join([LETTER_RULING, LETTER_RULING, LETTER_RULING])
    _attention_panel.show_letter("l4")


# --- the village's coordinator (LLM-1638) ---

var _coordinator: Node = null
var _coordinator_panel: CanvasLayer = null
var _coordinator_says := {}

## The window on what the engine would say.
func _coordinator_on(says: Dictionary) -> void:
    _coordinator_says = {"state": "joined", "coordinator": "world.example.com", "code": "", "since": _letter_at(4), "linked": true,
        "message": "This village is connected to world.example.com.", "answer_read": true, "ask_again_at": null, "leaving": null, "requests": null}
    _coordinator_says.merge(says, true)
    if _coordinator == null:
        _coordinator = load("res://scripts/coordinator.gd").new()
        _coordinator.send = func(_method: int, _route: String, _body: String, answer: Callable) -> void:
            answer.call(200, JSON.stringify(_coordinator_says))
        _vp.add_child(_coordinator)
        _coordinator_panel = load("res://scripts/coordinator_panel.gd").new()
        _coordinator_panel.coordinator = _coordinator
        _coordinator_panel.texture_hook = _story_art
        _vp.add_child(_coordinator_panel)
    _coordinator_panel.close()
    _coordinator.begin(true)


## The window of the admins (LLM-1666). On a desktop, "desktop settings".
func _step_settings() -> void:
    var model: Node = load("res://scripts/village_settings.gd").new()
    model.send = func(_method, _route, _body, answer): answer.call(200, FileAccess.get_file_as_string("res://tests/fixtures/village_settings.json"))
    var panel: CanvasLayer = load("res://scripts/settings_panel.gd").new()
    panel.model = model
    panel.add_child(model)
    _popup(panel)
    panel.open()

func _step_settings_page() -> void:
    _shown.turn_to(2)

func _step_settings_typing() -> void:
    _shown.rows["court_daily_case_limit"].field.grab_focus()


func _step_coordinator_none() -> void:
    _coordinator_on({"state": "none", "coordinator": "", "linked": false,
        "message": "This village has no coordinator. Enter the address of one, and it can be connected with other villages."})
    _coordinator_panel.open()
    if _words.has("upright"):
        _coordinator_panel.address_field.grab_focus()

func _step_coordinator_code() -> void:
    _coordinator_on({"state": "asking", "code": "K7QM-2XRD", "linked": false, "message": "Waiting for the owner of world.example.com. Send them this code."})
    _coordinator_panel.open()

func _step_coordinator_declined() -> void:
    _coordinator_on({"state": "declined", "linked": false, "ask_again_at": _letter_at(-14), "message": "The owner of world.example.com has refused this village. You can ask again a day after that."})
    _coordinator_panel.open()

func _step_coordinator_own() -> void:
    _coordinator_on({"requests": _village_requests(), "travelers": {"away": [{"name": "Josiah Thorne", "village": "Beverly"}], "guests": [{"name": "John Ellis", "village": "Ipswich"}]}})
    _coordinator_panel.open()

func _step_coordinator_leave() -> void:
    _coordinator_panel._turn_to(_coordinator_panel.Page.LEAVE)


func _step_coordinator_leaving() -> void:
    _coordinator_on({"state": "leaving", "message": "This village is leaving world.example.com. Whoever travels is called home first.",
        "leaving": {"until": _letter_at(-0.3), "away": [{"name": "Josiah Thorne", "village": "Beverly"}], "guests": [{"name": "John Ellis", "village": "Ipswich"}]}})
    _coordinator_panel.open()


func _village_requests() -> Array:
    return [
        {"code": "B4TN-90HS", "name": "Ipswich", "address": "https://ipswich.example.net", "since": _letter_at(19), "known": "same_key",
            "warning": "Ipswich has the key from before the coordinator's database was restored, so you need not compare the code. Have you ended its connection or given it a new key since that backup?"},
        {"code": "K7QM-2XRD", "name": "Beverly", "address": "https://beverly.example.com", "since": _letter_at(4), "known": "", "warning": ""},
        {"code": "5GDY-C8KV", "name": "[b]Gloucester[/b] Harbour and all the villages of Cape Ann", "address": "https://a-very-long-name-of-a-server.villages.example.com",
            "since": _letter_at(2), "known": "back", "warning": "Gloucester was here before, and comes with another key."},
    ]

func _step_request() -> void:
    _coordinator_on({"requests": [_village_requests()[1]]})
    _coordinator_panel.open_requests()

func _step_request_same_key() -> void:
    _coordinator_on({"requests": [_village_requests()[0]]})
    _coordinator_panel.open_requests()

func _step_requests() -> void:
    _coordinator_on({"requests": _village_requests()})
    _coordinator_panel.open_requests()

func _step_request_done() -> void:
    _coordinator_panel.show_request("K7QM-2XRD")
    _coordinator_says["requests"].pop_at(1)
    _coordinator.decide("Beverly", "K7QM-2XRD", true, "")


# --- the story popup (LLM-893) ---

const STORY_ART := "C:/dev/llm-memory-village-tiles"     # the private art, not in this repo

var _story: CanvasLayer = null

func _story_art(path: String) -> Texture2D:
    var img := Image.load_from_file(OS.get_environment("STORY_ART") + path if OS.has_environment("STORY_ART") else STORY_ART + path)
    return ImageTexture.create_from_image(img) if img != null else null


func _story_sheet(item: Dictionary, more: bool = false) -> void:
    if _story == null:
        _story = load("res://scripts/story_panel.gd").new()
        _story.texture_hook = _story_art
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
    _bar = bar
    layer.add_child(bar)
    bar.menu.set_village_date("1692-12-21", "winter")
    bar.menu.set_village_hour(19)
    bar.set_needs({"hunger": 6, "thirst": 4, "tiredness": 9})
    bar.set_purse(14, [])
    bar.menu.set_character_name("Jefferey Dafoe")
    bar.menu.set_clothes_visible(true)
    bar.menu.set_story({"standing": 10, "rank": {"id": "stranger", "name": "Stranger", "at": 0},
        "next_rank": {"id": "sojourner", "name": "Sojourner", "at": 50}, "prose": "No one here knows your name.",
        "mission": {"title": "A Fire of Your Own"}})
    if _words.has("menu"):
        bar.menu.set_admin(_words.has("desktop"))
        bar.menu.set_coordinator(_words.has("admin"), false)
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
