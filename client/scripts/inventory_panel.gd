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
## label. A tap on an icon opens its card under that row: the name, the
## description and the action buttons. A second tap, or a tap on another icon,
## closes it. The icons come from tools/landscape-art/pack_icons.py.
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
## The description box (LLM-894): the shop's name-tag colours.
const COLOR_CARD_BG = Color(0.10, 0.08, 0.06, 0.92)
const COLOR_CARD_BORDER = Color(0.45, 0.35, 0.22, 0.8)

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

    visible = false


## The visible popover, for the camera's UI registry (main.gd), so a press on
## it is never taken as a walk.
func ui_panel() -> Control:
    return _panel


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
    var close_button := PeriodTheme.button("×", OrientationGuard.text_size(14))
    close_button.custom_minimum_size = Vector2(PeriodTheme.TAP_H, PeriodTheme.TAP_H)
    close_button.pressed.connect(close)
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
    header_row.add_child(close_button)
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

    var shown: Array = []
    if not _room_key.is_empty():
        shown.append(_room_key)
    for entry in _items:
        # What is no counted good, such as a pitched tent (LLM-798) or an admin's map
        # (LLM-1615), shows without a count.
        if _name_of(entry) != "" and (int(entry.get("quantity", 0)) > 0 or bool(entry.get("uncounted", false))):
            shown.append(entry)
    if shown.is_empty():
        _content.add_child(_line("Your pack is empty.", 14, COLOR_TEXT_DIM))
        _content.get_child(-1).horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    var tile := _tile_size()
    # As wide as a full row, so the panel keeps its width and a card has room.
    _content.custom_minimum_size.x = COLUMNS * tile + (COLUMNS - 1) * TILE_GAP

    var open: Dictionary = {}
    for first in range(0, shown.size(), COLUMNS):
        var row := HBoxContainer.new()
        row.add_theme_constant_override("separation", TILE_GAP)
        _content.add_child(row)
        for entry in shown.slice(first, first + COLUMNS):
            row.add_child(_build_tile(entry, tile))
            if _open_id != "" and _id_of(entry) == _open_id:
                open = entry
                _content.add_child(_build_card(entry, tile))
    if open.is_empty():
        # Its good is gone; it must not open by itself when the good comes back.
        _open_id = ""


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

    var icon := TextureRect.new()
    icon.texture = icon_of(str(entry.get("item_kind", "")))
    icon.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    icon.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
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


## What the open good is, and one button per item action (LLM-800).
func _build_card(entry: Dictionary, tile: float) -> PanelContainer:
    var card := PanelContainer.new()
    card.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var style := _box(COLOR_CARD_BG, COLOR_QTY)
    style.set_content_margin_all(OrientationGuard.text_size(10))
    card.add_theme_stylebox_override("panel", style)
    var column := VBoxContainer.new()
    column.mouse_filter = Control.MOUSE_FILTER_IGNORE
    column.add_theme_constant_override("separation", 2)
    card.add_child(column)

    column.add_child(_wrapped(_name_of(entry), 18, COLOR_TEXT))
    var note := str(entry.get("note", ""))
    if note == "" and int(entry.get("quantity", 0)) > 1:
        note = "You have %d." % int(entry["quantity"])
    if note != "":
        column.add_child(_wrapped(note, 14, COLOR_QTY))
    var description := str(entry.get("description", "")).strip_edges()
    if description != "":
        column.add_child(_wrapped(description, 14, COLOR_TEXT_DIM))

    var actions = entry.get("actions", [])
    if typeof(actions) != TYPE_ARRAY or actions.is_empty():
        return card
    var gap := Control.new()
    gap.mouse_filter = Control.MOUSE_FILTER_IGNORE
    gap.custom_minimum_size.y = 4
    column.add_child(gap)
    var buttons := HFlowContainer.new()
    buttons.mouse_filter = Control.MOUSE_FILTER_IGNORE
    buttons.add_theme_constant_override("h_separation", 8)
    buttons.add_theme_constant_override("v_separation", 8)
    column.add_child(buttons)
    var item_kind := str(entry["item_kind"])
    for action in actions:
        var slug := str(action)
        var text := str(ACTION_LABELS.get(slug, slug.capitalize()))
        if slug == "light" and int(entry.get("candle_left_minutes", 0)) > 0:
            text = LIGHT_PART_BURNED_LABEL
        var b := PeriodTheme.button(text, OrientationGuard.text_size(16))
        b.custom_minimum_size = Vector2(tile * 1.3, maxf(PeriodTheme.TAP_H, tile * 0.75))
        b.disabled = _busy
        b.pressed.connect(_on_action_pressed.bind(item_kind, slug))
        b.mouse_filter = Control.MOUSE_FILTER_PASS     # a drag on it scrolls the pack
        buttons.add_child(b)
    return card


## Open the card of the good with this id, or close it when it is the one open.
func toggle_card(id: String) -> void:
    _open_id = "" if _open_id == id else id
    _rebuild()
    await _reposition()
    if visible and _open_id == id:
        _show_open_card()


## In a pack that scrolls, the card may have opened below the edge.
func _show_open_card() -> void:
    for child in _content.get_children():
        if child is PanelContainer and not child.is_queued_for_deletion():
            _scroll.ensure_control_visible(child)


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
    var room: float = vp.y - (_icon_rect.end.y + 4) - 4 - _panel.get_combined_minimum_size().y
    var want: float = _content.get_combined_minimum_size().y
    _scroll.custom_minimum_size.y = clampf(room, 0.0, want)
    _beside_bar.add_theme_constant_override("margin_right", 14 if want > room else 0)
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


func _input(event: InputEvent) -> void:
    if not visible:
        return
    if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
        close()
        get_viewport().set_input_as_handled()
        return
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        var panel_rect: Rect2 = _panel.get_global_rect()
        # Click inside the panel: let the panel's own children handle it.
        if panel_rect.has_point(event.position):
            return
        # Click on the icon: let the icon's toggle handler run. Without
        # this, _input would close here AND the icon's gui_input would
        # then re-open — net no-op, looks like the click did nothing.
        if _icon_rect.has_point(event.position):
            return
        # Click anywhere else: close and consume so the click doesn't
        # also register as a /pc/move on the world below. The top bar is
        # never a walk, and its Menu button must open on this press.
        close()
        if event.position.y >= OrientationGuard.top_bar_height():
            get_viewport().set_input_as_handled()
