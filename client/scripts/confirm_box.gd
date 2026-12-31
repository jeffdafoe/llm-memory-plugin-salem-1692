class_name ConfirmBox
extends "res://scripts/brown_window.gd"
## A question with two buttons: "Remove the whole field…?" before something that cannot
## be undone, or one that the village puts to the player, "Would you like to join?".
## Only the first button does it: Escape and a press beside the box are a no.

const TEXT_WIDTH := 400.0

var _label: Label = null
var _yes: Button = null
var _no: Button = null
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
    _no = _button(close)
    row.add_child(_no)
    _column.add_child(row)


## act is called when the player presses the button with these words.
## no is what the other one says, when nothing is to be kept.
func ask(question: String, yes: String, act: Callable, no := "Keep it") -> void:
    _label.text = question
    _yes.text = yes
    _no.text = no
    _act = act
    _come_up()


func _on_yes() -> void:
    if not visible:
        return
    var act := _act
    close()
    act.call()
