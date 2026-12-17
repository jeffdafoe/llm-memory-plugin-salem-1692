extends SceneTree

## Rendered check of a home's chimney smoke and its room fire (LLM-1277; not a
## CI suite: the headless renderer draws nothing). Runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/home_smoke_render_check.gd -- out.png [smoke|close|fire]
##   ... -- out.png cottage [night] [close]
## "smoke" (the default): House South (Small) and House West (Small) on grass
## at the game's 0.4 zoom, day art, each with a villager home (wood smoke) and
## empty (the wisp), in a calm and a breeze. The smoke runs 30 s first, so it is
## in its steady state. "close": the same at 1.0, to see the puffs. "fire": the
## home_red_small room's hearth at 4x, burning on the left and out on the
## right (the out one let die for OUT_SECONDS first). "cottage": the
## Ironmaster's Cottage (LLM-1367) alone, at 0.4 or with "close" at 1.6; with
## "night" its lit picture and window light under the night tint.

const ZOOM := 0.4
const FRAME := Vector2(256, 256)
const ANCHOR := Vector2(144, 181)
const HOUSES := [
    ["f77dcbcb-e869-4ede-80c6-62abb5726fdf", "res://assets/structures/house_south_small.png"],
    ["247ac978-d75a-44c9-8287-4aa6c0840d8d", "res://assets/structures/house_west_small.png"],
]
const COTTAGE := "df8c4075-715e-4750-a9af-1fba98ee7390"
const COTTAGE_SHEET := "res://assets/structures/ironmaster_cottage.png"
const COTTAGE_FRAME := Vector2(188, 164)
const COTTAGE_ANCHOR := Vector2(106, 124)
const CLOSE := 1.6
const NIGHT := Color("#202A35")     # world.gd NIGHT_COLOR, the default
const ROOM := "home_red_small"

var _tick := 0
var _out := ""


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))     # never left running
    # Set up on the first frame: a camera made current in _initialize is not
    # in the tree yet and does not take.
    process_frame.connect(_setup, CONNECT_ONE_SHOT)


func _setup() -> void:
    var args := OS.get_cmdline_user_args()
    var mode := args[1] if args.size() > 1 else "smoke"
    if args.is_empty() or not args[0].ends_with(".png") or not mode in ["smoke", "close", "fire", "cottage"]:
        printerr("home_smoke_render_check: give -- <out.png> [smoke|close|fire|cottage [night] [close]]")
        quit(2)
        return
    _out = args[0]
    var ground := ColorRect.new()
    ground.color = Color("7c9e54") if mode != "fire" else Color("201812")
    ground.size = Vector2(6000, 3000)
    ground.position = Vector2(-1000, -1000)
    get_root().add_child(ground)
    if mode == "fire":
        _fires()
        return
    if mode == "cottage":
        _cottages("night" in args, CLOSE if "close" in args else ZOOM)
        return
    var zoom := ZOOM if mode == "smoke" else 1.0
    var camera := Camera2D.new()
    camera.zoom = Vector2(zoom, zoom)
    camera.position = Vector2(1200, 500) if mode == "smoke" else Vector2(1200, 380)
    get_root().add_child(camera)
    camera.make_current()
    var spacing := 400.0 if mode == "smoke" else 330.0
    var i := 0
    for breeze in [0.0, 1.0]:
        for house in HOUSES:
            for burning in [true, false]:
                var at := Vector2(1200 + (i - 3.5) * spacing, 600 if mode == "smoke" else 520)
                if mode == "close" and breeze > 0.0:
                    i += 1
                    continue
                var sprite := Sprite2D.new()
                sprite.texture = load(house[1])
                sprite.centered = false
                sprite.region_enabled = true
                sprite.region_rect = Rect2(Vector2.ZERO, FRAME)
                sprite.position = at - ANCHOR
                get_root().add_child(sprite)
                var host := Node2D.new()
                host.position = at
                get_root().add_child(host)
                var smoke := ChimneySmokeScript.new()
                smoke.z_index = 1
                smoke.flue = ChimneySmokeScript.home_flue(house[0])
                smoke.home_fire(burning)
                smoke.set_breeze(breeze)
                host.add_child(smoke)
                for step in 900:
                    smoke._process(1.0 / 30.0)
                var label := Label.new()
                label.text = ("home" if burning else "empty") + (", breezy" if breeze > 0.0 else ", calm")
                label.position = at + Vector2(-90, 90)
                label.scale = Vector2(2.5, 2.5) if mode == "smoke" else Vector2(1.2, 1.2)
                get_root().add_child(label)
                i += 1
    if mode == "close":
        camera.position = Vector2(1200 + (1.5 - 3.5) * spacing, 380)


