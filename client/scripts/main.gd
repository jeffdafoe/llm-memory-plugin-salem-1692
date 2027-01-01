extends Node2D
## Main scene — handles auth flow, bootstraps the village viewer,
## and wires up the editor UI (top bar + side panel).

const TopBarScript = preload("res://scripts/top_bar.gd")
const EditorPanelScript = preload("res://scripts/editor_panel.gd")
const VillageSettingsScript = preload("res://scripts/village_settings.gd")
const SettingsPanelScript = preload("res://scripts/settings_panel.gd")
const AssetPopupScript = preload("res://scripts/asset_popup.gd")
const NPCSpritePickerScript = preload("res://scripts/npc_sprite_picker.gd")
const CharacterCreatorScript = preload("res://scripts/character_creator.gd")
const ObjectTooltipScript = preload("res://scripts/object_tooltip.gd")
const ActorTooltipScript = preload("res://scripts/actor_tooltip.gd")
const EventClientScript = preload("res://scripts/event_client.gd")
const TalkPanelScript = preload("res://scripts/talk_panel.gd")
const NoticePanelScript = preload("res://scripts/notice_panel.gd")
const CreditsScrollScript = preload("res://scripts/credits_scroll.gd")
const VillageMapPanelScript = preload("res://scripts/village_map_panel.gd")
const InventoryPanelScript = preload("res://scripts/inventory_panel.gd")
const RepairPanelScript = preload("res://scripts/repair_panel.gd")
const NightWatchPanelScript = preload("res://scripts/night_watch_panel.gd")
const WatchRequestScript = preload("res://scripts/watch_request.gd")
const SubgameWindowScript = preload("res://scripts/subgame_window.gd")
const TrayPanelScript = preload("res://scripts/tray_panel.gd")
const DoorPanelScript = preload("res://scripts/door_panel.gd")
const FirePanelScript = preload("res://scripts/fire_panel.gd")
const NotePanelScript = preload("res://scripts/note_panel.gd")
const StoryPanelScript = preload("res://scripts/story_panel.gd")
const AttentionScript = preload("res://scripts/attention.gd")
const AttentionPanelScript = preload("res://scripts/attention_panel.gd")
const CoordinatorScript = preload("res://scripts/coordinator.gd")
const CoordinatorPanelScript = preload("res://scripts/coordinator_panel.gd")
const LookPanelScript = preload("res://scripts/look_panel.gd")
## No tile to walk to (_walk_out_tile).
const NO_TILE := Vector2i(-1000000, -1000000)
const InteriorPanelScript = preload("res://scripts/interior_panel.gd")
const VillageTickerScript = preload("res://scripts/village_ticker.gd")
const SleepFadeScript = preload("res://scripts/sleep_fade.gd")
const CandlePromptScript = preload("res://scripts/candle_prompt.gd")
const FeedPromptScript = preload("res://scripts/feed_prompt.gd")
const ActivityReporterScript = preload("res://scripts/activity_reporter.gd")
const ScreenAwakeScript = preload("res://scripts/screen_awake.gd")
const StormFXScript = preload("res://scripts/storm_fx.gd")
const FootstepsScript = preload("res://scripts/footsteps.gd")
const TavernMusicScript = preload("res://scripts/tavern_music.gd")
const FamiliarQuackScript = preload("res://scripts/familiar_quack.gd")
## The board that every road sign's words are painted on (assets/looks/).
const ROAD_SIGN_PICTURE := "road-sign"

@onready var world: Node2D = $World
@onready var camera: Camera2D = $Camera
@onready var editor: CanvasLayer = $Editor

# UI elements (created after auth)
var top_bar: PanelContainer = null
var editor_panel: PanelContainer = null
## The village's settings (LLM-1666): what the engine told, and the window that shows it.
var village_settings: Node = null
var settings_panel_layer: CanvasLayer = null
var asset_popup: Control = null
var npc_sprite_picker: Control = null
var character_creator: Control = null
var object_tooltip: CanvasLayer = null
var actor_tooltip: CanvasLayer = null
var event_client: Node = null
var talk_panel_layer: CanvasLayer = null
var notice_panel_layer: CanvasLayer = null
var credits_scroll_layer: CanvasLayer = null
var village_map_layer: CanvasLayer = null
var inventory_panel_layer: CanvasLayer = null
## The town's repair work for the player (LLM-690): offer dialog + mini-game.
## See client/scripts/repair_panel.gd.
var repair_panel_layer: CanvasLayer = null
## The maze game (LLM-1622). See client/scripts/night_watch_panel.gd. It begins up
## in the watch hut by the corn (_ask_to_watch).
var night_watch_layer: CanvasLayer = null
## Asks the player at the watch hut to keep watch (LLM-1623).
var watch_request_layer: CanvasLayer = null
var subgame_window: CanvasLayer = null
## The chymist's tray (LLM-1702), a puzzle. See client/scripts/tray_panel.gd.
var tray_layer: CanvasLayer = null
## The door popup (LLM-785): at the door of a house the player may not walk
## into, Knock or Leave.
var door_panel_layer: CanvasLayer = null
## The camp fire window (LLM-798): light the player's own fire.
var fire_panel_layer: CanvasLayer = null
## The note window (LLM-19): after a knock nobody answered, a note for one of
## the people of the house. See client/scripts/note_panel.gd.
var note_panel_layer: CanvasLayer = null
## The story popup (LLM-893): each step of the player's story, on parchment.
var story_panel_layer: CanvasLayer = null
## What needs the player, and his letters (LLM-1642): what the engine told, and the
## window that shows it.
var attention: Node = null
var attention_panel_layer: CanvasLayer = null
var coordinator: Node = null
var coordinator_panel_layer: CanvasLayer = null
## The room of the building the player's character is in (LLM-750).
## See client/scripts/interior_panel.gd.
var interior_panel_layer: CanvasLayer = null
## The structure the interior window last opened for: it opens once per
## entry, so the ✕ keeps it shut until the character leaves and comes back
## (or the building is clicked).
var _interior_structure_id := ""
## The room of it the window last opened for (LLM-801): "" for the common
## room, else the room upstairs the character is in.
var _interior_room := ""
## /pc/go_room and /pc/sleep POST helpers (LLM-801) — a tap on a door or the
## stairs, on the bed.
var _pc_go_room_http: HTTPRequest = null
var _pc_sleep_http: HTTPRequest = null
var village_ticker: PanelContainer = null
## Sleep-fade overlay (ZBBS-WORK-204 Stage B). CanvasLayer with a
## ColorRect that tweens to twilight while the local PC sleeps and
## back to transparent on wake. See client/scripts/sleep_fade.gd.
var sleep_fade: CanvasLayer = null
## Candle prompt overlay (LLM-466). CanvasLayer raised when the engine reports
## this client has gone the idle horizon with no player input; one click POSTs
## /pc/attend and restores the village to full cadence. See
## client/scripts/candle_prompt.gd.
var candle_prompt: CanvasLayer = null
## Player-activity heartbeat (LLM-470). Watches for real local input — including
## map panning and panel use, none of which reaches the server — and reports it
## via /pc/attend so watching the village counts as being present. See
## client/scripts/activity_reporter.gd.
var activity_reporter: Node = null
## /pc/attend POST helper — instantiated lazily on the first candle click, the
## same posture as _pc_wake_http below.
var _pc_attend_http: HTTPRequest = null
## Storm FX overlay (LLM-117). CanvasLayer with rain + darkening tint +
## lightning, raised while the world weather is "storm". See
## client/scripts/storm_fx.gd; driven via world.set_weather.
var storm_fx: CanvasLayer = null
## The player's footsteps (LLM-703). See client/scripts/footsteps.gd.
var footsteps: Node = null
## How the player hears the fiddle in the Tavern (LLM-1205).
var tavern_music: Node = null
## The player's own duck quacking (LLM-800). See client/scripts/familiar_quack.gd.
var familiar_quack: Node = null
## Dream-snippet rotator. While the local PC is sleeping, fires every
## DREAM_SNIPPET_INTERVAL_SEC and pushes one of DREAM_SNIPPETS into
## the village ticker so the top scroller carries flavor instead of
## sitting silent through real-clock-hours of sleep. Stopped on wake.
var _dream_snippet_timer: Timer = null
## /pc/wake POST helper — instantiated lazily on first wake-button
## press so the HTTPRequest node doesn't sit idle when sleep isn't
## in use.
var _pc_wake_http: HTTPRequest = null
## /pc/move_inside POST helper (LLM-768) — a tap on a room's floor or a seat.
## Made on the first tap, like _pc_wake_http.
var _pc_move_inside_http: HTTPRequest = null
## Local-PC actor cache for the structure label shown in the sleep
## marker. Set when the PC's inside_structure_id is known via the
## world container's meta; falls back to "" when the structure isn't
## resolvable. The label is purely for display — empty just renders
## "Sleeping — wake HH:MM" without the location.
var _pc_sleep_structure_label: String = ""
## The wake time the sleep screen shows; "" when it is down.
var _pc_sleeping_until := ""
## A sleep frame came after the last /pc/me request was sent: it is the newer.
var _pc_sleep_frame := false

## Period-flavor dream snippets pushed into the village ticker while
## the local PC is sleeping. ZBBS-WORK-204 Stage B picks a static
## list rather than wiring chronicler / dream-pipeline output —
## simpler, ships entirely client-side, and the snippets read fine
## as ambient scoreboard chrome through real-clock sleep hours. A
## future ticket can swap this for engine-pushed lines if the static
## rotation grows stale in observation.
const DREAM_SNIPPETS: Array = [
    "The candle gutters.",
    "A beam settles in the dark.",
    "Zzz...",
    "You dream of horseshoes.",
    "You dream of the harvest.",
    "A floorboard creaks.",
    "The tavern is quiet.",
    "Distant footsteps. Then nothing.",
    "Wind in the eaves.",
    "You shift in the bed.",
    "Embers tick in the hearth.",
    "An owl, somewhere.",
    "You dream of a shoreline you have never seen.",
]
const DREAM_SNIPPET_INTERVAL_SEC: float = 180.0

## Grace period before the client lowers an answered candle prompt on its own
## (LLM-466). Dismissal is server-driven, so a dropped pc_idle_prompt_cleared
## would otherwise leave the modal overlay up indefinitely. Long enough that the
## engine's broadcast normally beats it by an order of magnitude; short enough
## that a player is never stuck staring at a prompt they already answered.
const ATTEND_CLEAR_FALLBACK_SEC: float = 5.0

# Login screen (added as a CanvasLayer so it renders on top of everything)
var login_screen: Control = null
var login_layer: CanvasLayer = null

# PC bootstrap — once we've decided whether the player needs to pick a
# sprite at this login, we don't want to redo the check on every signal
# fire from Auth (auth_ready + logged_in both run on a single verify).
# _pc_bootstrap_done flips after the first /pc/me lands.
var _pc_bootstrap_done: bool = false
# Set when the session expires mid-play. The next successful login reloads the
# page instead of reusing this one's loaded world (LLM-1223). Web build only.
var _reload_on_next_login: bool = false
var _reload_requested: bool = false
var _pc_exists: bool = false
# world_ready watchdog (ZBBS-WORK-333). If world_ready doesn't fire within the
# timeout after auth, the boot stalled (a load-chain fetch or sheet wedged a
# latch); the watchdog beacons the latch summary so the stall surfaces via the
# umbilical instead of a silently-frozen curtain. _world_ready_fired guards it.
const _WORLD_READY_WATCHDOG_SECONDS: float = 20.0
var _world_ready_fired: bool = false
# The web page's loading lamp (client/web/loading.js) lies over the game until
# the village or the login form is ready. If neither comes in this time, it goes
# out and shows the game as it is, with any message it has for the player.
const _LOADING_LAMP_LONGEST_SECONDS: float = 30.0
# How full its bar is after each step. The download comes before these and fills
# it to 0.7 (DOWNLOADED in loading.js); the lamp going out fills the rest.
const _LAMP_BAR_STARTED: float = 0.8
const _LAMP_BAR_LOGGED_IN: float = 0.85
const _LAMP_BAR_CATALOG: float = 0.9
const _LAMP_BAR_VILLAGE: float = 0.95
# PC's actor.id from /pc/me — used to recognize the player's own PC in
# WS broadcasts like npc_arrived. Empty until the first /pc/me response.
var _pc_actor_id: String = ""
var _pc_http_me: HTTPRequest = null
## The PC's name and sprite payload from the last /pc/me, for the character
## creator (LLM-691).
var _pc_character_name: String = ""
var _pc_sprite: Dictionary = {}
# The next /pc/me that reports a placed PC moves the camera to them: at login,
# where _ready has put it at the village crossroads, and after every rebuild of
# the village (_on_ws_reconnected). Other /pc/me answers leave the view alone.
var _camera_to_pc: bool = true

# Walk-then-read state (ZBBS-112). Click on a noticeboard sets this to
# the placement id; on PC arrival we open the notice panel if the id
# matches. Cleared when the player clicks elsewhere or dismisses the
# panel — a subsequent walk-to-noticeboard arrival isn't auto-opened
# unless they specifically clicked it again.
var _pending_notice_object_id: String = ""

# Walk-then-knock state (ZBBS-HOME-445). The server forms the knock
# service-huddle on ARRIVAL at the loiter slot, not in the /pc/move
# response — so a knocked=true response arms this flag and the PC's own
# npc_arrived triggers the talk-panel refresh + auto-open. Any later
# successful non-knock move clears it (the walk that carried the knock
# was superseded server-side along with its MoveIntent).
var _pending_knock: bool = false
# The house that walk is going to (LLM-785): the door popup opens for it on
# arrival. _pc_move_target is the structure the in-flight move request names.
var _pending_knock_structure_id := ""
## The player's own camp fire they clicked from too far to light (LLM-798):
## the fire window opens when they arrive near it. "" when none.
var _pending_fire_id := ""
var _pc_move_target := ""
var _pc_http_knock: HTTPRequest = null
## The house the last knock was at, for its answer (LLM-19).
var _knock_structure_id := ""
## When the last knock sounded (Time.get_ticks_msec()) and how many there have
## been, so a slow "nobody came" waits for the knock and a stale one is dropped
## (LLM-805).
var _knock_msec := 0
var _knock_seq := 0
# A walk-out from a closed room (LLM-787): the room it leaves, and one that
# waits for the move in flight to answer before it can be sent.
var _leave_sid := ""
var _queued_leave_sid := ""

# Discriminator for the in-flight /pc/move so the shared completion
# handler can decide which side-effects to roll back on a non-2xx.
# Today only "noticeboard" needs explicit cleanup (clear the pending
# flag); the knock path self-recovers (a rejected move never sets
# _pending_knock, and the periodic /pc/me poll covers any drift).
# Empty when no /pc/move is in flight or the most recent one was a
# non-noticeboard click.
var _pc_move_purpose: String = ""

# Modal blocker set. Multiple panels (notice, talk pay-modal, config,
# asset popup, sprite picker) all set camera.modal_open while they're
# up. A raw bool toggle would race — closing one would release the
# world-input lock while another is still open. Track open modals by
# name and OR them together: camera.modal_open is true iff any blocker
# is registered. Every modal owner calls _set_modal_blocker(name, true)
# on open and (name, false) on close — this is the universal mechanism;
# direct `camera.modal_open = bool` assignments are not used anywhere.
var _modal_blockers: Dictionary = {}

# Click-to-walk state. Camera owns left-click pan in play mode, so the
# walk handler can't simply consume the press — it would steal the pan
# gesture. Instead: arm a "walk pending" flag on press, clear it on
# motion past a small threshold (the user was panning), and fire the
# walk on release if the flag's still set (the user clicked without
# dragging). Threshold matches editor.gd's existing _drag_threshold so
# the click feel is uniform.
const _PC_CLICK_DRAG_THRESHOLD: float = 10.0
var _pc_walk_pending: bool = false
var _pc_walk_press_screen: Vector2 = Vector2.ZERO
## The animal a press landed on, until its release (LLM-797): a click on a
## milking animal offers a player holding the feed the feed prompt.
var _pc_actor_press: Node2D = null
## The animal to feed once the walk over to her ends (LLM-797).
var _pending_feed_animal_id := ""
## The outhouse to go into once the walk to it ends (LLM-806).
var _pending_outhouse_id := ""
var _pc_http_outhouse: HTTPRequest = null
## What the player does in the watch hut (LLM-1623, _post_watch_hut): the moment that is on
## its way to the engine, and [hut, moment, sheaves, how often it got lost] of that one and of
## each that waits for it.
var _pc_http_watch_hut: HTTPRequest = null
var _watch_hut_asked := ""
var _watch_hut_sent := []
var _watch_hut_next := []
## Seconds until the engine is told once more what got lost on the way. A test sets it.
var watch_hut_again := 5.0
## How often the end of a watch is told once more.
const WATCH_OVER_TRIES := 12
## The story step of a player's first watch (LLM-1716), which is a short one, and whether the
## player is at it.
const FIRST_WATCH_MISSION := "useful-1"
const NO_ROOM_FOR_IT := "This screen is too small to show you the corn. You sit there and listen, and nothing gets past you."
var _first_watch := false
## The hut the player is up in while their game is open.
var _my_watch_hut := ""
## The thing to look at closely once the walk to it ends (LLM-1563).
var _pending_look_id := ""
## The road sign that the player is reading (LLM-1628), "" for none.
var _read_sign_id := ""
## The engine has taken the walk to it: that walk's end is next.
var _look_walk_taken := false
var _pc_http_look: HTTPRequest = null
var look_panel_layer: CanvasLayer = null
## The player's pack as the talk panel last reported it (LLM-797).
var _pc_items: Array = []
var _pc_http_feed: HTTPRequest = null
var feed_prompt: CanvasLayer = null
## The box for a question that the village puts to the player, on the brown frame. The
## first is "Would you like to join?" (_on_dance_offered); one at a time.
var question_box: ConfirmBox = null
## After a no to a dance, and after walking out of one, this long without the question.
const DANCE_QUIET_MSEC := 10 * 60 * 1000
## Until when (Time.get_ticks_msec()) the player is not asked to dance.
var _dance_quiet_until := 0
## /pc/dance POST helper, made on the first yes.
var _pc_dance_http: HTTPRequest = null
var _pc_http_move: HTTPRequest = null

func _ready() -> void:
    # Always generate terrain — it's visible behind the login screen
    world.build_terrain()
    world.frame_rate.slowdown.windows = _open_windows

    # Give camera a reference to the editor for left-click pan coordination
    camera.editor_ref = editor

    camera.find_pc = func() -> Node2D: return world.placed_npcs.get(_pc_actor_id, null)

    # The camera stops where the land ends, also when other land has come.
    _fit_camera_to_land()
    world.edge_changed.connect(_fit_camera_to_land)

    # Center camera on the village crossroads (same position as always)
    camera.position = Vector2(40 * 32.0, 22 * 32.0)

    # Show login screen while checking auth
    var login_scene = load("res://scenes/login_screen.tscn")
    login_layer = CanvasLayer.new()
    login_layer.name = "LoginLayer"
    login_layer.layer = 10  # Above editor UI
    login_screen = login_scene.instantiate()
    login_layer.add_child(login_screen)
    add_child(login_layer)

    # Keep a tablet's screen on in the village (LLM-1589). The login screen is
    # also the curtain while the village loads, so when it is hidden, and only
    # then, the player is in the village.
    var screen_awake := Node.new()
    screen_awake.set_script(ScreenAwakeScript)
    add_child(screen_awake)
    login_screen.visibility_changed.connect(func() -> void:
        screen_awake.set_in_village(not login_screen.visible, Time.get_ticks_msec()))

    # Wait for auth check to complete
    if Auth.authenticated:
        _on_authenticated()
    else:
        Auth.auth_ready.connect(_on_auth_ready)

    # React to mid-session 401s — drop the user back on the login screen.
    Auth.session_expired.connect(_on_session_expired)

    get_tree().create_timer(_LOADING_LAMP_LONGEST_SECONDS).timeout.connect(_put_out_loading_lamp)
    _fill_loading_bar(_LAMP_BAR_STARTED)
    Catalog.catalog_loaded.connect(_fill_loading_bar.bind(_LAMP_BAR_CATALOG))
    world.village_loaded.connect(_fill_loading_bar.bind(_LAMP_BAR_VILLAGE))

