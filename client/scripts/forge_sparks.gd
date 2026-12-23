extends Node2D
## Sparks off a hammer blow on hot iron, on the map (LLM-1477): they fly up and
## out from where the blow lands, arc over, and die before they reach the ground;
## then the node frees itself. The room window's smith has his own
## (interior_panel.gd _sparks), in the same colours.

const COUNT := 16
const LIFE := Vector2(0.3, 0.6)        # each spark's own, seconds
const SPEED := Vector2(70.0, 210.0)     # world px a second
const GRAVITY := 380.0
const COLOURS := [Color("fff4c4"), Color("fcd468"), Color("f6a032")]
## A spark is a square pixel, smaller as it dies, with a thin trail this many
## seconds of its flight long.
const STREAK := 0.025

var _sparks: Array = []     # {pos, vel, life, color}
var _age := 0.0


func _init() -> void:
    # They are their own light: the night's tint does not darken them.
    var glow := CanvasItemMaterial.new()
    glow.light_mode = CanvasItemMaterial.LIGHT_MODE_UNSHADED
    material = glow
    for i in COUNT:
        # Up and to both sides, few straight up: the hammer is in the way.
        var side := 1.0 if i % 2 == 0 else -1.0
        var angle := randf_range(0.1, 1.2)
        _sparks.append({"pos": Vector2.ZERO, "vel": Vector2(side * cos(angle), -sin(angle)) * randf_range(SPEED.x, SPEED.y),
            "life": randf_range(LIFE.x, LIFE.y), "color": COLOURS[i % COLOURS.size()]})


func _process(delta: float) -> void:
    _age += delta
    if _age >= LIFE.y:
        queue_free()
        return
    for spark in _sparks:
        spark["vel"] += Vector2(0, GRAVITY * delta)
        spark["pos"] += spark["vel"] * delta
    queue_redraw()


func _draw() -> void:
    for spark in _sparks:
        if _age >= float(spark["life"]):
            continue
        var color: Color = spark["color"]
        color.a = 1.0 - pow(_age / float(spark["life"]), 3.0)       # bright, then gone
        var at: Vector2 = spark["pos"]
        var size := 2.0 if _age < float(spark["life"]) / 2.0 else 1.0
        draw_rect(Rect2(at.round(), Vector2(size, size)), color)
        color.a *= 0.6
        draw_line(at - (spark["vel"] as Vector2) * STREAK, at, color, 1.0)
