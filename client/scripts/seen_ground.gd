extends Node2D
## The dark over the parts of the village where the player's character has not been
## (LLM-1693). It opens as he walks and stays open.
##
## The engine keeps the record of what he has seen (engine/sim/seen_ground.go) and
## gives it once, when the page has a login or has lost the connection. After that
## this node opens the dark by itself, by the same rule (in_sight), from where he is
## drawn. The server sends the whole village to every page, so this only covers it: with
## the bare land, very dark and without colour, and none of what stands on it.
##
## The village opens in big patches (LLM-1698): one of which he has seen a tile opens whole.
## So the middle of a lake opens too, and the ground up to the woods at the end.
##
## Three things are kept for each tile. _seen is the ground that he has seen, as in the
## engine's record. _lit is the patches of that ground, and the whole picture of each building
## of which a part is in them, with some ground round it, so that no house is cut in two. _open is
## where there is no dark: _lit, and the narrow gaps in it. Whoever wants to know if the
## player sees a place asks is_dark.

const DarkShader := preload("res://scripts/seen_ground.gdshader")
const VillageEdge := preload("res://scripts/village_edge.gd")
const Terrain := preload("res://scripts/terrain.gd")

const TILE := 32.0
## Over everything that is drawn in the village, also the fog and the end of the woods
## (12). Speech bubbles are far above it, and are hidden one by one.
const DARK_Z := 13
## The dark is drawn in squares of this many tiles, and only where there is some. It
## fades into the squares beside it, so this is more than the reach of the fade.
const BLOCK := 16
## The shader reads the light over many tiles from a picture with a texel for so many
## tiles each way (CELL in seen_ground.gdshader).
const CELL := 3
## How light the land is in the dark. Snow is so light itself that it needs less.
const LAND_LIGHT := 0.30
const LAND_LIGHT_ON_SNOW := 0.16
## The red, green and blue of the land in its grey: a red glass makes grass dark, and earth
## and stone light. Where the grass is yellow it has as much red as the earth, and only
## its green tells them apart.
const GLASS := Vector3(0.9, 0.1, 0.0)
const GLASS_ON_YELLOW_GRASS := Vector3(1.9, -1.35, 0.3)
## What terrain_renderer.gd tells its shader and this one needs too, for the same land.
const LAND_PARAMETERS := ["ranks", "ground", "edge_noise", "map_size", "pad", "tile_px", "texture_px",
    "atlas_cols", "edge_wobble", "grass_ranks", "water_ranks", "road_ranks"]
## Tiles past the map that are drawn too, for a view of the whole village.
const PAST := 400
## How long a tile takes to open.
const OPENING_SECONDS := 0.6
## Open tiles round the picture of a building, or the soft edge of the dark would lie
## on it. Without the corners, or the house would stand in a square of light.
const ROUND_A_BUILDING := 4
## A strip of dark ground as narrow as this, with open ground on both sides, is open too.
## Else it would stand there like a dark finger, between the light round two houses.
const GAP := 4
## About how many tiles a patch is wide and high.
const PATCH := 20
## The land in the dark is lightest beside the open ground, and gets darker over so many tiles.
const GLIMPSE_TILES := 45
const NOWHERE := Vector2i(1 << 30, 0)

var world: Node2D = null
## How far he sees, in tiles. The engine says it with the record.
var sight := 18
## PATCH. A test makes it 1, to look at single tiles.
var patch_size := PATCH