## Set the camera's bounds to the land (2x scaled = 32px per tile). It begins north and
## west of world (0,0), so the bounds start negative.
func _fit_camera_to_land() -> void:
    camera.map_bounds = Rect2(
        world.first_tile.x * 32, world.first_tile.y * 32,
        world.map_width * 32, world.map_height * 32
    )
    camera.view_limits = world.village_edge.limits

func _on_auth_ready() -> void:
    if Auth.authenticated:
        _on_authenticated()
    else:
        # The login screen is already there, under the lamp.
        _put_out_loading_lamp()

## The loading lamp's bar. It never goes back, and after the lamp is out this does
## nothing.
func _fill_loading_bar(share: float) -> void:
    if OS.has_feature("web"):
        JavaScriptBridge.eval("window.salemLamp && window.salemLamp.loaded(%.2f);" % share)

## The flame of the page's loading lamp goes out, the screen goes black, lightning
## strikes, and the game is there (LLM-1539, LLM-1565). Does nothing after the
## first time. While the page is black, the game's own curtain fades unseen.
func _put_out_loading_lamp() -> void:
    if OS.has_feature("web"):
        # The flag tells a lamp whose script comes later that it is not needed. The
        # page plays the thunder, at the player's own volume.
        var volume := 0.0 if Sound.muted else Sound.volume
        JavaScriptBridge.eval("window.salemGameReady = true; window.salemLamp && window.salemLamp.out(%.2f);" % volume)

func _on_authenticated() -> void:
    # A login after a session expiry starts over from a fresh page (LLM-1223):
    # this page still holds the last session's village and PC, so
    # load_objects() would skip and the curtain would never come down. The
    # login has set the cookie, so the reloaded page boots logged in.
    # auth_ready and logged_in both land here for one login: ask for the
    # reload once, but return on both, so the second never boots this page.
    if _reload_on_next_login and OS.has_feature("web"):
        if not _reload_requested:
            _reload_requested = true
            JavaScriptBridge.eval("window.location.reload()")
        return

    # ZBBS-HOME-210: hide just the login form; the dark Background
    # ColorRect inside LoginScreen stays visible as a curtain while
    # the village fetches + renders. Fades in _on_world_ready once
    # world.gd confirms objects + NPCs are placed. Without the
    # curtain, the player watches flat terrain alone for ~1-2s
    # while the catalog and village data load — the same gap the
    # whole 208 / 209 effort failed to address.
    if login_screen != null and login_screen.has_method("hide_form"):
        login_screen.hide_form()

    # Lock world input (clicks, scroll, walk, camera pan/zoom) while
    # the village materializes. Camera, walk-click, and editor
    # handlers bail on camera.modal_open. Released in
    # _on_world_ready. Events arriving during the lock are dropped,
    # not buffered — _input handlers early-return without
    # accept_event() so a click fired during the load doesn't fire
    # when the lock releases.
    _set_modal_blocker("world_loading", true)
    _fill_loading_bar(_LAMP_BAR_LOGGED_IN)

    if world != null and not world.world_ready.is_connected(_on_world_ready):
        world.world_ready.connect(_on_world_ready)
        # Arm the stall watchdog once, alongside the (idempotent) world_ready
        # connect, so it starts exactly once per session.
        get_tree().create_timer(_WORLD_READY_WATCHDOG_SECONDS).timeout.connect(_on_world_ready_watchdog)

    # Connect for future login events (in case token was saved)
    if not Auth.logged_in.is_connected(_on_authenticated):
        Auth.logged_in.connect(_on_authenticated)

    # Build UI if not already created
    if top_bar == null:
        _build_ui()

    # Update username display
    top_bar.menu.set_username(Auth.username)
    top_bar.menu.set_admin(Auth.may_edit())
    top_bar.menu.set_settings_visible(Auth.village_admin)
    coordinator.begin(Auth.village_admin)
    top_bar.visible = true

    # Connect WebSocket event stream for real-time sync
    if event_client == null:
        event_client = Node.new()
        event_client.set_script(EventClientScript)
        add_child(event_client)
        event_client.reconnected.connect(_on_ws_reconnected)
        event_client.npc_arrived.connect(_on_event_npc_arrived)
        event_client.npc_walking.connect(func(npc_id: String):
            if _pc_actor_id != "" and npc_id == _pc_actor_id:
                _sync_interior())
        event_client.object_state_changed.connect(_on_event_object_state_changed)
        event_client.object_condition_changed.connect(_on_event_object_condition_changed)
        event_client.pc_sleep_started.connect(_on_pc_sleep_started)
        event_client.pc_sleep_ended.connect(_on_pc_sleep_ended)
        event_client.pc_needs_changed.connect(_on_event_pc_needs_changed)
        event_client.story_changed.connect(_on_story)
        event_client.attention_changed.connect(attention.frame)
        event_client.coordinator_changed.connect(coordinator.refresh)
        event_client.pc_idle_prompt.connect(_on_pc_idle_prompt)
        event_client.pc_idle_prompt_cleared.connect(_on_pc_idle_prompt_cleared)
        event_client.damage_news_changed.connect(_on_damage_news_changed)
        event_client.npc_walking.connect(world.treeline_figure.on_npc_walking)
        event_client.register_client_trigger("treeline_figure", world.treeline_figure.force_show)
        event_client.register_client_trigger("notice", _on_notice)
    event_client.world = world
    world.event_client = event_client
    event_client.connect_to_server()

    # Notice panel hooks into world.object_content_changed for live
    # refresh — wire here, after world is reachable. Idempotent.
    if notice_panel_layer != null and notice_panel_layer.has_method("attach_world"):
        notice_panel_layer.attach_world(world)
    if not world.object_sign_changed.is_connected(_on_object_sign_changed):
        world.object_sign_changed.connect(_on_object_sign_changed)
        world.watch_hut.climbed.connect(_on_hut_climbed)
        world.watch_hut.left.connect(_on_hut_left)
    if repair_panel_layer != null:
        repair_panel_layer.world = world

    # Recover terrain edits that didn't make it to the server (e.g. paints
    # done after a silent session expiry). If there's nothing buffered,
    # re-pull the saved terrain — covers the case where the boot-time
    # _load_terrain ran before the user authenticated.
    _flush_unsaved_terrain_or_reload()
    world.load_seen_ground()
    # Same for the world read: the boot-time one got a 401 before a fresh
    # login, leaving the season (summer ground), the date refresh and the
    # role's zoom floor unset.
    world._load_world_phase()

    # PC bootstrap (M6.7): check whether the player has a sprite assigned.
    # If not, pop the sprite picker so they enter the world with a chosen
    # character. Guarded so the duplicate _on_authenticated fires (auth_ready
    # + logged_in both signal on a single verify) don't double-trigger.
    if not _pc_bootstrap_done:
        _pc_bootstrap_done = true
        _bootstrap_pc()

    # Load objects now that we're authenticated. Guard against the duplicate
    # connect — _on_authenticated runs twice on a single verify (auth_ready
    # + logged_in both fire from Auth._on_verify_response).
    if Catalog.loaded:
        _on_catalog_ready()
    elif not Catalog.catalog_loaded.is_connected(_on_catalog_ready):
        Catalog.catalog_loaded.connect(_on_catalog_ready)

## WebSocket reopened after a disconnect (browser tab backgrounded overnight,
## network blip, etc). Any events that fired during the gap — most visibly
## world_phase_changed at dawn/dusk — are gone. Tear down the rendered world
## and refetch everything from REST to match server truth.
func _on_ws_reconnected() -> void:
    # A frame can have been missed.
    if coordinator != null:
        coordinator.refresh()
    if editor != null:
        editor._deselect()
        editor._deselect_npc()
    # ZBBS-HOME-210: re-engage the curtain so the resync rebuild is
    # covered. world.gd's reset_world_state clears the world_ready
    # latches; world_ready re-emits when objects + NPCs are placed
    # again, and _on_world_ready fades + releases the lock.
    if login_screen != null and login_screen.has_method("hide_form"):
        login_screen.modulate = Color(1, 1, 1, 1)
        login_screen.visible = true
        login_screen.hide_form()
    _set_modal_blocker("world_loading", true)
    _camera_to_pc = true
    world.reset_world_state()
    _flush_unsaved_terrain_or_reload()
    world.load_seen_ground()
    world._load_world_phase()
    if Catalog.loaded:
        world.load_objects()
    # Connecting answered the candle, if one was up: the engine counts it as
    # activity, and a restarted engine has no candle to say so (LLM-1201).
    _on_pc_idle_prompt_cleared(_pc_actor_id)
    # Asleep or awake by now: /pc/me says which.
    _bootstrap_pc_refetch()

func _flush_unsaved_terrain_or_reload() -> void:
    if not world.terrain_saver.restore():
        world.reload_terrain()

func _on_catalog_ready() -> void:
    world.load_objects()
    # Build catalog in editor panel now that assets are loaded
    if editor_panel != null:
        editor_panel.build_catalog()
    # Tag mutations broadcast back via this world signal — forward to the
    # panel so the chips refresh in place.
    if world != null and editor_panel != null:
        if not world.object_tags_updated.is_connected(_on_object_tags_updated_from_world):
            world.object_tags_updated.connect(_on_object_tags_updated_from_world)
        if not world.npc_attributes_changed.is_connected(_on_npc_attributes_changed_from_world):
            world.npc_attributes_changed.connect(_on_npc_attributes_changed_from_world)

func _on_object_tags_updated_from_world(object_id: String, tags: Array) -> void:
    if editor_panel != null:
        editor_panel.apply_object_tags_external(object_id, tags)
    # Loiter marker styling no longer depends on tags, but repaint anyway
    # so any future tag-driven decoration stays in sync.
    if editor != null and editor.selected_object != null:
        if editor.selected_object.get_meta("object_id", "") == object_id:
            if editor.has_method("refresh_loiter_marker"):
                editor.refresh_loiter_marker()

func _on_npc_attributes_changed_from_world(npc_id: String, attributes: Array) -> void:
    if editor_panel != null:
        editor_panel.apply_npc_attributes_external(npc_id, attributes)

