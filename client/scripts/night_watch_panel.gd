extends CanvasLayer
## The panel of the night watch (LLM-1622): the bars and buttons around the stage
## (night_watch_stage.gd), and what the player does with mouse or finger. The rules are
## night_watch.gd.
##
##   panel.world = world     # its season and snow are those of the watch
##   panel.open()            # a new watch
##
## Everything works by pressing and letting go; hovering only shows a little more. Godot
## makes a mouse event of the first finger's touch, so there is one path for both, and
## _by_finger says which it was.
##
## On the field: a press shows where the chosen piece would stand, sliding moves it, and
## letting go puts it there. A fence slid over several cells goes up in all of them. A tap
## on a piece that stands selects it, to make it better or to sell it. A tap on a smoke pot that
## a raccoon has pushed over sets it up again.
##
## Closing ends the watch (Jeff, 2027-01-01): who climbs up again begins a new one. So the
## player is asked first, once the animals have come.
##
## Layer 4, the modal tier; main.gd blocks world input while it is open (opened / closed).

const Watch = preload("res://scripts/night_watch.gd")
const StageScript = preload("res://scripts/night_watch_stage.gd")
const Art = preload("res://scripts/night_watch_art.gd")
const Cells = preload("res://scripts/night_watch_cells.gd")
const PageScript = preload("res://scripts/night_watch_page.gd")

const CLIMB_DOWN := "Climb down?\nThis watch will be over."

const FONT: Font = preload("res://assets/fonts/IMFellEnglish-Regular.ttf")
const TITLE_FONT: Font = preload("res://assets/fonts/IMFellGreatPrimerSC-Regular.ttf")

const TOO_SMALL := "The corn field needs a larger screen than this one."

const POT_FELL := "A raccoon has pushed a smoke pot over. Press it to set it up again."

const FIELD := "corn"

## The cards in their order: what is on the card, and the piece in a sentence.
const CARDS := {
    "fence": {"name": "Fence", "a": "a fence", "long": "Fence"},
    "apples": {"name": "Boy", "a": "a boy", "long": "Boy with a sling"},
    "smoke": {"name": "Smoke pot", "a": "a smoke pot", "long": "Smoke pot"},
    "dog": {"name": "Dog", "a": "a dog", "long": "Dog"},
    "duck": {"name": "Duck", "a": "a duck", "long": "Duck"},
    "scarecrow": {"name": "Scarecrow", "a": "a scarecrow", "long": "Scarecrow"},
    "moses": {"name": "Moses", "a": "Moses", "long": "Moses and his musket"},
}
## What each of them does, in two short lines (LLM-1723): a player took the smoke for something
## that drives the animals off.
const DOES := {
    "fence": "They walk around it.\nDeer jump over a single one.",
    "apples": "Throws apples at whoever comes near,\ncrows too.",
    "smoke": "Smoke slows them down, it does not\ndrive them off. Put boys around it.",
    "dog": "Runs after whoever is nearest to the corn,\nanywhere on the field.",
    "duck": "Goes for the biggest one near it,\nand scares those close by.",
    "scarecrow": "Startles whoever comes near, crows too.\nEach one falls for him only once.",
    "moses": "Press him, then Fire: all around him run back.\nAfterwards he has to load again.",
}
const LEVELS := ["first level", "second level", "third level"]
## Why a piece cannot go there.
const WHY := {
    Watch.Why.OK: "",
    Watch.Why.OVER: "The watch is over.",
    Watch.Why.UNKNOWN: "That is not possible.",
    Watch.Why.GROUND: "Pieces stand on the open field only.",
    Watch.Why.TAKEN: "Something stands there already.",
    Watch.Why.ACORNS: "Not enough acorns.",
    Watch.Why.ANIMAL: "An animal is in the way.",
    Watch.Why.CLOSES: "That would close somebody's last way to the corn. Leave one open.",
    Watch.Why.BEST: "It cannot get any better.",
    Watch.Why.SHUTS_IN: "That would shut the dog in. Leave it a way out.",
    Watch.Why.ONE_MOSES: "There is only one Moses, and he is here already.",
    Watch.Why.BUSY: "Not yet. It is still being made better.",
}

## The text of this panel grows less on a touch screen than that of others: the field
## needs the room.
const TOUCH_TEXT := 1.25
## A screen narrower than this is a tablet held upright: the bars take more rows.
const NARROW := 1100.0
const SEND_H := 84.0  # the large button, upright, where it has a row of its own
const SEND_W := 270.0  # and beside the cards, at the least
const SEND_W_TOUCH := 332.0
## A card is as wide as there is room for, between these. Where the screen is too narrow for
## that they stand in two rows, and in a low window the bars are wider than the field.
const CARD_W := 138.0
const CARD_LEAST := 88.0
const EDGE := 6.0
const PAD := 12.0
const GAP := 8.0
const SAY_FOR := 2.6
const TELL_FOR := 6.0  # what a piece does takes longer to read
## Animals move while a cell is aimed at, so it is asked about again.
const ASK_AGAIN := 0.25

const GOLD := Color(0.95, 0.82, 0.58)
const REACH_FILL := Color(1.0, 0.89, 0.59, 0.14)
const REACH_LINE := Color(1.0, 0.89, 0.59, 0.85)
const BAND := Color(0.95, 0.72, 0.25, 0.3)
## The cell itself, where a piece would stand or the selected one stands: not the gold of the
## reach around it, which is hardly seen on snow (Jeff, 2027-01-01).
const CELL_FILL := Color(0.36, 0.80, 1.0, 0.34)
const CELL_LINE := Color(0.36, 0.80, 1.0)
const NO_FILL := Color(0.85, 0.22, 0.14, 0.16)
const NO_BAND := Color(0.85, 0.22, 0.14, 0.28)
const NO_LINE := Color(0.90, 0.30, 0.20, 0.9)

