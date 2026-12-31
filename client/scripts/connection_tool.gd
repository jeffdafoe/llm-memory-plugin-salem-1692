extends VBoxContainer
## "Add village connection" in the editor (LLM-1626). A Road Sign at the end of a road leads
## to a village of another owner. The road opens when the other owner has placed a sign that
## leads here. A part of editor_panel.gd, in two places: this box, with a selected sign, says
## where it leads and how each connection stands, and catalog_box, above the catalog, has the
## button that places a sign.
##
## The engine knows it all (GET connections and roads, engine/sim/httpapi/village_connections.go
## and road_signs.go). No frame tells of a change, so an open box asks every few seconds. Where
## the sign leads comes with the sign itself (world.gd, the `sign` meta), which is never older
## than the answer to an order; how that stands comes from the list.
##
## Names, addresses and the coordinator's words come from other owners: only Labels, and
## through plain().

## Place a sign with the next press on the ground, or no more.
signal place_wanted(yes: bool)
## The window "Connect villages" (coordinator_panel.gd).
signal coordinator_wanted
## A question is open, or away again. The editor leaves the mouse alone meanwhile.
signal asking(open: bool)

const CoordinatorPanel := preload("res://scripts/coordinator_panel.gd")
const Attention := preload("res://scripts/attention.gd")

## The Road Sign of the catalog (migrations/LLM-1626-road-sign_up.sql).
const ROAD_SIGN := "16260000-0000-4000-8000-000000000001"
const ROUTE := "/api/village/"
const CONNECTIONS := "connections"
const ROADS := "roads"
const SET := "admin/object/set-leads-to"
const OPEN_AGAIN := "admin/connections/open-again"
const EVERY := 4.0
const TIMEOUT := 20.0
const NAME_MOST := 40
const ADDRESS_MOST := 60
const WORDS_MOST := 400
const NAMELESS := "A village without a name"
const NO_ANSWER := "No answer came, so it is not known whether that was done."
const NOT_READ := "The village did not answer. It is asked again in a moment."
const COLOR_GOOD := Color(0.62, 0.78, 0.42)
const COLOR_WAIT := Color(0.92, 0.78, 0.42)
const COLOR_BAD := Color(0.95, 0.55, 0.42)
## Without a road nothing closes when the sign goes, so nobody is asked.
const NO_ROAD := ["waiting", "parted", "unknown", "old_sign"]

## editor_panel.gd, for the look of a button.
var panel: Control = null
var world: Node = null
## Sends a request and calls answer(code, body) later; 0 is no answer. A test puts its own
## here.
var send: Callable = _send

## Above the catalog: the button, and what it has to say.
var catalog_box: VBoxContainer = null
var _place: Button = null
var _place_said: Label = null
var _to_coordinator: Button = null
var _placing := false

var _selected := false      # a sign is selected; it can still have no id
var _sign_id := ""
var _state := {}            # the last answer about the connections, {} for none yet
var _cannot_close := {}     # by the id of a sign: why nothing can lie across its road
var _failed := ""           # why the last reading failed, or ""
var _problem := ""          # why the last order was refused, or ""
var _busy := false          # an order is on its way
var _asked := 0             # counts the readings; an order makes one on its way old
var _reading := false
var _roads_asked := 0       # the same for the readings of cannot_close
var _reading_roads := false
var _told_meanwhile: Array = [] # [sign, its villages] of each change that was told while an order is on its way
var _session := 0           # grows at a logout
var _wants_to_place := false # the button was pressed, and the list is read first
var _told_no_place := false # and there was none: the reason stays below the button until there is
var _shown := ""            # what the box is built from, so that it stands still under a finger
var _question := 0          # counts the questions, as the sign can be another one by the answer
var _box: VBoxContainer = null # what _build makes anew
var _timer: Timer = null
var _confirm: ConfirmBox = null


func _init() -> void:
    catalog_box = VBoxContainer.new()


