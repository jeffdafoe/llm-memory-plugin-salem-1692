package perception

import (
	"maps"
	"slices"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// smithFixture is Ezekiel Crane's live trade on 2026-12-27: five goods, all but
// the whetstone made with water, and a week in which every one but the skillet sold.
func smithFixture(inv map[sim.ItemKind]int) (*sim.Snapshot, *sim.ActorSnapshot) {
	in := func(kind sim.ItemKind) sim.RecipeInput { return sim.RecipeInput{Item: kind, Qty: 1} }
	smith := &sim.ActorSnapshot{
		DisplayName: "Ezekiel Crane",
		Goods:       sim.GoodsOf(inv),
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "skillet", Source: sim.RestockSourceProduce, Max: 5},
			{Item: "nail", Source: sim.RestockSourceProduce, Max: 20},
			{Item: "shovel", Source: sim.RestockSourceProduce, Max: 3},
			{Item: "iron", Source: sim.RestockSourceBuy, Max: 6},
			{Item: "water", Source: sim.RestockSourceForage, Max: 24},
			{Item: "whetstone", Source: sim.RestockSourceProduce, Max: 4},
			{Item: "horseshoe", Source: sim.RestockSourceProduce, Max: 2},
		}},
	}
	label := func(kind sim.ItemKind, one, many string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: kind, DisplayLabel: one, DisplayLabelSingular: one, DisplayLabelPlural: many}
	}
	snap := &sim.Snapshot{
		LaborProduceBoostPct: 50,
		Actors:               map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": smith},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"nail": {OutputItem: "nail", OutputQty: 1, RateQty: 4, RatePerHours: 1, Inputs: []sim.RecipeInput{in("water")}},
			"shovel": {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, Inputs: []sim.RecipeInput{in("water")},
				SpeedInputs: []sim.SpeedInput{{Item: "iron", Qty: 1, RatePct: 200}}},
			"skillet":   {OutputItem: "skillet", OutputQty: 1, RateQty: 1, RatePerHours: 3, Inputs: []sim.RecipeInput{in("water")}},
			"whetstone": {OutputItem: "whetstone", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{in("iron")}},
			"horseshoe": {OutputItem: "horseshoe", OutputQty: 2, RateQty: 2, RatePerHours: 1, Inputs: []sim.RecipeInput{in("iron"), in("water")}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"nail":      label("nail", "nail", "nails"),
			"shovel":    label("shovel", "shovel", "shovels"),
			"skillet":   label("skillet", "skillet", "skillets"),
			"whetstone": label("whetstone", "whetstone", "whetstones"),
			"horseshoe": label("horseshoe", "horseshoe", "horseshoes"),
			"iron":      {Name: "iron", DisplayLabel: "bar iron"},
			"water":     {Name: "water", DisplayLabel: "Water"},
		},
	}
	soldThisWeek(snap, "ezekiel", "nail", "shovel", "whetstone", "horseshoe") // not the skillet
	return snap, smith
}

