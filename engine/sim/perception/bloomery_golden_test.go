package perception

import (
	"strings"
	"testing"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// bloomery_golden_test.go — golden scenarios for the Bloomery (LLM-1261): the
// ironmaster smelts bog ore he digs from his own pit, with firewood he buys
// from the distributor, into bar iron he sells wholesale to the distributor.
// The cues under test are the ones that keep that loop turning:
//
//   - with the makings on hand and his shelf of iron low, the produce offer;
//   - out of ore, the walk to his own pit ("## Your bushes to harvest"), and a
//     produce steer that names the ore rather than telling him to make;
//   - out of firewood, the buy directory pointing at the General Store;
//   - mid-batch with fuel to spare, the in-flight line and "stay at your post";
//   - mid-batch on his last bundle of firewood, the buy cue that sends him out
//     for more while the batch waits (a known edge: progress needs him
//     inside; recorded here, not endorsed);
//   - the distributor's own view: the Bloomery listed as the place to restock
//     iron.

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "ironmaster_makings_on_hand",
			summary: "Bloomery: Malcolm Reid at his post with 4 bog ore and 2 firewood (two batches' makings) and no iron. " +
				"His trade scene offers a batch of bar iron with produce — the makings are on hand.",
			build: ironmasterMakingsOnHand,
		},
		perceptionScenario{
			name: "ironmaster_out_of_ore_own_pit",
			summary: "Bloomery: no bog ore, firewood on hand, and his own Bog Ore Pit stocked 6 of 6. '## Your bushes to " +
				"harvest' sends him to the pit with move_to, and nothing tells him to make iron he has no ore for.",
			build: ironmasterOutOfOreOwnPit,
		},
		perceptionScenario{
			name: "ironmaster_out_of_firewood",
			summary: "Bloomery: ore on hand but no firewood, and Josiah stocks firewood. The restocking directory names " +
				"firewood at the General Store (destination: general_store).",
			build: ironmasterOutOfFirewood,
		},
		perceptionScenario{
			name: "ironmaster_batch_in_flight",
			summary: "Bloomery: a batch of bar iron in the furnace with about an hour left and 3 firewood (above the reorder " +
				"line). The in-flight line says it only moves along at his post, and he is told to stay at his post.",
			build: ironmasterBatchInFlight,
		},
		perceptionScenario{
			name: "ironmaster_batch_in_flight_low_firewood",
			summary: "Bloomery: the same batch, but on his last bundle of firewood. The restocking directory still names " +
				"the store for firewood, but the at-post line keeps him at the furnace while the batch is on (leaving " +
				"would pause it) and says the fetching can wait until it is done. Guard: " +
				"TestGoldensBatchInFlightNotSentToFetch.",
			build: ironmasterBatchInFlightLowFirewood,
		},
		perceptionScenario{
			name: "distributor_restocks_iron_from_the_bloomery",
			summary: "Bloomery: Josiah at his store with no iron on his shelf (iron buy entry, cap 20) and Malcolm holding " +
				"3 bars at the Bloomery. Josiah's restocking directory names the Bloomery as where to get iron.",
			build: distributorRestocksIronFromTheBloomery,
		},
		perceptionScenario{
			name: "ironmaster_woken_mid_batch_for_ore",
			summary: "LLM-1261 slice 4, the live 2026-12-07 14:15 ET prompt. A batch is half done, he has no ore and " +
				"3 firewood, and the forage restock warrant wakes him for bog ore. The wake line names the item by its " +
				"catalog plural ('bog ore', where live read the key 'bog_ore') and points at '## Your own sources to " +
				"restock from', which names the pit ('You own one source of it (Bog Ore Pit)', where live read '1 " +
				"bush(es) … ripe to pick'). Records that the at-post line still sends him out mid-batch.",
			build: ironmasterWokenMidBatchForOre,
		},
	)
}

const (
	bloomeryScenarioID = sim.StructureID("bloomery")
	bloomeryPitID      = sim.VillageObjectID("bog_ore_pit")
	ironmasterID       = sim.ActorID("malcolm")
	bloomeryJosiahID   = sim.ActorID("josiah")
)

