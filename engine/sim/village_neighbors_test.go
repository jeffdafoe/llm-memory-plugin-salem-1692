package sim

import (
	"math/rand"
	"testing"
	"time"
)

// Every town that can be a village is one, and a road leads to each. In each class of
// travelers somebody is left, and he comes from none of them.
func TestNoClassOfTravelersRunsEmpty(t *testing.T) {
	var towns []string
	for _, p := range visitorPersonas {
		if _, err := ParseVillageName(p.Origin); err == nil {
			towns = append(towns, p.Origin)
		}
	}
	if len(towns) < 5 {
		t.Fatalf("only %v can be villages", towns)
	}
	w := &World{Actors: map[ActorID]*Actor{}}
	var roads []VillageRoad
	for _, town := range towns {
		roads = append(roads, VillageRoad{Name: town}) // no id: they never connected
	}
	w.SetVillageRoads(roads, true)
	for _, class := range []VisitorClass{VisitorClassFactor, VisitorClassCarter, VisitorClassDealer, VisitorClassPasser} {
		for seed := range int64(100) {
			p, ok := pickVisitorPersona(w, rand.New(rand.NewSource(seed)), class)
			if !ok {
				t.Fatalf("no %s is left", class)
			}
			if _, err := ParseVillageName(p.Origin); err == nil {
				t.Fatalf("%s comes from %s, which is a village", p.Name, p.Origin)
			}
		}
	}
}

// A returner stays away too, and comes again when the road is gone.
func TestAReturnerFromAConnectedVillageStaysAway(t *testing.T) {
	w := messengerNewsTestWorld()
	now := time.Now()
	w.RecurringVisitors = map[RecurringVisitorID]*RecurringVisitor{
		"r": {ID: "r", Name: "Master Babbage", Origin: "Lynn", NextReturnAt: now.Add(-time.Hour)},
	}
	due := func() bool { _, ok := w.pickDueReturner(now); return ok }
	if !due() {
		t.Fatal("he does not come at all")
	}
	w.SetVillageRoads([]VillageRoad{{Name: "Beverly"}, {Name: "Lynn"}}, true)
	if due() {
		t.Error("he comes from a real village")
	}
	w.SetVillageRoads(nil, false)
	if due() {
		t.Error("he comes while the link is down")
	}
	w.SetVillageRoads(nil, true)
	if !due() {
		t.Error("he does not come again")
	}
	// After a start, before there is a link: the name is saved.
	w = messengerNewsTestWorld()
	w.RecurringVisitors = map[RecurringVisitorID]*RecurringVisitor{
		"r": {ID: "r", Name: "Master Babbage", Origin: "Lynn", NextReturnAt: now.Add(-time.Hour)},
	}
	w.KnownVillages = map[string]KnownVillage{"0": {Name: "Lynn"}}
	if due() {
		t.Error("he comes before the link is up")
	}
}