var _first := Vector2i.ZERO
var _w := 0
var _h := 0
var _seen := PackedByteArray()
## The patch of each tile, the tiles of each patch, and the patches that are open.
var _patch_of := PackedInt32Array()
var _patches := {}
var _open_patches := {}
var _lit := PackedByteArray()
var _open := PackedByteArray()
## From 0 to 255: _open, and between the two while a tile opens. The wide picture has its sums.
var _shown := PackedByteArray()
var _opening := {}
## The tiles round which there can be new gaps.
var _new_lit := Rect2i()
## For the wide picture: the sum of _shown, the thick woods and the tiles of each texel.
var _light_in_cell := PackedInt32Array()
var _woods_in_cell := PackedInt32Array()
var _tiles_in_cell := PackedInt32Array()
## For each texel how far it is to the nearest one with open ground, in tenths of a tile, and
## the light that it has from there. Then the texels that have to tell it to their neighbours.
var _away := PackedInt32Array()
var _glimpse := PackedByteArray()
var _nearer: Array[int] = []
var _cells_w := 0
var _wide: Image = null
var _wide_texture: ImageTexture = null
var _dark_in_block := PackedInt32Array()
var _blocks_w := 0
var _redraw_after := false

## The engine's record while the page does not have its land yet: first, w, h, bits.
var _record := {}
## Whether his character opens the dark: from a login on, until it is over or the engine
## says that he has no character here.
var _looking := false
## The tiles that he has seen since the engine was asked. Its answer can be from before.
var _since_asked: Array[Vector2i] = []
var _looked_from := NOWHERE
## The buildings that are still dark: the tiles of which the picture covers the middle
## ("part") and all that it touches ("whole").
var _dark_buildings: Array[Dictionary] = []
var _buildings_known := false
var _buildings_changed := false
## 255 for each tile of a building that is still dark. The soft edge of the dark would let
## a small one shimmer through.
var _hidden: Image = null
var _hidden_texture: ImageTexture = null
var _editing := false
var _on := false

func _init() -> void:
    z_index = DARK_Z
    visible = false
    material = ShaderMaterial.new()
    material.shader = DarkShader

## The rule of sim.InSight in the engine. A change here is a change there too.
static func in_sight(from: Vector2i, tile: Vector2i, how_far: int) -> bool:
    var d := tile - from
    return d.x * d.x + d.y * d.y <= how_far * how_far + how_far

## The engine is asked for the record, and from now on it is dark where he has not been.
## Before a login there is nobody who could have seen anything, and the login screen has
## the village behind it.
func begin() -> void:
    _on = true
    _looking = true
    _since_asked.clear()
    visible = not _editing

## In the editor the whole village can be seen.
func set_editing(editing: bool) -> void:
    _editing = editing
    visible = _on and not _editing

## Whether the player cannot see a place, in world pixels.
func is_dark(at: Vector2) -> bool:
    if not visible or _open.is_empty():
        return false
    return _open[_nearest(Vector2i((at / TILE).floor()))] == 0

## The place of a tile among the bytes; past the map that of the nearest one.
func _nearest(tile: Vector2i) -> int:
    var on_map := (tile - _first).clamp(Vector2i.ZERO, Vector2i(_w - 1, _h - 1))
    return on_map.y * _w + on_map.x

## The land of the village: where its first tile is, its size, and the terrain of each
## tile (world.map_data).
func set_land(first: Vector2i, w: int, h: int, land: Array = []) -> void:
    if first == _first and w == _w and h == _h:
        _count_woods(land)
        if not _open.is_empty():
            _show_wide()
        return
    var was := {"first": _first, "w": _w, "h": _h, "seen": _seen}
    _first = first
    _w = w
    _h = h
    _seen = PackedByteArray()
    _seen.resize(_w * _h)
    if not was["seen"].is_empty():
        _copy(was["first"], was["w"], was["h"], func(i: int) -> bool: return was["seen"][i] != 0)
    if not _record.is_empty() and _is_of_this_land():
        _lay_record()
    @warning_ignore("integer_division")
    _cells_w = (_w + CELL - 1) / CELL
    @warning_ignore("integer_division")
    _tiles_in_cell.resize(_cells_w * ((_h + CELL - 1) / CELL))
    _tiles_in_cell.fill(0)
    for i in _w * _h:
        _tiles_in_cell[_cell_of(i)] += 1
    _count_woods(land)
    _make_patches()
    _begin_again()

