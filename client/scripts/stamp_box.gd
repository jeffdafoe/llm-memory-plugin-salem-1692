extends StyleBox

## A button printed on the parchment with a carved stamp (LLM-1663): a border of leaf
## cuts round a field of ink, through which the paper shows. A button that is wider or
## higher gets more leaves, not longer ones.
##
## The picture is our own, painted by tools/landscape-art/stamp_button.py: white, with the
## ink as its alpha, so that every state of a button is one print in another ink.

const ART := preload("res://assets/ui/stamp-button.png")
## Where its parts begin, in art px: a corner, a run of leaves, the fan in the middle, a
## run of leaves, a corner. Every cut is in the black between two leaves, or beside them.
const CUTS_X := [0, 39, 177, 243, 381, 420]
const CUTS_Y := [0, 39, 65, 119, 145, 184]
## Art px for a design px.
const FINE := 4.0

var ink := Color.BLACK
## 1.5 on a touch screen, as the words.
var size := 1.0


func _draw(canvas: RID, rect: Rect2) -> void:
    var px := size / FINE
    var across := parts(rect.size.x / px, CUTS_X)
    var down := parts(rect.size.y / px, CUTS_Y)
    for y in down.size():
        for x in across.size():
            # Inside the border is the field, all of it one piece.
            if x > 0 and x < across.size() - 1 and y > 0 and y < down.size() - 1:
                continue
            _print(canvas, rect.position, px, across[x], down[y])
    _print(canvas, rect.position, px, _middle(across, CUTS_X), _middle(down, CUTS_Y))


func _print(canvas: RID, corner: Vector2, px: float, x: Array, y: Array) -> void:
    ART.draw_rect_region(canvas, Rect2(corner + Vector2(x[0], y[0]) * px, Vector2(x[1] - x[0], y[1] - y[0]) * px),
        Rect2(x[2], y[2], x[3] - x[2], y[3] - y[2]), ink)


## One side of a button that is so long, in art px, from its parts: each [from, to, from in
## the art, to in the art]. The runs of leaves are repeated until they fill it.
static func parts(length: float, cuts: Array) -> Array:
    # Lower than its two corners no button is, but a box can be drawn while it is laid out.
    var corner := minf(cuts[1], length / 2.0)
    var fan: float = cuts[3] - cuts[2]
    var run := (length - 2.0 * corner - fan) / 2.0
    var out := [[0.0, corner, cuts[0], cuts[1]]]
    if run <= 0.0:
        # No room for a leaf: the whole side, pressed together.
        out.append([corner, length - corner, cuts[1], cuts[4]])
    else:
        _add_run(out, corner, run, cuts[1], cuts[2])
        out.append([corner + run, corner + run + fan, cuts[2], cuts[3]])
        _add_run(out, corner + run + fan, run, cuts[3], cuts[4])
    out.append([length - corner, length, cuts[4], cuts[5]])
    return out


static func _add_run(out: Array, at: float, run: float, from: int, to: int) -> void:
    var times := maxi(1, roundi(run / (to - from)))
    for i in times:
        out.append([at + run * i / times, at + run * (i + 1) / times, from, to])


static func _middle(side: Array, cuts: Array) -> Array:
    return [side[0][1], side[-1][0], cuts[1], cuts[4]]
