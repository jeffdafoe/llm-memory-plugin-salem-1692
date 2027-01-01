extends RefCounted

## The night watch (LLM-1622), the rules only: a maze game in which the player
## keeps animals from Moses's corn.
##
## Animals come out of the woods and walk the shortest open way to the corn. The
## pieces the player puts down are the walls of the maze, and they change the
## animals' minds: each animal has a WISH for corn, the pieces make it smaller,
## and when it is gone the animal drops an acorn and runs home. Nobody is hurt.
## An animal that reaches the corn eats a sheaf; at none left the watch is lost.
##
## No nodes and no drawing, like repair_games.gd, so that tests can play whole
## watches. A panel makes a watch with start() or carry_on(), calls update(dt)
## each frame, reads the public state to draw it and take_events() for what has
## just happened.
##
## Time runs in fixed steps of STEP seconds and all chance comes from one seeded
## source, so the same seed and the same moves at the same steps give the same
## watch. Places on the ground are in cells: the middle of cell (3, 2) is
## (3.5, 2.5). A cell is also one number, y * cols + x.

const STEP := 1.0 / 30.0
## The most time one update() makes up for. A browser tab that was in the
## background hands over all its lost time at once, and the corn would be gone.
const MAX_CATCH_UP := 0.25

const SHEAVES := 20
## Not enough for one of everything: the first round is a choice (Jeff, 2026-12-31).
const START_ACORNS := 30
## What Moses pays for each wave that is over. 5 was enough when all came out of one gap in the
## woods; with three the same maze is worth less, and 8 makes up for it (LLM-1720).
const WAVE_PAY := 8
const SELL_SHARE := 0.75
## Seconds from the last animal of a wave out of the woods to the next wave.
const WAVE_GAP := 20.0
## Points for each second the next wave is called early.
const EARLY_POINTS := 5
## Each wave's animals wish for corn this much more than those of the one before.
const WISH_GROWTH := 1.12
## The animals come out of several gaps in the woods (LLM-1720), a wave out of one of them,
## which the player can see before it comes. So many first waves take the middle one, for a new
## player to begin with one way, and from wave TWO_GAPS_FROM on they take two at once.
const MIDDLE_WAVES := 3
const TWO_GAPS_FROM := 11

## What a step costs on the maps of ways. The deer's jump over one piece covers two
## cells, and is dearer than walking them: it goes round when that is no longer.
const STRAIGHT := 10
const DIAGONAL := 14
const JUMP := 30
const FAR := 1 << 30

## A jump takes as long as it costs on the map: three cells of walking. The deer stops,
## gathers itself and goes.
const JUMP_SPEED := float(2 * STRAIGHT) / JUMP
const HOME_SPEED := 5.0  # cells a second
const APPLE_SPEED := 7.0
## An animal stops for an apple, but not for each one: else enough throwers would
## hold it in one place for good. The same goes for being chased.
const EAT_TIME := 0.7
const EAT_AGAIN := 4.0
const SCARE_TIME := 1.2
## A chased animal runs this much faster than it walks. The pictures of it step as much
## faster (deer.py, BEAT and FLEE), or its feet would slide.
const FLEE_SPEED := 80.0 / 55.0
const SCARE_AGAIN := 4.5

const TOUCH := 0.6  # cells from an animal at which a dog or duck has reached it
const DUCK_SITS := 0.25  # how often the duck sits down in front of somebody instead
const SIT_TIME := 3.0
## So many steps ahead of an animal the duck sits down.
const SIT_NEAREST := 3
const SIT_FARTHEST := 8

## The raccoon plays one trick and the groundhog digs once (night_watch_art.gd has the
## movements, and they take as long). Both stand still for it, so others can aim at them.
const STEAL_TIME := 1.7
const PUSH_TIME := 1.5
const PROUD_TIME := 0.8  # afterwards it looks as if nothing had happened
const DIG_TIME := 1.9  # into the ground, and as long to come out of it
const UNDER_SPEED := 2.0  # cells a second
## A boy whose apples are gone has to fetch new ones for so long.
const ROBBED_TIME := 8.0
## The groundhog goes under walls of so many pieces at the most, and only where that saves
## it so much of the way: on its map a tunnel costs that much more than the cells it crosses.
const DIG_UNDER := 2
const DIG_SAVES := 6 * STRAIGHT

const VERSION := 4
const MOST := 1e9  # no number of a saved watch is larger; far larger ones do not fit an int

enum Ground { OPEN, WILD, PIECE, DUCK }
enum State { ON, WON, LOST }
## Why a piece cannot go somewhere, or be made better.
enum Why { OK, OVER, UNKNOWN, GROUND, TAKEN, ACORNS, ANIMAL, CLOSES, BEST, SHUTS_IN, ONE_MOSES, BUSY }
enum Run { REST, OUT, GO_SIT, SIT, BACK }
## What a raccoon or a groundhog is at, when it is not walking. UNDER the ground nothing
## reaches it.
enum Trick { NONE, STEAL, PUSH, PROUD, DIG, UNDER, UP }

## The grounds. "#" is woods, corn or a tree: nobody walks or builds there.
## "w" is where the animals come out of the woods, "c" where they reach the corn. Those "w"
## that stand one under the other are one gap in the woods.
const FIELDS := {
    "corn": [
        "######################",
        "w....................#",
        "w....................#",
        "#....................#",
        "w....................c",
        "w....................c",
        "w....................c",
        "#....................#",
        "w....................#",
        "w....................#",
        "######################",
    ],
}

## speed is cells a second, pays is acorns, size is what the duck goes by. robs: on its way it
## takes the apples of the first boy it comes past, or pushes over the first smoke pot. digs:
## once it goes under a wall that would make it walk a long way round.
const ANIMALS := {
    "rabbit": {"wish": 10.0, "speed": 2.0, "size": 1, "pays": 1, "flies": false, "jumps": false, "robs": false, "digs": false},
    "crow": {"wish": 9.0, "speed": 1.7, "size": 1, "pays": 2, "flies": true, "jumps": false, "robs": false, "digs": false},
    "deer": {"wish": 32.0, "speed": 1.3, "size": 3, "pays": 4, "flies": false, "jumps": true, "robs": false, "digs": false},
    "raccoon": {"wish": 20.0, "speed": 1.6, "size": 2, "pays": 3, "flies": false, "jumps": false, "robs": true, "digs": false},
    "groundhog": {"wish": 34.0, "speed": 1.1, "size": 2, "pays": 4, "flies": false, "jumps": false, "robs": false, "digs": true},
}

