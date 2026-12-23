extends RefCounted
## How much of the screen the phone's own keyboard covers (LLM-1410). A browser
## draws it over the page and leaves the page's size alone: only
## window.visualViewport, the part of the page still in view, gets shorter.
## Read once a frame while the player types (talk_panel.gd), so nothing has to
## listen for it.

## A smaller share is the browser's own bars, not a keyboard.
const MIN_SHARE := 0.15
## Taken for a keyboard whose height the browser does not report.
const GUESS_SHARE := 0.42

## The part of the page's height covered from the bottom, or -1 with no
## visualViewport to ask.
const SHARE_JS := """
(function () {
    var view = window.visualViewport;
    if (!view || !window.innerHeight) return -1;
    return (window.innerHeight - view.offsetTop - view.height) / window.innerHeight;
})()
"""


## The covered share of the screen's height, 0.0 while no keyboard shows.
static func share() -> float:
    if not OS.has_feature("web"):
        return 0.0
    var covered: Variant = JavaScriptBridge.eval(SHARE_JS, true)
    return clean_share(float(covered) if typeof(covered) in [TYPE_INT, TYPE_FLOAT] else 0.0)


## Pure, for the test: a reading without the browser's bars and the rounding.
static func clean_share(covered: float) -> float:
    return clampf(covered, 0.0, 0.8) if covered >= MIN_SHARE else 0.0
