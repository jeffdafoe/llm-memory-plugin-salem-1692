extends Node2D
## Smoke from a chimney on the map: dark puffs leave a smithy's flue while the
## forge is lit (LLM-1198), paler wood smoke the Tavern's and the Inn's while
## their hearth burns (LLM-1224, LLM-1241), a wisp while it has no wood on it
## (LLM-1631), and the Bloomery's stack and a low
## haze about its furnace while anyone works it (LLM-1261). Puffs swell, drift
## off on the wind and thin out. The node stays while the last of them fade.

## The smithy's flue, from the stall's anchor, world px (tools/structure-art/stalls.py chimney).
const FLUE := Vector2(-16, -174)
## The Smithy's (LLM-1264), turned: from its anchor (stalls.py smithy_flue).
const SMITHY_FLUE := Vector2(-19, -156)
const SMITHY := "res://assets/structures/smithy.png"
## Buildings whose chimney smokes by their hearth: asset id -> the flue from
## the anchor, world px (tools/structure-art/tavern.py and
## tools/structure-art/inn.py flue_offset). It always smokes: wood smoke while
## the hearth burns, and with no wood on it a wisp (wood_fire()), as the room
## inside always shows a fire (HearthFire).
const HEARTH_FLUES := {
    "c0931ece-b4ae-4e51-9ba8-a095b7687300": Vector2(-69, -306),    # the Tavern (LLM-1584)
    "cc041321-f924-4204-ad41-0e6688cafb0e": Vector2(44, -258),     # the Inn (LLM-1586)
    "ff72e4d7-9e03-4405-81ab-1304fbd4549e": Vector2(118, -336),     # the Meeting House (LLM-1580)
}
## The painted homes (LLM-1277): asset id -> the flue from the anchor, world px
## (tools/structure-art/house.py flue_offset, and ironmaster_cottage.py's). A
## home's chimney always smokes: wood smoke while a villager is home, and while
## nobody is, the fire banked to embers, a wisp (wood_fire()). The client warns
## of a villager's home with no flue here (has_flue); one drawn with no chimney
## goes in with null.
const HOME_FLUES := {
    "247ac978-d75a-44c9-8287-4aa6c0840d8d": Vector2(36, -157),     # House West (Small)
    "f77dcbcb-e869-4ede-80c6-62abb5726fdf": Vector2(-35, -142),    # House South (Small)
    "79a9bd4f-71fe-4ab8-8898-542de79f870c": Vector2(45, -167),     # House West (Medium) (LLM-1278)
    "177028b2-e591-4725-9d6d-e321c9f8d589": Vector2(-38, -155),    # House North (Small) (LLM-1292)
    "df8c4075-715e-4750-a9af-1fba98ee7390": Vector2(52, -112),     # Ironmaster's Cottage (LLM-1367)
}
## The banked fire's wisp: a thread of small puffs. It leaves the chimney dark,
## to show on snow, and fades pale, to show on grass (LLM-1631). A burning
## hearth's smoke is WOOD_SMOKE at a chimney's pace and size.
const WISP_EVERY := 0.5
const WISP_SMALLEST := 2
const WISP_LARGEST := 10
const WISP_SMOKE := Color(0.36, 0.34, 0.33, 0.6)
const WISP_THIN := Color(0.84, 0.83, 0.81, 0.0)
## The Bloomery (LLM-1261): coal smoke from its stack, and a haze rolling out of
## the furnace mouth under the eaves and hanging low about the shed, while
## anyone is inside working it. From the anchor, world px (tools/structure-art/
## bloomery.py flue_offset and mouth_offset).
const WindowLight := preload("res://scripts/window_light.gd")
const BLOOMERY := "235f7d16-af53-474f-a8ce-d5fd868caf2d"
const BLOOMERY_STACK := Vector2(-11, -124)
const BLOOMERY_MOUTH := Vector2(-27, -6)
## The stack (stack()): a furnace kept hot all day under the bellows smokes far
## more than a chimney does, a filthy pall. The smoke climbs fast, levels
## off under a ceiling (STACK_CEILING, each puff its own height about it) and
## spreads out every way (STACK_SPLAY) into a great dirty cloud that hangs a
## minute over that end of the village and rides the village's wind. Its puffs
## swell huge and each is its own size and shade (STACK_VARY) so the pall
## billows in clumps. A chimney's: LIFE, EVERY, RISE, LARGEST, SOOT.
const STACK_LIFE := 60.0
const STACK_EVERY := 0.25
const STACK_RISE := 28.0
const STACK_CEILING := 260.0
const STACK_SPLAY := 12.0
const STACK_LARGEST := 150
const STACK_SPREAD := Vector2(5, 0)
const STACK_WOBBLE := 24.0
const STACK_VARY := 0.35
const STACK_SOOT := Color(0.13, 0.11, 0.08, 0.55)
const STACK_THIN := Color(0.4, 0.36, 0.27, 0.0)
## The stack billows in bursts: every few minutes the furnace is charged with
## charcoal and ore and the pall pours out for a while (BURST_LENGTH s, easing
## in and out over BURST_RAMP s); between, a thin trickle (TRICKLE_*: a puff
## that often, that big, that dark). Time is cut into BURST_CYCLE-second
## cycles with one burst in each, at a point set by a hash of the cycle's
## number, so the gaps are uneven. It is read on the engine clock where there
## is one, as the wind is, so every player sees the same burst.
const BURST_CYCLE := 240.0
const BURST_LENGTH := 40.0
const BURST_RAMP := 8.0
const TRICKLE_EVERY := 1.5
const TRICKLE_LARGEST := 60
const TRICKLE_SOOT := Color(0.13, 0.11, 0.08, 0.3)
## The haze: a dirty smoke that rolls out from under the shed, thin enough to
## see the ironmaster and the shed through it, barely rises, spreads out over
## the ground every way (HAZE_SPLAY) and hangs long, each puff its own size and
## shade (HAZE_VARY). It changes with its own slow
## breeze: in a calm it pools at the furnace mouth, under the
## eaves; as the breeze rises it spreads over the whole shed, fainter, and
## drifts further. The breeze is the village's (village_breeze), so the haze
## turns as a gust reaches the Bloomery. A puff keeps the shape it left with,
## so a turn reads as a drift, not a jump.
const HAZE_LIFE := 30.0
const HAZE_EVERY := 0.1
const HAZE_SMALLEST := 14
const HAZE_SPLAY := 8.0
const HAZE_VARY := 0.3
## Calm, then breezy: where the puffs start (from the anchor), how far from
## there, their colour new, how fast they rise, how big they grow, and how
## much of the wind takes them.
const HAZE_CALM := {"at": BLOOMERY_MOUTH, "spread": Vector2(64, 16), "soot": Color(0.3, 0.27, 0.22, 0.15), "rise": 2.5, "largest": 70, "drift": 0.3}
const HAZE_BREEZY := {"at": Vector2(-6, -30), "spread": Vector2(90, 36), "soot": Color(0.34, 0.31, 0.26, 0.13), "rise": 4.0, "largest": 80, "drift": 1.0}
const HAZE_THIN := Color(0.55, 0.52, 0.44, 0.0)
## The haze swells and falls with the stack's bursts: in a burst, the haze
## above; between, a puff that often (HAZE_TRICKLE_EVERY) and that much as
## dark (HAZE_TRICKLE_FADE). It hangs HAZE_LIFE s, so it lags a burst a little.
const HAZE_TRICKLE_EVERY := 0.4
const HAZE_TRICKLE_FADE := 0.5
## Wood smoke off a hearth: paler and thinner than the forge's coal smoke.
const WOOD_SMOKE := Color(0.52, 0.5, 0.48, 0.6)
const WOOD_THIN := Color(0.78, 0.77, 0.75, 0.0)
const LIFE := 7.0
const EVERY := 0.42
const RISE := 17.0
## The wind (LLM-1261): one breeze for the whole village, 0 calm to 1 breezy,
## that rolls across the map from west to east at BREEZE_SPEED, so a gust leans
## the Tavern's smoke first and reaches the Bloomery a minute or two later.
## Time is cut into BREEZE_SPELL-second spells, each calm, fresh or breezy by a
## hash of its number, and the breeze takes BREEZE_TURN seconds to move from
## one spell's to the next. Spells alike run together, so calms and blows last
## one spell or several. It is read on the engine clock where there is one, so
## every player sees the same gust at the same time.
const BREEZE_SPEED := 40.0       # px a second, west to east
const BREEZE_SPELL := 60.0
const BREEZE_TURN := 15.0
const BREEZE_LEVELS := [0.0, 0.0, 0.5, 1.0]
## A puff's sideways pace at a calm and at a full breeze, and a quick flutter
## on top so smoke never moves as one sheet.
const WIND_CALM := 2.5
const WIND_BREEZY := 15.0
const FLUTTER := 0.25
const FLUTTER_SECONDS := 6.0
const SMALLEST := 3
const LARGEST := 16
const SOOT := Color(0.09, 0.08, 0.08, 0.8)
const THIN := Color(0.34, 0.33, 0.33, 0.0)

