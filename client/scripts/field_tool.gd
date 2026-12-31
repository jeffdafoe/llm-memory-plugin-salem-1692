extends VBoxContainer
## The "Field" tool of the editor (LLM-1635). An admin chooses the crop, the farmer and the
## fence, draws a rectangle on the ground, and a button lays the whole field. The same form
## puts a fence around a field that stands. A part of editor_panel.gd, under Scenes.
##
## The engine works everything out (engine/sim/field_plan.go): after each change it is asked
## with dry_run, and the answer is drawn on the ground (field_outline.gd). Nothing here knows
## how a field is laid.
##
## A field can have several crops. The first one fills the outline. A part with another one (a
## bed, LLM-1668) is a smaller rectangle: press "+ Carrots" and draw it inside.
##
## Every part of a field has the tag field:<id>. With one of them selected the panel shows
## parts_box: change its size or move it, give it to another farmer (LLM-1668), remove it, put a
## fence around it, or remove only the fence. The newest of all these changes can be undone, also a removal. With a plant
## that is in no field it offers to make one of it and of those that stand with it.

## A form is open, or closed again. The editor is in its FIELD mode meanwhile.
signal opened(open: bool)
## The selected thing is about to go.
signal deselect_wanted
## The question about a removal is open, or away again. The editor leaves the mouse alone
## meanwhile.
signal asking(open: bool)

const ROUTE := "/api/village/admin/field/"
const TAG := "field:"
const FENCE_TAG := "fence-run:"
## A pause in drawing before the engine is asked.
const LOOK_DELAY := 0.2
const TIMEOUT := 45.0
const COLOR_WARN := Color(0.92, 0.78, 0.42)
const COLOR_BAD := Color(0.95, 0.55, 0.42)
const NO_FENCE := ""
const MOST_PROBLEMS := 5
const CHANGED := "Somebody has changed this field a moment ago. This is how it stands now:"

## editor_panel.gd, for the look of a button.
var panel: Control = null
var world: Node = null

var _form := ""             # "", "lay", "fence", "change" or "give"
var _busy := false          # the engine is changing something
var _asked := 0             # counts the looks; the answer to an older one is no longer wanted
var _options := {}          # the engine's, from the last time the form was opened
var _crop := ""
var _beds: Array = []       # the parts with another crop: {"crop", "rect"} in tiles, as they were drawn
var _bed_crop := ""         # of the part that is drawn next, "" for none
var _farmer := ""
var _fence := NO_FENCE
var _fence_chosen := false  # until then the engine's first fence is taken
var _field_id := ""         # of the field that gets a fence or is changed
var _undo_told := 0         # counts what the engine has said of that
var _undo_step := {}        # what the engine would undo next: "id" and "what", {} for nothing
var _was := Rect2i()        # the outline of the field that is changed, as it stands
var _key := ""              # the engine's word for how it stands, "" while it is asked
var _shift := Vector2i.ZERO # how far that field is moved
var _shift_before := Vector2i.ZERO
var _shift_shown := Vector2i.ZERO # in the plan that is on the ground
var _size_shown := Vector2i.ZERO
var _given_key := ""        # the engine's word for what the new farmer gets
var _takers: Array = []     # to whom the field can be given: "id" and "name"
var _dimmed := {}           # the things of the field that the plan shows elsewhere, and how clear they were
var _selected_id := ""      # of the field that the selected thing belongs to
var _selected_plant := ""   # the selected thing, when it is a plant in no field
var _remove_fence_only := false
var _remove_id := ""
var _questions := 0         # counts the questions about a removal, as _asked does the looks

var ground: FieldOutline = null
var _pull := Vector2i.ZERO  # the handle that is dragged
var _drag := ""             # "", "draw", "pull", "move" or "bed"
var _from := Vector2i.ZERO  # where the drag began
var _before := Rect2i()     # the outline from before the drag
var _beds_before: Array = []

var _title: Label = null
var _choices: VBoxContainer = null   # crop and farmer
var _crop_row: HBoxContainer = null
var _bed_row: HBoxContainer = null   # a button for each other crop
var _bed_list: VBoxContainer = null  # and one for each part that is drawn, to take it out
var _farmer_part: VBoxContainer = null # the farmer alone, for the form that gives a field
var _farmer_box: OptionButton = null
var _farmer_note: Label = null
var _fence_box: VBoxContainer = null
var _fence_row: VBoxContainer = null
var _said: Label = null
var _warned: Label = null
var _go: Button = null
var _undo: Button = null
var _close: Button = null
var _timer: Timer = null
var _confirm: ConfirmBox = null

## Shown by the panel with a selected thing.
var parts_box: VBoxContainer = null
var _parts_title: Label = null
var _make: Button = null
var _alter: Button = null
var _give: Button = null
var _add_fence: Button = null
var _drop_fence: Button = null
var _drop_field: Button = null
var _shared_note: Label = null


