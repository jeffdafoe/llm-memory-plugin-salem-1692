extends "res://scripts/parchment_window.gd"

## The window "Connect villages" (LLM-1638), for the admins of a village. With it the
## village joins a coordinator by its address, and leaves it: the first page shows the
## engine's sentence about how it stands, the code to send, and what can be done now.
##
## In the village on the coordinator's own server it also shows the villages that ask to
## join, to approve or refuse them. The line about them in "For your attention" opens
## that page.
##
## coordinator.gd holds the state and talks to the engine. The names and addresses of
## villages come from strangers: only Labels, and through plain().

## Back from the villages that ask to join to the list "For your attention".
signal back_to_attention

enum Page { STANDS, LEAVE, REQUESTS, REQUEST }

const PhoneKeyboard := preload("res://scripts/phone_keyboard.gd")

const NAME := "Connect villages"
const EXAMPLE := "world.example.com"
const COMPARE := "Compare this code before you approve"
const HOW_TO_COMPARE := "The owner of the village sees a code too. Ask them which one it is. Approve only if both codes are the same. If they differ, refuse: somebody else may be using the name."
const NAME_MOST := 40
## In the list. On its own page an address is whole, because the admin judges by it.
const ADDRESS_MOST := 120
const ADDRESS_WHOLE := 2000
const WARNING_MOST := 400
const CODE_SIZE := 32
## The title of a page about a village can be long.
const LONG_TITLE := 20
## A second press of the same finger must not hit what has just come under it: so long a
## new page takes no press, in seconds.
const HOLD_PAGE := 0.6
## So long the buttons are off when the request was changed while it was read.
const HOLD_CHANGED := 3.0

## The state (coordinator.gd), set before the window is in the tree.
var coordinator: Node = null

var message_label: Label = null
var address_field: LineEdit = null
var code_box: PanelContainer = null
var code_label: Label = null
var people_rows: VBoxContainer = null
var asking_rows: VBoxContainer = null
var leave_label: Label = null
var request_rows: VBoxContainer = null
var one_rows: VBoxContainer = null
## The two buttons of a page: what goes on, and what ends something.
var go_button: Button = null
var end_button: Button = null

## The request on the page, as it was last told. It stays when it is gone.
var one: Dictionary = {}
var one_gone := false

## Opened from "For your attention": back leads there.
var _from_attention := false
## The page of the only request, which came in place of the list.
var _in_place_of_list := false
## The list waits for the first answer, and then for the only request in it.
var _only_one := false
## coordinator.told when the window opened; -1 once it has told more.
var _told_before := -1
## What was decided last, for the page with the list.
var _decided := ""
var _changed_now := false
## The coordinator's answer that was on the screen, for when the window closes.
var _shown_answer := ""
## Before these times (in ms) no press counts, and the buttons are off.
var _held_until := 0
var _off_until := 0
var _buttons_on := false
var _may_ask := false


func _ready() -> void:
    super()
    coordinator.changed.connect(_on_changed)
    coordinator.decided.connect(_on_decided)


func _build_pages() -> void:
    var stands := _page_column(Page.STANDS)
    message_label = _wrapped(_label("", 19, COLOR_INK))
    message_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    stands.add_child(message_label)
    code_label = _code()
    code_box = _inset([code_label])
    stands.add_child(code_box)
    address_field = _field()
    stands.add_child(address_field)
    people_rows = _rows()
    stands.add_child(people_rows)
    asking_rows = _rows()
    stands.add_child(asking_rows)

    leave_label = _wrapped(_label("", 19, COLOR_INK))
    leave_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    _page_column(Page.LEAVE).add_child(leave_label)

    request_rows = _page_column(Page.REQUESTS)
    request_rows.add_theme_constant_override("separation", 0)
    one_rows = _page_column(Page.REQUEST)


func _page_column(of_page: Page) -> VBoxContainer:
    var column := _rows()
    column.add_theme_constant_override("separation", _px(12))
    # Clear of the torn edge, and of the buttons.
    var margins := MarginContainer.new()
    margins.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    for side in ["left", "right", "bottom"]:
        margins.add_theme_constant_override("margin_" + side, _px(8))
    margins.add_child(column)
    _column.add_child(_scroll(of_page, margins))
    return column


