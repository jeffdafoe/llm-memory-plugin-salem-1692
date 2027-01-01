extends Node2D
## The sawmill at work (LLM-1528). A child of the mill's container (world.gd
## sync_saw_work), it draws what moves in it over the mill's empty picture: the water
## wheel, the log on its carriage and the saw, and over those the mill's own front (the
## roof, the posts, the channel's lining). The blade stands in the middle of the log and
## splits it along its length: it goes into the top of the log, and the near half hides the
## rest of it. A little dust flies at the cut and runs out below. To bring the carriage
## back he pulls a lever by the saw.
##
## While somebody inside has a batch on (the engine's `making`, on the villager's
## sprite_data) the wheel turns, the saw goes up and down, and the log rides past it: on
## the far side of the blade it is drawn sawn in two. At the end of a cut the carriage
## brings the sawn log back, and a fresh one lies on it for the next. The sawyer stands on the floor by the saw. Nothing making:
## the gate is shut, the wheel only drips, and saw and log stand where they were.
##
## The engine has everybody inside on the door tile. Here each has a place of his own
## (LLM-1710), and who works here works while the saw runs: the first beside the sawyer
## keeps a hand on the log and, when the sawdust on the floor has grown to a heap, sweeps
## it off; the next stacks the boards, or splits the wood when firewood is made. Customers
## and players stay at the steps. The wright at his equipment job is at the wheel (LLM-1718).
##
## The sheets and the numbers are painted by tools/structure-art/sawmill.py; its --check
## holds them together. An art pixel is a world pixel. Looks only: the engine reads none
## of it.

const MILL := "7d0e4b52-1528-5a11-9c01-5a3711d00001"
const FRONT_SHEET := preload("res://assets/structures/sawmill-front.png")
const WHEEL_SHEET := preload("res://assets/structures/sawmill-wheel.png")
const LOG_SHEET := preload("res://assets/structures/sawmill-log.png")
const SASH_SHEET := preload("res://assets/structures/sawmill-sash.png")
const LEVER_SHEET := preload("res://assets/structures/sawmill-lever.png")

const FRAME := Vector2(400, 300)
const ANCHOR := Vector2(176, 200)
const WHEEL_AT := Vector2(251, 146)
const WHEEL_CELL := Vector2(104, 134)
const WHEEL_STEPS := 16
const LOG_FRAME := Vector2(156, 92)
const SASH_AT := Vector2(172, 108)
const SASH_FRAME := Vector2(30, 92)
const LEVER_AT := Vector2(182, 178)
const LEVER_FRAME := Vector2(44, 44)
## The rails' fall, and the log's place at the start and at the end of a cut (its frame's
## corner on the mill's frame).
const SLOPE := 0.283
const CUT_FROM := Vector2(38, 127)
const CUT_LENGTH := 84.0
## Where the blade meets the log, and which way its plane runs back into the mill.
const BLADE := Vector2(186, 196)
const DEPTH := Vector2(18, -14.4)