## The pieces, with one row for each level. A thrower costs much more than a fence and
## reaches across several turns of a winding way, so that a maze holds more than a row
## that cost the same (night_watch_test checks it).
## cost is what that level costs, reach is in cells from the piece's middle, every is
## seconds between two goes, takes is how much wish a hit takes away. slows (smoke) is
## the share of its speed an animal keeps. The pot is meant for crowds of rabbits: in the
## middle of several boys it should hold more of them than one more boy (night_watch_test
## checks one such maze).
## runs is how many seconds one chase lasts, runners is how many dogs or ducks live there,
## and around (duck) is how many cells from the chased animal the others take fright too.
## The dog has no reach: it goes anywhere on the field, and has the time for it. Only its
## way there and back makes a difference, so it matters where its kennel stands. It goes
## round every piece, and its short rest makes up for that: with a longer one a maze with
## a dog was clearly harder to hold than when the dog ran over the fences (LLM-1704).
## The scarecrow startles all that come near it, crows too, each of them once, and then hangs
## still for a while. There is one Moses, and he fires when the player says so (fire).
## pause is how many seconds a piece does nothing while it is made into that level (Jeff,
## 2027-01-01): the player has to choose the moment. frights is how many seconds the fright of
## a gust or a shot lasts; that of a dog or a duck lasts SCARE_TIME.
const PIECES := {
    "fence": [
        {"cost": 1, "reach": 0.0},
    ],
    "apples": [
        {"cost": 10, "reach": 3.2, "every": 0.9, "takes": 4.5, "pause": 0.0},
        {"cost": 20, "reach": 3.5, "every": 0.8, "takes": 9.5, "pause": 6.0},
        {"cost": 45, "reach": 3.9, "every": 0.7, "takes": 20.0, "pause": 9.0},
    ],
    "smoke": [
        {"cost": 12, "reach": 2.5, "slows": 0.4, "pause": 0.0},
        {"cost": 15, "reach": 2.8, "slows": 0.3, "pause": 6.0},
        {"cost": 25, "reach": 3.2, "slows": 0.25, "pause": 9.0},
    ],
    "scarecrow": [
        {"cost": 15, "reach": 2.2, "every": 4.0, "takes": 3.0, "frights": 2.5, "pause": 0.0},
        {"cost": 15, "reach": 2.6, "every": 3.0, "takes": 7.0, "frights": 3.0, "pause": 6.0},
        {"cost": 30, "reach": 3.0, "every": 2.0, "takes": 15.0, "frights": 3.5, "pause": 9.0},
    ],
    "dog": [
        {"cost": 20, "reach": 0.0, "every": 1.0, "takes": 14.0, "speed": 7.0, "runs": 60.0, "runners": 1, "pause": 0.0},
        {"cost": 25, "reach": 0.0, "every": 1.0, "takes": 28.0, "speed": 8.0, "runs": 60.0, "runners": 1, "pause": 8.0},
        {"cost": 45, "reach": 0.0, "every": 1.0, "takes": 55.0, "speed": 9.0, "runs": 60.0, "runners": 1, "pause": 12.0},
    ],
    "duck": [
        {"cost": 25, "reach": 7.0, "every": 3.0, "takes": 10.0, "speed": 4.0, "runs": 4.0, "runners": 1, "around": 0.65, "pause": 0.0},
        {"cost": 30, "reach": 7.0, "every": 2.5, "takes": 13.0, "speed": 4.5, "runs": 4.5, "runners": 1, "around": 0.8, "pause": 8.0},
        {"cost": 50, "reach": 8.0, "every": 2.5, "takes": 14.0, "speed": 4.5, "runs": 4.5, "runners": 2, "around": 0.8, "pause": 12.0},
    ],
    "moses": [
        {"cost": 50, "reach": 7.0, "every": 20.0, "takes": 40.0, "frights": 2.5, "pause": 0.0},
        {"cost": 60, "reach": 8.0, "every": 17.0, "takes": 75.0, "frights": 3.0, "pause": 12.0},
        {"cost": 90, "reach": 9.0, "every": 14.0, "takes": 140.0, "frights": 3.5, "pause": 18.0},
    ],
}

## The watches: a list of waves, each a list of [animal, how many, seconds between two].
## The first come well apart and each wave comes quicker than the one before, because it is
## the pace that makes a watch hard, more than the acorns at its start (Jeff, 2026-12-31).
## They should still come close together at the end, for that is what makes a maze worth
## building: a plain row of throwers holds a stream of single animals just as well.
## Not many waves of deer alone: out of the upper or lower gap they leap along the edge of the
## field, past most of a maze, and a watch full of them was lost by every plan (LLM-1720).
const WATCHES := {
    # A player's first one (LLM-1716): each animal once, and over before it gets hard.
    "first": [
        [["rabbit", 4, 1.2]],
        [["rabbit", 7, 1.2]],
        [["crow", 4, 1.2]],
        [["deer", 2, 1.2]],
        [["rabbit", 8, 1.1]],
    ],
    "short": [
        [["rabbit", 5, 1.2]],
        [["rabbit", 9, 1.16]],
        [["crow", 5, 1.11]],
        [["deer", 3, 1.07]],
        [["rabbit", 14, 1.03]],
        [["deer", 4, 0.99], ["rabbit", 3, 0.99]],
        [["crow", 9, 0.94]],
        [["rabbit", 12, 0.9], ["deer", 3, 0.9]],
        [["deer", 4, 0.86], ["rabbit", 7, 0.86]],
        [["rabbit", 20, 0.81]],
        [["crow", 14, 0.77]],
        [["deer", 4, 0.73], ["crow", 5, 0.73]],
        [["rabbit", 25, 0.69]],
        [["deer", 6, 0.64], ["rabbit", 8, 0.64]],
        [["deer", 4, 0.6], ["rabbit", 15, 0.6], ["crow", 8, 0.6]],
    ],
    # The same watch on other days: from the fourth wave on, raccoons or groundhogs or both
    # are there in place of some of the rabbits and deer. Each should be about as hard as the
    # usual one. Measure that with whole games and a slow builder, and with a WISH_GROWTH of
    # 1.16: at 1.12 a good plan holds them all, and one sees no difference.
    "raccoons": [
        [["rabbit", 5, 1.2]],
        [["rabbit", 9, 1.16]],
        [["crow", 5, 1.11]],
        [["raccoon", 3, 1.07]],
        [["rabbit", 14, 1.03]],
        [["raccoon", 2, 0.99], ["deer", 3, 0.99]],
        [["crow", 9, 0.94]],
        [["rabbit", 10, 0.9], ["raccoon", 4, 0.9]],
        [["deer", 4, 0.86], ["raccoon", 4, 0.86]],
        [["raccoon", 3, 0.81], ["rabbit", 16, 0.81]],
        [["crow", 14, 0.77]],
        [["deer", 4, 0.73], ["raccoon", 4, 0.73], ["crow", 5, 0.73]],
        [["raccoon", 4, 0.69], ["rabbit", 20, 0.69]],
        [["deer", 6, 0.64], ["raccoon", 6, 0.64]],
        [["raccoon", 5, 0.6], ["deer", 4, 0.6], ["rabbit", 11, 0.6], ["crow", 8, 0.6]],
    ],
    "groundhogs": [
        [["rabbit", 5, 1.2]],
        [["rabbit", 9, 1.16]],
        [["crow", 5, 1.11]],
        [["groundhog", 2, 1.07]],
        [["rabbit", 14, 1.03]],
        [["groundhog", 2, 0.99], ["deer", 3, 0.99]],
        [["crow", 9, 0.94]],
        [["groundhog", 3, 0.9], ["rabbit", 12, 0.9]],
        [["deer", 4, 0.86], ["groundhog", 3, 0.86]],
        [["groundhog", 2, 0.81], ["rabbit", 16, 0.81]],
        [["crow", 14, 0.77]],
        [["groundhog", 4, 0.73], ["deer", 3, 0.73], ["crow", 5, 0.73]],
        [["groundhog", 3, 0.69], ["rabbit", 20, 0.69]],
        [["deer", 6, 0.64], ["groundhog", 4, 0.64]],
        [["groundhog", 4, 0.6], ["deer", 3, 0.6], ["rabbit", 13, 0.6], ["crow", 8, 0.6]],
    ],
    "both": [
        [["rabbit", 5, 1.2]],
        [["rabbit", 9, 1.16]],
        [["crow", 5, 1.11]],
        [["raccoon", 3, 1.07]],
        [["rabbit", 14, 1.03]],
        [["groundhog", 2, 0.99], ["deer", 3, 0.99]],
        [["crow", 9, 0.94]],
        [["rabbit", 10, 0.9], ["raccoon", 4, 0.9]],
        [["deer", 4, 0.86], ["groundhog", 3, 0.86]],
        [["raccoon", 3, 0.81], ["rabbit", 16, 0.81]],
        [["crow", 14, 0.77]],
        [["groundhog", 3, 0.73], ["raccoon", 4, 0.73], ["crow", 5, 0.73]],
        [["raccoon", 4, 0.69], ["rabbit", 20, 0.69]],
        [["deer", 5, 0.64], ["groundhog", 4, 0.64]],
        [["raccoon", 4, 0.6], ["groundhog", 3, 0.6], ["rabbit", 12, 0.6], ["crow", 8, 0.6]],
    ],
}

## Which of the long watches comes on which day of the village. Eight days and not seven, or
## who plays on Saturdays would always meet the same animals.
const DAYS := ["short", "raccoons", "groundhogs", "short", "both", "raccoons", "short", "groundhogs"]

## Straight neighbours first: of two ways of the same length an animal takes the
## first found.
const DX: Array[int] = [1, 0, 0, -1, 1, 1, -1, -1]
const DY: Array[int] = [0, 1, -1, 0, 1, -1, 1, -1]


