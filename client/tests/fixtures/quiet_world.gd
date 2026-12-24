extends "res://scripts/world.gd"
## The world in a tree, without its start: that asks the server for the village.

func _ready() -> void:
    set_process(false)
    set_process_input(false)
