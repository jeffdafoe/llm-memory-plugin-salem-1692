extends RefCounted
## The rules of the chymist's tray (LLM-1702), and nothing else: no nodes, no drawing, no
## engine call. A puzzle in the manner of the old rune matching games.
##
##   var tray := Tray.new(1)      # the first of TRAYS
##   tray.lay(cell)               # the next tile, there; null when it may not
##   tray.melt()                  # the next tile, into the crucible
##
## The tray has COLS x ROWS squares, all of them sooty. A square gets bright when a tile is
## laid on it, and stays so. All of them bright: the tray is won. A full row or column goes
## away and makes room.
##
## A cell is one number, y * COLS + x. A tile is one number too: sign * COLOURS + colour, or
## BLANK, which fits beside anything, or SKULL, which is laid on a tile and takes it away.

const COLS := 9
const ROWS := 8
const CELLS := COLS * ROWS
const COLOURS := 6
const NONE := -1
const BLANK := 36
const SKULL := 37
## So many tiles the crucible holds. One more cracks it.
const COALS := 3
const MIDDLE := 4 * COLS + 4

## How many signs and colours each tray has. This is what makes one harder than another;
## the bots of LLM-1702 say how much.
const TRAYS := [
    {"signs": 4, "colours": 3},
    {"signs": 4, "colours": 4},
    {"signs": 5, "colours": 4},
    {"signs": 5, "colours": 5},
    {"signs": 6, "colours": 5},
    {"signs": 6, "colours": 6},
]
const BLANK_CHANCE := 0.05
const SKULL_CHANCE := 0.05
## A skull comes only when there are more tiles than this: before, it could only do harm.
const SKULL_FROM := 3

enum State { ON, WON, CRACKED }
## Why a tile cannot go somewhere.
enum Why { OK, OVER, TAKEN, EMPTY, ALONE, CLASH }

## The number of the tray, from 1.
var level := 1
var tiles := PackedInt32Array()
var bright := PackedByteArray()
var crucible := 0
var state := State.ON
var next := NONE
## Tiles laid or melted so far.
var used := 0

var _rng := RandomNumberGenerator.new()


## What lay() did.
class Laid:
    var tile := NONE
    ## The tile that a skull took away.
    var taken := NONE
    ## The tiles of full lines, cell -> tile. They are gone.
    var cleared := {}


func _init(which := 1, rng_seed := randi()) -> void:
    level = clampi(which, 1, TRAYS.size())
    _rng.seed = rng_seed
    tiles.resize(CELLS)
    tiles.fill(NONE)
    bright.resize(CELLS)
    # So that the first tile always fits.
    tiles[MIDDLE] = BLANK
    bright[MIDDLE] = 1
    next = _deal()


func signs() -> int:
    return TRAYS[level - 1]["signs"]


func colours() -> int:
    return TRAYS[level - 1]["colours"]


func _deal() -> int:
    var roll := _rng.randf()
    if roll < BLANK_CHANCE:
        return BLANK
    if roll < BLANK_CHANCE + SKULL_CHANCE and count() > SKULL_FROM:
        return SKULL
    return _rng.randi_range(0, signs() - 1) * COLOURS + _rng.randi_range(0, colours() - 1)


## Tiles on the tray.
func count() -> int:
    return CELLS - tiles.count(NONE)


## Squares that are still sooty.
func dark() -> int:
    return bright.count(0)


static func beside(cell: int) -> Array[int]:
    var out: Array[int] = []
    if cell >= COLS:
        out.append(cell - COLS)
    if cell % COLS < COLS - 1:
        out.append(cell + 1)
    if cell < CELLS - COLS:
        out.append(cell + COLS)
    if cell % COLS > 0:
        out.append(cell - 1)
    return out


## The same colour or the same sign.
static func agree(a: int, b: int) -> bool:
    if a == BLANK or b == BLANK:
        return true
    return a % COLOURS == b % COLOURS or a / COLOURS == b / COLOURS


