extends CanvasLayer

## What every window over the village does, whatever it looks like: the dark behind it, a
## press beside it, Escape, who has the keyboard, and its place on the screen. It draws
## nothing itself. brown_window.gd is the frame of the brown popups, parchment_window.gd
## that of the dialogs on parchment.
##
## A window builds what is on its sheet in _build_contents, opens with _come_up, and tells
## main.gd with opened and closed, which holds the village back meanwhile.

signal opened
signal closed

## Every window over the village, also those that are not built on this file: main.gd puts
## them in. Two can be open at a time, as the Pay box and a door can open by themselves.
const MODALS := "modal_windows"

const SCREEN_MARGIN := 12.0
## A finger's height upright, where a design px is smaller.
const UPRIGHT_TAP := 80.0

## The room between the things on the sheet, in px. A window can set it before super() in
## its _ready.
var gap := 6

var sheet: PanelContainer = null
var _root: Control = null
var _column: VBoxContainer = null
## The share of the screen's height at the bottom that the window leaves free.
var _keys_share := 0.0
## The field that had the keyboard when the window came, on a desktop.
var _typing_in: Control = null
## Escape went down on the window and is not up yet.
var _escape_held := false


func _ready() -> void:
    layer = 4
    add_to_group(MODALS)
    add_to_group("dialog_windows") # for a logout: main.gd calls reset on them all
    _build_ui()
    visible = false
    get_viewport().size_changed.connect(_on_resized)


# --- what each window has of its own ---

## Adds everything that is on the sheet to _column.
func _build_contents() -> void:
    pass


## Escape: to the page before this one, or away.
func back() -> void:
    close()


## A press beside the sheet.
func _pressed_beside() -> void:
    close()


## The part that gets lower, and scrolls, when the screen is too low for the whole window,
## or null; and its height when there is room.
func _low_part() -> Control:
    return null


func _low_part_height() -> float:
    return 0.0


# --- building it ---

func _build_ui() -> void:
    _root = Control.new()
    _root.set_anchors_preset(Control.PRESET_FULL_RECT)
    _root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(_root)
    var dim := ColorRect.new()
    dim.color = Color(0, 0, 0, 0.45)
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    dim.gui_input.connect(_on_backdrop_input)
    _root.add_child(dim)
    var center := CenterContainer.new()
    center.name = "Center"
    center.set_anchors_preset(Control.PRESET_FULL_RECT)
    center.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(center)
    sheet = PanelContainer.new()
    center.add_child(sheet)
    _column = VBoxContainer.new()
    _column.add_theme_constant_override("separation", gap)
    sheet.add_child(_column)
    _build_contents()


func _on_backdrop_input(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        _pressed_beside()


## Greek and Cyrillic names, which the village's fonts do not have.
static func _with_fallback(font: Font) -> Font:
    var out := FontVariation.new()
    out.base_font = font
    out.fallbacks = [ThemeDB.fallback_font]
    return out


# --- open and close ---

func _come_up() -> void:
    if visible:
        return
    visible = true
    # Else what the player types goes, unseen, into the talk box under the window.
    if not _covered():
        _typing_in = get_viewport().gui_get_focus_owner()
        if _typing_in != null:
            _typing_in.release_focus()
    opened.emit()


func close() -> void:
    if not visible:
        return
    visible = false
    # Not on a touch screen: there the focus would raise the keyboard. Nor while another
    # window is open: it may have the keyboard, or lie over the field.
    if _others().is_empty() and is_instance_valid(_typing_in) and _typing_in.is_visible_in_tree() and not OrientationGuard.is_touch():
        _typing_in.grab_focus()
    _typing_in = null
    closed.emit()


## Logout: the login form has the keyboard now.
func reset() -> void:
    _typing_in = null
    close()


func is_open() -> bool:
    return visible


## Is a key that is pressed now meant for this window?
func _takes_keys() -> bool:
    return not _covered()


## Another window lies over this one: the keys are for that. Of two on the same layer the
## later one in the tree is drawn on top.
func _covered() -> bool:
    return _others().any(func(other: CanvasLayer) -> bool:
        return other.layer > layer or (other.layer == layer and other.is_greater_than(self)))


## The other windows that are open.
func _others() -> Array:
    return get_tree().get_nodes_in_group(MODALS).filter(func(other: CanvasLayer) -> bool: return other != self and other.visible)


## _input, not _unhandled_input: a stall's window under this one closes on Escape
## too, and would be asked first.
func _input(event: InputEvent) -> void:
    if not event is InputEventKey or event.keycode != KEY_ESCAPE:
        return
    if event.pressed and not event.echo:
        _escape_held = visible and _takes_keys()
    # The rest of a press that began here stays here, though it closed the window.
    if not _escape_held:
        return
    get_viewport().set_input_as_handled()
    if not event.pressed:
        _escape_held = false
    elif not event.echo:
        back()


# --- sizes ---

func _px(design: int) -> int:
    return OrientationGuard.text_size(design)


func _tap() -> float:
    return UPRIGHT_TAP if OrientationGuard.is_upright() else PeriodTheme.TAP_H


## The screen was turned or resized.
func _on_resized() -> void:
    if visible:
        _fit()


## In the middle of the room under the top bar.
func _fit() -> void:
    var center: Control = _root.get_node("Center")
    center.offset_top = OrientationGuard.top_bar_height()
    center.anchor_bottom = 1.0 - _keys_share
    _fit_height.call_deferred()


## The height of wrapped words is known only once they are laid out: the window fits itself
## to the screen again then.
func _fit_with(part: Control) -> void:
    part.minimum_size_changed.connect(func() -> void: _fit_height.call_deferred())


## The window is as tall as what is on it, until the screen is full. Then one part gives way.
func _fit_height() -> void:
    if not visible:
        return
    var part := _low_part()
    if part != null:
        var others := sheet.get_combined_minimum_size().y - part.get_combined_minimum_size().y
        var room := get_viewport().get_visible_rect().size.y * (1.0 - _keys_share) - OrientationGuard.top_bar_height() - 2.0 * SCREEN_MARGIN - others
        part.custom_minimum_size.y = maxf(minf(_low_part_height(), room), _px(40))
    # Wrapped words that have just come are very high until they are laid out. The sheet and
    # the container round it grow with them, and do not get smaller again by themselves. An
    # offset that is set makes the container take its size from its anchors again.
    var center: Container = sheet.get_parent()
    center.offset_bottom = 1.0
    center.offset_bottom = 0.0
    center.queue_sort()