## Whether the fire is burning.
var lit := true
## Where the puffs leave, and their colour new and fading.
var flue := FLUE
var soot := SOOT
var thin := THIN
## A hearth's fire burns down to a wisp on the clock, with no word from the
## engine: the engine time it burns out (0: no end) and the engine clock to read it on
## (world.engine_now_unix, which is 0 until the first world read).
var out_at := 0.0
var clock := Callable()
## How the puffs go: their life (s), how often one leaves (s), how fast they
## rise (px/s), their radius new and old (px), how far from the flue they may
## start (px each way), and how much of the wind takes them. The defaults are
## a chimney's; the Bloomery's haze sets its own (haze()).
var life := LIFE
var every := EVERY
var rise := RISE
var smallest := SMALLEST
var largest := LARGEST
var spread := Vector2.ZERO
var drift := 1.0
## How far a puff sways side to side by the end of its life (px), and how much
## puffs differ one from another: each is 1 +- vary its size, and a shade
## lighter or darker by a quarter of that (0: all alike, as a chimney's).
var wobble := 4.0
var vary := 0.0
## A ceiling the smoke levels off under, px above the flue (0: none, it keeps
## rising as a chimney's), and how fast each puff spreads out sideways once it
## is up, px/s either way at most (each its own, from 0).
var ceiling := 0.0
var splay := 0.0
## Whether the smoke comes in bursts (the Bloomery's stack and haze), and the burst held
## for the render check (set_burst; below 0: the clock's).
var bursts := false
## How often a puff leaves between bursts (s).
var trickle_every := TRICKLE_EVERY
var _held_burst := -1.0
## Whether this node is the Bloomery's haze (haze()), and the breeze held for
## the render check (set_breeze; below 0: the village's).
var _haze := false
var _held_breeze := -1.0

