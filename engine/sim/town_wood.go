package sim

import (
	"fmt"
	"log"
	"maps"
	"math"
	"time"
)

// town_wood.go — LLM-1580. The firewood that the town buys for the fire in the Meeting House.
//
//	the pile is low, in winter ──▶ when the ox cart loads for its round (cart_round.go),
//	                               the town buys at the yard: wood off the sawyer's stock,
//	                               coins out of the town chest, both in this one command
//	on the cart                ──▶ Cart.TownWood, the town's already
//	at the Meeting House       ──▶ WorldEnvironment.TownWood, the pile by the door
//	the constable feeds it     ──▶ stoke.go, off the pile
//
// It is not an Order: the buyer of one is a person, who gets the goods into their pack and
// the coins back when it lapses. Here nothing waits, so nothing can lapse.
//
// The wood is in nobody's pack, so nobody can sell it.

// TagTownWood marks the woodpile that shows what the town has (refreshObjectStockState).
const TagTownWood = "town-wood"

const (
	// DefaultTownWoodLow is how many bundles are left, or fewer, when the town buys more.
	DefaultTownWoodLow = 8
	// DefaultTownWoodFull is up to how many it buys. 0: it buys none.
	DefaultTownWoodFull = 20
	// townWoodLeast is the smallest purchase that the cart goes out for. On a round that it
	// makes anyway it brings less, too.
	townWoodLeast = 4
	// townHearthWakes is how soon the constable is woken again for the same low fire.
	townHearthWakes = 30 * time.Minute
)

// townHearth is the hearth that the town keeps: the Meeting House, when it has a fireplace
// and belongs to nobody. nil when there is none. Buying, delivery, the pile's look and the
// fire all ask here, and perception reads the answer (Snapshot.TownHearth).
func townHearth(w *World) *VillageObject {
	at, ok := courtMeetingHouse(w)
	if !ok {
		return nil
	}
	if obj := w.VillageObjects[VillageObjectID(at)]; IsHearth(obj) && obj.OwnerActorID == "" {
		return obj
	}
	return nil
}

// townHearthID is townHearth's id, "" for none.
func townHearthID(w *World) VillageObjectID {
	if hearth := townHearth(w); hearth != nil {
		return hearth.ID
	}
	return ""
}

// townWoodOnCarts is what the town has bought and nobody has brought yet.
func townWoodOnCarts(w *World) int {
	n := 0
	for _, c := range w.Environment.Carts {
		n += c.TownWood
	}
	return n
}

// townWoodPurchase is what the town would buy now: for the fire here, for the houses in want, and
// for houses that cannot do it themselves (town_lays_in.go).
type townWoodPurchase struct {
	seller *Actor
	qty    int // all of it
	unit   int // coins for a bundle

	fire, share int
	houses      map[StructureID]int
}

// price is what the seller gets. The cart's fee comes on top.
func (p townWoodPurchase) price() int { return p.qty * p.unit }

// use is what the wood is for, in words for the yard and the record.
func (p townWoodPurchase) use(w *World) string {
	if p.qty == p.fire {
		return "the fire in " + WithDefiniteArticle(damageObjectName(w, townHearth(w)))
	}
	if p.fire == 0 {
		return "houses that cannot lay in their own"
	}
	return "the fire in " + WithDefiniteArticle(damageObjectName(w, townHearth(w))) + " and houses that cannot lay in their own"
}

// townWoodWanted is what the town buys when this cart loads now; qty is 0 for nothing. It
// changes nothing.
func townWoodWanted(w *World, c *Cart, now time.Time) townWoodPurchase {
	seller := w.Actors[c.Owner] // nil too while he is in another village
	unit := townWoodPrice(w)
	if seller == nil || townHearth(w) == nil || unit <= 0 {
		return townWoodPurchase{}
	}
	// All that he owns, on his shelf too: he may be out.
	whole := withShelf(w, seller)
	spare := SpareQty(whole.Inventory, SpokenFor(w.ItemKinds, w.Recipes, LiveBarterHolder(w, whole)), FirewoodItemKind)
	// The reserve of the chest is for the town's repairs.
	coins := w.Environment.TownChest - max(w.Settings.PublicWorksChestReserve, 0) - CartLoadFee
	p := townWoodPurchase{seller: seller, unit: unit}
	month, _ := VillageMonthDay(w, now)
	if have := w.Environment.TownWood + townWoodOnCarts(w); SeasonOf(month) == SeasonWinter && have <= w.Settings.TownWoodLow {
		p.fire = max(min(w.Settings.TownWoodFull-have, spare, coins/unit), 0)
	}
	most := min(townLaysInMost, spare-p.fire-townLeavesAtYard, (coins-townKeepsCoins)/unit-p.fire)
	p.houses, p.share = townLaysIn(w, homeWoodRules(w, now), most, now)
	p.qty = p.fire + p.share
	for _, n := range p.houses {
		p.qty += n
	}
	if p.qty == 0 {
		return townWoodPurchase{}
	}
	return p
}

