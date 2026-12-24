package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// equipment_service_golden_test.go — golden scenarios + cross-scenario
// invariants for the LLM-648 wright's trade: the owner-side "## Your
// equipment" due cue (standing fact alone; act-now imperative with the wright
// co-present) and the wright-side "## Your trade" rounds steer (resupply /
// walk-to / co-present offer). Registered into perceptionScenarios so
// TestPerceptionGoldens covers them and the terminal-verb invariant sweeps
// their imperatives.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "owner_equipment_due",
			summary: "LLM-648: Joseph's mill has accrued past the due threshold with no wright around. " +
				"'## Your equipment' renders the standing fact (millstones want the wright's attention) and no " +
				"imperative — it keeps until the wright calls.",
			build: ownerEquipmentDueScenario,
		},
		perceptionScenario{
			name: "owner_equipment_wright_copresent",
			summary: "LLM-648: same due mill, but Lewis the wright shares the huddle. The cue escalates to the " +
				"act-now imperative naming pay_with_item (seller Lewis, item equipment_service). It names NO rate (LLM-984): " +
				"the rate is the wright's to say, and the owner asks him for it if he has not.",
			build: ownerEquipmentWrightCopresentScenario,
		},
		perceptionScenario{
			name: "wright_rounds_walk",
			summary: "LLM-648: Lewis, stone in hand, with the mill long past due across the village. '## Your " +
				"trade' steers the walk (move_to the mill's label, with a bearing) to offer Joseph his service.",
			build: wrightRoundsWalkScenario,
		},
		perceptionScenario{
			name: "wright_rounds_copresent",
			summary: "LLM-648: Lewis co-present with Joseph, mill due. '## Your trade' switches to the offer " +
				"imperative (speak — name the rate); the owner's own cue carries the pay half of the deal.",
			build: wrightRoundsCopresentScenario,
		},
		perceptionScenario{
			name: "wright_no_stone",
			summary: "LLM-648/717/1092: Joseph has paid Lewis to service the mill (an open order), and Lewis holds no " +
				"whetstone. The rounds list the job and the stone it lacks. No one in the village holds a stone, so the " +
				"buy line names nobody and gives no destination — 'Nobody in the village has whetstones to sell just now'.",
			build: wrightNoStoneScenario,
		},
		perceptionScenario{
			name: "wright_no_stone_smith_stocked",
			summary: "LLM-717/1092: Lewis at his own workshop, on shift, with the paid mill job and no stone; Ezekiel holds " +
				"two at the Blacksmith. The rounds line names the Blacksmith walk-to bullet (destination: smithy) — the same " +
				"supplier '## Restocking' resolves — and the at-post steer takes its step-out form, not the bare 'stay'.",
			build: wrightNoStoneSmithStockedScenario,
		},
		perceptionScenario{
			name: "wright_no_stone_worn_workshop",
			summary: "LLM-717: as wright_no_stone_smith_stocked, but Lewis's workshop is worn past the degrade line, so " +
				"'## Restocking' is suppressed (LLM-304/608 — whetstone is not a production input). The rounds line " +
				"alone carries the Blacksmith walk-to bullet, and alone turns the at-post steer to its step-out form.",
			build: wrightNoStoneWornWorkshopScenario,
		},
		perceptionScenario{
			name: "wright_no_stone_smith_copresent",
			summary: "LLM-717: Lewis out of stone, standing in the Blacksmith in company with Ezekiel, who holds two. " +
				"The rounds line issues the co-present pay_with_item buy (seller Ezekiel Crane, item whetstone, qty up to 1).",
			build: wrightNoStoneSmithCopresentScenario,
		},
		perceptionScenario{
			name: "wright_no_stone_smith_blocked",
			summary: "LLM-717: Ezekiel holds stones, but Lewis has no coin and no spare goods — the supplier is blocked " +
				"(no means). The rounds line names nobody and gives no destination: no way to buy one just now.",
			build: wrightNoStoneSmithBlockedScenario,
		},
		perceptionScenario{
			name: "wright_copresent_no_odd_job_bid",
			summary: "LLM-651: Lewis — a worker who takes odd jobs, acquainted with Joseph — co-present with him " +
				"while the mill is due. The rounds cue's offer imperative stands ALONE: no solicit_work affordance " +
				"(live, the odd-job bid landed first and Moses paid for the blades and barrow twice). The control " +
				"twin wright_copresent_mill_not_due keeps the bid.",
			build: wrightCopresentNoOddJobBidScenario,
		},
		perceptionScenario{
			name: "wright_copresent_mill_not_due",
			summary: "LLM-651 control: the same Lewis and Joseph with the mill under the threshold. No rounds cue, " +
				"so the ordinary solicit_work affordance renders — the fixture can tell the two apart.",
			build: wrightCopresentMillNotDueScenario,
		},
		perceptionScenario{
			name: "well_off_wright_no_odd_job_bid",
			summary: "LLM-1345, the live scene: Lewis, 170 coins in his purse and a workshop of his own, peckish, in the " +
				"Blacksmith with Ezekiel at 07:07, before his shift. No business there is due for his service, so no rounds " +
				"cue hides the odd-job bid; the coin ceiling does. No solicit_work affordance (live, he took a four-hour job " +
				"for 4 coins and a flask of water).",
			build: wellOffWrightNoOddJobBidScenario,
		},
		perceptionScenario{
			name: "owner_wright_copresent_not_hireable",
			summary: "LLM-651 owner side: Joseph, acquainted with Lewis the odd-jobbing wright, mill due, Lewis " +
				"co-present. '## Your equipment' carries the pay_with_item imperative and the offer_work cue does " +
				"NOT name Lewis. The control twin owner_wright_copresent_mill_not_due names him.",
			build: ownerWrightCopresentNotHireableScenario,
		},
		perceptionScenario{
			name: "owner_wright_copresent_mill_not_due",
			summary: "LLM-651 control: the same pair with the mill under the threshold. No equipment cue, so Lewis " +
				"is an ordinary hand and the offer_work cue names him.",
			build: ownerWrightCopresentMillNotDueScenario,
		},
		perceptionScenario{
			name: "wright_working_for_due_owner",
			summary: "LLM-651 (code_review): Lewis is mid-job for Joseph — an odd-job contract minted before the " +
				"mill came due — and co-present with him. The labor coda pins him; no rounds cue, no solicit_work. " +
				"The rounds resume when the contract settles.",
			build: wrightWorkingForDueOwnerScenario,
		},
		perceptionScenario{
			name: "owner_with_wright_on_the_job",
			summary: "LLM-651 (code_review): Joseph with Lewis mid-job for him and the mill due. '## Your equipment' " +
				"stays the standing fact — no pay_with_item imperative beside 'don't pay again by hand' — and the " +
				"offer_work cue does not name him. The service keeps until the contract settles.",
			build: ownerWithWrightOnTheJobScenario,
		},
		perceptionScenario{
			name: "wright_rounds_copresent_stone_dear",
			summary: "LLM-984: Lewis co-present with Joseph, mill due, and his stones have lately cost him 7 coins " +
				"against a catalog 4 while the work brought him about 8. The rounds cue states the stone's cost and " +
				"the recent rate, then the ask LAST: 13 coins or more (stone 7 + the catalog margin 6).",
			build: wrightRoundsCopresentStoneDearScenario,
		},
		perceptionScenario{
			name: "wright_rounds_walk_stone_dear",
			summary: "LLM-984: the same dear stones with the mill across the village and no service sale on record. " +
				"The walk steer carries the cost and the ask (no recent-rate clause) so he arrives with his rate in mind.",
			build: wrightRoundsWalkStoneDearScenario,
		},
	)
}

