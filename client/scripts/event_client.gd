extends Node
## EventClient — connects to the Go engine's WebSocket endpoint and
## dispatches world events (object created/moved/deleted/owner/state changes)
## to the World node so all viewers stay in sync.

## Emitted when the WS reopens after a prior disconnect in the same session.
## Main uses this to trigger a full world resync — any events that fired
## while the socket was closed are gone, so we rebuild state from REST.
signal reconnected

## Forwarded npc_arrived signal — main.gd subscribes to know when the
## player's PC has finished walking (so the notice-board click flow can
## auto-open the panel on arrival). Carries the actor id, world position,
## and facing as the WS payload arrived.
signal npc_arrived(npc_id: String, x: float, y: float, facing: String)
## An actor set off on a walk (LLM-753) — main.gd closes the stall window when
## the player's character walks away from the counter.
signal npc_walking(npc_id: String)
## An object's state changed — main.gd opens or closes the stall window when
## the stall at the player's counter opens or shuts.
signal object_state_changed(obj_id: String)
## A business crossed into another condition of wear, or was mended —
## main.gd redraws the room open in it (LLM-1263).
signal object_condition_changed(obj_id: String)

## Sleep lifecycle (ZBBS-WORK-204 Stage B). Engine broadcasts
## pc_sleep_started when /pc/sleep or auto-bed transitions a PC into
## sleeping state, and pc_sleep_ended when any wake condition fires
## (input/manual/auto/checkout). Both events are unscoped — every
## connected client sees every PC's transitions; main.gd filters by
## the local PC's actor_id before applying the fade overlay,
## status-bar marker, and dream-snippet rotation.
signal pc_sleep_started(actor_id: String, wake_at_iso: String)
signal pc_sleep_ended(actor_id: String, reason: String)

## Candle prompt (LLM-466). The engine raises pc_idle_prompt when a connected
## client has gone the idle horizon (default 1h) with no player input — it has
## stopped counting as an audience, so the village is pacing down — and
## pc_idle_prompt_cleared when the prompt is answered, by this client's
## /pc/attend click or by any in-world action from a player who came back and
## simply did something. Unscoped like the sleep pair; main.gd filters on its
## own PC before raising the overlay.
signal pc_idle_prompt(actor_id: String)
signal pc_idle_prompt_cleared(actor_id: String)

## LLM-56: realtime per-bite need push. Emitted with the changed PC's actor_id
## and full need snapshot so main.gd can filter to its own PC and feed the top
## bar immediately, instead of waiting on the ~10s /pc/me poll.
signal pc_needs_changed(actor_id: String, needs: Dictionary)

## The local player's story moved (LLM-893): Standing, rank, open mission. The
## engine sends it to this player's sockets only, so there is no actor to check.
## The same object as /pc/me's story.
signal story_changed(story: Dictionary)

## The local player's list "For your attention" changed (LLM-1642): a line, a letter,
## or what he has seen. To this player's sockets only, and the same object as
## /pc/me's attention.
signal attention_changed(attention: Dictionary)

## Something about the village's coordinator changed, or a village asks to join it
## (LLM-1638). To admins only, and without content: coordinator.gd reads the route again.
signal coordinator_changed

## LLM-654: the town's broken-things news changed (a well broke or was mended,
## or the chest crossed the line where it can pay the bounty). The sprite and
## the boards ride their own frames; main.gd uses this to refresh the ticker's
## broken-things line now instead of on its slow world poll.
signal damage_news_changed

const ForestTree = preload("res://scripts/forest_tree.gd")

var _socket: WebSocketPeer = null
var _connected: bool = false
var _url: String = ""

# True once we've had at least one successful WS open in this session.
# Used to distinguish initial connect (no resync needed) from reconnect
# after a drop (resync needed).
var _initial_connect_done: bool = false

# Reference to world — set by main.gd after auth
var world: Node2D = null

# IDs of objects we created locally — skip WS events for these
var _local_object_ids: Dictionary = {}

# Reconnect state
var _reconnect_timer: float = 0.0
const RECONNECT_DELAY: float = 3.0

# Backlog guards (LLM-361). A hidden tab stops the main loop while the
# browser keeps the socket alive (WS pings are answered by the network
# stack, not game code), so events pile up unread. Replaying a big backlog
# in one frame floods the engine's MessageQueue — on overflow deferred
# calls are silently dropped and the client dies on use-after-free.
# MAX_PACKETS_PER_FRAME slices the replay across frames; a frame gap over
# STALE_GAP_MS means the backlog is minutes old (and past the inbound
# buffer, silently holed) — drop the socket and let the reconnect resync
# (main.gd._on_ws_reconnected) rebuild from REST instead of replaying.
const MAX_PACKETS_PER_FRAME := 100
const STALE_GAP_MS := 120_000
# The peer default inbound buffer (64KB / 4096 packets) silently drops
# events after roughly a minute of a busy village — too small for the
# hidden-tab slow-tick mode where the browser runs ~1 frame/minute.
const INBOUND_BUFFER_BYTES := 1 << 20
const INBOUND_MAX_PACKETS := 8192

# Wall-clock stamp of the previous _process, for the stale-gap check.
# _process delta can be clamped by the engine, so measure time ourselves.
var _last_process_ticks: int = 0

# Auth.session of the open / opening connection. Used to make
# connect_to_server idempotent — calling it twice in the same session
# (which happens when both auth_ready and logged_in fire on a single
# verify) is a no-op rather than a teardown + reconnect race that
# leaves the server logging spurious 401s.
var _connected_session := -1

# LLM-881: handlers for client_trigger frames, keyed by kind. The engine sends
# a client_trigger only to this player's sockets, to run a client-only effect
# (the figure at the treeline, LLM-844). A feature registers its handler with
# register_client_trigger; a kind with no handler is ignored, so an older client
# does not break on a newer kind.
var _client_trigger_handlers: Dictionary = {}

## Register handler(detail: Dictionary) for client_trigger frames of kind. A
## second registration for the same kind replaces the first. The handler checks
## its own preconditions and may refuse; with LLM-880 it reports the outcome.
func register_client_trigger(kind: String, handler: Callable) -> void:
    _client_trigger_handlers[kind] = handler

func _on_client_trigger(data) -> void:
    if not (data is Dictionary):
        return
    var kind := str(data.get("kind", ""))
    var handler: Callable = _client_trigger_handlers.get(kind, Callable())
    if not handler.is_valid():
        push_warning("EventClient: client_trigger kind %s has no handler — ignored" % kind)
        return
    var detail = data.get("detail", {})
    handler.call(detail if detail is Dictionary else {})

func connect_to_server() -> void:
    # Not logged in → no point connecting. Auth.session_expired handler will bring
    # us back here once the user re-authenticates.
    if not Auth.is_authenticated():
        if _socket != null:
            _socket.close()
        _socket = null
        return

    # Already connecting / connected in this session — leave alone.
    if _socket != null and _connected_session == Auth.session:
        var state = _socket.get_ready_state()
        if state == WebSocketPeer.STATE_OPEN or state == WebSocketPeer.STATE_CONNECTING:
            return

    if _socket != null:
        _socket.close()

    var base: String = ""
    if OS.has_feature("web"):
        base = JavaScriptBridge.eval("window.location.origin", true)
    else:
        base = "http://zbbs.local"

    # Convert http(s) to ws(s).
    _url = base.replace("https://", "wss://").replace("http://", "ws://") \
        + "/api/village/events"

    _connected_session = Auth.session
    _socket = WebSocketPeer.new()
    _socket.inbound_buffer_size = INBOUND_BUFFER_BYTES
    _socket.max_queued_packets = INBOUND_MAX_PACKETS
    _socket.supported_protocols = Auth.socket_protocols()
    var err = _socket.connect_to_url(_url)
    if err != OK:
        push_error("WebSocket connect failed: " + str(err))
        _socket = null
        _reconnect_timer = RECONNECT_DELAY