func _ready() -> void:
    add_theme_constant_override("separation", 6)
    size_flags_horizontal = Control.SIZE_EXPAND_FILL
    _timer = Timer.new()
    _timer.one_shot = true
    _timer.timeout.connect(_look)
    add_child(_timer)
    _confirm = ConfirmBox.new()
    add_child(_confirm)
    _confirm.opened.connect(func() -> void: asking.emit(true))
    _confirm.closed.connect(func() -> void: asking.emit(false))

    _title = _header(self, "")
    _choices = _box(self)
    _header(_choices, "CROP")
    _crop_row = HBoxContainer.new()
    _crop_row.add_theme_constant_override("separation", 4)
    _choices.add_child(_crop_row)
    _header(_choices, "A PART WITH ANOTHER CROP")
    _bed_row = HBoxContainer.new()
    _bed_row.add_theme_constant_override("separation", 4)
    _choices.add_child(_bed_row)
    _bed_list = _box(_choices)
    _bed_list.add_theme_constant_override("separation", 4)
    _farmer_part = _box(self)
    _header(_farmer_part, "FARMER")
    _farmer_box = OptionButton.new()
    _farmer_box.add_theme_font_override("font", panel._font)
    _farmer_box.add_theme_font_size_override("font_size", 14)
    _farmer_box.add_theme_color_override("font_color", panel.COLOR_TEXT)
    _farmer_box.item_selected.connect(func(i: int) -> void:
        _farmer = str(_farmer_box.get_item_metadata(i))
        _look_soon())
    _farmer_part.add_child(_farmer_box)
    _farmer_note = _text(_farmer_part, COLOR_WARN)
    _fence_box = _box(self)
    _header(_fence_box, "FENCE")
    _fence_row = _box(_fence_box)
    _fence_row.add_theme_constant_override("separation", 4)
    _said = _text(self, panel.COLOR_TEXT)
    _warned = _text(self, COLOR_WARN)
    _go = _button(self, "", _change)
    for state in ["normal", "hover", "pressed"]:
        var style: StyleBoxFlat = _go.get_theme_stylebox(state).duplicate()
        style.bg_color = Color(0.42, 0.35, 0.12) if state == "normal" else Color(0.50, 0.42, 0.15)
        style.border_color = Color(0.79, 0.66, 0.29)
        _go.add_theme_stylebox_override(state, style)
    _undo = _button(self, "", ask_to_undo)
    _undo.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    _close = _button(self, "Close", close)

    parts_box = _box(null)
    _parts_title = _header(parts_box, "")
    _make = _button(parts_box, "Make a field of these plants…", ask_to_make)
    _alter = _button(parts_box, "Change its size or move it…", func() -> void: open_change(_selected_id))
    _give = _button(parts_box, "Give it to another farmer…", func() -> void: open_give(_selected_id))
    _add_fence = _button(parts_box, "Put a fence around it…", func() -> void: open_fence(_selected_id))
    _drop_fence = _button(parts_box, "Remove only its fence…", func() -> void: ask_to_remove(_selected_id, true))
    _drop_field = _button(parts_box, "Remove the whole field…", func() -> void: ask_to_remove(_selected_id, false))
    _shared_note = _text(parts_box, panel.COLOR_TEXT)
    _shared_note.text = "This piece belongs to more than one field. Select a plant of the field that you mean."
    parts_box.visible = false


func _exit_tree() -> void:
    if is_instance_valid(ground):
        ground.queue_free()
    ground = null
    if parts_box != null and parts_box.get_parent() == null:
        parts_box.queue_free()


# --- The parts of the form ---

func _box(parent: Control) -> VBoxContainer:
    var box := VBoxContainer.new()
    box.add_theme_constant_override("separation", 5)
    if parent != null:
        parent.add_child(box)
    return box

func _header(box: Control, text: String) -> Label:
    var label := Label.new()
    label.text = text
    label.add_theme_color_override("font_color", panel.COLOR_LABEL)
    label.add_theme_font_size_override("font_size", 11)
    box.add_child(label)
    return label

func _text(box: Control, color: Color) -> Label:
    var label := Label.new()
    label.add_theme_font_override("font", panel._font)
    label.add_theme_font_size_override("font_size", 14)
    label.add_theme_color_override("font_color", color)
    label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
    label.custom_minimum_size.x = 10 # with autowrap, or the width follows the longest word only
    box.add_child(label)
    return label

func _button(box: Control, text: String, act: Callable) -> Button:
    var button: Button = panel._make_tool_button(text)
    button.pressed.connect(act)
    box.add_child(button)
    return button

func _say(text: String, warning := "", bad := false) -> void:
    _said.text = text
    _said.visible = text != ""
    _warned.text = warning
    _warned.visible = warning != ""
    _warned.add_theme_color_override("font_color", COLOR_BAD if bad else COLOR_WARN)


# --- Open and close ---

func is_open() -> bool:
    return _form != ""

func open_lay() -> void:
    _open("lay", "")

## The same form for a fence around a field that stands.
func open_fence(field_id: String) -> void:
    if field_id != "":
        _open("fence", field_id)

## And one to pull its outline larger or smaller, or to move it.
func open_change(field_id: String) -> void:
    if field_id != "":
        _open("change", field_id)

## And one that gives it to another farmer.
func open_give(field_id: String) -> void:
    if field_id != "":
        _open("give", field_id)

func _open(form: String, field_id: String) -> void:
    if _busy:
        return
    var was := _form
    _form = form
    _field_id = field_id
    _drag = ""
    _undim()
    _was = Rect2i()
    _shift = Vector2i.ZERO
    _beds = []
    _bed_crop = ""
    if ground == null:
        ground = FieldOutline.new()
        world.add_child(ground)
    ground.visible = true
    ground.outline = Rect2i()
    _show_beds()
    ground.handles = form in ["lay", "change"]
    ground.clear_plan()
    _title.text = {"lay": "LAY A FIELD", "fence": "A FENCE AROUND THE FIELD", "change": "CHANGE THE FIELD", "give": "GIVE THE FIELD AWAY"}[form]
    _choices.visible = form == "lay"
    _farmer_part.visible = form in ["lay", "give"]
    _fence_box.visible = form in ["lay", "fence"]
    _takers = []
    if was == "":
        opened.emit(true)
    _options = {} # nothing can be chosen or drawn before the engine's are here
    _clear_choices()
    _show_buttons()
    _say("One moment…")
    var mine := _new_question()
    var answer: Dictionary = await _send(HTTPClient.METHOD_GET, "options", {})
    if mine != _asked:
        return
    if not answer["ok"]:
        _say("", _refusal(answer), true)
        return
    _options = answer["body"]
    _note_undo(_options)
    _show_choices()
    match form:
        "lay":
            _invite()
        "fence":
            _look_soon(0.01)
        "change", "give":
            _look_at_field()

