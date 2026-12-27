extends RefCounted
## Whether the view goes along with the player's character, and how: in a wide
## room on a phone (interior_panel.gd, LLM-1410) and in the village (camera.gd,
## LLM-1591). It goes from when they set off until the player takes hold of the
## view. A room goes along with every step (step()). The village stands still and
## recentres near the edge of the screen: all of it moving with each step judders.

## How fast the view catches up with them, per second: the bigger, the tighter.
const EASE := 6.0
## What `walk` is while they stand. The engine numbers walks from 1.
const NO_WALK := 0

var on := false
## Where the view is on its way to them, unrounded: the owner shows it on whole
## pixels, and an ease from there would stick on the last few.
var _at := Vector2.ZERO
var _walk := NO_WALK


## Once a frame. True when the view, now at `view`, goes on to them. `walk` is a
## number for the walk they are on, NO_WALK while they stand: another number is a
## new walk. `theirs`: the player moves the view, so it stays theirs after they
## let go, also if the character set off meanwhile. `held`: a finger or a button
## is down, which may become a drag, and a drag starts from where the view was at
## the press.
func goes(walk: int, view: Vector2, held: bool, theirs: bool) -> bool:
    if theirs:
        on = false
        _walk = walk
        return false
    if held:
        _at = view
        return false
    if walk != _walk and walk != NO_WALK:
        on = true
        _at = view
    _walk = walk
    return on


## The view stands at `view`; the next step() starts from there.
func stand(view: Vector2) -> void:
    _at = view


## The view's next place on the way to `to`.
func step(to: Vector2, delta: float) -> Vector2:
    _at = _at.lerp(to, 1.0 - exp(-EASE * delta))
    return _at


## Go to them from now on, from `at`, whether they walk or not.
func start(at: Vector2) -> void:
    on = true
    _at = at
    _walk = NO_WALK