const CUT_SECONDS := 34.0
const BACK_SECONDS := 5.0
const REST_SECONDS := 1.6
const STROKES := 1.7            # up and down, a second
const STROKE := 9.0             # px
const WHEEL_RUN := 11.0         # steps a second
const WHEEL_DRIP := 0.4
const WHEEL_EASE := 5.0         # steps a second, each second
## The cut on top of the log, on its frame: how far down its near lip is at x 40, and how
## it falls from there. Below it the near half of the log hides the blade.
const KERF_Y := 13.0
const KERF_SLOPE := 0.2625
## How far along the log's frame its top reaches to: when that comes to the blade, the saw bites.
const LOG_END := 138.0
## The blade's columns on the saw's frame.
const BLADE_X := 9.0
const BLADE_WIDE := 8.0
## The sawdust: grains, how long one flies, how fast it falls (px a second, each second).
const GRAINS := 42
const GRAIN_SECONDS := 0.55
const GRAIN_FALL := 95.0
const DUST := [Color8(226, 200, 140), Color8(204, 170, 106), Color8(242, 224, 176), Color8(176, 138, 78)]
## Where the sawyer's feet are on the mill's frame.
const SAWYER := Vector2(216, 222)
const LIT_TINT := Color(1.12, 1.0, 0.82)
## The other places, feet on the mill's frame. All lie lower than ANCHOR: who stands higher
## sorts behind the mill's picture and is not seen.
const WAITING := [[Vector2(232, 228), "west"], [Vector2(146, 207), "east"], [Vector2(196, 218), "south"]]
## Beside the first at the steps, who keeps the door tile: from that tile.
const AT_THE_STEPS := [Vector2.ZERO, Vector2(-28, 6), Vector2(-14, 24), Vector2(-44, 22)]
const MORE_AT_THE_STEPS := Vector2(-58, 10)     # each further four stand this far on
## The helper's way beside the log: he takes hold at the first place, goes with it at its
## own pace, and lets go at the last.
const GUIDE_FROM := Vector2(123, 201)
const GUIDE_LENGTH := 28.0
const SWEEPER := Vector2(147, 206)
const YARD := {"board": [Vector2(167, 265), "bend"], "firewood": [Vector2(150, 279), "chop"]}
## The wright at his equipment job (world.gd services): on the floor by the water wheel, with
## one tool after another.
const WRIGHT := Vector2(250, 240)
const TOOL_SECONDS := 8.0
## In the yard he works in bouts.
const BOUT_SECONDS := 5.0
const BREATH_SECONDS := 2.0
const WALK := 42.0              # px a second, from place to place
const SLOW := {"push": 0.3, "bend": 0.6}        # how fast a pose plays, where not as it is
## The sawdust on the floor at the foot of the saw: how long the saw bites for a full heap,
## how long the broom takes to clear one, its looks from nothing to full, where its foot is.
const HEAP_SECONDS := 11.0
const SWEEP_SECONDS := 5.0
const HEAP_STEPS := 8
const HEAP_SIZE := Vector2i(46, 24)
const HEAP_AT := Vector2(154, 191)

var world: Node
var mill: Node2D

## The place in the round of a cut, in seconds: the cut, a rest, the way back, a rest.
var at := CUT_SECONDS * 0.5
var stroke_at := 0.0
## The dust's own clock, and when on it the cut under way began and the last one ended.
var dust_at := 1.0
var dust_from := 0.0
var dust_to := 0.0
var wheel_at := 0.0
var wheel_pace := WHEEL_DRIP
## The sawdust on the floor, 0 to 1, and whether the helper is at it with the broom.
var heap := 0.0
var sweeping := false
## The broom is out: until the floor is clean, whoever the helper is.
var _broom := false
var _sawyer := ""
## Who has been given a place: id -> {node (instance id), home (where the engine has him),
## put (where this node put him), hold (how far he has gone with the log)}.
var _crew := {}
var _settled := false
var _heaps: Array[ImageTexture] = []
var _bout := 0.0
var _tool := 0.0
var _drawn := []


func _process(delta: float) -> void:
    if world == null or not is_instance_valid(mill):
        return
    if get_index() < mill.get_child_count() - 1:
        mill.move_child(self, -1)      # the mill's picture was made anew, at dusk or dawn
    var inside := _inside()
    _sawyer = sawyer(inside)
    var working := _sawyer != ""
    wheel_pace = move_toward(wheel_pace, WHEEL_RUN if working else WHEEL_DRIP, WHEEL_EASE * delta)
    wheel_at = fposmod(wheel_at + wheel_pace * delta, float(WHEEL_STEPS))
    if working:
        var cut := biting(at)
        at = fposmod(at + delta, round_seconds())
        if cutting(at):
            stroke_at = fposmod(stroke_at + delta * STROKES, 1.0)
        _dust(cut, delta)
        if biting(at):
            heap = minf(heap + delta / HEAP_SECONDS, 1.0)
    elif dust_to < dust_from:
        dust_to = dust_at              # he has left it in the middle of a cut
    else:
        dust_at += delta
    _bout = fposmod(_bout + delta, BOUT_SECONDS + BREATH_SECONDS)
    _tool = fposmod(_tool + delta / TOOL_SECONDS, float(world.SERVICE_ANIMATIONS.size()))
    _arrange(inside, delta)
    var now := [int(wheel_at), log_corner(at), saw_lift(stroke_at), lit(), wheel_pace > WHEEL_RUN * 0.25, cut_end(at), int(dust_at * 30.0) if dusty() or sweeping else -1, lever_step(), ceili(heap * HEAP_STEPS)]
    if now != _drawn:
        _drawn = now
        queue_redraw()


