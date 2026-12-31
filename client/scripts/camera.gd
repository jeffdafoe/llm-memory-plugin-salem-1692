extends Camera2D
## Camera with pan (left/middle-click drag or touch drag) and zoom (scroll wheel or pinch).
## Clamped to the map bounds so grey void is never visible.
## Keeps the player's character in view on their walks (_follow_pc).
##
## When editor_active is true, left-click pan is disabled (editor owns left-click).
## Middle-click pan always works regardless of editor state.

# Zoom limits
## Minimum zoom floor. Loaded from /api/village/world at startup and
## reapplied on the zoom_settings_changed broadcast so admins can retune
## the floor without a client restart.
var ZOOM_MIN: float = 0.3
## Maximum zoom-in. Capped low because the map is pixel art — past ~3x a
## 32px tile blows up into a handful of giant blocks.
const ZOOM_MAX: float = 3.0
const ZOOM_STEP: float = 0.1

## Called from world.gd after the world config is loaded (and from the
## zoom_settings_changed WS handler) with the floor appropriate for the
## viewing user. When the camera is parked at the zoomed-out extreme, the
## view follows a retuned floor both ways so the change is immediately
## visible: a tighter floor snaps the view in, a looser floor pulls it out.
## A camera sitting at an interior zoom is left where the user put it.
func set_zoom_floor(value: float) -> void:
    if value <= 0:
        return
    # A misconfigured floor above the zoom-in cap would invert the valid zoom
    # interval (ZOOM_MIN > ZOOM_MAX); clamp so the hand-tuned floor can never
    # cross it (e.g. an admin typing 6 instead of 0.6).
    value = minf(value, ZOOM_MAX)
    # Captured before ZOOM_MIN changes: true when the camera is already as
    # far out as the old floor allowed. Without this, lowering the floor only
    # unlocks range for the next scroll — the parked-at-floor camera doesn't
    # move, so a loosened floor reads as "did nothing."
    var at_floor: bool = zoom.x <= ZOOM_MIN + 0.0001
    ZOOM_MIN = value
    if zoom.x < ZOOM_MIN or at_floor:
        zoom = Vector2(ZOOM_MIN, ZOOM_MIN)
        _clamp_position()

const ViewFollow := preload("res://scripts/view_follow.gd")
## A press that moves this far on the screen is a drag, and no tap to walk.
## main.gd's tap to walk goes by the same length.
const DRAG_START: float = 10.0
## On a walk the view stands still until he comes this near to the edge of the
## screen's free part, a share of its shorter side. Then it glides to him once. A
## view that moves with every step judders (LLM-1591).
const NEAR_EDGE: float = 0.2
const RECENTRE_SECONDS: float = 0.7
## The player's character as drawn on the map, or null (set by Main).
var find_pc: Callable = func() -> Node2D: return null
## The talk panel, which covers the lower part of the view while it shows.
var talk_sheet: Control = null
var _view_follow := ViewFollow.new()

# Map bounds in world coordinates (set by Main after terrain is built)
var map_bounds: Rect2 = Rect2(0, 0, 2304, 1664)  # 72*32, 52*32

## The edge the view may reach, row by row and column by column, from
## village_edge.gd's limits (LLM-1564). Empty: map_bounds is the edge.
var view_limits: Dictionary = {}:
    set(value):
        view_limits = value
        if is_inside_tree():
            _clamp_position()
## The edge the view keeps to at one height is the furthest out of the rows
## within this share of half a view of its middle...
const LIMIT_BAND := 0.35
## ...and further rows count too, but give way by this much for each pixel away.
## So the view slides along the outline without a jump, and every tile inside
## it can still be brought into view.
const LIMIT_SLOPE := 1.6

# When true, left-click is reserved for the editor — only middle/right-click pans.
# Exception: if the editor didn't consume the left-click (empty space hit),
# the editor_ref.left_click_used flag will be false and we allow panning.
# The editor has the whole map to work on, up to map_bounds.
var editor_active: bool = false:
    set(value):
        editor_active = value
        if value:
            _stop_glide()
        if is_inside_tree():
            _clamp_position()

