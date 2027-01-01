extends Control
## The field of the night watch, drawn (LLM-1622). It plays a watch (night_watch.gd) and
## shows it: the ground and the woods in the village's season, the corn, the pieces, the
## animals, the apples and the smoke. No buttons and no choices: those are the panel's.
##
##   stage.open(watch, "winter", true)
##   stage.advance(delta)          # each frame; or set playing and it does so itself
##   stage.refresh()               # after a piece was put up or sold while it does not play
##
## Everything on it is a Picture, a part of a sheet and where it goes. pictures() makes the
## list from the state of the watch, and _draw() only paints it. So the tests can look at
## all that would be drawn, without a window.
##
## Places in the watch are in cells; here a cell is CELL px, and the whole is stretched to
## the size of this control. The sheets have more pixels than that (Cells.DENSITY), so that
## the pictures are still fine when the field is large. To the right of the watch's field are
## MARGIN more columns, where the corn stands: nobody walks there and nothing is built there.

const Watch = preload("res://scripts/night_watch.gd")
const Art = preload("res://scripts/night_watch_art.gd")
const Cells = preload("res://scripts/night_watch_cells.gd")
const VillageEdge = preload("res://scripts/village_edge.gd")
const Terrain = preload("res://scripts/terrain_renderer.gd")
const Smoke = preload("res://scripts/chimney_smoke.gd")

const CELL := 32.0
const MARGIN := 2
## Who stands on a cell stands a little below its middle.
const FOOT := 10.0
## The grass on the ground's atlas.
const GRASS := Rect2(512, 512, 512, 512)

const CROW_HEIGHT := 24.0
## How high over its place an animal takes an apple.
const MOUTH := {"rabbit": 16.0, "crow": 22.0, "deer": 34.0, "raccoon": 26.0, "groundhog": 30.0}
const THROW_HEIGHT := 14.0
## The mark of a piece's level, by level.
const STARS := ["", "two", "three"]
const SHAKE_TIME := 0.6
const ACORN_TIME := 0.8
## Cells a second at which the feet of the dog do not slide (field.py, dog_run).
const DOG_STEPS := 6.0

## One animal of a group thinks of corn, once it has been here for a bit (Jeff, 2026-12-29).
const THINKS_AFTER := 1.3
const THINKS_UNTIL := 3.0  # later it has other worries
const THINKS_FOR := 1.0
const THINKS_AGAIN := 5.0
const HEAD := {"rabbit": Vector2(12, -40), "crow": Vector2(14, -46), "deer": Vector2(26, -56), "raccoon": Vector2(16, -46), "groundhog": Vector2(10, -50)}
## Half the width of its shadow.
const WIDE := {"rabbit": 10.0, "crow": 10.0, "deer": 16.0, "raccoon": 14.0, "groundhog": 12.0}

## A heap of earth stays where a groundhog went down or came up, for so many seconds.
const HEAP_TIME := 14.0
const HEAP_FADES := 3.0
## A raccoon that comes past above or below a boy or a pot steps up beside it: its tricks are
## painted from the side. So far, in cells, and in so much of a second.
const STEPS_UP := Vector2(0.85, 0.5)
const STEP_UP_TIME := 0.25

## A piece that is being made better is pale, with a ring over it that fills.
const BUSY := Color(0.82, 0.85, 0.92, 0.5)
## Not the gold of the reach, the cards and the shot (Jeff, 2027-01-01).
const RING := Color(0.76, 0.52, 1.0)
const RING_BACK := Color(0.10, 0.07, 0.04, 0.7)
const RING_R := 9.0
## Moses's shot: the field is lit for a moment, and a wave goes out as far as it is heard.
const FLASH := Color(1.0, 0.95, 0.80, 0.38)
const FLASH_TIME := 0.3
const WAVE_TIME := 0.45
const WAVE := Color(1.0, 0.93, 0.72, 0.8)

const PUFFS := 16
const PUFF_TIME := 4.5
const PUFF_TINT := Color(0.86, 0.87, 0.88, 0.5)
const PUFF_TINT_ON_SNOW := Color(0.42, 0.44, 0.48, 0.42)
const SHADOW := Color(0.08, 0.12, 0.10, 0.24)

## Where the woods stand, in cells: [tree, x, y of its foot]. Behind the field large ones,
## in front of it only small ones, which hide nothing.
const TREES := [
    ["hemlock-1@s", 0.3, 1.2], ["white-pine-2@s", 1.8, 0.9], ["red-oak-1@s", 3.8, 0.8], ["hemlock-2@s", 5.6, 1.0],
    ["paper-birch-1@s", 7.0, 0.8], ["white-pine-3@s", 8.3, 0.9], ["hemlock-3@s", 10.0, 0.9], ["sugar-maple-1@s", 11.8, 0.8],
    ["white-pine-1@s", 13.6, 0.9], ["hemlock-1@s", 15.4, 1.0], ["paper-birch-3@s", 17.1, 0.8], ["white-pine-2@s", 18.6, 0.9],
    ["hemlock-2@s", 20.4, 0.9], ["red-oak-3@s", 22.4, 0.8], ["white-pine-3@s", 23.8, 1.0],
    # Between the gaps only small ones too: a large one would hide the gap behind it.
    ["sapling-hemlock-1", 0.1, 3.3], ["sapling-white-pine-1", 0.65, 3.4], ["sapling-hemlock-1", 1.1, 3.62], ["sapling-white-pine-1", 0.2, 3.75],
    ["sapling-hemlock-1", 0.7, 3.95],
    ["sapling-white-pine-1", 0.1, 7.3], ["sapling-hemlock-1", 0.65, 7.4], ["sapling-white-pine-1", 1.1, 7.62], ["sapling-hemlock-1", 0.2, 7.75],
    ["sapling-white-pine-1", 0.7, 7.95],
]
## Each gap in the woods is a dark opening, so far into the field, and the eyes of those who
## come next shine in it (LLM-1720).
const GAP_DEEP := 1.5
const GAP_DARK := Color(0.03, 0.07, 0.07, 0.88)
const GAP_DARK_ON_SNOW := Color(0.09, 0.13, 0.17, 0.8)
const EYES_FADE := 0.5  # seconds until they are there, or gone
const SMALL_TREES := ["sapling-hemlock-1", "sapling-white-pine-1"]


