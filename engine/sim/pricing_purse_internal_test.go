package sim

import (
	"encoding/json"
	"testing"
	"time"
)

// pricing_purse_internal_test.go — LLM-1650: the cook's purse in a meal's price.

func TestPurseLift(t *testing.T) {
	// Median 27, lines at 5x (135) and 3x (81): the village of 2026-12-29.
	cases := []struct {
		name                     string
		before, purse, med, h, l int
		want                     int
	}{
		{"Hannah as she stood", 0, 397, 27, 5, 3, 0},
		{"just above the high line", 0, 136, 27, 5, 3, 0},
		{"on the high line", 0, 135, 27, 5, 3, 1},
		{"on the low line", 0, 81, 27, 5, 3, 1},
		{"under the low line", 0, 80, 27, 5, 3, 2},
		{"broke", 0, 0, 27, 5, 3, 2},

		// Up at once, two steps too; down only a median past the line.
		{"up from the middle at once", 1, 80, 27, 5, 3, 2},
		{"back over the high line: held", 1, 150, 27, 5, 3, 1},
		{"a median past it: down", 1, 163, 27, 5, 3, 0},
		{"back over the low line: held", 2, 100, 27, 5, 3, 2},
		{"a median past it: one step", 2, 108, 27, 5, 3, 1},
		{"far past both: all the way", 2, 163, 27, 5, 3, 0},
		{"past the low line, held at the high one", 2, 150, 27, 5, 3, 1},

		// The line moves with the village.
		{"same purse, richer village", 0, 136, 40, 5, 3, 1},
		{"half the village has nothing", 0, 6, 0, 5, 3, 0},

		{"off", 2, 0, 27, 0, 3, 0},
		{"low above high is read as high", 0, 100, 27, 3, 5, 0},
		{"low above high, under it", 0, 80, 27, 3, 5, 2},
	}
	for _, c := range cases {
		if got := purseLift(c.before, c.purse, c.med, c.h, c.l); got != c.want {
			t.Errorf("%s: purseLift(%d, purse %d, median %d, %d, %d) = %d, want %d", c.name, c.before, c.purse, c.med, c.h, c.l, got, c.want)
		}
	}
}

// innWorld is a kitchen village: Hannah cooks porridge, which is eaten on the
// spot, and bakes bread, which is not. Purses 5, 20, 27, 30 and hers, so the
// median is 27 whenever she is the richest; the player, the trader and the hen do
// not count.
func innWorld(now time.Time, hannah int) *World {
	who := func(id ActorID, kind ActorKind, coins int) *Actor {
		return &Actor{ID: id, Kind: kind, Coins: coins, Inventory: map[ItemKind]int{}}
	}
	w := &World{
		Actors: map[ActorID]*Actor{
			"hannah": who("hannah", KindNPCStateful, hannah),
			"a":      who("a", KindNPCShared, 5), "b": who("b", KindNPCShared, 20),
			"c": who("c", KindNPCStateful, 27), "d": who("d", KindNPCShared, 30),
			"player": who("player", KindPC, 9000),
			"trader": who("trader", KindNPCShared, 9000),
			"hen":    who("hen", KindDecorative, 0),
		},
		Recipes: map[ItemKind]*ItemRecipe{
			"porridge": {OutputItem: "porridge", OutputQty: 6, RateQty: 8, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 3},
			"bread":    {OutputItem: "bread", OutputQty: 5, RateQty: 4, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		},
		ItemKinds: map[ItemKind]*ItemKindDef{
			"porridge": {Name: "porridge", Category: ItemCategoryFood, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 10}}},
			"bread":    {Name: "bread", Category: ItemCategoryFood, Capabilities: []string{"portable"}, Satisfies: []ItemSatisfaction{{Attribute: "hunger", Immediate: 4}}},
		},
		Settings: WorldSettings{Pricing: DefaultPricingSettings(), Location: time.UTC, RotationTime: "00:00"},
	}
	w.Actors["trader"].VisitorState = &VisitorState{}
	w.Actors["hannah"].RestockPolicy = &RestockPolicy{Restock: []RestockEntry{
		{Item: "porridge", Source: RestockSourceProduce, Max: 30}, {Item: "bread", Source: RestockSourceProduce, Max: 10},
	}}
	return w
}

func TestRecompute_PurseLiftOnMealsOnly(t *testing.T) {
	now := time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)
	w := innWorld(now, 60)
	recomputeMarketPrices(w, now)
	p := w.Environment.MarketPrices["porridge"]
	if p.PurseLift != 2 || !p.PurseLiftAt.Equal(now) {
		t.Errorf("porridge lift %d at %v, want 2 now", p.PurseLift, p.PurseLiftAt)
	}
	// Kept apart from the market price, and added in the price a prompt shows.
	approx(t, "market price", p.Price, 2)
	approx(t, "counter price", p.CounterPrice(), 4)
	if b := w.Environment.MarketPrices["bread"]; b.PurseLift != 0 || !b.PurseLiftAt.IsZero() {
		t.Errorf("bread, which can be carried off, has a lift: %+v", b)
	}
	if r := pricingRow(t, w, "porridge"); r.PurseLift != 2 || r.CookPurse != 60 || r.MedianPurse != 27 {
		t.Errorf("row lift %d, cook %d, median %d; want 2, 60, 27", r.PurseLift, r.CookPurse, r.MedianPurse)
	}
}