# Reference to the editor node — set by main.gd so camera can check left_click_used
var editor_ref: CanvasLayer = null

# Registered UI panels — _is_over_ui consults this list before declaring
# a wheel/pan event "in world." Any UI Control that wants to eat input
# (the editor sidebar, the talk panel sheet, future floating windows)
# calls register_ui_panel(self) on _ready and unregister_ui_panel(self)
# on tree_exiting. The camera doesn't need to know about each panel by
# name — drop a panel in, register it, done.
#
# Each entry is a Control whose get_global_rect() defines the input-eating
# zone. Visibility is checked via is_visible_in_tree() so a hidden panel
# doesn't keep blocking input.
var ui_panels: Array[Control] = []

# Subset of ui_panels that also affect the map clamp + auto-shift the
# camera so their occluded area doesn't permanently hide map content.
# A panel registered with participates_in_clamp=true:
#   - Relaxes _clamp_position bounds by the panel's coverage so the
#     camera can shift far enough that the far map edge isn't hidden.
#   - On open/close (and on resize), the camera position auto-shifts
#     so the visible (panel-excluded) center stays at the same world
#     point the user was looking at — opening the editor sidebar
#     "slides" the world out from under the panel rather than hiding
#     the leftmost map content.
# Edge-anchored panels only — full-screen overlays (modal blockers,
# the talk panel's full-rect input shield) shouldn't participate, and
# stay registered as ui_panels-only for input gating.
var clamp_panels: Array[Control] = []
# Last seen panel insets (left, right, top, bottom) in screen pixels.
# Tracked so _process can detect a panel toggle / resize and shift the
# camera by the delta on that frame only — steady-state has insets
# matching _last_clamp_insets so no further shift fires.
var _last_clamp_insets: Vector4 = Vector4.ZERO

# When true, a modal overlay is open — don't zoom on scroll
var modal_open: bool = false

# Pan state
var _panning: bool = false
var _pan_start: Vector2 = Vector2.ZERO
## Where the press that pans landed, and whether it has become a drag. The drag
## counts until _follow_pc has seen it, also when it is over by then.
var _press_at: Vector2 = Vector2.ZERO
var _dragged: bool = false

## Two-finger pinch on a touch screen (LLM-704). Godot's web build delivers a
## touch pinch as two InputEventScreenDrag streams, never as the trackpad's
## InputEventMagnifyGesture, so the camera follows the fingers itself.
var _touches: Dictionary = {}  # finger index -> screen position
## A finger that landed on a panel does not pan until it lifts (LLM-1644): one that
## slides from the menu's sound slider onto the map.
var _from_ui: Dictionary = {}  # finger index -> whether it landed on a panel
## The span and the midpoint of the pinch that the view shows now.
var _pinch_span: float = 0.0
var _pinch_center: Vector2 = Vector2.ZERO
## A pinching finger moved since the view last followed (see _follow_pinch).
var _pinch_moved: bool = false
## The view's span trails the fingers' span by up to this many screen pixels,
## so trembling fingers do not zoom in and out.
const PINCH_SLACK: float = 6.0
## Fingers closer than this count as this far apart: at a tiny span, a pixel of
## movement would be a large share of it.
const PINCH_MIN_SPAN: float = 40.0
## True from the moment a second finger lands until the next first finger
## lands, so main.gd never reads a finger that took part in a pinch as a tap.
var touch_gesture_was_pinch: bool = false

## Register a UI panel. Wheel/pan events whose pointer position falls
## inside the panel's global rect (and whose panel is visible in tree)
## are treated as UI input, not world input — _is_over_ui returns true,
## the camera steps aside, and the panel's own controls handle the event.
##
## participates_in_clamp=true also enrolls the panel in clamp-relax +
## auto-shift so opening it slides the world out from under the panel.
## Use only for edge-anchored sidebars (the editor panel); leave false
## for input-shield-only overlays (talk panel sheet, modal blockers).
##
## Idempotent — registering the same panel twice is a no-op.
func register_ui_panel(panel: Control, participates_in_clamp: bool = false) -> void:
    if panel == null:
        return
    if not (panel in ui_panels):
        ui_panels.append(panel)
    if participates_in_clamp and not (panel in clamp_panels):
        clamp_panels.append(panel)


