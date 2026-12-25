package sim

import (
	"testing"
	"time"
)

// LLM-1578: firewood that the ox cart is still to bring counts as here, or its buyer
// would be woken every minute to buy it again.
func TestRestockWakeCountsWhatTheCartBrings(t *testing.T) {
	now := time.Now().UTC()
	hannah := &Actor{ID: "hannah", Kind: KindNPCStateful, Coins: 50, CurrentHuddleID: "h1", Inventory: map[ItemKind]int{},
		RestockPolicy: &RestockPolicy{Restock: []RestockEntry{{Item: "firewood", Source: RestockSourceBuy, Max: 12}}}}
	jotham := &Actor{ID: "jotham", Kind: KindNPCStateful, CurrentHuddleID: "h1", WorkStructureID: "mill", Inventory: map[ItemKind]int{"firewood": 20},
		RestockPolicy: &RestockPolicy{Restock: []RestockEntry{{Item: "firewood", Source: RestockSourceProduce, Max: 42}}}}
	w := &World{Actors: map[ActorID]*Actor{"hannah": hannah, "jotham": jotham}, Structures: map[StructureID]*Structure{"mill": {ID: "mill"}},
		VillageObjects: map[VillageObjectID]*VillageObject{}, Orders: map[OrderID]*Order{}}
	if e, _, ok := firstActionableLowEntry(hannah, w, 25, now, false); !ok || e.Item != "firewood" {
		t.Fatalf("out of firewood beside the man who sells it: %+v, %v; the test shows nothing otherwise", e, ok)
	}
	w.Orders[1] = &Order{ID: 1, State: OrderStateReady, BuyerID: "hannah", SellerID: "jotham", Item: "firewood", Qty: 10, CartFee: 2}
	if e, _, ok := firstActionableLowEntry(hannah, w, 25, now, false); ok {
		t.Errorf("with 10 on the way she is woken for %+v", e)
	}
}