// equipmentScenarioBase builds the shared snapshot: Joseph owning a due mill,
// Lewis working the wright-tagged workshop, catalog + recipe for the service.
// millUse and lewisStones vary per scenario; huddle "" leaves everyone apart.
func equipmentScenarioBase(millUse, lewisStones int, huddle sim.HuddleID) (*sim.Snapshot, map[sim.ActorID]*sim.ActorSnapshot) {
	now := 600 // 10:00 daytime
	joseph := &sim.ActorSnapshot{
		Kind:               sim.KindNPCShared,
		DisplayName:        "Joseph Scott",
		Role:               "miller",
		State:              sim.StateIdle,
		Pos:                sim.VillageTile{X: -20, Y: -72}.Grid(),
		WorkStructureID:    "mill",
		InsideStructureID:  "mill",
		CurrentHuddleID:    huddle,
		Coins:              600,
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "miller"},
	}
	lewis := &sim.ActorSnapshot{
		Kind:            sim.KindNPCShared,
		DisplayName:     "Lewis Walker",
		Role:            "wright",
		State:           sim.StateIdle,
		Pos:             sim.VillageTile{X: -19, Y: -72}.Grid(),
		WorkStructureID: "workshop",
		CurrentHuddleID: huddle,
		Coins:           24,
		Needs:           map[sim.NeedKey]int{},
		Inventory:       map[sim.ItemKind]int{},
	}
	if lewisStones > 0 {
		lewis.Inventory[sim.WhetstoneKind] = lewisStones
	}
	actors := map[sim.ActorID]*sim.ActorSnapshot{"joseph": joseph, "lewis": lewis}
	snap := &sim.Snapshot{
		LocalMinuteOfDay:             &now,
		NeedThresholds:               sim.NeedThresholds{},
		EquipmentServiceDueThreshold: 100,
		Actors:                       actors,
		Structures: map[sim.StructureID]*sim.Structure{
			"mill":     plainStructure("mill", "The Mill"),
			"workshop": plainStructure("workshop", "Lewis's Workshop"),
		},
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"mill": {ID: "mill", Pos: sim.WorldPos{X: 320, Y: 320}, OwnerActorID: "joseph",
				Tags: []string{sim.TagBusiness, sim.TagWholesaler}, EquipmentUse: millUse},
			"workshop": {ID: "workshop", Pos: sim.WorldPos{X: 328, Y: 320}, OwnerActorID: "lewis",
				Tags: []string{sim.TagBusiness, sim.TagWright}},
		},
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"equipment_service": {Name: "equipment_service", DisplayLabel: "Equipment service",
				Capabilities: []string{"service", sim.CapabilityEquipmentService}},
			sim.WhetstoneKind: {Name: sim.WhetstoneKind, DisplayLabel: "Whetstone",
				DisplayLabelSingular: "whetstone", DisplayLabelPlural: "whetstones"},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"equipment_service": {WholesalePrice: 6, RetailPrice: 10},
			sim.WhetstoneKind: {OutputItem: sim.WhetstoneKind, OutputQty: 1, RateQty: 1,
				RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4},
		},
	}
	if huddle != "" {
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{
			huddle: {Members: map[sim.ActorID]struct{}{"joseph": {}, "lewis": {}}},
		}
	}
	return snap, actors
}

func ownerEquipmentDueScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(120, 2, "")
	// No wright around: Lewis stays across the village, out of any huddle.
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	return snap, "joseph", nil
}

func ownerEquipmentWrightCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := equipmentScenarioBase(120, 2, "h1")
	return snap, "joseph", nil
}

func wrightRoundsWalkScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(200, 2, "")
	// Lewis far from the mill so the steer carries a bearing.
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	return snap, "lewis", nil
}

func wrightRoundsCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := equipmentScenarioBase(150, 2, "h1")
	return snap, "lewis", nil
}

func wrightNoStoneScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(150, 0, "")
	addOpenServiceOrder(snap, "equipment_service", 0)
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	return snap, "lewis", nil
}

// wrightOrderPublished is the render clock the open-order fixtures pin, so the
// "if it isn't done within N hours" clause is stable.
var wrightOrderPublished = time.Date(2026, time.December, 2, 10, 0, 0, 0, time.UTC)