## How the field stands that is to be changed. said and warning come before it.
func _look_at_field(said := "", warning := "") -> void:
    _drag = ""
    _key = "" # nobody draws before the answer is here
    var mine := _new_question()
    _show_buttons()
    var answer := await _send(HTTPClient.METHOD_POST, "look", {"field_id": _field_id})
    if mine != _asked:
        return
    _undim()
    ground.clear_plan()
    if not answer["ok"]:
        ground.outline = Rect2i()
        _say(said, _refusal(answer), true)
        return
    var body: Dictionary = answer["body"]
    _was = _rect(body["outline"])
    _key = str(body.get("key", ""))
    _shift = Vector2i.ZERO
    _size_shown = Vector2i.ZERO
    ground.outline = _was
    if _form == "give":
        _offer(body, said)
        return
    var stands := "%s, %d x %d tiles. Pull its outline at a handle, or drag the field by its middle." % [_crops_in_words(body.get("crops", [])), _was.size.x, _was.size.y]
    _say(stands if said == "" else said + "\n" + stands, warning)
    _show_buttons()

## Somebody has changed the field meanwhile, or it is gone.
func _is_another(answer: Dictionary) -> bool:
    return answer["body"].get("code", "") == "changed" or int(answer["status"]) == 404

## Who can have the field, and who has it.
func _offer(body: Dictionary, said: String) -> void:
    _takers = body.get("takers", [])
    var farmer := str(body.get("farmer", ""))
    var stands := "%s, of %s." % [_crops_in_words(body.get("crops", [])), farmer if farmer != "" else "nobody"]
    _say(stands if said == "" else said + "\n" + stands)
    _fill_farmers(_takers)
    _farmer_note.visible = true
    _farmer_note.text = "Whoever buys or makes one of these crops is not in the list." if not _takers.is_empty() \
        else "There is nobody to give it to. It takes a place of work, and whoever buys or makes one of these crops cannot have it."
    _show_buttons()
    if not _takers.is_empty():
        _look_soon(0.01)

func _rect(o: Dictionary) -> Rect2i:
    return Rect2i(int(o["x"]), int(o["y"]), int(o["w"]), int(o["h"]))

## The engine says with each change what it would undo next.
func _note_undo(body: Dictionary) -> void:
    _undo_told += 1
    var step = body.get("undo", null)
    _undo_step = step if step is Dictionary else {}

func close() -> void:
    if _form == "":
        return
    _form = ""
    _new_question()
    _forget_removal()
    _timer.stop()
    _drag = ""
    _bed_crop = ""
    _undim()
    if ground != null:
        ground.visible = false
        ground.clear_plan()
    opened.emit(false)

func _new_question() -> int:
    _asked += 1
    return _asked

func _invite() -> void:
    _say("Draw the outline on the ground: press, pull and let go.")

func _clear_choices() -> void:
    for row in [_crop_row, _bed_row, _bed_list, _fence_row]:
        for child in row.get_children():
            row.remove_child(child)
            child.queue_free()
    _farmer_box.visible = false
    _farmer_note.visible = false

func _show_choices() -> void:
    _clear_choices()
    var crops: Array = _options.get("crops", [])
    if _crop == "" and not crops.is_empty():
        _crop = str(crops[0]["crop"])
    for one in crops:
        var crop := str(one["crop"])
        var button := _button(_crop_row, str(one["name"]), func() -> void:
            _crop = crop
            _drop_beds_of(crop)
            _bed_crop = ""
            _show_beds()
            _show_choices()
            _look_soon())
        panel._set_tool_active(button, crop == _crop)
    _show_bed_choices(crops)
    _show_farmers(crops)
    var fences: Array = _options.get("fences", []).duplicate()
    if not _fence_chosen or _form == "fence" and _fence == NO_FENCE:
        _fence = str(fences[0]["id"]) if not fences.is_empty() else NO_FENCE
    if _form == "lay":
        fences.append({"id": NO_FENCE, "name": "No fence"})
    for one in fences:
        var fence := str(one["id"])
        var button := _button(_fence_row, str(one["name"]), func() -> void:
            _fence = fence
            _fence_chosen = true
            _show_beds() # without a fence they go up to the outline
            _show_choices()
            _look_soon())
        panel._set_tool_active(button, fence == _fence)
    _show_buttons()

## The buttons for the parts with another crop, and for each part that is drawn one to take it
## out again.
func _show_bed_choices(crops: Array) -> void:
    for one in crops:
        var crop := str(one["crop"])
        if crop == _crop:
            continue
        var button := _button(_bed_row, "+ " + str(one["name"]), func() -> void: _begin_bed("" if _bed_crop == crop else crop))
        panel._set_tool_active(button, crop == _bed_crop)
    for i in _beds.size():
        var size := _inside(_beds[i]["rect"]).size
        var button := _button(_bed_list, "Take out: %s, %d x %d" % [_crop_name(_beds[i]["crop"]).to_lower(), size.x, size.y], func() -> void:
            _beds.remove_at(i)
            _beds_changed())
        button.disabled = _busy

