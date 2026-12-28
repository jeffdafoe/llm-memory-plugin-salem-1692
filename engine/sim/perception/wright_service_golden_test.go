package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// wright_service_golden_test.go — golden scenarios and cross-scenario
// invariants for LLM-1092: the wright's two services sold as open orders and
// done later on site. Owner side: in the window where mending is the wright's
// paid work, "## Repairs to your business" replaces the owner's own repair cue
// (and its repair tool); a booked job reads as in hand. Wright side: the paid
// jobs, the one next step on them (start here with the repair /
// service_equipment tool, buy what a job lacks, or walk to it), and the call.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_repair_is_wrights_trade",
			summary: "LLM-1092: Ezekiel inside his Blacksmith, worn into the window (wear 200: repair 180, degrade 270), " +
				"the village has a wright (Lewis, across the village). '## Repairs to your business' says mending is the " +
				"wright's trade and it keeps until he calls. No '## Your business' cue, so no repair tool, and no nail errand.",
			build: ownerRepairIsWrightsTradeScenario,
		},
		perceptionScenario{
			name: "owner_repair_wright_copresent",
			summary: "LLM-1092: the same worn Blacksmith with Lewis in Ezekiel's huddle. The cue carries the pay imperative " +
				"(seller Lewis Walker, item business_repair) with no figure — the rate is the wright's to name (LLM-984).",
			build: ownerRepairWrightCopresentScenario,
		},
		perceptionScenario{
			name: "owner_repair_booked_with_deposit",
			summary: "LLM-1092: Ezekiel has put 8 of 16 coins down for the repair (an open order). The cue says it is in hand " +
				"and he need not be there, with the 8 still owed coming out of his purse when the work is done; '## Orders " +
				"you're waiting on' names the work, not '1 business repair', and never 'bring the rest when you collect'.",
			build: ownerRepairBookedWithDepositScenario,
		},
		perceptionScenario{
			name: "owner_degraded_mends_own_with_wright",
			summary: "LLM-1092 decision 2: the Blacksmith is past degrade (wear 300). The wright's window is over, so the owner's " +
				"own '## Your business' repair cue (and the repair tool) is back — the LLM-446 way out.",
			build: ownerDegradedMendsOwnWithWrightScenario,
		},
		perceptionScenario{
			name: "owner_equipment_booked",
			summary: "LLM-1092: the Blacksmith's equipment is due and Ezekiel has paid Lewis for the service. '## Your " +
				"equipment' says it is in hand — no pay imperative even with Lewis in the huddle.",
			build: ownerEquipmentBookedScenario,
		},
		perceptionScenario{
			name: "wright_repair_job_here_with_nails",
			summary: "LLM-1092: Lewis at the Blacksmith's pin with 5 nails and Ezekiel's paid repair order. The rounds list the " +
				"job and give the start line naming the repair tool; the nails are used only when the work is finished.",
			build: wrightRepairJobHereWithNailsScenario,
		},
		perceptionScenario{
			name: "wright_equipment_job_inside_with_stone",
			summary: "LLM-1092: Lewis inside the Blacksmith with a whetstone and Ezekiel's paid equipment order. The start " +
				"line names service_equipment and says the job takes about an hour.",
			build: wrightEquipmentJobInsideWithStoneScenario,
		},
		perceptionScenario{
			name: "wright_equipment_waits_for_promised_work",
			summary: "LLM-1522: Lewis inside the Blacksmith with Ezekiel's two paid orders and what both take, and work promised at " +
				"the Inn in 30 minutes. The hour of equipment work waits and says why; the 15-minute mend fits, so the start line " +
				"names the repair tool.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return wrightPromisedAtTheInn(30 * time.Minute), "lewis", nil
			},
		},
		perceptionScenario{
			name: "wright_late_for_promised_work",
			summary: "LLM-1522: the same, 20 minutes after the promised job was to begin. Both orders wait, and no line starts " +
				"either or sends him to one.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return wrightPromisedAtTheInn(-20 * time.Minute), "lewis", nil
			},
		},
		perceptionScenario{
			name: "wright_jobs_walk_from_post",
			summary: "LLM-1092: Lewis at his own workshop, on shift, nails in hand, with Ezekiel's paid repair across the " +
				"village. The rounds steer the walk (move_to the Blacksmith), and the at-post line takes its work-away form " +
				"instead of 'stay and look after your work'.",
			build: wrightJobsWalkFromPostScenario,
		},
		perceptionScenario{
			name: "wright_call_both_services_copresent",
			summary: "LLM-1092: Lewis with Ezekiel, no orders yet; the Blacksmith's equipment is due AND its wear is in the " +
				"window. The call names both pieces of work and tells him to offer (speak), with payment now and the work after.",
			build: wrightCallBothServicesCopresentScenario,
		},
		perceptionScenario{
			name: "wright_call_two_owners_copresent",
			summary: "LLM-1255: Lewis with Ezekiel and Hannah, no orders yet; the Blacksmith (wear 230) and the Inn (wear 200) " +
				"are both in the window. The call names Ezekiel's work, then 'Hannah Boggs is here too' with the Inn's mending " +
				"and its own ask, and one offer imperative — so whichever owner asks his rate, his page has her work.",
			build: wrightCallTwoOwnersCopresentScenario,
		},
		perceptionScenario{
			name: "wright_repair_job_short_nails_owner_sells",
			summary: "LLM-1092: Lewis at the Blacksmith with 2 of the 5 nails Ezekiel's paid repair takes, and Ezekiel — who " +
				"makes nails — in his huddle with 10. The rounds list the job and give the co-present nail buy; no start line.",
			build: wrightRepairJobShortNailsOwnerSellsScenario,
		},
		perceptionScenario{
			name: "wright_repair_job_short_boards",
			summary: "LLM-1528: a repair takes 2 boards besides its 5 nails. Lewis is at the Blacksmith with the nails and " +
				"one board. The job names both, the rounds send him to the sawyer for the board he lacks, and no start line.",
			build: wrightRepairJobShortBoardsScenario,
		},
		perceptionScenario{
			name:    "wright_repair_job_here_with_nails_and_boards",
			summary: "LLM-1528: the same with both in hand: the start line names the repair tool, the nails and the boards.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				snap, id, warrants := wrightRepairJobShortBoardsScenario()
				snap.Actors["lewis"].Inventory[sim.BoardItemKind] = 2
				return snap, id, warrants
			},
		},
	)
}

