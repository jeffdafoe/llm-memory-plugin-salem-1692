extends "res://scripts/parchment_window.gd"

## The story popup (LLM-893): a sheet of worn parchment for each step of the
## player's story. The engine keeps the story and says what the player has not
## seen yet (`unseen` in the story object of /pc/me and of the story_changed
## frame, in the order to show it); this shows one item at a time and says which
## was closed (seen → main.gd POSTs pc/story/seen).
##
## Kinds: offer (a new step), finish (a step done, with a wax seal and the
## Standing it gave), catch_up (steps the player had done before they were
## offered, in one sheet), omen (a scene, no title), rank and rank_down. A kind
## not known here still shows its title and text.
##
## It opens by itself, so it waits for a fit moment: `must_wait` (another window,
## asleep, a half-written line) holds it for as long as that lasts, `talk_fresh`
## (somebody has just spoken) only for TALK_WAIT_MAX, as a full Tavern never goes
## quiet. The next item follows on the same sheet at once.
##
## The parchment, the button and the keys are the frame's (parchment_window.gd). It has no
## cross, and a press beside it does nothing: a finish or an omen cannot be read again.
## The seal is our own.

const SEAL_PATH := "res://assets/ui/wax-seal.png"
## Screen px per art pixel of the seal.
const SEAL_PIXEL := 2

const FADE_SEC := 0.35
## The sheet comes unasked: a press already on its way must not close it.
const PRESS_GUARD_MSEC := 400
## How long talk alone may hold the sheet back, in seconds.
const TALK_WAIT_MAX := 60.0
## How long a closed item stays closed after the engine took it, in ms: a /pc/me
## answer sent before that still lists it. Not for good, as a rank's key comes
## back when the player falls and climbs again.
const CLOSED_KEEP_MSEC := 15000

## The player closed the item with this key: POST it.
signal seen(key: String)

## Asked before the sheet opens by itself; see the top.
var must_wait: Callable = Callable()
var talk_fresh: Callable = Callable()
## The time in ms. A test sets it.
var ticks: Callable = Time.get_ticks_msec

var turn_button: Button = null
## The item on the sheet; {} when closed.
var item: Dictionary = {}

var _text: RichTextLabel = null
var _text_scroll: ScrollContainer = null
var _queue: Array = []
var _mission: Dictionary = {}
## Key -> when the engine took it (ms), or -1 while it has not.
var _closed_keys: Dictionary = {}
var _sending: Dictionary = {}
var _talk_waited := 0.0
var _shown_msec := 0
var _tween: Tween = null


func _ready() -> void:
    wide = 500
    var side := _px(46)
    var end := _px(30)
    pads = Vector4(side, end, side, end)
    super()


func _build_contents() -> void:
    _text = RichTextLabel.new()
    _text.fit_content = true
    _text.scroll_active = false
    _text.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _text.mouse_filter = Control.MOUSE_FILTER_IGNORE
    _text.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    _text.add_theme_font_override("normal_font", _font)
    _text.add_theme_font_size_override("normal_font_size", _px(19))
    _text.add_theme_color_override("default_color", COLOR_INK)
    # Words too long for the screen scroll, so that the button, a phone's only way out, is
    # always on it.
    _text_scroll = _scroll(page, _text)
    _column.add_child(_text_scroll)
    turn_button = _button(turn_page)
    turn_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    _column.add_child(turn_button)


# --- the story ---

## The story object of /pc/me or of a story_changed frame. {} (no character, or
## /pc/me failed) empties the queue; a sheet already up stays, to be read.
func set_story(story: Dictionary) -> void:
    var mission = story.get("mission")
    _mission = mission if mission is Dictionary else {}
    var unseen = story.get("unseen")
    _queue = []
    _forget_old_closed()
    for entry in unseen if unseen is Array else []:
        if not entry is Dictionary:
            continue
        var key := str(entry.get("key", ""))
        if key == "":
            continue
        if _closed_keys.has(key):
            # The engine never got it: tell it again.
            if _closed_keys[key] < 0 and not _sending.has(key):
                _send(key)
            continue
        if key != str(item.get("key", "")):
            _queue.append(entry)
    _refresh_button()
    set_process(not visible and not _queue.is_empty())


## The engine's answer to `seen`. ok: it took the key.
func seen_answer(key: String, ok: bool) -> void:
    _sending.erase(key)
    if ok and _closed_keys.has(key):
        _closed_keys[key] = ticks.call()


func _send(key: String) -> void:
    _sending[key] = true
    seen.emit(key)


func _forget_old_closed() -> void:
    for key in _closed_keys.keys():
        if _closed_keys[key] >= 0 and ticks.call() - _closed_keys[key] > CLOSED_KEEP_MSEC:
            _closed_keys.erase(key)


