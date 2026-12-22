extends PanelContainer
## Top bar — title on the left, Edit/Logout buttons on the right.
## Built programmatically to match the dark brown/gold theme.

signal edit_toggled(active: bool)
signal config_pressed
signal logout_pressed
## Inventory icon toggled — payload is the icon's global rect so the
## inventory panel can anchor itself relative to it. main.gd forwards
## to the inventory panel's show_at() / close().
signal inventory_toggle_requested(icon_rect: Rect2)
## Player clicked the Wake-up button while sleeping (ZBBS-WORK-204
## Stage B). main.gd POSTs /api/village/pc/wake; the engine clears
## sleeping_until and broadcasts pc_sleep_ended which drives the
## fade-out + dream-snippet stop on every connected client.
signal wake_pressed
## Shirt icon clicked (LLM-691) — main.gd opens the character creator.
signal dress_pressed
## The "Salem 1692" title clicked (LLM-777) — main.gd opens the credits scroll.
signal title_pressed

const GAME_TITLE := "Salem 1692"

## The game's name. Beside it, once the world read gives a date, the date
## stacked over the hour and season.
var title_label: Label = null
var date_label: Label = null
var hour_label: Label = null
var season_icon: Label = null
var season_label: Label = null
## The whole title group, the credits link (LLM-777).
var _title_box: Control = null
var _title_row: HBoxContainer = null
var _title_stack: PanelContainer = null
var _title_when: HBoxContainer = null

var edit_button: Button = null
var config_button: Button = null
var logout_button: Button = null
var username_label: Label = null
## Backing fields for the username label so login_username and
## character_name can layer cleanly. set_username sets the login
## fallback; set_character_name overrides while a PC exists. Clearing
## the character name (PC stops existing, /pc/me returns exists=false)
## reverts to the login.
var _login_username: String = ""
var _character_name: String = ""
## Inventory icon — clickable Lucide glyph between coin chip and
## username. Hidden until /pc/me reports an existing PC; toggles a
## floating panel of the player's pack.
var inventory_icon: Label = null
## Shirt icon — opens the character creator. Hidden until /pc/me reports an
## existing PC (set_dress_visible).
var dress_icon: Label = null
## Cursor tile readout — only visible in edit mode. Shows the tile the
## mouse is hovering over so admins can place things at specific
## coordinates and interpret list-view "at X,Y" fallbacks.
var cursor_tile_label: Label = null
## Coin chip — displays the player's purse with a tooltip listing
## inventory. Hidden until /pc/me reports an existing PC; talk panel
## calls set_purse() each time it polls.
var coins_label: Label = null
## Lodging chip (LLM-38). Shows "Lodged at <inn>" when the PC holds a room,
## so the player knows they already have lodging and doesn't ask a keeper for
## another. Hidden when the PC holds no room, and (like the coin chip) while
## sleeping. set_lodging() drives it off /pc/me's lodging field.
var lodging_label: Label = null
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
## Needs chip — displays the PC's hunger / thirst / tiredness as a
## spelled-out "Hunger 8  Thirst 12  Weariness 4" readout where each
## word's leading letter is rendered larger than the rest. Each segment
## is tier-tinted by its own value (so a fine W stays dim even when H
## peaks). Hidden until /pc/me reports an existing PC. Updated alongside
## the coin chip via the talk panel's needs_changed signal (ZBBS-123).
##
## Implemented as a horizontal container whose children are rebuilt on
## every set_needs() call. Avoids RichTextLabel because its fit_content
## sizing inside an HBoxContainer interacts poorly with the surrounding
## layout when the chip starts hidden then becomes visible later.
var needs_label: HBoxContainer = null
## The gaps in the row and between the needs, and on a phone held upright.
const ROW_GAP := 8
const NEEDS_GAP := 12
const UPRIGHT_ROW_GAP := 4
const UPRIGHT_NEEDS_GAP := 6
var _right_box: HBoxContainer = null
var _editor_active: bool = false

# Persistent-segment state for the needs HUD (ZBBS-HOME-215). Pre-215
# set_needs rebuilt the chip's children every poll, killing in-flight
# tweens and snapping numbers to their new value with no transition.
# Now segments are built once in _build_needs_chip and updated in
# place — value changes "gas-pump" tween from old to new, recoveries
# (new < old) flash a warm brightening on the segment that fades back
# over ~1.6s. Polling cadence is 10s (talk_panel REFRESH_INTERVAL),
# well outside the longest animation, so consecutive polls don't
# overlap their effects.
const _NEED_KEYS: Array = ["hunger", "thirst", "tiredness"]
const _NEED_DISPLAY: Dictionary = {
    "hunger":    ["H", "unger "],
    "thirst":    ["T", "hirst "],
    "tiredness": ["W", "eariness "],
}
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