## The thick woods are only dark: there is no land to be seen in them.
func _count_woods(land: Array) -> void:
    _woods_in_cell.resize(_tiles_in_cell.size())
    _woods_in_cell.fill(0)
    for y in mini(land.size(), _h):
        var row: Array = land[y]
        for x in mini(row.size(), _w):
            if row[x] == Terrain.THICK_WOODS:
                _woods_in_cell[_cell_of(y * _w + x)] += 1

## Cut the land into patches: the bricks of a wall with bent joints, for straight ones could be
## seen. They have their places by the numbers of the tiles, so they stay when the land grows.
func _make_patches() -> void:
    _patches.clear()
    _patch_of.resize(_w * _h)
    var bend := func(at: int) -> int:
        return roundi(patch_size * (0.16 * sin(at * 4.1 / patch_size) + 0.09 * sin(at * 9.7 / patch_size)))
    var down := PackedInt32Array()
    for x in _w:
        down.append(bend.call(_first.x + x))
    for y in _h:
        var right: int = bend.call(_first.y + y + 1000)
        for x in _w:
            var row := floori(float(_first.y + y + down[x]) / patch_size)
            @warning_ignore("integer_division")
            var column := floori(float(_first.x + x + right + (row & 1) * (patch_size / 2)) / patch_size)
            var patch := row * 65536 + column
            _patch_of[y * _w + x] = patch
            if not _patches.has(patch):
                _patches[patch] = []
            _patches[patch].append(y * _w + x)

func _cell_of(i: int) -> int:
    @warning_ignore("integer_division")
    return (i / _w) / CELL * _cells_w + (i % _w) / CELL

func _set_away(cell: int, away: int) -> void:
    _away[cell] = away
    var near := 1.0 - away / (GLIMPSE_TILES * 10.0)
    _glimpse[cell] = roundi(255.0 * near * near)
    _nearer.append(cell)

## Tell the neighbours how near the open ground is now, and they theirs.
func _spread_nearness() -> void:
    if _nearer.is_empty():
        return
    @warning_ignore("integer_division")
    var cells_h := _away.size() / _cells_w
    var n := 0
    while n < _nearer.size():
        var cell := _nearer[n]
        n += 1
        var cx := cell % _cells_w
        @warning_ignore("integer_division")
        var cy := cell / _cells_w
        for y in range(maxi(cy - 1, 0), mini(cy + 2, cells_h)):
            for x in range(maxi(cx - 1, 0), mini(cx + 2, _cells_w)):
                var away := _away[cell] + CELL * (10 if x == cx or y == cy else 14)
                if away < _away[y * _cells_w + x]:
                    _set_away(y * _cells_w + x, away)
    _nearer.clear()

## Give the shader the wide picture anew. It is small, a ninth of the village.
func _show_wide() -> void:
    _spread_nearness()
    var bytes := PackedByteArray()
    bytes.resize(_tiles_in_cell.size() * 3)
    for cell in _tiles_in_cell.size():
        @warning_ignore("integer_division")
        bytes[cell * 3] = _light_in_cell[cell] / _tiles_in_cell[cell]
        @warning_ignore("integer_division")
        bytes[cell * 3 + 1] = 255 * _woods_in_cell[cell] / _tiles_in_cell[cell]
        bytes[cell * 3 + 2] = _glimpse[cell]
    @warning_ignore("integer_division")
    var size := Vector2i(_cells_w, _tiles_in_cell.size() / _cells_w)
    _wide = Image.create_from_data(size.x, size.y, false, Image.FORMAT_RGB8, bytes)
    if _wide_texture == null or Vector2i(_wide_texture.get_size()) != size:
        _wide_texture = ImageTexture.create_from_image(_wide)
        material.set_shader_parameter("wide", _wide_texture)
    else:
        _wide_texture.update(_wide)

