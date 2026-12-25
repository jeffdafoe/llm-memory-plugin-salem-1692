package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// cider_golden_test.go — golden scenarios for the cider mill (LLM-1561): its keeper
// presses apples he buys into kegs, taps a keg into twenty mugs, and sells both. The
// cues under test keep that turning:
//
//   - with a customer there, a price for the mug AND a price of its own for the keg: in
//     a trial with only the mug's price on his page he sold whole kegs for 2 coins;
//   - the choice between pressing a keg and tapping one;
//   - out of apples, the way to Prudence Ward's shop;
//   - the innkeeper's own view: the mill as the place to buy cider for her guests.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "cider_keeper_with_a_customer",
			summary: "Cider mill: Reuben Winslade with 14 mugs, 28 kegs and a customer, live pricing. His wares name a price " +
				"for a mug (about 2 or 3 coins) and one for a whole keg (about 40), and both are his to sell.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28, "apples": 12}, true), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "cider_keeper_chooses_his_work",
			summary: "Cider mill: alone, 6 mugs left, 5 kegs, 24 apples. '## Your trade' offers both batches: twenty mugs out " +
				"of a keg in about half an hour, or one more keg in about 4 hours.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 6, "cider_keg": 5, "apples": 24}, false), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "cider_keeper_out_of_apples",
			summary: "Cider mill: no apples, 3 kegs, a full shelf of mugs. The restocking directory names Prudence Ward's " +
				"shop for apples, and nothing tells him to press a keg he has no apples for.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 24, "cider_keg": 3}, false), ciderKeeperID, nil
			},
		},
		perceptionScenario{
			name: "innkeeper_restocks_cider_from_the_mill",
			summary: "Cider mill: Hannah Boggs at her Inn with no cider (buy entry, cap 8). Her restocking directory names " +
				"the Cider Mill, and never a keg.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
				return ciderSnapshot(map[sim.ItemKind]int{"cider": 14, "cider_keg": 28}, false), "hannah", nil
			},
		},
	)
}

const (
	ciderMillID   = sim.StructureID("cider_mill")
	ciderKeeperID = sim.ActorID("reuben")
)

