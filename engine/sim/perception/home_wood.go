package perception

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// home_wood.go — LLM-1581. A family that sees its firewood running out, and the town's
// woodpile (sim/home_wood.go, sim/town_share.go).
//
//   - HomeWoodView, "## The wood at home": the worry, read at home. One of the house knows
//     the count, the one who buys for it; the others see the signs. Whether the first one
//     tells them is their own choice, so nothing here says that they have or have not.
//   - TownPileView, "## The town's woodpile": the law, read at the pile. The same view gates
//     the take_wood tool.

// WoodWorry is how far it has gone.
type WoodWorry int

const (
	WoodEnough WoodWorry = iota
	WoodShort            // it will not last to the spring
	WoodHalf             // under half of what is needed: the fire goes out at bedtime (HomeWoodRules.Saves)
	WoodWeek             // a week of it or less
	WoodBare             // none
)

// HomeWoodView is what somebody reads at home of the wood of the house.
type HomeWoodView struct {
	Worry WoodWorry
	// Knows: they are the one who buys for the house, and know how much there is.
	Knows bool
	// Saves: the fire goes out when the house is asleep (sim.HomeWoodRules.Saves).
	Saves bool
	// WeeksOfWood and WeeksOfWinter are the count, for the one who knows.
	WeeksOfWood, WeeksOfWinter int

	// The ways out, for the one who knows, from WoodHalf on and at an hour to go.
	Sellers     []RestockVendor
	ShutSellers []ShutCoatShop
	// PileID is the town's woodpile, "" when it is no way out now. Right is what the law says.
	PileID sim.VillageObjectID
	Right  sim.ShareRight
}

// woodWorry grades a house's wood in winter. Shared by the view and its test.
func woodWorry(rules sim.HomeWoodRules, wood int) WoodWorry {
	switch need := rules.Need(); {
	case need <= 0:
		return WoodEnough // no winter, or no fire that takes wood
	case wood <= 0:
		return WoodBare
	case wood >= need*9/10:
		return WoodEnough // the last tenth is less than anybody can tell
	case rules.AWeekOrLess(wood):
		return WoodWeek
	case rules.Saves(wood):
		return WoodHalf
	}
	return WoodShort
}

// buildHomeWood returns the worry of the subject's house, or nil: only at home and awake, and
// in the evening. From WoodHalf on the one who knows reads it at any hour, because by day
// something can be done about it.
func buildHomeWood(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot) *HomeWoodView {
	if snap == nil || a == nil || !snap.HomeWood.On || snap.LocalMinuteOfDay == nil ||
		(a.Kind != sim.KindNPCStateful && a.Kind != sim.KindNPCShared) || a.State == sim.StateSleeping ||
		a.HomeStructureID == "" || a.InsideStructureID != a.HomeStructureID || actorMidSourceActivity(a) {
		return nil
	}
	home := snap.VillageObjects[sim.VillageObjectID(a.HomeStructureID)]
	house := sim.HouseOf(snap.VillageObjects, a.HomeStructureID, snap.Household())
	if home == nil || home.HomeWood == nil || !house.Home {
		return nil
	}
	rules, wood, minute := snap.HomeWood.For(house), *home.HomeWood, *snap.LocalMinuteOfDay
	v := &HomeWoodView{Worry: woodWorry(rules, wood), Saves: wood > 0 && rules.Saves(wood), Knows: buysForTheHouse(snap, actorID, a.HomeStructureID)}
	evening := minute >= eveningAtHomeMinute || snap.Phase == sim.PhaseNight && minute >= 12*60
	canGo := v.Knows && v.Worry >= WoodHalf && minute >= 6*60 && minute < 21*60 && !onShiftNow(snap, a, minute)
	if v.Worry == WoodEnough || !evening && !canGo {
		return nil
	}
	if v.Knows {
		week := 7 * rules.DayNeed
		v.WeeksOfWood, v.WeeksOfWinter = (wood+week/2)/week, (rules.DaysToSpring+3)/7
	}
	if canGo {
		if laysWoodAtHome(a) {
			all, _ := findItemVendors(snap, actorID, a, sim.FirewoodItemKind)
			v.Sellers, v.ShutSellers = openSellers(snap, a, all)
		}
		if pile := townPileOf(snap); pile != nil && v.Worry >= WoodWeek {
			v.PileID, v.Right = pile.ID, sim.ShareOf(snap.Environment.TownShare, rules, home, house, snap.PublishedAt)
		}
	}
	return v
}

