extends Control
## The player character creator (LLM-691): a live doll on the left,
## one row per wardrobe category on the right (a style cycler and the slot's
## colour swatches), the character's name, Randomize and Save. Opened by main
## on first login (no way out until saved) and from the top bar's shirt icon.
##
## Save: POST /pc/create when the PC does not exist yet or the name changed
## (idempotent — an existing PC is renamed, its sprite untouched), then
## POST /pc/outfit with the composed layer list. The outfit reaches every
## client, this one included, as an npc_sprite_changed frame.
##
## Buy (LLM-715): a piece or dye the player tries on but does not hold gets a
## Buy button while someone in the player's huddle holds it (the wardrobe's
## "sellers"). Buy takes that seller's live quote for one, if there is one, or
## offers the list price through POST /pc/pay; the seller's answer arrives as
## the world's pay_resolved / pay_countered. A bought good is held at once
## (take-home goods move at accept), so the player only has to press Save.
##
## Layout (LLM-727): the rows on the right are for choosing only; a piece the
## player does not hold shows its name in COLOR_TO_BUY. Every buy line sits in
## one full-width section above Save, with the total and the player's coins,
## and Save names how many goods are still to buy. Under the big doll stands
## the same doll at the size the village draws it.

signal saved(character_name: String)
signal closed
## The player answered a seller's counter here, so the Pay box drops it.
signal counter_answered(ledger_id: int)

const COLOR_BG = Color(0.05, 0.03, 0.02, 0.7)
const COLOR_PANEL_BG = Color(0.12, 0.09, 0.07, 0.98)
const COLOR_BORDER = Color(0.45, 0.35, 0.22, 1.0)
const COLOR_TEXT = Color(0.85, 0.75, 0.55, 1.0)
const COLOR_TEXT_DIM = Color(0.63, 0.56, 0.44, 1.0)
const COLOR_ERROR = Color(0.85, 0.45, 0.35, 1.0)
const COLOR_SWATCH_RING = Color(0.95, 0.85, 0.55, 1.0)
## A swatch whose dye the player does not hold (LLM-710): still clickable, to
## try the colour on, but faded.
const LOCKED_SWATCH_ALPHA := 0.3
## A row's choice the player does not hold yet (LLM-727).
const COLOR_TO_BUY = Color(0.95, 0.72, 0.35, 1.0)
## The draw scale of a villager in the village (the render_scale the engine
## gives an outfit, sim.NewOutfitSprite); the camera zoom multiplies it.
const VILLAGE_RENDER_SCALE := 1.0
## Buy states with an offer still before a seller.
const OPEN_BUY_STATES := ["sending", "waiting", "countered"]
## Buy lines shown before the list scrolls, and the gap between lines.
const BUY_LINES_SHOWN := 2
const BUY_LINE_GAP := 6

## Which ramp colour a swatch shows per slot: the main tone of the ramp.
const SWATCH_TONE := {"skin": 0, "hair": 2, "c3": 1, "c4": 1}
## Swatch-row labels when an item has more than one colour.
const SLOT_LABELS := {"skin": "Skin", "hair": "Hair", "c3": "Trim", "c4": "Cloth"}
## The preview turns through the four facings while walking.
const PREVIEW_FACINGS := ["south", "west", "north", "east"]
const PREVIEW_TURN_SECONDS := 2.0
## A row's name upright: the longest one, at the touch text size, so that the
## arrows stand in a column.
const UPRIGHT_ROW_TITLE := 225.0

var world: Node = null

var _font: Font = null
var _panel: PanelContainer = null
## The character beside the choices, or above them on a phone or tablet held
## upright (LLM-1410), and in it the name, the figure and the village figure.
var _body: BoxContainer = null
var _figure: BoxContainer = null
var _footer_gap: Control = null
var _upright := false
var _title: Label = null
var _rows: VBoxContainer = null
var _name_edit: LineEdit = null
var _error: Label = null
var _save_button: Button = null
var _cancel_button: Button = null
var _preview_box: Control = null
var _doll: PaperDoll = null
var _village_box: Control = null
var _village_caption: Label = null
var _village_doll: PaperDoll = null
var _buy_panel: PanelContainer = null
var _buy_box: VBoxContainer = null
var _buy_scroll: ScrollContainer = null
var _buy_lines: VBoxContainer = null
var _buy_summary_label: Label = null
var _turn_timer: Timer = null
var _facing_index := 0
var _http: HTTPRequest = null
var _rng := RandomNumberGenerator.new()

var _wardrobe: Dictionary = {}
## The last wardrobe request succeeded. A reload keeps the old _wardrobe on
## screen, so emptiness alone cannot tell a fresh wardrobe from a stale one.
var _wardrobe_loaded := false
var _picks: Dictionary = {}
## Colours remembered per category and slot, so cycling styles keeps them.
var _remembered: Dictionary = {}
var _pc_exists := false
## Set while dressing a villager from the editor (open_for_npc); empty while
## dressing the player.
var _npc_id := ""
var _current_name := ""
var _current_layers: Array = []
var _cancellable := true
var _saving := false
## A request is on _http. Every completion handler clears it first; _post
## refuses a second request while it is set, so a callback can never consume
## another request's completion.
var _in_flight := false
## Bumped on every preview rebuild; a sheet callback from an older rebuild is
## dropped.
var _preview_gen := 0
var _preview_sheets: Dictionary = {}
## Buys started from the creator, by good: {state, seller, ledger_id, amount,
## message}. state is "sending" (a request is out), "waiting" (the offer is
## before the seller), "countered", "declined" (or failed) or "bought".
var _buys: Dictionary = {}
## Pay frames that matched no waiting offer while an offer was still being
## sent, by ledger id: {kind, data}. The seller's answer could outrun the
## pc/pay response; _on_buy_sent replays the one for its ledger id.
var _early_frames: Dictionary = {}

