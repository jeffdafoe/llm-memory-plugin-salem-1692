extends "res://scripts/brown_window.gd"
## The window of the chymist's tray (LLM-1702): the tray itself (tray_board.gd), the next
## tile, the crucible and the few buttons. The rules are tray.gd.
##
##   subgame_window.bring("tray", "The Chymist's Tray", tray_layer.open)
## or, when it lies on somebody's table, open_with.
##
## Only a player to whom the engine opens it hears of it (the setting test_games, entry
## "tray:<login name>"); main.gd shows the line in the menu then.
##
## The tray is kept on the device for each login name, after every move, so a player can go
## away at any time and find it as it was. How each tray ended is reported (ClientEvents,
## "tray_game"): that says which one is too hard or too easy.

const Tray := preload("res://scripts/tray.gd")
const Board := preload("res://scripts/tray_board.gd")
const PageScript := preload("res://scripts/tray_page.gd")

const SIDE_WIDTH := 272
const LARGEST := 84.0
const SMALLEST := 24.0
const POT_SIDE := 92

const WHY := {
    Tray.Why.TAKEN: "A tile lies there already.",
    Tray.Why.EMPTY: "The skull needs a tile to take away.",
    Tray.Why.ALONE: "It must lie beside another tile.",
    Tray.Why.CLASH: "It does not match the marked tile: neither the colour nor the sign.",
}
const SAY_FIRST := "Lay it beside another tile. It must share its colour or its sign with every tile it touches."
const SAY_USUAL := "If it fits nowhere, throw it into the crucible."
const SAY_BLANK := "Plain lead. It fits beside anything."
const SAY_SKULL := "Tap a tile on the tray to remove it. Its square stays bright."
const SAY_FULL := "The crucible is full. One more tile will crack it."
const SAY_LINE := "A full line goes away. The squares stay bright."
## So many tiles into a tray the first hint is still there.
const FIRST_TILES := 4

## Given while the tray lies on somebody's table (LLM-1702): tell.call(moment, begun, answered)
## says what happened at it, and answered.call(line) gives what he says to it. See main.gd.
var tell := Callable()

## A test sets it.
var kept_at := "user://tray.cfg"

var board: Board = null
var left_label: Label = null
var next_picture: TextureRect = null
var melt_button: Button = null
var pot_picture: TextureRect = null
var say_label: Label = null
var level_buttons: Array[Button] = []
var again_button: Button = null
var help_button: Button = null
var hint_box: CheckBox = null
var end_card: PanelContainer = null
var end_title: Label = null
var end_text: Label = null
## What is said to a finished tray, on the same card.
var end_tale: Label = null
var end_button: Button = null
var page: CanvasLayer = null

## The board and, beside or under it, the rest.
var _halves: BoxContainer = null
var _side: VBoxContainer = null
## The next tile and the crucible; upright, the words are beside them, else under them.
var _hand: HBoxContainer = null
var _say_room: Control = null
## Whose tray this is: the login name.
var _whose := ""
var _told := false
var _seconds := 0.0


func _ready() -> void:
    pads = Vector4(16, 12, 16, 14)
    super()
    page = CanvasLayer.new()
    page.set_script(PageScript)
    add_child(page)
    set_process(false)


