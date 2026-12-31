package perception

import (
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// corn_golden_test.go — LLM-1623: what the villagers read about corn. The farmer takes it
// from his crib, a store that only the harvest fills; the miller buys it of him and grinds it;
// the tavernkeeper needs the meal for his hasty pudding.

const (
	cornFarmerID = sim.ActorID("moses")
	cornCribID   = sim.VillageObjectID("corn_crib")
)

func init() {
	perceptionScenarios = append(perceptionScenarios,
		perceptionScenario{
			name: "farmer_low_on_corn_full_crib",
			summary: "LLM-1623: Moses James at his farm with one basket of corn, 400 in his crib. The section on his own " +
				"sources names the crib, says how much there is and sends him there with move_to.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return cornSnapshot(400), cornFarmerID, nil },
		},
		perceptionScenario{
			name: "farmer_low_on_corn_empty_crib",
			summary: "LLM-1623: the same, but the crib is empty until the next harvest. Nothing comes back by itself, so " +
				"nothing sends him there or tells him to check back later.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return cornSnapshot(0), cornFarmerID, nil },
		},
		perceptionScenario{
			name: "farmer_at_his_crib_with_room",
			summary: "LLM-1654: Moses James stands at his crib with one basket of corn and room for nine more. He is told " +
				"that he can gather here.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return atTheCrib(1), cornFarmerID, nil },
		},
		perceptionScenario{
			name: "farmer_at_his_crib_with_no_room",
			summary: "LLM-1654: the same with ten baskets, all he has room for. The crib is not offered to him: gather " +
				"would refuse, and the corn has to last the year.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return atTheCrib(10), cornFarmerID, nil },
		},
		perceptionScenario{
			name: "miller_out_of_corn",
			summary: "LLM-1623: Joseph Scott at the Mill has no corn left for cornmeal. The restocking directory sends " +
				"him to James Farm, where the farmer has some; he may buy it there because he grinds it.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return cornSnapshot(400), "joseph", nil },
		},
		perceptionScenario{
			name: "tavernkeeper_low_on_cornmeal",
			summary: "LLM-1623: John Ellis at the Tavern has milk and water for hasty pudding, but no cornmeal. He is " +
				"sent to the General Store for it, and is not told to cook what he cannot.",
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return cornSnapshot(400), "john", nil },
		},
	)
}

// atTheCrib is cornSnapshot with the farmer outdoors at his full crib, carrying some corn.
func atTheCrib(carried int) *sim.Snapshot {
	snap := cornSnapshot(400)
	moses := snap.Actors[cornFarmerID]
	moses.InsideStructureID, moses.Pos = "", sim.TilePos{X: 20, Y: 21}
	moses.Goods.Set("corn", carried)
	snap.VillageObjects[cornCribID].AssetID = "crib"
	snap.Assets = map[sim.AssetID]*sim.Asset{"crib": {ID: "crib", Name: "Corn Crib"}}
	return snap
}

// The cue at the crib, and with it the gather tool, goes away when he has no room (LLM-1654).
func TestTheCribIsOfferedOnlyToHimWhoHasRoom(t *testing.T) {
	for carried, want := range map[int]bool{0: true, 9: true, 10: false, 380: false} {
		snap := atTheCrib(carried)
		if _, _, ok := findGatherableCue(snap, cornFarmerID, snap.Actors[cornFarmerID]); ok != want {
			t.Errorf("with %d baskets the crib is offered: %v, want %v", carried, ok, want)
		}
	}
}

