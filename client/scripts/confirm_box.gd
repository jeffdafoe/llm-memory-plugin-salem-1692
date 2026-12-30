class_name ConfirmBox
extends "res://scripts/brown_window.gd"
## A question with two buttons, for something that cannot be undone: "Remove the whole
## field…?". Only the first button does it: Escape and a press beside the box are a no.

const TEXT_WIDTH := 400.0

var _label: Label = null
var _yes: Button = null
## What the first button does.
var _act := Callable()


func _ready() -> void:
    gap = 18
    super()
    layer = 5 # above the editor and the top bar, below the login


func _build_contents() -> void:
    _label = _words("", 18, COLOR_TEXT, TEXT_WIDTH)
    _column.add_child(_label)
    var row := _button_row()
    _yes = _button(_on_yes, "", true)
    row.add_child(_yes)
    row.add_child(_button(close, "Keep it"))
    _column.add_child(row)


## act is called when the player presses the button with these words.
func ask(question: String, yes: String, act: Callable) -> void:
    _label.text = question
    _yes.text = yes
    _act = act
    _come_up()


func _on_yes() -> void:
    if not visible:
        return
    var act := _act
    close()
    act.call()
