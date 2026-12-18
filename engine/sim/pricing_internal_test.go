package sim

import (
	"math"
	"strings"
	"testing"
	"time"
)

// pricing_internal_test.go — LLM-1379. The price rules (stepMarketPrice), the
// village read (recomputeMarketPrices: resale counted once, unmet demand, the
// cost-floor chain, overrides) and the pricing_* settings validation.

const day = 24 * time.Hour

func approx(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %.6f, want %.6f", what, got, want)
	}
}

// reading is a market reading for a 6-coin good (iron's reference) priced at 6
// before, one day since, with plenty of data and nothing stale.
func reading() marketReading {
	return marketReading{Reference: 6, Previous: 6, Elapsed: day, DemandPerDay: 1, Supply: 3, DataPoints: 10}
}

func TestStepMarketPrice_Deadband(t *testing.T) {
	s := DefaultPricingSettings()
	// Target 3 days, deadband 25%: cover 2.25..3.75 holds.
	for _, supply := range []int{3, 23, 37} {
		r := reading()
		r.DemandPerDay = 10
		r.Supply = supply // cover 0.3 / 2.3 / 3.7 days
		step, ok := stepMarketPrice(r, s)
		if !ok {
			t.Fatal("not priced")
		}
		inside := supply != 3
		if inside && (step.Rule != pricingRuleDeadband || step.Price != 6) {
			t.Errorf("cover %.1f: rule %q price %.4f, want deadband at 6", step.Cover, step.Rule, step.Price)
		}
		if !inside && step.Rule == pricingRuleDeadband {
			t.Errorf("cover %.1f is outside the deadband but held", step.Cover)
		}
	}
}

func TestStepMarketPrice_StepCapProratedToTheInterval(t *testing.T) {
	s := DefaultPricingSettings()
	// Iron: cover 0.2 days against 3, far short. The move wants ~98% a day and
	// is cut to 10% a day.
	r := reading()
	r.DemandPerDay, r.Supply = 15, 3
	step, _ := stepMarketPrice(r, s)
	if step.Rule != pricingRuleMarketUp || step.Limit != pricingLimitStepCap {
		t.Fatalf("rule %q limit %q, want market_up / step_cap", step.Rule, step.Limit)
	}
	approx(t, "price after a day", step.Price, 6.6)

	// One hour is a 24th of the daily cap.
	r.Elapsed = time.Hour
	step, _ = stepMarketPrice(r, s)
	approx(t, "price after an hour", step.Price, 6*(1+0.10/24))

	// Long cover falls at the same cap.
	r.Elapsed = day
	r.DemandPerDay, r.Supply = 0.1, 30 // 300 days of cover
	step, _ = stepMarketPrice(r, s)
	if step.Rule != pricingRuleMarketDown {
		t.Fatalf("rule %q, want market_down", step.Rule)
	}
	approx(t, "price after a day of glut", step.Price, 5.4)
}

func TestStepMarketPrice_SensitivityPerDoubling(t *testing.T) {
	s := DefaultPricingSettings()
	s.MaxStepPctPerDay = 100 // let the sensitivity show
	r := reading()
	r.DemandPerDay, r.Supply = 1, 6 // cover 6 = twice the target
	step, _ := stepMarketPrice(r, s)
	approx(t, "one doubling over a day", step.Price, 6*0.75)
	r.Supply = 12 // two doublings
	step, _ = stepMarketPrice(r, s)
	approx(t, "two doublings over a day", step.Price, 6*0.5)
	r.Supply = 1 // cover 1 = a halving and a bit: log2(1/3)
	step, _ = stepMarketPrice(r, s)
	approx(t, "short cover over a day", step.Price, 6*(1+0.25*math.Log2(3)))
}