## Unregister a UI panel. Safe to call even if the panel was never
## registered (no-op). Typically called from a panel's tree_exiting
## signal so a freed panel doesn't leave a dangling Control reference.
func unregister_ui_panel(panel: Control) -> void:
    ui_panels.erase(panel)
    clamp_panels.erase(panel)


## Compute the screen-pixel insets contributed by visible clamp_panels —
## one scalar per edge (left, right, top, bottom). A panel anchored to
## an edge contributes its width (left/right) or height (top/bottom)
## to that edge's inset. Multiple panels stacked on the same edge sum
## to the maximum (panels overlap rather than tile, so max is right).
##
## Edge classification: a panel is treated as side-anchored (left/right)
## when it's taller than wide, and top/bottom-anchored when it's wider
## than tall. The dominant axis defines the anchor direction; the other
## axis's edge touches are incidental and ignored. Without this split,
## the editor sidebar (240 px wide × full play-area height) was being
## classified as a bottom-edge panel because its rect reached viewport.y,
## which caused _process to shift the camera vertically on toggle.
func _clamp_panel_insets() -> Vector4:
    var insets := Vector4.ZERO
    var viewport_size: Vector2 = get_viewport_rect().size
    for panel in clamp_panels:
        if not is_instance_valid(panel):
            continue
        if not panel.is_visible_in_tree():
            continue
        var r: Rect2 = panel.get_global_rect()
        if r.size.y > r.size.x:
            # Tall — side panel
            if r.position.x <= 1.0:
                insets.x = maxf(insets.x, r.size.x)
            if r.end.x >= viewport_size.x - 1.0:
                insets.y = maxf(insets.y, r.size.x)
        else:
            # Wide — top/bottom bar
            if r.position.y <= _top_bar_height() + 1.0:
                insets.z = maxf(insets.z, r.size.y)
            if r.end.y >= viewport_size.y - 1.0:
                insets.w = maxf(insets.w, r.size.y)
    return insets


## Per-frame check for clamp-panel inset changes. On a left-panel open
## (or grow), shift the camera left only when the map's leftmost column
## is currently visible AND would now be hidden behind the panel — i.e.
## the panel's screen coverage actually occludes the map's left edge.
## In any other case (camera already past the map edge, panel covering
## interior content), the camera stays put.
##
## Closing case is automatic: when insets shrink, _clamp_position
## tightens the bounds and pulls a relaxed-zone camera back inside.
##
## Right/top/bottom panels: no clamp-panel registers on those edges
## today, so no auto-shift logic for them. The framework's still
## generic — _clamp_panel_insets and _clamp_position handle non-left
## edges in their bound math; only the open-time auto-shift is
## left-only. Add symmetric branches here when a future panel needs
## them.
func _process(_delta: float) -> void:
    _follow_pinch()
    _heed_clamp_panels()
    _follow_pc()

func _heed_clamp_panels() -> void:
    var current := _clamp_panel_insets()
    if current == _last_clamp_insets:
        return
    var viewport_size: Vector2 = get_viewport_rect().size
    if current.x > _last_clamp_insets.x:
        var left: float = _limits_across("west", "east", position.y, viewport_size.y / (2.0 * zoom.y)).x
        var screen_x_map_left: float = (left - position.x) * zoom.x + viewport_size.x / 2.0
        if screen_x_map_left >= 0.0 and screen_x_map_left < current.x:
            position.x -= (current.x - screen_x_map_left) / zoom.x
    _last_clamp_insets = current
    _clamp_position()


## Returns true if the screen position is over UI input the camera
## should not steal — checks the top bar (hardcoded constant; always
## present) plus every registered ui_panel that's currently visible.
##
## Panels self-register via register_ui_panel(self); the editor sidebar
## and talk panel both go through that. Adding a new panel requires no
## camera changes.
func _top_bar_height() -> float:
    return OrientationGuard.top_bar_height()