func _process(delta: float) -> void:
    var now_ticks := Time.get_ticks_msec()
    # First tick has no previous stamp — treat the gap as zero so a node
    # added late (or resequenced setup) can't see a bogus since-boot gap.
    var frame_gap := 0
    if _last_process_ticks != 0:
        frame_gap = now_ticks - _last_process_ticks
    _last_process_ticks = now_ticks

    # Handle terrain reload debounce
    if _terrain_reload_timer > 0:
        _terrain_reload_timer -= delta
        # The land can be here by now: who makes the village bigger loads it by himself, and a
        # growth that could not be taken back is news of the land that was never gone here.
        if _terrain_reload_timer <= 0 and world != null and world.terrain_saver.version != world.terrain_saver.news:
            world.reload_terrain()

    # Handle reconnect timer
    if _socket == null:
        if _reconnect_timer > 0:
            _reconnect_timer -= delta
            if _reconnect_timer <= 0:
                connect_to_server()
        return

    _socket.poll()
    var state = _socket.get_ready_state()

    if state == WebSocketPeer.STATE_OPEN:
        if not _connected:
            _connected = true
            if _initial_connect_done:
                # Clear pending echo-suppression — any object IDs we were
                # tracking locally were for operations that completed (or
                # didn't) during the gap; the resync will reconcile.
                _local_object_ids.clear()
                reconnected.emit()
            else:
                _initial_connect_done = true
        elif frame_gap > STALE_GAP_MS:
            # The main loop just woke from a long stall (hidden tab). The
            # buffered backlog is minutes old and anything past the inbound
            # buffer was silently dropped, so replaying it would rebuild a
            # holed world. Discard it with the socket; the reconnect path
            # resyncs from REST under the loading curtain.
            push_warning("EventClient: %d ms frame gap — dropping WS backlog for resync" % frame_gap)
            _socket.close()
            return
        # Read available messages, capped per frame so a burst can't flood
        # the MessageQueue; leftovers drain on the following frames.
        var processed := 0
        while _socket.get_available_packet_count() > 0 and processed < MAX_PACKETS_PER_FRAME:
            var data = _socket.get_packet().get_string_from_utf8()
            _handle_message(data)
            processed += 1
        if processed == MAX_PACKETS_PER_FRAME and _socket.get_available_packet_count() > 0:
            push_warning("EventClient: WS packet processing capped this frame; backlog remains")

    if state == WebSocketPeer.STATE_CLOSED:
        _connected = false
        _socket = null
        _reconnect_timer = RECONNECT_DELAY

