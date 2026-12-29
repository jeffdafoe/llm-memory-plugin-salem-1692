extends Control
## The game menu (LLM-1393): the panel that hangs from the top bar's Menu
## button. It holds the sound at the top, as players change it often (LLM-1643);
## what a player reads now and then (the date, their name, where they lodge,
## their Standing); and what they do seldom (clothes, credits, logout; Edit and
## Config for an admin). The bar itself keeps only what is needed at a glance.
##
## top_bar.gd makes it, on a layer of its own; main.gd feeds it and listens to
## it directly. A press outside closes it.

signal story_pressed
signal attention_pressed
signal clothes_pressed
signal night_watch_pressed
signal credits_pressed
signal edit_toggled(active: bool)
signal config_pressed
signal logout_pressed

## Above the talk panel and the pack (4) and the config panel (5), below the
## Pay box (30).
const LAYER := 6

const COLOR_BG := Color(0.12, 0.09, 0.07, 0.98)
const COLOR_FRAME := Color(0.55, 0.42, 0.25)
const COLOR_LINE := Color(0.30, 0.24, 0.16)
const COLOR_HOVER := Color(0.25, 0.18, 0.10)
const COLOR_TEXT := Color(0.85, 0.75, 0.55)
const COLOR_DIM := Color(0.63, 0.56, 0.44)
const COLOR_GOLD := Color(0.92, 0.78, 0.42)
const COLOR_HOME := Color(0.72, 0.86, 0.74)
const COLOR_TRACK := Color(0.25, 0.20, 0.14)

# Lucide glyphs. See the codebase note icon-fonts.
const ICON_STORY := 0xE05F     # book-open
const ICON_BELL := 0xE059
const ICON_SHIRT := 0xE1CA
const ICON_MOON := 0xE11E
const ICON_VOLUME := 0xE1AB
const ICON_VOLUME_X := 0xE1AC
const ICON_CREDITS := 0xE45F   # scroll-text
const ICON_EDIT := 0xE1F9      # pencil
const ICON_CONFIG := 0xE154    # settings
const ICON_LOGOUT := 0xE10E    # log-out
const SEASON_ICONS := {
    "winter": 0xE165,  # snowflake
    "spring": 0xE1EB,  # sprout
    "summer": 0xE178,  # sun
    "autumn": 0xE2DE,  # leaf
}
const MONTH_NAMES := ["January", "February", "March", "April", "May", "June",
    "July", "August", "September", "October", "November", "December"]

## Design px. A row is a finger's height on every touch screen: 88 is about 48
## CSS px on a phone held upright.
const WIDTH := 300
const UPRIGHT_WIDTH := 460.0
const ROW_HEIGHT := 40.0
const TOUCH_ROW_HEIGHT := 64.0
const UPRIGHT_ROW_HEIGHT := 88.0
const EDGE_GAP := 6.0

## The button that opens the menu: a press on it is left to it, so that it
## closes the menu it opened.
var opener: Control = null

var date_label: Label = null
var hour_label: Label = null
var season_icon: Label = null
var season_label: Label = null
var name_label: Label = null
var lodging_label: Label = null
var standing_box: VBoxContainer = null
var rank_label: Label = null
var next_rank_label: Label = null
var standing_bar: ProgressBar = null
var prose_label: Label = null
var story_row: Button = null
var attention_row: Button = null
var attention_count: Label = null
var clothes_row: Button = null
var night_watch_row: Button = null
var sound_row: PanelContainer = null
var mute_button: Button = null
var sound_slider: HSlider = null
var credits_row: Button = null
var edit_row: Button = null
var config_row: Button = null
var logout_row: Button = null

var _panel: PanelContainer = null
var _date_box: VBoxContainer = null
var _sound_icon: Label = null
var _edit_text: Label = null
var _story_text: Label = null
var _font: Font = null
var _icon_font: Font = null

var _date := ""
var _season := ""
var _month_overridden := false
var _hour := -1
var _login_name := ""
var _character_name := ""
var _lodged_inn := ""
var _lodged_until := ""
var _camp_pitched := false
var _camp_place := ""
var _editing := false


