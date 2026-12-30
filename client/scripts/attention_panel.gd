extends "res://scripts/parchment_window.gd"

## The window "For your attention" (LLM-1642): what needs the player, one line for
## each thing, like the notifications of a phone. A press on a line opens the thing.
## His letters are one of the lines and open in this window too: first the list of
## them, then one letter with its whole text.
##
## attention.gd holds the list and the letters and talks to the engine; this shows
## them, and says what was really on the screen (`on_screen`), because only that
## counts as seen or read. The parchment itself is in parchment_window.gd.

## A line that opens a place: show this tile.
signal place_pressed(tile: Vector2i)
## The line of the villages that ask to join: coordinator_panel.gd shows them (LLM-1638).
signal requests_pressed

const ICONS := preload("res://assets/fonts/lucide.ttf")
const ICON_KEPT := 0xE060     # bookmark

enum Page { LIST, LETTERS, LETTER }

## A letter's title can be long.
const LETTER_TITLE := 20
const LETTER_PICTURE_SIDE := 32
const LETTER_LINE_HEIGHT := 56.0
## How much of its picture a letter has that was read.
const READ_PICTURE := 0.45

## The list and the letters (attention.gd), set before the window is in the tree.
var attention: Node = null

## The open letter, as it was last told. It stays on the screen when it is pushed out.
var letter: Dictionary = {}
var letter_gone := false

var line_rows: VBoxContainer = null
var letter_rows: VBoxContainer = null
var body_label: Label = null
var keep_button: Button = null

## The place in the letters that is kept while new lines are laid out, and which
## asking for it counts.
var _kept_place: Array = []
var _places_asked := 0
var _refused := ""


func _ready() -> void:
    super()
    attention.changed.connect(_on_changed)
    attention.letters_changed.connect(_on_letters_changed)
    attention.keep_refused.connect(_on_keep_refused)


func _build_pages() -> void:
    line_rows = _rows()
    _column.add_child(_scroll(Page.LIST, line_rows))
    letter_rows = _rows()
    _column.add_child(_scroll(Page.LETTERS, letter_rows))
    body_label = _label("", 19, COLOR_INK)
    body_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    body_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    var margins := StyleBoxEmpty.new()
    margins.content_margin_left = _px(10)
    margins.content_margin_right = _px(10)
    margins.content_margin_bottom = _px(12)
    body_label.add_theme_stylebox_override("normal", margins)
    _column.add_child(_scroll(Page.LETTER, body_label))


func _build_buttons() -> void:
    var buttons := HBoxContainer.new()
    buttons.alignment = BoxContainer.ALIGNMENT_CENTER
    buttons.add_theme_constant_override("separation", _px(16))
    _column.add_child(buttons)
    back_button = _button(back)
    buttons.add_child(back_button)
    keep_button = _button(func() -> void:
        _refused = ""
        attention.keep_letter(str(letter.get("id", "")), not bool(letter.get("kept", false))))
    buttons.add_child(keep_button)


# --- open and close ---

func open() -> void:
    if visible or not attention.known:
        return
    _open_on(Page.LIST)


func close() -> void:
    if not visible:
        return
    letter = {}
    attention.close_letters()
    super()


## From a letter to the letters, and from them to the list.
func back() -> void:
    match page:
        Page.LETTER:
            _show_page(Page.LETTERS)
        Page.LETTERS:
            attention.close_letters()
            _show_page(Page.LIST)
        _:
            close()


func show_letters() -> void:
    attention.open_letters()
    scrolls[Page.LETTERS].scroll_vertical = 0
    _show_page(Page.LETTERS)


func show_letter(id: String) -> void:
    var one: Dictionary = attention.letter(id)
    if one.is_empty():
        return
    letter = one
    letter_gone = false
    _refused = ""
    scrolls[Page.LETTER].scroll_vertical = 0
    _show_page(Page.LETTER)


