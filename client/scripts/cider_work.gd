extends Node
## The cider mill at work (LLM-1561). The barn is open, so whoever is inside is seen
## at it; this node, a child of the mill's container (world.gd sync_cider_work), puts
## them to the work in the yard while the keeper has a batch on: the engine's
## `making`, on the sprite_data of the keeper and of those hired there. A customer has
## none and stands at the bay.
##   - One alone takes turns: some rounds at the grinder, then a pressing.
##   - The second, a hired hand, walks the grinder's pole while the keeper presses.
##   - The third carries apples from the heap to the trough.
## Nothing making, nobody in: the stone and the press stand still where they were.
##
## The grinder, the press and the heap are placements of their own; their sheets are
## painted by tools/structure-art/cider_mill.py, and BAR is written by its --write-table.
##
## The villager's container itself is moved, not only the sprite: they walk before and
## behind the grinder, and the y-sort goes by the container. Speech, a click and the
## name go with them. Their tile for the engine stays the bay. It is put back when they
## stop, and anything else that moves or poses them (a walk, a rest, a meal) wins.
## Looks only: the engine reads none of it.

const MILL := "2e739404-6b32-573a-b431-b9bc4314ca06"
const PRESS := "5a5b85b4-1303-5925-a48a-4cff52b5f264"
const GRINDER := "616534d9-2b36-59e3-ba01-8665d098de0c"
const HEAP := "4a10a8f7-bc02-5dba-ae9f-2c4a814f5fa5"
## How far from the mill its yard's things are looked for, world px.
const YARD := 400.0

## The sheets: frames, frames a row, and seconds for all of them.
const GRIND_FRAMES := 96
const GRIND_ROW := 12
const GRIND_SECONDS := 8.0
const PRESS_FRAMES := 96
const PRESS_ROW := 12
const PRESS_SECONDS := 16.0
## The pole's end from the grinder's anchor: across, toward us, and up.
const POLE := Vector3(71.0, 29.8, 28.6)
## Where the bar's end is on each frame of the press, px from its anchor.
const BAR := [Vector2(46, -48), Vector2(46, -48), Vector2(46, -47), Vector2(46, -46), Vector2(45, -45), Vector2(44, -43), Vector2(43, -42), Vector2(41, -40), Vector2(39, -39), Vector2(38, -38), Vector2(37, -37), Vector2(36, -36), Vector2(36, -37), Vector2(39, -38), Vector2(41, -40), Vector2(43, -42), Vector2(45, -44), Vector2(46, -46), Vector2(46, -47), Vector2(46, -47), Vector2(46, -47), Vector2(46, -46), Vector2(46, -45), Vector2(45, -43), Vector2(44, -42), Vector2(43, -40), Vector2(41, -39), Vector2(39, -37), Vector2(38, -36), Vector2(37, -35), Vector2(36, -35), Vector2(36, -35), Vector2(39, -37), Vector2(41, -38), Vector2(43, -40), Vector2(45, -42), Vector2(46, -44), Vector2(46, -45), Vector2(46, -45), Vector2(46, -45), Vector2(46, -44), Vector2(46, -43), Vector2(45, -42), Vector2(44, -40), Vector2(43, -39), Vector2(41, -37), Vector2(39, -36), Vector2(38, -34), Vector2(37, -34), Vector2(36, -33), Vector2(36, -33), Vector2(39, -35), Vector2(41, -37), Vector2(43, -39), Vector2(45, -41), Vector2(46, -43), Vector2(46, -44), Vector2(46, -44), Vector2(46, -43), Vector2(46, -43), Vector2(46, -41), Vector2(45, -40), Vector2(44, -38), Vector2(43, -37), Vector2(41, -35), Vector2(39, -34), Vector2(38, -33), Vector2(37, -32), Vector2(36, -31), Vector2(36, -32), Vector2(39, -33), Vector2(41, -35), Vector2(43, -37), Vector2(45, -39), Vector2(46, -41), Vector2(46, -42), Vector2(46, -42), Vector2(46, -42), Vector2(46, -41), Vector2(46, -40), Vector2(45, -38), Vector2(44, -37), Vector2(43, -35), Vector2(41, -34), Vector2(39, -32), Vector2(38, -31), Vector2(37, -30), Vector2(36, -30), Vector2(36, -30), Vector2(39, -32), Vector2(41, -33), Vector2(43, -35), Vector2(45, -37), Vector2(46, -39), Vector2(46, -40), Vector2(46, -40)]