func _exit_tree() -> void:
    for id in _crew.keys():
        _let_go(id)


static func round_seconds() -> float:
    return CUT_SECONDS + BACK_SECONDS + 2.0 * REST_SECONDS


static func cutting(t: float) -> bool:
    return t < CUT_SECONDS


## Whether the saw is in the log: a round begins with the log short of the blade.
static func biting(t: float) -> bool:
    return cutting(t) and BLADE.x - log_corner(t).x <= LOG_END


## How much of the cut is done at t of the round, 0 to 1.
static func cut_done(t: float) -> float:
    if t < CUT_SECONDS:
        return t / CUT_SECONDS
    t -= CUT_SECONDS + REST_SECONDS
    if t < 0.0:
        return 1.0
    return clampf(1.0 - t / BACK_SECONDS, 0.0, 1.0)


## The log's frame's corner on the mill's frame, on whole pixels.
static func log_corner(t: float) -> Vector2:
    var along := CUT_LENGTH * cut_done(t)
    return (CUT_FROM + Vector2(along, along * SLOPE)).round()


## Where the log's cut ends on the mill's frame: at the blade, and on the way back where
## the blade left it.
static func cut_end(t: float) -> Vector2:
    if t <= CUT_SECONDS + REST_SECONDS:
        return BLADE
    return BLADE + log_corner(t) - log_corner(CUT_SECONDS)


## How far the saw is lifted, px.
static func saw_lift(stroke: float) -> float:
    return round(STROKE * (0.5 - 0.5 * cos(stroke * TAU)))


## Where on the mill's frame the blade goes into the log whose frame's corner is there: the
## near lip of the cut.
static func kerf(corner: Vector2) -> float:
    return round(corner.y + KERF_Y + (BLADE.x - corner.x - 40.0) * KERF_SLOPE)


func _dust(was_cutting: bool, delta: float) -> void:
    dust_at += delta
    if biting(at) and (not was_cutting or dust_to >= dust_from):
        dust_from = dust_at
        dust_to = dust_from - 1.0      # under way
    elif was_cutting and not biting(at):
        dust_to = dust_at - delta      # when the saw last moved


## Whether a grain is in the air.
func dusty() -> bool:
    return dust_to < dust_from or dust_at - dust_to < GRAIN_SECONDS


## The grains in the air now, on the mill's frame: [place, which colour, how wide]. Each flies for
## GRAIN_SECONDS and then again; it is seen when it left the blade on a down stroke of a
## cut. Two of three fly up at the cut, the third runs out below the log.
func grains() -> Array:
    var out := []
    var top := Vector2(BLADE.x - 2.0, kerf(log_corner(at)))
    var over := dust_at - dust_to if dust_to >= dust_from else 0.0      # since the saw stood still
    for i in GRAINS:
        var turn := dust_at / GRAIN_SECONDS + i * 0.618
        var age := fposmod(turn, 1.0) * GRAIN_SECONDS
        var born := dust_at - age
        if born < dust_from or (dust_to >= dust_from and born > dust_to):
            continue
        if fposmod(stroke_at - (age - over) * STROKES, 1.0) < 0.5:
            continue                   # the saw was going up when it left
        var r := hash(Vector2i(i, int(floor(turn))))
        var side := float(r % 100) / 100.0
        var lift := float((r / 100) % 100) / 100.0
        var from := top
        var speed := Vector2(lerpf(-44.0, 30.0, side), lerpf(-46.0, -10.0, lift))
        if i % 3 == 2:
            from = Vector2(BLADE.x - 5.0 + 9.0 * side, top.y + 21.0)
            speed = Vector2(lerpf(-9.0, 9.0, lift), 6.0)
        out.append([(from + speed * age + Vector2(0, 0.5 * GRAIN_FALL * age * age)).round(), (r / 10000) % DUST.size(), 2 if i % 4 == 0 else 1])
    return out