func _build_buttons() -> void:
    var buttons := HBoxContainer.new()
    buttons.alignment = BoxContainer.ALIGNMENT_CENTER
    buttons.add_theme_constant_override("separation", _px(16))
    _column.add_child(buttons)
    go_button = _button(_go)
    buttons.add_child(go_button)
    end_button = _button(_end)
    buttons.add_child(end_button)
    # On a line of its own: three buttons are too wide for a phone.
    back_button = _button(back)
    back_button.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    _column.add_child(back_button)


func _field() -> LineEdit:
    var field := LineEdit.new()
    field.placeholder_text = EXAMPLE
    field.max_length = 300
    field.alignment = HORIZONTAL_ALIGNMENT_CENTER
    field.virtual_keyboard_type = LineEdit.KEYBOARD_TYPE_URL
    field.add_theme_font_override("font", ThemeDB.fallback_font)
    field.add_theme_font_size_override("font_size", _px(17))
    field.add_theme_color_override("font_color", COLOR_INK)
    field.add_theme_color_override("font_uneditable_color", COLOR_FADED)
    field.add_theme_color_override("font_placeholder_color", Color(COLOR_FADED, 0.6))
    field.add_theme_color_override("caret_color", COLOR_INK)
    field.add_theme_color_override("selection_color", Color(COLOR_RULE, 0.35))
    for state in ["normal", "read_only"]:
        field.add_theme_stylebox_override(state, _inset_box(Color(COLOR_RULE, 0.8)))
    field.add_theme_stylebox_override("focus", _inset_box(COLOR_INK))
    field.text_changed.connect(func(_text: String) -> void: _fill_buttons())
    field.text_submitted.connect(func(_text: String) -> void: _go())
    return field


# --- open and close ---

func open() -> void:
    if visible or not coordinator.admin:
        return
    _from_attention = false
    _open_fresh(Page.STANDS)


## The villages that ask to join; when it is only one, that one.
func open_requests() -> void:
    if visible or not coordinator.admin:
        return
    _from_attention = true
    _only_one = true
    _open_fresh(Page.REQUESTS)
    _show_the_only_one()


func _open_fresh(which: Page) -> void:
    coordinator.forget_problem()
    _decided = ""
    _told_before = coordinator.told
    _open_on(which)
    coordinator.refresh()


func close() -> void:
    if not visible:
        return
    if _shown_answer == coordinator.which_answer():
        coordinator.seen()
    _shown_answer = ""
    one = {}
    _only_one = false
    _in_place_of_list = false
    address_field.text = ""
    super()


## Logout: nothing is sent for this login any more.
func reset() -> void:
    _shown_answer = ""
    super()


func back() -> void:
    match page:
        Page.REQUEST when not _in_place_of_list:
            _turn_to(Page.REQUESTS)
        Page.LEAVE:
            _turn_to(Page.STANDS)
        Page.REQUESTS when not _from_attention:
            _turn_to(Page.STANDS)
        Page.STANDS:
            close()
        _:
            close()
            back_to_attention.emit()


## Another page, by a press: what was said on the last one goes.
func _turn_to(which: Page) -> void:
    coordinator.forget_problem()
    _decided = ""
    _show_page(which)


func show_request(code: String) -> void:
    var found: Dictionary = coordinator.request(code)
    if found.is_empty():
        return
    one = found
    one_gone = false
    _only_one = false
    _in_place_of_list = false
    _changed_now = false
    scrolls[Page.REQUEST].scroll_vertical = 0
    _turn_to(Page.REQUEST)


func _show_the_only_one() -> void:
    if not _only_one or not coordinator.known:
        return
    _only_one = false
    var asking: Array = coordinator.requests()
    if asking.size() == 1:
        show_request(str(asking[0].get("code", "")))
        _in_place_of_list = true


