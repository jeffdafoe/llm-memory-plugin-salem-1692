extends Sprite2D
## A well's bucket: one per well, shared by everyone drinking there. The first
## drinker hauls it up out of the shaft; it hangs at the mouth under the rope
## while anyone drinks, and goes back down the shaft after the last one.
## world.gd keeps the count of drinkers and calls raise() and lower(); the bucket
## also checks that count itself while it is up, so a drinker the client lost
## track of (removed, re-rendered) never leaves it up for good.
##
## Places are in the well sprite's own pixels, measured against the painted
## wells (tools/tree-art/wells.py: 96x160 frames shown at render_scale 1; the
## bucket and the roofed well share the stone well, its shaft where the pack
## well's was, so these are the pack places doubled and land on the same
## world spots).

## The painted pail (wells.py), packed with the client: the sheet is the pail.
## preload: Godot sees the dependency, and a missing pail fails when this
## script loads instead of leaving an invisible bucket.
const PAIL: Texture2D = preload("res://assets/trees/well-pail.png")
const REGION := Rect2(0, 0, 32, 32)
## Hanging on the rope in the mouth of the shaft, where a dipper reaches it.
const MOUTH := Vector2(32, 87)
## Where drinkers stand: beside the well, one to each side, near enough to reach
## a dipper into the bucket. Feet in the art's pixels. Anyone else waits.
const PLACES := [
    {"at": Vector2(95, 129), "facing": "west"},
    {"at": Vector2(1, 129), "facing": "east"},
]
## Where the hauler stands to turn the crank on the end of the roller, before
## stepping in to drink at the first place.
const CRANK := {"at": Vector2(110, 123), "facing": "west"}
## The frame of the painted wells' sheets with the crank off the roller: shown
## while a villager turns it, since their sprite draws it.
const CRANKED_FRAME := 2
## How far down the shaft the bucket comes up from, and goes back down to.
const DEPTH := 12.0
## Seconds the hauler takes to bring the bucket up to the mouth: two turns of
## the crank.
const HAUL := 1.44
const LOWER := 0.5
## Seconds between a raised bucket's checks for drinkers.
const CHECK := 0.5

enum State {DOWN, RISING, UP, SINKING}

var state := State.DOWN
var tween: Tween = null
## Returns how many are drinking at this well.
var drinkers := Callable()
## Called when the bucket has come up.
var risen := Callable()
## Who is bringing it up, until it is up: the drinker's node, never called.
var hauler: Node = null
## The well's art: where the bucket's places are measured from.
var _art: Node2D = null
var _check: Timer = null
## The art's own texture while the well is shown with its crank off.
var _still: AtlasTexture = null
var _cranked: AtlasTexture = null


## Whether node is a well: it carries a pail to draw water with (the engine's
## water carry row).
static func is_well(node: Node2D) -> bool:
    var rows = node.get_meta("refreshes", [])
    if not (rows is Array):
        return false
    for row in rows:
        if row is Dictionary and str(row.get("gather_item", "")) == "water":
            return true
    return false


## The bucket of well, made the first time it is asked for. null when the well
## has no art to stand the bucket on, or is not on the map (its tweens and its
## checks run on the tree).
static func of(well: Node2D, counter: Callable) -> Node:
    if not well.is_inside_tree():
        return null
    var have := well.get_node_or_null("WellBucket")
    if have != null:
        return have
    var art := _art_of(well)
    if art == null:
        return null
    var bucket = load("res://scripts/well_bucket.gd").new()
    bucket.name = "WellBucket"
    bucket._art = art
    bucket.drinkers = counter
    bucket.centered = false
    # Packed with the client (res://), so it is on hand at once: no download.
    bucket.texture = PAIL
    bucket.region_enabled = true
    bucket.region_rect = REGION
    bucket.scale = art.scale
    bucket.visible = false
    well.add_child(bucket)
    return bucket


## Whether the bucket is up, or on its way up: nobody need haul it.
func is_up() -> bool:
    return state == State.RISING or state == State.UP