func _build_ui() -> void:
    # Top bar — on a layer of its own, above the room window: that window's
    # dimming fills the screen, and the bar must work inside a room (LLM-1393).
    # Set script before adding to tree so _ready() fires correctly
    var top_bar_layer := CanvasLayer.new()
    top_bar_layer.name = "TopBarLayer"
    top_bar_layer.layer = TopBarScript.LAYER
    add_child(top_bar_layer)
    top_bar = PanelContainer.new()
    top_bar.set_script(TopBarScript)
    top_bar_layer.add_child(top_bar)

    # Wire top bar signals after it's in the tree and _ready has run
    top_bar.menu.edit_toggled.connect(_on_edit_toggled)
    top_bar.menu.settings_pressed.connect(_on_settings_pressed)
    top_bar.menu.logout_pressed.connect(_on_logout)
    top_bar.menu.clothes_pressed.connect(_open_character_creator)
    camera.register_ui_panel(top_bar.menu.ui_panel())
    # The village date and hour in the title (LLM-840, LLM-854). Seeded from the
    # world's cache in case its first /api/village/world read landed before this
    # connect.
    if world != null:
        world.village_date_changed.connect(top_bar.menu.set_village_date)
        world.village_hour_changed.connect(top_bar.menu.set_village_hour)
        top_bar.menu.set_village_date(world.village_date, world.village_season, world.village_month_overridden)
        top_bar.menu.set_village_hour(world.village_hour)

    # The asset window, the sprite picker and the wardrobe
    var config_layer = CanvasLayer.new()
    config_layer.name = "ConfigLayer"
    config_layer.layer = 5  # Above editor, below login
    get_parent().add_child(config_layer)

    _build_settings()

    # Editor side panel — also on the editor CanvasLayer, hidden by default
    editor_panel = PanelContainer.new()
    editor_panel.set_script(EditorPanelScript)
    editor.add_child(editor_panel)
    editor_panel.visible = false
    # Camera queries each registered panel's rect at hit-test time. The
    # editor sidebar is wider when an NPC is selected (extra controls), so
    # registering the live Control beats hardcoding a width — and any
    # future panel just calls camera.register_ui_panel(self) the same way.
    # participates_in_clamp=true so opening the sidebar relaxes the map
    # clamp + auto-shifts the camera; without it, the leftmost map column
    # is permanently hidden behind the panel.
    camera.register_ui_panel(editor_panel, true)
    editor.editor_panel_ref = editor_panel

    # Asset inspect popup — on the config layer (above editor)
    asset_popup = Control.new()
    asset_popup.set_script(AssetPopupScript)
    config_layer.add_child(asset_popup)
    asset_popup.visible = false
    asset_popup.place_requested.connect(_on_popup_place_requested)
    asset_popup.closed.connect(func():
        _set_modal_blocker("asset_popup", false)
        editor.popup_open = false
    )

    # NPC sprite picker — modal overlay above the editor. Same layer as the
    # asset popup; ownership of camera/editor input flags handled symmetrically.
    npc_sprite_picker = Control.new()
    npc_sprite_picker.set_script(NPCSpritePickerScript)
    npc_sprite_picker.world = world
    config_layer.add_child(npc_sprite_picker)
    npc_sprite_picker.visible = false
    npc_sprite_picker.sprite_selected.connect(_on_npc_sprite_picker_selected)
    npc_sprite_picker.closed.connect(func():
        _set_modal_blocker("sprite_picker", false)
        editor.popup_open = false
    )

    # Character creator (LLM-691) — the player's own look and name. Same
    # layer and modal-blocker handling as the picker.
    character_creator = Control.new()
    character_creator.set_script(CharacterCreatorScript)
    character_creator.world = world
    config_layer.add_child(character_creator)
    character_creator.visible = false
    character_creator.saved.connect(_on_character_saved)
    character_creator.counter_answered.connect(func(ledger_id: int): talk_panel_layer.pay_panel.drop_counter(ledger_id))
    character_creator.closed.connect(func():
        _set_modal_blocker("character_creator", false)
        editor.popup_open = false
    )

    # Object tooltip — shows owner info on hover when not in edit mode
    object_tooltip = CanvasLayer.new()
    object_tooltip.set_script(ObjectTooltipScript)
    object_tooltip.world = world
    object_tooltip.editor = editor
    object_tooltip.camera = camera
    add_child(object_tooltip)

    # Actor tooltip — click an NPC or PC to see who they are. Click-driven
    # so it works on touch as well as desktop.
    actor_tooltip = CanvasLayer.new()
    actor_tooltip.set_script(ActorTooltipScript)
    actor_tooltip.world = world
    actor_tooltip.editor = editor
    actor_tooltip.camera = camera
    add_child(actor_tooltip)

    # Talk panel (M6.7) — bottom drawer summoned by a "Talk" launcher pill.
    # The script extends CanvasLayer and owns its own layer ordering, mouse
    # filtering, and visibility — main.gd only needs to instantiate it.
    # layer = 3 puts the panel above the editor UI (default 1) and below
    # the settings window (5) and login (10). Without an explicit layer
    # the panel rendered behind the editor's top bar / sidebar in some
    # play-mode layouts, hiding the launcher pill from the player.
    talk_panel_layer = CanvasLayer.new()
    talk_panel_layer.name = "TalkPanelLayer"
    talk_panel_layer.layer = 3
    talk_panel_layer.set_script(TalkPanelScript)
    add_child(talk_panel_layer)

    # Forward the talk panel's purse_changed signal to the top bar's
    # coin chip. Talk panel polls /pc/me and emits this whenever the
    # snapshot includes fresh coin / inventory state; top bar renders
    # them. Decoupled so neither side knows the other's node path.
    if talk_panel_layer.has_signal("purse_changed") and top_bar != null:
        talk_panel_layer.purse_changed.connect(_on_pc_purse_changed)
    # Same wiring for needs_changed → top bar HUD readout (ZBBS-123).
    if talk_panel_layer.has_signal("needs_changed") and top_bar != null:
        talk_panel_layer.needs_changed.connect(_on_pc_needs_changed)
    # ZBBS-HOME-218: forward dwelling_attributes from the talk panel
    # to the top bar so the HUD recovery pulse engages from server
    # state on every poll, not just on detected client-side decreases.
    if talk_panel_layer.has_signal("dwelling_attributes_changed") and top_bar != null:
        talk_panel_layer.dwelling_attributes_changed.connect(_on_pc_dwelling_attributes_changed)
    # Character name → the menu's name line. Talk panel emits the
    # display_name from /pc/me; the menu shows it instead of the login,
    # falling back to the login when no PC exists (empty payload).
    if talk_panel_layer.has_signal("character_name_changed") and top_bar != null:
        talk_panel_layer.character_name_changed.connect(_on_pc_character_name_changed)
    talk_panel_layer.story_changed.connect(_on_story)
    # Pay modal blocks world input. Without this, a click on the
    # Confirm button propagates into the world's PC-walk handler and
    # the character starts walking under the open modal.
    if talk_panel_layer.has_signal("modal_open_changed") and camera != null:
        talk_panel_layer.modal_open_changed.connect(func(open: bool): _set_modal_blocker("talk_pay", open))
        # The room window is where people trade, so it does not hold the Pay box back.
        talk_panel_layer.other_window_open = func() -> bool:
            return _modal_blockers.keys().any(func(b): return not (b in ["interior", "talk_pay"]))

    # Audience scope → world.gd. Talk panel polls /pc/me and tracks the
    # PC's (structure, room) audibility scope; world.gd needs the same
    # scope to gate speech-bubble rendering so private-bedroom speech
    # doesn't leak as a bubble to PCs outside the bedroom. Without this,
    # the talk panel filter shipped earlier still leaves the visual
    # leak open via _spawn_speech_bubble.
    var world_node = get_node_or_null("/root/Main/World")
    if world_node != null and world_node.has_method("set_audience_scope") and talk_panel_layer.has_signal("audience_scope_changed"):
        talk_panel_layer.audience_scope_changed.connect(world_node.set_audience_scope)

    # Register the talk panel's sheet (the actual rounded-rect chat
    # surface, not the full-screen anchor) so wheel-scroll over the
    # open chat scrolls the log instead of zooming the map. Sheet
    # visibility is parent-driven (sheet_anchor.visible toggles); the
    # camera's is_visible_in_tree() check handles the open/closed state
    # automatically without re-registering.
    if talk_panel_layer.has_method("get_input_eating_control"):
        var sheet: Control = talk_panel_layer.get_input_eating_control()
        if sheet != null:
            camera.register_ui_panel(sheet)
            camera.talk_sheet = sheet

    # Also register the launcher chip — main.gd._input runs before GUI,
    # so the chip's MOUSE_FILTER_STOP alone doesn't keep clicks out of
    # the click-to-walk handler. Without this, tapping the minimized
    # chip to open the panel also issues a move_to underneath. Chip
    # visibility is dynamic (only shown when panel is minimized and a
    # huddle exists), so _is_over_ui's is_visible_in_tree() gate keeps
    # it from over-blocking when the panel is expanded.
    if talk_panel_layer.has_method("get_launcher_control"):
        var launcher: Control = talk_panel_layer.get_launcher_control()
        if launcher != null:
            camera.register_ui_panel(launcher)

    # Notice panel (ZBBS-112) — modal for reading noticeboard content
    # after the PC walks up to one. Layer = 4: above editor (1) and
    # talk panel (3), below the settings (5) and login (10). attach_world
    # is deferred until the World node is reachable in
    # _on_authenticated, since main.gd builds UI before the world is
    # populated.
    notice_panel_layer = CanvasLayer.new()
    notice_panel_layer.name = "NoticePanelLayer"
    notice_panel_layer.set_script(NoticePanelScript)
    add_child(notice_panel_layer)
    notice_panel_layer.opened.connect(func(): _set_modal_blocker("notice", true))
    notice_panel_layer.closed.connect(func(): _set_modal_blocker("notice", false))

    # Credits scroll (LLM-777) — the build and the credits, opened from the
    # menu. Modal tier, like the notice panel.
    credits_scroll_layer = CanvasLayer.new()
    credits_scroll_layer.name = "CreditsScrollLayer"
    credits_scroll_layer.set_script(CreditsScrollScript)
    add_child(credits_scroll_layer)
    credits_scroll_layer.opened.connect(func(): _set_modal_blocker("credits", true))
    credits_scroll_layer.closed.connect(func(): _set_modal_blocker("credits", false))
    top_bar.menu.credits_pressed.connect(credits_scroll_layer.open)

    # The village's map (LLM-1615), opened from the pack. It also opens while an admin
    # edits, so it holds the editor back as the popups do.
    village_map_layer = CanvasLayer.new()
    village_map_layer.name = "VillageMapLayer"
    village_map_layer.set_script(VillageMapPanelScript)
    add_child(village_map_layer)
    village_map_layer.opened.connect(func():
        _set_modal_blocker("village_map", true)
        editor.popup_open = true)
    village_map_layer.closed.connect(func():
        _set_modal_blocker("village_map", false)
        editor.popup_open = false)
    village_map_layer.place_pressed.connect(_on_map_place_pressed)
    world.edge_changed.connect(village_map_layer.refresh)

    # Repair panel (LLM-690) — the town's repair work: opens on the arrival
    # thought's offer (talk panel) when the walk was to that work
    # (_on_repair_offered), or on a click at a damaged object (the
    # probe in _post_pc_move_to_screen). Modal tier, like the notice panel.
    repair_panel_layer = CanvasLayer.new()
    repair_panel_layer.name = "RepairPanelLayer"
    repair_panel_layer.set_script(RepairPanelScript)
    add_child(repair_panel_layer)
    repair_panel_layer.world = world
    if top_bar != null and "purse_chip" in top_bar:
        repair_panel_layer.coin_target = top_bar.purse_chip
    repair_panel_layer.opened.connect(func(): _set_modal_blocker("repair", true))
    repair_panel_layer.closed.connect(func(): _set_modal_blocker("repair", false))
    # Paid: re-read /pc/me so the coin chip shows the new purse at once.
    repair_panel_layer.earned.connect(func(_amount: int):
        if talk_panel_layer != null and talk_panel_layer.has_method("_refresh_state"):
            talk_panel_layer._refresh_state())
    if talk_panel_layer.has_signal("repair_offered"):
        talk_panel_layer.repair_offered.connect(_on_repair_offered)

    # The night watch (LLM-1622), a game in a panel of its own. Modal tier.
    night_watch_layer = CanvasLayer.new()
    night_watch_layer.name = "NightWatchLayer"
    night_watch_layer.set_script(NightWatchPanelScript)
    add_child(night_watch_layer)
    night_watch_layer.world = world
    night_watch_layer.opened.connect(func(): _set_modal_blocker("night_watch", true))
    night_watch_layer.closed.connect(func(): _set_modal_blocker("night_watch", false))

    # Fetches the art of a big subgame before it opens (LLM-1674).
    subgame_window = CanvasLayer.new()
    subgame_window.name = "SubgameWindow"
    subgame_window.set_script(SubgameWindowScript)
    add_child(subgame_window)
    subgame_window.opened.connect(func(): _set_modal_blocker("subgame", true))
    subgame_window.closed.connect(func(): _set_modal_blocker("subgame", false))

    watch_request_layer = CanvasLayer.new()
    watch_request_layer.name = "WatchRequestLayer"
    watch_request_layer.set_script(WatchRequestScript)
    add_child(watch_request_layer)
    watch_request_layer.opened.connect(func(): _set_modal_blocker("watch_request", true))
    watch_request_layer.closed.connect(func(): _set_modal_blocker("watch_request", false))
    watch_request_layer.accepted.connect(func(hut: String): _post_watch_hut(hut, "play"))
    night_watch_layer.ended.connect(func(sheaves: int): _post_watch_hut(_my_watch_hut, "over", sheaves))
    night_watch_layer.again.connect(func(): _post_watch_hut(_my_watch_hut, "play"))
    night_watch_layer.closed.connect(func(): _post_watch_hut(_my_watch_hut, "down"))

    tray_layer = CanvasLayer.new()
    tray_layer.name = "TrayLayer"
    tray_layer.set_script(TrayPanelScript)
    add_child(tray_layer)
    tray_layer.opened.connect(func(): _set_modal_blocker("tray", true))
    tray_layer.closed.connect(func(): _set_modal_blocker("tray", false))

    # Door popup (LLM-785) — at the door of a house the player may not walk
    # into: Knock or Leave. Modal tier, like the repair panel.
    door_panel_layer = CanvasLayer.new()
    door_panel_layer.name = "DoorPanelLayer"
    door_panel_layer.set_script(DoorPanelScript)
    add_child(door_panel_layer)
    door_panel_layer.opened.connect(func(): _set_modal_blocker("door", true))
    door_panel_layer.closed.connect(func(): _set_modal_blocker("door", false))
    door_panel_layer.knocked.connect(_on_door_knocked)
    door_panel_layer.note_requested.connect(_on_door_note_requested)

    # Camp fire window (LLM-798) — light the player's own fire. Modal tier.
    fire_panel_layer = CanvasLayer.new()
    fire_panel_layer.name = "FirePanelLayer"
    fire_panel_layer.set_script(FirePanelScript)
    add_child(fire_panel_layer)
    fire_panel_layer.opened.connect(func(): _set_modal_blocker("fire", true))
    fire_panel_layer.closed.connect(func(): _set_modal_blocker("fire", false))
    fire_panel_layer.lit.connect(func():
        if talk_panel_layer != null and talk_panel_layer.has_method("_refresh_state"):
            talk_panel_layer._refresh_state())

    # Note window (LLM-19) — Leave a note after no answer. Modal tier.
    note_panel_layer = CanvasLayer.new()
    note_panel_layer.name = "NotePanelLayer"
    note_panel_layer.set_script(NotePanelScript)
    add_child(note_panel_layer)
    note_panel_layer.opened.connect(func(): _set_modal_blocker("note", true))
    note_panel_layer.closed.connect(func(): _set_modal_blocker("note", false))
    note_panel_layer.pinned.connect(_on_note_pinned)

    # Story popup (LLM-893). Modal tier; it opens by itself, when it may.
    story_panel_layer = CanvasLayer.new()
    story_panel_layer.name = "StoryPanelLayer"
    story_panel_layer.set_script(StoryPanelScript)
    story_panel_layer.must_wait = _story_must_wait
    story_panel_layer.talk_fresh = func() -> bool:
        return talk_panel_layer != null and talk_panel_layer.talk_is_fresh()
    add_child(story_panel_layer)
    story_panel_layer.opened.connect(func(): _set_modal_blocker("story", true))
    story_panel_layer.closed.connect(func(): _set_modal_blocker("story", false))
    story_panel_layer.seen.connect(_on_story_seen)
    top_bar.menu.story_pressed.connect(story_panel_layer.open_mission)

    _build_attention()
    _build_coordinator()

    # A thing looked at closely (LLM-1563): a gravestone, large, with its words.
    look_panel_layer = CanvasLayer.new()
    look_panel_layer.name = "LookPanelLayer"
    look_panel_layer.set_script(LookPanelScript)
    add_child(look_panel_layer)
    look_panel_layer.opened.connect(_on_look_opened)
    look_panel_layer.closed.connect(_on_look_closed)

    # Interior window (LLM-750): opens when the player's character goes into
    # a building that has a room; modal like the repair panel.
    interior_panel_layer = CanvasLayer.new()
    interior_panel_layer.name = "InteriorPanelLayer"
    interior_panel_layer.set_script(InteriorPanelScript)
    add_child(interior_panel_layer)
    interior_panel_layer.world = world
    interior_panel_layer.opened.connect(func(): _set_modal_blocker("interior", true))
    interior_panel_layer.closed.connect(func(): _set_modal_blocker("interior", false))
    interior_panel_layer.dismissed.connect(_on_interior_dismissed)
    interior_panel_layer.person_clicked.connect(_on_interior_person_clicked)
    interior_panel_layer.floor_tapped.connect(_on_interior_floor_tapped)
    interior_panel_layer.room_tapped.connect(_on_interior_room_tapped)
    interior_panel_layer.tray_tapped.connect(func(): subgame_window.bring("tray", "The Chymist's Tray", tray_layer.open_with.bind(_at_the_tray)))
    interior_panel_layer.bed_tapped.connect(_on_interior_bed_tapped)
    interior_panel_layer.wake_tapped.connect(_on_wake_pressed)
    interior_panel_layer.dance_offered.connect(_on_dance_offered)
    interior_panel_layer.dance_over.connect(func():
        # The player did not say no: they can be asked again.
        if question_box != null and question_box.visible:
            question_box.close()
            _dance_quiet_until = 0)
    if talk_panel_layer != null and talk_panel_layer.has_signal("vacant_rooms_changed"):
        talk_panel_layer.vacant_rooms_changed.connect(interior_panel_layer.set_vacant_rooms)
    if talk_panel_layer != null and talk_panel_layer.has_signal("my_room_changed"):
        talk_panel_layer.my_room_changed.connect(interior_panel_layer.set_my_room)
    # The talk panel docks along the bottom (LLM-1372): the room keeps above
    # it (LLM-1387).
    if talk_panel_layer != null and talk_panel_layer.get("talk_sheet") != null:
        interior_panel_layer.set_talk_sheet(talk_panel_layer.talk_sheet)
        # A phone held upright: the talk panel takes the height under the room
        # (LLM-1410).
        interior_panel_layer.talk_top_changed.connect(talk_panel_layer.set_room_bottom)
    world.room_square_changed.connect(func(id: String):
        # The character went to another room of the building (LLM-801): the
        # window follows them.
        if _pc_actor_id != "" and id == _pc_actor_id:
            _sync_interior()
        if interior_panel_layer.is_open():
            interior_panel_layer.refresh())
    world.npc_metadata_changed.connect(func(npc_id: String):
        if _pc_actor_id != "" and npc_id == _pc_actor_id:
            _sync_interior())
    # /pc/me can land before the character is drawn; catch it when it is.
    world.npc_list_changed.connect(_sync_interior)

    # Inventory popover — shows the player's pack when the top-bar
    # icon is clicked. Layer = 4 so it floats above the talk panel
    # (3) and below the settings window (5); a player can open
    # their pack mid-conversation without dismissing the chat. Not a
    # modal — outside-clicks close, and only an open card dims the world.
    inventory_panel_layer = CanvasLayer.new()
    inventory_panel_layer.name = "InventoryPanelLayer"
    inventory_panel_layer.layer = 4
    var inventory_panel: Control = Control.new()
    inventory_panel.set_script(InventoryPanelScript)
    inventory_panel_layer.add_child(inventory_panel)
    add_child(inventory_panel_layer)
    # Register the popover (LLM-800): main.gd._input runs before GUI, so without
    # this a press on a Wear / Remove button would also walk the player. The
    # panel is hidden while closed, which is_visible_in_tree() already covers.
    camera.register_ui_panel(inventory_panel.ui_panel())
    camera.register_ui_panel(inventory_panel.card_layer())
    # Same gap for a toast banner (LLM-803): the click that dismisses it, such
    # as a refused pack action's notice, must not also walk the player.
    camera.register_ui_panel(Toast.ui_panel())
    if top_bar != null and top_bar.has_signal("inventory_toggle_requested"):
        top_bar.inventory_toggle_requested.connect(func(rect: Rect2):
            if inventory_panel.visible:
                inventory_panel.close()
            else:
                inventory_panel.show_at(rect)
        )
    if talk_panel_layer.has_signal("inventory_changed"):
        talk_panel_layer.inventory_changed.connect(func(items: Array): inventory_panel.set_inventory(items, talk_panel_layer.me_sent_seq))
        talk_panel_layer.inventory_changed.connect(func(items: Array): _pc_items = items)
    talk_panel_layer.lodging_changed.connect(inventory_panel.set_lodging)
    inventory_panel.item_action_requested.connect(_on_item_action_requested.bind(inventory_panel))

    # Village ticker — thin marquee band below the top bar, scrolling the
    # village's current atmosphere prose. Lives on the editor CanvasLayer
    # alongside top_bar so it inherits the same z-order. begin() fetches the
    # world-state DTO (which carries the atmosphere string) and starts the
    # slow refresh poll; Auth is already set by this point.
    village_ticker = PanelContainer.new()
    village_ticker.set_script(VillageTickerScript)
    editor.add_child(village_ticker)
    village_ticker.begin()
    camera.register_ui_panel(village_ticker)

    # Sleep-fade overlay (ZBBS-WORK-204 Stage B). Lives on its own
    # CanvasLayer at layer=0 so it paints over the world (default
    # Node2D layer 0, last-child-wins) but under the editor (layer
    # 1) and higher UI layers — top bar wake button stays clickable.
    sleep_fade = CanvasLayer.new()
    sleep_fade.set_script(SleepFadeScript)
    add_child(sleep_fade)

    # Candle prompt (LLM-466). Unlike sleep_fade this one sits ABOVE the UI
    # layers and swallows clicks: while it is up it is the only thing the
    # player can interact with, so answering it can't also walk the PC.
    candle_prompt = CanvasLayer.new()
    candle_prompt.set_script(CandlePromptScript)
    add_child(candle_prompt)
    candle_prompt.trimmed.connect(_on_candle_trimmed)

    # Feed prompt (LLM-797): a click on a milking animal while holding the feed.
    feed_prompt = CanvasLayer.new()
    feed_prompt.set_script(FeedPromptScript)
    add_child(feed_prompt)
    feed_prompt.opened.connect(func(): _set_modal_blocker("feed_prompt", true))
    feed_prompt.closed.connect(func(): _set_modal_blocker("feed_prompt", false))
    feed_prompt.accepted.connect(_on_feed_accepted)

    # A question that the village puts to the player (LLM-1355).
    question_box = ConfirmBox.new()
    add_child(question_box)
    question_box.opened.connect(func(): _set_modal_blocker("question", true))
    question_box.closed.connect(func(): _set_modal_blocker("question", false))

    # So that a window of dialog_window.gd under one of these leaves it the keys.
    for window in [talk_panel_layer.pay_panel, repair_panel_layer, fire_panel_layer, night_watch_layer, credits_scroll_layer, village_map_layer, look_panel_layer]:
        window.add_to_group("modal_windows")

    # Activity heartbeat (LLM-470). A plain Node, not a CanvasLayer — it renders
    # nothing and only listens. Added as a sibling so its ungated _input sees
    # every event, including while the candle prompt holds the modal blocker.
    activity_reporter = Node.new()
    activity_reporter.set_script(ActivityReporterScript)
    add_child(activity_reporter)

    # Storm FX overlay (LLM-117). Same layer=0 posture as sleep_fade — paints
    # over the world but under the UI. Injected into world so set_weather (WS
    # weather_changed + the world DTO on connect/reconnect) can drive it.
    storm_fx = CanvasLayer.new()
    storm_fx.set_script(StormFXScript)
    add_child(storm_fx)
    # The rain and lightning art is pixel art on the village's own 16px grid,
    # so it is drawn at the village's on-screen pixel size — which moves with
    # zoom (LLM-628). Injected the same way actor_tooltip takes the camera.
    storm_fx.camera = camera
    world.storm_layer = storm_fx
    # Replay the last-known weather onto the freshly-injected layer: a
    # weather_changed frame or the world-DTO sync can land before this wiring
    # runs, leaving current_weather set but the overlay never raised. Instant
    # (no tween) so a mid-storm load shows the storm at once.
    world.set_weather(world.current_weather, false)

    # The player's footsteps and the indoor muffle on the rain (LLM-703). Learns
    # the PC from _on_pc_me_completed.
    footsteps = Node.new()
    footsteps.set_script(FootstepsScript)
    add_child(footsteps)
    footsteps.world = world
    footsteps.pc_actor_id = _pc_actor_id
    tavern_music = Node.new()
    tavern_music.set_script(TavernMusicScript)
    add_child(tavern_music)
    tavern_music.world = world
    tavern_music.fiddler_on_the_way = func() -> bool:
        return interior_panel_layer != null and interior_panel_layer.fiddler_on_the_way()
    familiar_quack = Node.new()
    familiar_quack.set_script(FamiliarQuackScript)
    add_child(familiar_quack)
    familiar_quack.world = world
    familiar_quack.pc_actor_id = _pc_actor_id

    # Wake-up button on the top bar emits wake_pressed; route to the
    # /pc/wake endpoint. The engine clears sleeping_until and
    # broadcasts pc_sleep_ended which drives the fade-out + chip
    # restoration on every connected client.
    if top_bar.has_signal("wake_pressed"):
        top_bar.wake_pressed.connect(_on_wake_pressed)

    # Dream-snippet timer. Fires every DREAM_SNIPPET_INTERVAL_SEC
    # (3 min) while the local PC is sleeping, pushing one of the
    # static DREAM_SNIPPETS into the village ticker. Stopped on
    # wake. autostart=false so it sits idle until pc_sleep_started.
    _dream_snippet_timer = Timer.new()
    _dream_snippet_timer.one_shot = false
    _dream_snippet_timer.wait_time = DREAM_SNIPPET_INTERVAL_SEC
    _dream_snippet_timer.autostart = false
    _dream_snippet_timer.timeout.connect(_on_dream_snippet_tick)
    add_child(_dream_snippet_timer)

    # Wire panel signals to editor
    editor_panel.asset_selected.connect(_on_panel_asset_selected)
    editor_panel.asset_inspect_requested.connect(_on_asset_inspect_requested)
    editor_panel.delete_requested.connect(_on_panel_delete)
    editor_panel.delete_fence_run_requested.connect(func(): editor.delete_selected_fence_run())
    editor.field_tool = editor_panel.field_tool
    editor_panel.field_tool.opened.connect(_on_field_tool_opened)
    for asks in [editor, editor_panel, editor_panel.field_tool, editor_panel.connection_tool]:
        asks.asking.connect(_on_editor_asking.bind(asks))
    editor_panel.field_tool.deselect_wanted.connect(func(): editor._deselect())
    # Add village connection (LLM-1626)
    var connects: Control = editor_panel.connection_tool
    connects.place_wanted.connect(func(yes: bool): editor.select_asset_for_placement(connects.ROAD_SIGN if yes else ""))
    connects.coordinator_wanted.connect(func():
        if not _another_window_than("coordinator"):
            coordinator_panel_layer.open())
    world.object_saved.connect(editor.on_object_saved)
    world.object_sign_changed.connect(editor_panel.on_sign_changed)
    editor_panel.terrain_mode_toggled.connect(_on_terrain_mode_toggled)
    editor_panel.terrain_type_selected.connect(_on_terrain_type_selected)
    editor_panel.owner_changed.connect(_on_owner_changed)
    editor_panel.display_name_changed.connect(_on_display_name_changed)
    editor_panel.attachment_requested.connect(_on_attachment_requested)
    editor_panel.npc_sprite_selected.connect(_on_panel_npc_sprite_selected)
    editor_panel.npc_name_changed.connect(_on_npc_name_changed)
    editor_panel.npc_agent_changed.connect(_on_npc_agent_changed)
    editor_panel.npc_home_structure_changed.connect(_on_npc_home_structure_changed)
    editor_panel.npc_work_structure_changed.connect(_on_npc_work_structure_changed)
    editor_panel.npc_schedule_changed.connect(_on_npc_schedule_changed)
    editor_panel.npc_home_assign_requested.connect(_on_npc_home_assign_requested)
    editor_panel.npc_work_assign_requested.connect(_on_npc_work_assign_requested)
    editor_panel.npc_select_requested.connect(_on_npc_select_requested)
    editor_panel.npc_sprite_change_requested.connect(_on_npc_sprite_change_requested)
    editor_panel.npc_dress_requested.connect(_on_npc_dress_requested)
    editor_panel.entry_policy_changed.connect(_on_entry_policy_changed)
    editor_panel.asset_visible_when_inside_toggled.connect(_on_asset_visible_when_inside_toggled)
    editor_panel.world = world

    # Wire editor signals to panel
    editor.object_selected.connect(_on_editor_object_selected)
    editor.object_deselected.connect(_on_editor_object_deselected)
    editor.npc_selected.connect(_on_editor_npc_selected)
    editor.npc_deselected.connect(_on_editor_npc_deselected)
    world.npc_metadata_changed.connect(_on_npc_metadata_changed)
    # Villagers browser refreshes on both list changes (create/delete)
    # and per-NPC metadata changes (rename / attributes / inside-flip).
    world.npc_list_changed.connect(_on_villagers_list_should_refresh)
    world.npc_metadata_changed.connect(func(_id): _on_villagers_list_should_refresh())
    world.npc_attributes_changed.connect(func(_id, _attrs): _on_villagers_list_should_refresh())
    editor.mode_changed.connect(_on_editor_mode_changed)
    # Cursor tile readout — editor emits on mouse motion over the map,
    # top bar renders the coords. Hidden whenever edit mode turns off.
    editor.cursor_tile_changed.connect(_on_cursor_tile_changed)

