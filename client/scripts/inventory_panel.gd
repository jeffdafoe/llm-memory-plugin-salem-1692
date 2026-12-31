extends Control
## Inventory popover — small panel anchored under the top-bar's pack icon.
##
## Lifecycle: lives on its own CanvasLayer (mounted in main.gd) above the
## talk panel so a player can open it mid-conversation. The top bar emits
## a signal with the icon's global rect; main.gd forwards to show_at().
## The × button / click-outside / Esc / icon re-click closes.
##
## Data shape: items is the raw pcInventoryEntry array from /pc/me — a
## list of dicts with display_label / quantity / category / capabilities /
## actions. Each action slug (LLM-800: wear, remove; LLM-888: eat, drink) is a button on its row;
## a press emits item_action_requested and main.gd posts /pc/item/use.
##
## The goods are a grid of painted icons (LLM-1645), sorted by category then
## label. A tap on an icon opens its card in the middle of the screen (LLM-1651):
## the icon large, the name, the description, and along the foot the actions
## between an arrow to the good before and one to the good after. A press beside the
## card, or Esc, goes back to the pack. The icons come from
## tools/landscape-art/pack_icons.py.
##
## A room the player pays for is a key in the grid. It is no item: the panel makes
## it from the lodging (set_lodging), so no list of goods ever holds it.

signal closed
## A row's action button was pressed (LLM-800).
signal item_action_requested(item_kind: String, action: String)

const COLOR_BG = Color(0.05, 0.03, 0.02, 0.7)
const COLOR_PANEL_BG = Color(0.12, 0.09, 0.07, 0.98)
const COLOR_BORDER = Color(0.45, 0.35, 0.22, 1.0)
const COLOR_TEXT = Color(0.85, 0.75, 0.55, 1.0)
const COLOR_TEXT_DIM = Color(0.63, 0.56, 0.44, 1.0)
const COLOR_QTY = Color(0.92, 0.78, 0.42, 1.0)  # gold, matches coin chip

## The card: nearly black, with a bone-coloured line cut by hand a little inside its edge.
const COLOR_DIM := Color(0, 0, 0, 0.5)
const COLOR_CARD_BG := Color(0.115, 0.095, 0.078)
const COLOR_CARD_EDGE := Color(0.165, 0.12, 0.085)
const COLOR_BONE := Color(0.70, 0.63, 0.49)
const COLOR_CARD_TITLE := Color(0.93, 0.86, 0.70)
const COLOR_CARD_TEXT := Color(0.76, 0.69, 0.56)
## Design px: [card's width, icon, height of the foot].
const CARD_SIZE := [420.0, 208.0, 64.0]
## A phone held sideways has little height, and larger words.
const TOUCH_CARD_SIZE := [580.0, 208.0, 66.0]
const UPRIGHT_CARD_SIZE := [620.0, 320.0, 104.0]
## From the card's edge to its line.
const CARD_RIM := 12

const PANEL_PAD: float = 16.0
const ROW_SEPARATION: int = 6

## Design px. A square is a finger's size on every touch screen, as the rows of the
## game menu are.
const COLUMNS := 5
const TILE_GAP := 6
const TILE := 52.0
const TOUCH_TILE := 64.0
const UPRIGHT_TILE := 88.0
const COLOR_TILE := Color(0.21, 0.17, 0.13)
const COLOR_TILE_BORDER := Color(0.33, 0.27, 0.18)
const COLOR_TILE_OPEN := Color(0.33, 0.24, 0.13)

const ICON_PATH := "res://assets/ui/pack/%s.png"
const ICON_MAP := "village_map"
## For a good with no icon of its own: a new kind can be made while the game runs.
const ICON_UNKNOWN := "unknown"
const ROOM_KEY := "room_key"

