package perception

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

// labor_en_route_place_test.go — LLM-1408. On 2026-12-20 Lewis Walker, told to
// "make your way to their workplace" for Elizabeth Ellis, walked to the Ellis
// Residence and not the Ellis Farm. The en-route line now names the farm; this test
// checks that the name it shows is one move_to takes to the farm, and not to the
// house with the same family name, which stands nearer to him.

const (
	placeLewis     = sim.ActorID("lewis")
	placeElizabeth = sim.ActorID("elizabeth")
	placeFarm      = sim.StructureID("ellis_farm")
	placeHouse     = sim.StructureID("ellis_residence")
)

func TestEnRouteLinePlaceResolvesByMoveTo(t *testing.T) {
	// The line the worker reads, built from a snapshot of the job.
	snap := &sim.Snapshot{
		PublishedAt: time.Date(2026, 12, 20, 14, 30, 0, 0, time.UTC),
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			placeLewis: {DisplayName: "Lewis Walker", Pos: sim.TilePos{X: 130, Y: 112}},
			placeElizabeth: {DisplayName: "Elizabeth Ellis", WorkStructureID: placeFarm, HomeStructureID: placeHouse,
				InsideStructureID: placeHouse},
		},
		Structures: map[sim.StructureID]*sim.Structure{
			placeFarm:  plainStructure(placeFarm, "Ellis Farm"),
			placeHouse: plainStructure(placeHouse, "Ellis Residence"),
		},
		LaborLedger: map[sim.LaborID]*sim.LaborOffer{
			7: {ID: 7, WorkerID: placeLewis, EmployerID: placeElizabeth, Reward: 10, DurationMin: 120,
				State: sim.LaborStateEnRoute},
		},
	}
	v := buildLaborEnRoute(snap, placeLewis)
	if v == nil {
		t.Fatal("no en_route view")
	}
	var b strings.Builder
	renderLaborEnRoute(&b, v, func(sim.ActorID) string { return "Elizabeth Ellis" })
	const want = "make your way to their workplace, the Ellis Farm, and get to work"
	if !strings.Contains(b.String(), want) {
		t.Fatalf("line %q does not contain %q", b.String(), want)
	}

	// The same name, exactly as shown, through the move_to command in a world where
	// the house is nearer to him than the farm.
	repo, handles := mem.NewRepository()
	grass := make([]byte, sim.StartMapW*sim.StartMapH)
	for i := range grass {
		grass[i] = sim.TerrainLightGrass
	}
	handles.Terrain.Seed(&sim.Terrain{Area: sim.StartArea(), Data: grass})
	handles.Assets.Seed(leftShopAssets())
	at := func(x, y int) sim.WorldPos {
		return sim.WorldPos{X: float64(x-sim.PadX) * sim.TileSize, Y: float64(y-sim.PadY) * sim.TileSize}
	}
	handles.VillageObjects.Seed(map[sim.VillageObjectID]*sim.VillageObject{
		sim.VillageObjectID(placeFarm): {ID: sim.VillageObjectID(placeFarm), AssetID: "shop-asset",
			DisplayName: "Ellis Farm", Pos: at(60, 100), EntryPolicy: sim.EntryPolicyOpen},
		sim.VillageObjectID(placeHouse): {ID: sim.VillageObjectID(placeHouse), AssetID: "shop-asset",
			DisplayName: "Ellis Residence", Pos: at(120, 100), EntryPolicy: sim.EntryPolicyOpen},
	})
	handles.Structures.Seed(map[sim.StructureID]*sim.Structure{
		placeFarm:  plainStructure(placeFarm, "Ellis Farm"),
		placeHouse: plainStructure(placeHouse, "Ellis Residence"),
	})
	handles.Actors.Seed(map[sim.ActorID]*sim.Actor{
		placeLewis: {ID: placeLewis, DisplayName: "Lewis Walker", Kind: sim.KindNPCStateful, State: sim.StateIdle,
			Pos: sim.TilePos{X: 130, Y: 112}, RecentActions: sim.NewRingBuffer[sim.Action](4)},
		placeElizabeth: {ID: placeElizabeth, DisplayName: "Elizabeth Ellis", Kind: sim.KindNPCStateful,
			State: sim.StateIdle, WorkStructureID: placeFarm, HomeStructureID: placeHouse,
			Pos: sim.TilePos{X: 120, Y: 112}, RecentActions: sim.NewRingBuffer[sim.Action](4)},
	})
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	// The world runs its command loop on its own goroutine; cancel stops it, and the
	// deferred wait on done keeps the test from ending before it has.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		w.Run(ctx)
		close(done)
	}()
	defer func() { cancel(); <-done }()

	if _, err := w.Send(sim.MoveToStructureByName(placeLewis, v.Place, nil, sim.RememberedPlaces{}, snap.PublishedAt)); err != nil {
		t.Fatalf("move_to %q: %v", v.Place, err)
	}
	dest, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		mi := world.Actors[placeLewis].MoveIntent
		if mi == nil || mi.Destination.StructureID == nil {
			return sim.StructureID(""), nil
		}
		return *mi.Destination.StructureID, nil
	}})
	if err != nil {
		t.Fatalf("read walk: %v", err)
	}
	if dest != placeFarm {
		t.Fatalf("move_to %q walks to %q, want %q", v.Place, dest, placeFarm)
	}
}