var _puffs: Array = []      # {age, x, sway, shape}
var _next := 0.0
var _clock := 0.0


## The forge flue of a smithy stall drawn from `sheet`.
static func forge_flue(sheet: String) -> Vector2:
    return SMITHY_FLUE if sheet == SMITHY else FLUE


## Make this node the Bloomery's stack (see STACK_LIFE).
func stack() -> void:
    flue = BLOOMERY_STACK
    life = STACK_LIFE
    every = STACK_EVERY
    rise = STACK_RISE
    largest = STACK_LARGEST
    spread = STACK_SPREAD
    soot = STACK_SOOT
    thin = STACK_THIN
    wobble = STACK_WOBBLE
    vary = STACK_VARY
    ceiling = STACK_CEILING
    splay = STACK_SPLAY
    bursts = true


## Make this node the Bloomery's haze about the shed (see HAZE_CALM).
func haze() -> void:
    _haze = true
    light_mask = WindowLight.SMOKE_LAYER    # lit by the fire's soft light, not the shed's cut one
    flue = Vector2.ZERO
    thin = HAZE_THIN
    life = HAZE_LIFE
    every = HAZE_EVERY
    smallest = HAZE_SMALLEST
    splay = HAZE_SPLAY
    vary = HAZE_VARY
    bursts = true
    trickle_every = HAZE_TRICKLE_EVERY


