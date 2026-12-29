extends "res://tests/upright_phone_render_check.gd"
## SCRATCH, LLM-1638: draws new mail, the menu, the letters and a request to join over the
## real client: the top bar, the ticker, the talk panel, and a copy of the live village
## (terrain, objects and people, from GET requests; the copies are not in the repo).
## Windowed, by hand, after an import:
##   godot_console --audio-driver Dummy --position -4000,-4000 --path client --resolution 1280x720 \
##       --script res://scratch/join_notice/render.gd -- outside desktop pulse new
## Words: "desktop" (--resolution 1280x720), "tablet upright window" (800x1280) or
## "upright" (a phone, 640x360). "pulse": new mail takes turns with the game's name, "two"
## with a second picture, "gif" one round in GIF_FRAMES pictures, "new" with the banner.
## "menu", with "settings" or "today" (as it is without this). "attention open": what needs
## the player; "letters open": his letters; "open": the requests alone, "many" for five of them, "pick" for one out of the
## list. Without "outside" the player sits in the Tavern; that needs the clothes of ten
## people in ROWS (rooms_render_check.gd): [{"layers": [...]}].
## OUT is where the pictures go, DATA and ASSETS where the copies are.

const JoinLook := preload("res://scratch/join_notice/join_look.gd")

# Loaded when used: at the start of a --script run the autoloads that they name are not there yet.
const HERE := "res://scratch/join_notice/"
const DATA := "C:/temp/llm/llm1638-"
const ASSETS := "C:/temp/llm/llm1629/live-assets.json"
const OUT := "C:/temp/llm/llm1638-pictures/"
const GIF_FRAMES := 36
const PLAYER_AT := Vector2(50.5, 24.5)
const REQUESTS := [
    {"name": "Beverly", "address": "https://beverly.example.com", "since": "December 29, 9:12 am", "waited": "4 hours", "code": "K7QM-2XRD"},
    {"name": "Ipswich", "address": "https://ipswich.example.net", "since": "December 28, 6:40 pm", "waited": "19 hours", "code": "B4TN-90HS"},
    {"name": "Marblehead", "address": "https://play.marblehead.example.org", "since": "December 28, 11:03 am", "waited": "1 day", "code": "XW3E-7PJA"},
    {"name": "[b]Gloucester[/b] Harbour and all the villages of Cape Ann", "address": "https://a-very-long-name-of-a-server.villages.example.com:8443/salem", "since": "December 27, 8:15 am", "waited": "2 days", "code": "5GDY-C8KV"},
    {"name": "Andover", "address": "https://andover.example.com", "since": "December 26, 2:27 pm", "waited": "3 days", "code": "M2RF-6ZQT"},
]

var _map_root: Node2D = null
var _letter: Node2D = null
var _gif := 0


func _run_once() -> void:
    super()
    if _vp != root:
        # The banner is an autoload in the window: bring it to the screen that is drawn.
        root.get_node("Toast").reparent(_vp)
        _vp.get_node("Toast")._place()
    _build_village()
    if _words.has("outside"):
        _talk.context_label.text = "Outside the Tavern"
    _bar.set_purse(37, [])
    var editor_layer := CanvasLayer.new()
    _vp.add_child(editor_layer)
    var ticker: PanelContainer = load("res://scripts/village_ticker.gd").new()
    editor_layer.add_child(ticker)
    ticker.push("The day lies clear and sharp upon the village, and the cold keeps close to door and window as if it would enter every hearth.")
    ticker.set("_label_x", 60.0)
    var requests: Array = REQUESTS if _words.has("many") else REQUESTS.slice(0, 1)
    if _words.has("pulse"):
        var pictures := ["letter"]
        if _words.has("two"):
            pictures.append("horse")
        _letter = load(HERE + "name_turns.gd").over(_bar.title_label, root.get_node("OrientationGuard").top_bar_height(), pictures)
        _letter.running = false
        _letter.pose(_letter.SLOT * 1.5)
        if _words.has("new"):
            var toast: CanvasLayer = root.get_node_or_null("Toast")
            if toast == null:
                toast = _vp.get_node("Toast")
            toast.notice(JoinLook.sentence(requests))
    if _words.has("menu") and not _words.has("today"):
        load(HERE + "menu_with_letters.gd").dress(_bar.menu, 2, 1, _words.has("settings"))
    if _words.has("open"):
        var kind := "attention_panel.gd" if _words.has("attention") else ("mailbox_panel.gd" if _words.has("letters") else "join_requests_panel.gd")
        var panel: CanvasLayer = load(HERE + kind).new()
        _vp.add_child(panel)
        panel.open(requests, requests.size() / 2 if _words.has("pick") else -1)


func _json(path: String) -> Variant:
    return JSON.parse_string(FileAccess.get_file_as_string(path))


