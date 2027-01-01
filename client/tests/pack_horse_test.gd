extends SceneTree

## Headless check of the packhorse (LLM-1713): every picture that PackHorseTable names lies on
## its sheet, it walks and stands in every view with no, one and two kegs, and the node shows
## the view it is led in, its kegs, and nothing at night.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/pack_horse_test.gd
## Exits 0 when every check passes, 1 if any check fails.

var _failures := 0
var _checks := 0


func _initialize() -> void:
    create_timer(60.0).timeout.connect(quit.bind(2))
    process_frame.connect(_run, CONNECT_ONE_SHOT)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got != want:
        _failures += 1
        printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run() -> void:
    var sheet: Texture2D = load(PackHorseTable.SHEET)
    var image := sheet.get_image()
    _check("no larger than a phone can hold", maxi(sheet.get_width(), sheet.get_height()) <= 4096, true)
    for kegs in 3:
        for facing in ["east", "west", "south", "north"]:
            for gait in {"walk": 8, "still": 6}.keys():
                var cells: Array = PackHorseTable.CELLS.get("%d-%s-%s" % [kegs, facing, gait], [])
                _check("%d %s %s: frames" % [kegs, facing, gait], cells.size(), 8 if gait == "walk" else 6)
                for cell in cells:
                    var rect := Rect2i(cell[0], cell[1], cell[2], cell[3])
                    if not Rect2i(Vector2i.ZERO, image.get_size()).encloses(rect) or image.get_region(rect).is_invisible():
                        _check("%d %s %s lies on the sheet" % [kegs, facing, gait], cell, "a picture")
    _check("two kegs are another picture than one", PackHorseTable.CELLS["2-south-still"][0] == PackHorseTable.CELLS["1-south-still"][0], false)
    _check("one keg shows on the way west", PackHorseTable.CELLS["1-west-still"][0] == PackHorseTable.CELLS["0-west-still"][0], false)
    _led()
    print("\n[pack_horse_test] %d checks, %d failure(s)" % [_checks, _failures])
    quit(1 if _failures > 0 else 0)


func _led() -> void:
    var horse := PackHorse.new()
    root.add_child(horse)
    horse.start(Vector2(400, 400), Vector2.LEFT)
    horse.set_load({"keg": 1})
    _check("put down facing west", [horse.team_facing, horse._kegs], ["west", 1])
    for to in [Vector2(200, 400), Vector2(200, 700), Vector2(500, 700), Vector2(500, 300)]:
        while horse._track[-1] != to:
            horse.lead(horse._track[-1].move_toward(to, 8.0))
        _check("led to %s" % to, horse.team_facing, {Vector2(200, 400): "west", Vector2(200, 700): "south", Vector2(500, 700): "east", Vector2(500, 300): "north"}[to])
    horse.set_load({})
    _check("unloaded", horse._kegs, 0)
    horse.set_hitched(false)
    _check("led in for the night", horse.visible, false)
    horse.set_hitched(true)
    _check("and out again", horse.visible, true)
    horse.free()
