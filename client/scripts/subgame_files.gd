extends RefCounted
## The big subgames whose art is not in the main file of the web build (LLM-1674). Each has a
## file of its own, which is downloaded when somebody opens the game: subgame_window.gd.
##
## One more subgame: a line here, and its folder in the exclude_filter of the Web preset
## (export_presets.cfg). Then main.gd opens it through subgame_window.gd. Only art goes into
## the folder: scripts stay in the main file, and nothing may preload the art.
##
## The editor, a local run and the tests have the folders and download nothing.

## The name of the game, small letters and hyphens, and its art.
const FOLDERS := {
    "night-watch": "res://assets/night-watch",
    "tray": "res://assets/tray",
}
## Written by tools/pack_subgames.gd before the export: name -> {file, size}. The name of the
## file has a hash of what is in it, so a client only ever gets the art that it was built with.
const LIST := "res://subgames.json"


static func made() -> Dictionary:
    if not FileAccess.file_exists(LIST):
        return {}
    var list = JSON.parse_string(FileAccess.get_file_as_string(LIST))
    return list if list is Dictionary else {}