## What a line opens, or an invalid Callable: then it cannot be pressed. A new kind
## of thing is connected here.
func _opens(target) -> Callable:
    if not target is Dictionary:
        return Callable()
    match str(target.get("what", "")):
        "letters":
            return show_letters
        "join_requests":
            return requests_pressed.emit
        "place":
            if target.get("x") != null and target.get("y") != null:
                var tile := Vector2i(int(target["x"]), int(target["y"]))
                return func() -> void: place_pressed.emit(tile)
    return Callable()


# --- what was shown ---

func _process(delta: float) -> void:
    if page == Page.LETTER and keep_button.disabled == attention.can_keep():
        _fill_foot()
    super(delta)


func _page_shown() -> void:
    match page:
        Page.LIST:
            attention.list_shown()
        Page.LETTERS:
            attention.letters_shown()
        Page.LETTER:
            attention.read_letter(str(letter.get("id", "")))


# --- the pages ---

func _on_changed() -> void:
    if not visible:
        return
    if not attention.known:
        close()
        return
    if page == Page.LIST:
        _fill_list()
    # Something new can have come into a line that looks the same.
    if page != Page.LETTER:
        _to_tell = SHOWN_FRAMES


func _on_letters_changed() -> void:
    if not visible:
        return
    if page == Page.LETTERS:
        _fill_letters()
    elif page == Page.LETTER:
        var now: Dictionary = attention.letter(str(letter.get("id", "")))
        letter_gone = now.is_empty()
        if not letter_gone:
            letter = now
        _fill_foot()


func _on_keep_refused(id: String, sentence: String) -> void:
    if visible and page == Page.LETTER and id == str(letter.get("id", "")):
        _refused = sentence
        _fill_foot()


func _show_page(which: int) -> void:
    super(which)
    _kept_place = []
    _places_asked += 1
    foot_label.visible = page == Page.LETTER
    keep_button.visible = page == Page.LETTER
    when_label.visible = page == Page.LETTER
    back_button.visible = page != Page.LIST
    back_button.text = "All letters" if page == Page.LETTER else "Back"
    title_label.add_theme_font_size_override("font_size", _px(LETTER_TITLE if page == Page.LETTER else TITLE))
    _fit()
    match page:
        Page.LIST:
            title_label.text = "For your attention"
            _fill_list()
        Page.LETTERS:
            title_label.text = "Your letters"
            _fill_letters()
        Page.LETTER:
            title_label.text = str(letter.get("title", ""))
            when_label.text = _when(letter)
            body_label.text = str(letter.get("body", ""))
            _fill_foot()


func _refill() -> void:
    match page:
        Page.LIST:
            _fill_list()
        Page.LETTERS:
            _fill_letters()


func _fill_list() -> void:
    var rows: Array = attention.lines.map(func(line: Dictionary) -> Dictionary:
        return {"kind": str(line.get("kind", "")), "title": str(line.get("title", "")), "text": str(line.get("text", "")),
            "waits": bool(line.get("waits", false)), "opens": line.get("opens"), "when": _when(line)})
    if not _redraw(Page.LIST, line_rows, rows):
        return
    for row in rows:
        line_rows.add_child(_thing(row))
    if rows.is_empty():
        line_rows.add_child(_sentence("Nothing needs your attention."))


func _fill_letters() -> void:
    var words := ""
    if attention.letters_failed:
        words = "Your letters could not be fetched. Trying again."
    elif not attention.letters_known:
        words = "Fetching your letters."
    elif attention.letters.is_empty():
        words = "You have no letters."
    # Not while they are on the way: those of the last time may be older.
    var rows: Array = [words] if words != "" else attention.letters.map(func(one: Dictionary) -> Dictionary:
        return {"id": str(one.get("id", "")), "title": str(one.get("title", "")), "body": str(one.get("body", "")),
            "read": bool(one.get("read", false)), "kept": bool(one.get("kept", false)), "when": _when(one)})
    var anchors := _anchors()
    if not _redraw(Page.LETTERS, letter_rows, rows):
        return
    if words != "":
        letter_rows.add_child(_sentence(words))
        return
    for row in rows:
        letter_rows.add_child(_letter_line(row))
    _stay_at(anchors)
    _to_tell = SHOWN_FRAMES


