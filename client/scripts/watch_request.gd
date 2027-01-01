extends "res://scripts/brown_window.gd"
## What a player reads at the foot of the watch hut by the corn (LLM-1623): somebody is wanted
## to keep watch. Yes (accepted) has main.gd let them climb up, where the night watch begins;
## the rest puts it away.

const ASKED := "Whoever has the time is asked to keep watch here. The animals of the woods are after the corn."
const ASKED_BY := "%s asks whoever has the time to keep watch here. The animals of the woods are after the corn."
const PAY := "The town pays for your first watch of the day, up to 12 coins."
const WAITING := "You left your watch. The animals are waiting for you to come back."

signal accepted(hut_id: String)

var hut_id := ""

var words_label: Label = null
var watch_button: Button = null
var leave_button: Button = null


func _ready() -> void:
    gap = 12
    super()


func _build_contents() -> void:
    title_label = _words("The Watch Hut", 20, COLOR_TITLE)
    _column.add_child(title_label)
    words_label = _words("", 16, COLOR_TEXT, 320.0)
    _column.add_child(words_label)
    var row := _button_row()
    watch_button = _button(_on_watch_pressed, "Climb up", true)
    leave_button = _button(close, "Not now")
    row.add_child(watch_button)
    row.add_child(leave_button)
    _column.add_child(row)


## hut: its object id. farmer: whose corn it is, "" when nobody's. waiting: the player left a watch that goes on.
func open(hut: String, farmer: String, waiting: bool) -> void:
    hut_id = hut
    words_label.text = WAITING if waiting else (ASKED if farmer == "" else ASKED_BY % farmer)
    # On a phone there is no game, and no pay for the watch without it.
    if not waiting and not OrientationGuard.is_phone():
        words_label.text += "\n\n" + PAY
    _come_up()


func _on_watch_pressed() -> void:
    close()
    accepted.emit(hut_id)
