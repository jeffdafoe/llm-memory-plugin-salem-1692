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
var _sawyer := ""
var _home := Vector2.ZERO
var _drawn := []


func _process(delta: float) -> void:
    if world == null or not is_instance_valid(mill):
        return
    if get_index() < mill.get_child_count() - 1:
        mill.move_child(self, -1)      # the mill's picture was made anew, at dusk or dawn
    var maker := sawyer()
    if maker != _sawyer:
        _release()
        _take(maker)
    var working := _sawyer != ""
    wheel_pace = move_toward(wheel_pace, WHEEL_RUN if working else WHEEL_DRIP, WHEEL_EASE * delta)
    wheel_at = fposmod(wheel_at + wheel_pace * delta, float(WHEEL_STEPS))
    if working:
        var cut := biting(at)
        at = fposmod(at + delta, round_seconds())
        if cutting(at):
            stroke_at = fposmod(stroke_at + delta * STROKES, 1.0)
        _pose()
        _dust(cut, delta)
    elif dust_to < dust_from:
        dust_to = dust_at              # he has left it in the middle of a cut
    else:
        dust_at += delta
    var now := [int(wheel_at), log_corner(at), saw_lift(stroke_at), lit(), wheel_pace > WHEEL_RUN * 0.25, cut_end(at), int(dust_at * 30.0) if dusty() else -1, lever_step()]
    if now != _drawn:
        _drawn = now
        queue_redraw()


func _exit_tree() -> void:
    _release()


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


## The one inside who has a batch on and whom nothing else moves or poses, or "".
func sawyer() -> String:
    var id := str(mill.get_meta("object_id", ""))
    var makers := []
    for npc_id in world.placed_npcs:
        var npc = world.placed_npcs[npc_id]
        if is_instance_valid(npc) and str(npc.get_meta("inside_structure_id", "")) == id \
                and str((npc.get_meta("sprite_data", {}) as Dictionary).get("making", "")) != "" and _free(npc):
            makers.append(str(npc_id))
    makers.sort()
    return makers[0] if not makers.is_empty() else ""


func _free(npc: Node2D) -> bool:
    return not npc.has_meta("walking") and str(npc.get_meta("dormant", "")) == "" and world._work_animation(npc) == ""


func _npc() -> Node2D:
    var npc = world.placed_npcs.get(_sawyer, null) if _sawyer != "" and is_instance_valid(world) else null
    return npc if is_instance_valid(npc) else null


## His place on the map while he saws: his container moves, so his name, his words and a
## tap go with him, and he sorts before the mill. His tile for the engine stays the door.
static func stand(mill_at: Vector2) -> Vector2:
    return mill_at + SAWYER - ANCHOR


func _take(id: String) -> void:
    _sawyer = id
    var npc := _npc()
    if npc == null:
        return
    _home = npc.position
    npc.position = stand(mill.position)


func _release() -> void:
    var npc := _npc()
    _sawyer = ""
    # Somebody who has set off, or whom the engine has put elsewhere, is not ours to move.
    if npc != null and not npc.has_meta("walking") and npc.position.is_equal_approx(stand(mill.position) if is_instance_valid(mill) else npc.position):
        npc.position = _home
        if _free(npc):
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
    if npc.position != stand(mill.position):
        # A fresh read of the village has put him back at the steps.
        _home = npc.position
        npc.position = stand(mill.position)
    var kind := "pull" if not cutting(at) and cut_done(at) < 1.0 and cut_done(at) > 0.0 else "idle"
    if str(npc.get_meta("saw_pose", "")) == kind and world._npc_sprite(npc).animation == StringName("west_" + kind):
        return
    npc.set_meta("saw_pose", kind)
    npc.set_meta("facing", "west")
    world.play_npc_animation(npc, "west", kind)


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