func lit() -> bool:
    return str(mill.get_meta("current_state", "")) == "lit"


## The one who saws: of those inside who have a batch on and whom nothing else moves or
## poses, the one whose own workplace this is. A hired hand has the batch on too. "" for none.
func sawyer(inside: Array) -> String:
    for id in inside:
        if str(world.placed_npcs[id].get_meta("actor_kind", "")) != "pc" and str((world.placed_npcs[id].get_meta("sprite_data", {}) as Dictionary).get("making", "")) != "":
            return id
    return ""


## Who is inside and free to be given a place: the mill's owner, then who else has his post
## here, then the rest.
func _inside() -> Array:
    var here := str(mill.get_meta("object_id", ""))
    var out := []
    for id in world.placed_npcs:
        var npc = world.placed_npcs[id]
        if is_instance_valid(npc) and str(npc.get_meta("inside_structure_id", "")) == here and _free(npc):
            out.append(str(id))
    var rank := func(id: String) -> String:
        var own := str(world.placed_npcs[id].get_meta("work_structure_id", "")) == here
        return ("0" if own and id == str(mill.get_meta("owner", "")) else "1" if own else "2") + id
    out.sort_custom(func(a, b): return rank.call(a) < rank.call(b))
    return out


func _free(npc: Node2D) -> bool:
    return not npc.has_meta("walking") and str(npc.get_meta("dormant", "")) == "" \
        and world._work_animation(npc) in ["", world.SERVICE_ANIMATION]


func _npc() -> Node2D:
    var npc = world.placed_npcs.get(_sawyer, null) if _sawyer != "" and is_instance_valid(world) else null
    return npc if is_instance_valid(npc) else null


## His place on the map while he saws: his container moves, so his name, his words and a
## tap go with him, and he sorts before the mill. His tile for the engine stays the door.
static func stand(mill_at: Vector2) -> Vector2:
    return mill_at + SAWYER - ANCHOR


## Gives everybody inside his place and his work.
func _arrange(inside: Array, delta: float) -> void:
    var here := str(mill.get_meta("object_id", ""))
    for id in _crew.keys():
        if not inside.has(id):
            _let_go(id)
    var making := ""
    if _sawyer != "":
        making = str((world.placed_npcs[_sawyer].get_meta("sprite_data", {}) as Dictionary).get("making", ""))
    var helpers := []
    var others := []
    for id in inside:
        var npc: Node2D = world.placed_npcs[id]
        var works := str(npc.get_meta("work_structure_id", "")) == here \
            or str((npc.get_meta("sprite_data", {}) as Dictionary).get("making", "")) != ""
        if str(npc.get_meta("actor_kind", "")) == "pc":
            others.push_front(id)      # a player is where the engine has him
        elif world.services(npc, here):
            _work(id, WRIGHT, "east", world.SERVICE_ANIMATIONS[int(_tool)], delta)
        elif not works:
            others.append(id)
        elif id != _sawyer:
            helpers.append(id)
    if _sawyer != "":
        if _put(_sawyer, SAWYER - ANCHOR + mill.position, delta):
            _pose()
    sweeping = false
    var waiting := 0
    for i in helpers.size():
        if i == 0 and (making != "" or heap > 0.0):
            _help(helpers[i], making != "", delta)
        elif i == 1 and YARD.has(making):
            var job: Array = YARD[making]
            _work(helpers[i], job[0], "east", job[1] if _bout < BOUT_SECONDS else "idle", delta)
        else:
            if waiting >= WAITING.size():
                others.append(helpers[i])      # no room on the floor
                continue
            var place: Array = WAITING[waiting]
            _work(helpers[i], place[0], place[1], "idle", delta)
            waiting += 1
    for i in others.size():
        var npc: Node2D = world.placed_npcs[others[i]]
        if i > 0 and str(npc.get_meta("actor_kind", "")) != "pc":
            var home: Vector2 = _known(others[i])["home"]
            _work(others[i], home + AT_THE_STEPS[i % AT_THE_STEPS.size()] + MORE_AT_THE_STEPS * (i / AT_THE_STEPS.size()) - mill.position + ANCHOR, "south", "idle", delta)
        elif _crew.has(others[i]):
            _let_go(others[i])
    _settled = true