func _process(delta: float) -> void:
    if visible or _queue.is_empty():
        set_process(false)
        return
    if must_wait.is_valid() and must_wait.call():
        return
    if _talk_waited < TALK_WAIT_MAX and talk_fresh.is_valid() and talk_fresh.call():
        _talk_waited += delta
        return
    _show(_queue.pop_front())


## The menu's row for the open step: what is not seen yet comes first, then the
## step itself, which was closed before and so is not sent again.
func open_mission() -> void:
    if visible:
        return
    if not _queue.is_empty():
        _show(_queue.pop_front())
    elif not _mission.is_empty():
        _show({"kind": "offer", "chapter": _mission.get("chapter", ""),
            "title": _mission.get("title", ""), "text": _mission.get("text", "")})


## The button and Escape: this item is read; the next one, or away.
func turn_page() -> void:
    if not visible or ticks.call() - _shown_msec < PRESS_GUARD_MSEC:
        return
    var key := str(item.get("key", ""))
    if key != "":
        _closed_keys[key] = -1
        _send(key)
    if _queue.is_empty():
        close()
    else:
        _show(_queue.pop_front())


func back() -> void:
    turn_page()


func _pressed_beside() -> void:
    pass


func close() -> void:
    item = {}
    _talk_waited = 0.0
    super()


## Logout, or the session ended: nothing of this player stays.
func reset() -> void:
    _queue = []
    _mission = {}
    _closed_keys = {}
    _sending = {}
    set_process(false)
    super()


func _show(entry: Dictionary) -> void:
    item = entry
    _shown_msec = ticks.call()
    _fill_page()
    if _tween != null:
        _tween.kill()
    _tween = create_tween()
    if visible:
        # The next page of the same sheet: only the words come up.
        _root.modulate.a = 1.0
        _column.modulate.a = 0.0
        _tween.tween_property(_column, "modulate:a", 1.0, FADE_SEC)
    else:
        _column.modulate.a = 1.0
        _root.modulate.a = 0.0
        _tween.tween_property(_root, "modulate:a", 1.0, FADE_SEC)
        _come_up()
    _fit()


# --- the page ---

func _fill_page() -> void:
    for part in _column.get_children():
        _column.remove_child(part)
        if part != turn_button and part != _text_scroll:
            part.queue_free()
    var chapter := str(item.get("chapter", ""))
    if chapter != "":
        _column.add_child(_centred(chapter, 17, COLOR_RUBRIC, _caps))
    var heading := heading_of(item)
    if heading != "":
        _column.add_child(_centred(heading, 30, COLOR_INK))
    _column.add_child(_ornament(70, 14))
    _write(str(item.get("text", "")))
    _text_scroll.scroll_vertical = 0
    _column.add_child(_text_scroll)
    var gain := int(item.get("standing_gain", 0))
    var kind := str(item.get("kind", ""))
    if kind in ["finish", "catch_up", "rank"]:
        _column.add_child(_seal_row(gain))
    else:
        var gap := Control.new()
        gap.custom_minimum_size.y = _px(4)
        _column.add_child(gap)
    _column.add_child(turn_button)
    _refresh_button()


## An item's heading. catch_up has no title of its own: it names the step when
## there was one, and its text lists them when there were more.
static func heading_of(entry: Dictionary) -> String:
    var title := str(entry.get("title", ""))
    var titles = entry.get("titles")
    if title == "" and titles is Array and titles.size() == 1:
        return str(titles[0])
    return title


func _refresh_button() -> void:
    turn_button.text = "Very well" if _queue.is_empty() else "Turn the page"


## The words, with a raised red initial, as a printed book opens a chapter.
func _write(text: String) -> void:
    # The big letter's own descent would push the second line down.
    var big := _px(40)
    var initial := FontVariation.new()
    initial.base_font = _font
    initial.spacing_bottom = roundi(_font.get_descent(_px(19)) - _font.get_descent(big))
    _text.clear()
    _text.push_font(initial, big)
    _text.push_color(COLOR_RUBRIC)
    # add_text, not BBCode: the words are the server's.
    _text.add_text(text.left(1))
    _text.pop()
    _text.pop()
    _text.add_text(text.substr(1))


func _seal_row(gain: int) -> HBoxContainer:
    var row := HBoxContainer.new()
    row.alignment = BoxContainer.ALIGNMENT_CENTER
    row.add_theme_constant_override("separation", _px(12))
    var seal := TextureRect.new()
    seal.texture = load(SEAL_PATH)
    seal.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
    seal.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
    seal.custom_minimum_size = seal.texture.get_size() * SEAL_PIXEL
    row.add_child(seal)
    if gain > 0:
        var words := _label("+%d Standing" % gain, 21, COLOR_RUBRIC, _italic)
        words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
        row.add_child(words)
    return row