func TestStepMarketPrice_FloorAndCeiling(t *testing.T) {
	s := DefaultPricingSettings()
	r := reading()
	r.Previous = 8.9 // ceiling is 9 (150% of 6)
	r.DemandPerDay, r.Supply = 15, 0
	step, _ := stepMarketPrice(r, s)
	if step.Price != 9 || step.Limit != pricingLimitCeiling {
		t.Errorf("price %.4f limit %q, want 9 at the ceiling", step.Price, step.Limit)
	}
	r.Previous = 3.1 // floor is 3 (50% of 6)
	r.DemandPerDay, r.Supply = 0.1, 100
	step, _ = stepMarketPrice(r, s)
	if step.Price != 3 || step.Limit != pricingLimitFloor {
		t.Errorf("price %.4f limit %q, want 3 at the floor", step.Price, step.Limit)
	}
}

func TestStepMarketPrice_CostFloorBeatsTheCeiling(t *testing.T) {
	s := DefaultPricingSettings()
	r := reading()
	r.CostFloor = 10 // above the 9 ceiling: a good is never priced under its makings
	step, _ := stepMarketPrice(r, s)
	if step.Price != 10 || step.Limit != pricingLimitCostFloor {
		t.Errorf("price %.4f limit %q, want 10 at the cost floor", step.Price, step.Limit)
	}
}

func TestStepMarketPrice_ReversionWithTooLittleData(t *testing.T) {
	s := DefaultPricingSettings()
	r := reading()
	r.DataPoints = 2 // under pricing_min_sales 3
	r.Previous = 8
	step, _ := stepMarketPrice(r, s)
	if step.Rule != pricingRuleReversion {
		t.Fatalf("rule %q, want reversion", step.Rule)
	}
	approx(t, "down toward the reference", step.Price, 8*0.98)
	r.Previous = 5
	step, _ = stepMarketPrice(r, s)
	approx(t, "up toward the reference", step.Price, 5*1.02)
	// Close enough to cross it: it stops on the reference.
	r.Previous = 6.05
	step, _ = stepMarketPrice(r, s)
	if step.Price != 6 || step.Limit != pricingLimitReference {
		t.Errorf("price %.4f limit %q, want 6 at the reference", step.Price, step.Limit)
	}
}

func TestStepMarketPrice_StaleDriftsDownOnlyWithStock(t *testing.T) {
	s := DefaultPricingSettings()
	r := reading()
	r.Stale = true
	r.DataPoints = 0 // stale wins over too-little-data
	step, _ := stepMarketPrice(r, s)
	if step.Rule != pricingRuleStale {
		t.Fatalf("rule %q, want stale", step.Rule)
	}
	approx(t, "a day unsold", step.Price, 6*0.95)
	// No stock held: not "not selling", just nothing to sell.
	r.Supply = 0
	step, _ = stepMarketPrice(r, s)
	if step.Rule == pricingRuleStale {
		t.Error("stale with no stock held")
	}
}

func TestStepMarketPrice_FirstPricingStartsAtTheReference(t *testing.T) {
	r := reading()
	r.Previous = 0
	r.DemandPerDay, r.Supply = 15, 0
	step, _ := stepMarketPrice(r, DefaultPricingSettings())
	if step.Price != 6 || step.Rule != pricingRuleStart {
		t.Errorf("price %.4f rule %q, want 6 / start", step.Price, step.Rule)
	}
}

func TestStepMarketPrice_Overrides(t *testing.T) {
	s := DefaultPricingSettings()
	r := reading()
	r.Override = &PricingOverride{Off: true}
	if _, ok := stepMarketPrice(r, s); ok {
		t.Error("an off good was priced")
	}
	pin := 11.0
	r.Override = &PricingOverride{Pin: &pin}
	step, _ := stepMarketPrice(r, s)
	if step.Price != 11 || step.Rule != pricingRulePinned {
		t.Errorf("pin: price %.4f rule %q", step.Price, step.Rule)
	}
	ceil := 110
	r.Override = &PricingOverride{CeilingPct: &ceil}
	r.Previous = 6.5
	r.DemandPerDay, r.Supply = 15, 0
	step, _ = stepMarketPrice(r, s)
	if step.Price != 6.6 || step.Limit != pricingLimitCeiling {
		t.Errorf("own ceiling: price %.4f limit %q, want 6.6 at the ceiling", step.Price, step.Limit)
	}
}

