extends SceneTree

## Headless harness for the town's repair work on the client (LLM-690):
## repair_games.gd (the four mini-games' rules), repair_stage.gd (pixel
## scale, object layout, play input → round signals) and repair_panel.gd (the
## title, the mended state, click matching, the layers built from a placed
## object, text tidy-up).
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/repair_panel_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The close-up art (client/assets/repair/) is drawn for the client and
## committed with it, village sprites are synthetic ImageTextures, and the
## stage's title font (Silkscreen, assets/fonts/) is committed too; it falls
## back to the default font if the file is missing.

const Games = preload("res://scripts/repair_games.gd")
const StageScript = preload("res://scripts/repair_stage.gd")
## Loaded at run time, not preloaded: repair_panel.gd names the Auth and
## Catalog autoloads, which exist only once the tree is up.
var PanelScript: GDScript = null

const TESTS := [
    "_test_title_font_is_the_shipped_pixel_font",
    "_test_game_kind",
    "_test_well_plays_a_game_a_step",
    "_test_post_is_tamped_in_upright",
    "_test_post_falls_after_three_bad_taps",
    "_test_winch_swings_wide_wound_and_calm_still",
    "_test_winch_calm_bucket_is_safe_anywhere",
    "_test_winch_knock_spills_and_empties",
    "_test_winch_roots",
    "_test_well_stage_changes_game",
    "_test_winch_is_held_by_mouse_and_key",
    "_test_well_without_pictures_plays_the_hammer",
    "_test_early_step_is_sent_again_once",
    "_test_winch_key_up_reaches_the_game",
    "_test_roofed_well_is_told_by_its_art",
    "_test_hammer_hits_the_standing_nail",
    "_test_hammer_splits_the_board",
    "_test_hammer_touch_plays_by_timing",
    "_test_crosswise_touch_aims_first",
    "_test_saw_keeps_the_beat",
    "_test_plumb_swings_through_level",
    "_test_plumb_straightens_with_the_work",
    "_test_difficulty_hardens_every_game",
    "_test_saw_binds_and_sticks",
    "_test_saw_stage_bends_the_blade",
    "_test_saw_same_however_time_arrives",
    "_test_pixel_and_object_scale",
    "_test_layers_bbox",
    "_test_title_and_sentence",
    "_test_mended_state_name",
    "_test_click_matches_offer",
    "_test_build_layers_fence_break",
    "_test_stage_round_signal",
    "_test_close_while_start_in_flight",
    "_test_retry_after_close_sends_nothing",
    "_test_old_retry_does_not_count_in_new_work",
    "_test_finish_tween_does_not_close_new_work",
    "_test_event_opens_during_probe",
    "_test_second_click_takes_over_probe",
    "_test_go_on_mending_resumes_without_start",
    "_test_state_change_without_texture_keeps_state",
    "_test_stale_step_answer_skips_new_work",
    "_test_matching_probe_calls_back_true",
    "_test_site_key",
    "_test_closeup_art_is_all_there",
    "_test_closeup_fills_the_area_at_scale_1",
    "_test_closeup_reveal_sweeps_only_the_damage",
    "_test_road_cut_and_rounds",
    "_test_panel_uses_the_closeup_else_village_sprites",
    "_test_hammer_swings_down_onto_the_nail",
    "_test_hammer_stage_split_and_bend",
    "_test_hammer_stays_between_nails",
    "_test_hammer_stage_touch_tap",
    "_test_crosswise_stage_touch_taps",
    "_test_beats_for",
    "_test_staged_strips_match_their_beats",
    "_test_staged_layers_compose",
    "_test_staged_stage_plays_a_beat",
    "_test_sign_layers_match_the_stage",
    "_test_sign_stage_draws_the_arm_at_its_angle",
    "_test_crosswise_order_and_spring",
    "_test_crosswise_nails_sit_on_the_lid",
    "_test_crosswise_show_quickens",
    "_test_ladder_tips_and_falls",
    "_test_ladder_steadied_wins_the_round",
    "_test_ladder_same_however_time_arrives",
    "_test_crosswise_stage",
    "_test_ladder_stage",
]

## Every piece tools/repair-art/build.ps1 writes, and what reads it.
const _ART_PIECES := [
    "fence-broken", "fence-mended", "well-broken", "well-mended", "shop-broken", "shop-mended",
    "crate-broken", "crate-mended", "sign-broken", "sign-mended",
    "sign-base", "sign-arm", "sign-loose", "sign-brace", "stake", "bob",
    "road-ground", "road-trunk", "road-face", "road-round", "road-brush",
    "plank", "nail", "nail-driven", "hammer",
    "log-back", "log-face", "saw", "saw-bend",
    "fence-states", "fence-between", "fence-in", "fence-out",
    "well-states", "well-between", "well-in", "well-out", "well-winch",
    "well-roofed-broken", "well-roofed-mended", "well-roofed-winch",
    "well-roofed-states", "well-roofed-between", "well-roofed-in", "well-roofed-out",
    "well-beam", "well-peg", "well-peg-driven",
    "winch-crank", "winch-cut", "winch-ground", "winch-pail", "winch-root",
    "shop-states", "shop-between", "shop-in", "shop-out",
    "crate-states", "crate-between", "crate-in", "crate-out",
]

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    PanelScript = load("res://scripts/repair_panel.gd")
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    print("\n[repair_panel_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[repair_panel_test] ALL PASS")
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


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


## Every _test_ method is listed in TESTS once, and every name has a method.
func _check_test_list() -> void:
    var methods := {}
    for m in get_method_list():
        var n: String = m["name"]
        if n.begins_with("_test_"):
            methods[n] = true
    var seen := {}
    for t in TESTS:
        _check("harness — %s is a method" % t, methods.has(t), true)
        _check("harness — %s listed once" % t, seen.has(t), false)
        seen[t] = true
    for n in methods:
        _check("harness — %s is in TESTS" % n, seen.has(n), true)


func _rng() -> RandomNumberGenerator:
    var r := RandomNumberGenerator.new()
    r.seed = 690
    return r


func _tex(w: int, h: int) -> ImageTexture:
    var img := Image.create(w, h, false, Image.FORMAT_RGBA8)
    img.fill(Color(0.5, 0.3, 0.1, 1.0))
    return ImageTexture.create_from_image(img)


## The title font ships in the repo (LLM-970): it loads as the font file, not
## the fallback, set up as a pixel font (no smoothing, no oversampling).
func _test_title_font_is_the_shipped_pixel_font() -> void:
    var f: Font = StageScript.load_title_font()
    _check("the title font is not the fallback", f != ThemeDB.fallback_font, true)
    _check("the title font is a font file", f is FontFile, true)
    if f is FontFile:
        _check("no antialiasing", (f as FontFile).antialiasing, TextServer.FONT_ANTIALIASING_NONE)
        _check("no oversampling", (f as FontFile).oversampling, 1.0)
        _check("it has the title's letters", f.has_char("M".unicode_at(0)) and f.has_char("+".unicode_at(0)) and f.has_char("5".unicode_at(0)), true)
    _done()


func _test_game_kind() -> void:
    _check("well → the well's games", Games.game_kind("well", ""), "well")
    _check("signpost → plumb", Games.game_kind("minor", "signpost"), "plumb")
    _check("road → saw", Games.game_kind("road", ""), "saw")
    _check("business → ladder", Games.game_kind("business", ""), "ladder")
    _check("fence → hammer", Games.game_kind("minor", "fence"), "hammer")
    _check("crate → crosswise", Games.game_kind("minor", "crate"), "crosswise")
    _done()


## The lid shows its order, then takes the nails in it; a wrong nail springs
## it and the same order shows again (LLM-721).
func _test_crosswise_order_and_spring() -> void:
    var g = Games.make("crosswise", _rng())
    _check("four nails at the easy end", g.count(), 4)
    var sorted: Array = g.order.duplicate()
    sorted.sort()
    _check("the order holds every nail once", sorted, [0, 1, 2, 3])
    var step: float = g.show_step()
    _check("the show opens with the first number", g.number_lit(), 0)
    _check("no strike while it shows", g.press(g.order[0]), Games.Result.NONE)
    g.update(step * g.SHOW_ON + 0.01)
    _check("it goes dark before the next", [g.showing, g.number_lit()], [true, -1])
    g.update(step * (1.0 - g.SHOW_ON))
    _check("then only the next number lights", g.number_lit(), 1)
    g.update(g.show_len())
    _check("then the numbers hide", [g.showing, g.number_lit()], [false, -1])
    var head: Vector2 = g.nail_pos(g.order[0]) - Vector2(0, g.STAND)
    _check("a tap on the first nail drives it", g.press(head), Games.Result.PROGRESS)
    _check("driven", g.driven[g.order[0]], true)
    _check("a tap on a driven nail does nothing", g.press(head), Games.Result.NONE)
    _check("a tap off every nail does nothing", g.press(Vector2(2, 2)), Games.Result.NONE)
    _check("a bare key press picks no nail", g.press(null), Games.Result.NONE)
    var before: Array = g.order.duplicate()
    _check("a wrong nail springs the lid", g.press(g.order[2]), Games.Result.FAIL)
    _check("not before the hammer lands", [g.driven.has(true), g.sprung_left], [true, 0.0])
    _check("no strike while it comes down", g.press(g.order[1]), Games.Result.NONE)
    g.update(g.SPRING_AT + 0.01)
    _check("then the nails pop out", g.driven.has(true), false)
    _check("sprung from the landing", is_equal_approx(g.sprung_left, g.SPRUNG_TIME - 0.01), true)
    _check("no strike while sprung", g.press(g.order[0]), Games.Result.NONE)
    g.update(g.SPRUNG_TIME - 0.02)
    _check("the order waits out the spring", g.showing, false)
    g.update(0.02)
    _check("the same order shows again", [g.showing, g.order == before], [true, true])
    g.update(g.show_len() + 0.01)
    for n in 3:
        _check("in order: nail %d" % n, g.press(g.order[n]), Games.Result.PROGRESS)
    _check("the last nail wins the round", g.press(g.order[3]), Games.Result.HIT)
    _check("one spring this round", g.springs, 1)
    _check("held", g.press(g.order[0]), Games.Result.NONE)
    g.release()
    _check("released: a new order, shown afresh", [g.showing, g.order == before, g.springs, g.driven.has(true)], [true, false, 0, false])
    _done()


## Every nail sits on the lid, a tap on its head picks it, and the hammer
## over it stays in the play area (or the gap above it).
func _test_crosswise_nails_sit_on_the_lid() -> void:
    for d in [0.0, 1.0]:
        var g = Games.make("crosswise", _rng(), d)
        for i in g.count():
            var p: Vector2 = g.nail_pos(i)
            var e: Vector2 = g.edge_x(p.y)
            _check("d%s nail %d: on the lid" % [d, i], p.x > e.x and p.x < e.y and p.y > g.BACK_Y and p.y < g.FRONT_Y, true)
            _check("d%s nail %d: a tap on its head picks it" % [d, i], g.nail_at(p - Vector2(0, g.STAND)), i)
            _check("d%s nail %d: the hammer clears the picture" % [d, i], p.y - 30 >= -StageScript.GAP, true)
    _done()


## The show quickens with every round done and with a fuller purse, never
## below its floor; a sprung lid shows again at the same pace.
func _test_crosswise_show_quickens() -> void:
    var easy = Games.make("crosswise", _rng(), 0.0)
    var hard = Games.make("crosswise", _rng(), 1.0)
    _check("four nails at any purse", [easy.count(), hard.count()], [4, 4])
    _check("first round, easy", easy.show_step(), Games.Crosswise.SHOW_STEP)
    _check("first round, hard", is_equal_approx(hard.show_step(), Games.Crosswise.HARD_SHOW_STEP), true)
    var before: float = easy.show_step()
    easy.set_progress(2, 5)
    _check("quicker after two rounds", is_equal_approx(easy.show_step(), before * pow(Games.Crosswise.SPEEDUP, 2)), true)
    hard.set_progress(4, 5)
    _check("never below the floor", hard.show_step(), Games.Crosswise.MIN_SHOW_STEP)
    var resumed = Games.make("crosswise", _rng(), 0.0)
    resumed.set_progress(2, 5)
    _check("a mend taken up again keeps its pace", resumed.show_step(), easy.show_step())
    var pace: float = easy.show_step()
    easy.update(easy.show_len() + 0.01)
    var wrong: int = easy.order[1]
    easy.press(wrong)
    easy.update(easy.SPRING_AT + easy.SPRUNG_TIME + 0.01)
    _check("sprung: shown again at the same pace", [easy.showing, easy.show_step()], [true, pace])
    _done()


