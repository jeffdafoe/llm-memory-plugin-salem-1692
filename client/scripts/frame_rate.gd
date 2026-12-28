extends Node
## Measures how smoothly the village runs on this player's device and reports it
## as a client event (LLM-1527), so the frame rate on a tablet is known without
## a player reading numbers off the screen.
##
## Play is cut into windows of WINDOW_SECONDS. When REPORT_SECONDS of play are
## over, the slowest window since the last report goes out as one `frame_rate`
## event: a stutter that comes only among the trees must not be averaged away.
## With it go the most trees that were in view during that window, and where the
## camera was then.

const Slowdown = preload("res://scripts/slowdown.gd")

const WINDOW_SECONDS := 20.0
const REPORT_SECONDS := 180.0
## The first report comes sooner, so a short visit is measured too.
const FIRST_REPORT_SECONDS := 60.0
## The game loads its art and the village fades in; none of that is play.
const SETTLE_SECONDS := 15.0
## The view is looked at this often within a window.
const LOOK_SECONDS := 2.0
## A longer gap is a device that slept, not a slow frame. A tab in the background
## is told by the browser (_watch_the_tab), so a real freeze still counts.
const AWAY_SECONDS := 10.0
const TILE := 32.0

var world: Node2D = null
## How a report goes out; a test puts its own here.
var report: Callable = _report
## Saves the moments when the game gets slow; the clock here is its clock too.
var slowdown := Slowdown.new()

var _last_usec := 0
var _settle_left := SETTLE_SECONDS
var _report_left := FIRST_REPORT_SECONDS
var _frames := PackedFloat32Array()  # ms of each frame of the current window
var _window := 0.0
var _look_left := 0.0
var _view := {}       # what the current window saw with the most trees in it
var _slowest := {}
var _worst_ms := 0    # the longest frame since the last report, in any window
var _hidden := false
var _on_visibility: JavaScriptObject = null  # kept, or the browser's callback dies
var _was_upright := false


func _init() -> void:
    slowdown.meter = self


func _ready() -> void:
    _watch_the_tab()
    _was_upright = _is_upright()
    get_tree().root.size_changed.connect(_on_size_changed)
    if world.has_signal("world_ready"):
        world.world_ready.connect(func() -> void: slowdown.village_up(SETTLE_SECONDS))


func _is_upright() -> bool:
    var size := DisplayServer.window_get_size()
    return size.y > size.x


func _on_size_changed() -> void:
    var upright := _is_upright()
    slowdown.happened("resizing" if upright == _was_upright else "turning the device")
    _was_upright = upright


## A hidden tab gets few frames or none. The browser says when that begins and
## ends; nothing is measured in between.
func _watch_the_tab() -> void:
    if not OS.has_feature("web"):
        return
    var document := JavaScriptBridge.get_interface("document")
    if document == null:
        return
    _on_visibility = JavaScriptBridge.create_callback(
        func(_event: Array) -> void: set_hidden(bool(document.hidden)))
    document.addEventListener("visibilitychange", _on_visibility)
    set_hidden(bool(document.hidden))


## The page outlives the village: take the listener off it again.
func _exit_tree() -> void:
    if _on_visibility == null:
        return
    var document := JavaScriptBridge.get_interface("document")
    if document != null:
        document.removeEventListener("visibilitychange", _on_visibility)
    _on_visibility = null


func set_hidden(hidden: bool) -> void:
    if hidden and not _hidden:
        slowdown.break_off(true)
    elif _hidden and not hidden:
        slowdown.happened("coming back")
    _hidden = hidden
    _last_usec = 0  # the next frame starts the clock anew
    _start_window()


func _process(_delta: float) -> void:
    # The real clock: Godot caps and smooths the delta it hands out.
    var now := Time.get_ticks_usec()
    var seconds := (now - _last_usec) / 1000000.0
    var first := _last_usec == 0
    _last_usec = now
    if not first:
        tick(seconds)