func _handle_message(data: String) -> void:
    var json = JSON.parse_string(data)
    if json == null:
        return

    var event_type: String = json.get("type", "")
    var event_data = json.get("data", {})

    match event_type:
        "object_created":
            _on_object_created(event_data)
        "object_deleted":
            _on_object_deleted(event_data)
        "objects_created":
            _on_objects_created(event_data)
        "objects_changed":
            _on_objects_changed(event_data)
        "objects_deleted":
            _on_objects_deleted(event_data)
        "object_moved":
            _on_object_moved(event_data)
        "object_owner_changed":
            _on_object_owner_changed(event_data)
        "object_display_name_changed":
            _on_object_display_name_changed(event_data)
        "object_sign_changed":
            if world != null:
                world.apply_object_sign_changed(event_data)
        "object_promoted_to_structure":
            _on_object_promoted_to_structure(event_data)
        "object_state_changed":
            _on_object_state_changed(event_data)
        "object_condition_changed":
            _on_object_condition_changed(event_data)
        "object_hearth_changed":
            _on_object_hearth_changed(event_data)
        "home_fire_changed":
            _on_home_fire_changed(event_data)
        "terrain_updated":
            _on_terrain_updated(event_data)
        "world_phase_changed":
            _on_world_phase_changed(event_data)
        "weather_changed":
            _on_world_weather_changed(event_data)
        "npc_walking":
            _on_npc_walking(event_data)
        "npc_way_changed":
            _on_npc_way_changed(event_data)
        "npc_arrived":
            _on_npc_arrived(event_data)
        "npc_move_stopped":
            _on_npc_move_stopped(event_data)
        "npc_created":
            if world != null:
                world.add_npc_from_broadcast(event_data)
        "npc_deleted":
            if world != null:
                world.remove_npc_by_id(event_data.get("id", ""))
        "npc_display_name_changed":
            if world != null:
                world.apply_npc_display_name_change(event_data)
        "npc_sprite_changed":
            if world != null:
                world.apply_npc_sprite_change(event_data)
        "pc_appeared":
            # PC entered the world (first sprite-set or sprite swap). One
            # event for both — world.apply_pc_appeared decides whether
            # to render fresh or swap sprite based on whether the actor
            # is already in placed_npcs. The PC's actor row lives in the
            # same dictionary NPCs use; the renderer is identical.
            if world != null:
                world.apply_pc_appeared(event_data)
        "npc_attributes_changed":
            if world != null:
                world.apply_npc_attributes_changed(event_data)
        "npc_agent_changed":
            if world != null:
                world.apply_npc_agent_change(event_data)
        "npc_home_structure_changed":
            if world != null:
                world.apply_npc_home_structure_change(event_data)
        "npc_work_structure_changed":
            if world != null:
                world.apply_npc_work_structure_change(event_data)
        "npc_schedule_changed":
            if world != null:
                world.apply_npc_schedule_change(event_data)
        "npc_needs_changed":
            if world != null:
                world.apply_npc_needs_changed(event_data)
        "npc_dormancy_changed":
            if world != null:
                world.apply_npc_dormancy_changed(event_data)
        "npc_appearance_changed":
            if world != null:
                world.apply_npc_appearance_changed(event_data)
        "npc_coins_changed":
            if world != null:
                world.apply_npc_coins_changed(event_data)
        "npc_source_activity_changed":
            if world != null:
                world.apply_npc_source_activity_changed(event_data)
        "livestock_fed":
            if world != null:
                world.apply_livestock_fed(event_data)
        "outhouse_used":
            if world != null:
                world.apply_outhouse_used(event_data)
        "watch_hut_changed":
            if world != null:
                world.apply_watch_hut_changed(event_data)
        "asset_state_tags_updated":
            var asset_id: String = str(event_data.get("asset_id", ""))
            var state: String = str(event_data.get("state", ""))
            var tags_raw = event_data.get("tags", [])
            var tags: Array = tags_raw if tags_raw is Array else []
            if asset_id != "" and state != "":
                Catalog.apply_state_tags_updated(asset_id, state, tags)
        "village_object_tags_updated":
            if world != null:
                world.apply_object_tags_updated(event_data)
                # A trade's tag changes a stall's exterior.
                var tagged = world.placed_objects.get(str(event_data.get("id", "")))
                if is_instance_valid(tagged) and StallScenes.sheet_for(Catalog.assets, tagged) != "":
                    _redraw_object(tagged)
        "noticeboard_content_changed":
            if world != null:
                world.apply_object_content_changed(event_data)
        "door_note_changed":
            # LLM-19: a door gained or lost its unread note.
            if world != null:
                world.apply_door_note_changed(event_data)
        "damage_news_changed":
            damage_news_changed.emit()
        "object_loiter_offset_changed":
            if world != null:
                world.apply_object_loiter_offset_changed(event_data)
        "npc_spoke":
            if world != null:
                world.apply_npc_spoke(event_data)
            # Refresh the loiter marker if it's painting this exact placement.
            var editor = get_node_or_null("/root/Main/Editor")
            if editor != null and editor.selected_object != null:
                if editor.selected_object.get_meta("object_id", "") == str(event_data.get("id", "")):
                    if editor.has_method("refresh_loiter_marker"):
                        editor.refresh_loiter_marker()
        "npc_inside_changed":
            if world != null:
                world.apply_npc_inside_change(event_data)
        "npc_room_square_changed":
            if world != null:
                world.apply_npc_room_square_change(event_data)
        "room_event":
            if world != null:
                world.apply_room_event(event_data)
        "asset_door_updated":
            _on_asset_door_updated(event_data)
        "object_entry_policy_changed":
            _on_object_entry_policy_changed(event_data)
        "asset_visible_when_inside_updated":
            _on_asset_visible_when_inside_updated(event_data)
        "asset_stand_updated":
            _on_asset_stand_updated(event_data)
        "zoom_settings_changed":
            if world != null:
                world.apply_zoom_floor_from_config(event_data)
        "client_trigger":
            _on_client_trigger(event_data)
        "night_color_changed":
            if world != null:
                world.apply_night_color(event_data)
        "music_changed":
            # The fiddle in the Tavern started or stopped (LLM-1205).
            if world != null:
                world.music_at = str(event_data.get("music_at", ""))
                world.music_by = str(event_data.get("music_by", ""))
        "cart_changed":
            if world != null and world.carts != null:
                world.carts.changed(str(event_data.get("id", "")), event_data.get("cart", null))
        "snow_tier_changed":
            # The snow lying on the village changed tier (LLM-850).
            if world != null:
                world.set_snow_tier(str(event_data.get("snow_tier", "none")))
        "session_expired":
            # Server's ping loop noticed our session went bad. Route through
            # the same path as a 401 on a REST request so the UI behavior
            # is consistent (login screen pops up, editor goes inactive).
            Auth.notify_session_expired()
        "asset_footprint_updated":
            _on_asset_footprint_updated(event_data)
        "pc_sleep_started":
            pc_sleep_started.emit(
                str(event_data.get("actor_id", "")),
                str(event_data.get("wake_at", ""))
            )
        "pc_sleep_ended":
            pc_sleep_ended.emit(
                str(event_data.get("actor_id", "")),
                str(event_data.get("reason", ""))
            )
        "pc_idle_prompt":
            pc_idle_prompt.emit(str(event_data.get("actor_id", "")))
        "pc_idle_prompt_cleared":
            pc_idle_prompt_cleared.emit(str(event_data.get("actor_id", "")))
        "pc_needs_changed":
            pc_needs_changed.emit(
                str(event_data.get("actor_id", "")),
                event_data.get("needs", {})
            )
        "story_changed":
            story_changed.emit(event_data)
        "attention_changed":
            attention_changed.emit(event_data)
        "coordinator_changed":
            coordinator_changed.emit()
        "pay_offer":
            # pay-with-item lifecycle (ZBBS-WORK-296). Routed through world
            # like npc_spoke: world resolves buyer/seller ids -> display
            # names from the roster, then re-emits a signal the talk panel
            # narrates. The wire frame carries ids only (same as the
            # movement frames), so name resolution is client-side.
            if world != null:
                world.apply_pay_offer(event_data)
        "quote_posted":
            if world != null:
                world.apply_quote_posted(event_data)
        "pay_countered":
            if world != null:
                world.apply_pay_countered(event_data)
        "pay_resolved":
            if world != null:
                world.apply_pay_resolved(event_data)
        "npc_meal_started":
            if world != null:
                world.apply_npc_meal_started(event_data)
        "npc_lantern_changed":
            if world != null:
                world.apply_npc_lantern_changed(event_data)
        "npc_meal_ended":
            if world != null:
                world.apply_npc_meal_ended(event_data)

## Apply a server-broadcast footprint change to the local catalog and
## redraw the selection border if the affected asset is the one currently
## selected in the editor. The local PATCH path also updates the catalog
## (optimistically), so this handler is mostly for OTHER clients learning
## about the change — but it runs unconditionally; the values are
## idempotent.
## Apply a server-broadcast door offset change. Mirrors the local PATCH path
## (which also updates the catalog optimistically). x/y may be null, meaning
## the door was cleared. Refreshes the door marker if the affected asset is
## the one currently selected in the editor.
func _on_asset_door_updated(data: Dictionary) -> void:
    var asset_id: String = data.get("asset_id", "")
    if asset_id == "" or not Catalog.assets.has(asset_id):
        return
    var asset = Catalog.assets[asset_id]
    var x = data.get("x", null)
    var y = data.get("y", null)
    if x == null or y == null:
        asset["door_offset_x"] = null
        asset["door_offset_y"] = null
    else:
        asset["door_offset_x"] = int(x)
        asset["door_offset_y"] = int(y)
    Catalog.assets[asset_id] = asset
    var editor = get_node_or_null("/root/Main/Editor")
    if editor != null and editor.selected_object != null:
        if editor.selected_object.get_meta("asset_id", "") == asset_id:
            if editor.has_method("refresh_door_marker"):
                editor.refresh_door_marker()

## Apply a server-broadcast entry_policy change (ZBBS-101). Updates the
## meta on the placed object node and refreshes the editor panel if the
## affected placement is currently selected, so a concurrent admin's
## change reflects in this admin's dropdown without a page reload.
func _on_object_entry_policy_changed(data: Dictionary) -> void:
    var object_id: String = str(data.get("id", ""))
    var policy: String = str(data.get("entry_policy", ""))
    if object_id == "" or policy == "":
        return
    var world = get_node_or_null("/root/Main/World")
    if world == null or not world.placed_objects.has(object_id):
        return
    var node: Node2D = world.placed_objects[object_id]
    node.set_meta("entry_policy", policy)
    var editor = get_node_or_null("/root/Main/Editor")
    if editor != null and editor.selected_object == node:
        # Re-emit the selection so the panel re-syncs the dropdown.
        editor._select_object(node)