// cornSnapshot is the farm, the crib with stock in it, the Mill, the store and the Tavern at
// 16:00, each with its keeper. The recipes are those of the migration LLM-1623b.
func cornSnapshot(stock int) *sim.Snapshot {
	now, zero, one := 960, 0, 1
	keeper := func(name string, x int, at sim.StructureID, flavor string, coins int, inv map[sim.ItemKind]int, lines ...sim.RestockEntry) *sim.ActorSnapshot {
		return &sim.ActorSnapshot{
			Kind: sim.KindNPCShared, DisplayName: name, State: sim.StateIdle, Pos: sim.TilePos{X: x, Y: 10},
			WorkStructureID: at, InsideStructureID: at, Coins: coins, Goods: sim.GoodsOf(inv), Needs: map[sim.NeedKey]int{},
			BusinessownerState: &sim.BusinessownerState{Flavor: flavor}, RestockPolicy: &sim.RestockPolicy{Restock: lines},
		}
	}
	line := func(item sim.ItemKind, source sim.RestockSource, most int) sim.RestockEntry {
		return sim.RestockEntry{Item: item, Source: source, Max: most}
	}
	moses := keeper("Moses James", 40, "james_farm", "steady", 78, map[sim.ItemKind]int{"corn": 1}, line("corn", sim.RestockSourceForage, 10))
	moses.KnownPlaces = map[sim.PlaceRef]*sim.KnownPlace{
		sim.PlaceRef(cornCribID): {Ref: sim.PlaceRef(cornCribID), Kind: sim.PlaceKindObject, Affordances: []string{"gather:corn"}},
	}
	josiah := distributorKeeper(sim.TilePos{X: 10, Y: 10}, "")
	josiah.Goods = sim.GoodsOf(map[sim.ItemKind]int{"cornmeal": 8})
	josiah.RestockPolicy = &sim.RestockPolicy{Restock: []sim.RestockEntry{line("cornmeal", sim.RestockSourceBuy, 10)}}
	objects, structures := distributorObjects()
	place := func(id sim.StructureID, name string, x int, owner sim.ActorID, tags ...string) {
		objects[sim.VillageObjectID(id)] = &sim.VillageObject{ID: sim.VillageObjectID(id), Pos: sim.TilePos{X: x, Y: 10}.Center(), OwnerActorID: owner, Tags: tags}
		structures[id] = plainStructure(id, name)
	}
	place("james_farm", "James Farm", 40, cornFarmerID, sim.TagBusiness, sim.TagFarm, sim.TagWholesaler)
	place("mill", "Mill", 60, "joseph", sim.TagBusiness, sim.TagWholesaler)
	place("tavern", "Tavern", 80, "john", sim.TagBusiness)
	objects[cornCribID] = &sim.VillageObject{
		ID: cornCribID, DisplayName: "Corn Crib", Pos: sim.TilePos{X: 20, Y: 20}.Center(), OwnerActorID: cornFarmerID, LoiterOffsetX: &zero, LoiterOffsetY: &one,
		Refreshes: []*sim.ObjectRefresh{{GatherItem: "corn", AvailableQuantity: intp(stock), MaxQuantity: intp(480), RefreshMode: sim.RefreshModePeriodic}},
	}
	kind := func(name sim.ItemKind, label, singular, plural, category string) *sim.ItemKindDef {
		return &sim.ItemKindDef{Name: name, DisplayLabel: label, DisplayLabelSingular: singular, DisplayLabelPlural: plural, Category: sim.ItemCategory(category)}
	}
	return &sim.Snapshot{
		LocalMinuteOfDay: &now,
		NeedThresholds:   sim.NeedThresholds{},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			cornFarmerID: moses,
			"josiah":     josiah,
			"joseph": keeper("Joseph Scott", 60, "mill", "steady", 50, map[sim.ItemKind]int{"cornmeal": 2},
				line("cornmeal", sim.RestockSourceProduce, 10), line("corn", sim.RestockSourceBuy, 20)),
			"john": keeper("John Ellis", 80, "tavern", "steady", 335, map[sim.ItemKind]int{"milk": 6, "water": 12},
				line("hasty_pudding", sim.RestockSourceProduce, 12), line("cornmeal", sim.RestockSourceBuy, 6), line("milk", sim.RestockSourceBuy, 12), line("water", sim.RestockSourceForage, 20)),
		},
		Structures:     structures,
		VillageObjects: objects,
		ItemKinds: map[sim.ItemKind]*sim.ItemKindDef{
			"corn":          kind("corn", "Corn", "basket of corn", "baskets of corn", "material"),
			"cornmeal":      kind("cornmeal", "Cornmeal", "sack of cornmeal", "sacks of cornmeal", "material"),
			"hasty_pudding": kind("hasty_pudding", "Hasty pudding", "bowl of hasty pudding", "bowls of hasty pudding", "food"),
			"milk":          kind("milk", "Milk", "jug of milk", "jugs of milk", "drink"),
			"water":         kind("water", "Water", "cup of water", "cups of water", "drink"),
		},
		Recipes: map[sim.ItemKind]*sim.ItemRecipe{
			"corn": {OutputItem: "corn", OutputQty: 1, RateQty: 3, RatePerHours: 1, WholesalePrice: 2, RetailPrice: 2},
			"cornmeal": {OutputItem: "cornmeal", OutputQty: 5, RateQty: 4, RatePerHours: 1, WholesalePrice: 4, RetailPrice: 5,
				Inputs: []sim.RecipeInput{{Item: "corn", Qty: 5}}},
			"hasty_pudding": {OutputItem: "hasty_pudding", OutputQty: 6, RateQty: 8, RatePerHours: 1, WholesalePrice: 3, RetailPrice: 4,
				Inputs: []sim.RecipeInput{{Item: "cornmeal", Qty: 2}, {Item: "milk", Qty: 2}, {Item: "water", Qty: 3}}},
		},
		RestockReorderPct: 25,
	}
}

