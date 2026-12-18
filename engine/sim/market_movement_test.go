package sim

import (
	"testing"
	"time"
)

// market_movement_test.go — LLM-1379 part 2: the movement tier the prompt turns
// into words (market_movement.go), and the recompute storing it with the price.

func TestMarketMovementOf_Tiers(t *testing.T) {
	s := DefaultPricingSettings() // target cover 3 days, deadband 25%, min sales 3
	cases := []struct {
		name    string
		r       marketReading
		anySale bool
		want    MarketMovement
	}{
		// Cover 0.43 days against 3: far short — the price is rising.
		{"short cover", marketReading{DemandPerDay: 7, Supply: 3, DataPoints: 7}, true, MarketMovementSnappedUp},
		// Cover 3 days: on the target.
		{"on target", marketReading{DemandPerDay: 2, Supply: 6, DataPoints: 7}, true, MarketMovementSteady},
		// Cover 3.6 days: long, but inside the 25% deadband — the price holds.
		{"inside the deadband", marketReading{DemandPerDay: 2.5, Supply: 9, DataPoints: 7}, true, MarketMovementSteady},
		// Cover 10 days: long — the price is falling.
		{"long cover", marketReading{DemandPerDay: 1, Supply: 10, DataPoints: 7}, true, MarketMovementSlow},
		// Stock held, no sale in the stale span.
		{"stale with stock", marketReading{DemandPerDay: 1, Supply: 4, DataPoints: 7, Stale: true}, true, MarketMovementUnsold},
		// Stock held and nothing changed hands in the window at all.
		{"no sale with stock", marketReading{Supply: 4}, false, MarketMovementUnsold},
		// Stale but nothing held: nothing sits unsold.
		{"stale without stock", marketReading{Stale: true}, false, ""},
		// Too few sales to judge, stock on the shelves: slow.
		{"few sales with stock", marketReading{DemandPerDay: 0.3, Supply: 5, DataPoints: 2}, true, MarketMovementSlow},
		// Too few sales and none held: nothing to say.
		{"few sales without stock", marketReading{DemandPerDay: 0.3, DataPoints: 2}, true, ""},
		// Only resold this week (the distributor bought it): it changed hands,
		// so it is not unsold — but there is no demand at the last buyer.
		{"only resold", marketReading{Supply: 4, DataPoints: 0}, true, MarketMovementSlow},
	}
	for _, c := range cases {
		if got := marketMovementOf(c.r, c.anySale, s); got != c.want {
			t.Errorf("%s: movement %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRecompute_StoresMovementWithThePrice(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	recomputeMarketPrices(w, now)
	// Iron: 49 bars a week reach Ezekiel, 3 held for sale — snapped up.
	if got := w.Environment.MarketPrices["iron"].Movement; got != MarketMovementSnappedUp {
		t.Errorf("iron movement %q, want snapped_up", got)
	}
	if got := pricingRow(t, w, "iron").Movement; got != MarketMovementSnappedUp {
		t.Errorf("iron /pricing movement %q, want snapped_up", got)
	}

	// Nothing has ever sold; Malcolm and Josiah still hold bars.
	w = ironWorld(now)
	w.marketLog = nil
	recomputeMarketPrices(w, now)
	if got := w.Environment.MarketPrices["iron"].Movement; got != MarketMovementUnsold {
		t.Errorf("unsold iron movement %q, want unsold", got)
	}

	// A pin fixes the price, not how the good sells.
	w = ironWorld(now)
	pin := 4.0
	w.Settings.Pricing.Overrides = map[ItemKind]PricingOverride{"iron": {Pin: &pin}}
	recomputeMarketPrices(w, now)
	if mp := w.Environment.MarketPrices["iron"]; mp.Price != 4 || mp.Movement != MarketMovementSnappedUp {
		t.Errorf("pinned iron %.2f %q, want 4.00 snapped_up", mp.Price, mp.Movement)
	}
}

// TestMarketMovementOf_DeadbandBoundaries: the tier follows the price rule at
// every deadband. At 100% or more the band swallows all short cover, so a good
// with some stock reads steady (the price holds too) — but a good wanted with
// none held is still snapped up, because the market rule raises the price at
// zero cover before it looks at the deadband.
func TestMarketMovementOf_DeadbandBoundaries(t *testing.T) {
	short := marketReading{DemandPerDay: 10, Supply: 1, DataPoints: 7} // cover 0.1 days
	empty := marketReading{DemandPerDay: 10, Supply: 0, DataPoints: 7}
	for _, c := range []struct {
		deadband    int
		short, none MarketMovement
	}{
		{90, MarketMovementSnappedUp, MarketMovementSnappedUp},
		{99, MarketMovementSteady, MarketMovementSnappedUp}, // cover is 3% of the target, inside a 99% band
		{100, MarketMovementSteady, MarketMovementSnappedUp},
		{150, MarketMovementSteady, MarketMovementSnappedUp},
	} {
		s := DefaultPricingSettings()
		s.DeadbandPct = c.deadband
		if got := marketMovementOf(short, true, s); got != c.short {
			t.Errorf("deadband %d%%, cover 0.1 days: %q, want %q", c.deadband, got, c.short)
		}
		if got := marketMovementOf(empty, true, s); got != c.none {
			t.Errorf("deadband %d%%, none held: %q, want %q", c.deadband, got, c.none)
		}
		// The price rule agrees: it holds at short cover inside the band, rises
		// outside it, and rises at zero cover whatever the band.
		wantRule := map[MarketMovement]string{MarketMovementSnappedUp: pricingRuleMarketUp, MarketMovementSteady: pricingRuleDeadband}
		r := reading()
		r.DemandPerDay, r.Supply = 10, 1
		if step, _ := stepMarketPrice(r, s); step.Rule != wantRule[c.short] {
			t.Errorf("deadband %d%%, cover 0.1 days: price rule %q, want %q", c.deadband, step.Rule, wantRule[c.short])
		}
		r.Supply = 0
		if step, _ := stepMarketPrice(r, s); step.Rule != pricingRuleMarketUp {
			t.Errorf("deadband %d%%, none held: price rule %q, want market_up", c.deadband, step.Rule)
		}
	}
}

// TestRecompute_ResaleOnlyGoodIsSlowNotUnsold: a good that only changed hands
// between a producer and the distributor this week has no sale at the last
// buyer, so too little data — but it did sell, so it is not "unsold". Read
// through the real tally and stale check, not hand-set flags.
func TestRecompute_ResaleOnlyGoodIsSlowNotUnsold(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.marketLog = nil
	w.RecordMarketSale(700, "malcolm", "josiah", "iron", 5, 1, false, now.Add(-2*time.Hour))
	recomputeMarketPrices(w, now)
	row := pricingRow(t, w, "iron")
	if row.Sales != 0 || row.Resales != 1 || row.Stale {
		t.Fatalf("iron: %d sales, %d resales, stale %v; want 0, 1, false", row.Sales, row.Resales, row.Stale)
	}
	if row.Movement != MarketMovementSlow {
		t.Errorf("resale-only iron movement %q, want slow", row.Movement)
	}
}
