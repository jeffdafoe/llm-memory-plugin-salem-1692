extends RefCounted
## What the tooltip says of corn (LLM-1705). Corn follows the year and has no stock
## of its own (LLM-1623), so there is no count to ask the server for: the look that
## a plant shows says how it stands. Its states carry the engine's tags for that,
## "month-7" for a month they are shown in and "harvest-24" for a shock with corn on it.

## Every corn plant's name for a player. The catalog has several kinds ("Corn 4"), and
## a plant has no display_name, since a named thing is a place to the villagers.
const NAME := "Corn"

const STUBBLE := "Stubble until spring"
const CUT := "Cut"
const SHOCK := "Cut and drying in a shock"
const GROWING := {4: "Just sprouting", 5: "Just sprouting", 6: "Knee-high",
    7: "Tall, the ears filling", 8: "Tall, the ears filling"}


## How a plant of asset stands that shows state, or "" for anything but corn. season is
## the village's: a shock husked in autumn shows December's stubble already.
static func status(asset: Dictionary, state: String, season: String) -> String:
    if str(asset.get("category", "")) != "crops":
        return ""
    for s in asset.get("states", []):
        var tags = s.get("tags", [])
        if str(s.get("state", "")) != state or not tags is Array:
            continue
        var month := 0
        for tag in tags:
            if str(tag).begins_with("harvest-"):
                return SHOCK
            if str(tag).begins_with("month-"):
                month = int(str(tag).trim_prefix("month-"))
        if month == 0:
            return ""
        if GROWING.has(month):
            return GROWING[month]
        return CUT if month in [9, 10, 11] or season == "autumn" else STUBBLE
    return ""