## Button text per item-action slug. A slug missing here shows capitalized.
const ACTION_LABELS := {"wear": "Wear", "remove": "Remove", "pitch": "Pitch", "strike": "Strike", "eat": "Eat", "drink": "Drink", "light": "Light", "put_out": "Put out", "open": "Open", "hang": "Hang over the door", "bury": "Bury by the hearth"}
## The Light button when Put out kept part of a candle (LLM-846).
const LIGHT_PART_BURNED_LABEL := "Light (candle part burned)"

var _font: Font = null
var _panel: PanelContainer = null
## The title and the close button, which stay as the rows scroll.
var _head: VBoxContainer = null
var _close_button: Button = null
var _scroll: ScrollContainer = null
var _content: VBoxContainer = null
var _items: Array = []
var _icon_rect: Rect2 = Rect2()  # icon's global rect, for outside-click detection
## A /pc/item/use is in flight: the buttons stay disabled until it answers.
var _busy: bool = false
## The talk panel's /pc/me count (me_sent_seq) when an item action's answer
## last replaced the rows: a /pc/me numbered at or below it was already sent
## and may predate the action.
var _answered_seq := -1
## Holds the rows clear of the scroll bar, when there is one.
var _beside_bar: MarginContainer = null
## The good whose card is open (_id_of), "" for none.
var _open_id := ""
## The rented room, as a row of the pack; {} for none.
var _room_key := {}
## What the grid shows, in its order, which the card's arrows follow.
var _shown: Array = []
## Over the whole screen while a card is open: the dim, and the card in its middle.
var _card_layer: Control = null
var _card_place: CenterContainer = null

func _ready() -> void:
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")

    # Full-screen control so we can capture outside-clicks. The dim
    # background is intentionally transparent (no overlay) — this is a
    # popover, not a modal. The world keeps rendering at full opacity
    # behind. Mouse filter PASS so the world still receives non-popover
    # clicks; we handle close-on-outside in _input instead.
    anchors_preset = Control.PRESET_FULL_RECT
    anchor_right = 1.0
    anchor_bottom = 1.0
    mouse_filter = Control.MOUSE_FILTER_IGNORE

    _panel = PanelContainer.new()
    _panel.mouse_filter = Control.MOUSE_FILTER_STOP

    var panel_style = StyleBoxFlat.new()
    panel_style.bg_color = COLOR_PANEL_BG
    panel_style.border_width_left = 1
    panel_style.border_width_top = 1
    panel_style.border_width_right = 1
    panel_style.border_width_bottom = 1
    panel_style.border_color = COLOR_BORDER
    panel_style.corner_radius_top_left = 4
    panel_style.corner_radius_top_right = 4
    panel_style.corner_radius_bottom_left = 4
    panel_style.corner_radius_bottom_right = 4
    panel_style.content_margin_left = PANEL_PAD
    panel_style.content_margin_right = PANEL_PAD
    panel_style.content_margin_top = PANEL_PAD - 4
    panel_style.content_margin_bottom = PANEL_PAD - 4
    # A subtle drop shadow so the popover reads as floating above the
    # bar rather than fused with it. Godot's StyleBoxFlat shadow_size
    # gives a soft glow; we color-match the BG for a darkening cast.
    panel_style.shadow_color = Color(0, 0, 0, 0.55)
    panel_style.shadow_size = 8
    panel_style.shadow_offset = Vector2(0, 4)
    _panel.add_theme_stylebox_override("panel", panel_style)
    # The period theme gives the action buttons the brown framed look; the
    # panel's own stylebox override above still wins over the theme's.
    _panel.theme = PeriodTheme.build(_font, OrientationGuard.text_size(14))
    add_child(_panel)

    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", ROW_SEPARATION)
    _panel.add_child(column)
    _head = VBoxContainer.new()
    _head.add_theme_constant_override("separation", ROW_SEPARATION)
    column.add_child(_head)
    # As tall as its rows, up to the bottom of the screen (_reposition).
    _scroll = ScrollContainer.new()
    _scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    column.add_child(_scroll)
    _beside_bar = MarginContainer.new()
    _beside_bar.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _scroll.add_child(_beside_bar)
    _content = VBoxContainer.new()
    _content.add_theme_constant_override("separation", ROW_SEPARATION)
    _beside_bar.add_child(_content)
    _build_head()

    _card_layer = Control.new()
    _card_layer.set_anchors_preset(Control.PRESET_FULL_RECT)
    # A press beside the card is _input's; the pack behind takes one on its icons.
    _card_layer.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _card_layer.theme = _panel.theme
    _card_layer.visible = false
    add_child(_card_layer)
    var dim := ColorRect.new()
    dim.color = COLOR_DIM
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    dim.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _card_layer.add_child(dim)
    _card_place = CenterContainer.new()
    _card_place.set_anchors_preset(Control.PRESET_FULL_RECT)
    _card_place.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _card_layer.add_child(_card_place)

    visible = false
    get_viewport().size_changed.connect(_on_screen_changed)


