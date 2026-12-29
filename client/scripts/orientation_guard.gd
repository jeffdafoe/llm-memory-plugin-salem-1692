extends CanvasLayer
## Autoloaded singleton — keeps the web client upright on a phone or a tablet
## (LLM-1410), where the device's own keyboard leaves room for the game. The UI
## is laid out for a 1280x720 design; upright the design is UPRIGHT_BASE wide
## instead, so everything keeps the size it has sideways. Panels ask
## is_upright() for their upright layout.
##
## Two parts, both only in the web build on a tablet or phone (see
## is_touch_device; a Windows touch-screen laptop or a Surface is left alone):
##
##   1. A DOM listener requests fullscreen on a tap while the page is not
##      fullscreen — which hides the browser's address bar and tabs — then locks
##      the screen upright. Browsers allow the lock only in fullscreen, and
##      fullscreen only inside a real user gesture, which is why this is a DOM
##      listener and not a Godot input handler. iPhones and iPads have no lock;
##      there the user turns the device and the cover below goes away.
##      Installed on the home screen from Chrome (client/web/manifest.json), the
##      game is full screen from the start. The listener must not ask again
##      there: the request is what makes Chrome show its "how to exit full
##      screen" notice (LLM-1532). It then only asks for the lock.
##   2. While the screen is held sideways, a cover asks the user to turn it
##      upright and swallows every pointer event.
##
## A panel that can be used both ways calls let_turn(true) while it is open: no
## cover, and the lock is for any way of holding it (LLM-1622).

## Below Toast (128) so an admin failure message still reads over the cover, and
## above everything else (login_layer is 10).
const LAYER_INDEX: int = 127

const COLOR_BG := Color(0.05, 0.03, 0.02, 1.0)
const COLOR_TITLE := Color(0.93, 0.86, 0.70)
const COLOR_TEXT := Color(0.80, 0.74, 0.62)

## The full-screen and upright request, with the last few attempts and any refusal
## reason kept in window.__salemGuardLog (read it from the browser console on a
## device). The flag on window keeps a second autoload instance (a scene reload)
## from redefining it. __salemLocked: the lock was given, or there is none to ask
## for; leaving full screen ends a lock, so entering it again clears the flag.
## __salemMayTurn: ask for "any" and not for upright. Not unlock(): the installed app
## would fall back to its manifest, which says upright.
const UPRIGHT_SUPPORT_JS := """
(function () {
    if (window.__salemGoUpright) return;
    window.__salemGuardLog = [];
    window.__salemLog = function (line) {
        var log = window.__salemGuardLog;
        log.push(new Date().toISOString().substr(11, 8) + ' ' + line);
        if (log.length > 6) log.shift();
    };
    // True also in the installed app, where fullscreenElement stays empty.
    window.__salemIsFullscreen = function () {
        return !!document.fullscreenElement || window.matchMedia('(display-mode: fullscreen)').matches;
    };
    // One request at a time: a second tap while one is pending sends nothing.
    var busy = false;
    function lock(source) {
        if (!(screen.orientation && screen.orientation.lock)) {
            window.__salemLocked = true;
            window.__salemLog(source + ': no lock API');
            return Promise.resolve();
        }
        var turn = !!window.__salemMayTurn;
        return screen.orientation.lock(turn ? 'any' : 'portrait').then(function () {
            // Changed meanwhile: the later request answers for itself.
            if (turn !== !!window.__salemMayTurn) return;
            window.__salemLocked = true;
            window.__salemLog(source + ': lock ok');
        });
    }
    // Outside full screen there is no lock to change; the next tap asks for both.
    window.__salemLetTurn = function (on) {
        window.__salemMayTurn = on;
        window.__salemLocked = false;
        if (!window.__salemIsFullscreen()) return;
        lock(on ? 'may turn' : 'upright again').catch(function (e) {
            window.__salemLog('turn: refused ' + (e && e.name ? e.name : String(e)));
        });
    };
    window.__salemGoUpright = function (source) {
        var root = document.documentElement;
        if (busy) return;
        if (!window.__salemIsFullscreen() && !root.requestFullscreen) { window.__salemLog(source + ': no fullscreen API'); return; }
        busy = true;
        var step = window.__salemIsFullscreen()
            ? lock(source)
            : root.requestFullscreen({ navigationUI: 'hide' }).then(function () {
                window.__salemLocked = false;
                window.__salemLog(source + ': fullscreen ok');
                return lock(source);
            });
        step.catch(function (e) {
            window.__salemLog(source + ': refused ' + (e && e.name ? e.name + ' ' + e.message : String(e)));
        }).then(function () { busy = false; });
    };
})();
"""

