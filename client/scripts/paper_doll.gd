class_name PaperDoll
extends AnimatedSprite2D
## A layered villager (LLM-691, LLM-966), dressed at render time from its
## sprite's layer list. Each layer is one AnimatedSprite2D over a shared sheet,
## recoloured by the palette-swap shader, and every layer steps through the
## same SalemRig cell on the same frame clock — the sheets share one cell
## layout, so one frame index keeps them in register.
##
## The body layer is this node itself. Everything that drives a villager's
## CharacterSprite (play, animation, sprite_frames.has_animation) therefore
## works unchanged; the clothing layers and the tool prop are children that
## copy this node's animation, frame and per-frame mirror on every change.
##
## SalemRig gives the cell size, animations, props and feet line. Its sheets are
## packed in the client as res:// paths.
##
## Sprite payload shape (engine npc_sprite.rig / npc_sprite.layers):
##   rig: "salem_base"
##   layers: [{sheet, ramps: {slot: index}, behind?}, ...] body first, then
##     bottom to top. A slot names a DyePalettes.BASE ramp the sheet is
##     drawn in; the index picks the replacement from that slot's family.
##     behind = draw under the body (the back half of a cloak).

const SWAP_SHADER := preload("res://scripts/palette_swap.gdshader")
const MAX_SWAPS := 12

## Where the feet sit in the cell, as a fraction of it.
const ANCHOR := SalemRig.GROUND / SalemRig.CELL_SIZE

## What each trade wears over its clothes at work (engine workClothesTags), as
## approved in tools/char-art/target/trades.py: layer -> its ramps.
const WORK_CLOTHES := {
    "cider-mill": {"apron": {"c4": 59}},
    "sawmill": {"apron": {"c4": 59}, "gloves": {"c4": 59}},
    "bloomery": {"apron_bib": {"c4": 36}, "gloves": {"c4": 36}},   # dark leather (LLM-1261, Jeff's pick)
    "smithy": {"apron_bib": {"c4": 37}, "gloves": {"c4": 37}},     # leather
    "wright": {"apron_bib": {"c4": 36}},                           # tan hide
    "tavern": {"apron": {"c4": 25}},                               # bleached linen
    "lodging": {"apron": {"c4": 25}},
    "shop": {"apron_bib": {"c4": 60}},                             # green baize
}
## The patches and torn hems of worn clothes (tools/char-art/patches.py): a column
## for each garment, and down it a cell for each facing x dark or pale cloth x worn
## or threadbare. A cell lies at PATCH_ORIGIN on a standing figure's cell.
const PATCHES: Texture2D = preload("res://assets/characters/patches.png")
const PATCHED := ["shirt", "waistcoat", "bodice", "breeches", "skirt", "cloak", "cape", "stockings"]
const PATCH_FACINGS := ["south", "north", "east"]
const PATCH_CELL := Vector2(64, 80)
const PATCH_ORIGIN := Vector2(32, 20)
## The patched garments below the waist, which a lean does not move.
const BELOW_WAIST := ["breeches", "skirt", "stockings"]
## How far each grade of wear fades a garment, and what it fades toward. Worn
## is only a light fade: the wearer does not notice it yet (their clothes cue
## starts at threadbare), so nobody has had them mended.
const CLOTHES_FADE := [0.0, 0.2, 0.72]
const DUST := Color("a8967a")
## Never faded; and faded only once threadbare.
const KEEPS_COLOUR := ["body", "spectacles", "beard", "beard_short"]
const FADES_LATE := ["belt", "gloves", "hat_felt", "hat_soft", "hat_low", "hat_straw"]

## The rig's animations with west derived.
static var _rig_animations: Dictionary = {}
## Sheet path -> its cells (cells_of).
static var _cells: Dictionary = {}

## The figure this doll is drawn in: straight or curved.
var figure := "straight"

var _props: Dictionary = SalemRig.PROPS
var _layers: Array[AnimatedSprite2D] = []
## Each clothing layer's node -> its spec; and the trade whose working clothes
## are on ("" for none) -> set_look.
var _specs_of: Dictionary = {}
var _work_clothes := ""
var _prop: Sprite2D = null
var _prop_textures: Dictionary = {}

static func is_rig_sprite(sprite_data: Dictionary) -> bool:
    return str(sprite_data.get("rig", "")) == SalemRig.RIG