func _ready() -> void:
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    _icon_font = load("res://assets/fonts/lucide.ttf")
    set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
    mouse_filter = Control.MOUSE_FILTER_IGNORE

    _panel = PanelContainer.new()
    _panel.mouse_filter = Control.MOUSE_FILTER_STOP
    var frame := StyleBoxFlat.new()
    frame.bg_color = COLOR_BG
    frame.border_color = COLOR_FRAME
    frame.set_border_width_all(1)
    frame.set_corner_radius_all(5)
    frame.set_content_margin_all(1)
    frame.shadow_color = Color(0, 0, 0, 0.5)
    frame.shadow_size = 8
    _panel.add_theme_stylebox_override("panel", frame)
    _panel.anchor_left = 1.0
    _panel.anchor_right = 1.0
    _panel.grow_horizontal = Control.GROW_DIRECTION_BEGIN
    # A wrapped line knows its real height only once it has been laid out, a frame
    # or two after the menu first shows: until then it asks for far too much.
    _panel.minimum_size_changed.connect(func(): _shrink.call_deferred())
    add_child(_panel)

    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", 0)
    _panel.add_child(column)
    column.add_child(_build_sound_row())
    column.add_child(_build_head())

    # The open step of the player's story, to read again (LLM-893).
    story_row = _row(ICON_STORY, "", story_pressed.emit)
    _story_text = story_row.get_child(0).get_child(1)
    # A long title is cut, not let run out of the menu.
    _story_text.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _story_text.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
    column.add_child(story_row)
    # What needs the player (LLM-1642), with the number of things that wait.
    attention_row = _row(ICON_BELL, "For your attention", attention_pressed.emit)
    attention_row.visible = false
    var attention_box: HBoxContainer = attention_row.get_child(0)
    attention_box.offset_right = -attention_box.offset_left
    attention_box.add_child(_spacer())
    attention_count = _label("", 17, COLOR_GOLD)
    attention_box.add_child(attention_count)
    column.add_child(attention_row)
    clothes_row = _row(ICON_SHIRT, "Your clothes", clothes_pressed.emit)
    clothes_row.visible = false
    column.add_child(clothes_row)
    # The night watch (LLM-1622), for those whom the engine lets play it.
    night_watch_row = _row(ICON_MOON, "The night watch", night_watch_pressed.emit)
    night_watch_row.visible = false
    column.add_child(night_watch_row)
    credits_row = _row(ICON_CREDITS, "Credits", credits_pressed.emit)
    column.add_child(credits_row)
    edit_row = _row(ICON_EDIT, "Edit the village", _toggle_edit)
    edit_row.visible = false
    _edit_text = edit_row.get_child(0).get_child(1)
    column.add_child(edit_row)
    config_row = _row(ICON_CONFIG, "Config", config_pressed.emit)
    config_row.visible = false
    column.add_child(config_row)
    # Set apart, so that a tap meant for the row above does not log out.
    var apart := Control.new()
    apart.custom_minimum_size.y = OrientationGuard.text_size(10)
    column.add_child(apart)
    logout_row = _row(ICON_LOGOUT, "Logout", _log_out)
    column.add_child(logout_row)

    visible = false
    _refresh_date()
    _refresh_name()
    _refresh_home()
    set_story({})
    get_tree().root.size_changed.connect(_fit)
    _fit()


# --- open and close ---

## The visible part, for the camera's UI registry (main.gd), so a press on it
## is never taken as a walk.
func ui_panel() -> Control:
    return _panel


func toggle() -> void:
    if visible:
        close()
        return
    _sync_sound()
    _fit()
    visible = true


func close() -> void:
    visible = false


## A press outside closes the menu. It is taken, so it does not also walk the
## player, except on the top bar, where Pack must open on the same press.
func _input(event: InputEvent) -> void:
    if not visible:
        return
    if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
        close()
        get_viewport().set_input_as_handled()
        return
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        if _panel.get_global_rect().has_point(event.position):
            return
        if opener != null and opener.get_global_rect().has_point(event.position):
            return
        close()
        if event.position.y >= OrientationGuard.top_bar_height():
            get_viewport().set_input_as_handled()


## Place the panel under the bar and size its rows for the screen as it is
## held now. The panel stays open through it: the first tap on a phone puts the
## page in full screen, which is a resize.
func _fit() -> void:
    var upright: bool = OrientationGuard.is_upright()
    var width: float = UPRIGHT_WIDTH if upright else float(OrientationGuard.text_size(WIDTH))
    var row_height := ROW_HEIGHT
    if OrientationGuard.is_touch():
        row_height = UPRIGHT_ROW_HEIGHT if upright else TOUCH_ROW_HEIGHT
    for row in [story_row, attention_row, clothes_row, night_watch_row, sound_row, credits_row, edit_row, config_row, logout_row]:
        row.custom_minimum_size.y = row_height
    mute_button.custom_minimum_size.y = row_height * 0.72
    sound_slider.custom_minimum_size.y = row_height * 0.9
    _panel.custom_minimum_size.x = width
    _panel.offset_left = -width - EDGE_GAP
    _panel.offset_right = -EDGE_GAP
    _panel.offset_top = OrientationGuard.top_bar_height() + EDGE_GAP
    _panel.offset_bottom = _panel.offset_top
    _shrink.call_deferred()


