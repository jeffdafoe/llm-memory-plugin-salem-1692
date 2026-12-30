package sim

import (
	"log"
	"math"
	"time"
)

// cider_trader.go — LLM-1561, the out-of-town trader of the cider mill.
//
// The village drinks a few kegs a month, less than the keeper of the mill can live on.
// So a trader comes about once a week, buys one keg from him for coin and carries it off.
// In winter, when nobody in the village has apples, he brings some and offers them once he
// has his keg.
//
// He is made of two errands the village knows already: a buyer's (LLM-455), then a
// peddler's (LLM-656). TradeErrand.Then holds the second one; followErrand puts it in the
// first one's place when that is settled. So the pages, the limits on whom he deals with,
// and the way he winds down are theirs.
//
// In the months when the orchard bears he brings no apples, also when Prudence Ward has just
// sold her last: that trade is hers.

const (
	// DefaultCiderTraderDays is the days between two visits. 0 is the off-switch.
	DefaultCiderTraderDays = 7
	// ciderTraderReserve is what he has beside the price of a keg: room to bargain, a
	// bed and a supper.
	ciderTraderReserve = 30
	// ciderTraderBatches is his load of apples, in pressings.
	ciderTraderBatches = 2
	// ciderApples is what the mill presses.
	ciderApples = ItemKind("apples")
)

// dueCiderTrader decides whether the trader comes now, and with what errand and purse. The
// keeper must be at the mill, awake, with a keg to spare; else he is tried again next tick.
// MUST be called from inside a Command.Fn.
func dueCiderTrader(w *World, now time.Time) (errand *TradeErrand, purse int, ok bool) {
	days := w.Settings.CiderTraderDays
	if days <= 0 {
		return nil, 0, false
	}
	if last := w.Environment.LastCiderTraderAt; !last.IsZero() && now.Sub(last) < time.Duration(days)*24*time.Hour {
		return nil, 0, false
	}
	price := int(math.Ceil(w.Environment.MarketPrices[CiderKeg].Price))
	if recipe := w.Recipes[CiderKeg]; price <= 0 && recipe != nil {
		price = recipe.RetailPrice // no market price: the catalog's
	}
	if price <= 0 {
		return nil, 0, false
	}
	var keeper *Actor
	for _, a := range w.Actors {
		if !shortageKeeper(w, a) || !a.RestockPolicy.ProducesOrForages(CiderKeg) || !actorTendsPost(w, a, a.WorkStructureID) {
			continue
		}
		if SpareQty(a.Inventory, SpokenFor(w.ItemKinds, w.Recipes, LiveBarterHolder(w, a)), CiderKeg) < 1 || !structureIDValid(w, VillageObjectID(a.WorkStructureID)) {
			continue
		}
		if keeper == nil || a.ID < keeper.ID {
			keeper = a
		}
	}
	if keeper == nil {
		return nil, 0, false
	}
	errand = &TradeErrand{
		Direction:    TradeDirectionBuy,
		Good:         CiderKeg,
		Counterparty: keeper.WorkStructureID,
		Keeper:       keeper.ID,
	}
	if qty := ciderTraderApples(w, keeper, now); qty > 0 {
		errand.Then = &TradeErrand{
			Direction:    TradeDirectionSell,
			Good:         ciderApples,
			Counterparty: keeper.WorkStructureID,
			Keeper:       keeper.ID,
			Peddler:      true,
			ShipmentQty:  qty,
		}
	}
	return errand, price + ciderTraderReserve, true
}

// ciderTraderApples is how many apples he brings: two pressings, or as many as the keeper has
// room for. None while the trees bear (winter_regrow_factors), while a villager has some to
// sell, or when there is no room for one pressing.
func ciderTraderApples(w *World, keeper *Actor, now time.Time) int {
	month, _ := VillageMonthDay(w, now)
	if pct, listed := w.Settings.WinterRegrowFactors[ciderApples]; SeasonOf(month) != SeasonWinter || !listed || pct > 0 {
		return 0
	}
	if villageSupplierHolds(w, ciderApples) {
		return 0
	}
	batch, room := 0, 0
	if recipe := w.Recipes[CiderKeg]; recipe != nil {
		for _, in := range recipe.Inputs {
			if in.Item == ciderApples {
				batch = in.Qty
			}
		}
	}
	for _, e := range keeper.RestockPolicy.BuyEntries() {
		if e.Item == ciderApples {
			room = e.Cap() - OwnedQty(w, keeper, ciderApples)
		}
	}
	if batch < 1 || room < batch {
		return 0
	}
	return min(room, ciderTraderBatches*batch)
}

// commitCiderTrader starts the days to his next visit. A shortage of apples that he serves
// is stamped as well, so no peddler comes with more behind him.
func commitCiderTrader(w *World, trade *TradeErrand, now time.Time) {
	w.Environment.LastCiderTraderAt = now
	if trade.Then == nil {
		return
	}
	for i := range w.Environment.InputShortages {
		if s := &w.Environment.InputShortages[i]; s.KeeperID == trade.Then.Keeper && s.Item == trade.Then.Good {
			s.LastPeddlerAt = now
		}
	}
}

// followErrand puts the errand that follows in place of a settled one. The shipment is
// what he still has of the good: the keeper may have bought some of it already. With none
// left there is nothing more to do.
func followErrand(a *Actor) {
	vs := a.VisitorState
	if vs == nil || vs.Trade == nil || !vs.Trade.Settled || vs.Trade.Then == nil {
		return
	}
	next := *vs.Trade.Then
	next.ShipmentQty = a.Inventory[next.Good]
	if next.ShipmentQty <= 0 {
		vs.Trade.Then = nil
		return
	}
	log.Printf("sim/cider_trader: %s has his %s and now offers %d %s", a.DisplayName, vs.Trade.Good, next.ShipmentQty, next.Good)
	vs.Trade = &next
}
