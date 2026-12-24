extends "res://scripts/main.gd"
## The main script in a tree, without its start. Looking closely is written down
## (`looked`) and not asked of the server. So is asking for the player again
## (`refetches`).

var looked: Array = []
var refetches := 0

func _ready() -> void:
    set_process(false)
    set_process_input(false)

func _open_look(id: String) -> void:
    looked.append(id)

func _bootstrap_pc_refetch() -> void:
    refetches += 1