// --- the village read ---------------------------------------------------------

// ironWorld is the live chain: Malcolm makes iron, Josiah buys and resells it,
// Ezekiel buys it to make whetstones, Lewis buys whetstones for his trade.
func ironWorld(now time.Time) *World {
	npc := func(id ActorID, lines []RestockEntry, inv map[ItemKind]int) *Actor {
		return &Actor{ID: id, DisplayName: string(id), Kind: KindNPCStateful, State: StateIdle,
			RestockPolicy: &RestockPolicy{Restock: lines}, Inventory: inv}
	}
	w := &World{
		Actors: map[ActorID]*Actor{
			"malcolm": npc("malcolm", []RestockEntry{{Item: "iron", Source: RestockSourceProduce, Max: 10}}, map[ItemKind]int{"iron": 1}),
			"josiah":  npc("josiah", []RestockEntry{{Item: "iron", Source: RestockSourceBuy, Max: 20}}, map[ItemKind]int{"iron": 2}),
			"ezekiel": npc("ezekiel", []RestockEntry{{Item: "iron", Source: RestockSourceBuy, Max: 6}, {Item: "whetstone", Source: RestockSourceProduce, Max: 4}}, map[ItemKind]int{"whetstone": 1}),
			"lewis":   npc("lewis", []RestockEntry{{Item: "whetstone", Source: RestockSourceBuy, Max: 4}}, map[ItemKind]int{}),
			// A player's pack is never market stock.
			"pc": {ID: "pc", Kind: KindPC, Inventory: map[ItemKind]int{"iron": 50}},
		},
		Recipes: map[ItemKind]*ItemRecipe{
			"iron":      {OutputItem: "iron", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 5, RetailPrice: 7},
			"whetstone": {OutputItem: "whetstone", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 7, RetailPrice: 9, Inputs: []RecipeInput{{Item: "iron", Qty: 1}}},
			"mending":   {OutputItem: "mending", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4},
		},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"iron":      {Name: "iron", Capabilities: []string{"portable"}},
			"whetstone": {Name: "whetstone", Capabilities: []string{"portable"}},
			"mending":   {Name: "mending", Capabilities: []string{"service"}},
		},
		Settings: WorldSettings{Pricing: DefaultPricingSettings()},
	}
	// A week: 49 bars Malcolm → Josiah, 49 bars Josiah → Ezekiel, 7 whetstones
	// Ezekiel → Lewis. Spread over the window, one sale a day each way.
	for d := 0; d < 7; d++ {
		at := now.Add(-time.Duration(d)*day - time.Hour)
		w.RecordMarketSale(LedgerID(100+d), "malcolm", "josiah", "iron", 7, 1, at)
		w.RecordMarketSale(LedgerID(200+d), "josiah", "ezekiel", "iron", 7, 1, at.Add(time.Minute))
		w.RecordMarketSale(LedgerID(300+d), "ezekiel", "lewis", "whetstone", 1, 1, at.Add(2*time.Minute))
	}
	return w
}

func pricingRow(t *testing.T, w *World, item ItemKind) PricingRow {
	t.Helper()
	for _, r := range w.pricingRows {
		if r.Item == item {
			return r
		}
	}
	t.Fatalf("no /pricing row for %s", item)
	return PricingRow{}
}