## A place on the village's map: go there. From a room nobody sees the village, so the map
## stays open and says so.
func _on_map_place_pressed(world_pos: Vector2) -> void:
    if interior_panel_layer != null and interior_panel_layer.is_open():
        Toast.notice("You cannot see that from in here.")
        return
    village_map_layer.close()
    camera.go_and_stay(world_pos)


func _build_settings() -> void:
    village_settings = Node.new()
    village_settings.name = "VillageSettings"
    village_settings.set_script(VillageSettingsScript)
    add_child(village_settings)
    settings_panel_layer = CanvasLayer.new()
    settings_panel_layer.name = "SettingsPanelLayer"
    settings_panel_layer.set_script(SettingsPanelScript)
    settings_panel_layer.model = village_settings
    settings_panel_layer.world = world
    add_child(settings_panel_layer)
    settings_panel_layer.opened.connect(_on_editor_asking.bind(true, settings_panel_layer))
    settings_panel_layer.closed.connect(_on_editor_asking.bind(false, settings_panel_layer))
    world.village_hour_changed.connect(func(_hour: int): settings_panel_layer.on_time_changed())
    world.phase_set.connect(settings_panel_layer.on_time_changed)


func _on_settings_pressed() -> void:
    if not _another_window_than("settings"):
        settings_panel_layer.open()


## Forward purse updates from the talk panel to the top bar's coin
## chip. Negative coins from the panel signals "no PC" — top bar
## hides the chip on that.
func _on_pc_purse_changed(coins: int, inventory_lines: PackedStringArray) -> void:
    if top_bar == null or not top_bar.has_method("set_purse"):
        return
    var arr: Array = []
    for line in inventory_lines:
        arr.append(line)
    top_bar.set_purse(coins, arr)


## Forward body-need updates from the talk panel to the top bar's HUD
## readout (ZBBS-123). Empty dictionary signals "no PC" — top bar
## hides the readout.
func _on_pc_needs_changed(needs: Dictionary) -> void:
    if top_bar == null or not top_bar.has_method("set_needs"):
        return
    top_bar.set_needs(needs)

## A line from the engine to this player alone, shown as a popup: they are
## getting cold (LLM-1503). The engine writes the words, as it knows what helps.
func _on_notice(detail: Dictionary) -> void:
    Toast.notice(str(detail.get("text", "")))


## LLM-56: realtime per-bite need push. The engine broadcasts pc_needs_changed
## on every eat/drink bite (auto-repeat included); filter to the local PC and
## reuse the /pc/me path so the hunger segment ticks + flashes in time with the
## eating instead of waiting on the ~10s poll.
## LLM-654: the town's broken-things news changed — refresh the ticker's
## broken-things line now rather than on its ten-minute world poll.
func _on_damage_news_changed() -> void:
    if village_ticker != null and village_ticker.has_method("refresh_now"):
        village_ticker.refresh_now()


func _on_event_pc_needs_changed(actor_id: String, needs: Dictionary) -> void:
    if _pc_actor_id == "" or actor_id != _pc_actor_id:
        return
    _on_pc_needs_changed(needs)

## ZBBS-HOME-218: forward server-reported dwelling attributes to top
## bar so the HUD recovery pulse engages immediately on /pc/me, even
## without a client-detected value decrease. Empty array clears any
## active pulse.
func _on_pc_dwelling_attributes_changed(attrs: PackedStringArray) -> void:
    if familiar_quack != null:
        familiar_quack.set_dwelling(attrs)
    if top_bar == null or not top_bar.has_method("set_dwelling_attributes"):
        return
    top_bar.set_dwelling_attributes(attrs)


## Forward the in-world character name from /pc/me to the top bar.
## Empty string signals "no PC" — top bar reverts to the login
## username. Login fallback is set once at _on_authenticated; the
## override layer happens here on every /pc/me poll.
func _on_pc_character_name_changed(name: String) -> void:
    _pc_character_name = name
    if top_bar == null:
        return
    top_bar.menu.set_character_name(name)

func _on_edit_toggled(active: bool) -> void:
    editor_panel.visible = active
    editor.active = active
    camera.editor_active = active
    # A school's home shows only in the editor (LLM-1269).
    world.roaming_fish.editing = active
    world.village_edge.set_editing(active)
    world.seen_ground.set_editing(active)
    if top_bar != null:
        top_bar.set_cursor_tile_visible(active)
    if active:
        # Auto-minimize the talk panel when entering edit mode. Without
        # this, leaving the chat sheet open over the editor's map
        # leaks clicks through and walks the selected NPC to wherever
        # the user clicked (the chat sheet still claims the area but
        # the editor receives the click). State is preserved — the
        # launcher chip stays around so the user can tap it to expand
        # again after leaving edit. No-op when the panel isn't open.
        if talk_panel_layer != null and talk_panel_layer.has_method("minimize"):
            talk_panel_layer.minimize()
    if not active:
        # Clear both kinds of selection — object AND NPC — so
        # re-entering edit mode lands on the default browse view
        # (Catalog/Villagers tab) rather than the inspector for
        # whatever was last selected.
        editor._deselect()
        editor._deselect_npc()
        editor.set_mode(editor.Mode.SELECT)

func _on_logout() -> void:
    if await Auth.logout():
        # The web build starts over from a fresh page (LLM-1221). A login on
        # this page would find the last player's village and PC still loaded:
        # load_objects() would skip, world_ready would never fire again, and
        # the curtain would stay up for good.
        if OS.has_feature("web"):
            JavaScriptBridge.eval("window.location.reload()")
            return
        _show_login_screen("")
    else:
        Toast.notice("Could not log out. Try again.")

## Called when the server rejects our token mid-session. Reuses the logout
## UI flip and surfaces a message so the user knows why they're back here.
func _on_session_expired() -> void:
    # The page reloads once the player logs back in, not now, so that the
    # message below stays up until then (LLM-1223).
    _reload_on_next_login = true
    _show_login_screen("Session expired — please log in again.")

func _show_login_screen(message: String) -> void:
    if repair_panel_layer != null:
        repair_panel_layer.reset()
    # Every window on dialog_window.gd, the questions of the editor too.
    if is_inside_tree():
        get_tree().call_group("dialog_windows", "reset")
    if night_watch_layer != null:
        night_watch_layer.reset()
    _watch_hut_next = []     # the next one to log in did not keep that watch
    if credits_scroll_layer != null:
        credits_scroll_layer.close()
    if village_map_layer != null:
        village_map_layer.forget()
    if note_panel_layer != null:
        note_panel_layer.reset()
    if story_panel_layer != null:
        story_panel_layer.reset()
    if attention != null:
        attention_panel_layer.reset()
        attention.forget()
    if coordinator != null:
        coordinator_panel_layer.reset()
        coordinator.forget()
    if village_settings != null:
        village_settings.forget()
    if look_panel_layer != null:
        _forget_look()
        look_panel_layer.close()
    if top_bar != null:
        top_bar.menu.set_admin(false)
        top_bar.menu.set_settings_visible(false)
        top_bar.visible = false
    if editor_panel != null:
        editor_panel.visible = false
        editor_panel.connection_tool.forget()
    editor.active = false
    camera.editor_active = false
    world.roaming_fish.editing = false
    world.village_edge.set_editing(false)
    world.seen_ground.set_editing(false)
    world.forget_seen_ground()
    _put_out_loading_lamp()
    if login_screen != null:
        login_screen.modulate = Color(1, 1, 1, 1)
        login_screen.visible = true
        # ZBBS-HOME-210: the form may have been hidden by an earlier
        # _on_authenticated. Bring it back so the user can re-enter
        # credentials. set_message paints the "Session expired"
        # error label.
        if login_screen.has_method("show_form"):
            login_screen.show_form()
        if login_screen.has_method("set_message"):
            login_screen.set_message(message)

func _on_asset_inspect_requested(asset_id: String) -> void:
    if asset_popup != null:
        asset_popup.show_asset(asset_id)
        _set_modal_blocker("asset_popup", true)
        editor.popup_open = true

func _on_popup_place_requested(asset_id: String) -> void:
    _set_modal_blocker("asset_popup", false)
    editor.popup_open = false
    editor.select_asset_for_placement(asset_id)

func _on_panel_asset_selected(asset_id: String) -> void:
    editor.select_asset_for_placement(asset_id)

func _on_panel_npc_sprite_selected(sprite: Dictionary, npc_name: String) -> void:
    editor.select_npc_sprite_for_placement(sprite, npc_name)

## The parts of the editor that have a question or a small form open. There can be two: the
## question about a field comes only when the server has counted what would go.
var _editor_asks := {}

## They hold the input to the map back until the last one is closed.
func _on_editor_asking(open: bool, who: Node) -> void:
    if open:
        _editor_asks[who] = true
    else:
        _editor_asks.erase(who)
    _set_modal_blocker("editor_question", not _editor_asks.is_empty())
    editor.popup_open = not _editor_asks.is_empty()

func _on_panel_delete() -> void:
    editor.delete_selection()

func _on_editor_object_selected(info: Dictionary) -> void:
    if editor_panel != null:
        # Selecting a non-NPC object clears the Villagers list highlight.
        editor_panel.sync_villager_selection("")
        editor_panel.show_selection(info)

func _on_editor_object_deselected() -> void:
    if editor_panel != null:
        editor_panel.show_selection({})

func _on_editor_npc_selected(info: Dictionary) -> void:
    if editor_panel != null:
        editor_panel.show_npc_selection(info)

func _on_editor_npc_deselected() -> void:
    if editor_panel != null:
        editor_panel.show_npc_selection({})

func _on_owner_changed(owner: String) -> void:
    if editor.selected_object != null:
        world.set_object_owner(editor.selected_object, owner)

func _on_display_name_changed(display_name: String, object_id: String) -> void:
    # Route via the id rather than editor.selected_object: deselection
    # hides the panel which triggers focus_exited on the name input, and
    # by then selected_object is already null. The id keeps the save
    # pointed at the right object.
    if object_id == "" or not world.placed_objects.has(object_id):
        return
    var node: Node2D = world.placed_objects[object_id]
    world.set_object_display_name(node, display_name)

func _on_npc_name_changed(display_name: String) -> void:
    if editor.selected_npc != null:
        world.set_npc_display_name(editor.selected_npc, display_name)

func _on_npc_agent_changed(agent: String) -> void:
    if editor.selected_npc != null:
        world.set_npc_agent(editor.selected_npc, agent)

func _on_npc_home_structure_changed(structure_id: String) -> void:
    if editor.selected_npc != null:
        world.set_npc_home_structure(editor.selected_npc, structure_id)

func _on_npc_work_structure_changed(structure_id: String) -> void:
    if editor.selected_npc != null:
        world.set_npc_work_structure(editor.selected_npc, structure_id)

## Admin edited the schedule fields and hit Save. start_min/end_min are -1
## when the work-window is NULL-inheriting dawn/dusk — world.set_npc_schedule
## maps the -1 sentinels to null in the JSON payload.
func _on_npc_schedule_changed(start_min: int, end_min: int) -> void:
    if editor.selected_npc != null:
        world.set_npc_schedule(editor.selected_npc, start_min, end_min)

func _on_npc_home_assign_requested() -> void:
    editor.begin_assign_home()

func _on_npc_work_assign_requested() -> void:
    editor.begin_assign_work()

## Admin chose a new entry policy for the selected placement (ZBBS-101).
## POST /api/village/admin/object/set-entry-policy with the engine
## EntryPolicy enum value ("closed" / "owner-only" / "open" / "" for the
## type-driven default); the engine validates the value (400 on an unknown
## enum) and applies it. A non-2xx
## surfaces the server error as an alert and the dropdown reverts on the
## next show_selection.
func _on_entry_policy_changed(object_id: String, policy: String) -> void:
    var payload = JSON.stringify({"object_id": object_id, "entry_policy": policy})
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, body):
        http.queue_free()
        if c >= 200 and c < 300:
            return
        Auth.check_response(c)
        # Server refused — surface the message so the admin understands why
        # nothing changed (e.g. an unknown entry_policy enum value).
        var msg: String = "Entry policy change failed."
        var parsed = JSON.parse_string(body.get_string_from_utf8())
        if parsed is Dictionary and parsed.has("error"):
            msg = str(parsed.get("error"))
        OS.alert(msg, "Entry policy")
    )
    var headers := Auth.auth_headers()
    http.request(Auth.api_base + "/api/village/admin/object/set-entry-policy",
        headers, HTTPClient.METHOD_POST, payload)

## Admin toggled the "Visible when inside" dropdown — controls whether
## an NPC's sprite hides on inside=true or stays rendered at the door.
func _on_asset_visible_when_inside_toggled(asset_id: String, visible: bool) -> void:
    _patch_asset_flag(asset_id, "visible-when-inside", "visible_when_inside", visible)

func _patch_asset_flag(asset_id: String, path_suffix: String, field: String, value: bool) -> void:
    var payload = JSON.stringify({field: value})
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers := Auth.auth_headers()
    http.request(Auth.api_base + "/api/assets/" + asset_id + "/" + path_suffix,
        headers, HTTPClient.METHOD_PATCH, payload)

## Panel People list clicked. Selects the villager (even when hidden
## indoors) and pans the camera to them so the admin can see where the
## villager lives/works.
func _on_npc_select_requested(npc_id: String) -> void:
    if npc_id == "" or not world.placed_npcs.has(npc_id):
        return
    var container: Node2D = world.placed_npcs[npc_id]
    editor._select_npc(container)
    # global_position rather than position so we don't miss any parent
    # transform (Objects node, y-sort, etc) that would make raw position
    # local-only.
    camera.center_on(container.global_position)

## Editor panel's "Change…" button on the SPRITE row was clicked. Open the
## modal picker for this NPC, highlighting the current sprite.
func _on_npc_sprite_change_requested(npc_id: String, current_sprite_id: String) -> void:
    if npc_sprite_picker == null:
        return
    npc_sprite_picker.show_for_npc(npc_id, current_sprite_id)
    _set_modal_blocker("sprite_picker", true)
    editor.popup_open = true

## Editor's Dress… (LLM-691): open the character creator on this villager,
## starting from their current outfit when they already wear one.
func _on_npc_dress_requested(npc_id: String) -> void:
    var container: Node2D = world.placed_npcs.get(npc_id, null)
    if character_creator == null or container == null or character_creator.visible:
        return
    var sprite = container.get_meta("sprite_data", {})
    character_creator.open_for_npc(npc_id, str(container.get_meta("display_name", "")), sprite if sprite is Dictionary else {})
    _set_modal_blocker("character_creator", true)
    editor.popup_open = true

## Picker emitted a selection. POST the new sprite_id and let the WS
## broadcast (npc_sprite_changed) drive the visual swap on every client,
## including this one. No need to update local state imperatively.
## (ZBBS-HOME-309 rewired this off the dead v1 PATCH /api/village/npcs/{id}/sprite.)
func _on_npc_sprite_picker_selected(npc_id: String, sprite_id: String) -> void:
    if npc_id == "" or sprite_id == "":
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers := Auth.auth_headers()
    var payload: String = JSON.stringify({"npc_id": npc_id, "sprite_id": sprite_id})
    http.request(Auth.api_base + "/api/village/admin/npc/set-sprite",
        headers, HTTPClient.METHOD_POST, payload)

## PC bootstrap (M6.7): kick off /pc/me. The response either tells us
## the PC has a sprite (nothing to do) or that they need to make a
## character (open the character creator, LLM-691). _pc_http_me lives on
## this node so the response handler closes over the right reference.
func _bootstrap_pc() -> void:
    if _pc_http_me == null:
        _pc_http_me = HTTPRequest.new()
        _pc_http_me.accept_gzip = false
        add_child(_pc_http_me)
        _pc_http_me.request_completed.connect(_on_pc_me_completed)
    var headers := Auth.auth_headers()
    _pc_sleep_frame = false
    var err := _pc_http_me.request(Auth.api_base + "/api/village/pc/me",
        headers, HTTPClient.METHOD_POST, "")
    if err != OK:
        push_warning("PC bootstrap /pc/me request failed: %s" % err)

