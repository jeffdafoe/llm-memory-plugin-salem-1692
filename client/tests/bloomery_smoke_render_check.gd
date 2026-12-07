extends SceneTree

## Rendered check of the Bloomery's smoke (LLM-1261; not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/bloomery_smoke_render_check.gd -- out.png [chimney]
## Three Bloomeries on grass at the game's 0.4 zoom, day art, the stack smoking and the haze held at
## its breeze: calm (pooled at the furnace mouth), halfway, and breezy (over
## the shed). The smoke runs 80 s first so it is in its steady state. With
## "chimney", the stack smokes as a chimney does, to compare.

const SHEET := "res://assets/structures/bloomery.png"
const FRAME := Vector2(208, 196)
const ANCHOR := Vector2(102, 144)
const ZOOM := 0.4

var _tick := 0
var _out := ""


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    var args := OS.get_cmdline_user_args()
    _out = args[0]
    var chimney := args.size() > 1 and args[1] == "chimney"
    var ground := ColorRect.new()
    ground.color = Color("7c9e54")
    ground.size = Vector2(4000, 2400)
    get_root().add_child(ground)
    var camera := Camera2D.new()
    camera.zoom = Vector2(ZOOM, ZOOM)
    camera.position = Vector2(1600, 900)
    get_root().add_child(camera)
    camera.make_current()
    var tex: Texture2D = load(SHEET)
    var smokes: Array = []
    for i in 3:
        var at := Vector2(500 + i * 1000, 1500)
        var sprite := Sprite2D.new()
        sprite.texture = tex
        sprite.centered = false
        sprite.region_enabled = true
        sprite.region_rect = Rect2(Vector2.ZERO, FRAME)
        sprite.position = at - ANCHOR
        get_root().add_child(sprite)
        var host := Node2D.new()
        host.position = at
        get_root().add_child(host)
        var stack := ChimneySmokeScript.new()
        if chimney:
            stack.flue = ChimneySmokeScript.BLOOMERY_STACK
        else:
            stack.stack()
        stack.set_breeze([0.0, 0.5, 1.0][i])
        host.add_child(stack)
        smokes.append(stack)
        var haze := ChimneySmokeScript.new()
        haze.haze()
        haze.set_breeze([0.0, 0.5, 1.0][i])
        host.add_child(haze)
        smokes.append(haze)
        var label := Label.new()
        label.text = ["calm", "the breeze turning", "breezy"][i]
        label.position = at + Vector2(-100, 70)
        label.scale = Vector2(2.5, 2.5)
        get_root().add_child(label)
    for s in smokes:
        for step in 2400:
            s._process(1.0 / 30.0)


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 4:
        get_root().get_texture().get_image().save_png(_out)
    return _tick >= 4


const ChimneySmokeScript = preload("res://scripts/chimney_smoke.gd")