func _ready() -> void:
    size_flags_horizontal = Control.SIZE_EXPAND_FILL
    visible = false
    _box = VBoxContainer.new()
    _box.add_theme_constant_override("separation", 6)
    add_child(_box)
    _timer = Timer.new()
    _timer.wait_time = EVERY
    _timer.timeout.connect(_on_time)
    add_child(_timer)
    _timer.start()
    _confirm = ConfirmBox.new()
    add_child(_confirm)
    _confirm.opened.connect(func() -> void: asking.emit(true))
    _confirm.closed.connect(func() -> void: asking.emit(false))

    catalog_box.add_theme_constant_override("separation", 5)
    catalog_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _place = panel._make_tool_button("Add village connection")
    _place.pressed.connect(_on_place_pressed)
    catalog_box.add_child(_place)
    _place_said = _text(catalog_box, "", COLOR_WAIT, 13)
    _to_coordinator = panel._make_tool_button("Connect villages…")
    _to_coordinator.pressed.connect(func() -> void: coordinator_wanted.emit())
    catalog_box.add_child(_to_coordinator)
    _show_catalog_box()
    # The editor opens, or its catalog comes back.
    catalog_box.visibility_changed.connect(func() -> void:
        if catalog_box.is_visible_in_tree():
            refresh()
        else:
            _wants_to_place = false)


func _exit_tree() -> void:
    if catalog_box != null and catalog_box.get_parent() == null:
        catalog_box.queue_free()


# --- What is selected ---

## With each selected object. id is "" for one that was placed a moment ago. asset_id is ""
## when nothing is selected.
func show_selected(asset_id: String, object_id := "") -> void:
    var yes := is_for(asset_id, object_id)
    if object_id != _sign_id or not yes:
        _question += 1
        _problem = ""
        if _confirm != null and _confirm.visible:
            _confirm.close()
    _selected = yes
    _sign_id = object_id if yes else ""
    visible = yes
    if yes:
        _build()
        refresh()


## Every Road Sign, and any other signpost that leads somewhere already.
func is_for(asset_id: String, object_id: String) -> bool:
    return asset_id != "" and (asset_id == ROAD_SIGN or not _leads(object_id).is_empty())


## The sign was changed, here or by somebody else (world.gd object_sign_changed).
func on_sign_changed(object_id: String) -> void:
    if _busy:
        _told_meanwhile.append([object_id, _ids_of(_leads(object_id))])
    if _selected and object_id == _sign_id:
        _build()
        refresh()


## The villages of a sign as the sign has them: a list of {id, name}.
func _leads(object_id: String) -> Array:
    var node = world.placed_objects.get(object_id) if world != null and object_id != "" else null
    if node == null or not is_instance_valid(node) or not LookSpots.is_sign(node):
        return []
    var to = node.get_meta("sign").get("leads_to")
    return to.filter(func(one) -> bool: return one is Dictionary) if to is Array else []


## Logout: nothing of it stays.
func forget() -> void:
    _session += 1
    _forget_readings()
    _busy = false
    _state = {}
    _cannot_close = {}
    _failed = ""
    _problem = ""
    _wants_to_place = false
    _told_no_place = false
    _question += 1
    show_selected("")
    _show_catalog_box()


# --- To place a sign ---

func _on_place_pressed() -> void:
    if _placing:
        place_wanted.emit(false)
        return
    _wants_to_place = true
    _show_catalog_box()
    refresh()


## With each change of the editor's tool: whether it has the Road Sign on the pointer. Who
## has taken another tool does not want to place a sign any more.
func set_placing(yes: bool) -> void:
    _placing = yes
    _wants_to_place = false
    _show_catalog_box()


func _show_catalog_box() -> void:
    if _place == null:
        return
    _place.text = "Cancel" if _placing else "Add village connection"
    _to_coordinator.visible = false
    var said := ""
    if _placing:
        said = "Press the ground beside a road, near where it leaves the map. The sign goes there, and then you choose the village."
    elif _wants_to_place:
        said = "One moment…"
    elif _failed != "" and _told_no_place:
        said = _failed
    elif _told_no_place and not _has_list():
        said = _message()
        _to_coordinator.visible = _state.get("link", "") == "none"
    else:
        said = _who_wants()
    _place_said.text = said
    _place_said.visible = said != ""