## A phone was turned: an upright card is too tall for a sideways screen.
func _on_screen_changed() -> void:
    if not visible:
        return
    # OrientationGuard hears of it too, and may be the second to.
    await get_tree().process_frame
    if visible:
        _rebuild()
        _reposition()


## The visible popover, for the camera's UI registry (main.gd), so a press on
## it is never taken as a walk.
func ui_panel() -> Control:
    return _panel


## The same for an open card: it holds the whole screen, so neither a press nor the
## wheel reaches the village.
func card_layer() -> Control:
    return _card_layer


## Show the panel anchored under the given screen-space rect (the
## inventory icon's global rect). Right edge of the panel aligns with
## the right edge of the icon, top edge sits a few pixels below the
## icon's bottom — so the popover hangs from the icon like a tag.
func show_at(icon_rect: Rect2) -> void:
    _icon_rect = icon_rect
    _rebuild()
    visible = true
    _reposition()


## Update the inventory data. If the panel is open, it re-renders in
## place; if closed, the next show_at() will pick up the latest.
## sent_seq numbers the /pc/me that brought items (-1: not known). One sent
## before the last item action's answer arrived may be older than the rows on
## show, and is dropped (LLM-800); the next poll brings the truth.
func set_inventory(items: Array, sent_seq: int = -1) -> void:
    if sent_seq >= 0 and sent_seq <= _answered_seq:
        return
    var sorted := _sorted_items(items)
    # A rebuild between a press and its release would lose the tap, and nearly every
    # poll brings the same goods.
    if sorted == _items:
        return
    _items = sorted
    if visible:
        _rebuild()
        _reposition()


## The room the player pays for, from /pc/me's lodging: where it is, and how long
## it is paid ("for 3 more nights"). "" for no room.
func set_lodging(inn_name: String, until_label: String) -> void:
    var key := {}
    if inn_name != "":
        # It names its place, as a player may come to hold other keys.
        # Its id is no item kind, so it is never taken for a good.
        key = {"id": "lodging:room_key", "item_kind": ROOM_KEY, "display_label": "Room key, %s" % inn_name, "uncounted": true,
            "note": "Paid %s" % until_label if until_label != "" else "",
            "description": "The key to the room you rent."}
    if key == _room_key:
        return
    _room_key = key
    if visible:
        _rebuild()
        _reposition()


func close() -> void:
    if not visible:
        return
    visible = false
    _open_id = ""
    _card_layer.visible = false
    closed.emit()


## Sort items by category, then alphabetically by display_label, so the
## render order is stable across polls. Capabilities and item_kind pass
## through unchanged.
func _sorted_items(items: Array) -> Array:
    var copy: Array = []
    for entry in items:
        if typeof(entry) == TYPE_DICTIONARY:
            copy.append(entry)
    copy.sort_custom(func(a, b):
        var ca: String = str(a.get("category", ""))
        var cb: String = str(b.get("category", ""))
        if ca != cb:
            return ca < cb
        var la: String = str(a.get("display_label", a.get("item_kind", "")))
        var lb: String = str(b.get("display_label", b.get("item_kind", "")))
        return la.naturalnocasecmp_to(lb) < 0
    )
    return copy