# Per-need segment record: container + the three labels + the
# in-flight value tween + the currently-rendered integer value (used
# as the start point for the next gas-pump tween, since the label
# text is already showing it).
var _need_segments: Dictionary = {}
# Last value seen per need. -1 sentinel = "no value yet" — first set
# snaps without animation so the chip shows the right number on the
# first /pc/me response without a 0→24 roll-up.
var _prior_needs: Dictionary = {"hunger": -1, "thirst": -1, "tiredness": -1}
# Per-need pulse-window expiry timestamp (Time.get_ticks_msec()
# value, NOT a Unix timestamp). 0 = not currently in a pulse window.
var _recovering_until: Dictionary = {"hunger": 0, "thirst": 0, "tiredness": 0}

# Theme colors (matching login screen)
const COLOR_BG = Color(0.12, 0.09, 0.07, 0.95)
const COLOR_BORDER = Color(0.45, 0.35, 0.22, 1.0)
const COLOR_TEXT = Color(0.85, 0.75, 0.55, 1.0)
const COLOR_TEXT_DIM = Color(0.63, 0.56, 0.44, 1.0)
const COLOR_TITLE_HOVER = Color(0.95, 0.82, 0.58, 1.0)
const COLOR_BTN_BG = Color(0.35, 0.25, 0.12, 1.0)
const COLOR_BTN_BORDER = Color(0.55, 0.42, 0.25, 1.0)
const COLOR_BTN_ACTIVE_BG = Color(0.29, 0.29, 0.19, 1.0)
const COLOR_BTN_ACTIVE_BORDER = Color(0.54, 0.48, 0.31, 1.0)

var _font: Font = null
var _icon_font: Font = null

# Lucide glyph for "package" — a tied bundle that reads as period-
# neutral well enough for a 1692 setting (vs. shopping-bag/backpack
# which feel modern). See `notes/codebase/salem/icon-fonts` for the
# loading + materialization pattern.
const ICON_CODEPOINT_PACKAGE: int = 0xE129
# Lucide "volume-2" / "volume-x" — the sound control (LLM-703).
const ICON_CODEPOINT_VOLUME: int = 0xE1AB
const ICON_CODEPOINT_VOLUME_X: int = 0xE1AC
# Lucide "shirt" — the character creator (LLM-691).
const ICON_CODEPOINT_SHIRT: int = 0xE1CA
# Lucide season glyphs beside the season's name in the title.
const SEASON_ICONS := {
    "winter": 0xE165,  # snowflake
    "spring": 0xE1EB,  # sprout
    "summer": 0xE178,  # sun
    "autumn": 0xE2DE,  # leaf
}

## The speaker icon, and the popup it opens: a volume slider and a mute button.
var sound_icon: Label = null
var _sound_popup: PopupPanel = null
var _sound_slider: HSlider = null
var _mute_button: Button = null