// wrightVillageBase is the LLM-1092 fixture: Ezekiel owns the Blacksmith (a
// market stall), Lewis owns and works the wright's workshop, the live
// thresholds (repair 180, degrade 270, 5 nails a repair), and the catalog for
// both services. wear and use set the Blacksmith's counters. Ezekiel stands
// inside his Blacksmith; Lewis is across the village unless a scenario moves him.
func wrightVillageBase(wear, use int) *sim.Snapshot {
	// Ezekiel carries no shift and no businessowner state: the owner cues this
	// file pins do not key on them, and leaving them out keeps the vendor
	// trade-conduct and wares cues (their own allowlisted invariants) quiet.
	now := 600 // 10:00
	zero := 0
	ezekiel := &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Ezekiel Crane",
		Role:              "blacksmith",
		State:             sim.StateIdle,
		Pos:               sim.TilePos{X: -90, Y: -126},
		WorkStructureID:   "smithy",
		InsideStructureID: "smithy",
		Coins:             60,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{sim.NailItemKind: 2},
	}
	lewis := &sim.ActorSnapshot{
		Kind:            sim.KindNPCShared,
		DisplayName:     "Lewis Walker",
		Role:            "wright",
		State:           sim.StateIdle,
		Pos:             sim.TilePos{X: -40, Y: -76},
		WorkStructureID: "workshop",
		Coins:           3,
		Needs:           map[sim.NeedKey]int{},
		Inventory:       map[sim.ItemKind]int{},
	}
	return &sim.Snapshot{
		LocalMinuteOfDay:             &now,
		PublishedAt:                  wrightOrderPublished,
		NeedThresholds:               sim.NeedThresholds{},
		Assets:                       emptyAssetSet,
		EquipmentServiceDueThreshold: 100,
		StallWearRepairThreshold:     180,
		StallWearDegradeThreshold:    270,
		StallNailsPerRepair:          5,
		StallDegradedProducePct:      sim.DefaultStallDegradedProducePct,
		Actors:                       map[sim.ActorID]*sim.ActorSnapshot{"ezekiel": ezekiel, "lewis": lewis},
		Structures: map[sim.StructureID]*sim.Structure{
			"smithy":   plainStructure("smithy", "Blacksmith"),
			"workshop": plainStructure("workshop", "Lewis's Workshop"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"smithy": {ID: "smithy", DisplayName: "Blacksmith", Pos: sim.WorldPos{X: 320, Y: 320}, OwnerActorID: "ezekiel",
				Tags: []string{sim.TagBusiness, sim.TagMarketStall, "smithy"}, Wear: wear, EquipmentUse: use,
				LoiterOffsetX: &zero, LoiterOffsetY: &zero},
			"workshop": {ID: "workshop", DisplayName: "Lewis's Workshop", Pos: sim.WorldPos{X: 1920, Y: 1920}, OwnerActorID: "lewis",
				Tags: []string{sim.TagBusiness, sim.TagWright}, LoiterOffsetX: &zero, LoiterOffsetY: &zero},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"equipment_service": {Name: "equipment_service", DisplayLabel: "Equipment service",
				Capabilities: []string{"service", sim.CapabilityEquipmentService}},
			sim.BusinessRepairKind: {Name: sim.BusinessRepairKind, DisplayLabel: "Business repair",
				Capabilities: []string{"service", sim.CapabilityBusinessRepair}},
			sim.WhetstoneKind: {Name: sim.WhetstoneKind, DisplayLabel: "Whetstone",
				DisplayLabelSingular: "whetstone", DisplayLabelPlural: "whetstones", Capabilities: []string{"portable"}},
			sim.NailItemKind: {Name: sim.NailItemKind, DisplayLabel: "Nail",
				DisplayLabelSingular: "nail", DisplayLabelPlural: "nails", Capabilities: []string{"portable"}},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"equipment_service":    {WholesalePrice: 6, RetailPrice: 10},
			sim.BusinessRepairKind: {WholesalePrice: 6, RetailPrice: 16},
			sim.WhetstoneKind: {OutputItem: sim.WhetstoneKind, OutputQty: 1, RateQty: 1,
				RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4},
			sim.NailItemKind: {OutputItem: sim.NailItemKind, OutputQty: 5, RateQty: 5,
				RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		},
	}
}

// bookWright adds Ezekiel's open order with Lewis for a service item, struck
// an hour before the render clock with the day-long window. deposit 0 is a
// full prepay.
func bookWright(snap *sim.Snapshot, id sim.OrderID, item sim.ItemKind, amount, deposit int) {
	if snap.Orders == nil {
		snap.Orders = map[sim.OrderID]*sim.Order{}
	}
	created := wrightOrderPublished.Add(-time.Hour)
	snap.Orders[id] = &sim.Order{
		ID: id, State: sim.OrderStateReady, BuyerID: "ezekiel", SellerID: "lewis",
		Item: item, Qty: 1, Amount: amount, Deposit: deposit, ConsumerIDs: []sim.ActorID{"ezekiel"},
		CreatedAt: created, ExpiresAt: created.Add(24 * time.Hour),
	}
}

// huddleUp puts Lewis beside Ezekiel and both in one huddle.
func huddleUp(snap *sim.Snapshot) {
	lewis := snap.Actors["lewis"]
	lewis.Pos = sim.TilePos{X: -90, Y: -126}
	lewis.InsideStructureID = "smithy"
	lewis.CurrentHuddleID = "h1"
	snap.Actors["ezekiel"].CurrentHuddleID = "h1"
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{"lewis": {}, "ezekiel": {}}},
	}
}

func ownerRepairIsWrightsTradeScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return wrightVillageBase(200, 0), "ezekiel", nil
}

func ownerRepairWrightCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 0)
	huddleUp(snap)
	return snap, "ezekiel", nil
}

func ownerRepairBookedWithDepositScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 0)
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 8)
	return snap, "ezekiel", nil
}

func ownerDegradedMendsOwnWithWrightScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(300, 0)
	snap.Actors["ezekiel"].Inventory[sim.NailItemKind] = 5
	return snap, "ezekiel", nil
}

func ownerEquipmentBookedScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(0, 150)
	bookWright(snap, 52, "equipment_service", 10, 0)
	huddleUp(snap)
	return snap, "ezekiel", nil
}

func wrightRepairJobHereWithNailsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 0)
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 0)
	lewis := snap.Actors["lewis"]
	lewis.Pos = sim.WorldPos{X: 320, Y: 320}.Tile() // the Blacksmith's pin, outside
	lewis.Inventory[sim.NailItemKind] = 5
	return snap, "lewis", nil
}

func wrightEquipmentJobInsideWithStoneScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(0, 150)
	bookWright(snap, 52, "equipment_service", 10, 4)
	lewis := snap.Actors["lewis"]
	lewis.Pos = sim.TilePos{X: -90, Y: -126}
	lewis.InsideStructureID = "smithy"
	lewis.Inventory[sim.WhetstoneKind] = 1
	return snap, "lewis", nil
}