func _ready() -> void:
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    _rng.randomize()
    # The Pay box's look (LLM-728); the panel keeps its own stylebox.
    theme = PeriodTheme.build(_font, OrientationGuard.text_size(16))
    anchors_preset = Control.PRESET_FULL_RECT
    anchor_right = 1.0
    anchor_bottom = 1.0

    var bg := ColorRect.new()
    bg.color = COLOR_BG
    bg.anchors_preset = Control.PRESET_FULL_RECT
    bg.anchor_right = 1.0
    bg.anchor_bottom = 1.0
    add_child(bg)

    _panel = PanelContainer.new()
    var panel_style := StyleBoxFlat.new()
    panel_style.bg_color = COLOR_PANEL_BG
    panel_style.set_border_width_all(2)
    panel_style.border_color = COLOR_BORDER
    panel_style.set_corner_radius_all(4)
    panel_style.content_margin_left = 20.0
    panel_style.content_margin_right = 20.0
    panel_style.content_margin_top = 14.0
    panel_style.content_margin_bottom = 14.0
    _panel.add_theme_stylebox_override("panel", panel_style)
    add_child(_panel)

    var content := VBoxContainer.new()
    content.add_theme_constant_override("separation", 10)
    _panel.add_child(content)

    _title = _label("Your Character", 18, COLOR_TEXT)
    content.add_child(_title)

    _body = BoxContainer.new()
    _body.size_flags_vertical = Control.SIZE_EXPAND_FILL
    _body.add_theme_constant_override("separation", 18)
    content.add_child(_body)

    _figure = BoxContainer.new()
    _figure.vertical = true
    _figure.add_theme_constant_override("separation", 8)
    _body.add_child(_figure)
    # The name sits above the character it names.
    _name_edit = LineEdit.new()
    _name_edit.max_length = 100
    _name_edit.placeholder_text = "Name"
    _name_edit.add_theme_font_size_override("font_size", OrientationGuard.text_size(15))
    _name_edit.custom_minimum_size.y = PeriodTheme.TAP_H
    _name_edit.text_changed.connect(func(_t): _error.text = "")
    _figure.add_child(_name_edit)
    _preview_box = Control.new()
    _preview_box.clip_contents = true
    _preview_box.resized.connect(_place_doll)
    _figure.add_child(_preview_box)
    var village := VBoxContainer.new()
    village.add_theme_constant_override("separation", 8)
    village.alignment = BoxContainer.ALIGNMENT_CENTER
    _figure.add_child(village)
    _village_box = Control.new()
    _village_box.clip_contents = true
    _village_box.resized.connect(_place_doll)
    village.add_child(_village_box)
    _village_caption = _label("In the village", 12, COLOR_TEXT_DIM)
    _village_caption.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    village.add_child(_village_caption)

    var scroll := ScrollContainer.new()
    scroll.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
    scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    _body.add_child(scroll)
    _rows = VBoxContainer.new()
    _rows.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _rows.add_theme_constant_override("separation", 10)
    # Clear of the scroll bar.
    var beside_bar := MarginContainer.new()
    beside_bar.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    beside_bar.add_theme_constant_override("margin_right", 10)
    scroll.add_child(beside_bar)
    beside_bar.add_child(_rows)

    _buy_panel = PanelContainer.new()
    var buy_style := StyleBoxFlat.new()
    buy_style.bg_color = Color(0, 0, 0, 0)
    buy_style.border_width_top = 1
    buy_style.border_color = COLOR_BORDER
    buy_style.content_margin_top = 8.0
    _buy_panel.add_theme_stylebox_override("panel", buy_style)
    _buy_panel.visible = false
    content.add_child(_buy_panel)
    _buy_box = VBoxContainer.new()
    _buy_box.add_theme_constant_override("separation", 6)
    _buy_panel.add_child(_buy_box)
    _buy_box.add_child(_label("To wear this", 15, COLOR_TEXT))
    # Past BUY_LINES_SHOWN lines the list scrolls, so Save stays on screen at
    # the 720-high design size.
    _buy_scroll = ScrollContainer.new()
    _buy_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    _buy_box.add_child(_buy_scroll)
    _buy_lines = VBoxContainer.new()
    _buy_lines.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _buy_lines.add_theme_constant_override("separation", BUY_LINE_GAP)
    _buy_scroll.add_child(_buy_lines)
    _buy_summary_label = _label("", 14, COLOR_TEXT_DIM)
    _buy_box.add_child(_buy_summary_label)

    # Randomize sits in the footer to keep the left column short enough for
    # the 720-high design size (LLM-728).
    var footer := HBoxContainer.new()
    footer.add_theme_constant_override("separation", 10)
    content.add_child(footer)
    var randomize_button := _button("Randomize")
    randomize_button.pressed.connect(_on_randomize)
    footer.add_child(randomize_button)
    _error = _label("", 13, COLOR_ERROR)
    _error.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _error.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    footer.add_child(_error)
    _footer_gap = Control.new()
    _footer_gap.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    footer.add_child(_footer_gap)
    _cancel_button = _button("Cancel")
    _cancel_button.pressed.connect(_close)
    footer.add_child(_cancel_button)
    _save_button = _button("Save")
    PeriodTheme.make_primary(_save_button)
    _save_button.pressed.connect(_on_save)
    footer.add_child(_save_button)

    _turn_timer = Timer.new()
    _turn_timer.wait_time = PREVIEW_TURN_SECONDS
    _turn_timer.timeout.connect(_turn_preview)
    add_child(_turn_timer)

    _http = HTTPRequest.new()
    _http.accept_gzip = false
    add_child(_http)

    if world != null and world.has_signal("pay_resolved"):
        world.pay_resolved.connect(_on_pay_resolved)
        world.pay_countered.connect(_on_pay_countered)

    get_viewport().size_changed.connect(_size_preview)
    get_viewport().size_changed.connect(_fit)
    _fit()
    _size_preview()
    _refresh_save()