signal opened()
signal closed()
## The watch is over, with this many sheaves left, and the player asks for another.
signal ended(sheaves: int)
signal again()

## Its village_season and snowy_ground() are those of the watch. Set by main.gd.
var world: Node2D = null
## The next new watch, by its name in the rules. Set by main.gd. "short" is the long one, and
## which animals come in it depends on the day of the village (Watch.of_the_day).
var watch_name := "short"

var root: Control = null
var sheet: Panel = null
var stage: StageScript = null
## Over the stage: takes the presses on the field, and shows the aim and the reach.
var aim: Control = null
var title: Label = null
var counters: HBoxContainer = null
var wave_label: Label = null
var corn_icon: TextureRect = null
var corn_label: Label = null
var acorns_label: Label = null
var points_label: Label = null
var pause_button: Button = null
var close_button: Button = null
var cards := {}  # kind -> Button
var send_button: Button = null
var send_label: Label = null
var send_more: Label = null
var again_button: Button = null
var say_box: PanelContainer = null
var say_label: Label = null
var popup: PanelContainer = null
var popup_label: Label = null
var popup_does: Label = null
var better_button: Button = null
var sell_button: Button = null
## Only for Moses: the player says when.
var fire_button: Button = null
var end_veil: ColorRect = null
var end_card: PanelContainer = null
var end_title: Label = null
var end_text: Label = null
var end_again: Button = null
var end_close: Button = null

var paused := false
var chosen := "fence"  # the kind on the chosen card, "" for none
var selected: Watch.Piece = null
var aim_cell := -1
var aim_why := Watch.Why.OK

var _open := false
var _by_finger := false
var _pressed := false
var _press_cell := -1
var _laying := false  # a row of fences is being drawn
var _say_left := 0.0
var _ask_left := 0.0
var _sheaves_seen := 0
var _eaten_in := {}  # wave -> sheaves
var _fill := ""
## What the game is about, on parchment, and whether this player has had it since the page
## was loaded.
var page: CanvasLayer = null
var _told := false
## Asks before a watch is given up, and whether the game goes on after a no.
var question: Question = null
var _goes_on := false
var _acorns := {}  # the pictures of an acorn on the bars -> how high they are
var _popup_room := Rect2()  # upright: the popup lies over the cards and not on the field


## Not away by a press beside it, for the reason that is in night_watch_page.gd.
class Question extends ConfirmBox:
    func _pressed_beside() -> void:
        pass


func _ready() -> void:
    layer = 4
    _build_ui()
    page = CanvasLayer.new()
    page.set_script(PageScript)
    add_child(page)
    question = Question.new()
    question.closed.connect(_on_question_closed)
    add_child(question)
    visible = false
    set_process(false)
    root.resized.connect(_on_resized)


## A tablet may be turned in the middle of a press, and the cell is then somewhere else.
func _on_resized() -> void:
    if _open:
        _forget_press()
        _lay_out()


func is_open() -> bool:
    return _open


func watch() -> Watch:
    return stage.watch


## Whether there is a watch that is not over.
func is_on() -> bool:
    return watch() != null and watch().state == Watch.State.ON


## Not on a phone (Jeff, 2026-12-29): a cell there is too small for a finger. Whoever makes
## a way in can ask, and leave it out.
static func playable() -> bool:
    return not OrientationGuard.is_phone()


# --- Opening and closing -----------------------------------------------------


func open() -> void:
    if _open:
        return
    if not playable():
        Toast.notice(TOO_SMALL)
        return
    _open = true
    # Sideways the field is larger; the player may choose (Jeff, 2026-12-29).
    OrientationGuard.let_turn(true)
    visible = true
    set_process(true)
    new_watch()
    if not _told:
        _told = true
        page.open({"fence": cards["fence"].get_meta("picture").texture, "apples": cards["apples"].get_meta("picture").texture,
            "acorn": _acorns.keys()[0].texture, "corn": corn_icon.texture, "eyes": _part(Art.look("eyes", "look", "south", 0.0))}, watch().waves_total())
    opened.emit()


## A new watch at once, in the season of the village.
func new_watch(rng_seed := randi()) -> void:
    var season := "summer"
    var snowy := false
    var which := watch_name
    if world != null:
        season = world.village_season
        snowy = world.snowy_ground()
        if which == "short":
            which = Watch.of_the_day(world.village_date)
    _forget_press()
    stage.open(Watch.start(FIELD, which, rng_seed), season, snowy)
    _sheaves_seen = watch().sheaves
    _eaten_in.clear()
    _fill = ""
    paused = false
    chosen = "fence"
    select(null)
    _show_end(false)
    _say("")
    _dress()
    _lay_out()
    stage.playing = true
    _sync()


## The player wants to go. A watch that has begun is lost by it, so they are asked first, and
## meanwhile the animals wait.
func ask_to_close() -> void:
    if not _open or question.is_open():
        return
    if not is_on() or watch().wave == 0:
        close()
        return
    _goes_on = not paused
    pause()
    question.ask(CLIMB_DOWN, "Climb down", close, "Stay")


## After a yes too: close() comes next then, and stops the game.
func _on_question_closed() -> void:
    if _goes_on:
        go_on()


## At once, and the watch is gone.
func close() -> void:
    if not _open:
        return
    _goes_on = false
    question.close()
    page.close()
    _forget_press()
    select(null)
    stage.watch = null
    stage.playing = false
    _open = false
    OrientationGuard.let_turn(false)
    visible = false
    set_process(false)
    _undress()
    closed.emit()


## Logged out: the next one to play is perhaps somebody else.
func reset() -> void:
    close()
    _told = false