// wrightPromisedAtTheInn has Lewis inside the Blacksmith with an equipment order and a
// repair order of Ezekiel's, the stone and the nails, and a job of Hannah's that begins
// in `in`.
func wrightPromisedAtTheInn(in time.Duration) *sim.Snapshot {
	snap := wrightVillageBase(200, 150)
	snap.EquipmentServiceDurationSeconds, snap.StallRepairDurationSeconds = 3600, 900
	bookWright(snap, 51, "equipment_service", 16, 0)
	bookWright(snap, 52, sim.BusinessRepairKind, 16, 0)
	lewis := snap.Actors["lewis"]
	lewis.Pos, lewis.InsideStructureID = sim.TilePos{X: -90, Y: -126}, "smithy"
	lewis.AttributeSlugs = []string{sim.AttrWorker}
	lewis.Acquaintances = map[string]sim.Acquaintance{"Hannah Boggs": {}, "Ezekiel Crane": {}}
	lewis.Inventory[sim.WhetstoneKind], lewis.Inventory[sim.NailItemKind] = 1, 5
	snap.Actors["hannah"] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: "Hannah Boggs", State: sim.StateIdle,
		Pos: sim.TilePos{X: -60, Y: -96}, WorkStructureID: "inn", InsideStructureID: "inn"}
	snap.Structures["inn"] = plainStructure("inn", "Inn")
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{39: {
		ID: 39, WorkerID: "lewis", EmployerID: "hannah", Reward: 8, DurationMin: 240,
		State: sim.LaborStateBooked, StartsAt: snap.PublishedAt.Add(in),
	}}
	return snap
}

func wrightJobsWalkFromPostScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 0)
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 0)
	start, end := 360, 1080
	lewis := snap.Actors["lewis"]
	lewis.Pos = sim.WorldPos{X: 1920, Y: 1920}.Tile()
	lewis.InsideStructureID = "workshop"
	lewis.ScheduleStartMin = &start
	lewis.ScheduleEndMin = &end
	lewis.Inventory[sim.NailItemKind] = 5
	return snap, "lewis", nil
}

func wrightCallBothServicesCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 150)
	huddleUp(snap)
	return snap, "lewis", nil
}

// wrightCallTwoOwnersCopresentScenario is the live 2026-12-06 shape (LLM-1255):
// two owners with work due in the wright's huddle. Before, only the worse one
// (here the Blacksmith) rendered, and the wright sold the other owner his job
// nails when she asked his rate.
func wrightCallTwoOwnersCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(230, 0)
	huddleUp(snap)
	zero := 0
	snap.Actors["hannah"] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Hannah Boggs",
		Role:              "innkeeper",
		State:             sim.StateIdle,
		Pos:               sim.TilePos{X: -90, Y: -126},
		WorkStructureID:   "inn",
		InsideStructureID: "smithy",
		CurrentHuddleID:   "h1",
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{},
	}
	snap.Huddles["h1"].Members["hannah"] = struct{}{}
	snap.Structures["inn"] = plainStructure("inn", "Inn")
	snap.VillageObjects["inn"] = &sim.VillageObject{ID: "inn", DisplayName: "Inn", Pos: sim.WorldPos{X: 640, Y: 320},
		OwnerActorID: "hannah", Tags: []string{sim.TagBusiness, "lodging"}, Wear: 200,
		LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	return snap, "lewis", nil
}

func wrightRepairJobShortNailsOwnerSellsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := wrightVillageBase(200, 0)
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 0)
	huddleUp(snap)
	ezekiel := snap.Actors["ezekiel"]
	ezekiel.Inventory[sim.NailItemKind] = 10
	ezekiel.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: sim.NailItemKind, Source: sim.RestockSourceProduce, Max: 20},
	}}
	snap.Recipes[sim.NailItemKind] = &sim.ItemRecipe{OutputItem: sim.NailItemKind, OutputQty: 5, RateQty: 5,
		RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2}
	snap.Actors["lewis"].Inventory[sim.NailItemKind] = 2
	snap.Actors["lewis"].Coins = 20
	return snap, "lewis", nil
}

// withBoards makes a repair in snap take 2 boards, at the live prices, and adds Jotham
// Garrick, who saws and sells them at the Sawmill (LLM-1528).
func withBoards(snap *sim.Snapshot) {
	zero := 0
	snap.StallBoardsPerRepair = 2
	snap.ItemKinds[sim.BoardItemKind] = &sim.ItemKindDef{Name: sim.BoardItemKind, DisplayLabel: "Board",
		DisplayLabelSingular: "board", DisplayLabelPlural: "boards", Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}}
	snap.Recipes[sim.BoardItemKind] = &sim.ItemRecipe{OutputItem: sim.BoardItemKind, OutputQty: 4, RateQty: 2, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3}
	snap.Recipes[sim.BusinessRepairKind].RetailPrice = 22
	snap.Structures["sawmill"] = plainStructure("sawmill", "Sawmill")
	snap.VillageObjects["sawmill"] = &sim.VillageObject{ID: "sawmill", DisplayName: "Sawmill", Pos: sim.WorldPos{X: 1000, Y: 1000},
		OwnerActorID: "jotham", Tags: []string{sim.TagBusiness, sim.TagSawmill}, LoiterOffsetX: &zero, LoiterOffsetY: &zero}
	snap.Actors["jotham"] = &sim.ActorSnapshot{Kind: sim.KindNPCShared, DisplayName: "Jotham Garrick", Role: "sawyer", State: sim.StateIdle,
		Pos: sim.WorldPos{X: 1000, Y: 1000}.Tile(), WorkStructureID: "sawmill", InsideStructureID: "sawmill", Needs: map[sim.NeedKey]int{},
		Inventory:     map[sim.ItemKind]int{sim.BoardItemKind: 12},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{{Item: sim.BoardItemKind, Source: sim.RestockSourceProduce, Max: 20}}}}
}

func wrightRepairJobShortBoardsScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, id, warrants := wrightRepairJobHereWithNailsScenario()
	withBoards(snap)
	snap.Actors["lewis"].Inventory[sim.BoardItemKind] = 1
	snap.Actors["lewis"].Coins = 20
	return snap, id, warrants
}