## After each reading. An older list is not enough to place a sign.
func _answer_the_button() -> void:
    var there := _failed == "" and _has_list()
    var place := _wants_to_place and there
    if there:
        _told_no_place = false
    elif _wants_to_place:
        _told_no_place = true
    _wants_to_place = false
    _show_catalog_box()
    if place:
        place_wanted.emit(true)


## Who has placed a sign to us and has none from us.
func _who_wants() -> String:
    var names: Array = []
    for one in _rows("connections"):
        if one.get("state") == "wanted":
            names.append(_name(one))
    match names.size():
        0:
            return ""
        1:
            return "%s would like a connection." % names[0]
        2:
            return "%s and %s would like a connection." % names
    return "%s and %d other villages would like a connection." % [names[0], names.size() - 1]


# --- To read how it stands ---

func _on_time() -> void:
    # Above the catalog only while the owner waits for a list.
    if is_visible_in_tree() or _told_no_place and catalog_box.is_visible_in_tree():
        refresh()


func refresh() -> void:
    if world == null or _busy: # the panel is built before main.gd gives it the world
        return
    if not _leads(_sign_id).is_empty():
        _read_roads()
    if _reading:
        return
    _reading = true
    _asked += 1
    var mine := _asked
    _ask(HTTPClient.METHOD_GET, CONNECTIONS, null, func(status: int, answer: Dictionary) -> void:
        if mine != _asked:
            return
        _reading = false
        if status == 200 and answer.get("connections") is Array:
            _state = answer
            _failed = ""
        else:
            _failed = _refusal(status, answer) if status in [401, 403] else NOT_READ
        _answer_the_button()
        _build())


func _read_roads() -> void:
    if _reading_roads:
        return
    _reading_roads = true
    _roads_asked += 1
    var mine := _roads_asked
    _ask(HTTPClient.METHOD_GET, ROADS, null, func(status: int, answer: Dictionary) -> void:
        if mine != _roads_asked:
            return
        _reading_roads = false
        if status != 200 or not answer.get("signs") is Array:
            return
        _cannot_close = {}
        for one in answer["signs"]:
            if one is Dictionary and str(one.get("cannot_close", "")) != "":
                _cannot_close[str(one.get("id", ""))] = str(one["cannot_close"])
        _build())


## What is on its way now counts for nothing any more.
func _forget_readings() -> void:
    _asked += 1
    _reading = false
    _roads_asked += 1
    _reading_roads = false


func _has_list() -> bool:
    return _state.get("villages") is Array


func _rows(part: String) -> Array:
    var rows = _state.get(part)
    return rows.filter(func(one) -> bool: return one is Dictionary) if rows is Array else []


func _message() -> String:
    var words: String = CoordinatorPanel.plain(str(_state.get("message", "")), WORDS_MOST)
    if words == "" and not _state.is_empty() and not _has_list():
        return "There is no list of the villages now."
    return words


# --- What the owner does ---

## An order has the whole list of the sign. So each one is made from the list as it is when it
## goes out: somebody else can have changed the sign while a question was open.

## A press on a village in the list: the sign leads there too.
func _add(id: String, town: String, move := false) -> void:
    var ids := _ids().filter(func(one: String) -> bool: return one != id)
    _point(ids + [id], town, move, _add.bind(id, town, true))


func _remove(id: String, town: String, state: String) -> void:
    var go := func() -> void: _point(_ids().filter(func(one: String) -> bool: return one != id), town)
    if state in NO_ROAD:
        go.call()
        return
    _ask_first("Remove the connection with %s? The road closes for both villages." % town, "Remove it", "Keep it", go)


func _ids() -> Array:
    return _ids_of(_leads(_sign_id))


func _ids_of(leads: Array) -> Array:
    return leads.map(func(one) -> String: return str(one.get("id", "")))


