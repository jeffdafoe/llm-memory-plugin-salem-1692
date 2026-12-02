package sim

import (
	"strings"
	"testing"
	"time"
)

// equipmentCatalog is the minimal catalog for the LLM-648 tests: the service,
// its whetstone consumable, and a plain good for pass-through cases.
func equipmentCatalog() map[ItemKind]*ItemKindDef {
	return map[ItemKind]*ItemKindDef{
		WhetstoneKind:       {Name: WhetstoneKind},
		"equipment_service": {Name: "equipment_service", Capabilities: []string{"service", CapabilityEquipmentService}},
		"flour":             {Name: "flour"},
	}
}

// equipmentWorld builds the minimal World for the transferOrderGoods
// equipment-service arm: Lewis working a TagWright workshop with `stones`
// whetstones, and Joseph owning a TagBusiness mill carrying `use` accrued
// EquipmentUse against a due threshold of 100.
func equipmentWorld(stones, use int) (*World, *Actor, *Actor) {
	seller := &Actor{
		ID: "lewis", DisplayName: "Lewis Walker", WorkStructureID: "workshop",
		Inventory: map[ItemKind]int{},
	}
	if stones > 0 {
		seller.Inventory[WhetstoneKind] = stones
	}
	buyer := &Actor{
		ID: "joseph", DisplayName: "Joseph Scott",
		Inventory: map[ItemKind]int{},
	}
	w := &World{
		ItemKinds: equipmentCatalog(),
		Actors:    map[ActorID]*Actor{seller.ID: seller, buyer.ID: buyer},
		VillageObjects: map[VillageObjectID]*VillageObject{
			"workshop": {ID: "workshop", OwnerActorID: "lewis", Tags: []string{TagWright}},
			"mill":     {ID: "mill", OwnerActorID: "joseph", Tags: []string{TagBusiness}, EquipmentUse: use},
		},
	}
	w.Settings.EquipmentServiceDueThreshold = 100
	return w, seller, buyer
}

func equipmentOrder(buyer ActorID) *Order {
	return &Order{ID: 1, Item: "equipment_service", Qty: 1, BuyerID: buyer, ConsumerIDs: []ActorID{buyer}}
}

// TestAccrueEquipmentUse — accrual lands on the owner's wearable business,
// caps at 2x the threshold, and no-ops on the off switch (threshold 0), a
// business-less owner, and non-positive units.
func TestAccrueEquipmentUse(t *testing.T) {
	t.Run("accrues onto the owned business", func(t *testing.T) {
		w, _, _ := equipmentWorld(0, 40)
		AccrueEquipmentUse(w, "joseph", 25)
		if got := w.VillageObjects["mill"].EquipmentUse; got != 65 {
			t.Errorf("EquipmentUse = %d, want 65", got)
		}
	})
	t.Run("caps at twice the threshold", func(t *testing.T) {
		w, _, _ := equipmentWorld(0, 190)
		AccrueEquipmentUse(w, "joseph", 500)
		if got := w.VillageObjects["mill"].EquipmentUse; got != 200 {
			t.Errorf("EquipmentUse = %d, want the 200 cap", got)
		}
	})
	t.Run("threshold 0 is the off switch", func(t *testing.T) {
		w, _, _ := equipmentWorld(0, 40)
		w.Settings.EquipmentServiceDueThreshold = 0
		AccrueEquipmentUse(w, "joseph", 25)
		if got := w.VillageObjects["mill"].EquipmentUse; got != 40 {
			t.Errorf("EquipmentUse = %d, want the untouched 40", got)
		}
	})
	t.Run("an owner with no wearable business accrues nothing", func(t *testing.T) {
		w, _, _ := equipmentWorld(0, 40)
		AccrueEquipmentUse(w, "lewis", 25) // the workshop is his but carries no business tag
		if got := w.VillageObjects["mill"].EquipmentUse; got != 40 {
			t.Errorf("someone else's business accrued: %d", got)
		}
	})
	t.Run("non-positive units no-op", func(t *testing.T) {
		w, _, _ := equipmentWorld(0, 40)
		AccrueEquipmentUse(w, "joseph", 0)
		AccrueEquipmentUse(w, "joseph", -3)
		if got := w.VillageObjects["mill"].EquipmentUse; got != 40 {
			t.Errorf("EquipmentUse = %d, want the untouched 40", got)
		}
	})
}