func _ready() -> void:
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    _icon_font = load("res://assets/fonts/lucide.ttf")

    # Style the panel container
    var panel_style = StyleBoxFlat.new()
    panel_style.bg_color = COLOR_BG
    panel_style.border_width_bottom = 1
    panel_style.border_color = COLOR_BORDER
    panel_style.content_margin_left = 12.0
    panel_style.content_margin_right = 12.0
    panel_style.content_margin_top = 0.0
    panel_style.content_margin_bottom = 0.0
    add_theme_stylebox_override("panel", panel_style)

    # Size: full width, 40px tall (taller on a touch screen, where its text is
    # bigger), anchored to top
    custom_minimum_size = Vector2(0, OrientationGuard.text_size(40))
    anchor_left = 0.0
    anchor_right = 1.0
    anchor_top = 0.0
    anchor_bottom = 0.0
    offset_bottom = OrientationGuard.text_size(40)

    # HBox: title on left, buttons on right
    var hbox = HBoxContainer.new()
    hbox.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    add_child(hbox)

    # Title: the name, then the date stacked over the hour and season. The box
    # gives way first when the row is crowded (bigger text on a touch screen),
    # so the purse, needs and buttons never overflow. It is a plain Control,
    # not a container, so its minimum width is 0 and the row inside it clips.
    _title_box = Control.new()
    _title_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _title_box.clip_contents = true
    _title_box.mouse_filter = Control.MOUSE_FILTER_STOP
    _title_box.gui_input.connect(_on_title_input)
    _title_box.mouse_exited.connect(func(): _set_title_hover(false))
    hbox.add_child(_title_box)

    # Full height, left edge, as wide as its contents.
    _title_row = HBoxContainer.new()
    _title_row.set_anchors_and_offsets_preset(Control.PRESET_LEFT_WIDE)
    _title_row.add_theme_constant_override("separation", 12)
    _title_row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _title_box.add_child(_title_row)

    title_label = _title_part(GAME_TITLE, 26, COLOR_TEXT)
    _title_row.add_child(title_label)

    # The divider is the stack's left border, so it is only as tall as the
    # two lines, not the whole bar.
    _title_stack = PanelContainer.new()
    var divider := StyleBoxFlat.new()
    divider.draw_center = false
    divider.border_width_left = 1
    divider.border_color = COLOR_BORDER
    divider.content_margin_left = 12.0
    _title_stack.add_theme_stylebox_override("panel", divider)
    _title_stack.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    _title_stack.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _title_stack.visible = false
    _title_row.add_child(_title_stack)

    var lines := VBoxContainer.new()
    lines.add_theme_constant_override("separation", -2)
    lines.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _title_stack.add_child(lines)
    date_label = _title_part("", 16, COLOR_TEXT)
    lines.add_child(date_label)

    _title_when = HBoxContainer.new()
    _title_when.add_theme_constant_override("separation", 4)
    _title_when.mouse_filter = Control.MOUSE_FILTER_IGNORE
    lines.add_child(_title_when)
    hour_label = _title_part("", 14, COLOR_TEXT_DIM)
    _title_when.add_child(hour_label)
    season_icon = _title_part("", 12, COLOR_TEXT_DIM)
    season_icon.add_theme_font_override("font", _icon_font)
    _title_when.add_child(season_icon)
    season_label = _title_part("", 14, COLOR_TEXT_DIM)
    _title_when.add_child(season_label)

    # Right side container
    _right_box = HBoxContainer.new()
    var right_box := _right_box
    right_box.add_theme_constant_override("separation", ROW_GAP)
    right_box.alignment = BoxContainer.ALIGNMENT_END
    hbox.add_child(right_box)

    # Cursor tile readout. Placed before the username so it reads
    # "Tile: 42, 17   jeff   Edit  Config  Logout" from left to right.
    # Hidden outside edit mode — this is admin-only information.
    cursor_tile_label = Label.new()
    cursor_tile_label.text = ""
    cursor_tile_label.visible = false
    cursor_tile_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    cursor_tile_label.add_theme_font_override("font", _font)
    cursor_tile_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(14))
    cursor_tile_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    right_box.add_child(cursor_tile_label)

    # Body-needs chip (ZBBS-123). Spells out "Hunger 24  Thirst 24
    # Weariness 0" with the leading letter at font_size 18 and the rest
    # of each word + value at font_size 10. Each need is tier-tinted by
    # its own value (default → dim, mild → amber, red → orange, peak →
    # bright red), so a fine W stays dim even when H peaks. Sits before
    # the coin chip so personal stats (body, then purse) read together
    # left-to-right. Built as nested HBoxContainers so each segment can
    # combine two Label children of different sizes; the chip's children
    # are rebuilt by set_needs() on each update. Hidden until set_needs
    # is called with non-empty data.
    needs_label = HBoxContainer.new()
    needs_label.add_theme_constant_override("separation", NEEDS_GAP)
    needs_label.visible = false
    needs_label.mouse_filter = Control.MOUSE_FILTER_PASS
    right_box.add_child(needs_label)

    # ZBBS-HOME-215: build the per-need segments once, here, so set_needs
    # can update them in place (preserving in-flight tweens). The chip
    # stays hidden until set_needs receives a non-empty dictionary, but
    # the segment children sit ready under it.
    _build_needs_segments()

    # Coins chip — period-flavored "P 25" (silver pence). Hidden until
    # the talk panel reports the player has a PC with coins. Tooltip
    # spelled out via mouse hover handler since Label.tooltip_text only
    # renders on a delay; for now the label-only readout is enough.
    coins_label = Label.new()
    coins_label.text = ""
    coins_label.visible = false
    coins_label.add_theme_color_override("font_color", Color(0.92, 0.78, 0.42, 1.0))
    coins_label.add_theme_font_override("font", _font)
    coins_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))
    coins_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    coins_label.mouse_filter = Control.MOUSE_FILTER_PASS
    right_box.add_child(coins_label)

    # Lodging chip (LLM-38) — "Lodged at <inn>" when the PC holds a room. Hidden
    # until set_lodging() reports active lodging; the full "paid through …" detail
    # lives in the tooltip to keep the bar compact.
    lodging_label = Label.new()
    lodging_label.text = ""
    lodging_label.visible = false
    lodging_label.add_theme_color_override("font_color", Color(0.72, 0.86, 0.74, 1.0))
    lodging_label.add_theme_font_override("font", _font)
    lodging_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))
    lodging_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    lodging_label.mouse_filter = Control.MOUSE_FILTER_PASS
    right_box.add_child(lodging_label)

    # Inventory icon — Lucide "package" glyph, clickable Label rather
    # than a Button so it sits flush in the bar (Buttons drag in their
    # own border / padding / focus rect; Labels look like part of the
    # text flow). Hidden until set_inventory() reports a non-empty
    # state; visibility tracks the coin chip.
    inventory_icon = Label.new()
    inventory_icon.text = String.chr(ICON_CODEPOINT_PACKAGE)
    inventory_icon.add_theme_font_override("font", _icon_font)
    inventory_icon.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    inventory_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    inventory_icon.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    inventory_icon.visible = false
    inventory_icon.tooltip_text = "Your pack"
    inventory_icon.mouse_filter = Control.MOUSE_FILTER_STOP
    inventory_icon.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    inventory_icon.gui_input.connect(_on_inventory_icon_input)
    inventory_icon.mouse_entered.connect(func(): inventory_icon.add_theme_color_override("font_color", COLOR_TEXT))
    inventory_icon.mouse_exited.connect(func(): inventory_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM))
    right_box.add_child(inventory_icon)

    dress_icon = Label.new()
    dress_icon.text = String.chr(ICON_CODEPOINT_SHIRT)
    dress_icon.add_theme_font_override("font", _icon_font)
    dress_icon.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    dress_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    dress_icon.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    dress_icon.visible = false
    dress_icon.tooltip_text = "Your clothes"
    dress_icon.mouse_filter = Control.MOUSE_FILTER_STOP
    dress_icon.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    dress_icon.gui_input.connect(_on_dress_icon_input)
    dress_icon.mouse_entered.connect(func(): dress_icon.add_theme_color_override("font_color", COLOR_TEXT))
    dress_icon.mouse_exited.connect(func(): dress_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM))
    right_box.add_child(dress_icon)

    _build_sound_control(right_box)

    # Username label
    username_label = Label.new()
    username_label.text = ""
    username_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    username_label.add_theme_font_override("font", _font)
    username_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))
    username_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    right_box.add_child(username_label)

    # Edit button (hidden until auth confirms can_edit)
    edit_button = _make_button("Edit")
    edit_button.visible = false
    edit_button.pressed.connect(_on_edit_pressed)
    right_box.add_child(edit_button)

    # Config button — hidden until auth confirms can_edit, since the panel now
    # contains admin-only world controls instead of the old asset reference.
    config_button = _make_button("Config")
    config_button.visible = false
    config_button.pressed.connect(_on_config_pressed)
    right_box.add_child(config_button)

    # Sleep marker chip (ZBBS-WORK-204 Stage B). Sits between the
    # username and the Edit button so the wake button reads as a
    # primary action while the marker is up. Hidden by default;
    # set_sleep_state(true, ...) shows it and hides the per-PC
    # chips alongside.
    sleep_chip = HBoxContainer.new()
    sleep_chip.add_theme_constant_override("separation", 8)
    sleep_chip.visible = false
    sleep_label = Label.new()
    sleep_label.text = ""
    sleep_label.add_theme_color_override("font_color", Color(0.78, 0.82, 0.95, 1.0))
    sleep_label.add_theme_font_override("font", _font)
    sleep_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))
    sleep_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    sleep_chip.add_child(sleep_label)
    wake_button = _make_button("Wake up")
    wake_button.pressed.connect(_on_wake_pressed)
    sleep_chip.add_child(wake_button)
    right_box.add_child(sleep_chip)

    # Logout button
    logout_button = _make_button("Logout")
    logout_button.pressed.connect(_on_logout_pressed)
    right_box.add_child(logout_button)

    get_tree().root.size_changed.connect(_fit_width)
    _fit_width()