func _build_contents() -> void:
    _head()
    title_label.text = "The chymist's tray"
    _halves = BoxContainer.new()
    _halves.add_theme_constant_override("separation", _px(14))
    _column.add_child(_halves)
    board = Board.new()
    board.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    board.pressed.connect(_on_square)
    _halves.add_child(board)
    _build_end()
    _side = VBoxContainer.new()
    _side.add_theme_constant_override("separation", _px(8))
    _halves.add_child(_side)

    left_label = _caption("")
    left_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
    left_label.add_theme_font_size_override("font_size", _px(17))
    left_label.add_theme_color_override("font_color", COLOR_TITLE)
    _side.add_child(left_label)
    _hand = HBoxContainer.new()
    _hand.add_theme_constant_override("separation", _px(16))
    _side.add_child(_hand)
    var beside := VBoxContainer.new()
    beside.alignment = BoxContainer.ALIGNMENT_CENTER
    _hand.add_child(beside)
    next_picture = _picture(70, 70)
    beside.add_child(next_picture)
    beside.add_child(_caption("Next tile"))
    melt_button = PeriodTheme.button("", _px(15))
    melt_button.tooltip_text = "Throw the tile into the crucible"
    melt_button.pressed.connect(_on_melt)
    _hand.add_child(melt_button)
    var inner := VBoxContainer.new()
    inner.alignment = BoxContainer.ALIGNMENT_CENTER
    inner.set_anchors_preset(Control.PRESET_FULL_RECT)
    inner.mouse_filter = Control.MOUSE_FILTER_IGNORE
    melt_button.add_child(inner)
    pot_picture = _picture(POT_SIDE, POT_SIDE - 14)
    inner.add_child(pot_picture)
    inner.add_child(_caption("Throw it in"))
    melt_button.custom_minimum_size = Vector2(_px(POT_SIDE + 24), _px(POT_SIDE + 24))

    # Room for the longest words, whatever they are now: wrapped words have a height only
    # when their width is known, and the squares get what the rest leaves.
    _say_room = Control.new()
    _say_room.custom_minimum_size.y = _px(92)
    _say_room.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _say_room.mouse_filter = Control.MOUSE_FILTER_IGNORE
    say_label = _words("", 16, COLOR_TEXT, 0.0)
    say_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
    say_label.set_anchors_preset(Control.PRESET_FULL_RECT)
    _say_room.add_child(say_label)
    _side.add_child(_say_room)

    var levels := HBoxContainer.new()
    levels.add_theme_constant_override("separation", 4)
    var group := ButtonGroup.new()
    for i in Tray.TRAYS.size():
        var button := PeriodTheme.button(str(i + 1), _px(16))
        button.tooltip_text = "Tray %d" % (i + 1)
        button.toggle_mode = true
        button.button_group = group
        for look in ["pressed", "hover_pressed"]:
            button.add_theme_stylebox_override(look, PeriodTheme.box(Color(0.48, 0.33, 0.15), Color(0.78, 0.60, 0.33)))
        button.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        button.pressed.connect(_on_level.bind(i + 1))
        level_buttons.append(button)
        levels.add_child(button)
    _side.add_child(levels)
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 8)
    again_button = PeriodTheme.button("Start again", _px(16))
    again_button.pressed.connect(func() -> void: _on_level(board.tray.level))
    help_button = PeriodTheme.button("How to play", _px(16))
    help_button.pressed.connect(func() -> void: page.open())
    for button: Button in [again_button, help_button]:
        button.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        row.add_child(button)
    _side.add_child(row)
    hint_box = CheckBox.new()
    hint_box.text = "Show where it fits"
    hint_box.focus_mode = Control.FOCUS_NONE
    hint_box.custom_minimum_size.y = PeriodTheme.TAP_H
    hint_box.add_theme_font_size_override("font_size", _px(16))
    hint_box.toggled.connect(_on_hints)
    _side.add_child(hint_box)


func _picture(wide: int, high: int) -> TextureRect:
    var picture := TextureRect.new()
    picture.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    picture.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    picture.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    picture.custom_minimum_size = Vector2(_px(wide), _px(high))
    picture.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    picture.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return picture


func _caption(words: String) -> Label:
    var label := Label.new()
    label.text = words
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    label.add_theme_font_size_override("font_size", _px(15))
    return label


## What a tray that is over says, on the tray.
func _build_end() -> void:
    var over := CenterContainer.new()
    over.set_anchors_preset(Control.PRESET_FULL_RECT)
    over.mouse_filter = Control.MOUSE_FILTER_IGNORE
    board.add_child(over)
    end_card = PanelContainer.new()
    over.add_child(end_card)
    var lines := VBoxContainer.new()
    lines.add_theme_constant_override("separation", _px(8))
    end_card.add_child(lines)
    end_title = _words("", 22, COLOR_TITLE, 220.0)
    lines.add_child(end_title)
    end_text = _words("", 16, COLOR_TEXT, 220.0)
    lines.add_child(end_text)
    end_tale = _words("", 17, COLOR_TITLE, 260.0)
    end_tale.visible = false
    lines.add_child(end_tale)
    end_button = _button(_on_end, "", true)
    end_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    lines.add_child(end_button)
    end_card.visible = false


# --- open and close ---


