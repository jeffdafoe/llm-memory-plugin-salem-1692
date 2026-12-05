class_name Dance
## How a couple dances on the Tavern's floor (LLM-1217). Their steps come from the
## clock, so everyone in the Tavern sees the same moment of the same dance.

const BEAT := 0.5
## From a couple's middle, in art px: to each of their places, and to each of them
## as they dance.
const PLACE := 8.0
const HALF := 12.0
const WALK_SPEED := 1.6


## Where a dancer is `time` seconds into it, from the middle of their couple:
## {at: Vector2, facing, hop}. `west` is the dancer on the left. A phrase is 16
## beats: in to their partner and back, round each other, turn alone, then side
## to side.
static func step(time: float, west: bool) -> Dictionary:
    var b := fposmod(time / BEAT, 16.0)
    var side := -1.0 if west else 1.0
    var at := Vector2(side * HALF, 0)
    var facing := "east" if west else "west"
    if b < 4.0:
        at.x = side * (HALF - 4.0 * sin(PI * fposmod(b, 2.0) / 2.0))
    elif b < 8.0:
        var a := (b - 4.0) / 4.0 * TAU + (PI if west else 0.0)
        at = Vector2(cos(a), sin(a) * 0.4) * HALF
        var way := Vector2(-sin(a), cos(a) * 0.4)
        if absf(way.x) > absf(way.y):
            facing = "east" if way.x > 0 else "west"
        else:
            facing = "south" if way.y > 0 else "north"
    elif b < 12.0:
        facing = ["south", "east", "north", "west"][(int(b * 2.0) + (0 if west else 2)) % 4]
    else:
        at.x += 4.0 * sin(PI * (b - 12.0))
        facing = "south"
    return {"at": at, "facing": facing, "hop": absf(sin(PI * b)) * 2.0}
