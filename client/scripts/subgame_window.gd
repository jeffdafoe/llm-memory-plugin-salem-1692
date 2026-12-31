extends "res://scripts/brown_window.gd"
## Fetches the art of a big subgame when somebody opens it, and then opens it (LLM-1674).
## Which games these are, and how to add one, is in subgame_files.gd.
##
##   window.bring("night-watch", "The Night Watch", night_watch_layer.open)
##
## Once the art is here it stays until the page is left, and the game opens at once. Closing
## the window gives it up.

const Files := preload("res://scripts/subgame_files.gd")

## Godot takes one piece a frame, and its own size would make a good line slow.
const PIECE := 1 << 20
const NO_FILE := 404
const FAILED := "It could not be fetched. Check your connection, then try again."
## The deploy that made this page made its file too. If that is gone, there is a newer one.
const TOO_OLD := "A new version of Salem is out. Reload the page to play."

## What a test sets.
var folders: Dictionary = Files.FOLDERS
var made: Dictionary = Files.made()
var from: String = ""
## Seconds without a single byte, after which the line counts as dead.
var patience := 30.0

var words: Label = null
var bar: ProgressBar = null
var again: Button = null

var _http: HTTPRequest = null
var _game := ""
var _act := Callable()
## Frames until the game opens, so that the full bar is seen while its pictures load; -1
## while there is nothing to open.
var _opens_in := -1
var _bytes := 0
var _waited := 0.0
## The last download in this page came to nothing.
var _failed := false


func _ready() -> void:
    gap = 14
    super()
    from = Auth.api_base
    _http = HTTPRequest.new()
    _http.accept_gzip = false  # a browser has unpacked it already
    _http.download_chunk_size = PIECE
    _http.request_completed.connect(_on_fetched)
    add_child(_http)
    set_process(false)


func _build_contents() -> void:
    title_label = _words("", 22, COLOR_TITLE)
    _column.add_child(title_label)
    words = _words("", 17, COLOR_TEXT, 340.0)
    _column.add_child(words)
    bar = ProgressBar.new()
    bar.max_value = 1.0
    bar.step = 0.0
    bar.show_percentage = false
    bar.custom_minimum_size.y = _px(14)
    bar.add_theme_stylebox_override("background", PeriodTheme.box(Color(0.07, 0.05, 0.03), PeriodTheme.COLOR_BORDER))
    var full := PeriodTheme.box(Color(0.85, 0.64, 0.29), Color(0.0, 0.0, 0.0, 0.0))
    bar.add_theme_stylebox_override("fill", full)
    _column.add_child(bar)
    var row := _button_row()
    again = _button(_fetch, "Try again", true)
    row.add_child(again)
    row.add_child(_button(close, "Close"))
    _column.add_child(row)


## Calls act, which opens the game, when its art is here.
func bring(game: String, title: String, act: Callable) -> void:
    if visible:
        return
    if DirAccess.dir_exists_absolute(folders[game]):
        act.call()
        return
    _game = game
    _act = act
    title_label.text = title
    _fetch()
    _come_up()


func close() -> void:
    _http.cancel_request()
    _opens_in = -1
    set_process(false)
    super()


func _fetch() -> void:
    if not made.has(_game):
        _fail(FAILED)
        return
    words.text = "Fetching the game, %.1f MB. This is only needed the first time." % (made[_game]["size"] / 1e6)
    bar.value = 0.0
    bar.visible = true
    again.visible = false
    _opens_in = -1
    # Not in user://: a browser stores that for good, and it keeps the file by itself.
    _http.download_file = _kept_at()
    _http.body_size_limit = int(made[_game]["size"])
    _bytes = 0
    _waited = 0.0
    # A browser joins a second request for a file to one that still runs, and the first may
    # hang on a dead line. This makes it ask again.
    var headers := PackedStringArray(["Cache-Control: no-cache"]) if _failed else PackedStringArray()
    if _http.request("%s/subgames/%s" % [from, made[_game]["file"]], headers) != OK:
        _fail(FAILED)
        return
    set_process(true)


func _kept_at() -> String:
    return OS.get_temp_dir().path_join(made[_game]["file"])


func _fail(why: String) -> void:
    _failed = true
    set_process(false)
    words.text = why
    bar.visible = false
    again.visible = why == FAILED


func _on_fetched(result: int, code: int, _headers: PackedStringArray, _body: PackedByteArray) -> void:
    if result == HTTPRequest.RESULT_SUCCESS and code == NO_FILE:
        _fail(TOO_OLD)
        return
    # Without the right size it is a piece of the file, or a page of somebody in between.
    if result != HTTPRequest.RESULT_SUCCESS or code != 200 or _size_of(_kept_at()) != int(made[_game]["size"]):
        _fail(FAILED)
        return
    # false: it adds to what the client has and replaces nothing.
    if not ProjectSettings.load_resource_pack(_kept_at(), false):
        _fail(FAILED)
        return
    _failed = false
    bar.value = 1.0
    _opens_in = 2


static func _size_of(path: String) -> int:
    var file := FileAccess.open(path, FileAccess.READ)
    return file.get_length() if file != null else -1


func _process(delta: float) -> void:
    if _opens_in < 0:
        var bytes := _http.get_downloaded_bytes()
        bar.value = bytes / float(made[_game]["size"])
        # The first frame of a tab that was in the background is very long.
        _waited = _waited + minf(delta, 1.0) if bytes == _bytes else 0.0
        _bytes = bytes
        if _waited > patience:
            _http.cancel_request()
            _fail(FAILED)
        return
    # Something came over this window meanwhile, such as a knock at the door: it goes first.
    if _covered():
        return
    if _opens_in > 0:
        _opens_in -= 1
        return
    var act := _act
    close()
    act.call()
