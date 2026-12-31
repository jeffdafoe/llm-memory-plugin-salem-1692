package sim_test

import (
	"context"
	"fmt"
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
	return buildSmithWorldWith(t, plainShovelRecipe(), false, shovelCap, inv, orders)
}

// plainShovelRecipe is the live shovel shape: 1 water → 1 shovel, 4 hours.
func plainShovelRecipe() *sim.ItemRecipe {
	return &sim.ItemRecipe{OutputItem: "shovel", OutputQty: 1, RateQty: 1, RatePerHours: 4, Inputs: []sim.RecipeInput{{Item: "water", Qty: 1}}}
}

// boostedShovelRecipe adds both booster kinds to the plain shovel: 1 iron for
// +2 shovels (item booster) and a lit forge hearth for +2 more (state booster).
func boostedShovelRecipe() *sim.ItemRecipe {
	r := plainShovelRecipe()
	r.BoostInputs = []sim.BoostInput{{Item: "iron", Qty: 1, BonusQty: 2}}
	r.BoostState = []sim.BoostState{{State: sim.BoostStateHearthLit, BonusQty: 2}}
	return r
}

// buildSmithWorldWith is buildSmithWorld with the shovel recipe given and,
// when hearthLit, a lit hearth in the forge (the state booster's condition).
func buildSmithWorldWith(t *testing.T, recipe *sim.ItemRecipe, hearthLit bool, shovelCap int, inv map[sim.ItemKind]int, orders map[sim.OrderID]*sim.Order) (*sim.World, context.CancelFunc) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.ItemKinds.Seed(map[sim.ItemKind]*sim.ItemKindDef{
		"shovel": {Name: "shovel", DisplayLabel: "Shovel", DisplayLabelSingular: "shovel", DisplayLabelPlural: "shovels", Category: sim.ItemCategoryMaterial, SortOrder: 330},
		"water":  {Name: "water", DisplayLabel: "Water", DisplayLabelSingular: "pail of water", DisplayLabelPlural: "water", Category: sim.ItemCategoryDrink, SortOrder: 20},
		"iron":   {Name: "iron", DisplayLabel: "Bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Category: sim.ItemCategoryMaterial, SortOrder: 300},
	})
	handles.Recipes.Seed(map[sim.ItemKind]*sim.ItemRecipe{"shovel": recipe})
	if hearthLit {
		handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
			"forge": {ID: "forge", DisplayName: "Blacksmith", Pos: sim.WorldPos{X: 320, Y: 320},
				Tags: []string{sim.TagBusiness, sim.TagHearth}, HearthLitUntil: time.Now().UTC().Add(12 * time.Hour)},
		})
		handles.Structures.Seed(map[sim.StructureID]*sim.Structure{"forge": {ID: "forge", DisplayName: "Blacksmith"}})
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"smith": {
			ID:                "smith",
			LLMAgent:          "smith-agent",
			Kind:              sim.KindNPCStateful,
			InsideStructureID: "forge",
			WorkStructureID:   "forge",
			Goods:             sim.GoodsOf(inv),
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

// landShovelCycle starts a shovel batch and lands it: the progress anchor is
// rewound past the 4-hour cycle, then one produce tick credits the work.
func landShovelCycle(t *testing.T, w *sim.World) {
	t.Helper()
	if _, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false)); err != nil {
		t.Fatalf("StartProductionCycle: %v", err)
	}
	landStartedShovelCycle(t, w)
}

// landStartedShovelCycle lands a batch already started.
func landStartedShovelCycle(t *testing.T, w *sim.World) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["smith"].ProductionActivity.LastProgressAt = now.Add(-5 * time.Hour)
		return nil, nil
	}}); err != nil {
		t.Fatalf("rewind anchor: %v", err)
	}
	if _, err := w.Send(sim.ApplyProduceTick(now)); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if world.Actors["smith"].ProductionActivity != nil {
			return nil, fmt.Errorf("batch still in the works after the landing tick")
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("landing: %v", err)
	}
}

// reservedShovels reads the smith's Ready shovel reservations off the world.
func reservedShovels(t *testing.T, w *sim.World) int {
	t.Helper()
	res, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		return sim.ReadyOrderQtyReserved(world.Orders, "smith", "shovel"), nil
	}})
	if err != nil {
		t.Fatalf("read reservations: %v", err)
	}
	return res.(int)
}