class Picture:
    extends RefCounted
    var who := ""  # as in the table of night_watch_cells.gd, or "tree" or "puff"
    var move := ""
    var sheet := ""  # the path of its texture
    var region := Rect2()
    var at := Rect2()  # in px of the field, before it is stretched
    var mirrored := false
    var tint := Color.WHITE
    var depth := 0.0  # the ground that it stands on: who stands lower is nearer


## What the stage remembers of somebody from one frame to the next.
class Actor:
    extends RefCounted
    var facing := "east"
    var seconds := 0.0  # of the movement
    var was := Vector2.ZERO


## An apple on its way: where it left the sling, and where the mouth is, or last was.
class Flight:
    extends RefCounted
    var from := Vector2.ZERO
    var to := Vector2.ZERO


## The watch has ended. Sent when the stage is done with that frame, so that whoever hears
## it may open the next one at once.
signal over(won: bool)
## Moses has paid for a wave.
signal paid(acorns: int)
## A raccoon has pushed a smoke pot over.
signal pot_fell()

var watch: Watch = null
var season := "summer"
var snowy := false
## Plays by itself while this is on.
var playing := false
## The cell where the player aims a fence, -1 for none. It does not stand there yet, but the
## fences beside it already reach over to it.
var joining := -1:
    set(cell):
        if cell != joining:
            joining = cell
            queue_redraw()

var clock := 0.0

var _actors := {}  # by "a<id>" for animals and "r<piece>/<n>" for runners
var _flights := {}  # Watch.Apple -> Flight
var _woods: Array[Picture] = []  # they do not change while a watch is open
var _gusts := {}  # piece id of a scarecrow -> when the wind caught it
var _fired := -100.0  # when Moses fired, where, and how far it is heard
var _fired_by := -1  # the piece: sold, and bought again, he has not fired
var _fired_from := Vector2.ZERO
var _fired_far := 0.0
var _boys := {}  # piece id -> {"at": when he threw, "facing": where to}
var _eaten := {}  # which of the sheaves are gone: index -> when
var _acorns: Array[Dictionary] = []
var _heaps: Array[Dictionary] = []  # {"pos", "since"}
var _pushed := {}  # piece id of a pot -> whether it was pushed over to the west
var _shaken := -100.0  # when somebody was last at the crib
var _eyes := PackedFloat32Array()  # for each gap in the woods, how much of the eyes one sees
var _thinker := -1
var _thought_at := -100.0
var _came := {}  # animal id -> when it came
var _textures := {}
## The ground, behind all the rest. It is the village's and not finer, so it keeps its hard
## pixels, while the pictures on it are smoothed.
var _floor: Control = null


func _init() -> void:
    texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    _floor = Control.new()
    _floor.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    _floor.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _floor.show_behind_parent = true
    _floor.set_anchors_preset(Control.PRESET_FULL_RECT)
    _floor.draw.connect(_draw_floor)
    add_child(_floor)


func open(new_watch: Watch, new_season: String, snow_lies: bool) -> void:
    watch = new_watch
    season = new_season
    snowy = snow_lies
    clock = 0.0
    # What happened before is in the state of the watch already.
    watch.take_events()
    _actors.clear()
    _flights.clear()
    _woods.clear()
    _add_woods(_woods)
    _boys.clear()
    _gusts.clear()
    _fired = -100.0
    _eaten.clear()
    _acorns.clear()
    _heaps.clear()
    _pushed.clear()
    joining = -1
    _came.clear()
    _shaken = -100.0
    _thinker = -1
    _thought_at = -100.0
    # A watch that is carried on has lost some already.
    for i in Watch.SHEAVES - watch.sheaves:
        _lose_sheaf(Vector2(watch.cols, watch.rows / 2.0), -100.0)
    _follow_apples()
    _eyes.clear()
    _eyes.resize(watch.gaps.size())
    _look_out(INF)
    show_again()


## Draw it again. Whoever changes the watch while it does not play must ask for it.
func refresh() -> void:
    # What is built on a heap of earth takes it away for good.
    _heaps = _heaps.filter(func(h: Dictionary) -> bool: return watch.ground[watch.cell_at(h["pos"])] == Watch.Ground.OPEN)
    queue_redraw()


func _process(delta: float) -> void:
    if playing and watch != null:
        advance(delta)


## The size of the field in its own px.
func field_size() -> Vector2:
    return Vector2(watch.cols + MARGIN, watch.rows) * CELL


