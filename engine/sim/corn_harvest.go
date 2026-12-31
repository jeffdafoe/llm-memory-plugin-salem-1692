package sim

import (
	"cmp"
	"log"
	"slices"
	"time"
)

// corn_harvest.go — LLM-1623. The harvest of a field that follows the year.
//
// In September the corn stands in shocks. In October and November its farmer husks one
// after the other, on the days when he is at his post, and the corn goes into his crib. The
// engine does it, not the model: a year's corn must not hang on somebody calling a tool.
// What still stands when December comes goes in at once, so the crib is filled every year,
// also if he was away.
//
// NOTHING NEW IS STORED. A shock that is husked shows the winter's stubble already, and that
// is how the engine knows it: the state of the plant and the stock of the crib are saved
// with each other in one checkpoint. So a field that is laid out in October gives none.
//
// THE REAL CALENDAR COUNTS. An operator's month (village_month_override) is for looking at a
// season. From September to December a plant with a harvest does not follow it (cornMonth),
// or a look at July would grow a husked shock again, and a look at January would lose one.
//
// WHAT DOES NOT FIT IS LOST. While the crib is too full a shock waits for room. In December
// it goes in all the same, and the log says how much was too much. Without a crib nothing is
// husked, and the winter takes the field.

// TagHarvestPrefix starts the tag of a state that holds corn: 'harvest-24' on a shock is
// twenty-four baskets.
const TagHarvestPrefix = "harvest-"

// harvestOf is what a plant of asset in state gives, 0 for one with nothing on it.
func harvestOf(asset *Asset, state string) int {
	if s := asset.FindState(state); s != nil {
		for _, tag := range s.Tags {
			if n, ok := tagNumber(tag, TagHarvestPrefix); ok && n > 0 {
				return n
			}
		}
	}
	return 0
}

// isHusked says if a plant of asset, which should show the shock target, was husked this
// autumn: it looks as it does in December already. That means something in October and
// November only. In September nobody husks, so stubble is last year's (an operator's month
// or a standing engine has kept it), and the shock is put up.
func isHusked(w *World, asset *Asset, state, target string, now time.Time) bool {
	month, _ := realMonthDay(w, now)
	s := asset.FindState(state)
	return month >= time.October && harvestOf(asset, target) > 0 && s != nil && s.HasTag(TagMonthPrefix+"12")
}

// Shocks counts, among the plants of owner, those that stand in the field with corn on them,
// and those that do so each autumn.
func Shocks(objects map[VillageObjectID]*VillageObject, assets map[AssetID]*Asset, owner ActorID) (standing, all int) {
	for _, obj := range objects {
		if obj == nil || obj.OwnerActorID != owner || assets[obj.AssetID] == nil {
			continue
		}
		asset := assets[obj.AssetID]
		if givesHarvest(asset) {
			all++
			if harvestOf(asset, obj.CurrentState) > 0 {
				standing++
			}
		}
	}
	return standing, all
}

// huskingDays are those of October and November, the last one included.
const huskingDays = 31 + 30

// mayStand is how many of all the shocks may still stand at the end of a day, so that the
// work goes on evenly and the last one is husked on November 30.
func mayStand(all int, month time.Month, day int) int {
	switch month {
	case time.September:
		return all
	case time.October:
		return (all*(huskingDays-day) + huskingDays - 1) / huskingDays
	case time.November:
		return (all*(huskingDays-31-day) + huskingDays - 1) / huskingDays
	}
	return 0
}

// realMonthDay is the date in the village without the operator's month.
func realMonthDay(w *World, at time.Time) (time.Month, int) {
	if w.Settings.Location != nil {
		at = at.In(w.Settings.Location)
	}
	return at.Month(), at.Day()
}

// cornMonth is the month that a plant of asset shows.
func cornMonth(w *World, asset *Asset, now time.Time) time.Month {
	if real, _ := realMonthDay(w, now); real >= time.September && givesHarvest(asset) {
		return real
	}
	month, _ := VillageMonthDay(w, now)
	return month
}