## Asks if the next tile may go there.
func why(cell: int) -> Why:
    if state != State.ON:
        return Why.OVER
    if next == SKULL:
        return Why.OK if tiles[cell] != NONE else Why.EMPTY
    if tiles[cell] != NONE:
        return Why.TAKEN
    # On an empty tray it may lie anywhere.
    if count() == 0:
        return Why.OK
    var alone := true
    for near in beside(cell):
        if tiles[near] == NONE:
            continue
        alone = false
        if not agree(next, tiles[near]):
            return Why.CLASH
    return Why.ALONE if alone else Why.OK


## The tiles beside a cell that the next one does not agree with.
func clashes(cell: int) -> Array[int]:
    return beside(cell).filter(func(near: int) -> bool: return tiles[near] != NONE and not agree(next, tiles[near]))


## Every cell where the next tile may go.
func places() -> Array[int]:
    var out: Array[int] = []
    for cell in CELLS:
        if why(cell) == Why.OK:
            out.append(cell)
    return out


func lay(cell: int) -> Laid:
    if why(cell) != Why.OK:
        return null
    var done := Laid.new()
    done.tile = next
    if next == SKULL:
        done.taken = tiles[cell]
        tiles[cell] = NONE
    else:
        tiles[cell] = next
        bright[cell] = 1
        for at in _full_lines(cell):
            done.cleared[at] = tiles[at]
        for at: int in done.cleared:
            tiles[at] = NONE
    used += 1
    crucible = maxi(crucible - 1, 0)
    if dark() == 0:
        state = State.WON
    else:
        next = _deal()
    return done


## The cells of the row and the column through a cell, of each that is full.
func _full_lines(cell: int) -> Array[int]:
    var row := range(cell - cell % COLS, cell - cell % COLS + COLS)
    var column := range(cell % COLS, CELLS, COLS)
    var out: Array[int] = []
    for line: Array in [row, column]:
        if line.all(func(at: int) -> bool: return tiles[at] != NONE):
            for at: int in line:
                if not at in out:
                    out.append(at)
    return out


## Throws the next tile into the crucible.
func melt() -> void:
    if state != State.ON:
        return
    used += 1
    if crucible >= COALS:
        state = State.CRACKED
        return
    crucible += 1
    next = _deal()


# --- to keep a tray until later ---


func save() -> Dictionary:
    return {"level": level, "tiles": Array(tiles), "bright": Array(bright), "crucible": crucible, "next": next, "used": used}


## The tray of save(), or null for anything that is not one that could be played on.
static func carry_on(data: Variant) -> RefCounted:
    if not data is Dictionary:
        return null
    var kept := {}
    for key in ["level", "crucible", "next", "used"]:
        if not (data.get(key) is int or data.get(key) is float):
            return null
        kept[key] = int(data[key])
    for key in ["tiles", "bright"]:
        if not data.get(key) is Array or data[key].size() != CELLS:
            return null
        if not data[key].all(func(n: Variant) -> bool: return n is int or n is float):
            return null
        kept[key] = data[key].map(func(n: Variant) -> int: return int(n))
    if kept["level"] < 1 or kept["level"] > TRAYS.size() or kept["crucible"] < 0 or kept["crucible"] > COALS or kept["used"] < 0:
        return null
    var tray = load("res://scripts/tray.gd").new(kept["level"])
    if not tray._is_tile(kept["next"]) and kept["next"] != SKULL:
        return null
    if not kept["tiles"].all(func(tile: int) -> bool: return tile == NONE or tray._is_tile(tile)):
        return null
    tray.tiles = PackedInt32Array(kept["tiles"])
    tray.bright = PackedByteArray(kept["bright"].map(func(n: int) -> int: return 1 if n != 0 else 0))
    tray.crucible = kept["crucible"]
    tray.next = kept["next"]
    tray.used = kept["used"]
    return tray if tray.dark() > 0 else null


## A tile of this tray that can lie on it.
func _is_tile(tile: int) -> bool:
    return tile == BLANK or (tile >= 0 and tile < BLANK and tile / COLOURS < signs() and tile % COLOURS < colours())
