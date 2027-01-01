extends RefCounted
## The trees of the western forest (LLM-1527). Such a tree is a crop: its state's
## name ends in the growth stage, after any season look ("autumn-clean-growth-3").

const STUMP := 1
const SAPLING := 2
const YOUNG := 3
const FULL := 4
const FELLED := "felled"

## What a forest tree gives (sim.LogItemKind).
const YIELD := "log"

## The part of the trunk an axe bites into, world px from the tree's foot.
const TRUNK := Rect2(-10, -44, 20, 40)


## The growth stage in state's name, or 0 for a state without one.
static func stage(state: String) -> int:
    var at := state.rfind("growth-")
    return int(state.substr(at + 7)) if at >= 0 else 0


## Whether a placed tree is too small to be a wood: a stump or a sapling makes no
## darkness, holds no fog and hides nobody. Nor does a felled one.
static func is_low(tree: Node) -> bool:
    var state := str(tree.get_meta("current_state", ""))
    return is_felled(state) or stage(state) in [STUMP, SAPLING]


## Whether state is that of a tree that lies beside its stump, not cut up yet
## (sim.StateFelled, LLM-1722): "felled", or a season look's "winter-felled".
static func is_felled(state: String) -> bool:
    return state == FELLED or state.ends_with("-" + FELLED)


## The state of the whole tree that looks as a felled one in `state` does. A stump
## has fewer season looks than a tree: these are the nearest.
static func standing_state(state: String) -> String:
    var look := state.trim_suffix(FELLED).trim_suffix("-")
    look = str({"autumn": "autumn-leaves", "winter": "winter-clean"}.get(look, look))
    return ("" if look == "" else look + "-") + "growth-%d" % FULL


## What the tooltip says of logs: how many a full tree gives, or why it gives none.
static func logs_text(logs: int, state: String) -> String:
    if is_felled(state):
        return "Felled, and not cut up yet"
    if logs > 0:
        return "%d log%s" % [logs, "" if logs == 1 else "s"]
    return "Felled, and growing back" if stage(state) == STUMP else "Too young to fell"
