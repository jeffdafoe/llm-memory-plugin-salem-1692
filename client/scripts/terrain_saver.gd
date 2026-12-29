extends Node
## Saves the land that an admin paints in the editor (LLM-1489). A child of world.gd,
## which has the land itself (map_data).
##
## A save is the whole land, so it names the version it was painted on, and the engine
## refuses it when the land has changed since. One save runs at a time: the next one
## needs the version that comes back from it.
##
## Land that is not saved yet is also kept in the browser, and goes out at the next
## login. It is put away only when the engine has answered.

const CACHE_KEY: String = "salem_terrain_unsaved"
const TIMEOUT_SECONDS: float = 30.0
## The land that every village starts with: its first tile, width and height
## (sim.StartArea in the engine). Only for _version_of.
const START_AREA: Array[int] = [-100, -136, 260, 204]

## A save has ended, well or not. The next one may have begun already.
signal save_ended

var world: Node = null
## The version of the engine's land that map_data comes from. "" when it has none.
var version: String = ""
## False until the engine's land has arrived, and again while new land is on its way that this
## page knows of. Nothing can be painted then.
var loaded: bool = false
## The engine is making the land bigger, or takes that back (land_size.gd). Nobody paints
## meanwhile, not even when the form is closed: the strokes would be on the old land.
var held: bool = false
## Seconds until a load is tried again that has failed while loaded is false.
var load_again: float = 3.0
## The last version that the engine told of, and how often it did.
var news: String = ""
var news_count: int = 0

# Each painted cell counts one; what is above _saved_edits is not saved.
var _edits: int = 0
var _saved_edits: int = 0
var _saving: bool = false
# Versions that were sent and got no answer. The engine may have taken one of them.
var _unanswered: Array = []
# The newest version that the engine told of while a save was running.
var _heard: String = ""
# What this tab has put in the browser. Another tab uses the same place.
var _kept: String = ""

func painted() -> void:
    _edits += 1

func unsaved() -> bool:
    return _edits != _saved_edits

## The engine says that the land changed. Returns true when it must be loaded. Our own
## save says so too, and may do it before its answer is here, so during a save this waits
## for the answer.
func land_changed(new_version: String) -> bool:
    news = new_version
    news_count += 1
    if _saving:
        _heard = new_version
        return false
    return new_version != version

func save() -> void:
    if not unsaved():
        return
    var land: PackedByteArray = _flat()
    var sent_version: String = _version_of(land)
    var payload: Dictionary = {
        "width": world.map_width,
        "height": world.map_height,
        "data": Marshalls.raw_to_base64(land),
        "base": version,
    }
    # Before the request, so that a closed tab or a login that has ended loses nothing.
    var sending: bool = not _saving and Auth.is_authenticated()
    if sending:
        _unanswered.append(sent_version)
    var kept: Dictionary = payload.duplicate()
    kept["unanswered"] = _unanswered
    kept["corner_x"] = world.first_tile.x
    kept["corner_y"] = world.first_tile.y
    _keep(JSON.stringify(kept))
    # A save that is running starts the next one when it ends.
    if not sending:
        return
    var http := HTTPRequest.new()
    http.accept_gzip = false
    http.timeout = TIMEOUT_SECONDS
    add_child(http)
    var sent: int = _edits
    http.request_completed.connect(func(result: int, code: int, _headers: PackedStringArray, body: PackedByteArray):
        http.queue_free()
        _on_answer(result, code, body, sent)
        save_ended.emit()
    )
    _saving = true
    if http.request(world.api_base + "/api/village/terrain", Auth.auth_headers(), HTTPClient.METHOD_PUT, JSON.stringify(payload)) != OK:
        http.queue_free()
        _on_answer(HTTPRequest.RESULT_REQUEST_FAILED, 0, PackedByteArray(), sent)

## Saves what is painted and waits for the end of it. False when some of it is still unsaved.
## A painting that the engine has refused is gone, and then the land is on its way (save).
func settle() -> bool:
    save()
    while _saving:
        await save_ended
    return not unsaved()