## A wrapped line that got shorter leaves the panel too tall, as a Control does
## not shrink by itself.
func _shrink() -> void:
    _panel.size.y = 0


# --- the head: when, who, where, and Standing ---

func _build_head() -> Control:
    var margins := MarginContainer.new()
    for side in ["left", "right", "top", "bottom"]:
        margins.add_theme_constant_override("margin_" + side, OrientationGuard.text_size(12))
    var head := VBoxContainer.new()
    head.add_theme_constant_override("separation", 0)
    margins.add_child(head)

    _date_box = VBoxContainer.new()
    _date_box.add_theme_constant_override("separation", OrientationGuard.text_size(7))
    head.add_child(_date_box)
    var when := HBoxContainer.new()
    when.add_theme_constant_override("separation", OrientationGuard.text_size(6))
    _date_box.add_child(when)
    date_label = _label("", 16, COLOR_TEXT)
    when.add_child(date_label)
    hour_label = _label("", 16, COLOR_TEXT)
    when.add_child(hour_label)
    when.add_child(_spacer())
    season_icon = _label("", 13, COLOR_DIM, _icon_font)
    when.add_child(season_icon)
    season_label = _label("", 16, COLOR_DIM)
    when.add_child(season_label)
    var line := ColorRect.new()
    line.color = COLOR_LINE
    line.custom_minimum_size.y = 1
    _date_box.add_child(line)
    var under := Control.new()
    under.custom_minimum_size.y = 1
    _date_box.add_child(under)

    name_label = _label("", 21, COLOR_TEXT)
    name_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    head.add_child(name_label)
    lodging_label = _label("", 14, COLOR_HOME)
    lodging_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    head.add_child(lodging_label)

    standing_box = VBoxContainer.new()
    standing_box.add_theme_constant_override("separation", OrientationGuard.text_size(2))
    head.add_child(standing_box)
    var above := Control.new()
    above.custom_minimum_size.y = OrientationGuard.text_size(5)
    standing_box.add_child(above)
    var ranks := HBoxContainer.new()
    standing_box.add_child(ranks)
    rank_label = _label("", 17, COLOR_GOLD)
    ranks.add_child(rank_label)
    ranks.add_child(_spacer())
    next_rank_label = _label("", 14, COLOR_DIM)
    ranks.add_child(next_rank_label)
    standing_bar = ProgressBar.new()
    standing_bar.show_percentage = false
    standing_bar.min_value = 0.0
    standing_bar.max_value = 1.0
    standing_bar.step = 0.0
    standing_bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
    standing_bar.custom_minimum_size.y = OrientationGuard.text_size(6)
    standing_bar.add_theme_stylebox_override("background", _flat(COLOR_TRACK, 2))
    standing_bar.add_theme_stylebox_override("fill", _flat(COLOR_GOLD, 2))
    standing_box.add_child(standing_bar)
    prose_label = _label("", 14, COLOR_DIM)
    prose_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    standing_box.add_child(prose_label)
    return margins


## The village date and season (LLM-840). village_date is the world read's
## "1692-10-22", season its "autumn". month_overridden marks the date while the
## operator month override is on (LLM-889).
func set_village_date(village_date: String, season: String, month_overridden: bool = false) -> void:
    _date = village_date
    _season = season
    _month_overridden = month_overridden
    _refresh_date()


## The village's hour (LLM-854); -1 leaves it off.
func set_village_hour(hour: int) -> void:
    _hour = hour
    _refresh_date()


## The whole line goes while the date is missing or malformed.
func _refresh_date() -> void:
    if _date_box == null:
        return
    var date := date_line(_date)
    _date_box.visible = date != ""
    if date != "" and _month_overridden:
        date += " (override)"
    date_label.text = date
    hour_label.text = hour_text(_hour)
    hour_label.visible = hour_label.text != ""
    var season := season_name(_season)
    season_icon.text = String.chr(SEASON_ICONS[_season]) if season != "" else ""
    season_icon.visible = season != ""
    season_label.text = season
    season_label.visible = season != ""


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