## Where the hands of the poses are, px from the feet (SalemRig.POINTS).
const PUSH_SIDE := Vector2(19, -27)
const PUSH_UP := 24.0
const PULL := Vector2(-9, -28)
const WALK := 64.0              # px a second
const GRIND_ROUNDS := 3         # what one alone does before he presses
const REST := 2.5
## The carrier: how long an armful takes, and how many fill the basket.
const RAKE := 1.3
const RAKES := 8
const TIP := 1.8
const WAIT := Vector2(-52, 6)
const BASKET_SHEET := "res://assets/structures/cider-basket.png"
const BASKET_FRAME := Vector2(30, 30)
const BASKET_FOOT := Vector2(12, 23)

var world: Node
var mill: Node2D

## The grinder's angle (0 to 1 of a round) and the press's place in its pressing:
## kept while they stand, so the work goes on from there.
var grind_at := 0.0
var press_at := 0.0
## npc id -> {"job", "step", "left", "home", "to": [points], "basket", "load"}
var _hands := {}


func _process(delta: float) -> void:
    if world == null or not is_instance_valid(mill):
        return
    var here := workers()
    for id in _hands.keys():
        if not here.has(id):
            _release(id)
    if here.is_empty():
        return
    var jobs := assign(here, _job_of(here[0]))
    for i in here.size():
        _work(here[i], jobs[i], delta)


func _exit_tree() -> void:
    for id in _hands.keys():
        _release(id)


## Who works now, the keeper first: nobody unless somebody inside has a batch on.
func workers() -> Array:
    var id := str(mill.get_meta("object_id", ""))
    var keepers := []
    var hands := []
    for npc_id in world.placed_npcs:
        var npc = world.placed_npcs[npc_id]
        if not is_instance_valid(npc) or str(npc.get_meta("inside_structure_id", "")) != id or not _free(npc):
            continue
        var data: Dictionary = npc.get_meta("sprite_data", {})
        if str(data.get("making", "")) != "cider_keg":
            continue
        # The keeper wears the mill's working clothes; a hired hand comes in their own.
        if str(data.get("work_clothes", "")) == "cider-mill":
            keepers.append(npc_id)
        else:
            hands.append(npc_id)
    keepers.sort()
    hands.sort()
    return keepers + hands


## The jobs for that many people. One alone goes on with what he is at.
static func assign(here: Array, alone: String) -> Array:
    if here.size() == 1:
        return [alone if alone != "" else "grind"]
    var jobs := ["press", "grind"]
    while jobs.size() < here.size():
        jobs.append("carry" if jobs.size() == 2 else "watch")
    return jobs


## Nothing else moves or poses them: no walk, no work, no rest, no meal, no sleep.
func _free(npc: Node2D) -> bool:
    return not npc.has_meta("walking") and str(npc.get_meta("dormant", "")) == "" \
        and world._work_animation(npc) == "" and world._npc_sprite(npc) is PaperDoll


func _job_of(id) -> String:
    return str(_hands[id]["job"]) if _hands.has(id) else ""


func _work(id, job: String, delta: float) -> void:
    var npc: Node2D = world.placed_npcs[id]
    if not _hands.has(id):
        _hands[id] = {"job": "", "step": "", "left": 0.0, "home": npc.position, "to": [], "load": 0}
    var h: Dictionary = _hands[id]
    if h["job"] != job:
        _drop_basket(h)
        h["job"] = job
        h["step"] = "go"
        h["to"] = []
    match job:
        "grind":
            _grind(npc, h, delta)
        "press":
            _press(npc, h, delta)
        "carry":
            _carry(npc, h, delta)
        _:
            if h["step"] == "go" and _go(npc, h, h["home"], delta):
                h["step"] = "watch"
                world.play_npc_animation(npc, "south", "idle")


## Put back where the engine has them.
func _release(id) -> void:
    var h: Dictionary = _hands[id]
    _hands.erase(id)
    _drop_basket(h)
    var npc = world.placed_npcs.get(id, null) if is_instance_valid(world) else null
    if not is_instance_valid(npc):
        return
    # Somebody who has set off, or whom the engine has put elsewhere, is not ours to move.
    if h.has("at") and not npc.has_meta("walking") and npc.position.is_equal_approx(h["at"]):
        npc.position = h["home"]
        if _free(npc):
            world.play_npc_animation(npc, "south", "idle")


func _place(npc: Node2D, h: Dictionary, at: Vector2) -> void:
    npc.position = at.round()
    h["at"] = npc.position


# ---- the grinder

## The pole's end from the grinder's anchor, at u of a round.
static func pole_end(u: float) -> Vector2:
    return Vector2(cos(u * TAU) * POLE.x, sin(u * TAU) * POLE.y - POLE.z)


## Which way one walks there: round by the front from the right side to the left.
static func heading(u: float) -> Vector2:
    return Vector2(-sin(u * TAU) * POLE.x, cos(u * TAU) * POLE.y).normalized()


static func facing(way: Vector2) -> String:
    if absf(way.x) > absf(way.y) * 1.15:
        return "east" if way.x > 0.0 else "west"
    return "south" if way.y > 0.0 else "north"


