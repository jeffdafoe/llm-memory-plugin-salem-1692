package httpapi

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// A client that loads is given each actor's clothes as last announced, so the next
// change announced finds it with the same ones every other client has.
func TestAgentsFromSnapshot_AppearanceAsAnnounced(t *testing.T) {
	snap := &sim.Snapshot{
		Actors:      map[sim.ActorID]*sim.ActorSnapshot{"john": {DisplayName: "John"}, "new": {DisplayName: "New"}},
		Appearances: map[sim.ActorID]sim.Appearance{"john": {WorkClothes: "tavern", Clothes: sim.ClothesWorn}},
	}
	byID := map[string]AgentDTO{}
	for _, a := range agentsFromSnapshot(snap, nil) {
		byID[a.ID] = a
	}
	if a := byID["john"]; a.WorkClothes != "tavern" || a.ClothesWear != 1 {
		t.Errorf("john: %q, %d; want tavern, 1", a.WorkClothes, a.ClothesWear)
	}
	if a := byID["new"]; a.WorkClothes != "" || a.ClothesWear != 0 {
		t.Errorf("an actor not sampled yet: %q, %d; want none", a.WorkClothes, a.ClothesWear)
	}
}
