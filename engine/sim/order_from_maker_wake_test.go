package sim_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/perception"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// order_from_maker_wake_test.go — LLM-1430: what wakes a villager and what she then reads
// agree on where a good is to be had, for one set of states of the smith's shelf.

// smithShelf is one state of the village's only maker of shovels and nails.
type smithShelf struct {
	name string
	set  func(w *sim.World, at time.Time)
	// shopBuys: a shop out of shovels can restock from him. upkeep: what the farm and
	// repair cues say of him ("" = no place).
	shopBuys bool
	upkeep   string
}

var smithShelves = []smithShelf{
	{"some to spare", func(w *sim.World, _ time.Time) {}, true, "buy from Blacksmith"},
	{"all owed", func(w *sim.World, at time.Time) {
		for i, item := range []sim.ItemKind{sim.ShovelItemKind, sim.NailItemKind} {
			id := sim.OrderID(i + 1)
			w.Orders[id] = &sim.Order{ID: id, State: sim.OrderStateReady, SellerID: "ezekiel", BuyerID: "moses", ConsumerIDs: []sim.ActorID{"moses"}, Item: item, Qty: 9, Amount: 9,
				CreatedAt: at, ExpiresAt: at.Add(24 * time.Hour)}
		}
	}, true, "makes them to order"},
	{"empty", func(w *sim.World, _ time.Time) { w.Actors["ezekiel"].Inventory = map[sim.ItemKind]int{} }, false, "makes them to order"},
	{"empty, and found shut", func(w *sim.World, at time.Time) {
		w.Actors["ezekiel"].Inventory = map[sim.ItemKind]int{}
		for _, id := range []sim.ActorID{"elizabeth", "josiah"} {
			w.Actors[id].Observed.Observe(sim.ObservedStateKey{StructureID: "smithy", Condition: sim.ObservedClosed}, at)
		}
	}, false, ""},
	{"no smith", func(w *sim.World, _ time.Time) { delete(w.Actors, "ezekiel") }, false, ""},
}

// TestUpkeepWakeAndCueAgree: the restock wake fires exactly when the "## Restocking" cue
// names a place. The wakes for farm upkeep and repair ask for no seller, so they fire in
// every state, and the owner always wakes to a cue that says what she needs; where she can
// get it, the cue names the place.
func TestUpkeepWakeAndCueAgree(t *testing.T) {
	for _, tc := range smithShelves {
		t.Run(tc.name, func(t *testing.T) {
			w, stop := upkeepVillage(t)
			defer stop()
			at := time.Now().UTC()
			mustSend(t, w, func(world *sim.World) { tc.set(world, at) })
			snap := w.Published()
			restock := perception.Build(snap, "josiah", nil).Restocking

			var restockWake, farmWake, repairWake bool
			mustSend(t, w, func(world *sim.World) {
				woken := func(id sim.ActorID, kind sim.WarrantKind) bool {
					found := false
					for _, m := range world.Actors[id].Warrants {
						found = found || m.Reason.Kind() == kind
					}
					sim.ClearWarrant(world.Actors[id])
					return found
				}
				if _, err := sim.EvaluateRestock(at).Fn(world); err != nil {
					t.Errorf("EvaluateRestock: %v", err)
				}
				restockWake = woken("josiah", sim.WarrantKindRestock)
				sim.AssessFarmUpkeep(world, at)
				farmWake = woken("elizabeth", sim.WarrantKindFarmUpkeep)
				sim.AccrueSaleWear(world, "elizabeth", 10, at) // 395 + 10 crosses the repair line at 400
				repairWake = woken("elizabeth", sim.WarrantKindStallRepair)
			})

			if restockWake != tc.shopBuys || restock.HasWalkToSupplier() != tc.shopBuys {
				t.Errorf("restock wake = %v, cue names a place = %v, want both %v", restockWake, restock.HasWalkToSupplier(), tc.shopBuys)
			}
			if !farmWake || !repairWake {
				t.Errorf("farm upkeep wake = %v, repair wake = %v, want both", farmWake, repairWake)
			}
			her := perception.Render(perception.Build(w.Published(), "elizabeth", nil), perception.DefaultRenderConfig())
			text := her.Text + her.EphemeralText
			for _, head := range []string{"## Farm upkeep\n", "## Your business\n"} {
				_, section, ok := strings.Cut(text, head)
				if !ok {
					t.Fatalf("no %q in:\n%s", head, text)
				}
				section, _, _ = strings.Cut(section, "\n## ")
				if named := strings.Contains(section, "(destination: smithy)"); named != (tc.upkeep != "") || !strings.Contains(section, tc.upkeep) {
					t.Errorf("%q: want %q in:\n%s", head, tc.upkeep, section)
				}
			}
		})
	}
}