func _build_head() -> void:
    # Header row: the title centred, the close button on the right (LLM-888 —
    # on a tablet there is no Esc). A spacer as wide as the button keeps the
    # title centred on the panel.
    var header_row := HBoxContainer.new()
    _close_button = PeriodTheme.button("×", OrientationGuard.text_size(14))
    _close_button.custom_minimum_size = Vector2(PeriodTheme.TAP_H, PeriodTheme.TAP_H)
    _close_button.pressed.connect(close)
    var spacer := Control.new()
    spacer.mouse_filter = Control.MOUSE_FILTER_IGNORE
    spacer.custom_minimum_size = Vector2(PeriodTheme.TAP_H, 0)
    header_row.add_child(spacer)
    var header := Label.new()
    header.text = "Your Pack"
    header.add_theme_color_override("font_color", COLOR_TEXT)
    header.add_theme_font_override("font", _font)
    header.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    header.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    header.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    header_row.add_child(header)
    header_row.add_child(_close_button)
    _head.add_child(header_row)

    # Hairline divider under the header. ColorRect with custom min height
    # reads as a thin gold rule; matches the bar's bottom border weight.
    var rule := ColorRect.new()
    rule.color = COLOR_BORDER
    rule.custom_minimum_size = Vector2(0, 1)
    rule.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    var rule_margin := MarginContainer.new()
    rule_margin.add_theme_constant_override("margin_top", 2)
    rule_margin.add_theme_constant_override("margin_bottom", 6)
    rule_margin.add_child(rule)
    _head.add_child(rule_margin)


func _rebuild() -> void:
    for child in _content.get_children():
        child.queue_free()

    _shown = []
    if not _room_key.is_empty():
        _shown.append(_room_key)
    for entry in _items:
        # What is no counted good, such as a pitched tent (LLM-798) or an admin's map
        # (LLM-1615), shows without a count.
        if _name_of(entry) != "" and (int(entry.get("quantity", 0)) > 0 or bool(entry.get("uncounted", false))):
            _shown.append(entry)
    if _shown.is_empty():
        _content.add_child(_line("Your pack is empty.", 14, COLOR_TEXT_DIM))
        _content.get_child(-1).horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    var tile := _tile_size()
    # As wide as a full row, so the panel keeps its width.
    _content.custom_minimum_size.x = COLUMNS * tile + (COLUMNS - 1) * TILE_GAP

    for first in range(0, _shown.size(), COLUMNS):
        var row := HBoxContainer.new()
        row.add_theme_constant_override("separation", TILE_GAP)
        _content.add_child(row)
        for entry in _shown.slice(first, first + COLUMNS):
            row.add_child(_build_tile(entry, tile))
    _rebuild_card()


func _rebuild_card() -> void:
    for child in _card_place.get_children():
        child.queue_free()
        # The box gives each child its middle; the old card must not show for a frame.
        child.visible = false
    var at := _open_at()
    if at < 0:
        # Its good is gone; it must not open by itself when the good comes back.
        _open_id = ""
    else:
        _card_place.add_child(_build_card(_shown[at]))
    _card_layer.visible = at >= 0


## Where the good with the open card lies in the grid, -1 for no open card.
func _open_at() -> int:
    if _open_id == "":
        return -1
    return _shown.find_custom(func(entry): return _id_of(entry) == _open_id)


func _id_of(entry: Dictionary) -> String:
    return str(entry.get("id", entry.get("item_kind", "")))


func _name_of(entry: Dictionary) -> String:
    return str(entry.get("display_label", entry.get("item_kind", "")))


