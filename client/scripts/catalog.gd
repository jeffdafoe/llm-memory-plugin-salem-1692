extends Node
## Autoloaded singleton — loads the asset catalog from the Go API.
## Downloads spritesheets via HTTP (or loads them from the package, for our
## own res:// art) and caches them as textures.
## Other scripts access it via the global `Catalog` name.

signal catalog_loaded
signal npc_behaviors_loaded
signal state_tags_loaded
signal object_tags_loaded
# Fired when the WS asset_state_tags_updated event lands — the asset popup
# subscribes to this so an open inspector refreshes after another admin
# adds or removes a tag.
signal state_tags_changed(asset_id: String, state: String, tags: Array)

# True once the catalog AND all sheets have been fetched
var loaded: bool = false

# All assets keyed by asset id
var assets: Dictionary = {}

# Assets grouped by category: the categories that have no group
var categories: Dictionary = {}

# The other categories, under their group (asset.category_group, LLM-1572):
# group -> {category -> [assets]}, such as scenes -> {camp -> [...]}
var category_groups: Dictionary = {}

# Tileset packs keyed by pack id
var packs: Dictionary = {}

# Sprite sheet texture cache — keyed by sheet path, value is ImageTexture
var sheet_cache: Dictionary = {}

# Sheets currently being downloaded
var _pending_sheets: int = 0

# NPC behavior catalog — array of {slug, display_name} dictionaries
# Populated asynchronously after _ready(); editor_panel reads this when the
# NPC behavior dropdown is built. Small list (single digits), fetch in parallel
# with the main asset catalog.
var npc_behaviors: Array = []
var npc_behaviors_loaded_flag: bool = false

# State-tag allowlist — server-side truth for what state tags the editor can
# apply / filter by. Same shape as npc_behaviors: small array loaded once
# after login. Consumers (state-tag editor) subscribe
# to state_tags_loaded.
var state_tags: Array = []
var state_tags_loaded_flag: bool = false

# Per-instance object tag allowlist (ZBBS-069). Different from state_tags
# above — this controls what tags you can apply to individual placed
# objects via the selection panel (e.g. 'tavern').
var object_tags: Array = []
var object_tags_loaded_flag: bool = false

# The rooms' floor plans (LLM-768), structure id -> plan, from
# /api/village/rooms: grid, door, keeper, keeper_door, stations — squares and
# the art points people are drawn at. The room window reads them.
var rooms: Dictionary = {}
# The plans of rooms other than a structure's common room (LLM-801: the Inn's
# upstairs hall and guest rooms), "<structure id>/<room>" -> plan.
var room_plans: Dictionary = {}

# Base URL for the Go API
var api_base: String = ""

func _ready() -> void:
    if OS.has_feature("web"):
        api_base = JavaScriptBridge.eval("window.location.origin", true)
    else:
        api_base = "http://zbbs.local"

    # Every one of these is an authed endpoint (the v2 routes sit behind
    # requireAuth), and autoload _ready() runs before the user has a session
    # token. Defer all of them until login completes. _load_catalog used to
    # fire here unconditionally — ZBBS-HOME-318 gave it a Bearer header but not
    # an auth gate, so on a cold start / deploy restart it would 401 before
    # auth, never retry, and strand the world on the loading curtain
    # (catalog_loaded never emits, and load_objects() is gated on it). Gating it
    # alongside its siblings closes that race (ZBBS-HOME-324).
    if Auth.authenticated:
        _load_catalog()
        _load_npc_behaviors()
        _load_state_tags()
        _load_object_tags()
        _load_rooms()
    else:
        Auth.logged_in.connect(_load_catalog)
        Auth.logged_in.connect(_load_npc_behaviors)
        Auth.logged_in.connect(_load_state_tags)
        Auth.logged_in.connect(_load_object_tags)
        Auth.logged_in.connect(_load_rooms)