## The login name: what shows until the player has a character.
func set_username(login: String) -> void:
    _login_name = login
    _refresh_name()


## The character's name from /pc/me; "" (no character) goes back to the login.
func set_character_name(character: String) -> void:
    _character_name = character
    _refresh_name()


func _refresh_name() -> void:
    if name_label != null:
        name_label.text = _character_name if _character_name != "" else _login_name


## Where the player lodges, from /pc/me's lodging (LLM-38); "" for no room.
func set_lodging(inn_name: String, until_label: String) -> void:
    _lodged_inn = inn_name
    _lodged_until = until_label
    _refresh_home()


## The player's pitched tent, from /pc/me's camp (LLM-798). place is where it
## stands ("by the Inn").
func set_camp(pitched: bool, place: String) -> void:
    _camp_pitched = pitched
    _camp_place = place
    _refresh_home()


## A paid room shows first; else a pitched tent; else nothing.
func _refresh_home() -> void:
    if lodging_label == null:
        return
    var home := ""
    if _lodged_inn != "":
        home = "Lodged at %s" % _lodged_inn
        if _lodged_until != "":
            home += ", paid %s" % _lodged_until
    elif _camp_pitched:
        home = "Home: your tent"
        if _camp_place != "":
            home += ", %s" % _camp_place
    lodging_label.text = home
    lodging_label.visible = home != ""
    _shrink.call_deferred()


## The player's Standing, from the story object of /pc/me and of the
## story_changed frame (LLM-893). Ranks and their thresholds are the server's;
## nothing here knows the ladder. {} hides it (no character, or no story).
func set_story(story: Dictionary) -> void:
    if standing_box == null:
        return
    var rank = story.get("rank")
    standing_box.visible = rank is Dictionary and str(rank.get("name", "")) != ""
    if standing_box.visible:
        var next = story.get("next_rank")
        rank_label.text = str(rank["name"])
        next_rank_label.text = "next: %s" % str(next.get("name", "")) if next is Dictionary else ""
        standing_bar.value = standing_share(int(story.get("standing", 0)), rank, next)
        prose_label.text = str(story.get("prose", ""))
        prose_label.visible = prose_label.text != ""
    var mission = story.get("mission")
    _story_text.text = str(mission.get("title", "")) if mission is Dictionary else ""
    story_row.visible = _story_text.text != ""
    _shrink.call_deferred()


## How far Standing is from the rank held to the next, 0 to 1; 1 at the top
## rank, which has no next.
static func standing_share(standing: int, rank: Dictionary, next) -> float:
    if not next is Dictionary:
        return 1.0
    var from := int(rank.get("at", 0))
    var span := int(next.get("at", 0)) - from
    return clampf(float(standing - from) / span, 0.0, 1.0) if span > 0 else 1.0


# --- the rows ---

## waiting is how many things wait for the player; the row stays when none does.
func set_attention(show: bool, waiting: int) -> void:
    attention_row.visible = show
    attention_count.text = str(waiting) if waiting > 0 else ""
    _shrink.call_deferred()


func set_clothes_visible(show: bool) -> void:
    clothes_row.visible = show
    _shrink.call_deferred()


func set_night_watch_visible(show: bool) -> void:
    night_watch_row.visible = show
    _shrink.call_deferred()


## The editor is desktop-only, so Edit and Config never show on a touch screen.
func set_admin(admin: bool) -> void:
    edit_row.visible = admin and not OrientationGuard.is_touch()
    config_row.visible = edit_row.visible
    if not admin:
        _set_editing(false)
    _shrink.call_deferred()


func _toggle_edit() -> void:
    _set_editing(not _editing)
    edit_toggled.emit(_editing)


func _set_editing(on: bool) -> void:
    _editing = on
    _edit_text.text = "Stop editing" if on else "Edit the village"


func _log_out() -> void:
    _set_editing(false)
    logout_pressed.emit()