## The helper: a hand on the log while it is sawn, and the broom when the heap is full or
## the saw has stopped.
func _help(id: String, working: bool, delta: float) -> void:
    var who: Dictionary = _known(id)
    if heap >= 1.0 or (heap > 0.0 and not (working and cutting(at))):
        _broom = true
    if _broom:
        who["hold"] = 0.0
        if _work(id, SWEEPER, "east", "sweep", delta):
            heap = maxf(heap - delta / SWEEP_SECONDS, 0.0)
            sweeping = heap > 0.0
            _broom = sweeping      # before the saw throws more
        return
    var along: float = who["hold"]
    if _work(id, GUIDE_FROM + Vector2(along, along * SLOPE).round(), "east", "push" if cutting(at) else "idle", delta) and cutting(at):
        who["hold"] = minf(along + CUT_LENGTH / CUT_SECONDS * delta, GUIDE_LENGTH)
    elif not cutting(at):
        who["hold"] = 0.0


## Sends him to a place on the mill's frame, and has him in that pose when he is there.
## Returns whether he is.
func _work(id: String, place: Vector2, facing: String, kind: String, delta: float) -> bool:
    if not _put(id, place - ANCHOR + mill.position, delta):
        return false
    var npc: Node2D = world.placed_npcs[id]
    npc.remove_meta("saw_pose")
    npc.set_meta("facing", facing)
    world.play_npc_animation(npc, facing, kind)
    _pace(npc, SLOW.get(kind, 1.0))
    return true


## How fast his pose plays.
func _pace(npc: Node2D, speed: float) -> void:
    var doll: AnimatedSprite2D = world._npc_sprite(npc)
    if doll != null:
        doll.speed_scale = speed


func _known(id: String) -> Dictionary:
    var npc: Node2D = world.placed_npcs[id]
    if not _crew.has(id) or _crew[id]["node"] != npc.get_instance_id():
        _crew[id] = {"node": npc.get_instance_id(), "home": npc.position, "put": npc.position, "hold": 0.0,
            "jump": not _settled or _crew.has(id)}
    elif npc.position != _crew[id]["put"]:
        _crew[id].merge({"home": npc.position, "put": npc.position, "jump": true}, true)       # the engine's word
    return _crew[id]


## One step on his way to a place. Who was there when the mill came into the picture, or has
## been drawn anew, or was put on his tile by a fresh read of the village, is there at once.
func _put(id: String, to: Vector2, delta: float) -> bool:
    var who := _known(id)
    var npc: Node2D = world.placed_npcs[id]
    var left := to - npc.position
    if who["jump"] or left.length() <= maxf(WALK * delta, 1.5):
        npc.position = to
        who["jump"] = false
        who["put"] = npc.position
        return true
    npc.position += left.normalized() * WALK * delta
    who["put"] = npc.position
    npc.remove_meta("saw_pose")
    var facing: String = world.facing_from_vec(left)
    npc.set_meta("facing", facing)
    world.play_npc_animation(npc, facing, "walk")
    _pace(npc, 1.0)
    return false