## Sets the whole list of the sign. town is the village that this is about, and move_it does
## the same once more when another sign leads there and the owner wants to move that.
func _point(ids: Array, town: String, move := false, move_it := Callable()) -> void:
    var sign_id := _sign_id
    if sign_id == "" or _busy:
        return
    var body := {"object_id": sign_id, "village_ids": ids}
    if move:
        body["move"] = true
    _order(SET, body, func(status: int, answer: Dictionary) -> void:
        if status == 200:
            # The frames come in the engine's order. When the one of this order has come
            # already, the sign is as new as this answer, or newer. If not, all that have come
            # are older.
            if not [sign_id, ids] in _told_meanwhile:
                world.apply_object_sign_changed({"id": sign_id, "sign": answer.get("sign")})
        elif sign_id != _sign_id:
            return
        elif status == 409 and answer.get("code") == "other_sign" and move_it.is_valid():
            _ask_first("The sign at tile (%d, %d) leads to %s already. Move the connection to this sign?" % [int(answer.get("tile_x", 0)), int(answer.get("tile_y", 0)), town],
                "Move it", "Leave it there", move_it)
        elif status == 422 and answer.get("code") == "unknown_village":
            _problem = "%s is not in the list any more." % town
        else:
            _problem = _refusal(status, answer))


## The owner's yes to a village that is behind a sign from another coordinator. address is
## the one that the box shows.
func _open_again(id: String, address: String, town: String) -> void:
    var sign_id := _sign_id
    if _busy:
        return
    _order(OPEN_AGAIN, {"village_id": id, "address": address}, func(status: int, answer: Dictionary) -> void:
        if status == 200 and answer.get("connections") is Array:
            _state = answer
        elif sign_id != _sign_id:
            return
        elif answer.get("code") == "changed":
            _problem = "%s has another address now. Look at it again." % town
        elif answer.get("code") == "no_sign":
            _problem = "The sign to %s was taken away meanwhile." % town
        elif answer.get("code") == "unknown_village":
            _problem = "%s is not in the list any more." % town
        else:
            _problem = _refusal(status, answer))


func _ask_first(question: String, yes: String, no: String, act: Callable) -> void:
    _question += 1
    var mine := _question
    _confirm.ask(question, yes, func() -> void:
        if mine == _question:
            act.call(), no)


func _order(route: String, body: Dictionary, done: Callable) -> void:
    _busy = true
    _told_meanwhile = []
    _problem = ""
    _forget_readings() # they can be from before this order
    _build()
    _ask(HTTPClient.METHOD_POST, route, body, func(status: int, answer: Dictionary) -> void:
        _busy = false
        done.call(status, answer)
        _build()
        refresh())


func _refusal(status: int, answer: Dictionary) -> String:
    match status:
        0:
            return NO_ANSWER
        401:
            return "You are logged out."
        403:
            return "Only an admin of this village can do that."
        404:
            return "This sign is gone."
    var words: String = CoordinatorPanel.plain(str(answer.get("error", "")), WORDS_MOST)
    return Attention.sentence(words) if words != "" else "That did not work (%d). Try again in a moment." % status


# --- The box of a sign ---

func _build() -> void:
    if not _selected or _box == null:
        return
    var leads := _leads(_sign_id)
    var cannot := str(_cannot_close.get(_sign_id, "")) if not leads.is_empty() else ""
    var from := JSON.stringify([_sign_id, leads.map(func(one) -> Array: return [one.get("id"), one.get("name")]), _state, cannot, _failed, _problem, _busy])
    if from == _shown:
        return
    _shown = from
    for child in _box.get_children():
        _box.remove_child(child)
        child.queue_free()

    _header("THIS SIGN LEADS TO")
    if _sign_id == "":
        _text(_box, "One moment…", panel.COLOR_TEXT)
        return
    var stands := {}
    for one in _rows("connections"):
        stands[str(one.get("id", ""))] = one
    if leads.is_empty():
        _text(_box, "Nowhere yet." + (" Choose a village:" if _has_list() and not _rows("villages").is_empty() else ""), panel.COLOR_TEXT)
    var chosen := {}
    for one in leads:
        var id := str(one.get("id", ""))
        chosen[id] = true
        _connection(id, one, stands.get(id, {}))
    if _problem != "":
        _text(_box, _problem, COLOR_BAD)
    if _failed != "":
        _text(_box, _failed, COLOR_BAD)
    if _message() != "":
        _text(_box, _message(), COLOR_WAIT)
    if cannot != "":
        _text(_box, CoordinatorPanel.plain(cannot, WORDS_MOST), COLOR_WAIT, 13)
    if _state.get("link", "") == "none":
        _button(_box, "Connect villages…", func() -> void: coordinator_wanted.emit())
    if not _has_list():
        if _state.is_empty() and _failed == "" and leads.is_empty():
            _text(_box, "One moment…", panel.COLOR_TEXT_DIM)
        return
    var others := _rows("villages").filter(func(one) -> bool: return not chosen.has(str(one.get("id", ""))))
    if others.is_empty():
        if chosen.is_empty():
            _text(_box, "Nobody else is there yet.", panel.COLOR_TEXT)
        return
    _header("CHOOSE A VILLAGE" if leads.is_empty() else "ADD ANOTHER VILLAGE")
    for one in others:
        _choice(one, stands.get(str(one.get("id", "")), {}))


