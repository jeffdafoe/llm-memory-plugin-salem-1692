extends BaseButton

## A switch for on and off in the brown windows.

const WIDTH := 46.0
const HEIGHT := 24.0


func _init() -> void:
    toggle_mode = true
    focus_mode = Control.FOCUS_NONE
    # A drag that begins on it scrolls the list.
    mouse_filter = Control.MOUSE_FILTER_PASS
    mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND


func _draw() -> void:
    var k := minf(size.x / WIDTH, 2.0)
    var pill := Rect2(0.0, (size.y - HEIGHT * k) / 2.0, WIDTH * k, HEIGHT * k)
    var box := StyleBoxFlat.new()
    box.set_corner_radius_all(roundi(pill.size.y / 2.0))
    box.set_border_width_all(1)
    box.bg_color = Color(0.48, 0.33, 0.15) if button_pressed else Color(0.20, 0.14, 0.08)
    box.border_color = Color(0.78, 0.60, 0.33) if button_pressed or is_hovered() else Color(0.42, 0.32, 0.19)
    draw_style_box(box, pill)
    var r := pill.size.y / 2.0 - 4.0 * k
    var x := pill.end.x - pill.size.y / 2.0 if button_pressed else pill.position.x + pill.size.y / 2.0
    var knob := Color(1.0, 0.95, 0.85) if button_pressed else Color(0.68, 0.58, 0.43)
    if disabled:
        knob.a = 0.5
    draw_circle(Vector2(x, pill.get_center().y), r, knob, true, -1.0, true)