## He goes back to the engine's tile. Somebody who has set off, or whom the engine has put
## elsewhere, is not ours to move.
func _let_go(id: String) -> void:
    var who: Dictionary = _crew[id]
    _crew.erase(id)
    var npc = world.placed_npcs.get(id, null) if is_instance_valid(world) else null
    if not is_instance_valid(npc) or npc.get_instance_id() != who["node"]:
        return
    npc.remove_meta("saw_pose")
    _pace(npc, 1.0)
    if npc.has_meta("walking") or npc.position != who["put"]:
        return
    npc.position = who["home"]
    if _free(npc):
        npc.set_meta("facing", "south")
        world.play_npc_animation(npc, "south", "idle")


## The lever's picture: 0 where it stands, 1 to 3 where his hands have it in the pose that
## he is in.
func lever_step() -> int:
    var npc := _npc()
    if npc == null or str(npc.get_meta("saw_pose", "")) != "pull":
        return 0
    var doll: AnimatedSprite2D = world._npc_sprite(npc)
    if doll == null or doll.animation != &"west_pull":
        return 0
    return [1, 2, 3, 2][clampi(doll.frame, 0, 3)]


## He watches the cut; when it is through he hauls the carriage back.
func _pose() -> void:
    var npc := _npc()
    if npc == null:
        return
    var kind := "pull" if not cutting(at) and cut_done(at) < 1.0 and cut_done(at) > 0.0 else "idle"
    if str(npc.get_meta("saw_pose", "")) == kind and world._npc_sprite(npc) != null and world._npc_sprite(npc).animation == StringName("west_" + kind):
        return
    npc.set_meta("saw_pose", kind)
    npc.set_meta("facing", "west")
    world.play_npc_animation(npc, "west", kind)
    _pace(npc, 1.0)


## The heap of sawdust at a step of its growth, 1 to HEAP_STEPS: a low mound with a ragged
## foot along the floor's fall, lit from the upper left, as the painted one before the mill is.
static func heap_image(step: int) -> Image:
    var art := Image.create_empty(HEAP_SIZE.x, HEAP_SIZE.y, false, Image.FORMAT_RGBA8)
    var full := float(step) / HEAP_STEPS
    var wide := lerpf(0.45, 1.0, sqrt(full))
    for x in HEAP_SIZE.x:
        var off := (x + 0.5 - HEAP_SIZE.x / 2.0) / (HEAP_SIZE.x / 2.0) / wide
        var r := hash(Vector2i(x, step / 3))
        if absf(off) >= 1.0:
            continue
        var foot := 17.0 + (x - HEAP_SIZE.x / 2.0) * SLOPE + r % 2
        var high := full * 15.0 * pow(1.0 - absf(off), 0.9) + (r / 7) % 2
        for y in range(int(foot - high), int(foot) + 1):
            if y < 0 or y >= HEAP_SIZE.y:
                continue
            var grain := hash(Vector3i(x, y, 5)) % 10
            var shade := 0 if off < 0.15 else 1
            if y - (foot - high) < 1.5 and off < 0.3:
                shade = 2
            elif y >= int(foot) or off > 0.7:
                shade = 3
            elif grain == 0:
                shade = 3 if shade == 1 else 1
            elif grain == 1:
                shade = 2 if shade == 0 else 0
            art.set_pixel(x, y, DUST[shade])
    return art


## What the broom sends over the edge of the floor: [place, which colour].
func swept() -> Array:
    var out := []
    for i in 12 if sweeping else 0:
        var turn := dust_at / 0.5 + i * 0.618
        var age := fposmod(turn, 1.0)
        var r := hash(Vector2i(i + 99, int(floor(turn))))
        out.append([Vector2(163 + r % 22, 209) + Vector2(6.0 * age, -4.0 * age + 20.0 * age * age).round(), (r / 30) % DUST.size()])
    return out