// townWoodPrice is what the town pays for a bundle: the village price in whole coins,
// rounded up, or the retail price while there is none.
func townWoodPrice(w *World) int {
	if price := w.Environment.MarketPrices[FirewoodItemKind].Price; price > 0 && price < math.MaxInt32 {
		return int(math.Ceil(price))
	}
	if r := w.Recipes[FirewoodItemKind]; r != nil {
		return r.RetailPrice
	}
	return 0
}

// buyTownWood makes the purchase and puts it on laden, the cart as it will set out. The caller
// puts that in place of the cart in the same command. It returns how many bundles it is.
//
// MUST run inside a Command.Fn.
func buyTownWood(w *World, laden *Cart, driver *Actor, now time.Time) int {
	p := townWoodWanted(w, laden, now)
	if p.qty == 0 {
		return 0
	}
	drawStored(w, p.seller, FirewoodItemKind, p.qty)
	if p.seller.Inventory[FirewoodItemKind] < p.qty {
		log.Printf("sim/town_wood: %s owns %d bundles and has only %d at hand; nothing bought", p.seller.ID, p.qty, p.seller.Inventory[FirewoodItemKind])
		return 0
	}
	p.seller.takeStock(FirewoodItemKind, p.qty)
	laden.TownWood += p.fire
	laden.ShareWood += p.share
	if len(p.houses) > 0 {
		all := maps.Clone(p.houses) // replaced whole: the snapshot has the old one
		for home, n := range laden.HouseWood {
			all[home] += n
		}
		laden.HouseWood = all
	}

	goods := countGood(w.ItemKinds, FirewoodItemKind, p.qty)
	use := p.use(w)
	townPays(w, p.seller, p.price(), fmt.Sprintf("%s for %s", goods, use), map[string]any{
		"town_purchase": true, "item": string(FirewoodItemKind), "qty": p.qty, "unit_price": p.unit,
	}, now)
	townPays(w, driver, CartLoadFee, fmt.Sprintf("bringing %s for %s", goods, use), map[string]any{"town_purchase": true}, now)
	syncPublicWorksNews(w, now) // the posted bounties read the chest

	news := TownBoughtWoodChange{Goods: goods, Use: use, Coins: p.price()}
	if driver.ID != p.seller.ID {
		news.DriverName = driver.DisplayName
	}
	RecordChangeNotice(w, p.seller, news, now)
	log.Printf("sim/town_wood: the town buys %s of %s at %d each and pays %s the fee; %d coins stay in the chest", goods, p.seller.ID, p.unit, driver.ID, w.Environment.TownChest)
	return p.qty
}

// townPays hands coins of the chest to somebody and writes it down as a bounty is
// (completePublicWorksRepair). The caller has checked that the chest has them.
func townPays(w *World, to *Actor, coins int, forText string, payload map[string]any, now time.Time) {
	w.Environment.TownChest -= coins
	to.Coins += coins
	if _, err := AppendActionLogEntry(ActionLogEntry{
		ActorID:          to.ID,
		OccurredAt:       now,
		ActionType:       ActionTypeCollected,
		Text:             forText,
		HuddleID:         to.CurrentHuddleID,
		CounterpartyName: estateRateRecipientName,
		Amount:           coins,
	}).Fn(w); err != nil {
		log.Printf("sim/town_wood: action-log append failed for %q: %v", to.ID, err)
	}
	payload["payer"], payload["amount"], payload["for"], payload["chest_after"] = estateRateRecipientName, coins, forText, w.Environment.TownChest
	w.AppendActionLogDurable(DurableActionLogRow{
		ActorID:     to.ID,
		OccurredAt:  now,
		ActionType:  ActionTypeCollected,
		Payload:     payload,
		SpeakerName: actorDisplayNameOrID(to),
		HuddleID:    to.CurrentHuddleID,
		Source:      "engine",
	})
}

// addTownWood puts bundles on the pile, or takes them off it.
func addTownWood(w *World, n int) {
	w.Environment.TownWood = max(w.Environment.TownWood+n, 0)
	for _, obj := range w.VillageObjects {
		if obj != nil && obj.HasTag(TagTownWood) {
			refreshObjectStockState(w, obj)
		}
	}
}

// HearthTie is why somebody tends a hearth.
type HearthTie int

const (
	HearthNone  HearthTie = iota
	HearthOwn             // it is theirs
	HearthTown            // the town's, and they are the constable who works there
	HearthHired           // that of whoever has hired them
)

// HearthToTend is the hearth that somebody keeps in, and why: their own, then the town's,
// then their employer's (HearthToStoke). The prompt and the command both ask here, so they
// cannot name different fires. townHearth is "" where the town keeps none.
func HearthToTend(objects map[VillageObjectID]*VillageObject, ledger map[LaborID]*LaborOffer, townHearth VillageObjectID, actorID ActorID, worksAt StructureID, constable bool) (*VillageObject, HearthTie) {
	hearth, hired := HearthToStoke(objects, ledger, actorID)
	switch {
	case hearth != nil && !hired:
		return hearth, HearthOwn
	case constable && townHearth != "" && VillageObjectID(worksAt) == townHearth && IsHearth(objects[townHearth]):
		return objects[townHearth], HearthTown
	case hearth != nil:
		return hearth, HearthHired
	}
	return nil, HearthNone
}

