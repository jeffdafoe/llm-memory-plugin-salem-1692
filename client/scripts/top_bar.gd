extends PanelContainer
## Top bar (LLM-1393): the game's name on the left; on the right the needs, the
## purse, Pack and Menu. What is wanted less often is in the menu the Menu
## button opens (game_menu.gd), which the bar makes as `menu`.
## Built programmatically to match the dark brown/gold theme.

## Pack pressed — payload is the button's global rect so the inventory panel can
## anchor itself relative to it. main.gd forwards to the inventory panel's
## show_at() / close().
signal inventory_toggle_requested(icon_rect: Rect2)
## Player clicked the Wake-up button while sleeping (ZBBS-WORK-204
## Stage B). main.gd POSTs /api/village/pc/wake; the engine clears
## sleeping_until and broadcasts pc_sleep_ended which drives the
## fade-out + dream-snippet stop on every connected client.
signal wake_pressed

const GameMenuScript := preload("res://scripts/game_menu.gd")
const NameTurnsScript := preload("res://scripts/name_turns.gd")

## The layer main.gd puts the bar on: above the room window (2), whose dimming
## fills the screen and takes every press under it, and below the talk panel
## and the popups (4).
const LAYER := 3

## The menu's panel. main.gd feeds it and listens to it directly.
var menu: Control = null

var title_label: Label = null
## On the name: the pictures of what is new for the player take turns with it, and
## a press there opens "For your attention" (LLM-1642). main.gd listens to it.
var name_turns: Button = null
## Pack and Menu: a glyph and its word, the glyph alone on a phone held upright.
var pack_button: Button = null
var menu_button: Button = null
## Cursor tile readout — only visible in edit mode. Shows the tile the
## mouse is hovering over so admins can place things at specific
## coordinates and interpret list-view "at X,Y" fallbacks.
var cursor_tile_label: Label = null
## Coin chip — displays the player's purse: a coin stack and the number. Hidden
## until /pc/me reports an existing PC; talk panel calls set_purse() each time it
## polls.
var purse_chip: HBoxContainer = null
var coins_label: Label = null
## Sleep marker chip (ZBBS-WORK-204 Stage B). Shown only while the
## local PC is sleeping. While visible, the purse / needs / inventory
## chips are hidden — they read oddly mid-dream, and the sleep
## state is the player's only relevant signal until they wake.
## Format: "Sleeping — wake 07:00 [Wake up]". Hidden by default.
var sleep_chip: HBoxContainer = null
var sleep_label: Label = null
var wake_button: Button = null
## Mirrors the visibility we want for the per-PC chips. set_purse and
## set_needs read these to skip showing during sleep — talk_panel
## continues polling /pc/me normally, we just keep the chips hidden
## until wake. Reset to false on pc_sleep_ended.
var _sleeping: bool = false
## Needs chip — the PC's hunger, thirst and tiredness, each a word over a meter
## that fills toward NEED_MAX, both tinted by its own value. The numbers are in
## the tooltip. Hidden until /pc/me reports an existing PC. Updated alongside
## the coin chip via the talk panel's needs_changed signal (ZBBS-123).
var needs_label: HBoxContainer = null

## The picture is several times larger than this (tools/landscape-art/coin_stack.py).
const COIN_STACK := preload("res://assets/ui/coin-stack.png")
const COIN_STACK_SIZE := 26
## The same for the knapsack on Pack (tools/landscape-art/pack_icons.py).
const KNAPSACK := preload("res://assets/ui/knapsack.png")
const KNAPSACK_SIZE := 25
const UPRIGHT_KNAPSACK_SIZE := 62

## The gaps in the row and between the needs, and on a phone held upright.
const ROW_GAP := 14
const NEEDS_GAP := 14
const UPRIGHT_ROW_GAP := 11
const UPRIGHT_NEEDS_GAP := 11
## The name on two lines, and Menu's glyph, upright.
const UPRIGHT_TITLE := 34
const UPRIGHT_TITLE_LEADING := -12
const UPRIGHT_GLYPH := 40
## Pack and Menu are this much lower than the bar.
const BUTTON_INSET := 8.0
var _right_box: HBoxContainer = null