## Apply a server-broadcast visible_when_inside toggle. Updates the
## catalog so future inside flips render correctly, and nudges any
## currently-inside NPC of this structure type so they appear/disappear
## immediately rather than waiting for their next state change.
func _on_asset_visible_when_inside_updated(data: Dictionary) -> void:
    var asset_id: String = data.get("asset_id", "")
    if asset_id == "" or not Catalog.assets.has(asset_id):
        return
    var asset = Catalog.assets[asset_id]
    asset["visible_when_inside"] = bool(data.get("visible_when_inside", false))
    Catalog.assets[asset_id] = asset
    # Stand marker visibility depends on this flag — refresh if the
    # currently-selected placement uses this asset. Mirrors the
    # entry_policy handler's panel refresh.
    var editor = get_node_or_null("/root/Main/Editor")
    if editor != null and editor.selected_object != null:
        if editor.selected_object.get_meta("asset_id", "") == asset_id:
            if editor.has_method("_add_stand_marker"):
                editor._add_stand_marker(editor.selected_object)
    if world == null:
        return
    # Re-evaluate visibility for every NPC that's currently inside a
    # structure of this asset.
    for npc_id in world.placed_npcs:
        var container: Node2D = world.placed_npcs[npc_id]
        if container == null:
            continue
        if not bool(container.get_meta("inside", false)):
            continue
        var inside_id: String = str(container.get_meta("inside_structure_id", ""))
        if inside_id == "" or not world.placed_objects.has(inside_id):
            continue
        var structure: Node2D = world.placed_objects[inside_id]
        if structure.get_meta("asset_id", "") != asset_id:
            continue
        container.visible = world._compute_npc_visible(true, inside_id)

## Apply a server-broadcast stand-offset update. Updates the catalog so
## future inside transitions render at the new position, and
## repositions any NPC currently inside a structure of this asset type
## so the change is visible immediately.
func _on_asset_stand_updated(data: Dictionary) -> void:
    var asset_id: String = data.get("asset_id", "")
    if asset_id == "" or not Catalog.assets.has(asset_id):
        return
    var asset = Catalog.assets[asset_id]
    var x = data.get("x", null)
    var y = data.get("y", null)
    if x == null or y == null:
        asset["stand_offset_x"] = null
        asset["stand_offset_y"] = null
    else:
        asset["stand_offset_x"] = int(x)
        asset["stand_offset_y"] = int(y)
    Catalog.assets[asset_id] = asset
    # Nudge the editor's stand marker when the affected asset is selected
    # on this client too — reconciles a concurrent admin's drag.
    var editor = get_node_or_null("/root/Main/Editor")
    if editor != null and editor.selected_object != null:
        if editor.selected_object.get_meta("asset_id", "") == asset_id:
            if editor.has_method("refresh_stand_marker"):
                editor.refresh_stand_marker()
    if world == null:
        return
    for npc_id in world.placed_npcs:
        var container: Node2D = world.placed_npcs[npc_id]
        if container == null:
            continue
        if not bool(container.get_meta("inside", false)):
            continue
        var inside_id: String = str(container.get_meta("inside_structure_id", ""))
        if inside_id == "" or not world.placed_objects.has(inside_id):
            continue
        var structure: Node2D = world.placed_objects[inside_id]
        if structure.get_meta("asset_id", "") != asset_id:
            continue
        world._apply_stand_offset_if_applicable(container, true, inside_id)

func _on_asset_footprint_updated(data: Dictionary) -> void:
    var asset_id: String = data.get("asset_id", "")
    if asset_id == "" or not Catalog.assets.has(asset_id):
        return
    var asset = Catalog.assets[asset_id]
    asset["footprint_left"]   = int(data.get("left",   0))
    asset["footprint_right"]  = int(data.get("right",  0))
    asset["footprint_top"]    = int(data.get("top",    0))
    asset["footprint_bottom"] = int(data.get("bottom", 0))
    Catalog.assets[asset_id] = asset
    # Refresh the selection border if the change affects the currently
    # selected object. Editor lives at /root/Main/Editor.
    var editor = get_node_or_null("/root/Main/Editor")
    if editor != null and editor.selected_object != null:
        if editor.selected_object.get_meta("asset_id", "") == asset_id:
            editor._add_selection_border(editor.selected_object)

## Call this after placing an object locally so we ignore the WS echo.
func mark_local_object(obj_id: String) -> void:
    _local_object_ids[obj_id] = true