// The seven hires Ezekiel made between 2026-12-23 and 2026-12-27, with his stores
// and the batch in the works as each prompt gave them. show is whether the hire cue
// carries the line: only when a hand would finish the work before the job ends.
// The bar iron decides two of them, because it halves a shovel's four hours.
func TestSmithWorkInHand_HisLastSevenHires(t *testing.T) {
	type inv = map[sim.ItemKind]int
	for _, c := range []struct {
		name       string
		inv        inv
		running    sim.ItemKind
		minutes    int64
		jobMinutes int
		show       bool
		alone      int
	}{
		{"12-23 13:12 Constance", inv{"horseshoe": 1, "nail": 9, "shovel": 1, "skillet": 1, "water": 18, "whetstone": 2, "iron": 4}, "whetstone", 37, 240, false, 502},
		{"12-23 21:00 Constance, for the morning", inv{"nail": 1, "shovel": 2, "skillet": 1, "water": 6, "whetstone": 3}, "whetstone", 47, 240, false, 377},
		{"12-24 12:03 Patience", inv{"nail": 2, "shovel": 2, "skillet": 1, "water": 22, "whetstone": 4, "iron": 6}, "nail", 14, 240, false, 449},
		{"12-24 16:10 Constance", inv{"horseshoe": 2, "nail": 10, "shovel": 2, "skillet": 2, "water": 9, "whetstone": 4, "iron": 5}, "nail", 3, 240, true, 258},
		{"12-25 16:33 Anne", inv{"horseshoe": 2, "nail": 20, "shovel": 1, "skillet": 2, "water": 11, "whetstone": 4, "iron": 4}, "skillet", 11, 240, true, 251},
		{"12-26 16:06 Abraham", inv{"horseshoe": 2, "nail": 6, "shovel": 1, "skillet": 3, "water": 14, "whetstone": 4, "iron": 1}, "shovel", 90, 240, false, 420},
		{"12-27 12:56 Nathaniel", inv{"horseshoe": 2, "nail": 20, "shovel": 3, "skillet": 3, "water": 16, "whetstone": 4, "iron": 5}, "skillet", 180, 240, true, 180},
	} {
		snap, smith := smithFixture(c.inv)
		smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = c.running, 1, c.minutes*60
		v := buildIdleHand(snap, "ezekiel", smith)
		if v == nil || v.InHand == nil {
			t.Errorf("%s: no view", c.name)
			continue
		}
		if v.InHand.AloneMinutes != c.alone || idleHandShows(v, c.jobMinutes) != c.show {
			t.Errorf("%s: %d minutes, shows %v; want %d, %v", c.name, v.InHand.AloneMinutes, idleHandShows(v, c.jobMinutes), c.alone, c.show)
		}
		if !slices.Equal(v.InHand.Unsold, []string{"skillets"}) {
			t.Errorf("%s: unsold = %v, want the skillets", c.name, v.InHand.Unsold)
		}
	}
}