func TestRecompute_PurseLiftOnceAGameDay(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	w := innWorld(now, 397)
	lift := func(at time.Time) int {
		recomputeMarketPrices(w, at)
		return w.Environment.MarketPrices["porridge"].PurseLift
	}
	if got := lift(now); got != 0 {
		t.Fatalf("a rich cook's lift %d, want 0", got)
	}
	w.Actors["hannah"].Coins = 60
	if got := lift(now.Add(10 * time.Hour)); got != 0 {
		t.Errorf("the price moved within the day: lift %d", got)
	}
	// The row still shows the purse as it is, so an operator sees what comes.
	if r := pricingRow(t, w, "porridge"); r.CookPurse != 60 {
		t.Errorf("row purse %d, want 60", r.CookPurse)
	}
	// What the checkpoint stores and a restart loads keeps the day's working out.
	raw, err := json.Marshal(w.Environment.MarketPrices)
	if err != nil {
		t.Fatal(err)
	}
	w.Environment.MarketPrices = nil
	if err := json.Unmarshal(raw, &w.Environment.MarketPrices); err != nil {
		t.Fatal(err)
	}
	if got := lift(now.Add(12 * time.Hour)); got != 0 {
		t.Errorf("a restart worked the lift out again: %d", got)
	}
	if got := lift(now.Add(16 * time.Hour)); got != 2 {
		t.Errorf("the next day's lift %d, want 2", got)
	}
	// The lift does not feed back into the market price.
	for h := 17; h < 60; h++ {
		lift(now.Add(time.Duration(h) * time.Hour))
	}
	if p := w.Environment.MarketPrices["porridge"]; p.PurseLift != 2 || p.Price > 3 {
		t.Errorf("after two days: market price %.2f, lift %d; want the lift to stay 2 and out of the price", p.Price, p.PurseLift)
	}
}

func TestRecompute_PurseLiftGivesWay(t *testing.T) {
	now := time.Date(2026, 12, 29, 23, 0, 0, 0, time.UTC)
	pin := 4.0
	cases := []struct {
		name   string
		mutate func(*World)
	}{
		{"an operator's pin is the last word", func(w *World) {
			w.Settings.Pricing.Overrides = map[ItemKind]PricingOverride{"porridge": {Pin: &pin}}
		}},
		{"turned off", func(w *World) { w.Settings.Pricing.MealPurseHigh = 0 }},
		{"nobody cooks it", func(w *World) { w.Actors["hannah"].RestockPolicy = nil }},
	}
	for _, c := range cases {
		w := innWorld(now, 0)
		// It stood at 2 yesterday, and goes at the next recompute, not the next day.
		w.Environment.MarketPrices = map[ItemKind]MarketPrice{
			"porridge": {Price: 2, UpdatedAt: now.Add(-time.Hour), PurseLift: 2, PurseLiftAt: now.Add(-time.Hour)},
		}
		c.mutate(w)
		recomputeMarketPrices(w, now)
		if p := w.Environment.MarketPrices["porridge"]; p.PurseLift != 0 {
			t.Errorf("%s: lift %d, want 0", c.name, p.PurseLift)
		}
	}
}

// TestPurseLift_HoldsBothKitchensUp runs the two cooks forward with the weekly
// averages of 2026-12-07 to 12-27: what each takes and spends apart from the main
// dish, the bowls a week, and the estate rate of a tenth above 100. At the market
// price alone both go broke; with the lift neither does, and neither gathers the
// village's coin again.
func TestPurseLift_HoldsBothKitchensUp(t *testing.T) {
	cooks := []struct {
		name          string
		purse         float64
		otherPerWeek  float64 // coins a week without the main dish and the rate
		bowls, market float64
		makings       int // the least she is told to ask
	}{
		{"Hannah", 397, -320, 99, 3, 3},
		{"John", 308, -219, 52, 3.22, 4},
	}
	run := func(high int, c int) (low, last float64) {
		k := cooks[c]
		purse, lift := k.purse, 0
		low = purse
		for range 240 {
			lift = purseLift(lift, int(purse), 27, high, 3)
			price := max(int(k.market+float64(lift)+0.5), k.makings)
			purse += (k.otherPerWeek + k.bowls*float64(price)) / 7
			if purse > 100 {
				purse -= float64(int((purse - 100) / 10))
			}
			low = min(low, purse)
		}
		return low, purse
	}
	for i, k := range cooks {
		if low, _ := run(0, i); low > 0 {
			t.Errorf("%s without the rule never went broke (lowest %.0f): the scene no longer shows why it exists", k.name, low)
		}
		low, last := run(5, i)
		if low < 60 || last > 200 {
			t.Errorf("%s with the rule: lowest %.0f, after 240 days %.0f; want at least 60 and at most 200", k.name, low, last)
		}
	}
}