## How much the field is stretched. It keeps its shape.
func stretch() -> float:
    if watch == null:
        return 0.0
    var whole := field_size()
    return minf(size.x / whole.x, size.y / whole.y)


## Which cell of the watch is at this place of the control, or -1.
func cell_under(place: Vector2) -> int:
    var by := stretch()
    if by <= 0.0:
        return -1
    return watch.cell_at(place / by / CELL)


func advance(delta: float) -> void:
    clock += delta
    var before := watch.state
    watch.update(delta)
    for e in watch.take_events():
        _on_event(e)
    _move_on(delta)
    _look_out(delta)
    _follow_apples()
    _think()
    _acorns = _acorns.filter(func(c: Dictionary) -> bool: return clock - c["since"] < ACORN_TIME)
    _heaps = _heaps.filter(func(h: Dictionary) -> bool: return clock - h["since"] < HEAP_TIME)
    refresh()
    if before == Watch.State.ON and watch.state != Watch.State.ON:
        over.emit(watch.state == Watch.State.WON)


func _on_event(e: Dictionary) -> void:
    match e["what"]:
        "throw":
            var p: Watch.Piece = watch.piece_at(watch.cell_at(e["pos"]))
            if p != null:
                _boys[p.id] = {"at": clock, "facing": Art.facing(e["to"] - p.pos)}
        "gust":
            var crow: Watch.Piece = watch.piece_at(watch.cell_at(e["pos"]))
            if crow != null:
                _gusts[crow.id] = clock
        "fire":
            _fired = clock
            _fired_by = e["by"]
            _fired_from = e["pos"]
            _fired_far = e["reach"]
        "pay":
            paid.emit(e["acorns"])
        "home":
            _acorns.append({"pos": e["pos"], "since": clock})
        "under", "up":
            _heaps.append({"pos": e["pos"], "since": clock})
        "tipped":
            var pot: Watch.Piece = watch.piece_at(watch.cell_at(e["pos"]))
            if pot != null:
                _pushed[pot.id] = e["from"].x > pot.pos.x + 0.1
            pot_fell.emit()
        "ate":
            _shaken = clock
            _lose_sheaf(e["pos"], clock)


# --- Who does what -----------------------------------------------------------


func _actor(key: String, pos: Vector2) -> Actor:
    if not _actors.has(key):
        var fresh := Actor.new()
        fresh.was = pos
        # Not all in step.
        fresh.seconds = fmod(hash(key) % 1000 / 700.0, 1.4)
        _actors[key] = fresh
    return _actors[key]


func _move_on(delta: float) -> void:
    var here := {}
    # After the end no animal, dog or duck goes on but those on their way home: the rules
    # move nobody else, and they would run on the spot. The wind and the smoke go on.
    var stepping := delta if watch.state == Watch.State.ON else 0.0
    for a in watch.animals:
        if not _came.has(a.id):
            _came[a.id] = clock
        var key := "a%d" % a.id
        here[key] = true
        var actor := _actor(key, a.pos)
        actor.seconds += stepping * a.slow
        if a.flies:
            _turn(actor, a.land - a.pos if a.scare_left <= 0.0 else Vector2.LEFT)
        elif a.next >= 0:
            _turn(actor, watch.middle(a.next) - a.pos)
        actor.was = a.pos
    for a in watch.leaving:
        var key := "a%d" % a.id
        here[key] = true
        var actor := _actor(key, a.pos)
        actor.seconds += delta
        actor.facing = "west"
    for p in watch.pieces:
        for i in p.runners.size():
            var r: Watch.Runner = p.runners[i]
            var key := "r%d/%d" % [p.id, i]
            here[key] = true
            var actor := _actor(key, r.pos)
            # The dog's steps are drawn for its DOG_STEPS, and an improved dog is faster.
            actor.seconds += stepping * (watch.stats(p)["speed"] / DOG_STEPS if p.kind == "dog" else 1.0)
            _turn(actor, r.pos - actor.was)
            actor.was = r.pos
    for key in _actors.keys():
        if not here.has(key):
            _actors.erase(key)
    for id in _boys.keys():
        if clock - _boys[id]["at"] > 2.0:
            _boys.erase(id)
    for id in _gusts.keys():
        if clock - _gusts[id] > 3.0:
            _gusts.erase(id)
    for id in _came.keys():
        if not here.has("a%d" % id):
            _came.erase(id)


## The eyes come up in the gaps of the next wave, and go out when it comes.
func _look_out(delta: float) -> void:
    var awaited := watch.awaited()
    for gap in _eyes.size():
        _eyes[gap] = move_toward(_eyes[gap], 1.0 if awaited.has(gap) else 0.0, delta / EYES_FADE)


func _turn(actor: Actor, way: Vector2) -> void:
    if way.length_squared() > 0.000001:
        actor.facing = Art.facing(way)


func _follow_apples() -> void:
    var flying := {}
    for apple in watch.apples:
        flying[apple] = true
        var a := apple.target
        if not _flights.has(apple):
            var fresh := Flight.new()
            # It was thrown in this very frame, so the boy still faces the way he threw it.
            var boy: Watch.Piece = watch.piece_at(watch.cell_at(apple.from))
            var facing := Art.facing(apple.to - apple.from)
            if boy != null and _boys.has(boy.id):
                facing = _boys[boy.id]["facing"]
            fresh.from = _ground(apple.from) - Vector2(5, 0) + Art.thrown_from(facing)
            fresh.to = _mouth(a)
            _flights[apple] = fresh
        elif not a.gone:
            _flights[apple].to = _mouth(a)
    for apple in _flights.keys():
        if not flying.has(apple):
            _flights.erase(apple)