## Also for whatever interrupts the player: another window, another tab. The letting go of a
## press may never arrive then, so the press is forgotten in any case. Before the first wave
## there is nothing to stop.
func pause() -> void:
    if not _open:
        return
    _forget_press()
    if paused or watch().wave == 0 or watch().state != Watch.State.ON:
        return
    paused = true
    stage.playing = false
    _sync()


func go_on() -> void:
    if not _open or not paused:
        return
    paused = false
    stage.playing = true
    _say("")
    _sync()


func _notification(what: int) -> void:
    if what == NOTIFICATION_APPLICATION_FOCUS_OUT or what == NOTIFICATION_WM_WINDOW_FOCUS_OUT:
        pause()


func _unhandled_input(event: InputEvent) -> void:
    if not _open or not event is InputEventKey or not event.pressed or event.echo:
        return
    if event.keycode == KEY_ESCAPE:
        if selected != null:
            select(null)
        else:
            ask_to_close()
        get_viewport().set_input_as_handled()


# --- The buttons -------------------------------------------------------------


func choose(kind: String) -> void:
    if watch().state != Watch.State.ON:
        return
    chosen = "" if chosen == kind else kind
    select(null)
    _clear_aim()
    _say(DOES.get(chosen, ""), TELL_FOR)
    _sync()


## A card that is too dear cannot be chosen, but it says what one would save for.
func _on_card_input(event: InputEvent, kind: String) -> void:
    if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
        if cards[kind].disabled and watch().state == Watch.State.ON:
            _say(DOES[kind], TELL_FOR)


func _on_pause_pressed() -> void:
    if paused:
        go_on()
    else:
        pause()


func _on_send_pressed() -> void:
    if paused:
        go_on()
        return
    _count_sheaves()  # what is gone by now went in the wave before
    watch().send_next()
    _sync()


func _on_better_pressed() -> void:
    if selected == null:
        return
    var why := watch().improve(selected)
    if why != Watch.Why.OK:
        _say(_words(why, ""))
    _changed()
    select(selected)


## He has all night, but not while the watch is paused.
func _on_fire_pressed() -> void:
    if paused or not watch().fire():
        return
    _say("")  # upright it is over the field, where there is something to see now
    select(null)
    _changed()


func _on_sell_pressed() -> void:
    if selected == null:
        return
    watch().sell(selected)
    select(null)
    _changed()


## The pieces or the acorns are not what they were.
func _changed() -> void:
    stage.refresh()
    _ask()
    _sync()


## Shows a piece that stands: its reach, its level and what can be done with it. Null for
## none.
func select(piece: Watch.Piece) -> void:
    # Upright the popup has the room of the cards, and none for this.
    if piece != null and piece != selected and _popup_room.has_area():
        _say(DOES[piece.kind], TELL_FOR)
    selected = piece
    popup.visible = piece != null
    aim.queue_redraw()
    if piece == null:
        return
    _clear_aim()
    _sync_popup()
    _place_popup()


# --- On the field ------------------------------------------------------------


func _on_field_input(event: InputEvent) -> void:
    if not event is InputEventMouse or watch() == null or watch().state != Watch.State.ON:
        return
    _by_finger = event.device == InputEvent.DEVICE_ID_EMULATION
    var cell := stage.cell_under(event.position)
    if event is InputEventMouseMotion:
        _move(cell)
    elif event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
        if event.pressed:
            _press(cell)
        else:
            _let_go(cell)
    elif event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_RIGHT and event.pressed:
        # Puts back what the mouse holds.
        chosen = ""
        select(null)
        _forget_press()
        _sync()


func _press(cell: int) -> void:
    _pressed = true
    _laying = false
    _press_cell = cell
    _aim_at(cell)


func _move(cell: int) -> void:
    var last := aim_cell
    if cell == last:
        return
    aim_cell = cell
    # Straight off the field is no row: it only takes the press back.
    var row := _laying or cell >= 0
    if _pressed and chosen == "fence" and selected == null and row:
        if not _laying:
            _laying = true
            _lay(_press_cell)
        for c in between(last, cell, watch().cols):
            _lay(c)
        _changed()
    else:
        _ask()


## One more fence of a row. It passes in silence over what stands there already.
func _lay(cell: int) -> void:
    if cell < 0:
        return
    var why := watch().place("fence", cell)
    if why == Watch.Why.OK:
        return
    if why != Watch.Why.TAKEN and why != Watch.Why.GROUND:
        _say(_words(why, "fence"))


func _let_go(cell: int) -> void:
    if not _pressed:
        return
    _move(cell)  # the last bit of the way may come without a move of its own
    var from := _press_cell
    var laid := _laying
    _forget_press(_by_finger)
    if laid or cell < 0:
        return
    var piece := watch().piece_at(cell)
    if piece != null and cell == from and watch().right(piece):
        # A pot that lay there. Another press selects it.
        _say("")
        select(null)
        _changed()
    elif piece != null and cell == from:
        select(null if piece == selected else piece)
    elif selected != null:
        # A tap beside it only puts the popup away, and builds nothing by mistake.
        select(null)
    elif chosen == "":
        _say("Choose a piece first.")
    else:
        var why := watch().place(chosen, cell)
        if why == Watch.Why.OK:
            _say("")
        else:
            _say(_words(why, chosen))
        _changed()


## A finger that is gone points at nothing any more; a mouse still does.
func _forget_press(aim_too := true) -> void:
    _pressed = false
    _laying = false
    _press_cell = -1
    if aim_too:
        _clear_aim()