## On a phone held upright (LLM-1410) the row is 720 design px wide: the game's
## name, the character's and the lodging chip stay off it, so the needs, the
## purse, the icons, Wake up and Logout fit.
func _fit_width() -> void:
    var upright: bool = OrientationGuard.is_upright()
    username_label.visible = not upright
    _right_box.add_theme_constant_override("separation", UPRIGHT_ROW_GAP if upright else ROW_GAP)
    needs_label.add_theme_constant_override("separation", UPRIGHT_NEEDS_GAP if upright else NEEDS_GAP)
    _refresh_title()
    _show_home_chip()
    if _sleeping:
        set_sleep_state(true, _sleep_place, _sleep_wake_at)

## The speaker icon (a clickable Label, like the inventory icon) and its
## popup. The popup is a PopupPanel so a click anywhere else closes it.
func _build_sound_control(box: HBoxContainer) -> void:
    sound_icon = Label.new()
    sound_icon.add_theme_font_override("font", _icon_font)
    sound_icon.add_theme_font_size_override("font_size", OrientationGuard.text_size(18))
    sound_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    sound_icon.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    sound_icon.tooltip_text = "Sound"
    sound_icon.mouse_filter = Control.MOUSE_FILTER_STOP
    sound_icon.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    sound_icon.gui_input.connect(_on_sound_icon_input)
    sound_icon.mouse_entered.connect(func(): sound_icon.add_theme_color_override("font_color", COLOR_TEXT))
    sound_icon.mouse_exited.connect(func(): sound_icon.add_theme_color_override("font_color", COLOR_TEXT_DIM))
    box.add_child(sound_icon)

    _sound_popup = PopupPanel.new()
    var style := StyleBoxFlat.new()
    style.bg_color = COLOR_BG
    style.border_color = COLOR_BTN_BORDER
    style.set_border_width_all(1)
    style.set_corner_radius_all(3)
    style.set_content_margin_all(10.0)
    _sound_popup.add_theme_stylebox_override("panel", style)
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 10)
    _mute_button = _make_button("Mute")
    _mute_button.pressed.connect(func(): _set_sound(Sound.volume, not Sound.muted))
    row.add_child(_mute_button)
    _sound_slider = HSlider.new()
    _sound_slider.min_value = 0.0
    _sound_slider.max_value = 1.0
    _sound_slider.step = 0.05
    _sound_slider.custom_minimum_size = Vector2(140, 0)
    _sound_slider.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    _sound_slider.value_changed.connect(func(v: float): _set_sound(v, false))
    row.add_child(_sound_slider)
    _sound_popup.add_child(row)
    add_child(_sound_popup)
    _sync_sound_control()