func _mouth(a: Watch.Animal) -> Vector2:
    return _ground(_place(a)) - Vector2(0, MOUTH[a.kind] + _height(a))


## The first of a group that has been here long enough has the thought for all of them.
func _think() -> void:
    if clock - _thought_at < THINKS_AGAIN or watch.state != Watch.State.ON:
        return
    for a in watch.animals:
        var here: float = clock - _came.get(a.id, clock)
        var busy := a.jumping or a.trick != Watch.Trick.NONE
        if here >= THINKS_AFTER and here <= THINKS_UNTIL and a.eat_left <= 0.0 and a.scare_left <= 0.0 and not busy:
            _thinker = a.id
            _thought_at = clock
            return


# --- The corn ----------------------------------------------------------------


func cold() -> bool:
    return season == "winter"


## Where the sheaves stand, in cells: three rows deep behind the last column.
static func sheaf_place(i: int, rows: int) -> Vector2:
    @warning_ignore("integer_division")
    var row := i / 3
    return Vector2(21.45 + i % 3 * 0.95 + row % 2 * 0.25, rows / 2.0 + (row - 3) * 1.18 + (i * 7 % 3 - 1) * 0.16)


## The one nearest to that place is the one that is gone.
func _lose_sheaf(pos: Vector2, when: float) -> void:
    var best := -1
    var best_far := INF
    for i in Watch.SHEAVES:
        var far := sheaf_place(i, watch.rows).distance_squared_to(pos)
        if not _eaten.has(i) and far < best_far:
            best = i
            best_far = far
    if best >= 0:
        _eaten[best] = when


# --- What is to be drawn -----------------------------------------------------


## All pictures of this moment, the farthest first.
func pictures() -> Array[Picture]:
    var out: Array[Picture] = _woods.duplicate()
    _add_eyes(out)
    _add_corn(out)
    _add_heaps(out)
    _add_pieces(out)
    _add_animals(out)
    _add_runners(out)
    out.sort_custom(func(a: Picture, b: Picture) -> bool: return a.depth < b.depth)
    # What is in the air is in front of everything.
    _add_smoke(out)
    _add_apples(out)
    _add_acorns(out)
    _add_thought(out)
    return out


## Where a shadow lies: [middle, half its width].
func shadows() -> Array:
    var out := []
    for a in watch.animals + watch.leaving:
        # Who is at home in a heap of earth has none.
        if not _in_earth(a):
            out.append([_ground(_place(a)), WIDE[a.kind]])
    for p in watch.pieces:
        if p.kind != "fence":
            out.append([_ground(p.pos), 11.0 if p.kind in ["apples", "scarecrow"] else 15.0])
        for r in p.runners:
            if r.run != Watch.Run.REST:
                out.append([_ground(r.pos), 16.0 if p.kind == "dog" else 10.0])
    if cold():
        out.append([_ground(_crib_place()), 46.0])
    else:
        for i in Watch.SHEAVES:
            if not _eaten.has(i):
                out.append([_ground(sheaf_place(i, watch.rows)), 13.0])
    return out


func _ground(pos: Vector2) -> Vector2:
    return pos * CELL + Vector2(0, FOOT)


func _add(out: Array[Picture], p: Art.Look, foot: Vector2, depth: float, tint := Color.WHITE) -> Picture:
    var pic := Picture.new()
    pic.who = p.who
    pic.move = p.move
    pic.sheet = p.sheet
    pic.region = p.region
    pic.at = Rect2((foot + p.at.position).round(), p.at.size)
    pic.mirrored = p.mirrored
    pic.depth = depth
    pic.tint = tint
    out.append(pic)
    return pic


func _add_tree(out: Array[Picture], tree: String, x: float, y: float) -> void:
    var pic := Picture.new()
    pic.who = "tree"
    pic.sheet = Cells.WOODS_SHEET % VillageEdge.look_for(season, snowy)
    var on_sheet: Rect2 = Cells.WOODS[tree]
    pic.region = Rect2(on_sheet.position * Cells.DENSITY, on_sheet.size * Cells.DENSITY)
    var foot := Vector2(x, y) * CELL
    pic.at = Rect2((foot - on_sheet.size * VillageEdge.ANCHOR).round(), on_sheet.size)
    pic.depth = foot.y
    out.append(pic)


func _add_woods(out: Array[Picture]) -> void:
    for t in TREES:
        _add_tree(out, t[0], t[1], t[2])
    for i in (watch.cols + MARGIN) * 5 / 4:
        _add_tree(out, SMALL_TREES[i % 2], 0.3 + i * 0.8, watch.rows - 0.12 + i * 7 % 5 * 0.04)


## One pair in each cell of the gap, and not all of them blink at once.
func _add_eyes(out: Array[Picture]) -> void:
    for gap in _eyes.size():
        if _eyes[gap] <= 0.0:
            continue
        for c in watch.gaps[gap]:
            var foot := _ground(watch.middle(c)) + Vector2(c * 7 % 9, c * 5 % 7 - 3.0)
            _add(out, Art.look("eyes", "look", "south", clock + c * 0.37), foot, foot.y, Color(1, 1, 1, _eyes[gap]))