// ironmaster is Malcolm Reid on shift (06:00–19:00) inside the Bloomery, with
// the live restock policy (migration LLM-1261-smelting): iron made, cap 10;
// bog ore foraged from his own pit, cap 8; firewood bought, cap 4.
func ironmaster(inv map[sim.ItemKind]int) *sim.ActorSnapshot {
	start, end := 360, 1140
	return &sim.ActorSnapshot{
		Kind:               sim.KindNPCStateful,
		DisplayName:        "Malcolm Reid",
		Role:               "ironmaster",
		State:              sim.StateIdle,
		Pos:                sim.TilePos{X: 0, Y: -126},
		WorkStructureID:    bloomeryScenarioID,
		InsideStructureID:  bloomeryScenarioID,
		ScheduleStartMin:   &start,
		ScheduleEndMin:     &end,
		Coins:              20,
		Goods:              sim.GoodsOf(inv),
		Needs:              map[sim.NeedKey]int{},
		BusinessownerState: &sim.BusinessownerState{Flavor: "reserved"},
		RestockPolicy: &sim.RestockPolicy{Restock: []sim.RestockEntry{
			{Item: "iron", Source: sim.RestockSourceProduce, Max: 10},
			{Item: "bog_ore", Source: sim.RestockSourceForage, Max: 8},
			{Item: "firewood", Source: sim.RestockSourceBuy, Max: 4},
		}},
	}
}

// bloomerySnapshot is the world at 10:00: the Bloomery (business, wholesaler,
// bloomery, his), his Bog Ore Pit east of it stocked 6 of 6 and remembered as
// his gather:bog_ore place, and Josiah at the General Store with firewood. The
// recipes are the live ones: 2 bog ore + 1 firewood -> 1 bar iron, 1.5 h.
func bloomerySnapshot(malcolm *sim.ActorSnapshot) *sim.Snapshot {
	now := 600
	zero := 0
	josiah := distributorKeeper(sim.TilePos{X: -59, Y: -96}, "")
	josiah.Goods = sim.GoodsOf(map[sim.ItemKind]int{"firewood": 12})
	vobjs, structs := distributorObjects()
	vobjs[sim.VillageObjectID(bloomeryScenarioID)] = &sim.VillageObject{
		ID:           sim.VillageObjectID(bloomeryScenarioID),
		Pos:          sim.WorldPos{X: 3200, Y: 320},
		OwnerActorID: ironmasterID,
		Tags:         []string{sim.TagBusiness, sim.TagWholesaler, "bloomery"},
	}
	structs[bloomeryScenarioID] = plainStructure(bloomeryScenarioID, "Bloomery")
	vobjs[bloomeryPitID] = &sim.VillageObject{
		ID:            bloomeryPitID,
		DisplayName:   "Bog Ore Pit",
		Pos:           sim.WorldPos{X: 3360, Y: 352},
		OwnerActorID:  ironmasterID,
		LoiterOffsetX: &zero,
		LoiterOffsetY: &zero,
		Refreshes: []*sim.ObjectRefresh{
			{Amount: 0, GatherItem: "bog_ore", AvailableQuantity: intp(6), MaxQuantity: intp(6)},
		},
	}
	malcolm.KnownPlaces = map[sim.PlaceRef]*sim.KnownPlace{
		sim.PlaceRef(bloomeryPitID): {Ref: sim.PlaceRef(bloomeryPitID), Kind: sim.PlaceKindObject, Affordances: []string{"gather:bog_ore"}},
	}
	return &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors:           map[sim.ActorID]*sim.ActorSnapshot{ironmasterID: malcolm, bloomeryJosiahID: josiah},
		Structures:       structs,
		VillageObjects:   vobjs,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"iron":     {Name: "iron", DisplayLabel: "Bar iron", DisplayLabelSingular: "bar of iron", DisplayLabelPlural: "bars of iron", Category: sim.ItemCategory("material")},
			"bog_ore":  {Name: "bog_ore", DisplayLabel: "Bog ore", DisplayLabelSingular: "lump of bog ore", DisplayLabelPlural: "bog ore", Category: sim.ItemCategory("material")},
			"firewood": {Name: "firewood", DisplayLabel: "Firewood", DisplayLabelSingular: "bundle of firewood", DisplayLabelPlural: "bundles of firewood", Category: sim.ItemCategory("material")},
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"iron": {
				OutputItem: "iron", OutputQty: 1, RateQty: 2, RatePerHours: 3,
				Inputs:         []sim.RecipeInput{{Item: "bog_ore", Qty: 2}, {Item: "firewood", Qty: 1}},
				WholesalePrice: 5, RetailPrice: 7,
			},
			"bog_ore":  {OutputItem: "bog_ore", OutputQty: 1, RateQty: 1, RatePerHours: 2, WholesalePrice: 1, RetailPrice: 1},
			"firewood": {OutputItem: "firewood", OutputQty: 1, RateQty: 1, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 3},
		},
		RestockReorderPct: 25,
	}
}