## Open the creator. pc_exists: the player already has a PC (otherwise Save
## creates it and there is no Cancel). current_sprite: the PC's sprite payload
## from /pc/me; a layered one is read back into the rows.
func open(pc_exists: bool, character_name: String, current_sprite: Dictionary) -> void:
    _npc_id = ""
    _pc_exists = pc_exists
    _current_name = character_name
    _cancellable = pc_exists
    _current_layers = current_sprite.get("layers", []) if PaperDoll.is_rig_sprite(current_sprite) else []
    _title.text = "Dress your character" if pc_exists else "Make your character"
    _cancel_button.visible = _cancellable
    _name_edit.text = character_name if character_name != "" else str(Auth.username)
    _name_edit.visible = true
    _show()

## Open the creator on a villager from the editor's Dress… button. No name
## field (the editor renames villagers); Save posts /admin/npc/outfit.
func open_for_npc(npc_id: String, display_name: String, current_sprite: Dictionary) -> void:
    _npc_id = npc_id
    _cancellable = true
    _current_layers = current_sprite.get("layers", []) if PaperDoll.is_rig_sprite(current_sprite) else []
    _title.text = "Dress " + display_name
    _cancel_button.visible = true
    _name_edit.visible = false
    _show()

## A player's open always reloads the wardrobe: what the player holds changes
## as they trade (LLM-710). Dressing a villager needs no holdings.
func _show() -> void:
    _error.text = ""
    visible = true
    # The camera zoom sets the village-size doll; it may have changed since.
    _size_preview()
    # An offer still before a seller keeps its line; a finished one does not.
    for good in _buys.keys():
        if not OPEN_BUY_STATES.has(str(_buys[good].get("state", ""))):
            _buys.erase(good)
    if _wardrobe.is_empty() or _npc_id == "":
        if not _in_flight:
            _load_wardrobe()
    else:
        _wardrobe["held"] = _wardrobe.get("goods", {}).keys()
        _start_from_current()

func _close() -> void:
    # No closing mid-save: the save would land with the creator shut, and a
    # reopen could start a second one on the same request.
    if not _cancellable or _saving:
        return
    visible = false
    _turn_timer.stop()
    closed.emit()

func _input(event: InputEvent) -> void:
    if visible and event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
        _close()
        get_viewport().set_input_as_handled()

func _load_wardrobe() -> void:
    _wardrobe_loaded = false
    _refresh_save()
    _error.text = "Opening the wardrobe…"
    if not _post("/api/village/pc/wardrobe", "", _on_wardrobe_loaded):
        _error.text = "The wardrobe could not be opened. Close and try again."

## Start one request on _http with callback as its one-shot completion.
## Returns false, leaving nothing connected, when a request is already on
## _http or the request cannot start (no completion would ever arrive).
func _post(path: String, body: String, callback: Callable, method := HTTPClient.METHOD_POST) -> bool:
    if _in_flight:
        return false
    _http.request_completed.connect(callback, CONNECT_ONE_SHOT)
    var err := _http.request(Auth.api_base + path, Auth.auth_headers(), method, body)
    if err != OK:
        _http.request_completed.disconnect(callback)
        return false
    _in_flight = true
    return true