func _crib_place() -> Vector2:
    return Vector2(watch.cols + 0.35, watch.rows / 2.0 + 0.7)


func _add_corn(out: Array[Picture]) -> void:
    var shaking := clock - _shaken < SHAKE_TIME
    if cold():
        var who := "crib_snow" if snowy else "crib"
        var move := Art.crib_fill(watch.sheaves, Watch.SHEAVES)
        if shaking:
            move += "_shakes"
        var foot := _ground(_crib_place())
        _add(out, Art.look(who, move, "south", clock), foot, foot.y)
        return
    for i in Watch.SHEAVES:
        var move := season
        if not ["spring", "summer", "autumn"].has(season):
            move = "summer"
        if _eaten.has(i):
            move += "_shakes" if clock - _eaten[i] < SHAKE_TIME else "_gone"
        var foot := _ground(sheaf_place(i, watch.rows))
        # The wind goes through the field, and not through all of it at once.
        _add(out, Art.look("corn%d" % (i % 2), move, "south", clock + 20.0 - foot.x * 0.012), foot, foot.y)


## What stands in which cell, with the fence that is only aimed at.
func _taken() -> Dictionary:
    var taken := {}
    for p in watch.pieces:
        taken[p.cell] = p.kind
    if joining >= 0:
        taken[joining] = "fence"
    return taken


## The pictures of a fence in that cell, joined to whatever is beside it. The farthest first.
func fence_looks(cell: int) -> Array[Art.Look]:
    return _fence_looks(cell, _taken())


## Two fences that touch at a corner are a wall too, so each has rails to that corner. Not
## where a piece stands between them: they are joined by way of that one.
func _fence_looks(cell: int, taken: Dictionary) -> Array[Art.Look]:
    var who := "fence_snow" if snowy else "fence"
    var x := cell % watch.cols
    var out: Array[Art.Look] = []
    for toward in ["nw", "ne", "sw", "se"]:
        var side := 1 if toward[1] == "e" else -1
        var down := watch.cols if toward[0] == "s" else -watch.cols
        if x + side < 0 or x + side >= watch.cols or taken.has(cell + side) or taken.has(cell + down):
            continue
        if taken.get(cell + down + side, "") == "fence":
            out.append(Art.look(who, toward, "south", 0.0))
    var ways := _ways(cell, taken)
    if ways > 0 or out.is_empty():
        # Before the rails that come toward the viewer, and behind none of the others.
        var at := 0
        while at < out.size() and out[at].move[0] == "n":
            at += 1
        out.insert(at, Art.look(who, str(ways), "south", 0.0))
    return out


func _ways(cell: int, taken: Dictionary) -> int:
    var ways := 0
    var x := cell % watch.cols
    # To the north only to another fence: its rails would lie over a boy's feet.
    if taken.get(cell - watch.cols, "") == "fence":
        ways += 1
    if x < watch.cols - 1 and taken.has(cell + 1):
        ways += 2
    if taken.has(cell + watch.cols):
        ways += 4
    if x > 0 and taken.has(cell - 1):
        ways += 8
    return ways


func _add_pieces(out: Array[Picture]) -> void:
    var taken := _taken()
    for p in watch.pieces:
        var foot := _ground(p.pos)
        var first := out.size()
        # It has its new star when it is done.
        var level := p.level - int(p.busy > 0.0)
        if level > 0:
            # On the near edge of its cell. The first level has no mark.
            _add(out, Art.look("stars", STARS[mini(level, STARS.size() - 1)], "south", 0.0), foot + Vector2(0, 7), foot.y + 7.0)
        match p.kind:
            "fence":
                var looks := _fence_looks(p.cell, taken)
                for i in looks.size():
                    _add(out, looks[i], foot, foot.y + i * 0.01)
            "apples":
                _add_boy(out, p, foot)
            "smoke":
                if p.tipped:
                    var lies := Art.look("pot_tipped", "lies", "west" if _pushed.get(p.id, false) else "south", 0.0)
                    _add(out, lies, foot, foot.y)
                else:
                    _add(out, Art.look("pot", "smoke", "south", clock), foot, foot.y)
            "scarecrow":
                var who := "scarecrow_snow" if snowy else "scarecrow"
                var since: float = clock - _gusts.get(p.id, -100.0)
                if since < Art.length(who, "gust"):
                    _add(out, Art.look(who, "gust", "south", since, false), foot, foot.y)
                else:
                    _add(out, Art.look(who, "still", "south", clock + p.id * 0.7), foot, foot.y)
            "moses":
                var who := "moses_cold" if cold() else "moses"
                var since := clock - _fired
                if p.id == _fired_by and since < Art.length(who, "fires"):
                    _add(out, Art.look(who, "fires", "south", since, false), foot, foot.y)
                else:
                    _add(out, Art.look(who, "loads" if p.wait > 0.0 else "waits", "south", clock), foot, foot.y)
            _:
                var home := false
                for r in p.runners:
                    home = home or r.run == Watch.Run.REST
                var who := "basket"
                if p.kind == "dog":
                    who = "kennel_snow" if snowy else "kennel"
                _add(out, Art.look(who, "home" if home else "out", "south", clock + p.id), foot, foot.y)
        if p.busy > 0.0:
            for i in range(first, out.size()):
                out[i].tint = BUSY