class Animal:
    extends RefCounted
    var id := 0
    var kind := ""
    var wish := 0.0
    var full_wish := 0.0  # what it came with, for a bar
    var pos := Vector2.ZERO
    var cell := 0  # the cell it stands in or has just left
    var next := -1  # the cell it is on its way to; -1 for none
    var jumping := false
    var flies := false
    var jumps := false
    var land := Vector2.ZERO  # where a crow is headed
    var slow := 1.0
    var eat_left := 0.0
    var eat_again := 0.0
    var scare_left := 0.0
    var scare_again := 0.0
    var coming := 0.0  # what the apples in the air for it will take away
    var gone := false  # out of the game: sent home, or it has eaten
    var fed := false  # it got to the corn
    var robs := false
    var digs := false
    var trick := Trick.NONE
    var trick_left := 0.0  # seconds of this part of it
    var prey: Piece = null  # whose apples, or which pot
    var loot := false  # it walks on with an apple


class Piece:
    extends RefCounted
    var id := 0
    var kind := ""
    var cell := 0
    var pos := Vector2.ZERO
    var level := 0  # 0 is the first
    var wait := 0.0
    var runners: Array[Runner] = []
    var robbed := 0.0  # seconds until a boy has apples again
    var tipped := false  # a smoke pot on its side
    var busy := 0.0  # seconds until it has become the level that it is, and works again
    var known := {}  # (scarecrow) the animals that have fallen for it, by id


## A dog or a duck. The dog runs through the maze like everybody who walks, the duck
## straight, over whatever is in between.
class Runner:
    extends RefCounted
    var pos := Vector2.ZERO
    var cell := 0  # (dog) the cell it is in: its kennel's, or open ground
    var run := Run.REST
    var wait := 0.0
    var left := 0.0  # seconds until it gives up, or stands up again
    var bite := 0.0  # seconds until it can startle the same animal again
    var target: Animal = null
    var sit := -1  # the cell it is on its way to sit in, or sits in
    var to_west := true  # which way it looks while it sits: at whoever is coming


class Apple:
    extends RefCounted
    var from := Vector2.ZERO
    var to := Vector2.ZERO
    var t := 0.0
    var time := 0.1
    var takes := 0.0
    var target: Animal = null


var field_name := ""
var watch_name := ""
var cols := 0
var rows := 0
var ground := PackedByteArray()  # a Ground for each cell
var woods: Array[int] = []  # the cells where animals come out
var gaps: Array[PackedInt32Array] = []  # the same cells, for each gap in the woods, from the north
## Which of the gaps the next wave comes out of.
var coming_from: Array[int] = []
var corn: Array[int] = []  # the cells where they reach the corn

var state := State.ON
var sheaves := SHEAVES
var acorns := START_ACORNS
var points := 0
var wave := 0  # waves that have started
var to_next := 0.0  # seconds to the next wave, once this one is out of the woods
var clock := 0.0

var animals: Array[Animal] = []
## Those on their way home. They run straight over everything, nothing aims at them
## and they are in nobody's way.
var leaving: Array[Animal] = []
var pieces: Array[Piece] = []
var apples: Array[Apple] = []

var _rng := RandomNumberGenerator.new()
var _waves: Array = []
var _queue: Array = []  # the rest of this wave: [animal, seconds after the one before]
var _queue_wait := 0.0
var _way_out: Array[int] = []  # the cells where this wave comes out
var _unused: Array[int] = []  # the gaps of this wave out of which nobody has come yet
var _behind := 0.0  # time handed to update() and not yet played
var _last_id := 0
var _powder := 0.0  # seconds until Moses has loaded, kept while he is not on the field
var _owed := 0  # what Moses pays when the field is empty, or the next wave begins
var _events: Array[Dictionary] = []
## The maps of ways that have been asked for since the ground last changed, see _map().
var _maps: Array[PackedInt32Array] = []
## The same for the dogs: how far every cell is from one cell, by that cell, see _way_to().
var _ways_to := {}


## A new watch, or null when there is no such field or watch.
static func start(field: String, watch: String, rng_seed: int) -> RefCounted:
    if not FIELDS.has(field) or not WATCHES.has(watch):
        return null
    var w := new()
    w._lay_out(field, watch)
    w._rng.seed = rng_seed
    w._choose_gaps()
    w._way_out = w._cells_of(w.coming_from)
    return w


## The long watch of this day of the village ("1692-12-24"), the same for every player. The
## usual one when the day is not known.
static func of_the_day(date: String) -> String:
    var parts := date.split("-")
    if parts.size() != 3 or not (parts[0].is_valid_int() and parts[1].is_valid_int() and parts[2].is_valid_int()):
        return DAYS[0]
    @warning_ignore("integer_division")
    var day := Time.get_unix_time_from_datetime_dict({"year": parts[0].to_int(), "month": parts[1].to_int(), "day": parts[2].to_int()}) / 86400
    return DAYS[posmod(day, DAYS.size())]


## The kinds of animals that come in this watch.
func kinds() -> Array[String]:
    var out: Array[String] = []
    for wave: Array in _waves:
        for group: Array in wave:
            if not out.has(group[0]):
                out.append(group[0])
    return out


func _lay_out(field: String, watch: String) -> void:
    field_name = field
    watch_name = watch
    _waves = WATCHES[watch]
    var lines: Array = FIELDS[field]
    rows = lines.size()
    cols = String(lines[0]).length()
    ground.resize(rows * cols)
    for y in rows:
        for x in cols:
            var c := y * cols + x
            var letter: String = lines[y][x]
            ground[c] = Ground.OPEN
            if letter == "#":
                ground[c] = Ground.WILD
            elif letter == "w":
                woods.append(c)
                if y > 0 and lines[y - 1][x] == "w":
                    for gap in gaps.size():
                        if gaps[gap].has(c - cols):
                            gaps[gap].append(c)
                else:
                    gaps.append(PackedInt32Array([c]))
            elif letter == "c":
                corn.append(c)
    _forget_maps()


# --- What the panel asks -----------------------------------------------------


func cell_at(pos: Vector2) -> int:
    var x := floori(pos.x)
    var y := floori(pos.y)
    if x < 0 or y < 0 or x >= cols or y >= rows:
        return -1
    return y * cols + x


func middle(cell: int) -> Vector2:
    @warning_ignore("integer_division")
    return Vector2(cell % cols + 0.5, cell / cols + 0.5)


func piece_at(cell: int) -> Piece:
    for p in pieces:
        if p.cell == cell:
            return p
    return null


## The numbers of a piece at its level.
func stats(p: Piece) -> Dictionary:
    return PIECES[p.kind][p.level]


## The gaps in which the animals of the next wave are waiting already, for the player to see.
## None while a wave is still coming out, and none after the last one.
func awaited() -> Array[int]:
    if state != State.ON or not _queue.is_empty() or wave >= _waves.size():
        return []
    return coming_from


func waves_total() -> int:
    return _waves.size()


## Everything that happened since the last call, in order: dictionaries with "what"
## ("wave", "throw", "land", "home", "ate", "jump", "chase", "sit", "pay", "over", "steal",
## "stolen", "push", "tipped", "dig", "under", "up", "gust", "fire", "better") and "pos".
func take_events() -> Array[Dictionary]:
    var out := _events
    _events = []
    return out


## Nobody is out and nothing is in the air: the moment at which a watch can be put
## away with save().
func resting() -> bool:
    return state == State.ON and animals.is_empty() and _queue.is_empty() and apples.is_empty()


# --- What the player does ----------------------------------------------------


## Whether this piece may go into this cell. Nothing is changed.
func may_place(kind: String, cell: int) -> Why:
    if state != State.ON:
        return Why.OVER
    if not PIECES.has(kind):
        return Why.UNKNOWN
    var why := _may_stand(cell, Ground.PIECE, kind == "dog")
    if why != Why.OK:
        return why
    if kind == "moses" and pieces.any(func(p: Piece) -> bool: return p.kind == "moses"):
        return Why.ONE_MOSES
    if acorns < int(PIECES[kind][0]["cost"]):
        return Why.ACORNS
    return Why.OK


func place(kind: String, cell: int) -> Why:
    var why := may_place(kind, cell)
    if why != Why.OK:
        return why
    acorns -= int(PIECES[kind][0]["cost"])
    var p := _put(kind, cell, 0)
    if kind == "moses":
        # Else one could sell him and have him back with a loaded musket.
        p.wait = _powder
    _forget_maps()
    return Why.OK


