package pg

import (
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// ox_cart_integration_test.go — LLM-1578, against real Postgres with the migrations
// applied. The engine stops while a man is on the road with the ox cart: the cart and
// his walk come back from one checkpoint, and he goes on.
func TestIntegration_OxCart_GoesOnAfterARestart(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	repo := NewRepository(f.Pool)
	now := time.Now()

	const amosID = "44444444-4444-4444-4444-444444444444"
	land := &sim.Terrain{Data: make([]byte, sim.MapW*sim.MapH)}
	for i := range land.Data {
		land.Data[i] = sim.TerrainDirt
	}
	run := func(w *sim.World, c sim.Command) any {
		t.Helper()
		out, err := c.Fn(w)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	w := checkpointableWorld(repo)
	w.Terrain = land
	w.Actors = map[sim.ActorID]*sim.Actor{
		amosID: {ID: amosID, DisplayName: "Amos", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle,
			Inventory: map[sim.ItemKind]int{}, Pos: sim.Position{X: 101, Y: 103}},
	}
	run(w, sim.PlaceOxCart(sim.Position{X: 100, Y: 100}, "east", now))
	run(w, sim.LoadOxCart(3, 1, now))
	trip := run(w, sim.DriveOxCart(amosID, sim.Position{X: 130, Y: 110}, now)).(sim.OxCartTrip)
	for range 11 {
		run(w, sim.EvaluateLocomotion(now))
	}
	was := *w.Environment.OxCart
	if err := SaveWorld(ctx, repo, w.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}

	again, err := LoadWorld(ctx, repo, true /*requireAllImpl*/)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	again.Terrain = land
	got := again.Environment.OxCart
	if got == nil || got.At != was.At || got.Facing != was.Facing || got.Wood != 3 || got.Boards != 1 || got.Driver != "" {
		t.Fatalf("the cart after the restart: %+v, want %+v without its driver", got, was)
	}
	// It stands straight behind its team then, for the engine as for the clients.
	if len(got.Trail()) != 0 || len(was.Trail()) == 0 {
		t.Errorf("before the restart it came over %v, after it over %v", was.Trail(), got.Trail())
	}
	if got := run(again, sim.ResumeCheckpointedWalks(now)).(sim.ResumeWalksResult); got.Resumed != 1 {
		t.Fatalf("resumed %+v", got)
	}
	for range 4 * trip.Tiles {
		run(again, sim.EvaluateLocomotion(now))
	}
	if got := again.Environment.OxCart; got.At != trip.Stop || got.Driver != "" || got.Wood != 3 {
		t.Errorf("the cart at the end: %+v, want it at %v with its load", got, trip.Stop)
	}

	// Taken out of the village, it is gone after the next restart too.
	run(again, sim.RemoveOxCart(now))
	if err := SaveWorld(ctx, repo, again.BuildCheckpointSnapshot()); err != nil {
		t.Fatalf("SaveWorld: %v", err)
	}
	last, err := LoadWorld(ctx, repo, true)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	if last.Environment.OxCart != nil || last.Actors[amosID].ResumeDestination != nil {
		t.Errorf("cart %+v, walk %+v; want neither", last.Environment.OxCart, last.Actors[amosID].ResumeDestination)
	}
}
