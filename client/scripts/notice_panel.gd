extends "res://scripts/brown_window.gd"

## Notice panel (ZBBS-112) — modal for reading the prose posted on a
## village noticeboard. Shown after the PC walks up to a placement
## tagged `noticeboard_content` whose `content_text` is populated.
##
## Mounted as a CanvasLayer from main.gd. Opens via `show_for_object()`
## with the noticeboard's display name and the cached content fields;
## subscribes to world.object_content_changed so the rendered text
## stays current if the crier rotates the board mid-read.
##
## Its frame is brown_window.gd. main.gd flips camera.modal_open while it's
## visible so a click on the dim backdrop doesn't bleed into the click-to-walk
## handler, and closes it on a subsequent /pc/move.
##
## Runtime dependencies:
##   - parent main.gd that listens to opened/closed for camera modal coord
##   - World node that emits object_content_changed so live edits propagate

const PANEL_WIDTH := 420.0
const PANEL_MIN_HEIGHT := 220.0
const PANEL_MAX_HEIGHT_FRAC := 0.75 # cap at 75% of viewport so very long
                                    # notices stay scrollable without
                                    # filling the screen edge to edge

# Public so main.gd / camera can ask "is the panel up right now?".
var open_for_object_id: String = ""

var posted_label: Label = null
var body_scroll: ScrollContainer = null
var body_label: RichTextLabel = null

# Optional reference so the panel can keep itself in sync as the engine
# broadcasts content edits while the player is reading. Wired by main.gd
# at init via attach_world().
var world: Node2D = null


func _ready() -> void:
    gap = 8
    pads = Vector4(16, 10, 16, 14)
    super()


## Wire the world reference and connect to its content-changed signal.
## main.gd calls this once after the World node is reachable.
func attach_world(world_ref: Node2D) -> void:
    if world == world_ref:
        return
    if world != null and world.has_signal("object_content_changed"):
        if world.object_content_changed.is_connected(_on_world_content_changed):
            world.object_content_changed.disconnect(_on_world_content_changed)
    world = world_ref
    if world != null and world.has_signal("object_content_changed"):
        world.object_content_changed.connect(_on_world_content_changed)


func _build_contents() -> void:
    _head()
    posted_label = Label.new()
    posted_label.add_theme_font_size_override("font_size", _px(13))
    posted_label.add_theme_color_override("font_color", COLOR_DIM)
    _column.add_child(posted_label)

    body_scroll = ScrollContainer.new()
    body_scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
    body_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
    _column.add_child(body_scroll)

    body_label = RichTextLabel.new()
    body_label.bbcode_enabled = false
    body_label.fit_content = true
    body_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    body_label.size_flags_vertical = Control.SIZE_EXPAND_FILL
    body_label.add_theme_font_size_override("normal_font_size", _px(17))
    body_label.add_theme_color_override("default_color", COLOR_TEXT)
    # A drag on the words scrolls them.
    body_label.mouse_filter = Control.MOUSE_FILTER_PASS
    body_scroll.add_child(body_label)
    _fit_with(body_label)


## Open the panel for a placement. content_text and content_posted_at
## may be null when the board has been cleared between hand-off and
## render — render the empty state instead of refusing to open, so the
## walk-up doesn't feel like nothing happened.
func show_for_object(object_id: String, display_name: String, content_text, content_posted_at) -> void:
    if object_id == "":
        return
    open_for_object_id = object_id
    _set_title(display_name)
    _set_content(content_text, content_posted_at)
    _come_up()


## Replace title + body in place. Called from the world subscription so
## a crier flip during reading swaps the text live without forcing the
## reader to dismiss + re-open.
func update_for_object(object_id: String, content_text, content_posted_at) -> void:
    if open_for_object_id == "" or object_id != open_for_object_id:
        return
    _set_content(content_text, content_posted_at)


func close() -> void:
    open_for_object_id = ""
    super()


func _set_title(display_name: String) -> void:
    var t := display_name
    if t == "":
        t = "Noticeboard"
    title_label.text = t


func _set_content(content_text, content_posted_at) -> void:
    var rendered := "" if content_text == null else _render_notices(str(content_text))
    if rendered == "":
        body_label.text = "(The board is bare.)"
        posted_label.text = ""
        return
    body_label.text = rendered
    if content_posted_at != null and str(content_posted_at) != "":
        posted_label.text = "Posted " + _format_posted_at(str(content_posted_at))
    else:
        posted_label.text = ""


## Render the board's stored content for display. Content arrives as N
## newline-separated notice lines (ZBBS-HOME-456: one line per slip the board
## sprite depicts). A single notice renders as plain text; multiple notices
## render as bulleted postings separated by a blank line, so the board reads as
## several pinned slips rather than one run-on paragraph.
func _render_notices(content_text: String) -> String:
    var notices: Array[String] = []
    for ln in content_text.split("\n", false):
        var t: String = ln.strip_edges()
        if t != "":
            notices.append(t)
    if notices.is_empty():
        return ""
    if notices.size() == 1:
        return notices[0]
    var bulleted: Array[String] = []
    for n in notices:
        bulleted.append("• " + n)
    return "\n\n".join(bulleted)


## Light-touch formatter — content_posted_at arrives as RFC3339 from the
## server. Render the date + clock time portion in the player's locale,
## falling back to the raw string on parse failure.
func _format_posted_at(iso: String) -> String:
    # RFC3339 looks like 2026-05-03T17:42:11Z. Drop the fractional second
    # / timezone suffix, then split on T.
    var s := iso
    var z_idx := s.find("Z")
    if z_idx > -1:
        s = s.substr(0, z_idx)
    var plus_idx := s.find("+")
    if plus_idx > -1:
        s = s.substr(0, plus_idx)
    # Trim sub-second precision if present.
    var dot_idx := s.find(".")
    if dot_idx > -1:
        s = s.substr(0, dot_idx)
    var t_idx := s.find("T")
    if t_idx == -1:
        return iso
    var date_part := s.substr(0, t_idx)
    var time_part := s.substr(t_idx + 1, 5) # hh:mm
    if date_part == "" or time_part == "":
        return iso
    return date_part + " " + time_part + " UTC"


func _fit() -> void:
    var room: float = get_viewport().get_visible_rect().size.x - 2.0 * SCREEN_MARGIN
    sheet.custom_minimum_size = Vector2(minf(_px(int(PANEL_WIDTH)), room), PANEL_MIN_HEIGHT)
    super()


## All the notices show, so a short one looks like a small placard; with the sheet
## at PANEL_MAX_HEIGHT_FRAC of the screen they scroll.
func _low_part() -> Control:
    return body_scroll


func _low_part_height() -> float:
    var rest: float = sheet.get_minimum_size().y - body_scroll.get_combined_minimum_size().y
    var most: float = get_viewport().get_visible_rect().size.y * PANEL_MAX_HEIGHT_FRAC - rest
    return minf(body_label.get_combined_minimum_size().y, most)


func _on_world_content_changed(object_id: String, content_text, content_posted_at) -> void:
    update_for_object(object_id, content_text, content_posted_at)