## /pc/me response. Branch on whether the PC exists at all and whether
## a sprite has been chosen. Either gap → open the character creator,
## which creates the PC (or renames it) and saves the outfit itself.
func _on_pc_me_completed(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray) -> void:
    if not Auth.check_response(code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or code < 200 or code >= 300:
        push_warning("PC bootstrap /pc/me failed: code=%s" % code)
        return
    var data = JSON.parse_string(body.get_string_from_utf8())
    if typeof(data) != TYPE_DICTIONARY:
        return
    _pc_exists = bool(data.get("exists", false))
    # Cache actor_id so npc_arrived broadcasts can be matched to "this is
    # the player's PC arriving." Engine populates it once the PC actor row
    # exists; empty before /pc/create completes.
    _pc_actor_id = str(data.get("actor_id", ""))
    if footsteps != null:
        footsteps.pc_actor_id = _pc_actor_id
    if familiar_quack != null:
        familiar_quack.pc_actor_id = _pc_actor_id
    if actor_tooltip != null:
        actor_tooltip.pc_actor_id = _pc_actor_id
    if world != null:
        world.pc_actor_id = _pc_actor_id
    _sync_sleep(str(data.get("sleeping_until", "")))
    # A character already inside at login opens its room (LLM-750).
    _sync_interior()
    # Slide the camera to the PC, so the player does not have to look for them
    # on the map after a login or a rebuild. center_on tweens 0.3s, most often
    # behind the loading curtain. An admin at work on the map keeps their place.
    if _pc_exists and _camera_to_pc:
        _camera_to_pc = false
        if editor == null or not editor.active:
            # pc/me x/y are TILE coords (the v2 wire contract); convert to a
            # world-pixel position via the one tile->pixel home before centering.
            camera.center_on(VillageApi.tile_to_world(int(data.get("x", 0)), int(data.get("y", 0))))
    # Cached for the character creator (LLM-691): it opens on the current
    # name and, for a layered outfit, the current clothes.
    _pc_character_name = str(data.get("character_name", ""))
    _settle_watch_hut()
    var sprite = data.get("sprite", null)
    _pc_sprite = sprite if sprite is Dictionary else {}
    if top_bar != null:
        top_bar.menu.set_clothes_visible(_pc_exists)
    if str(data.get("sprite_id", "")) != "":
        # PC already has a sprite — nothing to bootstrap. The shirt icon
        # reopens the creator.
        return
    _open_character_creator()

## Open the character creator (LLM-691) — on first login (no PC, or a PC
## with no sprite yet) and from the menu's Your clothes.
func _open_character_creator() -> void:
    if character_creator == null or character_creator.visible:
        return
    character_creator.open(_pc_exists and _pc_sprite.size() > 0, _pc_character_name, _pc_sprite)
    _set_modal_blocker("character_creator", true)
    editor.popup_open = true

## The creator saved: the PC exists now with its name and clothes. The
## outfit itself reaches every client as npc_sprite_changed; re-fetch
## /pc/me so the cached name and sprite are current.
func _on_character_saved(character_name: String) -> void:
    _pc_exists = true
    _pc_character_name = character_name
    _on_pc_character_name_changed(character_name)
    _bootstrap_pc_refetch()

## Re-fire /pc/me after a save, without re-running the bootstrap-done
## guard. _bootstrap_pc itself is idempotent (lazy-creates _pc_http_me),
## so this is just a clean alias call.
func _bootstrap_pc_refetch() -> void:
    if _pc_http_me == null:
        _bootstrap_pc()
        return
    # One still on its way would make this request fail as busy, and its answer
    # is from before the save or the reconnect.
    _pc_http_me.cancel_request()
    var headers := Auth.auth_headers()
    _pc_sleep_frame = false
    var err := _pc_http_me.request(Auth.api_base + "/api/village/pc/me",
        headers, HTTPClient.METHOD_POST, "")
    if err != OK:
        push_warning("PC bootstrap /pc/me refetch failed: %s" % err)

## Click-to-walk in play mode. Edit mode and modal-open states are
## owned by editor.gd / the windows / sprite_picker respectively, so
## this handler steps aside in those cases. The walk-pending state
## machine handles the camera-pan vs walk-click ambiguity; see the
## _PC_CLICK_DRAG_THRESHOLD comment block above.
func _input(event: InputEvent) -> void:
    if not _pc_exists:
        return
    if editor != null and editor.active:
        return
    if camera != null and camera.modal_open:
        return
    if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
        if event.pressed:
            # Skip clicks over UI (sidebar, top bar, talk panel sheet).
            if camera != null and camera.ui_takes_press(event.position):
                return
            if _release_text_focus_on_touch():
                return
            # Skip clicks that landed on an actor sprite — those are
            # "who is this" identification clicks handled by
            # actor_tooltip.gd, not walk targets. The actor is kept so its
            # release can offer the feed prompt on a milking animal (LLM-797).
            if actor_tooltip != null and actor_tooltip.is_press_over_actor(event.position):
                _pc_actor_press = actor_tooltip.actor_at(event.position)
                _pc_walk_press_screen = event.position
                return
            _pc_walk_pending = true
            _pc_walk_press_screen = event.position
        else:
            if _pc_actor_press != null:
                var pressed_actor := _pc_actor_press
                _pc_actor_press = null
                if not (camera != null and camera.touch_gesture_was_pinch) and is_instance_valid(pressed_actor):
                    _on_actor_clicked(pressed_actor)
                return
            # Release. If the press wasn't cancelled by a drag or a
            # two-finger pinch, fire walk.
            if _pc_walk_pending:
                _pc_walk_pending = false
                if camera != null and camera.touch_gesture_was_pinch:
                    return
                _post_pc_move_to_screen(event.position)
    elif event is InputEventMouseMotion:
        if _pc_walk_pending or _pc_actor_press != null:
            if event.position.distance_to(_pc_walk_press_screen) > _PC_CLICK_DRAG_THRESHOLD:
                _pc_walk_pending = false
                _pc_actor_press = null

## On a touch device, a tap on the village while a text field has focus only
## takes the focus away, which puts the on-screen keyboard down; it does not
## walk (LLM-828). Desktop keeps click-to-walk while typing.
func _release_text_focus_on_touch() -> bool:
    if not OrientationGuard.is_touch():
        return false
    return release_text_focus(get_viewport())

## Take the focus from a focused text field in viewport. True if there was one.
static func release_text_focus(viewport: Viewport) -> bool:
    if viewport == null:
        return false
    var focused := viewport.gui_get_focus_owner()
    if focused is TextEdit or focused is LineEdit:
        focused.release_focus()
        return true
    return false

## A click on an actor (LLM-797): a milking animal, with the feed in the
## player's pack, asks whether to feed her. Anyone else is the identification
## click it always was, and does nothing here.
func _on_actor_clicked(node: Node2D) -> void:
    if feed_prompt == null:
        return
    var livestock = node.get_meta("livestock", {})
    if not (livestock is Dictionary) or livestock.is_empty():
        return
    var feed := str(livestock.get("feed", ""))
    var label := _pc_item_label(feed)
    if feed == "" or label == "":
        return
    feed_prompt.open(str(node.get_meta("npc_id", "")), str(node.get_meta("display_name", "")), label)

## The pack's label for item_kind in lower case ("sage"), or "" when the player
## holds none of it.
func _pc_item_label(item_kind: String) -> String:
    for entry in _pc_items:
        if entry is Dictionary and str(entry.get("item_kind", "")) == item_kind and int(entry.get("quantity", 0)) > 0:
            return str(entry.get("display_label", item_kind)).to_lower()
    return ""

## The player said yes to feeding her. Beside her that feeds now; from further off the
## player walks over to her tile and feeds on arrival.
func _on_feed_accepted(animal_id: String) -> void:
    if animal_id == "" or world == null:
        return
    var animal: Node2D = world.placed_npcs.get(animal_id, null)
    var me: Node2D = world.placed_npcs.get(_pc_actor_id, null)
    if animal == null or me == null:
        return
    var at: Vector2i = VillageApi.world_to_tile(animal.position)
    var from: Vector2i = VillageApi.world_to_tile(me.position)
    if maxi(absi(at.x - from.x), absi(at.y - from.y)) <= 1:
        _post_pc_feed(animal_id)
        return
    # The engine picks the tile beside her and holds her while the player walks
    # (the livestock destination), so she is still there on arrival.
    _ensure_pc_http_move()
    _forget_look()
    _pending_notice_object_id = ""
    var payload := JSON.stringify({"destination": {"kind": "livestock", "actor_id": animal_id}})
    if _pc_http_move.request(Auth.api_base + "/api/village/pc/move", Auth.auth_headers(), HTTPClient.METHOD_POST, payload) == OK:
        _pc_move_purpose = "feed"
        _pending_feed_animal_id = animal_id
    else:
        Toast.warning("You cannot walk over just now — try again in a moment.")

## True while a feed request is in flight: one at a time, so a second click
## never meets a busy request and vanishes.
var _pc_feed_in_flight := false

func _post_pc_feed(animal_id: String) -> void:
    if _pc_feed_in_flight:
        Toast.warning("One moment — she is still taking the last handful.")
        return
    if _pc_http_feed == null:
        _pc_http_feed = HTTPRequest.new()
        _pc_http_feed.accept_gzip = false
        add_child(_pc_http_feed)
        _pc_http_feed.request_completed.connect(func(_r, c, _h, b):
            _pc_feed_in_flight = false
            Auth.check_response(c)
            var parsed = JSON.parse_string(b.get_string_from_utf8())
            if c >= 200 and c < 300:
                # The cow's moo (livestock_fed) is the answer. Spend the feed in
                # the cached pack now, so the next click does not offer feed
                # the player no longer holds before /pc/me catches up.
                if parsed is Dictionary:
                    _spend_cached_item(str(parsed.get("item", "")))
                return
            var msg := str(parsed.get("error", "")) if parsed is Dictionary else ""
            Toast.warning(msg if msg != "" else "She would not take it just now."))
    var err := _pc_http_feed.request(Auth.api_base + "/api/village/pc/feed", Auth.auth_headers(),
        HTTPClient.METHOD_POST, JSON.stringify({"actor_id": animal_id}))
    if err != OK:
        Toast.warning("Could not reach the village just now — try again.")
        return
    _pc_feed_in_flight = true

## Whether object_id is a placed outhouse (the `outhouse` instance tag, LLM-806).
func _is_outhouse(object_id: String) -> bool:
    var node = world.placed_objects.get(object_id, null) if world != null else null
    if node == null:
        return false
    var tags = node.get_meta("tags", [])
    return tags is Array and tags.has("outhouse")

## Go into an outhouse (LLM-806). The outhouse_used broadcast is the answer —
## it hides the player and plays the sounds on every client; a refusal ("Someone
## is in there.") comes back as a toast.
func _post_pc_outhouse(object_id: String) -> void:
    if _pc_http_outhouse == null:
        _pc_http_outhouse = HTTPRequest.new()
        _pc_http_outhouse.accept_gzip = false
        add_child(_pc_http_outhouse)
        _pc_http_outhouse.request_completed.connect(func(_r, c, _h, b):
            Auth.check_response(c)
            if c >= 200 and c < 300:
                return
            var parsed = JSON.parse_string(b.get_string_from_utf8())
            var msg := str(parsed.get("error", "")) if parsed is Dictionary else ""
            Toast.warning(msg if msg != "" else "The door will not open just now."))
    _pc_http_outhouse.cancel_request()
    if _pc_http_outhouse.request(Auth.api_base + "/api/village/pc/outhouse", Auth.auth_headers(),
            HTTPClient.METHOD_POST, JSON.stringify({"object_id": object_id})) != OK:
        Toast.warning("Could not reach the village just now — try again.")

## Take one of item_kind out of the cached pack (_pc_items).
func _spend_cached_item(item_kind: String) -> void:
    for i in range(_pc_items.size()):
        var entry = _pc_items[i]
        if entry is Dictionary and str(entry.get("item_kind", "")) == item_kind:
            var left := int(entry.get("quantity", 0)) - 1
            if left <= 0:
                _pc_items.remove_at(i)
            else:
                var copy: Dictionary = entry.duplicate()
                copy["quantity"] = left
                _pc_items[i] = copy
            return

## Convert the screen-space click into a walk request. Two payloads:
##
##   - Click landed on a structure → send {target_structure_id}. Server
##     resolves the door tile (entry allowed) or loiter slot (knock or none)
##     and flips inside_structure_id on arrival, which is what hooks
##     the talk panel's huddle gate. Without this branch the PC slides
##     up to the side of a building and never registers as inside.
##
##   - Click landed on open ground → send {target_x, target_y}. Walk to
##     the tile, no inside flip. Same as before structure routing.
##
## World coordinates come from the canvas transform so camera
## pan / zoom are baked in. Lazy-create the HTTPRequest so we don't
## allocate one until the player actually clicks.
func _post_pc_move_to_screen(screen_pos: Vector2, repair_probed: bool = false) -> void:
    if world == null:
        return
    # In an outhouse the player waits for the door (LLM-806).
    var me: Node2D = world.placed_npcs.get(_pc_actor_id, null)
    if me != null and world.in_outhouse(me):
        return
    # On the ladder of the watch hut too. Up there with nothing open, they climb down (LLM-1623).
    if world.watch_hut.is_busy(_pc_actor_id):
        return
    if world.watch_hut.hut_of(_pc_actor_id) != "":
        _post_watch_hut(world.watch_hut.hut_of(_pc_actor_id), "down")
        return
    # A new walk is a change of mind: no feeding at the end of it (LLM-797),
    # and no outhouse (LLM-806).
    _pending_feed_animal_id = ""
    _pending_outhouse_id = ""
    _forget_look()
    # A click on the building the character is already in reopens its room
    # (LLM-750), and on the stall they stand at its counter (LLM-753) — the ✕
    # only hid it.
    var place_sid := _local_pc_place()
    if interior_panel_layer != null and place_sid != "":
        var hit_here: Dictionary = world.find_object_at(screen_pos)
        if str(hit_here.get("id", "")) == place_sid:
            interior_panel_layer.open(place_sid)
            return
    # The player's own camp fire, out (LLM-798): near it the fire window opens;
    # from further off the walk there opens it on arrival (_open_fire_if_there).
    _pending_fire_id = _own_fire_out_at(screen_pos)
    if _pending_fire_id != "" and fire_panel_layer != null and _near_own_fire(_pending_fire_id):
        fire_panel_layer.open(_pending_fire_id)
        _pending_fire_id = ""
        return
    # A thing to look at closely (LLM-1563) is what was meant, not the grass beside it.
    var look_id := _look_meant(screen_pos)
    # A click on an object first asks whether it is town's work the player
    # stands at (LLM-690): if so the repair panel opens and there is no walk;
    # otherwise the walk goes on as below. Ground clicks walk at once.
    if not repair_probed and repair_panel_layer != null:
        var probe_hit: Dictionary = world.find_object_at(screen_pos)
        var probe_id: String = str(probe_hit.get("id", "")) if probe_hit.has("id") else ""
        if look_id != "":
            probe_id = look_id
        if probe_id != "":
            # Walk only on a plain "no work here" — not when the panel has
            # opened meanwhile (the arrival thought can open it first).
            repair_panel_layer.probe_click(probe_id, func(panel_opened: bool):
                if not panel_opened and not repair_panel_layer.is_open():
                    _post_pc_move_to_screen(screen_pos, true))
            return
    if repair_panel_layer != null:
        repair_panel_layer.close()
    # Beside it: it opens. From further off the walk there opens it on arrival
    # (_open_look_if_there).
    if look_id != "" and _near_look(look_id):
        _look_at(look_id)
        return
    _ensure_pc_http_move()
    var headers := Auth.auth_headers()
    var hit: Dictionary = world.find_object_at(screen_pos)
    if look_id != "":
        hit = {"id": look_id, "has_interior": world.placed_objects[look_id].get_meta("has_interior", false)}
    var payload: String
    var hit_id: String = str(hit.get("id", "")) if hit.has("id") else ""
    # The house this walk names (LLM-785), kept for its answer only once the
    # request is really sent — see below.
    var move_target := ""

    # Walk-then-read state machine (ZBBS-112). Any new walk closes a
    # currently-open notice panel — clicking elsewhere mid-read IS the
    # dismiss. A click on a placement tagged `noticeboard_content` with
    # content posted arms a pending-read flag; the npc_arrived handler
    # opens the panel when the PC lands at the loiter slot. The pending
    # flag is repopulated even when re-clicking the same board so a
    # walk-back-to-the-same-board still re-opens the panel.
    if notice_panel_layer != null and notice_panel_layer.has_method("close"):
        notice_panel_layer.close()
    if hit_id != "" and _is_readable_noticeboard(hit_id):
        _pending_notice_object_id = hit_id
        _pc_move_purpose = "noticeboard"
    elif hit_id != "" and _is_outhouse(hit_id):
        # Walk-then-go-in (LLM-806): the arrival posts /pc/outhouse.
        _pending_notice_object_id = ""
        _pending_outhouse_id = hit_id
        _pc_move_purpose = "outhouse"
    else:
        _pending_notice_object_id = ""
        _pc_move_purpose = ""

    if hit_id != "":
        # Building/object click. has_interior (ZBBS-WORK-351) discriminates a
        # placement that has a Structure row — a building, or a legacy-shelled
        # prop like a noticeboard — from a bare placement (well, lamp, gather
        # pile). A building's id is a valid structure_id for structure_enter
        # (walk inside, today's behavior); a bare prop has no interior, so we
        # walk to its loiter slot via object_visit. The engine does NOT fall
        # through structure_enter → object_visit; misdispatching on a bare
        # object 404s, so the client must pick the right kind here.
        if bool(hit.get("has_interior", false)):
            move_target = hit_id
            payload = JSON.stringify({
                "destination": {"kind": "structure_enter", "structure_id": hit_id},
            })
        else:
            payload = JSON.stringify({
                "destination": {"kind": "object_visit", "object_id": hit_id},
            })
    else:
        # Empty-ground click → walk to that tile.
        var world_pos: Vector2 = world.get_viewport().get_canvas_transform().affine_inverse() * screen_pos
        var tile: Vector2i = VillageApi.world_to_tile(world_pos)
        if world.is_dark(world_pos):
            _pc_move_purpose = "dark"
        payload = JSON.stringify({
            "destination": {"kind": "position", "position": {"x": tile.x, "y": tile.y}},
        })
    var err := _pc_http_move.request(Auth.api_base + "/api/village/pc/move",
        headers, HTTPClient.METHOD_POST, payload)
    if err == OK:
        # Sent: this is now the one move in flight (a click while another is in
        # flight never sends — ERR_BUSY — so it must not touch the answer's
        # target or the pending knock of the walk still under way). A new walk
        # drops any knock still pending from the last one.
        _pc_move_target = move_target
        _pending_knock = false
        _pending_knock_structure_id = ""
        _pending_look_id = look_id
        _look_walk_taken = false
    if err != OK:
        # Local request failure — never reached the server. Clear the
        # pending notice flag and the purpose discriminator so a later
        # unrelated arrival or completion can't act on this aborted walk.
        _pending_notice_object_id = ""
        _pending_outhouse_id = ""
        _pc_move_purpose = ""
        push_warning("PC move request failed: %s" % err)

## The one reused move request, made on first use: its answer clears the
## walk's side effects on a refusal and arms the walk-then-knock state.
func _ensure_pc_http_move() -> void:
    if _pc_http_move == null:
        _pc_http_move = HTTPRequest.new()
        _pc_http_move.accept_gzip = false
        add_child(_pc_http_move)
        _pc_http_move.request_completed.connect(func(_r, c, _h, b):
            Auth.check_response(c)
            # A walk-out that waited for this answer goes next (LLM-787).
            call_deferred("_send_queued_leave")
            if c < 200 or c >= 300:
                # Of a place in the dark nobody hears what stands there (LLM-1693).
                if _pc_move_purpose == "dark" and c == 422:
                    Toast.notice("You cannot see a way there.")
                else:
                    _tell_refused_walk(b)
                # Server rejected the move. Roll back any side-effects
                # the in-flight click set up — today the only one is the
                # ZBBS-112 pending-notice flag. Without this, a 4xx/5xx
                # leaves the flag armed and the next unrelated PC arrival
                # opens the panel for a stale board.
                if _pc_move_purpose == "noticeboard":
                    _pending_notice_object_id = ""
                # A refused walk-out leaves them inside: the room comes back.
                if _pc_move_purpose == "leave":
                    _reopen_room(_leave_sid)
                # A refused walk to a cow (LLM-797) — most often because she has
                # ambled up beside the player already — tries the feed where the
                # player stands; the engine says if she is out of reach.
                if _pc_move_purpose == "feed" and _pending_feed_animal_id != "":
                    var animal_id := _pending_feed_animal_id
                    _pending_feed_animal_id = ""
                    _post_pc_feed(animal_id)
                # The same for an outhouse (LLM-806): a refused walk most often
                # means the player is at its door already.
                if _pc_move_purpose == "outhouse" and _pending_outhouse_id != "":
                    var outhouse_id := _pending_outhouse_id
                    _pending_outhouse_id = ""
                    _post_pc_outhouse(outhouse_id)
                _pending_look_id = ""
                _pc_move_purpose = ""
                return
            _look_walk_taken = true
            _pc_move_purpose = ""
            # Knock outcome (ZBBS-101 / ZBBS-HOME-445): the server resolved
            # the structure click as a knock. The service huddle forms on
            # ARRIVAL at the loiter slot (server-side), so all this handler
            # does is arm the walk-then-knock flag — the PC's own
            # npc_arrived refreshes the talk panel and auto-opens it once
            # huddle_members populates. An unanswered knock is told on
            # arrival, after the knock (a private knock_unanswered
            # room_event, LLM-784), not here.
            # Response ordering note: _pc_http_move is a single reused
            # HTTPRequest with at most one request in flight (a click
            # during an in-flight move gets ERR_BUSY below and never
            # sends), so responses cannot arrive out of order — a
            # knocked=false response here is always the NEWEST accepted
            # move and rightly clears a prior knock (the server
            # superseded that walk's MoveIntent, killing its Knock stamp).
            var parsed = JSON.parse_string(b.get_string_from_utf8())
            if parsed is Dictionary:
                _pending_knock = bool(parsed.get("knocked", false))
                _pending_knock_structure_id = _pc_move_target if _pending_knock else ""
                # Already standing at that door (a click on the house from its
                # doorstep): the zero-length walk's arrival may have beaten this
                # answer, so ask now rather than wait for it.
                _open_door_if_there()
        )

## A walk that the engine refused in words for the player (LLM-1628): beyond the edge
## of the map there are only woods, or a road that nobody gets through. Such an answer
## has a `code`; without one the text is for us, and the player sees nothing, as ever.
func _tell_refused_walk(body: PackedByteArray) -> void:
    # Not parse_string: that logs an error for an answer that is no JSON.
    var json := JSON.new()
    if json.parse(body.get_string_from_utf8()) != OK or not json.data is Dictionary:
        return
    var code = json.data.get("code")
    if code is String and code != "":
        Toast.notice(str(json.data.get("error", "")))

## Where closing a room's window walks the player (LLM-787): the building's
## loiter pin, just outside its door, in tiles —
## NO_TILE for a stall (no inside to leave) or a building not on the map.
func _walk_out_tile(sid: String, stall: bool) -> Vector2i:
    if stall or sid == "" or world == null:
        return NO_TILE
    var house = world.placed_objects.get(sid, null)
    if house == null or not is_instance_valid(house):
        return NO_TILE
    return StallScenes.pin_tile(house)

## The player leaves a room by its front door (LLM-1226; LLM-787 left by the
## window's ×) or a tap outside its window (LLM-1392): walk out the door to
## just outside it (the building's loiter pin), as a click on the ground there
## would. A stall has no inside: closing its window walks nowhere.
func _on_interior_dismissed(sid: String, stall: bool) -> void:
    var tile := _walk_out_tile(sid, stall)
    if tile == NO_TILE:
        return
    _ensure_pc_http_move()
    var err := _pc_http_move.request(Auth.api_base + "/api/village/pc/move", Auth.auth_headers(), HTTPClient.METHOD_POST,
        JSON.stringify({"destination": {"kind": "position", "position": {"x": tile.x, "y": tile.y}}}))
    _leave_sent(sid, err)

## What became of a walk-out request (LLM-787). Sent: it is the move in flight
## (purpose "leave", so a refusal reopens the room). Another move still in
## flight (ERR_BUSY): wait, and send it when that one answers
## (_send_queued_leave). Any other failure: the player is still inside, so the
## room comes back rather than leaving them in with nothing showing.
func _leave_sent(sid: String, err: int) -> void:
    if err == OK:
        _pending_notice_object_id = ""
        _pc_move_purpose = "leave"
        _leave_sid = sid
        _pc_move_target = ""
        _pending_knock = false
        _pending_knock_structure_id = ""
    elif err == ERR_BUSY:
        _queued_leave_sid = sid
    else:
        push_warning("walk out of %s failed to send: %s" % [sid, err])
        _reopen_room(sid)

## Send a walk-out that waited for the move in flight to answer.
func _send_queued_leave() -> void:
    var sid := _queued_leave_sid
    _queued_leave_sid = ""
    if sid != "":
        _on_interior_dismissed(sid, false)

## The room window again for a player still inside `sid` (their walk-out did
## not happen). Nothing when they are no longer there.
func _reopen_room(sid: String) -> void:
    if sid != "" and interior_panel_layer != null and _local_pc_place() == sid:
        interior_panel_layer.open(sid)

## The arrival thought's repair offer (LLM-793): the panel opens only when the
## arrival's own walk (walked_to, from the engine) was to that work. Work found
## near somewhere else the player went (a crate by the stall they came to buy
## at) stays a floating thought; a click on it opens the panel through the probe.
func _on_repair_offered(o: Dictionary, walked_to: String) -> void:
    if RepairPanelScript.click_matches_offer(world, walked_to, o):
        repair_panel_layer.show_offer(o)

## Open the door popup for the pending knock when the character stands at that
## house's door (LLM-785) — called on their arrival and when the move's answer
## arms the knock, whichever comes last.
func _open_door_if_there() -> void:
    if not _pending_knock or _pending_knock_structure_id == "" or door_panel_layer == null or _pc_actor_id == "":
        return
    var sid := _pending_knock_structure_id
    if not DoorPanelScript.at_door(world.placed_npcs.get(_pc_actor_id, null), world.placed_objects.get(sid, null)):
        return
    _pending_knock = false
    _pending_knock_structure_id = ""
    door_panel_layer.open(sid, _place_title(sid))

## The player's own camp fire at screen_pos, when it is out (LLM-798) — the
## only click that offers the fire game; "" for anything else.
func _own_fire_out_at(screen_pos: Vector2) -> String:
    if world == null or talk_panel_layer == null or not ("pc_camp" in talk_panel_layer):
        return ""
    var fid := str(talk_panel_layer.pc_camp.get("fire_id", ""))
    if fid == "" or str(world.find_object_at(screen_pos).get("id", "")) != fid:
        return ""
    var node = world.placed_objects.get(fid, null)
    if node == null or not is_instance_valid(node) or not Camp.fire_out(str(node.get_meta("current_state", ""))):
        return ""
    return fid

## Whether the character stands near enough fid to light it (Camp.near_fire).
func _near_own_fire(fid: String) -> bool:
    var pc = world.placed_npcs.get(_pc_actor_id, null) if world != null else null
    var node = world.placed_objects.get(fid, null) if world != null else null
    if pc == null or node == null or not is_instance_valid(pc) or not is_instance_valid(node):
        return false
    var fire_tile := Vector2i(int(floor(node.position.x / StallScenes.TILE)), int(floor(node.position.y / StallScenes.TILE)))
    return Camp.near_fire(StallScenes.standing_tile(pc), fire_tile)

## Open the fire window for the fire the player walked to (LLM-798), once they
## stand near it and it is still out.
func _open_fire_if_there() -> void:
    if _pending_fire_id == "" or fire_panel_layer == null or not _near_own_fire(_pending_fire_id):
        return
    var fid := _pending_fire_id
    _pending_fire_id = ""
    var node = world.placed_objects.get(fid, null)
    if node != null and Camp.fire_out(str(node.get_meta("current_state", ""))):
        fire_panel_layer.open(fid)

## Whether the character stands near enough a thing to look at it (LookSpots.near).
func _near_look(id: String) -> bool:
    var pc = world.placed_npcs.get(_pc_actor_id, null) if world != null else null
    var node = world.placed_objects.get(id, null) if world != null else null
    if pc == null or node == null or not is_instance_valid(pc) or not is_instance_valid(node):
        return false
    return LookSpots.near(pc, node)

## Open the thing the player walked to (LLM-1563), once they stand near it.
func _open_look_if_there() -> void:
    if _pending_look_id == "":
        return
    if _near_look(_pending_look_id):
        var id := _pending_look_id
        _pending_look_id = ""
        _look_at(id)
    elif _look_walk_taken:
        # That walk ended somewhere else: a later one is not to open it.
        _pending_look_id = ""

## The player does something else: neither a walk to a thing nor an answer about one
## that is still on its way opens the window.
func _forget_look() -> void:
    _pending_look_id = ""
    if _pc_http_look != null:
        _pc_http_look.cancel_request()

## The thing to look at closely that a press means, or "". Right on it, always.
## Only near it, a door, a notice board or a named place under the press comes
## first; grass and trees do not. (A villager under it is taken before, in _input.)
func _look_meant(screen_pos: Vector2) -> String:
    var right_on: String = world.look_object_at(screen_pos, true)
    if right_on != "":
        return right_on
    var id: String = world.look_object_at(screen_pos)
    if id == "":
        return ""
    var other: String = str(world.find_object_at(screen_pos).get("id", ""))
    if other == "" or other == id:
        return id
    var node: Node2D = world.placed_objects[other]
    if bool(node.get_meta("has_interior", false)) or str(node.get_meta("display_name", "")) != "" \
            or _is_readable_noticeboard(other) or _is_outhouse(other):
        return ""
    return id

## The thing that was pressed, seen from near: the watch hut, a road sign or something with a
## look.
func _look_at(id: String) -> void:
    if LookSpots.is_watch_hut(world.placed_objects[id]):
        _ask_to_watch(id)
        return
    if world.sign_words(id) != "":
        _read_sign(id)
    else:
        _open_look(id)

## Ask the player at a watch hut to climb up and keep watch (LLM-1623). As for a look, nothing
## opens over another window.
func _ask_to_watch(id: String) -> void:
    if camera != null and camera.modal_open:
        return
    # On a phone there is no game. The story step is not to stop a player there, so they keep
    # that one watch without it.
    if not NightWatchPanelScript.playable() and not _first_watch:
        Toast.notice(NightWatchPanelScript.TOO_SMALL)
        return
    var owner := str(world.placed_objects[id].get_meta("owner", ""))
    watch_request_layer.open(id, str(world.actor_names.get(owner, "")), night_watch_layer != null and night_watch_layer.is_waiting())

## Tell the engine what the player does in the watch hut: play, over or down. One at a time and
## in their order. sheaves goes with over: how many are left, -1 for a watch without the game.
func _post_watch_hut(hut: String, moment: String, sheaves := -1) -> void:
    if hut == "":
        return
    _watch_hut_next.append([hut, moment, sheaves, 0])
    _send_watch_hut()

func _send_watch_hut() -> void:
    if _watch_hut_asked != "" or _watch_hut_next.is_empty():
        return
    if not Auth.is_authenticated():
        _watch_hut_next = []
        return
    if _pc_http_watch_hut == null:
        _pc_http_watch_hut = HTTPRequest.new()
        _pc_http_watch_hut.accept_gzip = false
        _pc_http_watch_hut.timeout = 15.0
        add_child(_pc_http_watch_hut)
        _pc_http_watch_hut.request_completed.connect(_on_watch_hut_answer)
    _watch_hut_sent = _watch_hut_next.pop_front()
    _watch_hut_asked = _watch_hut_sent[1]
    var says := {"object_id": _watch_hut_sent[0], "moment": _watch_hut_asked}
    if _watch_hut_sent[2] >= 0:
        says["sheaves"] = _watch_hut_sent[2]
    if _pc_http_watch_hut.request(Auth.api_base + "/api/village/pc/watch-hut", Auth.auth_headers(),
            HTTPClient.METHOD_POST, JSON.stringify(says)) != OK:
        _on_watch_hut_answer(HTTPRequest.RESULT_CANT_CONNECT, 0, PackedStringArray(), PackedByteArray())

func _on_watch_hut_answer(_r: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    Auth.check_response(code)
    var asked := _watch_hut_asked
    _watch_hut_asked = ""
    var is_up: bool = world.watch_hut.hut_of(_pc_actor_id) != ""
    if asked == "play" and code >= 400 and not is_up:
        # Somebody else is up there, or the player is not at the ladder: no game, and nothing
        # more to say of it.
        var parsed = JSON.parse_string(body.get_string_from_utf8())
        var why := str(parsed.get("error", "")) if parsed is Dictionary else ""
        Toast.warning(why if why != "" else "You cannot climb up just now.")
        _watch_hut_next = []
        _close_night_watch()
    elif asked == "play" and code < 200 and not is_up:
        # No answer. If it got there after all, the engine's word brings the player up.
        if not night_watch_layer.visible:
            Toast.warning("Could not reach the village just now — try again.")
    if asked == "over" and code == 200:
        _tell_watch_outcome(JSON.parse_string(body.get_string_from_utf8()))
    var lost := code < 200 or code >= 500
    if asked == "over" and lost and _watch_hut_sent[3] < WATCH_OVER_TRIES:
        # The pay hangs on it: it goes again before whatever waits behind it. The engine
        # answers the same when it knew already.
        _watch_hut_sent[3] += 1
        _watch_hut_next.push_front(_watch_hut_sent)
        get_tree().create_timer(watch_hut_again).timeout.connect(_send_watch_hut)
        return
    if asked == "play" and lost and _watch_hut_next.is_empty():
        get_tree().create_timer(watch_hut_again).timeout.connect(_make_up_for_a_lost_answer)
    _send_watch_hut()

## What the watch has brought: on the card at its end, or over the village for a player who has
## closed that already.
func _tell_watch_outcome(answer: Variant) -> void:
    var words := str(answer.get("words", "")) if answer is Dictionary else ""
    if words == "":
        return
    if not night_watch_layer.tell_outcome(words):
        Toast.notice(words.replace("\n", " "))
    if int(answer.get("coins", 0)) > 0 and talk_panel_layer != null and talk_panel_layer.has_method("_refresh_state"):
        talk_panel_layer._refresh_state()     # the purse

## An open game has its place in the hut. The word of it may have been lost on the way.
func _make_up_for_a_lost_answer() -> void:
    if _my_watch_hut == "" or _watch_hut_asked != "" or not night_watch_layer.visible:
        return
    _settle_watch_hut()

## Put the game away for somebody who is not up there: the engine is not told.
func _close_night_watch() -> void:
    _my_watch_hut = ""
    subgame_window.close()
    night_watch_layer.close()

## The engine and this page can differ on who is up in the hut, after either was started anew:
## a game that goes on takes its place again, and somebody with no game climbs down.
func _settle_watch_hut() -> void:
    if world == null or _pc_actor_id == "" or not _world_ready_fired:
        return
    var hut: String = world.watch_hut.hut_of(_pc_actor_id)
    if hut == _my_watch_hut or world.watch_hut.is_busy(_pc_actor_id):
        return
    if _my_watch_hut != "" and night_watch_layer.is_on():
        _post_watch_hut(_my_watch_hut, "play")
    elif _my_watch_hut != "":
        _close_night_watch()     # their watch is over, and so is their time up there
    else:
        _post_watch_hut(hut, "down")

## The player's character has reached the platform: the game begins.
func _on_hut_climbed(who_id: String) -> void:
    if who_id == _pc_actor_id and _pc_actor_id != "":
        _my_watch_hut = world.watch_hut.hut_of(who_id)
        if not NightWatchPanelScript.playable():
            Toast.notice(NO_ROOM_FOR_IT)
            _post_watch_hut(_my_watch_hut, "over")
            _post_watch_hut(_my_watch_hut, "down")
            return
        subgame_window.bring("night-watch", "The Night Watch", night_watch_layer.open)

## The player's character is no longer up there. Their game closes; a watch that goes on waits.
func _on_hut_left(who_id: String, fell: bool) -> void:
    if who_id != _pc_actor_id or _pc_actor_id == "":
        return
    _close_night_watch()
    if fell:
        Toast.notice("You sat up there so long that you nodded off and fell out of the watch hut.")

## Read a road sign (LLM-1628): its words are in the object list already. As for a
## look, nothing opens over another window.
func _read_sign(id: String) -> void:
    if camera != null and camera.modal_open:
        return
    if look_panel_layer.open_look(ROAD_SIGN_PICTURE, world.sign_words(id)):
        _read_sign_id = id

## Whatever opens in the window takes the place of a sign; _read_sign says so again
## after it has opened one.
func _on_look_opened() -> void:
    _set_modal_blocker("look", true)
    _read_sign_id = ""

func _on_look_closed() -> void:
    _set_modal_blocker("look", false)
    _read_sign_id = ""

## The sign that the player reads says something else now, or is a sign no more. Also
## asked when the village was loaded again: a frame may have been missed.
func _on_object_sign_changed(id: String) -> void:
    if id == "" or id != _read_sign_id:
        return
    var words: String = world.sign_words(id)
    if words == "":
        look_panel_layer.close()
    else:
        look_panel_layer.change_words(words)

## Look closely at a thing: the engine gives its picture and its words to a player
## who stands beside it, and the window shows them. An answer that comes when another
## window is open is dropped.
func _open_look(id: String) -> void:
    if _pc_http_look == null:
        _pc_http_look = HTTPRequest.new()
        _pc_http_look.accept_gzip = false
        _pc_http_look.timeout = 15.0
        add_child(_pc_http_look)
        _pc_http_look.request_completed.connect(func(_r: int, code: int, _h: PackedStringArray, body: PackedByteArray):
            Auth.check_response(code)
            if camera != null and camera.modal_open:
                return
            var parsed = JSON.parse_string(body.get_string_from_utf8())
            if code >= 200 and code < 300 and parsed is Dictionary \
                    and look_panel_layer.open_look(str(parsed.get("picture", "")), str(parsed.get("text", ""))):
                return
            Toast.notice("You cannot make it out just now."))
    _pc_http_look.cancel_request()
    if _pc_http_look.request(Auth.api_base + "/api/village/pc/look?object_id=" + id.uri_encode(), Auth.auth_headers(false)) != OK:
        Toast.notice("You cannot make it out just now.")

## A placed building's name, for the door popup's title ("" when unknown).
func _place_title(sid: String) -> String:
    var node = world.placed_objects.get(sid, null) if world != null else null
    if node == null or not is_instance_valid(node):
        return ""
    return str(node.get_meta("display_name", ""))

## The door popup's Knock (LLM-785): the knock sounds at once, and the engine
## knocks (POST pc/knock). Answered → the doorway conversation: refresh the
## talk panel and open it. Unanswered → the engine's private knock_unanswered
## line says so, and the popup comes back with Leave a note (LLM-19,
## _on_knock_response). A refused knock (walked off meanwhile) only logs.
func _on_door_knocked(sid: String) -> void:
    var sound := get_node_or_null("/root/Sound")
    if sound != null:
        sound.play("knock")
    if _pc_http_knock == null:
        _pc_http_knock = HTTPRequest.new()
        _pc_http_knock.accept_gzip = false
        add_child(_pc_http_knock)
        _pc_http_knock.request_completed.connect(_on_knock_response)
    _pc_http_knock.cancel_request()
    _knock_structure_id = sid
    _knock_msec = Time.get_ticks_msec()
    _knock_seq += 1
    var err := _pc_http_knock.request(Auth.api_base + "/api/village/pc/knock",
        Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify({"structure_id": sid}))
    if err != OK:
        push_warning("knock request failed: %s" % err)
    elif world != null:
        # Only a knock actually sent times its "No one answers" line.
        world.knocked_at[sid] = _knock_msec

func _on_knock_response(_r: int, code: int, _h: PackedStringArray, body: PackedByteArray) -> void:
    Auth.check_response(code)
    if code < 200 or code >= 300:
        push_warning("knock refused (%d): %s" % [code, body.get_string_from_utf8()])
        return
    var parsed = JSON.parse_string(body.get_string_from_utf8())
    if parsed is Dictionary and bool(parsed.get("answered", false)) and talk_panel_layer != null:
        if talk_panel_layer.has_method("_refresh_state"):
            talk_panel_layer._refresh_state()
        if talk_panel_layer.has_method("force_open_after_refresh"):
            talk_panel_layer.force_open_after_refresh()
        return
    # Nobody came (LLM-19): the popup comes back with Leave a note, for the
    # people of the house the engine named, and what the player needs to write
    # one (LLM-799) — once the knock has sounded and nobody came (LLM-805), and
    # only for the latest knock, with the player still at that door.
    var note_for = parsed.get("note_for", []) if parsed is Dictionary else []
    var note_lack := str(parsed.get("note_lack", "")) if parsed is Dictionary else ""
    if not (note_for is Array) or note_for.is_empty() or _knock_structure_id == "":
        return
    var sid := _knock_structure_id
    var seq := _knock_seq
    var wait := DoorPanelScript.answer_wait_left(_knock_msec, Time.get_ticks_msec())
    if wait > 0.0:
        await get_tree().create_timer(wait).timeout
    if seq != _knock_seq or door_panel_layer == null or world == null:
        return
    if not DoorPanelScript.player_at_door(world.placed_npcs, world.placed_objects, _pc_actor_id, sid):
        return
    door_panel_layer.open_unanswered(sid, _place_title(sid), note_for, note_lack)

## Leave a note (LLM-19): open the note window for the house.
func _on_door_note_requested(sid: String, title: String, recipients: Array) -> void:
    if note_panel_layer != null:
        note_panel_layer.open(sid, title, recipients)

## The note window's Pin: POST pc/leave-note. The engine's private note_left
## line confirms it; a refusal comes back to the window. Each submission has its
## own request, its callback bound to the window opening it came from, so a slow
## answer can never land on a later note (take_answer drops it).
func _on_note_pinned(sid: String, recipient_id: String, text: String) -> void:
    if note_panel_layer == null:
        return
    var sent_session: int = note_panel_layer.session
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r: int, code: int, _h: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        Auth.check_response(code)
        if note_panel_layer != null:
            note_panel_layer.take_answer(sent_session, code, body.get_string_from_utf8()))
    var err := http.request(Auth.api_base + "/api/village/pc/leave-note",
        Auth.auth_headers(), HTTPClient.METHOD_POST,
        JSON.stringify({"structure_id": sid, "recipient_id": recipient_id, "text": text}))
    if err != OK:
        http.queue_free()
        note_panel_layer.show_error("The note could not be sent.")

## The player's story moved, or /pc/me told it again (LLM-893).
func _on_story(story: Dictionary) -> void:
    if top_bar != null:
        top_bar.menu.set_story(story)
    if story_panel_layer != null:
        story_panel_layer.set_story(story)
    var mission = story.get("mission")
    _first_watch = mission is Dictionary and str(mission.get("id", "")) == FIRST_WATCH_MISSION
    if night_watch_layer != null:
        night_watch_layer.watch_name = "first" if _first_watch else "short"


## "For your attention" (LLM-1642). Modal tier, and over the editor too.
func _build_attention() -> void:
    attention = Node.new()
    attention.name = "Attention"
    attention.set_script(AttentionScript)
    attention.asleep = func() -> bool: return _pc_sleeping_until != ""
    add_child(attention)
    attention_panel_layer = CanvasLayer.new()
    attention_panel_layer.name = "AttentionPanelLayer"
    attention_panel_layer.set_script(AttentionPanelScript)
    attention_panel_layer.attention = attention
    attention_panel_layer.on_screen = _window_on_screen.bind("attention")
    add_child(attention_panel_layer)
    attention_panel_layer.opened.connect(func():
        _set_modal_blocker("attention", true)
        editor.popup_open = true)
    attention_panel_layer.closed.connect(func():
        _set_modal_blocker("attention", false)
        editor.popup_open = false)
    attention_panel_layer.place_pressed.connect(_on_attention_place)
    attention.changed.connect(func():
        top_bar.name_turns.set_kinds(attention.new_kinds())
        top_bar.menu.set_attention(attention.known, attention.waiting()))
    top_bar.name_turns.pressed.connect(_open_attention)
    top_bar.menu.attention_pressed.connect(_open_attention)
    talk_panel_layer.attention_told.connect(attention.told)


func _open_attention() -> void:
    if not _another_window_than("attention"):
        attention_panel_layer.open()


## The village's coordinator (LLM-1638), for the admins of the village. The line about
## villages that ask to join, in "For your attention", opens it too.
func _build_coordinator() -> void:
    coordinator = Node.new()
    coordinator.name = "Coordinator"
    coordinator.set_script(CoordinatorScript)
    add_child(coordinator)
    coordinator_panel_layer = CanvasLayer.new()
    coordinator_panel_layer.name = "CoordinatorPanelLayer"
    coordinator_panel_layer.set_script(CoordinatorPanelScript)
    coordinator_panel_layer.coordinator = coordinator
    coordinator_panel_layer.on_screen = _window_on_screen.bind("coordinator")
    add_child(coordinator_panel_layer)
    coordinator_panel_layer.opened.connect(func():
        _set_modal_blocker("coordinator", true)
        editor.popup_open = true)
    coordinator_panel_layer.closed.connect(func():
        _set_modal_blocker("coordinator", false)
        editor.popup_open = false)
    coordinator_panel_layer.back_to_attention.connect(_open_attention)
    attention_panel_layer.requests_pressed.connect(func():
        attention_panel_layer.close()
        coordinator_panel_layer.open_requests())
    coordinator.changed.connect(func():
        top_bar.menu.set_coordinator(coordinator.admin, coordinator.unread()))
    coordinator.answered.connect(func(message: String):
        if not coordinator_panel_layer.is_open():
            Toast.notice(message))
    # He can have closed the window meanwhile, or gone on to another village in it.
    coordinator.refused.connect(func():
        if not coordinator_panel_layer.shows_problem():
            Toast.notice(coordinator.whole_problem()))
    top_bar.menu.coordinator_pressed.connect(func():
        if not _another_window_than("coordinator"):
            coordinator_panel_layer.open())


func _another_window_than(blocker_name: String) -> bool:
    return _modal_blockers.keys().any(func(b): return not (b in ["interior", blocker_name]))


## Whether the player can see this window of ours: not in a hidden browser tab, under
## another window, or behind the cover that asks to turn the device.
func _window_on_screen(blocker_name: String) -> bool:
    if _another_window_than(blocker_name):
        return false
    if OrientationGuard._covering:
        return false
    return not (OS.has_feature("web") and bool(JavaScriptBridge.eval("document.hidden", true)))


## A line that leads to a place in the village. As on the map: from a room nobody
## sees the village, so the list stays open.
func _on_attention_place(tile: Vector2i) -> void:
    if interior_panel_layer != null and interior_panel_layer.is_open():
        Toast.notice("You cannot see that from in here.")
        return
    attention_panel_layer.close()
    camera.go_and_stay(VillageApi.tile_to_world(tile.x, tile.y))


## The windows that are open, by name, for the record of a slowdown (LLM-1630).
func _open_windows() -> String:
    var names: Array = _modal_blockers.keys().filter(func(b): return not (b in ["interior", "world_loading"]))
    if interior_panel_layer != null and interior_panel_layer.is_open():
        names.append("room")
    if talk_panel_layer != null and talk_panel_layer.talk_sheet.is_visible_in_tree():
        names.append("talk")
    if top_bar != null and top_bar.menu.visible:
        names.append("menu")
    if inventory_panel_layer != null and inventory_panel_layer.get_child(0).visible:
        names.append("pack")
    if editor != null and editor.active:
        names.append("editor")
    return ", ".join(names)


## What keeps a story popup from opening by itself: another window (a room is
## not one: people live in there), the menu or the pack open, a player asleep, at
## work in the editor, or writing.
func _story_must_wait() -> bool:
    if _modal_blockers.keys().any(func(b): return b != "interior"):
        return true
    if _pc_sleeping_until != "" or (editor != null and editor.active):
        return true
    if top_bar != null and top_bar.menu.visible:
        return true
    if inventory_panel_layer != null and inventory_panel_layer.get_child(0).visible:
        return true
    return talk_panel_layer != null and talk_panel_layer.is_writing()


## The player closed a story popup: tell the engine, so it does not come again.
## A failure is told to the popup, which sends the key again at the next /pc/me.
func _on_story_seen(key: String) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    # Without an end the key would wait for good and never be sent again.
    http.timeout = 15.0
    add_child(http)
    http.request_completed.connect(func(_r: int, code: int, _h: PackedStringArray, _body: PackedByteArray):
        http.queue_free()
        Auth.check_response(code)
        if story_panel_layer != null:
            story_panel_layer.seen_answer(key, code >= 200 and code < 300))
    var err := http.request(Auth.api_base + "/api/village/pc/story/seen",
        Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify({"key": key}))
    if err != OK:
        http.queue_free()
        story_panel_layer.seen_answer(key, false)


## A Your Pack button (LLM-800): POST /pc/item/use. The answer carries the pack
## as it now stands and the panel redraws from it; /pc/me is refreshed too so the
## talk panel's copy catches up. A refusal's line goes under the list.
func _on_item_action_requested(item_kind: String, action: String, panel: Control) -> void:
    if action == "open":
        # A map of this village (LLM-1646), the only good with this button. Nothing for the
        # engine to do. It gives the map itself only to who has one now.
        panel.action_finished()
        panel.close()
        village_map_layer.open()
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r: int, code: int, _h: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        Auth.check_response(code)
        var parsed = JSON.parse_string(body.get_string_from_utf8())
        if code >= 200 and code < 300 and parsed is Dictionary and parsed.get("inventory") is Array:
            panel.action_finished(parsed["inventory"], talk_panel_layer.me_sent_seq if talk_panel_layer != null else -1)
        else:
            var message := str(parsed.get("error", "")) if parsed is Dictionary else ""
            # A refusal pops up as a notice, not inside the pack (LLM-798).
            Toast.notice(message if message != "" else "That did not work.")
            panel.action_finished()
        if talk_panel_layer != null:
            talk_panel_layer._refresh_state())
    var err := http.request(Auth.api_base + "/api/village/pc/item/use",
        Auth.auth_headers(), HTTPClient.METHOD_POST,
        JSON.stringify({"item_kind": item_kind, "action": action}))
    if err != OK:
        http.queue_free()
        Toast.notice("That did not work.")
        panel.action_finished()

