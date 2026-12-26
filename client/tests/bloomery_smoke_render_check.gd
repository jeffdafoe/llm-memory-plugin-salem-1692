extends SceneTree

## Rendered check of the Bloomery's smoke (LLM-1261; not a CI suite: the headless
## renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/bloomery_smoke_render_check.gd -- out.png [chimney|bursts|light]
## Three Bloomeries on grass at the game's 0.4 zoom, day art, the stack smoking and the haze held at
## its breeze: calm (pooled at the furnace mouth), halfway, and breezy (over
## the shed), a stand-in for the ironmaster at the furnace mouth. The smoke runs 80 s first so it is in its steady state. With
## "chimney", the stack smokes as a chimney does, to compare. With "bursts",
## the three are at a half breeze and show the stack's burst: midway through
## it, a minute after it, and three minutes after (the trickle). With "light",
## one of them close up over snow in its trickle, where each puff stands alone
## and its shape is plain (LLM-1590).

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
    var bursts := args.size() > 1 and args[1] == "bursts"
    var light := args.size() > 1 and args[1] == "light"
    var ground := ColorRect.new()
    ground.color = Color("e4eaef") if light else Color("7c9e54")
    ground.size = Vector2(4000, 2400)
    get_root().add_child(ground)
    var camera := Camera2D.new()
    camera.zoom = Vector2(ZOOM, ZOOM)
    camera.position = Vector2(1600, 900)
    if light:
        camera.zoom = Vector2(1.5, 1.5)
        camera.position = Vector2(1580, 1330)     # the middle one's stack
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
        stack.set_breeze(0.5 if bursts else [0.0, 0.5, 1.0][i])
        host.add_child(stack)
        smokes.append(stack)
        var haze := ChimneySmokeScript.new()
        haze.haze()
        haze.set_breeze(0.5 if bursts else [0.0, 0.5, 1.0][i])
        host.add_child(haze)
        smokes.append(haze)
        host.add_child(_worker())       # in front of the haze, as in the village
        var label := Label.new()
        label.text = (["mid-burst", "a minute after", "three minutes after"] if bursts else ["calm", "the breeze turning", "breezy"])[i]
        label.position = at + Vector2(-100, 70)
        label.scale = Vector2(2.5, 2.5)
        get_root().add_child(label)
    if not bursts:
        for s in smokes:
            s.set_burst(0.0 if light else 1.0)
            for step in 2400:
                s._process(1.0 / 30.0)
        return
    # Two minutes of trickle, a burst from 120 s, then each panel runs on to its time.
    for i in 3:
        var until: float = [BURST_AT + 20.0, BURST_AT + ChimneySmokeScript.BURST_LENGTH + 60.0, BURST_AT + ChimneySmokeScript.BURST_LENGTH + 180.0][i]
        for step in int(until * 30.0):
            var t := step / 30.0 - BURST_AT
            var k := 0.0
            if t >= 0.0 and t <= ChimneySmokeScript.BURST_LENGTH:
                k = smoothstep(0.0, ChimneySmokeScript.BURST_RAMP, t) * (1.0 - smoothstep(ChimneySmokeScript.BURST_LENGTH - ChimneySmokeScript.BURST_RAMP, ChimneySmokeScript.BURST_LENGTH, t))
            for s in [smokes[i * 2], smokes[i * 2 + 1]]:
                s.set_burst(k)
                s._process(1.0 / 30.0)


const BURST_AT := 120.0
## The ironmaster's tile, the door (-1, 1), from the anchor: he works there, at
## the furnace mouth, under the haze.
const DOOR_TILE := Vector2(-32, 32)


## A stand-in for the ironmaster on the door tile, his feet on its centre: a
## dark coat, a face, a hat, about a villager's size.
func _worker() -> Node2D:
    var w := Node2D.new()
    w.position = DOOR_TILE
    for part in [[Vector2(-11, -46), Vector2(22, 46), Color("3b2f26")], [Vector2(-7, -60), Vector2(14, 14), Color("d9a77f")], [Vector2(-11, -66), Vector2(22, 7), Color("222222")]]:
        var r := ColorRect.new()
        r.position = part[0]
        r.size = part[1]
        r.color = part[2]
        w.add_child(r)
    return w


func _process(_delta: float) -> bool:
    _tick += 1
    if _tick == 4:
        get_root().get_texture().get_image().save_png(_out)
    return _tick >= 4


const ChimneySmokeScript = preload("res://scripts/chimney_smoke.gd")