func TestRecompute_ResaleCountedOnce(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.SeedMarketLog(nil)
	recomputeMarketPrices(w, now)
	iron := pricingRow(t, w, "iron")
	// Josiah's 49 are resales (buy line + sold it on); Ezekiel's 49 count, even
	// though he too has a buy line — he did not sell iron on.
	if iron.SoldUnits != 49 || iron.Resales != 7 || iron.Sales != 7 {
		t.Errorf("iron sold %d units in %d sales, %d resales; want 49 in 7, 7 resales", iron.SoldUnits, iron.Sales, iron.Resales)
	}
	approx(t, "iron demand a day", iron.DemandPerDay, 7)
	// Supply: Malcolm 1 + Josiah 2; Ezekiel holds none; the player's 50 are not stock.
	if iron.Supply != 3 {
		t.Errorf("iron supply %d, want 3", iron.Supply)
	}
	// Lewis buys whetstones for his trade and never sells them: the last buyer.
	whet := pricingRow(t, w, "whetstone")
	if whet.SoldUnits != 7 || whet.Resales != 0 {
		t.Errorf("whetstone sold %d, resales %d; want 7, 0", whet.SoldUnits, whet.Resales)
	}
	// A service is never priced.
	for _, r := range w.pricingRows {
		if r.Item == "mending" {
			t.Error("a service was priced")
		}
	}
	if w.Environment.MarketPrices["iron"].Rule != pricingRuleStart {
		t.Errorf("first recompute rule %q, want start", w.Environment.MarketPrices["iron"].Rule)
	}
}

func TestRecompute_CostFloorPassesDownTheChain(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	// Iron has been rising for days and stands at 8.5. Whetstone at its
	// reference of 8 is now under its makings: 8.5 iron ×1.15 margin.
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{
		"iron":      {Price: 8.5, Rule: pricingRuleMarketUp, UpdatedAt: now.Add(-time.Hour)},
		"whetstone": {Price: 8, Rule: pricingRuleDeadband, UpdatedAt: now.Add(-time.Hour)},
	}
	recomputeMarketPrices(w, now)
	iron := w.Environment.MarketPrices["iron"]
	whet := w.Environment.MarketPrices["whetstone"]
	approx(t, "iron after an hour short", iron.Price, 8.5*(1+0.10/24))
	// The floor reads iron's NEW price, this same recompute.
	approx(t, "whetstone held at makings plus margin", whet.Price, iron.Price*1.15)
	if whet.Limit != pricingLimitCostFloor {
		t.Errorf("whetstone limit %q, want cost_floor", whet.Limit)
	}
}

func TestRecompute_UnmetDemandAndExpiredOrders(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	// An order for 3 bars expires: its sale turns to unmet demand.
	w.RecordMarketSale(900, "josiah", "ezekiel", "iron", 3, 1, now.Add(-2*time.Hour))
	w.MarkMarketOrderUnmet(900, "iron")
	// A refused offer for 4 more.
	w.RecordMarketUnmet(901, "malcolm", "ezekiel", "iron", 4, 1, now.Add(-time.Hour))
	w.Settings.Pricing.UnmetDemandWeightPct = 50
	recomputeMarketPrices(w, now)
	iron := pricingRow(t, w, "iron")
	if iron.UnmetUnits != 7 || iron.UnmetEvents != 2 || iron.SoldUnits != 49 {
		t.Errorf("unmet %d in %d, sold %d; want 7 in 2, sold 49", iron.UnmetUnits, iron.UnmetEvents, iron.SoldUnits)
	}
	approx(t, "demand with unmet at half weight", iron.DemandPerDay, (49+3.5)/7)
}

