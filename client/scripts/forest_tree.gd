extends RefCounted
## The trees of the western forest (LLM-1527). Such a tree is a crop: its state's
## name ends in the growth stage, after any season look ("autumn-clean-growth-3").

const STUMP := 1
const SAPLING := 2
const YOUNG := 3
const FULL := 4

## What a forest tree gives (sim.LogItemKind).
const YIELD := "log"

## The part of the trunk an axe bites into, world px from the tree's foot.
const TRUNK := Rect2(-10, -44, 20, 40)


## The growth stage in state's name, or 0 for a state without one.
static func stage(state: String) -> int:
    var at := state.rfind("growth-")
    return int(state.substr(at + 7)) if at >= 0 else 0


## Whether a placed tree is too small to be a wood: a stump or a sapling makes no
## darkness, holds no fog and hides nobody.
static func is_low(tree: Node) -> bool:
    return stage(str(tree.get_meta("current_state", ""))) in [STUMP, SAPLING]


## What the tooltip says of logs: how many a full tree gives, or why it gives none.
static func logs_text(logs: int, state: String) -> String:
    if logs > 0:
        return "%d log%s" % [logs, "" if logs == 1 else "s"]
    return "Felled, and growing back" if stage(state) == STUMP else "Too young to fell"