# --- what the buttons do ---

func _go() -> void:
    if go_button.disabled or not _can_press():
        return
    match page:
        Page.STANDS:
            _decided = ""
            match coordinator.stands():
                "none":
                    coordinator.join(address_field.text.strip_edges())
                "lost":
                    coordinator.join(coordinator.host())
                _:
                    coordinator.ask_again()
        Page.REQUEST:
            _decide(true)


func _end() -> void:
    if not _can_press():
        return
    match page:
        Page.STANDS:
            if coordinator.stands() == "joined":
                _turn_to(Page.LEAVE)
            else:
                coordinator.leave()
        Page.LEAVE:
            _turn_to(Page.STANDS)
            coordinator.leave()
        Page.REQUEST:
            _decide(false)


func _decide(approve: bool) -> void:
    _changed_now = false
    coordinator.decide(_name_of(one), str(one.get("code", "")), approve, str(one.get("known", "")))


func _can_press() -> bool:
    return _are_on() and Time.get_ticks_msec() >= _held_until


func _are_on() -> bool:
    return coordinator.busy == "" and Time.get_ticks_msec() >= _off_until


func _process(delta: float) -> void:
    if _buttons_on != _are_on():
        _fill_buttons()
    # A village that was refused can ask again from now on, and the engine has other words.
    if not _may_ask and _can_ask_again():
        _fill()
        coordinator.refresh()
    super(delta)


func _page_shown() -> void:
    if page == Page.STANDS and coordinator.known:
        _shown_answer = coordinator.which_answer()


# --- the pages ---

func _on_changed() -> void:
    if not visible:
        return
    if not coordinator.admin:
        close()
        return
    if _told_before >= 0 and coordinator.told > _told_before:
        _told_before = -1
        # What was shown at once was from before: begin again with who asks now.
        if page == Page.REQUEST and _in_place_of_list and coordinator.request(str(one.get("code", ""))).is_empty():
            _only_one = true
            _show_page(Page.REQUESTS)
            _show_the_only_one()
            return
    if page == Page.REQUEST:
        _follow_request()
    elif page == Page.LEAVE and coordinator.stands() != "joined":
        _show_page(Page.STANDS)
        return
    elif page == Page.REQUESTS and _only_one and coordinator.known:
        _show_the_only_one()
    _fill()
    if page == Page.STANDS and coordinator.unread():
        _to_tell = SHOWN_FRAMES


## The open request changed, or was answered by somebody else.
func _follow_request() -> void:
    if not coordinator.known or coordinator.busy != "":
        return
    var now: Dictionary = coordinator.request(str(one.get("code", "")))
    one_gone = now.is_empty()
    if one_gone:
        return
    if str(now.get("known", "")) != str(one.get("known", "")):
        # Not under a finger that is on its way to Approve.
        _changed_now = true
        _off_until = Time.get_ticks_msec() + int(HOLD_CHANGED * 1000.0)
    one = now


func _on_decided(with_code: String, village: String, approved: bool) -> void:
    # He can have gone on to another village meanwhile.
    var here := page == Page.REQUEST and str(one.get("code", "")) == with_code
    if not visible or not here and page != Page.REQUESTS:
        return
    if here:
        _show_page(Page.REQUESTS)
    if approved:
        _decided = "%s is approved. It connects by itself in a moment." % village
    else:
        _decided = "%s is refused. It can ask again in a day." % village
    _fill()


func _show_page(which: int) -> void:
    super(which)
    _held_until = Time.get_ticks_msec() + int(HOLD_PAGE * 1000.0)
    _off_until = 0
    title_label.add_theme_font_size_override("font_size", _px(TITLE if page == Page.STANDS else LONG_TITLE))
    when_label.visible = false
    back_button.visible = page != Page.STANDS
    _keys_share = 0.0
    _fit()
    _fill()


func _refill() -> void:
    _fill()