func _is_over_ui(pos: Vector2) -> bool:
    if pos.y < _top_bar_height():
        return true
    for panel in ui_panels:
        if not is_instance_valid(panel):
            continue
        if not panel.is_visible_in_tree():
            continue
        if panel.get_global_rect().has_point(pos):
            return true
    return false

## Whether the press at pos, which _input reads now, is for the UI and not for the
## village. main.gd asks it before a walk, editor.gd before it takes the press.
func ui_takes_press(pos: Vector2) -> bool:
    return _is_over_ui(pos) or gui_stops_press(get_viewport())

## Whether the press that _input reads now lands on a control that stops the
## mouse, also one that nobody registered with the camera (LLM-828). Godot sets
## the hovered control from each mouse event before _input, one made from a touch
## too. A box that passes the mouse on (the default of a container) does not stop
## the press by itself, but a control around it may. The way up is the one Godot
## takes: through 2D nodes between the controls, and never past a top-level item.
static func gui_stops_press(viewport: Viewport) -> bool:
    var item: CanvasItem = viewport.gui_get_hovered_control() if viewport != null else null
    while item != null:
        if item is Control and item.get_mouse_filter_with_override() == Control.MOUSE_FILTER_STOP:
            return true
        item = null if item.top_level else item.get_parent() as CanvasItem
    return false

## All camera input runs in _input so it works even when editor UI Controls
## (ScrollContainer, PanelContainer) would otherwise consume events in
## _unhandled_input. A position check skips clicks on the UI panel area.
func _input(event: InputEvent) -> void:
    # Finger bookkeeping runs even under a modal: a finger lifted while one is
    # open must not stay recorded as down and make the next drag a "pinch".
    if event is InputEventScreenTouch:
        var pair := _pinch_fingers()
        if event.index in pair:
            _follow_pinch()
        if event.pressed:
            if _touches.is_empty():
                touch_gesture_was_pinch = false
            _touches[event.index] = event.position
            _from_ui[event.index] = _is_over_ui(event.position)
            if _touches.size() >= 2:
                touch_gesture_was_pinch = true
        else:
            _touches.erase(event.index)
        # A third finger that lands or lifts leaves the pinch alone.
        if event.index in pair or _pinch_fingers() != pair:
            _start_pinch()

    # How far this finger moved, from its own last position. Not
    # event.relative: Godot's web build measures that from the last finger in
    # the same place in the browser's list of changed touches, which is often
    # the OTHER finger. After a pinch it threw the view by the whole distance
    # between the fingers.
    var finger_delta := Vector2.ZERO
    if event is InputEventScreenDrag:
        # A finger whose landing never came here (the tablet's cover took it)
        # has no place to measure from, and would count as down for good.
        if not _touches.has(event.index):
            return
        finger_delta = event.position - _touches[event.index]
        _touches[event.index] = event.position
        if modal_open:
            _start_pinch()
        elif _touches.size() >= 2 and event.index in _pinch_fingers():
            _pinch_moved = true

    if modal_open:
        return

    if event is InputEventMouseButton and event.pressed:
        # Don't zoom when scrolling over the editor sidebar
        if not _is_over_ui(event.position):
            if event.button_index == MOUSE_BUTTON_WHEEL_UP:
                _zoom_at(event.position, ZOOM_STEP)
                get_viewport().set_input_as_handled()
            if event.button_index == MOUSE_BUTTON_WHEEL_DOWN:
                _zoom_at(event.position, -ZOOM_STEP)
                get_viewport().set_input_as_handled()

    # Pinch zoom also in _input for same reason
    if event is InputEventMagnifyGesture:
        var new_zoom: float = clampf(zoom.x * event.factor, ZOOM_MIN, ZOOM_MAX)
        zoom = Vector2(new_zoom, new_zoom)
        _clamp_position()
        _zoomed()
        get_viewport().set_input_as_handled()

    # Pan: middle-click and right-click always, left-click only when editor is not active
    if event is InputEventMouseButton:
        if _is_over_ui(event.position):
            # Any mouse interaction with the UI ends any active map pan —
            # both press and release. Without this, _panning could stay
            # wedged true across a UI interaction (e.g. clicking a scrollbar)
            # and subsequent motion events would pan the map.
            _panning = false
            return
        var is_pan_button: bool = false
        if event.button_index == MOUSE_BUTTON_MIDDLE:
            is_pan_button = true
        if event.button_index == MOUSE_BUTTON_RIGHT:
            is_pan_button = true
        if event.button_index == MOUSE_BUTTON_LEFT:
            # In editor mode, only pan if editor didn't use the click (empty space)
            if not editor_active:
                is_pan_button = true
            else:
                if editor_ref != null and not editor_ref.left_click_used:
                    is_pan_button = true
        if is_pan_button:
            _panning = event.pressed
            if _panning:
                _pan_start = event.position
                _press_at = event.position

    # Pan motion
    if event is InputEventMouseMotion and _panning:
        # Safeguard: if the release event got eaten by a higher-priority
        # handler (e.g. a UI button press consuming the mouseup) and left
        # _panning wedged true, the button_mask on subsequent motion events
        # is still 0 — meaning no button is actually held. Clear the flag
        # and bail so the map doesn't pan without user input.
        if event.button_mask == 0:
            _panning = false
            return
        # Mouse emulated from the first finger must not pan during a pinch.
        if _touches.size() >= 2:
            _pan_start = event.position
            return
        # If the cursor moves into the UI panel mid-pan (e.g. user grabs the
        # selection panel's scrollbar while still holding a button), end the
        # pan rather than continuing to translate the map from scrollbar
        # motion. Resuming would need a fresh click on the map.
        if _is_over_ui(event.position):
            _panning = false
            return
        var delta: Vector2 = event.position - _pan_start
        _pan_start = event.position
        # The finger left over from a pinch does not drag the view from him.
        if not _in_pinch() and event.position.distance_to(_press_at) > DRAG_START:
            _dragged = true
            _view_follow.on = false
            _stop_glide()
        position -= delta / zoom
        _clamp_position()

    # Touch support — single finger pan. Same UI-area gate as mouse motion
    # so a touch drag inside the panel doesn't pan the map underneath.
    if event is InputEventScreenDrag:
        if _touches.size() >= 2:
            get_viewport().set_input_as_handled()
            return
        if _from_ui[event.index] or _is_over_ui(event.position):
            return
        position -= finger_delta / zoom
        _clamp_position()

