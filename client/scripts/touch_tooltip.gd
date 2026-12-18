class_name TouchTooltip
extends RefCounted
## A hover tooltip on a touch screen (LLM-1391). A touch screen has no hover:
## the mouse motion a tap makes showed the hover tooltip, and no later motion
## came to hide it, so it stayed on screen while the player walked away. On a
## touch device the object and actor tooltips ignore mouse motion and use this
## instead: a tap on the thing shows its tooltip for HOLD_SEC, then it fades out
## over FADE_SEC. The next press anywhere hides it at once; the tooltip itself
## also hides it when a modal panel opens (camera.modal_open). Desktop hover
## does not use this.
##
## Times come in as Time.get_ticks_msec() values so the headless test can drive
## the clock.

const HOLD_SEC := 2.0
const FADE_SEC := 0.4
## A press that moves more than this before its release is a pan, not a tap.
## The same distance as main.gd's _PC_CLICK_DRAG_THRESHOLD (walk vs pan).
const TAP_SLOP_PX := 10.0

## What a left press or release means for the tooltip.
enum Tap { NONE, HIDE, SHOW }

## A press that can still become a tap: eligible where it landed, not yet
## panned past TAP_SLOP_PX, and no second finger down since.
var _armed := false
var _press_pos := Vector2.ZERO
## Fingers down now (ScreenTouch index -> true). A second finger makes the
## gesture a pinch, never a tap.
var _fingers := {}
var _running := false
var _shown_msec := 0

## Mouse emulated from touch gives the first finger as the left button. Any left
## press hides the tooltip (the next tap anywhere). The press arms a tap only if
## `eligible` (the caller's check: not over a panel, no modal); the release
## shows the tooltip of what is under it only if the press was armed, the
## finger never moved past TAP_SLOP_PX, no second finger came down, and the
## release is `eligible` too.
func tap_for(event: InputEvent, eligible: bool = true) -> Tap:
    if event is InputEventScreenTouch:
        if event.pressed:
            _fingers[event.index] = true
            if _fingers.size() >= 2:
                _armed = false
        else:
            _fingers.erase(event.index)
        return Tap.NONE
    if event is InputEventMouseMotion:
        if _armed and event.position.distance_to(_press_pos) > TAP_SLOP_PX:
            _armed = false
        return Tap.NONE
    if not (event is InputEventMouseButton) or event.button_index != MOUSE_BUTTON_LEFT:
        return Tap.NONE
    if event.pressed:
        _armed = eligible and _fingers.size() < 2
        _press_pos = event.position
        return Tap.HIDE
    var was_armed := _armed
    _armed = false
    if was_armed and eligible and event.position.distance_to(_press_pos) <= TAP_SLOP_PX:
        return Tap.SHOW
    return Tap.NONE

## Drop a pending tap: its release will show nothing. The tooltips call this
## while a modal is open, so a tap that spans a modal opening and closing does
## not show a tooltip once it closes.
func cancel_tap() -> void:
    _armed = false

func start(now_msec: int) -> void:
    _running = true
    _shown_msec = now_msec

func stop() -> void:
    _running = false

func is_running() -> bool:
    return _running

## The tooltip's opacity at now_msec: 0 when it is not running or has run out.
func alpha(now_msec: int) -> float:
    if not _running:
        return 0.0
    return alpha_at((now_msec - _shown_msec) / 1000.0)

## Opacity elapsed_sec after the tap: full for HOLD_SEC, then a straight fade
## to 0 over FADE_SEC.
static func alpha_at(elapsed_sec: float) -> float:
    if elapsed_sec < HOLD_SEC:
        return 1.0
    return clampf(1.0 - (elapsed_sec - HOLD_SEC) / FADE_SEC, 0.0, 1.0)
