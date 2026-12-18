package sim

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"
)

// pricing_recompute.go — LLM-1379. Reads the village into one marketReading per
// good, applies the rules (pricing.go), stores the new prices, logs every good
// that moved, and keeps the last result for the umbilical /pricing route. Runs
// on the world goroutine, every pricing_recompute_interval_seconds.
//
// What is read, per good, over the last pricing_window_days:
//
//   - Demand — units that reached the LAST buyer, each counted once. A sale is
//     a resale, and not counted, when the buyer holds a `buy` restock line for
//     the good AND sold the good on himself within the window. Malcolm → Josiah
//     → Ezekiel iron is then counted once, at Ezekiel, while a buyer who uses
//     what he buys (Ezekiel's iron for nails, Lewis Walker's whetstones for his
//     sharpening) is the last buyer even though he too has a buy line.
//   - Unmet demand — orders that expired unfilled and offers refused for lack
//     of stock (market_log.go), plus the standing input shortages the shortage
//     peddler reads (WorldEnvironment.InputShortages, re-checked against
//     inputShortagesNow), each weighted by pricing_unmet_demand_weight_pct.
//   - Supply — units held by residents with a produce, forage or buy restock
//     line for the good: the stock that is there to be sold.
//   - Staleness — when the good last sold.
//
// Which goods are priced: every good with a recipe that carries a price (the
// reference is the middle of wholesale and retail), except services and
// shelter, which are never held as stock and so have no cover to read.

// PricingRow explains one good's price: what was read, what the rules did. The
// umbilical /pricing route reports these as they were at the last recompute.
type PricingRow struct {
	Item      ItemKind
	Reference float64
	Price     float64
	Previous  float64
	// Rule and Limit: see pricingRule* and pricingLimit* in pricing.go. Rule is
	// "off" for a good an override turned off.
	Rule  string
	Limit string
	// SoldUnits / Sales: units and sales counted as demand (last buyer only).
	SoldUnits int
	Sales     int
	// Resales: sales left out because the buyer passed the good on.
	Resales int
	// UnmetUnits / UnmetEvents: expired and refused orders in the window.
	UnmetUnits  int
	UnmetEvents int
	// ShortageUnits / Shortages: standing input shortages, in units over the
	// window.
	ShortageUnits int
	Shortages     int
	DemandPerDay  float64
	Supply        int
	Cover         float64
	CoverKnown    bool
	// DaysSinceSale is the days since the good last sold; SoldEver is false
	// when no sale is on record at all.
	DaysSinceSale float64
	SoldEver      bool
	Stale         bool
	Floor         float64
	Ceiling       float64
	CostFloor     float64
	Override      string
}

// PricingReportData is the /pricing payload as the world holds it.
type PricingReportData struct {
	Assist     PricingAssist
	ComputedAt time.Time
	Interval   time.Duration
	Rows       []PricingRow
}

// pricingTickerState is the coalescing flag of the recompute's AfterFunc chain,
// the same shape as the other sweeps (see order_sweep.go).
type pricingTickerState struct {
	scheduled bool
}

// RunPricingTicker owns the recompute's schedule. Started from cmd/engine
// beside the other sweeps; returns when ctx is cancelled. The first recompute
// runs at once, so /pricing is filled right after a boot (the move it makes is
// prorated from each good's saved UpdatedAt, so a restart does not add steps).
func RunPricingTicker(ctx context.Context, w *World) {
	_, err := w.SendContext(ctx, Command{Fn: func(w *World) (any, error) {
		recomputeMarketPrices(w, time.Now().UTC())
		armNextPricingTick(w)
		return nil, nil
	}})
	if err != nil && ctx.Err() == nil {
		log.Printf("sim/pricing: initial recompute failed: %v", err)
	}
	<-ctx.Done()
}

// armNextPricingTick schedules the next recompute at the CURRENT interval, so a
// live change to pricing_recompute_interval_seconds lands on the next cycle.
// MUST be called from inside a Command.Fn.
func armNextPricingTick(w *World) {
	if w.pricingTick.scheduled {
		return
	}
	w.pricingTick.scheduled = true
	interval := effectivePricingInterval(w.Settings.Pricing)
	w.RegisterTicker("pricing", interval)
	// time.AfterFunc runs its function on its own goroutine when the timer
	// fires; that goroutine only hands a Command to the world goroutine.
	time.AfterFunc(interval, func() { fireScheduledPricingTick(w) })
}