func TestRecompute_StaleAndOffAndInterval(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.marketLog = nil // nothing has ever sold
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{
		// Last priced three hours ago: the move is prorated to ONE interval
		// (an hour), not three, so a long outage or restart adds no steps.
		"iron": {Price: 6, Rule: pricingRuleDeadband, UpdatedAt: now.Add(-3 * time.Hour)},
	}
	recomputeMarketPrices(w, now)
	iron := pricingRow(t, w, "iron")
	if iron.Rule != pricingRuleStale || !iron.Stale {
		t.Fatalf("rule %q stale %v, want stale", iron.Rule, iron.Stale)
	}
	approx(t, "an hour's stale drift", iron.Price, 6*(1-0.05/24))

	// Off does nothing at all: no recompute, the prices stand.
	w.Settings.Pricing.EngineAssist = PricingAssistOff
	before := w.Environment.MarketPrices["iron"]
	recomputeMarketPrices(w, now.Add(time.Hour))
	if w.Environment.MarketPrices["iron"] != before {
		t.Error("pricing_engine_assist=off moved a price")
	}
}

func TestMarketLog_PruneKeepsTheRetentionSpan(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := &World{Settings: WorldSettings{Pricing: DefaultPricingSettings()}}
	w.SeedMarketLog([]MarketEvent{
		{Item: "iron", Units: 1, At: now.Add(-20 * day)},
		{Item: "iron", Units: 1, At: now.Add(-2 * day)},
		{Item: "iron", Units: 1, At: now.Add(-9 * day)},
	})
	w.pruneMarketLog(now) // window 7, stale 5: keep 8 days
	if len(w.marketLog) != 1 || !w.marketLog[0].At.Equal(now.Add(-2*day)) {
		t.Errorf("kept %d events, want only the one 2 days old", len(w.marketLog))
	}
	// A bundle (no good) and a zero-unit sale record nothing.
	w.RecordMarketSale(1, "a", "b", "", 2, 1, now)
	w.RecordMarketSale(2, "a", "b", "iron", 0, 1, now)
	if len(w.marketLog) != 1 {
		t.Errorf("a bundle or empty sale was recorded")
	}
}

// --- settings -----------------------------------------------------------------

func TestPricingSettings_Validation(t *testing.T) {
	ok := []struct{ key, value string }{
		{"pricing_floor_pct", "0"}, {"pricing_floor_pct", "100"},
		{"pricing_ceiling_pct", "100"}, {"pricing_ceiling_pct", "400"},
		{"pricing_window_days", "1"}, {"pricing_window_days", "90"},
		{"pricing_target_cover_days", "1"},
		{"pricing_stale_days", "0"},
		{"pricing_recompute_interval_seconds", "60"},
		{"pricing_max_step_pct_per_day", "0"},
		{"pricing_engine_assist", "LIVE"},
		{"pricing_overrides", `{"iron": {"pin": 8}, "cloak": {"off": true}, "bread": {"floor_pct": 80, "ceiling_pct": 120}}`},
		{"pricing_overrides", "{}"},
	}
	for _, c := range ok {
		ws := WorldSettings{Pricing: DefaultPricingSettings()}
		if _, err := ApplySetting(&ws, c.key, c.value); err != nil {
			t.Errorf("%s=%s refused: %v", c.key, c.value, err)
		}
	}
	bad := []struct{ key, value, wantInErr string }{
		{"pricing_floor_pct", "101", "between 0 and 100"},
		{"pricing_floor_pct", "-1", "0 or greater"},
		{"pricing_ceiling_pct", "99", "100 or greater"},
		{"pricing_window_days", "0", "between 1 and 90"},
		{"pricing_window_days", "91", "between 1 and 90"},
		{"pricing_target_cover_days", "0", "1 or greater"},
		{"pricing_sensitivity_pct", "-5", "0 or greater"},
		{"pricing_unmet_demand_weight_pct", "-1", "0 or greater"},
		{"pricing_recompute_interval_seconds", "59", "at least 60"},
		{"pricing_engine_assist", "on", "off, shadow or live"},
		{"pricing_overrides", "", "cannot be empty"},
		{"pricing_overrides", `{"iron": {"pin": 0}}`, "above 0"},
		{"pricing_overrides", `{"iron": {"pin": 8, "off": true}}`, "both pinned and off"},
		{"pricing_overrides", `{"iron": {"ceiling": 120}}`, "unknown field"},
		{"pricing_overrides", `{"iron": {"floor_pct": 120}}`, "floor_pct must be 0 to 100"},
		{"pricing_overrides", `{"iron": {"ceiling_pct": 90}}`, "ceiling_pct 100 or more"},
		{"pricing_overrides", `{"iron": {}}`, "sets nothing"},
		{"pricing_overrides", `[1]`, "JSON object"},
	}
	for _, c := range bad {
		ws := WorldSettings{Pricing: DefaultPricingSettings()}
		before := ReadAllSettings(&ws)[c.key]
		_, err := ApplySetting(&ws, c.key, c.value)
		if err == nil || !strings.Contains(err.Error(), c.wantInErr) {
			t.Errorf("%s=%q: err %v, want one containing %q", c.key, c.value, err, c.wantInErr)
		}
		if after := ReadAllSettings(&ws)[c.key]; after != before {
			t.Errorf("%s=%q: a refused write changed the value %q -> %q", c.key, c.value, before, after)
		}
	}
}