func _on_object_created(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    # Skip if we already have this object (we placed it ourselves)
    if world.placed_objects.has(obj_id):
        return
    # Skip if this is our own creation echoed back via WS
    if _local_object_ids.has(obj_id):
        _local_object_ids.erase(obj_id)
        return
    # Skip if this is an attachment we just created locally —
    # the parent already has it as a child but we don't have the server ID yet
    var attached_to = data.get("attached_to", null)
    if attached_to != null and attached_to != "":
        if world.placed_objects.has(attached_to):
            var parent_node: Node2D = world.placed_objects[attached_to]
            var asset_id: String = data.get("asset_id", "")
            for child in parent_node.get_children():
                if child.has_meta("asset_id") and child.get_meta("asset_id") == asset_id:
                    # Already have this attachment locally — just record the server ID
                    child.set_meta("object_id", obj_id)
                    world.placed_objects[obj_id] = child
                    return
    # Place it using the same method as initial load
    world._place_object(data)

func _on_object_deleted(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    var node: Node2D = world.placed_objects[obj_id]
    world.placed_objects.erase(obj_id)
    if LookSpots.is_sign(node):
        world.object_sign_changed.emit(str(obj_id))
    _building_changed(node)
    node.queue_free()

## Whether the player sees it, and the ground where it stood, is worked out anew (LLM-1693).
func _building_changed(node: Node2D) -> void:
    if world.seen_ground != null and bool(node.get_meta("has_interior", false)):
        world.seen_ground.buildings_changed()

## Many at once: the parts of a field (LLM-1635), the pieces of a fence (LLM-1662). Each is as
## in GET /objects, and nobody has drawn it beforehand.
func _on_objects_created(data: Dictionary) -> void:
    if world == null:
        return
    for one in data.get("objects", []):
        if not world.placed_objects.has(one.get("id", "")):
            world._place_object(one)

## New states and tags of many: the trees when the season or the snow changes, the pieces of a
## fence that a new one joins. With them comes where it stands and where people stand at it, when
## that is new too, and whose it is: a field that was moved or given away.
func _on_objects_changed(data: Dictionary) -> void:
    if world == null:
        return
    for one in data.get("objects", []):
        world.apply_object_tags_updated(one)
        if one.has("x"):
            _on_object_moved(one)
            _on_object_owner_changed(one)
            world.apply_object_loiter_offset_changed(one)
        _on_object_state_changed(one)

func _on_objects_deleted(data: Dictionary) -> void:
    for id in data.get("ids", []):
        _on_object_deleted({"id": id})

func _on_object_moved(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    var node: Node2D = world.placed_objects[obj_id]
    var new_pos = Vector2(data.get("x", 0.0), data.get("y", 0.0))
    # Visibility toggle to prevent HTML5 y-sort ghost
    node.visible = false
    node.position = new_pos
    node.visible = true
    # A stall's inside retakes its sort point from the new tile (LLM-1118).
    world.sync_back_layer(node)
    _building_changed(node)

func _on_object_owner_changed(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    var node: Node2D = world.placed_objects[obj_id]
    var owner = data.get("owner", "")
    if owner == null:
        owner = ""
    node.set_meta("owner", owner)

func _on_object_display_name_changed(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    var node: Node2D = world.placed_objects[obj_id]
    var display_name = data.get("display_name", "")
    if display_name == null:
        display_name = ""
    node.set_meta("display_name", display_name)

## A placement became a first-class Structure (LLM-250). Flip has_interior on the
## existing node so this client stops treating the building as a bare prop:
## clicking it now dispatches structure_enter (walk inside) rather than
## object_visit (walk to its loiter slot), and it becomes a valid home/work
## assignment target. Without this an already-open client only learns of the
## promotion by re-fetching the object snapshot — i.e. a full page reload.
##
## Idempotent, so no echo-suppression is needed: the client that placed the
## building already set has_interior locally off the promote route's 200
## (world.gd _promote_to_structure) and simply re-sets it here. Promotion is
## one-way — no event ever clears has_interior.
func _on_object_promoted_to_structure(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    world.placed_objects[obj_id].set_meta("has_interior", true)
    _building_changed(world.placed_objects[obj_id])

# Debounce terrain reloads — painting triggers frequent saves
var _terrain_reload_timer: float = 0.0
const TERRAIN_RELOAD_DELAY: float = 1.0

func _on_terrain_updated(data: Dictionary) -> void:
    # Not for the painter, who has this land already. His other tabs need it.
    if world == null or not world.terrain_saver.land_changed(str(data.get("version", ""))):
        return
    # Debounce: reset timer on each event, only reload after a pause
    _terrain_reload_timer = TERRAIN_RELOAD_DELAY

func _on_object_state_changed(data: Dictionary) -> void:
    if world == null:
        return
    var obj_id = data.get("id", "")
    if not world.placed_objects.has(obj_id):
        return
    var node: Node2D = world.placed_objects[obj_id]
    var new_state: String = data.get("state", "")
    var asset_id: String = node.get_meta("asset_id", "")
    var old_state := str(node.get_meta("current_state", ""))
    # A full-grown tree is felled: it falls from the picture that it shows now.
    var felling := ForestTree.is_felled(old_state) or ForestTree.is_felled(new_state)
    var standing: Dictionary = world.standing_tree(node, old_state, new_state) if felling else {}
    # The state the server says, kept even when it cannot be drawn below.
    node.set_meta("current_state", new_state)
    object_state_changed.emit(str(obj_id))
    if Camp.tent_raised(asset_id, old_state, new_state):
        world.camp_tent_raised(node)
        # The new tent is a structure now: its room plan is not in the set
        # loaded at login.
        Catalog.reload_rooms()
    _redraw_object(node)
    if felling:
        world.sync_felled_tree(node, standing)

## A business crossed into another condition of wear, or was mended: draw it so.
func _on_object_condition_changed(data: Dictionary) -> void:
    if world == null:
        return
    var node = world.placed_objects.get(data.get("id", ""), null)
    if node == null or not is_instance_valid(node):
        return
    node.set_meta("condition", str(data.get("condition", "")))
    _redraw_object(node)
    object_condition_changed.emit(str(data.get("id", "")))

## A hearth was stoked (LLM-1224): it burns until lit_until (absent: out). The
## Tavern's and the Inn's chimneys smoke by it.
func _on_object_hearth_changed(data: Dictionary) -> void:
    if world == null:
        return
    var node = world.placed_objects.get(data.get("id", ""), null)
    if node == null or not is_instance_valid(node):
        return
    node.set_meta("hearth_lit_until", world._iso_to_unix(str(data.get("lit_until", ""))))
    world.sync_hearth_smoke(node)

## A home's fire is out for want of wood, or to save it, or can burn again (LLM-1581).
func _on_home_fire_changed(data: Dictionary) -> void:
    if world == null:
        return
    var node = world.placed_objects.get(data.get("id", ""), null)
    if node == null or not is_instance_valid(node):
        return
    node.set_meta("home_fire_out", bool(data.get("out", false)))
    world.sync_home_smoke(node)

## Draw a placed object's sprite again, from its state and condition metas. A
## stall whose keeper is on the way out stays open until they are.
func _redraw_object(node: Node2D) -> void:
    var asset_id: String = node.get_meta("asset_id", "")
    var state_info = Catalog.get_state(asset_id, str(node.get_meta("current_state", "")))
    if state_info == null:
        return
    state_info = Catalog.placed_look(state_info, str(node.get_meta("condition", "")), node.get_meta("tags", []))
    var texture = Catalog.get_sprite_texture(state_info)
    if texture == null:
        return
    if world.stall_doors.hold(node, _redraw_object):
        return

    var asset = Catalog.assets.get(asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))

    # Remove old sprite child(ren) and replace with new one (handles
    # Sprite2D <-> AnimatedSprite2D swap). No `break` — Godot's queue_free
    # defers to end-of-frame, so a state change arriving before the
    # previous frame's queued sprite has actually been freed leaves
    # multiple sprite children in place. Stopping at the first match
    # would free the newest one and leak the older(s), accumulating
    # over rapid state flips. Observed on Ezekiel's Blacksmith: 12+
    # state flips today, including a cluster of 5 within 70 seconds at
    # 11:00-11:01 UTC, produced a visible stale-sprite stack alongside
    # the current one.
    for child in node.get_children():
        if child is Sprite2D or child is AnimatedSprite2D:
            child.queue_free()

    var new_sprite: Node2D = world._create_sprite_node(state_info, texture, anchor_x, anchor_y, world._asset_render_scale(asset), asset)
    node.add_child(new_sprite)
    # A stall's back layer follows its state: its inside when it opens, its
    # side wall alone when it closes (LLM-1118, LLM-1162).
    world.sync_back_layer(node)

    # State flipped — update the light to match. Lit states get a glow, unlit
    # states strip it. This also drives the day/night lamp cycle via the bulk
    # UPDATE in the engine's phase transition.
    world.attach_state_light(node, state_info)
    # A front door standing open goes back over the new picture (LLM-1225).
    world.building_doors.draw(node)

func _on_world_phase_changed(data: Dictionary) -> void:
    if world == null:
        return
    var phase: String = data.get("phase", "day")
    # forced marks an operator force-phase (LLM-578) — rendered as a short
    # sweep so the buttons of the settings window visibly respond; scheduled dawn/dusk
    # transitions keep the hour-long sunset pace.
    world.set_phase(phase, true, data.get("forced", false))

## Server says the world weather changed (LLM-117). Raises / clears the storm
## FX overlay via world.set_weather (which delegates to the storm CanvasLayer).
## Tweened — a forced or auto storm rolls in rather than snapping.
func _on_world_weather_changed(data: Dictionary) -> void:
    if world == null:
        return
    var weather: String = data.get("weather", "clear")
    world.set_weather(weather, true)

## Server says an NPC is starting a walk. The v2 engine sends the full
## cost-weighted TILE path it computed (road-preferring, building-avoiding) —
## not a precomputed world-pixel path. Convert the tile waypoints to world
## pixels through the VillageApi seam, then drive the same per-frame
## interpolation machinery (world._tick_npc_walk) the v1 path used. Movement is
## paced at the engine's locomotion rate (1 tile / 200ms) so the visual arrival
## lines up with the authoritative npc_arrived.
##
## Supersede: a fresh npc_walking for an actor overwrites its "walking" meta,
## which cancels any in-flight local nav for the superseded attempt. The engine
## emits no terminal frame for a superseded attempt, and WebSocket delivery is
## ordered, so the overwrite is the whole supersede mechanism (no attempt_id
## filtering needed). attempt_id is stored for correlation/debugging.
func _on_npc_walking(data: Dictionary) -> void:
    if world == null:
        return
    var npc_id: String = data.get("id", "")
    if not world.placed_npcs.has(npc_id):
        return
    var container: Node2D = world.placed_npcs[npc_id]
    if str(data.get("dest_kind", "")) == "cart" and world.carts != null:
        # He leads a cart (LLM-1578), and is drawn beside its team.
        world.end_well_walk_back(container)
        world.carts.announce(container, data)
        npc_walking.emit(npc_id)
        return

    # v2 path: tile waypoints, inclusive of the start
    # tile at index 0. Convert each to a world-pixel position.
    var world_path: Array = []
    for p in data.get("path", []):
        world_path.append(VillageApi.tile_to_world(int(p.get("x", 0)), int(p.get("y", 0))))
    if world_path.is_empty():
        return

    var engine_start: Vector2 = world_path[0]

    # Interpolation origin. The engine emits npc_walking only when a
    # destination is first set or CHANGED, and maps NO per-tile event to the
    # client — so between npc_walking and npc_arrived the client interpolates
    # the path off its OWN clock at a nominal constant speed, with no
    # tile-by-tile truth correction. A detour and a wait are told
    # (npc_way_changed), but the engine paces variably, so over a route the
    # sprite drifts AHEAD of the engine's real tile.
    #
    # On a SUPERSEDE (a new npc_walking while one is still in flight),
    # world_path[0] is the engine's REAL current tile — which is BEHIND the
    # drifted-ahead render position. ZBBS-HOME-335 eased the new leg from the
    # drifted container.position into a path whose head is that earlier real
    # tile, so the first leg ran BACKWARD: the visible snap-back / teleport.
    # We restore the pre-335 behavior of snapping to the engine-authoritative
    # tile (world_path[0]) at supersede and walking FORWARD from there. There
    # are no per-tile events to clamp against, so snapping to truth here is the
    # only correction point between start and arrival; the authoritative
    # npc_arrived still snaps to the true endpoint, so drift can't accumulate
    # past a single walk. A FRESH walk (no prior "walking" meta — idle, or just
    # un-hidden from indoors) also begins at engine_start, placing a body that
    # inside=true had kept frozen elsewhere onto the path before animating.
    var origin: Vector2 = engine_start
    # The actor stands on world_path[0] (== origin), so the waypoints to walk
    # through are the remainder of the path in both the fresh and supersede
    # cases.
    var waypoints: Array = world_path.slice(1)

    # A keeper at their stall's counter walks to its door first (LLM-1189): the
    # engine has them on the door tile already. With nowhere to go they stay.
    var speed: float = VillageApi.walk_speed_px_per_s() * world.npc_walk_speed_factor(container)
    var doors: Array = []
    var way_out: Dictionary = world.stall_doors.way_out(container, world_path)
    if not way_out.is_empty():
        if waypoints.is_empty():
            return
        origin = container.position
        waypoints = way_out["path"]
        speed *= way_out["speed"]
        doors.append(way_out["door"])
    var door_ahead: Dictionary = world.stall_doors.door_at(world_path[-1])
    if not door_ahead.is_empty():
        doors.append(door_ahead)

    # If the NPC was indoors when the walk started, the inside_changed
    # broadcast should have un-hidden them — but defensively ensure it here so a
    # reordered / missed event doesn't leave them invisible during the walk.
    container.set_meta("inside", false)
    container.visible = true
    # Discontinuous snap to the engine-authoritative tile (see _snap_npc_to for
    # the y-sort ghost workaround this routes through).
    _snap_npc_to(container, origin)

    if waypoints.is_empty():
        # No-op move (already on the goal tile). Nothing to animate; the
        # authoritative npc_arrived will idle it.
        container.remove_meta("walking")
        return

    var walk := {
        "start_pos": origin,
        "path": waypoints,
        # Waterfowl lerp at half speed to match the engine's every-2nd-tick
        # advance (LLM-580 — see world.npc_walk_speed_factor's lockstep note).
        "speed": speed,
        "started_at_s": Time.get_ticks_msec() / 1000.0,
        "attempt_id": int(data.get("attempt_id", 0)),
        "doors": doors,
    }
    container.set_meta("walking", walk)
    # A drinker still walking back from a well stops that walk (LLM-1231).
    world.end_well_walk_back(container)

    # Kick off walk animation in the first leg's direction.
    var first_dir: Vector2 = waypoints[0] - origin
    var facing: String = world.facing_from_vec(first_dir)
    container.set_meta("facing", facing)
    world.play_npc_animation(container, facing, "walk")
    npc_walking.emit(npc_id)

## Up to this far from the way they are said to be on (world px), a walker goes
## straight over to it. From further off that could lead through a wall.
const WAY_NEAR := 48.0
## How far a walker's pace may change to be in step with the engine again.
const WAY_PACE_MIN := 0.85
const WAY_PACE_MAX := 1.25

## Server says a walk goes on by another way, round somebody or to another spot, or
## that the walker has to wait: a path of the one tile they stand on (LLM-1583).
## They go over to it from where they are drawn. The walk itself is the same, so
## nothing else about it changes.
func _on_npc_way_changed(data: Dictionary) -> void:
    if world == null:
        return
    var npc_id: String = data.get("id", "")
    var way: Array = data.get("path", []).map(func(p): return VillageApi.tile_to_world(int(p.get("x", 0)), int(p.get("y", 0))))
    if way.is_empty() or not world.placed_npcs.has(npc_id):
        return
    var container: Node2D = world.placed_npcs[npc_id]
    if _is_superseded_terminal(container, data):
        return
    var was = container.get_meta("walking") if container.has_meta("walking") else {}
    var speed: float = VillageApi.walk_speed_px_per_s() * world.npc_walk_speed_factor(container)
    var waits := way.size() == 1
    # Whoever has not come out by their stall's door yet still does so first.
    var doors: Array = []
    var way_out: Dictionary = world.stall_doors.way_out(container, way)
    var waypoints: Array
    if not way_out.is_empty():
        waypoints = way_out["path"]
        speed *= way_out["speed"]
        doors.append(way_out["door"])
    else:
        # The door behind them shuts once they are away from it.
        doors.append_array(was.get("doors", []).filter(func(d): return d["leaving"]) if was is Dictionary else [])
        waypoints = _way_from(container.position, way)
        if container.position.distance_to(waypoints[0]) > WAY_NEAR:
            # Drawn behind, they come by the way they were on. Else they are put there.
            var behind := _way_up_to(container.position, was.get("path", []) if was is Dictionary else [], way[0])
            if behind.is_empty():
                _snap_npc_to(container, way[0])
            waypoints = behind + way
        if not waits:
            var length := 0.0
            var at := container.position
            for point in waypoints:
                length += at.distance_to(point)
                at = point
            # Half a tile behind the engine's tile, which jumps ahead at each step.
            var told := (way.size() - 0.5) * VillageApi.tile_size
            speed *= clampf(length / told, WAY_PACE_MIN, WAY_PACE_MAX)
    if not waits:
        var door_ahead: Dictionary = world.stall_doors.door_at(way[-1])
        if not door_ahead.is_empty():
            doors.append(door_ahead)
    container.set_meta("walking", {
        "start_pos": container.position,
        "path": waypoints,
        "speed": speed,
        "started_at_s": Time.get_ticks_msec() / 1000.0,
        "attempt_id": int(data.get("attempt_id", 0)),
        "doors": doors,
        "waits": waits,
        # Walking on after this client loaded: see resume_walk.
        "finish_idle": was is Dictionary and bool(was.get("finish_idle", false)) and not waits,
    })
    for point in waypoints:
        if container.position.distance_to(point) > 0.01:
            var facing: String = world.facing_from_vec(point - container.position)
            container.set_meta("facing", facing)
            world.play_npc_animation(container, facing, "walk")
            break

## The points of a way still to walk for somebody drawn at `at`: from the first tile,
## or, for one who is drawn past it, from the end of the piece they are beside.
func _way_from(at: Vector2, way: Array) -> Array:
    var first := 0
    var nearest := at.distance_to(way[0])
    for i in range(1, mini(way.size(), 4)):
        var beside := Geometry2D.get_closest_point_to_segment(at, way[i - 1], way[i])
        if at.distance_to(beside) < nearest - 0.01:
            nearest = at.distance_to(beside)
            first = i
    return way.slice(first)

## What is left to walk of an old way, for somebody drawn at `at`, up to where the new
## one's first tile is the next step. Empty when it does not come by there.
func _way_up_to(at: Vector2, old: Array, first: Vector2) -> Array:
    var from := 0
    var nearest := INF
    for i in range(1, old.size()):
        var off := at.distance_to(Geometry2D.get_closest_point_to_segment(at, old[i - 1], old[i]))
        if off < nearest:
            nearest = off
            from = i
    for i in range(from, old.size()):
        if (old[i] as Vector2).distance_to(first) < VillageApi.tile_size * 1.01:
            return old.slice(from, i + 1)
    return []

## The rest of a walk someone was on when this client loaded (an /agents row's
## `walk`, LLM-1201). Its npc_arrived may have come while they were not drawn
## yet, so they stop at the end by themselves.
func resume_walk(data: Dictionary) -> void:
    _on_npc_walking(data)
    var container = world.placed_npcs.get(str(data.get("id", "")), null) if world != null else null
    if container != null and container.has_meta("walking"):
        container.get_meta("walking")["finish_idle"] = true


## Server says the NPC arrived at its destination. Snap position + facing,
## clear walking meta, switch to idle animation. Also re-emits as
## `npc_arrived` so listeners (main.gd's notice-board flow) can react
## to PC arrivals without re-reading the world container themselves.
func _on_npc_arrived(data: Dictionary) -> void:
    if world == null:
        return
    var npc_id: String = data.get("id", "")
    if not world.placed_npcs.has(npc_id):
        return
    var container: Node2D = world.placed_npcs[npc_id]
    # Stale-arrival guard (ZBBS-HOME-472). A route dispatches the next leg's
    # npc_walking in the SAME engine tick as the previous leg's npc_arrived, and
    # the two frames can reach the client with the arrival LAST. Clearing the
    # "walking" meta unconditionally below would then wipe the freshly-installed
    # next-leg walk, so the sprite teleports stop-to-stop (and "vanishes" on the
    # final home leg, since its walk never animates before the inside-flip hides
    # it) instead of walking. Ignore an arrival older than the in-flight walk.
    if _is_superseded_terminal(container, data):
        return
    # v2 npc_arrived carries TILE coords; convert to world pixels.
    var final_pos: Vector2 = VillageApi.tile_to_world(int(data.get("x", 0)), int(data.get("y", 0)))
    var final_x: float = final_pos.x
    var final_y: float = final_pos.y
    # v2 npc_arrived carries NO facing — the client derives it. Default to ""
    # so the fallback below uses the actor's last movement-derived facing meta
    # (set per walk leg in _tick_npc_walk) rather than snapping everyone south.
    var facing: String = String(data.get("facing", ""))
    # Empty-facing fallback (ZBBS-HOME-225). Dictionary.get returns the
    # value when the key is present, default only when missing — so a
    # broadcast carrying `"facing": ""` ends up here as the empty string,
    # not as "south". Composing `"_idle"` as the animation name silently
    # fails the has_animation lookup in play_npc_animation, leaving the
    # previous walk animation looping on a stationary actor. Falling back
    # to the container's last known facing meta restores a real direction;
    # "south" is the catch-all for a fresh actor with no meta yet.
    if facing == "":
        facing = String(container.get_meta("facing", "south"))
        if facing == "":
            facing = "south"

    # npc_arrived carries `structure_id` — the structure the actor ended inside,
    # empty when it arrived outdoors (arrivedWireDTO.StructureID, from the
    # engine's ActorArrived.FinalStructureID). This is the ONLY post-load signal
    # the client gets for an inside change: v2 emits no npc_inside_changed and the
    # /api/village/npcs list isn't polled. So update the container's inside meta
    # from it and re-apply the inside-dependent render — sprite visibility + the
    # stand-offset reposition — that the walk path otherwise skips. Without this a
    # keeper who walks into a see-through stall sticks in the doorway instead of
    # moving behind the counter (stand_offset), and an actor who walks into an
    # opaque building stays visible at the door. The helpers are
    # visible_when_inside-aware, so this is correct for every structure type
    # (stall repositions, tavern/inn/house hides) and for walking back OUT (empty
    # structure_id → outside → visible, no reposition) without special-casing.
    var inside_structure_id_val = data.get("structure_id", null)
    var inside_structure_id: String = str(inside_structure_id_val) if inside_structure_id_val != null else ""
    var inside: bool = inside_structure_id != ""
    container.set_meta("inside", inside)
    container.set_meta("inside_structure_id", inside_structure_id)
    if inside and _walk_to_counter(container, inside_structure_id, int(data.get("attempt_id", 0))):
        npc_arrived.emit(npc_id, final_x, final_y, facing)
        return
    if not inside and world.stall_doors.leaving_for(container, final_pos):
        # Out of a stall and still on the way: the walk goes on by its door. A
        # straight line from here could cut through the stall.
        var walk: Dictionary = container.get_meta("walking")
        walk["finish_idle"] = true
        walk["finish_facing"] = String(data.get("facing", ""))
    elif _arrival_should_ease(container, final_pos, inside):
        # LLM-640: walk the remainder instead of snapping — install a finishing
        # leg on the ordinary "walking" machinery. The tick owns facing while it
        # runs and plays idle when it parks (finish_idle — world._tick_npc_walk);
        # logical arrival (inside meta, visibility, the signal below) is
        # unchanged and immediate. A next route leg's npc_walking supersedes
        # this like any walk, via the meta overwrite.
        container.set_meta("walking", {
            "start_pos": container.position,
            "path": [final_pos],
            "speed": VillageApi.walk_speed_px_per_s() * world.npc_walk_speed_factor(container),
            "started_at_s": Time.get_ticks_msec() / 1000.0,
            "attempt_id": int(data.get("attempt_id", 0)),
            "finish_idle": true,
            # The arrival-computed facing, applied at the final idle so the ease
            # branch honours an authoritative facing exactly like the snap
            # branch would (today v2 arrivals carry none and this equals the
            # travel direction; the field keeps the branches symmetric if a
            # server payload ever supplies one). Travel direction still drives
            # facing while the remainder is walking.
            "finish_facing": facing,
        })
    else:
        # Discontinuous snap to the authoritative endpoint (see _snap_npc_to):
        # arrived inside (masked by hide/stand-offset below), already there, or
        # drifted too far to walk it off.
        _snap_npc_to(container, final_pos)
        container.set_meta("facing", facing)
        container.remove_meta("walking")
        world.play_npc_animation(container, facing, "idle")
        # Arrived at a rest spot sits (LLM-765).
        world._apply_activity_animation(container)
    # The inside render runs AFTER the snap: the snap writes the door tile and,
    # on a jump over one tile, forces visible=true, so applied before it the
    # stand-offset and the hide were both undone — a keeper or hired hand who
    # walked into a stall stood in its doorway. Inside arrivals never ease, so
    # the eased branch only ever gets the outdoor no-op (visible, no reposition).
    container.visible = world._compute_npc_visible(inside, inside_structure_id)
    world._apply_stand_offset_if_applicable(container, inside, inside_structure_id)
    # LOGICAL arrival, in both branches: in the eased case the container is
    # still finishing its lerp (walking meta live, walk animation playing) when
    # this fires. Audited (LLM-640): the signal's sole subscriber is
    # main._on_event_npc_arrived, which keys on npc_id == the player's PC and
    # its own pending flags (talk-panel refresh, notice-board open) and never
    # reads the container node — deferring would only delay PC-facing UI. A
    # future subscriber that needs the VISUAL stop must not assume the
    # container is parked or idling when this fires.
    npc_arrived.emit(npc_id, final_x, final_y, facing)

## Walk a keeper the engine has just put inside their stall in by its door to the
## counter (LLM-1189). False when there is no such walk: they are put there.
func _walk_to_counter(container: Node2D, structure_id: String, attempt_id: int) -> bool:
    var way_in: Array = world.stall_doors.way_in(container, structure_id)
    if way_in.is_empty():
        return false
    container.visible = true
    container.set_meta("walking", {
        "start_pos": container.position,
        "path": way_in,
        "speed": VillageApi.walk_speed_px_per_s() * world.npc_walk_speed_factor(container),
        "started_at_s": Time.get_ticks_msec() / 1000.0,
        "attempt_id": attempt_id,
        "finish_idle": true,
        "finish_facing": world.COUNTER_FACING,
        "doors": [{"stall": structure_id, "at": world.inside_point(structure_id, "door"), "leaving": false}],
    })
    return true

## Server says an accepted walk failed to reach its goal (blocked / unreachable
## / invalidated). Stop local nav and snap to where the engine says the actor
## stopped, then idle. Distinct from npc_arrived so the viewer doesn't render an
## arrival that never happened. x/y are TILE coords, like
## npc_arrived.
func _on_npc_move_stopped(data: Dictionary) -> void:
    if world == null:
        return
    var npc_id: String = data.get("id", "")
    if not world.placed_npcs.has(npc_id):
        return
    var container: Node2D = world.placed_npcs[npc_id]
    # Same stale-terminal guard as _on_npc_arrived: a move_stopped for a leg the
    # client has already superseded must not snap/clear the live walk.
    if _is_superseded_terminal(container, data):
        return
    var stop_pos: Vector2 = VillageApi.tile_to_world(int(data.get("x", 0)), int(data.get("y", 0)))
    # Stopped before they were out of their stall's door: back to the counter.
    var door: Dictionary = world.stall_doors.door_at(stop_pos)
    if not door.is_empty() and _walk_to_counter(container, door["stall"], int(data.get("attempt_id", 0))):
        container.set_meta("inside", true)
        container.set_meta("inside_structure_id", door["stall"])
        return
    # Same discontinuous-snap class as arrival/supersede: the render position can
    # have drifted a tile+ from where the engine halted, so route through the
    # y-sort ghost workaround (see _snap_npc_to) instead of a bare write.
    _snap_npc_to(container, stop_pos)
    container.remove_meta("walking")
    var facing: String = String(container.get_meta("facing", "south"))
    if facing == "":
        facing = "south"
    world.play_npc_animation(container, facing, "idle")

## True when a walk frame (npc_arrived / npc_move_stopped / npc_way_changed) belongs to a
## leg the client has already superseded with a newer npc_walking. attempt_id
## increments once per dispatched leg (engine MoveActor), and _on_npc_walking
## stores the attempt_id of the walk it installed; a terminal frame whose
## attempt_id is strictly lower concludes a leg that no longer owns the sprite,
## so acting on it (snap to its endpoint + remove the "walking" meta) would
## cancel the live walk and freeze the sprite until the next snap. attempt_id 0
## (absent on either side) disables the check, falling back to the old
## unconditional behavior for any pre-attempt_id frame.
func _is_superseded_terminal(container: Node2D, data: Dictionary) -> bool:
    if not container.has_meta("walking"):
        return false
    var walking_meta = container.get_meta("walking")
    # The walk meta is always a Dictionary (see _on_npc_walking), but this helper
    # now gates BOTH terminal handlers, so a malformed value must not throw and
    # break arrival handling — treat anything non-Dictionary as "not superseded".
    if not walking_meta is Dictionary:
        return false
    var frame_attempt: int = int(data.get("attempt_id", 0))
    var walk_attempt: int = int(walking_meta.get("attempt_id", 0))
    return frame_attempt != 0 and walk_attempt != 0 and frame_attempt < walk_attempt

## LLM-640: whether an arrival should EASE into the authoritative endpoint
## instead of snapping. The client lerps a walk on its own clock with no
## per-tile correction, so the engine's npc_arrived routinely lands while the
## lerp is still short of the goal — the old unconditional snap yanked the
## sprite forward right as it stopped (worst on slow walkers, whose engine
## cadence runs a systematic one-tick ahead of the half-speed lerp). Easing
## keeps the endpoint authoritative but walks the remainder.
##
## Snap still wins when: the actor arrived INSIDE a structure (the hide /
## stand-offset reposition masks the correction), the remainder is a couple of
## px (the drifted-AHEAD case — already there), or the drift is huge (missed
## frames / teleports; _snap_npc_to's y-sort ghost workaround exists for that).
const ARRIVAL_EASE_MIN_PX: float = 2.0
const ARRIVAL_EASE_MAX_PX: float = 96.0  # 3 tiles at 32px — beyond this, snap

func _arrival_should_ease(container: Node2D, final_pos: Vector2, inside: bool) -> bool:
    if inside:
        return false
    var dist: float = container.position.distance_to(final_pos)
    return dist > ARRIVAL_EASE_MIN_PX and dist <= ARRIVAL_EASE_MAX_PX

## Snap an NPC container to an authoritative position, wrapping the write in the
## HTML5/WebGL y-sort ghost workaround (visible=false; move; visible=true — the
## same fix _on_object_moved uses) ONLY when the jump exceeds one grid step. A
## large discontinuous move re-sorts the y-sorted $Objects tree and can drop this
## sprite (and its neighbors) for a frame; a small re-seat doesn't. Chebyshev
## (per-axis max) so a one-tile diagonal counts as one tile, not √2·tile. The
## per-frame lerp in _tick_npc_walk must NOT route through here — toggling every
## frame would itself flicker.
func _snap_npc_to(container: Node2D, pos: Vector2) -> void:
    var dx: float = abs(pos.x - container.position.x)
    var dy: float = abs(pos.y - container.position.y)
    if max(dx, dy) > float(VillageApi.tile_size):
        container.visible = false
        container.position = pos
        container.visible = true
    else:
        container.position = pos