func ironmasterMakingsOnHand() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return bloomerySnapshot(ironmaster(map[sim.ItemKind]int{"bog_ore": 4, "firewood": 2})), ironmasterID, nil
}

func ironmasterOutOfOreOwnPit() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return bloomerySnapshot(ironmaster(map[sim.ItemKind]int{"firewood": 3})), ironmasterID, nil
}

func ironmasterOutOfFirewood() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return bloomerySnapshot(ironmaster(map[sim.ItemKind]int{"bog_ore": 6})), ironmasterID, nil
}

func ironmasterMidBatch(firewood int) (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	malcolm := ironmaster(map[sim.ItemKind]int{"bog_ore": 2, "firewood": firewood})
	malcolm.ProductionItem = "iron"
	malcolm.ProductionBatchQty = 1
	malcolm.ProductionRemainingSeconds = 3600
	return bloomerySnapshot(malcolm), ironmasterID, nil
}

func ironmasterBatchInFlight() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return ironmasterMidBatch(3)
}

func ironmasterBatchInFlightLowFirewood() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	return ironmasterMidBatch(1)
}

func distributorRestocksIronFromTheBloomery() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	snap := bloomerySnapshot(ironmaster(map[sim.ItemKind]int{"iron": 3, "bog_ore": 2}))
	josiah := snap.Actors[bloomeryJosiahID]
	josiah.Coins = 60
	josiah.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{
		{Item: "iron", Source: sim.RestockSourceBuy, Max: 20},
		{Item: "firewood", Source: sim.RestockSourceBuy, Max: 20},
	}}
	return snap, bloomeryJosiahID, nil
}

// ironmasterWokenMidBatchForOre is the live wake: half a batch left, no ore,
// and the forage restock warrant for bog ore from his own pit.
func ironmasterWokenMidBatchForOre() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
	malcolm := ironmaster(map[sim.ItemKind]int{"firewood": 3})
	malcolm.ProductionItem = "iron"
	malcolm.ProductionBatchQty = 1
	malcolm.ProductionRemainingSeconds = 1740
	warrants := []sim.WarrantMeta{{
		TriggerActorID: ironmasterID,
		Reason:         sim.RestockWarrantReason{Item: "bog_ore", Source: sim.RestockSourceForage, Ground: sim.ForageGroundOwn},
	}}
	return bloomerySnapshot(malcolm), ironmasterID, warrants
}

