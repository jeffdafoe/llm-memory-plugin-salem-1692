extends "res://scripts/parchment_window.gd"
## The page of parchment at the start of the night watch (LLM-1622): who comes, and what the
## player can do about it. night_watch_panel.gd opens it, once for each player who comes to
## the page, and gives it the pictures of its own bars, so they are those of the season.

const WORDS := {
    "fence": "They walk around what you build: make the way long. Fences join up: slide to lay a whole row. Crows fly over.",
    "apples": "The boy throws them apples, and smoke slows them down. The dog runs after whoever is nearest to the corn, the duck after the biggest.",
    "acorn": "An animal that goes home drops acorns, and Moses gives you some after each wave. Acorns pay for all you build.",
    "corn": "An animal that gets to the corn eats some of it. When all of it is gone, the watch is lost.",
}
const SIDE := 52
## Less than on other parchments, as in the panel: a tablet held sideways is low.
const TOUCH_TEXT := 1.25

var intro_label: Label = null
var begin_button: Button = null
var pictures := {}


func _ready() -> void:
    pads = Vector4(44, 30, 44, 36)
    super()
    # Over the panel. Of two on one layer the one with the higher place under its own parent
    # is drawn on top, and this one is a child of the panel.
    layer = 5


func _build_contents() -> void:
    _column.add_theme_constant_override("separation", _px(8))
    title_label = _centred("The Night Watch", TITLE, COLOR_INK, _caps)
    _column.add_child(title_label)
    _column.add_child(_ornament())
    intro_label = _centred("The animals of the woods have smelled Moses's corn, and they are coming for it.", 19, COLOR_INK, _italic)
    _column.add_child(intro_label)
    for kind: String in WORDS:
        _column.add_child(_row(kind))
    foot_label = _centred("No animal comes to harm. They only change their minds.", 16, COLOR_FADED, _italic)
    _column.add_child(foot_label)
    begin_button = _button(close, "Begin")
    begin_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    _column.add_child(begin_button)
    for words: Control in [title_label, intro_label, foot_label]:
        _fit_with(words)


func _row(kind: String) -> Control:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", _px(14))
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var picture := TextureRect.new()
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    picture.custom_minimum_size = Vector2.ONE * _px(SIDE)
    picture.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    pictures[kind] = picture
    row.add_child(picture)
    var words := _wrapped(_label(WORDS[kind], 17, COLOR_INK))
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    row.add_child(words)
    _fit_with(words)
    return row


## Not away by a press beside it, as other windows are: under a finger the same touch then
## pressed what lay under the page, and that began the watch.
func _pressed_beside() -> void:
    pass


func _px(design: int) -> int:
    return OrientationGuard.text_size(design, TOUCH_TEXT)


## looks: the texture for each kind of WORDS.
func open(looks: Dictionary) -> void:
    for kind: String in pictures:
        pictures[kind].texture = looks[kind]
    _come_up()
    _fit()
