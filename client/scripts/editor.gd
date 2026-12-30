extends CanvasLayer
## Editor — handles object placement, selection, drag-to-move, and deletion.
## Sits on a CanvasLayer so UI elements stay screen-fixed.
## Coordinates with camera.gd (disables left-click pan when active).
##
## All mouse handling runs in _input (before GUI Controls) to prevent the
## editor panel from swallowing events. A position check skips clicks
## that land on the UI panel area.

signal object_selected(info: Dictionary)
signal object_deselected
signal npc_selected(info: Dictionary)
signal npc_deselected
signal mode_changed(mode: Mode)

## Emitted on every mouse motion over the map (not over sidebar / top bar)
## while edit mode is active. Throttled to only fire when the tile changes.
## Wired by main.gd to update the top-bar cursor-tile readout.
signal cursor_tile_changed(tile_x: int, tile_y: int)

enum Mode { SELECT, PLACE, MOVE, TERRAIN, ASSIGN_HOME, ASSIGN_WORK, FIELD }

var current_mode: Mode = Mode.SELECT
var selected_asset_id: String = ""
var selected_object: Node2D = null
var selected_npc: Node2D = null
var ghost_sprite: Sprite2D = null
var active: bool = false

# NPC placement state — when _placing_npc is true, the PLACE-mode click path
# creates a new NPC via POST /api/village/npcs instead of placing an object.
# Mutually exclusive with selected_asset_id being set.
var _placing_npc: bool = false
var _placing_npc_sprite: Dictionary = {}
var _placing_npc_name: String = ""

# NPC selection border (added as a child of the selected NPC container)
var _npc_selection_border: Node2D = null

# When true, a popup overlay is open — skip all map input
var popup_open: bool = false
## The game menu's panel (LLM-1393), which can hang over the map while editing.
## Set by main.gd.
var menu_panel: Control = null

# Set to true when the editor consumes a left-click (object hit, placement, etc.)
# Camera checks this to decide whether left-click should pan.
var left_click_used: bool = false

# Throttle state for cursor_tile_changed — don't re-emit every pixel of
# mouse motion, only when the hovered tile actually changes.
var _last_cursor_tile: Vector2i = Vector2i(-9999, -9999)

# Selection border node — added as child of selected object. Outlines the
# asset's PATHFIND footprint (per-side tile counts from the catalog), not
# the sprite pixel rect, so what you see is what the pathfinder blocks.
# Each of the 4 edges is grabbable to drag-resize that side. See
# _on_footprint_edge_press / _on_footprint_drag.
var _selection_border: Node2D = null

# Footprint drag state. _footprint_resize_side is one of: "" (no drag),
# "left", "right", "top", "bottom".
const TILE_SIZE: float = 32.0
const FOOTPRINT_EDGE_HIT_PX: float = 8.0  # screen-pixel hit slop on each side
const FOOTPRINT_HANDLE_PX: float = 12.0  # drawn size of the mid-edge drag handle squares
var _footprint_resize_side: String = ""
var _footprint_resize_start_value: int = 0
var _footprint_resize_start_world: Vector2 = Vector2.ZERO

# Door marker drag state — editor for asset.door_offset_{x,y}. Only shown
# when the selected object is a structure. The marker is a child of the
# structure node; _door_marker_asset_id pins which asset it belongs to so
# a mid-drag asset broadcast doesn't repaint over our in-flight change.

var _door_marker: Node2D = null
var _door_marker_asset_id: String = ""
# Stand marker — orange counterpart to the blue door marker. Only shown
# when the asset has a door tile AND visible_when_inside=true (market-stall style
# structures where the NPC renders inside the footprint). Falls back to
# the door position when stand_offset is unset.
var _stand_marker: Node2D = null
var _stand_marker_asset_id: String = ""
var _stand_dragging: bool = false
var _stand_drag_start_offset: Vector2 = Vector2.ZERO
var _door_dragging: bool = false
var _door_drag_start_offset: Vector2 = Vector2.ZERO  # tile offset (could be -Inf,-Inf for "none")
# Loiter marker (ZBBS-075) — green per-INSTANCE marker for where visiting
# NPCs stand outside this placement. Distinct from door (per-asset entry
# tile) and stand (per-asset interior render). Always shown for any
# selected placement; admins drag onto a sensible loiter spot for places
# people visit, ignore otherwise. Pinned to object_id (placement uuid),
# not asset_id, since the same asset may be a tavern in one
# placement and a plain house in another with different loiter needs.
var _loiter_marker: Node2D = null
var _loiter_marker_object_id: String = ""
var _loiter_dragging: bool = false
var _loiter_drag_start_offset: Vector2 = Vector2.ZERO

# Terrain painting state
var _terrain_type: int = 0
var _terrain_painting: bool = false
var _terrain_save_timer: float = 0.0
const TERRAIN_SAVE_DELAY: float = 2.0

# Confirmation dialog reused for object / NPC deletes. Wired in _ready().
# Action to run on confirm is staged in _pending_delete; "" means no pending
# action so a stray confirmed signal can't trigger anything.
var _delete_dialog: ConfirmationDialog = null
var _pending_delete: String = ""

# Drag-to-move state
var _dragging: bool = false
var _drag_start_world: Vector2 = Vector2.ZERO
var _drag_start_obj_pos: Vector2 = Vector2.ZERO
## 4px was too tight — a normal mouse wobble during a click would cross
## it and either (a) drag a structure slightly (hence the "stuff keeps
## moving north" drift) or (b) cancel an NPC walk-pending so the release
## does nothing. 10px tolerates wobble but still feels like a click.
var _drag_threshold: float = 10.0
var _drag_pending: bool = false
var _drag_mouse_start: Vector2 = Vector2.ZERO

# UI panel area — fallback constant used when editor_panel_ref isn't set.
# The selection panel is wider than this when an NPC is selected, so prefer
# the live rect via _panel_right_edge() at runtime.
const PANEL_WIDTH_FALLBACK: float = 240.0
const TOP_BAR_HEIGHT: float = 40.0

# References
@onready var world: Node2D = get_node("/root/Main/World")
@onready var camera: Camera2D = get_node("/root/Main/Camera")

# The field tool in the panel (field_tool.gd) — set by main.gd. In FIELD mode
# the mouse on the ground is its own.
var field_tool: Control = null

# Editor side panel — set by main.gd. Used by _is_over_ui and _edge_pan to
# compute the live UI/map boundary instead of trusting PANEL_WIDTH_FALLBACK.
var editor_panel_ref: Control = null

## Right edge of the editor panel in viewport coordinates. Tracks panel
## width changes (selection makes it wider). Falls back to a constant if
## the panel reference hasn't been wired yet or the panel is hidden.
func _panel_right_edge() -> float:
    if editor_panel_ref != null and editor_panel_ref.visible:
        return editor_panel_ref.get_global_rect().end.x
    return PANEL_WIDTH_FALLBACK

func _ready() -> void:
    ghost_sprite = Sprite2D.new()
    ghost_sprite.centered = false
    ghost_sprite.scale = Vector2(2, 2)
    ghost_sprite.modulate = Color(1, 1, 1, 0.5)
    ghost_sprite.visible = false
    ghost_sprite.z_index = 1000
    world.add_child(ghost_sprite)

    # Fence-run rubber-band preview (LLM-637): one ghost per segment, world
    # space, above everything like the ghost sprite.
    _fence_preview = Node2D.new()
    _fence_preview.z_index = 1000
    _fence_preview.visible = false
    world.add_child(_fence_preview)

    # Single confirmation dialog reused for both object and NPC deletes.
    # Title and body text are set per-call; on confirmed we dispatch on
    # _pending_delete. Adding to self (CanvasLayer) is fine in Godot 4 —
    # Window-derived dialogs render at viewport scale regardless of parent.
    _delete_dialog = ConfirmationDialog.new()
    _delete_dialog.dialog_hide_on_ok = true
    add_child(_delete_dialog)
    _delete_dialog.confirmed.connect(_on_delete_confirmed)
    _delete_dialog.canceled.connect(func(): _pending_delete = "")

## Returns true if the screen position is over the editor UI panel area.
func _is_over_ui(pos: Vector2) -> bool:
    if pos.y < TOP_BAR_HEIGHT:
        return true
    if pos.x < _panel_right_edge():
        return true
    if menu_panel != null and menu_panel.is_visible_in_tree() and menu_panel.get_global_rect().has_point(pos):
        return true
    return false