func _load_catalog() -> void:
    # Now gated on Auth.logged_in, which can fire again on a re-login. The
    # catalog download is heavy (every spritesheet), so skip if it already
    # succeeded. A failed load leaves `loaded` false, so a later login still
    # retries — exactly the retry the old unconditional call never had.
    if loaded:
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    http.request_completed.connect(_on_catalog_loaded.bind(http))
    # v2 serves the asset catalog at /api/village/assets (v1 used /api/assets).
    # v1's /api/assets was unauthenticated; the v2 route sits behind requireAuth,
    # so the Bearer header is mandatory here just like the sibling catalog loads.
    # The AssetDTO is snake_case; _parse_catalog already reads snake_case (with
    # camelCase fallbacks) so no field changes are needed here.
    var headers: PackedStringArray = Auth.auth_headers(false)
    var error = http.request(api_base + "/api/village/assets", headers)
    if error != OK:
        push_error("Failed to request asset catalog: " + str(error))

func _on_catalog_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return

    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Catalog request failed: result=" + str(result) + " code=" + str(response_code))
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null:
        push_error("Failed to parse catalog JSON")
        return

    _parse_catalog(json)

    # Collect all unique sheet paths and download them
    var unique_sheets: Dictionary = {}
    for asset_id in assets:
        var asset = assets[asset_id]
        for state in asset.get("states", []):
            var sheet: String = state.get("sheet", "")
            if sheet != "" and not unique_sheets.has(sheet):
                unique_sheets[sheet] = true
                for trade in StallScenes.TRADES:
                    if trade_sheet(sheet, trade) != "":
                        unique_sheets[trade_sheet(sheet, trade)] = true

    _pending_sheets = unique_sheets.size()
    if _pending_sheets == 0:
        loaded = true
        catalog_loaded.emit()
        return

    print("Catalog: downloading ", _pending_sheets, " spritesheets...")
    for sheet_path in unique_sheets:
        _download_sheet(sheet_path)

func _download_sheet(sheet_path: String) -> void:
    # Our own art (LLM-967, tools/landscape-art) is packed into the client, so a
    # res:// sheet is loaded from the package, not requested.
    if sheet_path.begins_with("res://"):
        _load_packed_sheet(sheet_path)
        return
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    # Sheet paths are like "/tilesets/..." — served by nginx
    var url: String = api_base + sheet_path

    http.request_completed.connect(_on_sheet_downloaded.bind(http, sheet_path))
    var err = http.request(url)
    if err != OK:
        push_error("Failed to request sheet: " + sheet_path + " error=" + str(err))
        _pending_sheets -= 1
        _check_all_sheets_loaded()

func _on_sheet_downloaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest, sheet_path: String) -> void:
    http.queue_free()

    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Sheet download failed: " + sheet_path + " code=" + str(response_code))
        _pending_sheets -= 1
        _check_all_sheets_loaded()
        return

    # Create an Image from the PNG data and convert to ImageTexture
    var image = Image.new()
    var err = image.load_png_from_buffer(body)
    if err != OK:
        push_error("Failed to decode sheet PNG: " + sheet_path)
        _pending_sheets -= 1
        _check_all_sheets_loaded()
        return

    var texture = ImageTexture.create_from_image(image)
    sheet_cache[sheet_path] = texture

    _pending_sheets -= 1
    _check_all_sheets_loaded()

## A sheet packed into the client. Only a PNG under res://assets/ is art: the
## catalog names the path, so it is normalised first (an "assets/../" would
## otherwise reach outside) and checked BEFORE load(), which would load any
## resource type. Cached under the catalog's own path. Imported lossless, so
## get_image() reads its pixels back for hit-testing as it does for a
## downloaded sheet.
func _load_packed_sheet(sheet_path: String) -> void:
    var path := packed_sheet_path(sheet_path)
    if path == "":
        push_error("Invalid packed sheet: " + sheet_path)
    else:
        var texture := load(path) as Texture2D
        if texture == null:
            push_error("Packed sheet not found: " + sheet_path)
        else:
            sheet_cache[sheet_path] = texture
    _pending_sheets -= 1
    _check_all_sheets_loaded()

