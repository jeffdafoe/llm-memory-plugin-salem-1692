extends SceneTree
## Is the web build whole? Runs the finished main file, without the project, and adds the
## file of each subgame as the client does. infrastructure/export-client.sh runs it last:
##   godot --headless --main-pack <dist>/index.pck --script res://tools/check_subgames.gd -- <folder of the files>

const Files := preload("res://scripts/subgame_files.gd")


func _init() -> void:
    # A script error ends only this function. Then the run must not count as good.
    quit(1)
    var from := OS.get_cmdline_user_args()[0]
    var made := Files.made()
    for game: String in Files.FOLDERS:
        var folder: String = Files.FOLDERS[game]
        if DirAccess.dir_exists_absolute(folder):
            printerr("check_subgames: %s is in the main file. Is it in the exclude_filter of the Web preset?" % folder)
            return
        var pictures := DirAccess.get_files_at("res://.godot/imported")
        if not made.has(game):
            printerr("check_subgames: %s has no line for %s" % [Files.LIST, game])
            return
        if not ProjectSettings.load_resource_pack(from.path_join(made[game]["file"]), false):
            printerr("check_subgames: %s does not load" % made[game]["file"])
            return
        var names := Array(DirAccess.get_files_at(folder)).filter(func(n: String) -> bool: return n.ends_with(".import"))
        if names.is_empty():
            printerr("check_subgames: nothing in %s" % made[game]["file"])
            return
        for n: String in names:
            var import := ConfigFile.new()
            import.load(folder.path_join(n))
            if pictures.has(import.get_value("remap", "path", "").get_file()):
                printerr("check_subgames: the picture of %s is in the main file too" % n)
                return
            if load(folder.path_join(n.trim_suffix(".import"))) == null:
                printerr("check_subgames: %s of %s does not load" % [n, game])
                return
        print("check_subgames: %s, %d files are good" % [game, names.size()])
    quit(0)
