extends SceneTree

## Rendered look of the woods fog (LLM-878). Not a CI suite: the headless
## renderer is a dummy and draws nothing, so this runs windowed, by hand:
##   godot_console --path client --resolution 1280x720 --script res://tests/woods_fog_render_check.gd
##
## Builds a piece of village with the real ground shader, painted maples and
## birches in a wood and along the map's edge, a lit lamp post at the wood's
## edge, the night tint, and the real night_shade.gd (woods dark, fog), then
## saves a screenshot at game zoom 0.4.
##
## Environment, for comparing looks:
##   FOG_OUT      PNG path to write (default user://woods_fog.png)
##   FOG_SEASON   summer | winter (default winter)
##   FOG_VARIANT  fog | under | none (default fog; under = drawn below the
##                trees, the rejected look; none = the woods dark only)
##   FOG_PHASE    0..1 on the sunset curve (default 1, full night)
##   FOG_MINUTES  minutes since dusk (default 90)
##   FOG_ZOOM     camera zoom (default 0.4)
##   FOG_CAM      camera centre in tiles, "x,y" (default 42,24)
##   FOG_WAIT     seconds of drift before the shot (default 1)
##   FOG_ALPHA    the shader's max_alpha (default: the shader's)
##   FOG_BRIGHT   the shader's brightness (default: the shader's)
##   FOG_COLOR    the shader's fog_color as "#RRGGBB" (default: the shader's)
##   FOG_BANK     the shader's bank_px as "x,y" (default: the shader's)
##   FOG_COVER    the shader's cover_low,cover_high (default: the shader's)
##   FOG_FRAMES   shots to take, FOG_EVERY seconds apart (default 1); shot i
##                is written to FOG_OUT with "-<i>" before ".png"
##   FOG_EVERY    seconds between shots (default 1)
## Exits 0 after writing the image, 1 when it could not.

const NightShade = preload("res://scripts/night_shade.gd")
const TerrainRenderer = preload("res://scripts/terrain_renderer.gd")

const MAP_W := 110
const MAP_H := 60
const NIGHT_COLOR := Color("#202A35")
const PHASE_CURVE: Array[Color] = [Color(1, 1, 1), Color(1.0, 0.85, 0.7),
    Color(0.65, 0.55, 0.7), Color(0.3, 0.35, 0.55), NIGHT_COLOR]
const TREE_SHEETS := ["res://assets/trees/maple-1.png", "res://assets/trees/maple-2.png",
    "res://assets/trees/maple-3.png", "res://assets/trees/birch-1.png", "res://assets/trees/birch-2.png"]
## Rows of the tree sheets (80x112 frames): summer "default", winter "winter-leaves".
const TREE_ROW := {"summer": 0, "winter": 560}

## The fields night_shade.gd reads off world.gd.
class StubWorld:
    extends Node2D
    var placed_objects: Dictionary = {}
    var placed_npcs: Dictionary = {}
    var pc_actor_id := "pc"
    var map_width: int = MAP_W
    var map_height: int = MAP_H
    # Not zero, so a fog that missed the grid padding would show off its trees.
    var pad_x: int = 6
    var pad_y: int = 4
    var _phase_pos := 1.0
    var canvas_modulate: CanvasModulate = null
    var current_weather := "clear"
    var minute := -1.0
    var _gradient: GradientTexture2D = null

    func _get_light_gradient() -> Texture2D:
        if _gradient == null:
            var g := Gradient.new()
            g.set_color(0, Color(1, 1, 1, 1))
            g.set_color(1, Color(1, 1, 1, 0))
            _gradient = GradientTexture2D.new()
            _gradient.gradient = g
            _gradient.fill = GradientTexture2D.FILL_RADIAL
            _gradient.fill_from = Vector2(0.5, 0.5)
            _gradient.fill_to = Vector2(1.0, 0.5)
            _gradient.width = 256
            _gradient.height = 256
        return _gradient

    func village_minute_of_day() -> float:
        return minute

    func get_dusk_minute() -> int:
        return 19 * 60

func _env(key: String, fallback: String) -> String:
    var v := OS.get_environment(key)
    return v if v != "" else fallback

func _initialize() -> void:
    var hard := Timer.new()
    hard.wait_time = 25.0 + float(_env("FOG_FRAMES", "1")) * float(_env("FOG_EVERY", "1"))
    hard.autostart = true
    hard.timeout.connect(func(): quit(2))
    get_root().add_child(hard)
    await process_frame
    _build()

func _phase_color(pos: float) -> Color:
    var scaled := clampf(pos, 0.0, 1.0) * 4.0
    var i := int(scaled)
    if i >= 4:
        return PHASE_CURVE[4]
    return PHASE_CURVE[i].lerp(PHASE_CURVE[i + 1], scaled - float(i))