// TestGoldensCornGoesFromTheCribToThePot pins what each of the four must and must not read.
func TestGoldensCornGoesFromTheCribToThePot(t *testing.T) {
	read := func(stock int, who sim.ActorID) string {
		return renderScenario(perceptionScenario{name: "corn", build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return cornSnapshot(stock), who, nil }})
	}
	// The crib is empty and the farmer has sold his last basket.
	soldOut := renderScenario(perceptionScenario{name: "corn", build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) {
		snap := cornSnapshot(0)
		snap.Actors[cornFarmerID].Goods.Set("corn", 0)
		return snap, "joseph", nil
	}})
	const toTheFarm, toTheStore = "- buy from James Farm (destination: james_farm)", "- buy from The General Store (destination: general_store)"
	for _, c := range []struct {
		name, prompt string
		has, hasNot  []string
	}{
		{"the farmer", read(400, cornFarmerID), []string{"You own one source of it (Corn Crib), 400 ready to take now.", `"corn_crib"`}, []string{"bush", "none ready"}},
		{"the farmer with an empty crib", read(0, cornFarmerID), nil, []string{"## " + ownForageSection, "corn_crib", "check back later"}},
		{"the miller", read(400, "joseph"), []string{toTheFarm}, []string{toTheStore}},
		{"the miller, while the farmer has a basket left", read(0, "joseph"), []string{toTheFarm}, nil},
		{"the miller with no corn anywhere", soldOut, nil, []string{"james_farm"}},
		{"the tavernkeeper", read(400, "john"), []string{toTheStore}, []string{"James Farm", "Mill", "Start a batch"}},
	} {
		for _, want := range c.has {
			if !strings.Contains(c.prompt, want) {
				t.Errorf("%s does not read %q:\n%s", c.name, want, c.prompt)
			}
		}
		for _, no := range c.hasNot {
			if strings.Contains(c.prompt, no) {
				t.Errorf("%s reads %q:\n%s", c.name, no, c.prompt)
			}
		}
	}
}

// ofTheYear puts a field that follows the year, the crib's own asset and a date into
// cornSnapshot. The tags are those of the migrations LLM-1623a and c.
func ofTheYear(stock int, month time.Month) *sim.Snapshot {
	snap := cornSnapshot(stock)
	snap.LocalDateUTC = time.Date(2027, month, 12, 0, 0, 0, 0, time.UTC)
	snap.Assets = map[sim.AssetID]*sim.Asset{
		"corn": {ID: "corn", States: []sim.AssetState{{ID: 1, State: "tall", Tags: []string{"month-7"}}}},
		"crib": {ID: "crib", States: []sim.AssetState{{ID: 2, State: "fill0", Tags: []string{"fill-0"}}}},
	}
	snap.VillageObjects[cornCribID].AssetID = "crib"
	snap.VillageObjects["corn-1"] = &sim.VillageObject{ID: "corn-1", AssetID: "corn", OwnerActorID: cornFarmerID, Pos: sim.TilePos{X: 21, Y: 24}.Center()}
	return snap
}

func init() {
	for _, s := range []struct {
		name, summary string
		stock         int
		month         time.Month
		who           sim.ActorID
	}{
		{"farmer_corn_in_january", "LLM-1623: Moses James at his farm in January: a bare field and a full crib that has to last.", 400, time.January, cornFarmerID},
		{"farmer_corn_in_july", "LLM-1623: the same in July: tall corn, and a crib that is close to empty.", 60, time.July, cornFarmerID},
		{"farmer_corn_in_october", "LLM-1623: the same in October: the shocks stand in the field, and nothing says that corn must last.", 200, time.October, cornFarmerID},
		{"miller_reads_nothing_of_the_field", "LLM-1623: the miller has no field, so he reads nothing of the corn's year.", 400, time.January, "joseph"},
	} {
		perceptionScenarios = append(perceptionScenarios, perceptionScenario{name: s.name, summary: s.summary,
			build: func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return ofTheYear(s.stock, s.month), s.who, nil }})
	}
}