func may_improve(p: Piece) -> Why:
    if state != State.ON:
        return Why.OVER
    if not pieces.has(p):
        return Why.UNKNOWN
    if p.level + 1 >= PIECES[p.kind].size():
        return Why.BEST
    if p.busy > 0.0:
        return Why.BUSY
    if acorns < int(PIECES[p.kind][p.level + 1]["cost"]):
        return Why.ACORNS
    return Why.OK


func improve(p: Piece) -> Why:
    var why := may_improve(p)
    if why != Why.OK:
        return why
    p.level += 1
    acorns -= int(stats(p)["cost"])
    _house_runners(p)
    p.busy = stats(p)["pause"]
    # Whoever is out comes home first.
    for r in p.runners:
        if r.run != Run.REST and r.run != Run.BACK:
            _stand_up(r)
            _turn_back(r)
    return Why.OK


## Whether Moses can fire: he is there, he has loaded, and he is not busy.
func may_fire() -> bool:
    return state == State.ON and pieces.any(func(p: Piece) -> bool: return p.kind == "moses" and p.wait <= 0.0 and p.busy <= 0.0)


## Moses fires into the air, and all within his reach take fright, in the air too. Then he has
## to load again.
func fire() -> bool:
    if not may_fire():
        return false
    for p in pieces:
        if p.kind != "moses":
            continue
        var s := stats(p)
        p.wait = s["every"]
        _tell("fire", p.pos, {"reach": s["reach"], "by": p.id})
        for a in animals:
            if not a.gone and p.pos.distance_to(a.pos) <= s["reach"]:
                _startle(a, s["takes"], s["frights"], true)
    _clear_gone()
    return true


## What a piece brings when it is sold: a share of all that was paid for it.
func worth(p: Piece) -> int:
    var paid := 0
    for i in p.level + 1:
        paid += int(PIECES[p.kind][i]["cost"])
    return floori(paid * SELL_SHARE)


## Takes a piece away again. Never closes a way: it only makes room.
func sell(p: Piece) -> bool:
    if state != State.ON or not pieces.has(p):
        return false
    acorns += worth(p)
    for r in p.runners:
        _stand_up(r)
    for a in animals:
        if a.prey == p:
            _stop_trick(a)
    if p.kind == "moses":
        _powder = p.wait
    pieces.erase(p)
    ground[p.cell] = Ground.OPEN
    _forget_maps()
    return true


## Sets a smoke pot up again that a raccoon has pushed over. It costs nothing. False when
## it stands.
func right(p: Piece) -> bool:
    if state != State.ON or not pieces.has(p) or not p.tipped:
        return false
    p.tipped = false
    return true


## Whether the next wave can be called: the last one is out of the woods, and there
## is another.
func may_send() -> bool:
    return state == State.ON and _queue.is_empty() and wave < _waves.size()


## Calls the next wave now. The first one comes only when it is called. Each second
## that a later one comes early is worth points.
func send_next() -> bool:
    if not may_send():
        return false
    if wave > 0:
        points += ceili(to_next) * EARLY_POINTS
    _begin_wave()
    return true


# --- Time --------------------------------------------------------------------


func update(dt: float) -> void:
    _behind += clampf(dt, 0.0, MAX_CATCH_UP)
    while _behind >= STEP:
        _behind -= STEP
        step()


## One fixed step of the watch.
func step() -> void:
    _walk_home()
    if state != State.ON:
        return
    clock += STEP
    _run_waves()
    for a in animals:
        a.slow = 1.0
        a.eat_left = maxf(0.0, a.eat_left - STEP)
        a.eat_again = maxf(0.0, a.eat_again - STEP)
        a.scare_left = maxf(0.0, a.scare_left - STEP)
        a.scare_again = maxf(0.0, a.scare_again - STEP)
    _powder = maxf(0.0, _powder - STEP)
    for p in pieces:
        p.robbed = maxf(0.0, p.robbed - STEP)
        if p.busy > 0.0:
            p.busy = maxf(0.0, p.busy - STEP)
            if p.busy <= 0.0:
                _tell("better", p.pos)
        match p.kind:
            "fence":
                pass
            "apples":
                _throw_apples(p)
            "smoke":
                _blow_smoke(p)
            "scarecrow":
                _catch_the_wind(p)
            "moses":
                p.wait = maxf(0.0, p.wait - STEP)
            _:
                for r in p.runners:
                    _run(p, r)
    _fly_apples()
    for a in animals:
        if a.gone:
            continue
        if a.flies:
            _fly(a)
        elif a.trick != Trick.NONE:
            _play_trick(a)
        else:
            _walk(a)
    _clear_gone()
    if sheaves <= 0:
        _end(State.LOST)
    elif wave == _waves.size() and _queue.is_empty() and animals.is_empty():
        _end(State.WON)
    elif _queue.is_empty() and animals.is_empty():
        _pay()


func _end(how: State) -> void:
    state = how
    apples.clear()
    _tell("over", Vector2.ZERO, {"won": how == State.WON})


func _tell(what: String, pos: Vector2, more := {}) -> void:
    var e := {"what": what, "pos": pos}
    e.merge(more)
    _events.append(e)


# --- Waves -------------------------------------------------------------------


## Once for each wave. Whatever the raccoons did is put right as well.
func _pay() -> void:
    for p in pieces:
        p.tipped = false
        p.robbed = 0.0
    if _owed == 0:
        return
    acorns += _owed
    _tell("pay", Vector2.ZERO, {"acorns": _owed})
    _owed = 0


func _begin_wave() -> void:
    _pay()
    # After the last one there is nothing left to buy.
    _owed = WAVE_PAY if wave + 1 < _waves.size() else 0
    for group: Array in _waves[wave]:
        for i in int(group[1]):
            _queue.append([group[0], float(group[2])])
    _queue_wait = 0.0
    _way_out = _cells_of(coming_from)
    _unused = coming_from.duplicate()
    wave += 1
    _choose_gaps()
    to_next = WAVE_GAP
    _tell("wave", Vector2.ZERO, {"wave": wave})


## Where the wave after this one comes out. Never twice running out of the same single gap: a
## maze that is right for one of them is not enough.
func _choose_gaps() -> void:
    if _only_the_middle():
        coming_from = [_middle_gap()]
        return
    var from: Array[int] = []
    for gap in gaps.size():
        if _gaps_at_once() == 2 or coming_from != [gap]:
            from.append(gap)
    while from.size() > _gaps_at_once():
        from.remove_at(_rng.randi_range(0, from.size() - 1))
    coming_from = from


## These three are about the next wave.
func _only_the_middle() -> bool:
    return wave < MIDDLE_WAVES or gaps.size() == 1


func _gaps_at_once() -> int:
    return 2 if wave + 1 >= TWO_GAPS_FROM and gaps.size() > 1 else 1


func _middle_gap() -> int:
    @warning_ignore("integer_division")
    return gaps.size() / 2


func _cells_of(which: Array[int]) -> Array[int]:
    var out: Array[int] = []
    for gap in which:
        out.append_array(gaps[gap])
    return out


func _run_waves() -> void:
    if not _queue.is_empty():
        _queue_wait -= STEP
        # Not a loop: two animals never come out in one step.
        if _queue_wait <= 0.0:
            var due: Array = _queue.pop_front()
            _come_out(due[0])
            if not _queue.is_empty():
                _queue_wait += float(_queue[0][1])
        return
    if wave == 0 or wave == _waves.size():
        return
    to_next = maxf(0.0, to_next - STEP)
    if to_next <= 0.0:
        _begin_wave()


func _come_out(kind: String) -> Animal:
    var about: Dictionary = ANIMALS[kind]
    var a := Animal.new()
    _last_id += 1
    a.id = _last_id
    a.kind = kind
    a.full_wish = about["wish"] * pow(WISH_GROWTH, maxi(0, wave - 1))
    a.wish = a.full_wish
    a.flies = about["flies"]
    a.jumps = about["jumps"]
    a.robs = about["robs"]
    a.digs = about["digs"]
    # Somebody comes out of each gap in which eyes were seen, and the rest as chance has it.
    var out_of: Array[int] = _way_out
    if not _unused.is_empty():
        out_of = _cells_of([_unused.pop_at(_rng.randi_range(0, _unused.size() - 1))] as Array[int])
    a.cell = out_of[_rng.randi_range(0, out_of.size() - 1)]
    a.pos = middle(a.cell)
    a.land = middle(corn[_rng.randi_range(0, corn.size() - 1)])
    animals.append(a)
    return a


