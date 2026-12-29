extends Node2D
## SCRATCH, LLM-1638: the game's name in the top bar and small pictures take turns there,
## in sequence: the name, the first picture, the next one, and the name again. New mail is
## the first of these pictures (Jeff, 2026-12-29: "lets do 2, because we can also cycle
## other icons there later, in sequence"). Each picture has the candle glow of the pointer
## (scripts/pointer.gd). With no picture the name stands still.

## How long each one has, in seconds, the change included.
const SLOT := 1.44
## The change from one to the next, as a share of a slot.
const CHANGE := 0.3
## A picture grows from the first of these to the second as it comes.
const SMALL := 0.85
const LARGE := 1.10
## The picture's long side in its file, and its share of the bar's height.
const ART_LONG := 192.0
const SHARE := 1.05

var icons: Array[Node2D] = []
var running := true
var _name: Label = null
var _size := 1.0
var _time := 0.0


static func over(name_label: Label, bar_height: float, pictures: Array) -> Node2D:
    var turns: Node2D = load("res://scratch/join_notice/name_turns.gd").new()
    turns._name = name_label
    turns._size = bar_height * SHARE / ART_LONG
    turns.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    for art in pictures:
        turns._add(art)
    name_label.add_child(turns)
    # The name's own colour fades and not its children: self_modulate.
    turns.position = name_label.size * 0.5
    name_label.resized.connect(func(): turns.position = name_label.size * 0.5)
    turns.pose(0.0)
    return turns


func _picture(path: String) -> Texture2D:
    var image := Image.load_from_file(ProjectSettings.globalize_path(path))
    image.generate_mipmaps()
    return ImageTexture.create_from_image(image)


func _add(art: String) -> void:
    var icon := Node2D.new()
    var glow := Sprite2D.new()
    glow.texture = _picture("res://scratch/join_notice/%s-glow.png" % art)
    var light := CanvasItemMaterial.new()
    light.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
    glow.material = light
    icon.add_child(glow)
    var picture := Sprite2D.new()
    picture.texture = _picture("res://scratch/join_notice/%s.png" % art)
    icon.add_child(picture)
    add_child(icon)
    icons.append(icon)


## One whole round, in seconds.
func round_seconds() -> float:
    return SLOT * (icons.size() + 1)


## t seconds into a round. The name comes first.
func pose(t: float) -> void:
    if icons.is_empty():
        _name.self_modulate.a = 1.0
        return
    _name.self_modulate.a = _shown(0, t)
    for i in icons.size():
        var there := _shown(i + 1, t)
        icons[i].visible = there > 0.0
        icons[i].modulate.a = there
        icons[i].scale = Vector2.ONE * _size * lerpf(SMALL, LARGE, there)


## How much of number `which` is there: 1 in the middle of its turn, 0 in the others'.
func _shown(which: int, t: float) -> float:
    var count := icons.size() + 1
    var away := absf(fposmod(t / SLOT, count) - (which + 0.5))
    away = minf(away, count - away)
    return 1.0 - smoothstep(0.5 - CHANGE / 2.0, 0.5 + CHANGE / 2.0, away)


func _process(delta: float) -> void:
    if running:
        _time += delta
        pose(_time)
