extends Control
## Login screen — shown when the user is not authenticated.
## Provides username/password fields and a login button.

@onready var username_field: LineEdit = $Panel/VBox/UsernameField
@onready var password_field: LineEdit = $Panel/VBox/PasswordField
@onready var login_button: Button = $Panel/VBox/LoginButton
@onready var error_label: Label = $Panel/VBox/ErrorLabel
@onready var loading_label: Label = $Panel/VBox/LoadingLabel
@onready var privacy_link: LinkButton = $Panel/VBox/PrivacyLink
@onready var separator: HSeparator = $Panel/VBox/Separator
@onready var background: ColorRect = $Background
@onready var panel: PanelContainer = $Panel
@onready var title: Label = $Panel/VBox/Title

## Touch layout (LLM-1390), in CSS px of the browser page. The UI is a 1280x720
## design scaled to the window, so on a phone in landscape the desktop box shows
## at about half size: 8 px text, too small to read or tap. On touch the form
## is sized from the real window instead.
const TOUCH_FIELD_CSS := 44.0          # a comfortable finger height
const TOUCH_TEXT_CSS := 17.0
const TOUCH_TITLE_CSS := 22.0
const TOUCH_SMALL_CSS := 14.0
const TOUCH_TOP_CSS := 8.0
const TOUCH_GAP_CSS := 8.0
const TOUCH_PANEL_MAX_CSS := 720.0
const TOUCH_PANEL_WIDTH_SHARE := 0.92
const TOUCH_BUTTON_STRETCH := 0.5

## The username, password and Enter button side by side on touch. The open
## keyboard covers about half of a phone held sideways, so the form sits at the
## top of the screen in one short row that stays above it.
var _form_row: HBoxContainer = null

func _ready() -> void:
    login_button.pressed.connect(_on_login_pressed)
    password_field.text_submitted.connect(func(_text): _on_login_pressed())
    username_field.text_submitted.connect(func(_text): password_field.grab_focus())
    error_label.text = ""
    # The privacy policy, a page of the village's own site, in another tab.
    privacy_link.pressed.connect(func(): OS.shell_open(Auth.api_base + "/privacy"))

    if OrientationGuard.is_touch():
        _build_touch_row()
        _fit_touch_layout()
        get_tree().root.size_changed.connect(_fit_touch_layout)

    # Focus the username field
    username_field.grab_focus()

## Set a message on the error_label (used when re-showing the screen after
## a mid-session 401). Empty string clears it.
func set_message(message: String) -> void:
    error_label.text = message

## Hide just the login form, keep the dark background AND the title-
## panel visible with a "Loading…" subtitle in place of the form
## fields. Used by main.gd's curtain pattern (ZBBS-HOME-210, refined
## ZBBS-HOME-216) so the auth → world-rendered window shows a styled
## period-appropriate splash instead of bare dim. Symmetric show_form
## re-displays the form for the session-expired path. Called instead
## of `visible = false` on the whole control until the world is fully
## populated, at which point main.gd fades the entire login_screen
## out via modulate tween.
func hide_form() -> void:
    username_field.visible = false
    password_field.visible = false
    login_button.visible = false
    error_label.visible = false
    privacy_link.visible = false
    separator.visible = false
    if _form_row != null:
        _form_row.visible = false
    loading_label.visible = true

func show_form() -> void:
    username_field.visible = true
    password_field.visible = true
    login_button.visible = true
    error_label.visible = true
    privacy_link.visible = true
    separator.visible = true
    if _form_row != null:
        _form_row.visible = true
    loading_label.visible = false

## Design px per CSS px. With canvas_items stretch the visible rect is the
## window divided by the stretch scale, and the window is in device px
## (devicePixelRatio times the CSS size).
static func design_px_per_css(window_size: Vector2, visible_size: Vector2, pixel_ratio: float) -> float:
    if window_size.y <= 0.0:
        return 1.0
    return visible_size.y * pixel_ratio / window_size.y

func _build_touch_row() -> void:
    _form_row = HBoxContainer.new()
    _form_row.name = "FormRow"
    var vbox := username_field.get_parent()
    vbox.add_child(_form_row)
    vbox.move_child(_form_row, username_field.get_index())
    for control: Control in [username_field, password_field, login_button]:
        control.reparent(_form_row, false)
        control.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    login_button.size_flags_stretch_ratio = TOUCH_BUTTON_STRETCH
    # Wrapped, so a long message cannot push the panel past the screen edge.
    error_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART

func _fit_touch_layout() -> void:
    # devicePixelRatio on the web; the touch layout only runs there, but a
    # desktop render check gets 1.0 so its window size reads as CSS px.
    var pixel_ratio := DisplayServer.screen_get_scale() if OS.has_feature("web") else 1.0
    var visible_size := get_viewport_rect().size
    var per_css := design_px_per_css(Vector2(get_window().size), visible_size, pixel_ratio)
    # The larger of the phone size and the touch text scale, so a tablet (where
    # a CSS px is about a design px) keeps the text it had.
    var text := maxi(roundi(TOUCH_TEXT_CSS * per_css), OrientationGuard.text_size(16))
    var field_height := TOUCH_FIELD_CSS * per_css
    for field: LineEdit in [username_field, password_field]:
        field.add_theme_font_size_override("font_size", text)
        field.custom_minimum_size.y = field_height
    login_button.add_theme_font_size_override("font_size", maxi(roundi(TOUCH_TEXT_CSS * per_css), OrientationGuard.text_size(18)))
    login_button.custom_minimum_size.y = field_height
    _form_row.add_theme_constant_override("separation", roundi(TOUCH_GAP_CSS * per_css))
    title.add_theme_font_size_override("font_size", maxi(roundi(TOUCH_TITLE_CSS * per_css), OrientationGuard.text_size(28)))
    var small := maxi(roundi(TOUCH_SMALL_CSS * per_css), OrientationGuard.text_size(13))
    error_label.add_theme_font_size_override("font_size", small)
    privacy_link.add_theme_font_size_override("font_size", small)
    loading_label.add_theme_font_size_override("font_size", maxi(roundi(TOUCH_TEXT_CSS * per_css), OrientationGuard.text_size(18)))

    var width := minf(visible_size.x * TOUCH_PANEL_WIDTH_SHARE, TOUCH_PANEL_MAX_CSS * per_css)
    panel.set_anchors_preset(Control.PRESET_CENTER_TOP)
    panel.grow_vertical = Control.GROW_DIRECTION_END
    panel.offset_left = -width / 2.0
    panel.offset_right = width / 2.0
    panel.offset_top = TOUCH_TOP_CSS * per_css
    panel.offset_bottom = panel.offset_top

func _on_login_pressed() -> void:
    var user: String = username_field.text.strip_edges()
    var password: String = password_field.text

    if user == "" or password == "":
        error_label.text = "Username and password required"
        return

    error_label.text = ""
    login_button.disabled = true
    login_button.text = "Logging in..."

    # Listen for auth result
    if not Auth.auth_ready.is_connected(_on_auth_result):
        Auth.auth_ready.connect(_on_auth_result, CONNECT_ONE_SHOT)

    Auth.login(user, password)

func _on_auth_result() -> void:
    login_button.disabled = false
    login_button.text = "Enter"

    if Auth.authenticated:
        # Login succeeded — hide just the form. main.gd keeps the
        # dark Background visible until the world is fully rendered,
        # then fades the whole control out (ZBBS-HOME-210).
        hide_form()
    else:
        error_label.text = "Invalid username or password"
        password_field.text = ""
        password_field.grab_focus()
