package sim

import (
	"slices"
	"time"
)

// town_lays_in.go — LLM-1581, step 3. What the town buys at the yard for others than the fire in
// the Meeting House (town_wood.go), when the ox cart loads for its round:
//
//	the houses where nobody has turns of their own ──▶ to their door, at any time of the year,
//	                                                   when they are a load behind
//	the houses in want (town_share.go)             ──▶ on the town's pile, from April to
//	                                                   November: half a winter for each poor house
//
// So the pile follows how many poor houses there are, and nobody sets a number. The town goes
// last at the yard and leaves some wood and some coin: the smith's furnace and the keepers' fires
// buy there too.

const (
	// townLaysInMost is the most that it buys for them at one loading.
	townLaysInMost = 20
	// townLeavesAtYard is how many bundles it leaves there for those who buy for themselves.
	townLeavesAtYard = 12
	// townKeepsCoins is what stays in the chest, on top of the reserve for the town's repairs.
	townKeepsCoins = 250
	// houseLoadLeast is how far behind a house is, in bundles, before a load is brought to it or
	// its people read of it: two weeks of laying in, and more than anybody carries.
	houseLoadLeast = 10
)

// HouseBehind is how many whole bundles a house with so much wood lacks to what it should have
// by today, 0 when that is less than is worth a load. A house that is all but out of wood in a
// season with fires is behind whatever it lacks.
func (r HomeWoodRules) HouseBehind(wood int) int {
	lacks := r.Lacks(wood)
	if lacks >= houseLoadLeast || r.AWeekOrLess(wood) {
		return lacks
	}
	return 0
}

// Lacks is how many bundles would bring a house to what it should have by today, the last one
// begun counted whole.
func (r HomeWoodRules) Lacks(wood int) int {
	if !r.On || wood >= r.Line {
		return 0
	}
	return (r.Line - wood + r.Bundle - 1) / r.Bundle
}

// townLaysIn is what the town buys for the houses with up to most bundles; share is for its pile.
func townLaysIn(w *World, rules HomeWoodRules, most int, now time.Time) (houses map[StructureID]int, share int) {
	if !rules.On || most <= 0 {
		return nil, 0
	}
	month, day := VillageMonthDay(w, now)
	ahead := homeWoodByNow(&w.Settings, month, day) / 2 // of a poor house, that it can have from the town
	wanted := 0
	for _, id := range villagerHomes(w) {
		home := w.VillageObjects[VillageObjectID(id)]
		h := HouseOf(w.VillageObjects, id, w.household())
		if home.HomeWood == nil {
			continue
		}
		if h.Thinks {
			if h.Coins < rules.SharePurse && !h.SellsWood {
				wanted += ahead / rules.Bundle
			}
			continue
		}
		n := min(rules.HouseBehind(*home.HomeWood+houseWoodOnCarts(w, id)*rules.Bundle), rules.ShareLoad, most)
		if n > 0 {
			if houses == nil {
				houses = map[StructureID]int{}
			}
			houses[id] = n
			most -= n
		}
	}
	if rules.DaysToSpring == 0 && townPile(w) != nil {
		share = max(min(wanted-w.Environment.TownShare.SetAside-shareWoodOnCarts(w), most), 0)
	}
	return houses, share
}

func houseWoodOnCarts(w *World, home StructureID) int {
	n := 0
	for _, c := range w.Environment.Carts {
		n += c.HouseWood[home]
	}
	return n
}

func shareWoodOnCarts(w *World) int {
	n := 0
	for _, c := range w.Environment.Carts {
		n += c.ShareWood
	}
	return n
}

// TownsWood is all the wood on the cart that the town has paid for.
func (c *Cart) TownsWood() int {
	n := c.TownWood + c.ShareWood
	for _, bundles := range c.HouseWood {
		n += bundles
	}
	return n
}

// townStops lists where the town's wood on the cart goes: the Meeting House, for its fire and
// for the pile beside it, and the houses, by id.
func townStops(w *World, c *Cart) []VillageObjectID {
	var out []VillageObjectID
	if hearth := townHearth(w); hearth != nil && c.TownWood+c.ShareWood > 0 {
		out = append(out, hearth.ID)
	}
	for home, n := range c.HouseWood {
		if at := VillageObjectID(home); n > 0 && w.VillageObjects[at] != nil {
			out = append(out, at)
		}
	}
	slices.Sort(out)
	return out
}

// bringTownsWood sets down what of the town's is for this place, and returns how much it was.
// The cart is a copy that the caller puts in place of the old one.
func bringTownsWood(w *World, c *Cart, place VillageObjectID, now time.Time) int {
	n := 0
	if hearth := townHearth(w); hearth != nil && hearth.ID == place {
		n = c.TownWood + c.ShareWood
		w.Environment.TownShare.SetAside += c.ShareWood
		addTownWood(w, c.TownWood) // draws the pile, for both
		c.TownWood, c.ShareWood = 0, 0
	}
	if bundles := c.HouseWood[StructureID(place)]; bundles > 0 {
		n += bundles
		left := map[StructureID]int{} // replaced whole, as all of a cart is
		for home, other := range c.HouseWood {
			if home != StructureID(place) {
				left[home] = other
			}
		}
		c.HouseWood = left
		addHomeWood(w, place, bundles, now)
	}
	return n
}

// addHomeWood puts bundles on the pile of a house.
func addHomeWood(w *World, house VillageObjectID, bundles int, now time.Time) {
	home := w.VillageObjects[house]
	if home == nil || bundles <= 0 {
		return
	}
	rules := homeWoodRules(w, now)
	tellHomeFire(w, home, rules, now) // as it was, so that the clients hear of the change
	wood := bundles * max(w.Settings.HomeWoodMinutesPerBundle, 1) * 100
	if home.HomeWood != nil {
		wood += *home.HomeWood
	}
	home.HomeWood = &wood
	tellHomeFire(w, home, rules, now)
}

// takeOffTownsWood gives the town's wood of a cart that leaves the village to the town: to the
// pile, that for the houses too, which has no other place to be.
func takeOffTownsWood(w *World, c *Cart) {
	w.Environment.TownShare.SetAside += c.TownsWood() - c.TownWood
	addTownWood(w, c.TownWood)
}