// TestUpkeepCue_AfterEmptySmithy follows Elizabeth when the smith is out: she is sent to the
// forge once. When she has found it shut, the cue says so, names no place and no longer
// reads "from the blacksmith", which alone made her walk there (LLM-1430, live), and the
// steer to her post is back. When the memory lapses she is sent again.
func TestUpkeepCue_AfterEmptySmithy(t *testing.T) {
	w, stop := upkeepVillage(t)
	defer stop()
	at := time.Now().UTC()
	allDay := [2]int{0, 24 * 60}
	mustSend(t, w, func(world *sim.World) {
		her, smith := world.Actors["elizabeth"], world.Actors["ezekiel"]
		smith.Inventory = map[sim.ItemKind]int{}
		smith.InsideStructureID = "store" // he is out
		her.ScheduleStartMin, her.ScheduleEndMin = &allDay[0], &allDay[1]
		her.InsideStructureID, her.Pos = "", sim.WorldPos{X: 5000, Y: 5000}.Tile() // on the road
	})
	read := func() (section string, toWork bool) {
		p := perception.Build(w.Published(), "elizabeth", nil)
		out := perception.Render(p, perception.DefaultRenderConfig())
		_, section, _ = strings.Cut(out.Text+out.EphemeralText, "## Farm upkeep\n")
		section, _, _ = strings.Cut(section, "\n## ")
		return section, p.DutySteer != nil && p.DutySteer.ToWork
	}
	if section, toWork := read(); !strings.Contains(section, "(destination: smithy)") || toWork {
		t.Fatalf("on the way there: steered to her post = %v, cue:\n%s", toWork, section)
	}

	mustSend(t, w, func(world *sim.World) {
		her := world.Actors["elizabeth"]
		her.InsideStructureID = "smithy"
		sim.HandleClosedBusinessOnArrival(world, &sim.ActorArrived{ActorID: her.ID, FinalStructureID: "smithy", At: at})
	})
	for _, inside := range []sim.StructureID{"smithy", ""} { // there, and on the way home
		mustSend(t, w, func(world *sim.World) { world.Actors["elizabeth"].InsideStructureID = inside })
		section, toWork := read()
		if !strings.Contains(section, "You called at the Blacksmith not long ago and found it shut.") ||
			strings.Contains(section, "(destination: ") || strings.Contains(section, "from the blacksmith") || !toWork {
			t.Errorf("inside %q: steered to her post = %v, cue:\n%s", inside, toWork, section)
		}
	}

	mustSend(t, w, func(world *sim.World) {
		world.Actors["elizabeth"].Observed.Observe(sim.ObservedStateKey{StructureID: "smithy", Condition: sim.ObservedClosed},
			at.Add(-sim.ClosedBusinessMemoryTTL-time.Minute))
	})
	if section, _ := read(); !strings.Contains(section, "(destination: smithy)") {
		t.Errorf("the memory has lapsed, and she is not sent again:\n%s", section)
	}
}

