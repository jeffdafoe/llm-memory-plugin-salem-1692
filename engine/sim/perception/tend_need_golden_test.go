package perception

import (
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// tend_need_golden_test.go — LLM-1347. The tend-need cue for thirst, at the lowest
// thirst where the engine stamps it. The scene is Nathaniel Cole's at the Inn on
// 2026-12-16: he was told to get a drink at thirst 7 to 9, the prompt named neither
// the Well nor Hannah's water, and he bought porridge.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "thirsty_worker_at_inn_redirected_to_drink",
			summary: "LLM-1347: Nathaniel Cole, workless, 12 coins, thirst 10, stands in the Inn with Hannah Boggs, who has " +
				"porridge and some water. The tend-need cue is stamped. The golden pins that the cue comes with 'You feel " +
				"thirsty', the free Well and Hannah's water, and that the porridge is not offered for his thirst.",
			build: thirstyWorkerAtInn,
		},
	)
}

func thirstyWorkerAtInn() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	const (
		nathaniel = sim.ActorID("nathaniel")
		hannah    = sim.ActorID("hannah")
		inn       = sim.StructureID("the_inn")
		home      = sim.StructureID("cole_house")
		well      = sim.VillageObjectID("village_well")
		huddle    = sim.HuddleID("h1")
	)
	now := 720 // 12:00 — on shift (day window [420, 1140))
	published := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	yesterday := published.Add(-24 * time.Hour)
	// Yesterday's porridge and water: the record behind the prices in the PriceBook.
	paid := []sim.CoinPayment{
		{At: yesterday, Amount: 5, Kind: sim.CoinPaymentForGoods},
		{At: yesterday, Amount: 1, Kind: sim.CoinPaymentForGoods},
	}
	innPos := sim.WorldPos{X: 3200, Y: 3200}
	subj := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Nathaniel Cole",
		Role:              "villager",
		State:             sim.StateIdle,
		Pos:               innPos.Tile(),
		InsideStructureID: inn,
		CurrentHuddleID:   huddle,
		HomeStructureID:   home,
		Coins:             12, // below the seek-work ceiling, so only the cue silences job-hunting
		Needs:             map[sim.NeedKey]int{"hunger": 2, "thirst": 10},
		AttributeSlugs:    []string{sim.AttrWorker},
		Acquaintances:     map[string]sim.Acquaintance{"Hannah Boggs": {}},
	}
	keeper := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               innPos.Tile(),
		WorkStructureID:   inn,
		InsideStructureID: inn,
		CurrentHuddleID:   huddle,
		Goods:             sim.GoodsOf(map[sim.ItemKind]int{"porridge": 9, "water": 6}),
		Needs:             map[sim.NeedKey]int{},
	}
	kinds := innDishCatalog()
	kinds["water"] = &sim.ItemKindDef{
		Name: "water", DisplayLabel: "Water", DisplayLabelSingular: "flask of water", DisplayLabelPlural: "flasks of water",
		Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"},
		Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 8}},
	}
	snap := &sim.Snapshot{
		PublishedAt:      published,
		LocalMinuteOfDay: &now,
		DawnMinute:       420,
		DuskMinute:       1140,
		DawnDuskMinuteOK: true,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{nathaniel: subj, hannah: keeper},
		Structures: map[sim.StructureID]*sim.Structure{
			inn:  plainStructure(inn, "Hannah's Inn"),
			home: plainStructure(home, "Cole House"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			sim.VillageObjectID(inn): {ID: sim.VillageObjectID(inn), DisplayName: "Hannah's Inn", Pos: innPos},
			well: {
				ID: well, DisplayName: "Well", Pos: sim.WorldPos{X: 2700, Y: 3000},
				Refreshes: []*sim.ObjectRefresh{{Attribute: "thirst", Amount: -24}},
			},
		},
		ItemKinds: kinds,
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"porridge": {OutputItem: "porridge", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 5},
			"water":    {OutputItem: "water", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 1},
		},
		// He has bought both from her before, so each line carries his price.
		PriceBook: map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{
			{SellerID: hannah, Item: "porridge"}: paidOnce(nathaniel, 5, 1, yesterday),
			{SellerID: hannah, Item: "water"}:    paidOnce(nathaniel, 1, 1, yesterday),
		},
		CoinRecord: map[sim.ActorID]map[sim.ActorID]*sim.CoinPairRecord{
			nathaniel: {hannah: {Paid: paid}},
			hannah:    {nathaniel: {Received: paid}},
		},
		Huddles: map[sim.HuddleID]*sim.Huddle{
			huddle: {ID: huddle, Members: map[sim.ActorID]struct{}{nathaniel: {}, hannah: {}}},
		},
	}
	return snap, nathaniel, []sim.WarrantMeta{{TriggerActorID: nathaniel, Reason: sim.TendNeedWarrantReason{Need: "thirst"}}}
}