## The package path a catalog res:// sheet may load from: normalised, a PNG,
## under res://assets/; "" when it is not one.
static func packed_sheet_path(sheet_path: String) -> String:
    var path := sheet_path.simplify_path()
    if not path.begins_with("res://assets/") or path.get_extension().to_lower() != "png":
        return ""
    return path

func _check_all_sheets_loaded() -> void:
    if _pending_sheets <= 0:
        print("Catalog: all sheets loaded (", sheet_cache.size(), " textures)")
        loaded = true
        catalog_loaded.emit()

func _load_npc_behaviors() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)

    http.request_completed.connect(_on_npc_behaviors_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var err = http.request(api_base + "/api/village/npc-behaviors", headers)
    if err != OK:
        push_error("Failed to request npc behaviors: " + str(err))

func _on_npc_behaviors_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()

    if not Auth.check_response(response_code):
        return

    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("NPC behaviors request failed: result=" + str(result) + " code=" + str(response_code))
        return

    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        push_error("Failed to parse npc-behaviors JSON")
        return

    npc_behaviors = json
    npc_behaviors_loaded_flag = true
    npc_behaviors_loaded.emit()

func _load_state_tags() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_state_tags_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var err = http.request(api_base + "/api/assets/state-tags", headers)
    if err != OK:
        push_error("Failed to request state tags: " + str(err))

func _on_state_tags_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()
    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("State tags request failed: result=" + str(result) + " code=" + str(response_code))
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        push_error("Failed to parse state-tags JSON")
        return
    state_tags = json
    state_tags_loaded_flag = true
    state_tags_loaded.emit()

func _load_object_tags() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_object_tags_loaded.bind(http))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var err = http.request(api_base + "/api/village/object-tags", headers)
    if err != OK:
        push_error("Failed to request object tags: " + str(err))

func _on_object_tags_loaded(result: int, response_code: int, headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()
    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Object tags request failed: result=" + str(result) + " code=" + str(response_code))
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if json == null or not (json is Array):
        push_error("Failed to parse object-tags JSON")
        return
    object_tags = json
    object_tags_loaded_flag = true
    object_tags_loaded.emit()

## Fetch the room plans again — a structure that stands up after login (a
## player's tent, LLM-798) has no plan in the set loaded then.
func reload_rooms() -> void:
    _load_rooms()

func _load_rooms() -> void:
    var http = HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_rooms_loaded.bind(http))
    var err = http.request(api_base + "/api/village/rooms", Auth.auth_headers(false))
    if err != OK:
        push_error("Failed to request room plans: " + str(err))

func _on_rooms_loaded(result: int, response_code: int, _headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest) -> void:
    http.queue_free()
    if not Auth.check_response(response_code):
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        push_error("Room plans request failed: result=" + str(result) + " code=" + str(response_code))
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if not (json is Dictionary) or not (json.get("rooms", null) is Array):
        push_error("Failed to parse room plans JSON")
        return
    set_rooms(json["rooms"])

## Keep the plans by structure id — a plan naming a `room` by structure and
## room (LLM-801).
func set_rooms(list: Array) -> void:
    rooms = {}
    room_plans = {}
    for plan in list:
        if not plan is Dictionary:
            continue
        var sid := str(plan.get("structure_id", ""))
        var room := str(plan.get("room", ""))
        if room == "":
            rooms[sid] = plan
        else:
            room_plans[sid + "/" + room] = plan

## The plan of a room of the structure: its common room's for "", else that
## room's; {} when it has none.
func room_plan(structure_id: String, room: String) -> Dictionary:
    if room == "":
        return rooms.get(structure_id, {})
    return room_plans.get(structure_id + "/" + room, {})

