package sim

import (
	"log"
	"slices"
	"time"
)

// home_wood.go — LLM-1581. The firewood of the villagers' homes, laid in for the winter.
//
//	the wood of a house   ──▶ VillageObject.HomeWood, on the house and in nobody's pack, so
//	                          nobody can sell it
//	the fire burns        ──▶ the minute sweep takes from it while a villager is in, as fast
//	                          as the season says; nobody stokes, and no model is asked
//	a house that is short ──▶ lets the fire go out when everybody in it is asleep
//	no wood               ──▶ no fire, and the cold comes in (cold.go)
//	firewood in the pack  ──▶ goes on the pile when somebody of the house brings it home
//	a load to the house   ──▶ ordered at the yard, brought by the ox cart (cart_load.go)
//	the town's pile       ──▶ town_share.go, and what the town buys for it: town_lays_in.go
//
// Wood is counted in hundredths of a minute of full fire: a bundle is 720 minutes, and in
// spring a minute of fire takes a quarter of a minute's wood.
//
// All of it is off while HomeWoodEnabled is false: every home has its fire for nothing. The
// first sweep after it goes on gives each house what it would have on that day if it had laid
// in all year (seedHomeWood). So the day on which that happens does not matter, and a house
// that somebody moves into later gets the same.

const (
	// DefaultHomeWoodMinutesPerBundle: four times as long as a bundle lasts at the Inn. With it
	// the 14 homes of Salem burn about 150 bundles in a winter week, what the yard can make.
	DefaultHomeWoodMinutesPerBundle = 720
	// DefaultHomeFireHoursPerDay and DefaultHomeFireHoursEmptyDays are how long a home's fire
	// burns in a day, for what a house needs to the end of the winter: one where somebody is
	// always in, and one that stands empty while they all work (House.EmptyDays). What it burns
	// is counted and not taken from here. The counter of home_fire_meter.go on 2026-12-31: 24
	// hours, and 11 to 15.
	DefaultHomeFireHoursPerDay    = 24
	DefaultHomeFireHoursEmptyDays = 13
	// How fast the fire takes wood in each season, in percent.
	DefaultHomeFireWinterPercent = 100
	DefaultHomeFireSpringPercent = 25
	DefaultHomeFireSummerPercent = 0
	DefaultHomeFireAutumnPercent = 25
	// DefaultColdHomePerMinuteX100 is what a frost night adds in a home whose fire is out:
	// chilled after five to six hours. It stops short of red.
	DefaultColdHomePerMinuteX100 = 3
	// DefaultTownSharePurse is the coin below which a house is poor.
	DefaultTownSharePurse = 30
	// DefaultTownShareLoad is how many bundles somebody carries home from the town's pile.
	DefaultTownShareLoad = 10
)

// winterDays is December to March; stockingDays the rest of a year, April to November.
const (
	winterDays   = 31 + 31 + 28 + 31
	stockingDays = 365 - winterDays
)

// HomeWoodRules is what the wood of the homes goes by at one moment. The world makes it from
// the settings and the date (homeWoodRules) and a snapshot carries it, so the sweep and the
// prompt read the same. The zero value is "off".
//
// DayNeed and Line are for a house where somebody is always in. For makes it that of one house, and
// everything that looks at one house's wood goes through it.
type HomeWoodRules struct {
	// On: the homes burn wood.
	On bool
	// Percent is how fast a fire takes wood today; 0 when it takes none.
	Percent int
	// DayNeed is what a house burns on a day like today, in hundredths of a minute.
	DayNeed int
	// Hours is the hours of fire a day that DayNeed and Line go by, and HoursEmptyDays those of a house
	// that stands empty while they all work.
	Hours, HoursEmptyDays int
	// DaysToSpring is how many days of winter are left, today too; 0 outside the winter.
	DaysToSpring int
	// Line is what a house should have by today: what it would have if it had laid in for the
	// winter all year (homeWoodByNow), and at least two weeks of today's fire. In winter it is
	// what lasts to the spring.
	Line int
	// Bundle is the hundredths of a minute in a bundle.
	Bundle int
	// SharePurse and ShareLoad are the town's (town_share.go).
	SharePurse, ShareLoad int
}

// For returns the rules for one house. Rules that are for that house already stay as they are.
func (r HomeWoodRules) For(h House) HomeWoodRules {
	if !h.EmptyDays || r.Hours <= 0 {
		return r
	}
	r.DayNeed = r.DayNeed * r.HoursEmptyDays / r.Hours
	r.Line = r.Line * r.HoursEmptyDays / r.Hours
	r.Hours = r.HoursEmptyDays
	return r
}

// homeFireHours is how long the fire of such a house burns in a day.
func homeFireHours(s *WorldSettings, h House) int {
	if h.EmptyDays {
		return s.HomeFireHoursEmptyDays
	}
	return s.HomeFireHoursPerDay
}