// addOpenServiceOrder books Joseph's mill with Lewis as an open order for the
// given service item (LLM-1092): a sale that is done later on site. deposit 0
// is a full prepay of 10; a positive deposit leaves the rest as the balance.
// The order was struck an hour before the render clock, with the day-long window.
func addOpenServiceOrder(snap *sim.Snapshot, item sim.ItemKind, deposit int) {
	if snap.Orders == nil {
		snap.Orders = map[sim.OrderID]*sim.Order{}
	}
	snap.PublishedAt = wrightOrderPublished
	created := wrightOrderPublished.Add(-time.Hour)
	snap.Orders[41] = &sim.Order{
		ID: 41, State: sim.OrderStateReady, BuyerID: "joseph", SellerID: "lewis",
		Item: item, Qty: 1, Amount: 10, Deposit: deposit, ConsumerIDs: []sim.ActorID{"joseph"},
		CreatedAt: created, ExpiresAt: created.Add(24 * time.Hour),
	}
}

// addStoneSmith gives the equipment fixture a whetstone supply (LLM-717):
// Ezekiel making stones at the Blacksmith with `stones` on hand, and Lewis's
// live `{whetstone, buy, cap 4}` restock entry, so "## Restocking" runs the
// same finder the rounds line does.
func addStoneSmith(snap *sim.Snapshot, stones int) {
	snap.Actors["ezekiel"] = &sim.ActorSnapshot{
		Kind:              sim.KindNPCShared,
		DisplayName:       "Ezekiel Crane",
		Role:              "blacksmith",
		State:             sim.StateIdle,
		Pos:               sim.VillageTile{X: 0, Y: -52}.Grid(),
		WorkStructureID:   "smithy",
		InsideStructureID: "smithy",
		Coins:             40,
		Needs:             map[sim.NeedKey]int{},
		Inventory:         map[sim.ItemKind]int{sim.WhetstoneKind: stones},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: sim.WhetstoneKind, Source: sim.RestockSourceProduce, Max: 4},
		}},
	}
	snap.Structures["smithy"] = plainStructure("smithy", "Blacksmith")
	snap.VillageObjects["smithy"] = &sim.VillageObject{ID: "smithy", Pos: sim.WorldPos{X: 480, Y: 480},
		OwnerActorID: "ezekiel", Tags: []string{sim.TagBusiness}}
	snap.Recipes[sim.WhetstoneKind] = &sim.ItemRecipe{OutputItem: sim.WhetstoneKind, OutputQty: 1, RateQty: 1,
		RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4}
	snap.Actors["lewis"].RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: sim.WhetstoneKind, Source: sim.RestockSourceBuy, Max: 4},
	}}
	snap.RestockReorderPct = 25
}

func wrightNoStoneSmithStockedScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(150, 0, "")
	addStoneSmith(snap, 2)
	addOpenServiceOrder(snap, "equipment_service", 0)
	// At his own workshop on shift, so the at-post steer must reconcile with
	// the walk-to bullet (LLM-491).
	start, end := 360, 1080
	actors["lewis"].InsideStructureID = "workshop"
	actors["lewis"].ScheduleStartMin = &start
	actors["lewis"].ScheduleEndMin = &end
	return snap, "lewis", nil
}

func wrightNoStoneWornWorkshopScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actorID, warrants := wrightNoStoneSmithStockedScenario()
	snap.StallWearRepairThreshold = 180
	snap.StallWearDegradeThreshold = 270
	snap.StallDegradedProducePct = 50
	snap.StallNailsPerRepair = 5
	snap.VillageObjects["workshop"].Wear = 300
	snap.Actors[actorID].Inventory["nail"] = 6
	return snap, actorID, warrants
}

func wrightNoStoneSmithCopresentScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(150, 0, "")
	addStoneSmith(snap, 2)
	addOpenServiceOrder(snap, "equipment_service", 0)
	lewis := actors["lewis"]
	lewis.Pos = sim.VillageTile{X: 1, Y: -52}.Grid()
	lewis.InsideStructureID = "smithy"
	lewis.CurrentHuddleID = "h3"
	snap.Actors["ezekiel"].CurrentHuddleID = "h3"
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		"h3": {ID: "h3", Members: map[sim.ActorID]struct{}{"lewis": {}, "ezekiel": {}}},
	}
	return snap, "lewis", nil
}

func wrightNoStoneSmithBlockedScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(150, 0, "")
	addStoneSmith(snap, 2)
	addOpenServiceOrder(snap, "equipment_service", 0)
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	actors["lewis"].Coins = 0
	return snap, "lewis", nil
}

// TestWrightNoStoneLineFollowsSupply pins the LLM-717 arms by their load-bearing
// tokens: each supply state renders its own line, and only the walk-to arm
// carries a destination. Since LLM-1092 the line belongs to a paid job that
// lacks its stone, so every fixture carries the open mill order.
func TestWrightNoStoneLineFollowsSupply(t *testing.T) {
	cases := []struct {
		name  string
		build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)
		want  string
		dest  bool
	}{
		{"nobody", wrightNoStoneScenario, "Nobody in the village has whetstones to sell just now — the work waits until some come in.", false},
		{"walk-to", wrightNoStoneSmithStockedScenario, "  - buy from Blacksmith (destination: smithy)", true},
		{"co-present", wrightNoStoneSmithCopresentScenario, "Ezekiel Crane is here with you and sells them — get them before you go to the work.", false},
		{"co-present-worn", wrightNoStoneSmithCopresentWornScenario, `call pay_with_item with seller "Ezekiel Crane", item "whetstone", a qty up to 1`, false},
		{"blocked", wrightNoStoneSmithBlockedScenario, "You have no way to buy them just now — the work waits until you can.", false},
		{"peddler", wrightViewsPeddlerScenario, "The trader here has whetstones — buy them from him before you go to the work.", false},
	}
	for _, c := range cases {
		snap, actorID, warrants := c.build()
		p := Build(snap, actorID, warrants)
		var b strings.Builder
		renderWrightRounds(&b, p.WrightRounds)
		got := b.String()
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: rounds line lacks %q:\n%s", c.name, c.want, got)
		}
		if has := strings.Contains(got, "(destination: "); has != c.dest {
			t.Errorf("%s: destination present=%v, want %v:\n%s", c.name, has, c.dest, got)
		}
		if c.name != "walk-to" && strings.Contains(got, "Blacksmith") {
			t.Errorf("%s: a line with no buy path names the smith (LLM-301):\n%s", c.name, got)
		}
		// One pay_with_item per seller and item on the page: the rounds line
		// carries its own only when Restocking does not (code_review).
		if strings.Contains(got, "pay_with_item") && p.Restocking.carriesCoPresentBuy(sim.WhetstoneKind, p.WrightRounds.Short.CoPresentSeller) {
			t.Errorf("%s: rounds repeats the co-present buy Restocking already renders:\n%s", c.name, got)
		}
	}
}