func _clear_gone() -> void:
    var any := false
    for a in animals:
        if a.gone:
            any = true
            leaving.append(a)
    if any:
        animals = animals.filter(func(a: Animal) -> bool: return not a.gone)


# --- The ways through the maze -----------------------------------------------


## The steps out of a cell as [cell, cost, cell, cost, …]. A step across a corner needs
## both cells beside it free, so a slanting row of pieces is a wall. A jump goes straight
## over one piece into a free cell; trees and the sitting duck are not jumped. A tunnel
## goes straight under one piece or more, but not into the corn.
func _steps_from(cell: int, jumps: bool, digs := false) -> PackedInt32Array:
    var out := PackedInt32Array()
    var x := cell % cols
    @warning_ignore("integer_division")
    var y := cell / cols
    for k in 8:
        var nx := x + DX[k]
        var ny := y + DY[k]
        if not _is(nx, ny, Ground.OPEN):
            if jumps and k < 4 and _is(nx, ny, Ground.PIECE) and _is(nx + DX[k], ny + DY[k], Ground.OPEN):
                out.append((ny + DY[k]) * cols + nx + DX[k])
                out.append(JUMP)
            if digs and k < 4:
                var thick := 0
                while thick < DIG_UNDER and _is(nx + DX[k] * thick, ny + DY[k] * thick, Ground.PIECE):
                    thick += 1
                var to := (ny + DY[k] * thick) * cols + nx + DX[k] * thick
                if thick > 0 and _is(nx + DX[k] * thick, ny + DY[k] * thick, Ground.OPEN) and not corn.has(to):
                    out.append(to)
                    out.append(DIG_SAVES + (thick + 1) * STRAIGHT)
            continue
        if k < 4:
            out.append(ny * cols + nx)
            out.append(STRAIGHT)
        elif _is(nx, y, Ground.OPEN) and _is(x, ny, Ground.OPEN):
            out.append(ny * cols + nx)
            out.append(DIAGONAL)
    return out


func _is(x: int, y: int, what: Ground) -> bool:
    return x >= 0 and y >= 0 and x < cols and y < rows and ground[y * cols + x] == what


## How far every cell is from the nearest of `goals`; FAR where there is no way.
## Dijkstra with a ring of buckets: a step costs JUMP at the most, so what is found
## at distance d always lands in another bucket than the one being read.
## No way leads through a cell of `shun`.
func _distances(goals: Array[int], jumps: bool, shun: Array[int] = []) -> PackedInt32Array:
    var dist := PackedInt32Array()
    dist.resize(ground.size())
    dist.fill(FAR)
    var ring: Array[Array] = []
    for i in JUMP + 1:
        ring.append([])
    var waiting := 0
    for c in goals:
        dist[c] = 0
        ring[0].append(c)
        waiting += 1
    var d := 0
    while waiting > 0:
        var here: Array = ring[d % ring.size()]
        for c: int in here:
            waiting -= 1
            if dist[c] != d:
                continue  # a shorter way was found since
            var steps := _steps_from(c, jumps)
            for i in range(0, steps.size(), 2):
                var to := steps[i]
                var far := d + steps[i + 1]
                if far < dist[to] and not shun.has(to):
                    dist[to] = far
                    ring[far % ring.size()].append(to)
                    waiting += 1
        here.clear()
        d += 1
    return dist


## How far each cell is from the corn, or from the woods, for one who only walks or for
## one who jumps as well. A map takes about a millisecond on a desktop, more in a
## browser, so it is made when it is first needed.
func _map(to_woods: bool, jumps: bool) -> PackedInt32Array:
    var i := int(to_woods) * 2 + int(jumps)
    if _maps[i].is_empty():
        if to_woods:
            # Not through the corn: one that is chased would eat on its way.
            _maps[i] = _distances(woods, jumps, corn)
        else:
            _maps[i] = _distances(corn, jumps)
    return _maps[i]


## How far each cell is from the corn for a groundhog that may still dig, which is once: behind
## its tunnel it is as far as for everybody who walks. So it begins with every tunnel there could
## be, each at its own distance, and spreads from there and from the corn.
func _dig_map() -> PackedInt32Array:
    if not _maps[4].is_empty():
        return _maps[4]
    var walk := _map(false, false)
    var dist := PackedInt32Array()
    dist.resize(ground.size())
    dist.fill(FAR)
    var found := {}  # distance -> the cells found at it
    var waiting := 0
    for c in ground.size():
        if ground[c] != Ground.OPEN:
            continue
        if corn.has(c):
            dist[c] = 0
        else:
            var steps := _steps_from(c, false, true)
            for i in range(0, steps.size(), 2):
                if steps[i + 1] > DIG_SAVES and walk[steps[i]] < FAR:
                    dist[c] = mini(dist[c], walk[steps[i]] + steps[i + 1])
        if dist[c] < FAR:
            found.get_or_add(dist[c], []).append(c)
            waiting += 1
    var d := 0
    while waiting > 0:
        # A step costs something, so nothing is added to the list that is being read.
        for c: int in found.get(d, []):
            waiting -= 1
            if dist[c] != d:
                continue  # a shorter way was found since
            var steps := _steps_from(c, false)
            for i in range(0, steps.size(), 2):
                var far := d + steps[i + 1]
                if far < dist[steps[i]]:
                    dist[steps[i]] = far
                    found.get_or_add(far, []).append(steps[i])
                    waiting += 1
        d += 1
    _maps[4] = dist
    return dist


## The ground has changed: the maps are made anew.
func _forget_maps() -> void:
    _maps = [PackedInt32Array(), PackedInt32Array(), PackedInt32Array(), PackedInt32Array(), PackedInt32Array()]
    _ways_to = {}


## How far every cell is from this one, for one who walks. It may be a kennel: the way
## then ends, or begins, at a piece. Kept until the ground changes, because several dogs
## run over the same few cells again and again.
func _way_to(goal: int) -> PackedInt32Array:
    if not _ways_to.has(goal):
        _ways_to[goal] = _distances([goal] as Array[int], false)
    return _ways_to[goal]


## Whether a step leads out of this cell to where the corn can be reached. The dogs run
## on that ground and nowhere else, so one that has such a step gets everywhere on it: the
## corn is open ground in one piece (night_watch_test checks it), and joins what reaches it.
func _has_way_out(cell: int, walk: PackedInt32Array) -> bool:
    var steps := _steps_from(cell, false)
    for i in range(0, steps.size(), 2):
        if walk[steps[i]] < FAR:
            return true
    return false


## Whether a piece, or the duck, may stand in this cell: open ground, nobody there, and
## it closes no way. A kennel needs a way out for its dog as well.
func _may_stand(cell: int, what: Ground, is_kennel := false) -> Why:
    if cell < 0 or cell >= ground.size() or ground[cell] == Ground.WILD:
        return Why.GROUND
    if woods.has(cell) or corn.has(cell):
        return Why.GROUND
    if ground[cell] != Ground.OPEN:
        return Why.TAKEN
    for a in animals:
        if not a.flies and not a.gone and (a.cell == cell or a.next == cell):
            return Why.ANIMAL
    for p in pieces:
        if p.kind == "dog" and p.runners.any(func(r: Runner) -> bool: return r.cell == cell):
            return Why.ANIMAL
    # It stands there for the length of the question.
    ground[cell] = what
    var walk := _distances(corn, false)
    var why := Why.OK
    if _is_closed(walk):
        why = Why.CLOSES
    elif _shuts_in_a_dog(walk) or (is_kennel and not _has_way_out(cell, walk)):
        why = Why.SHUTS_IN
    ground[cell] = Ground.OPEN
    return why


## Whether the ground as it is keeps a dog from leaving its kennel or from getting back.
func _shuts_in_a_dog(walk: PackedInt32Array) -> bool:
    for p in pieces:
        if p.kind != "dog":
            continue
        if not _has_way_out(p.cell, walk):
            return true
        for r in p.runners:
            if r.cell != p.cell and walk[r.cell] >= FAR:
                return true
    return false


