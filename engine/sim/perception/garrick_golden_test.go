package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// garrick_golden_test.go — golden scenarios for the sawmill (LLM-1528). Jotham Garrick
// saws the logs that his son Enos fells and sells him; the mill is the workplace of both.
// The cues under test keep that turning:
//
//   - the sawyer's choice between boards and firewood;
//   - short of logs with his son in the room, "buy it here", from Enos by name;
//   - short of logs with his son out, no way to walk (he stands in the mill already);
//   - the son's own view: at the mill with few logs left, the way to a full-grown tree.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "sawyer_chooses_his_work",
			summary: "Sawmill: Jotham Garrick alone, 3 boards, 9 bundles of firewood, 14 logs. '## Your trade' offers both " +
				"batches: four boards in about 2 hours, six bundles of firewood in about an hour.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(14, 0, false), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "sawyer_short_of_logs_son_in_the_mill",
			summary: "Sawmill: 1 log left, and Enos in the mill with 12. The restocking section says to buy them of Enos " +
				"here, and gives no destination.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(1, 12, true), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "sawyer_short_of_logs_son_out",
			summary: "Sawmill: 1 log left, and Enos with 12 on his way in from the wood. The section names who has logs " +
				"and that he cannot trade now, and never sends the sawyer to the mill that he stands in.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(1, 12, false), sawyerID, nil
			},
		},
		perceptionScenario{
			name: "woodcutter_low_on_logs_at_the_mill",
			summary: "Sawmill: Enos Garrick at the mill in working hours with 4 logs (cap 48). He is pointed to the nearest " +
				"full-grown tree of the western wood, and the line that keeps him at his post lets him go.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickSnapshot(8, 4, true), woodcutterID, nil
			},
		},
		perceptionScenario{
			name: "woodcutter_may_hire_and_the_mill_is_full",
			summary: "Sawmill: Enos Garrick, who makes nothing himself, with Abraham Warren for hire beside him. His father's " +
				"stores have no room for a batch of boards or firewood, and the hiring cue says so (LLM-1709).",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickHireSnapshot(17, 39), woodcutterID, nil
			},
		},
		perceptionScenario{
			name: "woodcutter_may_hire_for_one_batch_of_boards",
			summary: "Sawmill: as Enos hired Abraham Warren on 2027-01-01 at 7:05, for four hours. His father's stores have room for " +
				"one batch of boards and none of firewood; the hiring cue gives that work and how long it takes.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return garrickHireSnapshot(16, 39), woodcutterID, nil
			},
		},
	)
}

const (
	sawmillID    = sim.StructureID("sawmill")
	sawyerID     = sim.ActorID("jotham")
	woodcutterID = sim.ActorID("enos")
)

// garrickSnapshot is the yard at 10:00: Jotham at the mill with that many logs, Enos with
// his, in the mill or out, and two oaks in the western wood, the nearer one felled. The
// recipes are those of LLM-1528b-lumber-goods.
func garrickSnapshot(logs, sonsLogs int, sonIn bool) *sim.Snapshot {
	start, end := 420, 1080
	now := 600
	published := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	man := func(name, role string, coins int, knows string, inv map[sim.ItemKind]int, policy ...sim.RestockEntry) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle,
			WorkStructureID: sawmillID, InsideStructureID: sawmillID, ScheduleStartMin: &start, ScheduleEndMin: &end,
			Coins: coins, Goods: sim.GoodsOf(inv), Needs: map[sim.NeedKey]int{},
			Acquaintances: map[string]sim.Acquaintance{knows: {}},
			RestockPolicy: &sim.RestockPolicy{Restock: policy},
		}
	}
	jotham := man("Jotham Garrick", "sawyer", 41, "Enos Garrick", map[sim.ItemKind]int{"board": 3, "firewood": 9, "log": logs},
		sim.RestockEntry{Item: "board", Source: sim.RestockSourceProduce, Max: 20},
		sim.RestockEntry{Item: "firewood", Source: sim.RestockSourceProduce, Max: 42},
		sim.RestockEntry{Item: "log", Source: sim.RestockSourceBuy, Max: 24})
	jotham.BusinessownerState = &sim.BusinessownerState{Flavor: "flamboyant"}
	enos := man("Enos Garrick", "woodcutter", 12, "Jotham Garrick", map[sim.ItemKind]int{"log": sonsLogs},
		sim.RestockEntry{Item: "log", Source: sim.RestockSourceForage, Max: 48})
	enos.AttributeSlugs = []string{sim.AttrForageRange}
	if sonIn {
		jotham.ColocatedAudienceIDs, enos.ColocatedAudienceIDs = []sim.ActorID{woodcutterID}, []sim.ActorID{sawyerID}
	} else {
		enos.InsideStructureID = ""
	}

	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(sawmillID)] = &sim.VillageObject{ID: sim.VillageObjectID(sawmillID), Pos: sim.WorldPos{X: -848, Y: -496},
		Tags: []string{sim.TagBusiness, "sawmill"}, OwnerActorID: sawyerID}
	structs[sawmillID] = plainStructure(sawmillID, "Sawmill")
	full, zero := 6, 0
	for id, tree := range map[sim.VillageObjectID]struct {
		x     float64
		stock int
	}{"oak_near": {-1700, 0}, "oak_far": {-2100, 6}} {
		left := tree.stock
		vobjs[id] = &sim.VillageObject{ID: id, DisplayName: "Red Oak", Pos: sim.WorldPos{X: tree.x, Y: -350}, LoiterOffsetX: &zero, LoiterOffsetY: &zero,
			Refreshes: []*sim.ObjectRefresh{{GatherItem: "log", AvailableQuantity: &left, MaxQuantity: &full}}}
	}
	jotham.Pos, enos.Pos = sim.WorldPos{X: -848, Y: -496}.Tile(), sim.WorldPos{X: -848, Y: -496}.Tile()

	kind := func(name sim.ItemKind, label, one, many string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: name, DisplayLabel: label, DisplayLabelSingular: one, DisplayLabelPlural: many, Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"},
			CarryMax: map[sim.ItemKind]int{"firewood": 5, "board": 2, "log": 12}[name]}
	}
	ofLogs := []sim.RecipeInput{{Item: "log", Qty: 2}}
	return &sim.Snapshot{
		PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{},
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{sawyerID: jotham, woodcutterID: enos},
		Structures:     structs,
		VillageObjects: vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"log": kind("log", "Log", "log", "logs"), "board": kind("board", "Board", "board", "boards"),
			"firewood": kind("firewood", "Firewood", "bundle of firewood", "bundles of firewood"),
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"log":      {OutputItem: "log", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3},
			"board":    {OutputItem: "board", OutputQty: 4, RateQty: 2, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3, Inputs: ofLogs},
			"firewood": {OutputItem: "firewood", OutputQty: 6, RateQty: 6, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2, Inputs: ofLogs},
		},
		Assets:            emptyAssetSet,
		RestockReorderPct: 25,
		PricingAssist:     sim.PricingAssistLive,
	}
}