## Called from event_client when the WS asset_state_tags_updated event
## arrives. Updates our cached copy of the asset's state tags so downstream
## reads (asset popup tag editor, future filters) see fresh data, then
## fans out state_tags_changed for UI subscribers.
func apply_state_tags_updated(asset_id: String, state: String, tags: Array) -> void:
    var asset = assets.get(asset_id, null)
    if asset != null:
        for s in asset.get("states", []):
            if s.get("state", "") == state:
                s["tags"] = tags
                break
    state_tags_changed.emit(asset_id, state, tags)

func _parse_catalog(data: Array) -> void:
    for item in data:
        var asset_id: String = item["id"]
        assets[asset_id] = item

        # The v2 /api/village/assets endpoint ships the footprint nested as
        # {"footprint": {"left":N,"right":N,"top":N,"bottom":N}}, but the editor
        # draws the boundary box by reading flat keys (footprint_left/right/top/
        # bottom). Normalize them here, mirroring event_client._on_asset_footprint_updated,
        # so the border draws on first load instead of only after a drag-resize.
        var footprint = item.get("footprint", null)
        if footprint != null and footprint is Dictionary:
            item["footprint_left"]   = int(footprint.get("left",   0))
            item["footprint_right"]  = int(footprint.get("right",  0))
            item["footprint_top"]    = int(footprint.get("top",    0))
            item["footprint_bottom"] = int(footprint.get("bottom", 0))
        else:
            item["footprint_left"]   = 0
            item["footprint_right"]  = 0
            item["footprint_top"]    = 0
            item["footprint_bottom"] = 0

        # Group by category, under the category's group if it has one. What lies on a
        # closed road is not in the editor's list: only the engine places it (LLM-1629).
        var cat: String = item.get("category", "uncategorized")
        var group: String = item.get("category_group", "")
        var by_category: Dictionary = categories
        if group != "":
            by_category = category_groups.get_or_add(group, {})
        if cat != "road-blockage":
            by_category.get_or_add(cat, []).append(item)

        # Track packs
        var pack = item.get("pack", null)
        if pack != null and pack is Dictionary:
            var pack_id: String = pack.get("id", "")
            if pack_id != "" and not packs.has(pack_id):
                packs[pack_id] = pack

## Get the sprite info for an asset in a given state.
## Returns a dictionary with sheet, src_x, src_y, src_w, src_h
## or null if not found.
func get_state(asset_id: String, state: String = "") -> Variant:
    var asset = assets.get(asset_id)
    if asset == null:
        return null

    var states: Array = asset.get("states", [])
    if states.is_empty():
        return null

    # If no state specified, use the asset's default_state or first state
    if state == "":
        state = asset.get("defaultState", asset.get("default_state", "default"))

    for s in states:
        if s.get("state", "") == state:
            return s

    # Fallback to the first state that is not a back layer (LLM-1118: half a
    # picture, drawn only under the keeper of the state it belongs to).
    for s in states:
        var tags = s.get("tags", [])
        if not (tags is Array and tags.has(BACK_LAYER_TAG)):
            return s
    return states[0]

## LLM-1118: the back layer drawn behind whoever stands inside a see-through
## structure showing `state` (world.sync_back_layer): the state named
## state + BACK_LAYER_SUFFIX that carries BACK_LAYER_TAG, or null. Strict, with
## no fallback (get_state falls back to the first state).
const BACK_LAYER_TAG := "back_layer"
const BACK_LAYER_SUFFIX := "-back"

func get_back_layer_state(asset_id: String, state: String) -> Variant:
    var asset = assets.get(asset_id)
    if asset == null or state == "":
        return null
    var want: String = state + BACK_LAYER_SUFFIX
    for s in asset.get("states", []):
        if s.get("state", "") != want:
            continue
        var tags = s.get("tags", [])
        if tags is Array and tags.has(BACK_LAYER_TAG):
            return s
    return null

