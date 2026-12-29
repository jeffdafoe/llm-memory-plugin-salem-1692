extends RefCounted
## Notices when the game gets slow for this player, and saves where they were as a
## `slowdown` client event (LLM-1630), so that nobody has to test a device: the
## record is looked up when somebody says that the game was slow.
##
## Two things are a slowdown: a frame rate that stays under half of this device's
## own normal (what: "slow"), and one frame of a second or more ("freeze").
##
## frame_rate.gd owns the clock and leaves out a hidden tab and a device that
## slept; it hands every other frame to tick(). A frame is only added up. The rest
## is done once a second, and the place, the weather and the windows are looked up
## only for a slowdown that will be written.

## The rate must be under this share of the normal,
const SLOW_SHARE := 0.5
## for so many seconds in a row.
const SLOW_SECONDS := 5
const FREEZE_SECONDS := 1.0
## A spell that is long enough, or has a freeze in it, is over when the rate has been
## fine for so long. One good second in the middle does not make two spells of it.
const RECOVERED_SECONDS := 3.0
## At most one record in this time; and a spell that lasts longer is written after
## it, while it still runs, and then not again.
const RECORD_SECONDS := 60.0

## The normal is the middle rate of the last twenty minutes, a rate for each second.
## A slow start is outweighed by what comes after it, and a device that is slow all
## the time has a slow normal.
const NORMAL_SECONDS := 1200
## Before so many seconds there is no normal, and only a freeze is noticed.
const LEARN_SECONDS := 60
## A faster second counts as this. A fast screen that falls from 144 to 65 frames a
## second is not slow for anybody.
const FAST_ENOUGH := 60

## Something that happened up to so many seconds before a slowdown may be its cause.
const JUST_BEFORE_SECONDS := 3.0
## Named things that are no place to be: there are dozens of them on the map.
const NOT_PLACES := ["tree", "crops", "bush", "prop"]
const LONGEST_NAME := 40

## frame_rate.gd: its world, what the view has to draw, and the device.
var meter: Node = null
## The names of the windows that are open, or ""; main.gd knows.
var windows: Callable = func() -> String: return ""
## How a record goes out: kind, detail, and whether the page may be closing.
var report: Callable = _report

var _clock := 0.0          # seconds of play
var _settle_left := INF    # until the village is there
var _since_record := RECORD_SECONDS
var _happening := ""
var _happened_at := -INF
var _where_before := {}    # where the character stood when the village was taken down

# The second that is running.
var _seconds := 0.0
var _frames := 0
var _longest := 0.0

# How many of the last NORMAL_SECONDS had each rate. A ring, so that the oldest
# second leaves the count when a new one comes.
var _rates := PackedByteArray()
var _next_rate := 0
var _count_of := PackedInt32Array()

# The slow spell that is running, from its first slow second.
var _spell := {}
## Good seconds after the last slow one: part of the spell only if it goes on.
var _good := {}
var _in_a_row := 0         # slow seconds with no good one between them
var _written := false      # this spell has its record
var _waiting := {}         # a record that must wait for its minute


func _init() -> void:
    _count_of.resize(FAST_ENOUGH + 1)


## The village is on the screen. The first time that is the end of loading; the last
## of the art and the fade-in still get `settle` seconds. After that it is the end of
## a reconnect.
func village_up(settle: float) -> void:
    _where_before = {}
    if _settle_left == INF:
        _settle_left = settle


## Something that can cost a long frame by itself. A slowdown that comes with it is
## still written, and says so.
func happened(what: String) -> void:
    _happening = what
    _happened_at = _clock


## The connection was lost and the village is built anew. Its people go too, so where
## the character stands is noted first.
func reconnecting() -> void:
    _where_before = _named(_where_now(), _where_before)
    happened("reconnecting")


func tick(seconds: float) -> void:
    _clock += seconds
    if _settle_left > 0.0:
        _settle_left -= seconds
        return
    _seconds += seconds
    _frames += 1
    if seconds > _longest:
        _longest = seconds
    if _seconds >= 1.0:
        _end_second()


