package sim

import (
	"strings"
	"time"
)

// felling.go: the trees of the western forest (LLM-1527). A forest tree is a crop
// (berry_state.go): one placed tree with one object_refresh row that yields logs.
// Full grown it has stock, so it can be felled; felled, it is a stump, then a
// sapling, then a half-grown tree, until the row refills. Felling is the ordinary
// harvest (source_activity.go), and who may fell is the ordinary rule for a source
// nobody owns (MayGatherSource): someone with a forage line for logs.
//
// What is special is here. The harvest of a tree has two windows, one after the
// other (LLM-1722): in the first he chops until the tree falls, in the second he cuts
// it up where it lies, and the logs are his at the end of that. Between the two the
// tree is in a state of its own, StateFelled. It still has its stock, for nobody has
// taken the logs, so if he leaves, it lies there, over a restart too (the state is
// saved with the object), until somebody who may fell comes and cuts it up.

// LogItemKind is a log of the forest's trees, what the sawmill saws.
const LogItemKind ItemKind = "log"

const (
	// FellingDuration is how long he chops before the tree falls: long enough to see
	// the axe swing, not the few seconds of picking a bush.
	FellingDuration = 40 * time.Second
	// CuttingUpDuration is how long he cuts up a tree that lies. The client shows the
	// trunk going log by log in this time (felled_tree.gd, CUTTING_SECONDS).
	CuttingUpDuration = 30 * time.Second
)

// StateFelled is the tag of a tree that lies beside its stump, and the name of its
// state in the summer look. The other looks are "<look>-felled".
const StateFelled = "felled"

// Felled reports whether obj is a tree that lies there and is not cut up yet.
func (obj *VillageObject) Felled() bool {
	return obj.CurrentState == StateFelled || strings.HasSuffix(obj.CurrentState, "-"+StateFelled)
}

// harvestDuration is how long it takes to gather item at obj.
func harvestDuration(obj *VillageObject, item ItemKind) time.Duration {
	switch {
	case item != LogItemKind:
		return HarvestActivityDuration
	case obj.Felled():
		return CuttingUpDuration
	}
	return FellingDuration
}

// fellTree lays down a standing tree, and reports whether it did: not one without a
// picture of it lying, which is cut and taken in one go.
//
// MUST be called from inside a Command.Fn (mutates world state + emits).
func fellTree(w *World, obj *VillageObject, now time.Time) bool {
	asset := w.Assets[obj.AssetID]
	if asset == nil || asset.StateForTag(StateFelled) == nil {
		return false
	}
	setVillageObjectStateInline(w, obj, seasonState(asset, StateFelled, seasonLooksNow(w, now)))
	return true
}
