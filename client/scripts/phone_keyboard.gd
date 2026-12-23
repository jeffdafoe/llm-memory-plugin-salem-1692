extends RefCounted
## What the web build has to ask the browser about the phone's own keyboard
## (LLM-1410): how much of the screen it covers, and whether its Enter key was
## pressed. Both are read once a frame while the player types (talk_panel.gd).
##
## The height: a browser draws the keyboard over the page and leaves the page's
## size alone. Only window.visualViewport, the part of the page still in view,
## gets shorter.
##
## Enter: Godot reads the keyboard through a hidden <textarea> and gets only its
## whole text, where Enter is a line break like one pasted in. The browser's
## "beforeinput" event tells them apart. The listener keeps the text as it was
## when Enter was pressed, and stops the line break.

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


const BEGIN_JS := """
(function () {
    window.__salemTyping = true;
    window.__salemEnter = null;
    if (window.__salemEnterListener) return;
    window.__salemEnterListener = true;
    document.addEventListener('beforeinput', function (e) {
        if (!window.__salemTyping || e.isComposing || e.target.tagName !== 'TEXTAREA') return;
        if (e.inputType !== 'insertLineBreak' && e.inputType !== 'insertParagraph') return;
        window.__salemEnter = e.target.value;
        e.preventDefault();
    }, true);
})()
"""
const TAKE_ENTER_JS := """
(function () {
    var text = window.__salemEnter;
    window.__salemEnter = null;
    return typeof text === 'string' ? text : null;
})()
"""


## The player begins a line: listen for Enter, and forget an old one.
static func begin() -> void:
    if OS.has_feature("web"):
        JavaScriptBridge.eval(BEGIN_JS, true)


static func end() -> void:
    if OS.has_feature("web"):
        JavaScriptBridge.eval("window.__salemTyping = false;", true)


## The text Enter was pressed on since the last call, or null.
static func take_enter() -> Variant:
    if not OS.has_feature("web"):
        return null
    var text: Variant = JavaScriptBridge.eval(TAKE_ENTER_JS, true)
    return text if text is String else null
