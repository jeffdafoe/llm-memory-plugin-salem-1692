extends CanvasLayer
## The village's map for its admins (LLM-1615): a sheet of old paper over the game, with
## the picture that the engine draws (GET /api/village/map.png) and what is on it.

const MapView := preload("res://scripts/village_map_view.gd")

const COLOR_PAPER := Color(0.925, 0.863, 0.714)
const COLOR_PAPER_EDGE := Color(0.62, 0.50, 0.32)
const COLOR_TITLE := Color(0.23, 0.165, 0.086)
const COLOR_HINT := Color(0.48, 0.353, 0.196)
const COLOR_LINE := Color(0.36, 0.26, 0.15)
const GAP := 14.0
const PAD := 14
const HEAD := 30

signal opened()
signal closed()
signal place_pressed(world_pos: Vector2)

var backdrop: ColorRect = null
var sheet: PanelContainer = null
var view: Control = null
var title: Label = null


func _ready() -> void:
    layer = 4
    var font: Font = load("res://assets/fonts/IMFellEnglish-Regular.ttf")
    backdrop = ColorRect.new()
    backdrop.color = Color(0, 0, 0, 0.45)
    backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
    add_child(backdrop)

    sheet = PanelContainer.new()
    var paper := StyleBoxFlat.new()
    paper.bg_color = COLOR_PAPER
    paper.border_color = COLOR_PAPER_EDGE
    paper.set_border_width_all(2)
    paper.set_content_margin_all(PAD)
    paper.content_margin_top = 6
    paper.shadow_color = Color(0, 0, 0, 0.5)
    paper.shadow_size = 14
    sheet.add_theme_stylebox_override("panel", paper)
    add_child(sheet)
    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", 4)
    sheet.add_child(column)
    title = Label.new()
    title.text = "A Map of the Village"
    title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    title.custom_minimum_size.y = HEAD
    title.add_theme_font_override("font", load("res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf"))
    title.add_theme_font_size_override("font_size", OrientationGuard.text_size(22))
    title.add_theme_color_override("font_color", COLOR_TITLE)
    column.add_child(title)
    var line := PanelContainer.new()
    var rule := StyleBoxFlat.new()
    rule.bg_color = Color(0, 0, 0, 0)
    rule.border_color = COLOR_LINE
    rule.set_border_width_all(1)
    rule.set_content_margin_all(1)
    line.add_theme_stylebox_override("panel", rule)
    line.size_flags_vertical = Control.SIZE_EXPAND_FILL
    column.add_child(line)
    view = MapView.new()
    view.name_font = font
    view.note_font = font
    view.place_pressed.connect(func(at: Vector2): place_pressed.emit(at))
    line.add_child(view)


func lay_out(land: Vector2, screen: Vector2, top: float) -> void:
    var free := Vector2(screen.x - 2 * GAP, screen.y - top - 2 * GAP)
    var around := Vector2(2 * PAD + 4, HEAD + PAD + 6 + 4 + 4)
    var tile := minf((free.x - around.x) / land.x, (free.y - around.y) / land.y)
    var box := (land * tile + around).floor()
    sheet.size = box
    sheet.position = Vector2((screen.x - box.x) / 2.0, top + GAP + (free.y - box.y) / 2.0).round()