## Left alone the ladder tips over and falls: the round's work is lost, and
## it stands again after FALL_TIME.
func _test_ladder_tips_and_falls() -> void:
    var g = Games.make("ladder", _rng())
    _check("it starts a little over", absf(g.lean), Games.Ladder.START_LEAN)
    _check("steady at the start", g.is_steady(), true)
    var events := []
    var waited := 0.0
    while events.is_empty() and waited < 10.0:
        g.update(1.0 / 60.0)
        waited += 1.0 / 60.0
        events.append_array(g.take_events())
    _check("left alone, it falls", events, [Games.Result.FAIL])
    _check("one fall", g.falls, 1)
    _check("the work is lost", g.work, 0.0)
    _check("no nudge while it is down", g.press(null), Games.Result.NONE)
    g.update(Games.Ladder.FALL_TIME + 0.02)
    _check("stood up again", [g.fallen_left, g.is_steady()], [0.0, true])
    # Off steady, no work is done.
    g.lean = (g.steady + 1.0) / 2.0
    g.lean_v = 0.0
    var w: float = g.work
    g.update(0.05)
    _check("off steady: no work", g.work, w)
    _done()


## Nudged back whenever it leans further, it stays up and the work is done;
## a tap on each half nudges it that way.
func _test_ladder_steadied_wins_the_round() -> void:
    var g = Games.make("ladder", _rng())
    var events := []
    var waited := 0.0
    while events.is_empty() and waited < 20.0:
        if absf(g.lean) > 0.15 and g.lean * g.lean_v > 0.0:
            g.press(null)
        g.update(1.0 / 60.0)
        waited += 1.0 / 60.0
        events.append_array(g.take_events())
    _check("kept steady, the work is done", events, [Games.Result.HIT])
    _check("with no fall", g.falls, 0)
    _check("held", g.press(null), Games.Result.NONE)
    g.release()
    _check("released: fresh work", [g.work, g.falls, g.holding], [0.0, 0, false])
    var v: float = g.lean_v
    g.press(Vector2(10, 20))
    _check("a tap on the left nudges it left", is_equal_approx(g.lean_v, v - Games.Ladder.NUDGE), true)
    g.press(1)
    _check("the right key nudges it right", is_equal_approx(g.lean_v, v), true)
    _done()


## One long update (a stall) ends where the same time in short frames does.
func _test_ladder_same_however_time_arrives() -> void:
    var total := 3.004
    var games: Array = []
    for frames in [1, 7, 400]:
        var g = Games.make("ladder", _rng())
        for i in frames:
            g.update(total / frames)
        games.append(g)
    var a = games[0]
    _check("it fell in that time", a.falls > 0, true)
    for i in [1, 2]:
        var b = games[i]
        _check("frames %d: same lean" % i, absf(b.lean - a.lean) < 0.000001, true)
        _check("frames %d: same falls" % i, b.falls, a.falls)
        _check("frames %d: same work" % i, absf(b.work - a.work) < 0.000001, true)
    # A long frame that wins a round with time to spare: the spare time is not
    # played into the next round.
    var w = Games.make("ladder", _rng())
    w.lean = 0.0
    w.lean_v = 0.0
    w.work = w.work_time - 0.01
    w.update(2.0)
    _check("a long frame wins the round", w.take_events(), [Games.Result.HIT])
    w.release()
    var lean0: float = w.lean
    w.update(0.0)
    _check("the next round starts where it was set up", [w.lean, w.work, w.falls], [lean0, 0.0, 0])
    var hard = Games.make("ladder", _rng(), 1.0)
    _check("hard: tips faster, narrower, more work",
        [hard.tip, hard.steady, hard.work_time], [Games.Ladder.HARD_TIP, Games.Ladder.HARD_STEADY, Games.Ladder.HARD_WORK_TIME])
    _done()


## The stage plays the lid: strokes swing the hammer onto the nail, a wrong
## nail springs it when the hammer lands, and the last nail wins the round.
func _test_crosswise_stage() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("crate")
    stage.setup("Nail the Lid Down", "crosswise", layers["broken"], layers["sound"], 5, 0, "crate")
    stage.start_game()
    var g = stage.game
    var strokes := []
    var misses := []
    var wins := []
    stage.stroke.connect(func(): strokes.append(true))
    stage.missed.connect(func(): misses.append(true))
    stage.round_won.connect(func(perfect: bool): wins.append(perfect))
    stage.press_key(g.order[0])
    _check("nothing while the order shows", strokes.size(), 0)
    stage._process(g.show_len() + 0.01)
    stage.press_key(g.order[0])
    _check("a right nail is a stroke", strokes.size(), 1)
    _check("the hammer swings at it", [stage._swing_t >= 0.0, stage._swing_slot], [true, g.order[0]])
    stage._process(StageScript.SWING_DOWN + StageScript.SWING_HOLD + StageScript.SWING_UP + 0.01)
    stage.press_key(g.order[2])
    _check("a wrong nail is a miss", misses.size(), 1)
    _check("the lid springs as the hammer lands", g.SPRING_AT, StageScript.SWING_DOWN)
    stage._process(StageScript.SWING_DOWN - 0.02)
    _check("nothing springs before the hammer lands", [stage._pops.size(), g.driven.has(true), g.sprung_left], [0, true, 0.0])
    stage._process(0.03)
    _check("it springs when it lands", stage._pops.size() > 0 and stage._pops[-1]["text"] == "Sprung!", true)
    _check("and the nails pop with it", g.driven.has(true), false)
    stage._process(g.SPRUNG_TIME + 0.01)
    stage._process(g.show_len() + 0.01)
    for n in g.count():
        stage.press_key(g.order[n])
    _check("the last nail wins the round", wins, [false])
    stage.queue_free()
    _done()


## The stage plays the ladder: a fall is a miss, and the work done wins the
## round from the stage's own frame.
func _test_ladder_stage() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("shop")
    stage.setup("Mend the Damage", "ladder", layers["broken"], layers["sound"], 12, 0, "shop")
    stage.start_game()
    var g = stage.game
    var misses := []
    var wins := []
    stage.missed.connect(func(): misses.append(true))
    stage.round_won.connect(func(perfect: bool): wins.append(perfect))
    g.lean = 0.99
    g.lean_v = 2.0
    stage._process(0.05)
    _check("a fall is a miss", misses.size(), 1)
    _check("drawn fallen over", StageScript.ladder_deg(g), g.fell_to * StageScript.LADDER_FALL_DEG)
    stage._process(Games.Ladder.FALL_TIME + 0.02)
    g.lean = 0.0
    g.lean_v = 0.0
    g.work = g.work_time - 0.005
    stage._process(0.05)
    _check("the work done wins the round, not perfect after a fall", wins, [false])
    stage.queue_free()
    _done()


## LLM-1173: each step of a well is a different game; with more steps than games (the
## engine's count is a live setting) each game takes a share.
func _test_well_plays_a_game_a_step() -> void:
    var got := []
    for done in 3:
        got.append(Games.round_kind("well", done, 3))
    _check("three steps, three games", got, ["post", "hammer", "winch"])
    got = []
    for done in 10:
        got.append(Games.round_kind("well", done, 10))
    _check("ten steps share them", got, ["post", "post", "post", "post", "hammer", "hammer", "hammer", "winch", "winch", "winch"])
    _check("past the end is the last game", Games.round_kind("well", 3, 3), "winch")
    _check("fewer steps leave out the last games", [Games.round_kind("well", 0, 1), Games.round_kind("well", 0, 2), Games.round_kind("well", 1, 2)], ["post", "post", "hammer"])
    _check("other work is one game", [Games.round_kind("saw", 0, 5), Games.round_kind("saw", 4, 5)], ["saw", "saw"])
    _done()


func _test_post_is_tamped_in_upright() -> void:
    var g = Games.make("post", _rng())
    for i in g.tamps_needed - 1:
        g.lean = 0.0
        g.still_left = 0.0
        _check("upright tamps it", g.press(null), Games.Result.PROGRESS)
    _check("a good tamp steadies it: no second tap at once", g.press(null), Games.Result.NONE)
    g.still_left = 0.0
    g.lean = g.tolerance + 1.0
    _check("leaning is a miss", g.press(null), Games.Result.MISS)
    _check("and knocks a tamp loose", g.tamps, g.tamps_needed - 2)
    for i in 2:
        g.still_left = 0.0
        g.lean = 0.0
        g.press(null)
    _check("the last tamp wins the round", g.holding, true)
    _check("not perfect after a bad tap", g.clean, false)
    _done()


func _test_post_falls_after_three_bad_taps() -> void:
    var g = Games.make("post", _rng())
    g.tamps = 2
    var got := []
    for i in 3:
        g.lean = 10.0
        got.append(g.press(null))
    _check("the third bad tap in a row fells it", got, [Games.Result.MISS, Games.Result.MISS, Games.Result.FAIL])
    _check("its tamps are lost", g.tamps, 0)
    _check("down, it takes no taps", g.press(null), Games.Result.NONE)
    g.update(g.DOWN_TIME + 0.01)
    _check("then it stands again", g.down_left, 0.0)
    # It sways through upright, each way, within its reach.
    var most := 0.0
    var crossings := 0
    var last: float = g.lean
    for i in 1200:
        g.update(1.0 / 60.0)
        most = maxf(most, absf(g.lean))
        if signf(g.lean) != signf(last):
            crossings += 1
        last = g.lean
    _check("it sways through upright", crossings > 5, true)
    _check("within its reach", most <= g.REACH_MAX + 0.01, true)
    _done()


## A winch with no roots, for the swing alone.
func _bare_winch(d := 0.0):
    var g = Games.make("winch", _rng(), d)
    g.roots.clear()
    return g


func _test_winch_swings_wide_wound_and_calm_still() -> void:
    var g = _bare_winch()
    g.swing = 2.0
    g.press(null)
    g.update(0.1)
    for i in 9:
        g.update(0.1)
    _check("wound, it climbs", absf(g.up - g.WIND) < 0.5, true)
    _check("and swings wider", absf(g.swing - (2.0 + g.GROW)) < 0.2, true)
    g.lift()
    var up: float = g.up
    for i in 20:
        g.update(0.1)
    _check("let go, it stays where it is", g.up, up)
    _check("and calms", g.swing < g.CALM + 0.3, true)
    g.press(null)
    for i in 60:
        g.update(0.1)
    _check("at the rim the round is won", [g.holding, g.take_events()], [true, [Games.Result.HIT]])
    # A stalled frame is not charged whole.
    var h = _bare_winch()
    h.press(null)
    h.update(5.0)
    _check("a stalled frame moves it no more than a short one", h.up <= h.WIND * h.MAX_STEP + 0.01, true)
    _done()


## Jeff's rule: a bucket that has calmed can wait anywhere, even right under a root, at
## any difficulty.
func _test_winch_calm_bucket_is_safe_anywhere() -> void:
    for d in [0.0, 1.0]:
        var g = Games.make("winch", _rng(), d)
        var longest: float = g.REACH_MAX + g.HARD_REACH
        _check("the longest root leaves a calm bucket room", g.HALF_W - longest - g.PAIL > g.CALM, true)
        for s in g.roots:
            g.swing = g.CALM
            g.up = s["at"]
            for i in 240:
                g.update(1.0 / 60.0)
            _check("calm beside a root: no knock", g.take_events(), [])
    _done()


func _test_winch_knock_spills_and_empties() -> void:
    var g = Games.make("winch", _rng())
    var got := []
    var below := true
    for i in g.WATER:
        var s: Dictionary = g.roots[2]
        g.stun = 0.0
        g.up = s["at"] + 3.0
        g.swing = g.WIDE
        g.phase = s["side"] * PI / 2.0
        g.held = true
        g.update(1.0 / 60.0)
        got.append_array(g.take_events())
        if i < g.WATER - 1:
            below = below and g.up < s["at"] - g.CLEAR
            _check("a knock lets go of the crank", g.held, false)
    _check("each knock spills, the last empties it", got, [Games.Result.MISS, Games.Result.MISS, Games.Result.FAIL])
    _check("it is thrown back below the root", below, true)
    _check("empty, it starts over full at the water", [g.up, g.water, g.drop_left > 0.0], [0.0, g.WATER, true])
    g.press(null)
    g.update(0.1)
    _check("it cannot be wound while it drops", g.up, 0.0)
    _done()


