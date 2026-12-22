package sim

import (
	"testing"
	"time"
)

// buyer_spare_stock_test.go — LLM-1424: the sim-side twins of the buyer's cues. A
// restock wake must not fire for a supplier the "## Restocking" cue leaves out, and a
// hungry villager is not told he can buy food that nobody can spare.

func TestActorHasBuyPath_SpareStock(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		name       string
		held, owed int
		worn       bool
		makes      bool
		want       bool
	}{
		{"gatherer, owes none", 2, 0, false, false, true},
		{"gatherer, owes some", 2, 1, false, false, true},
		{"gatherer, owes all", 2, 2, false, false, false},
		{"gatherer, wears his only one", 1, 0, true, false, false},
		{"maker, owes all", 2, 2, false, true, true},
		{"maker, wears his only one", 1, 0, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buyer := reseller("buyer", KindNPCStateful, "ale", 20, 0)
			w := restockWorld(buyer)
			v := addSupplier(w, "brewer", "ale")
			v.Inventory["ale"] = tc.held
			source := RestockSourceForage
			if tc.makes {
				source = RestockSourceProduce
				w.Recipes = map[ItemKind]*ItemRecipe{"ale": {OutputItem: "ale", OutputQty: 1, RateQty: 1, RatePerHours: 1}}
			}
			v.RestockPolicy = &RestockPolicy{Restock: []RestockEntry{{Item: "ale", Source: source, Max: 20}}}
			w.ItemKinds = map[ItemKind]*ItemKindDef{"ale": {Name: "ale"}}
			if tc.worn {
				w.ItemKinds["ale"].WearMinutes = 600
			}
			if tc.owed > 0 {
				w.Orders = map[OrderID]*Order{7: {
					ID: 7, State: OrderStateReady, SellerID: v.ID, BuyerID: "lewis", Item: "ale", Qty: tc.owed, ConsumerIDs: []ActorID{"lewis"},
				}}
			}
			for _, here := range []bool{false, true} {
				buyer.CurrentHuddleID, v.CurrentHuddleID = "", ""
				if here {
					buyer.CurrentHuddleID, v.CurrentHuddleID = "h1", "h1"
				}
				if got := actorHasBuyPath(w, buyer, "ale", now); got != tc.want {
					t.Errorf("seller here = %v: buy path = %v, want %v", here, got, tc.want)
				}
			}
		})
	}
}

func TestConsumableNeedResolvable_SpareStock(t *testing.T) {
	for owed, want := range map[int]bool{0: true, 1: true, 2: false} {
		buyer := reseller("buyer", KindNPCStateful, "ale", 20, 0)
		w := restockWorld(buyer)
		buyer.Coins, buyer.Inventory = 10, map[ItemKind]int{}
		v := addSupplier(w, "brewer", "ale")
		v.Inventory["ale"] = 2
		w.ItemKinds = map[ItemKind]*ItemKindDef{"ale": {Name: "ale", Satisfies: []ItemSatisfaction{{Attribute: "thirst", Immediate: 4}}}}
		if owed > 0 {
			w.Orders = map[OrderID]*Order{7: {
				ID: 7, State: OrderStateReady, SellerID: v.ID, BuyerID: "lewis", Item: "ale", Qty: owed, ConsumerIDs: []ActorID{"lewis"},
			}}
		}
		if got := consumableNeedResolvable(w, buyer, "thirst"); got != want {
			t.Errorf("%d of 2 owed: need can be met = %v, want %v", owed, got, want)
		}
	}
}