## LLM-637: the first state of an asset carrying `tag` (asset_state_tag), or
## null. The tag, not the state name, is the engine's contract for role-bearing
## states (berry growth stages, fence pieces) — mirror of sim.Asset.StateForTag.
func get_state_for_tag(asset_id: String, tag: String) -> Variant:
    var asset = assets.get(asset_id)
    if asset == null:
        return null
    for s in asset.get("states", []):
        var tags = s.get("tags", [])
        if tags is Array and tags.has(tag):
            return s
    return null

## LLM-1634: the state that shows a fence's piece `tag`: the one with snow when `snowy` and
## the asset has it, else the one without a season. Null when no state carries the tag.
func get_fence_state(asset_id: String, tag: String, snowy: bool) -> Variant:
    var plain = null
    for s in assets.get(asset_id, {}).get("states", []):
        var tags = s.get("tags", [])
        if not tags is Array or not tags.has(tag):
            continue
        if tags.has("season-winter-snowy"):
            if snowy:
                return s
        elif plain == null and not tags.any(func(t): return str(t).begins_with("season-")):
            plain = s
    return plain

## LLM-1634: the piece tags that a fence can be laid with, those that have a picture out of
## every season (sim.hasPlainPiece).
func get_fence_tags(asset_id: String) -> Array:
    var out: Array = []
    for s in assets.get(asset_id, {}).get("states", []):
        var tags = s.get("tags", [])
        if not tags is Array:
            continue
        for tag in tags:
            if str(tag).begins_with("fence-") and not out.has(tag) and get_fence_state(asset_id, tag, false) != null:
                out.append(tag)
    return out

## LLM-637: a fence-run asset is one whose states carry the fence piece tags.
## The editor drags such an asset into a line or a pen (sim.PlaceFenceRun)
## instead of click-placing it; the `fence-h` mid piece is the marker because
## every shape but a lone post uses it.
func is_fence_run_asset(asset_id: String) -> bool:
    return get_state_for_tag(asset_id, "fence-h") != null

## Get the cached texture for a spritesheet.
func get_sheet_texture(sheet_path: String) -> Texture2D:
    return sheet_cache.get(sheet_path)

## Returns true if a state has animation frames (frame_count > 1).
func is_animated(state_info: Dictionary) -> bool:
    var frame_count: int = state_info.get("frame_count", 1)
    return frame_count > 1

## Build a SpriteFrames resource for an animated state.
## Returns null if the state is static (frame_count <= 1) or the sheet isn't loaded.
## The animation is named "default" and loops automatically.
func get_sprite_frames(state_info: Dictionary) -> SpriteFrames:
    var frame_count: int = state_info.get("frame_count", 1)
    var frame_rate: float = state_info.get("frame_rate", 0.0)
    if frame_count <= 1:
        return null

    var sheet_path: String = state_info.get("sheet", "")
    var sheet_texture: Texture2D = get_sheet_texture(sheet_path)
    if sheet_texture == null:
        return null

    var src_x: int = state_info.get("src_x", state_info.get("srcX", 0))
    var src_y: int = state_info.get("src_y", state_info.get("srcY", 0))
    var src_w: int = state_info.get("src_w", state_info.get("srcW", 0))
    var src_h: int = state_info.get("src_h", state_info.get("srcH", 0))

    var frames = SpriteFrames.new()
    # SpriteFrames comes with a "default" animation — configure it
    frames.set_animation_speed("default", frame_rate)
    frames.set_animation_loop("default", true)

    # Remove the default empty frame that SpriteFrames starts with
    if frames.get_frame_count("default") > 0:
        frames.remove_frame("default", 0)

    # Build atlas textures for each frame — consecutive horizontally
    for i in range(frame_count):
        var atlas = AtlasTexture.new()
        atlas.atlas = sheet_texture
        atlas.region = Rect2(src_x + (i * src_w), src_y, src_w, src_h)
        frames.add_frame("default", atlas)

    return frames

