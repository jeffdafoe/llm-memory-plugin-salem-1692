extends SceneTree

## Headless harness for the LLM-691 character creator's outfit model
## (FarmerOutfit): picks from the engine's wardrobe compose into the
## salem_base layer list the engine's ValidateFarmerOutfit accepts — body
## first, a cloak's back half behind it, front layers in the rig's layer
## order, the curved figure's sheets, an item's fixed ramps — and a saved list
## reads back into the same picks, even where two items share sheets.
##
## Run headless (CI and local):
##   godot --headless --path client --script res://tests/farmer_outfit_test.gd
## Exits 0 when every check passes, 1 if any check fails.
##
## The wardrobe here is a small fixture in the shape POST /pc/wardrobe
## returns (sim.PlayerWardrobe); no network, no art. salem_rig_test composes
## from the engine's real wardrobe (tests/fixtures/wardrobe.json) and draws it.

const TESTS := [
    "_test_compose_orders_layers",
    "_test_compose_curved_figure",
    "_test_compose_adds_fixed_ramps",
    "_test_decompose_round_trip",
    "_test_decompose_shared_sheets",
    "_test_decompose_drops_unknown_sheets",
    "_test_default_picks",
    "_test_random_picks_offered_only",
    "_test_locks",
    "_test_missing_goods",
    "_test_without_locked",
    "_test_preview_sprite_is_the_salem_rig",
    "_test_beards",
]

const ROOT := "res://assets/characters/layers/"

var _failures := 0
var _checks := 0
var _completed := {}
var _current := ""


func _initialize() -> void:
    process_frame.connect(_run_once, CONNECT_ONE_SHOT)


func _run_once() -> void:
    _check_test_list()
    _run_all()
    _check_all_tests_ran()
    print("\n[farmer_outfit_test] %d checks, %d failure(s)" % [_checks, _failures])
    if _failures == 0:
        print("[farmer_outfit_test] ALL PASS")
    quit(1 if _failures > 0 else 0)


func _check(label: String, got, want) -> void:
    _checks += 1
    if got == want:
        return
    _failures += 1
    printerr("[FAIL] %s: got %s, want %s" % [label, got, want])


func _run_all() -> void:
    for t in TESTS:
        _current = t
        call(t)


func _done() -> void:
    _completed[_current] = true


func _check_all_tests_ran() -> void:
    for t in TESTS:
        _check("harness — %s ran to completion" % t, _completed.has(t), true)


func _check_test_list() -> void:
    var listed := {}
    for t in TESTS:
        _check("harness — %s listed only once" % t, not listed.has(t), true)
        _check("harness — %s exists" % t, has_method(t), true)
        listed[t] = true
    for m in get_method_list():
        var name: String = m["name"]
        if name.begins_with("_test_"):
            _check("harness — %s is registered in TESTS" % name, listed.has(name), true)


## JSON numbers arrive as floats; the fixture goes through JSON like the
## real payload does.
func _wardrobe() -> Dictionary:
    var w := {
        "categories": [
            {"id": "body", "label": "Body", "required": true},
            {"id": "hair", "label": "Hair"},
            {"id": "head", "label": "Hat and coif"},
            {"id": "shirt", "label": "Shirt"},
            {"id": "belt", "label": "Belt"},
            {"id": "neck", "label": "Cloak and neckerchief"},
            {"id": "lower", "label": "Breeches and skirt"},
            {"id": "feet", "label": "Shoes"},
        ],
        "items": [
            _item("body", "human", ["skin"], [{"sheet": "body.png", "curved": "body_curved.png", "order": 1}]),
            _item("hair", "collar", ["hair"], [{"sheet": "hair.png", "order": 17}]),
            _item("head", "straw_hat", ["c4", "c3"], [{"sheet": "hat_straw.png", "order": 29}], "straw_hat"),
            _item("shirt", "shirt", ["c4"], [{"sheet": "shirt.png", "curved": "shirt_curved.png", "order": 8}]),
            _item("belt", "belt", ["c3"], [{"sheet": "belt.png", "curved": "belt_curved.png", "order": 9}], "suspenders", {"tool_metal": 1}),
            _item("neck", "cloak", ["c3"], [
                {"sheet": "cloak_back.png", "curved": "cloak_back_curved.png", "behind": true, "order": 0},
                {"sheet": "cloak.png", "curved": "cloak_curved.png", "order": 13},
            ], "cloak"),
            _item("neck", "cloak_cape", ["c3"], [
                {"sheet": "cloak_back.png", "curved": "cloak_back_curved.png", "behind": true, "order": 0},
                {"sheet": "cloak.png", "curved": "cloak_curved.png", "order": 13},
                {"sheet": "cape.png", "curved": "cape_curved.png", "order": 14},
            ], "mantled_cloak"),
            _item("neck", "cape", ["c3"], [{"sheet": "cape.png", "curved": "cape_curved.png", "order": 14}], "mantle"),
            _item("lower", "breeches", ["c3"], [{"sheet": "breeches.png", "order": 5}]),
            _item("feet", "boots", ["c4"], [{"sheet": "boots.png", "order": 6}], "boots"),
            _item("feet", "shoes", ["c4"], [{"sheet": "shoes.png", "order": 3}]),
        ],
        "colours": {"skin": [0, 1, 2], "hair": [5, 37], "c3": [0, 32, 34], "c4": [2, 25, 30, 37]},
        "dyes": [{"good": "madder", "colours": {"c3": [34]}}],
        "goods": {"straw_hat": {"label": "Straw hat", "price": 4}, "boots": {"label": "Boots", "price": 10},
            "suspenders": {"label": "Belt", "price": 4}, "cloak": {"label": "Cloak", "price": 9},
            "madder": {"label": "Madder", "price": 6}},
        "held": ["cloak"],
    }
    return JSON.parse_string(JSON.stringify(w))


