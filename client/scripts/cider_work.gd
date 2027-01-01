extends Node
## The cider mill at work (LLM-1561). The barn is open, so whoever is inside is seen
## at it; this node, a child of the mill's container (world.gd sync_cider_work), puts
## them to the work in the yard while the keeper has a batch on: the engine's
## `making`, on the sprite_data of the keeper and of those hired there. A customer has
## none.
##   - One alone takes turns: some rounds at the grinder, then a pressing.
##   - The second, a hired hand, walks the grinder's pole while the keeper presses.
##   - The third carries apples from the heap to the trough.
## Nothing making, nobody in: the stone and the press stand still where they were.
##
## The engine has everybody inside on the bay's tile. Here each has a place of their own
## (LLM-1718): with nothing to press, the mill's own people sweep the yard and look to the
## kegs by turns; the wright at his equipment job goes round the press and the grinder with
## his tools; who only calls here waits at the bay and before it.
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

## The wright's round while he services the yard's things: the thing, his feet from its
## anchor, the way he faces, and the pose, each with a tool of its own (hammer, tongs, rag).
## He leaves out what somebody is working at.
const MENDING := [[PRESS, Vector2(56, 6), "west", "smith"], [PRESS, Vector2(62, 6), "west", "tongs"],
    [GRINDER, Vector2(-66, 12), "east", "wipe"], [GRINDER, Vector2(-66, 12), "east", "smith"]]
const MEND_SECONDS := 8.0
## With both of them at work he rubs down the kegs by the wall: from the mill's anchor.
const MENDING_KEGS := [MILL, Vector2(-82, 4), "west", "wipe"]
## What the mill's own people do when they press nothing: feet from the mill's anchor, the
## way they face, the pose, its pace, and seconds. Between two of them they stand a while.
const CHORES := [[Vector2(46, 126), "east", "sweep", 1.0, 8.0], [Vector2(-76, 2), "west", "reach", 0.5, 7.0],
    [Vector2(286, 132), "east", "sweep", 1.0, 8.0], [Vector2(-88, 124), "west", "sweep", 1.0, 7.0]]
const AT_THE_KEGS := 1          # of CHORES: a hand on a keg
const BY_THE_GRINDER := 2       # of CHORES: in the way of who walks the pole
const PAUSE := 5.0
## Who only calls here: one keeps the bay, the others stand before it. From the bay.
const CALLERS := [Vector2.ZERO, Vector2(24, 72), Vector2(-20, 86), Vector2(66, 92)]
const MORE_CALLERS := Vector2(-8, 22)       # each further four stand this far on

var world: Node
var mill: Node2D

## The grinder's angle (0 to 1 of a round) and the press's place in its pressing:
## kept while they stand, so the work goes on from there.
var grind_at := 0.0
var press_at := 0.0
## npc id -> {"job", "step", "left", "to": [points], "basket", "load", "node" (instance id),
## "home" (where the engine has them), "at" (where this node put them), "jump" (they are in
## their place at once, without a walk), "mending", "chore", "place"}
var _hands := {}
## How many are at the pressing now.
var _pressers := 0
var _settled := false


func _process(delta: float) -> void:
    if world == null or not is_instance_valid(mill):
        return
    var here := workers()
    _pressers = here.size()
    var jobs := {}
    if not here.is_empty():
        var shared := assign(here, _job_of(here[0]))
        for i in here.size():
            jobs[here[i]] = shared[i]
    for id in _others(here):
        jobs[id] = "mend" if world.services(world.placed_npcs[id], str(mill.get_meta("object_id", ""))) \
            else "chores" if _of_the_mill(id) else "call"
    for id in _hands.keys():
        if not jobs.has(id):
            _release(id)
    for id in jobs:
        _work(id, jobs[id], delta)
    _settled = true


## Everybody else inside whom nothing else moves or poses. A player is never moved: the
## camera follows them.
func _others(here: Array) -> Array:
    var out := []
    for npc_id in world.placed_npcs:
        var npc = world.placed_npcs[npc_id]
        if is_instance_valid(npc) and not here.has(npc_id) and _inside(npc) and not _is_player(npc) and _free(npc):
            out.append(npc_id)
    out.sort()
    return out