## Hold this node's breeze at b (0 calm, 1 breezy): for the render check.
func set_breeze(b: float) -> void:
    _held_breeze = b


## Hold this node's burst at k (0 trickle, 1 full burst): for the render check
## and the tests.
func set_burst(k: float) -> void:
    _held_burst = k


## How hard the Bloomery's furnace smokes at time now (unix seconds): 0 a
## trickle, 1 a full burst. The same for everyone at a given time.
static func furnace_burst(now: float) -> float:
    var cycle := floori(now / BURST_CYCLE)
    var start := float(_hash(cycle) % 1000) / 1000.0 * (BURST_CYCLE - BURST_LENGTH)
    var t := now - cycle * BURST_CYCLE - start
    if t < 0.0 or t > BURST_LENGTH:
        return 0.0
    return smoothstep(0.0, BURST_RAMP, t) * (1.0 - smoothstep(BURST_LENGTH - BURST_RAMP, BURST_LENGTH, t))


## The village's breeze at world x at time now (unix seconds): 0 calm to 1
## breezy. The same everywhere for everyone at a given time and place; a gust
## felt at x is felt at x + d, d / BREEZE_SPEED seconds later.
static func village_breeze(x: float, now: float) -> float:
    var t := now - x / BREEZE_SPEED
    var spell := floori(t / BREEZE_SPELL)
    var into := t - spell * BREEZE_SPELL
    var was := _spell_level(spell - 1)
    var to := _spell_level(spell)
    return lerpf(was, to, smoothstep(0.0, BREEZE_TURN, into))


static func _spell_level(spell: int) -> float:
    return BREEZE_LEVELS[_hash(spell) % BREEZE_LEVELS.size()]


# A small integer hash: the same number gives the same value everywhere.
static func _hash(n: int) -> int:
    var h := (n * 2654435761) & 0x7fffffff
    h = ((h >> 13) ^ h) * 1274126177 & 0x7fffffff
    return h >> 7


## This node's breeze now: held, or the village's at its flue.
func breeze_here() -> float:
    if _held_breeze >= 0.0:
        return _held_breeze
    return village_breeze(global_position.x + flue.x, _now())


## This node's burst now: held, or the furnace's on the clock.
func burst_here() -> float:
    if _held_burst >= 0.0:
        return _held_burst
    return furnace_burst(_now())


## The engine clock, or this machine's before the first world read.
func _now() -> float:
    var now := 0.0
    if clock.is_valid():
        now = clock.call()
    if now <= 0.0:
        now = Time.get_unix_time_from_system()
    return now


## The flue of a building whose chimney smokes by its hearth, or null.
static func hearth_flue(asset_id: String):
    return HEARTH_FLUES.get(asset_id, null)


## The hearth chimneys whose fire goes out when it has no wood on it (LLM-1580), and
## with it the smoke. Every other one keeps a banked fire's wisp: somebody lives there.
const GOES_OUT := ["ff72e4d7-9e03-4405-81ab-1304fbd4549e"]     # the Meeting House


## The flue of a home whose chimney smokes (HOME_FLUES), or null.
static func home_flue(asset_id: String):
    return HOME_FLUES.get(asset_id, null)


## Whether a home drawn as this asset is accounted for: a home's flue (or null:
## drawn with no chimney), or a keeper's home over a hearth (HEARTH_FLUES).
static func has_flue(asset_id: String) -> bool:
    return HOME_FLUES.has(asset_id) or HEARTH_FLUES.has(asset_id)


