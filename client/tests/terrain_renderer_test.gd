extends SceneTree

## Headless harness for LLM-967: the terrain renderer's map ranks and shader
## uniforms, and the ground pack it reads. The headless renderer draws nothing,
## so the shader's pixels are checked by hand in a windowed render.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/terrain_renderer_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const TESTS := [
    "_test_rank_table_follows_the_layer_order",
    "_test_rank_bits_mark_the_named_terrains",
    "_test_rebuild_writes_a_rank_per_cell",
    "_test_a_painted_cell_changes_one_rank",
    "_test_a_cell_painted_before_the_tree_still_uploads",
    "_test_a_same_size_map_rebuilds_every_rank",
    "_test_snow_softens_the_land_edges",
    "_test_the_pack_files_fit_its_layout",
    "_test_water_fade_agrees_across_a_tile_edge",
    "_test_a_shore_below_land_shows_its_bank",
    "_test_no_foam_on_the_margin_beside_land",
    "_test_a_diagonal_road_step_joins",
    "_test_a_joined_road_by_water_keeps_its_shore",
]

var _terrain: GDScript = null
var _pack: GDScript = null
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _terrain = load("res://scripts/terrain_renderer.gd")
    _pack = load("res://scripts/terrain_pack.gd")
    _check_test_list()
    for t in TESTS:
        _current = t
        await call(t)
    _check_all_tests_ran()
    print("\n[terrain_renderer_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[terrain_renderer_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


## A renderer on map_data (5 wide, 5 high), its ranks written. Out of the
## tree: _ready never runs. The caller frees it.
func _renderer_on(map_data: Array) -> Node2D:
    var renderer: Node2D = _terrain.new()
    renderer.map_data = map_data
    renderer.map_width = 5
    renderer.map_height = 5
    renderer.rebuild()
    return renderer


func _uniform_map(terrain: int) -> Array:
    var map_data: Array = []
    for y in 5:
        var row: Array = []
        row.resize(5)
        row.fill(terrain)
        map_data.append(row)
    return map_data


func _ranks(renderer: Node2D) -> Array:
    var out: Array = []
    for y in 5:
        for x in 5:
            out.append(renderer._ranks_image.get_pixel(x, y).r8)
    return out


func _rank(terrain: int) -> int:
    return _pack.LAYER_ORDER.find(terrain)


func _test_rank_table_follows_the_layer_order() -> void:
    var table: PackedInt32Array = _terrain.rank_table()
    for rank in _pack.LAYER_ORDER.size():
        _check("rank of terrain %d" % _pack.LAYER_ORDER[rank], table[_pack.LAYER_ORDER[rank]], rank)
    _check("id 0 is not a layer", table[0], -1)
    # terrain.gd's ids: DIRT (1) to ROUGH_GRASS (7), and CLEARED (9). One with no
    # layer would draw as deep water; THICK_WOODS (8) has none (village_edge.gd).
    for terrain in [1, 2, 3, 4, 5, 6, 7, 9]:
        _check("terrain %d has a layer" % terrain, _pack.LAYER_ORDER.has(terrain), true)
    _done()


func _test_rank_bits_mark_the_named_terrains() -> void:
    var bits: int = _terrain.rank_bits([2, 3] as Array[int])
    for rank in _pack.LAYER_ORDER.size():
        var named: bool = _pack.LAYER_ORDER[rank] in [2, 3]
        _check("rank %d bit" % rank, (bits >> rank) & 1 == 1, named)
    _check("no terrains, no bits", _terrain.rank_bits([] as Array[int]), 0)
    _done()


func _test_rebuild_writes_a_rank_per_cell() -> void:
    var map_data := _uniform_map(2)
    map_data[0][0] = 6
    map_data[1][3] = 4
    map_data[4][4] = 99
    var renderer := _renderer_on(map_data)
    var ranks := _ranks(renderer)
    _check("deep water", ranks[0], _rank(6))
    _check("cobble", ranks[1 * 5 + 3], _rank(4))
    _check("light grass", ranks[2 * 5 + 2], _rank(2))
    _check("an id the pack does not draw takes the lowest layer", ranks[24], 0)
    var material: ShaderMaterial = renderer.material
    _check("the shader reads the ranks", material.get_shader_parameter("ranks"), renderer._ranks_texture)
    _check("map size", material.get_shader_parameter("map_size"), Vector2i(5, 5))
    renderer.free()
    _done()


# A painted cell changes one texel and asks for one upload on the next frame,
# then the renderer stops processing.
func _test_a_painted_cell_changes_one_rank() -> void:
    var map_data := _uniform_map(2)
    var renderer := _renderer_on(map_data)
    _check("idle after rebuild", renderer.is_processing(), false)
    var before := _ranks(renderer)
    map_data[2][3] = 6
    renderer.refresh_cell(3, 2)
    var after := _ranks(renderer)
    _check("the painted cell", after[2 * 5 + 3], _rank(6))
    after[2 * 5 + 3] = before[2 * 5 + 3]
    _check("no other cell changed", after, before)
    _check("an upload waits for the next frame", renderer.is_processing(), true)
    renderer._process(0.0)
    _check("idle after the upload", renderer.is_processing(), false)
    renderer.free()
    _done()


# A cell painted before the renderer enters the tree (code_review, LLM-967):
# entering the tree must keep the pending upload, and the next frame must put
# the edit in the texture the shader reads, not only in the CPU image.
func _test_a_cell_painted_before_the_tree_still_uploads() -> void:
    var map_data := _uniform_map(2)
    var renderer := _renderer_on(map_data)
    map_data[1][1] = 6
    renderer.refresh_cell(1, 1)
    root.add_child(renderer)
    _check("still waiting to upload in the tree", renderer.is_processing(), true)
    await process_frame
    await process_frame
    _check("uploaded", renderer.is_processing(), false)
    # The headless renderer ignores texture updates, so the texture's content
    # is checked only in a windowed run (by hand); CI checks the flag cycle.
    if DisplayServer.get_name() != "headless":
        var uploaded: Image = renderer._ranks_texture.get_image()
        _check("the texture holds the painted rank", uploaded.get_pixel(1, 1).r8, _rank(6))
    renderer.queue_free()
    await process_frame
    _done()


# Another client's terrain save reloads a map of the same size into map_data,
# then world.gd calls rebuild. Every rank must follow the new map.
func _test_a_same_size_map_rebuilds_every_rank() -> void:
    var map_data := _uniform_map(2)
    var renderer := _renderer_on(map_data)
    for y in 5:
        for x in 5:
            map_data[y][x] = 5 if (x + y) % 2 == 0 else 1
    renderer.rebuild()
    var fresh := _renderer_on(map_data)
    _check("rebuild equals a fresh renderer", _ranks(renderer), _ranks(fresh))
    _check("the corner changed", _ranks(renderer)[24], _rank(5))
    renderer.free()
    fresh.free()
    _done()


# Under snow the land types look alike, so dirt joins the grasses in meeting
# with no shadow or rim; the default keeps dirt's edges.
func _test_snow_softens_the_land_edges() -> void:
    var renderer := _renderer_on(_uniform_map(2))
    var material: ShaderMaterial = renderer.material
    var dirt_bit: int = 1 << _rank(1)
    renderer.set_season("summer")
    _check("summer: dirt keeps its edges", material.get_shader_parameter("soft_ranks") & dirt_bit, 0)
    _check("summer atlas", material.get_shader_parameter("ground"), load(_pack.SHEETS["summer"]))
    renderer.set_season("autumn", true)
    _check("snow: dirt edges soft", material.get_shader_parameter("soft_ranks") & dirt_bit, dirt_bit)
    _check("snowy atlas", material.get_shader_parameter("ground"), load(_pack.SHEETS["snowy"]))
    _check("snowy bank", material.get_shader_parameter("bank_band"), _pack.BANK_BANDS.find("snowy"))
    renderer.set_season("winter")
    _check("winter without snow: dirt keeps its edges", material.get_shader_parameter("soft_ranks") & dirt_bit, 0)
    _check("winter bank", material.get_shader_parameter("bank_band"), _pack.BANK_BANDS.find("winter"))
    _check("a season with no bank of its own draws summer's", _terrain.bank_band("spring"), _pack.BANK_BANDS.find("summer"))
    renderer.free()
    _done()


# Every season's atlas holds a texture per layer, the noise wraps with the
# textures, and the sparkle sheet holds every frame.
func _test_the_pack_files_fit_its_layout() -> void:
    var size: int = _pack.TEXTURE_PX
    var rows: int = (_pack.LAYER_ORDER.size() + _pack.ATLAS_COLS - 1) / _pack.ATLAS_COLS
    for season in _pack.SHEETS:
        var atlas: Texture2D = load(_pack.SHEETS[season])
        _check("%s atlas loads" % season, atlas != null, true)
        if atlas != null:
            _check("%s atlas size" % season, Vector2i(atlas.get_width(), atlas.get_height()), Vector2i(_pack.ATLAS_COLS * size, rows * size))
    var noise: Texture2D = load(_pack.EDGE_NOISE)
    _check("edge noise wraps with the textures", Vector2i(noise.get_width(), noise.get_height()), Vector2i(size, size))
    var sparkle: Texture2D = load(_pack.SPARKLE_SHEET)
    _check("sparkle sheet holds every frame", Vector2i(sparkle.get_width(), sparkle.get_height()),
        Vector2i(_pack.SPARKLE_COLS * _pack.TILE_PX, _pack.SPARKLE_ROWS * _pack.TILE_PX))
    var banks: Texture2D = load(_pack.BANK_SHEET)
    _check("bank sheet holds a band per season", Vector2i(banks.get_width(), banks.get_height()),
        Vector2i(size, _pack.BANK_ROWS * _pack.BANK_BANDS.size()))
    for season in _pack.SHEETS:
        _check("%s has a bank band" % season, _pack.BANK_BANDS.has(season), true)
    _check("tile size matches the renderer", _pack.TILE_PX, _terrain.TILE_SIZE)
    _check("a default soft-edge set", _pack.SOFT_EDGE_TERRAINS.has("default"), true)
    _done()


# Two tiles share an edge between deep water and land; shallow water is at a
# corner of only one of them, off that edge (code_review, LLM-967). Along the
# edge both tiles must fade deep toward shallow alike, or a line shows. The
# shader is drawn in a SubViewport with flat colours (deep black, shallow
# white, no wobble, no glints), so a pixel's red is the fade itself. The
# headless renderer draws nothing: this runs only in a windowed run.
func _test_water_fade_agrees_across_a_tile_edge() -> void:
    if DisplayServer.get_name() == "headless":
        _done()
        return
    var map_data: Array = []
    for y in 6:
        var row: Array = []
        row.resize(6)
        row.fill(6)
        map_data.append(row)
    # Tile (2, 2) has corners (1, 1) (2, 1) (2, 2) (1, 2); tile (3, 2) has
    # (2, 1) (3, 1) (3, 2) (2, 2). They share the edge (2, 1)-(2, 2), at world
    # x = 96 for y 64..95.
    map_data[1][1] = 5
    map_data[2][2] = 1
    var renderer: Node2D = _terrain.new()
    renderer.map_data = map_data
    renderer.map_width = 6
    renderer.map_height = 6
    var viewport := SubViewport.new()
    viewport.size = Vector2i(192, 192)
    viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
    root.add_child(viewport)
    viewport.add_child(renderer)
    var size: int = _pack.TEXTURE_PX
    var cols: int = _pack.ATLAS_COLS
    var atlas := Image.create(cols * size, 2 * size, false, Image.FORMAT_RGB8)
    atlas.fill(Color(0.5, 0.2, 0.2))
    for pair in [[_rank(6), Color.BLACK], [_rank(5), Color.WHITE]]:
        var r: int = pair[0]
        atlas.fill_rect(Rect2i((r % cols) * size, (r / cols) * size, size, size), pair[1])
    var material: ShaderMaterial = renderer.material
    material.set_shader_parameter("ground", ImageTexture.create_from_image(atlas))
    material.set_shader_parameter("edge_wobble", 0.0)
    material.set_shader_parameter("sparkle_ranks", 0)
    for i in 4:
        await RenderingServer.frame_post_draw
    var shot: Image = viewport.get_texture().get_image()
    # Above the land and its shore line (land starts at y 80 on this edge).
    var worst := 0.0
    for y in range(70, 78):
        worst = maxf(worst, absf(shot.get_pixel(95, y).r - shot.get_pixel(96, y).r))
    _check("the fade has no step at the edge (largest %.3f)" % worst, worst < 0.06, true)
    # The edge really fades here, or the check above proves nothing.
    _check("the edge is part way to shallow", shot.get_pixel(96, 76).r > 0.2, true)
    viewport.queue_free()
    await process_frame
    _done()


# Grass above deep water on screen: the bank's earth face hangs below the
# grass, ends on its wet line, and shades the water at its foot. The shader
# is drawn in a SubViewport with flat colours (grass green, deep water grey,
# the bank face red with a blue wet line, no wobble, no glints), so each
# pixel names what drew it. The headless renderer draws nothing: this runs
# only in a windowed run.
func _test_a_shore_below_land_shows_its_bank() -> void:
    if DisplayServer.get_name() == "headless":
        _done()
        return
    var map_data: Array = []
    for y in 6:
        var row: Array = []
        row.resize(6)
        row.fill(2 if y <= 2 else 6)
        map_data.append(row)
    var renderer: Node2D = _terrain.new()
    renderer.map_data = map_data
    renderer.map_width = 6
    renderer.map_height = 6
    var viewport := SubViewport.new()
    viewport.size = Vector2i(192, 192)
    viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
    root.add_child(viewport)
    viewport.add_child(renderer)
    _flat_shore_colours(renderer)
    var rows: int = _pack.BANK_ROWS
    for i in 4:
        await RenderingServer.frame_post_draw
    var shot: Image = viewport.get_texture().get_image()
    # Cells in row 2 are grass, row 3 water: with no wobble the shore is the
    # middle of tile row 3, world y 112. Columns across two tiles, away from
    # the map's side edges.
    var faces := 0
    for x in range(40, 150, 7):
        _check("x %d: the grass's last pixel is unshaded" % x, shot.get_pixel(x, 111), Color.GREEN)
        _check("x %d: the face starts at the shore" % x, shot.get_pixel(x, 112), Color.RED)
        var wet := -1
        for y in range(112, 112 + rows + 1):
            if shot.get_pixel(x, y) == Color.BLUE:
                wet = y
                break
        _check("x %d: the face ends on its wet line, 4 to %d tall" % [x, rows], wet >= 115 and wet <= 111 + rows, true)
        if wet < 0:
            continue
        faces += 1
        _check("x %d: the face is solid down to the wet line" % x, _all_red(shot, x, 112, wet), true)
        _check("x %d: the water at its foot is shaded" % x, shot.get_pixel(x, wet + 1).r < 0.45, true)
        _check("x %d: open water further out is not" % x, absf(shot.get_pixel(x, wet + 12).r - 0.5) < 0.02, true)
    _check("every column has a face", faces, 16)
    viewport.queue_free()
    await process_frame
    _done()


# An inside corner: grass along the top, and grass strips running down from it
# into deep water. A water column beside a strip has land 1 px to its side
# all the way down, so every pixel of it below the bank's face is shaded (the
# face's shadow, then the shore margin), never lit by foam. The foam line 3 px
# below the face's foot crosses that column (code_review, LLM-967); ten such
# columns, so the foam hash cannot miss them all.
func _test_no_foam_on_the_margin_beside_land() -> void:
    if DisplayServer.get_name() == "headless":
        _done()
        return
    var width := 18
    var map_data: Array = []
    for y in 6:
        var row: Array = []
        for x in width:
            row.append(2 if y <= 2 or (x % 3 == 0 and x > 0 and x < 16) else 6)
        map_data.append(row)
    var renderer: Node2D = _terrain.new()
    renderer.map_data = map_data
    renderer.map_width = width
    renderer.map_height = 6
    var viewport := SubViewport.new()
    viewport.size = Vector2i(width * 32, 192)
    viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
    root.add_child(viewport)
    viewport.add_child(renderer)
    _flat_shore_colours(renderer)
    for i in 4:
        await RenderingServer.frame_post_draw
    var shot: Image = viewport.get_texture().get_image()
    # A strip on cell column k is land from world x 32k + 16 to 32k + 47.
    var columns := 0
    for k in [3, 6, 9, 12, 15]:
        for x in [32 * k + 15, 32 * k + 48]:
            _check("x %d: land beside it" % x, shot.get_pixel(x + (1 if x % 32 == 15 else -1), 150), Color.GREEN)
            # The inside corner is rounded, so the face starts lower here than
            # on a straight shore: find it, then its wet line.
            var wet := -1
            for y in range(100, 160):
                if shot.get_pixel(x, y) == Color.BLUE:
                    wet = y
                    break
            _check("x %d: a face above it" % x, wet > 0, true)
            if wet < 0:
                continue
            columns += 1
            var brightest := 0.0
            for y in range(wet + 1, 180):
                brightest = maxf(brightest, shot.get_pixel(x, y).r)
            _check("x %d: every pixel below the face is shaded (brightest %.3f)" % [x, brightest], brightest < 0.45, true)
    _check("every column checked", columns, 10)
    viewport.queue_free()
    await process_frame
    _done()


# A road that steps diagonally from cell to cell: the two cells share only a
# corner, the centre of a saddle tile, where the plain blend is 0.5 and the
# wobble alone would decide. The road must join there under the worst wobble:
# all-white noise pushes grass over dirt (dirt is the lower rank), all-black
# noise pulls cobbles back (cobbles are the top rank). A saddle of two grasses
# is no road and still goes the wobble's way. Flat colours, drawn in a
# SubViewport; the headless renderer draws nothing: this runs only in a
# windowed run.
func _test_a_diagonal_road_step_joins() -> void:
    if DisplayServer.get_name() == "headless":
        _done()
        return
    var colours := {1: Color.RED, 2: Color.GREEN, 3: Color.BLUE, 4: Color.WHITE}
    # [the step's terrain, its other diagonal, the noise grey, which way the
    # step runs, the colour wanted, the pixels checked along the step's
    # diagonal]. Under all-white or all-black noise every edge moves its
    # furthest, and blade tips reach the road near the cells, so the road
    # checks span the middle half of the diagonal; the grass saddle checks
    # only the centre.
    var road := range(8, 24)
    var centre := range(14, 18)
    var cases := [
        [1, 2, 1.0, "down-right", Color.RED, road],
        [1, 2, 1.0, "down-left", Color.RED, road],
        [4, 2, 0.0, "down-right", Color.WHITE, road],
        [4, 2, 0.0, "down-left", Color.WHITE, road],
        [4, 1, 0.0, "down-right", Color.WHITE, road],
        [3, 2, 0.0, "down-right", Color.GREEN, centre],
        [3, 2, 1.0, "down-right", Color.BLUE, centre],
    ]
    for c in cases:
        var step: int = c[0]
        var other: int = c[1]
        var down_right: bool = c[3] == "down-right"
        var map_data: Array = []
        for y in 6:
            var row: Array = []
            row.resize(6)
            row.fill(2)
            map_data.append(row)
        # Tile (3, 3) has corners (2, 2) (3, 2) (3, 3) (2, 3), world 96..127.
        map_data[2][2] = step if down_right else other
        map_data[3][3] = step if down_right else other
        map_data[2][3] = other if down_right else step
        map_data[3][2] = other if down_right else step
        var renderer: Node2D = _terrain.new()
        renderer.map_data = map_data
        renderer.map_width = 6
        renderer.map_height = 6
        var viewport := SubViewport.new()
        viewport.size = Vector2i(192, 192)
        viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
        root.add_child(viewport)
        viewport.add_child(renderer)
        var size: int = _pack.TEXTURE_PX
        var cols: int = _pack.ATLAS_COLS
        var atlas := Image.create(cols * size, 2 * size, false, Image.FORMAT_RGB8)
        atlas.fill(Color(0.5, 0.2, 0.2))
        for terrain in colours:
            var r: int = _rank(terrain)
            atlas.fill_rect(Rect2i((r % cols) * size, (r / cols) * size, size, size), colours[terrain])
        var noise := Image.create(size, size, false, Image.FORMAT_L8)
        noise.fill(Color(c[2], c[2], c[2]))
        var material: ShaderMaterial = renderer.material
        material.set_shader_parameter("ground", ImageTexture.create_from_image(atlas))
        material.set_shader_parameter("edge_noise", ImageTexture.create_from_image(noise))
        material.set_shader_parameter("sparkle_ranks", 0)
        for i in 4:
            await RenderingServer.frame_post_draw
        var shot: Image = viewport.get_texture().get_image()
        # Shadow, rim and blade tips shade or recolour a pixel near an edge;
        # the hue (largest channel) still names the terrain drawn.
        var wrong := 0
        for d in c[5]:
            var x: int = 96 + d if down_right else 127 - d
            if _hue(shot.get_pixel(x, 96 + d)) != c[4]:
                wrong += 1
        _check("%s step of %d over %d, noise %.0f: drawn along the diagonal (%d px wrong)" % [c[3], step, other, c[2], wrong], wrong, 0)
        viewport.queue_free()
        await process_frame
    _done()


# Cobbles on one diagonal of a tile, grass and water on the other: the joined
# cobbles reach past the field of all the land corners (code_review, LLM-990),
# and the shore scans must see that land where it is drawn. Every water pixel
# with land just above it shows the bank's face, and every face pixel hangs
# from land. All four rotations. Flat colours (grass green, cobbles yellow,
# deep water grey, the face red with a blue wet line), no wobble, no blade
# tips; the headless renderer draws nothing: this runs only in a windowed run.
func _test_a_joined_road_by_water_keeps_its_shore() -> void:
    if DisplayServer.get_name() == "headless":
        _done()
        return
    # Tile (3, 3)'s corners as map_data [row][col]: TL, TR, BR, BL.
    var corners := [[2, 2], [2, 3], [3, 3], [3, 2]]
    for water in 4:
        var map_data: Array = []
        for y in 6:
            var row: Array = []
            row.resize(6)
            row.fill(2)
            map_data.append(row)
        # The diagonal without the water corner is cobbles; the corner
        # opposite the water stays grass.
        for c in 4:
            var cell: Array = corners[c]
            if c == water:
                map_data[cell[0]][cell[1]] = 6
            elif c != (water + 2) % 4:
                map_data[cell[0]][cell[1]] = 4
        var renderer: Node2D = _terrain.new()
        renderer.map_data = map_data
        renderer.map_width = 6
        renderer.map_height = 6
        var viewport := SubViewport.new()
        viewport.size = Vector2i(192, 192)
        viewport.render_target_update_mode = SubViewport.UPDATE_ALWAYS
        root.add_child(viewport)
        viewport.add_child(renderer)
        _flat_shore_colours(renderer)
        var size: int = _pack.TEXTURE_PX
        var cols: int = _pack.ATLAS_COLS
        var atlas: Image = renderer.material.get_shader_parameter("ground").get_image()
        var cobble: int = _rank(4)
        atlas.fill_rect(Rect2i((cobble % cols) * size, (cobble / cols) * size, size, size), Color.YELLOW)
        renderer.material.set_shader_parameter("ground", ImageTexture.create_from_image(atlas))
        renderer.material.set_shader_parameter("grass_ranks", 0)
        for i in 4:
            await RenderingServer.frame_post_draw
        var shot: Image = viewport.get_texture().get_image()
        # The face is drawn unshaded, so it is the exact colour. The water
        # fades toward the atlas's untouched shallow-water fill, so anything
        # neither land nor face is water.
        var land := [Color.GREEN, Color.YELLOW]
        var face := [Color.RED, Color.BLUE]
        var bare := 0
        var hanging := 0
        var faces := 0
        for y in range(64, 160):
            for x in range(64, 160):
                var colour := shot.get_pixel(x, y)
                var is_face: bool = colour in face
                var is_land: bool = not is_face and _hue(colour) in land
                var above := shot.get_pixel(x, y - 1)
                if not is_face and not is_land and not (above in face) and _hue(above) in land:
                    bare += 1
                if is_face:
                    faces += 1
                    var up := y - 1
                    while shot.get_pixel(x, up) in face:
                        up -= 1
                    if not _hue(shot.get_pixel(x, up)) in land:
                        hanging += 1
        _check("water at corner %d: no water pixel right under land without a face (%d)" % [water, bare], bare, 0)
        _check("water at corner %d: every face hangs from land (%d)" % [water, hanging], hanging, 0)
        _check("water at corner %d: there is a shore to check" % water, faces > 0, true)
        viewport.queue_free()
        await process_frame
    _done()


## The flat colour a shaded pixel was drawn from: each channel near its
## largest counts as full, the rest as none.
func _hue(colour: Color) -> Color:
    var top: float = maxf(colour.r, maxf(colour.g, colour.b))
    if top < 0.2:
        return Color.BLACK
    return Color(1.0 if colour.r > top * 0.8 else 0.0, 1.0 if colour.g > top * 0.8 else 0.0, 1.0 if colour.b > top * 0.8 else 0.0)


## Flat colours for a shore test: grass green, deep water grey, the bank face
## red with a blue wet line; no wobble, no glints.
func _flat_shore_colours(renderer: Node2D) -> void:
    var size: int = _pack.TEXTURE_PX
    var cols: int = _pack.ATLAS_COLS
    var atlas := Image.create(cols * size, 2 * size, false, Image.FORMAT_RGB8)
    atlas.fill(Color(0.5, 0.2, 0.2))
    for pair in [[_rank(2), Color.GREEN], [_rank(6), Color(0.5, 0.5, 0.5)]]:
        var r: int = pair[0]
        atlas.fill_rect(Rect2i((r % cols) * size, (r / cols) * size, size, size), pair[1])
    var rows: int = _pack.BANK_ROWS
    var banks := Image.create(size, rows * _pack.BANK_BANDS.size(), false, Image.FORMAT_RGB8)
    banks.fill(Color.RED)
    for band in _pack.BANK_BANDS.size():
        banks.fill_rect(Rect2i(0, band * rows + rows - 1, size, 1), Color.BLUE)
    var material: ShaderMaterial = renderer.material
    material.set_shader_parameter("ground", ImageTexture.create_from_image(atlas))
    material.set_shader_parameter("banks", ImageTexture.create_from_image(banks))
    material.set_shader_parameter("edge_wobble", 0.0)
    material.set_shader_parameter("sparkle_ranks", 0)


func _all_red(shot: Image, x: int, from_y: int, to_y: int) -> bool:
    for y in range(from_y, to_y):
        if shot.get_pixel(x, y) != Color.RED:
            return false
    return true