## Whether the ground as it is leaves the woods, or anybody who is out, without a way to
## the corn. `walk` is the map to the corn for this ground, made for the question: those
## that were made before do not know it.
func _is_closed(walk: PackedInt32Array) -> bool:
    for c in woods:
        if walk[c] >= FAR:
            return true
    var jump := PackedInt32Array()
    for a in animals:
        if a.flies or a.gone:
            continue
        # Where it goes, and where it comes from: a fright sends it back there. Not from a jump,
        # nor from under the ground.
        var needs: Array[int] = []
        if a.next >= 0:
            needs.append(a.next)
        if not a.jumping and a.trick != Trick.UNDER:
            needs.append(a.cell)
        for at in needs:
            if walk[at] < FAR:
                continue
            # Only one who jumps can be where no walker gets.
            if not a.jumps:
                return true
            if jump.is_empty():
                jump = _distances(corn, true)
            if jump[at] >= FAR:
                return true
    return false


func _put(kind: String, cell: int, level: int) -> Piece:
    var p := Piece.new()
    _last_id += 1
    p.id = _last_id
    p.kind = kind
    p.cell = cell
    p.pos = middle(cell)
    p.level = level
    _house_runners(p)
    pieces.append(p)
    ground[cell] = Ground.PIECE
    return p


func _house_runners(p: Piece) -> void:
    while p.runners.size() < int(stats(p).get("runners", 0)):
        var r := Runner.new()
        r.pos = p.pos
        r.cell = p.cell
        p.runners.append(r)


# --- Animals -----------------------------------------------------------------


## How far an animal still has to the corn, in cells. For who is aimed at first.
func way_left(a: Animal) -> float:
    if a.flies:
        return a.pos.distance_to(a.land)
    var at := a.cell
    if a.next >= 0 and a.trick != Trick.DIG:
        at = a.next
    return _map(false, a.jumps)[at] / float(STRAIGHT) + a.pos.distance_to(middle(at))


func _walk(a: Animal) -> void:
    if a.eat_left > 0.0:
        return
    var speed: float = ANIMALS[a.kind]["speed"] * a.slow
    if a.scare_left > 0.0:
        speed *= FLEE_SPEED
    if a.jumping:
        speed = ANIMALS[a.kind]["speed"] * JUMP_SPEED
    var go := speed * STEP
    while go > 0.0:
        if a.next < 0:
            if _begin_trick(a):
                return
            _choose_step(a)
            if a.next < 0 or a.trick != Trick.NONE:
                return
        var to := middle(a.next)
        var rest := a.pos.distance_to(to)
        if rest > go:
            a.pos = a.pos.move_toward(to, go)
            return
        go -= rest
        a.pos = to
        a.cell = a.next
        a.next = -1
        if corn.has(a.cell):
            _eat_corn(a)
            return
        if a.jumping:
            a.jumping = false
            return  # it lands, and walks on in the next step


## The next cell on the way to the corn, or back to the woods while it is chased.
## Chased to the edge of the woods it stands there, and also where no way leads back.
## A groundhog looks for the best place for its tunnel from the start, and digs when it is there.
func _choose_step(a: Animal) -> void:
    var digs := a.digs and a.scare_left <= 0.0
    var map := _dig_map() if digs else _map(a.scare_left > 0.0, a.jumps)
    if map[a.cell] == 0:
        return
    var steps := _steps_from(a.cell, a.jumps, digs)
    var best := FAR
    var cost := 0
    for i in range(0, steps.size(), 2):
        # Behind a tunnel it walks.
        var rest := _map(false, false) if steps[i + 1] > DIG_SAVES else map
        var far := rest[steps[i]] + steps[i + 1]
        if far < best:
            best = far
            a.next = steps[i]
            cost = steps[i + 1]
    a.jumping = cost == JUMP
    if cost > DIG_SAVES:
        # Nothing is built at the other end from now on, and it has a way to the corn.
        a.digs = false
        a.trick = Trick.DIG
        a.trick_left = DIG_TIME
        _tell("dig", a.pos, {"id": a.id})
    if a.jumping:
        _tell("jump", a.pos, {"id": a.id})


## In the middle of a cell: is there something for a raccoon to do? It does it once, and not
## while it is chased.
func _begin_trick(a: Animal) -> bool:
    if a.scare_left > 0.0:
        return false
    if a.robs:
        var p := _tempts(a)
        if p == null:
            return false
        a.robs = false
        a.prey = p
        a.trick = Trick.STEAL if p.kind == "apples" else Trick.PUSH
        a.trick_left = STEAL_TIME if p.kind == "apples" else PUSH_TIME
        _tell("steal" if p.kind == "apples" else "push", p.pos, {"id": a.id})
        return true
    return false


## A boy with apples or a pot that stands, right beside it, and nobody is at it yet.
func _tempts(a: Animal) -> Piece:
    var x := a.cell % cols
    @warning_ignore("integer_division")
    var y := a.cell / cols
    for k in 4:
        if not _is(x + DX[k], y + DY[k], Ground.PIECE):
            continue
        var p := piece_at((y + DY[k]) * cols + x + DX[k])
        if p.busy > 0.0:
            continue
        if not (p.kind == "apples" and p.robbed <= 0.0) and not (p.kind == "smoke" and not p.tipped):
            continue
        if not animals.any(func(b: Animal) -> bool: return b.trick != Trick.NONE and b.prey == p):
            return p
    return null


func _play_trick(a: Animal) -> void:
    a.trick_left -= STEP
    if a.trick == Trick.UNDER:
        a.pos = a.pos.move_toward(middle(a.next), UNDER_SPEED * STEP)
    if a.trick_left > 0.0:
        return
    match a.trick:
        # A piece that is sold ends the trick (sell), so the prey is there.
        Trick.STEAL:
            a.prey.robbed = ROBBED_TIME
            a.loot = true
            _tell("stolen", a.prey.pos, {"id": a.id})
            _stop_trick(a)
        Trick.PUSH:
            a.prey.tipped = true
            _tell("tipped", a.prey.pos, {"id": a.id, "from": a.pos})
            a.trick = Trick.PROUD
            a.trick_left = PROUD_TIME
        Trick.DIG:
            a.trick = Trick.UNDER
            a.trick_left = a.pos.distance_to(middle(a.next)) / UNDER_SPEED
            _tell("under", a.pos, {"id": a.id})
        Trick.UNDER:
            a.pos = middle(a.next)
            a.cell = a.next
            a.next = -1
            a.trick = Trick.UP
            a.trick_left = DIG_TIME
            _tell("up", a.pos, {"id": a.id})
        Trick.PROUD, Trick.UP:
            _stop_trick(a)


func _stop_trick(a: Animal) -> void:
    # Not yet under the ground: it stays on this side.
    if a.trick == Trick.DIG:
        a.next = -1
    a.trick = Trick.NONE
    a.trick_left = 0.0
    a.prey = null


func _fly(a: Animal) -> void:
    if a.eat_left > 0.0:
        return
    if a.scare_left > 0.0:
        # Back to the woods, as far as their edge.
        a.pos.x = maxf(0.5, a.pos.x - ANIMALS[a.kind]["speed"] * FLEE_SPEED * STEP)
        return
    a.pos = a.pos.move_toward(a.land, ANIMALS[a.kind]["speed"] * STEP)
    if a.pos.is_equal_approx(a.land):
        _eat_corn(a)


func _eat_corn(a: Animal) -> void:
    a.gone = true
    a.fed = true
    sheaves = maxi(0, sheaves - 1)
    _tell("ate", a.pos, {"id": a.id, "kind": a.kind})


## Takes away some of an animal's wish. True when that was the last of it.
func _change_mind(a: Animal, takes: float) -> bool:
    a.wish -= takes
    if a.wish > 0.0:
        return false
    a.wish = 0.0
    a.gone = true
    var pays := int(ANIMALS[a.kind]["pays"])
    acorns += pays
    points += pays * 10
    _tell("home", a.pos, {"id": a.id, "kind": a.kind, "acorns": pays})
    return true