## The pieces that are being made better: [where the ring is, how much of it is over].
func rings() -> Array:
    var out := []
    for p in watch.pieces:
        if p.busy > 0.0:
            out.append([_ground(p.pos) - Vector2(0, 22), 1.0 - p.busy / watch.stats(p)["pause"]])
    return out


func _add_boy(out: Array[Picture], p: Watch.Piece, foot: Vector2) -> void:
    var who := "boy_cold" if cold() else "boy"
    var stands := foot - Vector2(5, 0)
    var last: Dictionary = _boys.get(p.id, {"at": -100.0, "facing": "south"})
    var since: float = clock - last["at"]
    var look: Art.Look = null
    if since < Art.length(who, "throw"):
        look = Art.look(who, "throw", last["facing"], since, false)
    else:
        var near := _nearest(p) if p.robbed <= 0.0 and p.busy <= 0.0 else null
        if near != null:
            look = Art.look(who, "ready", Art.facing(near.pos - p.pos), clock)
        else:
            look = Art.look(who, "idle", "south", clock + p.id * 0.83)
    _add(out, look, stands, foot.y)
    var basket := "apples" if p.robbed <= 0.0 else "apples_gone"
    _add(out, Art.look(basket, "full" if p.robbed <= 0.0 else "empty", "south", 0.0), foot + Vector2(10, 5), foot.y + 5.0)


## The animal that he looks at: a little farther than he can throw.
func _nearest(p: Watch.Piece) -> Watch.Animal:
    var best: Watch.Animal = null
    var best_far: float = watch.stats(p)["reach"] * 1.5
    for a in watch.animals:
        var far := a.pos.distance_to(p.pos)
        if far < best_far and a.trick != Watch.Trick.UNDER:
            best = a
            best_far = far
    return best


## Where an animal is seen. In a jump that is not where the rules have it: it steps back,
## waits and leaps.
func _place(a: Watch.Animal) -> Vector2:
    var beside := _beside(a)
    if a.prey != null and not a.gone:
        return a.pos + _steps_up(a)
    if a.trick != Watch.Trick.NONE and not a.gone:
        return a.pos  # the heaps lie in the middle
    if not a.jumping or a.gone or a.next < 0:
        return a.pos + beside
    var from := watch.middle(a.cell)
    var to := watch.middle(a.next)
    return from.lerp(to, Art.look(_look_of(a), "jump", Art.facing(to - from), _jumped(a), false).over) + beside


## Whether it is somewhere in the earth, or just above it.
static func _in_earth(a: Watch.Animal) -> bool:
    return a.trick == Watch.Trick.DIG or a.trick == Watch.Trick.UNDER or a.trick == Watch.Trick.UP


## Seconds of this part of its trick that are over, and the movement for it.
static func _tricking(a: Watch.Animal) -> Array:
    match a.trick:
        Watch.Trick.STEAL:
            return ["steal", Watch.STEAL_TIME - a.trick_left]
        Watch.Trick.PUSH:
            return ["push", Watch.PUSH_TIME - a.trick_left]
        Watch.Trick.PROUD:
            return ["innocent", Watch.PROUD_TIME - a.trick_left]
        Watch.Trick.DIG:
            return ["dig", Watch.DIG_TIME - a.trick_left]
    return ["up", Watch.DIG_TIME - a.trick_left]


## Which side of its prey a raccoon is on: the boy's basket stands to the right of him, and
## a pot is pushed over to the right, unless it comes from that side.
static func _is_right_of(a: Watch.Animal) -> bool:
    var off := a.pos.x - a.prey.pos.x
    if absf(off) > 0.1:
        return off > 0.0
    return a.trick == Watch.Trick.STEAL


func _steps_up(a: Watch.Animal) -> Vector2:
    if absf(a.pos.x - a.prey.pos.x) > 0.1:
        return Vector2.ZERO
    var at := Vector2(STEPS_UP.x if _is_right_of(a) else -STEPS_UP.x, signf(a.prey.pos.y - a.pos.y) * STEPS_UP.y)
    var since: float = _tricking(a)[1]
    var going := minf(1.0, since / STEP_UP_TIME)
    # And back to its way when the last part is over.
    if a.trick != Watch.Trick.PUSH:
        going = minf(going if a.trick == Watch.Trick.STEAL else 1.0, a.trick_left / STEP_UP_TIME)
    return at * going


## They all take the same way, so each walks a little beside it: a crowd and not a heap.
static func _beside(a: Watch.Animal) -> Vector2:
    return Vector2(a.id * 37 % 13 - 6, a.id * 23 % 11 - 5) / CELL


## Seconds of its jump that are over.
func _jumped(a: Watch.Animal) -> float:
    var from := watch.middle(a.cell)
    var to := watch.middle(a.next)
    return a.pos.distance_to(from) / maxf(0.001, to.distance_to(from)) * Art.length(_look_of(a), "jump")


func _look_of(a: Watch.Animal) -> String:
    return Art.look_of(a.kind, a.id)


func _height(a: Watch.Animal) -> float:
    if not a.flies:
        return 0.0
    if a.gone:
        return CROW_HEIGHT
    return CROW_HEIGHT * clampf(a.pos.distance_to(a.land) / 2.0, 0.25, 1.0)


