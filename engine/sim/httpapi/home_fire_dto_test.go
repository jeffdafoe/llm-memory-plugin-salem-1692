package httpapi

import (
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// LLM-1581: what the client is told of a home's fire is the prompt's rule over the same
// snapshot, also when the world has told nobody of a change yet, as after a start.
func TestObjectDTO_HomeFireOut(t *testing.T) {
	const day = 54000
	for _, tc := range []struct {
		name  string
		wood  *int
		state sim.ActorState
		told  bool // what the world last told the clients
		rules sim.HomeWoodRules
		want  bool
	}{
		{"no wood, first look after a start", new(int), sim.StateIdle, false, sim.HomeWoodRules{On: true, Percent: 100, DayNeed: day, DaysToSpring: 78}, true},
		{"a house that saves, asleep", ptr(10 * day), sim.StateSleeping, false, sim.HomeWoodRules{On: true, Percent: 100, DayNeed: day, DaysToSpring: 78}, true},
		{"somebody has just woken there", ptr(10 * day), sim.StateIdle, true, sim.HomeWoodRules{On: true, Percent: 100, DayNeed: day, DaysToSpring: 78}, false},
		{"never given wood", nil, sim.StateIdle, false, sim.HomeWoodRules{On: true, Percent: 100, DayNeed: day, DaysToSpring: 78}, false},
		{"the rule is off", new(int), sim.StateIdle, false, sim.HomeWoodRules{}, false},
	} {
		snap := &sim.Snapshot{
			HomeWood:       tc.rules,
			VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"ellis": {ID: "ellis", HomeWood: tc.wood, HomeFireOut: tc.told}},
			Actors:         map[sim.ActorID]*sim.ActorSnapshot{"elizabeth": {Kind: sim.KindNPCShared, State: tc.state, HomeStructureID: "ellis", InsideStructureID: "ellis"}},
		}
		got := objectsFromSnapshot(snap, nil)
		if len(got) != 1 || got[0].HomeFireOut != tc.want {
			t.Errorf("%s: %+v, want out = %v", tc.name, got, tc.want)
		}
	}
}

func ptr(n int) *int { return &n }