func _test_winch_roots() -> void:
    var r := _rng()
    var ok := true
    for i in 200:
        var g = Games.make("winch", r, i / 199.0)
        var looks := {}
        for k in g.roots.size():
            var s: Dictionary = g.roots[k]
            looks[s["look"]] = true
            var upper: bool = k >= g.ROOTS - g.TOP_ROOTS
            ok = ok and (s["look"] >= g.LOOKS) == upper
            if k >= 2:
                ok = ok and not (s["side"] == g.roots[k - 1]["side"] and s["side"] == g.roots[k - 2]["side"])
        ok = ok and looks.size() == g.ROOTS
    _check("no two roots alike, upper looks on top, never three on one side", ok, true)
    var roots := StageScript.art("winch-root")
    var frames: int = (Games.Winch.LOOKS + Games.Winch.TOP_LOOKS) * 2
    _check("the art has every look, from both sides", roots.get_size() if roots != null else Vector2.ZERO, Vector2(StageScript.WINCH_ROOT.x * frames, StageScript.WINCH_ROOT.y))
    var crank := StageScript.art("winch-crank")
    _check("and every turn of the crank", crank.get_size() if crank != null else Vector2.ZERO, Vector2(StageScript.WINCH_CRANK_SIZE.x * StageScript.WINCH_FRAMES, StageScript.WINCH_CRANK_SIZE.y))
    _done()


## A well's stage on step `done` of 3, playing.
func _well_stage(done: int, key := "well") -> Control:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers(key)
    stage.setup("Mend the Well", "well", layers["broken"], layers["sound"], 3, done, key)
    stage.start_game()
    return stage


func _test_well_stage_changes_game() -> void:
    var stage := _well_stage(0)
    _check("the first step sets the post", [stage.game_kind, stage.title], ["post", "Set the New Post"])
    _check("the wreck is cleared first", [stage._beat_queue, stage.game.still_left > 0.0], [[0] as Array[int], true])
    stage._process(StageScript.BEAT_TIME + 0.01)
    _check("then the post sways in its place", stage._beats_shown, StageScript.POST_BEAT)
    var first = stage.game
    stage.set_progress(1)
    _check("the next round is another game", stage.changes_game(), true)
    _check("the post is the next beat's piece", stage._beat_queue, [1] as Array[int])
    stage.release_round()
    _check("pegs, not nails, in a new game", [stage.game_kind, stage.game.what, stage.game != first, stage.title], ["hammer", "peg", true, "Peg the Beam"])
    stage.set_progress(2)
    stage.release_round()
    _check("then the bucket", [stage.game_kind, stage.title], ["winch", "Wind the Bucket Up"])
    _check("the well is whole while the pieces fly in", stage._well_open(), false)
    # Nothing can be wound or spilled before there is a bucket to see.
    stage.press_key()
    var phase: float = stage.game.phase
    stage._process(0.3)
    _check("held through it, nothing moves", [stage.game.held, stage.game.up, stage.game.phase, stage.game.water], [false, 0.0, phase, stage.game.WATER])
    _check("and the press holds nothing", stage._held_by, "")
    for i in 12:
        stage._process(0.25)
    _check("and cut open to wind", stage._well_open(), true)
    stage.queue_free()
    var roofed := _well_stage(1, "well-roofed")
    _check("a roofed well's roof is pegged", roofed.title, "Peg the Roof")
    roofed.queue_free()
    _done()


func _test_winch_is_held_by_mouse_and_key() -> void:
    var stage := _well_stage(2)
    var e := InputEventMouseButton.new()
    e.button_index = MOUSE_BUTTON_LEFT
    e.pressed = true
    stage._gui_input(e)
    _check("pressed, it winds", stage.game.held, true)
    e.pressed = false
    stage._gui_input(e)
    _check("let go, it stops", stage.game.held, false)
    stage.press_key()
    _check("a key winds too", stage.game.held, true)
    stage.notification(Node.NOTIFICATION_APPLICATION_FOCUS_OUT)
    _check("a window that loses focus lets go", stage.game.held, false)
    # Only what started the hold ends it.
    e.pressed = true
    stage._gui_input(e)
    stage.press_key()
    stage.lift("key")
    _check("a key let go does not end the mouse's hold", stage.game.held, true)
    e.pressed = false
    stage._gui_input(e)
    _check("the mouse does", stage.game.held, false)
    stage.press_key()
    stage._gui_input(e)
    _check("nor the mouse a key's", stage.game.held, true)
    # Put down with the key still held: its release never comes.
    stage.start_game()
    e.pressed = true
    stage._gui_input(e)
    e.pressed = false
    stage._gui_input(e)
    _check("a new game starts with nothing held", stage.game.held, false)
    stage.queue_free()
    _done()


## With no close-up there is nothing to play the well's own games on.
func _test_well_without_pictures_plays_the_hammer() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers := [{"tex": _tex(32, 32), "pos": Vector2(-16, -27)}]
    for done in 3:
        stage.setup("Mend the Well", "well", layers, layers, 3, done)
        stage.start_game()
        _check("step %d" % done, [stage.game_kind, stage.game.what, stage.title], ["hammer", "nail", "Mend the Well"])
    stage.queue_free()
    _done()


## A well's next game starts before the engine's step gap is over, so its win may come
## too soon: the step is sent again, and counts once.
func _test_early_step_is_sent_again_once() -> void:
    var sent := []
    var p := _live_panel(sent)
    p.show_offer({"object_id": "w1", "site_kind": "well", "form": "", "steps": 3, "steps_done": 0, "step_gap_ms": 4000, "bounty": 12, "chest_can_pay": true, "yours": true})
    p._on_repair_pressed()
    var first = p.stage.game
    first.holding = true
    p._on_round_won(false)
    p._on_step_response(0, 200, PackedStringArray(), JSON.stringify({"steps_done": 1, "done": false}).to_utf8_buffer())
    p._round_won_at = Time.get_ticks_msec() - p.GAME_CHANGE_MS + 200
    p._process(0.0)
    _check("the next game waits for the picture to mend", p.stage.game == first, true)
    p._round_won_at = Time.get_ticks_msec() - p.GAME_CHANGE_MS
    p._process(0.0)
    var second = p.stage.game
    _check("then starts, before the step gap is over", [second != first, p.stage.game_kind], [true, "hammer"])
    second.holding = true
    p._on_round_won(false)
    p._on_step_response(0, 429, PackedStringArray(), PackedByteArray())
    _check("refused as too soon: the round still stands", [p.stage.steps_done, p.stage.game == second], [1, true])
    p._retry_step(p._token)
    _check("sent again", sent.count("step"), 3)
    p._on_step_response(0, 200, PackedStringArray(), JSON.stringify({"steps_done": 2, "done": false}).to_utf8_buffer())
    p._retry_step(p._token)
    _check("answered, it is not sent a third time", [sent.count("step"), p.stage.steps_done], [3, 2])
    p._round_won_at = Time.get_ticks_msec() - p.GAME_CHANGE_MS
    p._process(0.0)
    var third = p.stage.game
    _check("the last game starts", p.stage.game_kind, "winch")
    p._process(0.0)
    _check("once", p.stage.game == third, true)
    _free_panel(p)
    _done()


## The key's release goes through the panel.
func _test_winch_key_up_reaches_the_game() -> void:
    var p := _live_panel([])
    p.show_offer({"object_id": "w1", "site_kind": "well", "form": "", "steps": 3, "steps_done": 2, "bounty": 12, "chest_can_pay": true, "yours": true})
    p._on_repair_pressed()
    var e := InputEventKey.new()
    e.keycode = KEY_SPACE
    e.pressed = true
    p._unhandled_input(e)
    _check("space down winds", p.stage.game.held, true)
    var enter := InputEventKey.new()
    enter.keycode = KEY_ENTER
    for down in [true, false]:
        enter.pressed = down
        p._unhandled_input(enter)
    _check("another key pressed and let go does not stop it", p.stage.game.held, true)
    e.pressed = false
    p._unhandled_input(e)
    _check("space up stops", p.stage.game.held, false)
    _free_panel(p)
    _done()


func _test_roofed_well_is_told_by_its_art() -> void:
    var w := _fake_world()
    var catalog := root.get_node("Catalog")
    for key in ["well-bucket", "well-roofed"]:
        catalog.assets["test-" + key] = {"states": [{"state": "default", "sheet": "res://assets/trees/%s.png" % key}]}
        var n := Node2D.new()
        n.set_meta("asset_id", "test-" + key)
        w.add_child(n)
        w.placed_objects[key] = n
    _check("the open well is not", PanelScript.is_roofed_well(w, "well-bucket"), false)
    _check("the roofed well is", PanelScript.is_roofed_well(w, "well-roofed"), true)
    _check("nor is anything unknown", [PanelScript.is_roofed_well(w, "gone"), PanelScript.is_roofed_well(null, "well-roofed")], [false, false])
    for key in ["well-bucket", "well-roofed"]:
        catalog.assets.erase("test-" + key)
    w.free()
    _done()


func _test_hammer_hits_the_standing_nail() -> void:
    var g = Games.make("hammer", _rng())
    _check("a tap outside the play area does nothing", g.press(Vector2(40, -20)), Games.Result.NONE)
    _check("no nail up: the board dents", [g.press(Vector2(40, 30)), g.last_kind, g.dents.size(), g.bad], [Games.Result.MISS, "dent", 1, 1])
    g.update(0.5)  # past the first wait
    _check("a nail rises", g.up >= 0, true)
    _check("it rises leaning all the way", [absi(g.lean()), g.is_true()], [g.LEAN, false])
    var slot: int = g.up
    var head: Vector2 = g.head_rect().get_center()
    _check("its head struck while it leans: it bends", [g.press(head), g.last_kind, g.up, g.bent.get("slot"), g.bad], [Games.Result.MISS, "bend", -1, slot, 2])
    _check("the bent nail is not driven", g.driven[slot], false)

    g = Games.make("hammer", _rng())
    _check("a nail comes true", _hammer_to_true(g), true)
    _check("true: upright and fully proud", [g.lean(), g.height()], [0, float(g.STAND)])
    slot = g.up
    var far := Vector2(g.slot_x(slot) + 12, g.BOARD_Y - 4)
    _check("a tap beside the nail dents the board", [g.press(far), g.last_kind, g.up], [Games.Result.MISS, "dent", slot])
    var shank := Vector2(g.slot_x(slot), g.BOARD_Y - 2)
    _check("a glancing blow on its shank bends it", [g.press(shank), g.last_kind], [Games.Result.MISS, "bend"])
    _check("a nail comes true again", _hammer_to_true(g), true)
    slot = g.up
    _check("its head struck true: driven", g.press(g.head_rect().get_center()), Games.Result.PROGRESS)
    _check("driven, no nail stands, the row of bad strikes is reset", [g.driven[slot], g.up, g.nails, g.bad], [true, -1, 1, 0])
    while g.nails < g.nails_needed - 1:
        _hammer_to_true(g)
        _check("the next nail drives", g.press(null), Games.Result.PROGRESS)
    _hammer_to_true(g)
    _check("the last nail wins the round", [g.press(g.head_rect().get_center()), g.holding], [Games.Result.HIT, true])
    _check("a round with bad strikes is not clean", g.clean, false)
    _check("held: nothing counts", g.press(Vector2(40, 30)), Games.Result.NONE)
    g.release()
    _check("released: a fresh board", [g.up, g.nails, g.bad, g.clean, g.driven.has(true), g.dents.size()], [-1, 0, 0, true, false, 0])

    # A nail let stand sinks back: that costs time only.
    g.update(g.GAP_TIME + 0.01)
    _check("the next nail rises", g.up >= 0, true)
    g.update(g.up_time + 0.01)
    _check("it sinks untapped", [g.up, g.bad], [-1, 0])
    _done()


