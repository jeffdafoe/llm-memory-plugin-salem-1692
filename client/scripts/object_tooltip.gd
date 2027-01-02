extends CanvasLayer
## Object tooltip — shows a small floating label when hovering over objects
## in viewer mode (editor not active). Displays the object name and owner.
##
## Uses _input (not _unhandled_input) for the same reason as editor.gd:
## UI Controls on CanvasLayers consume events between _input and
## _unhandled_input, so hover detection must happen in _input.

const ForestTree = preload("res://scripts/forest_tree.gd")
const CornPlant = preload("res://scripts/corn_plant.gd")
const LotMarks = preload("res://scripts/lot_marks.gd")

const COLOR_BG = Color(0.10, 0.08, 0.06, 0.92)
const COLOR_BORDER = Color(0.45, 0.35, 0.22, 0.8)
const COLOR_TEXT = Color(0.85, 0.75, 0.55, 1.0)
const COLOR_TEXT_DIM = Color(0.63, 0.56, 0.44, 1.0)
const COLOR_REPAIR = Color(0.93, 0.66, 0.45, 1.0)

## Scenery that says what it is, by its asset's category (LLM-1556). For players
## only: such a thing has no display_name, since a named thing is a place to the
## villagers, and one of them who stands near it would count as being there.
const SCENERY_LABELS := {"survey": "Survey stake", "watch-huts": "Watch hut"}

var _tooltip_panel: PanelContainer = null
var _name_label: Label = null
var _owner_label: Label = null
var _berry_label: Label = null
var _repair_label: Label = null
var _inside_label: Label = null
var _font: Font = null

# References set by main.gd
var world: Node2D = null
var editor: CanvasLayer = null
var camera: Node = null

# Track which object we're hovering to avoid redundant updates
var _hovered_node: Node2D = null

## On a touch screen a tap shows the tooltip for a moment (LLM-1391).
var _touch := TouchTooltip.new()
var _touch_pos := Vector2.ZERO

func _ready() -> void:
    layer = 3  # Above world, below editor panels
    _font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")

    _tooltip_panel = PanelContainer.new()
    _tooltip_panel.visible = false
    # Nothing to press: a click on it is meant for the village behind (LLM-828).
    _tooltip_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE

    var style = StyleBoxFlat.new()
    style.bg_color = COLOR_BG
    style.border_width_left = 1
    style.border_width_top = 1
    style.border_width_right = 1
    style.border_width_bottom = 1
    style.border_color = COLOR_BORDER
    style.corner_radius_top_left = 4
    style.corner_radius_top_right = 4
    style.corner_radius_bottom_left = 4
    style.corner_radius_bottom_right = 4
    style.content_margin_left = 10.0
    style.content_margin_right = 10.0
    style.content_margin_top = 6.0
    style.content_margin_bottom = 6.0
    _tooltip_panel.add_theme_stylebox_override("panel", style)

    var vbox = VBoxContainer.new()
    vbox.add_theme_constant_override("separation", 2)
    _tooltip_panel.add_child(vbox)

    _name_label = Label.new()
    _name_label.add_theme_color_override("font_color", COLOR_TEXT)
    _name_label.add_theme_font_override("font", _font)
    _name_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(14))
    vbox.add_child(_name_label)

    _owner_label = Label.new()
    _owner_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    _owner_label.add_theme_font_override("font", _font)
    _owner_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(12))
    _owner_label.visible = false
    vbox.add_child(_owner_label)

    # What needs mending here and what the town pays (LLM-698) — filled
    # asynchronously by the same hover read as the berry count.
    _repair_label = Label.new()
    _repair_label.add_theme_color_override("font_color", COLOR_REPAIR)
    _repair_label.add_theme_font_override("font", _font)
    _repair_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(12))
    _repair_label.autowrap_mode = TextServer.AUTOWRAP_WORD
    _repair_label.custom_minimum_size = Vector2(220, 0)
    _repair_label.visible = false
    vbox.add_child(_repair_label)

    # Live berry count for a gatherable bush (LLM-52) — filled asynchronously by
    # the pull-on-hover gather-count fetch, so it sits between owner and inside.
    _berry_label = Label.new()
    _berry_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    _berry_label.add_theme_font_override("font", _font)
    _berry_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(12))
    _berry_label.visible = false
    vbox.add_child(_berry_label)

    # Lists current occupants — the placed NPCs whose
    # inside_structure_id matches this object. Wraps so the line can
    # accommodate a busy tavern without the panel growing unbounded.
    _inside_label = Label.new()
    _inside_label.add_theme_color_override("font_color", COLOR_TEXT_DIM)
    _inside_label.add_theme_font_override("font", _font)
    _inside_label.add_theme_font_size_override("font_size", OrientationGuard.text_size(12))
    _inside_label.autowrap_mode = TextServer.AUTOWRAP_WORD
    _inside_label.custom_minimum_size = Vector2(220, 0)
    _inside_label.visible = false
    vbox.add_child(_inside_label)

    add_child(_tooltip_panel)