## Modal blocker helper — flips camera.modal_open based on the OR of
## currently-open modals. Every modal (asset popup, sprite
## picker, talk panel pay modal, notice panel) calls this on open and
## close so concurrent modals (e.g. talk pay modal + notice panel)
## don't release the world-input lock for each other. World input
## stays locked while any blocker is registered.
## Open the interior window when the player's character has just gone into a
## building with a room (LLM-750) or stopped at a market stall's counter
## (LLM-753), close it when they leave. Runs on every metadata change of the
## PC's container (an inside flip among them), on the character's arrivals
## and walk starts, and on /pc/me; acts only when the place changed, so the ✕
## sticks.
func _sync_interior() -> void:
    if interior_panel_layer == null or world == null:
        return
    var sid := _local_pc_place()
    var in_room := _local_pc_room(sid)
    # Before the same-structure return: a reconnect can bring a new actor id
    # while the character is still in the same room.
    interior_panel_layer.pc_actor_id = _pc_actor_id
    # A stall that shuts while the character stands at its counter keeps its
    # window until the keeper is out of the door (LLM-1179); walking away from
    # it closes it at once.
    var still_there: bool = sid == "" and interior_panel_layer.structure_id == _local_pc_counter()
    if sid == _interior_structure_id and in_room == _interior_room:
        if interior_panel_layer.is_shutting() and not still_there:
            interior_panel_layer.close()
        return
    _interior_structure_id = sid
    _interior_room = in_room
    if world.get("frame_rate") != null:
        world.frame_rate.slowdown.happened("entering a room" if sid != "" else "leaving a room")
    if sid != "":
        interior_panel_layer.open(sid, in_room)
    elif still_there:
        interior_panel_layer.close_when_out()
    else:
        interior_panel_layer.close()