// upkeepVillage: Elizabeth at her worn farm with no shovel and no nail, Josiah's shop out
// of shovels, and Ezekiel, who makes both and holds 9 of each.
func upkeepVillage(t *testing.T) (*sim.World, func()) {
	t.Helper()
	repo, handles := mem.NewRepository()
	handles.Assets.Seed(map[sim.AssetID]*sim.Asset{"house": {ID: "house", Name: "House"}})
	zero := 0
	objects := map[sim.VillageObjectID]*sim.VillageObject{}
	structures := map[sim.StructureID]*sim.Structure{}
	for i, p := range []struct {
		id, name string
		owner    sim.ActorID
		tags     []string
		wear     int
	}{
		{"farm", "Ellis Farm", "elizabeth", []string{sim.TagBusiness, sim.TagFarm}, 395},
		{"store", "General Store", "josiah", []string{sim.TagBusiness, sim.TagDistributor}, 0},
		{"smithy", "Blacksmith", "ezekiel", []string{sim.TagBusiness}, 0},
	} {
		objects[sim.VillageObjectID(p.id)] = &sim.VillageObject{ID: sim.VillageObjectID(p.id), DisplayName: p.name, AssetID: "house", CurrentState: "open",
			LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: float64(100 + 1000*i), Y: 100}, OwnerActorID: p.owner, Tags: p.tags, Wear: p.wear}
		structures[sim.StructureID(p.id)] = &sim.Structure{ID: sim.StructureID(p.id), DisplayName: p.name, Tags: p.tags}
	}
	handles.VillageObjects.Seed(objects)
	handles.Structures.Seed(structures)
	person := func(id sim.ActorID, name string, at sim.StructureID, coins int, goods map[sim.ItemKind]int, trade ...sim.RestockEntry) *sim.Actor {
		return &sim.Actor{ID: id, DisplayName: name, Kind: sim.KindNPCShared, LLMAgent: string(id), State: sim.StateIdle, Coins: coins, Inventory: goods,
			WorkStructureID: at, InsideStructureID: at, RestockPolicy: &sim.RestockPolicy{Restock: trade}, RecentActions: sim.NewRingBuffer[sim.Action](4)}
	}
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		"elizabeth": person("elizabeth", "Elizabeth Ellis", "farm", 95, map[sim.ItemKind]int{}),
		"josiah": person("josiah", "Josiah Thorne", "store", 95, map[sim.ItemKind]int{},
			sim.RestockEntry{Item: sim.ShovelItemKind, Source: sim.RestockSourceBuy, Max: 5}),
		"ezekiel": person("ezekiel", "Ezekiel Crane", "smithy", 0, map[sim.ItemKind]int{sim.ShovelItemKind: 9, sim.NailItemKind: 9},
			sim.RestockEntry{Item: sim.ShovelItemKind, Source: sim.RestockSourceProduce, Max: 9},
			sim.RestockEntry{Item: sim.NailItemKind, Source: sim.RestockSourceProduce, Max: 9}),
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	mustSend(t, w, func(world *sim.World) {
		world.Settings.RestockReorderPct = sim.DefaultRestockReorderPct
		world.Settings.FarmUpkeepFloor, world.Settings.FarmUpkeepCoinsPerShovel = 30, 20
		world.Settings.StallWearPerCoin, world.Settings.StallNailsPerRepair = 1, 5
		world.Settings.StallWearRepairThreshold, world.Settings.StallWearDegradeThreshold = 400, 600
		world.Recipes = map[sim.ItemKind]*sim.ItemRecipe{
			sim.ShovelItemKind: {OutputItem: sim.ShovelItemKind, OutputQty: 1, RateQty: 1, RatePerHours: 4},
			sim.NailItemKind:   {OutputItem: sim.NailItemKind, OutputQty: 5, RateQty: 5, RatePerHours: 1},
		}
	})
	return w, func() { cancel(); <-done }
}