## Measuring stops: the tab is hidden, which is also how closing it begins, or the
## device slept. A spell that runs is over as far as anybody can tell.
func break_off(leaving: bool) -> void:
    _seconds = 0.0
    _frames = 0
    _longest = 0.0
    _finish("page_left", leaving)


func _end_second() -> void:
    var second := {"seconds": _seconds, "frames": _frames, "longest": _longest}
    var rate := _frames / _seconds
    var freeze := _longest >= FREEZE_SECONDS
    var usual := normal()
    _seconds = 0.0
    _frames = 0
    _longest = 0.0
    _since_record += second["seconds"]
    _learn(rate)
    if freeze or rate < usual * SLOW_SHARE:
        _in_a_row += 1
        _add(_spell, _good)
        _add(_spell, second)
        _good = {}
        if _in_a_row >= SLOW_SECONDS:
            _spell["slow"] = true
        if not _written and not _spell.has("scene"):
            if freeze or not _spell.has("begin"):
                _note_begin(second)
            if freeze or _is_slow():
                _look_up(usual)
        if not _written and _is_slow() and _spell["seconds"] >= RECORD_SECONDS:
            _write("still_slow", false)
    elif not _spell.is_empty():
        _in_a_row = 0
        _add(_good, second)
        if not _spell.has("scene") or _good["seconds"] >= RECOVERED_SECONDS:
            _finish("recovered", false)
    _send(false)


func _is_slow() -> bool:
    return _spell.has("slow")


static func _add(to: Dictionary, second: Dictionary) -> void:
    if second.is_empty():
        return
    for key in ["seconds", "frames"]:
        to[key] = to.get(key, 0) + second[key]
    to["longest"] = maxf(to.get("longest", 0.0), second["longest"])


func _learn(rate: float) -> void:
    var whole := mini(int(rate), FAST_ENOUGH)
    if _rates.size() < NORMAL_SECONDS:
        _rates.append(whole)
    else:
        _count_of[_rates[_next_rate]] -= 1
        _rates[_next_rate] = whole
        _next_rate = (_next_rate + 1) % NORMAL_SECONDS
    _count_of[whole] += 1


## This device's normal frame rate, or 0 while it is not known.
func normal() -> int:
    if _rates.size() < LEARN_SECONDS:
        return 0
    var below := 0
    for rate in _count_of.size():
        below += _count_of[rate]
        if below * 2 > _rates.size():
            return rate
    return 0


func _finish(how: String, leaving: bool) -> void:
    if not _written:
        _write(how, leaving)
    _spell = {}
    _good = {}
    _in_a_row = 0
    _written = false
    _send(leaving)


## The spell as a record, if it is one: a few slow seconds are not.
func _write(how: String, leaving: bool) -> void:
    if not _spell.has("scene"):
        return
    _written = true
    var detail: Dictionary = _spell["scene"].duplicate()
    detail["worst_ms"] = roundi(_spell["longest"] * 1000.0)
    if _is_slow():
        detail["what"] = "slow"
        detail["end"] = how
        detail["fps"] = snappedf(_spell["frames"] / _spell["seconds"], 0.1)
        detail["seconds"] = snappedf(_spell["seconds"], 0.1)
    else:
        detail["what"] = "freeze"
        detail["seconds"] = snappedf(_spell["longest"], 0.1)
    # Two that wait for the same minute: the longer one is kept, and counts the other.
    if not _waiting.is_empty():
        var missed: int = _waiting.get("missed", 0) + 1
        if _waiting["seconds"] > detail["seconds"]:
            detail = _waiting
        detail["missed"] = missed
    _waiting = detail
    _send(leaving)


func _send(leaving: bool) -> void:
    if _waiting.is_empty() or _since_record < RECORD_SECONDS:
        return
    _since_record = 0.0
    var detail := _waiting
    _waiting = {}
    detail.merge(meter.device())
    report.call("slowdown", detail, leaving)