## Whether the editor offers a sprite for a new villager or a change of look: an
## animal, or a stock look (engine SpriteDTO stock). Any other rig sprite is one
## villager's own outfit.
static func is_offered(sprite_data: Dictionary) -> bool:
    return not is_rig_sprite(sprite_data) or bool(sprite_data.get("stock", false))

## The figure a sprite is drawn in: curved when its body layer is the curved
## body sheet.
static func figure_of(sprite_data: Dictionary) -> String:
    var specs := _layer_specs(sprite_data)
    if specs.is_empty() or not (specs[0] is Dictionary):
        return "straight"
    var curved := str((SalemRig.LAYERS["body"] as Dictionary).get("curved", ""))
    return "curved" if curved != "" and str(specs[0].get("sheet", "")) == curved else "straight"

## A sprite's rig props, each naming the sheet for the sprite's figure: a
## tool drawn from a curved figure's hands has its own sheet.
static func props_for(sprite_data: Dictionary) -> Dictionary:
    var curved := figure_of(sprite_data) == "curved"
    var out := {}
    for prop_name in SalemRig.PROPS:
        var prop: Dictionary = (SalemRig.PROPS[prop_name] as Dictionary).duplicate()
        if curved and prop.has("curved"):
            prop["sheet"] = prop["curved"]
        out[prop_name] = prop
    return out

## Every sheet a rig sprite needs before it can render: its layers, then the
## rig's prop sheets (small, and shared by everyone).
static func sheet_paths(sprite_data: Dictionary) -> Array:
    var out: Array = []
    for spec in _layer_specs(sprite_data):
        # The DB checks only that layers is an array; never trust its members.
        if not (spec is Dictionary):
            continue
        var path := str(spec.get("sheet", ""))
        if path != "" and not out.has(path):
            out.append(path)
    for prop in props_for(sprite_data).values():
        var prop_path := str(prop.get("sheet", ""))
        if prop_path != "" and not out.has(prop_path):
            out.append(prop_path)
    return out

## The rig's animations with west derived from east: left-facing frames are
## mirrored right-facing ones.
static func rig_animations() -> Dictionary:
    if not _rig_animations.is_empty():
        return _rig_animations
    var source: Dictionary = SalemRig.ANIMATIONS
    var out: Dictionary = source.duplicate(true)
    for anim_name in source:
        if not str(anim_name).begins_with("east_"):
            continue
        var west: Dictionary = (source[anim_name] as Dictionary).duplicate(true)
        for f in west.get("frames", []):
            f["flip"] = not bool(f.get("flip", false))
        out["west_" + str(anim_name).substr(5)] = west
    _rig_animations = out
    return out

static func _layer_specs(sprite_data: Dictionary) -> Array:
    var layers = sprite_data.get("layers", [])
    return layers if layers is Array else []

## Build the doll. sheets maps sheet path -> Texture2D and must hold every
## path in sheet_paths(); a missing layer sheet just leaves that layer out.
func setup(sprite_data: Dictionary, sheets: Dictionary) -> void:
    centered = false
    figure = figure_of(sprite_data)
    _props = props_for(sprite_data)
    # The first layer is the body and is this node. Without it nothing is
    # built — clothes with no body under them would float — so sprite_frames
    # stays null and the caller skips the doll. The other layers stack above
    # it in list order, each optional.
    var specs := _layer_specs(sprite_data)
    if specs.is_empty() or not (specs[0] is Dictionary):
        return
    specs = _in_order(specs)
    var body_tex := _layer_sheet(specs[0], sheets)
    if body_tex == null:
        return
    sprite_frames = _build_frames(body_tex, str(specs[0]["sheet"]))
    material = _swap_material(specs[0].get("ramps", {}))
    for spec in specs.slice(1):
        if not (spec is Dictionary):
            continue
        var tex := _layer_sheet(spec, sheets)
        if tex == null:
            continue
        _add_layer(spec, tex)

    for prop_name in _props:
        var prop: Dictionary = _props[prop_name]
        var prop_tex: Texture2D = sheets.get(str(prop.get("sheet", "")), null)
        if prop_tex != null:
            _prop_textures[prop_name] = prop_tex
    _prop = Sprite2D.new()
    _prop.name = "Prop"
    _prop.centered = false
    _prop.region_enabled = true
    _prop.visible = false
    add_child(_prop)

    set_look(str(sprite_data.get("work_clothes", "")), int(sprite_data.get("clothes_wear", 0)))
    animation_changed.connect(_sync_layers)
    frame_changed.connect(_sync_layers)

