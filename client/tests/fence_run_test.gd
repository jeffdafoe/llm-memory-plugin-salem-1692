extends SceneTree

## Headless harness for the fence-run preview layout in client/scripts/editor.gd
## (LLM-637, neighbour-aware since LLM-638). _fence_run_tiles and
## _fence_piece_for are the client-side MIRROR of fenceRunTiles and
## fencePieceFor in engine/sim/fence.go: the engine decides the real pieces when
## the run is placed, the client only draws the rubber-band preview from the
## same layout. The two must agree or the preview lies — so the cases here are
## the engine's TestFenceRunTiles / TestFencePieceFor /
## TestFenceRunShapesResolveAsDrawn cases, tile for tile, tag for tag, plus the
## anchor arithmetic shared with sim.fenceSegmentPos.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/fence_run_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The editor script is instantiated off-tree via .new() so _ready() never
## fires (no ghost sprite, no world lookup); the functions under test are pure.

const TESTS := [
    "_test_piece_matrix",
    "_test_tiles_geometry",
    "_test_isolated_shapes_resolve_as_drawn",
    "_test_run_onto_existing_segment",
    "_test_join_matrix",
    "_test_joins_only_where_the_asset_has_them",
    "_test_snowy_piece",
    "_test_anchor_pos_fills_tile",
    "_test_a_larger_cell_lies_on_its_tile",
]