func _crop_name(crop: String) -> String:
    for one in _options.get("crops", []):
        if str(one["crop"]) == crop:
            return str(one["name"])
    return crop

## A part with the crop of all the field is none any more. One that lies over an earlier part
## stays, or that one would come out from under it.
func _drop_beds_of(crop: String) -> void:
    var kept: Array = []
    for bed in _beds:
        if bed["crop"] != crop or kept.any(func(one): return one["rect"].intersects(bed["rect"])):
            kept.append(bed)
    _beds = kept

## The next press on the ground begins a part with this crop. "" is none after all.
func _begin_bed(crop: String) -> void:
    if _busy or crop != "" and not ground.has_outline():
        return
    _bed_crop = crop
    _show_choices()
    _look_soon(0.01)

func _beds_changed() -> void:
    _show_beds()
    _show_choices()
    _look_soon()

## What of a part lies on the ground that is planted: inside of the fence. No size is nothing.
func _inside(rect: Rect2i) -> Rect2i:
    var planted := ground.outline.grow(-1) if _fence != NO_FENCE else ground.outline
    if planted.size.x <= 0 or planted.size.y <= 0:
        return Rect2i()
    return planted.intersection(rect)

func _show_beds() -> void:
    var shown: Array[Rect2i] = []
    if _form == "lay":
        for bed in _beds:
            var rect := _inside(bed["rect"])
            if rect.has_area():
                shown.append(rect)
    ground.beds = shown

## The crops of the field: its own, and that of each part that has a tile left. The engine does not
## count a part that is outside or that later ones cover.
func _crops_here() -> Array:
    var crops: Array = [_crop]
    for i in _beds.size():
        var rect := _inside(_beds[i]["rect"])
        var later := _beds.slice(i + 1).map(func(bed): return bed["rect"])
        for n in rect.get_area():
            var tile := rect.position + Vector2i(n % rect.size.x, n / rect.size.x)
            if not later.any(func(other: Rect2i): return other.has_point(tile)):
                crops.append(_beds[i]["crop"])
                break
    return crops

## Only who harvests all of the crops already can have the field.
func _show_farmers(crops: Array) -> void:
    _farmer_box.clear()
    var farmers: Array = []
    var names := PackedStringArray()
    var first := true
    var here := _crops_here()
    for one in crops:
        if str(one["crop"]) not in here:
            continue
        names.append(str(one["name"]).to_lower())
        var ids: Array = one["farmers"].map(func(farmer): return farmer["id"])
        farmers = one["farmers"] if first else farmers.filter(func(farmer): return farmer["id"] in ids)
        first = false
    _fill_farmers(farmers)
    _farmer_note.visible = farmers.is_empty()
    _farmer_note.text = "Nobody in the village harvests %s." % _and(names)

func _fill_farmers(farmers: Array) -> void:
    _farmer_box.clear()
    var chosen := 0
    for i in farmers.size():
        _farmer_box.add_item(str(farmers[i]["name"]))
        _farmer_box.set_item_metadata(i, str(farmers[i]["id"]))
        if str(farmers[i]["id"]) == _farmer:
            chosen = i
    _farmer = str(farmers[chosen]["id"]) if not farmers.is_empty() else ""
    if not farmers.is_empty():
        _farmer_box.selected = chosen
    _farmer_box.visible = not farmers.is_empty()

func _show_buttons(ready := false) -> void:
    _go.text = {"fence": "Put up the fence", "change": "Change the field", "give": "Give the field"}.get(_form, "Lay the field")
    _go.disabled = _busy or not ready
    _close.disabled = _busy
    _undo.visible = not _undo_step.is_empty()
    _undo.text = "Undo: %s…" % str(_undo_step.get("what", ""))
    _undo.disabled = _busy
    _farmer_box.disabled = _busy
    for button in _bed_row.get_children():
        button.disabled = _busy or ground == null or not ground.has_outline()
    for row in [_crop_row, _bed_list, _fence_row]:
        for choice in row.get_children():
            choice.disabled = _busy


# --- Drawing on the ground (editor.gd hands the mouse on) ---

## The left button goes down on the ground. False leaves the press to the camera.
func press(at: Vector2) -> bool:
    if _form not in ["lay", "change"] or _busy or _options.is_empty():
        return false
    var tile := VillageApi.world_to_tile(at)
    if _form == "change" and _key == "":
        return false
    if _form == "change" and ground.handle_at(at) == Vector2i.ZERO and not (ground.has_outline() and ground.outline.has_point(tile)):
        return false # there is one outline, and no other is drawn
    _before = ground.outline
    _shift_before = _shift
    _beds_before = _beds.duplicate()
    _from = tile
    if _bed_crop != "" and ground.has_outline():
        _drag = "bed"
        _draw_bed(tile)
        return true
    _pull = ground.handle_at(at)
    if _pull != Vector2i.ZERO:
        _drag = "pull"
    elif ground.has_outline() and ground.outline.has_point(tile):
        _drag = "move"
    else:
        _drag = "draw"
        _beds = []
        _set_outline(Rect2i(tile, Vector2i.ONE))
    return true

func dragging() -> bool:
    return _drag != ""

