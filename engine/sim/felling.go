package sim

import "time"

// felling.go: the trees of the western forest (LLM-1527). A forest tree is a crop
// (berry_state.go): one placed tree with one object_refresh row that yields logs.
// Full grown it has stock, so it can be felled; felled, it is a stump, then a
// sapling, then a half-grown tree, until the row refills. Felling is the ordinary
// harvest (source_activity.go), and who may fell is the ordinary rule for a source
// nobody owns (MayGatherSource): someone with a forage line for logs. All that is
// special is here: the good, and the time one tree takes.

// LogItemKind is a log of the forest's trees, what the sawmill saws.
const LogItemKind ItemKind = "log"

// FellingDuration is how long one tree takes: long enough to see the axe swing,
// not the few seconds of picking a bush.
const FellingDuration = time.Minute

// harvestDuration is how long it takes to gather item at its source.
func harvestDuration(item ItemKind) time.Duration {
	if item == LogItemKind {
		return FellingDuration
	}
	return HarvestActivityDuration
}