// TestReservedAtCapOrderForgedAndDelivered — the live case end to end: three
// owed shovels at cap 3, the fourth is forged and lands, and the whole order
// of four hands over, leaving nothing reserved and nothing on the shelf.
func TestReservedAtCapOrderForgedAndDelivered(t *testing.T) {
	w, cancel := buildSmithWorld(t, 3,
		map[sim.ItemKind]int{"shovel": 3, "water": 5},
		map[sim.OrderID]*sim.Order{17278: shovelOrder(17278, 4, sim.OrderStateReady)})
	defer cancel()

	landShovelCycle(t, w)
	if got := inventoryOf(t, w, "smith", "shovel"); got != 4 {
		t.Fatalf("shovels after landing = %d, want 4 (the fourth shovel forged past the cap)", got)
	}
	// deliver_order needs the buyer co-present: put both in one huddle.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Actors["smith"].CurrentHuddleID = "h1"
		world.Actors["farmer"].CurrentHuddleID = "h1"
		return nil, nil
	}}); err != nil {
		t.Fatalf("co-locate: %v", err)
	}
	if _, err := w.Send(sim.DeliverOrder("smith", 17278, time.Now().UTC())); err != nil {
		t.Fatalf("deliver_order of all four: %v", err)
	}
	if got := inventoryOf(t, w, "farmer", "shovel"); got != 4 {
		t.Errorf("farmer shovels = %d, want 4", got)
	}
	if got := inventoryOf(t, w, "smith", "shovel"); got != 0 {
		t.Errorf("smith shovels = %d, want 0", got)
	}
	if got := reservedShovels(t, w); got != 0 {
		t.Errorf("reserved after delivery = %d, want 0", got)
	}
}

// TestReservedAtCapBoostersShareFreeHeadroom — both booster kinds compete for
// the free shelf. Three held, all owed on an order for four, cap 3: free stock
// is 0, the base batch of 1 takes one slot, the iron booster (+2) takes the
// remaining two and is consumed, and the hearth booster (+2) finds no room and
// adds nothing. 3 + 1 + 2 = 6 in hand, 4 of them owed, 2 free.
func TestReservedAtCapBoostersShareFreeHeadroom(t *testing.T) {
	w, cancel := buildSmithWorldWith(t, boostedShovelRecipe(), true, 3,
		map[sim.ItemKind]int{"shovel": 3, "water": 5, "iron": 1},
		map[sim.OrderID]*sim.Order{1: shovelOrder(1, 4, sim.OrderStateReady)})
	defer cancel()

	landShovelCycle(t, w)
	if got := inventoryOf(t, w, "smith", "shovel"); got != 6 {
		t.Errorf("shovels = %d, want 6 (3 held + base 1 + iron bonus 2; hearth bonus clamped to 0)", got)
	}
	if got := inventoryOf(t, w, "smith", "iron"); got != 0 {
		t.Errorf("iron = %d, want 0 (consumed for its bonus)", got)
	}
}

// TestReservedExpiresBeforeLanding — the reservation lapses mid-batch. The
// base batch still lands (its headroom was checked at start), no bonus is
// added because the free shelf is now full, the booster is not consumed, and
// the next batch is refused.
func TestReservedExpiresBeforeLanding(t *testing.T) {
	w, cancel := buildSmithWorldWith(t, boostedShovelRecipe(), true, 3,
		map[sim.ItemKind]int{"shovel": 3, "water": 5, "iron": 1},
		map[sim.OrderID]*sim.Order{1: shovelOrder(1, 4, sim.OrderStateReady)})
	defer cancel()

	if _, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false)); err != nil {
		t.Fatalf("StartProductionCycle: %v", err)
	}
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Orders[1].State = sim.OrderStateExpired
		return nil, nil
	}}); err != nil {
		t.Fatalf("expire order: %v", err)
	}
	landStartedShovelCycle(t, w)
	if got := inventoryOf(t, w, "smith", "shovel"); got != 4 {
		t.Errorf("shovels = %d, want 4 (base batch lands, no bonus with the free shelf full)", got)
	}
	if got := inventoryOf(t, w, "smith", "iron"); got != 1 {
		t.Errorf("iron = %d, want 1 (not consumed when no bonus fits)", got)
	}
	_, err := w.Send(sim.StartProductionCycle("smith", "shovel", "", false))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "too full to fit another batch") {
		t.Errorf("next batch: err = %v, want the headroom block", err)
	}
}