## Installed only when the guard is enabled: a tap while not fullscreen asks for
## fullscreen and the lock. In full screen already, as the installed app is from
## the start, the taps ask only for the lock, until it is given.
const FULLSCREEN_LISTENER_JS := """
(function () {
    if (window.__salemUprightGuard) return;
    window.__salemUprightGuard = true;
    document.addEventListener('pointerup', function (e) {
        if (window.__salemIsFullscreen() && window.__salemLocked) return;
        window.__salemGoUpright('tap ' + e.pointerType);
    }, true);
    window.__salemLog('listener installed');
})();
"""

## Play-mode text on a touch screen is multiplied by this (LLM-704). A tablet
## draws the 1280x720 design on ~2.4x the pixel density of a desktop monitor,
## so 12 px text came out ~2 mm tall. Text only — layouts keep their size.
const TOUCH_TEXT_SCALE := 1.5
## Speech bubbles grow only slightly on touch (Jeff, LLM-705).
const BUBBLE_TOUCH_TEXT_SCALE := 1.2
## A touch screen whose short side is under this many CSS px is a phone
## (LLM-1402). Phones are about 360 to 430 CSS px across their short side,
## tablets about 600 and more (an iPad mini is 744).
const PHONE_MAX_SHORT_SIDE := 500.0

## The way the device itself is held, "portrait-primary" or the like, or "" from
## a browser that does not say. window.orientation (degrees) is for iOS before
## 16.4, which has no screen.orientation.
const SCREEN_HELD_JS := """
(screen.orientation && screen.orientation.type)
    || (typeof window.orientation === 'number' ? (window.orientation % 180 ? 'landscape' : 'portrait') : '')
"""

## Calls the guard when the device is turned: the window's own resize may come
## before screen.orientation has changed.
const TURN_LISTENER_JS := """
if (screen.orientation && screen.orientation.addEventListener)
    screen.orientation.addEventListener('change', function () { window.__salemTurned(); });
"""

## The design size the UI is scaled from (project.godot's window size), and the
## one for a phone or tablet held upright (LLM-1410). With stretch aspect
## "expand" the visible rect is never smaller than this on either side. Upright it
## is square, so the width alone sets the scale: always 720 wide, as tall as the
## screen.
const SIDEWAYS_BASE := Vector2i(1280, 720)
const UPRIGHT_BASE := Vector2i(720, 720)

## The game's top bar (top_bar.gd), in design px: on a desktop, and on a device
## held upright, where its buttons are a finger's height (about 48 CSS px).
const TOP_BAR_HEIGHT := 40
const UPRIGHT_TOP_BAR_HEIGHT := 88

var _enabled := false
var _phone := false
var _upright := false
var _covering := false
var _may_turn := false
var _cover: ColorRect = null
var _touch_text := false
## SCREEN_HELD_JS's last answer.
var _screen_held := ""
## Kept, as the browser holds no reference of its own to it.
var _turned: JavaScriptObject = null

