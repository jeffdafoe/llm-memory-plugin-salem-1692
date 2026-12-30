extends "res://scripts/brown_window.gd"

## The camp fire window (LLM-798). A click on the player's own camp fire while
## it is out (unlit, or burnt to ashes) opens it: "Sleeping with a fire will give
## you better rest." with [Light it] / [Leave] — every time, as it is the only
## place the player is told what the fire is for. Light it plays the FIRE game
## (repair_games.gd Fire, drawn by repair_stage.gd): strike a spark, then blow
## the ember into the gold. A win POSTs pc/camp/light; the engine lights the fire
## and its sprite turns on the object frame. A refusal (walked off, the fire lit
## meanwhile) shows the engine's line.
##
## Its frame is brown_window.gd; main.gd blocks world input while it is open
## (opened / closed).

const StageScript = preload("res://scripts/repair_stage.gd")

## The engine lit the fire.
signal lit()

## Test seam: when set, called with (on_done: Callable) in place of the POST;
## on_done takes (code: int, body: String).
var send_hook: Callable

var fire_id := ""

var title_label: Label = null
var prompt_label: Label = null
var hint_label: Label = null
var status_label: Label = null
var stage: Control = null
var light_button: Button = null
var leave_button: Button = null

## Bumped on every open and close: a light answer carries the generation it
## was sent in, and one from an earlier opening is dropped.
var _gen := 0
var _sending := false


func _ready() -> void:
    shade = 0.4
    gap = 10
    super()
    set_process(false)


func _build_contents() -> void:
    title_label = _words("Your camp fire", 20, COLOR_TITLE)
    prompt_label = _words("", 16)
    _column.add_child(title_label)
    _column.add_child(prompt_label)

    stage = Control.new()
    stage.set_script(StageScript)
    stage.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
    stage.visible = false
    _column.add_child(stage)
    stage.round_won.connect(_on_round_won)
    stage.finish_shown.connect(_on_finish_shown)

    hint_label = _words("", 14, COLOR_HINT)
    status_label = _words("", 14, COLOR_REFUSED)
    _column.add_child(hint_label)
    _column.add_child(status_label)

    var buttons := _button_row()
    _column.add_child(buttons)
    light_button = _button(_on_light_pressed, "Light it")
    leave_button = _button(close, "Leave")
    buttons.add_child(light_button)
    buttons.add_child(leave_button)


## The fire as it stands (`broken`) and burning (`sound`), as stage layers: the
## fire asset's unlit and burning sprites from the catalog, anchored as world.gd
## anchors a placement. Empty when the catalog does not have them.
static func fire_layers() -> Dictionary:
    var out := {"broken": [], "sound": []}
    var catalog = Engine.get_main_loop().root.get_node_or_null("Catalog") if Engine.get_main_loop() is SceneTree else null
    if catalog == null:
        return out
    var asset: Dictionary = catalog.assets.get(Camp.FIRE_ASSET_ID, {})
    var anchor := Vector2(float(asset.get("anchorX", asset.get("anchor_x", 0.5))), float(asset.get("anchorY", asset.get("anchor_y", 0.85))))
    for pair in [["broken", "unlit"], ["sound", "burning"]]:
        var info = catalog.get_state(Camp.FIRE_ASSET_ID, pair[1])
        if info == null:
            continue
        var tex = catalog.get_sprite_texture(info)
        if tex == null:
            continue
        out[pair[0]].append({"tex": tex, "pos": -tex.get_size() * anchor})
    return out


## Ask whether to light the player's fire, `fid`.
func open(fid: String) -> void:
    _gen += 1
    fire_id = fid
    prompt_label.text = Camp.FIRE_PROMPT
    title_label.visible = true
    prompt_label.visible = true
    stage.visible = false
    hint_label.text = ""
    status_label.text = ""
    light_button.visible = true
    light_button.disabled = false
    _sending = false
    set_process(false)
    _come_up()


func close() -> void:
    if not visible:
        return
    fire_id = ""
    set_process(false)
    if stage.game != null:
        stage.playing = false
    _gen += 1
    _sending = false
    super()


func _on_light_pressed() -> void:
    var layers := fire_layers()
    title_label.visible = false     # the stage draws it
    prompt_label.visible = false
    light_button.visible = false
    status_label.text = ""
    stage.visible = true
    stage.setup("Your camp fire", "fire", layers["broken"], layers["sound"], 1, 0, "")
    stage.start_game()
    set_process(true)


func _process(_dt: float) -> void:
    if stage.game != null and stage.playing:
        hint_label.text = stage.game.hint()


## The fire caught: tell the engine. The game holds on the caught ember until
## the answer comes.
func _on_round_won(_perfect: bool) -> void:
    if _sending:
        return
    _sending = true
    hint_label.text = ""
    var gen := _gen
    if send_hook.is_valid():
        send_hook.call(func(code: int, body: String): _on_light_response(code, body, gen))
        return
    # One request per light, freed when it answers, so an answer can only ever
    # reach the opening that sent it.
    var http := HTTPRequest.new()
    # A stalled request still answers (and frees itself) after this.
    http.timeout = 15.0
    http.accept_gzip = false
    add_child(http)
    http.request_completed.connect(func(_result: int, code: int, _headers: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        _on_light_response(code, body.get_string_from_utf8(), gen))
    var err := http.request(Auth.api_base + "/api/village/pc/camp/light", Auth.auth_headers(), HTTPClient.METHOD_POST, "")
    if err != OK:
        http.queue_free()
        _on_light_response(0, "", gen)


func _on_light_response(code: int, body: String, gen: int) -> void:
    if gen != _gen:
        return
    _sending = false
    if not visible:
        return
    if code >= 200 and code < 300:
        stage.finish(0)
        lit.emit()
        return
    if code == 401 or code == 403:
        Auth.check_response(code)
    stage.playing = false
    status_label.text = refusal_line(body)


## The engine's refusal as a line for the player, or a plain one when the body
## carries none.
static func refusal_line(body: String) -> String:
    var parsed = JSON.parse_string(body) if body != "" else null
    if parsed is Dictionary:
        var msg := str(parsed.get("error", "")).strip_edges()
        if msg != "":
            return msg.substr(0, 1).to_upper() + msg.substr(1)
    return "The fire would not take. Try again in a moment."


func _on_finish_shown() -> void:
    close()


func _unhandled_input(event: InputEvent) -> void:
    if not visible or not stage.visible:
        return
    if event is InputEventKey and event.pressed and not event.echo and event.keycode in [KEY_SPACE, KEY_ENTER]:
        stage.press_key()
        get_viewport().set_input_as_handled()