## What a spell begins with, noted in its first slow second: the player may be
## somewhere else by the time it is long enough to be written. Cheap, because most
## slow seconds come to nothing.
func _note_begin(second: Dictionary) -> void:
    var world: Node2D = meter.world
    var just_before: bool = _happened_at >= _clock - second["seconds"] - JUST_BEFORE_SECONDS
    _spell["begin"] = {
        "where": _where_now(),
        "where_before": _where_before,
        "weather": "snowstorm" if world.is_snowing() else str(world.current_weather).left(LONGEST_NAME),
        "phase": str(world.current_phase).left(LONGEST_NAME),
        "window": str(windows.call()).left(LONGEST_NAME),
        "during": _happening if just_before else "",
    }


## The spell will be written: the rest is looked up, once.
func _look_up(usual: int) -> void:
    var begin: Dictionary = _spell["begin"]
    var view: Dictionary = meter.surroundings()
    _spell["scene"] = {
        "normal_fps": usual,
        "zoom": view["zoom"],
        "trees": view["trees"],
        "device": _device_word(),
    }
    for key in ["weather", "phase", "window", "during"]:
        _spell["scene"][key] = begin[key]
    _spell["scene"].merge(_named(begin["where"], begin["where_before"]))


## Where the character stands: a point, and the building they are in, or "". {} with
## no character on the map.
func _where_now() -> Dictionary:
    var world: Node2D = meter.world
    var me: Node2D = world.placed_npcs.get(world.pc_actor_id, null)
    if me == null:
        return {}
    var building := str(me.get_meta("inside_structure_id", "")) if bool(me.get_meta("inside", false)) else ""
    return {"at": me.position, "building": building}


## That as the record has it, by name and tile. While the village is built anew,
## `before` is the place from before it.
func _named(where: Dictionary, before: Dictionary) -> Dictionary:
    var world: Node2D = meter.world
    if where.is_empty() or world.placed_objects.is_empty():
        return {"place": ""} if before.is_empty() else before
    var tile: Vector2i = meter.get_node("/root/VillageApi").world_to_tile(where["at"])
    return {
        "place": place_of(world.placed_objects, where, meter.get_node("/root/Catalog").assets),
        "tile_x": tile.x,
        "tile_y": tile.y,
    }


## The building the character is in ("Tavern"), else the nearest place ("near
## Tavern"). "" with nothing named on the map.
static func place_of(objects: Dictionary, where: Dictionary, assets: Dictionary) -> String:
    var building: Node2D = objects.get(where["building"], null)
    if building != null:
        var its_name := str(building.get_meta("display_name", ""))
        if its_name == "":
            its_name = str(_asset_of(building, assets).get("name", ""))
        return its_name.left(LONGEST_NAME)
    var nearest := ""
    var nearest_distance := INF
    for node in objects.values():
        # What is attached to a building stands at an offset from it.
        if not is_instance_valid(node) or str(node.get_meta("attached_to", "")) != "":
            continue
        var its_name := str(node.get_meta("display_name", ""))
        if its_name == "" or str(_asset_of(node, assets).get("category", "")) in NOT_PLACES:
            continue
        var distance: float = where["at"].distance_squared_to(node.position)
        if distance < nearest_distance:
            nearest_distance = distance
            nearest = its_name
    return "" if nearest == "" else ("near " + nearest).left(LONGEST_NAME)


static func _asset_of(node: Node2D, assets: Dictionary) -> Dictionary:
    return assets.get(str(node.get_meta("asset_id", "")), {})


## The system's name does not tell: Chrome on a tablet can call itself a Linux computer.
func _device_word() -> String:
    var guard := meter.get_node("/root/OrientationGuard")
    if guard.is_phone():
        return "phone"
    return "tablet" if guard.is_touch() else "computer"


func _report(kind: String, detail: Dictionary, leaving: bool) -> void:
    meter.get_node("/root/ClientEvents").report(kind, detail, leaving)
