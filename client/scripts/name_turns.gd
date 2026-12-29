extends Button

## Lies on the game's name in the top bar. While something is new in "For your
## attention" (LLM-1642), its picture and the name take turns there, in sequence:
## the name, the first picture, the next one, and the name again. A press opens
## the list, whichever shows. With nothing new the name stands still and this is
## away, clock and all.

const Art := preload("res://scripts/attention_art.gd")

## How long each one has, in seconds, the change included.
const SLOT := 1.44
## The change from one to the next, as a share of a slot.
const CHANGE := 0.3
## A picture grows from the first of these to the second as it comes.
const SMALL := 0.85
const LARGE := 1.10
## A picture's long side as a share of the bar's height.
const SHARE := 1.05

var _name: Label = null
var _kinds: Array = []
var _icons: Array[Node2D] = []
var _time := 0.0


## name_label is the name that this lies on. left and right: how far the place to
## press goes past it.
func lie_on(name_label: Label, left: float, right: float) -> void:
    _name = name_label
    focus_mode = Control.FOCUS_NONE
    mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
    tooltip_text = "For your attention"
    for state in ["normal", "hover", "pressed", "disabled", "focus"]:
        add_theme_stylebox_override(state, StyleBoxEmpty.new())
    # As high as the bar, for a finger; the words stay in its middle.
    name_label.size_flags_vertical = Control.SIZE_FILL
    name_label.add_child(self)
    set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
    offset_left = -left
    offset_right = right
    name_label.resized.connect(_place)
    _stop()


## The kinds that have something new, in their order; [] for none.
func set_kinds(kinds: Array) -> void:
    if kinds == _kinds:
        return
    _kinds = kinds.duplicate()
    for icon in _icons:
        icon.free()
    _icons = []
    if kinds.is_empty():
        _stop()
        return
    # Kinds that share a picture share its turn.
    var there: Array = []
    for kind in kinds:
        var picture := Art.picture(str(kind))
        if not there.has(picture):
            there.append(picture)
            _icons.append(_icon(str(kind)))
    if not visible:
        # In the middle of the name's turn, as it stands there now.
        _time = SLOT * 0.5
    visible = true
    set_process(true)
    _place()


func _stop() -> void:
    visible = false
    set_process(false)
    _name.self_modulate.a = 1.0


func _icon(kind: String) -> Node2D:
    var icon := Node2D.new()
    icon.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    var glow := Sprite2D.new()
    glow.texture = Art.glow(kind)
    var light := CanvasItemMaterial.new()
    light.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    glow.material = light
    icon.add_child(glow)
    var picture := Sprite2D.new()
    picture.texture = Art.picture(kind)
    icon.add_child(picture)
    add_child(icon)
    return icon


## In the middle of the name, not of the place to press.
func _place() -> void:
    for icon in _icons:
        icon.position = _name.size * 0.5 - Vector2(offset_left, 0.0)
    pose(_time)


func _process(delta: float) -> void:
    pose(fposmod(_time + delta, round_seconds()))


## One whole round, in seconds.
func round_seconds() -> float:
    return SLOT * (_icons.size() + 1)


## Go to t seconds into a round. The name comes first.
func pose(t: float) -> void:
    _time = t
    if _icons.is_empty():
        return
    # The name's own colour fades and not its children: self_modulate.
    _name.self_modulate.a = shown(0, t)
    var bar_height: float = OrientationGuard.top_bar_height()
    for i in _icons.size():
        var there := shown(i + 1, t)
        _icons[i].visible = there > 0.0
        _icons[i].modulate.a = there
        _icons[i].scale = Vector2.ONE * (bar_height * SHARE / Art.LONG * lerpf(SMALL, LARGE, there))


## How much of number `which` is there: 1 in the middle of its turn, 0 in the others'.
func shown(which: int, t: float) -> float:
    var count := _icons.size() + 1
    var away := absf(fposmod(t / SLOT, count) - (which + 0.5))
    away = minf(away, count - away)
    return 1.0 - smoothstep(0.5 - CHANGE / 2.0, 0.5 + CHANGE / 2.0, away)
