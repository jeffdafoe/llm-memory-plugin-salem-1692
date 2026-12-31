extends Node2D
## The dark over the parts of the village where the player's character has not been
## (LLM-1693). It opens as he walks and stays open.
##
## The engine keeps the record of what he has seen (engine/sim/seen_ground.go) and
## gives it once, when the page has a login or has lost the connection. After that
## this node opens the dark by itself, by the same rule (in_sight), from where he is
## drawn. The server sends the whole village to every page, so this only covers it.
##
## Two things are kept for each tile. _seen is the ground that he has seen, as in the
## engine's record. _open is where there is no dark: that ground, and the whole
## picture of each building of which he has seen a part, so that no house is cut in
## two. Whoever wants to know if the player sees a place asks is_dark.

const DarkShader := preload("res://scripts/seen_ground.gdshader")
const VillageEdge := preload("res://scripts/village_edge.gd")

const TILE := 32.0
## Over everything that is drawn in the village, also the fog and the end of the woods
## (12). Speech bubbles are far above it, and are hidden one by one.
const DARK_Z := 13
## The dark is drawn in squares of this many tiles, and only where there is some.
const BLOCK := 16
## Tiles past the map that are drawn too, for a view of the whole village.
const PAST := 400
## How long a tile takes to open.
const OPENING_SECONDS := 0.6
## Open tiles round the picture of a building, or the soft edge of the dark would lie
## on it. Without the corners, or the house would stand in a square of light.
const ROUND_A_BUILDING := 2
const NOWHERE := Vector2i(1 << 30, 0)

var world: Node2D = null
## How far he sees, in tiles. The engine says it with the record.
var sight := 11

var _first := Vector2i.ZERO
var _w := 0
var _h := 0
var _seen := PackedByteArray()
var _open := PackedByteArray()
## What the shader reads, 0 to 255: _open, and between the two while a tile opens.
var _shown := PackedByteArray()
var _opening := {}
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
var _editing := false
var _on := false
var _image: Image = null
var _texture: ImageTexture = null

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

## The land of the village: where its first tile is, and its size.
func set_land(first: Vector2i, w: int, h: int) -> void:
    if first == _first and w == _w and h == _h:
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
    _begin_again()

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
    _open = _seen.duplicate()
    queue_redraw()
    if _open.is_empty():
        return
    _shown.resize(_open.size())
    @warning_ignore("integer_division")
    _blocks_w = (_w + BLOCK - 1) / BLOCK
    @warning_ignore("integer_division")
    _dark_in_block.resize(_blocks_w * ((_h + BLOCK - 1) / BLOCK))
    _dark_in_block.fill(0)
    for i in _open.size():
        if _open[i] != 0:
            _shown[i] = 255
        else:
            _shown[i] = 0
            _dark_in_block[_block_of(i)] += 1
    _image = Image.create_from_data(_w, _h, false, Image.FORMAT_R8, _shown)
    _texture = ImageTexture.create_from_image(_image)
    material.set_shader_parameter("open", _texture)
    material.set_shader_parameter("grid", Vector2(_w, _h))
    material.set_shader_parameter("first", Vector2(_first))

func _block_of(i: int) -> int:
    @warning_ignore("integer_division")
    return (i / _w) / BLOCK * _blocks_w + (i % _w) / BLOCK

## A building was placed: what is to open is looked up again.
func building_placed() -> void:
    _buildings_known = false

## One was moved or is gone. Where it stood it is as dark as the ground there.
func building_moved() -> void:
    _begin_again()

## Each frame, after the walks (world.gd).
func tick(delta: float) -> void:
    if not _on or _open.is_empty():
        return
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
                _open_tile(i)
                something_new = true
    if something_new:
        _open_seen_buildings()

func _open_tile(i: int, at_once := false) -> void:
    if _open[i] != 0:
        return
    _open[i] = 1
    if at_once:
        _shown[i] = 254 # and the rest in the next frame, with the others
    _opening[i] = true
    var block := _block_of(i)
    _dark_in_block[block] -= 1
    if _dark_in_block[block] == 0:
        _redraw_after = true # when its last tile is quite open

func _open_further(delta: float) -> void:
    if _opening.is_empty():
        return
    var more := ceili(255.0 * delta / OPENING_SECONDS)
    for i: int in _opening.keys():
        var light := _shown[i] + more
        if light >= 255:
            light = 255
            _opening.erase(i)
        _shown[i] = light
    _image.set_data(_w, _h, false, Image.FORMAT_R8, _shown)
    _texture.update(_image)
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

func _open_seen_buildings(at_once := false) -> void:
    var land := Rect2i(_first, Vector2i(_w, _h))
    var dark_still: Array[Dictionary] = []
    for building in _dark_buildings:
        if not _any_seen(building["part"].intersection(land)):
            dark_still.append(building)
            continue
        var whole: Rect2i = building["whole"]
        var open := whole.grow(ROUND_A_BUILDING).intersection(land)
        for y in range(open.position.y, open.end.y):
            for x in range(open.position.x, open.end.x):
                var tile := Vector2i(x, y)
                if in_sight(tile.clamp(whole.position, whole.end - Vector2i.ONE), tile, ROUND_A_BUILDING):
                    _open_tile((y - _first.y) * _w + x - _first.x, at_once)
    _dark_buildings = dark_still

func _any_seen(tiles: Rect2i) -> bool:
    for y in range(tiles.position.y, tiles.end.y):
        for x in range(tiles.position.x, tiles.end.x):
            if _seen[(y - _first.y) * _w + x - _first.x] != 0:
                return true
    return false

## The colour of the dark that the woods round the village end in, so that the two are
## one, with the tint of the hour.
func _show_colour() -> void:
    var end: Color = VillageEdge.DARK[world.village_edge.look if world.village_edge != null else "summer"]["end"]
    var tint: Color = world.canvas_modulate.color if world.canvas_modulate != null else Color.WHITE
    var colour := Color(end.r * tint.r, end.g * tint.g, end.b * tint.b)
    if material.get_shader_parameter("colour") != colour:
        material.set_shader_parameter("colour", colour)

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