## Make this node a wood fire's chimney: wood smoke while `burning` (a home's
## while a villager is home, LLM-1277; the Tavern's and the Inn's while their
## hearth has wood on it, LLM-1631), else the banked fire's wisp. Each puff
## keeps the look it left with, so a change shows in the new puffs and the old
## ones rise away. A fire that is not `banked` leaves no wisp: it is out.
func wood_fire(burning: bool) -> void:
    if burning:
        every = EVERY
        smallest = SMALLEST
        largest = LARGEST
        soot = WOOD_SMOKE
        thin = WOOD_THIN
    else:
        every = WISP_EVERY
        smallest = WISP_SMALLEST
        largest = WISP_LARGEST
        soot = WISP_SMOKE
        thin = WISP_THIN
    if burning != _burning:
        _next = 0.0         # the first puff of the new look leaves at once
    _burning = burning
    light(burning or banked)


## Whether a wood fire with no wood on it is kept banked (GOES_OUT).
var banked := true

## Whether a wood fire's chimney is burning (wood_fire); a new one's is.
var _burning := true


func _process(delta: float) -> void:
    if _burning and out_at > 0.0 and clock.is_valid():
        var now: float = clock.call()
        if now > 0.0 and now >= out_at:
            wood_fire(false)
    _next -= delta
    if lit and _next <= 0.0:
        var burst := burst_here() if bursts else 1.0
        _next = lerpf(trickle_every, every, burst) * randf_range(0.6, 1.5)
        var puff := {"age": 0.0, "x": 0.0, "sway": randf() * TAU, "shape": randi() % PUFF_SHAPES}
        if bursts and not _haze:
            puff["largest"] = lerpf(TRICKLE_LARGEST, largest, burst)
            puff["soot"] = TRICKLE_SOOT.lerp(soot, burst)
        if vary > 0.0:
            puff["scale"] = randf_range(1.0 - vary, 1.0 + vary)
            puff["tone"] = randf_range(-vary, vary) * 0.25
        if ceiling > 0.0:
            puff["ceiling"] = ceiling * randf_range(0.6, 1.3)
        if splay > 0.0:
            puff["splay"] = randf_range(-splay, splay)
        if _haze:
            # The haze's puff takes its shape from the breeze as it leaves.
            var k := smoothstep(0.0, 1.0, breeze_here())
            var reach: Vector2 = HAZE_CALM["spread"].lerp(HAZE_BREEZY["spread"], k)
            puff["start"] = HAZE_CALM["at"].lerp(HAZE_BREEZY["at"], k) + Vector2(randf_range(-reach.x, reach.x), randf_range(-reach.y, reach.y))
            var haze_soot: Color = HAZE_CALM["soot"].lerp(HAZE_BREEZY["soot"], k)
            haze_soot.a *= lerpf(HAZE_TRICKLE_FADE, 1.0, burst)
            puff["soot"] = haze_soot
            puff["rise"] = lerpf(HAZE_CALM["rise"], HAZE_BREEZY["rise"], k)
            puff["largest"] = lerpf(HAZE_CALM["largest"], HAZE_BREEZY["largest"], k)
            puff["drift"] = lerpf(HAZE_CALM["drift"], HAZE_BREEZY["drift"], k)
        else:
            puff["start"] = Vector2(randf_range(-spread.x, spread.x), randf_range(-spread.y, spread.y))
        # The look it leaves with, kept: a wood fire's chimney changes between
        # wood smoke and a wisp (wood_fire), and the puffs in the air do not.
        for key in ["smallest", "largest", "soot", "thin"]:
            if not puff.has(key):
                puff[key] = get(key)
        _puffs.append(puff)
    # The wind takes a puff as it leaves the chimney's lee: the village's
    # breeze here, with a flutter.
    _clock += delta
    var wind := lerpf(WIND_CALM, WIND_BREEZY, breeze_here()) * (1.0 + FLUTTER * sin(_clock * TAU / FLUTTER_SECONDS))
    for puff in _puffs:
        puff["age"] += delta
        puff["x"] += puff.get("drift", drift) * wind * minf(1.0, puff["age"] / 1.5) * delta
        puff["x"] += puff.get("splay", 0.0) * minf(1.0, puff["age"] / 8.0) * delta
    _puffs = _puffs.filter(func(p): return p["age"] < life)
    if not lit and _puffs.is_empty():
        set_process(false)
    queue_redraw()


func light(on: bool) -> void:
    lit = on
    if on:
        set_process(true)


