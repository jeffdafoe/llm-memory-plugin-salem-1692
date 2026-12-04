extends SceneTree

## Rendered check of snow_cover.gdshader's cell bound (code_review, LLM-850). Not
## a CI suite: the headless renderer is a dummy and draws nothing, so this runs
## windowed, by hand, after a shader change:
##   godot --path client --script res://tests/snow_cover_render_check.gd
##
## A cell cut from a sheet whose cell above ends in a dark texel over a clear row
## must draw exactly as the same cell on its own texture, once region_top bounds
## the walk — and must draw differently with the bound off, or the check proves
## nothing. Exits 0 when it passes, 1 when it fails.

const SnowCoverShader = preload("res://scripts/snow_cover.gdshader")
const VIEW := Vector2i(1280, 720)

var _scene: Node2D = null

func _initialize() -> void:
    get_root().size = VIEW
    var hard := Timer.new()
    hard.wait_time = 30.0
    hard.autostart = true
    hard.timeout.connect(func(): quit(2))
    get_root().add_child(hard)
    _run()

func _run() -> void:
    await process_frame
    _build_bound_check()
    for i in 4:
        await process_frame
    await RenderingServer.frame_post_draw
    quit(_check_bound())

const BOUND_SCALE := 8
const BOUND_SPOTS := {"bounded": Vector2(100, 100), "alone": Vector2(400, 100), "unbounded": Vector2(700, 100)}

## A 16x32 sheet of two cells. The top cell ends in a dark row (cols 4-11, row
## 15) with clear above it; the bottom cell is a light block from its own top
## row. Drawn three ways at depth 2: the bottom cell from the sheet with its
## region_top, the bottom cell alone, and the bottom cell from the sheet with no
## bound.
func _build_bound_check() -> void:
    _scene = Node2D.new()
    get_root().add_child(_scene)
    var bg := ColorRect.new()
    bg.color = Color(0.3, 0.1, 0.4)
    bg.size = Vector2(VIEW)
    _scene.add_child(bg)
    var sheet_img := Image.create(16, 32, false, Image.FORMAT_RGBA8)
    sheet_img.fill_rect(Rect2i(4, 15, 8, 1), Color(0.1, 0.1, 0.1, 1))
    sheet_img.fill_rect(Rect2i(2, 16, 12, 12), Color(0.6, 0.45, 0.3, 1))
    var sheet := ImageTexture.create_from_image(sheet_img)
    var alone := ImageTexture.create_from_image(sheet_img.get_region(Rect2i(0, 16, 16, 16)))
    var material := ShaderMaterial.new()
    material.shader = SnowCoverShader
    material.set_shader_parameter("depth", 2)
    for name in BOUND_SPOTS:
        var sprite := Sprite2D.new()
        sprite.texture = alone if name == "alone" else _region(sheet, Rect2(0, 16, 16, 16))
        sprite.centered = false
        sprite.position = BOUND_SPOTS[name]
        sprite.scale = Vector2(BOUND_SCALE, BOUND_SCALE)
        sprite.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        sprite.material = material
        _scene.add_child(sprite)
        if name == "bounded":
            sprite.set_instance_shader_parameter("region_top", 0.5)

## Compare the three draws texel by texel (one sample at each texel's centre).
func _check_bound() -> int:
    var shot := get_root().get_texture().get_image()
    var same_as_alone := true
    var differs_unbounded := false
    for y in 16:
        for x in 16:
            var offset := Vector2(x, y) * BOUND_SCALE + Vector2(BOUND_SCALE / 2, BOUND_SCALE / 2)
            var a := shot.get_pixelv(Vector2i(BOUND_SPOTS["alone"] + offset))
            var b := shot.get_pixelv(Vector2i(BOUND_SPOTS["bounded"] + offset))
            var u := shot.get_pixelv(Vector2i(BOUND_SPOTS["unbounded"] + offset))
            if not a.is_equal_approx(b):
                same_as_alone = false
                print("  bounded differs from alone at texel (%d,%d): %s vs %s" % [x, y, b.to_html(), a.to_html()])
            if not a.is_equal_approx(u):
                differs_unbounded = true
    print("bound check — bounded draws as the cell alone: %s; unbounded differs (the check can fail): %s" % [same_as_alone, differs_unbounded])
    return 0 if same_as_alone and differs_unbounded else 1

func _region(sheet: Texture2D, rect: Rect2) -> AtlasTexture:
    var atlas := AtlasTexture.new()
    atlas.atlas = sheet
    atlas.region = rect
    return atlas
