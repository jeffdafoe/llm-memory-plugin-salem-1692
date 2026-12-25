extends "res://tests/interior_panel_test.gd"

## Headless harness for the cider mill's room (LLM-1561), in the real room window on the
## engine's own plan: its sheets are packed and fit their entry, the press moves only as
## somebody pulls its bar, its worker's hands go with it, and it stands where it was when
## they stop or when the room is drawn again.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/cider_room_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const MILL_ID := "019d98b1-5e4d-73fa-9fd3-21b119c37965"


func _run_once() -> void:
    create_timer(100.0).timeout.connect(quit.bind(2))     # a script that does not load must not hang it
    _world = load("res://scripts/world.gd").new()
    _load_room_plans()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    _test_the_sheets()
    _test_the_press_is_worked()
    _clear_people()
    _panel.free()
    _world.free()
    print("\n[cider_room_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _anim_of(key: String, value: String) -> Sprite2D:
    for node in _panel._people.get_children():
        if node.has_meta(key) and str(node.get_meta(key)) == value:
            return node
    return null


func _test_the_sheets() -> void:
    var entry: Dictionary = InteriorRooms.ROOMS[MILL_ID]
    var d := int(entry["density"])
    var size: Vector2i = entry["size"]
    for key in ["sheet", "pieces_sheet", "daylight"]:
        var tex: Texture2D = load(entry[key])
        _check("%s fits the room" % key, Vector2i(tex.get_size()), size * d)
    for anim in entry["anims"]:
        var tex: Texture2D = load(anim["sheet"])
        var across := int(anim.get("across", anim["frames"]))
        _check("%s: whole frames across" % anim["sheet"], tex.get_width() % across, 0)
        _check("%s: whole rows" % anim["sheet"], tex.get_height() % ceili(float(anim["frames"]) / across), 0)
        _check("%s: no larger than a phone can hold" % anim["sheet"], maxi(tex.get_width(), tex.get_height()) <= 4096, true)
    _check("a place for the hands on every frame", InteriorRooms.CIDER_PRESS_HOLD.size(), int(entry["anims"][1]["frames"]))


func _test_the_press_is_worked() -> void:
    var sprite := {"id": "s", "rig": SalemRig.RIG, "frame_width": 128, "frame_height": 128, "render_scale": 1.0, "animations": [],
        "sheet": "res://assets/characters/layers/body.png", "layers": [{"sheet": "res://assets/characters/layers/body.png", "ramps": {}}]}
    for path in PaperDoll.sheet_paths(sprite):
        _world._npc_sheets[path] = load(path)
    var reuben := _person("reuben", sprite, MILL_ID, {"work_structure_id": MILL_ID})
    reuben.set_meta("room_square", [6, 5])
    _panel.open(MILL_ID)
    var press := _anim_of("worked_at", "press_apples")
    _check("the press stands in the room", press != null, true)
    if press == null:
        return
    var kegs: Sprite2D = null
    for node in _panel._people.get_children():
        if node is Sprite2D and node.hframes == 15:
            kegs = node
    # One keg drawn for each three he has, and one as soon as he has any.
    for held in [[0, 0], [1, 1], [3, 1], [4, 2], [30, 10], [42, 14], [90, 14]]:
        _panel.wares_hook = func(_sid): return {"wares": [], "kegs": held[0]}
        _panel._request_wares()
        _check("%d kegs on the rack" % held[0], kegs.frame, held[1])
    _panel.wares_hook = func(_sid): return {"wares": [], "kegs": 30}
    _panel._request_wares()
    for i in 60:
        _panel._process(0.1)
    _check("nobody at it: it stands", press.frame, 0)
    _check("and the kegs do not run through", kegs.frame, 10)

    reuben.set_meta("room_chore", "press_apples")
    _panel.refresh() if _panel.has_method("refresh") else _panel.open(MILL_ID)
    press = _anim_of("worked_at", "press_apples")
    var most := 0
    var held := true
    var spr: AnimatedSprite2D = _panel._sprite_of(_panel._holder("reuben"))
    for i in 60:
        # The hands follow from the tick after he takes the bar, or lets it go.
        var before := String(spr.animation)
        _panel._process(0.1)
        most = maxi(most, press.frame)
        if before == "west_pull" and String(spr.animation) == "west_pull" and spr.has_meta("hold_base"):
            held = held and spr.position.is_equal_approx((spr.get_meta("hold_base") as Vector2) + InteriorRooms.CIDER_PRESS_HOLD[press.frame])
    _check("he pulls, and it goes down", most > 3, true)
    _check("his hands go with the bar", held, true)

    # Opened again, the rack has no kegs of last time until the engine has answered.
    var before_answer := []
    _panel.close()
    _panel.wares_hook = func(_sid): before_answer.append(_panel._kegs); return {"wares": [], "kegs": 30}
    _panel.open(MILL_ID)
    _check("kegs drawn before the answer", before_answer, [0])

    reuben.remove_meta("room_chore")
    _panel.refresh() if _panel.has_method("refresh") else _panel.open(MILL_ID)
    press = _anim_of("worked_at", "press_apples")
    var stood := press.frame
    _check("it stands where he left it", stood > 0, true)
    _check("the rack drawn again has the same kegs", _panel._people.get_children().any(func(n): return n is Sprite2D and n.hframes == 15 and n.frame == 10), true)
    for i in 30:
        _panel._process(0.1)
    _check("and stays so", press.frame, stood)