func drag_to(at: Vector2) -> void:
    var tile := VillageApi.world_to_tile(at)
    match _drag:
        "draw":
            _set_outline(_between(_from, tile))
        "move":
            _beds = _beds_before.map(func(bed): return {"crop": bed["crop"], "rect": Rect2i(bed["rect"].position + tile - _from, bed["rect"].size)})
            _shift = _shift_before + tile - _from
            _set_outline(Rect2i(_before.position + tile - _from, _before.size))
        "bed":
            _draw_bed(tile)
        "pull":
            # The side under the hand follows it. Pulled past the other side it turns over.
            var a := _before.position
            var b := _before.end - Vector2i.ONE
            if _pull.x < 0:
                a.x = tile.x
            elif _pull.x > 0:
                b.x = tile.x
            if _pull.y < 0:
                a.y = tile.y
            elif _pull.y > 0:
                b.y = tile.y
            _set_outline(_between(a, b))

func release() -> void:
    # What was drawn beside the field is no part, and what a smaller outline leaves out is none
    # any more. After a miss the next press can still draw it.
    _beds = _beds.filter(func(bed): return _inside(bed["rect"]).has_area())
    if _drag == "bed" and _beds.size() > _beds_before.size():
        _bed_crop = ""
    _drag = ""
    _show_beds()
    if _form == "lay" and not _options.is_empty():
        _show_choices()
    _look_soon(0.01)

func _draw_bed(tile: Vector2i) -> void:
    _beds = _beds_before + [{"crop": _bed_crop, "rect": _between(_from, tile)}]
    _show_beds()
    _look_soon()

## Escape or the right button during a drag: as it was before.
func cancel_drag() -> void:
    if _drag == "bed":
        _bed_crop = ""
    _drag = ""
    _beds = _beds_before
    if _form == "change":
        _shift = _shift_before
    _set_outline(_before)
    _beds_changed()

func _between(a: Vector2i, b: Vector2i) -> Rect2i:
    var first := Vector2i(mini(a.x, b.x), mini(a.y, b.y))
    return Rect2i(first, Vector2i(maxi(a.x, b.x), maxi(a.y, b.y)) - first + Vector2i.ONE)

func _set_outline(outline: Rect2i) -> void:
    if outline == ground.outline:
        return
    ground.outline = outline
    _show_beds()
    if outline.size.x <= 0:
        _new_question()
        _timer.stop()
        ground.clear_plan()
        _show_buttons()
        _invite()
        return
    _look_soon()


# --- Asking the engine ---

func _look_soon(delay := LOOK_DELAY) -> void:
    if _form == "" or _busy:
        return
    _new_question()
    if _form == "change" and ground.outline.size == _size_shown:
        ground.slide(_shift - _shift_shown) # the plan goes along until there is a new one
    else:
        ground.clear_plan()
    _show_buttons()
    if _form != "fence" and not ground.has_outline():
        return
    if _form == "change":
        if ground.outline == _was and _shift == Vector2i.ZERO:
            _timer.stop()
            ground.clear_plan()
            _undim()
            _say("%d x %d tiles, as it stands." % [_was.size.x, _was.size.y])
            return
        _say(_drawn())
    if _form == "lay":
        _say(_drawn())
    _timer.start(delay)

func _drawn() -> String:
    var words := "%d x %d tiles" % [ground.outline.size.x, ground.outline.size.y]
    return words if _bed_crop == "" else words + ". Now draw the part for %s inside of it." % _crop_name(_bed_crop).to_lower()

## What would be laid. It changes nothing.
func _look() -> void:
    if _form == "" or _busy or _form == "lay" and _farmer == "":
        return
    var mine := _new_question()
    var question := _question(true)
    var answer := await _send(HTTPClient.METHOD_POST, question[0], question[1])
    if mine != _asked:
        return
    if _form in ["change", "give"] and _is_another(answer):
        _look_at_field(CHANGED)
        return
    if not answer["ok"]:
        _say(_said.text, _refusal(answer), true)
        return
    _show_plan(answer["body"])

## The route and the body for what is chosen now.
func _question(dry: bool) -> Array:
    if _form == "give":
        return ["give", {"field_id": _field_id, "key": _key if dry else _given_key, "farmer": _farmer, "dry_run": dry}]
    if _form == "fence":
        return ["fence", {"field_id": _field_id, "fence": _fence, "dry_run": dry}]
    var a := ground.outline.position
    var b := ground.outline.end - Vector2i.ONE
    if _form == "change":
        return ["change", {"field_id": _field_id, "key": _key, "dx": _shift.x, "dy": _shift.y, "x1": a.x, "y1": a.y, "x2": b.x, "y2": b.y, "dry_run": dry}]
    var question := {"crop": _crop, "farmer": _farmer, "fence": _fence,
        "x1": a.x, "y1": a.y, "x2": b.x, "y2": b.y, "dry_run": dry}
    if not _beds.is_empty():
        question["beds"] = _beds.map(func(bed):
            var rect: Rect2i = bed["rect"]
            return {"crop": bed["crop"], "x1": rect.position.x, "y1": rect.position.y, "x2": rect.end.x - 1, "y2": rect.end.y - 1})
    return ["lay", question]

func _show_plan(plan: Dictionary) -> void:
    var problems: Array = plan.get("problems", [])
    ground.show_plan(plan.get("parts", []), _tiles(plan.get("earth", [])), _bad_tiles(problems), world._asset_render_scale)
    _given_key = str(plan.get("given", {}).get("key", "")) if plan.get("given", null) is Dictionary else ""
    _shift_shown = _shift
    _size_shown = ground.outline.size
    if _form == "fence":
        ground.outline = _rect(plan["outline"])
    elif _form == "change":
        _dim(plan.get("parts", []))
    var said := _in_words(plan) if _form != "give" else given_words(plan)
    if problems.is_empty():
        _say(said, "\n".join(PackedStringArray(plan.get("warnings", []))))
    else:
        _say(said, _problem_words(problems), true)
    _show_buttons(problems.is_empty())