// TestGatherAccruesEquipmentUse — harvesting an OWNED source accrues onto the
// harvester's business; a commons source accrues nothing (the well is nobody's
// equipment).
func TestGatherAccruesEquipmentUse(t *testing.T) {
	at := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	build := func(owner ActorID) (*World, *Actor, *VillageObject, *ObjectRefresh) {
		w, _, buyer := equipmentWorld(0, 40)
		avail, max := 5, 5
		row := &ObjectRefresh{AvailableQuantity: &avail, MaxQuantity: &max, GatherItem: "flour"}
		src := &VillageObject{ID: "field", DisplayName: "Field", OwnerActorID: owner, Refreshes: []*ObjectRefresh{row}}
		w.VillageObjects["field"] = src
		return w, buyer, src, row
	}
	t.Run("owned source accrues", func(t *testing.T) {
		w, actor, src, row := build("joseph")
		if _, err := applyGatherMint(w, actor, src.ID, src, row, "flour", 3, at); err != nil {
			t.Fatalf("applyGatherMint: %v", err)
		}
		if got := w.VillageObjects["mill"].EquipmentUse; got != 43 {
			t.Errorf("EquipmentUse = %d, want 43 (40 + 3 harvested)", got)
		}
	})
	t.Run("a commons source accrues nothing", func(t *testing.T) {
		w, actor, src, row := build("")
		if _, err := applyGatherMint(w, actor, src.ID, src, row, "flour", 3, at); err != nil {
			t.Fatalf("applyGatherMint: %v", err)
		}
		if got := w.VillageObjects["mill"].EquipmentUse; got != 40 {
			t.Errorf("EquipmentUse = %d, want the untouched 40", got)
		}
	})
}

// TestTransferOrderGoods_WrightServiceNeverHandsOver — LLM-1092: the wright's
// work is delivered by the on-site job, never by a hand-over. transferOrderGoods
// is the defensive boundary: a service order reaching it resets nothing and draws
// no stone.
func TestTransferOrderGoods_WrightServiceNeverHandsOver(t *testing.T) {
	at := time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC)
	w, seller, buyer := equipmentWorld(2, 150)
	err := transferOrderGoods(w, equipmentOrder(buyer.ID), seller, []*Actor{buyer}, at)
	if err == nil || !strings.Contains(err.Error(), "on-site work") {
		t.Fatalf("want the on-site-work refusal, got %v", err)
	}
	if got := w.VillageObjects["mill"].EquipmentUse; got != 150 {
		t.Errorf("EquipmentUse = %d, want the untouched 150", got)
	}
	if got := seller.Inventory[WhetstoneKind]; got != 2 {
		t.Errorf("whetstones = %d, want the untouched 2", got)
	}
}