## Get all assets that fit a given slot name.
## Returns an array of asset dictionaries.
func get_assets_for_slot(slot_name: String) -> Array:
    var result: Array = []
    for asset_id in assets:
        var asset = assets[asset_id]
        var fits = asset.get("fits_slot", null)
        # fits_slot can be null (JSON null) or a string — only match actual strings
        if fits != null and fits is String and fits == slot_name:
            result.append(asset)
    result.sort_custom(func(a, b): return a.get("name", "") < b.get("name", ""))
    return result

## Get the slots defined on an asset.
## Returns an array of slot dictionaries [{slot_name, offset_x, offset_y}].
func get_slots(asset_id: String) -> Array:
    var asset = assets.get(asset_id)
    if asset == null:
        return []
    return asset.get("slots", [])

## Sheets that hold a worn look under each frame: the same frames again, one row
## lower for each worse condition (tools/structure-art/stalls.py).
const WORN_SHEETS := [
    "res://assets/structures/stall-wood.png",
    "res://assets/structures/stall-tiled.png",
    "res://assets/structures/stall-fancy.png",
    "res://assets/structures/stall-wood-smithy.png",
    "res://assets/structures/stall-tiled-smithy.png",
    "res://assets/structures/stall-fancy-smithy.png",
    "res://assets/structures/smithy.png",
]
## The row of each condition the engine reports (sim.BusinessCondition).
const WORN_ROWS := {"worn": 1, "badly_worn": 2}

## state_info as one placed object looks (LLM-1198): a market stall tagged with a
## trade (StallScenes.TRADES) has that trade's exterior, the same frames on a
## sheet of its own (stall-wood.png, stall-wood-smithy.png); then its condition.
static func placed_look(state_info: Dictionary, condition: String, tags: Variant) -> Dictionary:
    var sheet := trade_sheet(str(state_info.get("sheet", "")), StallScenes.trade_in(tags))
    if sheet != "":
        state_info = state_info.duplicate()
        state_info["sheet"] = sheet
    return worn_look(state_info, condition)

## The sheet of a trade's exterior for the stall on `sheet`, or "" when it has none.
static func trade_sheet(sheet: String, trade: String) -> String:
    var own := sheet.replace(".png", "-%s.png" % trade)
    return own if trade != "" and WORN_SHEETS.has(own) else ""

## state_info as it looks in `condition`: its frame on the condition's row, when
## its sheet has worn looks. Else state_info itself.
static func worn_look(state_info: Dictionary, condition: String) -> Dictionary:
    var row: int = WORN_ROWS.get(condition, 0)
    if row == 0 or not WORN_SHEETS.has(str(state_info.get("sheet", ""))):
        return state_info
    var look := state_info.duplicate()
    look["src_y"] = int(state_info.get("src_y", state_info.get("srcY", 0)))             + row * int(state_info.get("src_h", state_info.get("srcH", 0)))
    return look

## Get an AtlasTexture for a specific sprite on a sheet.
## This is the main way to get a drawable texture for an asset state.
func get_sprite_texture(state_info: Dictionary) -> AtlasTexture:
    var sheet_path: String = state_info.get("sheet", "")
    var sheet_texture: Texture2D = get_sheet_texture(sheet_path)
    if sheet_texture == null:
        push_warning("Sheet not loaded: " + sheet_path)
        return null

    var atlas = AtlasTexture.new()
    atlas.atlas = sheet_texture
    atlas.region = Rect2(
        state_info.get("src_x", state_info.get("srcX", 0)),
        state_info.get("src_y", state_info.get("srcY", 0)),
        state_info.get("src_w", state_info.get("srcW", 0)),
        state_info.get("src_h", state_info.get("srcH", 0))
    )
    return atlas