## LLM-786: three bad strikes in a row split the board — the round starts
## over and the hammer is held; a good strike between resets the row.
func _test_hammer_splits_the_board() -> void:
    var g = Games.make("hammer", _rng())
    _hammer_to_true(g)
    g.press(null)
    var slot: int = g.last_slot
    _check("dent", g.press(Vector2(20, 40)), Games.Result.MISS)
    _check("dent again", g.press(Vector2(20, 40)), Games.Result.MISS)
    _hammer_to_true(g)
    _check("a good strike between", g.press(null), Games.Result.PROGRESS)
    _check("the row starts again", g.press(Vector2(20, 40)), Games.Result.MISS)
    _check("still not split", g.press(Vector2(20, 40)), Games.Result.MISS)
    _check("the third in a row splits it", g.press(Vector2(20, 40)), Games.Result.FAIL)
    _check("the round starts over, held", [g.nails, g.bad, g.up, g.split_left], [0, 0, -1, g.SPLIT_TIME])
    _check("its nails are out, and kept for the stage to show", [g.driven.has(true), g.popped.size(), g.popped.has(slot)], [false, 2, true])
    _check("held: a strike does nothing", g.press(null), Games.Result.NONE)
    g.update(g.SPLIT_TIME + 0.01)
    _check("set right: dents gone", [g.split_left, g.dents.size()], [0.0, 0])
    _check("and it goes on", _hammer_to_true(g), true)

    # A release mid-split (the round reset under it) leaves nothing behind.
    g = Games.make("hammer", _rng())
    _hammer_to_true(g)
    g.press(Vector2(g.slot_x(g.up), g.BOARD_Y - 2))  # a bend
    for i in 2:
        g.press(Vector2(20, 40))
    _check("split", [g.split_left > 0.0, g.bent.is_empty()], [true, false])
    g.release()
    _check("released mid-split: all clear", [g.split_left, g.split_at, g.bent.is_empty(), g.popped.size(), g.last_kind, g.last_slot], [0.0, -1.0, true, 0, "", -1])
    _check("and it plays at once", _hammer_to_true(g), true)
    _check("a strike counts", g.press(null), Games.Result.PROGRESS)
    _done()


## LLM-1394: on a touch screen a tap in the play area with a nail up plays the
## hammer by timing alone, the same as a key press: true drives, leaning bends,
## no nail dents (where the finger struck). Aimed, the same tap dents.
func _test_hammer_touch_plays_by_timing() -> void:
    var key = Games.make("hammer", _rng())
    var touch = Games.make("hammer", _rng())
    var far := Vector2(4, 50)  # in the play area, far off every nail
    _check("no nail up: the tap keeps its point", touch.touch_pos(far), far)
    _check("no nail up: it dents, as a key does",
        [touch.press(touch.touch_pos(far)), touch.last_kind, touch.bad],
        [key.press(null), key.last_kind, key.bad])
    _check("the dent lands where the finger struck", touch.last_x, float(touch.BOARD_X + 2))
    key.update(0.5)
    touch.update(0.5)
    _check("the same nail rises in both", [touch.up >= 0, touch.up], [true, key.up])
    _check("a nail up: a tap in the play area is a bare strike", touch.touch_pos(far), null)
    _check("a tap above the play area still does nothing", touch.press(touch.touch_pos(Vector2(40, -20))), Games.Result.NONE)
    _check("leaning: it bends, as under a key",
        [touch.press(touch.touch_pos(far)), touch.last_kind, touch.bad],
        [key.press(null), key.last_kind, key.bad])
    _hammer_to_true(key)
    _hammer_to_true(touch)
    var slot: int = touch.up
    _check("the same nail stands true in both", [touch.is_true(), slot], [true, key.up])
    _check("true: a tap far off the head drives it, as a key does",
        [touch.press(touch.touch_pos(far)), key.press(null), touch.driven[slot], key.driven[slot], touch.bad],
        [Games.Result.PROGRESS, Games.Result.PROGRESS, true, true, 0])
    var aimed = Games.make("hammer", _rng())
    _hammer_to_true(aimed)
    _check("aimed (a mouse), the same tap dents", [aimed.press(far), aimed.last_kind], [Games.Result.MISS, "dent"])
    _check("other games keep the point", Games.make("saw", _rng()).touch_pos(far), far)
    _done()


## LLM-1399: on a touch screen a tap on the lid's nail only aims the hammer; a
## second tap on that same nail strikes it. A wrong nail tapped once costs
## nothing, and the aim moves to the nail tapped next.
func _test_crosswise_touch_aims_first() -> void:
    var g = Games.make("crosswise", _rng())
    g.aims = true
    var head := func(i: int) -> Vector2: return g.nail_pos(i) - Vector2(0, g.STAND)
    _check("while the order shows a tap does not aim", [g.touch_pos(head.call(g.order[0])), g.aimed], [-1, -1])
    _check("the show's prompt", g.prompt(), g.hint())
    g.update(g.show_len() + 0.01)
    _check("then the prompt asks for an aim", g.prompt(), "Tap a nail to aim the hammer at it")
    _check("a tap on a wrong nail only aims at it", [g.touch_pos(head.call(g.order[1])), g.aimed], [-1, g.order[1]])
    _check("which strikes nothing", [g.press(-1), g.springs, g.driven.has(true)], [Games.Result.NONE, 0, false])
    _check("and the prompt asks for the second tap", g.prompt(), "Tap the nail again to drive it")
    _check("a tap on the right nail moves the aim", [g.touch_pos(head.call(g.order[0])), g.aimed], [-1, g.order[0]])
    _check("a tap off every nail keeps the aim", [g.touch_pos(Vector2(2, 2)), g.aimed], [-1, g.order[0]])
    _check("a second tap on it strikes it", g.touch_pos(head.call(g.order[0])), g.order[0])
    _check("and drives it, the aim spent", [g.press(g.order[0]), g.driven[g.order[0]], g.aimed], [Games.Result.PROGRESS, true, -1])
    _check("a tap on a driven nail does not aim", [g.touch_pos(head.call(g.order[0])), g.aimed], [-1, -1])
    g.touch_pos(head.call(g.order[2]))
    _check("a wrong nail struck on purpose still springs the lid", g.press(g.touch_pos(head.call(g.order[2]))), Games.Result.FAIL)
    _check("while it springs a tap does not aim", [g.touch_pos(head.call(g.order[1])), g.aimed], [-1, -1])
    var waited := 0.0
    while (g.spring_in > 0.0 or g.sprung_left > 0.0 or g.showing) and waited < 10.0:
        g.update(0.05)
        waited += 0.05
    g.touch_pos(head.call(g.order[1]))
    _check("shown again, it aims", g.aimed, g.order[1])
    g.release()
    _check("released: no aim", g.aimed, -1)
    # A key strike (a phone with a keyboard) spends the aim too.
    g.update(g.show_len() + 0.01)
    g.touch_pos(head.call(g.order[1]))
    _check("aimed, then the right nail by key: driven, the aim spent", [g.press(g.order[0]), g.driven[g.order[0]], g.aimed], [Games.Result.PROGRESS, true, -1])
    g.touch_pos(head.call(g.order[1]))
    _check("aimed, then a wrong nail by key: it springs, the aim spent", [g.press(g.order[2]), g.aimed], [Games.Result.FAIL, -1])
    waited = 0.0
    while (g.spring_in > 0.0 or g.sprung_left > 0.0 or g.showing) and waited < 10.0:
        g.update(0.05)
        waited += 0.05
    _check("the replay starts with no aim", [g.showing, g.sprung_left, g.aimed], [false, 0.0, -1])
    g.release()
    g.aims = false
    g.update(g.show_len() + 0.01)
    _check("without touch the prompt is the hint", g.prompt(), g.hint())
    _done()


## Run a hammer game until a nail stands true (at most `limit` seconds); true
## when one does.
func _hammer_to_true(g, limit := 5.0) -> bool:
    var waited := 0.0
    while not g.is_true() and waited < limit:
        g.update(0.01)
        waited += 0.01
    return g.is_true()




## Run a plumb game until its arm is level (at most `limit` seconds); true when
## it got there.
func _plumb_to_level(g, limit := 10.0) -> bool:
    var waited := 0.0
    while not g.is_level() and waited < limit:
        g.update(0.005)
        waited += 0.005
    return g.is_level()


## How long the arm stays level as it swings through, seconds.
func _plumb_level_window(g) -> float:
    _plumb_to_level(g)
    var level := 0.0
    while g.is_level():
        g.update(0.002)
        level += 0.002
    return level


## The arm starts at its full sag, swings up past level and back, and a press
## counts only near level; a hit holds it level.
func _test_plumb_swings_through_level() -> void:
    var g = Games.make("plumb", _rng())
    g.set_progress(0, 5)
    _check("starts at the full sag", g.angle, Games.Plumb.SAG)
    _check("sagging: a miss", g.press(null), Games.Result.MISS)
    _check("a miss does not hold", g.holding, false)
    var lo := INF
    var hi := -INF
    for i in 1200:
        g.update(0.01)
        lo = minf(lo, g.angle)
        hi = maxf(hi, g.angle)
    _check("it swings up past level, OVER at most", lo > -Games.Plumb.OVER - 0.01 and lo < -Games.Plumb.OVER + 0.1, true)
    _check("and back down to the sag", hi > Games.Plumb.SAG - 0.1, true)
    # It crosses level at about `speed` degrees a second, so the window is
    # about 2 * tolerance / speed long.
    var window := _plumb_level_window(g)
    var want: float = 2.0 * g.tolerance / g.speed
    _check("the level window is about 2 * tolerance / speed (%.3f s vs %.3f s)" % [window, want],
        absf(window - want) < want * 0.25, true)

    var h = Games.make("plumb", _rng())
    h.set_progress(0, 5)
    _check("the arm comes level", _plumb_to_level(h), true)
    _check("level: a hit", h.press(null), Games.Result.HIT)
    _check("a hit holds", h.holding, true)
    _check("held level", h.angle, 0.0)
    h.update(1.0)
    _check("held: the arm stays level", h.angle, 0.0)
    _check("held: input ignored", h.press(null), Games.Result.NONE)
    _done()


## Each round's swing reaches down a shorter sag, and a reload partway through
## resumes at the sag left.
func _test_plumb_straightens_with_the_work() -> void:
    var sag: float = Games.Plumb.SAG
    var g = Games.make("plumb", _rng())
    g.set_progress(0, 5)
    _plumb_to_level(g)
    g.press(null)
    g.set_progress(1, 5)
    _check("the sag shrinks a fifth", is_equal_approx(g.sag, sag * 0.8), true)
    _check("held level through the step", g.angle, 0.0)
    g.release()
    _check("picks up from level", absf(g.angle) < 0.001, true)
    var hi := -INF
    for i in 1200:
        g.update(0.01)
        hi = maxf(hi, g.angle)
    _check("swings down to the new sag, no further", hi > sag * 0.8 - 0.1 and hi < sag * 0.8 + 0.01, true)
    var r = Games.make("plumb", _rng())
    r.set_progress(3, 5)
    _check("a reload resumes at the sag left", is_equal_approx(r.angle, sag * 0.4), true)
    # The window to stop it level stays the same as the swing shortens.
    var early = Games.make("plumb", _rng())
    early.set_progress(0, 5)
    var late = Games.make("plumb", _rng())
    late.set_progress(4, 5)
    var we := _plumb_level_window(early)
    var wl := _plumb_level_window(late)
    _check("the last round's level window matches the first (%.3f s vs %.3f s)" % [wl, we], absf(wl - we) < we * 0.15, true)
    _done()