## A layer's sheet, or null when it is not loaded or is not one of the rig's (its
## cells are then unknown).
static func _layer_sheet(spec: Dictionary, sheets: Dictionary) -> Texture2D:
    var path := str(spec.get("sheet", ""))
    return null if cells_of(path).is_empty() else sheets.get(path, null)

## The layers of a sprite as the rig stacks them, bottom to top (the
## key order of SalemRig.LAYERS), after the body: however the list came.
static func _in_order(specs: Array) -> Array:
    var order: Array = SalemRig.LAYERS.keys()
    var clothes: Array = specs.slice(1).filter(func(s): return s is Dictionary)
    clothes.sort_custom(func(a, b): return order.find(_layer_name(a)) < order.find(_layer_name(b)))
    return [specs[0]] + clothes

static func _layer_name(spec: Dictionary) -> String:
    return str(spec.get("sheet", "")).get_file().get_basename().trim_suffix("_curved")

## Draw one clothing layer above the ones so far.
func _add_layer(spec: Dictionary, tex: Texture2D) -> AnimatedSprite2D:
    var layer := AnimatedSprite2D.new()
    layer.centered = false
    layer.show_behind_parent = bool(spec.get("behind", false))
    layer.sprite_frames = _build_frames(tex, str(spec["sheet"]))
    _specs_of[layer] = spec
    add_child(layer)
    _layers.append(layer)
    return layer

## Put on a trade's working clothes over the outfit (WORK_CLOTHES), each where the
## rig stacks it, in place of the ones on now. What the outfit has already (her own
## apron) is not put on twice.
func _dress_for_work(trade: String) -> void:
    if trade == _work_clothes:
        return
    _work_clothes = trade
    var order: Array = SalemRig.LAYERS.keys()
    for layer in _layers.duplicate():
        if _specs_of[layer].has("work"):
            _layers.erase(layer)
            _specs_of.erase(layer)
            remove_child(layer)
            layer.queue_free()
    for piece in WORK_CLOTHES.get(trade, {}):
        if _specs_of.values().any(func(s): return _layer_name(s).trim_suffix("_bib") == piece.trim_suffix("_bib")):
            continue
        var sheets: Dictionary = SalemRig.LAYERS.get(piece, {})
        var sheet := str(sheets.get("curved" if figure == "curved" else "sheet", sheets.get("sheet", "")))
        var tex: Texture2D = load(sheet) as Texture2D if ResourceLoader.exists(sheet) else null
        if tex == null:
            continue
        var layer := _add_layer({"sheet": sheet, "ramps": WORK_CLOTHES[trade][piece], "work": true}, tex)
        move_child(layer, _prop.get_index())
        for i in _layers.size():
            if order.find(_layer_name(_specs_of[_layers[i]])) > order.find(piece):
                move_child(layer, _layers[i].get_index())
                _layers.erase(layer)
                _layers.insert(i, layer)
                break
    _sync_layers()

## How the clothes look now (LLM-1067; the engine's Appearance): the working
## clothes of work_clothes, a trade, and how worn everything is: 1 worn, 2
## threadbare. Patches and torn hems come only with threadbare.
func set_look(work_clothes: String, wear: int) -> void:
    _dress_for_work(work_clothes)
    for layer in _specs_of:
        var spec: Dictionary = _specs_of[layer]
        var fade: float = CLOTHES_FADE[clampi(wear, 0, 2)]
        var layer_name := _layer_name(spec)
        if KEEPS_COLOUR.has(layer_name) or layer_name.begins_with("hair") or (wear < 2 and FADES_LATE.has(layer_name)):
            fade = 0.0
        layer.material = _swap_material(spec.get("ramps", {}), fade)
        if wear > 1 and PATCHED.has(layer_name):
            var pale := 1 if _lightness(spec.get("ramps", {})) > 0.5 else 0
            layer.material.set_shader_parameter("patched", true)
            layer.material.set_shader_parameter("patches", PATCHES)
            layer.set_meta("patch", Vector2(PATCHED.find(layer_name), pale * 2 + clampi(wear, 1, 2) - 1))
        elif layer.has_meta("patch"):
            layer.remove_meta("patch")
    _sync_patches()