## The letters from the top of what shows on, each with how far it is scrolled past;
## [] at the top of the list.
func _anchors() -> Array:
    # The last new lines have no places yet: what was kept for them counts still.
    if not _kept_place.is_empty():
        return _kept_place
    var at: int = scrolls[Page.LETTERS].scroll_vertical
    if at <= 0:
        return []
    return letter_rows.get_children().filter(func(row: Control) -> bool:
        return row.has_meta("id") and row.position.y + row.size.y > at).map(func(row: Control) -> Dictionary:
            return {"id": row.get_meta("id"), "past": at - row.position.y})


## New letters come in at the top: what the player looks at stays where it is.
func _stay_at(anchors: Array) -> void:
    if anchors.is_empty():
        return
    _kept_place = anchors
    _places_asked += 1
    var asked := _places_asked
    # The new lines have their places once they are laid out.
    await get_tree().process_frame
    if asked != _places_asked:
        return
    _kept_place = []
    var rows := {}
    for row in letter_rows.get_children():
        rows[row.get_meta("id", "")] = row
    for anchor in anchors:
        # The first of them can have been pushed out.
        if rows.has(anchor["id"]):
            scrolls[Page.LETTERS].scroll_vertical = roundi(rows[anchor["id"]].position.y + anchor["past"])
            return


func _fill_foot() -> void:
    var kept := bool(letter.get("kept", false))
    keep_button.visible = not letter_gone
    keep_button.text = "Let it go" if kept else "Keep"
    keep_button.disabled = not attention.can_keep()
    foot_label.add_theme_color_override("font_color", COLOR_RUBRIC if _refused != "" else COLOR_FADED)
    if letter_gone:
        foot_label.text = "This letter is no longer among your letters."
    elif _refused != "":
        foot_label.text = _refused
    elif attention.asleep.call():
        foot_label.text = "You are asleep. You can keep a letter when you are awake."
    elif kept:
        foot_label.text = "You keep this letter. It stays until you let it go."
    else:
        foot_label.text = "When you have too many letters, the oldest go. A letter that you keep stays."


# --- the lines ---

## One thing that needs the player: its picture, what it is, and since when.
func _thing(row: Dictionary) -> Control:
    var line := _line(LINE_HEIGHT, _opens(row["opens"]))
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", _px(12))
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(box)
    box.add_child(_picture(row["kind"], PICTURE_SIDE))
    var words := _words()
    box.add_child(words)
    words.add_child(_wrapped(_label(row["title"], 19, COLOR_INK if row["waits"] else COLOR_FADED)))
    words.add_child(_under(_wrapped(_label(row["text"], 15, COLOR_FADED)), row["when"]))
    return line


## A letter in the list: dark ink until it was read, then faded.
func _letter_line(row: Dictionary) -> Control:
    var line := _line(LETTER_LINE_HEIGHT, show_letter.bind(row["id"]))
    line.set_meta("id", row["id"])
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", _px(12))
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(box)
    var picture := _picture("letters", LETTER_PICTURE_SIDE)
    if row["read"]:
        picture.modulate.a = READ_PICTURE
    box.add_child(picture)
    var words := _words()
    box.add_child(words)
    words.add_child(_one_line(_label(row["title"], 18, COLOR_FADED if row["read"] else COLOR_INK)))
    # The first words of it, on one line.
    var text := _one_line(_label(" ".join(row["body"].left(160).split("\n", false)), 14, COLOR_FADED))
    var mark: Label = null
    if row["kept"]:
        mark = _label(String.chr(ICON_KEPT), 14, COLOR_RUBRIC, ICONS)
        mark.name = "Kept"
    words.add_child(_under(text, row["when"], mark))
    return line