func _ready() -> void:
    layer = LAYER_INDEX
    if not OS.has_feature("web"):
        return
    var user_agent: Variant = JavaScriptBridge.eval("navigator.userAgent", true)
    var touch_points: Variant = JavaScriptBridge.eval("navigator.maxTouchPoints || 0", true)
    _enabled = is_touch_device(
        user_agent if user_agent is String else "",
        int(touch_points) if typeof(touch_points) in [TYPE_INT, TYPE_FLOAT] else 0)
    if not _enabled:
        return
    _touch_text = true
    _probe_screen()
    _apply_base()
    # Text with no font size of its own (login fields, toasts, plain buttons).
    # Set here, before the main scene builds its UI.
    ThemeDB.fallback_font_size = text_size(ThemeDB.fallback_font_size)
    JavaScriptBridge.eval(UPRIGHT_SUPPORT_JS)
    JavaScriptBridge.eval(FULLSCREEN_LISTENER_JS)
    _build_cover()
    get_tree().root.size_changed.connect(_refresh)
    _turned = JavaScriptBridge.create_callback(func(_args: Array) -> void: _refresh())
    JavaScriptBridge.get_interface("window").__salemTurned = _turned
    JavaScriptBridge.eval(TURN_LISTENER_JS, true)
    _watch_root()
    # Deferred: the root is still adding its children during an autoload's
    # _ready, and _apply may move this node among them.
    _refresh.call_deferred()

## A play-mode font size (or a size that holds text) for this device: unchanged
## on desktop, times touch_scale on a touch screen. Wrap every play-mode font
## size in it; desktop-only surfaces (the editor and its popups) don't.
func text_size(px: int, touch_scale: float = TOUCH_TEXT_SCALE) -> int:
    return roundi(px * touch_scale) if _touch_text else px

## True on a tablet or phone (web; see is_touch_device).
func is_touch() -> bool:
    return _touch_text

## True on a phone (web; see is_phone_screen). A phone is also is_touch().
func is_phone() -> bool:
    return _phone

## True on a phone or tablet held upright: the screen is 720 design px wide and
## tall, and panels use their upright layout (LLM-1410).
func is_upright() -> bool:
    return _upright

## While on, the device may be held either way: for a panel that has a layout for both.
## Off again, a device held sideways gets the cover, or turns upright by itself where the
## browser can lock it.
func let_turn(on: bool) -> void:
    if on == _may_turn:
        return
    _may_turn = on
    if not _enabled:
        return
    JavaScriptBridge.eval("window.__salemLetTurn(%s)" % on)
    _refresh()

## The top bar's height as the screen is held now, for the bar itself and for
## whatever must stay clear of it. Taller on a touch screen, where text is bigger.
func top_bar_height() -> float:
    return float(UPRIGHT_TOP_BAR_HEIGHT if _upright else text_size(TOP_BAR_HEIGHT))

## Pure, for the test: whether the device is held sideways. A window wider than
## tall is not enough: a browser that makes the page shorter for its keyboard, or
## a split screen, does that to one held upright.
static func is_sideways(window_size: Vector2i, screen_held: String) -> bool:
    return window_size.x > window_size.y and not screen_held.begins_with("portrait")

static func design_base(upright: bool) -> Vector2i:
    return UPRIGHT_BASE if upright else SIDEWAYS_BASE

## A phone: a touch device whose screen's short side, in CSS px, is under
## PHONE_MAX_SHORT_SIDE. The window size cannot tell: the 1280x720 design
## stretches with aspect "expand", so the visible rect is never smaller than
## the design on any device.
static func is_phone_screen(touch_device: bool, short_side_css: float) -> bool:
    return touch_device and short_side_css > 0.0 and short_side_css < PHONE_MAX_SHORT_SIDE

## A tablet or phone: a touch screen on anything but Windows or ChromeOS. The
## pointer media queries are not used: Chrome on a docked Surface (lid shut,
## external mouse) still reported a coarse pointer and no fine one. An Android
## tablet in Chrome's desktop mode sends an "X11; Linux" agent and an iPad sends
## "Macintosh", so the touch points, not the agent, find those. Known limit: a
## Windows tablet used by finger only gets the desktop layout.
static func is_touch_device(user_agent: String, max_touch_points: int) -> bool:
    if max_touch_points <= 0:
        return false
    return not (user_agent.contains("Windows") or user_agent.contains("CrOS"))