// husking is October with four shocks, of which so many still stand.
func husking(standing int) *sim.Snapshot {
	snap := ofTheYear(200, time.October)
	snap.Assets["shock"] = &sim.Asset{ID: "shock", States: []sim.AssetState{
		{ID: 3, State: "autumn", Tags: []string{"month-10", "harvest-24"}}, {ID: 4, State: "stubble", Tags: []string{"month-12"}}}}
	for i := range 4 {
		id, state := sim.VillageObjectID([]string{"s1", "s2", "s3", "s4"}[i]), "stubble"
		if i < standing {
			state = "autumn"
		}
		snap.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: "shock", CurrentState: state, OwnerActorID: cornFarmerID, Pos: sim.TilePos{X: 22 + i, Y: 26}.Center()}
	}
	return snap
}

func init() {
	perceptionScenarios = append(perceptionScenarios, perceptionScenario{
		name:    "farmer_husking_his_shocks",
		summary: "LLM-1623: Moses James in October with one of four shocks still standing. He reads that most are husked.",
		build:   func() (*sim.Snapshot, sim.ActorID, []sim.WarrantMeta) { return husking(1), cornFarmerID, nil },
	})
}

func TestOwnCornInTheHarvest(t *testing.T) {
	for standing, want := range map[int]string{4: "stands in the field in shocks", 3: "begun to husk", 2: "begun to husk", 1: "Most of the shocks are husked", 0: "No shocks stand in the field"} {
		var b strings.Builder
		renderOwnCorn(&b, buildOwnCorn(husking(standing), cornFarmerID))
		if got := b.String(); !strings.Contains(got, want) {
			t.Errorf("%d of 4 stand: %q, want %q in it", standing, got, want)
		}
	}
}

// TestOwnCornThroughTheYear: a sentence for each month and each filling, only for the farmer
// at his post.
func TestOwnCornThroughTheYear(t *testing.T) {
	for month, want := range []string{"bare", "bare", "bare", "first shoots", "first shoots", "knee-high", "taller than a man", "taller than a man", "in shocks", "in shocks", "in shocks", "bare"} {
		var b strings.Builder
		renderOwnCorn(&b, buildOwnCorn(ofTheYear(400, time.Month(month+1)), cornFarmerID))
		if got := b.String(); !strings.Contains(got, want) || !strings.HasPrefix(got, "## Your corn\n") || !strings.HasSuffix(got, ".\n\n") {
			t.Errorf("month %d: %q, want %q in it", month+1, got, want)
		}
	}
	for stock, want := range map[int]string{0: "is empty, and there is no more", 1: "close to empty, and it has to last", 120: "close to empty", 121: "less than half", 240: "less than half", 241: "over half", 360: "over half", 361: "full of corn", 480: "full of corn"} {
		var b strings.Builder
		renderOwnCorn(&b, buildOwnCorn(ofTheYear(stock, time.March), cornFarmerID))
		if got := b.String(); !strings.Contains(got, want) {
			t.Errorf("%d in the crib: %q, want %q in it", stock, got, want)
		}
	}
	// Another store of his does not count.
	other := ofTheYear(100, time.March)
	other.VillageObjects["barn"] = &sim.VillageObject{ID: "barn", AssetID: "crib", OwnerActorID: cornFarmerID,
		Refreshes: []*sim.ObjectRefresh{{GatherItem: "wheat", AvailableQuantity: intp(900), MaxQuantity: intp(900)}}}
	if v := buildOwnCorn(other, cornFarmerID); v == nil || v.Full != 1 {
		t.Errorf("with a full barn of wheat beside it the crib reads %+v", v)
	}
	away := ofTheYear(400, time.March)
	away.Actors[cornFarmerID].InsideStructureID = "tavern"
	if Build(away, cornFarmerID, nil).OwnCorn != nil {
		t.Error("he reads it at the Tavern too")
	}
}
