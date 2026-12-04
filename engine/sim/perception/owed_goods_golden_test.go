package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// owed_goods_golden_test.go — LLM-1125. The smith has made the 3 shovels Elizabeth
// paid for, and a hand asks to be paid with one of them.

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name: "smith_holds_owed_shovels_hand_asks_for_one",
		summary: "LLM-1125: the 3 shovels in the smith's pack are owed on Elizabeth's order. The carry line says they are " +
			"held for a buyer's order and not for trade, which is what the barter and wage checks will answer. The hand's " +
			"offer asks for one of them, so the line under it says the smith cannot spare it and to decline.",
		build: smithOwesShovelsHandAsksForOne,
	})
}

func smithOwesShovelsHandAsksForOne() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, smithID, warrants := smithAndElizabethShovels(false, true)
	smith := snap.Actors[smithID]
	smith.Inventory["shovel"] = 3
	const lewisID = sim.ActorID("lewis")
	snap.Actors[lewisID] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Lewis Walker",
		Role:              "laborer",
		State:             sim.StateIdle,
		InsideStructureID: smith.InsideStructureID,
		CurrentHuddleID:   smith.CurrentHuddleID,
		Needs:             map[sim.NeedKey]int{},
	}
	smith.Acquaintances["Lewis Walker"] = sim.Acquaintance{}
	snap.Huddles[smith.CurrentHuddleID].Members[lewisID] = struct{}{}
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		1: {
			ID: 1, WorkerID: lewisID, EmployerID: smithID, InitiatedBy: lewisID,
			RewardItems: []sim.ItemKindQty{{Kind: "shovel", Qty: 1}},
			DurationMin: 120, State: sim.LaborStatePending,
			HuddleID:  smith.CurrentHuddleID,
			ExpiresAt: snap.PublishedAt.Add(3 * time.Minute),
		},
	}
	return snap, smithID, warrants
}

// A pack held partly for buyers and partly for the holder's own use names both.
func TestSpokenForAnnotation_OwedAndKept(t *testing.T) {
	for _, tc := range []struct {
		name     string
		it       InventoryItem
		afterUse bool
		want     string
	}{
		{"all owed", InventoryItem{Qty: 3, Owed: 3, SpokenFor: sim.SpokenForOrder}, false, ", held for a buyer's order — not for trade"},
		{"all owed, an ingredient", InventoryItem{Qty: 3, Owed: 3, SpokenFor: sim.SpokenForOrder}, true, ", held for a buyer's order — not for trade"},
		{"some spare", InventoryItem{Qty: 3, Owed: 2, Spare: 1, SpokenFor: sim.SpokenForOrder}, false, ", 1 to spare"},
		{"owed and worn", InventoryItem{Qty: 3, Owed: 2, SpokenFor: sim.SpokenForGarment}, false, ", 2 held for buyers' orders, the rest your own clothes — not for trade"},
		{"owed and makings", InventoryItem{Qty: 3, Owed: 2, SpokenFor: sim.SpokenForMakings}, true, ", 2 held for buyers' orders, the rest kept to work with — not for trade"},
		{"makings alone, an ingredient", InventoryItem{Qty: 3, SpokenFor: sim.SpokenForMakings}, true, " — not for trade"},
	} {
		if got := spokenForAnnotation(tc.it, tc.afterUse); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The wares line counts only the units nobody is owed as the holder's to sell or
// to keep, so it cannot offer for sale what the carry line holds for a buyer.
func TestTradeValue_OwedUnitsAreNotSurplus(t *testing.T) {
	for _, tc := range []struct {
		owed int
		want string
	}{
		{0, "Keep 2 back for making your own Shovel; only the 4 beyond that are yours to sell."},
		{3, "Keep 2 back for making your own Shovel; only the 1 beyond that are yours to sell."},
		{4, "water: the 2 you carry beyond what you hold for buyers' orders are for making your own Shovel"},
	} {
		snap, smithID, _ := smithAndElizabethShovels(false, false) // 6 flasks, 2 of them makings
		snap.Recipes["water"] = &sim.ItemRecipe{OutputItem: "water", WholesalePrice: 1, RetailPrice: 2}
		if tc.owed > 0 {
			snap.Orders = map[sim.OrderID]*sim.Order{1: {
				ID: 1, State: sim.OrderStateReady, SellerID: smithID, BuyerID: "elizabeth",
				Item: "water", Qty: tc.owed, ConsumerIDs: []sim.ActorID{"elizabeth"},
			}}
		}
		var b strings.Builder
		renderTradeValue(&b, buildTradeValue(snap, smithID, snap.Actors[smithID], true))
		if !strings.Contains(b.String(), tc.want) {
			t.Errorf("%d owed: want %q in:\n%s", tc.owed, tc.want, b.String())
		}
	}
}