## Difficulty 0 plays as before; 1 plays every game at its hardest; past 1 is
## clamped.
func _test_difficulty_hardens_every_game() -> void:
    var t0 = Games.make("post", _rng(), 0.0)
    var t1 = Games.make("post", _rng(), 1.0)
    _check("post easy: speed, upright, tamps", [t0.speed, t0.tolerance, t0.tamps_needed], [Games.Post.SPEED, Games.Post.TOLERANCE, Games.Post.TAMPS])
    _check("post hard: speed, upright, tamps", [t1.speed, t1.tolerance, t1.tamps_needed], [Games.Post.HARD_SPEED, Games.Post.HARD_TOLERANCE, Games.Post.HARD_TAMPS])
    _check("past 1 is clamped", Games.make("post", _rng(), 5.0).speed, Games.Post.HARD_SPEED)
    var w0 = Games.make("winch", _rng(), 0.0)
    var w1 = Games.make("winch", _rng(), 1.0)
    _check("winch easy: swing grows, dies", [w0.grow, w0.settle, w0.longer], [Games.Winch.GROW, Games.Winch.SETTLE, 0.0])
    _check("winch hard: swing grows, dies, roots", [w1.grow, w1.settle, w1.longer], [Games.Winch.HARD_GROW, Games.Winch.HARD_SETTLE, Games.Winch.HARD_REACH])

    var h0 = Games.make("hammer", _rng(), 0.0)
    var h1 = Games.make("hammer", _rng(), 1.0)
    _check("hammer easy: nails, true, slack", [h0.nails_needed, h0.true_time, h0.head_slack], [Games.Hammer.NAILS, Games.Hammer.TRUE_TIME, Games.Hammer.HEAD_SLACK])
    _check("hammer hard: nails, true, slack", [h1.nails_needed, h1.true_time, h1.head_slack], [Games.Hammer.HARD_NAILS, Games.Hammer.HARD_TRUE_TIME, Games.Hammer.HARD_HEAD_SLACK])
    # A tap 2 px past the head's edge: inside the easy slack, outside the hard.
    for g in [h0, h1]:
        _hammer_to_true(g)
    var off0: Vector2 = h0.head_rect().position + Vector2(-2, 1)
    var off1: Vector2 = h1.head_rect().position + Vector2(-2, 1)
    _check("hammer easy: a near tap drives it", h0.press(off0), Games.Result.PROGRESS)
    _check("hammer hard: a near tap misses", h1.press(off1), Games.Result.MISS)
    _hammer_to_true(h1)
    var stood := 0.0
    while h1.is_true():
        h1.update(0.005)
        stood += 0.005
    _check("hammer hard: true only a moment", stood < Games.Hammer.TRUE_TIME * 0.5, true)

    var p0 = Games.make("plumb", _rng(), 0.0)
    var p1 = Games.make("plumb", _rng(), 1.0)
    _check("plumb easy: speed", p0.speed, Games.Plumb.SPEED)
    _check("plumb hard: tolerance", p1.tolerance, Games.Plumb.HARD_TOLERANCE)
    p0.set_progress(0, 5)
    p1.set_progress(0, 5)
    _check("plumb hard: a shorter level window", _plumb_level_window(p1) < _plumb_level_window(p0) * 0.5, true)

    _check("saw easy: strokes", Games.make("saw", _rng(), 0.0).strokes_needed, Games.Saw.STROKES)
    _check("saw hard: strokes", Games.make("saw", _rng(), 1.0).strokes_needed, Games.Saw.HARD_STROKES)
    var s0 = Games.make("saw", _rng(), 0.0)
    var s1 = Games.make("saw", _rng(), 1.0)
    _check("saw hard: a faster stroke", [s0.period, s1.period], [Games.Saw.PERIOD, Games.Saw.HARD_PERIOD])
    _check("saw hard: a narrower window", [s0.window, s1.window], [Games.Saw.WINDOW, Games.Saw.HARD_WINDOW])
    _check("saw easy still has a real window", s0.window < s0.period / 4.0, true)
    _done()




func _test_pixel_and_object_scale() -> void:
    _check("fits the narrow side", StageScript.pixel_scale_for(Vector2(800, 400), Vector2(192, 160)), 2)
    _check("at least 1", StageScript.pixel_scale_for(Vector2(100, 100), Vector2(192, 160)), 1)
    _check("at most the cap", StageScript.pixel_scale_for(Vector2(9000, 9000), Vector2(192, 160)), StageScript.MAX_PIXEL_SCALE)
    _check("a small fence draws at 3", StageScript.object_scale_for(Vector2(48, 16), Vector2(176, 112)), 3)
    _check("a building draws at 1", StageScript.object_scale_for(Vector2(160, 150), Vector2(176, 112)), 1)
    _check("a well draws at 2", StageScript.object_scale_for(Vector2(48, 48), Vector2(176, 112)), 2)
    _done()


func _test_layers_bbox() -> void:
    var layers := [
        {"tex": _tex(16, 16), "pos": Vector2(-24, -14)},
        {"tex": _tex(16, 16), "pos": Vector2(-8, -14)},
        {"tex": _tex(16, 16), "pos": Vector2(8, -14)},
    ]
    _check("three fence cells span 48 x 16", StageScript.layers_bbox(layers), Rect2(-24, -14, 48, 16))
    _check("no layers: empty", StageScript.layers_bbox([]), Rect2())
    _done()


func _test_title_and_sentence() -> void:
    _check("fence title", PanelScript.title_for("minor", "fence"), "Mend the Fence")
    _check("road title", PanelScript.title_for("road", ""), "Clear the Road")
    _check("refusal gets a capital and a stop", PanelScript._sentence("someone is already mending it"), "Someone is already mending it.")
    _check("kept as is", PanelScript._sentence("The chest is empty."), "The chest is empty.")
    _check("one coin", PanelScript._coins(1), "1 coin")
    _done()


func _test_mended_state_name() -> void:
    var fence := [
        {"state": "h", "tags": ["fence-h"]},
        {"state": "h-broken-1", "tags": ["minor-of-h", "minor-form-fence"]},
        {"state": "h-broken-1-l", "tags": ["minor-of-h"]},
    ]
    _check("site mends to h", PanelScript.mended_state_name(fence, "h-broken-1", "minor"), "h")
    _check("edge mends to h", PanelScript.mended_state_name(fence, "h-broken-1-l", "minor"), "h")
    _check("a sound piece: nothing", PanelScript.mended_state_name(fence, "h", "minor"), "")
    var well := [
        {"state": "default", "tags": []},
        {"state": "damaged", "tags": ["damaged"]},
    ]
    _check("a well mends to its sound state", PanelScript.mended_state_name(well, "damaged", "well"), "default")
    _check("a business has no mended state", PanelScript.mended_state_name(well, "damaged", "business"), "")
    _done()


func _fake_world() -> Node2D:
    var s := GDScript.new()
    s.source_code = "extends Node2D\nvar placed_objects := {}\n"
    s.reload()
    var w := Node2D.new()
    w.set_script(s)
    return w


func _placed(w: Node2D, id: String, asset_id: String, pos: Vector2, state: String = "h") -> Node2D:
    var n := Node2D.new()
    n.set_meta("object_id", id)
    n.set_meta("asset_id", asset_id)
    n.set_meta("current_state", state)
    n.position = pos
    var sp := Sprite2D.new()
    sp.texture = _tex(16, 16)
    sp.centered = false
    sp.scale = Vector2(2, 2)
    sp.position = Vector2(-16 * 2 * 0.5, -16 * 2 * 0.85)
    n.add_child(sp)
    w.placed_objects[id] = n
    w.add_child(n)
    return n


func _test_click_matches_offer() -> void:
    var w := _fake_world()
    _placed(w, "mid", "fence", Vector2(100, 100))
    _placed(w, "left", "fence", Vector2(68, 100))
    _placed(w, "far", "fence", Vector2(300, 100))
    _placed(w, "crate", "crate", Vector2(110, 100))
    var debris := _placed(w, "debris", "debris", Vector2(0, 0))
    debris.set_meta("attached_to", "mid")
    _placed(w, "diag", "fence", Vector2(132, 132))
    _placed(w, "crate2", "crate", Vector2(142, 100))
    var fence_offer := {"object_id": "mid", "site_kind": "minor", "form": "fence"}
    _check("the site itself", PanelScript.click_matches_offer(w, "mid", fence_offer), true)
    _check("the neighbour of the break", PanelScript.click_matches_offer(w, "left", fence_offer), true)
    _check("an overlay on the site", PanelScript.click_matches_offer(w, "debris", fence_offer), true)
    _check("a fence far along the run", PanelScript.click_matches_offer(w, "far", fence_offer), false)
    _check("a fence diagonal to the break", PanelScript.click_matches_offer(w, "diag", fence_offer), false)
    _check("another asset nearby", PanelScript.click_matches_offer(w, "crate", fence_offer), false)
    _check("no offer", PanelScript.click_matches_offer(w, "mid", {}), false)
    # The arrival thought opens the panel only for its own walk's target
    # (walked_to on the frame, main.gd _on_repair_offered, LLM-793): a walk to
    # open ground names none, and a walk to the stall beside the crate is not
    # a walk to the crate.
    _check("a walk to open ground", PanelScript.click_matches_offer(w, "", fence_offer), false)
    _placed(w, "stall", "stall", Vector2(120, 80))
    var crate_by_stall := {"object_id": "crate", "site_kind": "minor", "form": "crate"}
    _check("a walk to the stall beside the crate", PanelScript.click_matches_offer(w, "stall", crate_by_stall), false)
    _check("a walk to the crate", PanelScript.click_matches_offer(w, "crate", crate_by_stall), true)
    # Neighbour matching is for a fence break only: a crate's twin beside it
    # is other work.
    var crate_offer := {"object_id": "crate", "site_kind": "minor", "form": "crate"}
    _check("a same-asset crate beside a crate", PanelScript.click_matches_offer(w, "crate2", crate_offer), false)
    w.free()
    _done()


# --- the panel's async transitions (LLM-690 review) -------------------------

## A live panel in the tree, its requests recorded instead of sent.
func _live_panel(sent: Array) -> CanvasLayer:
    var p: CanvasLayer = PanelScript.new()
    root.add_child(p)
    p.world = _fake_world()
    p.send_hook = func(route: String): sent.append(route)
    return p


func _body(d: Dictionary) -> PackedByteArray:
    return JSON.stringify(d).to_utf8_buffer()


const _OFFER := {"object_id": "mid", "site_kind": "minor", "form": "fence", "fact": "A rail is down",
    "bounty": 3, "chest_can_pay": true, "steps": 3, "step_gap_ms": 0, "steps_done": 0}


func _started(p: CanvasLayer, steps_done: int = 0) -> void:
    var o := _OFFER.duplicate()
    o["yours"] = true
    o["steps_done"] = steps_done
    p._on_start_response(0, 200, PackedStringArray(), _body({"repair": o}))


func _free_panel(p: CanvasLayer) -> void:
    p.world.free()
    p.free()


func _test_close_while_start_in_flight() -> void:
    var sent := []
    var p := _live_panel(sent)
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _check("start sent", sent, ["start"])
    p.close()
    _started(p)
    _check("a late start answer does not reopen play", p.phase, p.Phase.CLOSED)
    _check("the panel stays hidden", p.visible, false)
    _free_panel(p)
    _done()


func _test_retry_after_close_sends_nothing() -> void:
    var sent := []
    var p := _live_panel(sent)
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p)
    _check("playing", p.phase, p.Phase.PLAYING)
    p._on_round_won(false)
    _check("one step sent", sent.count("step"), 1)
    p._on_step_response(0, 429, PackedStringArray(), PackedByteArray())
    var token: int = p._token
    p.close()
    p._retry_step(token)
    _check("the retry after close sends nothing", sent.count("step"), 1)
    _free_panel(p)
    _done()


func _test_old_retry_does_not_count_in_new_work() -> void:
    var sent := []
    var p := _live_panel(sent)
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p)
    p._on_round_won(false)
    p._on_step_response(0, 429, PackedStringArray(), PackedByteArray())
    var old: int = p._token
    p.close()
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p)
    p._retry_step(old)
    _check("an old retry sends nothing in the new work", sent.count("step"), 1)
    p._retry_step(p._token)
    _check("even this work's retry needs a won round", sent.count("step"), 1)
    p._on_round_won(false)
    p._on_round_won(false)
    _check("one step per won round", sent.count("step"), 2)
    _free_panel(p)
    _done()


func _test_finish_tween_does_not_close_new_work() -> void:
    var sent := []
    var p := _live_panel(sent)
    var paid := []
    p.earned.connect(func(n: int): paid.append(n))
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p, 2)
    p._on_round_won(false)
    p._on_step_response(0, 200, PackedStringArray(), _body({"steps_done": 3, "steps": 3, "done": true, "landed": true, "paid": 3}))
    _check("finishing", p.phase, p.Phase.FINISHING)
    var old: int = p._token
    p.close()
    var other := _OFFER.duplicate()
    other["object_id"] = "other"
    p.show_offer(other)
    p._end_after_pay(3, old)
    _check("the old finish leaves the new offer open", p.phase, p.Phase.OFFER)
    _check("and pays nothing twice", paid.size(), 0)
    _free_panel(p)
    _done()