// TestWrightServiceGoldenTokens pins each LLM-1092 scenario by its
// load-bearing tokens, beneath the byte goldens, so a wording drift that keeps
// the meaning still fails loudly when it drops the part the model acts on.
func TestWrightServiceGoldenTokens(t *testing.T) {
	cases := []struct {
		name    string
		build   func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)
		want    []string
		notWant []string
	}{
		{"owner trade", ownerRepairIsWrightsTradeScenario,
			[]string{"## Repairs to your business", "that is the wright's trade here, not yours", "It will keep until the wright calls."},
			[]string{"## Your business\n", "repair tool", "## Nails to mend your business"}},
		{"owner co-present", ownerRepairWrightCopresentScenario,
			[]string{`pay_with_item (seller "Lewis Walker", item "business_repair", qty 1`, "The rate is his to name"},
			[]string{"## Your business\n", "16 coins"}},
		{"owner booked", ownerRepairBookedWithDepositScenario,
			[]string{"It is in hand: you have paid Lewis Walker", "The 8 coins still owed will be taken from your purse when the work is done — as much of it as you have then.",
				"Lewis Walker owes you the work to mend the Blacksmith — he will come and do it; you need not be there"},
			[]string{"pay_with_item (seller", "owes you 1", "when you collect"}},
		{"owner degraded", ownerDegradedMendsOwnWithWrightScenario,
			[]string{"## Your business\n", "use the repair tool now"},
			[]string{"## Repairs to your business"}},
		{"owner equipment booked", ownerEquipmentBookedScenario,
			[]string{"## Your equipment", "It is in hand: you have paid Lewis Walker"},
			[]string{"have him see to it"}},
		{"wright repair here", wrightRepairJobHereWithNailsScenario,
			[]string{"- #51: mend the Blacksmith for Ezekiel Crane", "start mending it now (repair)"},
			[]string{"service_equipment", "## Orders to deliver"}},
		{"wright equipment inside", wrightEquipmentJobInsideWithStoneScenario,
			[]string{"- #52: service the bellows and anvil inside the Blacksmith", "up to 6 coins still to come from Ezekiel Crane",
				"(service_equipment)", "It is a long job"},
			[]string{"(repair)", "## Orders to deliver"}},
		{"wright walk from post", wrightJobsWalkFromPostScenario,
			[]string{`move_to "Blacksmith"`, "your trade is done at your customers' places"},
			[]string{"(repair)", "stay and look after your work"}},
		{"wright call both", wrightCallBothServicesCopresentScenario,
			[]string{"You're with Ezekiel Crane now", "the bellows and anvil at the Blacksmith are due for your attention",
				"the Blacksmith itself is worn and wants mending", "Offer your work — tell them your rate (speak)."},
			[]string{"Work you've been paid for"}},
		{"wright call two owners", wrightCallTwoOwnersCopresentScenario,
			[]string{"You're with Ezekiel Crane now, and the Blacksmith itself is worn and wants mending.",
				"Hannah Boggs is here too, and the Inn itself is worn and wants mending.",
				"Offer your work — tell them your rate (speak)."},
			[]string{"Work you've been paid for"}},
		{"wright short nails", wrightRepairJobShortNailsOwnerSellsScenario,
			[]string{"it takes 5 nails, and you have 2", "You're short of nails for the work you've taken on"},
			[]string{"(repair)"}},
		{"wright short boards", wrightRepairJobShortBoardsScenario,
			[]string{"it takes 5 nails and 2 boards, and you have 1 of the 2 boards", "You're short of boards for the work you've taken on", "buy from Sawmill (destination: sawmill)"},
			[]string{"(repair)", "short of nails"}},
	}
	for _, c := range cases {
		out := renderScenario(perceptionScenario{build: c.build})
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: prompt lacks %q:\n%s", c.name, w, out)
			}
		}
		for _, nw := range c.notWant {
			if strings.Contains(out, nw) {
				t.Errorf("%s: prompt carries %q:\n%s", c.name, nw, out)
			}
		}
	}
}

// TestGoldensNoOwnerRepairInTheWrightsWindow — LLM-1092 decision 2,
// cross-scenario: wherever the subject's own business is worn into the window
// where mending is the wright's paid work, neither the owner's repair cue (which
// gates the repair tool) nor the off-post nail errand renders — StartRepair
// refuses the owner there, and a tool shown would be a tool refused. Vacuity
// guarded on the matrix holding such an owner.
func TestGoldensNoOwnerRepairInTheWrightsWindow(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		stall := sim.OwnedWearableStall(snap.VillageObjects, actorID)
		if !repairIsWrightsWork(snap, stall) {
			continue
		}
		seen++
		p := Build(snap, actorID, warrants)
		if p.StallRepair != nil {
			t.Errorf("scenario %q: the owner's repair cue (and the repair tool) renders in the wright's window", sc.name)
		}
		if p.StallRepairBuy != nil {
			t.Errorf("scenario %q: the nail errand renders in the wright's window", sc.name)
		}
	}
	if seen == 0 {
		t.Fatal("no scenario has an owner in the wright's window — the invariant is vacuous (LLM-1092)")
	}
}

// TestGoldensWrightStartLineIffTool — LLM-1092, cross-scenario: the rounds
// cue names service_equipment exactly when WrightRounds.StartsEquipment (the
// tool gate's signal), and its "(repair)" start line exactly when
// StartsRepair — so the tool and the line that tells him to use it appear
// together. Vacuity guarded on both arms.
func TestGoldensWrightStartLineIffTool(t *testing.T) {
	equip, repair := 0, 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		p := Build(snap, actorID, warrants)
		var b strings.Builder
		renderWrightRounds(&b, p.WrightRounds)
		out := b.String()
		if got, want := strings.Contains(out, "(service_equipment)"), p.WrightRounds.StartsEquipment(); got != want {
			t.Errorf("scenario %q: service_equipment line=%v, StartsEquipment=%v:\n%s", sc.name, got, want, out)
		}
		if got, want := strings.Contains(out, "start mending it now (repair)"), p.WrightRounds.StartsRepair(); got != want {
			t.Errorf("scenario %q: repair start line=%v, StartsRepair=%v:\n%s", sc.name, got, want, out)
		}
		if p.WrightRounds.StartsEquipment() {
			equip++
		}
		if p.WrightRounds.StartsRepair() {
			repair++
		}
	}
	if equip == 0 || repair == 0 {
		t.Fatalf("start-line coverage: equipment %d, repair %d — the invariant is vacuous on an arm (LLM-1092)", equip, repair)
	}
}

