package sim_test

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// production_reserved_cap_test.go — LLM-1252. Units held for a buyer's Ready
// order take no room under the production carry cap. Live: Ezekiel's shovel
// cap is 3, Elizabeth's commission was for 4, and deliver_order hands a whole
// order over at once — so with the reserved shovels counted he could never
// forge the fourth, and the order could only lapse.

// buildSmithWorld seeds a smith at his forge with a shovel recipe (1 water →
// 1 shovel) under the given cap, his inventory, a buyer, and the given orders.
// No tickers run, so commands apply deterministically.
func buildSmithWorld(t *testing.T, shovelCap int, inv map[sim.ItemKind]int, orders map[sim.OrderID]*sim.Order) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"shovel": {Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategoryMaterial, SortOrder: 330},
		"water":  {Name: "water", DisplayLabel: "Water", DisplayLabelSingular: "pail of water", DisplayLabelPlural: "water", Category: sim.ItemCategoryDrink, SortOrder: 20},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{
		"shovel": {OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, Inputs: []sim.RecipeInput{{Item: "water", Qty: 1}}},
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"smith": {
			ID:                "smith",
			LLMAgent:          "smith-agent",
			Kind:              sim.KindNPCStateful,
			InsideStructureID: "forge",
			WorkStructureID:   "forge",
			Inventory:         inv,
			RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
				{Item: "shovel", Source: sim.RestockSourceProduce, Max: shovelCap},
			}},
		},
		"farmer": {ID: "farmer", LLMAgent: "farmer-agent", Kind: sim.KindNPCStateful},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	// The mem load path leaves w.Orders empty, so the book goes on directly,
	// before Run starts the world goroutine.
	for id, o := range orders {
		w.Orders[id] = o
	}
	ctx, cancel := context.WithCancel(context.Background())
	go w.Run(ctx)
	return w, cancel
}

// shovelOrder is a Ready commission from the farmer to the smith for qty
// shovels, expiring well after the test runs.
func shovelOrder(id sim.OrderID, qty int, state sim.OrderState) *sim.Order {
	at := time.Now().UTC()
	return &sim.Order{
		ID: id, LedgerID: sim.LedgerID(id), State: state,
		BuyerID: "farmer", SellerID: "smith", Item: "shovel", Qty: qty, Amount: 10 * qty,
		ConsumerIDs: []sim.ActorID{"farmer"}, CreatedAt: at, ExpiresAt: at.Add(24 * time.Hour),
	}
}

// TestStartProductionCycleIgnoresReservedStockAtCap — the live shape. Three
// shovels in hand, cap 3, all three owed on a Ready order for four: the start
// must succeed, because the fourth shovel is the only way that order is ever
// delivered.
func TestStartProductionCycleIgnoresReservedStockAtCap(t *testing.T) {
	w, cancel := buildSmithWorld(t, 3,
		map[sim.ItemKind]int{"shovel": 3, "water": 5},
		map[sim.OrderID]*sim.Order{17278: shovelOrder(17278, 4, sim.OrderStateReady)})
	defer cancel()

	if _, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false)); err != nil {
		t.Fatalf("rejected a shovel batch with every shovel in hand reserved: %v", err)
	}
	if got := inventoryOf(t, w, "smith", "water"); got != 4 {
		t.Errorf("water = %d, want 4 (one batch's input spent at start)", got)
	}
}

// TestStartProductionCycleCountsUnreservedStockAtCap — the cap still binds on
// free stock. Three in hand, cap 3, one reserved: two free + a batch of one
// fits (3 <= 3), so the start succeeds; but with none reserved the shelf is
// genuinely full and the start is refused with the headroom block.
func TestStartProductionCycleCountsUnreservedStockAtCap(t *testing.T) {
	t.Run("one reserved fits", func(t *testing.T) {
		w, cancel := buildSmithWorld(t, 3,
			map[sim.ItemKind]int{"shovel": 3, "water": 5},
			map[sim.OrderID]*sim.Order{1: shovelOrder(1, 1, sim.OrderStateReady)})
		defer cancel()
		if _, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false)); err != nil {
			t.Fatalf("rejected a batch with 2 free of cap 3: %v", err)
		}
	})
	t.Run("none reserved is full", func(t *testing.T) {
		w, cancel := buildSmithWorld(t, 3,
			map[sim.ItemKind]int{"shovel": 3, "water": 5},
			nil)
		defer cancel()
		_, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false))
		if err == nil {
			t.Fatalf("accepted a batch with 3 free of cap 3; want the headroom block")
		}
		if !strings.Contains(strings.ToLower(err.Error()), "too full to fit another batch") {
			t.Errorf("rejection = %q, want the headroom block named", err.Error())
		}
	})
	t.Run("delivered order reserves nothing", func(t *testing.T) {
		w, cancel := buildSmithWorld(t, 3,
			map[sim.ItemKind]int{"shovel": 3, "water": 5},
			map[sim.OrderID]*sim.Order{2: shovelOrder(2, 3, sim.OrderStateDelivered)})
		defer cancel()
		if _, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false)); err == nil {
			t.Fatalf("accepted a batch at cap with only a delivered order on the book; a terminal order reserves nothing")
		}
	})
}

// TestUnreservedStock — the shared count: on hand less Ready reservations for
// this seller and good, floored at 0; other sellers, other goods and terminal
// orders reserve nothing; a saturated reservation sum reads as all reserved.
func TestUnreservedStock(t *testing.T) {
	orders := map[sim.OrderID]*sim.Order{
		1: shovelOrder(1, 2, sim.OrderStateReady),
		2: shovelOrder(2, 5, sim.OrderStateExpired),
		3: {ID: 3, State: sim.OrderStateReady, SellerID: "other", Item: "shovel", Qty: 9, ConsumerIDs: []sim.ActorID{"farmer"}},
		4: {ID: 4, State: sim.OrderStateReady, SellerID: "smith", Item: "nail", Qty: 9, ConsumerIDs: []sim.ActorID{"farmer"}},
	}
	cases := []struct {
		name   string
		onHand int
		want   int
	}{
		{"more than reserved", 3, 1},
		{"exactly reserved", 2, 0},
		{"less than reserved floors at zero", 1, 0},
		{"none on hand", 0, 0},
	}
	for _, c := range cases {
		if got := sim.UnreservedStock(orders, "smith", "shovel", c.onHand); got != c.want {
			t.Errorf("%s: UnreservedStock(onHand=%d) = %d, want %d", c.name, c.onHand, got, c.want)
		}
	}
	if got := sim.UnreservedStock(nil, "smith", "shovel", 4); got != 4 {
		t.Errorf("no orders: UnreservedStock = %d, want 4", got)
	}
	saturated := map[sim.OrderID]*sim.Order{
		1: {ID: 1, State: sim.OrderStateReady, SellerID: "smith", Item: "shovel", Qty: math.MaxInt, ConsumerIDs: []sim.ActorID{"a", "b"}},
	}
	if got := sim.UnreservedStock(saturated, "smith", "shovel", 10); got != 0 {
		t.Errorf("saturated reservations: UnreservedStock = %d, want 0", got)
	}
}