func _fill() -> void:
    _may_ask = _can_ask_again()
    match page:
        Page.STANDS:
            _fill_stands()
        Page.LEAVE:
            title_label.text = "Leave %s?" % coordinator.host()
            leave_label.text = _what_leaving_does()
        Page.REQUESTS:
            _fill_requests()
        Page.REQUEST:
            _fill_one()
    _fill_foot()
    _fill_buttons()


func _fill_stands() -> void:
    title_label.text = NAME
    if coordinator.known:
        message_label.text = coordinator.message()
    elif coordinator.failed:
        message_label.text = "This could not be read. Trying again."
    else:
        message_label.text = "Asking how this village stands."
    code_label.text = coordinator.code()
    code_box.visible = code_label.text != ""
    address_field.visible = coordinator.stands() == "none"
    address_field.editable = coordinator.busy == ""

    var people: Array = coordinator.leaving() + coordinator.travelers
    var sentences := people.map(_where_is)
    if _redraw(Page.STANDS, people_rows, sentences):
        for sentence in sentences:
            var words := _wrapped(_label(sentence, 17, COLOR_INK, _italic))
            words.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
            people_rows.add_child(words)
    people_rows.visible = not people.is_empty()

    asking_rows.visible = coordinator.lets_others_in()
    var asking: Array = coordinator.requests()
    if _redraw(-1, asking_rows, asking.map(_name_of)):
        if asking.is_empty():
            asking_rows.add_child(_sentence("No village asks to join now."))
        else:
            asking_rows.add_child(_thing(_who_asks(asking), "Approve or refuse.", "", _turn_to.bind(Page.REQUESTS)))
    # The phone's own keyboard comes up over the lower part of the screen.
    var keys := PhoneKeyboard.GUESS_SHARE if address_field.visible and OrientationGuard.is_touch() else 0.0
    if keys != _keys_share:
        _keys_share = keys
        _fit()


func _where_is(person: Dictionary) -> String:
    var who := plain(person["name"], NAME_MOST)
    var village := plain(person["village"], NAME_MOST)
    if person["guest"]:
        return "%s of %s is a guest here." % [who, village]
    return "%s is in %s." % [who, village]


func _what_leaving_does() -> String:
    var words := ""
    var people: Array = coordinator.between()
    if not people.is_empty():
        words = " ".join(people.map(_where_is)) + "\n"
        words += "Whoever travels is called home first.\n\n"
    words += "All roads to other villages are impassable then. To come back, this village has to ask again, and the owner of %s has to approve it." % coordinator.host()
    if coordinator.lets_others_in():
        words += "\n\nThis is also the village where you approve others for %s. Nobody can do that in the game then." % coordinator.host()
    return words


func _who_asks(asking: Array) -> String:
    if asking.size() == 1:
        return "%s would like to join your coordinator" % _name_of(asking[0])
    return "%d villages would like to join your coordinator" % asking.size()


func _fill_requests() -> void:
    var asking: Array = coordinator.requests()
    title_label.text = "Your coordinator" if asking.is_empty() else _who_asks(asking)
    var rows: Array = asking.map(func(request: Dictionary) -> Dictionary:
        return {"code": str(request.get("code", "")), "name": _name_of(request), "address": _address_of(request),
            "when": ago(str(request.get("since", "")), clock.call(), bias.call())})
    var words := ""
    if not coordinator.known:
        words = "This could not be read. Trying again." if coordinator.failed else "Asking who would like to join."
    elif not coordinator.lets_others_in():
        words = "There is no connection to the coordinator now, so nobody can say who asks. " + coordinator.message()
    elif asking.is_empty():
        words = "No village asks to join now."
    if not _redraw(Page.REQUESTS, request_rows, [words] if words != "" else rows):
        return
    if words != "":
        request_rows.add_child(_sentence(words))
        return
    for row in rows:
        request_rows.add_child(_thing(row["name"], row["address"], row["when"], show_request.bind(row["code"])))