## The cells on the way from one to the next, the last one with them and the first one not,
## each beside the one before. A quick hand skips cells; a slanting way is filled in as steps.
## None when it came from off the field or left it.
static func between(from: int, to: int, cols: int) -> Array[int]:
    var out: Array[int] = []
    if to < 0:
        return out
    if from < 0:
        out.append(to)
        return out
    @warning_ignore("integer_division")
    var at := Vector2i(from % cols, from / cols)
    @warning_ignore("integer_division")
    var goal := Vector2i(to % cols, to / cols)
    var all := (goal - at).abs()
    while at != goal:
        var left := (goal - at).abs()
        # Whichever way has the larger share of itself still to go.
        if left.x * all.y >= left.y * all.x and left.x > 0:
            at.x += signi(goal.x - at.x)
        else:
            at.y += signi(goal.y - at.y)
        out.append(at.y * cols + at.x)
    return out


func _aim_at(cell: int) -> void:
    aim_cell = cell
    _ask()


func _clear_aim() -> void:
    aim_cell = -1
    _ask()


## Whether the chosen piece may stand where it is aimed at.
func _ask() -> void:
    _ask_left = ASK_AGAIN
    aim_why = Watch.Why.OK
    if _aiming():
        aim_why = watch().may_place(chosen, aim_cell)
    # The fences beside it reach over to it already, so one sees that they will join.
    stage.joining = aim_cell if _aiming() and chosen == "fence" and aim_why == Watch.Why.OK else -1
    aim.queue_redraw()


## Not over a piece that stands: there a tap selects. And not with a piece that costs too
## much: red all over the field would say that no place is right.
func _aiming() -> bool:
    if aim_cell < 0 or chosen == "" or selected != null or watch() == null:
        return false
    return _can_pay(chosen) and watch().piece_at(aim_cell) == null


## There is one Moses, so his card is dead while he is on the field.
func _can_pay(kind: String) -> bool:
    if kind == "moses" and watch().pieces.any(func(p: Watch.Piece) -> bool: return p.kind == "moses"):
        return false
    return watch().acorns >= _cost(kind)


func _words(why: Watch.Why, kind: String) -> String:
    if why == Watch.Why.ACORNS and kind != "":
        return "Not enough acorns: %s costs %d." % [CARDS[kind]["a"], _cost(kind)]
    return WHY[why]


func _say(text: String, seconds := SAY_FOR) -> void:
    say_label.text = text
    _say_left = seconds if text != "" else 0.0
    _sync_say()


# --- From frame to frame -----------------------------------------------------


func _process(delta: float) -> void:
    if _say_left > 0.0:
        _say_left -= delta
        if _say_left <= 0.0:
            say_label.text = ""
    if _aiming() and not paused:
        _ask_left -= delta
        if _ask_left <= 0.0:
            _ask()
    _count_sheaves()
    _sync()


func _count_sheaves() -> void:
    var gone := _sheaves_seen - watch().sheaves
    if gone > 0:
        _eaten_in[watch().wave] = _eaten_in.get(watch().wave, 0) + gone
    _sheaves_seen = watch().sheaves


func _sync() -> void:
    var w := watch()
    if w == null:
        return
    wave_label.text = "Wave %d of %d" % [w.wave, w.waves_total()] if w.wave > 0 else "%d waves" % w.waves_total()
    # Upright there is no room for the words, and the picture says it too.
    corn_label.text = ("%d of %d" if root.size.x < NARROW else "Moses's corn: %d of %d") % [w.sheaves, Watch.SHEAVES]
    acorns_label.text = str(w.acorns)
    points_label.text = _count(w.points, "point")
    if stage.cold():
        var fill := Art.crib_fill(w.sheaves, Watch.SHEAVES)
        if fill != _fill:
            _fill = fill
            _show_look(corn_icon, "crib_snow" if stage.snowy else "crib", fill, 38.0)
    for kind: String in cards:
        var card: Button = cards[kind]
        # Too dear: the card is dead until there are acorns for it. A chosen kind stays
        # chosen, so building goes on as soon as there are.
        card.disabled = not _can_pay(kind)
        card.get_child(0).modulate.a = 0.4 if card.disabled else 1.0
        _box(card, kind == chosen and not card.disabled)
    _sync_send()
    _sync_popup()
    _sync_say()
    _place_counters()


func _sync_send() -> void:
    var w := watch()
    var on := w.state == Watch.State.ON
    pause_button.text = "Go on" if paused else "Pause"
    pause_button.disabled = not on or w.wave == 0
    send_button.disabled = not on or not (paused or w.may_send())
    if again_button.visible != paused:
        again_button.visible = paused
        _place_send()
    if paused:
        send_label.text = "Go on"
        send_more.text = "The watch is paused"
    elif w.wave == 0:
        send_label.text = "Start the watch"
        send_more.text = "Build first, then hold out for %d waves" % w.waves_total()
    elif w.wave == w.waves_total():
        send_label.text = "The last wave"
        send_more.text = "Get through it, and you have won"
    else:
        send_label.text = "Send the next wave"
        if w.may_send():
            var seconds := ceili(w.to_next)
            send_more.text = "in %s, or now for %s" % [_count(seconds, "second"), _count(seconds * Watch.EARLY_POINTS, "point")]
        else:
            send_more.text = "They are still coming out of the woods"
    send_label.modulate.a = 0.5 if send_button.disabled else 1.0
    send_more.modulate.a = 0.7 if send_button.disabled else 1.0