// fireScheduledPricingTick is the AfterFunc body. LifecycleContext makes a
// shutdown-while-armed return instead of blocking on a dead command channel.
func fireScheduledPricingTick(w *World) {
	ctx := w.LifecycleContext()
	if ctx.Err() != nil {
		return
	}
	w.beatTicker("pricing")
	_, err := w.SendContext(ctx, Command{Fn: func(w *World) (any, error) {
		w.pricingTick.scheduled = false
		recomputeMarketPrices(w, time.Now().UTC())
		armNextPricingTick(w)
		return nil, nil
	}})
	if err != nil && ctx.Err() == nil {
		log.Printf("sim/pricing: scheduled recompute failed: %v", err)
	}
}

// PricingReport returns the last recompute's rows. MUST run on the world
// goroutine (the /pricing handler calls it inside a Command).
func PricingReport(w *World) PricingReportData {
	return PricingReportData{
		Assist:     effectivePricingAssist(w.Settings.Pricing),
		ComputedAt: w.pricingComputedAt,
		Interval:   effectivePricingInterval(w.Settings.Pricing),
		Rows:       w.pricingRows,
	}
}

// marketTally is the per-good count taken from the market record.
type marketTally struct {
	soldUnits, sales, resales int
	unmetUnits, unmetEvents   int
	lastSale                  time.Time
}

// recomputeMarketPrices is one recompute. With pricing_engine_assist off it
// does nothing at all: the prices stay where they were and are not logged.
func recomputeMarketPrices(w *World, now time.Time) {
	s := w.Settings.Pricing
	if effectivePricingAssist(s) == PricingAssistOff {
		return
	}
	w.pruneMarketLog(now)

	windowDays := max(s.WindowDays, 1)
	tallies := tallyMarket(w, now, windowDays)
	supply := sellerStock(w)
	shortageUnits, shortageCount := standingShortageUnits(w, windowDays)
	interval := effectivePricingInterval(s)

	goods := pricedGoods(w)
	previous := w.Environment.MarketPrices
	next := make(map[ItemKind]MarketPrice, len(goods))
	rows := make(map[ItemKind]PricingRow, len(goods))

	// The cost floor of a made good reads its inputs' NEW prices, so inputs are
	// priced first: price() recurses into a good's inputs before the good. That
	// is what passes a cost rise down the chain in one recompute (dearer iron
	// lifts the floor of whetstones at once). inProgress breaks a recipe cycle,
	// should one ever exist: the input on the cycle is read at its old price.
	inProgress := map[ItemKind]bool{}
	var price func(item ItemKind)
	price = func(item ItemKind) {
		if _, done := rows[item]; done || inProgress[item] {
			return
		}
		inProgress[item] = true
		defer delete(inProgress, item)

		recipe := w.Recipes[item]
		for _, in := range recipe.Inputs {
			if _, priced := goods[in.Item]; priced {
				price(in.Item)
			}
		}
		ref, _ := referencePrice(recipe)
		t := tallies[item]
		if t == nil {
			t = &marketTally{} // never sold, never asked for
		}
		prev := previous[item]
		elapsed := min(max(now.Sub(prev.UpdatedAt), 0), interval)
		reading := marketReading{
			Reference: ref,
			Previous:  prev.Price,
			Elapsed:   elapsed,
			DemandPerDay: (float64(t.soldUnits) +
				float64(t.unmetUnits+shortageUnits[item])*float64(s.UnmetDemandWeightPct)/100) / float64(windowDays),
			Supply:     supply[item],
			DataPoints: t.sales + t.unmetEvents + shortageCount[item],
			Stale:      s.StaleDays > 0 && (t.lastSale.IsZero() || now.Sub(t.lastSale) >= time.Duration(s.StaleDays)*24*time.Hour),
			CostFloor:  costFloor(w, recipe, next, previous, s.CostMarginPct),
		}
		if o, ok := s.Overrides[item]; ok {
			reading.Override = &o
		}
		row := PricingRow{
			Item: item, Reference: ref, Previous: prev.Price,
			SoldUnits: t.soldUnits, Sales: t.sales, Resales: t.resales,
			UnmetUnits: t.unmetUnits, UnmetEvents: t.unmetEvents,
			ShortageUnits: shortageUnits[item], Shortages: shortageCount[item],
			DemandPerDay: reading.DemandPerDay, Supply: reading.Supply,
			SoldEver: !t.lastSale.IsZero(), Stale: reading.Stale,
			CostFloor: reading.CostFloor,
		}
		if row.SoldEver {
			row.DaysSinceSale = now.Sub(t.lastSale).Hours() / 24
		}
		if reading.Override != nil {
			row.Override = FormatPricingOverrides(map[ItemKind]PricingOverride{item: *reading.Override})
		}
		step, ok := stepMarketPrice(reading, s)
		if !ok {
			row.Rule = "off"
			rows[item] = row
			return
		}
		row.Price, row.Rule, row.Limit = step.Price, step.Rule, step.Limit
		row.Cover, row.CoverKnown = step.Cover, step.CoverKnown
		row.Floor, row.Ceiling = step.Floor, step.Ceiling
		rows[item] = row
		next[item] = MarketPrice{Price: step.Price, Rule: step.Rule, Limit: step.Limit, UpdatedAt: now}
	}
	for _, item := range sortedItemKinds(goods) {
		price(item)
	}

	// Replace, never edit: the snapshot and the checkpoint share the old map.
	w.Environment.MarketPrices = next
	w.pricingComputedAt = now
	w.pricingRows = make([]PricingRow, 0, len(rows))
	for _, item := range sortedItemKinds(goods) {
		w.pricingRows = append(w.pricingRows, rows[item])
	}
	logMarketMoves(w.pricingRows, s)
}