## One village that the sign leads to: how it stands, and the button that ends it. at is its
## row in the list of the connections, {} when there is none yet.
func _connection(id: String, on_sign: Dictionary, at: Dictionary) -> void:
    var card := PanelContainer.new()
    var style := StyleBoxFlat.new()
    style.bg_color = Color(0.17, 0.13, 0.09)
    style.border_color = panel.COLOR_BORDER
    style.set_border_width_all(1)
    style.set_corner_radius_all(3)
    style.set_content_margin_all(8)
    card.add_theme_stylebox_override("panel", style)
    _box.add_child(card)
    var box := VBoxContainer.new()
    box.add_theme_constant_override("separation", 3)
    card.add_child(box)
    var town := _name(on_sign if str(on_sign.get("name", "")) != "" else at)
    var state := str(at.get("state", ""))
    var told := _stands(state, town)
    _text(box, town, panel.COLOR_TEXT, 17)
    if state != "old_sign":
        _address(box, at)
    var row := HBoxContainer.new()
    row.add_theme_constant_override("separation", 7)
    box.add_child(row)
    var words := _text(row, told[0], told[1], 15)
    words.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    words.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    var button := _button(row, "Remove", _remove.bind(id, town, state))
    button.size_flags_horizontal = Control.SIZE_SHRINK_END
    button.size_flags_vertical = Control.SIZE_SHRINK_CENTER
    if told.size() > 2:
        _text(box, told[2], panel.COLOR_TEXT, 13)
    if state == "old_sign":
        # Whole, as the owner says yes to it.
        var here := _name({"name": at.get("listed_name", "")})
        var address := str(at.get("address", ""))
        _text(box, "%s (%s) is here too. Open the road again?" % [here, CoordinatorPanel.plain(address, 1000) if address != "" else "address not known"], panel.COLOR_TEXT, 13)
        _button(box, "Open it again", _open_again.bind(id, address, here))


## How a connection stands: a few words, their color, and what the owner can do.
func _stands(state: String, town: String) -> Array:
    match state:
        "":
            return ["One moment…", panel.COLOR_TEXT_DIM]
        "connected":
            return ["Connected", COLOR_GOOD]
        "waiting":
            return ["Waiting for %s" % town, COLOR_WAIT, "The road opens when its owner places a sign to your village."]
        "opening":
            return ["The road opens in a moment", COLOR_GOOD]
        "offline":
            return ["%s is offline" % town, COLOR_WAIT, "The road opens again when it is back."]
        "shut":
            return ["The road is impassable now", COLOR_BAD, "Something is wrong with one of the two villages."]
        "parted":
            return ["The road was closed", COLOR_BAD, "Whoever runs the coordinator closed it. A sign does not open it again."]
        "unknown":
            return ["Not known", COLOR_BAD, "The coordinator does not have this village in its list."]
        "old_sign":
            return ["The road is impassable", COLOR_WAIT, "This sign was set under another coordinator."]
        "no_link":
            return ["Nobody can say now", panel.COLOR_TEXT_DIM, "There is no connection to the coordinator."]
    return [state.replace("_", " ").capitalize(), panel.COLOR_TEXT_DIM] # of a newer engine