const handID = sim.ActorID("abraham")

// garrickHireSnapshot is the yard with that much on Jotham's stacks, and a hand for hire
// in the mill with him and his son.
func garrickHireSnapshot(boards, firewood int) *sim.Snapshot {
	snap := garrickSnapshot(7, 12, true)
	jotham, enos := snap.Actors[sawyerID], snap.Actors[woodcutterID]
	jotham.Goods = sim.GoodsOf(map[sim.ItemKind]int{"board": boards, "firewood": firewood, "log": 7})
	enos.Coins = 43
	snap.Actors[handID] = &sim.ActorSnapshot{
		Kind: sim.KindNPCShared, DisplayName: "Abraham Warren", State: sim.StateIdle, AttributeSlugs: []string{sim.AttrWorker},
		InsideStructureID: sawmillID, Pos: enos.Pos, Coins: 20, Needs: map[sim.NeedKey]int{},
		Acquaintances: map[string]sim.Acquaintance{"Enos Garrick": {}, "Jotham Garrick": {}},
	}
	enos.Acquaintances["Abraham Warren"] = sim.Acquaintance{}
	jotham.Acquaintances["Abraham Warren"] = sim.Acquaintance{}
	enos.ColocatedAudienceIDs = []sim.ActorID{sawyerID, handID}
	snap.LaborProduceBoostPct = 50
	soldThisWeek(snap, sawyerID, "board", "firewood")
	return snap
}