// wrightNoStoneSmithCopresentWornScenario: the co-present scenario with Lewis's
// workshop worn past the degrade line, so Restocking is suppressed and the
// rounds line keeps its own pay_with_item.
func wrightNoStoneSmithCopresentWornScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actorID, warrants := wrightNoStoneSmithCopresentScenario()
	snap.StallWearRepairThreshold = 180
	snap.StallWearDegradeThreshold = 270
	snap.StallDegradedProducePct = 50
	snap.StallNailsPerRepair = 5
	snap.VillageObjects["workshop"].Wear = 300
	snap.Actors[actorID].Inventory["nail"] = 6
	return snap, actorID, warrants
}

// TestGoldensWrightStoneSellersMatchRestocking — LLM-717 cross-scenario
// invariant: wherever the rounds line and "## Restocking" both resolve
// whetstone suppliers, they name the same destinations. The walk-to scenario
// keeps it non-vacuous.
func TestGoldensWrightStoneSellersMatchRestocking(t *testing.T) {
	compared := 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		p := Build(snap, actorID, warrants)
		if !p.WrightRounds.HasWalkToSupplier() || p.Restocking == nil {
			continue
		}
		found := false
		for _, it := range p.Restocking.Items {
			if it.Kind != sim.WhetstoneKind {
				continue
			}
			found = true
			compared++
			if got, want := vendorIDs(p.WrightRounds.Short.Vendors), vendorIDs(it.Vendors); got != want {
				t.Errorf("scenario %q: rounds names %s, Restocking names %s", sc.name, got, want)
			}
		}
		if !found {
			t.Errorf("scenario %q: rounds names whetstone suppliers but Restocking renders no whetstone line", sc.name)
		}
	}
	if compared == 0 {
		t.Fatal("no scenario renders both whetstone lists — the invariant is vacuous (LLM-717)")
	}
}

func vendorIDs(vs []RestockVendor) string {
	ids := make([]string, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, string(v.StructureID))
	}
	return strings.Join(ids, ",")
}

// oddJobWrightPair gives the base fixture the two facts the labor cues key on
// (LLM-651): Lewis takes odd jobs (AttrWorker), and the pair know each other by
// name, so the solicit cue could name Joseph and the offer_work cue could name
// Lewis. Both share huddle h1. millUse decides whether the service is due.
func oddJobWrightPair(millUse int) (*sim.Snapshot, map[sim.ActorID]*sim.ActorSnapshot) {
	snap, actors := equipmentScenarioBase(millUse, 2, "h1")
	actors["lewis"].AttributeSlugs = []string{sim.AttrWorker}
	actors["lewis"].Acquaintances = map[string]sim.Acquaintance{"Joseph Scott": {}}
	actors["joseph"].Acquaintances = map[string]sim.Acquaintance{"Lewis Walker": {}}
	return snap, actors
}

func wrightCopresentNoOddJobBidScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := oddJobWrightPair(150)
	return snap, "lewis", nil
}

func wrightCopresentMillNotDueScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := oddJobWrightPair(50)
	return snap, "lewis", nil
}

// wellOffWrightNoOddJobBidScenario is the LLM-1345 live scene: Lewis in company with
// Ezekiel, whom he knows, at the Blacksmith before his own shift, peckish and well over
// the seek-work coin ceiling. The mill is under the threshold and the smithy carries no
// wear, so his rounds are empty and only the purse stands between him and the bid.
func wellOffWrightNoOddJobBidScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(50, 0, "")
	addStoneSmith(snap, 0)
	now, start, end := 427, 480, 1080 // 07:07, with the shift from 08:00 to 18:00
	snap.LocalMinuteOfDay = &now
	lewis, ezekiel := actors["lewis"], actors["ezekiel"]
	lewis.AttributeSlugs = []string{sim.AttrWorker}
	lewis.Coins = 170
	lewis.Needs = map[sim.NeedKey]int{"hunger": 10}
	lewis.ScheduleStartMin = &start
	lewis.ScheduleEndMin = &end
	lewis.Pos = sim.VillageTile{X: 1, Y: -52}.Grid()
	lewis.InsideStructureID = "smithy"
	lewis.CurrentHuddleID = "h1"
	lewis.Acquaintances = map[string]sim.Acquaintance{"Ezekiel Crane": {}}
	ezekiel.CurrentHuddleID = "h1"
	ezekiel.Acquaintances = map[string]sim.Acquaintance{"Lewis Walker": {}}
	snap.Huddles = map[sim.HuddleID]*sim.Huddle{
		"h1": {Members: map[sim.ActorID]struct{}{"lewis": {}, "ezekiel": {}}},
	}
	return snap, "lewis", nil
}

func ownerWrightCopresentNotHireableScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := oddJobWrightPair(120)
	return snap, "joseph", nil
}

func ownerWrightCopresentMillNotDueScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := oddJobWrightPair(50)
	return snap, "joseph", nil
}

// wrightOnTheJobForOwner is the LLM-651 live-contract fixture: the odd-job
// pair, mill due, with Lewis an hour into a four-hour job for Joseph that
// was minted before the mill crossed the threshold.
func wrightOnTheJobForOwner() *sim.Snapshot {
	snap, actors := oddJobWrightPair(150)
	// At the employer's post, as a working hand is — outdoors beside the mill
	// would read as having wandered off the job.
	actors["lewis"].InsideStructureID = "mill"
	published := time.Date(2026, time.September, 3, 15, 0, 0, 0, time.UTC)
	workingUntil := published.Add(3 * time.Hour)
	snap.PublishedAt = published
	snap.LaborLedger = map[sim.LaborID]*sim.LaborOffer{
		1: {ID: 1, WorkerID: "lewis", EmployerID: "joseph", InitiatedBy: "lewis",
			State: sim.LaborStateWorking, Reward: 10, DurationMin: 240,
			WorkingUntil: &workingUntil, HuddleID: "h1"},
	}
	return snap
}

func wrightWorkingForDueOwnerScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return wrightOnTheJobForOwner(), "lewis", nil
}

func ownerWithWrightOnTheJobScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return wrightOnTheJobForOwner(), "joseph", nil
}

// TestServiceCuesYieldToLiveContract — LLM-651 (code_review): with a live
// labor contract between the pair, neither service imperative renders. Both
// pages carry the contract instead, and the standing fact on the owner's page
// keeps the due-ness visible without an act-now arm.
func TestServiceCuesYieldToLiveContract(t *testing.T) {
	snap, actorID, warrants := wrightWorkingForDueOwnerScenario()
	p := Build(snap, actorID, warrants)
	if p.WrightRounds != nil {
		t.Errorf("wright mid-job: want no rounds cue, got %+v", p.WrightRounds)
	}
	if p.CanSolicitWork {
		t.Error("wright mid-job: want CanSolicitWork false")
	}
	if out := combinedPrompt(Render(p, DefaultRenderConfig())); strings.Contains(out, "The wright's rounds") {
		t.Error("wright mid-job: the rounds cue still rendered")
	}

	snap, actorID, warrants = ownerWithWrightOnTheJobScenario()
	p = Build(snap, actorID, warrants)
	if p.EquipmentService == nil {
		t.Fatal("owner: the mill is due, want the standing fact to render")
	}
	if p.EquipmentService.WrightID != "" || p.EquipmentService.WrightName != "" {
		t.Errorf("owner: the wright on the job must not be named for the pay arm, got %q", p.EquipmentService.WrightName)
	}
	for _, id := range p.HireableWorkers {
		if id == "lewis" {
			t.Error("owner: a worker already on the job must not be hireable")
		}
	}
	out := combinedPrompt(Render(p, DefaultRenderConfig()))
	if strings.Contains(out, "pay_with_item") {
		t.Error("owner: the pay_with_item imperative rendered beside a live contract")
	}
	if !strings.Contains(out, "It will keep until the wright calls.") {
		t.Error("owner: want the standing-fact wording while the contract runs")
	}
}

// TestLiveLaborBetween — the shared predicate both service builders read: a
// live pending offer, en-route, or working row between the two ids counts;
// an expired pending row, a settled row, or a row with either party swapped
// does not.
func TestLiveLaborBetween(t *testing.T) {
	at := time.Date(2026, time.September, 3, 15, 0, 0, 0, time.UTC)
	past, future := at.Add(-time.Minute), at.Add(time.Minute)
	cases := []struct {
		name string
		row  *sim.LaborOffer
		want bool
	}{
		{"working", &sim.LaborOffer{WorkerID: "w", EmployerID: "e", State: sim.LaborStateWorking}, true},
		{"en route", &sim.LaborOffer{WorkerID: "w", EmployerID: "e", State: sim.LaborStateEnRoute}, true},
		{"pending, unexpired", &sim.LaborOffer{WorkerID: "w", EmployerID: "e", State: sim.LaborStatePending, ExpiresAt: future}, true},
		{"pending, expired", &sim.LaborOffer{WorkerID: "w", EmployerID: "e", State: sim.LaborStatePending, ExpiresAt: past}, false},
		{"completed", &sim.LaborOffer{WorkerID: "w", EmployerID: "e", State: sim.LaborStateCompleted}, false},
		{"parties swapped", &sim.LaborOffer{WorkerID: "e", EmployerID: "w", State: sim.LaborStateWorking}, false},
		{"other employer", &sim.LaborOffer{WorkerID: "w", EmployerID: "x", State: sim.LaborStateWorking}, false},
	}
	for _, c := range cases {
		snap := &sim.Snapshot{PublishedAt: at, LaborLedger: map[sim.LaborID]*sim.LaborOffer{1: c.row}}
		if got := liveLaborBetween(snap, "w", "e"); got != c.want {
			t.Errorf("%s: liveLaborBetween = %v, want %v", c.name, got, c.want)
		}
	}
	if liveLaborBetween(&sim.Snapshot{}, "w", "e") {
		t.Error("empty ledger: want false")
	}
}

// TestGoldensLaborCuesStepAsideForTheService — LLM-651 cross-scenario
// invariant. In every scenario whose subject is a wright on the co-present arm
// of his rounds, the prompt carries no solicit_work affordance; in every
// scenario whose owner-side cue names a co-present wright, that wright is
// absent from HireableWorkers (the one signal behind the offer_work cue and
// tool). Each half must apply to at least one scenario or it is vacuous.
func TestGoldensLaborCuesStepAsideForTheService(t *testing.T) {
	wrightArms, ownerArms := 0, 0
	for _, sc := range perceptionScenarios {
		snap, actorID, warrants := sc.build()
		p := Build(snap, actorID, warrants)
		if wrightOfferingServiceHere(p.WrightRounds) {
			wrightArms++
			if p.CanSolicitWork {
				t.Errorf("scenario %q: wright offering his service co-present, but CanSolicitWork is still true (LLM-651)", sc.name)
			}
			if out := combinedPrompt(Render(p, DefaultRenderConfig())); strings.Contains(out, "solicit_work") {
				t.Errorf("scenario %q: wright offering his service co-present, but the prompt still advertises solicit_work (LLM-651)", sc.name)
			}
		}
		if p.EquipmentService != nil && p.EquipmentService.WrightID != "" {
			ownerArms++
			for _, id := range p.HireableWorkers {
				if id == p.EquipmentService.WrightID {
					t.Errorf("scenario %q: the equipment cue names the co-present wright, but HireableWorkers still lists him (LLM-651)", sc.name)
				}
			}
		}
	}
	if wrightArms == 0 {
		t.Fatal("no scenario put a wright co-present with a due owner — the wright half is vacuous (LLM-651)")
	}
	if ownerArms == 0 {
		t.Fatal("no scenario put a due owner with a co-present wright — the owner half is vacuous (LLM-651)")
	}
}