func _tile_size() -> float:
    if OrientationGuard.is_upright():
        return UPRIGHT_TILE
    return TOUCH_TILE if OrientationGuard.is_touch() else TILE


static func icon_of(item_kind: String) -> Texture2D:
    var path := ICON_PATH % item_kind
    return load(path if ResourceLoader.exists(path) else ICON_PATH % ICON_UNKNOWN)


## A map of any village (LLM-1646). The kind of each village's map is another one, such as
## "map~beverly", and their names tell them apart.
static func _is_map(entry: Dictionary) -> bool:
    var can = entry.get("capabilities")
    return can is Array and can.has("map")


func _icon(entry: Dictionary) -> TextureRect:
    var icon := TextureRect.new()
    icon.texture = icon_of(ICON_MAP if _is_map(entry) else str(entry.get("item_kind", "")))
    icon.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    icon.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return icon


## A square with the good's icon, and how many there are when more than one.
func _build_tile(entry: Dictionary, size: float) -> Panel:
    var id := _id_of(entry)
    var is_open := id != "" and id == _open_id
    var tile := Panel.new()
    tile.custom_minimum_size = Vector2(size, size)
    tile.add_theme_stylebox_override("panel", _box(COLOR_TILE_OPEN if is_open else COLOR_TILE, COLOR_QTY if is_open else COLOR_TILE_BORDER))
    if not OrientationGuard.is_touch():
        tile.tooltip_text = _name_of(entry)
    if id != "":
        PeriodTheme.on_tap(tile, toggle_card.bind(id))

    var icon := _icon(entry)
    icon.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT, Control.PRESET_MODE_MINSIZE, roundi(size * 0.09))
    tile.add_child(icon)

    var quantity := int(entry.get("quantity", 0))
    if quantity > 1:
        var count := _line(str(quantity), 14, COLOR_QTY)
        count.add_theme_color_override("font_outline_color", COLOR_PANEL_BG)
        count.add_theme_constant_override("outline_size", OrientationGuard.text_size(5))
        count.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
        count.offset_right = -5
        count.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
        count.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
        tile.add_child(count)
    return tile


## The open good's card. One button per item action (LLM-800) at its foot, between
## the arrows.
func _build_card(entry: Dictionary) -> PanelContainer:
    var sizes: Array = CARD_SIZE
    if OrientationGuard.is_touch():
        sizes = UPRIGHT_CARD_SIZE if OrientationGuard.is_upright() else TOUCH_CARD_SIZE
    var card := PanelContainer.new()
    card.mouse_filter = Control.MOUSE_FILTER_STOP
    card.custom_minimum_size.x = sizes[0]
    var style := _box(COLOR_CARD_BG, COLOR_CARD_EDGE)
    style.set_border_width_all(CARD_RIM - 3)
    style.set_corner_radius_all(12)
    style.set_content_margin_all(CARD_RIM)
    style.shadow_color = Color(0, 0, 0, 0.6)
    style.shadow_size = 24
    card.add_theme_stylebox_override("panel", style)
    var column := VBoxContainer.new()
    column.mouse_filter = Control.MOUSE_FILTER_IGNORE
    column.add_theme_constant_override("separation", 0)
    card.add_child(column)

    var face := MarginContainer.new()
    face.mouse_filter = Control.MOUSE_FILTER_IGNORE
    for side in ["left", "right", "top", "bottom"]:
        face.add_theme_constant_override("margin_" + side, OrientationGuard.text_size(20))
    column.add_child(face)
    var words := VBoxContainer.new()
    words.name = "Words"
    words.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var gap := OrientationGuard.text_size(6)
    words.add_theme_constant_override("separation", gap)
    # Room for the note and three lines on every card, so that the arrows stay where they
    # are from one good to the next.
    var line := _font.get_height(OrientationGuard.text_size(17))
    words.custom_minimum_size.y = ceilf(sizes[1] + _font.get_height(OrientationGuard.text_size(26)) + line * 4 + gap * 3) \
        + 2 * _card_layer.get_theme_constant("line_spacing", "Label")
    face.add_child(words)

    var picture := _icon(entry)
    picture.custom_minimum_size.y = sizes[1]
    words.add_child(picture)
    words.add_child(_wrapped(_name_of(entry), 26, COLOR_CARD_TITLE))
    var note := str(entry.get("note", ""))
    if note == "" and int(entry.get("quantity", 0)) > 1:
        note = "You have %d." % int(entry["quantity"])
    if note != "":
        words.add_child(_wrapped(note, 17, COLOR_QTY))
    var description := str(entry.get("description", "")).strip_edges()
    if description != "":
        words.add_child(_wrapped(description, 17, COLOR_CARD_TEXT))
    for part in words.get_children():
        if part is Label:
            part.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER

    var foot := _build_foot(entry, sizes[2])
    if foot.get_child_count() > 0:
        column.add_child(foot)
    else:
        foot.free()
        foot = null

    var lines := Control.new()
    lines.mouse_filter = Control.MOUSE_FILTER_IGNORE
    lines.draw.connect(_draw_card_lines.bind(lines, foot))
    card.add_child(lines)
    return card


