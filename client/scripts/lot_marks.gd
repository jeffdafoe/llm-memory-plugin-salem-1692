extends RefCounted
## The letters on the posts of the house lots (LLM-1716). The engine puts a player's letter on a
## post as a tag, lot-mark:<letter>:<actor id> (engine/sim/story_useful_hands.go); this draws it,
## cut into the wood, for everybody.

const SHEET := preload("res://assets/house-lots/lot-letters.png")
const LETTERS := "ABCDEFGHIJKLMNOPQRSTUVWXYZ+"
const CELL := Vector2(7, 9)
## Where the first letter's cell lies, from the foot of the post; the next one is above it.
const AT := Vector2(-3, -19)
const STEP := 9.0
## More do not fit under the strip of cloth.
const MOST := 2
const PREFIX := "lot-mark:"
const GROUP := "lot_letter"


## The letters in an object's tags, in their order.
static func letters(tags: Variant) -> Array[String]:
    var out: Array[String] = []
    for tag in tags if tags is Array else []:
        if str(tag).begins_with(PREFIX):
            var letter := str(tag).trim_prefix(PREFIX).left(1)
            if letter != "" and LETTERS.contains(letter):
                out.append(letter)
    return out


## Draw what the post's tags say, in place of what was there.
static func draw(post: Node2D) -> void:
    for child in post.get_children():
        if child.has_meta(GROUP):
            post.remove_child(child)
            child.queue_free()
    var found := letters(post.get_meta("tags", []))
    for i in mini(found.size(), MOST):
        var cut := Sprite2D.new()
        cut.set_meta(GROUP, found[i])
        cut.texture = SHEET
        cut.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        cut.centered = false
        cut.region_enabled = true
        cut.region_rect = Rect2(Vector2(LETTERS.find(found[i]) * CELL.x, 0), CELL)
        cut.position = AT - Vector2(0, STEP * i)
        post.add_child(cut)


## What the tooltip calls the post of a lot that somebody has (LLM-1725): "Jefferey's lot". owner is
## the actor id on the post, and name what the client found for it, which is the id again for
## somebody it does not know.
static func lot_of(owner: String, name: String) -> String:
    if name == "" or name == owner:
        return "Somebody's lot"
    return name + "'s lot"


## What the tooltip says of them, or "".
static func words(tags: Variant) -> String:
    var found := letters(tags).filter(func(letter: String) -> bool: return letter != "+")
    if found.is_empty():
        return ""
    return "Cut into the wood: " + ", ".join(found)