## A stall opening or shutting at the player's counter opens or closes its
## window (LLM-885); any other object's change leaves the window as it is.
func _on_event_object_state_changed(_obj_id: String) -> void:
    _sync_interior()

## A building's wear changed (LLM-1263): the room open in it is drawn in its
## new condition.
func _on_event_object_condition_changed(obj_id: String) -> void:
    if interior_panel_layer != null:
        interior_panel_layer.on_condition_changed(obj_id)

## The room of `sid` the character is in, for the window (LLM-801): their
## `room` meta when that room has a plan to draw it — the Inn's hall, their
## guest room — else "" (the common room; asleep in a room with no plan,
## they are not drawn in it).
func _local_pc_room(sid: String) -> String:
    if sid == "" or _pc_actor_id == "" or not world.placed_npcs.has(_pc_actor_id):
        return ""
    var in_room := str((world.placed_npcs[_pc_actor_id] as Node2D).get_meta("room", ""))
    if in_room == "" or Catalog.room_plan(sid, in_room).is_empty():
        return ""
    return in_room

## Where the interior window belongs: the building the character is inside
## when it has a room, else the stall whose counter they stand at while it is
## open, else "".
func _local_pc_place() -> String:
    var inside_sid := _local_pc_inside_structure_id()
    if InteriorRooms.has_room(inside_sid, Catalog.rooms.get(inside_sid, {})):
        return inside_sid
    if inside_sid != "" or _pc_actor_id == "" or not world.placed_npcs.has(_pc_actor_id):
        return ""
    var stall := _local_pc_counter()
    if stall != "" and StallScenes.shut(Catalog.assets, world.placed_objects[stall]):
        return ""
    return stall

## The stall whose counter the character stands at, open or shut, or "".
func _local_pc_counter() -> String:
    if _pc_actor_id == "" or not world.placed_npcs.has(_pc_actor_id):
        return ""
    return StallScenes.stall_at(world, Catalog.assets, StallScenes.standing_tile(world.placed_npcs[_pc_actor_id]))

## A click on a person in the room opens the talk panel (talk goes through
## the huddle; there is no per-person target). The room stays open behind it.
func _on_interior_person_clicked(_npc_id: String) -> void:
    if talk_panel_layer != null and talk_panel_layer.has_method("open"):
        talk_panel_layer.open()

## A tap on the room's floor or a free seat (LLM-768): ask the engine to walk
## the character there. Every viewer — this one too — sees the walk from the
## npc_room_square_changed frame; a refused step (taken, out of reach) just
## does not happen. A newer tap replaces one still on its way.
func _on_interior_floor_tapped(square: Vector2i) -> void:
    if not Auth.is_authenticated():
        return
    if _pc_move_inside_http == null:
        _pc_move_inside_http = HTTPRequest.new()
        add_child(_pc_move_inside_http)
        _pc_move_inside_http.request_completed.connect(func(_r, code, _h, body: PackedByteArray):
            if code >= 200 and code < 300:
                _on_walked_inside(JSON.parse_string(body.get_string_from_utf8()))
            if Auth.check_response(code) and (code < 200 or code >= 300):
                push_warning("/pc/move_inside non-2xx: code=%s" % code)
                # A walk to a door, the stairs or the bed that cannot happen:
                # they go through from where they are (LLM-1226).
                if interior_panel_layer != null:
                    interior_panel_layer.walk_refused())
    if _pc_dances():
        _dance_quiet_until = Time.get_ticks_msec() + DANCE_QUIET_MSEC
    _pc_move_inside_http.cancel_request()
    var err := _pc_move_inside_http.request(Auth.api_base + "/api/village/pc/move_inside",
        Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify({"square": [square.x, square.y]}))
    if err != OK:
        push_warning("/pc/move_inside request failed: %s" % err)

## The engine's answer to a walk: may_dance says that a villager could dance with the
## player where they are going (LLM-1355). The room window tells when they are there.
func _on_walked_inside(answer: Variant) -> void:
    if not answer is Dictionary or not bool(answer.get("may_dance", false)) or interior_panel_layer == null:
        return
    if Time.get_ticks_msec() >= _dance_quiet_until:
        interior_panel_layer.ask_dance_at(InteriorRooms.square_of(answer.get("square", null)))

func _pc_dances() -> bool:
    var me: Node2D = world.placed_npcs.get(_pc_actor_id, null)
    return me != null and InteriorRooms.DANCE_FACING.has(str(me.get_meta("room_chore", "")))

## Asked now, unless another window is open. No answer counts as a no.
func _on_dance_offered() -> void:
    if get_tree().get_nodes_in_group("modal_windows").any(func(window: CanvasLayer) -> bool: return window.visible):
        return
    _dance_quiet_until = Time.get_ticks_msec() + DANCE_QUIET_MSEC
    question_box.ask("Music is playing and people are dancing. Would you like to join?", "Dance", _on_dance_yes, "Not now")

func _on_dance_yes() -> void:
    _dance_quiet_until = 0
    if _pc_dance_http == null:
        _pc_dance_http = HTTPRequest.new()
        add_child(_pc_dance_http)
        _pc_dance_http.request_completed.connect(func(_r, code, _h, body: PackedByteArray):
            if Auth.check_response(code) and (code < 200 or code >= 300):
                var answer = JSON.parse_string(body.get_string_from_utf8())
                var said := str(answer.get("error", "")) if answer is Dictionary else ""
                Toast.warning(said.left(1).to_upper() + said.substr(1) + "." if said != "" else "You cannot dance just now."))
    _pc_dance_http.cancel_request()
    if _pc_dance_http.request(Auth.api_base + "/api/village/pc/dance", Auth.auth_headers(), HTTPClient.METHOD_POST, "{}") != OK:
        Toast.warning("You cannot dance just now.")

## A tap on a door or the stairs (LLM-801): ask the engine to take the
## character through. The window follows them from the
## npc_room_square_changed frame; a door that will not let them through
## answers 403 with its own line ("The rooms upstairs are for guests."), shown
## where they tapped.
func _on_interior_room_tapped(to: String) -> void:
    if not Auth.is_authenticated():
        return
    # The front door (LLM-1226): they have walked to it; now out of the
    # building to just outside it, as the room window's × did before rooms lost
    # it. The window closes as they leave (_sync_interior).
    if to == InteriorRooms.OUTSIDE:
        var sid := _local_pc_place()
        if sid != "":
            _on_interior_dismissed(sid, false)
        return
    if _pc_go_room_http == null:
        _pc_go_room_http = HTTPRequest.new()
        add_child(_pc_go_room_http)
        _pc_go_room_http.request_completed.connect(func(_r, code, _h, body: PackedByteArray):
            if not Auth.check_response(code) or (code >= 200 and code < 300):
                return
            var json = JSON.parse_string(body.get_string_from_utf8())
            if code == 403 and json is Dictionary and interior_panel_layer != null:
                interior_panel_layer.show_line(str(json.get("error", "")))
            else:
                push_warning("/pc/go_room non-2xx: code=%s" % code))
    _pc_go_room_http.cancel_request()
    var err := _pc_go_room_http.request(Auth.api_base + "/api/village/pc/go_room",
        Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify({"room": to}))
    if err != OK:
        push_warning("/pc/go_room request failed: %s" % err)

## What happened at the tray on the table in the store room (LLM-1702). The engine answers with
## what is said to it. Each has a request of its own: none may take back the one before, for a
## tale is told once.
func _at_the_tray(moment: String, begun: bool, answered: Callable) -> void:
    if not Auth.is_authenticated():
        return
    var http := HTTPRequest.new()
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, body: PackedByteArray):
        http.queue_free()
        if Auth.check_response(code) and code == 200:
            var json = JSON.parse_string(body.get_string_from_utf8())
            if json is Dictionary:
                answered.call(str(json.get("line", ""))))
    var err := http.request(Auth.api_base + "/api/village/pc/tray",
        Auth.auth_headers(), HTTPClient.METHOD_POST, JSON.stringify({"moment": moment, "begun": begun}))
    if err != OK:
        http.queue_free()
        push_warning("/pc/tray request failed: %s" % err)


## A tap on the bed of their room upstairs (LLM-801): the character goes to
## bed in it. The sleep overlay comes from the pc_sleep_started frame, as for
## the idle bed-down.
func _on_interior_bed_tapped() -> void:
    if not Auth.is_authenticated():
        return
    if _pc_sleep_http == null:
        _pc_sleep_http = HTTPRequest.new()
        add_child(_pc_sleep_http)
        _pc_sleep_http.request_completed.connect(func(_r, code, _h, _b):
            if Auth.check_response(code) and (code < 200 or code >= 300):
                push_warning("/pc/sleep non-2xx: code=%s" % code))
    _pc_sleep_http.cancel_request()
    var err := _pc_sleep_http.request(Auth.api_base + "/api/village/pc/sleep",
        Auth.auth_headers(), HTTPClient.METHOD_POST, "{}")
    if err != OK:
        push_warning("/pc/sleep request failed: %s" % err)

## The structure the player's character is inside, or "".
func _local_pc_inside_structure_id() -> String:
    if _pc_actor_id == "" or not world.placed_npcs.has(_pc_actor_id):
        return ""
    var c: Node2D = world.placed_npcs[_pc_actor_id]
    if not bool(c.get_meta("inside", false)):
        return ""
    return str(c.get_meta("inside_structure_id", ""))

func _set_modal_blocker(blocker_name: String, enabled: bool) -> void:
    if camera == null:
        return
    if enabled:
        _modal_blockers[blocker_name] = true
        # A window that opens by itself over the game must not cost the player his corn.
        if blocker_name != "night_watch" and night_watch_layer != null:
            night_watch_layer.pause()
        # The menu closes on any press outside it, so left open it would take
        # the first press on a window that opens over it (the Pay box can open by
        # itself). A room's window is under the bar, and the menu works in it.
        if blocker_name != "interior" and top_bar != null:
            top_bar.menu.close()
    else:
        _modal_blockers.erase(blocker_name)
    camera.modal_open = not _modal_blockers.is_empty()

## Returns true when `object_id` is a placed object the PC can read —
## carries the `noticeboard_content` instance tag AND has content posted
## right now. A tagged board with null content (cycled to empty by the
## crier) walks-up cleanly but doesn't auto-open the panel — there's
## nothing to read yet.
func _is_readable_noticeboard(object_id: String) -> bool:
    if world == null or not world.placed_objects.has(object_id):
        return false
    var node: Node2D = world.placed_objects[object_id]
    if node == null:
        return false
    var tags: Array = node.get_meta("tags", [])
    if not (tags is Array) or not tags.has("noticeboard_content"):
        return false
    var content = node.get_meta("content_text", null)
    return content != null and str(content) != ""