func _sync_popup() -> void:
    if selected == null:
        return
    var w := watch()
    var levels: int = Watch.PIECES[selected.kind].size()
    var best := selected.level + 1 >= levels
    var text: String = CARDS[selected.kind]["long"]
    if levels > 1:
        text += ", " + ("best level" if best else LEVELS[selected.level])
    popup_label.text = text
    popup_does.text = DOES[selected.kind]
    better_button.visible = not best
    if not best:
        better_button.text = "Better: %d" % Watch.PIECES[selected.kind][selected.level + 1]["cost"]
        better_button.disabled = w.may_improve(selected) != Watch.Why.OK
    if selected.busy > 0.0:
        better_button.visible = true
        better_button.disabled = true
        better_button.text = "Ready in %d" % ceili(selected.busy)
    fire_button.visible = selected.kind == "moses"
    if fire_button.visible:
        fire_button.disabled = paused or not w.may_fire()
        fire_button.text = "Fire!" if selected.wait <= 0.0 else "Loads: %d" % ceili(selected.wait)
    var worth := w.worth(selected)
    sell_button.text = "Sell: %d" % worth if worth > 0 else "Take away"


func _sync_say() -> void:
    var text := say_label.text
    if text == "" and paused:
        text = "Paused. You can still build."
    say_box.visible = text != "" and not end_card.visible
    if not say_box.visible:
        return
    if say_label.text == "":
        say_label.text = text
        _say_left = 0.0
    say_box.reset_size()
    say_box.position = Vector2(stage.position.x + (stage.size.x - say_box.size.x) / 2.0, stage.position.y + 4.0)


func _on_over(won: bool) -> void:
    _count_sheaves()
    _forget_press()
    select(null)
    _say("")
    var w := watch()
    end_title.text = "The corn is safe" if won else "The corn is gone"
    var lines: Array[String] = []
    if won and w.sheaves == Watch.SHEAVES:
        lines.append("Moses has all his %d sheaves." % Watch.SHEAVES)
    elif won:
        lines.append("Moses has %d of his %d sheaves." % [w.sheaves, Watch.SHEAVES])
    else:
        lines.append("The last sheaf went in wave %d of %d." % [w.wave, w.waves_total()])
    lines.append("You have %s." % _count(w.points, "point"))
    var worst := 0
    for wave: int in _eaten_in:
        if worst == 0 or _eaten_in[wave] > _eaten_in[worst]:
            worst = wave
    if worst > 0 and _eaten_in.size() > 1:
        lines.append("Most of it went in wave %d: %s." % [worst, _count(_eaten_in[worst], "sheaf", "sheaves")])
    end_text.text = "\n".join(lines)
    _show_end(true)
    _sync()
    ended.emit(w.sheaves)


## What the watch has brought, from the engine, which answers a moment after the end
## (LLM-1623). False when the player does not look at the end of a watch any more.
func tell_outcome(words: String) -> bool:
    if not _open or not end_card.visible:
        return false
    end_text.text += "\n" + words
    return true


func _on_again() -> void:
    new_watch()
    again.emit()


func _show_end(on: bool) -> void:
    end_veil.visible = on
    end_card.visible = on
    if on:
        _place_end()


static func _count(n: int, one: String, many := "") -> String:
    if n == 1:
        return "1 " + one
    return "%d %s" % [n, many if many != "" else one + "s"]


static func _cost(kind: String) -> int:
    return Watch.PIECES[kind][0]["cost"]


# --- The aim and the reach ---------------------------------------------------


func _draw_aim() -> void:
    if watch() == null:
        return
    var by := stage.stretch()
    aim.draw_set_transform(Vector2.ZERO, 0.0, Vector2(by, by))
    if selected != null:
        _draw_reach(selected.pos, watch().stats(selected)["reach"], true)
        # Only the line: the piece is under this, and a filling would colour it.
        aim.draw_rect(_cell_rect(selected.cell), CELL_LINE, false, 2.0)
        return
    if not _aiming():
        return
    var good := aim_why == Watch.Why.OK
    var here := _cell_rect(aim_cell)
    if _by_finger:
        # The finger hides the cell, so its row and its column show where it is.
        var whole := stage.field_size()
        var band := BAND if good else NO_BAND
        aim.draw_rect(Rect2(0.0, here.position.y, whole.x, here.size.y), band)
        aim.draw_rect(Rect2(here.position.x, 0.0, here.size.x, whole.y), band)
    _draw_reach(watch().middle(aim_cell), Watch.PIECES[chosen][0]["reach"], good)
    _draw_cell(here, good)
    var foot := watch().middle(aim_cell) * StageScript.CELL + Vector2(0, StageScript.FOOT)
    var tint := Color(1, 1, 1, 0.7) if good else Color(1.0, 0.55, 0.5, 0.6)
    for look in _aim_looks():
        aim.draw_texture_rect_region(load(look.sheet), Rect2(foot + look.at.position, look.at.size), look.region, tint)


## The piece that is aimed at: a fence already joined to what is beside it, where it may stand.
func _aim_looks() -> Array[Art.Look]:
    if stage.joining == aim_cell:
        return stage.fence_looks(aim_cell)
    return [_look(chosen)]


## The cell that is aimed at. The piece is drawn over it afterwards.
func _draw_cell(cell: Rect2, good: bool) -> void:
    aim.draw_rect(cell, CELL_FILL if good else NO_BAND)
    aim.draw_rect(cell, CELL_LINE if good else NO_LINE, false, 2.0)


func _draw_reach(pos: Vector2, reach: float, good: bool) -> void:
    if reach <= 0.0:
        return
    aim.draw_circle(pos * StageScript.CELL, reach * StageScript.CELL, REACH_FILL if good else NO_FILL)
    aim.draw_arc(pos * StageScript.CELL, reach * StageScript.CELL, 0.0, TAU, 96, REACH_LINE if good else NO_LINE, 1.5)


func _cell_rect(cell: int) -> Rect2:
    var side := Vector2(StageScript.CELL, StageScript.CELL)
    return Rect2(watch().middle(cell) * StageScript.CELL - side / 2.0, side)


# --- The pictures on the bars ------------------------------------------------