## On somebody's table. He may have something to say to it.
func open_with(whom: Callable) -> void:
    if visible:
        return
    open()
    tell = whom
    var used := board.tray.used
    _tell("sat", func(line: String) -> void:
        # Not over what the next move says.
        if board.tray != null and board.tray.used == used:
            say_label.text = line)


func open() -> void:
    if visible:
        return
    tell = Callable()
    if board.tray == null or _whose != Auth.username:
        _take_up()
    _dress()
    _show_all()
    _come_up()
    set_process(true)
    if not _told:
        _told = true
        _keep()
        page.open()


func close() -> void:
    if not visible:
        return
    page.close()
    set_process(false)
    _keep()
    if board.tray.state == Tray.State.ON:
        _tell("rose", func(_line: String) -> void: pass)
    # What a tray that is over said has been read.
    if board.tray.state != Tray.State.ON:
        _start(board.tray.level)
    super()
    _undress()


## Logged out: the next one to play is perhaps somebody else.
func reset() -> void:
    super()
    board.tray = null
    _whose = ""


## A slip beside the window must not put the game away.
func _pressed_beside() -> void:
    pass


func _process(delta: float) -> void:
    # A tab that was away for an hour was not played for an hour.
    if not page.visible:
        _seconds += minf(delta, 1.0)


## The art is large, so it is only there while the game is open.
func _dress() -> void:
    var wood := StyleBoxTexture.new()
    wood.texture = Board.art("table")
    wood.content_margin_left = pads.x
    wood.content_margin_top = pads.y
    wood.content_margin_right = pads.z
    wood.content_margin_bottom = pads.w
    sheet.add_theme_stylebox_override("panel", wood)


func _undress() -> void:
    sheet.remove_theme_stylebox_override("panel")
    next_picture.texture = null
    pot_picture.texture = null
    page.forget_art()
    Board.forget_art()


# --- what the player does ---


func _on_square(cell: int) -> void:
    var tray := board.tray
    if tray.state != Tray.State.ON:
        return
    var why := tray.why(cell)
    if why != Tray.Why.OK:
        var marked: Array[int] = [cell]
        if why == Tray.Why.CLASH:
            marked = tray.clashes(cell)
        board.refuse(marked)
        say_label.text = WHY[why]
        Sound.play("hammer_miss", -10.0)
        return
    var done := tray.lay(cell)
    board.laid(cell, done)
    Sound.play("coins" if not done.cleared.is_empty() else "windlass_click")
    _after_move(SAY_LINE if not done.cleared.is_empty() else "")


func _on_melt() -> void:
    var tray := board.tray
    if tray.state != Tray.State.ON:
        return
    tray.melt()
    Sound.play("board_split" if tray.state == Tray.State.CRACKED else "quench")
    _after_move("")


func _after_move(news: String) -> void:
    if board.tray.state != Tray.State.ON:
        var won := board.tray.state == Tray.State.WON
        _report("won" if won else "cracked")
        var over := board.tray
        _tell("done" if won else "cracked", func(line: String) -> void:
            # The player may have gone on already.
            if board.tray == over:
                end_tale.text = line
                end_tale.visible = true)
    _keep()
    _show_all(news)


func _tell(moment: String, answered: Callable) -> void:
    if tell.is_valid():
        tell.call(moment, board.tray.used > 0, func(line: String) -> void:
            if line != "" and is_inside_tree():
                answered.call("\"%s\"" % line))


func _on_level(which: int) -> void:
    # One that was hardly begun says nothing.
    if board.tray.state == Tray.State.ON and board.tray.used >= FIRST_TILES:
        _report("left")
    _start(which)
    _keep()
    _show_all()


func _on_end() -> void:
    var won := board.tray.state == Tray.State.WON
    _on_level(mini(board.tray.level + 1, Tray.TRAYS.size()) if won else board.tray.level)


func _on_hints(on: bool) -> void:
    board.hints = on
    board.queue_redraw()
    _keep()


func _start(which: int) -> void:
    _seconds = 0.0
    board.show_tray(Tray.new(which))
    end_tale.text = ""
    end_tale.visible = false


func _report(how: String) -> void:
    var tray := board.tray
    ClientEvents.report("tray_game", {"end": how, "tray": tray.level, "tiles": tray.used, "dark": tray.dark(),
        "seconds": roundi(_seconds), "dots": board.hints})


# --- what is shown ---


