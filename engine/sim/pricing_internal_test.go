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

// ironWorld is the live chain: Malcolm makes iron, Josiah at the distributor's
// store buys and resells it, Ezekiel buys it to make whetstones, Lewis buys
// whetstones for his trade. Ezekiel holds four bars of input stock.
func ironWorld(now time.Time) *World {
	npc := func(id ActorID, lines []RestockEntry, inv map[ItemKind]int) *Actor {
		return &Actor{ID: id, DisplayName: string(id), Kind: KindNPCStateful, State: StateIdle,
			RestockPolicy: &RestockPolicy{Restock: lines}, Goods: GoodsOf(inv)}
	}
	w := &World{
		Actors: map[ActorID]*Actor{
			"malcolm": npc("malcolm", []RestockEntry{{Item: "iron", Source: RestockSourceProduce, Max: 10}}, map[ItemKind]int{"iron": 1}),
			"josiah":  npc("josiah", []RestockEntry{{Item: "iron", Source: RestockSourceBuy, Max: 20}}, map[ItemKind]int{"iron": 2}),
			"ezekiel": npc("ezekiel", []RestockEntry{{Item: "iron", Source: RestockSourceBuy, Max: 6}, {Item: "whetstone", Source: RestockSourceProduce, Max: 4}}, map[ItemKind]int{"whetstone": 1, "iron": 4}),
			"lewis":   npc("lewis", []RestockEntry{{Item: "whetstone", Source: RestockSourceBuy, Max: 4}}, map[ItemKind]int{}),
			// A player's pack is never market stock.
			"pc": {ID: "pc", Kind: KindPC, Goods: GoodsOf(map[ItemKind]int{"iron": 50})},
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
		VillageObjects: map[VillageObjectID]*VillageObject{
			"store": {ID: "store", Tags: []string{TagBusiness, TagDistributor}},
		},
		Settings: WorldSettings{Pricing: DefaultPricingSettings()},
	}
	w.Actors["josiah"].WorkStructureID = "store"
	// A week: 49 bars Malcolm → Josiah, 49 bars Josiah → Ezekiel, 7 whetstones
	// Ezekiel → Lewis. Spread over the window, one sale a day each way.
	for d := 0; d < 7; d++ {
		at := now.Add(-time.Duration(d)*day - time.Hour)
		w.RecordMarketSale(LedgerID(100+d), "malcolm", "josiah", "iron", 7, 1, false, at)
		w.RecordMarketSale(LedgerID(200+d), "josiah", "ezekiel", "iron", 7, 1, false, at.Add(time.Minute))
		w.RecordMarketSale(LedgerID(300+d), "ezekiel", "lewis", "whetstone", 1, 1, false, at.Add(2*time.Minute))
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
	// Ezekiel sells one surplus bar on: that must not turn the 49 he bought to
	// use into resales (the mixed-use case).
	w.RecordMarketSale(500, "ezekiel", "lewis", "iron", 1, 1, false, now.Add(-30*time.Minute))
	recomputeMarketPrices(w, now)
	iron := pricingRow(t, w, "iron")
	// Josiah's 49 are resales (the distributor buys only to sell); Ezekiel's 49
	// count, though he too has a buy line — iron goes into his whetstones; and
	// Lewis's one bar counts.
	if iron.SoldUnits != 50 || iron.Resales != 7 || iron.Sales != 8 {
		t.Errorf("iron sold %d units in %d sales, %d resales; want 50 in 8, 7 resales", iron.SoldUnits, iron.Sales, iron.Resales)
	}
	approx(t, "iron demand a day", iron.DemandPerDay, 50.0/7)
	// Supply: Malcolm 1 + Josiah 2. Ezekiel's 4 bars are makings, not for sale;
	// the player's 50 are not stock.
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
	// An order for 3 bars expires undelivered.
	w.RecordMarketUnmet(900, "josiah", "ezekiel", "iron", 3, 1, now.Add(-2*time.Hour))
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
		{Item: "iron", Units: 1, At: now.Add(-200 * day)},
		{Item: "iron", Units: 1, At: now.Add(-2 * day)},
		{Item: "iron", Units: 1, At: now.Add(-60 * day)},
	}, now.Add(-MarketRetention))
	// The record keeps the longest window the settings allow, whatever the
	// window is now, and prunes even with pricing off.
	w.Settings.Pricing.EngineAssist = PricingAssistOff
	recomputeMarketPrices(w, now)
	if len(w.marketLog) != 2 || !w.marketLog[0].At.Equal(now.Add(-60*day)) {
		t.Errorf("kept %d events, want the two inside %v", len(w.marketLog), MarketRetention)
	}
	// A bundle (no good) and a zero-unit sale record nothing.
	w.RecordMarketSale(1, "a", "b", "", 2, 1, false, now)
	w.RecordMarketSale(2, "a", "b", "iron", 0, 1, false, now)
	if len(w.marketLog) != 2 {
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
		{"pricing_meal_purse_high", "0"}, {"pricing_meal_purse_low", "0"},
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
		{"pricing_meal_purse_high", "1001", "between 0 and 1000"},
		{"pricing_meal_purse_low", "-1", "between 0 and 1000"},
		{"pricing_recompute_interval_seconds", "59", "between 60 and 86400"},
		{"pricing_engine_assist", "on", "off, shadow or live"},
		{"pricing_overrides", "", "cannot be empty"},
		{"pricing_overrides", `{"iron": {"pin": 0}}`, "above 0"},
		{"pricing_overrides", `{"iron": {"pin": 8, "off": true}}`, "both pinned and off"},
		{"pricing_overrides", `{"iron": {"ceiling": 120}}`, "unknown field"},
		{"pricing_overrides", `{"iron": {"floor_pct": 120}}`, "floor_pct must be 0 to 100"},
		{"pricing_overrides", `{"iron": {"ceiling_pct": 90}}`, "ceiling_pct 100 or more"},
		{"pricing_overrides", `{"iron": {}}`, "sets nothing"},
		{"pricing_overrides", `[1]`, "JSON object"},
		{"pricing_overrides", `null`, "not null"},
		{"pricing_overrides", `{} {}`, "text after"},
		{"pricing_overrides", `{"iron": {"pin": 8}} x`, "text after"},
		{"pricing_overrides", `{"iron": {"pin": 1e308}}`, "at most 100000"},
		{"pricing_recompute_interval_seconds", "-9223372036854775807", "between 60 and 86400"},
		{"pricing_recompute_interval_seconds", "9223372036854775807", "between 60 and 86400"},
		{"pricing_recompute_interval_seconds", "86401", "between 60 and 86400"},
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
		"pricing_meal_purse_high":            "5",
		"pricing_meal_purse_low":             "3",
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

func TestStepMarketPrice_ZeroSensitivityMovesNothing(t *testing.T) {
	s := DefaultPricingSettings()
	s.SensitivityPct = 0
	for _, r := range []marketReading{
		{Reference: 6, Previous: 6, Elapsed: day, DemandPerDay: 5, Supply: 0, DataPoints: 9},  // zero cover
		{Reference: 6, Previous: 6, Elapsed: day, DemandPerDay: 0, Supply: 40, DataPoints: 9}, // endless cover
		{Reference: 6, Previous: 6, Elapsed: day, DemandPerDay: 1, Supply: 30, DataPoints: 9}, // long cover
	} {
		step, _ := stepMarketPrice(r, s)
		if step.Price != 6 {
			t.Errorf("supply %d demand %.0f: price %.4f with sensitivity 0", r.Supply, r.DemandPerDay, step.Price)
		}
	}
}

func TestRecompute_ZeroUnmetWeightIsNoEvidence(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.marketLog = nil
	w.Settings.Pricing.StaleDays = 0 // isolate the min-sales rule
	w.Settings.Pricing.UnmetDemandWeightPct = 0
	for i := 0; i < 5; i++ {
		w.RecordMarketUnmet(LedgerID(700+i), "malcolm", "ezekiel", "iron", 2, 1, now.Add(-time.Duration(i+1)*time.Hour))
	}
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{"iron": {Price: 7, UpdatedAt: now.Add(-time.Hour)}}
	recomputeMarketPrices(w, now)
	if r := pricingRow(t, w, "iron"); r.Rule != pricingRuleReversion {
		t.Errorf("five weightless refusals: rule %q, want reversion (too little data)", r.Rule)
	}
	// At full weight they are demand, and evidence.
	w.Settings.Pricing.UnmetDemandWeightPct = 100
	recomputeMarketPrices(w, now.Add(time.Hour))
	if r := pricingRow(t, w, "iron"); r.Rule != pricingRuleMarketUp {
		t.Errorf("five weighted refusals: rule %q, want market_up", r.Rule)
	}
}

func TestRecompute_RecipeCycleGetsNoCostFloor(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	// A good made from itself, one for one: a cost floor of "itself plus 15%"
	// would compound every recompute, past the ceiling and the step cap.
	w.Recipes["sourdough"] = &ItemRecipe{OutputItem: "sourdough", OutputQty: 1, RateQty: 1, RatePerHours: 1,
		WholesalePrice: 2, RetailPrice: 4, Inputs: []RecipeInput{{Item: "sourdough", Qty: 1}}}
	w.ItemKinds["sourdough"] = &ItemKindDef{Name: "sourdough"}
	at := now
	for i := 0; i < 50; i++ {
		recomputeMarketPrices(w, at)
		at = at.Add(time.Hour)
	}
	r := pricingRow(t, w, "sourdough")
	if r.CostFloor != 0 || r.CostFloorNote != "recipe cycle" {
		t.Errorf("cost floor %.2f note %q, want none for a recipe cycle", r.CostFloor, r.CostFloorNote)
	}
	if r.Price > r.Ceiling {
		t.Errorf("price %.2f above its ceiling %.2f", r.Price, r.Ceiling)
	}
}

func TestRecompute_OffInputReadsAtItsReference(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{
		"iron":      {Price: 8.5, UpdatedAt: now.Add(-time.Hour)},
		"whetstone": {Price: 8, UpdatedAt: now.Add(-time.Hour)},
	}
	w.Settings.Pricing.Overrides = map[ItemKind]PricingOverride{"iron": {Off: true}}
	recomputeMarketPrices(w, now)
	if _, priced := w.Environment.MarketPrices["iron"]; priced {
		t.Error("an off good kept a price")
	}
	// The whetstone's makings read iron at its reference of 6, on the same
	// recompute, not at its last market price of 8.5.
	approx(t, "whetstone cost floor", pricingRow(t, w, "whetstone").CostFloor, 6*1.15)
}

func TestRecompute_HeldWhileHistoryIsIncomplete(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.marketLog = nil
	w.MarkMarketLogIncomplete(now.Add(-2 * day)) // the boot seed failed two days ago
	w.Environment.MarketPrices = map[ItemKind]MarketPrice{"iron": {Price: 7, UpdatedAt: now.Add(-time.Hour)}}
	recomputeMarketPrices(w, now)
	if got := w.Environment.MarketPrices["iron"].Price; got != 7 {
		t.Errorf("price moved to %.4f on an incomplete record; want it held at 7", got)
	}
	// Once the record spans the window (7 days) and the not-selling span, it
	// is read again.
	recomputeMarketPrices(w, now.Add(6*day))
	if got := w.Environment.MarketPrices["iron"].Price; got == 7 {
		t.Error("price still held after the record filled")
	}
}

func TestRecompute_EatHereSaleIsNeverAResale(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := ironWorld(now)
	w.Recipes["stew"] = &ItemRecipe{OutputItem: "stew", OutputQty: 6, RateQty: 6, RatePerHours: 6, WholesalePrice: 3, RetailPrice: 5}
	w.ItemKinds["stew"] = &ItemKindDef{Name: "stew", Category: ItemCategoryFood}
	// Josiah, the distributor, stocks stew for resale.
	w.Actors["josiah"].RestockPolicy.Restock = append(w.Actors["josiah"].RestockPolicy.Restock, RestockEntry{Item: "stew", Source: RestockSourceBuy, Max: 6})
	// He buys bowls for three friends to eat on the spot: all three count.
	w.RecordMarketSale(800, "john", "josiah", "stew", 1, 3, true, now.Add(-time.Hour))
	// He buys four to carry back to his shelf: a resale, passed over.
	w.RecordMarketSale(801, "john", "josiah", "stew", 4, 1, false, now.Add(-30*time.Minute))
	recomputeMarketPrices(w, now)
	r := pricingRow(t, w, "stew")
	if r.SoldUnits != 3 || r.Resales != 1 {
		t.Errorf("stew sold %d, resales %d; want 3 eaten counted, the shelf stock a resale", r.SoldUnits, r.Resales)
	}
}

func TestMarketLog_LateEventKeepsTimeOrder(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 0, 0, 0, time.UTC)
	w := &World{Settings: WorldSettings{Pricing: DefaultPricingSettings()}}
	w.RecordMarketSale(1, "a", "b", "iron", 1, 1, false, now)
	// An expiry recorded later but dated earlier (its deadline) is inserted in
	// time order, so pruning's prefix cut stays right.
	w.RecordMarketUnmet(2, "a", "b", "iron", 1, 1, now.Add(-MarketRetention-time.Hour))
	if !w.marketLog[0].Unmet || w.marketLog[1].Unmet {
		t.Fatalf("record out of time order: %+v", w.marketLog)
	}
	w.pruneMarketLog(now)
	if len(w.marketLog) != 1 || w.marketLog[0].Unmet {
		t.Errorf("prune kept %+v, want only the sale", w.marketLog)
	}
}

func TestPricingTicker_IntervalChangeRearmsTheTimer(t *testing.T) {
	w := &World{Settings: WorldSettings{Pricing: DefaultPricingSettings()}}
	w.Settings.Pricing.RecomputeInterval = PricingMaxRecomputeInterval
	armNextPricingTick(w)
	old := w.pricingTick.timer
	if old == nil {
		t.Fatal("no timer armed")
	}
	if _, err := ApplySetting(&w.Settings, pricingRecomputeIntervalSettingKey, "60"); err != nil {
		t.Fatal(err)
	}
	SettingWritten(w, pricingRecomputeIntervalSettingKey)
	t.Cleanup(func() { w.pricingTick.timer.Stop() })
	if w.pricingTick.timer == old || !w.pricingTick.scheduled {
		t.Fatal("the day-long timer was not replaced")
	}
	// The old timer was stopped: stopping it again reports it was not running.
	if old.Stop() {
		t.Error("the day-long timer is still armed")
	}
	// A world whose chain never started gets no timer from a settings write.
	idle := &World{Settings: WorldSettings{Pricing: DefaultPricingSettings()}}
	SettingWritten(idle, pricingRecomputeIntervalSettingKey)
	if idle.pricingTick.timer != nil {
		t.Error("a settings write started the chain")
	}
}