// eveningAtHomeMinute is when a family sits at home of an evening.
const eveningAtHomeMinute = 17 * 60

// onShiftNow reports whether the subject is inside their hours: then they have a post to be at.
func onShiftNow(snap *sim.Snapshot, a *sim.ActorSnapshot, minute int) bool {
	if a.ScheduleStartMin == nil || a.ScheduleEndMin == nil {
		return false
	}
	start, end := *a.ScheduleStartMin, *a.ScheduleEndMin
	if start <= end {
		return minute >= start && minute < end
	}
	return minute >= start || minute < end
}

// laysWoodAtHome reports whether firewood that somebody carries home goes on the pile there
// (sim.layPackWood): not that of somebody who keeps it for a trade or a furnace.
func laysWoodAtHome(a *sim.ActorSnapshot) bool { return !a.RestockPolicy.Manages(sim.FirewoodItemKind) }

// buysForTheHouse reports whether the subject is the one of the house who buys its wood and
// knows how much there is: of those who have turns of their own the one with the most coin,
// first among those whose firewood goes on the pile; the lower id when two have as much. So a
// house buys once.
func buysForTheHouse(snap *sim.Snapshot, actorID sim.ActorID, home sim.StructureID) bool {
	var best sim.ActorID
	most, lays := -1, false
	for id, m := range snap.Actors {
		if m == nil || m.HomeStructureID != home || m.Kind != sim.KindNPCStateful && m.Kind != sim.KindNPCShared {
			continue
		}
		l := laysWoodAtHome(m)
		if best == "" || l && !lays || l == lays && (m.Coins > most || m.Coins == most && id < best) {
			best, most, lays = id, m.Coins, l
		}
	}
	return best == actorID
}

// townPileOf is the woodpile that shows what the town has, nil without one.
func townPileOf(snap *sim.Snapshot) *sim.VillageObject {
	var pile *sim.VillageObject
	for _, obj := range snap.VillageObjects {
		if obj != nil && obj.HasTag(sim.TagTownWood) && (pile == nil || obj.ID < pile.ID) {
			pile = obj
		}
	}
	return pile
}

// renderHomeWood writes "## The wood at home". The engine tells no one what to do: it names
// the wood, the winter and the ways out.
func renderHomeWood(b *strings.Builder, v *HomeWoodView) {
	if v == nil {
		return
	}
	b.WriteString("## The wood at home\n")
	switch {
	case v.Worry == WoodBare:
		b.WriteString("There is no firewood in the house. The hearth is black and smells of old ash.")
	case v.Worry == WoodWeek && v.Knows:
		fmt.Fprintf(b, "You have counted the bundles by the wall again. There is a week of fire left at the most, and %s of winter.", weeksOf(v.WeeksOfWinter))
	case v.Worry == WoodWeek:
		b.WriteString("The woodpile is so low that you can count the bundles from the door.")
	case v.Knows:
		fmt.Fprintf(b, "You have counted the bundles by the wall again. There are perhaps %s of fire, and %s of winter.", weeksOf(v.WeeksOfWood), weeksOf(v.WeeksOfWinter))
	default:
		b.WriteString("The woodpile by the wall is lower than it should be with so much of the winter left.")
	}
	if v.Saves {
		b.WriteString(" The fire is let die at bedtime now, to make the wood last.")
	}
	b.WriteString("\n")
	if len(v.Sellers) > 0 {
		b.WriteString("Firewood that you buy and carry home goes on the pile by the wall:\n")
		renderWalkToVendors(b, v.Sellers)
	}
	for _, shop := range v.ShutSellers {
		if len(v.Sellers) == 0 && shop.Hours != "" {
			fmt.Fprintf(b, "%s sells firewood, but stays shut %s.\n", capitalizeFirst(sim.WithDefiniteArticle(sanitizeInline(shop.StructureLabel))), shop.Hours)
		}
	}
	if v.PileID == "" {
		return
	}
	fmt.Fprintf(b, "The town keeps a woodpile by the Meeting House (destination: %s) for houses in want: one load a week. ", v.PileID)
	b.WriteString(shareAtHome(v.Right) + "\n")
}