func _on_wardrobe_loaded(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        return
    var data = JSON.parse_string(body.get_string_from_utf8())
    if result != HTTPRequest.RESULT_SUCCESS or code != 200 or not (data is Dictionary):
        _error.text = "The wardrobe could not be opened. Close and try again."
        return
    _wardrobe = data
    _wardrobe_loaded = true
    # A villager holds no wardrobe goods; the editor may dress one in anything.
    if _npc_id != "":
        _wardrobe["held"] = _wardrobe.get("goods", {}).keys()
    _error.text = ""
    _start_from_current()

## A player starts from the outfit they chose (the wardrobe's "outfit"), less
## what they no longer hold; a villager from what it wears.
func _start_from_current() -> void:
    var layers: Array = _current_layers
    var chosen = _wardrobe.get("outfit", null)
    if _npc_id == "" and chosen is Array and not chosen.is_empty():
        layers = chosen
    _picks = Outfit.decompose(_wardrobe, layers) if not layers.is_empty() else {}
    _picks = Outfit.without_locked(_wardrobe, _picks)
    if not _picks.get("items", {}).has("body"):
        _picks = Outfit.default_picks(_wardrobe)
    _remembered = {}
    _rebuild_rows()
    _rebuild_preview()

func _on_randomize() -> void:
    _picks = Outfit.random_picks(_wardrobe, _rng)
    _rebuild_rows()
    _rebuild_preview()

# --- rows -------------------------------------------------------------------

## Rebuild the rows, the buy section and Save's state: every change to the
## picks or to a buy goes through here.
func _rebuild_rows() -> void:
    for child in _rows.get_children():
        child.queue_free()
    for category in _wardrobe.get("categories", []):
        _rows.add_child(_category_row(category))
    _rebuild_buy_section()
    _refresh_save()

## Lay the window out for the way the screen is held. Upright it is nearly as
## wide as the screen, with the character over the choices and an error on a line
## of its own over the buttons.
func _fit() -> void:
    _upright = OrientationGuard.is_upright()
    var side := 0.02 if _upright else 0.08
    _panel.anchor_left = side
    _panel.anchor_right = 1.0 - side
    _panel.anchor_top = 0.05
    _panel.anchor_bottom = 0.95
    _name_edit.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _name_edit.size_flags_vertical = Control.SIZE_SHRINK_CENTER if _upright else Control.SIZE_FILL
    _footer_gap.visible = _upright
    if _body.vertical == _upright:
        return
    _body.vertical = _upright
    _figure.vertical = not _upright
    var footer: Control = _footer_gap.get_parent()
    var content: Control = footer.get_parent()
    _error.get_parent().remove_child(_error)
    if _upright:
        content.add_child(_error)
        content.move_child(_error, footer.get_index())
    else:
        footer.add_child(_error)
        footer.move_child(_error, _footer_gap.get_index())
    if not _wardrobe.is_empty():
        _rebuild_rows()

func _category_row(category: Dictionary) -> Control:
    var id := str(category.get("id", ""))
    var row := VBoxContainer.new()
    row.add_theme_constant_override("separation", 4)
    var head := HBoxContainer.new()
    head.add_theme_constant_override("separation", 8)
    row.add_child(head)
    var title := _label(str(category.get("label", id)), 15, COLOR_TEXT)
    title.custom_minimum_size.x = UPRIGHT_ROW_TITLE if _upright else 150.0
    head.add_child(title)
    var prev := _button("<")
    var next := _button(">")
    prev.custom_minimum_size.x = PeriodTheme.TAP_H
    next.custom_minimum_size.x = PeriodTheme.TAP_H
    var current := _label(_choice_label(id), 15, COLOR_TEXT_DIM)
    current.custom_minimum_size.x = 140
    if _upright:
        current.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    # The arrows let a drag through to the list.
    prev.mouse_filter = Control.MOUSE_FILTER_PASS
    next.mouse_filter = Control.MOUSE_FILTER_PASS
    current.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    prev.pressed.connect(func(): _cycle(id, -1))
    next.pressed.connect(func(): _cycle(id, 1))
    head.add_child(prev)
    head.add_child(current)
    head.add_child(next)

    var pick: Dictionary = _picks.get("items", {}).get(id, {})
    var item: Dictionary = Outfit.items_by_id(_wardrobe).get(str(pick.get("item", "")), {})
    var good := str(item.get("good", ""))
    if _npc_id == "" and good != "" and not Outfit.holds(_wardrobe, good):
        current.add_theme_color_override("font_color", COLOR_TO_BUY)
        current.tooltip_text = "Not yours yet. Buy it below."
        current.mouse_filter = Control.MOUSE_FILTER_STOP
    var slots: Array = item.get("slots", [])
    for slot in slots:
        if slots.size() > 1:
            row.add_child(_label(str(SLOT_LABELS.get(slot, slot)), 12, COLOR_TEXT_DIM))
        row.add_child(_swatch_row(id, str(slot), int(pick.get("ramps", {}).get(slot, 0))))
    return row

# --- buy section --------------------------------------------------------------

func _rebuild_buy_section() -> void:
    for child in _buy_lines.get_children():
        child.queue_free()
    var goods := _buy_goods()
    _buy_panel.visible = not goods.is_empty()
    if goods.is_empty():
        return
    for good in goods:
        _buy_lines.add_child(_store_line(good))
    var shown := mini(goods.size(), BUY_LINES_SHOWN)
    _buy_scroll.custom_minimum_size.y = shown * PeriodTheme.TAP_H + (shown - 1) * BUY_LINE_GAP
    _buy_summary_label.text = _buy_summary()
    _buy_summary_label.visible = _buy_summary_label.text != ""

## The goods the buy section lists, in row order: each piece and dye tried on
## that the player does not hold (or has just bought), then any good with an
## offer still before a seller that is no longer tried on.
func _buy_goods() -> Array:
    var goods: Array = []
    if _npc_id != "":
        return goods
    var by_id := Outfit.items_by_id(_wardrobe)
    var items: Dictionary = _picks.get("items", {})
    for category in _wardrobe.get("categories", []):
        var pick: Dictionary = items.get(str(category.get("id", "")), {})
        if pick.is_empty():
            continue
        for good in _store_goods(by_id.get(str(pick.get("item", "")), {}), pick):
            if not goods.has(good):
                goods.append(good)
    for good in _buys:
        if OPEN_BUY_STATES.has(str(_buys[good].get("state", ""))) and not goods.has(good):
            goods.append(good)
    return goods

## The cost of what is still to buy and the player's purse; "" when neither
## is known.
func _buy_summary() -> String:
    var total := 0
    for good in Outfit.missing_goods(_wardrobe, _picks):
        total += Outfit.good_price(_wardrobe, good)
    var parts: Array = []
    if total > 0:
        parts.append("About %d coins in all." % total)
    if _wardrobe.has("coins"):
        parts.append("You have %d coins." % int(_wardrobe["coins"]))
    return " ".join(parts)

## Save is usable only once the wardrobe has loaded and the player holds
## everything tried on. It says how many goods are left to buy only when buying
## here can finish the outfit (LLM-728); otherwise it stays "Save" and the buy
## lines say where each piece is sold.
func _refresh_save() -> void:
    var missing: Array = []
    if _npc_id == "" and _wardrobe_loaded:
        missing = Outfit.missing_goods(_wardrobe, _picks)
    var buyable := not missing.is_empty()
    for good in missing:
        if not _buyable_here(good):
            buyable = false
    _save_button.text = "Buy %d more first" % missing.size() if buyable else "Save"
    _save_button.disabled = _saving or not _wardrobe_loaded or not missing.is_empty()

## A seller with the player holds the good, or an offer for it is still open.
func _buyable_here(good: String) -> bool:
    return _seller_for(good) != "" or OPEN_BUY_STATES.has(str(_buys.get(good, {}).get("state", "")))

## The goods one row is trying on that the player does not hold, plus any just
## bought (their line says to press Save).
func _store_goods(item: Dictionary, pick: Dictionary) -> Array:
    var goods: Array = []
    var wanted: Array = [str(item.get("good", ""))]
    var ramps: Dictionary = pick.get("ramps", {})
    for slot in ramps:
        wanted.append(Outfit.dye_for(_wardrobe, str(slot), int(ramps[slot])))
    for good in wanted:
        if good == "" or goods.has(good):
            continue
        if not Outfit.holds(_wardrobe, good) or str(_buys.get(good, {}).get("state", "")) == "bought":
            goods.append(good)
    return goods

## One line in the buy section per good: where it is sold or who here has it,
## or how a buy is going, with the Buy / Accept / No buttons that apply.
func _store_line(good: String) -> Control:
    var line := HBoxContainer.new()
    line.add_theme_constant_override("separation", 8)
    var text := _label(_store_text(good), 15, COLOR_TEXT)
    text.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    text.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    line.add_child(text)
    match str(_buys.get(good, {}).get("state", "")):
        "countered":
            # A counter that asks for goods is answered in the Pay box, which
            # opens on it when this window closes (LLM-1499).
            if not _buys[good].get("asks_goods", false):
                line.add_child(_line_button("Accept", _on_accept_counter.bind(good)))
            line.add_child(_line_button("No", _on_refuse_counter.bind(good), false))
        "sending", "waiting", "bought":
            pass
        _:
            if _npc_id == "" and _seller_for(good) != "":
                line.add_child(_line_button("Buy", _on_buy.bind(good)))
    return line

func _store_text(good: String) -> String:
    var label := Outfit.good_label(_wardrobe, good)
    var price := Outfit.good_price(_wardrobe, good)
    var about := ", about %d coins" % price if price > 0 else ""
    var buy: Dictionary = _buys.get(good, {})
    var seller := str(buy.get("seller", ""))
    match str(buy.get("state", "")):
        "sending":
            return "%s: asking %s…" % [label, seller]
        "waiting":
            return "%s: waiting for %s…" % [label, seller]
        "countered":
            var asks := "%s: %s asks %s." % [label, seller, str(buy.get("payment", "%d coins" % int(buy.get("amount", 0))))]
            if buy.get("asks_goods", false):
                asks += " Close this window to answer in the Pay box."
            var note := str(buy.get("message", ""))
            return asks + (" \"%s\"" % note if note != "" else "")
        "declined":
            return "%s: %s" % [label, str(buy.get("message", ""))]
        "bought":
            return "%s: bought. Press Save to wear it." % label
    var holder := _seller_for(good)
    if holder != "":
        return "%s: %s has it%s." % [label, holder, about]
    var sellers: Array = _wardrobe.get("sellers", {}).get(good, [])
    if not sellers.is_empty():
        return "%s: %s has none just now." % [label, str(sellers[0].get("name", ""))]
    return "Sold at the Store: %s%s." % [label, about]

## Someone in the player's huddle who holds the good, by name; "" if nobody.
func _seller_for(good: String) -> String:
    for seller in _wardrobe.get("sellers", {}).get(good, []):
        if int(seller.get("held", 0)) > 0:
            return str(seller.get("name", ""))
    return ""

## The body row cycles the figure; every other row cycles its items plus none.
func _choice_label(category: String) -> String:
    if category == "body":
        return "Curved" if _picks.get("figure", "") == Outfit.CURVED else "Straight"
    var pick: Dictionary = _picks.get("items", {}).get(category, {})
    var item: Dictionary = Outfit.items_by_id(_wardrobe).get(str(pick.get("item", "")), {})
    return str(item.get("label", "None")) if not item.is_empty() else "None"

func _cycle(category: String, step: int) -> void:
    if category == "body":
        _picks["figure"] = Outfit.STRAIGHT if _picks.get("figure", "") == Outfit.CURVED else Outfit.CURVED
    else:
        var options := Outfit.items_in(_wardrobe, category)
        var ids: Array = [""]
        for item in options:
            ids.append(str(item.get("id", "")))
        var items: Dictionary = _picks.get("items", {})
        var at := ids.find(str(items.get(category, {}).get("item", "")))
        var next_id: String = ids[posmod(at + step, ids.size())]
        if items.has(category):
            _remembered[category] = items[category].get("ramps", {})
            items.erase(category)
        if next_id != "":
            items[category] = {"item": next_id, "ramps": _colours_for_switch(category, next_id)}
    _rebuild_rows()
    _rebuild_preview()

## Colours for an item switched to: what the category last wore, slot by slot,
## else the first offered colour. A first beard takes the hair's colour.
func _colours_for_switch(category: String, item_id: String) -> Dictionary:
    var item: Dictionary = Outfit.items_by_id(_wardrobe).get(item_id, {})
    var ramps := Outfit.first_colours(_wardrobe, item)
    var before: Dictionary = _remembered.get(category, {})
    if category == "beard" and before.is_empty():
        before = _picks.get("items", {}).get("hair", {}).get("ramps", {})
    for slot in ramps:
        if before.has(slot):
            ramps[slot] = int(before[slot])
    return ramps

func _swatch_row(category: String, slot: String, selected: int) -> Control:
    var flow := HFlowContainer.new()
    flow.add_theme_constant_override("h_separation", 4)
    flow.add_theme_constant_override("v_separation", 4)
    var family: Array = DyePalettes.RAMPS.get(DyePalettes.FAMILY.get(slot, ""), [])
    var size := float(OrientationGuard.text_size(18))
    # The colours the player may wear first, then the dyed ones to try on.
    var open := Outfit.open_colours(_wardrobe, slot)
    var order: Array[int] = open.duplicate()
    for index in Outfit.colours_for(_wardrobe, slot):
        if not open.has(index):
            order.append(index)
    for index in order:
        if index < 0 or index >= family.size():
            continue
        var ramp: Array = family[index]
        var tone: int = mini(int(SWATCH_TONE.get(slot, 1)), ramp.size() - 1)
        var swatch := Panel.new()
        if not open.has(index):
            var dye := Outfit.dye_for(_wardrobe, slot, index)
            swatch.modulate.a = LOCKED_SWATCH_ALPHA
            swatch.tooltip_text = Outfit.good_label(_wardrobe, dye) + " — sold at the Store"
        swatch.custom_minimum_size = Vector2(size, size)
        var style := StyleBoxFlat.new()
        style.bg_color = Color.html(str(ramp[tone]))
        style.set_corner_radius_all(2)
        if index == selected:
            style.set_border_width_all(2)
            style.border_color = COLOR_SWATCH_RING
        swatch.add_theme_stylebox_override("panel", style)
        PeriodTheme.on_tap(swatch, _set_colour.bind(category, slot, index))
        flow.add_child(swatch)
    return flow

func _set_colour(category: String, slot: String, index: int) -> void:
    var pick: Dictionary = _picks.get("items", {}).get(category, {})
    if pick.is_empty():
        return
    pick["ramps"][slot] = index
    _rebuild_rows()
    _rebuild_preview()

# --- buying -----------------------------------------------------------------

## Buy one of a good from whoever here holds it: first look for that seller's
## live quote (it settles at once), else offer the list price.
func _on_buy(good: String) -> void:
    var seller := _seller_for(good)
    if seller == "" or _npc_id != "":
        return
    if not _post("/api/village/pc/quotes", "", _on_buy_quotes.bind(good), HTTPClient.METHOD_GET):
        _error.text = "One moment, the village has not answered yet."
        return
    _buys[good] = {"state": "sending", "seller": seller}
    _rebuild_rows()

func _on_buy_quotes(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray, good: String) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        _buy_failed(good, "")
        return
    var seller := str(_buys.get(good, {}).get("seller", ""))
    var terms := {"seller": seller, "item": good, "qty": 1,
        "amount": maxi(1, Outfit.good_price(_wardrobe, good)), "consume_now": false}
    # A failed quote read is no reason to stop: the list-price offer still works.
    var data = JSON.parse_string(body.get_string_from_utf8()) if code == 200 else null
    if result == HTTPRequest.RESULT_SUCCESS and code == 200 and data is Dictionary:
        var quote := _quote_for(data.get("quotes", []), seller, good)
        if not quote.is_empty():
            terms["amount"] = int(quote.get("amount", 0))
            terms["consume_now"] = bool(quote.get("consume_now", false))
            terms["quote_id"] = int(quote.get("quote_id", 0))
    _send_buy(good, terms)

## The seller's live quote for exactly one of the good, taken home; {} if none.
## A take must echo the quote's terms verbatim (pc/quotes).
static func _quote_for(quotes: Array, seller: String, good: String) -> Dictionary:
    for q in quotes:
        if not (q is Dictionary):
            continue
        if str(q.get("seller", "")) != seller or q.get("lines", []).size() != 1:
            continue
        # A made-to-order lot is paid now and delivered later; the outfit
        # buy wants the garment in hand, so leave it to the list-price offer.
        if bool(q.get("make_to_order", false)):
            continue
        if str(q.get("item", "")) == good and int(q.get("qty", 0)) == 1 and not bool(q.get("consume_now", false)):
            return q
    return {}

func _send_buy(good: String, terms: Dictionary) -> void:
    if not _post("/api/village/pc/pay", JSON.stringify(terms), _on_buy_sent.bind(good, terms)):
        _buy_failed(good, "")
        return
    _buys[good] = {"state": "sending", "seller": str(terms.get("seller", ""))}
    _rebuild_rows()

func _on_buy_sent(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray, good: String, terms: Dictionary) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        _buy_failed(good, "")
        return
    var data = JSON.parse_string(body.get_string_from_utf8())
    if result != HTTPRequest.RESULT_SUCCESS or code < 200 or code >= 300 or not (data is Dictionary):
        # The engine's refusal names the cause (too few coins, the seller left).
        _buy_failed(good, str(data.get("error", "")) if data is Dictionary else "")
        return
    if terms.has("in_response_to"):
        counter_answered.emit(int(terms["in_response_to"]))
    var seller := str(terms.get("seller", ""))
    var amount := int(terms.get("amount", 0))
    var early: Dictionary = _early_frames.get(int(data.get("ledger_id", 0)), {})
    _early_frames = {}
    if str(data.get("state", "")) == "accepted":
        _bought(good, seller, amount)
        return
    _buys[good] = {"state": "waiting", "seller": seller, "ledger_id": int(data.get("ledger_id", 0)), "amount": amount}
    match str(early.get("kind", "")):
        "resolved":
            _on_pay_resolved(early["data"])
        "countered":
            _on_pay_countered(early["data"])
        _:
            _rebuild_rows()

func _on_accept_counter(good: String) -> void:
    var buy: Dictionary = _buys.get(good, {})
    if str(buy.get("state", "")) != "countered" or buy.get("asks_goods", false):
        return
    var terms := {"seller": str(buy.get("seller", "")), "item": good, "qty": 1,
        "amount": int(buy.get("amount", 0)), "consume_now": false,
        "in_response_to": int(buy.get("ledger_id", 0))}
    if _in_flight:
        _error.text = "One moment, the village has not answered yet."
        return
    _send_buy(good, terms)

## The countered offer is already closed; saying no needs no request.
func _on_refuse_counter(good: String) -> void:
    counter_answered.emit(int(_buys.get(good, {}).get("ledger_id", 0)))
    _buys.erase(good)
    _rebuild_rows()

## The world's pay_resolved, for an offer this creator is waiting on.
func _on_pay_resolved(data: Dictionary) -> void:
    var good := _good_for_ledger(int(data.get("ledger_id", 0)))
    if good == "":
        _hold_early_frame("resolved", data)
        return
    var seller := str(_buys[good].get("seller", ""))
    var state := str(data.get("terminal_state", ""))
    if state == "accepted":
        _bought(good, seller, int(_buys[good].get("amount", 0)))
        return
    var reason := str(data.get("message", ""))
    var text := ""
    match state:
        "declined":
            text = "%s said no%s" % [seller, ": \"%s\"" % reason if reason != "" else "."]
        "expired":
            text = "%s did not answer." % seller
        "failed_insufficient_funds":
            text = "You did not have the coins."
        "failed_insufficient_stock":
            text = "%s had none left." % seller
        _:
            text = "The sale fell through."
    _buys[good] = {"state": "declined", "seller": seller, "message": text}
    if visible:
        _rebuild_rows()

## The world's pay_countered: the seller names another price.
func _on_pay_countered(data: Dictionary) -> void:
    var good := _good_for_ledger(int(data.get("ledger_id", 0)))
    if good == "":
        _hold_early_frame("countered", data)
        return
    _buys[good] = {"state": "countered", "seller": str(_buys[good].get("seller", "")),
        "ledger_id": int(data.get("ledger_id", 0)), "amount": int(data.get("counter_amount", 0)),
        "message": str(data.get("message", ""))}
    if not data.get("counter_pay_items", []).is_empty():
        _buys[good]["asks_goods"] = true
        _buys[good]["payment"] = str(data.get("counter_payment", "some goods"))
    if visible:
        _rebuild_rows()

## Keep a frame no waiting offer claims, but only while an offer of ours is
## being sent — it may be the answer to that offer.
func _hold_early_frame(kind: String, data: Dictionary) -> void:
    var ledger_id := int(data.get("ledger_id", 0))
    if ledger_id == 0:
        return
    for good in _buys:
        if str(_buys[good].get("state", "")) == "sending":
            _early_frames[ledger_id] = {"kind": kind, "data": data}
            return

func _good_for_ledger(ledger_id: int) -> String:
    if ledger_id == 0:
        return ""
    for good in _buys:
        var buy: Dictionary = _buys[good]
        if str(buy.get("state", "")) == "waiting" and int(buy.get("ledger_id", 0)) == ledger_id:
            return good
    return ""

## The good is the player's now: unlock it here and take the price from the
## purse shown, without reloading the wardrobe. Save still checks holdings, so
## a stale unlock cannot dress anyone.
func _bought(good: String, seller: String, amount: int) -> void:
    var held: Array = _wardrobe.get("held", [])
    if not held.has(good):
        held.append(good)
    _wardrobe["held"] = held
    if _wardrobe.has("coins"):
        _wardrobe["coins"] = maxi(0, int(_wardrobe["coins"]) - amount)
    _buys[good] = {"state": "bought", "seller": seller}
    if visible:
        _rebuild_rows()

func _buy_failed(good: String, message: String) -> void:
    _early_frames = {}
    _buys[good] = {"state": "declined", "seller": str(_buys.get(good, {}).get("seller", "")),
        "message": message if message != "" else "The village did not answer. Try again."}
    _rebuild_rows()

# --- preview ----------------------------------------------------------------

## Integer preview scale (pixel art): 2 on a tall window, 1 on a short one.
## The rig's 128 px cell is drawn at 1 in the village, so 2 is twice village
## size with the camera at 1.
func _preview_scale() -> int:
    return 2 if get_viewport_rect().size.y >= 640 else 1

func _size_preview() -> void:
    var cell := SalemRig.CELL_SIZE * _preview_scale()
    _preview_box.custom_minimum_size = Vector2(cell * 0.75, cell * 0.75)
    if _doll != null:
        _doll.scale = Vector2.ONE * _preview_scale()
    var village := _village_scale()
    _village_box.visible = village > 0.0
    _village_caption.visible = village > 0.0
    var village_cell := SalemRig.CELL_SIZE * village
    _village_box.custom_minimum_size = Vector2(cell * 0.75, village_cell * 0.75)
    if _village_doll != null:
        _village_doll.scale = Vector2.ONE * _village_doll_scale()
    _place_doll()

## The village-size doll's scale: a farmer's draw scale times the camera zoom,
## so it matches the people drawn behind the creator (2x with no camera). 0
## when that is no smaller than the big doll, which then shows village size.
func _village_scale() -> float:
    var zoom := 1.0
    var camera := get_viewport().get_camera_2d()
    if camera != null:
        zoom = camera.zoom.x
    var s := VILLAGE_RENDER_SCALE * zoom
    return s if s < float(_preview_scale()) else 0.0

## The scale the village doll is drawn at: _village_scale, or 1 while it is
## hidden (a node cannot take a zero scale).
func _village_doll_scale() -> float:
    var s := _village_scale()
    return s if s > 0.0 else 1.0

func _place_doll() -> void:
    _place_in(_doll, _preview_box, float(_preview_scale()))
    _place_in(_village_doll, _village_box, _village_scale())

## Centre the figure in the box, which crops the empty rows around it: the
## figure spans the cell from HEAD_ROOM (a hat's top) down to the feet on
## GROUND, a little above the cell's middle.
func _place_in(doll: PaperDoll, box: Control, s: float) -> void:
    if doll == null:
        return
    var cell := SalemRig.CELL_SIZE * s
    var figure_middle := (SalemRig.HEAD_ROOM + SalemRig.GROUND.y) / 2.0
    var lift := (SalemRig.CELL_SIZE / 2.0 - figure_middle) * s
    doll.position = Vector2((box.size.x - cell) / 2.0, (box.size.y - cell) / 2.0 + lift)

func _rebuild_preview() -> void:
    _preview_gen += 1
    var gen := _preview_gen
    var sprite := Outfit.preview_sprite(Outfit.compose(_wardrobe, _picks))
    var paths := PaperDoll.sheet_paths(sprite)
    var remaining := {"count": paths.size()}
    var settle := func():
        remaining.count -= 1
        if remaining.count == 0 and gen == _preview_gen:
            _show_doll(sprite)
    for path in paths:
        if world == null:
            settle.call()
            continue
        world.get_or_load_npc_sheet(path, func(tex: Texture2D):
            _preview_sheets[path] = tex
            settle.call()
        , settle)

func _show_doll(sprite: Dictionary) -> void:
    for old in [_doll, _village_doll]:
        if old != null:
            old.queue_free()
    _doll = _make_doll(sprite, _preview_box, float(_preview_scale()))
    _village_doll = _make_doll(sprite, _village_box, _village_doll_scale())
    if _doll == null:
        return
    _place_doll()
    _play_preview()
    _turn_timer.start()

func _make_doll(sprite: Dictionary, box: Control, s: float) -> PaperDoll:
    var doll := PaperDoll.new()
    doll.setup(sprite, _preview_sheets)
    if doll.sprite_frames == null:
        doll.free()
        return null
    doll.centered = false
    doll.scale = Vector2.ONE * s
    box.add_child(doll)
    return doll

func _turn_preview() -> void:
    _facing_index = (_facing_index + 1) % PREVIEW_FACINGS.size()
    _play_preview()

func _play_preview() -> void:
    var anim := str(PREVIEW_FACINGS[_facing_index]) + "_walk"
    for doll in [_doll, _village_doll]:
        if doll != null and doll.sprite_frames.has_animation(anim):
            doll.play(anim)

# --- save -------------------------------------------------------------------

func _on_save() -> void:
    if _saving or not _wardrobe_loaded:
        return
    if _npc_id != "":
        _save_npc()
        return
    var character_name := _name_edit.text.strip_edges()
    if character_name == "":
        _error.text = "Enter a name."
        return
    var missing := Outfit.missing_goods(_wardrobe, _picks)
    if not missing.is_empty():
        var labels: Array = []
        for good in missing:
            labels.append(Outfit.good_label(_wardrobe, good))
        _error.text = "You do not have: %s. Buy them first." % ", ".join(labels)
        return
    _saving = true
    _save_button.disabled = true
    _error.text = ""
    if not _pc_exists or character_name != _current_name:
        if not _post("/api/village/pc/create", JSON.stringify({"character_name": character_name}),
                _on_create_done.bind(character_name)):
            _fail("The village did not answer. Try again.")
    else:
        _send_outfit(character_name)

func _on_create_done(result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray, character_name: String) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        _fail("")
        return
    if code == 409:
        _fail("That name is already taken. Try another.")
        return
    if result != HTTPRequest.RESULT_SUCCESS or code < 200 or code >= 300:
        _fail("That name cannot be used. Try another." if code == 400 else "The village did not answer. Try again.")
        return
    _pc_exists = true
    _current_name = character_name
    _send_outfit(character_name)

func _send_outfit(character_name: String) -> void:
    var layers := Outfit.compose(_wardrobe, _picks)
    if not _post("/api/village/pc/outfit", JSON.stringify({"layers": layers}), _on_outfit_done.bind(character_name, layers)):
        _fail("The village did not answer. Try again.")

func _on_outfit_done(result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray, character_name: String, layers: Array) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        _fail("")
        return
    if code == 409:
        # Something was sold or worn out since the wardrobe loaded.
        _fail("You no longer have some of these clothes. Close and open the wardrobe again.")
        return
    if result != HTTPRequest.RESULT_SUCCESS or code < 200 or code >= 300:
        _fail("Your clothes could not be saved. Try again.")
        return
    _saving = false
    _refresh_save()
    _current_layers = layers
    _cancellable = true
    visible = false
    _turn_timer.stop()
    saved.emit(character_name)
    closed.emit()

## Villager mode: one admin request. The new outfit reaches every client as
## npc_sprite_changed; the creator just closes.
func _save_npc() -> void:
    _saving = true
    _save_button.disabled = true
    _error.text = ""
    var layers := Outfit.compose(_wardrobe, _picks)
    if not _post("/api/village/admin/npc/outfit", JSON.stringify({"npc_id": _npc_id, "layers": layers}), _on_npc_outfit_done.bind(layers)):
        _fail("The village did not answer. Try again.")

func _on_npc_outfit_done(result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray, layers: Array) -> void:
    _in_flight = false
    if not Auth.check_response(code):
        _fail("")
        return
    if code == 403:
        _fail("Only an admin can dress villagers.")
        return
    if code == 422:
        _fail("This one cannot be dressed.")
        return
    if result != HTTPRequest.RESULT_SUCCESS or code < 200 or code >= 300:
        _fail("The clothes could not be saved. Try again.")
        return
    _saving = false
    _refresh_save()
    _current_layers = layers
    visible = false
    _turn_timer.stop()
    closed.emit()

func _fail(message: String) -> void:
    _saving = false
    _refresh_save()
    _error.text = message

# --- widgets ----------------------------------------------------------------

func _label(text: String, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_font_override("font", _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    label.add_theme_color_override("font_color", color)
    return label

## Every creator button is the Pay box's (PeriodTheme): tap height, text size,
## and the panel theme's framed brown box.
func _button(text: String) -> Button:
    return PeriodTheme.button(text, OrientationGuard.text_size(PeriodTheme.BUTTON_TEXT))

## A button on a buy line; Buy and Accept are filled so they read as the thing
## to press.
func _line_button(text: String, on_pressed: Callable, primary := true) -> Button:
    var button := _button(text)
    button.custom_minimum_size.x = 80
    if primary:
        PeriodTheme.make_primary(button)
    button.pressed.connect(on_pressed)
    return button