# The needs' segments (ZBBS-HOME-215) are built once in _build_needs_segments
# and updated in place, so a poll does not break off a recovery pulse.
const _NEED_KEYS: Array = ["hunger", "thirst", "tiredness"]
const _NEED_WORDS: Dictionary = {"hunger": "Hunger", "thirst": "Thirst", "tiredness": "Weariness"}
## A need runs from 0 to this, where its meter is full.
const NEED_MAX := 24
const RECOVERY_FLASH_COLOR := Color(1.35, 1.25, 1.05, 1.0)
# ZBBS-HOME-227: bidirectional pulse amplitude per RGB channel. The
# pulse oscillates ABOVE white toward warm-flash AND BELOW white
# toward cool-dim, producing a more eye-catching breathe than the
# half-only pulse used pre-227. Salem ships without instructions —
# the recovery pulse is the player's only signal that a need is
# being satisfied right now (a dwell tick is firing), so the swing
# needs to be obvious. Roughly doubles the previous amplitude:
# pre-227 max delta = (+0.35, +0.25, +0.05) one-sided; post-227
# range is ±(0.70, 0.50, 0.10) symmetric around white.
const RECOVERY_PULSE_DELTA := Color(0.70, 0.50, 0.10, 0.0)

# ZBBS-HOME-216 / ZBBS-HOME-218 / ZBBS-HOME-240: pulse window. Each
# /pc/me poll that reports an attribute as dwelling refreshes the
# segment's window for RECOVERING_WINDOW_MS milliseconds, during
# which container.modulate oscillates between white and
# RECOVERY_FLASH_COLOR via a sin wave driven from _process. After
# the window expires with no new decrease, the pulse eases back to
# white over RECOVERING_FADE_DURATION and stops.
#
# Anyone actively dwelling sees a continuous pulse — the next
# /pc/me poll keeps refreshing the window every ~10s. Anyone who
# walked away sees the pulse fade out shortly after the first
# poll that stops reporting that attribute as dwelling.
#
# Window must outlast at least one missed poll so a transient
# network blip doesn't drop the pulse mid-recovery (poll interval
# is ~10s). 30s gives ~2 polls of headroom while still clearing
# the strobe within ~30s of walking away.
const RECOVERING_PULSE_PERIOD: float = 1.8        # full sin cycle, seconds
const RECOVERING_WINDOW_MS: int = 30 * 1000       # 30s — outlives one missed poll
const RECOVERING_FADE_DURATION: float = 1.0       # post-window settle, seconds

# Per-need segment record: container, the word and its meter.
var _need_segments: Dictionary = {}
# Per-need pulse-window expiry timestamp (Time.get_ticks_msec()
# value, NOT a Unix timestamp). 0 = not currently in a pulse window.
var _recovering_until: Dictionary = {"hunger": 0, "thirst": 0, "tiredness": 0}

# Theme colors (matching login screen)
const COLOR_BG = Color(0.12, 0.09, 0.07, 0.95)
const COLOR_BORDER = Color(0.45, 0.35, 0.22, 1.0)
const COLOR_TEXT = Color(0.85, 0.75, 0.55, 1.0)
const COLOR_TEXT_DIM = Color(0.63, 0.56, 0.44, 1.0)
const COLOR_BTN_BG = Color(0.35, 0.25, 0.12, 1.0)
const COLOR_BTN_BORDER = Color(0.55, 0.42, 0.25, 1.0)
const COLOR_METER = Color(0.25, 0.20, 0.14, 1.0)

var _font: Font = null
var _icon_font: Font = null

const ICON_CODEPOINT_MENU: int = 0xE115