func TestSmithWorkInHand_Wording(t *testing.T) {
	full := map[sim.ItemKind]int{"nail": 20, "shovel": 3, "whetstone": 4, "horseshoe": 2, "skillet": 3, "water": 16, "iron": 5}
	for _, c := range []struct {
		name    string
		change  map[sim.ItemKind]int
		running sim.ItemKind
		minutes int64
		want    string
	}{
		{"his morning of 12-27", nil, "skillet", 180,
			"The batch of skillets now in the works is all the work in hand: about 3 hours on your own, or about 2 hours with a hand helping. " +
				"After that there is no batch a hand could speed up, leaving aside more skillets, of which none sold this past week.\n"},
		{"the minute before he started it", nil, "", 0,
			"The only batches you could start are of skillets, and none sold this past week. There is no other work in hand that a hand could speed up.\n"},
		{"two shovels after the skillet, both on the iron", map[sim.ItemKind]int{"shovel": 1}, "skillet", 11,
			"The batch of skillets now in the works, and the 2 batches of shovels your makings and store room allow, are all the work in hand: " +
				"about 4 hours 11 minutes on your own, or about 2 hours 47 minutes with a hand helping. " +
				"After that there is no batch a hand could speed up, leaving aside more skillets, of which none sold this past week.\n"},
		{"water for only some of it", map[sim.ItemKind]int{"nail": 10, "shovel": 2, "water": 9}, "nail", 3,
			"The batch of nails now in the works, and as many of the 9 more batches of nails and 1 batch of shovels as your makings stretch to, " +
				"are all the work in hand: at most about 4 hours 18 minutes on your own, or about 2 hours 52 minutes with a hand helping. " +
				"After that there is no batch a hand could speed up, leaving aside more skillets, of which none sold this past week.\n"},
	} {
		inv := maps.Clone(full)
		maps.Copy(inv, c.change)
		snap, smith := smithFixture(inv)
		smith.ProductionItem, smith.ProductionBatchQty, smith.ProductionRemainingSeconds = c.running, 1, c.minutes*60
		if got := renderIdleHandText(buildIdleHand(snap, "ezekiel", smith)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// Skillets are work again when he has none to sell: an empty shelf, or a shelf
// that is all held for a buyer's order, is not stock that sits unsold.
func TestSmithWorkInHand_NoFreeStockIsNotUnsold(t *testing.T) {
	inv := map[sim.ItemKind]int{"nail": 20, "shovel": 3, "whetstone": 4, "horseshoe": 2, "water": 1}
	snap, smith := smithFixture(inv)
	if v := buildIdleHand(snap, "ezekiel", smith); v == nil || v.InHand == nil || len(v.InHand.Unsold) != 0 || v.InHand.AloneMinutes != 180 {
		t.Errorf("no skillet on the shelf: want one batch of 180 minutes, got %+v", v)
	}
	inv["skillet"] = 2
	snap.Orders = map[sim.OrderID]*sim.Order{1: {ID: 1, State: sim.OrderStateReady, SellerID: "ezekiel", BuyerID: "john", Item: "skillet", Qty: 2, ConsumerIDs: []sim.ActorID{"john"}}}
	if v := buildIdleHand(snap, "ezekiel", smith); v == nil || v.InHand == nil || len(v.InHand.Unsold) != 0 || v.InHand.AloneMinutes != 180 {
		t.Errorf("both skillets owed on an order: want one batch of 180 minutes, got %+v", v)
	}
	// One sale this week is enough to count them, too.
	snap.Orders = nil
	soldThisWeek(snap, "ezekiel", "skillet")
	if v := buildIdleHand(snap, "ezekiel", smith); v == nil || v.InHand == nil || len(v.InHand.Unsold) != 0 {
		t.Errorf("a skillet sold this week: want it counted, got %+v", v)
	}
}

// Iron shortens a shovel only when it is certain to be there for it. Whatever the
// smith does first, the line must not say less work than there is.
func TestSmithWorkInHand_IronIsCountedOnlyWhenCertain(t *testing.T) {
	alone := func(inv map[sim.ItemKind]int, atMost bool, change func(*sim.Snapshot, *sim.ActorSnapshot)) int {
		t.Helper()
		snap, smith := smithFixture(inv)
		if change != nil {
			change(snap, smith)
		}
		v := buildIdleHand(snap, "ezekiel", smith)
		if v == nil || v.InHand == nil {
			t.Fatalf("no view for %v", inv)
		}
		if v.InHand.AtMost != atMost {
			t.Errorf("%v: at most = %v, want %v", inv, v.InHand.AtMost, atMost)
		}
		return v.InHand.AloneMinutes
	}
	// One shovel and one whetstone, one bar: the whetstone may take it, so the
	// shovel counts at its full four hours. Two bars: one is left for the shovel.
	if got := alone(map[sim.ItemKind]int{"nail": 20, "shovel": 2, "whetstone": 3, "horseshoe": 2, "skillet": 5, "water": 1, "iron": 1}, true, nil); got != 300 {
		t.Errorf("one bar for two goods: %d minutes, want 300", got)
	}
	if got := alone(map[sim.ItemKind]int{"nail": 20, "shovel": 2, "whetstone": 3, "horseshoe": 2, "skillet": 5, "water": 1, "iron": 2}, false, nil); got != 180 {
		t.Errorf("a bar for each: %d minutes, want 180", got)
	}
	// Nails that iron hastens too: one bar goes to a shovel or to a batch of nails,
	// so neither may be counted as hastened.
	hastenNails := func(snap *sim.Snapshot, _ *sim.ActorSnapshot) {
		snap.Recipes["nail"].SpeedInputs = []sim.SpeedInput{{Item: "iron", Qty: 1, RatePct: 200}}
	}
	if got := alone(map[sim.ItemKind]int{"nail": 19, "shovel": 2, "whetstone": 4, "horseshoe": 2, "skillet": 5, "water": 2, "iron": 1}, true, hastenNails); got != 255 {
		t.Errorf("one bar, two goods it hastens: %d minutes, want 255", got)
	}
}

// A keeper who also makes the iron that hastens his shovels: each shovel makes room
// for another bar, so the room his stores have now is no bound, and no line shows.
func TestSmithWorkInHand_MakesHisOwnHasteningInput(t *testing.T) {
	snap, smith := smithFixture(map[sim.ItemKind]int{"nail": 20, "shovel": 2, "whetstone": 4, "horseshoe": 2, "skillet": 5, "water": 10, "iron": 6})
	smith.RestockPolicy.Restock = []sim.RestockEntry{
		{Item: "shovel", Source: sim.RestockSourceProduce, Max: 3},
		{Item: "iron", Source: sim.RestockSourceProduce, Max: 6},
	}
	snap.Recipes["iron"] = &sim.ItemRecipe{OutputItem: "iron", OutputQty: 1, RateQty: 1, RatePerHours: 1, Inputs: []sim.RecipeInput{{Item: "water", Qty: 1}}}
	if v := buildIdleHand(snap, "ezekiel", smith); v != nil {
		t.Errorf("want nil, got %+v", v)
	}
}

// Two goods that need the same tool, one batch of each: exact while the tool has the
// uses for both, "at most" when it breaks on the first or when a batch needs two.
func TestSmithWorkInHand_SharedTool(t *testing.T) {
	snap, smith := smithFixture(map[sim.ItemKind]int{"nail": 19, "shovel": 2, "whetstone": 4, "horseshoe": 2, "skillet": 5, "water": 9, "hammer": 1})
	snap.ItemKinds["hammer"] = &sim.ItemKindDef{Name: "hammer", DisplayLabel: "Hammer", DurabilityUses: 10}
	for _, good := range []sim.ItemKind{"nail", "shovel"} {
		snap.Recipes[good].Inputs = append(snap.Recipes[good].Inputs, sim.RecipeInput{Item: "hammer", Qty: 1})
	}
	check := func(name string, short bool) {
		t.Helper()
		v := buildIdleHand(snap, "ezekiel", smith)
		if v == nil || v.InHand == nil || v.InHand.MakingsShort != short || v.InHand.AtMost != short || v.InHand.AloneMinutes != 255 {
			t.Errorf("%s: want 255 minutes, at most = %v, got %+v", name, short, v)
		}
	}
	check("a fresh hammer", false)
	smith.Goods = smith.Goods.WithWear(map[sim.ItemKind]int{"hammer": 1}) // uses left
	check("one use left", true)
	smith.Goods.Set("hammer", 0)
	smith.Goods.Set("hammer", 2)
	snap.Recipes["shovel"].Inputs[1].Qty = 2
	check("a batch that needs two hammers", true)
}

// An unsold good with no cap has more batches than the projection counts, so what it
// could take of the makings is not known, and the line stays out.
func TestSmithWorkInHand_CountCutShortGivesNoLine(t *testing.T) {
	snap, smith := smithFixture(map[sim.ItemKind]int{"nail": 20, "shovel": 2, "whetstone": 4, "horseshoe": 2, "skillet": 5, "water": maxProjectedBatches + 5})
	smith.RestockPolicy.Restock[0].Max = 0 // skillets, uncapped
	if v := buildIdleHand(snap, "ezekiel", smith); v != nil {
		t.Errorf("want nil, got %+v", v)
	}
}

// TestSmithWorkInHand_NoBarIsCertain (LLM-1673): one shovel is owed, there is room for
// more, and he holds two bars. Only the batch for the order is sure of its bar, and the
// line says "at most", so with the workload rule on no batch is counted at the fast rate.
func TestSmithWorkInHand_NoBarIsCertain(t *testing.T) {
	work := func(byWorkload bool) *WorkInHand {
		snap, smith := smithFixture(map[sim.ItemKind]int{"nail": 20, "shovel": 2, "whetstone": 4, "horseshoe": 2, "skillet": 5, "water": 2, "iron": 2})
		snap.SpeedInputsByWorkload = byWorkload
		soldThisWeek(snap, "ezekiel", "nail", "shovel", "whetstone", "horseshoe", "skillet")
		snap.Orders = map[sim.OrderID]*sim.Order{1: {ID: 1, SellerID: "ezekiel", BuyerID: "moses", Item: "shovel", Qty: 1,
			ConsumerIDs: []sim.ActorID{"moses"}, State: sim.OrderStateReady}}
		v := buildIdleHand(snap, "ezekiel", smith)
		if v == nil || v.InHand == nil {
			t.Fatalf("by workload %v: no work in hand: %+v", byWorkload, v)
		}
		return v.InHand
	}
	always, byWorkload := work(false), work(true)
	if always.AloneMinutes != 4*60 || always.AtMost {
		t.Errorf("rule off: %d minutes, at most %v; want 240 for two hastened shovels, exact", always.AloneMinutes, always.AtMost)
	}
	if byWorkload.AloneMinutes != 8*60 || !byWorkload.AtMost {
		t.Errorf("rule on: %d minutes, at most %v; want at most 480", byWorkload.AloneMinutes, byWorkload.AtMost)
	}
}