func _test_event_opens_during_probe() -> void:
    for answer in [{"repair": null}, {"repair": _OFFER}]:
        var sent := []
        var p := _live_panel(sent)
        var calls := []
        p.probe_click("mid", func(opened: bool): calls.append(opened))
        _check("probe sent", sent, ["offer"])
        p.show_offer(_OFFER)  # the arrival thought lands first
        p._on_offer_response(0, 200, PackedStringArray(), _body(answer))
        _check("the probe's answer does not walk (%s)" % str(answer["repair"] != null), calls.size(), 0)
        _check("the panel stays open", p.is_open(), true)
        _free_panel(p)
    _done()


func _test_second_click_takes_over_probe() -> void:
    var sent := []
    var p := _live_panel(sent)
    var first := []
    var second := []
    p.probe_click("a", func(opened: bool): first.append(opened))
    p.probe_click("b", func(opened: bool): second.append(opened))
    _check("one request for both clicks", sent, ["offer"])
    p._on_offer_response(0, 200, PackedStringArray(), _body({"repair": null}))
    _check("the first click never acts", first.size(), 0)
    _check("the latest click gets the answer", second, [false])
    _free_panel(p)
    _done()


func _test_go_on_mending_resumes_without_start() -> void:
    var sent := []
    var p := _live_panel(sent)
    var o := _OFFER.duplicate()
    o["yours"] = true
    o["steps_done"] = 2
    p.show_offer(o)
    p._on_repair_pressed()
    _check("no second start for work under way", sent.count("start"), 0)
    _check("playing on", p.phase, p.Phase.PLAYING)
    _check("from where it was", p.stage.steps_done, 2)
    _free_panel(p)
    _done()


func _test_state_change_without_texture_keeps_state() -> void:
    var catalog := root.get_node("Catalog")
    catalog.assets["ghost"] = {"states": [{"state": "broken", "sheet": "/nowhere.png", "src_x": 0, "src_y": 0, "src_w": 16, "src_h": 16}]}
    var w := _fake_world()
    var n := _placed(w, "obj", "ghost", Vector2.ZERO, "sound")
    var ec = load("res://scripts/event_client.gd").new()
    ec.world = w
    ec._on_object_state_changed({"id": "obj", "state": "broken"})
    _check("the server's state is kept though it cannot be drawn", n.get_meta("current_state"), "broken")
    catalog.assets.erase("ghost")
    ec.free()
    w.free()
    _done()


func _test_build_layers_fence_break() -> void:
    var w := _fake_world()
    _placed(w, "mid", "fence", Vector2(100, 100), "h-broken-1")
    _placed(w, "left", "fence", Vector2(68, 100), "h-broken-1-l")
    _placed(w, "right", "fence", Vector2(132, 100), "h-broken-1-r")
    _placed(w, "far", "fence", Vector2(300, 100))
    var offer := {"object_id": "mid", "site_kind": "minor", "form": "fence"}
    var layers: Dictionary = PanelScript.build_layers(w, offer)
    _check("three broken cells (site + both edges)", layers["broken"].size(), 3)
    _check("three mended cells", layers["sound"].size(), 3)
    _check("the broken run spans 48 art px", StageScript.layers_bbox(layers["broken"]).size, Vector2(48, 16))
    # A road obstacle has no mended form: it is cut away.
    var road: Dictionary = PanelScript.build_layers(w, {"object_id": "far", "site_kind": "road"})
    _check("road: one broken layer", road["broken"].size(), 1)
    _check("road: nothing mended", road["sound"].size(), 0)
    _check("unknown site: nothing", PanelScript.build_layers(w, {"object_id": "nope"})["broken"].size(), 0)
    w.free()
    _done()


func _test_stage_round_signal() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var broken := [{"tex": _tex(32, 32), "pos": Vector2(-16, -27)}]
    var sound := [{"tex": _tex(32, 32), "pos": Vector2(-16, -27)}]
    stage.setup("Straighten the Signpost", "plumb", broken, sound, 3, 1)
    _check("the stage takes room", stage.custom_minimum_size.x > 0.0 and stage.custom_minimum_size.y > 0.0, true)
    _check("a whole pixel scale", stage.k >= 1, true)
    var wins := []
    stage.round_won.connect(func(perfect: bool): wins.append(perfect))
    stage.press_key()
    _check("no game yet: nothing", wins.size(), 0)
    stage.start_game()
    var g = stage.game
    g.angle = 0.0
    stage.press_key()
    _check("a won round signals once", wins.size(), 1)
    _check("dead centre is perfect", wins[0] if wins.size() > 0 else false, true)
    stage.set_progress(2)
    _check("progress taken", stage.steps_done, 2)
    stage.set_progress(9)
    _check("progress clamps to the steps", stage.steps_done, 3)
    stage.queue_free()
    _done()


func _test_stale_step_answer_skips_new_work() -> void:
    var sent := []
    var p := _live_panel(sent)
    var paid := []
    p.earned.connect(func(n: int): paid.append(n))
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p, 2)
    p._on_round_won(false)
    _check("work A's step out", sent.count("step"), 1)
    p.close()
    p.show_offer(_OFFER)
    p._on_repair_pressed()
    _started(p, 0)
    p._on_round_won(false)
    _check("work B's step waits on A's request", sent.count("step"), 1)
    # A's answer — the last step, paid — lands while B's round is won.
    p._on_step_response(0, 200, PackedStringArray(), _body({"steps_done": 3, "steps": 3, "done": true, "landed": true, "paid": 3}))
    _check("A's answer does not finish B", p.phase, p.Phase.PLAYING)
    _check("nor move B on", p.stage.steps_done, 0)
    _check("B's own step goes out", sent.count("step"), 2)
    p._on_step_response(0, 200, PackedStringArray(), _body({"steps_done": 1, "steps": 3, "done": false}))
    _check("B's own answer counts", p.stage.steps_done, 1)
    _check("nothing paid", paid.size(), 0)
    _free_panel(p)
    _done()


func _test_matching_probe_calls_back_true() -> void:
    var sent := []
    var p := _live_panel(sent)
    _placed(p.world, "mid", "fence", Vector2(100, 100))
    var calls := []
    p.probe_click("mid", func(opened: bool): calls.append(opened))
    p._on_offer_response(0, 200, PackedStringArray(), _body({"repair": _OFFER}))
    _check("the latest click hears the panel opened, once", calls, [true])
    _check("the panel is open", p.is_open(), true)
    _free_panel(p)
    _done()


func _test_site_key() -> void:
    _check("a fence break", StageScript.site_key("minor", "fence"), "fence")
    _check("a crate lid", StageScript.site_key("minor", "crate"), "crate")
    _check("a signpost", StageScript.site_key("minor", "signpost"), "sign")
    _check("a well", StageScript.site_key("well", ""), "well")
    _check("the roofed well", StageScript.site_key("well", "", true), "well-roofed")
    _check("a business", StageScript.site_key("business", ""), "shop")
    _check("a road", StageScript.site_key("road", ""), "road")
    _check("the form wins over the kind", StageScript.site_key("well", "fence"), "fence")
    _check("anything else has none", StageScript.site_key("minor", "barrow"), "")
    _done()


## The art is committed with the client, so every piece is there — CI too.
func _test_closeup_art_is_all_there() -> void:
    for piece in _ART_PIECES:
        _check("piece %s loads" % piece, StageScript.art(piece) != null, true)
    for key in ["fence", "well", "well-roofed", "shop", "crate", "sign"]:
        var b := StageScript.art(key + "-broken")
        var m := StageScript.art(key + "-mended")
        if b == null or m == null:
            continue
        _check("%s pictures are 176 wide" % key, b.get_size().x, 176.0)
        _check("%s broken and mended match in size" % key, b.get_size(), m.get_size())
    var hammer := StageScript.art("hammer")
    _check("the hammer is its swing, level to fully raised",
        hammer.get_size() if hammer != null else Vector2.ZERO,
        Vector2(StageScript.HAMMER_FRAME_W * (StageScript.HAMMER_REST + 1), StageScript.HAMMER_FRAME_H))
    var ground := StageScript.art("road-ground")
    var trunk := StageScript.art("road-trunk")
    if ground != null and trunk != null:
        _check("the trunk lies over the whole road picture", trunk.get_size(), ground.get_size())
    _check("no art, no piece", StageScript.art("no-such-piece"), null)
    _done()


func _test_closeup_fills_the_area_at_scale_1() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("fence")
    _check("the fence has a close-up", layers.is_empty(), false)
    if not layers.is_empty():
        stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
        _check("drawn at the stage's own resolution", stage._obj_scale, 1)
        _check("the area is the picture's height", stage._obj_rect.size.y, 72.0)
        _check("the picture fills it from its top-left", stage._anchor(), stage._obj_rect.position)
        # The village sprites still scale up to fit.
        var broken := [{"tex": _tex(48, 16), "pos": Vector2(-24, -14)}]
        stage.setup("Mend the Fence", "hammer", broken, broken, 5, 0)
        _check("village sprites scale up", stage._obj_scale, 3)
    _check("no close-up for an unknown key", StageScript.closeup_layers(""), {})
    _check("a road's close-up is its ground alone", StageScript.closeup_layers("road")["sound"].size(), 0)
    stage.queue_free()
    _done()


## The broken and mended pictures match pixel for pixel outside the damage
## (each element seeds itself from its coordinates), so a repair changes only
## the damage — for the fence, the right-hand bay, from the nails on the middle
## post's right face (x 89).
func _test_closeup_reveal_sweeps_only_the_damage() -> void:
    var layers: Dictionary = StageScript.closeup_layers("fence")
    if layers.is_empty():
        _check("the fence has a close-up", false, true)
        _done()
        return
    var box := StageScript.layers_bbox(layers["broken"])
    var reveal := StageScript.diff_rect(layers["broken"], layers["sound"], box)
    _check("the pictures differ somewhere", reveal != box, true)
    _check("the left bay and its posts are untouched", reveal.position.x >= 89.0, true)
    _done()


func _test_road_cut_and_rounds() -> void:
    _check("uncut: the whole trunk", StageScript.road_cut_x(0, 10), StageScript.ROAD_TRUNK_R)
    _check("all cut: back to the road's edge", StageScript.road_cut_x(10, 10), StageScript.ROAD_CUT_MIN)
    _check("half way between", StageScript.road_cut_x(5, 10), 101)
    _check("never past the edge", StageScript.road_cut_x(12, 10), StageScript.ROAD_CUT_MIN)
    var shrinks := true
    for i in 10:
        if StageScript.road_cut_x(i + 1, 10) >= StageScript.road_cut_x(i, 10):
            shrinks = false
    _check("each round takes a section off", shrinks, true)
    var ground := StageScript.art("road-ground")
    var rnd := StageScript.art("road-round")
    if ground != null and rnd != null:
        var inside := true
        for at in StageScript.ROAD_ROUNDS:
            if not Rect2(Vector2.ZERO, ground.get_size()).encloses(Rect2(at, rnd.get_size())):
                inside = false
        _check("every stacked round lies inside the picture", inside, true)
    _check("ten places in the pile", StageScript.ROAD_ROUNDS.size(), 10)
    _done()


