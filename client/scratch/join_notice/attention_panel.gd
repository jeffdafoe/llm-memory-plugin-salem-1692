extends "res://scratch/join_notice/mailbox_panel.gd"
## SCRATCH, LLM-1638: what needs the player's attention, one line for each thing, like the
## notifications of a phone (Jeff, 2026-12-29: "when you click on it, you'd get the list of
## things you need to pay attention to ... like \"you need to feed your horse\" and \"you have
## ten mail\""). A press on a line opens the thing itself: the request, the letters, or
## where the horse stands. Each kind has a picture, and the same picture takes its turn
## over the game's name (name_turns.gd). A line is there until the thing is dealt with.

const ICON_SIDE := 40

## {icon, title, line, when}. Made up.
const HORSE := {"icon": "horse", "title": "Your horse needs to be fed", "line": "It stands by the Inn.", "when": "since this morning"}
const MAIL := {"icon": "letter", "title": "You have 10 new letters", "line": "The newest is from the Magistrate.", "when": "yesterday"}


func _back_words() -> String:
    return "Back"


func _fill(chosen: int) -> void:
    if chosen >= 0:
        _build_request(_requests[chosen], true)
        return
    _head("For your attention")
    var list := VBoxContainer.new()
    list.add_theme_constant_override("separation", _px(6))
    _column.add_child(list)
    var request := {"icon": "scroll", "title": JoinLook.sentence(_requests).trim_suffix("."), "line": "Waits for your answer.",
        "when": _requests[0]["waited"] + " ago"}
    for row in [HORSE, request, MAIL]:
        list.add_child(_thing(row))


func _thing(row: Dictionary) -> Button:
    var line := _letter({"title": row["title"], "line": row["line"], "when": row["when"], "state": "new"})
    line.custom_minimum_size.y = maxf(_px(60), _tap())
    var words: Control = line.get_child(0)
    words.offset_left = _px(14 + ICON_SIDE + 12)
    var picture := TextureRect.new()
    var image := Image.load_from_file(ProjectSettings.globalize_path("res://scratch/join_notice/%s.png" % row["icon"]))
    # The files have room round the picture for the glow.
    image = image.get_region(image.get_used_rect())
    image.generate_mipmaps()
    picture.texture = ImageTexture.create_from_image(image)
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    picture.anchor_bottom = 1.0
    picture.offset_left = _px(12)
    picture.offset_right = _px(12 + ICON_SIDE)
    picture.offset_top = _px(8)
    picture.offset_bottom = -_px(8)
    line.add_child(picture)
    return line