func _tiles(list: Array) -> Array:
    return list.map(func(t): return Vector2i(int(t["x"]), int(t["y"])))

func _bad_tiles(problems: Array) -> Array:
    var bad: Array = []
    for one in problems:
        bad.append_array(_tiles(one.get("tiles", [])))
    return bad

## What the new farmer gets with the field.
func given_words(plan: Dictionary) -> String:
    var given: Dictionary = plan.get("given", {})
    var lines := PackedStringArray()
    for line in given.get("lines", []):
        lines.append("up to %d %s" % [int(line["max"]), str(line["name"]).to_lower()])
    var words := "%s will harvest it, and keep %s in stock." % [str(given.get("to", "")), _and(lines)]
    if str(given.get("from", "")) != "":
        words += " %s will not go there any more." % str(given["from"])
    match str(given.get("crib", "")):
        "goes":
            words += "\nThe crib goes along, with %d baskets of corn." % int(given.get("baskets", 0))
        "stays":
            words += "\nThe crib stays with %s, for the other corn." % str(given.get("from", ""))
    if plan.get("parts", []).any(func(part): return part["kind"] == "crib"):
        words += "\nA new crib comes beside the field."
    return words

## "14 x 12 tiles, 45 plants: 30 wheat and 15 carrots. The gate is at the top. A crib comes with it."
func _in_words(plan: Dictionary) -> String:
    var o: Dictionary = plan["outline"]
    var words := "%d x %d tiles" % [int(o["w"]), int(o["h"])]
    if _form != "fence":
        words += ", %d plants" % int(plan.get("plants", 0))
        if plan.get("crops", []).size() > 1:
            words += ": " + _crops_in_words(plan["crops"])
    words += "."
    if _form == "change":
        if int(plan.get("new", 0)) > 0:
            words += " New: %d." % int(plan["new"])
        if int(plan.get("gone", 0)) > 0:
            words += " Taken away: %d." % int(plan["gone"])
    for part in plan.get("parts", []):
        if part["kind"] == "gate":
            var middle: float = (float(o["y"]) + float(o["h"]) / 2.0) * FieldOutline.TILE
            words += " The gate is at the %s." % ("top" if float(part["y"]) < middle else "bottom")
        elif part["kind"] == "crib":
            words += " A crib comes with it." if _form == "lay" else " The crib stands beside it."
    if _bed_crop != "":
        words += " Now draw the part for %s inside of it." % _crop_name(_bed_crop).to_lower()
    return words

## "30 wheat, 15 carrots and 9 corn"
func _crops_in_words(crops: Array) -> String:
    var words := PackedStringArray()
    for one in crops:
        words.append("%d %s" % [int(one["plants"]), str(one["name"]).to_lower()])
    return _and(words)

func _and(words: PackedStringArray) -> String:
    if words.size() < 2:
        return "".join(words)
    return ", ".join(words.slice(0, -1)) + " and " + words[-1]

func _problem_words(problems: Array) -> String:
    var words := PackedStringArray()
    for i in mini(problems.size(), MOST_PROBLEMS):
        words.append(str(problems[i]["text"]))
    if problems.size() > MOST_PROBLEMS:
        words.append("And %d more." % (problems.size() - MOST_PROBLEMS))
    return "\n".join(words)

## Lay the field, or put up the fence. What is asked for is what is on the ground at the press.
## The form can be left meanwhile (Escape, another tool): it is done all the same.
func _change() -> void:
    if _busy or _form == "" or _go.disabled:
        return
    var question := _question(false)
    _set_busy(true)
    _go.text = "One moment…"
    # The engine paints the earth. Strokes that are not saved yet go first, or their save
    # would be for land that has changed.
    var saver: Node = world.terrain_saver
    if saver != null:
        saver.held = true
        if not await saver.settle():
            saver.held = false
            _set_busy(false)
            _show_buttons(true)
            _tell(_said.text, "Your painting is not saved yet, so nothing was laid. Try again in a moment.")
            return
    var answer := await _send(HTTPClient.METHOD_POST, question[0], question[1])
    if saver != null:
        saver.held = false
    _set_busy(false)
    if _form == "": # to take a field back now, one of its plants is selected
        if answer["ok"]:
            Toast.notice({"fence": "The fence stands.", "change": "The field is changed.", "give": "The field is given."}.get(question[0], "The field is laid."))
        else:
            Toast.warning(_refusal(answer))
        return
    if _form in ["change", "give"] and _is_another(answer):
        _look_at_field(CHANGED)
        return
    if not answer["ok"]:
        _show_buttons()
        var problems: Array = answer["body"].get("problems", [])
        if not problems.is_empty(): # something has come in the way since the look
            ground.show_plan([], [], _bad_tiles(problems), world._asset_render_scale)
        _say(_said.text, _problem_words(problems) if not problems.is_empty() else _refusal(answer), true)
        return
    var plan: Dictionary = answer["body"]
    _note_undo(plan)
    var warnings := PackedStringArray(plan.get("warnings", []))
    if str(plan.get("ground", "")) != "":
        warnings.append("The ground under it is as it was (%s). Paint it with the Dirt brush." % plan["ground"])
    if _form == "change":
        _look_at_field("The field is changed.", "\n".join(warnings))
        return
    if _form == "give": # done, and nothing is offered a second time
        ground.clear_plan()
        _key = ""
        _farmer_part.visible = false
        _say("The field is given to %s." % str(plan["given"]["to"]), "\n".join(warnings))
        _show_buttons()
        return
    ground.clear_plan()
    ground.outline = Rect2i()
    _beds = []
    _bed_crop = ""
    _show_beds()
    if _form == "fence":
        _say("The fence stands.")
        _show_buttons()
        return
    _say("The field is laid, with %d plants. Draw the next one, or close." % int(plan["plants"]), "\n".join(warnings))
    _show_choices()

