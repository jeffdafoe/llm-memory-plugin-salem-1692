extends CanvasLayer

## A thing looked at closely (LLM-1563): one large picture in a framed window over
## the dimmed village, with the words on it. Any placed object can have one: the
## engine gives the text and the picture's name (GET pc/look), this draws them, and
## nothing here knows what a gravestone is. A new kind of thing needs a picture in
## assets/looks/ and its entry in looks.json there: where the words go (`area`, as
## shares of the picture) and how far they lean with it (`tilt`, in degrees).
##
## The words are drawn here, so a text can change without new art. A text is plain
## lines: "# " before a line makes it large, for a name; "_" before it makes it
## slanted; an empty line is a gap; letters between "~" are worn almost away.
##
## A picture whose entry says `words: painted` is a board (LLM-1628): its words are
## one sentence in dark paint by an unskilled hand, without marks, broken into lines
## here, as large as the board allows. They can change while somebody reads (change_words).
##
## A press beside the window, or Escape, closes it.

const PICTURES := "res://assets/looks/"
const FONT_PATH := "res://assets/fonts/IMFellEnglish-Regular.ttf"
const ITALIC_PATH := "res://assets/fonts/IMFellEnglish-Italic.ttf"
const CAPS_PATH := "res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf"

## Village left showing around the window, so that it reads as a popup. What is
## around the thing in the window is the picture's own.
const SCREEN_MARGIN := 26.0
const FADE_SEC := 0.3
const WORDS_FADE_SEC := 0.8
## Sizes as shares of the plain line's, and the share of a line's size it takes
## up the page.
const LARGE := 1.42
const SLANTED := 1.0
const LINE := 1.26
const GAP := 0.55
## The pictures are painted for a window this tall, in their own px. A lower one
## makes a lower window, so that a child's stone stays smaller than a man's.
const PICTURE_TALL := 1080.0
## The plain line at its largest, in the picture's px: a short text must not shout.
const SIZE_MAX := 57.0
## The same for painted words, which are read from the road.
const PAINT_SIZE_MAX := 92.0
## How small they may get, as a share, to stand in fewer lines.
const FEWER_LINES := 0.78
const PAINT := Color(0.055, 0.04, 0.03)
## Six villages with the longest names that the engine takes are above it on a phone.
const SIZE_LEAST := 1.0
## How much of a worn letter is left.
const WORN := 0.3

signal opened()
signal closed()

## The window's shadow, under it.
var back: Panel = null
var frame: Panel = null
## The window's border, over the picture.
var edge: Panel = null
var picture: TextureRect = null
var words: Control = null
var _root: Control = null
var _fonts: Dictionary = {}
var _lines: Array = []
## Where the words go on the picture, as shares of its width and height.
var _area := Rect2(0.15, 0.3, 0.7, 0.6)
var _tilt := 0.0
var _painted := false
## The painted sentence; _fit breaks it into _lines.
var _sentence := ""
var _unit := 20.0
var _tween: Tween = null
var _words_tween: Tween = null
## Escape went down on the window and is not up yet.
var _escape_held := false

## looks.json, read once.
static var _pictures: Dictionary = {}


func _ready() -> void:
    layer = 4
    # Fell type is a thin face; a chisel cuts wider.
    var faces := {"plain": FONT_PATH, "slanted": ITALIC_PATH, "large": CAPS_PATH}
    for kind in faces:
        var cut := FontVariation.new()
        cut.base_font = load(faces[kind])
        cut.variation_embolden = 0.55
        _fonts[kind] = cut
    _root = Control.new()
    _root.set_anchors_preset(Control.PRESET_FULL_RECT)
    _root.mouse_filter = Control.MOUSE_FILTER_STOP
    _root.gui_input.connect(_on_press)
    add_child(_root)
    var dim := ColorRect.new()
    dim.color = Color(0.02, 0.03, 0.04, 0.45)
    dim.set_anchors_preset(Control.PRESET_FULL_RECT)
    dim.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(dim)
    var look: StyleBoxFlat = PeriodTheme.build(_fonts["plain"], 16).get_stylebox("panel", "PanelContainer")
    back = Panel.new()
    back.add_theme_stylebox_override("panel", look)
    back.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(back)
    frame = Panel.new()
    # Without the shadow, which the clipping would cut to a pale line.
    var inside: StyleBoxFlat = look.duplicate()
    inside.shadow_size = 0
    inside.bg_color.a = 1.0
    frame.add_theme_stylebox_override("panel", inside)
    frame.mouse_filter = Control.MOUSE_FILTER_STOP
    # The picture goes to the window's edge, cut to its round corners.
    frame.clip_children = CanvasItem.CLIP_CHILDREN_AND_DRAW
    _root.add_child(frame)
    picture = TextureRect.new()
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    frame.add_child(picture)
    words = Control.new()
    words.set_anchors_preset(Control.PRESET_FULL_RECT)
    words.mouse_filter = Control.MOUSE_FILTER_IGNORE
    words.draw.connect(_draw_words)
    picture.add_child(words)
    edge = Panel.new()
    var line := StyleBoxFlat.new()
    line.draw_center = false
    line.border_color = PeriodTheme.COLOR_BORDER
    line.set_border_width_all(2)
    line.set_corner_radius_all(10)
    edge.add_theme_stylebox_override("panel", line)
    edge.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _root.add_child(edge)
    visible = false
    get_viewport().size_changed.connect(_fit)