// TestGoldensBloomeryForageCueFitsAPit pins what the live 2026-12-07 prompt got
// wrong (slice 4): the wake names bog ore by its catalog plural, the owned-source
// cue names the pit, and no bush wording survives anywhere in the prompt — it
// leaked from three places at once (the wake line, the section, the at-post
// step-out line). The distant cue also never names the gather tool (LLM-59/79).
func TestGoldensBloomeryForageCueFitsAPit(t *testing.T) {
	out := renderScenario(perceptionScenario{name: "ironmaster_woken_mid_batch_for_ore", build: ironmasterWokenMidBatchForOre})
	for _, want := range []string{
		"Your stock of bog ore is running low — see Your own sources to restock from.",
		"## Your own sources to restock from",
		"You own one source of it (Bog Ore Pit), 6 ready to take now.",
		`Use move_to with destination "bog_ore_pit" to walk out to it.`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, banned := range []string{"bog_ore is", "bush", "ripe", "pick", "You grow them"} {
		if strings.Contains(out, banned) {
			t.Errorf("bush wording %q survives in the ironmaster's prompt:\n%s", banned, out)
		}
	}
	if section := promptSection(out, "## "+ownForageSection); strings.Contains(section, "gather") {
		t.Errorf("the distant owned-source cue names the gather tool (LLM-59/79):\n%s", section)
	}
}

// TestGoldensBloomeryLoopCues pins what each Bloomery scenario must and must
// not say, so the loop cannot quietly lose a step: ore from his own pit,
// firewood from the store, the make offered only with the makings, the batch
// left alone while it runs, and the distributor sent to the Bloomery for iron.
// It pins the purchase ROUTE, not a completed wholesale sale.
func TestGoldensBloomeryLoopCues(t *testing.T) {
	const startBatch = "Start a batch with produce"
	render := func(name string, build func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta)) string {
		return renderScenario(perceptionScenario{name: name, build: build})
	}

	onHand := render("ironmaster_makings_on_hand", ironmasterMakingsOnHand)
	if trade := promptSection(onHand, "## Your trade"); !strings.Contains(trade, "bars of iron") ||
		!strings.Contains(trade, "you have the makings") || !strings.Contains(trade, startBatch) {
		t.Errorf("makings on hand: no start-batch offer for bar iron in his trade scene:\n%s", onHand)
	}

	noOre := render("ironmaster_out_of_ore_own_pit", ironmasterOutOfOreOwnPit)
	if pit := promptSection(noOre, "## "+ownForageSection); !strings.Contains(pit, "Bog ore") ||
		!strings.Contains(pit, `destination "bog_ore_pit"`) {
		t.Errorf("out of ore: no walk to his own pit for bog ore:\n%s", noOre)
	}
	if strings.Contains(noOre, startBatch) {
		t.Errorf("out of ore: told to start a batch he has no ore for:\n%s", noOre)
	}

	noWood := render("ironmaster_out_of_firewood", ironmasterOutOfFirewood)
	if route := restockRoute(restockingSection(noWood), "Firewood"); !strings.Contains(route, "destination: general_store") {
		t.Errorf("out of firewood: the firewood entry does not send him to the store (route %q):\n%s", route, noWood)
	}
	if strings.Contains(noWood, startBatch) {
		t.Errorf("out of firewood: told to start a batch he has no firewood for:\n%s", noWood)
	}

	running := render("ironmaster_batch_in_flight", ironmasterBatchInFlight)
	for _, want := range []string{"You are making a batch of Bar iron", "it only moves along while you're at your post",
		"stay and look after your work"} {
		if !strings.Contains(running, want) {
			t.Errorf("batch in flight: missing %q:\n%s", want, running)
		}
	}
	for _, banned := range []string{startBatch, "## Restocking"} {
		if strings.Contains(running, banned) {
			t.Errorf("batch in flight with fuel to spare: %q rendered:\n%s", banned, running)
		}
	}

	josiah := render("distributor_restocks_iron_from_the_bloomery", distributorRestocksIronFromTheBloomery)
	if route := restockRoute(restockingSection(josiah), "Bar iron"); !strings.Contains(route, "destination: bloomery") {
		t.Errorf("distributor: the iron entry does not send him to the Bloomery (route %q):\n%s", route, josiah)
	}
}

// restockRoute is the "  - buy from …" lines under the restocking entry for
// the good labelled label ("- You have N <label> on hand"), or "".
func restockRoute(section, label string) string {
	lines := strings.Split(section, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "- ") || !strings.Contains(line, " "+label+" on hand") {
			continue
		}
		var route []string
		for _, next := range lines[i+1:] {
			if !strings.HasPrefix(next, "  ") {
				break
			}
			route = append(route, strings.TrimSpace(next))
		}
		return strings.Join(route, "\n")
	}
	return ""
}