## Said in the form, or over the village when the form has been left.
func _tell(text: String, warning: String) -> void:
    if _form == "":
        Toast.warning(warning)
    else:
        _say(text, warning)

func _set_busy(busy: bool) -> void:
    _busy = busy
    _new_question()
    _timer.stop()
    _show_buttons()


# --- Undo ---

## Say what would come back and what would go, and ask.
func ask_to_undo() -> void:
    if _busy or _undo_step.is_empty():
        return
    _forget_removal()
    var mine := _questions
    var id := str(_undo_step["id"])
    var answer := await _send(HTTPClient.METHOD_POST, "undo", {"id": id, "dry_run": true})
    if mine != _questions:
        return
    if not answer["ok"]:
        _refuse_undo(answer)
        return
    _confirm.ask(undo_words(answer["body"]), "Undo it", _undo_now.bind(id), "Not now")

func undo_words(step: Dictionary) -> String:
    var words := "Undo this change? %s" % str(step.get("what", ""))
    if int(step.get("return", 0)) > 0:
        words += "\n%d plants come back." % int(step["return"])
    if int(step.get("go", 0)) > 0:
        words += "\n%d plants go." % int(step["go"])
    if int(step.get("baskets", 0)) > 0:
        words += "\nThe crib goes, with %d baskets of corn." % int(step["baskets"])
    return words + "\nThe earth stays as it is now."

func _undo_now(id: String) -> void:
    if _busy:
        return
    _set_busy(true)
    var answer := await _send(HTTPClient.METHOD_POST, "undo", {"id": id, "dry_run": false})
    _set_busy(false)
    if not answer["ok"]:
        _refuse_undo(answer)
        return
    _note_undo(answer["body"])
    _show_buttons()
    match _form:
        "":
            Toast.notice("The change is undone.")
        "change":
            _look_at_field("The change is undone.")
        "fence", "give": # there may be a fence again, another farmer, or no field
            close()
            Toast.notice("The change is undone.")
        _:
            _say("The change is undone.")
            if ground.has_outline():
                _look_soon()

## A step that is lost makes room for the one before it, so the engine is asked for that.
func _refuse_undo(answer: Dictionary) -> void:
    var problems: Array = answer["body"].get("problems", [])
    Toast.warning(_problem_words(problems) if not problems.is_empty() else _refusal(answer))
    var told := _undo_told
    var now := await _send(HTTPClient.METHOD_GET, "options", {})
    if now["ok"] and told == _undo_told: # or a newer change has said it
        _note_undo(now["body"])
        if not _busy:
            _undo.visible = not _undo_step.is_empty()
            _undo.text = "Undo: %s…" % str(_undo_step.get("what", ""))


# --- A field that stands ---

## While a plan shows a field elsewhere or with other plants, what stands of it is faint.
const FAINT := 0.3

func _dim(parts: Array) -> void:
    _undim() # the plan before it can have shown more
    var with_crib := parts.any(func(part): return part["kind"] == "crib")
    for id in world.placed_objects:
        var node = world.placed_objects[id]
        if not is_instance_valid(node) or fields_of(node.get_meta("tags", [])) != [_field_id]:
            continue # a piece of a neighbor's fence stays, and so stays clear
        if with_crib or _may_be_in_a_field(str(node.get_meta("asset_id", ""))) or node.get_meta("tags").has(FENCE_TAG + _field_id):
            _dimmed[id] = node.modulate.a
            node.modulate.a = FAINT

func _undim() -> void:
    for id in _dimmed:
        var node = world.placed_objects.get(id)
        if is_instance_valid(node):
            node.modulate.a = _dimmed[id]
    _dimmed = {}

## The fields of a thing with these tags. A piece of fence between two fields has both.
static func fields_of(tags) -> Array:
    var ids: Array = []
    if tags is Array:
        for tag in tags:
            if str(tag).begins_with(TAG):
                ids.append(str(tag).substr(TAG.length()))
    return ids

## The panel has something else selected, or nothing.
func show_selected(tags, object_id := "", asset_id := "") -> void:
    var ids := fields_of(tags)
    var id: String = ids[0] if ids.size() == 1 else ""
    var plant := object_id if ids.is_empty() and _may_be_in_a_field(asset_id) else ""
    if id != _selected_id or plant != _selected_plant:
        _forget_removal()
    _selected_id = id
    _selected_plant = plant
    parts_box.visible = not ids.is_empty() or plant != ""
    _parts_title.text = "PART OF A FIELD" if plant == "" else "A PLANT IN NO FIELD"
    _make.visible = plant != ""
    # Between two fields it is not clear which one is meant.
    var fenced := id != "" and has_fence(id)
    _alter.visible = id != ""
    _give.visible = id != ""
    _add_fence.visible = id != "" and not fenced
    _drop_fence.visible = fenced
    _drop_field.visible = id != ""
    _shared_note.visible = ids.size() > 1

## Wheat, carrots and corn, and not the trees of the orchard: the engine says so in the catalog.
func _may_be_in_a_field(asset_id: String) -> bool:
    return str(Catalog.assets.get(asset_id, {}).get("field_crop", "")) != ""