var _editor = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _editor = load("res://scripts/editor.gd").new()
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    _editor.free()
    print("\n[fence_run_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[fence_run_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        call(t)


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


func _seg(x: int, y: int, tag: String) -> Array:
    return [Vector2i(x, y), tag]


func _segments(a: Vector2i, b: Vector2i, existing: Dictionary = {}, joins: Array = []) -> Array:
    return _editor._fence_run_segments(a, b, existing, joins)


## The engine's TestFencePieceFor matrix, row for row.
func _test_piece_matrix() -> void:
    var cases := [
        [false, false, false, false, "fence-post"],
        [false, true, false, false, "fence-end-left"],
        [false, false, false, true, "fence-end-right"],
        [false, false, true, false, "fence-v-top"],
        [true, false, false, false, "fence-v-bottom"],
        [false, true, false, true, "fence-h"],
        [true, false, true, false, "fence-v"],
        [false, true, true, false, "fence-corner-tl"],
        [false, false, true, true, "fence-corner-tr"],
        [true, true, false, false, "fence-corner-bl"],
        [true, false, false, true, "fence-corner-br"],
        [true, true, false, true, "fence-h"],
        [false, true, true, true, "fence-h"],
        [true, true, true, true, "fence-h"],
        [true, true, true, false, "fence-v"],
        [true, false, true, true, "fence-v"],
    ]
    for c in cases:
        _check("piece n=%s e=%s s=%s w=%s" % [c[0], c[1], c[2], c[3]], _editor._fence_piece_for(c[0], c[1], c[2], c[3]), c[4])
    _done()


func _test_tiles_geometry() -> void:
    _check("1x1", _editor._fence_run_tiles(Vector2i(5, 5), Vector2i(5, 5)), [Vector2i(5, 5)])
    _check("4x1", _editor._fence_run_tiles(Vector2i(5, 5), Vector2i(8, 5)), [Vector2i(5, 5), Vector2i(6, 5), Vector2i(7, 5), Vector2i(8, 5)])
    _check("1x4 bottom-up", _editor._fence_run_tiles(Vector2i(5, 8), Vector2i(5, 5)), [Vector2i(5, 5), Vector2i(5, 6), Vector2i(5, 7), Vector2i(5, 8)])
    _check("4x3 from bottom-right", _editor._fence_run_tiles(Vector2i(8, 7), Vector2i(5, 5)), [
        Vector2i(5, 5), Vector2i(6, 5), Vector2i(7, 5), Vector2i(8, 5),
        Vector2i(5, 6), Vector2i(8, 6),
        Vector2i(5, 7), Vector2i(6, 7), Vector2i(7, 7), Vector2i(8, 7)])
    _check("2x2", _editor._fence_run_tiles(Vector2i(5, 5), Vector2i(6, 6)), [Vector2i(5, 5), Vector2i(6, 5), Vector2i(5, 6), Vector2i(6, 6)])
    _done()


## An isolated run resolves to exactly the hand-drawn vocabulary.
func _test_isolated_shapes_resolve_as_drawn() -> void:
    _check("post", _segments(Vector2i(5, 5), Vector2i(5, 5)), [_seg(5, 5, "fence-post")])
    _check("line", _segments(Vector2i(5, 5), Vector2i(8, 5)),
        [_seg(5, 5, "fence-end-left"), _seg(6, 5, "fence-h"), _seg(7, 5, "fence-h"), _seg(8, 5, "fence-end-right")])
    _check("vertical bottom-up", _segments(Vector2i(5, 8), Vector2i(5, 5)),
        [_seg(5, 5, "fence-v-top"), _seg(5, 6, "fence-v"), _seg(5, 7, "fence-v"), _seg(5, 8, "fence-v-bottom")])
    _check("ring from bottom-right", _segments(Vector2i(8, 7), Vector2i(5, 5)), [
        _seg(5, 5, "fence-corner-tl"), _seg(6, 5, "fence-h"), _seg(7, 5, "fence-h"), _seg(8, 5, "fence-corner-tr"),
        _seg(5, 6, "fence-v"), _seg(8, 6, "fence-v"),
        _seg(5, 7, "fence-corner-bl"), _seg(6, 7, "fence-h"), _seg(7, 7, "fence-h"), _seg(8, 7, "fence-corner-br")])
    _check("2x2 is four corners", _segments(Vector2i(5, 5), Vector2i(6, 6)),
        [_seg(5, 5, "fence-corner-tl"), _seg(6, 5, "fence-corner-tr"), _seg(5, 6, "fence-corner-bl"), _seg(6, 6, "fence-corner-br")])
    _done()


## The LLM-638 case: a vertical line drawn down from the right end of an
## existing horizontal line (10..16, 10). The shared tile is not drawn; the new
## tiles resolve against it (engine TestPlaceFenceRun_ConnectsToExistingRun).
func _test_run_onto_existing_segment() -> void:
    var existing := {}
    for x in range(10, 17):
        existing[Vector2i(x, 10)] = true
    var got := _segments(Vector2i(13, 10), Vector2i(13, 13), existing)
    _check("attached vertical draws only the new tiles, resolved against the line", got,
        [_seg(13, 11, "fence-v"), _seg(13, 12, "fence-v"), _seg(13, 13, "fence-v-bottom")])
    # A ring whose top edge lies on the line: the shared side is skipped, the
    # new corners read the line as their N neighbour.
    var pen := _segments(Vector2i(12, 10), Vector2i(14, 12), existing)
    _check("pen attached to a line", pen,
        [_seg(12, 11, "fence-v"), _seg(14, 11, "fence-v"), _seg(12, 12, "fence-corner-bl"), _seg(13, 12, "fence-h"), _seg(14, 12, "fence-corner-br")])
    _check("retracing draws nothing", _segments(Vector2i(10, 10), Vector2i(16, 10), existing), [])
    _done()


## The engine's TestFenceJoins matrix: all sixteen, by the neighbors' bits (1 north, 2 east,
## 4 south, 8 west).
func _test_join_matrix() -> void:
    var want := {11: "fence-tee-n", 7: "fence-tee-e", 14: "fence-tee-s", 13: "fence-tee-w", 15: "fence-cross"}
    for ways in 16:
        _check("join of %d" % ways, _editor._fence_join_for(ways & 1 != 0, ways & 2 != 0, ways & 4 != 0, ways & 8 != 0), want.get(ways, ""))
    _done()


## A line drawn across the ends of two others, which leaves one tile between them: a cross.
func _test_joins_only_where_the_asset_has_them() -> void:
    var existing := {Vector2i(11, 9): true, Vector2i(11, 11): true, Vector2i(13, 9): true}
    var a := Vector2i(10, 10)
    var b := Vector2i(14, 10)
    _check("with join art", _segments(a, b, existing, ["fence-h", "fence-cross", "fence-tee-n"]),
        [_seg(10, 10, "fence-end-left"), _seg(11, 10, "fence-cross"), _seg(12, 10, "fence-h"), _seg(13, 10, "fence-tee-n"), _seg(14, 10, "fence-end-right")])
    _check("with art for the odd tiles, of a piece and a join", _segments(a, b, existing, ["fence-h", "fence-h-odd", "fence-cross", "fence-cross-odd", "fence-tee-n"]),
        [_seg(10, 10, "fence-end-left"), _seg(11, 10, "fence-cross-odd"), _seg(12, 10, "fence-h"), _seg(13, 10, "fence-tee-n"), _seg(14, 10, "fence-end-right")])
    _check("north of the first row", _segments(Vector2i(0, -3), Vector2i(2, -3), {}, ["fence-h-odd", "fence-end-left-odd"]),
        [_seg(0, -3, "fence-end-left-odd"), _seg(1, -3, "fence-h"), _seg(2, -3, "fence-end-right")])
    _check("without", _segments(a, b, existing),
        [_seg(10, 10, "fence-end-left"), _seg(11, 10, "fence-h"), _seg(12, 10, "fence-h"), _seg(13, 10, "fence-h"), _seg(14, 10, "fence-end-right")])
    _done()


## The preview takes the piece with snow only in snow, and in either order of the states.
func _test_snowy_piece() -> void:
    var catalog = load("res://scripts/catalog.gd").new()
    var plain := {"state": "h", "tags": ["fence-h"]}
    var snow := {"state": "winter-snowy-h", "tags": ["fence-h", "season-winter-snowy"]}
    var autumn := {"state": "autumn-h", "tags": ["fence-h", "season-autumn"]}
    var cross := {"state": "cross", "tags": ["fence-cross"]}
    var snow_cross := {"state": "winter-snowy-cross", "tags": ["fence-cross", "season-winter-snowy"]}
    catalog.assets = {"zigzag": {"states": [plain, snow, cross, snow_cross]}, "turned": {"states": [snow, autumn, plain]}, "ranch": {"states": [plain]},
        "snow only": {"states": [plain, snow_cross]}}
    for id in ["zigzag", "turned"]:
        _check("%s without snow" % id, catalog.get_fence_state(id, "fence-h", false), plain)
        _check("%s in snow" % id, catalog.get_fence_state(id, "fence-h", true), snow)
    _check("a fence without snow art, in snow", catalog.get_fence_state("ranch", "fence-h", true), plain)
    _check("no such piece", catalog.get_fence_state("ranch", "fence-cross", true), null)
    _check("no such asset", catalog.get_fence_state("gone", "fence-h", true), null)
    _check("the pieces it has", catalog.get_fence_tags("zigzag"), ["fence-h", "fence-cross"])
    _check("a join for the snow alone is none", catalog.get_fence_tags("snow only"), ["fence-h"])
    catalog.free()
    _done()


## The sprite's top-left (anchor position minus anchor fraction × 16px × scale 2)
## must be the tile origin, and the position must floor back to the same tile —
## the engine stamps the obstacle on floor(pos / 32).
func _test_anchor_pos_fills_tile() -> void:
    var asset := {"anchor_x": 0.5, "anchor_y": 0.85}
    var pos: Vector2 = _editor._fence_tile_anchor_pos(Vector2i(3, 7), asset)
    var top_left := pos - Vector2(0.5 * 32.0, 0.85 * 32.0)
    _check("sprite top-left is the tile origin", top_left.is_equal_approx(Vector2(96, 224)), true)
    _check("anchor floors to its own tile", Vector2i(int(floor(pos.x / 32.0)), int(floor(pos.y / 32.0))), Vector2i(3, 7))
    _done()


## The zigzag rail fence (LLM-1634): cells of 48x56 on a tile of 32, 8 px over each side, 21
## above and 3 below, on whole pixels.
func _test_a_larger_cell_lies_on_its_tile() -> void:
    var pos: Vector2 = _editor._fence_tile_anchor_pos(Vector2i(3, 7), {"anchor_x": 0.5, "anchor_y": 0.875})
    _check("its top-left", pos - Vector2(48 * 0.5, 56 * 0.875), Vector2(96 - 8, 224 - 21))
    _check("its own tile", Vector2i(int(floor(pos.x / 32.0)), int(floor(pos.y / 32.0))), Vector2i(3, 7))
    _done()