func _on_answer(result: int, code: int, body: PackedByteArray, sent: int) -> void:
    _saving = false
    var heard: String = _heard
    _heard = ""
    var engine_version = null
    if result == HTTPRequest.RESULT_SUCCESS and code in [200, 409]:
        var answer = JSON.parse_string(body.get_string_from_utf8())
        if answer is Dictionary and answer.get("version") is String:
            engine_version = answer["version"]
    if code == 200 and engine_version != null:
        version = engine_version
        loaded = true # this very land is the engine's now
        _unanswered.clear()
        _saved_edits = sent
        if unsaved():
            save()
            return
        _put_away()
        if heard != "" and heard != version:
            world.reload_terrain()
        return
    if code == 409 and engine_version != null and engine_version in _unanswered \
            and engine_version != version:
        # The land changed by an earlier save of ours, whose answer was lost.
        version = engine_version
        _unanswered.clear()
        save()
        return
    if result == HTTPRequest.RESULT_SUCCESS and code in [400, 403, 409]:
        # The engine will never take this land. Show the land as it is.
        _put_away()
        _unanswered.clear()
        _saved_edits = _edits
        if code == 409:
            Toast.error("The land changed after you loaded it, so your painting was not saved. Here is the land as it is now.")
        else:
            Toast.error("The village did not take your painting, so it was not saved.")
        # What is painted before the land is here would be refused too.
        loaded = false
        world.reload_terrain()
        return
    # An ended login, or an engine that is not there. The painting stays, and goes out
    # with the next stroke, the next login or when the connection is back.
    if Auth.check_response(code):
        Toast.warning("Your painting is not saved yet. It is kept in this browser and sent again later.")

## Takes back the land that an earlier session could not save, and sends it. Returns
## false when there is none.
func restore() -> bool:
    if unsaved():
        save()
        return true
    var kept: String = _read_cache()
    if kept == "":
        return false
    var payload = JSON.parse_string(kept)
    # Without a base it comes from a client before LLM-1489. No engine took those
    # saves, so the land in it can be months old.
    var bytes := PackedByteArray()
    var width := 0
    var height := 0
    if payload is Dictionary and payload.get("base") is String and payload.get("data") is String:
        width = int(payload.get("width", 0))
        height = int(payload.get("height", 0))
        bytes = Marshalls.base64_to_raw(payload["data"])
    if width < 1 or height < 1 or bytes.size() != width * height:
        _write_cache("")
        return false
    _kept = kept
    # With its own size and place. If the village has another size by now, the engine refuses
    # this save, and the village's land is loaded. Without a corner it was kept by a page
    # that counted tiles in another way, before any village had grown.
    world.set_terrain_bytes(bytes, width, height, Vector2i(int(payload.get("corner_x", START_AREA[0])), int(payload.get("corner_y", START_AREA[1]))))
    version = payload["base"]
    loaded = true
    if payload.get("unanswered") is Array:
        _unanswered = payload["unanswered"]
    painted()
    save()
    return true

func _flat() -> PackedByteArray:
    var bytes := PackedByteArray()
    for row in world.map_data:
        bytes.append_array(PackedByteArray(row))
    return bytes

## The version that the engine gives this land (Terrain.Version in the engine): where it
## lies counts once it is not the start's.
func _version_of(land: PackedByteArray) -> String:
    var hash := HashingContext.new()
    hash.start(HashingContext.HASH_SHA256)
    hash.update(land)
    var first: Vector2i = world.first_tile
    var area: Array[int] = [first.x, first.y, world.map_width, world.map_height]
    if area != START_AREA:
        hash.update(("%d,%d,%d,%d" % area).to_utf8_buffer())
    return hash.finish().hex_encode()

# --- Kept in the browser (localStorage). Other builds have none. ---

func _keep(text: String) -> void:
    _kept = text
    _write_cache(text)

## Another tab may have kept a painting of its own since.
func _put_away() -> void:
    if _read_cache() == _kept:
        _write_cache("")
    _kept = ""

func _write_cache(text: String) -> void:
    if not OS.has_feature("web"):
        return
    if text == "":
        JavaScriptBridge.eval("localStorage.removeItem('%s')" % CACHE_KEY)
    else:
        # Stringified a second time, as a JavaScript string.
        JavaScriptBridge.eval("localStorage.setItem('%s', %s)" % [CACHE_KEY, JSON.stringify(text)])

func _read_cache() -> String:
    if not OS.has_feature("web"):
        return ""
    var raw = JavaScriptBridge.eval("localStorage.getItem('%s') || ''" % CACHE_KEY, true)
    return raw if raw is String else ""