## A hit is judged at the click, but the hammer has to come down first: the
## nail stands and nothing flies until it lands, then it lifts back to rest.
## A miss swings too and thuds on the board when it lands.
func _test_hammer_swings_down_onto_the_nail() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("fence")
    stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
    stage.start_game()
    var g = stage.game
    # The round's last nail, standing true at slot 2.
    g.nails = g.nails_needed - 1
    g._raise()
    g.up = 2
    g.up_t = g.true_from() + 0.01
    _check("at rest the hammer hangs raised", stage._hammer_frame(), StageScript.HAMMER_REST)
    var wins := []
    stage.round_won.connect(func(perfect: bool): wins.append(perfect))
    stage.press_key()
    _check("the hit counts at the click", wins.size(), 1)
    _check("the nail is counted driven at once", g.driven[2], true)
    _check("nothing flies before the hammer lands", stage._particles.size(), 0)
    _check("no jolt yet", stage._shake, 0.0)
    _check("it is swinging down", stage._hammer_frame() < StageScript.HAMMER_REST, true)
    _check("the struck nail still stands while it swings", stage._swing_nail_h, 8.0)
    stage._process(StageScript.SWING_DOWN + 0.01)
    _check("it lands level on the nail", stage._hammer_frame(), 0)
    _check("sparks fly when it lands", stage._particles.size() > 0, true)
    _check("and the panel jolts", stage._shake > 0.0, true)
    stage._process(StageScript.SWING_HOLD + StageScript.SWING_UP)
    _check("it lifts back to rest", stage._hammer_frame(), StageScript.HAMMER_REST)
    _check("the swing is over", stage._swing_t, -1.0)
    # A miss: no nail standing — a swing, and a thud only when it lands.
    g.release()
    g.up = -1
    stage._shake = 0.0
    var misses := []
    stage.missed.connect(func(): misses.append(true))
    stage.press_key()
    _check("a miss is counted at the click", misses.size(), 1)
    _check("a miss swings too", stage._swing_t >= 0.0, true)
    _check("no thud before it lands", stage._shake, 0.0)
    stage._process(StageScript.SWING_DOWN + 0.01)
    _check("it thuds on the board", stage._shake > 0.0, true)
    # A strike before the last has landed is not taken: every strike judged
    # is one the player sees land.
    stage._process(StageScript.SWING_HOLD + StageScript.SWING_UP)
    stage.press_key()
    _check("a second bad strike, once the last has landed", [misses.size(), g.bad], [2, 2])
    stage.press_key()
    _check("a strike before it lands is not taken", [misses.size(), g.bad], [2, 2])
    # The third bad strike in a row splits the board as the hammer lands.
    g.driven[1] = true
    g.driven[3] = true
    stage._process(StageScript.SWING_DOWN + 0.01)
    stage.press_key()
    _check("the split is counted at the click", [misses.size(), g.split_left > 0.0, g.popped.size(), g.popped.has(1), g.popped.has(3)], [3, true, 2, true, true])
    _check("the split swing comes down", [stage._swing_t, stage._swing_split], [0.0, true])
    var said := func() -> Array: return stage._pops.map(func(p): return p["text"])
    _check("nothing splits before the hammer lands", said.call().has("Split!"), false)
    stage._process(StageScript.SWING_DOWN + 0.01)
    _check("it splits when it lands", said.call().has("Split!"), true)
    stage.queue_free()
    _done()


## LLM-1173: between nails the hammer stays where it last struck — it once jumped to
## the first slot — and moves along to the next nail once that stands.
func _test_hammer_stays_between_nails() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("fence")
    stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
    stage.start_game()
    var g = stage.game
    g._raise()
    g.up = 4
    g.up_t = g.true_from() + 0.01
    stage.press_key()
    _check("it swings at the nail struck", stage._hammer_x, float(g.slot_x(4)))
    stage._process(StageScript.SWING_DOWN + StageScript.SWING_HOLD + StageScript.SWING_UP)
    g.up = -1
    g.wait = 9.0
    stage._process(0.1)
    _check("with no nail standing it stays there", stage._hammer_x, float(g.slot_x(4)))
    g._raise()
    g.up = 1
    stage._process(0.05)
    _check("it moves toward the next nail", stage._hammer_x < g.slot_x(4) and stage._hammer_x > g.slot_x(1), true)
    stage._process(0.5)
    _check("and stops over it", stage._hammer_x, float(g.slot_x(1)))
    stage.queue_free()
    _done()


## LLM-1394: a finger's tap on the stage, far off the true nail, drives it on a
## touch screen; the same click on a desktop dents the board.
func _test_hammer_stage_touch_tap() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var prev_touch: bool = guard._touch_text
    for touch in [true, false]:
        guard._touch_text = touch
        var stage := Control.new()
        stage.set_script(StageScript)
        root.add_child(stage)
        var layers: Dictionary = StageScript.closeup_layers("fence")
        stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
        stage.start_game()
        var g = stage.game
        g._raise()
        g.up = 2
        g.up_t = g.true_from() + 0.01
        var tap := InputEventMouseButton.new()
        tap.button_index = MOUSE_BUTTON_LEFT
        tap.pressed = true
        # The play area's far corner, from play px back to the stage's own units.
        tap.position = (Vector2(4, 50) + stage._play_origin()) * float(stage.k) / stage._stretch
        stage._gui_input(tap)
        var want := [true, "drive", 1] if touch else [false, "dent", 0]
        _check("touch %s: a tap far off the true nail" % touch, [g.driven[2], g.last_kind, g.nails], want)
        stage.queue_free()
    guard._touch_text = prev_touch
    _done()


## LLM-1399: on the stage, a touch screen takes two taps on a lid's nail to
## drive it; a desktop click drives it at once.
func _test_crosswise_stage_touch_taps() -> void:
    var guard: Node = root.get_node("OrientationGuard")
    var prev_touch: bool = guard._touch_text
    for touch in [true, false]:
        guard._touch_text = touch
        var stage := Control.new()
        stage.set_script(StageScript)
        root.add_child(stage)
        var layers: Dictionary = StageScript.closeup_layers("crate")
        stage.setup("Nail the Lid Down", "crosswise", layers["broken"], layers["sound"], 5, 0, "crate")
        stage.start_game()
        var g = stage.game
        _check("touch %s: the game aims first" % touch, g.aims, touch)
        stage._process(g.show_len() + 0.01)
        var first: int = g.order[0]
        var tap := InputEventMouseButton.new()
        tap.button_index = MOUSE_BUTTON_LEFT
        tap.pressed = true
        tap.position = (g.nail_pos(first) - Vector2(0, g.STAND) + stage._play_origin()) * float(stage.k) / stage._stretch
        stage._gui_input(tap)
        _check("touch %s: one tap" % touch, [g.driven[first], g.aimed], [not touch, first if touch else -1])
        if touch:
            stage._gui_input(tap)
            _check("touch: the second tap drives it", [g.driven[first], g.aimed, stage._swing_slot], [true, -1, first])
        stage.queue_free()
    guard._touch_text = prev_touch
    _done()


## LLM-786: however the time arrives — even the whole split in one frame —
## the split's nails still burst out when the hammer lands, and a bend's
## sparks fly from the struck nail, not the board.
func _test_hammer_stage_split_and_bend() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("fence")
    stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
    stage.start_game()
    var g = stage.game
    g._raise()
    g.up = 2
    g.up_t = g.RISE + 0.02  # leaning, fully risen
    g.driven[0] = true
    g.driven[4] = true
    stage.press_key()
    _check("a bend keeps the struck nail's height", [g.last_kind, stage._swing_nail_h], ["bend", float(g.STAND)])
    stage._process(StageScript.SWING_DOWN + 0.01)
    var lowest := 1e9
    for p in stage._particles:
        lowest = minf(lowest, p["pos"].y)
    var board_top: float = stage._play_origin().y + g.BOARD_Y
    _check("the bend's sparks fly from the nail's head", lowest <= board_top - g.STAND, true)
    stage._particles.clear()
    stage.press_key()
    stage._process(StageScript.SWING_DOWN + 0.01)
    stage.press_key()
    _check("split", [g.split_left > 0.0, stage._swing_split], [true, true])
    # The whole split passes in the game before the hammer lands.
    g.update(g.SPLIT_TIME + 0.5)
    _check("the split is over in the game", g.split_left, 0.0)
    stage._particles.clear()
    stage._land_swing()
    _check("the dent, the two nails bursting out, and the board", stage._particles.size(), 3 + 2 * 3 + 8)
    stage.queue_free()
    _done()


func _test_panel_uses_the_closeup_else_village_sprites() -> void:
    var sent := []
    var p := _live_panel(sent)
    p.show_offer(_OFFER)
    _check("a fence break shows its close-up", p.stage.site, "fence")
    p.close()
    var o := _OFFER.duplicate()
    o["object_id"] = "post"
    o["form"] = "barrow"
    _placed(p.world, "post", "fence", Vector2(100, 100))
    p.show_offer(o)
    _check("no close-up: the village sprites", p.stage.site, "")
    _free_panel(p)
    _done()


## The signpost's layers are drawn to the stage's numbers: the arm strip holds
## one frame per degree over the game's whole swing, and level hangs the bob on
## the stake's gold notch.
func _test_sign_layers_match_the_stage() -> void:
    var arm := StageScript.art("sign-arm")
    _check("the arm strip is SIGN_ARM_FRAMES frames",
        arm.get_size() if arm != null else Vector2.ZERO,
        Vector2(StageScript.SIGN_ARM_SIZE.x * StageScript.SIGN_ARM_FRAMES, StageScript.SIGN_ARM_SIZE.y))
    _check("the first frame is the swing's top", StageScript.SIGN_ARM_MIN_DEG, -int(Games.Plumb.OVER))
    _check("the last frame is the full sag", StageScript.SIGN_ARM_MIN_DEG + StageScript.SIGN_ARM_FRAMES - 1, int(Games.Plumb.SAG))
    var picture := StageScript.art("sign-broken")
    for piece in ["sign-base", "sign-loose", "sign-brace"]:
        var t := StageScript.art(piece)
        if t != null and picture != null:
            _check("%s is the picture's size" % piece, t.get_size(), picture.get_size())
    _check("frame for -10° is the first", StageScript.sign_arm_frame(-10.0), 0)
    _check("frame for level", StageScript.sign_arm_frame(0.4), -StageScript.SIGN_ARM_MIN_DEG)
    _check("frame for 0.6° is the next", StageScript.sign_arm_frame(0.6), 1 - StageScript.SIGN_ARM_MIN_DEG)
    _check("frame past the sag is the last", StageScript.sign_arm_frame(40.0), StageScript.SIGN_ARM_FRAMES - 1)

    var stake := StageScript.art("stake")
    var bob := StageScript.art("bob")
    if stake == null or bob == null:
        _check("the stake and bob load", false, true)
        _done()
        return
    # The notch is the brightest gold on the stake's left column.
    var img := stake.get_image()
    if img.is_compressed():
        img.decompress()
    var mark := -1
    for y in img.get_height():
        if img.get_pixel(0, y).is_equal_approx(StageScript.C_ZONE_HI):
            mark = y
    _check("the stake has its notch", mark >= 0, true)
    var top := StageScript.sign_cord_top(0).floor()
    var bob_mid := top.y + StageScript.SIGN_CORD_LEN + floorf(bob.get_size().y / 2.0)
    _check("level: the bob hangs on the notch", bob_mid, StageScript.SIGN_STAKE.y + mark)
    _check("the bob hangs beside the stake, not in it", top.x + 2 < StageScript.SIGN_STAKE.x + 1, true)
    _check("a couple of degrees off level, the bob is visibly off the mark",
        StageScript.sign_cord_top(2).y - StageScript.sign_cord_top(0).y >= 2.0, true)
    _check("at the full sag the bob would lie in the grass",
        StageScript.sign_cord_top(int(Games.Plumb.SAG)).y + StageScript.SIGN_CORD_LEN > StageScript.SIGN_BOB_REST_Y, true)
    _done()


## The stage shows the arm at rest, sagging less as the work goes on; plays it
## from the game while playing; and level once mended. The game takes the
## stage's difficulty, which the panel takes from the offer.
func _test_sign_stage_draws_the_arm_at_its_angle() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("sign")
    stage.setup("Straighten the Signpost", "plumb", layers["broken"], layers["sound"], 5, 0, "sign")
    _check("the sign close-up", stage.site, "sign")
    _check("the play strip holds only the pips", stage._play_h(), 10)
    _check("at rest: the full sag", stage._sign_angle(false), Games.Plumb.SAG)
    stage.set_progress(2)
    _check("two of five done: the sag shrinks", is_equal_approx(stage._sign_angle(false), Games.Plumb.SAG * 0.6), true)
    stage.difficulty = 1.0
    stage.start_game()
    _check("the game takes the stage's difficulty", stage.game.speed, Games.Plumb.HARD_SPEED)
    _check("and its progress", is_equal_approx(stage.game.sag, Games.Plumb.SAG * 0.6), true)
    stage.game.update(0.3)
    _check("playing: the game's angle", stage._sign_angle(false), stage.game.angle)
    _check("mended: level", stage._sign_angle(true), 0.0)
    stage.queue_free()

    var sent := []
    var p := _live_panel(sent)
    var o := _OFFER.duplicate()
    o["form"] = "signpost"
    o["yours"] = true
    o["difficulty"] = 1.0
    p.show_offer(o)
    p._on_repair_pressed()
    _check("the signpost plays the plumb game", p.stage.game_kind, "plumb")
    _check("at the offer's difficulty", p.stage.game.speed if p.stage.game != null else 0.0, Games.Plumb.HARD_SPEED)
    _check("the hint names the bob and the mark", p.hint_label.text, p.stage.game.hint())
    p.close()
    o.erase("difficulty")
    p.show_offer(o)
    p._on_repair_pressed()
    _check("an offer with no difficulty plays easiest", p.stage.game.speed if p.stage.game != null else 0.0, Games.Plumb.SPEED)
    _free_panel(p)
    _done()