## The fingers that pinch: the first two down.
func _pinch_fingers() -> Array:
    return _touches.keys().slice(0, 2)

## Measure the pinch from where the fingers are now, without moving the view.
func _start_pinch() -> void:
    _pinch_moved = false
    if _touches.size() >= 2:
        _pinch_span = _touch_span()
        _pinch_center = _touch_center()

## Zoom and pan so that the world point that was under the midpoint of the two
## fingers is under it again. Runs once a frame, not once an event: each finger
## has its own drag event, and between the two the span is wrong. At a zoom
## limit that wrong span was cut off on one side only, so two fingers moving
## together changed the zoom.
func _follow_pinch() -> void:
    if not _pinch_moved:
        return
    _pinch_moved = false
    var center := _touch_center()
    if modal_open or _is_over_ui(center):
        _start_pinch()
        return
    var fingers := _touch_span()
    var span := maxf(clampf(_pinch_span, fingers - PINCH_SLACK, fingers + PINCH_SLACK), PINCH_MIN_SPAN)
    var half_view: Vector2 = get_viewport_rect().size / 2.0
    var held: Vector2 = position + (_pinch_center - half_view) / zoom.x
    var new_zoom: float = clampf(zoom.x * span / _pinch_span, ZOOM_MIN, ZOOM_MAX)
    zoom = Vector2(new_zoom, new_zoom)
    position = held - (center - half_view) / new_zoom
    _clamp_position()
    _pinch_span = span
    _pinch_center = center
    _zoomed()

## Distance between the first two fingers down, at least PINCH_MIN_SPAN.
func _touch_span() -> float:
    var points: Array = _touches.values()
    return maxf((points[0] as Vector2).distance_to(points[1]), PINCH_MIN_SPAN)

