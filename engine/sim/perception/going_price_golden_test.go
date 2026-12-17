package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// going_price_golden_test.go — LLM-1360: one odd sale in the window does not move
// the price a prompt shows. One scene, two subjects: the buyer who names the next
// price and the seller who judges it both read the same five sales.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "innkeeper_buys_flour_after_odd_sale",
			summary: "LLM-1360, the live flour of 2026-12-11, buyer's side. Hannah Boggs is out of flour at Josiah Thorne's " +
				"counter. His week holds four ordinary sales at about 5 a sack and one of 60 coins for 4 (a mixed purchase " +
				"booked as flour only). The average is 6.29 and her page used to say 'about 6'; she paid 6, then 8, and flour " +
				"stayed at 8. The going price is the middle sale: 5.",
			build: innkeeperBuysFlourAfterOddSale,
		},
		perceptionScenario{
			name: "storekeeper_sells_flour_after_odd_sale",
			summary: "LLM-1360, the same scene from Josiah Thorne's side: 'of late you have sold for about 5 coins each', not 6, " +
				"so he does not read the odd sale back to her as the going price.",
			build: storekeeperSellsFlourAfterOddSale,
		},
	)
}

// flourAfterOddSale is the store on 2026-12-11 at 14:28 UTC with the real sales of
// the seven days before it (live /settlements). The last one is a row as it was
// booked before LLM-1316; today a mixed offer records no price per good, but any
// other odd price (a rushed job, a gift price) lands in the book the same way.
func flourAfterOddSale() *sim.Snapshot {
	const (
		josiahID = sim.ActorID("josiah")
		hannahID = sim.ActorID("hannah")
		store    = sim.StructureID("general_store")
		inn      = sim.StructureID("inn")
		huddle   = sim.HuddleID("h1")
	)
	start, end := 360, 1080 // 06:00-18:00
	now := 568              // 09:28 in the village
	published := time.Date(2026, 12, 11, 14, 28, 0, 0, time.UTC)
	josiah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Josiah Thorne",
		Role:              "storekeeper",
		State:             sim.StateIdle,
		WorkStructureID:   store,
		InsideStructureID: store,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		CurrentHuddleID:   huddle,
		Coins:             60,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{"flour": 12},
		RestockPolicy:     buyPolicy("flour", 20),
	}
	hannah := &sim.ActorSnapshot{
		Kind:              sim.KindNPCStateful,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		WorkStructureID:   inn,
		InsideStructureID: store,
		ScheduleStartMin:  &start,
		ScheduleEndMin:    &end,
		CurrentHuddleID:   huddle,
		Coins:             80,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{},
		RestockPolicy:     buyPolicy("flour", 6),
	}
	sale := func(buyer sim.ActorID, coins, qty, month, day, hour, minute int) sim.PriceObservation {
		return sim.PriceObservation{BuyerID: buyer, Amount: coins, Qty: qty, Consumers: 1,
			At: time.Date(2026, time.Month(month), day, hour, minute, 0, 0, time.UTC)}
	}
	flour := sim.NewRingBuffer[sim.PriceObservation](20)
	flour.Push(sale(hannahID, 20, 4, 12, 4, 15, 48))
	flour.Push(sale("john", 36, 9, 12, 4, 23, 27))
	flour.Push(sale(hannahID, 20, 4, 12, 5, 14, 13))
	flour.Push(sale(hannahID, 15, 3, 12, 6, 16, 51))
	flour.Push(sale(hannahID, 60, 4, 12, 9, 16, 36)) // 4 flour, 2 meat and 6 salt, booked as 4 flour
	milled := sim.NewRingBuffer[sim.PriceObservation](20)
	milled.Push(sale(josiahID, 30, 10, 12, 8, 15, 0))
	return &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{josiahID: josiah, hannahID: hannah},
		Structures: map[sim.StructureID]*sim.Structure{
			store: plainStructure(store, "General Store"),
			inn:   plainStructure(inn, "Inn"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(store): {ID: sim.VillageObjectID(store), OwnerActorID: josiahID, Tags: []string{sim.TagDistributor}},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{josiahID: {}, hannahID: {}}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"flour": {Name: "flour", Capabilities: []string{"portable"}, DisplayLabel: "flour", Category: sim.ItemCategoryFood},
		},
		RestockReorderPct: 25,
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"flour": {OutputItem: "flour", OutputQty: 5, RateQty: 5, RatePerHours: 1, WholesalePrice: 4, RetailPrice: 4},
		},
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
			{SellerID: josiahID, Item: "flour"}: flour,
			{SellerID: "joseph", Item: "flour"}: milled,
		},
	}
}

func innkeeperBuysFlourAfterOddSale() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return flourAfterOddSale(), "hannah", nil
}

func storekeeperSellsFlourAfterOddSale() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return flourAfterOddSale(), "josiah", nil
}

// TestFlourAfterOddSale states the point of the two goldens: the fixture really
// averages 6, and both pages say 5.
func TestFlourAfterOddSale(t *testing.T) {
	snap := flourAfterOddSale()
	units, coins := sellerRecentSales(snap, "josiah", "flour", restockSalesWindow)
	if units != 24 || coins != 151 {
		t.Fatalf("the week's sales = %d units for %d coins, want 24 for 151", units, coins)
	}
	hannah := Build(snap, "hannah", nil)
	if hannah.Restocking == nil || len(hannah.Restocking.Items) != 1 {
		t.Fatalf("want one flour line for the buyer, got %+v", hannah.Restocking)
	}
	if got := hannah.Restocking.Items[0]; got.BuyAnchorUnit != 5 || !got.BuyAnchorObserved {
		t.Errorf("buyer's going price = %d (observed=%v), want 5 from real sales", got.BuyAnchorUnit, got.BuyAnchorObserved)
	}
	page := renderScenario(perceptionScenario{build: innkeeperBuysFlourAfterOddSale})
	if !strings.Contains(page, "Of late it has been going for about 5 coins each") {
		t.Errorf("the buyer's page does not name 5:\n%s", page)
	}
	page = renderScenario(perceptionScenario{build: storekeeperSellsFlourAfterOddSale})
	if !strings.Contains(page, "of late you have sold for about 5 coins each") {
		t.Errorf("the seller's page does not name 5:\n%s", page)
	}
}