func _input(event: InputEvent) -> void:
    if OrientationGuard.is_touch():
        _touch_input(event)
        return
    if event is InputEventMouseMotion:
        _update_hover(event.position)

## Touch screen (LLM-1391): no hover. A press hides the tooltip at once; a tap
## shows the tooltip of the object under it, and _process fades it out.
func _touch_input(event: InputEvent) -> void:
    var eligible := true
    if event is InputEventMouseButton and camera != null:
        eligible = not (camera.modal_open or camera._is_over_ui(event.position))
    match _touch.tap_for(event, eligible):
        TouchTooltip.Tap.HIDE:
            _hide_and_forget()
        TouchTooltip.Tap.SHOW:
            _update_hover(event.position)
            # A bare bush stays hidden until its berry count comes in, so the
            # clock starts on the hit, not on a visible panel.
            if _hovered_node != null:
                _touch_pos = event.position
                _tooltip_panel.modulate.a = 1.0
                _touch.start(Time.get_ticks_msec())

func _process(_delta: float) -> void:
    # A window that opens over the village hides a tooltip already up, on a
    # desktop too: no mouse motion need come to hide it (LLM-1535).
    if camera != null and camera.modal_open:
        _touch.cancel_tap()
        _hide_and_forget()
        return
    if not _touch.is_running():
        return
    var a := _touch.alpha(Time.get_ticks_msec())
    if a <= 0.0:
        _hide_and_forget()
        return
    _tooltip_panel.modulate.a = a
    # Placed again each frame: the panel's size is only measured after the
    # frame it is filled, and a late berry or repair line grows it.
    if _tooltip_panel.visible:
        _place_tooltip(_touch_pos)

## Unlike _hide_tooltip this also forgets an object whose panel was never shown,
## so a late berry count or repair answer can't reveal it afterwards.
func _hide_and_forget() -> void:
    _touch.stop()
    _hide_tooltip()
    _hovered_node = null
    _tooltip_panel.modulate.a = 1.0

func _update_hover(screen_pos: Vector2) -> void:
    if world == null:
        return

    # The village is covered here: a window is open (a room, the Pay box), or a
    # UI panel is under the pointer (LLM-1535). As in actor_tooltip.gd.
    if camera != null and (camera.modal_open or camera._is_over_ui(screen_pos)):
        _hide_and_forget()
        return

    # Skip if over top bar area
    if screen_pos.y < 40.0:
        _hide_tooltip()
        return

    # Skip if over editor panel area
    if editor != null and editor.active and screen_pos.x < 240.0:
        _hide_tooltip()
        return

    var hit = _find_object_at(screen_pos)
    if hit == null:
        _hide_tooltip()
        return

    if hit != _hovered_node:
        _hovered_node = hit
        _show_tooltip(hit)

    if not _tooltip_panel.visible:
        return

    _place_tooltip(screen_pos)