## The picture of a piece in this season.
func _look(kind: String) -> Art.Look:
    match kind:
        "fence":
            return Art.look("fence_snow" if stage.snowy else "fence", "0", "south", 0.0)
        "apples":
            return Art.look("boy_cold" if stage.cold() else "boy", "idle", "south", 0.0)
        "smoke":
            return Art.look("pot", "smoke", "south", 0.0)
        "dog":
            return Art.look("kennel_snow" if stage.snowy else "kennel", "home", "south", 0.0)
        "scarecrow":
            return Art.look("scarecrow_snow" if stage.snowy else "scarecrow", "still", "south", 0.0)
        "moses":
            return Art.look("moses_cold" if stage.cold() else "moses", "waits", "south", 0.0)
    return Art.look("basket", "home", "south", 0.0)


static func _part(look: Art.Look) -> Texture2D:
    var part := AtlasTexture.new()
    part.atlas = load(look.sheet)
    part.region = look.region
    part.filter_clip = true  # nothing of the picture beside it on the sheet
    return part


static func _show_picture(on: TextureRect, look: Art.Look, most: float, by := 1.0) -> void:
    on.texture = _part(look)
    on.custom_minimum_size = (look.at.size * minf(by, most / look.at.size.y)).round()


static func _show_look(on: TextureRect, who: String, move: String, most: float) -> void:
    _show_picture(on, Art.look(who, move, "south", 0.0), most)


## Everything that looks different in another season. And the acorns, which do not: the sheet is
## large, so it is loaded when somebody opens the night watch, and not with the village.
func _dress() -> void:
    stage.bring_animals()
    for acorn: TextureRect in _acorns:
        # The sheet has twice the pixels of the drawing, so it may be shown twice as large.
        _show_picture(acorn, Art.look("acorn", "falls", "south", 0.0), _acorns[acorn], 2.0)
    for kind: String in cards:
        _show_picture(cards[kind].get_meta("picture"), _look(kind), 48.0, 1.5 if kind == "fence" else 1.0)
    if not stage.cold():
        var season := stage.season if ["spring", "summer", "autumn"].has(stage.season) else "summer"
        _show_look(corn_icon, "corn0", season, 38.0)


## Lets go of the sheets, which are large, until the night watch is opened again.
func _undress() -> void:
    stage.forget_pictures()
    var shown: Array = _acorns.keys() + page.pictures.values() + [corn_icon]
    for kind: String in cards:
        shown.append(cards[kind].get_meta("picture"))
    for picture: TextureRect in shown:
        picture.texture = null
    _fill = ""  # the crib is put on by _sync()


# --- Building it -------------------------------------------------------------


static func _text(px: int) -> int:
    return OrientationGuard.text_size(px, TOUCH_TEXT)


func _build_ui() -> void:
    root = Control.new()
    root.theme = PeriodTheme.build(FONT, _text(18))
    root.set_anchors_preset(Control.PRESET_FULL_RECT)
    root.mouse_filter = Control.MOUSE_FILTER_STOP
    add_child(root)
    var backdrop := ColorRect.new()
    backdrop.color = Color(0, 0, 0, 0.5)
    backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
    backdrop.mouse_filter = Control.MOUSE_FILTER_IGNORE
    root.add_child(backdrop)
    sheet = Panel.new()
    sheet.add_theme_stylebox_override("panel", root.theme.get_stylebox("panel", "PanelContainer"))
    root.add_child(sheet)

    title = _label("The Night Watch", 26)
    title.add_theme_font_override("font", TITLE_FONT)
    root.add_child(title)
    counters = HBoxContainer.new()
    counters.add_theme_constant_override("separation", 8)
    counters.mouse_filter = Control.MOUSE_FILTER_IGNORE
    root.add_child(counters)
    # What the player looks at most comes first and is the largest (Jeff, 2026-12-30).
    var acorn := _picture()
    _acorns[acorn] = 42.0
    counters.add_child(acorn)
    acorns_label = _counter(32)
    acorns_label.custom_minimum_size.x = _text(50)  # three digits, or all the rest would hop with each acorn
    acorns_label.add_theme_color_override("font_color", GOLD)
    _space()
    corn_icon = _picture()
    counters.add_child(corn_icon)
    corn_label = _counter()
    _space()
    wave_label = _counter()
    _space()
    points_label = _counter()
    pause_button = _button("Pause", _on_pause_pressed)
    close_button = _button("Close", ask_to_close)

    stage = StageScript.new()
    stage.clip_contents = true
    stage.mouse_filter = Control.MOUSE_FILTER_IGNORE
    stage.over.connect(_on_over)
    stage.paid.connect(func(acorns: int) -> void: _say("Moses gives you %d acorns for that wave." % acorns))
    stage.pot_fell.connect(func() -> void: _say(POT_FELL))
    root.add_child(stage)
    aim = Control.new()
    aim.clip_contents = true
    aim.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    aim.gui_input.connect(_on_field_input)
    aim.mouse_exited.connect(func() -> void:
        if not _pressed:
            _clear_aim())
    aim.draw.connect(_draw_aim)
    root.add_child(aim)

    for kind: String in CARDS:
        _build_card(kind)
    _build_send()
    _build_say()
    _build_popup()
    _build_end()


func _label(text: String, px: int) -> Label:
    var l := Label.new()
    l.text = text
    l.add_theme_font_size_override("font_size", _text(px))
    l.mouse_filter = Control.MOUSE_FILTER_IGNORE
    l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    return l


func _counter(px := 20) -> Label:
    var l := _label("", px)
    counters.add_child(l)
    return l


func _space() -> void:
    var gap := Control.new()
    gap.custom_minimum_size.x = 8.0
    gap.mouse_filter = Control.MOUSE_FILTER_IGNORE
    counters.add_child(gap)


