extends RefCounted
## Which picture of an animal of the night watch, or of the boy, to show (LLM-1622). The pictures and
## their table come from tools/char-art/nightpack.py; the rules are night_watch.gd.
##
##   const Art = preload("res://scripts/night_watch_art.gd")
##   var p := Art.look("buck", "jump", Art.facing(way), seconds, false)
##   # p.region is on the sheet NightWatchCells.SHEET, in px of that sheet, which is
##   # DENSITY times as fine as p.at. Draw it at p.at, which is measured
##   # from the animal's place on the ground, mirrored if p.mirrored.
##
## The movements: walk, flee (chased), eat, home (sent home) for every animal, fed for a
## crow that flies home with its grain, jump for the deer; run for the dog and the duck,
## back and sit for the duck. The boy has idle, ready (the sling goes round) and throw,
## which begins when the apple leaves the sling, at thrown_from(). The dog's kennel and the
## duck's basket have home (he is in) and out, the pot has smoke, the apple has fly. These
## look the same from everywhere: ask for "south". boy_cold and kennel_snow are for winter.
##
## The corn, also "south" only: corn0 and corn1 have spring, summer and autumn, and each of
## these with _shakes (somebody is in it) and _gone. In winter there is one crib for all of
## the corn, crib or crib_snow, with fill0 (empty) to fill4, and _shakes: crib_fill() says
## which. acorn falls when an animal goes home. stars (two, three) show the level of a piece.
##
## All fit the speeds of the rules at 32 px a cell. Whoever is
## slower or faster than that must count the seconds as much slower or faster, or the feet
## slide.
##
## In a jump the rules move the deer evenly, but it steps back, waits and leaps. So draw it
## at from.lerp(to, p.over) with the two places of the jump, and not at its place.

const Cells = preload("res://scripts/night_watch_cells.gd")

## The looks of each animal of the rules. Take one by the animal's id, so that it keeps it.
const LOOKS := {
    "deer": ["doe", "buck", "doe", "spotted"],
    "rabbit": ["rabbit"],
    "crow": ["crow"],
}


class Look:
    extends RefCounted
    var who := ""
    var move := ""
    var region := Rect2()
    var at := Rect2()
    var mirrored := false
    var over := -1.0  # how much of a jump is behind it, -1 for no jump


static func look_of(kind: String, id: int) -> String:
    var looks: Array = LOOKS[kind]
    return looks[id % looks.size()]


## Sideways wins on a slanting way: from the side one sees best what they do.
static func facing(way: Vector2) -> String:
    if absf(way.x) >= absf(way.y):
        return "west" if way.x < 0.0 else "east"
    return "north" if way.y < 0.0 else "south"


## Where an apple leaves the boy's sling, from his place on the ground.
static func thrown_from(toward: String) -> Vector2:
    var from: Array = Cells.THROWN_FROM["east" if toward == "west" else toward]
    return Vector2(-from[0] if toward == "west" else from[0], from[1])


## How long a movement takes, in seconds.
static func length(who: String, move: String) -> float:
    var ms := 0
    for f in Cells.FRAMES[who][move]["south"]:
        ms += f[1]
    return ms / 1000.0


## Which filling of the crib shows so many sheaves of all. Empty only when none is left.
static func crib_fill(sheaves: int, all: int) -> String:
    return "fill%d" % clampi(ceili(4.0 * sheaves / all), 0, 4)


## The picture after so many seconds of the movement. One that does not loop stays on its
## last picture.
static func look(who: String, move: String, toward: String, seconds: float, loops := true) -> Look:
    var mirrored := toward == "west"
    var frames: Array = Cells.FRAMES[who][move]["east" if mirrored else toward]
    var ms := maxf(0.0, seconds) * 1000.0
    if loops:
        var whole := 0
        for f in frames:
            whole += f[1]
        ms = fmod(ms, whole)
    var frame: Array = frames[-1]
    for f in frames:
        if ms < f[1]:
            frame = f
            break
        ms -= f[1]
    var c: int = frame[0] * 6
    var size := Vector2(Cells.CELLS[c + 2], Cells.CELLS[c + 3])
    var left: float = Cells.CELLS[c + 4]
    var p := Look.new()
    p.who = who
    p.move = move
    p.region = Rect2(Vector2(Cells.CELLS[c], Cells.CELLS[c + 1]) * Cells.DENSITY, size * Cells.DENSITY)
    p.at = Rect2(Vector2(-left - size.x if mirrored else left, Cells.CELLS[c + 5]), size)
    p.mirrored = mirrored
    if frame.size() > 2:
        p.over = frame[2]
    return p