## The whole decision, kept pure so the headless test can drive it.
static func should_cover(touch_device: bool, window_size: Vector2i, screen_held: String = "", may_turn: bool = false) -> bool:
    return touch_device and not may_turn and is_sideways(window_size, screen_held)

static func is_pointer_event(event: InputEvent) -> bool:
    return event is InputEventMouse \
        or event is InputEventScreenTouch \
        or event is InputEventScreenDrag \
        or event is InputEventGesture

## Sets _phone from the screen's short side, and the way it is held. Called again on every window
## resize, as a foldable opened or closed changes the screen. The guard's
## resize handler runs before the play-mode panels' own (it connects first),
## so they lay out with the new answer.
func _probe_screen() -> void:
    # screen.width and screen.height are CSS px, so the device pixel ratio does
    # not enter, and the short side is the same in both orientations. One
    # number: eval converts only primitive values, not a JavaScript array.
    var short_side: Variant = JavaScriptBridge.eval("Math.min(screen.width || 0, screen.height || 0)", true)
    _phone = is_phone_screen(_enabled,
        float(short_side) if typeof(short_side) in [TYPE_INT, TYPE_FLOAT] else 0.0)
    var held: Variant = JavaScriptBridge.eval(SCREEN_HELD_JS, true)
    _screen_held = held if held is String else ""

## Scale the UI from the design for the way the device is held. A new base makes
## the root emit size_changed again at once, so it is set only when it differs;
## the panels' own handlers run after this one and see the new size.
func _apply_base() -> void:
    var window := get_window()
    _upright = _touch_text and not is_sideways(window.size, _screen_held)
    var base := design_base(_upright)
    if window.content_scale_size != base:
        window.content_scale_size = base

func _refresh() -> void:
    _probe_screen()
    _apply_base()
    _apply(should_cover(_enabled, get_window().size, _screen_held, _may_turn))

func _apply(covering: bool) -> void:
    _covering = covering
    _cover.visible = covering
    if covering:
        # _input runs last child of the root first, and play-mode scripts (main,
        # camera, the tooltips, the talk panel) read taps in _input — before the
        # GUI, so the cover's own mouse_filter cannot stop them. Moving to the end
        # of the root makes this node see every event first.
        get_parent().move_child(self, -1)

## A root child added while covering (a scene change, a popup) would land after
## this node and read _input first, so the guard moves back to the end.
func _watch_root() -> void:
    get_tree().root.child_entered_tree.connect(_on_root_child_entered)

func _on_root_child_entered(node: Node) -> void:
    if _covering and node != self:
        get_parent().move_child(self, -1)

func _input(event: InputEvent) -> void:
    if _covering and is_pointer_event(event):
        get_viewport().set_input_as_handled()

func _build_cover() -> void:
    _cover = ColorRect.new()
    _cover.name = "SidewaysCover"
    _cover.color = COLOR_BG
    _cover.set_anchors_preset(Control.PRESET_FULL_RECT)
    _cover.mouse_filter = Control.MOUSE_FILTER_STOP
    _cover.visible = false
    add_child(_cover)

    var box := VBoxContainer.new()
    box.set_anchors_preset(Control.PRESET_CENTER)
    box.grow_horizontal = Control.GROW_DIRECTION_BOTH
    box.grow_vertical = Control.GROW_DIRECTION_BOTH
    box.alignment = BoxContainer.ALIGNMENT_CENTER
    box.add_theme_constant_override("separation", 16)
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _cover.add_child(box)

    box.add_child(_label("Turn your %s upright" % ("phone" if _phone else "tablet"), 44, COLOR_TITLE))
    box.add_child(_label("Salem is played upright.\nTap to play full screen.", 28, COLOR_TEXT))

func _label(text: String, size: int, color: Color) -> Label:
    var label := Label.new()
    label.text = text
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    label.add_theme_font_size_override("font_size", size)
    label.add_theme_color_override("font_color", color)
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return label