## The swap material for one layer or prop: placeholder colours of each named
## slot mapped onto the chosen ramp of that slot's family, faded that much.
static func _swap_material(ramps, fade: float = 0.0) -> ShaderMaterial:
    var from: Array = []
    var to: Array = []
    if ramps is Dictionary:
        for slot in ramps:
            if not DyePalettes.BASE.has(slot):
                continue
            var family: Array = DyePalettes.RAMPS.get(DyePalettes.FAMILY.get(slot, ""), [])
            var index := int(ramps[slot])
            if index < 0 or index >= family.size():
                continue
            var src: Array = DyePalettes.BASE[slot]
            var dst: Array = _faded(family[index], fade)
            for c in min(src.size(), dst.size()):
                if from.size() < MAX_SWAPS:
                    from.append(_rgb(src[c]))
                    to.append(_rgb(dst[c]))
    var count := from.size()
    while from.size() < MAX_SWAPS:
        from.append(Vector3.ZERO)
        to.append(Vector3.ZERO)
    var mat := ShaderMaterial.new()
    mat.shader = SWAP_SHADER
    mat.set_shader_parameter("swap_count", count)
    mat.set_shader_parameter("swap_from", PackedVector3Array(from))
    mat.set_shader_parameter("swap_to", PackedVector3Array(to))
    return mat

## How light a garment's dye is, 0 to 1, its outline apart.
static func _lightness(ramps: Dictionary) -> float:
    for slot in ramps:
        var family: Array = DyePalettes.RAMPS.get(DyePalettes.FAMILY.get(slot, ""), [])
        var index := int(ramps[slot])
        if index >= 0 and index < family.size():
            return _cloth_mean(family[index])
    return 0.5

static func _cloth(ramp: Array) -> Array:
    return ramp.filter(func(h): return Color.html(h).r + Color.html(h).g + Color.html(h).b >= 0.59)

static func _cloth_mean(ramp: Array) -> float:
    var mean := 0.0
    var cloth := _cloth(ramp)
    for h in cloth:
        var c := Color.html(h)
        mean += (c.r + c.g + c.b) / 3.0 / cloth.size()
    return mean

## Keep the patches on the cloth: for the way the figure faces, and moved as its
## head has from where it stands. A lean moves only the head and chest, never the
## legs or skirt (tools/char-art/target/work.py upper()), so the patches below the
## waist go up and down with the figure but not sideways. A hem is torn only where
## it hangs straight.
func _sync_patches() -> void:
    var at := str(animation)
    var facing := PATCH_FACINGS.find(at.get_slice("_", 0).replace("west", "east"))
    var poses: Array = SalemRig.POINTS[figure].get(at.replace("west_", "east_"), [])
    var shift := Vector2.ZERO
    if not poses.is_empty():
        var head: Array = poses[clampi(frame, 0, poses.size() - 1)]["head"]
        var stood: Array = SalemRig.POINTS[figure]["south_idle"][0]["head"]
        shift = Vector2(head[0] - stood[0], head[1] - stood[1]).round()
    for layer in _layers:
        if layer.has_meta("patch") and facing >= 0:
            var cell: Vector2 = layer.get_meta("patch") + Vector2(0, facing * 4)
            layer.material.set_shader_parameter("patch_at", cell * PATCH_CELL)
            var drawn: AtlasTexture = layer.sprite_frames.get_frame_texture(layer.animation, layer.frame)
            var below: bool = BELOW_WAIST.has(PATCHED[int(cell.x)])
            var moved := Vector2(0, shift.y) if below else shift
            layer.material.set_shader_parameter("patch_from", drawn.region.position - drawn.margin.position + PATCH_ORIGIN + moved)
            layer.material.set_shader_parameter("torn", at.ends_with("_idle") or at.ends_with("_walk"))

## A dye washed out by wear: its colours drawn together, toward dust. The dark
## outline keeps its colour. As approved in tools/char-art/target/trades.py
## (weather).
static func _faded(ramp: Array, fade: float) -> Array:
    if fade <= 0.0:
        return ramp
    var cloth := _cloth(ramp)
    if cloth.is_empty():
        return ramp
    var mean := _cloth_mean(ramp)
    var grey := Color(mean, mean, mean).lerp(DUST, 0.45)
    return ramp.map(func(h): return Color.html(h).lerp(grey, fade).to_html(false) if cloth.has(h) else h)

