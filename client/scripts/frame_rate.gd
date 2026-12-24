extends Node
## Measures how smoothly the village runs on this player's device and reports it
## as a client event (LLM-1527), so the frame rate on a tablet is known without
## a player reading numbers off the screen.
##
## Play is cut into windows of WINDOW_SECONDS. Every REPORT_SECONDS of play the
## slowest window since the last report goes out as one `frame_rate` event, with
## where the camera was then, the zoom and how many trees were in view: a
## stutter that comes only among the trees must not be averaged away.

const WINDOW_SECONDS := 20.0
const REPORT_SECONDS := 180.0
## The first report comes sooner, so a short visit is measured too.
const FIRST_REPORT_SECONDS := 60.0
## The game loads its art and the village fades in; none of that is play.
const SETTLE_SECONDS := 15.0
## A longer gap is a browser tab in the background, not a slow frame.
const AWAY_SECONDS := 1.0
const TILE := 32.0

var world: Node2D = null
## How a report goes out; a test puts its own here.
var report: Callable = _report

var _last_usec := 0
var _settle_left := SETTLE_SECONDS
var _report_left := FIRST_REPORT_SECONDS
var _frames := PackedFloat32Array()  # ms of each frame of the current window
var _window := 0.0
var _slowest := {}


func _process(_delta: float) -> void:
    # The real clock: Godot caps and smooths the delta it hands out.
    var now := Time.get_ticks_usec()
    var seconds := (now - _last_usec) / 1000000.0
    var first := _last_usec == 0
    _last_usec = now
    if not first:
        tick(seconds)


func tick(seconds: float) -> void:
    if seconds > AWAY_SECONDS:
        # Back from another tab or a sleeping screen: start the window anew.
        _start_window()
        return
    if _settle_left > 0.0:
        _settle_left -= seconds
        return
    _frames.append(seconds * 1000.0)
    _window += seconds
    _report_left -= seconds
    if _window < WINDOW_SECONDS:
        return
    var measured := summary(_frames)
    if _slowest.is_empty() or measured["slow_fps"] < _slowest["slow_fps"]:
        measured.merge(_surroundings())
        _slowest = measured
    _start_window()
    if _report_left <= 0.0:
        _report_left = REPORT_SECONDS
        _slowest.merge(_device())
        report.call("frame_rate", _slowest)
        _slowest = {}


func _start_window() -> void:
    _frames.clear()
    _window = 0.0


## fps: frames a second over the window. slow_fps: the rate its slowest
## twentieth stays under, which is what a player feels as stutter. worst_ms: the
## longest single frame.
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


## Where the camera is, as a map tile, and what it has to draw.
func _surroundings() -> Dictionary:
    var viewport := world.get_viewport()
    var view: Rect2 = viewport.get_canvas_transform().affine_inverse() * viewport.get_visible_rect()
    var middle := (view.get_center() / TILE).floor()
    var sound := get_node_or_null("/root/Sound")
    return {
        "tile_x": int(middle.x) + int(world.pad_x),
        "tile_y": int(middle.y) + int(world.pad_y),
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


func _device() -> Dictionary:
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