func _place_tooltip(screen_pos: Vector2) -> void:
    # Position tooltip near cursor, offset so it doesn't overlap
    _tooltip_panel.position = Vector2(screen_pos.x + 16, screen_pos.y - 8)

    # Keep tooltip on screen
    var viewport_size: Vector2 = get_viewport().get_visible_rect().size
    var tooltip_size: Vector2 = _tooltip_panel.size
    if _tooltip_panel.position.x + tooltip_size.x > viewport_size.x:
        _tooltip_panel.position.x = screen_pos.x - tooltip_size.x - 8
    if _tooltip_panel.position.y + tooltip_size.y > viewport_size.y:
        _tooltip_panel.position.y = screen_pos.y - tooltip_size.y - 8
    if _tooltip_panel.position.y < 0:
        _tooltip_panel.position.y = screen_pos.y + 20

func _show_tooltip(node: Node2D) -> void:
    var asset_id: String = node.get_meta("asset_id", "")
    var owner: String = node.get_meta("owner", "")
    var display_name_meta: String = node.get_meta("display_name", "")
    var is_editing: bool = editor != null and editor.active

    # Build the inside-occupant list up front — it influences whether
    # the tooltip is shown at all in viewer mode.
    var object_id: String = node.get_meta("object_id", "")
    var inside_names: String = _format_inside_occupants(object_id)

    # The berry line is async (filled by the gather-count fetch); reset it each
    # hover so a prior object's count never lingers.
    _berry_label.text = ""
    _berry_label.visible = false
    _repair_label.text = ""
    _repair_label.visible = false

    # Pull-on-hover (LLM-52): ask the server for this object's gatherable count.
    # Fired for every hovered object; _on_count_loaded shows a line only for a
    # gatherable source and discards a stale response if the cursor moved on.
    if object_id != "":
        _fetch_count(object_id)

    # Set the name now (display_name override, else catalog asset name) even when
    # the sync content isn't yet informative, so the async berry handler can
    # reveal a name-bearing tooltip for a bare, unowned wild bush.
    var asset: Dictionary = Catalog.assets.get(asset_id, {})
    var scenery: String = SCENERY_LABELS.get(str(asset.get("category", "")), "")
    # Corn has no count to wait for: its look says how it stands (LLM-1705).
    var corn: String = CornPlant.status(asset, str(node.get_meta("current_state", "")), world.village_season if world != null else "")
    if corn != "":
        scenery = CornPlant.NAME
        _berry_label.text = corn
        _berry_label.visible = true
    var cut: String = LotMarks.words(node.get_meta("tags", []))
    if cut != "":
        _berry_label.text = cut
        _berry_label.visible = true
    # A lot that somebody has carries their name in place of "Survey stake" (LLM-1725).
    var is_lot: bool = owner != "" and str(asset.get("category", "")) == "survey" and not is_editing
    if is_lot:
        scenery = LotMarks.lot_of(owner, world.get_owner_display_name(owner))
    if display_name_meta != "":
        _name_label.text = display_name_meta
    elif scenery != "" and not is_editing:
        _name_label.text = scenery
    else:
        _name_label.text = asset.get("name", asset_id)

    if owner != "" and not is_lot:
        var display_name: String = world.get_owner_display_name(owner)
        _owner_label.text = "Owner: " + display_name
        _owner_label.visible = true
    else:
        _owner_label.visible = false

    if inside_names != "":
        _inside_label.text = "Inside: " + inside_names
        _inside_label.visible = true
    else:
        _inside_label.visible = false

    # Show now if the sync content is informative (owner / custom name / scenery
    # label / occupants, or the editor is open); otherwise stay hidden and let the count
    # fetch reveal it for a gatherable bush. Visibility is decoupled from
    # _hovered_node so a pending fetch can still resolve.
    var informative: bool = is_editing or owner != "" or display_name_meta != "" or scenery != "" or inside_names != ""
    _tooltip_panel.visible = informative

