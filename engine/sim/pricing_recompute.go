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
//   - Demand — units that reached the LAST buyer, each counted once. A sale to
//     a buyer who holds the good on a RESALE line is passed over: it is counted
//     again when he sells it on. A resale line is a `buy` line of a stockholder
//     (the distributor, who buys only to sell), or a `buy` line for a good the
//     buyer neither makes anything from nor only uses — the larder / resale line
//     of MakingsLineOf (means_to_pay.go, LLM-720), the same split the barter
//     makings claim and the wares cue read. So Malcolm → Josiah → Ezekiel iron
//     counts once, at Ezekiel (iron goes into his whetstones), and Lewis
//     Walker's whetstones count at Lewis (he only uses them).
//   - Unmet demand — orders that expired undelivered and offers refused for
//     lack of stock (market_log.go), plus the standing input shortages the
//     shortage peddler reads (WorldEnvironment.InputShortages, re-checked
//     against inputShortagesNow), each weighted by
//     pricing_unmet_demand_weight_pct.
//   - Supply — units held for sale by residents: their produce and forage
//     lines, and their resale buy lines. Stock on a line the holder only uses
//     (Ezekiel's iron, Lewis's whetstones) is not for sale and not counted —
//     the same split as demand, so the two cannot disagree about one good.
//   - Staleness — when the good last reached a buyer.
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
	// Resales: sales passed over because the buyer holds the good for resale.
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
	// CostFloor is makings plus margin; 0 when none applies. CostFloorNote
	// says why there is none for a made good ("recipe cycle", "input without a
	// price").
	CostFloor     float64
	CostFloorNote string
	Override      string
	// Movement is the tier the prompt turns into words (market_movement.go).
	Movement MarketMovement
	// PurseLift is the coins a meal carries on top of Price, CookPurse and
	// MedianPurse the two purses behind it as they stand now (the lift itself is
	// worked out once a game-day). All zero for any other good.
	PurseLift, CookPurse, MedianPurse int
}

// PricingReportData is the /pricing payload as the world holds it.
type PricingReportData struct {
	Assist     PricingAssist
	ComputedAt time.Time
	Interval   time.Duration
	// HeldUntil is set while the sales record does not yet span the window (the
	// boot seed failed): every price is held, not moved, until then.
	HeldUntil time.Time
	Rows      []PricingRow
}

// pricingTickerState is the recompute's AfterFunc chain: the coalescing flag
// the other sweeps carry (see order_sweep.go), plus the armed timer itself, so
// a live interval change can cut short a long wait (rearmPricingTick).
type pricingTickerState struct {
	scheduled bool
	timer     *time.Timer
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
	w.pricingTick.timer = time.AfterFunc(interval, func() { fireScheduledPricingTick(w) })
}

// rearmPricingTick re-arms the chain at the current interval after a live
// change to pricing_recompute_interval_seconds, so a shortened interval takes
// effect now rather than when the old timer runs out. Stop returning false
// means the old timer has already fired and its Command is on its way; that
// Command re-arms at the new interval itself, so nothing is done here. A world
// whose chain never started (tests, tools) has no timer and is left alone.
// MUST be called from inside a Command.Fn.
func rearmPricingTick(w *World) {
	t := w.pricingTick.timer
	if t == nil || !t.Stop() {
		return
	}
	w.pricingTick.scheduled = false
	armNextPricingTick(w)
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
		HeldUntil:  marketHistoryHeldUntil(w),
		Rows:       w.pricingRows,
	}
}

// marketHistoryHeldUntil is when the sales record will span the window and the
// not-selling span again, zero when it already does. Non-zero only after a
// failed boot seed (MarkMarketLogIncomplete).
func marketHistoryHeldUntil(w *World) time.Time {
	if w.marketHistorySince.IsZero() {
		return time.Time{}
	}
	s := w.Settings.Pricing
	need := time.Duration(max(s.WindowDays, s.StaleDays, 1)) * 24 * time.Hour
	until := w.marketHistorySince.Add(need)
	if !time.Now().UTC().Before(until) {
		return time.Time{}
	}
	return until
}

// marketTally is the per-good count taken from the market record.
type marketTally struct {
	soldUnits, sales, resales int
	unmetUnits, unmetEvents   int
	lastSale                  time.Time
}

