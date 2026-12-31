extends SceneTree
## Makes the files of the big subgames (scripts/subgame_files.gd) and the list that the
## client finds them by. infrastructure/export-client.sh runs it after the import and before
## the export:
##   godot --headless --path client --script res://tools/pack_subgames.gd -- <folder for the files>
##
## Not a preset of the export: that also packs the autoloads and the project's settings, so
## the hash would change with them, and everybody would download the same art again.

const Files := preload("res://scripts/subgame_files.gd")


func _init() -> void:
    # A script error ends only this function. Then the run must not count as good.
    quit(1)
    var out := OS.get_cmdline_user_args()[0]
    var list := {}
    for game: String in Files.FOLDERS:
        var made := _pack(game, Files.FOLDERS[game], out)
        if made.is_empty():
            return
        list[game] = made
    var file := FileAccess.open(Files.LIST, FileAccess.WRITE)
    if file == null or not file.store_string(JSON.stringify(list)):
        printerr("pack_subgames: cannot write %s" % Files.LIST)
        return
    file.close()
    quit(0)


func _pack(game: String, folder: String, out: String) -> Dictionary:
    var draft := out.path_join(game + ".draft")
    var packer := PCKPacker.new()
    if packer.pck_start(draft) != OK:
        printerr("pack_subgames: cannot write %s" % draft)
        return {}
    # In order, so that the same art gives the same file.
    var all := Array(DirAccess.get_files_at(folder))
    var names := all.filter(func(n: String) -> bool: return n.ends_with(".import"))
    names.sort()
    # The main file has nothing of this folder, so what is not packed here is lost.
    var left := all.filter(func(n: String) -> bool: return not n.ends_with(".import") and not all.has(n + ".import"))
    left.append_array(DirAccess.get_directories_at(folder))
    if not left.is_empty():
        printerr("pack_subgames: only imported files, and no folders, can be in %s: %s" % [folder, left])
        return {}
    if names.is_empty():
        printerr("pack_subgames: nothing imported in %s" % folder)
        return {}
    for n: String in names:
        var path := folder.path_join(n)
        # Godot finds what it made of a picture by the .import file beside it.
        var import := ConfigFile.new()
        import.load(path)
        var picture: String = import.get_value("remap", "path", "")
        if packer.add_file(path, path) != OK or packer.add_file(picture, picture) != OK:
            printerr("pack_subgames: cannot pack %s" % path)
            return {}
    if packer.flush() != OK:
        printerr("pack_subgames: cannot finish %s" % draft)
        return {}
    # nginx keeps to this form of the name: see site-village.conf.j2.
    var file := "%s.%s.pck" % [game, FileAccess.get_sha256(draft).left(16)]
    if DirAccess.rename_absolute(draft, out.path_join(file)) != OK:
        printerr("pack_subgames: cannot rename %s" % draft)
        return {}
    var size := FileAccess.open(out.path_join(file), FileAccess.READ).get_length()
    print("pack_subgames: %s, %d files, %d bytes" % [file, names.size(), size])
    return {"file": file, "size": size}