// ciderSnapshot is the village at 10:00 with live pricing: Reuben Winslade at the mill
// with inv, Prudence Ward at her shop with apples, Hannah Boggs at the Inn, and, when
// custom, Lewis Walker come in to him. The recipes are those of LLM-1561b-cider-goods.
func ciderSnapshot(inv map[sim.ItemKind]int, custom bool) *sim.Snapshot {
	start, end := 360, 1080
	now := 600
	published := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	keeper := func(name, role string, at sim.StructureID, policy ...sim.RestockEntry) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCStateful, DisplayName: name, Role: role, State: sim.StateIdle,
			WorkStructureID: at, InsideStructureID: at, ScheduleStartMin: &start, ScheduleEndMin: &end,
			Coins: 30, Inventory: map[sim.ItemKind]int{}, Needs: map[sim.NeedKey]int{},
			BusinessownerState: &sim.BusinessownerState{Flavor: "reserved"},
			RestockPolicy:      &sim.RestockPolicy{Restock: policy},
		}
	}
	reuben := keeper("Reuben Winslade", "cider maker", ciderMillID,
		sim.RestockEntry{Item: "cider", Source: sim.RestockSourceProduce, Max: 30},
		sim.RestockEntry{Item: "cider_keg", Source: sim.RestockSourceProduce, Max: 45},
		sim.RestockEntry{Item: "apples", Source: sim.RestockSourceBuy, Max: 40})
	reuben.Inventory = inv
	prudence := keeper("Prudence Ward", "herbalist", "apothecary", sim.RestockEntry{Item: "apples", Source: sim.RestockSourceForage, Max: 40})
	prudence.Inventory["apples"] = 31
	hannah := keeper("Hannah Boggs", "innkeeper", "inn", sim.RestockEntry{Item: "cider", Source: sim.RestockSourceBuy, Max: 8})
	lewis := keeper("Lewis Walker", "wright", "workshop")

	vobjs, structs := distributorObjects()
	for id, name := range map[sim.StructureID]string{ciderMillID: "Cider Mill", "apothecary": "PW Apothecary", "inn": "The Inn", "workshop": "The Workshop"} {
		vobjs[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), Pos: sim.WorldPos{X: 640, Y: 640}, Tags: []string{sim.TagBusiness}}
		structs[id] = plainStructure(id, name)
	}
	vobjs[sim.VillageObjectID(ciderMillID)].OwnerActorID = ciderKeeperID
	vobjs[sim.VillageObjectID(ciderMillID)].Tags = []string{sim.TagBusiness, sim.TagCiderMill}
	snap := &sim.Snapshot{
		PublishedAt: published, LocalMinuteOfDay: &now, NeedThresholds: sim.NeedThresholds{},
		Actors:         map[sim.ActorID]*sim.ActorSnapshot{ciderKeeperID: reuben, "prudence": prudence, "hannah": hannah, "lewis": lewis},
		Structures:     structs,
		VillageObjects: vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"cider": {Name: "cider", DisplayLabel: "Cider", DisplayLabelSingular: "mug of cider", DisplayLabelPlural: "mugs of cider",
				Category: sim.ItemCategoryDrink, Capabilities: []string{"portable"},
				Satisfies: []sim.ItemSatisfaction{{Attribute: "thirst", Immediate: 6}, {Attribute: "hunger", Immediate: 2}}},
			"cider_keg": {Name: "cider_keg", DisplayLabel: "Keg of cider", DisplayLabelSingular: "keg of cider", DisplayLabelPlural: "kegs of cider",
				Category: sim.ItemCategoryMaterial, Capabilities: []string{"portable"}},
			"apples": {Name: "apples", DisplayLabel: "Apples", DisplayLabelSingular: "apple", DisplayLabelPlural: "apples",
				Category: sim.ItemCategoryFood, Capabilities: []string{"portable"}, Satisfies: []sim.ItemSatisfaction{{Attribute: "hunger", Immediate: 2}}},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"cider": {OutputItem: "cider", OutputQty: 20, RateQty: 40, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3,
				Inputs: []sim.RecipeInput{{Item: "cider_keg", Qty: 1}}},
			"cider_keg": {OutputItem: "cider_keg", OutputQty: 1, RateQty: 1, RatePerHours: 4, WholesalePrice: 36, RetailPrice: 44,
				Inputs: []sim.RecipeInput{{Item: "apples", Qty: 10}}},
			"apples": {OutputItem: "apples", OutputQty: 1, RateQty: 3, RatePerHours: 1, WholesalePrice: 1, RetailPrice: 2},
		},
		RestockReorderPct: 25,
		PricingAssist:     sim.PricingAssistLive,
		Environment: sim.WorldEnvironment{MarketPrices: map[sim.ItemKind]sim.MarketPrice{
			"cider":     {Price: 2.4, Movement: sim.MarketMovementSteady, UpdatedAt: published},
			"cider_keg": {Price: 40, Rule: "pin", Movement: sim.MarketMovementSlow, UpdatedAt: published},
			"apples":    {Price: 1.4, Movement: sim.MarketMovementSteady, UpdatedAt: published},
		}},
	}
	if custom {
		reuben.CurrentHuddleID, lewis.CurrentHuddleID = "h1", "h1"
		lewis.InsideStructureID = ciderMillID
		snap.Huddles = map[sim.HuddleID]*sim.Huddle{"h1": {ID: "h1", Members: map[sim.ActorID]struct{}{ciderKeeperID: {}, "lewis": {}}}}
	}
	return snap
}

// TestGoldensCiderLoopCues pins what each scene must and must not say.
func TestGoldensCiderLoopCues(t *testing.T) {
	scene := func(name string) string {
		for _, sc := range perceptionScenarios {
			if sc.name == name {
				return renderScenario(sc)
			}
		}
		t.Fatalf("no scenario %q", name)
		return ""
	}

	custom := scene("cider_keeper_with_a_customer")
	wares := promptSection(custom, "## What your wares fetch")
	for _, want := range []string{"\n- Cider: the village price is about 2 coins each", "\n- Keg of cider: the village price is about 40 coins each"} {
		if !strings.Contains(wares, want) {
			t.Errorf("with a customer: his wares do not say %q:\n%s", want, custom)
		}
	}
	if strings.Contains(wares, "(a loss") {
		t.Errorf("with a customer: a mug at its price reads as a loss:\n%s", wares)
	}

	work := promptSection(scene("cider_keeper_chooses_his_work"), "## Your trade")
	for _, want := range []string{"20 more", "30 minutes", "4 hours", "you have the makings"} {
		if !strings.Contains(work, want) {
			t.Errorf("choosing his work: missing %q:\n%s", want, work)
		}
	}

	bare := scene("cider_keeper_out_of_apples")
	if route := restockRoute(restockingSection(bare), "Apples"); !strings.Contains(route, "destination: apothecary") {
		t.Errorf("out of apples: not sent to Prudence Ward (route %q):\n%s", route, bare)
	}

	inn := restockingSection(scene("innkeeper_restocks_cider_from_the_mill"))
	if route := restockRoute(inn, "Cider"); !strings.Contains(route, "destination: cider_mill") {
		t.Errorf("the innkeeper is not sent to the mill for cider (route %q):\n%s", route, inn)
	}
	if strings.Contains(strings.ToLower(inn), "keg") {
		t.Errorf("the innkeeper is told of kegs:\n%s", inn)
	}
}