// TestLaborCuesReturnWhenNothingIsDue — the LLM-651 controls must discriminate:
// with the mill under the threshold the same pair get the ordinary labor cues,
// so the suppression above is keyed on the service being due, not on the pair.
func TestLaborCuesReturnWhenNothingIsDue(t *testing.T) {
	snap, actorID, warrants := wrightCopresentMillNotDueScenario()
	p := Build(snap, actorID, warrants)
	if p.WrightRounds != nil {
		t.Fatalf("control: mill under threshold, want no rounds cue, got %+v", p.WrightRounds)
	}
	if !p.CanSolicitWork {
		t.Error("control: nothing due, want CanSolicitWork true for the odd-jobbing wright")
	}
	snap, actorID, warrants = ownerWrightCopresentMillNotDueScenario()
	p = Build(snap, actorID, warrants)
	if p.EquipmentService != nil {
		t.Fatalf("control: mill under threshold, want no equipment cue, got %+v", p.EquipmentService)
	}
	found := false
	for _, id := range p.HireableWorkers {
		if id == "lewis" {
			found = true
		}
	}
	if !found {
		t.Errorf("control: nothing due, want Lewis hireable, got %v", p.HireableWorkers)
	}
}

// TestWrightRoundsSkipsNonBusinessObjects — the rounds pick runs the same
// wearable-business predicate as accrual and delivery (code_review): a
// non-business owned object with a stray persisted EquipmentUse must never
// outrank a due wearable business, however high its counter reads.
func TestWrightRoundsSkipsNonBusinessObjects(t *testing.T) {
	snap, actors := equipmentScenarioBase(150, 2, "")
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	// A stray owned decoration carrying a higher counter than the due mill —
	// no TagBusiness, so ServiceEquipment could never reset it.
	snap.VillageObjects["shed"] = &sim.VillageObject{
		ID: "shed", DisplayName: "Old Shed", Pos: sim.WorldPos{X: 100, Y: 100},
		OwnerActorID: "joseph", EquipmentUse: 999,
	}
	v := buildWrightRounds(snap, "lewis", snap.Actors["lewis"], nil)
	if v == nil {
		t.Fatal("the due mill must still produce a rounds steer")
	}
	if v.Call == nil || v.Call.Business != "The Mill" {
		t.Errorf("rounds picked %+v, want a call on the wearable business The Mill", v.Call)
	}
}

// TestWrightCuesRequireKeeperOwnership — workplace assignment alone is not the
// trade (code_review): a hired hand assigned to the wright's workshop neither
// gets the rounds steer nor counts as the co-present wright who escalates the
// owner's cue to the pay imperative.
func TestWrightCuesRequireKeeperOwnership(t *testing.T) {
	snap, _ := equipmentScenarioBase(150, 2, "h1")
	// Reassign the workshop to someone else: Lewis still WORKS there but no
	// longer owns it, so he is no longer its keeper.
	snap.VillageObjects["workshop"].OwnerActorID = "someone-else"
	if v := buildWrightRounds(snap, "lewis", snap.Actors["lewis"], nil); v != nil {
		t.Errorf("a non-keeper at the workshop got the rounds steer: %+v", v)
	}
	members := []HuddleMember{{ID: "lewis", DisplayName: "Lewis Walker"}}
	if v := buildEquipmentService(snap, "joseph", snap.Actors["joseph"], members); v == nil || v.WrightName != "" {
		t.Errorf("owner cue: want the standing fact with no wright imperative, got %+v", v)
	}
}

// TestGoldensEquipmentCueOnlyForDueOwner — "## Your equipment" may render only
// for a resident subject whose OWN business has accrued to the due threshold.
// The gate and the cue share DueOwnedBusiness, so a render without a due owned
// business means the build gate broke.
func TestGoldensEquipmentCueOnlyForDueOwner(t *testing.T) {
	const marker = "## Your equipment"
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			if !strings.Contains(out, marker) {
				return
			}
			snap, actorID, _ := sc.build()
			a := snap.Actors[actorID]
			if a == nil || a.VisitorState != nil {
				t.Fatalf("scenario %q: %q rendered for a visitor/absent subject", sc.name, marker)
			}
			if sim.DueOwnedBusiness(snap.VillageObjects, actorID, snap.EquipmentServiceDueThreshold) == nil {
				t.Errorf("scenario %q: %q rendered with no due owned business", sc.name, marker)
			}
		})
	}
}

// TestGoldensWrightTradeCueOnlyForWright — "## Your trade" may render only for
// a resident subject working a wright-tagged structure.
func TestGoldensWrightTradeCueOnlyForWright(t *testing.T) {
	const marker = "## The wright's rounds"
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			if !strings.Contains(out, marker) {
				return
			}
			snap, actorID, _ := sc.build()
			a := snap.Actors[actorID]
			if a == nil || a.VisitorState != nil || !sim.ActorIsWright(snap.VillageObjects, a.WorkStructureID, actorID) {
				t.Errorf("scenario %q: %q rendered for a non-wright subject", sc.name, marker)
			}
		})
	}
}

// TestGoldensEquipmentPayImperativeNeedsWright — the owner-side pay_with_item
// imperative ("have him see to it") may render only when a wright shares the
// subject's huddle; without one the cue must stay a standing fact.
func TestGoldensEquipmentPayImperativeNeedsWright(t *testing.T) {
	const imperative = "have him see to it"
	for _, sc := range perceptionScenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			out := renderScenario(sc)
			if !strings.Contains(out, imperative) {
				return
			}
			snap, actorID, _ := sc.build()
			a := snap.Actors[actorID]
			if a == nil || a.CurrentHuddleID == "" {
				t.Fatalf("scenario %q: the pay imperative rendered outside any huddle", sc.name)
			}
			h := snap.Huddles[a.CurrentHuddleID]
			if h == nil {
				t.Fatalf("scenario %q: subject's huddle missing from the snapshot", sc.name)
			}
			hasWright := false
			for id := range h.Members {
				if id == actorID {
					continue
				}
				if m := snap.Actors[id]; m != nil && sim.ActorIsWright(snap.VillageObjects, m.WorkStructureID, id) {
					hasWright = true
				}
			}
			if !hasWright {
				t.Errorf("scenario %q: the pay imperative rendered with no wright co-present", sc.name)
			}
		})
	}
}

