extends Node2D
## World — manages terrain and placed objects.
## Generates terrain procedurally, renders it with the custom layered-autotile renderer
## (with 1px overlap to prevent seams), and loads placed objects from the Go API.

## Emitted after an NPC's metadata is updated from a WS broadcast. Listeners
## (main.gd) refresh the editor panel if the changed NPC is currently selected.
signal npc_metadata_changed(npc_id: String)
## A person's square in a room changed with no inside flip (LLM-768) — the
## room window redraws at once rather than at its next look.
signal room_square_changed(npc_id: String)

## Emitted when the placed_npcs dictionary gains or loses an entry — NPC
## created or deleted from anywhere (local placement or WS broadcast).
## The sidebar Villagers browser rebuilds its list on this signal.
signal npc_list_changed

## Emitted once after the bootstrap world is visually complete: village
## objects placed AND every fetched NPC has had its sprite sheet land
## and rendered. main.gd uses this to fade the login_screen curtain
## (the dark backdrop kept up post-auth) so the world reveals all-at-
## once instead of letting the player watch terrain alone while objects
## fetch. Latched once per session (or once per WS-reconnect resync via
## reset_world_state). ZBBS-HOME-210.
signal world_ready
## The village's objects are on the map; its people come next.
signal village_loaded
## The woods round the village are new: the camera has other limits.
signal edge_changed

## The village date ("1692-10-22") or season changed on a /api/village/world
## read (LLM-840). The top bar shows the date in its title, marked while the
## operator month override is on (month_overridden, LLM-889).
signal village_date_changed(village_date: String, season: String, month_overridden: bool)

## The village's hour (0–23, -1 unknown) turned (LLM-854). The top bar shows it
## in its title.
signal village_hour_changed(hour: int)
## current_phase was set, by the clock or by an operator.
signal phase_set

const MapGenerator = preload("res://scripts/map_generator.gd")
const TerrainRendererScript = preload("res://scripts/terrain_renderer.gd")
const VillageEdgeScript = preload("res://scripts/village_edge.gd")
const Terrain = preload("res://scripts/terrain.gd")
const SpeechBubbleScript = preload("res://scripts/speech_bubble.gd")
const RainSplashesScript = preload("res://scripts/rain_splashes.gd")
const NightShadeScript = preload("res://scripts/night_shade.gd")
const LanternLightsScript = preload("res://scripts/lantern_lights.gd")
const VillageCartsScript = preload("res://scripts/village_carts.gd")
const WindowLightScript = preload("res://scripts/window_light.gd")
const TreelineFigureScript = preload("res://scripts/treeline_figure.gd")
const ForestTree = preload("res://scripts/forest_tree.gd")
const FelledTree = preload("res://scripts/felled_tree.gd")
const FrameRateScript = preload("res://scripts/frame_rate.gd")
const TerrainSaverScript = preload("res://scripts/terrain_saver.gd")
const SeenGroundScript := preload("res://scripts/seen_ground.gd")
const WorkAim = preload("res://scripts/work_aim.gd")
const WorkChipsScript = preload("res://scripts/work_chips.gd")
const WellBucket = preload("res://scripts/well_bucket.gd")
const StallDoors = preload("res://scripts/stall_doors.gd")
const BuildingDoors = preload("res://scripts/building_doors.gd")
const LightRamps = preload("res://scripts/light_ramps.gd")
const StallLamp = preload("res://scripts/stall_lamp.gd")
const ForgeFire = preload("res://scripts/forge_fire.gd")
const OuthouseDoor = preload("res://scripts/outhouse_door.gd")
const WatchHut = preload("res://scripts/watch_hut.gd")
const LotMarks = preload("res://scripts/lot_marks.gd")
const ChimneySmoke = preload("res://scripts/chimney_smoke.gd")
const FurnaceWork = preload("res://scripts/furnace_work.gd")
const CiderWork = preload("res://scripts/cider_work.gd")
const SawWork = preload("res://scripts/saw_work.gd")
const RoamingFish = preload("res://scripts/roaming_fish.gd")
const DoorPanelScript = preload("res://scripts/door_panel.gd")

## When the player last knocked at each door (sid -> Time.get_ticks_msec()), set
## by main.gd, so an unanswered knock's line waits from the knock (LLM-805).
var knocked_at: Dictionary = {}

const SPEECH_BUBBLE_NODE_NAME := "SpeechBubble"

## A player in an outhouse (LLM-806, apply_outhouse_used), in seconds: the
## first fart after the door shuts, the pause between farts, the quiet before
## the door opens, the shortest fart file, and the length assumed for a fart
## this client does not hear (out of reach) so the sequence still runs on.
const OUTHOUSE_FIRST_FART := 2.4
const OUTHOUSE_FART_GAP := Vector2(0.4, 1.4)
const OUTHOUSE_EXIT_QUIET := 0.8
const OUTHOUSE_SHORTEST_FART := 1.8
const OUTHOUSE_UNHEARD_FART := 3.0

## The player's own actor id — where play_sound_at hears from. Set by main.gd.
var pc_actor_id := ""
## actor id -> the token of their latest outhouse stay (apply_outhouse_used).
var _outhouse_visits := {}

var terrain_renderer: Node2D = null
## The thick woods round the village (LLM-1564).
var village_edge: Node2D = null
var _edge_timer: Timer = null
@onready var objects_node: Node2D = $Objects

# Day/night atmosphere — CanvasModulate tints the whole World subtree at night.
# PointLight2D children on lit objects carve warm pools out of that tint.
var canvas_modulate: CanvasModulate = null
var current_phase: String = "day"
# The engine's unix time when the village last turned to night (a scheduled
# dusk or an operator's forced night), 0.0 when not known. Kept through the
# next day, so the woods fog (LLM-878) can tell a long night from a short one
# as it fades at dawn.
var night_began_unix: float = 0.0
var _light_gradient_texture: Texture2D = null

# Storm weather (LLM-117). The storm FX overlay is a screen-space CanvasLayer
# (rain + darkening tint + lightning) mounted and owned by main.gd, injected
# here so set_weather can drive it — keeping the WS/DTO routing symmetric with
# set_phase (every weather change funnels through world.gd). Null until main.gd
# wires it; an early weather frame is recorded in current_weather and main.gd
# replays it onto the layer right after injection, so a frame that races world
# setup is not lost.
var storm_layer: CanvasLayer = null
var current_weather: String = "clear"

# Rain impact splashes (LLM-629) — the world-space half of the storm: ground
# contact at specific map points, unlike the screen-space overlay above. Owned
# here (not main.gd) because it reads placed_objects for its cover query.
var rain_splashes: Node2D = null

const DAY_COLOR := Color(1.0, 1.0, 1.0, 1.0)
# Salem 1692 sundown palette (designer-tuned 2026-06-16): cold, damp, color-drained
# New England dusk rather than a warm desert sunset. Warmth comes only from local
# PointLight2D pools (lamps/hearths) carved out of the cold tint, not the ambient.
const GOLDEN_COLOR := Color(0.788, 0.753, 0.663, 1.0)  # #C9C0A9 — weak low sun through cloud, not golden
const DUSK_COLOR := Color(0.561, 0.510, 0.463, 1.0)    # #8F8276 — smoky brown-grey, color draining (no salmon)
const BLUE_HOUR_COLOR := Color(0.314, 0.365, 0.408, 1.0)  # #505D68 — cold slate, not fantasy violet
# The night pole is the live setting world_night_color (LLM-842), read from
# /world and the night_color_changed frame into _night_color. This is only the
# fallback until that read lands, and matches the engine's default.
const NIGHT_COLOR := Color(0.125, 0.165, 0.208, 1.0)   # #202A35
const PHASE_TRANSITION_DURATION := 3600.0  # 60 minutes end-to-end, mid-latitude sunset pace

# The one canonical sunset curve (LLM-578). Position 0.0 = full day, 1.0 = full
# night; the stops are evenly spaced along it. Every phase change tweens the
# scalar _phase_pos along this curve toward its target pole — never a hardcoded
# stop list per direction. That makes phase events direction-safe: a "day" event
# arriving while already bright is a near-no-op, instead of the old day-chain
# marching a bright screen DOWN through blue-hour first.
const PHASE_CURVE: Array[Color] = [DAY_COLOR, GOLDEN_COLOR, DUSK_COLOR, BLUE_HOUR_COLOR, NIGHT_COLOR]

# An operator force-phase (settings window / umbilical, forced=true on the WS
# frame) renders fast — the whole remaining curve in seconds — so the button
# visibly responds. Scheduled dawn/dusk keeps PHASE_TRANSITION_DURATION.
const FORCED_PHASE_TWEEN_DURATION := 8.0

# How much of the daylight a room's windows still show in a storm (LLM-1212).
const STORM_WINDOW_LIGHT := 0.5

var _phase_tween: Tween = null
# Where we are on PHASE_CURVE right now (0.0 day .. 1.0 night). The tween
# animates this scalar (via _apply_phase_pos), not the color directly, so the
# current position is always known and a new phase event can start from it.
var _phase_pos: float = 0.0
# How far the evening has come: with _phase_pos to full night, then on to
# EVENING_END, while the last houses light up (LLM-1350).
var _evening_pos: float = 0.0
const EVENING_END := 1.5
# The last stop of the curve — PHASE_CURVE's NIGHT_COLOR replaced by the live
# setting (apply_night_color).
var _night_color: Color = NIGHT_COLOR
# The woods dark and the night-vision circle (LLM-842, night_shade.gd).
var night_shade: Node2D = null
# Carried lantern lights (LLM-846, lantern_lights.gd).
var lantern_lights: Node = null

## The village's carts (LLM-1578, LLM-1582, village_carts.gd).
var carts: Node = null
# The figure at the treeline (LLM-844, treeline_figure.gd).
var treeline_figure: Node = null
# Measures how smoothly the village runs here (LLM-1527, frame_rate.gd).
var frame_rate: Node = null
# The dark where the player has not been (LLM-1693, seen_ground.gd).
var seen_ground: Node2D = null
# Saves the painted land (LLM-1489, terrain_saver.gd).
var terrain_saver: Node = null

# Layer baseline — terrain renders at z=0 (default), ground overlays sit at
# asset.z_index = 1 (bridges, future road decals), everything else (objects,
# NPCs) sits at OBJECT_Z. Migration ZBBS-052 sets asset.z_index = 10 for
# everything except passages so the catalog already returns the right value;
# OBJECT_Z is the in-code default for NPCs and the legacy fallback.
const OBJECT_Z: int = 10
## Visitors' ids begin with this (sim.VisitorActorIDPrefix in the engine).
const VISITOR_ID_PREFIX := "vstr-"

# A duck under a bridge (LLM-1191): above the terrain, which is drawn first at
# the same z, and below the deck (asset.z_index = 1).
const UNDER_BRIDGE_Z: int = 0
const BRIDGE_GROUP := "bridges"

# The generated map data — 2D array [y][x] of terrain indices (1-based)
var map_data: Array = []
# Counts changes to map_data, so roaming_fish retakes its schools' water.
var water_version: int = 0
# How large the land is and where it lies belongs to the village (LLM-1611). Both come
# with the land from the engine and can change while the page is open (_take_area). Until
# then these are the made-up land behind the login screen.
var map_width: int = 260
var map_height: int = 204

# The land's north-west tile, the first in map_data: tile (x, y) is
# map_data[y - first_tile.y][x - first_tile.x].
var first_tile := Vector2i(-100, -136)

# Placed objects keyed by server id
var placed_objects: Dictionary = {}

# Bootstrap world_ready latches (ZBBS-HOME-210). _village_loaded flips
# true after _on_village_loaded finishes placing every object the API
# returned. _npcs_render_complete flips true after _render_pending_npcs
# drains the pending list following an _on_npcs_loaded response — i.e.
# the API returned, every NPC's sheet downloaded, every NPC rendered.
# _check_world_ready emits world_ready exactly once when both are true.
# All three reset on reset_world_state for the WS-reconnect resync
# path so the curtain re-engages and re-fades.
var _village_loaded: bool = false
var _npcs_response_received: bool = false
var _npcs_render_complete: bool = false
var _world_ready_emitted: bool = false

# Owner lookup: actor GUID → display name. Structure/object owner refs are
# stored as owner_actor_id (a GUID), so owner-name resolution keys on id, not
# the llm_memory_agent slug (which is absent for non-VA owners).
var actor_names: Dictionary = {}
# Ordered list of assignable driver slugs for the NPC "agent" dropdown, loaded
# from /api/village/agent-drivers (server-authoritative, de-duplicated). Each
# entry is labeled by its slug in the editor. LLM-256.
var agent_list: Array = []
# Ordered list of actor GUIDs for the object-owner dropdown. Any actor can own an
# object (owner_actor_id is a per-actor GUID), so this lists every actor — not just
# the VA-backed ones in agent_list, which collapsed shared-VA actors and hid all
# but one (LLM-122).
var actor_list: Array = []

# Event client reference — set by main.gd for marking local objects
var event_client: Node = null

# API base
var api_base: String = ""

# Cached "HH:MM" dawn/dusk strings from /api/village/world. The editor
# panel reads these (via get_dawn_minute / get_dusk_minute) so it can
# prepopulate empty NPC schedule windows from the global defaults.
# Initialized to the engine's defaults (defaultDawn / defaultDusk in
# engine/world_phase.go) so the panel still has sane numbers if the
# panel renders before _on_world_phase_loaded completes.
var dawn_time_str: String = "07:00"
var dusk_time_str: String = "19:00"

# The village date and season from the last /api/village/world read (LLM-840),
# "" until the first read lands. Kept so a listener connected after that read
# can still show them.
var village_date: String = ""
var village_season: String = ""
var village_month_overridden: bool = false

# How much snow lies on the village (LLM-850): "none" | "dusting" | "light" |
# "deep", from the world read's snow_tier and the snow_tier_changed frame. It
# picks the ground sheet and the snow on the top edges of placed objects.
var snow_tier: String = "none"
## The building somebody plays the fiddle in, "" in silence (LLM-1205). Heard
## through tavern_music.gd.
var music_at: String = ""
## Who plays it: the room window draws them with their fiddle.
var music_by: String = ""

# The snow on top edges (snow_cover.gdshader): one material shared by every
# placed sprite whose asset has no season art of its own, set on them only
# while snow lies. The sprites are kept in SNOW_GROUP so a tier change reaches
# each without walking the containers.
const SnowCoverShader = preload("res://scripts/snow_cover.gdshader")
const SNOW_GROUP := "snow_cover_sprites"
# What lies on the closed roads to other villages (LLM-1629).
const ROAD_BLOCKAGE_GROUP := "road_blockages"
const ROAD_BLOCKAGE_CATEGORY := "road-blockage"
const RoadFlowShader = preload("res://scripts/road_flow.gdshader")
var _flow_materials: Dictionary = {}
# Texel rows of snow on a top edge by tier — first guesses, tune by eye.
const SNOW_DEPTH := {"dusting": 1, "light": 2, "deep": 3}
var _snow_material: ShaderMaterial = null

# Re-reads the world when the village date ends (village_date_ends_at), so the
# date turns over at midnight without polling.
var _village_date_timer: Timer = null

# The village clock (LLM-854): the engine's `now` on the last world read moved
# into the village zone by its village_utc_offset_seconds, advanced by this
# client's monotonic clock since that read. The hour is the VILLAGE's, not the
# player's own zone. village_hour is -1 until a read carries both fields.
const VILLAGE_HOUR_CHECK_SEC: float = 15.0
var village_hour: int = -1
var _village_clock_ok: bool = false
var _village_clock_local_unix: float = 0.0
var _village_clock_read_ms: int = 0
# The engine's clock as of the last world read (LLM-846): its unix time and the
# local ticks then. 0.0 until a read carries it.
var _engine_clock_unix: float = 0.0
var _engine_clock_read_ms: int = 0
var _village_hour_timer: Timer = null

## Seconds past the date's end before the re-read, so it lands after the
## engine's midnight rather than a hair before it.
const VILLAGE_DATE_REFRESH_MARGIN_SEC := 2.0

func _ready() -> void:
    if OS.has_feature("web"):
        api_base = JavaScriptBridge.eval("window.location.origin", true)
    else:
        api_base = "http://zbbs.local"

## Build terrain — create custom renderer, generate terrain data,
## then try loading saved data from API (overwrites if found).
func build_terrain() -> void:
    # Create custom terrain renderer (replaces TileMapLayer)
    terrain_renderer = Node2D.new()
    terrain_renderer.set_script(TerrainRendererScript)
    # Terrain at default z = 0 (the ground). Ground overlays (bridges, etc)
    # sit just above at asset.z_index = 1; characters and regular objects
    # sit at z = OBJECT_Z = 10 (see _place_object / _place_npc).
    add_child(terrain_renderer)
    move_child(terrain_renderer, 0)
    village_edge = VillageEdgeScript.new()
    village_edge.name = "VillageEdge"
    add_child(village_edge)
    move_child(village_edge, 1)
    # A brush stroke changes many tiles; the woods follow when it rests.
    _edge_timer = Timer.new()
    _edge_timer.one_shot = true
    _edge_timer.wait_time = 0.5
    _edge_timer.timeout.connect(_refresh_edge)
    add_child(_edge_timer)

    # CanvasModulate tints everything under World (terrain + objects) for the
    # day/night cycle. UI lives on separate CanvasLayers and stays bright.
    canvas_modulate = CanvasModulate.new()
    canvas_modulate.color = DAY_COLOR
    add_child(canvas_modulate)

    night_shade = Node2D.new()
    night_shade.set_script(NightShadeScript)
    night_shade.world = self
    add_child(night_shade)

    treeline_figure = Node.new()
    treeline_figure.set_script(TreelineFigureScript)
    treeline_figure.world = self
    add_child(treeline_figure)

    frame_rate = Node.new()
    frame_rate.set_script(FrameRateScript)
    frame_rate.world = self
    add_child(frame_rate)

    lantern_lights = Node.new()
    lantern_lights.set_script(LanternLightsScript)
    lantern_lights.world = self
    add_child(lantern_lights)

    carts = VillageCartsScript.new()
    carts.world = self
    add_child(carts)

    # Splash layer under the modulate too — ground contact darkens with the
    # world at night / in the storm tint, unlike the screen-space overlay.
    _create_rain_splashes()

    seen_ground = SeenGroundScript.new()
    seen_ground.name = "SeenGround"
    seen_ground.world = self
    add_child(seen_ground)

    terrain_saver = Node.new()
    terrain_saver.set_script(TerrainSaverScript)
    terrain_saver.world = self
    add_child(terrain_saver)

    _generate_terrain()  # Generate first so something is visible immediately
    _load_terrain()      # Then try to load saved terrain (overwrites if found)

## Build and wire the splash layer, then replay the last-known weather onto it
## — a weather frame can land before build_terrain runs, leaving
## current_weather set with no splash node to hear it. Same replay posture as
## main.gd's storm_fx injection. Split out of build_terrain so the test
## harness can exercise the replay contract without terrain generation.
func _create_rain_splashes() -> void:
    # build_terrain runs once today (main.gd _ready; resync resets state
    # without rebuilding), but a second call must replace the layer, not
    # stack a live spawner it just dropped the only reference to.
    if is_instance_valid(rain_splashes):
        rain_splashes.queue_free()
    rain_splashes = Node2D.new()
    rain_splashes.set_script(RainSplashesScript)
    rain_splashes.world = self
    add_child(rain_splashes)
    rain_splashes.set_storm(current_weather == "storm", is_snowing(), snowy_ground())
    _load_world_phase()  # Then sync modulate to the server's current phase

## Load placed objects from the API — called after catalog is ready.
## Guards against duplicate calls (auth flow can trigger this twice).
var _objects_loaded: bool = false

func load_objects() -> void:
    if _objects_loaded:
        return
    _objects_loaded = true
    _load_village()
    _load_agents()
    _load_agent_drivers()
    # ZBBS-HOME-211: defer NPC fetch until the village fetch returns.
    # /api/village/npcs has a smaller response than /api/village/objects,
    # so when fired in parallel NPCs land first and render against an
    # empty map — the player sees NPCs standing on bare terrain for a
    # beat before structures land on top of them. Sequencing village
    # then NPCs guarantees structures paint first. NPC fetch fires
    # from _on_village_loaded after objects are placed.

## Tear down all placed objects and NPCs so load_objects can run cleanly again.
## Used by the WS reconnect resync path — any events that fired while the
## socket was closed are gone forever, so we rebuild from REST rather than
## trying to reconcile. Keeps the NPC sheet texture cache since those files
## don't change mid-session.
func reset_world_state() -> void:
    if frame_rate != null:
        frame_rate.slowdown.reconnecting()
    for obj_id in placed_objects:
        var node: Node2D = placed_objects[obj_id]
        if is_instance_valid(node):
            node.queue_free()
    placed_objects.clear()
    for npc_id in placed_npcs:
        var container: Node2D = placed_npcs[npc_id]
        if is_instance_valid(container):
            container.queue_free()
    placed_npcs.clear()
    _pending_npcs.clear()
    # A meal's end may have been missed while disconnected.
    meals.clear()
    _failed_sheets.clear()
    _objects_loaded = false
    # ZBBS-HOME-210: clear the world_ready latches so the curtain
    # re-engages on the resync rebuild and fades when objects are
    # placed again. Without this, world_ready would never re-emit
    # and the curtain would stay stuck up after a reconnect.
    _village_loaded = false
    _npcs_response_received = false
    _npcs_render_complete = false
    _world_ready_emitted = false

## Emit world_ready once village + npcs are both visually rendered.
## Latched once per session (or once per reset_world_state for WS
## reconnect). ZBBS-HOME-210.
func _check_world_ready() -> void:
    if _world_ready_emitted:
        return
    if not _village_loaded:
        return
    if not _npcs_render_complete:
        return
    _world_ready_emitted = true
    # The villagers are in: at dawn, they say which workplaces are lit.
    light_ramps.settle()
    world_ready.emit()

## Human-readable summary of why world_ready hasn't fired yet — the load-latch
## states + pending counts. main.gd's watchdog beacons this on a stalled boot so
## the stuck stage is visible (which fetch/sheet wedged the latch) instead of a
## silently-frozen curtain.
func world_ready_pending_summary() -> String:
    return "village_loaded=%s npcs_response=%s npcs_render_complete=%s pending=%d failed_sheets=%d emitted=%s" % [
        _village_loaded, _npcs_response_received, _npcs_render_complete,
        _pending_npcs.size(), _failed_sheets.size(), _world_ready_emitted
    ]

# NPC rendering — static for milestone 1a, no movement or animation.
# Sprite sheets are cached per path so multiple NPCs sharing a sheet share
# one texture.
var placed_npcs: Dictionary = {}    # id -> Node2D (sprite container)
var stall_doors := StallDoors.new(self)
## Front doors that open for people going in and out (LLM-1225).
var building_doors := BuildingDoors.new(self)
## How bright each placed light is: up with the dusk, down with the dawn (LLM-1350).
var light_ramps := LightRamps.new(self)
var outhouse_door := OuthouseDoor.new(self)
var watch_hut := WatchHut.new(self)
## Fish schools whose fish swim round their water (LLM-1269).
var roaming_fish := RoamingFish.new(self)
var _npc_sheets: Dictionary = {}    # sheet_path -> Texture2D (an ImageTexture downloaded, or a packed CompressedTexture2D)
var _failed_sheets: Dictionary = {} # sheet_path -> true; downloads/decodes that
                                    # permanently failed. _render_pending_npcs
                                    # treats these as resolved so one bad sheet
                                    # can't wedge the pending list (and world_ready).
var _pending_npcs: Array = []       # NPC dicts whose sheet is still downloading

func _load_npcs() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_npcs_loaded.bind(http))
    if lantern_lights != null:
        lantern_lights.begin_agents_load()
    var headers: PackedStringArray = Auth.auth_headers(false)
    # v2: renderable actors come from /api/village/agents (v1 used /npcs). The
    # response is normalized through VillageApi in _on_npcs_loaded.
    if http.request(api_base + "/api/village/agents", headers) != OK and lantern_lights != null:
        lantern_lights.end_agents_load()

func _on_npcs_loaded(result: int, response_code: int, _headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()
    if not Auth.check_response(response_code):
        _end_lantern_load()
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_warning("NPC load failed: " + str(response_code))
        _end_lantern_load()
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        _end_lantern_load()
        return

    # v2: each entry is an AgentDTO (tile coords, leaner shape). Normalize to
    # the renderer's field shape (world-pixel current_x/y, derived `inside`,
    # sprite passthrough) via the VillageApi seam before rendering.
    var npcs: Array = []
    for dto in json:
        var npc := VillageApi.normalize_agent(dto)
        npcs.append(npc)
        if npc["meal"] is Dictionary:
            _set_meal(npc["id"], npc["meal"])
    if lantern_lights != null:
        lantern_lights.load_agents(json)

    # Collect unique sheet paths across all NPCs, kick off one download per sheet.
    # A villager (LLM-691) needs several: its layers and the props.
    var unique_sheets: Dictionary = {}
    for npc in npcs:
        var sprite = npc.get("sprite", null)
        if not (sprite is Dictionary):
            continue
        for sheet in _sprite_sheet_paths(sprite):
            if not _npc_sheets.has(sheet):
                unique_sheets[sheet] = true
    _pending_npcs = npcs
    # ZBBS-HOME-210: response landed. _check_world_ready can now flip
    # _npcs_render_complete once _render_pending_npcs drains the list.
    _npcs_response_received = true
    if unique_sheets.is_empty():
        _render_pending_npcs()
        return
    for sheet_path in unique_sheets:
        _download_npc_sheet(sheet_path)

func _download_npc_sheet(sheet_path: String) -> void:
    # A packed res:// sheet (LLM-966) loads from the package, at once, cached
    # or marked failed by get_or_load_npc_sheet; either way the NPCs waiting
    # on it are re-drained.
    if sheet_path.begins_with("res://"):
        get_or_load_npc_sheet(sheet_path, func(_tex: Texture2D): _render_pending_npcs(), _render_pending_npcs)
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_npc_sheet_downloaded.bind(http, sheet_path))
    # A request that cannot start never emits request_completed: mark the
    # sheet failed and re-drain, or the NPCs waiting on it never render and
    # world_ready never fires.
    if http.request(api_base + sheet_path) != OK:
        http.queue_free()
        push_warning("NPC sheet request failed: " + sheet_path)
        _failed_sheets[sheet_path] = true
        _render_pending_npcs()

## Get a cached NPC sheet texture, or download it and invoke the callback
## when ready. Used by editor_panel's NPC placement thumbnails so it doesn't
## need its own sheet cache. Callback receives one ImageTexture argument
## (or is called with null on failure — currently we just don't call it,
## keeping the pattern the same as _on_npc_sheet_downloaded). A caller that
## must hear about a failure passes on_failed (LLM-691); it is called with no
## arguments and the sheet is marked in _failed_sheets.
func get_or_load_npc_sheet(sheet_path: String, callback: Callable, on_failed: Callable = Callable()) -> void:
    if sheet_path == "":
        return
    if _npc_sheets.has(sheet_path):
        callback.call(_npc_sheets[sheet_path])
        return
    # Our own character sheets (LLM-966) are packed into the client, as the
    # catalog's own art is: loaded from the package, only from under
    # res://assets/ (Catalog.packed_sheet_path), never requested.
    if sheet_path.begins_with("res://"):
        var packed := Catalog.packed_sheet_path(sheet_path)
        var packed_tex: Texture2D = load(packed) as Texture2D if packed != "" and ResourceLoader.exists(packed) else null
        if packed_tex == null:
            push_warning("Packed NPC sheet not found: " + sheet_path)
            _sheet_load_failed(sheet_path, on_failed)
            return
        _npc_sheets[sheet_path] = packed_tex
        _failed_sheets.erase(sheet_path)
        callback.call(packed_tex)
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(result: int, code: int, _hdrs: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        if result != HTTPRequest.RESULT_SUCCESS or code != 200:
            push_warning("NPC sheet download failed: " + sheet_path + " code=" + str(code))
            _sheet_load_failed(sheet_path, on_failed)
            return
        var image = Image.new()
        if image.load_png_from_buffer(body) != OK:
            push_warning("NPC sheet decode failed: " + sheet_path)
            _sheet_load_failed(sheet_path, on_failed)
            return
        var tex = ImageTexture.create_from_image(image)
        _npc_sheets[sheet_path] = tex
        _failed_sheets.erase(sheet_path)
        callback.call(tex)
    )
    # A request that cannot start never emits request_completed, so it is a
    # failure here or neither callback would ever run.
    var err := http.request(api_base + sheet_path)
    if err != OK:
        http.queue_free()
        push_warning("NPC sheet request failed: " + sheet_path + " error=" + str(err))
        _sheet_load_failed(sheet_path, on_failed)

func _sheet_load_failed(sheet_path: String, on_failed: Callable) -> void:
    _failed_sheets[sheet_path] = true
    if on_failed.is_valid():
        on_failed.call()