func _fill_one() -> void:
    var village := _name_of(one)
    title_label.text = "%s would like to join your coordinator" % village
    var since := str(one.get("since", ""))
    var facts := [["Village", village], ["Address", _address_of(one, ADDRESS_WHOLE)], ["Waiting since", _at_and_ago(since)]]
    var warning := plain(str(one.get("warning", "")), WARNING_MOST)
    # The two have the same key, so there is nothing to compare.
    var code := "" if str(one.get("known", "")) == "same_key" else str(one.get("code", ""))
    if not _redraw(Page.REQUEST, one_rows, [facts, warning, code]):
        return
    var grid := GridContainer.new()
    grid.columns = 2
    grid.add_theme_constant_override("h_separation", _px(14))
    grid.add_theme_constant_override("v_separation", _px(2))
    one_rows.add_child(grid)
    for fact in facts:
        var what := _label(fact[0], 16, COLOR_FADED, _italic)
        what.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
        grid.add_child(what)
        var value := _label(fact[1], 17, COLOR_INK)
        # An address has no spaces to break at.
        value.autowrap_mode = TextServer.AUTOWRAP_ARBITRARY if fact[0] == "Address" else TextServer.AUTOWRAP_WORD_SMART
        value.size_flags_horizontal = Control.SIZE_EXPAND_FILL
        grid.add_child(value)
    if warning != "":
        var words := _wrapped(_label(warning, 17, COLOR_RUBRIC))
        words.name = "Warning"
        one_rows.add_child(words)
    if code != "":
        var number := _code()
        number.text = code
        var box := _inset([_centred(COMPARE, 16), number, _centred(HOW_TO_COMPARE, 15)])
        box.name = "Code"
        one_rows.add_child(box)


func _fill_foot() -> void:
    var words := ""
    var color := COLOR_FADED
    if coordinator.busy != "":
        words = "One moment. This can take some seconds."
    elif shows_problem():
        words = coordinator.whole_problem() if page == Page.REQUESTS else coordinator.problem
        color = COLOR_RUBRIC
    elif page == Page.REQUESTS:
        words = _decided
        color = COLOR_INK
    elif page == Page.REQUEST and one_gone:
        words = "This request is not there any more. It was answered, or called off."
    elif page == Page.REQUEST and _changed_now:
        words = "This request has just changed. Please read it again."
        color = COLOR_RUBRIC
    elif page == Page.STANDS and coordinator.stands() == "declined" and not _may_ask:
        words = "This village can ask again in %s." % how_long(coordinator.ask_again_at() - clock.call())
    elif page == Page.STANDS and coordinator.leaves_until() > clock.call():
        words = "It is done in %s at the latest." % how_long(coordinator.leaves_until() - clock.call())
    foot_label.text = words
    foot_label.visible = words != ""
    foot_label.add_theme_color_override("font_color", color)


## The last refusal is for this page: not that of another village that asks to join.
func shows_problem() -> bool:
    if not visible or coordinator.problem == "":
        return false
    match page:
        Page.REQUESTS:
            return true
        Page.REQUEST:
            return coordinator.about == str(one.get("code", ""))
    return coordinator.about == ""


## Which buttons a page has, and whether they work now.
func _fill_buttons() -> void:
    var go := ""
    var end := ""
    match page:
        Page.STANDS when coordinator.known:
            match coordinator.stands():
                "none":
                    go = "Ask to join"
                "asking":
                    end = "Call it off"
                "joined":
                    end = "Leave"
                "declined", "ended", "unanswered":
                    go = "Ask again"
                    end = "Leave"
                "lost":
                    go = "Join again"
                    end = "Leave"
        Page.LEAVE:
            end = "Leave"
        Page.REQUEST when not one_gone:
            go = "Approve"
            end = "Refuse"
    back_button.text = "Stay" if page == Page.LEAVE else "Back"
    _buttons_on = _are_on()
    go_button.text = go
    go_button.visible = go != ""
    go_button.disabled = not _buttons_on or go == "Ask again" and not _may_ask \
        or go == "Ask to join" and address_field.text.strip_edges() == ""
    end_button.text = end
    end_button.visible = end != ""
    end_button.disabled = not _buttons_on


func _can_ask_again() -> bool:
    return clock.call() >= coordinator.ask_again_at()