// TownFireWanted reports whether the town's fire wants wood though nobody is cold: on a
// winter day, in the constable's hours, when what is left of it does not last to their end.
// The minute is a whole one, so a fire that goes out in the last minute counts as lasting.
func TownFireWanted(month time.Month, shiftStart, shiftEnd, minute int, left time.Duration) bool {
	return SeasonOf(month) == SeasonWinter && minuteInShiftWindow(shiftStart, shiftEnd, minute) && left+time.Minute < untilMinute(minute, shiftEnd)
}

// untilMinute is how long it is from one minute of the day to the next time it is another.
func untilMinute(from, to int) time.Duration {
	return time.Duration((to-from+24*60)%(24*60)) * time.Minute
}

// townFireBundles is how many bundles the constable puts on: enough to last to the end of
// his hours, at least one, no more than the fire may hold (maxBank) or than the pile has.
func townFireBundles(left, toShiftEnd, burn, maxBank time.Duration, pile int) int {
	if burn <= 0 {
		return min(pile, 1)
	}
	n := 1
	if short := toShiftEnd - left; short > burn {
		n = int((short + burn - 1) / burn)
	}
	if maxBank > 0 {
		n = min(n, max(int((maxBank-left)/burn), 1))
	}
	return min(n, pile)
}

// townFireBundlesNow is townFireBundles for the constable who is about to feed it.
func townFireBundlesNow(w *World, a *Actor, hearth *VillageObject, now time.Time) int {
	minute := localMinuteOfDay(w, now)
	var toEnd time.Duration // outside his hours: one bundle, against a storm
	if start, end, ok := effectiveShiftWindow(w, a); ok && minuteInShiftWindow(start, end, minute) {
		toEnd = untilMinute(minute, end)
	}
	return townFireBundles(HearthRemaining(hearth, now), toEnd,
		time.Duration(w.Settings.HearthBurnMinutesPerWood)*time.Minute, time.Duration(w.Settings.HearthMaxBankMinutes)*time.Minute, w.Environment.TownWood)
}

// wakeForTownFire wakes the constable who sits by the town's fire while it burns low and
// there is wood for it: in a storm, and all day in winter. When he comes in he has a turn
// by himself; this is for the hours in which nothing else happens to him. Called by the
// minute sweep (AdjustCold).
func wakeForTownFire(w *World, a *Actor, storm bool, now time.Time) {
	if !ActorIsConstable(a) || !isAgentNPC(a) || a.WarrantedSince != nil || a.TickInFlight || a.SourceActivity != nil ||
		w.Environment.TownWood <= 0 || now.Before(w.townHearthWokeAt.Add(townHearthWakes)) || actorAsleepAt(a, now) || atCourt(w, a) {
		return
	}
	hearth, tie := HearthToTend(w.VillageObjects, w.LaborLedger, townHearthID(w), a.ID, a.WorkStructureID, true)
	if tie != HearthTown || a.InsideStructureID != StructureID(hearth.ID) || !HearthNeedsStoking(hearth, now, w.Settings.HearthLowMinutes) {
		return
	}
	if !storm {
		month, _ := VillageMonthDay(w, now)
		start, end, ok := effectiveShiftWindow(w, a)
		if !ok || !TownFireWanted(month, start, end, localMinuteOfDay(w, now), HearthRemaining(hearth, now)) {
			return
		}
	}
	if tryStampWarrant(w, a, WarrantMeta{TriggerActorID: a.ID, Reason: HearthLowWarrantReason{HearthID: hearth.ID, Town: true}}, now) {
		w.townHearthWokeAt = now
	}
}

// TownBoughtWoodChange tells the sawyer that the town has bought of him (LLM-1580): it
// happens without a turn of his, and he may be out.
type TownBoughtWoodChange struct {
	Goods      string `json:"goods"`
	Place      string `json:"place,omitempty"` // as it was saved before Use: the place of the fire
	Use        string `json:"use,omitempty"`   // what it is for, "the fire in the Meeting House"
	Coins      int    `json:"coins"`
	DriverName string `json:"driver_name,omitempty"` // "" when he drives himself
}

func (TownBoughtWoodChange) isNoticeData()    {}
func (TownBoughtWoodChange) Kind() NoticeKind { return NoticeKindTownBoughtWood }

func (c TownBoughtWoodChange) Line() string {
	use := c.Use
	if use == "" {
		use = "the fire in " + c.Place
	}
	line := fmt.Sprintf("The town has bought %s from you for %s and paid you %s out of the town chest.", c.Goods, use, coinCount(c.Coins))
	if c.DriverName != "" {
		line += fmt.Sprintf(" %s took it with the ox cart.", c.DriverName)
	}
	return line + " That sale is settled."
}