func _add_animals(out: Array[Picture]) -> void:
    for a in watch.animals:
        var who := _look_of(a)
        var actor := _actor("a%d" % a.id, a.pos)
        var look: Art.Look = null
        if a.trick == Watch.Trick.UNDER:
            continue
        if a.trick != Watch.Trick.NONE:
            var at := _tricking(a)
            var toward := actor.facing
            if a.prey != null:
                toward = "west" if _is_right_of(a) else "east"
            look = Art.look(who, at[0], toward, at[1], false)
        elif a.jumping and a.next >= 0:
            look = Art.look(who, "jump", Art.facing(watch.middle(a.next) - watch.middle(a.cell)), _jumped(a), false)
        elif a.eat_left > 0.0:
            look = Art.look(who, "eat", actor.facing, Watch.EAT_TIME - a.eat_left, false)
        elif a.scare_left > 0.0:
            look = Art.look(who, "flee", actor.facing, actor.seconds)
        else:
            look = Art.look(who, "loot" if a.loot else "walk", actor.facing, actor.seconds)
        var foot := _ground(_place(a))
        _add(out, look, foot - Vector2(0, _height(a)), foot.y)
    for a in watch.leaving:
        var who := _look_of(a)
        var move := "fed" if a.fed and a.kind == "crow" else "home"
        var foot := _ground(_place(a))
        _add(out, Art.look(who, move, "west", _actor("a%d" % a.id, a.pos).seconds), foot - Vector2(0, _height(a)), foot.y)


## Where a groundhog went down or came up.
func _add_heaps(out: Array[Picture]) -> void:
    for h in _heaps:
        var c := watch.cell_at(h["pos"])
        if watch.animals.any(func(a: Watch.Animal) -> bool: return a.trick == Watch.Trick.UP and a.cell == c):
            continue  # the heap is in its own picture
        var tint := Color(1, 1, 1, minf(1.0, (HEAP_TIME - clock + h["since"]) / HEAP_FADES))
        # It is flat: whoever walks there walks over it.
        var foot := _ground(h["pos"])
        _add(out, Art.look("heap", "lies", "south", 0.0), foot, foot.y - 12.0, tint)


func _add_runners(out: Array[Picture]) -> void:
    for p in watch.pieces:
        for i in p.runners.size():
            var r: Watch.Runner = p.runners[i]
            if r.run == Watch.Run.REST:
                continue
            var actor := _actor("r%d/%d" % [p.id, i], r.pos)
            var foot := _ground(r.pos)
            var look: Art.Look = null
            if p.kind == "duck" and r.run == Watch.Run.SIT:
                look = Art.look("duck", "sit", "west" if r.to_west else "east", Watch.SIT_TIME - r.left, false)
            elif p.kind == "duck" and r.run == Watch.Run.BACK:
                look = Art.look("duck", "back", actor.facing, actor.seconds)
            else:
                look = Art.look(p.kind, "run", actor.facing, actor.seconds)
            _add(out, look, foot, foot.y)


## It rolls out of the pot and over the ground, as far as the pot reaches.
func _add_smoke(out: Array[Picture]) -> void:
    for p in watch.pieces:
        if p.kind != "smoke" or p.tipped or p.busy > 0.0:
            continue
        var reach: float = watch.stats(p)["reach"] * CELL
        for i in PUFFS:
            var t := fposmod(clock / PUFF_TIME + float(i) / PUFFS, 1.0)
            var round_trip := floorf(clock / PUFF_TIME + float(i) / PUFFS)
            var angle := (i * 5 % PUFFS + round_trip * 0.37) * TAU / PUFFS
            var way := Vector2(cos(angle), sin(angle) * 0.72) * reach * sqrt(t)
            var r := lerpf(5.0, 15.0, t)
            var pic := Picture.new()
            pic.who = "puff"
            pic.sheet = Smoke.PUFFS.resource_path
            pic.region = Smoke.puff_cell(ceili(r), (i + int(round_trip)) % Smoke.PUFF_SHAPES)
            var side := r * Smoke.PUFF_SPAN
            # It comes over the rim first, and then it is low.
            var middle := _ground(p.pos) + way - Vector2(0, lerpf(24.0, 7.0, minf(1.0, t * 3.0)))
            pic.at = Rect2(middle - Vector2(side, side) / 2.0, Vector2(side, side))
            pic.tint = PUFF_TINT_ON_SNOW if snowy else PUFF_TINT
            pic.tint.a *= minf(1.0, t * 6.0) * (1.0 - t * t)
            out.append(pic)


func _add_apples(out: Array[Picture]) -> void:
    for apple in watch.apples:
        if not _flights.has(apple):
            continue
        var flight: Flight = _flights[apple]
        var t := clampf(apple.t / apple.time, 0.0, 1.0)
        var at := flight.from.lerp(flight.to, t) - Vector2(0, 4.0 * THROW_HEIGHT * t * (1.0 - t))
        # The picture stands on the ground, and here its middle is wanted.
        _add(out, Art.look("apple", "fly", "south", 0.0), at + Vector2(0, 5), 0.0)


