package perception

import (
	"maps"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// house_lot.go — the constable's side of a player's house lot (LLM-1725). The town gives a player
// a lot, and the story sends them to the constable to ask about it. He is the one who has to know
// of it: without this line he may tell them that there is no such lot, a moment after their page
// said that it is theirs.
//
// The lot is given as the player speaks to him, so it is theirs by the time he answers. The line
// stands whenever he talks with somebody who has a lot, and states facts only: there is no tool
// for it and nothing he must do.

// HouseLotView is the "## The town's house lots" section: who of those he talks with has a lot.
type HouseLotView struct {
	// Owners are their names, or how he would speak of somebody whose name he does not know.
	Owners []string
}

// buildHouseLots returns the section for a constable in talk with a player who has a house lot,
// nil otherwise. Pure over the snapshot.
func buildHouseLots(snap *sim.Snapshot, actorID sim.ActorID, actorSnap *sim.ActorSnapshot) *HouseLotView {
	if snap == nil || !isConstableSnapshot(actorSnap) {
		return nil
	}
	has := map[sim.ActorID]bool{}
	for _, obj := range snap.VillageObjects {
		if obj != nil && obj.AssetID == sim.SurveyPostAssetID && obj.OwnerActorID != "" {
			has[obj.OwnerActorID] = true
		}
	}
	sc := buyerCoPresenceScope(snap, actorSnap)
	var owners []string
	// Go gives a map in no fixed order: sorted, the prompt is the same each time.
	for _, id := range slices.Sorted(maps.Keys(has)) {
		other := snap.Actors[id]
		if id == actorID || other == nil || other.Kind != sim.KindPC || !sc.presentInBuilding(other) {
			continue
		}
		name := "the newcomer with you"
		if _, known := actorSnap.Acquaintances[other.DisplayName]; known && other.DisplayName != "" {
			name = other.DisplayName
		}
		owners = append(owners, name)
	}
	if len(owners) == 0 {
		return nil
	}
	return &HouseLotView{Owners: owners}
}

func renderHouseLots(b *strings.Builder, v *HouseLotView) {
	if v == nil {
		return
	}
	b.WriteString("## The town's house lots\n")
	for _, name := range v.Owners {
		b.WriteString("The town has given ")
		b.WriteString(name)
		b.WriteString(" one of the house lots that are marked out with stakes. It is set down on paper, it is theirs to keep, and they owe nothing for it.\n")
	}
}