func _build_village() -> void:
    _map_root = Node2D.new()
    _vp.add_child(_map_root)
    var t: Dictionary = _json(DATA + "umbilical-terrain.json")
    var land: Dictionary = t["land"]
    var first := Vector2i(int(land["x"]), int(land["y"]))
    var map: Array = []
    for r in t["rows"]:
        var row: Array = []
        for c in str(r):
            row.append(int(c))
        map.append(row)
    var ground := Node2D.new()
    ground.set_script(load("res://scripts/terrain_renderer.gd"))
    ground.set("map_data", map)
    ground.set("map_width", int(land["w"]))
    ground.set("map_height", int(land["h"]))
    ground.position = Vector2(first * 32)
    _map_root.add_child(ground)
    ground.call("rebuild")
    ground.call("set_season", "winter", true)
    var things := Node2D.new()
    things.y_sort_enabled = true
    _map_root.add_child(things)
    _place_objects(things)
    _place_people(things)
    var cam := Camera2D.new()
    cam.position = PLAYER_AT * 32.0 + Vector2(0, 60)
    _map_root.add_child(cam)
    cam.make_current()


func _place_objects(parent: Node2D) -> void:
    var raw = _json(ASSETS)
    var list: Array = raw if raw is Array else raw.values().filter(func(v): return v is Array)[0]
    var by := {}
    for a in list:
        by[a["id"]] = a
    for o in _json(DATA + "umbilical-objects.json")["objects"]:
        var a = by.get(o["asset_id"])
        if a == null:
            continue
        for st in a["states"]:
            if st["state"] != o["current_state"] or not ResourceLoader.exists(st["sheet"]):
                continue
            var tex := AtlasTexture.new()
            tex.atlas = load(st["sheet"])
            tex.region = Rect2(st["src_x"], st["src_y"], st["src_w"], st["src_h"])
            var s := Sprite2D.new()
            s.texture = tex
            s.centered = false
            s.offset = -Vector2(st["src_w"] * a["anchor_x"], st["src_h"] * a["anchor_y"])
            s.scale = Vector2.ONE * float(a["render_scale"])
            s.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
            s.position = Vector2(o["position"]["x"], o["position"]["y"])
            parent.add_child(s)
            break


## The people who are outdoors stand where they were; a few stand near the player.
func _place_people(parent: Node2D) -> void:
    var moved := {"Jefferey": PLAYER_AT, "John Ellis": PLAYER_AT + Vector2(1.6, -0.1), "Lewis Walker": PLAYER_AT + Vector2(-1.5, 0.7),
        "Prudence Ward": Vector2(45.5, 13.5), "Constance Scott": Vector2(56.5, 25.0)}
    var facing := {"Jefferey": "east", "John Ellis": "west", "Lewis Walker": "east", "Constance Scott": "west"}
    for who in _json(DATA + "agents.json"):
        var sprite = who.get("sprite")
        if sprite == null or not sprite.has("layers"):
            continue
        var at := Vector2(who["x"], who["y"]) + Vector2(0.5, 0.5)
        if moved.has(who["display_name"]):
            at = moved[who["display_name"]]
        elif who.has("inside_structure_id"):
            continue
        var sheets := {}
        for path in PaperDoll.sheet_paths(sprite):
            sheets[path] = load(path)
        var doll := PaperDoll.new()
        doll.setup(sprite, sheets)
        doll.centered = false
        doll.position = at * 32.0 - Vector2(128 * PaperDoll.ANCHOR.x, 128 * PaperDoll.ANCHOR.y)
        parent.add_child(doll)
        var way: String = facing.get(who["display_name"], "south")
        for motion in ["_idle", "_walk"]:
            if doll.sprite_frames != null and doll.sprite_frames.has_animation(way + motion):
                doll.animation = way + motion
                break
        doll.pause()


func _tick() -> void:
    _frames += 1
    if _frames < STEP_FRAMES:
        return
    DirAccess.make_dir_recursive_absolute(OUT)
    if _words.has("gif"):
        # GIF_FRAMES pictures through one pulse; the pose set now is drawn before the next tick.
        if _gif > 0:
            var shot := _vp.get_texture().get_image()
            shot.get_region(Rect2i(0, 0, mini(shot.get_width(), 640), 200)).save_png("%sgif-%s-%02d.png" % [OUT, "-".join(_words), _gif - 1])
        if _gif == GIF_FRAMES:
            quit(0)
            return
        _letter.pose(_letter.round_seconds() * _gif / GIF_FRAMES)
        _gif += 1
        return
    var path := "%s%s.png" % [OUT, "-".join(_words)]
    _vp.get_texture().get_image().save_png(path)
    print("saved ", path, " visible ", _vp.get_visible_rect().size, " picture ", _vp.get_texture().get_size(), " bar needs ", _bar.get_combined_minimum_size(), " bar has ", _bar.size, " talk top ", _talk.talk_sheet.get_global_rect())
    quit(0)