# --- the parts ---

## A line of the list, with the scroll of all that passes between villages.
func _thing(title: String, text: String, when: String, act: Callable) -> Control:
    var line := _line(LINE_HEIGHT, act)
    var box := HBoxContainer.new()
    box.add_theme_constant_override("separation", _px(12))
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    line.add_child(box)
    box.add_child(_picture("join_requests", PICTURE_SIDE))
    var words := _words()
    box.add_child(words)
    words.add_child(_wrapped(_label(title, 19, COLOR_INK)))
    words.add_child(_under(_one_line(_label(text, 15, COLOR_FADED)), when))
    return line


func _centred(words: String, size: int) -> Label:
    var label := _wrapped(_label(words, size, COLOR_INK))
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    return label


## In the plain font: in the village's font a 1 looks like an I.
func _code() -> Label:
    var spaced := FontVariation.new()
    spaced.base_font = ThemeDB.fallback_font
    spaced.spacing_glyph = _px(4)
    var label := _label("", CODE_SIZE, COLOR_INK, spaced)
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    return label


func _inset(parts: Array) -> PanelContainer:
    var inset := PanelContainer.new()
    inset.mouse_filter = Control.MOUSE_FILTER_IGNORE
    inset.add_theme_stylebox_override("panel", _inset_box(Color(COLOR_RULE, 0.8)))
    var column := _rows()
    column.mouse_filter = Control.MOUSE_FILTER_IGNORE
    column.add_theme_constant_override("separation", _px(4))
    inset.add_child(column)
    for part in parts:
        column.add_child(part)
    return inset


func _inset_box(edge: Color) -> StyleBoxFlat:
    var box := StyleBoxFlat.new()
    box.bg_color = Color(COLOR_RULE, 0.14)
    box.border_color = edge
    box.set_border_width_all(1)
    box.set_corner_radius_all(3)
    box.content_margin_left = _px(14)
    box.content_margin_right = _px(14)
    box.content_margin_top = _px(8)
    box.content_margin_bottom = _px(8)
    return box


func _fit() -> void:
    super()
    address_field.custom_minimum_size.y = maxf(_tap(), _px(42))


func _name_of(request: Dictionary) -> String:
    return plain(str(request.get("name", "")), NAME_MOST)


func _address_of(request: Dictionary, most := ADDRESS_MOST) -> String:
    return plain(str(request.get("address", "")), most)


## A stranger's words on one line: without control letters and those that turn the
## direction of a text, and not endless.
static func plain(text: String, most: int) -> String:
    var out := ""
    for letter in text:
        var code := letter.unicode_at(0)
        var bad := code < 32 or code >= 0x7F and code < 0xA0 or code == 0x061C or code == 0xFEFF \
            or code >= 0x200B and code <= 0x200F or code >= 0x2028 and code <= 0x202E or code >= 0x2060 and code <= 0x206F
        out += " " if bad else letter
    out = out.strip_edges()
    if out.length() > most:
        out = out.left(most - 1).strip_edges() + "…"
    return out


## "29 December, 9:12 am (4 hours ago)", in the time of this device.
func _at_and_ago(at: String) -> String:
    var then := Time.get_unix_time_from_datetime_string(at) if at != "" else 0
    if then <= 0:
        return ""
    var local := Time.get_datetime_dict_from_unix_time(then + bias.call() * 60)
    var hour: int = local["hour"]
    var day := GameMenu.date_line("%d-%d-%d" % [local["year"], local["month"], local["day"]])
    return "%s, %d:%02d %s (%s)" % [day, (hour + 11) % 12 + 1, local["minute"], "am" if hour < 12 else "pm", ago(at, clock.call(), bias.call())]


## "14 hours", never less than is left.
static func how_long(seconds: float) -> String:
    var minutes := ceili(seconds / 60.0)
    if minutes <= 1:
        return "a minute"
    if minutes < 60:
        return "%d minutes" % minutes
    var hours := ceili(minutes / 60.0)
    return "an hour" if hours == 1 else "%d hours" % hours
