class_name ConfirmBox
extends CanvasLayer
## A question with two buttons in the look of the game (PeriodTheme), for something that
## cannot be undone: "Remove the whole field…?". Modal while it is open: the shade stops the
## clicks, and one beside the box is a no. So is Escape.

## The first button was pressed.
signal confirmed

const PAD_X := 24
const PAD_Y := 20
const TEXT_WIDTH := 400.0
const BUTTON_MIN_WIDTH := 130.0

var _label: Label = null
var _yes: Button = null


func _ready() -> void:
    layer = 5 # above the editor and the top bar, below the login
    visible = false
    var font: Font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")

    var shade := ColorRect.new()
    shade.color = Color(0, 0, 0, 0.35)
    shade.set_anchors_preset(Control.PRESET_FULL_RECT)
    shade.gui_input.connect(func(event: InputEvent) -> void:
        if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
            hide())
    add_child(shade)

    var center := CenterContainer.new()
    center.set_anchors_preset(Control.PRESET_FULL_RECT)
    center.mouse_filter = Control.MOUSE_FILTER_IGNORE
    add_child(center)
    var frame := PanelContainer.new()
    frame.theme = PeriodTheme.build(font, OrientationGuard.text_size(18))
    center.add_child(frame)
    var pad := MarginContainer.new()
    for side in ["margin_left", "margin_right"]:
        pad.add_theme_constant_override(side, PAD_X)
    for side in ["margin_top", "margin_bottom"]:
        pad.add_theme_constant_override(side, PAD_Y)
    frame.add_child(pad)
    var box := VBoxContainer.new()
    box.add_theme_constant_override("separation", 18)
    pad.add_child(box)
    _label = Label.new()
    _label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    _label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    _label.custom_minimum_size.x = TEXT_WIDTH
    box.add_child(_label)

    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", 16)
    box.add_child(row)
    var button_size := OrientationGuard.text_size(PeriodTheme.BUTTON_TEXT)
    _yes = PeriodTheme.button("", button_size)
    PeriodTheme.make_primary(_yes)
    _yes.pressed.connect(func() -> void:
        hide()
        confirmed.emit())
    var no := PeriodTheme.button("Keep it", button_size)
    no.pressed.connect(hide)
    for button in [_yes, no]:
        button.custom_minimum_size.x = BUTTON_MIN_WIDTH
        button.focus_mode = Control.FOCUS_NONE # no key answers yes
        row.add_child(button)


func ask(question: String, yes: String) -> void:
    _label.text = question
    _yes.text = yes
    show()


func _input(event: InputEvent) -> void:
    if visible and event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
        hide()
        get_viewport().set_input_as_handled()
