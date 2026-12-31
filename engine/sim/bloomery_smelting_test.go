package sim_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// bloomery_smelting_test.go — LLM-1261 slice 3. The ironmaster's trade on the
// production path, in the exact shape migration LLM-1261-smelting ships: the
// iron recipe takes 2 bog ore and 1 firewood for one bar, a batch every 1.5 h
// (OutputQty 1 at RateQty 2 per RatePerHours 3), and Malcolm starts with a kit
// of 4 ore and 2 firewood at the Bloomery, a wholesaler. Pinned here:
//
//   - a batch spends exactly 2 ore and 1 firewood at start, and lands exactly
//     one bar once 5400 s of work have passed, not before;
//   - the kit covers two batches, so his first bar does not wait on the pit or
//     a firewood purchase;
//   - with either input short, no batch starts;
//   - the wholesale tier lets Josiah (the distributor) buy the bar, keeps the
//     forge from buying it straight from the Bloomery, and lets Malcolm buy his
//     firewood wholesale (a production input) but not bog ore (he digs it).

func smeltingRecipes() map[sim.ItemKind]*sim.ItemRecipe {
	return map[sim.ItemKind]*sim.ItemRecipe{
		"iron": {
			OutputItem: "iron", OutputQty: 1, RateQty: 2, RatePerHours: 3,
			Inputs:         []sim.RecipeInput{{Item: "bog_ore", Qty: 2}, {Item: "firewood", Qty: 1}},
			WholesalePrice: 5, RetailPrice: 7,
		},
		"bog_ore":  {OutputItem: "bog_ore", OutputQty: 1, RateQty: 2, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		"firewood": {OutputItem: "firewood", OutputQty: 1, RateQty: 2, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
	}
}

func smeltingRestock() *sim.RestockPolicy {
	return &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "iron", Source: sim.RestockSourceProduce, Max: 10},
		{Item: "bog_ore", Source: sim.RestockSourceForage, Max: 8},
		{Item: "firewood", Source: sim.RestockSourceBuy, Max: 4},
	}}
}

// buildBloomeryWorld seeds Malcolm inside the Bloomery with the given inventory.
func buildBloomeryWorld(t *testing.T, inv map[sim.ItemKind]int) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"iron":     {Name: "iron", DisplayLabel: "bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Category: sim.ItemCategoryMaterial, SortOrder: 400},
		"bog_ore":  {Name: "bog_ore", DisplayLabel: "Bog ore", DisplayLabelSingular: "lump of bog ore", DisplayLabelPlural: "bog ore", Category: sim.ItemCategoryMaterial, SortOrder: 398},
		"firewood": {Name: "firewood", DisplayLabel: "Firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "firewood", Category: sim.ItemCategoryMaterial},
	})
	handles.Recipes.Seed(smeltingRecipes())
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"malcolm": {
			ID:                "malcolm",
			LLMAgent:          "zbbs-malcolm-reid",
			Kind:              sim.KindNPCStateful,
			InsideStructureID: "bloomery",
			WorkStructureID:   "bloomery",
			Goods:             sim.GoodsOf(inv),
			RestockPolicy:     smeltingRestock(),
		},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

func malcolmInventory(t *testing.T, w *sim.World) map[sim.ItemKind]int {
	t.Helper()
	got, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		out := map[sim.ItemKind]int{}
		for k, v := range world.Actors["malcolm"].Goods.Kinds() {
			out[k] = v
		}
		return out, nil
	}})
	if err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	return got.(map[sim.ItemKind]int)
}

// workFor starts a batch, puts its progress anchor `done` before now, and
// ticks once at now.
func workFor(t *testing.T, w *sim.World, done time.Duration, now time.Time) sim.ProductionStartResult {
	t.Helper()
	res, err := w.Send(sim.StartProductionCycle("malcolm", "iron", "", false))
	if err != nil {
		t.Fatalf("StartProductionCycle: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["malcolm"].ProductionActivity.LastProgressAt = now.Add(-done)
		return nil, nil
	}}); err != nil {
		t.Fatalf("set the progress anchor: %v", err)
	}
	if _, err := w.Send(sim.ApplyProduceTick(now)); err != nil {
		t.Fatalf("tick: %v", err)
	}
	return res.(sim.ProductionStartResult)
}