func _inside(npc: Node2D) -> bool:
    return str(npc.get_meta("inside_structure_id", "")) == str(mill.get_meta("object_id", ""))


func _is_player(npc: Node2D) -> bool:
    return str(npc.get_meta("actor_kind", "")) == "pc"


## Who belongs to the mill: who has their post here, and who lives with the owner.
func _of_the_mill(id) -> bool:
    var npc: Node2D = world.placed_npcs[id]
    if str(npc.get_meta("work_structure_id", "")) == str(mill.get_meta("object_id", "")):
        return true
    var owner = world.placed_npcs.get(str(mill.get_meta("owner", "")), null)
    var home := str(npc.get_meta("home_structure_id", ""))
    return home != "" and is_instance_valid(owner) and str(owner.get_meta("home_structure_id", "")) == home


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
        return [alone if alone == "press" else "grind"]
    var jobs := ["press", "grind"]
    while jobs.size() < here.size():
        jobs.append("carry" if jobs.size() == 2 else "watch")
    return jobs


## Nothing else moves or poses them: no walk, no work, no rest, no meal, no sleep. The
## wright's equipment job is ours to show.
func _free(npc: Node2D) -> bool:
    return not npc.has_meta("walking") and str(npc.get_meta("dormant", "")) == "" \
        and world._work_animation(npc) in ["", world.SERVICE_ANIMATION] and world._npc_sprite(npc) is PaperDoll


func _job_of(id) -> String:
    return str(_hands[id]["job"]) if _hands.has(id) else ""


func _work(id, job: String, delta: float) -> void:
    var npc: Node2D = world.placed_npcs[id]
    if not _hands.has(id) or _hands[id]["node"] != npc.get_instance_id():
        # Who was here when the mill came into the picture, or has been drawn anew, is in
        # their place at once.
        var jump: bool = not _settled or _hands.has(id)
        if _hands.has(id):
            _drop_basket(_hands[id])
        _hands[id] = {"job": "", "step": "", "left": 0.0, "home": npc.position, "at": npc.position, "to": [], "load": 0,
            "node": npc.get_instance_id(), "jump": jump}
    var h: Dictionary = _hands[id]
    if not npc.position.is_equal_approx(h["at"]):
        # A fresh read of the village put them back on their tile.
        h.merge({"home": npc.position, "at": npc.position, "step": "go", "to": [], "jump": true}, true)
    if h["job"] != job:
        _drop_basket(h)
        for of_the_old in ["mending", "chore", "place"]:
            h.erase(of_the_old)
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
        "mend":
            _mend(npc, h, delta)
        "chores":
            _chores(id, npc, h, delta)
        "call":
            _call(id, npc, h, delta)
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
    if not is_instance_valid(npc) or npc.get_instance_id() != h["node"]:
        return
    _pace(npc, 1.0)
    # Somebody who has set off, or whom the engine has put elsewhere, is not ours to move.
    if not npc.has_meta("walking") and npc.position.is_equal_approx(h["at"]):
        npc.position = h["home"]
        if _free(npc):
            world.pose_let_go(npc)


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
    if h["left"] <= 0.0 and _pressers == 1:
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
        _rest(npc, h, "grind" if _pressers == 1 else "press", delta)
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
            if grind_at > 0.72 and grind_at < 0.86 or _pressers < 3:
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


# ---- the wright, the mill's own people when they press nothing, and who calls here

func _mend(npc: Node2D, h: Dictionary, delta: float) -> void:
    if not h.has("mending") or (MENDING.any(_can_mend) if h["mending"] == MENDING_KEGS else not _can_mend(h["mending"])):
        _mend_next(h, 0)
    var spec: Array = h["mending"]
    var it := mill if spec[0] == MILL else thing(spec[0])
    if h["step"] == "go":
        if _go(npc, h, it.position + spec[1], delta):
            h["step"] = "work"
            h["left"] = MEND_SECONDS
        return
    _pose(npc, spec[2], spec[3])
    h["left"] -= delta
    if h["left"] <= 0.0:
        _mend_next(h, MENDING.find(spec) + 1)