## Take the engine's record, the answer of GET /api/village/pc/seen, in the place of what
## was seen before. False for an answer that is none; then nothing changes.
func take_record(answer: Dictionary) -> bool:
    for field in ["first_x", "first_y", "map_w", "map_h", "sight"]:
        var number = answer.get(field)
        if not (number is float or number is int) or absf(number) > 100000.0 or number != int(number):
            return false
    var w := int(answer["map_w"])
    var h := int(answer["map_h"])
    if w < 1 or h < 1 or w > 4096 or h > 4096 or int(answer["sight"]) < 1 or not answer.get("seen") is String:
        return false
    var bits := Marshalls.base64_to_raw(answer["seen"])
    if bits.size() != (w * h + 7) >> 3:
        return false
    _record = {"first": Vector2i(int(answer["first_x"]), int(answer["first_y"])), "w": w, "h": h, "bits": bits}
    sight = mini(int(answer["sight"]), 64)
    _seen.fill(0)
    if not _seen.is_empty():
        _lay_record()
        for tile in _since_asked:
            if Rect2i(_first, Vector2i(_w, _h)).has_point(tile):
                _seen[_nearest(tile)] = 1
    _begin_again()
    return true

## Nobody has seen anything: a player without a character here, or another login.
func forget() -> void:
    _looking = false
    _since_asked.clear()
    _record = {}
    _seen.fill(0)
    _begin_again()

func _is_of_this_land() -> bool:
    return _record["first"] == _first and _record["w"] == _w and _record["h"] == _h

## The record goes on the land that is here. Once it is on its own land it is used up: if
## some of that land goes and comes again, it is new to him, as for the engine.
func _lay_record() -> void:
    var bits: PackedByteArray = _record["bits"]
    _copy(_record["first"], _record["w"], _record["h"], func(i: int) -> bool: return bits[i >> 3] & (1 << (i & 7)) != 0)
    if _is_of_this_land():
        _record = {}

## Mark as seen what another area has as seen. has gets a tile's place in that area.
func _copy(first: Vector2i, w: int, h: int, has: Callable) -> void:
    var both := Rect2i(first, Vector2i(w, h)).intersection(Rect2i(_first, Vector2i(_w, _h)))
    for y in range(both.position.y, both.end.y):
        for x in range(both.position.x, both.end.x):
            if has.call((y - first.y) * w + x - first.x):
                _seen[(y - _first.y) * _w + x - _first.x] = 1

## Everything that follows from _seen, at once and without a tile opening slowly.
func _begin_again() -> void:
    _looked_from = NOWHERE
    _buildings_known = false
    _opening.clear()
    _redraw_after = false
    _open_patches.clear()
    _lit = PackedByteArray()
    _lit.resize(_seen.size())
    for i in _seen.size():
        if _seen[i] != 0 and not _open_patches.has(_patch_of[i]):
            _open_patches[_patch_of[i]] = true
            for other: int in _patches[_patch_of[i]]:
                _lit[other] = 1
    _open = _lit.duplicate()
    _new_lit = Rect2i(_first, Vector2i(_w, _h))
    queue_redraw()
    if _open.is_empty():
        return
    _shown.resize(_open.size())
    @warning_ignore("integer_division")
    _blocks_w = (_w + BLOCK - 1) / BLOCK
    @warning_ignore("integer_division")
    _dark_in_block.resize(_blocks_w * ((_h + BLOCK - 1) / BLOCK))
    _dark_in_block.fill(0)
    _light_in_cell.resize(_tiles_in_cell.size())
    _light_in_cell.fill(0)
    _away.resize(_tiles_in_cell.size())
    _away.fill(GLIMPSE_TILES * 10)
    _glimpse.resize(_tiles_in_cell.size())
    _glimpse.fill(0)
    _nearer.clear()
    for i in _open.size():
        if _open[i] != 0:
            if _away[_cell_of(i)] != 0:
                _set_away(_cell_of(i), 0)
            _shown[i] = 255
            _light_in_cell[_cell_of(i)] += 255
        else:
            _shown[i] = 0
            _dark_in_block[_block_of(i)] += 1
    material.set_shader_parameter("grid", Vector2(_w, _h))
    material.set_shader_parameter("first", Vector2(_first))
    _show_wide()

