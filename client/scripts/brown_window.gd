extends "res://scripts/dialog_window.gd"

## The frame of the generic brown popups: a question, a few words with buttons.
## What is the same for all of them is here, in dialog_window.gd under it (what a window
## does) and in PeriodTheme (the look), and nowhere else: the frame, the buttons,
## the dark behind it, Escape, who has the keyboard, and the place on the screen.
##
## What is on the sheet is the window's own. It builds that in _build_contents, from the
## parts here that fit (_words, _button_row, _button) and from its own.
##
## A window with a form of its own does not have to be on it, such as a game (mending, the
## camp fire, the night watch), the Pay box or the wardrobe.

const FONT := preload("res://assets/fonts/IMFellEnglish-Regular.ttf")

const COLOR_TITLE := Color(0.95, 0.82, 0.58)
const COLOR_TEXT := PeriodTheme.COLOR_TEXT
const BUTTON_WIDTH := 132.0

## The room from the edge of the sheet to what is on it, its line included (left, top,
## right, bottom). A window can set it before super() in its _ready.
var pads := Vector4(20, 16, 20, 16)

var title_label: Label = null
var _font: Font = null


func _build_ui() -> void:
    _font = _with_fallback(FONT)
    super()
    sheet.theme = PeriodTheme.build(_font, _px(16))
    var frame: StyleBox = sheet.theme.get_stylebox("panel", "PanelContainer")
    frame.content_margin_left = pads.x
    frame.content_margin_top = pads.y
    frame.content_margin_right = pads.z
    frame.content_margin_bottom = pads.w


func _come_up() -> void:
    super()
    _fit()


# --- parts for the sheet ---

## Words in the middle, in as many lines as they need. wide is the least width, in px.
func _words(text: String, size: int, color := COLOR_TEXT, wide := 280.0) -> Label:
    var words := Label.new()
    words.text = text
    words.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    words.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    words.add_theme_font_size_override("font_size", _px(size))
    words.add_theme_color_override("font_color", color)
    words.custom_minimum_size.x = wide
    _fit_with(words)
    return words


## The row at the foot that holds the buttons.
func _button_row() -> HBoxContainer:
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", 12)
    return row


## Every button at the foot of a brown popup is made here. main: the one that does what
## the popup asks.
func _button(act: Callable, text := "", main := false) -> Button:
    var button := PeriodTheme.button(text, _px(PeriodTheme.BUTTON_TEXT))
    button.custom_minimum_size.x = BUTTON_WIDTH
    if main:
        PeriodTheme.make_primary(button)
    button.pressed.connect(act)
    return button