// TestGoldensServiceOrdersNeverInOrdersToDeliver — LLM-1092, cross-scenario:
// a wright's service order is done on site, never handed over, so it never
// joins the seller's "## Orders to deliver" (which offers deliver_order).
func TestGoldensServiceOrdersNeverInOrdersToDeliver(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		for _, o := range snap.Orders {
			if o != nil && o.SellerID == actorID && isWrightServiceOrderSnap(snap, o) {
				seen++
			}
		}
		p := Build(snap, actorID, warrants)
		for _, ov := range p.PendingDeliveriesFromMe {
			if _, ok := sim.WrightServiceOf(snap.ItemKinds, ov.Item); ok {
				t.Errorf("scenario %q: service order #%d is listed to deliver", sc.name, uint64(ov.ID))
			}
		}
	}
	if seen == 0 {
		t.Fatal("no scenario has a wright holding a service order — the invariant is vacuous (LLM-1092)")
	}
}

// code_review round 1: a Ready order past its deadline (not yet swept), or one
// whose business no longer needs the work, is not a job — no job line, no start
// line, so no tool the command would refuse.
func TestWrightRounds_StaleOrdersAreNotJobs(t *testing.T) {
	expired, _, _ := wrightRepairJobHereWithNailsScenario()
	expired.Orders[51].ExpiresAt = wrightOrderPublished.Add(-time.Minute)
	mended, _, _ := wrightRepairJobHereWithNailsScenario()
	mended.VillageObjects["smithy"].Wear = 0
	for name, snap := range map[string]*sim.Snapshot{"expired": expired, "mended": mended} {
		p := Build(snap, "lewis", nil)
		if p.WrightRounds.StartsRepair() {
			t.Errorf("%s: start line offered for a job the command refuses", name)
		}
		if p.WrightRounds != nil && len(p.WrightRounds.Jobs) > 0 {
			t.Errorf("%s: stale order listed as a job: %+v", name, p.WrightRounds.Jobs)
		}
	}
	// A business that degrades without being mended keeps its paid job.
	degraded, _, _ := wrightRepairJobHereWithNailsScenario()
	degraded.VillageObjects["smithy"].Wear = 300
	if p := Build(degraded, "lewis", nil); !p.WrightRounds.StartsRepair() {
		t.Error("degraded, unmended business: the paid repair must still start")
	}
}

// code_review round 1: on a turn pay_with_item is not offered, neither owner
// cue names it — the rate talk stays, the call goes.
func TestOwnerServiceCuesHonourPayAvailability(t *testing.T) {
	for _, pay := range []PayAvailability{PayWalking, PayWithheld} {
		var b strings.Builder
		renderBusinessRepairService(&b, &BusinessRepairServiceView{Business: "Blacksmith", WrightName: "Lewis Walker",
			ServiceItem: sim.BusinessRepairKind, Pay: pay})
		renderEquipmentService(&b, &EquipmentServiceView{Business: "Blacksmith", Gear: "bellows and anvil",
			WrightName: "Lewis Walker", ServiceItem: "equipment_service", Pay: pay})
		out := b.String()
		if strings.Contains(out, "pay_with_item") {
			t.Errorf("pay %v: an owner cue names pay_with_item:\n%s", pay, out)
		}
		if strings.Count(out, "The rate is his to name") != 2 {
			t.Errorf("pay %v: the rate talk is gone:\n%s", pay, out)
		}
	}
	// markPay reaches both views.
	p := Payload{BusinessRepairService: &BusinessRepairServiceView{}, EquipmentService: &EquipmentServiceView{}}
	markPay(&p, PayWithheld)
	if p.BusinessRepairService.Pay != PayWithheld || p.EquipmentService.Pay != PayWithheld {
		t.Error("markPay does not stamp the owner service views")
	}
}

