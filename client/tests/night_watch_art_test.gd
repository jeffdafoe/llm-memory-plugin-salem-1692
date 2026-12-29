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
const FACINGS := ["south", "north", "east", "west"]

var _checks := 0
var _failures := 0


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _every_picture_is_on_the_sheet()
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


func _every_picture_is_on_the_sheet() -> void:
    var sheet: Texture2D = load(Cells.SHEET)
    _check("the sheet loads", sheet != null, true)
    if sheet == null:
        return
    var all := Rect2(Vector2.ZERO, sheet.get_size())
    var count: int = Cells.CELLS.size() / 6
    var used := {}
    var outside := 0
    for who in Cells.FRAMES:
        for move in Cells.FRAMES[who]:
            for toward in Cells.FRAMES[who][move]:
                for f in Cells.FRAMES[who][move][toward]:
                    used[f[0]] = true
                    if f[0] < 0 or f[0] >= count or f[1] <= 0:
                        outside += 1
                        continue
                    var c: int = f[0] * 6
                    var r := Rect2(Cells.CELLS[c], Cells.CELLS[c + 1], Cells.CELLS[c + 2], Cells.CELLS[c + 3])
                    if not all.encloses(r) or not r.has_area():
                        outside += 1
    _check("none is outside of it", outside, 0)
    _check("each one is used", used.size(), count)


func _everybody_has_every_movement() -> void:
    for kind in Watch.ANIMALS:
        _check("%s has a look" % kind, Art.LOOKS.has(kind), true)
        for who in Art.LOOKS.get(kind, []):
            var moves := ["walk", "flee", "eat", "home"]
            if Watch.ANIMALS[kind]["jumps"]:
                moves.append("jump")
            for move in moves:
                _has(who, move)
    _has("crow", "fed")
    _has("dog", "run")
    for move in ["run", "back", "sit"]:
        _has("duck", move)
    for move in ["idle", "ready", "throw"]:
        _has("boy", move)
    for who in ["kennel", "basket"]:
        _has(who, "home")
        _has(who, "out")
    _has("pot", "smoke")
    _has("apple", "fly")


func _has(who: String, move: String) -> void:
    for toward in FACINGS:
        var there: bool = Cells.FRAMES.get(who, {}).get(move, {}).has("east" if toward == "west" else toward)
        _check("%s, %s, %s" % [who, move, toward], there, true)
        if there:
            var p := Art.look(who, move, toward, 0.0)
            _check("%s, %s, %s stands on its place" % [who, move, toward], p.at.position.x < 0.0 and p.at.end.x > 0.0 and p.at.position.y < 0.0, true)


func _they_take_as_long_as_the_rules() -> void:
    for kind in Watch.ANIMALS:
        for who in Art.LOOKS[kind]:
            _check("%s eats as long" % who, is_equal_approx(Art.length(who, "eat"), Watch.EAT_TIME), true)
    var jump: float = float(Watch.JUMP) / Watch.STRAIGHT / Watch.ANIMALS["deer"]["speed"]
    for who in Art.LOOKS["deer"]:
        _check("%s jumps as long" % who, absf(Art.length(who, "jump") - jump) < 0.01, true)
    for level in Watch.PIECES["apples"]:
        _check("the boy has thrown before the next one", Art.length("boy", "throw") <= level["every"], true)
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