## A dog or a duck is after it: it turns round and runs back the way it came. In a jump
## nothing stops or turns it; it only wishes for less. When that was the last of its wish
## it runs home from there, even if it was about to land in the corn. A trick that is not
## finished comes to nothing, and there is no second one. An apple that it carried is lost.
## Who has just recovered from a fright is not startled again so soon, except by Moses's shot
## (always): he has to load for it, so nobody is held for good that way.
func _startle(a: Animal, takes: float, lasts := SCARE_TIME, always := false) -> void:
    if a.trick == Trick.UNDER:
        return
    if _change_mind(a, takes) or a.jumping or (a.scare_again > 0.0 and not always):
        return
    _stop_trick(a)
    a.loot = false
    a.scare_left = lasts
    a.scare_again = SCARE_AGAIN + lasts - SCARE_TIME
    a.eat_left = 0.0
    # Its last cell is still free and has a way: _may_stand looks after both.
    if a.next >= 0:
        var back := a.cell
        a.cell = a.next
        a.next = back


func _walk_home() -> void:
    if leaving.is_empty():
        return
    for a in leaving:
        a.pos.x -= HOME_SPEED * STEP
    leaving = leaving.filter(func(a: Animal) -> bool: return a.pos.x > -1.0)


# --- Pieces ------------------------------------------------------------------


## At the one nearest to the corn, but at none that has enough apples coming already:
## else a tight maze, where many throwers reach the same animal, is worse than a row.
func _throw_apples(p: Piece) -> void:
    p.wait = maxf(0.0, p.wait - STEP)
    if p.wait > 0.0 or p.robbed > 0.0 or p.busy > 0.0:
        return
    var s := stats(p)
    var best: Animal = null
    var best_left := 0.0
    for a in animals:
        if a.gone or a.trick == Trick.UNDER or a.coming >= a.wish or p.pos.distance_to(a.pos) > s["reach"]:
            continue
        var left := way_left(a)
        if best == null or left < best_left:
            best = a
            best_left = left
    if best == null:
        return
    p.wait = s["every"]
    var apple := Apple.new()
    apple.from = p.pos
    apple.to = best.pos
    apple.time = maxf(0.1, p.pos.distance_to(best.pos) / APPLE_SPEED)
    apple.takes = s["takes"]
    apple.target = best
    best.coming += apple.takes
    apples.append(apple)
    _tell("throw", p.pos, {"to": best.pos})


## An apple goes where its animal goes. If the animal has left meanwhile, it lands
## where that was, and nothing happens. The same when it has gone under the ground.
func _fly_apples() -> void:
    if apples.is_empty():
        return
    for apple in apples:
        apple.t += STEP
        if not apple.target.gone and apple.target.trick != Trick.UNDER:
            apple.to = apple.target.pos
        if apple.t < apple.time:
            continue
        _tell("land", apple.to)
        var a := apple.target
        a.coming -= apple.takes
        if a.gone or a.trick == Trick.UNDER:
            continue
        # Whoever is busy does not stop for it either.
        if _change_mind(a, apple.takes) or a.jumping or a.scare_left > 0.0 or a.trick != Trick.NONE:
            continue
        if a.eat_again <= 0.0:
            a.eat_left = EAT_TIME
            a.eat_again = EAT_AGAIN
    apples = apples.filter(func(apple: Apple) -> bool: return apple.t < apple.time)


## Two pots on one place are no slower than the better one.
func _blow_smoke(p: Piece) -> void:
    if p.tipped or p.busy > 0.0:
        return
    var s := stats(p)
    for a in animals:
        if not a.flies and p.pos.distance_to(a.pos) <= s["reach"]:
            a.slow = minf(a.slow, s["slows"])


## A gust swings the scarecrow's arms when somebody comes near it who has not seen that yet.
## All of those who are near take fright.
func _catch_the_wind(p: Piece) -> void:
    p.wait = maxf(0.0, p.wait - STEP)
    if p.wait > 0.0 or p.busy > 0.0:
        return
    var s := stats(p)
    var near := animals.filter(func(a: Animal) -> bool:
        return not a.gone and not a.jumping and a.trick != Trick.UNDER and a.scare_again <= 0.0 and not p.known.has(a.id) and p.pos.distance_to(a.pos) <= s["reach"])
    if near.is_empty():
        return
    p.wait = s["every"]
    _tell("gust", p.pos)
    for a: Animal in near:
        p.known[a.id] = true
        _startle(a, s["takes"], s["frights"])


## A dog or a duck, for one step.
func _run(p: Piece, r: Runner) -> void:
    var s := stats(p)
    match r.run:
        Run.REST:
            r.wait = maxf(0.0, r.wait - STEP)
            if r.wait <= 0.0 and p.busy <= 0.0:
                _set_off(p, r)
        Run.OUT:
            r.left -= STEP
            r.bite = maxf(0.0, r.bite - STEP)
            if r.left <= 0.0 or r.target.gone or r.target.trick == Trick.UNDER:
                _turn_back(r)
                return
            if p.kind == "dog":
                var goal := _where_is(r.target)
                # In a jump it may be over a piece. The dog waits for it where it lands.
                var to := middle(goal) if r.target.jumping else r.target.pos
                if not _run_round(r, goal, to, s["speed"] * STEP):
                    _turn_back(r)
                    return
            else:
                r.pos = r.pos.move_toward(r.target.pos, s["speed"] * STEP)
            if r.bite <= 0.0 and r.pos.distance_to(r.target.pos) <= TOUCH:
                _reach(p, r)
        Run.GO_SIT:
            var spot := middle(r.sit)
            r.pos = r.pos.move_toward(spot, s["speed"] * STEP)
            if r.pos.is_equal_approx(spot):
                _sit_down(r)
        Run.SIT:
            r.left -= STEP
            if r.left <= 0.0:
                _stand_up(r)
                var who := _whom(p, r)
                if who == null:
                    _turn_back(r)
                else:
                    _chase(p, r, who)
        Run.BACK:
            if p.kind == "dog":
                _run_round(r, p.cell, p.pos, s["speed"] * STEP)
            else:
                r.pos = r.pos.move_toward(p.pos, s["speed"] * STEP)
            if r.pos.is_equal_approx(p.pos):
                r.run = Run.REST
                r.wait = s["every"]


## The cell of an animal for a dog that is after it: the nearer one of the two that it is
## between. Both are open ground, which the cell under it need not be when it cuts a corner.
func _where_is(a: Animal) -> int:
    # Who digs is still on this side of the wall.
    if a.next < 0 or a.trick == Trick.DIG:
        return a.cell
    if a.jumping or a.pos.distance_to(middle(a.next)) < a.pos.distance_to(middle(a.cell)):
        return a.next
    return a.cell


## The dog runs this far on the shortest way to `to`, a place in the cell `goal`, from the
## middle of one cell to the next. False when there is no way.
func _run_round(r: Runner, goal: int, to: Vector2, far: float) -> bool:
    while far > 0.0:
        var next := _next_on_way(r.cell, goal)
        if next < 0:
            return false
        var at := to if next == goal else middle(next)
        var rest := r.pos.distance_to(at)
        r.pos = r.pos.move_toward(at, far)
        far -= rest
        # Not the cell of a piece whose corner it just touches.
        var under := cell_at(r.pos)
        if under == next or ground[under] == Ground.OPEN:
            r.cell = under
        if next == goal:
            return true
    return true


## The cell after this one on the shortest way to `goal`, or -1. From the goal, and from
## beside it, that is the goal itself.
func _next_on_way(cell: int, goal: int) -> int:
    var way := _way_to(goal)
    # A kennel is no open ground, so no step leads into it; but one step away is beside it.
    if way[cell] <= DIAGONAL:
        return goal
    var steps := _steps_from(cell, false)
    var best := FAR
    var next := -1
    for i in range(0, steps.size(), 2):
        var far := way[steps[i]] + steps[i + 1]
        if far < best:
            best = far
            next = steps[i]
    return next


func _turn_back(r: Runner) -> void:
    r.run = Run.BACK
    r.target = null


func _set_off(p: Piece, r: Runner) -> void:
    var who := _whom(p, r)
    if who == null:
        return
    if p.kind == "duck" and _rng.randf() < DUCK_SITS:
        r.sit = _spot_in_front(p, r)
        if r.sit >= 0:
            r.run = Run.GO_SIT
            return
    _chase(p, r, who)