// code_review round 1: a job short of a material no one can sell does not hold
// up a job elsewhere he has everything for — he is sent to that one.
func TestWrightRounds_BlockedShortageDoesNotStallAStockedJob(t *testing.T) {
	snap := wrightVillageBase(200, 150)
	bookWright(snap, 51, sim.BusinessRepairKind, 16, 0) // nails: none to be had
	bookWright(snap, 52, "equipment_service", 10, 0)    // stone: in hand
	lewis := snap.Actors["lewis"]
	lewis.Inventory[sim.WhetstoneKind] = 1
	p := Build(snap, "lewis", nil)
	v := p.WrightRounds
	if v == nil || v.WalkTo == nil || v.WalkTo.OrderID != 52 {
		t.Fatalf("want a walk to the equipment job #52, got %+v", v)
	}
	var b strings.Builder
	renderWrightRounds(&b, v)
	if !strings.Contains(b.String(), `move_to "Blacksmith"`) {
		t.Errorf("no walk line to the stocked job:\n%s", b.String())
	}
}

// code_review round 1: with a selling trader at his shop who carries the
// stone, the at-post line does not send the wright out for supplies the rounds
// tell him to buy here.
func TestWrightAtPost_TraderHereIsNotASupplyErrand(t *testing.T) {
	snap, actorID, warrants := wrightViewsPeddlerScenario()
	start, end := 360, 1080
	keeper := snap.Actors[actorID]
	keeper.ScheduleStartMin = &start
	keeper.ScheduleEndMin = &end
	addStoneSmith(snap, 2)
	p := Build(snap, actorID, warrants)
	if p.WrightRounds == nil || p.WrightRounds.Short == nil || !p.WrightRounds.Short.TraderHasMaterial {
		t.Fatalf("fixture: want the trader arm, got %+v", p.WrightRounds)
	}
	if p.DutySteer != nil && p.DutySteer.SupplyErrand && !p.Restocking.HasWalkToSupplier() {
		t.Error("the at-post line sends him out for a stone the trader here sells")
	}
}

// code_review round 1: a service order whose business can no longer be
// resolved still reads as owed work on the buyer's page, never as goods.
func TestServiceOrderLineWithoutBusiness(t *testing.T) {
	snap, actorID, warrants := ownerRepairBookedWithDepositScenario()
	delete(snap.VillageObjects, "smithy")
	out := renderScenario(perceptionScenario{build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		return snap, actorID, warrants
	}})
	if strings.Contains(out, "owes you 1") || strings.Contains(out, "when you collect") {
		t.Errorf("service order reads as goods:\n%s", out)
	}
	if !strings.Contains(out, "owes you the work you paid for") {
		t.Errorf("service order line lacks the work wording:\n%s", out)
	}
}

// code_review round 2: where his own worn workshop's pin overlaps the
// customer's, "repair" mends his own first (StartRepair), so the rounds do not
// offer the paid job's start line there.
func TestWrightRounds_OwnWornWorkshopAtSharedPinWins(t *testing.T) {
	snap, actorID, warrants := wrightRepairJobHereWithNailsScenario()
	ws := snap.VillageObjects["workshop"]
	ws.Pos = sim.WorldPos{X: 320, Y: 320} // the Blacksmith's pin
	ws.Wear = 200
	p := Build(snap, actorID, warrants)
	if p.WrightRounds.StartsRepair() {
		t.Error("rounds offer the paid repair where repair would mend his own workshop")
	}
}

// code_review round 2: a co-present seller who cannot sell (no stock, no
// coin, dead-ended terms) is no more a way to buy than none — a stocked job
// elsewhere wins.
func TestWrightRounds_BlockedCoPresentSellerDoesNotStallAStockedJob(t *testing.T) {
	v := &WrightMaterialBuyView{CoPresentSeller: "Ezekiel Crane", Block: copresentBuyBlockedNoStock}
	if v.buyable() {
		t.Error("a seller with no stock counts as a way to buy")
	}
	v = &WrightMaterialBuyView{CoPresentSeller: "Ezekiel Crane", PendingOffer: true}
	if !v.buyable() {
		t.Error("a pending offer to a co-present seller is a purchase under way")
	}
	v = &WrightMaterialBuyView{CoPresentSeller: "Ezekiel Crane", SellerStock: 3}
	if !v.buyable() {
		t.Error("a seller who can sell does not count")
	}
}