func _on_sound_icon_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        get_viewport().set_input_as_handled()
        _sync_sound_control()
        var r := sound_icon.get_global_rect()
        _sound_popup.reset_size()
        var x := r.end.x - _sound_popup.size.x
        _sound_popup.popup(Rect2i(Vector2i(int(maxf(x, 0.0)), int(r.end.y + 6.0)), _sound_popup.size))


## Moving the slider unmutes — a player turning it up wants to hear it.
func _set_sound(v: float, mute: bool) -> void:
    if not is_equal_approx(v, Sound.volume):
        Sound.set_volume(v)
    if mute != Sound.muted:
        Sound.set_muted(mute)
    _sync_sound_control()


func _sync_sound_control() -> void:
    var silent: bool = Sound.muted or Sound.volume <= 0.0
    sound_icon.text = String.chr(ICON_CODEPOINT_VOLUME_X if silent else ICON_CODEPOINT_VOLUME)
    _mute_button.text = "Unmute" if Sound.muted else "Mute"
    _sound_slider.set_value_no_signal(Sound.volume)


func _make_button(label: String) -> Button:
    var btn = Button.new()
    btn.text = label
    btn.flat = false
    btn.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    btn.add_theme_color_override("font_hover_color", COLOR_TEXT)
    btn.add_theme_font_override("font", _font)
    btn.add_theme_font_size_override("font_size", OrientationGuard.text_size(16))

    var normal_style = StyleBoxFlat.new()
    normal_style.bg_color = Color(0.17, 0.14, 0.10, 1.0)
    normal_style.border_width_left = 1
    normal_style.border_width_top = 1
    normal_style.border_width_right = 1
    normal_style.border_width_bottom = 1
    normal_style.border_color = Color(0.35, 0.28, 0.18, 1.0)
    normal_style.corner_radius_top_left = 3
    normal_style.corner_radius_top_right = 3
    normal_style.corner_radius_bottom_left = 3
    normal_style.corner_radius_bottom_right = 3
    normal_style.content_margin_left = 12.0
    normal_style.content_margin_right = 12.0
    normal_style.content_margin_top = 4.0
    normal_style.content_margin_bottom = 4.0
    btn.add_theme_stylebox_override("normal", normal_style)

    var hover_style = normal_style.duplicate()
    hover_style.bg_color = COLOR_BTN_BG
    hover_style.border_color = COLOR_BTN_BORDER
    btn.add_theme_stylebox_override("hover", hover_style)

    var pressed_style = normal_style.duplicate()
    pressed_style.bg_color = Color(0.25, 0.18, 0.08, 1.0)
    btn.add_theme_stylebox_override("pressed", pressed_style)

    return btn

## Set the login username — the fallback label shown before /pc/me lands
## or when the player has no PC yet. set_character_name overrides this
## while a PC exists; clearing the character name (empty string) reverts
## to whatever was stashed here.
func set_username(name: String) -> void:
    _login_username = name
    _refresh_name_label()


## Set the in-world character name for the active PC. Empty string
## clears the override and reverts to the login username — used when
## /pc/me reports the PC no longer exists (deletion, mid-session
## logout-elsewhere). Called by main.gd whenever the talk panel emits
## character_name_changed from a fresh /pc/me snapshot.
func set_character_name(name: String) -> void:
    _character_name = name
    _refresh_name_label()


func _refresh_name_label() -> void:
    if username_label == null:
        return
    if _character_name != "":
        username_label.text = _character_name
        username_label.add_theme_color_override("font_color", COLOR_TEXT)
    else:
        username_label.text = _login_username
        username_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)