## Where the feet are at u: behind the pole, the hands on it.
static func grind_feet(u: float) -> Vector2:
    var way := heading(u)
    return pole_end(u) - Vector2(way.x * PUSH_SIDE.x, -lerpf(PUSH_UP, -PUSH_SIDE.y, absf(way.x)))


func _grind(npc: Node2D, h: Dictionary, delta: float) -> void:
    var stone := thing(GRINDER)
    if stone == null:
        return
    if h["step"] == "go":
        if _go(npc, h, stone.position + grind_feet(grind_at), delta):
            h["step"] = "work"
            h["left"] = GRIND_ROUNDS * GRIND_SECONDS
        return
    if h["step"] == "rest":
        _rest(npc, h, "press", delta)
        return
    grind_at = fposmod(grind_at + delta / GRIND_SECONDS, 1.0)
    _show(stone, "cider-grinder", int(grind_at * GRIND_FRAMES) % GRIND_FRAMES, GRIND_ROW)
    _place(npc, h, stone.position + grind_feet(grind_at))
    _pose(npc, facing(heading(grind_at)), "push")
    h["left"] -= delta
    if h["left"] <= 0.0 and _hands.size() == 1:
        _start_rest(npc, h)


# ---- the press

func _press(npc: Node2D, h: Dictionary, delta: float) -> void:
    var press := thing(PRESS)
    if press == null or BAR.is_empty():
        return
    if h["step"] == "go":
        if _go(npc, h, press.position + press_feet(press_at), delta):
            h["step"] = "work"
        return
    if h["step"] == "rest":
        _rest(npc, h, "grind" if _hands.size() == 1 else "press", delta)
        return
    press_at += delta / PRESS_SECONDS
    if press_at >= 1.0:
        # The stack is dry: a new one is laid while he rests.
        press_at = 0.0
        _show(press, "cider-press", 0, PRESS_ROW)
        _start_rest(npc, h)
        return
    _show(press, "cider-press", int(press_at * PRESS_FRAMES), PRESS_ROW)
    _place(npc, h, press.position + press_feet(press_at))
    _pose(npc, "west", "pull")


## Where the feet are at t of a pressing: beyond the bar's end, the hands on it.
static func press_feet(t: float) -> Vector2:
    if BAR.is_empty():
        return Vector2.ZERO
    return BAR[clampi(int(t * PRESS_FRAMES), 0, BAR.size() - 1)] - PULL


func _start_rest(npc: Node2D, h: Dictionary) -> void:
    h["step"] = "rest"
    h["left"] = REST
    _pose(npc, "south", "idle")


func _rest(npc: Node2D, h: Dictionary, then: String, delta: float) -> void:
    _pose(npc, "south", "idle")
    h["left"] -= delta
    if h["left"] <= 0.0:
        h["job"] = then
        h["step"] = "go"
        h["to"] = []


# ---- the apples

func _carry(npc: Node2D, h: Dictionary, delta: float) -> void:
    var heap := thing(HEAP)
    var stone := thing(GRINDER)
    if heap == null or stone == null:
        return
    var at_heap := heap.position + Vector2(46, 5)
    var at_stone := stone.position + Vector2(-68, 12)
    h["left"] -= delta
    match h["step"]:
        "go":
            _basket(npc, h, _carried(npc), 0)
            if _go(npc, h, at_heap, delta):
                h["step"] = "rake"
                h["load"] = 0
                h["left"] = RAKE
        "rake":
            # The bend's own four frames: out to the heap, and in over the basket.
            _pose(npc, "west", "bend")
            _basket(npc, h, Vector2(-17, 6), 0 if h["load"] < 3 else 1 if h["load"] < 6 else 2)
            if h["left"] <= 0.0:
                h["load"] += 1
                h["left"] = RAKE
                if h["load"] >= RAKES:
                    h["step"] = "take"
        "take":
            _basket(npc, h, _carried(npc), 2)
            if _go(npc, h, at_stone + WAIT, delta):
                h["step"] = "wait"
        "wait":
            # The one at the pole comes by on this side of the trough: wait out of his
            # way, and step in as he goes round the back.
            _pose(npc, "east", "idle")
            _basket(npc, h, Vector2(13, -13), 2)
            if grind_at > 0.72 and grind_at < 0.86 or _hands.size() < 3:
                h["step"] = "in"
        "in":
            _basket(npc, h, _carried(npc), 2)
            if _go(npc, h, at_stone, delta):
                h["step"] = "tip"
                h["left"] = TIP
        "tip":
            _pose(npc, "east", "reach")
            var b := _basket(npc, h, Vector2(20, -16), 2 if h["left"] > TIP * 0.6 else 0)
            b.rotation = 0.9 if h["left"] < TIP * 0.85 and h["left"] > TIP * 0.15 else 0.0
            if h["left"] <= 0.0:
                b.rotation = 0.0
                h["step"] = "go"