func _item(category: String, id: String, slots: Array, layers: Array, good := "", fixed := {}) -> Dictionary:
    for layer in layers:
        layer["sheet"] = ROOT + layer["sheet"]
        if layer.has("curved"):
            layer["curved"] = ROOT + layer["curved"]
    var item := {"id": id, "category": category, "label": id, "slots": slots, "layers": layers}
    if good != "":
        item["good"] = good
    if not fixed.is_empty():
        item["fixed"] = fixed
    return item


func _picks(figure: String, items: Dictionary) -> Dictionary:
    return {"figure": figure, "items": items}


func _sheets(layers: Array) -> Array:
    var out: Array = []
    for l in layers:
        out.append(str(l["sheet"]).trim_prefix(ROOT))
    return out


func _dressed() -> Dictionary:
    return _picks("straight", {
        "feet": {"item": "boots", "ramps": {"c4": 30}},
        "hair": {"item": "collar", "ramps": {"hair": 37}},
        "neck": {"item": "cloak", "ramps": {"c3": 0}},
        "body": {"item": "human", "ramps": {"skin": 2}},
        "shirt": {"item": "shirt", "ramps": {"c4": 25}},
        "belt": {"item": "belt", "ramps": {"c3": 32}},
        "head": {"item": "straw_hat", "ramps": {"c4": 2, "c3": 34}},
        "lower": {"item": "breeches", "ramps": {"c3": 32}},
    })


func _test_compose_orders_layers() -> void:
    var layers := FarmerOutfit.compose(_wardrobe(), _dressed())
    _check("compose — body first, cloak back behind it, then the rig's layer order",
        _sheets(layers), ["body.png", "cloak_back.png", "breeches.png", "boots.png", "shirt.png", "belt.png",
            "cloak.png", "hair.png", "hat_straw.png"])
    _check("compose — only the cloak back is behind", layers[1].get("behind", false), true)
    _check("compose — front layers carry no behind key", layers[2].has("behind"), false)
    _check("compose — ramps name the item's slots", layers[8]["ramps"], {"c4": 2, "c3": 34})
    _check("compose — ramps are ints, as the engine decodes them",
        JSON.stringify(layers[0]["ramps"]), '{"skin":2}')
    _done()


func _test_compose_curved_figure() -> void:
    var picks := _dressed()
    picks["figure"] = FarmerOutfit.CURVED
    var sheets := _sheets(FarmerOutfit.compose(_wardrobe(), picks))
    _check("curved — the body uses its curved sheet, which sets the figure", sheets[0], "body_curved.png")
    _check("curved — the shirt uses its curved sheet", sheets.has("shirt_curved.png"), true)
    _check("curved — the cloak back too", sheets[1], "cloak_back_curved.png")
    _check("curved — an item with no curved sheet keeps its own", sheets.has("hair.png"), true)
    _done()