func TestPricingSettings_DefaultsReadBackAndRoundTrip(t *testing.T) {
	ws := WorldSettings{Pricing: DefaultPricingSettings()}
	all := ReadAllSettings(&ws)
	want := map[string]string{
		"pricing_recompute_interval_seconds": "3600",
		"pricing_max_step_pct_per_day":       "10",
		"pricing_sensitivity_pct":            "25",
		"pricing_reversion_pct_per_day":      "2",
		"pricing_stale_step_pct_per_day":     "5",
		"pricing_floor_pct":                  "50",
		"pricing_ceiling_pct":                "150",
		"pricing_cost_margin_pct":            "15",
		"pricing_window_days":                "7",
		"pricing_target_cover_days":          "3",
		"pricing_deadband_pct":               "25",
		"pricing_min_sales":                  "3",
		"pricing_stale_days":                 "5",
		"pricing_unmet_demand_weight_pct":    "100",
		"pricing_engine_assist":              "shadow",
		"pricing_overrides":                  "{}",
	}
	for k, v := range want {
		if all[k] != v {
			t.Errorf("%s reads %q, want %q", k, all[k], v)
		}
		if spec, _ := SettingSpecByKey(k); !spec.Persist {
			t.Errorf("%s is not persisted at checkpoint", k)
		}
	}
	// The overrides read back canonical, so what the checkpoint stores parses
	// to the same thing.
	in := `{"cloak": {"off": true}, "Iron": {"pin": 8.5}}`
	if _, err := ApplySetting(&ws, "pricing_overrides", in); err != nil {
		t.Fatal(err)
	}
	stored := ReadAllSettings(&ws)["pricing_overrides"]
	if stored != `{"cloak":{"off":true},"iron":{"pin":8.5}}` {
		t.Errorf("stored overrides %s", stored)
	}
	again, err := ParsePricingOverrides(stored)
	if err != nil || len(again) != 2 || *again["iron"].Pin != 8.5 {
		t.Errorf("stored overrides do not parse back: %v %v", again, err)
	}
}

func TestValidateSettingForWorld_UnknownGoodRefused(t *testing.T) {
	w := ironWorld(time.Now())
	if err := ValidateSettingForWorld(w, "pricing_overrides", `{"iron": {"pin": 8}}`); err != nil {
		t.Errorf("a known good refused: %v", err)
	}
	err := ValidateSettingForWorld(w, "pricing_overrides", `{"iron": {"pin": 8}, "unobtainium": {"off": true}}`)
	if err == nil || !strings.Contains(err.Error(), "unobtainium") {
		t.Errorf("an unknown good: err %v, want it named", err)
	}
	if err := ValidateSettingForWorld(w, "pricing_floor_pct", "whatever"); err != nil {
		t.Errorf("another key was checked: %v", err)
	}
}
