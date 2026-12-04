extends SceneTree

## Headless regression harness for LLM-1191 — a duck swims under a bridge. On
## the water at a bridge it draws below the deck and above the terrain, with its
## ripple on its own layer; clear of the bridge, or on land beside it, it sorts
## with the villagers.
##
## Run headless (CI and local):
##   godot --headless --path client --import
##   godot --headless --path client --script res://tests/duck_bridge_test.gd
## Exits 0 when every check passes, 1 if any check fails.

# world.gd on the tree without its start-up (the village fetch).
const QUIET_WORLD := """extends "res://scripts/world.gd"
func _ready() -> void:
    pass
func _process(_delta: float) -> void:
    pass
"""
const TILE := 32
const BRIDGE_Z := 1
const SIDE := 12
# The stream is column 5; the bridge crosses it on rows 5 and 6.
const STREAM_X := 5
const BRIDGE_ROWS := [5, 6]

var _failures := 0
var _checks := 0
var _finished := false


func _initialize() -> void:
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _run() -> void:
    _test_layers()
    _check("ran to completion", _finished)
    print("\n[duck_bridge_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[duck_bridge_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, ok: bool) -> void:
    _checks += 1
    if not ok:
        _failures += 1
        print("  FAIL: ", label)


func _solid(w: int, h: int) -> ImageTexture:
    var img := Image.create(w, h, false, Image.FORMAT_RGBA8)
    img.fill(Color.WHITE)
    return ImageTexture.create_from_image(img)


func _at(x: int, y: int) -> Vector2:
    return Vector2(x, y) * TILE + Vector2(TILE, TILE) / 2.0


func _test_layers() -> void:
    var quiet := GDScript.new()
    quiet.source_code = QUIET_WORLD
    quiet.reload()
    var world: Node2D = quiet.new()
    root.add_child(world)
    var map: Array = []
    for y in SIDE:
        var row: Array = []
        for x in SIDE:
            row.append(5 if x == STREAM_X else 2)
        map.append(row)
    world.map_data = map
    world.map_width = SIDE
    world.map_height = SIDE
    world.pad_x = 0
    world.pad_y = 0

    var catalog: Node = root.get_node("Catalog")
    catalog.assets["test-bridge"] = {"anchor_x": 0.5, "anchor_y": 0.5}
    var bridge := Node2D.new()
    bridge.set_meta("asset_id", "test-bridge")
    bridge.position = Vector2(STREAM_X + 0.5, BRIDGE_ROWS[0] + 1.0) * TILE
    bridge.z_index = BRIDGE_Z
    var deck := Sprite2D.new()
    deck.texture = _solid(5 * TILE, 2 * TILE)
    bridge.add_child(deck)
    bridge.add_to_group(world.BRIDGE_GROUP)
    world.add_child(bridge)

    var duck := Node2D.new()
    duck.set_meta("behaviors", ["waterfowl"])
    duck.z_index = world.OBJECT_Z
    var sprite := AnimatedSprite2D.new()
    sprite.name = "CharacterSprite"
    sprite.centered = false
    sprite.position = Vector2(-16, -28)
    sprite.sprite_frames = SpriteFrames.new()
    for kind in ["swim", "walk"]:
        sprite.sprite_frames.add_animation("south_" + kind)
        sprite.sprite_frames.add_frame("south_" + kind, _solid(32, 32))
    sprite.animation = "south_swim"
    duck.add_child(sprite)
    var ripple := AnimatedSprite2D.new()
    ripple.name = "GroundDecal"
    ripple.sprite_frames = SpriteFrames.new()
    for kind in ["ripple", "shadow"]:
        ripple.sprite_frames.add_animation(kind)
    ripple.z_index = -1
    duck.add_child(ripple)
    world.add_child(duck)

    for row in BRIDGE_ROWS:
        duck.position = _at(STREAM_X, row)
        world.play_npc_animation(duck, "south", "walk")
        _check("under the deck (row %d) the duck draws below it" % row, duck.z_index < BRIDGE_Z)
        _check("under the deck (row %d) the ripple stays above the terrain" % row, duck.z_index + ripple.z_index >= 0)

    duck.position = _at(STREAM_X, 10)
    world.play_npc_animation(duck, "south", "walk")
    _check("clear of the bridge the duck sorts with the villagers", duck.z_index == world.OBJECT_Z)
    _check("clear of the bridge the ripple is back below the duck", ripple.z_index == -1)

    duck.position = _at(STREAM_X + 1, BRIDGE_ROWS[1])
    world.play_npc_animation(duck, "south", "walk")
    _check("on land at the bridge the duck stays above the deck", duck.z_index == world.OBJECT_Z)

    # Moving: the walk tick re-sorts on every step, not only on a turn.
    var start := _at(STREAM_X, 1)
    duck.position = start
    duck.set_meta("facing", "south")
    world.play_npc_animation(duck, "south", "walk")
    duck.set_meta("walking", {"start_pos": start, "started_at_s": 0.0, "speed": float(TILE),
        "path": [_at(STREAM_X, 11)]})
    world._walk_clock_override_s = 4.0
    world._tick_npc_walk(duck)
    _check("a moving duck goes under the deck", duck.z_index < BRIDGE_Z)
    world._walk_clock_override_s = 9.0
    world._tick_npc_walk(duck)
    _check("a moving duck comes out on the other side", duck.z_index == world.OBJECT_Z)
    catalog.assets.erase("test-bridge")
    world.free()
    _finished = true