## Where a carried basket hangs, by the way they walk.
func _carried(npc: Node2D) -> Vector2:
    return {"east": Vector2(12, -11), "west": Vector2(-10, -11), "north": Vector2(9, -13)}.get(str(npc.get_meta("facing", "south")), Vector2(-9, -11))


## The basket, its foot px from their feet, holding none, some or all.
func _basket(npc: Node2D, h: Dictionary, at: Vector2, full: int) -> Sprite2D:
    var b = h.get("basket", null)
    if not is_instance_valid(b):
        b = Sprite2D.new()
        b.name = "CiderBasket"
        b.texture = load(BASKET_SHEET)
        b.region_enabled = true
        b.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        b.centered = false
        b.offset = -BASKET_FOOT
        npc.add_child(b)
        h["basket"] = b
    b.region_rect = Rect2(Vector2(full * BASKET_FRAME.x, 0), BASKET_FRAME)
    b.position = at
    return b


func _drop_basket(h: Dictionary) -> void:
    var b = h.get("basket", null)
    if is_instance_valid(b):
        b.queue_free()
    h.erase("basket")


# ---- walking, and the things of the yard

## A step along the way to `to`; true once there. Round the things, not over them.
func _go(npc: Node2D, h: Dictionary, to: Vector2, delta: float) -> bool:
    if (h["to"] as Array).is_empty():
        h["to"] = way_round(npc.position, to, _yard())
    var goal: Vector2 = h["to"][0]
    var left := goal - npc.position
    var step := WALK * delta
    if left.length() <= step:
        _place(npc, h, goal)
        (h["to"] as Array).pop_front()
        return (h["to"] as Array).is_empty()
    # Not rounded: at 60 frames a second a step is about a pixel.
    npc.position += left.normalized() * step
    h["at"] = npc.position
    _pose(npc, facing(left.normalized()), "walk")
    return false


## The points from a to b: straight, or below whatever solid thing lies between.
static func way_round(a: Vector2, b: Vector2, solid: Array) -> Array:
    var out := []
    var from := a
    for box: Rect2 in solid:
        if _crosses(from, b, box):
            var y: float = box.end.y + 14.0
            var left_first: bool = from.x < box.get_center().x
            out.append(Vector2(box.position.x - 14.0 if left_first else box.end.x + 14.0, y))
            if (b.x > box.get_center().x) == left_first:
                out.append(Vector2(box.end.x + 14.0 if left_first else box.position.x - 14.0, y))
            from = out[-1]
    return out + [b]


static func _crosses(a: Vector2, b: Vector2, box: Rect2) -> bool:
    if box.has_point(a) or box.has_point(b):
        return false        # they stand at it: the last step is theirs to take
    for i in 33:
        if box.has_point(a.lerp(b, i / 32.0)):
            return true
    return false


## The ground the press, the heap and the grinder take up, nearest the mill first.
func _yard() -> Array:
    var out := []
    for spec in [[PRESS, Vector2(-42, -14), Vector2(76, 24)], [HEAP, Vector2(-36, -14), Vector2(72, 26)], [GRINDER, Vector2(-48, -26), Vector2(96, 50)]]:
        var t := thing(spec[0])
        if t != null:
            out.append(Rect2(t.position + spec[1], spec[2]))
    return out


## The yard's placement of an asset, or null.
func thing(asset_id: String) -> Node2D:
    var known = _things.get(asset_id, null)
    if is_instance_valid(known) and known.is_inside_tree():
        return known
    var best: Node2D = null
    for o in world.placed_objects.values():
        if is_instance_valid(o) and str(o.get_meta("asset_id", "")) == asset_id and o.position.distance_to(mill.position) < YARD \
                and (best == null or o.position.distance_to(mill.position) < best.position.distance_to(mill.position)):
            best = o
    _things[asset_id] = best
    return best

var _things := {}


## Show a frame of the sheet on the placement's own picture.
func _show(container: Node2D, sheet: String, frame: int, across: int) -> void:
    for child in container.get_children():
        if child is Sprite2D and child.texture is AtlasTexture:
            var size: Vector2 = (child.texture as AtlasTexture).region.size
            var at := Rect2(Vector2(frame % across, frame / across) * size, size)
            if (child.texture as AtlasTexture).region != at:
                # Its own copy: the catalog shares one texture among all placements.
                var own := AtlasTexture.new()
                own.atlas = load("res://assets/structures/%s.png" % sheet)
                own.region = at
                child.texture = own
            return


func _pose(npc: Node2D, way: String, kind: String) -> void:
    npc.set_meta("facing", way)
    world.play_npc_animation(npc, way, kind)