## Haul the bucket up, from the bottom of the shaft or from wherever it has sunk
## to. Returns true when this starts a haul — the drinker who called it hauls for
## HAUL seconds, once they have walked up to the well (after) — and false when
## the bucket is already up or coming up. cranked: they turn the crank.
func raise(after: float = 0.0, cranked: bool = false) -> bool:
    if is_up():
        return false
    if state == State.DOWN:
        position = _at(MOUTH + Vector2(0, DEPTH))
        modulate.a = 0.0
    state = State.RISING
    visible = true
    _start_checks()
    _new_tween()
    if after > 0.0:
        tween.tween_interval(after)
    if cranked:
        tween.tween_callback(_take_crank)
    tween.tween_property(self, "position", _at(MOUTH), HAUL)
    tween.parallel().tween_property(self, "modulate:a", 1.0, HAUL)
    tween.tween_callback(func() -> void:
        state = State.UP
        hauler = null
        _hang_crank()
        if risen.is_valid():
            risen.call())
    return true


## Send the bucket back down the shaft, unless it is already going or gone.
func lower() -> void:
    if state == State.DOWN or state == State.SINKING:
        return
    state = State.SINKING
    hauler = null
    _hang_crank()
    _new_tween()
    tween.tween_property(self, "position", _at(MOUTH + Vector2(0, DEPTH)), LOWER)
    tween.parallel().tween_property(self, "modulate:a", 0.0, LOWER)
    tween.tween_callback(func() -> void:
        state = State.DOWN
        visible = false
        if _check != null:
            _check.stop())


## Lower the bucket once nobody is drinking at the well.
func check_drinkers() -> void:
    if is_up() and drinkers.is_valid() and int(drinkers.call()) == 0:
        lower()


## The place someone at feet (in the coordinates the well is placed in) would
## take, of those not taken: its index in PLACES, or -1 with all taken.
static func free_place(well: Node2D, feet: Vector2, taken: Array) -> int:
    var best := -1
    var least := INF
    for i in PLACES.size():
        if taken.has(i):
            continue
        var cost := feet.distance_to(place(well, i)["at"])
        if cost < least:
            least = cost
            best = i
    return best


## Place i in the coordinates the well is placed in, {at, facing}. A well with no
## art yet has its places about the point it is placed at.
static func place(well: Node2D, i: int) -> Dictionary:
    return _on_map(well, PLACES[i])


## Where the crank is turned from, likewise.
static func crank_place(well: Node2D) -> Dictionary:
    return _on_map(well, CRANK)


static func _on_map(well: Node2D, spot: Dictionary) -> Dictionary:
    var art := _art_of(well)
    var origin := well.position + (art.position if art != null else Vector2(-48, -136))
    return {"at": origin + spot["at"] * (art.scale if art != null else Vector2.ONE), "facing": spot["facing"]}


## The well's art: its first sprite, never the bucket drawn over it.
static func _art_of(well: Node2D) -> Node2D:
    for child in well.get_children():
        if (child is Sprite2D or child is AnimatedSprite2D) and child.name != "WellBucket":
            return child
    return null


## Show the well with its crank off, where its art has that frame and it stands
## whole.
func _take_crank() -> void:
    if _still != null or not (is_instance_valid(_art) and _art is Sprite2D and _art.texture is AtlasTexture):
        return
    var still: AtlasTexture = _art.texture
    var region := still.region
    if region.position.x != 0.0 or still.atlas == null or still.atlas.get_width() < region.size.x * (CRANKED_FRAME + 1):
        return
    _still = still
    _cranked = still.duplicate()
    _cranked.region.position.x = region.size.x * CRANKED_FRAME
    _art.texture = _cranked


## Back to its own frame, unless the well has been drawn anew since.
func _hang_crank() -> void:
    if _still != null and is_instance_valid(_art) and _art.texture == _cranked:
        _art.texture = _still
    _still = null


## A place on the well's art, in the well's coordinates.
func _at(p: Vector2) -> Vector2:
    return _art.position + p * _art.scale


func _new_tween() -> void:
    if tween != null and tween.is_valid():
        tween.kill()
    tween = create_tween()


func _start_checks() -> void:
    if _check == null:
        _check = Timer.new()
        _check.wait_time = CHECK
        _check.timeout.connect(check_drinkers)
        add_child(_check)
    _check.start()