// homeWoodRules reads the settings and the date.
func homeWoodRules(w *World, now time.Time) HomeWoodRules {
	s := &w.Settings
	if !s.HomeWoodEnabled {
		return HomeWoodRules{}
	}
	month, day := VillageMonthDay(w, now)
	percent := homeFirePercent(s, month)
	line := homeWoodByNow(s, s.HomeFireHoursPerDay, month, day)
	if daysToSpring(month, day) == 0 {
		line = max(line, 14*homeFireDay(s.HomeFireHoursPerDay, percent))
	}
	return HomeWoodRules{
		On:             true,
		Line:           line,
		Percent:        percent,
		DayNeed:        homeFireDay(s.HomeFireHoursPerDay, percent),
		Hours:          min(max(s.HomeFireHoursPerDay, 0), 24),
		HoursEmptyDays: min(max(s.HomeFireHoursEmptyDays, 0), 24),
		DaysToSpring:   daysToSpring(month, day),
		Bundle:         max(s.HomeWoodMinutesPerBundle, 1) * 100,
		SharePurse:     s.TownSharePurse,
		ShareLoad:      max(s.TownShareLoad, 1),
	}
}

func homeFirePercent(s *WorldSettings, month time.Month) int {
	percent := 0
	switch SeasonOf(month) {
	case SeasonWinter:
		percent = s.HomeFireWinterPercent
	case SeasonSpring:
		percent = s.HomeFireSpringPercent
	case SeasonSummer:
		percent = s.HomeFireSummerPercent
	case SeasonAutumn:
		percent = s.HomeFireAutumnPercent
	}
	return max(percent, 0)
}

// homeFireDay is what a day with so many hours of fire takes at percent.
func homeFireDay(hours, percent int) int {
	return min(max(hours, 0), 24) * 60 * percent
}

// daysToSpring counts the days to the end of March, the given one too. 0 outside the winter.
func daysToSpring(month time.Month, day int) int {
	switch month {
	case time.December:
		return max(31-day, 0) + 1 + 31 + 28 + 31
	case time.January:
		return max(31-day, 0) + 1 + 28 + 31
	case time.February:
		return max(28-day, 0) + 1 + 31 // February 29 counts as the 28th
	case time.March:
		return max(31-day, 0) + 1
	}
	return 0
}

// homeWoodByNow is what a house with so many hours of fire a day would have today if it had
// laid in for the winter all year:
// from nothing on April 1 to a whole winter on December 1, then down to nothing again.
func homeWoodByNow(s *WorldSettings, hours int, month time.Month, day int) int {
	winterDay := homeFireDay(hours, max(s.HomeFireWinterPercent, 0))
	if left := daysToSpring(month, day); left > 0 {
		return left * winterDay
	}
	// A year without a February 29; only the distance to April 1 counts.
	since := time.Date(2025, month, day, 0, 0, 0, 0, time.UTC).Sub(time.Date(2025, time.April, 1, 0, 0, 0, 0, time.UTC))
	return winterDays * winterDay * int(since.Hours()/24) / stockingDays
}

// Need is what a house burns from today to the end of the winter; 0 outside it.
func (r HomeWoodRules) Need() int { return r.DayNeed * r.DaysToSpring }

// Saves reports whether a house with so much wood lets its fire go out for the night: less
// than half of what it needs to the end of the winter.
func (r HomeWoodRules) Saves(wood int) bool { return r.DaysToSpring > 0 && wood*2 < r.Need() }

// AWeekOrLess reports whether so much wood is gone in a week.
func (r HomeWoodRules) AWeekOrLess(wood int) bool { return r.Percent > 0 && wood <= 7*r.DayNeed }

// InWant reports whether a house looks for wood: it saves, or a week is all it has.
func (r HomeWoodRules) InWant(wood int) bool { return r.Saves(wood) || r.AWeekOrLess(wood) }

// fireOut reports whether the fire of a home has no wood, or is let die for the night. A
// house that was never given any (its first sweep is still to come) has its fire.
func (r HomeWoodRules) fireOut(home *VillageObject, h House) bool {
	if r.Percent <= 0 || home == nil || home.HomeWood == nil {
		return false
	}
	return *home.HomeWood <= 0 || h.Asleep && r.For(h).Saves(*home.HomeWood)
}

// HomeFireChanged is emitted when a home's fire goes out for want of wood or to save it, and
// when it can burn again. Whether it does burn is also a matter of somebody being in, which
// the client sees for itself.
type HomeFireChanged struct {
	EventBase
	ObjectID VillageObjectID
	Out      bool
	At       time.Time
}

func (HomeFireChanged) isSimEvent() {}

// TendHomeWood returns a Command that burns elapsedMinutes of wood in every home whose fire
// burns, and sees to all that hangs on it. Driven once a minute by RunColdTicker.
func TendHomeWood(elapsedMinutes int) Command {
	return Command{
		Fn: func(w *World) (any, error) {
			tendHomeWood(w, elapsedMinutes, time.Now().UTC())
			return nil, nil
		},
	}
}