// TestIdleHand_HandsOfAColleague: what the son reads of his father's work, and what the
// father reads while a hand of his son's is at the saw (LLM-1709).
func TestIdleHand_HandsOfAColleague(t *testing.T) {
	read := func(snap *sim.Snapshot, id sim.ActorID) string {
		return renderIdleHandText(buildIdleHand(snap, id, snap.Actors[id]))
	}
	if got, want := read(garrickHireSnapshot(17, 39), woodcutterID),
		"Jotham Garrick's stores have no room for a whole batch of boards and firewood — there is no batch a hand could speed up just now.\n"; got != want {
		t.Errorf("the mill is full:\n got %q\nwant %q", got, want)
	}
	if got, want := read(garrickHireSnapshot(16, 39), woodcutterID),
		"The 1 batch of boards Jotham Garrick's makings and store room allow is all the work in hand: about 2 hours for Jotham Garrick alone, "+
			"or about 1 hour 20 minutes with a hand helping. After that there is no batch a hand could speed up.\n"; got != want {
		t.Errorf("room for one batch:\n got %q\nwant %q", got, want)
	}
	noLogs := garrickHireSnapshot(3, 9)
	noLogs.Actors[sawyerID].Goods = sim.GoodsOf(map[sim.ItemKind]int{"board": 3, "firewood": 9})
	if got := read(noLogs, woodcutterID); !strings.HasPrefix(got, "Jotham Garrick has not the log for another batch of boards, and Jotham Garrick has not the log") {
		t.Errorf("no logs: %q", got)
	}

	// A batch in the works of a good off the maker's list is still work for a hand, and one
	// of the son's own makes his hand his own.
	offList := garrickHireSnapshot(17, 39)
	father := offList.Actors[sawyerID]
	father.RestockPolicy = &sim.RestockPolicy{}
	father.ProductionItem, father.ProductionRemainingSeconds, father.ProductionBatchQty = "board", 3600, 4
	if got := read(offList, woodcutterID); !strings.HasPrefix(got, "The batch of boards now in the works is all the work in hand: about 1 hour for Jotham Garrick alone") {
		t.Errorf("a batch off the father's list: %q", got)
	}
	son := offList.Actors[woodcutterID]
	son.ProductionItem, son.ProductionRemainingSeconds, son.ProductionBatchQty = "firewood", 3600, 6
	if got := read(offList, woodcutterID); !strings.Contains(got, "on your own") || offList.HandHelpsMaker(woodcutterID, sawyerID) {
		t.Errorf("a batch of the son's own: %q", got)
	}

	var named strings.Builder
	renderIdleHand(&named, &IdleHandView{Full: []string{"boards"}, Maker: "Émile Roy"}, 240)
	if !strings.HasPrefix(named.String(), "Émile Roy's stores have") {
		t.Errorf("a name that begins with more than one byte: %q", named.String())
	}

	// A hand of the son's at the saw counts as the father's own.
	working := garrickHireSnapshot(16, 39)
	until := working.PublishedAt.Add(2 * time.Hour)
	hire := &sim.LaborOffer{ID: 1, WorkerID: handID, EmployerID: woodcutterID, State: sim.LaborStateWorking, WorkingUntil: &until}
	working.LaborLedger = map[sim.LaborID]*sim.LaborOffer{1: hire}
	if got := read(working, sawyerID); got != "" {
		t.Errorf("the father reads what he can do on his own, with a hand beside him: %q", got)
	}
	if c, ok := newWorkClock(working, sawyerID, working.Actors[sawyerID]); !ok || len(c.hands) != 1 {
		t.Errorf("the father's work clock counts %d hands, want 1", len(c.hands))
	}

	// A worn stall of the son's own is work for his hand; his father's is not.
	for owner, want := range map[sim.ActorID]bool{woodcutterID: false, sawyerID: true} {
		worn := garrickHireSnapshot(17, 39)
		worn.StallWearRepairThreshold, worn.StallWearDegradeThreshold = 60, 90
		worn.VillageObjects["booth"] = &sim.VillageObject{ID: "booth", OwnerActorID: owner, Tags: []string{sim.TagBusiness}, Wear: 70}
		worn.VillageObjects[sim.VillageObjectID(sawmillID)].OwnerActorID = ""
		if got := read(worn, woodcutterID) != ""; got != want {
			t.Errorf("the worn stall is %s's: the son reads the line %v, want %v", owner, got, want)
		}
	}

	// Somebody who works elsewhere, or beside two who make goods, reads nothing.
	away := garrickHireSnapshot(17, 39)
	away.Actors[woodcutterID].WorkStructureID = "elsewhere"
	two := garrickHireSnapshot(17, 39)
	second := *two.Actors[sawyerID]
	two.Actors["second"] = &second
	for name, snap := range map[string]*sim.Snapshot{"works elsewhere": away, "two makers": two} {
		if got := read(snap, woodcutterID); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// TestGoldensSawmillLoopCues pins what each scene must and must not say.
func TestGoldensSawmillLoopCues(t *testing.T) {
	scene := func(name string) string {
		for _, sc := range perceptionScenarios {
			if sc.name == name {
				return renderScenario(sc)
			}
		}
		t.Fatalf("no scenario %q", name)
		return ""
	}
	work := promptSection(scene("sawyer_chooses_his_work"), "## Your trade")
	for _, want := range []string{"4 more", "6 more", "you have the makings"} {
		if !strings.Contains(work, want) {
			t.Errorf("choosing his work: missing %q:\n%s", want, work)
		}
	}
	in := restockingSection(scene("sawyer_short_of_logs_son_in_the_mill"))
	if !strings.Contains(in, "Enos Garrick is here with you and sells Log") || strings.Contains(in, "destination") {
		t.Errorf("his son is in the mill with logs, and he does not read to buy them here:\n%s", in)
	}
	out := scene("sawyer_short_of_logs_son_out")
	if s := restockingSection(out); !strings.Contains(s, "cannot trade with you just now") || strings.Contains(s, "destination") {
		t.Errorf("his son is out, and he does not read to wait for him:\n%s", out)
	}
	wood := scene("woodcutter_low_on_logs_at_the_mill")
	if !strings.Contains(wood, "oak_far") || strings.Contains(wood, "oak_near") {
		t.Errorf("he is not sent to the one full-grown tree:\n%s", wood)
	}
}