## Show the picture of this name with this text on it. False, and nothing shows,
## when the client has no such picture (an older client, a wrong name).
func open_look(name_of_picture: String, text: String) -> bool:
    if _pictures.is_empty():
        var parsed = JSON.parse_string(FileAccess.get_file_as_string(PICTURES + "looks.json"))
        _pictures = parsed if parsed is Dictionary else {}
    var place = _pictures.get(name_of_picture)
    var path := PICTURES + name_of_picture + ".webp"
    if not place is Dictionary or not ResourceLoader.exists(path):
        push_warning("no picture to look at: " + name_of_picture)
        return false
    var at: Array = place["area"]
    open(load(path), text, Rect2(at[0], at[1], at[2], at[3]), float(place.get("tilt", 0.0)), place.get("words", "") == "painted")
    return true


## area: where the words go, as shares of the picture. tilt: how far the words
## lean with the thing, in degrees. painted: the text is a board's sentence.
func open(texture: Texture2D, text: String, area: Rect2, tilt := 0.0, painted := false) -> void:
    picture.texture = texture
    _painted = painted
    _set_text(text)
    _area = area
    _tilt = tilt
    if _words_tween != null:
        _words_tween.kill()
    words.modulate.a = 1.0
    visible = true
    _fit()
    if _tween != null:
        _tween.kill()
    _root.modulate.a = 0.0
    _tween = create_tween()
    _tween.tween_property(_root, "modulate:a", 1.0, FADE_SEC)
    opened.emit()


## The words of the open window are others now: the new ones come up in their place.
func change_words(text: String) -> void:
    if not visible or (_painted and text == _sentence):
        return
    _set_text(text)
    _fit()
    if _words_tween != null:
        _words_tween.kill()
    words.modulate.a = 0.0
    _words_tween = create_tween()
    _words_tween.tween_property(words, "modulate:a", 1.0, WORDS_FADE_SEC)


func _set_text(text: String) -> void:
    _sentence = text if _painted else ""
    _lines = [] if _painted else lines_of(text)


func close() -> void:
    if not visible:
        return
    visible = false
    # Not kept in memory for the rest of the game.
    picture.texture = null
    closed.emit()


func is_open() -> bool:
    return visible


## A press beside the window puts it away; on it, nothing.
func _on_press(event: InputEvent) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        close()


## _input, not _unhandled_input: a stall's window under it closes on Escape too.
func _input(event: InputEvent) -> void:
    if not event is InputEventKey or event.keycode != KEY_ESCAPE:
        return
    if event.pressed and not event.echo:
        _escape_held = visible
    # The rest of a press that began here stays here, though it closed the window.
    if not visible and not _escape_held:
        return
    get_viewport().set_input_as_handled()
    if not event.pressed:
        _escape_held = false
    elif not event.echo:
        close()


## The text as lines of {kind, letters: [[letter, worn], ...]}.
static func lines_of(text: String) -> Array:
    var out: Array = []
    for raw in text.split("\n"):
        var line: String = raw.strip_edges()
        var kind := "plain"
        if line.begins_with("# "):
            kind = "large"
            line = line.substr(2)
        elif line.begins_with("_"):
            kind = "slanted"
            line = line.substr(1).trim_suffix("_")
        elif line == "":
            kind = "gap"
        var letters: Array = []
        var worn := false
        for letter in line:
            if letter == "~":
                worn = not worn
            else:
                letters.append([letter, worn])
        out.append({"kind": kind, "letters": letters})
    return out


static func _share(kind: String) -> float:
    return {"large": LARGE, "slanted": SLANTED, "gap": GAP}.get(kind, 1.0)


func _line_width(line: Dictionary, unit: float) -> float:
    if line["kind"] == "gap":
        return 0.0
    var size := roundi(unit * _share(line["kind"]))
    var text := ""
    for letter in line["letters"]:
        text += letter[0]
    return _fonts[line["kind"]].get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, size).x \
        + line["letters"].size() * _spacing(size)


## Cut letters stand a little apart.
static func _spacing(size: int) -> float:
    return size * 0.035