func TestBloomery_BatchSpendsItsInputsAndLandsOneBarAt5400s(t *testing.T) {
	w, cancel := buildBloomeryWorld(t, map[sim.ItemKind]int{"bog_ore": 4, "firewood": 2})
	defer cancel()
	now := time.Now().UTC()

	r := workFor(t, w, 5399*time.Second, now)
	if r.DurationSeconds != 5400 || r.BatchQty != 1 {
		t.Fatalf("batch = %d bar(s) over %d s, want 1 over 5400", r.BatchQty, r.DurationSeconds)
	}
	inv := malcolmInventory(t, w)
	if inv["bog_ore"] != 2 || inv["firewood"] != 1 || inv["iron"] != 0 {
		t.Fatalf("after 5399 s: %v, want ore 2, firewood 1, no bar yet", inv)
	}

	if _, err := w.Send(sim.ApplyProduceTick(now.Add(time.Second))); err != nil {
		t.Fatalf("tick: %v", err)
	}
	inv = malcolmInventory(t, w)
	if inv["iron"] != 1 || inv["bog_ore"] != 2 || inv["firewood"] != 1 {
		t.Fatalf("after 5400 s: %v, want one bar and the inputs spent once", inv)
	}

	// The kit's second batch: the first two bars need nothing from outside.
	workFor(t, w, 2*time.Hour, now.Add(2*time.Hour))
	inv = malcolmInventory(t, w)
	if inv["iron"] != 2 || inv["bog_ore"] != 0 || inv["firewood"] != 0 {
		t.Fatalf("after the kit's second batch: %v, want 2 bars and the kit spent", inv)
	}
}

func TestBloomery_NoBatchWithAnInputShort(t *testing.T) {
	for _, c := range []struct {
		name    string
		inv     map[sim.ItemKind]int
		missing string
	}{
		{"one lump of ore", map[sim.ItemKind]int{"bog_ore": 1, "firewood": 5}, "bog_ore"},
		{"no firewood", map[sim.ItemKind]int{"bog_ore": 6}, "firewood"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, cancel := buildBloomeryWorld(t, c.inv)
			defer cancel()
			_, err := w.Send(sim.StartProductionCycle("malcolm", "iron", "", false))
			if err == nil {
				t.Fatalf("a batch started with %v", c.inv)
			}
			if !strings.Contains(strings.ToLower(err.Error()), c.missing) {
				t.Errorf("rejection %q does not name the %s", err, c.missing)
			}
			if got := malcolmInventory(t, w); got["iron"] != 0 || got["bog_ore"] != c.inv["bog_ore"] || got["firewood"] != c.inv["firewood"] {
				t.Errorf("a refused batch changed the inventory: %v", got)
			}
		})
	}
}

func TestBloomery_WholesaleTierAroundTheBar(t *testing.T) {
	objects := map[sim.VillageObjectID]*sim.VillageObject{
		"store":    {ID: "store", Tags: []string{"business", "shop", "market_stall", sim.TagDistributor}},
		"bloomery": {ID: "bloomery", Tags: []string{"business", sim.TagWholesaler, "bloomery"}},
		"forge":    {ID: "forge", Tags: []string{"business", "smithy", "market_stall"}},
	}
	recipes := smeltingRecipes()
	if !sim.BuyerMayBuyWholesale(objects, recipes, "store", nil, "iron") {
		t.Error("the distributor may not buy the Bloomery's bar")
	}
	if sim.BuyerMayBuyWholesale(objects, recipes, "forge", nil, "iron") {
		t.Error("the forge may buy the bar straight from the Bloomery; it should go through the store")
	}
	if !sim.BuyerMayBuyWholesale(objects, recipes, "bloomery", smeltingRestock(), "firewood") {
		t.Error("Malcolm may not buy firewood, his production input, at wholesale")
	}
	if sim.BuyerMayBuyWholesale(objects, recipes, "bloomery", smeltingRestock(), "bog_ore") {
		t.Error("Malcolm may buy bog ore at wholesale; he digs his own")
	}
}