// TestPreflightWrightServiceEntry — the commit-time invariant boundary: coins
// move before commitPayTransfer's branches, so every way a sale can fail must
// reject in the preflight, and an entry with no wright-service involvement must
// pass through untouched. LLM-1092: a stoneless wright PASSES — the sale books an
// order, the job needs the stone.
func TestPreflightWrightServiceEntry(t *testing.T) {
	w, seller, buyer := equipmentWorld(2, 150)

	t.Run("no service involvement passes", func(t *testing.T) {
		if err := preflightWrightServiceEntry(w, buyer, seller, &PayLedgerEntry{ItemKind: "flour"}); err != nil {
			t.Fatalf("a plain goods entry must pass the preflight: %v", err)
		}
	})
	t.Run("a sellable service passes", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyer.ID, SellerID: seller.ID}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err != nil {
			t.Fatalf("a sellable service must pass the preflight: %v", err)
		}
	})
	t.Run("a stoneless wright passes", func(t *testing.T) {
		wDry, sellerDry, buyerDry := equipmentWorld(0, 150)
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyerDry.ID}
		if err := preflightWrightServiceEntry(wDry, buyerDry, sellerDry, entry); err != nil {
			t.Fatalf("the sale must not need the stone: %v", err)
		}
	})
	t.Run("service inside a bundle rejects", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, Lines: []QuoteLine{{ItemKind: "flour"}, {ItemKind: "equipment_service"}}}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err == nil || !strings.Contains(err.Error(), "bundle") {
			t.Fatalf("want the bundle rejection, got %v", err)
		}
	})
	t.Run("a gifted service rejects", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", IsGift: true, BuyerID: buyer.ID}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err == nil || !strings.Contains(err.Error(), "gift") {
			t.Fatalf("want the gift rejection, got %v", err)
		}
	})
	t.Run("a multi-unit service rejects before coins move", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 2, BuyerID: buyer.ID, SellerID: seller.ID}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err == nil || !strings.Contains(err.Error(), "qty must be 1") {
			t.Fatalf("want the qty-1 rejection, got %v", err)
		}
	})
	t.Run("a goods-paid service rejects", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyer.ID,
			PayItems: []ItemKindQty{{Kind: "flour", Qty: 1}}}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err == nil || !strings.Contains(err.Error(), "coin-only") {
			t.Fatalf("want the coin-only rejection, got %v", err)
		}
	})
	t.Run("a non-buyer consumer rejects", func(t *testing.T) {
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyer.ID, ConsumerIDs: []ActorID{seller.ID}}
		if err := preflightWrightServiceEntry(w, buyer, seller, entry); err == nil || !strings.Contains(err.Error(), "non-buyer") {
			t.Fatalf("want the non-buyer consumer rejection, got %v", err)
		}
	})
	t.Run("a not-due buyer rejects", func(t *testing.T) {
		wNot, sellerNot, buyerNot := equipmentWorld(2, 50)
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyerNot.ID}
		if err := preflightWrightServiceEntry(wNot, buyerNot, sellerNot, entry); err == nil || !strings.Contains(err.Error(), "due for service") {
			t.Fatalf("want the not-due rejection, got %v", err)
		}
	})
	t.Run("a hired non-keeper at the workshop rejects", func(t *testing.T) {
		// The keeper-authority half of ActorIsWright (code_review, LLM-648): a hand
		// assigned to the workshop must not sell the wright's work.
		hand := &Actor{ID: "hand", DisplayName: "Hired Hand", WorkStructureID: "workshop", Inventory: map[ItemKind]int{}}
		w.Actors[hand.ID] = hand
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyer.ID}
		if err := preflightWrightServiceEntry(w, buyer, hand, entry); err == nil || !strings.Contains(err.Error(), "wright") {
			t.Fatalf("want the keeper-authority rejection, got %v", err)
		}
	})
	t.Run("equipment_service without service is a misconfigured catalog", func(t *testing.T) {
		wBad, sellerBad, buyerBad := equipmentWorld(2, 150)
		wBad.ItemKinds["equipment_service"].Capabilities = []string{CapabilityEquipmentService}
		entry := &PayLedgerEntry{ID: 7, ItemKind: "equipment_service", Qty: 1, BuyerID: buyerBad.ID}
		if err := preflightWrightServiceEntry(wBad, buyerBad, sellerBad, entry); err == nil || !strings.Contains(err.Error(), "misconfigured") {
			t.Fatalf("want the misconfigured-catalog rejection, got %v", err)
		}
	})
}