## The Ironmaster's Cottage four times: home and empty, in a calm and a breeze.
func _cottages(night: bool, zoom: float) -> void:
    var camera := Camera2D.new()
    camera.zoom = Vector2(zoom, zoom)
    camera.position = Vector2(1200, 440)
    get_root().add_child(camera)
    camera.make_current()
    if night:
        var tint := CanvasModulate.new()
        tint.color = NIGHT
        get_root().add_child(tint)
    for i in 4:
        var burning := i % 2 == 0
        var host := Node2D.new()
        host.position = Vector2(1200 + (i - 1.5) * 1280.0 / zoom / 4.0, 500)
        get_root().add_child(host)
        var sprite := Sprite2D.new()
        sprite.texture = load(COTTAGE_SHEET)
        sprite.centered = false
        sprite.region_enabled = true
        sprite.region_rect = Rect2(Vector2(COTTAGE_FRAME.x if night else 0.0, 0), COTTAGE_FRAME)
        sprite.position = -COTTAGE_ANCHOR
        host.add_child(sprite)
        if night:
            var light: PointLight2D = WindowLightScript.for_sheet(COTTAGE_SHEET)
            light.color = Color("#FFB872")
            light.energy = WindowLightScript.ENERGY
            host.add_child(light)
        var smoke := ChimneySmokeScript.new()
        smoke.z_index = 1
        smoke.flue = ChimneySmokeScript.home_flue(COTTAGE)
        smoke.home_fire(burning)
        smoke.set_breeze(0.0 if i < 2 else 1.0)
        host.add_child(smoke)
        for step in 900:
            smoke._process(1.0 / 30.0)
        var label := Label.new()
        label.text = ("home" if burning else "empty") + (", calm" if i < 2 else ", breezy")
        label.position = Vector2(-90, 60)
        label.scale = Vector2.ONE * 1.6 / zoom
        if night:
            label.modulate = Color(5, 4, 3)     # read through the tint
        host.add_child(label)


## The red small room's hearth twice: burning, and out.
func _fires() -> void:
    var room: Dictionary = InteriorRoomsScript.ROOMS[ROOM]
    var density := int(room["density"])
    var anim: Dictionary = room["anims"][0]
    for k in 2:
        var holder := Node2D.new()
        holder.scale = Vector2(4, 4)
        holder.position = Vector2(60 + k * 620, 40)
        get_root().add_child(holder)
        var sheet := Sprite2D.new()
        sheet.texture = load(str(room["sheet"]))
        sheet.centered = false
        sheet.scale = Vector2.ONE / density
        sheet.region_enabled = true
        sheet.region_rect = Rect2(0, 0, 70 * density, 120 * density)
        holder.add_child(sheet)
        var fire := HearthFire.new()
        holder.add_child(fire)
        fire.setup(load(str(anim["sheet"])), anim, density, Rect2(Vector2.ZERO, Vector2(room["size"])))
        fire.put_out(false)
        if k == 1:
            fire.put_out(true)
            for step in int(HearthFire.OUT_SECONDS * 30.0) + 30:
                fire.tick(1.0 / 30.0, 0.0, -1.0, 0.0)
        else:
            for step in 30:
                fire.tick(1.0 / 30.0, 0.0, -1.0, 0.0)
        var label := Label.new()
        label.text = "somebody home" if k == 0 else "nobody home: out"
        label.position = Vector2(60 + k * 620, 10)
        label.scale = Vector2(1.5, 1.5)
        get_root().add_child(label)


func _process(_delta: float) -> bool:
    if _out == "":
        return false        # not set up yet, or refused its arguments (quitting)
    _tick += 1
    if _tick == 6:
        var err := get_root().get_texture().get_image().save_png(_out)
        if err != OK:
            printerr("home_smoke_render_check: could not save %s (error %d)" % [_out, err])
            quit(1)
            return true
    return _tick >= 6


const ChimneySmokeScript = preload("res://scripts/chimney_smoke.gd")
const InteriorRoomsScript = preload("res://scripts/interior_rooms.gd")
const WindowLightScript = preload("res://scripts/window_light.gd")