func _test_beats_for() -> void:
    _check("none done, none shown", StageScript.beats_for(0, 5, 5), 0)
    _check("a beat a step", StageScript.beats_for(3, 5, 5), 3)
    _check("all done, all shown", StageScript.beats_for(5, 5, 5), 5)
    _check("more steps than beats: spread", StageScript.beats_for(5, 10, 5), 2)
    _check("more beats than steps: several a step", StageScript.beats_for(1, 2, 5), 2)
    _check("done past the steps ends mended", StageScript.beats_for(9, 4, 12), 12)
    _done()


## The generator's strips agree with STAGED: one frame per beat (and one more
## state), the close-up's size, and broken / mended are the first and last
## states.
func _test_staged_strips_match_their_beats() -> void:
    var w := StageScript.closeup_width()
    for key in StageScript.STAGED:
        var n: int = StageScript.STAGED[key].size()
        var states := StageScript.art(key + "-states")
        var broken := StageScript.art(key + "-broken")
        if states == null or broken == null:
            _check("%s strips load" % key, false, true)
            continue
        var h := broken.get_size().y
        _check("%s states: N+1 frames" % key, states.get_size(), Vector2(w * (n + 1), h))
        for piece in ["between", "in", "out"]:
            var t := StageScript.art("%s-%s" % [key, piece])
            _check("%s %s: N frames" % [key, piece], t.get_size() if t != null else Vector2.ZERO, Vector2(w * n, h))
        var si := _img(states)
        _check("%s broken is the first state" % key, si.get_region(Rect2i(0, 0, w, int(h))).get_data() == _img(broken).get_data(), true)
        var mended := StageScript.art(key + "-mended")
        _check("%s mended is the last state" % key, si.get_region(Rect2i(n * w, 0, w, int(h))).get_data() == _img(mended).get_data(), true)
        for b in n:
            var m: Dictionary = StageScript.STAGED[key][b]
            var changed: bool = StageScript.strip_used_rect(key + "-in", b).has_area() or StageScript.strip_used_rect(key + "-out", b).has_area()
            _check("%s beat %d changes the picture" % [key, b], changed, true)
            _check("%s beat %d has a pop" % [key, b], str(m.get("say", "")) != "", true)
            if m.get("nails", false):
                _check("%s beat %d puts nails in" % [key, b], StageScript.strip_used_rect(key + "-in", b).has_area(), true)
    _done()


func _img(t: Texture2D) -> Image:
    var i := t.get_image()
    if i.is_compressed():
        i.decompress()
    i.convert(Image.FORMAT_RGBA8)
    return i


## Every beat's layers rebuild its pictures exactly: between + in is the state
## after, between + out the state before.
func _test_staged_layers_compose() -> void:
    var w := StageScript.closeup_width()
    for key in StageScript.STAGED:
        var n: int = StageScript.STAGED[key].size()
        var states := StageScript.art(key + "-states")
        if states == null:
            continue
        var si := _img(states)
        var bi := _img(StageScript.art(key + "-between"))
        var ii := _img(StageScript.art(key + "-in"))
        var oi := _img(StageScript.art(key + "-out"))
        var h := si.get_height()
        for b in n:
            var frame := Rect2i(b * w, 0, w, h)
            var after := bi.get_region(frame)
            after.blend_rect(ii, frame, Vector2i.ZERO)
            _check("%s beat %d: between + in is the next state" % [key, b], after.get_data() == si.get_region(Rect2i((b + 1) * w, 0, w, h)).get_data(), true)
            var before := bi.get_region(frame)
            before.blend_rect(oi, frame, Vector2i.ZERO)
            _check("%s beat %d: between + out is the state before" % [key, b], before.get_data() == si.get_region(frame).get_data(), true)
    _done()


## A step plays its beat: queued, the old pieces going and the new flying in,
## a pop when it lands, then the next state at rest. A reload shows the state
## reached with nothing to play.
func _test_staged_stage_plays_a_beat() -> void:
    var stage := Control.new()
    stage.set_script(StageScript)
    root.add_child(stage)
    var layers: Dictionary = StageScript.closeup_layers("fence")
    stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 0, "fence")
    _check("the fence is staged", stage._is_staged(), true)
    _check("at rest: nothing to play", stage._beat_queue.size(), 0)
    stage.set_progress(1)
    _check("a step queues its beat", stage._beat_queue, [0] as Array[int])
    _check("the beat counts as shown", stage._beats_shown, 1)
    stage._process(0.2)
    _check("part way: still playing", stage._beat_queue.size(), 1)
    stage._process(0.2)
    _check("it landed: a pop", stage._pops.size(), 1)
    _check("…saying what was done", stage._pops[0]["text"], StageScript.STAGED["fence"][0]["say"])
    _check("…with dust", stage._particles.size() > 0, true)
    stage._process(0.3)
    _check("played out", stage._beat_queue.size(), 0)
    stage.set_progress(3)
    _check("two steps at once: two beats in turn", stage._beat_queue, [1, 2] as Array[int])
    for i in 20:
        stage._process(0.1)
    _check("both played", stage._beat_queue.size(), 0)
    stage.finish(3)
    _check("finishing plays the rest", stage._beat_queue, [3, 4] as Array[int])
    # One long frame (a stalled tab) plays through both, each landing once.
    # (_advance_beat alone: _process would also age the pops by the same frame.)
    stage._pops.clear()
    stage._advance_beat(StageScript.BEAT_TIME * 2.0 + 0.05)
    _check("a long frame plays every beat it covers", stage._beat_queue.size(), 0)
    _check("…each landing once", stage._pops.size(), 2)
    # The strips' rects were read at setup, one image read per strip.
    _check("the in strip's rects are cached whole", (StageScript._used_cache.get("fence-in", []) as Array).size(), StageScript.STAGED["fence"].size())
    stage.setup("Mend the Fence", "hammer", layers["broken"], layers["sound"], 5, 3, "fence")
    _check("a reload shows the beats reached", stage._beats_shown, 3)
    _check("…with nothing to play", stage._beat_queue.size(), 0)
    stage.set_progress(3)
    _check("…nor on resuming at the same step", stage._beat_queue.size(), 0)
    stage.queue_free()
    _done()


## Run a saw's blade to end k (k * period on its clock).
func _saw_to_end(g, k: int) -> void:
    g.update(k * g.period - g.blade_t)


## The saw keeps a beat (LLM-716): a stroke counts only on the side the blade
## is reaching, while that end is lit, once per end.
func _test_saw_keeps_the_beat() -> void:
    var g = Games.make("saw", _rng())
    var left := Vector2(10, 20)
    var right := Vector2(Games.PLAY_W - 10, 20)
    _check("at the start nothing is lit", g.lit(), false)
    _check("a tap off the beat binds", g.press(right), Games.Result.MISS)
    _check("a bind is counted", g.binds, 1)
    _saw_to_end(g, 1)
    _check("the right end is lit as the blade reaches it", g.lit(), true)
    _check("tapping it is a stroke", g.press(right), Games.Result.PROGRESS)
    _check("a stroke clears the binds", g.binds, 0)
    _check("a second tap at the same end binds", g.press(right), Games.Result.MISS)
    _check("and loses the stroke", g.strokes, 0)
    g.update(g.period / 2.0)
    _check("mid-stroke nothing is lit", g.lit(), false)
    _saw_to_end(g, 2)
    _check("the wrong side binds", g.press(right), Games.Result.MISS)
    _check("the right side still counts in the window", g.press(left), Games.Result.PROGRESS)
    var r := Games.Result.NONE
    var k := 3
    while g.strokes < g.strokes_needed and k < 20:
        _saw_to_end(g, k)
        r = g.press(null)
        k += 1
    _check("a key press on every beat cuts through", r, Games.Result.HIT)
    _check("held after the cut", g.press(left), Games.Result.NONE)
    g.release()
    _check("a fresh section", g.strokes, 0)
    _done()


## Binds cost a stroke; three in a row stick the saw (the true fail), and once
## a run has started a window let pass binds too.
func _test_saw_binds_and_sticks() -> void:
    var left := Vector2(10, 20)
    var right := Vector2(Games.PLAY_W - 10, 20)
    var g = Games.make("saw", _rng())
    _saw_to_end(g, 1)
    g.press(right)
    _saw_to_end(g, 2)
    g.press(left)
    _check("two strokes in", g.strokes, 2)
    _check("first bind: a stroke lost", [g.press(right), g.strokes], [Games.Result.MISS, 1])
    _check("second bind", [g.press(right), g.strokes], [Games.Result.MISS, 0])
    _check("third bind: stuck", g.press(right), Games.Result.FAIL)
    _check("stuck for its time", g.stuck_left, Games.Saw.STUCK_TIME)
    _check("the cut starts over", g.strokes, 0)
    _check("no tap while stuck", g.press(left), Games.Result.NONE)
    var held_at: float = g.blade_t
    g.update(Games.Saw.STUCK_TIME / 2.0)
    _check("the blade stops while stuck", g.blade_t, held_at)
    g.update(Games.Saw.STUCK_TIME)
    _check("free again", g.stuck_left, 0.0)
    _check("binds start fresh", g.binds, 0)

    var w = Games.make("saw", _rng())
    w.update(w.period * 4.0)
    _check("before a run starts, a window let pass is no bind", w.take_events(), [])
    _saw_to_end(w, 5)
    w.press(null)
    _saw_to_end(w, 6)
    w.update(w.window * 2.0)
    _check("a run started: a window let pass binds", w.take_events(), [Games.Result.MISS])
    _check("and costs the stroke", w.strokes, 0)
    w.update(w.period * 2.0)
    _check("three let pass stick the saw", w.take_events(), [Games.Result.MISS, Games.Result.FAIL])
    _check("stuck", w.stuck_left > 0.0, true)
    _done()


## The stage bows the blade on a bind and springs it back; a stuck blade stays
## bowed.
func _test_saw_stage_bends_the_blade() -> void:
    var g = Games.make("saw", _rng())
    _check("straight before any bind", StageScript.saw_bend(g), 0)
    g.press(null)
    _check("buckled up at the bind", StageScript.saw_bend(g), StageScript.SAW_BEND_MIN)
    g.update(0.12)
    _check("springs past straight", StageScript.saw_bend(g) > 0, true)
    g.update(StageScript.SAW_BEND_TIME)
    _check("settled", StageScript.saw_bend(g), 0)
    g.press(null)
    g.press(null)
    _check("stuck: bowed and held", StageScript.saw_bend(g), StageScript.SAW_STUCK_BEND)
    _done()


## One long update (a stall) ends in the same state as the same time given in
## short frames: three windows let pass, the stuck spell, and on past it.
func _test_saw_same_however_time_arrives() -> void:
    var total := 0.0
    var games: Array = []
    for frames in [1, 7, 400]:
        var g = Games.make("saw", _rng())
        _saw_to_end(g, 1)
        g.press(null)
        total = 3.0 * g.period + Games.Saw.STUCK_TIME + 0.3
        var events: Array = []
        for i in frames:
            g.update(total / frames)
            events.append_array(g.take_events())
        games.append({"g": g, "events": events})
    var a = games[0]["g"]
    _check("one update: three binds, the last sticks", games[0]["events"], [Games.Result.MISS, Games.Result.MISS, Games.Result.FAIL])
    _check("the stuck bind lands when its window closed", absf(a.bound_at - (a.period + 3.0 * a.period + a.window)) < 0.001, true)
    for i in [1, 2]:
        var b = games[i]["g"]
        _check("frames %d: same events" % i, games[i]["events"], games[0]["events"])
        _check("frames %d: same stuck time" % i, absf(b.stuck_left - a.stuck_left) < 0.001, true)
        _check("frames %d: same blade clock" % i, absf(b.blade_t - a.blade_t) < 0.001, true)
        _check("frames %d: same bind time" % i, absf(b.bound_at - a.bound_at) < 0.001, true)
    _check("free of the stuck spell, the blade moved on", a.stuck_left == 0.0 and a.blade_t > 4.0 * a.period + a.window, true)
    _done()