func _test_compose_adds_fixed_ramps() -> void:
    var layers := FarmerOutfit.compose(_wardrobe(), _dressed())
    _check("fixed — the belt carries its iron beside the chosen colour", layers[5]["ramps"], {"c3": 32, "tool_metal": 1})
    var picks := _dressed()
    picks["items"]["belt"]["ramps"]["tool_metal"] = 4
    _check("fixed — a pick cannot change it", FarmerOutfit.compose(_wardrobe(), picks)[5]["ramps"], {"c3": 32, "tool_metal": 1})
    _done()


func _test_decompose_round_trip() -> void:
    var wardrobe := _wardrobe()
    for figure in [FarmerOutfit.STRAIGHT, FarmerOutfit.CURVED]:
        var picks := _dressed()
        picks["figure"] = figure
        var layers := FarmerOutfit.compose(wardrobe, picks)
        var back := FarmerOutfit.decompose(wardrobe, layers)
        _check("round trip (%s) — figure" % figure, back["figure"], figure)
        _check("round trip (%s) — picks" % figure, back["items"], picks["items"])
        _check("round trip (%s) — layers" % figure,
            JSON.stringify(FarmerOutfit.compose(wardrobe, back)), JSON.stringify(layers))
    _done()


func _test_decompose_shared_sheets() -> void:
    # The cloak's two sheets are worn by the cloak and by the cloak and cape:
    # the cape decides which.
    var wardrobe := _wardrobe()
    for item in ["cloak", "cloak_cape", "cape"]:
        var picks := _picks("straight", {"body": {"item": "human", "ramps": {"skin": 1}},
            "neck": {"item": item, "ramps": {"c3": 32}}})
        var back := FarmerOutfit.decompose(wardrobe, FarmerOutfit.compose(wardrobe, picks))
        _check("shared sheets — %s reads back" % item, back["items"], picks["items"])
    # Half a cloak is no item: the category reads as worn with nothing, as the
    # engine leaves it unresolved.
    var half := FarmerOutfit.decompose(wardrobe, [{"sheet": ROOT + "body.png", "ramps": {"skin": 1}},
        {"sheet": ROOT + "cloak.png", "ramps": {"c3": 32}}])
    _check("shared sheets — half a cloak is not picked", half["items"].keys(), ["body"])
    _done()


func _test_decompose_drops_unknown_sheets() -> void:
    # A sheet the wardrobe does not offer (a visitor's felt hat) is dropped:
    # a villager's outfit opens with what the wardrobe knows.
    var back := FarmerOutfit.decompose(_wardrobe(), [
        {"sheet": ROOT + "body.png", "ramps": {"skin": 1}},
        {"sheet": ROOT + "hat_felt.png", "ramps": {"c4": 37, "c3": 3}},
    ])
    _check("decompose — only the known body is picked", back["items"].keys(), ["body"])
    _done()


func _test_default_picks() -> void:
    var picks := FarmerOutfit.default_picks(_wardrobe())
    _check("default — wears body, hair, shirt, breeches, shoes",
        _sorted(picks["items"].keys()), ["body", "feet", "hair", "lower", "shirt"])
    _check("default — brown breeches", picks["items"]["lower"]["ramps"], {"c3": 32})
    _check("default — undyed linen shirt", picks["items"]["shirt"]["ramps"], {"c4": 25})
    _check("default — free shoes, not boots", picks["items"]["feet"]["item"], "shoes")
    # A default colour the wardrobe stops offering falls back to its first.
    var wardrobe := _wardrobe()
    wardrobe["colours"]["c4"] = [2]
    _check("default — withdrawn colour falls back",
        FarmerOutfit.default_picks(wardrobe)["items"]["feet"]["ramps"], {"c4": 2})
    _done()


func _test_random_picks_offered_only() -> void:
    var wardrobe := _wardrobe()
    var rng := RandomNumberGenerator.new()
    rng.seed = 691
    var locked_seen := false
    var ok := true
    for i in 200:
        var picks := FarmerOutfit.random_picks(wardrobe, rng)
        if not FarmerOutfit.missing_goods(wardrobe, picks).is_empty():
            locked_seen = true
        if not picks["items"].has("body"):
            ok = false
        for category in picks["items"]:
            var ramps: Dictionary = picks["items"][category]["ramps"]
            for slot in ramps:
                if not FarmerOutfit.open_colours(wardrobe, slot).has(ramps[slot]):
                    ok = false
    _check("random — always a body, only open colours", ok, true)
    _check("random — never a piece or dye the player lacks", locked_seen, false)
    _done()