## All mouse input runs here — before GUI Controls can consume events.
func _input(event: InputEvent) -> void:
    if not active:
        return
    if popup_open:
        return

    # Cursor tile readout — emit before the "active operation" early
    # returns so the readout keeps updating during drags, placements,
    # terrain painting, etc. Only when the cursor is over the map.
    if event is InputEventMouseMotion and not _is_over_ui(event.position):
        var world_pos: Vector2 = world.get_global_mouse_position()
        var tile: Vector2i = VillageApi.world_to_tile(world_pos)
        if tile != _last_cursor_tile:
            _last_cursor_tile = tile
            cursor_tile_changed.emit(tile.x, tile.y)

    # --- Active operations that own all input until done ---

    # Footprint resize in progress — owns mouse motion + release.
    if _footprint_resize_side != "":
        if event is InputEventMouseMotion:
            _on_footprint_drag(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
            _commit_footprint_resize()
            get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_footprint_resize()
            get_viewport().set_input_as_handled()
        return

    # Door marker drag in progress — same ownership pattern as footprint.
    if _door_dragging:
        if event is InputEventMouseMotion:
            _door_drag_motion(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
            _commit_door_drag()
            get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_door_drag()
            get_viewport().set_input_as_handled()
        return

    # Stand marker drag — same pattern as door, independent state.
    if _stand_dragging:
        if event is InputEventMouseMotion:
            _stand_drag_motion(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
            _commit_stand_drag()
            get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_stand_drag()
            get_viewport().set_input_as_handled()
        return

    # Loiter marker drag — same shape as door/stand, per-instance state.
    if _loiter_dragging:
        if event is InputEventMouseMotion:
            _loiter_drag_motion(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
            _commit_loiter_drag()
            get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_loiter_drag()
            get_viewport().set_input_as_handled()
        return

    # Fence-run rubber-band in progress (LLM-637) — owns input until release.
    if _fence_dragging:
        if event is InputEventMouseMotion:
            _fence_drag_motion(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton:
            if event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
                _commit_fence_drag()
                get_viewport().set_input_as_handled()
            if event.button_index == MOUSE_BUTTON_RIGHT and event.pressed:
                _cancel_fence_drag()
                get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_fence_drag()
            get_viewport().set_input_as_handled()
        return

    # An outline of the field tool is drawn, pulled or moved (LLM-1635).
    if field_tool != null and field_tool.dragging():
        if event is InputEventMouseMotion:
            field_tool.drag_to(_screen_to_world(event.position))
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton:
            if event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
                # Let go over the panel, the last place on the ground counts.
                if not _is_over_ui(event.position):
                    field_tool.drag_to(_screen_to_world(event.position))
                field_tool.release()
                get_viewport().set_input_as_handled()
            if event.button_index == MOUSE_BUTTON_RIGHT and event.pressed:
                field_tool.cancel_drag()
                get_viewport().set_input_as_handled()
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            field_tool.cancel_drag()
            get_viewport().set_input_as_handled()
        return

    # Terrain painting: hold mouse to paint continuously
    if _terrain_painting:
        if event is InputEventMouseMotion:
            _paint_terrain_at(event.position)
            get_viewport().set_input_as_handled()
        if event is InputEventMouseButton:
            if event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
                _terrain_painting = false
                _terrain_save_timer = TERRAIN_SAVE_DELAY
                get_viewport().set_input_as_handled()
        return

    # Drag in progress: own all mouse events until release
    if _dragging or _drag_pending:
        if event is InputEventMouseMotion:
            if _drag_pending:
                var dist: float = event.position.distance_to(_drag_mouse_start)
                if dist >= _drag_threshold:
                    _drag_pending = false
                    _dragging = true
            if _dragging:
                _drag_move(event.position)
                get_viewport().set_input_as_handled()
        if event is InputEventMouseButton:
            if event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
                _on_left_release(event.position)
                get_viewport().set_input_as_handled()
            # Right-click cancels drag and snaps object back
            if event.button_index == MOUSE_BUTTON_RIGHT and event.pressed:
                _cancel_drag()
                get_viewport().set_input_as_handled()
        # Escape also cancels drag
        if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
            _cancel_drag()
            get_viewport().set_input_as_handled()
        return

    # --- New interactions (skip if over UI) ---

    if event is InputEventMouseButton:
        if _is_over_ui(event.position):
            return

        if event.button_index == MOUSE_BUTTON_LEFT and event.pressed:
            left_click_used = false
            _on_left_press(event.position)
        if event.button_index == MOUSE_BUTTON_LEFT and not event.pressed:
            left_click_used = false

        if event.button_index == MOUSE_BUTTON_RIGHT and event.pressed:
            if current_mode == Mode.PLACE:
                set_mode(Mode.SELECT)
                get_viewport().set_input_as_handled()
            elif current_mode == Mode.ASSIGN_HOME or current_mode == Mode.ASSIGN_WORK:
                # Cancel structure picking, return to normal select with NPC
                # still selected so the panel stays on the same villager.
                set_mode(Mode.SELECT)
                get_viewport().set_input_as_handled()
            elif current_mode == Mode.SELECT and selected_npc != null:
                _deselect_npc()
                get_viewport().set_input_as_handled()

    if event is InputEventMouseMotion:
        if current_mode == Mode.PLACE and ghost_sprite.visible:
            if selected_asset_id != "" and Catalog.is_fence_run_asset(selected_asset_id):
                # A fence ghost sits on the tile grid — the run is tile-aligned.
                var fence_tile: Vector2i = VillageApi.world_to_tile(_screen_to_world(event.position))
                ghost_sprite.global_position = _fence_tile_anchor_pos(fence_tile, Catalog.assets.get(selected_asset_id, {}))
            else:
                ghost_sprite.global_position = _screen_to_world(event.position)
            _apply_ghost_offset()

    # Keyboard shortcuts
    if event is InputEventKey and event.pressed:
        if event.keycode == KEY_DELETE:
            # Don't fire the global Delete shortcut when a Control has
            # keyboard focus — typing Delete in a LineEdit (e.g. the
             # name input in the edit sidebar) would otherwise nuke
            # the selected building. _input runs before GUI handling,
            # so the focused control hasn't had its chance yet; let it.
            if get_viewport().gui_get_focus_owner() != null:
                return
            if selected_npc != null:
                _delete_selected_npc()
                get_viewport().set_input_as_handled()
            elif selected_object != null:
                _delete_selected()
                get_viewport().set_input_as_handled()
        if event.keycode == KEY_ESCAPE:
            # In SELECT mode with an NPC selected, Esc deselects the NPC
            # rather than re-running set_mode(SELECT), which would no-op.
            # In ASSIGN_HOME/ASSIGN_WORK, Esc cancels picking but keeps the
            # NPC selected (set_mode(SELECT) preserves selection).
            if current_mode == Mode.ASSIGN_HOME or current_mode == Mode.ASSIGN_WORK:
                set_mode(Mode.SELECT)
            elif current_mode == Mode.SELECT and selected_npc != null:
                _deselect_npc()
            else:
                set_mode(Mode.SELECT)
            get_viewport().set_input_as_handled()

func _on_left_press(screen_pos: Vector2) -> void:
    match current_mode:
        Mode.PLACE:
            if not _placing_npc and selected_asset_id != "" and Catalog.is_fence_run_asset(selected_asset_id):
                _begin_fence_drag(screen_pos)
            else:
                _place_at_mouse(screen_pos)
            left_click_used = true
            get_viewport().set_input_as_handled()
        Mode.SELECT:
            # If an NPC is already selected, clicks either switch to a different
            # NPC or command the selected one to walk. The server's
            # findPathToAdjacent handles obstacle targets by routing to the
            # nearest walkable neighbor — same mechanism the lamplighter uses.
            if selected_npc != null:
                var npc_hit_sel: Node2D = _find_npc_at(screen_pos)
                if npc_hit_sel != null and npc_hit_sel != selected_npc:
                    _select_npc(npc_hit_sel)
                    left_click_used = true
                    get_viewport().set_input_as_handled()
                    return
                if npc_hit_sel == selected_npc:
                    # Re-click on the same NPC deselects (matches the intuitive
                    # "click again to toggle off" pattern). Right-click / Esc
                    # still work as alternatives.
                    _deselect_npc()
                    left_click_used = true
                    get_viewport().set_input_as_handled()
                    return
                # With an NPC selected, non-NPC map clicks are swallowed so a
                # click near a building doesn't steal selection to the object.
                # (ZBBS-HOME-309 removed the v1 admin walk-to that used to fire
                # here — NPC movement is autonomous in v2.) Deselect first (Esc,
                # right-click, re-click the NPC, or the Select tool) to pick
                # objects. left_click_used stays false so the camera can pan.
                return

            # Footprint drag HANDLES beat every marker (LLM-429): the small
            # handle squares stay grabbable even when a marker — door, stand,
            # or the loiter pin that defaults just south of the object — is
            # parked over that edge and would otherwise eat the click. The
            # full-edge _hit_test_footprint_edge below still runs AFTER the
            # markers, so the markers keep their drag zones along the rest of
            # the edge.
            if selected_object != null:
                var handle_side: String = _hit_test_footprint_handle(screen_pos, selected_object)
                if handle_side != "":
                    _begin_footprint_resize(handle_side, screen_pos)
                    left_click_used = true
                    get_viewport().set_input_as_handled()
                    return

            # If the selected object has a door marker and the click lands on
            # it, start a door drag. This takes priority over footprint edges
            # so the marker stays reachable when it overlaps a border.
            if selected_object != null and _hit_test_door_marker(screen_pos):
                _begin_door_drag(screen_pos)
                left_click_used = true
                get_viewport().set_input_as_handled()
                return

            # Stand marker has the same priority rules as the door marker —
            # a click on it starts a drag before any other interpretation.
            if selected_object != null and _hit_test_stand_marker(screen_pos):
                _begin_stand_drag(screen_pos)
                left_click_used = true
                get_viewport().set_input_as_handled()
                return

            # Loiter marker — same priority. Click takes precedence over
            # footprint-edge / drag-move / re-select.
            if selected_object != null and _hit_test_loiter_marker(screen_pos):
                _begin_loiter_drag(screen_pos)
                left_click_used = true
                get_viewport().set_input_as_handled()
                return

            # If there's already a selected object and the click is on its
            # footprint border edge, start a drag-resize instead of falling
            # through to object selection / drag-move.
            if selected_object != null:
                var side: String = _hit_test_footprint_edge(screen_pos, selected_object)
                if side != "":
                    _begin_footprint_resize(side, screen_pos)
                    left_click_used = true
                    get_viewport().set_input_as_handled()
                    return

            # NPC hit-testing takes priority over objects. NPCs stand on top of
            # obstacles z-wise, and clicking a villager should select the villager,
            # not whatever asset happens to share that screen pixel.
            var npc_hit: Node2D = _find_npc_at(screen_pos)
            if npc_hit != null:
                _select_npc(npc_hit)
                left_click_used = true
                get_viewport().set_input_as_handled()
                return

            var hit = _find_object_at(screen_pos)
            if hit != null:
                _select_object(hit)
                _drag_pending = true
                _drag_mouse_start = screen_pos
                _drag_start_world = _screen_to_world(screen_pos)
                _drag_start_obj_pos = hit.position
                left_click_used = true
                get_viewport().set_input_as_handled()
            else:
                _deselect()
                # Don't set left_click_used — let camera pan on empty space
        Mode.TERRAIN:
            if _terrain_type > 0:
                _terrain_painting = true
                _paint_terrain_at(screen_pos)
                left_click_used = true
                get_viewport().set_input_as_handled()
        Mode.FIELD:
            if field_tool != null and field_tool.press(_screen_to_world(screen_pos)):
                left_click_used = true
                get_viewport().set_input_as_handled()
        Mode.ASSIGN_HOME:
            _try_assign_structure(screen_pos, true)
            left_click_used = true
            get_viewport().set_input_as_handled()
        Mode.ASSIGN_WORK:
            _try_assign_structure(screen_pos, false)
            left_click_used = true
            get_viewport().set_input_as_handled()

func _on_left_release(screen_pos: Vector2) -> void:
    if _dragging:
        _drag_end(screen_pos)
    _drag_pending = false
    _dragging = false

func set_mode(new_mode: Mode) -> void:
    current_mode = new_mode
    if new_mode != Mode.PLACE:
        ghost_sprite.visible = false
        selected_asset_id = ""
        _placing_npc = false
        _placing_npc_sprite = {}
    # ASSIGN_HOME / ASSIGN_WORK intentionally preserve the NPC (and any
    # object) selection — the whole point is to act on the currently
    # selected NPC. Only PLACE/TERRAIN/MOVE force a clean slate.
    if new_mode != Mode.SELECT and new_mode != Mode.ASSIGN_HOME and new_mode != Mode.ASSIGN_WORK:
        _deselect()
        _deselect_npc()
    _dragging = false
    _drag_pending = false
    _terrain_painting = false
    if _fence_dragging or (_fence_preview != null and _fence_preview.visible):
        _fence_dragging = false
        _clear_fence_preview()
    mode_changed.emit(new_mode)

## Enter structure-picking mode for the currently selected NPC. Called from
## main when the user clicks the Set Home / Set Work button in the editor
## panel. If nothing is selected, no-op (the button shouldn't be clickable
## in that state anyway).
func begin_assign_home() -> void:
    if selected_npc == null:
        return
    set_mode(Mode.ASSIGN_HOME)

func begin_assign_work() -> void:
    if selected_npc == null:
        return
    set_mode(Mode.ASSIGN_WORK)

## Hit-test for a structure under the mouse; if found, PATCH the NPC's
## home_structure_id or work_structure_id and return to SELECT mode. Clicks
## that miss or hit a non-structure are ignored so the user can keep trying
## without leaving the mode.
func _try_assign_structure(screen_pos: Vector2, is_home: bool) -> void:
    if selected_npc == null:
        set_mode(Mode.SELECT)
        return
    var hit: Node2D = _find_object_at(screen_pos)
    if hit == null:
        return
    # Server eligibility is structure-backing, not "has a door" (LLM-344). The
    # old door-only gate was wrong both ways: it accepted door-having placements
    # that back no Structure (server 404s them) and refused doorless placements
    # LLM-249 promoted into real workplaces. has_interior is this client's live
    # mirror of w.Structures membership (world.gd, flipped by the promote
    # broadcast). A miss on this gate is treated like clicking scenery — silent,
    # so the admin can keep trying.
    if not bool(hit.get_meta("has_interior", false)):
        return
    # A home anchor additionally requires an authored door: a doorless structure
    # can be a workplace (its loiter pin is the post) but never a home — the NPC
    # could never walk inside to sleep, and anchoring them there strands them.
    # Mirrors the server's ErrStructureNotHabitable gate. Warn rather than
    # silently swallow, so the click isn't a dead no-op.
    if is_home:
        var asset_id: String = hit.get_meta("asset_id", "")
        var asset: Dictionary = Catalog.assets.get(asset_id, {})
        if asset.get("door_offset_x", null) == null or asset.get("door_offset_y", null) == null:
            Toast.warning("This building has no door, so no one can live here. Drag the door marker in the editor to set one, then it can be a home.")
            return
    var structure_id: String = hit.get_meta("object_id", "")
    if structure_id == "":
        return
    if is_home:
        world.set_npc_home_structure(selected_npc, structure_id)
    else:
        world.set_npc_work_structure(selected_npc, structure_id)
    set_mode(Mode.SELECT)

## Called by the editor panel when the user picks an asset from the catalog,
## or when the user presses the Select tool button (asset_id == "").
## Pressing Select with something selected also clears the selection — that's
## the panel-driven deselect.
func select_asset_for_placement(asset_id: String) -> void:
    if asset_id == "":
        _deselect()
        _deselect_npc()
        set_mode(Mode.SELECT)
        return

    selected_asset_id = asset_id
    _placing_npc = false
    _placing_npc_sprite = {}
    current_mode = Mode.PLACE
    _deselect()
    _deselect_npc()

    var state_info = Catalog.get_state(asset_id)
    if state_info == null:
        return

    var texture = Catalog.get_sprite_texture(state_info)
    if texture == null:
        return

    _clear_npc_ghost()
    ghost_sprite.texture = texture
    ghost_sprite.visible = true
    _apply_ghost_offset()
    mode_changed.emit(Mode.PLACE)

## The villager or animal drawn on the ghost, if any.
func _clear_npc_ghost() -> void:
    for child in ghost_sprite.get_children():
        ghost_sprite.remove_child(child)
        child.queue_free()

## Called by the editor panel when the user picks an NPC sprite template.
## Switches the editor into placement mode with a ghost of the sprite as it will
## stand, facing south.
func select_npc_sprite_for_placement(sprite: Dictionary, npc_name: String) -> void:
    var figure: AnimatedSprite2D = world._build_character_sprite(sprite) if not sprite.is_empty() else null
    if figure == null:
        set_mode(Mode.SELECT)
        return

    selected_asset_id = ""
    _placing_npc = true
    _placing_npc_sprite = sprite
    _placing_npc_name = npc_name
    current_mode = Mode.PLACE
    _deselect()
    _deselect_npc()

    # The figure carries its own scale and feet line; the ghost only fades it.
    _clear_npc_ghost()
    ghost_sprite.texture = null
    ghost_sprite.scale = Vector2.ONE
    ghost_sprite.offset = Vector2.ZERO
    figure.animation = "south_idle"
    ghost_sprite.add_child(figure)
    ghost_sprite.visible = true
    mode_changed.emit(Mode.PLACE)

func _apply_ghost_offset() -> void:
    if _placing_npc:
        return  # NPC ghost offset is set once in select_npc_sprite_for_placement
    if selected_asset_id == "":
        return
    var asset = Catalog.assets.get(selected_asset_id, {})
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    # Ghost matches the placed sprite's per-asset scale (LLM-599). The offset
    # stays in texture pixels — Sprite2D.offset is applied pre-scale, so the
    # world-pixel shift scales with the sprite automatically.
    var ghost_scale: float = world._asset_render_scale(asset)
    ghost_sprite.scale = Vector2(ghost_scale, ghost_scale)
    var tex = ghost_sprite.texture
    if tex != null:
        ghost_sprite.offset = Vector2(
            -tex.region.size.x * anchor_x,
            -tex.region.size.y * anchor_y
        )

func _place_at_mouse(screen_pos: Vector2) -> void:
    if _placing_npc:
        _place_npc_at_mouse(screen_pos)
        return
    if selected_asset_id == "":
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var placed_node: Node2D = world.add_object(selected_asset_id, world_pos)
    set_mode(Mode.SELECT)
    # Auto-select the newly placed object so attachments show immediately
    if placed_node != null:
        _select_object(placed_node)

## POST /api/village/npcs at the click location. Server handles auth (admin
## only), sprite validation, insert, and broadcast. The npc_created WS event
## will arrive and render the new villager — we return to SELECT mode
## immediately without auto-selecting (the broadcast handler creates the
## Node2D; we don't have a local reference to pass to _select_npc).
func _place_npc_at_mouse(screen_pos: Vector2) -> void:
    var sprite_id: String = _placing_npc_sprite.get("id", "")
    if sprite_id == "":
        set_mode(Mode.SELECT)
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var payload = JSON.stringify({
        "name": _placing_npc_name,
        "sprite_id": sprite_id,
        "x": world_pos.x,
        "y": world_pos.y,
    })
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers := Auth.auth_headers()
    http.request(Auth.api_base + "/api/village/admin/npc/create", headers,
        HTTPClient.METHOD_POST, payload)
    set_mode(Mode.SELECT)

func _find_object_at(screen_pos: Vector2) -> Node2D:
    return _find_object_at_world(_screen_to_world(screen_pos))

## The placed object under a world point: of those whose sprite rect holds it,
## the one whose position is nearest.
func _find_object_at_world(world_pos: Vector2) -> Node2D:
    var best_node: Node2D = null
    var best_dist: float = INF

    for child in world.get_node("Objects").get_children():
        if child.get_child_count() == 0:
            continue
        # A stall's back layer (world.sync_back_layer) is a sibling node with
        # no asset or object id; the stall's own container covers the same art.
        if child.has_meta("back_layer_of"):
            continue
        var sprite_node: Node2D = _get_sprite_child(child)
        if sprite_node == null:
            continue

        var rect: Rect2 = world.compute_object_hit_rect(child, sprite_node)
        if rect.size == Vector2.ZERO:
            continue

        if rect.has_point(world_pos):
            var dist: float = child.position.distance_to(world_pos)
            if dist < best_dist:
                best_dist = dist
                best_node = child

    return best_node

## Find the sprite or animated sprite child of an object or NPC container.
## Skips a waterfowl's "GroundDecal" (LLM-579) — the decal sits first in the
## child list but is never the node selection/hit-testing should measure.
func _get_sprite_child(node: Node2D) -> Node2D:
    for child in node.get_children():
        if (child is Sprite2D or child is AnimatedSprite2D) and child.name != "GroundDecal":
            return child
    return null

## Get the texture size of a sprite node (works for both Sprite2D and AnimatedSprite2D).
## For AnimatedSprite2D, objects use a "default" animation; NPCs use direction-based
## names ("south_idle", etc.). Prefer the currently playing animation, then "default",
## then any available animation as a last resort.
func _get_sprite_size(sprite_node: Node2D) -> Vector2:
    if sprite_node is Sprite2D:
        var tex = sprite_node.texture
        if tex != null:
            return tex.get_size()
    if sprite_node is AnimatedSprite2D:
        var frames: SpriteFrames = sprite_node.sprite_frames
        if frames == null:
            return Vector2.ZERO
        var anim_name: String = String(sprite_node.animation)
        if anim_name == "" or not frames.has_animation(anim_name):
            if frames.has_animation("default"):
                anim_name = "default"
            else:
                var names: PackedStringArray = frames.get_animation_names()
                if names.is_empty():
                    return Vector2.ZERO
                anim_name = names[0]
        if frames.get_frame_count(anim_name) > 0:
            var tex = frames.get_frame_texture(anim_name, 0)
            if tex != null:
                return tex.get_size()
    return Vector2.ZERO

func _select_object(node: Node2D) -> void:
    _deselect()
    _deselect_npc()
    selected_object = node
    _add_selection_border(node)
    _add_door_marker(node)
    _add_stand_marker(node)
    _add_loiter_marker(node)
    object_selected.emit({
        "asset_id": node.get_meta("asset_id", ""),
        "object_id": node.get_meta("object_id", ""),
        "placed_by": node.get_meta("placed_by", ""),
        "owner": node.get_meta("owner", ""),
        "display_name": node.get_meta("display_name", ""),
        "tags": node.get_meta("tags", []),
        "entry_policy": node.get_meta("entry_policy", "none"),
        "refreshes": node.get_meta("refreshes", []),
    })

func _deselect() -> void:
    if selected_object != null:
        _remove_selection_border()
        _remove_door_marker()
        _remove_stand_marker()
        _remove_loiter_marker()
        selected_object = null
        object_deselected.emit()

# --- NPC selection ---

## Find an NPC by point-in-sprite-rect, same approach as _find_object_at but
## walks world.placed_npcs (Dictionary<id, Node2D>). Returns the container node
## so callers can read meta for the info panel / walk command.
func _find_npc_at(screen_pos: Vector2) -> Node2D:
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var best_node: Node2D = null
    var best_dist: float = INF

    for npc_id in world.placed_npcs:
        var container: Node2D = world.placed_npcs[npc_id]
        if container == null:
            continue
        var sprite_node: Node2D = _get_sprite_child(container)
        if sprite_node == null:
            continue
        var region_size: Vector2 = _get_sprite_size(sprite_node)
        if region_size == Vector2.ZERO:
            continue
        var world_size: Vector2 = region_size * sprite_node.scale
        var rect_origin: Vector2 = container.position + sprite_node.position
        var rect = Rect2(rect_origin, world_size)
        if rect.has_point(world_pos):
            var dist: float = container.position.distance_to(world_pos)
            if dist < best_dist:
                best_dist = dist
                best_node = container

    return best_node

func _select_npc(container: Node2D) -> void:
    _deselect()
    _deselect_npc()
    selected_npc = container
    _add_npc_selection_border(container)
    # Schedule fields — schedule_start_minute / schedule_end_minute are
    # carried as a pair (mirrors the all-or-none contract at the DB layer).
    var info: Dictionary = {
        "npc_id": container.get_meta("npc_id", ""),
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
    npc_selected.emit(info)

func _deselect_npc() -> void:
    if selected_npc != null:
        _remove_npc_selection_border()
        selected_npc = null
        npc_deselected.emit()

## Simple cyan box around the NPC's sprite bounds. No drag handles — NPCs
## don't have a resizable pathfinding footprint, they walk by A* from the
## server. Different color from the object selection border (gold) so users
## know which kind of thing they've grabbed.
func _add_npc_selection_border(container: Node2D) -> void:
    _remove_npc_selection_border()
    var sprite_node: Node2D = _get_sprite_child(container)
    if sprite_node == null:
        return
    var region_size: Vector2 = _get_sprite_size(sprite_node)
    if region_size == Vector2.ZERO:
        return
    var world_size: Vector2 = region_size * sprite_node.scale
    var origin: Vector2 = sprite_node.position  # local to container

    _npc_selection_border = Node2D.new()
    _npc_selection_border.name = "NPCSelectionBorder"
    _npc_selection_border.z_index = 999
    container.add_child(_npc_selection_border)

    var border := Line2D.new()
    border.width = 2.0
    border.default_color = Color(0.35, 0.85, 0.95, 0.9)
    border.closed = true
    border.add_point(origin)
    border.add_point(origin + Vector2(world_size.x, 0))
    border.add_point(origin + world_size)
    border.add_point(origin + Vector2(0, world_size.y))
    _npc_selection_border.add_child(border)

func _remove_npc_selection_border() -> void:
    if _npc_selection_border != null:
        _npc_selection_border.queue_free()
        _npc_selection_border = null


## Draw the selected object's footprint as a tile-aligned rectangle. Each
## edge is grabbable (see _hit_test_footprint_edge) so the user can drag
## the side in or out and the change persists to asset.footprint_*.
## Falls back to a 1×1 (anchor tile only) outline when the asset has no
## footprint data — still serves as a selection indicator.
func _add_selection_border(node: Node2D) -> void:
    _remove_selection_border()

    var rect: Rect2 = _footprint_rect_local(node)
    if rect.size == Vector2.ZERO:
        return

    _selection_border = Node2D.new()
    _selection_border.name = "SelectionBorder"
    _selection_border.z_index = 999
    node.add_child(_selection_border)

    var border_color := Color(0.85, 0.75, 0.35, 0.9)
    var handle_color := Color(1.0, 0.92, 0.55, 1.0)

    var border = Line2D.new()
    border.width = 2.0
    border.default_color = border_color
    border.closed = true
    border.add_point(rect.position)
    border.add_point(rect.position + Vector2(rect.size.x, 0))
    border.add_point(rect.position + rect.size)
    border.add_point(rect.position + Vector2(0, rect.size.y))
    _selection_border.add_child(border)

    # Drag handles — small filled squares at the midpoint of each side so
    # users can see the rect is interactive. The actual hit zone is the
    # whole edge (see _hit_test_footprint_edge), the handles just signal
    # affordance. World-pixel sized; consistent with the fixed-width border.
    var handle_size: float = FOOTPRINT_HANDLE_PX
    var mid_top: Vector2    = rect.position + Vector2(rect.size.x / 2, 0)
    var mid_bottom: Vector2 = rect.position + Vector2(rect.size.x / 2, rect.size.y)
    var mid_left: Vector2   = rect.position + Vector2(0, rect.size.y / 2)
    var mid_right: Vector2  = rect.position + Vector2(rect.size.x, rect.size.y / 2)
    for center in [mid_top, mid_bottom, mid_left, mid_right]:
        _selection_border.add_child(_make_handle(center, handle_size, handle_color))

func _make_handle(center: Vector2, size: float, color: Color) -> Polygon2D:
    var half: float = size / 2.0
    var poly := Polygon2D.new()
    poly.color = color
    poly.polygon = PackedVector2Array([
        center + Vector2(-half, -half),
        center + Vector2( half, -half),
        center + Vector2( half,  half),
        center + Vector2(-half,  half),
    ])
    return poly

## Compute the footprint rect in container-LOCAL coordinates (so the
## border draws correctly when added as a child of the placed object).
## Tile-aligned: anchor tile + footprint_left/right/top/bottom in tile
## counts, all converted to world pixels via TILE_SIZE.
func _footprint_rect_local(node: Node2D) -> Rect2:
    var asset_id: String = node.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var fL: int = int(asset.get("footprint_left", 0))
    var fR: int = int(asset.get("footprint_right", 0))
    var fT: int = int(asset.get("footprint_top", 0))
    var fB: int = int(asset.get("footprint_bottom", 0))

    # Anchor tile from the container's world position. floor() so the
    # math matches engine/pathfind.go's worldToTile.
    var anchor_tile_x: int = int(floor(node.position.x / TILE_SIZE))
    var anchor_tile_y: int = int(floor(node.position.y / TILE_SIZE))

    var world_left: float = (anchor_tile_x - fL) * TILE_SIZE
    var world_right: float = (anchor_tile_x + fR + 1) * TILE_SIZE
    var world_top: float = (anchor_tile_y - fT) * TILE_SIZE
    var world_bottom: float = (anchor_tile_y + fB + 1) * TILE_SIZE

    return Rect2(
        Vector2(world_left, world_top) - node.position,
        Vector2(world_right - world_left, world_bottom - world_top)
    )

## Hit-test the screen position against the four mid-edge handle SQUARES
## only (the 12px squares _make_handle draws at each edge midpoint) — NOT
## the full edge line. Returns "left" / "right" / "top" / "bottom" or ""
## if no handle was hit. Checked BEFORE the door / stand / loiter markers
## (LLM-429): those markers park near the footprint — the loiter pin
## defaults just south of it — and their TILE_SIZE/2 hit zones otherwise
## swallow the overlapping handle (the bottom one in the default layout).
## The full-edge _hit_test_footprint_edge stays AFTER the markers so the
## pin keeps its drag zone along the rest of the edge line. Matched in
## world pixels, mirroring the fixed-world-size handle draw.
func _hit_test_footprint_handle(screen_pos: Vector2, node: Node2D) -> String:
    var rect: Rect2 = _footprint_rect_local(node)
    if rect.size == Vector2.ZERO:
        return ""  # no footprint drawn -> no handles to grab
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var origin: Vector2 = node.position
    var left: float = rect.position.x + origin.x
    var right: float = left + rect.size.x
    var top: float = rect.position.y + origin.y
    var bottom: float = top + rect.size.y
    var mid_x: float = (left + right) / 2.0
    var mid_y: float = (top + bottom) / 2.0
    var half: float = FOOTPRINT_HANDLE_PX / 2.0

    if abs(world_pos.x - left) <= half and abs(world_pos.y - mid_y) <= half:
        return "left"
    if abs(world_pos.x - right) <= half and abs(world_pos.y - mid_y) <= half:
        return "right"
    if abs(world_pos.x - mid_x) <= half and abs(world_pos.y - top) <= half:
        return "top"
    if abs(world_pos.x - mid_x) <= half and abs(world_pos.y - bottom) <= half:
        return "bottom"
    return ""

## Hit-test the screen position against the four edges of the selected
## object's footprint border. Returns "left" / "right" / "top" / "bottom"
## or "" if no edge was hit. Slop scales with zoom so the hit area stays
## a consistent size on screen.
func _hit_test_footprint_edge(screen_pos: Vector2, node: Node2D) -> String:
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var rect: Rect2 = _footprint_rect_local(node)
    var origin: Vector2 = node.position
    var left: float = rect.position.x + origin.x
    var right: float = left + rect.size.x
    var top: float = rect.position.y + origin.y
    var bottom: float = top + rect.size.y

    var zoom: float = get_viewport().get_canvas_transform().get_scale().x
    if zoom <= 0.0:
        zoom = 1.0
    var slop: float = FOOTPRINT_EDGE_HIT_PX / zoom

    var on_left: bool = abs(world_pos.x - left) <= slop and world_pos.y >= top - slop and world_pos.y <= bottom + slop
    var on_right: bool = abs(world_pos.x - right) <= slop and world_pos.y >= top - slop and world_pos.y <= bottom + slop
    var on_top: bool = abs(world_pos.y - top) <= slop and world_pos.x >= left - slop and world_pos.x <= right + slop
    var on_bottom: bool = abs(world_pos.y - bottom) <= slop and world_pos.x >= left - slop and world_pos.x <= right + slop

    # Corner overlap is fine — left/right take precedence over top/bottom
    # so corners drag horizontally first. Arbitrary but consistent.
    if on_left:
        return "left"
    if on_right:
        return "right"
    if on_top:
        return "top"
    if on_bottom:
        return "bottom"
    return ""

func _begin_footprint_resize(side: String, screen_pos: Vector2) -> void:
    if selected_object == null:
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    _footprint_resize_side = side
    _footprint_resize_start_value = int(asset.get("footprint_" + side, 0))
    _footprint_resize_start_world = _screen_to_world(screen_pos)

## Translate the cursor's world-space delta on the dragged axis into a
## tile-count delta, update the local catalog optimistically, and redraw
## the border. PATCH only fires on release so a wiggly drag doesn't
## hammer the server.
func _on_footprint_drag(screen_pos: Vector2) -> void:
    if selected_object == null or _footprint_resize_side == "":
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    # Each side's "outward" direction grows the footprint on that side.
    var delta_world: float
    match _footprint_resize_side:
        "left":   delta_world = _footprint_resize_start_world.x - world_pos.x  # drag west grows
        "right":  delta_world = world_pos.x - _footprint_resize_start_world.x  # drag east grows
        "top":    delta_world = _footprint_resize_start_world.y - world_pos.y  # drag north grows
        "bottom": delta_world = world_pos.y - _footprint_resize_start_world.y  # drag south grows
        _:        return
    var delta_tiles: int = int(round(delta_world / TILE_SIZE))
    var new_value: int = max(0, _footprint_resize_start_value + delta_tiles)

    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    if asset == null or asset.is_empty():
        return
    if int(asset.get("footprint_" + _footprint_resize_side, 0)) == new_value:
        return  # no change since last redraw — skip the work
    asset["footprint_" + _footprint_resize_side] = new_value
    Catalog.assets[asset_id] = asset
    _add_selection_border(selected_object)

func _commit_footprint_resize() -> void:
    if selected_object == null or _footprint_resize_side == "":
        _footprint_resize_side = ""
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var payload = JSON.stringify({
        "left":   int(asset.get("footprint_left", 0)),
        "right":  int(asset.get("footprint_right", 0)),
        "top":    int(asset.get("footprint_top", 0)),
        "bottom": int(asset.get("footprint_bottom", 0)),
    })
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    var headers := Auth.auth_headers()
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
        # Server broadcast will keep the catalog in sync for everyone else;
        # we already applied the change locally for snappy feedback.
    )
    http.request(Auth.api_base + "/api/assets/" + asset_id + "/footprint",
        headers, HTTPClient.METHOD_PATCH, payload)
    _footprint_resize_side = ""

func _cancel_footprint_resize() -> void:
    if selected_object == null or _footprint_resize_side == "":
        _footprint_resize_side = ""
        return
    # Roll the local catalog back to the value we had at drag start so the
    # border snaps to where the user found it.
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    asset["footprint_" + _footprint_resize_side] = _footprint_resize_start_value
    Catalog.assets[asset_id] = asset
    _add_selection_border(selected_object)
    _footprint_resize_side = ""

func _remove_selection_border() -> void:
    if _selection_border != null:
        _selection_border.queue_free()
        _selection_border = null

# --- Door marker ---
#
# Per-asset door_offset_x / door_offset_y sets the walkable tile an NPC
# targets when going home. The marker is only shown on structures and only
# while the structure is selected. Dragging it snaps to the tile grid and
# PATCHes /api/assets/{id}/door on release.

## Draw the door marker as a child of the selected structure. Skipped
## when the asset isn't categorised as a structure — fences, decoratives
## and ground props don't need a door tile. Post-ZBBS-101 the marker is
## decoupled from any "is this enterable" flag; admins drag it onto the
## actual doorway and the entry_policy dropdown decides who walks
## through.
func _add_door_marker(node: Node2D) -> void:
    _remove_door_marker()
    var asset_id: String = node.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    if str(asset.get("category", "")) != "structure":
        return

    _door_marker_asset_id = asset_id
    _door_marker = Node2D.new()
    _door_marker.name = "DoorMarker"
    _door_marker.z_index = 1000
    node.add_child(_door_marker)

    var offset_tiles: Vector2 = _current_door_offset_tiles(asset, node)
    _door_marker.position = _door_marker_local_from_tile_offset(node, offset_tiles)
    _draw_door_marker_contents(asset)

## Re-render the door marker's contents. Called after a successful PATCH
## echo so a concurrent admin's change repaints locally. Position is
## driven by the asset catalog — same lookup as the initial draw.
func refresh_door_marker() -> void:
    if selected_object == null or _door_marker == null:
        return
    if _door_dragging:
        # Let the drag finish first; a mid-drag remote change will be
        # reconciled on the next selection anyway.
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var offset_tiles: Vector2 = _current_door_offset_tiles(asset, selected_object)
    _door_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    # Clear existing visuals and redraw so the "unset" vs "set" styling updates.
    for child in _door_marker.get_children():
        child.queue_free()
    _draw_door_marker_contents(asset)

## Returns the door offset (in tile units) currently stored on the asset. If
## unset, defaults to (0, footprint_bottom + 1) — just south of the footprint —
## which tends to be the "front" for Salem's building sprites. The marker draws
## this placeholder as a faint ghost (see _draw_door_marker_contents) so it reads
## as a starting point, not a persisted value.
func _current_door_offset_tiles(asset: Dictionary, node: Node2D) -> Vector2:
    var ox = asset.get("door_offset_x", null)
    var oy = asset.get("door_offset_y", null)
    if ox == null or oy == null:
        return Vector2(0, int(asset.get("footprint_bottom", 0)) + 1)
    return Vector2(int(ox), int(oy))

## Convert a tile offset from the structure's anchor tile to a LOCAL
## coordinate (relative to the structure node). Positions the marker at
## tile CENTER so the visual dot aligns with the pathfinder's target.
func _door_marker_local_from_tile_offset(node: Node2D, offset_tiles: Vector2) -> Vector2:
    var anchor_tile_x: int = int(floor(node.position.x / TILE_SIZE))
    var anchor_tile_y: int = int(floor(node.position.y / TILE_SIZE))
    var target_tile_x: int = anchor_tile_x + int(offset_tiles.x)
    var target_tile_y: int = anchor_tile_y + int(offset_tiles.y)
    var world_center = Vector2(
        target_tile_x * TILE_SIZE + TILE_SIZE / 2.0,
        target_tile_y * TILE_SIZE + TILE_SIZE / 2.0,
    )
    return world_center - node.position

func _draw_door_marker_contents(asset: Dictionary) -> void:
    if _door_marker == null:
        return
    var half: float = TILE_SIZE / 2.0 - 2.0
    # Solid blue when the asset has a SAVED door_offset; a faint "ghost" (low
    # alpha, thin outline) when it's still the unset placeholder position
    # (LLM-263) — so an admin can tell a dragged-and-persisted door from the
    # default (0, footprint_bottom + 1) guess the marker falls back to.
    var saved: bool = asset.get("door_offset_x", null) != null and asset.get("door_offset_y", null) != null
    var fill := Polygon2D.new()
    if saved:
        fill.color = Color(0.25, 0.55, 1.0, 0.9)
    else:
        fill.color = Color(0.25, 0.55, 1.0, 0.25)
    fill.polygon = PackedVector2Array([
        Vector2(-half, -half),
        Vector2( half, -half),
        Vector2( half,  half),
        Vector2(-half,  half),
    ])
    _door_marker.add_child(fill)
    var outline := Line2D.new()
    outline.closed = true
    if saved:
        outline.width = 2.0
        outline.default_color = Color(0.15, 0.35, 0.85, 1.0)
    else:
        outline.width = 1.0
        outline.default_color = Color(0.15, 0.35, 0.85, 0.5)
    outline.add_point(Vector2(-half, -half))
    outline.add_point(Vector2( half, -half))
    outline.add_point(Vector2( half,  half))
    outline.add_point(Vector2(-half,  half))
    _door_marker.add_child(outline)

func _remove_door_marker() -> void:
    if _door_marker != null:
        _door_marker.queue_free()
        _door_marker = null
    _door_marker_asset_id = ""
    _door_dragging = false

## Hit-test a screen position against the currently visible door marker.
## Returns true if the click landed on the marker so the caller can start
## a drag instead of falling through to normal selection behavior.
func _hit_test_door_marker(screen_pos: Vector2) -> bool:
    if _door_marker == null or selected_object == null:
        return false
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var marker_world: Vector2 = selected_object.position + _door_marker.position
    var half: float = TILE_SIZE / 2.0
    return abs(world_pos.x - marker_world.x) <= half and abs(world_pos.y - marker_world.y) <= half

func _begin_door_drag(screen_pos: Vector2) -> void:
    _door_dragging = true
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    _door_drag_start_offset = _current_door_offset_tiles(asset, selected_object)

## Snap the dragged marker to the tile under the mouse and update the
## in-memory asset entry so the visual reflects the pending change. The
## actual PATCH fires on release.
func _door_drag_motion(screen_pos: Vector2) -> void:
    if not _door_dragging or selected_object == null or _door_marker == null:
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var anchor_tile_x: int = int(floor(selected_object.position.x / TILE_SIZE))
    var anchor_tile_y: int = int(floor(selected_object.position.y / TILE_SIZE))
    var target_tile_x: int = int(floor(world_pos.x / TILE_SIZE))
    var target_tile_y: int = int(floor(world_pos.y / TILE_SIZE))
    var offset_tiles := Vector2(target_tile_x - anchor_tile_x, target_tile_y - anchor_tile_y)
    _door_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    # Optimistic local update so a redraw renders the "set" styling.
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    asset["door_offset_x"] = int(offset_tiles.x)
    asset["door_offset_y"] = int(offset_tiles.y)
    Catalog.assets[asset_id] = asset
    for child in _door_marker.get_children():
        child.queue_free()
    _draw_door_marker_contents(asset)

func _commit_door_drag() -> void:
    if not _door_dragging or selected_object == null:
        _door_dragging = false
        return
    _door_dragging = false
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var ox = asset.get("door_offset_x", null)
    var oy = asset.get("door_offset_y", null)
    if ox == null or oy == null:
        return
    # No-op if we're back at the starting value (user clicked and released
    # without moving).
    if Vector2(int(ox), int(oy)) == _door_drag_start_offset:
        return
    var payload = JSON.stringify({"x": int(ox), "y": int(oy)})
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers := Auth.auth_headers()
    http.request(Auth.api_base + "/api/assets/" + asset_id + "/door",
        headers, HTTPClient.METHOD_PATCH, payload)

## Stand marker — orange per-asset render position for NPCs inside a
## visible_when_inside structure. The pattern mirrors the door marker
## (add/remove/refresh/hit-test/drag/commit/cancel) so the two are
## predictable side-by-side, with independent drag state.

func _add_stand_marker(node: Node2D) -> void:
    _remove_stand_marker()
    var asset_id: String = node.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    # Only meaningful for see-through structures. Same category gate the
    # door marker uses (post-ZBBS-101) — the stand offset only makes
    # sense when the door marker is also drawn.
    if str(asset.get("category", "")) != "structure":
        return
    if not bool(asset.get("visible_when_inside", false)):
        return

    _stand_marker_asset_id = asset_id
    _stand_marker = Node2D.new()
    _stand_marker.name = "StandMarker"
    _stand_marker.z_index = 1001  # one above the door marker
    node.add_child(_stand_marker)

    var offset_tiles: Vector2 = _current_stand_offset_tiles(asset, node)
    _stand_marker.position = _door_marker_local_from_tile_offset(node, offset_tiles)
    _draw_stand_marker_contents(asset)

func refresh_stand_marker() -> void:
    if selected_object == null or _stand_marker == null:
        return
    if _stand_dragging:
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var offset_tiles: Vector2 = _current_stand_offset_tiles(asset, selected_object)
    _stand_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    for child in _stand_marker.get_children():
        child.queue_free()
    _draw_stand_marker_contents(asset)

## Default when unset: door offset PLUS one tile east, so the orange
## stand square doesn't sit directly on the blue door square (where it
## would hide the door). Admin drags onto the desired render tile,
## typically deeper into the footprint.
func _current_stand_offset_tiles(asset: Dictionary, node: Node2D) -> Vector2:
    var sx = asset.get("stand_offset_x", null)
    var sy = asset.get("stand_offset_y", null)
    if sx == null or sy == null:
        var door_tiles: Vector2 = _current_door_offset_tiles(asset, node)
        return Vector2(door_tiles.x + 1, door_tiles.y)
    return Vector2(int(sx), int(sy))

func _draw_stand_marker_contents(asset: Dictionary) -> void:
    if _stand_marker == null:
        return
    var half: float = TILE_SIZE / 2.0 - 2.0
    # Orange — distinct from the blue door marker. Solid when the asset has a
    # SAVED stand_offset; a faint "ghost" when it's still the unset placeholder
    # (door offset + one tile east) (LLM-263), matching the door marker so an
    # admin can tell a persisted stand position from the default.
    var saved: bool = asset.get("stand_offset_x", null) != null and asset.get("stand_offset_y", null) != null
    var fill := Polygon2D.new()
    if saved:
        fill.color = Color(1.0, 0.6, 0.15, 0.85)
    else:
        fill.color = Color(1.0, 0.6, 0.15, 0.25)
    fill.polygon = PackedVector2Array([
        Vector2(-half, -half),
        Vector2( half, -half),
        Vector2( half,  half),
        Vector2(-half,  half),
    ])
    _stand_marker.add_child(fill)
    var outline := Line2D.new()
    outline.closed = true
    if saved:
        outline.width = 2.0
        outline.default_color = Color(0.85, 0.4, 0.1, 1.0)
    else:
        outline.width = 1.0
        outline.default_color = Color(0.85, 0.4, 0.1, 0.5)
    outline.add_point(Vector2(-half, -half))
    outline.add_point(Vector2( half, -half))
    outline.add_point(Vector2( half,  half))
    outline.add_point(Vector2(-half,  half))
    _stand_marker.add_child(outline)

func _remove_stand_marker() -> void:
    if _stand_marker != null:
        _stand_marker.queue_free()
        _stand_marker = null
    _stand_marker_asset_id = ""
    _stand_dragging = false

func _hit_test_stand_marker(screen_pos: Vector2) -> bool:
    if _stand_marker == null or selected_object == null:
        return false
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var marker_world: Vector2 = selected_object.position + _stand_marker.position
    var half: float = TILE_SIZE / 2.0
    return abs(world_pos.x - marker_world.x) <= half and abs(world_pos.y - marker_world.y) <= half

func _begin_stand_drag(_screen_pos: Vector2) -> void:
    _stand_dragging = true
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    _stand_drag_start_offset = _current_stand_offset_tiles(asset, selected_object)

func _stand_drag_motion(screen_pos: Vector2) -> void:
    if not _stand_dragging or selected_object == null or _stand_marker == null:
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var anchor_tile_x: int = int(floor(selected_object.position.x / TILE_SIZE))
    var anchor_tile_y: int = int(floor(selected_object.position.y / TILE_SIZE))
    var target_tile_x: int = int(floor(world_pos.x / TILE_SIZE))
    var target_tile_y: int = int(floor(world_pos.y / TILE_SIZE))
    var offset_tiles := Vector2(target_tile_x - anchor_tile_x, target_tile_y - anchor_tile_y)
    _stand_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    asset["stand_offset_x"] = int(offset_tiles.x)
    asset["stand_offset_y"] = int(offset_tiles.y)
    Catalog.assets[asset_id] = asset
    for child in _stand_marker.get_children():
        child.queue_free()
    _draw_stand_marker_contents(asset)

func _commit_stand_drag() -> void:
    if not _stand_dragging or selected_object == null:
        _stand_dragging = false
        return
    _stand_dragging = false
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    var sx = asset.get("stand_offset_x", null)
    var sy = asset.get("stand_offset_y", null)
    if sx == null or sy == null:
        return
    if Vector2(int(sx), int(sy)) == _stand_drag_start_offset:
        return
    var payload = JSON.stringify({"x": int(sx), "y": int(sy)})
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers := Auth.auth_headers()
    http.request(Auth.api_base + "/api/assets/" + asset_id + "/stand",
        headers, HTTPClient.METHOD_PATCH, payload)

func _cancel_stand_drag() -> void:
    if not _stand_dragging or selected_object == null:
        _stand_dragging = false
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    asset["stand_offset_x"] = int(_stand_drag_start_offset.x)
    asset["stand_offset_y"] = int(_stand_drag_start_offset.y)
    Catalog.assets[asset_id] = asset
    refresh_stand_marker()
    _stand_dragging = false

func _cancel_door_drag() -> void:
    if not _door_dragging or selected_object == null:
        _door_dragging = false
        return
    var asset_id: String = selected_object.get_meta("asset_id", "")
    var asset = Catalog.assets.get(asset_id, {})
    if _door_drag_start_offset.x == 0 and _door_drag_start_offset.y == int(asset.get("footprint_bottom", 0)) + 1:
        # Started from the placeholder default — restore "unset."
        asset["door_offset_x"] = null
        asset["door_offset_y"] = null
    else:
        asset["door_offset_x"] = int(_door_drag_start_offset.x)
        asset["door_offset_y"] = int(_door_drag_start_offset.y)
    Catalog.assets[asset_id] = asset
    refresh_door_marker()
    _door_dragging = false

# --- Loiter marker (ZBBS-075) ---
#
# Per-instance green marker for "where visitors stand outside this
# placement." Always shown when a placement is selected (no asset-level
# gating — admins can ignore the marker on placements that don't warrant
# a loiter spot). State lives on the village_object row, not the asset,
# so two placements of the same sprite can have different
# loiter spots.
#
# Default position when unset: falls back to the asset's door_offset (one
# south of anchor when the asset has no door_offset either). The intent
# is the marker starts somewhere visible so the admin can grab and drag
# it onto the actual loiter spot — same UX as the door/stand markers.

func _add_loiter_marker(node: Node2D) -> void:
    _remove_loiter_marker()
    var object_id: String = node.get_meta("object_id", "")
    if object_id == "":
        return
    _loiter_marker_object_id = object_id
    _loiter_marker = Node2D.new()
    _loiter_marker.name = "LoiterMarker"
    _loiter_marker.z_index = 1002  # above door (1000) and stand (1001)
    node.add_child(_loiter_marker)

    var offset_tiles: Vector2 = _current_loiter_offset_tiles(node)
    _loiter_marker.position = _door_marker_local_from_tile_offset(node, offset_tiles)
    _draw_loiter_marker_contents(node)

func refresh_loiter_marker() -> void:
    if selected_object == null or _loiter_marker == null:
        return
    if _loiter_dragging:
        return
    var offset_tiles: Vector2 = _current_loiter_offset_tiles(selected_object)
    _loiter_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    for child in _loiter_marker.get_children():
        child.queue_free()
    _draw_loiter_marker_contents(selected_object)

## Returns the loiter offset (in tile units) currently stored on the
## placement's container meta. Falls back to the asset's door_offset PLUS
## one tile south when unset, so the placeholder marker doesn't sit
## directly on the blue door marker (where the green/gold circle would
## be hidden under the door square). Ultimately falls back to
## (0, footprint_bottom + 2).
## Returns the effective loiter offset (tile units) for the placement.
## The server is the single source of truth — `effectiveLoiterTile` in
## engine/village_objects.go computes the canonical value and surfaces it
## via /api/village/objects and the object_loiter_offset_changed WS event.
## We just read what the server provided. The placeholder/explicit
## distinction (for marker fill alpha) is handled separately in
## _draw_loiter_marker_contents by checking the raw loiter_offset meta.
func _current_loiter_offset_tiles(node: Node2D) -> Vector2:
    var ex = node.get_meta("effective_loiter_offset_x", null)
    var ey = node.get_meta("effective_loiter_offset_y", null)
    if ex != null and ey != null:
        return Vector2(int(ex), int(ey))
    # Server didn't supply an effective value — should not happen post-deploy.
    # Fall back to the explicit loiter if set, else origin.
    var lx = node.get_meta("loiter_offset_x", null)
    var ly = node.get_meta("loiter_offset_y", null)
    if lx != null and ly != null:
        return Vector2(int(lx), int(ly))
    return Vector2(0, 0)

## Green outlined circle for the loiter pin (gathering CENTER — visitors
## stand around it, never on it). Eight faint tile-square outlines around
## the pin show where visitors will land. Filled lighter when the loiter
## offset hasn't been explicitly set (placeholder), solid when configured.
## Slot outlines move with the pin during drag so the admin can preview
## where visitors will distribute before releasing.
func _draw_loiter_marker_contents(node: Node2D) -> void:
    if _loiter_marker == null:
        return
    var radius: float = TILE_SIZE / 2.0 - 3.0
    var lx_meta = node.get_meta("loiter_offset_x", null)
    var ly_meta = node.get_meta("loiter_offset_y", null)
    var is_set: bool = lx_meta != null and ly_meta != null

    var fill_alpha: float = 0.40
    if is_set:
        fill_alpha = 0.85
    var fill_color: Color = Color(0.30, 0.85, 0.45, fill_alpha)
    var outline_color: Color = Color(0.10, 0.55, 0.25, 1.0)

    # Draw the 8 slot tile outlines first (under the pin circle). These are
    # the king's-move neighbors of the pin tile — where the engine's
    # pickVisitorSlot lands visiting NPCs.
    var slot_offsets: Array = [
        Vector2(-1, -1), Vector2(0, -1), Vector2(1, -1),
        Vector2(-1, 0),                  Vector2(1, 0),
        Vector2(-1, 1),  Vector2(0, 1),  Vector2(1, 1),
    ]
    var slot_outline_color := Color(0.10, 0.55, 0.25, 0.45)
    var half_tile := TILE_SIZE / 2.0 - 1.0
    for off in slot_offsets:
        var slot := Line2D.new()
        slot.width = 1.5
        slot.default_color = slot_outline_color
        slot.closed = true
        slot.position = Vector2(off.x * TILE_SIZE, off.y * TILE_SIZE)
        slot.add_point(Vector2(-half_tile, -half_tile))
        slot.add_point(Vector2(half_tile, -half_tile))
        slot.add_point(Vector2(half_tile, half_tile))
        slot.add_point(Vector2(-half_tile, half_tile))
        _loiter_marker.add_child(slot)

    # Build a 24-vertex polygon to approximate the pin circle. Polygon2D
    # fill under Line2D outline matches the door/stand square pattern.
    var poly := PackedVector2Array()
    var segments: int = 24
    for i in range(segments):
        var t: float = float(i) / float(segments) * TAU
        poly.append(Vector2(cos(t) * radius, sin(t) * radius))
    var fill := Polygon2D.new()
    fill.color = fill_color
    fill.polygon = poly
    _loiter_marker.add_child(fill)

    var outline := Line2D.new()
    outline.width = 2.0
    outline.default_color = outline_color
    outline.closed = true
    for i in range(segments):
        var t: float = float(i) / float(segments) * TAU
        outline.add_point(Vector2(cos(t) * radius, sin(t) * radius))
    _loiter_marker.add_child(outline)

func _remove_loiter_marker() -> void:
    if _loiter_marker != null:
        _loiter_marker.queue_free()
        _loiter_marker = null
    _loiter_marker_object_id = ""
    _loiter_dragging = false

func _hit_test_loiter_marker(screen_pos: Vector2) -> bool:
    if _loiter_marker == null or selected_object == null:
        return false
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var marker_world: Vector2 = selected_object.position + _loiter_marker.position
    var radius: float = TILE_SIZE / 2.0
    return world_pos.distance_to(marker_world) <= radius

func _begin_loiter_drag(_screen_pos: Vector2) -> void:
    _loiter_dragging = true
    _loiter_drag_start_offset = _current_loiter_offset_tiles(selected_object)

func _loiter_drag_motion(screen_pos: Vector2) -> void:
    if not _loiter_dragging or selected_object == null or _loiter_marker == null:
        return
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var anchor_tile_x: int = int(floor(selected_object.position.x / TILE_SIZE))
    var anchor_tile_y: int = int(floor(selected_object.position.y / TILE_SIZE))
    var target_tile_x: int = int(floor(world_pos.x / TILE_SIZE))
    var target_tile_y: int = int(floor(world_pos.y / TILE_SIZE))
    var offset_tiles := Vector2(target_tile_x - anchor_tile_x, target_tile_y - anchor_tile_y)
    _loiter_marker.position = _door_marker_local_from_tile_offset(selected_object, offset_tiles)
    # Optimistic local update so the marker renders the "set" styling.
    selected_object.set_meta("loiter_offset_x", int(offset_tiles.x))
    selected_object.set_meta("loiter_offset_y", int(offset_tiles.y))
    for child in _loiter_marker.get_children():
        child.queue_free()
    _draw_loiter_marker_contents(selected_object)

func _commit_loiter_drag() -> void:
    if not _loiter_dragging or selected_object == null:
        _loiter_dragging = false
        return
    _loiter_dragging = false
    var lx = selected_object.get_meta("loiter_offset_x", null)
    var ly = selected_object.get_meta("loiter_offset_y", null)
    if lx == null or ly == null:
        return
    if Vector2(int(lx), int(ly)) == _loiter_drag_start_offset:
        return
    var object_id: String = selected_object.get_meta("object_id", "")
    if object_id == "":
        return
    world.set_object_loiter_offset(object_id, int(lx), int(ly))

func _cancel_loiter_drag() -> void:
    if not _loiter_dragging or selected_object == null:
        _loiter_dragging = false
        return
    # Restore the in-memory meta to whatever it was when we started.
    # If the drag started from the door fallback (no loiter set yet), we
    # restore null/null so the marker repaints in placeholder styling.
    var lx_initial = selected_object.get_meta("loiter_offset_x", null)
    var ly_initial = selected_object.get_meta("loiter_offset_y", null)
    if lx_initial != null and ly_initial != null and Vector2(int(lx_initial), int(ly_initial)) != _loiter_drag_start_offset:
        # Was previously set, restore the previous value.
        selected_object.set_meta("loiter_offset_x", int(_loiter_drag_start_offset.x))
        selected_object.set_meta("loiter_offset_y", int(_loiter_drag_start_offset.y))
    refresh_loiter_marker()
    _loiter_dragging = false

## Object deletion — confirmation lives at world.remove_object(), so every
## caller (KEY_DELETE here, the panel Delete button, anything else) gets
## gated automatically without per-call dialog wiring.
func _delete_selected() -> void:
    if selected_object == null:
        return
    _remove_selection_border()
    _remove_door_marker()
    _remove_stand_marker()
    _remove_loiter_marker()
    world.remove_object(selected_object)
    selected_object = null
    object_deselected.emit()

func delete_selection() -> void:
    # An NPC takes precedence over an object selection — matches the
    # selection priority in _on_left_press. In practice only one or the
    # other is set at a time.
    if selected_npc != null:
        _delete_selected_npc()
    else:
        _delete_selected()

## NPC delete entry point: shows the confirmation dialog. On confirm,
## _on_delete_confirmed dispatches to _do_delete_selected_npc.
func _delete_selected_npc() -> void:
    if selected_npc == null:
        return
    var npc_id: String = selected_npc.get_meta("npc_id", "")
    if npc_id == "":
        return
    var label: String = selected_npc.get_meta("display_name", "")
    if label == "":
        label = "this NPC"
    _delete_dialog.title = "Delete NPC"
    _delete_dialog.dialog_text = "Delete \"" + label + "\"? This cannot be undone."
    _pending_delete = "npc"
    _delete_dialog.popup_centered()

## POST /api/village/admin/npc/delete {npc_id}. The npc_deleted WS event handles
## the actual removal from placed_npcs + node cleanup on every client including
## this one, so we just fire the request and clear our local selection.
## (ZBBS-HOME-309 rewired this off the dead v1 DELETE /api/village/npcs/{id}.)
func _do_delete_selected_npc() -> void:
    if selected_npc == null:
        return
    var npc_id: String = selected_npc.get_meta("npc_id", "")
    if npc_id == "":
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var body: String = JSON.stringify({"npc_id": npc_id})
    http.request(Auth.api_base + "/api/village/admin/npc/delete",
        headers, HTTPClient.METHOD_POST, body)
    _deselect_npc()

## Dispatch the staged NPC delete after the confirmation dialog is OK'd.
## _pending_delete is cleared whether we dispatch or fall through, so a
## stray signal can't fire a second delete.
func _on_delete_confirmed() -> void:
    var pending: String = _pending_delete
    _pending_delete = ""
    if pending == "npc":
        _do_delete_selected_npc()
    elif pending == "fence-run":
        _do_delete_fence_run()

# --- Fence runs (LLM-637) ---
#
# A fence-run asset (Catalog.is_fence_run_asset — its states carry the
# fence piece tags) is not click-placed. In PLACE mode the ghost snaps to
# the tile grid, left-press starts a rubber-band, motion redraws a preview
# built from the real piece sprites, and release POSTs the two corners to
# /api/village/admin/fence/place. The ENGINE picks the piece per tile and
# mints the segments (sim.PlaceFenceRun); _fence_run_tiles + _fence_piece_for
# below are a preview-only mirror of that layout and must stay in lockstep
# with fenceRunTiles / fencePieceFor in engine/sim/fence.go — the engine is
# the truth, the preview is cosmetic. Pieces are neighbour-aware (LLM-638):
# a run drawn onto an existing segment of the same asset shares it, and the
# engine re-resolves the pieces it touches. Segments render through the ordinary object_created
# broadcast, so nothing is created optimistically here. PLACE mode stays
# active after a run (like terrain painting) so several runs can be drawn;
# Esc / right-click leaves it.

const FENCE_RUN_TAG_PREFIX: String = "fence-run:"
const FENCE_PREVIEW_ALPHA: float = 0.6
const FENCE_MAX_SEGMENTS: int = 400  # sim.MaxFenceRunSegments; preview turns red past it

var _fence_dragging: bool = false
var _fence_drag_start_tile: Vector2i = Vector2i.ZERO
var _fence_drag_end_tile: Vector2i = Vector2i.ZERO
var _fence_preview: Node2D = null  # world child holding one ghost Sprite2D per segment

## Anchor position for a segment on `tile` (a tile): the tile's
## origin plus the asset anchor × tile — the sprite's top-left lands on the
## tile's top-left. Same arithmetic as sim.fenceSegmentPos.
func _fence_tile_anchor_pos(tile: Vector2i, asset: Dictionary) -> Vector2:
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    return Vector2(tile.x * TILE_SIZE + anchor_x * TILE_SIZE, tile.y * TILE_SIZE + anchor_y * TILE_SIZE)

## Preview mirror of sim.fenceRunTiles: the ring tiles of the inclusive
## rectangle spanned by a and b (any corner order), row-major. Geometry only —
## pieces come from _fence_piece_for against the neighbourhood.
func _fence_run_tiles(a: Vector2i, b: Vector2i) -> Array:
    var min_x: int = mini(a.x, b.x)
    var max_x: int = maxi(a.x, b.x)
    var min_y: int = mini(a.y, b.y)
    var max_y: int = maxi(a.y, b.y)
    var out: Array = []
    for y in range(min_y, max_y + 1):
        for x in range(min_x, max_x + 1):
            if x == min_x or x == max_x or y == min_y or y == max_y:
                out.append(Vector2i(x, y))
    return out

## Preview mirror of sim.fencePieceFor (LLM-638): the piece tag for a tile
## given which of its four edge neighbours are fence segments of the same
## asset. Corners, ends and mids all derive from this; three or four
## neighbours give the straight piece, unless the asset has art for the join
## (_fence_join_for).
## Pinned to the engine's 16-case matrix by tests/fence_run_test.gd.
func _fence_piece_for(n: bool, e: bool, s: bool, w: bool) -> String:
    if e and w:
        return "fence-h"
    if n and s:
        return "fence-v"
    if e and s:
        return "fence-corner-tl"
    if w and s:
        return "fence-corner-tr"
    if e and n:
        return "fence-corner-bl"
    if w and n:
        return "fence-corner-br"
    if e:
        return "fence-end-left"
    if w:
        return "fence-end-right"
    if s:
        return "fence-v-top"
    if n:
        return "fence-v-bottom"
    return "fence-post"

## Preview mirror of sim.fenceJoinFor (LLM-1634): the optional tag of a tile
## with three or four neighbours, "" with fewer.
func _fence_join_for(n: bool, e: bool, s: bool, w: bool) -> String:
    if n and e and s and w:
        return "fence-cross"
    if n and e and w:
        return "fence-tee-n"
    if n and e and s:
        return "fence-tee-e"
    if e and s and w:
        return "fence-tee-s"
    if n and s and w:
        return "fence-tee-w"
    return ""

## Tiles already holding a placed segment of `asset_id`
## — the existing neighbours a preview resolves against, and the tiles the
## engine will share rather than re-mint. Read off world.placed_objects.
func _fence_existing_tiles(asset_id: String) -> Dictionary:
    var tiles: Dictionary = {}
    for node in world.placed_objects.values():
        if node == null or not node.has_meta("asset_id"):
            continue
        if str(node.get_meta("asset_id", "")) != asset_id:
            continue
        tiles[VillageApi.world_to_tile(node.position)] = true
    return tiles

## The preview's segments for a drag: [tile, piece tag] for every NEW tile of
## the run (a tile that already holds a same-asset segment is shared by the
## engine and is not drawn), each piece resolved against new tiles ∪ existing
## same-asset tiles. Re-resolution of the existing neighbours is not previewed;
## the engine's object_state_changed lands it after the POST. `art` are the tags
## that the asset has art for (Catalog.get_fence_tags): a join of three or four,
## and a piece's own picture for the odd tiles, are optional (sim.fencePieceAt).
func _fence_run_segments(a: Vector2i, b: Vector2i, existing: Dictionary, art: Array = []) -> Array:
    var tiles: Array = _fence_run_tiles(a, b)
    var occupied: Dictionary = existing.duplicate()
    for t in tiles:
        occupied[t] = true
    var out: Array = []
    for t in tiles:
        if existing.has(t):
            continue
        var n: bool = occupied.has(Vector2i(t.x, t.y - 1))
        var e: bool = occupied.has(Vector2i(t.x + 1, t.y))
        var s: bool = occupied.has(Vector2i(t.x, t.y + 1))
        var w: bool = occupied.has(Vector2i(t.x - 1, t.y))
        var tag: String = _fence_join_for(n, e, s, w)
        if not art.has(tag):
            tag = _fence_piece_for(n, e, s, w)
        if (t.x + t.y) & 1 and art.has(tag + "-odd"):
            tag += "-odd"
        out.append([t, tag])
    return out

func _begin_fence_drag(screen_pos: Vector2) -> void:
    if _fence_preview == null:
        return
    var tile: Vector2i = VillageApi.world_to_tile(_screen_to_world(screen_pos))
    _fence_dragging = true
    _fence_drag_start_tile = tile
    _fence_drag_end_tile = tile
    ghost_sprite.visible = false
    _fence_preview.visible = true
    _rebuild_fence_preview()

func _fence_drag_motion(screen_pos: Vector2) -> void:
    var tile: Vector2i = VillageApi.world_to_tile(_screen_to_world(screen_pos))
    if tile == _fence_drag_end_tile:
        return
    _fence_drag_end_tile = tile
    _rebuild_fence_preview()

## Clear the rubber-band without placing; the ghost returns if we are still
## in PLACE mode with the fence asset.
func _cancel_fence_drag() -> void:
    _fence_dragging = false
    _clear_fence_preview()
    if current_mode == Mode.PLACE and selected_asset_id != "":
        ghost_sprite.visible = true

func _clear_fence_preview() -> void:
    if _fence_preview == null:
        return
    for child in _fence_preview.get_children():
        child.queue_free()
    _fence_preview.visible = false
    _fence_preview.modulate = Color(1, 1, 1, 1)

## Redraw the preview from the current corners: one ghost sprite per
## segment, the real piece texture, tinted red when the run is over the
## engine's segment cap (it would be refused).
func _rebuild_fence_preview() -> void:
    if _fence_preview == null or selected_asset_id == "":
        return
    for child in _fence_preview.get_children():
        child.queue_free()
    var asset = Catalog.assets.get(selected_asset_id, {})
    var existing: Dictionary = _fence_existing_tiles(selected_asset_id)
    var segments: Array = _fence_run_segments(_fence_drag_start_tile, _fence_drag_end_tile, existing, Catalog.get_fence_tags(selected_asset_id))
    var snowy: bool = world.snow_tier != "none"
    var scale_v: float = world._asset_render_scale(asset)
    var anchor_x: float = asset.get("anchorX", asset.get("anchor_x", 0.5))
    var anchor_y: float = asset.get("anchorY", asset.get("anchor_y", 0.85))
    for seg in segments:
        var state_info = Catalog.get_fence_state(selected_asset_id, seg[1], snowy)
        if state_info == null:
            continue
        var tex: AtlasTexture = Catalog.get_sprite_texture(state_info)
        if tex == null:
            continue
        var ghost := Sprite2D.new()
        ghost.centered = false
        ghost.texture = tex
        ghost.scale = Vector2(scale_v, scale_v)
        ghost.offset = Vector2(-tex.region.size.x * anchor_x, -tex.region.size.y * anchor_y)
        ghost.position = _fence_tile_anchor_pos(seg[0], asset)
        _fence_preview.add_child(ghost)
    var over_cap: bool = _fence_run_tiles(_fence_drag_start_tile, _fence_drag_end_tile).size() > FENCE_MAX_SEGMENTS
    _fence_preview.modulate = Color(1, 0.35, 0.35, FENCE_PREVIEW_ALPHA) if over_cap else Color(1, 1, 1, FENCE_PREVIEW_ALPHA)

## POST the two corners (tile centres, world px — the engine floors them to
## tiles) and clear the rubber-band. The segments arrive through
## object_created. A refusal (409 names the blocked tile) is logged; the
## preview is gone by then and a second drag is the natural retry.
func _commit_fence_drag() -> void:
    if not _fence_dragging:
        return
    _fence_dragging = false
    var asset_id: String = selected_asset_id
    if asset_id == "" or _fence_preview == null:
        _cancel_fence_drag()
        return
    var a: Vector2 = Vector2(_fence_drag_start_tile) * TILE_SIZE + Vector2(TILE_SIZE, TILE_SIZE) * 0.5
    var b: Vector2 = Vector2(_fence_drag_end_tile) * TILE_SIZE + Vector2(TILE_SIZE, TILE_SIZE) * 0.5
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, code, _h, body):
        http.queue_free()
        if not Auth.check_response(code):
            return
        if code >= 200 and code < 300:
            return
        var msg: String = ""
        var json = JSON.parse_string(body.get_string_from_utf8())
        if json is Dictionary:
            msg = str(json.get("error", ""))
        push_error("Fence run refused (" + str(code) + "): " + msg)
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var payload: String = JSON.stringify({
        "asset_id": asset_id,
        "x1": a.x, "y1": a.y,
        "x2": b.x, "y2": b.y,
    })
    http.request(Auth.api_base + "/api/village/admin/fence/place", headers, HTTPClient.METHOD_POST, payload)
    _cancel_fence_drag()

## Every run id a selected fence segment carries, in tag order (oldest run
## first). A junction post shared by several runs carries several.
func _selected_fence_run_ids() -> Array:
    var ids: Array = []
    if selected_object == null:
        return ids
    var tags = selected_object.get_meta("tags", [])
    if tags is Array:
        for t in tags:
            var s: String = str(t)
            if s.begins_with(FENCE_RUN_TAG_PREFIX):
                ids.append(s.substr(FENCE_RUN_TAG_PREFIX.length()))
    return ids

## The run "Delete fence run" acts on: the OLDEST run the selected segment
## belongs to. Unambiguous except on a shared junction, where the confirm
## dialog says so.
func _selected_fence_run_id() -> String:
    var ids: Array = _selected_fence_run_ids()
    return "" if ids.is_empty() else str(ids[0])

## Count the placed segments sharing the selected run — for the confirm text.
func _fence_run_segment_count(run_id: String) -> int:
    var tag: String = FENCE_RUN_TAG_PREFIX + run_id
    var n: int = 0
    for node in world.placed_objects.values():
        if node == null or not node.has_meta("tags"):
            continue
        var tags = node.get_meta("tags", [])
        if tags is Array and tags.has(tag):
            n += 1
    return n

## "Delete fence run" entry point (panel button): confirm, then
## _do_delete_fence_run removes every segment of the selected segment's run.
## The single-segment Delete stays separate — that is how a gap for a gate
## is opened.
func delete_selected_fence_run() -> void:
    var run_id: String = _selected_fence_run_id()
    if run_id == "":
        return
    var n: int = _fence_run_segment_count(run_id)
    var shared_by: int = _selected_fence_run_ids().size()
    _delete_dialog.title = "Delete fence run"
    if shared_by > 1:
        # A junction post belongs to several runs; say which one goes. A
        # shared post itself survives until its last run is deleted.
        _delete_dialog.dialog_text = "This post is shared by " + str(shared_by) + " fence runs. Delete the oldest one (" + str(n) + " segments)? Shared posts stay for the other runs. This cannot be undone."
    else:
        _delete_dialog.dialog_text = "Delete this fence run (" + str(n) + " segments)? This cannot be undone."
    _pending_delete = "fence-run"
    _delete_dialog.popup_centered()

## POST /api/village/admin/fence/delete {run_id}. Every segment reaches all
## clients as its own object_deleted broadcast, which removes the nodes; we
## just drop the local selection.
func _do_delete_fence_run() -> void:
    var run_id: String = _selected_fence_run_id()
    if run_id == "":
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_r, c, _h, _b):
        http.queue_free()
        Auth.check_response(c)
    )
    var headers: PackedStringArray = Auth.auth_headers()
    var body: String = JSON.stringify({"run_id": run_id})
    http.request(Auth.api_base + "/api/village/admin/fence/delete",
        headers, HTTPClient.METHOD_POST, body)
    _deselect()


# --- Drag-to-move ---

func _cancel_drag() -> void:
    if _dragging and selected_object != null:
        # Snap object back to original position
        selected_object.position = _drag_start_obj_pos
    _dragging = false
    _drag_pending = false

func _drag_move(screen_pos: Vector2) -> void:
    if selected_object == null:
        return
    var current_world: Vector2 = _screen_to_world(screen_pos)
    var delta: Vector2 = current_world - _drag_start_world
    var new_pos: Vector2 = _drag_start_obj_pos + delta
    # Force visual refresh — hide, move, show. Without this, the HTML5
    # renderer leaves a ghost of the sprite at the old position.
    selected_object.visible = false
    selected_object.position = new_pos
    selected_object.visible = true

func _drag_end(screen_pos: Vector2) -> void:
    if selected_object == null:
        return
    var current_world: Vector2 = _screen_to_world(screen_pos)
    var delta: Vector2 = current_world - _drag_start_world
    var new_pos: Vector2 = _drag_start_obj_pos + delta
    selected_object.position = new_pos
    world.move_object(selected_object, new_pos)

# --- Terrain painting ---

func set_terrain_type(terrain_type: int) -> void:
    _terrain_type = terrain_type

## Screen-pixel radius of the terrain brush. Kept constant so the cursor
## footprint feels the same physical size no matter how far the camera is
## zoomed — the tile count scales inversely with zoom.
const TERRAIN_BRUSH_SCREEN_RADIUS: float = 18.0

func _paint_terrain_at(screen_pos: Vector2) -> void:
    var world_pos: Vector2 = _screen_to_world(screen_pos)
    var zoom: float = camera.zoom.x
    if zoom <= 0:
        zoom = 1.0
    var world_radius: float = TERRAIN_BRUSH_SCREEN_RADIUS / zoom
    var tile_radius: float = world_radius / TILE_SIZE
    # At normal zoom the brush is sub-tile; always paint the center tile so
    # a click at zoom=1 still does something.
    var center_tile: Vector2i = VillageApi.world_to_tile(world_pos)
    if tile_radius < 0.5:
        world.paint_terrain(center_tile.x, center_tile.y, _terrain_type)
        return
    # Iterate the square that bounds the circle, keep only tiles whose
    # center is within world_radius of the click. Circle feels more natural
    # than the axis-aligned square wendy would otherwise end up with.
    var tile_reach: int = int(ceil(tile_radius))
    var r2: float = world_radius * world_radius
    for dy in range(-tile_reach, tile_reach + 1):
        for dx in range(-tile_reach, tile_reach + 1):
            var tx: int = center_tile.x + dx
            var ty: int = center_tile.y + dy
            # Distance from click point to the tile's center in world px.
            var tile_center := Vector2(
                float(tx) * TILE_SIZE + TILE_SIZE / 2.0,
                float(ty) * TILE_SIZE + TILE_SIZE / 2.0,
            )
            if tile_center.distance_squared_to(world_pos) <= r2:
                world.paint_terrain(tx, ty, _terrain_type)

func _process(delta: float) -> void:
    if _terrain_save_timer > 0:
        _terrain_save_timer -= delta
        if _terrain_save_timer <= 0:
            world.terrain_saver.save()
    if _should_edge_pan():
        _edge_pan(delta)

## Auto-pan the camera when the mouse approaches the viewport edge during
## an active placement/drag/paint operation. Ghost-sprite placement,
## object drag-to-move, and terrain painting all benefit from being able
## to scroll the map without releasing the mouse. Mirror of the pattern
## most isometric/top-down editors use.
const EDGE_PAN_MARGIN: float = 48.0
const EDGE_PAN_SPEED: float = 800.0  # world pixels per second at margin edge

func _should_edge_pan() -> bool:
    if not active:
        return false
    if popup_open:
        return false
    if current_mode == Mode.PLACE and ghost_sprite != null and ghost_sprite.visible:
        return true
    if _dragging:
        return true
    if _terrain_painting:
        return true
    return false

func _edge_pan(delta: float) -> void:
    var vp = get_viewport()
    if vp == null:
        return
    var mouse: Vector2 = vp.get_mouse_position()
    var size: Vector2 = vp.get_visible_rect().size
    # Don't pan while the mouse is in the UI strip (top bar / left panel)
    # — the user isn't trying to reach the map edge from there.
    var panel_edge: float = _panel_right_edge()
    if mouse.x < panel_edge or mouse.y < TOP_BAR_HEIGHT:
        return

    var pan := Vector2.ZERO
    var map_left: float = panel_edge
    if mouse.x < map_left + EDGE_PAN_MARGIN:
        pan.x = -(1.0 - (mouse.x - map_left) / EDGE_PAN_MARGIN)
    elif mouse.x > size.x - EDGE_PAN_MARGIN:
        pan.x = 1.0 - (size.x - mouse.x) / EDGE_PAN_MARGIN
    var map_top: float = TOP_BAR_HEIGHT
    if mouse.y < map_top + EDGE_PAN_MARGIN:
        pan.y = -(1.0 - (mouse.y - map_top) / EDGE_PAN_MARGIN)
    elif mouse.y > size.y - EDGE_PAN_MARGIN:
        pan.y = 1.0 - (size.y - mouse.y) / EDGE_PAN_MARGIN

    if pan == Vector2.ZERO:
        return
    var zoom: float = camera.zoom.x if camera.zoom.x > 0 else 1.0
    camera.position += pan * EDGE_PAN_SPEED * delta / zoom
    camera._clamp_position()

# --- Coordinate conversion ---

func _screen_to_world(screen_pos: Vector2) -> Vector2:
    var viewport: Viewport = get_viewport()
    var canvas_transform: Transform2D = viewport.get_canvas_transform()
    return canvas_transform.affine_inverse() * screen_pos
