extends SceneTree

## Headless harness for the LLM-750 interior window: InteriorRooms seats the
## people inside a room's spots (sticky as others come and go), and
## interior_panel.gd draws them — keeper behind the bar, the player's own
## character at the door, sleepers left out, "and N more" past the spots.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/interior_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## Sheets are blank synthetic textures; world.gd is instantiated off-tree via
## .new() so _ready() never fires — the panel only uses its sprite builder and
## placed_npcs.

const TESTS := [
    "_test_assign_sticky",
    "_test_assign_overflow",
    "_test_occupants",
    "_test_draws_people",
    "_test_salem_person_at_room_size",
    "_test_open_close",
    "_test_person_at",
    "_test_pixel_scale",
    "_test_seat_animations",
    "_test_main_sync_interior",
    "_test_woken_elsewhere_drawn_downstairs",
    "_test_under_the_talk_panel",
    "_test_click_to_talk",
    "_test_speech_bubbles",
    "_test_bubble_survives_a_redraw",
    "_test_carried_bubble_turns_with_its_speaker",
    "_test_room_and_village_bubbles_stack_apart",
    "_test_hidden_bubble_takes_no_room",
    "_test_stall_lay_out",
    "_test_stall_at",
    "_test_standing_tile",
    "_test_stall_occupants",
    "_test_stall_draws",
    "_test_smithy_layout",
    "_test_smithy_bellows",
    "_test_smithy_forge_cycle",
    "_test_smithy_forge_interrupted",
    "_test_smithy_forge_holes",
    "_test_smithy_quench_dips",
    "_test_scrolling_stage",
    "_test_room_keeps_above_talk",
    "_test_upright_phone_room",
    "_test_upright_view_follows_the_player",
    "_test_room_zoom",
    "_test_main_sync_stall",
    "_test_main_sync_stall_on_state_events",
    "_test_close_glyph_in_font",
    "_test_walk_out",
    "_test_walk_in",
    "_test_staff_use_the_side_door",
    "_test_side_door_is_open_in_time",
    "_test_smith_leaves_round_the_counter",
    "_test_shut_stall_waits_for_its_keeper",
    "_test_keeper_bustles",
    "_test_name_tags",
    "_test_stall_hands",
    "_test_walk_in_survives_a_redraw",
    "_test_leave_return_leave",
    "_test_leaver_takes_their_bubble",
    "_test_sale_handed_over_the_counter",
    "_test_sales_handed_over_in_turn",
    "_test_handoff_survives_a_redraw",
    "_test_purchase_over_the_counter",
    "_test_no_handoff",
    "_test_tavern_serves_a_meal_to_the_table",
    "_test_tavern_serves_standing_and_at_the_door",
    "_test_tavern_keeper_buys",
    "_test_tavern_keeper_back_is_theirs",
    "_test_reopen_stops_a_handoff",
    "_test_world_meals",
    "_test_tavern_second_helping_one_dish",
    "_test_tavern_serves_the_one_it_was_bought_for",
    "_test_tavern_guest_leaving_clears_the_dish",
    "_test_tavern_ale_lingers_then_cleared",
    "_test_tavern_plates_left_empty",
    "_test_tavern_take_home_handed_over",
    "_test_tavern_reopen_lays_a_running_meal",
    "_test_keeper_path_and_serve_square",
    "_test_tavern_keeper_walks_a_meal_to_the_table",
    "_test_tavern_keeper_hands_to_a_standing_buyer",
    "_test_tavern_carry_survives_a_redraw",
    "_test_carried_dish_sorts_by_facing",
    "_test_tavern_engine_walk_wins",
    "_test_tavern_meal_over_before_the_bowl_lands",
    "_test_tavern_keeper_replaced_during_a_carry",
    "_test_tavern_bundle_in_one_trip",
    "_test_bundle_meal_over_in_hand",
    "_test_bundle_skips_what_cannot_be_drawn",
    "_test_stall_bundle_handed_over_together",
    "_test_inn_keeper_behind_the_desk",
    "_test_inn_animations",
    "_test_hearth_fire_in_the_room",
    "_test_home_fire_follows_who_is_home",
    "_test_meeting_house_fire_goes_out",
    "_test_inn_serves_porridge_to_the_bench",
    "_test_room_open_fetches_the_goods_sheet",
    "_test_inn_sale_waits_for_the_goods_sheet",
    "_test_room_sale_gives_up_on_the_sheet",
    "_test_room_pieces",
    "_test_room_squares",
    "_test_room_walk",
    "_test_keeper_walks_to_the_hearth",
    "_test_room_work",
    "_test_room_work_rhythm",
    "_test_wiping_beside_the_table",
    "_test_wiping_spots_off_the_tables",
    "_test_tap_on_furniture",
    "_test_tavern_bar_places",
    "_test_tavern_serves_stew_at_the_bar",
    "_test_tavern_drink_at_the_bar",
    "_test_tavern_eating",
    "_test_tavern_dancing",
    "_test_asked_to_dance",
    "_test_fiddler_on_the_way",
    "_test_seats_at_their_stations",
    "_test_keeper_path_as_the_engine_walks",
    "_test_chairs_when_the_plan_lands_late",
    "_test_back_to_us_at_the_long_table",
    "_test_in_front_of_the_near_bench",
    "_test_tavern_pack_guest_drinks_from_the_bar",
    "_test_tavern_bar_reopen",
    "_test_stall_keeper_mends",
    "_test_wright_services_at_the_bench",
    "_test_pack_keeper_mends_by_stand_in",
    "_test_smithy_crew_leaves_off_to_mend",
    "_test_tavern_keeper_mends_and_serves",
    "_test_mender_speech_hold_outlasts_a_redraw",
    "_test_home_rooms",
    "_test_home_sleepers_in_bed",
    "_test_dismiss_walks_out_of_a_room",
    "_test_upstairs",
    "_test_tavern_upstairs",
    "_test_wake_walk_after_a_reload",
    "_test_hall_doors_swing",
    "_test_through_the_hall_doors",
    "_test_by_the_stairs",
    "_test_ways_face_into_the_room",
    "_test_near_door",
    "_test_bar_flap",
    "_test_keeper_comes_and_goes_by_the_flap",
    "_test_keeper_redrawn_in_the_front_doorway",
    "_test_inn_keeper_goes_round_the_desk",
    "_test_keeper_leaves_mid_walk_round_the_counter",
    "_test_near_door_kept_open_by_keeper",
    "_test_magistrate_comes_and_goes",
    "_test_magistrate_out_on_one_clock",
    "_test_the_court_is_faced",
    "_test_eyes_go_to_the_speaker",
    "_test_who_keeps_looking_their_own_way",
    "_test_only_hearers_turn_outside_a_court",
    "_test_court_art_packed",
    "_test_tent_bedroll_tap",
    "_test_sleep_tint",
    "_test_packed_room_art",
    "_test_painted_room_density",
    "_test_packed_room_sheets",
    "_test_packed_stall_sheets",
    "_test_windows_follow_daylight",
    "_test_mill_gearing_turns_with_the_wheel",
    "_test_room_wear",
    "_test_stall_wear",
    "_test_wear_plaque",
]

const STALL := "stall-1"
## A test home's structure id: HOME + its house type's art (_load_room_plans).
const HOME := "home:"
const STALL_ASSET := "asset-stall"

const Villager = preload("res://tests/villager_fixture.gd")
## A one-sheet sprite, with no poses but standing.
const PACK := "/tilesets/test/one-sheet.png"
## An engine clock reading for the hearth checks.
const NOW_HEARTH := 1796500000.0

var _world: Node2D = null
var _panel: CanvasLayer = null
var _sid := ""
var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""
var _plans_as_loaded: Array = []


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    # A desktop window: the headless one is tiny, and every room would scroll
    # (LLM-763).
    root.size = Vector2i(1280, 720)
    _sid = str(InteriorRooms.ROOMS.keys()[0])
    _world = load("res://scripts/world.gd").new()
    _world._npc_sheets = _sheets()
    _panel = CanvasLayer.new()
    _panel.set_script(load("res://scripts/interior_panel.gd"))
    root.add_child(_panel)
    _panel.world = _world
    _panel.pc_actor_id = "pc"
    _panel.texture_hook = func(_path: String) -> Texture2D: return _blank(128, 112)
    _load_room_plans()
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    _panel.free()
    for c in _world.placed_npcs.values():
        c.free()
    for o in _world.placed_objects.values():
        o.free()
    _world.free()
    print("\n[interior_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[interior_panel_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        call(t)
        # A test may have opened or closed a room's way out (_way_out).
        _catalog().set_rooms(_plans_as_loaded.duplicate(true))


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


func _blank(w: int, h: int) -> Texture2D:
    return ImageTexture.create_from_image(Image.create(w, h, false, Image.FORMAT_RGBA8))


func _sheets() -> Dictionary:
    var out := Villager.sheets(_salem())
    out[PACK] = _blank(128, 256)
    return out


## A villager in a shirt.
func _salem() -> Dictionary:
    return Villager.sprite(["shirt"])


func _farmer() -> Dictionary:
    return Villager.sprite()


func _pack() -> Dictionary:
    var anims := []
    var row := 0
    for d in ["south", "east", "north", "west"]:
        anims.append({"direction": d, "animation": "idle", "row_index": row, "frame_count": 1})
        row += 1
    return {"id": "p", "sheet": PACK, "frame_width": 32, "frame_height": 32, "render_scale": 2.0, "animations": anims}


## A villager's container as world.gd leaves it — inside a room, with the
## square the engine would deal them (_deal_square).
func _person(id: String, sprite: Dictionary, inside_sid: String, extra := {}) -> Node2D:
    var c := Node2D.new()
    c.set_meta("inside", inside_sid != "")
    c.set_meta("inside_structure_id", inside_sid)
    c.set_meta("sprite_data", sprite)
    for key in extra:
        c.set_meta(key, extra[key])
    _world.placed_npcs[id] = c
    _deal_square(id, c, inside_sid)
    return c


## client/tests/fixtures/room_plans.json (LLM-1385): {"plans": every plan as
## the engine serves it, "paths": the keeper's ways the engine finds in them}.
func _room_fixture():
    return JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/room_plans.json"))


## The Catalog autoload (its global name does not compile in a --script run).
func _catalog() -> Node:
    return root.get_node("Catalog")


## The engine's own floor plans as /api/village/rooms serves them — the
## seed (engine/sim/roomlayout/layouts.json) with each piece's walk filled in
## (LLM-1385), kept current by the engine's TestRoomPlansClientFixture — so
## the client is tested against the plans the engine places people on.
func _load_room_plans() -> void:
    var parsed = _room_fixture()
    _check("harness — the engine's room plans load", parsed is Dictionary, true)
    if parsed is Dictionary:
        # The engine serves each structure's plan: a home's is its house
        # type's, carrying the home's id and name (LLM-782). Here each house
        # type stands for one test home, HOME + its art.
        var served: Array = []
        for plan in parsed["plans"]:
            if (plan as Dictionary).has("assets"):
                var home: Dictionary = (plan as Dictionary).duplicate(true)
                home["structure_id"] = HOME + str(plan["art"])
                home["name"] = "Test Home"
                served.append(home)
            elif (plan as Dictionary).has("rooms"):
                # A plan for rooms upstairs (LLM-801) is served once per room,
                # each copy naming its room.
                for name in plan["rooms"]:
                    var one: Dictionary = (plan as Dictionary).duplicate(true)
                    one["room"] = str(name)
                    served.append(one)
            else:
                served.append(plan)
        _plans_as_loaded = served.duplicate(true)
        _catalog().set_rooms(served)


## The keeper's way out from behind the counter ('k' squares, LLM-768 slice
## 3), per room: the grid rows that have it. A test sets it with _way_out, so it
## means the same whatever the seed holds now.
const WAY_OUT := {
    "019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9": {5: "...............#k.", 6: ".................k"},
    "019d98af-ac9b-7833-8e03-5a7015bb5b0c": {4: "...k...."},
}

## Give room `sid` the keeper's way out (`open`) or take it away (every 'k'
## blocked). Taken effect on the next open of the window.
func _way_out(sid: String, open: bool) -> void:
    var grid: Array = _catalog().rooms[sid]["grid"]
    for y in grid.size():
        grid[y] = str(grid[y]).replace("k", "#")
    if open:
        for y in WAY_OUT[sid]:
            grid[y] = WAY_OUT[sid][y]


## A square as the engine deals one (sim/room_square.go): the keeper to the
## keeper's place, the player's character to the door, anyone else to the first
## free station, then the first free open square that is no station; nothing
## past those, and nothing asleep. (The engine starts guests at a hashed
## station; the order does not matter to the window.)
func _deal_square(id: String, c: Node2D, sid: String) -> void:
    var plan: Dictionary = _catalog().rooms.get(sid, {})
    if plan.is_empty() or str(c.get_meta("dormant", "")) == "sleeping":
        return
    var taken := {}
    for other in _world.placed_npcs:
        var o: Node2D = _world.placed_npcs[other]
        if other != id and str(o.get_meta("inside_structure_id", "")) == sid and o.has_meta("room_square"):
            taken[InteriorRooms.square_of(o.get_meta("room_square"))] = true
    var first: Array = []
    if id.begins_with("pc"):
        first.append(plan["door"]["square"])
    elif str(c.get_meta("work_structure_id", "")) == sid:
        first.append(plan["keeper"]["square"])
    var reserved := {InteriorRooms.square_of(plan["door"]["square"]): true, InteriorRooms.square_of(plan["keeper"]["square"]): true}
    if plan.get("keeper_door", null) is Dictionary:
        reserved[InteriorRooms.square_of(plan["keeper_door"]["square"])] = true
    for st in plan["stations"]:
        reserved[InteriorRooms.square_of(st["square"])] = true
        # A bed is a sleeper's alone (LLM-782), the stage the fiddler's (LLM-1213),
        # the dance floor the dancers' (LLM-1217).
        if not (st.get("use", []) as Array).any(func(u): return u in ["sleep", "fiddle", "dance"]):
            first.append(st["square"])
    for y in plan["grid"].size():
        var row: String = plan["grid"][y]
        for x in row.length():
            if row[x] == "." and not reserved.has(Vector2i(x, y)):
                first.append([x, y])
    for sq in first:
        if not taken.has(InteriorRooms.square_of(sq)):
            c.set_meta("room_square", [int(sq[0]), int(sq[1])])
            return


## How many guests room `sid` holds: its stations but the stage and the dance
## floor, and the plain
## floor (_deal_square).
func _guest_places(sid: String) -> int:
    var plan: Dictionary = _catalog().rooms[sid]
    var places := {}
    for y in plan["grid"].size():
        for x in str(plan["grid"][y]).length():
            if plan["grid"][y][x] == ".":
                places[Vector2i(x, y)] = true
    for at in [plan["door"], plan["keeper"], plan.get("keeper_door", null)]:
        if at is Dictionary:
            places.erase(InteriorRooms.square_of(at["square"]))
    for st in plan["stations"]:
        if (st.get("use", []) as Array).any(func(u): return u in ["fiddle", "dance"]):
            places.erase(InteriorRooms.square_of(st["square"]))
    return places.size()


## Put `id` on the room's station `i` (in plan order), as if the engine had.
func _seat(id: String, i: int) -> void:
    var c: Node2D = _world.placed_npcs[id]
    var plan: Dictionary = _catalog().rooms[str(c.get_meta("inside_structure_id"))]
    var sq: Array = plan["stations"][i]["square"]
    c.set_meta("room_square", [int(sq[0]), int(sq[1])])


func _clear_people() -> void:
    for c in _world.placed_npcs.values():
        c.free()
    _world.placed_npcs.clear()


func _test_assign_sticky() -> void:
    var first: Dictionary = InteriorRooms.assign(5, ["a", "b", "c"], {})
    var spots: Dictionary = first["spots"]
    _check("three seated", spots.size(), 3)
    var used := {}
    for id in spots:
        used[spots[id]] = true
    _check("each in a spot of their own", used.size(), 3)
    var second: Dictionary = InteriorRooms.assign(5, ["a", "b", "c", "d"], spots)
    for id in ["a", "b", "c"]:
        _check("%s keeps their spot when d comes in" % id, second["spots"][id], spots[id])
    var third: Dictionary = InteriorRooms.assign(5, ["a", "c", "d"], second["spots"])
    for id in ["a", "c", "d"]:
        _check("%s keeps their spot when b leaves" % id, third["spots"][id], second["spots"][id])
    _check("same people, same spots from scratch", InteriorRooms.assign(5, ["c", "a", "b"], {})["spots"], spots)

    # The case stickiness exists for: a newcomer who sorts first and hashes to
    # the spot someone already holds. Without the memory the newcomer would
    # take it and push the seated person along.
    var seated := ""
    var newcomer := ""
    for i in 200:
        for j in 200:
            var x := "n%03d" % i
            var y := "s%03d" % j
            if x < y and absi(hash(x)) % 5 == absi(hash(y)) % 5:
                newcomer = x
                seated = y
                break
        if seated != "":
            break
    _check("found a colliding pair", seated != "", true)
    var alone: Dictionary = InteriorRooms.assign(5, [seated], {})
    var joined: Dictionary = InteriorRooms.assign(5, [seated, newcomer], alone["spots"])
    _check("the seated person keeps the spot the newcomer wanted", joined["spots"][seated], alone["spots"][seated])
    _check("the newcomer moves along", joined["spots"][newcomer] != alone["spots"][seated], true)
    _done()


func _test_assign_overflow() -> void:
    var r: Dictionary = InteriorRooms.assign(5, ["a", "b", "c", "d", "e", "f", "g"], {})
    _check("five seated", r["spots"].size(), 5)
    _check("two more", r["more"], 2)
    _check("no spots, everyone is more", InteriorRooms.assign(0, ["a"], {})["more"], 1)
    _done()


func _test_occupants() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _person("pc", _farmer(), _sid)
    _person("guest", _farmer(), _sid)
    _person("rester", _pack(), _sid, {"dormant": "resting"})
    _person("sleeper", _farmer(), _sid, {"dormant": "sleeping"})
    _person("elsewhere", _farmer(), "other-structure")
    _person("outdoors", _farmer(), "")
    _panel.structure_id = _sid
    _panel.room = InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    _panel._assigned = {}
    var cast: Dictionary = _panel.occupants()
    var ids := []
    for e in cast["placed"]:
        ids.append(e["id"])
    _check("keeper first, then the others, the PC last", ids.slice(0, 1) + ids.slice(-1), ["keeper", "pc"])
    _check("the drawn people", ids.size(), 4)
    _check("sleeper left out (upstairs)", ids.has("sleeper"), false)
    _check("someone in another building left out", ids.has("elsewhere"), false)
    _check("someone outdoors left out", ids.has("outdoors"), false)
    _check("a resting villager is drawn", ids.has("rester"), true)
    _check("keeper behind the bar", cast["placed"][0]["spot"], _panel.room["keeper"])
    _check("PC at the door", cast["placed"][-1]["spot"], _panel.room["door"])
    _check("nobody over", cast["more"], 0)
    # Two guests and one more than the Tavern's places: 3 over.
    var places := _guest_places(_sid)
    for i in places + 1:
        _person("crowd%d" % i, _farmer(), _sid)
    cast = _panel.occupants()
    _check("past the squares: and N more", cast["more"], 3)
    _done()


func _test_draws_people() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _person("pc", _farmer(), _sid)
    _person("rester", _pack(), _sid, {"dormant": "resting"})
    _panel.open(_sid)
    var people: Node2D = _panel._people
    _check("three drawn", _drawn(people).size(), 3)
    var keeper: Node2D = people.get_node("keeper")
    var spr: AnimatedSprite2D = keeper.get_child(0)
    _check("keeper at the keeper spot", keeper.position, Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"]))
    _check("drawn at the room's scale", spr.scale, Vector2.ONE)
    _check("keeper faces the spot's way", spr.animation, &"west_idle")
    var pc_spr: AnimatedSprite2D = people.get_node("pc").get_child(0)
    _check("PC at the door, facing in", pc_spr.animation, &"north_idle")
    var rest_spr: AnimatedSprite2D = people.get_node("rester").get_child(0)
    _check("a resting villager is dimmed", rest_spr.modulate, _panel.RESTING_DIM)
    _check("no more line", _panel.more_label.visible, false)

    # A farmer in a seat spot sits in the chair; a pack sprite there stands.
    _clear_people()
    _panel._assigned = {}
    var seat := -1
    var spots: Array = _panel.room["spots"]
    for i in spots.size():
        if spots[i]["pose"] == "seat":
            seat = i
            break
    _person("sitter", _farmer(), _sid)
    _person("stander", _pack(), _sid)
    _seat("sitter", seat)
    _seat("stander", seat + 1)
    _panel._signature = ""
    _panel.refresh()
    # Newcomers walk in (LLM-754); once there, the farmer sits.
    _finish_walk(people.get_node("sitter"))
    var sit_spr: AnimatedSprite2D = people.get_node("sitter").get_child(0)
    _check("a farmer in a seat sits", sit_spr.animation, StringName(str(spots[seat]["facing"]) + "_seat"))
    # While they play the fiddle they face the room with it, and sit again after
    # (LLM-1205).
    for who in ["sitter", ""]:
        _world.music_by = who
        _world.music_at = _sid if who != "" else ""
        _panel.refresh()
        _finish_walk(people.get_node("sitter"))
        sit_spr = people.get_node("sitter").get_child(0)
        _check("playing '%s'" % who, sit_spr.animation, &"south_fiddle" if who != "" else StringName(str(spots[seat]["facing"]) + "_seat"))
        if who != "":
            _panel._fiddle_left = 0.0
            _panel._turn_fiddler(0.1)
            _check("they turn to the rest of the room", sit_spr.animation, &"east_fiddle")
            _panel._turn_fiddler(0.1)
            _check("and stay turned a while", sit_spr.animation, &"east_fiddle")
            _panel._fiddle_left = 0.0
            _panel._turn_fiddler(0.1)
            _check("and turn back", sit_spr.animation, &"south_fiddle")
        var out := {}
        for c in people.get_children():
            if c.has_meta("when"):
                out[c.get_meta("when")] = c.visible
        _check("the fiddle is off the wall and the hat out while it is played", out, {"silence": who == "", "music": who != ""})
    _check("redraw only on change", _panel._signature != "", true)
    var before: Node = _drawn(people)[0]
    _panel.refresh()
    _check("unchanged room is not rebuilt", _drawn(people)[0], before)

    # Overflow shows the line: two seated and the rest, one past the places.
    for i in _guest_places(_sid) - 1:
        _person("crowd%d" % i, _farmer(), _sid)
    _panel.refresh()
    _check("and N more shown", _panel.more_label.visible, true)
    _check("and N more text", _panel.more_label.text, "and 1 more")
    _panel.close()
    _done()


## A salem_base person stands in a room at the size a pack or farmer-base
## person does: the village's draw scale converted to room pixels (two world
## pixels each), not divided out. Before LLM-966's fix a salem_base sprite
## kept scale 1 in the room, one sheet pixel per room pixel, and stood twice
## as tall as everyone the rooms were drawn for.
func _test_salem_person_at_room_size() -> void:
    _clear_people()
    _person("salem", _salem(), _sid)
    _person("pack", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    var salem: AnimatedSprite2D = _panel._sprite_of(_panel._people.get_node("salem"))
    var pack: AnimatedSprite2D = _panel._sprite_of(_panel._people.get_node("pack"))
    _check("salem_base at half a room pixel per sheet pixel", salem.scale, Vector2(0.5, 0.5))
    _check("a pack sprite still at one", pack.scale, Vector2.ONE)
    # The tallest figure the rig draws (a hat's crown down to the feet), in
    # room pixels: about a pack person's height (a farmer's hat reached about
    # 34 above the feet), not twice it.
    var tall := (SalemRig.GROUND.y - SalemRig.HEAD_ROOM) * salem.scale.y
    _check("salem_base figure about a person's height in the room", tall >= 28.0 and tall <= 38.0, true)
    # The feet still on the person's spot: the anchor offset scaled with it.
    _check("feet on the spot", salem.position + SalemRig.GROUND * salem.scale, Vector2.ZERO)
    _panel.close()
    _done()


func _test_open_close() -> void:
    _clear_people()
    var log := []
    var on_open := func(): log.append("opened")
    var on_close := func(): log.append("closed")
    _panel.opened.connect(on_open)
    _panel.closed.connect(on_close)
    _panel.open("no-room-here")
    _check("a building without a room does not open", _panel.is_open(), false)
    _panel.open(_sid)
    _panel.open(_sid)
    _check("opened once", log, ["opened"])
    _check("open", _panel.is_open(), true)
    _check("title", _panel.title_label.text, str(_panel.room["title"]))
    _panel.close()
    _panel.close()
    _check("closed once", log, ["opened", "closed"])
    _panel.opened.disconnect(on_open)
    _panel.closed.disconnect(on_close)
    _done()


func _test_person_at() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var feet := Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"])
    _check("a click on the keeper finds them", _panel.person_at((feet + Vector2(0, -10)) * 4), "keeper")
    _check("a click on bare floor finds nobody", _panel.person_at(Vector2(2, 2) * 4), "")
    _panel.close()
    _done()


func _test_pixel_scale() -> void:
    var art := Vector2(128, 112)
    _check("1280x720 window: 4x", _panel.pixel_scale_for(Vector2(1178, 518), art), 4)
    _check("phone width: 2x", _panel.pixel_scale_for(Vector2(331, 460), art), 2)
    _check("never below 1x", _panel.pixel_scale_for(Vector2(50, 50), art), 1)
    _check("capped at 4x", _panel.pixel_scale_for(Vector2(4000, 4000), art), 4)
    # LLM-763: how much of a room shows at a scale — all of it when it fits,
    # else whole art px as far as the window reaches.
    var wide := Vector2(192, 112)
    _check("desktop shows all of a wide room", _panel.view_for(Vector2(1178, 518), wide, 4), wide)
    _check("a phone shows part of it at 2x", _panel.view_for(Vector2(331, 460), wide, 2), Vector2(165, 112))
    _check("never less than one art px", _panel.view_for(Vector2(0, 0), wide, 2), Vector2(1, 1))
    _done()


## main.gd's _sync_interior, driven off-tree: opens on entering, follows a new
## actor id on reconnect while still inside, keeps a ✕ shut, closes on leaving.
func _test_main_sync_interior() -> void:
    _clear_people()
    _panel.close()
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    var pc := _person("pc", _farmer(), _sid)
    main._sync_interior()
    _check("opens on entering", _panel.is_open(), true)
    _check("knows the character", _panel.pc_actor_id, "pc")

    # Reconnect: a new actor id for the character, same room.
    pc.free()
    _world.placed_npcs.erase("pc")
    _person("pc2", _farmer(), _sid)
    main._pc_actor_id = "pc2"
    main._sync_interior()
    _check("follows the new actor id", _panel.pc_actor_id, "pc2")
    var cast: Dictionary = _panel.occupants()
    _check("the character is at the door, not in a seat", cast["placed"][-1], _panel._entry("pc2", _panel.room["door"]))

    _panel.close()
    main._sync_interior()
    _check("the ✕ stays shut while inside", _panel.is_open(), false)

    _world.placed_npcs["pc2"].set_meta("inside", false)
    _world.placed_npcs["pc2"].set_meta("inside_structure_id", "")
    main._sync_interior()
    _world.placed_npcs["pc2"].set_meta("inside", true)
    _world.placed_npcs["pc2"].set_meta("inside_structure_id", _sid)
    main._sync_interior()
    _check("going back in opens it again", _panel.is_open(), true)
    _world.placed_npcs["pc2"].set_meta("inside", false)
    main._sync_interior()
    _check("closes on leaving", _panel.is_open(), false)
    main.free()
    _done()


## LLM-1397: two clients as one player. This one drew the character asleep, the
## other woke him and walked him downstairs. The wake frame clears the sleep
## this client drew, and he stands in the common room.
func _test_woken_elsewhere_drawn_downstairs() -> void:
    _clear_people()
    _panel.close()
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    var pc := _person("pc", _farmer(), _sid)
    pc.set_meta("dormant", "sleeping")
    main._sync_interior()
    _check("the window is open in the building", _panel.is_open(), true)
    main._on_pc_sleep_ended("pc", "input")
    _check("the wake clears the sleep", str(pc.get_meta("dormant", "")), "")
    var ids := []
    for e in _panel.occupants()["placed"]:
        ids.append(e["id"])
    _check("awake: drawn in the common room", ids.has("pc"), true)
    _panel.close()
    # The wake started the window's fade-out; a closed window drops it.
    _panel.set_asleep(false)
    main.free()
    _done()


## A person click opens the talk panel; it must come up in front of the room.
func _test_under_the_talk_panel() -> void:
    var talk_layer := _ready_layer_of("res://scripts/talk_panel.gd")
    _check("talk panel layer found", talk_layer > 0, true)
    _check("the room sits under the talk panel", _panel.layer < talk_layer, true)
    _done()


## The click-to-talk path through main.gd's own handlers: a real click on the
## stage finds the person, person_clicked reaches main, the talk panel opens,
## it sits above the room, and the room stays open behind it. The talk panel
## is a stand-in (the real one starts its requests when built), on the layer
## the real one sets for itself.
func _test_click_to_talk() -> void:
    _clear_people()
    var stub_script := GDScript.new()
    stub_script.source_code = "extends CanvasLayer\nvar opened := 0\nfunc open() -> void:\n    opened += 1\n"
    stub_script.reload()
    var talk := CanvasLayer.new()
    talk.set_script(stub_script)
    talk.layer = _ready_layer_of("res://scripts/talk_panel.gd")
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.talk_panel_layer = talk
    main.interior_panel_layer = _panel
    var on_click := Callable(main, "_on_interior_person_clicked")
    _panel.person_clicked.connect(on_click)

    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var click := InputEventMouseButton.new()
    click.button_index = MOUSE_BUTTON_LEFT
    click.pressed = true
    click.position = (Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"]) + Vector2(0, -10)) * 4
    _tap_stage(click.position)
    _check("a click on a person opens the talk panel", talk.get("opened"), 1)
    # The bar in between: the room's backdrop would take its presses (LLM-1393).
    var bar_layer: int = load("res://scripts/top_bar.gd").LAYER
    _check("the top bar sits above the room, the talk above both",
        _panel.layer < bar_layer and bar_layer < talk.layer, true)
    _check("the room stays open behind the talk", _panel.is_open(), true)
    click.position = Vector2(2, 2) * 4
    _tap_stage(click.position)
    _check("a click on bare floor opens nothing", talk.get("opened"), 1)

    _panel.person_clicked.disconnect(on_click)
    _panel.close()
    main.free()
    talk.free()
    _done()


## LLM-751: a line spoken by someone drawn in the room shows over their head.
func _test_speech_bubbles() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _person("guest", _farmer(), _sid)
    _panel.open(_sid)
    _panel.say("keeper", "Welcome in.")
    var keeper: Node2D = _panel._people.get_node("keeper")
    var bubble: Node2D = keeper.get_node_or_null(_panel.BUBBLE_NODE)
    _check("a bubble over the keeper", bubble != null, true)
    _check("anchored just above a head in room pixels", bubble.anchor_y, _panel.BUBBLE_ANCHOR_Y)
    _check("the keeper, on the right, gets a bubble that opens left", bubble.opens_left, true)
    _panel.say("keeper", "Stew is three coins.")
    var bubbles := keeper.get_children().filter(func(c): return str(c.name).begins_with(_panel.BUBBLE_NODE))
    _check("a newer line gets no second bubble", bubbles, [bubble])
    _check("it waits for the one on show", bubble._wrapped_lines[0], "Welcome in.")
    # A redraw meanwhile carries both lines over, and the page's clock runs on.
    bubble._page_timer.start(2.5)
    _person("late", _farmer(), _sid)
    _panel.refresh()
    _check("the same bubble after a redraw", _panel._people.get_node("keeper").get_node(_panel.BUBBLE_NODE) == bubble, true)
    _check("its page has the time it had left, and the clock runs",
        [absf(bubble._page_timer.time_left - 2.5) < 0.05, bubble._page_timer.is_stopped()], [true, false])
    bubble._next_page()
    _check("and follows it", bubble._wrapped_lines[0], "Stew is three coins.")
    _panel.say("nobody-here", "Hello?")
    _check("no bubble for someone not drawn", _panel._people.get_node_or_null("nobody-here"), null)
    # The real path: world.gd's npc_spoke signal.
    _world.npc_spoke.emit("guest", "Guest", "Evening.", "speak", "", "", [], 0.0, 0.0, "", "", "", {}, true, [])
    _check("npc_spoke puts a bubble over the guest",
        _panel._people.get_node("guest").get_node_or_null(_panel.BUBBLE_NODE) != null, true)
    # The character at the door, in the room's right half, opens left.
    _panel.pc_actor_id = "pc"
    _person("pc", _farmer(), _sid)
    _panel.refresh()
    _panel.say("pc", "Evening.")
    var pc_bubble: Node2D = _panel._people.get_node("pc").get_node(_panel.BUBBLE_NODE)
    _check("the character at the door opens left", pc_bubble.opens_left, true)
    _panel.close()
    _done()


func _test_bubble_survives_a_redraw() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.say("keeper", "Welcome in.")
    var bubble: Node2D = _panel._people.get_node("keeper").get_node(_panel.BUBBLE_NODE)
    _person("newcomer", _farmer(), _sid)
    _panel.refresh()
    _check("the room was redrawn", _panel._people.get_node_or_null("newcomer") != null, true)
    # A freed object compares equal to null, so check both sides are live.
    var carried: Node = _panel._people.get_node("keeper").get_node_or_null(_panel.BUBBLE_NODE)
    _check("the keeper's bubble carried over", carried != null and is_instance_valid(bubble) and carried == bubble, true)
    _panel.say("newcomer", "Is there stew?")
    _world.placed_npcs["newcomer"].set_meta("inside", false)
    _panel.refresh()
    _check("a speaker who left takes their bubble along", _panel._people.get_node_or_null("newcomer"), null)
    _panel.close()
    _done()


## LLM-752: a bubble carried over a redraw that moved its speaker to the other
## side of the room turns to open the other way.
func _test_carried_bubble_turns_with_its_speaker() -> void:
    _clear_people()
    var spots: Array = InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])["spots"]
    var west := -1
    var east := -1
    var half: float = InteriorRooms.room_for(_sid)["size"].x / 2.0
    for i in spots.size():
        if west < 0 and float(spots[i]["x"]) < half:
            west = i
        if east < 0 and float(spots[i]["x"]) > half:
            east = i
    _check("harness — a spot on each side", west >= 0 and east >= 0, true)
    _person("guest", _farmer(), _sid)
    _panel.open(_sid)
    _seat("guest", west)
    _panel._signature = ""
    _panel.refresh()
    _panel.say("guest", "Over here.")
    var bubble: Node2D = _panel._people.get_node("guest").get_node(_panel.BUBBLE_NODE)
    _check("on the left it opens right", bubble.opens_left, false)
    _seat("guest", east)
    _panel._signature = ""
    _panel.refresh()
    var carried: Node = _panel._people.get_node("guest").get_node_or_null(_panel.BUBBLE_NODE)
    _check("the bubble carried over", carried != null and is_instance_valid(bubble) and carried == bubble, true)
    _check("moved to the right, it opens left", bubble.opens_left, true)
    _panel.close()
    _done()


## The room's bubbles and the village's never meet in one stack: a village
## bubble at the very spot of a room bubble does not lift it.
func _test_room_and_village_bubbles_stack_apart() -> void:
    _clear_people()
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.say("keeper", "Welcome in.")
    var room_bubble: Node2D = _panel._people.get_node("keeper").get_node(_panel.BUBBLE_NODE)
    var head: Vector2 = (room_bubble.get_parent() as Node2D).get_global_transform_with_canvas() * Vector2(0, _panel.BUBBLE_ANCHOR_Y)
    var speaker := Node2D.new()
    speaker.position = head
    root.add_child(speaker)
    var village: Node2D = _panel.SpeechBubbleScript.new()
    village.anchor_y = 0.0
    speaker.add_child(village)
    village.setup("Welcome in.")
    var both := [room_bubble, village]
    _panel.SpeechBubbleScript._layout(both, 10.0)
    _check("harness — the two would overlap", room_bubble._canvas_rect().intersects(village._canvas_rect()), true)
    _check("the room bubble stays at its speaker's head", room_bubble._lift_target, 0.0)
    _check("the village bubble stays at its speaker's head", village._lift_target, 0.0)
    speaker.free()
    _panel.close()
    _done()


## A bubble whose speaker is hidden (indoors on the map) takes no room: an
## overlapping visible bubble on the same canvas stays at its head.
func _test_hidden_bubble_takes_no_room() -> void:
    var a := Node2D.new()
    var b := Node2D.new()
    a.position = Vector2(-7000, -7000)
    b.position = Vector2(-7000 + 8, -7000)
    root.add_child(a)
    root.add_child(b)
    # The hidden one is the newer, so visible it would push the other up.
    var shown: Node2D = _panel.SpeechBubbleScript.new()
    b.add_child(shown)
    shown.setup("Out here.")
    var hidden: Node2D = _panel.SpeechBubbleScript.new()
    a.add_child(hidden)
    hidden.setup("Inside, unseen.")
    _panel.SpeechBubbleScript._layout([hidden, shown], 10.0)
    _check("harness — both visible, the older is pushed up", shown._lift_target > 0.0, true)
    a.visible = false
    hidden._lift_target = 0.0
    shown._lift_target = 0.0
    _panel.SpeechBubbleScript._layout([hidden, shown], 10.0)
    _check("with its speaker hidden it does not lift the other", shown._lift_target, 0.0)
    a.free()
    b.free()
    _done()


## The layer a CanvasLayer script sets for itself in _ready, read from its
## source (building the talk panel would start its requests).
func _ready_layer_of(path: String) -> int:
    var src := FileAccess.get_file_as_string(path)
    var at := src.find("func _ready()")
    var re := RegEx.create_from_string("\\n\\s+layer = (\\d+)")
    var m := re.search(src, at)
    return int(m.get_string(1)) if m != null else -1


func _test_seat_animations() -> void:
    var anims := PaperDoll.rig_animations()
    for f in ["south", "north", "east", "west"]:
        _check("%s_seat exists" % f, anims.has(f + "_seat"), true)
    _done()


## A stall placed at tile (10, 20) with its loiter pin at (8, 21), and a
## plain object (a well) at a pin of its own: the Catalog knows the stall's
## asset by name.
func _place_stall() -> Node2D:
    var catalog: Node = root.get_node("Catalog")
    catalog.assets[STALL_ASSET] = {"name": "Market Stall (Brown)"}
    catalog.assets["asset-well"] = {"name": "Well"}
    for id in _world.placed_objects.keys():
        _world.placed_objects[id].free()
    _world.placed_objects.clear()
    var stall := Node2D.new()
    stall.position = Vector2(10 * 32 + 5, 20 * 32 + 30)
    stall.set_meta("asset_id", STALL_ASSET)
    stall.set_meta("display_name", "General Store")
    stall.set_meta("effective_loiter_offset_x", -2)
    stall.set_meta("effective_loiter_offset_y", 1)
    _world.placed_objects[STALL] = stall
    var well := Node2D.new()
    well.position = Vector2(30 * 32, 20 * 32)
    well.set_meta("asset_id", "asset-well")
    well.set_meta("effective_loiter_offset_x", 0)
    well.set_meta("effective_loiter_offset_y", 1)
    _world.placed_objects["well"] = well
    return stall


## The Catalog autoload's asset table (the autoload's global name does not
## compile in a --script run; the node is there).
func _assets() -> Dictionary:
    return root.get_node("Catalog").assets


## A person standing on map tile `tile`.
func _at_tile(id: String, sprite: Dictionary, tile: Vector2i, extra := {}) -> Node2D:
    var c := _person(id, sprite, "", extra)
    c.position = Vector2(tile.x * 32 + 16, tile.y * 32 + 16)
    return c


func _test_stall_lay_out() -> void:
    var wares := [
        {"item": "apples", "stock": "plenty"},
        {"item": "nail", "stock": "few"},
        {"item": "skillet", "stock": "one"},
        {"item": "no_such_good", "stock": "one"},
    ]
    var slots := StallScenes.lay_out(wares)
    _check("every ware gets a slot", slots.size(), 4)
    _check("a pile is the good's pile cell", slots[0]["cell"], 2 * StallScenes.GOODS["apples"] + 1)
    _check("a pile stands on the first floor slot", slots[0]["at"], Vector2i(StallScenes.FLOOR_SLOTS[0], StallScenes.FLOOR_Y - 32))
    _check("a few: the good, twice, on the counter", [slots[1]["cell"], slots[1]["count"]], [2 * StallScenes.GOODS["nail"], 2])
    _check("on the first counter slot", slots[1]["at"], Vector2i(StallScenes.COUNTER_SLOTS[0], StallScenes.COUNTER_Y - 32))
    _check("one: the good once", slots[2]["count"], 1)
    _check("a good with no picture is a crate", slots[3]["cell"], 2 * StallScenes.OTHER)

    # More piles than floor: the rest lie on the counter as a few; past the
    # counter nothing more is drawn.
    var many := []
    for i in 10:
        many.append({"item": "apples", "stock": "plenty"})
    for i in 5:
        many.append({"item": "nail", "stock": "one"})
    slots = StallScenes.lay_out(many)
    _check("every slot used, no more", slots.size(), StallScenes.FLOOR_SLOTS.size() + StallScenes.COUNTER_SLOTS.size())
    _check("the seventh pile lies on the counter", [slots[6]["cell"], slots[6]["count"]], [2 * StallScenes.GOODS["apples"], 2])
    _check("nothing empty", StallScenes.lay_out([]), [])

    # A trade's own floor slots (the smithy keeps the forge's side clear):
    # piles past them go to the counter.
    var scene := {"floor_slots": [78, 94, 110], "counter_slots": [140, 156]}
    slots = StallScenes.lay_out(many, scene)
    _check("piles on the scene's slots", [slots[0]["at"].x, slots[2]["at"].x], [78, 110])
    _check("the fourth pile lies on the scene's counter", [slots[3]["cell"], slots[3]["at"]], [2 * StallScenes.GOODS["apples"], Vector2i(140, StallScenes.COUNTER_Y - 32)])
    _check("no more than the scene's slots", slots.size(), 5)
    _done()


func _test_stall_at() -> void:
    _place_stall()
    var pin := Vector2i(8, 21)
    _check("the pin from the anchor tile and the offset", StallScenes.pin_tile(_world.placed_objects[STALL]), pin)
    _check("on the pin", StallScenes.stall_at(_world, _assets(), pin), STALL)
    _check("beside the pin", StallScenes.stall_at(_world, _assets(), pin + Vector2i(1, 1)), STALL)
    _check("two away is not at the counter", StallScenes.stall_at(_world, _assets(), pin + Vector2i(2, 0)), "")
    _check("at a well is at no stall", StallScenes.stall_at(_world, _assets(), Vector2i(30, 21)), "")
    _check("a stall has a scene", StallScenes.scene_for(_world, _assets(), STALL)["sheet"], StallScenes.SHEETS["Market Stall (Brown)"])
    _check("titled by its name", StallScenes.scene_for(_world, _assets(), STALL)["title"], "General Store")
    _check("a well has none", StallScenes.scene_for(_world, _assets(), "well"), {})
    _check("an untagged stall lays piles on both sides", StallScenes.scene_for(_world, _assets(), STALL)["floor_slots"], StallScenes.FLOOR_SLOTS)

    # LLM-762: a stall tagged with a trade draws its roof's stall dressed for
    # the trade, whatever its id; other tags change nothing.
    var stall: Node2D = _world.placed_objects[STALL]
    stall.set_meta("tags", ["business", "shop", "market_stall"])
    _check("a shop tag keeps the plain stall", StallScenes.scene_for(_world, _assets(), STALL)["sheet"], "res://assets/interiors/stall_tiled.png")
    var plain := StallScenes.scene_for(_world, _assets(), STALL)
    _check("a plain stall's layout", [plain["size"], plain["counter"], plain["counter_from"], plain["counter_slots"], plain["keeper"]],
        [StallScenes.SIZE, "res://assets/interiors/stall_counter_tiled.png", 0, StallScenes.COUNTER_SLOTS, StallScenes.KEEPER])
    # LLM-969: painted at twice the room pixels, the counter in its roof's timber.
    _check("a stall's sheets are dense", plain["density"], StallScenes.DENSITY)
    stall.set_meta("tags", ["business", "smithy", "market_stall"])
    var smithy := StallScenes.scene_for(_world, _assets(), STALL)
    _check("a smithy tag dresses the roof's stall", smithy["sheet"], "res://assets/interiors/stall_tiled_smithy.png")
    _check("a smithy lays piles clear of the forge", smithy["floor_slots"], StallScenes.TRADES["smithy"]["floor_slots"])
    # LLM-763: the trade's layout replaces the plain stall's, field by field.
    _check("the smithy is 192 wide", smithy["size"], Vector2i(192, 112))
    _check("with its own counter on the selling side", [smithy["counter"], smithy["counter_from"]], ["res://assets/interiors/stall_counter_tiled_smithy.png", 64])
    _check("as dense as the plain stall", smithy["density"], StallScenes.DENSITY)
    _check("the keeper in the selling side's middle", smithy["keeper"]["x"], 128)
    _check("a hand's spot at the forge", smithy["hands"][0]["x"] < 64, true)
    _check("still its own title and pin", [smithy["title"], smithy["pin"]], ["General Store", pin])
    _check("still found as a stall at its pin", StallScenes.stall_at(_world, _assets(), pin), STALL)
    stall.set_meta("tags", "smithy")
    _check("tags that are not a list are no trade", StallScenes.trade_of(stall), "")
    stall.remove_meta("tags")
    _done()


func _test_standing_tile() -> void:
    _clear_people()
    var c := _at_tile("walker", _farmer(), Vector2i(3, 4))
    _check("standing still: where they are", StallScenes.standing_tile(c), Vector2i(3, 4))
    c.set_meta("walking", {"path": [Vector2(9 * 32 + 16, 9 * 32 + 16)]})
    _check("walking a route: nowhere yet", StallScenes.standing_tile(c).x < -1000, true)
    c.set_meta("walking", {"path": [Vector2(5 * 32 + 16, 6 * 32 + 16)], "finish_idle": true})
    _check("an arrival's last steps: where they will stand", StallScenes.standing_tile(c), Vector2i(5, 6))
    _done()


func _test_stall_occupants() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _panel.open(STALL)
    _check("a stall opens the window", _panel.is_stall(), true)
    _person("keeper", _pack(), STALL, {"work_structure_id": STALL})
    _at_tile("pc", _farmer(), pin)
    _at_tile("buyer", _farmer(), pin + Vector2i(-1, 1))
    _at_tile("sleeper", _farmer(), pin + Vector2i(1, 0), {"dormant": "sleeping"})
    # Walking a route that runs through the pin: on the way, not at the counter.
    _at_tile("passer", _farmer(), pin + Vector2i(0, 1), {"walking": {"path": [Vector2(pin * 32) + Vector2(16, 16)]}})
    _at_tile("faraway", _farmer(), pin + Vector2i(3, 0))
    _person("indoors", _farmer(), "tavern")
    _panel._assigned = {}
    var cast: Dictionary = _panel.occupants()
    var ids := []
    for e in cast["placed"]:
        ids.append(e["id"])
    _check("keeper, the customer, the player's character", ids, ["keeper", "buyer", "pc"])
    _check("the keeper stands behind the counter", cast["placed"][0].get("behind", false), true)
    _check("at the keeper's spot", cast["placed"][0]["spot"], StallScenes.KEEPER)
    _check("a customer stands in front", cast["placed"][1].get("behind", false), false)
    _check("the player's character front and centre", cast["placed"][2]["spot"], StallScenes.DOOR)
    _check("nobody over", cast["more"], 0)

    # Hands working beside the keeper (LLM-759): two at the hands' spots, a
    # third counted.
    _person("worker-a", _farmer(), STALL)
    _person("worker-b", _farmer(), STALL, {"work_structure_id": "elsewhere"})
    _person("worker-c", _farmer(), STALL)
    cast = _panel.occupants()
    var behind := {}
    for e in cast["placed"]:
        if e.get("behind", false):
            behind[e["id"]] = e
    _check("the keeper and two hands behind the counter", behind.size(), 3)
    _check("the keeper marked, at the keeper's spot", [behind["keeper"].get("keeper", false), behind["keeper"]["spot"]], [true, StallScenes.KEEPER])
    var hand_spots := []
    for id in behind:
        if id != "keeper":
            _check("%s is a hand, not the keeper" % id, [behind[id].get("hand", false), behind[id].get("keeper", false)], [true, false])
            hand_spots.append(behind[id]["spot"])
    _check("the hands at the two hands' spots", hand_spots.has(StallScenes.HANDS[0]) and hand_spots.has(StallScenes.HANDS[1]), true)
    _check("the third hand: and 1 more", cast["more"], 1)
    var kept: Dictionary = _panel._assigned_hands.duplicate()
    _person("worker-0", _farmer(), STALL)
    cast = _panel.occupants()
    var still := {}
    for id in kept:
        still[id] = _panel._assigned_hands.get(id, -1)
    _check("a hand who comes later does not move the others", still, kept)
    for id in ["worker-a", "worker-b", "worker-c", "worker-0"]:
        _world.placed_npcs[id].free()
        _world.placed_npcs.erase(id)

    # The keeper away: a hand tending the stall stands behind the counter.
    _world.placed_npcs["keeper"].free()
    _world.placed_npcs.erase("keeper")
    _person("hand", _farmer(), STALL, {"work_structure_id": "elsewhere"})
    cast = _panel.occupants()
    _check("a hand behind the counter", [cast["placed"][0]["id"], cast["placed"][0].get("behind", false)], ["hand", true])

    # More at the counter than spots: counted.
    for i in 5:
        _at_tile("crowd%d" % i, _farmer(), pin + Vector2i(1, -1))
    cast = _panel.occupants()
    _check("past the spots: and N more", cast["more"], 1 + 5 - StallScenes.SPOTS.size())
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_stall_draws() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    var asked := []
    _panel.wares_hook = func(sid: String) -> Array:
        asked.append(sid)
        return [{"item": "apples", "stock": "plenty"}, {"item": "nail", "stock": "few"}]
    _person("keeper", _pack(), STALL, {"work_structure_id": STALL})
    _at_tile("buyer", _farmer(), pin + Vector2i(1, 1))
    _panel.close()
    _panel.open(STALL)
    _check("the shelf is asked for on opening", asked, [STALL])
    _check("title", _panel.title_label.text, "General Store")
    _check("the counter is drawn", _panel._counter.texture != null, true)
    _check("the keeper behind the counter", _panel._staff.get_node_or_null("keeper") != null, true)
    _check("the customer in front of it", _panel._people.get_node_or_null("buyer") != null, true)
    _check("the counter between them", _panel._counter.get_index() > _panel._staff.get_index()
        and _panel._counter.get_index() < _panel._people.get_index(), true)
    _check("a pile on the floor", _panel._goods_back.get_child_count(), 1)
    _check("a few on the counter: two", _panel._goods_front.get_child_count(), 2)
    _check("the floor behind the keeper", _panel._goods_back.get_index() < _panel._staff.get_index(), true)
    var pile: Sprite2D = _panel._goods_back.get_child(0)
    _check("the pile's cell", (pile.texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["apples"] + 1))
    _check("the pile on the first floor slot", pile.position.x, float(StallScenes.FLOOR_SLOTS[0]))
    # LLM-969: the goods sheet has its own density (it is every room's): a
    # cell is cut at it and drawn at its inverse, so it covers CELL room px.
    var cell := 2 * StallScenes.GOODS["apples"] + 1
    var at := Vector2(cell % StallScenes.COLUMNS * StallScenes.CELL.x, cell / StallScenes.COLUMNS * StallScenes.CELL.y)
    _check("the pile's cell cut at the goods density", (pile.texture as AtlasTexture).region,
        Rect2(at * StallScenes.GOODS_DENSITY, Vector2(StallScenes.CELL) * StallScenes.GOODS_DENSITY))
    _check("and drawn at 1 / the goods density", pile.scale, Vector2.ONE / StallScenes.GOODS_DENSITY)
    _check("a few on the counter drawn so too", (_panel._goods_front.get_child(1) as Sprite2D).scale, Vector2.ONE / StallScenes.GOODS_DENSITY)
    _check("the backdrop and the counter at the stall's density", [_panel._background.scale, _panel._counter.scale],
        [Vector2.ONE / StallScenes.DENSITY, Vector2.ONE / StallScenes.DENSITY])

    # LLM-762: a smithy draws its own backdrop and keeps its piles off the
    # forge's side.
    _world.placed_objects[STALL].set_meta("tags", ["smithy"])
    _panel.close()
    _panel.open(STALL)
    _check("the smithy backdrop", _panel.room["sheet"], "res://assets/interiors/stall_tiled_smithy.png")
    _check("its bellows at the stall's density", _panel._bellows_art.scale, Vector2.ONE / StallScenes.DENSITY)
    pile = _panel._goods_back.get_child(0)
    _check("the smithy's pile on its first slot", pile.position.x, float(StallScenes.TRADES["smithy"]["floor_slots"][0]))
    _world.placed_objects[STALL].remove_meta("tags")
    _panel.close()
    _panel.open(STALL)

    # The keeper's line shows over their head behind the counter.
    _panel.say("keeper", "Fresh apples today.")
    _check("the keeper's bubble", _panel._staff.get_node("keeper").get_node_or_null(_panel.BUBBLE_NODE) != null, true)

    # A newcomer at the counter redraws everyone: the keeper is rebuilt, not
    # doubled, and keeps the bubble.
    _at_tile("newcomer", _farmer(), pin + Vector2i(-1, 0))
    _panel.refresh()
    _check("one keeper after a redraw", _panel._staff.get_child_count(), 1)
    _check("the newcomer drawn", _panel._people.get_node_or_null("newcomer") != null, true)
    _check("the keeper's bubble carried over", _panel._staff.get_node("keeper").get_node_or_null(_panel.BUBBLE_NODE) != null, true)

    # The shelf sells out.
    _panel.set_wares([])
    _check("a bare shelf", _panel._goods_back.get_child_count() + _panel._goods_front.get_child_count(), 0)

    # A room draws no goods and no counter.
    _panel.open(_sid)
    _check("a room has no counter", _panel._counter.texture, null)
    _panel.set_wares([{"item": "apples", "stock": "plenty"}])
    _check("a room has no goods", _panel._goods_back.get_child_count(), 0)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## main.gd's _sync_interior for a stall: arriving at the counter opens it,
## walking away closes it, the ✕ stays shut while there.
func _test_main_sync_stall() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    var pc := _at_tile("pc", _farmer(), Vector2i(8, 22))
    main._sync_interior()
    _check("opens at the counter", [_panel.is_open(), _panel.structure_id], [true, STALL])
    _panel.close()
    main._sync_interior()
    _check("the ✕ stays shut while there", _panel.is_open(), false)
    pc.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    main._sync_interior()
    _check("walking away keeps it shut", _panel.is_open(), false)
    pc.set_meta("walking", {"path": [Vector2(8 * 32 + 16, 20 * 32 + 16)], "finish_idle": true})
    main._sync_interior()
    _check("coming back opens it again", _panel.is_open(), true)
    pc.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    main._sync_interior()
    _check("closes on walking away", _panel.is_open(), false)
    # A shut stall — the map draws it unoccupied, its keeper gone — has no
    # window; it opens when the stall does and closes when it shuts.
    var catalog: Node = root.get_node("Catalog")
    catalog.assets[STALL_ASSET]["states"] = [
        {"state": "closed", "tags": ["unoccupied"]},
        {"state": "open", "tags": ["occupied"]},
    ]
    var stall: Node2D = _world.placed_objects[STALL]
    _check("a stall in no known state is not shut", StallScenes.shut(catalog.assets, stall), false)
    stall.set_meta("current_state", "closed")
    _check("the closed state is shut", StallScenes.shut(catalog.assets, stall), true)
    pc.set_meta("walking", {"path": [Vector2(8 * 32 + 16, 20 * 32 + 16)], "finish_idle": true})
    main._sync_interior()
    _check("a shut stall opens nothing at its counter", _panel.is_open(), false)
    stall.set_meta("current_state", "open")
    main._sync_interior()
    _check("it opens when the stall does", [_panel.is_open(), _panel.structure_id], [true, STALL])
    stall.set_meta("current_state", "closed")
    main._sync_interior()
    _check("and closes when it shuts", _panel.is_open(), false)
    catalog.assets[STALL_ASSET].erase("states")
    main.free()
    _panel.wares_hook = Callable()
    for id in _world.placed_objects.keys():
        _world.placed_objects[id].free()
    _world.placed_objects.clear()
    _done()


## LLM-885: the stall's state frame, through the event client, opens and
## closes the window at the counter with no other sync; another object's frame
## leaves a dismissed window shut.
func _test_main_sync_stall_on_state_events() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    var catalog: Node = root.get_node("Catalog")
    catalog.assets[STALL_ASSET]["states"] = [
        {"state": "closed", "tags": ["unoccupied"]},
        {"state": "open", "tags": ["occupied"]},
    ]
    _world.placed_objects[STALL].set_meta("current_state", "closed")
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    var events: Node = load("res://scripts/event_client.gd").new()
    events.world = _world
    events.object_state_changed.connect(main._on_event_object_state_changed)
    _at_tile("pc", _farmer(), Vector2i(8, 22))
    main._sync_interior()
    _check("shut: nothing at the counter", _panel.is_open(), false)
    events._on_object_state_changed({"id": STALL, "state": "open"})
    _check("the stall's open frame opens it", [_panel.is_open(), _panel.structure_id], [true, STALL])
    events._on_object_state_changed({"id": STALL, "state": "closed"})
    _check("its closed frame closes it", _panel.is_open(), false)
    events._on_object_state_changed({"id": STALL, "state": "open"})
    _panel.close()
    events._on_object_state_changed({"id": "well", "state": "default"})
    _check("another object's frame keeps the ✕ shut", _panel.is_open(), false)
    events.free()
    main.free()
    catalog.assets[STALL_ASSET].erase("states")
    _panel.wares_hook = Callable()
    for id in _world.placed_objects.keys():
        _world.placed_objects[id].free()
    _world.placed_objects.clear()
    _done()


## Run a drawn person's walk to its end (LLM-754 walks are tweens).
## Where a good is drawn in the goods layer's terms, whichever node it rides on
## (a carried good rides on its keeper's node, LLM-775).
func _drawn_at(good: Node2D) -> Vector2:
    return _panel._handoff.to_local(good.global_position)


func _finish_walk(holder: Node) -> void:
    if holder != null and holder.has_meta("walking"):
        (holder.get_meta("walking") as Tween).custom_step(600.0)


## Run everyone's walk to its end: nobody is left in a doorway, holding its door open
## (LLM-1534).
func _all_through() -> void:
    for child in _panel._people.get_children():
        _finish_walk(child)
        # The frame's end, which a test does not reach, would free it.
        if child.is_queued_for_deletion():
            child.free()


func _leavers() -> Array:
    var out := []
    for layer in [_panel._people, _panel._staff]:
        for child in layer.get_children():
            if str(child.name).begins_with(_panel.LEAVING_PREFIX):
                out.append(str(child.name))
    return out


## The close button's glyph is in the font the button draws with — a browser
## has no system font to hide a missing one behind.
func _test_close_glyph_in_font() -> void:
    var text: String = _panel.close_button.text
    _check("the close button is ×", text, "×")
    var font: Font = _panel.close_button.get_theme_font("font")
    _check("its font has the glyph", font.has_char(text.unicode_at(0)), true)
    _done()


func _test_walk_out() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    var buyer := _at_tile("buyer", _farmer(), pin)
    _panel.open(STALL)
    _check("opening walks nobody in or out", [_leavers(), _panel._people.get_node("buyer").has_meta("walking")], [[], false])
    var was: Vector2 = _panel._people.get_node("buyer").position

    # The buyer sets off: they turn and walk away toward the nearer side.
    buyer.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    _panel.refresh()
    _check("the buyer is no longer drawn standing", _panel._people.get_node_or_null("buyer"), null)
    var ghost: Node2D = _panel._people.get_node_or_null(_panel.LEAVING_PREFIX + "buyer")
    _check("the buyer walks away", ghost != null and ghost.has_meta("walking"), true)
    if ghost != null:
        _check("from where they stood", ghost.position, was)
        var side := "west" if was.x < StallScenes.SIZE.x / 2.0 else "east"
        _check("toward the nearer side", (ghost.get_child(0) as AnimatedSprite2D).animation, StringName(side + "_walk"))
        _check("not clickable on the way out", _panel.person_at(was * _panel.k), "")
        _finish_walk(ghost)
        _check("gone at the end", ghost.is_queued_for_deletion(), true)

    # The keeper walks out of the stall too, behind the counter.
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _world.placed_npcs["keeper"].set_meta("inside_structure_id", "")
    _panel.refresh()
    _check("the keeper walks out behind the counter", _panel._staff.get_node_or_null(_panel.LEAVING_PREFIX + "keeper") != null, true)
    _panel.close()

    # A room's guest walks to the door.
    _clear_people()
    _person("guest", _farmer(), _sid)
    _seat("guest", 3)
    _panel.open(_sid)
    _world.placed_npcs["guest"].set_meta("inside", false)
    _panel.refresh()
    var out: Node2D = _panel._people.get_node_or_null(_panel.LEAVING_PREFIX + "guest")
    _check("a guest leaves toward the door", out != null and (out.get_child(0) as AnimatedSprite2D).animation == &"south_walk", true)
    _panel.close()
    _panel.open(_sid)
    _check("reopening clears the leavers", _leavers(), [])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_walk_in() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    _at_tile("newcomer", _farmer(), pin + Vector2i(1, 1))
    _panel.refresh()
    var holder: Node2D = _panel._people.get_node_or_null("newcomer")
    _check("a newcomer is drawn", holder != null, true)
    if holder != null:
        var home: Vector2 = holder.get_meta("home")
        _check("walking in", holder.has_meta("walking"), true)
        _check("from the side, not at their spot", holder.position != home, true)
        _check("fading in", holder.modulate.a < 1.0, true)
        _finish_walk(holder)
        _check("at their spot at the end", holder.position, home)
        _check("facing the counter", (holder.get_child(0) as AnimatedSprite2D).animation, &"north_idle")
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_keeper_bustles() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    var keeper: Node2D = _panel._staff.get_node("keeper")
    var home: Vector2 = keeper.get_meta("home")
    _check("the keeper starts at their spot", keeper.position, home)
    _panel._bustle_rng.seed = 7
    _panel._bustle(0.01)
    _check("not before the wait is up", keeper.has_meta("walking"), _panel._bustle_left <= 0.0)
    _panel._bustle_left = 0.0
    _panel._bustle(0.01)
    _check("off along the counter", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    _check("somewhere else behind the counter", keeper.position != home, true)
    _check("within reach of their spot", absf(keeper.position.x - home.x) <= _panel.BUSTLE_REACH, true)
    _check("on the same line", keeper.position.y, home.y)
    _check("a next wait", _panel._bustle_left >= _panel.BUSTLE_MIN, true)

    # A redraw (someone arrives) keeps the keeper where they bustled to.
    var there := keeper.position
    _at_tile("buyer", _farmer(), pin)
    _panel.refresh()
    keeper = _panel._staff.get_node("keeper")
    _check("still there after a redraw", keeper.position, there)

    # Speaking stops them, facing the customers.
    _panel._bustle_left = 0.0
    _panel._bustle(0.01)
    _panel.say("keeper", "Mind the step.")
    _check("stopped to speak", keeper.has_meta("walking"), false)
    _check("facing the customers", (keeper.get_child(0) as AnimatedSprite2D).animation, &"south_idle")
    _check("held a while", _panel._bustle_left, _panel.SPEAK_HOLD)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A hand working beside the keeper (LLM-759) is drawn behind the counter at
## a hand's spot; the keeper alone bustles (never into the hand) and hands
## goods over; the hand turns now and then, and to the customers to speak.
func _test_stall_hands() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return [{"item": "apples", "stock": "plenty"}]
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _person("hand", _farmer(), STALL)
    _at_tile("buyer", _farmer(), pin + Vector2i(1, 1))
    _panel.open(STALL)
    var keeper: Node2D = _panel._staff.get_node_or_null("keeper")
    var hand: Node2D = _panel._staff.get_node_or_null("hand")
    _check("the hand is behind the counter with the keeper", hand != null and keeper != null, true)
    if hand == null or keeper == null:
        _done()
        return
    var hand_home: Vector2 = hand.get_meta("home")
    _check("at a hand's spot", StallScenes.HANDS.map(func(s): return Vector2(s["x"], s["y"])).has(hand_home), true)
    _check("the one tending is the keeper", _panel._tending(), keeper)

    # The keeper's bustle stays clear of the hand.
    _panel._bustle_rng.seed = 3
    var clear := true
    for i in 40:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
        _finish_walk(keeper)
        if absf(keeper.position.x - hand_home.x) < _panel.HAND_CLEAR:
            clear = false
    _check("the keeper never bustles into the hand", clear, true)
    _check("the hand stays at their spot", [hand.position, hand.has_meta("walking")], [hand_home, false])

    # The hand turns now and then.
    var facings := {}
    for i in 30:
        _panel._hands_turn(_panel.BUSTLE_MAX + 0.1)
        facings[str((hand.get_child(0) as AnimatedSprite2D).animation)] = true
    _check("the hand looks at the goods and at the customers", [facings.has("north_idle"), facings.has("south_idle")], [true, true])
    _panel._hands_turn(0.01)
    _check("and waits between turns", float(hand.get_meta("turn_left")) > 0.0, true)

    # Speaking turns the hand to the customers; the keeper's bustle is not touched.
    _pose_north(hand)
    _panel._bustle_left = 1.5
    _panel.say("hand", "Mind the sparks.")
    _check("the hand faces the customers to speak", (hand.get_child(0) as AnimatedSprite2D).animation, &"south_idle")
    _check("and holds it", [float(hand.get_meta("turn_left")), _panel._bustle_left], [_panel.SPEAK_HOLD, 1.5])

    # The keeper hands a sale over; a sale by the hand passes the counter by.
    _panel.on_pay_resolved(_sale("hand", "buyer"))
    _check("the hand selling: no handoff", [_panel._handoff_now, hand.has_meta("walking")], [{}, false])
    _panel.on_pay_resolved(_sale("keeper", "buyer"))
    _check("the keeper selling: the keeper walks to it", [keeper.has_meta("walking"), hand.has_meta("walking")], [true, false])
    _finish_handoff()

    # A redraw keeps the hand at their spot and still a hand.
    _at_tile("newcomer", _farmer(), pin + Vector2i(-1, 1))
    _panel.refresh()
    hand = _panel._staff.get_node("hand")
    _check("after a redraw: the hand at their spot, still a hand", [hand.position, hand.has_meta("hand"), hand.has_meta("keeper")], [hand_home, true, false])

    # A speaking hand keeps facing the customers, and their hold, over a
    # redraw; a hand looking at the goods keeps looking there.
    _panel.say("hand", "One moment.")
    _at_tile("another", _farmer(), pin + Vector2i(0, 1))
    _panel.refresh()
    hand = _panel._staff.get_node("hand")
    _check("a redraw mid-speech: still facing the customers, still holding", [(hand.get_child(0) as AnimatedSprite2D).animation, float(hand.get_meta("turn_left", 0.0))], [&"south_idle", _panel.SPEAK_HOLD])
    hand.set_meta("facing", "north")
    _pose_north(hand)
    _world.placed_npcs["another"].free()
    _world.placed_npcs.erase("another")
    _panel.refresh()
    hand = _panel._staff.get_node("hand")
    _check("a redraw: a hand looking at the goods still does", (hand.get_child(0) as AnimatedSprite2D).animation, &"north_idle")
    var rng_state: int = _panel._bustle_rng.state
    _panel._hands_turn(0.01)
    _check("a hand's wait counting down draws nothing from the bustle's dice", _panel._bustle_rng.state, rng_state)

    # A hand who comes in while the window is open: speaking does not stop
    # their walk in.
    _person("late-hand", _farmer(), STALL)
    _panel.refresh()
    var late: Node2D = _panel._staff.get_node_or_null("late-hand")
    _check("a second hand walks in", late != null and late.has_meta("walking") and late.has_meta("hand"), true)
    if late != null:
        _panel.say("late-hand", "Coming through.")
        _check("speaking on the way in: still walking in", [late.has_meta("walking"), late.has_meta("entering")], [true, true])
        _finish_walk(late)
        _check("then at their spot", late.position, late.get_meta("home"))
    _world.placed_npcs["late-hand"].free()
    _world.placed_npcs.erase("late-hand")
    _panel.refresh()
    _finish_walk(_panel._staff.get_node_or_null(_panel.LEAVING_PREFIX + "late-hand"))

    # A hand minding the stall alone bustles like a keeper; when the keeper
    # comes back the hand goes to a hand's spot, not where they had got to.
    keeper = _panel._staff.get_node("keeper")
    _finish_walk(keeper)
    _world.placed_npcs["keeper"].free()
    _world.placed_npcs.erase("keeper")
    _panel.refresh()
    var minding: Node2D = _panel._tending()
    _check("the hand minds the stall", minding != null and str(minding.name) == "hand", true)
    if minding != null:
        _check("the keeper gone: the hand walks to the keeper's spot", [minding.has_meta("walking"), minding.position], [true, hand_home])
        _finish_walk(minding)
        _check("…and stands there", minding.position, Vector2(StallScenes.KEEPER["x"], StallScenes.KEEPER["y"]))
        minding.position = Vector2(StallScenes.KEEPER["x"] + 9, StallScenes.KEEPER["y"])
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.refresh()
    hand = _panel._staff.get_node("hand")
    _finish_walk(hand)
    _check("the keeper back: the hand at a hand's spot", hand.position, hand.get_meta("home"))
    _check("…which is a hand's spot", StallScenes.HANDS.map(func(s): return Vector2(s["x"], s["y"])).has(hand.position), true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _pose_north(holder: Node2D) -> void:
    (holder.get_child(0) as AnimatedSprite2D).play("north_idle")


## Stage coordinates for a point in room art pixels, at the test's 4x scale.
func _at_art(art: Vector2) -> Vector2:
    return art * 4.0


func _tag_text() -> Array:
    return [_panel.tag.visible, _panel.tag_name.text, _panel.tag_role.text if _panel.tag_role.visible else ""]


## LLM-761: hovering a person shows their name and role, a good its name; a
## tap shows the tag a while (a touch screen has no hover) and still opens talk.
func _test_name_tags() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array:
        return [{"item": "horseshoe", "display_label": "Horseshoe", "stock": "plenty",
                "description": "A horseshoe of wrought iron."},
            {"item": "nail", "display_label": "Nails", "stock": "few"}]
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL, "display_name": "Lewis Walker",
        "llm_memory_agent": "salem-vendor", "role": "wright", "attributes": ["fiddler", "worker"]})
    _person("hand", _farmer(), STALL, {"display_name": "Abraham Warren", "llm_memory_agent": "salem-vendor",
        "attributes": ["worker"]})
    _at_tile("pc", _farmer(), pin, {"display_name": "Jefferey"})
    _panel.open(STALL)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _panel._scene.scale = Vector2(4, 4)
    var keeper: Node2D = _panel._staff.get_node("keeper")
    var hand: Node2D = _panel._staff.get_node("hand")
    var pc: Node2D = _panel._people.get_node("pc")

    _panel._on_stage_input(_motion(_at_art(keeper.position + Vector2(0, -10))))
    _check("hovering the keeper: name and role", _tag_text(), [true, "Lewis Walker", "Wright"])
    _panel._on_stage_input(_motion(_at_art(hand.position + Vector2(0, -10))))
    _check("hovering the hand: name and role", _tag_text(), [true, "Abraham Warren", "Worker"])
    _panel._on_stage_input(_motion(_at_art(pc.position + Vector2(0, -10))))
    _check("hovering a player: the name alone", _tag_text(), [true, "Jefferey", ""])
    var pile: Node2D = _panel._goods_back.get_child(0)
    _panel._on_stage_input(_motion(_at_art(pile.position + Vector2(8, 20))))
    _check("hovering a pile on the floor: its name", _tag_text(), [true, "Horseshoe", ""])
    _check("hovering a good: no description (LLM-894)", _panel.tag_text.visible, false)
    var nails: Node2D = _panel._goods_front.get_child(0)
    var on_nails := nails.position + Vector2(8, 18)
    _panel._on_stage_input(_motion(_at_art(on_nails)))
    _check("hovering goods on the counter: their name", _tag_text(), [true, "Nails", ""])
    _panel._on_stage_input(_motion(_at_art(Vector2(64, 4))))
    _check("hovering nothing: the tag goes", _panel.tag.visible, false)

    # Front to back: the counter's goods in front of the keeper behind them.
    keeper.position = Vector2(on_nails.x, keeper.position.y)
    _panel._on_stage_input(_motion(_at_art(on_nails)))
    _check("goods on the counter over the keeper behind", _panel.tag_name.text, "Nails")

    # The tag follows the keeper along the counter.
    keeper.position = Vector2(64, keeper.position.y)
    _panel._on_stage_input(_motion(_at_art(keeper.position + Vector2(0, -10))))
    var was_at: Vector2 = _panel.tag.position
    keeper.position.x += 10
    _panel._update_tag(0.01)
    _check("the tag follows a walking keeper", _panel.tag.position.x > was_at.x, true)

    # A tap shows the tag a while, and a tap on a person still opens talk.
    var clicked := []
    var on_click := func(id: String): clicked.append(id)
    _panel.person_clicked.connect(on_click)
    _panel._on_stage_input(_motion(_at_art(Vector2(64, 4))))
    _tap_stage(_at_art(hand.position + Vector2(0, -10)))
    _check("a tap on the hand: the tag, and talk opens", [_tag_text(), clicked], [[true, "Abraham Warren", "Worker"], ["hand"]])
    _panel._on_stage_input(_motion(_at_art(Vector2(64, 4))))
    _check("a tap's tag stays as the pointer moves off", _panel.tag.visible, true)
    _panel._update_tag(_panel.TAG_SECONDS + 0.1)
    _check("then goes", _panel.tag.visible, false)
    _tap_stage(_at_art(on_nails))
    _check("a tap on a good: its tag, no talk", [_panel.tag_name.text, clicked.size()], ["Nails", 1])
    _tap_stage(_at_art(Vector2(64, 4)))
    _check("a tap on nothing takes a tapped tag down", _panel.tag.visible, false)
    _check("a good with no description: none shown", _panel.tag_text.visible, false)

    # LLM-894: a tap on a good with a description shows it under the name, and
    # the tag stays past its time and as the pointer moves, until the next tap.
    _tap_stage(_at_art(pile.position + Vector2(8, 20)))
    _check("a tap on a described good: its description",
        [_panel.tag_name.text, _panel.tag_text.visible, _panel.tag_text.text], ["Horseshoe", true, "A horseshoe of wrought iron."])
    _panel._update_tag(_panel.TAG_SECONDS + 0.1)
    _panel._on_stage_input(_motion(_at_art(keeper.position + Vector2(0, -10))))
    _check("the description stays past the tag's time and as the pointer moves",
        [_panel.tag.visible, _panel.tag_name.text], [true, "Horseshoe"])
    _tap_stage(_at_art(Vector2(64, 4)))
    _check("a tap on nothing takes the description down", _panel.tag.visible, false)
    _tap_stage(_at_art(pile.position + Vector2(8, 20)))
    _panel._request_wares()
    _panel._update_tag(0.01)
    _check("a wares read redraws the shelf and the description stays",
        [_panel.tag.visible, _panel.tag_text.visible, is_instance_valid(_panel._tag_on.get("node"))], [true, true, true])
    # The pile was redrawn: the tap needs its new drawing.
    pile = _panel._goods_back.get_child(0)
    _tap_stage(_at_art(Vector2(64, 4)))
    _check("after a redraw, a tap on nothing still takes it down", _panel.tag.visible, false)
    _tap_stage(_at_art(pile.position + Vector2(8, 20)))
    _check("the redrawn good opens its description", _panel.tag_text.visible, true)
    _panel.set_wares([{"item": "nail", "display_label": "Nails", "stock": "few"}])
    _panel._update_tag(0.01)
    _check("the good sold out: the description goes", _panel.tag.visible, false)
    _panel._request_wares()
    # A touch screen sends motion with the tap: the tag still runs its time out.
    _tap_stage(_at_art(hand.position + Vector2(0, -10)))
    _panel._on_stage_input(_motion(_at_art(hand.position + Vector2(0, -10))))
    _check("motion after a tap keeps the tap's time", _panel._tag_left > 0.0, true)
    _panel._update_tag(_panel.TAG_SECONDS + 0.1)
    _check("and the tag goes when it is up", _panel.tag.visible, false)
    _panel.person_clicked.disconnect(on_click)

    # The tag sits over its person wherever the window is.
    var root_at: Vector2 = _panel.root.position
    _panel.root.position = Vector2(50, 30)
    _panel._on_stage_input(_motion(_at_art(keeper.position + Vector2(0, -10))))
    var head: Vector2 = _panel._scene.get_global_transform() * (keeper.position + Vector2(0, _panel.HIT_BOX.position.y - 2))
    var box: Rect2 = _panel.tag.get_global_rect()
    _check("the tag centred just above the head, the window moved", [roundf(box.get_center().x), roundf(box.end.y)], [roundf(head.x), roundf(head.y)])
    _panel.root.position = root_at

    # The person it is on leaves: the tag goes.
    _panel._on_stage_input(_motion(_at_art(hand.position + Vector2(0, -10))))
    _world.placed_npcs["hand"].free()
    _world.placed_npcs.erase("hand")
    _panel.refresh()
    _panel._update_tag(0.01)
    _check("its person gone: the tag goes", _panel.tag.visible, false)
    _panel.close()
    _check("closing hides it", [_panel.tag.visible, _panel._tag_on], [false, {}])

    # In a room: a dish on the table; a good not yet set down is not there.
    _tavern_with_guest(0)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    var dish: Node2D = _panel._handoff_good("stew", 1, table)
    _panel._on_stage_input(_motion(_at_art(dish.position + Vector2(8, 22))))
    _check("hovering a dish: its name", _tag_text(), [true, "Stew", ""])
    dish.modulate.a = 0.0
    _panel._on_stage_input(_motion(_at_art(dish.position + Vector2(8, 22))))
    _check("a good not set down yet: nothing", _panel.tag.visible, false)
    _check("a good's name from its kind", _panel.good_label("fried_meat"), "Fried meat")
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _motion(at: Vector2) -> InputEventMouseMotion:
    var e := InputEventMouseMotion.new()
    e.position = at
    return e


## The animations drawn as part of the wall, not counting the near door and
## its shadow (LLM-1233), nor the blanket (LLM-1702).
func _wall_anim_count() -> int:
    var n := 0
    for child in _panel._anims.get_children():
        if child != _panel._near_door and child != _panel._near_shade and child != _panel._blanket:
            n += 1
    return n


## The player's character has walked to `square` (LLM-1226): drawn standing on
## it, and the window sees it.
func _arrive_at(square: Vector2i) -> void:
    var spot := InteriorRooms.spot_at(_panel.room, square)
    _panel._holder("pc").position = Vector2(int(spot["x"]), int(spot["y"]))
    _panel._walk_then(0.016)


## In their room upstairs, standing at its door (LLM-1226): the bed walks them
## to the bedside, then to bed; the door — the one they stand at — to the hall
## at once; asleep, a tap on the bed wakes them and one on the floor walks them.
func _check_bed_and_door(beds: Array, went: Array, walked: Array) -> void:
    var woke := []
    var on_wake := func(): woke.append(true)
    _panel.wake_tapped.connect(on_wake)
    _tap_stage(Vector2(32, 66) * 4)
    _check("the bed: to the bedside first", [beds, walked], [[], [Vector2i(3, 5)]])
    _arrive_at(Vector2i(3, 5))
    _check("by the bed: to bed", beds, [true])
    _tap_stage(Vector2(82, 126) * 4)
    _check("the door: walk to it", [went, walked], [[], [Vector2i(3, 5), Vector2i(4, 7)]])
    _arrive_at(Vector2i(4, 7))
    _check("at the door: it opens first (LLM-1233)", went, [])
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("at the door: the hall", went, ["hall"])
    # Their own figure in the doorway does not hide the door (code_review).
    var me: Node2D = _panel._holder("pc")
    var on_me: Vector2 = me.position + _panel.HIT_BOX.get_center()
    _check("the tap falls on their own figure", str(_panel.thing_at(on_me * 4).get("id", "")), "pc")
    _tap_stage(on_me * 4)
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("standing in the doorway: a tap on themself goes through", went, ["hall", "hall"])
    _check("the door is tagged", _panel._way_tag(Vector2(72, 120) * 4).get("text", ""), "To the hall")
    _panel.asleep = true
    _tap_stage(Vector2(32, 66) * 4)
    _check("asleep, the bed: woken", [woke, beds], [[true], [true]])
    # Asleep their figure lies on the bed: a tap on it wakes them (code_review).
    me.position = Vector2(32, 72)
    var in_bed: Vector2 = me.position + _panel.HIT_BOX.get_center()
    _tap_stage(in_bed * 4)
    _check("asleep, a tap on themself in bed: woken", woke, [true, true])
    _tap_stage(Vector2(88, 104) * 4)
    _check("asleep, the floor: walks there (the engine wakes them)", walked.back(), Vector2i(5, 6))
    _panel.asleep = false
    _panel.wake_tapped.disconnect(on_wake)


func _press(at: Vector2) -> InputEventMouseButton:
    var e := InputEventMouseButton.new()
    e.position = at
    e.pressed = true
    e.button_index = MOUSE_BUTTON_LEFT
    return e


## A tap on the stage at `at`: a press, then its release (a tap is known on
## release, LLM-1400).
func _tap_stage(at: Vector2) -> void:
    var e := _press(at)
    _panel._on_stage_input(e)
    var up := e.duplicate() as InputEventMouseButton
    up.pressed = false
    _panel._on_stage_input(up)


## LLM-1179: whoever works behind a stall's counter comes and goes by the door
## in its side: over the sill, out past the scene's edge, cut off at the door's
## front jamb, never fading. The door stands open while they are at it.
func _test_staff_use_the_side_door() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    var edge := float(StallScenes.SIZE.x)
    var sill: Vector2 = _panel._door_sill()
    var jamb := edge - float(StallScenes.DOORWAY["jamb"])
    _panel._swing_door(1.0)
    _check("nobody at the door: shut", _panel._side_door.visible, false)
    _check("the door's picture", str(_panel.room["door_art"]), str(_panel.room["sheet"]).replace("/stall_", "/stall_door_"))

    _world.placed_npcs["keeper"].set_meta("inside", false)
    _world.placed_npcs["keeper"].set_meta("inside_structure_id", "")
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("keeper")
    _check("out by the sill, then past the edge", ghost.get_meta("route_left"), [sill, _panel._beyond_door()])
    _panel._swing_door(1.0)
    _check("still shut as they set off", _panel._side_door.visible, false)
    var tween: Tween = ghost.get_meta("walking")
    tween.custom_step(ghost.position.distance_to(sill) / _panel.WALK_SPEED)
    _panel._swing_door(0.1)
    _check("part open as they reach it", [_panel._side_door.visible, _panel._side_door.frame], [true, 0])
    _panel._swing_door(1.0)
    _check("then open", _panel._side_door.frame, StallScenes.DOORWAY["frames"] - 1)
    tween.custom_step(0.5)
    _panel._swing_door(0.1)
    var cut: Control = ghost.get_node(_panel.DOOR_CUT)
    _check("past the sill, not faded", [ghost.position.x > sill.x, ghost.modulate.a], [true, 1.0])
    _check("cut off at the jamb", is_equal_approx(ghost.position.x + cut.position.x + cut.size.x, jamb), true)
    _finish_walk(ghost)
    _check("gone, out of sight", [ghost.is_queued_for_deletion(), ghost.position.x > edge], [true, true])
    ghost.free()
    _panel._swing_door(1.0)
    _check("the door shuts behind them", _panel._side_door.visible, false)

    # Back again, the same way; a greeting does not stop them in the doorway.
    _world.placed_npcs["keeper"].set_meta("inside", true)
    _world.placed_npcs["keeper"].set_meta("inside_structure_id", STALL)
    _panel.refresh()
    var keeper: Node2D = _panel._holder("keeper")
    _check("in from beyond the door", [keeper.position, keeper.modulate.a], [_panel._beyond_door(), 1.0])
    _panel.say("keeper", "Good day to you.")
    _check("speaking, they walk on in", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    _panel._swing_door(1.0)
    _check("at the counter, drawn whole", [keeper.position, keeper.has_node(_panel.DOOR_CUT), _panel._sprite_of(keeper) != null],
        [keeper.get_meta("home"), false, true])

    # Leaving again before they are over the sill: straight back out.
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _panel.refresh()
    _finish_walk(_panel._leaving("keeper"))
    _panel._leaving("keeper").free()
    _world.placed_npcs["keeper"].set_meta("inside", true)
    _panel.refresh()
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _panel.refresh()
    _check("caught outside the sill: no turning in", _panel._leaving("keeper").get_meta("route_left"), [_panel._beyond_door()])
    _panel.close()
    _panel.wares_hook = Callable()

    # Every stall's open door is in the package, and so is the smithy's.
    var t_hook: Callable = _panel.texture_hook
    _panel.texture_hook = Callable()
    for name in StallScenes.SHEETS:
        for tags in [[], ["smithy"]]:
            _assets()[STALL_ASSET] = {"name": name}
            _world.placed_objects[STALL].set_meta("tags", tags)
            var scene := StallScenes.scene_for(_world, _assets(), STALL)
            var door_art: Texture2D = _panel._texture(str(scene["door_art"]))
            _check("%s %s: the open door loads, all its frames" % [name, tags], door_art != null and door_art.get_size() == Vector2(
                StallScenes.DOORWAY["frame"].x * StallScenes.DOORWAY["frames"], StallScenes.DOORWAY["frame"].y) * StallScenes.DENSITY, true)
            _panel._textures.erase(str(scene["door_art"]))
    _panel.texture_hook = t_hook
    _done()


## The door swings through its steps as someone walks up, and is open by the
## time they are at the sill.
func _test_side_door_is_open_in_time() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("keeper")
    var tween: Tween = ghost.get_meta("walking")
    var seen := []
    while ghost.position.x < _panel._door_sill().x - 0.5:
        tween.custom_step(0.02)
        _panel._swing_door(0.02)
        if _panel._side_door.visible and not seen.has(_panel._side_door.frame):
            seen.append(_panel._side_door.frame)
    _check("each step of the swing, all before the sill", seen, range(StallScenes.DOORWAY["frames"]))
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A smith who leaves from the anvil goes round the counter's end to the door.
func _test_smith_leaves_round_the_counter() -> void:
    _open_smithy()
    var layout: Dictionary = StallScenes.TRADES["smithy"]
    var keeper: Node2D = _panel._tending()
    keeper.position = Vector2(layout["anvil"]["x"], layout["anvil"]["y"])
    var id := str(keeper.name)
    _world.placed_npcs[id].set_meta("inside", false)
    _world.placed_npcs[id].set_meta("inside_structure_id", "")
    _panel.refresh()
    var gate := Vector2(float(layout["counter_from"]) - _panel.GATE_IN, float(layout["keeper"]["y"]))
    _check("round the counter's end, then out", _panel._leaving(id).get_meta("route_left"),
        [gate, _panel._door_sill(), _panel._beyond_door()])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A lone keeper leaving shuts the stall, and the engine says so before it says
## they left: the window stays until they are out and the door has shut. It
## closes at once when the player walks away, and soon when the keeper only lay
## down inside.
func _test_shut_stall_waits_for_its_keeper() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    var catalog: Node = root.get_node("Catalog")
    catalog.assets[STALL_ASSET]["states"] = [
        {"state": "closed", "tags": ["unoccupied"]},
        {"state": "open", "tags": ["occupied"]},
    ]
    var stall: Node2D = _world.placed_objects[STALL]
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    var keeper: Node2D = _world.placed_npcs["keeper"]
    _at_tile("pc", _farmer(), Vector2i(8, 22))
    var shut := func() -> void:
        stall.set_meta("current_state", "open")
        keeper.set_meta("inside", true)
        keeper.set_meta("inside_structure_id", STALL)
        main._sync_interior()
        stall.set_meta("current_state", "closed")
        main._sync_interior()

    shut.call()
    _check("shut: still open for the keeper to leave", _panel.is_shutting(), true)
    keeper.set_meta("inside", false)
    keeper.set_meta("inside_structure_id", "")
    _panel._shut(_panel.SHUT_WAIT)
    var ghost: Node2D = _panel._leaving("keeper")
    _check("the keeper is on the way out", [ghost != null, _panel.is_open()], [true, true])
    main._sync_interior()
    _check("another sync leaves it", _panel.is_open(), true)
    _panel._door_swing = 1.0
    ghost.free()
    _panel._shut(0.1)
    _check("out, the door still open", _panel.is_open(), true)
    _panel._door_swing = 0.0
    _panel._shut(0.1)
    _check("the door shut: closed", _panel.is_open(), false)

    # The keeper went to bed in there.
    shut.call()
    _panel._shut(_panel.SHUT_WAIT / 2.0)
    _check("asleep inside: a moment", _panel.is_open(), true)
    _panel._shut(_panel.SHUT_WAIT)
    _check("then closed", _panel.is_open(), false)

    # The player walks away meanwhile.
    shut.call()
    _world.placed_npcs["pc"].position = Vector2(60, 60) * StallScenes.TILE
    main._sync_interior()
    _check("walking away closes it at once", _panel.is_open(), false)

    main.free()
    catalog.assets[STALL_ASSET].erase("states")
    _panel.wares_hook = Callable()
    _done()


## Someone else coming or going mid-entrance redraws everyone: a newcomer
## partway in carries on walking in from there — in front of the counter
## and behind it.
func _test_walk_in_survives_a_redraw() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _panel.open(STALL)
    _at_tile("first", _farmer(), pin + Vector2i(1, 1))
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.refresh()
    for id in ["first", "keeper"]:
        var h: Node2D = _panel._holder(id)
        (h.get_meta("walking") as Tween).custom_step(0.4)
    var part_way := {"first": _panel._holder("first").position, "keeper": _panel._holder("keeper").position}
    _at_tile("second", _farmer(), pin + Vector2i(-1, 1))
    _panel.refresh()
    for id in ["first", "keeper"]:
        var h: Node2D = _panel._holder(id)
        _check("%s: picked up where the redraw found them" % id, h.position, part_way[id])
        _check("%s: still walking in" % id, [h.has_meta("walking"), h.has_meta("entering")], [true, true])
        # Behind the counter they come in by the side door, not fading.
        _check("%s: still fading in" % id, h.modulate.a < 1.0, id == "first")
        _finish_walk(h)
        _check("%s: at their spot" % id, h.position, h.get_meta("home"))
        _check("%s: in" % id, [h.modulate.a, h.has_meta("entering")], [1.0, false])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## Leave, come back before the way out is over, leave again: one person
## walking out, never two.
func _test_leave_return_leave() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    var buyer := _at_tile("buyer", _farmer(), pin)
    _panel.open(STALL)
    buyer.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    _panel.refresh()
    _check("walking out", _leavers(), [_panel.LEAVING_PREFIX + "buyer"])
    _panel.say("buyer", "Oh — one more thing.")
    _check("a line on the way out", _panel._leaving("buyer").get_node_or_null(_panel.BUBBLE_NODE) != null, true)
    _at_tile("other", _farmer(), pin + Vector2i(1, 1))
    _panel.refresh()
    _check("a redraw leaves the line on them", _panel._leaving("buyer").get_node_or_null(_panel.BUBBLE_NODE) != null, true)
    buyer.remove_meta("walking")
    _panel.refresh()
    _check("back: nobody walking out", _leavers(), [])
    _check("back: drawn again", _panel._holder("buyer") != null, true)
    _check("back: with their line", _panel._holder("buyer").get_node_or_null(_panel.BUBBLE_NODE) != null, true)
    buyer.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    _panel.refresh()
    _check("gone again: one walking out", _leavers(), [_panel.LEAVING_PREFIX + "buyer"])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_leaver_takes_their_bubble() -> void:
    _clear_people()
    _place_stall()
    var pin := Vector2i(8, 21)
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    var buyer := _at_tile("buyer", _farmer(), pin)
    _panel.open(STALL)
    _panel.say("buyer", "Good day to you.")
    buyer.set_meta("walking", {"path": [Vector2(40 * 32, 40 * 32)]})
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("buyer")
    _check("the line goes with them", ghost != null and ghost.get_node_or_null(_panel.BUBBLE_NODE) != null, true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A stall open with its keeper behind the counter and `buyer` at it; the
## shelf (asked for through the hook) holds apples. Returns the shelf-asks log.
func _stall_with_buyer(pin_offset := Vector2i(1, 1)) -> Array:
    _clear_people()
    _place_stall()
    var asked := []
    _panel.close()
    _panel.wares_hook = func(sid: String) -> Array:
        asked.append(sid)
        return [{"item": "apples", "stock": "plenty"}]
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _at_tile("buyer", _farmer(), Vector2i(8, 21) + pin_offset)
    _panel.open(STALL)
    return asked


func _sale(seller: String, buyer: String, item := "apples", state := "accepted", qty := 3, eaten := false) -> Dictionary:
    return {"seller_id": seller, "buyer_id": buyer, "item": item, "qty": qty, "terminal_state": state,
        "consume_now": eaten}


## A smithy-tagged stall open with the keeper behind the counter and a buyer
## at the pin, selling a pile and a few.
func _open_smithy() -> void:
    _clear_people()
    _place_stall()
    _world.placed_objects[STALL].set_meta("tags", ["smithy"])
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array:
        return [{"item": "nail", "stock": "plenty"}, {"item": "skillet", "stock": "few"}]
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _at_tile("buyer", _farmer(), Vector2i(8, 21) + Vector2i(1, 1))
    _panel.open(STALL)


## LLM-763: everything in the window follows the scene's layout — the
## smithy's keeper, customers, goods and counter sit on its selling side.
func _test_smithy_layout() -> void:
    _open_smithy()
    var layout: Dictionary = StallScenes.TRADES["smithy"]
    var keeper: Node2D = _panel._tending()
    _check("the keeper at the smithy's spot", keeper.position, Vector2(layout["keeper"]["x"], layout["keeper"]["y"]))
    var buyer: Node2D = _panel._people.get_node("buyer")
    var spot_xs := []
    for s in layout["spots"]:
        spot_xs.append(float(s["x"]))
    _check("the buyer at one of the smithy's spots", spot_xs.has(buyer.position.x), true)
    var pile: Node2D = _panel._goods_back.get_child(0)
    _check("the pile on the smithy's first floor slot", pile.position.x, float(layout["floor_slots"][0]))
    var few: Node2D = _panel._goods_front.get_child(0)
    _check("the few on the smithy's first counter slot", few.position.x, float(layout["counter_slots"][0]))
    _check("the smithy's counter picture", _panel.room["counter"], str(_panel.room["sheet"]).replace("/stall_", "/stall_counter_"))
    # A sale to someone not drawn: set down at the keeper's spot, not the
    # plain stall's.
    _panel.on_pay_resolved(_sale("keeper", "somebody-past-the-spots", "nail"))
    _check("not drawn: at the smithy keeper's spot", float((_panel._handoff_now["stop"] as Vector2).x), float(layout["keeper"]["x"]))
    _finish_handoff()
    # A customer walking away leaves by the selling side's nearer edge.
    var middle: float = (float(layout["counter_from"]) + layout["size"].x) / 2.0
    _check("the doorway from the left of the selling side", _panel._doorway(Vector2(middle - 10, 106), false).x < middle - 10, true)
    _check("the doorway from the right of it", _panel._doorway(Vector2(middle + 10, 106), false).x > middle + 10, true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A smithy open with a farmer-base keeper and the given hands behind the
## counter, the given customers at the pin, its shelf, and the batch in the
## works (`making`).
func _open_smithy_crew(hands: Array, customers: Array, making: Array = [], progress: Dictionary = {}) -> void:
    _clear_people()
    _place_stall()
    _world.placed_objects[STALL].set_meta("tags", ["smithy"])
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Dictionary:
        return {"wares": [{"item": "nail", "stock": "plenty"}], "making": making, "making_progress": progress}
    _panel._work = _panel._no_work()
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    for id in hands:
        _person(id, _farmer(), STALL)
    var i := 0
    for id in customers:
        _at_tile(id, _farmer(), Vector2i(8, 21) + Vector2i(i - 1, 1))
        i += 1
    _panel.open(STALL)


func _anim(holder: Node2D) -> StringName:
    return _panel._sprite_of(holder).animation


## Run a hand's turns until they set off for the bellows (bounded).
func _send_to_bellows(hand: Node2D) -> bool:
    for i in 60:
        hand.set_meta("turn_left", 0.0)
        _panel._hands_turn(0.01)
        if hand.has_meta("bellows"):
            return true
        _finish_walk(hand)
    return false


## LLM-764: now and then a farmer-base hand works the bellows; each pull down
## flares the forge fire; one hand at a time; speech stops the pull.
func _test_smithy_bellows() -> void:
    _open_smithy_crew(["hand", "hand2"], [])
    var layout: Dictionary = StallScenes.TRADES["smithy"]
    var bellows := Vector2(layout["bellows"]["x"], layout["bellows"]["y"])
    _check("the fire's glow laid over the fire, dark", [_panel._fire.visible, _panel._fire.position, _panel._fire.modulate.a], [true, Vector2(layout["fire"].position), 0.0])
    _check("the glow is the fire's size in art px", _panel._fire.texture.get_size(), Vector2(layout["fire"].size))
    var art: Dictionary = layout["bellows_art"]
    _check("the bellows drawn where they were cut, open", [_panel._bellows_art.texture != null, _panel._bellows_art.position, _panel._bellows_art.frame, _panel._bellows_art.hframes],
        [true, Vector2(art["x"], art["y"]), 0, 2])
    _check("the staff are drawn in depth order", _panel._staff.y_sort_enabled, true)
    var hand: Node2D = _panel._staff.get_node("hand")
    var other: Node2D = _panel._staff.get_node("hand2")
    var home: Vector2 = hand.get_meta("home")
    _panel._bustle_rng.seed = 7
    _check("a hand sets off for the bellows", _send_to_bellows(hand), true)
    _check("walking there", hand.has_meta("walking"), true)
    _finish_walk(hand)
    _check("at the bellows, pulling, facing them", [hand.position, hand.has_meta("pulling"), _anim(hand)], [bellows, true, &"north_haul"])
    var seconds := float(hand.get_meta("pulling"))
    _check("for a few seconds", seconds >= _panel.PULL_MIN and seconds <= _panel.PULL_MAX, true)

    # Each pull down flares the fire, once per stroke; it dies down after.
    _panel._sprite_of(hand).frame = 1
    _panel._hands_turn(0.01)
    _check("the pull down flares the fire and presses the bellows", [_panel._flare, _panel._bellows_art.frame], [1.0, 1])
    _panel._flare = 0.5
    _panel._hands_turn(0.01)
    _check("once per stroke", _panel._flare, 0.5)
    _panel._sprite_of(hand).frame = 0
    _panel._hands_turn(0.01)
    _check("the pull up opens the bellows", _panel._bellows_art.frame, 0)
    _panel._sprite_of(hand).frame = 1
    _panel._hands_turn(0.01)
    _check("the next stroke flares it again", _panel._flare, 1.0)
    _panel._process(_panel.FLARE_SECONDS / 2.0)
    _check("the glow fading, never under the flicker", [is_equal_approx(_panel._flare, 0.5), is_equal_approx(_panel._fire.modulate.a, maxf(0.5 * _panel.FLARE_ALPHA, _panel._flicker))], [true, true])

    # One hand at the bellows at a time.
    var went := false
    for i in 30:
        other.set_meta("turn_left", 0.0)
        _panel._hands_turn(0.01)
        went = went or other.has_meta("bellows")
        _finish_walk(other)
    _check("the other hand never goes while one pulls", went, false)

    # Time up: back to their spot, facing the customers.
    _panel._sprite_of(hand).frame = 1
    _panel._hands_turn(0.01)
    _check("mid-stroke: the bellows pressed", _panel._bellows_art.frame, 1)
    _panel._hands_turn(_panel.PULL_MAX + 1.0)
    _check("time up: walking back, the bellows left open", [hand.has_meta("pulling"), hand.has_meta("bellows"), hand.has_meta("walking"), _panel._bellows_art.frame], [false, false, true, 0])
    _finish_walk(hand)
    _check("back at their spot facing the customers", [hand.position, _anim(hand)], [home, &"south_idle"])

    # Speech stops a pull where they stand; they walk back at their next turn.
    _check("off again", _send_to_bellows(hand), true)
    _finish_walk(hand)
    _panel.say("hand", "Hot work, this.")
    _check("speaking stops the pull, facing the customers", [hand.has_meta("pulling"), _anim(hand), hand.position], [false, &"south_idle", bellows])
    _check("holding it, the bellows still theirs", [float(hand.get_meta("turn_left")), hand.has_meta("bellows")], [_panel.SPEAK_HOLD, true])
    _panel._hands_turn(_panel.SPEAK_HOLD + 0.1)
    _check("then walks back", [hand.has_meta("walking"), hand.has_meta("bellows")], [true, false])
    _finish_walk(hand)
    _check("to their spot", hand.position, home)

    # Speech on the way there stops them too.
    _check("off once more", _send_to_bellows(hand), true)
    _panel.say("hand", "Coming.")
    _check("speech on the way: stopped, facing the customers", [hand.has_meta("walking"), _anim(hand)], [false, &"south_idle"])

    # A redraw mid-pull: they walk back from the bellows.
    _panel._hands_turn(_panel.SPEAK_HOLD + 0.1)
    _finish_walk(hand)
    _check("and once more", _send_to_bellows(hand), true)
    _finish_walk(hand)
    _at_tile("newcomer", _farmer(), Vector2i(8, 21) + Vector2i(0, 1))
    _panel.refresh()
    hand = _panel._staff.get_node("hand")
    _check("a redraw mid-pull: from the bellows, walking back", [hand.position, hand.has_meta("walking"), hand.has_meta("hand")], [bellows, true, true])
    _finish_walk(hand)
    _check("to their spot", hand.position, home)

    # A one-sheet pack sprite never pulls; a stall without bellows has no glow.
    var pack := _pack_holder()
    _check("a pack hand cannot pull", _panel._can_work(pack, layout["bellows"], "pull"), false)
    pack.free()
    _open_smithy_crew([], [])
    # Nobody pulls: the fire still flickers, low, the glow changing as it goes.
    var seen := {}
    var low := true
    for i in 40:
        _panel._process(_panel.FLICKER_STEP_MAX)
        var a: float = _panel._fire.modulate.a
        low = low and a >= _panel.FLICKER_MIN and a <= _panel.FLICKER_MAX
        seen[snappedf(a, 0.001)] = true
    _check("nobody pulls: the fire flickers low", [_panel._fire.visible, low, seen.size() > 5, _panel._bellows_art.frame], [true, true, true, 0])
    _world.placed_objects[STALL].set_meta("tags", [])
    _panel.close()
    _panel.open(STALL)
    _check("a plain stall: no glow, no bellows", [_panel._fire.visible, _panel._bellows_art.texture == null], [false, true])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## A pack-sprite person's holder, off the stage.
func _pack_holder() -> Node2D:
    var holder := Node2D.new()
    holder.add_child(_panel._sprite(_pack()))
    return holder


## LLM-1248, LLM-1256: while a batch is in the works its one piece lies in
## the fire, the tongs in it. Between customers a farmer-base keeper goes to
## it: out after a short heat (a hand called to the bellows), glowing to the
## anvil and hammered (a ring and sparks at each blow, cooling, taking the
## batch's shape halfway), heated and hammered again, then back in the fire
## and back to the counter, with no quench. When the batch lands they go for
## it at once: out of the fire, two dips in the tub (a hiss and a big cloud
## each), held under while steam rises, then carried to the counter and set
## down, where it lies a while. No batch, no forge work.
func _test_smithy_forge_cycle() -> void:
    _open_smithy_crew(["hand"], [], [])
    var layout: Dictionary = StallScenes.TRADES["smithy"]
    var forge := Vector2(layout["forge"]["x"], layout["forge"]["y"])
    var anvil := Vector2(layout["anvil"]["x"], layout["anvil"]["y"])
    var keeper: Node2D = _panel._tending()
    var hand: Node2D = _panel._staff.get_node("hand")
    var home: Vector2 = keeper.get_meta("home")
    var gate := Vector2(float(layout["counter_from"]) - _panel.GATE_IN, home.y)
    _check("to the forge: round the counter's end", _panel._route(keeper, forge), [gate, forge])
    _panel._bustle_rng.seed = 11
    _panel._work_lies(0.01)
    var went := false
    for i in 60:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
        went = went or keeper.has_meta("forge")
        _finish_walk(keeper)
    _check("no batch in the works: nothing in the fire, no forge work", [_panel._work["where"], went], ["", false])

    _open_smithy_crew(["hand"], [], ["horseshoe"], {"horseshoe": 0.1})
    keeper = _panel._tending()
    hand = _panel._staff.get_node("hand")
    _panel._work_lies(0.01)
    _check("a batch in the works: its piece in the fire, a bar, hot", _panel._work,
        {"where": "fire", "stage": 0, "heat": 1.0, "item": "horseshoe", "made": 0.0, "done": false, "quenched": false})
    _panel._show_work()
    _check("the tongs lying in the fire, the piece in them", [_panel._fire_tongs.visible, _panel._fire_piece.visible, _panel._held.visible], [true, true, false])
    _listen()
    _panel._bustle_rng.seed = 11
    _check("the keeper goes to it", _start_forge(keeper), true)
    _check("to the fire for it", [keeper.get_meta("forge"), _panel._work["where"]], ["to_fire", "fire"])
    _finish_walk(keeper)
    _check("at the forge, the work in the coals", [keeper.position, keeper.get_meta("forge"), _anim(keeper)], [forge, "heat", &"west_tongs"])
    _check("a short heat", float(keeper.get_meta("forge_left")), _panel.REHEAT)
    _check("a hand called to the bellows", hand.has_meta("bellows"), true)
    _panel._show_work()
    _check("the pose draws the tongs; the work at their jaw", [_panel._held.get_node("Tongs").visible, _panel._held.get_node("Piece").visible], [false, true])
    _panel._bustle(_panel.REHEAT + 0.01)
    _check("hot: out of the fire, to the anvil", [float(_panel._work["heat"]), keeper.get_meta("forge"), keeper.has_meta("walking")], [1.0, "to_anvil", true])
    _panel._show_work()
    _check("carried hanging in the tongs", [_panel._held.get_parent() == keeper, _panel._held.get_node("Tongs").visible, _panel._held.get_node("Piece").visible], [true, true, true])
    _finish_walk(keeper)
    _check("at the anvil, hammering", [keeper.position, keeper.get_meta("forge"), _anim(keeper)], [anvil, "smith", &"west_smith"])

    # A ring and sparks as each blow lands; none between.
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    var flying: Array = []
    var heard: Array = []
    for frame in [0, 1, 2, 2, 3, 4, 0, 1, 2]:
        spr.frame = frame
        _panel._bustle(0.01)
        heard.append(_knocks.size())
        flying.append(_panel._fx.get_child_count())
    _check("a ring on reaching the strike frame, not while on it or on the others", heard, [0, 0, 1, 1, 1, 1, 1, 1, 2])
    _check("the anvil's sound", _knocks, [_panel.SMITH_SOUND, _panel.SMITH_SOUND])
    _check("sparks with each blow", [flying[1], flying[2], flying[8]], [0, _panel.SPARKS, 2 * _panel.SPARKS])
    _check("hammering, the work cools", float(_panel._work["heat"]) < 1.0, true)

    # The batch further along: halfway through the heat, the work takes its
    # shape.
    _set_batch(["horseshoe"], {"horseshoe": 0.5})
    var total: float = float(keeper.get_meta("forge_total"))
    _check("before the half: still a bar", [_panel._work["stage"], _panel._work_piece()], [0, "bar"])
    _panel._bustle(float(keeper.get_meta("forge_left")) - total / 2.0 + 0.01)
    _check("halfway, the batch half done: drawn rough", [_panel._work["stage"], _panel._work_piece()], [1, "rough"])
    _panel._bustle(total)
    _check("the heat's hammering done: back to the fire", keeper.get_meta("forge"), "to_fire")
    _finish_walk(keeper)
    _check("into the fire again", [keeper.position, keeper.get_meta("forge")], [forge, "heat"])
    _panel._bustle(_panel.HEAT_MAX + 0.1)
    _finish_walk(keeper)
    _set_batch(["horseshoe"], {"horseshoe": 0.8})
    total = float(keeper.get_meta("forge_total"))
    _panel._bustle(total / 2.0 + 0.01)
    _check("the batch near done: the item being made", [_panel._work["stage"], _panel._work_piece()], [2, "horseshoe"])
    _panel._bustle(total)
    _check("two heats: back to lay it in the fire", keeper.get_meta("forge"), "to_rest")
    _finish_walk(keeper)
    _check("laying it in the coals", [keeper.position, keeper.get_meta("forge"), _anim(keeper)], [forge, "rest", &"west_tongs"])
    _panel._bustle(_panel.REST_SECONDS + 0.01)
    _check("left in the fire, back to the counter", [_panel._work["where"], keeper.has_meta("forge"), keeper.has_meta("walking")], ["fire", false, true])
    _check("no quench while the batch runs", _knocks.has(_panel.QUENCH_SOUND), false)
    _finish_walk(keeper)
    _check("at their spot, facing the customers", [keeper.position, _anim(keeper)], [home, &"south_idle"])
    _panel._show_work()
    _check("the tongs and the piece in the fire, nothing in hand", [_panel._fire_tongs.visible, _panel._fire_piece.visible, _panel._held.visible], [true, true, false])

    # The batch lands: the piece finished, the keeper goes for it at once.
    _set_batch([], {})
    _panel._work_lies(0.01)
    _check("the batch landed: the piece finished", [_panel._work["done"], _panel._work["stage"]], [true, 2])
    _panel._bustle_left = 10.0
    _panel._bustle(0.01)
    _check("they go for it at once", keeper.get_meta("forge"), "to_fire")
    _finish_walk(keeper)
    _panel._bustle(_panel.REHEAT + 0.01)
    _check("out of the fire, to the tub", keeper.get_meta("forge"), "to_quench")
    _finish_walk(keeper)
    _check("at the forge spot, quenching", [keeper.position, keeper.get_meta("forge"), _anim(keeper), float(keeper.get_meta("forge_left"))],
        [forge, "quench", &"west_quench", _panel.QUENCH_SECONDS])
    spr = _panel._sprite_of(keeper)
    _knocks = []
    spr.frame = 0
    _panel._bustle(0.01)
    _check("held over the water: quiet", _knocks, [])
    spr.frame = _panel.QUENCH_PLUNGE_FRAME
    var before: int = _panel._fx.get_child_count()
    _panel._bustle(0.01)
    _check("the first dip: a hiss, a big cloud, still glowing", [_knocks, _panel._fx.get_child_count() - before, float(_panel._work["heat"]) > 0.0],
        [[_panel.QUENCH_SOUND], roundi(_panel.STEAM_PUFFS * _panel.QUENCH_STEAM), true])
    spr.frame = 2
    _panel._bustle(0.01)
    _panel._bustle(0.01)
    _check("not again while it is under", _knocks.size(), 1)
    spr.frame = 0
    _panel._bustle(0.01)
    spr.frame = _panel.QUENCH_PLUNGE_FRAME
    _panel._bustle(0.01)
    _check("the second dip: a hiss, black, held under", [_knocks.size(), float(_panel._work["heat"]), spr.is_playing(), spr.frame],
        [2, 0.0, false, _panel.QUENCH_PLUNGE_FRAME])
    before = _panel._fx.get_child_count()
    _panel._bustle(_panel.WISP_SECONDS + 0.01)
    _check("steam rising off the water", _panel._fx.get_child_count() > before, true)
    spr.frame = 0
    _panel._bustle(0.01)
    spr.frame = _panel.QUENCH_PLUNGE_FRAME
    _panel._bustle(0.01)
    _check("no more dips", _knocks.size(), 2)
    _panel._bustle(_panel.QUENCH_SECONDS)
    _check("quenched: carried to the counter", [keeper.get_meta("forge"), keeper.has_meta("walking"), _panel._work["where"]], ["to_counter", true, "hand"])
    _panel._show_work()
    _check("hanging in the tongs", [_panel._held.get_parent() == keeper, _panel._held.get_node("Piece").visible], [true, true])
    _finish_walk(keeper)
    _check("set down on the counter", [_panel._laid != null, str(_panel._laid.name) if _panel._laid != null else "", _panel._work["where"], keeper.has_meta("forge")],
        [true, "laid_horseshoe", "", false])
    _check("at their spot, facing the customers", [keeper.position, _anim(keeper)], [home, &"south_idle"])
    _panel._show_work()
    _check("nothing in the fire, on the anvil or in hand", [_panel._fire_tongs.visible, _panel._anvil_piece.visible, _panel._held.visible], [false, false, false])
    var laid: Node2D = _panel._laid
    _panel._laid_lies(_panel.LAID_SECONDS + 0.01)
    _check("it lies a while, then fades", [_panel._laid == null, is_instance_valid(laid)], [true, true])
    (laid.get_meta("tween") as Tween).custom_step(_panel.LAID_FADE + 0.1)
    _check("faded away", laid.is_queued_for_deletion(), true)

    # Not while a customer waits at the counter.
    _open_smithy_crew([], ["buyer"], ["horseshoe"])
    keeper = _panel._tending()
    _panel._work_lies(0.01)
    _panel._bustle_rng.seed = 11
    went = false
    for i in 60:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
        went = went or keeper.has_meta("forge")
        _finish_walk(keeper)
    _check("a customer waiting: the keeper stays at the counter", went, false)
    var pack := _pack_holder()
    _check("a pack keeper cannot do the forge work", _panel._can_work(pack, layout["forge"], "tongs"), false)
    pack.free()
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-1248: the keeper called away puts the work down where it is — in the
## coals it stays (the tongs lying in it) and heats; in the tongs it goes on
## the anvil and cools — and next time takes it up from there. A redraw
## carries the work on. LLM-1256: the batch landing with the piece on the
## anvil, they fetch it to the tub; nobody to quench it, it is cleared.
func _test_smithy_forge_interrupted() -> void:
    _open_smithy_crew([], [], ["horseshoe"])
    var layout: Dictionary = StallScenes.TRADES["smithy"]
    var forge := Vector2(layout["forge"]["x"], layout["forge"]["y"])
    var keeper: Node2D = _panel._tending()
    _panel._work_lies(0.01)
    _panel._bustle_rng.seed = 11
    _check("off to the forge", _start_forge(keeper), true)

    # A redraw on the way: on from there.
    (keeper.get_meta("walking") as Tween).custom_step(1.0)
    var was_at := keeper.position
    _toggle_pc()
    keeper = _panel._tending()
    _check("a redraw on the way: on from there, still bound for the fire", [keeper.position, keeper.get_meta("forge"), keeper.has_meta("walking")], [was_at, "to_fire", true])
    _finish_walk(keeper)
    _panel._bustle(0.5)
    var left: float = float(keeper.get_meta("forge_left"))
    _toggle_pc()
    keeper = _panel._tending()
    _check("a redraw at the fire: still heating, the time it had left", [keeper.position, keeper.get_meta("forge"), float(keeper.get_meta("forge_left")), _anim(keeper)],
        [forge, "heat", left, &"west_tongs"])

    # A customer comes while the work is in the coals: it stays there.
    _at_tile("buyer", _farmer(), Vector2i(8, 21) + Vector2i(1, 1))
    _panel.refresh()
    keeper = _panel._tending()
    _panel._bustle(0.01)
    _check("a customer: back to the counter, the work left in the fire", [keeper.has_meta("forge"), keeper.has_meta("walking"), _panel._work["where"]], [false, true, "fire"])
    _panel._show_work()
    _check("the tongs lying in the fire, the work in them", [_panel._fire_tongs.visible, _panel._fire_piece.visible, _panel._held.visible], [true, true, false])
    _panel._work["heat"] = 0.5
    _panel._work_lies(_panel.HEAT_MIN)
    _check("it heats there", float(_panel._work["heat"]), 1.0)
    _finish_walk(keeper)
    _world.placed_npcs["buyer"].free()
    _world.placed_npcs.erase("buyer")
    _panel.refresh()
    keeper = _panel._tending()

    # Next time: back to the fire for it, a short heat.
    _check("taking it up again", _start_forge(keeper), true)
    _check("back to the fire for it", [keeper.get_meta("forge"), _panel._work["where"]], ["to_fire", "fire"])
    _finish_walk(keeper)
    _check("taken out after a short heat", [_panel._work["where"], float(keeper.get_meta("forge_left"))], ["hand", _panel.REHEAT])
    _panel._bustle(_panel.REHEAT + 0.01)
    _finish_walk(keeper)
    _check("hammering", keeper.get_meta("forge"), "smith")

    # Speech at the anvil: the work laid on it, cooling.
    _panel.say("keeper", "With you directly.")
    _check("speaking: back to the counter, the work on the anvil", [keeper.has_meta("forge"), keeper.has_meta("walking"), _panel._work["where"]], [false, true, "anvil"])
    _panel._show_work()
    _check("drawn on the anvil", [_panel._anvil_piece.visible, _panel._fire_tongs.visible, _panel._held.visible], [true, false, false])
    var hot: float = float(_panel._work["heat"])
    _panel._work_lies(1.0)
    _check("cooling there", float(_panel._work["heat"]) < hot, true)
    _finish_walk(keeper)

    # Next time: fetched from the anvil, then to the fire.
    _check("taking it up again", _start_forge(keeper), true)
    _check("to the anvil for it", keeper.get_meta("forge"), "fetch")
    _finish_walk(keeper)
    _check("there, takes it, to the fire", [keeper.get_meta("forge"), _panel._work["where"]], ["to_fire", "hand"])

    # A sale on the way: the work laid on the anvil.
    _panel.on_pay_resolved(_sale("keeper", "pc", "nail"))
    _check("a sale: off the forge work, the work on the anvil", [keeper.has_meta("forge"), _panel._work["where"]], [false, "anvil"])
    _finish_handoff()
    _finish_walk(keeper)

    # The batch lands with it on the anvil, still hot: fetched, to the tub.
    _set_batch([], {})
    _panel._work["heat"] = 0.8
    _panel._work_lies(0.01)
    _panel._bustle(0.01)
    _check("the batch landed: they fetch it at once", keeper.get_meta("forge"), "fetch")
    _finish_walk(keeper)
    _check("still hot: from the anvil straight to the tub", keeper.get_meta("forge"), "to_quench")
    _panel.say("keeper", "Wait.")
    _finish_walk(keeper)
    _panel._work_lies(_panel.COOL_SECONDS * 2.0)
    _check("gone black on the anvil, still to be quenched", [_panel._work["where"], float(_panel._work["heat"]), _panel._work["done"]], ["anvil", 0.0, true])
    _panel._bustle(0.01)
    _finish_walk(keeper)
    _check("black: by the fire first", keeper.get_meta("forge"), "to_fire")
    _panel.say("keeper", "Hold.")
    _check("called away cold, never quenched: on the anvil, not the counter", [_panel._work["where"], _panel._laid, _panel._work["quenched"]],
        ["anvil", null, false])
    _finish_walk(keeper)
    _panel._bustle(0.01)
    _finish_walk(keeper)
    _check("fetched again: by the fire", keeper.get_meta("forge"), "to_fire")
    _finish_walk(keeper)
    _check("a full heat", float(keeper.get_meta("forge_left")) >= _panel.HEAT_MIN, true)
    _panel._bustle(_panel.HEAT_MAX + 0.1)
    _check("hot: to the tub, no more hammering", keeper.get_meta("forge"), "to_quench")

    # The keeper gone with a finished piece about: nobody to quench it.
    _panel.say("keeper", "Off now.")
    _finish_walk(keeper)
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _world.placed_npcs["keeper"].set_meta("inside_structure_id", "")
    _panel.refresh()
    _panel._work_lies(0.01)
    _check("nobody to quench it: cleared", _panel._work["where"], "")
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-1248, LLM-1256 (code_review): the shape never goes back and changes
## only under the hammer; a piece first seen mid-batch is shaped as far along
## as it is; a quench interrupted after the first dip goes back on the anvil,
## after the last onto the counter; the last dip goes in, once, even with the
## frames skipped; redraws carry the dips, the hold under the water and the
## walk to the counter; the batch landing mid-hammering ends at the tub; a
## new batch after starts a new bar. The new sheets load.
func _test_smithy_forge_holes() -> void:
    _open_smithy_crew([], [], ["horseshoe"], {"horseshoe": 0.5})
    var keeper: Node2D = _panel._tending()
    _check("the flames, tongs and work sheets load", [_panel._flames.texture != null, _panel._fire_tongs.texture != null,
        (_panel._held.get_node("Tongs") as Sprite2D).texture != null], [true, true, true])
    _panel._work_lies(0.01)
    _check("first seen mid-batch: shaped as far along as it is", _panel._work["stage"], 1)
    _set_batch(["horseshoe"], {"horseshoe": 0.9})
    _panel._work_lies(1.0)
    _check("lying in the fire it keeps its shape", _panel._work["stage"], 1)
    _panel._bustle_rng.seed = 11

    # Under the hammer it takes the batch's shape; a lower reading after
    # never takes it back.
    _check("off to the forge", _start_forge(keeper), true)
    _finish_walk(keeper)
    _panel._bustle(_panel.REHEAT + 0.01)
    _finish_walk(keeper)
    var total: float = float(keeper.get_meta("forge_total"))
    _panel._bustle(total / 2.0 + 0.01)
    _check("hammered: the item", _panel._work["stage"], 2)
    _set_batch(["horseshoe"], {"horseshoe": 0.2})
    _panel._bustle(0.01)
    _check("never back to an earlier shape", _panel._work["stage"], 2)

    # The batch lands mid-hammering: after this heat, to the tub.
    _set_batch([], {})
    _panel._work_lies(0.01)
    _panel._bustle(total)
    _check("the batch landed at the anvil: to the tub", keeper.get_meta("forge"), "to_quench")
    _finish_walk(keeper)
    _listen()
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    spr.frame = 0
    _panel._bustle(0.01)
    spr.frame = _panel.QUENCH_PLUNGE_FRAME
    _panel._bustle(0.01)
    _check("the first dip", [_knocks.size(), float(_panel._work["heat"]) > 0.0], [1, true])

    # A redraw in the tub after the first dip: one dip to go.
    _toggle_pc()
    keeper = _panel._tending()
    spr = _panel._sprite_of(keeper)
    _check("a redraw in the tub: still quenching, one dip done", [keeper.get_meta("forge"), int(keeper.get_meta("forge_dips"))], ["quench", 1])
    spr.frame = _panel.QUENCH_PLUNGE_FRAME
    _panel._bustle(0.01)
    _check("not a dip until it comes up", _knocks.size(), 1)

    # Called away after the first dip: not quenched yet, on the anvil; cooled
    # by the dip, by the fire again before the tub.
    _panel.say("keeper", "Mm?")
    _check("between the dips: on the anvil", [_panel._work["where"], _panel._work["done"], _panel._laid], ["anvil", true, null])
    _finish_walk(keeper)
    _panel._work["heat"] = 0.1
    _panel._bustle(0.01)
    _finish_walk(keeper)
    _check("cooled by the dip: by the fire first", keeper.get_meta("forge"), "to_fire")
    _finish_walk(keeper)
    _panel._bustle(_panel.HEAT_MAX + 0.1)
    _check("then the tub", keeper.get_meta("forge"), "to_quench")
    _finish_walk(keeper)

    # Neither dip seen on the plunge frame: the last goes in when the time is
    # up, held a while; once.
    _knocks = []
    spr = _panel._sprite_of(keeper)
    spr.frame = 0
    _panel._bustle(_panel.QUENCH_SECONDS + 0.1)
    _check("time up without a plunge: in now, black, held in the water", [_knocks, float(_panel._work["heat"]), keeper.get_meta("forge"), float(keeper.get_meta("forge_left"))],
        [[_panel.QUENCH_SOUND], 0.0, "quench", _panel.QUENCH_AFTER])
    _toggle_pc()
    keeper = _panel._tending()
    spr = _panel._sprite_of(keeper)
    _check("a redraw held under: still under, still", [keeper.get_meta("forge"), spr.is_playing(), spr.frame], ["quench", false, _panel.QUENCH_PLUNGE_FRAME])
    _panel._bustle(_panel.QUENCH_AFTER + 0.1)
    _check("then to the counter, no second hiss", [_knocks.size(), keeper.get_meta("forge")], [1, "to_counter"])
    (keeper.get_meta("walking") as Tween).custom_step(0.3)
    _toggle_pc()
    keeper = _panel._tending()
    _check("a redraw carrying it: still bound for the counter", [keeper.get_meta("forge"), keeper.has_meta("walking")], ["to_counter", true])

    # Called away carrying it, quenched: set on the counter all the same.
    _panel.say("keeper", "Here.")
    _check("quenched and called away: on the counter", [_panel._laid != null, _panel._work["where"], keeper.has_meta("forge")], [true, "", false])
    _finish_walk(keeper)

    # A new batch: a new bar in the fire.
    _set_batch(["horseshoe"], {"horseshoe": 0.0}, {"horseshoe": 1000.0})
    _panel._work_lies(0.01)
    _check("a new batch: a bar in the fire", [_panel._work["where"], _panel._work["stage"], _panel._work["done"]], ["fire", 0, false])

    # Two keepers' horseshoes: one lands between reads while the other, further
    # on by the next read, keeps the good in the works and its progress rising.
    _set_batch(["horseshoe"], {"horseshoe": 0.6}, {"horseshoe": 1000.0})
    _panel._work_lies(0.01)
    _check("the landing it was begun after is not its own", _panel._work["done"], false)
    _set_batch(["horseshoe"], {"horseshoe": 0.65}, {"horseshoe": 2000.0})
    _panel._work_lies(0.01)
    _check("a batch of the good landed, progress still rising: finished", [_panel._work["done"], _panel._work["stage"]], [true, 2])
    _panel._bustle(0.01)
    _finish_walk(keeper)
    _panel._bustle(_panel.REHEAT + 0.01)
    _finish_walk(keeper)
    _panel._bustle(_panel.QUENCH_SECONDS + 0.1)
    _panel._bustle(_panel.QUENCH_AFTER + 0.1)
    _finish_walk(keeper)
    _check("quenched and set on the counter", [_panel._laid != null, _panel._work["where"], keeper.has_meta("forge")], [true, "", false])
    _panel._work_lies(0.01)
    _check("then the other batch's piece in the fire", [_panel._work["where"], _panel._work["stage"], _panel._work["done"], _panel._work["made"]],
        ["fire", 1, false, 2000.0])

    # The keeper goes while the work is in their tongs: laid on the anvil.
    _check("and again", _start_forge(keeper), true)
    _finish_walk(keeper)
    _panel._bustle(_panel.REHEAT + 0.01)
    _finish_walk(keeper)
    _panel._show_work()
    _check("the work rides on the keeper", _panel._held.get_parent() == keeper, true)
    _world.placed_npcs["keeper"].set_meta("inside", false)
    _world.placed_npcs["keeper"].set_meta("inside_structure_id", "")
    _panel.refresh()
    _check("the keeper gone: the work on the anvil, off their node", [_panel._work["where"], _panel._held.get_parent() == _panel._work_layer], ["anvil", true])
    _panel._show_work()
    _check("drawn there", _panel._anvil_piece.visible, true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-1256 (code_review): the tongs coming up unseen (the quench animation
## starting over without frame 0 seen) still make the next dip; a redraw
## after they come up and before they go in keeps that dip.
func _test_smithy_quench_dips() -> void:
    _open_smithy_crew([], [], ["horseshoe"])
    var keeper: Node2D = _panel._tending()
    _listen()
    for redraw in [false, true]:
        _panel._work = _panel._no_work()
        _panel._work.merge({"where": "hand", "stage": 2, "heat": 1.0, "item": "horseshoe", "done": true}, true)
        _panel._forge_walk(keeper, "to_quench")
        _finish_walk(keeper)
        _knocks = []
        var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
        spr.frame = _panel.QUENCH_PLUNGE_FRAME
        _panel._bustle(0.01)
        _check("the first dip", _knocks.size(), 1)
        if redraw:
            spr.frame = 0
            _panel._bustle(0.01)
            _toggle_pc()
            keeper = _panel._tending()
            spr = _panel._sprite_of(keeper)
            spr.frame = _panel.QUENCH_PLUNGE_FRAME
            _panel._bustle(0.01)
            _check("up, a redraw, then in: the second dip", [_knocks.size(), _panel._work["quenched"]], [2, true])
        else:
            spr.frame = 2
            _panel._bustle(0.01)
            spr.frame = _panel.QUENCH_PLUNGE_FRAME
            _panel._bustle(0.01)
            _check("the animation over again, frame 0 unseen: the second dip", [_knocks.size(), _panel._work["quenched"]], [2, true])
        _panel._bustle(_panel.QUENCH_SECONDS)
        _finish_walk(keeper)
        _check("then on the counter", [_panel._laid != null, keeper.has_meta("forge")], [true, false])
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## The batches the smithy's keepers have in the works now, and how far along
## each is, read as the window re-reads its shelf.
func _set_batch(making: Array, progress: Dictionary, last_made: Dictionary = {}) -> void:
    _panel.wares_hook = func(_s: String) -> Dictionary:
        return {"wares": [], "making": making, "making_progress": progress, "last_made": last_made}
    _panel._request_wares()


## Run the keeper's bustle until they take up the forge work (bounded); other
## bustle walks are run to their end.
func _start_forge(keeper: Node2D) -> bool:
    # The window's frame puts a batch's piece in the fire (_work_lies).
    _panel._work_lies(0.0)
    for i in 60:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
        if keeper.has_meta("forge"):
            return true
        _finish_walk(keeper)
    return false


## Redraw the window: the player's character steps up to the counter, or away.
func _toggle_pc() -> void:
    if _world.placed_npcs.has("pc"):
        _world.placed_npcs["pc"].free()
        _world.placed_npcs.erase("pc")
    else:
        _at_tile("pc", _farmer(), Vector2i(8, 21))
    _panel.refresh()


## LLM-763: a room too big for the window at 2x scrolls — clipped, panned by
## a drag or the wheel, a tap still a tap.
func _test_scrolling_stage() -> void:
    _open_smithy()
    var size := Vector2(_panel.room["size"])
    _check("a window that fits shows it all", [_panel.scrolls(), _panel._view], [false, size])
    _check("unclipped while it fits", _panel._clip.clip_contents, false)

    # A phone: never below 2x, the rest scrolls, opening on the door.
    var was_size := root.size
    root.size = Vector2i(360, 640)
    _panel._stretch = Vector2.ONE
    _panel._centre_pan = true
    _panel._relayout()
    if root.size == Vector2i(360, 640):
        _check("a phone: 2x", _panel.k, 2)
        _check("a phone: part of it shown", _panel.scrolls(), true)
        _check("clipped, with room above for bubbles", [_panel._clip.clip_contents, _panel._clip.position.y < 0.0], [true, true])
        var door := float(_panel.room["door"]["x"])
        var centred := clampf(roundf(door - _panel._view.x / 2.0), 0.0, size.x - _panel._view.x)
        _check("opens centred on the door, as far as the edge allows", _panel._pan.x, centred)
        var head: Vector2 = _panel._tending().position + Vector2(0, -10)
        var at: Vector2 = head * float(_panel.k) / _panel._stretch + _panel._clip.position + _panel._scene.position
        _check("a person found under the headroom and the pan", _panel.person_at(at), "keeper")
    root.size = was_size

    # The pan math, on a view set by hand.
    _panel.k = 2
    _panel._stretch = Vector2.ONE
    _panel._view = Vector2(100, size.y)
    _panel._clip.position = Vector2.ZERO
    _panel._set_pan(Vector2(1000, 50))
    _check("panned no further than the room's edge", _panel._pan, Vector2(size.x - 100, 0))
    _panel._set_pan(Vector2(-5, 0))
    _check("nor before its start", _panel._pan, Vector2.ZERO)
    _check("it scrolls", _panel.scrolls(), true)
    _panel._set_pan(Vector2(50, 0))
    var keeper: Node2D = _panel._tending()
    var feet := keeper.position + Vector2(0, -10)
    var local: Vector2 = feet * 2.0 + _panel._clip.position + _panel._scene.position
    _check("the scene moved with the pan", absf(_panel._scene.position.x + 100.0) <= 1.0, true)
    _check("a point maps back to the room", _panel._art_at(local), feet)
    _check("the keeper found where the pan puts them", _panel.person_at(local), "keeper")

    var clicks := []
    var on_click := func(id: String): clicks.append(id)
    _panel.person_clicked.connect(on_click)
    var press := InputEventMouseButton.new()
    press.button_index = MOUSE_BUTTON_LEFT
    press.pressed = true
    press.position = local
    _panel._on_stage_input(press)
    _check("a press waits to be a tap or a drag", clicks, [])
    var release := press.duplicate() as InputEventMouseButton
    release.pressed = false
    _panel._on_stage_input(release)
    _check("released where pressed: a tap", clicks, ["keeper"])

    _panel._on_stage_input(press)
    # Twenty one-px steps, each half an art px at 2x: the whole way counts,
    # the steps before the drag began included.
    var move := InputEventMouseMotion.new()
    for i in range(1, 21):
        move.position = local + Vector2(-i, 0)
        move.relative = Vector2(-1, 0)
        _panel._on_stage_input(move)
    _check("a drag pans by the whole way moved", _panel._pan.x, 60.0)
    release.position = move.position
    _panel._on_stage_input(release)
    _check("a drag is no tap", clicks, ["keeper"])

    # The drag threshold is screen px: at a stretch of 2, four canvas units
    # are eight screen px — a drag.
    _panel._stretch = Vector2(2, 2)
    _panel._set_pan(Vector2(60, 0))
    press.position = local
    _panel._on_stage_input(press)
    move.position = local + Vector2(-4, 0)
    move.relative = Vector2(-4, 0)
    _panel._on_stage_input(move)
    _check("past the threshold in screen px: a drag", bool(_panel._press["drag"]), true)
    release.position = move.position
    _panel._on_stage_input(release)
    _check("and no tap", clicks, ["keeper"])
    _panel._stretch = Vector2.ONE
    _panel._set_pan(Vector2(60, 0))

    var wheel := InputEventMouseButton.new()
    wheel.button_index = MOUSE_BUTTON_WHEEL_DOWN
    wheel.pressed = true
    _panel._on_stage_input(wheel)
    _check("the wheel pans a wide room along", _panel._pan, Vector2(60.0 + _panel.WHEEL_STEP, 0))
    # A room too tall for the window: the wheel scrolls it up and down, a
    # sideways wheel still along.
    _panel._view = Vector2(size.x, 60)
    _panel._set_pan(Vector2.ZERO)
    _panel._on_stage_input(wheel)
    _check("the wheel scrolls a tall room down", _panel._pan, Vector2(0, _panel.WHEEL_STEP))
    wheel.button_index = MOUSE_BUTTON_WHEEL_RIGHT
    _panel._on_stage_input(wheel)
    _check("a sideways wheel goes along (none to go here)", _panel._pan, Vector2(0, _panel.WHEEL_STEP))
    _panel.person_clicked.disconnect(on_click)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-1387: the talk panel docks along the bottom; the window keeps above it,
## at the same scale, what no longer fits scrolling with the floor in view,
## and a soft edge on each side where the room goes on. The talk panel is a
## stand-in Control; after set_talk_sheet, every change to it reaches the
## window by its signals alone (no _relayout here), and the window's place is
## read after its CenterContainer has placed it.
func _test_room_keeps_above_talk() -> void:
    _clear_people()
    _panel.close()
    var was_size := root.size
    root.size = Vector2i(1280, 720)
    _panel.open(_sid)
    var size := Vector2(_panel.room["size"])
    var k0: int = _panel.k
    var view0: Vector2 = _panel._view
    var fades := func() -> Array:
        return [SIDE_TOP, SIDE_BOTTOM, SIDE_LEFT, SIDE_RIGHT].map(func(s): return (_panel._fades[s] as Control).visible)
    # Where the CenterContainer puts the window, as it does when it sorts. A
    # Control's minimum size reaches its size at the end of the frame; the
    # offset nudge resizes it now, as that would.
    # The suite runs in one frame, so nothing else here has ever been placed
    # by its container; the window goes back where it was at the end.
    var sheet_was: Rect2 = _panel.sheet.get_rect()
    var placed := func() -> Rect2:
        var o: float = _panel._center.offset_bottom
        _panel._center.offset_bottom = o - 1.0
        _panel._center.offset_bottom = o
        _panel._center.notification(Container.NOTIFICATION_SORT_CHILDREN)
        return _panel.sheet.get_global_rect()
    _check("no talk panel: the whole room", [_panel.scrolls(), _panel._center.offset_bottom], [false, 0.0])
    _check("no talk panel: no soft edges", fades.call(), [false, false, false, false])
    _panel.close()

    # The room opens with the talk panel already dragged to half the screen:
    # too little room for any room at its scale.
    var talk := Control.new()
    root.add_child(talk)
    talk.position = Vector2(160, 360)
    talk.size = Vector2(960, 360)
    _panel.set_talk_sheet(talk)
    _panel.open(_sid)
    var gap: float = _panel.TALK_GAP
    if root.size == Vector2i(1280, 720):
        _check("the talk panel's height", _panel.talk_height(), 360.0)
        # And below the top bar (LLM-1392).
        var bar: float = _panel.top_bar_height()
        _check("the window centres in the space between the bars", [_panel._center.offset_top, _panel._center.offset_bottom, _panel._center.size.y],
            [bar, -360.0, 360.0 - bar])
        _check("the scale stays", _panel.k, k0)
        var at: Rect2 = placed.call()
        _check("placed above the talk panel, a gap clear", at.end.y <= 360.0 - gap + 1.0, true)
        _check("and below the top bar, a gap clear", at.position.y >= bar + gap - 1.0, true)
        _check("cut at the top: it scrolls", [_panel.scrolls(), _panel._view.y < size.y], [true, true])
        # Along x it fits here: _test_scrolling_stage covers the door centring.
        _check("opens on the floor", _panel._pan.y, size.y - _panel._view.y)
        # LLM-1400: the hidden rows do not show behind the title row; the same
        # soft edge inside the picture as when zoomed in.
        _check("clipped to the picture: the title row stays plain", [_panel._clip.position.y, _panel._clip.size.y],
            [0.0, _panel.stage.custom_minimum_size.y])
        _check("a soft edge at the top only", fades.call(), [true, false, false, false])
        var top := _panel._fades[SIDE_TOP] as Control
        _check("the top edge lies inside the picture", [top.position.y, top.size.y], [0.0, _panel.FADE_DEPTH])

        # Panned up to the top: the soft edge moves to the bottom.
        _panel._set_pan(Vector2(_panel._pan.x, 0))
        _check("at the top: a soft edge at the bottom only", fades.call(), [false, true, false, false])
        _panel._set_pan(Vector2(_panel._pan.x, size.y))

        # Back to the talk panel at rest: the floor stays where it was.
        talk.position = Vector2(160, 532)
        talk.size = Vector2(960, 188)
        _check("at rest: followed by its signal", _panel._center.offset_bottom, -188.0)
        _check("at rest: the scale stays", _panel.k, k0)
        _check("at rest: the floor still in view", _panel._pan.y + _panel._view.y, size.y)
        _check("at rest: placed above it", (placed.call() as Rect2).end.y <= 532.0 - gap + 1.0, true)

        # "and N more" under the stage: a bigger frame, the stage makes room.
        _panel.more_label.text = "and 3 more"
        _panel.more_label.visible = true
        _check("with \"and N more\": still above it", (placed.call() as Rect2).end.y <= 532.0 - gap + 1.0, true)
        _panel.more_label.visible = false

        # Our keyboard can take the talk panel past half the screen: the stage
        # keeps its least height and the title row stays on the screen; the
        # talk panel covers the window's bottom.
        talk.position = Vector2(160, 100)
        talk.size = Vector2(960, 620)
        var frame: float = _panel.sheet.get_combined_minimum_size().y - _panel.stage.get_combined_minimum_size().y
        _check("too tall: the window keeps its least room", _panel._center.offset_bottom,
            -(720.0 - bar - frame - _panel.MIN_STAGE_ABOVE_TALK - 2.0 * gap))
        _check("too tall: the stage keeps it, to a whole art px",
            _panel.stage.custom_minimum_size.y > _panel.MIN_STAGE_ABOVE_TALK - _panel.k, true)
        var tall: Rect2 = placed.call()
        _check("too tall: the window starts below the top bar", tall.position.y >= bar + gap - 1.0, true)
        # The title row where its containers put it, as they do when they sort.
        var row: Control = _panel.title_label.get_parent()
        for box in [_panel.sheet, row.get_parent().get_parent(), row.get_parent()]:
            (box as Container).notification(Container.NOTIFICATION_SORT_CHILDREN)
        var at_row: Rect2 = row.get_global_rect()
        _check("too tall: the title row laid out in the window", at_row.size.y > 0.0 and at_row.position.y >= tall.position.y, true)
        _check("too tall: the title row clear of the talk panel", at_row.end.y <= talk.position.y, true)

    # The talk panel closed: as before.
    talk.visible = false
    _check("closed: no talk panel", [_panel.talk_height(), _panel._center.offset_bottom], [0.0, 0.0])
    _check("closed: fits clear of the top bar, centred on the screen as before", _panel._center.offset_top, 0.0)
    _check("closed: the whole room again", [_panel.scrolls(), _panel._view, _panel._pan.y], [false, view0, 0.0])
    _check("closed: no soft edges", fades.call(), [false, false, false, false])
    _panel.sheet.position = sheet_was.position
    _panel.sheet.size = sheet_was.size
    _panel.talk_sheet = null
    talk.free()
    _panel.close()
    root.size = was_size
    _done()


## LLM-1410: on a phone held upright every room has the same height under the top
## bar, and says where the talk panel may begin: always at the same place. The
## talk panel there cuts nothing off the room.
func _test_upright_phone_room() -> void:
    var avail := Vector2(758, 675)
    _check("the Inn: by its height", _panel.upright_room_scale(avail, Vector2(128, 112)), 6)
    _check("the Tavern: by its height, however wide", _panel.upright_room_scale(avail, Vector2(288, 120)), 5)
    _check("a room never below the least scale", _panel.upright_room_scale(Vector2(100, 100), Vector2(288, 120)), _panel.MIN_PIXEL_SCALE)
    _check("a stall: by its width", _panel.upright_stall_scale(avail, Vector2(192, 112)), 4)
    _check("a stall no taller than a room", _panel.upright_stall_scale(Vector2(1600, 675), Vector2(192, 112)), 6)

    _clear_people()
    _panel.close()
    var guard: Node = root.get_node("OrientationGuard")
    var was_size := root.size
    var was_base := root.content_scale_size
    var tops: Array = []
    var note := func(y: float) -> void: tops.append(y)
    _panel.talk_top_changed.connect(note)
    guard._touch_text = true
    root.size = Vector2i(780, 1688)
    guard._apply_base()
    # The narrow Inn first, then the wide Tavern: the same space for both.
    _panel.open("019d98af-ac9b-7833-8e03-5a7015bb5b0c")
    var inn_top: float = tops.back() if not tops.is_empty() else -1.0
    _panel.open("019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9")
    if root.size == Vector2i(780, 1688):
        _check("the Tavern: runs off the sides", _panel._view.x < float(_panel.room["size"].x), true)
        _check("the Tavern: talk begins where it did in the Inn", tops.back(), inn_top)
        var screen: Vector2 = root.get_visible_rect().size
        _check("opens: says where the talk panel begins", tops.size(), 1)
        var top: float = tops.back() if not tops.is_empty() else 0.0
        _check("opens: under the top bar", _panel._center.offset_top, _panel.top_bar_height())
        _check("opens: the window is no wider than the screen", _panel.sheet.get_combined_minimum_size().x <= screen.x, true)
        _check("opens: more than half the screen is left for talk", screen.y - top > screen.y / 2.0, true)
        var view: Vector2 = _panel._view
        _check("opens: the whole height of the room shows", view.y, float(_panel.room["size"].y))

        var talk := Control.new()
        root.add_child(talk)
        talk.position = Vector2(0, top)
        talk.size = Vector2(screen.x, screen.y - top)
        _panel.set_talk_sheet(talk)
        _panel._relayout()
        _check("talk panel in its place: the room is not cut", _panel._view, view)
        _check("talk panel in its place: asked nothing new", tops.size(), 1)
        _panel.talk_sheet = null
        talk.free()
    _panel.close()
    _check("closed: the talk panel has its own height again", tops.back() if not tops.is_empty() else -1.0, 0.0)
    _panel.talk_top_changed.disconnect(note)
    guard._touch_text = false
    root.size = was_size
    guard._apply_base()
    root.content_scale_size = was_base
    _done()


## LLM-1410: upright, the view of a wide room goes with the player's character
## when they walk, stays where a drag put it, and goes with them again on their
## next walk. Sideways it never moves by itself.
func _test_upright_view_follows_the_player() -> void:
    _clear_people()
    _panel.close()
    var guard: Node = root.get_node("OrientationGuard")
    var was_size := root.size
    var was_base := root.content_scale_size
    var was_pc: String = _panel.pc_actor_id
    guard._touch_text = true
    root.size = Vector2i(780, 1688)
    guard._apply_base()
    _panel.pc_actor_id = ""
    _panel.open("019dbcd2-c0b1-7bf9-98c2-0610cfb7f5e9")
    var me := Node2D.new()
    me.name = "me"
    me.set_meta("piece", "test")     # a redraw leaves it alone
    _panel._people.add_child(me)
    _panel.pc_actor_id = "me"
    # Whether they are in the middle, or the view is at the room's end.
    var most: float = _panel.room["size"].x - _panel._view.x
    var sees := func() -> bool:
        var want := clampf(_panel._holder("me").position.x - _panel._view.x / 2.0, 0.0, most)
        return absf(_panel._pan.x - want) < 1.0
    var frames := func(n: int) -> void:
        for i in n:
            _panel._follow(0.05)
    if root.size == Vector2i(780, 1688):
        me.position = Vector2(20, 100)
        _panel._view_follow.on = true
        _panel._follow(0.0, true)
        _check("opens on them", [sees.call(), _panel._pan.x], [true, 0.0])
        me.set_meta("walking", true)
        me.position.x = 144
        _panel._follow(0.05)
        _check("sets off after them, not at once", _panel._pan.x > 0.0 and not sees.call(), true)
        frames.call(60)
        _check("catches up", sees.call(), true)
        me.remove_meta("walking")
        frames.call(1)

        _panel._view_follow.on = false     # as a drag does
        _panel._set_pan(Vector2(0, 0))
        frames.call(20)
        _check("a drag stays where it was put", _panel._pan.x, 0.0)
        me.set_meta("walking", true)
        me.position.x = 280
        frames.call(60)
        _check("their next walk takes the view along, to the room's end", [sees.call(), _panel._pan.x], [true, most])

        # A finger down while they walk, then dragged: the view waits at the
        # press and moves by the drag alone.
        _panel._view_follow.on = true
        me.position.x = 144
        _panel._follow(0.05)
        var stage_event := func(event: InputEvent, at: Vector2) -> void:
            event.position = at
            _panel._on_stage_input(event)
        var down := InputEventMouseButton.new()
        down.button_index = MOUSE_BUTTON_LEFT
        down.pressed = true
        stage_event.call(down, Vector2(300, 200))
        var held: Vector2 = _panel._pan
        frames.call(10)
        _check("a finger down: the view waits", _panel._pan, held)
        stage_event.call(InputEventMouseMotion.new(), Vector2(330, 200))
        var dragged: Vector2 = held - Vector2(30, 0) * _panel._stretch / float(_panel.k)
        _check("dragged: from where it was at the press", (_panel._pan - dragged).length() < 1.0 / _panel.k, true)
        var up := InputEventMouseButton.new()
        up.button_index = MOUSE_BUTTON_LEFT
        stage_event.call(up, Vector2(330, 200))
        var let_go: Vector2 = _panel._pan
        frames.call(10)
        _check("let go, still walking: stays", _panel._pan, let_go)
        # A redraw puts a new node in their place, walking on.
        var again := me.duplicate() as Node2D
        again.set_meta("walking", true)
        _panel._people.remove_child(me)
        me.free()
        again.name = "me"
        _panel._people.add_child(again)
        me = again
        frames.call(10)
        _check("redrawn mid-walk: stays", _panel._pan, let_go)

        # A tap is no drag: the view goes on after them.
        _panel._view_follow.on = true
        stage_event.call(down, Vector2(300, 200))
        frames.call(3)
        _panel._press = {}
        frames.call(60)
        _check("a tap: goes on after them", sees.call(), true)

        # A pinch held at the zoom's end changes no scale, and they set off
        # during it.
        me.remove_meta("walking")
        frames.call(1)
        _panel._pinch = {"k": _panel.k, "span": 100.0}
        me.set_meta("walking", true)
        frames.call(3)
        _panel._pinch = {}
        var pinched: Vector2 = _panel._pan
        me.position.x = 20
        frames.call(10)
        _check("a pinch: the view is the player's after it", _panel._pan, pinched)
        _panel._view_follow.on = true
        _panel.zoom_to(1, Vector2.ZERO)
        _check("a zoom looks around too", _panel._view_follow.on, false)
        # Zoomed, the view can lie between art px: a wheel along leaves up and
        # down alone.
        _panel._set_pan(Vector2(40, 3.0 + 1.0 / _panel.k))
        var level: float = _panel._pan.y
        var wheel := InputEventMouseButton.new()
        wheel.button_index = MOUSE_BUTTON_WHEEL_RIGHT
        wheel.pressed = true
        stage_event.call(wheel, Vector2(300, 200))
        _check("a wheel along keeps the height", [is_equal_approx(_panel._pan.y, level), _panel._pan.x > 40.0], [true, true])

        guard._upright = false
        _panel._view_follow.on = true
        var at: Vector2 = _panel._pan
        me.position.x = 280
        frames.call(20)
        _check("sideways: stays", _panel._pan, at)
    me.free()
    _panel.close()
    _panel.pc_actor_id = was_pc
    guard._touch_text = false
    root.size = was_size
    guard._apply_base()
    root.content_scale_size = was_base
    _done()


## Run the handoff under way to its end: the keeper's walk, then the good.
func _finish_handoff() -> void:
    var keeper: Node2D = _panel._tending()
    if keeper != null:
        _finish_walk(keeper)
    var now: Dictionary = _panel._handoff_now
    if not now.is_empty() and is_instance_valid(now["good"]) and now["good"].has_meta("tween"):
        (now["good"].get_meta("tween") as Tween).custom_step(60.0)


func _test_sale_handed_over_the_counter() -> void:
    var asked := _stall_with_buyer()
    var buyer: Node2D = _panel._people.get_node("buyer")
    var keeper: Node2D = _panel._staff.get_node("keeper")
    _panel.on_pay_resolved(_sale("keeper", "buyer"))
    _check("the shelf is read again", asked.size(), 2)
    _check("the keeper walks to the buyer", keeper.has_meta("walking"), true)
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_apples")
    _check("the apples go on the counter", good != null, true)
    if good != null:
        _check("in front of the buyer", good.position.x + StallScenes.CELL.x / 2.0, roundf(buyer.position.x))
        _check("on the counter", good.position.y, float(StallScenes.COUNTER_Y - StallScenes.CELL.y))
        _check("a few: two of them", good.get_child_count(), 2)
        _check("not down until the keeper gets there", [good.modulate.a, good.has_meta("tween")], [0.0, false])
        _check("the apples' picture", (good.get_child(0).texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["apples"]))
        _check("the keeper does not stop to talk mid-handoff", [_panel.say("keeper", "Here you are."), keeper.has_meta("walking")], [null, true])
        _finish_walk(keeper)
        _check("the keeper stands at the buyer", keeper.position.x, roundf(buyer.position.x))
        var t: Tween = good.get_meta("tween")
        t.custom_step(1.0)
        _check("set down when they get there", good.modulate.a, 1.0)
        var on_counter := good.position
        t.custom_step(60.0)
        _check("then toward the buyer", good.position.y > on_counter.y, true)
        _check("and gone", good.is_queued_for_deletion(), true)
        _check("the counter is free", _panel._handoff_now, {})
    _panel.on_pay_resolved(_sale("keeper", "buyer", "apples", "accepted", 1))
    _check("one bought: one on the counter", (_panel._handoff_now["good"] as Node2D).get_child_count(), 1)
    _finish_handoff()

    # Someone not drawn gets it on the counter's middle.
    _panel.on_pay_resolved(_sale("keeper", "somebody-past-the-spots"))
    _check("not drawn: the counter's middle", float((_panel._handoff_now["stop"] as Vector2).x), float(StallScenes.KEEPER["x"]))
    _panel.open(STALL)
    _check("reopening clears the counter", [_panel._handoff.get_child_count(), _panel._handoff_now, _panel._handoffs], [0, {}, []])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## Two sales close together are handed over one after the other.
func _test_sales_handed_over_in_turn() -> void:
    _stall_with_buyer()
    _check("a window opened afresh: the keeper at their spot", _panel._tending().position, Vector2(StallScenes.KEEPER["x"], StallScenes.KEEPER["y"]))
    _panel.on_pay_resolved(_sale("keeper", "buyer", "apples"))
    _panel.on_pay_resolved(_sale("keeper", "buyer", "nail"))
    _check("the first under way", str(_panel._handoff_now["item"]), "apples")
    _check("the second waits its turn", [_panel._handoffs.size(), _panel._handoff.get_node_or_null("handoff_nail") == null], [1, true])
    _finish_handoff()
    _check("then the second", str(_panel._handoff_now.get("item", "")), "nail")
    _check("the keeper walks for it", _panel._tending().has_meta("walking") or _panel._tending().position.x == float((_panel._handoff_now["stop"] as Vector2).x), true)
    _finish_handoff()
    _check("both done", [_panel._handoff_now, _panel._handoffs], [{}, []])
    _check("the bustle resumes", _panel._bustle_left >= _panel.BUSTLE_MIN, true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## Someone arrives while the keeper walks to a handoff: the redraw rebuilds
## the keeper, whose walk goes on, and the good is set down when they get
## there — never before.
func _test_handoff_survives_a_redraw() -> void:
    _stall_with_buyer()
    var buyer_x := roundf((_panel._people.get_node("buyer") as Node2D).position.x)
    _panel.on_pay_resolved(_sale("keeper", "buyer"))
    (_panel._tending().get_meta("walking") as Tween).custom_step(0.3)
    var part_way: Vector2 = _panel._tending().position
    _at_tile("newcomer", _farmer(), Vector2i(8, 21) + Vector2i(-1, 0))
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    var good: Node2D = _panel._handoff_now["good"]
    _check("rebuilt where they had got to", keeper.position, part_way)
    _check("still on their way", keeper.has_meta("walking"), true)
    _check("the good still waits for them", [good.modulate.a, good.has_meta("tween")], [0.0, false])
    _finish_walk(keeper)
    _check("there", keeper.position.x, buyer_x)
    _check("then set down", good.has_meta("tween"), true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_purchase_over_the_counter() -> void:
    _stall_with_buyer(Vector2i(-1, 1))
    var seller: Node2D = _panel._people.get_node("buyer")
    var keeper: Node2D = _panel._staff.get_node("keeper")
    # The keeper buys a bale the customer brought — not a good the shelf has.
    _panel.on_pay_resolved(_sale("buyer", "keeper", "iron"))
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_iron")
    _check("the iron lies in front of the seller", good != null and good.position.x + StallScenes.CELL.x / 2.0 == roundf(seller.position.x), true)
    _check("there at once", good != null and good.modulate.a == 1.0, true)
    _check("the keeper comes for it", keeper.has_meta("walking"), true)
    if good != null:
        var on_counter := good.position
        _finish_walk(keeper)
        (good.get_meta("tween") as Tween).custom_step(60.0)
        _check("then up to the keeper", good.position.y < on_counter.y, true)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _test_no_handoff() -> void:
    var asked := _stall_with_buyer()
    var keeper: Node2D = _panel._staff.get_node("keeper")
    _panel.on_pay_resolved(_sale("keeper", "buyer", "apples", "declined"))
    _check("a declined offer: nothing", [_panel._handoff.get_child_count(), keeper.has_meta("walking"), asked.size()], [0, false, 1])
    _panel.on_pay_resolved(_sale("keeper", "buyer", "mending"))
    _check("selling a service: nothing over the counter", _panel._handoff.get_child_count(), 0)
    _panel.on_pay_resolved(_sale("buyer", "keeper", "mending"))
    _check("buying a service: nothing over the counter", [_panel._handoff.get_child_count(), keeper.has_meta("walking")], [0, false])
    _at_tile("other", _farmer(), Vector2i(8, 21) + Vector2i(-1, 1))
    _panel.refresh()
    _panel.on_pay_resolved(_sale("other", "buyer"))
    _check("customers trading: nothing", _panel._handoff.get_child_count(), 0)
    keeper = _panel._tending()
    # The goods sheet still downloading: the keeper stays put.
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return null if path == StallScenes.GOODS_SHEET else _blank(128, 112)
    _panel.on_pay_resolved(_sale("keeper", "buyer"))
    _check("no goods sheet: nothing yet, and the keeper stays", [_panel._handoff.get_child_count(), keeper.has_meta("walking")], [0, false])
    _panel.texture_hook = hook
    # The sheet arrives: the sale waited for it and is handed over now.
    _panel._on_texture_arrived(StallScenes.GOODS_SHEET)
    _check("the sheet arrives: the sale is handed over", [_panel._handoff.get_child_count(), keeper.has_meta("walking")], [1, true])
    _finish_walk(keeper)
    _panel.open(STALL)
    _panel.close()
    _panel.on_pay_resolved(_sale("keeper", "buyer"))
    _check("a closed window: nothing", _panel._handoff.get_child_count(), 0)
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## The Tavern with its keeper behind the bar and `guest` at spot `spot`. With
## `way_out` the keeper can get out from behind the bar (LLM-769: they walk a
## sale to the buyer); without, the bar is closed and a sale is served across.
func _tavern_with_guest(spot: int, way_out := false, sprite := {}) -> void:
    _clear_people()
    _panel.close()
    _world.meals = {}
    _way_out(_sid, way_out)
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _person("guest", sprite if not sprite.is_empty() else _farmer(), _sid)
    _panel.open(_sid)
    _seat("guest", spot)
    _panel._signature = ""
    _panel.refresh()


func _test_tavern_serves_a_meal_to_the_table() -> void:
    _tavern_with_guest(0)
    var keeper: Node2D = _panel._tending()
    _check("the Tavern's keeper is the one behind the bar", keeper != null and str(keeper.name) == "keeper", true)
    # The engine's npc_meal_started comes before the sale's pay_resolved.
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_stew")
    var bar := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    _check("the stew goes on the bar", good != null and good.position == _panel._cell_at(bar), true)
    _check("the stew's picture", good != null and (good.get_child(0).texture as AtlasTexture).region == StallScenes.cell_rect(2 * StallScenes.GOODS["stew"]), true)
    # The goods sheet's density, not the room's (LLM-969).
    _check("the stew drawn at the goods density in a room of density %d" % _panel._density(), good != null and (good.get_child(0) as Sprite2D).scale == Vector2.ONE / StallScenes.GOODS_DENSITY, true)
    _check("the keeper steps to the bar's front", [keeper.has_meta("walking"), _panel._handoff_now["stop"]], [true, Vector2(_panel.room["reach"]["x"], _panel.room["reach"]["y"])])
    _check("not down until the keeper is there", good != null and good.modulate.a == 0.0, true)
    if good == null:
        _done()
        return
    _finish_walk(keeper)
    var t: Tween = good.get_meta("tween")
    t.custom_step(1.0)
    _check("set down", good.modulate.a, 1.0)
    t.custom_step(_panel.HANDOFF_HOLD)
    _check("the keeper steps back to their spot", keeper.has_meta("walking"), true)
    t.custom_step(3.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("served to the table in front of the guest", good.position, _panel._cell_at(table))
    _check("eaten there, still to be seen", [good.modulate.a, good.is_queued_for_deletion()], [1.0, false])
    _check("the bar is free for the next", _panel._handoff_now, {})
    t.custom_step(60.0)
    _finish_walk(keeper)
    _check("the meal runs: it stays, nothing timed", [good.is_queued_for_deletion(), good.has_meta("tween"), good.has_meta("clearing")], [false, false, false])
    _world.apply_npc_meal_ended({"id": "guest", "item": "porridge", "structure_id": _sid})
    _check("another good's end leaves it", good.has_meta("clearing"), false)
    _world.apply_npc_meal_ended({"id": "guest", "item": "stew", "structure_id": _sid})
    _check("the meal over: the keeper comes to clear it", [good.has_meta("clearing"), _panel._handoff_now.get("clear") == good, keeper.has_meta("walking")], [true, true, true])
    _finish_walk(keeper)
    var c: Tween = good.get_meta("tween")
    c.custom_step(0.3)
    _check("it goes back toward the bar", good.position.x > _panel._cell_at(table).x, true)
    c.custom_step(60.0)
    _check("onto the bar and gone", [good.position, good.is_queued_for_deletion()], [_panel._cell_at(bar), true])
    _check("the keeper steps back", keeper.has_meta("walking"), true)
    _check("the bar is free", _panel._handoff_now, {})
    _panel.close()
    _done()


## The world's meal record: a meal ends when its last credit does; a second
## helping sets the count afresh; it is kept by where it is eaten.
func _test_world_meals() -> void:
    var ended := []
    var on_end := func(id: String, item: String): ended.append([id, item])
    _world.npc_meal_ended.connect(on_end)
    _world.meals = {}
    _world.apply_npc_meal_started({"id": "a", "item": "stew", "structure_id": _sid, "credits": 2})
    _check("eating stew here", _world.meal_of("a", _sid), "stew")
    _check("not somewhere else", _world.meal_of("a", "elsewhere"), "")
    _world.apply_npc_meal_ended({"id": "a", "item": "stew", "structure_id": _sid})
    _check("one credit of two ended: still eating", [_world.meal_of("a", _sid), ended], ["stew", []])
    _world.apply_npc_meal_started({"id": "a", "item": "stew", "structure_id": _sid, "credits": 2})
    _world.apply_npc_meal_ended({"id": "a", "item": "stew", "structure_id": _sid})
    _check("a second helping sets the count afresh", _world.meal_of("a", _sid), "stew")
    _world.apply_npc_meal_ended({"id": "a", "item": "porridge", "structure_id": _sid})
    _check("another good's end: still eating", _world.meal_of("a", _sid), "stew")
    _world.apply_npc_meal_ended({"id": "a", "item": "stew", "structure_id": "elsewhere"})
    _check("a stew ended somewhere else: still eating here", [_world.meal_of("a", _sid), ended], ["stew", []])
    _world.apply_npc_meal_ended({"id": "a", "item": "stew", "structure_id": _sid})
    _check("the last credit ended: done, and said so", [_world.meal_of("a", _sid), ended], ["", [["a", "stew"]]])
    _world.apply_npc_meal_ended({"id": "a", "item": "stew", "structure_id": _sid})
    _check("an end with no meal: nothing", ended.size(), 1)
    _world.apply_npc_meal_started({"id": "gone", "item": "stew", "structure_id": _sid, "credits": 1})
    _world.remove_npc_by_id("gone")
    _check("an actor removed, drawn or not: their meal goes too", _world.meals.has("gone"), false)
    _world.npc_meal_ended.disconnect(on_end)
    _done()


## LLM-1520: the carter pays and the guest gets the stew. It goes to the guest's
## table. For the two of them, each is served in turn.
func _test_tavern_serves_the_one_it_was_bought_for() -> void:
    _tavern_with_guest(0)
    _person("carter", _farmer(), _sid)
    _seat("carter", 1)
    _panel._signature = ""
    _panel.refresh()
    var sale := _sale("keeper", "carter", "stew", "accepted", 1, true)
    sale["consumer_ids"] = ["guest"]
    _panel.on_pay_resolved(sale)
    _check("served to the guest, not to the payer", _panel._handoff_now.get("other"), "guest")
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("to the guest's table", _panel._handoff_now.get("serve"), {"to": table, "stay": true})
    _check("one serving", _panel._handoffs.size(), 0)
    _tavern_with_guest(0)
    sale["consumer_ids"] = ["carter", "guest"]
    _panel.on_pay_resolved(sale)
    _check("for both: one each", [_panel._handoff_now.get("other"), _panel._handoffs.map(func(h): return h["other"])], ["carter", ["guest"]])
    _tavern_with_guest(0)
    sale["still_to_come"] = true
    _panel.on_pay_resolved(sale)
    _check("still to be made: nothing is served", [_panel._handoff_now, _panel._handoffs.size()], [{}, 0])
    _panel.close()
    _done()


## A second bowl of stew to the same guest: the first bowl is cleared, one
## dish stays.
func _test_tavern_second_helping_one_dish() -> void:
    _tavern_with_guest(0)
    for i in 2:
        _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
        _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
        var bowl: Node2D = _panel._handoff_now["good"]
        _finish_handoff()
        _finish_walk(_panel._tending())
        if i == 0:
            _check("the first bowl waits on the meal", [_panel._dishes().size(), _panel._handoff_now], [1, {}])
            continue
        _check("the second bowl on the table, the only dish", _panel._dishes(), [bowl])
        _check("the first bowl is being cleared, once", [_panel._handoff_now.has("clear"), _panel._handoffs.size()], [true, 0])
    _finish_handoff()
    _check("then just the one", [_panel._dishes().size(), _panel._handoff_now], [1, {}])
    _panel.close()
    _done()


## A guest who gets up and goes leaves their dish to be cleared.
func _test_tavern_guest_leaving_clears_the_dish() -> void:
    _tavern_with_guest(0)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var dish: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    _finish_walk(_panel._tending())
    _check("on the table", [dish.has_meta("buyer"), dish.has_meta("clearing")], [true, false])
    _world.placed_npcs["guest"].free()
    _world.placed_npcs.erase("guest")
    _panel.refresh()
    _check("the guest gone: the keeper clears it", [dish.has_meta("clearing"), _panel._handoff_now.get("clear") == dish], [true, true])
    _finish_handoff()
    _check("cleared", dish.is_queued_for_deletion(), true)

    # Gone while it is carried over: it lands, is cleared, and the bar is
    # free after — the queue does not stall on it.
    _tavern_with_guest(0)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    dish = _panel._handoff_now["good"]
    _world.placed_npcs["guest"].free()
    _world.placed_npcs.erase("guest")
    _panel.refresh()
    _finish_handoff()
    _check("landed with nobody there: cleared at once", [dish.has_meta("clearing"), _panel._handoff_now.get("clear") == dish], [true, true])
    _finish_handoff()
    _check("then gone, the bar free", [dish.is_queued_for_deletion(), _panel._handoff_now, _panel._handoffs], [true, {}, []])
    _panel.close()
    _done()


## Ale drunk at the table has no meal that takes time: it stays a while, then
## the keeper clears it.
func _test_tavern_ale_lingers_then_cleared() -> void:
    _tavern_with_guest(0)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    var ale: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("the ale on the table", [ale.position, ale.is_queued_for_deletion()], [_panel._cell_at(table), false])
    _check("a full tankard", (ale.get_child(0).texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["ale"]))
    var linger: Tween = ale.get_meta("tween")
    linger.custom_step(_panel.TABLE_SECONDS - 1.0)
    _check("still there just before its time", ale.has_meta("clearing"), false)
    linger.custom_step(2.0)
    _check("then cleared", [ale.has_meta("clearing"), _panel._handoff_now.get("clear") == ale], [true, true])
    _check("an empty tankard (LLM-773)", (ale.get_child(0).texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["ale_empty"]))
    _finish_handoff()
    _check("gone", ale.is_queued_for_deletion(), true)
    _panel.close()
    _done()


## LLM-773: fried meat and a journeycake leave the empty plate when their time
## on the table runs out; bread, with no empty picture, is cleared as it is.
## The journeycake draws as its own cake, not the bread loaf.
func _test_tavern_plates_left_empty() -> void:
    _check("a journeycake is not the bread loaf", StallScenes.GOODS["journeycake"] != StallScenes.GOODS["bread"], true)
    var empty_plate := StallScenes.cell_rect(2 * StallScenes.GOODS["plate_empty"])
    for item in ["fried_meat", "journeycake", "bread"]:
        _tavern_with_guest(0)
        _panel.on_pay_resolved(_sale("keeper", "guest", item, "accepted", 1, true))
        var dish: Node2D = _panel._handoff_now["good"]
        _finish_handoff()
        var full := StallScenes.cell_rect(2 * StallScenes.GOODS[item])
        _check("%s drawn full on the table" % item, (dish.get_child(0).texture as AtlasTexture).region, full)
        (dish.get_meta("tween") as Tween).custom_step(_panel.TABLE_SECONDS + 1.0)
        var want := full if item == "bread" else empty_plate
        _check("%s when its time is up" % item, [dish.has_meta("clearing"), (dish.get_child(0).texture as AtlasTexture).region], [true, want])
        _finish_handoff()
        _panel.close()
    _done()


## A seated guest buying to take home: handed over toward them, never left
## on the table.
func _test_tavern_take_home_handed_over() -> void:
    _tavern_with_guest(0)
    var bar := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    var seated := Vector2(_panel.room["spots"][0]["x"], _panel.room["spots"][0]["y"] - 6)
    _check("take-home to a seated guest: toward them", _panel._serve_to("guest", bar, false), {"to": bar.lerp(seated, 0.6).round(), "stay": false})
    _panel.on_pay_resolved(_sale("keeper", "guest", "bread", "accepted", 1, false))
    var bread: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    _check("handed over and gone, not on the table", [bread.is_queued_for_deletion(), bread.has_meta("buyer")], [true, false])
    _panel.close()
    _done()


## The window opened partway through a meal shows its dish; a new meal of
## another good clears the old dish.
func _test_tavern_reopen_lays_a_running_meal() -> void:
    _tavern_with_guest(0)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _world.apply_npc_meal_started({"id": "keeper", "item": "porridge", "structure_id": _sid, "credits": 1})
    _panel.open(_sid)
    var dishes: Array = _panel._dishes()
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("the guest's stew on their table, nothing for the keeper", dishes.size(), 1)
    if dishes.size() == 1:
        var dish: Node2D = dishes[0]
        _check("the stew, in front of the guest", [str(dish.get_meta("buyer")), str(dish.get_meta("item")), dish.position], ["guest", "stew", _panel._cell_at(table)])
        _world.apply_npc_meal_started({"id": "guest", "item": "porridge", "structure_id": _sid, "credits": 1})
        _check("porridge in place of the stew: the stew is cleared", dish.has_meta("clearing"), true)
    # Loaded again under the open window (LLM-1201): one dish, not two.
    _world.meals = {"guest": {"item": "stew", "structure_id": _sid, "left": 1}}
    for dish in _panel._dishes():
        _panel._clear_dish(dish)
    _world.world_ready.emit()
    _world.world_ready.emit()
    _check("a reconnect lays the running meal again, once", _panel._dishes().map(func(d): return str(d.get_meta("item"))), ["stew"])
    _world.meals = {"guest": {"item": "stew", "structure_id": "another-place", "left": 1}}
    _panel.open(_sid)
    _check("a meal somewhere else: no dish here", _panel._dishes().size(), 0)
    _panel.close()
    _done()


## LLM-769: the keeper's walks over the plan — the engine's KeeperPath rule —
## and where they stand to set a good down.
func _test_keeper_path_and_serve_square() -> void:
    _way_out(_sid, true)
    var room := InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    _check("the keeper's way is the keeper's", [InteriorRooms.keeper_walkable(room, Vector2i(17, 6)), InteriorRooms.walkable(room, Vector2i(17, 6))], [true, false])
    _check("the bar's solid corner is nobody's (LLM-1480)", InteriorRooms.keeper_walkable(room, Vector2i(15, 5)), false)
    _check("their own place too", InteriorRooms.keeper_walkable(room, Vector2i(17, 5)), true)
    _check("never the bar itself", InteriorRooms.keeper_walkable(room, Vector2i(16, 4)), false)
    _check("out from behind the bar and round the back of the table",
        InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(11, 4)),
        [Vector2i(17, 5), Vector2i(17, 6), Vector2i(17, 7), Vector2i(16, 7), Vector2i(15, 7), Vector2i(14, 7), Vector2i(14, 6), Vector2i(14, 5),
            Vector2i(14, 4), Vector2i(13, 4), Vector2i(12, 4), Vector2i(11, 4)])
    # Round the near benches by the strip in front of them, never over a seat
    # (LLM-1357): the engine's KeeperPath, square for square.
    var strip_way := [Vector2i(17, 5), Vector2i(17, 6), Vector2i(17, 7), Vector2i(16, 7), Vector2i(15, 7), Vector2i(14, 7)]
    for x in range(13, 0, -1):
        strip_way.append(Vector2i(x, 7))
    _check("to the dance floor along the strip, as the engine walks it",
        InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(0, 6)), strip_way + [Vector2i(1, 6), Vector2i(0, 6)])
    # The bench is a piece (LLM-1385): its square between the sitters is a
    # seat too, so they step up onto the bench from in front of the seat.
    _check("to a near bench seat: onto it only at the end",
        InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(3, 6)), strip_way.slice(0, 17) + [Vector2i(3, 6)])
    _check("never to a bench between its sitters", InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(4, 6)), [])
    _check("a blocked square: no path", InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(12, 5)), [])
    _check("from where they are mid-walk", InteriorRooms.keeper_path(room, Vector2i(14, 4), Vector2i(14, 4)), [Vector2i(14, 4)])
    var west_seat := Vector2(191, 87)
    _check("serving the west seat: from behind the table", InteriorRooms.serve_square(room, west_seat, {}), Vector2i(11, 4))
    _check("a square held: the next nearest", InteriorRooms.serve_square(room, west_seat, {Vector2i(11, 4): true}), Vector2i(12, 4))
    var everywhere := {}
    for y in 8:
        for x in 18:
            everywhere[Vector2i(x, y)] = true
    _check("all held: nowhere to stand (served across)", InteriorRooms.serve_square(room, west_seat, everywhere), Vector2i(-1, -1))
    _check("a seat is never stood on", InteriorRooms.serve_square(room, Vector2(176, 98), {}) != Vector2i(11, 6), true)
    _way_out(_sid, false)
    room = InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    _check("no way out: no path, nowhere to stand", [InteriorRooms.keeper_path(room, Vector2i(17, 5), Vector2i(11, 4)), InteriorRooms.serve_square(room, west_seat, {})], [[], Vector2i(-1, -1)])
    # The Inn: open floor below the keeper's place, in front of the desk —
    # with a way out they leave and come back only by it, never through the
    # desk (the engine's keeperStep).
    _way_out(INN, true)
    var inn := InteriorRooms.with_layout(InteriorRooms.room_for(INN), _catalog().rooms[INN])
    var out := InteriorRooms.keeper_path(inn, Vector2i(2, 4), Vector2i(2, 6))
    _check("the Inn keeper leaves by the way out", out.slice(0, 2), [Vector2i(2, 4), Vector2i(3, 4)])
    _check("never down through the desk", out.has(Vector2i(2, 5)) and out.find(Vector2i(2, 5)) == 1, false)
    var back := InteriorRooms.keeper_path(inn, Vector2i(2, 6), Vector2i(2, 4))
    _check("and comes back by it", back.slice(back.size() - 2), [Vector2i(3, 4), Vector2i(2, 4)])
    _way_out(INN, false)
    inn = InteriorRooms.with_layout(InteriorRooms.room_for(INN), _catalog().rooms[INN])
    _check("a room with no way out keeps free steps", InteriorRooms.keeper_path(inn, Vector2i(2, 4), Vector2i(2, 5)), [Vector2i(2, 4), Vector2i(2, 5)])
    _done()


## Whether a person's sprite keeps its height for 2 s of frames of the open
## window (LLM-1165: diners do not bob).
func _stays_still(id: String) -> bool:
    var spr: AnimatedSprite2D = _panel._sprite_of(_panel._holder(id))
    var rest := spr.position.y
    for i in 40:
        _panel._process(0.05)
        if not is_instance_valid(spr) or spr.position.y != rest:
            return false
    return true


## LLM-769: with a way out from behind the bar the keeper takes a meal up off
## the bar, carries it out by the keeper's way to the guest's table and sets it
## down; the guest eats, sitting still; when the meal is over the bowl is
## empty and the keeper walks over, takes it and carries it back to the bar.
func _test_tavern_keeper_walks_a_meal_to_the_table() -> void:
    _tavern_with_guest(0, true)
    var keeper: Node2D = _panel._tending()
    var home: Vector2 = keeper.get_meta("home")
    _world.apply_npc_meal_started({"id": "guest", "item": "porridge", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "porridge", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff.get_node_or_null("handoff_porridge")
    var bar := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    _check("set on the bar first", bowl != null and bowl.position == _panel._cell_at(bar), true)
    if bowl == null:
        _done()
        return
    _finish_walk(keeper)
    var t: Tween = bowl.get_meta("tween")
    t.custom_step(0.2)
    _check("down on the bar", [bowl.modulate.a, keeper.has_meta("walking")], [1.0, false])
    t.custom_step(_panel.PICK_UP_HOLD)
    var carry: Dictionary = _panel._handoff_now.get("carry", {})
    _check("taken up, to stand behind the table", carry.get("stand", null), Vector2(184, 78))
    _check("out by the keeper's way", (keeper.get_meta("route_left") as Array).slice(0, 3), [Vector2(272, 80), Vector2(275, 104), Vector2(275, 115)])
    (keeper.get_meta("walking") as Tween).custom_step(1.0)
    _panel._carry_follow()
    var side: float = {"east": _panel.CARRY_SIDE, "west": -_panel.CARRY_SIDE}.get(_panel._facing_of(keeper), 0.0)
    _check("the bowl goes with them, on the keeper", [bowl.get_parent() == keeper, _drawn_at(bowl)],
        [true, _panel._cell_at(keeper.position + Vector2(side, -_panel.CARRY_LIFT))])
    _finish_walk(keeper)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    _check("set down on the table in front of the guest", [bowl.position, bowl.get_meta("buyer", ""), bowl.is_queued_for_deletion()], [_panel._cell_at(table), "guest", false])
    _check("the bar is free, the keeper walks back", [_panel._handoff_now, keeper.has_meta("walking")], [{}, true])
    _check("back the way they came", (keeper.get_meta("route_left") as Array).has(Vector2(275, 104)), true)
    _finish_walk(keeper)
    _check("behind the bar again", keeper.position, home)

    _check("the guest eats, sitting still", _stays_still("guest"), true)

    _world.apply_npc_meal_ended({"id": "guest", "item": "porridge", "structure_id": _sid})
    _check("finished: the empty bowl", (bowl.get_child(0).texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["porridge_empty"]))
    _check("the keeper comes to the table for it", [_panel._handoff_now.get("clear") == bowl, _panel._handoff_now.get("stop"), keeper.has_meta("walking")], [true, Vector2(184, 78), true])
    _finish_walk(keeper)
    _check("takes it up and carries it back", [_panel._carrying(), keeper.has_meta("walking")], [true, true])
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(1.0)
    _check("onto the bar", bowl.position, _panel._cell_at(bar))
    (bowl.get_meta("tween") as Tween).custom_step(60.0)
    _check("and away", [bowl.is_queued_for_deletion(), _panel._handoff_now], [true, {}])
    _finish_walk(keeper)
    _check("the keeper behind the bar", keeper.position, home)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-769: a standing buyer — the player's character at the door — is handed
## the good from the square beside them, not thrown it across the room.
func _test_tavern_keeper_hands_to_a_standing_buyer() -> void:
    _tavern_with_guest(0, true)
    _person("pc", _farmer(), _sid)
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    _panel.on_pay_resolved(_sale("keeper", "pc", "porridge", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff_now["good"]
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    var carry: Dictionary = _panel._handoff_now.get("carry", {})
    var door := Vector2(_panel.room["door"]["x"], _panel.room["door"]["y"])
    # Beside the door on the strip in front of the near benches (LLM-1356).
    _check("to stand beside the door, not on it", [carry.get("stand"), carry.get("stay")], [Vector2(216, 115), false])
    _check("facing them", carry.get("facing"), str(_world.facing_from_vec(door - Vector2(216, 115))))
    _finish_walk(keeper)
    var t: Tween = bowl.get_meta("tween")
    var hands: Vector2 = _panel._cell_at(door + Vector2(0, -_panel.CARRY_LIFT))
    var from := bowl.position
    t.custom_step(0.1)
    _check("into their hands, fading", [bowl.position.distance_to(hands) < from.distance_to(hands), bowl.modulate.a < 1.0], [true, true])
    t.custom_step(60.0)
    _check("and gone, nothing on a table", [bowl.is_queued_for_deletion(), bowl.has_meta("buyer")], [true, false])
    _check("the keeper walks back", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    _check("behind the bar", keeper.position, keeper.get_meta("home"))
    _panel.close()
    _done()


## LLM-769: someone comes in while the keeper carries a meal: the redraw
## rebuilds the keeper where they had got to, and they carry on with it.
func _test_tavern_carry_survives_a_redraw() -> void:
    _tavern_with_guest(0, true)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff_now["good"]
    _finish_walk(_panel._tending())
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    (_panel._tending().get_meta("walking") as Tween).custom_step(1.5)
    var part_way: Vector2 = _panel._tending().position
    _person("newcomer", _farmer(), _sid)
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    _check("rebuilt where they had got to, still carrying", [keeper.position, keeper.has_meta("walking"), _panel._carrying()], [part_way, true, true])
    _check("the bowl outlives the old keeper's node, on the new one", [is_instance_valid(bowl), is_instance_valid(bowl) and bowl.get_parent() == keeper], [true, true])
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("then on the table", [bowl.position, bowl.get_meta("buyer", "")], [_panel._cell_at(table), "guest"])
    # Walking back when someone else comes in: back behind the bar all the same.
    _person("another", _farmer(), _sid)
    _panel.refresh()
    keeper = _panel._tending()
    _check("the walk back goes on", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    _check("behind the bar", keeper.position, keeper.get_meta("home"))
    _world.meals = {}
    _panel.close()
    _done()


## LLM-775: a carried dish rides on the keeper's node — behind their sprite
## when they face away (north), so their body hides it, in front of it
## otherwise, held CARRY_SIDE to the side facing east or west. Set down, it
## is back on the goods layer; a window reopened mid-carry leaves nothing on
## the keeper.
func _test_carried_dish_sorts_by_facing() -> void:
    _tavern_with_guest(0, true)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff_now["good"]
    var keeper: Node2D = _panel._tending()
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _check("carrying", _panel._carrying(), true)
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    var lift := Vector2(0, -_panel.CARRY_LIFT)
    var cases := [
        ["north", true, Vector2.ZERO],
        ["south", false, Vector2.ZERO],
        ["east", false, Vector2(_panel.CARRY_SIDE, 0)],
        ["west", false, Vector2(-_panel.CARRY_SIDE, 0)],
    ]
    for c in cases:
        spr.play(str(c[0]) + "_walk")
        _panel._carry_follow()
        var behind: bool = keeper.get_children().find(bowl) < keeper.get_children().find(spr)
        _check("facing %s: behind the sprite = %s, held at" % [c[0], c[1]], [bowl.get_parent() == keeper, behind, _drawn_at(bowl)],
            [true, c[1], _panel._cell_at(keeper.position + c[2] + lift)])
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("set down: back on the goods layer, on the table", [bowl.get_parent() == _panel._handoff, bowl.position], [true, _panel._cell_at(table)])
    _finish_walk(keeper)

    # Reopened mid-carry: the bowl is freed with the other goods, not left on the keeper.
    _world.meals = {}
    _tavern_with_guest(0, true)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    var mug: Node2D = _panel._handoff_now["good"]
    keeper = _panel._tending()
    _finish_walk(keeper)
    (mug.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _panel._carry_follow()
    _check("the mug on the keeper", mug.get_parent() == keeper, true)
    _panel.open(_sid)
    _check("reopened: the mug is gone, nothing rides on the keeper", is_instance_valid(mug), false)

    # Closed mid-carry, then another room opened: freed all the same.
    _world.meals = {}
    _tavern_with_guest(0, true)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    mug = _panel._handoff_now["good"]
    keeper = _panel._tending()
    _finish_walk(keeper)
    (mug.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _panel._carry_follow()
    _check("the mug on the keeper again", mug.get_parent() == keeper, true)
    _panel.close()
    _person("innkeeper", _farmer(), INN, {"work_structure_id": INN})
    _panel.open(INN)
    _check("closed, then the Inn opened: the mug is gone", is_instance_valid(mug), false)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-769 with LLM-768 slice 3: the engine walking the keeper (to stoke the
## hearth) wins — a meal they carry is on the table at once and they go on to
## the fire; a sale while they are away is served across, as with nobody
## behind the bar, and does not call them back.
func _test_tavern_engine_walk_wins() -> void:
    _tavern_with_guest(0, true)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff_now["good"]
    _finish_walk(_panel._tending())
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    (_panel._tending().get_meta("walking") as Tween).custom_step(0.5)
    _check("carrying", _panel._carrying(), true)
    var hearth := Vector2i(3, 4)
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": [hearth.x, hearth.y],
        "path": [[7, 5], [6, 5], [5, 5], [4, 5], [4, 4], [3, 4]]})
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    var at_hearth: Vector2 = _spot_point_of(InteriorRooms.spot_at(_panel.room, hearth))
    _check("the engine's walk: on to the hearth", [keeper.has_meta("walking"), (keeper.get_meta("route_left") as Array).back()], [true, at_hearth])
    _check("the meal is not carried any more", _panel._carrying(), false)
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("it is on the table", [bowl.position, bowl.get_meta("buyer", "")], [_panel._cell_at(table), "guest"])
    _check("and the keeper still on their way to the fire", (keeper.get_meta("route_left") as Array).back(), at_hearth)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    _check("a sale meanwhile: nobody comes to the bar for it", [str(_panel._handoff_now.get("keeper", "?")), (keeper.get_meta("route_left") as Array).back()], ["", at_hearth])
    var ale: Node2D = _panel._handoff_now["good"]
    (ale.get_meta("tween") as Tween).custom_step(60.0)
    _check("served across to the table", ale.position, _panel._cell_at(table))
    _world.meals = {}
    _panel.close()
    _done()


## LLM-769: a meal over before its bowl reaches the table (a short meal, or
## its end frame early) — carried, or sliding down — lands empty and is
## cleared at once, never left full on the table.
func _test_tavern_meal_over_before_the_bowl_lands() -> void:
    for landing in [false, true]:
        var when := "while it lands" if landing else "while it is carried"
        _tavern_with_guest(0, true)
        _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
        _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
        var bowl: Node2D = _panel._handoff_now["good"]
        var keeper: Node2D = _panel._tending()
        _finish_walk(keeper)
        (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
        if landing:
            _finish_walk(keeper)
            (bowl.get_meta("tween") as Tween).custom_step(0.05)
        _world.apply_npc_meal_ended({"id": "guest", "item": "stew", "structure_id": _sid})
        _finish_walk(keeper)
        (bowl.get_meta("tween") as Tween).custom_step(5.0)
        _check("meal over %s: the plate lands empty" % when, (bowl.get_child(0).texture as AtlasTexture).region, StallScenes.cell_rect(2 * StallScenes.GOODS["stew_empty"]))
        _check("meal over %s: and is cleared at once" % when, [bowl.has_meta("clearing"), _panel._handoff_now.get("clear") == bowl], [true, true])
        _world.meals = {}
        _panel.close()
    _done()


## LLM-769: the keeper goes while carrying a meal and another who works here,
## already in the room, becomes the one keeping it: they stay where they are
## drawn (their own square), never take over the first one's errand or
## position, and the meal is set down at once.
func _test_tavern_keeper_replaced_during_a_carry() -> void:
    _tavern_with_guest(0, true)
    _person("keeper2", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.refresh()
    _finish_walk(_panel._holder("keeper2"))
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    var bowl: Node2D = _panel._handoff_now["good"]
    _finish_walk(_panel._tending())
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    (_panel._tending().get_meta("walking") as Tween).custom_step(1.5)
    var second: Node2D = _panel._holder("keeper2")
    second.position += Vector2(3, 0)
    _world.placed_npcs["keeper"].free()
    _world.placed_npcs.erase("keeper")
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    _check("the other now keeps the room, at their own spot, standing", [str(keeper.name), keeper.position, keeper.has_meta("walking")], ["keeper2", keeper.get_meta("home"), false])
    _check("the meal no longer carried", _panel._carrying(), false)
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("set down on the table", [bowl.position, bowl.get_meta("buyer", "")], [_panel._cell_at(table), "guest"])
    _check("the new keeper is not sent anywhere", keeper.has_meta("walking"), false)
    _world.meals = {}
    _panel.close()
    _done()


## A bundle sale as the engine sends it (LLM-770): no single item, the goods
## in `lines`.
func _bundle(seller: String, buyer: String, lines: Array, eaten := true) -> Dictionary:
    var wire: Array = []
    for item in lines:
        wire.append({"item": item, "qty": 1})
    return {"seller_id": seller, "buyer_id": buyer, "item": "", "qty": 0, "lines": wire,
        "terminal_state": "accepted", "consume_now": eaten}


## LLM-770 (the live case: "raspberries, please. and an ale."): a bundle is one
## handoff — the keeper takes both up and carries them out in one trip; on the
## table each is its own dish, side by side, and each is cleared on its own —
## the ale after its while, the raspberries when that meal ends.
func _test_tavern_bundle_in_one_trip() -> void:
    _tavern_with_guest(0, true)
    _world.apply_npc_meal_started({"id": "guest", "item": "raspberries", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_bundle("keeper", "guest", ["raspberries", "ale"]))
    var group: Node2D = _panel._handoff_now.get("good", null)
    _check("one handoff for both", [group != null, _panel._handoffs.size()], [true, 0])
    if group == null:
        _done()
        return
    _check("both goods, side by side", group.get_children().map(func(n): return [str(n.get_meta("item")), n.position.x]),
        [["raspberries", -_panel.BUNDLE_STEP / 2.0], ["ale", _panel.BUNDLE_STEP / 2.0]])
    var keeper: Node2D = _panel._tending()
    _finish_walk(keeper)
    (group.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _check("taken up together", _panel._carrying(), true)
    _finish_walk(keeper)
    (group.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    var dishes := {}
    for dish in _panel._dishes():
        dishes[str(dish.get_meta("item"))] = dish
    _check("two dishes on the table, one trip", [dishes.keys(), _panel._handoff_now], [["raspberries", "ale"], {}])
    if dishes.size() != 2:
        _done()
        return
    var berries: Node2D = dishes["raspberries"]
    var ale: Node2D = dishes["ale"]
    _check("side by side at the guest's place", [berries.position, ale.position],
        [_panel._cell_at(table) + Vector2(-_panel.BUNDLE_STEP / 2.0, 0), _panel._cell_at(table) + Vector2(_panel.BUNDLE_STEP / 2.0, 0)])
    _check("the bundle's carrier is gone", group.is_queued_for_deletion(), true)
    _check("the raspberries wait on the meal, the ale on its while", [berries.has_meta("tween"), ale.has_meta("tween")], [false, true])
    (ale.get_meta("tween") as Tween).custom_step(_panel.TABLE_SECONDS + 1.0)
    _check("the ale cleared alone", [ale.has_meta("clearing"), berries.has_meta("clearing")], [true, false])
    _finish_handoff()
    _finish_walk(keeper)
    _finish_handoff()
    _finish_walk(keeper)
    _world.apply_npc_meal_ended({"id": "guest", "item": "raspberries", "structure_id": _sid})
    _check("the raspberries when their meal ends", berries.has_meta("clearing"), true)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-770: a meal over while its bundle is still in hand — that good lands
## and is cleared at once; the other stays.
func _test_bundle_meal_over_in_hand() -> void:
    _tavern_with_guest(0, true)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_bundle("keeper", "guest", ["stew", "ale"]))
    var group: Node2D = _panel._handoff_now["good"]
    var keeper: Node2D = _panel._tending()
    _finish_walk(keeper)
    (group.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _world.apply_npc_meal_ended({"id": "guest", "item": "stew", "structure_id": _sid})
    _finish_walk(keeper)
    (group.get_meta("tween") as Tween).custom_step(5.0)
    var stew: Node2D = null
    var ale: Node2D = null
    for child in _panel._handoff.get_children():
        if str(child.get_meta("item", "")) == "stew":
            stew = child
        elif str(child.get_meta("item", "")) == "ale":
            ale = child
    _check("the stew lands empty and is cleared", [stew != null and stew.has_meta("clearing"), stew != null and (stew.get_child(0).texture as AtlasTexture).region == StallScenes.cell_rect(2 * StallScenes.GOODS["stew_empty"])], [true, true])
    _check("the ale stays", [ale != null, ale != null and ale.has_meta("clearing")], [true, false])
    _world.meals = {}
    _panel.close()
    _done()


## LLM-770: a bundle's lines that cannot be drawn (a service) are left out; one
## drawable good is a plain handoff, and none at all is no handoff.
func _test_bundle_skips_what_cannot_be_drawn() -> void:
    _tavern_with_guest(0, true)
    _panel.on_pay_resolved(_bundle("keeper", "guest", ["nights_stay", "ale"]))
    var good: Node2D = _panel._handoff_now.get("good", null)
    _check("only the ale: a plain handoff", [good != null and str(good.get_meta("item", "")) == "ale", good != null and good.has_meta("lines"), str(_panel._handoff_now.get("item", ""))], [true, false, "ale"])
    _finish_handoff()
    _finish_walk(_panel._tending())
    _finish_handoff()
    _panel._handoff_now = {}
    _panel._handoffs = []
    _panel.on_pay_resolved(_bundle("keeper", "guest", ["nights_stay", "mending"]))
    _check("nothing drawable: no handoff", _panel._handoff_now, {})
    _panel.on_pay_resolved({"seller_id": "keeper", "buyer_id": "guest", "item": "", "qty": 0, "terminal_state": "accepted"})
    _check("an empty item and no lines: no handoff", _panel._handoff_now, {})
    _panel.close()
    _done()


## LLM-770: at a stall a bundle goes over the counter together.
func _test_stall_bundle_handed_over_together() -> void:
    _stall_with_buyer()
    var keeper: Node2D = _panel._staff.get_node("keeper")
    _panel.on_pay_resolved(_bundle("keeper", "buyer", ["apples", "nail"], false))
    var group: Node2D = _panel._handoff_now.get("good", null)
    _check("one handoff, both goods", [group != null and group.get_child_count() == 2, _panel._handoffs.size()], [true, 0])
    if group != null:
        _finish_walk(keeper)
        var t: Tween = group.get_meta("tween")
        t.custom_step(1.0)
        _check("set down together", group.modulate.a, 1.0)
        t.custom_step(60.0)
        _check("handed over together", [group.is_queued_for_deletion(), _panel._handoff_now], [true, {}])
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


func _spot_point_of(spot: Dictionary) -> Vector2:
    return Vector2(int(spot.get("x", 0)), int(spot.get("y", 0)))


func _test_tavern_serves_standing_and_at_the_door() -> void:
    _tavern_with_guest(5)
    _check("the guest is at the hearth", _panel.room["spots"][5]["id"], "hearth")
    var bar := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    var standing := Vector2(_panel.room["spots"][5]["x"], _panel.room["spots"][5]["y"] - 6)
    var serve: Dictionary = _panel._serve_to("guest", bar, true)
    _check("a standing guest: most of the way to them, then gone", serve, {"to": bar.lerp(standing, 0.6).round(), "stay": false})
    _person("pc", _farmer(), _sid)
    _panel.refresh()
    var door := Vector2(_panel.room["door"]["x"], _panel.room["door"]["y"] - 6)
    _check("the player's character at the door", _panel._serve_to("pc", bar, true), {"to": bar.lerp(door, 0.6).round(), "stay": false})
    _check("someone not drawn: it stays on the bar", _panel._serve_to("nobody", bar, true), {})
    _panel.on_pay_resolved(_sale("keeper", "nobody", "bread", "accepted", 1))
    var bread: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    _check("…and fades there", [bread.position, bread.is_queued_for_deletion()], [_panel._cell_at(bar), true])
    _panel.on_pay_resolved(_sale("keeper", "guest", "nights_stay", "accepted", 1))
    _check("a night's stay: nothing on the bar", _panel._handoff.get_children().filter(func(n): return not n.is_queued_for_deletion()).size(), 0)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1))
    _finish_handoff()
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_ale")
    _check("the ale went toward them and is gone", good != null and good.is_queued_for_deletion() and good.position.distance_to(_panel._cell_at(serve["to"])) < 1.0, true)
    _panel.close()
    _done()


func _test_tavern_keeper_buys() -> void:
    _tavern_with_guest(2)
    var keeper: Node2D = _panel._tending()
    _panel.on_pay_resolved(_sale("guest", "keeper", "carrots"))
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_carrots")
    _check("the carrots lie on the bar at once", good != null and good.modulate.a == 1.0, true)
    _check("the keeper comes for them", keeper.has_meta("walking"), true)
    if good != null:
        var on_bar := good.position
        _finish_handoff()
        _check("taken toward the keeper", good.position.x > on_bar.x, true)
    _panel.on_pay_resolved(_sale("guest", "keeper", "mending"))
    _check("a service bought: nothing", _panel._handoff_now, {})
    _panel.close()
    _done()


## The keeper's step back is for the keeper who made the sale: someone who
## has taken the bar since is left alone; the same keeper, redrawn and on a
## walk, is brought back all the same.
func _test_tavern_keeper_back_is_theirs() -> void:
    _tavern_with_guest(2)
    var keeper: Node2D = _panel._tending()
    keeper.position = Vector2(90, 86)
    _panel._keeper_back("someone-else")
    _check("another's step back leaves this keeper be", keeper.has_meta("walking"), false)
    _panel._walk(keeper, Vector2(95, 86), _panel.WALK_SPEED, "west")
    _panel._keeper_back("keeper")
    _finish_walk(keeper)
    _check("their own: brought back to their spot, a walk stopped for it", keeper.position, keeper.get_meta("home"))
    _panel.close()
    _done()


## Reopening the window mid-handoff — the good on the bar, or a meal on the
## table — stops it: nothing from the old handoff moves anyone afterwards.
func _test_reopen_stops_a_handoff() -> void:
    for meal in [false, true]:
        var where := "at the table" if meal else "on the bar"
        _tavern_with_guest(0)
        if meal:
            _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
        _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
        var keeper: Node2D = _panel._tending()
        _finish_walk(keeper)
        var old: Node2D = _panel._handoff_now["good"]
        var t: Tween = old.get_meta("tween")
        t.custom_step(1.0 if not meal else 6.0)
        _panel.open(_sid)
        _check("reopened (%s): the old good and its tween are gone" % where, [is_instance_valid(old), t.is_running()], [false, false])
        # A meal still running is laid afresh on the table; nothing else.
        _check("reopened (%s): nothing handed or queued" % where, [_panel._handoff.get_child_count(), _panel._handoff_now, _panel._handoffs], [1 if meal else 0, {}, []])
        keeper = _panel._tending()
        _check("reopened (%s): the keeper stands still at their spot" % where, [keeper.has_meta("walking"), keeper.position], [false, keeper.get_meta("home")])
    _world.meals = {}
    _panel.close()
    _done()


const INN := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"


## The Inn with its keeper behind the desk, the player's character at the
## door and `guest` at spot `spot`, and the keeper's way out from behind the
## desk.
func _inn_with_guest(spot: int) -> void:
    _clear_people()
    _panel.close()
    _world.meals = {}
    _way_out(INN, true)
    _person("keeper", _farmer(), INN, {"work_structure_id": INN})
    _person("pc", _farmer(), INN)
    _person("guest", _farmer(), INN)
    _panel.open(INN)
    _seat("guest", spot)
    _panel._signature = ""
    _panel.refresh()


## The people drawn in `layer` — a room's furniture shares the people's layer.
func _drawn(layer: Node2D) -> Array:
    var out: Array = []
    for child in layer.get_children():
        if not child.has_meta("piece"):
            out.append(child)
    return out


## The room's furniture and sorted animations, in the people's layer.
func _pieces() -> Array:
    var out: Array = []
    for child in _panel._people.get_children():
        if child.has_meta("piece") and not child.has_meta("seat") and not child.has_meta("flap"):
            out.append(child)
    return out


## The piece whose top-left is at (x, y), or null. Its offset is in the
## sheet's pixels (LLM-969), so it is scaled back to room pixels.
func _piece_at(x: int, y: int) -> Sprite2D:
    for p in _pieces():
        if p.position.x == x and p.position.y + p.offset.y * p.scale.y == y:
            return p
    return null


## The Inn's keeper stands behind the desk — the desk sorts in front of them
## — and comes and goes by the stairs; everyone else uses the door.
func _test_inn_keeper_behind_the_desk() -> void:
    _inn_with_guest(3)
    _check("the Inn has a room", _panel.is_open(), true)
    var desk := _piece_at(20, 54)
    _check("the desk is a piece", desk != null, true)
    var keeper: Node2D = _panel._people.get_node_or_null("keeper")
    _check("the keeper is drawn among the people", keeper != null, true)
    _check("the guest and the player's character too", [_panel._people.get_node_or_null("guest") != null, _panel._people.get_node_or_null("pc") != null], [true, true])
    _check("the keeper is the one tending", _panel._tending() == keeper, true)
    if keeper == null or desk == null:
        _done()
        return
    _check("the desk sorts in front of the keeper", keeper.position.y < desk.position.y, true)
    var guest: Node2D = _panel._people.get_node("guest")
    _check("a guest at the desk sorts in front of it", guest.position.y > desk.position.y, true)
    var stairs := Vector2(_panel.room["keeper_door"]["x"], _panel.room["keeper_door"]["y"])
    var door := Vector2(_panel.room["door"]["x"], _panel.room["door"]["y"])
    _check("the keeper's way is the stairs", _panel._doorway(keeper.position, true), stairs)
    _check("a guest's way is the door", _panel._doorway(Vector2(48, 100), false), door)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _panel._clip.position = Vector2.ZERO
    _check("a tap on the keeper finds them", str(_panel.thing_at((keeper.position + Vector2(0, -16)) * 4).get("id", "")), "keeper")
    # In from the village, the keeper comes by the front door as anyone does,
    # and it opens for them (LLM-1245).
    _clear_people()
    _panel._signature = ""
    _panel.refresh()
    _shut_near_door()
    var kc := _person("keeper", _farmer(), INN, {"work_structure_id": INN})
    _panel.refresh()
    keeper = _panel._people.get_node_or_null("keeper")
    _check("in from the village by the front door, from out of sight below it", keeper != null and keeper.position == _panel._past_door(InteriorRooms.OUTSIDE)
        and keeper.get_meta("route_left")[0] == door and keeper.has_meta("entering"), true)
    _check("the front door opens for them", _panel._near_hold > 0.0, true)
    _finish_walk(keeper)
    _check("then at the desk", keeper.position, keeper.get_meta("home"))
    # Speaking does not stop the keeper as it stops a stall's bustle.
    _panel._walk(keeper, Vector2(30, 66), _panel.WALK_SPEED, "south")
    _panel.say("keeper", "Welcome to the Inn.")
    _check("a room's keeper keeps walking while speaking", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    # Up to the hall, the keeper goes by the stairs, behind the desk, and the
    # front door stays shut.
    _shut_near_door()
    kc.set_meta("room", "hall")
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("keeper")
    _check("the keeper walks out", ghost != null, true)
    if ghost != null:
        _check("no front door for the stairs", ghost.has_meta("door_swing"), false)
        _finish_walk(ghost)
        _check("up the stairs", ghost.position, stairs)
        _check("behind the desk", ghost.position.y < desk.position.y, true)
    _check("the front door stays shut", _panel._near_hold, 0.0)
    # Back down from the hall: down the stairs, the front door shut.
    kc.remove_meta("room")
    _panel.refresh()
    keeper = _panel._people.get_node_or_null("keeper")
    _check("back down the stairs", keeper != null and keeper.position == stairs and keeper.has_meta("entering"), true)
    _check("the front door shut still", _panel._near_hold, 0.0)
    _finish_walk(keeper)
    # Out to the village: by the front door, which opens as they reach it.
    kc.set_meta("inside", false)
    kc.set_meta("inside_structure_id", "")
    _panel.refresh()
    ghost = _panel._leaving("keeper")
    _check("the keeper walks out to the village", ghost != null and ghost.has_meta("door_swing"), true)
    if ghost != null and ghost.has_meta("door_swing"):
        # The walk, the door's timer and the door's swing run together: shut on
        # the way, fully open as they reach it, and solid all the while.
        var walk: Tween = ghost.get_meta("walking")
        var opens: Tween = ghost.get_meta("door_swing")
        var way: Array = (ghost.get_meta("route_left") as Array).slice(0, -1)
        _check("by the door's own square", way.back(), door)
        var before: float = _panel._walk_seconds(ghost.position, way) - _panel.HALL_DOOR_SWING - 0.05
        _check("a walk long enough to open the door first", before > 0.0, true)
        walk.custom_step(before)
        opens.custom_step(before)
        _panel._shut_doors(before)
        _check("the door shut on the way to it", [_panel._near_hold, door_frame()], [0.0, 0])
        var rest: float = 0.05 + _panel.HALL_DOOR_SWING + 0.1
        walk.custom_step(rest)
        opens.custom_step(rest)
        _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.01)
        _check("in the doorway: fully open, and they are solid",
            [door_frame(), ghost.position.y > door.y, ghost.modulate.a], [2, true, 1.0])
        var cut: Control = ghost.get_node(_panel.DOOR_CUT)
        _check("cut off at the room's bottom edge", is_equal_approx(ghost.position.y + cut.position.y + cut.size.y, float(_panel.room["size"].y)), true)
        _panel._shut_doors(5.0)
        _check("the door held open while they are in it, however long the frame", door_frame(), 2)
        _finish_walk(ghost)
        _check("out by the front door, out of sight", ghost.position, _panel._past_door(InteriorRooms.OUTSIDE))
    _panel.close()
    _done()


## The near door's frame: 0 shut, 2 fully open.
func door_frame() -> int:
    return _panel._near_door.frame if _panel._near_door != null else -1


## Let the near door run through its hold and swing shut.
func _shut_near_door() -> void:
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)


## The fire, the pot and the candle play their strips: the fire as part of the
## wall, the pot and the candle sorted with the furniture; the Tavern's fire
## is part of its wall, and nothing among its furniture plays.
func _test_inn_animations() -> void:
    _inn_with_guest(0)
    var anims: Array = _panel.room["anims"]
    var pot_spec: Dictionary = {}
    var wall := 0
    for a in anims:
        if str(a["sheet"]).ends_with("inn_pot.png"):
            pot_spec = a
        if not a.has("sort_y"):
            wall += 1
    _check("the fire is part of the wall", _wall_anim_count(), wall)
    var pot := _piece_at(int(pot_spec["x"]), int(pot_spec["y"]))
    _check("the pot is drawn among the furniture", pot != null, true)
    if pot != null:
        _check("sorted at its line", pot.position.y, float(pot_spec["sort_y"]))
        _check("its strip in frames", pot.hframes, int(pot_spec["frames"]))
        var step := 1.0 / float(pot_spec["fps"])
        # From the start of a frame, so a step crosses exactly one boundary.
        _panel._anim_time = 0.0
        _panel._animate(0.0)
        _check("the first frame at the start", pot.frame, 0)
        _panel._animate(step * 1.5)
        _check("the next frame after a frame's time", pot.frame, 1)
        _panel._animate(step * float(pot.hframes))
        _check("round again after the whole strip", pot.frame, 1)
    _panel._process(0.5)
    _check("the window's clock runs them", _panel._anim_time > 0.5, true)
    _panel.open(_sid)
    var playing := 0
    for p in _pieces():
        if p.has_meta("fps"):
            playing += 1
    _check("the Tavern's fire only, on the wall", [_wall_anim_count(), playing], [1, 0])
    # Upstairs straight from the common room: a room without anims has none,
    # and the fire did not stay behind.
    _panel.open(_sid, "hall")
    playing = 0
    for p in _pieces():
        if p.has_meta("fps"):
            playing += 1
    _check("the Tavern's hall has none", [_panel.room.get("title", ""), _panel._anims.get_child_count(), playing], ["Upstairs", 0, 0])
    _panel.close()
    _done()


## LLM-1262: every room's hearth fire is a HearthFire, not a strip played in
## order; the window runs it on the day in its windows and its building's
## hearth_lit_until (object_hearth_changed), so a stoke flares it; a stir
## at the pot over it pokes it, a stir elsewhere does not.
func _test_hearth_fire_in_the_room() -> void:
    _clear_people()
    _panel.close()
    for key in InteriorRooms.ROOMS:
        for anim in InteriorRooms.ROOMS[key].get("anims", []):
            if str(anim.get("sheet", "")).contains("_fire"):
                _check("%s: its fire is a hearth fire" % key, str(anim.get("kind", "")), "fire")
    _panel.open(_sid)
    var hearths: Array = _panel._hearths()
    _check("the Tavern has one hearth fire", hearths.size(), 1)
    if hearths.size() != 1:
        _panel.close()
        _done()
        return
    var fire: HearthFire = hearths[0]
    _check("on the wall, not among the furniture", fire.get_parent(), _panel._anims)
    _check("no strip played in order for it", fire.has_meta("fps"), false)
    var flames: Sprite2D = fire.get_node("Flames")
    _check("its flames drawn by the fire shader", (flames.material as ShaderMaterial).shader, HearthFire.SHADER)
    var building := Node2D.new()
    _world.placed_objects[_sid] = building
    building.set_meta("hearth_lit_until", NOW_HEARTH + 600.0)
    _panel._tend_hearths(0.016)
    _check("the hearth as the window opened is no stoke", fire._flare, 0.0)
    building.set_meta("hearth_lit_until", NOW_HEARTH + 4000.0)
    _panel._tend_hearths(0.016)
    _check("object_hearth_changed's later burn-out time flares it", fire._flare > 0.9, true)
    # The building off the map a while (its hearth not known), then placed
    # again, a new node under the same id with the same burn-out time: no
    # stoke, the time was never out.
    fire._flare = 0.0
    _world.placed_objects.erase(_sid)
    building.free()
    _panel._tend_hearths(0.016)
    # Placed, but its hearth meta not set yet: not known either.
    building = Node2D.new()
    _world.placed_objects[_sid] = building
    _panel._tend_hearths(0.016)
    building.set_meta("hearth_lit_until", NOW_HEARTH + 4000.0)
    _panel._tend_hearths(0.016)
    _check("placed again at the same burn-out time: no stoke", fire._flare, 0.0)
    building.set_meta("hearth_lit_until", NOW_HEARTH + 5000.0)
    _panel._tend_hearths(0.016)
    _check("and wood on it after: a stoke", fire._flare > 0.9, true)
    # LLM-1631: with no wood on it the Tavern's fire burns low, never out.
    building.set_meta("hearth_lit_until", 0.0)
    for i in 200:
        _panel._tend_hearths(0.1)
    _check("no wood on it: low, not out", [fire._burn <= HearthFire.LOW_CAP + 0.001, fire._burn >= HearthFire.BURN_LOW - 0.001, fire.is_out()], [true, true, false])
    fire._flare = 0.0
    var stirrer := Node2D.new()
    stirrer.position = fire.coals() + Vector2(15, 10)
    _panel._new_bout(stirrer, "stir")
    _check("a stir at the pot over it pokes it", fire._flare, HearthFire.POKE)
    fire._flare = 0.0
    _panel._new_bout(stirrer, "wipe")
    _check("wiping by it does not", fire._flare, 0.0)
    stirrer.position = fire.coals() + Vector2(_panel.POKE_REACH + 5, 0)
    _panel._new_bout(stirrer, "stir")
    _check("a stir across the room does not", fire._flare, 0.0)
    stirrer.free()
    _world.placed_objects.erase(_sid)
    building.free()
    _panel.close()
    _done()


## The Meeting House's fire (LLM-1580) is out while its hearth has no wood, and in a
## village where it is no hearth: not low as the Tavern's. It is caught when it is fed,
## and goes out by the clock with nobody telling the client.
func _test_meeting_house_fire_goes_out() -> void:
    _clear_people()
    _panel.close()
    _panel.open(MEETING)
    var hearths: Array = _panel._hearths()
    _check("the Meeting House has one hearth fire", hearths.size(), 1)
    if hearths.size() != 1:
        _panel.close()
        _done()
        return
    var fire: HearthFire = hearths[0]
    _panel._tend_hearths(0.016)
    _check("nothing known of its hearth: out", [fire.is_out(), fire._alight], [true, 0.0])
    var building := Node2D.new()
    _world.placed_objects[MEETING] = building
    building.set_meta("hearth_lit_until", 0.0)
    _panel._tend_hearths(0.016)
    _check("no wood on it: out", fire.is_out(), true)
    building.set_meta("hearth_lit_until", NOW_HEARTH + 4000.0)
    _panel._tend_hearths(0.016)
    _check("fed: it catches", [fire.is_out(), fire._flare > 0.9], [false, true])
    _world.placed_objects.erase(MEETING)
    _panel._tend_hearths(0.016)
    _check("the building off the map a while: as it was", fire.is_out(), false)
    _world.placed_objects[MEETING] = building
    var clock: float = _world._engine_clock_unix
    _world._engine_clock_unix = NOW_HEARTH
    _world._engine_clock_read_ms = Time.get_ticks_msec()
    _panel._tend_hearths(0.016)
    _check("the clock known, wood on it still: burning", fire.is_out(), false)
    _world._engine_clock_unix = NOW_HEARTH + 4001.0
    _panel._tend_hearths(0.016)
    _check("burned down by the clock: out", fire.is_out(), true)
    building.set_meta("hearth_lit_until", NOW_HEARTH + 9000.0)
    _panel._tend_hearths(0.016)
    _check("fed again: it catches", fire.is_out(), false)
    _world.placed_objects.erase(MEETING)
    _world._engine_clock_unix = NOW_HEARTH + 9001.0
    _panel._tend_hearths(0.016)
    _check("burned down while the building is off the map: out", fire.is_out(), true)
    _world._engine_clock_unix = clock
    _world.placed_objects.erase(MEETING)
    building.free()
    _panel.close()
    _done()


## A home's fire burns while a villager is home and is out while none is
## (LLM-1277): as the window opens, at once; going out, it dies away over
## OUT_SECONDS; a villager coming home stokes it. A player alone in the room
## does not keep it in. The Tavern's fire, no home's, burns with nobody there.
func _test_home_fire_follows_who_is_home() -> void:
    _clear_people()
    _panel.close()
    var home := HOME + "home_red_small"
    _panel.open(home)
    _check("the home's room is a home's", _panel._is_home(), true)
    var hearths: Array = _panel._hearths()
    _check("the home has one hearth fire", hearths.size(), 1)
    if hearths.size() != 1:
        _panel.close()
        _done()
        return
    var fire: HearthFire = hearths[0]
    _person("pc", _farmer(), home, {"actor_kind": "pc"})
    _panel._tend_hearths(0.016)
    _check("a player alone in the room: out as the window opens, at once", [fire.is_out(), fire._alight, fire._flare], [true, 0.0, 0.0])
    _check("out: no flame drawn", _fire_param(fire, "alight"), 0.0)
    var ann := _person("ann", _farmer(), home, {"actor_kind": "npc_stateful"})
    _panel._tend_hearths(0.016)
    _check("a villager comes home: it catches, stoked", [fire.is_out(), fire._flare > 0.9], [false, true])
    for i in int(HearthFire.CATCH_SECONDS * 60.0) + 2:
        _panel._tend_hearths(1.0 / 60.0)
    _check("caught in CATCH_SECONDS", fire._alight, 1.0)
    _check("a home's fire is not the engine's to feed: not held low", [fire.fed, fire._top(0.0, NOW_HEARTH)], [false, 1.0])
    # Without wood it is out, whoever is home (LLM-1581).
    var house := Node2D.new()
    house.set_meta("home_fire_out", true)
    _panel.world.placed_objects[home] = house
    _panel._tend_hearths(0.5)
    _check("no wood: it dies away with her in the room", [fire.is_out(), fire._alight < 1.0], [true, true])
    house.set_meta("home_fire_out", false)
    _panel._tend_hearths(0.016)
    _check("wood has come: it catches again", fire.is_out(), false)
    _panel.world.placed_objects.erase(home)
    house.free()
    for i in int(HearthFire.CATCH_SECONDS * 60.0) + 2:
        _panel._tend_hearths(1.0 / 60.0)
    ann.set_meta("inside_structure_id", "")
    ann.set_meta("inside", false)
    _panel._tend_hearths(0.5)
    _check("the villager goes out: it is dying away", [fire.is_out(), fire._alight > 0.0 and fire._alight < 1.0], [true, true])
    for i in int(HearthFire.OUT_SECONDS * 2.0) + 2:
        _panel._tend_hearths(0.5)
    _check("out in OUT_SECONDS", fire._alight, 0.0)
    _panel.close()
    _clear_people()
    _panel.open(_sid)
    _check("the Tavern's room is no home's", _panel._is_home(), false)
    hearths = _panel._hearths()
    if hearths.size() == 1:
        _panel._tend_hearths(0.016)
        _check("the Tavern's fire with nobody in: not put out", (hearths[0] as HearthFire).is_out(), false)
    _panel.close()
    _done()


func _fire_param(fire: HearthFire, name: String) -> Variant:
    return ((fire.get_node("Flames") as Sprite2D).material as ShaderMaterial).get_shader_parameter(name)


## A bowl of porridge sold at the desk is set on it; the keeper takes it up,
## comes out by the way out (LLM-769) and sets it on the table in front of the
## bench where the guest sits. The finished bowl is empty and fetched back.
func _test_inn_serves_porridge_to_the_bench() -> void:
    _inn_with_guest(0)
    var keeper: Node2D = _panel._tending()
    _world.apply_npc_meal_started({"id": "guest", "item": "porridge", "structure_id": INN, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "porridge", "accepted", 1, true))
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_porridge")
    var desk := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    _check("the porridge goes on the desk", good != null and good.position == _panel._cell_at(desk), true)
    var desk_piece := _piece_at(20, 54)
    _check("the keeper steps to it, behind the desk", [keeper.has_meta("walking"), desk_piece != null and (_panel._handoff_now["stop"] as Vector2).y < desk_piece.position.y], [true, true])
    if good == null:
        _done()
        return
    _finish_walk(keeper)
    (good.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _check("taken up, out by the way out", [_panel._carrying(), (keeper.get_meta("route_left") as Array).front()], [true, InteriorRooms.middle(_panel.room, Vector2i(4, 4))])
    _check("to stand behind the table", _panel._handoff_now["carry"]["stand"], InteriorRooms.middle(_panel.room, Vector2i(5, 4)))
    _finish_walk(keeper)
    (good.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("set on the table in front of the bench", good.position, _panel._cell_at(table))
    _check("and stays while the meal runs", good.is_queued_for_deletion(), false)
    _finish_walk(keeper)
    _check("the keeper back behind the desk", keeper.position, keeper.get_meta("home"))
    _world.apply_npc_meal_ended({"id": "guest", "item": "porridge", "structure_id": INN})
    _check("cleared when it ends, empty", [good.has_meta("clearing"), (good.get_child(0).texture as AtlasTexture).region],
        [true, StallScenes.cell_rect(2 * StallScenes.GOODS["porridge_empty"])])
    _finish_walk(keeper)
    _finish_walk(keeper)
    (good.get_meta("tween") as Tween).custom_step(60.0)
    _check("carried back to the desk and gone", [good.is_queued_for_deletion(), _panel._handoff_now], [true, {}])
    _finish_walk(keeper)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-772: a room draws no goods of its own, so nothing asked for the goods
## sheet until a sale came — and that sale was dropped while it downloaded.
## Opening a room asks for the sheet straight away.
func _test_room_open_fetches_the_goods_sheet() -> void:
    _clear_people()
    _panel.close()
    var asked := []
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        asked.append(path)
        return _blank(128, 112)
    _person("keeper", _farmer(), INN, {"work_structure_id": INN})
    _panel.open(INN)
    _check("opening the Inn asks for the goods sheet", asked.has(StallScenes.GOODS_SHEET), true)
    _panel.texture_hook = hook
    _panel.close()
    _done()


## LLM-772, the live case: the player's character sits on the Inn's bench and
## buys porridge before the goods sheet has come down. The sale waits; when
## the sheet arrives Hannah carries the bowl out and sets it on the table in
## front of the player, as for any seated diner.
func _test_inn_sale_waits_for_the_goods_sheet() -> void:
    _clear_people()
    _panel.close()
    _world.meals = {}
    _way_out(INN, true)
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return null if path == StallScenes.GOODS_SHEET else _blank(128, 112)
    _person("keeper", _farmer(), INN, {"work_structure_id": INN})
    _person("pc", _farmer(), INN)
    _panel.open(INN)
    _seat("pc", 0)
    _panel._signature = ""
    _panel.refresh()
    var keeper: Node2D = _panel._tending()
    _world.apply_npc_meal_started({"id": "pc", "item": "porridge", "structure_id": INN, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "pc", "porridge", "accepted", 1, true))
    _check("no sheet yet: nothing on the desk, the keeper stays", [_panel._handoff.get_child_count(), keeper.has_meta("walking")], [0, false])
    _panel.texture_hook = hook
    _panel._on_texture_arrived(StallScenes.GOODS_SHEET)
    var bowl: Node2D = _panel._handoff.get_node_or_null("handoff_porridge")
    var desk := Vector2(_panel.room["bar"]["x"], _panel.room["bar"]["y"])
    _check("the sheet arrives: the porridge goes on the desk", bowl != null and bowl.position == _panel._cell_at(desk), true)
    if bowl == null:
        _world.meals = {}
        _panel.close()
        _done()
        return
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(_panel.PICK_UP_HOLD + 0.2)
    _check("taken up and carried out", _panel._carrying(), true)
    _finish_walk(keeper)
    (bowl.get_meta("tween") as Tween).custom_step(5.0)
    var table := Vector2(_panel.room["spots"][0]["serve"]["x"], _panel.room["spots"][0]["serve"]["y"])
    _check("set on the table in front of the player", [bowl.position, bowl.get_meta("buyer", "")], [_panel._cell_at(table), "pc"])
    _finish_walk(keeper)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-772: the sheet never comes. The waits double up to SHEET_RETRY_MAX;
## after SHEET_RETRY_LIMIT tries the waiting sale is dropped from the window
## (the engine settled it — only the picture is lost) and the queue is empty.
func _test_room_sale_gives_up_on_the_sheet() -> void:
    _inn_with_guest(0)
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return null if path == StallScenes.GOODS_SHEET else _blank(128, 112)
    _panel.on_pay_resolved(_sale("keeper", "guest", "porridge", "accepted", 1, true))
    var waits := []
    for i in _panel.SHEET_RETRY_LIMIT:
        _panel._retry_sheet(_panel.SHEET_RETRY_MAX + 1.0)
        waits.append(_panel._sheet_retry_left)
    _check("the waits double, capped", waits, [6.0, 12.0, 24.0, 48.0, 60.0, 60.0])
    _check("still waiting after the last try", _panel._handoffs.size(), 1)
    _panel._retry_sheet(_panel.SHEET_RETRY_MAX + 1.0)
    _check("then dropped: nothing queued, nothing drawn", [_panel._handoffs.size(), _panel._handoff.get_child_count(), _panel._sheet_retries], [0, 0, 0])
    _panel.texture_hook = hook
    _world.meals = {}
    _panel.close()
    _done()


## LLM-767: a room's furniture is drawn among the people, each piece sorted
## by its own line — the Tavern's keeper stands inside the bar, its back arm
## behind them and its front arm in front; a diner sits in front of their
## chair and the table. The pieces outlive a redraw of the people, wait for
## their sheet, and what lies on the bar and tables is drawn over everyone
## (at a stall, still under the customers).
func _test_room_pieces() -> void:
    _tavern_with_guest(0)
    var pieces: Array = _panel.room["pieces"]
    _check("one sprite per piece", _pieces().size(), pieces.size())
    var back := _piece_at(242, 50)
    var front := _piece_at(242, 80)
    _check("the bar is two pieces", back != null and front != null, true)
    if back == null or front == null:
        _done()
        return
    var spec: Dictionary = pieces[0]
    var d := int(_panel.room.get("density", 1))
    _check("a piece is cut from the sheet where it stands", back.region_rect, Rect2(int(spec["x"]) * d, int(spec["y"]) * d, int(spec["w"]) * d, int(spec["h"]) * d))
    _check("and stands at its sort line", back.position, Vector2(spec["x"], spec["sort_y"]))
    var keeper: Node2D = _panel._tending()
    _check("the keeper stands between the bar's arms", [keeper.position.y > back.position.y, keeper.position.y < front.position.y], [true, true])
    var guest: Node2D = _panel._people.get_node("guest")
    var table := _piece_at(182, 72)
    _check("the diner sits in front of the table", guest.position.y > table.position.y, true)
    # LLM-1067: a seat's back is behind its sitter, its near side in front.
    var chair: Array = _panel._people.get_children().filter(func(n): return n.has_meta("seat") and n.position.x == guest.position.x)
    _check("the diner sits in their chair", chair.map(func(n): return n.position.y > guest.position.y), [false, true])
    # A tap on furniture finds nobody; a person over furniture is still found.
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _panel._clip.position = Vector2.ZERO
    # The probes land on the painted furniture itself, not on floor between
    # it (the window here draws blank sheets; the packed art is read
    # directly, at its density).
    var art := (load("res://assets/interiors/tavern_pieces.png") as Texture2D).get_image()
    var on_art := func(at: Vector2) -> bool: return art.get_pixelv(Vector2i(at * d)).a > 0.5
    var over_bar := keeper.position + Vector2(0, -16)
    _check("the probes are on the bar's, the table's and the bar's art behind the keeper",
        [on_art.call(Vector2(262, 104)), on_art.call(Vector2(196, 74)), on_art.call(over_bar)], [true, true, true])
    _check("a tap on the bar's front finds nothing", _panel.thing_at(Vector2(262, 104) * 4), {})
    _check("a tap on the table's far side finds nothing", _panel.thing_at(Vector2(196, 74) * 4), {})
    _check("a tap on the keeper over the bar finds them", str(_panel.thing_at(over_bar * 4).get("id", "")), "keeper")
    # A newcomer redraws the people; the furniture stays as it was.
    var before := _pieces()
    _person("newcomer", _farmer(), _sid)
    _panel.refresh()
    _check("someone came in", _panel._people.get_node_or_null("newcomer") != null, true)
    _check("the furniture is not rebuilt", _pieces(), before)
    # What lies on the bar and tables over the people in a room; under the
    # customers at a stall.
    _check("in a room goods are over the people", _panel._handoff.get_index() > _panel._people.get_index(), true)
    _place_stall()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _panel.open(STALL)
    _check("at a stall under the customers", _panel._handoff.get_index() < _panel._people.get_index(), true)
    _check("a stall has no pieces", _pieces().size(), 0)
    _panel.wares_hook = Callable()
    _panel.open(_sid)
    _check("back in a room, over them again", _panel._handoff.get_index() > _panel._people.get_index(), true)
    # The pieces' sheet still downloading: none until it lands.
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return null if path.ends_with("_pieces.png") else _blank(128, 112)
    _panel._apply_textures()
    _check("no sheet yet, no pieces", _pieces().size(), 0)
    _panel.texture_hook = hook
    _panel._apply_textures()
    _check("then the pieces", _pieces().size(), pieces.size())
    _panel.close()
    _done()


## LLM-768: people stand where the engine put them. A square on a station is
## drawn at the station; any other open square at its middle; no square (every
## square taken, or the plan not loaded) is counted, not drawn. The frames move
## a person's square, and a plan that lands after the window opened is used.
func _test_room_squares() -> void:
    var room := InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    var plan: Dictionary = _catalog().rooms[_sid]
    var st: Dictionary = plan["stations"][0]
    var spot := InteriorRooms.spot_at(room, InteriorRooms.square_of(st["square"]))
    _check("a station's square is drawn at the station", [spot["x"], spot["y"], spot["pose"]], [int(st["at"][0]), int(st["at"][1]), st["pose"]])
    _check("the door's square at the door", InteriorRooms.spot_at(room, InteriorRooms.square_of(plan["door"]["square"])), room["door"])
    var floor := InteriorRooms.spot_at(room, Vector2i(10, 5))
    _check("a plain square at its middle, standing", [floor["x"], floor["y"], floor["pose"]], [168, 94, "stand"])
    _check("off the grid: nowhere", InteriorRooms.spot_at(room, Vector2i(9, 9)), {})
    _check("no square: nowhere", InteriorRooms.spot_at(room, Vector2i(-1, -1)), {})
    _check("no plan merged: nowhere", InteriorRooms.spot_at(InteriorRooms.room_for(_sid), Vector2i(0, 4)), {})

    _clear_people()
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _person("guest", _farmer(), _sid)
    var unplaced := _person("unplaced", _farmer(), _sid)
    unplaced.remove_meta("room_square")
    _panel.open(_sid)
    var guest: Node2D = _panel._people.get_node_or_null("guest")
    _finish_walk(guest)
    var guest_spot := InteriorRooms.spot_at(_panel.room, InteriorRooms.square_of(_world.placed_npcs["guest"].get_meta("room_square")))
    _check("the guest stands on their square", guest != null and guest.position == Vector2(guest_spot["x"], guest_spot["y"]), true)
    _check("no square: not drawn, counted", [_panel._people.get_node_or_null("unplaced") == null, _panel.more_label.text], [true, "and 1 more"])

    # The engine moves the guest: npc_room_square_changed.
    _world.apply_npc_room_square_change({"id": "guest", "structure_id": _sid, "square": [10, 5]})
    _check("the frame sets the square", _world.placed_npcs["guest"].get_meta("room_square"), [10, 5])
    _panel.refresh()
    guest = _panel._people.get_node("guest")
    _finish_walk(guest)
    _check("drawn on the new square", guest.position, Vector2(168, 94))
    _world.apply_npc_room_square_change({"id": "guest", "structure_id": _sid})
    _check("a frame with no square takes it away", _world.placed_npcs["guest"].has_meta("room_square"), false)
    _world.apply_npc_inside_change({"id": "guest", "inside": true, "inside_structure_id": _sid, "room_square": [2, 4]})
    _check("npc_inside_changed carries the square", _world.placed_npcs["guest"].get_meta("room_square"), [2, 4])
    _world.apply_npc_inside_change({"id": "guest", "inside": false})
    _check("leaving drops it", _world.placed_npcs["guest"].has_meta("room_square"), false)
    _panel.close()

    # The plans not loaded yet: nobody drawn; once they land, everyone is.
    var plans: Dictionary = _catalog().rooms
    _catalog().rooms = {}
    _clear_people()
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _world.placed_npcs["keeper"].set_meta("room_square", plan["keeper"]["square"])
    _panel.open(_sid)
    _check("no plan: nobody drawn", _drawn(_panel._people).size(), 0)
    _catalog().rooms = plans
    _panel._signature = ""
    _panel.refresh()
    _check("the plan lands: the keeper is drawn", _panel._people.get_node_or_null("keeper") != null, true)
    _panel.close()
    _done()


## LLM-768 slice (ii): a tap on the floor or a free seat asks to walk there
## (floor_tapped, the square); the engine's frame carries the path and the
## character walks it square by square — carrying on across a redraw — and
## sits on arriving at a seat.
func _test_room_walk() -> void:
    var room := InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    var plan: Dictionary = _catalog().rooms[_sid]
    var west: Dictionary = {}
    for st in plan["stations"]:
        if st["id"] == "seat_west":
            west = st
    var west_sq := InteriorRooms.square_of(west["square"])
    var west_at := Vector2(int(west["at"][0]), int(west["at"][1]))
    _check("open floor is walkable", InteriorRooms.walkable(room, Vector2i(10, 4)), true)
    _check("the table is not", InteriorRooms.walkable(room, Vector2i(12, 6)), false)
    _check("the keeper's place is not", InteriorRooms.walkable(room, InteriorRooms.square_of(plan["keeper"]["square"])), false)
    _check("off the grid is not", InteriorRooms.walkable(room, Vector2i(18, 0)), false)
    _check("a tap on a seat is its square", InteriorRooms.square_at(room, west_at + Vector2(0, -12)), west_sq)
    _check("a tap on open floor is that square", InteriorRooms.square_at(room, Vector2(168, 66)), Vector2i(10, 4))
    _check("a tap on the wall is nothing", InteriorRooms.square_at(room, Vector2(200, 20)), Vector2i(-1, -1))
    var path := [[14, 7], [14, 6], [14, 5], [14, 4], [13, 4], [12, 4], [11, 4], [10, 4], [10, 5], [10, 6], [11, 6]]
    var points := InteriorRooms.route(room, path)
    _check("a route: a point per square after the first", points.size(), 10)
    _check("square middles on the way", [points[0], points[5]], [Vector2(232, 110), Vector2(184, 78)])
    _check("the seat's own point at the end", points[-1], west_at)
    # Along the strip in front of the near benches (LLM-1356), drawn only half:
    # the feet just over the near wall all the way, then the seat's own point.
    var strip := InteriorRooms.route(room, [[14, 7], [13, 7], [12, 7], [11, 7], [11, 6]])
    _check("along the strip, above the near wall", strip, [Vector2(216, 115), Vector2(200, 115), Vector2(184, 115), west_at])

    _clear_people()
    _person("pc", _farmer(), _sid)
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var tapped := []
    var on_tap := func(sq: Vector2i): tapped.append(sq)
    _panel.floor_tapped.connect(on_tap)
    var talked := []
    var on_talk := func(id: String): talked.append(id)
    _panel.person_clicked.connect(on_talk)
    _tap_stage((west_at + Vector2(0, -12)) * 4)
    _tap_stage(Vector2(200, 20) * 4)
    var keeper_at := Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"])
    _tap_stage((keeper_at + Vector2(0, -10)) * 4)
    _check("a tap on the seat asks for it; the wall asks nothing; a person is talk", [tapped, talked], [[west_sq], ["keeper"]])
    # Not drawn in this room (the character is elsewhere): no walking.
    _panel.pc_actor_id = "someone-else"
    _tap_stage(Vector2(168, 66) * 4)
    _check("not here: a tap asks nothing", tapped.size(), 1)
    _panel.pc_actor_id = "pc"

    # The engine's frame: the character walks the path, not straight there.
    var redraws := []
    var on_change := func(id: String): redraws.append(id)
    _world.room_square_changed.connect(on_change)
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "square": west["square"], "path": path})
    _check("the frame is announced", redraws, ["pc"])
    _panel.refresh()
    var pc: Node2D = _panel._people.get_node("pc")
    var door := Vector2(_panel.room["door"]["x"], _panel.room["door"]["y"])
    _check("sets off from the door", [pc.position, pc.has_meta("walking")], [door, true])
    (pc.get_meta("walking") as Tween).custom_step(3.0)
    var part_way := pc.position
    _check("on the way, four legs behind them", (pc.get_meta("route_left") as Array).size(), 6)
    # Someone comes in mid-walk: the redraw carries on from where they got to.
    _person("guest", _farmer(), _sid)
    _panel.refresh()
    pc = _panel._people.get_node("pc")
    _check("redrawn mid-walk: where they had got to, still walking", [pc.position, pc.has_meta("walking")], [part_way, true])
    _check("redrawn mid-walk: the same legs left", (pc.get_meta("route_left") as Array).size(), 6)
    _finish_walk(pc)
    var spr: AnimatedSprite2D = pc.get_child(0)
    _check("at the seat, sitting", [pc.position, spr.animation, pc.has_meta("route_left")],
        [west_at, StringName(str(west["facing"]) + "_seat"), false])
    # A later redraw does not walk the old path again.
    _person("another", _farmer(), _sid)
    _panel.refresh()
    pc = _panel._people.get_node("pc")
    _check("a later redraw: seated, not walking", [pc.position, pc.has_meta("walking")], [west_at, false])
    # A square given in place (waking, say) drops the path.
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "square": [0, 4]})
    _check("a square with no path: no path kept", _world.placed_npcs["pc"].has_meta("room_path"), false)

    _world.room_square_changed.disconnect(on_change)
    _panel.floor_tapped.disconnect(on_tap)
    _panel.person_clicked.disconnect(on_talk)
    _panel.close()
    _done()


## LLM-768 slice (iii): the engine walks the keeper out from behind the bar by
## the keeper's way ('k' squares) to the hearth to stoke, and back; the window
## walks them along the path. A tap never asks for a keeper's-way square.
func _test_keeper_walks_to_the_hearth() -> void:
    var plan: Dictionary = _catalog().rooms[_sid]
    var room := InteriorRooms.with_layout(InteriorRooms.room_for(_sid), plan)
    var hearth: Dictionary = {}
    for st in plan["stations"]:
        if st.get("use", []).has("stoke"):
            hearth = st
    _check("the plan names a stoke station", hearth.is_empty(), false)
    var keeper_sq := InteriorRooms.square_of(plan["keeper"]["square"])
    _check("the keeper's way is not the player's", InteriorRooms.walkable(room, Vector2i(17, 6)), false)

    _clear_people()
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    var path := [[17, 5], [17, 6], [17, 7], [16, 7], [15, 7], [14, 7], [14, 6], [14, 5], [14, 4], [13, 4]]
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": hearth["square"], "path": path})
    _panel.refresh()
    var k: Node2D = _panel._people.get_node("keeper")
    _check("sets off from behind the bar", [k.position, k.has_meta("walking")],
        [Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"]), true])
    # Behind the bar's front arm (its depth line, sort 99) on the way out.
    (k.get_meta("walking") as Tween).custom_step(0.8)
    _check("on the keeper's way, behind the bar's front", k.position.y < 99.0 and k.position.x > 242.0, true)
    _finish_walk(k)
    var spr: AnimatedSprite2D = k.get_child(0)
    _check("at the hearth, facing the fire", [k.position, spr.animation],
        [Vector2(int(hearth["at"][0]), int(hearth["at"][1])), StringName(str(hearth["facing"]) + "_idle")])
    var back := path.duplicate()
    back.reverse()
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": [keeper_sq.x, keeper_sq.y], "path": back})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    _finish_walk(k)
    _check("back behind the bar", k.position, Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"]))
    _panel.close()
    _done()


## LLM-1208: someone the engine has at a chore works there, with the motion and
## the way the plan gives; they stand for the player's words, and a sale calls a
## keeper from it.
func _test_room_work() -> void:
    _clear_people()
    var inn := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
    var sprite := _salem()
    _person("keeper", sprite, inn, {"work_structure_id": inn})
    _person("hand", sprite, inn)
    _person("pc", sprite, inn)
    _world.placed_npcs["hand"].set_meta("room_square", [4, 4])
    _panel.open(inn)
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [5, 4], "path": [[4, 4], [5, 4]], "chore": "pot"})
    _panel.refresh()
    var hand: Node2D = _panel._holder("hand")
    var spr: AnimatedSprite2D = _panel._sprite_of(hand)
    _panel._chores(0.1)
    _check("no work on the way there", String(spr.animation).ends_with("_stir"), false)
    _finish_walk(hand)
    _panel._chores(0.1)
    _check("at the pot's side, stirring it", [hand.position, spr.animation], [Vector2(94, 64), &"west_stir"])

    _panel._on_npc_spoke("pc", "", "How goes the work?", "pc", "", inn, [], 0.0, 0.0, "", "", "", {}, true, [])
    _panel._chores(0.1)
    _check("stands for the player's words", String(spr.animation).ends_with("_idle"), true)
    _panel._chores(_panel.TALK_HOLD)
    _check("and goes back to work", spr.animation, &"west_stir")
    _panel._on_npc_spoke("pc", "", "Good day, Hannah.", "pc", "", inn, [], 0.0, 0.0, "", "", "", {}, true, ["pc", "keeper"])
    _panel._chores(0.1)
    _check("not for words said to someone else", spr.animation, &"west_stir")
    _panel._chores(_panel.TALK_HOLD)

    # A chore in place: no walk, the same square.
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": inn, "square": [2, 4], "chore": "desk"})
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [3, 5], "path": [[5, 4], [4, 4], [4, 5], [3, 5]], "chore": "sweep_desk"})
    _panel.refresh()
    _finish_walk(_panel._holder("hand"))
    _panel._chores(0.1)
    _check("the keeper wipes the desk", _panel._sprite_of(_panel._holder("keeper")).animation, &"south_wipe")
    _check("the hand sweeps the floor", String(_panel._sprite_of(_panel._holder("hand")).animation).ends_with("_sweep"), true)

    # A sale calls the keeper from the pot, and they go back to it.
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": inn, "square": [5, 4], "path": [[2, 4], [3, 4], [4, 4], [5, 4]], "chore": "pot"})
    _panel.refresh()
    var keeper: Node2D = _panel._holder("keeper")
    _finish_walk(keeper)
    _panel._chores(0.1)
    _check("the keeper stirs the pot", _panel._sprite_of(keeper).animation, &"west_stir")
    _panel.on_pay_resolved(_sale("keeper", "hand", "porridge", "accepted", 1, false))
    _panel._chores(0.1)
    _check("leaves it for a sale", [keeper.has_meta("walking"), _panel._sprite_of(keeper).animation != &"west_stir"], [true, true])
    _finish_walk(keeper)
    _check("at the desk with it", keeper.position, Vector2(_panel.room["reach"]["x"], _panel.room["reach"]["y"]))
    for i in 6:
        _finish_handoff()
    _check("the sale is done", _panel._handoff_now.is_empty(), true)
    _finish_walk(keeper)
    _panel._chores(0.1)
    _check("and goes back to it after", [keeper.position, _panel._sprite_of(keeper).animation], [Vector2(94, 64), &"west_stir"])

    # Told to stop on the way to the pot: they walk on to the square, no jump.
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": inn, "square": [2, 4], "path": [[5, 4], [4, 4], [3, 4], [2, 4]]})
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [5, 4], "path": [[3, 5], [4, 5], [4, 4], [5, 4]], "chore": "pot"})
    _panel.refresh()
    var from: Vector2 = _panel._holder("hand").position
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [5, 4]})
    _panel.refresh()
    hand = _panel._holder("hand")
    _check("still on the way", [hand.position, hand.has_meta("walking")], [from, true])
    _finish_walk(hand)
    _check("to the square's own place", hand.position, Vector2(88, 78))

    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [3, 5]})
    _panel.refresh()
    _panel._chores(0.1)
    _check("the work over, they stand", String(_panel._sprite_of(_panel._holder("hand")).animation).ends_with("_idle"), true)
    _panel.close()
    _done()


## LLM-1242: a worker stops for as long as their own line is up, works in bouts
## with pauses, and steps along the counter between them; a redraw keeps the
## place they stepped to, and stirring stays at the pot.
func _test_room_work_rhythm() -> void:
    _clear_people()
    var inn := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
    var sprite := _salem()
    _person("keeper", sprite, inn, {"work_structure_id": inn})
    _person("hand", sprite, inn)
    _world.placed_npcs["hand"].set_meta("room_square", [5, 4])
    _panel.open(inn)
    _panel._chore_rng.seed = 1242
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": inn, "square": [2, 4], "chore": "desk"})
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [5, 4], "chore": "pot"})
    _panel.refresh()
    var keeper: Node2D = _panel._holder("keeper")
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    _panel._chores(0.1)
    _check("wipes the desk", spr.animation, &"south_wipe")
    # A long bout, so only her line can stand her (not a pause).
    _panel._chore_beat["keeper"]["left"] = 100.0

    _panel._on_npc_spoke("keeper", "", "Good morrow to you, and welcome to the inn. Porridge is hot and the beds are aired.", "npc", "", inn, [], 0.0, 0.0, "", "", "", {}, true, [])
    _panel._chores(_panel.SPEAK_HOLD + 1.0)
    _check("still stands while her line is up", String(spr.animation).ends_with("_idle"), true)
    keeper.get_node(_panel.BUBBLE_NODE).free()
    _panel._chores(0.1)
    _check("back to work when it is gone", spr.animation, &"south_wipe")

    _panel._chores(_panel.CHORE_BOUT_MAX)
    _check("a pause after a bout", [String(spr.animation).ends_with("_idle"), keeper.has_meta("walking")], [true, false])
    var was := keeper.position
    _panel._chores(_panel.CHORE_PAUSE_MAX)
    _check("then steps along the desk", keeper.has_meta("walking"), true)
    _finish_walk(keeper)
    var moved := keeper.position - was
    _check("along it, not off it", [moved.y, absf(moved.x) >= _panel.CHORE_STEP_MIN, absf(keeper.position.x - (keeper.get_meta("home") as Vector2).x) <= _panel.CHORE_ROAM_ALONG],
        [0.0, true, true])
    _panel._chores(0.1)
    _check("and works there", spr.animation, &"south_wipe")

    var stepped := keeper.position
    _person("guest", sprite, inn)
    _world.placed_npcs["guest"].set_meta("room_square", [5, 6])
    _panel.refresh()
    keeper = _panel._holder("keeper")
    _check("a redraw keeps her place", [keeper.position, keeper.has_meta("walking")], [stepped, false])

    # Her line cuts a step short: she stands where she got to.
    spr = _panel._sprite_of(keeper)
    _panel._chores(0.1)
    _panel._chores(_panel.CHORE_BOUT_MAX)
    _panel._chores(_panel.CHORE_PAUSE_MAX)
    _check("steps again", keeper.has_meta("chore_step"), true)
    (keeper.get_meta("walking") as Tween).custom_step(0.05)
    var midway := keeper.position
    _panel._on_npc_spoke("keeper", "", "A moment, sir.", "npc", "", inn, [], 0.0, 0.0, "", "", "", {}, true, [])
    _panel._chores(0.1)
    _check("her line stops the step", [keeper.has_meta("walking"), keeper.has_meta("chore_step"), keeper.position, String(spr.animation).ends_with("_idle")],
        [false, false, midway, true])

    # New work close by in the same square: they go to its spot, not stay put.
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [4, 5], "path": [[5, 4], [4, 4], [4, 5]], "chore": "table"})
    _panel.refresh()
    _finish_walk(_panel._holder("hand"))
    _check("at the table", _panel._holder("hand").position, Vector2(69, 95))
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [4, 5], "chore": "sweep_floor"})
    _panel.refresh()
    var sweeper: Node2D = _panel._holder("hand")
    _finish_walk(sweeper)
    var sweep_home := Vector2(int(_panel._spot_of["hand"]["x"]), int(_panel._spot_of["hand"]["y"]))
    _check("to the sweeping's own place", [sweep_home != Vector2(69, 95), sweeper.position], [true, sweep_home])
    # A sweeper at the far corner of their patch keeps it over a redraw.
    sweeper.position = sweep_home + _panel.CHORE_ROAM_SWEEP
    _person("guest2", sprite, inn)
    _world.placed_npcs["guest2"].set_meta("room_square", [6, 6])
    _panel.refresh()
    _check("the corner kept", _panel._holder("hand").position, sweep_home + _panel.CHORE_ROAM_SWEEP)

    # A step's way keeps off blocked squares, a corner clipped between two
    # points on it too: (0, 5) to (1, 6) on the Inn's plan passes the corner
    # of the wall square (1, 5).
    var walker := Node2D.new()
    walker.position = Vector2(12.0, 93.5)
    _check("the wall's corner is not floor", InteriorRooms.walkable(_panel.room, Vector2i(1, 5)), false)
    _check("a way that clips it is refused", _panel._clear_way(walker, Vector2(72, 94), Vector2(20.0, 97.5)), false)
    _check("a way down the open side is not", _panel._clear_way(walker, Vector2(72, 94), Vector2(12.0, 100.0)), true)
    walker.free()

    var hand: Node2D = _panel._holder("hand")
    _world.apply_npc_room_square_change({"id": "hand", "structure_id": inn, "square": [5, 4], "path": [[4, 5], [4, 4], [5, 4]], "chore": "pot"})
    _panel.refresh()
    hand = _panel._holder("hand")
    _finish_walk(hand)
    _check("stirring stays at the pot", _panel._chore_step(hand, _panel._spot_of["hand"]), false)
    _panel.close()
    _done()


## A tap on furniture walks to the nearest free place to stand beside it (Jeff,
## 10-13: a tap on the bar counter did nothing): the counter is the bar, the
## table its nearer chair; past TAP_REACH (high on the wall) nothing.
func _test_tap_on_furniture() -> void:
    var room := InteriorRooms.with_layout(InteriorRooms.room_for(_sid), _catalog().rooms[_sid])
    # Low on the counter's front: the lowest bar place (there are two more
    # above it, which taps higher on the counter's side reach).
    var counter := Vector2(260, 100)
    _check("the counter is not floor", InteriorRooms.walkable(room, Vector2i(16, 5)), false)
    _check("a tap on the counter: the bar", InteriorRooms.square_at(room, counter), Vector2i(14, 5))
    _check("the bar held: the next place within reach", InteriorRooms.square_at(room, counter, {Vector2i(14, 5): true}), Vector2i(14, 4))
    _check("a tap halfway up the counter: the middle bar place", InteriorRooms.square_at(room, Vector2(256, 82)), Vector2i(14, 4))
    _check("a tap high on the counter: the upper bar place", InteriorRooms.square_at(room, Vector2(256, 62)), Vector2i(14, 3))
    for spot in room["spots"]:
        if _panel._bar_place(spot):
            _check("a tap at the feet of %s is that place" % spot["id"], InteriorRooms.square_at(room, Vector2(spot["x"], spot["y"] - 1)), spot["square"])
    _check("a tap on the table: the nearer chair", InteriorRooms.square_at(room, Vector2(192, 88)), Vector2i(11, 6))
    _check("high on the wall: nothing", InteriorRooms.square_at(room, Vector2(200, 20)), Vector2i(-1, -1))

    _clear_people()
    _person("pc", _farmer(), _sid)
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var tapped := []
    var on_tap := func(sq: Vector2i): tapped.append(sq)
    _panel.floor_tapped.connect(on_tap)
    _tap_stage(counter * 4)
    # Someone now stands at the bar: the same tap goes to the next place.
    _person("drinker", _farmer(), _sid)
    _world.placed_npcs["drinker"].set_meta("room_square", [14, 5])
    _panel._signature = ""
    _panel.refresh()
    _finish_walk(_panel._people.get_node("drinker"))
    _tap_stage(counter * 4)
    _check("taps on the counter, free then held", tapped, [Vector2i(14, 5), Vector2i(14, 4)])
    _panel.floor_tapped.disconnect(on_tap)
    _panel.close()
    _done()


## Put `id` in (or out of) the engine's repair window on `object_id`, as the
## npc_source_activity_changed frame leaves the world's container.
func _set_mending(id: String, object_id: String) -> void:
    var c: Node2D = _world.placed_npcs[id]
    c.set_meta("source_activity_kind", "repair" if object_id != "" else "")
    c.set_meta("source_activity_object_id", object_id)


## Knocks heard through the panel's sound seam.
var _knocks: Array = []


func _listen() -> void:
    _knocks = []
    _panel.sound_hook = func(sound_name: String): _knocks.append(sound_name)


func _chips_on(holder: Node2D) -> int:
    var n := 0
    for child in holder.get_children():
        if child.get_script() == _panel.WorkChipsScript:
            n += 1
    return n


## The drawn holder for villager `id`, or null.
func _hit(id: String) -> Node2D:
    for entry in _panel._hits:
        if str(entry["id"]) == id and is_instance_valid(entry["holder"]):
            return entry["holder"]
    return null


## LLM-1092: the wright's equipment job inside a stall is bench work — the
## hammer (the smith motion) where he stands, the anvil ring and grit on its
## strike frame — and he stands as before when the window closes.
func _test_wright_services_at_the_bench() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _person("wright", _farmer(), STALL, {})
    _panel.open(STALL)
    _listen()
    var wright := _hit("wright")
    _check("the wright is drawn inside", wright != null, true)
    if wright == null:
        _panel.close()
        _done()
        return
    var spr: AnimatedSprite2D = _panel._sprite_of(wright)
    var stood := spr.animation
    var c: Node2D = _world.placed_npcs["wright"]
    c.set_meta("source_activity_kind", "service")
    c.set_meta("source_activity_object_id", STALL)
    _panel._mend(0.01)
    var side := "east" if wright.position.x >= float(_panel.room["size"].x) / 2.0 else "west"
    _check("servicing: the hammer, to the nearer side", [wright.has_meta("mend"), spr.animation], [true, StringName(side + "_smith")])
    spr.frame = _panel.SMITH_STRIKE_FRAME
    _panel._mend(0.01)
    _check("the strike: grit and the anvil ring", [_chips_on(wright), _knocks], [1, ["anvil_strike"]])
    c.set_meta("source_activity_kind", "")
    _panel._mend(0.01)
    _check("done: standing as before", [wright.has_meta("mend"), spr.animation], [false, stood])
    _panel.sound_hook = Callable()
    _panel.close()
    _done()


## LLM-780: a farmer-base keeper mending their stall swings the hatchet
## sideways where they stand (never north or south); each strike throws chips
## and knocks; no bustle meanwhile; a word stops the work a while; the repair's
## end stands them as before. A repair of something else is not this one.
func _test_stall_keeper_mends() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    _listen()
    var keeper: Node2D = _panel._staff.get_node("keeper")
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    var stood := spr.animation
    _set_mending("keeper", "well")
    _panel._mend(0.01)
    _check("mending something else: not here", [keeper.has_meta("mend"), spr.animation], [false, stood])
    _set_mending("keeper", STALL)
    _panel._mend(0.01)
    var side := "east" if keeper.position.x >= float(_panel.room["size"].x) / 2.0 else "west"
    _check("mending the stall: the hatchet, swung to the nearer side", [keeper.has_meta("mend"), spr.animation], [true, StringName(side + "_chop")])
    spr.frame = _panel.WorkAim.STRIKE_FRAME
    _panel._mend(0.01)
    _check("the strike: chips and a knock", [_chips_on(keeper), _knocks], [1, ["hammer_miss"]])
    _panel._mend(0.01)
    _check("one blow per strike", _knocks.size(), 1)
    var at := keeper.position
    for i in 5:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
    _check("no bustle while mending", [keeper.has_meta("walking"), keeper.position], [false, at])

    # A word: they stop, facing the customers, then go back to it.
    _panel.say("keeper", "A moment.")
    _panel._mend(0.01)
    _check("speaking: the work stops", spr.animation, &"south_idle")
    _panel._mend(_panel.SPEAK_HOLD - 0.5)
    _check("a while", spr.animation, &"south_idle")
    _panel._mend(1.0)
    _check("then back to it", spr.animation, StringName(side + "_chop"))

    # A redraw (someone arrives) keeps them at it.
    _at_tile("buyer", _farmer(), Vector2i(8, 21))
    _panel.refresh()
    keeper = _panel._staff.get_node("keeper")
    spr = _panel._sprite_of(keeper)
    _panel._mend(0.01)
    _check("a redraw: still at it", spr.animation, StringName(side + "_chop"))

    # The repair over: they stand as before, and bustle again.
    _set_mending("keeper", "")
    _panel._mend(0.01)
    _check("done: standing as before", [keeper.has_meta("mend"), spr.animation], [false, stood])
    _panel._bustle_left = 0.0
    _panel._bustle(0.01)
    _check("bustling again", keeper.has_meta("walking"), true)
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-780: a one-sheet pack sprite has no hatchet: it dips at each blow, on
## its own beat, with chips and a knock, and stands back up when the repair
## ends.
func _test_pack_keeper_mends_by_stand_in() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _pack(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    _listen()
    var keeper: Node2D = _panel._staff.get_node("keeper")
    var spr: AnimatedSprite2D = _panel._sprite_of(keeper)
    var rest := spr.position.y
    var stood := spr.animation
    _set_mending("keeper", STALL)
    var dips := 0
    var step := 0.05
    for i in int(round(_panel.MEND_PERIOD * 3.0 / step)):
        _panel._mend(step)
        if spr.position.y == rest + _panel.MEND_DIP:
            dips += 1
    _check("a pack keeper does not swing", [keeper.has_meta("mend"), spr.animation], [true, stood])
    _check("dips at each blow", dips > 0, true)
    _check("a knock a beat, three beats", _knocks.size(), 3)
    _check("chips with each", _chips_on(keeper), 3)
    _set_mending("keeper", "")
    _panel._mend(step)
    _check("done: stood back up", [keeper.has_meta("mend"), spr.position.y], [false, rest])
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-780: at a smithy, a repair calls the keeper back from the forge work
## and a hand back from the bellows; each mends at their spot once there.
func _test_smithy_crew_leaves_off_to_mend() -> void:
    _open_smithy_crew(["hand"], [], ["horseshoe"])
    _listen()
    var keeper: Node2D = _panel._tending()
    var hand: Node2D = _panel._staff.get_node("hand")
    var keeper_home: Vector2 = keeper.get_meta("home")
    var hand_home: Vector2 = hand.get_meta("home")
    _panel._bustle_rng.seed = 11
    _check("the keeper off to the forge work", _start_forge(keeper), true)
    _finish_walk(keeper)
    _check("the hand off to the bellows", _send_to_bellows(hand), true)
    _finish_walk(hand)
    _set_mending("keeper", STALL)
    _set_mending("hand", STALL)
    _panel._bustle(0.01)
    _panel._hands_turn(0.01)
    _check("both leave off and walk back", [keeper.has_meta("forge"), keeper.has_meta("walking"), hand.has_meta("pulling"), hand.has_meta("walking")], [false, true, false, true])
    _panel._mend(0.01)
    _check("no work on the way", [keeper.has_meta("mend"), hand.has_meta("mend")], [false, false])
    _finish_walk(keeper)
    _finish_walk(hand)
    _check("back at their spots", [keeper.position, hand.position], [keeper_home, hand_home])
    _panel._mend(0.01)
    _check("both mending there, swinging", [String(_anim(keeper)).ends_with("_chop"), String(_anim(hand)).ends_with("_chop")], [true, true])
    for i in 60:
        _panel._bustle_left = 0.0
        _panel._bustle(0.01)
        hand.set_meta("turn_left", 0.0)
        _panel._hands_turn(0.01)
    _check("no forge work, no bellows while mending", [keeper.has_meta("forge"), hand.has_meta("bellows")], [false, false])
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-780: a Tavern keeper mending swings behind the bar; a sale takes them
## off it to serve (no swing while walking or handing over), and back at the
## bar they go back to it.
func _test_tavern_keeper_mends_and_serves() -> void:
    _tavern_with_guest(0)
    _listen()
    var keeper: Node2D = _panel._tending()
    _set_mending("keeper", _sid)
    _panel._mend(0.01)
    _check("mending behind the bar: swinging", String(_anim(keeper)).ends_with("_chop"), true)
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    _panel._mend(0.01)
    _check("a sale: off to serve, the work stopped", [keeper.has_meta("walking"), keeper.has_meta("mend"), String(_anim(keeper)).ends_with("_chop")], [true, false, false])
    _finish_walk(keeper)
    _panel._mend(0.01)
    _check("handing over: not yet", keeper.has_meta("mend"), false)
    var good: Node2D = _panel._handoff.get_node_or_null("handoff_stew")
    if good != null and good.has_meta("tween"):
        (good.get_meta("tween") as Tween).custom_step(60.0)
    _finish_walk(keeper)
    _check("the handoff done", _panel._handoff_now, {})
    _panel._mend(0.01)
    _check("back to the work", [keeper.has_meta("mend"), String(_anim(keeper)).ends_with("_chop")], [true, true])
    _set_mending("keeper", "")
    _panel._mend(0.01)
    _check("done: no swing", String(_anim(keeper)).ends_with("_chop"), false)
    _panel.sound_hook = Callable()
    _panel.close()
    _done()


## LLM-780 (code_review): a word holds the work whether it comes before the
## first mend frame or mid-swing, and a redraw during the hold does not cut it
## short.
func _test_mender_speech_hold_outlasts_a_redraw() -> void:
    _clear_people()
    _place_stall()
    _panel.close()
    _panel.wares_hook = func(_s: String) -> Array: return []
    _person("keeper", _farmer(), STALL, {"work_structure_id": STALL})
    _panel.open(STALL)
    _listen()
    var keeper: Node2D = _panel._staff.get_node("keeper")
    # The repair arrives and the keeper speaks before any mend frame.
    _set_mending("keeper", STALL)
    _panel.say("keeper", "Just a moment.")
    _panel._mend(0.01)
    _check("spoke before the first frame: not swinging", String(_anim(keeper)).ends_with("_chop"), false)

    # A redraw mid-hold: still standing.
    _panel._mend(1.0)
    _at_tile("buyer", _farmer(), Vector2i(8, 21))
    _panel.refresh()
    keeper = _panel._staff.get_node("keeper")
    _panel._mend(0.01)
    _check("a redraw mid-hold: still not swinging", String(_anim(keeper)).ends_with("_chop"), false)
    _panel._mend(_panel.SPEAK_HOLD)
    _check("the hold over: swinging", String(_anim(keeper)).ends_with("_chop"), true)

    # Reopening the window forgets a hold.
    _panel.say("keeper", "Once more.")
    _panel.close()
    _panel.open(STALL)
    keeper = _panel._staff.get_node("keeper")
    _panel._mend(0.01)
    _check("reopened: no hold carried over", String(_anim(keeper)).ends_with("_chop"), true)
    _panel.sound_hook = Callable()
    _panel.close()
    _panel.wares_hook = Callable()
    _done()


## LLM-781: the Tavern's plan has three places at the bar, facing it, each with
## a serve point on the bar top; the hearth is not one.
func _test_tavern_bar_places() -> void:
    _tavern_with_guest(0)
    var spots: Array = _panel.room["spots"]
    var bar: Array = []
    for spot in spots:
        if _panel._bar_place(spot):
            bar.append(spot)
    _check("three bar places", bar.size(), 3)
    for spot in bar:
        _check("a bar place faces the bar, with a serve point", [str(spot["facing"]), spot.has("serve")], ["east", true])
    _check("the hearth is no bar place", spots.any(func(s): return s["id"] == "hearth" and not _panel._bar_place(s)), true)
    _panel.close()
    _done()


## LLM-781: stew for a guest at the bar is set across the bar in front of them
## (not carried round it), stays while they eat, and is cleared from behind
## the bar.
func _test_tavern_serves_stew_at_the_bar() -> void:
    _tavern_with_guest(2, true)
    var keeper: Node2D = _panel._tending()
    var spot: Dictionary = _panel.room["spots"][2]
    var at := Vector2(spot["serve"]["x"], spot["serve"]["y"])
    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.on_pay_resolved(_sale("keeper", "guest", "stew", "accepted", 1, true))
    _check("served across the bar, not carried round it", _panel._waiter_target(), {})
    var good: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    _check("on the bar in front of them, staying", [good.position, good.is_queued_for_deletion(), good.has_meta("at_bar")], [_panel._cell_at(at), false, true])
    _check("the bar is free for the next", _panel._handoff_now, {})
    _check("eaten there, standing still", _stays_still("guest"), true)
    _world.apply_npc_meal_ended({"id": "guest", "item": "stew", "structure_id": _sid})
    _check("the meal over: cleared from behind the bar", [good.has_meta("clearing"), bool(_panel._handoff_now.get("fetch", false))], [true, false])
    _finish_walk(keeper)
    if good.has_meta("tween"):
        (good.get_meta("tween") as Tween).custom_step(60.0)
    _check("gone", good.is_queued_for_deletion(), true)
    _panel.close()
    _done()


## LLM-781: ale for a farmer-base guest at the bar is in their hand — the
## drink-standing pose facing the bar, the tankard off the bar — until it is
## done; then they stand and the empty tankard is left on the bar.
func _test_tavern_drink_at_the_bar() -> void:
    _tavern_with_guest(3, true)
    var spot: Dictionary = _panel.room["spots"][3]
    var at := Vector2(spot["serve"]["x"], spot["serve"]["y"])
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    var good: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    _check("the ale on the bar in front of them", [good.position, good.is_queued_for_deletion()], [_panel._cell_at(at), false])
    _panel._eat()
    var guest: Node2D = _panel._holder("guest")
    _check("drinking: the pose, facing the bar", _anim(guest), &"east_drink")
    _check("the tankard in hand, not on the bar", good.visible, false)
    _check("standing still while drinking", _stays_still("guest"), true)
    # A redraw keeps them at it.
    _toggle_pc()
    guest = _panel._holder("guest")
    _panel._eat()
    _check("a redraw: still drinking", [_anim(guest), good.visible], [&"east_drink", false])
    (good.get_meta("tween") as Tween).custom_step(_panel.TABLE_SECONDS + 1.0)
    _panel._eat()
    var empty := StallScenes.cell_rect(2 * StallScenes.goods_index("ale_empty"))
    _check("done: they stand, facing the bar", _anim(guest), &"east_idle")
    _check("the empty on the bar for the keeper", [good.visible, good.has_meta("clearing"), (good.get_child(0).texture as AtlasTexture).region], [true, true, empty])
    _panel.close()
    _done()


## LLM-1222: the room's music waits while its fiddler is drawn walking in.
func _test_fiddler_on_the_way() -> void:
    _tavern_with_guest(0, true, _salem())
    _world.music_at = _sid
    _world.music_by = "guest"
    var guest: Node2D = _panel._holder("guest")
    guest.remove_meta("entering")
    _check("at their place", _panel.fiddler_on_the_way(), false)
    guest.set_meta("walking", create_tween())
    _check("walking", _panel.fiddler_on_the_way(), true)
    (guest.get_meta("walking") as Tween).kill()
    guest.remove_meta("walking")
    _world.music_by = "keeper"
    guest.set_meta("entering", true)
    _check("someone else walking in", _panel.fiddler_on_the_way(), false)
    guest.remove_meta("entering")
    # The engine walks them from a seat to the stage: on the way until they stop.
    _world.music_by = "guest"
    var c: Node2D = _world.placed_npcs["guest"]
    var path := [[int(c.get_meta("room_square")[0]), int(c.get_meta("room_square")[1])]]
    var stage: Array = []
    for st in _catalog().rooms[_sid]["stations"]:
        if (st.get("use", []) as Array).has("fiddle"):
            stage = st["square"]
    for x in range(path[0][0] - 1, -1, -1):
        path.append([x, path[0][1]])
    for y in range(path[0][1] - 1, int(stage[1]) - 1, -1):
        path.append([0, y])
    c.set_meta("room_square", stage)
    c.set_meta("room_path", path)
    c.set_meta("room_walk", int(c.get_meta("room_walk", 0)) + 1)
    _panel.refresh()
    _check("walking from the seat to the stage", _panel.fiddler_on_the_way(), true)
    guest = _panel._holder("guest")
    for i in 200:
        if not guest.has_meta("walking"):
            break
        (guest.get_meta("walking") as Tween).custom_step(0.5)
    _check("at the stage", [_panel.fiddler_on_the_way(), guest.position.distance_to(guest.get_meta("home")) < 1.0], [false, true])
    _world.music_by = ""
    _world.music_at = ""
    _panel.close()
    _done()


## Somebody the engine has dancing on `square`, on the west or the east side.
func _dancer(id: String, square: Vector2i, chore: String) -> void:
    var c: Node2D = _world.placed_npcs[id]
    c.set_meta("room_square", [square.x, square.y])
    c.set_meta("room_chore", chore)


## LLM-1217, LLM-1355: a couple that the engine has dancing dances on any floor while
## the fiddle plays there, and stands at its place again when it stops.
func _test_tavern_dancing() -> void:
    _tavern_with_guest(0, true, _salem())
    _person("partner", _salem(), _sid)
    _dancer("guest", Vector2i(6, 7), "dance_west")
    _dancer("partner", Vector2i(9, 7), "dance_east")
    _world.music_at = _sid
    # Opened again: nobody walks in.
    _panel.close()
    _panel.open(_sid)
    _panel._dance()
    _check("nobody beside them yet: they stand and wait", _anim(_panel._holder("guest")), &"east_idle")
    _dancer("partner", Vector2i(7, 7), "dance_east")
    _panel.close()
    _panel.open(_sid)
    var guest: Node2D = _panel._holder("guest")
    var home: Vector2 = guest.position
    _world.music_at = ""
    _panel._dance()
    _check("silence: they stand", [_anim(guest), guest.position], [&"east_idle", home])
    _world.music_at = _sid
    _panel._dance()
    _check("the fiddle plays: they step", str(_anim(guest)).ends_with("_walk"), true)
    _check("the partner too", _panel._holder("partner").has_meta("dancing"), true)
    # A walk off the floor goes on from where they danced.
    var spr: AnimatedSprite2D = guest.get_child(0)
    var feet: float = guest.get_meta("dancing")
    guest.position = home + Vector2(3, 0)
    spr.position.y = feet - 2.0
    guest.set_meta("walking", create_tween())
    _panel._dance()
    _check("a walk off the floor: no hop, and no jump back", [spr.position.y, guest.position], [feet, home + Vector2(3, 0)])
    (guest.get_meta("walking") as Tween).kill()
    guest.remove_meta("walking")
    _panel._dance()
    _world.music_at = ""
    _panel._dance()
    _check("it stops: they stand at their place", [_anim(guest), guest.position], [&"east_idle", home])
    # On a dance place of the villagers and not dancing: they only stand there.
    _world.music_at = _sid
    _world.placed_npcs["guest"].remove_meta("room_chore")
    _world.placed_npcs["guest"].set_meta("room_square", [0, 6])
    _panel._signature = ""
    _panel.refresh()
    _panel._dance()
    _check("a dance place alone makes nobody dance", _panel._holder("guest").has_meta("dancing"), false)
    # A couple starts a step either side of their middle, and each turns to face
    # the other.
    var left: Dictionary = Dance.step(0.0, true)
    var right: Dictionary = Dance.step(0.0, false)
    _check("a couple, facing each other", [left["at"], left["facing"], right["at"], right["facing"]],
        [Vector2(-Dance.HALF, 0), "east", Vector2(Dance.HALF, 0), "west"])
    _panel.close()
    _done()


## LLM-1355: the player is asked once, when they stand where the engine said, and a
## newer tap, the end of the music and a closed window take the question back.
func _test_asked_to_dance() -> void:
    _tavern_with_guest(0, true, _salem())
    var pc: String = _panel.pc_actor_id
    var log := []
    var asked := func(): log.append("ask")
    var over := func(): log.append("over")
    _panel.dance_offered.connect(asked)
    _panel.dance_over.connect(over)
    _panel.pc_actor_id = "guest"
    _world.placed_npcs["guest"].set_meta("room_square", [6, 7])
    _world.music_at = _sid
    _panel._signature = ""
    _panel.refresh()
    _panel._dance()
    _panel._floor_asked = Vector2i(8, 7)
    _panel.ask_dance_at(Vector2i(8, 7))
    _panel._ask_to_dance(0.1)
    _check("not there yet: not asked", log, [])
    _panel._ask_to_dance(100.0)
    _check("the walk never came: given up", [log, _panel._dance_ask], [[], {}])
    _panel._floor_asked = Vector2i(6, 7)
    _panel.ask_dance_at(Vector2i(6, 7))
    _panel._ask_to_dance(0.1)
    _panel._ask_to_dance(0.1)
    _check("there: asked once", log, ["ask"])
    _panel.ask_dance_at(Vector2i(6, 7))
    _panel._tap(Vector2(-500, -500))
    _panel._ask_to_dance(0.1)
    _panel.ask_dance_at(Vector2i(6, 7))
    _panel._ask_to_dance(0.1)
    _check("a newer tap: not asked, nor by the late answer to the older walk", log, ["ask"])
    _panel._floor_asked = Vector2i(6, 7)
    _panel.ask_dance_at(Vector2i(6, 7))
    _world.music_at = ""
    _panel._ask_to_dance(0.1)
    _world.music_at = _sid
    _panel._ask_to_dance(0.1)
    _check("the music stopped on the way: not asked", log, ["ask"])
    _world.music_at = ""
    _panel._dance()
    _panel._dance()
    _check("the music stops: over, once", log, ["ask", "over"])
    _panel.close()
    _check("the window closes: over", log, ["ask", "over", "over"])
    _world.music_at = _sid
    _panel.open(_sid)
    _panel.ask_dance_at(Vector2i(6, 7))
    _check("opened again: the answer from before asks nothing", _panel._dance_ask, {})
    _panel._floor_asked = Vector2i(6, 7)
    _panel.dance_offered.disconnect(asked)
    _panel.dance_over.disconnect(over)
    _panel.pc_actor_id = pc
    # main.gd passes on what the engine answered to the walk, but not for a while
    # after a no.
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._on_walked_inside({"square": [6, 7], "path": []})
    _check("the engine does not say so: no question", _panel._dance_ask, {})
    main._dance_quiet_until = Time.get_ticks_msec() + 60000
    main._on_walked_inside({"square": [6, 7], "may_dance": true})
    _check("after a no: no question", _panel._dance_ask, {})
    main._dance_quiet_until = 0
    main._on_walked_inside({"square": [6, 7], "may_dance": true})
    _check("the engine says so", _panel._dance_ask.get("square"), Vector2i(6, 7))
    main._on_walked_inside(null)
    main.free()
    _panel._dance_ask = {}
    # A tap on floor that somebody stands on is for the nearest free floor.
    var room: Dictionary = _panel.room
    _check("open floor", InteriorRooms.square_at(room, Vector2(104, 122)), Vector2i(6, 7))
    var beside: Vector2i = InteriorRooms.square_at(room, Vector2(104, 122), {Vector2i(6, 7): true})
    _check("held: another square close by", [beside != Vector2i(6, 7), beside != Vector2i(-1, -1)], [true, true])
    _done()


## LLM-1067: a villager on our rig eats what they are served: with a spoon at a
## table, from the hand standing at the bar. A drink at a table they sit still
## over.
func _test_tavern_eating() -> void:
    for c in [[0, "stew", &"east_eat", &"east_seat"], [3, "bread", &"east_snack", &"east_idle"], [0, "milk", &"east_seat", &"east_seat"]]:
        _tavern_with_guest(c[0], true, _salem())
        _world.apply_npc_meal_started({"id": "guest", "item": c[1], "structure_id": _sid, "credits": 1})
        _panel._lay_running_meals()
        _panel._eat()
        _check("%s served at spot %d" % [c[1], c[0]], _anim(_panel._holder("guest")), c[2])
        _world.apply_npc_meal_ended({"id": "guest", "item": c[1], "structure_id": _sid})
        _panel._eat()
        _check("%s done" % c[1], _anim(_panel._holder("guest")), c[3])
        _panel.close()
    _done()


## LLM-1213: at the Tavern's long table, what is served to someone across the
## table lies behind whoever sits with their back to us, not over their head.
func _test_back_to_us_at_the_long_table() -> void:
    var ids: Array = _catalog().rooms[_sid]["stations"].map(func(st): return st["id"])
    _tavern_with_guest(ids.find("near_2"))
    _person("across", _farmer(), _sid)
    _seat("across", ids.find("far_2"))
    _world.meals = {"across": {"item": "ale", "structure_id": _sid, "left": 1}}
    _panel._signature = ""
    _panel.refresh()
    _finish_walk(_panel._people.get_node("guest"))
    _finish_walk(_panel._people.get_node("across"))
    _panel._lay_running_meals()
    _panel._eat()
    _check("served across the table", _panel._dishes().size(), 1)
    _check("whoever has their back to us is over the dish", _panel._holder("guest").z_index, 1)
    _check("the drinker is not", _panel._holder("across").z_index, 0)
    # The far benches: both pictures of each behind the table.
    var table := _piece_at(50, 74)
    var benches: Array = _panel._people.get_children().filter(func(n): return n.has_meta("seat") and absf(n.position.y - 78.0) <= 1.0)
    _check("the far benches are drawn", benches.size(), 4)
    _check("behind the table, front and all", benches.all(func(n): return n.z_index == table.z_index and n.position.y < table.position.y), true)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-1517: a hand who wipes the Tavern's long table stands on the floor past
## its end: over the table, which sorts behind them meanwhile, and behind the
## end chair and whoever sits there.
func _test_wiping_beside_the_table() -> void:
    _clear_people()
    _person("hand", _salem(), _sid)
    _world.placed_npcs["hand"].set_meta("room_square", [9, 5])
    _world.placed_npcs["hand"].set_meta("room_chore", "long_table")
    _panel.open(_sid)
    var hand: Node2D = _panel._holder("hand")
    var table := _piece_at(50, 74)
    var own: float = table.position.y
    _panel._eat()
    _panel._chores(0.1)
    _check("wipes toward the table", _panel._sprite_of(hand).animation, &"west_wipe")
    _check("over the table, on the people's own layer", [table.position.y < hand.position.y, hand.z_index, table.z_index], [true, 0, 0])
    _check("the table's picture has not moved", _piece_at(50, 74), table)
    var chair: Array = _panel._people.get_children().filter(func(n): return n.has_meta("seat") and n.position.x == 157.0)
    _check("the end chair is drawn", chair.size(), 2)
    _check("in front of the hand", chair.all(func(n): return n.z_index == 0 and n.position.y > hand.position.y), true)
    var far: Array = _panel._people.get_children().filter(func(n): return n.has_meta("seat") and absf(n.position.y - 78.0) <= 1.0)
    # As far up the table's end as a step goes, the far seats (feet at 82) are
    # still behind the table.
    hand.position.y -= _panel.CHORE_ROAM_SIDE
    _panel._chores(0.1)
    _check("the far side stays behind the table", [table.position.y > 82.0, far.all(func(n): return n.position.y < table.position.y)], [true, true])
    # A step along the work keeps the table where it is. Another walk, a meal
    # or the work done puts it back.
    hand.set_meta("walking", true)
    hand.set_meta("chore_step", true)
    _panel._chores(0.1)
    _check("a step along it changes nothing", table.position.y < hand.position.y, true)
    hand.remove_meta("chore_step")
    _panel._chores(0.1)
    _check("another walk puts it back", table.position.y, own)
    hand.remove_meta("walking")
    _panel._chores(0.1)
    _check("at it again", table.position.y < hand.position.y, true)
    hand.set_meta("eating", true)
    _panel._chores(0.1)
    _check("a meal puts it back", table.position.y, own)
    hand.remove_meta("eating")
    _panel._chores(0.1)
    _panel._spot_of["hand"].erase("do")
    _panel._chores(0.1)
    _check("the table back at its own line", [table.position.y, _piece_at(50, 74)], [own, table])
    _panel.close()
    _done()


## LLM-1517: nobody who wipes stands on what they wipe. Side on, the feet are
## at least 4 px (half a figure's boots) past the end of the piece's art, and
## the cloth reaches in past that end all through the stroke (across only: how
## high it lies is for the eye); facing us, they are behind the piece.
func _test_wiping_spots_off_the_tables() -> void:
    var seen := 0
    for id in _catalog().rooms:
        var art: Dictionary = InteriorRooms.ROOMS.get(id, {})
        for c in _catalog().rooms[id].get("chores", []):
            if str(c["do"]) != "wipe" or art.is_empty():
                continue
            var rects: Array = art.get("pieces", []).filter(func(p): return str(p.get("piece", "")) == str(c["piece"]))
            var square := Vector2i(int(c["square"][0]), int(c["square"][1]))
            var spot := InteriorRooms.chore_spot(InteriorRooms.with_layout(art, _catalog().rooms[id]), str(c["id"]), square)
            var feet := Vector2(int(spot["x"]), int(spot["y"]))
            _check("%s %s has art" % [id, c["id"]], rects.is_empty(), false)
            if str(c["facing"]) == "south":
                _check("%s %s: behind it" % [id, c["id"]], rects.any(func(p): return float(p["sort_y"]) > feet.y), true)
            else:
                _check("%s %s: off its end" % [id, c["id"]], rects.all(func(p): return feet.x <= p["x"] - 4 or feet.x >= p["x"] + p["w"] + 4), true)
                # The rig draws them facing east at 2 px to the room's 1; the cloth
                # starts 5.5 px short of the reaching hand (work.py rag).
                var gap: float = 2.0 * rects.map(func(p): return maxf(p["x"] - feet.x, feet.x - p["x"] - p["w"])).min()
                for figure in SalemRig.POINTS:
                    for f in SalemRig.POINTS[figure]["east_wipe"]:
                        var reach: float = f["hands"].map(func(h): return h[0]).max()
                        _check("%s %s %s: the cloth reaches past the end" % [id, c["id"], figure], reach - 5.5 >= gap, true)
            seen += 1
    _check("the Tavern's three, the Inn's two and the cider mill's one", seen, 6)
    _done()


## LLM-1356: someone on the Tavern's strip of floor below the long table stands
## above the near wall and is drawn in front of the near bench, not through it;
## whoever sits on that bench stays behind its front.
func _test_in_front_of_the_near_bench() -> void:
    var ids: Array = _catalog().rooms[_sid]["stations"].map(func(st): return st["id"])
    _tavern_with_guest(ids.find("near_2"))
    _person("passing", _farmer(), _sid)
    _world.placed_npcs["passing"].set_meta("room_square", [6, 7])
    _panel._signature = ""
    _panel.refresh()
    _finish_walk(_panel._people.get_node("guest"))
    _finish_walk(_panel._people.get_node("passing"))
    var passing: Node2D = _panel._holder("passing")
    _check("the strip's feet stand above the near wall", passing.position, Vector2(104, _panel.room["size"].y - 5))
    var whole_rows := {"door": {}, "keeper": {}, "size": Vector2i(128, 112)}
    _check("a last row drawn whole: feet where they always were", InteriorRooms.spot_at(whole_rows, Vector2i(2, 6))["y"], 110)
    _panel._eat()
    var front: Array = _panel._people.get_children().filter(func(n): return n.has_meta("seat") and n.z_index == 1)
    _check("the near benches' fronts are lifted", front.size() > 0, true)
    _check("in front of the bench: lifted beside its front, below it", [passing.z_index, front.all(func(n): return passing.position.y > n.position.y)], [1, true])
    _check("the sitter stays behind it", _panel._holder("guest").z_index, 0)
    _panel.close()
    _done()


## LLM-1067, LLM-1385: every seat station is drawn on the art of its piece —
## a chair named for it, standing where it puts the sitter and turned their
## way; the bench its piece is (one picture for its sitters); or a piece of
## the room's own (the Workshop's shaving horse, the Meeting House's benches),
## the sitter's feet on it below its sort line. Every piece and seat id the
## art names is the plan's.
func _test_seats_at_their_stations() -> void:
    var checked := 0
    for plan in _room_fixture()["plans"]:
        var art: Dictionary = InteriorRooms.ROOMS.get(str(plan.get("art", plan.get("structure_id", ""))), {})
        var label := str(art.get("sheet", ""))
        var room := InteriorRooms.with_layout(art, plan)
        var piece_of := {}
        var pieces := {}
        for p in plan.get("pieces", []):
            pieces[str(p["id"])] = true
            for sq in p["squares"]:
                piece_of[InteriorRooms.square_of(sq)] = str(p["id"])
        var stations := {}
        for st in plan.get("stations", []):
            stations[str(st["id"])] = st
        for p in art.get("pieces", []) + art.get("seats", []):
            if p.has("piece"):
                _check("%s: art piece %s is the plan's" % [label, p["piece"]], pieces.has(str(p["piece"])), true)
            if p.has("seat"):
                _check("%s: chair at %s is at a seat" % [label, p["seat"]], str(stations.get(str(p["seat"]), {}).get("kind", "")), "seat")
        for st in plan.get("stations", []):
            if str(st.get("kind", "")) != "seat":
                continue
            var id := str(st["id"])
            var piece := str(piece_of.get(InteriorRooms.square_of(st["square"]), ""))
            var feet := Vector2(st["at"][0], st["at"][1])
            var chairs: Array = room["seats"].filter(func(c): return str(c.get("seat", "")) == id)
            var benches: Array = room["seats"].filter(func(c): return str(c.get("piece", "")) == piece)
            var rects: Array = art.get("pieces", []).filter(func(r): return str(r.get("piece", "")) == piece)
            _check("%s: %s drawn on one picture" % [label, id], [chairs.size() + benches.size() + rects.size()], [1])
            if chairs.size() == 1:
                _check("%s: the chair at %s stands where it puts the sitter, turned their way" % [label, id],
                    [chairs[0]["x"], chairs[0]["y"], bool(chairs[0].get("west", false))], [int(feet.x), int(feet.y), str(st["facing"]) == "west"])
            elif benches.size() == 1:
                # One picture for its sitters, centred on its x: each sitter's
                # feet on its seat, within half its width and near its y.
                var half: float = InteriorRooms.SEATS["bench"]["rect"].size.x / InteriorRooms.SEATS_DENSITY / 2.0
                var b := Vector2(benches[0]["x"], benches[0]["y"])
                _check("%s: %s sits on the bench %s" % [label, id, piece], absf(feet.x - b.x) < half and absf(feet.y - b.y) < 8.0, true)
            elif rects.size() == 1:
                var r: Dictionary = rects[0]
                _check("%s: %s sits on a piece of the room" % [label, id],
                    Rect2(r["x"], r["y"], r["w"], r["h"]).has_point(feet) and int(r["sort_y"]) < int(feet.y), true)
            checked += 1
    _check("seats found", checked > 30, true)
    _done()


## LLM-1385: the keeper walks the room as the engine does — every way of the
## engine's KeeperPath in client/tests/fixtures/room_plans.json, square for
## square, among them the Tavern's from the door to the dance floor.
func _test_keeper_path_as_the_engine_walks() -> void:
    var fixture: Dictionary = _room_fixture()
    var plans := {}
    for plan in fixture["plans"]:
        plans[str(plan.get("art", "")) if str(plan.get("art", "")) != "" else str(plan["structure_id"])] = plan
    var differ: Array = []
    var tavern_dance := false
    for walk in fixture["paths"]:
        var key := str(walk["plan"])
        var room := InteriorRooms.with_layout(InteriorRooms.ROOMS[key], plans[key])
        var from := InteriorRooms.square_of(walk["from"])
        var to := InteriorRooms.square_of(walk["to"])
        var want: Array = (walk["path"] as Array).map(func(sq): return InteriorRooms.square_of(sq))
        if InteriorRooms.keeper_path(room, from, to) != want:
            differ.append("%s %s -> %s" % [key, from, to])
        tavern_dance = tavern_dance or (key == _sid and to == Vector2i(0, 6) and from == room["door"]["square"])
    _check("every way the engine walks", differ, [])
    _check("the ways are many", (fixture["paths"] as Array).size() > 150, true)
    _check("among them the Tavern's door to dance_1", tavern_dance, true)
    _done()


## LLM-1385: a room opened before its plan lands has its benches but no
## chairs (a chair stands at its seat station); when the plan lands, the
## furniture is drawn again with the chairs at their stations, once, and
## nothing else is drawn twice.
func _test_chairs_when_the_plan_lands_late() -> void:
    _clear_people()
    _panel.close()
    var without: Array = _plans_as_loaded.filter(func(p): return str(p.get("structure_id", "")) != _sid)
    _catalog().set_rooms(without.duplicate(true))
    _panel.open(_sid)
    var seats := func(): return _panel._people.get_children().filter(func(n): return n.has_meta("seat"))
    var others := func(): return _panel._people.get_children().filter(func(n): return n.has_meta("piece") and not n.has_meta("seat")).map(func(n): return n.get_instance_id())
    var at_west := func(): return seats.call().filter(func(n): return absf(n.position.x - 176.0) < 0.5 and absf(n.position.y - 98.0) < 1.5).size()
    _check("no plan: the four benches, no chair", [seats.call().size(), at_west.call()], [8, 0])
    var pieces_before: Array = others.call()
    var anims_before: Array = _panel._anims.get_children().map(func(n): return n.get_instance_id())
    _catalog().set_rooms(_plans_as_loaded.duplicate(true))
    _panel.occupants()
    _panel.occupants()
    _check("the plan lands: four chairs and four benches, once", [seats.call().size(), at_west.call()], [16, 2])
    _check("nothing else drawn again: the same pieces and anims", [others.call(), _panel._anims.get_children().map(func(n): return n.get_instance_id())], [pieces_before, anims_before])
    _panel.close()
    _done()


## LLM-781: a one-sheet pack sprite at the bar has no drinking pose: the ale
## stays on the bar in front of them and they stand still, as with stew.
func _test_tavern_pack_guest_drinks_from_the_bar() -> void:
    _clear_people()
    _panel.close()
    _world.meals = {}
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _person("guest", _pack(), _sid)
    _panel.open(_sid)
    _seat("guest", 2)
    _panel._signature = ""
    _panel.refresh()
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    var good: Node2D = _panel._handoff_now["good"]
    _finish_handoff()
    var guest: Node2D = _panel._holder("guest")
    var spr: AnimatedSprite2D = _panel._sprite_of(guest)
    var stood := spr.animation
    var still := _stays_still("guest")
    _check("no pose for a pack sprite", spr.animation, stood)
    _check("the ale stays on the bar, and they stand still", [good.visible, still], [true, true])
    _panel.close()
    _done()


## LLM-781 (code_review): reopening the window mid-drink leaves no hidden
## tankard and no one stuck drinking (an ale is a moment, not a meal); a stew
## still being eaten at the bar is laid again on the bar, marked as at the bar,
## and its eater stands still.
func _test_tavern_bar_reopen() -> void:
    _tavern_with_guest(3, true)
    _panel.on_pay_resolved(_sale("keeper", "guest", "ale", "accepted", 1, true))
    _finish_handoff()
    _panel._eat()
    _check("drinking before the reopen", _anim(_panel._holder("guest")), &"east_drink")
    _panel.close()
    _panel.open(_sid)
    _panel._eat()
    var hidden: Array = _panel._handoff.get_children().filter(func(n): return n.has_meta("buyer") and not n.visible)
    _check("reopened mid-drink: no hidden tankard, no one drinking", [hidden.size(), _anim(_panel._holder("guest"))], [0, &"east_idle"])

    _world.apply_npc_meal_started({"id": "guest", "item": "stew", "structure_id": _sid, "credits": 1})
    _panel.close()
    _panel.open(_sid)
    var spot: Dictionary = _panel._spot_of["guest"]
    var dishes: Array = _panel._dishes()
    _check("a running bar meal is laid again on the bar", dishes.size() == 1 and (dishes[0] as Node2D).position == _panel._cell_at(Vector2(spot["serve"]["x"], spot["serve"]["y"])), true)
    _check("marked as at the bar", dishes.size() == 1 and (dishes[0] as Node2D).has_meta("at_bar"), true)
    _check("eaten there, standing still", _stays_still("guest"), true)
    _world.meals = {}
    _panel.close()
    _done()


## LLM-782: each house type's room — its art found by the plan's `art`, titled
## with the home's name, the size of its plan, every bed with a cover, every
## piece inside the room. No structure, or a plan without art, has no room.
func _test_home_rooms() -> void:
    var homes := 0
    for key in InteriorRooms.ROOMS:
        if not str(key).begins_with("home_"):
            continue
        homes += 1
        var sid: String = HOME + str(key)
        var plan: Dictionary = _catalog().rooms.get(sid, {})
        _check("%s: the engine has its plan" % key, plan.is_empty(), false)
        var room := InteriorRooms.room_for(sid, plan)
        _check("%s: found by the plan's art" % key, [room.is_empty(), str(room.get("title", ""))], [false, "Test Home"])
        _check("%s: a room to open" % key, InteriorRooms.has_room(sid, plan), true)
        var size := Vector2i(str(plan["grid"][0]).length() * 16, (plan["grid"] as Array).size() * 16)
        _check("%s: drawn at the plan's size" % key, room["size"], size)
        for st in plan["stations"]:
            if str(st.get("pose", "")) == "sleep":
                _check("%s: bed %s has a cover" % [key, st["id"]], (room["covers"] as Dictionary).has(st["id"]), true)
        for p in room["pieces"]:
            var r := Rect2i(int(p["x"]), int(p["y"]), int(p["w"]), int(p["h"]))
            _check("%s: piece %s inside the room" % [key, r], Rect2i(Vector2i.ZERO, size).encloses(r), true)
    _check("five house types", homes, 5)
    # LLM-1301: the Ironmaster's Cottage is its footprint's 6 x 6 tiles, its
    # door on the bottom row a little west of the middle, under the painted
    # front door, where the near door is drawn; its fire at the east end,
    # under the cottage's outside chimney.
    var cottage: Dictionary = _catalog().rooms[HOME + "home_ironmaster"]
    _check("the cottage's door: bottom row, under the front door",
        [InteriorRooms.square_of(cottage["door"]["square"]), int(cottage["door"]["at"][0])], [Vector2i(2, 5), 40])
    _clear_people()
    _panel.close()
    _panel.open(HOME + "home_ironmaster")
    var near: Sprite2D = _panel._near_door
    _check("the cottage's near door in its gap", near.position if near != null else Vector2.ZERO, Vector2(40 - 16, 96 - 24))
    _check("the cottage's fire in the east half", int(_panel.room["anims"][0]["x"]) >= 48, true)
    _panel.close()
    var any_home: Dictionary = _catalog().rooms[HOME + "home_red_medium"]
    _check("no structure, no room", InteriorRooms.room_for("", any_home), {})
    _check("a plan with art that is not drawn", InteriorRooms.room_for("x", {"art": "nope"}), {})
    _check("the Tavern is still its own", str(InteriorRooms.room_for(_sid, any_home).get("sheet", "")), str(InteriorRooms.ROOMS[_sid]["sheet"]))
    _done()


## LLM-782: a sleeper in one of the room's beds is drawn there — a farmer-base
## sleeper dozing, a pack sprite as it stands — with the bed's cover drawn over
## them; a sleeper with no square (the loft) is neither drawn nor counted.
## Waking, they stand on the floor, uncovered. A cover waits for the pieces
## sheet.
func _test_home_sleepers_in_bed() -> void:
    _clear_people()
    _panel.close()
    var sid: String = HOME + "home_red_medium"
    var plan: Dictionary = _catalog().rooms[sid]
    var beds := {}
    for st in plan["stations"]:
        if str(st.get("pose", "")) == "sleep":
            beds[str(st["id"])] = st
    _person("lewis", _farmer(), sid)
    _check("awake, not dealt a bed", beds.values().any(func(st): return InteriorRooms.square_of(st["square"]) == InteriorRooms.square_of(_world.placed_npcs["lewis"].get_meta("room_square"))), false)
    var silence := _person("silence", _farmer(), sid, {"dormant": "sleeping"})
    silence.set_meta("room_square", beds["bed"]["square"])
    var anne := _person("anne", _pack(), sid, {"dormant": "sleeping"})
    anne.set_meta("room_square", beds["pallet"]["square"])
    _person("patience", _pack(), sid, {"dormant": "sleeping"})
    _panel.open(sid)
    _check("the window is the home's", _panel.room.get("title", ""), "Test Home")
    var cast: Dictionary = _panel.occupants()
    var ids: Array = []
    for e in cast["placed"]:
        ids.append(str(e["id"]))
    ids.sort()
    _check("drawn: the waker and the two in bed", ids, ["anne", "lewis", "silence"])
    _check("the one in the loft is not counted", cast["more"], 0)
    var held: Node2D = _panel._holder("silence")
    _check("in bed: at the bed's point", held.position, Vector2(int(beds["bed"]["at"][0]), int(beds["bed"]["at"][1])))
    _check("a sleeper dozes", _anim(held), &"south_doze")
    var standing: AnimatedSprite2D = _panel._sprite(_farmer())
    _check("lying on the pillow", _panel._sprite_of(held).position.y, standing.position.y + _panel.DOZE_DROP)
    standing.free()
    var cover: Sprite2D = held.get_node_or_null("Cover")
    var want: Dictionary = _panel.room["covers"]["bed"]
    # The region is in the sheet's pixels: the cover rect times the room's density.
    var d := int(_panel.room.get("density", 1))
    _check("the bed's cover over them", cover != null and cover.region_rect == Rect2(want["x"] * d, want["y"] * d, want["w"] * d, want["h"] * d), true)
    _check("the cover drawn at the cover rect's size", cover.region_rect.size * cover.scale if cover != null else Vector2.ZERO, Vector2(want["w"], want["h"]))
    _check("the cover in place", cover.position + held.position if cover != null else Vector2.ZERO, Vector2(want["x"], want["y"]))
    var pallet: Node2D = _panel._holder("anne")
    _check("a pack sleeper shows as they stand", _anim(pallet), &"south_idle")
    _check("the pallet's blanket over them", pallet.get_node_or_null("Cover") != null, true)

    # Waking: on the floor, no cover.
    silence.set_meta("dormant", "")
    silence.set_meta("room_square", [4, 3])
    _panel._signature = ""
    _panel.refresh()
    held = _panel._holder("silence")
    _check("awake: standing on the floor", [_anim(held), held.get_node_or_null("Cover") == null], [&"south_idle", true])

    # Drawn before the pieces sheet landed: covered once it does.
    var hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return null if path.ends_with("_pieces.png") else _blank(128, 112)
    _panel._signature = ""
    _panel.refresh()
    _check("no sheet yet: no cover", _panel._holder("anne").get_node_or_null("Cover") == null, true)
    _panel.texture_hook = hook
    _panel._draw_anims()
    _check("the sheet lands: covered", _panel._holder("anne").get_node_or_null("Cover") != null, true)
    _panel.close()
    _clear_people()
    _done()


## LLM-787: the player's own close — ×, Esc, a click on the dimmed village —
## says so (dismissed), and main.gd walks them out of a room to just outside
## its door (the loiter pin). A close because they walked away says nothing,
## and a stall's dismissal walks nowhere.
func _test_dismiss_walks_out_of_a_room() -> void:
    _clear_people()
    _panel.close()
    var log: Array = []
    var on_dismissed := func(sid: String, stall: bool): log.append([sid, stall])
    _panel.dismissed.connect(on_dismissed)
    _person("pc", _farmer(), _sid)
    # LLM-1226: a room has no ×, and Esc leaves it open — its doors are the
    # way out.
    _panel.open(_sid)
    _check("a room: no ×", _panel.close_button.visible, false)
    var esc := InputEventAction.new()
    esc.action = "ui_cancel"
    esc.pressed = true
    _panel._unhandled_input(esc)
    _check("a room: Esc leaves it open", [_panel.is_open(), log], [true, []])
    _panel.close()
    _check("walking away closes it without a dismissal", log, [])
    # LLM-1392: a tap on the dimmed village leaves, known on release. A drag
    # is no tap, even one that comes back; nor is a press on the top bar's
    # strip, or one that comes up on the window.
    var bar: float = _panel.top_bar_height()
    var press_at := func(at: Vector2, down: bool) -> void:
        var e := InputEventMouseButton.new()
        e.button_index = MOUSE_BUTTON_LEFT
        e.pressed = down
        e.position = at
        _panel._on_backdrop_input(e)
    var move_to := func(at: Vector2) -> void:
        var e := InputEventMouseMotion.new()
        e.position = at
        _panel._on_backdrop_input(e)
    _panel.open(_sid)
    # Outside the window, wherever its container has put it.
    var out := Vector2(1270, 700)
    var window: Rect2 = _panel.sheet.get_global_rect()
    _check("harness — the corner is outside the window", window.has_point(out), false)
    press_at.call(out, true)
    _check("a room: a press alone does not leave", [_panel.is_open(), log], [true, []])
    press_at.call(out - Vector2(_panel.DRAG_START * 2.0, 0), false)
    _check("a room: a drag does not leave", [_panel.is_open(), log], [true, []])
    press_at.call(out, true)
    move_to.call(out - Vector2(_panel.DRAG_START * 2.0, 0))
    move_to.call(out)
    press_at.call(out, false)
    _check("a room: a drag out and back does not leave", [_panel.is_open(), log], [true, []])
    # Just across the bar's edge, either way: a tap by its distance, outside
    # the window, so only the bar can stop it.
    var above := Vector2(out.x, bar - 1.0)
    var below := Vector2(out.x, bar + 1.0)
    _check("harness — across the bar's edge is no drag", ((below - above) * _panel._stretch).length() < _panel.DRAG_START, true)
    _check("harness — and off the window", [window.has_point(above), window.has_point(below)], [false, false])
    press_at.call(above, true)
    press_at.call(below, false)
    _check("a room: a press on the top bar does not leave", [_panel.is_open(), log], [true, []])
    press_at.call(below, true)
    press_at.call(above, false)
    _check("a room: a release on the top bar does not leave", [_panel.is_open(), log], [true, []])
    press_at.call(out, false)
    _check("a room: a release with no press does not leave", [_panel.is_open(), log], [true, []])
    var edge := Vector2(window.position.x - 1.0, window.get_center().y)
    var on_window := edge + Vector2(2, 0)
    _check("harness — pressed off the window, below the bar; released on it",
        [window.has_point(edge), edge.y >= bar, window.has_point(on_window)], [false, true, true])
    press_at.call(edge, true)
    press_at.call(on_window, false)
    _check("a room: a release on the window does not leave", [_panel.is_open(), log], [true, []])
    press_at.call(out, true)
    move_to.call(out - Vector2(1, 1))
    press_at.call(out - Vector2(1, 1), false)
    _check("a room: a tap outside leaves it, dismissed", [_panel.is_open(), log], [false, [[_sid, false]]])
    log.clear()
    var click := InputEventMouseButton.new()
    click.button_index = MOUSE_BUTTON_LEFT
    click.pressed = true
    var release := click.duplicate()
    release.pressed = false
    # A stall keeps them all.
    _place_stall()
    var wares_was: Callable = _panel.wares_hook
    _panel.wares_hook = func(_s: String) -> Array: return []
    _panel.open(STALL)
    _check("a stall: the ×", _panel.close_button.visible, true)
    _panel.close_button.pressed.emit()
    _check("×: closed and dismissed", [_panel.is_open(), log], [false, [[STALL, true]]])
    _panel.open(STALL)
    _panel._unhandled_input(esc)
    _check("Esc: dismissed", log.size(), 2)
    _panel.open(STALL)
    click.position = Vector2(1270, 700)
    release.position = click.position
    _panel._on_backdrop_input(click)
    _panel._on_backdrop_input(release)
    _check("backdrop: dismissed", log.size(), 3)
    _panel.dismissed.disconnect(on_dismissed)
    _panel.wares_hook = wares_was
    for id in _world.placed_objects.keys():
        _world.placed_objects[id].free()
    _world.placed_objects.clear()

    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    var house := Node2D.new()
    house.position = Vector2(20 * StallScenes.TILE, 20 * StallScenes.TILE)
    house.set_meta("effective_loiter_offset_x", 1)
    house.set_meta("effective_loiter_offset_y", 2)
    _world.placed_objects[_sid] = house
    var want: Vector2i = root.get_node("VillageApi").world_to_tile(Vector2(21.5, 22.5) * StallScenes.TILE)
    _check("a room: out to the loiter pin", main._walk_out_tile(_sid, false), want)
    _check("a stall: nowhere", main._walk_out_tile(_sid, true), main.NO_TILE)
    _check("a building not on the map: nowhere", main._walk_out_tile("gone", false), main.NO_TILE)

    # What becomes of the walk-out request (code_review): sent → the move in
    # flight, purpose "leave"; another move in flight → queued, room stays
    # shut; any other failure → the player is still inside, the room is back.
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    _panel.close()
    main._leave_sent(_sid, OK)
    _check("sent: the walk-out is the move in flight", [main._pc_move_purpose, main._leave_sid], ["leave", _sid])
    main._pc_move_purpose = ""
    main._leave_sent(_sid, ERR_BUSY)
    _check("busy: queued, the room stays shut", [main._queued_leave_sid, _panel.is_open()], [_sid, false])
    main._leave_sent(_sid, FAILED)
    _check("failed: still inside, so the room comes back", _panel.is_open(), true)
    _panel.close()
    # The queued walk-out goes when the move in flight answers. Off the tree its
    # request cannot be sent, so it ends like any failed send: room back.
    main._send_queued_leave()
    _check("the queue is drained", main._queued_leave_sid, "")
    _check("the queued walk-out was tried (here it fails: room back)", _panel.is_open(), true)
    _panel.close()
    _world.placed_objects.erase(_sid)
    house.free()
    main.free()
    _clear_people()
    _done()


## LLM-801: the Inn upstairs. The hall (head-on) and a guest room are rooms of
## the Inn with their own plans; the window shows the room the character is
## in and only the people in it; a tap on a door or the stairs asks to go
## through, a tap on the bed upstairs asks for bed; a vacant room's door
## stands open; a refused door's line shows where it was tapped.
func _test_upstairs() -> void:
    _clear_people()
    _panel.close()
    _check("the hall's plan is the Inn's, by room", _catalog().room_plan(INN, "hall").get("art", ""), "inn_hall")
    _check("a guest room's too", _catalog().room_plan(INN, "bedroom_3").get("art", ""), "inn_guest")
    _check("the common room is still the Inn's own plan", _catalog().room_plan(INN, "").get("name", ""), "Inn entry hall")
    _check("no plan for the keeper's quarters", _catalog().room_plan(INN, "keeper_quarters").is_empty(), true)

    # Who is drawn where: the character in the hall, a villager downstairs.
    var hall: Dictionary = _catalog().room_plan(INN, "hall")
    var pc := _person("pc", _farmer(), INN)
    pc.set_meta("room", "hall")
    pc.set_meta("room_square", hall["door"]["square"])
    _person("silas", _farmer(), INN)
    _panel.open(INN, "hall")
    _check("the window is the hall", [_panel.room_name, _panel.room.get("title", "")], ["hall", "Upstairs"])
    var ids: Array = []
    for e in _panel.occupants()["placed"]:
        ids.append(str(e["id"]))
    _check("upstairs: only who is upstairs", ids, ["pc"])
    _panel.open(INN)
    ids = []
    for e in _panel.occupants()["placed"]:
        ids.append(str(e["id"]))
    _check("downstairs: not who is upstairs", ids, ["silas"])

    # The stairs up from the entry hall, the doors and the stairs down.
    _check("the entry hall's stairs lead up", InteriorRooms.way_at(_panel.room, Vector2(20, 30)), "hall")
    _check("its floor leads nowhere", InteriorRooms.way_at(_panel.room, Vector2(90, 100)), "")
    _panel.open(INN, "hall")
    _check("a door leads to its room", InteriorRooms.way_at(_panel.room, Vector2(80, 30)), "bedroom_2")
    _check("the keeper's door to her quarters", InteriorRooms.way_at(_panel.room, Vector2(128, 30)), "keeper_quarters")
    _check("the stairwell leads down", InteriorRooms.way_at(_panel.room, Vector2(128, 110)), "common")
    _check("the wall between doors leads nowhere", InteriorRooms.way_at(_panel.room, Vector2(56, 10)), "")

    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var walked := []
    var on_floor := func(sq: Vector2i): walked.append(sq)
    _panel.floor_tapped.connect(on_floor)
    var beds := []
    var on_bed := func(): beds.append(true)
    _panel.bed_tapped.connect(on_bed)
    # LLM-1226: a door walks them to it first, and they go through on
    # arriving; the stairs they stand at take them at once; a newer tap drops
    # the one waiting.
    _tap_stage(Vector2(176, 30) * 4)
    _check("a door: walk to it first", [went, walked], [[], [Vector2i(11, 3)]])
    _tap_stage(Vector2(128, 110) * 4)
    _check("the stairs they stand at: down at once, the door forgotten", [went, _panel._after_walk], [["common"], {}])
    _tap_stage(Vector2(176, 30) * 4)
    _panel._walk_then(0.1)
    _check("on the way: not through yet", went, ["common"])
    _arrive_at(Vector2i(11, 3))
    _check("at the door: it opens first (LLM-1227)", went, ["common"])
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("at the door: through it", went, ["common", "bedroom_3"])
    _panel._holder("pc").position = Vector2(128, 78)
    _tap_stage(Vector2(176, 30) * 4)
    _panel.walk_refused()
    _check("a refused walk: they stay, and are told why", [went, _panel._after_walk, _panel.tag_name.text],
        [["common", "bedroom_3"], {}, _panel.WAY_BLOCKED])
    _panel.hide_tag()
    _tap_stage(Vector2(176, 30) * 4)
    _panel._walk_then(_panel.AFTER_WALK_SECONDS + 0.1)
    _check("a walk never seen: they stay, the wait dropped", [went.size(), _panel._after_walk], [2, {}])
    _panel._walk_there_then(Vector2i(-1, -1), "bedroom_3")
    _check("a way with no square to stand on: not gone through", [went.size(), _panel._after_walk], [2, {}])
    went.clear()
    walked.clear()
    _tap_stage(Vector2(176, 30) * 4)
    _tap_stage(Vector2(200, 70) * 4)
    _check("the walkway walks, the door forgotten", [walked, _panel._after_walk], [[Vector2i(11, 3), Vector2i(12, 4)], {}])
    _check("the tags say where a way goes", [_panel._way_tag(Vector2(176, 30) * 4).get("text", ""),
        _panel._way_tag(Vector2(128, 110) * 4).get("text", ""), _panel._way_tag(Vector2(128, 30) * 4).get("text", ""),
        _panel._way_tag(Vector2(200, 70) * 4).is_empty()], ["Room 3", "Downstairs", "The keeper's room", true])

    # A refused door says why, where it was tapped.
    _tap_stage(Vector2(32, 30) * 4)
    _panel.show_line("That room is not yours. Ask the keeper for a room.")
    _check("the line shows", [_panel.tag.visible, _panel.tag_name.text], [true, "That room is not yours. Ask the keeper for a room."])
    _check("at the door", _panel._tag_on.get("at", Vector2.ZERO), Vector2(32, 30))
    _panel.hide_tag()

    # Vacant rooms stand open (the door swung above shut first).
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + 0.1)
    _panel.set_vacant_rooms(["bedroom_4", "bedroom_2"])
    var open_at: Array = []
    for child in _panel._anims.get_children():
        if child is Sprite2D:
            open_at.append((child as Sprite2D).position)
    open_at.sort()
    _check("the vacant rooms' doors stand open", open_at, [Vector2(64, 16), Vector2(208, 16)])
    _panel.set_vacant_rooms([])
    _check("let again: shut", _panel._anims.get_child_count(), 0)

    # Their own room (LLM-847): a pointer on its door (LLM-855), and only there.
    _panel.set_my_room("bedroom_2")
    var tips: Array = []
    for child in _panel._anims.get_children():
        if child.get_script() == _panel.Pointer:
            tips.append(child.tip)
    # Door 2's tap rect is (62, 14, 36, 34): its middle is (80, 31).
    _check("a pointer on their own door, tip at its middle", tips, [Vector2(80, 31)])
    _panel.open(INN)
    var downstairs := 0
    for child in _panel._anims.get_children():
        if child.get_script() == _panel.Pointer:
            downstairs += 1
    _check("no pointer downstairs", downstairs, 0)
    _panel.open(INN, "hall")
    _panel.set_my_room("")
    _check("no room: no arrow", _panel._anims.get_child_count(), 0)

    # Their own room: the bed puts them to bed; the door back to the hall.
    var guest: Dictionary = _catalog().room_plan(INN, "bedroom_2")
    pc.set_meta("room", "bedroom_2")
    pc.set_meta("room_square", guest["door"]["square"])
    _panel.open(INN, "bedroom_2")
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _check("the window is their room", _panel.room.get("title", ""), "Your room")
    went.clear()
    walked.clear()
    _check_bed_and_door(beds, went, walked)

    # The world keeps who is in which room.
    _world.apply_npc_room_square_change({"id": "silas", "structure_id": INN, "room": "hall", "square": hall["door"]["square"]})
    _check("a frame names the room", _world.placed_npcs["silas"].get_meta("room", ""), "hall")
    _world.apply_npc_room_square_change({"id": "silas", "structure_id": INN, "square": [2, 4]})
    _check("no room on the frame: the common room", _world.placed_npcs["silas"].has_meta("room"), false)
    _world.apply_npc_room_square_change({"id": "silas", "structure_id": INN, "room": "hall"})
    _world.apply_npc_inside_change({"id": "silas", "inside": false})
    _check("leaving the building drops the room", _world.placed_npcs["silas"].has_meta("room"), false)

    _panel.room_tapped.disconnect(on_way)
    _panel.floor_tapped.disconnect(on_floor)
    _panel.bed_tapped.disconnect(on_bed)
    _panel.close()
    _clear_people()
    _done()


## LLM-807: the Tavern's upstairs, the Inn's plans in its own art — the stairs
## at the back left of the common room (the keeper's way in too), the hall with
## the stairs straight down from the gap, a shabbier guest room.
## LLM-1227: a hall door swings open for whoever comes out of the room behind
## it or goes in, creaks, and shuts HALL_DOOR_HOLD after; a window opening on
## someone at a door swings nothing; the player's own door opens before they
## step through, and the one they came out of swings behind them. The stairs
## never swing.
func _test_hall_doors_swing() -> void:
    _clear_people()
    _panel.close()
    var hall: Dictionary = _catalog().room_plan(INN, "hall")
    var pc := _person("pc", _farmer(), INN)
    pc.set_meta("room", "hall")
    pc.set_meta("room_square", hall["door"]["square"])
    var silas := _person("silas", _farmer(), INN)
    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [5, 3])
    _panel.open(INN, "hall")
    _panel.refresh()
    _check("opened on someone at a door: it stays shut", _open_hall_doors(), [])
    silas.set_meta("room", "bedroom_2")
    _panel.refresh()
    _check("gone in by it: the door swings", _open_hall_doors(), ["bedroom_2"])
    _panel._shut_doors(_panel.HALL_DOOR_HOLD / 2.0)
    _check("still open in its hold", _open_hall_doors(), ["bedroom_2"])
    _panel._shut_doors(_panel.HALL_DOOR_HOLD)
    _check("and shut after", _open_hall_doors(), [])
    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [5, 3])
    _panel.refresh()
    _check("come out of a room: its door swings", _open_hall_doors(), ["bedroom_2"])
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + 0.1)
    silas.set_meta("room_square", [12, 4])
    _panel.refresh()
    _check("walking off a door: no swing", _open_hall_doors(), [])
    silas.set_meta("room_square", [11, 3])
    _panel.refresh()
    silas.remove_meta("room_square")
    _panel.refresh()
    silas.set_meta("room_square", [11, 3])
    _panel.refresh()
    _check("a square lost and found on a door, still in the hall: no swing", _open_hall_doors(), [])
    silas.set_meta("room", "bedroom_4")
    silas.set_meta("room_square", [2, 4])
    _panel.refresh()
    _check("gone to a room by another way than the door he stood at: no swing", _open_hall_doors(), [])
    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [11, 3])
    _panel.refresh()
    # He comes out by the door of the room he was in (LLM-1534), not that one's.
    _check("back from a room at another room's door: his own swings", _open_hall_doors(), ["bedroom_4"])
    _finish_walk(_panel._holder("silas"))
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + 0.1)
    _check("the stairs never swing", _panel._swings("common"), false)

    # The player goes in by their own door: it opens, then they step through.
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var spot := InteriorRooms.spot_at(_panel.room, Vector2i(2, 3))
    _panel._holder("pc").position = Vector2(int(spot["x"]), int(spot["y"]))
    _panel._walk_there_then(Vector2i(2, 3), "bedroom_1")
    _check("at their door: it opens, not through yet", [_open_hall_doors(), went], [["bedroom_1"], []])
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("then through", went, ["bedroom_1"])
    # Moved off the door while it opened: they stay.
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + 0.1)
    _panel._walk_there_then(Vector2i(2, 3), "bedroom_1")
    _panel._holder("pc").position = Vector2(200, 70)
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("off the door when it has opened: not through", [went, _panel._after_walk], [["bedroom_1"], {}])
    _panel.room_tapped.disconnect(on_way)

    # Back out of their room into the hall: its door swings behind them.
    pc.set_meta("room", "bedroom_1")
    _panel.open(INN, "bedroom_1")
    pc.set_meta("room", "hall")
    pc.set_meta("room_square", [2, 3])
    _panel.open(INN, "hall")
    _check("out of their room: its door swings behind them", _open_hall_doors(), ["bedroom_1"])
    _panel.close()
    _clear_people()
    _done()


## LLM-1534: someone goes into a guest room, and comes out of it, by its own door,
## not by the stairs: into the doorway, and the door shuts over them; the door opens
## on them, and they walk out of it. Solid all the while.
func _test_through_the_hall_doors() -> void:
    _clear_people()
    _panel.close()
    var silas := _person("silas", _farmer(), INN)
    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [5, 3])
    _panel.open(INN, "hall")
    _panel._shut_doors(5.0)
    var at: Vector2 = _panel._holder("silas").position
    silas.set_meta("room", "bedroom_2")
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("silas")
    var behind: Vector2 = _panel._past_door("bedroom_2")
    _check("in by the door they stand at", ghost.get_meta("route_left"), [at, behind])
    _check("it is their door: over its sill", absf(behind.x - at.x) < 8.0 and behind.y < at.y, true)
    var seen := _walk_with_flap(ghost)
    _check("solid", seen.all(func(s): return s[2] == 1.0), true)
    _panel._shut_doors(0.01)
    _check("in the doorway, the door open", [ghost.is_queued_for_deletion(), _open_hall_doors()], [false, ["bedroom_2"]])
    _check("only what the doorway shows", ghost.get_node(_panel.DOOR_CUT).size.x <= _panel.HALL_DOORWAY.size.x, true)
    _panel._shut_doors(_panel.DOORWAY_HOLD + 0.01)
    _panel._shut_doors(0.01)
    _check("the door shuts over them", [ghost.is_queued_for_deletion(), _open_hall_doors()], [true, []])
    ghost.free()

    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [12, 4])
    _panel.refresh()
    var holder: Node2D = _panel._holder("silas")
    _check("out of the doorway, the door open", [holder.position, holder.get_meta("route_left")[0], _open_hall_doors()], [behind, at, ["bedroom_2"]])
    _panel._shut_doors(5.0)
    _check("a long frame does not shut it on them", _open_hall_doors(), ["bedroom_2"])
    (holder.get_meta("walking") as Tween).custom_step(0.05)
    var part := holder.position
    _person("late", _farmer(), INN).set_meta("room", "hall")
    _panel.refresh()
    holder = _panel._holder("silas")
    _check("redrawn in the doorway: on from there", [holder.position, holder.get_meta("route_left")[0]], [part, at])
    seen = _walk_with_flap(holder)
    _check("solid, then whole where they were going", [seen.all(func(s): return s[2] == 1.0), holder.position == holder.get_meta("home"),
        holder.has_node(_panel.DOOR_CUT), holder.has_meta(_panel.THROUGH)], [true, true, false, false])

    # One stopped in the doorway on the way in to the room, another coming out of it:
    # however they are ordered, a long frame does not shut the door on the second.
    _all_through()
    silas.set_meta("room", "hall")
    silas.set_meta("room_square", [5, 3])
    var other := _person("other", _farmer(), INN)
    other.set_meta("room", "bedroom_2")
    _panel.refresh()
    _all_through()
    for first in [true, false]:
        silas.set_meta("room", "bedroom_2")
        other.set_meta("room", "hall")
        other.set_meta("room_square", [8, 4])
        _panel.refresh()
        ghost = _panel._leaving("silas")
        _finish_walk(ghost)
        _panel._people.move_child(ghost, 0 if first else -1)
        _panel._shut_doors(5.0)
        _check("two in the doorway, the leaver %s: open for the other" % ("first" if first else "last"),
            [_panel._holder("other").position, _open_hall_doors()], [behind, ["bedroom_2"]])
        _all_through()
        _panel._stop_leaving("silas")
        _panel._shut_doors(5.0)
        silas.set_meta("room", "hall")
        other.set_meta("room", "bedroom_2")
        _panel.refresh()
        _all_through()
        _panel._stop_leaving("other")
        _panel._shut_doors(5.0)

    # A vacant room's door stands open: in, and aside behind the wall; and back.
    _panel._shut_doors(5.0)
    _panel.set_vacant_rooms(["bedroom_2"])
    silas.set_meta("room", "bedroom_2")
    _panel.refresh()
    ghost = _panel._leaving("silas")
    _walk_with_flap(ghost)
    _panel._shut_doors(0.01)
    _panel._shut_doors(5.0)
    _panel._shut_doors(0.01)
    _check("vacant: not gone in plain sight", [ghost.is_queued_for_deletion(), ghost.has_meta("walking")], [false, true])
    (ghost.get_meta("walking") as Tween).custom_step(0.7)
    _panel._shut_doors(0.01)
    var some: float = ghost.get_node(_panel.DOOR_CUT).size.x
    (ghost.get_meta("walking") as Tween).custom_step(600.0)
    _panel._shut_doors(0.01)
    var none: float = ghost.get_node(_panel.DOOR_CUT).size.x + ghost.get_node(_panel.DOOR_CUT).position.x
    _check("gone behind the wall", [ghost.is_queued_for_deletion(), ghost.position, some > 0.0, none <= -_panel.DOORWAY_ASIDE], [true, _panel._aside("bedroom_2"), true, true])
    ghost.free()
    silas.set_meta("room", "hall")
    _panel.refresh()
    holder = _panel._holder("silas")
    _check("out from behind the wall", [holder.position, holder.get_meta("route_left").slice(0, 2)], [_panel._aside("bedroom_2"), [behind, at]])
    _finish_walk(holder)
    _panel.set_vacant_rooms([])

    # Down the stairs, which have no door: fading there.
    silas.remove_meta("room")
    _panel.refresh()
    ghost = _panel._leaving("silas")
    _check("down by the stairs", ghost.get_meta("route_left").back(), _panel._way_point("common"))
    _check("they fade there", ghost.has_meta(_panel.THROUGH), false)
    _panel.close()
    _clear_people()
    _done()


## LLM-1534: a guest goes up from the common room by the stairs, and comes down
## them, not by the front door, which stays shut; a guest room's one door is the way
## to anywhere in the building.
func _test_by_the_stairs() -> void:
    _clear_people()
    _panel.close()
    var guest := _person("guest", _farmer(), INN)
    _panel.open(INN)
    _panel._shut_doors(5.0)
    _panel._shut_doors(5.0)
    var stairs := Vector2(_panel.room["keeper_door"]["x"], _panel.room["keeper_door"]["y"])
    for to in ["hall", "bedroom_1"]:
        guest.set_meta("room", to)
        _panel.refresh()
        _check("up to %s by the stairs" % to, _panel._leaving("guest").get_meta("route_left").back(), stairs)
        guest.remove_meta("room")
        _panel.refresh()
        _check("down from %s by the stairs" % to, _panel._holder("guest").position, stairs)
        _finish_walk(_panel._holder("guest"))
    _check("the front door stays shut", _panel._near_hold, 0.0)

    guest.set_meta("room", "bedroom_1")
    _panel.open(INN, "bedroom_1")
    guest.set_meta("room", "hall")
    _panel.refresh()
    _check("out of a guest room by its door, solid", str(_panel._leaving("guest").get_meta(_panel.THROUGH)), "hall")
    _panel.close()
    _clear_people()
    _done()


## Walk `holder` on in small steps to the end of their walk, the doors, the flap,
## their fade and the front door's timer all on the same clock: every place their
## feet were, with the flap's frame (0 in a room with none), how solid they were and how far open the
## front door was there.
func _walk_with_flap(holder: Node2D) -> Array:
    var seen: Array = []
    for i in 1000:
        if not is_instance_valid(holder) or holder.is_queued_for_deletion() or not holder.has_meta("walking"):
            break
        _panel._shut_doors(0.05)
        seen.append([holder.position, _panel._flap.frame if is_instance_valid(_panel._flap) else 0, holder.modulate.a, _panel._near_swing])
        for clock in ["fade", "door_swing"]:
            if holder.has_meta(clock) and (holder.get_meta(clock) as Tween).is_valid():
                (holder.get_meta(clock) as Tween).custom_step(0.05)
        (holder.get_meta("walking") as Tween).custom_step(0.05)
    return seen


## What is wrong with a walk past the bar (_walk_with_flap's places): feet in the
## painted counter, or in the way through with the flap not up; "" for nothing.
func _through_the_bar(seen: Array) -> String:
    for s in seen:
        var at: Vector2 = s[0]
        if at.x > 242.0 and at.x < 268.0 and at.y > 60.0 and at.y < 107.0:
            return "in the counter at %s" % at
        if at.x >= 268.0 and at.y > 82.0 and at.y < 107.0 and s[1] != 2:
            return "in the flap at %s, frame %d" % [at, s[1]]
    return ""


## How often the flap came up on a walk.
func _lifts(seen: Array) -> int:
    var n := 0
    for i in range(1, seen.size()):
        if seen[i][1] > 0 and seen[i - 1][1] == 0:
            n += 1
    return n + (1 if not seen.is_empty() and seen[0][1] > 0 else 0)


## LLM-1480: the bar's flap, the keeper's only way in and out. Drawn shut in the gap
## the bar leaves; the keeper stands while it lifts, goes through and it drops
## behind them; at work along the bar it stays down.
func _test_bar_flap() -> void:
    _clear_people()
    _panel.close()
    _way_out(_sid, true)
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    var flap: Sprite2D = _panel._flap
    _check("the flap is drawn", flap != null, true)
    if flap == null:
        _done()
        return
    _check("at the wall end of the bar's front, shut, with its depth",
        [flap.position, flap.offset / 2.0, flap.hframes, flap.scale, flap.frame],
        [Vector2(268, 99), Vector2(0, -35), 3, Vector2.ONE / 2.0, 0])
    var k: Node2D = _panel._people.get_node("keeper")
    var home := k.position
    _check("the keeper behind it", k.position.y < flap.position.y, true)
    _panel._shut_doors(1.0)
    _check("shut while they stand there", flap.frame, 0)

    var out := [[17, 5], [17, 6], [17, 7], [16, 7], [15, 7], [14, 7], [14, 6], [14, 5], [14, 4], [13, 4]]
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": [13, 4], "path": out})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    (k.get_meta("walking") as Tween).custom_step(_panel.FLAP_SWING - 0.05)
    _panel._shut_doors(_panel.FLAP_SWING / 2.0)
    _check("they stand while it lifts, facing it", [k.position, _panel._facing_of(k), flap.frame], [home, "south", 1])
    var seen := _walk_with_flap(k)
    _check("out through the lifted flap", _through_the_bar(seen), "")
    _check("shut behind them", [_panel._flap_swing, flap.frame], [0.0, 0])

    var back := out.duplicate()
    back.reverse()
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": [17, 5], "path": back})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    seen = _walk_with_flap(k)
    _check("back in the same way, the flap up once", [_through_the_bar(seen), _lifts(seen), k.position], ["", 1, home])
    _panel._shut_doors(1.0)
    _check("and shut again", flap.frame, 0)

    # A redraw on the way through: they go on, the flap still up.
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": _sid, "square": [13, 4], "path": out})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    for i in 18:
        _panel._shut_doors(0.05)
        (k.get_meta("walking") as Tween).custom_step(0.05)
    _check("on the way through", k.position.y > 88.0 and k.position.y < 104.0, true)
    var at := k.position
    _person("newcomer", _farmer(), _sid)
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    _check("redrawn there", k.position, at)
    seen = _walk_with_flap(k)
    _check("and on, the flap up all the while", [_through_the_bar(seen), _lifts(seen)], ["", 1])

    # A step along the bar at the wiping is no way out.
    _panel._shut_doors(1.0)
    k.position = Vector2(270, 90)
    k.set_meta("chore_step", true)
    k.set_meta("via", [])
    _panel._walk(k, Vector2(276, 92), _panel.WALK_SPEED, "south")
    _panel._shut_doors(0.2)
    _check("at work along the bar it stays down", _panel._flap_swing, 0.0)
    _panel.close()
    _way_out(_sid, false)
    _done()


## LLM-1480: in from the village and out to it, and down the stairs and up them,
## the keeper goes by the flap too, never straight through the bar.
func _test_keeper_comes_and_goes_by_the_flap() -> void:
    _clear_people()
    _panel.close()
    _way_out(_sid, true)
    _panel.open(_sid)
    var kc := _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    for way in ["the front door", "the stairs"]:
        _panel.refresh()
        var k: Node2D = _panel._people.get_node_or_null("keeper")
        _check("in by %s" % way, k != null and k.has_meta("entering"), true)
        if k == null:
            break
        var seen := _walk_with_flap(k)
        _check("%s: in by the flap" % way, [_through_the_bar(seen), _lifts(seen)], ["", 1])
        _check("%s: at their place" % way, [k.position, k.has_meta("entering")], [k.get_meta("home"), false])
        _check("%s: faded in" % way, k.modulate.a, 1.0)
        _panel._shut_doors(1.0)
        if way == "the front door":
            kc.set_meta("inside", false)
            kc.set_meta("inside_structure_id", "")
        else:
            kc.set_meta("room", "hall")
        _panel.refresh()
        var ghost: Node2D = _panel._leaving("keeper")
        _check("%s: they leave" % way, ghost != null, true)
        if ghost == null:
            break
        seen = _walk_with_flap(ghost)
        _check("%s: out by the flap" % way, [_through_the_bar(seen), _lifts(seen)], ["", 1])
        # By the door solid all the way; up the stairs solid until the last
        # FADE_SECONDS, then fading to nothing.
        var fading: Array = seen.filter(func(s): return s[2] < 1.0)
        if way == "the front door":
            _check("the front door: never fading", fading, [])
            _check("open while they are in it", seen.filter(func(s): return _panel._in_doorway(InteriorRooms.OUTSIDE, s[0])).all(func(s): return s[3] == 1.0), true)
        else:
            _check("the stairs: solid at the flap", seen.filter(func(s): return s[1] == 2).all(func(s): return s[2] == 1.0), true)
            _check("the stairs: fading only over the last of the way", [absf(fading.size() * 0.05 - _panel.FADE_SECONDS) <= 0.06,
                seen.back()[2] < 0.2, seen.slice(-fading.size()) == fading], [true, true, true])
        # Back down from the hall, for the second round.
        kc.set_meta("inside", true)
        kc.set_meta("inside_structure_id", _sid)
        if way == "the front door":
            kc.set_meta("room", "hall")
            _panel._signature = ""
            _panel.refresh()
            kc.remove_meta("room")
    _panel.close()
    _way_out(_sid, false)
    _clear_people()
    _done()


## LLM-1534: redrawn while they come in through the Tavern's front door, the keeper
## goes on from there: out of the doorway, then by the bar's flap to their place.
func _test_keeper_redrawn_in_the_front_doorway() -> void:
    _clear_people()
    _panel.close()
    _way_out(_sid, true)
    _panel.open(_sid)
    _person("keeper", _farmer(), _sid, {"work_structure_id": _sid})
    _panel.refresh()
    var k: Node2D = _panel._people.get_node("keeper")
    var door: Vector2 = _panel._way_point(InteriorRooms.OUTSIDE)
    _check("from below the front door", k.position, _panel._past_door(InteriorRooms.OUTSIDE))
    (k.get_meta("walking") as Tween).custom_step(0.8)
    var part := k.position
    _check("part way through it", part.y > door.y and part.y < _panel._past_door(InteriorRooms.OUTSIDE).y, true)
    _person("late", _farmer(), _sid)
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    _check("redrawn there, cut off at the edge", [k.position, k.has_node(_panel.DOOR_CUT), k.modulate.a], [part, true, 1.0])
    var left: Array = k.get_meta("route_left")
    _check("out of the doorway first, then by the flap", [left[0], left.has(_panel._flap_point()), left.back()], [door, true, k.get_meta("home")])
    var seen := _walk_with_flap(k)
    var sideways := seen.filter(func(s): return s[0].y > door.y + 0.5 and absf(s[0].x - door.x) > 0.5)
    _check("never sideways in the doorway", sideways, [])
    _check("in by the flap", [_through_the_bar(seen), _lifts(seen)], ["", 1])
    _check("at their place, whole", [k.position, k.has_node(_panel.DOOR_CUT), k.has_meta("entering")], [k.get_meta("home"), false, false])
    _panel.close()
    _way_out(_sid, false)
    _clear_people()
    _done()


## The first of `seen` (_walk_with_flap) with the feet inside the Inn's desk, as
## text; "" for none. Its top is drawn from y 58 and its front ends at y 90: on
## the floor it stands from y 76, from x 20 to 68.
func _in_the_desk(seen: Array) -> String:
    for s in seen:
        if s[0].x > 20.0 and s[0].x < 68.0 and s[0].y > 76.0 and s[0].y < 90.0:
            return str(s[0])
    return ""


## LLM-1482: the Inn's keeper goes round the right end of the desk, in by the front
## door and out by it, and to a guest in front of it; between the stairs and their
## place, straight along behind it.
func _test_inn_keeper_goes_round_the_desk() -> void:
    _clear_people()
    _panel.close()
    _way_out(INN, true)
    _panel.open(INN)
    var kc := _person("keeper", _farmer(), INN, {"work_structure_id": INN})
    _panel.refresh()
    var k: Node2D = _panel._people.get_node("keeper")
    var seen := _walk_with_flap(k)
    _check("in by the front door, round the desk", [_in_the_desk(seen), seen.any(func(s): return s[0].x > 68.0)], ["", true])
    var home: Vector2 = k.get_meta("home")
    _check("at their place", k.position, home)

    # To the front of the desk and back.
    var out: Array = InteriorRooms.keeper_path(_panel.room, Vector2i(2, 4), Vector2i(3, 6)).map(func(sq): return [sq.x, sq.y])
    _check("past the desk's end first", out.slice(0, 3), [[2, 4], [3, 4], [4, 4]])
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": INN, "square": [3, 6], "path": out})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    seen = _walk_with_flap(k)
    _check("to the front of the desk, round it", [_in_the_desk(seen), k.position.y > 90.0], ["", true])
    out.reverse()
    _world.apply_npc_room_square_change({"id": "keeper", "structure_id": INN, "square": [2, 4], "path": out})
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    seen = _walk_with_flap(k)
    _check("and back round it", [_in_the_desk(seen), k.position], ["", home])

    # Up the stairs and down: along behind the desk, never out to the front.
    kc.set_meta("room", "hall")
    _panel.refresh()
    seen = _walk_with_flap(_panel._leaving("keeper"))
    _check("up the stairs, behind the desk", seen.all(func(s): return s[0].x <= home.x and s[0].y <= home.y), true)
    kc.remove_meta("room")
    _panel.refresh()
    k = _panel._people.get_node("keeper")
    var stairs: Vector2 = _panel._spot_point(_panel.room["keeper_door"])
    _check("down from the stairs", [k.position, k.has_meta("entering")], [stairs, true])
    for i in 8:
        (k.get_meta("walking") as Tween).custom_step(0.05)
    var at := k.position
    _check("on the way behind the desk", at.x > stairs.x and at.x < home.x, true)

    # Off to the village from there: on along the desk, then round its end.
    kc.set_meta("inside", false)
    kc.set_meta("inside_structure_id", "")
    _panel.refresh()
    seen = _walk_with_flap(_panel._leaving("keeper"))
    _check("caught on the way and out, round the desk", [seen[0][0], _in_the_desk(seen), seen.any(func(s): return s[0].x > 68.0)],
        [at, "", true])
    _panel.close()
    _way_out(INN, false)
    _clear_people()
    _done()


## LLM-1482: a keeper caught on the way in or out by the front door or the stairs,
## or to any square they walk to (nine points along each leg), has a way over the
## plan on to their place, the front door and the stairs, and it crosses no
## counter. Every stretch of it is checked whole, not by the frame. The counters are what stands on the floor, two
## pixels in from their ends: feet may brush a corner they are caught close to.
func _test_keeper_leaves_mid_walk_round_the_counter() -> void:
    for room_and_counter in [[INN, Rect2(22, 78, 44, 10)], [_sid, Rect2(244, 78, 22, 27)]]:
        var sid: String = room_and_counter[0]
        var counter: Rect2 = room_and_counter[1]
        _clear_people()
        _panel.close()
        _way_out(sid, true)
        _panel.open(sid)
        var room: Dictionary = _panel.room
        var home: Vector2 = _panel._spot_point(room["keeper"])
        var goals: Array = [home, _panel._spot_point(room["door"]), _panel._spot_point(room["keeper_door"])]
        var walks: Array = []
        for goal in goals.slice(1):
            walks.append([goal] + _way_on(goal, home))
            walks.append([home] + _way_on(home, goal))
        for y in room["grid"].size():
            for x in str(room["grid"][y]).length():
                var path := InteriorRooms.keeper_path(room, room["keeper"]["square"], Vector2i(x, y))
                # (No walk ends on a square of the way out itself.)
                if path.size() > 1 and str(room["grid"][y])[x] != "k":
                    walks.append([home] + path.slice(1).map(func(sq): return InteriorRooms.middle(room, sq)))
        var caught := {}
        for walk in walks:
            for i in range(1, walk.size()):
                for step in 9:
                    caught[(walk[i - 1] as Vector2).lerp(walk[i], step / 8.0)] = true
        var wrong: Array = []
        var no_way: Array = []
        for at in caught:
            # Between the Inn's stairs and her place she goes on to it first.
            var start := InteriorRooms.square_under(at)
            if sid == INN and not InteriorRooms.keeper_walkable(room, start):
                start = room["keeper"]["square"]
            for square in [room["keeper"]["square"], room["door"]["square"], room["keeper_door"]["square"] + Vector2i.DOWN]:
                if InteriorRooms.keeper_path(room, start, square).is_empty():
                    no_way.append("%s to %s" % [at, square])
            for goal in goals:
                var from: Vector2 = at
                for point in _way_on(at, goal):
                    if _crosses(from, point, counter):
                        wrong.append("%s to %s" % [at, goal])
                        break
                    from = point
        _check("%s: always a way" % room["title"], no_way.slice(0, 5), [])
        _check("%s: round the counter" % room["title"], wrong.slice(0, 5), [])
        _check("%s: from many places" % room["title"], caught.size() > 100, true)
        if sid == INN:
            _check("at the desk's end, called upstairs: back along behind the desk",
                _way_on(Vector2(70, 76), goals[2]).has(home), true)
        _panel.close()
        _way_out(sid, false)
    _done()


## The points a keeper drawn at `from` walks through on the way in or out to `to`.
func _way_on(from: Vector2, to: Vector2) -> Array:
    var holder := Node2D.new()
    holder.position = from
    _panel._by_the_way_out(holder, to)
    var way: Array = (holder.get_meta("via", []) as Array) + [to]
    holder.free()
    return way


## Whether the stretch from `a` to `b` has a point in `area`.
func _crosses(a: Vector2, b: Vector2, area: Rect2) -> bool:
    var steps := maxi(1, ceili(a.distance_to(b) * 4.0))
    for i in steps + 1:
        if area.has_point(a.lerp(b, float(i) / steps)):
            return true
    return false


## LLM-1233: a room with a door in its near wall draws it in the gap its
## sheet cuts in the wall's beam — the door and its floor shadow, three frames,
## centred on the plan's door at the room's bottom edge — and swings it shut
## to open to shut as someone comes in from the village or goes out; the
## player's own way out opens it before they step through, and coming in it
## swings behind them. A room with no near door (the hall) draws none.
func _test_near_door() -> void:
    _clear_people()
    _panel.close()
    var plan: Dictionary = _catalog().room_plan(_sid, "")
    var door_square: Vector2i = InteriorRooms.square_of(plan["door"]["square"])
    var pc := _person("pc", _farmer(), _sid)
    pc.set_meta("room_square", [door_square.x, door_square.y])
    _panel.open(_sid)
    var door: Sprite2D = _panel._near_door
    _check("the near door is drawn", door != null and _panel._near_shade != null, true)
    var size: Vector2i = _panel.room["size"]
    _check("in the gap at the bottom, three frames at the room's density",
        [door.position, door.hframes, door.scale],
        [Vector2(int(_panel.room["door"]["x"]) - 16, size.y - 24), 3, Vector2.ONE / 2.0])
    _check("in from the village: it swings behind them", _panel._near_hold > 0.0, true)
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)
    _check("and shuts", [door.frame, _panel._near_swing], [0, 0.0])

    # Someone in from the village onto the door square: it swings open
    # through its frames, holds, and shuts.
    var silas := _person("silas", _farmer(), "")
    _panel.refresh()
    silas.set_meta("inside", true)
    silas.set_meta("inside_structure_id", _sid)
    silas.set_meta("room_square", [door_square.x, door_square.y])
    pc.set_meta("room_square", [door_square.x - 1, door_square.y])
    _panel.refresh()
    _check("someone in by it: it opens", _panel._near_hold > 0.0, true)
    _panel._shut_doors(_panel.HALL_DOOR_SWING / 2.0)
    _check("half open on the way", door.frame, 1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING / 2.0 + 0.01)
    _check("open", door.frame, 2)
    _panel._shut_doors(_panel.HALL_DOOR_HOLD * 2.0)
    _check("open still, with them in it", door.frame, 2)
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.01)
    _check("shut again after its hold", door.frame, 0)
    # Out again by it.
    silas.set_meta("inside", false)
    silas.remove_meta("room_square")
    _panel.refresh()
    _check("someone out by it: it opens", _panel._near_hold > 0.0, true)
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)

    # The player's own way out: it opens, then they go.
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var spot := InteriorRooms.spot_at(_panel.room, door_square)
    _panel._holder("pc").position = Vector2(int(spot["x"]), int(spot["y"]))
    _panel._walk_there_then(door_square, InteriorRooms.OUTSIDE)
    _check("at the front door: it opens, not out yet", [_panel._near_hold > 0.0, went], [true, []])
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("then out", went, [InteriorRooms.OUTSIDE])
    # Stepped off the door while it opened: they stay (code_review).
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._walk_there_then(door_square, InteriorRooms.OUTSIDE)
    _check("it began to open", bool(_panel._after_walk.get("opening", false)), true)
    _panel._holder("pc").position += Vector2(-16, 0)
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("off the front door when it has opened: not out", [went, _panel._after_walk], [[InteriorRooms.OUTSIDE], {}])
    _panel.room_tapped.disconnect(on_way)
    # A square lost and found on the door, still inside: no swing.
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    silas.set_meta("inside", true)
    silas.set_meta("inside_structure_id", _sid)
    silas.set_meta("room_square", [door_square.x, door_square.y - 1])
    _panel.refresh()
    _finish_walk(_panel._holder("silas"))
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    silas.set_meta("room_square", [door_square.x, door_square.y])
    _panel.refresh()
    silas.remove_meta("room_square")
    _panel.refresh()
    silas.set_meta("room_square", [door_square.x, door_square.y])
    _panel.refresh()
    _check("a square lost and found on the door, still inside: no swing", _panel._near_hold, 0.0)

    # The hall has no near door.
    pc.set_meta("room", "hall")
    _panel.open(_sid, "hall")
    _check("no near door in the hall", _panel._near_door == null, true)
    # The window opening on the common room while the player is in another
    # room on the same square swings nothing (code_review).
    _panel.close()
    pc.set_meta("room_square", [door_square.x, door_square.y])
    _panel.open(_sid)
    _check("the player upstairs on the same square: no swing", _panel._near_hold, 0.0)
    _panel.close()
    _clear_people()
    _done()


## LLM-1293: the Workshop's barn doors stand open while Lewis, its keeper, is
## in (building_doors.gd keeper_holds), and its room's near door with them: the
## player coming in finds it open, and no one going through it makes it creak.
## Once he is out it swings shut, and it creaks again for whoever goes through.
func _test_near_door_kept_open_by_keeper() -> void:
    const WORKSHOP_ID := "019e0e3c-56fb-71a2-96b3-0f0740b6077b"
    const WORKSHOP_ART := "6d5f8a2a-e5e8-4bb8-a867-40d96b2435ca"
    _clear_people()
    _panel.close()
    var sound: Node = root.get_node_or_null("Sound")
    _check("the Sound autoload", sound != null, true)
    if sound == null:
        _done()
        return
    var plays := func(before: int) -> int: return posmod(int(sound._next_voice) - before, sound.VOICES)
    var shop := Node2D.new()
    shop.set_meta("object_id", WORKSHOP_ID)
    shop.set_meta("asset_id", WORKSHOP_ART)
    _world.building_doors.placed(shop)
    var plan: Dictionary = _catalog().room_plan(WORKSHOP_ID, "")
    var door_square: Vector2i = InteriorRooms.square_of(plan["door"]["square"])
    var lewis := _person("lewis", _salem(), WORKSHOP_ID, {"work_structure_id": WORKSHOP_ID})
    _person("pc", _farmer(), WORKSHOP_ID)
    _panel.open(WORKSHOP_ID)
    var door: Sprite2D = _panel._near_door
    _check("Lewis in, the player in from the village: the door open already", door.frame, 2)

    # Someone in by it and out again while Lewis is in: no creak, it stays open.
    var silas := _person("silas", _farmer(), "")
    _panel.refresh()
    var before: int = sound._next_voice
    silas.set_meta("inside", true)
    silas.set_meta("inside_structure_id", WORKSHOP_ID)
    silas.set_meta("room_square", [door_square.x, door_square.y])
    _world.placed_npcs["pc"].set_meta("room_square", [door_square.x - 1, door_square.y])
    _panel.refresh()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    silas.set_meta("inside", false)
    silas.remove_meta("room_square")
    _panel.refresh()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _check("someone in and out by it while Lewis is in: no creak, still open", [plays.call(before), door.frame], [0, 2])
    # The player's own way out while Lewis is in: no creak.
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var spot := InteriorRooms.spot_at(_panel.room, door_square)
    _panel._holder("pc").position = Vector2(int(spot["x"]), int(spot["y"]))
    before = sound._next_voice
    _panel._walk_there_then(door_square, InteriorRooms.OUTSIDE)
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("the player out by it while Lewis is in: no creak", [went, plays.call(before)], [[InteriorRooms.OUTSIDE], 0])
    _panel.room_tapped.disconnect(on_way)

    # Lewis out: it swings shut, and someone coming in by it creaks it open.
    lewis.set_meta("inside", false)
    lewis.remove_meta("room_square")
    _panel.refresh()
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)
    _check("Lewis out: it swings shut", door.frame, 0)
    # Lewis back in by it, the door shut: no creak here (the barn doors outside
    # make theirs), and it stays open past a crossing's hold (code_review).
    before = sound._next_voice
    lewis.set_meta("inside", true)
    lewis.set_meta("room_square", [door_square.x, door_square.y])
    _panel.refresh()
    _check("Lewis in by the shut door: no creak", plays.call(before), 0)
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)
    _check("Lewis in: it stays open past the hold", door.frame, 2)
    lewis.set_meta("inside", false)
    lewis.remove_meta("room_square")
    _panel.refresh()
    _all_through()
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + _panel.HALL_DOOR_SWING + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)
    before = sound._next_voice
    silas.set_meta("inside", true)
    silas.set_meta("room_square", [door_square.x, door_square.y])
    _panel.refresh()
    _check("Lewis out, someone in by it: it creaks", plays.call(before), 1)
    _panel.close()
    _clear_people()
    _world.building_doors._buildings.erase(WORKSHOP_ID)
    shop.free()
    _done()


## The hall doors drawn swung open now (LLM-1227), not the vacant ones'.
func _open_hall_doors() -> Array:
    var out: Array = []
    for child in _panel._anims.get_children():
        if child.has_meta("hall_door") and not _panel.vacant_rooms.has(str(child.get_meta("hall_door"))):
            out.append(str(child.get_meta("hall_door")))
    out.sort()
    return out


func _test_tavern_upstairs() -> void:
    _clear_people()
    _panel.close()
    _check("the Tavern's hall plan, by room", _catalog().room_plan(_sid, "hall").get("art", ""), "tavern_hall")
    _check("its guest rooms' plan", _catalog().room_plan(_sid, "bedroom_4").get("art", ""), "tavern_guest")
    _check("no plan for the keeper's quarters", _catalog().room_plan(_sid, "keeper_quarters").is_empty(), true)

    _panel.open(_sid)
    _check("the stairs at the back left lead up", InteriorRooms.way_at(_panel.room, Vector2(174, 30)), "hall")
    _check("the hearth beside them leads nowhere", InteriorRooms.way_at(_panel.room, Vector2(210, 40)), "")
    # LLM-1226: with no × on the window, the front door is the way out.
    _check("the front door leads out", InteriorRooms.way_at(_panel.room, Vector2(224, 104)), InteriorRooms.OUTSIDE)
    _check("tagged so", _panel.way_label(InteriorRooms.OUTSIDE, ""), "Outside")
    _check("the stairs are tagged up", _panel.way_label("hall", ""), "Upstairs")
    _check("the keeper comes and goes by the stairs", _panel.room.has("keeper_door"), true)

    var hall: Dictionary = _catalog().room_plan(_sid, "hall")
    var pc := _person("pc", _farmer(), _sid)
    pc.set_meta("room", "hall")
    pc.set_meta("room_square", hall["door"]["square"])
    _panel.open(_sid, "hall")
    _check("the window is the Tavern's hall", [_panel.room.get("title", ""), _panel.room.get("sheet", "")],
        ["Upstairs", "res://assets/interiors/tavern_hall_common.png"])
    _check("a door leads to its room", InteriorRooms.way_at(_panel.room, Vector2(80, 30)), "bedroom_2")
    _check("the stairs lead down", InteriorRooms.way_at(_panel.room, Vector2(128, 90)), "common")
    _check("down where they spread", InteriorRooms.way_at(_panel.room, Vector2(102, 124)), "common")
    _panel.set_vacant_rooms(["bedroom_1"])
    var open_at: Array = []
    for child in _panel._anims.get_children():
        if child is Sprite2D:
            open_at.append((child as Sprite2D).position)
    _check("a vacant room's door stands open", open_at, [Vector2(16, 16)])
    _panel.set_vacant_rooms([])

    var guest: Dictionary = _catalog().room_plan(_sid, "bedroom_1")
    pc.set_meta("room", "bedroom_1")
    pc.set_meta("room_square", guest["door"]["square"])
    _panel.open(_sid, "bedroom_1")
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _check("the window is their room", [_panel.room.get("title", ""), _panel.room.get("sheet", "")],
        ["Your room", "res://assets/interiors/tavern_guest_common.png"])
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var beds := []
    var on_bed := func(): beds.append(true)
    _panel.bed_tapped.connect(on_bed)
    var walked := []
    var on_floor := func(sq: Vector2i): walked.append(sq)
    _panel.floor_tapped.connect(on_floor)
    _check_bed_and_door(beds, went, walked)
    _panel.room_tapped.disconnect(on_way)
    _panel.bed_tapped.disconnect(on_bed)
    _panel.floor_tapped.disconnect(on_floor)
    _panel.close()
    _clear_people()
    _done()


## LLM-1481: whoever comes down the stairs or out of a door looks into the room;
## whoever walked up to it looks at it. Here through world.gd's frame handler, as
## the engine sends it.
func _test_ways_face_into_the_room() -> void:
    _clear_people()
    _panel.close()
    var foot := InteriorRooms.square_of(_station(_sid, "", "stair_foot")["square"])
    var at := [foot.x, foot.y]
    var pc := _person("pc", _farmer(), _sid)
    pc.set_meta("room", "hall")
    _panel.open(_sid)
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "room": "", "square": at})
    _panel.refresh()
    _check("down the Tavern's stairs: into the room", _way_faced("pc"), "south")
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "room": "", "square": at,
        "path": [[foot.x, foot.y + 2], [foot.x, foot.y + 1], at]})
    _panel.refresh()
    _check("walked up to them: at the stairs", _way_faced("pc"), "north")
    var off := [foot.x, foot.y + 1]
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "room": "", "square": off, "path": [at, off]})
    _panel.refresh()
    _check("walked off to plain floor: as the floor has it", _way_faced("pc"), "south")
    for sid in [_sid, INN]:
        pc.set_meta("inside_structure_id", sid)
        _panel.open(sid, "hall")
        for id in ["bedroom_1", "bedroom_2", "bedroom_3", "bedroom_4", "keeper_quarters"]:
            var door: Array = _station(sid, "hall", id)["square"]
            _world.apply_npc_room_square_change({"id": "pc", "structure_id": sid, "room": "hall", "square": door})
            _panel.refresh()
            _check("out of %s: into the hall" % id, _way_faced("pc"), "south")
        # Up to a door, through it and back out: how they came to it is forgotten.
        var door: Array = _station(sid, "hall", "bedroom_1")["square"]
        _world.apply_npc_room_square_change({"id": "pc", "structure_id": sid, "room": "hall", "square": door,
            "path": [[door[0], door[1] + 1], door]})
        _panel.refresh()
        _check("walked up to a door: at the door", _way_faced("pc"), "north")
        _world.apply_npc_room_square_change({"id": "pc", "structure_id": sid, "room": "bedroom_1",
            "square": _catalog().room_plan(sid, "bedroom_1")["door"]["square"]})
        _panel.refresh()
        _world.apply_npc_room_square_change({"id": "pc", "structure_id": sid, "room": "hall", "square": door})
        _panel.refresh()
        _check("and back out of it: into the hall", _way_faced("pc"), "south")
        var stairhead: Array = _catalog().room_plan(sid, "hall")["door"]["square"]
        _world.apply_npc_room_square_change({"id": "pc", "structure_id": sid, "room": "hall", "square": stairhead})
        _panel.refresh()
        _check("up the stairs: into the hall", _way_faced("pc"), "north")
    _panel.close()
    _clear_people()
    _done()


func _station(sid: String, in_room: String, id: String) -> Dictionary:
    for st in _catalog().room_plan(sid, in_room)["stations"]:
        if str(st.get("id", "")) == id:
            return st
    return {}


func _way_faced(id: String) -> String:
    for entry in _panel.occupants()["placed"]:
        if entry["id"] == id:
            return str(entry["spot"]["facing"])
    return ""


## LLM-1395 (Jeff on his phone, 2026-12-18): the phone reloaded the village
## while he slept in his room at the Tavern, so his character came back marked
## sleeping — a mark the engine never clears for a player. He tapped the door:
## he woke out of bed and the engine walked him to it, but the window left him
## out ("asleep, not in a bed: not in this room"), the walk was never seen to
## end, and after AFTER_WALK_SECONDS it was dropped without a word. He stays
## drawn now, walks to the door and goes through; a walk not seen to end goes
## through when the engine has him there, else says so.
func _test_wake_walk_after_a_reload() -> void:
    _clear_people()
    _panel.close()
    var guest: Dictionary = _catalog().room_plan(_sid, "bedroom_1")
    var door_square := InteriorRooms.square_of(guest["door"]["square"])
    var bed_square := Vector2i(1, 4)
    var bedside := Vector2i(3, 5)
    var pc := _person("pc", _farmer(), _sid, {"actor_kind": "pc", "dormant": "sleeping", "room": "bedroom_1"})
    pc.set_meta("room_square", [bed_square.x, bed_square.y])
    _panel.open(_sid, "bedroom_1")
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _panel.asleep = true
    _check("asleep: in bed", [_panel._holder("pc") != null, _panel._holder("pc").has_meta("bed")], [true, true])
    var went := []
    var on_way := func(to: String): went.append(to)
    _panel.room_tapped.connect(on_way)
    var walked := []
    var on_floor := func(sq: Vector2i): walked.append(sq)
    _panel.floor_tapped.connect(on_floor)

    _tap_stage(Vector2(82, 126) * 4)
    _check("asleep, the door: walk to it (the engine wakes them)", [walked, _panel._after_walk.get("to", "")], [[door_square], "hall"])
    # The engine's wake (TouchPCInput): out of bed to the bedside, then the
    # sleep ends, then the walk to the door. The sleeping mark stays.
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "room": "bedroom_1", "square": [bedside.x, bedside.y]})
    _panel.refresh()
    _check("out of bed: still drawn, beside it", [_panel._holder("pc") != null, _panel._leaving("pc") == null], [true, true])
    _panel.asleep = false
    _world.apply_npc_room_square_change({"id": "pc", "structure_id": _sid, "room": "bedroom_1",
        "square": [door_square.x, door_square.y], "path": [[3, 5], [3, 6], [4, 6], [4, 7]]})
    _panel.refresh()
    var me: Node2D = _panel._holder("pc")
    _check("the walk to the door is drawn", me != null and me.has_meta("walking"), true)
    if me != null and me.has_meta("walking"):
        _finish_walk(me)
    _panel._walk_then(0.016)
    _check("at the door: it opens first", went, [])
    _panel._walk_then(_panel.HALL_DOOR_SWING + 0.01)
    _check("then through to the hall", went, ["hall"])

    # Not seen to get there, but the engine has them on the door: through all
    # the same, with no door swung for a figure not drawn there.
    went.clear()
    _panel._holder("pc").position = Vector2(56, 94)
    _panel._walk_there_then(door_square, "hall")
    _panel._walk_then(_panel.AFTER_WALK_SECONDS + 0.1)
    _check("not seen there, the engine has them there: through", [went, _panel._after_walk], [["hall"], {}])
    # The same room and square in another building is not there (code_review).
    pc.set_meta("inside_structure_id", INN)
    _panel._walk_there_then(door_square, "hall")
    _panel._walk_then(_panel.AFTER_WALK_SECONDS + 0.1)
    _check("the same square in another building: not through, told", [went, _panel._after_walk, _panel.tag_name.text],
        [["hall"], {}, _panel.WALK_NOT_SEEN])
    _panel.hide_tag()
    pc.set_meta("inside_structure_id", _sid)
    # Not seen there and not there: they stay, and a line says so.
    pc.set_meta("room_square", [bedside.x, bedside.y])
    _panel.refresh()
    _tap_stage(Vector2(82, 126) * 4)
    _panel._walk_then(_panel.AFTER_WALK_SECONDS + 0.1)
    _check("not seen there, not there: they stay, and are told", [went, _panel._after_walk, _panel.tag.visible, _panel.tag_name.text],
        [["hall"], {}, true, _panel.WALK_NOT_SEEN])
    _panel.hide_tag()

    _panel.room_tapped.disconnect(on_way)
    _panel.floor_tapped.disconnect(on_floor)
    _panel.close()
    _clear_people()
    _done()


## LLM-798 (the live miss, 2026-10-16): in the player's own tent a tap on the
## bedroll puts them to bed; in a tent that is not their home it does not. The
## engine's own tent plan, served as a test home.
func _test_tent_bedroll_tap() -> void:
    _clear_people()
    _panel.close()
    var tent := HOME + "tent"
    var pc := _person("pc", _farmer(), tent)
    pc.set_meta("home_structure_id", tent)
    _panel.open(tent)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    var beds := []
    var on_bed := func(): beds.append(true)
    _panel.bed_tapped.connect(on_bed)
    _tap_stage(Vector2(28, 80) * 4)
    _check("own tent: the bedroll walks them beside it first", [beds, _panel._after_walk.get("to", "?")], [[], ""])
    _arrive_at(_panel._after_walk["square"])
    _check("own tent: the bedroll is bed", beds, [true])
    beds.clear()
    pc.set_meta("home_structure_id", "someone-elses-tent")
    _tap_stage(Vector2(28, 80) * 4)
    _check("not their tent: no bed", beds, [])
    _panel.bed_tapped.disconnect(on_bed)
    _panel.close()
    _clear_people()
    _done()


## LLM-890 (Jeff asleep in his tent, 2026-10-30): the world went to the sleep
## twilight, the tent's window stayed bright over it. Through main.gd's own
## sleep handlers: the window fades with the world over its sheet, brightens
## on wake, and one opened while asleep comes up dark at once. Another
## character's sleep leaves it alone.
func _test_sleep_tint() -> void:
    _clear_people()
    _panel.close()
    var fade := load("res://scripts/sleep_fade.gd")
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    main._pc_actor_id = "pc"
    var tent := HOME + "tent"
    _person("pc", _farmer(), tent)
    var tint: ColorRect = _panel._sleep_tint
    _panel.open(tent)
    _check("awake: no tint", tint.modulate.a, 0.0)
    _check("the world's twilight", tint.color, fade.FADE_COLOR)
    _check("clicks pass through", tint.mouse_filter, Control.MOUSE_FILTER_IGNORE)
    _check("over the room", tint.get_index(), _panel.root.get_child_count() - 1)
    _panel.sheet.global_position = Vector2(30, 40)
    _check("the sheet has a size", _panel.sheet.size.x > 0.0 and _panel.sheet.size.y > 0.0, true)
    _check("over the sheet only", tint.get_global_rect(), _panel.sheet.get_global_rect())

    main._on_pc_sleep_started("someone-else", "")
    _check("another's sleep: no tint", _panel._sleep_tween == null and tint.modulate.a == 0.0, true)

    main._on_pc_sleep_started("pc", "")
    _check("sleep: fading in, not a cut", tint.modulate.a, 0.0)
    _panel._sleep_tween.custom_step(fade.FADE_IN_DURATION / 2.0)
    _check("sleep: halfway dark halfway in", tint.modulate.a > 0.2 and tint.modulate.a < 0.8, true)
    _panel._sleep_tween.custom_step(fade.FADE_IN_DURATION)
    _check("sleep: dark as the world", is_equal_approx(tint.modulate.a, 1.0), true)

    main._on_pc_sleep_ended("pc", "manual")
    _panel._sleep_tween.custom_step(fade.FADE_OUT_DURATION / 2.0)
    _check("wake: brightening", tint.modulate.a > 0.2 and tint.modulate.a < 0.8, true)
    _panel._sleep_tween.custom_step(fade.FADE_OUT_DURATION)
    _check("wake: bright", is_equal_approx(tint.modulate.a, 0.0), true)

    _panel.close()
    main._on_pc_sleep_started("pc", "")
    _panel.open(tent)
    _check("opened while asleep: dark at once", tint.modulate.a, 1.0)
    _panel.close()
    main._on_pc_sleep_ended("pc", "input")
    _check("woken with the window closed: bright at once", tint.modulate.a, 0.0)

    main.free()
    _clear_people()
    _done()


## LLM-969: room art packed into the client. A res:// sheet under
## res://assets/ loads at once and is never fetched; any other res:// path (a
## script, one climbing out of assets/, a missing PNG) is refused, cached as
## null so it is not tried again, and never fetched either. A /tilesets/ path
## is still fetched.
func _test_packed_room_art() -> void:
    var t_hook: Callable = _panel.texture_hook
    var asked := []
    _panel.texture_hook = Callable()
    _panel.fetch_hook = func(path: String) -> void:
        asked.append(path)
    var packed := "res://assets/structures/outhouse.png"
    var tex: Texture2D = _panel._texture(packed)
    _check("a packed sheet loads at once", tex != null and tex.get_width() > 0, true)
    _check("and is cached", _panel._textures.get(packed) == tex, true)
    for bad in ["res://scripts/catalog.gd", "res://assets/../scripts/x.png", "res://assets/trees/no-such-sheet.png"]:
        _check("refused: " + bad, [_panel._texture(bad), _panel._textures.has(bad)], [null, true])
    _check("nothing packed or refused was fetched", asked, [])
    _panel._texture("/tilesets/interiors/elsewhere.png")
    _check("a /tilesets/ sheet is still fetched", asked, ["/tilesets/interiors/elsewhere.png"])
    for p in [packed, "res://scripts/catalog.gd", "res://assets/../scripts/x.png", "res://assets/trees/no-such-sheet.png"]:
        _panel._textures.erase(p)
    _panel._fetching.clear()
    _panel.fetch_hook = Callable()
    _panel.texture_hook = t_hook
    _done()


## LLM-969: a painted room is drawn at its `density` (2: its sheets have twice
## the room's pixels). The room, its people and its floor plan stay in room
## pixels; every sprite cut from the room's sheets — the background, each
## piece, a sleeper's cover, an anim — is drawn at half scale, its region and
## its offset in the sheet's pixels. A pack room (density 1) is unchanged.
func _test_painted_room_density() -> void:
    _clear_people()
    _panel.close()
    var sid: String = HOME + "home_red_tiny"
    var art: Dictionary = InteriorRooms.ROOMS["home_red_tiny"]
    _check("the red tiny home is painted at density 2", int(art.get("density", 1)), 2)
    var t_hook: Callable = _panel.texture_hook
    _panel.texture_hook = func(path: String) -> Texture2D:
        return _blank(HearthFire.LAYERS * 32, 32) if path.ends_with("home_fire.png") else _blank(224, 288)
    var plan: Dictionary = _catalog().rooms[sid]
    var bed := {}
    for st in plan["stations"]:
        if str(st.get("id", "")) == "bed_north":
            bed = st
    var sleeper := _person("ruth", _farmer(), sid, {"dormant": "sleeping"})
    sleeper.set_meta("room_square", bed["square"])
    _panel.open(sid)
    _check("the background at half scale", _panel._background.scale, Vector2(0.5, 0.5))
    var p: Dictionary = art["pieces"][0]
    var piece: Sprite2D = null
    for child in _panel._people.get_children():
        if child.has_meta("piece") and child is Sprite2D and (child as Sprite2D).region_enabled \
                and (child as Sprite2D).position == Vector2(int(p["x"]), int(p["sort_y"])):
            piece = child
    _check("a piece is drawn", piece != null, true)
    if piece != null:
        _check("at its room spot, half scale, its region and offset in sheet pixels",
            [piece.position, piece.scale, piece.region_rect, piece.offset],
            [Vector2(int(p["x"]), int(p["sort_y"])), Vector2(0.5, 0.5),
             Rect2(int(p["x"]) * 2, int(p["y"]) * 2, int(p["w"]) * 2, int(p["h"]) * 2),
             Vector2(0, (int(p["y"]) - int(p["sort_y"])) * 2)])
    var held: Node2D = _panel._holder("ruth")
    var cover: Sprite2D = held.get_node_or_null("Cover") if held != null else null
    var c: Dictionary = art["covers"]["bed_north"]
    _check("the sleeper's cover is cut at density 2 and drawn at half scale",
        [cover != null, cover.region_rect if cover else Rect2(), cover.scale if cover else Vector2.ZERO,
         cover.position if cover else Vector2.ZERO],
        [true, Rect2(int(c["x"]) * 2, int(c["y"]) * 2, int(c["w"]) * 2, int(c["h"]) * 2), Vector2(0.5, 0.5),
         Vector2(int(c["x"]), int(c["y"])) - (held.get_meta("home") as Vector2) if held else Vector2.ZERO])
    var hearths: Array = _panel._hearths()
    var fire: Sprite2D = hearths[0].get_node("Flames") if hearths.size() == 1 else null
    _check("the hearth fire at half scale, at its room spot",
        [fire != null, fire.scale if fire else Vector2.ZERO, hearths[0].position if fire else Vector2.ZERO],
        [true, Vector2(0.5, 0.5), Vector2(80, 36)])
    # Taps work in room pixels whatever the density: a tap on the bare table
    # finds nobody; a tap on someone seated on a chair, at a point that is
    # also on the chair's piece, finds them, not the furniture.
    _panel.close()
    var abel := _person("abel", _farmer(), sid)
    var seat := {}
    for st in plan["stations"]:
        if str(st.get("id", "")) == "chair_west":
            seat = st
    abel.set_meta("room_square", seat["square"])
    _panel.open(sid)
    _panel.k = 4
    _panel._stretch = Vector2.ONE
    _panel._scene.position = Vector2.ZERO
    _check("a tap on the bare table finds nothing", _panel.thing_at(_at_art(Vector2(66, 74))), {})
    var sat: Node2D = _panel._holder("abel")
    var tap := (sat.position + Vector2(0, -8)) if sat else Vector2.ZERO
    var ladder: Dictionary = InteriorRooms.SEATS["ladder"]
    var on_chair := sat != null and Rect2(sat.position + ladder["offset"] / 2, ladder["rect"].size / 2).has_point(tap)
    _check("seated on the west chair, the tap point is on the chair too",
        [sat != null and sat.position == Vector2(int(seat["at"][0]), int(seat["at"][1])), on_chair], [true, true])
    _check("a tap on someone seated over the furniture finds them", str(_panel.thing_at(_at_art(tap)).get("id", "")), "abel")
    _panel.close()
    _clear_people()
    # A room with no density (a pack room) is drawn one to one. Every room in
    # InteriorRooms may be painted by now, so the room is made up here.
    _panel.room = {"sheet": "/tilesets/interiors/a_pack_room.png", "size": Vector2i(128, 112)}
    _panel._apply_textures()
    _check("a room with no density: the background one to one", _panel._background.scale, Vector2.ONE)
    _panel.room = {}
    _panel.close()
    _panel.texture_hook = t_hook
    _done()


## LLM-969: every room sheet packed into the client is there, and is the
## room's size at its density; every packed anim strip is whole frames.
func _test_packed_room_sheets() -> void:
    var packed := 0
    for key in InteriorRooms.ROOMS:
        var room: Dictionary = InteriorRooms.ROOMS[key]
        var d := int(room.get("density", 1))
        var size: Vector2i = room["size"]
        for field in ["sheet", "pieces_sheet", "daylight"]:
            var path := str(room.get(field, ""))
            if not path.begins_with("res://"):
                continue
            packed += 1
            var tex := load(path) as Texture2D
            _check("%s %s: packed" % [key, field], tex != null, true)
            if tex != null:
                _check("%s %s: the room's size at density %d" % [key, field, d], Vector2i(tex.get_width(), tex.get_height()), size * d)
        # The sheets for each condition of wear (LLM-1263): both conditions,
        # by name; the room's sheet always, its pieces and daylight where
        # they wear too (LLM-1265), the same fields in each, and only sheets
        # the room has.
        if room.has("wear"):
            var tiers: Array = room["wear"].keys()
            tiers.sort()
            _check("%s: worn and badly worn" % key, tiers, ["badly_worn", "worn"])
        for condition in room.get("wear", {}):
            var worn: Dictionary = room["wear"][condition]
            _check("%s %s: wears its room sheet" % [key, condition], worn.has("sheet"), true)
            var fields: Array = worn.keys()
            fields.sort()
            var first: Array = room["wear"].get("worn", {}).keys()
            first.sort()
            _check("%s %s: the same sheets as worn" % [key, condition], fields, first)
            for field in worn:
                _check("%s %s %s: a sheet the room has" % [key, condition, field], room.has(field), true)
                var path := str(worn[field])
                packed += 1
                var tex := load(path) as Texture2D
                _check("%s %s %s: packed" % [key, condition, field], tex != null, true)
                if tex != null and field != "flap_sheet":
                    _check("%s %s %s: the room's size at density %d" % [key, condition, field, d], Vector2i(tex.get_width(), tex.get_height()), size * d)
                elif tex != null:
                    var sound := load(str(room[field])) as Texture2D
                    _check("%s %s %s: the sound one's size, whole frames" % [key, condition, field],
                        [tex.get_size(), tex.get_width() % InteriorRooms.FLAP_FRAMES], [sound.get_size(), 0])
        for anim in room.get("anims", []):
            var path := str(anim.get("sheet", ""))
            if not path.begins_with("res://"):
                continue
            var tex := load(path) as Texture2D
            _check("%s anim %s: packed" % [key, path], tex != null, true)
            if tex != null:
                _check("%s anim %s: whole frames" % [key, path], tex.get_width() % int(anim.get("across", anim.get("frames", 1))), 0)
    _check("at least the red tiny home is packed", packed >= 2, true)
    # The near door and its shadow (LLM-1233): packed, NEAR_DOOR_FRAMES frames
    # of NEAR_DOOR_FRAME room px at density 2, and named by the rooms that
    # have one.
    var near := 0
    for path in ["res://assets/interiors/near_door.png", InteriorRooms.NEAR_DOOR_SHADE]:
        var tex := load(path) as Texture2D
        _check("%s: packed" % path, tex != null, true)
        if tex != null:
            _check("%s: its frames at density 2" % path, Vector2i(tex.get_width(), tex.get_height()),
                Vector2i(InteriorRooms.NEAR_DOOR_FRAME.x * InteriorRooms.NEAR_DOOR_FRAMES, InteriorRooms.NEAR_DOOR_FRAME.y) * 2)
    for key in InteriorRooms.ROOMS:
        if InteriorRooms.ROOMS[key].has("near_door"):
            near += 1
            _check("%s: the near door at density 2" % key, int(InteriorRooms.ROOMS[key].get("density", 1)), 2)
    _check("thirteen rooms have a near door", near, 13)
    _done()


const MEETING := "019d9dd0-27db-728f-843a-5c9276b340d1"


## The pieces that lie on the pulpit now: "no_court" the Bible's, "court" the papers'.
func _on_the_pulpit() -> Array:
    var out := []
    for child in _panel._people.get_children():
        if child.has_meta("when") and child.visible:
            out.append(str(child.get_meta("when")))
    return out


## LLM-1326: the Magistrate comes in by his own door, not the front one, walks up
## the stair into the pulpit and stands behind its front; the court's papers lie
## there once he is in it. A redraw on the way carries him on. He goes as he came,
## and one who leaves half way turns round without going up first. Nobody else can
## tap their way into the pulpit.
func _test_magistrate_comes_and_goes() -> void:
    _clear_people()
    _panel.close()
    _person("gideon", _farmer(), MEETING, {"work_structure_id": MEETING})
    _panel.open(MEETING)
    var court: Dictionary = _panel.room["court"]
    var home := Vector2(int(court["x"]), int(court["y"]))
    var way: Array = court["way"]
    _check("the Bible lies on the pulpit", _on_the_pulpit(), ["no_court"])
    _check("his door is shut", [_panel._court_door != null, _panel._court_door.visible], [true, false])
    _check("his place is no floor", InteriorRooms.walkable(_panel.room, court["square"]), false)
    _check("a tap on the pulpit does not mean it", InteriorRooms.square_at(_panel.room, home) == court["square"], false)

    var him := _person("court-magistrate", _farmer(), MEETING)
    him.set_meta("room_square", [court["square"].x, court["square"].y])
    _panel.refresh()
    var holder: Node2D = _panel._holder("court-magistrate")
    var behind: Vector2 = _panel._past_door(_panel.COURT_DOOR)
    _check("he starts behind his own shut door, unseen", [holder.position, holder.get_node(_panel.DOOR_CUT).size.x], [behind, 0.0])
    _check("and goes up the stair to his place", holder.get_meta("route_left"), [court["door"]] + way + [home])
    (holder.get_meta("walking") as Tween).custom_step(_panel.HALL_DOOR_SWING - 0.05)
    _check("he stands there while it opens", holder.position, behind)
    _check("his door opens, the front door does not", [_panel._court_hold > 0.0, _panel._near_hold], [true, 0.0])
    _panel._shut_doors(_panel.HALL_DOOR_SWING)
    _check("open as he steps in", [_panel._court_door.visible, _panel._court_door.frame], [true, InteriorRooms.COURT_DOOR_FRAMES - 1])
    _check("no papers before he is there", _on_the_pulpit(), ["no_court"])

    # Redrawn past the stair's foot (somebody comes in): on from there, not back.
    var first_leg: float = _panel._walk_seconds(behind, [court["door"], way[0]])
    (holder.get_meta("walking") as Tween).custom_step(first_leg + 0.25)
    var part: Vector2 = holder.position
    _person("late", _farmer(), MEETING)
    _panel.refresh()
    holder = _panel._holder("court-magistrate")
    _check("a redraw leaves him where he was", holder.position.distance_to(part) < 0.01, true)
    _check("with the rest of his way before him", holder.get_meta("route_left"), [way[1], home])
    _finish_walk(_panel._holder("late"))
    _finish_walk(holder)
    _check("in the pulpit, facing the benches", [holder.position, holder.has_meta("entering"), _panel._sprite_of(holder).animation], [home, false, &"south_idle"])
    _check("the papers lie there now, and only they", _on_the_pulpit(), ["court"])
    var front: Array = _panel._people.get_children().filter(func(c): return c.has_meta("when") and c.visible)
    _check("the stair's rail is over him as he climbs, and under who stands on the floor", _panel.room["court_art"]["rail_sort"] > way[0].y
        and _panel.room["court_art"]["rail_sort"] < court["door"].y, true)
    _check("he stands behind its front", holder.position.y < front[0].position.y, true)
    _panel._shut_doors(_panel.HALL_DOOR_HOLD + 0.1)
    _panel._shut_doors(_panel.HALL_DOOR_SWING + 0.1)
    _check("his door is shut again", _panel._court_door.visible, false)

    # Out, down the stair; his door is open when he reaches it.
    _world.placed_npcs.erase("court-magistrate")
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("court-magistrate")
    _check("down the stair and out by his door", ghost.get_meta("route_left"), [way[1], way[0], court["door"], behind])
    _check("he takes his papers", _on_the_pulpit(), ["no_court"])
    (ghost.get_meta("door_swing") as Tween).custom_step(600.0)
    _check("his door opens for him, the front door does not", [_panel._court_hold > 0.0, _panel._near_hold], [true, 0.0])
    _panel._shut_doors(_panel.HALL_DOOR_SWING)
    _finish_walk(ghost)
    _panel._shut_doors(0.01)
    _check("in his doorway, there still", [ghost.is_queued_for_deletion(), ghost.position], [false, behind])
    _panel._shut_doors(_panel.DOORWAY_HOLD)
    _panel._shut_doors(_panel.HALL_DOOR_SWING)
    _panel._shut_doors(0.01)
    _check("gone, once it has shut", [ghost.is_queued_for_deletion(), _panel._court_door.visible], [true, false])
    ghost.free()

    # Away again before the stair: straight back.
    _world.placed_npcs["court-magistrate"] = him
    _panel.refresh()
    (_panel._holder("court-magistrate").get_meta("walking") as Tween).custom_step(0.2)
    _world.placed_npcs.erase("court-magistrate")
    _panel.refresh()
    ghost = _panel._leaving("court-magistrate")
    _check("caught in his doorway: straight back, not out first", ghost.get_meta("route_left"), [behind])
    ghost.free()

    # A window opened while he sits: he is there, with his papers, and no door moves.
    _panel.close()
    _world.placed_npcs["court-magistrate"] = him
    _panel.open(MEETING)
    holder = _panel._holder("court-magistrate")
    _check("found in the pulpit", [holder.position, holder.modulate.a, holder.has_meta("entering")], [home, 1.0, false])
    _check("with his papers, the door shut", [_on_the_pulpit(), _panel._court_hold], [["court"], 0.0])
    him.free()
    _world.placed_npcs.erase("court-magistrate")
    _panel.close()
    _done()


## Someone on `square` of the Meeting House.
func _stood(id: String, square: Array, extra := {}) -> void:
    _person(id, _farmer(), MEETING).set_meta("room_square", square)
    for key in extra:
        _world.placed_npcs[id].set_meta(key, extra[key])


func _spoke(who: String, heard := [], to := "", sid := MEETING) -> void:
    _panel._on_npc_spoke(who, "", "Aye.", "npc", "", sid, [], 0.0, 0.0, "", to, "", {}, true, heard)


func _look_of(id: String) -> String:
    return str(_panel._facing_of(_panel._holder(id)))


## LLM-1712: on open floor people look at the Magistrate once he is in his place, one
## after another when he comes, and at once in a window opened while he sits.
func _test_the_court_is_faced() -> void:
    _clear_people()
    _panel.close()
    _stood("back", [5, 8])
    _stood("west", [1, 5])
    _stood("east", [9, 6])
    _stood("pc", [3, 9])
    _panel._attend_rng.seed = 7
    _panel.open(MEETING)
    _check("no court: as open floor has them", ["back", "west", "east"].map(_look_of), ["south", "south", "south"])
    var him := _person("court-magistrate", _farmer(), MEETING)
    var place: Vector2i = _panel.room["court"]["square"]
    him.set_meta("room_square", [place.x, place.y])
    _panel.refresh()
    _panel._attend(_panel.TURN_MAX)
    _panel._attend(_panel.TURN_MAX)
    _check("not while he is on his way in", _look_of("back"), "south")
    _finish_walk(_panel._holder("court-magistrate"))
    _panel._attend(0.0)
    _check("nobody turns at once", ["back", "west", "east"].map(_look_of), ["south", "south", "south"])
    var waits := ["back", "west", "east"].map(func(id): return float(_panel._looks[id]["wait"]))
    _check("each waits a while of their own", waits.all(func(w): return w >= _panel.TURN_MIN and w <= _panel.TURN_MAX)
        and waits[0] != waits[1] and waits[1] != waits[2], true)
    _panel._attend(waits.min() + 0.001)
    _check("then one turns, the others not yet", ["back", "west", "east"].map(_look_of).count("south"), 2)
    _panel._attend(_panel.TURN_MAX)
    _check("all look at him", ["back", "west", "east"].map(_look_of), ["north", "east", "west"])
    _check("the player's character too", _look_of("pc"), "north")
    _check("he looks at the room", _look_of("court-magistrate"), "south")
    _panel.close()
    _panel.open(MEETING)
    _check("found looking at him", ["back", "west", "east"].map(_look_of), ["north", "east", "west"])
    _panel.close()
    _done()


## LLM-1712: while the court sits a line turns everyone who stands, whoever it was said
## to; the speaker looks at the one they answer; a redraw turns nobody; then all turn back.
func _test_eyes_go_to_the_speaker() -> void:
    _clear_people()
    _panel.close()
    _stood("west", [1, 5])
    _stood("middle", [5, 6])
    _stood("east", [9, 6])
    _stood("court-magistrate", [_catalog().rooms[MEETING]["court"]["square"][0], _catalog().rooms[MEETING]["court"]["square"][1]])
    _panel.open(MEETING)
    _check("at the start, at him", ["west", "middle", "east"].map(_look_of), ["east", "north", "west"])
    _spoke("west", ["east"])
    _panel._attend(0.0)
    _check("nobody turns at once", _look_of("middle"), "north")
    _panel._attend(_panel.TURN_MAX)
    _check("the middle one looks west, heard or not", _look_of("middle"), "west")
    _spoke("east")
    _panel._attend(0.0)
    _panel._attend(_panel.TURN_MAX)
    _check("then east, at the next", [_look_of("middle"), _look_of("west")], ["east", "east"])
    _check("who still looks at the one before", _look_of("east"), "west")

    _stood("late", [3, 9])
    _panel.refresh()
    _check("a newcomer's redraw turns nobody", ["west", "middle", "east"].map(_look_of), ["east", "east", "west"])
    _spoke("middle", [], "west")
    _panel._attend(0.0)
    _panel._attend(_panel.TURN_MAX)
    _check("a speaker looks at the one they speak to", _look_of("middle"), "west")
    _panel._attend(_panel.ATTEND_MAX)
    _check("the line is old: still so for a moment", _look_of("middle"), "west")
    _panel._attend(_panel.TURN_MAX)
    _check("and back at the Magistrate", _look_of("middle"), "north")

    _spoke("west")
    _world.placed_npcs.erase("west")
    _panel.refresh()
    _check("nobody looks after one who left", _panel._attention.values().any(func(a): return a["to"] == "west"), false)
    _spoke("east")
    _check("they look at the one who speaks", _panel._attention.has("middle"), true)
    var middle: Node2D = _world.placed_npcs["middle"]
    _world.placed_npcs.erase("middle")
    _panel.refresh()
    _check("who leaves forgets it", _panel._attention.has("middle"), false)
    _world.placed_npcs["middle"] = middle
    _check("the others do not", _panel._attention.is_empty(), false)
    _panel.close()
    _check("a shut window forgets", _reopened_attention(), {})
    _panel.close()
    _done()


func _reopened_attention() -> Dictionary:
    _panel.open(MEETING)
    return _panel._attention


## LLM-1712: a sitter, the player, a mender, an animal and someone on the move keep
## their way.
func _test_who_keeps_looking_their_own_way() -> void:
    _clear_people()
    _panel.close()
    _stood("speaker", [1, 9])
    _stood("sitter", [7, 6])
    _stood("pc", [5, 6])
    _stood("mender", [9, 5], {"source_activity_object_id": MEETING, "source_activity_kind": "repair"})
    _stood("dog", [5, 8], {"actor_kind": "decorative"})
    _stood("walker", [3, 9])
    var all := ["sitter", "pc", "mender", "dog", "walker"]
    _panel.open(MEETING)
    _panel._mend(0.0)
    var before := {}
    for id in ["sitter", "pc", "mender", "dog"]:
        before[id] = _anim(_panel._holder(id))
    _world.apply_npc_room_square_change({"id": "walker", "structure_id": MEETING, "square": [7, 9], "path": [[3, 9], [4, 9], [5, 9], [6, 9], [7, 9]]})
    _panel.refresh()
    _panel._mend(0.0)
    _spoke("speaker", all)
    _panel._attend(0.0)
    _panel._attend(_panel.TURN_MAX)
    for id in before:
        _check("the %s keeps their way" % id, _anim(_panel._holder(id)), before[id])
    _check("the walker walks on", String(_anim(_panel._holder("walker"))).ends_with("_walk"), true)
    # Drawn anew in the middle of it, and a frame of the window after.
    _stood("late", [1, 5])
    _panel.refresh()
    _check("a redraw does not turn the mender to the speaker", _panel._looks.has("mender"), false)
    _panel._process(0.01)
    _check("who is at it again within the frame", _anim(_panel._holder("mender")), before["mender"])
    _finish_walk(_panel._holder("walker"))
    _panel._attend(0.0)
    _check("and looks at the speaker once there", _look_of("walker"), "west")
    _panel.close()
    _done()


## LLM-1712: in any other room a line turns those who heard it; someone at a chore or
## in another talk goes on as they were.
func _test_only_hearers_turn_outside_a_court() -> void:
    _clear_people()
    _panel.close()
    _stood("speaker", [1, 9])
    _stood("hearer", [5, 8])
    _stood("other", [7, 9])
    _panel.open(MEETING)
    _spoke("speaker", ["hearer"])
    _panel._attend(0.0)
    _panel._attend(_panel.TURN_MAX)
    _check("the hearer turns, the other does not", [_look_of("hearer"), _look_of("other")], ["west", "south"])
    _spoke("speaker")
    _check("nobody heard it: no eyes drawn", _panel._attention.has("other"), false)
    _panel.close()

    # Someone at a chore, in its pauses too: the chore has a rule of its own (_chores).
    _clear_people()
    var inn := "019d98af-ac9b-7833-8e03-5a7015bb5b0c"
    _person("hand", _salem(), inn).set_meta("room_square", [5, 4])
    _world.placed_npcs["hand"].set_meta("room_chore", "pot")
    _person("guest", _salem(), inn)
    _panel.open(inn)
    _panel._chores(0.1)
    _spoke("guest", ["hand"], "", inn)
    for i in 80:
        _panel._process(0.25)
    _check("a hand at the pot is not turned", _panel._looks.has("hand"), false)
    _panel.close()
    _done()


## LLM-1326, LLM-1534: his walk out and his door run together: it stands open before
## he is over its sill, and shuts over him, solid all the while. Back while he is
## still going out, or with the window shut and opened again, nothing of the old way
## out is left: he is whole, and no door moves for a ghost.
func _test_magistrate_out_on_one_clock() -> void:
    _clear_people()
    _panel.close()
    var him := _person("court-magistrate", _farmer(), MEETING)
    var plan: Dictionary = _catalog().rooms[MEETING]
    him.set_meta("room_square", plan["court"]["square"])
    _panel.open(MEETING)
    var court: Dictionary = _panel.room["court"]
    var home := Vector2(int(court["x"]), int(court["y"]))

    _world.placed_npcs.erase("court-magistrate")
    _panel.refresh()
    var ghost: Node2D = _panel._leaving("court-magistrate")
    var walks: Tween = ghost.get_meta("walking")
    var opens: Tween = ghost.get_meta("door_swing")
    var behind: Vector2 = _panel._past_door(_panel.COURT_DOOR)
    var open_at_sill := -1
    var shown := []
    for i in 600:
        for tween in [walks, opens]:
            if tween.is_valid():
                tween.custom_step(0.02)
        _panel._shut_doors(0.02)
        if _panel._in_doorway(_panel.COURT_DOOR, ghost.position):
            if open_at_sill < 0:
                open_at_sill = _panel._court_door.frame
            if ghost.position == behind and ghost.has_node(_panel.DOOR_CUT):
                shown.append(ghost.get_node(_panel.DOOR_CUT).size.x)
        if ghost.is_queued_for_deletion():
            break
    _check("the door is open when he comes to its sill", open_at_sill, InteriorRooms.COURT_DOOR_FRAMES - 1)
    var narrows := shown.duplicate()
    narrows.sort()
    narrows.reverse()
    _check("it shuts over him: less and less of him shows, then nothing", [shown == narrows, shown.front() > 0.0, shown.back()], [true, true, 0.0])
    _check("gone in his doorway, solid, the door shut",
        [ghost.is_queued_for_deletion(), ghost.position, ghost.modulate.a, _panel._court_door.frame], [true, behind, 1.0, 0])
    ghost.free()

    # Redrawn while the door opens on him: he waits out the rest of it.
    _world.placed_npcs["court-magistrate"] = him
    _panel.refresh()
    var holder: Node2D = _panel._holder("court-magistrate")
    (holder.get_meta("walking") as Tween).custom_step(_panel.HALL_DOOR_SWING / 2.0)
    _panel._shut_doors(_panel.HALL_DOOR_SWING / 2.0)
    _person("late", _farmer(), MEETING)
    _panel.refresh()
    holder = _panel._holder("court-magistrate")
    _check("a redraw leaves him behind the door", [holder.position, holder.get_meta("route_left")[0]], [behind, court["door"]])
    (holder.get_meta("walking") as Tween).custom_step(_panel.HALL_DOOR_SWING / 2.0 + 0.1)
    _check("then he comes out", holder.position.y > behind.y, true)
    _finish_walk(holder)
    _finish_walk(_panel._holder("late"))
    _check("whole", [holder.modulate.a, holder.has_node(_panel.DOOR_CUT)], [1.0, false])

    # Back while he is on his way out.
    _world.placed_npcs.erase("court-magistrate")
    _panel.refresh()
    opens = _panel._leaving("court-magistrate").get_meta("door_swing")
    _world.placed_npcs["court-magistrate"] = him
    _panel.refresh()
    _panel._court_hold = 0.0
    opens.custom_step(600.0)
    _check("back: the one walking out is gone, and can no longer open the door",
        [_panel._leaving("court-magistrate") == null, _panel._court_hold], [true, 0.0])
    holder = _panel._holder("court-magistrate")
    _finish_walk(holder)
    _check("and he is whole in the pulpit", [holder.position, holder.modulate.a], [home, 1.0])

    # The window shut on his way out, and opened again.
    _world.placed_npcs.erase("court-magistrate")
    _panel.refresh()
    opens = _panel._leaving("court-magistrate").get_meta("door_swing")
    _panel.close()
    _panel.open(MEETING)
    opens.custom_step(600.0)
    _check("opened again: nobody walks out, no door moves",
        [_panel._leaving("court-magistrate") == null, _panel._court_hold, _panel._court_door.visible], [true, 0.0, false])
    him.free()
    _panel.close()
    _done()


## LLM-1326: the court's own art: his door's frames, the first the shut door as the
## room's wall has it, and papers the size of the pulpit's front they stand in for.
func _test_court_art_packed() -> void:
    var room: Dictionary = InteriorRooms.ROOMS[MEETING]
    var d := int(room["density"])
    var art: Dictionary = room["court_art"]
    var door := (load(art["door"]) as Texture2D).get_image()
    var wall := (load(room["sheet"]) as Texture2D).get_image()
    for im in [door, wall]:
        im.convert(Image.FORMAT_RGBA8)
    _check("whole frames", door.get_width() % InteriorRooms.COURT_DOOR_FRAMES, 0)
    var one := Vector2i(door.get_width() / InteriorRooms.COURT_DOOR_FRAMES, door.get_height())
    _check("shut, it is the door in the wall",
        door.get_region(Rect2i(Vector2i.ZERO, one)).get_data() == wall.get_region(Rect2i(art["door_at"] * d, one)).get_data(), true)
    var front: Dictionary = room["pieces"].filter(func(p): return p.get("when", "") == "no_court")[0]
    var papers := load(art["papers"]) as Texture2D
    _check("the papers stand in for the pulpit's front", [Vector2i(papers.get_size()), art["papers_at"], art["papers_sort"]],
        [Vector2i(front["w"], front["h"]) * d, Vector2i(front["x"], front["y"]), front["sort_y"]])
    _check("one place for the door's edge in each of its pictures, shut first",
        [art["leaf"].size(), float(art["leaf"][0]), float(art["leaf"].back())],
        [InteriorRooms.COURT_DOOR_FRAMES, (art["opening"] as Rect2).end.x, (art["opening"] as Rect2).position.x])
    _check("the stair's rail is packed", load(art["rail"]) is Texture2D, true)
    _done()


## LLM-1212: a room's windows show the light outside. The daylight sheet is
## drawn over the backdrop (the room at night) at the room's density, as
## opaque as world.window_light says: full at day, gone at night, partly
## through dusk, halved in a storm, never tinted; a sudden change eases in over WINDOW_EASE;
## a room with no window has no daylight.
func _test_windows_follow_daylight() -> void:
    _clear_people()
    _panel.close()
    var t_hook: Callable = _panel.texture_hook
    var art: Dictionary = InteriorRooms.ROOMS[_sid]
    var daylight_tex := _blank(576, 224)
    _panel.texture_hook = func(path: String) -> Texture2D:
        return daylight_tex if path == str(art.get("daylight", "")) else _blank(576, 224)
    _check("the Tavern has a daylight sheet", art.has("daylight"), true)
    _world._phase_pos = 0.0
    _world.current_weather = "clear"
    _panel.open(_sid)
    var lit: Sprite2D = _panel._daylight
    _check("drawn over the backdrop, at the room's density",
        [lit.texture == daylight_tex, lit.get_index() == _panel._background.get_index() + 1, lit.scale],
        [true, true, Vector2.ONE / int(art.get("density", 1))])
    _check("full day: the daylight as painted", lit.modulate, Color.WHITE)
    # Dusk: half the light, not the map's tint (that would darken the light
    # on the floor below the bare floor).
    _world._phase_pos = 0.5
    _panel._light_windows(0.0)
    _check("dusk: half the light, untinted", lit.modulate, Color(1, 1, 1, 0.5))
    _world._phase_pos = 1.0
    _panel._light_windows(0.0)
    _check("full night: no daylight", lit.modulate.a, 0.0)
    # A storm by day halves the light, eased in over WINDOW_EASE seconds.
    _world._phase_pos = 0.0
    _panel._light_windows(0.0)
    _world.current_weather = "storm"
    _panel._light_windows(_panel.WINDOW_EASE / 4.0)
    # WINDOW_EASE is the time for the whole way (0 to 1), so a quarter of it
    # moves a quarter: halfway from day (1) to the storm's light (0.5).
    _check("a storm eases in: halfway after a quarter of WINDOW_EASE", is_equal_approx(lit.modulate.a, 0.75), true)
    _panel._light_windows(_panel.WINDOW_EASE)
    _check("a storm by day: half the light", is_equal_approx(lit.modulate.a, _world.STORM_WINDOW_LIGHT), true)
    # The window follows the light while it is open (_process).
    _world.current_weather = "clear"
    _world._phase_pos = 1.0
    for i in 5:
        _panel._process(_panel.WINDOW_EASE / 4.0)
    _check("while open, the panes follow the night", lit.modulate.a, 0.0)
    _panel.close()
    _world._phase_pos = 0.0
    # A room with no window: no daylight drawn.
    _panel.room = {"sheet": "res://assets/interiors/inn_hall_common.png", "size": Vector2i(256, 128), "density": 2}
    _panel._apply_textures()
    _check("a room with no window has no daylight", _panel._daylight.texture, null)
    _panel.room = {}
    _panel.texture_hook = t_hook
    _done()


## LLM-969: every stall scene's sheets are packed and are the scene's size at
## its density (the backdrop, the roof's counter, a trade's bellows, two
## frames), and the goods sheet holds every good's two cells at the goods
## density.
func _test_packed_stall_sheets() -> void:
    var d := StallScenes.DENSITY
    for asset in StallScenes.SHEETS:
        for trade in [""] + StallScenes.TRADES.keys():
            var sheet := str(StallScenes.SHEETS[asset])
            var size := StallScenes.SIZE
            if trade != "":
                sheet = sheet.replace(".png", "_%s.png" % trade)
                size = StallScenes.TRADES[trade]["size"]
            for path in [sheet, StallScenes.counter_for(sheet)]:
                var tex := load(path) as Texture2D
                _check("%s: packed" % path, tex != null, true)
                if tex != null:
                    _check("%s: the scene's size at density %d" % [path, d], Vector2i(tex.get_width(), tex.get_height()), size * d)
    var art: Dictionary = StallScenes.TRADES["smithy"]["bellows_art"]
    var bellows := load(str(art["sheet"])) as Texture2D
    # Two frames of 32 x 28 room px (stalls.py BELLOWS_SIZE).
    _check("the bellows: packed, two frames at density %d" % d, bellows != null and Vector2i(bellows.get_width(), bellows.get_height()) == Vector2i(2 * 32, 28) * d, true)
    var goods := load(StallScenes.GOODS_SHEET) as Texture2D
    _check("the goods sheet: packed", goods != null, true)
    if goods != null:
        _check("the goods sheet: COLUMNS cells wide at the goods density", goods.get_width(), StallScenes.COLUMNS * StallScenes.CELL.x * StallScenes.GOODS_DENSITY)
        var last := 0
        for kind in StallScenes.GOODS:
            last = maxi(last, int(StallScenes.GOODS[kind]))
        last = maxi(last, StallScenes.OTHER)
        var pile := StallScenes.cell_rect(2 * last + 1)
        _check("every good's pile inside the sheet", pile.end.y <= goods.get_height() and pile.end.x <= goods.get_width(), true)
    _done()


## The Mill's gearing (LLM-1258) is an anim that `turns_with` the wheel: its
## sprite shows the frame the Mill's wheel outside is at (building_doors.gd
## wheel_step), not one of its own clock, and follows it as it turns.
func _test_mill_gearing_turns_with_the_wheel() -> void:
    const MILL_ID := "b6f5fdfb-ca48-492d-978e-55239b8e53a1"
    const MILL_ART := "1d3b6a52-6f0e-4c58-9a4e-5b8c1e7f2a61"
    _clear_people()
    _panel.close()
    var mill := Node2D.new()
    mill.set_meta("object_id", MILL_ID)
    mill.set_meta("asset_id", MILL_ART)
    mill.set_meta("current_state", "default")
    _world.building_doors.placed(mill)
    _person("pc", _farmer(), MILL_ID)
    _panel.open(MILL_ID)
    var gear: Sprite2D = null
    for p in _pieces():
        if p.has_meta("turns_with"):
            gear = p
    _check("the Mill's gearing is drawn among the furniture", gear != null, true)
    if gear != null:
        # 48 frames to the wheel's cycle of 16 steps: three to a step.
        _check("its strip in frames", gear.hframes, 48)
        _world.building_doors._wheel_at[MILL_ID] = 5.4
        _panel._animate(0.5)
        _check("at the wheel's step", gear.frame, 16)
        _world.building_doors._wheel_at[MILL_ID] = 12.9
        _panel._animate(0.5)
        _check("following the wheel round", gear.frame, 38)
        _panel._anim_time = 100.0
        _panel._animate(0.0)
        _check("not on the window's own clock", gear.frame, 38)
    _panel.close()
    _world.building_doors._buildings.erase(MILL_ID)
    _world.building_doors._wheel_at.erase(MILL_ID)
    mill.free()
    _done()


## LLM-1263: a room is drawn as worn as its building. The structure's
## `condition` meta (the engine's sim.BusinessCondition) picks the room's
## sheets from its `wear` — the backdrop, the furniture and the daylight; a
## sound building has the room as painted. An object_condition_changed frame
## while the room is open (event_client → main → the panel) redraws it in the
## new condition, with the same people where they stood and the same floor
## plan; a frame for another building leaves it alone; the world reloading
## catches a change it missed. A room with no worn sheets (the Inn's hall) is
## as painted in any condition.
## LLM-1265: a stall's backdrop and counter in its condition of wear, chosen
## when the window opens and swapped while it is open, its people left
## where they stand.
func _test_stall_wear() -> void:
    _clear_people()
    _panel.close()
    _place_stall()
    var stall: Node2D = _world.placed_objects[STALL]
    var at := func() -> Array:
        var scene := StallScenes.scene_for(_world, _assets(), STALL)
        return [scene["sheet"], scene["counter"], scene["door_art"]]
    var res := "res://assets/interiors/%s.png"
    _check("sound: the stall as painted", at.call(), [res % "stall_tiled", res % "stall_counter_tiled", res % "stall_door_tiled"])
    stall.set_meta("condition", "worn")
    _check("worn: the worn backdrop and counter, the same door", at.call(),
        [res % "stall_tiled_worn", res % "stall_counter_tiled_worn", res % "stall_door_tiled"])
    stall.set_meta("tags", ["smithy"])
    stall.set_meta("condition", "badly_worn")
    _check("a badly worn smithy: its trade's sheets badly worn", at.call(),
        [res % "stall_tiled_smithy_badly_worn", res % "stall_counter_tiled_smithy_badly_worn", res % "stall_door_tiled"])
    stall.set_meta("condition", "ruined")
    _check("a condition with no sheets: the stall as painted", at.call(),
        [res % "stall_tiled_smithy", res % "stall_counter_tiled_smithy", res % "stall_door_tiled"])
    stall.remove_meta("tags")
    stall.remove_meta("condition")
    # Every backdrop and counter scene_for can name is on disk.
    var missing: Array = []
    for sheet in StallScenes.SHEETS.values():
        for trade in [""] + StallScenes.TRADES.keys():
            for condition in StallScenes.WEAR:
                var backdrop: String = sheet if trade == "" else sheet.replace(".png", "_%s.png" % trade)
                backdrop = backdrop.replace(".png", "_%s.png" % condition)
                for path in [backdrop, StallScenes.counter_for(backdrop)]:
                    if not ResourceLoader.exists(path) and not missing.has(path):
                        missing.append(path)
    _check("every worn stall sheet is painted", missing, [])

    var t_hook: Callable = _panel.texture_hook
    var made := {}
    _panel.texture_hook = func(path: String) -> Texture2D:
        if not made.has(path):
            made[path] = _blank(256, 224)
        return made[path]
    _panel.wares_hook = func(_s: String) -> Array: return []
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    var events: Node = load("res://scripts/event_client.gd").new()
    events.world = _world
    events.object_condition_changed.connect(main._on_event_object_condition_changed)
    var frame := func(condition: String) -> void:
        events._handle_message(JSON.stringify({"type": "object_condition_changed", "data": {"id": STALL, "condition": condition}}))
    var drawn := func() -> Array:
        return [_panel._background.texture, _panel._counter.texture, _panel._side_door.texture]
    var looks := func(backdrop: String, counter: String) -> Array:
        return [made.get(res % backdrop), made.get(res % counter), made.get(res % "stall_door_tiled")]
    _person("keeper", _pack(), STALL, {"work_structure_id": STALL})
    _at_tile("buyer", _farmer(), Vector2i(8, 21) + Vector2i(1, 1))
    stall.set_meta("condition", "worn")
    _panel.open(STALL)
    _check("opened worn: the worn backdrop and counter", drawn.call(), looks.call("stall_tiled_worn", "stall_counter_tiled_worn"))
    var keeper: Node2D = _panel._staff.get_node_or_null("keeper")
    var buyer: Node2D = _panel._people.get_node_or_null("buyer")
    _check("the keeper and the buyer are drawn", keeper != null and buyer != null, true)
    # Captured only when both are drawn: a missing one fails the identity
    # checks below, and the test still runs on to put its hooks back.
    var stood := [keeper.position, buyer.position] if keeper != null and buyer != null else []
    # The same nodes, not ones drawn again in their place (a freed one reads false).
    var same := func() -> Array:
        var kept: bool = is_instance_valid(keeper) and is_instance_valid(buyer) \
            and _panel._staff.get_node_or_null("keeper") == keeper and _panel._people.get_node_or_null("buyer") == buyer
        return [kept, [keeper.position, buyer.position] if kept else []]
    frame.call("badly_worn")
    _check("the frame sets the stall's condition", stall.get_meta("condition", ""), "badly_worn")
    _check("worn further while open: badly worn", drawn.call(), looks.call("stall_tiled_badly_worn", "stall_counter_tiled_badly_worn"))
    _check("worn further while open: the same keeper and buyer where they stood", same.call(), [true, stood])
    _check("still a stall", _panel.is_stall(), true)
    frame.call("")
    _check("mended while open: the stall as painted", drawn.call(), looks.call("stall_tiled", "stall_counter_tiled"))
    _check("mended while open: the same keeper and buyer", same.call(), [true, stood])
    # A frame missed while the world reloaded: the reload catches up.
    stall.set_meta("condition", "worn")
    _panel._on_world_ready()
    _check("the world reloaded: the stall in its condition", drawn.call(), looks.call("stall_tiled_worn", "stall_counter_tiled_worn"))
    _check("the world reloaded: the same keeper and buyer", same.call(), [true, stood])
    _panel._on_world_ready()
    _check("reloaded in the same condition: the same keeper and buyer", same.call(), [true, stood])
    _panel.close()
    stall.remove_meta("condition")
    _clear_people()
    events.free()
    main.free()
    _panel.texture_hook = t_hook
    _panel.wares_hook = Callable()
    _done()


func _test_room_wear() -> void:
    _clear_people()
    _panel.close()
    var t_hook: Callable = _panel.texture_hook
    var made := {}
    _panel.texture_hook = func(path: String) -> Texture2D:
        if not made.has(path):
            made[path] = _blank(576, 224)
        return made[path]
    var art: Dictionary = InteriorRooms.ROOMS[_sid]
    _check("the Tavern is painted worn and badly worn", art.get("wear", {}).keys(), ["worn", "badly_worn"])
    var building := Node2D.new()
    _world.placed_objects[_sid] = building
    var main: Node2D = load("res://scripts/main.gd").new()
    main.world = _world
    main.interior_panel_layer = _panel
    var events: Node = load("res://scripts/event_client.gd").new()
    events.world = _world
    events.object_condition_changed.connect(main._on_event_object_condition_changed)
    var frame := func(id: String, condition: String) -> void:
        events._handle_message(JSON.stringify({"type": "object_condition_changed", "data": {"id": id, "condition": condition}}))
    var drawn := func() -> Array:
        var pieces: Array = []
        for child in _panel._people.get_children():
            if child.has_meta("piece") and not child.has_meta("seat") and not child.has_meta("flap"):
                pieces.append(child.texture)
        return [_panel._background.texture, _panel._daylight.texture, pieces.size() > 0 and pieces.all(func(t): return t == pieces[0]), pieces[0] if pieces.size() > 0 else null, _panel._flap.texture]
    var looks := func(sheets: Dictionary) -> Array:
        return [made.get(sheets["sheet"]), made.get(sheets["daylight"]), true, made.get(sheets["pieces_sheet"]), made.get(sheets["flap_sheet"])]
    var plan := func() -> Array:
        return [_panel.room.get("door"), _panel.room.get("keeper"), _panel.room.get("spots"), _panel.room.get("grid")]
    _panel.open(_sid)
    _check("sound: the room as painted", drawn.call(), looks.call(art))
    _panel.close()
    building.set_meta("condition", "worn")
    _person("guest", _pack(), _sid)
    _panel.open(_sid)
    _check("worn: the worn sheets", drawn.call(), looks.call(art["wear"]["worn"]))
    var guest: Node2D = _panel._people.get_node("guest")
    var stood := guest.position
    # The same node, not one drawn again in its place (a freed one reads false).
    var same_guest := func() -> Array:
        var kept: bool = is_instance_valid(guest) and _panel._people.get_node_or_null("guest") == guest
        return [kept, guest.position if kept else Vector2(-1, -1)]
    var laid: Array = plan.call()
    _check("the guest is drawn", guest != null and laid[0] != null, true)
    var other := Node2D.new()
    _world.placed_objects["another-building"] = other
    frame.call("another-building", "badly_worn")
    _check("another building's frame: its condition set", other.get_meta("condition", ""), "badly_worn")
    _check("another building's frame: the room unchanged", drawn.call(), looks.call(art["wear"]["worn"]))
    _world.placed_objects.erase("another-building")
    other.free()
    frame.call(_sid, "badly_worn")
    _check("the frame sets the building's condition", building.get_meta("condition", ""), "badly_worn")
    _check("worn further while open: the badly worn sheets", drawn.call(), looks.call(art["wear"]["badly_worn"]))
    _check("worn further while open: the same guest where they stood",
        same_guest.call(), [true, stood])
    _check("worn further while open: the same floor plan", plan.call(), laid)
    frame.call(_sid, "")
    _check("mended while open: the room as painted", drawn.call(), looks.call(art))
    _check("mended while open: the same guest where they stood",
        same_guest.call(), [true, stood])
    # A frame missed while the world reloaded: the reload catches up.
    building.set_meta("condition", "worn")
    _panel._on_world_ready()
    _check("the world reloaded: the room in the building's condition", drawn.call(), looks.call(art["wear"]["worn"]))
    # Reloaded again in the same condition: nothing redrawn, so the fire
    # burns on rather than being put up afresh (LLM-1265).
    var fires := func() -> Array:
        return _panel._anims.get_children().filter(func(n): return n is HearthFire)
    var fire_before: Array = fires.call()
    _check("the room has its hearth fire", fire_before.size(), 1)
    _panel._on_world_ready()
    _check("reloaded in the same condition: the same fire", fires.call(), fire_before)
    _check("reloaded in the same condition: the same guest where they stood", same_guest.call(), [true, stood])
    _panel.close()
    _clear_people()
    events.free()
    main.free()
    # Upstairs at the Inn (LLM-1265): the hall wears its room sheet; its
    # banisters, the same worn, keep theirs.
    _world.placed_objects.erase(_sid)
    building.free()
    var hall: Dictionary = InteriorRooms.ROOMS["inn_hall"]
    var worn_hall := InteriorRooms.in_condition(hall, "badly_worn")
    _check("the hall badly worn: its worn room, its own banisters",
        [worn_hall["sheet"], worn_hall["pieces_sheet"], worn_hall["door_open"]],
        [hall["wear"]["badly_worn"]["sheet"], hall["pieces_sheet"], hall["door_open"]])
    var home: Dictionary = InteriorRooms.ROOMS["home_red_small"]
    _check("a home never wears: the room as painted", InteriorRooms.in_condition(home, "badly_worn"), home)
    _check("a condition with no sheets: the room as painted", InteriorRooms.in_condition(art, "ruined"), art)
    _panel.texture_hook = t_hook
    _done()


## LLM-858: walking into a worn place, a frontier plank sign in the middle of the
## room says so — once for each place and level of wear, counted from
## when it starts to fade in; again when it wears further, and again after it
## is mended (in the window or while the player is elsewhere) and wears anew.
## It takes no clicks until it shows; a real click on it then puts it away.
## It goes when the window closes and when the player walks into another
## place, and a plaque put up again is not hidden by the one it replaced.
## A sound place shows none. While it shows, a dark veil lies over the room.
func _test_wear_plaque() -> void:
    _clear_people()
    _panel.close()
    _panel._wear_shown = {}
    var building := Node2D.new()
    _world.placed_objects[_sid] = building
    # Showing, its full line (which line fits is wear_fit's, checked below;
    # this headless window has no layout to fit it to), and the veil with it.
    var words := func() -> Array:
        var up: bool = _panel.is_wear_showing()
        return [up, str(_panel._wear_lines[0]) if up else "", _panel.wear_veil.visible]
    # The tween to just past the start of the fade-in, or by `seconds`.
    var step := func(seconds: float) -> void:
        if _panel._wear_tween != null and _panel._wear_tween.is_valid():
            _panel._wear_tween.custom_step(seconds)
    var seen: float = _panel.WEAR_DELAY + 0.05
    _check("the words for the worn Tavern", _panel.wear_line("worn", "Tavern"), "The Tavern is worn from hard use.")
    _check("the words for the badly worn Inn, one line", _panel.wear_line("badly_worn", "Inn"), "The Inn is battered and badly in need of repair.")
    _check("sound: no words", _panel.wear_line("", "Tavern"), "")
    _check("a condition with no words: none", _panel.wear_line("ruined", "Tavern"), "")
    _check("a name that says whose it is stands alone", _panel.wear_subject("Ezekiel's Smithy"), "Ezekiel's Smithy")
    _check("a name with its article stands alone", _panel.wear_subject("The Anchor"), "The Anchor")
    _check("no name: this place", _panel.wear_subject(""), "This place")
    _check("room to spare: centred", _panel.wear_plaque_x(100.0, 500.0, 200.0), 200.0)
    _check("wider than the room: its right end at the room's", _panel.wear_plaque_x(100.0, 300.0, 260.0) + 260.0, 300.0)
    var line := func(condition: String, sid: String) -> String:
        return _panel.wear_line(condition, str(InteriorRooms.ROOMS[sid]["title"]))
    # The full line 20 px a font size wide, the short one 10; the plaque's
    # ends and the rest 100. Rooms are set from the plaque's font sizes.
    var widths := [func(size: int) -> float: return 20.0 * size, func(size: int) -> float: return 10.0 * size]
    var big: int = _panel.WEAR_FONT_SIZE
    var least: int = _panel.WEAR_FONT_MIN
    _check("room for the full line: full size", _panel.wear_fit(100.0 + 20.0 * big, 100.0, widths),
        {"line": 0, "font_size": big, "words": 20.0 * big})
    _check("a little short: the full line a size smaller", _panel.wear_fit(100.0 + 20.0 * big - 5.0, 100.0, widths),
        {"line": 0, "font_size": big - 1, "words": 20.0 * (big - 1)})
    _check("no room for the full line at any size: the short line", _panel.wear_fit(100.0 + 10.0 * big, 100.0, widths),
        {"line": 1, "font_size": big, "words": 10.0 * big})
    var full_least: int = _panel.WEAR_FONT_FULL_MIN
    _check("the full line would fit only below its least size: the short line, large", _panel.wear_fit(100.0 + 20.0 * (full_least - 1), 100.0, widths),
        {"line": 1, "font_size": big, "words": 10.0 * big})
    _check("no room for the short line either: its words cut to the room", _panel.wear_fit(100.0 + 10.0 * least - 10.0, 100.0, widths),
        {"line": 1, "font_size": least, "words": 10.0 * least - 10.0})
    # A sentence across the planks: one line a plank, the widest as narrow as
    # the words allow (here a character is a unit wide).
    var chars := func(line: String) -> float: return float(line.length())
    _check("a sentence lettered across three planks", _panel.wear_split("The Inn is battered and badly in need of repair.", chars),
        "The Inn is\nbattered and badly\nin need of repair.")
    _check("two words stay on two lines", _panel.wear_split("Worn out.", chars), "Worn\nout.")
    # Three wordings: the one-plank sentence 20 a size, three planks 8, short 10.
    var three := [func(size: int) -> float: return 20.0 * size, func(size: int) -> float: return 8.0 * size, func(size: int) -> float: return 10.0 * size]
    _check("no room on one plank: the sentence across three, full size", _panel.wear_fit(100.0 + 8.0 * big, 100.0, three),
        {"line": 1, "font_size": big, "words": 8.0 * big})
    _check("the short lines name no place", [_panel.wear_short_line("worn"), _panel.wear_short_line("badly_worn"), _panel.wear_short_line("")],
        ["Worn from hard use.", "Badly in need of repair.", ""])
    _panel.open(_sid)
    _check("sound: no plaque", _panel.is_wear_showing(), false)
    _panel.close()
    building.set_meta("condition", "worn")
    _panel.open(_sid)
    _check("worn: the plaque and the veil", words.call(), [true, line.call("worn", _sid), true])
    _check("the plaque is in the window's layer, over the room", [_panel.wear_plaque.get_parent() == _panel.root, _panel.wear_plaque.z_index > 8], [true, true])
    var art: StyleBox = _panel.wear_plaque.get_theme_stylebox("panel")
    _check("the plaque wears its art, at 3 window units an art px, its height not stretched",
        [art is StyleBoxTexture, (art as StyleBoxTexture).texture.get_size() if art is StyleBoxTexture else Vector2.ZERO, _panel.wear_plaque.custom_minimum_size.y],
        [true, Vector2(111, 96), _panel.WEAR_PLAQUE_HEIGHT])
    _check("before it shows: invisible, no clicks, not yet counted",
        [_panel.wear_plaque.modulate.a, _panel.wear_plaque.mouse_filter, _panel._wear_shown.has(_sid)],
        [0.0, Control.MOUSE_FILTER_IGNORE, false])
    _panel.close()
    _check("the window closed: the plaque goes with it", _panel.is_wear_showing(), false)
    _panel.open(_sid)
    _check("left before it showed: it shows on the next visit", words.call(), [true, line.call("worn", _sid), true])
    step.call(seen)
    _check("fading in: counted, takes clicks", [_panel._wear_shown.get(_sid), _panel.wear_plaque.mouse_filter], ["worn", Control.MOUSE_FILTER_STOP])
    _panel.on_condition_changed(_sid)
    _check("the same wear again while it shows: the same plaque", words.call(), [true, line.call("worn", _sid), true])
    _panel.close()
    _panel.open(_sid)
    _check("in again, the same wear, seen: no plaque", _panel.is_wear_showing(), false)
    building.set_meta("condition", "badly_worn")
    _panel.on_condition_changed(_sid)
    _check("worn further while inside: the plaque again", words.call(), [true, line.call("badly_worn", _sid), true])
    step.call(seen)
    # A real click, routed by the viewport to the plaque over the window.
    _panel.wear_plaque.global_position = Vector2(300, 40)
    var click := InputEventMouseButton.new()
    click.button_index = MOUSE_BUTTON_LEFT
    click.pressed = true
    click.position = _panel.wear_plaque.global_position + _panel.wear_plaque.size / 2.0
    click.global_position = click.position
    root.push_input(click)
    var release := click.duplicate()
    release.pressed = false
    root.push_input(release)
    _check("a click on it puts it away, and nothing takes clicks after", [_panel.is_wear_showing(), _panel.wear_plaque.mouse_filter, _panel.wear_veil.mouse_filter],
        [false, Control.MOUSE_FILTER_IGNORE, Control.MOUSE_FILTER_IGNORE])
    _panel.on_condition_changed(_sid)
    _check("the same wear again (a reload): no plaque", _panel.is_wear_showing(), false)
    building.set_meta("condition", "")
    _panel.on_condition_changed(_sid)
    _check("mended: no plaque", _panel.is_wear_showing(), false)
    building.set_meta("condition", "worn")
    _panel.on_condition_changed(_sid)
    _check("worn anew after mending: the plaque again", words.call(), [true, line.call("worn", _sid), true])

    # Worse, then back again within the delay: the worse sign, now stale, is
    # gone and never fades in to block the room.
    step.call(10.0)
    building.set_meta("condition", "worn")
    _panel._wear_shown[_sid] = "worn"
    building.set_meta("condition", "badly_worn")
    _panel.on_condition_changed(_sid)
    building.set_meta("condition", "worn")
    _panel.on_condition_changed(_sid)
    step.call(seen + 1.0)
    _check("worse and back within the delay: no stale sign, nothing blocking",
        [_panel.is_wear_showing(), _panel.wear_veil.visible, _panel.wear_plaque.mouse_filter, _panel.wear_veil.mouse_filter, _panel._wear_shown.get(_sid)],
        [false, false, Control.MOUSE_FILTER_IGNORE, Control.MOUSE_FILTER_IGNORE, "worn"])
    # Mended and worn again: a worn sign up for the next check.
    building.set_meta("condition", "")
    _panel.on_condition_changed(_sid)
    building.set_meta("condition", "worn")
    _panel.on_condition_changed(_sid)
    # Put up again over one still running: the old one's end does not hide it.
    step.call(seen)
    step.call(2.0)
    building.set_meta("condition", "badly_worn")
    _panel.on_condition_changed(_sid)
    step.call(seen + _panel.WEAR_FADE_IN + _panel.WEAR_HOLD - 1.0)
    _check("put up again: still up when the old one would have gone", words.call(), [true, line.call("badly_worn", _sid), true])
    step.call(10.0)
    _check("and gone at its own end", _panel.is_wear_showing(), false)

    # Mended and worn again while the player is elsewhere (the window shut).
    _panel.close()
    _check("the window closed while the sign took clicks: nothing takes clicks", [_panel.wear_plaque.mouse_filter, _panel.wear_veil.mouse_filter, _panel.wear_veil.visible],
        [Control.MOUSE_FILTER_IGNORE, Control.MOUSE_FILTER_IGNORE, false])
    building.set_meta("condition", "")
    _panel.on_condition_changed(_sid)
    building.set_meta("condition", "badly_worn")
    _panel.on_condition_changed(_sid)
    _panel.open(_sid)
    _check("mended and worn again while away: the plaque on return", words.call(), [true, line.call("badly_worn", _sid), true])
    step.call(seen)

    # Into another place with the plaque still up: it does not follow.
    var other_sid := str(InteriorRooms.ROOMS.keys()[1])
    var other := Node2D.new()
    _world.placed_objects[other_sid] = other
    _panel.open(other_sid)
    _check("another, sound place: the plaque is gone", _panel.is_wear_showing(), false)
    other.set_meta("condition", "worn")
    _panel.open(_sid)
    _panel.open(other_sid)
    _check("another, worn place: its own plaque, its own name", words.call(), [true, line.call("worn", other_sid), true])
    step.call(seen)
    _check("each place is remembered apart", [_panel._wear_shown.get(_sid), _panel._wear_shown.get(other_sid)], ["badly_worn", "worn"])
    _panel.close()
    _world.placed_objects.erase(other_sid)
    other.free()
    _world.placed_objects.erase(_sid)
    building.free()
    _panel._wear_shown = {}
    _done()


## LLM-1400: the player zooms the room in whole steps above the fit — a
## two-finger pinch about the fingers, Ctrl+wheel about the pointer — up to
## where ZOOM_ROWS art px still show; the plain wheel still pans. A pinch is
## no tap; the zoom goes back to the fit on a new room.
func _test_room_zoom() -> void:
    _check("most: as far as ZOOM_ROWS art px show", _panel.most_scale(Vector2(1152, 480), 4), 12)
    _check("most: never below the fit", _panel.most_scale(Vector2(300, 100), 2), 2)
    _check("steps above the fit", _panel.zoomed_scale(4, 8, 2), 6)
    _check("no further in than the most", _panel.zoomed_scale(4, 8, 9), 8)
    _check("never out past the fit", _panel.zoomed_scale(4, 8, -3), 4)
    _check("pinch: fingers twice as far apart, twice the scale", _panel.pinch_scale(4, 100.0, 200.0), 8)
    _check("pinch: a little apart, no step yet", _panel.pinch_scale(4, 100.0, 110.0), 4)
    _check("pinch: past half a step, the next", _panel.pinch_scale(4, 100.0, 115.0), 5)
    _check("pinch: closer, smaller", _panel.pinch_scale(6, 120.0, 80.0), 4)
    _check("pinch: no span, as it began", _panel.pinch_scale(4, 0.0, 50.0), 4)

    _clear_people()
    _panel.close()
    var was_size := root.size
    root.size = Vector2i(1280, 720)
    _person("keeper", _pack(), _sid, {"work_structure_id": _sid})
    _panel.open(_sid)
    if root.size != Vector2i(1280, 720) or _panel._stretch != Vector2.ONE:
        root.size = was_size
        _panel.close()
        _done()
        return
    var size := Vector2(_panel.room["size"])
    var fit: int = _panel.k
    var window: Vector2 = _panel.view_for(Vector2(1280, 720) * Vector2(0.92, 0.72), size, fit) * fit
    var most: int = _panel.most_scale(window, fit)
    var shown: Vector2 = _panel.stage.custom_minimum_size
    _check("the window at the fit", shown, window)
    _check("opens at the fit", [_panel.zoom_steps, _panel._fit_k, _panel._most_k], [0, fit, most])
    _check("the room zooms past the fit", most > fit + 1, true)

    # Ctrl+wheel: a step in about the pointer.
    var wheel := InputEventMouseButton.new()
    wheel.button_index = MOUSE_BUTTON_WHEEL_UP
    wheel.pressed = true
    wheel.ctrl_pressed = true
    wheel.position = _panel.stage.custom_minimum_size * Vector2(0.3, 0.6)
    _panel._on_stage_input(wheel)
    _check("Ctrl+wheel up: a step in", [_panel.k, _panel.zoom_steps], [fit + 1, 1])
    _check("zoomed in: part of the room shows", _panel.scrolls(), true)
    _check("the window keeps its size: only the room in it grows", _panel.stage.custom_minimum_size, shown)
    _check("and shows less of the room", _panel._view, _panel.view_for(window, size, fit + 1))
    _panel._set_pan(Vector2(0, size.y))
    var top := _panel._fades[SIDE_TOP] as Control
    _check("zoomed: nothing of the room behind the title row", [_panel._clip.position.y, _panel._clip.clip_contents], [0.0, true])
    _check("its soft top edge inside the picture", [top.visible, top.position.y, top.size.y], [true, 0.0, _panel.FADE_DEPTH])
    # A step more: the room already overflows both ways, so the point under
    # the pointer stays under it.
    var focus: Vector2 = _panel.stage.custom_minimum_size * Vector2(0.3, 0.6)
    var under: Vector2 = _panel._art_at(focus)
    wheel.position = focus
    _panel._on_stage_input(wheel)
    _check("a second step", _panel.k, fit + 2)
    var still: Vector2 = _panel._art_at(focus)
    _check("the room's point under the pointer stays under it", absf(still.x - under.x) <= 1.0 and absf(still.y - under.y) <= 1.0, true)
    for i in 20:
        _panel._on_stage_input(wheel)
    _check("no further in than the most", _panel.k, most)
    _check("the most still shows ZOOM_ROWS art px", _panel._view.y >= _panel.ZOOM_ROWS, true)
    _check("the window still at its fit size", _panel.stage.custom_minimum_size, shown)

    # The plain wheel still pans.
    var pan: Vector2 = _panel._pan
    var plain := InputEventMouseButton.new()
    plain.button_index = MOUSE_BUTTON_WHEEL_UP
    plain.pressed = true
    _panel._on_stage_input(plain)
    _check("the plain wheel pans, no zoom", [_panel.k, _panel._pan != pan], [most, true])

    wheel.button_index = MOUSE_BUTTON_WHEEL_DOWN
    for i in 20:
        _panel._on_stage_input(wheel)
    _check("Ctrl+wheel down: back to the fit, no further", [_panel.k, _panel.zoom_steps], [fit, 0])
    _check("at the fit the whole room shows again", [_panel.scrolls(), _panel._view], [false, size])

    # A pinch: the first finger's press is no tap; the fingers spread, the room
    # zooms in whole steps; they close, it zooms back out.
    var clicks := []
    var on_click := func(id: String): clicks.append(id)
    _panel.person_clicked.connect(on_click)
    var on_keeper: Vector2 = (Vector2(_panel.room["keeper"]["x"], _panel.room["keeper"]["y"]) + Vector2(0, -10)) * float(fit) \
        + _panel._clip.position + _panel._scene.position
    _check("a tap on the keeper talks to them", _panel.person_at(on_keeper), "keeper")
    var origin: Vector2 = _panel.stage.global_position
    _panel._input(_touch(0, origin + on_keeper, true))
    _panel._on_stage_input(_press(on_keeper))
    _panel._input(_touch(1, origin + on_keeper + Vector2(100, 0), true))
    _check("a second finger: a pinch, the press no tap", [_panel._pinch.is_empty(), _panel._press], [false, {}])
    _panel._input(_drag(1, origin + on_keeper + Vector2(140, 0)))
    _check("spread to 1.4 times: the nearest whole step", _panel.k, mini(roundi(fit * 1.4), most))
    _panel._input(_drag(1, origin + on_keeper + Vector2(1000, 0)))
    _check("spread far: no further than the most", _panel.k, most)
    _panel._input(_drag(1, origin + on_keeper + Vector2(50, 0)))
    _check("closed: back down, no further than the fit", _panel.k, fit)
    _panel._on_stage_input(_motion(on_keeper + Vector2(30, 0)))
    _panel._input(_touch(1, origin + on_keeper + Vector2(50, 0), false))
    _check("one finger left: still the pinch", _panel._pinch.is_empty(), false)
    _panel._input(_touch(0, origin + on_keeper, false))
    var up := _press(on_keeper)
    up.pressed = false
    _panel._on_stage_input(up)
    _check("a pinch is no tap", clicks, [])
    _check("all fingers up: the pinch is over", [_panel._pinch.is_empty(), _panel._touches.is_empty()], [true, true])
    _tap_stage(on_keeper)
    _check("the next tap is a tap", clicks, ["keeper"])

    # Two fingers, one lifts, another lands: its span is not measured from
    # the first pair's, so the room zooms no more until all fingers lift.
    _panel._input(_touch(0, origin + on_keeper, true))
    _panel._input(_touch(1, origin + on_keeper + Vector2(100, 0), true))
    _panel._input(_touch(1, origin + on_keeper + Vector2(100, 0), false))
    _panel._input(_touch(2, origin + on_keeper + Vector2(300, 0), true))
    _panel._input(_drag(2, origin + on_keeper + Vector2(310, 0)))
    _check("a finger of the pinch lifted: no more zoom", _panel.k, fit)
    _panel._input(_touch(2, origin + on_keeper + Vector2(310, 0), false))
    _panel._input(_touch(0, origin + on_keeper, false))
    _check("all up: the pinch is over", _panel._pinch.is_empty(), true)

    # In a room that fits, a press dragged onto someone is no tap on them.
    _check("the room fits", _panel.scrolls(), false)
    _panel._on_stage_input(_press(on_keeper + Vector2(0, 40)))
    var move := InputEventMouseMotion.new()
    move.position = on_keeper
    _panel._on_stage_input(move)
    var let_go := _press(on_keeper)
    let_go.pressed = false
    _panel._on_stage_input(let_go)
    _check("a drag onto someone is no tap", clicks, ["keeper"])
    _check("nor a pan", _panel._pan, Vector2.ZERO)
    # Let go just off the stage's edge, short of a drag: no tap either, even
    # on someone whose figure reaches past the edge.
    var keeper: Node2D = _panel._holder("keeper")
    var stood: Vector2 = keeper.position
    keeper.position = Vector2(size.x - 2.0, stood.y)
    var edge := Vector2(_panel.stage.custom_minimum_size.x - 1.0, on_keeper.y)
    _check("past the edge is on the keeper", _panel.person_at(edge + Vector2(3, 0)), "keeper")
    _panel._on_stage_input(_press(edge))
    let_go.position = edge + Vector2(3, 0)
    _panel._on_stage_input(let_go)
    _check("let go off the stage: no tap", [clicks, _panel._press], [["keeper"], {}])
    keeper.position = stood
    _panel.person_clicked.disconnect(on_click)

    # The talk panel open, the window against the top bar (LLM-1392): zoomed
    # in, the window stays where and as big as it was, below the bar.
    var talk := Control.new()
    root.add_child(talk)
    talk.position = Vector2(160, 300)
    talk.size = Vector2(960, 420)
    _panel.set_talk_sheet(talk)
    _panel.open(_sid)
    var placing := func() -> Array:
        return [_panel._center.offset_top, _panel._center.offset_bottom, _panel.sheet.get_combined_minimum_size()]
    var at_fit: Array = placing.call()
    _check("talk panel open: the window against the top bar", _panel._center.offset_top, _panel.top_bar_height())
    _panel.zoom_to(3, Vector2.ZERO)
    _check("zoomed in: a step in", _panel.k, fit + 3)
    _check("zoomed in: the window where it was, below the bar", placing.call(), at_fit)
    _panel.zoom_to(0, Vector2.ZERO)
    _panel.talk_sheet = null
    talk.free()
    _panel._relayout()

    # The zoom stays while the window shows this room, and goes back to the
    # fit on another, or when the window opens again.
    _panel.zoom_to(2, Vector2.ZERO)
    _panel.open(_sid)
    _check("open again on the same room: the zoom stays", _panel.k, fit + 2)
    _panel.open(str(InteriorRooms.ROOMS.keys()[1]))
    _check("another room: at its fit", [_panel.zoom_steps, _panel.k], [0, _panel._fit_k])
    _panel.open(_sid)
    _panel.zoom_to(2, Vector2.ZERO)
    _panel.close()
    _panel.open(_sid)
    _check("opened again after closing: at the fit", [_panel.zoom_steps, _panel.k], [0, fit])
    _panel.close()
    _clear_people()
    root.size = was_size
    _done()


func _touch(index: int, at: Vector2, pressed: bool) -> InputEventScreenTouch:
    var e := InputEventScreenTouch.new()
    e.index = index
    e.position = at
    e.pressed = pressed
    return e


func _drag(index: int, at: Vector2) -> InputEventScreenDrag:
    var e := InputEventScreenDrag.new()
    e.index = index
    e.position = at
    return e
