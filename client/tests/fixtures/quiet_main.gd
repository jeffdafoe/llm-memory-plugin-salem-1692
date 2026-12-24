extends "res://scripts/main.gd"
## The main script in a tree, without its start. Looking closely is written down
## (`looked`) and not asked of the server.

var looked: Array = []

func _ready() -> void:
    set_process(false)
    set_process_input(false)

func _open_look(id: String) -> void:
    looked.append(id)