func _build_sound_row() -> Control:
    sound_row = PanelContainer.new()
    # The first row: its line is under it, not along its top.
    var row_box := _row_box(Color(0, 0, 0, 0))
    row_box.border_width_top = 0
    row_box.border_width_bottom = 1
    sound_row.add_theme_stylebox_override("panel", row_box)
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", OrientationGuard.text_size(11))
    sound_row.add_child(box)
    _sound_icon = _label(String.chr(ICON_VOLUME), 19, COLOR_DIM, _icon_font)
    box.add_child(_sound_icon)
    box.add_child(_label("Sound", 18, COLOR_TEXT))

    sound_slider = HSlider.new()
    sound_slider.min_value = 0.0
    sound_slider.max_value = 1.0
    sound_slider.step = 0.05
    sound_slider.focus_mode = Control.FOCUS_NONE
    sound_slider.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    sound_slider.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    var track := _flat(COLOR_TRACK, 3)
    track.content_margin_top = OrientationGuard.text_size(3)
    track.content_margin_bottom = OrientationGuard.text_size(3)
    sound_slider.add_theme_stylebox_override("slider", track)
    for part in ["grabber_area", "grabber_area_highlight"]:
        sound_slider.add_theme_stylebox_override(part, _flat(COLOR_GOLD, 3))
    sound_slider.value_changed.connect(func(v: float): _set_sound(v, false))
    box.add_child(sound_slider)

    mute_button = Button.new()
    mute_button.focus_mode = Control.FOCUS_NONE
    mute_button.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    mute_button.add_theme_font_override("font", _font)
    var size := OrientationGuard.text_size(16)
    mute_button.add_theme_font_size_override("font_size", size)
    for state in ["font_color", "font_hover_color", "font_pressed_color"]:
        mute_button.add_theme_color_override(state, COLOR_TEXT)
    var normal := PeriodTheme.box(Color(0.17, 0.14, 0.10), Color(0.35, 0.28, 0.18))
    var hover := PeriodTheme.box(Color(0.35, 0.25, 0.12), COLOR_FRAME)
    mute_button.add_theme_stylebox_override("normal", normal)
    mute_button.add_theme_stylebox_override("hover", hover)
    mute_button.add_theme_stylebox_override("pressed", hover)
    # As wide as its longer word, so the slider keeps its length.
    mute_button.custom_minimum_size.x = _font.get_string_size("Unmute", HORIZONTAL_ALIGNMENT_LEFT, -1, size).x \
        + normal.get_minimum_size().x
    mute_button.pressed.connect(func(): _set_sound(Sound.volume, not Sound.muted))
    box.add_child(mute_button)
    _sync_sound()
    return sound_row


## Moving the slider unmutes — a player turning it up wants to hear it.
func _set_sound(v: float, mute: bool) -> void:
    if not is_equal_approx(v, Sound.volume):
        Sound.set_volume(v)
    if mute != Sound.muted:
        Sound.set_muted(mute)
    _sync_sound()


func _sync_sound() -> void:
    var silent: bool = Sound.muted or Sound.volume <= 0.0
    _sound_icon.text = String.chr(ICON_VOLUME_X if silent else ICON_VOLUME)
    mute_button.text = "Unmute" if Sound.muted else "Mute"
    sound_slider.set_value_no_signal(Sound.volume)


## A row as wide as the menu: a glyph and its words. Choosing it closes the
## menu first, so what it opens is not under it.
func _row(icon: int, text: String, chosen: Callable) -> Button:
    var row := Button.new()
    row.focus_mode = Control.FOCUS_NONE
    row.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    row.add_theme_stylebox_override("normal", _row_box(Color(0, 0, 0, 0)))
    row.add_theme_stylebox_override("hover", _row_box(COLOR_HOVER))
    row.add_theme_stylebox_override("pressed", _row_box(COLOR_HOVER))
    # A Button does not lay out children: this one fills it, and lets every
    # press through to it.
    var box := HBoxContainer.new()
    box.set_anchors_preset(Control.PRESET_FULL_RECT)
    box.offset_left = OrientationGuard.text_size(12)
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    box.add_theme_constant_override("separation", OrientationGuard.text_size(11))
    box.add_child(_label(String.chr(icon), 19, COLOR_DIM, _icon_font))
    box.add_child(_label(text, 18, COLOR_TEXT))
    row.add_child(box)
    row.pressed.connect(func():
        close()
        chosen.call())
    return row


## A row's box: a thin line along its top, set off from the row above.
func _row_box(fill: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = fill
    box.border_color = COLOR_LINE
    box.border_width_top = 1
    box.content_margin_left = OrientationGuard.text_size(12)
    box.content_margin_right = OrientationGuard.text_size(12)
    return box


func _flat(color: Color, radius: int) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = color
    box.set_corner_radius_all(radius)
    return box


func _spacer() -> Control:
    var gap := Control.new()
    gap.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    gap.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return gap


func _label(text: String, size: int, color: Color, font: Font = null) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_font_override("font", font if font != null else _font)
    label.add_theme_font_size_override("font_size", OrientationGuard.text_size(size))
    label.add_theme_color_override("font_color", color)
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return label