// tendHomeWood is TendHomeWood at the instant now.
func tendHomeWood(w *World, elapsedMinutes int, now time.Time) {
	rules := homeWoodRules(w, now)
	for _, id := range villagerHomes(w) {
		home := w.VillageObjects[VillageObjectID(id)]
		if rules.On {
			if home.HomeWood == nil {
				seedHomeWood(w, home, rules, now)
			}
			layPackWood(w, home, rules)
			h := HouseOf(w.VillageObjects, id, w.household())
			if h.Occupied && !rules.fireOut(home, h) {
				*home.HomeWood = max(*home.HomeWood-rules.Percent*max(elapsedMinutes, 0), 0)
			}
			if !h.Thinks && len(yardCarts(w)) == 0 {
				// Nobody there can buy or ask, and in a village without a yard's ox cart the
				// town cannot have it brought either (town_lays_in.go). So their wood is never
				// less than a house should have.
				*home.HomeWood = max(*home.HomeWood, rules.For(h).Line)
			}
		}
		tellHomeFire(w, home, rules, now)
	}
	if rules.On {
		countTownPile(w, now)
	}
}

// villagerHomes lists the buildings where villagers live, but for those over a hearth, by id.
func villagerHomes(w *World) []StructureID {
	var out []StructureID
	for m := range w.household() {
		home := w.VillageObjects[VillageObjectID(m.Home)]
		if m.Villager && home != nil && !IsHearth(home) && !slices.Contains(out, m.Home) {
			out = append(out, m.Home)
		}
	}
	slices.Sort(out)
	return out
}

// seedHomeWood gives a house its first wood: what it would have by now. A poor one has laid
// in half of that, and the other half lies on the town's pile, where it can be had; without
// such a pile it has all of it. A house in
// which nobody has turns of their own can neither buy nor ask, so it is not counted as poor.
func seedHomeWood(w *World, home *VillageObject, rules HomeWoodRules, now time.Time) {
	month, day := VillageMonthDay(w, now)
	h := HouseOf(w.VillageObjects, StructureID(home.ID), w.household())
	wood := homeWoodByNow(&w.Settings, homeFireHours(&w.Settings, h), month, day)
	if h.Thinks && h.Coins < rules.SharePurse {
		if townPile(w) != nil { // in whole bundles, so that none of it is lost
			missing := wood / 2 / rules.Bundle
			wood -= missing * rules.Bundle
			w.Environment.TownShare.SetAside += missing
		}
	}
	home.HomeWood = &wood
	log.Printf("sim/home_wood: %s begins with %d bundles (%d coins in the house); %d lie on the town's pile for the houses in want",
		structureLabel(w, StructureID(home.ID)), wood/rules.Bundle, h.Coins, w.Environment.TownShare.SetAside)
}

// layPackWood puts the firewood that somebody of the house has brought home on its pile. Not
// that of somebody who keeps firewood for a trade, a smith's for his furnace too.
func layPackWood(w *World, home *VillageObject, rules HomeWoodRules) {
	for _, a := range w.Actors {
		if !isAgentNPC(a) || a.HomeStructureID != StructureID(home.ID) || a.InsideStructureID != a.HomeStructureID ||
			a.RestockPolicy.Manages(FirewoodItemKind) {
			continue
		}
		n := a.Goods.Count(FirewoodItemKind)
		if n <= 0 {
			continue
		}
		a.Goods.Spend(FirewoodItemKind, n)
		*home.HomeWood += n * rules.Bundle
		log.Printf("sim/home_wood: %s lays %d bundles on the pile of %s", a.ID, n, structureLabel(w, StructureID(home.ID)))
	}
}

// tellHomeFire tells the clients when the fire of a home goes out or can burn again.
func tellHomeFire(w *World, home *VillageObject, rules HomeWoodRules, now time.Time) {
	out := HomeFireOut(w.VillageObjects, StructureID(home.ID), rules, w.household())
	if out == home.HomeFireOut {
		return
	}
	home.HomeFireOut = out
	w.emit(&HomeFireChanged{ObjectID: home.ID, Out: out, At: now})
}

// TagHomeWood marks a woodpile that shows the wood of the house where its owner lives. It is
// not attached to the house, because what is attached to a building stands in nobody's way.
// The minute sweep of regenObjectRefresh draws it, as every pile (yard_stock.go).
const TagHomeWood = "home-wood"

// homeOfOwner is the house where a woodpile's owner lives, nil without one.
func homeOfOwner(w *World, owner *Actor) *VillageObject {
	if owner == nil {
		return nil
	}
	return w.VillageObjects[VillageObjectID(owner.HomeStructureID)]
}

// homePileShows is what a home's pile is drawn as, in the numbers that the woodpiles' looks
// go by (3 full, 1 nearly empty, 0 bare, yard_stock.go): full with a quarter of a
// winter's wood or more, bare with none. A house without wood of its own yet, or with the rule off, is full.
func homePileShows(w *World, home *VillageObject) int {
	if home == nil || home.HomeWood == nil || !w.Settings.HomeWoodEnabled {
		return 3
	}
	h := HouseOf(w.VillageObjects, StructureID(home.ID), w.household())
	winter := winterDays * homeFireDay(homeFireHours(&w.Settings, h), max(w.Settings.HomeFireWinterPercent, 0))
	switch {
	case *home.HomeWood <= 0:
		return 0
	case *home.HomeWood*4 < winter:
		return 1
	}
	return 3
}