func _block_of(i: int) -> int:
    @warning_ignore("integer_division")
    return (i / _w) / BLOCK * _blocks_w + (i % _w) / BLOCK

## A building was placed, moved or taken away. The light on the ground is worked out anew
## from what he has seen: where one stood it is as dark as the ground there.
func buildings_changed() -> void:
    _buildings_changed = true

## Each frame, after the walks (world.gd).
func tick(delta: float) -> void:
    if not _on or _open.is_empty():
        return
    if _buildings_changed:
        _buildings_changed = false
        _begin_again()
    if not _buildings_known:
        _buildings_known = true
        _find_dark_buildings()
        _open_seen_buildings(true)
    var me: Node2D = world.placed_npcs.get(world.pc_actor_id, null)
    if _looking and me != null and is_instance_valid(me):
        var tile := Vector2i((me.position / TILE).floor())
        if tile != _looked_from:
            _looked_from = tile
            look_from(tile)
    _open_further(delta)
    _show_colour()
    for id in world.placed_npcs:
        _show_bubble(world.placed_npcs[id])

## He looks round from a tile.
func look_from(tile: Vector2i) -> void:
    var something_new := false
    for y in range(maxi(tile.y - sight, _first.y), mini(tile.y + sight + 1, _first.y + _h)):
        for x in range(maxi(tile.x - sight, _first.x), mini(tile.x + sight + 1, _first.x + _w)):
            var i := (y - _first.y) * _w + x - _first.x
            if _seen[i] == 0 and in_sight(tile, Vector2i(x, y), sight):
                _seen[i] = 1
                _since_asked.append(Vector2i(x, y))
                if not _open_patches.has(_patch_of[i]):
                    _open_patches[_patch_of[i]] = true
                    something_new = true
                    for other: int in _patches[_patch_of[i]]:
                        _light_tile(_first + Vector2i(other % _w, floori(float(other) / _w)))
    if something_new:
        _open_seen_buildings()

func _light_tile(tile: Vector2i, at_once := false) -> void:
    var i := (tile.y - _first.y) * _w + tile.x - _first.x
    if _lit[i] != 0:
        return
    _lit[i] = 1
    var here := Rect2i(tile, Vector2i.ONE)
    _new_lit = _new_lit.merge(here) if _new_lit.has_area() else here
    _open_tile(i, at_once)

## Open the gaps round what is newly lit, but nothing of a building that is still dark. A
## gap is looked for in _lit and not in _open, so a gap makes no further gap, and it does
## not matter in which order the ground was seen.
func _open_gaps(at_once: bool) -> void:
    var land := Rect2i(_first, Vector2i(_w, _h))
    var area := _new_lit.grow(GAP + 1).intersection(land)
    _new_lit = Rect2i()
    var dark_near := _dark_buildings.filter(func(building: Dictionary) -> bool: return building["whole"].intersects(area))
    for down in [false, true]:
        var along := Vector2i.DOWN if down else Vector2i.RIGHT
        var step := _w if down else 1
        for line in (area.size.x if down else area.size.y):
            var tile: Vector2i = area.position + (Vector2i(line, 0) if down else Vector2i(0, line))
            var i := (tile.y - _first.y) * _w + tile.x - _first.x
            var last_lit := -1
            for n in (area.size.y if down else area.size.x):
                if _lit[i + n * step] == 0:
                    continue
                if last_lit >= 0 and n - last_lit > 1 and n - last_lit <= GAP + 1:
                    for between in range(last_lit + 1, n):
                        var dark := tile + along * between
                        if not dark_near.any(func(building: Dictionary) -> bool: return building["whole"].has_point(dark)):
                            _open_tile(i + between * step, at_once)
                last_lit = n

func _open_tile(i: int, at_once := false) -> void:
    if _open[i] != 0:
        return
    _open[i] = 1
    if _away[_cell_of(i)] != 0:
        _set_away(_cell_of(i), 0)
    if at_once:
        _show(i, 254) # and the rest in the next frame, with the others
    _opening[i] = true
    var block := _block_of(i)
    _dark_in_block[block] -= 1
    if _dark_in_block[block] == 0:
        _redraw_after = true # when its last tile is quite open