func _ready() -> void:
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    _icon_font = load("res://assets/fonts/lucide.ttf")

    # Style the panel container
    var panel_style = StyleBoxFlat.new()
    panel_style.bg_color = COLOR_BG
    panel_style.border_width_bottom = 1
    panel_style.border_color = COLOR_BORDER
    panel_style.content_margin_left = 12.0
    panel_style.content_margin_right = 6.0
    panel_style.content_margin_top = 0.0
    panel_style.content_margin_bottom = 0.0
    add_theme_stylebox_override("panel", panel_style)

    # Full width, anchored to top; _fit sets the height.
    anchor_left = 0.0
    anchor_right = 1.0
    anchor_top = 0.0
    anchor_bottom = 0.0

    var hbox = HBoxContainer.new()
    hbox.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    add_child(hbox)

    title_label = _text_label("", 26, COLOR_TEXT)
    title_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    hbox.add_child(title_label)
    name_turns = NameTurnsScript.new()
    # From the edge of the screen to a little past the name.
    name_turns.lie_on(title_label, 12.0, 12.0)

    # Right side container
    _right_box = HBoxContainer.new()
    var right_box := _right_box
    right_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    right_box.alignment = BoxContainer.ALIGNMENT_END
    hbox.add_child(right_box)

    # Hidden outside edit mode — this is admin-only information.
    cursor_tile_label = _text_label("", 14, COLOR_TEXT_DIM)
    cursor_tile_label.visible = false
    right_box.add_child(cursor_tile_label)

    # Body-needs chip (ZBBS-123). Each need is tier-tinted by its own value
    # (default → dim, mild → amber, red → orange, peak → bright red), so a fine
    # one stays dim even when another peaks. Hidden until set_needs is called
    # with non-empty data.
    needs_label = HBoxContainer.new()
    needs_label.visible = false
    needs_label.mouse_filter = Control.MOUSE_FILTER_PASS
    right_box.add_child(needs_label)
    # ZBBS-HOME-215: build the per-need segments once, here, so set_needs
    # can update them in place.
    _build_needs_segments()

    purse_chip = HBoxContainer.new()
    purse_chip.visible = false
    purse_chip.mouse_filter = Control.MOUSE_FILTER_PASS
    purse_chip.add_theme_constant_override("separation", OrientationGuard.text_size(5))
    var stack := _picture(COIN_STACK)
    stack.custom_minimum_size = Vector2.ONE * OrientationGuard.text_size(COIN_STACK_SIZE)
    purse_chip.add_child(stack)
    coins_label = _text_label("", 18, Color(0.92, 0.78, 0.42, 1.0))
    # The font's figures sit low on the line: room under them brings them up to
    # the middle of the stack.
    var raised := StyleBoxEmpty.new()
    raised.content_margin_bottom = OrientationGuard.text_size(5)
    coins_label.add_theme_stylebox_override("normal", raised)
    purse_chip.add_child(coins_label)
    right_box.add_child(purse_chip)

    # Sleep marker chip (ZBBS-WORK-204 Stage B). Hidden by default;
    # set_sleep_state(true, ...) shows it and hides the per-PC chips.
    sleep_chip = HBoxContainer.new()
    sleep_chip.add_theme_constant_override("separation", 8)
    sleep_chip.visible = false
    sleep_label = _text_label("", 16, Color(0.78, 0.82, 0.95, 1.0))
    sleep_chip.add_child(sleep_label)
    wake_button = _make_button()
    wake_button.text = "Wake up"
    wake_button.pressed.connect(_on_wake_pressed)
    sleep_chip.add_child(wake_button)
    right_box.add_child(sleep_chip)

    # Hidden until /pc/me reports a PC; visibility tracks the coin chip.
    pack_button = _make_icon_button(_picture(KNAPSACK), "Pack")
    pack_button.tooltip_text = "Your pack"
    pack_button.visible = false
    pack_button.pressed.connect(func(): inventory_toggle_requested.emit(pack_button.get_global_rect()))
    right_box.add_child(pack_button)

    menu_button = _make_icon_button(_glyph(ICON_CODEPOINT_MENU), "Menu")
    right_box.add_child(menu_button)

    var menu_layer := CanvasLayer.new()
    menu_layer.layer = GameMenuScript.LAYER
    menu = GameMenuScript.new()
    menu.opener = menu_button
    menu_layer.add_child(menu)
    add_child(menu_layer)
    menu_button.pressed.connect(menu.toggle)
    menu.visibility_changed.connect(_show_menu_open)
    # A CanvasLayer does not follow its parent: at logout the bar goes, and an
    # open menu would stay over the login screen.
    visibility_changed.connect(func():
        if not visible:
            menu.close())

    get_tree().root.size_changed.connect(_fit)
    _fit()


