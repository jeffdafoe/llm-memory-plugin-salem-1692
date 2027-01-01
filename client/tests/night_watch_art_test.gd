extends SceneTree

## Headless harness for the pictures of the night watch (LLM-1622): the packed table fits
## the sheet and the rules. Nothing is drawn.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/night_watch_art_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const Watch = preload("res://scripts/night_watch.gd")
const Art = preload("res://scripts/night_watch_art.gd")
const Cells = preload("res://scripts/night_watch_cells.gd")
const MoreCells = preload("res://scripts/night_watch_more_cells.gd")
const FACINGS := ["south", "north", "east", "west"]

var _checks := 0
var _failures := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _every_picture_is_on_the_sheet(Cells.SHEET, Cells.CELLS, Cells.FRAMES)
    _every_picture_is_on_the_sheet(MoreCells.SHEET, MoreCells.CELLS, MoreCells.FRAMES)
    _nobody_is_on_both()
    _everybody_has_every_movement()
    _they_take_as_long_as_the_rules()
    _a_jump_goes_all_the_way()
    _looks_and_facings()
    print("\n[night_watch_art_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0 and _checks > 0:
        print("[night_watch_art_test] ALL PASS")
        quit(0)
    else:
        quit(1)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _every_picture_is_on_the_sheet(path: String, cells: Array, frames: Dictionary) -> void:
    var sheet: Texture2D = load(path)
    _check("%s loads" % path, sheet != null, true)
    if sheet == null:
        return
    # The table is in px of the drawings, and the sheet is finer.
    var all := Rect2(Vector2.ZERO, sheet.get_size() / Cells.DENSITY)
    var count: int = cells.size() / 6
    var used := {}
    var outside := 0
    for who in frames:
        for move in frames[who]:
            for toward in frames[who][move]:
                for f in frames[who][move][toward]:
                    used[f[0]] = true
                    if f[0] < 0 or f[0] >= count or f[1] <= 0:
                        outside += 1
                        continue
                    var c: int = f[0] * 6
                    var r := Rect2(cells[c], cells[c + 1], cells[c + 2], cells[c + 3])
                    if not all.encloses(r) or not r.has_area():
                        outside += 1
    _check("none is outside of it", outside, 0)
    _check("each one is used", used.size(), count)
    _check("no larger than a tablet takes", maxf(sheet.get_width(), sheet.get_height()) <= 4096.0, true)
    # Shown small, on a tablet and on the bars, it would shimmer without them.
    _check("it has mipmaps", sheet.get_image().has_mipmaps(), true)
    for who in frames:
        var look := Art.look(who, frames[who].keys()[0], "south", 0.0)
        _check("%s is taken from it" % who, look.sheet, path)
        _check("%s is finer than its place" % who, look.region.size, look.at.size * Cells.DENSITY)


func _nobody_is_on_both() -> void:
    for who in MoreCells.FRAMES:
        _check("%s is on one sheet" % who, Cells.FRAMES.has(who), false)


func _everybody_has_every_movement() -> void:
    for kind in Watch.ANIMALS:
        _check("%s has a look" % kind, Art.LOOKS.has(kind), true)
        for who in Art.LOOKS.get(kind, []):
            var moves := ["walk", "flee", "eat", "home"]
            if Watch.ANIMALS[kind]["jumps"]:
                moves.append("jump")
            for move in moves:
                _has(who, move)
    for who in ["raccoon", "groundhog"]:
        for move in ["walk", "flee", "eat", "home"]:
            _has(who, move)
        _check("%s eats as long" % who, is_equal_approx(Art.length(who, "eat"), Watch.EAT_TIME), true)
    for move in ["steal", "loot", "push", "innocent"]:
        _has("raccoon", move)
    for move in ["dig", "up"]:
        _has("groundhog", move)
    _has("pot_tipped", "lies", ["south", "west"])
    _has("heap", "lies", ["south"])
    for who in ["scarecrow", "scarecrow_snow"]:
        _has(who, "still", ["south"])
        _has(who, "gust", ["south"])
    for who in ["moses", "moses_cold"]:
        for move in ["waits", "fires", "loads"]:
            _has(who, move, ["south"])
    _has("apples_gone", "empty", ["south"])
    for part in [["raccoon", "steal", Watch.STEAL_TIME], ["raccoon", "push", Watch.PUSH_TIME], ["groundhog", "dig", Watch.DIG_TIME], ["groundhog", "up", Watch.DIG_TIME]]:
        _check("%s, %s takes as long as the rules" % [part[0], part[1]], absf(Art.length(part[0], part[1]) - part[2]) < 0.01, true)
    _has("crow", "fed")
    _has("dog", "run")
    for move in ["run", "back", "sit"]:
        _has("duck", move)
    for move in ["idle", "ready", "throw"]:
        _has("boy", move)
        _has("boy_cold", move)
    for who in ["kennel", "kennel_snow", "basket"]:
        _has(who, "home", ["south"])
        _has(who, "out", ["south"])
    _has("pot", "smoke", ["south"])
    _has("apple", "fly", ["south"])
    _has("acorn", "falls", ["south"])
    _has("stars", "two", ["south"])
    _has("stars", "three", ["south"])
    for who in ["corn0", "corn1"]:
        for season in ["spring", "summer", "autumn"]:
            for state in ["", "_shakes", "_gone"]:
                _has(who, season + state, ["south"])
    for sheaves in Watch.SHEAVES + 1:
        for who in ["crib", "crib_snow"]:
            _has(who, Art.crib_fill(sheaves, Watch.SHEAVES), ["south"])
            _has(who, Art.crib_fill(sheaves, Watch.SHEAVES) + "_shakes", ["south"])
    _check("the crib is full", Art.crib_fill(Watch.SHEAVES, Watch.SHEAVES), "fill4")
    _check("the last sheaf shows", Art.crib_fill(1, Watch.SHEAVES), "fill1")
    _check("and then none", Art.crib_fill(0, Watch.SHEAVES), "fill0")


func _has(who: String, move: String, facings: Array = FACINGS) -> void:
    for toward in facings:
        var there: bool = Art.moves_of(who).get(move, {}).has("east" if toward == "west" else toward)
        _check("%s, %s, %s" % [who, move, toward], there, true)
        if there:
            var p := Art.look(who, move, toward, 0.0)
            _check("%s, %s, %s stands on its place" % [who, move, toward], p.at.position.x < 0.0 and p.at.end.x > 0.0 and p.at.position.y < 0.0, true)


func _they_take_as_long_as_the_rules() -> void:
    for who in Cells.FRAMES.keys() + MoreCells.FRAMES.keys():
        for move in Art.moves_of(who):
            for toward in Art.moves_of(who)[move]:
                var ms := 0
                for f in Art.moves_of(who)[move][toward]:
                    ms += f[1]
                _check("%s, %s takes as long to the %s" % [who, move, toward], ms / 1000.0, Art.length(who, move))
    for kind in Watch.ANIMALS:
        for who in Art.LOOKS[kind]:
            _check("%s eats as long" % who, is_equal_approx(Art.length(who, "eat"), Watch.EAT_TIME), true)
    var jump: float = float(Watch.JUMP) / Watch.STRAIGHT / Watch.ANIMALS["deer"]["speed"]
    for who in Art.LOOKS["deer"]:
        _check("%s jumps as long" % who, absf(Art.length(who, "jump") - jump) < 0.01, true)
    for level in Watch.PIECES["apples"]:
        for who in ["boy", "boy_cold"]:
            _check("%s has thrown before the next one" % who, Art.length(who, "throw") <= level["every"], true)
    _check("the duck sits as long", absf(Art.length("duck", "sit") - Watch.SIT_TIME) < 0.01, true)


func _a_jump_goes_all_the_way() -> void:
    for who in Art.LOOKS["deer"]:
        for toward in FACINGS:
            _check("%s %s starts where it is" % [who, toward], Art.look(who, "jump", toward, 0.0, false).over, 0.0)
            _check("%s %s ends on the other side" % [who, toward], Art.look(who, "jump", toward, 9.0, false).over, 1.0)
    _check("a walk is no jump", Art.look("doe", "walk", "east", 0.0).over, -1.0)


func _looks_and_facings() -> void:
    _check("a deer keeps its look", Art.look_of("deer", 7), Art.look_of("deer", 7))
    for id in 9:
        _check("deer %d has one" % id, Cells.FRAMES.has(Art.look_of("deer", id)), true)
    _check("right", Art.facing(Vector2(1, 0)), "east")
    _check("left", Art.facing(Vector2(-1, 0)), "west")
    _check("down", Art.facing(Vector2(0, 1)), "south")
    _check("up", Art.facing(Vector2(0, -1)), "north")
    _check("a slanting way is seen from the side", Art.facing(Vector2(-1, 1)), "west")
    var east := Art.look("rabbit", "walk", "east", 0.1)
    var west := Art.look("rabbit", "walk", "west", 0.1)
    _check("west is the same picture", west.region, east.region)
    _check("mirrored", [east.mirrored, west.mirrored], [false, true])
    _check("about its place", west.at.position.x, -east.at.end.x)
    var thrown := Art.thrown_from("east")
    _check("he throws ahead", thrown.x > 0.0 and thrown.y < 0.0, true)
    _check("and mirrored", Art.thrown_from("west"), Vector2(-thrown.x, thrown.y))
    var round_trip := Art.length("dog", "run")
    _check("it loops", Art.look("dog", "run", "east", round_trip + 0.01).region, Art.look("dog", "run", "east", 0.01).region)
    _check("or stays on the last", Art.look("dog", "run", "east", 99.0, false).region, Art.look("dog", "run", "east", round_trip - 0.01).region)