func _sorted(a: Array) -> Array:
    var out := a.duplicate()
    out.sort()
    return out


func _test_locks() -> void:
    var wardrobe := _wardrobe()
    var by_id := FarmerOutfit.items_by_id(wardrobe)
    _check("locks — boots are sold", FarmerOutfit.item_locked(wardrobe, by_id["boots"]), true)
    _check("locks — shoes are free", FarmerOutfit.item_locked(wardrobe, by_id["shoes"]), false)
    _check("locks — a madder colour needs madder", FarmerOutfit.dye_for(wardrobe, "c3", 34), "madder")
    _check("locks — undyed colours are open", FarmerOutfit.open_colours(wardrobe, "c3"), [0, 32])
    wardrobe["held"] = ["boots", "madder"]
    _check("locks — held boots open", FarmerOutfit.item_locked(wardrobe, by_id["boots"]), false)
    _check("locks — held madder opens its colour", FarmerOutfit.open_colours(wardrobe, "c3"), [0, 32, 34])
    _done()


func _test_missing_goods() -> void:
    var wardrobe := _wardrobe()
    _check("missing — the dressed fixture needs boots, the belt, madder and a straw hat (the cloak is held)",
        _sorted(FarmerOutfit.missing_goods(wardrobe, _dressed())), ["boots", "madder", "straw_hat", "suspenders"])
    wardrobe["held"] = ["boots", "cloak", "madder", "straw_hat", "suspenders"]
    _check("missing — nothing once all are held", FarmerOutfit.missing_goods(wardrobe, _dressed()), [])
    _check("missing — labels and prices", [FarmerOutfit.good_label(wardrobe, "madder"), FarmerOutfit.good_price(wardrobe, "madder")], ["Madder", 6])
    _done()


func _test_without_locked() -> void:
    var wardrobe := _wardrobe()
    var picks := _dressed()
    picks["items"]["lower"]["ramps"] = {"c3": 34}
    var open := FarmerOutfit.without_locked(wardrobe, picks)
    _check("without locked — the boots, belt and straw hat come off",
        _sorted(open["items"].keys()), ["body", "hair", "lower", "neck", "shirt"])
    _check("without locked — a madder colour falls back to the first open one",
        open["items"]["lower"]["ramps"], {"c3": 0})
    _check("without locked — open colours are kept", open["items"]["neck"]["ramps"], {"c3": 0})
    _done()


func _test_preview_sprite_is_the_salem_rig() -> void:
    var sprite := FarmerOutfit.preview_sprite([])
    _check("preview — drawn on our rig", [sprite["rig"], sprite["frame_width"], sprite["frame_height"]],
        [SalemRig.RIG, SalemRig.CELL_SIZE, SalemRig.CELL_SIZE])
    _check("preview — FarmerDoll takes it as a rig sprite", FarmerDoll.is_rig_sprite(sprite), true)
    _done()


## LLM-1067: a random beard goes with the hair, on the straight figure only, and a
## bearded, balding villager reads back whole, so dressing them keeps both.
func _test_beards() -> void:
    var wardrobe: Dictionary = JSON.parse_string(FileAccess.get_file_as_string("res://tests/fixtures/wardrobe.json"))
    var rng := RandomNumberGenerator.new()
    rng.seed = 1067
    var seen := 0
    var wrong := 0
    for i in 400:
        var picks := FarmerOutfit.random_picks(wardrobe, rng)
        if not picks["items"].has("beard"):
            continue
        seen += 1
        var hair: Dictionary = picks["items"].get("hair", {})
        if picks["figure"] == FarmerOutfit.CURVED or (not hair.is_empty() and hair["ramps"] != picks["items"]["beard"]["ramps"]):
            wrong += 1
    _check("beards seen, none out of place", [seen > 10, wrong], [true, 0])
    var joseph := [{"sheet": ROOT + "body.png", "ramps": {"skin": 3}}, {"sheet": ROOT + "beard.png", "ramps": {"hair": 58}},
        {"sheet": ROOT + "hair_balding.png", "ramps": {"hair": 58}}]
    _check("read back and saved the same", FarmerOutfit.compose(wardrobe, FarmerOutfit.decompose(wardrobe, joseph)), joseph)
    _done()