func _picture() -> TextureRect:
    var t := TextureRect.new()
    t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    t.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
    t.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
    t.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    t.mouse_filter = Control.MOUSE_FILTER_IGNORE
    return t


func _button(text: String, act: Callable, on: Node = null) -> Button:
    var b := PeriodTheme.button(text, _text(18))
    b.pressed.connect(act)
    if on == null:
        on = root
    on.add_child(b)
    return b


func _build_card(kind: String) -> void:
    var card := _button("", choose.bind(kind))
    card.gui_input.connect(_on_card_input.bind(kind))
    cards[kind] = card
    var column := VBoxContainer.new()
    column.set_anchors_preset(Control.PRESET_FULL_RECT)
    column.alignment = BoxContainer.ALIGNMENT_CENTER
    column.add_theme_constant_override("separation", 2)
    column.mouse_filter = Control.MOUSE_FILTER_IGNORE
    card.add_child(column)
    var picture := _picture()
    # All of one height, so that the names stand on one line.
    var frame := CenterContainer.new()
    frame.custom_minimum_size.y = 48.0
    frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
    column.add_child(frame)
    frame.add_child(picture)
    card.set_meta("picture", picture)
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", 4)
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    var acorn := _picture()
    _acorns[acorn] = 20.0
    row.add_child(acorn)
    var price := _label(str(_cost(kind)), 20)
    price.add_theme_color_override("font_color", GOLD)
    row.add_child(price)
    var about := _label(CARDS[kind]["name"], 15)
    about.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    column.add_child(about)
    column.add_child(row)


func _build_send() -> void:
    send_button = _button("", _on_send_pressed)
    PeriodTheme.make_primary(send_button)
    var column := VBoxContainer.new()
    column.set_anchors_preset(Control.PRESET_FULL_RECT)
    column.alignment = BoxContainer.ALIGNMENT_CENTER
    column.mouse_filter = Control.MOUSE_FILTER_IGNORE
    send_button.add_child(column)
    send_label = _label("", 23)
    send_more = _label("", 16)
    for l: Label in [send_label, send_more]:
        l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
        l.add_theme_color_override("font_color", Color(1.0, 0.95, 0.85))
        column.add_child(l)
    again_button = _button("Start again", new_watch)
    again_button.visible = false


func _build_say() -> void:
    say_box = _plate()
    say_label = _label("", 18)
    say_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    say_box.add_child(say_label)
    say_box.mouse_filter = Control.MOUSE_FILTER_IGNORE


func _build_popup() -> void:
    popup = _plate()
    popup.minimum_size_changed.connect(_place_popup)
    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", 6)
    popup.add_child(column)
    popup_label = _label("", 17)
    column.add_child(popup_label)
    popup_does = _label("", 15)
    popup_does.modulate.a = 0.8
    column.add_child(popup_does)
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 8)
    column.add_child(row)
    fire_button = _button("", _on_fire_pressed, row)
    PeriodTheme.make_primary(fire_button)
    better_button = _button("", _on_better_pressed, row)
    PeriodTheme.make_primary(better_button)
    sell_button = _button("", _on_sell_pressed, row)
    for b: Button in [fire_button, better_button, sell_button]:
        b.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        b.custom_minimum_size.x = 104.0


func _build_end() -> void:
    end_veil = ColorRect.new()
    end_veil.color = Color(0, 0, 0, 0.35)
    end_veil.mouse_filter = Control.MOUSE_FILTER_STOP
    root.add_child(end_veil)
    end_card = _plate(18.0)
    end_card.minimum_size_changed.connect(_place_end)
    var column := VBoxContainer.new()
    column.add_theme_constant_override("separation", 10)
    end_card.add_child(column)
    end_title = _label("", 30)
    end_title.add_theme_font_override("font", TITLE_FONT)
    end_text = _label("", 19)
    for l: Label in [end_title, end_text]:
        l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
        column.add_child(l)
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", 12)
    column.add_child(row)
    end_again = _button("Play again", _on_again, row)
    PeriodTheme.make_primary(end_again)
    end_close = _button("Close", close, row)
    for b: Button in [end_again, end_close]:
        b.custom_minimum_size.x = 140.0
    _show_end(false)


func _plate(margin := 10.0) -> PanelContainer:
    var box := PeriodTheme.box(Color(0.115, 0.085, 0.055), PeriodTheme.COLOR_BORDER)
    box.set_content_margin_all(margin)
    var plate := PanelContainer.new()
    plate.add_theme_stylebox_override("panel", box)
    plate.visible = false
    root.add_child(plate)
    return plate


static func _box(card: Button, on: bool) -> void:
    if card.has_meta("on") and card.get_meta("on") == on:
        return
    card.set_meta("on", on)
    for state in ["normal", "hover", "pressed"]:
        if on:
            var box := PeriodTheme.box(Color(0.33, 0.23, 0.11), Color(0.85, 0.68, 0.38))
            box.set_border_width_all(3)
            card.add_theme_stylebox_override(state, box)
        else:
            card.remove_theme_stylebox_override(state)


# --- Where everything is -----------------------------------------------------