## The row along the foot of a card: back, the actions, forward. The arrows need another
## good to go to. Empty when there is nothing to press.
func _build_foot(entry: Dictionary, height: float) -> HBoxContainer:
    var foot := HBoxContainer.new()
    foot.name = "Foot"
    foot.mouse_filter = Control.MOUSE_FILTER_IGNORE
    foot.add_theme_constant_override("separation", 0)
    var arrows := _shown.size() > 1
    if arrows:
        foot.add_child(_arrow("Back", -1, height))
    var item_kind := str(entry.get("item_kind", ""))
    var actions = entry.get("actions", [])
    if typeof(actions) != TYPE_ARRAY:
        actions = []
    for action in actions:
        var slug := str(action)
        var text := str(ACTION_LABELS.get(slug, slug.capitalize()))
        if slug == "light" and int(entry.get("candle_left_minutes", 0)) > 0:
            text = LIGHT_PART_BURNED_LABEL
        var b := _foot_button(text, height)
        b.disabled = _busy
        b.pressed.connect(_on_action_pressed.bind(item_kind, slug))
        foot.add_child(b)
    if arrows:
        if actions.is_empty():
            var nothing := Control.new()
            nothing.mouse_filter = Control.MOUSE_FILTER_IGNORE
            nothing.size_flags_horizontal = Control.SIZE_EXPAND_FILL
            foot.add_child(nothing)
        foot.add_child(_arrow("Forward", 1, height))
    return foot


## A part of the foot: no box of its own, as the card's lines go round it.
func _foot_button(text: String, height: float) -> Button:
    var b := PeriodTheme.button(text, OrientationGuard.text_size(22))
    b.custom_minimum_size.y = height
    b.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    # Two long ones share the row.
    b.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    for state in ["normal", "disabled"]:
        b.add_theme_stylebox_override(state, StyleBoxEmpty.new())
    for state in ["hover", "pressed"]:
        var lit := StyleBoxFlat.new()
        lit.bg_color = Color(COLOR_BONE, 0.08 if state == "hover" else 0.16)
        b.add_theme_stylebox_override(state, lit)
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        b.add_theme_color_override(state, COLOR_CARD_TITLE)
    return b


func _arrow(called: String, way: int, height: float) -> Button:
    var b := _foot_button("", height)
    b.name = called
    b.custom_minimum_size.x = height * 1.15
    b.size_flags_horizontal = Control.SIZE_FILL
    b.pressed.connect(step_card.bind(way))
    b.draw.connect(func() -> void:
        var middle := b.size / 2.0
        var reach := Vector2(way * height * 0.075, height * 0.15)
        var tip := middle + Vector2(reach.x, 0)
        for up in [-1.0, 1.0]:
            b.draw_line(middle + Vector2(-reach.x, reach.y * up), tip, COLOR_CARD_TITLE, height * 0.04, true)
        b.draw_circle(tip, height * 0.02, COLOR_CARD_TITLE, true, -1.0, true))
    return b


