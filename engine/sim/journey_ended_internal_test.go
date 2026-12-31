package sim

import (
	"fmt"
	"testing"
	"time"
)

// What the coordinator hears of a journey: what he took, what he has, and what he brought.
func TestEndedTrips(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	w := NewWorld(Repository{})
	w.Settings.VillageName, w.Settings.JourneyMaxCoins, w.Settings.JourneyMaxGoods = "Salem", 500, 60
	goes := func(id ActorID) *Actor {
		a := &Actor{ID: id, DisplayName: "John Ellis", Kind: KindNPCStateful, Needs: map[NeedKey]int{},
			Away: &AwayRecord{Status: AwayTraveling, Since: now, Coins: 40, Pack: PackOf(Lot{Kind: "ale", Qty: 3})}}
		w.AwayActors[id] = a
		w.beginTrip(a, beverlyID, 1, now)
		return a
	}
	john := goes("john")
	john.Away.Coins, john.Away.Pack = 55, PackOf(Lot{Kind: "ale", Qty: 1}) // a journey_carries
	if p := w.awayPerson(john); p.Took == nil || p.Took.Coins != 40 || p.Took.Goods["ale"] != 3 || p.Coins != 55 {
		t.Fatalf("on the way he took %+v and has %d", p.Took, p.Coins)
	}
	trip := john.Away.Trip.ID
	w.comeHome(john, EndBack, 60, PackOf(Lot{Kind: "ale", Qty: 2}, Lot{Kind: "axe", Qty: 1, Worn: []int{3}}), nil, now)
	if len(w.journeys.ended) != 1 || len(w.journeys.took) != 0 {
		t.Fatalf("%d are over, and %d purses are kept", len(w.journeys.ended), len(w.journeys.took))
	}
	e := w.journeys.ended[0]
	if e.Trip != trip || e.VillageID != beverlyID || e.How != EndBack || e.Took.Coins != 40 || e.Brought.Coins != 60 || fmt.Sprint(e.Brought.Goods) != "map[ale:2 axe:1]" {
		t.Errorf("it is told as %+v, he took %+v", e, e.Took)
	}

	// The one before stays as it is for whoever reads it, and each is told for ten minutes.
	told := w.journeys.ended
	now = now.Add(6 * time.Minute)
	w.comeHome(goes("josiah"), EndSilent, 1, Goods{}, nil, now)
	if len(told) != 1 || len(w.journeys.ended) != 2 {
		t.Errorf("%d and %d", len(told), len(w.journeys.ended))
	}
	now = now.Add(5 * time.Minute)
	w.forgetEndedTrips(now)
	if len(w.journeys.ended) != 1 || w.journeys.ended[0].How != EndSilent {
		t.Errorf("after eleven minutes: %+v", w.journeys.ended)
	}
	for i := range endedTripsKept + 50 {
		w.comeHome(goes(ActorID(fmt.Sprint(i))), EndBack, 1, Goods{}, nil, now)
	}
	if len(w.journeys.ended) != endedTripsKept {
		t.Errorf("%d are kept", len(w.journeys.ended))
	}
}