## Pull-on-hover gather count (LLM-52). Fetches the hovered object's live
## gatherable stock so the tooltip can show "N berries" / "Picked clean". A
## fresh HTTPRequest per hover-enter; _on_count_loaded race-guards against the
## cursor having moved on. Deliberately not pushed via ObjectDTO/WS — the count
## changes on every gather + regen tick and is only needed under the cursor.
func _fetch_count(object_id: String) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(_on_count_loaded.bind(http, object_id))
    var headers: PackedStringArray = Auth.auth_headers(false)
    var url: String = VillageApi.api_base + "/api/village/object/gather?id=" + object_id.uri_encode()
    if http.request(url, headers) != OK:
        http.queue_free()

func _on_count_loaded(result: int, response_code: int, _headers: PackedStringArray, body: PackedByteArray, http: HTTPRequest, object_id: String) -> void:
    http.queue_free()
    # Race guard: ignore if the cursor has left this object since the fetch
    # (covers a null or freed _hovered_node too).
    if not is_instance_valid(_hovered_node) or str(_hovered_node.get_meta("object_id", "")) != object_id:
        return
    if result != HTTPRequest.RESULT_SUCCESS or response_code != 200:
        return
    var json = JSON.parse_string(body.get_string_from_utf8())
    if typeof(json) != TYPE_DICTIONARY:
        return
    # Something here the town pays to mend (LLM-698): say what and for how
    # much, in place of any count — a broken well gives nothing until mended.
    # Shown for unnamed objects too (a fence rail, a crate).
    if json.get("repair") is Dictionary:
        _repair_label.text = repair_text(json["repair"])
        _repair_label.visible = true
        _tooltip_panel.visible = true
        return
    if not bool(json.get("gatherable", false)):
        return
    # Infinite sources (a well) report no count — nothing to show.
    if json.get("available", null) == null:
        return
    var n: int = int(json.get("available", 0))
    var item: String = str(json.get("item", "berries"))
    if item == ForestTree.YIELD:
        _berry_label.text = ForestTree.logs_text(n, str(_hovered_node.get_meta("current_state", "")))
    elif n <= 0:
        # A source that still satisfies a need in place — a well you can still
        # drink from whose water-pail forage stock is spent — is not exhausted,
        # so suppress the berry-bush "Picked clean" line for it (LLM-282). A
        # plain berry bush reports no in-place need, so it still reads
        # "Picked clean". Clear the label first so no prior hover's count lingers.
        if bool(json.get("serves_in_place", false)):
            _berry_label.text = ""
            return
        _berry_label.text = "Picked clean"
    elif n == 1:
        # Singularize the berry family for the "1 X" case:
        # berries -> berry, raspberries -> raspberry, blueberries -> blueberry.
        var singular: String = item
        if item.ends_with("berries"):
            singular = item.trim_suffix("berries") + "berry"
        _berry_label.text = "1 " + singular
    else:
        _berry_label.text = str(n) + " " + item
    _berry_label.visible = true
    _tooltip_panel.visible = true

## The repair lines for the hover read's `repair` (sim.RepairSiteView): what is
## broken, then who is mending it, what the town pays, or that it cannot pay.
static func repair_text(r: Dictionary) -> String:
    var fact := str(r.get("fact", "")).strip_edges()
    if fact != "" and not (fact.ends_with(".") or fact.ends_with("!")):
        fact += "."
    var road := str(r.get("site_kind", "")) == "road"
    var mender := str(r.get("mender_name", ""))
    var bounty := int(r.get("bounty", 0))
    var second := ""
    if mender != "":
        second = "%s is %s it." % [mender, "clearing" if road else "mending"]
    elif bool(r.get("chest_can_pay", false)) and bounty > 0:
        second = "The town pays %s to %s it." % ["1 coin" if bounty == 1 else "%d coins" % bounty, "clear" if road else "mend"]
    else:
        second = "The town cannot pay for the %s just now." % ("clearing" if road else "mending")
    return fact + "\n" + second if fact != "" else second