## The line round the card, over the foot, and between the foot's parts.
func _draw_card_lines(lines: Control, foot: HBoxContainer) -> void:
    var all := Rect2(Vector2.ZERO, lines.size)
    var corners := [all.position, Vector2(all.end.x, 0), all.end, Vector2(0, all.end.y)]
    for i in 4:
        _draw_cut_line(lines, corners[i], corners[(i + 1) % 4])
    if foot == null:
        return
    # The foot ends where the card's line does.
    var top := all.end.y - foot.size.y
    _draw_cut_line(lines, Vector2(0, top), Vector2(all.end.x, top))
    # Round each button; what lies between the arrows of a good with no action is empty.
    var parts := foot.get_children()
    for i in range(1, parts.size()):
        if parts[i - 1] is Button and parts[i] is Button:
            _draw_cut_line(lines, Vector2(parts[i].position.x, top), Vector2(parts[i].position.x, all.end.y))


## A line as a hand cuts it: never quite straight. The same line comes out the same each
## time.
func _draw_cut_line(on: Control, from: Vector2, to: Vector2) -> void:
    var far := from.distance_to(to)
    var aside := (to - from).normalized().orthogonal()
    var steps := maxi(2, roundi(far / 6.0))
    var points := PackedVector2Array()
    for i in steps + 1:
        var along := far * i / steps
        # Both ends stay where the lines meet.
        var free := minf(1.0, minf(along, far - along) / 12.0)
        var turn := along * 0.045 + from.x * 0.13 + from.y * 0.31
        points.append(from.lerp(to, float(i) / steps) + aside * (sin(turn) + sin(turn * 2.3 + 1.0)) * 0.55 * free)
    on.draw_polyline(points, COLOR_BONE, 1.6, true)


## Open the card of the good with this id, or close it when it is the one open.
func toggle_card(id: String) -> void:
    _open_id = "" if _open_id == id else id
    _rebuild()
    await _reposition()
    if visible and _open_id == id:
        _show_open_tile()


## The card of the good after the open one (way 1) or before it (-1), round from the
## last to the first.
func step_card(way: int) -> void:
    var at := _open_at()
    if at < 0 or _shown.size() < 2:
        return
    toggle_card(_id_of(_shown[posmod(at + way, _shown.size())]))


## In a pack that scrolls, the arrows may have gone to a good below the edge.
func _show_open_tile() -> void:
    var tile := _tile_node(_open_at())
    if tile != null:
        _scroll.ensure_control_visible(tile)


## The square at this place of the grid.
func _tile_node(at: int) -> Control:
    if at < 0:
        return null
    var rows := _content.get_children().filter(func(row): return row is HBoxContainer and not row.is_queued_for_deletion())
    return rows[at / COLUMNS].get_child(at % COLUMNS) if at / COLUMNS < rows.size() else null


