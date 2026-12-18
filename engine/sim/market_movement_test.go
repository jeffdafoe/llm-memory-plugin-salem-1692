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