func _draw() -> void:
    for puff in _puffs:         # the oldest, highest and largest, first
        var t: float = puff["age"] / life
        var age: float = puff["age"]
        var at := Vector2(puff["x"] + sin(puff["sway"] + age * 1.3) * wobble * t, -_height(puff))
        at += puff.get("start", Vector2.ZERO)
        var r := _radius(puff)
        var tone: float = puff.get("tone", 0.0)
        var new_colour: Color = puff.get("soot", soot) + Color(tone, tone, tone, 0.0)
        var color := new_colour.lerp(puff.get("thin", thin), t)
        color.a = new_colour.a * minf(1.0, age / 0.3) * pow(1.0 - t, 1.2)
        var size := Vector2.ONE * PUFF_SPAN * r
        var to := Rect2((flue + at - size / 2.0).round(), size)
        var from := puff_cell(r, puff["shape"])
        if r >= PUFF_TRIM_FROM:
            to = _trimmed(to, puff["shape"])
            from = _trimmed(from, puff["shape"])
        draw_texture_rect_region(PUFFS, to, from, color)


## How high a puff is above where it started, px: it climbs at its rise,
## slowing as it nears its ceiling, or with no ceiling keeps rising, a little
## slower as it ages.
func _height(puff: Dictionary) -> float:
    var age: float = puff["age"]
    var climb: float = puff.get("rise", rise)
    if puff.has("ceiling"):
        var top: float = puff["ceiling"]
        return top * (1.0 - exp(-climb * age / top))
    return climb * age * (1.0 - 0.25 * age / life)


## A puff's radius as drawn now (px): it swells from smallest to its largest
## over its life, by its own scale.
func _radius(puff: Dictionary) -> int:
    var t: float = puff["age"] / life
    return int(round(lerpf(puff.get("smallest", smallest), puff.get("largest", largest), sqrt(t)) * puff.get("scale", 1.0)))


## The puffs, painted (tools/landscape-art/smoke_puffs.py). Painted, as a shape
## made by formula shows its rule where puffs stand apart: a wave round the edge
## was a star (LLM-1590). One sheet holds every size, so all the smoke in the
## air goes to the graphics card together: a row for each radius in PUFF_RADII
## from the top, PUFF_SHAPES square cells in it, each PUFF_SPAN radii wide and
## PUFF_GAP px from the next. A puff has as much smoke as a disc of its radius.
const PUFFS := preload("res://assets/smoke/puffs.png")
const PUFF_SHAPES := 7
const PUFF_RADII := [64, 48, 32, 24, 16, 12, 8, 6, 4, 3, 2, 1]
const PUFF_SPAN := 3
const PUFF_GAP := 2
## The part of its cell each puff lies in, from radius PUFF_TRIM_FROM up: left,
## top, width and height, in PUFF_TRIMths of the cell's side. Only that part is
## drawn, as a tablet spends as long on clear pixels as on smoke.
const PUFF_TRIM := 24
const PUFF_TRIM_FROM := 8
const PUFF_TRIMS := [[1, 0, 22, 24], [1, 3, 22, 18], [1, 3, 22, 18], [1, 2, 22, 19], [0, 2, 24, 20], [2, 0, 20, 24], [0, 2, 23, 20]]


static func _trimmed(cell: Rect2, shape: int) -> Rect2:
    var trim: Array = PUFF_TRIMS[shape]
    var part := cell.size / PUFF_TRIM
    return Rect2(cell.position + Vector2(trim[0], trim[1]) * part, Vector2(trim[2], trim[3]) * part)


## Where on the sheet painted puff `shape` is, to draw it at radius r: in the
## smallest row that is not smaller than r, or the largest there is.
static func puff_cell(r: int, shape: int) -> Rect2:
    var top := 0
    for i in PUFF_RADII.size():
        var side: int = PUFF_SPAN * PUFF_RADII[i]
        if i == PUFF_RADII.size() - 1 or PUFF_RADII[i + 1] < r:
            return Rect2(shape * (side + PUFF_GAP), top, side, side)
        top += side + PUFF_GAP
    return Rect2()