## Say which plants would be one field with the selected one, and ask.
func ask_to_make() -> void:
    if _selected_plant == "" or _busy:
        return
    _forget_removal()
    var mine := _questions
    var plant := _selected_plant
    var answer := await _send(HTTPClient.METHOD_POST, "make", {"object_id": plant, "dry_run": true})
    if mine != _questions:
        return
    if not answer["ok"]:
        _refuse_to_make(answer)
        return
    var body: Dictionary = answer["body"]
    _confirm.ask("Make one field of all that stands here together: %s?\nThe plants stay as they are. The field can then get a fence." % _crops_in_words(body.get("crops", [])),
        "Make a field", _make_field.bind(plant, str(body.get("key", ""))), "Not now")

func _make_field(plant: String, key: String) -> void:
    if _busy:
        return
    _set_busy(true)
    var answer := await _send(HTTPClient.METHOD_POST, "make", {"object_id": plant, "key": key, "dry_run": false})
    _set_busy(false)
    if answer["body"].get("code", "") == "changed" and plant == _selected_plant:
        ask_to_make() # a plant has come or gone since the question
        return
    if not answer["ok"]:
        _refuse_to_make(answer)
        return
    _note_undo(answer["body"])
    _show_buttons()
    Toast.notice("It is a field now, with %d plants." % int(answer["body"].get("plants", 0)))

func _refuse_to_make(answer: Dictionary) -> void:
    var problems: Array = answer["body"].get("problems", [])
    Toast.warning(_problem_words(problems) if not problems.is_empty() else _refusal(answer))

## Nobody is asked any more if the field shall go: something else is selected, or the form is
## closed.
func _forget_removal() -> void:
    _questions += 1
    _remove_id = ""
    _confirm.close()

## The fence of a field is a fence run with the field's id (engine/sim/field.go).
func has_fence(field_id: String) -> bool:
    if world == null:
        return false
    for node in world.placed_objects.values():
        if is_instance_valid(node) and node.has_meta("tags") and node.get_meta("tags").has(FENCE_TAG + field_id):
            return true
    return false

## Say what would go, and ask.
func ask_to_remove(field_id: String, fence_only: bool) -> void:
    if field_id == "" or _busy:
        return
    _forget_removal()
    var mine := _questions
    _remove_id = field_id
    _remove_fence_only = fence_only
    if fence_only:
        _confirm.ask("Remove the fence and the gate of this field? The plants stay.", "Remove the fence", _remove)
        return
    var answer := await _send(HTTPClient.METHOD_POST, "delete", {"field_id": field_id, "dry_run": true})
    if mine != _questions:
        return
    if not answer["ok"]:
        Toast.warning(_refusal(answer))
        return
    _confirm.ask(remove_words(answer["body"]), "Remove the field", _remove)

func remove_words(gone: Dictionary) -> String:
    var parts := PackedStringArray(["%d plants" % int(gone.get("plants", 0))])
    if int(gone.get("fence", 0)) > 0:
        parts.append("the fence")
    if gone.get("gate", false):
        parts.append("the gate")
    if gone.get("crib", false):
        var baskets := int(gone.get("baskets", 0))
        parts.append("the crib with %d baskets of corn" % baskets if baskets > 0 else "the empty crib")
    var words := parts[0]
    for i in range(1, parts.size()):
        words += (" and " if i == parts.size() - 1 else ", ") + parts[i]
    words = "Remove the whole field: %s?" % words
    if gone.get("crib_stays", false):
        words += "\nThe crib stays, for the farmer's other corn."
    return words + "\nThe earth stays bare. The rest can be undone: Scenes, Field…"

func _remove() -> void:
    if _busy or _remove_id == "":
        return
    var id := _remove_id
    var fence_only := _remove_fence_only
    _set_busy(true)
    deselect_wanted.emit()
    _forget_removal()
    var answer := await _send(HTTPClient.METHOD_POST, "delete", {"field_id": id, "only_fence": fence_only})
    _set_busy(false)
    if not answer["ok"]:
        Toast.warning(_refusal(answer))
        return
    _note_undo(answer["body"])
    _show_buttons()


# --- One request ---

## "ok", the "status" and the "body".
func _send(method: int, path: String, body: Dictionary) -> Dictionary:
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = TIMEOUT
    add_child(http)
    var out := {"ok": false, "status": 0, "body": {}}
    if http.request(world.api_base + ROUTE + path, Auth.auth_headers(), method, "" if method == HTTPClient.METHOD_GET else JSON.stringify(body)) == OK:
        var got: Array = await http.request_completed
        if got[0] == HTTPRequest.RESULT_SUCCESS:
            out["status"] = got[1]
            var answer = JSON.parse_string(got[3].get_string_from_utf8())
            if answer is Dictionary:
                out["body"] = answer
                out["ok"] = got[1] == 200
            Auth.check_response(got[1])
    http.queue_free()
    return out

func _refusal(answer: Dictionary) -> String:
    match int(answer["status"]):
        0:
            return "The village did not answer. Look at the ground before you try again."
        401:
            return "You are logged out."
        403:
            return "Only an admin of this village can do that."
        404:
            return "This field is gone."
    if answer["body"].get("code", "") == "farmer":
        return "The farmer does not harvest that any more. Open the form again."
    var words := str(answer["body"].get("error", ""))
    if words == "":
        return "That did not work (%d). Try again in a moment." % int(answer["status"])
    return words.left(1).to_upper() + words.substr(1) + "."