## His next work, from that one of MENDING on.
func _mend_next(h: Dictionary, from: int) -> void:
    h["mending"] = MENDING_KEGS
    for i in MENDING.size():
        var spec: Array = MENDING[(from + i) % MENDING.size()]
        if _can_mend(spec):
            h["mending"] = spec
            break
    h["step"] = "go"
    h["to"] = []


## Whether it stands in the yard and nobody works at it.
func _can_mend(spec: Array) -> bool:
    return thing(spec[0]) != null and not _in_use(spec[0])


## Whether somebody is pressing or grinding at it.
func _in_use(asset_id: String) -> bool:
    var job := "press" if asset_id == PRESS else "grind" if asset_id == GRINDER else ""
    return job != "" and _hands.values().any(func(h): return h["job"] == job)


func _chores(id, npc: Node2D, h: Dictionary, delta: float) -> void:
    if not h.has("chore") or not _chore_free(id, h["chore"]):
        _next_chore(id, h, int(h.get("chore", -1)) + 1)
    if not h.has("chore"):
        _call(id, npc, h, delta)        # all of them are taken: they wait where callers do
        return
    var chore: Array = CHORES[h["chore"]]
    match h["step"]:
        "go":
            if _go(npc, h, mill.position + chore[0], delta):
                h["step"] = "work"
                h["left"] = chore[4]
        "work":
            _pose(npc, chore[1], chore[2], chore[3])
            h["left"] -= delta
            if h["left"] <= 0.0:
                h["step"] = "pause"
                h["left"] = PAUSE
        _:
            _pose(npc, "south", "idle")
            h["left"] -= delta
            if h["left"] <= 0.0:
                _next_chore(id, h, int(h["chore"]) + 1)


## Their next chore, from that one on, that nobody is in the way of; none if all are taken.
func _next_chore(id, h: Dictionary, from: int) -> void:
    h.erase("chore")
    for i in CHORES.size():
        if _chore_free(id, (from + i) % CHORES.size()):
            h["chore"] = (from + i) % CHORES.size()
            h["step"] = "go"
            h["to"] = []
            h.erase("place")
            return


func _chore_free(id, chore: int) -> bool:
    if chore == BY_THE_GRINDER and _in_use(GRINDER):
        return false
    for other in _hands:
        var h: Dictionary = _hands[other]
        if other != id and (h["job"] == "chores" and h.get("chore", -1) == chore
                or h["job"] == "mend" and chore == AT_THE_KEGS and h.get("mending", []) == MENDING_KEGS):
            return false
    return true


## A place to wait. Each caller keeps theirs for as long as they stay. A player stands at the bay.
func _call(id, npc: Node2D, h: Dictionary, delta: float) -> void:
    var players: bool = world.placed_npcs.values().any(func(n): return is_instance_valid(n) and _is_player(n) and _inside(n))
    if not h.has("place") or (h["place"] == 0 and players):
        var taken := [0] if players else []
        for other in _hands:
            if other != id and _hands[other].has("place"):
                taken.append(_hands[other]["place"])
        h["place"] = 0
        while taken.has(h["place"]):
            h["place"] += 1
        h["step"] = "go"
        h["to"] = []
    var place: int = h["place"]
    if h["step"] != "go" or _go(npc, h, h["home"] + CALLERS[place % CALLERS.size()] + MORE_CALLERS * (place / CALLERS.size()), delta):
        h["step"] = "stand"
        _pose(npc, "south" if place == 0 else "north", "idle")


# ---- walking, and the things of the yard

## A step along the way to `to`; true once there. Round the things, not over them.
func _go(npc: Node2D, h: Dictionary, to: Vector2, delta: float) -> bool:
    if h["jump"]:
        h["jump"] = false
        h["to"] = []
        _place(npc, h, to)
        return true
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


func _pose(npc: Node2D, way: String, kind: String, pace := 1.0) -> void:
    npc.set_meta("facing", way)
    world.play_npc_animation(npc, way, kind)
    _pace(npc, pace)


## How fast their pose plays.
func _pace(npc: Node2D, pace: float) -> void:
    var doll: AnimatedSprite2D = world._npc_sprite(npc)
    if doll != null:
        doll.speed_scale = pace