// recomputeMarketPrices is one recompute. The record is pruned in every mode,
// so it cannot grow while pricing is off. With pricing_engine_assist off nothing
// else happens: the prices stay where they were and are not logged.
func recomputeMarketPrices(w *World, now time.Time) {
	w.pruneMarketLog(now)
	s := w.Settings.Pricing
	if effectivePricingAssist(s) == PricingAssistOff {
		return
	}
	// The record does not span the window yet (the boot seed failed): reading
	// it would see goods as unsold that are not. Hold every price.
	if !w.marketHistorySince.IsZero() && now.Sub(w.marketHistorySince) < time.Duration(max(s.WindowDays, s.StaleDays, 1))*24*time.Hour {
		return
	}

	windowDays := max(s.WindowDays, 1)
	lines := marketLinesOf(w)
	tallies := tallyMarket(w, lines, now, windowDays)
	supply := sellerStock(w, lines)
	shortageUnits, shortageCount := standingShortageUnits(w, windowDays)
	interval := effectivePricingInterval(s)
	unmetWeight := float64(s.UnmetDemandWeightPct) / 100

	goods := pricedGoods(w)
	cyclic := recipeCycleGoods(w, goods)
	previous := w.Environment.MarketPrices
	next := make(map[ItemKind]MarketPrice, len(goods))
	rows := make(map[ItemKind]PricingRow, len(goods))

	// The cost floor of a made good reads its inputs' NEW prices, so inputs are
	// priced first: price() recurses into a good's inputs before the good. That
	// is what passes a cost rise down the chain in one recompute (dearer iron
	// lifts the floor of whetstones at once). A good on a recipe cycle gets no
	// cost floor at all (recipeCycleGoods): its makings would include itself,
	// and a floor of "itself plus a margin" would compound every recompute.
	median := medianPurse(w)
	today := gameDayStart(w, now)
	var price func(item ItemKind)
	price = func(item ItemKind) {
		if _, done := rows[item]; done {
			return
		}
		// Mark the row before recursing, so a cycle stops here instead of
		// recursing forever. The placeholder is overwritten below.
		rows[item] = PricingRow{}
		recipe := w.Recipes[item]
		if !cyclic[item] {
			for _, in := range recipe.Inputs {
				if _, priced := goods[in.Item]; priced {
					price(in.Item)
				}
			}
		}
		ref, _ := referencePrice(recipe)
		t := tallies[item]
		if t == nil {
			t = &marketTally{} // never sold, never asked for
		}
		prev := previous[item]
		elapsed := min(max(now.Sub(prev.UpdatedAt), 0), interval)
		// An unmet order or a standing shortage is evidence of demand only if
		// it is given weight at all; at weight 0 it is ignored entirely, for
		// the too-little-data count as well as for demand.
		dataPoints := t.sales
		if unmetWeight > 0 {
			dataPoints += t.unmetEvents + shortageCount[item]
		}
		reading := marketReading{
			Reference: ref,
			Previous:  prev.Price,
			Elapsed:   elapsed,
			DemandPerDay: (float64(t.soldUnits) +
				float64(t.unmetUnits+shortageUnits[item])*unmetWeight) / float64(windowDays),
			Supply:     supply[item],
			DataPoints: dataPoints,
			Stale:      s.StaleDays > 0 && (t.lastSale.IsZero() || now.Sub(t.lastSale) >= time.Duration(s.StaleDays)*24*time.Hour),
		}
		row := PricingRow{
			Item: item, Reference: ref, Previous: prev.Price,
			SoldUnits: t.soldUnits, Sales: t.sales, Resales: t.resales,
			UnmetUnits: t.unmetUnits, UnmetEvents: t.unmetEvents,
			ShortageUnits: shortageUnits[item], Shortages: shortageCount[item],
			DemandPerDay: reading.DemandPerDay, Supply: reading.Supply,
			SoldEver: !t.lastSale.IsZero(), Stale: reading.Stale,
		}
		switch {
		case len(recipe.Inputs) == 0:
		case cyclic[item]:
			row.CostFloorNote = "recipe cycle"
		default:
			if cf, ok := costFloor(w, recipe, next, s.CostMarginPct); ok {
				reading.CostFloor = cf
			} else {
				row.CostFloorNote = "input without a price"
			}
		}
		row.CostFloor = reading.CostFloor
		if o, ok := s.Overrides[item]; ok {
			reading.Override = &o
			row.Override = FormatPricingOverrides(map[ItemKind]PricingOverride{item: o})
		}
		if row.SoldEver {
			row.DaysSinceSale = now.Sub(t.lastSale).Hours() / 24
		}
		row.Movement = marketMovementOf(reading, t.sales+t.resales > 0, s)
		step, ok := stepMarketPrice(reading, s)
		if !ok {
			row.Rule = "off"
			rows[item] = row
			return
		}
		row.Price, row.Rule, row.Limit = step.Price, step.Rule, step.Limit
		row.Cover, row.CoverKnown = step.Cover, step.CoverKnown
		row.Floor, row.Ceiling = step.Floor, step.Ceiling
		mp := MarketPrice{Price: step.Price, Rule: step.Rule, Limit: step.Limit, UpdatedAt: now, Movement: row.Movement}
		applyPurseLift(w, &mp, &row, prev, median, today, now)
		rows[item], next[item] = row, mp
	}
	order := sortedItemKinds(goods)
	for _, item := range order {
		price(item)
	}

	// Replace, never edit: the snapshot and the checkpoint share the old map.
	w.Environment.MarketPrices = next
	w.pricingComputedAt = now
	w.pricingRows = make([]PricingRow, 0, len(rows))
	for _, item := range order {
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

// recipeCycleGoods returns the priced goods whose recipe reaches back to
// themselves through their inputs (a good made from itself, directly or by way
// of others). The live catalog has none; the check is what keeps one added
// later from compounding its own cost floor.
func recipeCycleGoods(w *World, goods map[ItemKind]struct{}) map[ItemKind]bool {
	cyclic := map[ItemKind]bool{}
	for start := range goods {
		// Depth-first walk of start's inputs; reaching start again is a cycle.
		seen := map[ItemKind]bool{}
		stack := []ItemKind{start}
		for len(stack) > 0 {
			item := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			recipe := w.Recipes[item]
			if recipe == nil {
				continue
			}
			for _, in := range recipe.Inputs {
				if in.Item == start {
					cyclic[start] = true
					break
				}
				if !seen[in.Item] {
					seen[in.Item] = true
					stack = append(stack, in.Item)
				}
			}
			if cyclic[start] {
				break
			}
		}
	}
	return cyclic
}

func sortedItemKinds(set map[ItemKind]struct{}) []ItemKind {
	out := make([]ItemKind, 0, len(set))
	for item := range set {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// marketResident is an actor whose stock counts as the village's supply: a
// resident NPC, never a player, a decorative or a visitor — the supplier notion
// villageSupplierHolds uses.
func marketResident(a *Actor) bool {
	return a != nil && !a.FromElsewhere() && a.Kind != KindPC && a.Kind != KindDecorative
}

// marketLines is, per actor, the goods he holds for sale (produce, forage and
// resale buy lines) and the goods he buys only to resell. Worked out once per
// recompute and shared by the demand and the supply count.
type marketLines struct {
	sells   map[ActorID]map[ItemKind]bool
	resells map[ActorID]map[ItemKind]bool
}

func marketLinesOf(w *World) marketLines {
	out := marketLines{sells: map[ActorID]map[ItemKind]bool{}, resells: map[ActorID]map[ItemKind]bool{}}
	for id, a := range w.Actors {
		if a == nil || a.RestockPolicy == nil {
			continue
		}
		sells, resells := map[ItemKind]bool{}, map[ItemKind]bool{}
		for _, e := range a.RestockPolicy.Restock {
			if e.Item != "" && (e.Source == RestockSourceProduce || e.Source == RestockSourceForage) {
				sells[e.Item] = true
			}
		}
		// The distributor buys only to sell; for anyone else a buy line is a
		// resale line exactly when MakingsLineOf calls it neither a recipe
		// input nor a good he only uses.
		stockholder := ActorIsDistributor(w.VillageObjects, a.WorkStructureID)
		floors := ReorderFloors(w.Recipes, a.RestockPolicy)
		for _, e := range a.RestockPolicy.BuyEntries() {
			if e.Item == "" {
				continue
			}
			if stockholder || MakingsLineOf(w.ItemKinds, floors, e.Item) == MakingsLineNone {
				resells[e.Item] = true
				sells[e.Item] = true
			}
		}
		out.sells[id], out.resells[id] = sells, resells
	}
	return out
}

// tallyMarket counts, per good, the demand and unmet demand in the window and
// the last sale on record.
func tallyMarket(w *World, lines marketLines, now time.Time, windowDays int) map[ItemKind]*marketTally {
	cutoff := now.Add(-time.Duration(windowDays) * 24 * time.Hour)
	tallies := map[ItemKind]*marketTally{}
	for _, e := range w.marketLog {
		t := tallies[e.Item]
		if t == nil {
			t = &marketTally{}
			tallies[e.Item] = t
		}
		if !e.Unmet && e.At.After(t.lastSale) {
			t.lastSale = e.At
		}
		if e.At.Before(cutoff) {
			continue
		}
		switch {
		case e.Unmet:
			t.unmetUnits += e.Units
			t.unmetEvents++
		case !e.Consumed && lines.resells[e.BuyerID][e.Item]:
			t.resales++
		default:
			t.soldUnits += e.Units
			t.sales++
		}
	}
	return tallies
}

// sellerStock sums, per good, the units residents hold for sale.
func sellerStock(w *World, lines marketLines) map[ItemKind]int {
	out := map[ItemKind]int{}
	for id, a := range w.Actors {
		if !marketResident(a) {
			continue
		}
		for item := range lines.sells[id] {
			if n := OwnedQty(w, a, item); n > 0 {
				out[item] += n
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
				most = max(most, in.Qty-OwnedQty(w, a, item))
			}
		}
	}
	return max(most, 1)
}

// costFloor is a made good's makings per unit, plus the margin. Each input is
// read at its new market price this recompute (next, so a pinned input reads
// its pin); an input with no market price — turned off by an override, or not
// a priced good at all — is read at its reference. ok is false when an input
// has neither: an unknown cost sets no floor rather than a guessed one.
func costFloor(w *World, recipe *ItemRecipe, next map[ItemKind]MarketPrice, marginPct int) (float64, bool) {
	var makings float64
	for _, in := range recipe.Inputs {
		if in.Qty <= 0 {
			continue
		}
		unit := next[in.Item].Price
		if unit <= 0 {
			ref, has := referencePrice(w.Recipes[in.Item])
			if !has {
				return 0, false
			}
			unit = ref
		}
		makings += float64(in.Qty) * unit
	}
	batch := max(recipe.OutputQty, 1)
	return makings / float64(batch) * (1 + float64(marginPct)/100), true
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