func _fit() -> void:
    if picture == null or picture.texture == null or not visible:
        return
    var screen := _root.get_viewport_rect().size
    var room := screen - Vector2.ONE * SCREEN_MARGIN * 2.0
    # Under the top bar, not over it.
    var top := OrientationGuard.top_bar_height()
    room.y -= top
    var art := picture.texture.get_size()
    var k := minf(room.x / art.x, room.y / maxf(art.y, PICTURE_TALL))
    picture.size = art * k
    picture.position = ((screen + Vector2(0.0, top) - picture.size) / 2.0).round()
    frame.position = picture.position
    frame.size = picture.size
    for under_or_over in [back, edge]:
        under_or_over.position = frame.position
        under_or_over.size = frame.size
    words.pivot_offset = _area.get_center() * picture.size
    words.rotation_degrees = _tilt
    picture.position = Vector2.ZERO
    var box := _area.size * picture.size
    if _painted:
        _break_sentence(box, PAINT_SIZE_MAX * k)
        words.queue_redraw()
        return
    var tall := 0.0
    for line in _lines:
        tall += _share(line["kind"]) * LINE
    _unit = minf(SIZE_MAX * k, box.y / maxf(tall, 0.01))
    # Letters are drawn at whole sizes, so a line's width does not follow the unit
    # exactly: come down to it.
    var widest := func() -> float:
        return _lines.map(func(line): return _line_width(line, _unit)).max()
    if widest.call() > box.x:
        _unit *= box.x / widest.call()
    while _unit > 4.0 and widest.call() > box.x:
        _unit *= 0.98
    words.queue_redraw()


## The painted sentence, as large as it fits the box, broken into lines of like
## length. Fewer lines are worth letters that are a little smaller: a short name
## stands in one.
func _break_sentence(box: Vector2, largest: float) -> void:
    var best := _size_in_lines(_sentence.length(), box, largest)
    var count := 1
    _unit = _size_in_lines(count, box, best)
    while _unit < best * FEWER_LINES:
        count += 1
        _unit = _size_in_lines(count, box, best)
    var narrow := 0.0
    var wide := box.x
    for i in 8:
        var middle := (narrow + wide) / 2.0
        if _broken(middle, _unit).size() > count:
            narrow = middle
        else:
            wide = middle
    _lines = _broken(wide, _unit)


## The largest size, from this one down, at which the sentence fits the box in no
## more lines than these.
func _size_in_lines(most: int, box: Vector2, unit: float) -> float:
    while unit > SIZE_LEAST:
        var lines := _broken(box.x, unit)
        if lines.size() <= most and lines.size() * LINE * unit <= box.y \
                and lines.all(func(line): return _line_width(line, unit) <= box.x):
            break
        unit *= 0.96
    return unit


## The sentence in lines no wider than this, but for a word that is wider by itself.
func _broken(width: float, unit: float) -> Array:
    var out: Array = []
    for word in _sentence.split(" ", false):
        var letters: Array = Array(word.split("")).map(func(l): return [l, false])
        if not out.is_empty():
            var longer := {"kind": "plain", "letters": out[-1]["letters"] + [[" ", false]] + letters}
            if _line_width(longer, unit) <= width:
                out[-1] = longer
                continue
        out.append({"kind": "plain", "letters": letters})
    return out


## Letters cut into the stone: the light comes from the upper left, so the far
## wall of each cut, below and to the right, catches it, and the near wall is in
## shade. The cut itself lets the stone show through.
func _draw_words() -> void:
    var box := Rect2(_area.position * picture.size, _area.size * picture.size)
    var tall := 0.0
    for line in _lines:
        tall += _share(line["kind"]) * LINE * _unit
    var y := box.position.y + (box.size.y - tall) / 2.0
    var jitter := RandomNumberGenerator.new()
    jitter.seed = 1692
    for line in _lines:
        var step := _share(line["kind"]) * LINE * _unit
        if line["kind"] != "gap":
            var font: Font = _fonts[line["kind"]]
            var size := roundi(_unit * _share(line["kind"]))
            var edge := maxf(1.0, size * 0.045)
            var x := box.get_center().x - _line_width(line, _unit) / 2.0
            for letter in line["letters"]:
                var left := WORN if letter[1] else 1.0
                var at := Vector2(x, y + step * 0.78 + jitter.randf_range(-0.012, 0.012) * size)
                x += font.get_string_size(letter[0], HORIZONTAL_ALIGNMENT_LEFT, -1, size).x + _spacing(size)
                if _painted:
                    # No two letters alike: each a little turned, larger or smaller, and
                    # off the line. The light catches the lower edge of the paint.
                    var turned := Transform2D(jitter.randf_range(-0.055, 0.055),
                        Vector2(jitter.randf_range(0.94, 1.05), jitter.randf_range(0.93, 1.09)),
                        jitter.randf_range(-0.04, 0.04), at + Vector2(0.0, jitter.randf_range(-0.03, 0.03) * size))
                    words.draw_set_transform_matrix(turned)
                    words.draw_char(font, Vector2(edge, edge) * 0.7, letter[0], size, Color(0.85, 0.80, 0.70, 0.22))
                    words.draw_char(font, Vector2(-edge, 0.0) * 0.35, letter[0], size, Color(PAINT, 0.5))
                    words.draw_char(font, Vector2.ZERO, letter[0], size, Color(PAINT, jitter.randf_range(0.86, 0.98)))
                    words.draw_set_transform_matrix(Transform2D.IDENTITY)
                    continue
                words.draw_char(font, at + Vector2(edge, edge), letter[0], size, Color(0.80, 0.85, 0.87, 0.55 * left))
                words.draw_char(font, at - Vector2(edge, edge) * 0.4, letter[0], size, Color(0.02, 0.03, 0.04, 0.5 * left))
                words.draw_char(font, at, letter[0], size, Color(0.05, 0.065, 0.08, 0.88 * left))
        y += step