func _touch_center() -> Vector2:
    var points: Array = _touches.values()
    return ((points[0] as Vector2) + (points[1] as Vector2)) / 2.0

func _zoom_at(mouse_pos: Vector2, step: float) -> void:
    _zoom_to(mouse_pos, zoom.x + step)

## Zoom to target (clamped), keeping the world point under focus fixed on screen.
func _zoom_to(mouse_pos: Vector2, target: float) -> void:
    var old_zoom: float = zoom.x
    var new_zoom: float = clampf(target, ZOOM_MIN, ZOOM_MAX)
    if new_zoom == old_zoom:
        return

    var viewport_size: Vector2 = get_viewport_rect().size
    var mouse_offset: Vector2 = (mouse_pos - viewport_size / 2.0) / old_zoom
    var new_mouse_offset: Vector2 = (mouse_pos - viewport_size / 2.0) / new_zoom

    position += mouse_offset - new_mouse_offset
    zoom = Vector2(new_zoom, new_zoom)
    _clamp_position()
    _zoomed()

## The player has zoomed. While he stands the view is theirs to look around with;
## on a walk it stays with him, or he would be out of a closer view in seconds. A
## glide would undo the zoom's own move; _follow_pc starts another if he needs it.
func _zoomed() -> void:
    _stop_glide()
    if _walk_of(find_pc.call()) == ViewFollow.NO_WALK:
        _view_follow.on = false

## Two fingers are down, or the one left over from two.
func _in_pinch() -> bool:
    return touch_gesture_was_pinch and not _touches.is_empty()

## The number of the walk he is on.
func _walk_of(pc: Node2D) -> int:
    if pc == null or not pc.has_meta("walking"):
        return ViewFollow.NO_WALK
    # The step in and out of an outhouse has no number: not a walk of its own.
    return int(pc.get_meta("walking").get("attempt_id", ViewFollow.NO_WALK))

## Keep the player's character in view on their walks: near the edge of what the top
## bar and the talk panel leave free, or past it, glide until he is in its middle.
func _follow_pc() -> void:
    var pc: Node2D = find_pc.call()
    # A release under a window never comes here, so ask whether a button is down.
    var pressed: bool = _panning and Input.get_mouse_button_mask() != 0 and not modal_open
    var held: bool = pressed or (_in_pinch() and not modal_open)
    var goes: bool = _view_follow.goes(_walk_of(pc), position, held, editor_active or _dragged)
    _dragged = _dragged and pressed
    if held:
        _stop_glide()
    if not goes or pc == null or (_center_on_tween != null and _center_on_tween.is_valid()):
        return
    var free: Rect2 = _free_part()
    var drawn: Vector2 = (pc.global_position - position) * zoom + get_viewport_rect().size / 2.0
    # How far he is from the edge on each axis, less than nothing past it.
    var left: Vector2 = free.size / 2.0 - (drawn - free.get_center()).abs()
    var near: float = NEAR_EDGE * minf(free.size.x, free.size.y)
    if left.x >= near and left.y >= near:
        return
    var to: Vector2 = _clamp_position_value(position + (drawn - free.get_center()) / zoom)
    var room: Vector2 = ((to - position) * zoom).abs()
    # At the village's edge the view has little room, or none. Then it waits until
    # he is as near as the room it has: else it would creep along with him there.
    for axis in 2:
        if left[axis] < near and room[axis] > maxf(left[axis], 1.0):
            center_on(to, RECENTRE_SECONDS)
            return

## The part of the screen between the top bar and the talk panel.
func _free_part() -> Rect2:
    var size: Vector2 = get_viewport_rect().size
    var top: float = _top_bar_height()
    var bottom: float = size.y
    if is_instance_valid(talk_sheet) and talk_sheet.is_visible_in_tree():
        bottom = clampf(talk_sheet.get_global_rect().position.y, top, size.y)
    return Rect2(0.0, top, size.x, bottom - top)

func _stop_glide() -> void:
    if _center_on_tween != null:
        _center_on_tween.kill()

