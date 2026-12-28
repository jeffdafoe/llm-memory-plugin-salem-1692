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
	w.SetNeighborVillages(towns)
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
	w.SetNeighborVillages([]string{"Beverly", "lynn"})
	if due() {
		t.Error("he comes from a real village")
	}
	w.SetNeighborVillages(nil)
	if !due() {
		t.Error("he does not come again")
	}
}
