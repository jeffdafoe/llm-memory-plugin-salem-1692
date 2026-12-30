extends "res://scripts/brown_window.gd"

## The door popup (LLM-785). A click on a house the player may not walk into
## takes them to its door; arriving there, this asks whether to knock: the
## house's name, "You stand at the door.", and [Knock] / [Leave]. Knock emits
## knocked(structure_id) — main.gd plays the knock and POSTs pc/knock; whoever
## is in comes to the door (the talk panel opens) or nobody does (a private
## knock_unanswered line). Leave, Esc or a click on the backdrop just closes
## it; the player stays at the door, and a click on the house brings it back.
##
## After a knock nobody answers (LLM-19), main.gd reopens it as
## open_unanswered: "No one answers." and [Leave a note] / [Leave]. Leave a note
## emits note_requested with the people of the house a note may be for, and
## main.gd opens the note window — unless the player lacks a quill and ink or
## parchment (LLM-799), when it says so instead.
##
## Its frame is brown_window.gd; main.gd blocks world input while it is open
## (opened / closed).

const PROMPT := "You stand at the door."
const NO_ANSWER := "No one answers."
## Seconds from a knock to "No one answers." (LLM-805): the knock itself
## (knock.ogg, 0.6 s) and a short silence while nobody comes. main.gd holds the
## popup and world.gd the engine's knock_unanswered line until then.
const ANSWER_WAIT := 1.8

## The player chose to knock on structure_id's door.
signal knocked(structure_id: String)
## After no answer, the player chose to leave a note (LLM-19). recipients are
## the knock response's note_for: [{id, name}].
signal note_requested(structure_id: String, title: String, recipients: Array)

var structure_id := ""

var title_label: Label = null
var prompt_label: Label = null
var knock_button: Button = null
var note_button: Button = null
var leave_button: Button = null

## The people a note may be for, while open after no answer; empty otherwise.
var _recipients: Array = []
## LLM-799: the knock response's note_lack — what the player needs to write a
## note ("" when they hold a quill and ink and parchment). Leave a note shows
## it in place of opening the note window.
var _note_lack := ""


func _ready() -> void:
    shade = 0.4
    gap = 10
    super()


func _build_contents() -> void:
    title_label = _words("", 20, COLOR_TITLE)
    prompt_label = _words(PROMPT, 16)
    _column.add_child(title_label)
    _column.add_child(prompt_label)

    var buttons := _button_row()
    _column.add_child(buttons)
    knock_button = _button(_on_knock_pressed, "Knock")
    note_button = _button(_on_note_pressed, "Leave a note")
    note_button.visible = false
    leave_button = _button(close, "Leave")
    buttons.add_child(knock_button)
    buttons.add_child(note_button)
    buttons.add_child(leave_button)


## Whether `person` (a world container) stands at the door of `house` (a placed
## building): on its loiter pin or one of the eight tiles round it — the
## engine's own "at the door" (AtDoorOf / ActorAtObjectPin), so an arrival
## frame for some other walk cannot open the popup for this house.
static func at_door(person: Node2D, house: Node2D) -> bool:
    if person == null or house == null or not is_instance_valid(person) or not is_instance_valid(house):
        return false
    return StallScenes.at_pin(StallScenes.standing_tile(person), StallScenes.pin_tile(house))


## Seconds still to wait before telling a knock made at knocked_msec (both
## Time.get_ticks_msec()) that nobody came. 0 once ANSWER_WAIT has passed.
static func answer_wait_left(knocked_msec: int, now_msec: int) -> float:
    return maxf(0.0, ANSWER_WAIT - (now_msec - knocked_msec) / 1000.0)


## Whether the player (pc_id in placed_npcs) still stands at the door of sid (in
## placed_objects). Either may have gone (freed) while a knock's answer waited;
## that is "no", checked before at_door, whose typed parameters a freed node
## must not reach.
static func player_at_door(placed_npcs: Dictionary, placed_objects: Dictionary, pc_id: String, sid: String) -> bool:
    var person = placed_npcs.get(pc_id)
    var house = placed_objects.get(sid)
    if not is_instance_valid(person) or not is_instance_valid(house):
        return false
    return at_door(person, house)


## Ask at the door of `sid`, named `title` (the house's name). Opening again
## while open just retitles it.
func open(sid: String, title: String) -> void:
    _show(sid, title, PROMPT, [])


## After a knock nobody answered at `sid` (LLM-19): "No one answers." and, when
## the house has anyone a note may be for, Leave a note. note_lack is what the
## player needs to write one (LLM-799), "" when they hold it.
func open_unanswered(sid: String, title: String, recipients: Array, note_lack: String = "") -> void:
    _show(sid, title, NO_ANSWER, recipients, note_lack)


func _show(sid: String, title: String, prompt: String, recipients: Array, note_lack: String = "") -> void:
    structure_id = sid
    _recipients = recipients.duplicate()
    _note_lack = note_lack
    title_label.text = title
    title_label.visible = title != ""
    prompt_label.text = prompt
    var unanswered := prompt == NO_ANSWER
    knock_button.visible = not unanswered
    note_button.visible = unanswered and not _recipients.is_empty()
    _come_up()


func close() -> void:
    if not visible:
        return
    structure_id = ""
    _recipients = []
    _note_lack = ""
    super()


func _on_knock_pressed() -> void:
    var sid := structure_id
    close()
    if sid != "":
        knocked.emit(sid)


func _on_note_pressed() -> void:
    if _recipients.is_empty():
        return
    if _note_lack != "":
        prompt_label.text = _note_lack
        note_button.visible = false
        return
    var sid := structure_id
    var title := title_label.text
    var recipients := _recipients
    close()
    if sid != "" and not recipients.is_empty():
        note_requested.emit(sid, title, recipients)
