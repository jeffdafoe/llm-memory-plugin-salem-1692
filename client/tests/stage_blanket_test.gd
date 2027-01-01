extends "res://tests/interior_panel_test.gd"

## Headless harness for the blanket at the back of the Tavern's stage and the store room
## behind it (LLM-1702), in the real room window on the engine's own plans: the sheets fit,
## the light behind the blanket is the people in the room, it is drawn aside for whoever goes
## through and not for a player the engine will turn away, nothing says that it is a way, and
## the store's one candle lights who is in it.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/stage_blanket_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const StageBlanket := preload("res://scripts/stage_blanket.gd")
const BLANKET := Vector2i(1, 4)


func _run_once() -> void:
    create_timer(100.0).timeout.connect(quit.bind(2))     # a script that does not load must not hang it
    root.size = Vector2i(1280, 720)
    _sid = str(InteriorRooms.ROOMS.keys()[0])
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = _sheets()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    _test_the_sheets()
    _test_the_light_plays()
    _test_lit_by_who_is_there()
    _test_drawn_aside()
    _test_a_player_goes_in()
    _test_nothing_says_it_is_a_way()
    _test_the_tray_on_the_table()
    _test_by_candle()
    _clear_people()
    _panel.free()
    _world.free()
    print("\n[stage_blanket_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


## Somebody in the Tavern, in the room `where` ("" the common room) on `square`.
func _somebody(id: String, where: String, square: Variant) -> Node2D:
    var c := _person(id, _farmer(), _sid)
    _to(c, where, square)
    return c


func _to(c: Node2D, where: String, square: Variant) -> void:
    if where == "":
        c.remove_meta("room")
    else:
        c.set_meta("room", where)
    c.set_meta("room_square", [square.x, square.y])


## Which pictures of the blanket and of its light show.
func _shown() -> Array:
    var out: Array = []
    for layers in [_panel._blanket._cloth, _panel._blanket._light]:
        out.append(range(layers.size()).filter(func(i): return layers[i].visible))
    return out


func _test_the_sheets() -> void:
    var entry: Dictionary = InteriorRooms.ROOMS[_sid]["blanket"]
    var cloth: Texture2D = load(entry["sheet"])
    var light: Texture2D = load(entry["light"])
    _check("the cloth is whole frames", cloth.get_width() % StageBlanket.FRAMES, 0)
    _check("its light is whole frames", light.get_width() % StageBlanket.LIGHT_FRAMES, 0)
    _check("the cloth ends where the stage begins", entry["at"].y + cloth.get_height() / 2.0, entry["light_at"].y)
    var store: Dictionary = InteriorRooms.ROOMS["tavern_store"]
    for key in ["sheet", "pieces_sheet"]:
        _check("the store's %s fits it" % key, Vector2i((load(store[key]) as Texture2D).get_size()), store["size"] * 2)


func _test_the_light_plays() -> void:
    var glow: Array = range(400).map(func(i): return StageBlanket.swell(i * 0.01))
    _check("under the cloth it swells a little, and is never out", glow.min() > 0.79 and glow.max() <= 1.0 and glow.max() - glow.min() > 0.1, true)
    var high: Array = range(770).map(func(i): return StageBlanket.flame(i * 0.01))
    _check("the candle ducks and flares", [high.min() < -0.05, high.max() > 0.75], [true, true])
    _check("and goes round without a jump", absf(StageBlanket.flame(0.0) - StageBlanket.flame(StageBlanket.PLAY - 0.01)) < 0.1, true)


func _test_lit_by_who_is_there() -> void:
    _clear_people()
    var guest := _somebody("guest", "", Vector2i(10, 5))
    _panel.open(_sid)
    _panel.refresh()
    _check("nobody behind it: dark, and shut", _shown(), [[StageBlanket.SHUT], []])
    _to(guest, "hall", Vector2i(5, 3))
    _panel.refresh()
    _check("somebody upstairs: dark", _shown(), [[StageBlanket.SHUT], []])
    _to(guest, "store", Vector2i(4, 4))
    _panel.refresh()
    _panel._shut_doors(5.0)
    _check("somebody behind it: light under it", _shown(), [[StageBlanket.SHUT, StageBlanket.LIT], [StageBlanket.FROM_UNDER]])
    guest.set_meta("actor_kind", "pc")
    _panel.refresh()
    _check("a player alone in there: dark", _shown(), [[StageBlanket.SHUT], []])
    guest.set_meta("actor_kind", "npc")
    guest.set_meta("inside_structure_id", INN)
    _panel.refresh()
    _check("in a room of that name in another house: dark", _shown(), [[StageBlanket.SHUT], []])
    _panel.close()


func _test_drawn_aside() -> void:
    _clear_people()
    var guest := _somebody("guest", "", BLANKET)
    _panel.open(_sid)
    _panel.refresh()
    var at: Vector2 = _panel._holder("guest").position
    _to(guest, "store", Vector2i(1, 6))
    _panel.refresh()
    var open := [[StageBlanket.OPEN, StageBlanket.HIGH, StageBlanket.DARK], [StageBlanket.FROM_DOORWAY, StageBlanket.FROM_HIGH]]
    _check("gone in: it is drawn aside, and the candle is seen to burn", _shown(), open)
    var ghost: Node2D = _panel._leaving("guest")
    _check("through the doorway behind it", ghost.get_meta("route_left"), [at, _panel._past_door("store")])
    _walk_with_flap(ghost)
    _panel._shut_doors(0.01)
    _check("only what the doorway shows", ghost.get_node(_panel.DOOR_CUT).size.x <= _panel.room["blanket"]["opening"].size.x, true)
    _panel._shut_doors(_panel.DOORWAY_HOLD + 0.01)
    _panel._shut_doors(0.01)
    _check("it falls shut over them, with the light behind it", [ghost.is_queued_for_deletion(), _shown()],
        [true, [[StageBlanket.SHUT, StageBlanket.LIT], [StageBlanket.FROM_UNDER]]])
    ghost.free()
    _to(guest, "", BLANKET)
    _panel.refresh()
    _check("come out, nobody left: drawn aside on the dark", _shown(), [[StageBlanket.OPEN, StageBlanket.HIGH, StageBlanket.DARK].filter(
        func(i): return i != StageBlanket.HIGH), []])
    _check("out of the doorway", _panel._holder("guest").position, _panel._past_door("store"))
    _all_through()
    _panel._shut_doors(5.0)
    _check("and shut", _shown(), [[StageBlanket.SHUT], []])
    _panel.close()


func _test_a_player_goes_in() -> void:
    _clear_people()
    _somebody("pc", "", BLANKET)
    _panel.open(_sid)
    _panel.refresh()
    var went: Array = []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    # [may go in, somebody is there] -> it opens first. The engine is asked each time, and
    # its answer is the line they read.
    for c in [[false, false, false], [true, false, false], [false, true, false], [true, true, true]]:
        went.clear()
        _panel.behind_blanket = c[0]
        if c[1] and not _world.placed_npcs.has("guest"):
            _somebody("guest", "store", Vector2i(4, 4))
        elif not c[1] and _world.placed_npcs.has("guest"):
            _world.placed_npcs["guest"].free()
            _world.placed_npcs.erase("guest")
        _panel.refresh()
        _panel._walk_there_then(BLANKET, "store")
        _check("may %s, lit %s: drawn aside" % [c[0], c[1]], _panel._blanket._aside, c[2])
        _check("may %s, lit %s: asked" % [c[0], c[1]], went, [] if c[2] else ["store"])
        _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
        _check("may %s, lit %s: asked once" % [c[0], c[1]], went, ["store"])
        _panel._shut_doors(5.0)
    _somebody("other", "store", Vector2i(6, 4)).set_meta("actor_kind", "pc")
    went.clear()
    _panel.refresh()
    _panel._walk_there_then(BLANKET, "store")
    _check("another player is in there: asked, and not drawn aside", [went, _panel._blanket._aside], [["store"], false])
    _panel.room_tapped.disconnect(on_way)
    _panel.close()


func _test_nothing_says_it_is_a_way() -> void:
    _panel.open(_sid)
    _check("the cloth is the way", InteriorRooms.way_at(_panel.room, Vector2(14, 30)), "store")
    _check("the lantern beside it is not", InteriorRooms.way_at(_panel.room, Vector2(35, 30)), "")
    _check("the fiddler's place is not", InteriorRooms.way_at(_panel.room, Vector2(12, 66)), "")
    _check("it has no tag", _panel.way_label("store", ""), "")
    _check("out of the store", _panel.way_label("common", "store"), "Back to the Tavern")
    _panel.close()


## The game on the table in the store: there while somebody of the village is, and played from a
## seat at it.
func _test_the_tray_on_the_table() -> void:
    _clear_people()
    var guest := _somebody("guest", "store", Vector2i(4, 4))
    _somebody("pc", "store", Vector2i(1, 6))
    _world.placed_npcs["pc"].set_meta("actor_kind", "pc")
    _panel.open(_sid, "store")
    _panel.refresh()
    var sat := [0]
    var walked := []
    var on_sat := func(): sat[0] += 1
    var on_walk := func(to: Vector2i): walked.append(to)
    _panel.tray_tapped.connect(on_sat)
    _panel.floor_tapped.connect(on_walk)
    var table: Vector2 = (_panel.room["tray"]["tap"] as Rect2).get_center()
    _check("it lies there", [_panel._tray.visible, _panel._at_tray(table)], [true, true])
    _check("and is no larger than its picture", _panel._tray.texture.get_size(), Vector2(_panel.room["tray"]["w"], _panel.room["tray"]["h"]) * 2.0)
    _panel._walk_there_then(_panel._tray_seat(), _panel.TRAY)
    _check("first they walk to the seat across from him", [walked, sat[0]], [[Vector2i(6, 4)], 0])
    _panel._go_now()
    _check("then they sit at it", sat[0], 1)
    _somebody("other", "store", Vector2i(6, 4))
    _panel.refresh()
    _check("that seat taken, the near one", _panel._tray_seat(), Vector2i(5, 5))
    for who in ["guest", "other"]:
        _world.placed_npcs[who].set_meta("actor_kind", "pc")
    _panel.refresh()
    _check("with him it is gone", [_panel._tray.visible, _panel._at_tray(table)], [false, false])
    _panel._after_walk = {"to": _panel.TRAY}
    _panel._go_now()
    _check("gone while they walked: no game", sat[0], 1)
    _panel.tray_tapped.disconnect(on_sat)
    _panel.floor_tapped.disconnect(on_walk)
    _panel.close()


func _test_by_candle() -> void:
    _clear_people()
    var guest := _somebody("guest", "store", Vector2i(4, 4))
    _panel.open(_sid, "store")
    _panel.refresh()
    _check("the store opens, with its way back", [str(_panel.room["title"]), InteriorRooms.way_at(_panel.room, Vector2(26, 95))], ["Behind the blanket", "common"])
    _all_through()
    _panel._by_candle()
    var near: float = _panel._sprite_of(_panel._holder("guest")).modulate.g
    _to(guest, "store", Vector2i(0, 2))
    _panel.refresh()
    _all_through()
    _panel._by_candle()
    var far: float = _panel._sprite_of(_panel._holder("guest")).modulate.g
    _check("bright at the table, dim in the corner", near > 0.8 and far < near * 0.7, true)
    guest.set_meta("dormant", "resting")
    _panel._signature = ""
    _panel.refresh()
    _all_through()
    _panel._by_candle()
    var resting: Color = _panel._sprite_of(_panel._holder("guest")).modulate
    _check("resting there: dimmer still", resting.g < far * (_panel.RESTING_DIM.g + 0.1), true)
    guest.remove_meta("dormant")
    _to(guest, "", Vector2i(10, 5))
    _panel.open(_sid)
    _panel.refresh()
    _panel._by_candle()
    _check("in the Tavern's own light again", _panel._sprite_of(_panel._holder("guest")).modulate, Color.WHITE)
    _panel.close()