func _chase(p: Piece, r: Runner, who: Animal) -> void:
    r.target = who
    r.run = Run.OUT
    r.left = stats(p)["runs"]
    r.bite = 0.0
    _tell("chase", r.pos, {"by": p.kind, "id": who.id})


## The dog takes the one nearest to the corn, wherever that is, but for a deer in a place
## that only a jump leads to. The duck takes no orders:
## it goes for the largest within its reach.
func _whom(p: Piece, r: Runner) -> Animal:
    var reach: float = stats(p)["reach"]
    var best: Animal = null
    var best_rank := 0.0
    for a in animals:
        if a.flies or a.gone or a.trick == Trick.UNDER or (reach > 0.0 and p.pos.distance_to(a.pos) > reach):
            continue
        var rank := -way_left(a)
        if p.kind == "duck":
            # Of two of a size, the nearer one. No way on a field is 1000 cells long.
            rank = ANIMALS[a.kind]["size"] * 1000.0 - r.pos.distance_to(a.pos)
        elif a.scare_again > 0.0 or _map(false, false)[_where_is(a)] >= FAR:
            continue
        if best == null or rank > best_rank:
            best = a
            best_rank = rank
    return best


func _reach(p: Piece, r: Runner) -> void:
    var s := stats(p)
    var around: float = s.get("around", 0.0)
    if around > 0.0:
        for a in animals:
            if a != r.target and not a.flies and not a.gone and a.pos.distance_to(r.target.pos) <= around:
                _startle(a, s["takes"])
    _startle(r.target, s["takes"])
    r.bite = 1.0
    if p.kind == "dog":
        _turn_back(r)


## A cell on the way of the nearest walker, a few steps ahead of it, where the duck is
## before it and may sit. -1 when there is none.
func _spot_in_front(p: Piece, r: Runner) -> int:
    var s := stats(p)
    var near: Animal = null
    for a in animals:
        if a.flies or a.gone or a.jumping or a.trick != Trick.NONE or a.scare_left > 0.0 or p.pos.distance_to(a.pos) > s["reach"]:
            continue
        if near == null or r.pos.distance_to(a.pos) < r.pos.distance_to(near.pos):
            near = a
    if near == null:
        return -1
    var map := _map(false, near.jumps)
    # The cell that it is walking into is the first one ahead.
    var at := near.next if near.next >= 0 else near.cell
    var ahead := 1 if near.next >= 0 else 0
    var way := near.pos.distance_to(middle(at))
    while ahead < SIT_FARTHEST:
        ahead += 1
        var steps := _steps_from(at, near.jumps)
        var nearer := -1
        var best := FAR
        for i in range(0, steps.size(), 2):
            var far := map[steps[i]] + steps[i + 1]
            if far < best:
                best = far
                nearer = steps[i]
        if nearer < 0 or map[nearer] >= map[at]:
            return -1
        var before := middle(at)
        at = nearer
        way += before.distance_to(middle(at))
        if ahead < SIT_NEAREST:
            continue
        var there_first: bool = r.pos.distance_to(middle(at)) / s["speed"] < way / ANIMALS[near.kind]["speed"]
        if there_first and _may_stand(at, Ground.DUCK) == Why.OK:
            # To where they come into this cell from, which in a bend is not where they are
            # now. On a way straight up or down that says nothing.
            var from := near.pos.x if is_equal_approx(before.x, middle(at).x) else before.x
            r.to_west = from <= middle(at).x
            return at
    return -1


## It sits only where that closes no way. Meanwhile somebody may have come there.
func _sit_down(r: Runner) -> void:
    if _may_stand(r.sit, Ground.DUCK) != Why.OK:
        r.sit = -1
        _turn_back(r)
        return
    r.run = Run.SIT
    r.left = SIT_TIME
    ground[r.sit] = Ground.DUCK
    _forget_maps()
    _tell("sit", r.pos)


func _stand_up(r: Runner) -> void:
    if r.run == Run.SIT:
        ground[r.sit] = Ground.OPEN
        _forget_maps()
    r.sit = -1


# --- Putting a watch away ----------------------------------------------------


## The watch as plain data that survives JSON, to carry on another time. Empty unless
## it is resting(). Afterwards every piece is as if just put up: dogs and ducks are in
## their places, and throwers have an apple in hand.
func save() -> Dictionary:
    if not resting():
        return {}
    var list: Array[Dictionary] = []
    for p in pieces:
        list.append({"kind": p.kind, "cell": p.cell, "level": p.level})
    return {
        "version": VERSION,
        "field": field_name,
        "watch": watch_name,
        # Text: a JSON number cannot hold all 64 bits of it.
        "rng": str(_rng.state),
        "wave": wave,
        "gaps": coming_from.duplicate(),
        "to_next": to_next,
        "clock": clock,
        "sheaves": sheaves,
        "acorns": acorns,
        "points": points,
        "pieces": list,
    }


## The watch that save() put away, or null when the data does not make one: another
## version, an unknown name, a number out of range, or a maze that could not be built.
## It does not prove that the watch was played: acorns, points and corn can be made up.
static func carry_on(data: Dictionary) -> RefCounted:
    if _number(data, "version") != VERSION:
        return null
    if not data.get("field") is String or not data.get("watch") is String or not data.get("rng") is String:
        return null
    # 64 bits have 20 characters at the most. Longer text makes to_int() log an error.
    if String(data["rng"]).length() > 20 or str(String(data["rng"]).to_int()) != data["rng"]:
        return null
    if not data.get("pieces") is Array:
        return null
    var w := start(data["field"], data["watch"], 0)
    if w == null:
        return null
    for key: String in ["wave", "sheaves", "acorns", "points"]:
        if _whole(data, key) < 0:
            return null
    if _number(data, "clock") < 0.0 or data["clock"] > MOST:
        return null
    if _number(data, "to_next") < 0.0 or data["to_next"] > WAVE_GAP:
        return null
    w.wave = int(data["wave"])
    w.to_next = float(data["to_next"])
    w.clock = float(data["clock"])
    w.sheaves = int(data["sheaves"])
    w.acorns = int(data["acorns"])
    w.points = int(data["points"])
    if w.wave >= w.waves_total() or w.sheaves < 1 or w.sheaves > SHEAVES:
        return null
    if not w._take_gaps(data.get("gaps")):
        return null
    for row: Variant in data["pieces"]:
        if not row is Dictionary or not w._put_back(row):
            return null
    w._forget_maps()
    w._rng.state = String(data["rng"]).to_int()
    return w


## Where the next wave of a saved watch comes out, from the north. Only what _choose_gaps()
## could have chosen for that wave.
func _take_gaps(from: Variant) -> bool:
    if not from is Array or from.size() != _gaps_at_once():
        return false
    coming_from = []
    for n: Variant in from:
        var gap := _whole({"gap": n}, "gap")
        if gap < 0 or gap >= gaps.size() or (not coming_from.is_empty() and gap <= coming_from[-1]):
            return false
        coming_from.append(gap)
    if _only_the_middle():
        return coming_from == [_middle_gap()]
    # The wave before this one came out of the middle.
    return wave != MIDDLE_WAVES or coming_from != [_middle_gap()]


func _put_back(row: Dictionary) -> bool:
    if not row.get("kind") is String or not PIECES.has(row["kind"]):
        return false
    var cell := _whole(row, "cell")
    var level := _whole(row, "level")
    if level < 0 or level >= PIECES[row["kind"]].size() or _may_stand(cell, Ground.PIECE) != Why.OK:
        return false
    if row["kind"] == "moses" and pieces.any(func(p: Piece) -> bool: return p.kind == "moses"):
        return false
    _put(row["kind"], cell, level)
    return true


## A number from saved data, or -1 for none. JSON makes every number a float.
static func _number(data: Dictionary, key: String) -> float:
    var v: Variant = data.get(key)
    if (v is int or v is float) and is_finite(v):
        return float(v)
    return -1.0


## A whole number from 0 to MOST from saved data, or -1.
static func _whole(data: Dictionary, key: String) -> int:
    var v := _number(data, key)
    if v < 0.0 or v > MOST or v != floorf(v):
        return -1
    return int(v)
