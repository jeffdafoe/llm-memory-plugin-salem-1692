class_name FormBox
extends "res://scripts/brown_window.gd"
## A few fields with Save and Cancel. Whoever opens it fills content and reads the fields
## when saved comes. Cancel and Escape leave them as they were; a press beside it does
## nothing, as it would lose what was typed.

signal saved

const LEAST_WIDTH := 360.0

var content: VBoxContainer = null


func _ready() -> void:
    gap = 14
    super()
    layer = 5 # above the editor and the top bar, below the login


func _build_contents() -> void:
    title_label = _words("", 20, COLOR_TITLE, LEAST_WIDTH)
    _column.add_child(title_label)
    content = VBoxContainer.new()
    content.add_theme_constant_override("separation", 8)
    _fit_with(content)
    _column.add_child(content)
    var row := _button_row()
    row.add_child(_button(_on_save, "Save", true))
    row.add_child(_button(close, "Cancel"))
    _column.add_child(row)


func open(title: String) -> void:
    title_label.text = title
    _come_up()


func _pressed_beside() -> void:
    pass


func _on_save() -> void:
    if not visible:
        return
    # A number that is typed and not yet entered counts too.
    for number in content.find_children("*", "SpinBox", true, false):
        number.apply()
    saved.emit()
    close()