## Build a comma-and-grammar-joined list of NPC display names whose
## inside_structure_id matches the given object id. Returns "" when no
## one is inside, "alice" for one, "alice and bob" for two, "alice, bob,
## and carol" for three or more (Oxford comma). Sorted alphabetically
## so the list reads consistently across hovers.
func _format_inside_occupants(object_id: String) -> String:
    if object_id == "" or world == null:
        return ""
    var names: Array = []
    for npc_id in world.placed_npcs:
        var container: Node2D = world.placed_npcs[npc_id]
        if container == null:
            continue
        var inside_id: String = str(container.get_meta("inside_structure_id", ""))
        if inside_id != object_id:
            continue
        var display_name: String = str(container.get_meta("display_name", ""))
        if display_name == "":
            display_name = "(unnamed)"
        names.append(display_name)
    if names.is_empty():
        return ""
    names.sort_custom(func(a, b): return a.to_lower() < b.to_lower())
    if names.size() == 1:
        return names[0]
    if names.size() == 2:
        return names[0] + " and " + names[1]
    var head: Array = names.slice(0, names.size() - 1)
    return ", ".join(head) + ", and " + names[names.size() - 1]

func _hide_tooltip() -> void:
    if _tooltip_panel.visible:
        _tooltip_panel.visible = false
        _hovered_node = null
        # Clear the async berry line too, so it can never linger if some other
        # path reveals the panel without going through _show_tooltip's reset.
        _berry_label.text = ""
        _berry_label.visible = false

## Find the object at a screen position using bounding box hit detection.
## Same logic as editor.gd:_find_object_at.
func _find_object_at(screen_pos: Vector2) -> Node2D:
    return _find_object_at_world(_screen_to_world(screen_pos))

func _find_object_at_world(world_pos: Vector2) -> Node2D:
    var best_node: Node2D = null
    var best_dist: float = INF
    if world.is_dark(world_pos):
        return null # LLM-1693

    # Skip actor containers — they live under World/Objects too (NPCs and
    # PCs share the same parent), but actor_tooltip.gd handles their
    # hover separately with the richer name + role + workplace panel.
    # Without this skip, hovering over an NPC fires both tooltips.
    for child in world.get_node("Objects").get_children():
        if child.get_child_count() == 0:
            continue
        if child.has_meta("npc_id"):
            continue
        # A stall's back layer: the stall's own container answers for it.
        if child.has_meta("back_layer_of"):
            continue
        # A fish school's home, hidden in play (LLM-1269).
        if world.roaming_fish.hides(child):
            continue
        # What lies on a closed road says itself what it is (world.gd ROAD_BLOCKAGE_GROUP).
        if child.is_in_group("road_blockages"):
            continue
        var sprite_node: Node2D = null
        for grandchild in child.get_children():
            if grandchild is Sprite2D or grandchild is AnimatedSprite2D:
                sprite_node = grandchild
                break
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

## Get texture size from either Sprite2D or AnimatedSprite2D.
## NPCs use directional animations (south_idle, north_walk, etc.) and
## never have one literally named "default" — so the prior implementation
## silently returned ZERO for every NPC sprite, fencing them out of the
## hover tooltip. Fall back to the first animation when "default" is
## missing so any animated sprite produces a usable hit-rect.
func _get_sprite_size(sprite_node: Node2D) -> Vector2:
    if sprite_node is Sprite2D:
        var tex = sprite_node.texture
        if tex != null:
            return tex.get_size()
    if sprite_node is AnimatedSprite2D:
        var frames: SpriteFrames = sprite_node.sprite_frames
        if frames == null:
            return Vector2.ZERO
        # SpriteFrames.new() auto-creates an empty "default" animation.
        # Iterate and use the first animation that actually has frames so
        # NPC sprites (whose populated animations are "<direction>_<kind>")
        # produce a usable size instead of ZERO.
        for anim_name in frames.get_animation_names():
            if frames.get_frame_count(anim_name) > 0:
                var tex = frames.get_frame_texture(anim_name, 0)
                if tex != null:
                    return tex.get_size()
    return Vector2.ZERO

func _screen_to_world(screen_pos: Vector2) -> Vector2:
    var viewport: Viewport = get_viewport()
    var canvas_transform: Transform2D = viewport.get_canvas_transform()
    return canvas_transform.affine_inverse() * screen_pos