// pricedGoods is the set of goods the engine prices (see the file header).
func pricedGoods(w *World) map[ItemKind]struct{} {
	out := map[ItemKind]struct{}{}
	for item, recipe := range w.Recipes {
		if _, ok := referencePrice(recipe); !ok {
			continue
		}
		if def := w.ItemKinds[item]; def != nil && (def.HasCapability("service") || def.HasCapability(CapabilityShelter)) {
			continue
		}
		out[item] = struct{}{}
	}
	return out
}

func sortedItemKinds(set map[ItemKind]struct{}) []ItemKind {
	out := make([]ItemKind, 0, len(set))
	for item := range set {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// marketResident is an actor whose stock and restock lines count for the
// market: a resident NPC, never a player, a decorative or a visitor — the
// supplier notion villageSupplierHolds uses.
func marketResident(a *Actor) bool {
	return a != nil && a.VisitorState == nil && a.Kind != KindPC && a.Kind != KindDecorative
}

// tallyMarket counts, per good, the demand and unmet demand in the window and
// the last sale on record. A resale needs both halves of the test: the buyer
// holds a buy line for the good, and he sold it on within the window.
func tallyMarket(w *World, now time.Time, windowDays int) map[ItemKind]*marketTally {
	cutoff := now.Add(-time.Duration(windowDays) * 24 * time.Hour)
	type sellerKey struct {
		item  ItemKind
		actor ActorID
	}
	soldIn := map[sellerKey]bool{}
	for _, e := range w.marketLog {
		if !e.Unmet && !e.At.Before(cutoff) {
			soldIn[sellerKey{e.Item, e.SellerID}] = true
		}
	}
	tallies := map[ItemKind]*marketTally{}
	tally := func(item ItemKind) *marketTally {
		t := tallies[item]
		if t == nil {
			t = &marketTally{}
			tallies[item] = t
		}
		return t
	}
	for _, e := range w.marketLog {
		t := tally(e.Item)
		if !e.Unmet && e.At.After(t.lastSale) {
			t.lastSale = e.At
		}
		if e.At.Before(cutoff) {
			continue
		}
		if e.Unmet {
			t.unmetUnits += e.Units
			t.unmetEvents++
			continue
		}
		buyer := w.Actors[e.BuyerID]
		if buyer != nil && buyer.RestockPolicy != nil && soldIn[sellerKey{e.Item, e.BuyerID}] && hasBuyLine(buyer.RestockPolicy, e.Item) {
			t.resales++
			continue
		}
		t.soldUnits += e.Units
		t.sales++
	}
	return tallies
}

func hasBuyLine(p *RestockPolicy, item ItemKind) bool {
	for _, e := range p.BuyEntries() {
		if e.Item == item {
			return true
		}
	}
	return false
}

// sellerStock sums, per good, the units held by residents with a produce,
// forage or buy line for it.
func sellerStock(w *World) map[ItemKind]int {
	out := map[ItemKind]int{}
	for _, a := range w.Actors {
		if !marketResident(a) || a.RestockPolicy == nil {
			continue
		}
		// A good named on two lines (a produce and a buy line) is one stock.
		seen := map[ItemKind]bool{}
		for _, e := range a.RestockPolicy.Restock {
			if e.Item == "" || seen[e.Item] {
				continue
			}
			switch e.Source {
			case RestockSourceProduce, RestockSourceForage, RestockSourceBuy:
			default:
				continue
			}
			seen[e.Item] = true
			if n := a.Inventory[e.Item]; n > 0 {
				out[e.Item] += n
			}
		}
	}
	return out
}

// standingShortageUnits reads the shortage record the peddler reads. Each
// shortage still standing now (re-checked against inputShortagesNow, as
// dueShortagePeddler does) counts as the keeper's shortfall for one batch, once
// for every day it has stood within the window. Returns units and the number of
// shortages per good.
func standingShortageUnits(w *World, windowDays int) (units, count map[ItemKind]int) {
	units, count = map[ItemKind]int{}, map[ItemKind]int{}
	if len(w.Environment.InputShortages) == 0 {
		return units, count
	}
	standing := map[shortageKey]bool{}
	for _, k := range inputShortagesNow(w) {
		standing[k] = true
	}
	for _, s := range w.Environment.InputShortages {
		if !standing[shortageKey{keeper: s.KeeperID, item: s.Item}] {
			continue
		}
		days := min(max(s.Days, 1), windowDays)
		units[s.Item] += shortfall(w, w.Actors[s.KeeperID], s.Item) * days
		count[s.Item]++
	}
	return units, count
}

// shortfall is how many units of item the keeper lacks for one batch of the
// goods he makes from it — the most any one recipe of his is short — or 1 for
// a good he buys for a trade rather than a recipe (the wright's whetstone).
func shortfall(w *World, a *Actor, item ItemKind) int {
	if a == nil || a.RestockPolicy == nil {
		return 1
	}
	most := 0
	for _, e := range a.RestockPolicy.ProduceEntries() {
		recipe := w.Recipes[e.Item]
		if recipe == nil {
			continue
		}
		for _, in := range recipe.Inputs {
			if in.Item == item {
				most = max(most, in.Qty-a.Inventory[item])
			}
		}
	}
	return max(most, 1)
}

// costFloor is a made good's makings per unit at market prices, plus the
// margin. Each input is read at its new price this recompute (next), else its
// last price, else its reference. 0 when the good has no inputs, or an input
// has none of those to read — an unknown cost sets no floor rather than a
// guessed one.
func costFloor(w *World, recipe *ItemRecipe, next, previous map[ItemKind]MarketPrice, marginPct int) float64 {
	if recipe == nil || len(recipe.Inputs) == 0 {
		return 0
	}
	var makings float64
	for _, in := range recipe.Inputs {
		if in.Qty <= 0 {
			continue
		}
		p, ok := next[in.Item]
		if !ok {
			p, ok = previous[in.Item]
		}
		unit := p.Price
		if !ok || unit <= 0 {
			ref, has := referencePrice(w.Recipes[in.Item])
			if !has {
				return 0
			}
			unit = ref
		}
		makings += float64(in.Qty) * unit
	}
	batch := max(recipe.OutputQty, 1)
	return makings / float64(batch) * (1 + float64(marginPct)/100)
}

// logMarketMoves writes one line per good whose price moved, the shadow-mode
// record to compare with real sales. A move under half a hundredth of a coin is
// not a move worth a line.
func logMarketMoves(rows []PricingRow, s PricingSettings) {
	for _, r := range rows {
		if r.Rule == "off" || r.Previous <= 0 || math.Abs(r.Price-r.Previous) < 0.005 {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "sim/pricing: %s %.2f -> %.2f %s (ref %.2f", r.Item, r.Previous, r.Price, r.Rule, r.Reference)
		if r.CoverKnown {
			fmt.Fprintf(&b, "; cover %.2fd vs %dd", r.Cover, s.TargetCoverDays)
		}
		fmt.Fprintf(&b, "; demand %.2f/d, supply %d", r.DemandPerDay, r.Supply)
		if r.Limit != "" {
			fmt.Fprintf(&b, "; limit %s", r.Limit)
		}
		b.WriteString(")")
		log.Print(b.String())
	}
}