// givesHarvest says if any state of asset holds corn.
func givesHarvest(asset *Asset) bool {
	return slices.ContainsFunc(asset.States, func(s AssetState) bool { return harvestOf(asset, s.State) > 0 })
}

// bringInTheHarvest husks what is due, one shock for each farmer and minute, and in December
// all that still stands.
//
// MUST be called from inside a Command.Fn (reads and writes world maps, emits).
func bringInTheHarvest(w *World, now time.Time) {
	month, day := realMonthDay(w, now)
	if month < time.October {
		return
	}
	ripe := map[ActorID][]VillageObjectID{}
	for id, obj := range w.VillageObjects {
		if obj != nil && obj.OwnerActorID != "" && w.Assets[obj.AssetID] != nil && harvestOf(w.Assets[obj.AssetID], obj.CurrentState) > 0 {
			ripe[obj.OwnerActorID] = append(ripe[obj.OwnerActorID], id)
		}
	}
	inSeason := month != time.December
	for owner, shocks := range ripe {
		if cribOf(w, owner) == nil {
			continue // nowhere to put it: it stands, and turns to stubble in December
		}
		slices.Sort(shocks) // row by row
		if inSeason {
			_, all := Shocks(w.VillageObjects, w.Assets, owner)
			farmer := w.Actors[owner]
			if len(shocks) <= mayStand(all, month, day) || farmer == nil || farmer.WorkStructureID == "" || farmer.InsideStructureID != farmer.WorkStructureID {
				continue
			}
			shocks = shocks[:1]
		}
		for _, id := range shocks {
			obj := w.VillageObjects[id]
			asset := w.Assets[obj.AssetID]
			corn := harvestOf(asset, obj.CurrentState)
			husked := monthState(asset, time.December, seasonLooksNow(w, now))
			if husked == "" {
				continue // without a look for afterwards it would give corn each minute
			}
			row := cribOf(w, owner) // with two cribs the next shock can go into the other one
			room := *row.MaxQuantity - *row.AvailableQuantity
			if inSeason && room < corn {
				break // the crib is too full just now
			}
			kept := max(0, min(corn, room))
			have := *row.AvailableQuantity + kept
			row.AvailableQuantity = &have
			setVillageObjectStateInline(w, obj, husked)
			log.Printf("sim/corn: %s husked a shock of %d, %d of it did not fit, the crib has %d of %d", owner, corn, corn-kept, have, *row.MaxQuantity)
		}
	}
}

// cribOf is the corn in owner's store that shows how full it is, nil without one. With
// several it is the one with the most room. A farmer has two when he had one and is given a field
// with its crib (field_give.go).
func cribOf(w *World, owner ActorID) *ObjectRefresh {
	cribs := cribsOf(w, owner)
	if len(cribs) == 0 {
		return nil
	}
	room := func(row *ObjectRefresh) int { return *row.MaxQuantity - *row.AvailableQuantity }
	return slices.MaxFunc(cribs, func(a, b *ObjectRefresh) int { return cmp.Compare(room(a), room(b)) })
}

// cribsOf is the corn in each such store of owner, by the id of the store.
func cribsOf(w *World, owner ActorID) []*ObjectRefresh {
	var cribs []*VillageObject
	for _, obj := range w.VillageObjects {
		if obj != nil && obj.OwnerActorID == owner && w.Assets[obj.AssetID] != nil && ShowsItsStore(w.Assets[obj.AssetID]) && holdsCorn(obj) {
			cribs = append(cribs, obj)
		}
	}
	slices.SortFunc(cribs, func(a, b *VillageObject) int { return cmp.Compare(a.ID, b.ID) })
	var rows []*ObjectRefresh
	for _, crib := range cribs {
		row, _ := gatherableSupply(crib)
		rows = append(rows, row)
	}
	return rows
}

// holdsCorn says if the first stock of obj is corn, and has a size.
func holdsCorn(obj *VillageObject) bool {
	row, _ := gatherableSupply(obj)
	return row != nil && row.GatherItem == CornItem && row.AvailableQuantity != nil && row.MaxQuantity != nil
}
