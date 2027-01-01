extends "res://scripts/parchment_window.gd"
## The page of parchment that says how the chymist's tray is played (LLM-1702).
## tray_panel.gd opens it, by itself the first time and from its button after that.

const Tray := preload("res://scripts/tray.gd")
const Board := preload("res://scripts/tray_board.gd")

const SIDE := 40
## Less than on other parchments, as on the page of the night watch: there is much on it.
const TOUCH_TEXT := 1.25

## The pictures at the left of a line, and the line. A picture is a tile, or "pot".
const LINES := [
    [["dark", "bright"], "You get one tile at a time. Lay it on an empty square beside another tile. The square gets bright, and it stays bright."],
    [[0, 12], "It must match every tile that it touches: the same colour or the same sign. A pale dot shows each square where it fits."],
    [["pot"], "If it fits nowhere, throw it into the crucible. That holds three. Each tile you lay cools it by one, and a fourth cracks it."],
    [[1, 19], "When a whole row or column is full, its tiles go away and make room."],
    [[Tray.BLANK, Tray.SKULL], "The grey tile fits beside anything. With the skull you take away any one tile."],
]

var intro_label: Label = null
var begin_button: Button = null
## The pictures and what each shows. They get their textures when the art is there.
var _pictures := {}


func _ready() -> void:
    pads = Vector4(44, 30, 44, 36)
    super()
    # Over the panel, whose child it is.
    layer = 5


func _build_contents() -> void:
    _column.add_theme_constant_override("separation", _px(8))
    title_label = _centred("The Chymist's Tray", TITLE, COLOR_INK, _caps)
    _column.add_child(title_label)
    _column.add_child(_ornament())
    intro_label = _centred("An old tray, black with soot. Make all of it bright.", 19, COLOR_INK, _italic)
    _column.add_child(intro_label)
    for line: Array in LINES:
        _column.add_child(_line_of(line[0], line[1]))
    begin_button = _button(close, "Play")
    begin_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    _column.add_child(begin_button)
    for words: Control in [title_label, intro_label]:
        _fit_with(words)


func _line_of(shows: Array, text: String) -> Control:
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", _px(14))
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var pair := HBoxContainer.new()
    pair.add_theme_constant_override("separation", 2)
    pair.alignment = BoxContainer.ALIGNMENT_CENTER
    pair.custom_minimum_size.x = _px(SIDE) * 2 + 2
    pair.mouse_filter = Control.MOUSE_FILTER_IGNORE
    for what: Variant in shows:
        var picture := TextureRect.new()
        picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
        picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
        picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
        picture.custom_minimum_size = Vector2.ONE * _px(SIDE)
        picture.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
        _pictures[picture] = what
        pair.add_child(picture)
    row.add_child(pair)
    var words := _wrapped(_label(text, 17, COLOR_INK))
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    row.add_child(words)
    _fit_with(words)
    return row


## Not away by a press beside it: under a finger the same touch would then lay a tile.
func _pressed_beside() -> void:
    pass


func _px(design: int) -> int:
    return OrientationGuard.text_size(design, TOUCH_TEXT)


func open() -> void:
    for picture: TextureRect in _pictures:
        picture.texture = _look(_pictures[picture])
    _come_up()
    _fit()


func forget_art() -> void:
    for picture: TextureRect in _pictures:
        picture.texture = null


static func _look(what: Variant) -> Texture2D:
    if what is int:
        return Board.picture(what)
    if what == "pot":
        return Board.crucible(2)
    var square := AtlasTexture.new()
    square.atlas = Board.art("plate-" + what)
    square.region = Rect2(480, 360, 120, 120)
    return square
