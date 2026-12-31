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
	WoodBehind           // no winter, and two weeks or more behind with the laying in (sim.HomeWoodRules.HouseBehind)
)

// HomeWoodView is what somebody reads at home of the wood of the house.
type HomeWoodView struct {
	// AtHome: they are at home, and not at their business or beside a seller of firewood.
	AtHome bool
	Worry  WoodWorry
	// Knows: they are the one who buys for the house, and know how much there is.
	Knows bool
	// Saves: the fire goes out when the house is asleep (sim.HomeWoodRules.Saves).
	Saves bool
	// WeeksOfWood and WeeksOfWinter are the count, for the one who knows.
	WeeksOfWood, WeeksOfWinter int

	// Autumn picks the words of WoodBehind.
	Autumn bool

	// The ways out, for the one who knows, when the house is a load behind
	// (sim.HomeWoodRules.HouseBehind) and at an hour to go.
	Sellers     []RestockVendor
	ShutSellers []ShutCoatShop
	// WantedLoad is how many bundles they could have brought by the ox cart, and WantedCarried how
	// many they could carry off: no more than the house lacks, and than the purse pays for at the
	// village price. The cart's part is taken off for the load alone.
	WantedLoad, WantedCarried int
	// Armful is how many bundles somebody carries at once.
	Armful int
	// ByCart: so many come to the house by the seller's ox cart, also when it is a walk away.
	ByCart bool
	// PileID is the town's woodpile, "" when it is no way out now. Right is what the law says.
	PileID sim.VillageObjectID
	Right  sim.ShareRight

	// The seller who is here with them, "" for none, and how the buy stands
	// (copresent_buy.go). Load is what of it they can carry, and what the cart brings.
	Pay             PayAvailability
	CoPresentSeller string
	PendingOffer    bool
	SellerStock     int
	Block           copresentBuyBlock
	Load            *LoadLimitView
}

// houseLoadMost is the biggest load that a house is told to order at once.
const houseLoadMost = 20

// WorryOnly is the view without its errands, for a turn in which nothing may name another
// place to be; nil when nothing is left. Nil-safe.
func (v *HomeWoodView) WorryOnly() *HomeWoodView {
	if v == nil || v.Worry == WoodBehind || !v.AtHome {
		return nil
	}
	return &HomeWoodView{AtHome: true, Worry: v.Worry, Saves: v.Saves, Knows: v.Knows, WeeksOfWood: v.WeeksOfWood, WeeksOfWinter: v.WeeksOfWinter}
}

// buysHere reports whether the view tells them to buy from somebody who is here.
func (v *HomeWoodView) buysHere() bool {
	return v != nil && coPresentBuyActionable(v.CoPresentSeller, v.PendingOffer, v.Block) && (v.Load.byCart(v.WantedLoad) || v.Load.most(v.WantedCarried) > 0)
}