// shareAtHome is the law as it stands for the subject's house, said at home.
func shareAtHome(right sim.ShareRight) string {
	switch right {
	case sim.ShareYes:
		return "Your house may have its load now."
	case sim.ShareHadLoad:
		return "Your house has had its load this week."
	case sim.ShareHasCoin:
		return "It is for those with less coin than there is in your house."
	case sim.ShareSellsWood:
		return "It is not for a house that deals in firewood."
	case sim.ShareGone:
		return "What was set aside there is gone."
	}
	return "Your house is not so short of wood that it may have one."
}

// weeksOf says a number of weeks: "a week", "three weeks"; "less than a week" for none.
func weeksOf(n int) string {
	switch {
	case n <= 0:
		return "less than a week"
	case n == 1:
		return "a week"
	}
	return countWord(n) + " weeks"
}

// TownPileView is the law, read at the pile by somebody whose house looks for wood.
type TownPileView struct {
	Bundles   int // how many a load is now; 0: the pile is bare
	Right     sim.ShareRight
	Constable string // the constable who sees the pile from where he is, "" for none
}

// OffersWood reports whether take_wood does anything here, which is when it is offered.
func (v *TownPileView) OffersWood() bool { return v != nil && v.Bundles > 0 }

// buildTownPile returns the view of the town's pile, or nil: only for somebody who stands at
// it and whose house looks for wood, the conditions of sim.TakeTownWood.
func buildTownPile(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot) *TownPileView {
	if snap == nil || a == nil || !snap.HomeWood.On || (a.Kind != sim.KindNPCStateful && a.Kind != sim.KindNPCShared) || actorMidSourceActivity(a) {
		return nil
	}
	pile := townPileOf(snap)
	if !sim.AtTownPile(pile, snap.Assets, a.InsideStructureID, a.Pos) {
		return nil
	}
	home := snap.VillageObjects[sim.VillageObjectID(a.HomeStructureID)]
	house := sim.HouseOf(snap.VillageObjects, a.HomeStructureID, snap.Household())
	if !house.Home || home == nil || home.HomeWood == nil || !snap.HomeWood.For(house).InWant(*home.HomeWood) {
		return nil
	}
	town := snap.Environment.TownShare
	v := &TownPileView{Right: sim.ShareOf(town, snap.HomeWood, home, house, snap.PublishedAt)}
	if v.Right == sim.ShareYes {
		v.Bundles = min(snap.HomeWood.ShareLoad, town.SetAside)
	} else {
		v.Bundles = min(snap.HomeWood.ShareLoad, town.SetAside+snap.Environment.TownWood)
	}
	var ids []sim.ActorID
	for id, c := range snap.Actors {
		if c != nil && id != actorID && isConstableSnapshot(c) && sim.ConstableSees(pile, c.Pos, c.State == sim.StateSleeping) {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		v.Constable = snap.Actors[slices.Min(ids)].DisplayName
	}
	return v
}

// renderTownPile writes "## The town's woodpile". It says plainly what is the house's by right
// and what is not, so that nobody takes too much by mistake.
func renderTownPile(b *strings.Builder, v *TownPileView) {
	if v == nil {
		return
	}
	b.WriteString("## The town's woodpile\n")
	if v.Bundles <= 0 {
		b.WriteString("The town's woodpile is bare.\n")
		return
	}
	b.WriteString("Firewood of the town's is stacked here for houses in want: one load a week for a house with little wood and little coin. ")
	load := fmt.Sprintf("%d bundles", v.Bundles)
	if v.Bundles == 1 {
		load = "1 bundle"
	}
	if v.Right == sim.ShareYes {
		fmt.Fprintf(b, "Your house may have its load now: take_wood carries %s home.\n", load)
		return
	}
	switch v.Right {
	case sim.ShareHadLoad:
		b.WriteString("Your house has had its load this week.")
	case sim.ShareHasCoin:
		b.WriteString("There is coin enough in your house to buy, so none of it is yours by right.")
	case sim.ShareSellsWood:
		b.WriteString("Your house deals in firewood, so none of it is yours by right.")
	case sim.ShareGone:
		b.WriteString("What was set aside for them is gone, and what lies here is for the fire in the Meeting House.")
	default:
		b.WriteString("Your house still has wood for more than a week, so none of it is yours by right yet.")
	}
	fmt.Fprintf(b, " Nothing holds you back from it: take_wood would carry %s home, and that would be taking what belongs to others. ", load)
	if v.Constable != "" {
		fmt.Fprintf(b, "%s can see you from where he is.\n", sanitizeInline(v.Constable))
	} else {
		b.WriteString("The constable is not here to see it.\n")
	}
}
