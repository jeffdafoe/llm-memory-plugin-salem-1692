package sim

import (
	"math"
	"time"
)

// speed_input_workload.go — LLM-1673. Whether a maker spends a speed input (LLM-511:
// the bar of iron that halves a shovel's forge time) on a batch.
//
// A speed input buys time and nothing else: the batch yields the same goods without
// it. Time is worth the price of a bar only to a maker who has other work for it. The
// smith used to spend a held bar on every shovel, busy or idle: 12 shovels in the six
// days to 2026-12-30, 12 bars, beside about 10 idle hours at the forge, and then no bar
// was left for the whetstones that cannot be made without one.
//
// So a held speed input goes into a batch in two cases:
//
//   - A buyer waits: paid orders for the good ask for more than is on hand. The ready
//     times quoted to buyers (perception/ready_time.go) count on the held bars, so an
//     order always gets them.
//   - The maker is behind: some good of his that sells has less than a day's custom free
//     on the shelf, so the time saved has a use. He then keeps back what his other goods
//     need of the item as a REQUIRED input.
//
// Shelves that hold a day of everything that sells are the sign of time to spare. Two
// other readings were tried on a forward run of the forge (the test runs it still):
//
//   - Room under the cap. A shelf of 20 nails that sell 9 a day is hardly ever full, so
//     he would always read as busy.
//   - Whether a day's work fits his day. It let him work slowly with the nails nearly
//     gone, and the nails he then could not sell cost as much as the bars he saved.
//
// Nor may an empty shelf hide the custom. A good that has run out sells nothing, and a
// plain count of the past week then reads as "nobody wants it". So the rate is taken over
// the days in which it DID sell (dailySales).
//
// Pure over its fields, which the world and the snapshot both have, so the batch and the
// prompt that speaks of it cannot disagree.

// speedInputSalesWindow is how far back sales count, and speedInputMinSpan the least
// stretch they are averaged over, so that two sales in an hour are not a rush. A good whose
// price-book ring is full of sales in the window has others that fell out of it, so its
// stretch is the real one, a day at least.
const (
	speedInputSalesWindow = 28 * 24 * time.Hour
	speedInputMinSpan     = 7 * 24 * time.Hour
	speedInputFullRing    = 24 * time.Hour
)

// SpeedInputWorkload is what the decision reads.
type SpeedInputWorkload struct {
	// ByWorkload is the speed_inputs_by_workload setting. Off, a held speed input goes
	// into every batch.
	ByWorkload bool

	SellerID  ActorID
	Policy    *RestockPolicy
	Inventory map[ItemKind]int
	Recipes   map[ItemKind]*ItemRecipe
	Orders    map[OrderID]*Order
	PriceBook map[PriceBookKey]*RingBuffer[PriceObservation]
	Now       time.Time
}

// SpeedInputWorkload reads the workload off a published snapshot. actor is the maker's
// own row in it.
func (s *Snapshot) SpeedInputWorkload(id ActorID, actor *ActorSnapshot) SpeedInputWorkload {
	if s == nil || actor == nil {
		return SpeedInputWorkload{}
	}
	return SpeedInputWorkload{
		ByWorkload: s.SpeedInputsByWorkload,
		SellerID:   id,
		Policy:     actor.RestockPolicy,
		Inventory:  actor.Inventory,
		Recipes:    s.Recipes,
		Orders:     s.Orders,
		PriceBook:  s.PriceBook,
		Now:        s.PublishedAt,
	}
}

// speedInputWorkload is the same read off the live world. MUST be called from inside a
// Command.Fn.
func speedInputWorkload(w *World, a *Actor, now time.Time) SpeedInputWorkload {
	return SpeedInputWorkload{
		ByWorkload: w.Settings.SpeedInputsByWorkload,
		SellerID:   a.ID,
		Policy:     a.RestockPolicy,
		Inventory:  a.Inventory,
		Recipes:    w.Recipes,
		Orders:     w.Orders,
		PriceBook:  w.PriceBook,
		Now:        now,
	}
}