## event_client emits npc_arrived after every walk completion (NPC or
## PC). When it's the player's own PC arriving AND a notice read is
## pending for an object whose content is still readable, open the
## panel. Stale content (board cleared between dispatch and arrival)
## closes the pending state silently — no panel pops on a bare board.
func _on_event_npc_arrived(npc_id: String, _x: float, _y: float, _facing: String) -> void:
    # A stall's counter is reached by walking, with no inside flip (LLM-753).
    if _pc_actor_id != "" and npc_id == _pc_actor_id:
        _sync_interior()
    # Walk-then-knock (ZBBS-HOME-445, LLM-785): at the door of a house they
    # may not walk into, the player is asked whether to knock — the knock
    # waits for the popup's Knock button (_on_door_knocked).
    # The move's answer and the arrival come by different channels, so an
    # arrival is matched to the pending house by where the character now
    # stands: only at that house's door does the popup open, and an arrival
    # from an earlier walk leaves the knock pending for its own arrival.
    if _pc_actor_id != "" and npc_id == _pc_actor_id:
        _open_door_if_there()
        _open_fire_if_there()
        _open_look_if_there()
    # Walk-then-feed (LLM-797): the player said Yes from further off.
    if _pc_actor_id != "" and npc_id == _pc_actor_id and _pending_feed_animal_id != "":
        var animal_id := _pending_feed_animal_id
        _pending_feed_animal_id = ""
        _post_pc_feed(animal_id)
    # Walk-then-go-in (LLM-806).
    if _pc_actor_id != "" and npc_id == _pc_actor_id and _pending_outhouse_id != "":
        var outhouse_id := _pending_outhouse_id
        _pending_outhouse_id = ""
        _post_pc_outhouse(outhouse_id)
    if _pending_notice_object_id == "":
        return
    if _pc_actor_id == "" or npc_id != _pc_actor_id:
        return
    var target_id: String = _pending_notice_object_id
    _pending_notice_object_id = ""
    # Defensive: the 2xx response handler already clears _pc_move_purpose
    # on success, but clearing here too means the discriminator is reset
    # at the actual end of the walk lifecycle. Belt-and-suspenders against
    # a future refactor that drops the 2xx-side clear.
    _pc_move_purpose = ""
    if world == null or not world.placed_objects.has(target_id):
        return
    var node: Node2D = world.placed_objects[target_id]
    if node == null:
        return
    var tags: Array = node.get_meta("tags", [])
    if not (tags is Array) or not tags.has("noticeboard_content"):
        return
    var content = node.get_meta("content_text", null)
    if content == null or str(content) == "":
        return
    var display_name: String = str(node.get_meta("display_name", ""))
    var posted_at = node.get_meta("content_posted_at", null)
    if notice_panel_layer != null and notice_panel_layer.has_method("show_for_object"):
        notice_panel_layer.show_for_object(target_id, display_name, content, posted_at, int(node.get_meta("content_pinned", 0)))


# Refresh the selection panel if the changed NPC is the one we have selected.
# Handles the cross-admin case: another admin edits the NPC while we have it
# open. Our own PATCH also comes through this path (idempotent).
func _on_npc_metadata_changed(npc_id: String) -> void:
    if editor.selected_npc == null or editor_panel == null:
        return
    var selected_id: String = editor.selected_npc.get_meta("npc_id", "")
    if selected_id != npc_id:
        return
    # Keep this in sync with editor._select_npc — show_npc_selection reads
    # whatever keys are present and defaults missing ones to 0 / null, so
    # forgetting a field here made the SpinBox reset to 0 after every
    # successful Save Schedule PATCH. Any new NPC field the panel renders
    # MUST be included here too.
    var container: Node2D = editor.selected_npc
    var info := {
        "npc_id": npc_id,
        "sprite_id": container.get_meta("sprite_id", ""),
        "sprite_name": container.get_meta("sprite_name", ""),
        "animal": bool(container.get_meta("animal", false)),
        "display_name": container.get_meta("display_name", ""),
        "attributes": container.get_meta("attributes", []),
        "llm_memory_agent": container.get_meta("llm_memory_agent", ""),
        "home_structure_id": container.get_meta("home_structure_id", ""),
        "work_structure_id": container.get_meta("work_structure_id", ""),
    }
    # Worker work-window: present only when the NPC has overridden the
    # global dawn/dusk default. Missing keys signal "inherit" to the panel.
    if container.has_meta("schedule_start_minute"):
        info["schedule_start_minute"] = container.get_meta("schedule_start_minute")
        info["schedule_end_minute"] = container.get_meta("schedule_end_minute")
    info["hunger"] = int(container.get_meta("hunger", 0))
    info["thirst"] = int(container.get_meta("thirst", 0))
    info["tiredness"] = int(container.get_meta("tiredness", 0))
    editor_panel.show_npc_selection(info)

## Rebuild the Villagers list when it's actually visible. Wired to
## world.npc_list_changed (create/delete) and npc_metadata_changed
## (rename / behavior / inside-flip). No-op when the tab isn't open —
## the list rebuilds on activation anyway.
func _on_villagers_list_should_refresh(_ignored = null) -> void:
    if editor_panel == null:
        return
    if editor_panel._villagers_scroll != null and editor_panel._villagers_scroll.visible:
        editor_panel.rebuild_villagers_list()

## Editor reports the tile under the cursor; top bar renders it.
func _on_cursor_tile_changed(tile_x: int, tile_y: int) -> void:
    if top_bar != null:
        top_bar.set_cursor_tile(tile_x, tile_y)

func _on_attachment_requested(overlay_asset_id: String) -> void:
    if editor.selected_object != null:
        world.add_attachment(overlay_asset_id, editor.selected_object)

func _on_terrain_mode_toggled(active: bool) -> void:
    if active:
        editor.set_mode(editor.Mode.TERRAIN)
    else:
        editor.set_mode(editor.Mode.SELECT)

func _on_terrain_type_selected(terrain_type: int) -> void:
    editor.set_terrain_type(terrain_type)

## Closed with its own button the field tool leads back to Select. Closed because another tool
## was taken, that one stays.
func _on_field_tool_opened(open: bool) -> void:
    if open:
        editor.set_mode(editor.Mode.FIELD)
    elif editor.current_mode == editor.Mode.FIELD:
        editor.set_mode(editor.Mode.SELECT)

func _on_editor_mode_changed(mode) -> void:
    if editor_panel == null:
        return
    if mode != editor.Mode.FIELD:
        editor_panel.field_tool.close()
    editor_panel.connection_tool.set_placing(mode == editor.Mode.PLACE and editor.selected_asset_id == editor_panel.connection_tool.ROAD_SIGN)
    # When editor exits place mode (escape, right-click), clear catalog selection
    if mode == editor.Mode.SELECT:
        editor_panel.clear_catalog_selection()
        editor_panel.exit_terrain_mode()
    # Drive the home/work picker button labels so the user sees the hint
    # "Click a structure (Esc)" while in assign mode and snaps back to the
    # current structure name when they exit.
    editor_panel.set_assigning_home(mode == editor.Mode.ASSIGN_HOME)
    editor_panel.set_assigning_work(mode == editor.Mode.ASSIGN_WORK)

## World finished its bootstrap render: village objects placed AND
## NPCs all rendered. Fade the login_screen curtain (its dark
## Background ColorRect has been covering the world since auth) and
## release the input lock. ZBBS-HOME-210.
const _WORLD_READY_FADE_DURATION: float = 0.4
func _on_world_ready() -> void:
    _world_ready_fired = true
    _set_modal_blocker("world_loading", false)
    _on_object_sign_changed(_read_sign_id)
    _settle_watch_hut()
    _put_out_loading_lamp()
    if login_screen == null:
        return
    var t: Tween = create_tween()
    t.tween_property(login_screen, "modulate", Color(1, 1, 1, 0), _WORLD_READY_FADE_DURATION)
    t.tween_callback(func():
        if login_screen != null:
            login_screen.visible = false
            # Reset modulate so a future _show_login_screen
            # (session-expired path) doesn't surface the screen at
            # alpha 0. _show_login_screen also sets modulate but
            # belt-and-suspenders.
            login_screen.modulate = Color(1, 1, 1, 1)
    )

## Fired _WORLD_READY_WATCHDOG_SECONDS after auth. If world_ready never came,
## the boot stalled behind the curtain — beacon the latch summary so it shows up
## in the umbilical client-error feed instead of being an invisible hang.
func _on_world_ready_watchdog() -> void:
    if _world_ready_fired:
        return
    var summary: String = ""
    if world != null and world.has_method("world_ready_pending_summary"):
        summary = world.world_ready_pending_summary()
    ErrorBeacon.report("world_ready_stalled", summary)


## ZBBS-WORK-204 Stage B — local PC entered sleep. Engine broadcasts
## globally; we filter by _pc_actor_id so a different player's PC
## bedding down at the inn doesn't tint our screen. Fades the
## twilight overlay in, marks the top bar, starts the dream-snippet
## ticker rotation. Pre-/pc/me bootstrap (_pc_actor_id == "") skips
## these screen effects — we don't have the local PC yet. The sprite's
## Zzz is set first, for any PC, local PC known or not (LLM-1397).
func _on_pc_sleep_started(actor_id: String, wake_at_iso: String) -> void:
    _set_pc_dormant(actor_id, true)
    if _pc_actor_id == "" or actor_id != _pc_actor_id:
        return
    _pc_sleeping_until = wake_at_iso
    _pc_sleep_frame = true
    if familiar_quack != null:
        familiar_quack.pc_slept()
    _pc_sleep_structure_label = _resolve_local_pc_structure_label()
    if tavern_music != null:
        tavern_music.asleep = true
    if sleep_fade != null and sleep_fade.has_method("fade_to_sleep"):
        sleep_fade.fade_to_sleep()
    # The room window sits above the fade's layer; it darkens itself (LLM-890).
    if interior_panel_layer != null:
        interior_panel_layer.set_asleep(true)
    if top_bar != null and top_bar.has_method("set_sleep_state"):
        top_bar.set_sleep_state(true, _pc_sleep_structure_label)
    # Collapse the talk panel to its launcher chip — no one's going to
    # talk to a sleeping PC, and the panel covers world view the player
    # might want clear during the sleep overlay. minimize() is
    # idempotent, so calling it when the panel is already minimized is
    # a no-op. Wake does NOT auto-expand — the player taps the chip
    # when they want chat back.
    if talk_panel_layer != null and talk_panel_layer.has_method("minimize"):
        talk_panel_layer.minimize()
    # Push an immediate snippet so the ticker carries flavor from the
    # bed-down moment instead of waiting up to DREAM_SNIPPET_INTERVAL_SEC
    # for the first scheduled tick.
    _push_dream_snippet()
    if _dream_snippet_timer != null:
        _dream_snippet_timer.start()


## ZBBS-WORK-204 Stage B — local PC woke. Same actor-id filter as
## sleep_started. Fades the overlay out, clears the top-bar marker,
## stops the snippet ticker. Reason is currently unused but plumbed
## through for future "you woke because X" surfaces.
func _on_pc_sleep_ended(actor_id: String, _reason: String) -> void:
    _set_pc_dormant(actor_id, false)
    if _pc_actor_id == "" or actor_id != _pc_actor_id:
        return
    if tavern_music != null:
        tavern_music.asleep = false
    _pc_sleeping_until = ""
    _pc_sleep_frame = true
    if sleep_fade != null and sleep_fade.has_method("fade_to_awake"):
        sleep_fade.fade_to_awake()
    if interior_panel_layer != null:
        interior_panel_layer.set_asleep(false)
    if top_bar != null and top_bar.has_method("set_sleep_state"):
        top_bar.set_sleep_state(false, "")
    if _dream_snippet_timer != null:
        _dream_snippet_timer.stop()
    _pc_sleep_structure_label = ""


## Any player's character lying down or waking, this client's or another's, on
## every client (LLM-1397). The engine sends npc_dormancy_changed for NPCs only,
## so a PC's sleep frames set and clear the dim and the Zzz its sprite got at
## load. The room window also hides a "sleeping" PC who is not in a bed, so a
## stale one went missing from the hall and the common room.
func _set_pc_dormant(actor_id: String, asleep: bool) -> void:
    if world != null:
        world.apply_npc_dormancy_changed({"id": actor_id, "state": "sleeping" if asleep else ""})


## The PC's sleep as /pc/me has it: the wake time, "" when awake (LLM-1201). A
## client that connects during the sleep, or after it ended, missed the frame.
func _sync_sleep(sleeping_until: String) -> void:
    if _pc_sleep_frame or sleeping_until == _pc_sleeping_until:
        return
    if sleeping_until != "":
        _on_pc_sleep_started(_pc_actor_id, sleeping_until)
    else:
        _on_pc_sleep_ended(_pc_actor_id, "resync")


## Top bar's Wake-up button → POST /api/village/pc/wake. Engine
## clears sleeping_until and broadcasts pc_sleep_ended (reason
## "manual"), which routes back through _on_pc_sleep_ended. The
## HTTPRequest is instantiated lazily so it doesn't sit idle when
## the player never sleeps in this session.
func _on_wake_pressed() -> void:
    if _pc_wake_http == null:
        _pc_wake_http = HTTPRequest.new()
        add_child(_pc_wake_http)
        _pc_wake_http.request_completed.connect(_on_pc_wake_completed)
    if not Auth.is_authenticated():
        return
    var url: String = Auth.api_base + "/api/village/pc/wake"
    var headers: PackedStringArray = Auth.auth_headers()
    var err := _pc_wake_http.request(url, headers, HTTPClient.METHOD_POST, "")
    if err != OK:
        push_warning("/pc/wake request failed: %s" % err)


func _on_pc_wake_completed(_result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray) -> void:
    if not Auth.check_response(code):
        return
    # Engine broadcasts pc_sleep_ended on success; the UI updates via
    # _on_pc_sleep_ended. Non-2xx is logged but not surfaced — the
    # wake button just looks like it didn't work, which is true.
    if code < 200 or code >= 300:
        push_warning("/pc/wake non-2xx: code=%s" % code)


## Engine raised the candle prompt (LLM-466): this client has gone the idle
## horizon without a single player input, so it no longer counts as an audience
## and the village has begun pacing itself down. Filtered to the local PC — the
## frame is broadcast unscoped, like the sleep pair.
func _on_pc_idle_prompt(actor_id: String) -> void:
    if _pc_actor_id == "" or actor_id != _pc_actor_id:
        return
    if candle_prompt != null and candle_prompt.has_method("show_prompt"):
        candle_prompt.show_prompt()
    # Drop the heartbeat throttle while the candle is up (LLM-470), so a scroll
    # or a mouse-wiggle answers it in a round-trip. A click needs none of this —
    # it hits the overlay directly.
    if activity_reporter != null and activity_reporter.has_method("set_prompt_showing"):
        activity_reporter.set_prompt_showing(true)
    # Register as a modal blocker, not just a MOUSE_FILTER_STOP rect: _input
    # (click-to-walk) and camera pan both run BEFORE GUI input, so without the
    # blocker the click that answers the candle would also order a walk.
    _set_modal_blocker("candle_prompt", true)


## The prompt was answered — by this client's click, or by an in-world action
## from a player who came back and simply did something. Either way the engine
## is the one that says so.
func _on_pc_idle_prompt_cleared(actor_id: String) -> void:
    if _pc_actor_id == "" or actor_id != _pc_actor_id:
        return
    if candle_prompt != null and candle_prompt.has_method("hide_prompt"):
        candle_prompt.hide_prompt()
    if activity_reporter != null and activity_reporter.has_method("set_prompt_showing"):
        activity_reporter.set_prompt_showing(false)
    _set_modal_blocker("candle_prompt", false)


## Player clicked the candle → POST /api/village/pc/attend. The engine stamps
## the activity cursor and broadcasts pc_idle_prompt_cleared, which routes back
## through _on_pc_idle_prompt_cleared to lower the overlay. Deliberately no
## optimistic hide: the overlay coming down is the client's proof the engine
## registered a human, and hiding it on a request that never landed would leave
## a player looking at a village that is still quietly paced down.
func _on_candle_trimmed() -> void:
    if _pc_attend_http == null:
        _pc_attend_http = HTTPRequest.new()
        add_child(_pc_attend_http)
        _pc_attend_http.request_completed.connect(_on_pc_attend_completed)
    if not Auth.is_authenticated():
        return
    var url: String = Auth.api_base + "/api/village/pc/attend"
    var headers: PackedStringArray = Auth.auth_headers()
    var err := _pc_attend_http.request(url, headers, HTTPClient.METHOD_POST, "")
    if err != OK:
        push_warning("/pc/attend request failed: %s" % err)


func _on_pc_attend_completed(_result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray) -> void:
    if not Auth.check_response(code):
        return
    if code < 200 or code >= 300:
        push_warning("/pc/attend non-2xx: code=%s" % code)
        return
    # Bounded fallback for a dropped clear frame. The overlay is MODAL, so a
    # pc_idle_prompt_cleared lost to a socket blip would lock world input until
    # the client reconnected. A 2xx means the engine has already recorded the
    # answer — the server state is right and the village is back at full
    # cadence — so lowering the candle ourselves after a grace period states the
    # truth rather than guessing at it. Normal path still wins: the broadcast
    # arrives in well under a second and hide_prompt is idempotent.
    get_tree().create_timer(ATTEND_CLEAR_FALLBACK_SEC).timeout.connect(_on_attend_clear_fallback)


func _on_attend_clear_fallback() -> void:
    if candle_prompt == null or not candle_prompt.has_method("is_showing"):
        return
    if not candle_prompt.is_showing():
        return
    push_warning("/pc/attend acked but no pc_idle_prompt_cleared arrived — lowering the candle locally")
    candle_prompt.hide_prompt()
    if activity_reporter != null and activity_reporter.has_method("set_prompt_showing"):
        activity_reporter.set_prompt_showing(false)
    _set_modal_blocker("candle_prompt", false)


## Push one randomly-picked dream snippet to the village ticker.
## Called both by the snippet timer and immediately at sleep onset
## (so the ticker carries flavor from minute one). No-op if the
## ticker isn't ready yet.
func _push_dream_snippet() -> void:
    if village_ticker == null or not village_ticker.has_method("push"):
        return
    if DREAM_SNIPPETS.is_empty():
        return
    var idx := randi() % DREAM_SNIPPETS.size()
    village_ticker.push(str(DREAM_SNIPPETS[idx]))


func _on_dream_snippet_tick() -> void:
    _push_dream_snippet()


## Best-effort lookup of the structure the local PC is currently
## inside. Returns the structure's display_name (or asset name
## fallback) when resolvable; "" when the PC isn't inside a
## structure at sleep time, the world hasn't loaded the placement
## yet, or any meta is missing. Empty string degrades the marker
## to a no-location framing — acceptable for the v1 cue.
func _resolve_local_pc_structure_label() -> String:
    if world == null or _pc_actor_id == "":
        return ""
    if not world.placed_npcs.has(_pc_actor_id):
        return ""
    var container: Node2D = world.placed_npcs[_pc_actor_id]
    var inside_id: String = str(container.get_meta("inside_structure_id", ""))
    if inside_id == "" or not world.placed_objects.has(inside_id):
        return ""
    var structure: Node2D = world.placed_objects[inside_id]
    var label: String = str(structure.get_meta("display_name", ""))
    if label != "":
        return label
    # Fallback to the asset's name when the placement has no display
    # override — keeps "Sleeping at the Tavern" reading naturally
    # rather than collapsing to no label.
    var asset_id: String = str(structure.get_meta("asset_id", ""))
    if asset_id != "" and Catalog.assets.has(asset_id):
        var asset_dict: Dictionary = Catalog.assets[asset_id]
        return str(asset_dict.get("name", ""))
    return ""