## Size the bar for the screen as it is held now. Upright, a phone is 720
## design px wide (LLM-1410): the name goes on two lines, the buttons show their
## glyph alone, and the bar is as tall as a finger.
func _fit() -> void:
    var upright: bool = OrientationGuard.is_upright()
    var height: float = OrientationGuard.top_bar_height()
    custom_minimum_size.y = height
    offset_bottom = height
    title_label.text = "Salem\n1692" if upright else "Salem 1692"
    title_label.add_theme_font_size_override("font_size", UPRIGHT_TITLE if upright else OrientationGuard.text_size(26))
    title_label.add_theme_constant_override("line_spacing", UPRIGHT_TITLE_LEADING if upright else 0)
    _right_box.add_theme_constant_override("separation", UPRIGHT_ROW_GAP if upright else ROW_GAP)
    needs_label.add_theme_constant_override("separation", UPRIGHT_NEEDS_GAP if upright else NEEDS_GAP)
    var button_height := height - BUTTON_INSET
    wake_button.custom_minimum_size.y = button_height
    for button in [pack_button, menu_button]:
        var row: HBoxContainer = button.get_child(0)
        if button == pack_button:
            row.get_child(0).custom_minimum_size = Vector2.ONE * (UPRIGHT_KNAPSACK_SIZE if upright else OrientationGuard.text_size(KNAPSACK_SIZE))
        else:
            row.get_child(0).add_theme_font_size_override("font_size",
                UPRIGHT_GLYPH if upright else OrientationGuard.text_size(17))
        row.get_child(1).visible = not upright
        # A Button does not grow round its children.
        button.custom_minimum_size = Vector2(button_height if upright \
            else row.get_combined_minimum_size().x + 2.0 * OrientationGuard.text_size(10), button_height)
    if _sleeping:
        set_sleep_state(true, _sleep_place, _sleep_wake_at)


## Menu looks pressed while its panel is open.
func _show_menu_open() -> void:
    menu_button.add_theme_stylebox_override("normal",
        menu_button.get_theme_stylebox("hover") if menu.visible else _button_box(false))