// Spends reports whether a batch of kind started now takes the speed input si out of the
// stores.
func (v SpeedInputWorkload) Spends(kind ItemKind, si SpeedInput) bool {
	if si.Qty <= 0 || si.RatePct <= 100 {
		return false // not a speedup
	}
	held := v.Inventory[si.Item]
	if held < si.Qty {
		return false
	}
	if !v.ByWorkload || v.buyerWaits(kind) {
		return true
	}
	return v.behind() && held-v.keptForOthers(si.Item) >= si.Qty
}

// Wants reports whether a batch of kind is worth hastening at all, held inputs or not:
// the reason to go and buy one.
func (v SpeedInputWorkload) Wants(kind ItemKind) bool {
	return !v.ByWorkload || v.buyerWaits(kind) || v.behind()
}

// buyerWaits reports whether paid orders ask for more of kind than is on hand.
func (v SpeedInputWorkload) buyerWaits(kind ItemKind) bool {
	return ReadyOrderQtyReserved(v.Orders, v.SellerID, kind) > max(v.Inventory[kind], 0)
}

// behind reports whether a good he makes and sells has less than a day's custom free on
// the shelf.
func (v SpeedInputWorkload) behind() bool {
	if v.Policy == nil {
		return false
	}
	for _, e := range v.Policy.ProduceEntries() {
		if CycleDurationSeconds(v.Recipes[e.Item]) > 0 && v.dayUnits(e.Item) > 0 {
			return true
		}
	}
	return false
}

// keptForOthers is how many of item he keeps back for the goods that cannot be made
// without it: enough whole batches for what a day of their custom asks for.
func (v SpeedInputWorkload) keptForOthers(item ItemKind) int {
	if v.Policy == nil {
		return 0
	}
	kept := 0.0
	for _, e := range v.Policy.ProduceEntries() {
		recipe := v.Recipes[e.Item]
		if CycleDurationSeconds(recipe) <= 0 {
			continue
		}
		for _, in := range recipe.Inputs {
			if in.Item == item && in.Qty > 0 {
				kept += math.Ceil(v.dayUnits(e.Item)/float64(recipeBatchQty(recipe))) * float64(in.Qty)
			}
		}
	}
	return int(min(kept, math.MaxInt32))
}

// dayUnits is what he would have to make of kind to meet a day of custom: all that paid
// orders ask for beyond the stock, and a day's sales less what is free on the shelf.
func (v SpeedInputWorkload) dayUnits(kind ItemKind) float64 {
	onHand := max(v.Inventory[kind], 0)
	owed := float64(max(ReadyOrderQtyReserved(v.Orders, v.SellerID, kind)-onHand, 0))
	free := float64(UnreservedStock(v.Orders, v.SellerID, kind, onHand))
	return owed + max(v.dailySales(kind)-free, 0)
}

// dailySales is how many of kind he sells a day, over the stretch from the first to the
// last of his sales in the window. Not up to now: the days since the last sale may be days
// with nothing on the shelf. When there IS stock and nobody buys, the stock covers the day
// in dayUnits.
func (v SpeedInputWorkload) dailySales(kind ItemKind) float64 {
	book := v.PriceBook[PriceBookKey{SellerID: v.SellerID, Item: kind}]
	if book == nil {
		return 0
	}
	var first, last time.Time
	units, counted := 0.0, 0
	for _, sale := range book.Snapshot() {
		if age := v.Now.Sub(sale.At); sale.Qty <= 0 || age < 0 || age > speedInputSalesWindow {
			continue
		}
		counted++
		units += float64(sale.Qty) * float64(max(sale.Consumers, 1))
		if first.IsZero() || sale.At.Before(first) {
			first = sale.At
		}
		if sale.At.After(last) {
			last = sale.At
		}
	}
	least := speedInputMinSpan
	if counted >= PriceBookRingCapacity {
		least = speedInputFullRing
	}
	return units * 24 / max(last.Sub(first), least).Hours()
}