func _show(i: int, light: int) -> void:
    _light_in_cell[_cell_of(i)] += light - _shown[i]
    _shown[i] = light

func _open_further(delta: float) -> void:
    if _opening.is_empty():
        return
    var more := ceili(255.0 * delta / OPENING_SECONDS)
    for i: int in _opening.keys():
        var light := _shown[i] + more
        if light >= 255:
            light = 255
            _opening.erase(i)
        _show(i, light)
    _show_wide()
    if _opening.is_empty() and _redraw_after:
        _redraw_after = false
        queue_redraw()

func _find_dark_buildings() -> void:
    _dark_buildings.clear()
    for id in world.placed_objects:
        var node: Node2D = world.placed_objects[id]
        if node == null or not is_instance_valid(node) or not bool(node.get_meta("has_interior", false)):
            continue
        for child in node.get_children():
            if child is Sprite2D or child is AnimatedSprite2D:
                var picture: Rect2 = world.compute_object_hit_rect(node, child)
                if picture.has_area():
                    _dark_buildings.append(_tiles_of(picture))
                break

## The tiles of which a picture covers the middle, and all that it touches.
static func _tiles_of(picture: Rect2) -> Dictionary:
    var from := Vector2i((picture.position / TILE).round())
    var to := Vector2i((picture.end / TILE).round())
    var part := Rect2i(from, (to - from).max(Vector2i.ONE))
    var out := Vector2i((picture.position / TILE).floor())
    var whole := Rect2i(out, Vector2i((picture.end / TILE).ceil()) - out)
    return {"part": part, "whole": whole}

## Whether he has seen a part of a building. When only a sliver of it is on the land,
## its part can be off it.
func _is_seen(building: Dictionary, land: Rect2i) -> bool:
    var part: Rect2i = building["part"].intersection(land)
    return _any_in_open_patch(part if part.has_area() else building["whole"].intersection(land))

func _open_seen_buildings(at_once := false) -> void:
    var land := Rect2i(_first, Vector2i(_w, _h))
    var seen: Array[Dictionary] = []
    var dark_still: Array[Dictionary] = []
    for building in _dark_buildings:
        (seen if _is_seen(building, land) else dark_still).append(building)
    # A house is there or it is not, never a half of it. So one that a seen one's picture
    # lies on is seen with it, and the light round a seen one leaves the others out.
    var n := 0
    while n < seen.size():
        for other in dark_still.duplicate():
            if other["whole"].intersects(seen[n]["whole"]):
                dark_still.erase(other)
                seen.append(other)
        n += 1
    for building in seen:
        var whole: Rect2i = building["whole"]
        var open := whole.grow(ROUND_A_BUILDING).intersection(land)
        var dark_near := dark_still.filter(func(other: Dictionary) -> bool: return other["whole"].intersects(open))
        for y in range(open.position.y, open.end.y):
            for x in range(open.position.x, open.end.x):
                var tile := Vector2i(x, y)
                if whole.has_point(tile) or in_sight(tile.clamp(whole.position, whole.end - Vector2i.ONE), tile, ROUND_A_BUILDING) \
                        and not dark_near.any(func(other: Dictionary) -> bool: return other["whole"].has_point(tile)):
                    _light_tile(tile, at_once)
    _dark_buildings = dark_still
    if at_once or not seen.is_empty():
        _hide_dark_buildings()
    _open_gaps(at_once)

func _hide_dark_buildings() -> void:
    var hidden := PackedByteArray()
    hidden.resize(_open.size())
    for building in _dark_buildings:
        var tiles: Rect2i = building["whole"].intersection(Rect2i(_first, Vector2i(_w, _h)))
        for y in range(tiles.position.y, tiles.end.y):
            var from := (y - _first.y) * _w + tiles.position.x - _first.x
            for i in range(from, from + tiles.size.x):
                hidden[i] = 255
    _hidden = Image.create_from_data(_w, _h, false, Image.FORMAT_R8, hidden)
    if _hidden_texture == null or Vector2i(_hidden_texture.get_size()) != _hidden.get_size():
        _hidden_texture = ImageTexture.create_from_image(_hidden)
        material.set_shader_parameter("hidden", _hidden_texture)
    else:
        _hidden_texture.update(_hidden)