func _box(fill: Color, border: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = fill
    box.border_color = border
    box.set_border_width_all(1)
    box.set_corner_radius_all(4)
    return box


func _line(text: String, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    label.add_theme_color_override("font_color", color)
    label.add_theme_font_override("font", _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    return label


func _wrapped(text: String, size: int, color: Color) -> Label:
    var label := _line(text, size, color)
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    return label


func _on_action_pressed(item_kind: String, action: String) -> void:
    if _busy:
        return
    _busy = true
    _rebuild()
    item_action_requested.emit(item_kind, action)


## main.gd's answer to item_action_requested. A refusal is not drawn here —
## main.gd floats it as a notice (LLM-798). items, on success, is the pack as
## it now stands (the route returns it), so the row shows its new button before
## the buttons come back. sent_seq is the talk panel's /pc/me count at that moment.
func action_finished(items = null, sent_seq: int = -1) -> void:
    if items is Array:
        _items = _sorted_items(items)
        _answered_seq = sent_seq
    _busy = false
    if visible:
        _rebuild()
        _reposition()


## Place _panel so its right edge aligns with _last_anchor.x and its top
## edge sits 4 px below _last_anchor.y. Reads the panel's measured size
## post-rebuild (deferred a frame because Godot's layout pass hasn't
## settled yet at the same frame as show_at()).
func _reposition() -> void:
    await get_tree().process_frame
    var vp: Vector2 = get_viewport_rect().size
    # The rows take the room left under the icon, and scroll when it is short.
    _scroll.custom_minimum_size.y = 0.0
    _scroll.vertical_scroll_mode = ScrollContainer.SCROLL_MODE_AUTO
    var room: float = vp.y - (_icon_rect.end.y + 4) - 4 - _panel.get_combined_minimum_size().y
    var want: float = _content.get_combined_minimum_size().y
    _scroll.custom_minimum_size.y = clampf(room, 0.0, want)
    _beside_bar.add_theme_constant_override("margin_right", 14 if want > room else 0)
    # Or the bar that is about to go still counts in the panel's width.
    if want <= room:
        _scroll.vertical_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    var sz: Vector2 = _panel.get_combined_minimum_size()
    _panel.size = sz
    # Right-align with the icon's right edge; hang 4 px below.
    var x: float = _icon_rect.position.x + _icon_rect.size.x - sz.x
    var y: float = _icon_rect.position.y + _icon_rect.size.y + 4
    # Clamp inside the viewport so the popover never spills off-screen
    # if the player's window is narrow.
    x = clamp(x, 4, vp.x - sz.x - 4)
    y = clamp(y, 4, vp.y - sz.y - 4)
    _panel.position = Vector2(x, y)


## Whether the pack behind the card has something to press here: an icon, or its ×.
func _pack_takes(at: Vector2) -> bool:
    if _head.get_global_rect().has_point(at):
        return _close_button.get_global_rect().has_point(at)
    if not _scroll.get_global_rect().has_point(at):
        return false
    for i in _shown.size():
        var tile := _tile_node(i)
        if tile != null and tile.get_global_rect().has_point(at):
            return true
    return false


func _input(event: InputEvent) -> void:
    if not visible:
        return
    var card_open := _card_layer.visible
    if event is InputEventKey and event.pressed:
        match event.keycode:
            KEY_ESCAPE:
                # One that is held down does not go on to close the pack too.
                if event.echo:
                    pass
                elif card_open:
                    toggle_card(_open_id)
                else:
                    close()
                get_viewport().set_input_as_handled()
            KEY_LEFT, KEY_RIGHT:
                if card_open:
                    step_card(-1 if event.keycode == KEY_LEFT else 1)
                    get_viewport().set_input_as_handled()
        return
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        # Click on the card: its own buttons take it. It may lie over the pack.
        if card_open and _card_place.get_child(-1).get_global_rect().has_point(event.position):
            return
        # Click inside the panel: let the panel's own children handle it.
        if _panel.get_global_rect().has_point(event.position) and (not card_open or _pack_takes(event.position)):
            return
        # Click on the icon: let the icon's toggle handler run. Without
        # this, _input would close here AND the icon's gui_input would
        # then re-open — net no-op, looks like the click did nothing.
        if _icon_rect.has_point(event.position):
            return
        # The top bar is never a walk, and its Menu button must open on this press.
        if event.position.y < OrientationGuard.top_bar_height():
            close()
            return
        # Click anywhere else: back from the card to the pack, or close the pack.
        # Consumed, so it doesn't also register as a /pc/move on the world below.
        if card_open:
            toggle_card(_open_id)
        else:
            close()
        get_viewport().set_input_as_handled()