## By hand and not by containers: the field takes what the bars leave, and the frame is
## then as wide as the field.
func _lay_out() -> void:
    if not _open or watch() == null:
        return
    var screen := root.size
    var narrow := screen.x < NARROW
    var press := PeriodTheme.TAP_H
    if narrow:
        press = 72.0
    elif OrientationGuard.is_touch():
        press = 56.0
    for b: Button in [pause_button, close_button, better_button, sell_button, fire_button, end_again, end_close]:
        b.custom_minimum_size.y = press
    # Turned upright with a piece selected, its popup loses this and the field says it.
    if narrow and popup_does.visible and selected != null:
        _say(DOES[selected.kind], TELL_FOR)
    popup_does.visible = not narrow
    var card_h := 116.0 if OrientationGuard.is_touch() else 104.0
    var counters_h := maxf(38.0, counters.get_combined_minimum_size().y)
    var top := press + (GAP + counters_h if narrow else 0.0)
    var field := stage.field_size() / StageScript.CELL
    var send_w := 0.0  # beside the cards
    if not narrow:
        send_w = PAD + (SEND_W_TOUCH if OrientationGuard.is_touch() else SEND_W)
    var in_row := cards.size()
    var rows := 1
    if screen.x - (EDGE + PAD) * 2.0 < in_row * (CARD_LEAST + GAP) - GAP + send_w:
        rows = 2
        in_row = ceili(in_row / 2.0)
    var cards_h := rows * card_h + (rows - 1) * GAP
    if narrow:
        cards_h = maxf(cards_h, popup.get_combined_minimum_size().y)
    var bottom := cards_h + (GAP + SEND_H if narrow else 0.0)
    var room := screen - Vector2(EDGE + PAD, EDGE + GAP) * 2.0 - Vector2(0, top + bottom + 2.0 * GAP)
    # Whole pixels for a cell, or the pictures would flicker from cell to cell.
    var stage_size := field * floorf(minf(room.x / field.x, room.y / field.y))
    # As wide as the field, unless the cards need more.
    var bar_w := maxf(stage_size.x, in_row * (CARD_LEAST + GAP) - GAP + send_w)
    var whole := Vector2(bar_w + 2.0 * PAD, top + stage_size.y + bottom + 4.0 * GAP)
    sheet.size = whole
    sheet.position = ((screen - whole) / 2.0).round()
    var left := sheet.position.x + PAD
    var y := sheet.position.y + GAP

    close_button.size = Vector2(maxf(92.0, close_button.get_combined_minimum_size().x), press)
    close_button.position = Vector2(left + bar_w - close_button.size.x, y)
    pause_button.size = Vector2(maxf(92.0, pause_button.get_combined_minimum_size().x), press)
    pause_button.position = Vector2(close_button.position.x - GAP - pause_button.size.x, y)
    title.position = Vector2(left, y)
    title.size = Vector2(title.get_combined_minimum_size().x, press)
    counters.set_meta("row", Rect2(left, y + press + GAP, bar_w, counters_h) if narrow else
        Rect2(left, y, pause_button.position.x - left, press))
    _place_counters()

    y += top + GAP
    for c: Control in [stage, aim, end_veil]:
        c.position = Vector2(left + floorf((bar_w - stage_size.x) / 2.0), y)
        c.size = stage_size
    y += stage_size.y + GAP
    _popup_room = Rect2(left, y, bar_w, cards_h) if narrow else Rect2()

    var card_w := floorf((bar_w - send_w - (in_row - 1) * GAP) / in_row)
    if not narrow:
        card_w = minf(CARD_W, card_w)
    var each_h := (cards_h - (rows - 1) * GAP) / rows
    var x := left
    var i := 0
    for kind: String in cards:
        @warning_ignore("integer_division")
        cards[kind].position = Vector2(left + i % in_row * (card_w + GAP), y + i / in_row * (each_h + GAP)).round()
        cards[kind].size = Vector2(card_w, floorf(each_h))
        i += 1
    x = left + in_row * (card_w + GAP)
    var send := Rect2(x + PAD - GAP, y, left + bar_w - x - PAD + GAP, cards_h)
    if narrow:
        send = Rect2(left, y + cards_h + GAP, bar_w, SEND_H)
    send_button.set_meta("room", send)
    _place_send()
    _place_popup()
    _place_end()
    _sync_say()
    aim.queue_redraw()


## At the left of their row, so that the acorns stay in one place whatever the numbers are.
## The title shares the row on a wide screen, and gives way to long numbers.
func _place_counters() -> void:
    var row: Rect2 = counters.get_meta("row", Rect2())
    counters.reset_size()
    title.visible = true
    if row.position.y == title.position.y:
        var taken := title.size.x + PAD
        title.visible = counters.size.x <= row.size.x - taken - PAD
        if title.visible:
            row = row.grow_side(SIDE_LEFT, -taken)
    counters.size.y = row.size.y
    counters.position = row.position.round()


func _place_send() -> void:
    var room: Rect2 = send_button.get_meta("room", Rect2())
    var again := 0.0
    if again_button.visible:
        again = maxf(124.0, again_button.get_combined_minimum_size().x)
        again_button.position = Vector2(room.end.x - again, room.position.y)
        again_button.size = Vector2(again, room.size.y)
        again += GAP
    send_button.position = room.position
    send_button.size = room.size - Vector2(again, 0)


## Over the piece, or under it where there is no room. Upright it would hide half of the
## field, and lies over the cards.
func _place_popup() -> void:
    if selected == null:
        return
    if _popup_room.has_area():
        popup.position = _popup_room.position
        popup.size = _popup_room.size
        return
    popup.reset_size()
    var by := stage.stretch() * StageScript.CELL
    var at := stage.position + selected.pos * by
    var field := Rect2(stage.position, stage.size)
    var place := Vector2(at.x - popup.size.x / 2.0, at.y - 1.7 * by - popup.size.y)
    if place.y < field.position.y:
        place.y = at.y + 0.9 * by
    place.y = clampf(place.y, field.position.y, maxf(field.position.y, field.end.y - popup.size.y))
    place.x = clampf(place.x, field.position.x, field.end.x - popup.size.x)
    popup.position = place.round()


func _place_end() -> void:
    if not end_card.visible:
        return
    end_card.reset_size()
    end_card.position = (stage.position + (stage.size - end_card.size) / 2.0).round()