## What an animal drops when it goes home: it hops up and is gone, into the player's pocket.
func _add_acorns(out: Array[Picture]) -> void:
    for c in _acorns:
        var t: float = (clock - c["since"]) / ACORN_TIME
        var up := 26.0 * sin(t * PI * 0.6)
        var tint := Color(1, 1, 1, minf(1.0, (1.0 - t) * 3.0))
        _add(out, Art.look("acorn", "falls", "south", clock - c["since"], false), _ground(c["pos"]) - Vector2(0, up), 0.0, tint)


func _add_thought(out: Array[Picture]) -> void:
    if clock - _thought_at > THINKS_FOR:
        return
    for a in watch.animals:
        if a.id != _thinker:
            continue
        var head: Vector2 = HEAD[a.kind]
        if _actor("a%d" % a.id, a.pos).facing == "west":
            head.x = -head.x
        # The tail of the bubble is 15 px left of its middle.
        var foot := _ground(_place(a)) + head + Vector2(17, 0)
        var whole := field_size()
        foot = foot.clamp(Vector2(20, 40), whole - Vector2(20, 0))
        _add(out, Art.look("bubble", "corn", "south", 0.0), foot, 0.0)


# --- Drawing -----------------------------------------------------------------


## They take about 40 MB. show_again() brings them back.
func forget_pictures() -> void:
    _textures.clear()


## Everything, the ground too: what was drawn before forget_pictures() is gone.
func show_again() -> void:
    refresh()
    _floor.queue_redraw()


## Loads what the animals of this watch are on. Else it would be loaded in the middle of the
## game, when the first raccoon comes out of the woods.
func bring_animals() -> void:
    for kind: String in watch.kinds():
        for who: String in Art.LOOKS[kind]:
            _texture(Art.look(who, "walk", "south", 0.0).sheet)


func _texture(path: String) -> Texture2D:
    if not _textures.has(path):
        _textures[path] = load(path)
    return _textures[path]


## Only when the field opens or changes its size: the ground does not move.
func _draw_floor() -> void:
    if watch == null:
        return
    var by := stretch()
    _floor.draw_set_transform(Vector2.ZERO, 0.0, Vector2(by, by))
    var ground := _texture(Terrain.ground_sheet_path(season, snowy))
    var whole := field_size()
    var x := 0.0
    while x < whole.x:
        var part := Vector2(minf(GRASS.size.x, whole.x - x), whole.y)
        _floor.draw_texture_rect_region(ground, Rect2(Vector2(x, 0), part), Rect2(GRASS.position, part))
        x += GRASS.size.x
    for gap in watch.gaps:
        var high := (gap.size() + 1.3) * CELL
        var middle := (watch.middle(gap[0]).y + watch.middle(gap[-1]).y) / 2.0 * CELL
        _floor.draw_texture_rect(_darkness(), Rect2(-GAP_DEEP * CELL, middle - high / 2.0, 2.0 * GAP_DEEP * CELL, high), false, GAP_DARK_ON_SNOW if snowy else GAP_DARK)


## White in the middle and nothing at the rim; the field shows the right half of it.
func _darkness() -> Texture2D:
    if not _textures.has("darkness"):
        var fade := Gradient.new()
        fade.offsets = PackedFloat32Array([0.0, 0.6, 1.0])
        fade.colors = PackedColorArray([Color.WHITE, Color(1, 1, 1, 0.9), Color(1, 1, 1, 0)])
        var round_one := GradientTexture2D.new()
        round_one.gradient = fade
        round_one.width = 96
        round_one.height = 96
        round_one.fill = GradientTexture2D.FILL_RADIAL
        round_one.fill_from = Vector2(0.5, 0.5)
        round_one.fill_to = Vector2(1.0, 0.5)
        _textures["darkness"] = round_one
    return _textures["darkness"]


func _draw() -> void:
    if watch == null:
        return
    var by := stretch()
    for s in shadows():
        draw_set_transform(s[0] * by, 0.0, Vector2(by, by * 0.27))
        draw_circle(Vector2.ZERO, s[1], SHADOW)
    draw_set_transform(Vector2.ZERO, 0.0, Vector2(by, by))
    var flipped := false
    for p in pictures():
        if p.mirrored:
            # The whole field turned over at the middle of this picture, which leaves it in its place.
            draw_set_transform(Vector2((2.0 * p.at.position.x + p.at.size.x) * by, 0.0), 0.0, Vector2(-by, by))
        elif flipped:
            draw_set_transform(Vector2.ZERO, 0.0, Vector2(by, by))
        flipped = p.mirrored
        draw_texture_rect_region(_texture(p.sheet), p.at, p.region, p.tint)
    draw_set_transform(Vector2.ZERO, 0.0, Vector2(by, by))
    for r in rings():
        draw_arc(r[0], RING_R, 0.0, TAU, 32, RING_BACK, 4.0, true)
        draw_arc(r[0], RING_R, -PI / 2.0, -PI / 2.0 + TAU * r[1], 32, RING, 2.6, true)
    _draw_shot()
    draw_set_transform(Vector2.ZERO)


func _draw_shot() -> void:
    var since := clock - _fired
    if since < WAVE_TIME:
        var t := since / WAVE_TIME
        var tint := WAVE
        tint.a *= 1.0 - t
        draw_arc(_ground(_fired_from), _fired_far * CELL * sqrt(t), 0.0, TAU, 64, tint, 3.0, true)
    if since < FLASH_TIME:
        var light := FLASH
        light.a *= 1.0 - since / FLASH_TIME
        draw_rect(Rect2(Vector2.ZERO, field_size()), light)