## A bar label: the village font at a touch-scaled size, centred in the bar.
func _text_label(text: String, font_size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", color)
    label.add_theme_font_override("font", _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(font_size))
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    return label


func _make_button() -> Button:
    var btn := Button.new()
    btn.focus_mode = Control.FOCUS_NONE
    btn.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        btn.add_theme_color_override(state, COLOR_TEXT)
    btn.add_theme_font_override("font", _font)
    btn.add_theme_font_size_override("font_size", OrientationGuard.text_size(17))
    btn.add_theme_stylebox_override("normal", _button_box(false))
    btn.add_theme_stylebox_override("hover", _button_box(true))
    btn.add_theme_stylebox_override("pressed", _button_box(true))
    return btn


func _glyph(icon: int) -> Label:
    var glyph := _text_label(String.chr(icon), 17, COLOR_TEXT)
    glyph.add_theme_font_override("font", _icon_font)
    return glyph


## A painted picture, larger than it is shown.
func _picture(texture: Texture2D) -> TextureRect:
    var picture := TextureRect.new()
    picture.texture = texture
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return picture


## The mark and the word stand side by side, as the word goes on a phone held upright.
func _make_icon_button(mark: Control, word: String) -> Button:
    var btn := _make_button()
    btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    var row := HBoxContainer.new()
    row.set_anchors_preset(Control.PRESET_FULL_RECT)
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    row.add_theme_constant_override("separation", OrientationGuard.text_size(7))
    row.add_child(mark)
    row.add_child(_text_label(word, 17, COLOR_TEXT))
    btn.add_child(row)
    return btn


func _button_box(lit: bool) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = COLOR_BTN_BG if lit else Color(0.17, 0.14, 0.10, 1.0)
    box.border_color = COLOR_BTN_BORDER if lit else Color(0.35, 0.28, 0.18, 1.0)
    box.set_border_width_all(1)
    box.set_corner_radius_all(4)
    box.content_margin_left = 12.0
    box.content_margin_right = 12.0
    return box


## Update the coins chip and show Pack. Hidden when the player has no PC yet
## (called with -1). inventory_lines is unused: the pack has its own panel.
func set_purse(coins: int, _inventory_lines: Array) -> void:
    if purse_chip == null:
        return
    if coins < 0 or _sleeping:
        # Sleeping: chips read oddly mid-dream; hide until wake.
        # The cached value reapplies on the next set_purse poll
        # after wake (talk_panel polls every 10s).
        purse_chip.visible = false
        pack_button.visible = false
        return
    coins_label.text = str(coins)
    purse_chip.tooltip_text = "Your purse: %d coins." % coins
    purse_chip.visible = true
    pack_button.visible = true


## What the sleep chip was last told, to write it again when the phone turns.
var _sleep_place := ""
var _sleep_wake_at := ""


## Update the body-needs chip (ZBBS-123). `needs` is a Dictionary keyed by
## 'hunger' / 'thirst' / 'tiredness' with int values 0..24. Empty dictionary
## hides the chip.
##
## Tier thresholds are hardcoded to engine defaults (mild ≥ 8, red ≥
## 18, peak = 24). If an admin tunes the server thresholds the HUD
## coloring drifts slightly from the in-prompt felt language —
## acceptable for v1; a future refresh can wire thresholds into
## /pc/me alongside the values.
func set_needs(needs: Dictionary) -> void:
    if needs_label == null:
        return
    if needs.is_empty() or _sleeping:
        # Sleeping: chip stays hidden until wake. Continuous tiredness
        # recovery during sleep would otherwise show a flashy descending
        # number on a screen the player isn't watching.
        needs_label.visible = false
        return
    needs_label.visible = true
    var lines: PackedStringArray = []
    for key in _NEED_KEYS:
        var value := int(needs.get(key, 0))
        lines.append("%s: %d / %d" % [_NEED_WORDS[key], value, NEED_MAX])
        _update_need_segment(key, value)
    needs_label.tooltip_text = "\n".join(lines)


## Build the persistent per-need segments under needs_label: the word over its
## meter. Called once from _ready and kept alive across set_needs calls so the
## recovery pulse modulate is stable. The meters are all as long, so that two
## needs can be compared.
func _build_needs_segments() -> void:
    for key in _NEED_KEYS:
        var segment := VBoxContainer.new()
        segment.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        segment.add_theme_constant_override("separation", OrientationGuard.text_size(2))
        segment.mouse_filter = Control.MOUSE_FILTER_PASS
        var word := _text_label(_NEED_WORDS[key], 16, COLOR_TEXT_DIM)
        word.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
        segment.add_child(word)
        var meter := ProgressBar.new()
        meter.max_value = NEED_MAX
        meter.show_percentage = false
        meter.mouse_filter = Control.MOUSE_FILTER_IGNORE
        meter.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
        meter.custom_minimum_size = Vector2(OrientationGuard.text_size(48), OrientationGuard.text_size(6))
        meter.add_theme_stylebox_override("background", _meter_box(COLOR_METER))
        meter.add_theme_stylebox_override("fill", _meter_box(COLOR_TEXT_DIM))
        segment.add_child(meter)
        needs_label.add_child(segment)
        _need_segments[key] = {"container": segment, "word": word, "meter": meter}


func _meter_box(color: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = color
    box.set_corner_radius_all(2)
    return box


## Apply a need value to its segment. Color always refreshes, so a tier
## crossover paints immediately. The visual recovery signal is the continuous
## pulse engaged from server-side dwelling state, not the value's change.
func _update_need_segment(key: String, new_val: int) -> void:
    var seg = _need_segments.get(key)
    if seg == null:
        return
    var color := _tier_color(new_val)
    seg.word.add_theme_color_override("font_color", color)
    seg.meter.add_theme_stylebox_override("fill", _meter_box(color))
    seg.meter.value = new_val

## ZBBS-HOME-218: engage the recovery pulse on every segment whose
## attribute appears in `attrs`, refreshing the window from now.
## Called every /pc/me poll (~10s) so an actively-dwelling player
## sees the pulse continuously without depending on client-side
## decrease detection — fixes the "had to move away and back" gap
## where a fresh page load wouldn't engage the pulse even though
## recovery was happening server-side.
##
## Empty / missing attrs leaves the segments to fade out via the
## existing _process expiry path. The window is RECOVERING_WINDOW_MS
## (30 s) — outlives one missed poll but clears the strobe within
## ~30s of walking away.
func set_dwelling_attributes(attrs: PackedStringArray) -> void:
    var now_ms: int = Time.get_ticks_msec()
    for key in _NEED_KEYS:
        if attrs.has(key):
            _recovering_until[key] = now_ms + RECOVERING_WINDOW_MS

## Tier color for a single need value. Mirrors the engine's mild/red/peak
## thresholds (8 / 18 / 24). Falls back to the dim chrome text color
## when the need is below the mild threshold so the segment recedes.
func _tier_color(value: int) -> Color:
    if value >= 24:
        return Color(0.95, 0.35, 0.30, 1.0)
    if value >= 18:
        return Color(0.90, 0.55, 0.25, 1.0)
    if value >= 8:
        return Color(0.88, 0.74, 0.35, 1.0)
    return COLOR_TEXT_DIM

## Update the cursor tile readout. Called from main.gd when the editor
## emits a cursor_tile_changed signal.
func set_cursor_tile(x: int, y: int) -> void:
    if cursor_tile_label == null:
        return
    cursor_tile_label.text = "Tile: %d, %d" % [x, y]

## Show or hide the cursor tile readout. Called when edit mode is toggled
## and when the mouse leaves the map area.
func set_cursor_tile_visible(show: bool) -> void:
    if cursor_tile_label == null:
        return
    cursor_tile_label.visible = show
    if not show:
        cursor_tile_label.text = ""

## Show or hide the sleep marker (ZBBS-WORK-204 Stage B). When
## sleeping=true, displays "Sleeping — wake HH:MM" + the Wake-up
## button, and hides the per-PC chips (purse, needs, pack)
## that would otherwise read oddly mid-dream. When sleeping=false,
## hides the marker; the next set_purse / set_needs
## poll restores the chips.
##
## structure_label is optional period-flavor — when non-empty we
## render "Sleeping at <label> — wake HH:MM". Most callers can pass
## "" today; the structure name surfaces once /pc/me threads it
## through the talk_panel signal chain.
##
## wake_at_iso is the ISO-8601 timestamp from the engine's
## pc_sleep_started broadcast. Empty / unparseable falls back to
## "Sleeping" with no time on the right — defensive against a
## broadcast shape change.
func set_sleep_state(sleeping: bool, structure_label: String, wake_at_iso: String) -> void:
    if sleep_chip == null:
        return
    _sleeping = sleeping
    if not sleeping:
        sleep_chip.visible = false
        sleep_label.text = ""
        # Restore the per-PC chips immediately rather than waiting
        # for the next set_purse / set_needs poll (~10s cadence).
        # Each chip's prior text/color survived hidden, so showing
        # it back exposes the value the player had before they slept.
        # The next poll refreshes any drift.
        if purse_chip != null and coins_label.text != "":
            purse_chip.visible = true
            pack_button.visible = true
        if needs_label != null and not _need_segments.is_empty():
            needs_label.visible = true
        return
    _sleep_place = structure_label
    _sleep_wake_at = wake_at_iso
    var wake_str := _format_wake_time(wake_at_iso)
    var subject := "Sleeping"
    if structure_label != "" and not OrientationGuard.is_upright():
        subject = "Sleeping at %s" % structure_label
    if wake_str != "":
        sleep_label.text = "%s — wake %s" % [subject, wake_str]
    else:
        sleep_label.text = subject
    sleep_chip.visible = true
    # Hide the per-PC chips immediately rather than waiting for the
    # next set_purse / set_needs poll (~10s cadence). The chips' state
    # reads as stale-from-pre-sleep until the poll runs, which is a
    # visible glitch.
    if purse_chip != null:
        purse_chip.visible = false
        pack_button.visible = false
    if needs_label != null:
        needs_label.visible = false


## Parse a wake-at ISO-8601 timestamp into "HH:MM" wall-clock.
## Engine broadcasts time.RFC3339 (always UTC, trailing 'Z'). We
## convert UTC → local so the readout reads as the player's
## morning rather than a UTC offset they have to mentally adjust.
## Empty / malformed input returns "" so the caller falls back to a
## no-time framing.
func _format_wake_time(iso: String) -> String:
    if iso == "":
        return ""
    var unix_utc := Time.get_unix_time_from_datetime_string(iso)
    if unix_utc <= 0.0:
        return ""
    var bias_minutes: int = Time.get_time_zone_from_system().get("bias", 0)
    var local := Time.get_datetime_dict_from_unix_time(int(unix_utc) + bias_minutes * 60)
    return "%02d:%02d" % [int(local.get("hour", 0)), int(local.get("minute", 0))]


func _on_wake_pressed() -> void:
    wake_pressed.emit()


## ZBBS-HOME-216: drive the per-need recovery pulse. Each segment
## that's within its RECOVERING_WINDOW_MS gets its container
## modulate set to a sin-wave oscillation between Color(1,1,1,1)
## and RECOVERY_FLASH_COLOR. Outside the window, the modulate
## eases back to white over RECOVERING_FADE_DURATION and stays
## there until the next decrease re-arms.
##
## Cheap: three segments × one sin call + a lerp per frame. Runs
## even when the chip is hidden (early-out below) so a poll that
## arrives during a fade settles cleanly instead of getting frozen
## mid-pulse.
func _process(delta: float) -> void:
    if needs_label == null or not needs_label.visible:
        return
    var now_ms: int = Time.get_ticks_msec()
    var seconds: float = float(now_ms) / 1000.0
    for key in _NEED_KEYS:
        var seg = _need_segments.get(key)
        if seg == null:
            continue
        var until_ms: int = _recovering_until.get(key, 0)
        if now_ms < until_ms:
            # In window — bidirectional sin wave -1..1. Positive half
            # goes warm-bright (white + RECOVERY_PULSE_DELTA), negative
            # half goes cool-dim (white - RECOVERY_PULSE_DELTA). White
            # at the zero-crossings produces a clean breathe rather
            # than a flicker. Doubled amplitude vs pre-227 — the pulse
            # has to draw the eye for an unguided player.
            var t: float = sin(seconds * TAU / RECOVERING_PULSE_PERIOD)
            seg.container.modulate = Color(
                1.0 + RECOVERY_PULSE_DELTA.r * t,
                1.0 + RECOVERY_PULSE_DELTA.g * t,
                1.0 + RECOVERY_PULSE_DELTA.b * t,
                1.0
            )
        elif seg.container.modulate != Color(1, 1, 1, 1):
            # Window expired — settle modulate back to white.
            var step: float = delta / RECOVERING_FADE_DURATION
            seg.container.modulate = seg.container.modulate.lerp(
                Color(1, 1, 1, 1), clamp(step, 0.0, 1.0)
            )