func _any_in_open_patch(tiles: Rect2i) -> bool:
    for y in range(tiles.position.y, tiles.end.y):
        for x in range(tiles.position.x, tiles.end.x):
            if _open_patches.has(_patch_of[(y - _first.y) * _w + x - _first.x]):
                return true
    return false

## The colour of the dark that the woods round the village end in, so that the two are
## one, with the tint of the hour. And the land under it, as it is drawn now.
func _show_colour() -> void:
    var look: String = world.village_edge.look if world.village_edge != null else "summer"
    var end: Color = VillageEdge.DARK[look]["end"]
    var tint: Color = world.canvas_modulate.color if world.canvas_modulate != null else Color.WHITE
    var colour := Color(end.r * tint.r, end.g * tint.g, end.b * tint.b)
    _tell("colour", Vector3(colour.r, colour.g, colour.b))
    _tell("tint", Vector3(tint.r, tint.g, tint.b))
    var ground: ShaderMaterial = world.terrain_renderer.material if world.terrain_renderer != null else null
    if ground == null or ground.get_shader_parameter("ranks") == null:
        _tell("land_light", 0.0)
        return
    for parameter in LAND_PARAMETERS:
        _tell(parameter, ground.get_shader_parameter(parameter))
    _tell("glass", GLASS_ON_YELLOW_GRASS if look in ["autumn", "winter"] else GLASS)
    _tell("land_light", LAND_LIGHT_ON_SNOW if look == "snowy" else LAND_LIGHT)

func _tell(parameter: String, value: Variant) -> void:
    if material.get_shader_parameter(parameter) != value:
        material.set_shader_parameter(parameter, value)

## Nobody sees the words of somebody in the dark. The line goes on, so it is there when
## he comes out.
func _show_bubble(speaker: Node2D) -> void:
    if speaker == null or not is_instance_valid(speaker):
        return
    var bubble: Node2D = speaker.get_node_or_null(NodePath(world.SPEECH_BUBBLE_NODE_NAME))
    if bubble != null:
        bubble.visible = not is_dark(speaker.position)

func _draw() -> void:
    if _open.is_empty():
        return
    for i in _dark_in_block.size():
        if _dark_at_block(i):
            var from := Vector2i(i % _blocks_w, floori(float(i) / _blocks_w)) * BLOCK
            var size := Vector2i(mini(BLOCK, _w - from.x), mini(BLOCK, _h - from.y))
            draw_rect(Rect2(Vector2(_first + from) * TILE, Vector2(size) * TILE), Color.WHITE)
    # And on past the map.
    var land := Rect2(Vector2(_first) * TILE, Vector2(_w, _h) * TILE)
    var on := PAST * TILE
    draw_rect(Rect2(land.position - Vector2(on, on), Vector2(land.size.x + 2.0 * on, on)), Color.WHITE)
    draw_rect(Rect2(land.position.x - on, land.end.y, land.size.x + 2.0 * on, on), Color.WHITE)
    draw_rect(Rect2(land.position.x - on, land.position.y, on, land.size.y), Color.WHITE)
    draw_rect(Rect2(land.end.x, land.position.y, on, land.size.y), Color.WHITE)

## Whether there is dark in a square or in one beside it, from which it fades in here.
func _dark_at_block(i: int) -> bool:
    var bx := i % _blocks_w
    var by := floori(float(i) / _blocks_w)
    for y in range(maxi(by - 1, 0), by + 2):
        for x in range(maxi(bx - 1, 0), mini(bx + 2, _blocks_w)):
            var at := y * _blocks_w + x
            if at < _dark_in_block.size() and _dark_in_block[at] > 0:
                return true
    return false
