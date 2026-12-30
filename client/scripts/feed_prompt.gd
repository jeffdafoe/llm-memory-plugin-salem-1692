extends "res://scripts/brown_window.gd"
## Feed prompt (LLM-797). A player holding the feed clicks a milking animal and
## is asked "Feed Cow 2 some sage?". Yes feeds her (main.gd posts /pc/feed, after
## walking over if she is not beside the player); No closes it.
##
## The engine owns every rule (she gives milk, she is not fed already, the player
## holds the feed and stands beside her); a refusal comes back as a toast.

signal accepted(animal_id: String)

var _label: Label = null
var _animal_id := ""


func _ready() -> void:
    gap = 18
    super()


func _build_contents() -> void:
    _label = _words("", 18)
    _column.add_child(_label)
    var row := _button_row()
    row.add_child(_button(_on_yes, "Feed her", true))
    row.add_child(_button(close, "Not now"))
    _column.add_child(row)


## Ask the player whether to feed this animal.
func open(animal_id: String, animal_name: String, feed_label: String) -> void:
    _animal_id = animal_id
    _label.text = prompt_text(animal_name, feed_label)
    _come_up()


## "Feed Cow 2 some sage?" — the question the prompt asks.
static func prompt_text(animal_name: String, feed_label: String) -> String:
    var who := animal_name if animal_name != "" else "the cow"
    return "Feed %s some %s?" % [who, feed_label]


func _on_yes() -> void:
    if not visible:
        return
    var id := _animal_id
    close()
    accepted.emit(id)