## Update the coins chip. Hidden when the player has no PC yet (called
## with -1). Inventory rendering moved to the dedicated panel post the
## pack-icon ship; this method now only owns the coin chip itself, and
## inventory_lines is preserved as a parameter for backward compat with
## the existing main.gd wiring (ignored here).
func set_purse(coins: int, _inventory_lines: Array) -> void:
    if coins_label == null:
        return
    if coins < 0 or _sleeping:
        # Sleeping: chips read oddly mid-dream; hide until wake.
        # The cached value reapplies on the next set_purse poll
        # after wake (talk_panel polls every 10s).
        coins_label.visible = false
        if inventory_icon != null:
            inventory_icon.visible = false
        return
    coins_label.text = "%d c" % coins
    coins_label.tooltip_text = "Your purse: %d coins." % coins
    coins_label.visible = true
    if inventory_icon != null:
        inventory_icon.visible = true


## Drive the lodging chip from /pc/me's lodging field (LLM-38). An empty
## inn_name means the PC holds no room — clear and hide the chip. Hidden while
## sleeping like the other per-PC chips; set_sleep_state restores it on wake.
func set_lodging(inn_name: String, until_label: String) -> void:
    _lodged_inn = inn_name
    _lodged_until = until_label
    _show_home_chip()


## Drive the same chip from /pc/me's camp field (LLM-798): with no room, a
## pitched tent reads "Home: your tent". place is where it stands ("by the Inn").
func set_camp(pitched: bool, place: String) -> void:
    _camp_pitched = pitched
    _camp_place = place
    _show_home_chip()


## What the sleep chip was last told, to write it again when the phone turns.
var _sleep_place := ""
var _sleep_wake_at := ""
var _lodged_inn := ""
var _lodged_until := ""
var _camp_pitched := false
var _camp_place := ""


## A paid room shows first ("Lodged at …"); else a pitched tent; else nothing.
func _show_home_chip() -> void:
    if lodging_label == null:
        return
    if _lodged_inn != "":
        lodging_label.text = "Lodged at %s" % _lodged_inn
        if _lodged_until != "":
            lodging_label.tooltip_text = "You have a room at %s, paid %s." % [_lodged_inn, _lodged_until]
        else:
            lodging_label.tooltip_text = "You have a room at %s." % _lodged_inn
    elif _camp_pitched:
        lodging_label.text = "Home: your tent"
        lodging_label.tooltip_text = "Your tent is pitched %s." % _camp_place if _camp_place != "" else "Your tent is pitched."
    else:
        # Clear so a stale value can't reappear when set_sleep_state restores
        # chips on wake.
        lodging_label.text = ""
        lodging_label.visible = false
        return
    lodging_label.visible = not _sleeping and not OrientationGuard.is_upright()


## gui_input handler on the inventory icon. Treat any left-click as a
## toggle request and emit upward; main.gd routes to the inventory
## panel's show_at() / close() based on its current visibility. The
## global rect of the icon goes along so the panel can anchor itself.
func _on_inventory_icon_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        inventory_toggle_requested.emit(inventory_icon.get_global_rect())
        get_viewport().set_input_as_handled()

const MONTH_NAMES := ["January", "February", "March", "April", "May", "June",
    "July", "August", "September", "October", "November", "December"]

var _title_date: String = ""
var _title_season: String = ""
var _title_month_overridden: bool = false
var _title_hour: int = -1

## Show the village date and season in the title (LLM-840). village_date is
## the world read's "1692-10-22", season its "autumn". month_overridden marks
## the date while the operator month override is on (LLM-889).
func set_village_date(village_date: String, season: String, month_overridden: bool = false) -> void:
    _title_date = village_date
    _title_season = season
    _title_month_overridden = month_overridden
    _refresh_title()

## Show the village's hour in the title (LLM-854); -1 leaves it off.
func set_village_hour(hour: int) -> void:
    _title_hour = hour
    _refresh_title()

## The date over "5pm · <leaf> Autumn". The hour is left off when it is -1
## (unknown), the season when it is missing or not one the engine names; the
## whole stack is hidden when the date is missing or malformed, leaving only
## the game's name.
func _refresh_title() -> void:
    if _title_stack == null:
        return
    var date := date_line(_title_date)
    _title_stack.visible = date != ""
    # A phone held upright has no room for both: the date stands for the name.
    title_label.visible = not (OrientationGuard.is_upright() and _title_stack.visible)
    if date != "" and _title_month_overridden:
        date += " (override)"
    date_label.text = date
    var hour := hour_text(_title_hour)
    var season := season_name(_title_season)
    hour_label.text = hour + (" ·" if hour != "" and season != "" else "")
    hour_label.visible = hour != ""
    season_icon.text = String.chr(SEASON_ICONS[_title_season]) if season != "" else ""
    season_icon.visible = season != ""
    season_label.text = season
    season_label.visible = season != ""
    _title_when.visible = hour != "" or season != ""

