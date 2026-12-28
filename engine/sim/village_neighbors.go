package sim

import (
	"slices"
	"strings"
	"sync/atomic"
)

// village_neighbors.go — LLM-1543. The real villages that a road leads to.
//
// An invented traveler may not come from a town that is a real village: the people there
// are real too, and nobody there knows him. So he stays away as long as there is a road
// to it, also while that road is impassable.
//
// The list comes from the coordinator (package villagelink) and is only in memory. After a
// start of the engine it is empty until the first connection, so in that time a traveler
// from such a town can come once.

// villageNeighbors is written by the link's goroutine and read by the world's. An atomic
// pointer needs no lock, and the link need not wait for the world.
type villageNeighbors struct {
	names atomic.Pointer[[]string]
}

// SetNeighborVillages takes the names of all villages that a road leads to. Any goroutine
// may call it.
func (w *World) SetNeighborVillages(names []string) {
	names = slices.Clone(names)
	w.neighbors.names.Store(&names)
}

// isRealVillage reports whether a town of the invented travelers is this village (LLM-1541)
// or one that a road leads to. No class of travelers comes only from towns that can be
// villages, so there is always somebody left (TestNoClassOfTravelersRunsEmpty).
func (w *World) isRealVillage(town string) bool {
	if strings.EqualFold(town, VillageNameOr(w.Settings.VillageName)) {
		return true
	}
	names := w.neighbors.names.Load()
	return names != nil && slices.ContainsFunc(*names, func(name string) bool { return strings.EqualFold(town, name) })
}
