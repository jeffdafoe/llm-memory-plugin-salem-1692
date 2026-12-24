extends SceneTree

## The web app manifest that makes the game installable on a home screen
## (LLM-1532): client/web/manifest.json, the link to it in the exported page, and
## the icon and the loading screen with its lamp (LLM-1539). A mistake here shows
## no error in play: the browser only stops offering the install, Chrome's
## full-screen notice comes back, or the loading screen is a still picture.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/app_manifest_test.gd
## Exits 0 when every check passes, 1 if any check fails.

const MANIFEST_PATH := "res://web/manifest.json"
const PRESETS_PATH := "res://export_presets.cfg"
const DEPLOY_PATH := "res://../infrastructure/playbooks/deploy.yml"

var _failures := 0
var _checks := 0


func _initialize() -> void:
    _test_manifest()
    _test_page_links_it()
    _test_icon()
    _test_loading_screen()
    _test_loading_lamp()
    # An abort in a test skips its last checks, so the count is part of the test.
    if _checks != 23:
        _failures += 1
        printerr("[FAIL] %d checks ran, want 23" % _checks)
    print("\n[app_manifest_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[app_manifest_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _test_manifest() -> void:
    var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(MANIFEST_PATH))
    _check("the manifest is a JSON object", parsed is Dictionary, true)
    var manifest: Dictionary = parsed if parsed is Dictionary else {}
    # "standalone" would leave the status bar, and the page would ask for full
    # screen again.
    _check("display", manifest.get("display"), "fullscreen")
    _check("name", manifest.get("name"), ProjectSettings.get_setting("application/config/name"))
    _check("start_url", manifest.get("start_url"), "/")
    # A phone may be held either way; the guard locks a tablet.
    _check("no orientation", manifest.has("orientation"), false)
    var maskable := false
    var known := true
    var small := Image.load_from_file("res://web/icon-192.png")
    for icon: Dictionary in manifest.get("icons", []):
        maskable = maskable or (icon.get("purpose") == "maskable" and icon.get("sizes") == "512x512")
        # The export writes the first next to index.html; the deploy copies the other.
        known = known and icon.get("src") in ["index.icon.png", "icon-192.png"]
    _check("a 512 icon that Android may cut round", maskable, true)
    _check("icons are files the server has", known, true)
    _check("the small icon is 192 x 192", small.get_size() if small != null else Vector2i.ZERO, Vector2i(192, 192))


func _test_page_links_it() -> void:
    var presets := ConfigFile.new()
    _check("the export presets load", presets.load(PRESETS_PATH), OK)
    var options := "preset.0.options"
    var head: String = presets.get_value(options, "html/head_include", "")
    _check("the page links the manifest", head.contains('<link rel="manifest" href="manifest.json">'), true)
    # Its service worker would serve the game from a saved copy after a deploy.
    _check("Godot's own PWA export is off",
        presets.get_value(options, "progressive_web_app/enabled", true), false)
    _check("the export writes the icons", presets.get_value(options, "html/export_icon", false), true)


func _test_icon() -> void:
    var path: String = ProjectSettings.get_setting("application/config/icon", "")
    var icon := load(path) as Texture2D if path != "" else null
    _check("the icon is 512 x 512", icon.get_size() if icon != null else Vector2.ZERO, Vector2(512, 512))


## The picture fades out to its corner colour, so the page behind it must have the
## same one, or its square edge shows (tools/app-icon/build.py).
func _test_loading_screen() -> void:
    var path: String = ProjectSettings.get_setting("application/boot_splash/image", "")
    var picture := load(path) as Texture2D if path != "" else null
    _check("the loading screen has a picture", picture != null, true)
    var corner := picture.get_image().get_pixel(0, 0) if picture != null else Color.WHITE
    var page: Color = ProjectSettings.get_setting("application/boot_splash/bg_color", Color.BLACK)
    _check("the page has the picture's edge colour", page.to_html(false), corner.to_html(false))


## The lamp needs both scripts in the page, the art before the lamp, both files on
## the server, and the game's call to put it out. Without that call it covers the
## game for good.
func _test_loading_lamp() -> void:
    var presets := ConfigFile.new()
    presets.load(PRESETS_PATH)
    var head: String = presets.get_value("preset.0.options", "html/head_include", "")
    var art := head.find('<script src="loading-art.js" defer></script>')
    var lamp := head.find('<script src="loading.js" defer></script>')
    _check("the page has the lamp after its art", art >= 0 and lamp > art, true)
    var deploy := FileAccess.get_file_as_string(ProjectSettings.globalize_path(DEPLOY_PATH))
    for file: String in DirAccess.get_files_at("res://web"):
        if file != ".gdignore":
            _check("the deploy copies %s" % file, deploy.contains("\n        - %s\n" % file), true)
    var script := FileAccess.get_file_as_string("res://web/loading.js")
    var main := FileAccess.get_file_as_string("res://scripts/main.gd")
    _check("the game puts out the lamp that the page has",
        script.contains("window.salemLamp = { loaded, out }") and main.contains("window.salemLamp.out(%.2f)"), true)
    _check("the game fills the bar that the page has", main.contains("window.salemLamp.loaded("), true)
    _check("a late lamp sees that the game is ready",
        script.contains("window.salemGameReady ||") and main.contains("window.salemGameReady = true;"), true)