## "22 October" for a well-formed "YYYY-MM-DD" date — the year is in the game's
## name; "" when the date is missing or malformed.
static func date_line(village_date: String) -> String:
    var parts := village_date.split("-")
    if parts.size() == 3 and parts[0].is_valid_int() and parts[1].is_valid_int() and parts[2].is_valid_int():
        var month := int(parts[1])
        var day := int(parts[2])
        if month >= 1 and month <= 12 and day >= 1 and day <= 31:
            return "%d %s" % [day, MONTH_NAMES[month - 1]]
    return ""

## "Autumn" for a season the engine names (sim.SeasonOf); "" otherwise.
static func season_name(season: String) -> String:
    return season.capitalize() if SEASON_ICONS.has(season) else ""

## "3pm" for hour 15, "12am" midnight, "12pm" noon; "" for an hour out of 0–23.
static func hour_text(hour: int) -> String:
    if hour < 0 or hour > 23:
        return ""
    var twelve := hour % 12
    if twelve == 0:
        twelve = 12
    return "%d%s" % [twelve, "am" if hour < 12 else "pm"]

## The title box fills the row's spare width, so only the title itself is the
## credits link: hover, the hand cursor and the click all stop at its end.
func _on_title_input(event: InputEvent) -> void:
    if not (event is InputEventMouse):
        return
    var over_text: bool = event.position.x <= _title_width()
    _set_title_hover(over_text)
    if over_text and event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        title_pressed.emit()
        get_viewport().set_input_as_handled()

## How far the name and, when shown, the date stack reach into the title box.
func _title_width() -> float:
    var last: Control = _title_stack if _title_stack.visible else title_label
    return _title_row.position.x + last.position.x + last.size.x

func _set_title_hover(on: bool) -> void:
    var color: Color = COLOR_TITLE_HOVER if on else COLOR_TEXT
    title_label.add_theme_color_override("font_color", color)
    date_label.add_theme_color_override("font_color", color)
    _title_box.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if on else Control.CURSOR_ARROW