## The nearest place that puts the world's origin on a whole screen pixel. Between
## two, each sprite rounds by itself, and a gliding view makes them tremble.
func _on_pixels(at: Vector2) -> Vector2:
    var half_view: Vector2 = get_viewport_rect().size / 2.0
    var stretch: Vector2 = get_viewport().get_final_transform().get_scale()
    var origin: Vector2 = ((half_view - at * zoom) * stretch).round()
    return (half_view - origin / stretch) / zoom

## Keep the camera within the village's edge (_clamp_position_value).
func _clamp_position() -> void:
    position = _clamp_position_value(position)

## Smooth tween duration when center_on is called from the sidebar list.
const CENTER_ON_DURATION: float = 0.3

var _center_on_tween: Tween = null

## Smoothly pan the camera to a world position, clamped to map bounds.
## Used by the sidebar Villagers browser and the selection panel's People
## list to focus on a selected villager — especially useful when they're
## indoors and otherwise invisible on the map. Replaces any in-flight
## tween so rapid clicks always target the latest request.
func center_on(world_pos: Vector2, seconds: float = CENTER_ON_DURATION) -> void:
    var target: Vector2 = _clamp_position_value(world_pos)
    _stop_glide()
    _center_on_tween = create_tween()
    _center_on_tween.set_trans(Tween.TRANS_SINE).set_ease(Tween.EASE_OUT)
    # Between two places in sight the straight way can cross a corner of the woods,
    # and the limits can change on the way: clamp every step.
    _center_on_tween.tween_method(func(at: Vector2) -> void: position = _on_pixels(_clamp_position_value(at)),
            position, target, seconds)

## Go to a place that the player has chosen, and stay there: the view leaves his character
## until the next walk, as after a drag.
func go_and_stay(world_pos: Vector2) -> void:
    _view_follow.on = false
    center_on(world_pos)

## The clamped position for an arbitrary target, without moving the camera.
## The visible area depends on viewport size, zoom level, and clamp_panel
## insets — a left-anchored panel of width L lets the camera shift L/zoom
## further left, since the leftmost L screen-pixels are hidden behind the panel
## anyway.
func _clamp_position_value(target: Vector2) -> Vector2:
    var half_view: Vector2 = get_viewport_rect().size / (2.0 * zoom)
    var insets := _clamp_panel_insets()
    var out := target
    # How far left the view may go depends on how high it is, and the other way
    # round: the second pass settles the corners.
    for _pass in 2:
        var before := out
        out.x = _clamp_axis(out.x, _limits_across("west", "east", out.y, half_view.y),
                half_view.x, insets.x / zoom.x, insets.y / zoom.x)
        out.y = _clamp_axis(out.y, _limits_across("north", "south", out.x, half_view.x),
                half_view.y, insets.z / zoom.y, insets.w / zoom.y)
        if out == before:
            break
    return out

## One axis of the clamp. When all there is to see is narrower than the view,
## it stands in the middle.
func _clamp_axis(at: float, limits: Vector2, half: float, inset_low: float, inset_high: float) -> float:
    var low: float = limits.x + half - inset_low
    var high: float = limits.y - half + inset_high
    return (limits.x + limits.y) / 2.0 if low > high else clampf(at, low, high)

## The near and far edge (world pixels) for a view whose middle is at `at` on
## the other axis and reaches `half` to each side of it.
func _limits_across(near: String, far: String, at: float, half: float) -> Vector2:
    if view_limits.is_empty() or editor_active:
        if near == "west":
            return Vector2(map_bounds.position.x, map_bounds.end.x)
        return Vector2(map_bounds.position.y, map_bounds.end.y)
    var tile: float = view_limits["tile"]
    var origin: Vector2 = view_limits["origin"]
    var start: float = origin.y if near == "west" else origin.x
    var lows: PackedFloat32Array = view_limits[near]
    var highs: PackedFloat32Array = view_limits[far]
    var low := INF
    var high := -INF
    for i in lows.size():
        if lows[i] == INF:
            continue
        var away: float = maxf(0.0, absf(start + (i + 0.5) * tile - at) - half * LIMIT_BAND) * LIMIT_SLOPE
        low = minf(low, lows[i] + away)
        high = maxf(high, highs[i] - away)
    return Vector2(low, high)