func _draw() -> void:
    if _drawn.is_empty():
        return
    var row := 1.0 if _drawn[3] else 0.0
    var tint := LIT_TINT if _drawn[3] else Color.WHITE
    draw_texture_rect_region(WHEEL_SHEET, Rect2(WHEEL_AT - ANCHOR, WHEEL_CELL),
        Rect2(Vector2(_drawn[0] * WHEEL_CELL.x, 0.0 if _drawn[4] else WHEEL_CELL.y), WHEEL_CELL))
    var corner: Vector2 = _drawn[1]
    # Behind the log: the saw but for its near stile. Before it: the blade down to the cut,
    # then that stile, then the dust.
    var saw := SASH_AT - Vector2(0, _drawn[2])
    draw_texture_rect_region(SASH_SHEET, Rect2(saw - ANCHOR, SASH_FRAME), Rect2(Vector2.ZERO, SASH_FRAME), tint)
    _draw_log(corner, false, tint)
    _draw_log(corner, true, tint)
    var seen := clampf(kerf(corner) - saw.y, 0.0, SASH_FRAME.y)
    draw_texture_rect_region(SASH_SHEET, Rect2(saw - ANCHOR + Vector2(BLADE_X, 0), Vector2(BLADE_WIDE, seen)),
        Rect2(BLADE_X, 0, BLADE_WIDE, seen), tint)
    draw_texture_rect_region(SASH_SHEET, Rect2(saw - ANCHOR, SASH_FRAME), Rect2(Vector2(SASH_FRAME.x, 0), SASH_FRAME), tint)
    if dusty():
        for grain in grains():
            draw_rect(Rect2(grain[0] - ANCHOR, Vector2(grain[2], 1)), DUST[grain[1]] * tint)
    draw_texture_rect_region(FRONT_SHEET, Rect2(-ANCHOR, FRAME), Rect2(Vector2(row * FRAME.x, 0), FRAME))
    # Before the front's posts: the heap lies against the foot of one.
    if _drawn[8] > 0:
        if _heaps.is_empty():
            for step in HEAP_STEPS:
                _heaps.append(ImageTexture.create_from_image(heap_image(step + 1)))
        draw_texture(_heaps[_drawn[8] - 1], HEAP_AT - ANCHOR, tint)
    for grain in swept():
        draw_rect(Rect2(grain[0] - ANCHOR, Vector2.ONE), DUST[grain[1]] * tint)
    draw_texture_rect_region(LEVER_SHEET, Rect2(LEVER_AT - ANCHOR, LEVER_FRAME), Rect2(Vector2(_drawn[7] * LEVER_FRAME.x, 0), LEVER_FRAME), tint)


## The part of the log that is whole (the sheet's upper picture) or the part that is sawn
## (the lower one), parted along the blade's plane.
func _draw_log(corner: Vector2, sawn: bool, tint: Color) -> void:
    var piece := log_piece(corner, sawn, _drawn[5])
    if piece.size() < 3:
        return
    var uv := PackedVector2Array()
    var out := PackedVector2Array()
    for p in piece:
        uv.append((p - corner + Vector2(0, LOG_FRAME.y if sawn else 0.0)) / LOG_SHEET.get_size())
        out.append(p - ANCHOR)
    draw_colored_polygon(out, tint, uv, LOG_SHEET)


## That part's outline on the mill's frame.
static func log_piece(corner: Vector2, sawn: bool, end := BLADE) -> PackedVector2Array:
    var box := PackedVector2Array([corner, corner + Vector2(LOG_FRAME.x, 0), corner + LOG_FRAME, corner + Vector2(0, LOG_FRAME.y)])
    var a := end - DEPTH * 20.0
    var b := end + DEPTH * 20.0
    var side := PackedVector2Array([a, b, b + Vector2(900, 0), a + Vector2(900, 0)]) if sawn \
        else PackedVector2Array([a, b, b - Vector2(900, 0), a - Vector2(900, 0)])
    var parts := Geometry2D.intersect_polygons(box, side)
    return parts[0] if not parts.is_empty() else PackedVector2Array()