## A title label: the village font at a touch-scaled size, no extra line gap,
## centred in the bar, clicks passing to the title box.
func _title_part(text: String, font_size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", color)
    label.add_theme_font_override("font", _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(font_size))
    label.add_theme_constant_override("line_spacing", 0)
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return label

func _on_dress_icon_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        dress_pressed.emit()
        get_viewport().set_input_as_handled()

func set_dress_visible(show: bool) -> void:
    if dress_icon != null:
        dress_icon.visible = show

## Update the body-needs chip (ZBBS-123, animated ZBBS-HOME-215).
## `needs` is a Dictionary keyed by 'hunger' / 'thirst' / 'tiredness'
## with int values 0..24. Empty dictionary hides the chip.
##
## Animation behavior:
##   - First non-empty call snaps each value into place (no tween),
##     so the chip shows the right number on the first /pc/me response
##     without a 0→24 roll-up.
##   - Subsequent calls tween the displayed integer from the prior
##     value to the new one over VALUE_TWEEN_DURATION ("gas-pump"
##     style — the digits roll instead of snap).
##   - When a need decreases (recovery, e.g. dwelling at a Shade Tree
##     pulls tiredness down), the segment flashes a warm brightening
##     and fades back over RECOVERY_FLASH_DURATION. Player gets a
##     visible signal that resting is doing something.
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
    var h := int(needs.get("hunger", 0))
    var t := int(needs.get("thirst", 0))
    var w := int(needs.get("tiredness", 0))
    needs_label.tooltip_text = "Hunger: %d / 24\nThirst: %d / 24\nTiredness: %d / 24" % [h, t, w]
    _update_need_segment("hunger", h)
    _update_need_segment("thirst", t)
    _update_need_segment("tiredness", w)

## Build the persistent per-need segments under needs_label. Called
## once from _ready. Each segment is a horizontal triplet —
## cap (16pt) + lowercase rest (10pt) + value (16pt) — kept alive
## across set_needs calls so the recovery pulse modulate is stable.
##
## ZBBS-HOME-218: the slot-reel from #217 broke the segment layout
## (the Control wrapper made values render as superscripts) and was
## reverted. The value just snaps to its new text. The continuous
## pulse window does the visual signaling.
func _build_needs_segments() -> void:
    for key in _NEED_KEYS:
        var meta: Array = _NEED_DISPLAY[key]
        var segment := HBoxContainer.new()
        segment.add_theme_constant_override("separation", 0)
        var cap_label := _make_need_label(meta[0], 16, COLOR_TEXT_DIM)
        var rest_label := _make_need_label(meta[1], 10, COLOR_TEXT_DIM)
        var value_label := _make_need_label("0", 16, COLOR_TEXT_DIM)
        segment.add_child(cap_label)
        segment.add_child(rest_label)
        segment.add_child(value_label)
        needs_label.add_child(segment)
        _need_segments[key] = {
            "container":  segment,
            "cap_label":  cap_label,
            "rest_label": rest_label,
            "value_label": value_label,
        }

## Apply a need value update to a single segment. Color always
## refreshes (so a tier crossover paints immediately). The value
## label snaps to the new text — the visual recovery signal is the
## continuous pulse engaged from server-side dwelling state, not
## from the value transition itself. ZBBS-HOME-218 reverted the
## #217 slot-reel after the Control wrapper broke the segment's
## layout (values rendered as superscripts).
func _update_need_segment(key: String, new_val: int) -> void:
    var seg = _need_segments.get(key)
    if seg == null:
        return
    var color := _tier_color(new_val)
    seg.cap_label.add_theme_color_override("font_color", color)
    seg.rest_label.add_theme_color_override("font_color", color)
    seg.value_label.add_theme_color_override("font_color", color)
    seg.value_label.text = "%d" % new_val
    _prior_needs[key] = new_val

## Construct a single Label inside a need segment with the given size
## and color. Vertically centered so labels of different sizes line up
## around the middle of the bar — matches the coin chip's alignment.
func _make_need_label(text: String, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", color)
    label.add_theme_font_override("font", _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    return label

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

## The editor is desktop-only, so Edit and Config never show on a touch screen.
func set_edit_visible(show: bool) -> void:
    edit_button.visible = show and not OrientationGuard.is_touch()

func set_config_visible(show: bool) -> void:
    config_button.visible = show and not OrientationGuard.is_touch()

func _on_edit_pressed() -> void:
    _editor_active = not _editor_active
    _update_edit_button_style()
    edit_toggled.emit(_editor_active)

func _update_edit_button_style() -> void:
    if _editor_active:
        var active_style = StyleBoxFlat.new()
        active_style.bg_color = COLOR_BTN_ACTIVE_BG
        active_style.border_width_left = 1
        active_style.border_width_top = 1
        active_style.border_width_right = 1
        active_style.border_width_bottom = 1
        active_style.border_color = COLOR_BTN_ACTIVE_BORDER
        active_style.corner_radius_top_left = 3
        active_style.corner_radius_top_right = 3
        active_style.corner_radius_bottom_left = 3
        active_style.corner_radius_bottom_right = 3
        active_style.content_margin_left = 12.0
        active_style.content_margin_right = 12.0
        active_style.content_margin_top = 4.0
        active_style.content_margin_bottom = 4.0
        edit_button.add_theme_stylebox_override("normal", active_style)
        edit_button.add_theme_color_override("font_color", Color(0.78, 0.72, 0.48, 1.0))
    else:
        # Reset to default style (must match _make_button's normal style)
        var normal_style = StyleBoxFlat.new()
        normal_style.bg_color = Color(0.17, 0.14, 0.10, 1.0)
        normal_style.border_width_left = 1
        normal_style.border_width_top = 1
        normal_style.border_width_right = 1
        normal_style.border_width_bottom = 1
        normal_style.border_color = Color(0.35, 0.28, 0.18, 1.0)
        normal_style.corner_radius_top_left = 3
        normal_style.corner_radius_top_right = 3
        normal_style.corner_radius_bottom_left = 3
        normal_style.corner_radius_bottom_right = 3
        normal_style.content_margin_left = 12.0
        normal_style.content_margin_right = 12.0
        normal_style.content_margin_top = 4.0
        normal_style.content_margin_bottom = 4.0
        edit_button.add_theme_stylebox_override("normal", normal_style)
        edit_button.add_theme_color_override("font_color", COLOR_TEXT_DIM)

## Force the edit button to a specific state (called externally when edit
## mode is closed by something other than the button, e.g., ESC key).
func set_edit_active(active: bool) -> void:
    _editor_active = active
    _update_edit_button_style()

func _on_config_pressed() -> void:
    config_pressed.emit()

func _on_logout_pressed() -> void:
    _editor_active = false
    _update_edit_button_style()
    logout_pressed.emit()

## Show or hide the sleep marker (ZBBS-WORK-204 Stage B). When
## sleeping=true, displays "Sleeping — wake HH:MM" + the Wake-up
## button, and hides the per-PC chips (purse, needs, inventory)
## that would otherwise read oddly mid-dream. When sleeping=false,
## hides the marker; the next set_purse / set_needs / set_inventory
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
        if coins_label != null and coins_label.text != "":
            coins_label.visible = true
        if inventory_icon != null and coins_label != null and coins_label.text != "":
            inventory_icon.visible = true
        if needs_label != null and not _need_segments.is_empty():
            needs_label.visible = true
        _show_home_chip()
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
    if coins_label != null:
        coins_label.visible = false
    if inventory_icon != null:
        inventory_icon.visible = false
    if needs_label != null:
        needs_label.visible = false
    if lodging_label != null:
        lodging_label.visible = false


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