// addStoneCostHistory gives the fixture the two ledgers the LLM-984 ask reads:
// Lewis's coin purchases of whetstones (one unit each, from Ezekiel) and his
// coin sales of the service (to Joseph). It also seeds the whetstone recipe,
// whose retail sets the catalog margin (10 − 4 = 6).
func addStoneCostHistory(snap *sim.Snapshot, stonePaid, serviceSold []int) {
	published := time.Date(2026, time.November, 12, 15, 0, 0, 0, time.UTC)
	snap.PublishedAt = published
	if snap.Recipes[sim.WhetstoneKind] == nil {
		snap.Recipes[sim.WhetstoneKind] = &sim.ItemRecipe{OutputItem: sim.WhetstoneKind, OutputQty: 1, RateQty: 1,
			RatePerHours: 1, WholesalePrice: 2, RetailPrice: 4}
	}
	if snap.PriceBook == nil {
		snap.PriceBook = map[sim.PriceBookKey]*sim.RingBuffer[sim.PriceObservation]{}
	}
	buys := sim.NewRingBuffer[sim.PriceObservation](8)
	for i, amount := range stonePaid {
		buys.Push(sim.PriceObservation{BuyerID: "lewis", Amount: amount, Qty: 1, Consumers: 1,
			At: published.Add(-time.Duration(i+1) * 24 * time.Hour)})
	}
	snap.PriceBook[sim.PriceBookKey{SellerID: "ezekiel", Item: sim.WhetstoneKind}] = buys
	sales := sim.NewRingBuffer[sim.PriceObservation](8)
	for i, amount := range serviceSold {
		sales.Push(sim.PriceObservation{BuyerID: "joseph", Amount: amount, Qty: 1, Consumers: 1,
			At: published.Add(-time.Duration(i+1) * 24 * time.Hour)})
	}
	snap.PriceBook[sim.PriceBookKey{SellerID: "lewis", Item: "equipment_service"}] = sales
}

func wrightRoundsCopresentStoneDearScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, _ := equipmentScenarioBase(150, 2, "h1")
	addStoneCostHistory(snap, []int{7, 7}, []int{10, 6})
	return snap, "lewis", nil
}

func wrightRoundsWalkStoneDearScenario() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap, actors := equipmentScenarioBase(200, 2, "")
	actors["lewis"].Pos = sim.VillageTile{X: 30, Y: -22}.Grid()
	addStoneCostHistory(snap, []int{7, 7}, nil)
	return snap, "lewis", nil
}

// TestWrightServiceAsk tables the LLM-984 ask: stone cost plus the catalog
// margin, never below service retail; held at his rate when he already charges
// it, and priced from the catalog with no stone bought (LLM-1107). Silent only
// when the catalog gives no figure.
func TestWrightServiceAsk(t *testing.T) {
	cases := []struct {
		name               string
		stonePaid, sold    []int
		mutate             func(*sim.Snapshot)
		wantCost, wantRate int
		wantAsk            int
	}{
		{name: "dear stone, underselling", stonePaid: []int{7, 7}, sold: []int{10, 6}, wantCost: 7, wantRate: 8, wantAsk: 13},
		{name: "dear stone, no sale yet", stonePaid: []int{7}, wantCost: 7, wantAsk: 13},
		{name: "catalog-priced stone keeps the designed 10", stonePaid: []int{4}, sold: []int{6}, wantCost: 4, wantRate: 6, wantAsk: 10},
		{name: "cheap stone never asks under retail", stonePaid: []int{2}, sold: []int{4}, wantCost: 2, wantRate: 4, wantAsk: 10},
		// 27 over two = 13.5 covers 13: held at the shown 14 (LLM-1107).
		{name: "already charging the ask holds the rate", stonePaid: []int{7}, sold: []int{13, 14}, wantCost: 7, wantRate: 14, wantAsk: 14},
		{name: "no stone purchase on record prices the catalog stone", wantCost: 4, wantAsk: 10},
		{name: "no whetstone recipe is silent", stonePaid: []int{7}, mutate: func(s *sim.Snapshot) {
			delete(s.Recipes, sim.WhetstoneKind)
		}},
		{name: "no catalog margin is silent", stonePaid: []int{7}, mutate: func(s *sim.Snapshot) {
			s.Recipes[sim.WhetstoneKind].RetailPrice = 10
		}},
	}
	for _, c := range cases {
		snap, _ := equipmentScenarioBase(150, 2, "h1")
		addStoneCostHistory(snap, c.stonePaid, c.sold)
		if c.mutate != nil {
			c.mutate(snap)
		}
		got := wrightServiceAsk(snap, "lewis", sim.CapabilityEquipmentService)
		cost, rate, ask := got.MaterialCost, got.RecentRate, got.Ask
		if cost != c.wantCost || rate != c.wantRate || ask != c.wantAsk {
			t.Errorf("%s: got cost=%d rate=%d ask=%d, want cost=%d rate=%d ask=%d",
				c.name, cost, rate, ask, c.wantCost, c.wantRate, c.wantAsk)
		}
	}
}