func _show_all(news := "") -> void:
    var tray := board.tray
    left_label.text = "Tray %d. %s" % [tray.level, "All bright." if tray.dark() == 0 else "1 dark square left." if tray.dark() == 1 else "%d dark squares left." % tray.dark()]
    next_picture.texture = Board.picture(tray.next)
    var cracked := tray.state == Tray.State.CRACKED
    pot_picture.texture = Board.crucible(Tray.COALS + 1 if cracked else tray.crucible)
    melt_button.disabled = tray.state != Tray.State.ON
    # Without a signal the group does not put the others out.
    for i in level_buttons.size():
        level_buttons[i].set_pressed_no_signal(i == tray.level - 1)
    hint_box.set_pressed_no_signal(board.hints)
    say_label.text = _hint(tray, news)
    end_card.visible = tray.state != Tray.State.ON
    if tray.state == Tray.State.WON:
        end_title.text = "Every square is bright"
        end_text.text = "It took you %d tiles." % tray.used
        end_button.text = "Next tray" if tray.level < Tray.TRAYS.size() else "Once more"
    elif cracked:
        end_title.text = "The crucible cracked"
        end_text.text = "1 square was still dark." if tray.dark() == 1 else "%d squares were still dark." % tray.dark()
        end_button.text = "Try it again"
    board.queue_redraw()


static func _hint(tray: Tray, news: String) -> String:
    if tray.state != Tray.State.ON:
        return ""
    if tray.crucible >= Tray.COALS:
        return SAY_FULL
    if news != "":
        return news
    if tray.next == Tray.SKULL:
        return SAY_SKULL
    if tray.next == Tray.BLANK:
        return SAY_BLANK
    return SAY_FIRST if tray.used < FIRST_TILES else SAY_USUAL


## Upright the rest is under the tray, else beside it. The squares take the room there is.
func _fit() -> void:
    var upright := OrientationGuard.is_upright()
    _halves.vertical = upright
    var home: Control = _hand if upright else _side
    if _say_room.get_parent() != home:
        _say_room.reparent(home, false)
        if not upright:
            _side.move_child(_say_room, _hand.get_index() + 1)
    var screen := get_viewport().get_visible_rect().size
    var wide := screen.x - 2.0 * SCREEN_MARGIN - pads.x - pads.z
    var head: Control = _column.get_child(0)
    var high := screen.y - OrientationGuard.top_bar_height() - 2.0 * SCREEN_MARGIN - pads.y - pads.w \
        - head.get_combined_minimum_size().y - gap
    var between: float = _halves.get_theme_constant("separation")
    if upright:
        _side.custom_minimum_size.x = 0.0
        high -= _side.get_combined_minimum_size().y + between
    else:
        _side.custom_minimum_size.x = _px(SIDE_WIDTH)
        wide -= _side.get_combined_minimum_size().x + between
    var one := Board.size_for(1.0)
    board.custom_minimum_size = Board.size_for(clampf(floorf(minf(wide / one.x, high / one.y)), SMALLEST, LARGEST))
    super()


# --- kept on the device ---


## The tray that this player left, or a first one.
func _take_up() -> void:
    _whose = Auth.username
    var file := ConfigFile.new()
    file.load(kept_at)  # a file that is not there leaves it empty
    _told = _yes(file.get_value(_whose, "told", false), false)
    board.hints = _yes(file.get_value(_whose, "dots", true), true)
    var kept = Tray.carry_on(file.get_value(_whose, "tray", null))
    _start(1)
    if kept != null:
        board.show_tray(kept)
        var seconds: Variant = file.get_value(_whose, "seconds", 0.0)
        _seconds = seconds if seconds is float else 0.0


## A file can be damaged, or from an older game.
static func _yes(value: Variant, otherwise: bool) -> bool:
    return value if value is bool else otherwise


func _keep() -> void:
    if _whose == "" or board.tray == null:
        return
    var file := ConfigFile.new()
    file.load(kept_at)
    file.set_value(_whose, "told", _told)
    file.set_value(_whose, "dots", board.hints)
    # One that is over is not taken up again, but the next one is of the same kind.
    var over := board.tray.state != Tray.State.ON
    file.set_value(_whose, "seconds", 0.0 if over else _seconds)
    file.set_value(_whose, "tray", (Tray.new(board.tray.level) if over else board.tray).save())
    file.save(kept_at)