func tick(seconds: float) -> void:
    if _hidden:
        return
    if seconds > AWAY_SECONDS:
        slowdown.break_off(false)
        slowdown.happened("coming back")
        _start_window()
        return
    slowdown.tick(seconds)
    if _settle_left > 0.0:
        _settle_left -= seconds
        return
    _frames.append(seconds * 1000.0)
    # Kept here, not from the window's summary: a window that is broken off, by a
    # switch to another tab, still had its freeze.
    _worst_ms = maxi(_worst_ms, roundi(seconds * 1000.0))
    _window += seconds
    _report_left -= seconds
    _look_left -= seconds
    if _look_left <= 0.0:
        _look_left = LOOK_SECONDS
        var seen := surroundings()
        if _view.is_empty() or seen["trees"] > _view["trees"]:
            _view = seen
    if _window < WINDOW_SECONDS:
        return
    var measured := summary(_frames)
    if _slowest.is_empty() or measured["slow_fps"] < _slowest["slow_fps"]:
        measured.merge(_view)
        _slowest = measured
    _start_window()
    if _report_left <= 0.0:
        _report_left = REPORT_SECONDS
        _slowest["worst_ms"] = _worst_ms
        _slowest.merge(device())
        report.call("frame_rate", _slowest)
        _slowest = {}
        _worst_ms = 0


func _start_window() -> void:
    _frames.clear()
    _window = 0.0
    _look_left = 0.0
    _view = {}


## fps: frames a second over the window. slow_fps: the 95th percentile frame time
## as a rate, so one frame in twenty is slower still; that is what a player feels
## as stutter. worst_ms: the longest single frame (the report's own covers every
## window since the last one).
static func summary(frames: PackedFloat32Array) -> Dictionary:
    var sorted := frames.duplicate()
    sorted.sort()
    var total := 0.0
    for ms in sorted:
        total += ms
    var slow: float = sorted[int((sorted.size() - 1) * 0.95)]
    return {
        "fps": snappedf(sorted.size() * 1000.0 / maxf(total, 0.001), 0.1),
        "slow_fps": snappedf(1000.0 / maxf(slow, 0.001), 0.1),
        "worst_ms": roundi(sorted[sorted.size() - 1]),
    }


## Where the camera is, as a tile, and what it has to draw.
func surroundings() -> Dictionary:
    var viewport := world.get_viewport()
    var view: Rect2 = viewport.get_canvas_transform().affine_inverse() * viewport.get_visible_rect()
    var tile: Vector2i = get_node("/root/VillageApi").world_to_tile(view.get_center())
    var sound := get_node_or_null("/root/Sound")
    return {
        "tile_x": tile.x,
        "tile_y": tile.y,
        "zoom": snappedf(viewport.get_canvas_transform().get_scale().x, 0.01),
        "trees": trees_in(view),
        "indoors": sound != null and bool(sound.indoors),
    }


## Placed trees whose foot is in view, or up to eight tiles below it, where the
## crown still reaches in. The still woods at the village's edge are not counted.
func trees_in(view: Rect2) -> int:
    var reach := view.grow_individual(2.0 * TILE, 0.0, 2.0 * TILE, 8.0 * TILE)
    var catalog := get_node_or_null("/root/Catalog")
    if catalog == null:
        return 0
    var count := 0
    for node in world.placed_objects.values():
        if not is_instance_valid(node) or not reach.has_point(node.position):
            continue
        if str(catalog.assets.get(str(node.get_meta("asset_id", "")), {}).get("category", "")) == "tree":
            count += 1
    return count


func device() -> Dictionary:
    var size := DisplayServer.window_get_size()
    var system := OS.get_name()
    for feature in ["web_android", "web_ios", "web_windows", "web_macos", "web_linuxbsd"]:
        if OS.has_feature(feature):
            system = feature
    return {
        "system": system,
        "width": size.x,
        "height": size.y,
        "gpu": RenderingServer.get_video_adapter_name().left(80),
    }


func _report(kind: String, detail: Dictionary) -> void:
    var events := get_node_or_null("/root/ClientEvents")
    if events != null:
        events.report(kind, detail)