// woodWorry grades a house's wood in winter. Shared by the view and its test.
func woodWorry(rules sim.HomeWoodRules, wood int) WoodWorry {
	switch need := rules.Need(); {
	case need <= 0: // no winter, or no fire that takes wood in it
		if rules.DaysToSpring == 0 && rules.HouseBehind(wood) > 0 {
			return WoodBehind
		}
		return WoodEnough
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

// buildHomeWood returns the worry of the subject's house, or nil.
//
//   - At home and awake, in the evening. When the house is a load behind, the one who knows reads
//     it at any hour to go out, because then something can be done about it. Behind with the
//     laying in is no worry of the evening: only the one who buys reads of it, by day.
//   - At their own business, when the house is a load behind, the one who buys for it: where to
//     go. The Sawmill is shut before most keepers are up and after they shut, so in their free
//     hours alone half of the houses could never buy. They go as they go to restock.
//   - Beside somebody who sells firewood, the one who buys for the house: how to buy it.
//
// While a load that somebody of the house has paid for is on its way, nobody is told to buy more.
func buildHomeWood(snap *sim.Snapshot, actorID sim.ActorID, a *sim.ActorSnapshot, atOwnBusiness bool) *HomeWoodView {
	if snap == nil || a == nil || !snap.HomeWood.On || snap.LocalMinuteOfDay == nil ||
		(a.Kind != sim.KindNPCStateful && a.Kind != sim.KindNPCShared) || a.State == sim.StateSleeping ||
		a.HomeStructureID == "" || actorMidSourceActivity(a) {
		return nil
	}
	home := snap.VillageObjects[sim.VillageObjectID(a.HomeStructureID)]
	house := sim.HouseOf(snap.VillageObjects, a.HomeStructureID, snap.Household())
	if home == nil || home.HomeWood == nil || !house.Home {
		return nil
	}
	rules, wood, minute := snap.HomeWood.For(house), *home.HomeWood, *snap.LocalMinuteOfDay
	month, _ := snap.VillageMonthDay()
	loads := sim.LoadsOfSnapshot(snap)
	paidFor, behind := loadComing(snap, loads, a.HomeStructureID), rules.HouseBehind(wood) > 0
	v := &HomeWoodView{
		AtHome: a.InsideStructureID == a.HomeStructureID, Worry: woodWorry(rules, wood), Saves: wood > 0 && rules.Saves(wood),
		Knows: buysForTheHouse(snap, actorID, a.HomeStructureID), Autumn: sim.SeasonOf(month) == sim.SeasonAutumn,
	}
	if v.Knows && !paidFor && laysWoodAtHome(a) && behind && v.Worry != WoodEnough && !hasRedNeed(a, snap) {
		v.WantedLoad, v.WantedCarried = bundlesInPurse(snap, a, v.Worry == WoodBehind)
		v.WantedLoad = min(rules.Lacks(wood), houseLoadMost, v.WantedLoad)
		v.WantedCarried = min(rules.Lacks(wood), v.WantedCarried)
		if name, id := coPresentSellerForItem(snap, actorID, a, sim.FirewoodItemKind); id != "" && v.WantedCarried > 0 {
			v.CoPresentSeller, v.Load = name, buildLoadLimit(loads, actorID, id, sim.FirewoodItemKind)
			if v.PendingOffer = hasPendingOfferTo(snap, actorID, id, sim.FirewoodItemKind); !v.PendingOffer {
				v.SellerStock, v.Block = classifyCoPresentBuy(snap, actorID, a, id, sim.FirewoodItemKind)
			}
		}
	}
	evening := v.Worry != WoodBehind && (minute >= eveningAtHomeMinute || snap.Phase == sim.PhaseNight && minute >= 12*60)
	// Somebody who hires out by the day has daylight for hours and no post to be at.
	free := v.AtHome && (a.ScheduleStartMin == nil || !subjectOnShift(snap, a))
	canGo := v.Knows && behind && v.Worry != WoodEnough && minute >= 6*60 && minute < 21*60 && (free || atOwnBusiness)
	if v.CoPresentSeller == "" && (v.Worry == WoodEnough || !canGo && !(v.AtHome && evening)) {
		return nil
	}
	if v.Knows && rules.Need() > 0 {
		week := 7 * rules.DayNeed
		v.WeeksOfWood, v.WeeksOfWinter = (wood+week/2)/week, (rules.DaysToSpring+3)/7
	}
	if canGo && v.CoPresentSeller == "" {
		if v.WantedCarried > 0 {
			all, _ := findItemVendors(snap, actorID, a, sim.FirewoodItemKind)
			v.Sellers, v.ShutSellers = openSellers(snap, a, all)
			v.ByCart = slices.ContainsFunc(v.Sellers, func(vd RestockVendor) bool {
				l := buildLoadLimit(loads, actorID, vd.VendorID, sim.FirewoodItemKind)
				if l != nil {
					v.Armful = l.Armful
				}
				return l.byCart(v.WantedLoad)
			})
		}
		if pile := townPileOf(snap); pile != nil && rules.AWeekOrLess(wood) {
			v.PileID, v.Right = pile.ID, sim.ShareOf(snap.Environment.TownShare, rules, home, house, snap.PublishedAt)
		}
		if v.Worry == WoodBehind && len(v.Sellers) == 0 && len(v.ShutSellers) == 0 && v.PileID == "" {
			return nil // nothing to be done about it today
		}
		if !v.AtHome && len(v.Sellers) == 0 && v.PileID == "" {
			return nil // nor now: at work it is an errand, and the worry is for the evening
		}
	}
	return v
}

// loadComing reports whether the ox cart is still to bring firewood to this house, whoever of it
// has paid: once he has, another may have the most coin.
func loadComing(snap *sim.Snapshot, loads sim.Loads, home sim.StructureID) bool {
	for id, m := range snap.Actors {
		if m == nil || m.HomeStructureID != home || loads.OnOrder(id, sim.FirewoodItemKind) == 0 {
			continue
		}
		if place, _ := loads.Place(id, sim.FirewoodItemKind); place == home {
			return true
		}
	}
	return false
}

// bundlesInPurse is how many bundles the subject's coins pay for at the village price: brought
// by the ox cart, with its part taken off, and carried home. Laying in is no emergency: that
// takes half of the purse at the most, and the rest is for bread.
func bundlesInPurse(snap *sim.Snapshot, a *sim.ActorSnapshot, layingIn bool) (load, carried int) {
	unit := catalogBulkRate(snap, sim.FirewoodItemKind)
	if vp, live := liveVillagePrice(snap, sim.FirewoodItemKind); live {
		unit = vp.Unit
	}
	coins, unit := a.SpendableCoins(sim.CoinForGoods), max(unit, 1)
	if layingIn {
		coins /= 2
	}
	return max(coins-sim.CartLoadFee, 0) / unit, max(coins, 0) / unit
}

// eveningAtHomeMinute is when a family sits at home of an evening.
const eveningAtHomeMinute = 17 * 60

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
	case v.Worry == WoodBehind && v.Autumn:
		b.WriteString("The nights are drawing in, and there is not firewood enough laid by to see the house to spring.")
	case v.Worry == WoodBehind:
		b.WriteString("The woodpile of the house is lower than it should be by this time of the year, if it is to last through the next winter.")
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
	if v.CoPresentSeller != "" {
		renderHouseBuy(b, v)
		return
	}
	if len(v.Sellers) > 0 {
		if v.ByCart {
			fmt.Fprintf(b, "A load of firewood, more than %d bundles, comes to your house by the ox cart; less than that you carry home yourself, and it goes on the pile by the wall:\n", v.Armful)
		} else {
			b.WriteString("Firewood that you buy and carry home goes on the pile by the wall:\n")
		}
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

// renderHouseBuy writes how to buy firewood for the house from the seller who is here, by the
// rules of every buy at hand (renderRestocking).
func renderHouseBuy(b *strings.Builder, v *HomeWoodView) {
	const label = "firewood"
	load, carried := v.WantedLoad, v.WantedCarried
	if v.SellerStock > 0 {
		load, carried = min(load, v.SellerStock), min(carried, v.SellerStock)
	}
	most := v.Load.most(carried)
	switch {
	case v.PendingOffer:
		renderCoPresentBuyPending(b, v.CoPresentSeller, label)
	case v.Block.holdsOff():
		renderCoPresentBuySoften(b, v.CoPresentSeller, label, v.Block)
	case v.Pay == PayAvailable && v.Block == copresentBuyToOrder && v.Load.byCart(load):
		renderCoPresentLoadToOrder(b, v.CoPresentSeller, label, sim.FirewoodItemKind, v.Load, load)
	case v.Pay == PayAvailable && v.Load.byCart(load):
		renderCoPresentBuyLoad(b, v.CoPresentSeller, label, sim.FirewoodItemKind, v.Load, load)
	case most <= 0:
		renderArmsFull(b, v.CoPresentSeller, label)
	case v.Block == copresentBuyToOrder:
		if v.Pay == PayAvailable && v.Load != nil {
			fmt.Fprintf(b, "Order no more than %d at a time, for more cannot be carried. ", most)
		}
		renderCoPresentBuyToOrder(b, v.CoPresentSeller, label, sim.FirewoodItemKind, v.Pay)
	default:
		renderCoPresentBuy(b, v.CoPresentSeller, label, sim.FirewoodItemKind, most, v.Pay)
	}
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