## A village to choose. at is its row in the list of the connections, when it has a sign to
## us, a sign of ours leads there, or there is a road.
func _choice(village: Dictionary, at: Dictionary) -> void:
    var town := _name(village)
    var online: bool = village.get("online") == true
    var button := _button(_box, "", _add.bind(str(village.get("id", "")), town))
    var box := VBoxContainer.new()
    box.mouse_filter = Control.MOUSE_FILTER_IGNORE
    box.add_theme_constant_override("separation", 1)
    box.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT, Control.PRESET_MODE_MINSIZE, 8)
    button.add_child(box)
    var row := HBoxContainer.new()
    row.mouse_filter = Control.MOUSE_FILTER_IGNORE
    box.add_child(row)
    var label := _text(row, town, panel.COLOR_TEXT if online else panel.COLOR_TEXT_DIM, 16)
    label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
    if not online:
        _text(row, "offline", panel.COLOR_TEXT_DIM, 13).autowrap_mode = TextServer.AUTOWRAP_OFF
    _address(box, village)
    var state := str(at.get("state", ""))
    var post = at.get("sign")
    if post is Dictionary:
        _text(box, "The sign at (%d, %d) leads there" % [int(post.get("tile_x", 0)), int(post.get("tile_y", 0))], panel.COLOR_TEXT_DIM, 13)
    elif state == "wanted":
        _text(box, "Would like a connection", COLOR_WAIT, 13)
    elif state == "parted":
        _text(box, "Its road was closed at the coordinator", COLOR_BAD, 13)
    elif state in ["connected", "offline", "shut"]:
        _text(box, "Has a road to us without a sign", panel.COLOR_TEXT_DIM, 13)
    # A Button does not grow with what lies on it.
    var fit := func() -> void: button.custom_minimum_size.y = box.get_combined_minimum_size().y + 12
    box.minimum_size_changed.connect(fit)
    fit.call()


# --- The parts ---

func _name(one: Dictionary) -> String:
    var town: String = CoordinatorPanel.plain(str(one.get("name", "")), NAME_MOST)
    return town if town != "" else NAMELESS


func _address(box: Control, one: Dictionary) -> void:
    var at: String = CoordinatorPanel.plain(str(one.get("address", "")).trim_prefix("https://"), ADDRESS_MOST)
    if at != "":
        _text(box, at, panel.COLOR_TEXT_DIM, 13)


func _button(box: Control, text: String, act: Callable) -> Button:
    var button: Button = panel._make_tool_button(text)
    button.disabled = _busy
    button.pressed.connect(act)
    box.add_child(button)
    return button


func _header(text: String) -> void:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", panel.COLOR_LABEL)
    label.add_theme_font_size_override("font_size", 11)
    _box.add_child(label)


func _text(box: Control, text: String, color: Color, size := 14) -> Label:
    var label := Label.new()
    label.text = text
    label.mouse_filter = Control.MOUSE_FILTER_IGNORE
    label.add_theme_font_override("font", panel._font)
    label.add_theme_font_size_override("font_size", size)
    label.add_theme_color_override("font_color", color)
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.custom_minimum_size.x = 10 # with autowrap, or the width follows the longest word only
    box.add_child(label)
    return label


# --- The wire ---

func _ask(method: int, route: String, body, answer: Callable) -> void:
    var session := _session
    send.call(method, route, "" if body == null else JSON.stringify(body), func(status: int, text: String) -> void:
        if session != _session:
            return
        var data = JSON.parse_string(text) if text != "" else null
        answer.call(status, data if data is Dictionary else {}))


func _send(method: int, route: String, body: String, answer: Callable) -> void:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = TIMEOUT
    add_child(http)
    http.request_completed.connect(func(result: int, status: int, _headers: PackedStringArray, bytes: PackedByteArray) -> void:
        http.queue_free()
        Auth.check_response(status)
        answer.call(status if result == HTTPRequest.RESULT_SUCCESS else 0, bytes.get_string_from_utf8()))
    if http.request(world.api_base + ROUTE + route, Auth.auth_headers(), method, body) != OK:
        http.queue_free()
        # Later, as an answer would come: the caller is not done yet.
        answer.call_deferred(0, "")