func _build() -> void:
    var season := _env("FOG_SEASON", "winter")
    var variant := _env("FOG_VARIANT", "fog")
    var phase := float(_env("FOG_PHASE", "1"))
    var zoom := float(_env("FOG_ZOOM", "0.4"))
    var rng := RandomNumberGenerator.new()
    rng.seed = 878

    var world := StubWorld.new()
    world.y_sort_enabled = true
    world._phase_pos = phase
    world.minute = fposmod(19.0 * 60.0 + float(_env("FOG_MINUTES", "90")), 1440.0)
    get_root().add_child(world)

    # Ground: light grass with dark-grass patches and a dirt road.
    var data: Array = []
    for y in MAP_H:
        var row: Array = []
        for x in MAP_W:
            var t := 2
            if (x / 7 + y / 5) % 3 == 0 and rng.randf() < 0.7:
                t = 3
            if absi(y - 34 - int(4.0 * sin(x * 0.12))) <= 1:
                t = 1
            row.append(t)
        data.append(row)
    var ground := Node2D.new()
    ground.set_script(TerrainRenderer)
    ground.map_data = data
    ground.map_width = MAP_W
    ground.map_height = MAP_H
    ground.pad_x = world.pad_x
    ground.pad_y = world.pad_y
    world.add_child(ground)
    ground.set_season(season, false)
    ground.rebuild()

    world.canvas_modulate = CanvasModulate.new()
    world.canvas_modulate.color = _phase_color(phase)
    world.add_child(world.canvas_modulate)

    # A wood west of the road's bend, a band along the north edge, a few
    # strays in the open.
    var spots: Array[Vector2] = []
    for i in 70:
        spots.append(Vector2(rng.randf_range(6, 40), rng.randf_range(6, 30)) * 32.0)
    for i in 60:
        spots.append(Vector2(rng.randf_range(0, MAP_W), rng.randf_range(0, 5)) * 32.0)
    for i in 8:
        spots.append(Vector2(rng.randf_range(50, 100), rng.randf_range(10, 55)) * 32.0)
    var n := 0
    for p in spots:
        n += 1
        var tree := Node2D.new()
        tree.position = p
        tree.z_index = 10
        tree.set_meta("asset_id", "tree")
        var sprite := Sprite2D.new()
        sprite.texture = load(TREE_SHEETS[n % TREE_SHEETS.size()])
        sprite.region_enabled = true
        sprite.region_rect = Rect2(80 * (n % 36 if season == "summer" else 0), TREE_ROW.get(season, 0), 80, 112)
        sprite.centered = false
        sprite.offset = Vector2(-40, -104)
        tree.add_child(sprite)
        world.add_child(tree)
        world.placed_objects["t%d" % n] = tree

    # Lit lamp posts: one at the wood's east edge by the road, one in a
    # clearing inside the wood.
    for at in [Vector2(42, 31), Vector2(25, 17)]:
        var lamp := Node2D.new()
        lamp.position = at * 32.0
        lamp.z_index = 10
        var lamp_sprite := Sprite2D.new()
        lamp_sprite.texture = load("res://assets/trees/lamp-post.png")
        lamp_sprite.region_enabled = true
        lamp_sprite.region_rect = Rect2(96, 0, 96, 160)
        lamp_sprite.centered = false
        lamp_sprite.scale = Vector2(0.5, 0.5)
        lamp_sprite.offset = Vector2(-48, -150)
        lamp.add_child(lamp_sprite)
        var light := PointLight2D.new()
        light.texture = world._get_light_gradient()
        light.texture_scale = 1.6
        light.color = Color(1.0, 0.8, 0.5)
        light.energy = 1.0
        light.position = Vector2(0, -50)
        lamp.add_child(light)
        world.add_child(lamp)

    var shade := Node2D.new()
    shade.set_script(NightShade)
    shade.world = world
    # No Catalog autoload here: every placed object with the "tree" asset id
    # is a tree.
    shade.is_tree = func(asset_id: String) -> bool: return asset_id == "tree"
    world.add_child(shade)

    var cam := Camera2D.new()
    cam.zoom = Vector2(zoom, zoom)
    var at := _env("FOG_CAM", "42,24").split(",")
    cam.position = Vector2(float(at[0]), float(at[1])) * 32.0
    world.add_child(cam)
    cam.make_current()

    await process_frame
    shade.refresh_woods()
    var mat := shade.fog.material as ShaderMaterial
    match variant:
        "under":
            shade.fog.z_index = 5
        "none":
            # Out of the tree, so it is not drawn at all (_apply_fog would
            # show a hidden sprite again).
            shade.remove_child(shade.fog)
    if _env("FOG_ALPHA", "") != "":
        mat.set_shader_parameter("max_alpha", float(_env("FOG_ALPHA", "")))
    if _env("FOG_COLOR", "") != "":
        mat.set_shader_parameter("fog_color", Color(_env("FOG_COLOR", "")))
    if _env("FOG_BANK", "") != "":
        var b := _env("FOG_BANK", "").split(",")
        mat.set_shader_parameter("bank_px", Vector2(float(b[0]), float(b[1])))
    if _env("FOG_COVER", "") != "":
        var c := _env("FOG_COVER", "").split(",")
        mat.set_shader_parameter("cover_low", float(c[0]))
        mat.set_shader_parameter("cover_high", float(c[1]))
    if _env("FOG_BRIGHT", "") != "":
        mat.set_shader_parameter("brightness", float(_env("FOG_BRIGHT", "")))
    await create_timer(float(_env("FOG_WAIT", "1"))).timeout
    var frames := int(_env("FOG_FRAMES", "1"))
    var out := _env("FOG_OUT", "user://woods_fog.png")
    var err := OK
    for i in frames:
        if i > 0:
            await create_timer(float(_env("FOG_EVERY", "1"))).timeout
        await RenderingServer.frame_post_draw
        var path := out if frames == 1 else out.replace(".png", "-%03d.png" % i)
        err = get_root().get_texture().get_image().save_png(path)
        if err != OK:
            break
    print("wrote %s x%d (%s, %s, fog strength %.2f): %s" % [out, frames, season, variant, shade.fog_strength, error_string(err)])
    if not shade.fog.is_inside_tree():
        shade.set_process(false)
        shade.fog.free()
    quit(0 if err == OK else 1)