static func _rgb(hex: String) -> Vector3:
    var c := Color.html(hex)
    return Vector3(c.r, c.g, c.b)

## Where each cell of one of our rig's sheets is: [its art's rect on the sheet, its
## place in the cell] by cell number (SalemRig.CELLS). Empty for any other sheet.
static func cells_of(path: String) -> Array:
    if _cells.has(path):
        return _cells[path]
    var out: Array = []
    var raw := Marshalls.base64_to_raw(str(SalemRig.CELLS.get(path, "")))
    for at in range(0, raw.size(), 12):
        out.append([Rect2(raw.decode_u16(at), raw.decode_u16(at + 2), raw.decode_u16(at + 4), raw.decode_u16(at + 6)),
            Vector2(raw.decode_u16(at + 8), raw.decode_u16(at + 10))])
    _cells[path] = out
    return out

## One SpriteFrames per layer sheet with every rig animation. Speed 1000 fps
## makes a frame's relative duration its milliseconds; a held frame (ms 0)
## sits in a one-frame animation, so its duration never matters.
static func _build_frames(sheet: Texture2D, path: String) -> SpriteFrames:
    var frames := SpriteFrames.new()
    var cells := cells_of(path)
    var anims := rig_animations()
    var cell := SalemRig.CELL_SIZE
    for anim_name in anims:
        frames.add_animation(anim_name)
        frames.set_animation_speed(anim_name, 1000.0)
        frames.set_animation_loop(anim_name, true)
        for f in anims[anim_name].get("frames", []):
            var index := int(f.get("cell", 0))
            var atlas := AtlasTexture.new()
            atlas.atlas = sheet
            # Only the cell's art is on the sheet; the margin puts it in its
            # place in the cell.
            atlas.region = cells[index][0]
            atlas.margin = Rect2(cells[index][1], Vector2(cell, cell) - cells[index][0].size)
            frames.add_frame(anim_name, atlas, max(1.0, float(f.get("ms", 0))))
    return frames

## Copy this node's animation and frame onto every layer, apply the frame's
## mirror, and place the frame's prop. Runs on animation_changed as well as
## frame_changed; the frame index is clamped because the switch to a shorter
## animation may signal before the frame resets.
func _sync_layers() -> void:
    var anim: Dictionary = rig_animations().get(animation, {})
    var frames: Array = anim.get("frames", [])
    if frames.is_empty():
        return
    var index: int = clampi(frame, 0, frames.size() - 1)
    var f: Dictionary = frames[index]
    var flip := bool(f.get("flip", false))
    flip_h = flip
    for layer in _layers:
        if layer.animation != animation:
            layer.animation = animation
        layer.frame = index
        layer.flip_h = flip
    _sync_patches()
    _sync_prop(str(anim.get("prop", "")), f, flip)

func _sync_prop(prop_name: String, f: Dictionary, flip: bool) -> void:
    var p = f.get("prop", null)
    var tex: Texture2D = _prop_textures.get(prop_name, null)
    if not (p is Dictionary) or tex == null:
        _prop.visible = false
        return
    var size := SalemRig.CELL_SIZE
    var at: Array = cells_of(str(_props[prop_name]["sheet"]))[int(p.get("pose", 0))]
    var rect: Rect2 = at[0]
    var inset: Vector2 = at[1]
    if _prop.texture != tex:
        _prop.texture = tex
        _prop.material = _swap_material(_props[prop_name].get("ramps", {}))
    _prop.region_rect = rect
    var x := int(p.get("x", 0))
    if flip:
        x = -x
    _prop.flip_h = flip != bool(p.get("flip", false))
    _prop.flip_v = bool(p.get("flip_v", false))
    # The art is cut to its edges: mirrored, its place in the cell is too.
    if _prop.flip_h:
        inset.x = size - inset.x - rect.size.x
    if _prop.flip_v:
        inset.y = size - inset.y - rect.size.y
    _prop.position = Vector2(x, int(p.get("y", 0))) + inset
    _prop.show_behind_parent = bool(p.get("behind", false))
    _prop.visible = true
