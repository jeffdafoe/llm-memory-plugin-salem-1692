package sim

import (
	"fmt"
	"testing"
	"time"
)

// harvestWorld has a field of twenty shocks and ten other plants, and a crib with stock.
func harvestWorld(stock int) (*World, *Actor, *ObjectRefresh) {
	w := NewWorld(Repository{})
	shocks, others, store := cornAsset(), cornAsset(), cribAsset()
	others.ID = "other"
	for i := range shocks.States {
		if shocks.States[i].State == "shock" {
			shocks.States[i].Tags = append(shocks.States[i].Tags, "harvest-24")
		}
	}
	w.Assets = map[AssetID]*Asset{"corn": shocks, "other": others, "crib": store}
	c := crib(stock, 480)
	c.OwnerActorID = "moses"
	w.VillageObjects = map[VillageObjectID]*VillageObject{"crib": c}
	for i := range 30 {
		id := VillageObjectID(fmt.Sprintf("corn-%02d", i))
		asset := AssetID("corn")
		if i >= 20 {
			asset = "other"
		}
		w.VillageObjects[id] = &VillageObject{ID: id, AssetID: asset, OwnerActorID: "moses", CurrentState: "tall"}
	}
	moses := &Actor{ID: "moses", WorkStructureID: "farm", InsideStructureID: "farm"}
	w.Actors = map[ActorID]*Actor{"moses": moses}
	return w, moses, c.Refreshes[0]
}

// live runs the sweep three times on each day.
func live(w *World, from, to time.Time, each func(day time.Time)) {
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		for h := range 3 {
			regenObjectRefresh(w, day.Add(time.Duration(10+h)*time.Hour))
		}
		if each != nil {
			each(day)
		}
	}
}

func date(year int, m time.Month, d int) time.Time {
	return time.Date(year, m, d, 0, 0, 0, 0, time.UTC)
}

func shocksLeft(w *World) int { n, _ := Shocks(w.VillageObjects, w.Assets, "moses"); return n }

// Through the autumn the shocks go one by one, evenly, and the crib gets all of the corn.
func TestTheHarvestGoesIntoTheCrib(t *testing.T) {
	w, _, row := harvestWorld(0)
	before := 20
	live(w, date(2027, 9, 1), date(2027, 12, 5), func(day time.Time) {
		now := shocksLeft(w)
		if before-now > 1 {
			t.Errorf("%s: %d shocks in one day", day.Format("Jan 2"), before-now)
		}
		before = now
		if *row.AvailableQuantity != (20-now)*24 {
			t.Errorf("%s: %d shocks stand, and the crib has %d", day.Format("Jan 2"), now, *row.AvailableQuantity)
		}
		for at, want := range map[string]int{"Sep 30": 20, "Oct 1": 20, "Oct 31": 10, "Nov 30": 0} {
			if day.Format("Jan 2") == at && now != want {
				t.Errorf("%s: %d shocks stand, want %d", at, now, want)
			}
		}
	})
	if *row.AvailableQuantity != 480 || w.VillageObjects["crib"].CurrentState != "fill4" || w.VillageObjects["corn-03"].CurrentState != "bare" {
		t.Errorf("in December the crib has %d and shows %q, the field shows %q", *row.AvailableQuantity, w.VillageObjects["crib"].CurrentState, w.VillageObjects["corn-03"].CurrentState)
	}
	// One harvest a year: nothing more until the next autumn.
	sold := 100
	row.AvailableQuantity = &sold
	live(w, date(2027, 12, 6), date(2028, 9, 30), nil)
	if *row.AvailableQuantity != 100 || shocksLeft(w) != 20 {
		t.Errorf("next September the crib has %d and %d shocks stand", *row.AvailableQuantity, shocksLeft(w))
	}
}

// Away from his post he husks nothing. Back, he catches up; and if he stays away, all of it
// goes in when December comes.
func TestTheHarvestOfAFarmerWhoIsAway(t *testing.T) {
	w, moses, row := harvestWorld(0)
	moses.InsideStructureID = "tavern"
	live(w, date(2027, 9, 1), date(2027, 10, 31), nil)
	if shocksLeft(w) != 20 || *row.AvailableQuantity != 0 {
		t.Fatalf("away: %d shocks stand, the crib has %d", shocksLeft(w), *row.AvailableQuantity)
	}
	moses.InsideStructureID = "farm"
	live(w, date(2027, 11, 1), date(2027, 11, 5), nil)
	if shocksLeft(w) != 9 {
		t.Errorf("after five days back %d shocks stand, want 9", shocksLeft(w))
	}
	delete(w.Actors, "moses") // in another village
	live(w, date(2027, 11, 6), date(2027, 12, 1), nil)
	if shocksLeft(w) != 0 || *row.AvailableQuantity != 480 {
		t.Errorf("on December 1 %d shocks stand, the crib has %d", shocksLeft(w), *row.AvailableQuantity)
	}
}

// A crib that is too full waits for room until December, and never holds more than it can.
func TestTheHarvestAndAFullCrib(t *testing.T) {
	w, _, row := harvestWorld(470)
	live(w, date(2027, 9, 1), date(2027, 11, 30), nil)
	if shocksLeft(w) != 20 || *row.AvailableQuantity != 470 {
		t.Errorf("%d shocks stand, the crib has %d", shocksLeft(w), *row.AvailableQuantity)
	}
	live(w, date(2027, 12, 1), date(2027, 12, 1), nil)
	if shocksLeft(w) != 0 || *row.AvailableQuantity != 480 {
		t.Errorf("in December %d stand, the crib has %d", shocksLeft(w), *row.AvailableQuantity)
	}
}

// A field that was stubble when the autumn began gives no corn, and stays stubble.
func TestStubbleGivesNoHarvest(t *testing.T) {
	w, _, row := harvestWorld(50)
	live(w, date(2027, 1, 5), date(2027, 1, 5), nil)
	w.Settings.VillageMonthOverride = 10 // an operator looks at the autumn in January
	live(w, date(2027, 1, 6), date(2027, 1, 20), nil)
	w.Settings.VillageMonthOverride = 0
	live(w, date(2027, 1, 21), date(2027, 1, 25), nil)
	if *row.AvailableQuantity != 50 {
		t.Errorf("the crib went from 50 to %d", *row.AvailableQuantity)
	}
}

// Without a crib nothing is husked, and the winter clears the field all the same.
func TestTheHarvestWithoutACrib(t *testing.T) {
	w, _, _ := harvestWorld(0)
	delete(w.VillageObjects, "crib")
	live(w, date(2027, 9, 1), date(2027, 12, 1), nil)
	if shocksLeft(w) != 0 || w.VillageObjects["corn-00"].CurrentState != "bare" {
		t.Errorf("%d shocks stand in December", shocksLeft(w))
	}
}