// TestWrightServiceAskRoundingAndWindow covers the edges the whole-coin table
// above cannot reach (code_review): nearest-coin rounding of a fractional stone
// average, the cover test at and just under the ask, a bulk purchase priced per
// unit, and a purchase older than the window.
func TestWrightServiceAskRoundingAndWindow(t *testing.T) {
	published := time.Date(2026, time.November, 12, 15, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	obs := func(buyer sim.ActorID, amount, qty int, age time.Duration) sim.PriceObservation {
		return sim.PriceObservation{BuyerID: buyer, Amount: amount, Qty: qty, Consumers: 1, At: published.Add(-age)}
	}
	cases := []struct {
		name               string
		buys, sales        []sim.PriceObservation
		wantCost, wantRate int
		wantAsk            int
	}{
		// 32 coins for 5 stones = 6.4 each: rounds down to 6, ask 12.
		{name: "6.4 a stone rounds to 6", buys: []sim.PriceObservation{obs("lewis", 32, 5, day)}, wantCost: 6, wantAsk: 12},
		// 13 coins for 2 stones = 6.5 each: rounds up to 7, ask 13.
		{name: "6.5 a stone rounds to 7", buys: []sim.PriceObservation{obs("lewis", 13, 2, day)}, wantCost: 7, wantAsk: 13},
		// One purchase of 3 stones for 21 is 7 each, not 21 a stone.
		{name: "bulk purchase is priced per unit", buys: []sim.PriceObservation{obs("lewis", 21, 3, day)}, wantCost: 7, wantAsk: 13},
		// Realized 129 over 10 services = 12.9: still under the ask of 13.
		{name: "12.9 realized keeps the nudge", buys: []sim.PriceObservation{obs("lewis", 7, 1, day)},
			sales: []sim.PriceObservation{obs("joseph", 129, 10, day)}, wantCost: 7, wantRate: 13, wantAsk: 13},
		// Realized exactly 13: covered, held at 13 (LLM-1107).
		{name: "13.0 realized holds", buys: []sim.PriceObservation{obs("lewis", 7, 1, day)},
			sales: []sim.PriceObservation{obs("joseph", 130, 10, day)}, wantCost: 7, wantRate: 13, wantAsk: 13},
		// The only purchase is eight days old: outside the seven-day window, so
		// the stone is priced at the catalog 4 (LLM-1107).
		{name: "a purchase outside the window prices the catalog stone", buys: []sim.PriceObservation{obs("lewis", 7, 1, 8*day)},
			wantCost: 4, wantAsk: 10},
		// Another buyer's purchase from the same smith is not his cost.
		{name: "another buyer's stone is not his cost", buys: []sim.PriceObservation{obs("joseph", 7, 1, day)},
			wantCost: 4, wantAsk: 10},
	}
	for _, c := range cases {
		snap, _ := equipmentScenarioBase(150, 2, "h1")
		addStoneCostHistory(snap, nil, nil)
		buys := sim.NewRingBuffer[sim.PriceObservation](8)
		for _, o := range c.buys {
			buys.Push(o)
		}
		snap.PriceBook[sim.PriceBookKey{SellerID: "ezekiel", Item: sim.WhetstoneKind}] = buys
		sales := sim.NewRingBuffer[sim.PriceObservation](8)
		for _, o := range c.sales {
			sales.Push(o)
		}
		snap.PriceBook[sim.PriceBookKey{SellerID: "lewis", Item: "equipment_service"}] = sales
		got := wrightServiceAsk(snap, "lewis", sim.CapabilityEquipmentService)
		cost, rate, ask := got.MaterialCost, got.RecentRate, got.Ask
		if cost != c.wantCost || rate != c.wantRate || ask != c.wantAsk {
			t.Errorf("%s: got cost=%d rate=%d ask=%d, want cost=%d rate=%d ask=%d",
				c.name, cost, rate, ask, c.wantCost, c.wantRate, c.wantAsk)
		}
	}
}

// TestWrightAskRendersOnEveryArm pins the LLM-984 sentence by its load-bearing
// tokens on the co-present arm and the walk arm. With no stone bought for coin
// the ask still rides both arms, priced from the catalog and never as "cost
// you" (LLM-1107).
func TestWrightAskRendersOnEveryArm(t *testing.T) {
	render := func(build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)) string {
		snap, actorID, warrants := build()
		var b strings.Builder
		renderWrightRounds(&b, Build(snap, actorID, warrants).WrightRounds)
		return b.String()
	}
	co := render(wrightRoundsCopresentStoneDearScenario)
	want := "The stone for the work cost you about 7 coins, and of late the work has brought you about 8 coins — ask 13 coins or more. Offer your work"
	if !strings.Contains(co, want) {
		t.Errorf("co-present arm lacks the ask before the offer imperative:\n%s", co)
	}
	walk := render(wrightRoundsWalkStoneDearScenario)
	if !strings.Contains(walk, "offer Joseph Scott your work. The stone for the work cost you about 7 coins — ask 13 coins or more.") {
		t.Errorf("walk arm lacks the ask after the steer:\n%s", walk)
	}
	for name, plain := range map[string]string{
		"co-present": render(wrightRoundsCopresentScenario),
		"walk":       render(wrightRoundsWalkScenario),
	} {
		if !strings.Contains(plain, "The stone for the work would cost about 4 coins to buy — ask 10 coins or more.") ||
			strings.Contains(plain, "cost you") {
			t.Errorf("%s arm with no stone purchase on record lacks the catalog-priced ask:\n%s", name, plain)
		}
	}
}

// TestGoldensOwnerEquipmentCueNamesNoRate — LLM-984 cross-scenario invariant:
// the owner-side pay imperative never quotes a figure for the service. The
// rate is the wright's to name; a number on the owner's page had the owner
// setting the price. Vacuity-guarded on the imperative rendering at all.
func TestGoldensOwnerEquipmentCueNamesNoRate(t *testing.T) {
	seen := 0
	for _, sc := range perceptionScenarios {
		out := renderScenario(sc)
		i := strings.Index(out, "## Your equipment")
		if i < 0 {
			continue
		}
		section := out[i:]
		if j := strings.Index(section[1:], "\n## "); j >= 0 {
			section = section[:j+1]
		}
		if !strings.Contains(section, "have him see to it") {
			continue
		}
		seen++
		if strings.Contains(section, "rate is about") {
			t.Errorf("scenario %q: the owner's pay imperative quotes a rate (LLM-984):\n%s", sc.name, section)
		}
		if !strings.Contains(section, "The rate is his to name") {
			t.Errorf("scenario %q: the owner's pay imperative does not hand the rate to the wright:\n%s", sc.name, section)
		}
	}
	if seen == 0 {
		t.Fatal("no scenario renders the owner's pay imperative — the invariant is vacuous (LLM-984)")
	}
}