## Apply a server-broadcast display name change to the local NPC. Idempotent —
## our own PATCH triggered the broadcast too, so this runs for both the admin
## who made the change and any other connected clients.
func apply_npc_display_name_change(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var display_name: String = data.get("display_name", "")
    # Sync the owner-picker cache before the placed-node check: actor_names /
    # actor_list is an agent-roster cache (rebuilt only by load_agents()) and is
    # independent of placed_npcs, so a rename broadcast for an NPC not placed on
    # this client must still update it. Without this the object Owner dropdown and
    # "Owner:" label keep the pre-rename name until the next agent reload (LLM-428).
    # Mirror load_agents(): only touch ids already known as owner candidates, drop
    # the row when the name is cleared (load_agents skips empty names), and re-sort
    # so the dropdown stays alphabetical.
    if actor_names.has(npc_id):
        if display_name == "":
            actor_names.erase(npc_id)
            actor_list.erase(npc_id)
        else:
            actor_names[npc_id] = display_name
            actor_list.sort_custom(func(a, b): return str(actor_names.get(a, a)).naturalnocasecmp_to(str(actor_names.get(b, b))) < 0)
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    container.set_meta("display_name", display_name)
    npc_metadata_changed.emit(npc_id)

## Apply a server-broadcast sprite swap. Rebuilds the AnimatedSprite2D with
## new SpriteFrames. The container, position, and meta (other than sprite
## fields) are preserved — sprite swap is purely visual.
##
## Same async-sheet pattern as add_npc_from_broadcast: if the new sheet
## isn't cached, kick off a download and re-apply once it lands.
func apply_npc_sprite_change(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var sprite_data = data.get("sprite", null)
    if sprite_data == null:
        return
    # Defer to the shared sheet cache. If every sheet is cached, the swap runs
    # synchronously; otherwise once the last download lands.
    _load_sprite_sheets(sprite_data, func():
        _swap_npc_sprite(npc_id, sprite_data)
    )

func _swap_npc_sprite(npc_id: String, sprite_data: Dictionary) -> void:
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    # The change is the outfit: how the clothes look stays (LLM-1067). Read now,
    # not when the sheets were asked for: it may have changed since.
    var worn: Dictionary = container.get_meta("sprite_data", {})
    for key in ["work_clothes", "clothes_wear", "making"]:
        if worn.has(key):
            sprite_data[key] = worn[key]
    var sheet: Texture2D = _npc_sheets.get(str(sprite_data.get("sheet", "")), null)
    var new_sprite := _build_character_sprite(sprite_data)
    if new_sprite == null:
        return
    var sprite_frames := new_sprite.sprite_frames

    # Preserve current facing + animation kind so the new sprite picks up
    # mid-walk seamlessly. Default to facing meta (or south) if no anim.
    var facing: String = str(container.get_meta("facing", "south"))
    var current_anim: String = ""
    var existing_sprite: AnimatedSprite2D = _npc_sprite(container)
    if existing_sprite != null:
        current_anim = existing_sprite.animation

    # Replay the same animation if the new sheet has it; otherwise fall back
    # to facing_idle or the first available animation. Avoids a frozen sprite.
    var play_name: String = ""
    if current_anim != "" and sprite_frames.has_animation(current_anim):
        play_name = current_anim
    else:
        var idle_name: String = facing + "_idle"
        if sprite_frames.has_animation(idle_name):
            play_name = idle_name
        else:
            var anims: PackedStringArray = sprite_frames.get_animation_names()
            if anims.size() > 0:
                play_name = anims[0]
    if play_name != "":
        new_sprite.play(play_name)

    if existing_sprite != null:
        # Rename before the deferred free so the incoming sprite can take the
        # "CharacterSprite" name this frame (Godot auto-renames on collision).
        existing_sprite.name = "RetiredCharacterSprite"
        existing_sprite.queue_free()
    container.add_child(new_sprite)

    container.set_meta("sprite_id", sprite_data.get("id", ""))
    container.set_meta("sprite_name", sprite_data.get("name", ""))
    # The whole payload, so the editor's Dress… (LLM-691) opens on the current outfit.
    container.set_meta("sprite_data", sprite_data)
    # Waterfowl (LLM-579): the swap can cross the waterfowl boundary in either
    # direction — refresh the behaviors meta and add/remove the ground decal,
    # then re-land the surface state preserving the in-flight kind (a duck
    # swapped mid-walk keeps walking; on water that resolves to swim).
    var behaviors = sprite_data.get("behaviors", [])
    container.set_meta("behaviors", behaviors if behaviors is Array else [])
    # Animal (LLM-689): the engine flags animal sprites; the editor lists
    # animals apart from villagers.
    container.set_meta("animal", bool(sprite_data.get("animal", false)))
    _ensure_ground_decal(container, sprite_data, sheet)
    var kind := "idle"
    if current_anim.ends_with("_walk") or current_anim.ends_with("_swim"):
        kind = "walk"
    play_npc_animation(container, facing, kind)
    # A sprite swapped mid-work picks the work animation back up (LLM-691).
    _apply_activity_animation(container)
    npc_metadata_changed.emit(npc_id)

## Build a SpriteFrames from a sprite catalog entry. Shared by initial NPC
## render and live sprite swaps. One animation per (direction, kind) pair —
## "south_walk", "east_idle", etc. Frames are AtlasTexture regions on the
## sheet, laid out horizontally per row.
func _build_npc_sprite_frames(sprite_data: Dictionary, sheet: Texture2D) -> SpriteFrames:
    var fw: int = int(sprite_data.get("frame_width", 32))
    var fh: int = int(sprite_data.get("frame_height", 32))
    var animations: Array = sprite_data.get("animations", [])
    var sprite_frames := SpriteFrames.new()
    for anim in animations:
        var direction: String = anim.get("direction", "")
        var kind: String = anim.get("animation", "")
        var anim_name: String = direction + "_" + kind
        if direction == "" or kind == "":
            continue
        sprite_frames.add_animation(anim_name)
        sprite_frames.set_animation_speed(anim_name, float(anim.get("frame_rate", 6.0)))
        sprite_frames.set_animation_loop(anim_name, true)
        var row_index: int = int(anim.get("row_index", 0))
        var frame_count: int = int(anim.get("frame_count", 1))
        for i in range(frame_count):
            var atlas := AtlasTexture.new()
            atlas.atlas = sheet
            atlas.region = Rect2(i * fw, row_index * fh, fw, fh)
            sprite_frames.add_frame(anim_name, atlas)
    return sprite_frames

## Every sheet a sprite needs before it can render (LLM-691): its one sheet for
## an animal, every layer plus the prop sheets for a villager.
func _sprite_sheet_paths(sprite_data: Dictionary) -> Array:
    if PaperDoll.is_rig_sprite(sprite_data):
        return PaperDoll.sheet_paths(sprite_data)
    var sheet_path: String = str(sprite_data.get("sheet", ""))
    return [sheet_path] if sheet_path != "" else []

func _sprite_sheets_ready(sprite_data: Dictionary) -> bool:
    for sheet_path in _sprite_sheet_paths(sprite_data):
        if not _npc_sheets.has(sheet_path):
            return false
    return true

## True once no sheet the sprite needs is still downloading — each is either
## cached or in _failed_sheets.
func _sprite_sheets_resolved(sprite_data: Dictionary) -> bool:
    for sheet_path in _sprite_sheet_paths(sprite_data):
        if not _npc_sheets.has(sheet_path) and not _failed_sheets.has(sheet_path):
            return false
    return true

## Load every sheet the sprite needs through the shared cache, then call
## callback once every download has finished, loaded or failed (synchronously
## when all are cached). A villager calls back even with failed layers —
## setup() leaves them out, as the first render does, and a doll without its
## body builds nothing. A one-sheet sprite calls back only once its sheet is
## in, so a failed swap keeps the old sprite.
func _load_sprite_sheets(sprite_data: Dictionary, callback: Callable) -> void:
    var paths := _sprite_sheet_paths(sprite_data)
    if paths.is_empty():
        return
    # Lambdas capture locals by value; the Dictionary is shared, so every
    # completion decrements the same counter.
    var remaining := {"count": paths.size()}
    var finished := func():
        remaining.count -= 1
        if remaining.count == 0 and (PaperDoll.is_rig_sprite(sprite_data) or _sprite_sheets_ready(sprite_data)):
            callback.call()
    for sheet_path in paths:
        get_or_load_npc_sheet(sheet_path, func(_tex: Texture2D): finished.call(), finished)

## Build an NPC's CharacterSprite from its sprite payload, scaled and anchored
## so its feet sit at the container's position. A layered villager becomes a
## PaperDoll (LLM-691); anything else is the one-sheet AnimatedSprite2D.
## Returns null when nothing can be drawn yet (the sheet is not cached).
func _build_character_sprite(sprite_data: Dictionary) -> AnimatedSprite2D:
    var anim_sprite: AnimatedSprite2D
    var anchor := Vector2(0.5, _sprite_anchor_y(sprite_data))
    if PaperDoll.is_rig_sprite(sprite_data):
        var doll := PaperDoll.new()
        doll.setup(sprite_data, _npc_sheets)
        if doll.sprite_frames == null:
            doll.free()
            return null
        anim_sprite = doll
        anchor = PaperDoll.ANCHOR
    else:
        var sheet: Texture2D = _npc_sheets.get(str(sprite_data.get("sheet", "")), null)
        if sheet == null:
            return null
        anim_sprite = AnimatedSprite2D.new()
        anim_sprite.sprite_frames = _build_npc_sprite_frames(sprite_data, sheet)
    anim_sprite.name = "CharacterSprite"
    anim_sprite.centered = false
    # Per-sprite draw scale (LLM-580): villagers 2.0, ducks 1.0 — from the
    # sprite catalog, so species sizing is data, not client special-casing.
    var draw_scale: float = _sprite_render_scale(sprite_data)
    anim_sprite.scale = Vector2(draw_scale, draw_scale)
    var fw: int = int(sprite_data.get("frame_width", 32))
    var fh: int = int(sprite_data.get("frame_height", 32))
    anim_sprite.position = Vector2(-fw * draw_scale * anchor.x, -fh * draw_scale * anchor.y)
    return anim_sprite

## A still picture of a sprite facing south, fitted to a square of `size` px, for
## the editor's lists. Null when its sheets are not loaded.
func sprite_picture(sprite_data: Dictionary, size: float) -> Control:
    var spr := _build_character_sprite(sprite_data)
    if spr == null:
        return null
    spr.animation = "south_idle"
    # What the sprite draws, from its feet: its frame, less a villager's empty
    # margin above and beside.
    var frame := Vector2(float(sprite_data.get("frame_width", 32)), float(sprite_data.get("frame_height", 32))) * spr.scale
    var drawn := Rect2(spr.position, frame)
    if spr is PaperDoll:
        var top := (SalemRig.GROUND.y - SalemRig.HEAD_ROOM) * spr.scale.y
        drawn = Rect2(-top / 2.0, -top, top, top + 2.0)
    var fit := minf(2.0, size / maxf(drawn.size.x, drawn.size.y))
    var picture := Control.new()
    picture.custom_minimum_size = Vector2(size, size)
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var at := Node2D.new()
    at.scale = Vector2(fit, fit)
    at.position = Vector2(size, size) / 2.0 - drawn.get_center() * fit
    at.add_child(spr)
    picture.add_child(at)
    return picture

## Apply a server-broadcast agent link change. data.llm_memory_agent may be
## null for unlinked.
func apply_npc_agent_change(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var agent = data.get("llm_memory_agent", null)
    if agent == null:
        container.remove_meta("llm_memory_agent")
    else:
        container.set_meta("llm_memory_agent", str(agent))
    npc_metadata_changed.emit(npc_id)

## Apply a server-broadcast inside flip. Visibility depends on the asset
## of the structure the villager is inside — plain houses hide the sprite,
## market stall / see-through buildings keep them visible.
func apply_npc_inside_change(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var inside: bool = bool(data.get("inside", false))
    var inside_structure_id_val = data.get("inside_structure_id", null)
    var inside_structure_id: String = str(inside_structure_id_val) if inside_structure_id_val != null else ""
    # Reconcile the sprite to the engine's authoritative tile before flipping
    # visibility (ZBBS-HOME-464). npc_inside_changed can fire while the client's
    # blind walk interpolation still has the sprite at a stale tile — a
    # not-yet-rendered walk home — so hiding in place stranded the NPC at the old
    # spot (the "vanished at the last lamp" disappear). Snapping first makes a
    # missed walk hide the NPC at home instead, and seats a see-through
    # structure's occupant on the real tile. x/y are tiles;
    # guarded so a pre-464 frame without them is a no-op.
    # A keeper on the way through their stall's door is placed by that walk.
    var on_foot: bool = stall_doors.on_foot(container, inside_structure_id)
    if data.has("x") and data.has("y") and not on_foot:
        container.position = VillageApi.tile_to_world(int(data.get("x", 0)), int(data.get("y", 0)))
    # Going in or coming out: a building's door opens for them (LLM-1225).
    var was_inside_id := str(container.get_meta("inside_structure_id", ""))
    if was_inside_id != inside_structure_id:
        building_doors.passed(was_inside_id)
        building_doors.passed(inside_structure_id)
    container.set_meta("inside", inside)
    container.set_meta("inside_structure_id", inside_structure_id)
    if was_inside_id != inside_structure_id:
        sync_inside_smoke(placed_objects.get(was_inside_id, null))
        sync_inside_smoke(placed_objects.get(inside_structure_id, null))
    container.visible = _compute_npc_visible(inside, inside_structure_id) \
        and not (in_outhouse(container) and outhouse_door.hides(container))
    if not on_foot:
        _apply_stand_offset_if_applicable(container, inside, inside_structure_id)
    _set_room_square(container, data.get("room_square", null))
    # Into or out of a building: its common room (LLM-801).
    _set_room(container, "")
    # Buttons that depend on location (Go Home / Go to Work) refresh via
    # the metadata-changed path, so nudge the panel when inside flips.
    npc_metadata_changed.emit(npc_id)

## Where the engine put the villager in the room they are in (LLM-768): meta
## `room_square` [x, y] on the room's floor plan, removed when there is none
## (outdoors, asleep, a structure without a plan). The room window draws them
## there. A square set this way is not walked to: any path is dropped.
## `chore` is the work they are seen at there (LLM-1208): meta `room_chore`, a
## chore's id in the plan, removed for none.
func _set_room_square(container: Node2D, square, chore := "") -> void:
    if chore != "":
        container.set_meta("room_chore", chore)
    elif container.has_meta("room_chore"):
        container.remove_meta("room_chore")
    if container.has_meta("room_path"):
        container.remove_meta("room_path")
    if square is Array and square.size() == 2:
        container.set_meta("room_square", [int(square[0]), int(square[1])])
    elif container.has_meta("room_square"):
        container.remove_meta("room_square")

## Which room of the building they are in (LLM-801): meta `room` — the hall,
## "bedroom_2", … — removed for the common room. The room window draws only
## the people in the room it shows.
func _set_room(container: Node2D, room: String) -> void:
    if room != "":
        container.set_meta("room", room)
    elif container.has_meta("room"):
        container.remove_meta("room")

## Apply a server-broadcast square change with no inside flip
## (npc_room_square_changed, LLM-768): given up on going to sleep, taken again
## on waking, or walked to — then `path` lists the squares walked, kept as meta
## `room_path` with `room_walk` counting the walks, so the room window walks
## each one once.
func apply_npc_room_square_change(data: Dictionary) -> void:
    var container: Node2D = placed_npcs.get(str(data.get("id", "")), null)
    if container == null:
        return
    _set_room(container, str(data.get("room", "")))
    _set_room_square(container, data.get("square", null), str(data.get("chore", "")))
    var path = data.get("path", null)
    if path is Array and path.size() >= 2 and container.has_meta("room_square"):
        container.set_meta("room_path", path.duplicate())
        container.set_meta("room_walk", int(container.get_meta("room_walk", 0)) + 1)
    room_square_changed.emit(str(data.get("id", "")))

## Resolve whether an NPC should be rendered given the inside flag and
## which structure they're inside. For structures whose asset has
## visible_when_inside=true (see-through buildings like market stalls),
## the villager stays on screen at the door tile.
func _compute_npc_visible(inside: bool, inside_structure_id: String) -> bool:
    if not inside:
        return true
    if inside_structure_id == "" or not placed_objects.has(inside_structure_id):
        return false
    var structure: Node2D = placed_objects[inside_structure_id]
    var asset_id: String = structure.get_meta("asset_id", "")
    var asset: Dictionary = Catalog.assets.get(asset_id, {})
    return bool(asset.get("visible_when_inside", false))

## Reposition a visible-inside NPC to the structure's stand offset tile
## when one is configured. Called on inside=true transitions and on
## initial load so the NPC renders behind the counter rather than at
## the doorway. Silently returns without moving the NPC when the
## structure doesn't have a stand offset set (fall back to the arrival
## position, which is the door tile).
func _apply_stand_offset_if_applicable(container: Node2D, inside: bool, inside_structure_id: String) -> void:
    var stand = inside_point(inside_structure_id, "stand") if inside else null
    if stand == null:
        return
    container.position = stand
    # At work there, the work has turned them; they turn back when it ends
    # (_apply_activity_animation). On a walk still drawn, the walk has them
    # until npc_arrived ends it, which comes through here too.
    var sprite := _npc_sprite(container)
    if container.has_meta("walking") or (sprite != null and (_is_work_animation(sprite) or _shows_service(container, sprite))):
        return
    container.set_meta("facing", COUNTER_FACING)
    play_npc_animation(container, COUNTER_FACING, "idle")

## The way whoever stands behind a stall's counter faces: its customers. Without
## it they kept the way they came, or were last saved facing (LLM-1481).
const COUNTER_FACING := "south"

## Whether someone stands at a stall's counter.
func _at_counter(container: Node2D) -> bool:
    if not bool(container.get_meta("inside", false)):
        return false
    var stand = inside_point(str(container.get_meta("inside_structure_id", "")), "stand")
    return stand != null and container.position.distance_to(stand) < 1.0

## Where a see-through structure's "stand" or "door" offset is, world px, or
## null when it is not one or has no such offset.
func inside_point(structure_id: String, which: String) -> Variant:
    if not placed_objects.has(structure_id):
        return null
    var structure: Node2D = placed_objects[structure_id]
    var asset_id: String = structure.get_meta("asset_id", "")
    var asset: Dictionary = Catalog.assets.get(asset_id, {})
    if not bool(asset.get("visible_when_inside", false)):
        return null
    var sx = asset.get(which + "_offset_x", null)
    var sy = asset.get(which + "_offset_y", null)
    if sx == null or sy == null:
        return null
    # Snap to tile center so the sprite sits visually aligned with the
    # structure tiles rather than at the anchor corner.
    const TILE: float = 32.0
    var anchor_tile_x: int = int(floor(structure.position.x / TILE))
    var anchor_tile_y: int = int(floor(structure.position.y / TILE))
    return Vector2(
        (anchor_tile_x + int(sx)) * TILE + TILE / 2.0,
        (anchor_tile_y + int(sy)) * TILE + TILE / 2.0,
    )

## Apply a server-broadcast home structure change. data.home_structure_id
## may be null for unlinked.
func apply_npc_home_structure_change(data: Dictionary) -> void:
    _apply_npc_structure_meta(data, "home_structure_id")
    _warn_flueless_home(placed_npcs.get(str(data.get("id", "")), null))

## Apply a server-broadcast work structure change. data.work_structure_id
## may be null for unlinked.
func apply_npc_work_structure_change(data: Dictionary) -> void:
    _apply_npc_structure_meta(data, "work_structure_id")

## Apply a server-broadcast schedule update. Mirrors the PATCH payload:
## start_minute/end_minute may be null (worker inherits dawn/dusk),
## interval/start/end are null when cadence is off. Emits
## npc_metadata_changed so the editor panel re-populates when this NPC
## is the current selection on another client.
func apply_npc_schedule_change(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var start_min = data.get("schedule_start_minute", null)
    var end_min = data.get("schedule_end_minute", null)
    if start_min == null or end_min == null:
        container.remove_meta("schedule_start_minute")
        container.remove_meta("schedule_end_minute")
    else:
        container.set_meta("schedule_start_minute", int(start_min))
        container.set_meta("schedule_end_minute", int(end_min))
    # ZBBS-HOME-251 dropped the legacy cadence trio. Strip any stale
    # meta values that pre-251 clients/sessions may have set so
    # downstream readers don't see them after the server stops
    # sending the fields.
    container.remove_meta("schedule_interval_hours")
    container.remove_meta("active_start_hour")
    container.remove_meta("active_end_hour")
    npc_metadata_changed.emit(npc_id)

func _apply_npc_structure_meta(data: Dictionary, field: String) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var value = data.get(field, null)
    if value == null:
        container.set_meta(field, "")
    else:
        container.set_meta(field, str(value))
    npc_metadata_changed.emit(npc_id)

## Apply an npc_source_activity_changed broadcast (LLM-441) — an actor's
## in-flight timed source activity opened or closed. kind is "repair" /
## "stoke" / "harvest" while busy, or absent to clear it; source_name is the
## resolved place label, present only for a repair. The actor tooltip reads
## these metas on hover to render the current-activity line. No
## npc_metadata_changed emit: this isn't an editor field, and the tooltip
## re-reads the meta on the next hover. placed_npcs holds both NPCs and PCs,
## so this fires for either — the annotation is subject-agnostic.
func apply_npc_source_activity_changed(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    container.set_meta("source_activity_kind", str(data.get("kind", "")))
    container.set_meta("source_activity_label", str(data.get("source_name", "")))
    container.set_meta("source_activity_object_id", str(data.get("object_id", "")))
    container.set_meta("source_activity_animal_id", str(data.get("animal_id", "")))
    _set_camp_beat(container, str(data.get("beat", "")), data.get("target", null))
    _apply_activity_animation(container)

## Apply a livestock_fed broadcast (LLM-797): an animal was fed — by a player's
## click or by her milker — and she moos, heard from where she stands.
func apply_livestock_fed(data: Dictionary) -> void:
    var container: Node2D = placed_npcs.get(str(data.get("id", "")), null)
    if container == null or not is_instance_valid(container) or not container.visible:
        return
    play_sound_at("cow_moo", container.global_position)

## Play a sound made at a global position, heard from the player's own
## character (LLM-806): quieter the further off, silent out of its reach.
## Silent while this client has no character on the map.
func play_sound_at(sound_name: String, at: Vector2) -> float:
    var me: Node2D = placed_npcs.get(pc_actor_id, null)
    if me == null or not is_instance_valid(me):
        return 0.0
    return Sound.play_at(sound_name, at, me.global_position)

## Apply an outhouse_used broadcast (LLM-806): a player went into an outhouse.
## They go in by its door (outhouse_door.gd) and are hidden for the stay; the door
## creaks, the farts follow one after another, and the door creaks again as they
## come out. They are back where they stood when the stay ends.
func apply_outhouse_used(data: Dictionary) -> void:
    var house: Node2D = placed_objects.get(str(data.get("object_id", "")), null)
    if house == null or not is_instance_valid(house):
        return
    var seconds := maxf(float(data.get("seconds", 0.0)), 0.0)
    var at := house.global_position
    var actor_id := str(data.get("actor_id", ""))
    var who: Node2D = placed_npcs.get(actor_id, null)
    # Each stay is told apart by when it started: an earlier stay's farts and
    # its door stop once the player has gone back in, and its end never shows
    # them.
    var visit := Time.get_ticks_usec()
    _outhouse_visits[actor_id] = visit
    if who != null and is_instance_valid(who):
        who.set_meta("outhouse_until_ms", Time.get_ticks_msec() + int(seconds * 1000.0))
    var house_id := str(data["object_id"])
    var walks: bool = outhouse_door.go_in(house_id, house, who)
    if not walks and who != null and is_instance_valid(who):
        who.visible = false
    play_sound_at("outhouse_door", at)
    var door_opens := maxf(seconds - (OuthouseDoor.WAY_OUT if walks else 0.0), 0.0)
    get_tree().create_timer(door_opens).timeout.connect(func() -> void:
        if _outhouse_visits.get(actor_id, 0) == visit:
            if is_instance_valid(who) and outhouse_door.is_in(house_id, who):
                outhouse_door.let_out(house_id)
            play_sound_at("outhouse_door", at))
    var farts_end := Time.get_ticks_msec() / 1000.0 + door_opens - OUTHOUSE_EXIT_QUIET
    get_tree().create_timer(OUTHOUSE_FIRST_FART).timeout.connect(_outhouse_fart.bind(at, farts_end, actor_id, visit))
    get_tree().create_timer(seconds).timeout.connect(func() -> void:
        if _outhouse_visits.get(actor_id, 0) != visit:
            return
        _outhouse_visits.erase(actor_id)
        if walks and is_instance_valid(who) and outhouse_door.is_in(house_id, who):
            outhouse_door.finish(house_id)
        if who != null and is_instance_valid(who):
            who.remove_meta("outhouse_until_ms")
            who.visible = _compute_npc_visible(bool(who.get_meta("inside", false)), str(who.get_meta("inside_structure_id", ""))))

## A player climbed up into a watch hut, climbed down or fell out (LLM-1623).
func apply_watch_hut_changed(data: Dictionary) -> void:
    watch_hut.apply(str(data.get("object_id", "")), str(data.get("actor_id", "")), str(data.get("move", "")))

## One fart, then the next after a pause, while there is still room before
## farts_end (seconds on the ticks clock) for the shortest one, and while the
## stay is still the player's latest. The file is picked at random, so a long
## one started late can run past the door.
func _outhouse_fart(at: Vector2, farts_end: float, actor_id: String, visit: int) -> void:
    if _outhouse_visits.get(actor_id, 0) != visit:
        return
    var length := play_sound_at("fart", at)
    if length <= 0.0:
        length = OUTHOUSE_UNHEARD_FART
    var next := length + randf_range(OUTHOUSE_FART_GAP.x, OUTHOUSE_FART_GAP.y)
    if Time.get_ticks_msec() / 1000.0 + next + OUTHOUSE_SHORTEST_FART <= farts_end:
        get_tree().create_timer(next).timeout.connect(_outhouse_fart.bind(at, farts_end, actor_id, visit))

## Whether node is a player still inside an outhouse (LLM-806).
func in_outhouse(node: Node2D) -> bool:
    return int(node.get_meta("outhouse_until_ms", 0)) > Time.get_ticks_msec()

## Whether node's origin is inside the visible viewport.
func on_screen(node: Node2D) -> bool:
    var at := node.get_global_transform_with_canvas().origin
    return get_viewport().get_visible_rect().has_point(at)

## Record a camp beat (LLM-798) on the container: the piece, where it stands and
## when the beat began. The tent's beat turns its motion over part way
## (Camp.TENT_SWITCH), so it is played again then — unless another beat, or the
## end of the work, has come first.
func _set_camp_beat(container: Node2D, beat: String, target) -> void:
    container.set_meta("source_activity_beat", beat)
    var at = null
    if target is Dictionary and target.has("x") and target.has("y"):
        at = Vector2(float(target["x"]), float(target["y"]))
    container.set_meta("source_activity_target", at)
    var began := Time.get_ticks_msec()
    container.set_meta("source_activity_beat_msec", began)
    if beat == "tent" and is_inside_tree():
        get_tree().create_timer(Camp.TENT_SWITCH).timeout.connect(func():
            if is_instance_valid(container) and int(container.get_meta("source_activity_beat_msec", -1)) == began:
                _apply_activity_animation(container))

## Remove an NPC from the world by id. Called by the npc_deleted WS handler
## on all connected clients, not just the one that initiated the delete.
func remove_npc_by_id(npc_id: String) -> void:
    if npc_id == "":
        return
    meals.erase(npc_id)
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var was_inside := str(container.get_meta("inside_structure_id", ""))
    placed_npcs.erase(npc_id)
    # Gone from placed_npcs before the scan, so a worker removed inside the
    # Bloomery no longer keeps it smoking, nor a villager their home's fire
    # burning (queue_free leaves the node valid to the end of the frame).
    sync_inside_smoke(placed_objects.get(was_inside, null))
    var well := str(container.get_meta("well_drink_at", ""))
    if well != "":
        _drop_haul(container, well)
        _settle_well_bucket(well)
        _reaim_well_drinkers(well, null)
    container.queue_free()
    npc_list_changed.emit()

## Handle an npc_created broadcast — adds the new villager to placed_npcs
## and renders it (downloading the sheet first if it's an unseen sprite).
## Same flow as _on_npcs_loaded for a single NPC.
func add_npc_from_broadcast(data: Dictionary) -> void:
    if not (data is Dictionary):
        return
    var npc_id: String = data.get("id", "")
    if npc_id == "" or placed_npcs.has(npc_id):
        return
    var sprite = data.get("sprite", null)
    if sprite == null:
        return
    var sheet_paths := _sprite_sheet_paths(sprite)
    if sheet_paths.is_empty():
        return
    _pending_npcs.append(data)
    if _sprite_sheets_ready(sprite):
        _render_pending_npcs()
        return
    for sheet_path in sheet_paths:
        if not _npc_sheets.has(sheet_path):
            _download_npc_sheet(sheet_path)

## Handle a pc_appeared broadcast (M6.7). Same payload shape as
## npc_created — the engine's broadcastPCAppeared inlines the sprite,
## position, facing, and inside flag so the client can render in one
## hop. Branches:
##
##   - PC already in placed_npcs (sprite swap or re-broadcast): defer
##     to apply_npc_sprite_change. Position is server-canonical via
##     /api/village/npcs and pc_walk_started events; we don't move
##     them here.
##   - PC not yet rendered (first appearance, or this client connected
##     after the PC entered the world): defer to add_npc_from_broadcast,
##     which builds the AnimatedSprite2D from the same payload that
##     drives NPC rendering.
##
## Single dispatch point so future PC events (needs, sprite swaps, etc.)
## that share the broadcast shape can route through here without a new
## handler.
func apply_pc_appeared(data: Dictionary) -> void:
    if not (data is Dictionary):
        return
    var pc_id: String = data.get("id", "")
    if pc_id == "":
        return
    if placed_npcs.has(pc_id):
        apply_npc_sprite_change(data)
        return
    add_npc_from_broadcast(data)

func _on_npc_sheet_downloaded(result: int, response_code: int, _headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest, sheet_path: String) -> void:
    http.queue_free()
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_warning("NPC sheet download failed: " + sheet_path + " code=" + str(response_code))
        ErrorBeacon.report("npc_sheet_download_failed", sheet_path + " code=" + str(response_code))
        # Mark the sheet failed and re-drain. Without this the NPCs waiting on
        # this sheet stay in _pending_npcs forever → _npcs_render_complete never
        # flips → world_ready never emits → the login curtain never lifts. One
        # 404 must not wedge the whole client; the affected NPCs just render
        # without a sprite.
        _failed_sheets[sheet_path] = true
        _render_pending_npcs()
        return
    var image = Image.new()
    if image.load_png_from_buffer(body) != OK:
        push_warning("NPC sheet decode failed: " + sheet_path)
        # A missing sheet that nginx answers with the SPA index.html fallback
        # lands here (200 body, not a PNG) — invisible to nginx (logs 200) and
        # the engine, so the beacon is the only signal.
        ErrorBeacon.report("npc_sheet_decode_failed", sheet_path)
        _failed_sheets[sheet_path] = true
        _render_pending_npcs()
        return
    _npc_sheets[sheet_path] = ImageTexture.create_from_image(image)
    # Render everyone whose sheet is now ready.
    _render_pending_npcs()

## Render any pending NPCs whose sprite sheet is loaded. Called per sheet
## completion so NPCs appear as their sheet arrives.
func _render_pending_npcs() -> void:
    var still_pending: Array = []
    for npc in _pending_npcs:
        var sprite = npc.get("sprite", null)
        if sprite == null:
            continue
        # Keep waiting only while a sheet is still in flight. A sheet in
        # _failed_sheets resolved (badly) — the NPC leaves pending so the list
        # can drain and world_ready can fire. An animal missing its sheet
        # is then skipped; a villager (LLM-691) renders without the
        # failed layer.
        if not _sprite_sheets_resolved(sprite):
            still_pending.append(npc)
            continue
        if _sprite_sheets_ready(sprite) or PaperDoll.is_rig_sprite(sprite):
            _render_npc(npc)
    _pending_npcs = still_pending
    # ZBBS-HOME-210: NPC drain milestone. Once the response has been
    # received AND the pending list is empty, every NPC is rendered.
    # Re-check world_ready so the curtain can fade.
    if _npcs_response_received and _pending_npcs.is_empty():
        _npcs_render_complete = true
        _check_world_ready()

## Build an AnimatedSprite2D for an NPC with all directions × (idle, walk)
## animations loaded from the catalog. Starts in idle for the NPC's facing.
func _render_npc(npc: Dictionary) -> void:
    var npc_id: String = npc.get("id", "")
    if npc_id == "" or placed_npcs.has(npc_id):
        return
    var sprite_data: Dictionary = npc.get("sprite", {})
    var sheet: Texture2D = _npc_sheets.get(str(sprite_data.get("sheet", "")))
    var anim_sprite := _build_character_sprite(sprite_data)
    if anim_sprite == null:
        return
    var sprite_frames := anim_sprite.sprite_frames

    var facing: String = npc.get("facing", "south")

    var container := Node2D.new()
    container.set_meta("npc_id", npc_id)
    container.set_meta("sprite_id", sprite_data.get("id", ""))
    container.set_meta("sprite_name", sprite_data.get("name", ""))
    # The whole payload, so the editor's Dress… (LLM-691) opens on the current outfit.
    container.set_meta("sprite_data", sprite_data)
    container.set_meta("display_name", npc.get("display_name", ""))
    container.set_meta("facing", facing)
    # Attribute slugs (ZBBS-096) — sourced from the API response, kept
    # current via apply_npc_attributes_changed. The villager list reads
    # this to render role labels next to each name.
    var attrs_raw = npc.get("attributes", [])
    container.set_meta("attributes", attrs_raw if attrs_raw is Array else [])
    # Their occupation ("wright"), for the label under their name (occupation.gd).
    container.set_meta("role", str(npc.get("role", "")))
    container.set_meta("llm_memory_agent", npc.get("llm_memory_agent", ""))
    # A familiar's owner (LLM-800): the player's own duck quacks (familiar_quack.gd).
    container.set_meta("familiar_of", str(npc.get("familiar_of", "")))
    container.set_meta("home_structure_id", npc.get("home_structure_id", ""))
    container.set_meta("work_structure_id", npc.get("work_structure_id", ""))
    # In-flight source activity (LLM-441) — load-time value so an actor already
    # mid repair/stoke/harvest when this client connects shows the tooltip line
    # immediately; live open/close rides apply_npc_source_activity_changed. Both
    # keys omitted from the DTO when idle, so the get() defaults clear them.
    container.set_meta("source_activity_kind", npc.get("source_activity_kind", ""))
    container.set_meta("source_activity_label", npc.get("source_activity_label", ""))
    container.set_meta("source_activity_object_id", npc.get("source_activity_object_id", ""))
    container.set_meta("source_activity_animal_id", npc.get("source_activity_animal_id", ""))
    container.set_meta("livestock", npc.get("livestock", {}))
    _set_camp_beat(container, str(npc.get("source_activity_beat", "")), npc.get("source_activity_target", null))
    # Worker work-window (ZBBS-071) — carry only when both are set so the
    # editor panel can distinguish "NULL inherits dawn/dusk" from the
    # 0/0 minute literal.
    var _sched_start = npc.get("schedule_start_minute", null)
    var _sched_end = npc.get("schedule_end_minute", null)
    if _sched_start != null and _sched_end != null:
        container.set_meta("schedule_start_minute", int(_sched_start))
        container.set_meta("schedule_end_minute", int(_sched_end))
    # Needs (ZBBS-082) — current hunger/thirst/tiredness in [0, 24].
    # Always set, default to 0 so the editor panel can read them without
    # null-checks. Updates arrive via apply_npc_needs_changed (admin
    # reset) or on the next /api/village/npcs refresh.
    container.set_meta("hunger", int(npc.get("hunger", 0)))
    container.set_meta("thirst", int(npc.get("thirst", 0)))
    container.set_meta("tiredness", int(npc.get("tiredness", 0)))
    # Coins (LLM-70) — purse balance shown beside the needs on the villager
    # list row. Load-time / refresh value; live updates ride the
    # npc_coins_changed frame (apply_npc_coins_changed, LLM-71).
    container.set_meta("coins", int(npc.get("coins", 0)))
    # Its kind (npc_stateful | npc_shared | pc | decorative): a home's fire is
    # kept by the villagers in it, not by a player (LLM-1277, villager_home).
    container.set_meta("actor_kind", str(npc.get("kind", "")))
    var inside_structure_id_val = npc.get("inside_structure_id", null)
    var inside_structure_id: String = str(inside_structure_id_val) if inside_structure_id_val != null else ""
    # The AgentDTO publishes inside_structure_id but no `inside` bool — derive it
    # (an actor is inside iff it has an inside structure). Reading a missing
    # `inside` key would default to false and leave already-inside NPCs rendered
    # at their raw door tile instead of hidden / behind the counter.
    var inside: bool = inside_structure_id != ""
    container.set_meta("inside", inside)
    container.set_meta("inside_structure_id", inside_structure_id)
    container.visible = _compute_npc_visible(inside, inside_structure_id)
    container.position = Vector2(npc.get("current_x", 0.0), npc.get("current_y", 0.0))
    _show_on_the_way(str(npc.get("id", "")), container)
    _set_room_square(container, npc.get("room_square", null), str(npc.get("room_chore", "")))
    _set_room(container, str(npc.get("room", "")))
    # Stand offset overrides the server-provided current_x/y when inside
    # a visible_when_inside structure — NPCs render behind the counter
    # rather than at the door tile they actually walked to.
    _apply_stand_offset_if_applicable(container, inside, inside_structure_id)
    facing = str(container.get_meta("facing", facing))
    container.z_index = OBJECT_Z

    container.add_child(anim_sprite)

    # Waterfowl (LLM-579): behaviors ride the sprite payload; a waterfowl
    # gets the ground decal (ripple on water / shadow on land) beneath it.
    var behaviors = sprite_data.get("behaviors", [])
    container.set_meta("behaviors", behaviors if behaviors is Array else [])
    # Animal (LLM-689): the engine flags animal sprites; the editor lists
    # animals apart from villagers.
    container.set_meta("animal", bool(sprite_data.get("animal", false)))
    _ensure_ground_decal(container, sprite_data, sheet)

    var idle_name := facing + "_idle"
    if sprite_frames.has_animation(idle_name):
        anim_sprite.play(idle_name)
    # Land the correct initial surface state (a duck loaded mid-lake must
    # float + ripple from frame one, not stand).
    play_npc_animation(container, facing, "idle")

    objects_node.add_child(container)
    placed_npcs[npc_id] = container
    # A villager already inside the Bloomery at load sets it smoking, and one
    # at home their home's fire burning; after placed_npcs has them, so the
    # scan counts them.
    sync_inside_smoke(placed_objects.get(str(container.get_meta("inside_structure_id", "")), null))
    _warn_flueless_home(container)
    # Initial sleep/rest visual for an NPC already dormant at render time (a
    # snapshot load or re-render of a sleeper). Live transitions after this
    # arrive via apply_npc_dormancy_changed.
    var dormant_token := _dormant_token(str(npc.get("state", "")))
    if dormant_token != "":
        _apply_dormant_visual(container, dormant_token)
    # Initial work animation for an actor already mid a repair at render time
    # (snapshot load carries source_activity_kind seeded above); live
    # transitions after this ride apply_npc_source_activity_changed.
    _apply_activity_animation(container)
    # Already walking when this client loaded (LLM-1201).
    if npc.get("walk", null) is Dictionary and event_client != null:
        event_client.resume_walk(npc["walk"])
    npc_list_changed.emit()

## Facing direction from a movement vector. |dx| vs |dy| picks the dominant
## axis, sign picks N/S/E/W. Matches the server's deriveFacing so server and
## client always agree on the animation to play.
func facing_from_vec(v: Vector2) -> String:
    if abs(v.x) > abs(v.y):
        return "east" if v.x > 0 else "west"
    return "south" if v.y > 0 else "north"

## Play (direction + "_" + kind) on an NPC's sprite. No-op if the container
## is missing a character sprite or the animation doesn't exist.
##
## Waterfowl (LLM-579): a duck standing on water floats — both "idle" and
## "walk" resolve to the single-frame "swim" pose — and the ground decal flips
## between ripple (water) and shadow (land) here, so every path that changes
## an NPC's animation keeps the decal in step.
func play_npc_animation(container: Node2D, facing: String, kind: String) -> void:
    var sprite := _npc_sprite(container)
    if sprite == null:
        return
    if _npc_is_waterfowl(container):
        var on_water := _is_water_at(container.position)
        if on_water:
            kind = "swim"
        container.set_meta("on_water", on_water)
        _update_ground_decal(container, on_water)
    var anim_name := facing + "_" + kind
    if sprite.sprite_frames != null and sprite.sprite_frames.has_animation(anim_name):
        if sprite.animation != anim_name:
            sprite.play(anim_name)
    if _npc_is_waterfowl(container):
        _sort_under_bridges(container)

## Work animations (LLM-691, LLM-719). Only layered villagers carry them;
## an animal keeps standing. A hand mending a well, a
## stall or a fence, or clearing a road, swings a hatchet (chop). A harvest
## picks its motion by the crop (HARVEST_ANIMATIONS, else pick: bog ore is dug
## with the hatchet's swing, as a mattock, LLM-1261, and a tree is felled with it,
## LLM-1527); a bush or a
## tree is reached into, and so is a bush eaten at — any other source eaten at
## picks; drinking at a well hauls its bucket up (crank) or dips into it beside
## the well (kneel), and anywhere else drinks; a villager on a break, or anyone
## stopped at an outdoor rest spot, sits (LLM-765). The wright at the equipment job inside
## a business hammers (LLM-1718); the two mills give him places and more tools.
const SERVICE_ANIMATION := "smith"
## The wright's tools at that job, by pose: hammer, tongs, rag. Not among WORK_ANIMATIONS:
## the Bloomery's own work (furnace_work.gd) has the same poses.
const SERVICE_ANIMATIONS := ["smith", "tongs", "wipe"]
const WORK_ANIMATIONS := ["chop", "scythe", "pull", "pick", "reach", "drink", "kneel", "crank", "sit", "milk"]
const HARVEST_ANIMATIONS := {"wheat": "scythe", "carrots": "pull",
    "blueberries": "reach", "raspberries": "reach", "sage": "reach", "apples": "reach",
    "bog_ore": "chop", ForestTree.YIELD: "chop"}
## The need a rest spot (the Picnic Area, a Shade Tree) eases.
const REST_NEED := "tiredness"

## The work animation for the container's current activity, or "" for none.
## Harvest and refresh read the worked object's refresh rows (crop, and eat vs
## drink vs rest); with the object not on hand yet they fall back to pick and
## drink, and _reaim_work_on corrects it once the object is drawn.
func _work_animation(container: Node2D) -> String:
    match str(container.get_meta("source_activity_kind", "")):
        "repair":
            return "chop"
        "service":
            return SERVICE_ANIMATION
        "harvest":
            return str(HARVEST_ANIMATIONS.get(_worked_refresh(container, "gather_item"), "pick"))
        "milk":
            return "milk"
        "refresh":
            var need := _worked_refresh(container, "attribute")
            if need == REST_NEED:
                return "sit"
            if need == "hunger":
                return "reach" if HARVEST_ANIMATIONS.get(_worked_refresh(container, "gather_item"), "") == "reach" else "pick"
            if container.has_meta("well_drink_at"):
                return "crank" if _hauling(container) else "kneel"
            return "drink"
        "pitch", "strike":
            var into := (Time.get_ticks_msec() - int(container.get_meta("source_activity_beat_msec", 0))) / 1000.0
            return Camp.motion(str(container.get_meta("source_activity_kind", "")),
                str(container.get_meta("source_activity_beat", "")), into)
    if str(container.get_meta("dormant", "")) == "resting":
        return "sit"
    if _rest_spot(container) != null:
        return "sit"
    return ""

## The rest spot whose loiter pin the container stands still at, or null. The
## engine eases tiredness there for as long as the actor stays (the object
## dwell), past the short refresh on arrival, so the sitter stays seated until
## they walk off. The pin rule is the engine's ResolveLoiteringObject, as the
## stall window's (StallScenes): the nearest named object's pin within one
## tile, the lower id on a tie — a nearer pin of another kind is not a rest.
func _rest_spot(container: Node2D) -> Node2D:
    if container.has_meta("walking") or bool(container.get_meta("inside", false)):
        return null
    var tile := StallScenes.standing_tile(container)
    var best: Node2D = null
    var best_id := ""
    var best_d := 2
    for id in placed_objects:
        var node: Node2D = placed_objects[id]
        if not is_instance_valid(node) or str(node.get_meta("display_name", "")) == "":
            continue
        var pin := StallScenes.pin_tile(node)
        var d := maxi(absi(tile.x - pin.x), absi(tile.y - pin.y))
        if d < best_d or (d == best_d and best != null and str(id) < best_id):
            best = node
            best_id = str(id)
            best_d = d
    if best == null:
        return null
    var rows = best.get_meta("refreshes", [])
    if rows is Array:
        for row in rows:
            if row is Dictionary and str(row.get("attribute", "")) == REST_NEED:
                return best
    return null

## The `field` (gather_item, attribute) of the first refresh row of the worked
## object that sets it, or "". A well has two rows: the drink and the water carry.
func _worked_refresh(container: Node2D, field: String) -> String:
    var target: Node2D = placed_objects.get(str(container.get_meta("source_activity_object_id", "")), null)
    if target == null:
        return ""
    var rows = target.get_meta("refreshes", [])
    if not (rows is Array):
        return ""
    for row in rows:
        if row is Dictionary and str(row.get(field, "")) != "":
            return str(row.get(field, ""))
    return ""

## The well the container is drinking at, or "": a refresh at an object that
## is a well (WellBucket.is_well) and eases thirst. One visit is many drinks: the
## engine sends each next one in place of an end, so they stay at the bucket until
## the thirst is gone (LLM-1694).
func _well_drink_target(container: Node2D) -> String:
    if str(container.get_meta("source_activity_kind", "")) != "refresh":
        return ""
    var id := str(container.get_meta("source_activity_object_id", ""))
    var well: Node2D = placed_objects.get(id, null)
    if well == null or not is_instance_valid(well) or not WellBucket.is_well(well):
        return ""
    return id if _worked_refresh(container, "attribute") == "thirst" else ""

## Keep the container's place among a well's drinkers ("well_drink_at") in step
## with its activity. The first there while the bucket is down hauls it up
## (_haul_bucket), then drinks. A drinker who stops lowers the bucket if they were
## the last, or were still hauling it: then the next one there hauls it up.
func _sync_well_drink(container: Node2D) -> void:
    var was := str(container.get_meta("well_drink_at", ""))
    var now := _well_drink_target(container)
    if was == now:
        if now != "":
            _haul_bucket(container, now)
        return
    if was != "":
        _drop_haul(container, was)
    if now == "":
        container.remove_meta("well_drink_at")
    else:
        container.set_meta("well_drink_at", now)
    container.remove_meta("well_place")
    if was != "":
        _settle_well_bucket(was)
        _reaim_well_drinkers(was, container)
    if now != "":
        _haul_bucket(container, now)

## Have this drinker bring the well's bucket up, unless it is up or on its way.
func _haul_bucket(container: Node2D, now: String) -> void:
    var bucket = _well_bucket(now)
    if bucket == null or bucket.is_up():
        return
    # The hauler has the place beside the crank, and hauls once they have walked
    # up to it.
    bucket.hauler = container
    if not _well_taken(container).has(0):
        container.set_meta("well_place", 0)
    bucket.raise(_well_walk_seconds(container, now))

## The well's bucket is up: the hauler drinks, and so do those who came while it
## was rising.
func _on_bucket_up(well_id: String) -> void:
    _reaim_well_drinkers(well_id, null)

## A drinker leaving the well while still hauling lets the bucket back down.
func _drop_haul(container: Node2D, well_id: String) -> void:
    if _hauling(container):
        placed_objects[well_id].get_node("WellBucket").lower()

## Whether the drinker is still bringing the well's bucket up.
func _hauling(container: Node2D) -> bool:
    var well: Node2D = placed_objects.get(str(container.get_meta("well_drink_at", "")), null)
    var bucket = well.get_node_or_null("WellBucket") if well != null and is_instance_valid(well) else null
    return bucket != null and bucket.hauler == container

## Draw everyone else at the well again: one who left may free a place for
## someone waiting (_well_place).
func _reaim_well_drinkers(well_id: String, except: Node2D) -> void:
    for npc_id in placed_npcs:
        var c: Node2D = placed_npcs[npc_id]
        if is_instance_valid(c) and c != except and str(c.get_meta("well_drink_at", "")) == well_id:
            _apply_activity_animation(c)

## The place round the well this drinker has (WellBucket.PLACES), taken when they
## start and kept until they stop; -1 while every place is taken.
func _well_place(container: Node2D, well: Node2D) -> int:
    var have := int(container.get_meta("well_place", -1))
    if have >= 0:
        return have
    have = WellBucket.free_place(well, container.position, _well_taken(container))
    container.set_meta("well_place", have)
    return have

## The places the others at this drinker's well have.
func _well_taken(container: Node2D) -> Array:
    var taken := []
    for npc_id in placed_npcs:
        var c: Node2D = placed_npcs[npc_id]
        if is_instance_valid(c) and c != container and str(c.get_meta("well_drink_at", "")) == str(container.get_meta("well_drink_at", "")):
            taken.append(int(c.get_meta("well_place", -1)))
    return taken

## How many are drinking at the well.
func _well_drinkers(well_id: String) -> int:
    var n := 0
    for npc_id in placed_npcs:
        var c: Node2D = placed_npcs[npc_id]
        if is_instance_valid(c) and str(c.get_meta("well_drink_at", "")) == well_id:
            n += 1
    return n

## Lower the well's bucket once nobody is drinking there.
func _settle_well_bucket(well_id: String) -> void:
    var well: Node2D = placed_objects.get(well_id, null)
    if well == null or not is_instance_valid(well):
        return
    var bucket = well.get_node_or_null("WellBucket")
    if bucket != null:
        bucket.check_drinkers()

## The well's bucket, made the first time a drinker comes to it. null when the
## well has no art.
func _well_bucket(well_id: String):
    var well: Node2D = placed_objects.get(well_id, null)
    if well == null or not is_instance_valid(well):
        return null
    var bucket = WellBucket.of(well, _well_drinkers.bind(well_id))
    if bucket != null:
        bucket.risen = _on_bucket_up.bind(well_id)
    return bucket

## Play the work animation of the container's in-flight source activity (or
## its outdoor rest), or drop a finished one back to idle. The activity closes
## when its actor commits a move and the walk owns the sprite from then on, so a
## clear only reverts a sprite still on a work animation — whichever frame
## arrives first.
func _apply_activity_animation(container: Node2D) -> void:
    # The tooltip's "Eating" / "Drinking" reads this, for every sprite.
    container.set_meta("source_activity_need", _worked_refresh(container, "attribute"))
    # Read before the sync below drops it: a drinker done at a well walks back.
    # So does he who has cut up a tree: he can be far along the trunk.
    var was_at_well := container.has_meta("well_drink_at") or container.has_meta("at_felled_tree")
    # The well's bucket comes up for any drinker, whatever their sprite.
    _sync_well_drink(container)
    var sprite := _npc_sprite(container)
    if sprite == null or sprite.sprite_frames == null:
        return
    var facing := str(container.get_meta("facing", "south"))
    # Read and dropped before any of the returns below; the equipment job sets it again.
    var served := _shows_service(container, sprite)
    container.remove_meta("servicing")
    var work := _work_animation(container)
    var lying := _felled_tree_of(container)
    if lying != null and sprite.sprite_frames.has_animation("east_chop"):
        _pose_at_felled_tree(container, sprite, lying)
        return
    if container.has_meta("at_felled_tree"):
        container.remove_meta("at_felled_tree")
        sprite.z_index = 0
    if work == "sit" and sprite.animation.ends_with("_walk"):
        # A walk owns the sprite; a rest flag that has not caught up never sits a walker.
        return
    if work == "milk":
        # LLM-797: the pose is drawn side-on only (east, and west mirrored), so
        # kneel toward the cow's side — whichever way she stands from the milker.
        var cow: Node2D = placed_npcs.get(str(container.get_meta("source_activity_animal_id", "")), null)
        if cow != null and is_instance_valid(cow):
            facing = "west" if cow.position.x < container.position.x else "east"
        elif facing != "west":
            facing = "east"
        if sprite.sprite_frames.has_animation(facing + "_milk"):
            container.set_meta("facing", facing)
            play_npc_animation(container, facing, "milk")
            _step_work_sprite(sprite, Vector2.ZERO)
            return
    if work == SERVICE_ANIMATION:
        if container.has_meta("walking"):
            return      # the walk in is still drawn; npc_arrived comes through here again
        # Drawn side-on only.
        facing = "west" if facing == "west" else "east"
        if sprite.sprite_frames.has_animation(facing + "_" + work):
            container.set_meta("facing", facing)
            container.set_meta("servicing", true)
            play_npc_animation(container, facing, work)
            _step_work_sprite(sprite, Vector2.ZERO)
            return
    if work == "reach":
        # Drawn side-on only: turn to the bush's side and step the drawn sprite
        # in so the hands land on it. No bush on hand keeps a side facing.
        if facing != "west":
            facing = "east"
        var reach := _work_aim(container, sprite, WorkAim.reach_points(sprite), WorkAim.REACH_FACINGS)
        if not reach.is_empty():
            facing = str(reach["facing"])
        if sprite.sprite_frames.has_animation(facing + "_reach"):
            container.set_meta("facing", facing)
            play_npc_animation(container, facing, "reach")
            _step_work_sprite(sprite, reach.get("step", Vector2.ZERO))
            return
    if work in ["kneel", "crank"] and container.has_meta("well_drink_at"):
        # A drinker's tile can be a tile or two out from the well: they walk the
        # rest, then haul, or drink with the dipper, beside it.
        var well: Node2D = placed_objects.get(str(container.get_meta("well_drink_at")), null)
        var at := _well_aim(container, well)
        if at.get("waiting", false):
            # Every place is taken: wait, looking at the well.
            facing = facing_from_vec(well.position - container.position)
            container.set_meta("facing", facing)
            play_npc_animation(container, facing, "idle")
            _step_work_sprite(sprite, Vector2.ZERO)
            return
        facing = str(at.get("facing", facing))
        if sprite.sprite_frames.has_animation(facing + "_" + work):
            var step: Vector2 = at.get("step", Vector2.ZERO)
            if _walk_to_well(container, sprite, step):
                return
            container.set_meta("facing", facing)
            # Nothing to drink yet while someone else is bringing the bucket up.
            var bucket = well.get_node_or_null("WellBucket") if well != null else null
            var rising: bool = bucket != null and bucket.state == WellBucket.State.RISING
            play_npc_animation(container, facing, "idle" if work == "kneel" and rising else work)
            _step_work_sprite(sprite, step)
            return
    if work != "" and work != "chop" and work != "reach" and sprite.sprite_frames.has_animation(facing + "_" + work):
        # Face the worked object, or the rest spot (a break away from one keeps
        # its facing). Only the chop steps in to land its blow.
        var target: Node2D = placed_objects.get(str(container.get_meta("source_activity_object_id", "")), null)
        if target == null and work == "sit":
            target = _rest_spot(container)
        # A camp beat (LLM-798) faces the piece being set down or taken up,
        # which may not be on the map yet.
        var point = container.get_meta("source_activity_target") if container.has_meta("source_activity_target") else null
        if point is Vector2 and Camp.is_camp_work(str(container.get_meta("source_activity_kind", ""))):
            var toward := facing_from_vec(point - container.position)
            if sprite.sprite_frames.has_animation(toward + "_" + work):
                facing = toward
                container.set_meta("facing", facing)
        elif target != null:
            var rect := object_map_rect(target)
            var at := rect.get_center() if rect.has_area() else target.position
            var toward := facing_from_vec(at - container.position)
            if sprite.sprite_frames.has_animation(toward + "_" + work):
                facing = toward
                container.set_meta("facing", facing)
        play_npc_animation(container, facing, work)
        _step_work_sprite(sprite, Vector2.ZERO)
        return
    if work == "chop" and sprite.sprite_frames.has_animation(facing + "_" + work):
        # LLM-743: turn toward the work and step the drawn sprite in so the
        # axe lands on it. No target on hand (not loaded yet, or an old
        # engine) keeps the walk's facing and the stand tile.
        var aim := _work_aim(container, sprite)
        if not aim.is_empty() and sprite.sprite_frames.has_animation(str(aim["facing"]) + "_" + work):
            facing = str(aim["facing"])
            container.set_meta("facing", facing)
        elif facing == "north" and sprite.sprite_frames.has_animation("east_" + work):
            # No target to aim at: still never the north chop (WorkAim.AIM_FACINGS).
            facing = "east"
            container.set_meta("facing", facing)
        play_npc_animation(container, facing, work)
        _step_work_sprite(sprite, aim.get("step", Vector2.ZERO))
        _watch_work_strikes(container, sprite)
        return
    if _walk_back_from_well(container, sprite, was_at_well):
        return
    _step_work_sprite(sprite, Vector2.ZERO)
    if served or _is_work_animation(sprite):
        if _at_counter(container):
            facing = COUNTER_FACING
            container.set_meta("facing", facing)
        play_npc_animation(container, facing, "idle")

## Whether the container is the wright at his equipment job in that structure (the engine's
## "service", LLM-1092).
func services(container: Node2D, structure_id: String) -> bool:
    return str(container.get_meta("source_activity_kind", "")) == "service" \
        and str(container.get_meta("source_activity_object_id", "")) == structure_id

## The pose of somebody whom a mill's own node (cider_work.gd, saw_work.gd) lets go: they
## stand, or hammer while the equipment job still goes on.
func pose_let_go(container: Node2D) -> void:
    if str(container.get_meta("source_activity_kind", "")) == "service":
        _apply_activity_animation(container)
        return
    container.set_meta("facing", "south")
    play_npc_animation(container, "south", "idle")

## Whether the sprite still shows the equipment job: a walk that has begun does not.
func _shows_service(container: Node2D, sprite: AnimatedSprite2D) -> bool:
    return container.has_meta("servicing") \
        and SERVICE_ANIMATIONS.any(func(kind): return sprite.animation.ends_with("_" + str(kind)))

func _is_work_animation(sprite: AnimatedSprite2D) -> bool:
    for kind in WORK_ANIMATIONS:
        if sprite.animation.ends_with("_" + str(kind)):
            return true
    return false

## Seconds a repairer takes to step in to the work, or back out.
const WORK_STEP_TIME := 0.25
## The farthest a repairer is drawn from their stand tile, in tiles.
const WORK_MAX_STEP_TILES := 1.5

## The facing and drawn step that land this container's axe (or the facing's
## point in points; the sprite's strike points when empty) on the thing it is
## working (WorkAim.aim), or {} when that is not on hand.
func _work_aim(container: Node2D, sprite: AnimatedSprite2D,
        points: Dictionary = {}, facings: Array = WorkAim.AIM_FACINGS) -> Dictionary:
    var target := _work_target(container)
    if target == null:
        return {}
    if points.is_empty():
        points = WorkAim.strike_points(sprite)
    var rect := object_map_rect(target)
    var wood := object_map_wood(target)
    if ForestTree.stage(str(target.get_meta("current_state", ""))) > 0 \
            and _worked_refresh(container, "gather_item") == ForestTree.YIELD:
        # A tree is cut at the trunk, not at the nearest leaf, and from the side that it
        # will not fall to.
        facings = ["east" if FelledTree.side_of(self, target) > 0 else "west"]
        rect = Rect2(target.position + ForestTree.TRUNK.position, ForestTree.TRUNK.size)
        wood = PackedVector2Array()
    return WorkAim.aim(container.position, rect, sprite.scale.x, WORK_MAX_STEP_TILES * VillageApi.tile_size, points, facings, wood)

## A well drinker this close to their place (px) steps to it; farther, they walk.
const WELL_WALK_MIN := 10.0

## The facing and drawn step that put a drinker in their place round the well, or
## {waiting: true} while they have none. {} when the well is not on hand.
func _well_aim(container: Node2D, well: Node2D) -> Dictionary:
    if well == null or not is_instance_valid(well):
        return {}
    var i := _well_place(container, well)
    if i < 0:
        return {"waiting": true}
    var place: Dictionary = WellBucket.place(well, i)
    if i == 0 and _hauling(container):
        place = WellBucket.crank_place(well)
    return {"facing": place["facing"], "step": (place["at"] as Vector2) - container.position}

## Walk the drawn villager to their place beside the well, then start again:
## true while they are on the way. Off the tree (tests) nobody walks.
func _walk_to_well(container: Node2D, sprite: AnimatedSprite2D, step: Vector2) -> bool:
    if not is_inside_tree():
        return false
    var base: Vector2 = sprite.get_meta("work_base", sprite.position)
    var left := base + step - sprite.position
    if left.length() < WELL_WALK_MIN:
        return false
    if sprite.get_meta("well_walk", Vector2.INF) == step:
        return true
    sprite.set_meta("work_base", base)
    sprite.set_meta("well_walk", step)
    sprite.remove_meta("well_walk_back")
    if sprite.has_meta("work_tween"):
        var old = sprite.get_meta("work_tween")
        if old is Tween and old.is_valid():
            old.kill()
    play_npc_animation(container, facing_from_vec(left), "walk")
    var tween := sprite.create_tween()
    tween.tween_property(sprite, "position", base + step, left.length() / VillageApi.walk_speed_px_per_s())
    tween.tween_callback(func() -> void:
        sprite.remove_meta("well_walk")
        _apply_activity_animation(container))
    sprite.set_meta("work_tween", tween)
    return true

## A drinker done at a well walks back to the tile they stand on (LLM-1231): the
## walk up to the crank or their place can be a few tiles, and the short ease
## every other work uses (_step_work_sprite) read as a slide over that. True
## while on the way; a step back shorter than WELL_WALK_MIN is left to the ease.
## A walk on the map owns the sprite in either order: one already under way
## leaves the way back to the ease (no turn, no walk of its own), and one that
## starts later ends this walk (end_well_walk_back).
func _walk_back_from_well(container: Node2D, sprite: AnimatedSprite2D, was_at_well: bool) -> bool:
    if sprite.has_meta("well_walk_back"):
        return true
    if not was_at_well or not sprite.has_meta("work_base") or container.has_meta("walking"):
        return false
    var base: Vector2 = sprite.get_meta("work_base")
    var left := base - sprite.position
    if left.length() < WELL_WALK_MIN:
        return false
    sprite.remove_meta("well_walk")
    if sprite.has_meta("work_tween"):
        var old = sprite.get_meta("work_tween")
        if old is Tween and old.is_valid():
            old.kill()
    var facing := facing_from_vec(left)
    container.set_meta("facing", facing)
    play_npc_animation(container, facing, "walk")
    var tween := sprite.create_tween()
    tween.tween_property(sprite, "position", base, left.length() / VillageApi.walk_speed_px_per_s())
    tween.tween_callback(func() -> void:
        sprite.remove_meta("well_walk_back")
        sprite.remove_meta("work_base")
        # A walk on the map that began meanwhile owns the sprite now.
        if not container.has_meta("walking"):
            play_npc_animation(container, str(container.get_meta("facing", facing)), "idle"))
    sprite.set_meta("work_tween", tween)
    sprite.set_meta("well_walk_back", true)
    return true

## A walk on the map is starting (event_client._on_npc_walking): it takes the
## sprite over from a walk back from a well still on its way, easing the rest of
## the way back onto the container while the map walk animates.
func end_well_walk_back(container: Node2D) -> void:
    var sprite := _npc_sprite(container)
    if sprite != null and sprite.has_meta("well_walk_back"):
        _step_work_sprite(sprite, Vector2.ZERO)

## How long that walk takes, seconds.
func _well_walk_seconds(container: Node2D, well_id: String) -> float:
    if not is_inside_tree():
        return 0.0
    var length := (_well_aim(container, placed_objects.get(well_id, null)).get("step", Vector2.ZERO) as Vector2).length()
    return length / VillageApi.walk_speed_px_per_s() if length >= WELL_WALK_MIN else 0.0

## What the swing lands on: the worked object's debris overlay when it has one
## (a damaged business's storm branches or split boards, drawn attached to the
## building — the building itself is too big to be the mark), else the object.
## null when the object is not on hand.
func _work_target(container: Node2D) -> Node2D:
    var target: Node2D = placed_objects.get(str(container.get_meta("source_activity_object_id", "")), null)
    if target == null:
        return null
    for child in target.get_children():
        if child is Node2D and child.has_meta("asset_id"):
            var tags = child.get_meta("tags", [])
            if tags is Array and tags.has("debris"):
                return child
    return target

## Ease the drawn sprite to `step` from where it was built to stand (its anchor
## offset, kept as the "work_base" meta while stepped). A zero step eases back
## and drops the meta.
func _step_work_sprite(sprite: AnimatedSprite2D, step: Vector2) -> void:
    if sprite.has_meta("well_walk"):
        sprite.remove_meta("well_walk")
    sprite.remove_meta("well_walk_back")
    if not sprite.has_meta("work_base"):
        if step == Vector2.ZERO:
            return
        sprite.set_meta("work_base", sprite.position)
    var base: Vector2 = sprite.get_meta("work_base")
    if sprite.has_meta("work_tween"):
        var old = sprite.get_meta("work_tween")
        if old is Tween and old.is_valid():
            old.kill()
    var tween := sprite.create_tween()
    tween.tween_property(sprite, "position", base + step, WORK_STEP_TIME)
    if step == Vector2.ZERO:
        tween.tween_callback(sprite.remove_meta.bind("work_base"))
    sprite.set_meta("work_tween", tween)

## Re-aim everyone working obj_id — an actor drawn before the object it works
## (snapshot order, an object re-rendered) chops from the stand tile until then.
func _reaim_work_on(obj_id: String) -> void:
    for npc_id in placed_npcs:
        var container: Node2D = placed_npcs[npc_id]
        if is_instance_valid(container) and str(container.get_meta("source_activity_object_id", "")) == obj_id:
            _apply_activity_animation(container)

## Throw chips off each blow: once per sprite, follow its frames and, on a
## chop's strike frame, burst chips where the axe lands — only when it lands on
## the work (no target on hand, or a capped step short of a distant one, throws
## nothing).
func _watch_work_strikes(container: Node2D, sprite: AnimatedSprite2D) -> void:
    if sprite.has_meta("work_strikes"):
        return
    sprite.set_meta("work_strikes", true)
    sprite.frame_changed.connect(_on_work_frame.bind(container, sprite))

func _on_work_frame(container: Node2D, sprite: AnimatedSprite2D) -> void:
    if not is_instance_valid(container) or not is_instance_valid(sprite):
        return
    if sprite.frame != WorkAim.STRIKE_FRAME or not sprite.animation.ends_with("_chop"):
        return
    var target := _work_target(container)
    if target == null:
        return
    var facing := str(container.get_meta("facing", "south"))
    var step := Vector2.ZERO
    if sprite.has_meta("work_base"):
        step = sprite.position - (sprite.get_meta("work_base") as Vector2)
    var at := WorkAim.strike_point(Vector2.ZERO, step, facing, sprite.scale.x, WorkAim.strike_points(sprite))
    var forest := _worked_refresh(container, "gather_item") == ForestTree.YIELD
    if not forest and not _blow_lands(target, container.position + at):
        return
    var chips := WorkChipsScript.new()
    chips.position = at
    chips.z_index = 1
    container.add_child(chips)
    chips.burst(WorkChipsScript.palette(_work_target_name(target)), -WorkAim.FACING_DIR.get(facing, Vector2.DOWN))
    if forest:
        play_sound_at("axe_chop", target.global_position)
        if not target.has_node(FELLED_TREE):
            _shudder(target)
    # Driving a tent peg (LLM-798) knocks.
    if str(container.get_meta("source_activity_kind", "")) == "pitch":
        Sound.play("hammer_miss")

## A puff of dust off a tent as it stands up from its bundle (LLM-798).
func camp_tent_raised(node: Node2D) -> void:
    puff_of_dust(node)

## Dust to both sides of a thing that lands or stands up.
func puff_of_dust(node: Node2D) -> void:
    if not is_instance_valid(node):
        return
    for side in [Vector2.LEFT, Vector2.RIGHT]:
        var puff := WorkChipsScript.new()
        puff.z_index = 1
        node.add_child(puff)
        puff.burst(WorkChipsScript.DUST, side)

## The swing's target's name for the chip colours: storm debris is branches,
## worn debris split boards; anything else its display name, else its asset's.
func _work_target_name(target: Node2D) -> String:
    var tags = target.get_meta("tags", [])
    if tags is Array and tags.has("debris"):
        return "branch" if str(target.get_meta("current_state", "")) == "storm" else "boards"
    var asset: Dictionary = Catalog.assets.get(str(target.get_meta("asset_id", "")), {})
    return str(target.get_meta("display_name", "")) + " " + str(asset.get("name", ""))

## The opaque part of a placed object's sprite in world px: the hit rect
## (compute_object_hit_rect) cut to the pixels that are drawn, so a big sprite's
## transparent margin does not hold a repairer off. The hit rect when the
## texture cannot be read.
var _opaque_rects: Dictionary = {}

func object_visible_rect(container: Node2D) -> Rect2:
    var sprite_node: Node2D = null
    for child in container.get_children():
        if child is Sprite2D or child is AnimatedSprite2D:
            sprite_node = child
            break
    if sprite_node == null:
        return Rect2()
    var full := compute_object_hit_rect(container, sprite_node)
    var tex: Texture2D = null
    if sprite_node is Sprite2D:
        tex = sprite_node.texture
    elif sprite_node.sprite_frames != null and sprite_node.sprite_frames.has_animation(sprite_node.animation):
        tex = sprite_node.sprite_frames.get_frame_texture(sprite_node.animation, sprite_node.frame)
    if not full.has_area() or tex == null:
        return full
    var key := tex.get_instance_id()
    if not _opaque_rects.has(key):
        var img := tex.get_image()
        _opaque_rects[key] = img.get_used_rect() if img != null and not img.is_empty() and not img.is_compressed() else Rect2i()
    var used: Rect2i = _opaque_rects[key]
    if not used.has_area():
        return full
    var px := full.size / tex.get_size()
    return Rect2(full.position + Vector2(used.position) * px, Vector2(used.size) * px)

## object_visible_rect in map coordinates (where actors stand): an attached
## overlay is drawn as a child of its parent object, so its position is
## relative to the parent until the parents' positions are added.
func object_map_rect(container: Node2D) -> Rect2:
    var rect := object_visible_rect(container)
    rect.position += _map_offset(container)
    return rect

## What to add to a placed object's own coordinates to put them on the map:
## the positions of the objects it is attached to.
func _map_offset(container: Node2D) -> Vector2:
    var offset := Vector2.ZERO
    var parent := container.get_parent()
    while parent is Node2D and parent.has_meta("asset_id"):
        offset += (parent as Node2D).position
        parent = parent.get_parent()
    return offset

## Per texture and inset: the texture's drawing (WorkAim.drawing) and the
## texels a blow may land on (WorkAim.wood_texels), each read once; {} for a
## texture that cannot be read.
var _wood_texels: Dictionary = {}

## A placed object's sprite as wood: {drawing, texels, origin, texel} —
## the cached drawing and wood texels of its current texture, the map point of
## texel (0, 0) and the world px per texel. {} when the texture cannot be read.
func _object_wood(container: Node2D) -> Dictionary:
    var sprite_node: Node2D = null
    for child in container.get_children():
        if child is Sprite2D or child is AnimatedSprite2D:
            sprite_node = child
            break
    if sprite_node == null:
        return {}
    var full := compute_object_hit_rect(container, sprite_node)
    var tex: Texture2D = null
    if sprite_node is Sprite2D:
        tex = sprite_node.texture
    elif sprite_node.sprite_frames != null and sprite_node.sprite_frames.has_animation(sprite_node.animation):
        tex = sprite_node.sprite_frames.get_frame_texture(sprite_node.animation, sprite_node.frame)
    if not full.has_area() or tex == null:
        return {}
    var px := full.size / tex.get_size()
    var inset := maxi(0, roundi(WorkAim.BITE / px.x))
    var key := "%d/%d" % [tex.get_instance_id(), inset]
    if not _wood_texels.has(key):
        var img := tex.get_image()
        if img == null or img.is_empty() or img.is_compressed():
            _wood_texels[key] = {}
        else:
            var d := WorkAim.drawing(img)
            _wood_texels[key] = {"drawing": d, "texels": WorkAim.wood_texels(d, inset)}
    var cached: Dictionary = _wood_texels[key]
    if cached.is_empty():
        return {}
    return {"drawing": cached["drawing"], "texels": cached["texels"],
        "origin": full.position + _map_offset(container), "texel": px}

## Where on a placed object a blow lands, in map coordinates: its drawn pixels,
## WorkAim.BITE inside the drawing (WorkAim.wood_texels). Empty when the
## texture cannot be read or draws nothing; the aim then takes object_map_rect.
func object_map_wood(container: Node2D) -> PackedVector2Array:
    var wood := _object_wood(container)
    var points := PackedVector2Array()
    if wood.is_empty():
        return points
    var texels: PackedVector2Array = wood["texels"]
    var origin: Vector2 = wood["origin"]
    var px: Vector2 = wood["texel"]
    points.resize(texels.size())
    for i in texels.size():
        points[i] = origin + texels[i] * px
    return points

## Whether a blow at hit (map coordinates) lands on target: on a drawn pixel
## of its sprite, else (texture unreadable) within WorkAim.BITE of its visible
## rect. A frame that draws nothing takes no blow.
func _blow_lands(target: Node2D, hit: Vector2) -> bool:
    var wood := _object_wood(target)
    if wood.is_empty():
        return object_map_rect(target).grow(WorkAim.BITE).has_point(hit)
    return WorkAim.on_drawing(wood["drawing"], (hit - (wood["origin"] as Vector2)) / (wood["texel"] as Vector2))

## Whether the sprite this container renders carries the waterfowl behavior
## (LLM-579). Behaviors arrive on the sprite payload and are stashed as meta
## at render/swap time.
func _npc_is_waterfowl(container: Node2D) -> bool:
    var behaviors = container.get_meta("behaviors", [])
    return behaviors is Array and behaviors.has("waterfowl")

## Per-sprite draw scale from the sprite payload (LLM-580). Guards absent /
## zero (a sprite minted before the migration, or a test fixture) back to the
## historical 2x default.
func _sprite_render_scale(sprite_data: Dictionary) -> float:
    var s: float = float(sprite_data.get("render_scale", 2.0))
    return s if s > 0.0 else 2.0

## Per-sprite feet line from the sprite payload (LLM-742): the fraction of the
## frame height where the art's feet sit. Villager sheets stand at 0.9; the
## livestock sheets leave empty rows under the hooves, so they carry their own
## or the animal draws north of where it stands. Guards absent / out of range
## back to 0.9.
func _sprite_anchor_y(sprite_data: Dictionary) -> float:
    var a: float = float(sprite_data.get("anchor_y", 0.9))
    return a if a > 0.0 and a <= 1.0 else 0.9

## Whether this container's sprite carries a SLOW-WALK behavior: waterfowl
## (LLM-580) or grazer (LLM-639). Both advance every 2nd engine locomotion
## tick, so the client lerps them at the matching half speed.
func _npc_is_slow_walker(container: Node2D) -> bool:
    var behaviors = container.get_meta("behaviors", [])
    return behaviors is Array and (behaviors.has("waterfowl") or behaviors.has("grazer"))

## Interpolation speed factor for this NPC's walk legs (LLM-580). Slow walkers
## (waterfowl, grazers) advance every 2nd engine locomotion tick, so the client
## lerps them at the matching 1/2 of walk_speed_px_per_s — the two sides MUST
## stay in lockstep (engine/sim/waterfowl.go WaterfowlStepDivisor and
## grazer.go GrazerStepDivisor), the same contract shape as
## LOCOMOTION_TICK_SECONDS. Everyone else is 1.0.
func npc_walk_speed_factor(container: Node2D) -> float:
    return 0.5 if _npc_is_slow_walker(container) else 1.0

## Terrain type under a world-pixel position — shallow (5) or deep (6) water
## means a waterfowl floats there. Same map_data the terrain renderer draws.
func _is_water_at(world_pos: Vector2) -> bool:
    var terrain: int = terrain_at(world_pos)
    return terrain == 5 or terrain == 6

## The terrain type (terrain.gd) under a world position, or -1 off the map or
## before the map has loaded.
func terrain_at(world_pos: Vector2) -> int:
    if map_data.is_empty():
        return -1
    var tile: Vector2i = VillageApi.world_to_tile(world_pos)
    var ax: int = tile.x - first_tile.x
    var ay: int = tile.y - first_tile.y
    if ax < 0 or ax >= map_width or ay < 0 or ay >= map_height:
        return -1
    return map_data[ay][ax]

# Ground-decal cells (column, row) in a duck sheet, in its own frames: two
# ripple frames and the shadow, beside the one standing frame facing south
# (tools/char-art/animalpack.py; every plumage carries the same decals).
const _DECAL_RIPPLE_CELLS := [Vector2(3, 4), Vector2(4, 4)]
const _DECAL_SHADOW_CELL := Vector2(5, 4)

## Build (or rebuild) the ground decal under a waterfowl container; remove it
## when the sprite isn't a waterfowl (a live sprite swap duck -> villager).
## The decal is a sibling AnimatedSprite2D named "GroundDecal" at z_index -1,
## so it draws beneath the character at ground level; every sprite lookup in
## the client skips it by name.
func _ensure_ground_decal(container: Node2D, sprite_data: Dictionary, sheet: Texture2D) -> void:
    var existing = container.get_node_or_null("GroundDecal")
    if not _npc_is_waterfowl(container):
        if existing != null:
            existing.queue_free()
        # Erase the surface state, not just gate it: a stale on_water could
        # otherwise survive a duck -> villager -> duck round trip (code_review).
        if container.has_meta("on_water"):
            container.remove_meta("on_water")
            container.z_index = OBJECT_Z  # it may have been under a bridge
        return
    if existing != null:
        # Out of the tree now, so the rebuilt decal keeps the name every
        # sprite lookup skips it by (see the speech bubble for the same trap).
        container.remove_child(existing)
        existing.queue_free()
    var fw: int = int(sprite_data.get("frame_width", 32))
    var fh: int = int(sprite_data.get("frame_height", 32))
    var cell := Vector2(fw, fh)
    var frames := SpriteFrames.new()
    frames.add_animation("ripple")
    frames.set_animation_speed("ripple", 2.0)
    frames.set_animation_loop("ripple", true)
    for at in _DECAL_RIPPLE_CELLS:
        var atlas := AtlasTexture.new()
        atlas.atlas = sheet
        atlas.region = Rect2(at * cell, cell)
        frames.add_frame("ripple", atlas)
    frames.add_animation("shadow")
    frames.set_animation_speed("shadow", 1.0)
    var shadow_atlas := AtlasTexture.new()
    shadow_atlas.atlas = sheet
    shadow_atlas.region = Rect2(_DECAL_SHADOW_CELL * cell, cell)
    frames.add_frame("shadow", shadow_atlas)

    var decal := AnimatedSprite2D.new()
    decal.name = "GroundDecal"
    decal.sprite_frames = frames
    decal.centered = false
    var decal_scale: float = _sprite_render_scale(sprite_data)
    decal.scale = Vector2(decal_scale, decal_scale)
    # Same anchor as the character sprite — the decal art occupies the same
    # cell space as the duck pose it sits under.
    decal.position = Vector2(-fw * decal_scale * 0.5, -fh * decal_scale * _sprite_anchor_y(sprite_data))
    decal.z_index = -1
    container.add_child(decal)
    container.move_child(decal, 0)
    _update_ground_decal(container, _is_water_at(container.position))

## Draw a swimming duck below a bridge it overlaps, so it passes under the deck
## and comes out on the other side (LLM-1191). Everywhere else it sorts with the
## villagers. The ripple normally sits one layer below the duck, which here
## would put it under the terrain, so it shares the duck's layer and draws first.
func _sort_under_bridges(container: Node2D) -> void:
    var under := false
    if is_inside_tree() and _is_water_at(container.position):
        var body := _npc_map_rect(container)
        for bridge in get_tree().get_nodes_in_group(BRIDGE_GROUP):
            if object_map_rect(bridge).intersects(body):
                under = true
                break
    var z: int = UNDER_BRIDGE_Z if under else OBJECT_Z
    container.z_index = z
    var decal = container.get_node_or_null("GroundDecal")
    if decal is AnimatedSprite2D:
        decal.z_index = 0 if under else -1

## The map rectangle of an NPC's whole frame where it stands.
func _npc_map_rect(container: Node2D) -> Rect2:
    var sprite := _npc_sprite(container)
    if sprite == null or sprite.sprite_frames == null or not sprite.sprite_frames.has_animation(sprite.animation):
        return Rect2(container.position, Vector2.ZERO)
    var frame: Texture2D = sprite.sprite_frames.get_frame_texture(sprite.animation, sprite.frame)
    var size := frame.get_size() if frame != null else Vector2.ZERO
    return Rect2(container.position + sprite.position, size * sprite.scale)

## Flip the decal between ripple and shadow. No-op without a decal child.
func _update_ground_decal(container: Node2D, on_water: bool) -> void:
    var decal = container.get_node_or_null("GroundDecal")
    if not (decal is AnimatedSprite2D):
        return
    var want := "ripple" if on_water else "shadow"
    if decal.animation != want:
        decal.play(want)

## Each frame, tick any NPC whose "walking" meta is set. Walks along the path
## stored at walk_start time and interpolates position; swaps facing when the
## current leg's direction of travel changes. Arrival cleanup happens in the
## npc_arrived WS handler, not here.
func _process(delta: float) -> void:
    for npc_id in placed_npcs:
        var container: Node2D = placed_npcs[npc_id]
        var cart: Node = carts.led_by(npc_id) if carts != null else null
        if cart != null:
            cart.walk_driver(container, delta)
        elif container.has_meta("walking"):
            _tick_npc_walk(container)
            _show_on_the_way(npc_id, container)
    stall_doors.tick(delta)
    light_ramps.tick(delta)     # before the doors, which take their building's level
    building_doors.tick(delta)
    if seen_ground != null:
        seen_ground.tick(delta) # after the walks
        _ask_seen_ground_when_back()
    outhouse_door.tick(delta)
    watch_hut.tick()
    roaming_fish.tick(delta)

## Test seam (LLM-640): when >= 0, _tick_npc_walk reads this instead of the
## real clock, so the headless harness can assert exact interpolation points
## instead of racing the wall clock. Production never sets it.
var _walk_clock_override_s: float = -1.0

## A traveler comes out of the woods round the village and goes back into them.
func _show_on_the_way(npc_id: String, container: Node2D) -> void:
    if village_edge != null and npc_id.begins_with(VISITOR_ID_PREFIX):
        container.modulate.a = village_edge.seen_on_the_way(container.position)

func _tick_npc_walk(container: Node2D) -> void:
    var walk = container.get_meta("walking")
    var now_s: float = _walk_clock_override_s if _walk_clock_override_s >= 0.0 else Time.get_ticks_msec() / 1000.0
    var elapsed: float = now_s - walk["started_at_s"]
    var remaining: float = elapsed * walk["speed"]

    var prev: Vector2 = walk["start_pos"]
    var path: Array = walk["path"]
    for wp in path:
        var leg_dist: float = prev.distance_to(wp)
        if leg_dist <= 0.01:
            prev = wp
            continue
        if remaining <= leg_dist:
            var t: float = remaining / leg_dist
            container.position = prev.lerp(wp, t)
            var new_facing: String = facing_from_vec(wp - prev)
            if container.get_meta("facing", "") != new_facing:
                container.set_meta("facing", new_facing)
                play_npc_animation(container, new_facing, "walk")
            elif _npc_is_waterfowl(container) and bool(container.get_meta("on_water", false)) != _is_water_at(container.position):
                # Crossed the shoreline mid-leg without turning — swap
                # walk <-> swim (and the decal) even though facing held.
                play_npc_animation(container, new_facing, "walk")
            if _npc_is_waterfowl(container):
                _sort_under_bridges(container)
            return
        remaining -= leg_dist
        prev = wp
    # Past the end — park on the final waypoint.
    container.position = path[path.size() - 1]
    if bool(walk.get("waits", false)):
        # They wait for somebody (event_client._on_npc_way_changed). The walk is
        # still on: npc_way_changed or its end moves them again.
        play_npc_animation(container, String(container.get_meta("facing", "south")), "idle")
        return
    if bool(walk.get("finish_idle", false)):
        # LLM-640: this walk is an arrival's finishing lerp — the endpoint is
        # already authoritative, so the walk owns its own cleanup: clear the
        # meta and drop into idle facing the way it was travelling. Ordinary
        # walks instead wait here for npc_arrived to do the cleanup.
        container.remove_meta("walking")
        # Prefer the arrival's authoritative facing (finish_facing) over the
        # travel-derived meta, mirroring what the snap branch applies; fall
        # back to the direction of travel, then south.
        var idle_facing: String = String(walk.get("finish_facing", ""))
        if idle_facing == "":
            idle_facing = String(container.get_meta("facing", "south"))
        if idle_facing == "":
            idle_facing = "south"
        container.set_meta("facing", idle_facing)
        play_npc_animation(container, idle_facing, "idle")
        # Parked at a rest spot sits (LLM-765).
        _apply_activity_animation(container)

## Paint a terrain cell. The renderer shares map_data; it redoes the tiles
## around the cell.
func paint_terrain(tile_x: int, tile_y: int, terrain_type: int) -> void:
    var ax: int = tile_x - first_tile.x
    var ay: int = tile_y - first_tile.y

    if ax < 0 or ax >= map_width or ay < 0 or ay >= map_height:
        return
    # Until the village's land is here, this is a made-up map (_generate_terrain).
    if terrain_saver != null and (not terrain_saver.loaded or terrain_saver.held):
        return

    if map_data[ay][ax] == terrain_type:
        return
    map_data[ay][ax] = terrain_type
    if terrain_saver != null:
        terrain_saver.painted()
    water_version += 1
    if terrain_renderer != null:
        terrain_renderer.refresh_cell(ax, ay)
    if _edge_timer != null:
        _edge_timer.start()

## Reload terrain from the server. Called on initial load and
## when another client saves terrain changes.
func reload_terrain() -> void:
    _load_terrain()

## Apply a world phase change (LLM-578 rework). Tweens the scalar curve
## position from wherever it is now toward the target pole, with duration
## proportional to the remaining distance — so the full day↔night sweep takes
## the whole PHASE_TRANSITION_DURATION, a mid-transition reversal takes only
## its share, and a duplicate/no-op event (From == To re-emits) moves nothing.
## Pass tween=false to snap (tests / explicit hard-set); forced=true is the
## operator force-phase, which sweeps in seconds instead of an hour so the
## buttons of the settings window visibly respond.
func set_phase(phase: String, tween: bool = true, forced: bool = false) -> void:
    # A repeated night frame (From == To) keeps the night's start.
    if phase == "night" and current_phase != "night":
        night_began_unix = engine_now_unix()
    current_phase = phase
    phase_set.emit()
    if canvas_modulate == null:
        return
    _kill_phase_tween()
    var target := EVENING_END if phase == "night" else 0.0
    if not tween:
        _apply_sky(target)
        return
    _tween_phase_to(target, FORCED_PHASE_TWEEN_DURATION if forced else PHASE_TRANSITION_DURATION)

## Start the position tween toward a pole (0.0, or EVENING_END past the night
## one). full_duration is the whole-curve time; the actual tween runs the
## remaining share of it.
func _tween_phase_to(target: float, full_duration: float) -> void:
    # The dawn starts from full night at the latest, however late the evening.
    var from := maxf(_phase_pos, _evening_pos) if target > 0.0 else _phase_pos
    var distance := absf(target - from)
    if distance < 0.001:
        _apply_sky(target)
        return
    var t := create_tween()
    t.tween_method(_apply_sky, from, target, full_duration * distance)
    _phase_tween = t

## Tween/set target: the sky's place on its curve, and past full night the
## evening's.
func _apply_sky(pos: float) -> void:
    _evening_pos = pos
    _apply_phase_pos(pos)

## Minutes since dusk as the sky has it: 60 at full night, then on to 90. A forced
## night runs them in seconds.
func evening_minutes() -> float:
    return maxf(_phase_pos, _evening_pos) * PHASE_TRANSITION_DURATION / 60.0

## Minutes since dawn as the sky has it: 60 from full day on.
func dawn_minutes() -> float:
    return (1.0 - _phase_pos) * PHASE_TRANSITION_DURATION / 60.0

func _kill_phase_tween() -> void:
    if _phase_tween != null and _phase_tween.is_valid():
        _phase_tween.kill()
    _phase_tween = null

## Record the curve position and paint the sampled color.
func _apply_phase_pos(pos: float) -> void:
    _phase_pos = clampf(pos, 0.0, 1.0)
    if canvas_modulate != null:
        canvas_modulate.color = _sample_phase_curve(_phase_pos)

## How much daylight a room's windows let in now (LLM-1212): 1 at full day,
## 0 at full night, through dusk and dawn as the map's tint goes; a storm
## halves it (STORM_WINDOW_LIGHT). An amount only, not the map's tint: the
## tint would make the light on a room's floor darker than the bare floor.
func window_light() -> float:
    var light := 1.0 - _phase_pos
    if current_weather == "storm":
        light *= STORM_WINDOW_LIGHT
    return light

## Piecewise-linear sample of PHASE_CURVE at pos ∈ [0, 1], with the live
## night colour as the last stop.
func _sample_phase_curve(pos: float) -> Color:
    var segments := PHASE_CURVE.size() - 1
    var scaled := clampf(pos, 0.0, 1.0) * float(segments)
    var i := int(scaled)
    if i >= segments:
        return _curve_stop(segments)
    return _curve_stop(i).lerp(_curve_stop(i + 1), scaled - float(i))

func _curve_stop(i: int) -> Color:
    return _night_color if i == PHASE_CURVE.size() - 1 else PHASE_CURVE[i]

## Take the night colour from a /world read or a night_color_changed frame
## (LLM-842) and re-tint at once. A missing or unparseable value keeps the
## current one.
func apply_night_color(cfg: Dictionary) -> void:
    var raw := str(cfg.get("night_color", ""))
    if raw == "" or not Color.html_is_valid(raw):
        return
    _night_color = Color.html(raw)
    _apply_phase_pos(_phase_pos)

## Position the curve from server truth on load/resync (LLM-578). The server's
## phase is binary, but the world DTO carries when the transition happened —
## so instead of snapping to the pole (the old "nightfall in 2 seconds" on
## every deploy/reconnect/tab-back after dusk), land at the elapsed point on
## the curve and tween the remainder in step with clients that watched the
## whole sunset. Both timestamps are server clocks, so client skew is moot.
## Falls back to the pole snap when last_transition_at is absent (fresh world)
## or unparseable — the pre-LLM-578 behavior.
func sync_phase_from_world(phase: String, last_transition_iso: String, now_iso: String) -> void:
    current_phase = phase
    # At night the last transition is the dusk: the night's start. By day it
    # is the dawn. A start this client saw before that dawn is the night just
    # ended, kept so a re-read during the dawn (a reconnect, the date turning)
    # does not change the fading fog; anything else is not known.
    var transition_unix := _iso_to_unix(last_transition_iso)
    if phase == "night":
        night_began_unix = transition_unix
    elif transition_unix <= 0.0 or night_began_unix >= transition_unix:
        night_began_unix = 0.0
    light_ramps.settle()
    if canvas_modulate == null:
        return
    _kill_phase_tween()
    var target := EVENING_END if phase == "night" else 0.0
    var last_unix := _iso_to_unix(last_transition_iso)
    var now_unix := _iso_to_unix(now_iso)
    if last_unix <= 0.0 or now_unix <= 0.0 or now_unix < last_unix:
        _apply_sky(target)
        return
    var progress := (now_unix - last_unix) / PHASE_TRANSITION_DURATION
    # The transition runs FROM the opposite pole TOWARD target.
    _apply_sky(minf(progress, EVENING_END) if phase == "night" else maxf(1.0 - progress, 0.0))
    _tween_phase_to(target, PHASE_TRANSITION_DURATION)

## RFC3339 → unix seconds, or 0.0 for missing/unparseable input. The server
## contract is Go-marshaled UTC instants ("…Z"), so an explicit trailing Z is
## REQUIRED — bare timestamps and numeric offsets fail closed rather than
## being implicitly accepted (Godot's parser would read either as UTC anyway,
## verified empirically against 4.x — offsets are IGNORED, never honored —
## but silently accepting them would make malformed server data
## indistinguishable from valid UTC; code_review round 2). Garbage parses to
## 0; the caller snaps to the pole on any 0.0.
static func _iso_to_unix(iso: String) -> float:
    if iso.length() < 19 or not iso.ends_with("Z"):
        return 0.0
    return float(Time.get_unix_time_from_datetime_string(iso))

## Arm (or re-arm) the one-shot re-read of /api/village/world for when the
## village date ends. No-op when the read carried no end time.
func _schedule_village_date_refresh(ends_iso: String, now_iso: String) -> void:
    var wait := village_date_refresh_wait(ends_iso, now_iso)
    if wait <= 0.0:
        return
    if _village_date_timer == null:
        _village_date_timer = Timer.new()
        _village_date_timer.one_shot = true
        _village_date_timer.timeout.connect(_load_world_phase)
        add_child(_village_date_timer)
    _village_date_timer.start(wait)

## Seconds until the village date ends, plus VILLAGE_DATE_REFRESH_MARGIN_SEC.
## Both instants come from the engine, so the local clock's skew does not
## matter. 0.0 when either is missing or unparseable; at least 1.0 otherwise,
## so a date that has already ended re-reads soon instead of spinning.
static func village_date_refresh_wait(ends_iso: String, now_iso: String) -> float:
    var ends_unix := _iso_to_unix(ends_iso)
    var now_unix := _iso_to_unix(now_iso)
    if ends_unix <= 0.0 or now_unix <= 0.0:
        return 0.0
    return maxf(1.0, ends_unix - now_unix + VILLAGE_DATE_REFRESH_MARGIN_SEC)

## The hour (0–23) of a wall-clock instant already moved into the village zone
## (a unix time plus the zone's offset).
static func village_hour_at(local_unix: float) -> int:
    return int(fposmod(local_unix, 86400.0) / 3600.0)

## The village's local unix time from a world read: the engine's now plus the
## zone's offset. 0.0 (no clock) when either is missing or unparseable.
static func village_clock_from_read(now_iso: String, offset_seconds) -> float:
    var now_unix := _iso_to_unix(now_iso)
    if now_unix <= 0.0 or not (offset_seconds is int or offset_seconds is float):
        return 0.0
    return now_unix + float(offset_seconds)

## The instant to re-read the world at: the earlier of the date's end and the
## offset change (village_utc_offset_until, a DST day only), so the clock takes
## the new offset when it changes rather than at midnight (code_review,
## LLM-854). "" when neither parses.
static func village_refresh_at(ends_iso: String, offset_until_iso: String) -> String:
    var ends_unix := _iso_to_unix(ends_iso)
    var until_unix := _iso_to_unix(offset_until_iso)
    if until_unix > 0.0 and (ends_unix <= 0.0 or until_unix < ends_unix):
        return offset_until_iso
    return ends_iso if ends_unix > 0.0 else ""

## Set the village clock from a world read and show its hour at once; a read
## without the fields stops the clock and its timer and clears the hour.
func _set_village_clock(now_iso: String, offset_seconds) -> void:
    var engine_unix := _iso_to_unix(now_iso)
    if engine_unix > 0.0:
        _engine_clock_unix = engine_unix
        _engine_clock_read_ms = Time.get_ticks_msec()
    var local_unix := village_clock_from_read(now_iso, offset_seconds)
    _village_clock_ok = local_unix > 0.0
    _village_clock_local_unix = local_unix
    _village_clock_read_ms = Time.get_ticks_msec()
    if _village_clock_ok:
        if _village_hour_timer == null:
            _village_hour_timer = Timer.new()
            _village_hour_timer.wait_time = VILLAGE_HOUR_CHECK_SEC
            _village_hour_timer.timeout.connect(_tick_village_hour)
            add_child(_village_hour_timer)
        if _village_hour_timer.is_stopped():
            _village_hour_timer.start()
    elif _village_hour_timer != null:
        _village_hour_timer.stop()
    _tick_village_hour()

## The engine's unix time now: the last world read's clock plus the time
## since, so a lantern goes out when the engine says, whatever this machine's
## clock. 0.0 before the first read.
func engine_now_unix() -> float:
    if _engine_clock_unix <= 0.0:
        return 0.0
    return _engine_clock_unix + (Time.get_ticks_msec() - _engine_clock_read_ms) / 1000.0

## Minutes since the village last turned to night, by the engine's clock;
## -1.0 when that is not known (no clock read yet, or a by-day load).
func minutes_since_night_began() -> float:
    var now := engine_now_unix()
    if night_began_unix <= 0.0 or now <= 0.0:
        return -1.0
    return maxf(0.0, (now - night_began_unix) / 60.0)

## Recompute the hour; emit only when it turned.
func _tick_village_hour() -> void:
    var hour := -1
    if _village_clock_ok:
        var elapsed := (Time.get_ticks_msec() - _village_clock_read_ms) / 1000.0
        hour = village_hour_at(_village_clock_local_unix + elapsed)
    if hour != village_hour:
        village_hour = hour
        village_hour_changed.emit(hour)

## Apply a world weather change (LLM-117). "storm" raises the storm FX overlay
## (rain + darkening + lightning); anything else ("clear") tweens it back out.
## Delegates to the storm_layer CanvasLayer main.gd injected. Null-guarded for a
## frame that races world setup — current_weather still records it, and main.gd
## replays it onto the layer right after injection, so it isn't lost. Pass
## tween=false for the initial DTO sync so a mid-storm connect renders the storm
## without a fade-in from clear.
func set_weather(weather: String, tween: bool = true) -> void:
    current_weather = weather
    # Splashes are owned here, not injected, so they don't wait on main.gd's
    # wiring the way the overlay's null-guard below does.
    if rain_splashes != null:
        rain_splashes.set_storm(weather == "storm", is_snowing(), snowy_ground())
    if storm_layer == null:
        return
    storm_layer.set_storm(weather == "storm", tween, is_snowing())

## A storm in winter is a snowstorm (LLM-850). The engine says the same
## (sim.Snowing); the weather token stays "storm" either way.
func is_snowing() -> bool:
    return current_weather == "storm" and village_season == "winter"

## The snowy ground sheet is down at light or deep snow; a dusting leaves the
## ground clean (LLM-834 comment 15055).
func snowy_ground() -> bool:
    return snow_tier == "light" or snow_tier == "deep"

## Apply the snow tier (LLM-850) from a world read or a snow_tier_changed
## frame: the ground sheet, the splashes (no snow impacts on snowy ground) and
## the snow on every top edge.
func set_snow_tier(tier: String) -> void:
    snow_tier = tier if SNOW_DEPTH.has(tier) else "none"
    if terrain_renderer != null:
        terrain_renderer.set_season(village_season, snowy_ground())
    if village_edge != null:
        village_edge.set_look(VillageEdgeScript.look_for(village_season, snowy_ground()))
    if rain_splashes != null:
        rain_splashes.set_storm(current_weather == "storm", is_snowing(), snowy_ground())
    if not is_inside_tree():
        return
    var material := _current_snow_material()
    for sprite in get_tree().get_nodes_in_group(SNOW_GROUP):
        _apply_snow(sprite, material)

## Put material (null: no snow) on a snow sprite, with the top of its cell in
## the sheet as the shader's per-instance region_top, so the shader never reads
## the art of the cell above it (snow_cover.gdshader).
func _apply_snow(sprite: Node2D, material: ShaderMaterial) -> void:
    # A lit building's picture needs the shader with no snow too; light_ramps
    # takes it off again when the building is dark.
    if material == null and light_ramps.level(sprite.get_parent()) > 0.0:
        material = light_ramps.material
    sprite.material = material
    if material != null:
        sprite.set_instance_shader_parameter("region_top", snow_region_top(_shown_texture(sprite)))

## An animated snow sprite's frames may sit on different rows of its sheet.
func _on_snow_sprite_frame(sprite: AnimatedSprite2D) -> void:
    if sprite.material != null:
        sprite.set_instance_shader_parameter("region_top", snow_region_top(_shown_texture(sprite)))

## The texture a sprite draws now: a Sprite2D's, or an AnimatedSprite2D's
## current frame.
func _shown_texture(sprite: Node2D) -> Texture2D:
    if sprite is AnimatedSprite2D:
        var frames: SpriteFrames = sprite.sprite_frames
        if frames == null or not frames.has_animation(sprite.animation):
            return null
        return frames.get_frame_texture(sprite.animation, sprite.frame)
    if sprite is Sprite2D:
        return sprite.texture
    return null

## The top of texture's cell in its sheet, in UV: an AtlasTexture's region top
## over the sheet's height; 0 for a whole texture.
static func snow_region_top(texture: Texture2D) -> float:
    if texture is AtlasTexture and texture.atlas != null and texture.atlas.get_height() > 0:
        return texture.region.position.y / float(texture.atlas.get_height())
    return 0.0

## The shared snow material at the current tier, or null when no snow lies.
func _current_snow_material() -> ShaderMaterial:
    var depth: int = SNOW_DEPTH.get(snow_tier, 0)
    if depth == 0:
        return null
    if _snow_material == null:
        _snow_material = ShaderMaterial.new()
        _snow_material.shader = SnowCoverShader
    _snow_material.set_shader_parameter("depth", depth)
    return _snow_material

## Whether asset carries season art (a `season-…` state tag, migration
## LLM-849). Such assets show snow through their own snowy states, so the shader
## leaves them alone.
static func asset_has_season_art(asset: Dictionary) -> bool:
    for s in asset.get("states", []):
        var tags = s.get("tags", [])
        if tags is Array:
            for tag in tags:
                if str(tag).begins_with("season-"):
                    return true
    return false

## Fetch the server's current world phase and sync CanvasModulate to match.
## Called once at build_terrain so clients opening the page at night don't
## start in bright day before the first WS event lands.
func _load_world_phase() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_world_phase_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    http.request(api_base + "/api/village/world", headers)

func _on_world_phase_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()
    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null:
        return
    # /api/village/world is the contract_version carrier. Fail loud on a
    # mismatch rather than rendering against a contract we don't understand.
    if not VillageApi.check_contract_version(int(json.get("contract_version", -1))):
        return
    var phase: String = json.get("phase", "day")
    # Position along the sunset curve from server truth instead of snapping to
    # the pole — runs on first load AND on every WS-reconnect resync (LLM-578).
    sync_phase_from_world(phase, str(json.get("last_transition_at", "")), str(json.get("now", "")))
    apply_night_color(json)

    # Cache dawn/dusk so the editor panel can prepopulate empty NPC
    # schedule windows from the global defaults. Format is "HH:MM".
    dawn_time_str = json.get("dawn_time", dawn_time_str)
    dusk_time_str = json.get("dusk_time", dusk_time_str)

    # The village date and season (LLM-840). The engine also says when the
    # date ends, on its own clock, and the world is read again then — or
    # sooner, when the village's UTC offset changes that day (LLM-854).
    village_date = str(json.get("village_date", ""))
    village_season = str(json.get("season", ""))
    village_month_overridden = json.get("village_month_overridden", false) == true
    village_date_changed.emit(village_date, village_season, village_month_overridden)
    _set_village_clock(str(json.get("now", "")), json.get("village_utc_offset_seconds", null))
    # The snow tier sets the ground with the season (LLM-850), and the season
    # turns a storm to snow — so both land before the weather below.
    set_snow_tier(str(json.get("snow_tier", "none")))
    if carts != null:
        carts.apply_all(json.get("carts", []))
    music_at = str(json.get("music_at", ""))
    music_by = str(json.get("music_by", ""))
    var refresh_at := village_refresh_at(str(json.get("village_date_ends_at", "")), str(json.get("village_utc_offset_until", "")))
    _schedule_village_date_refresh(refresh_at, str(json.get("now", "")))

    # Weather (LLM-117) rides the same DTO + load path as phase, so a client
    # connecting or reconnecting mid-storm renders the storm instead of clear.
    # Instant (no tween) for the same reason set_phase is. After the season, so
    # a winter storm comes up as snow.
    var weather: String = json.get("weather", "clear")
    set_weather(weather, false)

    # Apply the zoom floor appropriate for this user's role. Admins get
    # the "admin" floor (typically lower, so they can see further out).
    apply_zoom_floor_from_config(json)

## Parse "HH:MM" into minutes-of-day. Returns fallback when the cached
## string is empty or malformed (e.g. world-config request hasn't completed
## yet, or the server returned a bad value).
func _parse_hm_to_minute(s: String, fallback: int) -> int:
    var parts := s.split(":")
    if parts.size() != 2:
        return fallback
    var h := int(parts[0])
    var m := int(parts[1])
    if h < 0 or h > 23 or m < 0 or m > 59:
        return fallback
    return h * 60 + m

## Dawn/dusk in minutes-of-day from the cached world-config strings.
## Editor panel uses these to prepopulate the SCHEDULE start/end spinners
## when the NPC's per-NPC window is NULL (inheriting global defaults).
func get_dawn_minute() -> int:
    return _parse_hm_to_minute(dawn_time_str, 7 * 60)

func get_dusk_minute() -> int:
    return _parse_hm_to_minute(dusk_time_str, 19 * 60)

## Pick the right zoom floor from a world config dict and push it to the
## camera. Used by the initial load and by the zoom_settings_changed WS
## event when an admin retunes the values.
func apply_zoom_floor_from_config(cfg: Dictionary) -> void:
    var key: String = "zoom_min_admin" if Auth.may_edit() else "zoom_min_regular"
    var value = cfg.get(key, null)
    if value == null:
        return
    var camera = get_node_or_null("/root/Main/Camera")
    if camera != null and camera.has_method("set_zoom_floor"):
        camera.set_zoom_floor(float(value))

## Lazily build the shared soft-radial gradient texture used by every
## PointLight2D. One texture, reused across all lit objects.
func _get_light_gradient() -> Texture2D:
    if _light_gradient_texture != null:
        return _light_gradient_texture
    var gradient = Gradient.new()
    gradient.set_color(0, Color(1.0, 1.0, 1.0, 1.0))
    gradient.set_color(1, Color(1.0, 1.0, 1.0, 0.0))
    var tex = GradientTexture2D.new()
    tex.gradient = gradient
    tex.fill = GradientTexture2D.FILL_RADIAL
    tex.fill_from = Vector2(0.5, 0.5)
    tex.fill_to = Vector2(1.0, 0.5)
    tex.width = 256
    tex.height = 256
    _light_gradient_texture = tex
    return tex

## Attach (or re-attach) the light of a container's current state. Removes any
## existing light first. No light when the state has no light data (most states).
## Called on object placement and on object_state_changed.
##
## An object with a dark and a lit state has its lit state's light in both, at the
## brightness light_ramps gives it, so it fades instead of snapping (LLM-1350).
##
## A light with a pair_offset_x is two equal lights, that far left and right of
## its offset: the double lamp post glows as two single lamps (LLM-1210).
##
## A lit building's light has the shape of what falls from its windows instead
## (LLM-1343, window_light.gd), the Bloomery's that of its furnace's fire
## (LLM-1479); the row gives its colour, energy and flicker.
func attach_state_light(container: Node2D, state_info: Dictionary) -> void:
    for child in container.get_children():
        if child is PointLight2D:
            child.queue_free()
    var pair: Dictionary = LightRamps.pair_of(str(container.get_meta("asset_id", "")), str(state_info.get("state", "")))
    light_ramps.hold(container, pair, _add_lights(container, pair.get("lit", state_info)))

## Add a state's lights to a container. Returns them as light_ramps.hold wants
## them.
func _add_lights(container: Node2D, state_info: Dictionary) -> Array:
    var light_data = state_info.get("light", null)
    if light_data == null or not (light_data is Dictionary):
        return []

    var window_light: PointLight2D = WindowLightScript.for_sheet(str(state_info.get("sheet", "")))
    if window_light != null:
        window_light.color = Color.html(str(light_data.get("color", "#FFAA55")))
        container.add_child(window_light)
        var entries := [_lamp_entry(window_light, light_data, WindowLightScript.ENERGY)]
        var haze_light: PointLight2D = WindowLightScript.for_haze(str(state_info.get("sheet", "")))
        if haze_light != null:
            haze_light.color = window_light.color
            container.add_child(haze_light)
            entries.append(_lamp_entry(haze_light, light_data, WindowLightScript.ENERGY))
        return entries

    var pair_x: float = light_data.get("pair_offset_x", 0)
    if pair_x == 0.0:
        return [_add_round_light(container, light_data, 0.0)]
    return [_add_round_light(container, light_data, -pair_x), _add_round_light(container, light_data, pair_x)]

func _add_round_light(container: Node2D, light_data: Dictionary, shift_x: float) -> Dictionary:
    var light = PointLight2D.new()
    light.texture = _get_light_gradient()
    light.range_item_cull_mask = WindowLightScript.REACHES_SMOKE
    var color_str: String = light_data.get("color", "#FFAA55")
    light.color = Color.html(color_str)
    # The gradient's transparent edge sits at 128px from center (256px texture,
    # fill_from=center, fill_to=edge). Scale so the outer edge lands at the
    # configured world-pixel radius.
    var radius: float = light_data.get("radius", 96)
    light.texture_scale = radius / 128.0
    light.offset = Vector2(
        light_data.get("offset_x", 0) + shift_x,
        light_data.get("offset_y", 0)
    )
    container.add_child(light)
    return _lamp_entry(light, light_data, 1.0)

## A light with its full energy and its flicker (a share of the energy, and the
## period in seconds; none at 0).
func _lamp_entry(light: PointLight2D, light_data: Dictionary, scale: float) -> Dictionary:
    return {"light": light, "energy": float(light_data.get("energy", 1.0)) * scale,
        "flicker": float(light_data.get("flicker_amplitude", 0.0)),
        "period": float(light_data.get("flicker_period_ms", 0)) / 1000.0}

func _load_terrain() -> void:
    var http_req = HTTPRequest.new()
    http_req.accept_gzip = false
    add_child(http_req)

    http_req.request_completed.connect(_on_terrain_loaded.bind(http_req, terrain_saver.version, terrain_saver.news_count))
    var headers: PackedStringArray = Auth.auth_headers(false)
    http_req.request(api_base + "/api/village/terrain", headers)

## asked_at is the version of the land here when the request went out, and news_at how much
## news there had been.
func _on_terrain_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http_req: HTTPRequest, asked_at: String, news_at: int) -> void:
    http_req.queue_free()

    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        # No saved terrain — keep the procedurally generated one
        # But when the land that is shown is known to be the old one, nobody can paint
        # before the new one is here (LLM-1618).
        if not terrain_saver.loaded and terrain_saver.version != "":
            get_tree().create_timer(terrain_saver.load_again).timeout.connect(func() -> void:
                if not terrain_saver.loaded:
                    _load_terrain())
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null:
        return

    VillageApi.refresh_geometry(json)

    # v2 renamed the dimension keys width/height -> map_w/map_h.
    var width: int = json.get("map_w", 0)
    var height: int = json.get("map_h", 0)
    var first := Vector2i(int(json.get("first_x", first_tile.x)), int(json.get("first_y", first_tile.y)))
    var data_b64: String = json.get("data", "")

    if data_b64 == "":
        # The village has no land yet. The first save gives it the made-up one.
        if width > 0 and height > 0 and _take_area(width, height, first):
            _generate_terrain()
        terrain_saver.loaded = true
        return
    var bytes: PackedByteArray = Marshalls.base64_to_raw(data_b64)
    if width < 1 or height < 1 or bytes.size() != width * height:
        push_warning("Terrain data size mismatch")
        return

    # Painting that is not saved stays: its save finds out if the land has changed.
    if terrain_saver.unsaved():
        return
    # A save ended while this was on its way, so this can be the land from before it.
    if terrain_saver.version != asked_at:
        _load_terrain()
        return
    # The land changed while this was on its way, and this can be the one from before that.
    # Each further load needs further news, so this comes to an end.
    if terrain_saver.news_count != news_at and terrain_saver.news != str(json.get("version", "")):
        _load_terrain()
        return
    terrain_saver.version = str(json.get("version", ""))
    terrain_saver.loaded = true
    set_terrain_bytes(bytes, width, height, first)

## Takes the size and the place of the land. Returns whether they are new; then map_data
## has to be filled again.
func _take_area(width: int, height: int, first: Vector2i) -> bool:
    if width == map_width and height == map_height and first == first_tile:
        return false
    map_width = width
    map_height = height
    first_tile = first
    return true

## Puts the land of a flat byte grid, row by row, on the map. It has width * height tiles,
## and first is the first of them.
func set_terrain_bytes(bytes: PackedByteArray, width: int, height: int, first: Vector2i) -> void:
    _take_area(width, height, first)
    map_data = []
    for y in map_height:
        map_data.append(Array(bytes.slice(y * map_width, (y + 1) * map_width)))

    # Sync renderer with updated map data
    _sync_renderer()

func _generate_terrain() -> void:
    # Generate the logical map
    var gen = MapGenerator.new(map_width, map_height, 42)
    map_data = gen.generate()
    _sync_renderer()

## Hit-test a screen position against rendered structures.
## Returns {id, asset_id} for the nearest structure whose sprite bounding
## box contains the click, or empty Dictionary if no hit.
##
## Used by play-mode click-to-walk so a click on a building routes the
## PC to that building's door (server-side resolution) instead of the
## raw click coords. Mirrors the bounding-box logic in editor.gd /
## object_tooltip.gd's _find_object_at, plus a reverse lookup in
## placed_objects to recover the object id.
func find_object_at(screen_pos: Vector2) -> Dictionary:
    var viewport: Viewport = get_viewport()
    var canvas_transform: Transform2D = viewport.get_canvas_transform()
    var world_pos: Vector2 = canvas_transform.affine_inverse() * screen_pos
    # What lies on a closed road is no place to go to, and hides what is behind it: a press
    # there is one on the ground, and the engine says why one cannot walk there (LLM-1629).
    if village_edge != null and village_edge.lies_on_a_road(world_pos):
        return {}
    # In the dark there is only ground (LLM-1693).
    if is_dark(world_pos):
        return {}

    var best_id: String = ""
    var best_asset_id: String = ""
    var best_has_interior: bool = false
    var best_dist: float = INF

    for obj_id in placed_objects:
        var node: Node2D = placed_objects[obj_id]
        if node == null or node.get_child_count() == 0:
            continue
        if roaming_fish.hides(node):
            continue
        if node.is_in_group(ROAD_BLOCKAGE_GROUP):
            continue
        var sprite_node: Node2D = null
        for child in node.get_children():
            if child is Sprite2D or child is AnimatedSprite2D:
                sprite_node = child
                break
        if sprite_node == null:
            continue

        var rect: Rect2 = compute_object_hit_rect(node, sprite_node)
        if rect.size == Vector2.ZERO:
            continue
        # A press on the ground beside a small thing to look at walks there.
        if LookSpots.can_look(node):
            rect = _look_press_rect(sprite_node, rect, canvas_transform)
        if not rect.has_point(world_pos):
            continue
        var dist: float = node.position.distance_to(world_pos)
        if dist < best_dist:
            best_dist = dist
            best_id = obj_id
            best_asset_id = str(node.get_meta("asset_id", ""))
            best_has_interior = bool(node.get_meta("has_interior", false))

    if best_id == "":
        return {}
    return {"id": best_id, "asset_id": best_asset_id, "has_interior": best_has_interior}

## The thing to look at closely (LLM-1563) under a screen position, or "". Asked
## before find_object_at: what is nearest there can be a clump of grass. Between two
## of them the one whose middle is nearer. exact: on what is drawn of it, without the
## room round it that a press is given.
func look_object_at(screen_pos: Vector2, exact := false) -> String:
    var canvas_transform: Transform2D = get_viewport().get_canvas_transform()
    var world_pos: Vector2 = canvas_transform.affine_inverse() * screen_pos
    var best := ""
    var best_dist := INF
    if is_dark(world_pos):
        return best
    for obj_id in placed_objects:
        var node: Node2D = placed_objects[obj_id]
        if node == null or not LookSpots.can_look(node):
            continue
        for child in node.get_children():
            if not (child is Sprite2D or child is AnimatedSprite2D):
                continue
            var rect := compute_object_hit_rect(node, child)
            if rect.size != Vector2.ZERO:
                rect = _look_press_rect(child, rect, canvas_transform, exact)
                var dist := rect.get_center().distance_to(world_pos)
                if rect.has_point(world_pos) and dist < best_dist:
                    best_dist = dist
                    best = str(obj_id)
            break
    return best


func _look_press_rect(sprite_node: Node2D, frame: Rect2, canvas_transform: Transform2D, exact := false) -> Rect2:
    var texture: Texture2D = sprite_node.texture if sprite_node is Sprite2D else sprite_node.sprite_frames.get_frame_texture("default", 0)
    if exact:
        return LookSpots.drawn_rect(texture, frame)
    return LookSpots.press_rect(texture, frame, canvas_transform.get_scale().x, OrientationGuard.is_touch(), OrientationGuard.is_phone())


## Texture size from either Sprite2D or AnimatedSprite2D — same logic
## the editor / tooltip helpers use for click hit-testing.
func _sprite_size_for_hit(sprite_node: Node2D) -> Vector2:
    if sprite_node is Sprite2D:
        var tex = sprite_node.texture
        if tex != null:
            return tex.get_size()
    if sprite_node is AnimatedSprite2D:
        var frames: SpriteFrames = sprite_node.sprite_frames
        if frames != null and frames.get_frame_count("default") > 0:
            var tex = frames.get_frame_texture("default", 0)
            if tex != null:
                return tex.get_size()
    return Vector2.ZERO

## Compute the world-space hit-test rectangle for a placed object.
##
## Earlier hit-test code at editor.gd, object_tooltip.gd, and this
## file's find_object_at all used `container.position + sprite_node.position`
## as the rect origin. That works in theory — _create_sprite_node sets
## sprite.position to the negated anchor offset so the sum equals the
## texture's top-left in world coords — but it was empirically broken
## for tall sprites (trees), forcing users to click a tiny strip near
## the trunk base to select. Symptoms: a 384×384 tree rendered correctly
## on screen but only a ~20px sliver at the trunk base would actually
## hit-test. Inferred cause: sprite_node.position was reading as (0,0)
## somewhere in the chain, putting the rect down-right of the anchor
## instead of around the visible texture.
##
## This helper sidesteps the issue by deriving the rect from the asset's
## authoritative anchor metadata: rect_origin = container.position
## minus (anchor_x*world_size, anchor_y*world_size). Same RESULT as the
## old code if sprite_node.position was correctly set, but doesn't
## depend on it.
##
## Returns Rect2() (empty) when the sprite size can't be determined.
func compute_object_hit_rect(container: Node2D, sprite_node: Node2D) -> Rect2:
    var size: Vector2 = _sprite_size_for_hit(sprite_node)
    if size == Vector2.ZERO:
        return Rect2()
    var world_size: Vector2 = size * sprite_node.scale

    var asset_id: String = container.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))

    var anchor_offset = Vector2(anchor_x * world_size.x, anchor_y * world_size.y)
    return Rect2(container.position - anchor_offset, world_size)

## Sync the terrain renderer with current map_data.
## The renderer draws tiles each frame with 1px overlap.
func _sync_renderer() -> void:
    water_version += 1
    if terrain_renderer == null:
        return
    terrain_renderer.map_data = map_data
    terrain_renderer.map_width = map_width
    terrain_renderer.map_height = map_height
    terrain_renderer.first_tile = first_tile
    terrain_renderer.rebuild()
    _refresh_edge()

## Whether the player cannot see a place in the village, in world pixels.
func is_dark(at: Vector2) -> bool:
    return seen_ground != null and seen_ground.is_dark(at)

const SEEN_AGAIN_SECONDS := 3.0
var _seen_http: HTTPRequest = null
## The last answer was that he has no character in the village now.
var _seen_without_character := false

## Ask the engine what ground the player has seen, after a login and after a lost
## connection. Until the answer comes there is only what is round his character.
func load_seen_ground() -> void:
    if seen_ground == null:
        return
    seen_ground.begin()
    _drop_seen_request()
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = 15.0
    _seen_http = http
    add_child(http)
    http.request_completed.connect(_on_seen_ground_loaded.bind(http))
    if http.request(api_base + "/api/village/pc/seen", Auth.auth_headers(false)) != OK:
        _ask_seen_ground_again(http)

## An answer that is still on its way is an old one.
func _drop_seen_request() -> void:
    _seen_without_character = false
    if _seen_http != null:
        _seen_http.queue_free()
    _seen_http = null

## The login is over. The next player has not seen what this one has.
func forget_seen_ground() -> void:
    _drop_seen_request()
    if seen_ground != null:
        seen_ground.forget()

func _on_seen_ground_loaded(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    if http != _seen_http or not Auth.check_response(code):
        return
    if result == HTTPRequest.RESULT_SUCCESS and code == 404:
        seen_ground.forget() # no character here, or he is away
        _seen_without_character = true
        return
    var answer = JSON.parse_string(body.get_string_from_utf8()) if result == HTTPRequest.RESULT_SUCCESS and code == 200 else null
    if not answer is Dictionary or not seen_ground.take_record(answer):
        _ask_seen_ground_again(http)

## He is back from a journey, or new: now there is a record.
func _ask_seen_ground_when_back() -> void:
    if _seen_without_character and placed_npcs.has(pc_actor_id):
        _seen_without_character = false
        _ask_seen_ground_again(_seen_http)

func _ask_seen_ground_again(http: HTTPRequest) -> void:
    get_tree().create_timer(SEEN_AGAIN_SECONDS).timeout.connect(func() -> void:
        if http == _seen_http:
            load_seen_ground())

func _refresh_edge() -> void:
    if seen_ground != null:
        seen_ground.set_land(first_tile, map_width, map_height, map_data)
    if village_edge == null:
        return
    village_edge.set_land(map_data, map_width, map_height, first_tile, objects_node, OBJECT_Z)
    village_edge.set_look(VillageEdgeScript.look_for(village_season, snowy_ground()))
    for npc_id in placed_npcs:
        _show_on_the_way(str(npc_id), placed_npcs[npc_id])
    _refresh_closed_roads()
    edge_changed.emit()

func _load_village() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    http.request_completed.connect(_on_village_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var error = http.request(api_base + "/api/village/objects", headers)
    if error != OK:
        push_error("Failed to request village objects: " + str(error))

func _on_village_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Village load failed: result=" + str(result) + " code=" + str(response_code))
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null:
        push_error("Failed to parse village JSON")
        return

    if json is Array:
        # Two-pass load: base objects first, then attachments.
        # Attachments need their parent to already exist in placed_objects.
        var base_objects: Array = []
        var attachments: Array = []
        for obj in json:
            var attached_to = obj.get("attached_to", null)
            if attached_to != null and attached_to != "":
                attachments.append(obj)
            else:
                base_objects.append(obj)
        for obj in base_objects:
            _place_object(obj)
        for obj in attachments:
            _place_object(obj)

    # NPCs and objects load in parallel (two independent HTTP requests).
    # If the NPC response arrived first, any NPCs currently "inside" a
    # visible_when_inside structure were rendered at the raw door tile
    # because _apply_stand_offset_if_applicable couldn't find their
    # structure in placed_objects yet. Now that objects are loaded,
    # re-run the stand-offset pass so those NPCs snap to their proper
    # behind-the-counter positions.
    _reapply_stand_offsets_for_inside_npcs()

    # Same load-order race for the Villagers list: location labels read from
    # placed_objects to resolve "near Meeting House"-style strings, so if the
    # list rebuilt before objects loaded everyone shows "at X,Y". Re-emit so
    # the panel rebuilds with proper landmark labels now that objects exist.
    npc_list_changed.emit()

    # ZBBS-HOME-210: village fetch + render done. Re-check world_ready
    # so the curtain can fade once NPCs also finish.
    _village_loaded = true
    village_loaded.emit()
    _check_world_ready()

    # ZBBS-HOME-211: village objects are on the map; now fire the NPC
    # fetch. Sequencing this here (instead of from load_objects in
    # parallel with /api/village/objects) prevents the "NPCs first,
    # structures over them" race the player saw when the smaller
    # NPC response landed before the larger village response.
    _load_npcs()

## Re-run the stand-offset adjustment for every NPC whose inside flag is
## true and whose inside_structure_id now resolves. Safe to call multiple
## times — _apply_stand_offset_if_applicable is a no-op for NPCs whose
## structure lacks visible_when_inside + stand offset.
func _reapply_stand_offsets_for_inside_npcs() -> void:
    for npc_id in placed_npcs:
        var container: Node2D = placed_npcs[npc_id]
        if container == null:
            continue
        var inside: bool = bool(container.get_meta("inside", false))
        if not inside:
            continue
        var inside_structure_id: String = str(container.get_meta("inside_structure_id", ""))
        if inside_structure_id == "":
            continue
        # Refresh visibility too — an NPC marked inside with no resolved
        # structure earlier would have been hidden; with the structure
        # now loaded, visible_when_inside may flip them back on.
        container.visible = _compute_npc_visible(inside, inside_structure_id)
        _apply_stand_offset_if_applicable(container, inside, inside_structure_id)

## Create a sprite node for a placed village object.
## Uses AnimatedSprite2D for multi-frame assets, Sprite2D for static ones.
## Handles attached objects — if attached_to is set, the object renders as
## a child of the parent object at the slot's offset position.
func _place_object(data: Dictionary) -> void:
    var asset_id: String = data.get("assetId", data.get("asset_id", ""))
    var current_state: String = data.get("currentState", data.get("current_state", ""))
    var obj_x: float = data.get("x", 0.0)
    var obj_y: float = data.get("y", 0.0)
    var obj_id = data.get("id", 0)
    var attached_to = data.get("attached_to", null)

    var state_info = Catalog.get_state(asset_id, current_state)
    if state_info == null:
        push_warning("No state found for asset: " + asset_id)
        return
    # A worn business's look ("" while it is sound), kept current by
    # object_condition_changed.
    var condition := str(data.get("condition", ""))
    state_info = Catalog.placed_look(state_info, condition, data.get("tags", []))

    var texture: AtlasTexture = Catalog.get_sprite_texture(state_info)
    if texture == null:
        push_warning("No texture for asset: " + asset_id)
        return

    var asset = Catalog.assets.get(asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    var asset_z_index: int = int(asset.get("z_index", OBJECT_Z))

    # Container node at the anchor point for y-sorting
    var container = Node2D.new()
    container.set_meta("object_id", obj_id)
    container.set_meta("asset_id", asset_id)
    # The state on show (LLM-690: the repair panel reads it to find the state
    # a broken object mends back to). Kept current by object_state_changed.
    container.set_meta("current_state", state_info.get("state", current_state))
    container.set_meta("condition", condition)
    container.set_meta("placed_by", data.get("placed_by", ""))
    container.set_meta("owner", data.get("owner", ""))
    container.set_meta("display_name", data.get("display_name", ""))
    container.set_meta("attached_to", attached_to if attached_to != null else "")
    # Per-instance tags (ZBBS-069). Server always sends an array (possibly
    # empty); accept either an Array or omit-as-null and normalize.
    var tags_raw = data.get("tags", [])
    container.set_meta("tags", tags_raw if tags_raw is Array else [])
    # Generated content + posted timestamp (ZBBS-112). Today only
    # noticeboards write here; null on every other placement. Stored
    # as Variants so the panel can distinguish "no content posted"
    # (null) from "" (empty string after a clear). object_content_changed
    # WS broadcasts update both fields in place.
    container.set_meta("content_text", data.get("content_text", null))
    container.set_meta("content_posted_at", data.get("content_posted_at", null))
    container.set_meta("content_pinned", int(data.get("content_pinned", 0)))
    # Per-instance entry policy (ZBBS-101). 'none' / 'owner' / 'anyone'.
    # Drives the editor's structure detail dropdown and the PC click
    # handler's enter-vs-knock decision (server-side, this duplicates).
    container.set_meta("entry_policy", str(data.get("entry_policy", "none")))
    # Shared-identity bridge flag (ZBBS-WORK-351). True iff a Structure row
    # shares this placement's id — a building, or a legacy-shelled prop like a
    # noticeboard. The PC click handler reads this to pick the /pc/move kind:
    # has_interior -> structure_enter (walk inside); bare prop -> object_visit
    # (walk to its loiter slot). Always emitted by the server; default false.
    container.set_meta("has_interior", bool(data.get("has_interior", false)))
    # A thing to look at closely (LLM-1563, LookSpots). Sent only when true.
    container.set_meta("look", bool(data.get("look", false)))
    # What a road sign says (LLM-1628). Sent only for a signpost that leads to
    # another village; kept current by object_sign_changed.
    container.set_meta("sign", data.get("sign", null))
    # Per-instance object_refresh policies. In v2 these ride the ObjectDTO
    # (there is no standalone GET); the editor reads them off this meta on
    # selection rather than fetching. Server omits the field for objects with
    # no refreshes, so normalize a missing/non-array value to [].
    var refreshes_raw = data.get("refreshes", [])
    container.set_meta("refreshes", refreshes_raw if refreshes_raw is Array else [])
    # Per-instance loiter offset (ZBBS-075). Tile-unit ints, both nullable.
    # Stored as variants so the editor can distinguish "not set" (null)
    # from "set to (0, 0)" (legitimate origin offset). The fill state of
    # the green marker (placeholder vs. configured) reads these.
    container.set_meta("loiter_offset_x", data.get("loiter_offset_x", null))
    container.set_meta("loiter_offset_y", data.get("loiter_offset_y", null))
    # Effective loiter — the canonical position the marker renders at AND
    # the engine's visitor walk-resolver targets. Computed server-side via
    # effectiveLoiterTile (engine/village_objects.go). Single source of
    # truth — never recompute the placeholder formula on the client.
    container.set_meta("effective_loiter_offset_x", data.get("effective_loiter_offset_x", null))
    container.set_meta("effective_loiter_offset_y", data.get("effective_loiter_offset_y", null))

    var sprite_node: Node2D = _create_sprite_node(state_info, texture, anchor_x, anchor_y, _asset_render_scale(asset), asset)
    container.add_child(sprite_node)
    attach_state_light(container, state_info)

    # If attached to a parent, add as child of parent node at slot offset
    if attached_to != null and attached_to != "" and placed_objects.has(attached_to):
        var parent_node: Node2D = placed_objects[attached_to]
        var parent_asset_id: String = parent_node.get_meta("asset_id", "")
        var slots: Array = Catalog.get_slots(parent_asset_id)
        var fits_slot: String = asset.get("fits_slot", "")

        # Find the matching slot offset
        var slot_offset: Vector2 = Vector2.ZERO
        for slot in slots:
            if slot.get("slot_name", "") == fits_slot:
                slot_offset = Vector2(slot.get("offset_x", 0), slot.get("offset_y", 0))
                break

        container.position = slot_offset
        container.z_index = 1  # Render on top of parent
        parent_node.add_child(container)
    else:
        container.position = Vector2(obj_x, obj_y)
        # asset.z_index lets ground-layer overlays (bridges, decals) render
        # below NPCs regardless of where the NPC's feet are along the y axis.
        # Default 0 keeps the previous y-sort behavior for everything else.
        container.z_index = asset_z_index
        if bool(asset.get("is_passage", false)):
            container.add_to_group(BRIDGE_GROUP)
        objects_node.add_child(container)
        sync_back_layer(container)
        # A hearth's fire (LLM-1224), kept current by object_hearth_changed.
        container.set_meta("hearth_lit_until", _iso_to_unix(str(data.get("hearth_lit_until", ""))))
        sync_hearth_smoke(container)
        # A home whose fire is out for want of wood (LLM-1581), kept current by
        # home_fire_changed.
        container.set_meta("home_fire_out", bool(data.get("home_fire_out", false)))
        sync_inside_smoke(container)
        building_doors.placed(container)
        roaming_fish.placed(container)
        if str(asset.get("category", "")) == ROAD_BLOCKAGE_CATEGORY:
            container.add_to_group(ROAD_BLOCKAGE_GROUP)
            # However it goes: its road opens, or the village is loaded again.
            container.tree_exited.connect(_refresh_closed_roads, CONNECT_DEFERRED)
            _refresh_closed_roads()

    placed_objects[obj_id] = container
    LotMarks.draw(container)
    if LookSpots.is_watch_hut(container):
        watch_hut.meet(str(obj_id), str(data.get("watched_by", "")))
    if seen_ground != null and container.get_meta("has_interior"):
        seen_ground.buildings_changed()
    # An unread door note (LLM-19) pins a paper to the door; live changes ride
    # door_note_changed (apply_door_note_changed).
    container.set_meta("has_note", bool(data.get("has_note", false)))
    refresh_door_note(container)
    sync_felled_tree(container)
    _reaim_work_on(obj_id)
    # A business's debris overlay arriving moves its worker's aim onto it.
    if attached_to != null and str(attached_to) != "":
        _reaim_work_on(str(attached_to))

## The woods at the edge make room for what lies on a closed road, and their dark falls on it.
func _refresh_closed_roads() -> void:
    if village_edge == null or not is_inside_tree():
        return
    var closed: Array[Dictionary] = []
    for container: Node2D in get_tree().get_nodes_in_group(ROAD_BLOCKAGE_GROUP):
        var asset: Dictionary = Catalog.assets.get(container.get_meta("asset_id", ""), {})
        if str(asset.get("name", "")) == "Cut growth":
            continue # the stumps beside an open road
        var tile := (container.position / 32.0).floor()
        var from := tile - Vector2(int(asset.get("footprint_left", 0)), int(asset.get("footprint_top", 0)))
        var to := tile + Vector2(int(asset.get("footprint_right", 0)) + 1, int(asset.get("footprint_bottom", 0)) + 1)
        # A tile more all round: one sees how the road breaks off.
        closed.append({"picture": _closed_road_picture(container), "art": _closed_road_art(container),
            # The engine's id of such a thing has the way of its road as the last digit but one.
            "west_east": str(container.get_meta("asset_id", "")).right(2).left(1) == "2",
            "road": Rect2(from * 32.0, (to - from) * 32.0).grow(32.0)})
        container.modulate = village_edge.shade_at(container.position)
    village_edge.set_closed_roads(closed)

## Lets the water run on a washed-out road (LLM-1629): the shader reads where it runs from a
## second sheet beside the picture's own. null for what stands still.
func _flow_material(sheet: String) -> ShaderMaterial:
    var flow := sheet.trim_suffix(".png") + "-flow.png"
    if not _flow_materials.has(flow):
        var material: ShaderMaterial = null
        if ResourceLoader.exists(flow):
            material = ShaderMaterial.new()
            material.shader = RoadFlowShader
            material.set_shader_parameter("flow", load(flow))
        _flow_materials[flow] = material
    return _flow_materials[flow]

func _closed_road_sprite(container: Node2D) -> Sprite2D:
    for child in container.get_children():
        if child is Sprite2D:
            return child
    return null

func _closed_road_picture(container: Node2D) -> Rect2:
    var sprite := _closed_road_sprite(container)
    return Rect2() if sprite == null else compute_object_hit_rect(container, sprite)

func _closed_road_art(container: Node2D) -> Image:
    var sprite := _closed_road_sprite(container)
    var art: Image = null if sprite == null or sprite.texture == null else sprite.texture.get_image()
    return null if art == null or art.is_empty() or art.is_compressed() else art

## Per-asset draw scale from the catalog entry (LLM-599) — the object-side
## counterpart of _sprite_render_scale. Guards absent / zero / non-finite (a
## catalog served before the migration, or a test fixture) back to the
## historical 2x default. The DB CHECK already rejects non-finite values;
## this is defense in depth.
func _asset_render_scale(asset: Dictionary) -> float:
    var s: float = float(asset.get("render_scale", 2.0))
    return s if is_finite(s) and s > 0.0 else 2.0

## Create the appropriate sprite node for an asset state.
## Returns AnimatedSprite2D for multi-frame states, Sprite2D for static ones.
## render_scale scales both the sprite and its anchor offset — the two must
## move together or the ground anchor drifts as scale changes. asset, when
## given, decides whether the sprite takes the snow on its top edges (LLM-850).
func _create_sprite_node(state_info: Dictionary, texture: AtlasTexture, anchor_x: float, anchor_y: float, render_scale: float = 2.0, asset: Dictionary = {}) -> Node2D:
    var node: Node2D = _build_sprite_node(state_info, texture, anchor_x, anchor_y, render_scale)
    if str(asset.get("category", "")) == ROAD_BLOCKAGE_CATEGORY:
        node.material = _flow_material(str(state_info.get("sheet", "")))
        return node
    if not asset.is_empty() and not asset_has_season_art(asset):
        node.add_to_group(SNOW_GROUP)
        if node is AnimatedSprite2D:
            node.frame_changed.connect(_on_snow_sprite_frame.bind(node))
        _apply_snow(node, _current_snow_material())
    return node

func _build_sprite_node(state_info: Dictionary, texture: AtlasTexture, anchor_x: float, anchor_y: float, render_scale: float) -> Node2D:
    var sprite_frames: SpriteFrames = Catalog.get_sprite_frames(state_info)

    if sprite_frames != null:
        # Animated — use AnimatedSprite2D
        var anim_sprite = AnimatedSprite2D.new()
        anim_sprite.sprite_frames = sprite_frames
        anim_sprite.centered = false
        anim_sprite.scale = Vector2(render_scale, render_scale)
        anim_sprite.position = Vector2(
            -texture.region.size.x * render_scale * anchor_x,
            -texture.region.size.y * render_scale * anchor_y
        )
        anim_sprite.play("default")
        # play() starts at frame 0, and all placements are created in the same
        # load pass — so identical assets (fish schools, fires) would animate in
        # lockstep. Random start phase breaks the sync; the slight speed jitter
        # makes it unlikely two placements drift back into a shared cadence.
        var frame_count: int = sprite_frames.get_frame_count("default")
        anim_sprite.set_frame_and_progress(randi() % frame_count, randf())
        anim_sprite.speed_scale = randf_range(0.9, 1.1)
        return anim_sprite
    else:
        # Static — use Sprite2D
        var sprite = Sprite2D.new()
        sprite.texture = texture
        sprite.centered = false
        sprite.scale = Vector2(render_scale, render_scale)
        sprite.position = Vector2(
            -texture.region.size.x * render_scale * anchor_x,
            -texture.region.size.y * render_scale * anchor_y
        )
        return sprite

## LLM-1118: a see-through structure's back layer. A market stall's keeper is
## drawn between two pictures of the booth: its inside (floor, back wall,
## shelves and stock), the state "<state>-back" tagged back_layer, and its
## front (counters, posts, roof), the state on show. The container draws the
## front at the anchor; the back is a node of its own in the same y-sorted
## layer, sorting half a tile behind the stand tile's centre (between it and
## the row behind). People stand on tile centres, so the sort point is taken
## from the anchor tile's centre, not the placement's own y: wherever the stall
## sits in its tile, anyone on the stand tile's row (the keeper at the counter,
## or walking up to the side door, LLM-1162) is drawn over the back and under
## the front, and a villager further back under both.
##
## The back follows the container through a RemoteTransform2D child, so a move
## (the editor's drag) carries it along; object_moved calls this again to
## retake the sort point from the new tile. It is freed when the container
## leaves the tree. Called on placement, on every state change (a state
## without a back layer clears it) and on every move.
func sync_back_layer(container: Node2D) -> void:
    _free_back_layer(container)
    var follow: Node = container.get_node_or_null(BACK_LAYER_FOLLOW)
    if follow != null:
        # Out of the tree now, so the next follower can take its name.
        container.remove_child(follow)
        follow.queue_free()
    # Only root placements: an overlay rides its parent's container.
    if objects_node == null or container.get_parent() != objects_node:
        return
    var asset_id: String = container.get_meta("asset_id", "")
    var back_info = Catalog.get_back_layer_state(asset_id, str(container.get_meta("current_state", "")))
    if back_info == null:
        return
    back_info = Catalog.placed_look(back_info, str(container.get_meta("condition", "")), container.get_meta("tags", []))
    var texture: AtlasTexture = Catalog.get_sprite_texture(back_info)
    if texture == null:
        return
    var asset: Dictionary = Catalog.assets.get(asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    # World px from the container, to half a tile behind the stand tile.
    var tile_centre_y: float = floor(container.position.y / 32.0) * 32.0 + 16.0
    var sort_y: float = tile_centre_y - container.position.y + _back_layer_sort_offset(asset)
    var back := Node2D.new()
    back.set_meta("back_layer_of", container.get_meta("object_id", null))
    back.set_meta("sheet", str(back_info.get("sheet", "")))
    back.z_index = container.z_index
    back.position = container.position + Vector2(0.0, sort_y)
    # No snow: the inside is under the roof.
    var sprite: Node2D = _build_sprite_node(back_info, texture, anchor_x, anchor_y, _asset_render_scale(asset))
    # The node sorts at sort_y; the art still lines up with the front's.
    sprite.position.y -= sort_y
    back.add_child(sprite)
    if not StallScenes.shut(Catalog.assets, container):
        # The forge fire goes under the lantern, which hangs over its corner.
        var fire: Sprite2D = ForgeFire.over(str(back_info.get("sheet", "")))
        if fire != null:
            fire.position.y -= sort_y
            back.add_child(fire)
        var lamp := StallLamp.new(self, str(container.get_meta("object_id", "")), str(back_info.get("sheet", "")))
        lamp.position.y = -sort_y
        back.add_child(lamp)
    objects_node.add_child(back)
    container.set_meta("back_layer", back)
    var follower := RemoteTransform2D.new()
    follower.name = BACK_LAYER_FOLLOW
    follower.position = Vector2(0.0, sort_y)
    follower.update_rotation = false
    follower.update_scale = false
    container.add_child(follower)
    follower.remote_path = follower.get_path_to(back)
    if not container.has_meta("back_layer_hooked"):
        container.set_meta("back_layer_hooked", true)
        container.tree_exiting.connect(_free_back_layer.bind(container))
    stall_doors.draw(container)
    _sync_smoke(container)

## A smithy's chimney smokes while its stall is open (the forge is lit).
func _sync_smoke(container: Node2D) -> void:
    var smoke: Node2D = container.get_node_or_null(CHIMNEY_SMOKE)
    var lit: bool = StallScenes.trade_of(container) == "smithy" and not StallScenes.shut(Catalog.assets, container)
    if smoke == null:
        if not lit:
            return
        smoke = ChimneySmoke.new()
        smoke.name = CHIMNEY_SMOKE
        var back = container.get_meta("back_layer") if container.has_meta("back_layer") else null
        if is_instance_valid(back):
            smoke.flue = ChimneySmoke.forge_flue(str(back.get_meta("sheet", "")))
        smoke.clock = engine_now_unix       # the village's wind is read on it
        smoke.z_index = 1       # over whoever walks behind the stall
        container.add_child(smoke)
    smoke.light(lit)

const CHIMNEY_SMOKE := "ChimneySmoke"

## A building with a hearth chimney (ChimneySmoke.HEARTH_FLUES: the Tavern and
## the Inn) always smokes (LLM-1631), as its room always shows a fire: wood
## smoke while its hearth burns (LLM-1224: until the hearth_lit_until meta on
## the engine clock), a wisp while it has no wood on it. The Meeting House's fire
## goes out, and its chimney is bare (ChimneySmoke.GOES_OUT). Before the first world
## read gives the clock, a fire with a burn-out time counts as burning.
func sync_hearth_smoke(container: Node2D) -> void:
    var flue = ChimneySmoke.hearth_flue(str(container.get_meta("asset_id", "")))
    var smoke: Node2D = container.get_node_or_null(HEARTH_SMOKE)
    if flue == null:
        return
    var until: float = float(container.get_meta("hearth_lit_until", 0.0))
    var now := engine_now_unix()
    var burning: bool = until > 0.0 and (now <= 0.0 or now < until)
    if smoke == null:
        smoke = ChimneySmoke.new()
        smoke.name = HEARTH_SMOKE
        smoke.z_index = 1       # over whoever walks behind the building
        smoke.flue = flue
        smoke.banked = not str(container.get_meta("asset_id", "")) in ChimneySmoke.GOES_OUT
        smoke.clock = engine_now_unix
        container.add_child(smoke)
    smoke.out_at = until
    smoke.wood_fire(burning)

const HEARTH_SMOKE := "HearthSmoke"

## Whatever smokes by who is inside: the Bloomery's furnace and a home's
## chimney. Called with the building a villager went into or came out of.
func sync_inside_smoke(container) -> void:
    sync_furnace_smoke(container)
    sync_home_smoke(container)
    sync_cider_work(container)
    sync_saw_work(container)

## Whether a villager (not a player) is inside the building `id`: a home's fire
## burns while one is home (LLM-1277).
func villager_home(id: String) -> bool:
    if id == "":
        return false
    for npc in placed_npcs.values():
        if is_instance_valid(npc) and str(npc.get_meta("actor_kind", "")) != "pc" \
                and str(npc.get_meta("inside_structure_id", "")) == id:
            return true
    return false

## Whether the engine says that this home's fire is out, for want of wood or to
## save it (LLM-1581): then nobody's being home lights it.
func home_fire_out(id: String) -> bool:
    var node = placed_objects.get(id, null)
    return node != null and is_instance_valid(node) and bool(node.get_meta("home_fire_out", false))

## A painted home's chimney (ChimneySmoke.HOME_FLUES) smokes (LLM-1277): wood
## smoke while a villager is home, a thin wisp off the banked fire while nobody
## is, and nothing at all while its fire is out (home_fire_out). Kept current from both sides, as the Bloomery's: the home's
## placement and every villager's coming in or going out. A null container or
## any other building is a no-op.
func sync_home_smoke(container) -> void:
    if not container is Node2D:
        return
    var flue = ChimneySmoke.home_flue(str(container.get_meta("asset_id", "")))
    if flue == null:
        return
    var smoke: Node2D = container.get_node_or_null(HOME_SMOKE)
    if smoke == null:
        smoke = ChimneySmoke.new()
        smoke.name = HOME_SMOKE
        smoke.z_index = 1       # over whoever walks behind the house
        smoke.flue = flue
        smoke.clock = engine_now_unix       # the village's wind is read on it
        container.add_child(smoke)
    var out: bool = container.get_meta("home_fire_out", false)
    smoke.banked = not out
    smoke.wood_fire(not out and villager_home(str(container.get_meta("object_id", ""))))

const HOME_SMOKE := "HomeSmoke"

## Asset id -> true: the homes' pictures already warned of.
var _flueless_homes: Dictionary = {}

## Which buildings are homes is live data no repo check can see, so a home's
## picture left out of ChimneySmoke's flues would just never smoke (LLM-1367):
## warn of it, once a picture. A player's home (a tent) has no chimney. The
## objects are placed before the villagers, so the home is there to look at.
func _warn_flueless_home(npc) -> void:
    if npc == null or str(npc.get_meta("actor_kind", "")) == "pc":
        return
    var home = placed_objects.get(str(npc.get_meta("home_structure_id", "")), null)
    if home == null:
        return
    var asset_id := str(home.get_meta("asset_id", ""))
    if ChimneySmoke.has_flue(asset_id) or _flueless_homes.has(asset_id):
        return
    _flueless_homes[asset_id] = true
    push_warning("A villager lives in asset %s, which has no chimney smoke: give it a flue in chimney_smoke.gd HOME_FLUES" % asset_id)

## The Bloomery (LLM-1261) smokes while anyone is inside it working the
## furnace: coal smoke from the stack and a low haze about the furnace mouth
## (ChimneySmoke.haze), and whoever is inside works the furnace in bouts
## (_sync_furnace_work). Kept current from both sides: the building's placement
## and every villager's coming in or going out (apply_npc_inside_change, and the
## villager list on load). A null container or any other building is a no-op.
func sync_furnace_smoke(container) -> void:
    if not container is Node2D or str(container.get_meta("asset_id", "")) != ChimneySmoke.BLOOMERY:
        return
    var id := str(container.get_meta("object_id", ""))
    var lit := false
    for npc in placed_npcs.values():
        if is_instance_valid(npc):
            var here := str(npc.get_meta("inside_structure_id", "")) == id
            lit = lit or here
            _sync_furnace_work(npc, container, here)
    for part in [FURNACE_STACK, FURNACE_HAZE]:
        var smoke: Node2D = container.get_node_or_null(part)
        if smoke == null:
            if not lit:
                continue
            smoke = ChimneySmoke.new()
            smoke.name = part
            smoke.clock = engine_now_unix       # the village's wind is read on it
            if part == FURNACE_HAZE:
                # The haze stays in the shed's own layer, so the y-sort draws
                # it with the shed: over whoever is behind it, under whoever
                # stands before it, the ironmaster at the furnace mouth too.
                smoke.haze()
            else:
                smoke.z_index = 1       # over whoever walks behind the shed
                smoke.stack()
            container.add_child(smoke)
        smoke.light(lit)

## A villager inside the Bloomery works its furnace in bouts (furnace_work.gd);
## out of it, they stop. Their FurnaceWork node is only ever for this Bloomery,
## so a scan of another building leaves it be.
func _sync_furnace_work(npc: Node2D, bloomery: Node2D, here: bool) -> void:
    var work = npc.get_node_or_null(FURNACE_WORK)
    if here:
        if work == null:
            work = FurnaceWork.new()
            work.name = FURNACE_WORK
            work.world = self
            npc.add_child(work)
        work.bloomery = bloomery        # the Bloomery placed anew: its new node
    elif work != null and work.bloomery == bloomery:
        npc.remove_child(work)
        work.queue_free()

## The cider mill (LLM-1561) has its yard worked by whoever is inside while a batch is
## on (cider_work.gd). One node on the mill, there as long as the mill is.
func sync_cider_work(container) -> void:
    if not container is Node2D or str(container.get_meta("asset_id", "")) != CiderWork.MILL or container.has_node(CIDER_WORK):
        return
    var work := CiderWork.new()
    work.name = CIDER_WORK
    work.world = self
    work.mill = container
    container.add_child(work)

## The sawmill (LLM-1528): its wheel, its saw and its log are drawn by a node of their
## own (saw_work.gd), there as long as the mill is.
func sync_saw_work(container) -> void:
    if not container is Node2D or str(container.get_meta("asset_id", "")) != SawWork.MILL or container.has_node(SAW_WORK):
        return
    var work := SawWork.new()
    work.name = SAW_WORK
    work.world = self
    work.mill = container
    container.add_child(work)

## The name of a tree's FelledTree node.
const FELLED_TREE := "FelledTree"

## The picture of a tree that a change of its state fells, or {} for any other change.
func standing_tree(container: Node2D, old_state: String, new_state: String) -> Dictionary:
    if ForestTree.stage(old_state) != ForestTree.FULL or not ForestTree.is_felled(new_state):
        return {}
    return FelledTree.picture_of(Catalog, container, old_state)

## A felled tree lies beside its stump until it is cut up (felled_tree.gd, LLM-1722).
## With standing, the picture it had a moment ago, it falls now.
func sync_felled_tree(container: Node2D, standing: Dictionary = {}) -> void:
    var lying: Node2D = container.get_node_or_null(FELLED_TREE)
    var state := str(container.get_meta("current_state", ""))
    if not ForestTree.is_felled(state):
        if lying != null:
            container.remove_child(lying)
            lying.queue_free()
        return
    var picture := standing if not standing.is_empty() \
        else FelledTree.standing_picture(Catalog, str(container.get_meta("asset_id", "")), state)
    if picture.is_empty():
        return
    if lying != null:
        lying.dress(picture)
    else:
        lying = FelledTree.new()
        lying.name = FELLED_TREE
        container.add_child(lying)
        lying.setup(self, container, picture, not standing.is_empty())
        _reaim_work_on(str(container.get_meta("object_id", "")))
    # Under the stump's picture, which the trunk tips off.
    container.move_child(lying, 0)

## The felled tree that the container cuts up, or null.
func _felled_tree_of(container: Node2D) -> Node2D:
    if str(container.get_meta("source_activity_kind", "")) != "harvest":
        return null
    var target: Node2D = placed_objects.get(str(container.get_meta("source_activity_object_id", "")), null)
    return target.get_node_or_null(FELLED_TREE) if target != null and is_instance_valid(target) else null

## Put the man who fells a tree, or cuts it up, where the tree says (FelledTree.pose).
## He walks there, and is drawn before the trunk.
func _pose_at_felled_tree(container: Node2D, sprite: AnimatedSprite2D, lying: Node2D) -> void:
    container.set_meta("at_felled_tree", true)
    sprite.z_index = 1
    var at: Dictionary = lying.pose(container, WorkAim.strike_points(sprite))
    if at["step"] is Vector2 and _walk_to_well(container, sprite, at["step"]):
        return
    container.set_meta("facing", at["facing"])
    play_npc_animation(container, at["facing"], at["motion"])
    if at["step"] is Vector2:
        _step_work_sprite(sprite, at["step"])
    if at["motion"] == "chop":
        _watch_work_strikes(container, sprite)

## The pace of a walk, for what is drawn off the engine's tiles.
func walk_speed() -> float:
    return VillageApi.walk_speed_px_per_s()

## A tree shudders under the axe: its picture rocks on its foot.
func _shudder(tree: Node2D) -> void:
    for child in tree.get_children():
        if (child is Sprite2D or child is AnimatedSprite2D) and not child.is_queued_for_deletion():
            var place: Vector2 = child.get_meta("still", child.position)
            child.set_meta("still", place)
            var tween: Tween = child.create_tween()
            for turn: float in [0.007, -0.005, 0.003, 0.0]:
                tween.tween_method(func(a: float) -> void:
                    child.rotation = a
                    child.position = place.rotated(a), child.rotation, turn, 0.06)
            return

const CIDER_WORK := "CiderWork"
const SAW_WORK := "SawWork"
const FURNACE_WORK := "FurnaceWork"
const FURNACE_STACK := "FurnaceStack"
const FURNACE_HAZE := "FurnaceHaze"
const BACK_LAYER_FOLLOW := "BackLayerFollow"

## Where the back layer sorts, world px from the anchor tile's centre: half a
## tile behind the stand tile's centre (the anchor's row when there is no
## stand tile).
func _back_layer_sort_offset(asset: Dictionary) -> float:
    var sy = asset.get("stand_offset_y", null)
    var stand: float = float(sy) * 32.0 if sy != null else 0.0
    return stand - 16.0

## A null default to get_meta still logs an error for a missing key, so
## has_meta first.
func _free_back_layer(container: Node2D) -> void:
    if not container.has_meta("back_layer"):
        return
    var back = container.get_meta("back_layer")
    if is_instance_valid(back):
        back.queue_free()
    container.remove_meta("back_layer")

## Attach an overlay asset to a placed parent object (from the editor).
## The overlay renders as a child node at the parent's slot offset.
func add_attachment(overlay_asset_id: String, parent_node: Node2D) -> void:
    var parent_id = parent_node.get_meta("object_id", null)
    if parent_id == null:
        return

    var state_info = Catalog.get_state(overlay_asset_id)
    if state_info == null:
        return

    var texture: AtlasTexture = Catalog.get_sprite_texture(state_info)
    if texture == null:
        return

    var asset = Catalog.assets.get(overlay_asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    var fits_slot: String = asset.get("fits_slot", "")

    # Find the slot offset on the parent
    var parent_asset_id: String = parent_node.get_meta("asset_id", "")
    var slots: Array = Catalog.get_slots(parent_asset_id)
    var slot_offset: Vector2 = Vector2.ZERO
    for slot in slots:
        if slot.get("slot_name", "") == fits_slot:
            slot_offset = Vector2(slot.get("offset_x", 0), slot.get("offset_y", 0))
            break

    var container = Node2D.new()
    container.position = slot_offset
    container.z_index = 1
    container.set_meta("asset_id", overlay_asset_id)
    container.set_meta("placed_by", Auth.username)
    container.set_meta("owner", "")
    container.set_meta("display_name", "")
    container.set_meta("attached_to", str(parent_id))

    var sprite_node: Node2D = _create_sprite_node(state_info, texture, anchor_x, anchor_y, _asset_render_scale(asset), asset)
    container.add_child(sprite_node)
    attach_state_light(container, state_info)
    parent_node.add_child(container)
    # Force visual refresh
    container.visible = false
    container.visible = true

    _save_attachment(overlay_asset_id, parent_node.position, str(parent_id), container)

func _save_attachment(asset_id: String, pos: Vector2, parent_id: String, node: Node2D) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var payload = JSON.stringify({
        "asset_id": asset_id,
        "x": pos.x,
        "y": pos.y,
        "attached_to": parent_id
    })

    http.request_completed.connect(_on_object_saved.bind(http, node))
    var headers_arr = Auth.auth_headers()
    http.request(api_base + "/api/village/admin/object/create", headers_arr, HTTPClient.METHOD_POST, payload)

## Add a new object to the world (from the editor).
## Returns the created container node so the editor can auto-select it.
## The engine has stored an object that was placed here: its node has its id now.
signal object_saved(node: Node2D)

func add_object(asset_id: String, world_pos: Vector2) -> Node2D:
    var state_info = Catalog.get_state(asset_id)
    if state_info == null:
        return null

    var texture: AtlasTexture = Catalog.get_sprite_texture(state_info)
    if texture == null:
        return null

    var asset = Catalog.assets.get(asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    var default_state: String = asset.get("defaultState", asset.get("default_state", "default"))

    var container = Node2D.new()
    container.position = world_pos
    container.set_meta("asset_id", asset_id)
    container.set_meta("placed_by", Auth.username)
    container.set_meta("owner", "")
    container.set_meta("display_name", "")

    var sprite_node: Node2D = _create_sprite_node(state_info, texture, anchor_x, anchor_y, _asset_render_scale(asset), asset)
    container.add_child(sprite_node)
    attach_state_light(container, state_info)
    objects_node.add_child(container)
    # A stall's side wall is its back layer's (LLM-1162).
    container.set_meta("current_state", state_info.get("state", default_state))
    sync_back_layer(container)
    # Force visual refresh — same HTML5 y-sort renderer bug as drag-to-move
    container.visible = false
    container.visible = true

    _save_object(asset_id, default_state, world_pos, container)
    return container

func _save_object(asset_id: String, state: String, pos: Vector2, node: Node2D) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var payload = JSON.stringify({
        "asset_id": asset_id,
        "x": pos.x,
        "y": pos.y
    })

    http.request_completed.connect(_on_object_saved.bind(http, node))
    var headers_arr = Auth.auth_headers()
    http.request(api_base + "/api/village/admin/object/create", headers_arr, HTTPClient.METHOD_POST, payload)

func _on_object_saved(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest, node: Node2D) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code < 200 or response_code >= 300:
        push_error("Failed to save object")
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json != null and json.has("id"):
        var obj_id = json["id"]
        # If the WS echo arrived first, it created a duplicate — remove it
        if placed_objects.has(obj_id):
            var ws_node = placed_objects[obj_id]
            if ws_node != node:
                ws_node.queue_free()
        node.set_meta("object_id", obj_id)
        node.set_meta("placed_by", json.get("placed_by", ""))
        node.set_meta("owner", json.get("owner", ""))
        node.set_meta("display_name", json.get("display_name", ""))
        # Adopt attached_to so an overlay placement's optimistic node carries
        # its parent link (the WS echo is deduped away for the placing client).
        # Root placements omit it server-side → "".
        node.set_meta("attached_to", json.get("attached_to", ""))
        placed_objects[obj_id] = node
        roaming_fish.placed(node)
        # Mark as locally created so any late WS echo is ignored
        if event_client != null:
            event_client.mark_local_object(obj_id)
        # LLM-249: a structure-category asset must ALSO become a first-class
        # Structure, or it stays a dead decorative object NPCs can't move_to and
        # can't be assigned as a home/work anchor. Auto-promote on placement
        # (root placements only — an overlay is never a building). Bare props
        # (wells, benches, signs) stay plain village_objects.
        var asset_id_meta: String = str(node.get_meta("asset_id", ""))
        var asset_cat: String = str(Catalog.assets.get(asset_id_meta, {}).get("category", ""))
        if asset_cat == "structure" and str(node.get_meta("attached_to", "")) == "":
            _promote_to_structure(obj_id, node)
        object_saved.emit(node)

## Promote a freshly-placed structure-category object into a first-class
## Structure (LLM-249). The engine mints a Structure sharing the object's id
## (the shared-identity bridge) so NPCs can move_to it by name and it can be set
## as a home/work anchor — navigable immediately, no engine restart. On success
## the placing client flips the node to has_interior locally so clicking it now
## walks INSIDE (structure_enter) instead of to a loiter slot. Other connected
## clients flip the same meta off the object_promoted_to_structure broadcast
## (event_client.gd), so this local write is only a latency shortcut for the
## placing client, not the sole path.
func _promote_to_structure(object_id: String, node: Node2D) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var payload = JSON.stringify({"object_id": object_id})
    http.request_completed.connect(func(result, response_code, _headers, _body):
        http.queue_free()
        if not Auth.check_response(response_code):
            return
        if result != HTTPRequest.RESULT_SUCCESS or response_code < 200 or response_code >= 300:
            push_error("Failed to promote object to structure")
            return
        if is_instance_valid(node):
            node.set_meta("has_interior", true)
            if seen_ground != null:
                seen_ground.buildings_changed()
            # A doorless structure promotes fine and is a valid workplace, but no
            # one can enter it or live there (LLM-344). Warn the admin so they
            # drag the door marker — the door lives on the asset, so setting it
            # once fixes every past and future placement of this asset.
            var asset_id: String = str(node.get_meta("asset_id", ""))
            var asset: Dictionary = Catalog.assets.get(asset_id, {})
            if asset.get("door_offset_x", null) == null or asset.get("door_offset_y", null) == null:
                Toast.warning("This building has no door, so no one can enter it or live here. Drag the door marker in the editor to set one.")
    )
    var headers_arr = Auth.auth_headers()
    var err := http.request(api_base + "/api/village/admin/object/promote-to-structure", headers_arr, HTTPClient.METHOD_POST, payload)
    if err != OK:
        # request() never started, so request_completed will never fire — free the
        # node now instead of leaking it.
        http.queue_free()
        push_error("Failed to start promote object-to-structure request: " + str(err))
        return

## Remove an object from the world and the server, at once: the editor asks before it
## calls this (editor.gd, _delete_selected).
func remove_object(node: Node2D) -> void:
    var obj_id = node.get_meta("object_id", null)
    if obj_id == null:
        node.queue_free()
        return
    placed_objects.erase(obj_id)
    _delete_object(obj_id)
    node.queue_free()

## Move an object to a new position and persist it to the server.
func move_object(node: Node2D, new_pos: Vector2) -> void:
    var obj_id = node.get_meta("object_id", null)
    if obj_id == null:
        return
    _update_object_position(obj_id, new_pos)

func _update_object_position(obj_id, pos: Vector2) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var payload = JSON.stringify({
        "object_id": str(obj_id),
        "x": pos.x,
        "y": pos.y
    })

    var headers_arr = Auth.auth_headers()
    http.request_completed.connect(func(r, c, h, b):
        http.queue_free()
        Auth.check_response(c)
    )
    http.request(api_base + "/api/village/admin/object/move", headers_arr, HTTPClient.METHOD_POST, payload)

func _delete_object(obj_id) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    var headers: PackedStringArray = Auth.auth_headers()
    var payload = JSON.stringify({"object_id": str(obj_id)})
    http.request_completed.connect(func(r, c, h, b):
        http.queue_free()
        Auth.check_response(c)
    )
    http.request(api_base + "/api/village/admin/object/delete", headers, HTTPClient.METHOD_POST, payload)

## Fetch village agents to build the owner display name lookup.
func _load_agents() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    http.request_completed.connect(_on_agents_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    http.request(api_base + "/api/village/agents", headers)

func _on_agents_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Failed to load agents: result=" + str(result) + " code=" + str(response_code))
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        return

    # Reset before refilling — load_agents can run again (WS reconnect resync,
    # re-auth flow) and appending would leave duplicate rows in the owner
    # dropdown. The agent dropdown is fed separately by _load_agent_drivers.
    actor_names.clear()
    for agent in json:
        var actor_id: String = agent.get("id", "")
        # v2 AgentDTO carries display_name (v1 used "name").
        var display_name: String = agent.get("display_name", "")
        if display_name == "":
            continue
        # Every actor has an id; owner refs resolve against this map.
        if actor_id != "":
            actor_names[actor_id] = display_name
    # The owner dropdown lists every actor (by GUID), sorted by display name —
    # ownership is a per-actor owner_actor_id, so any actor is a valid owner. LLM-122.
    actor_list = actor_names.keys()
    # str()-wrap defends the comparator against any non-String value sneaking into
    # actor_names (display names are Strings today; this stays robust if that changes).
    actor_list.sort_custom(func(a, b): return str(actor_names.get(a, a)).naturalnocasecmp_to(str(actor_names.get(b, b))) < 0)

## Load the assignable-driver catalog for the NPC "agent" dropdown from
## /api/village/agent-drivers. The server returns a de-duplicated, sorted list
## of driver slugs (the shared VAs plus every distinct dedicated VA in use),
## independent of which actors currently use them. This replaces the old
## per-actor derivation that duplicated shared VAs and mislabeled them with an
## actor's display name (LLM-256), mirroring the LLM-122 fix for the owner
## dropdown. Can run again on WS reconnect / re-auth, so it resets first.
func _load_agent_drivers() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    http.request_completed.connect(_on_agent_drivers_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var err = http.request(api_base + "/api/village/agent-drivers", headers)
    if err != OK:
        # request() failed synchronously, so request_completed never fires —
        # free the node here or it leaks.
        push_error("Failed to request agent drivers: " + str(err))
        http.queue_free()

func _on_agent_drivers_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Failed to load agent drivers: result=" + str(result) + " code=" + str(response_code))
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        return

    # Server sends a de-duplicated, sorted slug list; the dropdown labels each
    # entry by its slug. Reset first so a reconnect resync doesn't stack a copy.
    agent_list.clear()
    for slug in json:
        if slug is String and slug != "":
            agent_list.append(slug)

## Set the owner of an object and persist to the server.
func set_object_owner(node: Node2D, owner: String) -> void:
    var obj_id = node.get_meta("object_id", null)
    if obj_id == null:
        return
    node.set_meta("owner", owner)
    _update_object_owner(obj_id, owner)

func _update_object_owner(obj_id, owner: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    # v2 set-owner takes owner_actor_id as a plain string; empty = clear owner.
    var payload = JSON.stringify({"object_id": str(obj_id), "owner_actor_id": owner})

    var headers_arr = Auth.auth_headers()
    http.request_completed.connect(func(r, c, h, b):
        http.queue_free()
        Auth.check_response(c)
    )
    http.request(api_base + "/api/village/admin/object/set-owner", headers_arr, HTTPClient.METHOD_POST, payload)

## Set the display name of an object and persist to the server.
func set_object_display_name(node: Node2D, display_name: String) -> void:
    var obj_id = node.get_meta("object_id", null)
    if obj_id == null:
        return
    node.set_meta("display_name", display_name)
    _update_object_display_name(obj_id, display_name)

func _update_object_display_name(obj_id, display_name: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    # v2 set-display-name takes display_name as a plain string; empty clears it.
    var payload = JSON.stringify({"object_id": str(obj_id), "display_name": display_name})

    var headers_arr = Auth.auth_headers()
    http.request_completed.connect(func(r, c, h, b):
        http.queue_free()
        Auth.check_response(c)
    )
    http.request(api_base + "/api/village/admin/object/set-display-name", headers_arr, HTTPClient.METHOD_POST, payload)

## Set the display name of an NPC and persist to the server.
## Stashes the name on the container immediately for optimistic UI; the
## npc_display_name_changed WS broadcast echoes it back and is idempotent.
func set_npc_display_name(container: Node2D, display_name: String) -> void:
    var npc_id = container.get_meta("npc_id", null)
    if npc_id == null:
        return
    container.set_meta("display_name", display_name)
    _post_npc_admin(npc_id, "set-display-name", {"display_name": display_name})

## Link or unlink the llm_memory_agent for an NPC. Empty string unlinks.
func set_npc_agent(container: Node2D, agent: String) -> void:
    var npc_id = container.get_meta("npc_id", null)
    if npc_id == null:
        return
    var value = null
    if agent != "":
        value = agent
        container.set_meta("llm_memory_agent", agent)
    else:
        container.remove_meta("llm_memory_agent")
    _post_npc_admin(npc_id, "set-agent", {"llm_memory_agent": value})

## Link or unlink the home structure for an NPC. Empty string unlinks.
func set_npc_home_structure(container: Node2D, structure_id: String) -> void:
    _set_npc_structure(container, "set-home-structure", structure_id)

## Link or unlink the work structure for an NPC. Empty string unlinks.
func set_npc_work_structure(container: Node2D, structure_id: String) -> void:
    _set_npc_structure(container, "set-work-structure", structure_id)

## Update the NPC's schedule in one atomic PATCH. start_min/end_min are
## sent as null when -1 (worker inherits dawn/dusk); otherwise as
## integers.
##
## ZBBS-HOME-251 dropped the legacy interval/start_h/end_h trio. Calls
## that still pass them at compile sites must be updated.
func set_npc_schedule(container: Node2D, start_min: int, end_min: int) -> void:
    var npc_id = container.get_meta("npc_id", null)
    if npc_id == null:
        return
    var payload: Dictionary = {}
    if start_min >= 0 and end_min >= 0:
        payload["schedule_start_minute"] = start_min
        payload["schedule_end_minute"] = end_min
    else:
        payload["schedule_start_minute"] = null
        payload["schedule_end_minute"] = null
    if start_min >= 0 and end_min >= 0:
        container.set_meta("schedule_start_minute", start_min)
        container.set_meta("schedule_end_minute", end_min)
    else:
        container.remove_meta("schedule_start_minute")
        container.remove_meta("schedule_end_minute")
    _post_npc_admin(npc_id, "set-schedule", payload)

## POST /api/village/objects/{id}/tags — add a per-instance tag. The WS
## event village_object_tags_updated comes back with the authoritative set
## and refreshes the selection panel if it's showing this object.
func add_object_tag(object_id: String, tag: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, _b):
        http.queue_free()
        if code >= 300:
            push_error("Add object tag failed: " + str(code))
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var url: String = Auth.api_base + "/api/village/admin/object/add-tag"
    var body: String = JSON.stringify({"object_id": object_id, "tag": tag})
    http.request(url, headers, HTTPClient.METHOD_POST, body)

## POST /api/village/admin/npc/add-attribute — add an attribute slug to the
## NPC's actor_attribute set. The WS event npc_attributes_changed comes
## back with the authoritative list and refreshes the editor panel chips
## if this NPC is the current selection. Idempotent server-side. (ZBBS-HOME-309
## rewired this off the dead v1 POST /api/village/npcs/{id}/attributes.)
func add_npc_attribute(npc_id: String, slug: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, _b):
        http.queue_free()
        if code >= 300:
            push_error("Add npc attribute failed: " + str(code))
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var url: String = Auth.api_base + "/api/village/admin/npc/add-attribute"
    var body: String = JSON.stringify({"npc_id": npc_id, "slug": slug})
    http.request(url, headers, HTTPClient.METHOD_POST, body)

## POST /api/village/admin/npc/remove-attribute. (ZBBS-HOME-309 rewired this
## off the dead v1 DELETE /api/village/npcs/{id}/attributes/{slug}.)
func remove_npc_attribute(npc_id: String, slug: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, _b):
        http.queue_free()
        if code >= 300:
            push_error("Remove npc attribute failed: " + str(code))
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var url: String = Auth.api_base + "/api/village/admin/npc/remove-attribute"
    var body: String = JSON.stringify({"npc_id": npc_id, "slug": slug})
    http.request(url, headers, HTTPClient.METHOD_POST, body)

## DELETE /api/village/objects/{id}/tags/{tag}.
func remove_object_tag(object_id: String, tag: String) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, _b):
        http.queue_free()
        if code >= 300:
            push_error("Remove object tag failed: " + str(code))
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var url: String = Auth.api_base + "/api/village/admin/object/remove-tag"
    var body: String = JSON.stringify({"object_id": object_id, "tag": tag})
    http.request(url, headers, HTTPClient.METHOD_POST, body)

## PATCH /api/village/objects/{id}/loiter-offset — set the per-instance
## loiter offset where visiting NPCs stand. Both values are tile-unit ints,
## or both null to clear the override (engine falls back to door_offset).
func set_object_loiter_offset(object_id: String, ox, oy) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, _b):
        http.queue_free()
        if code >= 300:
            push_error("Set loiter offset failed: " + str(code))
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var url: String = Auth.api_base + "/api/village/admin/object/set-loiter-offset"
    # v2 set-loiter-offset keys the offset as x/y (nullable tile ints; both null clears).
    var body_dict: Dictionary = {
        "object_id": object_id,
        "x": ox,
        "y": oy,
    }
    http.request(url, headers, HTTPClient.METHOD_POST, JSON.stringify(body_dict))

## WS event — loiter offset changed (us or another admin). Update meta
## and emit a signal so the marker can repaint if this object is selected.
signal object_loiter_offset_changed(object_id: String, ox, oy)

func apply_object_loiter_offset_changed(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    if object_id == "" or not placed_objects.has(object_id):
        return
    var node: Node2D = placed_objects[object_id]
    var ox = data.get("loiter_offset_x", null)
    var oy = data.get("loiter_offset_y", null)
    node.set_meta("loiter_offset_x", ox)
    node.set_meta("loiter_offset_y", oy)
    # Server recomputes effective on every change and broadcasts both;
    # store both so the marker stays in sync without recomputing.
    node.set_meta("effective_loiter_offset_x", data.get("effective_loiter_offset_x", null))
    node.set_meta("effective_loiter_offset_y", data.get("effective_loiter_offset_y", null))
    object_loiter_offset_changed.emit(object_id, ox, oy)

## WS event — another admin (or ourselves) added or removed a tag on a
## placed object. Update our container meta, then fan out a local signal
## so the selection panel re-renders its tag chips if this object is open.
signal object_tags_updated(object_id: String, tags: Array)

## WS event — an NPC (or PC) spoke. Carries id/name/text/kind/at so the
## talk panel and the speech bubble manager can both subscribe. id is the
## actor.id (NPC or PC) so the bubble manager can attach a bubble Node as
## a child of the right container in placed_npcs / placed_pcs. `at` is the
## ISO timestamp from the server broadcast — the talk panel's room log
## prefixes each line with a clock time so the player can scan the
## conversation chronologically. Emitted by event_client when an
## `npc_spoke` event lands.
## mentions (Phase C of sales-and-gifts) is the optional list of item_kind
## names the speaker referenced in their text. Vendors populate this so
## the customer's pay-modal item dropdown can be built from real stock
## the vendor mentioned. Empty array when the speak didn't reference
## goods (or the speaker isn't a vendor).
## speaker_x / speaker_y are the speaker's tile at the moment of speaking.
## Outdoor speech uses them as a Chebyshev-distance filter on the talk
## panel side (two PCs walking the road can talk if they're within ~6
## tiles of each other). Indoor speech ignores them — structure_id is
## already enough to scope the audience.
signal npc_spoke(npc_id: String, name: String, text: String, kind: String, at: String, structure_id: String, mentions: Array, speaker_x: float, speaker_y: float, room_id: String, addressee_id: String, addressee_name: String, mention_prices: Dictionary, huddle_scoped: bool, recipient_ids: Array)

# PC's current audibility scope — mirrors talk_panel's loaded_structure_id
# / loaded_room_id, kept here so apply_npc_spoke can suppress speech
# bubbles that originate in a different room within the same structure.
# Empty strings mean public scope (common room or outdoor). Updated by
# main.gd from talk_panel's audience_scope_changed signal.
var _audience_structure_id := ""
var _audience_room_id := ""

func set_audience_scope(structure_id: String, room_id: String) -> void:
    _audience_structure_id = structure_id
    _audience_room_id = room_id

func apply_npc_spoke(data: Dictionary) -> void:
    # v2 npc_spoke frame keys the speaker as `id` (spokeWireDTO in
    # engine/sim/httpapi/translate.go); the legacy v1 `npc_id` is kept as a
    # fallback for old frames. v2 sends no `name` — resolve it from the
    # rendered roster instead (same id->name pattern as the movement/pay
    # handlers), falling back to the id when the speaker isn't placed.
    var npc_id: String = str(data.get("id", data.get("npc_id", "")))
    var name: String = str(data.get("name", ""))
    if name == "":
        name = display_name_for(npc_id)
    var text: String = str(data.get("text", ""))
    var kind: String = str(data.get("kind", "npc"))
    var at: String = str(data.get("at", ""))
    # structure_id scopes which structure the speech happened in. Empty
    # for outdoor speech. Talk panel filters on it so a PC at the
    # apothecary doesn't see tavern dialogue.
    var structure_id: String = str(data.get("structure_id", ""))
    # room_id refines structure_id with subspace scope (ZBBS-149). Empty
    # for common-room or outdoor speakers (public scope); set to the
    # speaker's inside_room_id when in a private/staff room. Talk panel
    # filters on equality with the PC's loaded_room_id — without this,
    # tavern-common speech leaks into private bedrooms.
    var room_id: String = str(data.get("room_id", ""))
    var mentions: Array = []
    var raw_mentions = data.get("mentions", null)
    if typeof(raw_mentions) == TYPE_ARRAY:
        for m in raw_mentions:
            if typeof(m) == TYPE_STRING:
                mentions.append(m)
    # Optional unit-price hints per mentioned item, sourced from
    # scene_quote rows the speaker has on file in this huddle. The
    # talk panel uses this to pre-fill the buyer's pay-modal amount
    # when the vendor has quoted a price. Empty when the speaker
    # hasn't quoted anything for the mentioned items.
    var mention_prices: Dictionary = {}
    var raw_prices = data.get("mention_prices", null)
    if typeof(raw_prices) == TYPE_DICTIONARY:
        for k in raw_prices.keys():
            mention_prices[str(k)] = int(raw_prices[k])
    var speaker_x: float = float(data.get("speaker_x", 0.0))
    var speaker_y: float = float(data.get("speaker_y", 0.0))
    # Addressee fields populated by deliberation broadcasts (counter /
    # decline) so the panel can render "John (to Ezekiel): ..." for
    # NPC-NPC haggles overheard from across the room. Empty for regular
    # speak / take_break / eviction-ask which target the room rather than
    # one specific listener.
    var addressee_id: String = str(data.get("addressee_id", ""))
    var addressee_name: String = str(data.get("addressee_name", ""))
    # Huddle audience (ZBBS-HOME-372): v2 frames carry recipient_ids (the
    # huddle members the engine chose as the audience). Forwarded so the talk
    # panel can scope its log by huddle membership rather than the v1
    # structure/room geometry these frames don't carry. has_huddle_scope keys
    # on POSITIVE huddle evidence (a huddle_id/recipient_ids key present), not
    # merely "no geometry" — so an old/malformed geometry-less frame still
    # routes to the panel's legacy range filter instead of being dropped by an
    # empty recipient set (code_review).
    var recipient_ids: Array = []
    var raw_recipients = data.get("recipient_ids", null)
    if typeof(raw_recipients) == TYPE_ARRAY:
        for r in raw_recipients:
            recipient_ids.append(str(r))
    var has_huddle_scope := data.has("huddle_id") or data.has("recipient_ids")
    if npc_id == "" or text == "":
        return
    # Bubble suppression for out-of-scope speech. Mirrors the talk-panel
    # predicate so the world view doesn't show bubbles the panel filters.
    # The v2 npc_spoke frame is huddle-scoped (huddle_id/recipient_ids) and
    # carries NO structure_id/room_id, so there's no geometric scope to
    # filter on — spawn the bubble over the placed speaker unconditionally.
    # The legacy v1 structure/room suppression below only engages when a
    # frame actually carries a structure_id (old frames):
    #   1. Outdoor speech (event structure_id empty): only spawn when the
    #      PC is also outdoors (audience_structure_id empty).
    #   2. Indoor speech: structure_id must match AND room_id must match.
    #      Common-room (room_id="") only spawns to common/outdoor PCs;
    #      private-room (room_id="bed1") only spawns to same-room PCs.
    # KEY PRESENCE — not empty value — distinguishes a v2 frame (no
    # structure_id/room_id key at all; huddle-scoped, the engine already chose
    # the audience) from a v1 frame that explicitly set an empty (public/
    # outdoor) scope. Gating on presence keeps v1's outdoor-suppression intact
    # rather than leaking old public speech indoors (code_review).
    var has_structure_scope := data.has("structure_id") or data.has("room_id")
    var bubble_in_scope := false
    if not has_structure_scope:
        # v2 huddle-scoped frame — spawn over the placed speaker.
        bubble_in_scope = true
    elif structure_id == "":
        bubble_in_scope = (_audience_structure_id == "" and _audience_room_id == "" and room_id == "")
    else:
        bubble_in_scope = (structure_id == _audience_structure_id and room_id == _audience_room_id)
    if bubble_in_scope:
        _spawn_speech_bubble(npc_id, text)
    npc_spoke.emit(npc_id, name, text, kind, at, structure_id, mentions, speaker_x, speaker_y, room_id, addressee_id, addressee_name, mention_prices, has_huddle_scope, recipient_ids)


## Pay-with-item lifecycle frames (ZBBS-WORK-296). The PC drives a buyer
## offer via pc/pay and observes it resolve; the engine broadcasts the
## offer, an optional seller counter, and the terminal outcome. The wire
## frames carry actor ids only (like the movement frames), so we resolve
## buyer/seller ids to display names from the rendered roster HERE, inject
## them into the payload, and re-emit as a signal the talk panel narrates
## into its conversation log. No world-render side effect — pay is
## narration, not a placed entity. Scope/"You" framing is the panel's job
## (it knows the PC's actor id), so these handlers stay presentation-free.
signal pay_offer(data: Dictionary)
signal pay_countered(data: Dictionary)
signal pay_resolved(data: Dictionary)
## A seller posted an offer (LLM-1499). The Pay box opens for one to the player.
signal quote_posted(data: Dictionary)


## Resolve an actor id to its display name from the rendered roster
## (placed_npcs holds NPCs and PCs alike). Falls back to the id itself
## when the actor isn't placed (off-village, not yet bootstrapped) so a
## narration line still reads rather than going blank.
func display_name_for(actor_id: String) -> String:
    if actor_id == "":
        return ""
    var container: Node2D = placed_npcs.get(actor_id, null)
    if container != null:
        var dn = container.get_meta("display_name", "")
        if typeof(dn) == TYPE_STRING and dn != "":
            return dn
    # The speaker's sprite isn't placed in the current view (an NPC talking in a
    # structure the viewer isn't focused on, or one reloaded from a checkpoint
    # that bypassed arrival placement). Fall back to the full agent roster — GET
    # /api/village/agents populates actor_names with every actor's display name —
    # so the talk panel renders a name, not a raw UUID. The raw id survives only
    # as the last resort for a genuinely unknown actor.
    return str(actor_names.get(actor_id, actor_id))


func apply_pay_offer(data: Dictionary) -> void:
    data["buyer_name"] = display_name_for(str(data.get("buyer_id", "")))
    data["seller_name"] = display_name_for(str(data.get("seller_id", "")))
    pay_offer.emit(data)


func apply_pay_countered(data: Dictionary) -> void:
    data["buyer_name"] = display_name_for(str(data.get("buyer_id", "")))
    data["seller_name"] = display_name_for(str(data.get("seller_id", "")))
    pay_countered.emit(data)


func apply_quote_posted(data: Dictionary) -> void:
    data["seller_name"] = display_name_for(str(data.get("seller_id", "")))
    quote_posted.emit(data)


func apply_pay_resolved(data: Dictionary) -> void:
    data["buyer_name"] = display_name_for(str(data.get("buyer_id", "")))
    data["seller_name"] = display_name_for(str(data.get("seller_id", "")))
    pay_resolved.emit(data)


## Meals that take time (an item dwell: stew, porridge) — LLM-758. The engine
## says when one starts (npc_meal_started) and sends one npc_meal_ended per
## need credit; the meal is over when the last credit ends. Kept while the
## room window is closed, so it can lay a running meal's dish when it opens.
## meals: actor id -> {item, structure_id, left}.
signal npc_meal_started(actor_id: String, item: String)
signal npc_meal_ended(actor_id: String, item: String)

var meals: Dictionary = {}


## An /agents read that brought no answer: the lanterns stay as the frames left
## them (LLM-846).
func _end_lantern_load() -> void:
    if lantern_lights != null:
        lantern_lights.end_agents_load()

## An npc_lantern_changed frame (LLM-846): a lantern lit or put out.
func apply_npc_lantern_changed(data: Dictionary) -> void:
    if lantern_lights != null:
        lantern_lights.apply_changed(data)

func apply_npc_meal_started(data: Dictionary) -> void:
    var id := str(data.get("id", ""))
    var item := str(data.get("item", ""))
    if id == "" or item == "":
        return
    _set_meal(id, data)
    npc_meal_started.emit(id, item)


## A meal running, from npc_meal_started or an /agents row. A second helping
## refreshes the credits and resends the frame: the count is set, never added to.
func _set_meal(id: String, data: Dictionary) -> void:
    meals[id] = {"item": str(data.get("item", "")), "structure_id": str(data.get("structure_id", "")),
        "left": maxi(1, int(data.get("credits", 1)))}


func apply_npc_meal_ended(data: Dictionary) -> void:
    var id := str(data.get("id", ""))
    var item := str(data.get("item", ""))
    var meal: Dictionary = meals.get(id, {})
    # Credits are kept per place: a late end of a meal somewhere else is not
    # this one's.
    if meal.is_empty() or str(meal["item"]) != item \
            or str(meal["structure_id"]) != str(data.get("structure_id", "")):
        return
    meal["left"] = int(meal["left"]) - 1
    if int(meal["left"]) > 0:
        return
    meals.erase(id)
    npc_meal_ended.emit(id, item)


## The item `actor_id` is eating at `structure_id`, or "".
func meal_of(actor_id: String, structure_id: String) -> String:
    var meal: Dictionary = meals.get(actor_id, {})
    if meal.is_empty() or str(meal["structure_id"]) != structure_id:
        return ""
    return str(meal["item"])


## Spawn a SpeechBubble child on the speaker's container (NPC or PC).
## Replaces an existing bubble on the same speaker — same NPC speaking
## twice in quick succession should show the latest line, not stack.
## No-op when the speaker isn't currently rendered (off-village PC,
## NPC not yet bootstrapped) — the speech still surfaces in the talk
## panel's room log via the npc_spoke signal.
func _spawn_speech_bubble(npc_id: String, text: String) -> void:
    if npc_id == "" or text == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    var bubble := SpeechBubbleScript.say_over(container, SPEECH_BUBBLE_NODE_NAME, text)
    if is_dark(container.position):
        bubble.visible = false # seen_ground.gd shows it when he comes out

## WS event — generic narration-worthy thing happened in a room.
## Covers act/departure/(future arrival, pay, ...). Subscribers filter
## by structure_id; the data dict carries actor_name, kind, pre-rendered
## text, and the structure_id where it happened. Emitted by event_client
## when a `room_event` event lands.
##
## Speech is intentionally still on its own npc_spoke channel — different
## visual treatment (quoted dialogue vs italic narration) and different
## subscribers, so folding it under room_event would require migrating
## existing consumers (editor's loiter-marker repaint hook, etc.). Worth
## doing as a follow-up; out of scope for the room-events landing.
signal room_event(data: Dictionary)

func apply_room_event(data: Dictionary) -> void:
    var text: String = str(data.get("text", ""))
    if text == "":
        return
    # Empty actor_name is the engine convention for private second-person
    # narrations (sleep, consume, closed-business arrival) — actor_id is
    # set, actor_name is blank because there's no speaker, just a felt
    # line. Pre-ZBBS-181 this dropped them before the talk_panel could
    # render. The downstream subscribers filter on actor_id / private
    # themselves; let the event through.
    var private_event: bool = bool(data.get("private", false))
    var actor_name: String = str(data.get("actor_name", ""))
    if actor_name == "" and not private_event:
        return
    var wait := room_event_delay(data, knocked_at, Time.get_ticks_msec())
    if wait > 0.0:
        get_tree().create_timer(wait).timeout.connect(func(): room_event.emit(data))
        return
    room_event.emit(data)


## Seconds to hold a room_event before it is shown. An unanswered knock
## (LLM-805) is held until ANSWER_WAIT after the player's own knock at that door
## (knocked_at), so "No one answers" does not float over the house while the
## knuckles are still on the door. A knock this client did not sound, and every
## other event, shows at once.
static func room_event_delay(data: Dictionary, knocks: Dictionary, now_msec: int) -> float:
    var sid := str(data.get("structure_id", ""))
    if str(data.get("kind", "")) != "knock_unanswered" or not knocks.has(sid):
        return 0.0
    return DoorPanelScript.answer_wait_left(int(knocks[sid]), now_msec)


## Public — spawn a SpeechBubble at the given structure's container so
## the player sees a transient floating line at the location, not just
## in the brown panel. Called from talk_panel.gd when a private
## closed-business arrival narration lands matching the local PC.
##
## Reuses SpeechBubble (originally for actors): the bubble is a Node2D
## that draws above its parent's origin. A structure's container in
## placed_objects shares the world coordinate, so attaching there
## anchors the bubble at the structure's anchor point.
##
## Skipped silently when the structure isn't currently rendered (off-
## map, not yet bootstrapped). Replaces any existing bubble on the
## same structure so a re-arrival shows the latest line.
func spawn_structure_bubble(structure_id: String, text: String) -> void:
    if structure_id == "" or text == "":
        return
    var container: Node2D = placed_objects.get(structure_id, null)
    if container == null:
        return
    SpeechBubbleScript.say_over(container, SPEECH_BUBBLE_NODE_NAME, text)

## Generated content was posted on a placement (ZBBS-112 in v1). Fed by the v2
## `noticeboard_content_changed` WS frame (ZBBS-HOME-293) via
## apply_object_content_changed. The frame carries `id`, `content_text`, and
## `content_posted_at` (RFC3339). A board that was cleared comes with an empty
## `content_text`. This signal re-emits those values as
## (object_id, content_text, content_posted_at, pinned) for the notice panel, which
## subscribes to keep an open panel live as the crier rotates the board mid-read.
## `content_pinned` is how many leading lines are the town's own notices, two lines each.
signal object_content_changed(object_id: String, content_text, content_posted_at, pinned: int)

func apply_object_content_changed(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    if object_id == "" or not placed_objects.has(object_id):
        return
    var content_text = data.get("content_text", null)
    var content_posted_at = data.get("content_posted_at", null)
    var node: Node2D = placed_objects[object_id]
    node.set_meta("content_text", content_text)
    node.set_meta("content_posted_at", content_posted_at)
    var pinned := int(data.get("content_pinned", 0))
    node.set_meta("content_pinned", pinned)
    object_content_changed.emit(object_id, content_text, content_posted_at, pinned)

## --- Road signs (LLM-1628) ---------------------------------------------------
## A signpost that leads to other villages carries what it says in its `sign` meta:
## {"words", "leads_to"}, null for an ordinary post. The signal is for whoever shows
## the words: they changed, or the sign is no more (main.gd keeps an open one current).
signal object_sign_changed(object_id: String)

func apply_object_sign_changed(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    if not placed_objects.has(object_id):
        return
    placed_objects[object_id].set_meta("sign", data.get("sign", null))
    object_sign_changed.emit(object_id)

## What the road sign with this id says, or "" when there is no such sign.
func sign_words(object_id: String) -> String:
    var node = placed_objects.get(object_id, null)
    if node == null or not is_instance_valid(node) or not LookSpots.is_sign(node):
        return ""
    return str(node.get_meta("sign").get("words", ""))

## --- Door notes (LLM-19) -----------------------------------------------------
## A note a player left at a door nobody answered shows as a small paper pinned
## to that door until the recipient reads it. The paper is our own painted art
## (tools/landscape-art/ui.py, LLM-970) in the client; if it is missing, a plain
## cream slip stands in.

const DOOR_NOTE_PATH := "res://assets/ui/door-note.png"
const DOOR_NOTE_NODE := "DoorNote"
## World pixels per tile, for the door's tile offset (the editor's TILE_SIZE).
const DOOR_NOTE_TILE := 32.0
## How far above the door tile's centre the paper sits, in world pixels — on
## the door's face rather than its threshold.
const DOOR_NOTE_LIFT := 14.0
## Art pixels to world pixels — the paper is painted at density 2, like the
## buildings it hangs on, so one art pixel is one world pixel.
const DOOR_NOTE_SCALE := 1.0

static var _door_note_texture: Texture2D = null

## WS door_note_changed {id, has_note}: pin or take down the paper.
func apply_door_note_changed(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    if object_id == "" or not placed_objects.has(object_id):
        return
    var node: Node2D = placed_objects[object_id]
    node.set_meta("has_note", bool(data.get("has_note", false)))
    refresh_door_note(node)


## The paper's place inside a building's container: its door tile (the asset's
## door offset from the anchor tile, as the editor's door marker), raised onto
## the door's face. null when the asset has no door.
static func door_note_local_position(node_position: Vector2, asset: Dictionary):
    var ox = asset.get("door_offset_x", null)
    var oy = asset.get("door_offset_y", null)
    if ox == null or oy == null:
        return null
    var tile := Vector2(floor(node_position.x / DOOR_NOTE_TILE) + int(ox), floor(node_position.y / DOOR_NOTE_TILE) + int(oy))
    var centre := tile * DOOR_NOTE_TILE + Vector2(DOOR_NOTE_TILE / 2.0, DOOR_NOTE_TILE / 2.0 - DOOR_NOTE_LIFT)
    return centre - node_position


## Pin the paper to node's door while its has_note meta is set; take it down
## otherwise.
func refresh_door_note(node: Node2D) -> void:
    if node == null or not is_instance_valid(node):
        return
    var pinned: Node2D = node.get_node_or_null(DOOR_NOTE_NODE)
    var want := bool(node.get_meta("has_note", false))
    var at = door_note_local_position(node.position, Catalog.assets.get(str(node.get_meta("asset_id", "")), {}))
    if not want or at == null:
        if pinned != null:
            node.remove_child(pinned)
            pinned.queue_free()
        return
    if pinned == null:
        pinned = Node2D.new()
        pinned.name = DOOR_NOTE_NODE
        pinned.z_index = 1
        node.add_child(pinned)
    pinned.position = at
    _draw_door_note(pinned)


func _draw_door_note(pinned: Node2D) -> void:
    for c in pinned.get_children():
        pinned.remove_child(c)
        c.queue_free()
    var tex := _door_note_tex()
    if tex != null:
        var s := Sprite2D.new()
        s.texture = tex
        s.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
        s.scale = Vector2(DOOR_NOTE_SCALE, DOOR_NOTE_SCALE)
        pinned.add_child(s)
        return
    # Stand-in slip: cream paper, a darker edge, a pin.
    var edge := ColorRect.new()
    edge.color = Color(0.45, 0.35, 0.22)
    edge.size = Vector2(8, 10)
    edge.position = Vector2(-4, -5)
    edge.mouse_filter = Control.MOUSE_FILTER_IGNORE
    pinned.add_child(edge)
    var paper := ColorRect.new()
    paper.color = Color(0.93, 0.87, 0.72)
    paper.size = Vector2(6, 8)
    paper.position = Vector2(-3, -4)
    paper.mouse_filter = Control.MOUSE_FILTER_IGNORE
    pinned.add_child(paper)


static func _door_note_tex() -> Texture2D:
    if _door_note_texture == null and ResourceLoader.exists(DOOR_NOTE_PATH):
        _door_note_texture = load(DOOR_NOTE_PATH) as Texture2D
    return _door_note_texture


func apply_object_tags_updated(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    if object_id == "" or not placed_objects.has(object_id):
        return
    var tags_raw = data.get("tags", [])
    var tags: Array = tags_raw if tags_raw is Array else []
    var node: Node2D = placed_objects[object_id]
    node.set_meta("tags", tags)
    LotMarks.draw(node)
    object_tags_updated.emit(object_id, tags)

## WS event — actor_attribute set changed (us or another admin). Patch
## the NPC container's "attributes" meta and emit so the editor panel
## refreshes its chips if this NPC is the current selection.
signal npc_attributes_changed(npc_id: String, attributes: Array)

func apply_npc_attributes_changed(data: Dictionary) -> void:
    var npc_id: String = str(data.get("id", ""))
    if npc_id == "":
        return
    var attrs_raw = data.get("attributes", [])
    var attrs: Array = attrs_raw if attrs_raw is Array else []
    if placed_npcs.has(npc_id):
        var node: Node2D = placed_npcs[npc_id]
        node.set_meta("attributes", attrs)
    npc_attributes_changed.emit(npc_id, attrs)

## WS event — an NPC's hunger/thirst/tiredness changed (engine needs tick,
## consumption, or a future well mechanic). Patch the container metas and emit
## npc_metadata_changed so the editor panel refreshes its readout if this NPC
## is the current selection.
func apply_npc_needs_changed(data: Dictionary) -> void:
    var npc_id: String = data.get("id", "")
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    if data.has("hunger"):
        container.set_meta("hunger", int(data.get("hunger", 0)))
    if data.has("thirst"):
        container.set_meta("thirst", int(data.get("thirst", 0)))
    if data.has("tiredness"):
        container.set_meta("tiredness", int(data.get("tiredness", 0)))
    npc_metadata_changed.emit(npc_id)

## WS event — how an actor looks changed (LLM-1067): the working clothes they have
## on, how worn everything is, and the good they are at work on (LLM-1561).
func apply_npc_appearance_changed(data: Dictionary) -> void:
    var container: Node2D = placed_npcs.get(str(data.get("id", "")), null)
    if container == null:
        return
    # A copy: the room window compares it with the one it drew.
    var sprite_data: Dictionary = (container.get_meta("sprite_data", {}) as Dictionary).duplicate()
    sprite_data["work_clothes"] = str(data.get("work_clothes", ""))
    sprite_data["clothes_wear"] = int(data.get("clothes_wear", 0))
    sprite_data["making"] = str(data.get("making", ""))
    container.set_meta("sprite_data", sprite_data)
    var sprite := _npc_sprite(container)
    if sprite is PaperDoll:
        (sprite as PaperDoll).set_look(sprite_data["work_clothes"], sprite_data["clothes_wear"])

## WS event — an NPC's coin balance changed (a pay / sell / order / grant
## transaction). Patch the container's coins meta and emit npc_metadata_changed so
## the editor villager row re-renders its "Coins N" readout in place — the same
## patch-and-refresh path as apply_npc_needs_changed. coins is the full post-change
## value, not a delta.
func apply_npc_coins_changed(data: Dictionary) -> void:
    var npc_id: String = str(data.get("id", ""))
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    if data.has("coins"):
        container.set_meta("coins", int(data.get("coins", 0)))
    npc_metadata_changed.emit(npc_id)

# Sleeping/resting NPCs read as a dimmed sprite with a "Zzz" marker above the
# head (ZBBS-WORK-427). The dim lands on the AnimatedSprite2D, not the container,
# so the marker label stays legible.
const DORMANT_DIM := Color(0.58, 0.62, 0.75, 1.0)
const ZZZ_MARKER_NAME := "ZzzMarker"

## WS event — an NPC entered or left a sleep/rest state (npc_dormancy_changed,
## engine emitDormancyDeltas). data.state is "sleeping"/"resting" while dormant or
## "" when awake; dim the sprite + show a Zzz marker, or clear both on wake.
func apply_npc_dormancy_changed(data: Dictionary) -> void:
    var npc_id: String = str(data.get("id", ""))
    if npc_id == "":
        return
    var container: Node2D = placed_npcs.get(npc_id, null)
    if container == null:
        return
    _apply_dormant_visual(container, _dormant_token(str(data.get("state", ""))))
    # A villager resting outdoors sits (LLM-719); waking stands them back up.
    _apply_activity_animation(container)

## Map a server macro-state to the dormancy token the map renders a sleep marker
## for — "sleeping"/"resting" while dormant, "" otherwise. Mirrors the engine's
## dormantDisplayState so client and server agree on what counts as dormant.
func _dormant_token(state: String) -> String:
    if state == "sleeping" or state == "resting":
        return state
    return ""

## Apply or clear the sleep/rest visual on an NPC container: a dimmed sprite plus
## a "Zzz" marker while dormant (token non-empty), both cleared on wake. The dim
## is applied to the AnimatedSprite2D so the marker label is unaffected. The marker
## is a persistent, visibility-toggled node (NOT queue_free): a same-frame clear ->
## set (wake then immediately sleep, or repeated dormancy frames in one tick) would
## otherwise reuse the still-present, queued-for-deletion node and then lose it when
## the deferred free fires — or collide on the node name when re-created. Toggling
## sidesteps that race. Idempotent.
func _apply_dormant_visual(container: Node2D, token: String) -> void:
    container.set_meta("dormant", token)
    var dormant := token != ""
    var spr := _npc_sprite(container)
    if spr != null:
        spr.modulate = DORMANT_DIM if dormant else Color.WHITE
    var marker: Label = container.get_node_or_null(ZZZ_MARKER_NAME)
    if not dormant:
        if marker != null:
            marker.visible = false
        return
    if marker == null:
        marker = Label.new()
        marker.name = ZZZ_MARKER_NAME
        marker.text = "Zzz"
        marker.z_index = 1
        marker.add_theme_font_size_override("font_size", 14)
        marker.add_theme_color_override("font_color", Color(0.85, 0.9, 1.0))
        container.add_child(marker)
    marker.visible = true
    marker.position = _zzz_marker_position(spr)

## Center the Zzz marker just above an NPC sprite's head. Reads the frame width
## off the sprite so it centers regardless of per-character frame size; falls back
## to a fixed offset when the sprite/frames aren't resolvable yet.
func _zzz_marker_position(spr: AnimatedSprite2D) -> Vector2:
    if spr == null:
        return Vector2(-8, -72)
    var half_w := 16.0
    if spr.sprite_frames != null and spr.sprite_frames.has_animation(spr.animation):
        if spr.sprite_frames.get_frame_count(spr.animation) > 0:
            var tex := spr.sprite_frames.get_frame_texture(spr.animation, 0)
            if tex != null:
                half_w = tex.get_width() * spr.scale.x * 0.5
    return spr.position + Vector2(half_w - 12.0, -16.0 + _head_room(spr))

## Empty rows above the head inside the sprite's frame, in world px. An animal
## fills its frame to the top edge; a villager's cell (LLM-691) has a band of
## empty rows above even a hat, so above-head markers drop by that much.
func _head_room(spr: AnimatedSprite2D) -> float:
    return SalemRig.HEAD_ROOM * spr.scale.y if spr is PaperDoll else 0.0

## The character AnimatedSprite2D of an NPC container, or null — the same child
## play_npc_animation drives. Since LLM-579 an NPC container can hold a SECOND
## AnimatedSprite2D (the "GroundDecal" ripple/shadow under a waterfowl), so the
## character sprite is found by its node name, with a decal-skipping type scan
## as fallback for any container built before the name was stamped.
func _npc_sprite(container: Node2D) -> AnimatedSprite2D:
    var named = container.get_node_or_null("CharacterSprite")
    if named is AnimatedSprite2D:
        return named
    for child in container.get_children():
        if child is AnimatedSprite2D and child.name != "GroundDecal":
            return child
    return null

## route is the admin/npc action ("set-home-structure" / "set-work-structure").
## The route body keys the value as structure_id (null clears the anchor).
##
## The container meta is NOT written here. The engine emits NPCHome/WorkStructureChanged
## on an accepted change, which returns as the npc_home/work_structure_changed frame
## and lands in _apply_npc_structure_meta — that echo is the authoritative write, and
## it also fires npc_metadata_changed so the editor panel repaints. Writing the meta
## optimistically up front (as this did before LLM-250) made a REJECTED assignment
## indistinguishable from an accepted one: the server 404s on a placement that backs
## no structure, nothing echoes back, and the panel goes on reporting an anchor the
## engine never recorded.
func _set_npc_structure(container: Node2D, route: String, structure_id: String) -> void:
    var npc_id = container.get_meta("npc_id", null)
    if npc_id == null:
        return
    var value = null
    if structure_id != "":
        value = structure_id
    _post_npc_admin(npc_id, route, {"structure_id": value})

## Returns all placed objects in the 'structure' asset category as
## [{id, label}] dicts, sorted by label. Used to populate the editor's
## Home / Work dropdowns.
func get_structure_objects() -> Array:
    var out: Array = []
    for obj_id in placed_objects:
        var node: Node2D = placed_objects[obj_id]
        var asset_id: String = node.get_meta("asset_id", "")
        if asset_id == "":
            continue
        var asset: Dictionary = Catalog.assets.get(asset_id, {})
        # Eligibility for home/work dropdown: physically a building.
        # Per-instance entry_policy gates runtime entry but doesn't
        # exclude a structure from being SOMEONE'S home or work — in
        # fact, having an associated NPC is what unlocks the 'owner'
        # policy (server validates).
        if str(asset.get("category", "")) != "structure":
            continue
        var display_name: String = node.get_meta("display_name", "")
        var label: String = display_name if display_name != "" else asset.get("name", asset_id)
        out.append({"id": str(obj_id), "label": label})
    out.sort_custom(func(a, b): return a.label < b.label)
    return out

## POST an NPC edit to the v2 admin surface (ZBBS-HOME-309). route is the
## admin/npc action (e.g. "set-display-name"); the target id rides in the body
## as npc_id, matching the admin/object/* convention. Replaces the dead v1
## PATCH /api/village/npcs/{id}/{field}. State lands via the per-field npc_* WS
## echo the routes broadcast.
##
## LLM-250: a non-2xx now raises a Toast. This callback used to call
## Auth.check_response and nothing else, so every rejection but a 401 vanished —
## a 404 from set-work-structure (the placement backs no Structure) left the admin
## staring at a click that silently did nothing.
func _post_npc_admin(npc_id, route: String, payload_dict: Dictionary) -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    var headers_arr = Auth.auth_headers()
    http.request_completed.connect(func(result, code, _headers, response_body):
        http.queue_free()
        # A 401 already surfaces as the session-expired flow; don't double-report it.
        if not Auth.check_response(code):
            return
        if result != HTTPRequest.RESULT_SUCCESS:
            Toast.error("Could not reach the server to " + _humanize_admin_route(route) + ".")
            return
        if code < 200 or code >= 300:
            Toast.error("Could not " + _humanize_admin_route(route) + ": " + _admin_error_detail(response_body, code))
    )
    var body: Dictionary = payload_dict.duplicate()
    body["npc_id"] = str(npc_id)
    # request() reports a start failure synchronously, and request_completed then never
    # fires — so the node must be freed here or it leaks, and the admin would be left
    # with no feedback at all. Mirrors _promote_to_structure (code_review, LLM-250).
    var err := http.request(
        api_base + "/api/village/admin/npc/" + route,
        headers_arr,
        HTTPClient.METHOD_POST,
        JSON.stringify(body)
    )
    if err != OK:
        http.queue_free()
        Toast.error("Could not start the request to " + _humanize_admin_route(route) + ".")
        return

## Render an admin route slug as something an admin would recognise in a sentence
## ("set-work-structure" -> "set work structure").
func _humanize_admin_route(route: String) -> String:
    return route.replace("-", " ")

## Pull the engine's error message out of a writeError body ({"error": "..."}),
## falling back to the bare status when the body is missing or malformed — a
## failure the admin can't read is barely better than the silent drop this replaces.
func _admin_error_detail(body: PackedByteArray, code: int) -> String:
    var parsed = JSON.parse_string(body.get_string_from_utf8())
    if parsed is Dictionary:
        var detail: String = str(parsed.get("error", ""))
        if detail != "":
            return detail
    return "HTTP " + str(code)

## Resolve an owner identifier to a display name.
## Returns the display name if found, otherwise the raw owner string.
func get_owner_display_name(owner: String) -> String:
    if owner == "":
        return ""
    # owner is an actor GUID (owner_actor_id) — resolve against the id-keyed
    # actor_names map (owner refs are GUIDs, not llm_memory_agent slugs).
    return actor_names.get(owner, owner)
